package ui_test

import (
	"context"
	"net/http"
	"net/url"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/pocketbase/pocketbase/core"
	"github.com/pocketbase/pocketbase/tests"
	"github.com/vteial/nidhi-seermai/internal/bills"
	"github.com/vteial/nidhi-seermai/internal/i18n"
	"github.com/vteial/nidhi-seermai/internal/ledger"
	"github.com/vteial/nidhi-seermai/internal/ui"
)

type tagEnv struct {
	t      *testing.T
	app    *tests.TestApp
	svc    *ledger.Service
	acc    string
	user   string
	tok    string
	logs   *syncBuffer
	bundle *i18n.Bundle
}

func newTagEnv(t *testing.T) *tagEnv {
	t.Helper()
	app, user, tok, logs := newLoggedApp(t)
	b, err := i18n.New(nil)
	if err != nil {
		t.Fatal(err)
	}
	return &tagEnv{
		t:      t,
		app:    app,
		svc:    ledger.New(app, ist(t)),
		acc:    user.GetString("account"),
		user:   user.Id,
		tok:    tok,
		logs:   logs,
		bundle: b,
	}
}

func (e *tagEnv) tr(lang string) *i18n.Translator { return e.bundle.Translator(lang) }

func (e *tagEnv) cookie(lang string) string {
	return ui.SessionCookieName + "=" + e.tok + "; lang=" + lang
}

func (e *tagEnv) call(lang, method, path string, form url.Values, htmx bool, status int, check func(t testing.TB, res *http.Response, body string)) {
	e.t.Helper()
	call := langCall{method: method, url: path, status: status, cookie: e.cookie(lang), form: form, check: check}
	if htmx {
		call.headers = map[string]string{"HX-Request": "true"}
	}
	runLang(e.t, e.app, lang+" "+method+" "+path, call)
}

func (e *tagEnv) createTag(name string) ledger.Tag {
	e.t.Helper()
	tag, err := e.svc.CreateTag(e.t.Context(), e.acc, name)
	if err != nil {
		e.t.Fatal(err)
	}
	return tag
}

func (e *tagEnv) byID(id string) (ledger.TagCount, bool) {
	e.t.Helper()
	tc, err := e.svc.GetTag(e.t.Context(), e.acc, id)
	if err != nil {
		return ledger.TagCount{}, false
	}
	return tc, true
}

func (e *tagEnv) foodID() string {
	return getSeededCategoryID(e.t, e.app, e.acc, "Food & Dining")
}

func tagRowHTML(t testing.TB, body, id string) string {
	t.Helper()
	re := regexp.MustCompile(`(?s)<tr id="tag-row-` + regexp.QuoteMeta(id) + `".*?</tr>`)
	m := re.FindString(body)
	if m == "" {
		t.Fatalf("tag row for %s not found in:\n%s", id, body)
	}
	return m
}

func TestTagsPageRendersLabelsEmptyAndUsageCounts(t *testing.T) {
	e := newTagEnv(t)

	// Empty state first.
	for _, lang := range []string{"en", "ta"} {
		tr := e.tr(lang)
		e.call(lang, http.MethodGet, "/tags", nil, false, http.StatusOK, func(t testing.TB, _ *http.Response, body string) {
			mustContain(t, body,
				"<title>"+esc(tr.T("tags.title"))+"</title>",
				esc(tr.T("tags.heading")),
				esc(tr.T("tags.hint")),
				esc(tr.T("tags.add_heading")),
				esc(tr.T("tags.name_label")),
				esc(tr.T("tags.add_button")),
				esc(tr.T("tags.list_heading")),
				esc(tr.T("tags.empty")),
				`aria-current="page"`,
				`<html lang="`+lang+`">`,
			)
			mustNotContain(t, body, `<table class="tags-table">`)
			if n := strings.Count(body, "<h1"); n != 1 {
				t.Errorf("h1 count = %d, want 1", n)
			}
			mainHTML := body[strings.Index(body, "<main"):]
			if strings.Contains(mainHTML, "<svg") {
				// Only Add button's icon-add should appear in main, never icon-tags.
				if strings.Contains(mainHTML, "M13.172 2a2") {
					t.Error("icon-tags should appear only in More nav, not inside <main>")
				}
			}
			if lang == "en" && hasTamil(body) {
				t.Error("English /tags page contains Tamil text")
			}
			if lang == "ta" {
				assertLocalized(t, enKeys(t), body, true)
			}
		})
	}

	// Create tags with 0, 2 active, and 1 trashed entry to verify non-deleted counts.
	food := e.foodID()
	unused := e.createTag("Unused")
	trip := e.createTag("Trip")
	_, err := e.svc.Create(t.Context(), e.acc, e.user, ledger.Input{
		Amount: "120", CategoryID: food, OccurredOn: "2026-12-04", Note: "bus", Tags: []string{"Trip"},
	})
	if err != nil {
		t.Fatal(err)
	}
	_, err = e.svc.Create(t.Context(), e.acc, e.user, ledger.Input{
		Amount: "240", CategoryID: food, OccurredOn: "2026-12-05", Note: "lunch", Tags: []string{"Trip"},
	})
	if err != nil {
		t.Fatal(err)
	}
	trashed, err := e.svc.Create(t.Context(), e.acc, e.user, ledger.Input{
		Amount: "300", CategoryID: food, OccurredOn: "2026-12-06", Note: "trashed", Tags: []string{"Trip"},
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := e.svc.SoftDelete(t.Context(), e.acc, trashed.ID); err != nil {
		t.Fatal(err)
	}

	for _, lang := range []string{"en", "ta"} {
		tr := e.tr(lang)
		e.call(lang, http.MethodGet, "/tags", nil, false, http.StatusOK, func(t testing.TB, _ *http.Response, body string) {
			mustContain(t, body,
				esc(tr.T("tags.col_name")),
				esc(tr.T("tags.col_count")),
			)
			mustNotContain(t, body, esc(tr.T("tags.empty")))

			tripRow := tagRowHTML(t, body, trip.ID)
			mustContain(t, tripRow,
				`<td class="tag-name">Trip</td>`,
				`<td class="tag-count">2</td>`,
				`hx-confirm="`+esc(tr.T("tags.delete_confirm", "name", "Trip", "n", 2))+`"`,
			)
			renameLink := extractTagBySubstr(t, tripRow, "<a", "</a>", `href="/tags/`+trip.ID+`/rename"`)
			assertAriaLabelAndVisibleText(t, renameLink, "<a", "</a>", true, tr.T("tags.rename_aria", "name", "Trip"), tr.T("tags.rename"))

			deleteBtn := extractFormSubmitButton(t, tripRow, "/tags/"+trip.ID+"/delete")
			assertAriaLabelAndVisibleText(t, deleteBtn, "<button", "</button>", true, tr.T("tags.delete_aria", "name", "Trip"), tr.T("tags.delete"))

			unusedRow := tagRowHTML(t, body, unused.ID)
			mustContain(t, unusedRow,
				`<td class="tag-name">Unused</td>`,
				`<td class="tag-count">0</td>`,
			)
			if strings.Contains(unusedRow, "hx-confirm") {
				t.Errorf("tag with 0 expenses must not ask for confirmation:\n%s", unusedRow)
			}

			assertIconsDecorative(t, body)
			if lang == "ta" {
				assertLocalized(t, enKeys(t), body, true)
			}
		})
	}

	if out := e.logs.String(); strings.Contains(out, "missing i18n key") || strings.Contains(out, "odd number") || strings.Contains(out, `"level":"WARN"`) || strings.Contains(out, `"level":"ERROR"`) {
		t.Errorf("warnings or errors logged:\n%s", out)
	}
}

func TestTagAddHTMXAndPlain(t *testing.T) {
	e := newTagEnv(t)
	for _, lang := range []string{"en", "ta"} {
		tr := e.tr(lang)
		name := "Project " + lang
		e.call(lang, http.MethodPost, "/tags", url.Values{"name": {"  " + name + "  "}}, true, http.StatusOK, func(t testing.TB, _ *http.Response, body string) {
			mustContain(t, body,
				`id="tags-list"`,
				name,
				`id="tags-status"`,
				`role="status"`,
				`hx-swap-oob="outerHTML"`,
				esc(tr.T("tags.added_status", "name", name)),
				`id="tag-add-form"`,
			)
			if !regexp.MustCompile(`(?s)<input\s+id="tag-add-name"[^>]*value=""[^>]*\sautofocus`).MatchString(body) {
				t.Errorf("add field should be empty with autofocus:\n%s", body)
			}
			mustNotContain(t, body, `aria-invalid`)
			if lang == "ta" {
				assertLocalized(t, enKeys(t), body, false)
			}
		})
	}

	e.call("en", http.MethodPost, "/tags", url.Values{"name": {"Plain tag"}}, false, http.StatusSeeOther, func(t testing.TB, res *http.Response, _ string) {
		if loc := res.Header.Get("Location"); loc != "/tags" {
			t.Errorf("Location = %q, want /tags", loc)
		}
	})

	all, err := e.svc.ListTags(t.Context(), e.acc)
	if err != nil {
		t.Fatal(err)
	}
	if len(all) != 3 {
		t.Errorf("got %d tags, want 3: %+v", len(all), all)
	}
}

func TestTagAddErrorsShowBesideField(t *testing.T) {
	e := newTagEnv(t)
	e.createTag("Office")
	for _, lang := range []string{"en", "ta"} {
		tr := e.tr(lang)
		for _, tc := range []struct {
			name, value, msg string
		}{
			{"empty", "   ", tr.T("error.tag.required")},
			{"too long", strings.Repeat("x", 31), tr.T("error.tag.too_long", "max", ledger.MaxTagNameLength)},
			{"comma", "a, b", tr.T("error.tag.invalid_char")},
			{"semicolon", "a;b", tr.T("error.tag.invalid_char")},
			{"duplicate case-insensitive", "OFFICE", tr.T("error.tag.duplicate")},
		} {
			for _, htmx := range []bool{true, false} {
				e.call(lang, http.MethodPost, "/tags", url.Values{"name": {tc.value}}, htmx, http.StatusUnprocessableEntity, func(t testing.TB, _ *http.Response, body string) {
					mustContain(t, body,
						`aria-invalid="true"`,
						`aria-describedby="tag-add-error"`,
						`<small id="tag-add-error" class="field-error">`+esc(tc.msg)+`</small>`,
						`value="`+esc(tc.value)+`"`,
					)
					if !autofocusRe.MatchString(body) {
						t.Error("add field should keep autofocus after error")
					}
					if lang == "ta" {
						assertLocalized(t, enKeys(t), body, !htmx)
					}
				})
			}
		}
	}

	all, _ := e.svc.ListTags(t.Context(), e.acc)
	if len(all) != 1 {
		t.Errorf("bad tag created: %+v", all)
	}
}

func TestTagRenameFlow(t *testing.T) {
	e := newTagEnv(t)
	e.createTag("Office")
	food := e.foodID()

	for _, lang := range []string{"en", "ta"} {
		tr := e.tr(lang)
		tag := e.createTag("Trip " + lang)
		entry, err := e.svc.Create(t.Context(), e.acc, e.user, ledger.Input{
			Amount: "50", CategoryID: food, OccurredOn: "2026-12-04", Note: "cab-" + lang, Tags: []string{tag.Name},
		})
		if err != nil {
			t.Fatal(err)
		}

		// GET /tags/{id}/rename (HTMX single row vs non-HTMX full page).
		e.call(lang, http.MethodGet, "/tags/"+tag.ID+"/rename", nil, true, http.StatusOK, func(t testing.TB, _ *http.Response, body string) {
			mustContain(t, body,
				`<tr id="tag-row-`+tag.ID+`"`,
				`<label for="tag-rename-`+tag.ID+`">`+esc(tr.T("tags.rename_label", "name", tag.Name))+`</label>`,
				`value="`+esc(tag.Name)+`"`,
				esc(tr.T("form.save")),
				esc(tr.T("form.cancel")),
			)
			if !autofocusRe.MatchString(body) {
				t.Error("rename field should take focus")
			}
			mustNotContain(t, body, "<html")
		})
		e.call(lang, http.MethodGet, "/tags/"+tag.ID+"/rename", nil, false, http.StatusOK, func(t testing.TB, _ *http.Response, body string) {
			mustContain(t, body, "<html", `id="tag-rename-`+tag.ID+`"`)
		})

		// Validation errors (duplicate, required, too long, invalid char) keep typed value.
		for _, tc := range []struct {
			val, msg string
		}{
			{"office", tr.T("error.tag.duplicate")},
			{"", tr.T("error.tag.required")},
			{strings.Repeat("z", 31), tr.T("error.tag.too_long", "max", ledger.MaxTagNameLength)},
			{"bad;tag", tr.T("error.tag.invalid_char")},
		} {
			e.call(lang, http.MethodPost, "/tags/"+tag.ID, url.Values{"name": {tc.val}}, true, http.StatusUnprocessableEntity, func(t testing.TB, _ *http.Response, body string) {
				mustContain(t, body,
					`aria-invalid="true"`,
					`<small id="tag-rename-error-`+tag.ID+`" class="field-error">`+esc(tc.msg)+`</small>`,
					`value="`+esc(tc.val)+`"`,
				)
				if lang == "ta" {
					assertLocalized(t, enKeys(t), body, false)
				}
			})
		}
		if got, ok := e.byID(tag.ID); !ok || got.Name != tag.Name {
			t.Errorf("failed rename changed tag: %+v", got)
		}

		// Valid HTMX rename succeeds and updates linked entry on Ledger.
		newName := "Travel " + lang
		e.call(lang, http.MethodPost, "/tags/"+tag.ID, url.Values{"name": {newName}}, true, http.StatusOK, func(t testing.TB, _ *http.Response, body string) {
			mustContain(t, body,
				esc(tr.T("tags.renamed_status", "old", tag.Name, "new", newName)),
				`role="status"`,
				newName,
			)
			mustNotContain(t, body, `aria-invalid`)
			if lang == "ta" {
				assertLocalized(t, enKeys(t), body, false)
			}
		})
		e.call(lang, http.MethodGet, "/ledger?month=2026-12", nil, false, http.StatusOK, func(t testing.TB, _ *http.Response, body string) {
			row := extractExpenseRowHTML(t, body, entry.ID)
			mustContain(t, row, `<li class="tag-chip">`+esc(newName)+`</li>`)
			mustNotContain(t, row, `<li class="tag-chip">`+esc(tag.Name)+`</li>`)
		})

		// Non-HTMX rename redirects 303 to /tags.
		plainName := "Journey " + lang
		e.call(lang, http.MethodPost, "/tags/"+tag.ID, url.Values{"name": {plainName}}, false, http.StatusSeeOther, func(t testing.TB, res *http.Response, _ string) {
			if res.Header.Get("Location") != "/tags" {
				t.Errorf("Location = %q, want /tags", res.Header.Get("Location"))
			}
		})
		if got, ok := e.byID(tag.ID); !ok || got.Name != plainName {
			t.Errorf("plain rename name = %q, want %q", got.Name, plainName)
		}
	}
}

func TestTagDeleteFlowAndNoUndo(t *testing.T) {
	e := newTagEnv(t)
	food := e.foodID()

	for _, lang := range []string{"en", "ta"} {
		tr := e.tr(lang)
		tag := e.createTag("Reimburse-" + lang)
		activeEntry, err := e.svc.Create(t.Context(), e.acc, e.user, ledger.Input{
			Amount: "150", CategoryID: food, OccurredOn: "2026-12-04", Note: "active-" + lang, Tags: []string{tag.Name},
		})
		if err != nil {
			t.Fatal(err)
		}
		trashedEntry, err := e.svc.Create(t.Context(), e.acc, e.user, ledger.Input{
			Amount: "200", CategoryID: food, OccurredOn: "2026-12-05", Note: "trash-" + lang, Tags: []string{tag.Name},
		})
		if err != nil {
			t.Fatal(err)
		}
		if _, err := e.svc.SoftDelete(t.Context(), e.acc, trashedEntry.ID); err != nil {
			t.Fatal(err)
		}

		// Delete confirmation states count of non-deleted entries (1, not 2).
		e.call(lang, http.MethodGet, "/tags", nil, false, http.StatusOK, func(t testing.TB, _ *http.Response, body string) {
			mustContain(t, body, `hx-confirm="`+esc(tr.T("tags.delete_confirm", "name", tag.Name, "n", 1))+`"`)
		})

		// Delete via HTMX: removes tag, shows status, NO Undo button (decision 37), empty list if none remain.
		e.call(lang, http.MethodPost, "/tags/"+tag.ID+"/delete", url.Values{}, true, http.StatusOK, func(t testing.TB, _ *http.Response, body string) {
			mustContain(t, body,
				esc(tr.T("tags.deleted_status", "name", tag.Name)),
				`role="status"`,
				esc(tr.T("tags.empty")),
			)
			mustNotContain(t, body,
				`<tr id="tag-row-`+tag.ID+`"`,
				"/restore",
				esc(tr.T("expense.undo")),
			)
			if lang == "ta" {
				assertLocalized(t, enKeys(t), body, false)
			}
		})

		// Active entry remains intact without the deleted tag.
		gotActive, err := e.svc.Get(t.Context(), e.acc, activeEntry.ID)
		if err != nil {
			t.Fatalf("active entry deleted unexpectedly: %v", err)
		}
		if len(gotActive.Tags) != 0 {
			t.Errorf("active entry still has tags: %+v", gotActive.Tags)
		}

		// Restoring trashed entry never brings back deleted tag (TG-5).
		restored, err := e.svc.Restore(t.Context(), e.acc, trashedEntry.ID)
		if err != nil {
			t.Fatal(err)
		}
		if len(restored.Tags) != 0 {
			t.Errorf("restored entry brought back deleted tag: %+v", restored.Tags)
		}
	}

	// Non-HTMX POST /tags/{id}/delete redirects 303 to /tags.
	plainTag := e.createTag("PlainDelete")
	e.call("en", http.MethodPost, "/tags/"+plainTag.ID+"/delete", url.Values{}, false, http.StatusSeeOther, func(t testing.TB, res *http.Response, _ string) {
		if loc := res.Header.Get("Location"); loc != "/tags" {
			t.Errorf("Location = %q, want /tags", loc)
		}
	})
	if _, ok := e.byID(plainTag.ID); ok {
		t.Error("plain delete did not delete tag")
	}
}

func TestTagRoutesAccountIsolationTG9(t *testing.T) {
	e := newTagEnv(t)
	accB, _ := createSecondAccountUser(t, e.app)
	tagB, err := e.svc.CreateTag(t.Context(), accB, "SecretBTag")
	if err != nil {
		t.Fatal(err)
	}
	e.createTag("MineA")

	for _, lang := range []string{"en", "ta"} {
		tr := e.tr(lang)
		for _, tc := range []struct {
			method, path string
			form         url.Values
		}{
			{http.MethodGet, "/tags/" + tagB.ID + "/rename", nil},
			{http.MethodPost, "/tags/" + tagB.ID, url.Values{"name": {"Hijacked"}}},
			{http.MethodPost, "/tags/" + tagB.ID + "/delete", url.Values{}},
			{http.MethodGet, "/tags/doesnotexist/rename", nil},
			{http.MethodPost, "/tags/doesnotexist", url.Values{"name": {"Nope"}}},
			{http.MethodPost, "/tags/doesnotexist/delete", url.Values{}},
		} {
			for _, htmx := range []bool{true, false} {
				e.call(lang, tc.method, tc.path, tc.form, htmx, http.StatusNotFound, func(t testing.TB, _ *http.Response, body string) {
					mustContain(t, body, tr.T("expense.not_found"))
					mustNotContain(t, body, "SecretBTag", tagB.ID)
				})
			}
		}
	}

	// Account A's /tags and Add <datalist> never expose Account B's tags.
	e.call("en", http.MethodGet, "/tags", nil, false, http.StatusOK, func(t testing.TB, _ *http.Response, body string) {
		mustContain(t, body, "MineA")
		mustNotContain(t, body, "SecretBTag", tagB.ID)
	})
	e.call("en", http.MethodGet, "/add", nil, false, http.StatusOK, func(t testing.TB, _ *http.Response, body string) {
		mustContain(t, body, `<option value="MineA">`)
		mustNotContain(t, body, "SecretBTag")
	})

	// Account B's tag remains untouched.
	gotB, err := e.svc.GetTag(t.Context(), accB, tagB.ID)
	if err != nil || gotB.Name != "SecretBTag" {
		t.Errorf("account B tag changed: %+v, err=%v", gotB, err)
	}
}

func TestTagRoutesRefuseCrossSiteAndSignedOut(t *testing.T) {
	e := newTagEnv(t)
	tag := e.createTag("Guarded")

	posts := []struct {
		path string
		form url.Values
	}{
		{"/tags", url.Values{"name": {"Evil"}}},
		{"/tags/" + tag.ID, url.Values{"name": {"Evil"}}},
		{"/tags/" + tag.ID + "/delete", url.Values{}},
	}
	for _, p := range posts {
		runLang(t, e.app, "cross-site "+p.path, langCall{
			method: http.MethodPost, url: p.path, cookie: e.cookie("en"), form: p.form, status: http.StatusForbidden,
			headers: map[string]string{"Sec-Fetch-Site": "cross-site", "Origin": "https://evil.example"},
		})
		runLang(t, e.app, "signed out "+p.path, langCall{
			method: http.MethodPost, url: p.path, form: p.form, status: http.StatusSeeOther,
			check: func(t testing.TB, res *http.Response, _ string) {
				if loc := res.Header.Get("Location"); !strings.HasPrefix(loc, "/login") {
					t.Errorf("Location = %q, want /login", loc)
				}
			},
		})
		runLang(t, e.app, "signed out htmx "+p.path, langCall{
			method: http.MethodPost, url: p.path, form: p.form, status: http.StatusUnauthorized,
			headers: map[string]string{"HX-Request": "true"},
		})
	}

	for _, path := range []string{"/tags", "/tags/" + tag.ID + "/rename"} {
		runLang(t, e.app, "signed out GET "+path, langCall{
			method: http.MethodGet, url: path, status: http.StatusSeeOther,
			check: func(t testing.TB, res *http.Response, _ string) {
				if loc := res.Header.Get("Location"); !strings.HasPrefix(loc, "/login") {
					t.Errorf("Location = %q, want /login", loc)
				}
			},
		})
	}

	if got, ok := e.byID(tag.ID); !ok || got.Name != "Guarded" {
		t.Errorf("refused request modified tag: %+v, ok=%v", got, ok)
	}
	all, _ := e.svc.ListTags(t.Context(), e.acc)
	for _, tc := range all {
		if tc.Name == "Evil" {
			t.Error("refused request created Evil tag")
		}
	}
}

func TestExpenseAddAndEditTagsRoundTripAndErrors(t *testing.T) {
	e := newTagEnv(t)
	food := e.foodID()
	e.createTag("Existing")

	for _, lang := range []string{"en", "ta"} {
		tr := e.tr(lang)

		// GET /add shows Tags label, hint, placeholder, and datalist labelled form.tags_suggestions.
		e.call(lang, http.MethodGet, "/add", nil, false, http.StatusOK, func(t testing.TB, _ *http.Response, body string) {
			mustContain(t, body,
				`<label for="tags">`+esc(tr.T("form.tags_label"))+`</label>`,
				`list="tags-suggestions"`,
				`placeholder="`+esc(tr.T("form.tags_placeholder"))+`"`,
				`<datalist id="tags-suggestions" aria-label="`+esc(tr.T("form.tags_suggestions"))+`">`,
				`<option value="Existing"></option>`,
				`<small id="tags-hint" class="field-hint">`+esc(tr.T("form.tags_hint"))+`</small>`,
			)
			if lang == "ta" {
				assertLocalized(t, enKeys(t), body, true)
			}
		})

		// Validation errors on Add: >5 tags, >30 chars, invalid char ';', and non-tag error keeping typed raw tags.
		errCases := []struct {
			name, amount, tagsRaw, wantErr string
		}{
			{"too many", "100", "t1, t2, t3, t4, t5, t6", tr.T("error.tag.too_many", "max", ledger.MaxTagsPerEntry)},
			{"too long", "100", "ok, " + strings.Repeat("a", 31), tr.T("error.tag.too_long", "max", ledger.MaxTagNameLength)},
			{"semicolon", "100", "a;b", tr.T("error.tag.invalid_char")},
			{"amount invalid preserves raw tags", "not-a-num", "  alpha , , beta  ", ""},
		}
		for _, tc := range errCases {
			form := url.Values{
				"amount":      {tc.amount},
				"category_id": {food},
				"occurred_on": {"2026-12-04"},
				"note":        {"err-case-" + tc.name},
				"tags":        {tc.tagsRaw},
			}
			for _, htmx := range []bool{true, false} {
				e.call(lang, http.MethodPost, "/expenses", form, htmx, http.StatusUnprocessableEntity, func(t testing.TB, _ *http.Response, body string) {
					mustContain(t, body, `value="`+esc(tc.tagsRaw)+`"`)
					if tc.wantErr != "" {
						mustContain(t, body,
							`aria-invalid="true"`,
							`<small id="tags-error" class="field-error">`+esc(tc.wantErr)+`</small>`,
						)
					}
					if lang == "ta" {
						assertLocalized(t, enKeys(t), body, !htmx)
					}
				})
			}
		}
	}

	// Ensure none of the failed submissions wrote tags or entries.
	if res, err := e.svc.List(t.Context(), e.acc, ledger.ListFilter{Month: "2026-12"}, "", 25); err != nil || len(res.Entries) != 0 {
		t.Fatalf("failed submits created entries: %+v, err=%v", res.Entries, err)
	}

	// Successful Add via HTMX with commas, extra whitespace, empties, and case-duplicate collapses and creates on the fly.
	e.call("en", http.MethodPost, "/expenses", url.Values{
		"amount":      {"320"},
		"category_id": {food},
		"occurred_on": {"2026-12-07"},
		"note":        {"team lunch"},
		"tags":        {"  ProjectX , , existing , projectx ,  Trip2026  "},
	}, true, http.StatusOK, func(t testing.TB, _ *http.Response, body string) {
		// Newly created tags appear immediately in refreshed datalist and chips appear in Recent.
		mustContain(t, body,
			`<option value="Existing"></option>`,
			`<option value="ProjectX"></option>`,
			`<option value="Trip2026"></option>`,
			`<li class="tag-chip">Existing</li>`,
			`<li class="tag-chip">ProjectX</li>`,
			`<li class="tag-chip">Trip2026</li>`,
			`aria-label="`+esc(e.tr("en").T("expense.tags_aria", "names", "Existing, ProjectX, Trip2026"))+`"`,
		)
	})

	// Non-HTMX Add with tags redirects 303 /add and creates tag.
	e.call("en", http.MethodPost, "/expenses", url.Values{
		"amount":      {"95"},
		"category_id": {food},
		"occurred_on": {"2026-12-06"},
		"note":        {"coffee"},
		"tags":        {"PlainFlow"},
	}, false, http.StatusSeeOther, func(t testing.TB, res *http.Response, _ string) {
		if res.Header.Get("Location") != "/add" {
			t.Errorf("Location = %q, want /add", res.Header.Get("Location"))
		}
	})

	list, err := e.svc.List(t.Context(), e.acc, ledger.ListFilter{Month: "2026-12"}, "", 25)
	if err != nil || len(list.Entries) != 2 {
		t.Fatalf("expected 2 entries, got %d (err=%v)", len(list.Entries), err)
	}
	target := list.Entries[0] // team lunch (2026-12-07)

	// GET Edit (both HTMX row and full page) pre-fills Tags field with comma-separated names and datalist.
	for _, htmx := range []bool{true, false} {
		e.call("en", http.MethodGet, "/expenses/"+target.ID+"/edit", nil, htmx, http.StatusOK, func(t testing.TB, _ *http.Response, body string) {
			mustContain(t, body,
				`id="edit-tags-`+target.ID+`"`,
				`value="Existing, ProjectX, Trip2026"`,
				`<datalist id="edit-tags-suggestions-`+target.ID+`" aria-label="`+esc(e.tr("en").T("form.tags_suggestions"))+`">`,
				`<option value="PlainFlow"></option>`,
			)
		})
	}

	// Edit validation failure preserves typed raw tags and leaves stored tags unchanged.
	e.call("ta", http.MethodPut, "/expenses/"+target.ID, url.Values{
		"amount":      {"320"},
		"category_id": {food},
		"occurred_on": {"2026-12-07"},
		"note":        {"team lunch"},
		"tags":        {"one, two, three, four, five, six"},
	}, true, http.StatusUnprocessableEntity, func(t testing.TB, _ *http.Response, body string) {
		wantErr := e.tr("ta").T("error.tag.too_many", "max", ledger.MaxTagsPerEntry)
		mustContain(t, body,
			`value="one, two, three, four, five, six"`,
			`<small id="edit-tags-error-`+target.ID+`" class="field-error">`+esc(wantErr)+`</small>`,
		)
		assertLocalized(t, enKeys(t), body, false)
	})

	// Edit update replaces tags (creates unknown tag UpdatedTag).
	e.call("en", http.MethodPut, "/expenses/"+target.ID, url.Values{
		"amount":      {"320"},
		"category_id": {food},
		"occurred_on": {"2026-12-07"},
		"note":        {"team lunch"},
		"tags":        {"UpdatedTag, Existing"},
	}, true, http.StatusOK, func(t testing.TB, _ *http.Response, body string) {
		mustContain(t, body,
			`<li class="tag-chip">Existing</li>`,
			`<li class="tag-chip">UpdatedTag</li>`,
		)
		mustNotContain(t, body, `<li class="tag-chip">ProjectX</li>`)
	})

	// Edit clearing tags removes all chips (no markup).
	e.call("en", http.MethodPost, "/expenses/"+target.ID, url.Values{
		"amount":      {"320"},
		"category_id": {food},
		"occurred_on": {"2026-12-07"},
		"note":        {"team lunch"},
		"tags":        {""},
	}, false, http.StatusSeeOther, nil)
	got, err := e.svc.Get(t.Context(), e.acc, target.ID)
	if err != nil || len(got.Tags) != 0 {
		t.Errorf("expected cleared tags, got %+v (err=%v)", got.Tags, err)
	}
}

func TestTagChipsOnAllFourListsAndTrashKeepsTags(t *testing.T) {
	e := newTagEnv(t)
	food := e.foodID()

	activeTagged, err := e.svc.Create(context.Background(), e.acc, e.user, ledger.Input{
		Amount: "450", CategoryID: food, OccurredOn: "2026-12-05", Note: "tagged-active", Tags: []string{"Trip", "Office"},
	})
	if err != nil {
		t.Fatal(err)
	}
	activePlain, err := e.svc.Create(context.Background(), e.acc, e.user, ledger.Input{
		Amount: "80", CategoryID: food, OccurredOn: "2026-12-04", Note: "plain-active",
	})
	if err != nil {
		t.Fatal(err)
	}
	trashedTagged, err := e.svc.Create(context.Background(), e.acc, e.user, ledger.Input{
		Amount: "600", CategoryID: food, OccurredOn: "2026-12-03", Note: "tagged-trash", Tags: []string{"Reimburse", "Trip"},
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := e.svc.SoftDelete(context.Background(), e.acc, trashedTagged.ID); err != nil {
		t.Fatal(err)
	}
	trashedPlain, err := e.svc.Create(context.Background(), e.acc, e.user, ledger.Input{
		Amount: "40", CategoryID: food, OccurredOn: "2026-12-02", Note: "plain-trash",
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := e.svc.SoftDelete(context.Background(), e.acc, trashedPlain.ID); err != nil {
		t.Fatal(err)
	}

	// Sorted alphabetically: Office, Trip (active); Reimburse, Trip (trashed).
	activeChipGroup := func(tr *i18n.Translator) string {
		return `<ul class="tag-chips" role="list" aria-label="` + esc(tr.T("expense.tags_aria", "names", "Office, Trip")) + `">`
	}
	trashChipGroup := func(tr *i18n.Translator) string {
		return `<ul class="tag-chips" role="list" aria-label="` + esc(tr.T("expense.tags_aria", "names", "Reimburse, Trip")) + `">`
	}

	for _, lang := range []string{"en", "ta"} {
		tr := e.tr(lang)

		// 1. Ledger rows.
		e.call(lang, http.MethodGet, "/ledger?month=2026-12", nil, false, http.StatusOK, func(t testing.TB, _ *http.Response, body string) {
			rTagged := extractExpenseRowHTML(t, body, activeTagged.ID)
			mustContain(t, rTagged, activeChipGroup(tr), `<li class="tag-chip">Office</li>`, `<li class="tag-chip">Trip</li>`)
			rPlain := extractExpenseRowHTML(t, body, activePlain.ID)
			mustNotContain(t, rPlain, "tag-chips", "tag-chip")
			if lang == "ta" {
				assertLocalized(t, enKeys(t), body, true)
			}
		})

		// 2. Add page Recent list.
		e.call(lang, http.MethodGet, "/add", nil, false, http.StatusOK, func(t testing.TB, _ *http.Response, body string) {
			recentHTML := body[strings.Index(body, `id="recent-list"`):]
			rTagged := extractExpenseRowHTML(t, recentHTML, activeTagged.ID)
			mustContain(t, rTagged, activeChipGroup(tr), `<li class="tag-chip">Office</li>`, `<li class="tag-chip">Trip</li>`)
			rPlain := extractExpenseRowHTML(t, recentHTML, activePlain.ID)
			mustNotContain(t, rPlain, "tag-chips", "tag-chip")
		})

		// 3. Dashboard Recent card.
		e.call(lang, http.MethodGet, "/", nil, false, http.StatusOK, func(t testing.TB, _ *http.Response, body string) {
			_, cards := dashCards(body)
			recentCard := cards["dashboard-recent-heading"]
			mustContain(t, recentCard, activeChipGroup(tr), `<li class="tag-chip">Office</li>`, `<li class="tag-chip">Trip</li>`)
			// Recent is ordered by last added or edited, so find the plain-active article by
			// its note instead of by position and confirm no chip markup inside it.
			articles := regexp.MustCompile(`(?s)<article class="expense-row">.*?</article>`).FindAllString(recentCard, -1)
			if len(articles) != 2 {
				t.Fatalf("dashboard recent articles = %d, want 2", len(articles))
			}
			plainIdx := slices.IndexFunc(articles, func(a string) bool { return strings.Contains(a, "plain-active") })
			if plainIdx < 0 {
				t.Fatalf("dashboard recent has no plain-active article")
			}
			mustNotContain(t, articles[plainIdx], "tag-chips", "tag-chip")
			if lang == "ta" {
				assertLocalized(t, enKeys(t), body, true)
			}
		})

		// 4. Trash rows (trashed entry keeps tags).
		e.call(lang, http.MethodGet, "/trash", nil, false, http.StatusOK, func(t testing.TB, _ *http.Response, body string) {
			rTrashedTagged := extractTrashRowHTML(t, body, trashedTagged.ID)
			mustContain(t, rTrashedTagged, trashChipGroup(tr), `<li class="tag-chip">Reimburse</li>`, `<li class="tag-chip">Trip</li>`)
			rTrashedPlain := extractTrashRowHTML(t, body, trashedPlain.ID)
			mustNotContain(t, rTrashedPlain, "tag-chips", "tag-chip")
			if lang == "ta" {
				assertLocalized(t, enKeys(t), body, true)
			}
		})
	}

	// Verify /tags count is 1 for Office and 1 for Trip (trashed entry excluded) and 0 for Reimburse.
	e.call("en", http.MethodGet, "/tags", nil, false, http.StatusOK, func(t testing.TB, _ *http.Response, body string) {
		tagsList, _ := e.svc.ListTags(t.Context(), e.acc)
		for _, tc := range tagsList {
			wantCount := 0
			if tc.Name == "Office" || tc.Name == "Trip" {
				wantCount = 1
			}
			row := tagRowHTML(t, body, tc.ID)
			mustContain(t, row, `<td class="tag-count">`+strconv.Itoa(wantCount)+`</td>`)
		}
	})

	if out := e.logs.String(); strings.Contains(out, "missing i18n key") || strings.Contains(out, "odd number") || strings.Contains(out, `"level":"WARN"`) || strings.Contains(out, `"level":"ERROR"`) {
		t.Errorf("warnings or errors logged:\n%s", out)
	}
}

func TestTagsPageDeleteConfirmationForExpensesAndBills(t *testing.T) {
	for _, lang := range []string{"en", "ta"} {
		t.Run(lang, func(t *testing.T) {
			e := newTagEnv(t)
			tr := e.tr(lang)
			food := e.foodID()
			now := time.Date(2026, time.December, 10, 10, 0, 0, 0, ist(t))
			bsvc := bills.New(e.app, ist(t), func() time.Time { return now })

			expOnly := e.createTag("ExpensesOnly")
			billsOnly := e.createTag("BillsOnly")
			both := e.createTag("Both")
			noneTag := e.createTag("None")
			extra := e.createTag("Extra")

			addEntry := func(note string, tagNames ...string) ledger.Entry {
				en, err := e.svc.Create(t.Context(), e.acc, e.user, ledger.Input{
					Amount: "100", CategoryID: food, OccurredOn: "2026-12-05", Note: note, Tags: tagNames,
				})
				if err != nil {
					t.Fatal(err)
				}
				return en
			}
			addEntry("e1", expOnly.Name, both.Name)
			addEntry("e2", expOnly.Name, both.Name)
			addEntry("e3", both.Name)
			trashed := addEntry("trashed", expOnly.Name)
			if _, err := e.svc.SoftDelete(t.Context(), e.acc, trashed.ID); err != nil {
				t.Fatal(err)
			}

			addBill := func(name string, active, deleted bool, tagIDs ...string) {
				b, err := bsvc.Create(t.Context(), e.acc, bills.Input{
					Name: name, Amount: "500", CategoryID: food, Cycle: bills.CycleMonthly, DueDate: "2026-12-20", TagIDs: tagIDs,
				})
				if err != nil {
					t.Fatal(err)
				}
				if !active {
					if _, err := bsvc.SetActive(t.Context(), e.acc, b.ID, false); err != nil {
						t.Fatal(err)
					}
				}
				if deleted {
					if _, err := bsvc.SoftDelete(t.Context(), e.acc, b.ID); err != nil {
						t.Fatal(err)
					}
				}
			}
			addBill("b1", true, false, billsOnly.ID, both.ID)
			addBill("b2-paused", false, false, billsOnly.ID, both.ID)
			addBill("b3-deleted", true, true, billsOnly.ID)

			assertConfirmations := func(t testing.TB, body string) {
				t.Helper()
				expRow := tagRowHTML(t, body, expOnly.ID)
				mustContain(t, expRow,
					`<td class="tag-count">2</td>`,
					`hx-confirm="`+esc(tr.T("tags.delete_confirm", "name", expOnly.Name, "n", 2))+`"`,
				)

				billRow := tagRowHTML(t, body, billsOnly.ID)
				mustContain(t, billRow,
					`<td class="tag-count">0</td>`,
					`hx-confirm="`+esc(tr.T("tags.delete_confirm_bills", "name", billsOnly.Name, "b", 2))+`"`,
				)

				bothRow := tagRowHTML(t, body, both.ID)
				mustContain(t, bothRow,
					`<td class="tag-count">3</td>`,
					`hx-confirm="`+esc(tr.T("tags.delete_confirm_both", "name", both.Name, "n", 3, "b", 2))+`"`,
				)

				noneRow := tagRowHTML(t, body, noneTag.ID)
				mustContain(t, noneRow, `<td class="tag-count">0</td>`)
				if strings.Contains(noneRow, "hx-confirm") {
					t.Errorf("tag with 0 expenses and 0 bills must not have hx-confirm:\n%s", noneRow)
				}
			}

			e.call(lang, http.MethodGet, "/tags", nil, false, http.StatusOK, func(t testing.TB, _ *http.Response, body string) {
				assertConfirmations(t, body)
				if lang == "ta" {
					assertLocalized(t, enKeys(t), body, true)
				}
			})

			// HTMX rename rebuilds rows via tagRows and keeps the three-way confirmations.
			e.call(lang, http.MethodPost, "/tags/"+extra.ID, url.Values{"name": {"ExtraRenamed"}}, true, http.StatusOK, func(t testing.TB, _ *http.Response, body string) {
				assertConfirmations(t, body)
				if lang == "ta" {
					assertLocalized(t, enKeys(t), body, false)
				}
			})

			// HTMX delete rebuilds rows via tagRows and keeps the three-way confirmations.
			e.call(lang, http.MethodPost, "/tags/"+extra.ID+"/delete", url.Values{}, true, http.StatusOK, func(t testing.TB, _ *http.Response, body string) {
				assertConfirmations(t, body)
				mustNotContain(t, body, `<tr id="tag-row-`+extra.ID+`"`)
				if lang == "ta" {
					assertLocalized(t, enKeys(t), body, false)
				}
			})

			if out := e.logs.String(); strings.Contains(out, "missing i18n key") || strings.Contains(out, "odd number") || strings.Contains(out, `"level":"WARN"`) || strings.Contains(out, `"level":"ERROR"`) {
				t.Errorf("warnings or errors logged:\n%s", out)
			}
		})
	}
}

func TestTagsPageBillCountAccountIsolation(t *testing.T) {
	e := newSecEnv(t)
	b, err := i18n.New(nil)
	if err != nil {
		t.Fatal(err)
	}
	tr := b.Translator("en")

	// Account B creates a tag with the same name as A's expense-only tag (secTag2)
	// and attaches it to a bill of B, plus a bill record carrying A's tag2A ID.
	tagB2, err := e.led.CreateTag(t.Context(), e.accB, secTag2)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := e.bil.Create(t.Context(), e.accB, bills.Input{
		Name: "ZZSEC-B-SameNameBill", Amount: "100", CategoryID: e.catB, Cycle: bills.CycleMonthly, DueDate: "2026-12-20",
		TagIDs: []string{tagB2.ID},
	}); err != nil {
		t.Fatal(err)
	}
	billsCol, err := e.app.FindCollectionByNameOrId("recurring_bills")
	if err != nil {
		t.Fatal(err)
	}
	foreignRefBill := core.NewRecord(billsCol)
	foreignRefBill.Set("account", e.accB)
	foreignRefBill.Set("name", "ZZSEC-B-ForeignRef")
	foreignRefBill.Set("amount_minor", 100)
	foreignRefBill.Set("category", e.catB)
	foreignRefBill.Set("cycle", "monthly")
	foreignRefBill.Set("due_date", "2026-12-20 00:00:00.000Z")
	foreignRefBill.Set("anchor_day", 20)
	foreignRefBill.Set("active", true)
	foreignRefBill.Set("tags", []string{e.tag2A})
	if err := e.app.Save(foreignRefBill); err != nil {
		t.Fatal(err)
	}

	// Account A's /tags: secTag1 has 2 entries (entryA + payEntryA) and 1 bill (billA);
	// secTag2 has 1 entry and 0 bills (unaffected by Account B's bills).
	resA := e.do("A", http.MethodGet, "/tags", nil, nil)
	if resA.status != http.StatusOK {
		t.Fatalf("GET /tags as A = %d", resA.status)
	}
	row1A := tagRowHTML(t, resA.body, e.tag1A)
	mustContain(t, row1A,
		`<td class="tag-count">2</td>`,
		`hx-confirm="`+esc(tr.T("tags.delete_confirm_both", "name", secTag1, "n", 2, "b", 1))+`"`,
	)
	row2A := tagRowHTML(t, resA.body, e.tag2A)
	mustContain(t, row2A,
		`<td class="tag-count">1</td>`,
		`hx-confirm="`+esc(tr.T("tags.delete_confirm", "name", secTag2, "n", 1))+`"`,
	)

	// Account B's /tags: tagB has 1 entry + 1 bill; tagB2 has 0 entries + 1 bill.
	resB := e.do("B", http.MethodGet, "/tags", nil, nil)
	if resB.status != http.StatusOK {
		t.Fatalf("GET /tags as B = %d", resB.status)
	}
	rowB := tagRowHTML(t, resB.body, e.tagB)
	mustContain(t, rowB,
		`<td class="tag-count">1</td>`,
		`hx-confirm="`+esc(tr.T("tags.delete_confirm_both", "name", secBPrefix+"tag", "n", 1, "b", 1))+`"`,
	)
	rowB2 := tagRowHTML(t, resB.body, tagB2.ID)
	mustContain(t, rowB2,
		`<td class="tag-count">0</td>`,
		`hx-confirm="`+esc(tr.T("tags.delete_confirm_bills", "name", secTag2, "b", 1))+`"`,
	)
}
