package ledger

import (
	"context"
	"database/sql"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/pocketbase/dbx"
	"github.com/pocketbase/pocketbase/core"
	"github.com/pocketbase/pocketbase/tools/filesystem"
	"github.com/pocketbase/pocketbase/tools/types"
	"github.com/vteial/nidhi-seermai/internal/money"
)

const (
	// DefaultPageSize is the server-side ledger pagination size (FR-9).
	DefaultPageSize = 25

	// DefaultRecentLimit is the number of recently added or edited expenses
	// shown on the Add page. The Dashboard card passes its own, smaller limit.
	DefaultRecentLimit = 10

	// MaxMonthsReturned caps the month selector list.
	MaxMonthsReturned = 36

	// MaxNoteLength is the maximum length of a trimmed expense note in runes.
	MaxNoteLength = 500

	// MaxRangeDays is the maximum inclusive calendar span (3 years) for a date range filter.
	MaxRangeDays = 1096

	// DateLayout is the calendar date format used in forms and filters.
	DateLayout = "2006-01-02"

	// MonthLayout is the year-month filter format.
	MonthLayout = "2006-01"
)

// ValidPaymentMethods lists allowed non-empty payment_method values (FR-1).
var ValidPaymentMethods = []string{"cash", "card", "upi", "other"}

// Input holds raw user-submitted fields for creating or updating an expense.
type Input struct {
	Amount        string
	CategoryID    string
	OccurredOn    string
	PaymentMethod string
	Note          string

	// AISourceText and AIConfidencePct are optional quick-add metadata (FR-AI8).
	// Only Create reads them, and only when AISourceText is non-empty after
	// trimming. They are untrusted: invalid values are ignored, never an error.
	AISourceText    string
	AIConfidencePct int

	// Receipt attaches (Create) or replaces (Update) the receipt file. It is
	// validated by content before anything is stored. RemoveReceipt removes the
	// current receipt on Update; a Receipt given together with it wins.
	Receipt       *filesystem.File
	RemoveReceipt bool

	// BillID optionally links a created expense to an active, non-deleted
	// recurring bill belonging to the same account. Update preserves any
	// existing link. PaidDue (YYYY-MM-DD) is valid only together with BillID
	// (otherwise ignored with no error); Update never changes paid_due.
	BillID  string
	PaidDue string

	// Tags lists optional tag names (0..5 after deduplication). Unknown names are
	// created in the same transaction as the entry.
	Tags []string

	// ProjectID optionally links the expense to an open project belonging to the
	// same account (PJ-7). On Update, an existing closed project may be kept
	// unchanged, while a closed project cannot be newly assigned (PJ-8).
	ProjectID string
}

// Entry represents an expense row belonging to an account.
type Entry struct {
	ID            string
	AccountID     string
	Direction     string
	AmountMinor   int64
	Currency      string
	CategoryID    string
	CategoryName  string
	OccurredOn    string // YYYY-MM-DD
	PaymentMethod string
	Note          string
	ReceiptName   string // stored filename; empty when the entry has no receipt
	BillID        string // linked recurring bill id, empty when unlinked
	PaidDue       string // YYYY-MM-DD bill due date paid, empty unless set by Mark paid
	ProjectID     string // linked project id, empty when unlinked
	ProjectName   string
	Tags          []Tag
	Created       string
	DeletedAt     string
}

// Category represents an account-scoped category option.
type Category struct {
	ID       string
	Name     string
	Archived bool
	// MonthlyBudgetMinor is the optional monthly budget in paise; 0 means no
	// budget (CB-1).
	MonthlyBudgetMinor int64
}

// ProjectFilterNone matches ledger entries with no project assigned (PJ-11).
const ProjectFilterNone = "none"

// ListFilter narrows Ledger listing and total queries.
type ListFilter struct {
	Month      string // YYYY-MM; defaults to current month in APP_TZ when empty (ignored when From or To is set)
	From       string // YYYY-MM-DD; optional inclusive lower date bound
	To         string // YYYY-MM-DD; optional inclusive upper date bound
	CategoryID string // optional
	TagID      string // optional
	ProjectID  string // optional: project ID, ProjectFilterNone ("none") for unlinked entries, or "" for all
	Query      string // optional case-insensitive substring match on note
	// MinMinor and MaxMinor are optional inclusive amount bounds in paise (AM-1, AM-2).
	// nil means "no bound", which differs from a bound of 0.
	MinMinor *int64
	MaxMinor *int64
	Sort     string // "asc" lists oldest first; anything else lists newest first (OOR-039)
}

// Sort directions for the Ledger list (OOR-039, LF-10).
const (
	SortDesc = "desc"
	SortAsc  = "asc"
)

// NormalizeSort returns SortAsc for "asc" and SortDesc for any other value.
func NormalizeSort(s string) string {
	if strings.TrimSpace(s) == SortAsc {
		return SortAsc
	}
	return SortDesc
}

// ListResult holds one page of ledger entries, the next keyset cursor (if any),
// the resolved month, and the total amount in paise across the entire filter.
type ListResult struct {
	Entries    []Entry
	NextCursor string
	TotalMinor int64
	// Count is the number of entries matching the whole filter (not one page).
	Count int
	Month string
}

type pageCursor struct {
	OccurredOn string `json:"o"`
	Created    string `json:"c"`
	ID         string `json:"i"`
	// Dir is the sort direction the cursor was made for. Empty means newest
	// first (cursors made before OOR-039 and the CSV export have no direction).
	Dir string `json:"d,omitempty"`
}

// Service implements account-scoped expense business logic over PocketBase.
type Service struct {
	app core.App
	loc *time.Location
	now func() time.Time
}

// New constructs a ledger Service using loc for "today" and month calculations.
func New(app core.App, loc *time.Location) *Service {
	if loc == nil {
		loc = time.UTC
	}
	return &Service{
		app: app,
		loc: loc,
		now: time.Now,
	}
}

// WithNow overrides the clock function (primarily for deterministic timezone tests).
func (s *Service) WithNow(fn func() time.Time) *Service {
	if fn != nil {
		s.now = fn
	}
	return s
}

// Today returns today's calendar date (YYYY-MM-DD) in APP_TZ.
func (s *Service) Today() string {
	return s.now().In(s.loc).Format(DateLayout)
}

// CurrentMonth returns the current year-month (YYYY-MM) in APP_TZ.
func (s *Service) CurrentMonth() string {
	return s.now().In(s.loc).Format(MonthLayout)
}

// ResolveRange turns a request filter into an explicit date range (OOR-039,
// LF-1 and LF-5). It leaves Month empty on the result.
//   - From or To set: the range wins and Month is dropped; a single bound stays
//     open-ended on its other side.
//   - Otherwise a valid Month becomes its first and last day.
//   - Otherwise the range is the whole current month in APP_TZ.
//
// An invalid Month returns ErrMonthInvalid.
func (s *Service) ResolveRange(f ListFilter) (ListFilter, error) {
	f.From = strings.TrimSpace(f.From)
	f.To = strings.TrimSpace(f.To)
	month := strings.TrimSpace(f.Month)
	f.Month = ""
	if f.From != "" || f.To != "" {
		return f, nil
	}
	if month == "" {
		month = s.CurrentMonth()
	}
	t, err := time.Parse(MonthLayout, month)
	if err != nil || t.Format(MonthLayout) != month {
		return f, &Error{Reason: ReasonMonthInvalid, Detail: month}
	}
	f.From = t.Format(DateLayout)
	f.To = t.AddDate(0, 1, -1).Format(DateLayout)
	return f, nil
}

// Clock returns the service's current time in APP_TZ (uses the WithNow seam).
func (s *Service) Clock() time.Time {
	return s.now().In(s.loc)
}

type validatedInput struct {
	amountMinor  int64
	categoryID   string
	categoryName string
	occurredDate string // YYYY-MM-DD
	storedDate   string // YYYY-MM-DD 00:00:00.000Z
	payment      string
	note         string
	receipt      *filesystem.File // validated, renamed copy; nil when none given
	billID       string
	paidDue      string
	projectID    string
	projectName  string
	tagNames     []string
}

func (s *Service) validateInput(accountID string, in Input, existingProjectID string) (validatedInput, error) {
	var errs []FieldError
	var out validatedInput

	// 1. Amount (integer paise via internal/money, zero floats).
	minor, err := money.Parse(in.Amount)
	if err != nil {
		var pe *money.ParseError
		var mr money.Reason
		if errors.As(err, &pe) {
			mr = pe.Reason
		}
		errs = append(errs, FieldError{
			Field:       "amount",
			Reason:      ReasonInvalidAmount,
			MoneyReason: mr,
		})
	} else {
		out.amountMinor = minor
	}

	// 2. Category (must belong to same account and must not be archived).
	catID := strings.TrimSpace(in.CategoryID)
	if catID == "" {
		errs = append(errs, FieldError{Field: "category", Reason: ReasonCategoryRequired})
	} else {
		cat, err := s.app.FindFirstRecordByFilter(
			"categories",
			"id = {:id} && account = {:account}",
			dbx.Params{"id": catID, "account": accountID},
		)
		if err != nil || cat == nil {
			// A category ID from another account behaves identically to a nonexistent one.
			errs = append(errs, FieldError{Field: "category", Reason: ReasonCategoryInvalid})
		} else if cat.GetBool("archived") {
			errs = append(errs, FieldError{Field: "category", Reason: ReasonCategoryArchived})
		} else {
			out.categoryID = cat.Id
			out.categoryName = cat.GetString("name")
		}
	}

	// 3. OccurredOn (calendar date YYYY-MM-DD, stored at 00:00:00Z; future dates allowed).
	dateStr := strings.TrimSpace(in.OccurredOn)
	if dateStr == "" {
		errs = append(errs, FieldError{Field: "occurred_on", Reason: ReasonDateRequired})
	} else if parsed, err := time.Parse(DateLayout, dateStr); err != nil || parsed.Format(DateLayout) != dateStr {
		errs = append(errs, FieldError{Field: "occurred_on", Reason: ReasonDateInvalid})
	} else {
		out.occurredDate = dateStr
		out.storedDate = dateStr + " 00:00:00.000Z"
	}

	// 4. PaymentMethod (optional: blank, cash, card, upi, other).
	pm := strings.TrimSpace(in.PaymentMethod)
	if pm != "" && !slices.Contains(ValidPaymentMethods, pm) {
		errs = append(errs, FieldError{Field: "payment_method", Reason: ReasonPaymentMethodInvalid})
	} else {
		out.payment = pm
	}

	// 5. Note (optional, trimmed, max 500 runes).
	note := strings.TrimSpace(in.Note)
	if utf8.RuneCountInString(note) > MaxNoteLength {
		errs = append(errs, FieldError{Field: "note", Reason: ReasonNoteTooLong})
	} else {
		out.note = note
	}

	// 6. Receipt (optional): validated by content before anything is stored.
	if in.Receipt != nil {
		file, reason := validateReceipt(in.Receipt)
		if reason != "" {
			errs = append(errs, FieldError{Field: "receipt", Reason: reason})
		} else {
			out.receipt = file
		}
	}

	// 7. Bill (optional; must belong to same account and not be deleted).
	// PaidDue is valid only together with BillID (otherwise ignored with no error).
	if billID := strings.TrimSpace(in.BillID); billID != "" {
		bill, err := s.app.FindFirstRecordByFilter(
			"recurring_bills",
			"id = {:id} && account = {:account} && deleted_at = ''",
			dbx.Params{"id": billID, "account": accountID},
		)
		if err != nil || bill == nil {
			errs = append(errs, FieldError{Field: "bill", Reason: ReasonNotFound})
		} else {
			out.billID = bill.Id
		}
		if paidDue := strings.TrimSpace(in.PaidDue); paidDue != "" {
			if parsed, err := time.Parse(DateLayout, paidDue); err != nil || parsed.Format(DateLayout) != paidDue {
				errs = append(errs, FieldError{Field: "paid_due", Reason: ReasonDateInvalid})
			} else {
				out.paidDue = paidDue
			}
		}
	}

	// 8. Tags (optional; 0..5 unique names per entry, validated per TG-1/TG-2).
	if tagNames, tagReason := normalizeEntryTagNames(in.Tags); tagReason != "" {
		errs = append(errs, FieldError{Field: "tags", Reason: tagReason})
	} else {
		out.tagNames = tagNames
	}

	// 9. Project (optional; must belong to same account, and a closed project
	// cannot be newly assigned, while an existing closed link stays valid).
	if projID := strings.TrimSpace(in.ProjectID); projID != "" {
		proj, err := s.app.FindFirstRecordByFilter(
			"projects",
			"id = {:id} && account = {:account}",
			dbx.Params{"id": projID, "account": accountID},
		)
		if err != nil || proj == nil {
			errs = append(errs, FieldError{Field: "project", Reason: ReasonProjectInvalid})
		} else if proj.GetString("status") == string(ProjectStatusClosed) && proj.Id != existingProjectID {
			errs = append(errs, FieldError{Field: "project", Reason: ReasonProjectClosed})
		} else {
			out.projectID = proj.Id
			out.projectName = proj.GetString("name")
		}
	}

	if len(errs) > 0 {
		return validatedInput{}, &ValidationError{Fields: errs}
	}

	return out, nil
}

// Create validates and inserts a new V1 expense (direction=out, currency=INR, source=manual).
// Any unknown tags are created in the same transaction as the entry (TG-3).
func (s *Service) Create(ctx context.Context, accountID, userID string, in Input) (Entry, error) {
	if err := ctx.Err(); err != nil {
		return Entry{}, err
	}

	v, err := s.validateInput(accountID, in, "")
	if err != nil {
		return Entry{}, err
	}

	var created Entry
	err = s.app.RunInTransaction(func(tx core.App) error {
		col, err := tx.FindCollectionByNameOrId("ledger_entries")
		if err != nil {
			return fmt.Errorf("find ledger_entries collection: %w", err)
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
		if v.billID != "" {
			rec.Set("bill", v.billID)
			if v.paidDue != "" {
				rec.Set("paid_due", v.paidDue)
			}
		}
		if v.projectID != "" {
			rec.Set("project", v.projectID)
		}

		if v.receipt != nil {
			rec.Set("receipt", v.receipt)
		}

		if text, ok := validAISourceText(in.AISourceText); ok {
			rec.Set("ai_source_text", text)
			if in.AIConfidencePct >= 0 && in.AIConfidencePct <= 100 {
				// Percent to a 0..1 number with two decimals; this is metadata, not money.
				rec.Set("ai_confidence", float64(in.AIConfidencePct)/100)
			}
		}

		if err := tx.Save(rec); err != nil {
			if isReceiptFieldError(err) {
				return receiptTypeError()
			}
			return fmt.Errorf("save ledger entry: %w", err)
		}

		var tags []Tag
		if len(v.tagNames) > 0 {
			tags, err = resolveOrCreateTags(tx, accountID, v.tagNames)
			if err != nil {
				return err
			}
			tagIDs := make([]string, len(tags))
			for i, t := range tags {
				tagIDs[i] = t.ID
			}
			if err := verifyTagOwnership(tx, accountID, tagIDs); err != nil {
				return err
			}
			rec.Set("tags", tagIDs)
			if err := tx.Save(rec); err != nil {
				return fmt.Errorf("link entry tags: %w", err)
			}
			sortTags(tags)
		}

		created = recordToEntry(rec, v.categoryName, v.projectName, tags)
		return nil
	})
	if err != nil {
		return Entry{}, unwrapServiceError(err)
	}
	return created, nil
}

// validAISourceText trims the quick-add text and reports whether it can be
// retained: non-empty, valid UTF-8 and at most MaxNoteLength runes.
func validAISourceText(raw string) (string, bool) {
	text := strings.TrimSpace(raw)
	if text == "" || !utf8.ValidString(text) || utf8.RuneCountInString(text) > MaxNoteLength {
		return "", false
	}
	return text, true
}

// Get fetches a single active (non-deleted) expense scoped to accountID.
func (s *Service) Get(ctx context.Context, accountID, id string) (Entry, error) {
	return s.getEntry(ctx, accountID, id, false)
}

// GetIncludingDeleted fetches a single expense (active or trashed) scoped to accountID.
func (s *Service) GetIncludingDeleted(ctx context.Context, accountID, id string) (Entry, error) {
	return s.getEntry(ctx, accountID, id, true)
}

func (s *Service) getEntry(ctx context.Context, accountID, id string, includeDeleted bool) (Entry, error) {
	if err := ctx.Err(); err != nil {
		return Entry{}, err
	}

	where := `le.id = {:id} AND le.account = {:account}`
	if !includeDeleted {
		where += ` AND (le.deleted_at = '' OR le.deleted_at IS NULL)`
	}

	var row entryRow
	err := s.app.DB().NewQuery(`
		SELECT le.id, le.account, le.direction, le.amount_minor, le.currency,
		       le.category, COALESCE(c.name, '') AS category_name,
		       le.occurred_on, le.payment_method, le.note, le.receipt, le.bill, le.paid_due,
		       le.project, COALESCE(p.name, '') AS project_name,
		       le.tags, le.created, le.deleted_at
		FROM ledger_entries le
		LEFT JOIN categories c ON c.id = le.category AND c.account = le.account
		LEFT JOIN projects p ON p.id = le.project AND p.account = le.account
		WHERE ` + where + `
		LIMIT 1
	`).Bind(dbx.Params{
		"id":      id,
		"account": accountID,
	}).One(&row)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return Entry{}, ErrNotFound
		}
		return Entry{}, fmt.Errorf("get ledger entry: %w", err)
	}

	entries := []Entry{row.toEntry()}
	if err := attachEntryTags(s.app, accountID, []entryRow{row}, entries); err != nil {
		return Entry{}, err
	}
	return entries[0], nil
}

// Update validates and updates an active expense belonging to accountID.
func (s *Service) Update(ctx context.Context, accountID, id string, in Input) (Entry, error) {
	if err := ctx.Err(); err != nil {
		return Entry{}, err
	}

	existingRec, err := findActiveLedgerRecord(s.app, accountID, id)
	if err != nil {
		return Entry{}, err
	}

	v, err := s.validateInput(accountID, func() Input {
		in.BillID = ""
		in.PaidDue = ""
		return in
	}(), existingRec.GetString("project"))
	if err != nil {
		return Entry{}, err
	}

	var updated Entry
	err = s.app.RunInTransaction(func(tx core.App) error {
		rec, err := findActiveLedgerRecord(tx, accountID, id)
		if err != nil {
			return err
		}

		var tags []Tag
		tagIDs := []string{}
		if len(v.tagNames) > 0 {
			tags, err = resolveOrCreateTags(tx, accountID, v.tagNames)
			if err != nil {
				return err
			}
			tagIDs = make([]string, len(tags))
			for i, t := range tags {
				tagIDs[i] = t.ID
			}
			if err := verifyTagOwnership(tx, accountID, tagIDs); err != nil {
				return err
			}
			sortTags(tags)
		}

		rec.Set("amount_minor", v.amountMinor)
		rec.Set("category", v.categoryID)
		rec.Set("occurred_on", v.storedDate)
		rec.Set("payment_method", v.payment)
		rec.Set("note", v.note)
		rec.Set("project", v.projectID)
		rec.Set("tags", tagIDs)
		switch {
		case v.receipt != nil:
			rec.Set("receipt", v.receipt) // replacement wins over RemoveReceipt
		case in.RemoveReceipt:
			rec.Set("receipt", nil)
		}

		if err := tx.Save(rec); err != nil {
			if isReceiptFieldError(err) {
				return receiptTypeError()
			}
			return fmt.Errorf("update ledger entry: %w", err)
		}

		updated = recordToEntry(rec, v.categoryName, v.projectName, tags)
		return nil
	})
	if err != nil {
		return Entry{}, unwrapServiceError(err)
	}
	return updated, nil
}

// SoftDelete marks an active expense as deleted by setting deleted_at to now.
func (s *Service) SoftDelete(ctx context.Context, accountID, id string) (Entry, error) {
	if err := ctx.Err(); err != nil {
		return Entry{}, err
	}

	entry, err := s.Get(ctx, accountID, id)
	if err != nil {
		return Entry{}, err
	}

	rec, err := findActiveLedgerRecord(s.app, accountID, id)
	if err != nil {
		return Entry{}, err
	}

	nowDT := types.NowDateTime()
	rec.Set("deleted_at", nowDT)
	if err := s.app.Save(rec); err != nil {
		return Entry{}, fmt.Errorf("soft-delete ledger entry: %w", err)
	}

	entry.DeletedAt = nowDT.String()
	return entry, nil
}

// Restore clears deleted_at on an expense belonging to accountID.
func (s *Service) Restore(ctx context.Context, accountID, id string) (Entry, error) {
	if err := ctx.Err(); err != nil {
		return Entry{}, err
	}

	rec, err := s.app.FindFirstRecordByFilter(
		"ledger_entries",
		"id = {:id} && account = {:account}",
		dbx.Params{"id": id, "account": accountID},
	)
	if err != nil || rec == nil {
		return Entry{}, ErrNotFound
	}

	rec.Set("deleted_at", "")
	if err := s.app.Save(rec); err != nil {
		return Entry{}, fmt.Errorf("restore ledger entry: %w", err)
	}

	return s.Get(ctx, accountID, id)
}

// List returns one keyset-paged slice of non-deleted expenses matching filter,
// plus TotalMinor computed across ALL matching rows (not just the visible page).
func (s *Service) List(ctx context.Context, accountID string, filter ListFilter, cursor string, limit int) (ListResult, error) {
	if err := ctx.Err(); err != nil {
		return ListResult{}, err
	}

	if limit <= 0 {
		limit = DefaultPageSize
	}

	from := strings.TrimSpace(filter.From)
	to := strings.TrimSpace(filter.To)
	var month string
	if from == "" && to == "" {
		month = strings.TrimSpace(filter.Month)
		if month == "" {
			month = s.CurrentMonth()
		}
	}

	baseWhere, params, err := buildLedgerWhere(accountID, month, from, to, filter.CategoryID, filter.TagID, filter.ProjectID, filter.Query, filter.MinMinor, filter.MaxMinor)
	if err != nil {
		return ListResult{}, err
	}

	// Total across the entire filter (independent of cursor and page size).
	var totalRow struct {
		Total int64 `db:"total"`
		Count int   `db:"n"`
	}
	if err := s.app.DB().NewQuery(
		"SELECT COALESCE(SUM(le.amount_minor), 0) AS total, COUNT(*) AS n FROM ledger_entries le WHERE " + baseWhere,
	).Bind(params).One(&totalRow); err != nil {
		return ListResult{}, fmt.Errorf("sum ledger entries: %w", err)
	}

	// Apply keyset cursor for the page query.
	sortDir := NormalizeSort(filter.Sort)
	orderDir := "DESC"
	if sortDir == SortAsc {
		orderDir = "ASC"
	}
	var curPtr *pageCursor
	if trimmedCur := strings.TrimSpace(cursor); trimmedCur != "" {
		cur, err := decodeCursor(trimmedCur)
		if err != nil {
			return ListResult{}, err
		}
		// A cursor made for the other direction is refused like any invalid
		// cursor. A cursor with no direction counts as newest first.
		curDir := cur.Dir
		if curDir == "" {
			curDir = SortDesc
		}
		if curDir != sortDir {
			return ListResult{}, &Error{Reason: ReasonCursorInvalid, Detail: "cursor direction"}
		}
		curPtr = &cur
	}
	pageWhere, pageParams := applyKeysetCursor(baseWhere, params, curPtr)
	pageParams["limit"] = limit + 1

	var rows []entryRow
	if err := s.app.DB().NewQuery(`
		SELECT le.id, le.account, le.direction, le.amount_minor, le.currency,
		       le.category, COALESCE(c.name, '') AS category_name,
		       le.occurred_on, le.payment_method, le.note, le.receipt, le.bill, le.paid_due,
		       le.project, COALESCE(p.name, '') AS project_name,
		       le.tags, le.created, le.deleted_at
		FROM ledger_entries le
		LEFT JOIN categories c ON c.id = le.category AND c.account = le.account
		LEFT JOIN projects p ON p.id = le.project AND p.account = le.account
		WHERE ` + pageWhere + `
		ORDER BY le.occurred_on ` + orderDir + `, le.created ` + orderDir + `, le.id ` + orderDir + `
		LIMIT {:limit}
	`).Bind(pageParams).All(&rows); err != nil {
		return ListResult{}, fmt.Errorf("list ledger entries: %w", err)
	}

	var nextCursor string
	if len(rows) > limit {
		rows = rows[:limit]
		last := rows[limit-1]
		nextCursor = encodeCursor(pageCursor{
			OccurredOn: last.OccurredOn,
			Created:    last.Created,
			ID:         last.ID,
			Dir:        sortDir,
		})
	}

	entries := make([]Entry, len(rows))
	for i, r := range rows {
		entries[i] = r.toEntry()
	}
	if err := attachEntryTags(s.app, accountID, rows, entries); err != nil {
		return ListResult{}, err
	}

	return ListResult{
		Entries:    entries,
		NextCursor: nextCursor,
		TotalMinor: totalRow.Total,
		Count:      totalRow.Count,
		Month:      month,
	}, nil
}

// Recent returns the active expenses of accountID across all months that were
// last added or edited, newest first (ordered by the autodate field updated,
// not by expense date).
func (s *Service) Recent(ctx context.Context, accountID string, limit int) ([]Entry, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if limit <= 0 {
		limit = DefaultRecentLimit
	}

	var rows []entryRow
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
		  AND (le.deleted_at = '' OR le.deleted_at IS NULL)
		ORDER BY le.updated DESC, le.created DESC, le.id DESC
		LIMIT {:limit}
	`).Bind(dbx.Params{
		"account": accountID,
		"limit":   limit,
	}).All(&rows); err != nil {
		return nil, fmt.Errorf("list recent ledger entries: %w", err)
	}

	entries := make([]Entry, len(rows))
	for i, r := range rows {
		entries[i] = r.toEntry()
	}
	if err := attachEntryTags(s.app, accountID, rows, entries); err != nil {
		return nil, err
	}
	return entries, nil
}

// Months returns distinct YYYY-MM months that have active entries for accountID,
// always including the current month in APP_TZ, sorted newest first and capped at 36.
func (s *Service) Months(ctx context.Context, accountID string) ([]string, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}

	var rows []struct {
		Month string `db:"m"`
	}
	if err := s.app.DB().NewQuery(`
		SELECT DISTINCT substr(occurred_on, 1, 7) AS m
		FROM ledger_entries
		WHERE account = {:account}
		  AND (deleted_at = '' OR deleted_at IS NULL)
		  AND length(occurred_on) >= 7
		ORDER BY m DESC
		LIMIT {:limit}
	`).Bind(dbx.Params{
		"account": accountID,
		"limit":   MaxMonthsReturned,
	}).All(&rows); err != nil {
		return nil, fmt.Errorf("list ledger months: %w", err)
	}

	curMonth := s.CurrentMonth()
	seen := map[string]bool{curMonth: true}
	months := []string{curMonth}

	for _, r := range rows {
		if r.Month == "" || seen[r.Month] {
			continue
		}
		seen[r.Month] = true
		months = append(months, r.Month)
	}

	slices.SortFunc(months, func(a, b string) int {
		return strings.Compare(b, a) // descending (newest first)
	})

	if len(months) > MaxMonthsReturned {
		months = months[:MaxMonthsReturned]
	}

	return months, nil
}

// Categories returns active (non-archived) categories for accountID,
// sorted alphabetically (case-insensitive) with "Other" last.
func (s *Service) Categories(ctx context.Context, accountID string) ([]Category, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}

	var rows []struct {
		ID                 string `db:"id"`
		Name               string `db:"name"`
		Archived           bool   `db:"archived"`
		MonthlyBudgetMinor int64  `db:"monthly_budget_minor"`
	}
	if err := s.app.DB().NewQuery(`
		SELECT id, name, archived, COALESCE(monthly_budget_minor, 0) AS monthly_budget_minor
		FROM categories
		WHERE account = {:account}
		  AND archived = FALSE
		ORDER BY CASE WHEN LOWER(name) = 'other' THEN 1 ELSE 0 END, LOWER(name) ASC
	`).Bind(dbx.Params{
		"account": accountID,
	}).All(&rows); err != nil {
		return nil, fmt.Errorf("list categories: %w", err)
	}

	cats := make([]Category, len(rows))
	for i, r := range rows {
		cats[i] = Category{
			ID:                 r.ID,
			Name:               r.Name,
			Archived:           r.Archived,
			MonthlyBudgetMinor: r.MonthlyBudgetMinor,
		}
	}
	return cats, nil
}

func (s *Service) findActiveRecord(accountID, id string) (*core.Record, error) {
	return findActiveLedgerRecord(s.app, accountID, id)
}

func findActiveLedgerRecord(app core.App, accountID, id string) (*core.Record, error) {
	rec, err := app.FindFirstRecordByFilter(
		"ledger_entries",
		"id = {:id} && account = {:account} && deleted_at = ''",
		dbx.Params{"id": id, "account": accountID},
	)
	if err != nil || rec == nil {
		return nil, ErrNotFound
	}
	return rec, nil
}

type entryRow struct {
	ID            string `db:"id"`
	AccountID     string `db:"account"`
	Direction     string `db:"direction"`
	AmountMinor   int64  `db:"amount_minor"`
	Currency      string `db:"currency"`
	CategoryID    string `db:"category"`
	CategoryName  string `db:"category_name"`
	OccurredOn    string `db:"occurred_on"`
	PaymentMethod string `db:"payment_method"`
	Note          string `db:"note"`
	Receipt       string `db:"receipt"`
	BillID        string `db:"bill"`
	PaidDue       string `db:"paid_due"`
	ProjectID     string `db:"project"`
	ProjectName   string `db:"project_name"`
	TagsJSON      string `db:"tags"`
	Created       string `db:"created"`
	DeletedAt     string `db:"deleted_at"`
}

func (r entryRow) toEntry() Entry {
	occ := r.OccurredOn
	if len(occ) >= 10 {
		occ = occ[:10]
	}
	return Entry{
		ID:            r.ID,
		AccountID:     r.AccountID,
		Direction:     r.Direction,
		AmountMinor:   r.AmountMinor,
		Currency:      r.Currency,
		CategoryID:    r.CategoryID,
		CategoryName:  r.CategoryName,
		OccurredOn:    occ,
		PaymentMethod: r.PaymentMethod,
		Note:          r.Note,
		ReceiptName:   r.Receipt,
		BillID:        r.BillID,
		PaidDue:       r.PaidDue,
		ProjectID:     r.ProjectID,
		ProjectName:   r.ProjectName,
		Created:       r.Created,
		DeletedAt:     r.DeletedAt,
	}
}

func recordToEntry(rec *core.Record, categoryName, projectName string, tags []Tag) Entry {
	occ := rec.GetString("occurred_on")
	if len(occ) >= 10 {
		occ = occ[:10]
	}
	return Entry{
		ID:            rec.Id,
		AccountID:     rec.GetString("account"),
		Direction:     rec.GetString("direction"),
		AmountMinor:   int64(rec.GetInt("amount_minor")),
		Currency:      rec.GetString("currency"),
		CategoryID:    rec.GetString("category"),
		CategoryName:  categoryName,
		OccurredOn:    occ,
		PaymentMethod: rec.GetString("payment_method"),
		Note:          rec.GetString("note"),
		ReceiptName:   rec.GetString("receipt"),
		BillID:        rec.GetString("bill"),
		PaidDue:       rec.GetString("paid_due"),
		ProjectID:     rec.GetString("project"),
		ProjectName:   projectName,
		Tags:          tags,
		Created:       rec.GetString("created"),
		DeletedAt:     rec.GetString("deleted_at"),
	}
}

// ValidateDateRange checks optional YYYY-MM-DD calendar date bounds.
// When both are non-empty, From must not be after To and the inclusive span
// must not exceed MaxRangeDays (1,096 days).
func ValidateDateRange(from, to string) error {
	from = strings.TrimSpace(from)
	to = strings.TrimSpace(to)
	if from == "" && to == "" {
		return nil
	}

	var fromTime, toTime time.Time
	if from != "" {
		t, err := time.Parse(DateLayout, from)
		if err != nil || t.Format(DateLayout) != from {
			return &Error{Reason: ReasonRangeFromInvalid, Detail: from}
		}
		fromTime = t
	}
	if to != "" {
		t, err := time.Parse(DateLayout, to)
		if err != nil || t.Format(DateLayout) != to {
			return &Error{Reason: ReasonRangeToInvalid, Detail: to}
		}
		toTime = t
	}
	if from != "" && to != "" {
		if fromTime.After(toTime) {
			return &Error{Reason: ReasonRangeOrder, Detail: from + ".." + to}
		}
		if !toTime.Before(fromTime.AddDate(0, 0, MaxRangeDays)) {
			return &Error{Reason: ReasonRangeTooWide, Detail: from + ".." + to}
		}
	}
	return nil
}

// buildLedgerWhere builds the shared WHERE clause and bound parameters for
// non-deleted expense (direction = 'out') listing and CSV export queries.
func buildLedgerWhere(accountID, month, from, to, categoryID, tagID, projectID, query string, minMinor, maxMinor *int64) (string, dbx.Params, error) {
	where := []string{
		"le.account = {:account}",
		"le.direction = 'out'",
		"(le.deleted_at = '' OR le.deleted_at IS NULL)",
	}
	params := dbx.Params{
		"account": accountID,
	}

	from = strings.TrimSpace(from)
	to = strings.TrimSpace(to)
	if from != "" || to != "" {
		if err := ValidateDateRange(from, to); err != nil {
			return "", nil, err
		}
		if from != "" {
			where = append(where, "le.occurred_on >= {:rangeStart}")
			params["rangeStart"] = from
		}
		if to != "" {
			where = append(where, "le.occurred_on <= {:rangeEnd}")
			params["rangeEnd"] = to + " 23:59:59.999Z"
		}
	} else if month != "" {
		monthStart, monthEnd, err := monthBounds(month)
		if err != nil {
			return "", nil, err
		}
		where = append(where, "le.occurred_on >= {:monthStart}", "le.occurred_on < {:monthEnd}")
		params["monthStart"] = monthStart
		params["monthEnd"] = monthEnd
	}

	if catID := strings.TrimSpace(categoryID); catID != "" {
		where = append(where, "le.category = {:category}")
		params["category"] = catID
	}

	if tID := strings.TrimSpace(tagID); tID != "" {
		where = append(where, "EXISTS (SELECT 1 FROM json_each(le.tags) WHERE value = {:tag}) AND EXISTS (SELECT 1 FROM tags t WHERE t.id = {:tag} AND t.account = le.account)")
		params["tag"] = tID
	}

	if pID := strings.TrimSpace(projectID); pID != "" {
		if pID == ProjectFilterNone {
			where = append(where, "(le.project = '' OR le.project IS NULL)")
		} else {
			where = append(where, "le.project = {:project} AND EXISTS (SELECT 1 FROM projects p WHERE p.id = {:project} AND p.account = le.account)")
			params["project"] = pID
		}
	}

	if q := strings.TrimSpace(query); q != "" {
		where = append(where, `LOWER(le.note) LIKE {:q} ESCAPE '\'`)
		params["q"] = "%" + strings.ToLower(escapeLike(q)) + "%"
	}
	// Amount bounds are inclusive integer paise (AM-1, AM-2); the account scope above applies.
	if minMinor != nil {
		where = append(where, "le.amount_minor >= {:minAmount}")
		params["minAmount"] = *minMinor
	}
	if maxMinor != nil {
		where = append(where, "le.amount_minor <= {:maxAmount}")
		params["maxAmount"] = *maxMinor
	}

	return strings.Join(where, " AND "), params, nil
}

// applyKeysetCursor narrows baseWhere to the rows after cur. The direction
// comes from cur.Dir: "asc" pages forward in time, anything else (including
// the empty direction the CSV export uses) pages newest first as before.
func applyKeysetCursor(baseWhere string, baseParams dbx.Params, cur *pageCursor) (string, dbx.Params) {
	p := make(dbx.Params, len(baseParams)+4)
	for k, v := range baseParams {
		p[k] = v
	}
	if cur == nil {
		return baseWhere, p
	}
	p["curOcc"] = cur.OccurredOn
	p["curCreated"] = cur.Created
	p["curID"] = cur.ID
	op := "<"
	if cur.Dir == SortAsc {
		op = ">"
	}
	return baseWhere + ` AND (
		le.occurred_on ` + op + ` {:curOcc}
		OR (le.occurred_on = {:curOcc} AND le.created ` + op + ` {:curCreated})
		OR (le.occurred_on = {:curOcc} AND le.created = {:curCreated} AND le.id ` + op + ` {:curID})
	)`, p
}

func monthBounds(month string) (string, string, error) {
	t, err := time.Parse(MonthLayout, month)
	if err != nil || t.Format(MonthLayout) != month {
		return "", "", &Error{Reason: ReasonMonthInvalid, Detail: month}
	}
	start := t.Format(DateLayout) + " 00:00:00.000Z"
	end := t.AddDate(0, 1, 0).Format(DateLayout) + " 00:00:00.000Z"
	return start, end, nil
}

func encodeCursor(c pageCursor) string {
	b, _ := json.Marshal(c)
	return base64.RawURLEncoding.EncodeToString(b)
}

func decodeCursor(raw string) (pageCursor, error) {
	b, err := base64.RawURLEncoding.DecodeString(raw)
	if err != nil {
		return pageCursor{}, &Error{Reason: ReasonCursorInvalid, Detail: "invalid base64"}
	}
	var c pageCursor
	if err := json.Unmarshal(b, &c); err != nil || c.OccurredOn == "" || c.ID == "" {
		return pageCursor{}, &Error{Reason: ReasonCursorInvalid, Detail: "invalid cursor payload"}
	}
	return c, nil
}

func escapeLike(s string) string {
	return strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`).Replace(s)
}
