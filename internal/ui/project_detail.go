package ui

import (
	"errors"
	"net/http"
	"time"

	"github.com/pocketbase/pocketbase/core"
	"github.com/vteial/nidhi-seermai/internal/ledger"
	"github.com/vteial/nidhi-seermai/internal/money"
)

type projectDetailCategoryView struct {
	CategoryID      string
	CategoryName    string
	AmountFormatted string
	Count           int
	Percent         int
	LedgerURL       string
}

type projectDetailView struct {
	Project      projectRowView
	Categories   []projectDetailCategoryView
	Entries      []expenseRowView
	LedgerURL    string
	Editing      bool
	EditForm     projectFormView
	Focus        string
	InUseRefused bool
	Status       string
	StatusError  bool
	Fragment     bool
	IncludeTitle bool
}

func dateOnlyUTC(t time.Time) time.Time {
	return time.Date(t.Year(), t.Month(), t.Day(), 0, 0, 0, 0, time.UTC)
}

// projectLedgerRange computes the From/To dates for the project detail page's
// "View all in the Ledger" and category links (PJ-15, decision 41). When both
// project dates exist, they are used (clamped to MaxRangeDays if wider than 3
// years). Otherwise it spans the maximum 3-year window ending today, shifted to
// latestEntryOn if the project's newest entry falls outside that window.
func projectLedgerRange(p ledger.Project, today time.Time, latestEntryOn string) (string, string) {
	if p.Start != "" && p.End != "" {
		if ledger.ValidateDateRange(p.Start, p.End) == nil {
			return p.Start, p.End
		}
		if endT, err := time.Parse(ledger.DateLayout, p.End); err == nil {
			fromT := endT.AddDate(0, 0, -(ledger.MaxRangeDays - 1))
			return fromT.Format(ledger.DateLayout), p.End
		}
	}

	toT := dateOnlyUTC(today)
	fromT := toT.AddDate(0, 0, -(ledger.MaxRangeDays - 1))
	if latestEntryOn != "" {
		if lt, err := time.Parse(ledger.DateLayout, latestEntryOn); err == nil {
			if lt.After(toT) || lt.Before(fromT) {
				toT = lt
				fromT = toT.AddDate(0, 0, -(ledger.MaxRangeDays - 1))
			}
		}
	}
	return fromT.Format(ledger.DateLayout), toT.Format(ledger.DateLayout)
}

func (h *Handler) loadProjectDetail(e *core.RequestEvent, accountID, id string) (projectDetailView, ledger.ProjectSummary, error) {
	svc := h.ledgerService(e.App)
	detail, err := svc.ProjectDetail(e.Request.Context(), accountID, id, ledger.ProjectDetailEntriesLimit)
	if err != nil {
		return projectDetailView{}, ledger.ProjectSummary{}, err
	}

	tr := h.projectTranslator(e)
	row := toProjectRowView(tr, detail.Project)
	from, to := projectLedgerRange(detail.Project.Project, svc.Clock(), detail.LatestEntryOn)
	ledgerURL := ledgerLinkParams{
		From:    from,
		To:      to,
		Project: detail.Project.ID,
	}.URL()

	catViews := make([]projectDetailCategoryView, 0, len(detail.Categories))
	for _, c := range detail.Categories {
		catViews = append(catViews, projectDetailCategoryView{
			CategoryID:      c.CategoryID,
			CategoryName:    c.CategoryName,
			AmountFormatted: money.Format(c.TotalMinor, money.List),
			Count:           c.Count,
			Percent:         c.Percent,
			LedgerURL: ledgerLinkParams{
				From:     from,
				To:       to,
				Project:  detail.Project.ID,
				Category: c.CategoryID,
			}.URL(),
		})
	}

	rows := toRowViews(tr, detail.LatestEntries, true)
	return projectDetailView{
		Project:    row,
		Categories: catViews,
		Entries:    rows,
		LedgerURL:  ledgerURL,
	}, detail.Project, nil
}

func (h *Handler) renderProjectDetail(e *core.RequestEvent, status int, view projectDetailView) error {
	if isHTMX(e.Request) {
		view.Fragment = true
		return h.renderer.renderPartial(e, status, "project_detail_response", view)
	}
	return h.renderer.render(e, status, "project_detail", pageData{
		TitleKey:      "projects.detail_title",
		TitleName:     view.Project.Name,
		ShowNav:       true,
		ActiveNav:     "projects",
		ProjectDetail: view,
	})
}

func (h *Handler) handleProjectDetailGet(e *core.RequestEvent) error {
	sess, ok := SessionFromContext(e.Request.Context())
	if !ok {
		return e.Redirect(http.StatusSeeOther, "/login")
	}

	id := e.Request.PathValue("id")
	detail, _, err := h.loadProjectDetail(e, sess.AccountID, id)
	if err != nil {
		if errors.Is(err, ledger.ErrNotFound) {
			return h.projectNotFound(e)
		}
		return h.internalError(e, err)
	}
	return h.renderProjectDetail(e, http.StatusOK, detail)
}
