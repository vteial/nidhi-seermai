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
	trendPlotWidth   = 528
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
	Href            string
	AmountFormatted string
	BarX            int
	BarEndX         int
	BarY            int
	BarWidth        int
	BarHeight       int
	CenterX         int
	LabelX          int
	LabelAnchor     string
	ShowLabel       bool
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

// rangeFieldsView is the parameterised view for the shared ledger_range_fields partial.
type rangeFieldsView struct {
	ContainerID string
	FromID      string
	ToID        string
	ErrorID     string
	ResetHref   string
	From        string
	To          string
	ErrorKey    string
	InvalidFrom bool
	InvalidTo   bool
}

func (v ledgerRangeView) Fields(containerID, fromID, toID, errorID, resetHref string) rangeFieldsView {
	return rangeFieldsView{
		ContainerID: containerID,
		FromID:      fromID,
		ToID:        toID,
		ErrorID:     errorID,
		ResetHref:   resetHref,
		From:        v.From,
		To:          v.To,
		ErrorKey:    v.ErrorKey,
		InvalidFrom: v.InvalidFrom,
		InvalidTo:   v.InvalidTo,
	}
}

type summaryPageView struct {
	IsSingleMonth       bool
	From                string
	To                  string
	PeriodLabel         string
	PeriodCaption       string
	AppliedPresetLabel  string
	Presets             []summaryPresetView
	CustomSelected      bool
	Range               ledgerRangeView
	Month               string
	MonthLabel          string
	TotalFormatted      string
	Count               int
	Categories          []summaryCategoryView
	ShowBudgetRangeNote bool
	Projects            []summaryProjectView
	ProjectNone         *summaryProjectNoneView
	Tags                []summaryTagView
	PrevMonth           string
	NextMonth           string
	HasPrev             bool
	HasNext             bool
	HasTrendChart       bool
	TrendHeading        string
	TrendAria           string
	TrendTableCaption   string
	TrendColLabel       string
	TrendMaxFormatted   string
	TrendMonths         []summaryTrendBarView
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

func buildSummaryPresets(tr *i18n.Translator, defs []summaryPresetDef, activeFrom, activeTo, rangeHint string) (presets []summaryPresetView, matchedLabel string) {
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
		label := tr.T(d.labelKey)
		q := url.Values{}
		q.Set("from", d.from)
		q.Set("to", d.to)
		q.Set("range", d.key)
		current := d.key == activeKey
		if current {
			matchedLabel = label
		}
		presets = append(presets, summaryPresetView{
			Key:     d.key,
			Label:   label,
			Href:    "/summary?" + q.Encode(),
			Current: current,
		})
	}
	return presets, matchedLabel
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

	if !hasRangeError && hasExplicitRange {
		activeFrom = rawFrom
		activeTo = rawTo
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
	presets, matchedPresetLabel := buildSummaryPresets(tr, presetDefs, activeFrom, activeTo, rangeHint)
	customSelected := matchedPresetLabel == ""

	var totalMinor int64
	var totalCount int
	var rawCategories []ledger.CategorySummary
	var budgetByCat map[string]ledger.BudgetLine
	budgetMonths := 1
	var trendMonths []summaryTrendBarView
	var trendMaxFormatted string
	var hasTrendChart bool
	var trendHeading, trendAria, trendTableCaption, trendColLabel string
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
		trendHeading = tr.T("summary.trend_heading")
		trendAria = tr.T("summary.chart_trend_aria", "month", monthLabel)
		trendTableCaption = tr.T("summary.trend_table_caption")
		trendColLabel = tr.T("summary.month_label")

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

		grain, err := ledger.PeriodGrainForRange(activeFrom, activeTo)
		if err != nil {
			return h.internalError(e, err)
		}
		buckets, err := svc.PeriodTotals(ctx, sess.AccountID, activeFrom, activeTo, grain)
		if err != nil {
			return h.internalError(e, err)
		}
		trendMonths, trendMaxFormatted, hasTrendChart = buildPeriodBars(tr, buckets, grain)
		trendHeading, trendAria, trendTableCaption, trendColLabel = periodChartTexts(tr, grain, activeFrom, activeTo)

		var budgetLines []ledger.BudgetLine
		budgetLines, budgetMonths, err = svc.CategoryBudgetStatusRange(ctx, sess.AccountID, activeFrom, activeTo)
		if err != nil {
			return h.internalError(e, err)
		}
		budgetByCat = make(map[string]ledger.BudgetLine, len(budgetLines))
		for _, bl := range budgetLines {
			budgetByCat[bl.CategoryID] = bl
		}
	}

	hasBudgetLine := false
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
		if bl, ok := budgetByCat[c.CategoryID]; ok {
			if !isSingleMonth {
				bl.SpentMinor = c.TotalMinor
			}
			view.Budget = newSummaryBudgetView(tr, bl, budgetMonths)
			hasBudgetLine = true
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
			IsSingleMonth:       isSingleMonth,
			From:                activeFrom,
			To:                  activeTo,
			PeriodLabel:         periodLabel,
			PeriodCaption:       periodCaption,
			AppliedPresetLabel:  matchedPresetLabel,
			Presets:             presets,
			CustomSelected:      customSelected,
			Range:               rangeView,
			Month:               selectedMonth,
			MonthLabel:          monthLabel,
			TotalFormatted:      money.Format(totalMinor, money.List),
			Count:               totalCount,
			Categories:          catViews,
			ShowBudgetRangeNote: !isSingleMonth && budgetMonths >= 2 && hasBudgetLine,
			Projects:            projectViews,
			ProjectNone:         projectNone,
			Tags:                tagViews,
			PrevMonth:           prevMonth,
			NextMonth:           nextMonth,
			HasPrev:             isSingleMonth && prevMonth >= minMonth,
			HasNext:             isSingleMonth && nextMonth <= maxMonth,
			HasTrendChart:       hasTrendChart,
			TrendHeading:        trendHeading,
			TrendAria:           trendAria,
			TrendTableCaption:   trendTableCaption,
			TrendColLabel:       trendColLabel,
			TrendMaxFormatted:   trendMaxFormatted,
			TrendMonths:         trendMonths,
		},
	})
}

// newSummaryBudgetView builds the budget block for one category. Integer paise
// only. Spent exactly at the budget reads as zero left, not over.
func newSummaryBudgetView(tr *i18n.Translator, bl ledger.BudgetLine, months int) *summaryBudgetView {
	spent := money.Format(bl.SpentMinor, money.List)
	budget := money.Format(bl.BudgetMinor, money.List)
	text := tr.T("summary.budget_text", "spent", spent, "budget", budget)
	aria := tr.T("summary.budget_aria", "category", bl.Name, "spent", spent, "budget", budget)
	if months >= 2 {
		n := strconv.Itoa(months)
		text = tr.T("summary.budget_text_months", "spent", spent, "budget", budget, "n", n)
		aria = tr.T("summary.budget_aria_months", "category", bl.Name, "spent", spent, "budget", budget, "n", n)
	}
	v := &summaryBudgetView{
		Text:  text,
		Max:   bl.BudgetMinor,
		Value: bl.SpentMinor,
		Aria:  aria,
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
		inRange := mt.Month >= minMonth && mt.Month <= maxMonth
		href := ""
		if inRange {
			href = "/summary?month=" + mt.Month
		}
		bars = append(bars, summaryTrendBarView{
			Month:           mt.Month,
			MonthLabel:      formatMonthLabel(tr, mt.Month),
			ShortMonth:      shortMonth,
			Year:            year,
			Href:            href,
			AmountFormatted: money.Format(mt.TotalMinor, money.List),
			BarX:            barX,
			BarEndX:         barX + trendBarWidth,
			BarY:            barY,
			BarWidth:        trendBarWidth,
			BarHeight:       barHeight,
			CenterX:         centerX,
			LabelX:          centerX,
			LabelAnchor:     "middle",
			ShowLabel:       true,
			Selected:        selected,
			InRange:         inRange,
			HideOnMobile:    i%3 != 0 && !selected,
		})
	}
	return bars, money.Format(maxMinor, money.List), true
}

func periodChartTexts(tr *i18n.Translator, grain ledger.PeriodGrain, from, to string) (heading, aria, caption, col string) {
	fromLong := formatDateLong(tr, from)
	toLong := formatDateLong(tr, to)
	switch grain {
	case ledger.GrainDay:
		return tr.T("summary.trend_heading_day"),
			tr.T("summary.chart_aria_day", "from", fromLong, "to", toLong),
			tr.T("summary.trend_table_caption_day"),
			tr.T("summary.col_day")
	case ledger.GrainWeek:
		return tr.T("summary.trend_heading_week"),
			tr.T("summary.chart_aria_week", "from", fromLong, "to", toLong),
			tr.T("summary.trend_table_caption_week"),
			tr.T("summary.col_week")
	default:
		return tr.T("summary.trend_heading_month"),
			tr.T("summary.chart_aria_month", "from", fromLong, "to", toLong),
			tr.T("summary.trend_table_caption"),
			tr.T("summary.month_label")
	}
}

func buildPeriodBars(tr *i18n.Translator, buckets []ledger.PeriodBucket, grain ledger.PeriodGrain) ([]summaryTrendBarView, string, bool) {
	var maxMinor int64
	for _, b := range buckets {
		if b.TotalMinor > maxMinor {
			maxMinor = b.TotalMinor
		}
	}
	if maxMinor <= 0 || len(buckets) == 0 {
		return nil, "", false
	}

	n := len(buckets)
	slotWidth := trendPlotWidth / n
	if slotWidth < 1 {
		slotWidth = 1
	}
	barWidth := slotWidth * 6 / 10
	if barWidth < 6 {
		barWidth = 6
	}
	if barWidth > 48 {
		barWidth = 48
	}
	padX := (540 - n*slotWidth) / 2

	minDesktopGap := 72
	minMobileGap := 130
	if grain == ledger.GrainMonth {
		minDesktopGap = 44
		minMobileGap = 112
	}
	desktopStep := (minDesktopGap + slotWidth - 1) / slotWidth
	if desktopStep < 1 {
		desktopStep = 1
	}
	stepWidth := desktopStep * slotWidth
	mobileMult := (minMobileGap + stepWidth - 1) / stepWidth
	if mobileMult < 1 {
		mobileMult = 1
	}
	mobileStep := desktopStep * mobileMult

	bars := make([]summaryTrendBarView, 0, n)
	lastYear := -1
	for i, b := range buckets {
		slotX := padX + i*slotWidth
		centerX := slotX + slotWidth/2
		barX := centerX - barWidth/2
		barHeight := scaleBarHeight(b.TotalMinor, maxMinor, trendPlotHeight)
		barY := trendBaselineY - barHeight

		var rowLabel, shortLabel, href string
		switch grain {
		case ledger.GrainDay:
			rowLabel = formatDateLong(tr, b.From)
			shortLabel = formatDateShort(tr, b.From)
			href = ledgerDrillDownHref(b.From, b.To, "", "")
		case ledger.GrainWeek:
			rowLabel = tr.T("ledger.period_range_both", "from", formatDateLong(tr, b.From), "to", formatDateLong(tr, b.To))
			shortLabel = formatDateShort(tr, b.From)
			href = ledgerDrillDownHref(b.From, b.To, "", "")
		default:
			if m, isFull := singleCalendarMonth(b.From, b.To); isFull {
				rowLabel = formatMonthLabel(tr, m)
				href = "/summary?month=" + m
			} else {
				rowLabel = tr.T("ledger.period_range_both", "from", formatDateLong(tr, b.From), "to", formatDateLong(tr, b.To))
				href = ledgerDrillDownHref(b.From, b.To, "", "")
			}
			ft, err := time.Parse(ledger.DateLayout, b.From)
			if err == nil {
				shortLabel = tr.T(fmt.Sprintf("month.short.%02d", int(ft.Month())))
			} else {
				shortLabel = b.From
			}
		}

		showLabel := i%desktopStep == 0
		hideOnMobile := i%mobileStep != 0
		year := ""
		if showLabel {
			if ft, err := time.Parse(ledger.DateLayout, b.From); err == nil {
				if lastYear == -1 || ft.Year() != lastYear {
					year = strconv.Itoa(ft.Year())
					lastYear = ft.Year()
				}
			}
		}

		labelX := centerX
		labelAnchor := "middle"
		if showLabel {
			if centerX < 44 {
				labelX = padX
				labelAnchor = "start"
			} else if centerX > 496 {
				labelX = padX + n*slotWidth
				labelAnchor = "end"
			}
		}

		bars = append(bars, summaryTrendBarView{
			MonthLabel:      rowLabel,
			ShortMonth:      shortLabel,
			Year:            year,
			Href:            href,
			AmountFormatted: money.Format(b.TotalMinor, money.List),
			BarX:            barX,
			BarEndX:         barX + barWidth,
			BarY:            barY,
			BarWidth:        barWidth,
			BarHeight:       barHeight,
			CenterX:         centerX,
			LabelX:          labelX,
			LabelAnchor:     labelAnchor,
			ShowLabel:       showLabel,
			HideOnMobile:    hideOnMobile,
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
