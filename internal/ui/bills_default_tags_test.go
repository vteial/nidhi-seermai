package ui_test

import (
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"testing"

	"github.com/vteial/nidhi-seermai/internal/bills"
	"github.com/vteial/nidhi-seermai/internal/ledger"
)

func billTagNames(t *testing.T, b *billEnv, id string) []string {
	t.Helper()
	got, err := b.svc.Get(t.Context(), b.acc, id)
	if err != nil {
		t.Fatalf("Get bill %s: %v", id, err)
	}
	var out []string
	for _, tg := range got.Tags {
		out = append(out, tg.Name)
	}
	return out
}

// createTaggedBill creates a bill with default tags the way the handler does:
// resolve names, then save.
func createTaggedBill(b *billEnv, name string, tags ...string) bills.Bill {
	b.t.Helper()
	resolved, err := b.lsvc.ResolveTags(b.t.Context(), b.acc, tags)
	if err != nil {
		b.t.Fatalf("ResolveTags: %v", err)
	}
	ids := make([]string, len(resolved))
	for i, tg := range resolved {
		ids[i] = tg.ID
	}
	return b.createBill(bills.Input{Name: name, Amount: "499", Cycle: bills.CycleMonthly, DueDate: "2026-12-12", TagIDs: ids})
}

func billAddForm(b *billEnv, name, tags string) url.Values {
	return url.Values{
		"name":        {name},
		"amount":      {"250"},
		"category_id": {b.catID},
		"cycle":       {"monthly"},
		"due_date":    {"2026-12-20"},
		"tags":        {tags},
	}
}

func countTable(t *testing.T, b *billEnv, table string) int {
	t.Helper()
	var n int
	if err := b.app.DB().Select("COUNT(*)").From(table).Row(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

func TestBillDefaultTagsAddEditAndDetail(t *testing.T) {
	for _, lang := range []string{"en", "ta"} {
		t.Run(lang, func(t *testing.T) {
			b := newBillEnv(t, defaultBillNow(t))
			tr := b.tr(lang)

			// Add (plain post redirects, htmx re-renders).
			b.call(lang, http.MethodPost, "/bills", billAddForm(b, "Internet", " Reimbursable , office, OFFICE "), false, http.StatusSeeOther, nil)
			b.call(lang, http.MethodPost, "/bills", billAddForm(b, "Phone", ""), true, http.StatusOK, nil)
			list, err := b.svc.List(t.Context(), b.acc, bills.ListOptions{})
			if err != nil || len(list) != 2 {
				t.Fatalf("List = (%v, %v), want 2 bills", list, err)
			}
			var internet, phone bills.Bill
			for _, bl := range list {
				if bl.Name == "Internet" {
					internet = bl
				} else {
					phone = bl
				}
			}
			if got := billTagNames(t, b, internet.ID); strings.Join(got, "|") != "office|Reimbursable" {
				t.Fatalf("Internet tags = %v, want [office Reimbursable]", got)
			}
			if got := billTagNames(t, b, phone.ID); len(got) != 0 {
				t.Fatalf("Phone tags = %v, want none", got)
			}

			// The Add form shows the field, hint and suggestions.
			b.call(lang, http.MethodGet, "/bills", nil, false, http.StatusOK, func(t testing.TB, _ *http.Response, body string) {
				mustContain(t, body,
					`id="bill-add-tags"`, `name="tags"`,
					`list="bill-add-tags-suggestions"`,
					`<option value="office">`,
					esc(tr.T("bills.tags_label")), esc(tr.T("bills.tags_hint")),
					esc(tr.T("form.tags_placeholder")))
			})

			// Edit opens pre-filled (inline and full page).
			for _, htmx := range []bool{true, false} {
				b.call(lang, http.MethodGet, "/bills/"+internet.ID+"/edit", nil, htmx, http.StatusOK, func(t testing.TB, _ *http.Response, body string) {
					mustContain(t, body, `id="bill-edit-tags-`+internet.ID+`"`, `value="office, Reimbursable"`)
				})
			}
			b.call(lang, http.MethodGet, "/bills/"+phone.ID+"/edit", nil, true, http.StatusOK, func(t testing.TB, _ *http.Response, body string) {
				mustContain(t, body, `id="bill-edit-tags-`+phone.ID+`"`, `value=""`)
			})

			// Edit changes then clears.
			edit := billAddForm(b, "Internet", "home, Office")
			b.call(lang, http.MethodPost, "/bills/"+internet.ID, edit, true, http.StatusOK, nil)
			if got := billTagNames(t, b, internet.ID); strings.Join(got, "|") != "home|office" {
				t.Errorf("after edit tags = %v, want [home office]", got)
			}
			edit.Set("tags", "")
			b.call(lang, http.MethodPost, "/bills/"+internet.ID, edit, false, http.StatusSeeOther, nil)
			if got := billTagNames(t, b, internet.ID); len(got) != 0 {
				t.Errorf("after clear tags = %v, want none", got)
			}

			// Detail line: present with tags, absent without.
			tagged := createTaggedBill(b, "Water", "b-tag", "A-tag")
			b.call(lang, http.MethodGet, "/bills/"+tagged.ID, nil, false, http.StatusOK, func(t testing.TB, _ *http.Response, body string) {
				mustContain(t, body, esc(tr.T("bills.tags_line", "names", "A-tag, b-tag")))
			})
			prefix := strings.SplitN(tr.T("bills.tags_line", "names", "X"), "X", 2)[0]
			b.call(lang, http.MethodGet, "/bills/"+phone.ID, nil, false, http.StatusOK, func(t testing.TB, _ *http.Response, body string) {
				mustNotContain(t, body, esc(prefix))
			})
			// On the Bills list, row 3 shows default tag chips when present and omits them when empty (NS-097, BR-1).
			b.call(lang, http.MethodGet, "/bills", nil, false, http.StatusOK, func(t testing.TB, _ *http.Response, body string) {
				taggedRow := billRowHTML(t, body, tagged.ID)
				mustContain(t, taggedRow,
					`class="expense-labels"`,
					`aria-label="`+esc(tr.T("expense.tags_aria", "names", "A-tag, b-tag"))+`"`,
					`<li class="tag-chip">A-tag</li>`,
					`<li class="tag-chip">b-tag</li>`,
				)
				phoneRow := billRowHTML(t, body, phone.ID)
				mustNotContain(t, phoneRow, `class="expense-labels"`, `class="tag-chips"`)
			})
		})
	}
}

func TestBillDefaultTagsErrorsKeepValuesAndWriteNothing(t *testing.T) {
	cases := []struct {
		name, tags, key string
		max             int
	}{
		{"six tags", "a, b, c, d, e, f", "error.tag.too_many", ledger.MaxTagsPerEntry},
		{"too long", strings.Repeat("x", ledger.MaxTagNameLength+1), "error.tag.too_long", ledger.MaxTagNameLength},
		{"invalid character", "ok, bad;name", "error.tag.invalid_char", 0},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			b := newBillEnv(t, defaultBillNow(t))
			en := b.tr("en")
			want := en.T(tc.key)
			if tc.max > 0 {
				want = en.T(tc.key, "max", tc.max)
			}
			existing := createTaggedBill(b, "Existing", "keep")
			tagsBefore, billsBefore := countTable(t, b, "tags"), countTable(t, b, "recurring_bills")

			for _, htmx := range []bool{true, false} {
				b.call("en", http.MethodPost, "/bills", billAddForm(b, "Gas", tc.tags), htmx, http.StatusUnprocessableEntity, func(t testing.TB, _ *http.Response, body string) {
					mustContain(t, body, `id="bill-add-tags-error"`, esc(want), `value="`+esc(tc.tags)+`"`, `value="Gas"`, `value="250"`, `aria-invalid="true"`)
				})
				b.call("en", http.MethodPost, "/bills/"+existing.ID, billAddForm(b, "Existing", tc.tags), htmx, http.StatusUnprocessableEntity, func(t testing.TB, _ *http.Response, body string) {
					mustContain(t, body, `id="bill-edit-tags-error-`+existing.ID+`"`, esc(want), `value="`+esc(tc.tags)+`"`)
				})
			}
			// An overlong bill name still reports the tag error.
			long := billAddForm(b, strings.Repeat("n", 41), tc.tags)
			b.call("en", http.MethodPost, "/bills", long, true, http.StatusUnprocessableEntity, func(t testing.TB, _ *http.Response, body string) {
				mustContain(t, body, `id="bill-add-tags-error"`, esc(want), esc(en.T("error.bill_name.too_long", "max", 40)))
			})
			if tagsAfter, billsAfter := countTable(t, b, "tags"), countTable(t, b, "recurring_bills"); tagsAfter != tagsBefore || billsAfter != billsBefore {
				t.Errorf("tags %d->%d, bills %d->%d, want unchanged", tagsBefore, tagsAfter, billsBefore, billsAfter)
			}
			if got := billTagNames(t, b, existing.ID); strings.Join(got, "|") != "keep" {
				t.Errorf("existing bill tags = %v, want [keep]", got)
			}
		})
	}
}

func TestBillDefaultTagsInvalidBillCreatesNoTagAndShowsBothErrors(t *testing.T) {
	b := newBillEnv(t, defaultBillNow(t))
	en := b.tr("en")
	tagsBefore := countTable(t, b, "tags")

	// Invalid amount with a brand new tag: no tag is created.
	form := billAddForm(b, "Gas", "brand-new")
	form.Set("amount", "abc")
	b.call("en", http.MethodPost, "/bills", form, true, http.StatusUnprocessableEntity, func(t testing.TB, _ *http.Response, body string) {
		mustContain(t, body, `id="bill-add-amount-error"`, `value="brand-new"`)
		mustNotContain(t, body, `id="bill-add-tags-error"`)
	})
	if got := countTable(t, b, "tags"); got != tagsBefore {
		t.Errorf("tags = %d, want %d: a tag was created for an invalid bill", got, tagsBefore)
	}

	// A bill error and a tag error show together, and nothing is written.
	form.Set("tags", "a,b,c,d,e,f")
	b.call("en", http.MethodPost, "/bills", form, true, http.StatusUnprocessableEntity, func(t testing.TB, _ *http.Response, body string) {
		mustContain(t, body, `id="bill-add-amount-error"`, `id="bill-add-tags-error"`, esc(en.T("error.tag.too_many", "max", 5)))
	})
	if got, want := countTable(t, b, "recurring_bills"), 0; got != want {
		t.Errorf("bills = %d, want %d", got, want)
	}
	if got := countTable(t, b, "tags"); got != tagsBefore {
		t.Errorf("tags = %d, want %d", got, tagsBefore)
	}
}

func TestBillMarkPaidPrefillsDefaultTags(t *testing.T) {
	for _, lang := range []string{"en", "ta"} {
		t.Run(lang, func(t *testing.T) {
			b := newBillEnv(t, defaultBillNow(t))
			bill := createTaggedBill(b, "Internet", "reimbursable", "office")
			plain := newPayTagsBill(b, "Phone")

			// Inline, full page: both use GET /bills/{id}/pay (the Dashboard link target).
			for _, htmx := range []bool{true, false} {
				b.call(lang, http.MethodGet, "/bills/"+bill.ID+"/pay", nil, htmx, http.StatusOK, func(t testing.TB, _ *http.Response, body string) {
					mustContain(t, body, `id="bill-pay-tags-`+bill.ID+`"`, `value="office, reimbursable"`)
				})
				b.call(lang, http.MethodGet, "/bills/"+plain.ID+"/pay", nil, htmx, http.StatusOK, func(t testing.TB, _ *http.Response, body string) {
					mustContain(t, body, `id="bill-pay-tags-`+plain.ID+`"`, `value=""`)
					mustNotContain(t, body, `value="office, reimbursable"`)
				})
			}
			// The Dashboard Mark paid link points at the same route.
			b.call(lang, http.MethodGet, "/", nil, false, http.StatusOK, func(t testing.TB, _ *http.Response, body string) {
				mustContain(t, body, `href="/bills/`+bill.ID+`/pay"`)
			})
		})
	}
}

func TestBillMarkPaidChangedTagsNeverChangeBill(t *testing.T) {
	b := newBillEnv(t, defaultBillNow(t))
	bill := createTaggedBill(b, "Internet", "reimbursable", "office")

	b.call("en", http.MethodPost, "/bills/"+bill.ID+"/pay", payTagsForm(b.catID, "personal"), true, http.StatusOK, nil)
	got := entryTagNames(t, b)
	if len(got) != 1 || len(got[0]) != 1 || got[0][0] != "personal" {
		t.Fatalf("entry tags = %v, want [[personal]]", got)
	}
	if names := billTagNames(t, b, bill.ID); strings.Join(names, "|") != "office|reimbursable" {
		t.Errorf("bill tags after Mark paid = %v, want [office reimbursable] unchanged", names)
	}

	// Clearing the field on Mark paid gives an entry without tags; the bill keeps its defaults.
	second := payTagsForm(b.catID, "")
	second.Set("due", "2027-01-12")
	b.call("en", http.MethodPost, "/bills/"+bill.ID+"/pay", second, true, http.StatusOK, nil)
	if names := billTagNames(t, b, bill.ID); strings.Join(names, "|") != "office|reimbursable" {
		t.Errorf("bill tags after second Mark paid = %v, want unchanged", names)
	}
	// A failed Mark paid shows the typed tags, not the defaults, and changes nothing.
	third := payTagsForm(b.catID, "typed")
	third.Set("due", "2027-02-12")
	third.Set("amount", "abc")
	b.call("en", http.MethodPost, "/bills/"+bill.ID+"/pay", third, true, http.StatusUnprocessableEntity, func(t testing.TB, _ *http.Response, body string) {
		mustContain(t, body, `value="typed"`)
	})
	if names := billTagNames(t, b, bill.ID); strings.Join(names, "|") != "office|reimbursable" {
		t.Errorf("bill tags after failed Mark paid = %v, want unchanged", names)
	}
}

func TestBillDeletedTagLeavesBillAndMarkPaid(t *testing.T) {
	b := newBillEnv(t, defaultBillNow(t))
	bill := createTaggedBill(b, "Internet", "office", "reimbursable")
	tags, err := b.lsvc.ListTags(t.Context(), b.acc)
	if err != nil {
		t.Fatal(err)
	}
	var officeID string
	for _, tg := range tags {
		if tg.Name == "office" {
			officeID = tg.ID
		}
	}
	b.call("en", http.MethodPost, "/tags/"+officeID+"/delete", nil, false, http.StatusSeeOther, nil)
	if names := billTagNames(t, b, bill.ID); strings.Join(names, "|") != "reimbursable" {
		t.Fatalf("bill tags after deleting office = %v, want [reimbursable]", names)
	}
	b.call("en", http.MethodGet, "/bills/"+bill.ID+"/pay", nil, false, http.StatusOK, func(t testing.TB, _ *http.Response, body string) {
		mustContain(t, body, `value="reimbursable"`)
		// The deleted tag is neither pre-filled nor suggested.
		mustNotContain(t, body, `value="office`, `<option value="office"`)
	})
}

func TestBillFormIDsAreUniqueWithTwoForms(t *testing.T) {
	b := newBillEnv(t, defaultBillNow(t))
	one := createTaggedBill(b, "One", "x")
	b.createBill(bills.Input{Name: "Two", Amount: "10", Cycle: bills.CycleMonthly, DueDate: "2026-12-14"})
	idRe := regexp.MustCompile(`\sid="([^"]+)"`)
	// Full page edit shows the Add form and the Edit form together.
	b.call("en", http.MethodGet, "/bills/"+one.ID+"/edit", nil, false, http.StatusOK, func(t testing.TB, _ *http.Response, body string) {
		seen := map[string]bool{}
		for _, m := range idRe.FindAllStringSubmatch(body, -1) {
			if seen[m[1]] {
				t.Errorf("duplicate id %q on the page", m[1])
			}
			seen[m[1]] = true
		}
		for _, id := range []string{"bill-add-tags", "bill-add-tags-suggestions", "bill-add-tags-hint", "bill-edit-tags-" + one.ID, "bill-edit-tags-suggestions-" + one.ID, "bill-edit-tags-hint-" + one.ID} {
			if !seen[id] {
				t.Errorf("id %q missing", id)
			}
		}
	})
}
