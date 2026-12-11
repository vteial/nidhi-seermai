package ui

import (
	"net/http"
	"net/url"
	"strings"

	"github.com/pocketbase/pocketbase/core"
	"github.com/vteial/nidhi-seermai/internal/i18n"
)

const contentSecurityPolicy = "default-src 'self'; img-src 'self' data:; style-src 'self'; script-src 'self'; frame-ancestors 'none'; base-uri 'self'; form-action 'self'"

func isPocketBasePath(p string) bool {
	return p == "/api" || strings.HasPrefix(p, "/api/") || p == "/_" || strings.HasPrefix(p, "/_/")
}

func isPublicAppPath(p string) bool {
	return p == "/healthz" || p == "/login" || strings.HasPrefix(p, "/static/")
}

func securityHeadersMiddleware() func(*core.RequestEvent) error {
	return func(e *core.RequestEvent) error {
		if isPocketBasePath(e.Request.URL.Path) {
			return e.Next()
		}

		h := e.Response.Header()
		h.Set("Content-Security-Policy", contentSecurityPolicy)
		h.Set("X-Content-Type-Options", "nosniff")
		h.Set("Referrer-Policy", "same-origin")
		h.Set("X-Frame-Options", "DENY")

		return e.Next()
	}
}

func csrfMiddleware(bundle *i18n.Bundle) func(*core.RequestEvent) error {
	cop := http.NewCrossOriginProtection()

	return func(e *core.RequestEvent) error {
		if isPocketBasePath(e.Request.URL.Path) {
			return e.Next()
		}

		if err := cop.Check(e.Request); err != nil {
			tr := bundle.Translator(i18n.LangFromRequest(e.Request))
			return e.String(http.StatusForbidden, tr.T("error.csrf_rejected"))
		}

		return e.Next()
	}
}

func routeGuardMiddleware(bundle *i18n.Bundle) func(*core.RequestEvent) error {
	return func(e *core.RequestEvent) error {
		p := e.Request.URL.Path
		if isPocketBasePath(p) || isPublicAppPath(p) {
			return e.Next()
		}

		sess, ok := resolveSession(e.App, e.Request)
		if !ok {
			if e.Request.Header.Get("HX-Request") != "" {
				e.Response.Header().Set("HX-Redirect", "/login")
				tr := bundle.Translator(i18n.LangFromRequest(e.Request))
				return e.String(http.StatusUnauthorized, tr.T("error.unauthorized"))
			}

			target := "/login"
			if next := e.Request.URL.RequestURI(); next != "" && next != "/" {
				target = "/login?next=" + url.QueryEscape(next)
			}
			return e.Redirect(http.StatusSeeOther, target)
		}

		e.Response.Header().Set("Cache-Control", "no-store")
		e.Request = e.Request.WithContext(WithSession(e.Request.Context(), sess))
		return e.Next()
	}
}
