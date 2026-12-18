package ui_test

import (
	"fmt"
	"html"
	"net/http"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"testing"

	"github.com/pocketbase/pocketbase/core"
	"github.com/vteial/nidhi-seermai/internal/ledger"
	"github.com/vteial/nidhi-seermai/internal/money"
)

var (
	summarySelectRe  = regexp.MustCompile(`(?s)<select id="summary-period-select" class="summary-period-select" data-summary-period>(.*?)</select>`)
	summaryOptionRe  = regexp.MustCompile(`<option value="([^"]*)"( selected)?>([^<]*)</option>`)
	summaryAppliedRe = regexp.MustCompile(`<div class="summary-applied">\s*<h2 class="summary-applied-heading">([^<]*)</h2>\s*<p class="summary-applied-range muted">([^<]*)</p>\s*</div>`)
	summaryDateValRe = func(id string) *regexp.Regexp {
		return regexp.MustCompile(`id="` + id + `"\s+name="[a-z]+"\s+type="date"\s+value="([^"]*)"`)
	}
	summaryLedgerTotalRe = regexp.MustCompile(`id="ledger-total" class="ledger-total">([^<]*)<`)
)

func summaryPresetsOf(t testing.TB, body string) []pick {
	t.Helper()
	sm := summarySelectRe.FindStringSubmatch(body)
	if sm == nil {
		t.Fatalf("summary-period-select not found in:\n%s", body)
	}
	var out []pick
	for _, m := range summaryOptionRe.FindAllStringSubmatch(sm[1], -1) {
		out = append(out, pick{href: html.UnescapeString(m[1]), current: m[2] != "", label: html.UnescapeString(m[3])})
	}
	return out
}

func summaryCustomOption(t testing.TB, body string) (present, selected bool, label string) {
	t.Helper()
	opts := summaryPresetsOf(t, body)
	for _, o := range opts {
		if o.href == "" {
			return true, o.current, o.label
		}
	}
	return false, false, ""
}

func summaryAppliedOf(t testing.TB, body string) (heading, rangeLine string) {
	t.Helper()
	m := summaryAppliedRe.FindStringSubmatch(body)
	if m == nil {
		t.Fatalf("summary-applied section not found in:\n%s", body)
	}
	return html.UnescapeString(m[1]), html.UnescapeString(m[2])
}

func assertSummaryFormOrder(t testing.TB, body string) {
	t.Helper()
	formIdx := strings.Index(body, `<article class="summary-form-card">`)
	appliedIdx := strings.Index(body, `<div class="summary-applied">`)
	totalIdx := strings.Index(body, `<article class="summary-total">`)
	if formIdx < 0 || appliedIdx < 0 || totalIdx < 0 || !(formIdx < appliedIdx && appliedIdx < totalIdx) {
		t.Errorf("DOM order must be form card (%d) < applied filter (%d) < total spent (%d)", formIdx, appliedIdx, totalIdx)
	}
}

func assertStepperActive(t testing.TB, body, wantMonthLabel string) {
	t.Helper()
	if strings.Contains(body, `month-stepper-inactive`) {
		t.Errorf("expected active stepper, got month-stepper-inactive")
	}
	mustContain(t, body,
		`<div class="month-stepper" role="group"`,
		`<strong class="stepper-current">`+esc(wantMonthLabel)+`</strong>`,
	)
}

func assertStepperGreyed(t testing.TB, body string) {
	t.Helper()
	mustContain(t, body,
		`<div class="month-stepper month-stepper-inactive" role="group"`,
		`aria-disabled="true"`,
		`<strong class="stepper-current">&ndash;</strong>`,
	)
	i := strings.Index(body, `class="month-stepper month-stepper-inactive"`)
	if i >= 0 {
		end := strings.Index(body[i:], `</div>`)
		if end > 0 && strings.Contains(body[i:i+end], `<a `) {
			t.Errorf("greyed stepper must contain no links: %s", body[i:i+end])
		}
	}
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
					assertSummaryFormOrder(t, body)
					mustContain(t, body,
						`<label for="summary-period-select" class="visually-hidden">`+esc(tr.T("ledger.saved_period_label"))+`</label>`,
						`<a href="/summary" role="button" class="secondary outline">`+esc(tr.T("ledger.reset"))+`</a>`,
					)
					mustNotContain(t, mainBody(body), `summary-presets`, `summary-custom`, `summary-range-bar`, `quick-pick`, `data-draft`, `page-header`)
					heading, rangeLine := summaryAppliedOf(t, body)
					wantDates := tr.T("ledger.period_range_both", "from", formatDateLongTest(tr, tc.want[0][0]), "to", formatDateLongTest(tr, tc.want[0][1]))
					wantLine := tr.T(keys[0]) + " · " + wantDates
					if heading != tr.T("summary.applied_heading") || rangeLine != wantLine {
						t.Errorf("%s applied = (%q, %q), want (%q, %q)", lang, heading, rangeLine, tr.T("summary.applied_heading"), wantLine)
					}
					got := summaryPresetsOf(t, body)
					if len(got) != 6 {
						t.Fatalf("dropdown options = %d, want 6", len(got))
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
							t.Errorf("preset %d selected = %v, want %v", i, p.current, i == 0)
						}
					}
					if tc.want[2][0] != ledgerLast3From || tc.want[2][1] != ledgerLast3To {
						t.Errorf("Last 3 months = %s..%s, Ledger pick = %s..%s", tc.want[2][0], tc.want[2][1], ledgerLast3From, ledgerLast3To)
					}
					present, sel, _ := summaryCustomOption(t, body)
					if present || sel {
						t.Errorf("Custom option must be absent when This month matches: present=%v selected=%v", present, sel)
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

	// 1. ?month=2026-11 keeps working, renders single-month view, active stepper, and selects Last month.
	e.call("en", http.MethodGet, "/summary?month=2026-11", nil, false, http.StatusOK, func(t testing.TB, _ *http.Response, body string) {
		assertStepperActive(t, body, "Nov 2026")
		mustContain(t, body, `id="summary-trend-heading"`, `class="summary-budget"`, `₹300`, `Month total: ₹300`)
		mustNotContain(t, body, `Period total:`)
		got := summaryPresetsOf(t, body)
		if !got[1].current {
			t.Errorf("Last month not selected for ?month=2026-11")
		}
		present, sel, _ := summaryCustomOption(t, body)
		if present || sel {
			t.Errorf("Custom option must be absent for ?month=2026-11")
		}
	})

	// 2. from/to win over month.
	e.call("en", http.MethodGet, "/summary?month=2026-11&from=2026-12-01&to=2026-12-31", nil, false, http.StatusOK, func(t testing.TB, _ *http.Response, body string) {
		assertStepperActive(t, body, "Dec 2026")
		mustContain(t, body, `summary-total-amount">₹200<`, `Month total: ₹200`)
		mustNotContain(t, body, `Month total: ₹300`, `<strong class="stepper-current">Nov 2026</strong>`)
		got := summaryPresetsOf(t, body)
		if !got[0].current {
			t.Errorf("This month not selected when from/to equal current month")
		}
	})

	// 3. Custom dates equal to a single calendar month (leap Feb 2028) render single-month view
	// (active stepper, 12-month chart, budget line, one-month wording) and include selected Custom option.
	e.call("en", http.MethodGet, "/summary?from=2028-02-01&to=2028-02-29", nil, false, http.StatusOK, func(t testing.TB, _ *http.Response, body string) {
		assertStepperActive(t, body, "Feb 2028")
		mustContain(t, body, `id="summary-trend-heading"`, `class="summary-budget"`, `₹450`, `Month total: ₹450`)
		mustNotContain(t, body, `Period total:`)
		present, sel, cLabel := summaryCustomOption(t, body)
		if !present || !sel || cLabel != "Custom" {
			t.Errorf("Custom option should be present and selected for leap Feb: present=%v selected=%v label=%q", present, sel, cLabel)
		}
		_, rangeLine := summaryAppliedOf(t, body)
		if strings.Contains(rangeLine, " · ") {
			t.Errorf("custom applied filter should show dates alone, got %q", rangeLine)
		}
	})

	// 4. Leap Feb missing Feb 29 (2028-02-01..2028-02-28) is NOT a full calendar month -> greyed stepper + period view.
	e.call("en", http.MethodGet, "/summary?from=2028-02-01&to=2028-02-28", nil, false, http.StatusOK, func(t testing.TB, _ *http.Response, body string) {
		assertStepperGreyed(t, body)
		mustContain(t, body, `No expenses in this period.`)
		mustNotContain(t, body, `id="summary-trend-heading"`, `class="summary-budget"`)
	})

	// 5. Custom dates matching a preset select that preset and omit Custom option, with greyed stepper.
	e.call("en", http.MethodGet, "/summary?f=1&from=2026-10-01&to=2026-12-31", nil, false, http.StatusOK, func(t testing.TB, _ *http.Response, body string) {
		assertStepperGreyed(t, body)
		got := summaryPresetsOf(t, body)
		if !got[2].current {
			t.Errorf("Last 3 months should be selected when typed dates match it")
		}
		present, sel, _ := summaryCustomOption(t, body)
		if present || sel {
			t.Errorf("Custom option should be absent when dates match a preset: present=%v selected=%v", present, sel)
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
		{"ten-day range", "2026-12-01", "2026-12-10", "₹300"},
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
					assertSummaryFormOrder(t, body)
					assertStepperGreyed(t, body)
					heading, rangeLine := summaryAppliedOf(t, body)
					if heading != tr.T("summary.applied_heading") || rangeLine != wantPeriod {
						t.Errorf("%s %s: applied = (%q, %q), want (%q, %q)", lang, tc.name, heading, rangeLine, tr.T("summary.applied_heading"), wantPeriod)
					}
					mustContain(t, body,
						`summary-total-amount">`+tc.wantTotal+`<`,
						esc(tr.T("summary.by_project_total_range", "amount", tc.wantTotal)),
						esc(tr.T("summary.by_project_note_range")),
						`id="summary-trend-heading"`,
						`class="summary-budget"`,
					)
					mustNotContain(t, body,
						esc(tr.T("summary.by_project_total", "amount", tc.wantTotal)),
					)
					present, sel, cLabel := summaryCustomOption(t, body)
					if !present || !sel || cLabel != tr.T("summary.period_custom") {
						t.Errorf("%s %s: Custom option must be present and selected, got present=%v selected=%v label=%q", lang, tc.name, present, sel, cLabel)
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
					assertSummaryFormOrder(t, body)
					assertStepperActive(t, body, tr.T("date.month_year", "month", tr.T("month.short.12"), "year", "2026"))
					mustContain(t, body,
						`<small id="summary-range-error" class="field-error range-error" role="alert">`+esc(tr.T(tc.errKey))+`</small>`,
						`₹1,234`,
					)
					mustNotContain(t, body, `₹9,999`)
					from, to := summaryDateInputs(t, body)
					if from != tc.wantFrom || to != tc.wantTo {
						t.Errorf("inputs = (%q, %q), want (%q, %q)", from, to, tc.wantFrom, tc.wantTo)
					}
					present, sel, _ := summaryCustomOption(t, body)
					if present || sel {
						t.Errorf("on error fallback to This month Custom option must be absent, got present=%v selected=%v", present, sel)
					}
					gotPresets := summaryPresetsOf(t, body)
					if !gotPresets[0].current {
						t.Errorf("This month must remain selected when rendering fallback on error")
					}
					// Applied filter must show the applied This month range, never the invalid submitted dates.
					_, rangeLine := summaryAppliedOf(t, body)
					wantApplied := tr.T("ledger.period_this_month") + " · " + tr.T("ledger.period_range_both",
						"from", formatDateLongTest(tr, "2026-12-01"),
						"to", formatDateLongTest(tr, "2026-12-31"))
					if rangeLine != wantApplied {
						t.Errorf("applied range on error = %q, want %q", rangeLine, wantApplied)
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
	// Check period header, month chart, scaled budget (12 months), period wording in EN and TA, no Account B leak.
	for _, lang := range []string{"en", "ta"} {
		tr := e.tr(lang)
		wantPeriod := tr.T("ledger.period_range_both",
			"from", formatDateLongTest(tr, "2026-04-01"),
			"to", formatDateLongTest(tr, "2027-03-31"))
		e.call(lang, http.MethodGet, "/summary?from=2026-04-01&to=2027-03-31&range=this_fy", nil, false, http.StatusOK, func(t testing.TB, _ *http.Response, body string) {
			assertSummaryFormOrder(t, body)
			assertStepperGreyed(t, body)
			heading, rangeLine := summaryAppliedOf(t, body)
			wantLine := tr.T("summary.period_this_fy") + " · " + wantPeriod
			if heading != tr.T("summary.applied_heading") || rangeLine != wantLine {
				t.Errorf("%s: applied = (%q, %q), want (%q, %q)", lang, heading, rangeLine, tr.T("summary.applied_heading"), wantLine)
			}
			mustContain(t, body,
				`₹1,250`,
				`id="summary-trend-heading"`,
				`class="summary-budget"`,
				esc(tr.T("summary.trend_heading_month")),
				esc(tr.T("summary.budget_range_note")),
				esc(tr.T("summary.by_project_caption", "month", wantPeriod)),
				esc(tr.T("summary.by_project_note_range")),
				esc(tr.T("summary.by_project_total_range", "amount", "₹1,250")),
				esc(tr.T("summary.by_tag_caption", "month", wantPeriod)),
				esc(tr.T("summary.by_tag_note_range")),
			)
			mustNotContain(t, body,
				`Secret Cat`, `Secret Project`, `SecretTag`, `88,888`,
				esc(tr.T("summary.by_project_note")),
				esc(tr.T("summary.by_tag_note")),
			)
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
				fmt.Sprintf(` selected>%s</option>`, esc(tr.T("summary.period_last_fy"))),
				money.Format(0, money.List),
			)
			mustNotContain(t, body, `summary-by-project`, `summary-trend`, `summary-budget`, `88,888`)
		})
	}
}

func TestSummaryScaledBudgetsOnPeriods(t *testing.T) {
	e := ledgerAt(t, "2026-12-15 10:00")
	mkCat := func(name, budget string) ledger.Category {
		t.Helper()
		c, err := e.svc.CreateCategoryWithBudget(t.Context(), e.acc, name, budget)
		if err != nil {
			t.Fatal(err)
		}
		return c
	}
	under := mkCat("Under", "500")
	exact := mkCat("Exact", "300")
	over := mkCat("Over", "200")
	plain := mkCat("Plain", "")
	arch := mkCat("Old", "250")

	mkExp := func(catID, amount, date string) {
		t.Helper()
		if _, err := e.svc.Create(t.Context(), e.acc, e.user, ledger.Input{
			Amount: amount, CategoryID: catID, OccurredOn: date,
		}); err != nil {
			t.Fatal(err)
		}
	}
	// Create archived category expense before archiving.
	mkExp(arch.ID, "100", "2026-12-03")
	if _, err := e.svc.ArchiveCategory(t.Context(), e.acc, arch.ID); err != nil {
		t.Fatal(err)
	}

	// Nov 15 .. Dec 15 touches 2 months -> scaled budgets: Under=1000, Exact=600, Over=400.
	mkExp(under.ID, "150", "2026-11-20")
	mkExp(under.ID, "250", "2026-12-05") // 400 <= 1000 -> 600 left
	mkExp(exact.ID, "200", "2026-11-25")
	mkExp(exact.ID, "400", "2026-12-10") // 600 == 600 -> 0 left
	mkExp(over.ID, "350", "2026-11-28")
	mkExp(over.ID, "200", "2026-12-12") // 550 > 400 -> 150 over
	mkExp(plain.ID, "90", "2026-12-06")

	// Period with only budget-less / archived spending: Sep 1 .. Oct 31 (2 months, no budget lines).
	mkExp(plain.ID, "75", "2026-09-10")

	// Second account must never leak.
	otherAcc, _ := createSecondAccountUser(t, e.app)
	otherUsr, err := e.app.FindAuthRecordByEmail("users", "second@example.invalid")
	if err != nil {
		t.Fatal(err)
	}
	otherCat, err := e.svc.CreateCategoryWithBudget(t.Context(), otherAcc, "OtherBudget", "100")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := e.svc.Create(t.Context(), otherAcc, otherUsr.Id, ledger.Input{
		Amount: "9999", CategoryID: otherCat.ID, OccurredOn: "2026-12-05",
	}); err != nil {
		t.Fatal(err)
	}

	periodRowLI := func(t testing.TB, body, id string) string {
		t.Helper()
		i := strings.Index(body, "category="+id+"&amp;")
		if i < 0 {
			i = strings.Index(body, "category="+id+`"`)
		}
		if i < 0 {
			return ""
		}
		start := strings.LastIndex(body[:i], "<li>")
		end := strings.Index(body[i:], "</li>")
		if start < 0 || end < 0 {
			t.Fatalf("malformed <li> for %s", id)
		}
		return body[start : i+end]
	}

	t.Run("partial single month n=1 uses existing texts and no range note", func(t *testing.T) {
		for _, lang := range []string{"en", "ta"} {
			tr := e.tr(lang)
			e.call(lang, http.MethodGet, "/summary?from=2026-12-02&to=2026-12-31", nil, false, http.StatusOK, func(t testing.TB, _ *http.Response, body string) {
				li := periodRowLI(t, body, under.ID)
				wantText := esc(tr.T("summary.budget_text", "spent", money.Format(25000, money.List), "budget", money.Format(50000, money.List)))
				wantAria := esc(tr.T("summary.budget_aria", "category", "Under", "spent", money.Format(25000, money.List), "budget", money.Format(50000, money.List)))
				mustContain(t, li, wantText, wantAria)
				mustNotContain(t, body, esc(tr.T("summary.budget_range_note")))
			})
		}
	})

	t.Run("two months n=2 scales budgets, handles under/exact/over, and shows note once", func(t *testing.T) {
		for _, lang := range []string{"en", "ta"} {
			tr := e.tr(lang)
			e.call(lang, http.MethodGet, "/summary?from=2026-11-15&to=2026-12-15", nil, false, http.StatusOK, func(t testing.TB, _ *http.Response, body string) {
				checkRow := func(cat ledger.Category, spent, scaled int64, wantOver bool, status string) {
					t.Helper()
					li := periodRowLI(t, body, cat.ID)
					if li == "" {
						t.Fatalf("%s: missing row for %s", lang, cat.Name)
					}
					wantText := esc(tr.T("summary.budget_text_months",
						"spent", money.Format(spent, money.List),
						"budget", money.Format(scaled, money.List),
						"n", "2",
					))
					wantAria := esc(tr.T("summary.budget_aria_months",
						"category", cat.Name,
						"spent", money.Format(spent, money.List),
						"budget", money.Format(scaled, money.List),
						"n", "2",
					))
					mustContain(t, li, wantText, esc(status))
					if wantOver != strings.Contains(li, "summary-budget-over") || wantOver != strings.Contains(li, "budget-progress-over") {
						t.Errorf("%s %s: over styling = %v, want %v", lang, cat.Name, !wantOver, wantOver)
					}
					m := budgetBarRE.FindStringSubmatch(li)
					if m == nil {
						t.Fatalf("%s %s: missing progress bar in %s", lang, cat.Name, li)
					}
					wantVal := spent
					if wantVal > scaled {
						wantVal = scaled
					}
					if m[1] != strconv.FormatInt(wantVal, 10) || m[2] != strconv.FormatInt(scaled, 10) || m[3] != wantAria {
						t.Errorf("%s %s: bar = %v, want (%d, %d, %q)", lang, cat.Name, m[1:], wantVal, scaled, wantAria)
					}
				}

				checkRow(under, 40000, 100000, false, tr.T("summary.budget_left", "amount", money.Format(60000, money.List)))
				checkRow(exact, 60000, 60000, false, tr.T("summary.budget_left", "amount", money.Format(0, money.List)))
				checkRow(over, 55000, 40000, true, tr.T("summary.budget_over", "amount", money.Format(15000, money.List)))

				if li := periodRowLI(t, body, plain.ID); li == "" || strings.Contains(li, "summary-budget") {
					t.Errorf("%s: plain category should have no budget block: %q", lang, li)
				}
				if li := periodRowLI(t, body, arch.ID); li == "" || strings.Contains(li, "summary-budget") {
					t.Errorf("%s: archived category should have no budget block: %q", lang, li)
				}
				note := esc(tr.T("summary.budget_range_note"))
				if cnt := strings.Count(body, note); cnt != 1 {
					t.Errorf("%s: budget_range_note count = %d, want 1", lang, cnt)
				}
				mustNotContain(t, body, "OtherBudget", "9,999")
			})
		}
	})

	t.Run("multi-month with no budgeted category rows hides range note", func(t *testing.T) {
		for _, lang := range []string{"en", "ta"} {
			tr := e.tr(lang)
			e.call(lang, http.MethodGet, "/summary?from=2026-09-01&to=2026-10-31", nil, false, http.StatusOK, func(t testing.TB, _ *http.Response, body string) {
				mustContain(t, body, `₹75`)
				mustNotContain(t, body, `class="summary-budget"`, esc(tr.T("summary.budget_range_note")))
			})
		}
	})
}

func TestSummaryGroupedRangeChartsAndDrillDown(t *testing.T) {
	e := ledgerAt(t, "2026-12-20 10:00")
	food := e.foodID()

	mk := func(amount, date string) {
		t.Helper()
		if _, err := e.svc.Create(t.Context(), e.acc, e.user, ledger.Input{
			Amount: amount, CategoryID: food, OccurredOn: date,
		}); err != nil {
			t.Fatal(err)
		}
	}

	// Seed across 2023..2026 so day, week, month (with clipped ends), and 37-month ranges all have data.
	mk("125", "2023-02-20")
	mk("300", "2026-04-20") // clipped start month in 2026-04-15..2026-12-15
	mk("450", "2026-05-10") // full month May 2026
	mk("210", "2026-10-02") // clipped start week 2026-10-01..2026-10-04
	mk("180", "2026-10-04")
	mk("500", "2026-11-18")
	mk("340", "2026-12-03")
	mk("160", "2026-12-12")

	// Second account noise inside all ranges.
	otherAcc, _ := createSecondAccountUser(t, e.app)
	otherUsr, err := e.app.FindAuthRecordByEmail("users", "second@example.invalid")
	if err != nil {
		t.Fatal(err)
	}
	catCol, _ := e.app.FindCollectionByNameOrId("categories")
	otherCat := core.NewRecord(catCol)
	otherCat.Set("account", otherAcc)
	otherCat.Set("name", "B Cat")
	if err := e.app.Save(otherCat); err != nil {
		t.Fatal(err)
	}
	if _, err := e.svc.Create(t.Context(), otherAcc, otherUsr.Id, ledger.Input{
		Amount: "77777", CategoryID: otherCat.Id, OccurredOn: "2026-12-03",
	}); err != nil {
		t.Fatal(err)
	}

	chartLinkRe := regexp.MustCompile(`<a class="summary-trend-link" href="([^"]+)" aria-label="([^"]+)">`)
	tableRowRe := regexp.MustCompile(`<tr>\s*<td>([^<]+)</td>\s*<td>([^<]+)</td>\s*</tr>`)
	svgLabelRe := regexp.MustCompile(`<text\s+class="[^"]*summary-trend-label[^"]*"`)

	extractChart := func(t testing.TB, body string) string {
		t.Helper()
		start := strings.Index(body, `id="summary-trend-heading"`)
		if start < 0 {
			t.Fatalf("missing chart heading in body")
		}
		end := strings.Index(body[start:], `</article>`)
		if end < 0 {
			t.Fatalf("missing </article> for chart")
		}
		return body[start : start+end]
	}

	t.Run("day grain chart, hidden table, links, and ledger drill-down", func(t *testing.T) {
		from, to := "2026-12-02", "2026-12-21" // 20 days -> day grain
		for _, lang := range []string{"en", "ta"} {
			tr := e.tr(lang)
			wantAria := esc(tr.T("summary.chart_aria_day", "from", formatDateLongTest(tr, from), "to", formatDateLongTest(tr, to)))
			e.call(lang, http.MethodGet, "/summary?from="+from+"&to="+to, nil, false, http.StatusOK, func(t testing.TB, _ *http.Response, body string) {
				chart := extractChart(t, body)
				mustContain(t, chart,
					`>`+esc(tr.T("summary.trend_heading_day"))+`</h2>`,
					`aria-label="`+wantAria+`"`,
					`<caption>`+esc(tr.T("summary.trend_table_caption_day"))+`</caption>`,
					`<th scope="col">`+esc(tr.T("summary.col_day"))+`</th>`,
					`<th scope="col">`+esc(tr.T("summary.total_spent"))+`</th>`,
				)
				mustNotContain(t, chart, `summary-trend-bar-selected`, `summary-trend-selected-mark`, `summary-trend-label-selected`, `77,777`)
				links := chartLinkRe.FindAllStringSubmatch(chart, -1)
				rows := tableRowRe.FindAllStringSubmatch(chart, -1)
				if len(links) != 20 || len(rows) != 20 {
					t.Fatalf("%s day: links=%d rows=%d, want 20", lang, len(links), len(rows))
				}
				if lbls := len(svgLabelRe.FindAllString(chart, -1)); lbls > 12 {
					t.Errorf("%s day: visible DOM labels = %d, want <= 12", lang, lbls)
				}
				// Dec 3 (index 1) has ₹340.
				href := html.UnescapeString(links[1][1])
				if href != "/ledger?from=2026-12-03&to=2026-12-03" {
					t.Errorf("%s day[1] href = %q", lang, href)
				}
				if lang == "en" {
					e.call("en", http.MethodGet, href, nil, false, http.StatusOK, func(t testing.TB, _ *http.Response, lb string) {
						tm := summaryLedgerTotalRe.FindStringSubmatch(lb)
						if tm == nil || tm[1] != "Total this filter: "+html.UnescapeString(rows[1][2]) {
							t.Errorf("day drill-down %s: got %v, want %q", href, tm, rows[1][2])
						}
					})
				}
			})
		}
	})

	t.Run("week grain chart, Monday-Sunday clipping, and ledger drill-down", func(t *testing.T) {
		from, to := "2026-10-01", "2026-12-31" // 92 days -> 14 weeks
		for _, lang := range []string{"en", "ta"} {
			tr := e.tr(lang)
			wantAria := esc(tr.T("summary.chart_aria_week", "from", formatDateLongTest(tr, from), "to", formatDateLongTest(tr, to)))
			e.call(lang, http.MethodGet, "/summary?from="+from+"&to="+to+"&range=last_3_months", nil, false, http.StatusOK, func(t testing.TB, _ *http.Response, body string) {
				chart := extractChart(t, body)
				mustContain(t, chart,
					`>`+esc(tr.T("summary.trend_heading_week"))+`</h2>`,
					`aria-label="`+wantAria+`"`,
					`<caption>`+esc(tr.T("summary.trend_table_caption_week"))+`</caption>`,
					`<th scope="col">`+esc(tr.T("summary.col_week"))+`</th>`,
				)
				mustNotContain(t, chart, `summary-trend-bar-selected`, `summary-trend-selected-mark`, `77,777`)
				links := chartLinkRe.FindAllStringSubmatch(chart, -1)
				rows := tableRowRe.FindAllStringSubmatch(chart, -1)
				if len(links) != 14 || len(rows) != 14 {
					t.Fatalf("%s week: links=%d rows=%d, want 14", lang, len(links), len(rows))
				}
				// First bucket clipped Thu Oct 1 .. Sun Oct 4 -> ₹390 (210 + 180).
				firstHref := html.UnescapeString(links[0][1])
				if firstHref != "/ledger?from=2026-10-01&to=2026-10-04" {
					t.Errorf("%s first week href = %q", lang, firstHref)
				}
				lastHref := html.UnescapeString(links[13][1])
				if lastHref != "/ledger?from=2026-12-28&to=2026-12-31" {
					t.Errorf("%s last week href = %q", lang, lastHref)
				}
				if lang == "en" {
					e.call("en", http.MethodGet, firstHref, nil, false, http.StatusOK, func(t testing.TB, _ *http.Response, lb string) {
						tm := summaryLedgerTotalRe.FindStringSubmatch(lb)
						if tm == nil || tm[1] != "Total this filter: "+html.UnescapeString(rows[0][2]) {
							t.Errorf("week drill-down %s: got %v, want %q", firstHref, tm, rows[0][2])
						}
					})
				}
			})
		}
	})

	t.Run("month grain chart distinguishes full vs clipped month links and verifies drill-down", func(t *testing.T) {
		from, to := "2026-04-15", "2026-12-15" // 245 days -> 9 month buckets
		for _, lang := range []string{"en", "ta"} {
			tr := e.tr(lang)
			wantAria := esc(tr.T("summary.chart_aria_month", "from", formatDateLongTest(tr, from), "to", formatDateLongTest(tr, to)))
			e.call(lang, http.MethodGet, "/summary?from="+from+"&to="+to, nil, false, http.StatusOK, func(t testing.TB, _ *http.Response, body string) {
				chart := extractChart(t, body)
				mustContain(t, chart,
					`>`+esc(tr.T("summary.trend_heading_month"))+`</h2>`,
					`aria-label="`+wantAria+`"`,
					`<caption>`+esc(tr.T("summary.trend_table_caption"))+`</caption>`,
					`<th scope="col">`+esc(tr.T("summary.month_label"))+`</th>`,
				)
				links := chartLinkRe.FindAllStringSubmatch(chart, -1)
				rows := tableRowRe.FindAllStringSubmatch(chart, -1)
				if len(links) != 9 || len(rows) != 9 {
					t.Fatalf("%s month: links=%d rows=%d, want 9", lang, len(links), len(rows))
				}
				// Clipped first month (Apr 15..30) -> /ledger?from=2026-04-15&to=2026-04-30.
				if got := html.UnescapeString(links[0][1]); got != "/ledger?from=2026-04-15&to=2026-04-30" {
					t.Errorf("%s clipped start month href = %q", lang, got)
				}
				// Full middle month (May 2026) -> /summary?month=2026-05.
				if got := html.UnescapeString(links[1][1]); got != "/summary?month=2026-05" {
					t.Errorf("%s full middle month href = %q", lang, got)
				}
				// Clipped last month (Dec 1..15) -> /ledger?from=2026-12-01&to=2026-12-15.
				if got := html.UnescapeString(links[8][1]); got != "/ledger?from=2026-12-01&to=2026-12-15" {
					t.Errorf("%s clipped end month href = %q", lang, got)
				}
				if lang == "en" {
					clippedHref := html.UnescapeString(links[0][1])
					e.call("en", http.MethodGet, clippedHref, nil, false, http.StatusOK, func(t testing.TB, _ *http.Response, lb string) {
						tm := summaryLedgerTotalRe.FindStringSubmatch(lb)
						if tm == nil || tm[1] != "Total this filter: "+html.UnescapeString(rows[0][2]) {
							t.Errorf("clipped month drill-down %s: got %v, want %q", clippedHref, tm, rows[0][2])
						}
					})
				}
			})
		}
	})

	t.Run("37-month cap range thins labels and keeps visible bars", func(t *testing.T) {
		e.call("en", http.MethodGet, "/summary?from=2023-02-15&to=2026-02-14", nil, false, http.StatusOK, func(t testing.TB, _ *http.Response, body string) {
			chart := extractChart(t, body)
			links := chartLinkRe.FindAllStringSubmatch(chart, -1)
			if len(links) != 37 {
				t.Fatalf("37-month links = %d, want 37", len(links))
			}
			if lbls := len(svgLabelRe.FindAllString(chart, -1)); lbls > 12 {
				t.Errorf("37-month visible DOM labels = %d, want <= 12", lbls)
			}
			widthRe := regexp.MustCompile(`<rect[^>]*width="(\d+)"`)
			for _, wm := range widthRe.FindAllStringSubmatch(chart, -1) {
				w, _ := strconv.Atoi(wm[1])
				if w < 6 {
					t.Errorf("bar width = %d, want >= 6", w)
				}
			}
		})
	})

	t.Run("zero period hides chart", func(t *testing.T) {
		e.call("en", http.MethodGet, "/summary?from=2025-01-01&to=2025-06-30", nil, false, http.StatusOK, func(t testing.TB, _ *http.Response, body string) {
			mustNotContain(t, body, `id="summary-trend-heading"`, `class="summary-trend"`)
		})
	})
}
