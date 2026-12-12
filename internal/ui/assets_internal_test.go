package ui

import (
	"regexp"
	"testing"
	"testing/fstest"
)

func TestAssetURL(t *testing.T) {
	h, err := newStaticHandlerFS(fstest.MapFS{
		"app.js":   {Data: []byte("console.log(1)")},
		"other.js": {Data: []byte("console.log(2)")},
		"same.js":  {Data: []byte("console.log(1)")},
	})
	if err != nil {
		t.Fatal(err)
	}
	re := regexp.MustCompile(`^/static/app\.js\?v=[0-9a-f]{12}$`)
	got, err := h.assetURL("app.js")
	if err != nil || !re.MatchString(got) {
		t.Fatalf("assetURL(app.js) = %q, %v", got, err)
	}
	other, _ := h.assetURL("other.js")
	if other[len("/static/other.js"):] == got[len("/static/app.js"):] {
		t.Errorf("different contents share a hash: %q %q", got, other)
	}
	same, _ := h.assetURL("same.js")
	if same[len("/static/same.js"):] != got[len("/static/app.js"):] {
		t.Errorf("same contents differ: %q %q", got, same)
	}
	if u, err := h.assetURL("missing.js"); err == nil || u != "" {
		t.Errorf("assetURL(missing.js) = %q, %v; want error", u, err)
	}
}

func TestUnknownAssetFailsTemplateParse(t *testing.T) {
	h, err := newStaticHandlerFS(fstest.MapFS{})
	if err != nil {
		t.Fatal(err)
	}
	// The real templates reference assets by name; with an empty table every
	// page must fail to render rather than emit an unversioned URL.
	r, err := newRenderer(nil, h.assetURL)
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := r.pages["login"]; !ok {
		t.Fatal("login page missing")
	}
	if err := r.pages["login"].ExecuteTemplate(discard{}, "layout", pageData{}); err == nil {
		t.Fatal("expected render error for unknown asset")
	}
}

type discard struct{}

func (discard) Write(p []byte) (int, error) { return len(p), nil }
