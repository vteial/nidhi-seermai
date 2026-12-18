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
	{"/projects", "/projects", "organise"},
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
						`role="group" aria-label="`+esc(tr.T("nav.user"))+`"`,
						`<div class="sidebar-account">`,
						`<a href="/settings"`,
						`<div id="receipt-dialog-host"></div>`, `<dialog id="confirm-dialog"`,
						`<form method="post" action="/logout"`,
						`<div class="sidebar-foot"`, `<span class="app-version">`+ui.AppVersion+`</span>`,
						`data-theme-control`, `data-theme-value="auto"`, `data-theme-value="light"`, `data-theme-value="dark"`,
						`data-theme-cycle`,
					)
					for _, key := range []string{
						"nav.group.overview", "nav.group.money", "nav.group.insights", "nav.group.organise", "nav.group.data",
						"nav.open", "nav.close", "nav.collapse", "nav.expand",
					} {
						mustContain(t, body, esc(tr.T(key)))
					}
					// The old header, the More menu and the header theme menu are gone.
					mustNotContain(t, body, "app-header", "nav-logout", "theme-menu", `class="dropdown`, esc(i18nMore(lang)))
					// NS-051: no page footer and no "Signed in as" line on shell pages.
					mustNotContain(t, body, `<footer class="app-footer`, "Signed in as", esc(tr.T("footer.version", "version", ui.AppVersion)))
					// The receipt viewer host and the confirm dialog stay outside #app-content.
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
				mustNotContain(t, body, "app-sidebar", "app-topbar", "app-content", "sidebar-account", "account-panel", `class="fab"`, "skip-link", "app-header", `id="nav-toggle"`, "data-theme-control", "data-theme-cycle")
				mustContain(t, body, `<main class="app-main">`)
				// The sign-in page keeps its footer line, without a signed-in email.
				mustContain(t, body, `<footer class="app-footer muted">`, esc(tr.T("footer.version", "version", ui.AppVersion)))
				mustNotContain(t, body, "sidebar-foot", "Signed in as")
			},
		})
	}
}

func TestColumnFooterShowsVersionAndCommit(t *testing.T) {
	app, _, tok, _ := newLoggedApp(t)
	const full = "0123456789abcdef0123456789abcdef01234567"
	foot := func(body string) string {
		return regexp.MustCompile(`(?s)<div class="sidebar-foot".*?</div>`).FindString(body)
	}
	for _, lang := range []string{"en", "ta"} {
		cookie := ui.SessionCookieName + "=" + tok + "; lang=" + lang
		restore := ui.SetBuildCommitForTest(func() string { return full })
		runLang(t, app, lang+" with commit", langCall{
			method: http.MethodGet, url: "/ledger", status: http.StatusOK, cookie: cookie,
			check: func(t testing.TB, _ *http.Response, body string) {
				mustContain(t, foot(body),
					`title="`+ui.AppVersion+` · `+full+`"`,
					`<span class="app-version">`+ui.AppVersion+`</span> · <code class="app-commit" title="`+full+`">0123456</code>`)
			},
		})
		restore()
		restore = ui.SetBuildCommitForTest(func() string { return "" })
		runLang(t, app, lang+" without commit", langCall{
			method: http.MethodGet, url: "/ledger", status: http.StatusOK, cookie: cookie,
			check: func(t testing.TB, _ *http.Response, body string) {
				f := foot(body)
				mustContain(t, f, `<span class="app-version">`+ui.AppVersion+`</span>`, `title="`+ui.AppVersion+`"`)
				mustNotContain(t, f, "app-commit", "·")
			},
		})
		restore()
	}
}

// i18nMore is the English or Tamil text of the retired "More" menu.
func i18nMore(lang string) string {
	if lang == "ta" {
		return ">மேலும்<"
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
					// Settings lives in the column footer, not in a collapsible nav group.
					mustContain(t, body, `<a href="/settings" aria-current="page" title=`)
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
			mustNotContain(t, body, "data-account-open")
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
		{"/tags", true}, {"/projects", true}, {"/data", true}, {"/trash", true}, {"/settings", true},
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

func TestShellHasNoWideVariant(t *testing.T) {
	app, _, tok, _ := newLoggedApp(t)
	cookie := ui.SessionCookieName + "=" + tok + "; lang=en"
	for _, path := range []string{"/", "/ledger", "/summary", "/add", "/bills", "/settings"} {
		runLang(t, app, "width "+path, langCall{
			method: http.MethodGet, url: path, status: http.StatusOK, cookie: cookie,
			check: func(t testing.TB, _ *http.Response, body string) {
				mustContain(t, body, `<main id="main" class="app-main">`)
				mustNotContain(t, body, "app-main--wide")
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
				`title="`+bundleT(t, "ta", "nav.settings")+`"`,
				`aria-label="`+bundleT(t, "ta", "settings.theme.legend")+`"`,
				`title="`+bundleT(t, "ta", "nav.sign_out")+`"`,
				`<h1 class="topbar-title" title="`+bundleT(t, "ta", "ledger.heading")+`">`+bundleT(t, "ta", "ledger.heading")+`</h1>`,
			)
		},
	})
}

func bundleT(t testing.TB, lang, key string) string {
	t.Helper()
	bundle, err := i18n.New(nil)
	if err != nil {
		t.Fatal(err)
	}
	return esc(bundle.Translator(lang).T(key))
}

// TestShellOneH1InTopBar: every signed-in page has exactly one <h1>, inside the top bar <header>,
// and none in <main>; the sign-in page keeps its own <h1> in the body.
func TestShellOneH1InTopBar(t *testing.T) {
	app, _, tok, _ := newLoggedApp(t)
	for _, lang := range []string{"en", "ta"} {
		cookie := ui.SessionCookieName + "=" + tok + "; lang=" + lang
		for _, p := range shellPages {
			runLang(t, app, lang+" h1 "+p.path, langCall{
				method: http.MethodGet, url: p.path, status: http.StatusOK, cookie: cookie,
				check: func(t testing.TB, _ *http.Response, body string) {
					if n := strings.Count(body, "<h1"); n != 1 {
						t.Fatalf("h1 count = %d, want 1", n)
					}
					header := regexp.MustCompile(`(?s)<header class="app-topbar">.*?</header>`).FindString(body)
					m := regexp.MustCompile(`(?s)<h1 class="topbar-title" title="([^"]+)">([^<]+)</h1>`).FindStringSubmatch(header)
					if m == nil || m[1] != m[2] {
						t.Fatalf("top bar h1 missing or title differs from its text: %q", m)
					}
					mainHTML := body[strings.Index(body, "<main"):strings.Index(body, "</main>")]
					mustNotContain(t, mainHTML, "<h1")
				},
			})
		}
	}
	runLang(t, app, "login h1", langCall{
		method: http.MethodGet, url: "/login", status: http.StatusOK,
		check: func(t testing.TB, _ *http.Response, body string) {
			mainHTML := body[strings.Index(body, "<main"):strings.Index(body, "</main>")]
			if strings.Count(body, "<h1") != 1 || !strings.Contains(mainHTML, "<h1>") {
				t.Errorf("sign-in page must hold exactly one <h1> in <main>")
			}
		},
	})
}

func TestShellColumnFooterThemeControlsAndSignOut(t *testing.T) {
	app, _, tok, _ := newLoggedApp(t)
	bundle, err := i18n.New(nil)
	if err != nil {
		t.Fatal(err)
	}
	tr := bundle.Translator("en")
	cookie := ui.SessionCookieName + "=" + tok + "; lang=en"
	runLang(t, app, "column footer", langCall{
		method: http.MethodGet, url: "/ledger", status: http.StatusOK, cookie: cookie,
		check: func(t testing.TB, _ *http.Response, body string) {
			mustNotContain(t, body, "<noscript>")
			foot := regexp.MustCompile(`(?s)<div class="sidebar-account">.*?<div class="sidebar-foot".*?</div>`).FindString(body)
			if foot == "" {
				t.Fatal("missing .sidebar-account / .sidebar-foot block")
			}
			mustContain(t, foot,
				`<a href="/settings" title="Settings">`, `<span class="nav-label">Settings</span>`,
				`<form method="post" action="/logout" class="account-signout">`,
				`<button type="submit" title="Sign out">`, `<span class="nav-label">Sign out</span>`,
			)
			if !strings.Contains(body[:strings.Index(body, `<div class="sidebar-account">`)], "</nav>") {
				t.Error("column footer block must come after </nav>")
			}
			// Theme row buttons carry only an icon (no visible text label) and have title + aria-label.
			for _, c := range []struct{ value, key string }{
				{"auto", "settings.theme.auto"},
				{"light", "settings.theme.light"},
				{"dark", "settings.theme.dark"},
			} {
				label := esc(tr.T(c.key))
				re := regexp.MustCompile(`(?s)<button type="button" class="theme-choice" data-theme-value="` + c.value + `" aria-pressed="false" title="` + regexp.QuoteMeta(label) + `" aria-label="` + regexp.QuoteMeta(label) + `"><svg class="icon"[^>]*>.*?</svg></button>`)
				if !re.MatchString(foot) {
					t.Errorf("theme button %s missing expected attributes or icon-only SVG", c.value)
				}
			}
		},
	})
}
