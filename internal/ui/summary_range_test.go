package ui_test

import (
	"fmt"
	"html"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"testing"

	"github.com/pocketbase/pocketbase/core"
	"github.com/vteial/nidhi-seermai/internal/ledger"
	"github.com/vteial/nidhi-seermai/internal/money"
)

var (
	summaryPresetRe  = regexp.MustCompile(`<a href="([^"]+)" class="quick-pick"( aria-current="true")?>([^<]*)</a>`)
	summaryCustomRe  = regexp.MustCompile(`<details class="summary-custom"( open)?>\s*<summary class="quick-pick"( aria-current="true")?>([^<]*)</summary>`)
	summaryPeriodRe  = regexp.MustCompile(`<div class="summary-period">\s*<span class="muted">([^<]*)</span>\s*<strong class="summary-period-value">([^<]*)</strong>`)
	summaryDateValRe = func(id string) *regexp.Regexp {
		return regexp.MustCompile(`id="` + id + `"\s+name="[a-z]+"\s+type="date"\s+value="([^"]*)"`)
	}
	summaryLedgerTotalRe = regexp.MustCompile(`id="ledger-total" class="ledger-total">([^<]*)<`)
)

func summaryPresetsOf(t testing.TB, body string) []pick {
	t.Helper()
	var out []pick
	for _, m := range summaryPresetRe.FindAllStringSubmatch(body, -1) {
		out = append(out, pick{href: html.UnescapeString(m[1]), current: m[2] != "", label: html.UnescapeString(m[3])})
	}
	return out
}

func summaryCustomState(t testing.TB, body string) (open, current bool, label string) {
	t.Helper()
	m := summaryCustomRe.FindStringSubmatch(body)
	if m == nil {
		t.Fatalf("summary-custom <details> not found in:\n%s", body)
	}
	return m[1] != "", m[2] != "", html.UnescapeString(m[3])
}

func summaryDateInputs(t testing.TB, body string) (from, to string) {
	t.Helper()
	f := summaryDateValRe("summary-from").FindStringSubmatch(body)
	g := summaryDateValRe("summary-to").FindStringSubmatch(body)
	if f == nil || g == nil {
		t.Fatalf("summary-from or summary-to not found in:\n%s", body)
	}
	return f[1], g[1]
}

// D2 & D8: Presets with fixed clocks (Mar 31, Apr 1, Jan 1, Dec 31, leap Feb,
// FY boundaries, Last 3 months parity with Ledger, Last 12 months, disambiguation).
func TestSummaryPresetsFixedClocksAndLedgerParity(t *testing.T) {
	cases := []struct {
		name string
		now  string
		want [6][2]string // this_month, last_month, last_3_months, this_fy, last_fy, last_12
	}{
		{"Mar 31 FY boundary", "2026-03-31 12:00", [6][2]string{
			{"2026-03-01", "2026-03-31"},
			{"2026-02-01", "2026-02-28"},
			{"2026-01-01", "2026-03-31"},
			{"2025-04-01", "2026-03-31"},
			{"2024-04-01", "2025-03-31"},
			{"2025-04-01", "2026-03-31"},
		}},
		{"Apr 1 FY start", "2026-04-01 09:00", [6][2]string{
			{"2026-04-01", "2026-04-30"},
			{"2026-03-01", "2026-03-31"},
			{"2026-02-01", "2026-04-30"},
			{"2026-04-01", "2027-03-31"},
			{"2025-04-01", "2026-03-31"},
			{"2025-05-01", "2026-04-30"},
		}},
		{"Jan 1 00:30 IST", "2027-01-01 00:30", [6][2]string{
			{"2027-01-01", "2027-01-31"},
			{"2026-12-01", "2026-12-31"},
			{"2026-11-01", "2027-01-31"},
			{"2026-04-01", "2027-03-31"},
			{"2025-04-01", "2026-03-31"},
			{"2026-02-01", "2027-01-31"},
		}},
		{"Dec 31 23:30 IST", "2026-12-31 23:30", [6][2]string{
			{"2026-12-01", "2026-12-31"},
			{"2026-11-01", "2026-11-30"},
			{"2026-10-01", "2026-12-31"},
			{"2026-04-01", "2027-03-31"},
			{"2025-04-01", "2026-03-31"},
			{"2026-01-01", "2026-12-31"},
		}},
		{"Leap year February", "2028-02-10 10:00", [6][2]string{
			{"2028-02-01", "2028-02-29"},
			{"2028-01-01", "2028-01-31"},
			{"2027-12-01", "2028-02-29"},
			{"2027-04-01", "2028-03-31"},
			{"2026-04-01", "2027-03-31"},
			{"2027-03-01", "2028-02-29"},
		}},
		{"March after leap Feb", "2028-03-05 10:00", [6][2]string{
			{"2028-03-01", "2028-03-31"},
			{"2028-02-01", "2028-02-29"},
			{"2028-01-01", "2028-03-31"},
			{"2027-04-01", "2028-03-31"},
			{"2026-04-01", "2027-03-31"},
			{"2027-04-01", "2028-03-31"},
		}},
	}

	keys := []string{
		"ledger.period_this_month",
		"ledger.period_last_month",
		"ledger.pick_3_months",
		"summary.period_this_fy",
		"summary.period_last_fy",
		"summary.period_last_12",
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			e := ledgerAt(t, tc.now)
			var ledgerLast3From, ledgerLast3To string
			e.call("en", http.MethodGet, "/ledger", nil, false, http.StatusOK, func(t testing.TB, _ *http.Response, body string) {
				lp := picksOf(t, body)
				u, err := url.Parse(lp[3].href)
				if err != nil {
					t.Fatal(err)
				}
				ledgerLast3From = u.Query().Get("from")
				ledgerLast3To = u.Query().Get("to")
			})

			for _, lang := range []string{"en", "ta"} {
				tr := e.tr(lang)
				e.call(lang, http.MethodGet, "/summary", nil, false, http.StatusOK, func(t testing.TB, _ *http.Response, body string) {
					mustContain(t, body, `<div class="summary-presets" role="group" aria-label="`+esc(tr.T("ledger.picks_aria"))+`">`)
					got := summaryPresetsOf(t, body)
					if len(got) != 6 {
						t.Fatalf("presets = %d, want 6", len(got))
					}
					for i, p := range got {
						u, err := url.Parse(p.href)
						if err != nil {
							t.Fatal(err)
						}
						if u.Query().Get("from") != tc.want[i][0] || u.Query().Get("to") != tc.want[i][1] {
							t.Errorf("preset %d (%s): got %s..%s, want %s..%s", i, p.label, u.Query().Get("from"), u.Query().Get("to"), tc.want[i][0], tc.want[i][1])
						}
						if p.label != tr.T(keys[i]) {
							t.Errorf("preset %d label = %q, want %q", i, p.label, tr.T(keys[i]))
						}
						if p.current != (i == 0) {
							t.Errorf("preset %d current = %v, want %v", i, p.current, i == 0)
						}
					}
					if tc.want[2][0] != ledgerLast3From || tc.want[2][1] != ledgerLast3To {
						t.Errorf("Last 3 months = %s..%s, Ledger pick = %s..%s", tc.want[2][0], tc.want[2][1], ledgerLast3From, ledgerLast3To)
					}
					open, cur, cLabel := summaryCustomState(t, body)
					if open || cur || cLabel != tr.T("summary.period_custom") {
						t.Errorf("Custom state = (open=%v, cur=%v, label=%q)", open, cur, cLabel)
					}
				})
			}
		})
	}

	// Mar 31 / March after leap Feb: This FY and Last 12 months share identical dates;
	// the &range= hint keeps the clicked preset active.
	t.Run("range hint disambiguates Mar 31 overlap", func(t *testing.T) {
		e := ledgerAt(t, "2026-03-31 12:00")
		e.call("en", http.MethodGet, "/summary?from=2025-04-01&to=2026-03-31&range=last_12", nil, false, http.StatusOK, func(t testing.TB, _ *http.Response, body string) {
			got := summaryPresetsOf(t, body)
			if got[3].current || !got[5].current {
				t.Errorf("Mar 31 range=last_12: this_fy=%v last_12=%v, want false/true", got[3].current, got[5].current)
			}
		})
		e.call("en", http.MethodGet, "/summary?from=2025-04-01&to=2026-03-31&range=this_fy", nil, false, http.StatusOK, func(t testing.TB, _ *http.Response, body string) {
			got := summaryPresetsOf(t, body)
			if !got[3].current || got[5].current {
				t.Errorf("Mar 31 range=this_fy: this_fy=%v last_12=%v, want true/false", got[3].current, got[5].current)
			}
		})
	})
}

// D2, D4, D5: ?month= compatibility, from/to precedence over month, custom equal to
// one month renders single-month view (stepper + chart + budgets), non-month renders period view.
func TestSummaryMonthCompatibilityPrecedenceAndSingleMonthDetection(t *testing.T) {
	e := ledgerAt(t, "2026-12-10 10:00")
	food, err := e.svc.CreateCategoryWithBudget(t.Context(), e.acc, "Budgeted", "1000")
	if err != nil {
		t.Fatal(err)
	}
	mk := func(amount, date string) {
		t.Helper()
		if _, err := e.svc.Create(t.Context(), e.acc, e.user, ledger.Input{
			Amount: amount, CategoryID: food.ID, OccurredOn: date,
		}); err != nil {
			t.Fatal(err)
		}
	}
	mk("300", "2026-11-15")
	mk("200", "2026-12-05")
	mk("450", "2028-02-29") // leap-year Feb

	// 1. ?month=2026-11 keeps working, renders single-month view, and marks Last month active.
	e.call("en", http.MethodGet, "/summary?month=2026-11", nil, false, http.StatusOK, func(t testing.TB, _ *http.Response, body string) {
		mustContain(t, body, `class="month-stepper"`, `id="summary-trend-heading"`, `class="summary-budget"`, `₹300`, `Month total: ₹300`)
		mustNotContain(t, body, `class="summary-period"`, `Period total:`)
		got := summaryPresetsOf(t, body)
		if !got[1].current {
			t.Errorf("Last month not current for ?month=2026-11")
		}
		open, cur, _ := summaryCustomState(t, body)
		if open || cur {
			t.Errorf("Custom must stay closed for ?month=2026-11")
		}
	})

	// 2. from/to win over month.
	e.call("en", http.MethodGet, "/summary?month=2026-11&from=2026-12-01&to=2026-12-31", nil, false, http.StatusOK, func(t testing.TB, _ *http.Response, body string) {
		mustContain(t, body, `summary-total-amount">₹200<`, `Month total: ₹200`, `<strong class="stepper-current">Dec 2026</strong>`)
		mustNotContain(t, body, `Month total: ₹300`, `<strong class="stepper-current">Nov 2026</strong>`)
		got := summaryPresetsOf(t, body)
		if !got[0].current {
			t.Errorf("This month not current when from/to equal current month")
		}
	})

	// 3. Custom dates equal to a single calendar month (leap Feb 2028) render single-month view
	// (stepper, 12-month chart, budget line, one-month wording) and mark Custom open + active.
	e.call("en", http.MethodGet, "/summary?from=2028-02-01&to=2028-02-29", nil, false, http.StatusOK, func(t testing.TB, _ *http.Response, body string) {
		mustContain(t, body, `class="month-stepper"`, `Feb 2028`, `id="summary-trend-heading"`, `class="summary-budget"`, `₹450`, `Month total: ₹450`)
		mustNotContain(t, body, `class="summary-period"`, `Period total:`)
		open, cur, _ := summaryCustomState(t, body)
		if !open || !cur {
			t.Errorf("Custom should be open and current for custom leap Feb: open=%v cur=%v", open, cur)
		}
	})

	// 4. Leap Feb missing Feb 29 (2028-02-01..2028-02-28) is NOT a full calendar month -> period view.
	e.call("en", http.MethodGet, "/summary?from=2028-02-01&to=2028-02-28", nil, false, http.StatusOK, func(t testing.TB, _ *http.Response, body string) {
		mustContain(t, body, `class="summary-period"`, `No expenses in this period.`)
		mustNotContain(t, body, `class="month-stepper"`, `id="summary-trend-heading"`, `class="summary-budget"`)
	})

	// 5. Custom dates matching a preset mark that preset active and keep Custom closed.
	e.call("en", http.MethodGet, "/summary?f=1&from=2026-10-01&to=2026-12-31", nil, false, http.StatusOK, func(t testing.TB, _ *http.Response, body string) {
		got := summaryPresetsOf(t, body)
		if !got[2].current {
			t.Errorf("Last 3 months should be active when Custom matches its dates")
		}
		open, cur, _ := summaryCustomState(t, body)
		if open || cur {
			t.Errorf("Custom should be closed when dates match a preset: open=%v cur=%v", open, cur)
		}
	})
}

// Review fix 2: Custom ranges ending on a month end (or starting on day 1 without ending on month end,
// or spanning multiple months) must render the period view, never single-month.
func TestSummaryNonMonthCustomBoundaryRanges(t *testing.T) {
	e := ledgerAt(t, "2026-12-10 10:00")
	food, err := e.svc.CreateCategoryWithBudget(t.Context(), e.acc, "Budgeted", "1000")
	if err != nil {
		t.Fatal(err)
	}
	mk := func(amount, date string) {
		t.Helper()
		if _, err := e.svc.Create(t.Context(), e.acc, e.user, ledger.Input{
			Amount: amount, CategoryID: food.ID, OccurredOn: date,
		}); err != nil {
			t.Fatal(err)
		}
	}
	mk("300", "2026-11-15")
	mk("100", "2026-12-01")
	mk("200", "2026-12-05")
	mk("400", "2026-12-31")

	cases := []struct {
		name      string
		from      string
		to        string
		wantTotal string
	}{
		{"ends on month end but starts day 2", "2026-12-02", "2026-12-31", "₹600"},
		{"starts day 1 but ends day 30", "2026-12-01", "2026-12-30", "₹300"},
		{"multi-month Nov 1 to Dec 31", "2026-11-01", "2026-12-31", "₹1,000"},
	}

	for _, lang := range []string{"en", "ta"} {
		tr := e.tr(lang)
		for _, tc := range cases {
			t.Run(lang+"/"+tc.name, func(t *testing.T) {
				wantPeriod := tr.T("ledger.period_range_both",
					"from", formatDateLongTest(tr, tc.from),
					"to", formatDateLongTest(tr, tc.to))
				path := fmt.Sprintf("/summary?from=%s&to=%s", tc.from, tc.to)
				e.call(lang, http.MethodGet, path, nil, false, http.StatusOK, func(t testing.TB, _ *http.Response, body string) {
					mustContain(t, body,
						`class="summary-period"`,
						esc(tr.T("ledger.saved_period_label")),
						esc(wantPeriod),
						`summary-total-amount">`+tc.wantTotal+`<`,
						esc(tr.T("summary.by_project_total_range", "amount", tc.wantTotal)),
						esc(tr.T("summary.by_project_note_range")),
					)
					mustNotContain(t, body,
						`class="month-stepper"`,
						`id="summary-trend-heading"`,
						`class="summary-budget"`,
						esc(tr.T("summary.by_project_total", "amount", tc.wantTotal)),
					)
					open, cur, _ := summaryCustomState(t, body)
					if !open || !cur {
						t.Errorf("%s %s: Custom must be open and current, got open=%v cur=%v", lang, tc.name, open, cur)
					}
				})
			})
		}
	}
}

// D3 & D8: Invalid ranges return 422, show Ledger's error.range.* messages in EN & TA,
// open Custom with submitted inputs, and render default This month result below.
func TestSummaryInvalidRangesShowErrorAndDefaultThisMonth(t *testing.T) {
	e := ledgerAt(t, "2026-12-10 10:00")
	food := e.foodID()
	if _, err := e.svc.Create(t.Context(), e.acc, e.user, ledger.Input{
		Amount: "1234", CategoryID: food, OccurredOn: "2026-12-05",
	}); err != nil {
		t.Fatal(err)
	}
	if _, err := e.svc.Create(t.Context(), e.acc, e.user, ledger.Input{
		Amount: "9999", CategoryID: food, OccurredOn: "2024-10-05",
	}); err != nil {
		t.Fatal(err)
	}

	cases := []struct {
		name        string
		path        string
		errKey      string
		wantFrom    string
		wantTo      string
		invalidFrom bool
		invalidTo   bool
	}{
		{"missing from with f=1", "/summary?f=1&from=&to=2026-12-05", "error.range.from_required", "", "2026-12-05", true, false},
		{"missing to with f=1", "/summary?f=1&from=2026-12-01&to=", "error.range.to_required", "2026-12-01", "", false, true},
		{"missing to without f=1", "/summary?from=2026-12-01", "error.range.to_required", "2026-12-01", "", false, true},
		{"missing from without f=1", "/summary?to=2026-12-05", "error.range.from_required", "", "2026-12-05", true, false},
		{"invalid from date", "/summary?f=1&from=2026-02-30&to=2026-12-05", "error.range.from_invalid", "2026-02-30", "2026-12-05", true, false},
		{"invalid to date", "/summary?f=1&from=2026-12-01&to=not-a-date", "error.range.to_invalid", "2026-12-01", "not-a-date", false, true},
		{"from after to", "/summary?f=1&from=2026-12-10&to=2026-12-01", "error.range.order", "2026-12-10", "2026-12-01", true, true},
		{"over 3 years", "/summary?f=1&from=2023-01-01&to=2026-01-01", "error.range.too_wide", "2023-01-01", "2026-01-01", true, true},
	}

	for _, lang := range []string{"en", "ta"} {
		tr := e.tr(lang)
		for _, tc := range cases {
			t.Run(lang+"/"+tc.name, func(t *testing.T) {
				e.call(lang, http.MethodGet, tc.path, nil, false, http.StatusUnprocessableEntity, func(t testing.TB, _ *http.Response, body string) {
					mustContain(t, body,
						`<small id="summary-range-error" class="field-error range-error" role="alert">`+esc(tr.T(tc.errKey))+`</small>`,
						`₹1,234`,
						`class="month-stepper"`,
					)
					mustNotContain(t, body, `₹9,999`)
					from, to := summaryDateInputs(t, body)
					if from != tc.wantFrom || to != tc.wantTo {
						t.Errorf("inputs = (%q, %q), want (%q, %q)", from, to, tc.wantFrom, tc.wantTo)
					}
					open, cur, _ := summaryCustomState(t, body)
					if !open || cur {
						t.Errorf("on error Custom must be open=true cur=false, got open=%v cur=%v", open, cur)
					}
					gotPresets := summaryPresetsOf(t, body)
					if !gotPresets[0].current {
						t.Errorf("This month must remain active when rendering fallback on error")
					}
					fromTag := body[strings.Index(body, `id="summary-from"`):]
					fromTag = fromTag[:strings.Index(fromTag, `>`)]
					if strings.Contains(fromTag, `aria-invalid="true"`) != tc.invalidFrom {
						t.Errorf("summary-from aria-invalid=%v, want %v", !tc.invalidFrom, tc.invalidFrom)
					}
					toTag := body[strings.Index(body, `id="summary-to"`):]
					toTag = toTag[:strings.Index(toTag, `>`)]
					if strings.Contains(toTag, `aria-invalid="true"`) != tc.invalidTo {
						t.Errorf("summary-to aria-invalid=%v, want %v", !tc.invalidTo, tc.invalidTo)
					}
				})
			})
		}
	}

	// Empty both with f=1 falls back cleanly to default This month with 200 OK.
	e.call("en", http.MethodGet, "/summary?f=1&from=&to=", nil, false, http.StatusOK, func(t testing.TB, _ *http.Response, body string) {
		mustNotContain(t, body, `id="summary-range-error"`)
		mustContain(t, body, `₹1,234`)
	})
}

// D5, D6, D8: Period wording (EN & TA), no chart/budgets on multi-month, empty period wording,
// totals parity, drill-down equality into Ledger (category, project, No project, tag),
// and cross-account isolation across periods.
func TestSummaryPeriodViewDrillDownEmptyAndIsolation(t *testing.T) {
	e := ledgerAt(t, "2026-12-10 10:00")
	food, err := e.svc.CreateCategoryWithBudget(t.Context(), e.acc, "Dining", "1000")
	if err != nil {
		t.Fatal(err)
	}
	transRec, err := e.app.FindFirstRecordByFilter("categories", "account = {:acc} && name = 'Transport'", map[string]any{"acc": e.acc})
	if err != nil {
		t.Fatal(err)
	}
	projA, err := e.svc.CreateProject(t.Context(), e.acc, ledger.ProjectInput{Name: "Home Upgrade"})
	if err != nil {
		t.Fatal(err)
	}

	add := func(cat, amount, date, project string, tags ...string) {
		t.Helper()
		if _, err := e.svc.Create(t.Context(), e.acc, e.user, ledger.Input{
			Amount: amount, CategoryID: cat, OccurredOn: date, ProjectID: project, Tags: tags,
		}); err != nil {
			t.Fatal(err)
		}
	}

	// Seed across FY 2026-27 (2026-04-01..2027-03-31) plus an excluded entry before Last FY.
	add(food.ID, "500", "2025-03-31", projA.ID, "Travel") // excluded from This FY and Last FY
	add(food.ID, "600", "2026-04-01", projA.ID, "Travel", "Work")
	add(transRec.Id, "400", "2026-10-15", projA.ID, "Travel")
	add(food.ID, "250", "2026-12-02", "", "Work")

	// Second account with big spending inside This FY and Last 12 months.
	otherAcc, _ := createSecondAccountUser(t, e.app)
	otherUsr, err := e.app.FindAuthRecordByEmail("users", "second@example.invalid")
	if err != nil {
		t.Fatal(err)
	}
	otherUser := otherUsr.Id
	catCol, _ := e.app.FindCollectionByNameOrId("categories")
	otherCat := core.NewRecord(catCol)
	otherCat.Set("account", otherAcc)
	otherCat.Set("name", "Secret Cat")
	if err := e.app.Save(otherCat); err != nil {
		t.Fatal(err)
	}
	otherProj, err := e.svc.CreateProject(t.Context(), otherAcc, ledger.ProjectInput{Name: "Secret Project"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := e.svc.Create(t.Context(), otherAcc, otherUser, ledger.Input{
		Amount: "88888", CategoryID: otherCat.Id, OccurredOn: "2026-05-05", ProjectID: otherProj.ID, Tags: []string{"SecretTag"},
	}); err != nil {
		t.Fatal(err)
	}

	// 1. This FY (2026-04-01..2027-03-31): total = 600 + 400 + 250 = ₹1,250.
	// Check period header, no chart, no budgets, period wording in EN and TA, no Account B leak.
	for _, lang := range []string{"en", "ta"} {
		tr := e.tr(lang)
		wantPeriod := tr.T("ledger.period_range_both",
			"from", formatDateLongTest(tr, "2026-04-01"),
			"to", formatDateLongTest(tr, "2027-03-31"))
		e.call(lang, http.MethodGet, "/summary?from=2026-04-01&to=2027-03-31&range=this_fy", nil, false, http.StatusOK, func(t testing.TB, _ *http.Response, body string) {
			mustContain(t, body,
				`class="summary-period"`,
				esc(tr.T("ledger.saved_period_label")),
				esc(wantPeriod),
				`₹1,250`,
				esc(tr.T("summary.by_project_caption", "month", wantPeriod)),
				esc(tr.T("summary.by_project_note_range")),
				esc(tr.T("summary.by_project_total_range", "amount", "₹1,250")),
				esc(tr.T("summary.by_tag_caption", "month", wantPeriod)),
				esc(tr.T("summary.by_tag_note_range")),
			)
			mustNotContain(t, body,
				`class="month-stepper"`,
				`id="summary-trend-heading"`,
				`class="summary-budget"`,
				`Secret Cat`, `Secret Project`, `SecretTag`, `88,888`,
				esc(tr.T("summary.by_project_note")),
				esc(tr.T("summary.by_tag_note")),
			)
			m := summaryPeriodRe.FindStringSubmatch(body)
			if m == nil || html.UnescapeString(m[2]) != wantPeriod {
				t.Errorf("%s: period header match = %v, want %q", lang, m, wantPeriod)
			}
		})
	}

	// 2. Drill-down equality (D6): follow every category, project, No project and tag link
	// on This FY into /ledger and verify the Ledger total equals the Summary row amount.
	var fyBody string
	e.call("en", http.MethodGet, "/summary?from=2026-04-01&to=2027-03-31&range=this_fy", nil, false, http.StatusOK, func(t testing.TB, _ *http.Response, body string) {
		fyBody = body
	})

	rowLinkRe := regexp.MustCompile(`<a class="summary-category-row" href="([^"]+)">\s*<span class="summary-category-name">([^<]+)</span>\s*<span class="amount">([^<]+)</span>`)
	catMatches := rowLinkRe.FindAllStringSubmatch(fyBody, -1)
	if len(catMatches) != 2 {
		t.Fatalf("expected 2 category rows, got %d", len(catMatches))
	}
	tableLinkRe := regexp.MustCompile(`<th scope="row"><a href="([^"]+)"[^>]*>([^<]+)</a></th>\s*<td class="num">\d+</td>\s*<td class="num amount">([^<]+)</td>`)
	tableMatches := tableLinkRe.FindAllStringSubmatch(fyBody, -1)
	// Expected: Home Upgrade (₹1,000), No project (₹250), Travel (₹1,000), Work (₹850) -> 4 links.
	if len(tableMatches) != 4 {
		t.Fatalf("expected 4 project/tag links, got %d (%v)", len(tableMatches), tableMatches)
	}

	allLinks := append(catMatches, tableMatches...)
	for _, lm := range allLinks {
		href := html.UnescapeString(lm[1])
		label := lm[2]
		wantAmt := lm[3]
		u, err := url.Parse(href)
		if err != nil {
			t.Fatalf("parse drill-down %q: %v", href, err)
		}
		if u.Path != "/ledger" || u.Query().Get("from") != "2026-04-01" || u.Query().Get("to") != "2027-03-31" {
			t.Fatalf("drill-down %q (%s) missing expected from/to", href, label)
		}
		e.call("en", http.MethodGet, href, nil, false, http.StatusOK, func(t testing.TB, _ *http.Response, ledgerBody string) {
			tm := summaryLedgerTotalRe.FindStringSubmatch(ledgerBody)
			if tm == nil {
				t.Fatalf("ledger-total missing on %s", href)
			}
			wantTotalText := "Total this filter: " + wantAmt
			if tm[1] != wantTotalText {
				t.Errorf("drill-down %s (%s): Ledger total = %q, want %q", label, href, tm[1], wantTotalText)
			}
		})
	}

	// Also verify single-month drill-down (category, No project, tag) matches Ledger total.
	var singleBody string
	e.call("en", http.MethodGet, "/summary", nil, false, http.StatusOK, func(t testing.TB, _ *http.Response, body string) {
		singleBody = body
	})
	for _, lm := range rowLinkRe.FindAllStringSubmatch(singleBody, -1) {
		href := html.UnescapeString(lm[1])
		wantAmt := lm[3]
		e.call("en", http.MethodGet, href, nil, false, http.StatusOK, func(t testing.TB, _ *http.Response, ledgerBody string) {
			tm := summaryLedgerTotalRe.FindStringSubmatch(ledgerBody)
			if tm == nil || tm[1] != "Total this filter: "+wantAmt {
				t.Errorf("single-month category drill-down %s: got %v, want %q", href, tm, wantAmt)
			}
		})
	}

	// 3. Empty multi-month period shows summary.empty_range and summary.by_tag_empty_range in EN and TA,
	// with no chart, no budget lines, and no By project card.
	for _, lang := range []string{"en", "ta"} {
		tr := e.tr(lang)
		e.call(lang, http.MethodGet, "/summary?from=2025-04-01&to=2026-03-31&range=last_fy", nil, false, http.StatusOK, func(t testing.TB, _ *http.Response, body string) {
			mustContain(t, body,
				esc(tr.T("summary.empty_range")),
				esc(tr.T("summary.by_tag_empty_range")),
				fmt.Sprintf(`aria-current="true">%s</a>`, esc(tr.T("summary.period_last_fy"))),
				money.Format(0, money.List),
			)
			mustNotContain(t, body, `summary-by-project`, `summary-trend`, `summary-budget`, `88,888`)
		})
	}
}
