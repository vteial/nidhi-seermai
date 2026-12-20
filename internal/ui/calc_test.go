package ui_test

import (
	"context"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync"
	"testing"

	"github.com/pocketbase/pocketbase/core"
	"github.com/pocketbase/pocketbase/tests"
	"github.com/vteial/nidhi-seermai/internal/i18n"
	"github.com/vteial/nidhi-seermai/internal/seed"
	"github.com/vteial/nidhi-seermai/internal/ui"
)

// Helpers reused from this package:
// - newSeededApp, discardLogger, testConfig, ist (ui_test.go)
// - newQuickAddApp (quickadd_test.go)
// - runLang, langCall (language_test.go)
// - mustContain, mustNotContain (categories_test.go)
// - buildSeededMux (middleware_test.go)
// - newSecEnv (security_fixture_test.go)

func calcCookie(tok, lang string) string {
	return ui.SessionCookieName + "=" + tok + "; lang=" + lang
}

func TestCalcRequiresSignIn(t *testing.T) {
	app, _, _ := newSeededApp(t)

	t.Run("plain POST redirects to login", func(t *testing.T) {
		runLang(t, app, "unauth plain POST /calc", langCall{
			method: http.MethodPost,
			url:    "/calc",
			form:   url.Values{"expr": {"1240 - 620"}},
			status: http.StatusSeeOther,
			check: func(t testing.TB, res *http.Response, _ string) {
				if loc := res.Header.Get("Location"); !strings.HasPrefix(loc, "/login") {
					t.Errorf("Location = %q, want /login prefix", loc)
				}
			},
		})
	})

	t.Run("htmx POST returns 401 with HX-Redirect", func(t *testing.T) {
		runLang(t, app, "unauth htmx POST /calc", langCall{
			method:  http.MethodPost,
			url:     "/calc",
			headers: map[string]string{"HX-Request": "true"},
			form:    url.Values{"expr": {"1240 - 620"}},
			status:  http.StatusUnauthorized,
			check: func(t testing.TB, res *http.Response, _ string) {
				if got := res.Header.Get("HX-Redirect"); got != "/login" {
					t.Errorf("HX-Redirect = %q, want /login", got)
				}
			},
		})
	})
}

func TestCalcMethodRefused(t *testing.T) {
	app, _, tok := newSeededApp(t)
	runLang(t, app, "GET /calc refused", langCall{
		method: http.MethodGet,
		url:    "/calc",
		cookie: calcCookie(tok, "en"),
		status: http.StatusNotFound,
	})
}

func TestCalcSuccessAndAns(t *testing.T) {
	app, _, tok := newSeededApp(t)
	bundle, err := i18n.New(nil)
	if err != nil {
		t.Fatal(err)
	}
	tr := bundle.Translator("en")

	cases := []struct {
		name string
		form url.Values
		want string
	}{
		{
			name: "subtraction",
			form: url.Values{"expr": {"1240 - 620"}},
			want: fmt.Sprintf(`<li class="calc-line" data-result-minor="62000" data-result-plain="620.00" data-working="1240 - 620 = 620.00" data-status="%s"><span class="calc-expr">1240 - 620</span> <span class="calc-result">620.00</span></li>`, esc(tr.T("calc.used_status", "amount", "620.00"))) +
				"\n" + `<input type="hidden" id="calc-ans" name="ans" value="62000" hx-swap-oob="true">`,
		},
		{
			name: "indian grouping",
			form: url.Values{"expr": {"124000"}},
			want: fmt.Sprintf(`<li class="calc-line" data-result-minor="12400000" data-result-plain="124000.00" data-working="124000 = 124000.00" data-status="%s"><span class="calc-expr">124000</span> <span class="calc-result">1,24,000.00</span></li>`, esc(tr.T("calc.used_status", "amount", "124000.00"))) +
				"\n" + `<input type="hidden" id="calc-ans" name="ans" value="12400000" hx-swap-oob="true">`,
		},
		{
			name: "zero result",
			form: url.Values{"expr": {"5 - 5"}},
			want: fmt.Sprintf(`<li class="calc-line" data-result-minor="0" data-result-plain="0.00" data-working="5 - 5 = 0.00" data-use-error="zero"><span class="calc-expr">5 - 5</span> <span class="calc-result">0.00</span> <span class="calc-msg">%s</span></li>`, esc(tr.T("error.amount.zero"))) +
				"\n" + `<input type="hidden" id="calc-ans" name="ans" value="0" hx-swap-oob="true">`,
		},
		{
			name: "negative result",
			form: url.Values{"expr": {"-620"}},
			want: fmt.Sprintf(`<li class="calc-line" data-result-minor="-62000" data-result-plain="-620.00" data-working="-620 = -620.00" data-use-error="negative"><span class="calc-expr">-620</span> <span class="calc-result">-620.00</span> <span class="calc-msg">%s</span></li>`, esc(tr.T("error.amount.negative"))) +
				"\n" + `<input type="hidden" id="calc-ans" name="ans" value="-62000" hx-swap-oob="true">`,
		},
		{
			name: "continuation with ans",
			form: url.Values{"expr": {"- 620"}, "ans": {"124000"}},
			want: fmt.Sprintf(`<li class="calc-line" data-result-minor="62000" data-result-plain="620.00" data-working="- 620 = 620.00" data-status="%s"><span class="calc-expr">- 620</span> <span class="calc-result">620.00</span></li>`, esc(tr.T("calc.used_status", "amount", "620.00"))) +
				"\n" + `<input type="hidden" id="calc-ans" name="ans" value="62000" hx-swap-oob="true">`,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			runLang(t, app, tc.name, langCall{
				method: http.MethodPost,
				url:    "/calc",
				cookie: calcCookie(tok, "en"),
				form:   tc.form,
				status: http.StatusOK,
				check: func(t testing.TB, _ *http.Response, body string) {
					if strings.TrimSpace(body) != tc.want {
						t.Errorf("body =\n%s\nwant =\n%s", body, tc.want)
					}
					mustContain(t, body, `id="calc-ans"`)
				},
			})
		})
	}
}

func TestCalcErrors(t *testing.T) {
	app, _, tok := newSeededApp(t)
	bundle, err := i18n.New(nil)
	if err != nil {
		t.Fatal(err)
	}
	tr := bundle.Translator("en")

	cases := []struct {
		name string
		expr string
		code string
	}{
		{name: "syntax", expr: "1 +", code: "syntax"},
		{name: "divide_zero", expr: "1 / 0", code: "divide_zero"},
		{name: "too_large", expr: "1000000000", code: "too_large"},
		{name: "empty", expr: "", code: "syntax"},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			msg := esc(tr.T("calc.error." + tc.code))
			want := fmt.Sprintf(`<li class="calc-line calc-error" data-error="%s"><span class="calc-expr">%s</span> <span class="calc-msg">%s</span></li>`, tc.code, esc(tc.expr), msg)
			runLang(t, app, tc.name, langCall{
				method: http.MethodPost,
				url:    "/calc",
				cookie: calcCookie(tok, "en"),
				form:   url.Values{"expr": {tc.expr}},
				status: http.StatusOK,
				check: func(t testing.TB, _ *http.Response, body string) {
					if strings.TrimSpace(body) != want {
						t.Errorf("body = %q, want %q", body, want)
					}
					mustNotContain(t, body, "calc-ans", "<input")
				},
			})
		})
	}
}

func TestCalcBadRequests(t *testing.T) {
	app, _, tok := newSeededApp(t)

	cases := []struct {
		name   string
		form   url.Values
		raw    string
		ctype  string
		status int
	}{
		{name: "missing expr with ans", form: url.Values{"ans": {"100"}}, status: http.StatusBadRequest},
		{name: "empty body", raw: "", ctype: formEnc, status: http.StatusBadRequest},
		{name: "ans non-integer", form: url.Values{"expr": {"1"}, "ans": {"abc"}}, status: http.StatusBadRequest},
		{name: "ans decimal", form: url.Values{"expr": {"1"}, "ans": {"12.5"}}, status: http.StatusBadRequest},
		{name: "ans too large", form: url.Values{"expr": {"1"}, "ans": {"99999999999999"}}, status: http.StatusBadRequest},
		{name: "ans too negative", form: url.Values{"expr": {"1"}, "ans": {"-99999999999999"}}, status: http.StatusBadRequest},
		{name: "body over 1 KB", raw: "expr=" + strings.Repeat("1+", 1024), ctype: formEnc, status: http.StatusRequestEntityTooLarge},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var body io.Reader
			ctype := tc.ctype
			if tc.form != nil {
				body = strings.NewReader(tc.form.Encode())
				ctype = formEnc
			} else {
				body = strings.NewReader(tc.raw)
			}
			(&tests.ApiScenario{
				Name:                  tc.name,
				Method:                http.MethodPost,
				URL:                   "/calc",
				Headers:               map[string]string{"Cookie": calcCookie(tok, "en"), "Content-Type": ctype},
				Body:                  body,
				ExpectedStatus:        tc.status,
				DisableTestAppCleanup: true,
				TestAppFactory:        func(t testing.TB) *tests.TestApp { return app },
			}).Test(t)
		})
	}
}

func TestCalcEscapesHTML(t *testing.T) {
	app, _, tok := newSeededApp(t)
	runLang(t, app, "escape html in expr", langCall{
		method: http.MethodPost,
		url:    "/calc",
		cookie: calcCookie(tok, "en"),
		form:   url.Values{"expr": {"<b>1</b>"}},
		status: http.StatusOK,
		check: func(t testing.TB, _ *http.Response, body string) {
			mustContain(t, body, `data-error="syntax"`, `&lt;b&gt;1&lt;/b&gt;`)
			mustNotContain(t, body, "<b>", "</b>", "calc-ans")
		},
	})
}

func TestCalcLangByteIdentical(t *testing.T) {
	app, _, tok := newSeededApp(t)
	bundle, err := i18n.New(nil)
	if err != nil {
		t.Fatal(err)
	}
	enTr := bundle.Translator("en")
	taTr := bundle.Translator("ta")

	t.Run("success", func(t *testing.T) {
		var enBody, taBody string
		runLang(t, app, "en", langCall{
			method: http.MethodPost, url: "/calc", cookie: calcCookie(tok, "en"),
			form: url.Values{"expr": {"124000"}}, status: http.StatusOK,
			check: func(_ testing.TB, _ *http.Response, body string) { enBody = body },
		})
		runLang(t, app, "ta", langCall{
			method: http.MethodPost, url: "/calc", cookie: calcCookie(tok, "ta"),
			form: url.Values{"expr": {"124000"}}, status: http.StatusOK,
			check: func(_ testing.TB, _ *http.Response, body string) { taBody = body },
		})
		// Numbers, working, and hidden calc-ans stay byte-identical; only data-status is localized.
		enStatus := fmt.Sprintf(` data-status="%s"`, esc(enTr.T("calc.used_status", "amount", "124000.00")))
		taStatus := fmt.Sprintf(` data-status="%s"`, esc(taTr.T("calc.used_status", "amount", "124000.00")))
		mustContain(t, enBody, enStatus)
		mustContain(t, taBody, taStatus)
		enStripped := strings.Replace(enBody, enStatus, "", 1)
		taStripped := strings.Replace(taBody, taStatus, "", 1)
		if enStripped != taStripped {
			t.Errorf("en and ta non-status markup differ:\nen = %q\nta = %q", enStripped, taStripped)
		}
	})

	for _, tc := range []struct {
		name string
		expr string
		key  string
	}{
		{name: "error syntax", expr: "1 +", key: "calc.error.syntax"},
		{name: "error divide_zero", expr: "1 / 0", key: "calc.error.divide_zero"},
		{name: "error too_large", expr: "1000000000", key: "calc.error.too_large"},
		{name: "zero result", expr: "0", key: "error.amount.zero"},
		{name: "negative result", expr: "-620", key: "error.amount.negative"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var enBody, taBody string
			runLang(t, app, "en", langCall{
				method: http.MethodPost, url: "/calc", cookie: calcCookie(tok, "en"),
				form: url.Values{"expr": {tc.expr}}, status: http.StatusOK,
				check: func(_ testing.TB, _ *http.Response, body string) { enBody = body },
			})
			runLang(t, app, "ta", langCall{
				method: http.MethodPost, url: "/calc", cookie: calcCookie(tok, "ta"),
				form: url.Values{"expr": {tc.expr}}, status: http.StatusOK,
				check: func(_ testing.TB, _ *http.Response, body string) { taBody = body },
			})
			if enBody == taBody {
				t.Errorf("en and ta bodies should differ for %s:\n%s", tc.name, enBody)
			}
			mustContain(t, enBody, `<span class="calc-msg">`+esc(enTr.T(tc.key))+`</span>`)
			mustContain(t, taBody, `<span class="calc-msg">`+esc(taTr.T(tc.key))+`</span>`)
		})
	}
}

func TestCalcSecondAccountIdenticalAndReadOnly(t *testing.T) {
	e := newSecEnv(t)
	before := e.snapshot()
	form := url.Values{"expr": {"1240 - 620"}}
	resA := e.do("A", http.MethodPost, "/calc", form, nil)
	resB := e.do("B", http.MethodPost, "/calc", form, nil)
	if resA.status != http.StatusOK || resB.status != http.StatusOK {
		t.Fatalf("statuses = (%d, %d), want (200, 200)", resA.status, resB.status)
	}
	if resA.body != resB.body {
		t.Errorf("bodies differ across accounts:\nA = %q\nB = %q", resA.body, resB.body)
	}
	mustContain(t, resA.body, `data-result-minor="62000"`, `value="62000"`)
	e.assertUnchanged(t, before)
}

func TestCalcWorksWithAIModeNone(t *testing.T) {
	app, _, tok := newQuickAddApp(t, "none", discardLogger())
	runLang(t, app, "POST /calc with AI_MODE=none", langCall{
		method: http.MethodPost,
		url:    "/calc",
		cookie: calcCookie(tok, "en"),
		form:   url.Values{"expr": {"250 * 2"}},
		status: http.StatusOK,
		check: func(t testing.TB, _ *http.Response, body string) {
			mustContain(t, body, `data-result-minor="50000"`, `>500.00<`, `value="50000"`)
		},
	})
}

func TestCalcCSRFRejected(t *testing.T) {
	app, _, tok := newSeededApp(t)
	defer app.Cleanup()
	mux := buildSeededMux(t, app)
	sessionCookie := ui.SessionCookieName + "=" + tok

	for _, tc := range []struct {
		name    string
		headers map[string]string
	}{
		{name: "mismatched Origin", headers: map[string]string{"Origin": "https://evil.example"}},
		{name: "cross-site fetch", headers: map[string]string{"Sec-Fetch-Site": "cross-site"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			form := url.Values{"expr": {"1 + 1"}}
			req := httptest.NewRequest(http.MethodPost, "/calc", strings.NewReader(form.Encode()))
			req.Header.Set("Content-Type", formEnc)
			req.Header.Set("Cookie", sessionCookie)
			for k, v := range tc.headers {
				req.Header.Set(k, v)
			}
			rec := httptest.NewRecorder()
			mux.ServeHTTP(rec, req)
			if rec.Code != http.StatusForbidden {
				t.Errorf("status = %d, want 403 (body %q)", rec.Code, rec.Body.String())
			}
		})
	}
}

type recordingSlogHandler struct {
	mu    *sync.Mutex
	lines *[]string
	attrs []slog.Attr
	group string
}

func (r *recordingSlogHandler) Enabled(context.Context, slog.Level) bool { return true }

func (r *recordingSlogHandler) Handle(_ context.Context, rec slog.Record) error {
	var b strings.Builder
	b.WriteString(rec.Message)
	writeAttr := func(a slog.Attr) {
		b.WriteByte(' ')
		if r.group != "" {
			b.WriteString(r.group)
			b.WriteByte('.')
		}
		b.WriteString(a.Key)
		b.WriteByte('=')
		b.WriteString(a.Value.String())
	}
	for _, a := range r.attrs {
		writeAttr(a)
	}
	rec.Attrs(func(a slog.Attr) bool {
		writeAttr(a)
		return true
	})
	r.mu.Lock()
	*r.lines = append(*r.lines, b.String())
	r.mu.Unlock()
	return nil
}

func (r *recordingSlogHandler) WithAttrs(attrs []slog.Attr) slog.Handler {
	merged := make([]slog.Attr, 0, len(r.attrs)+len(attrs))
	merged = append(merged, r.attrs...)
	merged = append(merged, attrs...)
	return &recordingSlogHandler{mu: r.mu, lines: r.lines, attrs: merged, group: r.group}
}

func (r *recordingSlogHandler) WithGroup(name string) slog.Handler {
	g := name
	if r.group != "" {
		g = r.group + "." + name
	}
	return &recordingSlogHandler{mu: r.mu, lines: r.lines, attrs: r.attrs, group: g}
}

func TestCalcDoesNotLogExpression(t *testing.T) {
	var mu sync.Mutex
	var lines []string
	rec := &recordingSlogHandler{mu: &mu, lines: &lines}

	prev := slog.Default()
	slog.SetDefault(slog.New(rec))
	t.Cleanup(func() { slog.SetDefault(prev) })

	app, err := tests.NewTestApp(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	cfg := testConfig()
	if err := seed.Run(app, cfg, discardLogger()); err != nil {
		t.Fatal(err)
	}
	loc := ist(t)
	app.OnServe().BindFunc(func(se *core.ServeEvent) error {
		// Pass nil logger so the handler uses slog.Default() (the recording handler).
		if err := ui.RegisterWithOptions(se.Router, ui.Options{Location: loc, AIMode: "rules"}, nil); err != nil {
			return err
		}
		return se.Next()
	})
	user, err := app.FindAuthRecordByEmail("users", cfg.UserEmail)
	if err != nil {
		t.Fatal(err)
	}
	tok, err := user.NewAuthToken()
	if err != nil {
		t.Fatal(err)
	}

	const marker = "7771234"
	runLang(t, app, "valid expr", langCall{
		method: http.MethodPost, url: "/calc", cookie: calcCookie(tok, "en"),
		form: url.Values{"expr": {marker + "+1"}}, status: http.StatusOK,
	})
	runLang(t, app, "error expr", langCall{
		method: http.MethodPost, url: "/calc", cookie: calcCookie(tok, "en"),
		form: url.Values{"expr": {marker + "+abc"}}, status: http.StatusOK,
	})
	(&tests.ApiScenario{
		Name:                  "bad ans expr",
		Method:                http.MethodPost,
		URL:                   "/calc",
		Headers:               map[string]string{"Cookie": calcCookie(tok, "en"), "Content-Type": formEnc},
		Body:                  strings.NewReader(url.Values{"expr": {marker + "+2"}, "ans": {"abc"}}.Encode()),
		ExpectedStatus:        http.StatusBadRequest,
		DisableTestAppCleanup: true,
		TestAppFactory:        func(t testing.TB) *tests.TestApp { return app },
	}).Test(t)

	mu.Lock()
	defer mu.Unlock()
	for _, line := range lines {
		if strings.Contains(line, marker) {
			t.Errorf("log line contains expression marker %q: %s", marker, line)
		}
	}
}
