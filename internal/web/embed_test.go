package web

import (
	"html/template"
	"io/fs"
	"testing"
)

func TestEmbeddedStaticAssets(t *testing.T) {
	required := []string{
		"static/pico.min.css",
		"static/htmx.min.js",
		"static/app.css",
		"static/theme-init.js",
		"static/app.js",
		"static/PICO-LICENSE",
		"static/HTMX-LICENSE",
		"static/VENDOR.md",
	}

	for _, path := range required {
		b, err := fs.ReadFile(Static, path)
		if err != nil {
			t.Fatalf("failed to read embedded static asset %q: %v", path, err)
		}
		if len(b) == 0 {
			t.Errorf("embedded static asset %q is empty", path)
		}
	}
}

func TestEmbeddedTemplatesParse(t *testing.T) {
	pages := []string{
		"templates/pages/login.html",
		"templates/pages/add.html",
		"templates/pages/ledger.html",
		"templates/pages/edit.html",
		"templates/pages/summary.html",
		"templates/pages/trash.html",
		"templates/pages/settings.html",
	}

	funcs := template.FuncMap{
		"T":     func(key string, _ ...any) string { return key },
		"asset": func(name string) (string, error) { return "/static/" + name, nil },
	}

	for _, page := range pages {
		t.Run(page, func(t *testing.T) {
			tmpl, err := template.New("layout").Funcs(funcs).ParseFS(
				Templates,
				"templates/layout.html",
				"templates/partials/*.html",
				page,
			)
			if err != nil {
				t.Fatalf("failed to parse %q with layout and partials: %v", page, err)
			}
			if tmpl.Lookup("layout") == nil || tmpl.Lookup("content") == nil {
				t.Fatalf("parsed %q missing layout or content template", page)
			}
		})
	}
}
