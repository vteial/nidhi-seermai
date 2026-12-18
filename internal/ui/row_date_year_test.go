package ui_test

import (
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"testing"

	"github.com/vteial/nidhi-seermai/internal/bills"
	"github.com/vteial/nidhi-seermai/internal/i18n"
	"github.com/vteial/nidhi-seermai/internal/ledger"
	"github.com/vteial/nidhi-seermai/internal/ui"
)

// TestFormatDateLongEnglishAndTamil checks the long row date for a December
// and a January date, with the year always present.
func TestFormatDateLongEnglishAndTamil(t *testing.T) {
	bundle, err := i18n.New(nil)
	if err != nil {
		t.Fatal(err)
	}
	cases := []struct{ lang, in, want string }{
		{"en", "2026-12-12", "12 Dec 2026"},
		{"en", "2027-01-05", "5 Jan 2027"},
		{"ta", "2026-12-12", "12 டிச 2026"},
		{"ta", "2027-01-05", "5 ஜன 2027"},
	}
	for _, c := range cases {
		if got := ui.FormatDateLongForTest(bundle.Translator(c.lang), c.in); got != c.want {
			t.Errorf("%s %s = %q, want %q", c.lang, c.in, got, c.want)
		}
	}
}

// yearlessDateRE matches "12 Dec" or "12 டிச" not followed by a year.
func hasYearlessRowDate(tr *i18n.Translator, meta string) bool {
	for m := 1; m <= 12; m++ {
		mon := tr.T("month.short." + twoDigits(m))
		re := regexp.MustCompile(`\b\d{1,2} ` + regexp.QuoteMeta(mon) + `\b( \d{4})?`)
		for _, hit := range re.FindAllStringSubmatch(meta, -1) {
			if hit[1] == "" {
				return true
			}
		}
	}
	return false
}

func twoDigits(n int) string {
	if n < 10 {
		return "0" + string(rune('0'+n))
	}
	return "1" + string(rune('0'+n-10))
}

var metaSpanRE = regexp.MustCompile(`(?s)<(?:span class="expense-meta muted"|div class="card-row-meta muted")>(.*?)</(?:span|div)>`)

// TestRowDateWithYearOnEveryList asserts the long date in the visible meta line
// and in the aria labels on Add Recent, the Dashboard Recent card, bill payment
// history, Project latest entries, Trash and the Ledger (hidden date).
func TestRowDateWithYearOnEveryList(t *testing.T) {
	b := newBillEnv(t, defaultBillNow(t))
	food := getSeededCategoryID(t, b.app, b.acc, "Food & Dining")
	dec := b.addEntry(food, "250", "2026-12-04", "dec-row")
	jan := b.addEntry(food, "125", "2027-01-05", "jan-row")
	proj, err := b.lsvc.CreateProject(t.Context(), b.acc, ledger.ProjectInput{Name: "Year Proj"})
	if err != nil {
		t.Fatal(err)
	}
	inProj, err := b.lsvc.Create(t.Context(), b.acc, b.userID(), ledger.Input{Amount: "90", CategoryID: food, OccurredOn: "2026-12-08", Note: "proj-row", ProjectID: proj.ID})
	if err != nil {
		t.Fatal(err)
	}
	gone := b.addEntry(food, "60", "2026-12-02", "gone-row")
	if _, err := b.lsvc.SoftDelete(t.Context(), b.acc, gone.ID); err != nil {
		t.Fatal(err)
	}
	bill := b.createBill(bills.Input{Name: "Year Rent", Amount: "1500", Cycle: bills.CycleMonthly, DueDate: "2026-12-15"})
	b.call("en", http.MethodPost, "/bills/"+bill.ID+"/pay", url.Values{
		"amount": {"1500"}, "category_id": {b.catID}, "occurred_on": {"2026-12-10"}, "note": {"rent-pay"}, "due": {"2026-12-15"},
	}, true, http.StatusOK, nil)

	for _, lang := range []string{"en", "ta"} {
		tr := b.tr(lang)
		decLong, janLong := formatDateLongTest(tr, "2026-12-04"), formatDateLongTest(tr, "2027-01-05")
		noYear := func(t testing.TB, area, html string) {
			t.Helper()
			for _, m := range metaSpanRE.FindAllStringSubmatch(html, -1) {
				if hasYearlessRowDate(tr, m[1]) {
					t.Errorf("%s %s: year-less date in meta line %q", lang, area, strings.TrimSpace(m[1]))
				}
			}
		}
		label := func(key, amt, cat, long string) string {
			return `aria-label="` + esc(tr.T(key, "amount", amt, "category", cat, "date", long)) + `"`
		}
		// Add Recent: flat, long date, labels with the year.
		b.call(lang, http.MethodGet, "/add", nil, false, http.StatusOK, func(t testing.TB, _ *http.Response, body string) {
			recent := body[strings.Index(body, `id="recent-list"`):]
			row := extractExpenseRowHTML(t, recent, dec.ID)
			mustContain(t, row, ">"+esc(decLong), label("expense.edit_aria", "₹250", "Food & Dining", decLong), label("expense.delete_aria", "₹250", "Food & Dining", decLong))
			mustContain(t, extractExpenseRowHTML(t, recent, jan.ID), ">"+esc(janLong))
			noYear(t, "add recent", recent)
			mustNotContain(t, recent, "<h3", "ledger-date-heading")
		})
		// Dashboard Recent card.
		b.call(lang, http.MethodGet, "/", nil, false, http.StatusOK, func(t testing.TB, _ *http.Response, body string) {
			_, cards := dashCards(body)
			rec := cards["dashboard-recent-heading"]
			mustContain(t, rec, esc(decLong), esc(janLong))
			noYear(t, "dashboard recent", rec)
		})
		// Bill payment history.
		payLong := formatDateLongTest(tr, "2026-12-10")
		b.call(lang, http.MethodGet, "/bills/"+bill.ID, nil, false, http.StatusOK, func(t testing.TB, _ *http.Response, body string) {
			mustContain(t, body, esc(payLong), `aria-label="`+esc(tr.T("bills.undo_payment_aria", "amount", "₹1,500", "date", payLong))+`"`)
			noYear(t, "bill history", body[strings.Index(body, "rent-pay")-400:strings.Index(body, "rent-pay")+50])
		})
		// Project latest entries.
		projLong := formatDateLongTest(tr, "2026-12-08")
		b.call(lang, http.MethodGet, "/projects/"+proj.ID, nil, false, http.StatusOK, func(t testing.TB, _ *http.Response, body string) {
			i := strings.Index(body, "proj-row")
			mustContain(t, body[i-500:i+50], esc(projLong))
			noYear(t, "project latest", body[i-500:i+50])
			_ = inProj
		})
		// Trash: expense date has the year, the aria label too; "Deleted on" stays short.
		goneLong := formatDateLongTest(tr, "2026-12-02")
		b.call(lang, http.MethodGet, "/trash", nil, false, http.StatusOK, func(t testing.TB, _ *http.Response, body string) {
			row := extractTrashRowHTML(t, body, gone.ID)
			mustContain(t, row, ">"+esc(goneLong), `aria-label="`+esc(tr.T("trash.restore_aria", "amount", "₹60", "category", "Food & Dining", "date", goneLong))+`"`)
		})
		// Ledger: date hidden on the row, label carries the year.
		b.call(lang, http.MethodGet, "/ledger?month=2026-12", nil, false, http.StatusOK, func(t testing.TB, _ *http.Response, body string) {
			row := extractExpenseRowHTML(t, body, dec.ID)
			mustNotContain(t, row, ">"+esc(decLong))
			mustContain(t, row, label("expense.edit_aria", "₹250", "Food & Dining", decLong), label("expense.duplicate_aria", "₹250", "Food & Dining", decLong))
		})
	}
}
