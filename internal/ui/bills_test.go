package ui_test

import (
	"log/slog"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/pocketbase/pocketbase/core"
	"github.com/pocketbase/pocketbase/tests"
	"github.com/vteial/oorangadi/internal/bills"
	"github.com/vteial/oorangadi/internal/i18n"
	"github.com/vteial/oorangadi/internal/ledger"
	"github.com/vteial/oorangadi/internal/money"
	"github.com/vteial/oorangadi/internal/seed"
	"github.com/vteial/oorangadi/internal/ui"
)

type billEnv struct {
	t      *testing.T
	app    *tests.TestApp
	svc    *bills.Service
	lsvc   *ledger.Service
	acc    string
	catID  string
	tok    string
	now    time.Time
	logs   *syncBuffer
	bundle *i18n.Bundle
}

func newBillEnv(t *testing.T, now time.Time) *billEnv {
	t.Helper()
	app, err := tests.NewTestApp(t.TempDir())
	if err != nil {
		t.Fatalf("NewTestApp failed: %v", err)
	}
	cfg := testConfig()
	if err := seed.Run(app, cfg, discardLogger()); err != nil {
		t.Fatalf("seed.Run failed: %v", err)
	}
	logs := &syncBuffer{}
	logger := slog.New(slog.NewJSONHandler(logs, nil))
	loc := ist(t)
	nowFn := func() time.Time { return now }
	app.OnServe().BindFunc(func(se *core.ServeEvent) error {
		opts := ui.Options{Location: loc, AIMode: "rules", Now: nowFn}
		if err := ui.RegisterWithOptions(se.Router, opts, logger); err != nil {
			return err
		}
		return se.Next()
	})

	user, err := app.FindAuthRecordByEmail("users", cfg.UserEmail)
	if err != nil {
		t.Fatalf("find seeded user: %v", err)
	}
	tok, err := user.NewAuthToken()
	if err != nil {
		t.Fatalf("NewAuthToken: %v", err)
	}
	bundle, err := i18n.New(nil)
	if err != nil {
		t.Fatal(err)
	}
	acc := user.GetString("account")
	catID := getSeededCategoryID(t, app, acc, "Bills & Utilities")
	return &billEnv{
		t:      t,
		app:    app,
		svc:    bills.New(app, loc, nowFn),
		lsvc:   ledger.New(app, loc).WithNow(nowFn),
		acc:    acc,
		catID:  catID,
		tok:    tok,
		now:    now,
		logs:   logs,
		bundle: bundle,
	}
}

func defaultBillNow(t *testing.T) time.Time {
	t.Helper()
	return time.Date(2026, time.December, 10, 10, 0, 0, 0, ist(t))
}

func (b *billEnv) tr(lang string) *i18n.Translator { return b.bundle.Translator(lang) }

func (b *billEnv) cookie(lang string) string {
	return ui.SessionCookieName + "=" + b.tok + "; lang=" + lang
}

func (b *billEnv) call(lang, method, path string, form url.Values, htmx bool, status int, check func(t testing.TB, res *http.Response, body string)) {
	b.t.Helper()
	c := langCall{method: method, url: path, status: status, cookie: b.cookie(lang), form: form, check: check}
	if htmx {
		c.headers = map[string]string{"HX-Request": "true"}
	}
	runLang(b.t, b.app, lang+" "+method+" "+path, c)
}

func (b *billEnv) createBill(in bills.Input) bills.Bill {
	b.t.Helper()
	if in.CategoryID == "" {
		in.CategoryID = b.catID
	}
	created, err := b.svc.Create(b.t.Context(), b.acc, in)
	if err != nil {
		b.t.Fatalf("createBill(%+v): %v", in, err)
	}
	return created
}

func billRowHTML(t testing.TB, body, id string) string {
	t.Helper()
	re := regexp.MustCompile(`(?s)<article id="bill-row-` + regexp.QuoteMeta(id) + `".*?</article>`)
	m := re.FindString(body)
	if m == "" {
		t.Fatalf("bill row %s not found in body", id)
	}
	return m
}

func TestBillsPageRequiresSignInAndRefusesCrossSite(t *testing.T) {
	b := newBillEnv(t, defaultBillNow(t))
	created := b.createBill(bills.Input{
		Name:    "Fiber",
		Amount:  "999",
		Cycle:   bills.CycleMonthly,
		DueDate: "2026-12-15",
	})

	for _, path := range []string{"/bills", "/bills/" + created.ID + "/edit"} {
		runLang(t, b.app, "signed out GET "+path, langCall{
			method: http.MethodGet, url: path, status: http.StatusSeeOther,
			check: func(t testing.TB, res *http.Response, _ string) {
				if loc := res.Header.Get("Location"); !strings.HasPrefix(loc, "/login") {
					t.Errorf("Location = %q, want /login", loc)
				}
			},
		})
		runLang(t, b.app, "signed out htmx GET "+path, langCall{
			method: http.MethodGet, url: path, status: http.StatusUnauthorized,
			headers: map[string]string{"HX-Request": "true"},
			check: func(t testing.TB, res *http.Response, _ string) {
				if redir := res.Header.Get("HX-Redirect"); redir != "/login" {
					t.Errorf("HX-Redirect = %q, want /login", redir)
				}
			},
		})
	}

	posts := []struct {
		path string
		form url.Values
	}{
		{"/bills", url.Values{"name": {"Evil"}, "amount": {"100"}, "category_id": {b.catID}, "cycle": {"monthly"}, "due_date": {"2026-12-10"}}},
		{"/bills/" + created.ID, url.Values{"name": {"Evil"}, "amount": {"100"}, "category_id": {b.catID}, "cycle": {"monthly"}, "due_date": {"2026-12-10"}}},
		{"/bills/" + created.ID + "/pause", url.Values{}},
		{"/bills/" + created.ID + "/resume", url.Values{}},
		{"/bills/" + created.ID + "/delete", url.Values{}},
		{"/bills/" + created.ID + "/restore", url.Values{}},
	}
	for _, p := range posts {
		runLang(t, b.app, "cross-site "+p.path, langCall{
			method: http.MethodPost, url: p.path, cookie: b.cookie("en"), form: p.form, status: http.StatusForbidden,
			headers: map[string]string{"Sec-Fetch-Site": "cross-site", "Origin": "https://evil.example"},
		})
		runLang(t, b.app, "signed out "+p.path, langCall{
			method: http.MethodPost, url: p.path, form: p.form, status: http.StatusSeeOther,
			check: func(t testing.TB, res *http.Response, _ string) {
				if loc := res.Header.Get("Location"); !strings.HasPrefix(loc, "/login") {
					t.Errorf("Location = %q, want /login", loc)
				}
			},
		})
		runLang(t, b.app, "signed out htmx "+p.path, langCall{
			method: http.MethodPost, url: p.path, form: p.form, status: http.StatusUnauthorized,
			headers: map[string]string{"HX-Request": "true"},
		})
	}

	got, err := b.svc.Get(t.Context(), b.acc, created.ID)
	if err != nil {
		t.Fatal(err)
	}
	if got.Name != "Fiber" || !got.Active || got.DeletedAt != "" {
		t.Errorf("refused request mutated bill: %+v", got)
	}
}

func TestBillsPageEmptyStateAndMoreNav(t *testing.T) {
	b := newBillEnv(t, defaultBillNow(t))

	// Also verify an archived category does not appear in the add form category dropdown.
	archCat, err := b.lsvc.CreateCategory(t.Context(), b.acc, "Archived Utility")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := b.lsvc.ArchiveCategory(t.Context(), b.acc, archCat.ID); err != nil {
		t.Fatal(err)
	}

	for _, lang := range []string{"en", "ta"} {
		tr := b.tr(lang)
		b.call(lang, http.MethodGet, "/bills", nil, false, http.StatusOK, func(t testing.TB, _ *http.Response, body string) {
			for _, key := range []string{
				"bills.title", "bills.heading", "bills.hint", "bills.add_heading",
				"bills.name_label", "form.amount", "form.category", "form.payment_method",
				"bills.cycle_label", "bills.due_date_label", "form.note", "form.save",
				"bills.empty", "nav.bills",
			} {
				mustContain(t, body, esc(tr.T(key)))
			}
			// Top nav stays Add, Ledger, Summary, More (not changed to Dashboard in B2).
			mustContain(t, body, `<a href="/add"`, `<a href="/ledger"`, `<a href="/summary"`, `<a href="/bills" aria-current="page">`)
			if !iconThenLabel(body, `<a href="/bills"`, `</a>`, tr.T("nav.bills")) {
				t.Error("More menu Bills link lacks icon-bills before label")
			}
			// Default due date is today in APP_TZ (2026-12-10) and monthly selected.
			mustContain(t, body, `value="2026-12-10"`, `<option value="monthly" selected>`)
			// Archived category excluded.
			mustNotContain(t, body, archCat.ID, "Archived Utility")
			// Mark paid / Skip / Settled must not appear in B2.
			mustNotContain(t, body, "/pay", "/skip", "Mark paid", "Skip this cycle")
			if n := strings.Count(body, "<h1"); n != 1 {
				t.Errorf("h1 count = %d, want 1", n)
			}
			assertIconsDecorative(t, body)
			if lang == "ta" {
				assertLocalized(t, enKeys(t), body, true)
			} else if hasTamil(body) {
				t.Error("English Bills page contains Tamil text")
			}
		})
	}
	if out := b.logs.String(); strings.Contains(out, "missing i18n key") || strings.Contains(out, `"level":"WARN"`) {
		t.Errorf("unexpected logs: %s", out)
	}
}

func TestBillsSectionsOrderBadgesAndCashFlow(t *testing.T) {
	// Today is 2026-12-10 IST.
	b := newBillEnv(t, defaultBillNow(t))

	// Create one bill for every section and boundary:
	// - yesterday (2026-12-09) -> overdue
	// - today (2026-12-10) & today+6 (2026-12-16) -> due_soon
	// - today+7 (2026-12-17) -> upcoming
	// - inactive -> paused
	overdue := b.createBill(bills.Input{
		Name:    "House Rent",
		Amount:  "12000",
		Cycle:   bills.CycleMonthly,
		DueDate: "2026-12-09",
	})
	dueToday := b.createBill(bills.Input{
		Name:          "Broadband",
		Amount:        "100.00", // quarterly: 10000 paise -> 10000/3 = 3333 paise normalized
		Cycle:         bills.CycleQuarterly,
		DueDate:       "2026-12-10",
		PaymentMethod: "upi",
	})
	dueBoundary6 := b.createBill(bills.Input{
		Name:    "Domain Renewal",
		Amount:  "100.00", // yearly: 10000 paise -> 10000/12 = 833 paise normalized
		Cycle:   bills.CycleYearly,
		DueDate: "2026-12-16",
	})
	upcoming7 := b.createBill(bills.Input{
		Name:    "Concert Ticket",
		Amount:  "500",
		Cycle:   bills.CycleOnce,
		DueDate: "2026-12-17",
		Note:    "non-recurring",
	})
	paused := b.createBill(bills.Input{
		Name:    "Gym Club",
		Amount:  "1500",
		Cycle:   bills.CycleMonthly,
		DueDate: "2026-12-11",
	})
	if _, err := b.svc.SetActive(t.Context(), b.acc, paused.ID, false); err != nil {
		t.Fatal(err)
	}

	// Expected Due30: dueToday (10000) + dueBoundary6 (10000) + upcoming7 (50000) = 70000 -> ₹700
	// (overdue is < today so excluded from Due30; paused is inactive so excluded).
	wantDue30 := money.Format(70000, money.List)
	// Expected MonthlyNormalized: overdue (1200000) + dueToday (10000/3=3333) + dueBoundary6 (10000/12=833) + upcoming7 (once=0) = 1204166 -> ₹12,041.66
	wantMonthly := money.Format(1204166, money.List)

	for _, lang := range []string{"en", "ta"} {
		tr := b.tr(lang)
		b.call(lang, http.MethodGet, "/bills", nil, false, http.StatusOK, func(t testing.TB, _ *http.Response, body string) {
			// Verify strict section order: Overdue < Due soon < Upcoming < Paused.
			posOverdue := strings.Index(body, `data-bill-section="overdue"`)
			posDueSoon := strings.Index(body, `data-bill-section="due_soon"`)
			posUpcoming := strings.Index(body, `data-bill-section="upcoming"`)
			posPaused := strings.Index(body, `data-bill-section="paused"`)
			if posOverdue < 0 || posDueSoon < 0 || posUpcoming < 0 || posPaused < 0 {
				t.Fatalf("missing section(s): overdue=%d due_soon=%d upcoming=%d paused=%d", posOverdue, posDueSoon, posUpcoming, posPaused)
			}
			if !(posOverdue < posDueSoon && posDueSoon < posUpcoming && posUpcoming < posPaused) {
				t.Errorf("section order wrong: overdue=%d due_soon=%d upcoming=%d paused=%d", posOverdue, posDueSoon, posUpcoming, posPaused)
			}

			// Verify cash-flow figures.
			mustContain(t, body, esc(tr.T("bills.cashflow_30")), wantDue30, esc(tr.T("bills.cashflow_monthly")), wantMonthly)

			// Verify badges and due texts on each row.
			rOverdue := billRowHTML(t, body, overdue.ID)
			mustContain(t, rOverdue, "bill-badge-overdue", esc(tr.T("bills.status_overdue")),
				esc(tr.T("bills.overdue_since", "date", tr.T("date.short", "day", "9", "month", tr.T("month.short.12")))),
				esc(tr.T("bills.cycle.monthly")), "₹12,000")

			rDue0 := billRowHTML(t, body, dueToday.ID)
			mustContain(t, rDue0, "bill-badge-due-soon", esc(tr.T("bills.status_due_soon")),
				esc(tr.T("bills.due_on", "date", tr.T("date.short", "day", "10", "month", tr.T("month.short.12")))),
				esc(tr.T("bills.cycle.quarterly")), esc(tr.T("payment.upi")))

			rDue6 := billRowHTML(t, body, dueBoundary6.ID)
			mustContain(t, rDue6, "bill-badge-due-soon", esc(tr.T("bills.status_due_soon")),
				esc(tr.T("bills.due_on", "date", tr.T("date.short", "day", "16", "month", tr.T("month.short.12")))),
				esc(tr.T("bills.cycle.yearly")))

			rUp7 := billRowHTML(t, body, upcoming7.ID)
			mustContain(t, rUp7, "bill-badge-upcoming", esc(tr.T("bills.status_upcoming")),
				esc(tr.T("bills.due_on", "date", tr.T("date.short", "day", "17", "month", tr.T("month.short.12")))),
				esc(tr.T("bills.cycle.once")), "non-recurring")

			rPaused := billRowHTML(t, body, paused.ID)
			mustContain(t, rPaused, "bill-badge-paused", esc(tr.T("bills.status_paused")),
				esc(tr.T("bills.resume")))
			mustNotContain(t, rPaused, "/pause")

			if lang == "ta" {
				assertLocalized(t, enKeys(t), body, true)
			}
		})
	}

	// Empty sections are hidden when no bills fall into them.
	if _, err := b.svc.SoftDelete(t.Context(), b.acc, upcoming7.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := b.svc.SoftDelete(t.Context(), b.acc, paused.ID); err != nil {
		t.Fatal(err)
	}
	b.call("en", http.MethodGet, "/bills", nil, false, http.StatusOK, func(t testing.TB, _ *http.Response, body string) {
		mustContain(t, body, `data-bill-section="overdue"`, `data-bill-section="due_soon"`)
		mustNotContain(t, body, `data-bill-section="upcoming"`, `data-bill-section="paused"`)
	})
}

func TestBillCreateValidAndInvalid(t *testing.T) {
	b := newBillEnv(t, defaultBillNow(t))
	archCat, err := b.lsvc.CreateCategory(t.Context(), b.acc, "Old Cat")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := b.lsvc.ArchiveCategory(t.Context(), b.acc, archCat.ID); err != nil {
		t.Fatal(err)
	}
	accB, _ := createSecondAccountUser(t, b.app)
	catB, err := b.lsvc.CreateCategory(t.Context(), accB, "B Cat")
	if err != nil {
		t.Fatal(err)
	}

	// 1. Valid HTMX create + plain POST create in EN and TA.
	for _, lang := range []string{"en", "ta"} {
		tr := b.tr(lang)
		name := "Water " + lang
		form := url.Values{
			"name":           {"  " + name + "  "},
			"amount":         {"₹1,250"},
			"category_id":    {b.catID},
			"payment_method": {"upi"},
			"cycle":          {"monthly"},
			"due_date":       {"2026-12-12"},
			"note":           {"municipal"},
		}
		b.call(lang, http.MethodPost, "/bills", form, true, http.StatusOK, func(t testing.TB, _ *http.Response, body string) {
			mustContain(t, body, `id="bills-body"`, name, "₹1,250",
				`id="bills-status"`, `hx-swap-oob="outerHTML"`, esc(tr.T("bills.added_status", "name", name)),
				`id="bill-add-form"`)
			mustNotContain(t, body, `aria-invalid`)
			if lang == "ta" {
				assertLocalized(t, enKeys(t), body, false)
			}
		})
	}
	b.call("en", http.MethodPost, "/bills", url.Values{
		"name":        {"Plain Bill"},
		"amount":      {"400"},
		"category_id": {b.catID},
		"cycle":       {"once"},
		"due_date":    {"2026-12-20"},
	}, false, http.StatusSeeOther, func(t testing.TB, res *http.Response, _ string) {
		if loc := res.Header.Get("Location"); loc != "/bills" {
			t.Errorf("Location = %q, want /bills", loc)
		}
	})

	beforeList, err := b.svc.List(t.Context(), b.acc, bills.ListOptions{IncludeDeleted: true})
	if err != nil {
		t.Fatal(err)
	}
	if len(beforeList) != 3 {
		t.Fatalf("created count = %d, want 3", len(beforeList))
	}

	// 2. Table-driven invalid create cases.
	cases := []struct {
		name      string
		overrides map[string]string
		wantKey   string
		wantArgs  []any
	}{
		{
			name:      "blank name",
			overrides: map[string]string{"name": "   "},
			wantKey:   "error.bill_name.required",
		},
		{
			name:      "name over 40 runes",
			overrides: map[string]string{"name": strings.Repeat("ப", 41)},
			wantKey:   "error.bill_name.too_long",
			wantArgs:  []any{"max", 40},
		},
		{
			name:      "zero amount",
			overrides: map[string]string{"amount": "0"},
			wantKey:   "error.amount.zero",
		},
		{
			name:      "negative amount",
			overrides: map[string]string{"amount": "-25"},
			wantKey:   "error.amount.negative",
		},
		{
			name:      "bad amount",
			overrides: map[string]string{"amount": "12.345"},
			wantKey:   "error.amount.too_precise",
		},
		{
			name:      "non-numeric amount",
			overrides: map[string]string{"amount": "abc"},
			wantKey:   "error.amount.invalid_char",
		},
		{
			name:      "archived category",
			overrides: map[string]string{"category_id": archCat.ID},
			wantKey:   "error.category.archived",
		},
		{
			name:      "unknown category",
			overrides: map[string]string{"category_id": "unknowncat123"},
			wantKey:   "error.category.invalid",
		},
		{
			name:      "other account category",
			overrides: map[string]string{"category_id": catB.ID},
			wantKey:   "error.category.invalid",
		},
		{
			name:      "bad cycle",
			overrides: map[string]string{"cycle": "weekly"},
			wantKey:   "error.bill_cycle.invalid",
		},
		{
			name:      "bad due date",
			overrides: map[string]string{"due_date": "2026-02-29"},
			wantKey:   "error.bill_due_date.invalid",
		},
		{
			name:      "empty due date",
			overrides: map[string]string{"due_date": ""},
			wantKey:   "error.bill_due_date.invalid",
		},
		{
			name:      "bad payment method",
			overrides: map[string]string{"payment_method": "crypto"},
			wantKey:   "error.payment_method.invalid",
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			for _, lang := range []string{"en", "ta"} {
				tr := b.tr(lang)
				form := url.Values{
					"name":        {"Valid Name"},
					"amount":      {"250"},
					"category_id": {b.catID},
					"cycle":       {"monthly"},
					"due_date":    {"2026-12-15"},
				}
				for k, v := range tc.overrides {
					form.Set(k, v)
				}
				for _, htmx := range []bool{true, false} {
					b.call(lang, http.MethodPost, "/bills", form, htmx, http.StatusUnprocessableEntity, func(t testing.TB, _ *http.Response, body string) {
						mustContain(t, body, `aria-invalid="true"`, esc(tr.T("form.validation_summary")), esc(tr.T(tc.wantKey, tc.wantArgs...)))
						if !autofocusRe.MatchString(body) {
							t.Error("expected autofocus on add form after validation error")
						}
						if lang == "ta" {
							assertLocalized(t, enKeys(t), body, !htmx)
						}
					})
				}
			}
		})
	}

	// Combined >40-rune name + invalid amount renders both errors simultaneously.
	b.call("en", http.MethodPost, "/bills", url.Values{
		"name":        {strings.Repeat("x", 41)},
		"amount":      {"0"},
		"category_id": {b.catID},
		"cycle":       {"monthly"},
		"due_date":    {"2026-12-15"},
	}, true, http.StatusUnprocessableEntity, func(t testing.TB, _ *http.Response, body string) {
		tr := b.tr("en")
		mustContain(t, body, esc(tr.T("error.bill_name.too_long", "max", 40)), esc(tr.T("error.amount.zero")))
	})

	afterList, err := b.svc.List(t.Context(), b.acc, bills.ListOptions{IncludeDeleted: true})
	if err != nil {
		t.Fatal(err)
	}
	if len(afterList) != len(beforeList) {
		t.Errorf("invalid creates persisted rows: got %d, want %d", len(afterList), len(beforeList))
	}
}

func TestBillEditFlow(t *testing.T) {
	b := newBillEnv(t, defaultBillNow(t))
	created := b.createBill(bills.Input{
		Name:          "Mobile Plan",
		Amount:        "399",
		PaymentMethod: "upi",
		Cycle:         bills.CycleMonthly,
		DueDate:       "2026-12-12", // Due soon
		Note:          "prepaid",
	})

	for _, lang := range []string{"en", "ta"} {
		tr := b.tr(lang)

		// GET edit returns inline edit form (fragment for htmx, full page otherwise).
		b.call(lang, http.MethodGet, "/bills/"+created.ID+"/edit", nil, true, http.StatusOK, func(t testing.TB, _ *http.Response, body string) {
			mustContain(t, body, `id="bill-row-`+created.ID+`"`, `action="/bills/`+created.ID+`"`,
				`value="`+created.Name+`"`, `value="399.00"`, `value="2026-12-12"`,
				esc(tr.T("form.save")), esc(tr.T("form.cancel")))
			mustNotContain(t, body, "<html")
			if !autofocusRe.MatchString(body) {
				t.Error("edit form should autofocus")
			}
			if lang == "ta" {
				assertLocalized(t, enKeys(t), body, false)
			}
		})
		b.call(lang, http.MethodGet, "/bills/"+created.ID+"/edit", nil, false, http.StatusOK, func(t testing.TB, _ *http.Response, body string) {
			mustContain(t, body, "<html", `id="bill-edit-name-`+created.ID+`"`)
		})

		// Invalid update (422) preserves submitted values and does not mutate DB.
		b.call(lang, http.MethodPost, "/bills/"+created.ID, url.Values{
			"name":        {strings.Repeat("a", 41)},
			"amount":      {"0"},
			"category_id": {b.catID},
			"cycle":       {"monthly"},
			"due_date":    {"2026-12-12"},
		}, true, http.StatusUnprocessableEntity, func(t testing.TB, _ *http.Response, body string) {
			mustContain(t, body, `aria-invalid="true"`,
				esc(tr.T("error.bill_name.too_long", "max", 40)),
				esc(tr.T("error.amount.zero")),
				`value="`+strings.Repeat("a", 41)+`"`)
			if lang == "ta" {
				assertLocalized(t, enKeys(t), body, false)
			}
		})
	}

	// Valid update moves row from due_soon (2026-12-12) to upcoming (2026-12-25) and updates amount & cash-flow.
	b.call("en", http.MethodPost, "/bills/"+created.ID, url.Values{
		"name":           {"Fiber Pro"},
		"amount":         {"799"},
		"category_id":    {b.catID},
		"payment_method": {"card"},
		"cycle":          {"monthly"},
		"due_date":       {"2026-12-25"},
		"note":           {"upgraded"},
	}, true, http.StatusOK, func(t testing.TB, _ *http.Response, body string) {
		tr := b.tr("en")
		mustContain(t, body, `data-bill-section="upcoming"`, `id="bill-row-`+created.ID+`"`,
			"Fiber Pro", "₹799", esc(tr.T("bills.updated_status", "name", "Fiber Pro")), esc(tr.T("payment.card")))
		mustNotContain(t, body, `data-bill-section="due_soon"`, `aria-invalid`)
	})

	// Plain POST edit redirects 303 to /bills.
	b.call("en", http.MethodPost, "/bills/"+created.ID, url.Values{
		"name":        {"Fiber Plain"},
		"amount":      {"850"},
		"category_id": {b.catID},
		"cycle":       {"monthly"},
		"due_date":    {"2026-12-25"},
	}, false, http.StatusSeeOther, func(t testing.TB, res *http.Response, _ string) {
		if loc := res.Header.Get("Location"); loc != "/bills" {
			t.Errorf("Location = %q, want /bills", loc)
		}
	})

	got, err := b.svc.Get(t.Context(), b.acc, created.ID)
	if err != nil {
		t.Fatal(err)
	}
	if got.Name != "Fiber Plain" || got.AmountMinor != 85000 || got.DueDateString() != "2026-12-25" {
		t.Errorf("updated bill = %+v", got)
	}
}

func TestBillPauseAndResumeMoveSections(t *testing.T) {
	b := newBillEnv(t, defaultBillNow(t))
	created := b.createBill(bills.Input{
		Name:    "Gym Membership",
		Amount:  "2000",
		Cycle:   bills.CycleMonthly,
		DueDate: "2026-12-12", // Due soon
	})

	for _, lang := range []string{"en", "ta"} {
		tr := b.tr(lang)

		// Pause moves to Paused section and zeroes cash-flow figures.
		b.call(lang, http.MethodPost, "/bills/"+created.ID+"/pause", url.Values{}, true, http.StatusOK, func(t testing.TB, _ *http.Response, body string) {
			mustContain(t, body, `data-bill-section="paused"`, esc(tr.T("bills.status_paused")),
				esc(tr.T("bills.paused_status", "name", created.Name)), "₹0")
			mustNotContain(t, body, `data-bill-section="due_soon"`)
			if lang == "ta" {
				assertLocalized(t, enKeys(t), body, false)
			}
		})

		// Resume moves back to Due soon section and restores cash-flow figures.
		b.call(lang, http.MethodPost, "/bills/"+created.ID+"/resume", url.Values{}, true, http.StatusOK, func(t testing.TB, _ *http.Response, body string) {
			mustContain(t, body, `data-bill-section="due_soon"`, esc(tr.T("bills.status_due_soon")),
				esc(tr.T("bills.resumed_status", "name", created.Name)), "₹2,000")
			mustNotContain(t, body, `data-bill-section="paused"`)
			if lang == "ta" {
				assertLocalized(t, enKeys(t), body, false)
			}
		})
	}

	// Non-HTMX pause and resume redirect 303 to /bills.
	for _, action := range []string{"pause", "resume"} {
		b.call("en", http.MethodPost, "/bills/"+created.ID+"/"+action, url.Values{}, false, http.StatusSeeOther, func(t testing.TB, res *http.Response, _ string) {
			if loc := res.Header.Get("Location"); loc != "/bills" {
				t.Errorf("%s Location = %q, want /bills", action, loc)
			}
		})
	}
}

func TestBillDeleteUndoAndRestore(t *testing.T) {
	b := newBillEnv(t, defaultBillNow(t))
	created := b.createBill(bills.Input{
		Name:    "Streaming",
		Amount:  "499",
		Cycle:   bills.CycleMonthly,
		DueDate: "2026-12-12",
	})

	for _, lang := range []string{"en", "ta"} {
		tr := b.tr(lang)

		// Delete via htmx returns Undo status banner replacing the row and OOB ₹0 cash-flow.
		b.call(lang, http.MethodPost, "/bills/"+created.ID+"/delete", url.Values{}, true, http.StatusOK, func(t testing.TB, _ *http.Response, body string) {
			mustContain(t, body,
				`id="bill-row-`+created.ID+`"`,
				`role="status"`,
				esc(tr.T("bills.deleted_status", "name", created.Name)),
				`action="/bills/`+created.ID+`/restore"`,
				esc(tr.T("expense.undo")),
				`id="bills-cashflow"`, `hx-swap-oob="outerHTML"`, "₹0",
			)
			if !iconThenLabel(body, `<button type="submit"`, `</button>`, tr.T("expense.undo")) {
				t.Error("Undo button lacks icon-undo before label")
			}
			if lang == "ta" {
				assertLocalized(t, enKeys(t), body, false)
			}
		})

		// Restore via htmx brings the bill back into its section and updates cash-flow.
		b.call(lang, http.MethodPost, "/bills/"+created.ID+"/restore", url.Values{}, true, http.StatusOK, func(t testing.TB, _ *http.Response, body string) {
			mustContain(t, body,
				`data-bill-section="due_soon"`,
				`id="bill-row-`+created.ID+`"`,
				created.Name, "₹499",
				esc(tr.T("bills.restored_status", "name", created.Name)),
			)
			if lang == "ta" {
				assertLocalized(t, enKeys(t), body, false)
			}
		})
	}

	// Non-HTMX delete and restore redirect 303 to /bills.
	for _, action := range []string{"delete", "restore"} {
		b.call("en", http.MethodPost, "/bills/"+created.ID+"/"+action, url.Values{}, false, http.StatusSeeOther, func(t testing.TB, res *http.Response, _ string) {
			if loc := res.Header.Get("Location"); loc != "/bills" {
				t.Errorf("%s Location = %q, want /bills", action, loc)
			}
		})
	}
}

func TestBillAccountIsolation(t *testing.T) {
	b := newBillEnv(t, defaultBillNow(t))
	billA := b.createBill(bills.Input{
		Name:    "Account A Private Bill",
		Amount:  "5000",
		Cycle:   bills.CycleMonthly,
		DueDate: "2026-12-12",
	})

	accB, tokB := createSecondAccountUser(t, b.app)
	catB, err := b.lsvc.CreateCategory(t.Context(), accB, "Account B Bills")
	if err != nil {
		t.Fatal(err)
	}

	for _, lang := range []string{"en", "ta"} {
		tr := b.tr(lang)
		cookieB := ui.SessionCookieName + "=" + tokB + "; lang=" + lang

		// Second account never sees Account A's bills on GET /bills.
		runLang(t, b.app, lang+" GET /bills isolation", langCall{
			method: http.MethodGet, url: "/bills", cookie: cookieB, status: http.StatusOK,
			check: func(t testing.TB, _ *http.Response, body string) {
				mustNotContain(t, body, billA.ID, billA.Name)
				mustContain(t, body, esc(tr.T("bills.empty")))
			},
		})

		// Every {id} route returns 404 with error.bill.not_found for Account B.
		for _, tc := range []struct {
			method, path string
			form         url.Values
		}{
			{http.MethodGet, "/bills/" + billA.ID + "/edit", nil},
			{http.MethodPost, "/bills/" + billA.ID, url.Values{"name": {"Hijack"}, "amount": {"1"}, "category_id": {catB.ID}, "cycle": {"monthly"}, "due_date": {"2026-12-12"}}},
			{http.MethodPost, "/bills/" + billA.ID, url.Values{"name": {strings.Repeat("x", 41)}, "amount": {"1"}, "category_id": {catB.ID}, "cycle": {"monthly"}, "due_date": {"2026-12-12"}}},
			{http.MethodPost, "/bills/" + billA.ID + "/pause", url.Values{}},
			{http.MethodPost, "/bills/" + billA.ID + "/resume", url.Values{}},
			{http.MethodPost, "/bills/" + billA.ID + "/delete", url.Values{}},
			{http.MethodPost, "/bills/" + billA.ID + "/restore", url.Values{}},
			{http.MethodGet, "/bills/doesnotexist/edit", nil},
			{http.MethodPost, "/bills/doesnotexist/pause", url.Values{}},
		} {
			for _, htmx := range []bool{true, false} {
				headers := map[string]string{}
				if htmx {
					headers["HX-Request"] = "true"
				}
				runLang(t, b.app, lang+" isolation "+tc.method+" "+tc.path, langCall{
					method: tc.method, url: tc.path, cookie: cookieB, headers: headers, form: tc.form, status: http.StatusNotFound,
					check: func(t testing.TB, _ *http.Response, body string) {
						mustContain(t, body, tr.T("error.bill.not_found"))
						mustNotContain(t, body, billA.Name)
					},
				})
			}
		}
	}

	// Verify Account A's bill remained untouched.
	check, err := b.svc.Get(t.Context(), b.acc, billA.ID)
	if err != nil {
		t.Fatal(err)
	}
	if check.Name != "Account A Private Bill" || !check.Active || check.DeletedAt != "" {
		t.Errorf("billA mutated by Account B: %+v", check)
	}
}

func TestTamilBillsPageHasNoEnglishFallback(t *testing.T) {
	b := newBillEnv(t, defaultBillNow(t))

	overdue := b.createBill(bills.Input{
		Name:    "வாடகை",
		Amount:  "12000",
		Cycle:   bills.CycleMonthly,
		DueDate: "2026-12-09",
	})
	dueSoon := b.createBill(bills.Input{
		Name:    "மின்சாரம்",
		Amount:  "1200",
		Cycle:   bills.CycleQuarterly,
		DueDate: "2026-12-12",
	})
	upcoming := b.createBill(bills.Input{
		Name:    "காப்பீடு",
		Amount:  "6000",
		Cycle:   bills.CycleYearly,
		DueDate: "2026-12-25",
	})
	paused := b.createBill(bills.Input{
		Name:    "ஒருமுறை கட்டணம்",
		Amount:  "500",
		Cycle:   bills.CycleOnce,
		DueDate: "2026-12-20",
	})
	if _, err := b.svc.SetActive(t.Context(), b.acc, paused.ID, false); err != nil {
		t.Fatal(err)
	}

	keys := enKeys(t)
	en := b.tr("en")
	ta := b.tr("ta")

	// Verify full /bills page renders every T12 UI label in Tamil without English fallback.
	b.call("ta", http.MethodGet, "/bills", nil, false, http.StatusOK, func(t testing.TB, _ *http.Response, body string) {
		assertLocalized(t, keys, body, true)
		// Strip the seeded user-data category name ("Bills & Utilities") which intentionally stays untranslated.
		cleanBody := strings.NewReplacer("Bills &amp; Utilities", "", "Bills & Utilities", "").Replace(body)
		for _, k := range []string{
			"nav.bills", "bills.title", "bills.heading", "bills.hint",
			"bills.add_heading", "bills.name_label", "bills.cycle_label",
			"bills.cycle.monthly", "bills.cycle.quarterly", "bills.cycle.yearly", "bills.cycle.once",
			"bills.due_date_label", "bills.status_overdue", "bills.status_due_soon",
			"bills.status_upcoming", "bills.status_paused", "bills.edit",
			"bills.pause", "bills.resume", "bills.delete",
			"bills.cashflow_30", "bills.cashflow_monthly",
		} {
			taVal := esc(ta.T(k))
			enVal := esc(en.T(k))
			mustContain(t, body, taVal)
			if enVal != taVal && strings.Contains(cleanBody, enVal) {
				t.Errorf("Tamil page fell back to English %q for key %q", enVal, k)
			}
		}
	})

	// Exercise edit fragment, validation errors, pause, resume, delete+Undo, restore, and 404 in Tamil.
	for _, tc := range []struct {
		method, path string
		form         url.Values
		status       int
	}{
		{http.MethodGet, "/bills/" + dueSoon.ID + "/edit", nil, http.StatusOK},
		{http.MethodPost, "/bills", url.Values{"name": {""}, "amount": {"0"}, "cycle": {"bad"}, "due_date": {"bad"}}, http.StatusUnprocessableEntity},
		{http.MethodPost, "/bills/" + upcoming.ID, url.Values{"name": {strings.Repeat("அ", 41)}, "amount": {"100"}, "category_id": {b.catID}, "cycle": {"monthly"}, "due_date": {"2026-12-25"}}, http.StatusUnprocessableEntity},
		{http.MethodPost, "/bills/" + overdue.ID + "/pause", url.Values{}, http.StatusOK},
		{http.MethodPost, "/bills/" + overdue.ID + "/resume", url.Values{}, http.StatusOK},
		{http.MethodPost, "/bills/" + paused.ID + "/delete", url.Values{}, http.StatusOK},
		{http.MethodPost, "/bills/" + paused.ID + "/restore", url.Values{}, http.StatusOK},
		{http.MethodGet, "/bills/missing999/edit", nil, http.StatusNotFound},
	} {
		b.call("ta", tc.method, tc.path, tc.form, true, tc.status, func(t testing.TB, _ *http.Response, body string) {
			assertLocalized(t, keys, body, false)
		})
	}

	if out := b.logs.String(); strings.Contains(out, "missing i18n key") || strings.Contains(out, "odd number") || strings.Contains(out, `"level":"WARN"`) || strings.Contains(out, `"level":"ERROR"`) {
		t.Errorf("warnings or errors logged during Tamil bill renders:\n%s", out)
	}
}

func TestBillRowButtonAriaLabels(t *testing.T) {
	b := newBillEnv(t, defaultBillNow(t))

	active := b.createBill(bills.Input{
		Name:    "House Rent",
		Amount:  "12000",
		Cycle:   bills.CycleMonthly,
		DueDate: "2026-12-12",
	})
	paused := b.createBill(bills.Input{
		Name:    "Gym Plan",
		Amount:  "1500",
		Cycle:   bills.CycleQuarterly,
		DueDate: "2026-12-20",
	})
	if _, err := b.svc.SetActive(t.Context(), b.acc, paused.ID, false); err != nil {
		t.Fatal(err)
	}

	tamilVisibleWords := map[string]string{
		"bills.edit":   "திருத்து",
		"bills.pause":  "இடைநிறுத்து",
		"bills.resume": "மீண்டும் தொடங்கு",
		"bills.delete": "நீக்கு",
	}

	extractLink := func(t testing.TB, rowHTML, path string) string {
		t.Helper()
		re := regexp.MustCompile(`(?s)<a\b[^>]*href="` + regexp.QuoteMeta(path) + `"[^>]*>.*?</a>`)
		m := re.FindString(rowHTML)
		if m == "" {
			t.Fatalf("link %s not found in row:\n%s", path, rowHTML)
		}
		return m
	}

	extractFormButton := func(t testing.TB, rowHTML, action string) string {
		t.Helper()
		re := regexp.MustCompile(`(?s)<form\b[^>]*action="` + regexp.QuoteMeta(action) + `"[^>]*>.*?<button\b[^>]*>.*?</button>.*?</form>`)
		m := re.FindString(rowHTML)
		if m == "" {
			t.Fatalf("form button %s not found in row:\n%s", action, rowHTML)
		}
		btnRe := regexp.MustCompile(`(?s)<button\b[^>]*>.*?</button>`)
		btn := btnRe.FindString(m)
		if btn == "" {
			t.Fatalf("button inside form %s not found", action)
		}
		return btn
	}

	for _, lang := range []string{"en", "ta"} {
		tr := b.tr(lang)
		b.call(lang, http.MethodGet, "/bills", nil, false, http.StatusOK, func(t testing.TB, _ *http.Response, body string) {
			activeRow := billRowHTML(t, body, active.ID)
			pausedRow := billRowHTML(t, body, paused.ID)

			type btnCase struct {
				snippet    string
				openTag    string
				closeTag   string
				hasIcon    bool
				billName   string
				ariaKey    string
				visibleKey string
			}

			cases := []btnCase{
				{
					snippet:    extractLink(t, activeRow, "/bills/"+active.ID+"/edit"),
					openTag:    "<a",
					closeTag:   "</a>",
					hasIcon:    true,
					billName:   active.Name,
					ariaKey:    "bills.edit_aria",
					visibleKey: "bills.edit",
				},
				{
					snippet:    extractFormButton(t, activeRow, "/bills/"+active.ID+"/pause"),
					openTag:    "<button",
					closeTag:   "</button>",
					hasIcon:    false,
					billName:   active.Name,
					ariaKey:    "bills.pause_aria",
					visibleKey: "bills.pause",
				},
				{
					snippet:    extractFormButton(t, activeRow, "/bills/"+active.ID+"/delete"),
					openTag:    "<button",
					closeTag:   "</button>",
					hasIcon:    true,
					billName:   active.Name,
					ariaKey:    "bills.delete_aria",
					visibleKey: "bills.delete",
				},
				{
					snippet:    extractLink(t, pausedRow, "/bills/"+paused.ID+"/edit"),
					openTag:    "<a",
					closeTag:   "</a>",
					hasIcon:    true,
					billName:   paused.Name,
					ariaKey:    "bills.edit_aria",
					visibleKey: "bills.edit",
				},
				{
					snippet:    extractFormButton(t, pausedRow, "/bills/"+paused.ID+"/resume"),
					openTag:    "<button",
					closeTag:   "</button>",
					hasIcon:    true,
					billName:   paused.Name,
					ariaKey:    "bills.resume_aria",
					visibleKey: "bills.resume",
				},
				{
					snippet:    extractFormButton(t, pausedRow, "/bills/"+paused.ID+"/delete"),
					openTag:    "<button",
					closeTag:   "</button>",
					hasIcon:    true,
					billName:   paused.Name,
					ariaKey:    "bills.delete_aria",
					visibleKey: "bills.delete",
				},
			}

			for _, tc := range cases {
				wantAria := tr.T(tc.ariaKey, "name", tc.billName)
				wantVisible := tr.T(tc.visibleKey)

				mustContain(t, tc.snippet, `aria-label="`+esc(wantAria)+`"`)
				if !strings.Contains(wantAria, tc.billName) {
					t.Errorf("%s (%s): aria-label %q missing bill name %q", lang, tc.ariaKey, wantAria, tc.billName)
				}
				if !strings.Contains(wantAria, wantVisible) {
					t.Errorf("%s (%s): aria-label %q missing visible label %q", lang, tc.ariaKey, wantAria, wantVisible)
				}
				if lang == "ta" {
					word := tamilVisibleWords[tc.visibleKey]
					if !strings.Contains(wantAria, word) {
						t.Errorf("ta (%s): aria-label %q missing Tamil word %q", tc.ariaKey, wantAria, word)
					}
				}
				if tc.hasIcon {
					if !iconThenLabel(tc.snippet, tc.openTag, tc.closeTag, wantVisible) {
						t.Errorf("%s (%s): expected icon then visible label %q in:\n%s", lang, tc.visibleKey, wantVisible, tc.snippet)
					}
				} else {
					mustContain(t, tc.snippet, ">"+esc(wantVisible)+"</button>")
				}
			}
		})
	}

	if out := b.logs.String(); strings.Contains(out, "missing i18n key") || strings.Contains(out, "odd number") || strings.Contains(out, `"level":"WARN"`) || strings.Contains(out, `"level":"ERROR"`) {
		t.Errorf("warnings or errors logged during aria-label bill renders:\n%s", out)
	}
}
