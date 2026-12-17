package ui_test

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"regexp"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/pocketbase/pocketbase/core"
	"github.com/pocketbase/pocketbase/tests"
	"github.com/vteial/nidhi-seermai/internal/i18n"
	"github.com/vteial/nidhi-seermai/internal/ledger"
	"github.com/vteial/nidhi-seermai/internal/ui"
)

func TestSummaryTrendChart(t *testing.T) {
	t.Run("all twelve months zero hides chart and heading", func(t *testing.T) {
		app, _, tok := newSeededApp(t)
		(&tests.ApiScenario{
			Name:   "GET /summary with all zero months",
			Method: http.MethodGet,
			URL:    "/summary",
			Headers: map[string]string{
				"Cookie": ui.SessionCookieName + "=" + tok,
			},
			ExpectedStatus: http.StatusOK,
			ExpectedContent: []string{
				`Total spent`,
				`Add an expense`,
			},
			NotExpectedContent: []string{
				`>Last 12 months</h2>`,
				`summary-trend`,
				`Total spent by month`,
				`<svg class="summary-trend-svg"`,
			},
			TestAppFactory: func(t testing.TB) *tests.TestApp { return app },
		}).Test(t)
	})

	app, user, tok := newSeededApp(t)
	defer app.Cleanup()

	accID := user.GetString("account")
	foodID := getSeededCategoryID(t, app, accID, "Food & Dining")
	svc := ledger.New(app, mustIST(t))

	curMonth := svc.CurrentMonth()
	curTime, err := time.Parse(ledger.MonthLayout, curMonth)
	if err != nil {
		t.Fatalf("parse curMonth %q: %v", curMonth, err)
	}

	// Build a multi-month dataset within the 12-month window ending at curMonth:
	// - prev3Month (earliest): ₹1,000 (100000 paise) -> 1/4 of max -> height 30
	// - prev2Month: ₹0 (empty slot inside range)
	// - prev1Month: ₹4,000 (400000 paise) -> largest -> fills height 120
	// - curMonth: ₹2,000 (200000 paise) -> 1/2 of max -> height 60
	// Months before prev3Month (8 months) are outside [minMonth, maxMonth] and must not be links.
	prev1Month := curTime.AddDate(0, -1, 0).Format(ledger.MonthLayout)
	prev2Month := curTime.AddDate(0, -2, 0).Format(ledger.MonthLayout)
	prev3Month := curTime.AddDate(0, -3, 0).Format(ledger.MonthLayout)
	outOfRangeOld := curTime.AddDate(0, -4, 0).Format(ledger.MonthLayout)

	for _, seedItem := range []struct {
		month  string
		amount string
	}{
		{prev3Month, "1000"},
		{prev1Month, "4000"},
		{curMonth, "2000"},
	} {
		if _, err := svc.Create(context.Background(), accID, user.Id, ledger.Input{
			Amount:     seedItem.amount,
			CategoryID: foodID,
			OccurredOn: seedItem.month + "-10",
			Note:       "seed " + seedItem.month,
		}); err != nil {
			t.Fatalf("seed %s: %v", seedItem.month, err)
		}
	}

	// Add a second account with large spending in outOfRangeOld to prove account scoping.
	accB, _ := createSecondAccountUser(t, app)
	usrB, err := app.FindAuthRecordByEmail("users", "second@example.invalid")
	if err != nil {
		t.Fatalf("find second user: %v", err)
	}
	catCol, err := app.FindCollectionByNameOrId("categories")
	if err != nil {
		t.Fatalf("find categories: %v", err)
	}
	catBRec := core.NewRecord(catCol)
	catBRec.Set("account", accB)
	catBRec.Set("name", "B Food")
	if err := app.Save(catBRec); err != nil {
		t.Fatalf("save B category: %v", err)
	}
	if _, err := svc.Create(context.Background(), accB, usrB.Id, ledger.Input{
		Amount:     "99000",
		CategoryID: catBRec.Id,
		OccurredOn: outOfRangeOld + "-05",
		Note:       "other account",
	}); err != nil {
		t.Fatalf("seed account B: %v", err)
	}

	b, err := i18n.New(nil)
	if err != nil {
		t.Fatalf("i18n.New: %v", err)
	}
	enTr := b.Translator("en")
	taTr := b.Translator("ta")

	t.Run("English chart proportionality, links, selection, and table", func(t *testing.T) {
		var body string
		(&tests.ApiScenario{
			Name:   "GET /summary English with 12-month chart",
			Method: http.MethodGet,
			URL:    "/summary",
			Headers: map[string]string{
				"Cookie": ui.SessionCookieName + "=" + tok,
			},
			ExpectedStatus:        http.StatusOK,
			ExpectedContent:       []string{`Last 12 months`},
			DisableTestAppCleanup: true,
			TestAppFactory:        func(t testing.TB) *tests.TestApp { return app },
			AfterTestFunc: func(t testing.TB, app *tests.TestApp, res *http.Response) {
				raw, _ := io.ReadAll(res.Body)
				body = string(raw)
			},
		}).Test(t)

		// Placement: below Total spent and above By category.
		totalIdx := strings.Index(body, `class="summary-total"`)
		trendIdx := strings.Index(body, `id="summary-trend-heading"`)
		catIdx := strings.Index(body, `By category`)
		if !(totalIdx > 0 && trendIdx > totalIdx && catIdx > trendIdx) {
			t.Fatalf("unexpected section order: total=%d trend=%d byCategory=%d", totalIdx, trendIdx, catIdx)
		}

		// No inline style or script inside the chart section; no foreign account data.
		trendEndIdx := strings.Index(body[trendIdx:], `</section>`)
		if trendEndIdx == -1 {
			t.Fatal("missing closing </section> for summary-trend")
		}
		chartSection := body[trendIdx : trendIdx+trendEndIdx]
		if strings.Contains(chartSection, `style=`) || strings.Contains(chartSection, `<script`) {
			t.Errorf("chart section must not contain inline style or script")
		}
		if strings.Contains(body, `99,000`) {
			t.Errorf("other account amount leaked into summary")
		}

		// Heading and SVG ARIA label.
		if !strings.Contains(chartSection, `>Last 12 months</h2>`) {
			t.Errorf("missing English trend heading")
		}
		wantMonthLabel := fmt.Sprintf("%s %d", enTr.T(fmt.Sprintf("month.short.%02d", int(curTime.Month()))), curTime.Year())
		wantAria := enTr.T("summary.chart_trend_aria", "month", wantMonthLabel)
		if !strings.Contains(chartSection, `role="img"`) || !strings.Contains(chartSection, fmt.Sprintf(`aria-label="%s"`, wantAria)) {
			t.Errorf("missing SVG role=img or aria-label=%q in:\n%s", wantAria, chartSection)
		}

		// Exactly 3 bars (prev3Month, prev1Month, curMonth); zero months (including prev2Month) have NO bar <rect>.
		rectRe := regexp.MustCompile(`<rect\s+class="([^"]+)"[^>]*height="(\d+)"`)
		rectMatches := rectRe.FindAllStringSubmatch(chartSection, -1)
		if len(rectMatches) != 3 {
			t.Fatalf("bar <rect> count = %d, want 3 (zero months must have no bar)", len(rectMatches))
		}
		// Heights oldest to newest: prev3Month=30 (₹1,000), prev1Month=120 (₹4,000 max), curMonth=60 (₹2,000 selected).
		wantBars := []struct {
			height   int
			selected bool
		}{
			{30, false},
			{120, false},
			{60, true},
		}
		for i, wb := range wantBars {
			gotClass := rectMatches[i][1]
			gotH, _ := strconv.Atoi(rectMatches[i][2])
			if gotH != wb.height {
				t.Errorf("bar %d height = %d, want %d", i, gotH, wb.height)
			}
			hasSel := strings.Contains(gotClass, "summary-trend-bar-selected")
			if hasSel != wb.selected {
				t.Errorf("bar %d class=%q selected=%v, want %v", i, gotClass, hasSel, wb.selected)
			}
		}

		// Selected slot also has non-colour indicator and bold label.
		if !strings.Contains(chartSection, `class="summary-trend-selected-mark"`) {
			t.Errorf("missing non-colour selected marker")
		}
		if !strings.Contains(chartSection, `summary-trend-label-selected`) {
			t.Errorf("missing selected label class")
		}

		// All 12 month labels remain in the DOM; skipped bars use CSS-only mobile hiding while
		// bar 0 and the selected bar stay visible.
		labelRe := regexp.MustCompile(`<text\s+class="([^"]*summary-trend-label[^"]*)"[^>]*>([^<]+)</text>`)
		labelMatches := labelRe.FindAllStringSubmatch(chartSection, -1)
		if len(labelMatches) != 12 {
			t.Fatalf("month <text> label count = %d, want 12", len(labelMatches))
		}
		for i, lm := range labelMatches {
			cls := lm[1]
			hidden := strings.Contains(cls, "summary-trend-label-mobile-hide")
			wantHidden := i%3 != 0 && i != 11
			if hidden != wantHidden {
				t.Errorf("month label[%d] (%s) hidden=%v, want %v (class=%q)", i, lm[2], hidden, wantHidden, cls)
			}
		}

		// Links exist ONLY for the 4 months within [prev3Month, curMonth], never for out-of-range months.
		linkRe := regexp.MustCompile(`href="/summary\?month=(\d{4}-\d{2})"`)
		linkMatches := linkRe.FindAllStringSubmatch(chartSection, -1)
		if len(linkMatches) != 4 {
			t.Fatalf("chart link count = %d, want 4 (%v)", len(linkMatches), linkMatches)
		}
		gotLinks := make([]string, len(linkMatches))
		for i, m := range linkMatches {
			gotLinks[i] = m[1]
		}
		wantLinks := []string{prev3Month, prev2Month, prev1Month, curMonth}
		for i := range wantLinks {
			if gotLinks[i] != wantLinks[i] {
				t.Errorf("chart link[%d] = %q, want %q", i, gotLinks[i], wantLinks[i])
			}
		}
		if strings.Contains(chartSection, fmt.Sprintf(`href="/summary?month=%s"`, outOfRangeOld)) {
			t.Errorf("out-of-range month %s must not be a link", outOfRangeOld)
		}

		// Visually hidden accessible table: caption, headings, and 12 rows oldest first with formatted amounts.
		if !strings.Contains(chartSection, `<table class="visually-hidden">`) {
			t.Errorf("missing visually-hidden table")
		}
		if !strings.Contains(chartSection, `<caption>Total spent by month</caption>`) {
			t.Errorf("missing table caption")
		}
		if !strings.Contains(chartSection, `<th scope="col">Month</th>`) || !strings.Contains(chartSection, `<th scope="col">Total spent</th>`) {
			t.Errorf("missing table column headings")
		}
		rowRe := regexp.MustCompile(`<tr>\s*<td>([^<]+)</td>\s*<td>([^<]+)</td>\s*</tr>`)
		rows := rowRe.FindAllStringSubmatch(chartSection, -1)
		if len(rows) != 12 {
			t.Fatalf("table row count = %d, want 12", len(rows))
		}
		// Check the last 4 rows: prev3Month ₹1,000, prev2Month ₹0, prev1Month ₹4,000, curMonth ₹2,000.
		wantTail := []string{"₹1,000", "₹0", "₹4,000", "₹2,000"}
		for i, wantAmt := range wantTail {
			gotAmt := rows[8+i][2]
			if gotAmt != wantAmt {
				t.Errorf("table row[%d] amount = %q, want %q", 8+i, gotAmt, wantAmt)
			}
		}

		// First bar (curMonth-11 months) shows its year label in the SVG.
		firstMonthTime := curTime.AddDate(0, -11, 0)
		firstYear := strconv.Itoa(firstMonthTime.Year())
		if !strings.Contains(chartSection, fmt.Sprintf(">%s</text>", firstYear)) {
			t.Errorf("expected first bar year %q in chart", firstYear)
		}
	})

	t.Run("empty selected month with non-zero window shows chart and empty state", func(t *testing.T) {
		var body string
		(&tests.ApiScenario{
			Name:   "GET /summary empty month inside non-zero window",
			Method: http.MethodGet,
			URL:    "/summary?month=" + prev2Month,
			Headers: map[string]string{
				"Cookie": ui.SessionCookieName + "=" + tok,
			},
			ExpectedStatus: http.StatusOK,
			ExpectedContent: []string{
				`Last 12 months`,
				`summary-trend-selected-mark`,
				`Add an expense`,
			},
			NotExpectedContent: []string{
				`By category`,
			},
			DisableTestAppCleanup: true,
			TestAppFactory:        func(t testing.TB) *tests.TestApp { return app },
			AfterTestFunc: func(t testing.TB, app *tests.TestApp, res *http.Response) {
				raw, _ := io.ReadAll(res.Body)
				body = string(raw)
			},
		}).Test(t)

		// When viewing prev2Month (2 months before curMonth), curMonth is not in the window [prev2Month-11 .. prev2Month],
		// so only prev3Month (₹1,000) and prev1Month? Wait: prev1Month is AFTER prev2Month so only 1 bar (prev3Month) is in window!
		// And prev3Month is the sole bar so it fills the full height (120) and is NOT selected.
		trendIdx := strings.Index(body, `id="summary-trend-heading"`)
		trendEndIdx := strings.Index(body[trendIdx:], `</section>`)
		chartSection := body[trendIdx : trendIdx+trendEndIdx]
		if !strings.Contains(chartSection, `height="120"`) {
			t.Errorf("expected prev3Month to fill height 120 when window ends at prev2Month")
		}
		if strings.Contains(chartSection, `summary-trend-bar-selected`) {
			t.Errorf("zero selected month must have no selected bar rect")
		}
	})

	t.Run("Tamil heading, month names, aria-label, and table headings", func(t *testing.T) {
		wantHeading := taTr.T("summary.trend_heading")
		wantCaption := taTr.T("summary.trend_table_caption")
		wantColMonth := taTr.T("summary.month_label")
		wantColTotal := taTr.T("summary.total_spent")
		wantShortCur := taTr.T(fmt.Sprintf("month.short.%02d", int(curTime.Month())))
		wantMonthLabel := fmt.Sprintf("%s %d", wantShortCur, curTime.Year())
		wantAria := taTr.T("summary.chart_trend_aria", "month", wantMonthLabel)

		(&tests.ApiScenario{
			Name:   "GET /summary Tamil chart",
			Method: http.MethodGet,
			URL:    "/summary",
			Headers: map[string]string{
				"Cookie": ui.SessionCookieName + "=" + tok + "; lang=ta",
			},
			ExpectedStatus: http.StatusOK,
			ExpectedContent: []string{
				wantHeading,
				wantAria,
				wantCaption,
				fmt.Sprintf(`<th scope="col">%s</th>`, wantColMonth),
				fmt.Sprintf(`<th scope="col">%s</th>`, wantColTotal),
				fmt.Sprintf(`>%s</text>`, wantShortCur),
			},
			TestAppFactory: func(t testing.TB) *tests.TestApp { return app },
		}).Test(t)
	})

	t.Run("year-boundary window labels first bar and January with years", func(t *testing.T) {
		yApp, yUser, yTok := newSeededApp(t)
		yAccID := yUser.GetString("account")
		yFoodID := getSeededCategoryID(t, yApp, yAccID, "Food & Dining")
		ySvc := ledger.New(yApp, mustIST(t))

		// Window 2025-06 .. 2026-05: first bar is Jun 2025, January bar is Jan 2026.
		for _, item := range []struct {
			date   string
			amount string
		}{
			{"2025-06-15", "300"},
			{"2026-01-10", "500"},
			{"2026-05-10", "700"},
		} {
			if _, err := ySvc.Create(context.Background(), yAccID, yUser.Id, ledger.Input{
				Amount:     item.amount,
				CategoryID: yFoodID,
				OccurredOn: item.date,
			}); err != nil {
				t.Fatalf("seed %s: %v", item.date, err)
			}
		}

		var body string
		(&tests.ApiScenario{
			Name:   "GET /summary?month=2026-05 across year boundary",
			Method: http.MethodGet,
			URL:    "/summary?month=2026-05",
			Headers: map[string]string{
				"Cookie": ui.SessionCookieName + "=" + yTok,
			},
			ExpectedStatus: http.StatusOK,
			ExpectedContent: []string{
				`Last 12 months`,
				`>Jun</text>`,
				`>2025</text>`,
				`>Jan</text>`,
				`>2026</text>`,
				`>May</text>`,
			},
			TestAppFactory: func(t testing.TB) *tests.TestApp { return yApp },
			AfterTestFunc: func(t testing.TB, app *tests.TestApp, res *http.Response) {
				raw, _ := io.ReadAll(res.Body)
				body = string(raw)
			},
		}).Test(t)

		trendIdx := strings.Index(body, `id="summary-trend-heading"`)
		trendEndIdx := strings.Index(body[trendIdx:], `</section>`)
		chartSection := body[trendIdx : trendIdx+trendEndIdx]
		if got := strings.Count(chartSection, `class="summary-trend-year`); got != 2 {
			t.Errorf("year label count = %d, want 2 (first bar 2025 and January 2026)", got)
		}
	})
}
