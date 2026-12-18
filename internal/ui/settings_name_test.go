package ui_test

import (
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/vteial/nidhi-seermai/internal/i18n"
	"github.com/vteial/nidhi-seermai/internal/ui"
)

func userBlockHTML(body string) string {
	return regexp.MustCompile(`(?s)<div class="user-block" role="group".*?</div>`).FindString(body)
}

func settingsNameCardHTML(body string) string {
	return regexp.MustCompile(`(?s)<article>\s*<h2>.*?action="/settings/name".*?</article>`).FindString(body)
}

func TestSettingsNameCardRenderingAndOrder(t *testing.T) {
	app, user, tok := newSeededApp(t)
	bundle, err := i18n.New(nil)
	if err != nil {
		t.Fatal(err)
	}

	for _, tc := range []struct {
		name     string
		setName  string
		lang     string
		query    string
		wantVal  string
		wantSave bool
	}{
		{"en empty", "", "en", "", "", false},
		{"ta empty", "", "ta", "", "", false},
		{"en set with saved", "Agni Eialarasu", "en", "?saved=name", "Agni Eialarasu", true},
		{"ta set with saved", "தமிழ் செல்வம்", "ta", "?saved=name", "தமிழ் செல்வம்", true},
		{"other saved param ignored", "Agni Eialarasu", "en", "?saved=other", "Agni Eialarasu", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			user.Set("name", tc.setName)
			if err := app.Save(user); err != nil {
				t.Fatal(err)
			}
			tr := bundle.Translator(tc.lang)
			cookie := ui.SessionCookieName + "=" + tok + "; lang=" + tc.lang
			runLang(t, app, tc.name, langCall{
				method: http.MethodGet, url: "/settings" + tc.query, status: http.StatusOK, cookie: cookie,
				check: func(t testing.TB, _ *http.Response, body string) {
					nameIdx := strings.Index(body, `action="/settings/name"`)
					langIdx := strings.Index(body, `action="/settings/language"`)
					if nameIdx < 0 || langIdx < 0 || nameIdx >= langIdx {
						t.Fatalf("Your name card must appear before Language card: nameIdx=%d langIdx=%d", nameIdx, langIdx)
					}
					card := settingsNameCardHTML(body)
					if card == "" {
						t.Fatal("missing Your name <article> card")
					}
					mustContain(t, card,
						`<h2>`+esc(tr.T("settings.name.heading"))+`</h2>`,
						`<form method="post" action="/settings/name">`,
						`<label for="settings-name">`+esc(tr.T("settings.name.label"))+`</label>`,
						`id="settings-name"`,
						`name="name"`,
						`type="text"`,
						`autocomplete="name"`,
						`maxlength="60"`,
						`value="`+esc(tc.wantVal)+`"`,
						`<p class="muted">`+esc(tr.T("settings.name.hint"))+`</p>`,
						`id="settings-name-status"`,
						`role="status"`,
					)
					mustNotContain(t, card, "data-draft", "hx-post", `aria-invalid="true"`, `class="field-error"`)
					if !iconThenLabel(card, `<button type="submit"`, `</button>`, tr.T("form.save")) {
						t.Errorf("Save button lacks icon-save + %q", tr.T("form.save"))
					}
					statusRe := regexp.MustCompile(`(?s)<p id="settings-name-status" role="status"[^>]*>(.*?)</p>`)
					m := statusRe.FindStringSubmatch(card)
					if m == nil {
						t.Fatalf("missing always-present role=status element in card: %s", card)
					}
					if tc.wantSave {
						if m[1] != esc(tr.T("settings.name.saved")) {
							t.Errorf("status = %q, want %q", m[1], esc(tr.T("settings.name.saved")))
						}
					} else if m[1] != "" {
						t.Errorf("status = %q, want empty", m[1])
					}
					if n := strings.Count(body, "<h1"); n != 1 {
						t.Errorf("h1 count = %d, want 1", n)
					}
				},
			})
		})
	}
}

func TestSettingsNamePostFlowNormalisationAndSessionSurvival(t *testing.T) {
	app, user, tok := newSeededApp(t)
	origEmail := user.Email()
	origHash := user.GetString("password")
	origAccount := user.GetString("account")
	origTokenKey := user.TokenKey()

	bundle, err := i18n.New(nil)
	if err != nil {
		t.Fatal(err)
	}

	for _, lang := range []string{"en", "ta"} {
		cookie := ui.SessionCookieName + "=" + tok + "; lang=" + lang
		tr := bundle.Translator(lang)

		// 1. Save a name with outer spaces, tabs and line breaks; case must be preserved.
		runLang(t, app, lang+" save normalised", langCall{
			method: http.MethodPost, url: "/settings/name", cookie: cookie,
			form:   url.Values{"name": {"  Agni \n\t  Eialarasu  "}},
			status: http.StatusSeeOther,
			check: func(t testing.TB, res *http.Response, _ string) {
				if loc := res.Header.Get("Location"); loc != "/settings?saved=name" {
					t.Errorf("Location = %q, want /settings?saved=name", loc)
				}
			},
		})

		got, err := app.FindRecordById("users", user.Id)
		if err != nil {
			t.Fatal(err)
		}
		if got.GetString("name") != "Agni Eialarasu" {
			t.Fatalf("saved name = %q, want %q", got.GetString("name"), "Agni Eialarasu")
		}
		if got.Email() != origEmail || got.GetString("password") != origHash || got.GetString("account") != origAccount || got.TokenKey() != origTokenKey {
			t.Fatalf("user fields mutated unexpectedly: email=%q account=%q tokenKeySame=%v hashSame=%v",
				got.Email(), got.GetString("account"), got.TokenKey() == origTokenKey, got.GetString("password") == origHash)
		}

		// Session cookie still works on redirect target and shows new name + initials.
		runLang(t, app, lang+" after save", langCall{
			method: http.MethodGet, url: "/settings?saved=name", cookie: cookie, status: http.StatusOK,
			check: func(t testing.TB, _ *http.Response, body string) {
				b := userBlockHTML(body)
				mustContain(t, b, `<span class="user-name">Agni Eialarasu</span>`, `<span class="user-email">`+origEmail+`</span>`, `aria-hidden="true">AE</span>`)
				mustContain(t, body, `value="Agni Eialarasu"`, esc(tr.T("settings.name.saved")))
			},
		})

		// 2. Save a Tamil name.
		runLang(t, app, lang+" save tamil", langCall{
			method: http.MethodPost, url: "/settings/name", cookie: cookie,
			form:   url.Values{"name": {"  தமிழ்\t\tசெல்வம்  "}},
			status: http.StatusSeeOther,
		})
		runLang(t, app, lang+" after tamil", langCall{
			method: http.MethodGet, url: "/ledger", cookie: cookie, status: http.StatusOK,
			check: func(t testing.TB, _ *http.Response, body string) {
				b := userBlockHTML(body)
				mustContain(t, b, `<span class="user-name">தமிழ் செல்வம்</span>`, `<span class="user-email">`+origEmail+`</span>`, `aria-hidden="true">தச</span>`)
			},
		})

		// 3. Clear name via whitespace-only input -> falls back to email.
		runLang(t, app, lang+" clear whitespace", langCall{
			method: http.MethodPost, url: "/settings/name", cookie: cookie,
			form:   url.Values{"name": {" \t\r\n "}},
			status: http.StatusSeeOther,
		})
		got, err = app.FindRecordById("users", user.Id)
		if err != nil {
			t.Fatal(err)
		}
		if got.GetString("name") != "" {
			t.Fatalf("cleared name = %q, want empty", got.GetString("name"))
		}
		runLang(t, app, lang+" after clear", langCall{
			method: http.MethodGet, url: "/settings?saved=name", cookie: cookie, status: http.StatusOK,
			check: func(t testing.TB, _ *http.Response, body string) {
				b := userBlockHTML(body)
				mustContain(t, b, `<span class="user-name">`+origEmail+`</span>`, `aria-hidden="true">U</span>`)
				mustNotContain(t, b, "user-email")
				mustContain(t, body, `value=""`, esc(tr.T("settings.name.saved")))
			},
		})
	}
}

func TestSettingsNameBoundariesAndValidationError(t *testing.T) {
	app, user, tok := newSeededApp(t)
	user.Set("name", "Keep Me")
	if err := app.Save(user); err != nil {
		t.Fatal(err)
	}
	bundle, err := i18n.New(nil)
	if err != nil {
		t.Fatal(err)
	}

	// 60 runes Tamil (base + combining mark = 2 runes each, 30 * 2 = 60 runes).
	tamil60 := strings.Repeat("கா", 30)
	if n := utf8.RuneCountInString(tamil60); n != 60 {
		t.Fatalf("tamil60 rune count = %d, want 60", n)
	}
	tamil61 := strings.Repeat("கா", 30) + "க"
	if n := utf8.RuneCountInString(tamil61); n != 61 {
		t.Fatalf("tamil61 rune count = %d, want 61", n)
	}

	// Valid 60-character boundaries (with outer spaces that trim to 60).
	for _, tc := range []struct {
		name string
		raw  string
		want string
	}{
		{"ascii 60", strings.Repeat("a", 60), strings.Repeat("a", 60)},
		{"ascii 60 with outer spaces", "  " + strings.Repeat("b", 60) + "\t\n", strings.Repeat("b", 60)},
		{"tamil 60 runes", tamil60, tamil60},
	} {
		runLang(t, app, tc.name, langCall{
			method: http.MethodPost, url: "/settings/name", cookie: ui.SessionCookieName + "=" + tok,
			form: url.Values{"name": {tc.raw}}, status: http.StatusSeeOther,
		})
		got, err := app.FindRecordById("users", user.Id)
		if err != nil {
			t.Fatal(err)
		}
		if got.GetString("name") != tc.want {
			t.Errorf("%s: saved = %q, want %q", tc.name, got.GetString("name"), tc.want)
		}
	}

	// Reset to a known name so we verify nothing is saved on 422.
	user.Set("name", "Keep Me")
	if err := app.Save(user); err != nil {
		t.Fatal(err)
	}

	for _, lang := range []string{"en", "ta"} {
		tr := bundle.Translator(lang)
		wantErr := esc(tr.T("error.user_name.too_long", "max", 60))
		for _, tc := range []struct {
			name string
			raw  string
		}{
			{"ascii 61", strings.Repeat("x", 61)},
			{"tamil 61 runes", tamil61},
		} {
			t.Run(lang+" "+tc.name, func(t *testing.T) {
				runLang(t, app, lang+" "+tc.name, langCall{
					method: http.MethodPost, url: "/settings/name?saved=name",
					cookie: ui.SessionCookieName + "=" + tok + "; lang=" + lang,
					form:   url.Values{"name": {tc.raw}},
					status: http.StatusUnprocessableEntity,
					check: func(t testing.TB, _ *http.Response, body string) {
						card := settingsNameCardHTML(body)
						mustContain(t, card,
							`value="`+esc(tc.raw)+`"`,
							`aria-invalid="true"`,
							`aria-describedby="settings-name-error"`,
							`class="needs-attention"`,
							`<small id="settings-name-error" class="field-error" role="alert">`+wantErr+`</small>`,
						)
						// Column still shows previously saved name, status is empty, rest of Settings renders.
						mustContain(t, userBlockHTML(body), `<span class="user-name">Keep Me</span>`)
						mustContain(t, card, `<p id="settings-name-status" role="status" aria-live="polite"></p>`)
						mustContain(t, body, `id="settings-lang"`, `href="/settings/backup.zip"`)
					},
				})
				got, err := app.FindRecordById("users", user.Id)
				if err != nil {
					t.Fatal(err)
				}
				if got.GetString("name") != "Keep Me" {
					t.Errorf("422 mutated DB name to %q", got.GetString("name"))
				}
			})
		}
	}
}

func TestSettingsNameSecurityAndHTMLEscaping(t *testing.T) {
	app, user, tok := newSeededApp(t)
	cookie := ui.SessionCookieName + "=" + tok

	// Signed-out POST redirects to /login.
	runLang(t, app, "signed-out POST", langCall{
		method: http.MethodPost, url: "/settings/name",
		form: url.Values{"name": {"Attacker"}}, status: http.StatusSeeOther,
		check: func(t testing.TB, res *http.Response, _ string) {
			if loc := res.Header.Get("Location"); !strings.HasPrefix(loc, "/login") {
				t.Errorf("Location = %q, want /login prefix", loc)
			}
		},
	})

	// GET /settings/name is not served as a page.
	runLang(t, app, "GET /settings/name", langCall{
		method: http.MethodGet, url: "/settings/name", cookie: cookie,
		status: http.StatusNotFound,
	})

	// Cross-site POST is refused with 403.
	runLang(t, app, "cross-site POST", langCall{
		method: http.MethodPost, url: "/settings/name", cookie: cookie,
		headers: map[string]string{"Sec-Fetch-Site": "cross-site", "Origin": "https://evil.example"},
		form:    url.Values{"name": {"Evil"}}, status: http.StatusForbidden,
	})

	// Extra id/email/account fields in the form are ignored.
	origEmail := user.Email()
	origAccount := user.GetString("account")
	runLang(t, app, "extra fields ignored", langCall{
		method: http.MethodPost, url: "/settings/name", cookie: cookie,
		form: url.Values{
			"name":    {"Safe Name"},
			"id":      {"otheruserid0000"},
			"email":   {"hacked@example.invalid"},
			"account": {"otheracctid0000"},
		},
		status: http.StatusSeeOther,
	})
	got, err := app.FindRecordById("users", user.Id)
	if err != nil {
		t.Fatal(err)
	}
	if got.GetString("name") != "Safe Name" || got.Email() != origEmail || got.GetString("account") != origAccount || got.Id != user.Id {
		t.Fatalf("extra form fields altered identity: id=%q email=%q account=%q name=%q", got.Id, got.Email(), got.GetString("account"), got.GetString("name"))
	}

	// HTML / script payloads stored verbatim and rendered escaped everywhere.
	for _, payload := range []string{`<b>x</b>`, `"><script>`} {
		t.Run("escape "+payload, func(t *testing.T) {
			runLang(t, app, "save html", langCall{
				method: http.MethodPost, url: "/settings/name", cookie: cookie,
				form: url.Values{"name": {payload}}, status: http.StatusSeeOther,
			})
			got, err := app.FindRecordById("users", user.Id)
			if err != nil {
				t.Fatal(err)
			}
			if got.GetString("name") != payload {
				t.Fatalf("stored = %q, want %q", got.GetString("name"), payload)
			}
			runLang(t, app, "render escaped", langCall{
				method: http.MethodGet, url: "/settings?saved=name", cookie: cookie, status: http.StatusOK,
				check: func(t testing.TB, _ *http.Response, body string) {
					b := userBlockHTML(body)
					card := settingsNameCardHTML(body)
					escaped := esc(payload)
					mustContain(t, b, `<span class="user-name">`+escaped+`</span>`)
					mustContain(t, card, `value="`+escaped+`"`)
					mustNotContain(t, b, payload)
					mustNotContain(t, card, payload)
				},
			})
		})
	}
}
