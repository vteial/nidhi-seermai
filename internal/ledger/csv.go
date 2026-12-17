package ledger

// CSV format (one definition, used by export, import and the sample file)
//
//	Header row, exactly:  date,amount,category,payment_method,note,tags
//	Export header (NS-059): the same six columns plus a seventh, project.
//	The sample file keeps the six-column header.
//
//	date            YYYY-MM-DD.
//	amount          rupees with exactly two decimals, no grouping, no symbol
//	                (money.FormValue, for example 1250.00).
//	category        the category NAME (not the id).
//	payment_method  blank, cash, card, upi or other.
//	note            free text.
//	tags            optional; tag names separated by "; ".
//	project         optional: the project NAME, blank when the entry has none.
//	                Written by the export; read by the importer (NS-060).
//
// Export writes UTF-8 with a leading BOM (so Excel opens Tamil text
// correctly), comma separators, CRLF line endings and standard quoting.
//
// Spreadsheet formula safety: on export, a category, note or tags cell whose
// first character is one of = + - @ TAB CR gets a single quote (') prefix. A
// cell that begins with one or more quotes followed by such a character gets one
// more quote, so the rule stays reversible. On import, one leading quote is
// removed ONLY when the text after the run of leading quotes starts with one of
// those five characters. A note such as 'hello is never altered. Amounts are
// never prefixed.
//
// Import accepts an optional BOM; header names matched case-insensitively in
// any order; required columns date, amount and category; optional
// payment_method, note, tags and project; extra columns ignored; blank lines
// skipped.
// Dates are YYYY-MM-DD or day-first D/M/YYYY, D-M-YYYY and D.M.YYYY
// (four-digit years only). Amounts go through internal/money.Parse. Categories
// are matched case-insensitively, by exact name, against the account's ACTIVE
// categories; an unknown or archived category is a row error and categories are
// never created. Tags are split on ";", trimmed, deduplicated ignoring capitals
// and validated with TG-1/TG-2; unknown tags are created on Confirm in the same
// transaction. A project name is matched to the account's projects ignoring
// capitals: an open project is linked, a closed one is a row error (PJ-8), an
// unknown name is created open (no dates, no budget) on Confirm in the same
// transaction, once per distinct name (the first spelling in the file wins).
// The importer never reopens a project. The CSV is untrusted: PreviewCSV and ImportCSV validate
// everything server-side, and ImportCSV re-validates the whole file itself.

import (
	"bytes"
	"context"
	"encoding/csv"
	"errors"
	"fmt"
	"io"
	"regexp"
	"slices"
	"sort"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/pocketbase/dbx"
	"github.com/pocketbase/pocketbase/core"
	"github.com/pocketbase/pocketbase/tools/types"

	"github.com/vteial/nidhi-seermai/internal/money"
)

const (
	// MaxCSVBytes is the largest CSV accepted for preview and import (1 MiB).
	MaxCSVBytes = 1 << 20
	// MaxCSVRows is the largest number of data rows accepted per file.
	MaxCSVRows = 2000
	// ExportBatchSize is the keyset batch size used while streaming an export.
	ExportBatchSize = 500
	// ExportMonthAll selects every month in an ExportFilter.
	ExportMonthAll = "all"

	utf8BOM = "\xEF\xBB\xBF"
)

// CSVHeader is the exact header row of the CSV format.
// The importer and the sample file use this six-column form.
var CSVHeader = []string{"date", "amount", "category", "payment_method", "note", "tags"}

// ExportCSVHeader is the header row ExportCSV writes: CSVHeader plus project.
var ExportCSVHeader = append(append([]string{}, CSVHeader...), "project")

// File-level reasons (the whole file is rejected).
const (
	ReasonCSVTooLarge      Reason = "csv_too_large"
	ReasonCSVTooManyRows   Reason = "csv_too_many_rows"
	ReasonCSVEmpty         Reason = "csv_empty"
	ReasonCSVEncoding      Reason = "csv_encoding"
	ReasonCSVMalformed     Reason = "csv_malformed"
	ReasonCSVMissingColumn Reason = "csv_missing_column"
)

// RowStatus classifies one CSV data row in a preview.
type RowStatus string

const (
	StatusOK        RowStatus = "ok"
	StatusError     RowStatus = "error"
	StatusDuplicate RowStatus = "duplicate"
)

// RowError is one keyed validation failure on one CSV column.
type RowError struct {
	Field       string // date, amount, category, payment_method, note, tags or project
	Reason      Reason
	MoneyReason money.Reason // set for amount errors
}

// ImportRow is the parsed result for one CSV data row.
type ImportRow struct {
	Line          int // 1-based line in the file where the row starts
	Status        RowStatus
	Errors        []RowError
	Date          string // YYYY-MM-DD; empty when invalid
	AmountMinor   int64  // 0 when invalid
	CategoryID    string
	CategoryName  string // the account's category name; the CSV text when unmatched
	PaymentMethod string
	Note          string
	Tags          []string
	// Project is the account's spelling for a matched project, or the cleaned
	// file text (first spelling in the file) for a new one; "" for none.
	Project string
	// ProjectID is set when Project matches an existing OPEN project.
	ProjectID string
	// ProjectNew is set when Project is not yet in the account (created on Confirm).
	ProjectNew bool
	RawAmount  string
}

// ImportPreview is the outcome of validating a whole CSV without writing.
type ImportPreview struct {
	Rows       []ImportRow
	OK         int
	Errors     int
	Duplicates int
	NewTags    int
	// NewProjects counts distinct new project names among the ok rows.
	NewProjects int
	// Ready holds the rows with status ok, in file order.
	Ready []ImportRow
}

// ImportResult reports what ImportCSV did.
type ImportResult struct {
	Created          int
	TagsCreated      int
	ProjectsCreated  int
	SkippedDuplicate int
	SkippedError     int
	// EarliestMonth is the YYYY-MM of the earliest created row ("" if none).
	EarliestMonth string
}

// ExportFilter narrows ExportCSV with the same semantics as ListFilter.
type ExportFilter struct {
	Month      string // "" or "all" means every month, otherwise YYYY-MM (ignored when From or To is set)
	From       string // YYYY-MM-DD; optional inclusive lower date bound
	To         string // YYYY-MM-DD; optional inclusive upper date bound
	CategoryID string
	TagID      string
	ProjectID  string
	Query      string
	// MinMinor and MaxMinor are optional inclusive amount bounds in paise (nil = no bound).
	MinMinor *int64
	MaxMinor *int64
}

// --- writer -----------------------------------------------------------------

type csvWriter struct {
	w  io.Writer
	cw *csv.Writer
}

func newCSVWriter(w io.Writer) (*csvWriter, error) {
	return newCSVWriterHeader(w, CSVHeader)
}

// newExportCSVWriter starts the seven-column export file.
func newExportCSVWriter(w io.Writer) (*csvWriter, error) {
	return newCSVWriterHeader(w, ExportCSVHeader)
}

// newCSVWriterHeader starts a CSV (BOM, CRLF, standard quoting) with the given
// header row. The backup zip reuses it for its own column sets.
func newCSVWriterHeader(w io.Writer, header []string) (*csvWriter, error) {
	if _, err := io.WriteString(w, utf8BOM); err != nil {
		return nil, err
	}
	cw := csv.NewWriter(w)
	cw.UseCRLF = true
	if err := cw.Write(header); err != nil {
		return nil, err
	}
	return &csvWriter{w: w, cw: cw}, nil
}

func (c *csvWriter) row(date string, minor int64, category, payment, note, tags string) error {
	return c.cw.Write([]string{
		date,
		money.FormValue(minor),
		escapeCell(category),
		payment,
		escapeCell(note),
		escapeCell(tags),
	})
}

// rowProject writes a seven-column export row; the project name goes through
// escapeCell like the other text cells.
func (c *csvWriter) rowProject(date string, minor int64, category, payment, note, tags, project string) error {
	return c.cw.Write([]string{
		date,
		money.FormValue(minor),
		escapeCell(category),
		payment,
		escapeCell(note),
		escapeCell(tags),
		escapeCell(project),
	})
}

func (c *csvWriter) flush() error {
	c.cw.Flush()
	return c.cw.Error()
}

func isFormulaChar(r byte) bool {
	switch r {
	case '=', '+', '-', '@', '\t', '\r':
		return true
	}
	return false
}

// escapeCell prefixes a single quote when the cell could be read as a formula.
func escapeCell(s string) string {
	rest := strings.TrimLeft(s, "'")
	if rest != "" && isFormulaChar(rest[0]) {
		return "'" + s
	}
	return s
}

// unescapeCell reverses escapeCell.
func unescapeCell(s string) string {
	if strings.HasPrefix(s, "'") {
		rest := strings.TrimLeft(s, "'")
		if rest != "" && isFormulaChar(rest[0]) {
			return s[1:]
		}
	}
	return s
}

// WriteSampleCSV writes a tiny sample file (three invented rows) with the same
// writer as the export, so it always matches the format. The categories are
// the default V1 category names.
func WriteSampleCSV(w io.Writer) error {
	out, err := newCSVWriter(w)
	if err != nil {
		return err
	}
	rows := []struct {
		date     string
		minor    int64
		category string
		payment  string
		note     string
		tags     string
	}{
		{"2026-01-05", 25000, "Food & Dining", "upi", "Lunch, with team", "office; trip"},
		{"2026-01-04", 120000, "Transport", "cash", "Monthly bus pass", ""},
		{"2026-01-03", 45050, "Groceries", "", "", ""},
	}
	for _, r := range rows {
		if err := out.row(r.date, r.minor, r.category, r.payment, r.note, r.tags); err != nil {
			return err
		}
	}
	return out.flush()
}

// --- export -----------------------------------------------------------------

type exportRow struct {
	ID            string `db:"id"`
	Created       string `db:"created"`
	OccurredOn    string `db:"occurred_on"`
	AmountMinor   int64  `db:"amount_minor"`
	CategoryName  string `db:"category_name"`
	PaymentMethod string `db:"payment_method"`
	Note          string `db:"note"`
	TagsJSON      string `db:"tags"`
	ProjectName   string `db:"project_name"`
}

// loadEntryTagMap resolves rawJSONs (each a JSON array of tag IDs) against
// accountID's tags table and returns one sorted Tag slice per entry.
func loadEntryTagMap(app core.App, accountID string, rawJSONs []string) ([][]Tag, error) {
	out := make([][]Tag, len(rawJSONs))
	if len(rawJSONs) == 0 {
		return out, nil
	}
	rowTagIDs := make([][]string, len(rawJSONs))
	seen := map[string]struct{}{}
	var uniqueIDs []string
	for i, raw := range rawJSONs {
		ids := parseTagIDsJSON(raw)
		rowTagIDs[i] = ids
		for _, id := range ids {
			if _, ok := seen[id]; !ok {
				seen[id] = struct{}{}
				uniqueIDs = append(uniqueIDs, id)
			}
		}
	}
	if len(uniqueIDs) == 0 {
		return out, nil
	}

	byID := make(map[string]Tag, len(uniqueIDs))
	const chunk = 400
	for i := 0; i < len(uniqueIDs); i += chunk {
		part := uniqueIDs[i:min(i+chunk, len(uniqueIDs))]
		iface := make([]any, len(part))
		for j, id := range part {
			iface[j] = id
		}
		var tagRows []struct {
			ID   string `db:"id"`
			Name string `db:"name"`
		}
		if err := app.DB().Select("id", "name").From("tags").
			Where(dbx.And(dbx.HashExp{"account": accountID}, dbx.In("id", iface...))).
			All(&tagRows); err != nil {
			return nil, fmt.Errorf("load entry tags: %w", err)
		}
		for _, tr := range tagRows {
			byID[tr.ID] = Tag{ID: tr.ID, Name: tr.Name}
		}
	}

	for i, ids := range rowTagIDs {
		if len(ids) == 0 {
			continue
		}
		var tags []Tag
		rowSeen := make(map[string]struct{}, len(ids))
		for _, id := range ids {
			if _, dup := rowSeen[id]; dup {
				continue
			}
			rowSeen[id] = struct{}{}
			if t, ok := byID[id]; ok {
				tags = append(tags, t)
			}
		}
		if len(tags) > 0 {
			sortTags(tags)
			out[i] = tags
		}
	}
	return out, nil
}

func formatCSVTags(tags []Tag) (namesJoined, idsJoined string) {
	if len(tags) == 0 {
		return "", ""
	}
	names := make([]string, len(tags))
	ids := make([]string, len(tags))
	for i, t := range tags {
		names[i] = t.Name
		ids[i] = t.ID
	}
	return strings.Join(names, "; "), strings.Join(ids, "; ")
}

// ExportCSV streams the account's active (not soft-deleted) expenses matching
// filter to w, in ledger order (occurred_on, created, id descending), reading
// in keyset batches of ExportBatchSize so memory stays flat. The BOM and header
// are written even when there are no rows. It returns the number of data rows.
func (s *Service) ExportCSV(ctx context.Context, accountID string, filter ExportFilter, w io.Writer) (int, error) {
	if err := ctx.Err(); err != nil {
		return 0, err
	}
	from := strings.TrimSpace(filter.From)
	to := strings.TrimSpace(filter.To)
	var month string
	if from == "" && to == "" {
		if m := strings.TrimSpace(filter.Month); m != "" && m != ExportMonthAll {
			month = m
		}
	}
	baseWhere, params, err := buildLedgerWhere(accountID, month, from, to, filter.CategoryID, filter.TagID, filter.ProjectID, filter.Query, filter.MinMinor, filter.MaxMinor)
	if err != nil {
		return 0, err
	}

	out, err := newExportCSVWriter(w)
	if err != nil {
		return 0, fmt.Errorf("write csv header: %w", err)
	}

	count := 0
	var cur *pageCursor
	for {
		if err := ctx.Err(); err != nil {
			return count, err
		}
		pageWhere, p := applyKeysetCursor(baseWhere, params, cur)
		p["limit"] = ExportBatchSize

		var rows []exportRow
		if err := s.app.DB().NewQuery(`
			SELECT le.id, le.created, le.occurred_on, le.amount_minor,
			       COALESCE(c.name, '') AS category_name, le.payment_method, le.note, le.tags,
			       COALESCE(p.name, '') AS project_name
			FROM ledger_entries le
			LEFT JOIN categories c ON c.id = le.category AND c.account = le.account
			LEFT JOIN projects p ON p.id = le.project AND p.account = le.account
			WHERE ` + pageWhere + `
			ORDER BY le.occurred_on DESC, le.created DESC, le.id DESC
			LIMIT {:limit}
		`).Bind(p).All(&rows); err != nil {
			return count, fmt.Errorf("export ledger entries: %w", err)
		}
		rawTagJSONs := make([]string, len(rows))
		for i, r := range rows {
			rawTagJSONs[i] = r.TagsJSON
		}
		rowTags, err := loadEntryTagMap(s.app, accountID, rawTagJSONs)
		if err != nil {
			return count, err
		}
		for i, r := range rows {
			date := r.OccurredOn
			if len(date) >= 10 {
				date = date[:10]
			}
			tagNames, _ := formatCSVTags(rowTags[i])
			if err := out.rowProject(date, r.AmountMinor, r.CategoryName, r.PaymentMethod, r.Note, tagNames, r.ProjectName); err != nil {
				return count, fmt.Errorf("write csv row: %w", err)
			}
			count++
		}
		if err := out.flush(); err != nil {
			return count, fmt.Errorf("write csv: %w", err)
		}
		if len(rows) < ExportBatchSize {
			return count, nil
		}
		last := rows[len(rows)-1]
		cur = &pageCursor{OccurredOn: last.OccurredOn, Created: last.Created, ID: last.ID}
	}
}

// --- parsing ----------------------------------------------------------------

type rawRow struct {
	line                                              int
	date, amount, category, payment, noteRaw, tagsRaw string
	projectRaw                                        string
}

type rawCSV struct {
	rows []rawRow
}

func fileError(reason Reason, detail string) error {
	return &Error{Reason: reason, Detail: detail}
}

// parseRawCSV reads and structurally validates a CSV: size, UTF-8, header,
// row count. It does no database work.
func parseRawCSV(r io.Reader) (*rawCSV, error) {
	data, err := io.ReadAll(io.LimitReader(r, MaxCSVBytes+1))
	if err != nil {
		return nil, fmt.Errorf("read csv: %w", err)
	}
	if len(data) > MaxCSVBytes {
		return nil, fileError(ReasonCSVTooLarge, "")
	}
	data = bytes.TrimPrefix(data, []byte(utf8BOM))
	if !utf8.Valid(data) {
		return nil, fileError(ReasonCSVEncoding, "")
	}

	cr := csv.NewReader(bytes.NewReader(data))
	cr.FieldsPerRecord = -1
	cr.ReuseRecord = false

	var header []string
	cols := map[string]int{}
	var rows []rawRow
	for {
		rec, err := cr.Read()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			var pe *csv.ParseError
			detail := ""
			if errors.As(err, &pe) {
				detail = strconv.Itoa(pe.StartLine)
			}
			return nil, fileError(ReasonCSVMalformed, detail)
		}
		if isBlankRecord(rec) {
			continue
		}
		line, _ := cr.FieldPos(0)
		if header == nil {
			header = rec
			for i, name := range header {
				key := strings.ToLower(strings.TrimSpace(strings.TrimPrefix(name, utf8BOM)))
				if _, seen := cols[key]; !seen {
					cols[key] = i
				}
			}
			var missing []string
			for _, req := range []string{"date", "amount", "category"} {
				if _, ok := cols[req]; !ok {
					missing = append(missing, req)
				}
			}
			if len(missing) > 0 {
				return nil, fileError(ReasonCSVMissingColumn, strings.Join(missing, ", "))
			}
			continue
		}
		if len(rows) >= MaxCSVRows {
			return nil, fileError(ReasonCSVTooManyRows, "")
		}
		cell := func(name string) string {
			i, ok := cols[name]
			if !ok || i >= len(rec) {
				return ""
			}
			return rec[i]
		}
		rows = append(rows, rawRow{
			line:     line,
			date:     cell("date"),
			amount:   cell("amount"),
			category: cell("category"),
			payment:  cell("payment_method"),
			noteRaw:  cell("note"),
			tagsRaw:  cell("tags"),

			projectRaw: cell("project"),
		})
	}
	if header == nil {
		return nil, fileError(ReasonCSVEmpty, "")
	}
	return &rawCSV{rows: rows}, nil
}

func isBlankRecord(rec []string) bool {
	for _, c := range rec {
		if strings.TrimSpace(c) != "" {
			return false
		}
	}
	return true
}

var (
	isoDateRE      = regexp.MustCompile(`^(\d{4})-(\d{2})-(\d{2})$`)
	dayFirstDateRE = regexp.MustCompile(`^(\d{1,2})([/.-])(\d{1,2})([/.-])(\d{4})$`)
)

// parseCSVDate accepts YYYY-MM-DD and day-first D/M/YYYY, D-M-YYYY, D.M.YYYY.
// It returns the date as YYYY-MM-DD.
func parseCSVDate(raw string) (string, bool) {
	s := strings.TrimSpace(raw)
	var y, m, d int
	if g := isoDateRE.FindStringSubmatch(s); g != nil {
		y, _ = strconv.Atoi(g[1])
		m, _ = strconv.Atoi(g[2])
		d, _ = strconv.Atoi(g[3])
	} else if g := dayFirstDateRE.FindStringSubmatch(s); g != nil && g[2] == g[4] {
		d, _ = strconv.Atoi(g[1])
		m, _ = strconv.Atoi(g[3])
		y, _ = strconv.Atoi(g[5])
	} else {
		return "", false
	}
	t := time.Date(y, time.Month(m), d, 0, 0, 0, 0, time.UTC)
	if t.Year() != y || int(t.Month()) != m || t.Day() != d {
		return "", false
	}
	return t.Format(DateLayout), true
}

// stripAmountDecoration removes a leading "Rs", "Rs." or "INR" (any case) and a
// trailing "/-", the notations the quick-add parser also accepts, because
// money.Parse itself only knows the rupee sign. The remainder always goes
// through money.Parse.
func stripAmountDecoration(raw string) string {
	s := strings.TrimSpace(raw)
	lower := strings.ToLower(s)
	for _, p := range []string{"rs.", "rs", "inr"} {
		if strings.HasPrefix(lower, p) {
			s = strings.TrimSpace(s[len(p):])
			break
		}
	}
	return strings.TrimSpace(strings.TrimSuffix(s, "/-"))
}

type csvCategory struct {
	id       string
	name     string
	archived bool
}

func (s *Service) loadCategoryIndex(accountID string) (active, archived map[string]csvCategory, err error) {
	var rows []struct {
		ID       string `db:"id"`
		Name     string `db:"name"`
		Archived bool   `db:"archived"`
	}
	if err := s.app.DB().NewQuery(`
		SELECT id, name, archived FROM categories
		WHERE account = {:account}
		ORDER BY created ASC, id ASC
	`).Bind(dbx.Params{"account": accountID}).All(&rows); err != nil {
		return nil, nil, fmt.Errorf("list categories: %w", err)
	}
	active = map[string]csvCategory{}
	archived = map[string]csvCategory{}
	for _, r := range rows {
		key := strings.ToLower(strings.TrimSpace(r.Name))
		c := csvCategory{id: r.ID, name: r.Name, archived: r.Archived}
		target := active
		if r.Archived {
			target = archived
		}
		if _, ok := target[key]; !ok {
			target[key] = c
		}
	}
	return active, archived, nil
}

func dupKey(date string, minor int64, categoryID, payment, note string) string {
	return strings.Join([]string{date, strconv.FormatInt(minor, 10), categoryID, payment, note}, "\x1f")
}

// existingKeys returns the duplicate keys of the account's active entries that
// fall on any of the given dates.
func (s *Service) existingKeys(accountID string, dates []string) (map[string]bool, error) {
	keys := map[string]bool{}
	const chunk = 400
	for i := 0; i < len(dates); i += chunk {
		part := dates[i:min(i+chunk, len(dates))]
		params := dbx.Params{"account": accountID}
		ph := make([]string, len(part))
		for j, d := range part {
			name := "d" + strconv.Itoa(j)
			ph[j] = "{:" + name + "}"
			params[name] = d + " 00:00:00.000Z"
		}
		var rows []struct {
			OccurredOn    string `db:"occurred_on"`
			AmountMinor   int64  `db:"amount_minor"`
			Category      string `db:"category"`
			PaymentMethod string `db:"payment_method"`
			Note          string `db:"note"`
		}
		if err := s.app.DB().NewQuery(`
			SELECT occurred_on, amount_minor, category, payment_method, note
			FROM ledger_entries
			WHERE account = {:account}
			  AND direction = 'out'
			  AND (deleted_at = '' OR deleted_at IS NULL)
			  AND occurred_on IN (` + strings.Join(ph, ",") + `)
		`).Bind(params).All(&rows); err != nil {
			return nil, fmt.Errorf("find duplicate candidates: %w", err)
		}
		for _, r := range rows {
			keys[dupKey(r.OccurredOn[:min(10, len(r.OccurredOn))], r.AmountMinor, r.Category, r.PaymentMethod, r.Note)] = true
		}
	}
	return keys, nil
}

func (s *Service) loadTagIndex(accountID string) (map[string]Tag, error) {
	var rows []struct {
		ID   string `db:"id"`
		Name string `db:"name"`
	}
	if err := s.app.DB().NewQuery(`SELECT id, name FROM tags WHERE account = {:account}`).
		Bind(dbx.Params{"account": accountID}).All(&rows); err != nil {
		return nil, fmt.Errorf("list tags: %w", err)
	}
	byFold := make(map[string]Tag, len(rows))
	for _, r := range rows {
		k := foldName(r.Name)
		if _, ok := byFold[k]; !ok {
			byFold[k] = Tag{ID: r.ID, Name: r.Name}
		}
	}
	return byFold, nil
}

type csvProject struct {
	id     string
	name   string
	closed bool
}

// loadProjectIndex maps foldName(name) to the account's projects.
func (s *Service) loadProjectIndex(accountID string) (map[string]csvProject, error) {
	var rows []struct {
		ID     string `db:"id"`
		Name   string `db:"name"`
		Status string `db:"status"`
	}
	if err := s.app.DB().NewQuery(`SELECT id, name, status FROM projects WHERE account = {:account} ORDER BY created ASC, id ASC`).
		Bind(dbx.Params{"account": accountID}).All(&rows); err != nil {
		return nil, fmt.Errorf("list projects: %w", err)
	}
	byFold := make(map[string]csvProject, len(rows))
	for _, r := range rows {
		k := foldName(r.Name)
		if _, ok := byFold[k]; !ok {
			byFold[k] = csvProject{id: r.ID, name: r.Name, closed: r.Status == string(ProjectStatusClosed)}
		}
	}
	return byFold, nil
}

// parseCSVProject cleans a project cell (formula-safe round trip like the other
// text cells) and validates it with the PJ-1 rules. A blank cell returns "".
func parseCSVProject(raw string) (string, Reason) {
	s := strings.TrimSpace(unescapeCell(strings.TrimSpace(raw)))
	if s == "" {
		return "", ""
	}
	return normalizeProjectName(s)
}

func parseCSVTags(raw string) ([]string, Reason) {
	s := strings.TrimSpace(unescapeCell(strings.TrimSpace(raw)))
	if s == "" {
		return nil, ""
	}
	parts := strings.Split(s, ";")
	rawList := make([]string, 0, len(parts))
	for _, p := range parts {
		if trimmed := strings.TrimSpace(p); trimmed != "" {
			rawList = append(rawList, trimmed)
		}
	}
	if len(rawList) == 0 {
		return nil, ""
	}
	return normalizeEntryTagNames(rawList)
}

// classify validates every row against the account and marks duplicates.
// It performs reads only.
func (s *Service) classify(accountID string, raw *rawCSV) (ImportPreview, error) {
	active, archived, err := s.loadCategoryIndex(accountID)
	if err != nil {
		return ImportPreview{}, err
	}
	tagIndex, err := s.loadTagIndex(accountID)
	if err != nil {
		return ImportPreview{}, err
	}

	projectIndex, err := s.loadProjectIndex(accountID)
	if err != nil {
		return ImportPreview{}, err
	}

	pv := ImportPreview{Rows: make([]ImportRow, 0, len(raw.rows))}
	for _, rr := range raw.rows {
		row := ImportRow{Line: rr.line, RawAmount: strings.TrimSpace(rr.amount)}

		// date
		if strings.TrimSpace(rr.date) == "" {
			row.Errors = append(row.Errors, RowError{Field: "date", Reason: ReasonDateRequired})
		} else if d, ok := parseCSVDate(rr.date); ok {
			row.Date = d
		} else {
			row.Errors = append(row.Errors, RowError{Field: "date", Reason: ReasonDateInvalid})
		}

		// amount
		if minor, err := money.Parse(stripAmountDecoration(rr.amount)); err != nil {
			var pe *money.ParseError
			var mr money.Reason
			if errors.As(err, &pe) {
				mr = pe.Reason
			}
			row.Errors = append(row.Errors, RowError{Field: "amount", Reason: ReasonInvalidAmount, MoneyReason: mr})
		} else {
			row.AmountMinor = minor
		}

		// category
		catText := unescapeCell(strings.TrimSpace(rr.category))
		catText = strings.TrimSpace(catText)
		row.CategoryName = catText
		if catText == "" {
			row.Errors = append(row.Errors, RowError{Field: "category", Reason: ReasonCategoryRequired})
		} else if c, ok := active[strings.ToLower(catText)]; ok {
			row.CategoryID = c.id
			row.CategoryName = c.name
		} else if _, ok := archived[strings.ToLower(catText)]; ok {
			row.Errors = append(row.Errors, RowError{Field: "category", Reason: ReasonCategoryArchived})
		} else {
			row.Errors = append(row.Errors, RowError{Field: "category", Reason: ReasonCategoryInvalid})
		}

		// payment method
		pm := strings.ToLower(strings.TrimSpace(rr.payment))
		if pm != "" && !slices.Contains(ValidPaymentMethods, pm) {
			row.Errors = append(row.Errors, RowError{Field: "payment_method", Reason: ReasonPaymentMethodInvalid})
		} else {
			row.PaymentMethod = pm
		}

		// note
		note := strings.TrimSpace(unescapeCell(strings.TrimSpace(rr.noteRaw)))
		if utf8.RuneCountInString(note) > MaxNoteLength {
			row.Errors = append(row.Errors, RowError{Field: "note", Reason: ReasonNoteTooLong})
		} else {
			row.Note = note
		}

		// tags
		if tagNames, tagReason := parseCSVTags(rr.tagsRaw); tagReason != "" {
			row.Errors = append(row.Errors, RowError{Field: "tags", Reason: tagReason})
		} else if len(tagNames) > 0 {
			resolved := make([]string, len(tagNames))
			for i, tn := range tagNames {
				if existing, ok := tagIndex[foldName(tn)]; ok {
					resolved[i] = existing.Name
				} else {
					resolved[i] = tn
				}
			}
			row.Tags = resolved
		}

		// project
		if name, reason := parseCSVProject(rr.projectRaw); reason != "" {
			row.Errors = append(row.Errors, RowError{Field: "project", Reason: reason})
		} else if name != "" {
			if p, ok := projectIndex[foldName(name)]; ok {
				row.Project = p.name
				if p.closed {
					row.Errors = append(row.Errors, RowError{Field: "project", Reason: ReasonProjectClosed})
				} else {
					row.ProjectID = p.id
				}
			} else {
				row.Project = name
				row.ProjectNew = true
			}
		}

		if len(row.Errors) > 0 {
			row.Status = StatusError
			pv.Errors++
		} else {
			row.Status = StatusOK
		}
		pv.Rows = append(pv.Rows, row)
	}

	// Duplicates: only rows without errors are candidates.
	dateSet := map[string]bool{}
	for _, r := range pv.Rows {
		if r.Status == StatusOK {
			dateSet[r.Date] = true
		}
	}
	existing := map[string]bool{}
	if len(dateSet) > 0 {
		dates := make([]string, 0, len(dateSet))
		for d := range dateSet {
			dates = append(dates, d)
		}
		sort.Strings(dates)
		existing, err = s.existingKeys(accountID, dates)
		if err != nil {
			return ImportPreview{}, err
		}
	}
	// One new project per distinct name: the first spelling in the file wins
	// (among rows without errors, the rows that can create it).
	firstSpelling := map[string]string{}
	for i := range pv.Rows {
		r := &pv.Rows[i]
		if r.Status == StatusError || !r.ProjectNew {
			continue
		}
		k := foldName(r.Project)
		if first, ok := firstSpelling[k]; ok {
			r.Project = first
		} else {
			firstSpelling[k] = r.Project
		}
	}
	seen := map[string]bool{}
	newTagsSeen := map[string]struct{}{}
	newProjectsSeen := map[string]struct{}{}
	for i := range pv.Rows {
		r := &pv.Rows[i]
		if r.Status != StatusOK {
			continue
		}
		key := dupKey(r.Date, r.AmountMinor, r.CategoryID, r.PaymentMethod, r.Note)
		if existing[key] || seen[key] {
			r.Status = StatusDuplicate
			pv.Duplicates++
		} else {
			pv.OK++
			for _, tn := range r.Tags {
				k := foldName(tn)
				if _, ok := tagIndex[k]; !ok {
					if _, counted := newTagsSeen[k]; !counted {
						newTagsSeen[k] = struct{}{}
						pv.NewTags++
					}
				}
			}
			if r.ProjectNew {
				k := foldName(r.Project)
				if _, counted := newProjectsSeen[k]; !counted {
					newProjectsSeen[k] = struct{}{}
					pv.NewProjects++
				}
			}
			pv.Ready = append(pv.Ready, *r)
		}
		seen[key] = true
	}
	return pv, nil
}

func (s *Service) withApp(app core.App) *Service {
	c := *s
	c.app = app
	return &c
}

// PreviewCSV parses and validates the whole CSV without writing anything.
// File-level problems (too large, too many rows, empty, encoding, missing
// column) return a typed *Error and nothing else is computed.
func (s *Service) PreviewCSV(ctx context.Context, accountID string, r io.Reader) (ImportPreview, error) {
	if err := ctx.Err(); err != nil {
		return ImportPreview{}, err
	}
	raw, err := parseRawCSV(r)
	if err != nil {
		return ImportPreview{}, err
	}
	return s.classify(accountID, raw)
}

// ImportCSV re-parses and re-validates the CSV exactly like PreviewCSV (it
// trusts nothing from an earlier preview), then creates the ok rows, and the
// duplicate rows only when includeDuplicates is set, in ONE transaction. Error
// rows are skipped and counted. If the transaction fails, nothing is written.
//
// Rows are created so the first row of the file is the newest entry of its day,
// which matches the ledger order and makes export, import, export lossless.
func (s *Service) ImportCSV(ctx context.Context, accountID, userID string, r io.Reader, includeDuplicates bool) (ImportResult, error) {
	if err := ctx.Err(); err != nil {
		return ImportResult{}, err
	}
	raw, err := parseRawCSV(r)
	if err != nil {
		return ImportResult{}, err
	}

	var result ImportResult
	err = s.app.RunInTransaction(func(txApp core.App) error {
		result = ImportResult{}
		ts := s.withApp(txApp)
		pv, err := ts.classify(accountID, raw)
		if err != nil {
			return err
		}
		result.SkippedError = pv.Errors
		if !includeDuplicates {
			result.SkippedDuplicate = pv.Duplicates
		}

		var tagsBefore int
		if err := txApp.DB().NewQuery(`SELECT COUNT(*) FROM tags WHERE account = {:account}`).
			Bind(dbx.Params{"account": accountID}).Row(&tagsBefore); err != nil {
			return fmt.Errorf("count tags before import: %w", err)
		}

		col, err := txApp.FindCollectionByNameOrId("ledger_entries")
		if err != nil {
			return fmt.Errorf("find ledger_entries collection: %w", err)
		}
		// Projects created by this import, keyed by foldName (one per name).
		createdProjects := map[string]string{}
		base := ts.now().UTC().Truncate(time.Millisecond)
		n := 0
		for _, row := range pv.Rows {
			if row.Status == StatusError || (row.Status == StatusDuplicate && !includeDuplicates) {
				continue
			}
			// Same validation as Create (category scoped to the account and
			// not archived, money through internal/money, tags through TG-1/TG-2).
			v, err := ts.validateInput(accountID, Input{
				Amount:        money.FormValue(row.AmountMinor),
				CategoryID:    row.CategoryID,
				OccurredOn:    row.Date,
				PaymentMethod: row.PaymentMethod,
				Note:          row.Note,
				Tags:          row.Tags,
				ProjectID:     row.ProjectID, // existing open project; checked against the account
			}, "")
			if err != nil {
				var ve *ValidationError
				if errors.As(err, &ve) {
					result.SkippedError++
					continue
				}
				return err
			}
			rec := core.NewRecord(col)
			rec.Set("account", accountID)
			rec.Set("direction", "out")
			rec.Set("amount_minor", v.amountMinor)
			rec.Set("currency", "INR")
			rec.Set("category", v.categoryID)
			rec.Set("occurred_on", v.storedDate)
			rec.Set("payment_method", v.payment)
			rec.Set("note", v.note)
			rec.Set("source", "manual")
			rec.Set("created_by", userID)
			projectID := v.projectID
			if projectID == "" && row.ProjectNew {
				key := foldName(row.Project)
				id, ok := createdProjects[key]
				if !ok {
					id, err = createImportProject(txApp, accountID, row.Project)
					if err != nil {
						return err
					}
					createdProjects[key] = id
				}
				projectID = id
			}
			if projectID != "" {
				rec.Set("project", projectID)
			}
			if len(v.tagNames) > 0 {
				tags, err := resolveOrCreateTags(txApp, accountID, v.tagNames)
				if err != nil {
					return err
				}
				tagIDs := make([]string, len(tags))
				for i, t := range tags {
					tagIDs[i] = t.ID
				}
				if err := verifyTagOwnership(txApp, accountID, tagIDs); err != nil {
					return err
				}
				rec.Set("tags", tagIDs)
			}
			// Earlier rows get later timestamps (1 ms apart) so file order is
			// ledger order within a day.
			dt, _ := types.ParseDateTime(base.Add(-time.Duration(n) * time.Millisecond))
			rec.SetRaw("created", dt)
			if err := txApp.Save(rec); err != nil {
				return fmt.Errorf("save imported entry (line %d): %w", row.Line, err)
			}
			n++
			result.Created++
			if result.EarliestMonth == "" || row.Date[:7] < result.EarliestMonth {
				result.EarliestMonth = row.Date[:7]
			}
		}

		var tagsAfter int
		if err := txApp.DB().NewQuery(`SELECT COUNT(*) FROM tags WHERE account = {:account}`).
			Bind(dbx.Params{"account": accountID}).Row(&tagsAfter); err != nil {
			return fmt.Errorf("count tags after import: %w", err)
		}
		result.TagsCreated = tagsAfter - tagsBefore
		result.ProjectsCreated = len(createdProjects)
		return nil
	})
	if err != nil {
		return ImportResult{}, err
	}
	return result, nil
}

// createImportProject adds an open project (no dates, no budget) named name to
// accountID inside the import transaction. The name was validated by
// normalizeProjectName; uniqueness is re-checked with foldName like
// CreateProject, so a duplicate can never be created.
func createImportProject(tx core.App, accountID, name string) (string, error) {
	clean, reason := normalizeProjectName(name)
	if reason != "" {
		return "", &Error{Reason: reason}
	}
	taken, err := projectNameTaken(tx, accountID, clean, "")
	if err != nil {
		return "", err
	}
	if taken {
		return "", &ValidationError{Fields: []FieldError{{Field: "name", Reason: ReasonProjectNameDuplicate}}}
	}
	col, err := tx.FindCollectionByNameOrId("projects")
	if err != nil {
		return "", fmt.Errorf("find projects collection: %w", err)
	}
	rec := core.NewRecord(col)
	rec.Set("account", accountID)
	rec.Set("name", clean)
	rec.Set("start", "")
	rec.Set("end", "")
	rec.Set("budget_minor", 0)
	rec.Set("status", string(ProjectStatusOpen))
	if err := tx.Save(rec); err != nil {
		return "", fmt.Errorf("create imported project: %w", err)
	}
	return rec.Id, nil
}
