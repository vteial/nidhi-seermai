package ui

import (
	"fmt"
	"math/bits"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/pocketbase/pocketbase/core"
	"github.com/vteial/nidhi-seermai/internal/i18n"
	"github.com/vteial/nidhi-seermai/internal/ledger"
	"github.com/vteial/nidhi-seermai/internal/money"
)

const (
	trendMonthsCount = 12
	trendPadX        = 6
	trendSlotWidth   = 44
	trendBarWidth    = 26
	trendPlotTop     = 24
	trendPlotHeight  = 120
	trendBaselineY   = trendPlotTop + trendPlotHeight
)

type summaryCategoryView struct {
	CategoryID      string
	CategoryName    string
	AmountFormatted string
	Count           int
	Percent         int
	LedgerHref      string
	// Budget is the monthly budget line under the row; nil when the category
	// has no budget (or is archived).
	Budget *summaryBudgetView
}

// summaryBudgetView is the budget block under a by-category row (CB-5, CB-7).
// Text and Status carry the meaning in words; the bar only decorates. Value
// and Max are integer paise, Value never above Max.
type summaryBudgetView struct {
	Text   string
	Status string
	Over   bool
	Value  int64
	Max    int64
	Aria   string
}

type summaryTagView struct {
	TagID           string
	TagName         string
	AmountFormatted string
	Count           int
	LedgerHref      string
}

type summaryProjectView struct {
	ProjectID       string
	Name            string
	AmountFormatted string
	Count           int
	LedgerHref      string
}

type summaryProjectNoneView struct {
	AmountFormatted string
	Count           int
	LedgerHref      string
}

type summaryTrendBarView struct {
	Month           string
	MonthLabel      string
	ShortMonth      string
	Year            string
	AmountFormatted string
	BarX            int
	BarEndX         int
	BarY            int
	BarWidth        int
	BarHeight       int
	CenterX         int
	Selected        bool
	InRange         bool
	HideOnMobile    bool
}

type summaryPresetView struct {
	Key     string
	Label   string
	Href    string
	Current bool
}

type summaryPageView struct {
	IsSingleMonth     bool
	From              string
	To                string
	PeriodLabel       string
	PeriodCaption     string
	Presets           []summaryPresetView
	CustomOpen        bool
	CustomCurrent     bool
	Range             ledgerRangeView
	Month             string
	MonthLabel        string
	TotalFormatted    string
	Count             int
	Categories        []summaryCategoryView
	Projects          []summaryProjectView
	ProjectNone       *summaryProjectNoneView
	Tags              []summaryTagView
	PrevMonth         string
	NextMonth         string
	HasPrev           bool
	HasNext           bool
	HasTrendChart     bool
	TrendMaxFormatted string
	TrendMonths       []summaryTrendBarView
}

type summaryPresetDef struct {
	key      string
	labelKey string
	from     string
	to       string
}

func summaryPresetDefs(now time.Time) []summaryPresetDef {
	y, m := now.Year(), now.Month()
	first := func(year int, month time.Month) time.Time {
		return time.Date(year, month, 1, 0, 0, 0, 0, time.UTC)
	}
	last := func(year int, month time.Month) time.Time {
		return time.Date(year, month+1, 0, 0, 0, 0, 0, time.UTC)
	}
	fyStartYear := y
	if m < time.April {
		fyStartYear = y - 1
	}
	return []summaryPresetDef{
		{
			key:      "this_month",
			labelKey: "ledger.period_this_month",
			from:     first(y, m).Format(ledger.DateLayout),
			to:       last(y, m).Format(ledger.DateLayout),
		},
		{
			key:      "last_month",
			labelKey: "ledger.period_last_month",
			from:     first(y, m-1).Format(ledger.DateLayout),
			to:       last(y, m-1).Format(ledger.DateLayout),
		},
		{
			key:      "last_3_months",
			labelKey: "ledger.pick_3_months",
			from:     first(y, m-2).Format(ledger.DateLayout),
			to:       last(y, m).Format(ledger.DateLayout),
		},
		{
			key:      "this_fy",
			labelKey: "summary.period_this_fy",
			from:     first(fyStartYear, time.April).Format(ledger.DateLayout),
			to:       last(fyStartYear+1, time.March).Format(ledger.DateLayout),
		},
		{
			key:      "last_fy",
			labelKey: "summary.period_last_fy",
			from:     first(fyStartYear-1, time.April).Format(ledger.DateLayout),
			to:       last(fyStartYear, time.March).Format(ledger.DateLayout),
		},
		{
			key:      "last_12",
			labelKey: "summary.period_last_12",
			from:     first(y, m-11).Format(ledger.DateLayout),
			to:       last(y, m).Format(ledger.DateLayout),
		},
	}
}

func buildSummaryPresets(tr *i18n.Translator, defs []summaryPresetDef, activeFrom, activeTo, rangeHint string) (presets []summaryPresetView, matched bool) {
	activeKey := ""
	if rangeHint != "" {
		for _, d := range defs {
			if d.key == rangeHint && d.from == activeFrom && d.to == activeTo {
				activeKey = d.key
				break
			}
		}
	}
	if activeKey == "" {
		for _, d := range defs {
			if d.from == activeFrom && d.to == activeTo {
				activeKey = d.key
				break
			}
		}
	}
	presets = make([]summaryPresetView, 0, len(defs))
	for _, d := range defs {
		q := url.Values{}
		q.Set("from", d.from)
		q.Set("to", d.to)
		q.Set("range", d.key)
		presets = append(presets, summaryPresetView{
			Key:     d.key,
			Label:   tr.T(d.labelKey),
			Href:    "/summary?" + q.Encode(),
			Current: d.key == activeKey,
		})
	}
	return presets, activeKey != ""
}

func singleCalendarMonth(from, to string) (string, bool) {
	ft, err := time.Parse(ledger.DateLayout, from)
	if err != nil {
		return "", false
	}
	tt, err := time.Parse(ledger.DateLayout, to)
	if err != nil {
		return "", false
	}
	if ft.Day() != 1 {
		return "", false
	}
	lastDay := time.Date(ft.Year(), ft.Month()+1, 0, 0, 0, 0, 0, time.UTC)
	if !tt.Equal(lastDay) {
		return "", false
	}
	return ft.Format(ledger.MonthLayout), true
}

func ledgerDrillDownHref(from, to, extraKey, extraVal string) string {
	q := url.Values{}
	q.Set("from", from)
	q.Set("to", to)
	if extraKey != "" {
		q.Set(extraKey, extraVal)
	}
	return "/ledger?" + q.Encode()
}

func (h *Handler) handleSummaryGet(e *core.RequestEvent) error {
	sess, ok := SessionFromContext(e.Request.Context())
	if !ok {
		return e.Redirect(http.StatusSeeOther, "/login")
	}

	svc := h.ledgerService(e.App)
	ctx := e.Request.Context()
	tr := h.bundle.Translator(i18n.LangFromRequest(e.Request))

	curMonth := svc.CurrentMonth()
	bounds, err := svc.MonthBounds(ctx, sess.AccountID)
	if err != nil {
		return h.internalError(e, err)
	}

	minMonth := curMonth
	if bounds.Earliest != "" && bounds.Earliest < minMonth {
		minMonth = bounds.Earliest
	}
	maxMonth := curMonth
	if bounds.Latest != "" && bounds.Latest > maxMonth {
		maxMonth = bounds.Latest
	}

	q := e.Request.URL.Query()
	rawFrom := strings.TrimSpace(q.Get("from"))
	rawTo := strings.TrimSpace(q.Get("to"))
	rawMonth := strings.TrimSpace(q.Get("month"))
	rangeHint := strings.TrimSpace(q.Get("range"))
	marker := q.Get("f") == "1"

	hasExplicitRange := rawFrom != "" || rawTo != ""
	var rangeView ledgerRangeView
	status := http.StatusOK
	hasRangeError := false

	if key, bad := ledgerRequiredError(marker || hasExplicitRange, rawFrom, rawTo); bad {
		status = http.StatusUnprocessableEntity
		hasRangeError = true
		rangeView = ledgerRangeView{
			From:        rawFrom,
			To:          rawTo,
			ErrorKey:    key,
			InvalidFrom: rawFrom == "",
			InvalidTo:   rawTo == "",
		}
	} else if hasExplicitRange {
		if rangeErr := ledger.ValidateDateRange(rawFrom, rawTo); rangeErr != nil {
			status = http.StatusUnprocessableEntity
			hasRangeError = true
			rangeView = ledgerRangeViewFromError(rawFrom, rawTo, rangeErr)
		}
	}

	var activeFrom, activeTo string
	var selectedMonth string
	isSingleMonth := false
	usedExplicitRange := false

	if !hasRangeError && hasExplicitRange {
		activeFrom = rawFrom
		activeTo = rawTo
		usedExplicitRange = true
		if m, ok := singleCalendarMonth(activeFrom, activeTo); ok {
			selectedMonth = m
			isSingleMonth = true
		}
	} else {
		selectedMonth = curMonth
		if !hasRangeError && rawMonth != "" {
			if parsed, parseErr := time.Parse(ledger.MonthLayout, rawMonth); parseErr == nil && parsed.Format(ledger.MonthLayout) == rawMonth {
				if rawMonth >= minMonth && rawMonth <= maxMonth {
					selectedMonth = rawMonth
				}
			}
		}
		selTime, _ := time.Parse(ledger.MonthLayout, selectedMonth)
		activeFrom = selTime.Format(ledger.DateLayout)
		activeTo = selTime.AddDate(0, 1, -1).Format(ledger.DateLayout)
		isSingleMonth = true
	}

	if !hasRangeError {
		rangeView = ledgerRangeView{From: activeFrom, To: activeTo}
	}

	presetDefs := summaryPresetDefs(svc.Clock())
	presets, matchedPreset := buildSummaryPresets(tr, presetDefs, activeFrom, activeTo, rangeHint)
	customCurrent := usedExplicitRange && !matchedPreset
	customOpen := hasRangeError || customCurrent

	var totalMinor int64
	var totalCount int
	var rawCategories []ledger.CategorySummary
	var budgetByCat map[string]ledger.BudgetLine
	var trendMonths []summaryTrendBarView
	var trendMaxFormatted string
	var hasTrendChart bool
	var prevMonth, nextMonth, monthLabel string

	if isSingleMonth {
		selTime, _ := time.Parse(ledger.MonthLayout, selectedMonth)
		prevMonth = selTime.AddDate(0, -1, 0).Format(ledger.MonthLayout)
		nextMonth = selTime.AddDate(0, 1, 0).Format(ledger.MonthLayout)
		monthLabel = formatMonthLabel(tr, selectedMonth)

		summary, err := svc.Summary(ctx, sess.AccountID, selectedMonth)
		if err != nil {
			return h.internalError(e, err)
		}
		totalMinor = summary.TotalMinor
		totalCount = summary.Count
		rawCategories = summary.Categories

		totals, err := svc.MonthlyTotals(ctx, sess.AccountID, selectedMonth, trendMonthsCount)
		if err != nil {
			return h.internalError(e, err)
		}
		trendMonths, trendMaxFormatted, hasTrendChart = buildTrendBars(tr, totals, summary.Month, minMonth, maxMonth)

		// CB-2: the month the stepper shows, against each category's current budget.
		budgetLines, err := svc.CategoryBudgetStatus(ctx, sess.AccountID, selectedMonth)
		if err != nil {
			return h.internalError(e, err)
		}
		budgetByCat = make(map[string]ledger.BudgetLine, len(budgetLines))
		for _, bl := range budgetLines {
			budgetByCat[bl.CategoryID] = bl
		}
	} else {
		periodSum, err := svc.SummaryRange(ctx, sess.AccountID, activeFrom, activeTo)
		if err != nil {
			return h.internalError(e, err)
		}
		totalMinor = periodSum.TotalMinor
		totalCount = periodSum.Count
		rawCategories = periodSum.Categories
		// NS-086 adds scaled category budget lines and the grouped range chart.
		hasTrendChart = false
	}

	catViews := make([]summaryCategoryView, 0, len(rawCategories))
	for _, c := range rawCategories {
		catHref := "/ledger?month=" + selectedMonth + "&category=" + c.CategoryID
		if !isSingleMonth {
			catHref = ledgerDrillDownHref(activeFrom, activeTo, "category", c.CategoryID)
		}
		view := summaryCategoryView{
			CategoryID:      c.CategoryID,
			CategoryName:    c.CategoryName,
			AmountFormatted: money.Format(c.TotalMinor, money.List),
			Count:           c.Count,
			Percent:         c.Percent,
			LedgerHref:      catHref,
		}
		if isSingleMonth {
			if bl, ok := budgetByCat[c.CategoryID]; ok {
				view.Budget = newSummaryBudgetView(tr, bl)
			}
		}
		catViews = append(catViews, view)
	}

	tagSums, err := svc.TagSummariesRange(ctx, sess.AccountID, activeFrom, activeTo)
	if err != nil {
		return h.internalError(e, err)
	}
	projPeriod, err := svc.ProjectSummariesRange(ctx, sess.AccountID, activeFrom, activeTo)
	if err != nil {
		return h.internalError(e, err)
	}

	var projectViews []summaryProjectView
	var projectNone *summaryProjectNoneView
	if totalCount > 0 {
		for _, pr := range projPeriod.Rows {
			projHref := "/projects/" + pr.ProjectID
			if !isSingleMonth {
				projHref = ledgerDrillDownHref(activeFrom, activeTo, "project", pr.ProjectID)
			}
			projectViews = append(projectViews, summaryProjectView{
				ProjectID:       pr.ProjectID,
				Name:            pr.Name,
				AmountFormatted: money.Format(pr.TotalMinor, money.List),
				Count:           pr.Count,
				LedgerHref:      projHref,
			})
		}
		if projPeriod.None.Count > 0 {
			projectNone = &summaryProjectNoneView{
				AmountFormatted: money.Format(projPeriod.None.TotalMinor, money.List),
				Count:           projPeriod.None.Count,
				LedgerHref:      ledgerDrillDownHref(activeFrom, activeTo, "project", ledger.ProjectFilterNone),
			}
		}
	}

	tagViews := make([]summaryTagView, 0, len(tagSums))
	for _, ts := range tagSums {
		tagViews = append(tagViews, summaryTagView{
			TagID:           ts.TagID,
			TagName:         ts.TagName,
			AmountFormatted: money.Format(ts.TotalMinor, money.List),
			Count:           ts.Count,
			LedgerHref:      ledgerDrillDownHref(activeFrom, activeTo, "tag", ts.TagID),
		})
	}

	periodLabel := tr.T("ledger.period_range_both", "from", formatDateLong(tr, activeFrom), "to", formatDateLong(tr, activeTo))
	periodCaption := periodLabel
	if isSingleMonth {
		periodCaption = monthLabel
	}

	return h.renderer.render(e, status, "summary", pageData{
		TitleKey:  "summary.title",
		ShowNav:   true,
		ActiveNav: "summary",
		Summary: summaryPageView{
			IsSingleMonth:     isSingleMonth,
			From:              activeFrom,
			To:                activeTo,
			PeriodLabel:       periodLabel,
			PeriodCaption:     periodCaption,
			Presets:           presets,
			CustomOpen:        customOpen,
			CustomCurrent:     customCurrent,
			Range:             rangeView,
			Month:             selectedMonth,
			MonthLabel:        monthLabel,
			TotalFormatted:    money.Format(totalMinor, money.List),
			Count:             totalCount,
			Categories:        catViews,
			Projects:          projectViews,
			ProjectNone:       projectNone,
			Tags:              tagViews,
			PrevMonth:         prevMonth,
			NextMonth:         nextMonth,
			HasPrev:           isSingleMonth && prevMonth >= minMonth,
			HasNext:           isSingleMonth && nextMonth <= maxMonth,
			HasTrendChart:     hasTrendChart,
			TrendMaxFormatted: trendMaxFormatted,
			TrendMonths:       trendMonths,
		},
	})
}

// newSummaryBudgetView builds the budget block for one category. Integer paise
// only. Spent exactly at the budget reads as zero left, not over.
func newSummaryBudgetView(tr *i18n.Translator, bl ledger.BudgetLine) *summaryBudgetView {
	spent := money.Format(bl.SpentMinor, money.List)
	budget := money.Format(bl.BudgetMinor, money.List)
	v := &summaryBudgetView{
		Text:  tr.T("summary.budget_text", "spent", spent, "budget", budget),
		Max:   bl.BudgetMinor,
		Value: bl.SpentMinor,
		Aria:  tr.T("summary.budget_aria", "category", bl.Name, "spent", spent, "budget", budget),
	}
	if bl.SpentMinor > bl.BudgetMinor {
		v.Over = true
		v.Value = bl.BudgetMinor
		v.Status = tr.T("summary.budget_over", "amount", money.Format(bl.SpentMinor-bl.BudgetMinor, money.List))
	} else {
		v.Status = tr.T("summary.budget_left", "amount", money.Format(bl.BudgetMinor-bl.SpentMinor, money.List))
	}
	return v
}

func buildTrendBars(tr *i18n.Translator, totals []ledger.MonthTotal, selectedMonth, minMonth, maxMonth string) ([]summaryTrendBarView, string, bool) {
	var maxMinor int64
	for _, mt := range totals {
		if mt.TotalMinor > maxMinor {
			maxMinor = mt.TotalMinor
		}
	}
	if maxMinor <= 0 {
		return nil, "", false
	}

	bars := make([]summaryTrendBarView, 0, len(totals))
	for i, mt := range totals {
		slotX := trendPadX + i*trendSlotWidth
		centerX := slotX + trendSlotWidth/2
		barX := centerX - trendBarWidth/2
		barHeight := scaleBarHeight(mt.TotalMinor, maxMinor, trendPlotHeight)
		barY := trendBaselineY - barHeight

		t, err := time.Parse(ledger.MonthLayout, mt.Month)
		shortMonth := mt.Month
		year := ""
		if err == nil {
			shortMonth = tr.T(fmt.Sprintf("month.short.%02d", int(t.Month())))
			if i == 0 || t.Month() == time.January {
				year = strconv.Itoa(t.Year())
			}
		}

		selected := mt.Month == selectedMonth
		bars = append(bars, summaryTrendBarView{
			Month:           mt.Month,
			MonthLabel:      formatMonthLabel(tr, mt.Month),
			ShortMonth:      shortMonth,
			Year:            year,
			AmountFormatted: money.Format(mt.TotalMinor, money.List),
			BarX:            barX,
			BarEndX:         barX + trendBarWidth,
			BarY:            barY,
			BarWidth:        trendBarWidth,
			BarHeight:       barHeight,
			CenterX:         centerX,
			Selected:        selected,
			InRange:         mt.Month >= minMonth && mt.Month <= maxMonth,
			HideOnMobile:    i%3 != 0 && !selected,
		})
	}
	return bars, money.Format(maxMinor, money.List), true
}

// scaleBarHeight computes round_half_up(val * maxHeight / maxVal) in integer paise.
// Non-zero values below half a unit are clamped to 2 so they stay visibly distinct from zero.
func scaleBarHeight(val, maxVal int64, maxHeight int) int {
	if val <= 0 || maxVal <= 0 || maxHeight <= 0 {
		return 0
	}
	if val >= maxVal {
		return maxHeight
	}
	hi, lo := bits.Mul64(uint64(val), uint64(maxHeight))
	lo, carry := bits.Add64(lo, uint64(maxVal)/2, 0)
	hi += carry
	q, _ := bits.Div64(hi, lo, uint64(maxVal))
	h := int(q)
	if h < 2 {
		h = 2
	}
	return h
}
