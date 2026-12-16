package ui

import (
	"errors"
	"net/http"
	"strings"

	"github.com/pocketbase/pocketbase/core"
	"github.com/vteial/nidhi-seermai/internal/i18n"
	"github.com/vteial/nidhi-seermai/internal/ledger"
	"github.com/vteial/nidhi-seermai/internal/money"
)

// Focus targets inside a category row, set on the element that should take
// focus after an htmx swap (UI-DESIGN section 7).
const (
	catFocusEdit    = "edit"
	catFocusRestore = "restore"
)

type categoryRowView struct {
	ID        string
	Name      string
	Archived  bool
	Protected bool
	// BudgetMinor is the monthly budget in paise (0 means none);
	// BudgetFormatted is it for display ("" when none).
	BudgetMinor     int64
	BudgetFormatted string
	// Editing shows the inline edit form instead of the buttons. The protected
	// "Other" category edits its budget only.
	Editing     bool
	EditName    string
	EditBudget  string
	NameError   string // already translated; empty when none
	BudgetError string // already translated; empty when none
	// Focus names the one button that takes focus after a swap ("" for none).
	Focus string
}

type categoriesView struct {
	Rows []categoryRowView
	// Add form state. The errors are already translated; FocusAdd puts the
	// page's single autofocus on the add field (the budget field when only
	// the budget is wrong).
	AddValue       string
	AddBudget      string
	AddError       string
	AddBudgetError string
	FocusAdd       bool
	// Statuses are the already translated messages shown in the role="status"
	// region, one paragraph each.
	Statuses []string
	// Fragment marks an htmx response: the status region and, when IncludeAdd
	// is set, the add form are sent out of band next to the list.
	Fragment   bool
	IncludeAdd bool
}

// FocusAddBudget reports whether the add form's autofocus belongs on the
// budget field: its error is the only one.
func (v categoriesView) FocusAddBudget() bool {
	return v.FocusAdd && v.AddBudgetError != "" && v.AddError == ""
}

// FocusAddName reports whether the add form's autofocus belongs on the name field.
func (v categoriesView) FocusAddName() bool {
	return v.FocusAdd && !v.FocusAddBudget()
}

func (h *Handler) categoryTranslator(e *core.RequestEvent) *i18n.Translator {
	return h.bundle.Translator(i18n.LangFromRequest(e.Request))
}

// categoryRows loads every category of the account as row views.
func (h *Handler) categoryRows(e *core.RequestEvent, accountID string) ([]categoryRowView, error) {
	cats, err := h.ledgerService(e.App).ListAllCategories(e.Request.Context(), accountID)
	if err != nil {
		return nil, err
	}
	rows := make([]categoryRowView, len(cats))
	for i, c := range cats {
		rows[i] = categoryRowView{ID: c.ID, Name: c.Name, Archived: c.Archived, Protected: c.Protected(), BudgetMinor: c.MonthlyBudgetMinor}
		if c.MonthlyBudgetMinor > 0 {
			rows[i].BudgetFormatted = money.Format(c.MonthlyBudgetMinor, money.List)
		}
	}
	return rows, nil
}

func findCategoryRow(rows []categoryRowView, id string) *categoryRowView {
	for i := range rows {
		if rows[i].ID == id {
			return &rows[i]
		}
	}
	return nil
}

// categoryNameError returns the translated text for a name validation error.
func categoryNameError(tr *i18n.Translator, err error) (string, bool) {
	switch {
	case errors.Is(err, ledger.ErrCategoryNameRequired):
		return tr.T("error.category_name.required"), true
	case errors.Is(err, ledger.ErrCategoryNameTooLong):
		return tr.T("error.category_name.too_long", "max", ledger.MaxCategoryNameLength), true
	case errors.Is(err, ledger.ErrCategoryNameDuplicate):
		return tr.T("error.category_name.duplicate"), true
	}
	return "", false
}

// categoryBudgetError returns the translated text when err is a budget
// validation error.
func categoryBudgetError(tr *i18n.Translator, err error) (string, bool) {
	var ve *ledger.ValidationError
	if errors.As(err, &ve) {
		if _, ok := ve.HasField("budget"); ok {
			return tr.T("error.category.budget_invalid"), true
		}
	}
	return "", false
}

// renderCategories answers an htmx request with the list fragment (plus the
// out-of-band status and, optionally, add form) and any other request with the
// full page.
func (h *Handler) renderCategories(e *core.RequestEvent, status int, view categoriesView, includeAdd bool) error {
	if isHTMX(e.Request) {
		view.Fragment = true
		view.IncludeAdd = includeAdd
		return h.renderer.renderPartial(e, status, "categories_response", view)
	}
	return h.renderer.render(e, status, "categories", pageData{
		TitleKey:   "categories.title",
		ShowNav:    true,
		ActiveNav:  "categories",
		Categories: view,
	})
}

func (h *Handler) categoryNotFound(e *core.RequestEvent) error {
	return e.String(http.StatusNotFound, h.categoryTranslator(e).T("error.category.not_found"))
}

func (h *Handler) handleCategoriesGet(e *core.RequestEvent) error {
	sess, ok := SessionFromContext(e.Request.Context())
	if !ok {
		return e.Redirect(http.StatusSeeOther, "/login")
	}
	rows, err := h.categoryRows(e, sess.AccountID)
	if err != nil {
		return h.internalError(e, err)
	}
	return h.renderCategories(e, http.StatusOK, categoriesView{Rows: rows}, false)
}

func (h *Handler) handleCategoryCreate(e *core.RequestEvent) error {
	sess, ok := SessionFromContext(e.Request.Context())
	if !ok {
		return e.Redirect(http.StatusSeeOther, "/login")
	}
	if err := e.Request.ParseForm(); err != nil {
		return h.internalError(e, err)
	}
	name := e.Request.FormValue("name")
	budget := e.Request.FormValue("budget")
	tr := h.categoryTranslator(e)
	cat, err := h.ledgerService(e.App).CreateCategoryWithBudget(e.Request.Context(), sess.AccountID, name, budget)
	if err == nil {
		if !isHTMX(e.Request) {
			return e.Redirect(http.StatusSeeOther, "/categories")
		}
		rows, err := h.categoryRows(e, sess.AccountID)
		if err != nil {
			return h.internalError(e, err)
		}
		return h.renderCategories(e, http.StatusOK, categoriesView{
			Rows:     rows,
			Statuses: []string{tr.T("categories.added_status", "name", cat.Name)},
			FocusAdd: true,
		}, true)
	}
	view := categoriesView{AddValue: name, AddBudget: budget, FocusAdd: true}
	if text, ok := categoryBudgetError(tr, err); ok {
		view.AddBudgetError = text
	} else if text, ok := categoryNameError(tr, err); ok {
		view.AddError = text
		// The service reports the name first; show the budget's state too.
		if _, berr := ledger.ParseCategoryBudget(budget); berr != nil {
			view.AddBudgetError = tr.T("error.category.budget_invalid")
		}
	} else {
		return h.internalError(e, err)
	}
	rows, err := h.categoryRows(e, sess.AccountID)
	if err != nil {
		return h.internalError(e, err)
	}
	view.Rows = rows
	return h.renderCategories(e, http.StatusUnprocessableEntity, view, true)
}

// handleCategoryRenameGet shows the inline edit form (name and budget): a
// single row for htmx, the whole page with that row open otherwise. The route
// keeps its old name.
func (h *Handler) handleCategoryRenameGet(e *core.RequestEvent) error {
	sess, ok := SessionFromContext(e.Request.Context())
	if !ok {
		return e.Redirect(http.StatusSeeOther, "/login")
	}
	id := e.Request.PathValue("id")
	rows, err := h.categoryRows(e, sess.AccountID)
	if err != nil {
		return h.internalError(e, err)
	}
	row := findCategoryRow(rows, id)
	if row == nil {
		return h.categoryNotFound(e)
	}
	if row.Archived {
		tr := h.categoryTranslator(e)
		return e.String(http.StatusUnprocessableEntity, tr.T("error.category.archived"))
	}
	row.Editing = true
	row.EditName = row.Name
	if row.BudgetMinor > 0 {
		row.EditBudget = money.FormValue(row.BudgetMinor)
	}
	if isHTMX(e.Request) {
		return h.renderer.renderPartial(e, http.StatusOK, "category_row", *row)
	}
	return h.renderCategories(e, http.StatusOK, categoriesView{Rows: rows}, false)
}

// handleCategoryRename saves the inline edit form: a rename when the name
// changed, then a budget set or clear when the budget changed. The route keeps
// its old name. A form without a "budget" field leaves the budget alone.
func (h *Handler) handleCategoryRename(e *core.RequestEvent) error {
	sess, ok := SessionFromContext(e.Request.Context())
	if !ok {
		return e.Redirect(http.StatusSeeOther, "/login")
	}
	if err := e.Request.ParseForm(); err != nil {
		return h.internalError(e, err)
	}
	id := e.Request.PathValue("id")
	name := e.Request.FormValue("name")
	_, hasBudget := e.Request.PostForm["budget"]
	budget := e.Request.PostForm.Get("budget")
	tr := h.categoryTranslator(e)
	svc := h.ledgerService(e.App)
	ctx := e.Request.Context()

	rows, err := h.categoryRows(e, sess.AccountID)
	if err != nil {
		return h.internalError(e, err)
	}
	row := findCategoryRow(rows, id)
	if row == nil {
		return h.categoryNotFound(e)
	}
	if row.Archived {
		return h.renderCategories(e, http.StatusUnprocessableEntity, categoriesView{
			Rows:     rows,
			Statuses: []string{tr.T("error.category.archived")},
		}, false)
	}
	// reopen shows the edit row again with the typed values and the errors.
	reopen := func(nameErr, budgetErr string) error {
		row.Editing = true
		row.EditName = name
		if row.Protected {
			row.EditName = row.Name
		}
		row.EditBudget = budget
		row.NameError = nameErr
		row.BudgetError = budgetErr
		return h.renderCategories(e, http.StatusUnprocessableEntity, categoriesView{Rows: rows}, false)
	}

	// Validate the budget before anything is written, so a bad budget never
	// leaves a half-saved edit behind.
	newBudget := row.BudgetMinor
	if hasBudget {
		newBudget, err = ledger.ParseCategoryBudget(budget)
		if err != nil {
			if text, ok := categoryBudgetError(tr, err); ok {
				return reopen("", text)
			}
			return h.internalError(e, err)
		}
	}

	var statuses []string
	if !row.Protected && strings.TrimSpace(name) != row.Name {
		res, err := svc.RenameCategory(ctx, sess.AccountID, id, name)
		if err != nil {
			if errors.Is(err, ledger.ErrNotFound) {
				return h.categoryNotFound(e)
			}
			if text, ok := categoryNameError(tr, err); ok {
				return reopen(text, "")
			}
			return h.internalError(e, err)
		}
		if res.PreviousName != res.Category.Name {
			statuses = append(statuses, tr.T("categories.renamed_status", "old", res.PreviousName, "new", res.Category.Name))
		}
	}
	if newBudget != row.BudgetMinor {
		cat, err := svc.SetCategoryBudget(ctx, sess.AccountID, id, budget)
		if err != nil {
			if errors.Is(err, ledger.ErrNotFound) {
				return h.categoryNotFound(e)
			}
			return h.internalError(e, err)
		}
		if newBudget > 0 {
			statuses = append(statuses, tr.T("categories.budget_saved_status", "name", cat.Name, "amount", money.Format(newBudget, money.List)))
		} else {
			statuses = append(statuses, tr.T("categories.budget_cleared_status", "name", cat.Name))
		}
	}

	if !isHTMX(e.Request) {
		return e.Redirect(http.StatusSeeOther, "/categories")
	}
	rows, err = h.categoryRows(e, sess.AccountID)
	if err != nil {
		return h.internalError(e, err)
	}
	if r := findCategoryRow(rows, id); r != nil {
		r.Focus = catFocusEdit
	}
	return h.renderCategories(e, http.StatusOK, categoriesView{Rows: rows, Statuses: statuses}, false)
}

func (h *Handler) handleCategoryArchive(e *core.RequestEvent) error {
	return h.categorySetArchived(e, true)
}

func (h *Handler) handleCategoryRestore(e *core.RequestEvent) error {
	return h.categorySetArchived(e, false)
}

func (h *Handler) categorySetArchived(e *core.RequestEvent, archive bool) error {
	sess, ok := SessionFromContext(e.Request.Context())
	if !ok {
		return e.Redirect(http.StatusSeeOther, "/login")
	}
	id := e.Request.PathValue("id")
	svc := h.ledgerService(e.App)
	ctx := e.Request.Context()
	tr := h.categoryTranslator(e)

	var (
		cat      ledger.Category
		err      error
		statusID = "categories.unarchived_status"
		focus    = catFocusEdit
	)
	if archive {
		cat, err = svc.ArchiveCategory(ctx, sess.AccountID, id)
		statusID, focus = "categories.archived_status", catFocusRestore
	} else {
		cat, err = svc.RestoreCategory(ctx, sess.AccountID, id)
	}
	if err != nil {
		return h.categoryActionError(e, sess.AccountID, id, err)
	}
	if !isHTMX(e.Request) {
		return e.Redirect(http.StatusSeeOther, "/categories")
	}
	rows, err := h.categoryRows(e, sess.AccountID)
	if err != nil {
		return h.internalError(e, err)
	}
	if row := findCategoryRow(rows, id); row != nil {
		row.Focus = focus
	}
	return h.renderCategories(e, http.StatusOK, categoriesView{
		Rows:     rows,
		Statuses: []string{tr.T(statusID, "name", cat.Name)},
	}, false)
}

// categoryActionError answers a failed archive or restore. A protected
// category is reported in the status region; an unknown id is a 404.
func (h *Handler) categoryActionError(e *core.RequestEvent, accountID, id string, err error) error {
	tr := h.categoryTranslator(e)
	if errors.Is(err, ledger.ErrNotFound) {
		return h.categoryNotFound(e)
	}
	rows, rowsErr := h.categoryRows(e, accountID)
	if rowsErr != nil {
		return h.internalError(e, rowsErr)
	}
	if errors.Is(err, ledger.ErrCategoryProtected) {
		protectedName := ""
		if row := findCategoryRow(rows, id); row != nil {
			protectedName = row.Name
		}
		return h.renderCategories(e, http.StatusUnprocessableEntity, categoriesView{
			Rows:     rows,
			Statuses: []string{tr.T("error.category.protected", "name", protectedName)},
		}, false)
	}
	return h.internalError(e, err)
}
