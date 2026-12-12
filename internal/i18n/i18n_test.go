package i18n_test

import (
	"bytes"
	"html/template"
	"io/fs"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
	"text/template/parse"

	"github.com/vteial/nidhi-seermai/internal/i18n"
	"github.com/vteial/nidhi-seermai/internal/web"
)

func TestTemplateKeysExistInEn(t *testing.T) {
	bundle, err := i18n.New(slog.New(slog.NewJSONHandler(&bytes.Buffer{}, nil)))
	if err != nil {
		t.Fatalf("i18n.New failed: %v", err)
	}

	var missing []string
	seen := map[string]bool{}

	funcs := template.FuncMap{
		"T":     func(string, ...any) string { return "" },
		"asset": func(string) (string, error) { return "", nil },
	}

	err = fs.WalkDir(web.Templates, "templates", func(path string, d fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		if d.IsDir() || !strings.HasSuffix(path, ".html") {
			return nil
		}

		raw, err := fs.ReadFile(web.Templates, path)
		if err != nil {
			return err
		}

		tmpl, err := template.New(path).Funcs(funcs).Parse(string(raw))
		if err != nil {
			t.Fatalf("parse template %q failed: %v", path, err)
		}

		for _, sub := range tmpl.Templates() {
			if sub == nil || sub.Tree == nil || sub.Tree.Root == nil {
				continue
			}
			for _, key := range extractTKeys(sub.Tree.Root) {
				seen[key] = true
				if !bundle.HasKey("en", key) {
					missing = append(missing, path+": "+key)
				}
			}
		}
		return nil
	})
	if err != nil {
		t.Fatalf("WalkDir(web.Templates) failed: %v", err)
	}

	if len(seen) == 0 {
		t.Fatal("expected at least one T \"key\" call across embedded templates, found 0")
	}

	if len(missing) > 0 {
		slices.Sort(missing)
		t.Fatalf("template i18n keys missing from en.json:\n%s", strings.Join(missing, "\n"))
	}
}

func extractTKeys(node parse.Node) []string {
	var keys []string
	if node == nil {
		return keys
	}

	switch n := node.(type) {
	case *parse.ListNode:
		if n != nil {
			for _, child := range n.Nodes {
				keys = append(keys, extractTKeys(child)...)
			}
		}
	case *parse.ActionNode:
		keys = append(keys, extractTKeys(n.Pipe)...)
	case *parse.PipeNode:
		if n != nil {
			for _, cmd := range n.Cmds {
				keys = append(keys, extractTKeys(cmd)...)
			}
		}
	case *parse.CommandNode:
		if len(n.Args) >= 2 {
			if ident, ok := n.Args[0].(*parse.IdentifierNode); ok && ident.Ident == "T" {
				if str, ok := n.Args[1].(*parse.StringNode); ok {
					keys = append(keys, str.Text)
				}
			}
		}
		for _, arg := range n.Args {
			keys = append(keys, extractTKeys(arg)...)
		}
	case *parse.IfNode:
		keys = append(keys, extractTKeys(n.Pipe)...)
		keys = append(keys, extractTKeys(n.List)...)
		keys = append(keys, extractTKeys(n.ElseList)...)
	case *parse.RangeNode:
		keys = append(keys, extractTKeys(n.Pipe)...)
		keys = append(keys, extractTKeys(n.List)...)
		keys = append(keys, extractTKeys(n.ElseList)...)
	case *parse.WithNode:
		keys = append(keys, extractTKeys(n.Pipe)...)
		keys = append(keys, extractTKeys(n.List)...)
		keys = append(keys, extractTKeys(n.ElseList)...)
	case *parse.TemplateNode:
		keys = append(keys, extractTKeys(n.Pipe)...)
	}

	return keys
}

func TestTaHasNoKeysAbsentFromEn(t *testing.T) {
	bundle, err := i18n.New(nil)
	if err != nil {
		t.Fatalf("i18n.New failed: %v", err)
	}

	var extra []string
	for _, key := range bundle.Keys("ta") {
		if !bundle.HasKey("en", key) {
			extra = append(extra, key)
		}
	}
	if len(extra) > 0 {
		t.Fatalf("ta.json contains keys absent from en.json: %v", extra)
	}
}

func TestFallbackBehaviour(t *testing.T) {
	var logBuf bytes.Buffer
	bundle, err := i18n.New(slog.New(slog.NewJSONHandler(&logBuf, nil)))
	if err != nil {
		t.Fatalf("i18n.New failed: %v", err)
	}

	// Active "ta" serves the approved Tamil text with no warning.
	ta := bundle.Translator("ta")
	if ta.Lang() != "ta" {
		t.Fatalf("ta.Lang() = %q, want %q", ta.Lang(), "ta")
	}
	if got, want := ta.T("nav.add"), loadCatalog(t, "ta")["nav.add"]; got != want || got == "" || got == "Add" {
		t.Errorf("ta.T(\"nav.add\") = %q, want %q", got, want)
	}
	if logBuf.Len() != 0 {
		t.Errorf("expected no warning for an approved Tamil key, got %q", logBuf.String())
	}

	// Missing in both "ta" and "en" returns key itself and logs a warning.
	missingKey := "does.not.exist"
	if got := ta.T(missingKey); got != missingKey {
		t.Errorf("ta.T(%q) = %q, want %q", missingKey, got, missingKey)
	}
	if !strings.Contains(logBuf.String(), missingKey) || !strings.Contains(logBuf.String(), "WARN") {
		t.Errorf("expected WARN log mentioning %q, got %q", missingKey, logBuf.String())
	}

	// Unsupported language normalizes to "en".
	fr := bundle.Translator("fr")
	if fr.Lang() != "en" {
		t.Errorf("Translator(\"fr\").Lang() = %q, want \"en\"", fr.Lang())
	}
}

func TestParamSubstitution(t *testing.T) {
	var logBuf bytes.Buffer
	bundle, err := i18n.New(slog.New(slog.NewJSONHandler(&logBuf, nil)))
	if err != nil {
		t.Fatalf("i18n.New failed: %v", err)
	}

	en := bundle.Translator("en")

	if got, want := en.T("footer.version", "version", "v1.0.0"), "Nidhi Seermai v1.0.0"; got != want {
		t.Errorf("got %q, want %q", got, want)
	}
	if got, want := en.T("footer.signed_in_as", "email", "user@example.invalid"), "Signed in as user@example.invalid"; got != want {
		t.Errorf("got %q, want %q", got, want)
	}

	// Odd argument count logs a warning and still substitutes complete pairs.
	got := en.T("footer.version", "version", "v1.0.0", "dangling")
	if got != "Nidhi Seermai v1.0.0" {
		t.Errorf("odd args got %q, want %q", got, "Nidhi Seermai v1.0.0")
	}
	if !strings.Contains(logBuf.String(), "odd number") {
		t.Errorf("expected warning for odd args, got %q", logBuf.String())
	}
}

func TestLangFromRequest(t *testing.T) {
	tests := []struct {
		name   string
		cookie string
		want   string
	}{
		{name: "no cookie defaults to en", cookie: "", want: "en"},
		{name: "en cookie", cookie: "en", want: "en"},
		{name: "ta cookie", cookie: "ta", want: "ta"},
		{name: "uppercase TA cookie", cookie: "TA", want: "ta"},
		{name: "unsupported cookie falls back to en", cookie: "de", want: "en"},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			req := httptest.NewRequest(http.MethodGet, "/", nil)
			if tc.cookie != "" {
				req.AddCookie(&http.Cookie{Name: i18n.LangCookieName, Value: tc.cookie})
			}
			if got := i18n.LangFromRequest(req); got != tc.want {
				t.Errorf("LangFromRequest() = %q, want %q", got, tc.want)
			}
		})
	}
}

// TestReportMissingTaKeys is report-only: it logs en.json keys not yet present in ta.json (0 since M7a).
func TestReportMissingTaKeys(t *testing.T) {
	bundle, err := i18n.New(nil)
	if err != nil {
		t.Fatalf("i18n.New failed: %v", err)
	}

	enKeys := bundle.Keys("en")
	var missingInTa []string
	for _, key := range enKeys {
		if !bundle.HasKey("ta", key) {
			missingInTa = append(missingInTa, key)
		}
	}

	t.Logf("en.json keys: %d; missing in ta.json (M7a backlog): %d", len(enKeys), len(missingInTa))
	if len(missingInTa) > 0 {
		t.Logf("keys missing in ta.json: %s", strings.Join(missingInTa, ", "))
	}
}
