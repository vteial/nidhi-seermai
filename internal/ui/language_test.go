package ui_test

import (
	"bytes"
	"io"
	"log/slog"
	"net/http"
	"net/url"
	"os"
	"regexp"
	"strings"
	"sync"
	"testing"
	"unicode"

	"github.com/pocketbase/pocketbase/core"
	"github.com/pocketbase/pocketbase/tests"
	"github.com/vteial/nidhi-seermai/internal/i18n"
	"github.com/vteial/nidhi-seermai/internal/ledger"
	"github.com/vteial/nidhi-seermai/internal/seed"
	"github.com/vteial/nidhi-seermai/internal/server"
	"github.com/vteial/nidhi-seermai/internal/ui"
)

const fontPath = "/static/fonts/NotoSansTamil-Variable.woff2"

// taText returns the Tamil catalog text for key (never typed by hand in tests).
func taText(t testing.TB, key string) string {
	t.Helper()
	b, err := i18n.New(nil)
	if err != nil {
		t.Fatal(err)
	}
	if !b.HasKey("ta", key) {
		t.Fatalf("ta.json lacks %q", key)
	}
	return b.Translator("ta").T(key)
}

type syncBuffer struct {
	mu  sync.Mutex
	buf bytes.Buffer
}

func (s *syncBuffer) Write(p []byte) (int, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.buf.Write(p)
}

func (s *syncBuffer) String() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.buf.String()
}

// newLoggedApp is newSeededApp with a logger whose output the test can read.
func newLoggedApp(t testing.TB) (*tests.TestApp, *core.Record, string, *syncBuffer) {
	t.Helper()
	app, err := tests.NewTestApp(t.TempDir())
	if err != nil {
		t.Fatalf("NewTestApp failed: %v", err)
	}
	logs := &syncBuffer{}
	logger := slog.New(slog.NewJSONHandler(logs, nil))
	cfg := testConfig()
	server.Register(app, cfg, logger)
	if err := seed.Run(app, cfg, discardLogger()); err != nil {
		t.Fatalf("seed.Run failed: %v", err)
	}
	user, err := app.FindAuthRecordByEmail("users", cfg.UserEmail)
	if err != nil {
		t.Fatal(err)
	}
	tok, err := user.NewAuthToken()
	if err != nil {
		t.Fatal(err)
	}
	return app, user, tok, logs
}

type langCall struct {
	method, url string
	cookie      string
	headers     map[string]string
	form        url.Values
	body        io.Reader
	ctype       string
	status      int
	check       func(t testing.TB, res *http.Response, body string)
}

func runLang(t *testing.T, app *tests.TestApp, name string, c langCall) {
	t.Helper()
	headers := map[string]string{}
	for k, v := range c.headers {
		headers[k] = v
	}
	if c.cookie != "" {
		headers["Cookie"] = c.cookie
	}
	var body io.Reader
	if c.form != nil {
		headers["Content-Type"] = formEnc
		body = strings.NewReader(c.form.Encode())
	}
	if c.body != nil {
		headers["Content-Type"] = c.ctype
		body = c.body
	}
	notWant := []string(nil)
	if c.status != http.StatusSeeOther {
		notWant = []string{"\x00never-present\x00"}
	}
	(&tests.ApiScenario{
		Name:                  name,
		Method:                c.method,
		URL:                   c.url,
		Headers:               headers,
		Body:                  body,
		ExpectedStatus:        c.status,
		NotExpectedContent:    notWant,
		DisableTestAppCleanup: true,
		TestAppFactory:        func(t testing.TB) *tests.TestApp { return app },
		AfterTestFunc: func(t testing.TB, app *tests.TestApp, res *http.Response) {
			if c.check == nil {
				return
			}
			raw, _ := io.ReadAll(res.Body)
			c.check(t, res, string(raw))
		},
	}).Test(t)
}

func langCookie(res *http.Response) *http.Cookie {
	for _, c := range res.Cookies() {
		if c.Name == i18n.LangCookieName {
			return c
		}
	}
	return nil
}

func TestLanguagePostRequiresSignIn(t *testing.T) {
	app, _, _ := newSeededApp(t)
	runLang(t, app, "unauth language", langCall{
		method: http.MethodPost, url: "/settings/language", form: url.Values{"lang": {"ta"}},
		status: http.StatusSeeOther,
		check: func(t testing.TB, res *http.Response, _ string) {
			if loc := res.Header.Get("Location"); !strings.HasPrefix(loc, "/login") {
				t.Errorf("Location = %q, want /login prefix", loc)
			}
			if c := langCookie(res); c != nil {
				t.Errorf("signed-out request set a lang cookie: %v", c)
			}
		},
	})
}

func TestLanguagePostSetsCookie(t *testing.T) {
	app, _, tok := newSeededApp(t)
	session := ui.SessionCookieName + "=" + tok
	for _, lang := range []string{"ta", "en"} {
		runLang(t, app, "set "+lang, langCall{
			method: http.MethodPost, url: "/settings/language", cookie: session,
			form: url.Values{"lang": {lang}}, status: http.StatusSeeOther,
			check: func(t testing.TB, res *http.Response, _ string) {
				if loc := res.Header.Get("Location"); loc != "/settings" {
					t.Errorf("Location = %q, want /settings", loc)
				}
				c := langCookie(res)
				if c == nil {
					t.Fatal("no lang cookie")
				}
				if c.Value != lang || c.Path != "/" || c.MaxAge != 365*24*60*60 ||
					!c.HttpOnly || c.SameSite != http.SameSiteLaxMode || c.Secure {
					t.Errorf("cookie = %+v", c)
				}
			},
		})
	}
	// Over HTTPS the cookie is Secure, like the session cookie.
	runLang(t, app, "secure over https", langCall{
		method: http.MethodPost, url: "/settings/language", cookie: session,
		headers: map[string]string{"X-Forwarded-Proto": "https"},
		form:    url.Values{"lang": {"ta"}}, status: http.StatusSeeOther,
		check: func(t testing.TB, res *http.Response, _ string) {
			if c := langCookie(res); c == nil || !c.Secure {
				t.Errorf("cookie over https = %+v, want Secure", c)
			}
		},
	})
}

func TestLanguagePostIgnoresUnsupportedValues(t *testing.T) {
	app, _, tok := newSeededApp(t)
	session := ui.SessionCookieName + "=" + tok
	for name, form := range map[string]url.Values{
		"xx":          {"lang": {"xx"}},
		"empty":       {"lang": {""}},
		"missing":     {},
		"uppercase":   {"lang": {"TA"}},
		"very long":   {"lang": {strings.Repeat("a", 10000)}},
		"query shape": {"lang": {"ta; Path=/x"}},
	} {
		runLang(t, app, "unsupported "+name, langCall{
			method: http.MethodPost, url: "/settings/language", cookie: session,
			form: form, status: http.StatusSeeOther,
			check: func(t testing.TB, res *http.Response, _ string) {
				if loc := res.Header.Get("Location"); loc != "/settings" {
					t.Errorf("Location = %q, want /settings", loc)
				}
				if c := langCookie(res); c != nil {
					t.Errorf("unsupported value set a cookie: %+v", c)
				}
			},
		})
	}
}

func TestLanguagePostRejectsCrossOrigin(t *testing.T) {
	app, _, tok := newSeededApp(t)
	runLang(t, app, "cross-origin language", langCall{
		method: http.MethodPost, url: "/settings/language", cookie: ui.SessionCookieName + "=" + tok,
		headers: map[string]string{"Sec-Fetch-Site": "cross-site", "Origin": "https://evil.example"},
		form:    url.Values{"lang": {"ta"}}, status: http.StatusForbidden,
		check: func(t testing.TB, res *http.Response, _ string) {
			if c := langCookie(res); c != nil {
				t.Errorf("rejected request set a cookie: %+v", c)
			}
		},
	})
}

func hasTamil(s string) bool {
	for _, r := range s {
		if unicode.Is(unicode.Tamil, r) {
			return true
		}
	}
	return false
}

var (
	h1Re          = regexp.MustCompile(`(?s)<h1[^>]*>(.*?)</h1>`)
	placeholderRe = regexp.MustCompile(`\{[A-Za-z0-9_]+\}`)
)

// assertLocalized checks one rendered response: no raw key, no unreplaced
// placeholder, Tamil text present, and (for full pages) lang and h1.
func assertLocalized(t testing.TB, keys []string, body string, fullPage bool) {
	t.Helper()
	if fullPage {
		if !strings.Contains(body, `<html lang="ta">`) {
			t.Error(`missing <html lang="ta">`)
		}
		m := h1Re.FindStringSubmatch(body)
		if m == nil || !hasTamil(m[1]) {
			t.Errorf("h1 has no Tamil text: %q", m)
		}
	} else if !hasTamil(body) {
		t.Errorf("fragment has no Tamil text: %q", body)
	}
	for _, k := range keys {
		if strings.Contains(body, k) {
			t.Errorf("response contains raw key %q", k)
		}
	}
	if m := placeholderRe.FindString(body); m != "" {
		t.Errorf("response contains unreplaced placeholder %q", m)
	}
}

func enKeys(t testing.TB) []string {
	t.Helper()
	b, err := i18n.New(nil)
	if err != nil {
		t.Fatal(err)
	}
	return b.Keys("en")
}

func TestTamilCookieRendersEveryPageInTamil(t *testing.T) {
	app, user, tok, logs := newLoggedApp(t)
	acc := user.GetString("account")
	food := getSeededCategoryID(t, app, acc, "Food & Dining")
	entry, err := ledger.New(app, ist(t)).Create(t.Context(), acc, user.Id, ledger.Input{
		Amount: "250", CategoryID: food, OccurredOn: "2026-12-04", Note: "lunch",
	})
	if err != nil {
		t.Fatal(err)
	}
	keys := enKeys(t)
	cookie := ui.SessionCookieName + "=" + tok + "; lang=ta"

	csv := csvBOM + csvHeader + "\r\n" +
		"2026-12-04,250.00,Food & Dining,,dup-check\r\n" +
		"2026-12-05,10,Nope Category,,\r\n" +
		"2026-12-06,45.50,Transport,cash,ok\r\n"

	type page struct {
		name     string
		method   string
		url      string
		cookie   string
		form     url.Values
		multi    map[string]string
		upload   string
		htmx     bool
		status   int
		fullPage bool
	}
	pages := []page{
		{name: "login", method: "GET", url: "/login", cookie: "lang=ta", status: 200, fullPage: true},
		{name: "login failed", method: "POST", url: "/login", cookie: "lang=ta", form: url.Values{"email": {"x@example.invalid"}, "password": {"nope-nope"}}, status: 401, fullPage: true},
		{name: "add", method: "GET", url: "/add", status: 200, fullPage: true},
		{name: "add validation error", method: "POST", url: "/expenses", form: url.Values{"amount": {"abc"}, "occurred_on": {"2026-12-04"}}, status: 422, fullPage: true},
		{name: "add validation error htmx", method: "POST", url: "/expenses", htmx: true, form: url.Values{"amount": {""}, "occurred_on": {""}}, status: 422},
		{name: "ledger", method: "GET", url: "/ledger?month=2026-12", status: 200, fullPage: true},
		{name: "summary", method: "GET", url: "/summary?month=2026-12", status: 200, fullPage: true},
		{name: "trash", method: "GET", url: "/trash", status: 200, fullPage: true},
		{name: "settings", method: "GET", url: "/settings", status: 200, fullPage: true},
		{name: "data", method: "GET", url: "/data", status: 200, fullPage: true},
		{name: "edit page", method: "GET", url: "/expenses/" + entry.ID + "/edit", status: 200, fullPage: true},
		{name: "edit fragment", method: "GET", url: "/expenses/" + entry.ID + "/edit", htmx: true, status: 200},
		{name: "expense row", method: "GET", url: "/expenses/" + entry.ID, htmx: true, status: 200},
		{name: "import preview", method: "POST", url: "/import", upload: csv, status: 200},
		{name: "import result", method: "POST", url: "/import/confirm", multi: map[string]string{"csv_text": csv}, status: 200},
		{name: "expense not found text", method: "GET", url: "/expenses/doesnotexist", status: 404},
	}

	for _, p := range pages {
		t.Run(p.name, func(t *testing.T) {
			c := langCall{method: p.method, url: p.url, status: p.status, cookie: cookie, form: p.form,
				check: func(t testing.TB, res *http.Response, body string) {
					assertLocalized(t, keys, body, p.fullPage)
				}}
			if p.cookie != "" {
				c.cookie = p.cookie
			}
			if p.htmx {
				c.headers = map[string]string{"HX-Request": "true"}
			}
			switch {
			case p.upload != "":
				c.body, c.ctype = uploadBody(t, nil, "file", "x.csv", []byte(p.upload))
			case p.multi != nil:
				c.body, c.ctype = uploadBody(t, p.multi, "", "", nil)
			}
			runLang(t, app, p.name, c)
		})
	}

	if out := logs.String(); strings.Contains(out, "missing i18n key") || strings.Contains(out, "odd number") || strings.Contains(out, `"level":"WARN"`) {
		t.Errorf("i18n logger recorded warnings during Tamil renders:\n%s", out)
	}
}

func TestEnglishCookieStillRendersEnglish(t *testing.T) {
	app, _, tok, logs := newLoggedApp(t)
	for _, u := range []string{"/add", "/ledger", "/summary", "/trash", "/settings", "/data"} {
		runLang(t, app, "en "+u, langCall{
			method: http.MethodGet, url: u, status: http.StatusOK,
			cookie: ui.SessionCookieName + "=" + tok + "; lang=en",
			check: func(t testing.TB, _ *http.Response, body string) {
				if !strings.Contains(body, `<html lang="en">`) {
					t.Error(`missing <html lang="en">`)
				}
				if hasTamil(body) {
					t.Error("English page contains Tamil text")
				}
			},
		})
	}
	if out := logs.String(); strings.Contains(out, "WARN") {
		t.Errorf("warnings logged:\n%s", out)
	}
}

func TestSettingsLanguageForm(t *testing.T) {
	app, _, tok := newSeededApp(t)
	for _, lang := range []string{"en", "ta"} {
		other := map[string]string{"en": "ta", "ta": "en"}[lang]
		runLang(t, app, "settings "+lang, langCall{
			method: http.MethodGet, url: "/settings", status: http.StatusOK,
			cookie: ui.SessionCookieName + "=" + tok + "; lang=" + lang,
			check: func(t testing.TB, _ *http.Response, body string) {
				i := strings.Index(body, `action="/settings/language"`)
				if i < 0 {
					t.Fatal("no language form")
				}
				j := strings.Index(body[i:], "</form>")
				form := body[i : i+j]
				for _, want := range []string{`method="post"`, `<select id="settings-lang" name="lang">`, `<button type="submit">`, `<option value="` + lang + `" selected>`} {
					if !strings.Contains(body[max(0, i-60):i+j], want) {
						t.Errorf("language form lacks %q", want)
					}
				}
				if strings.Contains(form, `<option value="`+other+`" selected>`) {
					t.Errorf("%s is selected too", other)
				}
				if strings.Contains(form, "disabled") {
					t.Error("language select is disabled")
				}
				// Works without JavaScript: no script or event handler in the form.
				for _, bad := range []string{"<script", "onchange", "onclick", "onsubmit"} {
					if strings.Contains(form, bad) {
						t.Errorf("language form contains %q", bad)
					}
				}
				if !strings.Contains(body, `for="settings-lang"`) {
					t.Error("language select has no visible label")
				}
			},
		})
	}
}

func TestLanguageFontIsScopedToTamil(t *testing.T) {
	app, _, tok := newSeededApp(t)
	session := ui.SessionCookieName + "=" + tok

	// HTML never names the font; the stylesheet loads it only under :lang(ta).
	for _, lang := range []string{"en", "ta"} {
		runLang(t, app, "page "+lang, langCall{
			method: http.MethodGet, url: "/add", status: http.StatusOK, cookie: session + "; lang=" + lang,
			check: func(t testing.TB, _ *http.Response, body string) {
				if strings.Contains(body, "NotoSansTamil") || strings.Contains(body, "woff2") {
					t.Error("page HTML references the font file directly")
				}
				if !strings.Contains(body, `<link rel="stylesheet" href="/static/app.css?v=`) {
					t.Error("page does not load app.css")
				}
			},
		})
	}

	runLang(t, app, "app.css", langCall{
		method: http.MethodGet, url: "/static/app.css", status: http.StatusOK,
		check: func(t testing.TB, _ *http.Response, css string) {
			if !strings.Contains(css, "@font-face") || !strings.Contains(css, "html:lang(ta)") {
				t.Fatal("app.css lacks the @font-face or the html:lang(ta) rule")
			}
			if !strings.Contains(css, "font-display: swap") || !strings.Contains(css, "font-weight: 100 900") {
				t.Error("@font-face lacks font-display swap or the 100 900 weight range")
			}
			// Remove the two allowed places; the font must appear nowhere else.
			rest := regexp.MustCompile(`(?s)@font-face\s*\{.*?\}`).ReplaceAllString(css, "")
			rest = regexp.MustCompile(`(?s)html:lang\(ta\)\s*\{.*?\}`).ReplaceAllString(rest, "")
			if strings.Contains(rest, "Noto Sans Tamil") || strings.Contains(rest, "NotoSansTamil") {
				t.Error("the Tamil font is referenced outside @font-face and html:lang(ta)")
			}
			for _, bad := range []string{"@import", "http://", "https://"} {
				if strings.Contains(css, bad) {
					t.Errorf("app.css contains %q (no runtime network)", bad)
				}
			}
			if !strings.Contains(css, `url("`+fontPath+`")`) {
				t.Error("@font-face src does not point at the same-origin font")
			}
		},
	})
}

func TestFontFileServed(t *testing.T) {
	app, _, _ := newSeededApp(t)
	runLang(t, app, "font", langCall{
		method: http.MethodGet, url: fontPath, status: http.StatusOK,
		check: func(t testing.TB, res *http.Response, body string) {
			if got := res.Header.Get("Content-Type"); got != "font/woff2" {
				t.Errorf("Content-Type = %q, want font/woff2", got)
			}
			if len(body) == 0 || len(body) >= 100*1024 {
				t.Errorf("font size = %d bytes, want 1..102399", len(body))
			}
			if !strings.HasPrefix(body, "wOF2") {
				t.Error("file is not a woff2")
			}
			if csp := res.Header.Get("Content-Security-Policy"); !strings.Contains(csp, "default-src 'self'") {
				t.Errorf("CSP = %q", csp)
			}
		},
	})
}

func TestFontLicenseAndVendorNote(t *testing.T) {
	for _, p := range []string{"../web/static/fonts/NOTO-SANS-TAMIL-LICENSE", "../web/static/VENDOR.md"} {
		raw, err := os.ReadFile(p)
		if err != nil {
			t.Fatal(err)
		}
		s := string(raw)
		if strings.HasSuffix(p, "LICENSE") && !strings.Contains(s, "SIL OPEN FONT LICENSE") {
			t.Errorf("%s is not the OFL text", p)
		}
		if strings.HasSuffix(p, "VENDOR.md") && (!strings.Contains(s, "NotoSansTamil-Variable.woff2") || !strings.Contains(s, "SIL Open Font License")) {
			t.Error("VENDOR.md lacks the Noto Sans Tamil entry")
		}
	}
}
