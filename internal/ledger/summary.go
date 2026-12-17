package ledger

import (
	"context"
	"fmt"
	"math/bits"
	"strings"
	"time"

	"github.com/pocketbase/dbx"
)

// CategorySummary holds spending totals for a single category within a period.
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

// PeriodSummary holds the expense total and per-category breakdown for an
// inclusive [From, To] calendar-date range.
type PeriodSummary struct {
	From       string
	To         string
	TotalMinor int64
	Count      int
	Categories []CategorySummary
}

// TagSummary holds spending for one tag within a period. An entry with several
// tags is counted under each of them, so the rows are not additive (TT-2).
type TagSummary struct {
	TagID      string
	TagName    string
	TotalMinor int64
	Count      int
}

// ProjectMonthRow holds one project's spending within a period (SP-1).
type ProjectMonthRow struct {
	ProjectID  string
	Name       string
	TotalMinor int64
	Count      int
}

// ProjectMonthNone holds the period's spending that has no project.
type ProjectMonthNone struct {
	TotalMinor int64
	Count      int
}

// ProjectMonth splits a period's spending by project. An expense is in at most
// one project, so Rows plus None add up to the period total (SP-2).
type ProjectMonth struct {
	Rows []ProjectMonthRow
	None ProjectMonthNone
}

// monthDateRange converts a YYYY-MM month string (empty means CurrentMonth) into
// its inclusive first and last calendar dates (YYYY-MM-DD).
func (s *Service) monthDateRange(month string) (normalized, from, to string, err error) {
	month = strings.TrimSpace(month)
	if month == "" {
		month = s.CurrentMonth()
	}
	t, err := time.Parse(MonthLayout, month)
	if err != nil || t.Format(MonthLayout) != month {
		return "", "", "", &Error{Reason: ReasonMonthInvalid, Detail: month}
	}
	return month, t.Format(DateLayout), t.AddDate(0, 1, -1).Format(DateLayout), nil
}

// periodSQLBounds validates an inclusive [from, to] calendar range (YYYY-MM-DD)
// and returns the SQL comparison bounds matching buildLedgerWhere.
func periodSQLBounds(from, to string) (cleanFrom, cleanTo, rangeStart, rangeEnd string, err error) {
	cleanFrom = strings.TrimSpace(from)
	cleanTo = strings.TrimSpace(to)
	if cleanFrom == "" {
		return "", "", "", "", ErrRangeFromInvalid
	}
	if cleanTo == "" {
		return "", "", "", "", ErrRangeToInvalid
	}
	if err := ValidateDateRange(cleanFrom, cleanTo); err != nil {
		return "", "", "", "", err
	}
	return cleanFrom, cleanTo, cleanFrom, cleanTo + " 23:59:59.999Z", nil
}

// ProjectSummaries returns, for accountID and month (YYYY-MM, empty means
// the current month), each project with non-deleted outgoing spending in that
// month (closed projects included), largest amount first, plus the spending
// that has no project. Same predicates and month bounds as Summary.
func (s *Service) ProjectSummaries(ctx context.Context, accountID, month string) (ProjectMonth, error) {
	if err := ctx.Err(); err != nil {
		return ProjectMonth{}, err
	}
	_, from, to, err := s.monthDateRange(month)
	if err != nil {
		return ProjectMonth{}, err
	}
	return s.ProjectSummariesRange(ctx, accountID, from, to)
}

// ProjectSummariesRange returns, for accountID and inclusive [from, to]
// (YYYY-MM-DD), each project with non-deleted outgoing spending in that period
// (closed projects included), largest amount first, plus the spending that has
// no project. Uses the same date predicate as buildLedgerWhere.
func (s *Service) ProjectSummariesRange(ctx context.Context, accountID, from, to string) (ProjectMonth, error) {
	if err := ctx.Err(); err != nil {
		return ProjectMonth{}, err
	}
	_, _, rangeStart, rangeEnd, err := periodSQLBounds(from, to)
	if err != nil {
		return ProjectMonth{}, err
	}
	var rows []struct {
		ProjectID  string `db:"project_id"`
		Name       string `db:"project_name"`
		TotalMinor int64  `db:"total_minor"`
		Count      int    `db:"cnt"`
	}
	if err := s.app.DB().NewQuery(`
		SELECT COALESCE(p.id, '') AS project_id,
		       COALESCE(p.name, '') AS project_name,
		       COALESCE(SUM(le.amount_minor), 0) AS total_minor,
		       COUNT(*) AS cnt
		FROM ledger_entries le
		LEFT JOIN projects p ON p.id = le.project AND p.account = le.account
		WHERE le.account = {:account}
		  AND le.direction = 'out'
		  AND (le.deleted_at = '' OR le.deleted_at IS NULL)
		  AND le.occurred_on >= {:rangeStart}
		  AND le.occurred_on <= {:rangeEnd}
		GROUP BY p.id, p.name
		ORDER BY total_minor DESC, LOWER(COALESCE(p.name, '')) ASC, COALESCE(p.name, '') ASC, COALESCE(p.id, '') ASC
	`).Bind(dbx.Params{
		"account":    accountID,
		"rangeStart": rangeStart,
		"rangeEnd":   rangeEnd,
	}).All(&rows); err != nil {
		return ProjectMonth{}, fmt.Errorf("query project period summary: %w", err)
	}
	out := ProjectMonth{Rows: []ProjectMonthRow{}}
	for _, r := range rows {
		if r.ProjectID == "" {
			out.None = ProjectMonthNone{TotalMinor: r.TotalMinor, Count: r.Count}
			continue
		}
		out.Rows = append(out.Rows, ProjectMonthRow{
			ProjectID: r.ProjectID, Name: r.Name, TotalMinor: r.TotalMinor, Count: r.Count,
		})
	}
	return out, nil
}

// MonthRange holds the earliest and latest YYYY-MM months that have active expenses.
type MonthRange struct {
	Earliest string
	Latest   string
}

// MonthTotal holds spending totals for a single YYYY-MM month.
type MonthTotal struct {
	Month      string
	TotalMinor int64
	Count      int
}

// PeriodGrain selects how PeriodTotals groups an inclusive date range.
type PeriodGrain string

const (
	GrainDay   PeriodGrain = "day"
	GrainWeek  PeriodGrain = "week"
	GrainMonth PeriodGrain = "month"

	// Proposed default cut-offs for non-single-month Summary charts (SR-7, decision 57).
	PeriodDayMaxDays  = 31
	PeriodWeekMaxDays = 186
)

// PeriodBucket holds spending totals for one day, Monday-to-Sunday week, or
// calendar month bucket within a date range.
type PeriodBucket struct {
	From       string
	To         string
	TotalMinor int64
	Count      int
}

// PeriodGrainForRange returns the proposed chart grain for an inclusive
// [from, to] calendar range: day for <= 31 days, week for <= 186 days,
// and month beyond that.
func PeriodGrainForRange(from, to string) (PeriodGrain, error) {
	cleanFrom, cleanTo, _, _, err := periodSQLBounds(from, to)
	if err != nil {
		return "", err
	}
	ft, err := time.Parse(DateLayout, cleanFrom)
	if err != nil {
		return "", ErrRangeFromInvalid
	}
	tt, err := time.Parse(DateLayout, cleanTo)
	if err != nil {
		return "", ErrRangeToInvalid
	}
	days := int(tt.Sub(ft)/(24*time.Hour)) + 1
	if days <= PeriodDayMaxDays {
		return GrainDay, nil
	}
	if days <= PeriodWeekMaxDays {
		return GrainWeek, nil
	}
	return GrainMonth, nil
}

// Summary computes monthly expense totals and per-category breakdown for accountID and month.
// Only direction=out, non-deleted rows in [first of month, first of next month) are included.
func (s *Service) Summary(ctx context.Context, accountID, month string) (MonthlySummary, error) {
	if err := ctx.Err(); err != nil {
		return MonthlySummary{}, err
	}

	normalized, from, to, err := s.monthDateRange(month)
	if err != nil {
		return MonthlySummary{}, err
	}

	ps, err := s.SummaryRange(ctx, accountID, from, to)
	if err != nil {
		return MonthlySummary{}, err
	}

	return MonthlySummary{
		Month:      normalized,
		TotalMinor: ps.TotalMinor,
		Count:      ps.Count,
		Categories: ps.Categories,
	}, nil
}

// SummaryRange computes expense totals and per-category breakdown for accountID
// over the inclusive [from, to] calendar dates (YYYY-MM-DD). Uses the same
// date predicate as buildLedgerWhere.
func (s *Service) SummaryRange(ctx context.Context, accountID, from, to string) (PeriodSummary, error) {
	if err := ctx.Err(); err != nil {
		return PeriodSummary{}, err
	}

	cleanFrom, cleanTo, rangeStart, rangeEnd, err := periodSQLBounds(from, to)
	if err != nil {
		return PeriodSummary{}, err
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
		  AND le.occurred_on >= {:rangeStart}
		  AND le.occurred_on <= {:rangeEnd}
		GROUP BY le.category, c.name
		ORDER BY total_minor DESC, LOWER(COALESCE(c.name, '')) ASC, COALESCE(c.name, '') ASC
	`).Bind(dbx.Params{
		"account":    accountID,
		"rangeStart": rangeStart,
		"rangeEnd":   rangeEnd,
	}).All(&rows); err != nil {
		return PeriodSummary{}, fmt.Errorf("query period summary: %w", err)
	}

	var totalMinor int64
	var totalCount int
	for _, r := range rows {
		totalMinor += r.TotalMinor
		totalCount += r.Count
	}

	if totalMinor == 0 {
		return PeriodSummary{
			From:       cleanFrom,
			To:         cleanTo,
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

	return PeriodSummary{
		From:       cleanFrom,
		To:         cleanTo,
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

// MonthlyTotals returns exactly months entries, oldest first, ending at endMonth (YYYY-MM),
// with a zero entry for any month without expenses.
// Only direction=out, non-deleted rows for accountID are included, fetched in one grouped query.
func (s *Service) MonthlyTotals(ctx context.Context, accountID, endMonth string, months int) ([]MonthTotal, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}

	endMonth = strings.TrimSpace(endMonth)
	endTime, err := time.Parse(MonthLayout, endMonth)
	if err != nil || endTime.Format(MonthLayout) != endMonth {
		return nil, &Error{Reason: ReasonMonthInvalid, Detail: endMonth}
	}

	if months <= 0 {
		return []MonthTotal{}, nil
	}

	startTime := endTime.AddDate(0, -(months - 1), 0)
	windowStart := startTime.Format(DateLayout) + " 00:00:00.000Z"
	windowEnd := endTime.AddDate(0, 1, 0).Format(DateLayout) + " 00:00:00.000Z"

	var rows []struct {
		Month      string `db:"month"`
		TotalMinor int64  `db:"total_minor"`
		Count      int    `db:"cnt"`
	}
	if err := s.app.DB().NewQuery(`
		SELECT substr(le.occurred_on, 1, 7) AS month,
		       COALESCE(SUM(le.amount_minor), 0) AS total_minor,
		       COUNT(*) AS cnt
		FROM ledger_entries le
		WHERE le.account = {:account}
		  AND le.direction = 'out'
		  AND (le.deleted_at = '' OR le.deleted_at IS NULL)
		  AND le.occurred_on >= {:windowStart}
		  AND le.occurred_on < {:windowEnd}
		GROUP BY substr(le.occurred_on, 1, 7)
		ORDER BY month ASC
	`).Bind(dbx.Params{
		"account":     accountID,
		"windowStart": windowStart,
		"windowEnd":   windowEnd,
	}).All(&rows); err != nil {
		return nil, fmt.Errorf("query monthly totals: %w", err)
	}

	byMonth := make(map[string]MonthTotal, len(rows))
	for _, r := range rows {
		byMonth[r.Month] = MonthTotal{
			Month:      r.Month,
			TotalMinor: r.TotalMinor,
			Count:      r.Count,
		}
	}

	out := make([]MonthTotal, months)
	for i := 0; i < months; i++ {
		m := startTime.AddDate(0, i, 0).Format(MonthLayout)
		entry := byMonth[m]
		entry.Month = m
		out[i] = entry
	}
	return out, nil
}

// PeriodTotals returns zero-filled buckets in chronological order for accountID
// over the inclusive [from, to] range (YYYY-MM-DD), grouped by grain (day, week,
// or month; empty selects PeriodGrainForRange). Weeks run Monday to Sunday and
// months are calendar months; the first and last buckets are clipped to [from, to].
// Uses the same date predicate and account scope as SummaryRange.
func (s *Service) PeriodTotals(ctx context.Context, accountID, from, to string, grain PeriodGrain) ([]PeriodBucket, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	cleanFrom, cleanTo, rangeStart, rangeEnd, err := periodSQLBounds(from, to)
	if err != nil {
		return nil, err
	}
	if grain == "" {
		grain, err = PeriodGrainForRange(cleanFrom, cleanTo)
		if err != nil {
			return nil, err
		}
	}
	switch grain {
	case GrainDay, GrainWeek, GrainMonth:
	default:
		return nil, fmt.Errorf("invalid period grain %q", grain)
	}

	var rows []struct {
		Day        string `db:"day"`
		TotalMinor int64  `db:"total_minor"`
		Count      int    `db:"cnt"`
	}
	if err := s.app.DB().NewQuery(`
		SELECT substr(le.occurred_on, 1, 10) AS day,
		       COALESCE(SUM(le.amount_minor), 0) AS total_minor,
		       COUNT(*) AS cnt
		FROM ledger_entries le
		WHERE le.account = {:account}
		  AND le.direction = 'out'
		  AND (le.deleted_at = '' OR le.deleted_at IS NULL)
		  AND le.occurred_on >= {:rangeStart}
		  AND le.occurred_on <= {:rangeEnd}
		GROUP BY substr(le.occurred_on, 1, 10)
		ORDER BY day ASC
	`).Bind(dbx.Params{
		"account":    accountID,
		"rangeStart": rangeStart,
		"rangeEnd":   rangeEnd,
	}).All(&rows); err != nil {
		return nil, fmt.Errorf("query period totals: %w", err)
	}

	type dayTotals struct {
		total int64
		count int
	}
	byDay := make(map[string]dayTotals, len(rows))
	for _, r := range rows {
		byDay[r.Day] = dayTotals{total: r.TotalMinor, count: r.Count}
	}

	fromTime, _ := time.Parse(DateLayout, cleanFrom)
	toTime, _ := time.Parse(DateLayout, cleanTo)

	sumSpan := func(start, end time.Time) (int64, int) {
		var total int64
		var count int
		for d := start; !d.After(end); d = d.AddDate(0, 0, 1) {
			if dt, ok := byDay[d.Format(DateLayout)]; ok {
				total += dt.total
				count += dt.count
			}
		}
		return total, count
	}

	var buckets []PeriodBucket
	switch grain {
	case GrainDay:
		for d := fromTime; !d.After(toTime); d = d.AddDate(0, 0, 1) {
			ds := d.Format(DateLayout)
			dt := byDay[ds]
			buckets = append(buckets, PeriodBucket{
				From:       ds,
				To:         ds,
				TotalMinor: dt.total,
				Count:      dt.count,
			})
		}
	case GrainWeek:
		for curStart := fromTime; !curStart.After(toTime); {
			offsetFromMonday := (int(curStart.Weekday()) + 6) % 7
			curEnd := curStart.AddDate(0, 0, 6-offsetFromMonday)
			if curEnd.After(toTime) {
				curEnd = toTime
			}
			total, count := sumSpan(curStart, curEnd)
			buckets = append(buckets, PeriodBucket{
				From:       curStart.Format(DateLayout),
				To:         curEnd.Format(DateLayout),
				TotalMinor: total,
				Count:      count,
			})
			curStart = curEnd.AddDate(0, 0, 1)
		}
	case GrainMonth:
		for curStart := fromTime; !curStart.After(toTime); {
			curEnd := time.Date(curStart.Year(), curStart.Month()+1, 0, 0, 0, 0, 0, time.UTC)
			if curEnd.After(toTime) {
				curEnd = toTime
			}
			total, count := sumSpan(curStart, curEnd)
			buckets = append(buckets, PeriodBucket{
				From:       curStart.Format(DateLayout),
				To:         curEnd.Format(DateLayout),
				TotalMinor: total,
				Count:      count,
			})
			curStart = curEnd.AddDate(0, 0, 1)
		}
	}
	return buckets, nil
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

// TagSummaries returns, for accountID and month (YYYY-MM), each tag used by a
// non-deleted outgoing entry in that month with its entry count and integer
// paise sum, largest amount first. An entry with several tags is counted under
// each of its tags, so the sum of the rows is not the month total. Untagged
// entries are not listed.
func (s *Service) TagSummaries(ctx context.Context, accountID, month string) ([]TagSummary, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	_, from, to, err := s.monthDateRange(month)
	if err != nil {
		return nil, err
	}
	return s.TagSummariesRange(ctx, accountID, from, to)
}

// TagSummariesRange returns, for accountID and inclusive [from, to]
// (YYYY-MM-DD), each tag used by a non-deleted outgoing entry in that period
// with its entry count and integer paise sum, largest amount first. An entry
// with several tags is counted under each of its tags, so the sum of the rows
// is not the period total. Untagged entries are not listed.
func (s *Service) TagSummariesRange(ctx context.Context, accountID, from, to string) ([]TagSummary, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	_, _, rangeStart, rangeEnd, err := periodSQLBounds(from, to)
	if err != nil {
		return nil, err
	}
	var rows []struct {
		TagID      string `db:"tag_id"`
		TagName    string `db:"tag_name"`
		TotalMinor int64  `db:"total_minor"`
		Count      int    `db:"cnt"`
	}
	if err := s.app.DB().NewQuery(`
		SELECT t.id AS tag_id,
		       t.name AS tag_name,
		       COALESCE(SUM(le.amount_minor), 0) AS total_minor,
		       COUNT(*) AS cnt
		FROM ledger_entries le, json_each(le.tags) je
		JOIN tags t ON t.id = je.value AND t.account = le.account
		WHERE le.account = {:account}
		  AND le.direction = 'out'
		  AND (le.deleted_at = '' OR le.deleted_at IS NULL)
		  AND le.occurred_on >= {:rangeStart}
		  AND le.occurred_on <= {:rangeEnd}
		GROUP BY t.id, t.name
		ORDER BY total_minor DESC, LOWER(t.name) ASC, t.name ASC, t.id ASC
	`).Bind(dbx.Params{
		"account":    accountID,
		"rangeStart": rangeStart,
		"rangeEnd":   rangeEnd,
	}).All(&rows); err != nil {
		return nil, fmt.Errorf("query tag period summary: %w", err)
	}
	out := make([]TagSummary, len(rows))
	for i, r := range rows {
		out[i] = TagSummary{TagID: r.TagID, TagName: r.TagName, TotalMinor: r.TotalMinor, Count: r.Count}
	}
	return out, nil
}
