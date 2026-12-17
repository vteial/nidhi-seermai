package ledger

import (
	"context"
	"errors"
	"fmt"
	"math"
	"math/bits"
	"sort"
	"strings"
	"time"

	"github.com/pocketbase/dbx"
	"github.com/pocketbase/pocketbase/core"
	"github.com/vteial/nidhi-seermai/internal/money"
)

// Monthly budget per category (CB-1 to CB-10). Data layer only: the Categories
// page, Summary and Dashboard call these functions.
const (
	// BudgetNearPercent is the share of its budget at which a category counts
	// as near budget (CB-6).
	BudgetNearPercent = 80
	// BudgetDashboardLimit is the most near-or-over categories the Dashboard
	// shows (CB-6).
	BudgetDashboardLimit = 3
)

// BudgetLine is one category with a budget and what was spent against it in a
// month. Both amounts are integer paise.
type BudgetLine struct {
	CategoryID  string
	Name        string
	BudgetMinor int64
	SpentMinor  int64
}

// ParseCategoryBudget parses a raw budget field. A blank value (after trimming)
// means no budget and returns 0. Otherwise it is parsed with money.Parse, so the
// value is greater than 0 and at most money.MaxMinor; anything else returns a
// *ValidationError on field "budget".
func ParseCategoryBudget(raw string) (int64, error) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return 0, nil
	}
	minor, err := money.Parse(trimmed)
	if err != nil {
		var pe *money.ParseError
		var mr money.Reason
		if errors.As(err, &pe) {
			mr = pe.Reason
		}
		return 0, &ValidationError{Fields: []FieldError{{
			Field:       "budget",
			Reason:      ReasonCategoryBudgetInvalid,
			MoneyReason: mr,
		}}}
	}
	return minor, nil
}

// SetCategoryBudget sets or clears the monthly budget of a category of
// accountID. A blank raw (after trimming) clears it. Otherwise raw is parsed
// with money.Parse, so the value is greater than 0 and at most money.MaxMinor;
// anything else returns a *ValidationError on field "budget".
//
// A missing id or another account's id returns ErrNotFound (CB-10). An
// archived category keeps its budget but is not editable until restored
// (CB-4): the error has Reason ReasonCategoryArchived. "Other" can have a
// budget.
func (s *Service) SetCategoryBudget(ctx context.Context, accountID, id, raw string) (Category, error) {
	if err := ctx.Err(); err != nil {
		return Category{}, err
	}
	var out Category
	err := s.app.RunInTransaction(func(tx core.App) error {
		rec, err := s.findCategoryRecord(tx, accountID, id)
		if err != nil {
			return err
		}
		if rec.GetBool("archived") {
			return &Error{Reason: ReasonCategoryArchived}
		}
		minor, err := ParseCategoryBudget(raw)
		if err != nil {
			return err
		}
		if int64(rec.GetInt("monthly_budget_minor")) != minor {
			rec.Set("monthly_budget_minor", minor)
			if err := tx.Save(rec); err != nil {
				return fmt.Errorf("update category budget: %w", err)
			}
		}
		out = recordToCategory(rec)
		return nil
	})
	if err != nil {
		return Category{}, unwrapServiceError(err)
	}
	return out, nil
}

// CategorySpent returns, for accountID and month (YYYY-MM, empty means the
// current month in APP_TZ), the sum of amount_minor in paise per category id.
// It counts the same rows as Summary: the account's non-deleted direction=out
// entries in [first of month, first of next month). Categories with no
// spending are absent from the map.
func (s *Service) CategorySpent(ctx context.Context, accountID, month string) (map[string]int64, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	month = strings.TrimSpace(month)
	if month == "" {
		month = s.CurrentMonth()
	}
	monthStart, monthEnd, err := monthBounds(month)
	if err != nil {
		return nil, err
	}
	var rows []struct {
		CategoryID string `db:"category_id"`
		TotalMinor int64  `db:"total_minor"`
	}
	if err := s.app.DB().NewQuery(`
		SELECT le.category AS category_id,
		       COALESCE(SUM(le.amount_minor), 0) AS total_minor
		FROM ledger_entries le
		WHERE le.account = {:account}
		  AND le.direction = 'out'
		  AND (le.deleted_at = '' OR le.deleted_at IS NULL)
		  AND le.occurred_on >= {:monthStart}
		  AND le.occurred_on < {:monthEnd}
		GROUP BY le.category
	`).Bind(dbx.Params{
		"account":    accountID,
		"monthStart": monthStart,
		"monthEnd":   monthEnd,
	}).All(&rows); err != nil {
		return nil, fmt.Errorf("query category spent: %w", err)
	}
	out := make(map[string]int64, len(rows))
	for _, r := range rows {
		out[r.CategoryID] = r.TotalMinor
	}
	return out, nil
}

// CategoryBudgetStatus returns one BudgetLine for every active (not archived)
// category of accountID that has a budget, with the spent amount for month
// (YYYY-MM, empty means the current month). Archived categories are left out
// (CB-8). Lines are ordered by foldName(name), then id.
func (s *Service) CategoryBudgetStatus(ctx context.Context, accountID, month string) ([]BudgetLine, error) {
	spent, err := s.CategorySpent(ctx, accountID, month)
	if err != nil {
		return nil, err
	}
	cats, err := s.ListAllCategories(ctx, accountID)
	if err != nil {
		return nil, err
	}
	lines := make([]BudgetLine, 0, len(cats))
	for _, c := range cats {
		if c.Archived || c.MonthlyBudgetMinor <= 0 {
			continue
		}
		lines = append(lines, BudgetLine{
			CategoryID:  c.ID,
			Name:        c.Name,
			BudgetMinor: c.MonthlyBudgetMinor,
			SpentMinor:  spent[c.ID],
		})
	}
	sort.SliceStable(lines, func(i, j int) bool {
		a, b := foldName(lines[i].Name), foldName(lines[j].Name)
		if a != b {
			return a < b
		}
		return lines[i].CategoryID < lines[j].CategoryID
	})
	return lines, nil
}

// MonthsTouched returns the number of calendar months covered by the inclusive
// [from, to] date range (YYYY-MM-DD), from from's month to to's month
// inclusive. A partly covered month counts as a whole month (SR-5).
func MonthsTouched(from, to string) (int, error) {
	cleanFrom, cleanTo, _, _, err := periodSQLBounds(from, to)
	if err != nil {
		return 0, err
	}
	ft, err := time.Parse(DateLayout, cleanFrom)
	if err != nil {
		return 0, ErrRangeFromInvalid
	}
	tt, err := time.Parse(DateLayout, cleanTo)
	if err != nil {
		return 0, ErrRangeToInvalid
	}
	return (tt.Year()-ft.Year())*12 + int(tt.Month()-ft.Month()) + 1, nil
}

// ScaleBudgetMinor multiplies a monthly budget in integer paise by months
// without integer overflow, saturating at math.MaxInt64 if exceeded.
func ScaleBudgetMinor(monthlyMinor int64, months int) int64 {
	if monthlyMinor <= 0 || months <= 0 {
		return 0
	}
	hi, lo := bits.Mul64(uint64(monthlyMinor), uint64(months))
	if hi != 0 || lo > math.MaxInt64 {
		return math.MaxInt64
	}
	return int64(lo)
}

// CategorySpentRange returns, for accountID and inclusive [from, to] (YYYY-MM-DD),
// the sum of amount_minor in paise per category id, using the same date predicate
// and account scope as SummaryRange.
func (s *Service) CategorySpentRange(ctx context.Context, accountID, from, to string) (map[string]int64, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	_, _, rangeStart, rangeEnd, err := periodSQLBounds(from, to)
	if err != nil {
		return nil, err
	}
	var rows []struct {
		CategoryID string `db:"category_id"`
		TotalMinor int64  `db:"total_minor"`
	}
	if err := s.app.DB().NewQuery(`
		SELECT le.category AS category_id,
		       COALESCE(SUM(le.amount_minor), 0) AS total_minor
		FROM ledger_entries le
		WHERE le.account = {:account}
		  AND le.direction = 'out'
		  AND (le.deleted_at = '' OR le.deleted_at IS NULL)
		  AND le.occurred_on >= {:rangeStart}
		  AND le.occurred_on <= {:rangeEnd}
		GROUP BY le.category
	`).Bind(dbx.Params{
		"account":    accountID,
		"rangeStart": rangeStart,
		"rangeEnd":   rangeEnd,
	}).All(&rows); err != nil {
		return nil, fmt.Errorf("query category spent range: %w", err)
	}
	out := make(map[string]int64, len(rows))
	for _, r := range rows {
		out[r.CategoryID] = r.TotalMinor
	}
	return out, nil
}

// CategoryBudgetStatusRange returns one BudgetLine for every active (not archived)
// category of accountID that has a budget, with BudgetMinor scaled by
// MonthsTouched(from, to) and SpentMinor summed over [from, to] (SR-5).
// Also returns the number of months touched.
func (s *Service) CategoryBudgetStatusRange(ctx context.Context, accountID, from, to string) ([]BudgetLine, int, error) {
	if err := ctx.Err(); err != nil {
		return nil, 0, err
	}
	months, err := MonthsTouched(from, to)
	if err != nil {
		return nil, 0, err
	}
	spent, err := s.CategorySpentRange(ctx, accountID, from, to)
	if err != nil {
		return nil, 0, err
	}
	cats, err := s.ListAllCategories(ctx, accountID)
	if err != nil {
		return nil, 0, err
	}
	lines := make([]BudgetLine, 0, len(cats))
	for _, c := range cats {
		if c.Archived || c.MonthlyBudgetMinor <= 0 {
			continue
		}
		lines = append(lines, BudgetLine{
			CategoryID:  c.ID,
			Name:        c.Name,
			BudgetMinor: ScaleBudgetMinor(c.MonthlyBudgetMinor, months),
			SpentMinor:  spent[c.ID],
		})
	}
	sort.SliceStable(lines, func(i, j int) bool {
		a, b := foldName(lines[i].Name), foldName(lines[j].Name)
		if a != b {
			return a < b
		}
		return lines[i].CategoryID < lines[j].CategoryID
	})
	return lines, months, nil
}

// BudgetLines returns the active categories with a budget whose spent for
// month is at least nearPercent percent of the budget (over budget included),
// most used first, at most limit rows. The dashboard calls it with
// BudgetNearPercent and BudgetDashboardLimit. A limit of 0 or less returns no
// rows; a nearPercent below 0 counts as 0.
//
// The test is integer math: spent*100 >= budget*nearPercent, in 128 bits so
// large sums cannot overflow. Order is spent*10000/budget descending (basis
// points, rounded down), ties by foldName(name) then id.
func (s *Service) BudgetLines(ctx context.Context, accountID, month string, nearPercent, limit int) ([]BudgetLine, error) {
	all, err := s.CategoryBudgetStatus(ctx, accountID, month)
	if err != nil {
		return nil, err
	}
	if nearPercent < 0 {
		nearPercent = 0
	}
	out := make([]BudgetLine, 0, len(all))
	if limit <= 0 {
		return out, nil
	}
	for _, l := range all {
		if atLeastPercent(l.SpentMinor, l.BudgetMinor, uint64(nearPercent)) {
			out = append(out, l)
		}
	}
	// all is already ordered by name then id; a stable sort keeps that for ties.
	sort.SliceStable(out, func(i, j int) bool {
		return usedBasisPoints(out[i]) > usedBasisPoints(out[j])
	})
	if len(out) > limit {
		out = out[:limit]
	}
	return out, nil
}

// atLeastPercent reports spent*100 >= budget*percent using 128-bit products.
func atLeastPercent(spent, budget int64, percent uint64) bool {
	if spent < 0 || budget <= 0 {
		return false
	}
	lhsHi, lhsLo := bits.Mul64(uint64(spent), 100)
	rhsHi, rhsLo := bits.Mul64(uint64(budget), percent)
	if lhsHi != rhsHi {
		return lhsHi > rhsHi
	}
	return lhsLo >= rhsLo
}

// usedBasisPoints returns spent*10000/budget, rounded down, capped at the
// largest uint64.
func usedBasisPoints(l BudgetLine) uint64 {
	if l.SpentMinor <= 0 || l.BudgetMinor <= 0 {
		return 0
	}
	hi, lo := bits.Mul64(uint64(l.SpentMinor), 10000)
	if hi >= uint64(l.BudgetMinor) {
		return math.MaxUint64
	}
	q, _ := bits.Div64(hi, lo, uint64(l.BudgetMinor))
	return q
}
