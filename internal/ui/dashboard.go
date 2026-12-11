package ui

import (
	"net/http"

	"github.com/pocketbase/pocketbase/core"
	"github.com/vteial/nidhi-seermai/internal/bills"
	"github.com/vteial/nidhi-seermai/internal/i18n"
	"github.com/vteial/nidhi-seermai/internal/money"
)

const (
	// dashboardDueLimit caps the Due soon card (spec 4.1).
	dashboardDueLimit = 5
	// dashboardTopCategories is the number of categories on the This month card.
	dashboardTopCategories = 3
	// dashboardRecentLimit is the number of rows on the Recent card.
	dashboardRecentLimit = 5
)

type dashboardView struct {
	DueRows      []billRowView
	HasBills     bool
	Month        string
	MonthTotal   string
	MonthCount   int
	TopCategory  []summaryCategoryView
	Recent       []expenseRowView
	HasRecent    bool
	HasMonthData bool
}

// handleRoot renders the Dashboard. Signed-out requests never reach it: the route guard
// redirects them to the sign-in page first.
func (h *Handler) handleRoot(e *core.RequestEvent) error {
	sess, ok := SessionFromContext(e.Request.Context())
	if !ok {
		return e.Redirect(http.StatusSeeOther, "/login")
	}
	ctx := e.Request.Context()
	bsvc := h.billsService(e.App)
	lsvc := h.ledgerService(e.App)
	tr := h.bundle.Translator(i18n.LangFromRequest(e.Request))

	today, err := bsvc.Today()
	if err != nil {
		return h.internalError(e, err)
	}
	allBills, err := bsvc.List(ctx, sess.AccountID, bills.ListOptions{})
	if err != nil {
		return h.internalError(e, err)
	}
	// List orders by due date then name, so overdue rows come first, then the soonest due.
	var dueRows []billRowView
	for _, b := range allBills {
		if !b.Active || bills.Status(b.DueDate, today) == bills.StatusUpcoming {
			continue
		}
		if len(dueRows) == dashboardDueLimit {
			break
		}
		dueRows = append(dueRows, toBillRowView(tr, b, today, nil, false))
	}

	// DB-3: the same ledger Service.Summary call the Summary page uses.
	summary, err := lsvc.Summary(ctx, sess.AccountID, lsvc.CurrentMonth())
	if err != nil {
		return h.internalError(e, err)
	}
	var top []summaryCategoryView
	for i, c := range summary.Categories {
		if i == dashboardTopCategories {
			break
		}
		top = append(top, summaryCategoryView{
			CategoryID:      c.CategoryID,
			CategoryName:    c.CategoryName,
			AmountFormatted: money.Format(c.TotalMinor, money.List),
			Count:           c.Count,
			Percent:         c.Percent,
		})
	}

	recent, err := lsvc.Recent(ctx, sess.AccountID, dashboardRecentLimit)
	if err != nil {
		return h.internalError(e, err)
	}

	return h.renderer.render(e, http.StatusOK, "dashboard", pageData{
		TitleKey:  "dashboard.title",
		ShowNav:   true,
		ActiveNav: "dashboard",
		Dashboard: dashboardView{
			DueRows:      dueRows,
			HasBills:     len(allBills) > 0,
			Month:        summary.Month,
			MonthTotal:   money.Format(summary.TotalMinor, money.List),
			MonthCount:   summary.Count,
			TopCategory:  top,
			HasMonthData: summary.Count > 0,
			Recent:       toRowViews(tr, recent, true),
			HasRecent:    len(recent) > 0,
		},
	})
}
