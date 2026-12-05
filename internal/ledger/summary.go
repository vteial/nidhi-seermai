package ledger

import (
	"context"
	"fmt"
	"math/bits"
	"strings"

	"github.com/pocketbase/dbx"
)

// CategorySummary holds spending totals for a single category within a month.
type CategorySummary struct {
	CategoryID   string
	CategoryName string
	TotalMinor   int64
	Count        int
	Percent      int
}

// MonthlySummary holds the monthly expense total and per-category breakdown.
type MonthlySummary struct {
	Month      string
	TotalMinor int64
	Count      int
	Categories []CategorySummary
}

// MonthRange holds the earliest and latest YYYY-MM months that have active expenses.
type MonthRange struct {
	Earliest string
	Latest   string
}

// Summary computes monthly expense totals and per-category breakdown for accountID and month.
// Only direction=out, non-deleted rows in [first of month, first of next month) are included.
func (s *Service) Summary(ctx context.Context, accountID, month string) (MonthlySummary, error) {
	if err := ctx.Err(); err != nil {
		return MonthlySummary{}, err
	}

	month = strings.TrimSpace(month)
	if month == "" {
		month = s.CurrentMonth()
	}

	monthStart, monthEnd, err := monthBounds(month)
	if err != nil {
		return MonthlySummary{}, err
	}

	var rows []struct {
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
		  AND le.direction = 'out'
		  AND (le.deleted_at = '' OR le.deleted_at IS NULL)
		  AND le.occurred_on >= {:monthStart}
		  AND le.occurred_on < {:monthEnd}
		GROUP BY le.category, c.name
		ORDER BY total_minor DESC, LOWER(COALESCE(c.name, '')) ASC, COALESCE(c.name, '') ASC
	`).Bind(dbx.Params{
		"account":    accountID,
		"monthStart": monthStart,
		"monthEnd":   monthEnd,
	}).All(&rows); err != nil {
		return MonthlySummary{}, fmt.Errorf("query monthly summary: %w", err)
	}

	var totalMinor int64
	var totalCount int
	for _, r := range rows {
		totalMinor += r.TotalMinor
		totalCount += r.Count
	}

	if totalMinor == 0 {
		return MonthlySummary{
			Month:      month,
			TotalMinor: 0,
			Count:      totalCount,
		}, nil
	}

	categories := make([]CategorySummary, 0, len(rows))
	for _, r := range rows {
		categories = append(categories, CategorySummary{
			CategoryID:   r.CategoryID,
			CategoryName: r.CategoryName,
			TotalMinor:   r.TotalMinor,
			Count:        r.Count,
			Percent:      roundHalfUpPercent(r.TotalMinor, totalMinor),
		})
	}

	return MonthlySummary{
		Month:      month,
		TotalMinor: totalMinor,
		Count:      totalCount,
		Categories: categories,
	}, nil
}

// MonthBounds returns the earliest and latest YYYY-MM months that have active outgoing expenses.
func (s *Service) MonthBounds(ctx context.Context, accountID string) (MonthRange, error) {
	if err := ctx.Err(); err != nil {
		return MonthRange{}, err
	}

	var row struct {
		Earliest string `db:"earliest"`
		Latest   string `db:"latest"`
	}
	if err := s.app.DB().NewQuery(`
		SELECT COALESCE(MIN(substr(occurred_on, 1, 7)), '') AS earliest,
		       COALESCE(MAX(substr(occurred_on, 1, 7)), '') AS latest
		FROM ledger_entries
		WHERE account = {:account}
		  AND direction = 'out'
		  AND (deleted_at = '' OR deleted_at IS NULL)
		  AND length(occurred_on) >= 7
	`).Bind(dbx.Params{
		"account": accountID,
	}).One(&row); err != nil {
		return MonthRange{}, fmt.Errorf("query month bounds: %w", err)
	}

	return MonthRange{
		Earliest: row.Earliest,
		Latest:   row.Latest,
	}, nil
}

// roundHalfUpPercent computes round_half_up(100 * part / total) using exact integer arithmetic.
func roundHalfUpPercent(part, total int64) int {
	if total <= 0 || part <= 0 {
		return 0
	}
	if part >= total {
		return 100
	}
	hi, lo := bits.Mul64(uint64(part), 100)
	lo, carry := bits.Add64(lo, uint64(total)/2, 0)
	hi += carry
	q, _ := bits.Div64(hi, lo, uint64(total))
	return int(q)
}
