package ui_test

import (
	"fmt"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/vteial/nidhi-seermai/internal/bills"
	"github.com/vteial/nidhi-seermai/internal/ledger"
)

func (b *billEnv) userID() string {
	b.t.Helper()
	rec, err := b.app.FindAuthRecordByEmail("users", testConfig().UserEmail)
	if err != nil {
		b.t.Fatal(err)
	}
	return rec.Id
}

func (b *billEnv) addEntry(cat, amount, day, note string) ledger.Entry {
	b.t.Helper()
	e, err := b.lsvc.Create(b.t.Context(), b.acc, b.userID(), ledger.Input{
		Amount: amount, CategoryID: cat, OccurredOn: day, Note: note,
	})
	if err != nil {
		b.t.Fatalf("addEntry: %v", err)
	}
	// Recent orders by the real-clock updated field; keep creates out of one millisecond.
	time.Sleep(5 * time.Millisecond)
	return e
}

var dashCardRE = regexp.MustCompile(`<article class="dashboard-card" aria-labelledby="([^"]+)">`)

// dashCards returns the card bodies keyed by heading id, plus the ids in page order. A card runs
// from its opening tag to the next card (or the end of the page section); its rows are nested articles.
func dashCards(body string) (ids []string, cards map[string]string) {
	cards = map[string]string{}
	locs := dashCardRE.FindAllStringSubmatchIndex(body, -1)
	for n, m := range locs {
		end := strings.Index(body[m[1]:], "</section>")
		if n+1 < len(locs) {
			end = locs[n+1][0] - m[1]
		}
		id := body[m[2]:m[3]]
		ids = append(ids, id)
		cards[id] = body[m[1] : m[1]+end]
	}
	return ids, cards
}
func TestDashboardSignedOutGoesToSignIn(t *testing.T) {
	b := newBillEnv(t, defaultBillNow(t))
	runLang(t, b.app, "signed out /", langCall{
		method: http.MethodGet, url: "/", status: http.StatusSeeOther,
		check: func(t testing.TB, res *http.Response, _ string) {
			if loc := res.Header.Get("Location"); loc != "/login" {
				t.Errorf("Location = %q, want /login", loc)
			}
		},
	})
}

func TestDashboardStructureNavAndEmptyStates(t *testing.T) {
	b := newBillEnv(t, defaultBillNow(t))
	for _, lang := range []string{"en", "ta"} {
		tr := b.tr(lang)
		b.call(lang, http.MethodGet, "/", nil, false, http.StatusOK, func(t testing.TB, _ *http.Response, body string) {
			mustContain(t, body,
				"<title>"+esc(tr.T("dashboard.title"))+"</title>",
				`<a href="/" class="brand-link">`,
				`<a href="/" aria-current="page" title=`,
			)
			if n := strings.Count(body, `aria-current="page"`); n != 1 {
				t.Errorf("aria-current count = %d, want 1", n)
			}
			// Column order: Dashboard; Add, Ledger, Bills; Summary; Categories, Tags; Import / Export, Trash.
			// Settings and Sign out are in the account panel, after the column.
			nav := regexp.MustCompile(`(?s)<nav\b.*?</nav>`).FindString(body)
			last := -1
			for _, needle := range []string{
				`<a href="/"`, `<a href="/add"`, `<a href="/ledger"`, `<a href="/bills"`,
				`<a href="/summary"`, `<a href="/categories"`, `<a href="/tags"`, `<a href="/data"`, `<a href="/trash"`,
			} {
				i := strings.Index(nav, needle)
				if i < 0 || i <= last {
					t.Fatalf("nav order broken at %s (pos %d, last %d)", needle, i, last)
				}
				last = i
			}
			if strings.Contains(nav, `href="/settings"`) || strings.Contains(nav, `/logout`) {
				t.Error("Settings and Sign out must not be in the column")
			}
			if si, lo := strings.Index(body, `<a href="/settings"`), strings.Index(body, `action="/logout"`); si < strings.LastIndex(body, `</nav>`) || lo < si {
				t.Errorf("account panel order wrong: settings=%d logout=%d", si, lo)
			}
			ids, cards := dashCards(body)
			want := []string{"dashboard-due-heading", "dashboard-month-heading", "dashboard-recent-heading"}
			if strings.Join(ids, ",") != strings.Join(want, ",") {
				t.Fatalf("card order = %v, want %v", ids, want)
			}
			for _, id := range want {
				if !strings.Contains(body, `<h2 id="`+id+`">`) {
					t.Errorf("missing h2 %s", id)
				}
			}
			mustContain(t, cards["dashboard-due-heading"], esc(tr.T("dashboard.due_empty_no_bills")),
				esc(tr.T("dashboard.add_bill_cta")), `href="/bills"`)
			mustNotContain(t, cards["dashboard-due-heading"], "/pay")
			mustContain(t, cards["dashboard-month-heading"], esc(tr.T("dashboard.month_empty")),
				esc(tr.T("summary.empty_cta")), `href="/add"`)
			mustContain(t, cards["dashboard-recent-heading"], esc(tr.T("dashboard.recent_empty")), esc(tr.T("add.recent_heading")))
			mainHTML := body[strings.Index(body, "<main"):strings.Index(body, "</main>")]
			mustNotContain(t, mainHTML, "<form", "<input", "quickadd.js")
			if lang == "ta" {
				assertLocalized(t, enKeys(t), body, true)
			}
			assertIconsDecorative(t, body)
		})
	}
}

func TestDashboardDueSoonCard(t *testing.T) {
	b := newBillEnv(t, defaultBillNow(t)) // today = 2026-12-10
	overdue := b.createBill(bills.Input{Name: "Rent", Amount: "12000", Cycle: bills.CycleMonthly, DueDate: "2026-12-09"})
	today := b.createBill(bills.Input{Name: "Phone", Amount: "100.50", Cycle: bills.CycleMonthly, DueDate: "2026-12-10"})
	edge6 := b.createBill(bills.Input{Name: "Water", Amount: "100", Cycle: bills.CycleMonthly, DueDate: "2026-12-16"})
	b.createBill(bills.Input{Name: "Edge7Upcoming", Amount: "100", Cycle: bills.CycleMonthly, DueDate: "2026-12-17"})
	paused := b.createBill(bills.Input{Name: "PausedBill", Amount: "100", Cycle: bills.CycleMonthly, DueDate: "2026-12-11"})
	if _, err := b.svc.SetActive(t.Context(), b.acc, paused.ID, false); err != nil {
		t.Fatal(err)
	}
	deleted := b.createBill(bills.Input{Name: "DeletedBill", Amount: "100", Cycle: bills.CycleMonthly, DueDate: "2026-12-11"})
	if _, err := b.svc.SoftDelete(t.Context(), b.acc, deleted.ID); err != nil {
		t.Fatal(err)
	}
	settled := b.createBill(bills.Input{Name: "SettledBill", Amount: "100", Cycle: bills.CycleOnce, DueDate: "2026-12-11"})
	if _, err := b.svc.SetActive(t.Context(), b.acc, settled.ID, false); err != nil {
		t.Fatal(err)
	}
	acc2, _ := createSecondAccountUser(t, b.app)
	cat2, err := b.lsvc.CreateCategory(t.Context(), acc2, "Other Cat")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := b.svc.Create(t.Context(), acc2, bills.Input{Name: "OtherAccountBill", Amount: "100", CategoryID: cat2.ID, Cycle: bills.CycleMonthly, DueDate: "2026-12-10"}); err != nil {
		t.Fatal(err)
	}

	for _, lang := range []string{"en", "ta"} {
		tr := b.tr(lang)
		b.call(lang, http.MethodGet, "/", nil, false, http.StatusOK, func(t testing.TB, _ *http.Response, body string) {
			_, cards := dashCards(body)
			due := cards["dashboard-due-heading"]
			mustNotContain(t, due, "Edge7Upcoming", "PausedBill", "DeletedBill", "SettledBill", "OtherAccountBill",
				esc(tr.T("dashboard.due_empty")), esc(tr.T("dashboard.due_empty_no_bills")))
			pr, pp, pw := strings.Index(due, "Rent"), strings.Index(due, "Phone"), strings.Index(due, "Water")
			if pr < 0 || !(pr < pp && pp < pw) {
				t.Errorf("order wrong: Rent=%d Phone=%d Water=%d", pr, pp, pw)
			}
			mustContain(t, due,
				"bill-badge-overdue", esc(tr.T("bills.status_overdue")),
				"bill-badge-due-soon", esc(tr.T("bills.status_due_soon")),
				"₹12,000", "₹100.50",
				esc(tr.T("bills.overdue_since", "date", formatDateLongTest(tr, "2026-12-09"))),
				esc(tr.T("bills.due_on", "date", formatDateLongTest(tr, "2026-12-10"))),
				esc(tr.T("bills.due_on", "date", formatDateLongTest(tr, "2026-12-16"))),
				esc(tr.T("dashboard.view_all_bills")), `href="/bills"`,
			)
			for _, bl := range []bills.Bill{overdue, today, edge6} {
				mustContain(t, due, `href="/bills/`+bl.ID+`/pay"`, `aria-label="`+esc(tr.T("bills.mark_paid_aria", "name", bl.Name))+`"`)
			}
			mustNotContain(t, due, "hx-", "/skip")
			if lang == "ta" {
				assertLocalized(t, enKeys(t), body, true)
			}
		})
	}
}

func TestDashboardDueSoonLimitAndNothingDueState(t *testing.T) {
	b := newBillEnv(t, defaultBillNow(t))
	en := b.tr("en")
	b.createBill(bills.Input{Name: "FarOff", Amount: "100", Cycle: bills.CycleMonthly, DueDate: "2026-12-25"})
	b.call("en", http.MethodGet, "/", nil, false, http.StatusOK, func(t testing.TB, _ *http.Response, body string) {
		_, cards := dashCards(body)
		mustContain(t, cards["dashboard-due-heading"], esc(en.T("dashboard.due_empty")), `href="/bills"`)
		mustNotContain(t, cards["dashboard-due-heading"], "FarOff", esc(en.T("dashboard.due_empty_no_bills")), esc(en.T("dashboard.add_bill_cta")))
	})
	for _, d := range []string{"2026-12-01", "2026-12-02", "2026-12-03", "2026-12-04", "2026-12-12", "2026-12-13", "2026-12-14"} {
		b.createBill(bills.Input{Name: "Seven-" + d, Amount: "100", Cycle: bills.CycleMonthly, DueDate: d})
	}
	b.call("en", http.MethodGet, "/", nil, false, http.StatusOK, func(t testing.TB, _ *http.Response, body string) {
		_, cards := dashCards(body)
		due := cards["dashboard-due-heading"]
		if n := strings.Count(due, `class="bill-row"`); n != 5 {
			t.Errorf("rows = %d, want 5", n)
		}
		mustContain(t, due, "Seven-2026-12-01", "Seven-2026-12-04", "Seven-2026-12-12")
		mustNotContain(t, due, "Seven-2026-12-13", "Seven-2026-12-14")
	})
}

var (
	totalRE = regexp.MustCompile(`summary-total-amount">([^<]+)<`)
	catRE   = regexp.MustCompile(`(?s)<a class="summary-category-row" href="([^"]+)">\s*<span class="summary-category-name">([^<]+)</span>\s*<span class="amount">([^<]+)</span>`)
)

func TestDashboardThisMonthMatchesSummary(t *testing.T) {
	b := newBillEnv(t, defaultBillNow(t))
	en := b.tr("en")
	food := getSeededCategoryID(t, b.app, b.acc, "Food & Dining")
	trans := getSeededCategoryID(t, b.app, b.acc, "Transport")
	groc := getSeededCategoryID(t, b.app, b.acc, "Groceries")
	b.addEntry(food, "300", "2026-12-02", "a")
	b.addEntry(b.catID, "900", "2026-12-03", "b")
	b.addEntry(trans, "50", "2026-12-04", "c")
	b.addEntry(groc, "10", "2026-12-05", "d")
	b.addEntry(food, "7777", "2026-11-30", "last month")

	var sumBody string
	b.call("en", http.MethodGet, "/summary?month=2026-12", nil, false, http.StatusOK, func(t testing.TB, _ *http.Response, body string) { sumBody = body })
	b.call("en", http.MethodGet, "/", nil, false, http.StatusOK, func(t testing.TB, _ *http.Response, body string) {
		_, cards := dashCards(body)
		month := cards["dashboard-month-heading"]
		st := totalRE.FindStringSubmatch(sumBody)
		dt := totalRE.FindStringSubmatch(month)
		if st == nil || dt == nil || st[1] != dt[1] || st[1] != "₹1,260" {
			t.Fatalf("totals summary=%v dashboard=%v", st, dt)
		}
		sc := catRE.FindAllStringSubmatch(sumBody, -1)
		dc := catRE.FindAllStringSubmatch(month, -1)
		if len(dc) != 3 || len(sc) < 4 {
			t.Fatalf("top categories: dashboard=%d summary=%d", len(dc), len(sc))
		}
		for i := range dc {
			if dc[i][1] != sc[i][1] || dc[i][2] != sc[i][2] || dc[i][3] != sc[i][3] {
				t.Errorf("top %d differs: dashboard=%v summary=%v", i, dc[i][1:], sc[i][1:])
			}
		}
		mustContain(t, month, `href="/ledger?month=2026-12&amp;category=`+b.catID+`"`,
			esc(en.T("dashboard.month_top")), esc(en.T("dashboard.view_summary")), `href="/summary"`)
		mustNotContain(t, month, "Groceries", esc(en.T("dashboard.month_empty")))
	})
}

func TestDashboardRecentCard(t *testing.T) {
	b := newBillEnv(t, defaultBillNow(t))
	en := b.tr("en")
	food := getSeededCategoryID(t, b.app, b.acc, "Food & Dining")
	for i, d := range []string{"2026-12-01", "2026-12-02", "2026-12-03", "2026-12-04", "2026-12-05", "2026-12-06", "2026-12-07"} {
		b.addEntry(food, "10", d, "note-"+string(rune('a'+i)))
	}
	acc2, _ := createSecondAccountUser(t, b.app)
	cat2, err := b.lsvc.CreateCategory(t.Context(), acc2, "Other Cat")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := b.lsvc.Create(t.Context(), acc2, b.userID(), ledger.Input{Amount: "5", CategoryID: cat2.ID, OccurredOn: "2026-12-09", Note: "other-account"}); err != nil {
		t.Fatal(err)
	}
	b.call("en", http.MethodGet, "/", nil, false, http.StatusOK, func(t testing.TB, _ *http.Response, body string) {
		_, cards := dashCards(body)
		rec := cards["dashboard-recent-heading"]
		if n := strings.Count(rec, `class="expense-row"`); n != 5 {
			t.Errorf("rows = %d, want 5", n)
		}
		g, c := strings.Index(rec, "note-g"), strings.Index(rec, "note-c")
		if g < 0 || c < 0 || g > c {
			t.Errorf("newest first broken: g=%d c=%d", g, c)
		}
		mustNotContain(t, rec, "note-a", "note-b", "other-account", "/edit", "hx-", "<button", esc(en.T("expense.edit")), esc(en.T("expense.delete")))
		mustContain(t, rec, `href="/ledger"`, esc(en.T("dashboard.view_ledger")))
		mustNotContain(t, cards["dashboard-month-heading"], "other-account")
	})
}

func TestLoginLandsOnDashboardAndHonoursNext(t *testing.T) {
	b := newBillEnv(t, defaultBillNow(t))
	cfg := testConfig()
	for _, tc := range []struct{ next, want string }{
		{"", "/"}, {"/ledger", "/ledger"}, {"//evil.example", "/"}, {"https://evil.example/x", "/"},
	} {
		form := url.Values{"email": {cfg.UserEmail}, "password": {cfg.UserPassword}, "next": {tc.next}}
		runLang(t, b.app, "login next="+tc.next, langCall{
			method: http.MethodPost, url: "/login", form: form, status: http.StatusSeeOther,
			check: func(t testing.TB, res *http.Response, _ string) {
				if loc := res.Header.Get("Location"); loc != tc.want {
					t.Errorf("Location = %q, want %q", loc, tc.want)
				}
			},
		})
	}
}

func TestNavMarksCurrentPage(t *testing.T) {
	b := newBillEnv(t, defaultBillNow(t))
	for _, path := range []string{"/summary", "/bills", "/add", "/ledger"} {
		b.call("en", http.MethodGet, path, nil, false, http.StatusOK, func(t testing.TB, _ *http.Response, body string) {
			mustContain(t, body, `<a href="`+path+`" aria-current="page" title=`)
			if n := strings.Count(body, `aria-current="page"`); n != 1 {
				t.Errorf("%s: aria-current count = %d", path, n)
			}
		})
	}
}

// TestRecentShowsLastAddedOrEditedOnAddAndDashboard checks the Recent order
// (last added or edited first), the limits (Add 10, Dashboard 5) and that the
// Ledger still sorts by expense date.
func TestRecentShowsLastAddedOrEditedOnAddAndDashboard(t *testing.T) {
	b := newBillEnv(t, defaultBillNow(t))
	food := getSeededCategoryID(t, b.app, b.acc, "Food & Dining")
	var ids []string
	for i := 1; i <= 12; i++ {
		ids = append(ids, b.addEntry(food, "10", "2026-12-05", fmt.Sprintf("seq-%02d", i)).ID)
	}
	// A back-dated add is the newest, then an edit of the oldest entry is newer still.
	back := b.addEntry(food, "10", "2026-11-03", "back-dated")
	if _, err := b.lsvc.Update(t.Context(), b.acc, ids[0], ledger.Input{
		Amount: "10", CategoryID: food, OccurredOn: "2026-12-05", Note: "seq-01 edited",
	}); err != nil {
		t.Fatalf("Update: %v", err)
	}

	// Expected newest-updated first: the edited seq-01, back-dated, seq-12, seq-11, ...
	want := []string{"seq-01 edited", "back-dated", "seq-12", "seq-11", "seq-10", "seq-09", "seq-08", "seq-07", "seq-06", "seq-05"}
	assertOrder := func(t testing.TB, section string, notes []string) {
		t.Helper()
		last := -1
		for _, n := range notes {
			i := strings.Index(section, ">"+n+"<")
			if i < 0 {
				i = strings.Index(section, n)
			}
			if i < 0 {
				t.Errorf("note %q missing from section", n)
				return
			}
			if i <= last {
				t.Errorf("note %q out of order", n)
			}
			last = i
		}
	}
	b.call("en", http.MethodGet, "/add", nil, false, http.StatusOK, func(t testing.TB, _ *http.Response, body string) {
		section := body[strings.Index(body, `id="recent-list"`):]
		if n := strings.Count(section, `class="expense-row"`); n != 10 {
			t.Errorf("Add recent rows = %d, want 10", n)
		}
		assertOrder(t, section, want)
		mustNotContain(t, section, "seq-04", "seq-03", "seq-02")
	})
	b.call("en", http.MethodGet, "/", nil, false, http.StatusOK, func(t testing.TB, _ *http.Response, body string) {
		_, cards := dashCards(body)
		rec := cards["dashboard-recent-heading"]
		if n := strings.Count(rec, `class="expense-row"`); n != 5 {
			t.Errorf("Dashboard recent rows = %d, want 5", n)
		}
		assertOrder(t, rec, want[:5])
		mustNotContain(t, rec, "seq-09", "seq-08")
	})
	// Ledger: December is still by expense date (same date: created order), and the
	// back-dated entry sits under November.
	b.call("en", http.MethodGet, "/ledger?month=2026-11", nil, false, http.StatusOK, func(t testing.TB, _ *http.Response, body string) {
		mustContain(t, body, back.ID)
	})
	b.call("en", http.MethodGet, "/ledger?month=2026-12", nil, false, http.StatusOK, func(t testing.TB, _ *http.Response, body string) {
		mustNotContain(t, body, back.ID)
		// The edited entry did not move: same expense date, so it stays below the newer-created ones.
		if hi, lo := strings.Index(body, "seq-12"), strings.Index(body, "seq-01 edited"); hi < 0 || lo < 0 || hi > lo {
			t.Errorf("Ledger order changed by the edit: seq-12 at %d, seq-01 edited at %d", hi, lo)
		}
	})
}
