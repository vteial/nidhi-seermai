package server

import (
	"bytes"
	"encoding/json"
	"log/slog"
	"net/http"
	"slices"
	"strings"
	"testing"

	"github.com/pocketbase/pocketbase/tests"
	"github.com/vteial/nidhi-seermai/internal/config"
)

func TestHealthzHandler(t *testing.T) {
	cfg, err := config.LoadFrom(func(string) (string, bool) { return "", false })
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
