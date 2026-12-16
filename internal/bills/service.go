package bills

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/pocketbase/dbx"
	"github.com/pocketbase/pocketbase/core"
	"github.com/pocketbase/pocketbase/tools/types"
	"github.com/vteial/nidhi-seermai/internal/money"
)

const (
	// MaxNameLength is the maximum length of a trimmed bill name in runes.
	MaxNameLength = 100

	// MaxNoteLength is the maximum length of a trimmed bill note in runes.
	MaxNoteLength = 500
)

// ValidPaymentMethods lists allowed non-empty payment_method values (RB-1, FR-1).
var ValidPaymentMethods = []string{"cash", "card", "upi", "other"}

// Input holds raw user-submitted fields for creating or updating a bill.
type Input struct {
	Name          string
	Amount        string
	CategoryID    string
	ProjectID     string
	PaymentMethod string
	Cycle         Cycle
	DueDate       string // YYYY-MM-DD in APP_TZ
	AnchorDay     int    // 0 = auto-derive on Create / preserve or update on Update; 1..31 = explicit
	Note          string
	Active        *bool

	// TagIDs are the bill's default tags as ids of the account's tags, already
	// resolved by the caller (internal/ledger ResolveTags). nil means "no tags
	// field": Create stores none and Update leaves the bill's tags alone. A
	// non-nil empty slice on Update clears them. At most MaxTags ids; an id of
	// another account is refused with ErrNotFound.
	TagIDs []string
}

// ListOptions narrows Service.List results.
type ListOptions struct {
	ActiveOnly     bool
	IncludeDeleted bool
}

// Service implements account-scoped recurring bill persistence over PocketBase.
type Service struct {
	app core.App
	loc *time.Location
	now func() time.Time
}

// New constructs a bills Service using loc (defaulting to Asia/Kolkata when nil)
// and an injected clock function now (never calling time.Now directly).
func New(app core.App, loc *time.Location, now func() time.Time) *Service {
	if loc == nil {
		loc = DefaultLocation()
	}
	return &Service{
		app: app,
		loc: loc,
		now: now,
	}
}

// WithNow overrides the injected clock function.
func (s *Service) WithNow(fn func() time.Time) *Service {
	if fn != nil {
		s.now = fn
	}
	return s
}

// Today returns today's start-of-day in APP_TZ using the injected clock.
func (s *Service) Today() (time.Time, error) {
	if s.now == nil {
		return time.Time{}, ErrClockRequired
	}
	return StartOfDay(s.now(), s.loc), nil
}

type validatedInput struct {
	name          string
	amountMinor   int64
	categoryID    string
	categoryName  string
	projectID     string
	projectName   string
	paymentMethod string
	cycle         Cycle
	dueDate       time.Time
	anchorDay     int // 0 if omitted, otherwise 1..31
	note          string
}

func normalizeName(raw string) (string, Reason) {
	name := strings.TrimSpace(raw)
	if name == "" {
		return "", ReasonNameRequired
	}
	if !utf8.ValidString(name) {
		return "", ReasonNameInvalid
	}
	for _, r := range name {
		if unicode.IsControl(r) || r == '\u2028' || r == '\u2029' {
			return "", ReasonNameInvalid
		}
	}
	if utf8.RuneCountInString(name) > MaxNameLength {
		return "", ReasonNameTooLong
	}
	return name, ""
}

func (s *Service) validateInput(accountID string, in Input, existingProjectID string) (validatedInput, error) {
	var errs []FieldError
	var out validatedInput

	// 1. Name (required, trimmed, valid UTF-8, no control chars, max 100 runes).
	if name, reason := normalizeName(in.Name); reason != "" {
		errs = append(errs, FieldError{Field: "name", Reason: reason})
	} else {
		out.name = name
	}

	// 2. Amount (integer paise via internal/money, zero floats, must be > 0).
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

	// 3. Category (must belong to same account and must not be archived).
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
			errs = append(errs, FieldError{Field: "category", Reason: ReasonCategoryInvalid})
		} else if cat.GetBool("archived") {
			errs = append(errs, FieldError{Field: "category", Reason: ReasonCategoryArchived})
		} else {
			out.categoryID = cat.Id
			out.categoryName = cat.GetString("name")
		}
	}

	// 4. PaymentMethod (optional: blank, cash, card, upi, other).
	pm := strings.TrimSpace(in.PaymentMethod)
	if pm != "" && !slices.Contains(ValidPaymentMethods, pm) {
		errs = append(errs, FieldError{Field: "payment_method", Reason: ReasonPaymentMethodInvalid})
	} else {
		out.paymentMethod = pm
	}

	// 5. Cycle (required: monthly, quarterly, yearly, once).
	cycle := Cycle(strings.TrimSpace(string(in.Cycle)))
	if cycle == "" {
		errs = append(errs, FieldError{Field: "cycle", Reason: ReasonCycleRequired})
	} else if !cycle.IsValid() {
		errs = append(errs, FieldError{Field: "cycle", Reason: ReasonCycleInvalid})
	} else {
		out.cycle = cycle
	}

	// 6. DueDate (required calendar date YYYY-MM-DD interpreted in APP_TZ).
	dateStr := strings.TrimSpace(in.DueDate)
	if dateStr == "" {
		errs = append(errs, FieldError{Field: "due_date", Reason: ReasonDueDateRequired})
	} else if parsed, err := time.ParseInLocation(DateLayout, dateStr, s.loc); err != nil || parsed.Format(DateLayout) != dateStr {
		errs = append(errs, FieldError{Field: "due_date", Reason: ReasonDueDateInvalid})
	} else {
		out.dueDate = Day(parsed.Year(), parsed.Month(), parsed.Day(), s.loc)
	}

	// 7. AnchorDay (0 = auto, or 1..31).
	if in.AnchorDay < 0 || in.AnchorDay > 31 {
		errs = append(errs, FieldError{Field: "anchor_day", Reason: ReasonAnchorDayInvalid})
	} else {
		out.anchorDay = in.AnchorDay
	}

	// 8. Note (optional, trimmed, max 500 runes).
	note := strings.TrimSpace(in.Note)
	if utf8.RuneCountInString(note) > MaxNoteLength {
		errs = append(errs, FieldError{Field: "note", Reason: ReasonNoteTooLong})
	} else {
		out.note = note
	}

	// 9. Project (optional; must belong to same account, and a closed project
	// cannot be newly assigned while an existing closed link stays valid).
	if projID := strings.TrimSpace(in.ProjectID); projID != "" {
		proj, err := s.app.FindFirstRecordByFilter(
			"projects",
			"id = {:id} && account = {:account}",
			dbx.Params{"id": projID, "account": accountID},
		)
		if err != nil || proj == nil {
			errs = append(errs, FieldError{Field: "project", Reason: ReasonProjectInvalid})
		} else if proj.GetString("status") == "closed" && proj.Id != existingProjectID {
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

// Create validates and inserts a new bill scoped to accountID.
func (s *Service) Create(ctx context.Context, accountID string, in Input) (Bill, error) {
	if err := ctx.Err(); err != nil {
		return Bill{}, err
	}
	if strings.TrimSpace(accountID) == "" {
		return Bill{}, ErrNotFound
	}

	v, err := s.validateInput(accountID, in, "")
	if err != nil {
		return Bill{}, err
	}

	tagIDs, err := s.prepareTagIDs(accountID, in.TagIDs)
	if err != nil {
		return Bill{}, err
	}

	col, err := s.app.FindCollectionByNameOrId("recurring_bills")
	if err != nil {
		return Bill{}, fmt.Errorf("find recurring_bills collection: %w", err)
	}

	anchorDay := v.anchorDay
	if anchorDay == 0 {
		anchorDay = v.dueDate.Day()
	}

	active := true
	if in.Active != nil {
		active = *in.Active
	}

	rec := core.NewRecord(col)
	rec.Set("account", accountID)
	rec.Set("name", v.name)
	rec.Set("amount_minor", v.amountMinor)
	rec.Set("category", v.categoryID)
	rec.Set("payment_method", v.paymentMethod)
	rec.Set("cycle", string(v.cycle))
	rec.Set("due_date", toPBDateTime(v.dueDate))
	rec.Set("anchor_day", anchorDay)
	rec.Set("note", v.note)
	rec.Set("active", active)
	if v.projectID != "" {
		rec.Set("project", v.projectID)
	}
	if len(tagIDs) > 0 {
		rec.Set("tags", tagIDs)
	}

	if err := s.app.Save(rec); err != nil {
		return Bill{}, fmt.Errorf("save recurring bill: %w", err)
	}

	bill := recordToBill(rec, v.amountMinor, v.categoryName, v.projectName, s.loc)
	if bill.Tags, err = recordTags(s, rec); err != nil {
		return Bill{}, err
	}
	return bill, nil
}

// Get fetches a single non-deleted bill scoped to accountID.
func (s *Service) Get(ctx context.Context, accountID, id string) (Bill, error) {
	if err := ctx.Err(); err != nil {
		return Bill{}, err
	}
	accountID = strings.TrimSpace(accountID)
	id = strings.TrimSpace(id)
	if accountID == "" || id == "" {
		return Bill{}, ErrNotFound
	}

	var row billRow
	err := s.app.DB().NewQuery(`
		SELECT rb.id, rb.account, rb.name, rb.amount_minor,
		       rb.category, COALESCE(c.name, '') AS category_name,
		       rb.project, COALESCE(p.name, '') AS project_name,
		       rb.payment_method, rb.cycle, rb.due_date, rb.anchor_day,
		       rb.note, rb.active, rb.created, rb.updated, rb.deleted_at,
		       rb.tags AS tags_json
		FROM recurring_bills rb
		LEFT JOIN categories c ON c.id = rb.category AND c.account = rb.account
		LEFT JOIN projects p ON p.id = rb.project AND p.account = rb.account
		WHERE rb.id = {:id}
		  AND rb.account = {:account}
		  AND (rb.deleted_at = '' OR rb.deleted_at IS NULL)
		LIMIT 1
	`).Bind(dbx.Params{
		"id":      id,
		"account": accountID,
	}).One(&row)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return Bill{}, ErrNotFound
		}
		return Bill{}, fmt.Errorf("get recurring bill: %w", err)
	}

	one := []Bill{row.toBill(s.loc)}
	if err := s.attachRowTags(accountID, []billRow{row}, one); err != nil {
		return Bill{}, err
	}
	return one[0], nil
}

// List returns bills belonging to accountID filtered by opts, ordered with active
// bills first, then soonest due date, then name.
func (s *Service) List(ctx context.Context, accountID string, opts ListOptions) ([]Bill, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}

	where := []string{
		"rb.account = {:account}",
	}
	if !opts.IncludeDeleted {
		where = append(where, "(rb.deleted_at = '' OR rb.deleted_at IS NULL)")
	}
	if opts.ActiveOnly {
		where = append(where, "rb.active = TRUE")
	}

	var rows []billRow
	if err := s.app.DB().NewQuery(`
		SELECT rb.id, rb.account, rb.name, rb.amount_minor,
		       rb.category, COALESCE(c.name, '') AS category_name,
		       rb.project, COALESCE(p.name, '') AS project_name,
		       rb.payment_method, rb.cycle, rb.due_date, rb.anchor_day,
		       rb.note, rb.active, rb.created, rb.updated, rb.deleted_at,
		       rb.tags AS tags_json
		FROM recurring_bills rb
		LEFT JOIN categories c ON c.id = rb.category AND c.account = rb.account
		LEFT JOIN projects p ON p.id = rb.project AND p.account = rb.account
		WHERE ` + strings.Join(where, " AND ") + `
		ORDER BY rb.active DESC, rb.due_date ASC, LOWER(rb.name) ASC, rb.id ASC
	`).Bind(dbx.Params{
		"account": accountID,
	}).All(&rows); err != nil {
		return nil, fmt.Errorf("list recurring bills: %w", err)
	}

	bills := make([]Bill, len(rows))
	for i, r := range rows {
		bills[i] = r.toBill(s.loc)
	}
	if err := s.attachRowTags(accountID, rows, bills); err != nil {
		return nil, err
	}
	return bills, nil
}

// Update validates and updates a non-deleted bill belonging to accountID.
func (s *Service) Update(ctx context.Context, accountID, id string, in Input) (Bill, error) {
	if err := ctx.Err(); err != nil {
		return Bill{}, err
	}

	rec, err := s.findActiveRecord(accountID, id)
	if err != nil {
		return Bill{}, err
	}

	v, err := s.validateInput(accountID, in, rec.GetString("project"))
	if err != nil {
		return Bill{}, err
	}

	var tagIDs []string
	if in.TagIDs != nil {
		if tagIDs, err = s.prepareTagIDs(accountID, in.TagIDs); err != nil {
			return Bill{}, err
		}
	}

	anchorDay := v.anchorDay
	if anchorDay == 0 {
		prevDue := parseStoredDate(rec.GetString("due_date"), s.loc)
		if !prevDue.IsZero() && prevDue.Equal(v.dueDate) {
			anchorDay = rec.GetInt("anchor_day")
		}
		if anchorDay == 0 {
			anchorDay = v.dueDate.Day()
		}
	}

	rec.Set("name", v.name)
	rec.Set("amount_minor", v.amountMinor)
	rec.Set("category", v.categoryID)
	rec.Set("payment_method", v.paymentMethod)
	rec.Set("cycle", string(v.cycle))
	rec.Set("due_date", toPBDateTime(v.dueDate))
	rec.Set("anchor_day", anchorDay)
	rec.Set("note", v.note)
	rec.Set("project", v.projectID)
	if in.Active != nil {
		rec.Set("active", *in.Active)
	}
	if in.TagIDs != nil {
		rec.Set("tags", tagIDs)
	}

	if err := s.app.Save(rec); err != nil {
		return Bill{}, fmt.Errorf("update recurring bill: %w", err)
	}

	bill := recordToBill(rec, v.amountMinor, v.categoryName, v.projectName, s.loc)
	if bill.Tags, err = recordTags(s, rec); err != nil {
		return Bill{}, err
	}
	return bill, nil
}

// SetActive pauses (active=false) or resumes (active=true) a non-deleted bill of accountID.
func (s *Service) SetActive(ctx context.Context, accountID, id string, active bool) (Bill, error) {
	if err := ctx.Err(); err != nil {
		return Bill{}, err
	}

	rec, err := s.findActiveRecord(accountID, id)
	if err != nil {
		return Bill{}, err
	}

	if rec.GetBool("active") != active {
		rec.Set("active", active)
		if err := s.app.Save(rec); err != nil {
			return Bill{}, fmt.Errorf("set active on recurring bill: %w", err)
		}
	}

	return s.Get(ctx, accountID, id)
}

// SoftDelete marks a non-deleted bill of accountID as deleted using the injected clock.
func (s *Service) SoftDelete(ctx context.Context, accountID, id string) (Bill, error) {
	if err := ctx.Err(); err != nil {
		return Bill{}, err
	}
	if s.now == nil {
		return Bill{}, ErrClockRequired
	}

	bill, err := s.Get(ctx, accountID, id)
	if err != nil {
		return Bill{}, err
	}

	rec, err := s.findActiveRecord(accountID, id)
	if err != nil {
		return Bill{}, err
	}

	nowDT := toPBDateTime(s.now())
	rec.Set("deleted_at", nowDT)
	if err := s.app.Save(rec); err != nil {
		return Bill{}, fmt.Errorf("soft-delete recurring bill: %w", err)
	}

	bill.DeletedAt = nowDT.String()
	bill.Updated = rec.GetString("updated")
	return bill, nil
}

// Restore clears deleted_at on a bill belonging to accountID.
func (s *Service) Restore(ctx context.Context, accountID, id string) (Bill, error) {
	if err := ctx.Err(); err != nil {
		return Bill{}, err
	}
	accountID = strings.TrimSpace(accountID)
	id = strings.TrimSpace(id)
	if accountID == "" || id == "" {
		return Bill{}, ErrNotFound
	}

	rec, err := s.app.FindFirstRecordByFilter(
		"recurring_bills",
		"id = {:id} && account = {:account}",
		dbx.Params{"id": id, "account": accountID},
	)
	if err != nil || rec == nil {
		return Bill{}, ErrNotFound
	}

	if rec.GetString("deleted_at") != "" {
		rec.Set("deleted_at", "")
		if err := s.app.Save(rec); err != nil {
			return Bill{}, fmt.Errorf("restore recurring bill: %w", err)
		}
	}

	return s.Get(ctx, accountID, id)
}

// ApplyAdvance verifies that the non-deleted bill belonging to accountID is
// active, optionally permits one-time settlement (allowOnce), confirms its
// stored due date matches expectedDue (stale check), advances due_date/active
// via Advance preserving anchor_day, saves the record, and returns the updated Bill.
func (s *Service) ApplyAdvance(ctx context.Context, accountID, id, expectedDue string, allowOnce bool) (Bill, error) {
	if err := ctx.Err(); err != nil {
		return Bill{}, err
	}

	rec, err := s.findActiveRecord(accountID, id)
	if err != nil {
		return Bill{}, err
	}
	if !rec.GetBool("active") {
		return Bill{}, ErrInactive
	}

	cycle := Cycle(rec.GetString("cycle"))
	if !allowOnce && cycle == CycleOnce {
		return Bill{}, ErrInactive
	}

	storedDue := parseStoredDate(rec.GetString("due_date"), s.loc)
	if storedDue.IsZero() {
		return Bill{}, ErrStale
	}
	storedStr := storedDue.Format(DateLayout)
	if expected := strings.TrimSpace(expectedDue); expected == "" || expected != storedStr {
		return Bill{}, ErrStale
	}

	nextDue, nextActive := Advance(Bill{
		Cycle:     cycle,
		DueDate:   storedDue,
		AnchorDay: rec.GetInt("anchor_day"),
		Active:    true,
	})

	rec.Set("due_date", toPBDateTime(nextDue))
	rec.Set("active", nextActive)
	if err := s.app.Save(rec); err != nil {
		return Bill{}, fmt.Errorf("advance recurring bill: %w", err)
	}

	return s.Get(ctx, accountID, id)
}

// RewindDue verifies that the non-deleted bill belonging to accountID has a
// stored due date matching expectedDue (stale check, else ErrStale), sets
// due_date back to paidDue, reactivates one-time bills (other cycles keep
// their active flag), saves, and returns the updated Bill.
func (s *Service) RewindDue(ctx context.Context, accountID, id, paidDue, expectedDue string) (Bill, error) {
	if err := ctx.Err(); err != nil {
		return Bill{}, err
	}

	rec, err := s.findActiveRecord(accountID, id)
	if err != nil {
		return Bill{}, err
	}

	paidStr := strings.TrimSpace(paidDue)
	parsedPaid, err := time.ParseInLocation(DateLayout, paidStr, s.loc)
	if err != nil || parsedPaid.Format(DateLayout) != paidStr {
		return Bill{}, &Error{Reason: ReasonDueDateInvalid, Detail: paidDue}
	}
	paidDate := Day(parsedPaid.Year(), parsedPaid.Month(), parsedPaid.Day(), s.loc)

	storedDue := parseStoredDate(rec.GetString("due_date"), s.loc)
	if storedDue.IsZero() {
		return Bill{}, ErrStale
	}
	storedStr := storedDue.Format(DateLayout)
	if expected := strings.TrimSpace(expectedDue); expected == "" || expected != storedStr {
		return Bill{}, ErrStale
	}

	rec.Set("due_date", toPBDateTime(paidDate))
	if Cycle(rec.GetString("cycle")) == CycleOnce {
		rec.Set("active", true)
	}
	if err := s.app.Save(rec); err != nil {
		return Bill{}, fmt.Errorf("rewind recurring bill: %w", err)
	}

	return s.Get(ctx, accountID, id)
}

// PaidBillIDs returns the set of bill IDs for accountID that have at least one
// active (non-deleted) linked ledger entry.
func (s *Service) PaidBillIDs(ctx context.Context, accountID string) (map[string]bool, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	accountID = strings.TrimSpace(accountID)
	if accountID == "" {
		return map[string]bool{}, nil
	}

	var rows []struct {
		BillID string `db:"bill"`
	}
	if err := s.app.DB().NewQuery(`
		SELECT DISTINCT bill
		FROM ledger_entries
		WHERE account = {:account}
		  AND bill != ''
		  AND (deleted_at = '' OR deleted_at IS NULL)
	`).Bind(dbx.Params{
		"account": accountID,
	}).All(&rows); err != nil {
		return nil, fmt.Errorf("list paid bill ids: %w", err)
	}

	out := make(map[string]bool, len(rows))
	for _, r := range rows {
		if r.BillID != "" {
			out[r.BillID] = true
		}
	}
	return out, nil
}

func (s *Service) findActiveRecord(accountID, id string) (*core.Record, error) {
	accountID = strings.TrimSpace(accountID)
	id = strings.TrimSpace(id)
	if accountID == "" || id == "" {
		return nil, ErrNotFound
	}
	rec, err := s.app.FindFirstRecordByFilter(
		"recurring_bills",
		"id = {:id} && account = {:account} && deleted_at = ''",
		dbx.Params{"id": id, "account": accountID},
	)
	if err != nil || rec == nil {
		return nil, ErrNotFound
	}
	return rec, nil
}

type billRow struct {
	ID            string `db:"id"`
	AccountID     string `db:"account"`
	Name          string `db:"name"`
	AmountMinor   int64  `db:"amount_minor"`
	CategoryID    string `db:"category"`
	CategoryName  string `db:"category_name"`
	ProjectID     string `db:"project"`
	ProjectName   string `db:"project_name"`
	PaymentMethod string `db:"payment_method"`
	Cycle         string `db:"cycle"`
	DueDate       string `db:"due_date"`
	AnchorDay     int    `db:"anchor_day"`
	Note          string `db:"note"`
	Active        bool   `db:"active"`
	Created       string `db:"created"`
	Updated       string `db:"updated"`
	DeletedAt     string `db:"deleted_at"`
	TagsJSON      string `db:"tags_json"`
}

func (r billRow) toBill(loc *time.Location) Bill {
	return Bill{
		ID:            r.ID,
		AccountID:     r.AccountID,
		Name:          r.Name,
		AmountMinor:   r.AmountMinor,
		CategoryID:    r.CategoryID,
		CategoryName:  r.CategoryName,
		ProjectID:     r.ProjectID,
		ProjectName:   r.ProjectName,
		PaymentMethod: r.PaymentMethod,
		Cycle:         Cycle(r.Cycle),
		DueDate:       parseStoredDate(r.DueDate, loc),
		AnchorDay:     r.AnchorDay,
		Note:          r.Note,
		Active:        r.Active,
		Created:       r.Created,
		Updated:       r.Updated,
		DeletedAt:     r.DeletedAt,
	}
}

func recordToBill(rec *core.Record, amountMinor int64, categoryName, projectName string, loc *time.Location) Bill {
	return Bill{
		ID:            rec.Id,
		AccountID:     rec.GetString("account"),
		Name:          rec.GetString("name"),
		AmountMinor:   amountMinor,
		CategoryID:    rec.GetString("category"),
		CategoryName:  categoryName,
		ProjectID:     rec.GetString("project"),
		ProjectName:   projectName,
		PaymentMethod: rec.GetString("payment_method"),
		Cycle:         Cycle(rec.GetString("cycle")),
		DueDate:       parseStoredDate(rec.GetString("due_date"), loc),
		AnchorDay:     rec.GetInt("anchor_day"),
		Note:          rec.GetString("note"),
		Active:        rec.GetBool("active"),
		Created:       rec.GetString("created"),
		Updated:       rec.GetString("updated"),
		DeletedAt:     rec.GetString("deleted_at"),
	}
}

func toPBDateTime(t time.Time) types.DateTime {
	dt, _ := types.ParseDateTime(t)
	return dt
}

func parseStoredDate(raw string, loc *time.Location) time.Time {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return time.Time{}
	}
	dt, err := types.ParseDateTime(raw)
	if err != nil || dt.Time().IsZero() {
		return time.Time{}
	}
	return StartOfDay(dt.Time(), loc)
}
