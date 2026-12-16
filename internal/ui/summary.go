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

type summaryPageView struct {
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

func (h *Handler) handleSummaryGet(e *core.RequestEvent) error {
	sess, ok := SessionFromContext(e.Request.Context())
	if !ok {
		return e.Redirect(http.StatusSeeOther, "/login")
	}

	svc := h.ledgerService(e.App)
	ctx := e.Request.Context()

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

	selectedMonth := curMonth
	if rawMonth := strings.TrimSpace(e.Request.URL.Query().Get("month")); rawMonth != "" {
		if parsed, parseErr := time.Parse(ledger.MonthLayout, rawMonth); parseErr == nil && parsed.Format(ledger.MonthLayout) == rawMonth {
			if rawMonth >= minMonth && rawMonth <= maxMonth {
				selectedMonth = rawMonth
			}
		}
	}

	selTime, _ := time.Parse(ledger.MonthLayout, selectedMonth)
	prevMonth := selTime.AddDate(0, -1, 0).Format(ledger.MonthLayout)
	nextMonth := selTime.AddDate(0, 1, 0).Format(ledger.MonthLayout)

	summary, err := svc.Summary(ctx, sess.AccountID, selectedMonth)
	if err != nil {
		return h.internalError(e, err)
	}

	totals, err := svc.MonthlyTotals(ctx, sess.AccountID, selectedMonth, trendMonthsCount)
	if err != nil {
		return h.internalError(e, err)
	}

	tr := h.bundle.Translator(i18n.LangFromRequest(e.Request))
	// CB-2: the month the stepper shows, against each category's current budget.
	budgetLines, err := svc.CategoryBudgetStatus(ctx, sess.AccountID, selectedMonth)
	if err != nil {
		return h.internalError(e, err)
	}
	budgetByCat := make(map[string]ledger.BudgetLine, len(budgetLines))
	for _, bl := range budgetLines {
		budgetByCat[bl.CategoryID] = bl
	}
	catViews := make([]summaryCategoryView, 0, len(summary.Categories))
	for _, c := range summary.Categories {
		view := summaryCategoryView{
			CategoryID:      c.CategoryID,
			CategoryName:    c.CategoryName,
			AmountFormatted: money.Format(c.TotalMinor, money.List),
			Count:           c.Count,
			Percent:         c.Percent,
		}
		if bl, ok := budgetByCat[c.CategoryID]; ok {
			view.Budget = newSummaryBudgetView(tr, bl)
		}
		catViews = append(catViews, view)
	}

	tagSums, err := svc.TagSummaries(ctx, sess.AccountID, selectedMonth)
	if err != nil {
		return h.internalError(e, err)
	}
	monthFrom := selTime.Format(ledger.DateLayout)
	monthTo := selTime.AddDate(0, 1, -1).Format(ledger.DateLayout)
	projMonth, err := svc.ProjectSummaries(ctx, sess.AccountID, selectedMonth)
	if err != nil {
		return h.internalError(e, err)
	}
	var projectViews []summaryProjectView
	var projectNone *summaryProjectNoneView
	if summary.Count > 0 {
		for _, pr := range projMonth.Rows {
			projectViews = append(projectViews, summaryProjectView{
				ProjectID:       pr.ProjectID,
				Name:            pr.Name,
				AmountFormatted: money.Format(pr.TotalMinor, money.List),
				Count:           pr.Count,
			})
		}
		if projMonth.None.Count > 0 {
			q := url.Values{}
			q.Set("from", monthFrom)
			q.Set("to", monthTo)
			q.Set("project", ledger.ProjectFilterNone)
			projectNone = &summaryProjectNoneView{
				AmountFormatted: money.Format(projMonth.None.TotalMinor, money.List),
				Count:           projMonth.None.Count,
				LedgerHref:      "/ledger?" + q.Encode(),
			}
		}
	}
	tagViews := make([]summaryTagView, 0, len(tagSums))
	for _, ts := range tagSums {
		q := url.Values{}
		q.Set("from", monthFrom)
		q.Set("to", monthTo)
		q.Set("tag", ts.TagID)
		tagViews = append(tagViews, summaryTagView{
			TagID:           ts.TagID,
			TagName:         ts.TagName,
			AmountFormatted: money.Format(ts.TotalMinor, money.List),
			Count:           ts.Count,
			LedgerHref:      "/ledger?" + q.Encode(),
		})
	}

	trendMonths, trendMaxFormatted, hasTrendChart := buildTrendBars(tr, totals, summary.Month, minMonth, maxMonth)

	return h.renderer.render(e, http.StatusOK, "summary", pageData{
		TitleKey:  "summary.title",
		ShowNav:   true,
		ActiveNav: "summary",
		Summary: summaryPageView{
			Month:             summary.Month,
			MonthLabel:        formatMonthLabel(tr, summary.Month),
			TotalFormatted:    money.Format(summary.TotalMinor, money.List),
			Count:             summary.Count,
			Categories:        catViews,
			Projects:          projectViews,
			ProjectNone:       projectNone,
			Tags:              tagViews,
			PrevMonth:         prevMonth,
			NextMonth:         nextMonth,
			HasPrev:           prevMonth >= minMonth,
			HasNext:           nextMonth <= maxMonth,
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
