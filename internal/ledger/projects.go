package ledger

import (
	"context"
	"errors"
	"fmt"
	"sort"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/pocketbase/dbx"
	"github.com/pocketbase/pocketbase/core"
	"github.com/vteial/nidhi-seermai/internal/money"
)

// MaxProjectNameLength is the longest project name, counted in runes (PJ-1).
const MaxProjectNameLength = 60

// ProjectStatus represents whether a project accepts new assignments (PJ-1, PJ-4).
type ProjectStatus string

const (
	ProjectStatusOpen   ProjectStatus = "open"
	ProjectStatusClosed ProjectStatus = "closed"
)

// IsValid reports whether s is a supported project status.
func (s ProjectStatus) IsValid() bool {
	return s == ProjectStatusOpen || s == ProjectStatusClosed
}

// Project represents an account-scoped bounded effort (PJ-1).
type Project struct {
	ID          string
	AccountID   string
	Name        string
	Start       string // YYYY-MM-DD, empty when unset
	End         string // YYYY-MM-DD, empty when unset
	BudgetMinor int64  // integer paise; 0 when unset
	Status      ProjectStatus
	Created     string
}

// ProjectDetailEntriesLimit is the number of latest entries shown on the project detail page (PJ-15).
const ProjectDetailEntriesLimit = 10

// ProjectSummary holds a Project along with its spent total and entry count
// across non-deleted direction=out ledger entries (PJ-10).
type ProjectSummary struct {
	Project
	SpentMinor int64
	EntryCount int
}

// ProjectDetail holds a project summary, its per-category spending breakdown,
// latest active entries, and the latest active entry date (PJ-15).
type ProjectDetail struct {
	Project       ProjectSummary
	Categories    []CategorySummary
	LatestEntries []Entry
	LatestEntryOn string // YYYY-MM-DD, empty when no active entries
}

// ProjectInput holds raw user-submitted fields for creating or updating a project.
type ProjectInput struct {
	Name   string
	Start  string // optional YYYY-MM-DD
	End    string // optional YYYY-MM-DD
	Budget string // optional rupee string parsed via internal/money
}

type validatedProjectInput struct {
	name        string
	storedStart string // YYYY-MM-DD 00:00:00.000Z or ""
	storedEnd   string // YYYY-MM-DD 00:00:00.000Z or ""
	budgetMinor int64
}

func normalizeProjectName(raw string) (string, Reason) {
	name := strings.TrimSpace(raw)
	if name == "" {
		return "", ReasonProjectNameRequired
	}
	if !utf8.ValidString(name) {
		return "", ReasonProjectNameInvalid
	}
	for _, r := range name {
		if unicode.IsControl(r) || r == '\u2028' || r == '\u2029' {
			return "", ReasonProjectNameInvalid
		}
	}
	if utf8.RuneCountInString(name) > MaxProjectNameLength {
		return "", ReasonProjectNameTooLong
	}
	return name, ""
}

func validateProjectInput(in ProjectInput) (validatedProjectInput, error) {
	var errs []FieldError
	var out validatedProjectInput

	if name, reason := normalizeProjectName(in.Name); reason != "" {
		errs = append(errs, FieldError{Field: "name", Reason: reason})
	} else {
		out.name = name
	}

	var startTime, endTime time.Time
	var hasStart, hasEnd bool

	if startStr := strings.TrimSpace(in.Start); startStr != "" {
		parsed, err := time.Parse(DateLayout, startStr)
		if err != nil || parsed.Format(DateLayout) != startStr {
			errs = append(errs, FieldError{Field: "start", Reason: ReasonDateInvalid})
		} else {
			startTime = parsed
			hasStart = true
			out.storedStart = startStr + " 00:00:00.000Z"
		}
	}

	if endStr := strings.TrimSpace(in.End); endStr != "" {
		parsed, err := time.Parse(DateLayout, endStr)
		if err != nil || parsed.Format(DateLayout) != endStr {
			errs = append(errs, FieldError{Field: "end", Reason: ReasonDateInvalid})
		} else {
			endTime = parsed
			hasEnd = true
			out.storedEnd = endStr + " 00:00:00.000Z"
		}
	}

	if hasStart && hasEnd && startTime.After(endTime) {
		errs = append(errs, FieldError{Field: "end", Reason: ReasonProjectDatesOrder})
	}

	if budgetStr := strings.TrimSpace(in.Budget); budgetStr != "" {
		minor, err := money.Parse(budgetStr)
		if err != nil {
			var pe *money.ParseError
			var mr money.Reason
			if errors.As(err, &pe) {
				mr = pe.Reason
			}
			errs = append(errs, FieldError{
				Field:       "budget",
				Reason:      ReasonProjectBudgetInvalid,
				MoneyReason: mr,
			})
		} else {
			out.budgetMinor = minor
		}
	}

	if len(errs) > 0 {
		return validatedProjectInput{}, &ValidationError{Fields: errs}
	}
	return out, nil
}

func trimDateString(raw string) string {
	raw = strings.TrimSpace(raw)
	if len(raw) >= 10 {
		return raw[:10]
	}
	return raw
}

func recordToProject(rec *core.Record) Project {
	status := ProjectStatus(rec.GetString("status"))
	if status == "" {
		status = ProjectStatusOpen
	}
	return Project{
		ID:          rec.Id,
		AccountID:   rec.GetString("account"),
		Name:        rec.GetString("name"),
		Start:       trimDateString(rec.GetString("start")),
		End:         trimDateString(rec.GetString("end")),
		BudgetMinor: int64(rec.GetInt("budget_minor")),
		Status:      status,
		Created:     rec.GetString("created"),
	}
}

func findProjectRecord(app core.App, accountID, id string) (*core.Record, error) {
	accountID = strings.TrimSpace(accountID)
	id = strings.TrimSpace(id)
	if accountID == "" || id == "" {
		return nil, ErrNotFound
	}
	rec, err := app.FindFirstRecordByFilter(
		"projects",
		"id = {:id} && account = {:account}",
		dbx.Params{"id": id, "account": accountID},
	)
	if err != nil || rec == nil {
		// Another account's project id returns the same not-found error (PJ-6).
		return nil, ErrNotFound
	}
	return rec, nil
}

// projectNameTaken reports whether another project of accountID already uses
// name, ignoring capitals via foldName. exceptID is skipped.
func projectNameTaken(app core.App, accountID, name, exceptID string) (bool, error) {
	var rows []struct {
		ID   string `db:"id"`
		Name string `db:"name"`
	}
	if err := app.DB().NewQuery(`SELECT id, name FROM projects WHERE account = {:account}`).
		Bind(dbx.Params{"account": accountID}).All(&rows); err != nil {
		return false, fmt.Errorf("check project name: %w", err)
	}
	want := foldName(name)
	for _, r := range rows {
		if r.ID != exceptID && foldName(r.Name) == want {
			return true, nil
		}
	}
	return false, nil
}

// ListProjects returns every project of accountID with its non-deleted spent
// total and entry count, ordered Open first then Closed, and by name (PJ-10, PJ-13).
func (s *Service) ListProjects(ctx context.Context, accountID string) ([]ProjectSummary, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	accountID = strings.TrimSpace(accountID)
	if accountID == "" {
		return []ProjectSummary{}, nil
	}

	var rows []struct {
		ID          string `db:"id"`
		AccountID   string `db:"account"`
		Name        string `db:"name"`
		Start       string `db:"start"`
		End         string `db:"end"`
		BudgetMinor int64  `db:"budget_minor"`
		Status      string `db:"status"`
		Created     string `db:"created"`
		SpentMinor  int64  `db:"spent_minor"`
		EntryCount  int    `db:"entry_count"`
	}
	if err := s.app.DB().NewQuery(`
		SELECT p.id, p.account, p.name, p.start, p.end, p.budget_minor, p.status, p.created,
		       COALESCE(s.spent_minor, 0) AS spent_minor,
		       COALESCE(s.entry_count, 0) AS entry_count
		FROM projects p
		LEFT JOIN (
			SELECT le.project AS project_id,
			       COALESCE(SUM(le.amount_minor), 0) AS spent_minor,
			       COUNT(*) AS entry_count
			FROM ledger_entries le
			WHERE le.account = {:account}
			  AND le.project != ''
			  AND le.direction = 'out'
			  AND (le.deleted_at = '' OR le.deleted_at IS NULL)
			GROUP BY le.project
		) s ON s.project_id = p.id
		WHERE p.account = {:account}
	`).Bind(dbx.Params{"account": accountID}).All(&rows); err != nil {
		return nil, fmt.Errorf("list projects: %w", err)
	}

	out := make([]ProjectSummary, len(rows))
	for i, r := range rows {
		status := ProjectStatus(r.Status)
		if status == "" {
			status = ProjectStatusOpen
		}
		out[i] = ProjectSummary{
			Project: Project{
				ID:          r.ID,
				AccountID:   r.AccountID,
				Name:        r.Name,
				Start:       trimDateString(r.Start),
				End:         trimDateString(r.End),
				BudgetMinor: r.BudgetMinor,
				Status:      status,
				Created:     r.Created,
			},
			SpentMinor: r.SpentMinor,
			EntryCount: r.EntryCount,
		}
	}

	sort.SliceStable(out, func(i, j int) bool {
		a, b := out[i], out[j]
		aOpen := a.Status == ProjectStatusOpen
		bOpen := b.Status == ProjectStatusOpen
		if aOpen != bOpen {
			return aOpen
		}
		fa, fb := foldName(a.Name), foldName(b.Name)
		if fa != fb {
			return fa < fb
		}
		return a.ID < b.ID
	})
	return out, nil
}

// ListOpenProjects returns the open projects of accountID sorted by name (PJ-7).
func (s *Service) ListOpenProjects(ctx context.Context, accountID string) ([]Project, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	accountID = strings.TrimSpace(accountID)
	if accountID == "" {
		return []Project{}, nil
	}

	var rows []struct {
		ID          string `db:"id"`
		AccountID   string `db:"account"`
		Name        string `db:"name"`
		Start       string `db:"start"`
		End         string `db:"end"`
		BudgetMinor int64  `db:"budget_minor"`
		Status      string `db:"status"`
		Created     string `db:"created"`
	}
	if err := s.app.DB().NewQuery(`
		SELECT id, account, name, start, end, budget_minor, status, created
		FROM projects
		WHERE account = {:account}
		  AND status = {:status}
	`).Bind(dbx.Params{
		"account": accountID,
		"status":  string(ProjectStatusOpen),
	}).All(&rows); err != nil {
		return nil, fmt.Errorf("list open projects: %w", err)
	}

	out := make([]Project, len(rows))
	for i, r := range rows {
		out[i] = Project{
			ID:          r.ID,
			AccountID:   r.AccountID,
			Name:        r.Name,
			Start:       trimDateString(r.Start),
			End:         trimDateString(r.End),
			BudgetMinor: r.BudgetMinor,
			Status:      ProjectStatusOpen,
			Created:     r.Created,
		}
	}

	sort.SliceStable(out, func(i, j int) bool {
		fa, fb := foldName(out[i].Name), foldName(out[j].Name)
		if fa != fb {
			return fa < fb
		}
		return out[i].ID < out[j].ID
	})
	return out, nil
}

// GetProject returns a single project belonging to accountID along with its
// spent total and count of non-deleted direction=out entries (PJ-6, PJ-10).
func (s *Service) GetProject(ctx context.Context, accountID, id string) (ProjectSummary, error) {
	if err := ctx.Err(); err != nil {
		return ProjectSummary{}, err
	}
	rec, err := findProjectRecord(s.app, accountID, id)
	if err != nil {
		return ProjectSummary{}, err
	}
	var agg struct {
		SpentMinor int64 `db:"spent_minor"`
		EntryCount int   `db:"entry_count"`
	}
	if err := s.app.DB().NewQuery(`
		SELECT COALESCE(SUM(le.amount_minor), 0) AS spent_minor,
		       COUNT(*) AS entry_count
		FROM ledger_entries le
		WHERE le.account = {:account}
		  AND le.project = {:project}
		  AND le.direction = 'out'
		  AND (le.deleted_at = '' OR le.deleted_at IS NULL)
	`).Bind(dbx.Params{
		"account": rec.GetString("account"),
		"project": rec.Id,
	}).One(&agg); err != nil {
		return ProjectSummary{}, fmt.Errorf("sum project entries: %w", err)
	}
	return ProjectSummary{
		Project:    recordToProject(rec),
		SpentMinor: agg.SpentMinor,
		EntryCount: agg.EntryCount,
	}, nil
}

// ProjectDetail returns a project belonging to accountID along with its spent
// total, entry count, per-category breakdown (only categories with spending,
// largest first), and up to latestLimit latest active direction=out entries (PJ-6, PJ-10, PJ-15).
func (s *Service) ProjectDetail(ctx context.Context, accountID, id string, latestLimit int) (ProjectDetail, error) {
	if err := ctx.Err(); err != nil {
		return ProjectDetail{}, err
	}
	rec, err := findProjectRecord(s.app, accountID, id)
	if err != nil {
		return ProjectDetail{}, err
	}
	if latestLimit <= 0 {
		latestLimit = ProjectDetailEntriesLimit
	}

	recAccount := rec.GetString("account")
	var catRows []struct {
		CategoryID   string `db:"category_id"`
		CategoryName string `db:"category_name"`
		TotalMinor   int64  `db:"total_minor"`
		Count        int    `db:"cnt"`
	}
	if err := s.app.DB().NewQuery(`
		SELECT le.category AS category_id,
		       COALESCE(c.name, '') AS category_name,
		       COALESCE(SUM(le.amount_minor), 0) AS total_minor,
		       COUNT(*) AS cnt
		FROM ledger_entries le
		LEFT JOIN categories c ON c.id = le.category AND c.account = le.account
		WHERE le.account = {:account}
		  AND le.project = {:project}
		  AND le.direction = 'out'
		  AND (le.deleted_at = '' OR le.deleted_at IS NULL)
		GROUP BY le.category, c.name
		HAVING COALESCE(SUM(le.amount_minor), 0) > 0
		ORDER BY total_minor DESC, LOWER(COALESCE(c.name, '')) ASC, COALESCE(c.name, '') ASC
	`).Bind(dbx.Params{
		"account": recAccount,
		"project": rec.Id,
	}).All(&catRows); err != nil {
		return ProjectDetail{}, fmt.Errorf("query project categories: %w", err)
	}

	var totalMinor int64
	var entryCount int
	for _, r := range catRows {
		totalMinor += r.TotalMinor
		entryCount += r.Count
	}

	var categories []CategorySummary
	if totalMinor > 0 && len(catRows) > 0 {
		categories = make([]CategorySummary, 0, len(catRows))
		for _, r := range catRows {
			categories = append(categories, CategorySummary{
				CategoryID:   r.CategoryID,
				CategoryName: r.CategoryName,
				TotalMinor:   r.TotalMinor,
				Count:        r.Count,
				Percent:      roundHalfUpPercent(r.TotalMinor, totalMinor),
			})
		}
	}

	var entryRows []entryRow
	if err := s.app.DB().NewQuery(`
		SELECT le.id, le.account, le.direction, le.amount_minor, le.currency,
		       le.category, COALESCE(c.name, '') AS category_name,
		       le.occurred_on, le.payment_method, le.note, le.receipt, le.bill, le.paid_due,
		       le.project, COALESCE(p.name, '') AS project_name,
		       le.tags, le.created, le.deleted_at
		FROM ledger_entries le
		LEFT JOIN categories c ON c.id = le.category AND c.account = le.account
		LEFT JOIN projects p ON p.id = le.project AND p.account = le.account
		WHERE le.account = {:account}
		  AND le.project = {:project}
		  AND le.direction = 'out'
		  AND (le.deleted_at = '' OR le.deleted_at IS NULL)
		ORDER BY le.occurred_on DESC, le.created DESC, le.id DESC
		LIMIT {:limit}
	`).Bind(dbx.Params{
		"account": recAccount,
		"project": rec.Id,
		"limit":   latestLimit,
	}).All(&entryRows); err != nil {
		return ProjectDetail{}, fmt.Errorf("list project latest entries: %w", err)
	}

	entries := make([]Entry, len(entryRows))
	for i, r := range entryRows {
		entries[i] = r.toEntry()
	}
	if err := attachEntryTags(s.app, recAccount, entryRows, entries); err != nil {
		return ProjectDetail{}, err
	}

	latestEntryOn := ""
	if len(entries) > 0 {
		latestEntryOn = entries[0].OccurredOn
	}

	return ProjectDetail{
		Project: ProjectSummary{
			Project:    recordToProject(rec),
			SpentMinor: totalMinor,
			EntryCount: entryCount,
		},
		Categories:    categories,
		LatestEntries: entries,
		LatestEntryOn: latestEntryOn,
	}, nil
}

// CreateProject validates and adds a new open project to accountID (PJ-1 to PJ-3).
func (s *Service) CreateProject(ctx context.Context, accountID string, in ProjectInput) (Project, error) {
	if err := ctx.Err(); err != nil {
		return Project{}, err
	}
	accountID = strings.TrimSpace(accountID)
	if accountID == "" {
		return Project{}, ErrNotFound
	}
	v, err := validateProjectInput(in)
	if err != nil {
		return Project{}, err
	}

	var out Project
	err = s.app.RunInTransaction(func(tx core.App) error {
		taken, err := projectNameTaken(tx, accountID, v.name, "")
		if err != nil {
			return err
		}
		if taken {
			return &ValidationError{Fields: []FieldError{{Field: "name", Reason: ReasonProjectNameDuplicate}}}
		}
		col, err := tx.FindCollectionByNameOrId("projects")
		if err != nil {
			return fmt.Errorf("find projects collection: %w", err)
		}
		rec := core.NewRecord(col)
		rec.Set("account", accountID)
		rec.Set("name", v.name)
		rec.Set("start", v.storedStart)
		rec.Set("end", v.storedEnd)
		rec.Set("budget_minor", v.budgetMinor)
		rec.Set("status", string(ProjectStatusOpen))
		if err := tx.Save(rec); err != nil {
			return fmt.Errorf("create project: %w", err)
		}
		out = recordToProject(rec)
		return nil
	})
	if err != nil {
		return Project{}, unwrapServiceError(err)
	}
	return out, nil
}

// UpdateProject renames or edits an existing project of accountID while
// keeping its status unchanged (PJ-1 to PJ-4, PJ-6).
func (s *Service) UpdateProject(ctx context.Context, accountID, id string, in ProjectInput) (Project, error) {
	if err := ctx.Err(); err != nil {
		return Project{}, err
	}
	if _, err := findProjectRecord(s.app, accountID, id); err != nil {
		return Project{}, err
	}
	v, err := validateProjectInput(in)
	if err != nil {
		return Project{}, err
	}

	var out Project
	err = s.app.RunInTransaction(func(tx core.App) error {
		rec, err := findProjectRecord(tx, accountID, id)
		if err != nil {
			return err
		}
		taken, err := projectNameTaken(tx, accountID, v.name, rec.Id)
		if err != nil {
			return err
		}
		if taken {
			return &ValidationError{Fields: []FieldError{{Field: "name", Reason: ReasonProjectNameDuplicate}}}
		}
		rec.Set("name", v.name)
		rec.Set("start", v.storedStart)
		rec.Set("end", v.storedEnd)
		rec.Set("budget_minor", v.budgetMinor)
		if err := tx.Save(rec); err != nil {
			return fmt.Errorf("update project: %w", err)
		}
		out = recordToProject(rec)
		return nil
	})
	if err != nil {
		return Project{}, unwrapServiceError(err)
	}
	return out, nil
}

// CloseProject marks a project of accountID as closed without altering its
// entries or bills (PJ-4, PJ-6). Closing an already-closed project is a no-op.
func (s *Service) CloseProject(ctx context.Context, accountID, id string) (Project, error) {
	return s.setProjectStatus(ctx, accountID, id, ProjectStatusClosed)
}

// ReopenProject marks a project of accountID as open again (PJ-4, PJ-6).
// Reopening an already-open project is a no-op.
func (s *Service) ReopenProject(ctx context.Context, accountID, id string) (Project, error) {
	return s.setProjectStatus(ctx, accountID, id, ProjectStatusOpen)
}

func (s *Service) setProjectStatus(ctx context.Context, accountID, id string, status ProjectStatus) (Project, error) {
	if err := ctx.Err(); err != nil {
		return Project{}, err
	}
	rec, err := findProjectRecord(s.app, accountID, id)
	if err != nil {
		return Project{}, err
	}
	if rec.GetString("status") != string(status) {
		rec.Set("status", string(status))
		if err := s.app.Save(rec); err != nil {
			return Project{}, fmt.Errorf("set project status: %w", err)
		}
	}
	return recordToProject(rec), nil
}

// DeleteProject deletes a project of accountID only when no ledger entry
// (including trashed entries) and no recurring bill references it; otherwise
// it returns ErrProjectInUse so callers can offer Close instead (PJ-5, PJ-6).
func (s *Service) DeleteProject(ctx context.Context, accountID, id string) (Project, error) {
	if err := ctx.Err(); err != nil {
		return Project{}, err
	}
	var deleted Project
	err := s.app.RunInTransaction(func(tx core.App) error {
		rec, err := findProjectRecord(tx, accountID, id)
		if err != nil {
			return err
		}

		var entryCount int
		if err := tx.DB().NewQuery(`
			SELECT COUNT(*)
			FROM ledger_entries
			WHERE account = {:account} AND project = {:project}
		`).Bind(dbx.Params{
			"account": rec.GetString("account"),
			"project": rec.Id,
		}).Row(&entryCount); err != nil {
			return fmt.Errorf("check project ledger entries: %w", err)
		}
		if entryCount > 0 {
			return &Error{Reason: ReasonProjectInUse, Detail: "ledger_entries"}
		}

		var billCount int
		if err := tx.DB().NewQuery(`
			SELECT COUNT(*)
			FROM recurring_bills
			WHERE account = {:account} AND project = {:project}
		`).Bind(dbx.Params{
			"account": rec.GetString("account"),
			"project": rec.Id,
		}).Row(&billCount); err != nil {
			return fmt.Errorf("check project recurring bills: %w", err)
		}
		if billCount > 0 {
			return &Error{Reason: ReasonProjectInUse, Detail: "recurring_bills"}
		}

		deleted = recordToProject(rec)
		if err := tx.Delete(rec); err != nil {
			return fmt.Errorf("delete project: %w", err)
		}
		return nil
	})
	if err != nil {
		return Project{}, unwrapServiceError(err)
	}
	return deleted, nil
}

// DashboardProjectsLimit is the number of open projects on the Dashboard card (DP-1).
const DashboardProjectsLimit = 3

// DashboardProject is one line of the Dashboard Open projects card (DP-2).
type DashboardProject struct {
	ID          string
	Name        string
	BudgetMinor int64  // integer paise; 0 when no budget
	SpentMinor  int64  // all-time, non-deleted direction=out, as on the Projects page
	LatestOn    string // YYYY-MM-DD of the latest active expense, empty when none
}

// DashboardProjects returns up to limit open projects of accountID for the
// Dashboard card (DP-1, DP-2). Projects with a budget come first, most used
// share of budget first (integer math, over budget above 100 percent); then
// projects without a budget, latest expense first (no expenses last). Ties go
// by folded name, then id. A limit of zero or less returns none.
func (s *Service) DashboardProjects(ctx context.Context, accountID string, limit int) ([]DashboardProject, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	accountID = strings.TrimSpace(accountID)
	if accountID == "" || limit <= 0 {
		return []DashboardProject{}, nil
	}
	var rows []struct {
		ID          string `db:"id"`
		Name        string `db:"name"`
		BudgetMinor int64  `db:"budget_minor"`
		Status      string `db:"status"`
		SpentMinor  int64  `db:"spent_minor"`
		LatestOn    string `db:"latest_on"`
	}
	if err := s.app.DB().NewQuery(`
		SELECT p.id, p.name, p.budget_minor, p.status,
		       COALESCE(s.spent_minor, 0) AS spent_minor,
		       COALESCE(s.latest_on, '') AS latest_on
		FROM projects p
		LEFT JOIN (
			SELECT le.project AS project_id,
			       COALESCE(SUM(le.amount_minor), 0) AS spent_minor,
			       MAX(le.occurred_on) AS latest_on
			FROM ledger_entries le
			WHERE le.account = {:account}
			  AND le.project != ''
			  AND le.direction = 'out'
			  AND (le.deleted_at = '' OR le.deleted_at IS NULL)
			GROUP BY le.project
		) s ON s.project_id = p.id
		WHERE p.account = {:account}
	`).Bind(dbx.Params{"account": accountID}).All(&rows); err != nil {
		return nil, fmt.Errorf("dashboard projects: %w", err)
	}
	out := make([]DashboardProject, 0, len(rows))
	for _, r := range rows {
		// A blank status counts as open, as in ListProjects.
		if st := ProjectStatus(r.Status); st != "" && st != ProjectStatusOpen {
			continue
		}
		out = append(out, DashboardProject{
			ID:          r.ID,
			Name:        r.Name,
			BudgetMinor: r.BudgetMinor,
			SpentMinor:  r.SpentMinor,
			LatestOn:    trimDateString(r.LatestOn),
		})
	}
	sort.SliceStable(out, func(i, j int) bool {
		a, b := out[i], out[j]
		aBud, bBud := a.BudgetMinor > 0, b.BudgetMinor > 0
		if aBud != bBud {
			return aBud
		}
		if aBud {
			ua := usedBasisPoints(BudgetLine{SpentMinor: a.SpentMinor, BudgetMinor: a.BudgetMinor})
			ub := usedBasisPoints(BudgetLine{SpentMinor: b.SpentMinor, BudgetMinor: b.BudgetMinor})
			if ua != ub {
				return ua > ub
			}
		} else if a.LatestOn != b.LatestOn {
			// ISO dates sort as text; an empty date (no expenses) sorts last.
			if a.LatestOn == "" || b.LatestOn == "" {
				return a.LatestOn != ""
			}
			return a.LatestOn > b.LatestOn
		}
		fa, fb := foldName(a.Name), foldName(b.Name)
		if fa != fb {
			return fa < fb
		}
		return a.ID < b.ID
	})
	if len(out) > limit {
		out = out[:limit]
	}
	return out, nil
}
