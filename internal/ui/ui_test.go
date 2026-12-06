package ui_test

import (
	"io"
	"log/slog"
	"net/http"
	"net/url"
	"strings"
	"testing"

	"github.com/pocketbase/pocketbase/apis"
	"github.com/pocketbase/pocketbase/core"
	"github.com/pocketbase/pocketbase/tests"
	pbui "github.com/pocketbase/pocketbase/ui"
	"github.com/vteial/oorangadi/internal/config"
	"github.com/vteial/oorangadi/internal/seed"
	"github.com/vteial/oorangadi/internal/server"
	"github.com/vteial/oorangadi/internal/ui"
	_ "github.com/vteial/oorangadi/migrations"
)

func testConfig() config.Config {
	return config.Config{
		Port:          8090,
		Bind:          "127.0.0.1",
		PBDataDir:     "./pb_data",
		AuthMode:      "single",
		AppTZ:         "Asia/Kolkata",
		AIMode:        "rules",
		AdminEmail:    "admin@example.invalid",
		AdminPassword: "admin-test-password",
		UserEmail:     "user@example.invalid",
		UserPassword:  "user-test-password",
	}
}

func discardLogger() *slog.Logger {
	return slog.New(slog.NewJSONHandler(io.Discard, nil))
}

func newSeededApp(t testing.TB) (*tests.TestApp, *core.Record, string) {
	t.Helper()
	app, err := tests.NewTestApp(t.TempDir())
	if err != nil {
		t.Fatalf("NewTestApp failed: %v", err)
	}
	cfg := testConfig()
	server.Register(app, cfg, discardLogger())
	if err := seed.Run(app, cfg, discardLogger()); err != nil {
		t.Fatalf("seed.Run failed: %v", err)
	}
	user, err := app.FindAuthRecordByEmail("users", cfg.UserEmail)
	if err != nil {
		t.Fatalf("find seeded user failed: %v", err)
	}
	tok, err := user.NewAuthToken()
	if err != nil {
		t.Fatalf("NewAuthToken failed: %v", err)
	}
	return app, user, tok
}

func TestSafeNextPath(t *testing.T) {
	tests := []struct {
		raw  string
		want string
	}{
		{"", "/add"},
		{"/ledger", "/ledger"},
		{"/ledger?month=2026-12", "/ledger?month=2026-12"},
		{"/settings", "/settings"},
		{"https://evil.example/phish", "/add"},
		{"http://evil.example/phish", "/add"},
		{"//evil.example", "/add"},
		{"//evil.example/ledger", "/add"},
		{"/\\evil.example", "/add"},
		{"javascript:alert(1)", "/add"},
		{"/login", "/add"},
		{"/logout", "/add"},
		{"/ledger\r\nX-Injected: 1", "/add"},
	}

	for _, tc := range tests {
		if got := ui.SafeNextPath(tc.raw); got != tc.want {
			t.Errorf("SafeNextPath(%q) = %q, want %q", tc.raw, got, tc.want)
		}
	}
}

func TestRouteGuardAndPublicEndpoints(t *testing.T) {
	protected := []struct {
		path     string
		wantNext string
	}{
		{"/ledger", "/login?next=%2Fledger"},
		{"/add", "/login?next=%2Fadd"},
		{"/summary", "/login?next=%2Fsummary"},
		{"/settings", "/login?next=%2Fsettings"},
	}

	for _, tc := range protected {
		t.Run("unauth GET "+tc.path+" redirects 303 to login", func(t *testing.T) {
			app, _, _ := newSeededApp(t)
			(&tests.ApiScenario{
				Name:           "redirect " + tc.path,
				Method:         http.MethodGet,
				URL:            tc.path,
				ExpectedStatus: http.StatusSeeOther,
				TestAppFactory: func(t testing.TB) *tests.TestApp { return app },
				AfterTestFunc: func(t testing.TB, app *tests.TestApp, res *http.Response) {
					if loc := res.Header.Get("Location"); loc != tc.wantNext {
						t.Errorf("Location = %q, want %q", loc, tc.wantNext)
					}
				},
			}).Test(t)
		})
	}

	t.Run("unauth htmx request returns 401 with HX-Redirect", func(t *testing.T) {
		app, _, _ := newSeededApp(t)
		(&tests.ApiScenario{
			Name:            "htmx unauth",
			Method:          http.MethodGet,
			URL:             "/ledger",
			Headers:         map[string]string{"HX-Request": "true"},
			ExpectedStatus:  http.StatusUnauthorized,
			ExpectedContent: []string{"Sign in required."},
			TestAppFactory:  func(t testing.TB) *tests.TestApp { return app },
			AfterTestFunc: func(t testing.TB, app *tests.TestApp, res *http.Response) {
				if redir := res.Header.Get("HX-Redirect"); redir != "/login" {
					t.Errorf("HX-Redirect = %q, want %q", redir, "/login")
				}
			},
		}).Test(t)
	})

	t.Run("open endpoints: /healthz, /login, /static/pico.min.css, /api/", func(t *testing.T) {
		app1, _, _ := newSeededApp(t)
		(&tests.ApiScenario{
			Name:            "GET /healthz open",
			Method:          http.MethodGet,
			URL:             "/healthz",
			ExpectedStatus:  http.StatusOK,
			ExpectedContent: []string{`"status":"ok"`},
			TestAppFactory:  func(t testing.TB) *tests.TestApp { return app1 },
		}).Test(t)

		app2, _, _ := newSeededApp(t)
		(&tests.ApiScenario{
			Name:            "GET /login open",
			Method:          http.MethodGet,
			URL:             "/login",
			ExpectedStatus:  http.StatusOK,
			ExpectedContent: []string{`<html lang="en">`, `<h1>Sign in</h1>`, `name="email"`, `name="password"`, `htmx-config`},
			TestAppFactory:  func(t testing.TB) *tests.TestApp { return app2 },
		}).Test(t)

		app3, _, _ := newSeededApp(t)
		(&tests.ApiScenario{
			Name:            "GET /static/pico.min.css served with CSS content type and ETag",
			Method:          http.MethodGet,
			URL:             "/static/pico.min.css",
			ExpectedStatus:  http.StatusOK,
			ExpectedContent: []string{"--pico-"},
			TestAppFactory:  func(t testing.TB) *tests.TestApp { return app3 },
			AfterTestFunc: func(t testing.TB, app *tests.TestApp, res *http.Response) {
				if ct := res.Header.Get("Content-Type"); !strings.HasPrefix(ct, "text/css") {
					t.Errorf("Content-Type = %q, want text/css prefix", ct)
				}
				if res.Header.Get("ETag") == "" {
					t.Error("expected ETag header on static asset")
				}
				if res.Header.Get("Cache-Control") == "" {
					t.Error("expected Cache-Control header on static asset")
				}
			},
		}).Test(t)

		app4, _, _ := newSeededApp(t)
		(&tests.ApiScenario{
			Name:            "GET /api/collections/ledger_entries/records bypasses UI route guard",
			Method:          http.MethodGet,
			URL:             "/api/collections/ledger_entries/records",
			ExpectedStatus:  http.StatusOK,
			ExpectedContent: []string{`"items":[]`, `"totalItems":0`},
			TestAppFactory:  func(t testing.TB) *tests.TestApp { return app4 },
			AfterTestFunc: func(t testing.TB, app *tests.TestApp, res *http.Response) {
				if csp := res.Header.Get("Content-Security-Policy"); csp != "" {
					t.Errorf("expected no UI CSP on /api/, got %q", csp)
				}
			},
		}).Test(t)
	})
}

func TestLoginLogoutAndSecurityHeaders(t *testing.T) {
	t.Run("POST /login success sets HttpOnly SameSite=Lax cookie and redirects to safe next", func(t *testing.T) {
		app, _, _ := newSeededApp(t)
		cfg := testConfig()
		form := url.Values{
			"email":    {cfg.UserEmail},
			"password": {cfg.UserPassword},
			"next":     {"/ledger"},
		}
		(&tests.ApiScenario{
			Name:   "login success",
			Method: http.MethodPost,
			URL:    "/login",
			Headers: map[string]string{
				"Content-Type": "application/x-www-form-urlencoded",
			},
			Body:           strings.NewReader(form.Encode()),
			ExpectedStatus: http.StatusSeeOther,
			TestAppFactory: func(t testing.TB) *tests.TestApp { return app },
			AfterTestFunc: func(t testing.TB, app *tests.TestApp, res *http.Response) {
				if loc := res.Header.Get("Location"); loc != "/ledger" {
					t.Errorf("Location = %q, want /ledger", loc)
				}
				var sessCookie *http.Cookie
				for _, c := range res.Cookies() {
					if c.Name == ui.SessionCookieName {
						sessCookie = c
					}
				}
				if sessCookie == nil {
					t.Fatalf("expected %s cookie to be set", ui.SessionCookieName)
				}
				if !sessCookie.HttpOnly {
					t.Error("session cookie must be HttpOnly")
				}
				if sessCookie.SameSite != http.SameSiteLaxMode {
					t.Errorf("session cookie SameSite = %v, want Lax", sessCookie.SameSite)
				}
				if sessCookie.MaxAge <= 0 {
					t.Errorf("session cookie MaxAge = %d, want > 0", sessCookie.MaxAge)
				}
			},
		}).Test(t)
	})

	t.Run("POST /login rejects unsafe next URLs and falls back to /add", func(t *testing.T) {
		for _, badNext := range []string{"https://evil.example/x", "//evil.example"} {
			app, _, _ := newSeededApp(t)
			cfg := testConfig()
			form := url.Values{
				"email":    {cfg.UserEmail},
				"password": {cfg.UserPassword},
				"next":     {badNext},
			}
			(&tests.ApiScenario{
				Name:   "unsafe next " + badNext,
				Method: http.MethodPost,
				URL:    "/login",
				Headers: map[string]string{
					"Content-Type": "application/x-www-form-urlencoded",
				},
				Body:           strings.NewReader(form.Encode()),
				ExpectedStatus: http.StatusSeeOther,
				TestAppFactory: func(t testing.TB) *tests.TestApp { return app },
				AfterTestFunc: func(t testing.TB, app *tests.TestApp, res *http.Response) {
					if loc := res.Header.Get("Location"); loc != "/add" {
						t.Errorf("Location = %q, want /add for unsafe next %q", loc, badNext)
					}
				},
			}).Test(t)
		}
	})

	t.Run("POST /login failure returns 401 with generic error and no cookie", func(t *testing.T) {
		for _, tc := range []struct {
			name     string
			email    string
			password string
		}{
			{"wrong password", "user@example.invalid", "wrong-password-123"},
			{"unknown email", "nobody@example.invalid", "wrong-password-123"},
		} {
			app, _, _ := newSeededApp(t)
			form := url.Values{
				"email":    {tc.email},
				"password": {tc.password},
			}
			(&tests.ApiScenario{
				Name:   tc.name,
				Method: http.MethodPost,
				URL:    "/login",
				Headers: map[string]string{
					"Content-Type": "application/x-www-form-urlencoded",
				},
				Body:            strings.NewReader(form.Encode()),
				ExpectedStatus:  http.StatusUnauthorized,
				ExpectedContent: []string{"Invalid email or password.", `role="alert"`, `aria-invalid="true"`},
				TestAppFactory:  func(t testing.TB) *tests.TestApp { return app },
				AfterTestFunc: func(t testing.TB, app *tests.TestApp, res *http.Response) {
					for _, c := range res.Cookies() {
						if c.Name == ui.SessionCookieName {
							t.Errorf("expected no session cookie on login failure, got %v", c)
						}
					}
				},
			}).Test(t)
		}
	})

	t.Run("authenticated pages render with nav, footer, security headers, and lang cookie", func(t *testing.T) {
		app, user, tok := newSeededApp(t)
		(&tests.ApiScenario{
			Name:   "GET /settings authenticated",
			Method: http.MethodGet,
			URL:    "/settings",
			Headers: map[string]string{
				"Cookie": ui.SessionCookieName + "=" + tok + "; lang=ta",
			},
			ExpectedStatus: http.StatusOK,
			ExpectedContent: []string{
				`<html lang="ta">`,
				`<h1>` + taText(t, "settings.heading") + `</h1>`,
				`data-theme-control`,
				`aria-current="page"`,
				user.Email(),
			},
			TestAppFactory: func(t testing.TB) *tests.TestApp { return app },
			AfterTestFunc: func(t testing.TB, app *tests.TestApp, res *http.Response) {
				if csp := res.Header.Get("Content-Security-Policy"); !strings.Contains(csp, "default-src 'self'") || !strings.Contains(csp, "script-src 'self'") {
					t.Errorf("unexpected CSP header: %q", csp)
				}
				if xcto := res.Header.Get("X-Content-Type-Options"); xcto != "nosniff" {
					t.Errorf("X-Content-Type-Options = %q, want nosniff", xcto)
				}
				if rp := res.Header.Get("Referrer-Policy"); rp != "same-origin" {
					t.Errorf("Referrer-Policy = %q, want same-origin", rp)
				}
				if xfo := res.Header.Get("X-Frame-Options"); xfo != "DENY" {
					t.Errorf("X-Frame-Options = %q, want DENY", xfo)
				}
			},
		}).Test(t)

		appRoot, _, tokRoot := newSeededApp(t)
		(&tests.ApiScenario{
			Name:           "authenticated GET / redirects 303 to /add",
			Method:         http.MethodGet,
			URL:            "/",
			Headers:        map[string]string{"Cookie": ui.SessionCookieName + "=" + tokRoot},
			ExpectedStatus: http.StatusSeeOther,
			TestAppFactory: func(t testing.TB) *tests.TestApp { return appRoot },
			AfterTestFunc: func(t testing.TB, app *tests.TestApp, res *http.Response) {
				if loc := res.Header.Get("Location"); loc != "/add" {
					t.Errorf("Location = %q, want /add", loc)
				}
			},
		}).Test(t)
	})

	t.Run("POST /logout clears session cookie and redirects to /login", func(t *testing.T) {
		app, _, tok := newSeededApp(t)
		(&tests.ApiScenario{
			Name:           "logout clears cookie",
			Method:         http.MethodPost,
			URL:            "/logout",
			Headers:        map[string]string{"Cookie": ui.SessionCookieName + "=" + tok},
			ExpectedStatus: http.StatusSeeOther,
			TestAppFactory: func(t testing.TB) *tests.TestApp { return app },
			AfterTestFunc: func(t testing.TB, app *tests.TestApp, res *http.Response) {
				if loc := res.Header.Get("Location"); loc != "/login" {
					t.Errorf("Location = %q, want /login", loc)
				}
				var cleared bool
				for _, c := range res.Cookies() {
					if c.Name == ui.SessionCookieName && c.MaxAge < 0 {
						cleared = true
					}
				}
				if !cleared {
					t.Errorf("expected %s cookie with MaxAge < 0", ui.SessionCookieName)
				}
			},
		}).Test(t)
	})

	t.Run("cross-origin POST /login and POST /logout rejected by CrossOriginProtection", func(t *testing.T) {
		app1, _, _ := newSeededApp(t)
		(&tests.ApiScenario{
			Name:   "cross-origin POST /login rejected",
			Method: http.MethodPost,
			URL:    "/login",
			Headers: map[string]string{
				"Content-Type":   "application/x-www-form-urlencoded",
				"Sec-Fetch-Site": "cross-site",
				"Origin":         "https://evil.example",
			},
			Body:            strings.NewReader("email=user@example.invalid&password=user-test-password"),
			ExpectedStatus:  http.StatusForbidden,
			ExpectedContent: []string{"cross-origin"},
			TestAppFactory:  func(t testing.TB) *tests.TestApp { return app1 },
		}).Test(t)

		app2, _, tok2 := newSeededApp(t)
		(&tests.ApiScenario{
			Name:   "cross-origin POST /logout rejected",
			Method: http.MethodPost,
			URL:    "/logout",
			Headers: map[string]string{
				"Cookie":         ui.SessionCookieName + "=" + tok2,
				"Sec-Fetch-Site": "cross-site",
				"Origin":         "https://evil.example",
			},
			ExpectedStatus:  http.StatusForbidden,
			ExpectedContent: []string{"cross-origin"},
			TestAppFactory:  func(t testing.TB) *tests.TestApp { return app2 },
		}).Test(t)
	})

	t.Run("security headers absent from PocketBase admin UI /_/", func(t *testing.T) {
		app, _, _ := newSeededApp(t)
		(&tests.ApiScenario{
			Name:            "GET /_/ has no app CSP or DENY override",
			Method:          http.MethodGet,
			URL:             "/_/",
			ExpectedStatus:  http.StatusOK,
			ExpectedContent: []string{"<title>PocketBase</title>"},
			TestAppFactory:  func(t testing.TB) *tests.TestApp { return app },
			BeforeTestFunc: func(t testing.TB, app *tests.TestApp, e *core.ServeEvent) {
				if pbui.DistDirFS != nil {
					e.Router.GET("/_/{path...}", apis.Static(pbui.DistDirFS, false))
				}
			},
			AfterTestFunc: func(t testing.TB, app *tests.TestApp, res *http.Response) {
				if csp := res.Header.Get("Content-Security-Policy"); csp != "" {
					t.Errorf("expected no CSP on /_/, got %q", csp)
				}
				if rp := res.Header.Get("Referrer-Policy"); rp != "" {
					t.Errorf("expected no Referrer-Policy on /_/, got %q", rp)
				}
				if xfo := res.Header.Get("X-Frame-Options"); xfo == "DENY" {
					t.Errorf("expected X-Frame-Options not overridden to DENY on /_/")
				}
			},
		}).Test(t)
	})

	t.Run("session cookie sets Secure over HTTPS on login and logout", func(t *testing.T) {
		app, _, tok := newSeededApp(t)
		defer app.Cleanup()
		cfg := testConfig()
		form := url.Values{
			"email":    {cfg.UserEmail},
			"password": {cfg.UserPassword},
		}
		(&tests.ApiScenario{
			Name:   "POST /login sets Secure cookie over HTTPS",
			Method: http.MethodPost,
			URL:    "/login",
			Headers: map[string]string{
				"Content-Type":      "application/x-www-form-urlencoded",
				"X-Forwarded-Proto": "https",
			},
			Body:                  strings.NewReader(form.Encode()),
			ExpectedStatus:        http.StatusSeeOther,
			DisableTestAppCleanup: true,
			TestAppFactory:        func(t testing.TB) *tests.TestApp { return app },
			AfterTestFunc: func(t testing.TB, _ *tests.TestApp, res *http.Response) {
				var sc *http.Cookie
				for _, c := range res.Cookies() {
					if c.Name == ui.SessionCookieName {
						sc = c
					}
				}
				if sc == nil || !sc.Secure || !sc.HttpOnly || sc.SameSite != http.SameSiteLaxMode {
					t.Errorf("session cookie over HTTPS = %+v, want Secure+HttpOnly+SameSite=Lax", sc)
				}
			},
		}).Test(t)

		(&tests.ApiScenario{
			Name:   "POST /logout clears cookie with Secure over HTTPS",
			Method: http.MethodPost,
			URL:    "/logout",
			Headers: map[string]string{
				"Cookie":            ui.SessionCookieName + "=" + tok,
				"X-Forwarded-Proto": "https",
			},
			ExpectedStatus:        http.StatusSeeOther,
			DisableTestAppCleanup: true,
			TestAppFactory:        func(t testing.TB) *tests.TestApp { return app },
			AfterTestFunc: func(t testing.TB, _ *tests.TestApp, res *http.Response) {
				var sc *http.Cookie
				for _, c := range res.Cookies() {
					if c.Name == ui.SessionCookieName {
						sc = c
					}
				}
				if sc == nil || sc.MaxAge >= 0 || !sc.Secure || !sc.HttpOnly || sc.SameSite != http.SameSiteLaxMode {
					t.Errorf("cleared cookie over HTTPS = %+v, want MaxAge<0+Secure+HttpOnly+SameSite=Lax", sc)
				}
			},
		}).Test(t)
	})
}

func TestLogoutRevokesSessionToken(t *testing.T) {
	app, user, tok1 := newSeededApp(t)
	defer app.Cleanup()
	cfg := testConfig()

	tok2, err := user.NewAuthToken()
	if err != nil {
		t.Fatalf("second NewAuthToken failed: %v", err)
	}

	(&tests.ApiScenario{
		Name:   "GET /add works before logout and sends no-store",
		Method: http.MethodGet,
		URL:    "/add",
		Headers: map[string]string{
			"Cookie": ui.SessionCookieName + "=" + tok1,
		},
		ExpectedStatus:        http.StatusOK,
		ExpectedContent:       []string{"Add an expense"},
		DisableTestAppCleanup: true,
		TestAppFactory:        func(t testing.TB) *tests.TestApp { return app },
		AfterTestFunc: func(t testing.TB, _ *tests.TestApp, res *http.Response) {
			if cc := res.Header.Get("Cache-Control"); cc != "no-store" {
				t.Errorf("Cache-Control = %q, want no-store", cc)
			}
		},
	}).Test(t)

	(&tests.ApiScenario{
		Name:   "POST /logout rotates token key and clears cookie",
		Method: http.MethodPost,
		URL:    "/logout",
		Headers: map[string]string{
			"Cookie": ui.SessionCookieName + "=" + tok1,
		},
		ExpectedStatus:        http.StatusSeeOther,
		DisableTestAppCleanup: true,
		TestAppFactory:        func(t testing.TB) *tests.TestApp { return app },
		AfterTestFunc: func(t testing.TB, _ *tests.TestApp, res *http.Response) {
			if loc := res.Header.Get("Location"); loc != "/login" {
				t.Errorf("Location = %q, want /login", loc)
			}
			var cleared bool
			for _, c := range res.Cookies() {
				if c.Name == ui.SessionCookieName && c.MaxAge < 0 {
					cleared = true
				}
			}
			if !cleared {
				t.Errorf("expected cleared %s cookie", ui.SessionCookieName)
			}
		},
	}).Test(t)

	(&tests.ApiScenario{
		Name:   "replaying logged-out cookie on /ledger redirects to /login",
		Method: http.MethodGet,
		URL:    "/ledger",
		Headers: map[string]string{
			"Cookie": ui.SessionCookieName + "=" + tok1,
		},
		ExpectedStatus:        http.StatusSeeOther,
		DisableTestAppCleanup: true,
		TestAppFactory:        func(t testing.TB) *tests.TestApp { return app },
		AfterTestFunc: func(t testing.TB, _ *tests.TestApp, res *http.Response) {
			if loc := res.Header.Get("Location"); loc != "/login?next=%2Fledger" {
				t.Errorf("Location = %q, want /login?next=%%2Fledger", loc)
			}
		},
	}).Test(t)

	(&tests.ApiScenario{
		Name:   "replaying logged-out cookie via htmx returns 401 HX-Redirect",
		Method: http.MethodGet,
		URL:    "/add",
		Headers: map[string]string{
			"Cookie":     ui.SessionCookieName + "=" + tok1,
			"HX-Request": "true",
		},
		ExpectedStatus:        http.StatusUnauthorized,
		ExpectedContent:       []string{"Sign in required."},
		DisableTestAppCleanup: true,
		TestAppFactory:        func(t testing.TB) *tests.TestApp { return app },
		AfterTestFunc: func(t testing.TB, _ *tests.TestApp, res *http.Response) {
			if redir := res.Header.Get("HX-Redirect"); redir != "/login" {
				t.Errorf("HX-Redirect = %q, want /login", redir)
			}
		},
	}).Test(t)

	(&tests.ApiScenario{
		Name:   "second device token is also revoked after logout",
		Method: http.MethodGet,
		URL:    "/add",
		Headers: map[string]string{
			"Cookie": ui.SessionCookieName + "=" + tok2,
		},
		ExpectedStatus:        http.StatusSeeOther,
		DisableTestAppCleanup: true,
		TestAppFactory:        func(t testing.TB) *tests.TestApp { return app },
		AfterTestFunc: func(t testing.TB, _ *tests.TestApp, res *http.Response) {
			if loc := res.Header.Get("Location"); loc != "/login?next=%2Fadd" {
				t.Errorf("Location = %q, want /login?next=%%2Fadd", loc)
			}
		},
	}).Test(t)

	var newTok string
	form := url.Values{
		"email":    {cfg.UserEmail},
		"password": {cfg.UserPassword},
	}
	(&tests.ApiScenario{
		Name:   "signing in again issues a working session token",
		Method: http.MethodPost,
		URL:    "/login",
		Headers: map[string]string{
			"Content-Type": "application/x-www-form-urlencoded",
		},
		Body:                  strings.NewReader(form.Encode()),
		ExpectedStatus:        http.StatusSeeOther,
		DisableTestAppCleanup: true,
		TestAppFactory:        func(t testing.TB) *tests.TestApp { return app },
		AfterTestFunc: func(t testing.TB, _ *tests.TestApp, res *http.Response) {
			for _, c := range res.Cookies() {
				if c.Name == ui.SessionCookieName && c.Value != "" {
					newTok = c.Value
				}
			}
			if newTok == "" {
				t.Fatal("expected new session cookie after re-login")
			}
			if newTok == tok1 {
				t.Error("expected new session token to differ from revoked token")
			}
		},
	}).Test(t)

	(&tests.ApiScenario{
		Name:   "new session token accesses protected page",
		Method: http.MethodGet,
		URL:    "/add",
		Headers: map[string]string{
			"Cookie": ui.SessionCookieName + "=" + newTok,
		},
		ExpectedStatus:        http.StatusOK,
		ExpectedContent:       []string{"Add an expense"},
		DisableTestAppCleanup: true,
		TestAppFactory:        func(t testing.TB) *tests.TestApp { return app },
	}).Test(t)
}
