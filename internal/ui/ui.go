package ui

import (
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/pocketbase/pocketbase/core"
	"github.com/pocketbase/pocketbase/tools/router"
	"github.com/vteial/nidhi-seermai/internal/config"
	"github.com/vteial/nidhi-seermai/internal/i18n"
	"github.com/vteial/nidhi-seermai/internal/ledger"
	"github.com/vteial/nidhi-seermai/internal/parser"
)

// Handler groups thin HTTP handlers for the V1 server-rendered UI.
type Handler struct {
	renderer     *renderer
	static       *staticHandler
	bundle       *i18n.Bundle
	logger       *slog.Logger
	loc          *time.Location
	now          func() time.Time
	loginLimiter *loginLimiter

	// parser is nil when quick-add is disabled (AI_MODE none, local or cloud).
	parser parser.AIParser
}

// Options configures the UI handlers.
type Options struct {
	// Location is the APP_TZ location; nil resolves it from the environment.
	Location *time.Location
	// AIMode is the AI_MODE value; empty means "rules".
	AIMode string
	// Now is the clock used for "today" and parsing; nil means time.Now.
	Now func() time.Time
}

// Register initializes templates, i18n, static assets, middleware, and routes on r.
func Register(r *router.Router[*core.RequestEvent], logger *slog.Logger) error {
	return RegisterWithLocation(r, resolveLocationFromEnv(), logger)
}

// RegisterWithLocation registers UI routes using an explicit APP_TZ location.
func RegisterWithLocation(r *router.Router[*core.RequestEvent], loc *time.Location, logger *slog.Logger) error {
	return RegisterWithOptions(r, Options{Location: loc, AIMode: "rules"}, logger)
}

// RegisterWithOptions registers UI routes using explicit options.
func RegisterWithOptions(r *router.Router[*core.RequestEvent], opts Options, logger *slog.Logger) error {
	if logger == nil {
		logger = slog.Default()
	}
	loc := opts.Location
	if loc == nil {
		loc = resolveLocationFromEnv()
	}
	now := opts.Now
	if now == nil {
		now = time.Now
	}

	quickAddParser, err := newQuickAddParser(opts.AIMode, logger)
	if err != nil {
		return err
	}

	bundle, err := i18n.New(logger)
	if err != nil {
		return fmt.Errorf("init i18n bundle: %w", err)
	}

	static, err := newStaticHandler()
	if err != nil {
		return fmt.Errorf("init static handler: %w", err)
	}
	rend, err := newRenderer(bundle, static.assetURL)
	if err != nil {
		return fmt.Errorf("init templates: %w", err)
	}

	h := &Handler{
		renderer:     rend,
		static:       static,
		bundle:       bundle,
		logger:       logger,
		loc:          loc,
		now:          now,
		loginLimiter: newLoginLimiter(defaultLoginMaxFailures, defaultLoginWindow, defaultLoginMaxKeys, now),
		parser:       quickAddParser,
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
	r.POST("/parse", h.handleParsePost)
	r.POST("/calc", h.handleCalcPost)
	r.GET("/ledger", h.handleLedgerGet)
	r.POST("/filters", h.handleFilterCreate)
	r.POST("/filters/{id}/delete", h.handleFilterDelete)
	r.GET("/filters/{id}/apply", h.handleFilterApply)
	r.GET("/expenses/{id}", h.handleExpenseRowGet)
	r.GET("/expenses/{id}/edit", h.handleExpenseEditGet)
	r.GET("/expenses/{id}/receipt", h.handleReceiptGet)
	r.GET("/expenses/{id}/receipt/view", h.handleReceiptViewGet)
	r.PUT("/expenses/{id}", h.handleExpenseUpdate)
	r.POST("/expenses/{id}", h.handleExpenseUpdate)
	r.DELETE("/expenses/{id}", h.handleExpenseDelete)
	r.POST("/expenses/{id}/delete", h.handleExpenseDelete)
	r.POST("/expenses/{id}/restore", h.handleExpenseRestore)
	r.GET("/summary", h.handleSummaryGet)
	r.GET("/trash", h.handleTrashGet)
	r.POST("/trash/{id}/purge", h.handleTrashPurge)
	r.GET("/data", h.handleDataGet)
	r.GET("/export.csv", h.handleExportGet)
	r.GET("/import-sample.csv", h.handleImportSampleGet)
	r.POST("/import", h.handleImportPost)
	r.POST("/import/confirm", h.handleImportConfirmPost)
	r.GET("/settings", h.handleSettingsGet)
	r.POST("/settings/name", h.handleNamePost)
	r.POST("/settings/password", h.handlePasswordPost)
	r.POST("/settings/language", h.handleLanguagePost)
	r.GET("/settings/backup.zip", h.handleBackupGet)
	r.GET("/categories", h.handleCategoriesGet)
	r.POST("/categories", h.handleCategoryCreate)
	r.GET("/categories/{id}/rename", h.handleCategoryRenameGet)
	r.POST("/categories/{id}", h.handleCategoryRename)
	r.POST("/categories/{id}/archive", h.handleCategoryArchive)
	r.POST("/categories/{id}/restore", h.handleCategoryRestore)
	r.GET("/tags", h.handleTagsGet)
	r.POST("/tags", h.handleTagCreate)
	r.GET("/tags/{id}/rename", h.handleTagRenameGet)
	r.POST("/tags/{id}", h.handleTagRename)
	r.POST("/tags/{id}/delete", h.handleTagDelete)
	r.GET("/projects", h.handleProjectsGet)
	r.POST("/projects", h.handleProjectCreate)
	r.GET("/projects/{id}", h.handleProjectDetailGet)
	r.GET("/projects/{id}/edit", h.handleProjectEditGet)
	r.POST("/projects/{id}", h.handleProjectUpdate)
	r.POST("/projects/{id}/close", h.handleProjectClose)
	r.POST("/projects/{id}/reopen", h.handleProjectReopen)
	r.POST("/projects/{id}/delete", h.handleProjectDelete)
	r.GET("/bills", h.handleBillsGet)
	r.POST("/bills", h.handleBillCreate)
	r.GET("/bills/{id}", h.handleBillDetailGet)
	r.GET("/bills/{id}/edit", h.handleBillEditGet)
	r.POST("/bills/{id}", h.handleBillUpdate)
	r.POST("/bills/{id}/pause", h.handleBillPause)
	r.POST("/bills/{id}/resume", h.handleBillResume)
	r.POST("/bills/{id}/delete", h.handleBillDelete)
	r.POST("/bills/{id}/restore", h.handleBillRestore)
	r.GET("/bills/{id}/pay", h.handleBillPayGet)
	r.POST("/bills/{id}/pay", h.handleBillPayPost)
	r.POST("/bills/{id}/skip", h.handleBillSkip)
	r.POST("/bills/{id}/payments/{entry}/undo", h.handleBillPaymentUndo)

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
	return ledger.New(app, h.loc).WithNow(h.now)
}

// newQuickAddParser builds the quick-add parser once at registration. It returns
// nil (quick-add disabled) for "none" and, with one startup warning, for the
// modes that are not implemented yet ("local" and "cloud").
func newQuickAddParser(mode string, logger *slog.Logger) (parser.AIParser, error) {
	if mode == "" {
		mode = "rules"
	}
	if mode == "none" {
		return nil, nil
	}
	p, err := parser.New(mode)
	switch {
	case err == nil:
		return p, nil
	case errors.Is(err, parser.ErrModeNotImplemented):
		logger.Warn("AI_MODE is not implemented yet; quick-add is disabled", "ai_mode", mode)
		return nil, nil
	default:
		return nil, fmt.Errorf("init quick-add parser: %w", err)
	}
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

	var noticeKey string
	if e.Request.URL.Query().Get("notice") == "password_changed" {
		noticeKey = "settings.password.done"
	}

	return h.renderer.render(e, http.StatusOK, "login", pageData{
		TitleKey:  "login.title",
		ShowNav:   false,
		Next:      next,
		NoticeKey: noticeKey,
	})
}

func (h *Handler) handleLoginPost(e *core.RequestEvent) error {
	ip := clientIP(e.Request)
	if allowed, retryAfter := h.loginLimiter.Allow(ip); !allowed {
		_ = e.Request.ParseForm()
		email := strings.TrimSpace(e.Request.FormValue("email"))
		next := e.Request.FormValue("next")
		secs := retryAfterSeconds(retryAfter)
		e.Response.Header().Set("Retry-After", strconv.Itoa(secs))
		h.logger.Warn("login rate limited", "ip", ip, "retry_after_sec", secs)
		return h.renderLoginError(e, http.StatusTooManyRequests, email, next, "login.error_rate_limited", retryAfterMinutes(retryAfter))
	}

	if err := e.Request.ParseForm(); err != nil {
		h.loginLimiter.RecordFailure(ip)
		return h.renderLoginFailed(e, "", "")
	}

	email := strings.TrimSpace(e.Request.FormValue("email"))
	password := e.Request.FormValue("password")
	next := e.Request.FormValue("next")

	if email == "" || password == "" {
		verifyDummyPassword(password)
		h.loginLimiter.RecordFailure(ip)
		return h.renderLoginFailed(e, email, next)
	}

	rec, err := e.App.FindAuthRecordByEmail("users", email)
	if err != nil || rec == nil {
		verifyDummyPassword(password)
		h.loginLimiter.RecordFailure(ip)
		return h.renderLoginFailed(e, email, next)
	}

	if !rec.ValidatePassword(password) {
		h.loginLimiter.RecordFailure(ip)
		return h.renderLoginFailed(e, email, next)
	}

	token, err := rec.NewAuthToken()
	if err != nil {
		h.logger.Error("failed to issue auth token", "err", err)
		tr := h.bundle.Translator(i18n.LangFromRequest(e.Request))
		return e.String(http.StatusInternalServerError, tr.T("error.internal"))
	}

	h.loginLimiter.Reset(ip)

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
	return h.renderLoginError(e, http.StatusUnauthorized, email, rawNext, "login.error_invalid", 0)
}

// retryAfterMinutes rounds d up to whole minutes, with a minimum of 1.
func retryAfterMinutes(d time.Duration) int {
	m := int((d + time.Minute - 1) / time.Minute)
	if m < 1 {
		return 1
	}
	return m
}

// renderLoginError shows a sign-in error. errorMinutes is the {minutes}
// parameter of the lockout message; it is 0 for messages without parameters.
func (h *Handler) renderLoginError(e *core.RequestEvent, status int, email, rawNext, errorKey string, errorMinutes int) error {
	next := ""
	if rawNext != "" {
		next = SafeNextPath(rawNext)
	}
	return h.renderer.render(e, status, "login", pageData{
		TitleKey:     "login.title",
		ShowNav:      false,
		Email:        email,
		Next:         next,
		ErrorKey:     errorKey,
		ErrorMinutes: errorMinutes,
		HasError:     true,
	})
}

func (h *Handler) handleLogoutPost(e *core.RequestEvent) error {
	if sess, ok := SessionFromContext(e.Request.Context()); ok && sess.User != nil {
		sess.User.RefreshTokenKey()
		if err := e.App.Save(sess.User); err != nil {
			return h.internalError(e, err)
		}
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
