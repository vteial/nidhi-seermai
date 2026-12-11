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

var svgRE = regexp.MustCompile(`(?s)<svg\b[^>]*>.*?</svg>`)

// iconThenLabel reports whether body holds `<tag ...>` + icon svg + label + `</closing>`.
func iconThenLabel(body, openTagStart, closing, label string) bool {
	re := regexp.MustCompile(`(?s)` + regexp.QuoteMeta(openTagStart) + `[^>]*>\s*<svg class="icon"[^>]*>.*?</svg>` + regexp.QuoteMeta(label) + regexp.QuoteMeta(closing))
	return re.MatchString(body)
}

func assertIconsDecorative(t testing.TB, body string) {
	t.Helper()
	svgs := svgRE.FindAllString(body, -1)
	for _, s := range svgs {
		if !strings.Contains(s, `aria-hidden="true"`) {
			t.Errorf("rendered svg lacks aria-hidden: %.80s", s)
		}
		if !strings.Contains(s, `focusable="false"`) {
			t.Errorf("rendered svg lacks focusable=false: %.80s", s)
		}
		if strings.Contains(s, "<title") {
			t.Errorf("rendered svg has <title>: %.80s", s)
		}
	}
}

func TestIconsBesideLabelsEnglishAndTamil(t *testing.T) {
	app, user, tok, logs := newLoggedApp(t)
	acc := user.GetString("account")
	food := getSeededCategoryID(t, app, acc, "Food & Dining")
	entry, err := ledger.New(app, time.UTC).Create(t.Context(), acc, user.Id, ledger.Input{
		Amount: "250", CategoryID: food, OccurredOn: "2026-12-04", Note: "lunch",
	})
	if err != nil {
		t.Fatal(err)
	}
	bundle, err := i18n.New(nil)
	if err != nil {
		t.Fatal(err)
	}

	for _, lang := range []string{"en", "ta"} {
		tr := bundle.Translator(lang)
		cookie := ui.SessionCookieName + "=" + tok + "; lang=" + lang

		t.Run(lang+" nav", func(t *testing.T) {
			runLang(t, app, lang+" nav", langCall{
				method: http.MethodGet, url: "/ledger?month=2026-12", status: http.StatusOK, cookie: cookie,
				check: func(t testing.TB, _ *http.Response, body string) {
					for _, c := range []struct{ href, key string }{
						{"/", "nav.dashboard"}, {"/add", "nav.add"}, {"/ledger", "nav.ledger"},
					} {
						if !iconThenLabel(body, `<a href="`+c.href+`"`, `</a>`, tr.T(c.key)) {
							t.Errorf("nav link %s: icon then %q not found", c.href, tr.T(c.key))
						}
					}
					if !strings.Contains(body, `aria-label="`+tr.T("settings.theme.legend")+`"><svg class="icon"`) {
						t.Errorf("header theme button: aria-label then icon not found")
					}
					if !iconThenLabel(body, `<summary`, `</summary>`, tr.T("nav.more")) {
						t.Errorf("More: icon then %q not found", tr.T("nav.more"))
					}
					// More items: icon then label, each icon distinct.
					for _, c := range []struct{ open, closing, key, icon string }{
						{`<a href="/summary"`, `</a>`, "nav.summary", "icon-summary"},
						{`<a href="/bills"`, `</a>`, "nav.bills", "icon-bills"},
						{`<a href="/settings"`, `</a>`, "nav.settings", "icon-settings"},
						{`<a href="/categories"`, `</a>`, "nav.categories", "icon-categories"},
						{`<a href="/tags"`, `</a>`, "nav.tags", "icon-tags"},
						{`<a href="/data"`, `</a>`, "nav.data", "icon-data"},
						{`<a href="/trash"`, `</a>`, "nav.trash", "icon-delete"},
						{`<button type="submit" class="nav-logout-btn"`, `</button>`, "nav.sign_out", "icon-signout"},
					} {
						if !iconThenLabel(body, c.open, c.closing, tr.T(c.key)) {
							t.Errorf("More item %s: icon then %q not found", c.open, tr.T(c.key))
						}
					}
					navHTML := regexp.MustCompile(`(?s)<nav\b.*?</nav>`).FindString(body)
					if n := len(svgRE.FindAllString(navHTML, -1)); n != 13 {
						t.Errorf("nav should hold 13 icons (4 top row, 8 More items, 1 theme button), got %d", n)
					}
					assertIconsDecorative(t, body)
				},
			})
		})

		t.Run(lang+" row actions", func(t *testing.T) {
			runLang(t, app, lang+" row", langCall{
				method: http.MethodGet, url: "/expenses/" + entry.ID, status: http.StatusOK, cookie: cookie,
				headers: map[string]string{"HX-Request": "true"},
				check: func(t testing.TB, _ *http.Response, body string) {
					if !iconThenLabel(body, `<a`, `</a>`, tr.T("expense.edit")) {
						t.Errorf("Edit: icon then %q not found", tr.T("expense.edit"))
					}
					if !iconThenLabel(body, `<button`, `</button>`, tr.T("expense.delete")) {
						t.Errorf("Delete: icon then %q not found", tr.T("expense.delete"))
					}
					for _, s := range svgRE.FindAllString(body, -1) {
						if strings.Contains(s, "aria-label") {
							t.Error("decorative row icons must not gain an aria-label")
						}
					}
					if len(svgRE.FindAllString(body, -1)) != 2 {
						t.Errorf("row should hold exactly 2 icons (Edit, Delete)")
					}
					assertIconsDecorative(t, body)
				},
			})
		})

		t.Run(lang+" add form and settings", func(t *testing.T) {
			runLang(t, app, lang+" add", langCall{
				method: http.MethodGet, url: "/add", status: http.StatusOK, cookie: cookie,
				check: func(t testing.TB, _ *http.Response, body string) {
					if !iconThenLabel(body, `<button type="submit"`, `</button>`, tr.T("form.save")) {
						t.Errorf("Save: icon then %q not found", tr.T("form.save"))
					}
					if !iconThenLabel(body, `<a href="/add" role="button"`, `</a>`, tr.T("form.clear")) {
						t.Errorf("Clear: icon then %q not found", tr.T("form.clear"))
					}
					assertIconsDecorative(t, body)
				},
			})
			runLang(t, app, lang+" settings", langCall{
				method: http.MethodGet, url: "/settings", status: http.StatusOK, cookie: cookie,
				check: func(t testing.TB, _ *http.Response, body string) {
					if !iconThenLabel(body, `<a href="/settings/backup.zip"`, `</a>`, tr.T("settings.backup.download")) {
						t.Errorf("Download backup: icon then label not found")
					}
					if strings.Contains(body, `name="theme"`) || strings.Contains(body, "<fieldset data-theme-control") {
						t.Errorf("Settings still has the theme control; it lives in the header")
					}
					assertIconsDecorative(t, body)
				},
			})
			runLang(t, app, lang+" data", langCall{
				method: http.MethodGet, url: "/data", status: http.StatusOK, cookie: cookie,
				check: func(t testing.TB, _ *http.Response, body string) {
					if !iconThenLabel(body, `<a href="/export.csv?month=all"`, `</a>`, tr.T("data.export.all")) {
						t.Errorf("Export: icon then label not found")
					}
					if !iconThenLabel(body, `<button type="submit"`, `</button>`, tr.T("data.import.preview_button")) {
						t.Errorf("Import: icon then label not found")
					}
					assertIconsDecorative(t, body)
				},
			})
		})

		t.Run(lang+" undo and restore", func(t *testing.T) {
			e2, err := ledger.New(app, time.UTC).Create(t.Context(), acc, user.Id, ledger.Input{
				Amount: "10", CategoryID: food, OccurredOn: "2026-12-03",
			})
			if err != nil {
				t.Fatal(err)
			}
			runLang(t, app, lang+" delete", langCall{
				method: http.MethodDelete, url: "/expenses/" + e2.ID, status: http.StatusOK, cookie: cookie,
				headers: map[string]string{"HX-Request": "true"},
				check: func(t testing.TB, _ *http.Response, body string) {
					if !iconThenLabel(body, `<button type="submit"`, `</button>`, tr.T("expense.undo")) {
						t.Errorf("Undo: icon then %q not found", tr.T("expense.undo"))
					}
					assertIconsDecorative(t, body)
				},
			})
			runLang(t, app, lang+" trash", langCall{
				method: http.MethodGet, url: "/trash", status: http.StatusOK, cookie: cookie,
				check: func(t testing.TB, _ *http.Response, body string) {
					if !iconThenLabel(body, `<button type="submit"`, `</button>`, tr.T("trash.restore")) {
						t.Errorf("Restore: icon then %q not found", tr.T("trash.restore"))
					}
					assertIconsDecorative(t, body)
				},
			})
			// Put the entry back so later sub-tests are unaffected.
			runLang(t, app, lang+" restore", langCall{
				method: http.MethodPost, url: "/expenses/" + e2.ID + "/restore", status: http.StatusSeeOther, cookie: cookie,
				form: url.Values{},
			})
		})
	}

	if out := logs.String(); strings.Contains(out, "missing i18n key") || strings.Contains(out, `"level":"WARN"`) || strings.Contains(out, `"level":"ERROR"`) {
		t.Errorf("warnings or errors logged:\n%s", out)
	}
}
