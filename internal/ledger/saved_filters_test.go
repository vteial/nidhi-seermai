package ledger_test

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/vteial/nidhi-seermai/internal/ledger"
	"github.com/vteial/nidhi-seermai/internal/money"
)

func savedFilterNames(list []ledger.SavedFilter) []string {
	out := make([]string, len(list))
	for i, sf := range list {
		out[i] = sf.Name
	}
	return out
}

func TestSavedFilterCreateListOrderGetAndDelete(t *testing.T) {
	f := newFixture(t, nil)
	ctx := context.Background()

	// Empty initially.
	list, err := f.svc.ListSavedFilters(ctx, f.accountA)
	if err != nil {
		t.Fatalf("ListSavedFilters empty: %v", err)
	}
	if len(list) != 0 {
		t.Fatalf("got %d filters, want 0", len(list))
	}

	// Create several filters with mixed case and padding; named periods ignore dates.
	sfZ, err := f.svc.CreateSavedFilter(ctx, f.accountA, ledger.SavedFilterInput{
		Name:       "  zeta  ",
		Period:     ledger.PeriodLast30,
		FromDate:   "2026-01-01", // ignored for named periods
		ToDate:     "2026-01-31",
		CategoryID: f.foodCatA,
		TagID:      "tag1",
		Query:      "  lunch ",
	})
	if err != nil {
		t.Fatalf("CreateSavedFilter zeta: %v", err)
	}
	if sfZ.Name != "zeta" || sfZ.FromDate != "" || sfZ.ToDate != "" || sfZ.CategoryID != f.foodCatA || sfZ.TagID != "tag1" || sfZ.Query != "lunch" {
		t.Fatalf("unexpected saved filter: %+v", sfZ)
	}

	sfA, err := f.svc.CreateSavedFilter(ctx, f.accountA, ledger.SavedFilterInput{
		Name:   "Alpha",
		Period: ledger.PeriodThisMonth,
	})
	if err != nil {
		t.Fatalf("CreateSavedFilter Alpha: %v", err)
	}

	sfB, err := f.svc.CreateSavedFilter(ctx, f.accountA, ledger.SavedFilterInput{
		Name:     "beta",
		Period:   ledger.PeriodRange,
		FromDate: "2026-10-01",
		ToDate:   "2026-10-31",
	})
	if err != nil {
		t.Fatalf("CreateSavedFilter beta: %v", err)
	}
	if sfB.FromDate != "2026-10-01" || sfB.ToDate != "2026-10-31" {
		t.Fatalf("range dates not stored: %+v", sfB)
	}

	// List order ignores capitals: Alpha, beta, zeta.
	list, err = f.svc.ListSavedFilters(ctx, f.accountA)
	if err != nil {
		t.Fatalf("ListSavedFilters: %v", err)
	}
	if got := savedFilterNames(list); !slices.Equal(got, []string{"Alpha", "beta", "zeta"}) {
		t.Errorf("ListSavedFilters order = %v, want [Alpha beta zeta]", got)
	}

	// GetSavedFilter returns exact filter.
	gotA, err := f.svc.GetSavedFilter(ctx, f.accountA, sfA.ID)
	if err != nil || gotA.Name != "Alpha" || gotA.Period != ledger.PeriodThisMonth {
		t.Errorf("GetSavedFilter = (%+v, %v)", gotA, err)
	}

	// Delete removes only the targeted filter.
	del, err := f.svc.DeleteSavedFilter(ctx, f.accountA, sfB.ID)
	if err != nil || del.ID != sfB.ID {
		t.Fatalf("DeleteSavedFilter = (%+v, %v)", del, err)
	}
	list, err = f.svc.ListSavedFilters(ctx, f.accountA)
	if err != nil {
		t.Fatal(err)
	}
	if got := savedFilterNames(list); !slices.Equal(got, []string{"Alpha", "zeta"}) {
		t.Errorf("after delete list = %v, want [Alpha zeta]", got)
	}

	// Deleting again returns ErrNotFound.
	_, err = f.svc.DeleteSavedFilter(ctx, f.accountA, sfB.ID)
	wantReason(t, err, ledger.ReasonNotFound)
	_, err = f.svc.GetSavedFilter(ctx, f.accountA, sfB.ID)
	wantReason(t, err, ledger.ReasonNotFound)
}

func TestSavedFilterValidationRulesAndLimit(t *testing.T) {
	f := newFixture(t, nil)
	ctx := context.Background()

	// Empty / whitespace -> required.
	for _, bad := range []string{"", "   ", "\t\n "} {
		_, err := f.svc.CreateSavedFilter(ctx, f.accountA, ledger.SavedFilterInput{
			Name:   bad,
			Period: ledger.PeriodThisMonth,
		})
		wantReason(t, err, ledger.ReasonSavedFilterNameRequired)
	}

	// Control characters and invalid UTF-8 -> invalid.
	for _, bad := range []string{
		"a\nb", "a\rb", "a\tb", "a\x00b", "\x00", "a\x7fb", "a\u2028b", "a\u2029b",
		"bad\xffutf8",
	} {
		_, err := f.svc.CreateSavedFilter(ctx, f.accountA, ledger.SavedFilterInput{
			Name:   bad,
			Period: ledger.PeriodThisMonth,
		})
		wantReason(t, err, ledger.ReasonSavedFilterNameInvalid)
	}

	// 40 runes pass (including Tamil), 41 fail.
	ok40 := strings.Repeat("a", 40)
	if sf, err := f.svc.CreateSavedFilter(ctx, f.accountA, ledger.SavedFilterInput{
		Name:   "  " + ok40 + "  ",
		Period: ledger.PeriodThisMonth,
	}); err != nil || sf.Name != ok40 {
		t.Fatalf("40 ASCII runes with padding: (%+v, %v)", sf, err)
	}
	_, err := f.svc.CreateSavedFilter(ctx, f.accountA, ledger.SavedFilterInput{
		Name:   strings.Repeat("a", 41),
		Period: ledger.PeriodThisMonth,
	})
	wantReason(t, err, ledger.ReasonSavedFilterNameTooLong)

	ta40 := strings.Repeat("த", 40)
	if sf, err := f.svc.CreateSavedFilter(ctx, f.accountA, ledger.SavedFilterInput{
		Name:   ta40,
		Period: ledger.PeriodLastMonth,
	}); err != nil || sf.Name != ta40 {
		t.Fatalf("40 Tamil runes: (%+v, %v)", sf, err)
	}
	_, err = f.svc.CreateSavedFilter(ctx, f.accountA, ledger.SavedFilterInput{
		Name:   strings.Repeat("த", 41),
		Period: ledger.PeriodLastMonth,
	})
	wantReason(t, err, ledger.ReasonSavedFilterNameTooLong)

	// Duplicate ignoring capitals (including Unicode fold).
	if _, err := f.svc.CreateSavedFilter(ctx, f.accountA, ledger.SavedFilterInput{
		Name:   "Groceries",
		Period: ledger.PeriodThisMonth,
	}); err != nil {
		t.Fatal(err)
	}
	for _, dup := range []string{"groceries", "GROCERIES", "  GrOcErIeS  "} {
		_, err := f.svc.CreateSavedFilter(ctx, f.accountA, ledger.SavedFilterInput{
			Name:   dup,
			Period: ledger.PeriodLast30,
		})
		wantReason(t, err, ledger.ReasonSavedFilterNameDuplicate)
	}

	// Invalid periods rejected.
	for _, badPeriod := range []ledger.SavedFilterPeriod{"", "none", "weekly", "all"} {
		_, err := f.svc.CreateSavedFilter(ctx, f.accountA, ledger.SavedFilterInput{
			Name:   "Bad period " + string(badPeriod),
			Period: badPeriod,
		})
		wantReason(t, err, ledger.ReasonSavedFilterPeriodInvalid)
	}

	// Range period requires at least one date and valid ValidateDateRange.
	_, err = f.svc.CreateSavedFilter(ctx, f.accountA, ledger.SavedFilterInput{
		Name:   "Empty range",
		Period: ledger.PeriodRange,
	})
	wantReason(t, err, ledger.ReasonSavedFilterPeriodInvalid)

	for _, tc := range []struct {
		name, from, to string
		want           ledger.Reason
	}{
		{"invalid from", "2026-02-30", "2026-03-01", ledger.ReasonRangeFromInvalid},
		{"invalid to", "2026-01-01", "2026-99-01", ledger.ReasonRangeToInvalid},
		{"from after to", "2026-12-10", "2026-12-01", ledger.ReasonRangeOrder},
		{"too wide 1097d", "2023-01-01", "2026-01-01", ledger.ReasonRangeTooWide},
	} {
		_, err := f.svc.CreateSavedFilter(ctx, f.accountA, ledger.SavedFilterInput{
			Name:     tc.name,
			Period:   ledger.PeriodRange,
			FromDate: tc.from,
			ToDate:   tc.to,
		})
		wantReason(t, err, tc.want)
	}

	// One-sided ranges and 1,096-day boundary are valid.
	if _, err := f.svc.CreateSavedFilter(ctx, f.accountA, ledger.SavedFilterInput{
		Name:     "From only",
		Period:   ledger.PeriodRange,
		FromDate: "2026-01-01",
	}); err != nil {
		t.Fatalf("From only range failed: %v", err)
	}
	if _, err := f.svc.CreateSavedFilter(ctx, f.accountA, ledger.SavedFilterInput{
		Name:   "To only",
		Period: ledger.PeriodRange,
		ToDate: "2026-12-31",
	}); err != nil {
		t.Fatalf("To only range failed: %v", err)
	}

	// Fill up to 20 filters on accountA (currently 5 exist).
	for i := 6; i <= ledger.MaxSavedFiltersPerAccount; i++ {
		if _, err := f.svc.CreateSavedFilter(ctx, f.accountA, ledger.SavedFilterInput{
			Name:   fmt.Sprintf("Filter %02d", i),
			Period: ledger.PeriodThisYear,
		}); err != nil {
			t.Fatalf("create filter %d: %v", i, err)
		}
	}
	// 21st filter hits limit.
	_, err = f.svc.CreateSavedFilter(ctx, f.accountA, ledger.SavedFilterInput{
		Name:   "Filter 21",
		Period: ledger.PeriodThisMonth,
	})
	wantReason(t, err, ledger.ReasonSavedFilterLimit)

	// Duplicate at 20 still reports duplicate, not limit.
	_, err = f.svc.CreateSavedFilter(ctx, f.accountA, ledger.SavedFilterInput{
		Name:   "GROCERIES",
		Period: ledger.PeriodThisMonth,
	})
	wantReason(t, err, ledger.ReasonSavedFilterNameDuplicate)

	// Deleting one makes room for a new one.
	all, _ := f.svc.ListSavedFilters(ctx, f.accountA)
	if _, err := f.svc.DeleteSavedFilter(ctx, f.accountA, all[0].ID); err != nil {
		t.Fatal(err)
	}
	if _, err := f.svc.CreateSavedFilter(ctx, f.accountA, ledger.SavedFilterInput{
		Name:   "Replacement",
		Period: ledger.PeriodLast90,
	}); err != nil {
		t.Fatalf("create after delete failed: %v", err)
	}
}

func TestSavedFilterAccountIsolation(t *testing.T) {
	f := newFixture(t, nil)
	ctx := context.Background()

	sfA, err := f.svc.CreateSavedFilter(ctx, f.accountA, ledger.SavedFilterInput{
		Name:   "Shared Name",
		Period: ledger.PeriodThisMonth,
	})
	if err != nil {
		t.Fatal(err)
	}

	// Same name allowed in accountB, and accountA's filters are invisible to accountB.
	sfB, err := f.svc.CreateSavedFilter(ctx, f.accountB, ledger.SavedFilterInput{
		Name:   "Shared Name",
		Period: ledger.PeriodLastMonth,
	})
	if err != nil {
		t.Fatalf("accountB same name failed: %v", err)
	}

	listB, err := f.svc.ListSavedFilters(ctx, f.accountB)
	if err != nil {
		t.Fatal(err)
	}
	if len(listB) != 1 || listB[0].ID != sfB.ID {
		t.Errorf("accountB list = %+v, want only %s", listB, sfB.ID)
	}

	// Cross-account Get and Delete return ErrNotFound.
	_, err = f.svc.GetSavedFilter(ctx, f.accountB, sfA.ID)
	wantReason(t, err, ledger.ReasonNotFound)
	_, err = f.svc.DeleteSavedFilter(ctx, f.accountB, sfA.ID)
	wantReason(t, err, ledger.ReasonNotFound)

	// accountA's filter still intact.
	if got, err := f.svc.GetSavedFilter(ctx, f.accountA, sfA.ID); err != nil || got.Name != "Shared Name" {
		t.Errorf("accountA filter disturbed: (%+v, %v)", got, err)
	}
}

func TestResolvePeriod(t *testing.T) {
	ist, err := time.LoadLocation("Asia/Kolkata")
	if err != nil {
		t.Fatalf("LoadLocation Asia/Kolkata: %v", err)
	}
	cases := []struct {
		name     string
		today    time.Time
		period   ledger.SavedFilterPeriod
		wantFrom string
		wantTo   string
	}{
		// Leap-year February (2024-02-15)
		{"leap_feb_this_month", time.Date(2024, 2, 15, 10, 0, 0, 0, ist), ledger.PeriodThisMonth, "2024-02-01", "2024-02-29"},
		{"leap_feb_last_month", time.Date(2024, 2, 15, 10, 0, 0, 0, ist), ledger.PeriodLastMonth, "2024-01-01", "2024-01-31"},
		{"leap_mar_last_month", time.Date(2024, 3, 31, 23, 59, 0, 0, ist), ledger.PeriodLastMonth, "2024-02-01", "2024-02-29"},
		{"leap_feb_last_30", time.Date(2024, 3, 1, 12, 0, 0, 0, ist), ledger.PeriodLast30, "2024-02-01", "2024-03-01"},

		// Non-leap February
		{"nonleap_feb_this_month", time.Date(2026, 2, 10, 9, 0, 0, 0, ist), ledger.PeriodThisMonth, "2026-02-01", "2026-02-28"},
		{"nonleap_mar_last_month", time.Date(2026, 3, 31, 9, 0, 0, 0, ist), ledger.PeriodLastMonth, "2026-02-01", "2026-02-28"},

		// Year boundary (1 January)
		{"jan1_this_month", time.Date(2026, 1, 1, 0, 1, 0, 0, ist), ledger.PeriodThisMonth, "2026-01-01", "2026-01-31"},
		{"jan1_last_month", time.Date(2026, 1, 1, 0, 1, 0, 0, ist), ledger.PeriodLastMonth, "2025-12-01", "2025-12-31"},
		{"jan1_last_30", time.Date(2026, 1, 1, 0, 1, 0, 0, ist), ledger.PeriodLast30, "2025-12-03", "2026-01-01"},
		{"jan1_last_90", time.Date(2026, 1, 1, 0, 1, 0, 0, ist), ledger.PeriodLast90, "2025-10-04", "2026-01-01"},
		{"jan1_this_year", time.Date(2026, 1, 1, 0, 1, 0, 0, ist), ledger.PeriodThisYear, "2026-01-01", "2026-12-31"},

		// Last day of a month (31 May, 30 April, 31 Dec)
		{"may31_this_month", time.Date(2026, 5, 31, 22, 0, 0, 0, ist), ledger.PeriodThisMonth, "2026-05-01", "2026-05-31"},
		{"may31_last_month", time.Date(2026, 5, 31, 22, 0, 0, 0, ist), ledger.PeriodLastMonth, "2026-04-01", "2026-04-30"},
		{"apr30_last_30", time.Date(2026, 4, 30, 12, 0, 0, 0, ist), ledger.PeriodLast30, "2026-04-01", "2026-04-30"},
		{"dec31_last_90", time.Date(2026, 12, 31, 12, 0, 0, 0, ist), ledger.PeriodLast90, "2026-10-03", "2026-12-31"},
		{"dec31_this_year", time.Date(2026, 12, 31, 12, 0, 0, 0, ist), ledger.PeriodThisYear, "2026-01-01", "2026-12-31"},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			from, to, err := ledger.ResolvePeriod(tc.period, tc.today)
			if err != nil {
				t.Fatalf("ResolvePeriod(%q, %v) err = %v", tc.period, tc.today, err)
			}
			if from != tc.wantFrom || to != tc.wantTo {
				t.Errorf("ResolvePeriod(%q, %s) = (%q, %q), want (%q, %q)",
					tc.period, tc.today.Format("2006-01-02"), from, to, tc.wantFrom, tc.wantTo)
			}
		})
	}

	// Range or unknown period returns error from ResolvePeriod.
	for _, p := range []ledger.SavedFilterPeriod{ledger.PeriodRange, "bogus"} {
		if _, _, err := ledger.ResolvePeriod(p, time.Date(2026, 12, 9, 0, 0, 0, 0, ist)); err == nil {
			t.Errorf("ResolvePeriod(%q) succeeded, want error", p)
		}
	}

	// Service.ResolveSavedFilterRange uses APP_TZ clock (e.g. 2026-12-31 19:00 UTC is 2027-01-01 00:30 IST).
	f := newFixture(t, nil)
	f.svc.WithNow(func() time.Time {
		return time.Date(2026, 12, 31, 19, 0, 0, 0, time.UTC)
	})
	from, to, err := f.svc.ResolveSavedFilterRange(ledger.SavedFilter{Period: ledger.PeriodThisMonth})
	if err != nil || from != "2027-01-01" || to != "2027-01-31" {
		t.Errorf("ResolveSavedFilterRange(IST Jan 1) = (%q, %q, %v), want (2027-01-01, 2027-01-31, nil)", from, to, err)
	}
	from, to, err = f.svc.ResolveSavedFilterRange(ledger.SavedFilter{
		Period:   ledger.PeriodRange,
		FromDate: "2026-11-01",
		ToDate:   "2026-11-15",
	})
	if err != nil || from != "2026-11-01" || to != "2026-11-15" {
		t.Errorf("ResolveSavedFilterRange(range) = (%q, %q, %v)", from, to, err)
	}
}

func TestSavedFilterProjectRoundTrip(t *testing.T) {
	ctx := context.Background()
	f := newFixture(t, nil)

	proj, err := f.svc.CreateProject(ctx, f.accountA, ledger.ProjectInput{Name: "Kitchen"})
	if err != nil {
		t.Fatalf("CreateProject: %v", err)
	}

	sfProj, err := f.svc.CreateSavedFilter(ctx, f.accountA, ledger.SavedFilterInput{
		Name:      "Kitchen filter",
		Period:    ledger.PeriodThisMonth,
		ProjectID: " " + proj.ID + " ",
	})
	if err != nil {
		t.Fatalf("CreateSavedFilter project: %v", err)
	}
	if sfProj.ProjectID != proj.ID {
		t.Errorf("sfProj.ProjectID = %q, want %q", sfProj.ProjectID, proj.ID)
	}

	sfNone, err := f.svc.CreateSavedFilter(ctx, f.accountA, ledger.SavedFilterInput{
		Name:      "No project filter",
		Period:    ledger.PeriodLast30,
		ProjectID: ledger.ProjectFilterNone,
	})
	if err != nil {
		t.Fatalf("CreateSavedFilter none: %v", err)
	}
	if sfNone.ProjectID != ledger.ProjectFilterNone {
		t.Errorf("sfNone.ProjectID = %q, want %q", sfNone.ProjectID, ledger.ProjectFilterNone)
	}

	sfAll, err := f.svc.CreateSavedFilter(ctx, f.accountA, ledger.SavedFilterInput{
		Name:   "All projects filter",
		Period: ledger.PeriodThisYear,
	})
	if err != nil {
		t.Fatalf("CreateSavedFilter all: %v", err)
	}
	if sfAll.ProjectID != "" {
		t.Errorf("sfAll.ProjectID = %q, want empty", sfAll.ProjectID)
	}

	gotProj, err := f.svc.GetSavedFilter(ctx, f.accountA, sfProj.ID)
	if err != nil || gotProj.ProjectID != proj.ID {
		t.Errorf("GetSavedFilter(proj) = (%+v, %v), want ProjectID=%q", gotProj, err, proj.ID)
	}

	list, err := f.svc.ListSavedFilters(ctx, f.accountA)
	if err != nil {
		t.Fatalf("ListSavedFilters: %v", err)
	}
	byID := map[string]ledger.SavedFilter{}
	for _, sf := range list {
		byID[sf.ID] = sf
	}
	if byID[sfProj.ID].ProjectID != proj.ID {
		t.Errorf("ListSavedFilters[sfProj].ProjectID = %q, want %q", byID[sfProj.ID].ProjectID, proj.ID)
	}
	if byID[sfNone.ID].ProjectID != ledger.ProjectFilterNone {
		t.Errorf("ListSavedFilters[sfNone].ProjectID = %q, want %q", byID[sfNone.ID].ProjectID, ledger.ProjectFilterNone)
	}
	if byID[sfAll.ID].ProjectID != "" {
		t.Errorf("ListSavedFilters[sfAll].ProjectID = %q, want empty", byID[sfAll.ID].ProjectID)
	}
}

func TestSavedFilterAmountRoundTripAndNormalization(t *testing.T) {
	ctx := context.Background()
	f := newFixture(t, nil)
	ptr := func(v int64) *int64 { return &v }
	eqPtr := func(a, b *int64) bool {
		if a == nil || b == nil {
			return a == b
		}
		return *a == *b
	}

	// Account B has its own saved filter that must remain unaffected.
	sfB, err := f.svc.CreateSavedFilter(ctx, f.accountB, ledger.SavedFilterInput{
		Name:     "Account B Spend",
		Period:   ledger.PeriodThisMonth,
		MinMinor: ptr(99900),
		MaxMinor: ptr(199900),
	})
	if err != nil {
		t.Fatalf("accountB CreateSavedFilter: %v", err)
	}

	cases := []struct {
		name             string
		inMin, inMax     *int64
		wantMin, wantMax *int64
	}{
		{"min only", ptr(50000), nil, ptr(50000), nil},
		{"max only", nil, ptr(500000), nil, ptr(500000)},
		{"both", ptr(50000), ptr(500000), ptr(50000), ptr(500000)},
		{"equal bounds", ptr(100), ptr(100), ptr(100), ptr(100)},
		{"max allowed", ptr(1), ptr(money.MaxMinor), ptr(1), ptr(money.MaxMinor)},
		{"neither", nil, nil, nil, nil},
		{"zero min", ptr(0), nil, nil, nil},
		{"negative min", ptr(-500), nil, nil, nil},
		{"too large max", nil, ptr(money.MaxMinor + 1), nil, nil},
		{"invalid min keeps valid max", ptr(0), ptr(25000), nil, ptr(25000)},
		{"invalid max keeps valid min", ptr(25000), ptr(money.MaxMinor + 1), ptr(25000), nil},
		{"min above max clears both", ptr(500000), ptr(50000), nil, nil},
	}

	createdByID := map[string]struct{ min, max *int64 }{}
	for _, tc := range cases {
		sf, err := f.svc.CreateSavedFilter(ctx, f.accountA, ledger.SavedFilterInput{
			Name:     tc.name,
			Period:   ledger.PeriodThisMonth,
			MinMinor: tc.inMin,
			MaxMinor: tc.inMax,
		})
		if err != nil {
			t.Fatalf("%s: CreateSavedFilter err = %v", tc.name, err)
		}
		if !eqPtr(sf.MinMinor, tc.wantMin) || !eqPtr(sf.MaxMinor, tc.wantMax) {
			t.Errorf("%s: created = (%v, %v), want (%v, %v)", tc.name, sf.MinMinor, sf.MaxMinor, tc.wantMin, tc.wantMax)
		}
		got, err := f.svc.GetSavedFilter(ctx, f.accountA, sf.ID)
		if err != nil || !eqPtr(got.MinMinor, tc.wantMin) || !eqPtr(got.MaxMinor, tc.wantMax) {
			t.Errorf("%s: GetSavedFilter = (%v, %v, %v), want (%v, %v)", tc.name, got.MinMinor, got.MaxMinor, err, tc.wantMin, tc.wantMax)
		}
		createdByID[sf.ID] = struct{ min, max *int64 }{tc.wantMin, tc.wantMax}
	}

	list, err := f.svc.ListSavedFilters(ctx, f.accountA)
	if err != nil {
		t.Fatalf("ListSavedFilters: %v", err)
	}
	if len(list) != len(cases) {
		t.Fatalf("ListSavedFilters count = %d, want %d", len(list), len(cases))
	}
	for _, sf := range list {
		want, ok := createdByID[sf.ID]
		if !ok {
			t.Fatalf("unexpected filter in accountA list: %+v", sf)
		}
		if !eqPtr(sf.MinMinor, want.min) || !eqPtr(sf.MaxMinor, want.max) {
			t.Errorf("ListSavedFilters[%s] = (%v, %v), want (%v, %v)", sf.Name, sf.MinMinor, sf.MaxMinor, want.min, want.max)
		}
	}

	gotB, err := f.svc.GetSavedFilter(ctx, f.accountB, sfB.ID)
	if err != nil || !eqPtr(gotB.MinMinor, ptr(99900)) || !eqPtr(gotB.MaxMinor, ptr(199900)) {
		t.Errorf("accountB filter disturbed: (%+v, %v)", gotB, err)
	}
}
