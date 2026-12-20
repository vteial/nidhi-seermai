package server

import (
	"embed"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"slices"
	"strings"
	"time"

	"github.com/pocketbase/pocketbase/core"
	"github.com/pocketbase/pocketbase/tools/router"
	"github.com/vteial/nidhi-seermai/internal/config"
	"github.com/vteial/nidhi-seermai/internal/seed"
	"github.com/vteial/nidhi-seermai/internal/ui"
	"github.com/vteial/nidhi-seermai/internal/web"
)

// ErrNoAppUser is returned when the server starts with no app user in the database
// after first-run seeding, so no user could sign in.
var ErrNoAppUser = errors.New("no app user exists")

// NoAppUserError carries the user-facing first-run instructions when no app user exists.
type NoAppUserError struct {
	EnvPath string
}

func (e *NoAppUserError) Error() string {
	return FirstRunMessage(e.EnvPath)
}

func (e *NoAppUserError) Unwrap() error {
	return ErrNoAppUser
}

// FirstRunMessage returns a plain-text message explaining how to configure
// first-run credentials beside the executable. It never includes any value.
func FirstRunMessage(envPath string) string {
	if envPath == "" {
		envPath = config.EnvFileName
	}
	return fmt.Sprintf(
		"Nidhi Seermai cannot start yet: no app user exists.\n"+
			"Copy nidhi-seermai.env.example to %s and set USER_EMAIL, USER_PASSWORD, ADMIN_EMAIL, and ADMIN_PASSWORD (passwords must be at least %d characters), then start the program again.",
		envPath,
		config.MinPasswordLength,
	)
}

// Assets holds the embedded templates and static files wired into the binary.
type Assets struct {
	Templates embed.FS
	Static    embed.FS
}

// DefaultAssets returns the embedded web templates and static files.
func DefaultAssets() Assets {
	return Assets{
		Templates: web.Templates,
		Static:    web.Static,
	}
}

// Register attaches hooks, startup seeding, middleware, and HTTP routes to the PocketBase app.
func Register(app core.App, cfg config.Config, logger *slog.Logger) Assets {
	assets := DefaultAssets()

	registerRecordHooks(app)

	app.OnServe().BindFunc(func(se *core.ServeEvent) error {
		// Keep PocketBase's interactive browser-launch installer disabled:
		// superuser bootstrap is handled directly by seed.Run (from ADMIN_EMAIL/ADMIN_PASSWORD)
		// without printing auth token URLs to stdout.
		se.InstallerFunc = nil

		if err := seed.Run(se.App, cfg, logger); err != nil {
			return err
		}

		userCount, err := se.App.CountRecords("users")
		if err != nil {
			return fmt.Errorf("count app users: %w", err)
		}
		if userCount == 0 {
			envPath, _ := config.EnvFilePath()
			return &NoAppUserError{EnvPath: envPath}
		}

		addr := cfg.Addr()
		if se.Server != nil && se.Server.Addr != "" {
			addr = se.Server.Addr
		}

		if logger != nil {
			logger.Info("server starting",
				"addr", addr,
				"pb_data_dir", cfg.PBDataDir,
				"auth_mode", cfg.AuthMode,
				"app_tz", cfg.AppTZ,
				"ai_mode", cfg.AIMode,
			)
			se.Router.BindFunc(requestLogger(logger))
		}

		se.Router.GET("/healthz", handleHealthz)

		uiOpts := ui.Options{Location: cfg.Location, AIMode: cfg.AIMode}
		if err := ui.RegisterWithOptions(se.Router, uiOpts, logger); err != nil {
			return err
		}

		return se.Next()
	})

	return assets
}

func registerRecordHooks(app core.App) {
	// FR-6 / Decision 22: the seeded "Other" category can be neither renamed nor archived.
	app.OnRecordUpdate("categories").BindFunc(func(e *core.RecordEvent) error {
		orig := e.Record.Original()
		if strings.EqualFold(orig.GetString("name"), seed.OtherCategoryName) {
			if e.Record.GetString("name") != orig.GetString("name") {
				return router.NewBadRequestError(`the "Other" category cannot be renamed`, nil)
			}
			if e.Record.GetBool("archived") {
				return router.NewBadRequestError(`the "Other" category cannot be archived`, nil)
			}
		}
		return e.Next()
	})

	// Apply schema defaults for ledger_entries on create.
	app.OnRecordCreate("ledger_entries").BindFunc(func(e *core.RecordEvent) error {
		if e.Record.GetString("currency") == "" {
			e.Record.Set("currency", "INR")
		}
		if e.Record.GetString("source") == "" {
			e.Record.Set("source", "manual")
		}
		return e.Next()
	})
}

func handleHealthz(e *core.RequestEvent) error {
	return e.JSON(http.StatusOK, map[string]string{"status": "ok"})
}

func requestLogger(logger *slog.Logger) func(*core.RequestEvent) error {
	return func(e *core.RequestEvent) error {
		start := time.Now()
		err := e.Next()
		attrs := []any{
			"method", e.Request.Method,
			"path", e.Request.URL.Path,
			"status", e.Status(),
			"duration_ms", time.Since(start).Milliseconds(),
		}
		if err != nil {
			attrs = append(attrs, "err", err)
			logger.Error("http request", attrs...)
			return err
		}
		logger.Info("http request", attrs...)
		return nil
	}
}

// ResolveArgs defaults bare invocations to "serve --http=<addr>" and applies
// "--http=<addr>" to "serve" invocations that do not specify an explicit --http flag.
func ResolveArgs(args []string, addr string) []string {
	if len(args) == 0 {
		return []string{"serve", "--http=" + addr}
	}

	if args[0] == "serve" && !hasHTTPFlag(args[1:]) {
		resolved := slices.Clone(args)
		return append(resolved, "--http="+addr)
	}

	return args
}

func hasHTTPFlag(args []string) bool {
	for _, arg := range args {
		if arg == "--http" || strings.HasPrefix(arg, "--http=") {
			return true
		}
	}
	return false
}
