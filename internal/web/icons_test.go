package web

import (
	"bytes"
	"html/template"
	"io/fs"
	"regexp"
	"sort"
	"strings"
	"testing"
)

const iconPartialPath = "templates/partials/icon.html"

var (
	iconUseRE    = regexp.MustCompile(`\{\{-?\s*template\s+"icon-([A-Za-z0-9_-]+)"`)
	iconDefineRE = regexp.MustCompile(`\{\{-?\s*define\s+"icon-([A-Za-z0-9_-]+)"`)
)

// maxIcons is the cap from decision 29, raised to 21 in decision 37, to 27 in decision 48,
// and to 28 in decision 49 (V1X-PROJECTS.md section 5).
const maxIcons = 28

func iconSet(t *testing.T) map[string]bool {
	t.Helper()
	raw, err := fs.ReadFile(Templates, iconPartialPath)
	if err != nil {
		t.Fatal(err)
	}
	set := map[string]bool{}
	for _, m := range iconDefineRE.FindAllStringSubmatch(string(raw), -1) {
		if set[m[1]] {
			t.Errorf("icon %q defined twice", m[1])
		}
		set[m[1]] = true
	}
	return set
}

// iconUses returns icon name -> template files using it (icon.html excluded).
func iconUses(t *testing.T) map[string][]string {
	t.Helper()
	uses := map[string][]string{}
	err := fs.WalkDir(Templates, "templates", func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() || path == iconPartialPath || !strings.HasSuffix(path, ".html") {
			return err
		}
		raw, err := fs.ReadFile(Templates, path)
		if err != nil {
			return err
		}
		for _, m := range iconUseRE.FindAllStringSubmatch(string(raw), -1) {
			uses[m[1]] = append(uses[m[1]], path)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	return uses
}

func TestIconNamesUsedExistAndSetHasNoUnused(t *testing.T) {
	set := iconSet(t)
	uses := iconUses(t)

	if len(set) == 0 || len(set) > maxIcons {
		t.Fatalf("icon set has %d icons, want 1..%d", len(set), maxIcons)
	}
	for name, files := range uses {
		if !set[name] {
			t.Errorf("icon %q is used in %v but not defined in %s", name, files, iconPartialPath)
		}
	}
	var unused []string
	for name := range set {
		if len(uses[name]) == 0 {
			unused = append(unused, name)
		}
	}
	sort.Strings(unused)
	if len(unused) > 0 {
		t.Errorf("icons defined but never used: %v", unused)
	}
}

func iconTemplates(t *testing.T) *template.Template {
	t.Helper()
	tmpl, err := template.New("icons").ParseFS(Templates, iconPartialPath)
	if err != nil {
		t.Fatal(err)
	}
	return tmpl
}

func TestEveryIconIsDecorativeSVG(t *testing.T) {
	tmpl := iconTemplates(t)
	for name := range iconSet(t) {
		t.Run(name, func(t *testing.T) {
			var buf bytes.Buffer
			if err := tmpl.ExecuteTemplate(&buf, "icon-"+name, nil); err != nil {
				t.Fatal(err)
			}
			out := buf.String()
			for _, want := range []string{
				`<svg class="icon" aria-hidden="true" focusable="false" width="1em" height="1em" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round">`,
				`</svg>`,
			} {
				if !strings.Contains(out, want) {
					t.Errorf("icon %q missing %q in %s", name, want, out)
				}
			}
			if strings.Count(out, "<svg") != 1 {
				t.Errorf("icon %q must hold exactly one <svg>: %s", name, out)
			}
			for _, bad := range []string{"<title", "<desc", "<script", "<style", "<use", "<image", "href=", "style=", "role=", "aria-label"} {
				if strings.Contains(strings.ToLower(out), bad) {
					t.Errorf("icon %q contains forbidden %q: %s", name, bad, out)
				}
			}
			if strings.TrimSpace(out) != out {
				t.Errorf("icon %q output has surrounding whitespace: %q", name, out)
			}
		})
	}
}

func TestCategoriesAndTagsIconsAreDistinct(t *testing.T) {
	tmpl := iconTemplates(t)
	var catBuf, tagBuf bytes.Buffer
	if err := tmpl.ExecuteTemplate(&catBuf, "icon-categories", nil); err != nil {
		t.Fatal(err)
	}
	if err := tmpl.ExecuteTemplate(&tagBuf, "icon-tags", nil); err != nil {
		t.Fatal(err)
	}
	if catBuf.String() == tagBuf.String() {
		t.Errorf("icon-categories and icon-tags rendered identical SVGs: %s", catBuf.String())
	}
}

func TestUnknownIconFailsRender(t *testing.T) {
	tmpl, err := template.New("page").ParseFS(Templates, iconPartialPath)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := tmpl.New("bad").Parse(`<a>{{ template "icon-does-not-exist" }}Label</a>`); err != nil {
		t.Fatal(err)
	}
	var buf bytes.Buffer
	if err := tmpl.ExecuteTemplate(&buf, "bad", nil); err == nil {
		t.Fatalf("unknown icon rendered silently: %q", buf.String())
	}
}

func TestIconPartialIsParsedWithEveryPage(t *testing.T) {
	// Pages and the htmx partial set both parse templates/partials/*.html,
	// so icon.html must live there.
	if _, err := fs.Stat(Templates, iconPartialPath); err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(iconPartialPath, "templates/partials/") {
		t.Fatalf("icon partial outside templates/partials: %s", iconPartialPath)
	}
}
