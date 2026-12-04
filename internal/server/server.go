package server

import (
	"embed"
	"log/slog"
	"net/http"
	"slices"
	"strings"
	"time"

	"github.com/pocketbase/pocketbase/core"
	"github.com/vteial/oorangadi/internal/config"
	"github.com/vteial/oorangadi/internal/web"
)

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

// Register attaches M0 hooks, middleware, and HTTP routes to the PocketBase app.
func Register(app core.App, cfg config.Config, logger *slog.Logger) Assets {
	assets := DefaultAssets()

	app.OnServe().BindFunc(func(se *core.ServeEvent) error {
		// Disable PocketBase's interactive browser-launch installer; M1 handles admin bootstrap.
		se.InstallerFunc = nil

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

		return se.Next()
	})

	return assets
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
