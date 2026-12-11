package ui

import (
	"net/http"
	"slices"

	"github.com/pocketbase/pocketbase/core"
	"github.com/vteial/nidhi-seermai/internal/i18n"
)

// langCookieMaxAge keeps the chosen language for one year.
const langCookieMaxAge = 365 * 24 * 60 * 60

// handleLanguagePost stores the chosen display language in the "lang" cookie.
// Only "en" and "ta" are accepted; any other value changes nothing. Both cases
// answer 303 to /settings. The route sits behind the session guard and the CSRF layer.
func (h *Handler) handleLanguagePost(e *core.RequestEvent) error {
	if err := e.Request.ParseForm(); err == nil {
		lang := e.Request.PostFormValue("lang")
		if slices.Contains(i18n.SupportedLangs, lang) {
			http.SetCookie(e.Response, &http.Cookie{
				Name:     i18n.LangCookieName,
				Value:    lang,
				Path:     "/",
				MaxAge:   langCookieMaxAge,
				HttpOnly: true,
				Secure:   isHTTPS(e.Request),
				SameSite: http.SameSiteLaxMode,
			})
		}
	}
	return e.Redirect(http.StatusSeeOther, "/settings")
}
