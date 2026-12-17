package ui_test

import (
	"net/http"
	"net/url"
	"strings"
	"testing"

	"github.com/pocketbase/pocketbase/core"
	"github.com/vteial/nidhi-seermai/internal/bills"
	"github.com/vteial/nidhi-seermai/internal/ledger"
)

// payTagsForm returns a valid Mark paid form for a bill due 2026-12-12.
func payTagsForm(catID, tags string) url.Values {
	return url.Values{
		"amount":      {"499"},
		"category_id": {catID},
		"occurred_on": {"2026-12-10"},
		"note":        {"typed note"},
		"tags":        {tags},
		"due":         {"2026-12-12"},
	}
}

func newPayTagsBill(b *billEnv, name string) bills.Bill {
	return b.createBill(bills.Input{Name: name, Amount: "499", Cycle: bills.CycleMonthly, DueDate: "2026-12-12"})
}

func entryTagNames(t *testing.T, b *billEnv) [][]string {
	t.Helper()
	listed, err := b.lsvc.List(t.Context(), b.acc, ledger.ListFilter{Month: "2026-12"}, "", 25)
	if err != nil {
		t.Fatal(err)
	}
	var out [][]string
	for _, e := range listed.Entries {
		var names []string
		for _, tg := range e.Tags {
			names = append(names, tg.Name)
		}
		out = append(out, names)
	}
	return out
}

func TestBillPayTagsSavedOnEntry(t *testing.T) {
	b := newBillEnv(t, defaultBillNow(t))
	en := b.tr("en")
	bill := newPayTagsBill(b, "Phone")
	// Padding and a repeat in different capitals are cleaned by the existing rules.
	b.call("en", http.MethodPost, "/bills/"+bill.ID+"/pay", payTagsForm(b.catID, "  Travel ,work, TRAVEL "), true, http.StatusOK, func(t testing.TB, _ *http.Response, body string) {
		mustContain(t, body, esc(en.T("bills.paid_status", "name", bill.Name, "amount", "₹499", "date", formatDateLongTest(en, "2027-01-12"))))
	})
	got := entryTagNames(t, b)
	if len(got) != 1 || len(got[0]) != 2 || got[0][0] != "Travel" || got[0][1] != "work" {
		t.Fatalf("entry tags = %v, want [[Travel work]]", got)
	}
	if after, _ := b.svc.Get(t.Context(), b.acc, bill.ID); after.DueDateString() != "2027-01-12" {
		t.Errorf("bill due = %q, want 2027-01-12", after.DueDateString())
	}
	b.call("en", http.MethodGet, "/ledger", nil, false, http.StatusOK, func(t testing.TB, _ *http.Response, body string) {
		mustContain(t, body, "Travel", "work")
	})
}

func TestBillPayNoTagsAsBefore(t *testing.T) {
	b := newBillEnv(t, defaultBillNow(t))
	bill := newPayTagsBill(b, "Phone")
	form := payTagsForm(b.catID, "")
	form.Del("tags")
	b.call("en", http.MethodPost, "/bills/"+bill.ID+"/pay", form, true, http.StatusOK, nil)
	second := payTagsForm(b.catID, "   ")
	second.Set("due", "2027-01-12") // the first save advanced the bill
	b.call("en", http.MethodPost, "/bills/"+bill.ID+"/pay", second, false, http.StatusSeeOther, nil)
	got := entryTagNames(t, b)
	if len(got) != 2 || len(got[0]) != 0 || len(got[1]) != 0 {
		t.Fatalf("entry tags = %v, want two entries without tags", got)
	}
	if tags, _ := b.lsvc.ListTags(t.Context(), b.acc); len(tags) != 0 {
		t.Errorf("tags created = %v, want none", tags)
	}
}

func TestBillPayTagCreatedAndExistingReused(t *testing.T) {
	b := newBillEnv(t, defaultBillNow(t))
	existing, err := b.lsvc.CreateTag(t.Context(), b.acc, "Holiday")
	if err != nil {
		t.Fatal(err)
	}
	bill := newPayTagsBill(b, "Phone")
	b.call("en", http.MethodPost, "/bills/"+bill.ID+"/pay", payTagsForm(b.catID, "holiday, Brand New"), true, http.StatusOK, nil)
	tags, err := b.lsvc.ListTags(t.Context(), b.acc)
	if err != nil {
		t.Fatal(err)
	}
	if len(tags) != 2 {
		t.Fatalf("tags = %+v, want 2 (Holiday reused, Brand New created)", tags)
	}
	names := map[string]string{}
	for _, tg := range tags {
		names[tg.Name] = tg.ID
	}
	if names["Holiday"] != existing.ID {
		t.Errorf("Holiday id = %q, want reused %q", names["Holiday"], existing.ID)
	}
	if _, ok := names["Brand New"]; !ok {
		t.Errorf("Brand New not created: %v", names)
	}
}

func TestBillPayTagErrorsKeepValuesAndWriteNothing(t *testing.T) {
	cases := []struct {
		name    string
		tags    string
		wantKey string
		max     int
	}{
		{"six tags", "a, b, c, d, e, f", "error.tag.too_many", ledger.MaxTagsPerEntry},
		{"too long", strings.Repeat("x", ledger.MaxTagNameLength+1), "error.tag.too_long", ledger.MaxTagNameLength},
		{"invalid character", "ok, bad;name", "error.tag.invalid_char", 0},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			b := newBillEnv(t, defaultBillNow(t))
			en := b.tr("en")
			bill := newPayTagsBill(b, "Phone")
			for _, htmx := range []bool{true, false} {
				b.call("en", http.MethodPost, "/bills/"+bill.ID+"/pay", payTagsForm(b.catID, tc.tags), htmx, http.StatusUnprocessableEntity, func(t testing.TB, _ *http.Response, body string) {
					want := en.T(tc.wantKey)
					if tc.max > 0 {
						want = en.T(tc.wantKey, "max", tc.max)
					}
					mustContain(t, body,
						`id="bill-pay-tags-error-`+bill.ID+`"`,
						esc(want),
						`value="`+esc(tc.tags)+`"`,
						`value="499"`,
						`value="typed note"`,
						`aria-invalid="true"`)
				})
			}
			if rows := accountLedgerRows(t, b.app, b.acc); len(rows) != 0 {
				t.Errorf("entries written on validation failure: %+v", rows)
			}
			if got, _ := b.svc.Get(t.Context(), b.acc, bill.ID); got.DueDateString() != "2026-12-12" {
				t.Errorf("bill advanced on validation failure: %q", got.DueDateString())
			}
			if tags, _ := b.lsvc.ListTags(t.Context(), b.acc); len(tags) != 0 {
				t.Errorf("tags created on validation failure: %v", tags)
			}
		})
	}
}

func TestBillPayTagSuggestionsOnlyOwnAccount(t *testing.T) {
	b := newBillEnv(t, defaultBillNow(t))
	if _, err := b.lsvc.CreateTag(t.Context(), b.acc, "MineOnly"); err != nil {
		t.Fatal(err)
	}
	other := createOtherAccount(t, b)
	if _, err := b.lsvc.CreateTag(t.Context(), other, "ForeignSecret"); err != nil {
		t.Fatal(err)
	}
	bill := newPayTagsBill(b, "Phone")
	for _, htmx := range []bool{true, false} {
		b.call("en", http.MethodGet, "/bills/"+bill.ID+"/pay", nil, htmx, http.StatusOK, func(t testing.TB, _ *http.Response, body string) {
			mustContain(t, body, `<option value="MineOnly">`)
			mustNotContain(t, body, "ForeignSecret")
		})
	}
	// The error re-render loads suggestions too.
	b.call("en", http.MethodPost, "/bills/"+bill.ID+"/pay", payTagsForm(b.catID, "a,b,c,d,e,f"), true, http.StatusUnprocessableEntity, func(t testing.TB, _ *http.Response, body string) {
		mustContain(t, body, `<option value="MineOnly">`)
		mustNotContain(t, body, "ForeignSecret")
	})
}

func TestBillPayTagsFieldInlineFullPageAndUniqueIDs(t *testing.T) {
	b := newBillEnv(t, defaultBillNow(t))
	en := b.tr("en")
	b1 := newPayTagsBill(b, "Phone")
	b2 := newPayTagsBill(b, "Power")
	for _, bill := range []bills.Bill{b1, b2} {
		for _, htmx := range []bool{true, false} {
			b.call("en", http.MethodGet, "/bills/"+bill.ID+"/pay", nil, htmx, http.StatusOK, func(t testing.TB, _ *http.Response, body string) {
				mustContain(t, body,
					`id="bill-pay-tags-`+bill.ID+`"`,
					`name="tags"`,
					`list="bill-pay-tags-suggestions-`+bill.ID+`"`,
					`id="bill-pay-tags-suggestions-`+bill.ID+`"`,
					`id="bill-pay-tags-hint-`+bill.ID+`"`,
					`aria-describedby="bill-pay-tags-hint-`+bill.ID+`"`,
					esc(en.T("form.tags_label")),
					esc(en.T("form.tags_hint")),
					esc(en.T("form.tags_placeholder")))
				// Order: Note, then Tags, then Project.
				note := strings.Index(body, `id="bill-pay-note-`+bill.ID+`"`)
				tags := strings.Index(body, `id="bill-pay-tags-`+bill.ID+`"`)
				project := strings.Index(body, `id="bill-pay-project-`+bill.ID+`"`)
				if !(note >= 0 && note < tags && tags < project) {
					t.Errorf("field order note=%d tags=%d project=%d", note, tags, project)
				}
				mustNotContain(t, body, `id="bill-pay-tags-`+map[string]string{b1.ID: b2.ID, b2.ID: b1.ID}[bill.ID]+`"`)
			})
		}
	}
	// Both flows save tags.
	b.call("en", http.MethodPost, "/bills/"+b1.ID+"/pay", payTagsForm(b.catID, "inline"), true, http.StatusOK, nil)
	b.call("en", http.MethodPost, "/bills/"+b2.ID+"/pay", payTagsForm(b.catID, "fullpage"), false, http.StatusSeeOther, nil)
	seen := map[string]bool{}
	for _, names := range entryTagNames(t, b) {
		for _, n := range names {
			seen[n] = true
		}
	}
	if !seen["inline"] || !seen["fullpage"] {
		t.Errorf("saved tags = %v, want inline and fullpage", seen)
	}
}

func TestBillPayTagsFieldTamil(t *testing.T) {
	b := newBillEnv(t, defaultBillNow(t))
	ta := b.tr("ta")
	bill := newPayTagsBill(b, "Phone")
	for _, htmx := range []bool{true, false} {
		b.call("ta", http.MethodGet, "/bills/"+bill.ID+"/pay", nil, htmx, http.StatusOK, func(t testing.TB, _ *http.Response, body string) {
			mustContain(t, body,
				esc(ta.T("form.tags_label")),
				esc(ta.T("form.tags_hint")),
				esc(ta.T("form.tags_placeholder")),
				esc(ta.T("form.tags_suggestions")))
		})
	}
}

// createOtherAccount adds a second account and returns its id.
func createOtherAccount(t *testing.T, b *billEnv) string {
	t.Helper()
	col, err := b.app.FindCollectionByNameOrId("accounts")
	if err != nil {
		t.Fatal(err)
	}
	rec := core.NewRecord(col)
	rec.Set("name", "Other Account")
	rec.Set("type", "personal")
	if err := b.app.Save(rec); err != nil {
		t.Fatal(err)
	}
	return rec.Id
}
