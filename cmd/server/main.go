package main

import (
	"errors"
	"fmt"
	"log/slog"
	"os"

	"github.com/pocketbase/pocketbase"
	"github.com/pocketbase/pocketbase/core"
	"github.com/pocketbase/pocketbase/plugins/migratecmd"
	"github.com/vteial/nidhi-seermai/internal/config"
	"github.com/vteial/nidhi-seermai/internal/datacopy"
	"github.com/vteial/nidhi-seermai/internal/ledger"
	"github.com/vteial/nidhi-seermai/internal/server"
	_ "github.com/vteial/nidhi-seermai/migrations"
)

func main() {
	logger := slog.New(slog.NewJSONHandler(os.Stdout, &slog.HandlerOptions{
		Level: slog.LevelInfo,
	}))
	slog.SetDefault(logger)

	cfg, err := config.Load()
	if err != nil {
		logger.Error("invalid configuration", "err", err)
		os.Exit(1)
	}

	resolvedArgs := server.ResolveArgs(os.Args[1:], cfg.Addr())
	if isServeCommand(resolvedArgs) {
		res, err := datacopy.MaybeCopy(cfg.PBDataDir, cfg.DataCopy, datacopy.Options{
			KnownMigrations: datacopy.CollectMigrations(core.SystemMigrations, core.AppMigrations),
		})
		if err != nil {
			fmt.Fprintln(os.Stderr, err.Error())
			os.Exit(1)
		}
		if res.Copied {
			logger.Info("data folder copied before migration",
				"copy", res.CopyDir,
				"pending", res.PendingCount,
			)
		}
	}

	app := pocketbase.NewWithConfig(pocketbase.Config{
		DefaultDataDir:  cfg.PBDataDir,
		HideStartBanner: true,
	})

	migratecmd.MustRegister(app, app.RootCmd, migratecmd.Config{
		Automigrate: false,
	})

	app.RootCmd.AddCommand(ledger.NewPurgeTrashCommand(app, os.Stdout))

	_ = server.Register(app, cfg, logger)

	app.OnTerminate().BindFunc(func(e *core.TerminateEvent) error {
		logger.Info("server stopping")
		return e.Next()
	})

	app.RootCmd.SetArgs(resolvedArgs)

	if err := app.Start(); err != nil {
		var noUserErr *server.NoAppUserError
		if errors.As(err, &noUserErr) {
			fmt.Fprintln(os.Stderr, noUserErr.Error())
			os.Exit(1)
		}
		logger.Error("server exited with error", "err", err)
		os.Exit(1)
	}
}

func isServeCommand(args []string) bool {
	if len(args) == 0 || args[0] != "serve" {
		return false
	}
	for _, arg := range args[1:] {
		switch arg {
		case "-h", "--help", "-v", "--version":
			return false
		}
	}
	return true
}
