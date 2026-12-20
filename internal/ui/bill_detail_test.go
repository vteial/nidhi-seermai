package ui_test

import (
	"context"
	"errors"
	"fmt"
	stdhtml "html"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"testing"

	"github.com/pocketbase/dbx"
	"github.com/pocketbase/pocketbase/core"
	"github.com/vteial/nidhi-seermai/internal/bills"
	"github.com/vteial/nidhi-seermai/internal/ledger"
	"github.com/vteial/nidhi-seermai/internal/money"
	"github.com/vteial/nidhi-seermai/internal/ui"
)

var titleTagRE = regexp.MustCompile(`(?s)<title>(.*?)</title>`)

func TestBillDetailAuthIsolationAndNotFound(t *testing.T) {
	b := newBillEnv(t, defaultBillNow(t))
	billA := b.createBill(bills.Input{
		Name:    "Secret Fiber A",
		Amount:  "1299",
		Cycle:   bills.CycleMonthly,
		DueDate: "2026-12-15",
		Note:    "account A secret note",
	})
	if _, err := b.lsvc.Create(t.Context(), b.acc, b.acc, ledger.Input{
		Amount:     "1299",
		CategoryID: b.catID,
		OccurredOn: "2026-12-01",
		Note:       "account A secret payment",
		BillID:     billA.ID,
	}); err != nil {
		// Create needs the user id; find seeded user id.
		usr, uerr := b.app.FindAuthRecordByEmail("users", testConfig().UserEmail)
		if uerr != nil {
			t.Fatal(uerr)
		}
		if _, err := b.lsvc.Create(t.Context(), b.acc, usr.Id, ledger.Input{
			Amount:     "1299",
			CategoryID: b.catID,
			OccurredOn: "2026-12-01",
			Note:       "account A secret payment",
			BillID:     billA.ID,
		}); err != nil {
			t.Fatal(err)
		}
	}

	// Signed-out redirects to /login?next=..., and htmx gets 401 HX-Redirect.
	runLang(t, b.app, "signed out GET /bills/{id}", langCall{
		method: http.MethodGet, url: "/bills/" + billA.ID, status: http.StatusSeeOther,
		check: func(t testing.TB, res *http.Response, _ string) {
			if loc := res.Header.Get("Location"); !strings.HasPrefix(loc, "/login") {
				t.Errorf("Location = %q, want /login prefix", loc)
			}
		},
	})
	runLang(t, b.app, "signed out htmx GET /bills/{id}", langCall{
		method: http.MethodGet, url: "/bills/" + billA.ID, status: http.StatusUnauthorized,
		headers: map[string]string{"HX-Request": "true"},
		check: func(t testing.TB, res *http.Response, _ string) {
			if got := res.Header.Get("HX-Redirect"); got != "/login" {
				t.Errorf("HX-Redirect = %q, want /login", got)
			}
		},
	})

	// Cross-origin Skip from detail page is refused (403).
	runLang(t, b.app, "cross-origin Skip return=detail", langCall{
		method: http.MethodPost, url: "/bills/" + billA.ID + "/skip",
		cookie:  b.cookie("en"),
		headers: map[string]string{"Origin": "https://evil.example.invalid", "Sec-Fetch-Site": "cross-site"},
		form:    url.Values{"due": {"2026-12-15"}, "return": {"detail"}},
		status:  http.StatusForbidden,
	})

	// Second account cannot view billA, deleted bill, or unknown id; 404 leaks nothing.
	_, tokB := createSecondAccountUser(t, b.app)
	cookieB := ui.SessionCookieName + "=" + tokB + "; lang=en"
	tr := b.tr("en")

	deletedBill := b.createBill(bills.Input{
		Name:    "Deleted Secret Bill",
		Amount:  "500",
		Cycle:   bills.CycleMonthly,
		DueDate: "2026-12-20",
	})
	if _, err := b.svc.SoftDelete(t.Context(), b.acc, deletedBill.ID); err != nil {
		t.Fatal(err)
	}

	for _, tc := range []struct {
		name   string
		path   string
		cookie string
	}{
		{"other account bill", "/bills/" + billA.ID, cookieB},
		{"deleted bill", "/bills/" + deletedBill.ID, b.cookie("en")},
		{"unknown bill", "/bills/unknown999", b.cookie("en")},
	} {
		runLang(t, b.app, tc.name, langCall{
			method: http.MethodGet, url: tc.path, cookie: tc.cookie, status: http.StatusNotFound,
			check: func(t testing.TB, _ *http.Response, body string) {
				mustContain(t, body, tr.T("error.bill.not_found"))
				mustNotContain(t, body, billA.Name, deletedBill.Name, "account A secret note", "account A secret payment")
			},
		})
	}
}

func TestBillDetailFactsSummaryLifecycleAndActions(t *testing.T) {
	b := newBillEnv(t, defaultBillNow(t))
	tr := b.tr("en")

	// 1. Active recurring bill with no payments yet.
	recurring := b.createBill(bills.Input{
		Name:          "Home Fiber",
		Amount:        "1049",
		CategoryID:    b.catID,
		PaymentMethod: "upi",
		Cycle:         bills.CycleMonthly,
		DueDate:       "2026-12-15",
		Note:          "Unlimited plan",
	})

	b.call("en", http.MethodGet, "/bills/"+recurring.ID, nil, false, http.StatusOK, func(t testing.TB, _ *http.Response, body string) {
		mustContain(t, body,
			`>Home Fiber</h1>`,
			`bill-badge-due-soon`,
			esc(tr.T("bills.status_due_soon")),
			`href="/bills"`, esc(tr.T("bills.back")),
			esc(tr.T("form.amount")), `₹1,049`,
			esc(tr.T("bills.cycle_label")), esc(tr.T("bills.cycle.monthly")),
			esc(tr.T("form.category")), esc("Bills & Utilities"),
			esc(tr.T("bills.due_date_label")),
			esc(tr.T("form.payment_method")), esc(tr.T("payment.upi")),
			esc(tr.T("form.note")), `Unlimited plan`,
			esc(tr.T("bills.summary_count")), `>0<`,
			esc(tr.T("bills.summary_total")), `₹0`,
			esc(tr.T("bills.history_heading")),
			esc(tr.T("bills.history_empty")),
			`href="/bills/`+recurring.ID+`/pay"`, esc(tr.T("bills.mark_paid")),
			`aria-label="`+esc(tr.T("bills.mark_paid_aria", "name", recurring.Name))+`"`,
			`action="/bills/`+recurring.ID+`/skip"`, esc(tr.T("bills.skip")),
			`aria-label="`+esc(tr.T("bills.skip_aria", "name", recurring.Name))+`"`,
		)
		mustNotContain(t, body,
			esc(tr.T("bills.summary_last")),
			"/edit", "/pause", "/resume", "/delete",
		)
		if got := billDetailDueDateText(t, body, esc(tr.T("bills.due_date_label"))); got != "15 Dec 2026" {
			t.Errorf("due-date dd = %q, want %q", got, "15 Dec 2026")
		}
		payLink := extractTagBySubstr(t, body, "<a", "</a>", `href="/bills/`+recurring.ID+`/pay"`)
		mustNotContain(t, payLink, "hx-get")
	})

	// 2. Pay twice through the real Mark paid route with different amounts & dates.
	b.call("en", http.MethodPost, "/bills/"+recurring.ID+"/pay", url.Values{
		"amount":         {"1049"},
		"category_id":    {b.catID},
		"occurred_on":    {"2026-12-08"},
		"payment_method": {"upi"},
		"note":           {"Dec cycle"},
		"due":            {"2026-12-15"},
	}, true, http.StatusOK, nil)

	b.call("en", http.MethodPost, "/bills/"+recurring.ID+"/pay", url.Values{
		"amount":         {"1200.50"},
		"category_id":    {b.catID},
		"occurred_on":    {"2026-12-10"},
		"payment_method": {"card"},
		"note":           {"Jan advance"},
		"due":            {"2027-01-15"},
	}, true, http.StatusOK, nil)

	hist, err := b.lsvc.ListByBill(t.Context(), b.acc, recurring.ID, "", 0)
	if err != nil || len(hist.Entries) != 2 {
		t.Fatalf("ListByBill after 2 pays = %+v, err=%v", hist, err)
	}
	newerPay := hist.Entries[0]
	olderPay := hist.Entries[1]

	b.call("en", http.MethodGet, "/bills/"+recurring.ID, nil, false, http.StatusOK, func(t testing.TB, _ *http.Response, body string) {
		mustContain(t, body,
			esc(tr.T("bills.summary_count")), `>2<`,
			esc(tr.T("bills.summary_total")), `₹2,249.50`,
			esc(tr.T("bills.summary_last")), `<span class="bill-summary-value">10 Dec 2026</span>`,
			`₹1,200.50`, `Jan advance`,
			`₹1,049`, `Dec cycle`,
		)
		mustNotContain(t, body, esc(tr.T("bills.history_empty")))
		// Newest first.
		posNew := strings.Index(body, "Jan advance")
		posOld := strings.Index(body, "Dec cycle")
		if posNew < 0 || posOld < 0 || posNew >= posOld {
			t.Errorf("history order invalid: posNew=%d posOld=%d", posNew, posOld)
		}
		// No Edit, Delete, or Receipt controls anywhere in history; Undo payment appears only on the newest payment row.
		histIdx := strings.Index(body, `id="bill-history-rows"`)
		if histIdx < 0 {
			t.Fatal("missing #bill-history-rows")
		}
		mustNotContain(t, body[histIdx:], "/expenses/", "hx-delete", "Receipt")
		mustContain(t, body[histIdx:], `/bills/`+recurring.ID+`/payments/`+newerPay.ID+`/undo`)
		mustNotContain(t, body[histIdx:], `/bills/`+recurring.ID+`/payments/`+olderPay.ID+`/undo`)
	})

	// 3. Edit the older linked expense via real PUT /expenses/{id} and see updated amount & total.
	b.call("en", http.MethodPut, "/expenses/"+olderPay.ID, url.Values{
		"amount":         {"1500"},
		"category_id":    {b.catID},
		"occurred_on":    {"2026-12-08"},
		"payment_method": {"upi"},
		"note":           {"Dec revised"},
	}, true, http.StatusOK, nil)

	b.call("en", http.MethodGet, "/bills/"+recurring.ID, nil, false, http.StatusOK, func(t testing.TB, _ *http.Response, body string) {
		mustContain(t, body, `₹1,500`, `Dec revised`, `₹2,700.50`)
		mustNotContain(t, body, `Dec cycle`)
	})

	// 4. Trash the newer expense -> vanishes, count/total drop, Last paid moves to 8 Dec; restore -> returns.
	b.call("en", http.MethodDelete, "/expenses/"+newerPay.ID, nil, true, http.StatusOK, nil)
	b.call("en", http.MethodGet, "/bills/"+recurring.ID, nil, false, http.StatusOK, func(t testing.TB, _ *http.Response, body string) {
		mustContain(t, body, `>1<`, `₹1,500`, `<span class="bill-summary-value">8 Dec 2026</span>`, `Dec revised`)
		mustNotContain(t, body, `Jan advance`, `₹2,700.50`)
	})

	b.call("en", http.MethodPost, "/expenses/"+newerPay.ID+"/restore", url.Values{}, true, http.StatusOK, nil)
	b.call("en", http.MethodGet, "/bills/"+recurring.ID, nil, false, http.StatusOK, func(t testing.TB, _ *http.Response, body string) {
		mustContain(t, body, `>2<`, `₹2,700.50`, `<span class="bill-summary-value">10 Dec 2026</span>`, `Jan advance`, `Dec revised`)
	})

	// 5. One-time bill: active shows Mark paid and NO Skip; paid once shows Settled and history with no Mark paid / Skip.
	onceActive := b.createBill(bills.Input{
		Name:    "Passport Fee",
		Amount:  "1500",
		Cycle:   bills.CycleOnce,
		DueDate: "2026-12-12",
	})
	b.call("en", http.MethodGet, "/bills/"+onceActive.ID, nil, false, http.StatusOK, func(t testing.TB, _ *http.Response, body string) {
		mustContain(t, body, `href="/bills/`+onceActive.ID+`/pay"`, esc(tr.T("bills.mark_paid")))
		mustNotContain(t, body, `/skip`, esc(tr.T("bills.skip")))
	})
	b.call("en", http.MethodPost, "/bills/"+onceActive.ID+"/pay", url.Values{
		"amount":      {"1500"},
		"category_id": {b.catID},
		"occurred_on": {"2026-12-10"},
		"note":        {"Passport office"},
		"due":         {"2026-12-12"},
	}, true, http.StatusOK, nil)
	b.call("en", http.MethodGet, "/bills/"+onceActive.ID, nil, false, http.StatusOK, func(t testing.TB, _ *http.Response, body string) {
		mustContain(t, body, `bill-badge-settled`, esc(tr.T("bills.status_settled")), `>1<`, `₹1,500`, `<span class="bill-summary-value">10 Dec 2026</span>`, `Passport office`, `/bills/`+onceActive.ID+`/payments/`)
		mustNotContain(t, body, `/bills/`+onceActive.ID+`/pay"`, `/skip`, esc(tr.T("bills.mark_paid")), esc(tr.T("bills.skip")))
	})

	// 6. Plain paused one-time bill shows Paused (never Settled) and no Mark paid / Skip.
	oncePaused := b.createBill(bills.Input{
		Name:    "Paused Permit",
		Amount:  "800",
		Cycle:   bills.CycleOnce,
		DueDate: "2026-12-20",
	})
	if _, err := b.svc.SetActive(t.Context(), b.acc, oncePaused.ID, false); err != nil {
		t.Fatal(err)
	}
	b.call("en", http.MethodGet, "/bills/"+oncePaused.ID, nil, false, http.StatusOK, func(t testing.TB, _ *http.Response, body string) {
		mustContain(t, body, `bill-badge-paused`, esc(tr.T("bills.status_paused")), esc(tr.T("bills.history_empty")))
		mustNotContain(t, body, `bill-badge-settled`, esc(tr.T("bills.status_settled")), `/pay`, `/skip`)
	})
}

func TestBillDetailSkipAndStale(t *testing.T) {
	b := newBillEnv(t, defaultBillNow(t))
	tr := b.tr("en")
	rec := b.createBill(bills.Input{
		Name:    "Water Bill",
		Amount:  "600",
		Cycle:   bills.CycleMonthly,
		DueDate: "2026-12-15",
	})
	paused := b.createBill(bills.Input{
		Name:    "Paused Club",
		Amount:  "300",
		Cycle:   bills.CycleMonthly,
		DueDate: "2026-12-20",
	})
	if _, err := b.svc.SetActive(t.Context(), b.acc, paused.ID, false); err != nil {
		t.Fatal(err)
	}

	// Confirm prompt on detail page matches Bills row SkipConfirm.
	wantConfirm := tr.T("bills.skip_confirm", "name", rec.Name, "date", "15 Jan 2027")
	b.call("en", http.MethodGet, "/bills/"+rec.ID, nil, false, http.StatusOK, func(t testing.TB, _ *http.Response, body string) {
		mustContain(t, body, `hx-confirm="`+esc(wantConfirm)+`"`, `name="return" value="detail"`, `name="due" value="2026-12-15"`)
	})

	// htmx Skip from detail page advances due date, adds 0 history rows, and returns #bill-detail-body with status.
	b.call("en", http.MethodPost, "/bills/"+rec.ID+"/skip", url.Values{
		"due":    {"2026-12-15"},
		"return": {"detail"},
	}, true, http.StatusOK, func(t testing.TB, _ *http.Response, body string) {
		mustContain(t, body,
			`id="bill-detail-body"`,
			esc(tr.T("bills.skipped_status", "name", rec.Name, "date", "15 Jan 2027")),
			`name="due" value="2027-01-15"`,
			`>0<`,
			esc(tr.T("bills.history_empty")),
		)
		if got := billDetailDueDateText(t, body, esc(tr.T("bills.due_date_label"))); got != "15 Jan 2027" {
			t.Errorf("due-date dd = %q, want %q", got, "15 Jan 2027")
		}
		mustNotContain(t, body, "<html", `alert-error`)
	})
	hist, err := b.lsvc.ListByBill(t.Context(), b.acc, rec.ID, "", 0)
	if err != nil || hist.Count != 0 {
		t.Fatalf("expected 0 history rows after Skip, got %+v err=%v", hist, err)
	}

	// Stale Skip with old due returns 422 on #bill-detail-body with bills.stale and keeps 2027-01-15.
	b.call("en", http.MethodPost, "/bills/"+rec.ID+"/skip", url.Values{
		"due":    {"2026-12-15"},
		"return": {"detail"},
	}, true, http.StatusUnprocessableEntity, func(t testing.TB, _ *http.Response, body string) {
		mustContain(t, body, `id="bill-detail-body"`, `class="alert-error"`, esc(tr.T("bills.stale")), `name="due" value="2027-01-15"`)
	})

	// Non-htmx Skip with return=detail redirects 303 back to /bills/{id} and advances due date.
	b.call("en", http.MethodPost, "/bills/"+rec.ID+"/skip", url.Values{
		"due":    {"2027-01-15"},
		"return": {"detail"},
	}, false, http.StatusSeeOther, func(t testing.TB, res *http.Response, _ string) {
		if loc := res.Header.Get("Location"); loc != "/bills/"+rec.ID {
			t.Errorf("Location = %q, want /bills/%s", loc, rec.ID)
		}
	})
	after, err := b.svc.Get(t.Context(), b.acc, rec.ID)
	if err != nil || after.DueDateString() != "2027-02-15" {
		t.Fatalf("due date after non-htmx skip = %q, err=%v", after.DueDateString(), err)
	}

	// Inactive Skip with return=detail returns 422 with error.bill.inactive_pay.
	b.call("en", http.MethodPost, "/bills/"+paused.ID+"/skip", url.Values{
		"due":    {"2026-12-20"},
		"return": {"detail"},
	}, true, http.StatusUnprocessableEntity, func(t testing.TB, _ *http.Response, body string) {
		mustContain(t, body, `id="bill-detail-body"`, `class="alert-error"`, esc(tr.T("error.bill.inactive_pay")))
	})
}

func billDetailDueDateText(t testing.TB, body, label string) string {
	t.Helper()
	re := regexp.MustCompile(`(?s)<dt[^>]*>\s*` + regexp.QuoteMeta(label) + `\s*</dt>\s*<dd[^>]*>(.*?)</dd>`)
	m := re.FindStringSubmatch(body)
	if m == nil {
		t.Fatalf("due-date <dt> not found for label %q", label)
	}
	return stdhtml.UnescapeString(strings.TrimSpace(m[1]))
}

func TestBillDetailDueDateShownOnce(t *testing.T) {
	b := newBillEnv(t, defaultBillNow(t))

	overdue := b.createBill(bills.Input{Name: "Overdue Rent", Amount: "12000", Cycle: bills.CycleMonthly, DueDate: "2026-12-09"})
	dueSoon := b.createBill(bills.Input{Name: "Due Soon Fiber", Amount: "1049", Cycle: bills.CycleMonthly, DueDate: "2026-12-15"})
	upcoming := b.createBill(bills.Input{Name: "Upcoming Phone", Amount: "499", Cycle: bills.CycleMonthly, DueDate: "2026-12-25"})
	paused := b.createBill(bills.Input{Name: "Paused Club", Amount: "300", Cycle: bills.CycleMonthly, DueDate: "2026-12-15"})
	if _, err := b.svc.SetActive(t.Context(), b.acc, paused.ID, false); err != nil {
		t.Fatal(err)
	}
	settled := b.createBill(bills.Input{Name: "Settled Passport", Amount: "1500", Cycle: bills.CycleOnce, DueDate: "2026-12-12"})
	b.call("en", http.MethodPost, "/bills/"+settled.ID+"/pay", url.Values{
		"amount": {"1500"}, "category_id": {b.catID}, "occurred_on": {"2026-12-10"}, "due": {"2026-12-12"},
	}, true, http.StatusOK, nil)

	statuses := []struct {
		id, kind, statusKey string
	}{
		{overdue.ID, "overdue", "bills.status_overdue"},
		{dueSoon.ID, "due-soon", "bills.status_due_soon"},
		{upcoming.ID, "upcoming", "bills.status_upcoming"},
		{paused.ID, "paused", "bills.status_paused"},
		{settled.ID, "settled", "bills.status_settled"},
	}
	for _, lang := range []string{"en", "ta"} {
		tr := b.tr(lang)
		for _, tc := range statuses {
			b.call(lang, http.MethodGet, "/bills/"+tc.id, nil, false, http.StatusOK, func(t testing.TB, _ *http.Response, body string) {
				m := mainBody(body)
				assertSingleBadgeHeader(t, m, tr.T("bills.back"), tc.kind, tr.T(tc.statusKey))
				stored, err := b.svc.Get(t.Context(), b.acc, tc.id)
				if err != nil {
					t.Fatal(err)
				}
				got := billDetailDueDateText(t, m, esc(tr.T("bills.due_date_label")))
				want := formatDateLongTest(tr, stored.DueDateString())
				if got != want {
					t.Errorf("due-date dd = %q, want %q", got, want)
				}
				for _, forbidden := range []string{"Due", "Overdue since", "செலுத்த வேண்டிய தேதி:", "முதல் தாமதம்"} {
					if strings.Contains(got, forbidden) {
						t.Errorf("due-date dd %q contains forbidden text %q", got, forbidden)
					}
				}
			})
		}

		b.call(lang, http.MethodGet, "/bills", nil, false, http.StatusOK, func(t testing.TB, _ *http.Response, body string) {
			mustContain(t, billRowHTML(t, body, overdue.ID),
				esc(tr.T("bills.overdue_since", "date", formatDateLongTest(tr, overdue.DueDateString()))))
			mustContain(t, billRowHTML(t, body, dueSoon.ID),
				esc(tr.T("bills.due_on", "date", formatDateLongTest(tr, dueSoon.DueDateString()))))
			mustContain(t, billRowHTML(t, body, upcoming.ID),
				esc(tr.T("bills.due_on", "date", formatDateLongTest(tr, upcoming.DueDateString()))))
			mustContain(t, billRowHTML(t, body, paused.ID),
				esc(tr.T("bills.due_on", "date", formatDateLongTest(tr, paused.DueDateString()))))
		})

		b.call(lang, http.MethodGet, "/", nil, false, http.StatusOK, func(t testing.TB, _ *http.Response, body string) {
			_, cards := dashCards(body)
			mustContain(t, cards["dashboard-due-heading"],
				esc(tr.T("bills.due_on", "date", formatDateLongTest(tr, dueSoon.DueDateString()))))
		})
	}
}

func TestBillDetailPagingAndBadCursor(t *testing.T) {
	b := newBillEnv(t, defaultBillNow(t))
	rec := b.createBill(bills.Input{
		Name:    "Weekly Milk",
		Amount:  "100",
		Cycle:   bills.CycleMonthly,
		DueDate: "2026-12-20",
	})
	usr, err := b.app.FindAuthRecordByEmail("users", testConfig().UserEmail)
	if err != nil {
		t.Fatal(err)
	}

	for day := 1; day <= 15; day++ {
		if _, err := b.lsvc.Create(context.Background(), b.acc, usr.Id, ledger.Input{
			Amount:     "100",
			CategoryID: b.catID,
			OccurredOn: fmt.Sprintf("2026-12-%02d", day),
			Note:       fmt.Sprintf("milk-%02d", day),
			BillID:     rec.ID,
		}); err != nil {
			t.Fatal(err)
		}
	}

	var loadMoreURL string
	b.call("en", http.MethodGet, "/bills/"+rec.ID, nil, false, http.StatusOK, func(t testing.TB, _ *http.Response, body string) {
		mustContain(t, body, `>15<`, money.Format(150000, money.List), `<span class="bill-summary-value">15 Dec 2026</span>`, `id="load-more-wrap"`, `milk-15`, `milk-04`)
		mustNotContain(t, body, `milk-03`, `milk-01`)
		if n := strings.Count(body, `<article class="expense-row">`); n != ledger.BillHistoryPageSize {
			t.Errorf("page 1 row count = %d, want %d", n, ledger.BillHistoryPageSize)
		}
		re := regexp.MustCompile(`hx-get="([^"]+)"`)
		histIdx := strings.Index(body, `id="load-more-wrap"`)
		m := re.FindStringSubmatch(body[histIdx:])
		if len(m) < 2 {
			t.Fatalf("missing hx-get in load-more-wrap:\n%s", body[histIdx:])
		}
		loadMoreURL = strings.ReplaceAll(m[1], "&amp;", "&")
	})

	// htmx cursor request returns only the 3 remaining rows and no layout, header, badge, or load-more-wrap.
	b.call("en", http.MethodGet, loadMoreURL, nil, true, http.StatusOK, func(t testing.TB, _ *http.Response, body string) {
		mustContain(t, body, `milk-03`, `milk-02`, `milk-01`)
		mustNotContain(t, body, "<html", `id="bill-detail-body"`, `id="load-more-wrap"`, `page-header`, `bill-badge`, `href="/bills"`, `milk-04`)
		if n := strings.Count(body, `<article class="expense-row">`); n != 3 {
			t.Errorf("page 2 row count = %d, want 3", n)
		}
	})

	// Bad cursor falls back cleanly to page 1.
	b.call("en", http.MethodGet, "/bills/"+rec.ID+"?cursor=not-valid-cursor", nil, false, http.StatusOK, func(t testing.TB, _ *http.Response, body string) {
		mustContain(t, body, `milk-15`, `milk-04`, `id="load-more-wrap"`)
		mustNotContain(t, body, `milk-03`)
	})
}

func TestBillDetailTamilBilingualHistoryLinkAndTitles(t *testing.T) {
	b := newBillEnv(t, defaultBillNow(t))

	active := b.createBill(bills.Input{
		Name:          "House Rent",
		Amount:        "12000",
		PaymentMethod: "upi",
		Cycle:         bills.CycleMonthly,
		DueDate:       "2026-12-12",
		Note:          "Owner rent",
	})
	paused := b.createBill(bills.Input{
		Name:    "மின் கட்டணம்",
		Amount:  "950",
		Cycle:   bills.CycleMonthly,
		DueDate: "2026-12-18",
	})
	if _, err := b.svc.SetActive(t.Context(), b.acc, paused.ID, false); err != nil {
		t.Fatal(err)
	}
	settled := b.createBill(bills.Input{
		Name:    "Passport Fee",
		Amount:  "1500",
		Cycle:   bills.CycleOnce,
		DueDate: "2026-12-10",
	})
	b.call("en", http.MethodPost, "/bills/"+settled.ID+"/pay", url.Values{
		"amount":      {"1500"},
		"category_id": {b.catID},
		"occurred_on": {"2026-12-10"},
		"due":         {"2026-12-10"},
	}, true, http.StatusOK, nil)
	b.call("en", http.MethodPost, "/bills/"+active.ID+"/pay", url.Values{
		"amount":         {"12000"},
		"category_id":    {b.catID},
		"occurred_on":    {"2026-12-09"},
		"payment_method": {"upi"},
		"note":           {"Dec rent"},
		"due":            {"2026-12-12"},
	}, true, http.StatusOK, nil)

	// 1. History link on every Bills row (active, paused, settled) in English and Tamil.
	for _, lang := range []string{"en", "ta"} {
		tr := b.tr(lang)
		b.call(lang, http.MethodGet, "/bills", nil, false, http.StatusOK, func(t testing.TB, _ *http.Response, body string) {
			for _, bl := range []bills.Bill{active, paused, settled} {
				row := billRowHTML(t, body, bl.ID)
				link := extractTagBySubstr(t, row, "<a", "</a>", `href="/bills/`+bl.ID+`"`)
				mustNotContain(t, link, "hx-get")
				wantAria := tr.T("bills.history_aria", "name", bl.Name)
				wantVisible := tr.T("bills.history_link")
				mustContain(t, link, `aria-label="`+esc(wantAria)+`"`, `>`+esc(wantVisible)+`</a>`)
			}
			// Keep button order on active row: pay < skip < history < edit.
			activeRow := billRowHTML(t, body, active.ID)
			skipPos := strings.Index(activeRow, "/bills/"+active.ID+"/skip")
			histPos := strings.Index(activeRow, `href="/bills/`+active.ID+`"`)
			editPos := strings.Index(activeRow, "/bills/"+active.ID+"/edit")
			if !(skipPos > 0 && histPos > skipPos && editPos > histPos) {
				t.Errorf("button order invalid: skip=%d hist=%d edit=%d", skipPos, histPos, editPos)
			}
			if lang == "ta" {
				assertLocalized(t, enKeys(t), body, true)
			}
		})
	}

	// 2. Detail page in Tamil (bilingual English bill name + Tamil UI), pure Tamil (Tamil bill name), and English.
	ta := b.tr("ta")
	b.call("ta", http.MethodGet, "/bills/"+active.ID, nil, false, http.StatusOK, func(t testing.TB, _ *http.Response, body string) {
		mustContain(t, body, `<html lang="ta">`, `>House Rent</h1>`)
		assertLocalized(t, enKeys(t), body, false)
		for _, key := range []string{
			"bills.back", "bills.summary_count", "bills.summary_total", "bills.summary_last",
			"bills.history_heading", "bills.mark_paid", "bills.skip",
		} {
			mustContain(t, body, esc(ta.T(key)))
		}
		wantTitle := ta.T("bills.detail_title", "name", active.Name)
		m := titleTagRE.FindStringSubmatch(body)
		if len(m) < 2 || m[1] != esc(wantTitle) {
			t.Errorf("ta detail <title> = %v, want %q", m, wantTitle)
		}
	})
	b.call("ta", http.MethodGet, "/bills/"+paused.ID, nil, false, http.StatusOK, func(t testing.TB, _ *http.Response, body string) {
		assertLocalized(t, enKeys(t), body, true)
		mustContain(t, body, esc(ta.T("bills.history_empty")), esc(ta.T("bills.status_paused")))
	})

	en := b.tr("en")
	b.call("en", http.MethodGet, "/bills/"+paused.ID, nil, false, http.StatusOK, func(t testing.TB, _ *http.Response, body string) {
		wantTitle := en.T("bills.detail_title", "name", paused.Name)
		m := titleTagRE.FindStringSubmatch(body)
		if len(m) < 2 || m[1] != esc(wantTitle) {
			t.Errorf("en detail <title> = %v, want %q", m, wantTitle)
		}
	})

	// 3. Every other page's <title> remains unchanged (TitleName empty -> T .TitleKey).
	otherPages := []struct {
		path     string
		titleKey string
	}{
		{"/", "dashboard.title"},
		{"/add", "add.title"},
		{"/ledger", "ledger.title"},
		{"/summary", "summary.title"},
		{"/trash", "trash.title"},
		{"/settings", "settings.title"},
		{"/data", "data.title"},
		{"/categories", "categories.title"},
		{"/tags", "tags.title"},
		{"/bills", "bills.title"},
	}
	for _, lang := range []string{"en", "ta"} {
		tr := b.tr(lang)
		for _, p := range otherPages {
			b.call(lang, http.MethodGet, p.path, nil, false, http.StatusOK, func(t testing.TB, _ *http.Response, body string) {
				m := titleTagRE.FindStringSubmatch(body)
				want := esc(tr.T(p.titleKey))
				if len(m) < 2 || m[1] != want {
					t.Errorf("%s %s <title> = %v, want %q", lang, p.path, m, want)
				}
			})
		}
		// Signed-out /login title too.
		runLang(t, b.app, lang+" login title", langCall{
			method: http.MethodGet, url: "/login", cookie: "lang=" + lang, status: http.StatusOK,
			check: func(t testing.TB, _ *http.Response, body string) {
				m := titleTagRE.FindStringSubmatch(body)
				want := esc(tr.T("login.title"))
				if len(m) < 2 || m[1] != want {
					t.Errorf("%s /login <title> = %v, want %q", lang, m, want)
				}
			},
		})
	}

	// Ensure direct DB check shows bill relation isn't cleared or altered by viewing detail.
	var linkedCnt int
	if err := b.app.DB().NewQuery("SELECT COUNT(*) FROM ledger_entries WHERE bill = {:b}").Bind(dbx.Params{"b": active.ID}).Row(&linkedCnt); err != nil || linkedCnt != 1 {
		t.Errorf("unexpected linkedCnt=%d err=%v", linkedCnt, err)
	}

	if out := b.logs.String(); strings.Contains(out, "missing i18n key") || strings.Contains(out, "odd number") || strings.Contains(out, `"level":"WARN"`) || strings.Contains(out, `"level":"ERROR"`) {
		t.Errorf("warnings or errors logged during bill detail tests:\n%s", out)
	}
}

func TestBillPaymentUndoAllCyclesAndTwoPayments(t *testing.T) {
	b := newBillEnv(t, defaultBillNow(t))
	tr := b.tr("en")

	// 1. Test full Mark paid -> Undo flow in each cycle: monthly, quarterly, yearly, once.
	cycles := []struct {
		name        string
		cycle       bills.Cycle
		startDue    string
		startShort  string
		advancedDue string
		payDate     string
		payShort    string
		amount      string
		amtFmt      string
	}{
		{
			name:        "Monthly Rent",
			cycle:       bills.CycleMonthly,
			startDue:    "2026-12-15",
			startShort:  "15 Dec 2026",
			advancedDue: "2027-01-15",
			payDate:     "2026-12-10",
			payShort:    "10 Dec 2026",
			amount:      "15000",
			amtFmt:      "₹15,000",
		},
		{
			name:        "Quarterly Water",
			cycle:       bills.CycleQuarterly,
			startDue:    "2026-11-30",
			startShort:  "30 Nov 2026",
			advancedDue: "2027-02-28",
			payDate:     "2026-12-05",
			payShort:    "5 Dec 2026",
			amount:      "2400",
			amtFmt:      "₹2,400",
		},
		{
			name:        "Yearly Insurance",
			cycle:       bills.CycleYearly,
			startDue:    "2026-12-20",
			startShort:  "20 Dec 2026",
			advancedDue: "2027-12-20",
			payDate:     "2026-12-09",
			payShort:    "9 Dec 2026",
			amount:      "12500",
			amtFmt:      "₹12,500",
		},
		{
			name:        "Once Passport",
			cycle:       bills.CycleOnce,
			startDue:    "2026-12-12",
			startShort:  "12 Dec 2026",
			advancedDue: "2026-12-12",
			payDate:     "2026-12-10",
			payShort:    "10 Dec 2026",
			amount:      "1500",
			amtFmt:      "₹1,500",
		},
	}

	for _, tc := range cycles {
		t.Run(string(tc.cycle), func(t *testing.T) {
			bill := b.createBill(bills.Input{
				Name:    tc.name,
				Amount:  tc.amount,
				Cycle:   tc.cycle,
				DueDate: tc.startDue,
			})

			b.call("en", http.MethodPost, "/bills/"+bill.ID+"/pay", url.Values{
				"amount":      {tc.amount},
				"category_id": {b.catID},
				"occurred_on": {tc.payDate},
				"note":        {tc.name + " pay"},
				"due":         {tc.startDue},
			}, true, http.StatusOK, nil)

			afterPay, err := b.svc.Get(t.Context(), b.acc, bill.ID)
			if err != nil {
				t.Fatal(err)
			}
			if afterPay.DueDateString() != tc.advancedDue {
				t.Fatalf("due after pay = %q, want %q", afterPay.DueDateString(), tc.advancedDue)
			}
			if tc.cycle == bills.CycleOnce && afterPay.Active {
				t.Fatalf("one-time bill stayed active after pay")
			}

			hist, err := b.lsvc.ListByBill(t.Context(), b.acc, bill.ID, "", 0)
			if err != nil || len(hist.Entries) != 1 {
				t.Fatalf("ListByBill after pay = %+v, err=%v", hist, err)
			}
			payEntry := hist.Entries[0]
			if payEntry.PaidDue != tc.startDue {
				t.Fatalf("Mark paid recorded PaidDue=%q, want %q", payEntry.PaidDue, tc.startDue)
			}

			wantConfirm := tr.T("bills.undo_payment_confirm", "amount", tc.amtFmt, "date", tc.payShort, "due", tc.startShort)
			wantAria := tr.T("bills.undo_payment_aria", "amount", tc.amtFmt, "date", tc.payShort)
			b.call("en", http.MethodGet, "/bills/"+bill.ID, nil, false, http.StatusOK, func(t testing.TB, _ *http.Response, body string) {
				mustContain(t, body,
					`action="/bills/`+bill.ID+`/payments/`+payEntry.ID+`/undo"`,
					`hx-confirm="`+esc(wantConfirm)+`"`,
					`aria-label="`+esc(wantAria)+`"`,
					`name="due" value="`+tc.advancedDue+`"`,
					esc(tr.T("bills.undo_payment")),
				)
			})

			wantStatus := tr.T("bills.undo_payment_status", "name", tc.name, "date", tc.startShort)
			b.call("en", http.MethodPost, "/bills/"+bill.ID+"/payments/"+payEntry.ID+"/undo", url.Values{
				"due": {tc.advancedDue},
			}, true, http.StatusOK, func(t testing.TB, _ *http.Response, body string) {
				mustContain(t, body,
					`id="bill-detail-body"`,
					esc(wantStatus),
					`>0<`,
					`₹0`,
					esc(tr.T("bills.history_empty")),
					`href="/bills/`+bill.ID+`/pay"`,
				)
				mustNotContain(t, body, `alert-error`, tc.name+` pay`, `bill-badge-settled`)
			})

			rewound, err := b.svc.Get(t.Context(), b.acc, bill.ID)
			if err != nil {
				t.Fatal(err)
			}
			if rewound.DueDateString() != tc.startDue || !rewound.Active {
				t.Errorf("after undo bill = %+v, want due=%q active=true", rewound, tc.startDue)
			}

			// Undone expense is in Trash with bill and paid_due cleared.
			trashed, err := b.lsvc.GetIncludingDeleted(t.Context(), b.acc, payEntry.ID)
			if err != nil || trashed.DeletedAt == "" || trashed.BillID != "" || trashed.PaidDue != "" {
				t.Errorf("trashed undone entry = %+v, err=%v", trashed, err)
			}
		})
	}

	// 2. Two payments on monthly anchor-day 31 bill: Undo only on newest; undoing newest makes previous undoable; non-HTMX redirects.
	anchor31 := b.createBill(bills.Input{
		Name:    "Phone 31",
		Amount:  "799",
		Cycle:   bills.CycleMonthly,
		DueDate: "2026-01-31",
	})
	b.call("en", http.MethodPost, "/bills/"+anchor31.ID+"/pay", url.Values{
		"amount": {"799"}, "category_id": {b.catID}, "occurred_on": {"2026-01-31"}, "note": {"Jan pay"}, "due": {"2026-01-31"},
	}, true, http.StatusOK, nil)
	b.call("en", http.MethodPost, "/bills/"+anchor31.ID+"/pay", url.Values{
		"amount": {"899"}, "category_id": {b.catID}, "occurred_on": {"2026-02-28"}, "note": {"Feb pay"}, "due": {"2026-02-28"},
	}, true, http.StatusOK, nil)

	hist, err := b.lsvc.ListByBill(t.Context(), b.acc, anchor31.ID, "", 0)
	if err != nil || len(hist.Entries) != 2 {
		t.Fatalf("ListByBill = %+v, err=%v", hist, err)
	}
	febPay := hist.Entries[0]
	janPay := hist.Entries[1]

	b.call("en", http.MethodGet, "/bills/"+anchor31.ID, nil, false, http.StatusOK, func(t testing.TB, _ *http.Response, body string) {
		mustContain(t, body,
			`/bills/`+anchor31.ID+`/payments/`+febPay.ID+`/undo`,
			`>2<`, `₹1,698`, `<span class="bill-summary-value">28 Feb 2026</span>`,
		)
		mustNotContain(t, body, `/bills/`+anchor31.ID+`/payments/`+janPay.ID+`/undo`)
	})

	// Undo Feb payment -> due goes back to 2026-02-28, Jan payment becomes undoable, summary drops to 1 / ₹799 / 31 Jan 2026.
	b.call("en", http.MethodPost, "/bills/"+anchor31.ID+"/payments/"+febPay.ID+"/undo", url.Values{
		"due": {"2026-03-31"},
	}, true, http.StatusOK, func(t testing.TB, _ *http.Response, body string) {
		mustContain(t, body,
			esc(tr.T("bills.undo_payment_status", "name", "Phone 31", "date", "28 Feb 2026")),
			`>1<`, `₹799`, `<span class="bill-summary-value">31 Jan 2026</span>`,
			`/bills/`+anchor31.ID+`/payments/`+janPay.ID+`/undo`,
			`name="due" value="2026-02-28"`,
		)
		mustNotContain(t, body, `Feb pay`, `₹1,698`)
	})

	// Non-HTMX Undo on Jan payment redirects 303 to /bills/{id} and rewinds to 2026-01-31.
	b.call("en", http.MethodPost, "/bills/"+anchor31.ID+"/payments/"+janPay.ID+"/undo", url.Values{
		"due": {"2026-02-28"},
	}, false, http.StatusSeeOther, func(t testing.TB, res *http.Response, _ string) {
		if loc := res.Header.Get("Location"); loc != "/bills/"+anchor31.ID {
			t.Errorf("Location = %q, want /bills/%s", loc, anchor31.ID)
		}
	})
	finalBill, err := b.svc.Get(t.Context(), b.acc, anchor31.ID)
	if err != nil || finalBill.DueDateString() != "2026-01-31" {
		t.Errorf("finalBill = %+v, err=%v", finalBill, err)
	}
}

func TestBillPaymentUndoSkipStaleAndRefusals(t *testing.T) {
	b := newBillEnv(t, defaultBillNow(t))
	tr := b.tr("en")

	bill := b.createBill(bills.Input{
		Name:    "Gas",
		Amount:  "900",
		Cycle:   bills.CycleMonthly,
		DueDate: "2026-12-15",
	})
	otherBill := b.createBill(bills.Input{
		Name:    "Other Bill",
		Amount:  "500",
		Cycle:   bills.CycleMonthly,
		DueDate: "2026-12-15",
	})

	// Pay Gas (due moves to 2027-01-15), then Skip (due moves to 2027-02-15).
	b.call("en", http.MethodPost, "/bills/"+bill.ID+"/pay", url.Values{
		"amount": {"900"}, "category_id": {b.catID}, "occurred_on": {"2026-12-10"}, "note": {"Gas Dec"}, "due": {"2026-12-15"},
	}, true, http.StatusOK, nil)

	hist, err := b.lsvc.ListByBill(t.Context(), b.acc, bill.ID, "", 0)
	if err != nil || len(hist.Entries) != 1 {
		t.Fatal(err)
	}
	paidEntry := hist.Entries[0]

	b.call("en", http.MethodPost, "/bills/"+bill.ID+"/skip", url.Values{
		"due": {"2027-01-15"}, "return": {"detail"},
	}, true, http.StatusOK, func(t testing.TB, _ *http.Response, body string) {
		mustNotContain(t, body, `/undo`, esc(tr.T("bills.undo_payment")))
	})

	// Direct Undo request after Skip is refused 422 with bills.stale and changes nothing.
	b.call("en", http.MethodPost, "/bills/"+bill.ID+"/payments/"+paidEntry.ID+"/undo", url.Values{
		"due": {"2027-01-15"},
	}, true, http.StatusUnprocessableEntity, func(t testing.TB, _ *http.Response, body string) {
		mustContain(t, body, `class="alert-error"`, esc(tr.T("bills.stale")))
	})
	// Even submitting the post-Skip due date is refused because CanUndoPayment is false.
	b.call("en", http.MethodPost, "/bills/"+bill.ID+"/payments/"+paidEntry.ID+"/undo", url.Values{
		"due": {"2027-02-15"},
	}, true, http.StatusUnprocessableEntity, func(t testing.TB, _ *http.Response, body string) {
		mustContain(t, body, `class="alert-error"`, esc(tr.T("bills.stale")))
	})

	// Verify bill and entry untouched.
	gotBill, _ := b.svc.Get(t.Context(), b.acc, bill.ID)
	gotEntry, _ := b.lsvc.GetIncludingDeleted(t.Context(), b.acc, paidEntry.ID)
	if gotBill.DueDateString() != "2027-02-15" || gotEntry.DeletedAt != "" || gotEntry.BillID != bill.ID || gotEntry.PaidDue != "2026-12-15" {
		t.Fatalf("refusal mutated state: bill=%+v entry=%+v", gotBill, gotEntry)
	}

	// Legacy payment (created without paid_due) on another bill shows no button and refuses direct undo with 422.
	usr, err := b.app.FindAuthRecordByEmail("users", testConfig().UserEmail)
	if err != nil {
		t.Fatal(err)
	}
	legacyEntry, err := b.lsvc.Create(t.Context(), b.acc, usr.Id, ledger.Input{
		Amount: "500", CategoryID: b.catID, OccurredOn: "2026-12-01", Note: "Legacy payment", BillID: otherBill.ID,
	})
	if err != nil {
		t.Fatal(err)
	}
	b.call("en", http.MethodGet, "/bills/"+otherBill.ID, nil, false, http.StatusOK, func(t testing.TB, _ *http.Response, body string) {
		mustContain(t, body, `Legacy payment`)
		mustNotContain(t, body, `/undo`, esc(tr.T("bills.undo_payment")))
	})
	b.call("en", http.MethodPost, "/bills/"+otherBill.ID+"/payments/"+legacyEntry.ID+"/undo", url.Values{
		"due": {"2026-12-15"},
	}, true, http.StatusUnprocessableEntity, func(t testing.TB, _ *http.Response, body string) {
		mustContain(t, body, `class="alert-error"`, esc(tr.T("bills.stale")))
	})
	// Entry linked to wrong bill (paidEntry belongs to bill, not otherBill) -> 422 bills.stale.
	b.call("en", http.MethodPost, "/bills/"+otherBill.ID+"/payments/"+paidEntry.ID+"/undo", url.Values{
		"due": {"2026-12-15"},
	}, true, http.StatusUnprocessableEntity, func(t testing.TB, _ *http.Response, body string) {
		mustContain(t, body, `class="alert-error"`, esc(tr.T("bills.stale")))
	})

	// Manually trashed entry -> 422 bills.stale; bill due date unchanged (UP-4).
	if _, err := b.lsvc.SoftDelete(t.Context(), b.acc, paidEntry.ID); err != nil {
		t.Fatal(err)
	}
	b.call("en", http.MethodPost, "/bills/"+bill.ID+"/payments/"+paidEntry.ID+"/undo", url.Values{
		"due": {"2027-02-15"},
	}, true, http.StatusUnprocessableEntity, func(t testing.TB, _ *http.Response, body string) {
		mustContain(t, body, `class="alert-error"`, esc(tr.T("bills.stale")))
	})
	gotBillAfterTrash, _ := b.svc.Get(t.Context(), b.acc, bill.ID)
	gotEntryAfterTrash, _ := b.lsvc.GetIncludingDeleted(t.Context(), b.acc, paidEntry.ID)
	if gotBillAfterTrash.DueDateString() != "2027-02-15" || gotEntryAfterTrash.BillID != bill.ID {
		t.Errorf("trashed entry refusal mutated state: bill=%+v entry=%+v", gotBillAfterTrash, gotEntryAfterTrash)
	}

	// Cross-account and unknown IDs return 404 and change nothing.
	_, tokB := createSecondAccountUser(t, b.app)
	cookieB := ui.SessionCookieName + "=" + tokB + "; lang=en"

	b.call("en", http.MethodPost, "/bills/"+bill.ID+"/pay", url.Values{
		"amount": {"900"}, "category_id": {b.catID}, "occurred_on": {"2026-12-10"}, "due": {"2027-02-15"},
	}, true, http.StatusOK, nil)
	hist2, _ := b.lsvc.ListByBill(t.Context(), b.acc, bill.ID, "", 0)
	activePay := hist2.Entries[0]

	for _, tc := range []struct {
		name   string
		url    string
		cookie string
	}{
		{"other account undo", "/bills/" + bill.ID + "/payments/" + activePay.ID + "/undo", cookieB},
		{"unknown bill", "/bills/missing-bill/payments/" + activePay.ID + "/undo", b.cookie("en")},
		{"unknown entry", "/bills/" + bill.ID + "/payments/missing-entry/undo", b.cookie("en")},
	} {
		runLang(t, b.app, tc.name, langCall{
			method:  http.MethodPost,
			url:     tc.url,
			cookie:  tc.cookie,
			headers: map[string]string{"HX-Request": "true"},
			form:    url.Values{"due": {"2027-03-15"}},
			status:  http.StatusNotFound,
		})
	}
	stillBill, _ := b.svc.Get(t.Context(), b.acc, bill.ID)
	stillEntry, _ := b.lsvc.Get(t.Context(), b.acc, activePay.ID)
	if stillBill.DueDateString() != "2027-03-15" || stillEntry.BillID != bill.ID || stillEntry.DeletedAt != "" {
		t.Errorf("404 refusal mutated state: bill=%+v entry=%+v", stillBill, stillEntry)
	}

	// Cross-origin POST is refused 403.
	runLang(t, b.app, "cross-origin undo", langCall{
		method:  http.MethodPost,
		url:     "/bills/" + bill.ID + "/payments/" + activePay.ID + "/undo",
		cookie:  b.cookie("en"),
		headers: map[string]string{"Origin": "https://evil.example.invalid", "Sec-Fetch-Site": "cross-site"},
		form:    url.Values{"due": {"2027-03-15"}},
		status:  http.StatusForbidden,
	})
}

func TestBillPaymentUndoAtomicityRollback(t *testing.T) {
	b := newBillEnv(t, defaultBillNow(t))
	bill := b.createBill(bills.Input{
		Name:    "Broadband",
		Amount:  "1199",
		Cycle:   bills.CycleMonthly,
		DueDate: "2026-12-15",
	})
	b.call("en", http.MethodPost, "/bills/"+bill.ID+"/pay", url.Values{
		"amount": {"1199"}, "category_id": {b.catID}, "occurred_on": {"2026-12-10"}, "due": {"2026-12-15"},
	}, true, http.StatusOK, nil)

	hist, err := b.lsvc.ListByBill(t.Context(), b.acc, bill.ID, "", 0)
	if err != nil || len(hist.Entries) != 1 {
		t.Fatal(err)
	}
	payEntry := hist.Entries[0]

	// Force failure on recurring_bills update inside transaction AFTER ledger.UndoPayment runs.
	b.app.OnRecordUpdate("recurring_bills").BindFunc(func(e *core.RecordEvent) error {
		return errors.New("simulated recurring_bills rewind failure")
	})

	b.call("en", http.MethodPost, "/bills/"+bill.ID+"/payments/"+payEntry.ID+"/undo", url.Values{
		"due": {"2027-01-15"},
	}, true, http.StatusInternalServerError, nil)

	gotBill, err := b.svc.Get(t.Context(), b.acc, bill.ID)
	if err != nil {
		t.Fatal(err)
	}
	gotEntry, err := b.lsvc.GetIncludingDeleted(t.Context(), b.acc, payEntry.ID)
	if err != nil {
		t.Fatal(err)
	}
	if gotBill.DueDateString() != "2027-01-15" || gotEntry.DeletedAt != "" || gotEntry.BillID != bill.ID || gotEntry.PaidDue != "2026-12-15" {
		t.Errorf("atomicity violated after rollback: bill=%+v entry=%+v", gotBill, gotEntry)
	}
}

func TestBillPaymentUndoRestoreTrashAndTamil(t *testing.T) {
	b := newBillEnv(t, defaultBillNow(t))
	ta := b.tr("ta")

	bill := b.createBill(bills.Input{
		Name:    "Home Rent",
		Amount:  "18000",
		Cycle:   bills.CycleMonthly,
		DueDate: "2026-12-15",
	})
	b.call("en", http.MethodPost, "/bills/"+bill.ID+"/pay", url.Values{
		"amount": {"18000"}, "category_id": {b.catID}, "occurred_on": {"2026-12-10"}, "note": {"Dec rent"}, "due": {"2026-12-15"},
	}, true, http.StatusOK, nil)

	hist, err := b.lsvc.ListByBill(t.Context(), b.acc, bill.ID, "", 0)
	if err != nil || len(hist.Entries) != 1 {
		t.Fatal(err)
	}
	payEntry := hist.Entries[0]

	// Tamil detail page renders button, aria-label, and confirmation in Tamil with zero missing keys.
	wantConfirmTa := ta.T("bills.undo_payment_confirm", "amount", "₹18,000", "date", "10 டிச 2026", "due", "15 டிச 2026")
	wantAriaTa := ta.T("bills.undo_payment_aria", "amount", "₹18,000", "date", "10 டிச 2026")
	b.call("ta", http.MethodGet, "/bills/"+bill.ID, nil, false, http.StatusOK, func(t testing.TB, _ *http.Response, body string) {
		assertLocalized(t, enKeys(t), body, false)
		mustContain(t, body,
			esc(ta.T("bills.undo_payment")),
			`hx-confirm="`+esc(wantConfirmTa)+`"`,
			`aria-label="`+esc(wantAriaTa)+`"`,
		)
	})

	// Tamil Undo succeeds and shows Tamil status.
	wantStatusTa := ta.T("bills.undo_payment_status", "name", "Home Rent", "date", "15 டிச 2026")
	b.call("ta", http.MethodPost, "/bills/"+bill.ID+"/payments/"+payEntry.ID+"/undo", url.Values{
		"due": {"2027-01-15"},
	}, true, http.StatusOK, func(t testing.TB, _ *http.Response, body string) {
		mustContain(t, body, esc(wantStatusTa))
	})

	// Tamil stale refusal shows Tamil bills.stale.
	b.call("ta", http.MethodPost, "/bills/"+bill.ID+"/payments/"+payEntry.ID+"/undo", url.Values{
		"due": {"2026-12-15"},
	}, true, http.StatusUnprocessableEntity, func(t testing.TB, _ *http.Response, body string) {
		mustContain(t, body, `class="alert-error"`, esc(ta.T("bills.stale")))
	})

	// Restore the undone expense from Trash: comes back unlinked, does not touch bill or bill history.
	b.call("en", http.MethodPost, "/expenses/"+payEntry.ID+"/restore", url.Values{}, true, http.StatusOK, nil)
	restored, err := b.lsvc.Get(t.Context(), b.acc, payEntry.ID)
	if err != nil {
		t.Fatal(err)
	}
	if restored.DeletedAt != "" || restored.BillID != "" || restored.PaidDue != "" {
		t.Errorf("restored expense = %+v, want active with empty BillID/PaidDue", restored)
	}
	gotBill, _ := b.svc.Get(t.Context(), b.acc, bill.ID)
	if gotBill.DueDateString() != "2026-12-15" {
		t.Errorf("bill due date changed on Restore: %q", gotBill.DueDateString())
	}
	histAfter, _ := b.lsvc.ListByBill(t.Context(), b.acc, bill.ID, "", 0)
	if histAfter.Count != 0 {
		t.Errorf("bill history after Restore = %+v, want Count 0", histAfter)
	}
	b.call("en", http.MethodGet, "/ledger?month=2026-12", nil, false, http.StatusOK, func(t testing.TB, _ *http.Response, body string) {
		mustContain(t, body, `Dec rent`, `₹18,000`)
	})

	// UP-4: manual Trash of a paying expense still does NOT move the bill's due date.
	b.call("en", http.MethodPost, "/bills/"+bill.ID+"/pay", url.Values{
		"amount": {"18000"}, "category_id": {b.catID}, "occurred_on": {"2026-12-10"}, "note": {"Manual trash pay"}, "due": {"2026-12-15"},
	}, true, http.StatusOK, nil)
	histManual, _ := b.lsvc.ListByBill(t.Context(), b.acc, bill.ID, "", 0)
	if len(histManual.Entries) != 1 {
		t.Fatalf("expected 1 history entry before manual trash, got %+v", histManual)
	}
	b.call("en", http.MethodDelete, "/expenses/"+histManual.Entries[0].ID, nil, true, http.StatusOK, nil)
	billAfterManualTrash, _ := b.svc.Get(t.Context(), b.acc, bill.ID)
	if billAfterManualTrash.DueDateString() != "2027-01-15" {
		t.Errorf("UP-4 violated: bill due moved to %q after manual trash", billAfterManualTrash.DueDateString())
	}
}

func assertSingleBadgeHeader(t testing.TB, fragment, backText, wantKind, wantBadgeText string) {
	t.Helper()
	mustNotContain(t, fragment, "bill-detail-header")
	if n := strings.Count(fragment, `<div class="page-header">`); n != 1 {
		t.Errorf("page-header count = %d, want 1", n)
	}
	backLink := `<a href="/bills">` + esc(backText) + `</a>`
	if n := strings.Count(fragment, backLink); n != 1 {
		t.Errorf("Back link count = %d, want 1", n)
	}
	if n := strings.Count(fragment, `class="bill-badge `); n != 1 {
		t.Errorf("bill-badge count = %d, want 1", n)
	}
	hdr := pageHeaderHTML(fragment)
	if hdr == "" {
		t.Fatalf("missing .page-header in fragment")
	}
	wantBadge := `<span class="bill-badge bill-badge-` + wantKind + `">` + esc(wantBadgeText) + `</span>`
	mustContain(t, hdr, backLink, wantBadge)
	if strings.Index(hdr, backLink) >= strings.Index(hdr, wantBadge) {
		t.Errorf("Back link must appear before badge in .page-header: %s", hdr)
	}
}

func TestBillDetailBadgeOnBackLinkLineAndSwaps(t *testing.T) {
	b := newBillEnv(t, defaultBillNow(t))

	// 1. All five statuses in English and Tamil: single Back link first, single badge after, inside .page-header.
	overdue := b.createBill(bills.Input{
		Name: "Overdue Rent", Amount: "12000", Cycle: bills.CycleMonthly, DueDate: "2026-12-09",
	})
	dueSoon := b.createBill(bills.Input{
		Name: "Due Soon Fiber", Amount: "1049", Cycle: bills.CycleMonthly, DueDate: "2026-12-15",
	})
	upcoming := b.createBill(bills.Input{
		Name: "Upcoming Phone", Amount: "499", Cycle: bills.CycleMonthly, DueDate: "2026-12-25",
	})
	paused := b.createBill(bills.Input{
		Name: "Paused Club", Amount: "300", Cycle: bills.CycleMonthly, DueDate: "2026-12-15",
	})
	if _, err := b.svc.SetActive(t.Context(), b.acc, paused.ID, false); err != nil {
		t.Fatal(err)
	}
	settled := b.createBill(bills.Input{
		Name: "Settled Passport", Amount: "1500", Cycle: bills.CycleOnce, DueDate: "2026-12-12",
	})
	b.call("en", http.MethodPost, "/bills/"+settled.ID+"/pay", url.Values{
		"amount": {"1500"}, "category_id": {b.catID}, "occurred_on": {"2026-12-10"}, "due": {"2026-12-12"},
	}, true, http.StatusOK, nil)

	statuses := []struct {
		id        string
		kind      string
		statusKey string
	}{
		{overdue.ID, "overdue", "bills.status_overdue"},
		{dueSoon.ID, "due-soon", "bills.status_due_soon"},
		{upcoming.ID, "upcoming", "bills.status_upcoming"},
		{paused.ID, "paused", "bills.status_paused"},
		{settled.ID, "settled", "bills.status_settled"},
	}
	for _, lang := range []string{"en", "ta"} {
		tr := b.tr(lang)
		for _, tc := range statuses {
			b.call(lang, http.MethodGet, "/bills/"+tc.id, nil, false, http.StatusOK, func(t testing.TB, _ *http.Response, body string) {
				m := mainBody(body)
				mustContain(t, m, `id="bill-detail-body"`, `id="bill-detail-status"`)
				assertSingleBadgeHeader(t, m, tr.T("bills.back"), tc.kind, tr.T(tc.statusKey))
			})
		}
	}

	// 2. Skip this cycle (htmx swap) updates the badge from Overdue to Upcoming and keeps one badge + one Back link;
	// stale Skip (422 htmx swap) preserves the single updated badge and single Back link.
	en := b.tr("en")
	skipBill := b.createBill(bills.Input{
		Name: "Skip Gas", Amount: "900", Cycle: bills.CycleMonthly, DueDate: "2026-12-09",
	})
	b.call("en", http.MethodGet, "/bills/"+skipBill.ID, nil, false, http.StatusOK, func(t testing.TB, _ *http.Response, body string) {
		assertSingleBadgeHeader(t, mainBody(body), en.T("bills.back"), "overdue", en.T("bills.status_overdue"))
	})
	b.call("en", http.MethodPost, "/bills/"+skipBill.ID+"/skip", url.Values{
		"due": {"2026-12-09"}, "return": {"detail"},
	}, true, http.StatusOK, func(t testing.TB, _ *http.Response, body string) {
		mustNotContain(t, body, "<html", "bill-badge-overdue")
		mustContain(t, body, `id="bill-detail-body"`, `id="bill-detail-status"`)
		assertSingleBadgeHeader(t, body, en.T("bills.back"), "upcoming", en.T("bills.status_upcoming"))
	})
	b.call("en", http.MethodPost, "/bills/"+skipBill.ID+"/skip", url.Values{
		"due": {"2026-12-09"}, "return": {"detail"},
	}, true, http.StatusUnprocessableEntity, func(t testing.TB, _ *http.Response, body string) {
		mustNotContain(t, body, "<html", "bill-badge-overdue")
		mustContain(t, body, `id="bill-detail-body"`, `class="alert-error"`)
		assertSingleBadgeHeader(t, body, en.T("bills.back"), "upcoming", en.T("bills.status_upcoming"))
	})

	// 3. Mark paid -> detail -> Undo payment (htmx swap) keeps badge current with zero duplicates:
	// 3a. Recurring bill: Due soon -> Upcoming -> Due soon.
	rec := b.createBill(bills.Input{
		Name: "Swap Recurring", Amount: "1000", Cycle: bills.CycleMonthly, DueDate: "2026-12-15",
	})
	b.call("en", http.MethodGet, "/bills/"+rec.ID, nil, false, http.StatusOK, func(t testing.TB, _ *http.Response, body string) {
		assertSingleBadgeHeader(t, mainBody(body), en.T("bills.back"), "due-soon", en.T("bills.status_due_soon"))
	})
	b.call("en", http.MethodPost, "/bills/"+rec.ID+"/pay", url.Values{
		"amount": {"1000"}, "category_id": {b.catID}, "occurred_on": {"2026-12-10"}, "due": {"2026-12-15"},
	}, true, http.StatusOK, nil)
	recHist, err := b.lsvc.ListByBill(t.Context(), b.acc, rec.ID, "", 0)
	if err != nil || len(recHist.Entries) != 1 {
		t.Fatalf("ListByBill after recurring pay = %+v, err=%v", recHist, err)
	}
	b.call("en", http.MethodGet, "/bills/"+rec.ID, nil, false, http.StatusOK, func(t testing.TB, _ *http.Response, body string) {
		m := mainBody(body)
		mustNotContain(t, m, "bill-badge-due-soon")
		assertSingleBadgeHeader(t, m, en.T("bills.back"), "upcoming", en.T("bills.status_upcoming"))
	})
	b.call("en", http.MethodPost, "/bills/"+rec.ID+"/payments/"+recHist.Entries[0].ID+"/undo", url.Values{
		"due": {"2027-01-15"},
	}, true, http.StatusOK, func(t testing.TB, _ *http.Response, body string) {
		mustNotContain(t, body, "<html", "bill-badge-upcoming")
		mustContain(t, body, `id="bill-detail-body"`, `id="bill-detail-status"`)
		assertSingleBadgeHeader(t, body, en.T("bills.back"), "due-soon", en.T("bills.status_due_soon"))
	})

	// 3b. One-time bill: Overdue -> Settled -> Overdue.
	once := b.createBill(bills.Input{
		Name: "Swap Once", Amount: "1500", Cycle: bills.CycleOnce, DueDate: "2026-12-09",
	})
	b.call("en", http.MethodGet, "/bills/"+once.ID, nil, false, http.StatusOK, func(t testing.TB, _ *http.Response, body string) {
		assertSingleBadgeHeader(t, mainBody(body), en.T("bills.back"), "overdue", en.T("bills.status_overdue"))
	})
	b.call("en", http.MethodPost, "/bills/"+once.ID+"/pay", url.Values{
		"amount": {"1500"}, "category_id": {b.catID}, "occurred_on": {"2026-12-10"}, "due": {"2026-12-09"},
	}, true, http.StatusOK, nil)
	onceHist, err := b.lsvc.ListByBill(t.Context(), b.acc, once.ID, "", 0)
	if err != nil || len(onceHist.Entries) != 1 {
		t.Fatalf("ListByBill after once pay = %+v, err=%v", onceHist, err)
	}
	b.call("en", http.MethodGet, "/bills/"+once.ID, nil, false, http.StatusOK, func(t testing.TB, _ *http.Response, body string) {
		m := mainBody(body)
		mustNotContain(t, m, "bill-badge-overdue")
		assertSingleBadgeHeader(t, m, en.T("bills.back"), "settled", en.T("bills.status_settled"))
	})
	b.call("en", http.MethodPost, "/bills/"+once.ID+"/payments/"+onceHist.Entries[0].ID+"/undo", url.Values{
		"due": {"2026-12-09"},
	}, true, http.StatusOK, func(t testing.TB, _ *http.Response, body string) {
		mustNotContain(t, body, "<html", "bill-badge-settled")
		mustContain(t, body, `id="bill-detail-body"`, `id="bill-detail-status"`)
		assertSingleBadgeHeader(t, body, en.T("bills.back"), "overdue", en.T("bills.status_overdue"))
	})
}
