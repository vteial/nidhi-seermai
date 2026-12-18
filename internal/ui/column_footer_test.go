package ui_test

import (
	"encoding/json"
	"net/http"
	"os"
	"regexp"
	"strings"
	"testing"

	"github.com/vteial/nidhi-seermai/internal/i18n"
	"github.com/vteial/nidhi-seermai/internal/ui"
)

func TestColumnFooterDOMOrderAndSettingsCurrent(t *testing.T) {
	app, _, tok, _ := newLoggedApp(t)
	for _, lang := range []string{"en", "ta"} {
		cookie := ui.SessionCookieName + "=" + tok + "; lang=" + lang
		for _, p := range shellPages {
			runLang(t, app, lang+" order "+p.path, langCall{
				method: http.MethodGet, url: p.path, status: http.StatusOK, cookie: cookie,
				check: func(t testing.TB, _ *http.Response, body string) {
					navEnd := strings.Index(body, "</nav>")
					if navEnd < 0 {
						t.Fatal("missing </nav>")
					}
					asideEnd := strings.Index(body[navEnd:], "</aside>")
					if asideEnd < 0 {
						t.Fatal("missing </aside> after </nav>")
					}
					tail := body[navEnd : navEnd+asideEnd]
					markers := []string{
						`<a href="/settings"`,
						`data-theme-control`,
						`data-theme-cycle`,
						`<form method="post" action="/logout"`,
						`<div class="sidebar-foot"`,
					}
					prev := -1
					for _, m := range markers {
						idx := strings.Index(tail, m)
						if idx < 0 {
							t.Fatalf("sidebar tail missing %q", m)
						}
						if idx <= prev {
							t.Fatalf("sidebar tail out of order: %q at %d <= previous %d", m, idx, prev)
						}
						prev = idx
					}

					settingsLink := regexp.MustCompile(`<a href="/settings"[^>]*>`).FindString(tail)
					if settingsLink == "" {
						t.Fatal("missing Settings link in sidebar footer")
					}
					isCurrent := strings.Contains(settingsLink, `aria-current="page"`)
					if (p.path == "/settings") != isCurrent {
						t.Errorf("%s: Settings aria-current=\"page\" = %v, want %v (%s)", p.path, isCurrent, p.path == "/settings", settingsLink)
					}
				},
			})
		}
	}
}

func TestColumnFooterThemeRowAndCycleButton(t *testing.T) {
	app, _, tok, _ := newLoggedApp(t)
	bundle, err := i18n.New(nil)
	if err != nil {
		t.Fatal(err)
	}
	for _, lang := range []string{"en", "ta"} {
		tr := bundle.Translator(lang)
		cookie := ui.SessionCookieName + "=" + tok + "; lang=" + lang
		runLang(t, app, lang+" theme controls", langCall{
			method: http.MethodGet, url: "/ledger", status: http.StatusOK, cookie: cookie,
			check: func(t testing.TB, _ *http.Response, body string) {
				legend := esc(tr.T("settings.theme.legend"))
				autoLabel := esc(tr.T("settings.theme.auto"))
				lightLabel := esc(tr.T("settings.theme.light"))
				darkLabel := esc(tr.T("settings.theme.dark"))

				row := regexp.MustCompile(`(?s)<div [^>]*data-theme-control[^>]*>.*?</div>`).FindString(body)
				if row == "" {
					t.Fatal("missing [data-theme-control] row")
				}
				mustContain(t, row, `role="group"`, `aria-label="`+legend+`"`)

				buttons := regexp.MustCompile(`(?s)<button\b.*?</button>`).FindAllString(row, -1)
				if len(buttons) != 3 {
					t.Fatalf("theme row button count = %d, want 3", len(buttons))
				}
				want := []struct{ value, label string }{
					{"auto", autoLabel},
					{"light", lightLabel},
					{"dark", darkLabel},
				}
				for i, w := range want {
					b := buttons[i]
					mustContain(t, b,
						`data-theme-value="`+w.value+`"`,
						`aria-pressed="false"`,
						`title="`+w.label+`"`,
						`aria-label="`+w.label+`"`,
						`<svg class="icon"`,
					)
				}

				cycle := regexp.MustCompile(`(?s)<button[^>]*data-theme-cycle[^>]*>.*?</button>`).FindString(body)
				if cycle == "" {
					t.Fatal("missing [data-theme-cycle] button")
				}
				mustContain(t, cycle,
					`aria-label="`+legend+`: `+autoLabel+`"`,
					`title="`+legend+`: `+autoLabel+`"`,
					`data-label-auto="`+legend+`: `+autoLabel+`"`,
					`data-label-light="`+legend+`: `+lightLabel+`"`,
					`data-label-dark="`+legend+`: `+darkLabel+`"`,
				)
				if n := len(svgRE.FindAllString(cycle, -1)); n != 3 {
					t.Errorf("cycle button icon count = %d, want 3", n)
				}
			},
		})
	}
}

func TestColumnFooterAbsenceOfAccountPanelAndCleanTopBar(t *testing.T) {
	app, _, tok, _ := newLoggedApp(t)
	cookie := ui.SessionCookieName + "=" + tok + "; lang=en"
	for _, p := range shellPages {
		runLang(t, app, "absence "+p.path, langCall{
			method: http.MethodGet, url: p.path, status: http.StatusOK, cookie: cookie,
			check: func(t testing.TB, _ *http.Response, body string) {
				mustNotContain(t, body,
					"account-panel",
					"data-account-open",
					"data-account-close",
					"avatar-button",
					"noscript-account",
					"<noscript>",
				)
				header := regexp.MustCompile(`(?s)<header class="app-topbar">.*?</header>`).FindString(body)
				if header == "" {
					t.Fatal("missing .app-topbar")
				}
				buttons := regexp.MustCompile(`(?s)<button\b.*?</button>`).FindAllString(header, -1)
				if len(buttons) != 1 || !strings.Contains(buttons[0], `id="nav-toggle"`) {
					t.Errorf("top bar buttons = %v, want only #nav-toggle", buttons)
				}
			},
		})
	}
}

func TestColumnFooterSignOutFormAttributes(t *testing.T) {
	app, _, tok, _ := newLoggedApp(t)
	cookie := ui.SessionCookieName + "=" + tok + "; lang=en"
	runLang(t, app, "signout form", langCall{
		method: http.MethodGet, url: "/ledger", status: http.StatusOK, cookie: cookie,
		check: func(t testing.TB, _ *http.Response, body string) {
			form := regexp.MustCompile(`(?s)<form[^>]*class="account-signout"[^>]*>.*?</form>`).FindString(body)
			if form == "" {
				t.Fatal("missing .account-signout form")
			}
			mustContain(t, form, `method="post"`, `action="/logout"`, `<button type="submit"`)
		},
	})
}

func TestRetiredAccountStringsAbsentFromCatalogs(t *testing.T) {
	for _, lang := range []string{"en", "ta"} {
		raw, err := os.ReadFile("../i18n/messages/" + lang + ".json")
		if err != nil {
			t.Fatalf("read %s.json: %v", lang, err)
		}
		var m map[string]string
		if err := json.Unmarshal(raw, &m); err != nil {
			t.Fatalf("parse %s.json: %v", lang, err)
		}
		for _, retired := range []string{"account.open", "account.title"} {
			if _, exists := m[retired]; exists {
				t.Errorf("%s.json still contains retired key %q", lang, retired)
			}
		}
	}
}
