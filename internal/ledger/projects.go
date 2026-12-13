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

// ProjectSummary holds a Project along with its spent total and entry count
// across non-deleted direction=out ledger entries (PJ-10).
type ProjectSummary struct {
	Project
	SpentMinor int64
	EntryCount int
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
