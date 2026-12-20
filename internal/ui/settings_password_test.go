package ui_test

import (
	"log/slog"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"
	"unicode/utf8"

	"github.com/pocketbase/pocketbase/apis"
	"github.com/pocketbase/pocketbase/core"
	"github.com/pocketbase/pocketbase/tests"
	"github.com/vteial/nidhi-seermai/internal/config"
	"github.com/vteial/nidhi-seermai/internal/i18n"
	"github.com/vteial/nidhi-seermai/internal/seed"
	"github.com/vteial/nidhi-seermai/internal/ui"
)

type pwTestEnv struct {
	t      *testing.T
	app    *tests.TestApp
	mux    http.Handler
	bundle *i18n.Bundle
	logs   *syncBuffer
	cfg    config.Config
	user   *core.Record
	tok    string
	now    time.Time
}

func newPasswordTestEnv(t *testing.T, withTestAccount bool) *pwTestEnv {
	t.Helper()

	app, err := tests.NewTestApp(t.TempDir())
	if err != nil {
		t.Fatalf("NewTestApp: %v", err)
	}
	t.Cleanup(app.Cleanup)

	cfg := testConfig()
	if withTestAccount {
		cfg.TestUserEmail = "test-user-1@nidhi.invalid"
		cfg.TestUserPassword = "test-account-pass"
	}

	if err := seed.Run(app, cfg, discardLogger()); err != nil {
		t.Fatalf("seed.Run: %v", err)
	}

	logs := &syncBuffer{}
	logger := slog.New(slog.NewJSONHandler(logs, nil))

	bundle, err := i18n.New(nil)
	if err != nil {
		t.Fatalf("i18n.New: %v", err)
	}

	env := &pwTestEnv{
		t:      t,
		app:    app,
		bundle: bundle,
		logs:   logs,
		cfg:    cfg,
		now:    secNow(t),
	}

	app.OnServe().BindFunc(func(se *core.ServeEvent) error {
		opts := ui.Options{
			Location: ist(t),
			AIMode:   "rules",
			Now:      func() time.Time { return env.now },
		}
		if err := ui.RegisterWithOptions(se.Router, opts, logger); err != nil {
			return err
		}
		return se.Next()
	})

	baseRouter, err := apis.NewRouter(app)
	if err != nil {
		t.Fatalf("NewRouter: %v", err)
	}
	se := &core.ServeEvent{App: app, Router: baseRouter}
	if err := app.OnServe().Trigger(se, func(se *core.ServeEvent) error {
		m, err := se.Router.BuildMux()
		env.mux = m
		return err
	}); err != nil {
		t.Fatalf("build router: %v", err)
	}

	user, err := app.FindAuthRecordByEmail("users", cfg.UserEmail)
	if err != nil {
		t.Fatalf("find user: %v", err)
	}
	tok, err := user.NewAuthToken()
	if err != nil {
		t.Fatalf("NewAuthToken: %v", err)
	}
	env.user = user
	env.tok = tok
	return env
}

func (e *pwTestEnv) do(method, target, remoteAddr, cookie string, form url.Values, headers map[string]string) *httptest.ResponseRecorder {
	e.t.Helper()
	var body *strings.Reader
	if form != nil {
		body = strings.NewReader(form.Encode())
	} else {
		body = strings.NewReader("")
	}
	req := httptest.NewRequest(method, target, body)
	if remoteAddr == "" {
		remoteAddr = "203.0.113.10:12345"
	}
	req.RemoteAddr = remoteAddr
	if form != nil {
		req.Header.Set("Content-Type", formEnc)
	}
	if cookie != "" {
		req.Header.Set("Cookie", cookie)
	}
	for k, v := range headers {
		req.Header.Set(k, v)
	}
	rec := httptest.NewRecorder()
	e.mux.ServeHTTP(rec, req)
	return rec
}

func (e *pwTestEnv) tr(lang string) *i18n.Translator {
	return e.bundle.Translator(lang)
}

func (e *pwTestEnv) cookie(tok, lang string) string {
	parts := []string{}
	if tok != "" {
		parts = append(parts, ui.SessionCookieName+"="+tok)
	}
	if lang != "" {
		parts = append(parts, "lang="+lang)
	}
	return strings.Join(parts, "; ")
}

func (e *pwTestEnv) login(remoteAddr, email, password string) *httptest.ResponseRecorder {
	e.t.Helper()
	return e.do(http.MethodPost, "/login", remoteAddr, "", url.Values{
		"email":    {email},
		"password": {password},
	}, nil)
}

func settingsPasswordCardHTML(body string) string {
	const needle = `action="/settings/password"`
	idx := strings.Index(body, needle)
	if idx < 0 {
		return ""
	}
	start := strings.LastIndex(body[:idx], "<article>")
	end := strings.Index(body[idx:], "</article>")
	if start < 0 || end < 0 {
		return ""
	}
	return body[start : idx+end+len("</article>")]
}

func findCookie(rec *httptest.ResponseRecorder, name string) *http.Cookie {
	for _, c := range rec.Result().Cookies() {
		if c.Name == name {
			return c
		}
	}
	return nil
}

func TestSettingsPasswordCardTemplate(t *testing.T) {
	e := newPasswordTestEnv(t, false)
	for _, lang := range []string{"en", "ta"} {
		t.Run(lang, func(t *testing.T) {
			tr := e.tr(lang)
			rec := e.do(http.MethodGet, "/settings", "", e.cookie(e.tok, lang), nil, nil)
			if rec.Code != http.StatusOK {
				t.Fatalf("GET /settings status = %d, want 200", rec.Code)
			}
			body := rec.Body.String()
			nameIdx := strings.Index(body, `action="/settings/name"`)
			pwIdx := strings.Index(body, `action="/settings/password"`)
			langIdx := strings.Index(body, `action="/settings/language"`)
			if nameIdx < 0 || pwIdx < 0 || langIdx < 0 || !(nameIdx < pwIdx && pwIdx < langIdx) {
				t.Fatalf("card order wrong: nameIdx=%d pwIdx=%d langIdx=%d", nameIdx, pwIdx, langIdx)
			}
			if got := strings.Count(body, `action="/settings/password"`); got != 1 {
				t.Fatalf("card count = %d, want 1", got)
			}
			card := settingsPasswordCardHTML(body)
			if card == "" {
				t.Fatal("missing Change password <article> card")
			}
			mustContain(t, card,
				`<h2>`+esc(tr.T("settings.password.heading"))+`</h2>`,
				`<form method="post" action="/settings/password">`,
				`<label for="settings-password-current">`+esc(tr.T("settings.password.current"))+`</label>`,
				`<label for="settings-password-new">`+esc(tr.T("settings.password.new"))+`</label>`,
				`<label for="settings-password-confirm">`+esc(tr.T("settings.password.confirm"))+`</label>`,
				`name="current_password"`,
				`autocomplete="current-password"`,
				`name="new_password"`,
				`autocomplete="new-password"`,
				`name="confirm_password"`,
				`<p class="muted">`+esc(tr.T("settings.password.hint"))+`</p>`,
				`<button type="submit">`+esc(tr.T("settings.password.submit"))+`</button>`,
			)
			if got := strings.Count(card, `type="password"`); got != 3 {
				t.Errorf("type=password count = %d, want 3", got)
			}
			if got := strings.Count(card, `autocomplete="new-password"`); got != 2 {
				t.Errorf("autocomplete=new-password count = %d, want 2", got)
			}
			if got := strings.Count(card, `required`); got != 3 {
				t.Errorf("required count = %d, want 3", got)
			}
			mustNotContain(t, card, "maxlength", "value=", `aria-invalid="true"`, `class="field-error"`, "data-draft", "hx-post")

			// Not on /login.
			loginRec := e.do(http.MethodGet, "/login", "", e.cookie("", lang), nil, nil)
			if loginRec.Code != http.StatusOK {
				t.Fatalf("GET /login status = %d, want 200", loginRec.Code)
			}
			mustNotContain(t, loginRec.Body.String(), `action="/settings/password"`, `settings-password-current`)

			// Failed POST never echoes posted passwords.
			failRec := e.do(http.MethodPost, "/settings/password", "203.0.113.11:1234", e.cookie(e.tok, lang), url.Values{
				"current_password": {"wrong-echo-cur-123"},
				"new_password":     {"new-echo-val-456"},
				"confirm_password": {"cfm-echo-val-789"},
			}, nil)
			if failRec.Code != http.StatusUnprocessableEntity {
				t.Fatalf("failed POST status = %d, want 422", failRec.Code)
			}
			failBody := failRec.Body.String()
			mustNotContain(t, failBody, "wrong-echo-cur-123", "new-echo-val-456", "cfm-echo-val-789")
			failCard := settingsPasswordCardHTML(failBody)
			mustNotContain(t, failCard, "value=")
		})
	}
}

func TestLoginNoticePasswordChanged(t *testing.T) {
	e := newPasswordTestEnv(t, false)
	for _, lang := range []string{"en", "ta"} {
		t.Run(lang, func(t *testing.T) {
			tr := e.tr(lang)

			rec := e.do(http.MethodGet, "/login?notice=password_changed", "", e.cookie("", lang), nil, nil)
			if rec.Code != http.StatusOK {
				t.Fatalf("status = %d, want 200", rec.Code)
			}
			body := rec.Body.String()
			wantNotice := `<p class="status-banner" role="status" data-clear-drafts>` + esc(tr.T("settings.password.done")) + `</p>`
			mustContain(t, body, wantNotice)
			if strings.Index(body, wantNotice) >= strings.Index(body, `<form method="post" action="/login">`) {
				t.Error("notice must appear above the login form")
			}

			for _, q := range []string{"notice=<script>alert(1)</script>", "notice=other"} {
				badRec := e.do(http.MethodGet, "/login?"+q, "", e.cookie("", lang), nil, nil)
				if badRec.Code != http.StatusOK {
					t.Fatalf("%s status = %d, want 200", q, badRec.Code)
				}
				badBody := badRec.Body.String()
				mustNotContain(t, badBody, `data-clear-drafts`, `role="status"`, `<script>alert(1)</script>`, `alert(1)`, `settings.password.done`, esc(tr.T("settings.password.done")))
			}

			plainRec := e.do(http.MethodGet, "/login", "", e.cookie("", lang), nil, nil)
			if plainRec.Code != http.StatusOK {
				t.Fatalf("plain /login status = %d, want 200", plainRec.Code)
			}
			mustNotContain(t, plainRec.Body.String(), `data-clear-drafts`, `role="status"`, esc(tr.T("settings.password.done")))
		})
	}
}

func TestSettingsPasswordWrongCurrent(t *testing.T) {
	for _, lang := range []string{"en", "ta"} {
		t.Run(lang, func(t *testing.T) {
			e := newPasswordTestEnv(t, false)
			tr := e.tr(lang)
			ip := "203.0.113.20:1111"

			for _, cur := range []string{"wrong-current-pw", ""} {
				rec := e.do(http.MethodPost, "/settings/password", ip, e.cookie(e.tok, lang), url.Values{
					"current_password": {cur},
					"new_password":     {"new-valid-pass-1"},
					"confirm_password": {"new-valid-pass-1"},
				}, nil)
				if rec.Code != http.StatusUnprocessableEntity {
					t.Fatalf("cur=%q status = %d, want 422", cur, rec.Code)
				}
				card := settingsPasswordCardHTML(rec.Body.String())
				mustContain(t, card,
					`aria-invalid="true"`,
					`aria-describedby="settings-password-current-error"`,
					`<small id="settings-password-current-error" class="field-error" role="alert">`+esc(tr.T("error.password.current_wrong"))+`</small>`,
				)
				mustNotContain(t, card, `settings-password-new-error`, `settings-password-confirm-error`)
			}

			// Old password still works.
			loginRec := e.login("198.51.100.1:2222", e.cfg.UserEmail, e.cfg.UserPassword)
			if loginRec.Code != http.StatusSeeOther {
				t.Fatalf("old password login status = %d, want 303", loginRec.Code)
			}

			// Confirm those 2 wrong attempts counted against the limiter (3 more = 5, 6th = 429).
			for range 3 {
				r := e.do(http.MethodPost, "/settings/password", ip, e.cookie(e.tok, lang), url.Values{
					"current_password": {"wrong-again"},
					"new_password":     {"new-valid-pass-1"},
					"confirm_password": {"new-valid-pass-1"},
				}, nil)
				if r.Code != http.StatusUnprocessableEntity {
					t.Fatalf("wrong attempt status = %d, want 422", r.Code)
				}
			}
			sixth := e.do(http.MethodPost, "/settings/password", ip, e.cookie(e.tok, lang), url.Values{
				"current_password": {e.cfg.UserPassword},
				"new_password":     {"new-valid-pass-1"},
				"confirm_password": {"new-valid-pass-1"},
			}, nil)
			if sixth.Code != http.StatusTooManyRequests {
				t.Fatalf("6th attempt status = %d, want 429 (wrong current must record failure)", sixth.Code)
			}
		})
	}
}

func TestSettingsPasswordRateLimit(t *testing.T) {
	for _, lang := range []string{"en", "ta"} {
		t.Run(lang, func(t *testing.T) {
			e := newPasswordTestEnv(t, false)
			tr := e.tr(lang)
			ip := "203.0.113.30:4000"
			otherIP := "198.51.100.30:4000"

			for i := range 5 {
				rec := e.do(http.MethodPost, "/settings/password", ip, e.cookie(e.tok, lang), url.Values{
					"current_password": {"wrong-pw"},
					"new_password":     {"valid-new-pw-1"},
					"confirm_password": {"valid-new-pw-1"},
				}, nil)
				if rec.Code != http.StatusUnprocessableEntity {
					t.Fatalf("attempt %d status = %d, want 422", i+1, rec.Code)
				}
			}

			// 6th with CORRECT current password is refused with 429 and Retry-After.
			rec := e.do(http.MethodPost, "/settings/password", ip, e.cookie(e.tok, lang), url.Values{
				"current_password": {e.cfg.UserPassword},
				"new_password":     {"valid-new-pw-1"},
				"confirm_password": {"valid-new-pw-1"},
			}, nil)
			if rec.Code != http.StatusTooManyRequests {
				t.Fatalf("6th status = %d, want 429", rec.Code)
			}
			if rec.Header().Get("Retry-After") == "" {
				t.Error("missing Retry-After header on 429")
			}
			wantMsg := esc(tr.T("login.error_rate_limited", "minutes", 15))
			card := settingsPasswordCardHTML(rec.Body.String())
			mustContain(t, card,
				`aria-invalid="true"`,
				`aria-describedby="settings-password-current-error"`,
				`<small id="settings-password-current-error" class="field-error" role="alert">`+wantMsg+`</small>`,
			)

			// Normal sign-in from the same IP is also refused (shared limiter).
			loginBlocked := e.login(ip, e.cfg.UserEmail, e.cfg.UserPassword)
			if loginBlocked.Code != http.StatusTooManyRequests {
				t.Fatalf("login from rate-limited IP status = %d, want 429", loginBlocked.Code)
			}

			// Another IP is unaffected and confirms password is unchanged.
			otherLogin := e.login(otherIP, e.cfg.UserEmail, e.cfg.UserPassword)
			if otherLogin.Code != http.StatusSeeOther {
				t.Fatalf("login from other IP status = %d, want 303 (password should be unchanged)", otherLogin.Code)
			}
		})
	}
}

func TestSettingsPasswordNewValidation(t *testing.T) {
	tamilOver71 := strings.Repeat("க", 24) // 24 runes, 72 UTF-8 bytes
	if runes, bytesLen := utf8.RuneCountInString(tamilOver71), len(tamilOver71); runes >= 71 || bytesLen <= 71 {
		t.Fatalf("bad tamil test fixture: runes=%d bytes=%d", runes, bytesLen)
	}
	ascii71 := strings.Repeat("a", 71)
	ascii72 := strings.Repeat("a", 72)

	for _, lang := range []string{"en", "ta"} {
		t.Run(lang, func(t *testing.T) {
			e := newPasswordTestEnv(t, false)
			tr := e.tr(lang)
			ip := "203.0.113.40:5000"

			// Current password checked FIRST before rules on new password.
			first := e.do(http.MethodPost, "/settings/password", ip, e.cookie(e.tok, lang), url.Values{
				"current_password": {"wrong-pw"},
				"new_password":     {"short"},
				"confirm_password": {"diff"},
			}, nil)
			if first.Code != http.StatusUnprocessableEntity {
				t.Fatalf("wrong current + short new status = %d, want 422", first.Code)
			}
			mustContain(t, settingsPasswordCardHTML(first.Body.String()),
				`settings-password-current-error`, esc(tr.T("error.password.current_wrong")))

			cases := []struct {
				name      string
				newPW     string
				confirmPW string
				errID     string
				wantErr   string
			}{
				{"ascii 7 chars", "1234567", "1234567", "settings-password-new-error", tr.T("error.password.too_short", "min", 8)},
				{"tamil 7 runes", strings.Repeat("க", 7), strings.Repeat("க", 7), "settings-password-new-error", tr.T("error.password.too_short", "min", 8)},
				{"ascii 72 bytes", ascii72, ascii72, "settings-password-new-error", tr.T("error.password.too_long", "max", 71)},
				{"tamil 24 runes 72 bytes", tamilOver71, tamilOver71, "settings-password-new-error", tr.T("error.password.too_long", "max", 71)},
				{"mismatch", "valid-pass-1", "valid-pass-2", "settings-password-confirm-error", tr.T("error.password.mismatch")},
				// Extra failure checks confirm validation errors do not call RecordFailure.
				{"extra short 1", "1234567", "1234567", "settings-password-new-error", tr.T("error.password.too_short", "min", 8)},
				{"extra short 2", "1234567", "1234567", "settings-password-new-error", tr.T("error.password.too_short", "min", 8)},
			}
			for _, tc := range cases {
				t.Run(tc.name, func(t *testing.T) {
					rec := e.do(http.MethodPost, "/settings/password", ip, e.cookie(e.tok, lang), url.Values{
						"current_password": {e.cfg.UserPassword},
						"new_password":     {tc.newPW},
						"confirm_password": {tc.confirmPW},
					}, nil)
					if rec.Code != http.StatusUnprocessableEntity {
						t.Fatalf("status = %d, want 422", rec.Code)
					}
					card := settingsPasswordCardHTML(rec.Body.String())
					mustContain(t, card,
						`aria-invalid="true"`,
						`aria-describedby="`+tc.errID+`"`,
						`<small id="`+tc.errID+`" class="field-error" role="alert">`+esc(tc.wantErr)+`</small>`,
					)
				})
			}

			// Exactly 71 ASCII bytes is accepted (also proves validation errors did not lock out the IP).
			okRec := e.do(http.MethodPost, "/settings/password", ip, e.cookie(e.tok, lang), url.Values{
				"current_password": {e.cfg.UserPassword},
				"new_password":     {ascii71},
				"confirm_password": {ascii71},
			}, nil)
			if okRec.Code != http.StatusSeeOther {
				t.Fatalf("71-byte password status = %d, want 303", okRec.Code)
			}
			if got := e.login("198.51.100.40:5001", e.cfg.UserEmail, ascii71); got.Code != http.StatusSeeOther {
				t.Fatalf("login with 71-byte password status = %d, want 303", got.Code)
			}
		})
	}
}

func TestPasswordChangeSuccessAndSessionInvalidation(t *testing.T) {
	for _, lang := range []string{"en", "ta"} {
		t.Run(lang, func(t *testing.T) {
			e := newPasswordTestEnv(t, false)
			oldTokenKey := e.user.TokenKey()
			tok2, err := e.user.NewAuthToken()
			if err != nil {
				t.Fatal(err)
			}
			ip := "203.0.113.50:6000"
			newPW := "brand-new-pass-9"

			// Record 4 failures first to confirm success does NOT call loginLimiter.Reset.
			for range 4 {
				r := e.do(http.MethodPost, "/settings/password", ip, e.cookie(e.tok, lang), url.Values{
					"current_password": {"wrong-pw"},
					"new_password":     {newPW},
					"confirm_password": {newPW},
				}, nil)
				if r.Code != http.StatusUnprocessableEntity {
					t.Fatalf("setup wrong attempt status = %d, want 422", r.Code)
				}
			}

			rec := e.do(http.MethodPost, "/settings/password", ip, e.cookie(e.tok, lang), url.Values{
				"current_password": {e.cfg.UserPassword},
				"new_password":     {newPW},
				"confirm_password": {newPW},
			}, nil)
			if rec.Code != http.StatusSeeOther {
				t.Fatalf("status = %d, want 303", rec.Code)
			}
			if loc := rec.Header().Get("Location"); loc != "/login?notice=password_changed" {
				t.Fatalf("Location = %q, want /login?notice=password_changed", loc)
			}
			c := findCookie(rec, ui.SessionCookieName)
			if c == nil {
				t.Fatalf("missing clearing %s cookie", ui.SessionCookieName)
			}
			if c.Value != "" || c.MaxAge >= 0 || c.Path != "/" || !c.HttpOnly || c.SameSite != http.SameSiteLaxMode {
				t.Fatalf("unexpected clearing cookie: %+v", c)
			}

			// PocketBase rotated tokenKey on save.
			updated, err := e.app.FindRecordById("users", e.user.Id)
			if err != nil {
				t.Fatal(err)
			}
			if updated.TokenKey() == oldTokenKey {
				t.Fatal("expected tokenKey to change after password change")
			}

			// Both older sessions are rejected.
			for name, oldTok := range map[string]string{"tok1": e.tok, "tok2": tok2} {
				r := e.do(http.MethodGet, "/settings", "", e.cookie(oldTok, lang), nil, nil)
				if r.Code != http.StatusSeeOther || !strings.HasPrefix(r.Header().Get("Location"), "/login") {
					t.Fatalf("old session %s was not rejected: status=%d loc=%q", name, r.Code, r.Header().Get("Location"))
				}
			}

			// Old password is refused; new password signs in (from another IP so limiter doesn't interfere).
			oldLogin := e.login("198.51.100.51:1000", e.cfg.UserEmail, e.cfg.UserPassword)
			if oldLogin.Code != http.StatusUnauthorized {
				t.Fatalf("old password login status = %d, want 401", oldLogin.Code)
			}
			newLogin := e.login("198.51.100.52:1000", e.cfg.UserEmail, newPW)
			if newLogin.Code != http.StatusSeeOther {
				t.Fatalf("new password login status = %d, want 303", newLogin.Code)
			}
			newCookie := findCookie(newLogin, ui.SessionCookieName)
			if newCookie == nil || newCookie.Value == "" {
				t.Fatal("new login did not set session cookie")
			}
			after := e.do(http.MethodGet, "/settings", "", e.cookie(newCookie.Value, lang), nil, nil)
			if after.Code != http.StatusOK {
				t.Fatalf("GET /settings with new session status = %d, want 200", after.Code)
			}

			// Limiter was NOT reset on password change: 1 more failure from ip reaches 5, next is 429.
			oneMore := e.login(ip, e.cfg.UserEmail, "wrong-pw")
			if oneMore.Code != http.StatusUnauthorized {
				t.Fatalf("5th failure status = %d, want 401", oneMore.Code)
			}
			blocked := e.login(ip, e.cfg.UserEmail, newPW)
			if blocked.Code != http.StatusTooManyRequests {
				t.Fatalf("6th attempt after success status = %d, want 429 (limiter must not reset)", blocked.Code)
			}
		})
	}
}

func TestSettingsPasswordIgnoresFormIdentityFields(t *testing.T) {
	e := newPasswordTestEnv(t, true) // seeds personal (user) and test user (user B)
	userB, err := e.app.FindAuthRecordByEmail("users", e.cfg.TestUserEmail)
	if err != nil {
		t.Fatal(err)
	}
	userBOrigTokenKey := userB.TokenKey()
	userAOrigEmail := e.user.Email()
	userAOrigName := e.user.GetString("name")
	newPW := "only-user-a-new-pw"

	// Signed in as A, send B's identity fields with A's current password -> only A changes.
	rec := e.do(http.MethodPost, "/settings/password", "203.0.113.60:1234", e.cookie(e.tok, "en"), url.Values{
		"current_password": {e.cfg.UserPassword},
		"new_password":     {newPW},
		"confirm_password": {newPW},
		"id":               {userB.Id},
		"user":             {userB.Id},
		"user_id":          {userB.Id},
		"email":            {userB.Email()},
		"name":             {"Injected Name"},
	}, nil)
	if rec.Code != http.StatusSeeOther {
		t.Fatalf("status = %d, want 303", rec.Code)
	}

	gotA, err := e.app.FindRecordById("users", e.user.Id)
	if err != nil {
		t.Fatal(err)
	}
	gotB, err := e.app.FindRecordById("users", userB.Id)
	if err != nil {
		t.Fatal(err)
	}
	if !gotA.ValidatePassword(newPW) {
		t.Fatal("signed-in user A password was not updated")
	}
	if gotA.Email() != userAOrigEmail || gotA.GetString("name") != userAOrigName {
		t.Fatalf("user A identity fields changed: email=%q name=%q", gotA.Email(), gotA.GetString("name"))
	}
	if !gotB.ValidatePassword(e.cfg.TestUserPassword) || gotB.TokenKey() != userBOrigTokenKey {
		t.Fatal("other user B was modified by form identity fields")
	}

	// Signed in as B, send A's id/user/user_id with A's current password -> 422, neither changes.
	tokB, err := gotB.NewAuthToken()
	if err != nil {
		t.Fatal(err)
	}
	bad := e.do(http.MethodPost, "/settings/password", "203.0.113.61:1234", e.cookie(tokB, "en"), url.Values{
		"current_password": {newPW},
		"new_password":     {"hijack-pw-123"},
		"confirm_password": {"hijack-pw-123"},
		"id":               {gotA.Id},
		"user":             {gotA.Id},
		"user_id":          {gotA.Id},
	}, nil)
	if bad.Code != http.StatusUnprocessableEntity {
		t.Fatalf("cross-user attempt status = %d, want 422", bad.Code)
	}
	checkA, _ := e.app.FindRecordById("users", e.user.Id)
	checkB, _ := e.app.FindRecordById("users", userB.Id)
	if !checkA.ValidatePassword(newPW) || !checkB.ValidatePassword(e.cfg.TestUserPassword) {
		t.Fatal("cross-user attempt altered a password")
	}
}

func TestSettingsPasswordUnauthenticatedAndCSRF(t *testing.T) {
	e := newPasswordTestEnv(t, false)

	// Unauthenticated POST redirects to /login and changes nothing.
	unauth := e.do(http.MethodPost, "/settings/password", "203.0.113.70:1234", "", url.Values{
		"current_password": {e.cfg.UserPassword},
		"new_password":     {"unauth-new-pw"},
		"confirm_password": {"unauth-new-pw"},
	}, nil)
	if unauth.Code != http.StatusSeeOther || !strings.HasPrefix(unauth.Header().Get("Location"), "/login") {
		t.Fatalf("unauth POST status=%d loc=%q, want 303 /login", unauth.Code, unauth.Header().Get("Location"))
	}

	// Cross-site POST is refused by CSRF middleware with 403.
	csrf := e.do(http.MethodPost, "/settings/password", "203.0.113.71:1234", e.cookie(e.tok, "en"), url.Values{
		"current_password": {e.cfg.UserPassword},
		"new_password":     {"csrf-new-pw-1"},
		"confirm_password": {"csrf-new-pw-1"},
	}, map[string]string{
		"Sec-Fetch-Site": "cross-site",
		"Origin":         "https://evil.example",
	})
	if csrf.Code != http.StatusForbidden {
		t.Fatalf("cross-site POST status = %d, want 403", csrf.Code)
	}

	// GET /settings/password is not served as a page.
	getRec := e.do(http.MethodGet, "/settings/password", "203.0.113.72:1234", e.cookie(e.tok, "en"), nil, nil)
	if getRec.Code != http.StatusNotFound && getRec.Code != http.StatusMethodNotAllowed {
		t.Fatalf("GET /settings/password status = %d, want 404 or 405", getRec.Code)
	}

	got, _ := e.app.FindRecordById("users", e.user.Id)
	if !got.ValidatePassword(e.cfg.UserPassword) {
		t.Fatal("password changed after rejected requests")
	}
}

func TestSettingsPasswordNeverLogsOrEchoesSecret(t *testing.T) {
	e := newPasswordTestEnv(t, false)
	ip := "203.0.113.80:1234"
	curSentinel := "s3cret-sentinel-cur-pw"
	newSentinel := "s3cret-sentinel-pw"
	cfmSentinel := "s3cret-sentinel-cfm-pw"

	calls := []url.Values{
		{"current_password": {curSentinel}, "new_password": {newSentinel}, "confirm_password": {newSentinel}},
		{"current_password": {e.cfg.UserPassword}, "new_password": {"s3cret"}, "confirm_password": {"s3cret"}},
		{"current_password": {e.cfg.UserPassword}, "new_password": {newSentinel + strings.Repeat("x", 60)}, "confirm_password": {newSentinel + strings.Repeat("x", 60)}},
		{"current_password": {e.cfg.UserPassword}, "new_password": {newSentinel}, "confirm_password": {cfmSentinel}},
		{"current_password": {e.cfg.UserPassword}, "new_password": {newSentinel}, "confirm_password": {newSentinel}},
	}
	for i, form := range calls {
		rec := e.do(http.MethodPost, "/settings/password", ip, e.cookie(e.tok, "en"), form, nil)
		body := rec.Body.String()
		headers := strings.Join(rec.Header().Values("Location"), " ")
		for _, s := range []string{curSentinel, newSentinel, cfmSentinel} {
			if strings.Contains(body, s) || strings.Contains(headers, s) {
				t.Fatalf("call %d leaked sentinel %q in response", i, s)
			}
		}
	}

	// Also trigger rate limit using sentinel values.
	rlIP := "203.0.113.81:1234"
	for range 6 {
		rec := e.do(http.MethodPost, "/settings/password", rlIP, e.cookie(e.tok, "en"), url.Values{
			"current_password": {curSentinel},
			"new_password":     {newSentinel},
			"confirm_password": {newSentinel},
		}, nil)
		for _, s := range []string{curSentinel, newSentinel, cfmSentinel} {
			if strings.Contains(rec.Body.String(), s) {
				t.Fatalf("rate-limit response leaked sentinel %q", s)
			}
		}
	}

	logOutput := e.logs.String()
	for _, s := range []string{curSentinel, newSentinel, cfmSentinel, e.cfg.UserPassword} {
		if strings.Contains(logOutput, s) {
			t.Fatalf("logger output leaked sentinel %q: %s", s, logOutput)
		}
	}
}

func TestSettingsPasswordTestAccount(t *testing.T) {
	e := newPasswordTestEnv(t, true)
	testUser, err := e.app.FindAuthRecordByEmail("users", e.cfg.TestUserEmail)
	if err != nil {
		t.Fatal(err)
	}
	testTok, err := testUser.NewAuthToken()
	if err != nil {
		t.Fatal(err)
	}
	personalTokKey := e.user.TokenKey()
	newTestPW := "new-test-account-pw-9"

	rec := e.do(http.MethodPost, "/settings/password", "203.0.113.90:1234", e.cookie(testTok, "en"), url.Values{
		"current_password": {e.cfg.TestUserPassword},
		"new_password":     {newTestPW},
		"confirm_password": {newTestPW},
	}, nil)
	if rec.Code != http.StatusSeeOther || rec.Header().Get("Location") != "/login?notice=password_changed" {
		t.Fatalf("test account change failed: status=%d loc=%q", rec.Code, rec.Header().Get("Location"))
	}

	// Test account old session is gone, old password fails, new password works.
	if r := e.do(http.MethodGet, "/settings", "", e.cookie(testTok, "en"), nil, nil); r.Code != http.StatusSeeOther {
		t.Fatalf("old test session status = %d, want 303", r.Code)
	}
	if r := e.login("198.51.100.91:1234", e.cfg.TestUserEmail, e.cfg.TestUserPassword); r.Code != http.StatusUnauthorized {
		t.Fatalf("old test password login status = %d, want 401", r.Code)
	}
	if r := e.login("198.51.100.92:1234", e.cfg.TestUserEmail, newTestPW); r.Code != http.StatusSeeOther {
		t.Fatalf("new test password login status = %d, want 303", r.Code)
	}

	// Personal account is completely untouched.
	personal, err := e.app.FindRecordById("users", e.user.Id)
	if err != nil {
		t.Fatal(err)
	}
	if personal.TokenKey() != personalTokKey || !personal.ValidatePassword(e.cfg.UserPassword) {
		t.Fatal("personal account changed when test account changed its password")
	}
	if r := e.do(http.MethodGet, "/settings", "", e.cookie(e.tok, "en"), nil, nil); r.Code != http.StatusOK {
		t.Fatalf("personal session after test account change status = %d, want 200", r.Code)
	}
}
