package ui_test

import (
	"crypto/sha256"
	"encoding/hex"
	"io/fs"
	"net/http"
	"testing"

	"github.com/pocketbase/pocketbase/tests"
	"github.com/vteial/nidhi-seermai/internal/ui"
	"github.com/vteial/nidhi-seermai/internal/web"
)

const (
	cacheCurrent = "public, max-age=31536000, immutable"
	cacheShort   = "public, max-age=3600, must-revalidate"
)

// embeddedDigest hashes the embedded file independently of the ui package.
func embeddedDigest(t testing.TB, name string) [32]byte {
	t.Helper()
	data, err := fs.ReadFile(web.Static, "static/"+name)
	if err != nil {
		t.Fatalf("read embedded %s: %v", name, err)
	}
	return sha256.Sum256(data)
}

func shortHash(t testing.TB, name string) string {
	sum := embeddedDigest(t, name)
	return hex.EncodeToString(sum[:])[:12]
}

func TestStaticCachePolicyByVersion(t *testing.T) {
	cur := shortHash(t, "app.js")
	sum := embeddedDigest(t, "app.js")
	etag := `"` + hex.EncodeToString(sum[:16]) + `"`

	cases := []struct {
		name      string
		url       string
		ifNone    string
		status    int
		wantCache string
		content   []string
	}{
		{"current v is immutable", "/static/app.js?v=" + cur, "", http.StatusOK, cacheCurrent, []string{"htmx"}},
		{"wrong v is short", "/static/app.js?v=000000000000", "", http.StatusOK, cacheShort, []string{"htmx"}},
		{"no v is short", "/static/app.js", "", http.StatusOK, cacheShort, []string{"htmx"}},
		{"empty v is short", "/static/app.js?v=", "", http.StatusOK, cacheShort, []string{"htmx"}},
		{"304 with current v keeps immutable", "/static/app.js?v=" + cur, etag, http.StatusNotModified, cacheCurrent, nil},
		{"304 without v keeps short", "/static/app.js", etag, http.StatusNotModified, cacheShort, nil},
		{"unknown asset is 404", "/static/nope.js?v=" + cur, "", http.StatusNotFound, "", []string{`"status":404`}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			app, _, _ := newSeededApp(t)
			headers := map[string]string{}
			if tc.ifNone != "" {
				headers["If-None-Match"] = tc.ifNone
			}
			(&tests.ApiScenario{
				Name:            tc.name,
				Method:          http.MethodGet,
				URL:             tc.url,
				Headers:         headers,
				ExpectedStatus:  tc.status,
				ExpectedContent: tc.content,
				TestAppFactory:  func(testing.TB) *tests.TestApp { return app },
				AfterTestFunc: func(t testing.TB, _ *tests.TestApp, res *http.Response) {
					if got := res.Header.Get("Cache-Control"); tc.status != http.StatusNotFound && got != tc.wantCache {
						t.Errorf("Cache-Control = %q, want %q", got, tc.wantCache)
					}
					if tc.status != http.StatusNotFound && res.Header.Get("ETag") != etag {
						t.Errorf("ETag = %q, want %q", res.Header.Get("ETag"), etag)
					}
				},
			}).Test(t)
		})
	}
}

func TestPagesUseVersionedAssets(t *testing.T) {
	layout := []string{"pico.min.css", "app.css", "theme-init.js", "htmx.min.js", "app.js"}

	t.Run("login", func(t *testing.T) {
		wants := make([]string, 0, len(layout))
		for _, n := range layout {
			wants = append(wants, "/static/"+n+"?v="+shortHash(t, n)+`"`)
		}
		app2, _, _ := newSeededApp(t)
		(&tests.ApiScenario{
			Name: "login assets", Method: http.MethodGet, URL: "/login", ExpectedStatus: http.StatusOK,
			ExpectedContent:    wants,
			NotExpectedContent: []string{`/static/app.js"`, `/static/app.css"`, `/static/pico.min.css"`, `/static/htmx.min.js"`, `/static/theme-init.js"`},
			TestAppFactory:     func(testing.TB) *tests.TestApp { return app2 },
		}).Test(t)
	})

	t.Run("add", func(t *testing.T) {
		app, _, tok := newSeededApp(t)
		wants := make([]string, 0, 6)
		for _, n := range append(append([]string{}, layout...), "quickadd.js") {
			wants = append(wants, "/static/"+n+"?v="+shortHash(t, n)+`"`)
		}
		(&tests.ApiScenario{
			Name: "add assets", Method: http.MethodGet, URL: "/add", ExpectedStatus: http.StatusOK,
			Headers:            map[string]string{"Cookie": ui.SessionCookieName + "=" + tok},
			ExpectedContent:    wants,
			NotExpectedContent: []string{`/static/quickadd.js"`, `/static/app.js"`},
			TestAppFactory:     func(testing.TB) *tests.TestApp { return app },
		}).Test(t)
	})
}
