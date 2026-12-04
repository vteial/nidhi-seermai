package config

import (
	"fmt"
	"net"
	"os"
	"slices"
	"strconv"
	"strings"
	"time"
	_ "time/tzdata"
)

const (
	DefaultPort      = 8090
	DefaultBind      = "127.0.0.1"
	DefaultPBDataDir = "./pb_data"
	DefaultAuthMode  = "single"
	DefaultAppTZ     = "Asia/Kolkata"
	DefaultAIMode    = "rules"
)

var (
	validAuthModes = []string{"single", "multi"}
	validAIModes   = []string{"rules", "local", "cloud", "none"}
)

// Config holds runtime configuration loaded from environment variables.
type Config struct {
	Port      int
	Bind      string
	PBDataDir string
	AuthMode  string
	AppTZ     string
	Location  *time.Location
	AIMode    string
}

// Addr returns the host:port TCP address to bind the HTTP server to.
func (c Config) Addr() string {
	return net.JoinHostPort(c.Bind, strconv.Itoa(c.Port))
}

// Load reads and validates configuration from the process environment.
func Load() (Config, error) {
	return LoadFrom(os.LookupEnv)
}

// LoadFrom reads and validates configuration using the provided lookup function.
func LoadFrom(lookup func(string) (string, bool)) (Config, error) {
	cfg := Config{
		Port:      DefaultPort,
		Bind:      DefaultBind,
		PBDataDir: DefaultPBDataDir,
		AuthMode:  DefaultAuthMode,
		AppTZ:     DefaultAppTZ,
		AIMode:    DefaultAIMode,
	}

	if v, ok := lookupTrimmed(lookup, "PORT"); ok {
		port, err := strconv.Atoi(v)
		if err != nil || port < 1 || port > 65535 {
			return Config{}, fmt.Errorf("invalid PORT %q: must be an integer between 1 and 65535", v)
		}
		cfg.Port = port
	}

	if v, ok := lookupTrimmed(lookup, "BIND"); ok {
		cfg.Bind = v
	}

	if v, ok := lookupTrimmed(lookup, "PB_DATA_DIR"); ok {
		cfg.PBDataDir = v
	}

	if v, ok := lookupTrimmed(lookup, "AUTH_MODE"); ok {
		cfg.AuthMode = v
	}
	if !slices.Contains(validAuthModes, cfg.AuthMode) {
		return Config{}, fmt.Errorf("invalid AUTH_MODE %q: must be one of %s", cfg.AuthMode, strings.Join(validAuthModes, ", "))
	}

	if v, ok := lookupTrimmed(lookup, "APP_TZ"); ok {
		cfg.AppTZ = v
	}
	loc, err := time.LoadLocation(cfg.AppTZ)
	if err != nil {
		return Config{}, fmt.Errorf("invalid APP_TZ %q: %w", cfg.AppTZ, err)
	}
	cfg.Location = loc

	if v, ok := lookupTrimmed(lookup, "AI_MODE"); ok {
		cfg.AIMode = v
	}
	if !slices.Contains(validAIModes, cfg.AIMode) {
		return Config{}, fmt.Errorf("invalid AI_MODE %q: must be one of %s", cfg.AIMode, strings.Join(validAIModes, ", "))
	}

	return cfg, nil
}

func lookupTrimmed(lookup func(string) (string, bool), key string) (string, bool) {
	raw, ok := lookup(key)
	if !ok {
		return "", false
	}
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return "", false
	}
	return trimmed, true
}
