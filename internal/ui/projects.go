package ui

import (
	"errors"
	"math/bits"
	"net/http"

	"github.com/pocketbase/pocketbase/core"
	"github.com/vteial/nidhi-seermai/internal/i18n"
	"github.com/vteial/nidhi-seermai/internal/ledger"
	"github.com/vteial/nidhi-seermai/internal/money"
)

// Focus targets inside a project row after an htmx swap (UI-DESIGN section 7).
const (
	projectFocusEdit   = "edit"
	projectFocusClose  = "close"
	projectFocusReopen = "reopen"
)

type projectFormErrors struct {
	Name   string
	Start  string
	End    string
	Budget string
}

type projectFormView struct {
	Values    ledger.ProjectInput
	Errors    projectFormErrors
	HasErrors bool
	Focus     bool
}

type projectRowView struct {
	ID              string
	Name            string
	Closed          bool
	DatesText       string
	SpentFormatted  string
	EntryCount      int
	BudgetFormatted string
	HasBudget       bool
	ProgressText    string
	ProgressStatus  string
	ProgressAria    string
	ProgressPct     int
	OverBudget      bool
	InUseRefused    bool

	Editing  bool
	EditForm projectFormView
	Focus    string
}

type projectsView struct {
	Rows        []projectRowView
	AddForm     projectFormView
	Status      string
	StatusError bool
	Fragment    bool
	IncludeAdd  bool
}

func (h *Handler) projectTranslator(e *core.RequestEvent) *i18n.Translator {
	return h.bundle.Translator(i18n.LangFromRequest(e.Request))
}

func (h *Handler) projectNotFound(e *core.RequestEvent) error {
	return e.String(http.StatusNotFound, h.projectTranslator(e).T("error.project.not_found"))
}

func projectInputFromForm(e *core.RequestEvent) ledger.ProjectInput {
	return ledger.ProjectInput{
		Name:   e.Request.FormValue("name"),
		Start:  e.Request.FormValue("start"),
		End:    e.Request.FormValue("end"),
		Budget: e.Request.FormValue("budget"),
	}
}

func formatProjectDates(tr *i18n.Translator, start, end string) string {
	switch {
	case start != "" && end != "":
		return tr.T("projects.dates_range", "start", formatDateLong(tr, start), "end", formatDateLong(tr, end))
	case start != "":
		return tr.T("projects.dates_from", "start", formatDateLong(tr, start))
	case end != "":
		return tr.T("projects.dates_until", "end", formatDateLong(tr, end))
	default:
		return ""
	}
}

// projectProgressPercent computes round_half_up(100 * spent / budget) using
// exact integer arithmetic, capped visually at 100 when over budget (PJ-14).
func projectProgressPercent(spentMinor, budgetMinor int64) int {
	if budgetMinor <= 0 || spentMinor <= 0 {
		return 0
	}
	if spentMinor >= budgetMinor {
		return 100
	}
	hi, lo := bits.Mul64(uint64(spentMinor), 100)
	lo, carry := bits.Add64(lo, uint64(budgetMinor)/2, 0)
	hi += carry
	q, _ := bits.Div64(hi, lo, uint64(budgetMinor))
	return int(q)
}

func toProjectRowView(tr *i18n.Translator, p ledger.ProjectSummary) projectRowView {
	spentFormatted := money.Format(p.SpentMinor, money.List)
	row := projectRowView{
		ID:             p.ID,
		Name:           p.Name,
		Closed:         p.Status == ledger.ProjectStatusClosed,
		DatesText:      formatProjectDates(tr, p.Start, p.End),
		SpentFormatted: spentFormatted,
		EntryCount:     p.EntryCount,
	}
	if p.BudgetMinor > 0 {
		budgetFormatted := money.Format(p.BudgetMinor, money.List)
		row.HasBudget = true
		row.BudgetFormatted = budgetFormatted
		row.ProgressText = tr.T("projects.progress_text", "spent", spentFormatted, "budget", budgetFormatted)
		row.ProgressAria = tr.T("projects.progress_aria", "spent", spentFormatted, "budget", budgetFormatted)
		row.ProgressPct = projectProgressPercent(p.SpentMinor, p.BudgetMinor)
		if p.SpentMinor > p.BudgetMinor {
			row.OverBudget = true
			row.ProgressStatus = tr.T("projects.over_text", "amount", money.Format(p.SpentMinor-p.BudgetMinor, money.List))
		} else {
			row.ProgressStatus = tr.T("projects.left_text", "amount", money.Format(p.BudgetMinor-p.SpentMinor, money.List))
		}
	}
	return row
}

// projectRows loads all projects of accountID in the order returned by ListProjects
// (Open first, then Closed, then by name; PJ-13).
func (h *Handler) projectRows(e *core.RequestEvent, accountID string) ([]projectRowView, error) {
	items, err := h.ledgerService(e.App).ListProjects(e.Request.Context(), accountID)
	if err != nil {
		return nil, err
	}
	tr := h.projectTranslator(e)
	rows := make([]projectRowView, len(items))
	for i, p := range items {
		rows[i] = toProjectRowView(tr, p)
	}
	return rows, nil
}

func findProjectRow(rows []projectRowView, id string) *projectRowView {
	for i := range rows {
		if rows[i].ID == id {
			return &rows[i]
		}
	}
	return nil
}

func projectEditFormForProject(p ledger.ProjectSummary) projectFormView {
	budget := ""
	if p.BudgetMinor > 0 {
		budget = money.FormValue(p.BudgetMinor)
	}
	return projectFormView{
		Values: ledger.ProjectInput{
			Name:   p.Name,
			Start:  p.Start,
			End:    p.End,
			Budget: budget,
		},
		Focus: true,
	}
}

func mapProjectValidationErrors(tr *i18n.Translator, ve *ledger.ValidationError) projectFormErrors {
	var out projectFormErrors
	for _, f := range ve.Fields {
		switch f.Field {
		case "name":
			switch f.Reason {
			case ledger.ReasonProjectNameTooLong:
				out.Name = tr.T("error.project_name.too_long", "max", ledger.MaxProjectNameLength)
			case ledger.ReasonProjectNameDuplicate:
				out.Name = tr.T("error.project_name.duplicate")
			default:
				out.Name = tr.T("error.project_name.required")
			}
		case "start":
			out.Start = tr.T("error.date.invalid")
		case "end":
			if f.Reason == ledger.ReasonProjectDatesOrder {
				out.End = tr.T("error.project.dates_order")
			} else {
				out.End = tr.T("error.date.invalid")
			}
		case "budget":
			if f.MoneyReason == money.ReasonZero || f.MoneyReason == money.ReasonNegative {
				out.Budget = tr.T("error.project.budget_invalid")
			} else {
				out.Budget = tr.T(moneyReasonKey(f.MoneyReason))
			}
		}
	}
	return out
}

func (h *Handler) renderProjects(e *core.RequestEvent, status int, view projectsView, includeAdd bool) error {
	if isHTMX(e.Request) {
		view.Fragment = true
		view.IncludeAdd = includeAdd
		return h.renderer.renderPartial(e, status, "projects_response", view)
	}
	return h.renderer.render(e, status, "projects", pageData{
		TitleKey:  "projects.title",
		ShowNav:   true,
		ActiveNav: "projects",
		Projects:  view,
	})
}

func (h *Handler) handleProjectsGet(e *core.RequestEvent) error {
	sess, ok := SessionFromContext(e.Request.Context())
	if !ok {
		return e.Redirect(http.StatusSeeOther, "/login")
	}
	rows, err := h.projectRows(e, sess.AccountID)
	if err != nil {
		return h.internalError(e, err)
	}
	return h.renderProjects(e, http.StatusOK, projectsView{Rows: rows}, false)
}

func (h *Handler) handleProjectCreate(e *core.RequestEvent) error {
	sess, ok := SessionFromContext(e.Request.Context())
	if !ok {
		return e.Redirect(http.StatusSeeOther, "/login")
	}
	if err := e.Request.ParseForm(); err != nil {
		return h.internalError(e, err)
	}
	in := projectInputFromForm(e)
	tr := h.projectTranslator(e)

	created, err := h.ledgerService(e.App).CreateProject(e.Request.Context(), sess.AccountID, in)
	if err == nil {
		if !isHTMX(e.Request) {
			return e.Redirect(http.StatusSeeOther, "/projects")
		}
		rows, rowsErr := h.projectRows(e, sess.AccountID)
		if rowsErr != nil {
			return h.internalError(e, rowsErr)
		}
		return h.renderProjects(e, http.StatusOK, projectsView{
			Rows:    rows,
			Status:  tr.T("projects.added_status", "name", created.Name),
			AddForm: projectFormView{Focus: true},
		}, true)
	}

	var ve *ledger.ValidationError
	if !errors.As(err, &ve) {
		return h.internalError(e, err)
	}
	rows, rowsErr := h.projectRows(e, sess.AccountID)
	if rowsErr != nil {
		return h.internalError(e, rowsErr)
	}
	return h.renderProjects(e, http.StatusUnprocessableEntity, projectsView{
		Rows: rows,
		AddForm: projectFormView{
			Values:    in,
			Errors:    mapProjectValidationErrors(tr, ve),
			HasErrors: true,
			Focus:     true,
		},
	}, true)
}

func (h *Handler) handleProjectEditGet(e *core.RequestEvent) error {
	sess, ok := SessionFromContext(e.Request.Context())
	if !ok {
		return e.Redirect(http.StatusSeeOther, "/login")
	}
	id := e.Request.PathValue("id")
	if e.Request.URL.Query().Get("return") == "detail" {
		detail, proj, err := h.loadProjectDetail(e, sess.AccountID, id)
		if err != nil {
			if errors.Is(err, ledger.ErrNotFound) {
				return h.projectNotFound(e)
			}
			return h.internalError(e, err)
		}
		detail.Editing = true
		detail.EditForm = projectEditFormForProject(proj)
		return h.renderProjectDetail(e, http.StatusOK, detail)
	}

	proj, err := h.ledgerService(e.App).GetProject(e.Request.Context(), sess.AccountID, id)
	if err != nil {
		if errors.Is(err, ledger.ErrNotFound) {
			return h.projectNotFound(e)
		}
		return h.internalError(e, err)
	}
	rows, err := h.projectRows(e, sess.AccountID)
	if err != nil {
		return h.internalError(e, err)
	}
	row := findProjectRow(rows, id)
	if row == nil {
		return h.projectNotFound(e)
	}
	row.Editing = true
	row.EditForm = projectEditFormForProject(proj)
	if isHTMX(e.Request) {
		return h.renderer.renderPartial(e, http.StatusOK, "project_row", *row)
	}
	return h.renderProjects(e, http.StatusOK, projectsView{Rows: rows}, false)
}

func (h *Handler) handleProjectUpdate(e *core.RequestEvent) error {
	sess, ok := SessionFromContext(e.Request.Context())
	if !ok {
		return e.Redirect(http.StatusSeeOther, "/login")
	}
	if err := e.Request.ParseForm(); err != nil {
		return h.internalError(e, err)
	}
	id := e.Request.PathValue("id")
	in := projectInputFromForm(e)
	fromDetail := e.Request.FormValue("return") == "detail"
	tr := h.projectTranslator(e)

	updated, err := h.ledgerService(e.App).UpdateProject(e.Request.Context(), sess.AccountID, id, in)
	if err == nil {
		if fromDetail {
			if !isHTMX(e.Request) {
				return e.Redirect(http.StatusSeeOther, "/projects/"+id)
			}
			detail, _, loadErr := h.loadProjectDetail(e, sess.AccountID, id)
			if loadErr != nil {
				if errors.Is(loadErr, ledger.ErrNotFound) {
					return h.projectNotFound(e)
				}
				return h.internalError(e, loadErr)
			}
			detail.Focus = projectFocusEdit
			detail.Status = tr.T("projects.updated_status", "name", updated.Name)
			detail.IncludeTitle = true
			return h.renderProjectDetail(e, http.StatusOK, detail)
		}
		if !isHTMX(e.Request) {
			return e.Redirect(http.StatusSeeOther, "/projects")
		}
		rows, rowsErr := h.projectRows(e, sess.AccountID)
		if rowsErr != nil {
			return h.internalError(e, rowsErr)
		}
		if row := findProjectRow(rows, id); row != nil {
			row.Focus = projectFocusEdit
		}
		return h.renderProjects(e, http.StatusOK, projectsView{
			Rows:   rows,
			Status: tr.T("projects.updated_status", "name", updated.Name),
		}, false)
	}
	if errors.Is(err, ledger.ErrNotFound) {
		return h.projectNotFound(e)
	}
	var ve *ledger.ValidationError
	if !errors.As(err, &ve) {
		return h.internalError(e, err)
	}
	if fromDetail {
		detail, _, loadErr := h.loadProjectDetail(e, sess.AccountID, id)
		if loadErr != nil {
			if errors.Is(loadErr, ledger.ErrNotFound) {
				return h.projectNotFound(e)
			}
			return h.internalError(e, loadErr)
		}
		detail.Editing = true
		detail.EditForm = projectFormView{
			Values:    in,
			Errors:    mapProjectValidationErrors(tr, ve),
			HasErrors: true,
			Focus:     true,
		}
		return h.renderProjectDetail(e, http.StatusUnprocessableEntity, detail)
	}
	rows, rowsErr := h.projectRows(e, sess.AccountID)
	if rowsErr != nil {
		return h.internalError(e, rowsErr)
	}
	row := findProjectRow(rows, id)
	if row == nil {
		return h.projectNotFound(e)
	}
	row.Editing = true
	row.EditForm = projectFormView{
		Values:    in,
		Errors:    mapProjectValidationErrors(tr, ve),
		HasErrors: true,
		Focus:     true,
	}
	return h.renderProjects(e, http.StatusUnprocessableEntity, projectsView{Rows: rows}, false)
}

func (h *Handler) handleProjectClose(e *core.RequestEvent) error {
	return h.projectSetClosed(e, true)
}

func (h *Handler) handleProjectReopen(e *core.RequestEvent) error {
	return h.projectSetClosed(e, false)
}

func (h *Handler) projectSetClosed(e *core.RequestEvent, closeProject bool) error {
	sess, ok := SessionFromContext(e.Request.Context())
	if !ok {
		return e.Redirect(http.StatusSeeOther, "/login")
	}
	id := e.Request.PathValue("id")
	fromDetail := e.Request.FormValue("return") == "detail"
	svc := h.ledgerService(e.App)
	ctx := e.Request.Context()
	tr := h.projectTranslator(e)

	var (
		proj      ledger.Project
		err       error
		statusKey = "projects.reopened_status"
		focus     = projectFocusClose
	)
	if closeProject {
		proj, err = svc.CloseProject(ctx, sess.AccountID, id)
		statusKey, focus = "projects.closed_status", projectFocusReopen
	} else {
		proj, err = svc.ReopenProject(ctx, sess.AccountID, id)
	}
	if err != nil {
		if errors.Is(err, ledger.ErrNotFound) {
			return h.projectNotFound(e)
		}
		return h.internalError(e, err)
	}
	if fromDetail {
		if !isHTMX(e.Request) {
			return e.Redirect(http.StatusSeeOther, "/projects/"+id)
		}
		detail, _, loadErr := h.loadProjectDetail(e, sess.AccountID, id)
		if loadErr != nil {
			if errors.Is(loadErr, ledger.ErrNotFound) {
				return h.projectNotFound(e)
			}
			return h.internalError(e, loadErr)
		}
		detail.Focus = focus
		detail.Status = tr.T(statusKey, "name", proj.Name)
		return h.renderProjectDetail(e, http.StatusOK, detail)
	}
	if !isHTMX(e.Request) {
		return e.Redirect(http.StatusSeeOther, "/projects")
	}
	rows, rowsErr := h.projectRows(e, sess.AccountID)
	if rowsErr != nil {
		return h.internalError(e, rowsErr)
	}
	if row := findProjectRow(rows, id); row != nil {
		row.Focus = focus
	}
	return h.renderProjects(e, http.StatusOK, projectsView{
		Rows:   rows,
		Status: tr.T(statusKey, "name", proj.Name),
	}, false)
}

func (h *Handler) handleProjectDelete(e *core.RequestEvent) error {
	sess, ok := SessionFromContext(e.Request.Context())
	if !ok {
		return e.Redirect(http.StatusSeeOther, "/login")
	}
	id := e.Request.PathValue("id")
	fromDetail := e.Request.FormValue("return") == "detail"
	tr := h.projectTranslator(e)

	deleted, err := h.ledgerService(e.App).DeleteProject(e.Request.Context(), sess.AccountID, id)
	if err == nil {
		if fromDetail {
			if !isHTMX(e.Request) {
				return e.Redirect(http.StatusSeeOther, "/projects")
			}
			e.Response.Header().Set("HX-Redirect", "/projects")
			return e.String(http.StatusOK, "")
		}
		if !isHTMX(e.Request) {
			return e.Redirect(http.StatusSeeOther, "/projects")
		}
		rows, rowsErr := h.projectRows(e, sess.AccountID)
		if rowsErr != nil {
			return h.internalError(e, rowsErr)
		}
		return h.renderProjects(e, http.StatusOK, projectsView{
			Rows:   rows,
			Status: tr.T("projects.deleted_status", "name", deleted.Name),
		}, false)
	}
	if errors.Is(err, ledger.ErrNotFound) {
		return h.projectNotFound(e)
	}
	if errors.Is(err, ledger.ErrProjectInUse) {
		if fromDetail {
			detail, _, loadErr := h.loadProjectDetail(e, sess.AccountID, id)
			if loadErr != nil {
				if errors.Is(loadErr, ledger.ErrNotFound) {
					return h.projectNotFound(e)
				}
				return h.internalError(e, loadErr)
			}
			detail.InUseRefused = true
			if !detail.Project.Closed {
				detail.Focus = projectFocusClose
			}
			detail.Status = tr.T("error.project.in_use", "name", detail.Project.Name)
			detail.StatusError = true
			return h.renderProjectDetail(e, http.StatusUnprocessableEntity, detail)
		}
		rows, rowsErr := h.projectRows(e, sess.AccountID)
		if rowsErr != nil {
			return h.internalError(e, rowsErr)
		}
		name := ""
		if row := findProjectRow(rows, id); row != nil {
			name = row.Name
			row.InUseRefused = true
			if !row.Closed {
				row.Focus = projectFocusClose
			}
		}
		return h.renderProjects(e, http.StatusUnprocessableEntity, projectsView{
			Rows:        rows,
			Status:      tr.T("error.project.in_use", "name", name),
			StatusError: true,
		}, false)
	}
	return h.internalError(e, err)
}
