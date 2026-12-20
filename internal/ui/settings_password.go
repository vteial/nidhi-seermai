package ui

import (
	"net/http"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/pocketbase/pocketbase/core"
	"github.com/vteial/nidhi-seermai/internal/config"
	"github.com/vteial/nidhi-seermai/internal/i18n"
)

// maxPasswordBytes matches PocketBase v0.40.6 core/field_password.go (max 71 bytes)
// and stays within bcrypt's 72-byte limit.
const maxPasswordBytes = 71

type settingsPasswordView struct {
	CurrentError string
	NewError     string
	ConfirmError string
}

// handlePasswordPost updates the signed-in user's own password.
// It always reads the user id from the authenticated session, never from the
// request, shares h.loginLimiter with sign-in, validates the current password
// first, and ends every older session of that user on success.
func (h *Handler) handlePasswordPost(e *core.RequestEvent) error {
	sess, ok := SessionFromContext(e.Request.Context())
	if !ok || sess.User == nil {
		return e.Redirect(http.StatusSeeOther, "/login")
	}

	tr := h.bundle.Translator(i18n.LangFromRequest(e.Request))
	nameView := settingsNameView{Value: strings.TrimSpace(sess.User.GetString("name"))}

	ip := clientIP(e.Request)
	if allowed, retryAfter := h.loginLimiter.Allow(ip); !allowed {
		secs := retryAfterSeconds(retryAfter)
		e.Response.Header().Set("Retry-After", strconv.Itoa(secs))
		h.logger.Warn("password change rate limited", "ip", ip, "retry_after_sec", secs)
		return h.renderSettings(e, http.StatusTooManyRequests, sess.AccountID, nameView, settingsPasswordView{
			CurrentError: tr.T("login.error_rate_limited", "minutes", retryAfterMinutes(retryAfter)),
		})
	}

	if err := e.Request.ParseForm(); err != nil {
		return h.internalError(e, err)
	}

	rec, err := e.App.FindRecordById("users", sess.User.Id)
	if err != nil {
		return h.internalError(e, err)
	}

	currentPW := e.Request.PostFormValue("current_password")
	newPW := e.Request.PostFormValue("new_password")
	confirmPW := e.Request.PostFormValue("confirm_password")

	if currentPW == "" || !rec.ValidatePassword(currentPW) {
		h.loginLimiter.RecordFailure(ip)
		return h.renderSettings(e, http.StatusUnprocessableEntity, sess.AccountID, nameView, settingsPasswordView{
			CurrentError: tr.T("error.password.current_wrong"),
		})
	}

	if utf8.RuneCountInString(newPW) < config.MinPasswordLength {
		return h.renderSettings(e, http.StatusUnprocessableEntity, sess.AccountID, nameView, settingsPasswordView{
			NewError: tr.T("error.password.too_short", "min", config.MinPasswordLength),
		})
	}
	if len(newPW) > maxPasswordBytes {
		return h.renderSettings(e, http.StatusUnprocessableEntity, sess.AccountID, nameView, settingsPasswordView{
			NewError: tr.T("error.password.too_long", "max", maxPasswordBytes),
		})
	}
	if newPW != confirmPW {
		return h.renderSettings(e, http.StatusUnprocessableEntity, sess.AccountID, nameView, settingsPasswordView{
			ConfirmError: tr.T("error.password.mismatch"),
		})
	}

	rec.SetPassword(newPW)
	if err := e.App.Save(rec); err != nil {
		return h.internalError(e, err)
	}

	http.SetCookie(e.Response, &http.Cookie{
		Name:     SessionCookieName,
		Value:    "",
		Path:     "/",
		MaxAge:   -1,
		HttpOnly: true,
		Secure:   isHTTPS(e.Request),
		SameSite: http.SameSiteLaxMode,
	})
	return e.Redirect(http.StatusSeeOther, "/login?notice=password_changed")
}
