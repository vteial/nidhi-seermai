package ui

import (
	"net/http"
	"strings"
	"unicode/utf8"

	"github.com/pocketbase/pocketbase/core"
	"github.com/vteial/nidhi-seermai/internal/i18n"
)

const maxUserNameLength = 60

type settingsNameView struct {
	Value string
	Error string
	Saved bool
}

// normaliseUserName trims outer whitespace and collapses every whitespace run
// (spaces, tabs, line breaks) into a single space.
func normaliseUserName(raw string) string {
	return strings.Join(strings.Fields(raw), " ")
}

// handleNamePost updates or clears the signed-in user's own display name.
// It always reads the user id from the authenticated session, never from the
// request, and leaves email, password, account, and tokenKey unchanged.
func (h *Handler) handleNamePost(e *core.RequestEvent) error {
	sess, ok := SessionFromContext(e.Request.Context())
	if !ok || sess.User == nil {
		return e.Redirect(http.StatusSeeOther, "/login")
	}
	if err := e.Request.ParseForm(); err != nil {
		return h.internalError(e, err)
	}

	raw := e.Request.PostFormValue("name")
	name := normaliseUserName(raw)
	if utf8.RuneCountInString(name) > maxUserNameLength {
		tr := h.bundle.Translator(i18n.LangFromRequest(e.Request))
		return h.renderSettings(e, http.StatusUnprocessableEntity, sess.AccountID, settingsNameView{
			Value: raw,
			Error: tr.T("error.user_name.too_long", "max", maxUserNameLength),
		}, settingsPasswordView{})
	}

	rec, err := e.App.FindRecordById("users", sess.User.Id)
	if err != nil {
		return h.internalError(e, err)
	}
	rec.Set("name", name)
	if err := e.App.Save(rec); err != nil {
		return h.internalError(e, err)
	}
	return e.Redirect(http.StatusSeeOther, "/settings?saved=name")
}
