package config

import (
	"bytes"
	"fmt"
	"io"
	"strings"
)

// EnvFileName is the optional configuration file looked up beside the running executable.
const EnvFileName = "nidhi-seermai.env"

var knownEnvKeys = map[string]bool{
	"PORT":               true,
	"BIND":               true,
	"PB_DATA_DIR":        true,
	"AUTH_MODE":          true,
	"APP_TZ":             true,
	"AI_MODE":            true,
	"ADMIN_EMAIL":        true,
	"ADMIN_PASSWORD":     true,
	"USER_EMAIL":         true,
	"USER_PASSWORD":      true,
	"TEST_USER_EMAIL":    true,
	"TEST_USER_PASSWORD": true,
	"DATA_COPY":          true,
}

// ParseEnvFile reads KEY=value lines from r and returns recognized key-value pairs
// alongside warnings for ignored lines. Warnings never include values.
func ParseEnvFile(r io.Reader) (map[string]string, []string, error) {
	data, err := io.ReadAll(r)
	if err != nil {
		return nil, nil, err
	}

	// Strip a single leading UTF-8 byte order mark (Windows Notepad).
	data = bytes.TrimPrefix(data, []byte{0xEF, 0xBB, 0xBF})

	values := make(map[string]string)
	if len(data) == 0 {
		return values, nil, nil
	}

	var warnings []string
	lines := strings.Split(string(data), "\n")
	for i, line := range lines {
		lineNum := i + 1
		line = strings.TrimSuffix(line, "\r")

		// Trim spaces and tabs only (not '\r') so line-ending handling stays explicit.
		trimmedLine := strings.Trim(line, " \t")
		if trimmedLine == "" || strings.HasPrefix(trimmedLine, "#") {
			continue
		}

		idx := strings.IndexByte(line, '=')
		if idx < 0 {
			warnings = append(warnings, fmt.Sprintf("line %d: missing '=' (ignored)", lineNum))
			continue
		}

		key := strings.Trim(line[:idx], " \t")
		val := strings.Trim(line[idx+1:], " \t")
		if key == "" {
			warnings = append(warnings, fmt.Sprintf("line %d: empty key (ignored)", lineNum))
			continue
		}

		if len(val) >= 2 && ((val[0] == '"' && val[len(val)-1] == '"') || (val[0] == '\'' && val[len(val)-1] == '\'')) {
			val = val[1 : len(val)-1]
		}

		if !knownEnvKeys[key] {
			warnings = append(warnings, fmt.Sprintf("line %d: unknown key %q (ignored)", lineNum, key))
			continue
		}

		values[key] = val
	}

	return values, warnings, nil
}
