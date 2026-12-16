package ui_test

import (
	"net/http"
	"net/url"
	"strings"
	"testing"

	"github.com/vteial/nidhi-seermai/internal/money"
)

func (c *catEnv) setBudget(id, raw string) {
	c.t.Helper()
	if _, err := c.svc.SetCategoryBudget(c.t.Context(), c.acc, id, raw); err != nil {
		c.t.Fatalf("SetCategoryBudget(%q): %v", raw, err)
	}
}

func (c *catEnv) countCats() int {
	c.t.Helper()
	cats, err := c.svc.ListAllCategories(c.t.Context(), c.acc)
	if err != nil {
		c.t.Fatal(err)
	}
	return len(cats)
}

func listAmount(minor int64) string { return esc(money.Format(minor, money.List)) }

var budgetKeys = []string{
	"categories.budget_label", "categories.budget_hint", "categories.col_budget", "categories.no_budget",
	"categories.edit", "categories.edit_aria", "categories.budget_edit_label", "categories.budget_archived_note",
	"error.category.budget_invalid", "categories.budget_saved_status", "categories.budget_cleared_status",
}

func TestCategoryBudgetColumnAndArchivedRow(t *testing.T) {
	c := newCatEnv(t)
	pets := c.create("Pets")
	c.setBudget(pets.ID, "2500")
	old := c.create("Old stuff")
	c.setBudget(old.ID, "400")
	if _, err := c.svc.ArchiveCategory(t.Context(), c.acc, old.ID); err != nil {
		t.Fatal(err)
	}
	plain := c.create("Plain")
	for _, lang := range []string{"en", "ta"} {
		tr := c.tr(lang)
		c.call(lang, http.MethodGet, "/categories", nil, false, http.StatusOK, func(t testing.TB, _ *http.Response, body string) {
			mustContain(t, body,
				`<th scope="col" class="category-budget-col">`+esc(tr.T("categories.col_budget"))+`</th>`,
				esc(tr.T("categories.budget_label")), esc(tr.T("categories.budget_hint")),
				`id="category-add-budget"`, `inputmode="decimal"`, `class="rupee-prefix"`)
			// Header order: Name, Monthly budget, Status, then the actions cell.
			iName := strings.Index(body, esc(tr.T("categories.col_name")))
			iBudget := strings.Index(body, `class="category-budget-col"`)
			iStatus := strings.Index(body, `<th scope="col">`+esc(tr.T("categories.col_status")))
			if !(iName < iBudget && iBudget < iStatus) {
				t.Errorf("column order wrong: name %d budget %d status %d", iName, iBudget, iStatus)
			}
			mustContain(t, rowHTML(t, body, pets.ID), listAmount(250000))
			mustContain(t, rowHTML(t, body, plain.ID), esc(tr.T("categories.no_budget")))
			arch := rowHTML(t, body, old.ID)
			mustContain(t, arch, listAmount(40000), esc(tr.T("categories.budget_archived_note")))
			mustNotContain(t, arch, "/rename", esc(tr.T("categories.edit")))
		})
	}
}

func TestCategoryBudgetKeysRenderInBothLanguages(t *testing.T) {
	c := newCatEnv(t)
	pets := c.create("Pets")
	old := c.create("Old stuff")
	if _, err := c.svc.ArchiveCategory(t.Context(), c.acc, old.ID); err != nil {
		t.Fatal(err)
	}
	for _, lang := range []string{"en", "ta"} {
		tr := c.tr(lang)
		for _, k := range budgetKeys {
			if strings.TrimSpace(tr.T(k, "name", "X", "amount", "Y")) == "" {
				t.Errorf("%s: key %s is empty", lang, k)
			}
		}
		var seen strings.Builder
		grab := func(_ testing.TB, _ *http.Response, body string) { seen.WriteString(body) }
		c.call(lang, http.MethodGet, "/categories", nil, false, http.StatusOK, grab)
		c.call(lang, http.MethodGet, "/categories/"+pets.ID+"/rename", nil, true, http.StatusOK, grab)
		c.call(lang, http.MethodPost, "/categories/"+pets.ID, url.Values{"name": {"Pets"}, "budget": {"abc"}}, true, http.StatusUnprocessableEntity, grab)
		c.call(lang, http.MethodPost, "/categories/"+pets.ID, url.Values{"name": {"Pets"}, "budget": {"100"}}, true, http.StatusOK, grab)
		c.call(lang, http.MethodPost, "/categories/"+pets.ID, url.Values{"name": {"Pets"}, "budget": {""}}, true, http.StatusOK, grab)
		all := seen.String()
		for _, want := range []string{
			tr.T("categories.budget_label"), tr.T("categories.budget_hint"), tr.T("categories.col_budget"),
			tr.T("categories.no_budget"), tr.T("categories.edit"), tr.T("categories.edit_aria", "name", "Pets"),
			tr.T("categories.budget_edit_label", "name", "Pets"), tr.T("categories.budget_archived_note"),
			tr.T("error.category.budget_invalid"),
			tr.T("categories.budget_saved_status", "name", "Pets", "amount", money.Format(10000, money.List)),
			tr.T("categories.budget_cleared_status", "name", "Pets"),
		} {
			if want == "" || !strings.Contains(all, esc(want)) {
				t.Errorf("%s: pages lack %q", lang, want)
			}
		}
	}
}

func TestCategoryAddWithBudget(t *testing.T) {
	c := newCatEnv(t)
	for _, lang := range []string{"en", "ta"} {
		tr := c.tr(lang)
		c.call(lang, http.MethodPost, "/categories", url.Values{"name": {"Pets " + lang}, "budget": {"1,500.50"}}, true, http.StatusOK, func(t testing.TB, _ *http.Response, body string) {
			mustContain(t, body, esc(tr.T("categories.added_status", "name", "Pets "+lang)), listAmount(150050), `autofocus`)
		})
		c.call(lang, http.MethodPost, "/categories", url.Values{"name": {"Birds " + lang}, "budget": {""}}, true, http.StatusOK, func(t testing.TB, _ *http.Response, body string) {
			mustContain(t, body, esc(tr.T("categories.added_status", "name", "Birds "+lang)))
		})
		c.call(lang, http.MethodPost, "/categories", url.Values{"name": {"Fish " + lang}, "budget": {"300"}}, false, http.StatusSeeOther, nil)
	}
	cats, _ := c.svc.ListAllCategories(t.Context(), c.acc)
	got := map[string]int64{}
	for _, k := range cats {
		got[k.Name] = k.MonthlyBudgetMinor
	}
	if got["Pets en"] != 150050 || got["Birds en"] != 0 || got["Fish ta"] != 30000 {
		t.Errorf("budgets = %v", got)
	}
}

func TestCategoryAddInvalidBudgetKeepsValues(t *testing.T) {
	c := newCatEnv(t)
	for _, lang := range []string{"en", "ta"} {
		tr := c.tr(lang)
		for _, bad := range []string{"0", "-5", "abc", "1.234"} {
			for _, htmx := range []bool{true, false} {
				before := c.countCats()
				c.call(lang, http.MethodPost, "/categories", url.Values{"name": {"Pets & Co"}, "budget": {bad}}, htmx, http.StatusUnprocessableEntity, func(t testing.TB, _ *http.Response, body string) {
					mustContain(t, body,
						`<small id="category-add-budget-error" class="field-error">`+esc(tr.T("error.category.budget_invalid"))+`</small>`,
						`aria-describedby="category-add-budget-error`, `value="`+esc(bad)+`"`, `value="Pets &amp; Co"`)
					if strings.Count(body, `aria-invalid="true"`) != 1 {
						t.Errorf("want exactly one invalid field for %q", bad)
					}
					if htmx {
						mustNotContain(t, body, "<html")
					} else {
						mustContain(t, body, "<html")
					}
				})
				if c.countCats() != before {
					t.Errorf("%q created a category", bad)
				}
			}
		}
		// Both wrong: name error shown and the budget flagged too; nothing created.
		c.call(lang, http.MethodPost, "/categories", url.Values{"name": {""}, "budget": {"abc"}}, true, http.StatusUnprocessableEntity, func(t testing.TB, _ *http.Response, body string) {
			mustContain(t, body, esc(tr.T("error.category_name.required")), esc(tr.T("error.category.budget_invalid")))
			if strings.Count(body, `aria-invalid="true"`) != 2 {
				t.Error("both fields should be flagged")
			}
		})
	}
}

func TestCategoryEditSetChangeClearBudget(t *testing.T) {
	c := newCatEnv(t)
	for _, lang := range []string{"en", "ta"} {
		tr := c.tr(lang)
		k := c.create("Gym " + lang)
		c.call(lang, http.MethodGet, "/categories/"+k.ID+"/rename", nil, true, http.StatusOK, func(t testing.TB, _ *http.Response, body string) {
			mustContain(t, body, `name="budget"`, `name="name"`, esc(tr.T("categories.budget_edit_label", "name", k.Name)))
		})
		c.call(lang, http.MethodGet, "/categories/"+k.ID+"/rename", nil, false, http.StatusOK, func(t testing.TB, _ *http.Response, body string) {
			mustContain(t, body, "<html", `id="category-budget-`+k.ID+`"`)
		})
		save := func(budget string, want string) {
			c.call(lang, http.MethodPost, "/categories/"+k.ID, url.Values{"name": {k.Name}, "budget": {budget}}, true, http.StatusOK, func(t testing.TB, _ *http.Response, body string) {
				if want == "" {
					mustNotContain(t, body, "<p>")
				} else {
					mustContain(t, body, want, `role="status"`)
				}
			})
		}
		save("1200", esc(tr.T("categories.budget_saved_status", "name", k.Name, "amount", money.Format(120000, money.List))))
		if got := c.byID(k.ID).MonthlyBudgetMinor; got != 120000 {
			t.Errorf("after set = %d", got)
		}
		// The edit row is pre-filled with the stored value.
		c.call(lang, http.MethodGet, "/categories/"+k.ID+"/rename", nil, true, http.StatusOK, func(t testing.TB, _ *http.Response, body string) {
			mustContain(t, body, `value="`+money.FormValue(120000)+`"`)
		})
		save("1200", "") // unchanged: no status
		save("1800", esc(tr.T("categories.budget_saved_status", "name", k.Name, "amount", money.Format(180000, money.List))))
		save("  ", esc(tr.T("categories.budget_cleared_status", "name", k.Name)))
		if got := c.byID(k.ID).MonthlyBudgetMinor; got != 0 {
			t.Errorf("after clear = %d", got)
		}
		// Plain full-page post redirects.
		c.call(lang, http.MethodPost, "/categories/"+k.ID, url.Values{"name": {k.Name}, "budget": {"50"}}, false, http.StatusSeeOther, nil)
		// A post without a budget field leaves the budget alone.
		c.call(lang, http.MethodPost, "/categories/"+k.ID, url.Values{"name": {k.Name}}, true, http.StatusOK, nil)
		if got := c.byID(k.ID).MonthlyBudgetMinor; got != 5000 {
			t.Errorf("budget after name-only post = %d, want 5000", got)
		}
	}
}

func TestCategoryEditNameOnlyAndBoth(t *testing.T) {
	c := newCatEnv(t)
	for _, lang := range []string{"en", "ta"} {
		tr := c.tr(lang)
		k := c.create("Toys " + lang)
		c.setBudget(k.ID, "900")
		c.call(lang, http.MethodPost, "/categories/"+k.ID, url.Values{"name": {"Games " + lang}, "budget": {"900"}}, true, http.StatusOK, func(t testing.TB, _ *http.Response, body string) {
			mustContain(t, body, esc(tr.T("categories.renamed_status", "old", k.Name, "new", "Games "+lang)))
			mustNotContain(t, body, esc(tr.T("categories.budget_saved_status", "name", "Games "+lang, "amount", money.Format(90000, money.List))))
		})
		if got := c.byID(k.ID); got.Name != "Games "+lang || got.MonthlyBudgetMinor != 90000 {
			t.Errorf("name-only edit: %+v", got)
		}
		c.call(lang, http.MethodPost, "/categories/"+k.ID, url.Values{"name": {"Hobby " + lang}, "budget": {"700"}}, true, http.StatusOK, func(t testing.TB, _ *http.Response, body string) {
			renamed := esc(tr.T("categories.renamed_status", "old", "Games "+lang, "new", "Hobby "+lang))
			saved := esc(tr.T("categories.budget_saved_status", "name", "Hobby "+lang, "amount", money.Format(70000, money.List)))
			mustContain(t, body, renamed, saved)
			if strings.Index(body, renamed) > strings.Index(body, saved) {
				t.Error("rename status should come before the budget status")
			}
		})
		if got := c.byID(k.ID); got.Name != "Hobby "+lang || got.MonthlyBudgetMinor != 70000 {
			t.Errorf("both edit: %+v", got)
		}
	}
}

func TestCategoryEditErrorsKeepValuesAndWriteNothing(t *testing.T) {
	c := newCatEnv(t)
	for _, lang := range []string{"en", "ta"} {
		tr := c.tr(lang)
		k := c.create("Books " + lang)
		c.setBudget(k.ID, "100")
		for _, htmx := range []bool{true, false} {
			// A bad budget with a new name: nothing is written, not even the rename.
			c.call(lang, http.MethodPost, "/categories/"+k.ID, url.Values{"name": {"Novels"}, "budget": {"1.234"}}, htmx, http.StatusUnprocessableEntity, func(t testing.TB, _ *http.Response, body string) {
				mustContain(t, body, `<small id="category-budget-error-`+k.ID+`" class="field-error">`+esc(tr.T("error.category.budget_invalid"))+`</small>`,
					`value="1.234"`, `value="Novels"`, `aria-describedby="category-budget-error-`+k.ID+`"`)
				if htmx {
					mustNotContain(t, body, "<html")
				} else {
					mustContain(t, body, "<html")
				}
			})
			c.call(lang, http.MethodPost, "/categories/"+k.ID, url.Values{"name": {""}, "budget": {"250"}}, htmx, http.StatusUnprocessableEntity, func(t testing.TB, _ *http.Response, body string) {
				mustContain(t, body, `<small id="category-rename-error-`+k.ID+`" class="field-error">`+esc(tr.T("error.category_name.required"))+`</small>`, `value="250"`)
			})
		}
		if got := c.byID(k.ID); got.Name != k.Name || got.MonthlyBudgetMinor != 10000 {
			t.Errorf("failed edits changed the category: %+v", got)
		}
	}
}

func TestCategoryOtherBudgetOnly(t *testing.T) {
	c := newCatEnv(t)
	other := c.otherID()
	for _, lang := range []string{"en", "ta"} {
		tr := c.tr(lang)
		c.call(lang, http.MethodGet, "/categories/"+other+"/rename", nil, true, http.StatusOK, func(t testing.TB, _ *http.Response, body string) {
			mustContain(t, body, `name="budget"`, esc(tr.T("categories.protected_note", "name", "Other")))
			mustNotContain(t, body, `name="name"`)
		})
		// A hostile name is ignored; the budget is saved without the protected error.
		c.call(lang, http.MethodPost, "/categories/"+other, url.Values{"name": {"Hacked"}, "budget": {"800"}}, true, http.StatusOK, func(t testing.TB, _ *http.Response, body string) {
			mustContain(t, body, esc(tr.T("categories.budget_saved_status", "name", "Other", "amount", money.Format(80000, money.List))))
			mustNotContain(t, body, esc(tr.T("error.category.protected", "name", "Other")), "Hacked")
		})
		if got := c.byID(other); got.Name != "Other" || got.MonthlyBudgetMinor != 80000 || got.Archived {
			t.Errorf("Other = %+v", got)
		}
		c.call(lang, http.MethodPost, "/categories/"+other, url.Values{"budget": {""}}, true, http.StatusOK, func(t testing.TB, _ *http.Response, body string) {
			mustContain(t, body, esc(tr.T("categories.budget_cleared_status", "name", "Other")))
		})
		c.call(lang, http.MethodPost, "/categories/"+other, url.Values{"budget": {"abc"}}, true, http.StatusUnprocessableEntity, func(t testing.TB, _ *http.Response, body string) {
			mustContain(t, body, esc(tr.T("error.category.budget_invalid")))
			mustNotContain(t, body, `name="name"`)
		})
	}
}

func TestCategoryArchivedRefusesBudgetEdit(t *testing.T) {
	c := newCatEnv(t)
	k := c.create("Retired")
	c.setBudget(k.ID, "300")
	if _, err := c.svc.ArchiveCategory(t.Context(), c.acc, k.ID); err != nil {
		t.Fatal(err)
	}
	for _, lang := range []string{"en", "ta"} {
		tr := c.tr(lang)
		for _, htmx := range []bool{true, false} {
			c.call(lang, http.MethodPost, "/categories/"+k.ID, url.Values{"name": {"Retired"}, "budget": {"999"}}, htmx, http.StatusUnprocessableEntity, func(t testing.TB, _ *http.Response, body string) {
				mustContain(t, body, esc(tr.T("error.category.archived")))
			})
			c.call(lang, http.MethodPost, "/categories/"+k.ID, url.Values{"budget": {"999"}}, htmx, http.StatusUnprocessableEntity, nil)
		}
		c.call(lang, http.MethodGet, "/categories/"+k.ID+"/rename", nil, true, http.StatusUnprocessableEntity, nil)
	}
	if got := c.byID(k.ID); got.MonthlyBudgetMinor != 30000 || got.Name != "Retired" {
		t.Errorf("archived category changed: %+v", got)
	}
}
