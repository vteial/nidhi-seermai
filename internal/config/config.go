package config

import (
	"errors"
	"fmt"
	"log/slog"
	"net"
	"net/mail"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"
	_ "time/tzdata"
	"unicode/utf8"
)

const (
	DefaultPort       = 8090
	DefaultBind       = "127.0.0.1"
	DefaultPBDataDir  = "./pb_data"
	DefaultAuthMode   = "single"
	DefaultAppTZ      = "Asia/Kolkata"
	DefaultAIMode     = "rules"
	DefaultDataCopy   = true
	MinPasswordLength = 8
)

var (
	validAuthModes = []string{"single", "multi"}
	validAIModes   = []string{"rules", "local", "cloud", "none"}
)

// Config holds runtime configuration loaded from environment variables.
type Config struct {
	Port             int
	Bind             string
	PBDataDir        string
	AuthMode         string
	AppTZ            string
	Location         *time.Location
	AIMode           string
	DataCopy         bool
	AdminEmail       string
	AdminPassword    string
	UserEmail        string
	UserPassword     string
	TestUserEmail    string
	TestUserPassword string
}

// Addr returns the host:port TCP address to bind the HTTP server to.
func (c Config) Addr() string {
	return net.JoinHostPort(c.Bind, strconv.Itoa(c.Port))
}

// EnvFilePath returns the expected path of nidhi-seermai.env beside the running executable.
func EnvFilePath() (string, error) {
	exe, err := os.Executable()
	if err != nil {
		return "", fmt.Errorf("locate executable: %w", err)
	}
	resolved, err := filepath.EvalSymlinks(exe)
	if err != nil {
		return "", fmt.Errorf("resolve executable symlinks: %w", err)
	}
	return filepath.Join(filepath.Dir(resolved), EnvFileName), nil
}

// Load reads and validates configuration from the process environment layered over
// an optional nidhi-seermai.env file beside the executable.
func Load() (Config, error) {
	envPath, err := EnvFilePath()
	if err != nil {
		return Config{}, err
	}
	cfg, warnings, err := LoadWithEnvFile(os.LookupEnv, envPath)
	for _, w := range warnings {
		slog.Default().Warn("env file warning", "file", envPath, "detail", w)
	}
	return cfg, err
}

// LoadWithEnvFile loads configuration from envLookup layered over envFilePath.
// Non-empty environment values win over file values, which win over defaults.
// A relative PB_DATA_DIR from the file is resolved against the file's directory;
// a relative value from envLookup or the default stays relative to the working directory.
func LoadWithEnvFile(envLookup func(string) (string, bool), envFilePath string) (Config, []string, error) {
	var fileValues map[string]string
	var warnings []string

	if envFilePath != "" {
		f, err := os.Open(envFilePath)
		if err != nil {
			if !errors.Is(err, os.ErrNotExist) {
				return Config{}, nil, fmt.Errorf("read env file %s: %w", envFilePath, err)
			}
		} else {
			defer f.Close()
			parsed, w, parseErr := ParseEnvFile(f)
			if parseErr != nil {
				return Config{}, nil, fmt.Errorf("read env file %s: %w", envFilePath, parseErr)
			}
			fileValues = parsed
			warnings = w
		}
	}

	pbDataDirFromFile := false
	layered := func(key string) (string, bool) {
		if v, ok := lookupTrimmed(envLookup, key); ok {
			return v, true
		}
		if fileValues != nil {
			if v, ok := fileValues[key]; ok && strings.TrimSpace(v) != "" {
				if key == "PB_DATA_DIR" {
					pbDataDirFromFile = true
				}
				return v, true
			}
		}
		return "", false
	}

	cfg, err := LoadFrom(layered)
	if err != nil {
		return Config{}, warnings, err
	}

	if pbDataDirFromFile && !filepath.IsAbs(cfg.PBDataDir) {
		cfg.PBDataDir = filepath.Join(filepath.Dir(envFilePath), cfg.PBDataDir)
	}

	return cfg, warnings, nil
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
		DataCopy:  DefaultDataCopy,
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

	if v, ok := lookupTrimmed(lookup, "DATA_COPY"); ok {
		switch strings.ToLower(v) {
		case "on":
			cfg.DataCopy = true
		case "off":
			cfg.DataCopy = false
		default:
			return Config{}, fmt.Errorf("invalid DATA_COPY %q: must be on or off", v)
		}
	}

	if v, ok := lookupTrimmed(lookup, "ADMIN_EMAIL"); ok {
		if err := validateEmail(v); err != nil {
			return Config{}, fmt.Errorf("invalid ADMIN_EMAIL %q: %w", v, err)
		}
		cfg.AdminEmail = v
	}

	if v, ok := lookupTrimmed(lookup, "ADMIN_PASSWORD"); ok {
		if utf8.RuneCountInString(v) < MinPasswordLength {
			return Config{}, fmt.Errorf("invalid ADMIN_PASSWORD: must be at least %d characters", MinPasswordLength)
		}
		cfg.AdminPassword = v
	}

	if v, ok := lookupTrimmed(lookup, "USER_EMAIL"); ok {
		if err := validateEmail(v); err != nil {
			return Config{}, fmt.Errorf("invalid USER_EMAIL %q: %w", v, err)
		}
		cfg.UserEmail = v
	}

	if v, ok := lookupTrimmed(lookup, "USER_PASSWORD"); ok {
		if utf8.RuneCountInString(v) < MinPasswordLength {
			return Config{}, fmt.Errorf("invalid USER_PASSWORD: must be at least %d characters", MinPasswordLength)
		}
		cfg.UserPassword = v
	}

	if v, ok := lookupTrimmed(lookup, "TEST_USER_EMAIL"); ok {
		if err := validateEmail(v); err != nil {
			return Config{}, fmt.Errorf("invalid TEST_USER_EMAIL %q: %w", v, err)
		}
		cfg.TestUserEmail = v
	}

	if v, ok := lookupTrimmed(lookup, "TEST_USER_PASSWORD"); ok {
		if utf8.RuneCountInString(v) < MinPasswordLength {
			return Config{}, fmt.Errorf("invalid TEST_USER_PASSWORD: must be at least %d characters", MinPasswordLength)
		}
		cfg.TestUserPassword = v
	}

	if cfg.TestUserEmail != "" {
		if cfg.UserEmail != "" && strings.EqualFold(cfg.TestUserEmail, cfg.UserEmail) {
			return Config{}, fmt.Errorf("invalid TEST_USER_EMAIL %q: must differ from USER_EMAIL", cfg.TestUserEmail)
		}
		if cfg.AdminEmail != "" && strings.EqualFold(cfg.TestUserEmail, cfg.AdminEmail) {
			return Config{}, fmt.Errorf("invalid TEST_USER_EMAIL %q: must differ from ADMIN_EMAIL", cfg.TestUserEmail)
		}
	}

	return cfg, nil
}

func validateEmail(s string) error {
	addr, err := mail.ParseAddress(s)
	if err != nil || addr.Address != s {
		return fmt.Errorf("must be a valid email address")
	}
	at := strings.LastIndexByte(addr.Address, '@')
	if at <= 0 || at >= len(addr.Address)-1 {
		return fmt.Errorf("must be a valid email address")
	}
	domain := addr.Address[at+1:]
	if !strings.Contains(domain, ".") || strings.HasPrefix(domain, ".") || strings.HasSuffix(domain, ".") {
		return fmt.Errorf("must be a valid email address")
	}
	return nil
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
