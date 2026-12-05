package ui

import (
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"strings"
	"time"

	"github.com/pocketbase/pocketbase/core"
	"github.com/pocketbase/pocketbase/tools/router"
	"github.com/vteial/oorangadi/internal/config"
	"github.com/vteial/oorangadi/internal/i18n"
	"github.com/vteial/oorangadi/internal/ledger"
)

// Handler groups thin HTTP handlers for the V1 server-rendered UI.
type Handler struct {
	renderer *renderer
	static   *staticHandler
	bundle   *i18n.Bundle
	logger   *slog.Logger
	loc      *time.Location
}

// Register initializes templates, i18n, static assets, middleware, and routes on r.
func Register(r *router.Router[*core.RequestEvent], logger *slog.Logger) error {
	return RegisterWithLocation(r, resolveLocationFromEnv(), logger)
}

// RegisterWithLocation registers UI routes using an explicit APP_TZ location.
func RegisterWithLocation(r *router.Router[*core.RequestEvent], loc *time.Location, logger *slog.Logger) error {
	if logger == nil {
		logger = slog.Default()
	}
	if loc == nil {
		loc = resolveLocationFromEnv()
	}

	bundle, err := i18n.New(logger)
	if err != nil {
		return fmt.Errorf("init i18n bundle: %w", err)
	}

	rend, err := newRenderer(bundle)
	if err != nil {
		return fmt.Errorf("init templates: %w", err)
	}

	static, err := newStaticHandler()
	if err != nil {
		return fmt.Errorf("init static handler: %w", err)
	}

	h := &Handler{
		renderer: rend,
		static:   static,
		bundle:   bundle,
		logger:   logger,
		loc:      loc,
	}

	// App-only middleware (PocketBase /api/* and /_/* are explicitly bypassed).
	r.BindFunc(securityHeadersMiddleware())
	r.BindFunc(csrfMiddleware(bundle))
	r.BindFunc(routeGuardMiddleware(bundle))

	// Public app routes
	r.GET("/static/{path...}", h.static.serve)
	r.GET("/login", h.handleLoginGet)
	r.POST("/login", h.handleLoginPost)

	// Authenticated app routes
	r.GET("/{$}", h.handleRoot)
	r.POST("/logout", h.handleLogoutPost)
	r.GET("/add", h.handleAddGet)
	r.POST("/expenses", h.handleExpenseCreate)
	r.GET("/ledger", h.handleLedgerGet)
	r.GET("/expenses/{id}", h.handleExpenseRowGet)
	r.GET("/expenses/{id}/edit", h.handleExpenseEditGet)
	r.PUT("/expenses/{id}", h.handleExpenseUpdate)
	r.POST("/expenses/{id}", h.handleExpenseUpdate)
	r.DELETE("/expenses/{id}", h.handleExpenseDelete)
	r.POST("/expenses/{id}/delete", h.handleExpenseDelete)
	r.POST("/expenses/{id}/restore", h.handleExpenseRestore)
	r.GET("/summary", h.handleSummaryGet)
	r.GET("/trash", h.handleTrashGet)
	r.GET("/settings", h.handleStub("settings", "settings.title"))

	return nil
}

func resolveLocationFromEnv() *time.Location {
	tz := config.DefaultAppTZ
	if raw, ok := os.LookupEnv("APP_TZ"); ok && strings.TrimSpace(raw) != "" {
		tz = strings.TrimSpace(raw)
	}
	if loc, err := time.LoadLocation(tz); err == nil {
		return loc
	}
	if loc, err := time.LoadLocation(config.DefaultAppTZ); err == nil {
		return loc
	}
	return time.UTC
}

func (h *Handler) ledgerService(app core.App) *ledger.Service {
	return ledger.New(app, h.loc)
}

func (h *Handler) handleRoot(e *core.RequestEvent) error {
	return e.Redirect(http.StatusSeeOther, DefaultPostLoginPath)
}

func (h *Handler) handleLoginGet(e *core.RequestEvent) error {
	rawNext := e.Request.URL.Query().Get("next")
	if _, ok := resolveSession(e.App, e.Request); ok {
		return e.Redirect(http.StatusSeeOther, SafeNextPath(rawNext))
	}

	next := ""
	if rawNext != "" {
		next = SafeNextPath(rawNext)
	}

	return h.renderer.render(e, http.StatusOK, "login", pageData{
		TitleKey: "login.title",
		ShowNav:  false,
		Next:     next,
	})
}

func (h *Handler) handleLoginPost(e *core.RequestEvent) error {
	if err := e.Request.ParseForm(); err != nil {
		return h.renderLoginFailed(e, "", "")
	}

	email := strings.TrimSpace(e.Request.FormValue("email"))
	password := e.Request.FormValue("password")
	next := e.Request.FormValue("next")

	if email == "" || password == "" {
		verifyDummyPassword(password)
		return h.renderLoginFailed(e, email, next)
	}

	rec, err := e.App.FindAuthRecordByEmail("users", email)
	if err != nil || rec == nil {
		verifyDummyPassword(password)
		return h.renderLoginFailed(e, email, next)
	}

	if !rec.ValidatePassword(password) {
		return h.renderLoginFailed(e, email, next)
	}

	token, err := rec.NewAuthToken()
	if err != nil {
		h.logger.Error("failed to issue auth token", "err", err)
		tr := h.bundle.Translator(i18n.LangFromRequest(e.Request))
		return e.String(http.StatusInternalServerError, tr.T("error.internal"))
	}

	maxAge := int(rec.Collection().AuthToken.Duration)
	if maxAge <= 0 {
		maxAge = defaultSessionMaxAge
	}

	http.SetCookie(e.Response, &http.Cookie{
		Name:     SessionCookieName,
		Value:    token,
		Path:     "/",
		MaxAge:   maxAge,
		HttpOnly: true,
		Secure:   isHTTPS(e.Request),
		SameSite: http.SameSiteLaxMode,
	})

	return e.Redirect(http.StatusSeeOther, SafeNextPath(next))
}

func (h *Handler) renderLoginFailed(e *core.RequestEvent, email, rawNext string) error {
	next := ""
	if rawNext != "" {
		next = SafeNextPath(rawNext)
	}
	return h.renderer.render(e, http.StatusUnauthorized, "login", pageData{
		TitleKey: "login.title",
		ShowNav:  false,
		Email:    email,
		Next:     next,
		ErrorKey: "login.error_invalid",
		HasError: true,
	})
}

func (h *Handler) handleLogoutPost(e *core.RequestEvent) error {
	http.SetCookie(e.Response, &http.Cookie{
		Name:     SessionCookieName,
		Value:    "",
		Path:     "/",
		MaxAge:   -1,
		HttpOnly: true,
		Secure:   isHTTPS(e.Request),
		SameSite: http.SameSiteLaxMode,
	})
	return e.Redirect(http.StatusSeeOther, "/login")
}

func (h *Handler) handleStub(page, titleKey string) func(*core.RequestEvent) error {
	return func(e *core.RequestEvent) error {
		return h.renderer.render(e, http.StatusOK, page, pageData{
			TitleKey:  titleKey,
			ShowNav:   true,
			ActiveNav: page,
		})
	}
}
