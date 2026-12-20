package config

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func mapLookup(env map[string]string) func(string) (string, bool) {
	return func(key string) (string, bool) {
		v, ok := env[key]
		return v, ok
	}
}

func TestLoadDefaults(t *testing.T) {
	cfg, err := LoadFrom(mapLookup(nil))
	if err != nil {
		t.Fatalf("LoadFrom(nil) returned unexpected error: %v", err)
	}

	if cfg.Port != 8090 {
		t.Errorf("Port = %d, want 8090", cfg.Port)
	}
	if cfg.Bind != "127.0.0.1" {
		t.Errorf("Bind = %q, want %q", cfg.Bind, "127.0.0.1")
	}
	if cfg.Addr() != "127.0.0.1:8090" {
		t.Errorf("Addr() = %q, want %q", cfg.Addr(), "127.0.0.1:8090")
	}
	if cfg.PBDataDir != "./pb_data" {
		t.Errorf("PBDataDir = %q, want %q", cfg.PBDataDir, "./pb_data")
	}
	if cfg.AuthMode != "single" {
		t.Errorf("AuthMode = %q, want %q", cfg.AuthMode, "single")
	}
	if cfg.AppTZ != "Asia/Kolkata" {
		t.Errorf("AppTZ = %q, want %q", cfg.AppTZ, "Asia/Kolkata")
	}
	if cfg.Location == nil || cfg.Location.String() != "Asia/Kolkata" {
		t.Errorf("Location = %v, want Asia/Kolkata", cfg.Location)
	}
	if cfg.AIMode != "rules" {
		t.Errorf("AIMode = %q, want %q", cfg.AIMode, "rules")
	}
	if !cfg.DataCopy {
		t.Errorf("DataCopy = false, want true")
	}
	if cfg.AdminEmail != "" || cfg.AdminPassword != "" || cfg.UserEmail != "" || cfg.UserPassword != "" || cfg.TestUserEmail != "" || cfg.TestUserPassword != "" {
		t.Errorf("expected credential fields to default to empty strings")
	}
}

func TestLoadOverrides(t *testing.T) {
	env := map[string]string{
		"PORT":               "8091",
		"BIND":               "0.0.0.0",
		"PB_DATA_DIR":        "/var/lib/nidhi-seermai/pb_data",
		"AUTH_MODE":          "multi",
		"APP_TZ":             "UTC",
		"AI_MODE":            "none",
		"ADMIN_EMAIL":        "  admin@example.invalid  ",
		"ADMIN_PASSWORD":     "  admin-pass-123  ",
		"USER_EMAIL":         "  user@example.invalid  ",
		"USER_PASSWORD":      "  user-pass-123  ",
		"TEST_USER_EMAIL":    "  test-user-1@nidhi.invalid  ",
		"TEST_USER_PASSWORD": "  test-user-pass-123  ",
	}

	cfg, err := LoadFrom(mapLookup(env))
	if err != nil {
		t.Fatalf("LoadFrom(overrides) returned unexpected error: %v", err)
	}

	if cfg.Port != 8091 {
		t.Errorf("Port = %d, want 8091", cfg.Port)
	}
	if cfg.Bind != "0.0.0.0" {
		t.Errorf("Bind = %q, want %q", cfg.Bind, "0.0.0.0")
	}
	if cfg.Addr() != "0.0.0.0:8091" {
		t.Errorf("Addr() = %q, want %q", cfg.Addr(), "0.0.0.0:8091")
	}
	if cfg.PBDataDir != "/var/lib/nidhi-seermai/pb_data" {
		t.Errorf("PBDataDir = %q, want %q", cfg.PBDataDir, "/var/lib/nidhi-seermai/pb_data")
	}
	if cfg.AuthMode != "multi" {
		t.Errorf("AuthMode = %q, want %q", cfg.AuthMode, "multi")
	}
	if cfg.AppTZ != "UTC" {
		t.Errorf("AppTZ = %q, want %q", cfg.AppTZ, "UTC")
	}
	if cfg.Location == nil || cfg.Location.String() != "UTC" {
		t.Errorf("Location = %v, want UTC", cfg.Location)
	}
	if cfg.AIMode != "none" {
		t.Errorf("AIMode = %q, want %q", cfg.AIMode, "none")
	}
	if cfg.AdminEmail != "admin@example.invalid" {
		t.Errorf("AdminEmail = %q, want %q", cfg.AdminEmail, "admin@example.invalid")
	}
	if cfg.AdminPassword != "admin-pass-123" {
		t.Errorf("AdminPassword mismatch after trimming")
	}
	if cfg.UserEmail != "user@example.invalid" {
		t.Errorf("UserEmail = %q, want %q", cfg.UserEmail, "user@example.invalid")
	}
	if cfg.UserPassword != "user-pass-123" {
		t.Errorf("UserPassword mismatch after trimming")
	}
	if cfg.TestUserEmail != "test-user-1@nidhi.invalid" {
		t.Errorf("TestUserEmail = %q, want %q", cfg.TestUserEmail, "test-user-1@nidhi.invalid")
	}
	if cfg.TestUserPassword != "test-user-pass-123" {
		t.Errorf("TestUserPassword mismatch after trimming")
	}
}

func TestLoadValidAIModes(t *testing.T) {
	for _, mode := range []string{"rules", "local", "cloud", "none"} {
		t.Run(mode, func(t *testing.T) {
			cfg, err := LoadFrom(mapLookup(map[string]string{"AI_MODE": mode}))
			if err != nil {
				t.Fatalf("AI_MODE=%q failed: %v", mode, err)
			}
			if cfg.AIMode != mode {
				t.Errorf("AIMode = %q, want %q", cfg.AIMode, mode)
			}
		})
	}
}

func TestLoadValidationErrors(t *testing.T) {
	tests := []struct {
		name      string
		env       map[string]string
		wantSub   string
		forbidSub string
	}{
		{
			name:    "invalid AI_MODE",
			env:     map[string]string{"AI_MODE": "bogus"},
			wantSub: "AI_MODE",
		},
		{
			name:    "invalid AUTH_MODE",
			env:     map[string]string{"AUTH_MODE": "bogus"},
			wantSub: "AUTH_MODE",
		},
		{
			name:    "invalid APP_TZ",
			env:     map[string]string{"APP_TZ": "Not/A_Real_Zone"},
			wantSub: "APP_TZ",
		},
		{
			name:    "non-numeric PORT",
			env:     map[string]string{"PORT": "abc"},
			wantSub: "PORT",
		},
		{
			name:    "zero PORT",
			env:     map[string]string{"PORT": "0"},
			wantSub: "PORT",
		},
		{
			name:    "out-of-range PORT",
			env:     map[string]string{"PORT": "70000"},
			wantSub: "PORT",
		},
		{
			name:    "invalid ADMIN_EMAIL",
			env:     map[string]string{"ADMIN_EMAIL": "not-an-email"},
			wantSub: "ADMIN_EMAIL",
		},
		{
			name:    "display name in ADMIN_EMAIL",
			env:     map[string]string{"ADMIN_EMAIL": "Admin <admin@example.invalid>"},
			wantSub: "ADMIN_EMAIL",
		},
		{
			name:    "dotless domain in USER_EMAIL",
			env:     map[string]string{"USER_EMAIL": "user@localhost"},
			wantSub: "USER_EMAIL",
		},
		{
			name:      "short ADMIN_PASSWORD",
			env:       map[string]string{"ADMIN_PASSWORD": "short7!"},
			wantSub:   "ADMIN_PASSWORD",
			forbidSub: "short7!",
		},
		{
			name:      "short USER_PASSWORD",
			env:       map[string]string{"USER_PASSWORD": "abc123"},
			wantSub:   "USER_PASSWORD",
			forbidSub: "abc123",
		},
		{
			name:    "invalid TEST_USER_EMAIL",
			env:     map[string]string{"TEST_USER_EMAIL": "not-an-email"},
			wantSub: "TEST_USER_EMAIL",
		},
		{
			name:    "dotless domain in TEST_USER_EMAIL",
			env:     map[string]string{"TEST_USER_EMAIL": "test@localhost"},
			wantSub: "TEST_USER_EMAIL",
		},
		{
			name:      "short TEST_USER_PASSWORD",
			env:       map[string]string{"TEST_USER_PASSWORD": "short7!"},
			wantSub:   "TEST_USER_PASSWORD",
			forbidSub: "short7!",
		},
		{
			name: "TEST_USER_EMAIL equals USER_EMAIL case-insensitively",
			env: map[string]string{
				"USER_EMAIL":         "user@example.invalid",
				"USER_PASSWORD":      "user-pass-123",
				"TEST_USER_EMAIL":    "USER@EXAMPLE.INVALID",
				"TEST_USER_PASSWORD": "test-pass-123",
			},
			wantSub: "USER_EMAIL",
		},
		{
			name: "TEST_USER_EMAIL equals ADMIN_EMAIL case-insensitively",
			env: map[string]string{
				"ADMIN_EMAIL":        "admin@example.invalid",
				"ADMIN_PASSWORD":     "admin-pass-123",
				"TEST_USER_EMAIL":    "Admin@example.invalid",
				"TEST_USER_PASSWORD": "test-pass-123",
			},
			wantSub: "ADMIN_EMAIL",
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			_, err := LoadFrom(mapLookup(tc.env))
			if err == nil {
				t.Fatalf("expected error for %s, got nil", tc.name)
			}
			if !strings.Contains(err.Error(), tc.wantSub) {
				t.Errorf("error %q does not mention %q", err.Error(), tc.wantSub)
			}
			if tc.forbidSub != "" && strings.Contains(err.Error(), tc.forbidSub) {
				t.Errorf("error %q leaked sensitive value %q", err.Error(), tc.forbidSub)
			}
		})
	}
}

func TestLoadFromProcessEnv(t *testing.T) {
	t.Setenv("PORT", "8095")
	t.Setenv("BIND", "127.0.0.1")
	t.Setenv("PB_DATA_DIR", "./custom_data")
	t.Setenv("AUTH_MODE", "single")
	t.Setenv("APP_TZ", "Asia/Kolkata")
	t.Setenv("AI_MODE", "rules")
	t.Setenv("ADMIN_EMAIL", "admin@example.invalid")
	t.Setenv("ADMIN_PASSWORD", "test-admin-pass")
	t.Setenv("USER_EMAIL", "user@example.invalid")
	t.Setenv("USER_PASSWORD", "test-user-pass")

	cfg, err := Load()
	if err != nil {
		t.Fatalf("Load() returned unexpected error: %v", err)
	}
	if cfg.Addr() != "127.0.0.1:8095" {
		t.Errorf("Addr() = %q, want %q", cfg.Addr(), "127.0.0.1:8095")
	}
	if cfg.PBDataDir != "./custom_data" {
		t.Errorf("PBDataDir = %q, want %q", cfg.PBDataDir, "./custom_data")
	}
	if cfg.AdminEmail != "admin@example.invalid" {
		t.Errorf("AdminEmail = %q, want %q", cfg.AdminEmail, "admin@example.invalid")
	}
	if cfg.UserEmail != "user@example.invalid" {
		t.Errorf("UserEmail = %q, want %q", cfg.UserEmail, "user@example.invalid")
	}
}

func TestLoadTestUserPartialAllowed(t *testing.T) {
	t.Run("only TEST_USER_EMAIL set", func(t *testing.T) {
		cfg, err := LoadFrom(mapLookup(map[string]string{
			"TEST_USER_EMAIL": "test-user-1@nidhi.invalid",
		}))
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if cfg.TestUserEmail != "test-user-1@nidhi.invalid" || cfg.TestUserPassword != "" {
			t.Errorf("got (%q, %q), want (test-user-1@nidhi.invalid, empty)", cfg.TestUserEmail, cfg.TestUserPassword)
		}
	})

	t.Run("only TEST_USER_PASSWORD set", func(t *testing.T) {
		cfg, err := LoadFrom(mapLookup(map[string]string{
			"TEST_USER_PASSWORD": "test-pass-123",
		}))
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if cfg.TestUserEmail != "" || cfg.TestUserPassword != "test-pass-123" {
			t.Errorf("got (%q, %q), want (empty, test-pass-123)", cfg.TestUserEmail, cfg.TestUserPassword)
		}
	})
}

func TestLoadWithEnvFile(t *testing.T) {
	t.Run("no file matches defaults", func(t *testing.T) {
		dir := t.TempDir()
		cfg, warnings, err := LoadWithEnvFile(mapLookup(nil), filepath.Join(dir, EnvFileName))
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if len(warnings) != 0 {
			t.Errorf("warnings = %v, want none", warnings)
		}
		want, err := LoadFrom(mapLookup(nil))
		if err != nil {
			t.Fatalf("LoadFrom(nil) failed: %v", err)
		}
		if cfg.Port != want.Port || cfg.Bind != want.Bind || cfg.PBDataDir != want.PBDataDir ||
			cfg.AuthMode != want.AuthMode || cfg.AppTZ != want.AppTZ || cfg.AIMode != want.AIMode {
			t.Errorf("cfg = %+v, want %+v", cfg, want)
		}
	})

	t.Run("file only resolves relative PB_DATA_DIR against file folder", func(t *testing.T) {
		dir := t.TempDir()
		envPath := filepath.Join(dir, EnvFileName)
		content := "PORT=8099\nBIND=0.0.0.0\nPB_DATA_DIR=./pb_data\nAI_MODE=none\n"
		if err := os.WriteFile(envPath, []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
		cfg, warnings, err := LoadWithEnvFile(mapLookup(nil), envPath)
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if len(warnings) != 0 {
			t.Errorf("warnings = %v, want none", warnings)
		}
		if cfg.Port != 8099 || cfg.Bind != "0.0.0.0" || cfg.AIMode != "none" {
			t.Errorf("unexpected cfg: %+v", cfg)
		}
		wantDir := filepath.Join(dir, "pb_data")
		if cfg.PBDataDir != wantDir {
			t.Errorf("PBDataDir = %q, want %q", cfg.PBDataDir, wantDir)
		}
	})

	t.Run("environment only keeps relative PB_DATA_DIR relative to cwd", func(t *testing.T) {
		dir := t.TempDir()
		envPath := filepath.Join(dir, EnvFileName)
		env := map[string]string{
			"PORT":        "8100",
			"PB_DATA_DIR": "./env_data",
		}
		cfg, warnings, err := LoadWithEnvFile(mapLookup(env), envPath)
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if len(warnings) != 0 {
			t.Errorf("warnings = %v, want none", warnings)
		}
		if cfg.Port != 8100 {
			t.Errorf("Port = %d, want 8100", cfg.Port)
		}
		if cfg.PBDataDir != "./env_data" {
			t.Errorf("PBDataDir = %q, want %q", cfg.PBDataDir, "./env_data")
		}
	})

	t.Run("both env and file env wins key by key", func(t *testing.T) {
		dir := t.TempDir()
		envPath := filepath.Join(dir, EnvFileName)
		content := "PORT=8099\nBIND=0.0.0.0\nPB_DATA_DIR=./file_data\nAI_MODE=none\n"
		if err := os.WriteFile(envPath, []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
		env := map[string]string{
			"PORT":        "8123",
			"PB_DATA_DIR": "./env_data",
		}
		cfg, warnings, err := LoadWithEnvFile(mapLookup(env), envPath)
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if len(warnings) != 0 {
			t.Errorf("warnings = %v, want none", warnings)
		}
		if cfg.Port != 8123 {
			t.Errorf("Port = %d, want 8123", cfg.Port)
		}
		if cfg.Bind != "0.0.0.0" || cfg.AIMode != "none" {
			t.Errorf("expected file values for unset env keys, got Bind=%q AIMode=%q", cfg.Bind, cfg.AIMode)
		}
		if cfg.PBDataDir != "./env_data" {
			t.Errorf("PBDataDir = %q, want %q (env relative path must not be joined with file dir)", cfg.PBDataDir, "./env_data")
		}
	})

	t.Run("env var set to spaces falls through to file", func(t *testing.T) {
		dir := t.TempDir()
		envPath := filepath.Join(dir, EnvFileName)
		content := "PORT=8099\nPB_DATA_DIR=./file_data\n"
		if err := os.WriteFile(envPath, []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
		env := map[string]string{
			"PORT":        "   ",
			"PB_DATA_DIR": "\t  ",
		}
		cfg, _, err := LoadWithEnvFile(mapLookup(env), envPath)
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if cfg.Port != 8099 {
			t.Errorf("Port = %d, want 8099", cfg.Port)
		}
		wantDir := filepath.Join(dir, "file_data")
		if cfg.PBDataDir != wantDir {
			t.Errorf("PBDataDir = %q, want %q", cfg.PBDataDir, wantDir)
		}
	})

	t.Run("absolute PB_DATA_DIR in file is preserved", func(t *testing.T) {
		dir := t.TempDir()
		absTarget := filepath.Join(t.TempDir(), "custom_pb")
		envPath := filepath.Join(dir, EnvFileName)
		if err := os.WriteFile(envPath, []byte("PB_DATA_DIR="+absTarget+"\n"), 0o600); err != nil {
			t.Fatal(err)
		}
		cfg, _, err := LoadWithEnvFile(mapLookup(nil), envPath)
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if cfg.PBDataDir != absTarget {
			t.Errorf("PBDataDir = %q, want %q", cfg.PBDataDir, absTarget)
		}
	})

	t.Run("unreadable file returns error naming path and reason without value", func(t *testing.T) {
		if runtime.GOOS == "windows" {
			t.Skip("chmod 000 is not enforced on Windows")
		}
		if os.Geteuid() == 0 {
			t.Skip("running as root bypasses chmod 000")
		}
		dir := t.TempDir()
		envPath := filepath.Join(dir, EnvFileName)
		if err := os.WriteFile(envPath, []byte("USER_PASSWORD=super-secret-value\n"), 0o600); err != nil {
			t.Fatal(err)
		}
		if err := os.Chmod(envPath, 0o000); err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = os.Chmod(envPath, 0o600) })

		_, _, err := LoadWithEnvFile(mapLookup(nil), envPath)
		if err == nil {
			t.Fatal("expected error for unreadable env file, got nil")
		}
		if !strings.Contains(err.Error(), envPath) {
			t.Errorf("error %q does not contain path %q", err.Error(), envPath)
		}
		if strings.Contains(err.Error(), "super-secret-value") {
			t.Errorf("error leaked secret value: %q", err.Error())
		}
	})

	t.Run("file warnings returned without secret values", func(t *testing.T) {
		dir := t.TempDir()
		envPath := filepath.Join(dir, EnvFileName)
		if err := os.WriteFile(envPath, []byte("BAD_KEY=s3cret-sentinel\nPORT=8094\n"), 0o600); err != nil {
			t.Fatal(err)
		}
		cfg, warnings, err := LoadWithEnvFile(mapLookup(nil), envPath)
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if cfg.Port != 8094 {
			t.Errorf("Port = %d, want 8094", cfg.Port)
		}
		if len(warnings) != 1 || !strings.Contains(warnings[0], "BAD_KEY") {
			t.Fatalf("unexpected warnings: %v", warnings)
		}
		if strings.Contains(warnings[0], "s3cret-sentinel") {
			t.Errorf("warning leaked secret: %q", warnings[0])
		}
	})
}

func TestLoadDataCopy(t *testing.T) {
	tests := []struct {
		name    string
		raw     string
		set     bool
		want    bool
		wantErr string
	}{
		{name: "unset defaults to on", set: false, want: true},
		{name: "empty defaults to on", raw: "", set: true, want: true},
		{name: "spaces defaults to on", raw: "   \t ", set: true, want: true},
		{name: "lowercase on", raw: "on", set: true, want: true},
		{name: "uppercase ON", raw: "ON", set: true, want: true},
		{name: "mixed On", raw: "On", set: true, want: true},
		{name: "trimmed on", raw: "  on  ", set: true, want: true},
		{name: "lowercase off", raw: "off", set: true, want: false},
		{name: "uppercase OFF", raw: "OFF", set: true, want: false},
		{name: "mixed Off", raw: "Off", set: true, want: false},
		{name: "trimmed OFF", raw: "  OFF  ", set: true, want: false},
		{name: "invalid true", raw: "true", set: true, wantErr: "DATA_COPY"},
		{name: "invalid false", raw: "false", set: true, wantErr: "DATA_COPY"},
		{name: "invalid 1", raw: "1", set: true, wantErr: "DATA_COPY"},
		{name: "invalid 0", raw: "0", set: true, wantErr: "DATA_COPY"},
		{name: "invalid yes", raw: "yes", set: true, wantErr: "DATA_COPY"},
		{name: "invalid bogus", raw: "bogus", set: true, wantErr: "DATA_COPY"},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			env := map[string]string{}
			if tc.set {
				env["DATA_COPY"] = tc.raw
			}
			cfg, err := LoadFrom(mapLookup(env))
			if tc.wantErr != "" {
				if err == nil {
					t.Fatalf("expected error mentioning %q, got nil", tc.wantErr)
				}
				if !strings.Contains(err.Error(), tc.wantErr) {
					t.Errorf("error %q does not mention %q", err.Error(), tc.wantErr)
				}
				return
			}
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if cfg.DataCopy != tc.want {
				t.Errorf("DataCopy = %v, want %v", cfg.DataCopy, tc.want)
			}
		})
	}

	t.Run("from env file and overridden by real env", func(t *testing.T) {
		dir := t.TempDir()
		envPath := filepath.Join(dir, EnvFileName)
		if err := os.WriteFile(envPath, []byte("DATA_COPY=off\n"), 0o600); err != nil {
			t.Fatal(err)
		}
		cfg, _, err := LoadWithEnvFile(mapLookup(nil), envPath)
		if err != nil {
			t.Fatalf("file only failed: %v", err)
		}
		if cfg.DataCopy {
			t.Errorf("expected DataCopy=false from env file")
		}

		cfg, _, err = LoadWithEnvFile(mapLookup(map[string]string{"DATA_COPY": "ON"}), envPath)
		if err != nil {
			t.Fatalf("env override failed: %v", err)
		}
		if !cfg.DataCopy {
			t.Errorf("expected DataCopy=true when env overrides file")
		}
	})
}
