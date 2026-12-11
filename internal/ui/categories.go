package ui

import (
	"errors"
	"net/http"

	"github.com/pocketbase/pocketbase/core"
	"github.com/vteial/nidhi-seermai/internal/i18n"
	"github.com/vteial/nidhi-seermai/internal/ledger"
)

// Focus targets inside a category row, set on the element that should take
// focus after an htmx swap (UI-DESIGN section 7).
const (
	catFocusRename  = "rename"
	catFocusRestore = "restore"
)

type categoryRowView struct {
	ID        string
	Name      string
	Archived  bool
	Protected bool

	// Renaming shows the inline rename form instead of the buttons.
	Renaming    bool
	RenameValue string
	RenameError string // already translated; empty when none

	// Focus names the one button that takes focus after a swap ("" for none).
	Focus string
}

type categoriesView struct {
	Rows []categoryRowView

	// Add form state. AddError is already translated; FocusAdd puts the page's
	// single autofocus on the add field.
	AddValue string
	AddError string
	FocusAdd bool

	// Status is the already translated message shown in the role="status" region.
	Status string

	// Fragment marks an htmx response: the status region and, when IncludeAdd
	// is set, the add form are sent out of band next to the list.
	Fragment   bool
	IncludeAdd bool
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
		rows[i] = categoryRowView{ID: c.ID, Name: c.Name, Archived: c.Archived, Protected: c.Protected()}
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
	tr := h.categoryTranslator(e)

	cat, err := h.ledgerService(e.App).CreateCategory(e.Request.Context(), sess.AccountID, name)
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
			Status:   tr.T("categories.added_status", "name", cat.Name),
			FocusAdd: true,
		}, true)
	}

	text, ok := categoryNameError(tr, err)
	if !ok {
		return h.internalError(e, err)
	}
	rows, err := h.categoryRows(e, sess.AccountID)
	if err != nil {
		return h.internalError(e, err)
	}
	return h.renderCategories(e, http.StatusUnprocessableEntity, categoriesView{
		Rows:     rows,
		AddValue: name,
		AddError: text,
		FocusAdd: true,
	}, true)
}

// handleCategoryRenameGet shows the inline rename form: a single row for htmx,
// the whole page with that row open otherwise.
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
	if row.Protected {
		tr := h.categoryTranslator(e)
		return e.String(http.StatusForbidden, tr.T("error.category.protected", "name", row.Name))
	}
	row.Renaming = true
	row.RenameValue = row.Name
	if isHTMX(e.Request) {
		return h.renderer.renderPartial(e, http.StatusOK, "category_row", *row)
	}
	return h.renderCategories(e, http.StatusOK, categoriesView{Rows: rows}, false)
}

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
	tr := h.categoryTranslator(e)

	res, err := h.ledgerService(e.App).RenameCategory(e.Request.Context(), sess.AccountID, id, name)
	if err == nil {
		if !isHTMX(e.Request) {
			return e.Redirect(http.StatusSeeOther, "/categories")
		}
		rows, err := h.categoryRows(e, sess.AccountID)
		if err != nil {
			return h.internalError(e, err)
		}
		if row := findCategoryRow(rows, id); row != nil {
			row.Focus = catFocusRename
		}
		return h.renderCategories(e, http.StatusOK, categoriesView{
			Rows:   rows,
			Status: tr.T("categories.renamed_status", "old", res.PreviousName, "new", res.Category.Name),
		}, false)
	}
	return h.categoryActionError(e, sess.AccountID, id, name, err)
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
		focus    = catFocusRename
	)
	if archive {
		cat, err = svc.ArchiveCategory(ctx, sess.AccountID, id)
		statusID, focus = "categories.archived_status", catFocusRestore
	} else {
		cat, err = svc.RestoreCategory(ctx, sess.AccountID, id)
	}
	if err != nil {
		return h.categoryActionError(e, sess.AccountID, id, "", err)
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
		Rows:   rows,
		Status: tr.T(statusID, "name", cat.Name),
	}, false)
}

// categoryActionError answers a failed rename, archive or restore. A name
// error reopens the rename form with the text beside the field; a protected
// category is reported in the status region; an unknown id is a 404.
func (h *Handler) categoryActionError(e *core.RequestEvent, accountID, id, name string, err error) error {
	tr := h.categoryTranslator(e)
	if errors.Is(err, ledger.ErrNotFound) {
		return h.categoryNotFound(e)
	}
	rows, rowsErr := h.categoryRows(e, accountID)
	if rowsErr != nil {
		return h.internalError(e, rowsErr)
	}
	row := findCategoryRow(rows, id)

	if errors.Is(err, ledger.ErrCategoryProtected) {
		protectedName := ""
		if row != nil {
			protectedName = row.Name
		}
		return h.renderCategories(e, http.StatusUnprocessableEntity, categoriesView{
			Rows:   rows,
			Status: tr.T("error.category.protected", "name", protectedName),
		}, false)
	}
	if text, ok := categoryNameError(tr, err); ok && row != nil {
		row.Renaming = true
		row.RenameValue = name
		row.RenameError = text
		return h.renderCategories(e, http.StatusUnprocessableEntity, categoriesView{Rows: rows}, false)
	}
	return h.internalError(e, err)
}
