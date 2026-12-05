package ui

import (
	"net/http"
	"strings"
	"time"

	"github.com/pocketbase/pocketbase/core"
	"github.com/vteial/oorangadi/internal/i18n"
	"github.com/vteial/oorangadi/internal/ledger"
	"github.com/vteial/oorangadi/internal/money"
)

type summaryCategoryView struct {
	CategoryID      string
	CategoryName    string
	AmountFormatted string
	Count           int
	Percent         int
}

type summaryPageView struct {
	Month          string
	MonthLabel     string
	TotalFormatted string
	Count          int
	Categories     []summaryCategoryView
	PrevMonth      string
	NextMonth      string
	HasPrev        bool
	HasNext        bool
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

	tr := h.bundle.Translator(i18n.LangFromRequest(e.Request))
	catViews := make([]summaryCategoryView, 0, len(summary.Categories))
	for _, c := range summary.Categories {
		catViews = append(catViews, summaryCategoryView{
			CategoryID:      c.CategoryID,
			CategoryName:    c.CategoryName,
			AmountFormatted: money.Format(c.TotalMinor, money.List),
			Count:           c.Count,
			Percent:         c.Percent,
		})
	}

	return h.renderer.render(e, http.StatusOK, "summary", pageData{
		TitleKey:  "summary.title",
		ShowNav:   true,
		ActiveNav: "summary",
		Summary: summaryPageView{
			Month:          summary.Month,
			MonthLabel:     formatMonthLabel(tr, summary.Month),
			TotalFormatted: money.Format(summary.TotalMinor, money.List),
			Count:          summary.Count,
			Categories:     catViews,
			PrevMonth:      prevMonth,
			NextMonth:      nextMonth,
			HasPrev:        prevMonth >= minMonth,
			HasNext:        nextMonth <= maxMonth,
		},
	})
}
