package ui_test

import (
	"encoding/json"
	"io"
	"net/http"
	"os"
	"regexp"
	"strings"
	"testing"

	"github.com/pocketbase/pocketbase/tests"
	"github.com/vteial/nidhi-seermai/internal/ui"
)

func TestBrandAssetsServedWithoutSession(t *testing.T) {
	cases := []struct{ path, ctype, marker string }{
		{"/static/brand/manifest.webmanifest", "application/manifest+json", "short_name"},
		{"/static/brand/logo.svg", "image/svg+xml", "<svg"},
		{"/static/brand/favicon.svg", "image/svg+xml", "<svg"},
		{"/static/brand/icon-full-bleed.svg", "image/svg+xml", "<svg"},
		{"/static/brand/favicon-32.png", "image/png", "IHDR"},
		{"/static/brand/icon-192.png", "image/png", "IHDR"},
		{"/static/brand/icon-512.png", "image/png", "IHDR"},
		{"/static/brand/apple-touch-icon.png", "image/png", "IHDR"},
		{"/static/brand/icon-maskable-512.png", "image/png", "IHDR"},
	}
	for _, c := range cases {
		t.Run(c.path, func(t *testing.T) {
			app, _, _ := newSeededApp(t)
			(&tests.ApiScenario{
				Name:            c.path,
				Method:          http.MethodGet,
				URL:             c.path,
				ExpectedStatus:  http.StatusOK,
				ExpectedContent: []string{c.marker},
				TestAppFactory:  func(t testing.TB) *tests.TestApp { return app },
				AfterTestFunc: func(t testing.TB, _ *tests.TestApp, res *http.Response) {
					if got := res.Header.Get("Content-Type"); got != c.ctype {
						t.Errorf("Content-Type = %q, want %q", got, c.ctype)
					}
					if got := res.Header.Get("Content-Security-Policy"); got != ui.ContentSecurityPolicyForTest {
						t.Errorf("CSP = %q, want %q", got, ui.ContentSecurityPolicyForTest)
					}
					if res.Header.Get("X-Content-Type-Options") != "nosniff" ||
						res.Header.Get("Referrer-Policy") != "same-origin" ||
						res.Header.Get("X-Frame-Options") != "DENY" {
						t.Errorf("security headers changed: %v", res.Header)
					}
				},
			}).Test(t)
		})
	}
}

func TestBrandHeadAndMarkup(t *testing.T) {
	headLinks := []string{
		`<link rel="icon" href="/static/brand/favicon.svg" type="image/svg+xml">`,
		`<link rel="icon" href="/static/brand/favicon-32.png" sizes="32x32" type="image/png">`,
		`<link rel="apple-touch-icon" href="/static/brand/apple-touch-icon.png">`,
		`<link rel="manifest" href="/static/brand/manifest.webmanifest">`,
		`<meta name="theme-color" content="#bf5333">`,
	}
	inlineStyle := regexp.MustCompile(`(?i)\sstyle\s*=`)
	inlineScript := regexp.MustCompile(`(?is)<script(?:\s[^>]*)?>`)
	srcScript := regexp.MustCompile(`(?i)<script\s[^>]*\bsrc=`)
	check := func(t testing.TB, body string, want []string) {
		for _, w := range append(append([]string{}, headLinks...), want...) {
			if !strings.Contains(body, w) {
				t.Errorf("body missing %q", w)
			}
		}
		if strings.Contains(body, `data:,`) {
			t.Error(`"data:," icon still present`)
		}
		if inlineStyle.MatchString(body) {
			t.Error("inline style attribute present")
		}
		for _, m := range inlineScript.FindAllString(body, -1) {
			if !srcScript.MatchString(m) {
				t.Errorf("inline script %q", m)
			}
		}
	}

	t.Run("login", func(t *testing.T) {
		app, _, _ := newSeededApp(t)
		(&tests.ApiScenario{
			Name: "GET /login", Method: http.MethodGet, URL: "/login",
			ExpectedStatus: http.StatusOK,
			ExpectedContent: []string{
				`<img class="login-logo" src="/static/brand/logo.svg" alt="" width="56" height="56">`,
				`Every rupee, in its place.`,
			},
			NotExpectedContent: []string{`class="brand-link"`},
			TestAppFactory:     func(t testing.TB) *tests.TestApp { return app },
			AfterTestFunc: func(t testing.TB, _ *tests.TestApp, res *http.Response) {
				body := readBody(t, res)
				check(t, body, nil)
			},
		}).Test(t)
	})

	t.Run("add", func(t *testing.T) {
		app, _, tok := newSeededApp(t)
		(&tests.ApiScenario{
			Name: "GET /add", Method: http.MethodGet, URL: "/add",
			Headers:        map[string]string{"Cookie": ui.SessionCookieName + "=" + tok},
			ExpectedStatus: http.StatusOK,
			ExpectedContent: []string{
				`Type it. Check it. Save it.`,
				`<a href="/" class="brand-link"><img src="/static/brand/logo.svg" alt="" width="28" height="28"><strong>Nidhi Seermai</strong></a>`,
			},
			TestAppFactory: func(t testing.TB) *tests.TestApp { return app },
			AfterTestFunc: func(t testing.TB, _ *tests.TestApp, res *http.Response) {
				check(t, readBody(t, res), nil)
			},
		}).Test(t)
	})
}

func TestBrandI18nKeys(t *testing.T) {
	b, err := os.ReadFile("../i18n/messages/en.json")
	if err != nil {
		t.Fatal(err)
	}
	var m map[string]string
	if err := json.Unmarshal(b, &m); err != nil {
		t.Fatal(err)
	}
	if m["app.tagline"] != "Every rupee, in its place." {
		t.Errorf("app.tagline = %q", m["app.tagline"])
	}
	if m["add.flow_hint"] != "Type it. Check it. Save it." {
		t.Errorf("add.flow_hint = %q", m["add.flow_hint"])
	}
}

func readBody(t testing.TB, res *http.Response) string {
	t.Helper()
	b, err := io.ReadAll(res.Body)
	if err != nil {
		t.Fatalf("read body: %v", err)
	}
	if len(b) == 0 {
		t.Fatal("empty response body")
	}
	return string(b)
}
