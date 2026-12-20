package server

import (
	"bytes"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"slices"
	"strings"
	"testing"

	"github.com/pocketbase/pocketbase/apis"
	"github.com/pocketbase/pocketbase/core"
	"github.com/pocketbase/pocketbase/tests"
	"github.com/vteial/nidhi-seermai/internal/config"
)

func TestHealthzHandler(t *testing.T) {
	cfg, err := config.LoadFrom(func(key string) (string, bool) {
		switch key {
		case "USER_EMAIL":
			return "user@example.invalid", true
		case "USER_PASSWORD":
			return "test-user-password", true
		default:
			return "", false
		}
	})
	if err != nil {
		t.Fatalf("config.LoadFrom failed: %v", err)
	}

	var logBuf bytes.Buffer
	logger := slog.New(slog.NewJSONHandler(&logBuf, nil))

	scenario := tests.ApiScenario{
		Name:            "GET /healthz returns 200 ok JSON",
		Method:          http.MethodGet,
		URL:             "/healthz",
		ExpectedStatus:  http.StatusOK,
		ExpectedContent: []string{`"status":"ok"`},
		TestAppFactory: func(t testing.TB) *tests.TestApp {
			testApp, err := tests.NewTestApp(t.TempDir())
			if err != nil {
				t.Fatalf("failed to create test app: %v", err)
			}
			Register(testApp, cfg, logger)
			return testApp
		},
		AfterTestFunc: func(t testing.TB, app *tests.TestApp, res *http.Response) {
			ct := res.Header.Get("Content-Type")
			if !strings.HasPrefix(ct, "application/json") {
				t.Errorf("Content-Type = %q, want application/json prefix", ct)
			}
		},
	}

	scenario.Test(t)

	// Verify structured JSON log output was emitted.
	lines := strings.Split(strings.TrimSpace(logBuf.String()), "\n")
	if len(lines) == 0 || lines[0] == "" {
		t.Fatal("expected structured log entries, got empty output")
	}
	for _, line := range lines {
		var entry map[string]any
		if err := json.Unmarshal([]byte(line), &entry); err != nil {
			t.Errorf("log line %q is not valid JSON: %v", line, err)
		}
	}
}

func TestResolveArgs(t *testing.T) {
	tests := []struct {
		name string
		args []string
		addr string
		want []string
	}{
		{
			name: "no args defaults to serve with configured addr",
			args: nil,
			addr: "127.0.0.1:8090",
			want: []string{"serve", "--http=127.0.0.1:8090"},
		},
		{
			name: "serve without --http appends configured addr",
			args: []string{"serve"},
			addr: "127.0.0.1:8091",
			want: []string{"serve", "--http=127.0.0.1:8091"},
		},
		{
			name: "serve with explicit --http is preserved",
			args: []string{"serve", "--http=127.0.0.1:9999"},
			addr: "127.0.0.1:8090",
			want: []string{"serve", "--http=127.0.0.1:9999"},
		},
		{
			name: "other commands are untouched",
			args: []string{"--help"},
			addr: "127.0.0.1:8090",
			want: []string{"--help"},
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got := ResolveArgs(tc.args, tc.addr)
			if !slices.Equal(got, tc.want) {
				t.Errorf("ResolveArgs(%v, %q) = %v, want %v", tc.args, tc.addr, got, tc.want)
			}
		})
	}
}

func TestFirstRunNoUser(t *testing.T) {
	t.Run("empty config fails with plain first-run error and leaves data folder valid", func(t *testing.T) {
		dir := t.TempDir()
		testApp, err := tests.NewTestApp(dir)
		if err != nil {
			t.Fatalf("NewTestApp failed: %v", err)
		}
		defer testApp.Cleanup()

		emptyCfg, err := config.LoadFrom(func(string) (string, bool) { return "", false })
		if err != nil {
			t.Fatalf("config.LoadFrom failed: %v", err)
		}

		logger := slog.New(slog.NewJSONHandler(&bytes.Buffer{}, nil))
		Register(testApp, emptyCfg, logger)

		r, err := apis.NewRouter(testApp)
		if err != nil {
			t.Fatalf("NewRouter failed: %v", err)
		}
		serveErr := testApp.OnServe().Trigger(&core.ServeEvent{App: testApp, Router: r}, func(e *core.ServeEvent) error {
			return nil
		})
		if !errors.Is(serveErr, ErrNoAppUser) {
			t.Fatalf("OnServe error = %v, want ErrNoAppUser", serveErr)
		}
		msg := serveErr.Error()
		for _, want := range []string{
			config.EnvFileName,
			"nidhi-seermai.env.example",
			"USER_EMAIL",
			"USER_PASSWORD",
			"ADMIN_EMAIL",
			"ADMIN_PASSWORD",
		} {
			if !strings.Contains(msg, want) {
				t.Errorf("first-run message %q missing %q", msg, want)
			}
		}

		// Simulate a second start on the same data folder with user credentials configured.
		// Reset Bootstrap state and re-register using a fresh hook list on the same DataDir.
		dataDir := testApp.DataDir()
		if err := testApp.ClearBootstrap(); err != nil {
			t.Fatalf("ClearBootstrap failed: %v", err)
		}
		restarted := core.NewBaseApp(core.BaseAppConfig{DataDir: dataDir})
		if err := restarted.Bootstrap(); err != nil {
			t.Fatalf("restarted.Bootstrap failed: %v", err)
		}
		defer restarted.ClearBootstrap()
		if err := restarted.RunAllMigrations(); err != nil {
			t.Fatalf("restarted.RunAllMigrations failed: %v", err)
		}

		userCfg, err := config.LoadFrom(func(key string) (string, bool) {
			switch key {
			case "USER_EMAIL":
				return "user@example.invalid", true
			case "USER_PASSWORD":
				return "test-user-password", true
			default:
				return "", false
			}
		})
		if err != nil {
			t.Fatalf("config.LoadFrom failed: %v", err)
		}
		Register(restarted, userCfg, logger)
		r2, err := apis.NewRouter(restarted)
		if err != nil {
			t.Fatalf("NewRouter(restarted) failed: %v", err)
		}
		if err := restarted.OnServe().Trigger(&core.ServeEvent{App: restarted, Router: r2}, func(e *core.ServeEvent) error {
			return nil
		}); err != nil {
			t.Fatalf("restarted OnServe failed: %v", err)
		}
		count, err := restarted.CountRecords("users")
		if err != nil {
			t.Fatalf("CountRecords(users) failed: %v", err)
		}
		if count != 1 {
			t.Errorf("users count after restart = %d, want 1", count)
		}
	})

	t.Run("config with USER_EMAIL and USER_PASSWORD starts", func(t *testing.T) {
		testApp, err := tests.NewTestApp(t.TempDir())
		if err != nil {
			t.Fatalf("NewTestApp failed: %v", err)
		}
		defer testApp.Cleanup()

		cfg, err := config.LoadFrom(func(key string) (string, bool) {
			switch key {
			case "USER_EMAIL":
				return "user@example.invalid", true
			case "USER_PASSWORD":
				return "test-user-password", true
			default:
				return "", false
			}
		})
		if err != nil {
			t.Fatalf("config.LoadFrom failed: %v", err)
		}
		logger := slog.New(slog.NewJSONHandler(&bytes.Buffer{}, nil))
		Register(testApp, cfg, logger)

		r, err := apis.NewRouter(testApp)
		if err != nil {
			t.Fatalf("NewRouter failed: %v", err)
		}
		if err := testApp.OnServe().Trigger(&core.ServeEvent{App: testApp, Router: r}, func(e *core.ServeEvent) error {
			return nil
		}); err != nil {
			t.Fatalf("OnServe failed unexpectedly: %v", err)
		}
	})
}
