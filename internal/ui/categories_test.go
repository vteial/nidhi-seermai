package ui_test

import (
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"testing"

	"github.com/pocketbase/pocketbase/tests"
	"github.com/vteial/nidhi-seermai/internal/i18n"
	"github.com/vteial/nidhi-seermai/internal/ledger"
	"github.com/vteial/nidhi-seermai/internal/ui"
)

// attrEscape mirrors how html/template escapes text inside an attribute.
var attrEscape = strings.NewReplacer(`&`, `&amp;`, `'`, `&#39;`, `"`, `&#34;`, `<`, `&lt;`, `>`, `&gt;`, `+`, `&#43;`)

type catEnv struct {
	t      *testing.T
	app    *tests.TestApp
	svc    *ledger.Service
	acc    string
	user   string
	tok    string
	logs   *syncBuffer
	bundle *i18n.Bundle
}

func newCatEnv(t *testing.T) *catEnv {
	t.Helper()
	app, user, tok, logs := newLoggedApp(t)
	b, err := i18n.New(nil)
	if err != nil {
		t.Fatal(err)
	}
	return &catEnv{t: t, app: app, svc: ledger.New(app, ist(t)), acc: user.GetString("account"), user: user.Id, tok: tok, logs: logs, bundle: b}
}

func (c *catEnv) tr(lang string) *i18n.Translator { return c.bundle.Translator(lang) }

func (c *catEnv) cookie(lang string) string {
	return ui.SessionCookieName + "=" + c.tok + "; lang=" + lang
}

func (c *catEnv) call(lang, method, path string, form url.Values, htmx bool, status int, check func(t testing.TB, res *http.Response, body string)) {
	c.t.Helper()
	call := langCall{method: method, url: path, status: status, cookie: c.cookie(lang), form: form, check: check}
	if htmx {
		call.headers = map[string]string{"HX-Request": "true"}
	}
	runLang(c.t, c.app, lang+" "+method+" "+path, call)
}

func (c *catEnv) create(name string) ledger.Category {
	c.t.Helper()
	cat, err := c.svc.CreateCategory(c.t.Context(), c.acc, name)
	if err != nil {
		c.t.Fatal(err)
	}
	return cat
}

func (c *catEnv) byID(id string) ledger.Category {
	c.t.Helper()
	cats, err := c.svc.ListAllCategories(c.t.Context(), c.acc)
	if err != nil {
		c.t.Fatal(err)
	}
	for _, k := range cats {
		if k.ID == id {
			return k
		}
	}
	c.t.Fatalf("category %s not found", id)
	return ledger.Category{}
}

func mustContain(t testing.TB, body string, wants ...string) {
	t.Helper()
	for _, w := range wants {
		if !strings.Contains(body, w) {
			t.Errorf("body lacks %q", w)
		}
	}
}

func mustNotContain(t testing.TB, body string, nots ...string) {
	t.Helper()
	for _, n := range nots {
		if strings.Contains(body, n) {
			t.Errorf("body contains %q", n)
		}
	}
}

func esc(s string) string { return attrEscape.Replace(s) }

func TestCategoriesPageRendersEveryLabel(t *testing.T) {
	c := newCatEnv(t)
	hobby := c.create("Hobby")
	old, err := c.svc.CreateCategory(t.Context(), c.acc, "Old stuff")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := c.svc.ArchiveCategory(t.Context(), c.acc, old.ID); err != nil {
		t.Fatal(err)
	}
	for _, lang := range []string{"en", "ta"} {
		tr := c.tr(lang)
		c.call(lang, http.MethodGet, "/categories", nil, false, http.StatusOK, func(t testing.TB, _ *http.Response, body string) {
			for _, key := range []string{
				"categories.heading", "categories.hint", "categories.add_heading", "categories.name_label",
				"categories.add_button", "categories.list_heading", "categories.col_name", "categories.col_status",
				"categories.status_active", "categories.status_archived", "categories.edit", "categories.archive",
				"categories.unarchive", "nav.categories",
			} {
				mustContain(t, body, esc(tr.T(key)))
			}
			mustContain(t, body, esc(tr.T("categories.title")))
			mustContain(t, body, esc(tr.T("categories.protected_note", "name", "Other")))
			mustContain(t, body, `hx-confirm="`+esc(tr.T("categories.archive_confirm", "name", "Hobby"))+`"`)
			mustContain(t, body, `maxlength="40"`, `<label for="category-add-name">`, `aria-current="page"`, `<html lang="`+lang+`">`)
			if n := strings.Count(body, "<h1"); n != 1 {
				t.Errorf("h1 count = %d, want 1", n)
			}
			// Other: Edit (budget only) but no Archive control on its row.
			row := rowHTML(t, body, c.otherID())
			mustContain(t, row, "/rename")
			mustNotContain(t, row, "/archive", "/restore")
			mustContain(t, row, esc(tr.T("categories.protected_note", "name", "Other")))
			// Archived row: Restore only, with icon-restore before the label.
			arch := rowHTML(t, body, old.ID)
			mustContain(t, arch, "/restore", esc(tr.T("categories.status_archived")))
			mustNotContain(t, arch, "/rename", "/archive")
			mustContain(t, arch, esc(tr.T("categories.budget_archived_note")))
			if !iconThenLabel(arch, `<button type="submit"`, `</button>`, tr.T("categories.unarchive")) {
				t.Error("Restore: icon then label not found")
			}
			// Active row: Edit with an icon, Archive without one.
			act := rowHTML(t, body, hobby.ID)
			if !iconThenLabel(act, `<a`, `</a>`, tr.T("categories.edit")) {
				t.Error("Edit: icon then label not found")
			}
			if !strings.Contains(act, `class="secondary outline btn-compact">`+esc(tr.T("categories.archive"))+`</button>`) {
				t.Error("Archive button should hold only its text")
			}
			assertIconsDecorative(t, body)
			if lang == "ta" {
				assertLocalized(t, enKeys(t), body, true)
			}
		})
	}
	if out := c.logs.String(); strings.Contains(out, "missing i18n key") || strings.Contains(out, `"level":"WARN"`) || strings.Contains(out, `"level":"ERROR"`) {
		t.Errorf("warnings or errors logged:\n%s", out)
	}
}

func (c *catEnv) otherID() string {
	return getSeededCategoryID(c.t, c.app, c.acc, "Other")
}

func rowHTML(t testing.TB, body, id string) string {
	t.Helper()
	re := regexp.MustCompile(`(?s)<tr id="category-row-` + regexp.QuoteMeta(id) + `".*?</tr>`)
	m := re.FindString(body)
	if m == "" {
		t.Fatalf("row for %s not found", id)
	}
	return m
}

func TestCategoryAddHTMXAndPlain(t *testing.T) {
	c := newCatEnv(t)
	for _, lang := range []string{"en", "ta"} {
		tr := c.tr(lang)
		name := "Pets " + lang
		c.call(lang, http.MethodPost, "/categories", url.Values{"name": {"  " + name + "  "}}, true, http.StatusOK, func(t testing.TB, _ *http.Response, body string) {
			mustContain(t, body, `id="categories-list"`, name, `id="categories-status"`, `role="status"`, `hx-swap-oob="outerHTML"`,
				esc(tr.T("categories.added_status", "name", name)), `id="category-add-form"`)
			// Focus returns to the add field, which is empty again.
			if !regexp.MustCompile(`(?s)<input\s+id="category-add-name"[^>]*value=""[^>]*\sautofocus`).MatchString(body) {
				t.Errorf("add field should be empty with autofocus:\n%s", body)
			}
			mustNotContain(t, body, `aria-invalid`)
			if lang == "ta" {
				assertLocalized(t, enKeys(t), body, false)
			}
		})
	}
	// Plain request: 303 back to the page.
	c.call("en", http.MethodPost, "/categories", url.Values{"name": {"Plain add"}}, false, http.StatusSeeOther, func(t testing.TB, res *http.Response, _ string) {
		if loc := res.Header.Get("Location"); loc != "/categories" {
			t.Errorf("Location = %q", loc)
		}
	})
	cats, _ := c.svc.ListAllCategories(t.Context(), c.acc)
	found := 0
	for _, k := range cats {
		if k.Name == "Pets en" || k.Name == "Pets ta" || k.Name == "Plain add" {
			found++
		}
	}
	if found != 3 {
		t.Errorf("created %d of 3 categories", found)
	}
}

func TestCategoryAddErrorsShowBesideTheField(t *testing.T) {
	c := newCatEnv(t)
	for _, lang := range []string{"en", "ta"} {
		tr := c.tr(lang)
		for _, tc := range []struct {
			name, value, msg string
		}{
			{"empty", "   ", tr.T("error.category_name.required")},
			{"too long", strings.Repeat("x", 41), tr.T("error.category_name.too_long", "max", 40)},
			{"duplicate other capitals", "FOOD & DINING", tr.T("error.category_name.duplicate")},
			{"duplicate archived", "archived name", tr.T("error.category_name.duplicate")},
		} {
			if tc.name == "duplicate archived" && lang == "en" {
				k := c.create("Archived Name")
				if _, err := c.svc.ArchiveCategory(t.Context(), c.acc, k.ID); err != nil {
					t.Fatal(err)
				}
			}
			for _, htmx := range []bool{true, false} {
				c.call(lang, http.MethodPost, "/categories", url.Values{"name": {tc.value}}, htmx, http.StatusUnprocessableEntity, func(t testing.TB, _ *http.Response, body string) {
					mustContain(t, body, `aria-invalid="true"`, `aria-describedby="category-add-error"`,
						`<small id="category-add-error" class="field-error">`+esc(tc.msg)+`</small>`)
					mustContain(t, body, `value="`+esc(tc.value)+`"`)
					if !autofocusRe.MatchString(body) {
						t.Error("add field should keep autofocus after an error")
					}
					if lang == "ta" {
						assertLocalized(t, enKeys(t), body, !htmx)
					}
				})
			}
		}
	}
	cats, _ := c.svc.ListAllCategories(t.Context(), c.acc)
	for _, k := range cats {
		if strings.TrimSpace(k.Name) == "" || len(k.Name) > 40 {
			t.Errorf("bad category stored: %q", k.Name)
		}
	}
}

func TestCategoryRenameFlow(t *testing.T) {
	c := newCatEnv(t)
	for _, lang := range []string{"en", "ta"} {
		tr := c.tr(lang)
		k := c.create("Gift " + lang)
		// The inline form is a single row for htmx and a full page otherwise.
		c.call(lang, http.MethodGet, "/categories/"+k.ID+"/rename", nil, true, http.StatusOK, func(t testing.TB, _ *http.Response, body string) {
			mustContain(t, body, `<tr id="category-row-`+k.ID+`"`, `<label for="category-rename-`+k.ID+`">`+esc(tr.T("categories.rename_label", "name", k.Name))+`</label>`,
				`maxlength="40"`, `value="`+k.Name+`"`, esc(tr.T("form.save")), esc(tr.T("form.cancel")))
			if !autofocusRe.MatchString(body) {
				t.Error("rename field should take focus")
			}
			mustNotContain(t, body, "<html")
		})
		c.call(lang, http.MethodGet, "/categories/"+k.ID+"/rename", nil, false, http.StatusOK, func(t testing.TB, _ *http.Response, body string) {
			mustContain(t, body, "<html", `id="category-rename-`+k.ID+`"`)
		})
		// Errors stay beside the rename field and keep what was typed.
		c.call(lang, http.MethodPost, "/categories/"+k.ID, url.Values{"name": {"food & dining"}}, true, http.StatusUnprocessableEntity, func(t testing.TB, _ *http.Response, body string) {
			mustContain(t, body, `aria-invalid="true"`, `<small id="category-rename-error-`+k.ID+`" class="field-error">`+esc(tr.T("error.category_name.duplicate"))+`</small>`, `value="food &amp; dining"`)
			if lang == "ta" {
				assertLocalized(t, enKeys(t), body, false)
			}
		})
		c.call(lang, http.MethodPost, "/categories/"+k.ID, url.Values{"name": {""}}, true, http.StatusUnprocessableEntity, func(t testing.TB, _ *http.Response, body string) {
			mustContain(t, body, esc(tr.T("error.category_name.required")))
		})
		if got := c.byID(k.ID).Name; got != k.Name {
			t.Errorf("failed rename changed the name to %q", got)
		}
		// Success.
		newName := "Presents " + lang
		c.call(lang, http.MethodPost, "/categories/"+k.ID, url.Values{"name": {newName}}, true, http.StatusOK, func(t testing.TB, _ *http.Response, body string) {
			mustContain(t, body, esc(tr.T("categories.renamed_status", "old", k.Name, "new", newName)), `role="status"`, newName)
			mustNotContain(t, body, `aria-invalid`)
			if lang == "ta" {
				assertLocalized(t, enKeys(t), body, false)
			}
		})
		if got := c.byID(k.ID).Name; got != newName {
			t.Errorf("name = %q, want %q", got, newName)
		}
		c.call(lang, http.MethodPost, "/categories/"+k.ID, url.Values{"name": {"Plain " + lang}}, false, http.StatusSeeOther, func(t testing.TB, res *http.Response, _ string) {
			if res.Header.Get("Location") != "/categories" {
				t.Errorf("Location = %q", res.Header.Get("Location"))
			}
		})
	}
}

func TestCategoryArchiveAndRestore(t *testing.T) {
	c := newCatEnv(t)
	food := getSeededCategoryID(t, c.app, c.acc, "Food & Dining")
	for _, lang := range []string{"en", "ta"} {
		tr := c.tr(lang)
		k := c.create("Hobby " + lang)
		entry, err := c.svc.Create(t.Context(), c.acc, c.user, ledger.Input{Amount: "75", CategoryID: k.ID, OccurredOn: "2026-12-04", Note: "kept-" + lang})
		if err != nil {
			t.Fatal(err)
		}
		c.call(lang, http.MethodPost, "/categories/"+k.ID+"/archive", nil, true, http.StatusOK, func(t testing.TB, _ *http.Response, body string) {
			mustContain(t, body, esc(tr.T("categories.archived_status", "name", k.Name)), esc(tr.T("categories.status_archived")))
			row := rowHTML(t, body, k.ID)
			mustContain(t, row, "/restore")
			mustNotContain(t, row, "/archive", "/rename")
			if lang == "ta" {
				assertLocalized(t, enKeys(t), body, false)
			}
		})
		if !c.byID(k.ID).Archived {
			t.Fatal("not archived")
		}
		// Not offered on the Add form or the quick-add parser; the entry stays in the Ledger.
		c.call(lang, http.MethodGet, "/add", nil, false, http.StatusOK, func(t testing.TB, _ *http.Response, body string) {
			mustNotContain(t, body, k.ID)
			mustContain(t, body, food)
		})
		c.call(lang, http.MethodPost, "/parse", url.Values{"text": {"50 snack #hobby"}}, true, http.StatusOK, func(t testing.TB, _ *http.Response, body string) {
			mustNotContain(t, body, k.ID)
		})
		c.call(lang, http.MethodGet, "/ledger?month=2026-12", nil, false, http.StatusOK, func(t testing.TB, _ *http.Response, body string) {
			mustContain(t, body, k.Name, "kept-"+lang)
		})
		c.call(lang, http.MethodGet, "/expenses/"+entry.ID+"/edit", nil, true, http.StatusOK, func(t testing.TB, _ *http.Response, body string) {
			mustNotContain(t, body, `<option value="`+k.ID+`"`)
		})
		c.call(lang, http.MethodPost, "/categories/"+k.ID+"/restore", nil, true, http.StatusOK, func(t testing.TB, _ *http.Response, body string) {
			mustContain(t, body, esc(tr.T("categories.unarchived_status", "name", k.Name)))
			row := rowHTML(t, body, k.ID)
			mustContain(t, row, "/archive", "/rename", esc(tr.T("categories.status_active")))
			if lang == "ta" {
				assertLocalized(t, enKeys(t), body, false)
			}
		})
		if c.byID(k.ID).Archived {
			t.Fatal("still archived")
		}
		c.call(lang, http.MethodGet, "/add", nil, false, http.StatusOK, func(t testing.TB, _ *http.Response, body string) {
			mustContain(t, body, k.ID)
		})
		for _, action := range []string{"archive", "restore"} {
			c.call(lang, http.MethodPost, "/categories/"+k.ID+"/"+action, nil, false, http.StatusSeeOther, func(t testing.TB, res *http.Response, _ string) {
				if res.Header.Get("Location") != "/categories" {
					t.Errorf("%s Location = %q", action, res.Header.Get("Location"))
				}
			})
		}
	}
}

func TestOtherCategoryRefusesForcedRequests(t *testing.T) {
	c := newCatEnv(t)
	other := c.otherID()
	for _, lang := range []string{"en", "ta"} {
		tr := c.tr(lang)
		wantMsg := esc(tr.T("error.category.protected", "name", "Other"))
		c.call(lang, http.MethodPost, "/categories/"+other+"/archive", nil, true, http.StatusUnprocessableEntity, func(t testing.TB, _ *http.Response, body string) {
			mustContain(t, body, wantMsg, `role="status"`)
		})
		// A name sent for Other is ignored, never an error (CB-4).
		c.call(lang, http.MethodPost, "/categories/"+other, url.Values{"name": {"Misc"}}, true, http.StatusOK, func(t testing.TB, _ *http.Response, body string) {
			mustNotContain(t, body, wantMsg, "Misc")
		})
		c.call(lang, http.MethodPost, "/categories/"+other+"/archive", nil, false, http.StatusUnprocessableEntity, func(t testing.TB, _ *http.Response, body string) {
			mustContain(t, body, "<html", wantMsg)
		})
	}
	if k := c.byID(other); k.Name != "Other" || k.Archived {
		t.Errorf("Other changed: %+v", k)
	}
}

func TestCategoryRoutesAnswerNotFoundForOtherAccountsID(t *testing.T) {
	c := newCatEnv(t)
	accB, _ := createSecondAccountUser(t, c.app)
	catB, err := c.svc.CreateCategory(t.Context(), accB, "B only")
	if err != nil {
		t.Fatal(err)
	}
	for _, lang := range []string{"en", "ta"} {
		tr := c.tr(lang)
		for _, tc := range []struct {
			method, path string
			form         url.Values
		}{
			{http.MethodGet, "/categories/" + catB.ID + "/rename", nil},
			{http.MethodPost, "/categories/" + catB.ID, url.Values{"name": {"Hijack"}}},
			{http.MethodPost, "/categories/" + catB.ID, url.Values{"budget": {"500"}}},
			{http.MethodPost, "/categories/" + catB.ID + "/archive", nil},
			{http.MethodPost, "/categories/" + catB.ID + "/restore", nil},
			{http.MethodPost, "/categories/doesnotexist/archive", nil},
		} {
			for _, htmx := range []bool{true, false} {
				c.call(lang, tc.method, tc.path, tc.form, htmx, http.StatusNotFound, func(t testing.TB, _ *http.Response, body string) {
					mustContain(t, body, tr.T("error.category.not_found"))
					mustNotContain(t, body, "B only")
				})
			}
		}
	}
	// The page lists only this account's categories.
	c.call("en", http.MethodGet, "/categories", nil, false, http.StatusOK, func(t testing.TB, _ *http.Response, body string) {
		mustNotContain(t, body, "B only", catB.ID)
	})
	cats, _ := c.svc.ListAllCategories(t.Context(), accB)
	if len(cats) != 1 || cats[0].Name != "B only" || cats[0].Archived {
		t.Errorf("account B category changed: %+v", cats)
	}
}

func TestCategoryRoutesRefuseCrossSiteAndSignedOut(t *testing.T) {
	c := newCatEnv(t)
	k := c.create("Guarded")
	posts := []struct {
		path string
		form url.Values
	}{
		{"/categories", url.Values{"name": {"Evil"}}},
		{"/categories/" + k.ID, url.Values{"name": {"Evil"}}},
		{"/categories/" + k.ID + "/archive", nil},
		{"/categories/" + k.ID + "/restore", nil},
	}
	for _, p := range posts {
		form := p.form
		if form == nil {
			form = url.Values{}
		}
		runLang(t, c.app, "cross-site "+p.path, langCall{
			method: http.MethodPost, url: p.path, cookie: c.cookie("en"), form: form, status: http.StatusForbidden,
			headers: map[string]string{"Sec-Fetch-Site": "cross-site", "Origin": "https://evil.example"},
		})
		runLang(t, c.app, "signed out "+p.path, langCall{
			method: http.MethodPost, url: p.path, form: form, status: http.StatusSeeOther,
			check: func(t testing.TB, res *http.Response, _ string) {
				if loc := res.Header.Get("Location"); !strings.HasPrefix(loc, "/login") {
					t.Errorf("Location = %q, want /login", loc)
				}
			},
		})
		runLang(t, c.app, "signed out htmx "+p.path, langCall{
			method: http.MethodPost, url: p.path, form: form, status: http.StatusUnauthorized,
			headers: map[string]string{"HX-Request": "true"},
		})
	}
	for _, path := range []string{"/categories", "/categories/" + k.ID + "/rename"} {
		runLang(t, c.app, "signed out GET "+path, langCall{
			method: http.MethodGet, url: path, status: http.StatusSeeOther,
			check: func(t testing.TB, res *http.Response, _ string) {
				if loc := res.Header.Get("Location"); !strings.HasPrefix(loc, "/login") {
					t.Errorf("Location = %q, want /login", loc)
				}
			},
		})
	}
	if got := c.byID(k.ID); got.Name != "Guarded" || got.Archived {
		t.Errorf("refused requests changed the category: %+v", got)
	}
	cats, _ := c.svc.ListAllCategories(t.Context(), c.acc)
	for _, x := range cats {
		if x.Name == "Evil" {
			t.Error("refused request created a category")
		}
	}
}

func TestTamilCategoriesPageHasNoMissingKeys(t *testing.T) {
	c := newCatEnv(t)
	k := c.create("செல்லப்பிராணிகள்")
	for _, call := range []struct {
		method, path string
		form         url.Values
		htmx         bool
		status       int
		full         bool
	}{
		{http.MethodGet, "/categories", nil, false, 200, true},
		{http.MethodGet, "/categories/" + k.ID + "/rename", nil, true, 200, false},
		{http.MethodPost, "/categories", url.Values{"name": {""}}, true, 422, false},
		{http.MethodPost, "/categories", url.Values{"name": {"புதிய"}}, true, 200, false},
		{http.MethodPost, "/categories/" + k.ID, url.Values{"name": {"புதிய"}}, true, 422, false},
		{http.MethodPost, "/categories/" + k.ID + "/archive", nil, true, 200, false},
		{http.MethodPost, "/categories/" + k.ID + "/restore", nil, true, 200, false},
		{http.MethodGet, "/categories/nope/rename", nil, true, 404, false},
	} {
		c.call("ta", call.method, call.path, call.form, call.htmx, call.status, func(t testing.TB, _ *http.Response, body string) {
			assertLocalized(t, enKeys(t), body, call.full)
		})
	}
	if out := c.logs.String(); strings.Contains(out, "missing i18n key") || strings.Contains(out, "odd number") || strings.Contains(out, `"level":"WARN"`) || strings.Contains(out, `"level":"ERROR"`) {
		t.Errorf("warnings or errors logged:\n%s", out)
	}
}

func TestEnglishCategoriesPageHasNoTamil(t *testing.T) {
	c := newCatEnv(t)
	c.call("en", http.MethodGet, "/categories", nil, false, http.StatusOK, func(t testing.TB, _ *http.Response, body string) {
		if hasTamil(body) {
			t.Error("English page contains Tamil text")
		}
		mustContain(t, body, `<title>`+esc(c.tr("en").T("categories.title"))+`</title>`)
	})
}
