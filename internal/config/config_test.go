package config

import (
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
}

func TestLoadOverrides(t *testing.T) {
	env := map[string]string{
		"PORT":        "8091",
		"BIND":        "0.0.0.0",
		"PB_DATA_DIR": "/var/lib/oorangadi/pb_data",
		"AUTH_MODE":   "multi",
		"APP_TZ":      "UTC",
		"AI_MODE":     "none",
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
	if cfg.PBDataDir != "/var/lib/oorangadi/pb_data" {
		t.Errorf("PBDataDir = %q, want %q", cfg.PBDataDir, "/var/lib/oorangadi/pb_data")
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
		name    string
		env     map[string]string
		wantSub string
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
}
