package ledger

import (
	"context"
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

const (
	// MaxSavedFilterNameLength is the longest saved filter name, counted in runes (SF-1).
	MaxSavedFilterNameLength = 40

	// MaxSavedFiltersPerAccount is the maximum number of saved filters per account (SF-3).
	MaxSavedFiltersPerAccount = 20
)

// SavedFilterPeriod classifies the date range behaviour of a SavedFilter (SF-2).
type SavedFilterPeriod string

const (
	PeriodThisMonth SavedFilterPeriod = "this_month"
	PeriodLastMonth SavedFilterPeriod = "last_month"
	PeriodLast30    SavedFilterPeriod = "last_30"
	PeriodLast90    SavedFilterPeriod = "last_90"
	PeriodThisYear  SavedFilterPeriod = "this_year"
	PeriodRange     SavedFilterPeriod = "range"
)

// ValidSavedFilterPeriods lists every supported SavedFilterPeriod value.
var ValidSavedFilterPeriods = []SavedFilterPeriod{
	PeriodThisMonth,
	PeriodLastMonth,
	PeriodLast30,
	PeriodLast90,
	PeriodThisYear,
	PeriodRange,
}

// IsValid reports whether p is one of the six supported saved filter periods.
func (p SavedFilterPeriod) IsValid() bool {
	switch p {
	case PeriodThisMonth, PeriodLastMonth, PeriodLast30, PeriodLast90, PeriodThisYear, PeriodRange:
		return true
	default:
		return false
	}
}

// Saved filter service error reasons and sentinels (SF-1 to SF-7).
const (
	ReasonSavedFilterNameRequired  Reason = "saved_filter_required"
	ReasonSavedFilterNameTooLong   Reason = "saved_filter_too_long"
	ReasonSavedFilterNameInvalid   Reason = "saved_filter_invalid"
	ReasonSavedFilterNameDuplicate Reason = "saved_filter_duplicate"
	ReasonSavedFilterLimit         Reason = "saved_filter_limit"
	ReasonSavedFilterPeriodInvalid Reason = "saved_filter_period_invalid"
)

var (
	ErrSavedFilterNameRequired  = &Error{Reason: ReasonSavedFilterNameRequired}
	ErrSavedFilterNameTooLong   = &Error{Reason: ReasonSavedFilterNameTooLong}
	ErrSavedFilterNameInvalid   = &Error{Reason: ReasonSavedFilterNameInvalid}
	ErrSavedFilterNameDuplicate = &Error{Reason: ReasonSavedFilterNameDuplicate}
	ErrSavedFilterLimit         = &Error{Reason: ReasonSavedFilterLimit}
	ErrSavedFilterPeriodInvalid = &Error{Reason: ReasonSavedFilterPeriodInvalid}
)

// SavedFilter represents an account-scoped saved Ledger filter.
type SavedFilter struct {
	ID         string
	AccountID  string
	Name       string
	Period     SavedFilterPeriod
	FromDate   string
	ToDate     string
	CategoryID string
	TagID      string
	ProjectID  string
	Query      string
	MinMinor   *int64
	MaxMinor   *int64
	Created    string
}

// SavedFilterInput holds raw fields for creating a saved filter.
type SavedFilterInput struct {
	Name       string
	Period     SavedFilterPeriod
	FromDate   string
	ToDate     string
	CategoryID string
	TagID      string
	ProjectID  string
	Query      string
	MinMinor   *int64
	MaxMinor   *int64
}

// ResolvePeriod resolves a named period (this_month, last_month, last_30,
// last_90, this_year) to inclusive YYYY-MM-DD bounds relative to today's
// calendar date. Returns ErrSavedFilterPeriodInvalid for range or unknown periods.
func ResolvePeriod(period SavedFilterPeriod, today time.Time) (from, to string, err error) {
	y, m, d := today.Date()
	day := time.Date(y, m, d, 0, 0, 0, 0, time.UTC)

	switch period {
	case PeriodThisMonth:
		start := time.Date(y, m, 1, 0, 0, 0, 0, time.UTC)
		end := start.AddDate(0, 1, -1)
		return start.Format(DateLayout), end.Format(DateLayout), nil
	case PeriodLastMonth:
		thisMonthStart := time.Date(y, m, 1, 0, 0, 0, 0, time.UTC)
		start := thisMonthStart.AddDate(0, -1, 0)
		end := thisMonthStart.AddDate(0, 0, -1)
		return start.Format(DateLayout), end.Format(DateLayout), nil
	case PeriodLast30:
		start := day.AddDate(0, 0, -29)
		return start.Format(DateLayout), day.Format(DateLayout), nil
	case PeriodLast90:
		start := day.AddDate(0, 0, -89)
		return start.Format(DateLayout), day.Format(DateLayout), nil
	case PeriodThisYear:
		start := time.Date(y, time.January, 1, 0, 0, 0, 0, time.UTC)
		end := time.Date(y, time.December, 31, 0, 0, 0, 0, time.UTC)
		return start.Format(DateLayout), end.Format(DateLayout), nil
	default:
		return "", "", &Error{Reason: ReasonSavedFilterPeriodInvalid, Detail: string(period)}
	}
}

// ResolveSavedFilterRange returns the inclusive (from, to) dates for sf using
// the service's APP_TZ clock for named periods, or sf's stored fixed range.
func (s *Service) ResolveSavedFilterRange(sf SavedFilter) (from, to string, err error) {
	if sf.Period == PeriodRange {
		from = strings.TrimSpace(sf.FromDate)
		to = strings.TrimSpace(sf.ToDate)
		if from == "" && to == "" {
			return "", "", &Error{Reason: ReasonSavedFilterPeriodInvalid, Detail: "empty_range"}
		}
		if err := ValidateDateRange(from, to); err != nil {
			return "", "", err
		}
		return from, to, nil
	}
	return ResolvePeriod(sf.Period, s.now().In(s.loc))
}

// normalizeSavedFilterName trims raw and enforces SF-1 rules: 1 to
// MaxSavedFilterNameLength runes, valid UTF-8, no control characters.
func normalizeSavedFilterName(raw string) (string, error) {
	name := strings.TrimSpace(raw)
	if name == "" {
		return "", &Error{Reason: ReasonSavedFilterNameRequired}
	}
	if !utf8.ValidString(name) {
		return "", &Error{Reason: ReasonSavedFilterNameInvalid, Detail: "invalid_utf8"}
	}
	for _, r := range name {
		if unicode.IsControl(r) || r == '\u2028' || r == '\u2029' {
			return "", &Error{Reason: ReasonSavedFilterNameInvalid, Detail: "control_character"}
		}
	}
	if utf8.RuneCountInString(name) > MaxSavedFilterNameLength {
		return "", &Error{Reason: ReasonSavedFilterNameTooLong}
	}
	return name, nil
}

func optionalMinor(v int64) *int64 {
	if v <= 0 {
		return nil
	}
	out := v
	return &out
}

// normalizeSavedFilterAmounts drops bounds outside (0, money.MaxMinor] and
// clears both when min exceeds max (AM-7, matching SF-6 no-error normalization).
func normalizeSavedFilterAmounts(minIn, maxIn *int64) (*int64, *int64) {
	var minOut, maxOut *int64
	if minIn != nil && *minIn > 0 && *minIn <= money.MaxMinor {
		v := *minIn
		minOut = &v
	}
	if maxIn != nil && *maxIn > 0 && *maxIn <= money.MaxMinor {
		v := *maxIn
		maxOut = &v
	}
	if minOut != nil && maxOut != nil && *minOut > *maxOut {
		return nil, nil
	}
	return minOut, maxOut
}

func recordToSavedFilter(rec *core.Record) SavedFilter {
	return SavedFilter{
		ID:         rec.Id,
		AccountID:  rec.GetString("account"),
		Name:       rec.GetString("name"),
		Period:     SavedFilterPeriod(rec.GetString("period")),
		FromDate:   rec.GetString("from_date"),
		ToDate:     rec.GetString("to_date"),
		CategoryID: rec.GetString("category"),
		TagID:      rec.GetString("tag"),
		ProjectID:  rec.GetString("project"),
		Query:      rec.GetString("q"),
		MinMinor:   optionalMinor(int64(rec.GetInt("min_amount_minor"))),
		MaxMinor:   optionalMinor(int64(rec.GetInt("max_amount_minor"))),
		Created:    rec.GetString("created"),
	}
}

func findSavedFilterRecord(app core.App, accountID, id string) (*core.Record, error) {
	id = strings.TrimSpace(id)
	if id == "" {
		return nil, ErrNotFound
	}
	rec, err := app.FindFirstRecordByFilter(
		"saved_filters",
		"id = {:id} && account = {:account}",
		dbx.Params{"id": id, "account": accountID},
	)
	if err != nil || rec == nil {
		return nil, ErrNotFound
	}
	return rec, nil
}

// ListSavedFilters returns every saved filter of accountID ordered by name
// ignoring capitals (foldName).
func (s *Service) ListSavedFilters(ctx context.Context, accountID string) ([]SavedFilter, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	var rows []struct {
		ID         string `db:"id"`
		AccountID  string `db:"account"`
		Name       string `db:"name"`
		Period     string `db:"period"`
		FromDate   string `db:"from_date"`
		ToDate     string `db:"to_date"`
		CategoryID string `db:"category"`
		TagID      string `db:"tag"`
		ProjectID  string `db:"project"`
		Query      string `db:"q"`
		MinMinor   int64  `db:"min_amount_minor"`
		MaxMinor   int64  `db:"max_amount_minor"`
		Created    string `db:"created"`
	}
	if err := s.app.DB().NewQuery(`
		SELECT id, account, name, period, from_date, to_date, category, tag, project, q,
		       COALESCE(min_amount_minor, 0) AS min_amount_minor,
		       COALESCE(max_amount_minor, 0) AS max_amount_minor,
		       created
		FROM saved_filters
		WHERE account = {:account}
	`).Bind(dbx.Params{"account": accountID}).All(&rows); err != nil {
		return nil, fmt.Errorf("list saved filters: %w", err)
	}
	out := make([]SavedFilter, len(rows))
	for i, r := range rows {
		out[i] = SavedFilter{
			ID:         r.ID,
			AccountID:  r.AccountID,
			Name:       r.Name,
			Period:     SavedFilterPeriod(r.Period),
			FromDate:   r.FromDate,
			ToDate:     r.ToDate,
			CategoryID: r.CategoryID,
			TagID:      r.TagID,
			ProjectID:  r.ProjectID,
			Query:      r.Query,
			MinMinor:   optionalMinor(r.MinMinor),
			MaxMinor:   optionalMinor(r.MaxMinor),
			Created:    r.Created,
		}
	}
	sort.SliceStable(out, func(i, j int) bool {
		fi, fj := foldName(out[i].Name), foldName(out[j].Name)
		if fi != fj {
			return fi < fj
		}
		return out[i].ID < out[j].ID
	})
	return out, nil
}

// GetSavedFilter returns a single saved filter belonging to accountID.
// Returns ErrNotFound for unknown or foreign IDs (SF-7).
func (s *Service) GetSavedFilter(ctx context.Context, accountID, id string) (SavedFilter, error) {
	if err := ctx.Err(); err != nil {
		return SavedFilter{}, err
	}
	rec, err := findSavedFilterRecord(s.app, accountID, id)
	if err != nil {
		return SavedFilter{}, err
	}
	return recordToSavedFilter(rec), nil
}

// CreateSavedFilter validates and saves a new filter for accountID, enforcing
// name rules, case-insensitive uniqueness, the 20-filter limit, and period/range rules.
func (s *Service) CreateSavedFilter(ctx context.Context, accountID string, in SavedFilterInput) (SavedFilter, error) {
	if err := ctx.Err(); err != nil {
		return SavedFilter{}, err
	}
	cleanName, err := normalizeSavedFilterName(in.Name)
	if err != nil {
		return SavedFilter{}, err
	}
	period := SavedFilterPeriod(strings.TrimSpace(string(in.Period)))
	if !period.IsValid() {
		return SavedFilter{}, &Error{Reason: ReasonSavedFilterPeriodInvalid, Detail: string(period)}
	}

	var fromDate, toDate string
	if period == PeriodRange {
		fromDate = strings.TrimSpace(in.FromDate)
		toDate = strings.TrimSpace(in.ToDate)
		if fromDate == "" && toDate == "" {
			return SavedFilter{}, &Error{Reason: ReasonSavedFilterPeriodInvalid, Detail: "range_dates_required"}
		}
		if err := ValidateDateRange(fromDate, toDate); err != nil {
			return SavedFilter{}, err
		}
	}

	catID := strings.TrimSpace(in.CategoryID)
	tagID := strings.TrimSpace(in.TagID)
	projID := strings.TrimSpace(in.ProjectID)
	query := strings.TrimSpace(in.Query)
	minMinor, maxMinor := normalizeSavedFilterAmounts(in.MinMinor, in.MaxMinor)

	var out SavedFilter
	err = s.app.RunInTransaction(func(tx core.App) error {
		var rows []struct {
			ID   string `db:"id"`
			Name string `db:"name"`
		}
		if err := tx.DB().NewQuery(`SELECT id, name FROM saved_filters WHERE account = {:account}`).
			Bind(dbx.Params{"account": accountID}).All(&rows); err != nil {
			return fmt.Errorf("check saved filters: %w", err)
		}
		want := foldName(cleanName)
		for _, r := range rows {
			if foldName(r.Name) == want {
				return &Error{Reason: ReasonSavedFilterNameDuplicate}
			}
		}
		if len(rows) >= MaxSavedFiltersPerAccount {
			return &Error{Reason: ReasonSavedFilterLimit}
		}

		col, err := tx.FindCollectionByNameOrId("saved_filters")
		if err != nil {
			return fmt.Errorf("find saved_filters collection: %w", err)
		}
		rec := core.NewRecord(col)
		rec.Set("account", accountID)
		rec.Set("name", cleanName)
		rec.Set("period", string(period))
		rec.Set("from_date", fromDate)
		rec.Set("to_date", toDate)
		rec.Set("category", catID)
		rec.Set("tag", tagID)
		rec.Set("project", projID)
		rec.Set("q", query)
		if minMinor != nil {
			rec.Set("min_amount_minor", *minMinor)
		}
		if maxMinor != nil {
			rec.Set("max_amount_minor", *maxMinor)
		}
		if err := tx.Save(rec); err != nil {
			return fmt.Errorf("create saved filter: %w", err)
		}
		out = recordToSavedFilter(rec)
		return nil
	})
	if err != nil {
		return SavedFilter{}, unwrapServiceError(err)
	}
	return out, nil
}

// DeleteSavedFilter permanently deletes a saved filter belonging to accountID.
// Returns ErrNotFound for unknown or foreign IDs (SF-7).
func (s *Service) DeleteSavedFilter(ctx context.Context, accountID, id string) (SavedFilter, error) {
	if err := ctx.Err(); err != nil {
		return SavedFilter{}, err
	}
	rec, err := findSavedFilterRecord(s.app, accountID, id)
	if err != nil {
		return SavedFilter{}, err
	}
	deleted := recordToSavedFilter(rec)
	if err := s.app.Delete(rec); err != nil {
		return SavedFilter{}, fmt.Errorf("delete saved filter: %w", err)
	}
	return deleted, nil
}
