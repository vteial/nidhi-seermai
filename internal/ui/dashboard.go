package ui

import (
	"net/http"

	"github.com/pocketbase/pocketbase/core"
	"github.com/vteial/nidhi-seermai/internal/bills"
	"github.com/vteial/nidhi-seermai/internal/i18n"
	"github.com/vteial/nidhi-seermai/internal/ledger"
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

// dashboardBudgetView is one line of the Near or over budget block (CB-6).
type dashboardBudgetView struct {
	CategoryID string
	Text       string
	Aria       string
}

// dashboardProjectView is one line of the Open projects card (DP-2).
type dashboardProjectView struct {
	ID   string
	Text string
}

type dashboardView struct {
	DueRows      []billRowView
	HasBills     bool
	Month        string
	MonthTotal   string
	MonthCount   int
	TopCategory  []summaryCategoryView
	BudgetLines  []dashboardBudgetView
	Projects     []dashboardProjectView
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

	// CB-6: near or over budget this month, most used first.
	nearLines, err := lsvc.BudgetLines(ctx, sess.AccountID, lsvc.CurrentMonth(), ledger.BudgetNearPercent, ledger.BudgetDashboardLimit)
	if err != nil {
		return h.internalError(e, err)
	}
	budgetViews := make([]dashboardBudgetView, 0, len(nearLines))
	for _, bl := range nearLines {
		spent := money.Format(bl.SpentMinor, money.List)
		text := tr.T("dashboard.budget_line", "category", bl.Name, "spent", spent,
			"budget", money.Format(bl.BudgetMinor, money.List))
		if bl.SpentMinor > bl.BudgetMinor {
			text = tr.T("dashboard.budget_line_over", "category", bl.Name,
				"amount", money.Format(bl.SpentMinor-bl.BudgetMinor, money.List))
		}
		budgetViews = append(budgetViews, dashboardBudgetView{
			CategoryID: bl.CategoryID,
			Text:       text,
			Aria:       tr.T("dashboard.budget_link_aria", "category", bl.Name),
		})
	}

	// DP-1 to DP-3: up to three open projects, most used budget first.
	openProjects, err := lsvc.DashboardProjects(ctx, sess.AccountID, ledger.DashboardProjectsLimit)
	if err != nil {
		return h.internalError(e, err)
	}
	projectViews := make([]dashboardProjectView, 0, len(openProjects))
	for _, p := range openProjects {
		spent := money.Format(p.SpentMinor, money.List)
		var text string
		switch {
		case p.BudgetMinor <= 0:
			text = tr.T("dashboard.projects_line_no_budget", "name", p.Name, "spent", spent)
		case p.SpentMinor > p.BudgetMinor:
			text = tr.T("dashboard.projects_line_over", "name", p.Name,
				"amount", money.Format(p.SpentMinor-p.BudgetMinor, money.List))
		default:
			text = tr.T("dashboard.projects_line", "name", p.Name, "spent", spent,
				"budget", money.Format(p.BudgetMinor, money.List))
		}
		projectViews = append(projectViews, dashboardProjectView{ID: p.ID, Text: text})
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
			BudgetLines:  budgetViews,
			Projects:     projectViews,
			HasMonthData: summary.Count > 0,
			Recent:       toRowViews(tr, recent, true),
			HasRecent:    len(recent) > 0,
		},
	})
}
