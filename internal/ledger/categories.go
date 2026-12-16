package ledger

import (
	"context"
	"errors"
	"fmt"
	"sort"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/pocketbase/dbx"
	"github.com/pocketbase/pocketbase/core"
	"github.com/vteial/nidhi-seermai/internal/seed"
)

// MaxCategoryNameLength is the longest category name, counted in runes
// (decision 30). Tamil names count by rune, not by byte.
const MaxCategoryNameLength = 40

// CategoryRenamed is the result of RenameCategory.
type CategoryRenamed struct {
	Category     Category
	PreviousName string
}

// Protected reports whether the category is the default "Other" category,
// which can be neither renamed nor archived (FR-6, decisions 22 and 30).
func (c Category) Protected() bool {
	return isProtectedName(c.Name)
}

func isProtectedName(name string) bool {
	return strings.EqualFold(name, seed.OtherCategoryName)
}

// normalizeCategoryName trims name and validates it: 1 to MaxCategoryNameLength
// runes, valid UTF-8, no line breaks or other control characters.
func normalizeCategoryName(raw string) (string, error) {
	name := strings.TrimSpace(raw)
	if name == "" {
		return "", &Error{Reason: ReasonCategoryNameRequired}
	}
	if !utf8.ValidString(name) {
		return "", &Error{Reason: ReasonCategoryNameRequired, Detail: "invalid_utf8"}
	}
	for _, r := range name {
		if unicode.IsControl(r) || r == '\u2028' || r == '\u2029' {
			return "", &Error{Reason: ReasonCategoryNameRequired, Detail: "control_character"}
		}
	}
	if utf8.RuneCountInString(name) > MaxCategoryNameLength {
		return "", &Error{Reason: ReasonCategoryNameTooLong}
	}
	return name, nil
}

// foldName returns a key that is equal for names that differ only in
// capitals. It uses Unicode simple case folding (the smallest rune of each
// rune's fold orbit), unlike the ASCII-only lower() in the SQLite index.
func foldName(name string) string {
	var b strings.Builder
	for _, r := range name {
		low := r
		for f := unicode.SimpleFold(r); f != r; f = unicode.SimpleFold(f) {
			if f < low {
				low = f
			}
		}
		b.WriteRune(low)
	}
	return b.String()
}

// ListAllCategories returns every category of accountID, archived ones
// included. Active categories come first, then archived ones; each group is
// sorted alphabetically ignoring capitals, with "Other" last in its group.
func (s *Service) ListAllCategories(ctx context.Context, accountID string) ([]Category, error) {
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
	`).Bind(dbx.Params{"account": accountID}).All(&rows); err != nil {
		return nil, fmt.Errorf("list all categories: %w", err)
	}
	cats := make([]Category, len(rows))
	for i, r := range rows {
		cats[i] = Category{ID: r.ID, Name: r.Name, Archived: r.Archived, MonthlyBudgetMinor: r.MonthlyBudgetMinor}
	}
	sort.SliceStable(cats, func(i, j int) bool {
		a, b := cats[i], cats[j]
		if a.Archived != b.Archived {
			return !a.Archived
		}
		if a.Protected() != b.Protected() {
			return !a.Protected()
		}
		return foldName(a.Name) < foldName(b.Name)
	})
	return cats, nil
}

func (s *Service) findCategoryRecord(app core.App, accountID, id string) (*core.Record, error) {
	id = strings.TrimSpace(id)
	if id == "" {
		return nil, ErrNotFound
	}
	rec, err := app.FindFirstRecordByFilter(
		"categories",
		"id = {:id} && account = {:account}",
		dbx.Params{"id": id, "account": accountID},
	)
	if err != nil || rec == nil {
		// Another account's id behaves exactly like a missing one.
		return nil, ErrNotFound
	}
	return rec, nil
}

// nameTaken reports whether another category of the account (archived ones
// included) already uses name, ignoring capitals. exceptID is skipped.
func nameTaken(app core.App, accountID, name, exceptID string) (bool, error) {
	var rows []struct {
		ID   string `db:"id"`
		Name string `db:"name"`
	}
	if err := app.DB().NewQuery(`SELECT id, name FROM categories WHERE account = {:account}`).
		Bind(dbx.Params{"account": accountID}).All(&rows); err != nil {
		return false, fmt.Errorf("check category name: %w", err)
	}
	want := foldName(name)
	for _, r := range rows {
		if r.ID != exceptID && foldName(r.Name) == want {
			return true, nil
		}
	}
	return false, nil
}

// mapSaveError turns the SQLite unique-index violation (the ASCII-only
// lower() index) into the duplicate error; other errors pass through wrapped.
func mapSaveError(op string, err error) error {
	if err == nil {
		return nil
	}
	if strings.Contains(err.Error(), "UNIQUE constraint failed") {
		return &Error{Reason: ReasonCategoryNameDuplicate, Detail: "unique_index"}
	}
	return fmt.Errorf("%s category: %w", op, err)
}

func recordToCategory(rec *core.Record) Category {
	return Category{
		ID:                 rec.Id,
		Name:               rec.GetString("name"),
		Archived:           rec.GetBool("archived"),
		MonthlyBudgetMinor: int64(rec.GetInt("monthly_budget_minor")),
	}
}

// CreateCategory adds an active category named name to accountID, with no budget.
func (s *Service) CreateCategory(ctx context.Context, accountID, name string) (Category, error) {
	return s.CreateCategoryWithBudget(ctx, accountID, name, "")
}

// CreateCategoryWithBudget adds an active category named name to accountID with
// the monthly budget in rawBudget (blank means none, same rules as
// SetCategoryBudget). Name and budget are both validated before anything is
// written, and both are written in one transaction. A name problem returns the
// existing *Error sentinels (checked first); a budget problem returns a
// *ValidationError on field "budget".
func (s *Service) CreateCategoryWithBudget(ctx context.Context, accountID, name, rawBudget string) (Category, error) {
	if err := ctx.Err(); err != nil {
		return Category{}, err
	}
	clean, err := normalizeCategoryName(name)
	if err != nil {
		return Category{}, err
	}
	budget, err := ParseCategoryBudget(rawBudget)
	if err != nil {
		return Category{}, err
	}
	var out Category
	err = s.app.RunInTransaction(func(tx core.App) error {
		taken, err := nameTaken(tx, accountID, clean, "")
		if err != nil {
			return err
		}
		if taken {
			return &Error{Reason: ReasonCategoryNameDuplicate}
		}
		col, err := tx.FindCollectionByNameOrId("categories")
		if err != nil {
			return fmt.Errorf("find categories collection: %w", err)
		}
		rec := core.NewRecord(col)
		rec.Set("account", accountID)
		rec.Set("name", clean)
		rec.Set("archived", false)
		if budget > 0 {
			rec.Set("monthly_budget_minor", budget)
		}
		if err := tx.Save(rec); err != nil {
			return mapSaveError("create", err)
		}
		out = recordToCategory(rec)
		return nil
	})
	if err != nil {
		return Category{}, unwrapServiceError(err)
	}
	return out, nil
}

// RenameCategory renames a category of accountID. "Other" is protected.
func (s *Service) RenameCategory(ctx context.Context, accountID, id, name string) (CategoryRenamed, error) {
	if err := ctx.Err(); err != nil {
		return CategoryRenamed{}, err
	}
	var out CategoryRenamed
	err := s.app.RunInTransaction(func(tx core.App) error {
		rec, err := s.findCategoryRecord(tx, accountID, id)
		if err != nil {
			return err
		}
		prev := rec.GetString("name")
		if isProtectedName(prev) {
			return &Error{Reason: ReasonCategoryProtected}
		}
		clean, err := normalizeCategoryName(name)
		if err != nil {
			return err
		}
		taken, err := nameTaken(tx, accountID, clean, rec.Id)
		if err != nil {
			return err
		}
		if taken {
			return &Error{Reason: ReasonCategoryNameDuplicate}
		}
		if clean != prev {
			rec.Set("name", clean)
			if err := tx.Save(rec); err != nil {
				return mapSaveError("rename", err)
			}
		}
		out = CategoryRenamed{Category: recordToCategory(rec), PreviousName: prev}
		return nil
	})
	if err != nil {
		return CategoryRenamed{}, unwrapServiceError(err)
	}
	return out, nil
}

// ArchiveCategory archives a category of accountID. Entries keep their
// category. "Other" is protected. Archiving an archived category is a no-op.
func (s *Service) ArchiveCategory(ctx context.Context, accountID, id string) (Category, error) {
	return s.setCategoryArchived(ctx, accountID, id, true)
}

// RestoreCategory makes an archived category of accountID active again.
func (s *Service) RestoreCategory(ctx context.Context, accountID, id string) (Category, error) {
	return s.setCategoryArchived(ctx, accountID, id, false)
}

func (s *Service) setCategoryArchived(ctx context.Context, accountID, id string, archived bool) (Category, error) {
	if err := ctx.Err(); err != nil {
		return Category{}, err
	}
	rec, err := s.findCategoryRecord(s.app, accountID, id)
	if err != nil {
		return Category{}, err
	}
	if archived && isProtectedName(rec.GetString("name")) {
		return Category{}, &Error{Reason: ReasonCategoryProtected}
	}
	if rec.GetBool("archived") != archived {
		rec.Set("archived", archived)
		if err := s.app.Save(rec); err != nil {
			return Category{}, fmt.Errorf("update category: %w", err)
		}
	}
	return recordToCategory(rec), nil
}

// unwrapServiceError returns the typed *Error or *ValidationError carried
// through a transaction callback unchanged, so errors.Is and errors.As work.
func unwrapServiceError(err error) error {
	var se *Error
	if errors.As(err, &se) {
		return se
	}
	var ve *ValidationError
	if errors.As(err, &ve) {
		return ve
	}
	return err
}
