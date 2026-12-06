package ui_test

import (
	"net/http"
	"strings"
	"testing"

	"github.com/pocketbase/pocketbase/core"
	"github.com/pocketbase/pocketbase/tests"

	"github.com/vteial/oorangadi/internal/ledger"
	"github.com/vteial/oorangadi/internal/money"
)

// optionTag returns the <option ...>...</option> element whose value is id.
func optionTag(t testing.TB, body, id string) string {
	t.Helper()
	start := strings.Index(body, `<option value="`+id+`"`)
	if start < 0 {
		t.Fatalf("no option for %s", id)
	}
	end := strings.Index(body[start:], "</option>")
	if end < 0 {
		t.Fatalf("unterminated option for %s", id)
	}
	return body[start : start+end+len("</option>")]
}

// archivedFilterFixture creates an archived category that holds one entry and
// an active-category entry, both in 2026-12.
func archivedFilterFixture(t *testing.T, c *catEnv) (arch ledger.Category, active string, archEntry ledger.Entry) {
	t.Helper()
	arch = c.create("Aardvark")
	var err error
	archEntry, err = c.svc.Create(t.Context(), c.acc, c.user, ledger.Input{Amount: "75", CategoryID: arch.ID, OccurredOn: "2026-12-04", Note: "in-archived"})
	if err != nil {
		t.Fatal(err)
	}
	active = getSeededCategoryID(t, c.app, c.acc, "Food & Dining")
	addEntry(t, c.app, c.acc, c.user, ledger.Input{Amount: "40", CategoryID: active, OccurredOn: "2026-12-05", Note: "in-active"})
	if _, err := c.svc.ArchiveCategory(t.Context(), c.acc, arch.ID); err != nil {
		t.Fatal(err)
	}
	return arch, active, archEntry
}

func TestLedgerFilterListsArchivedCategoryAfterActive(t *testing.T) {
	c := newCatEnv(t)
	arch, active, _ := archivedFilterFixture(t, c)
	for _, lang := range []string{"en", "ta"} {
		tr := c.tr(lang)
		c.call(lang, http.MethodGet, "/ledger?month=2026-12", nil, false, http.StatusOK, func(t testing.TB, _ *http.Response, body string) {
			opt := optionTag(t, body, arch.ID)
			mustContain(t, opt, esc(tr.T("ledger.filter_category_archived", "name", arch.Name)))
			mustNotContain(t, opt, "selected")
			if strings.Index(body, `<option value="`+arch.ID+`"`) < strings.Index(body, `<option value="`+active+`"`) {
				t.Errorf("archived option listed before active option")
			}
			// Active options carry no archived mark.
			activeOpt := optionTag(t, body, active)
			mustContain(t, activeOpt, ">Food &amp; Dining</option>")
			mustNotContain(t, activeOpt, esc(tr.T("ledger.filter_category_archived", "name", "")))
		})
	}
}

func TestLedgerFilterByArchivedCategory(t *testing.T) {
	c := newCatEnv(t)
	arch, _, _ := archivedFilterFixture(t, c)
	for _, lang := range []string{"en", "ta"} {
		tr := c.tr(lang)
		c.call(lang, http.MethodGet, "/ledger?month=2026-12&category="+arch.ID, nil, false, http.StatusOK, func(t testing.TB, _ *http.Response, body string) {
			mustContain(t, body, "in-archived", esc(tr.T("ledger.total_this_filter", "amount", money.Format(7500, money.List))))
			mustNotContain(t, body, "in-active")
			mustContain(t, optionTag(t, body, arch.ID), " selected")
			// Export CSV keeps the category parameter.
			mustContain(t, body, "/export.csv?category="+arch.ID+"&amp;month=2026-12")
		})
	}
}

func TestLedgerFilterArchivedCategoryOfOtherAccountIsHidden(t *testing.T) {
	c := newCatEnv(t)
	archivedFilterFixture(t, c)

	otherAcc, _ := createSecondAccountUser(t, c.app)
	foreign := newArchivedCategory(t, c.app, otherAcc, "Zebra foreign")

	c.call("en", http.MethodGet, "/ledger?month=2026-12", nil, false, http.StatusOK, func(t testing.TB, _ *http.Response, body string) {
		mustNotContain(t, body, foreign, "Zebra foreign")
	})
	// Filtering by the foreign id matches nothing and never selects an option.
	c.call("en", http.MethodGet, "/ledger?month=2026-12&category="+foreign, nil, false, http.StatusOK, func(t testing.TB, _ *http.Response, body string) {
		mustNotContain(t, body, "in-archived", "in-active", "Zebra foreign")
		mustNotContain(t, body, `<option value="`+foreign+`"`)
	})
}

func TestAddAndEditFormsOfferActiveCategoriesOnly(t *testing.T) {
	c := newCatEnv(t)
	arch, active, _ := archivedFilterFixture(t, c)
	entries, err := c.svc.List(t.Context(), c.acc, ledger.ListFilter{Month: "2026-12", CategoryID: active}, "", ledger.DefaultPageSize)
	if err != nil || len(entries.Entries) == 0 {
		t.Fatalf("list: %v", err)
	}
	for _, lang := range []string{"en", "ta"} {
		c.call(lang, http.MethodGet, "/add", nil, false, http.StatusOK, func(t testing.TB, _ *http.Response, body string) {
			mustContain(t, body, active)
			mustNotContain(t, body, arch.ID)
		})
		c.call(lang, http.MethodGet, "/expenses/"+entries.Entries[0].ID+"/edit", nil, true, http.StatusOK, func(t testing.TB, _ *http.Response, body string) {
			mustContain(t, body, active)
			mustNotContain(t, body, arch.ID)
		})
	}
}

func newArchivedCategory(t testing.TB, app *tests.TestApp, account, name string) string {
	t.Helper()
	col, err := app.FindCollectionByNameOrId("categories")
	if err != nil {
		t.Fatal(err)
	}
	rec := core.NewRecord(col)
	rec.Set("account", account)
	rec.Set("name", name)
	rec.Set("archived", true)
	if err := app.Save(rec); err != nil {
		t.Fatalf("save foreign category: %v", err)
	}
	return rec.Id
}
