package ui

import (
	"context"
	"errors"
	"net/http"
	"strings"

	"github.com/pocketbase/pocketbase/core"
	"github.com/vteial/nidhi-seermai/internal/i18n"
	"github.com/vteial/nidhi-seermai/internal/ledger"
)

// Focus target inside a tag row, set on the button that should take focus after
// an htmx swap (UI-DESIGN section 7).
const tagFocusRename = "rename"

type tagRowView struct {
	ID        string
	Name      string
	Count     int
	BillCount int

	// Renaming shows the inline rename form instead of the action buttons.
	Renaming    bool
	RenameValue string
	RenameError string // already translated; empty when none

	// Focus names the button that takes focus after a swap ("" for none).
	Focus string
}

type tagsView struct {
	Rows []tagRowView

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

// parseTagsInput splits comma-separated tag names, trims whitespace, and drops empties.
func parseTagsInput(raw string) []string {
	if strings.TrimSpace(raw) == "" {
		return nil
	}
	parts := strings.Split(raw, ",")
	var out []string
	for _, p := range parts {
		if trimmed := strings.TrimSpace(p); trimmed != "" {
			out = append(out, trimmed)
		}
	}
	return out
}

func formatTagsInput(tags []ledger.Tag) string {
	names, joined := tagNamesFromEntry(tags)
	if len(names) == 0 {
		return ""
	}
	return joined
}

func tagNamesFromEntry(tags []ledger.Tag) ([]string, string) {
	if len(tags) == 0 {
		return nil, ""
	}
	names := make([]string, len(tags))
	for i, t := range tags {
		names[i] = t.Name
	}
	return names, strings.Join(names, ", ")
}

func (h *Handler) tagSuggestions(ctx context.Context, svc *ledger.Service, accountID string) ([]string, error) {
	tags, err := svc.ListTags(ctx, accountID)
	if err != nil {
		return nil, err
	}
	if len(tags) == 0 {
		return nil, nil
	}
	names := make([]string, len(tags))
	for i, t := range tags {
		names[i] = t.Name
	}
	return names, nil
}

func (h *Handler) tagTranslator(e *core.RequestEvent) *i18n.Translator {
	return h.bundle.Translator(i18n.LangFromRequest(e.Request))
}

func (h *Handler) tagRows(e *core.RequestEvent, accountID string) ([]tagRowView, error) {
	tags, err := h.ledgerService(e.App).ListTags(e.Request.Context(), accountID)
	if err != nil {
		return nil, err
	}
	rows := make([]tagRowView, len(tags))
	for i, t := range tags {
		rows[i] = tagRowView{
			ID:        t.ID,
			Name:      t.Name,
			Count:     t.Count,
			BillCount: t.BillCount,
		}
	}
	return rows, nil
}

func findTagRow(rows []tagRowView, id string) *tagRowView {
	for i := range rows {
		if rows[i].ID == id {
			return &rows[i]
		}
	}
	return nil
}

// tagNameError returns the translated text for a tag name validation error.
func tagNameError(tr *i18n.Translator, err error) (string, bool) {
	switch {
	case errors.Is(err, ledger.ErrTagNameRequired):
		return tr.T("error.tag.required"), true
	case errors.Is(err, ledger.ErrTagNameTooLong):
		return tr.T("error.tag.too_long", "max", ledger.MaxTagNameLength), true
	case errors.Is(err, ledger.ErrTagNameInvalid):
		return tr.T("error.tag.invalid_char"), true
	case errors.Is(err, ledger.ErrTagNameDuplicate):
		return tr.T("error.tag.duplicate"), true
	}
	return "", false
}

func (h *Handler) tagNotFound(e *core.RequestEvent) error {
	return h.notFound(e)
}

func (h *Handler) renderTags(e *core.RequestEvent, status int, view tagsView, includeAdd bool) error {
	if isHTMX(e.Request) {
		view.Fragment = true
		view.IncludeAdd = includeAdd
		return h.renderer.renderPartial(e, status, "tags_response", view)
	}
	return h.renderer.render(e, status, "tags", pageData{
		TitleKey:  "tags.title",
		ShowNav:   true,
		ActiveNav: "tags",
		Tags:      view,
	})
}

func (h *Handler) handleTagsGet(e *core.RequestEvent) error {
	sess, ok := SessionFromContext(e.Request.Context())
	if !ok {
		return e.Redirect(http.StatusSeeOther, "/login")
	}
	rows, err := h.tagRows(e, sess.AccountID)
	if err != nil {
		return h.internalError(e, err)
	}
	return h.renderTags(e, http.StatusOK, tagsView{Rows: rows}, false)
}

func (h *Handler) handleTagCreate(e *core.RequestEvent) error {
	sess, ok := SessionFromContext(e.Request.Context())
	if !ok {
		return e.Redirect(http.StatusSeeOther, "/login")
	}
	if err := e.Request.ParseForm(); err != nil {
		return h.internalError(e, err)
	}
	name := e.Request.FormValue("name")
	tr := h.tagTranslator(e)

	tag, err := h.ledgerService(e.App).CreateTag(e.Request.Context(), sess.AccountID, name)
	if err == nil {
		if !isHTMX(e.Request) {
			return e.Redirect(http.StatusSeeOther, "/tags")
		}
		rows, err := h.tagRows(e, sess.AccountID)
		if err != nil {
			return h.internalError(e, err)
		}
		return h.renderTags(e, http.StatusOK, tagsView{
			Rows:     rows,
			Status:   tr.T("tags.added_status", "name", tag.Name),
			FocusAdd: true,
		}, true)
	}

	text, ok := tagNameError(tr, err)
	if !ok {
		return h.internalError(e, err)
	}
	rows, rowsErr := h.tagRows(e, sess.AccountID)
	if rowsErr != nil {
		return h.internalError(e, rowsErr)
	}
	return h.renderTags(e, http.StatusUnprocessableEntity, tagsView{
		Rows:     rows,
		AddValue: name,
		AddError: text,
		FocusAdd: true,
	}, true)
}

func (h *Handler) handleTagRenameGet(e *core.RequestEvent) error {
	sess, ok := SessionFromContext(e.Request.Context())
	if !ok {
		return e.Redirect(http.StatusSeeOther, "/login")
	}
	id := e.Request.PathValue("id")
	rows, err := h.tagRows(e, sess.AccountID)
	if err != nil {
		return h.internalError(e, err)
	}
	row := findTagRow(rows, id)
	if row == nil {
		return h.tagNotFound(e)
	}
	row.Renaming = true
	row.RenameValue = row.Name
	if isHTMX(e.Request) {
		return h.renderer.renderPartial(e, http.StatusOK, "tag_row", *row)
	}
	return h.renderTags(e, http.StatusOK, tagsView{Rows: rows}, false)
}

func (h *Handler) handleTagRename(e *core.RequestEvent) error {
	sess, ok := SessionFromContext(e.Request.Context())
	if !ok {
		return e.Redirect(http.StatusSeeOther, "/login")
	}
	if err := e.Request.ParseForm(); err != nil {
		return h.internalError(e, err)
	}
	id := e.Request.PathValue("id")
	name := e.Request.FormValue("name")
	tr := h.tagTranslator(e)

	res, err := h.ledgerService(e.App).RenameTag(e.Request.Context(), sess.AccountID, id, name)
	if err == nil {
		if !isHTMX(e.Request) {
			return e.Redirect(http.StatusSeeOther, "/tags")
		}
		rows, err := h.tagRows(e, sess.AccountID)
		if err != nil {
			return h.internalError(e, err)
		}
		if row := findTagRow(rows, id); row != nil {
			row.Focus = tagFocusRename
		}
		return h.renderTags(e, http.StatusOK, tagsView{
			Rows:   rows,
			Status: tr.T("tags.renamed_status", "old", res.PreviousName, "new", res.Tag.Name),
		}, false)
	}
	if errors.Is(err, ledger.ErrNotFound) {
		return h.tagNotFound(e)
	}
	text, ok := tagNameError(tr, err)
	if !ok {
		return h.internalError(e, err)
	}
	rows, rowsErr := h.tagRows(e, sess.AccountID)
	if rowsErr != nil {
		return h.internalError(e, rowsErr)
	}
	row := findTagRow(rows, id)
	if row == nil {
		return h.tagNotFound(e)
	}
	row.Renaming = true
	row.RenameValue = name
	row.RenameError = text
	return h.renderTags(e, http.StatusUnprocessableEntity, tagsView{Rows: rows}, false)
}

func (h *Handler) handleTagDelete(e *core.RequestEvent) error {
	sess, ok := SessionFromContext(e.Request.Context())
	if !ok {
		return e.Redirect(http.StatusSeeOther, "/login")
	}
	id := e.Request.PathValue("id")
	tr := h.tagTranslator(e)

	deleted, err := h.ledgerService(e.App).DeleteTag(e.Request.Context(), sess.AccountID, id)
	if err != nil {
		if errors.Is(err, ledger.ErrNotFound) {
			return h.tagNotFound(e)
		}
		return h.internalError(e, err)
	}
	if !isHTMX(e.Request) {
		return e.Redirect(http.StatusSeeOther, "/tags")
	}
	rows, err := h.tagRows(e, sess.AccountID)
	if err != nil {
		return h.internalError(e, err)
	}
	return h.renderTags(e, http.StatusOK, tagsView{
		Rows:   rows,
		Status: tr.T("tags.deleted_status", "name", deleted.Name),
	}, false)
}
