package ui_test

import (
	"context"
	"fmt"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"testing"

	"github.com/pocketbase/dbx"
	"github.com/vteial/oorangadi/internal/bills"
	"github.com/vteial/oorangadi/internal/ledger"
	"github.com/vteial/oorangadi/internal/money"
	"github.com/vteial/oorangadi/internal/ui"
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
			`<h1>Home Fiber</h1>`,
			`bill-badge-due-soon`,
			esc(tr.T("bills.status_due_soon")),
			`href="/bills"`, esc(tr.T("bills.back")),
			esc(tr.T("form.amount")), `₹1,049`,
			esc(tr.T("bills.cycle_label")), esc(tr.T("bills.cycle.monthly")),
			esc(tr.T("form.category")), esc("Bills & Utilities"),
			esc(tr.T("bills.due_date_label")), esc(tr.T("bills.due_on", "date", "15 Dec")),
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
			esc(tr.T("bills.summary_last")), `10 Dec`,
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
		// Read-only rows: no Edit, Delete, Receipt, or Undo controls anywhere in history.
		histIdx := strings.Index(body, `id="bill-history-rows"`)
		if histIdx < 0 {
			t.Fatal("missing #bill-history-rows")
		}
		mustNotContain(t, body[histIdx:], "/expenses/", "hx-delete", "Undo", "Receipt")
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
		mustContain(t, body, `>1<`, `₹1,500`, `8 Dec`, `Dec revised`)
		mustNotContain(t, body, `Jan advance`, `₹2,700.50`)
	})

	b.call("en", http.MethodPost, "/expenses/"+newerPay.ID+"/restore", url.Values{}, true, http.StatusOK, nil)
	b.call("en", http.MethodGet, "/bills/"+recurring.ID, nil, false, http.StatusOK, func(t testing.TB, _ *http.Response, body string) {
		mustContain(t, body, `>2<`, `₹2,700.50`, `10 Dec`, `Jan advance`, `Dec revised`)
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
		mustContain(t, body, `bill-badge-settled`, esc(tr.T("bills.status_settled")), `>1<`, `₹1,500`, `10 Dec`, `Passport office`)
		mustNotContain(t, body, `/pay`, `/skip`, esc(tr.T("bills.mark_paid")), esc(tr.T("bills.skip")))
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
	wantConfirm := tr.T("bills.skip_confirm", "name", rec.Name, "date", "15 Jan")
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
			esc(tr.T("bills.skipped_status", "name", rec.Name, "date", "15 Jan")),
			esc(tr.T("bills.due_on", "date", "15 Jan")),
			`name="due" value="2027-01-15"`,
			`>0<`,
			esc(tr.T("bills.history_empty")),
		)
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
		mustContain(t, body, `>15<`, money.Format(150000, money.List), `15 Dec`, `id="load-more-wrap"`, `milk-15`, `milk-04`)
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

	// htmx cursor request returns only the 3 remaining rows and no layout or load-more-wrap.
	b.call("en", http.MethodGet, loadMoreURL, nil, true, http.StatusOK, func(t testing.TB, _ *http.Response, body string) {
		mustContain(t, body, `milk-03`, `milk-02`, `milk-01`)
		mustNotContain(t, body, "<html", `id="bill-detail-body"`, `id="load-more-wrap"`, `milk-04`)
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
		mustContain(t, body, `<html lang="ta">`, `<h1>House Rent</h1>`)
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
