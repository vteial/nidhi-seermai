package ui_test

import (
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/vteial/nidhi-seermai/internal/i18n"
	"github.com/vteial/nidhi-seermai/internal/ledger"
	"github.com/vteial/nidhi-seermai/internal/ui"
)

// shellPages maps each signed-in page to the ActiveNav link it should mark and that link's group.
var shellPages = []struct{ path, href, group string }{
	{"/", "/", "overview"},
	{"/add", "/add", "money"},
	{"/ledger", "/ledger", "money"},
	{"/bills", "/bills", "money"},
	{"/summary", "/summary", "insights"},
	{"/categories", "/categories", "organise"},
	{"/tags", "/tags", "organise"},
	{"/data", "/data", "data"},
	{"/trash", "/trash", "data"},
	{"/settings", "/settings", ""},
}

func TestShellOnEverySignedInPageAndAbsentOnSignIn(t *testing.T) {
	app, _, tok, _ := newLoggedApp(t)
	bundle, err := i18n.New(nil)
	if err != nil {
		t.Fatal(err)
	}
	for _, lang := range []string{"en", "ta"} {
		tr := bundle.Translator(lang)
		cookie := ui.SessionCookieName + "=" + tok + "; lang=" + lang
		for _, p := range shellPages {
			runLang(t, app, lang+" "+p.path, langCall{
				method: http.MethodGet, url: p.path, status: http.StatusOK, cookie: cookie,
				check: func(t testing.TB, _ *http.Response, body string) {
					mustContain(t, body,
						`<a class="skip-link" href="#main">`+esc(tr.T("nav.skip"))+`</a>`,
						`<aside id="app-sidebar" class="app-sidebar">`,
						`<nav aria-label="`+esc(tr.T("nav.aria_label"))+`">`,
						`<div id="app-scrim" class="app-scrim" hidden></div>`,
						`<div id="app-content">`,
						`<header class="app-topbar">`,
						`<main id="main" class="app-main`,
						`id="nav-toggle"`, `aria-controls="app-sidebar"`, `aria-expanded="false"`,
						`<dialog id="account-panel"`,
						`aria-label="`+esc(tr.T("account.open"))+`"`,
						`<h2 id="account-panel-title">`+esc(tr.T("account.title"))+`</h2>`,
						`role="group" aria-label="`+esc(tr.T("nav.user"))+`"`,
						`<div id="receipt-dialog-host"></div>`, `<dialog id="confirm-dialog"`,
						`<form method="post" action="/logout"`,
						`data-theme-control`, `data-theme-value="auto"`, `data-theme-value="light"`, `data-theme-value="dark"`,
					)
					for _, key := range []string{
						"nav.group.overview", "nav.group.money", "nav.group.insights", "nav.group.organise", "nav.group.data",
						"nav.open", "nav.close", "nav.collapse", "nav.expand",
					} {
						mustContain(t, body, esc(tr.T(key)))
					}
					// The old header, the More menu and the header theme menu are gone.
					mustNotContain(t, body, "app-header", "nav-logout", "theme-menu", `class="dropdown`, esc(i18nMore(lang)))
					// The account panel and the confirm dialog stay outside #app-content.
					content := body[strings.Index(body, `<div id="app-content">`):]
					content = content[:strings.Index(content, `</main>`)]
					mustNotContain(t, content, `<dialog`, `id="receipt-dialog-host"`)
					// Landmarks.
					for tag, want := range map[string]int{"<aside": 1, "<header class=\"app-topbar\"": 1, "<main": 1, "<nav": 1} {
						if n := strings.Count(body, tag); n != want {
							t.Errorf("%s count = %d, want %d", tag, n, want)
						}
					}
					assertIconsDecorative(t, body)
				},
			})
		}
		runLang(t, app, lang+" /login", langCall{
			method: http.MethodGet, url: "/login", status: http.StatusOK, cookie: "lang=" + lang,
			check: func(t testing.TB, _ *http.Response, body string) {
				mustNotContain(t, body, "app-sidebar", "app-topbar", "app-content", "account-panel", `class="fab"`, "skip-link", "app-header", `id="nav-toggle"`)
				mustContain(t, body, `<main class="app-main">`)
			},
		})
	}
}

// i18nMore is the English or Tamil text of the retired "More" menu.
func i18nMore(lang string) string {
	if lang == "ta" {
		return "மேலும்"
	}
	return ">More<"
}

func TestShellMarksCurrentLinkAndOpenGroup(t *testing.T) {
	app, _, tok, _ := newLoggedApp(t)
	cookie := ui.SessionCookieName + "=" + tok + "; lang=en"
	for _, p := range shellPages {
		runLang(t, app, "current "+p.path, langCall{
			method: http.MethodGet, url: p.path, status: http.StatusOK, cookie: cookie,
			check: func(t testing.TB, _ *http.Response, body string) {
				if n := strings.Count(body, `aria-current="page"`); n != 1 {
					t.Errorf("aria-current count = %d, want 1", n)
				}
				if p.group == "" {
					// Settings lives in the account panel, not in a group.
					mustContain(t, body, `<a href="/settings" aria-current="page">`)
					return
				}
				mustContain(t, body, `<a href="`+p.href+`" aria-current="page" title=`)
				group := regexp.MustCompile(`(?s)<details class="nav-group" data-group="` + p.group + `" open>.*?</details>`).FindString(body)
				if !strings.Contains(group, `aria-current="page"`) {
					t.Errorf("group %q is not open or lacks the current link", p.group)
				}
				if n := strings.Count(body, `<details class="nav-group"`); n != 5 {
					t.Errorf("group count = %d, want 5", n)
				}
			},
		})
	}
}

func TestShellUserBlockNameAndEmail(t *testing.T) {
	app, user, tok, _ := newLoggedApp(t)
	cookie := ui.SessionCookieName + "=" + tok + "; lang=en"
	block := func(body string) string {
		return regexp.MustCompile(`(?s)<div class="user-block" role="group".*?</div>`).FindString(body)
	}
	runLang(t, app, "no name", langCall{
		method: http.MethodGet, url: "/add", status: http.StatusOK, cookie: cookie,
		check: func(t testing.TB, _ *http.Response, body string) {
			b := block(body)
			mustContain(t, b, `<span class="user-name">`+user.Email()+`</span>`, `aria-hidden="true">U</span>`)
			mustNotContain(t, b, "user-email")
		},
	})
	user.Set("name", "Agni Eialarasu")
	if err := app.Save(user); err != nil {
		t.Fatal(err)
	}
	runLang(t, app, "with name", langCall{
		method: http.MethodGet, url: "/add", status: http.StatusOK, cookie: cookie,
		check: func(t testing.TB, _ *http.Response, body string) {
			b := block(body)
			mustContain(t, b, `<span class="user-name">Agni Eialarasu</span>`, `<span class="user-email">`+user.Email()+`</span>`, `aria-hidden="true">AE</span>`)
			mustContain(t, body, `data-account-open`, `>AE</button>`)
		},
	})
}

func TestShellFloatingAddVisibility(t *testing.T) {
	app, user, tok, _ := newLoggedApp(t)
	acc := user.GetString("account")
	food := getSeededCategoryID(t, app, acc, "Food & Dining")
	entry, err := ledger.New(app, time.UTC).Create(t.Context(), acc, user.Id, ledger.Input{
		Amount: "250", CategoryID: food, OccurredOn: "2026-12-04", Note: "lunch",
	})
	if err != nil {
		t.Fatal(err)
	}
	cookie := ui.SessionCookieName + "=" + tok + "; lang=en"
	fab := `<a class="fab" href="/add" aria-label="Add">`
	for _, c := range []struct {
		url  string
		want bool
	}{
		{"/", true}, {"/ledger", true}, {"/bills", true}, {"/summary", true}, {"/categories", true},
		{"/tags", true}, {"/data", true}, {"/trash", true}, {"/settings", true},
		{"/add", false}, {"/expenses/" + entry.ID + "/edit", false},
	} {
		runLang(t, app, "fab "+c.url, langCall{
			method: http.MethodGet, url: c.url, status: http.StatusOK, cookie: cookie,
			check: func(t testing.TB, _ *http.Response, body string) {
				if got := strings.Contains(body, fab); got != c.want {
					t.Errorf("%s: floating Add present = %v, want %v", c.url, got, c.want)
				}
			},
		})
	}
	// A failed Add submit and a failed Edit submit re-render their pages: still no floating Add.
	for _, c := range []struct{ name, url string }{{"add", "/expenses"}, {"edit", "/expenses/" + entry.ID}} {
		runLang(t, app, "fab "+c.name+" error", langCall{
			method: http.MethodPost, url: c.url, status: http.StatusUnprocessableEntity, cookie: cookie,
			form: url.Values{"amount": {"not-a-number"}, "category_id": {food}, "occurred_on": {"2026-12-04"}},
			check: func(t testing.TB, _ *http.Response, body string) {
				mustContain(t, body, `<aside id="app-sidebar"`)
				mustNotContain(t, body, `class="fab"`)
			},
		})
	}
}

func TestShellWideAndFabCSSHooks(t *testing.T) {
	app, _, tok, _ := newLoggedApp(t)
	cookie := ui.SessionCookieName + "=" + tok + "; lang=en"
	for _, c := range []struct {
		url  string
		wide bool
	}{{"/ledger", true}, {"/summary", true}, {"/", false}, {"/add", false}, {"/bills", false}, {"/settings", false}} {
		runLang(t, app, "wide "+c.url, langCall{
			method: http.MethodGet, url: c.url, status: http.StatusOK, cookie: cookie,
			check: func(t testing.TB, _ *http.Response, body string) {
				if got := strings.Contains(body, `class="app-main app-main--wide"`); got != c.wide {
					t.Errorf("%s: wide = %v, want %v", c.url, got, c.wide)
				}
			},
		})
	}
}

func TestShellTamilStrings(t *testing.T) {
	app, _, tok, _ := newLoggedApp(t)
	cookie := ui.SessionCookieName + "=" + tok + "; lang=ta"
	runLang(t, app, "ta shell", langCall{
		method: http.MethodGet, url: "/ledger", status: http.StatusOK, cookie: cookie,
		check: func(t testing.TB, _ *http.Response, body string) {
			mustContain(t, body,
				"கண்ணோட்டம்", "பணம்", "புள்ளிவிவரங்கள்", "ஒழுங்கமைப்பு", "தரவு",
				`data-label-collapse="மெனுவைச் சுருக்கு"`, `data-label-expand="மெனுவை விரி"`,
				`data-label-open="மெனுவைத் திற"`, `data-label-close="மெனுவை மூடு"`,
				`>உள்ளடக்கத்திற்குச் செல்</a>`, `aria-label="உள்நுழைந்த பயனர்"`,
				`<h2 id="account-panel-title">கணக்கு</h2>`, `aria-label="கணக்கு மெனு"`,
				`<span class="topbar-title">பதிவுகள்</span>`,
			)
		},
	})
}
