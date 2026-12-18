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

// NS-071: the server marks which forms keep drafts in the browser (data-draft),
// renders the hidden draft bar with the four approved strings, and gives the page
// an opaque account scope. The behaviour itself is in app.js.

var draftBarIDRe = regexp.MustCompile(`id="(draft-(?:restored|cleared)-[^"]+)"`)

func draftNames(body string) []string {
	var names []string
	for _, m := range regexp.MustCompile(`data-draft="([^"]+)"`).FindAllStringSubmatch(body, -1) {
		names = append(names, m[1])
	}
	return names
}

func mustDraftNames(t testing.TB, body string, want ...string) {
	t.Helper()
	got := draftNames(body)
	if strings.Join(got, ",") != strings.Join(want, ",") {
		t.Errorf("data-draft names = %v, want %v", got, want)
	}
	if bars := strings.Count(body, "data-draft-bar"); bars != len(want) {
		t.Errorf("draft bars = %d, want %d", bars, len(want))
	}
	seen := map[string]bool{}
	for _, m := range draftBarIDRe.FindAllStringSubmatch(body, -1) {
		if seen[m[1]] {
			t.Errorf("duplicate id %q", m[1])
		}
		seen[m[1]] = true
	}
	if len(seen) != 2*len(want) {
		t.Errorf("draft bar ids = %d, want %d", len(seen), 2*len(want))
	}
}

func mustNoDraft(t testing.TB, body string) {
	t.Helper()
	mustNotContain(t, body, `data-draft="`, "data-draft-bar", "data-draft-clear-on-success")
}

func TestDraftAddPageMarksExpenseAndQuickAddForms(t *testing.T) {
	d := newDupEnv(t, "rules")
	d.get("en", "/add", nil, http.StatusOK, func(t testing.TB, body string) {
		mustDraftNames(t, body, "add", "add")
		// Only the form that saves clears the draft on success; /parse only proposes.
		if n := strings.Count(body, "data-draft-clear-on-success"); n != 1 {
			t.Errorf("clear-on-success marks = %d, want 1", n)
		}
		quick := body[strings.Index(body, `id="quick-add"`):strings.Index(body, `id="quick-suggest"`)]
		mustNotContain(t, quick, "data-draft-clear-on-success")
		mustContain(t, quick, `data-draft="add"`)
		wrap := formWrap(t, body)
		mustContain(t, wrap, `data-draft="add" data-draft-clear-on-success`)
	})
}

func TestDraftAddPageWithoutQuickAddHasOneForm(t *testing.T) {
	d := newDupEnv(t, "none")
	d.get("en", "/add", nil, http.StatusOK, func(t testing.TB, body string) {
		mustDraftNames(t, body, "add")
	})
}

func TestDraftDuplicateFormHasNone(t *testing.T) {
	for _, mode := range []string{"rules", "none"} {
		d := newDupEnv(t, mode)
		src := d.entry(ledger.Input{Amount: "80", OccurredOn: "2026-12-03", Note: "tea"})
		d.get("en", "/add?from="+src.ID, nil, http.StatusOK, func(t testing.TB, body string) {
			mustNoDraft(t, body)
			mustContain(t, body, "data-select-on-load")
		})
		// The plain Add page next to it still takes part.
		d.get("en", "/add", nil, http.StatusOK, func(t testing.TB, body string) {
			mustContain(t, body, `data-draft="add"`)
		})
	}
}

func TestDraftValidationResponseKeepsDraftMarks(t *testing.T) {
	d := newDupEnv(t, "rules")
	d.do("en", http.MethodPost, "/expenses", url.Values{"amount": {""}, "note": {"typed"}},
		map[string]string{"HX-Request": "true"}, http.StatusUnprocessableEntity, func(t testing.TB, body string) {
			mustContain(t, body, `data-draft="add" data-draft-clear-on-success`, `value="typed"`)
		})
}

func TestDraftOtherFormsHaveNone(t *testing.T) {
	d := newDupEnv(t, "rules")
	src := d.entry(ledger.Input{Amount: "80", OccurredOn: "2026-12-03", Note: "tea"})
	for _, path := range []string{
		"/expenses/" + src.ID + "/edit", "/settings", "/categories", "/tags",
		"/projects", "/data", "/summary", "/trash", "/",
	} {
		d.get("en", path, nil, http.StatusOK, func(t testing.TB, body string) {
			t.Helper()
			mustNoDraft(t, body)
		})
		d.get("en", path, map[string]string{"HX-Request": "true"}, http.StatusOK, func(t testing.TB, body string) {
			mustNoDraft(t, body)
		})
	}
}

// The bill Edit form takes no part; the Bills page around it still carries the Add bill form.
func TestDraftBillEditFormHasNone(t *testing.T) {
	d := newDupEnv(t, "rules")
	bill, err := d.bsvc.Create(t.Context(), d.acc, bills.Input{Name: "Phone", Amount: "499", Cycle: bills.CycleMonthly, DueDate: "2026-12-12", CategoryID: d.food})
	if err != nil {
		t.Fatal(err)
	}
	d.get("en", "/bills/"+bill.ID+"/edit", nil, http.StatusOK, func(t testing.TB, body string) {
		mustDraftNames(t, body, "bill-new")
		edit := body[strings.Index(body, "bill-row-editing"):]
		mustNotContain(t, edit[:strings.Index(edit, "</form>")], "data-draft")
	})
	d.get("en", "/bills/"+bill.ID+"/edit", map[string]string{"HX-Request": "true"}, http.StatusOK, func(t testing.TB, body string) {
		mustNoDraft(t, body)
	})
}

func TestDraftSignInPageHasNoMarksOrScope(t *testing.T) {
	d := newDupEnv(t, "rules")
	runLang(t, d.app, "login", langCall{method: http.MethodGet, url: "/login", status: http.StatusOK, check: func(t testing.TB, _ *http.Response, body string) {
		mustNoDraft(t, body)
		mustNotContain(t, body, "data-draft-scope")
	}})
}

func TestDraftBillFormsAndUniqueIDs(t *testing.T) {
	d := newDupEnv(t, "rules")
	mk := func(name string) bills.Bill {
		b, err := d.bsvc.Create(t.Context(), d.acc, bills.Input{Name: name, Amount: "499", Cycle: bills.CycleMonthly, DueDate: "2026-12-12", CategoryID: d.food})
		if err != nil {
			t.Fatal(err)
		}
		return b
	}
	one, two := mk("Phone"), mk("Water")
	d.get("en", "/bills", nil, http.StatusOK, func(t testing.TB, body string) {
		mustDraftNames(t, body, "bill-new")
		mustContain(t, body, `data-draft="bill-new"`, `data-draft-clear-on-success`)
		mustNotContain(t, body, `data-draft="bill-pay-`)
	})
	var idsByBill []string
	for _, b := range []bills.Bill{one, two} {
		for _, htmx := range []bool{false, true} {
			hdr := map[string]string(nil)
			if htmx {
				hdr = map[string]string{"HX-Request": "true"}
			}
			d.get("en", "/bills/"+b.ID+"/pay", hdr, http.StatusOK, func(t testing.TB, body string) {
				mustContain(t, body, `data-draft="bill-pay-`+b.ID+`"`, `data-draft-clear-on-success`,
					`id="draft-restored-bill-pay-`+b.ID+`"`, `id="draft-cleared-bill-pay-`+b.ID+`"`)
				// Inline and full page each carry exactly this one form.
				mustDraftNames(t, body, "bill-pay-"+b.ID)
			})
		}
		idsByBill = append(idsByBill, `draft-restored-bill-pay-`+b.ID)
	}
	if idsByBill[0] == idsByBill[1] {
		t.Error("two bills share a draft bar id")
	}
}

func TestDraftScopeIsAccountIDNotEmail(t *testing.T) {
	d := newDupEnv(t, "rules")
	d.get("en", "/add", nil, http.StatusOK, func(t testing.TB, body string) {
		mustContain(t, body, `<body data-draft-scope="`+d.acc+`"`)
		scope := regexp.MustCompile(`data-draft-scope="([^"]*)"`).FindStringSubmatch(body)
		if len(scope) != 2 || scope[1] == "" || strings.Contains(scope[1], "@") {
			t.Errorf("scope = %q, want a non-empty account id without @", scope)
		}
		mustNotContain(t, body, `data-draft-scope="`+testConfig().UserEmail)
	})
}

func TestDraftStringsInEnglishAndTamil(t *testing.T) {
	d := newDupEnv(t, "rules")
	want := map[string][4]string{
		"en": {"Your unsaved entry was restored.", "Clear form", "Form cleared.", "Undo"},
		"ta": {"சேமிக்கப்படாத உங்கள் பதிவு மீட்டெடுக்கப்பட்டது.", "படிவத்தை அழி", "படிவம் அழிக்கப்பட்டது.", "செயல்தவிர்"},
	}
	keys := [4]string{"form.draft_restored", "form.draft_clear", "form.draft_cleared_status", "form.draft_undo"}
	for lang, strs := range want {
		tr := d.tr(lang)
		for i, k := range keys {
			if got := tr.T(k); got != strs[i] {
				t.Errorf("%s %s = %q, want %q", lang, k, got, strs[i])
			}
		}
		d.get(lang, "/add", nil, http.StatusOK, func(t testing.TB, body string) {
			mustContain(t, body, `role="status" data-draft-restored hidden>`+esc(strs[0]), `data-draft-clear>`+esc(strs[1]),
				`role="status" data-draft-cleared hidden>`+esc(strs[2]), `data-draft-undo>`+esc(strs[3]))
		})
	}
}

// dateInputTag returns the <input> tag of the named date field.
func dateInputTag(t testing.TB, body, name string) string {
	t.Helper()
	m := regexp.MustCompile(`(?s)<input[^>]*name="` + name + `"[^>]*>`).FindString(body)
	if m == "" {
		t.Fatalf("no input named %q", name)
	}
	return m
}

// data-draft-default marks a date that is only the form's plain default (today), so
// a draft may restore a date the owner changed. Typed and parsed dates never carry it.
func TestDraftDateDefaultMarkOnBlankForms(t *testing.T) {
	d := newDupEnv(t, "rules")
	bill, err := d.bsvc.Create(t.Context(), d.acc, bills.Input{Name: "Phone", Amount: "499", Cycle: bills.CycleMonthly, DueDate: "2026-12-12", CategoryID: d.food})
	if err != nil {
		t.Fatal(err)
	}
	d.get("en", "/add", nil, http.StatusOK, func(t testing.TB, body string) {
		mustContain(t, dateInputTag(t, body, "occurred_on"), "data-draft-default", `value="2026-12-10"`)
	})
	d.get("en", "/bills", nil, http.StatusOK, func(t testing.TB, body string) {
		mustContain(t, dateInputTag(t, body, "due_date"), "data-draft-default", `value="2026-12-10"`)
	})
	for _, hdr := range []map[string]string{nil, {"HX-Request": "true"}} {
		d.get("en", "/bills/"+bill.ID+"/pay", hdr, http.StatusOK, func(t testing.TB, body string) {
			mustContain(t, dateInputTag(t, body, "occurred_on"), "data-draft-default", `value="2026-12-10"`)
		})
	}
	// Forms that take no part carry no mark.
	src := d.entry(ledger.Input{Amount: "80", OccurredOn: "2026-12-03"})
	d.get("en", "/add?from="+src.ID, nil, http.StatusOK, func(t testing.TB, body string) {
		mustNotContain(t, body, "data-draft-default")
	})
	d.get("en", "/expenses/"+src.ID+"/edit", nil, http.StatusOK, func(t testing.TB, body string) {
		mustNotContain(t, body, "data-draft-default")
	})
}

func TestDraftDateDefaultMarkOnParseAndErrors(t *testing.T) {
	d := newDupEnv(t, "rules")
	hx := map[string]string{"HX-Request": "true"}
	parse := func(text string) url.Values { return url.Values{"text": {text}} }
	d.do("en", http.MethodPost, "/parse", parse("250 tea"), hx, http.StatusOK, func(t testing.TB, body string) {
		tag := dateInputTag(t, body, "occurred_on")
		mustContain(t, tag, `value="2026-12-10"`, "data-draft-default")
	})
	d.do("en", http.MethodPost, "/parse", parse("250 tea ^yesterday"), hx, http.StatusOK, func(t testing.TB, body string) {
		tag := dateInputTag(t, body, "occurred_on")
		mustContain(t, tag, `value="2026-12-09"`)
		mustNotContain(t, tag, "data-draft-default")
	})
	// A validation re-render shows the typed date and carries no mark.
	d.do("en", http.MethodPost, "/expenses", url.Values{"amount": {""}, "occurred_on": {"2026-12-10"}}, hx, http.StatusUnprocessableEntity, func(t testing.TB, body string) {
		mustNotContain(t, dateInputTag(t, body, "occurred_on"), "data-draft-default")
	})
	d.do("en", http.MethodPost, "/bills", url.Values{"name": {""}, "due_date": {"2026-12-10"}}, hx, http.StatusUnprocessableEntity, func(t testing.TB, body string) {
		mustNotContain(t, dateInputTag(t, body, "due_date"), "data-draft-default")
	})
	bill, err := d.bsvc.Create(t.Context(), d.acc, bills.Input{Name: "Phone", Amount: "499", Cycle: bills.CycleMonthly, DueDate: "2026-12-12", CategoryID: d.food})
	if err != nil {
		t.Fatal(err)
	}
	d.do("en", http.MethodPost, "/bills/"+bill.ID+"/pay", url.Values{"amount": {""}, "occurred_on": {"2026-12-10"}, "due": {"2026-12-12"}}, hx, http.StatusUnprocessableEntity, func(t testing.TB, body string) {
		mustNotContain(t, dateInputTag(t, body, "occurred_on"), "data-draft-default")
	})
}

func ledgerFilterFormSlice(t testing.TB, body string) string {
	t.Helper()
	start := strings.Index(body, `<form`)
	for start >= 0 {
		if strings.Contains(body[start:min(len(body), start+200)], `id="ledger-filter-form"`) {
			end := strings.Index(body[start:], "</form>")
			if end < 0 {
				t.Fatalf("unterminated #ledger-filter-form")
			}
			return body[start : start+end+len("</form>")]
		}
		next := strings.Index(body[start+5:], `<form`)
		if next < 0 {
			break
		}
		start = start + 5 + next
	}
	t.Fatalf("#ledger-filter-form not found")
	return ""
}

func TestDraftLedgerFilterFormMarksAndDefaults(t *testing.T) {
	clocks := []struct {
		name, now, wantFrom, wantTo string
	}{
		{"mid-month", "2026-12-10 10:00", "2026-12-01", "2026-12-31"},
		{"31st December", "2026-12-31 23:30", "2026-12-01", "2026-12-31"},
		{"31st January", "2026-01-31 12:00", "2026-01-01", "2026-01-31"},
		{"leap February", "2024-02-29 10:00", "2024-02-01", "2024-02-29"},
		{"non-leap February", "2025-02-15 10:00", "2025-02-01", "2025-02-28"},
	}
	for _, clk := range clocks {
		t.Run(clk.name, func(t *testing.T) {
			e := ledgerAt(t, clk.now)
			for _, path := range []string{"/ledger", "/ledger?f=1&from=2024-01-01&to=2024-01-31"} {
				e.call("en", http.MethodGet, path, nil, false, http.StatusOK, func(t testing.TB, _ *http.Response, body string) {
					mustDraftNames(t, body, "ledger-filter")
					form := ledgerFilterFormSlice(t, body)
					mustContain(t, form,
						`data-draft="ledger-filter"`,
						`data-draft-apply`,
						`data-draft-no-esc`,
						`data-default-from="`+clk.wantFrom+`"`,
						`data-default-to="`+clk.wantTo+`"`,
						`id="draft-restored-ledger-filter"`,
						`id="draft-cleared-ledger-filter"`,
						`name="min"`,
						`name="max"`,
					)
					mustNotContain(t, form, "data-draft-clear-on-success")
					barIdx := strings.Index(form, "data-draft-bar")
					rangeIdx := strings.Index(form, `id="ledger-range-fields"`)
					if barIdx < 0 || rangeIdx < 0 || barIdx > rangeIdx {
						t.Errorf("draft bar (%d) must appear inside form before range fields (%d)", barIdx, rangeIdx)
					}
				})
			}
		})
	}
}

func TestDraftLedgerStringsInEnglishAndTamil(t *testing.T) {
	d := newDupEnv(t, "rules")
	for _, lang := range []string{"en", "ta"} {
		tr := d.tr(lang)
		d.get(lang, "/ledger", nil, http.StatusOK, func(t testing.TB, body string) {
			form := ledgerFilterFormSlice(t, body)
			mustContain(t, form,
				`role="status" data-draft-restored hidden>`+esc(tr.T("form.draft_restored")),
				`data-draft-clear>`+esc(tr.T("form.draft_clear")),
				`role="status" data-draft-cleared hidden>`+esc(tr.T("form.draft_cleared_status")),
				`data-draft-undo>`+esc(tr.T("form.draft_undo")),
			)
		})
	}
}
