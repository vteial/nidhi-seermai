package config

import (
	"os"
	"strings"
	"testing"
)

func TestParseEnvFile(t *testing.T) {
	tests := []struct {
		name         string
		input        string
		wantValues   map[string]string
		wantWarnings int
		wantWarnSub  []string
	}{
		{
			name:         "empty file",
			input:        "",
			wantValues:   map[string]string{},
			wantWarnings: 0,
		},
		{
			name:         "comments and blank lines",
			input:        "\n   \n# comment\n   # indented comment\nPORT=8091\n\t\n",
			wantValues:   map[string]string{"PORT": "8091"},
			wantWarnings: 0,
		},
		{
			name:         "double and single quotes",
			input:        "PORT=\"8099\"\nBIND='0.0.0.0'\n",
			wantValues:   map[string]string{"PORT": "8099", "BIND": "0.0.0.0"},
			wantWarnings: 0,
		},
		{
			name:         "only one pair of matching surrounding quotes removed",
			input:        "USER_PASSWORD=\"\"abc\"\"\nADMIN_PASSWORD=''xyz''\n",
			wantValues:   map[string]string{"USER_PASSWORD": `"abc"`, "ADMIN_PASSWORD": `'xyz'`},
			wantWarnings: 0,
		},
		{
			name:         "mismatched quotes kept",
			input:        "USER_PASSWORD=\"abc'\nADMIN_PASSWORD=\"abc\n",
			wantValues:   map[string]string{"USER_PASSWORD": `"abc'`, "ADMIN_PASSWORD": `"abc`},
			wantWarnings: 0,
		},
		{
			name:         "empty quotes",
			input:        "PORT=\"\"\nBIND=''\n",
			wantValues:   map[string]string{"PORT": "", "BIND": ""},
			wantWarnings: 0,
		},
		{
			name:         "hash inside and after value is part of value",
			input:        "USER_PASSWORD=my#pass #not-a-comment\n",
			wantValues:   map[string]string{"USER_PASSWORD": "my#pass #not-a-comment"},
			wantWarnings: 0,
		},
		{
			name:         "spaces around key and value trimmed",
			input:        "  PORT  =  8092  \n\tBIND\t=\t127.0.0.1\t\n",
			wantValues:   map[string]string{"PORT": "8092", "BIND": "127.0.0.1"},
			wantWarnings: 0,
		},
		{
			name:         "CRLF line endings",
			input:        "PORT=8099\r\nBIND=\"127.0.0.1\"\r\n",
			wantValues:   map[string]string{"PORT": "8099", "BIND": "127.0.0.1"},
			wantWarnings: 0,
		},
		{
			name:         "leading UTF-8 BOM stripped",
			input:        "\xEF\xBB\xBFPORT=8099\nBIND=127.0.0.1\n",
			wantValues:   map[string]string{"PORT": "8099", "BIND": "127.0.0.1"},
			wantWarnings: 0,
		},
		{
			name:         "BOM with CRLF",
			input:        "\xEF\xBB\xBFPORT=8099\r\nPB_DATA_DIR=./pb_data\r\n",
			wantValues:   map[string]string{"PORT": "8099", "PB_DATA_DIR": "./pb_data"},
			wantWarnings: 0,
		},
		{
			name:         "duplicates last wins",
			input:        "PORT=8091\nPORT=8092\n",
			wantValues:   map[string]string{"PORT": "8092"},
			wantWarnings: 0,
		},
		{
			name:         "export prefix treated as unknown key",
			input:        "export PORT=1\n",
			wantValues:   map[string]string{},
			wantWarnings: 1,
			wantWarnSub:  []string{"export PORT"},
		},
		{
			name:         "unknown key warns with key name",
			input:        "FOO_BAR=hello\n",
			wantValues:   map[string]string{},
			wantWarnings: 1,
			wantWarnSub:  []string{"FOO_BAR"},
		},
		{
			name:         "line without equals warns",
			input:        "JUST_A_LINE\n",
			wantValues:   map[string]string{},
			wantWarnings: 1,
			wantWarnSub:  []string{"missing '='"},
		},
		{
			name:         "value containing equals splits at first equals",
			input:        "USER_PASSWORD=a=b=c\n",
			wantValues:   map[string]string{"USER_PASSWORD": "a=b=c"},
			wantWarnings: 0,
		},
		{
			name:         "no variable expansion",
			input:        "PB_DATA_DIR=$HOME/pb_data\n",
			wantValues:   map[string]string{"PB_DATA_DIR": "$HOME/pb_data"},
			wantWarnings: 0,
		},
		{
			name: "all 13 known keys accepted",
			input: strings.Join([]string{
				"PORT=8090",
				"BIND=127.0.0.1",
				"PB_DATA_DIR=./pb_data",
				"AUTH_MODE=single",
				"APP_TZ=Asia/Kolkata",
				"AI_MODE=rules",
				"ADMIN_EMAIL=admin@example.invalid",
				"ADMIN_PASSWORD=change-me-admin-pass",
				"USER_EMAIL=user@example.invalid",
				"USER_PASSWORD=change-me-user-pass",
				"TEST_USER_EMAIL=test@example.invalid",
				"TEST_USER_PASSWORD=change-me-test-pass",
				"DATA_COPY=on",
			}, "\n"),
			wantValues: map[string]string{
				"PORT":               "8090",
				"BIND":               "127.0.0.1",
				"PB_DATA_DIR":        "./pb_data",
				"AUTH_MODE":          "single",
				"APP_TZ":             "Asia/Kolkata",
				"AI_MODE":            "rules",
				"ADMIN_EMAIL":        "admin@example.invalid",
				"ADMIN_PASSWORD":     "change-me-admin-pass",
				"USER_EMAIL":         "user@example.invalid",
				"USER_PASSWORD":      "change-me-user-pass",
				"TEST_USER_EMAIL":    "test@example.invalid",
				"TEST_USER_PASSWORD": "change-me-test-pass",
				"DATA_COPY":          "on",
			},
			wantWarnings: 0,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got, warnings, err := ParseEnvFile(strings.NewReader(tc.input))
			if err != nil {
				t.Fatalf("ParseEnvFile returned unexpected error: %v", err)
			}
			if len(warnings) != tc.wantWarnings {
				t.Fatalf("warnings count = %d, want %d: %v", len(warnings), tc.wantWarnings, warnings)
			}
			for _, sub := range tc.wantWarnSub {
				found := false
				for _, w := range warnings {
					if strings.Contains(w, sub) {
						found = true
						break
					}
				}
				if !found {
					t.Errorf("expected warning containing %q, got %v", sub, warnings)
				}
			}
			if len(got) != len(tc.wantValues) {
				t.Fatalf("values = %#v, want %#v", got, tc.wantValues)
			}
			for k, wantV := range tc.wantValues {
				if gotV, ok := got[k]; !ok || gotV != wantV {
					t.Errorf("values[%q] = %q (ok=%v), want %q", k, gotV, ok, wantV)
				}
			}
		})
	}
}

func TestParseEnvFileNoSecretLeak(t *testing.T) {
	const sentinel = "s3cret-sentinel"
	input := "UNKNOWN_SECRET=" + sentinel + "\n" +
		sentinel + "\n" +
		"export USER_PASSWORD=" + sentinel + "\n"

	got, warnings, err := ParseEnvFile(strings.NewReader(input))
	if err != nil {
		t.Fatalf("ParseEnvFile returned unexpected error: %v", err)
	}
	if len(got) != 0 {
		t.Fatalf("expected no parsed values, got %#v", got)
	}
	if len(warnings) != 3 {
		t.Fatalf("warnings count = %d, want 3: %v", len(warnings), warnings)
	}
	if !strings.Contains(warnings[0], "UNKNOWN_SECRET") {
		t.Errorf("warning[0] = %q, want UNKNOWN_SECRET", warnings[0])
	}
	if !strings.Contains(warnings[2], "export USER_PASSWORD") {
		t.Errorf("warning[2] = %q, want export USER_PASSWORD", warnings[2])
	}
	for i, w := range warnings {
		if strings.Contains(w, sentinel) {
			t.Errorf("warning[%d] leaked sentinel value: %q", i, w)
		}
	}
}

func TestExampleEnvFile(t *testing.T) {
	f, err := os.Open("../../nidhi-seermai.env.example")
	if err != nil {
		t.Fatalf("open nidhi-seermai.env.example: %v", err)
	}
	defer f.Close()

	values, warnings, err := ParseEnvFile(f)
	if err != nil {
		t.Fatalf("ParseEnvFile(nidhi-seermai.env.example): %v", err)
	}
	if len(warnings) != 0 {
		t.Fatalf("unexpected warnings in nidhi-seermai.env.example: %v", warnings)
	}

	wantKeys := []string{
		"PORT",
		"BIND",
		"PB_DATA_DIR",
		"APP_TZ",
		"AI_MODE",
		"ADMIN_EMAIL",
		"ADMIN_PASSWORD",
		"USER_EMAIL",
		"USER_PASSWORD",
	}
	for _, k := range wantKeys {
		if _, ok := values[k]; !ok {
			t.Errorf("nidhi-seermai.env.example missing key %q", k)
		}
	}
	if values["PB_DATA_DIR"] != "./pb_data" {
		t.Errorf("PB_DATA_DIR = %q, want %q", values["PB_DATA_DIR"], "./pb_data")
	}
	for k, v := range values {
		if strings.HasSuffix(k, "_EMAIL") && !strings.HasSuffix(v, ".invalid") {
			t.Errorf("%s = %q must end in .invalid", k, v)
		}
		if strings.HasSuffix(k, "_PASSWORD") && !strings.HasPrefix(v, "change-me") {
			t.Errorf("%s must start with change-me", k)
		}
	}
	if _, err := LoadFrom(func(key string) (string, bool) {
		v, ok := values[key]
		return v, ok
	}); err != nil {
		t.Fatalf("LoadFrom(nidhi-seermai.env.example) failed: %v", err)
	}
}
