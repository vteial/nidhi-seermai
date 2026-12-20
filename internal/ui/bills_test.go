package ui_test

import (
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/pocketbase/dbx"
	"github.com/pocketbase/pocketbase/core"
	"github.com/pocketbase/pocketbase/tests"
	"github.com/vteial/nidhi-seermai/internal/bills"
	"github.com/vteial/nidhi-seermai/internal/i18n"
	"github.com/vteial/nidhi-seermai/internal/ledger"
	"github.com/vteial/nidhi-seermai/internal/money"
	"github.com/vteial/nidhi-seermai/internal/seed"
	"github.com/vteial/nidhi-seermai/internal/ui"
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

	for _, path := range []string{"/bills", "/bills/" + created.ID + "/edit", "/bills/" + created.ID + "/pay"} {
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
		{"/bills/" + created.ID + "/pay", url.Values{"amount": {"999"}, "category_id": {b.catID}, "occurred_on": {"2026-12-10"}, "due": {"2026-12-15"}}},
		{"/bills/" + created.ID + "/skip", url.Values{"due": {"2026-12-15"}}},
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

func TestBillsPageEmptyStateAndNav(t *testing.T) {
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
			// The left column links every page; Bills is the current one.
			mustContain(t, body, `<a href="/add"`, `<a href="/ledger"`, `<a href="/summary"`, `<a href="/bills" aria-current="page" title=`)
			if !iconThenLabel(body, `<a href="/bills"`, `</a>`, tr.T("nav.bills")) {
				t.Error("column Bills link lacks icon-bills before label")
			}
			// Default due date is today in APP_TZ (2026-12-10) and monthly selected.
			mustContain(t, body, `value="2026-12-10"`, `<option value="monthly" selected>`)
			// Archived category excluded.
			mustNotContain(t, body, archCat.ID, "Archived Utility")
			// Mark paid / Skip / Settled must not appear in B2.
			// The Project and Tags hints (bills.project_hint, bills.tags_hint) name "Mark paid", so strip them first.
			noHint := strings.ReplaceAll(body, esc(tr.T("bills.project_hint")), "")
			noHint = strings.ReplaceAll(noHint, esc(tr.T("bills.tags_hint")), "")
			mustNotContain(t, noHint, "/pay", "/skip", "Mark paid", "Skip this cycle")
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
				esc(tr.T("bills.overdue_since", "date", formatDateLongTest(tr, "2026-12-09"))),
				esc(tr.T("bills.cycle.monthly")), "₹12,000")

			rDue0 := billRowHTML(t, body, dueToday.ID)
			mustContain(t, rDue0, "bill-badge-due-soon", esc(tr.T("bills.status_due_soon")),
				esc(tr.T("bills.due_on", "date", formatDateLongTest(tr, "2026-12-10"))),
				esc(tr.T("bills.cycle.quarterly")), esc(tr.T("payment.upi")))

			rDue6 := billRowHTML(t, body, dueBoundary6.ID)
			mustContain(t, rDue6, "bill-badge-due-soon", esc(tr.T("bills.status_due_soon")),
				esc(tr.T("bills.due_on", "date", formatDateLongTest(tr, "2026-12-16"))),
				esc(tr.T("bills.cycle.yearly")))

			rUp7 := billRowHTML(t, body, upcoming7.ID)
			mustContain(t, rUp7, "bill-badge-upcoming", esc(tr.T("bills.status_upcoming")),
				esc(tr.T("bills.due_on", "date", formatDateLongTest(tr, "2026-12-17"))),
				esc(tr.T("bills.cycle.once")), "non-recurring")

			rPaused := billRowHTML(t, body, paused.ID)
			mustContain(t, rPaused, "bill-badge-paused", esc(tr.T("bills.status_paused")),
				esc(tr.T("bills.due_on", "date", formatDateLongTest(tr, "2026-12-11"))),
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
			"bills.status_upcoming", "bills.status_paused",
			"bills.mark_paid", "bills.skip", "bills.edit",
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

	// Exercise edit fragment, pay page/fragment, validation errors, pause, resume, skip, pay, stale, inactive, delete+Undo, restore, and 404 in Tamil.
	for _, tc := range []struct {
		method, path string
		form         url.Values
		htmx         bool
		status       int
	}{
		{http.MethodGet, "/bills/" + dueSoon.ID + "/edit", nil, true, http.StatusOK},
		{http.MethodGet, "/bills/" + dueSoon.ID + "/pay", nil, true, http.StatusOK},
		{http.MethodGet, "/bills/" + dueSoon.ID + "/pay", nil, false, http.StatusOK},
		{http.MethodPost, "/bills", url.Values{"name": {""}, "amount": {"0"}, "cycle": {"bad"}, "due_date": {"bad"}}, true, http.StatusUnprocessableEntity},
		{http.MethodPost, "/bills/" + upcoming.ID, url.Values{"name": {strings.Repeat("அ", 41)}, "amount": {"100"}, "category_id": {b.catID}, "cycle": {"monthly"}, "due_date": {"2026-12-25"}}, true, http.StatusUnprocessableEntity},
		{http.MethodPost, "/bills/" + dueSoon.ID + "/pay", url.Values{"amount": {"0"}, "category_id": {b.catID}, "occurred_on": {"2026-12-10"}, "due": {"2026-12-12"}}, true, http.StatusUnprocessableEntity},
		{http.MethodPost, "/bills/" + dueSoon.ID + "/pay", url.Values{"amount": {"1200"}, "category_id": {b.catID}, "occurred_on": {"2026-12-10"}, "due": {"2026-12-12"}}, true, http.StatusOK},
		{http.MethodPost, "/bills/" + dueSoon.ID + "/pay", url.Values{"amount": {"1200"}, "category_id": {b.catID}, "occurred_on": {"2026-12-10"}, "due": {"2026-12-12"}}, true, http.StatusUnprocessableEntity},
		{http.MethodPost, "/bills/" + upcoming.ID + "/skip", url.Values{"due": {"2026-12-25"}}, true, http.StatusOK},
		{http.MethodPost, "/bills/" + upcoming.ID + "/skip", url.Values{"due": {"2026-12-25"}}, true, http.StatusUnprocessableEntity},
		{http.MethodPost, "/bills/" + paused.ID + "/pay", url.Values{"amount": {"500"}, "category_id": {b.catID}, "occurred_on": {"2026-12-10"}, "due": {"2026-12-20"}}, true, http.StatusUnprocessableEntity},
		{http.MethodPost, "/bills/" + overdue.ID + "/pause", url.Values{}, true, http.StatusOK},
		{http.MethodPost, "/bills/" + overdue.ID + "/resume", url.Values{}, true, http.StatusOK},
		{http.MethodPost, "/bills/" + overdue.ID + "/pay", url.Values{"amount": {"12000"}, "category_id": {b.catID}, "occurred_on": {"2026-12-10"}, "due": {"2026-12-09"}}, true, http.StatusOK},
		{http.MethodPost, "/bills/" + paused.ID + "/resume", url.Values{}, true, http.StatusOK},
		{http.MethodPost, "/bills/" + paused.ID + "/pay", url.Values{"amount": {"500"}, "category_id": {b.catID}, "occurred_on": {"2026-12-10"}, "due": {"2026-12-20"}}, true, http.StatusOK},
		{http.MethodPost, "/bills/" + overdue.ID + "/delete", url.Values{}, true, http.StatusOK},
		{http.MethodPost, "/bills/" + overdue.ID + "/restore", url.Values{}, true, http.StatusOK},
		{http.MethodGet, "/bills/missing999/edit", nil, true, http.StatusNotFound},
	} {
		b.call("ta", tc.method, tc.path, tc.form, tc.htmx, tc.status, func(t testing.TB, _ *http.Response, body string) {
			assertLocalized(t, keys, body, !tc.htmx)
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
		"bills.mark_paid": "செலுத்தியதாகக் குறி",
		"bills.skip":      "இந்தச் சுழற்சியைத் தவிர்",
		"bills.edit":      "திருத்து",
		"bills.pause":     "இடைநிறுத்து",
		"bills.resume":    "மீண்டும் தொடங்கு",
		"bills.delete":    "நீக்கு",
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

			// Mark paid and Skip must appear BEFORE Edit on active rows.
			payPos := strings.Index(activeRow, "/bills/"+active.ID+"/pay")
			skipPos := strings.Index(activeRow, "/bills/"+active.ID+"/skip")
			editPos := strings.Index(activeRow, "/bills/"+active.ID+"/edit")
			if payPos < 0 || skipPos < 0 || editPos < 0 || !(payPos < skipPos && skipPos < editPos) {
				t.Errorf("button order invalid: pay=%d skip=%d edit=%d", payPos, skipPos, editPos)
			}
			// Paused rows must offer neither Mark paid nor Skip.
			if strings.Contains(pausedRow, "/bills/"+paused.ID+"/pay") || strings.Contains(pausedRow, "/bills/"+paused.ID+"/skip") {
				t.Errorf("paused row should not render Mark paid or Skip:\n%s", pausedRow)
			}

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
					snippet:    extractLink(t, activeRow, "/bills/"+active.ID+"/pay"),
					openTag:    "<a",
					closeTag:   "</a>",
					hasIcon:    false,
					billName:   active.Name,
					ariaKey:    "bills.mark_paid_aria",
					visibleKey: "bills.mark_paid",
				},
				{
					snippet:    extractFormButton(t, activeRow, "/bills/"+active.ID+"/skip"),
					openTag:    "<button",
					closeTag:   "</button>",
					hasIcon:    false,
					billName:   active.Name,
					ariaKey:    "bills.skip_aria",
					visibleKey: "bills.skip",
				},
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
				} else if tc.openTag == "<a" {
					mustContain(t, tc.snippet, ">"+esc(wantVisible)+"</a>")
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

func formatDateShort(tr *i18n.Translator, dateStr string) string {
	t, err := time.Parse(bills.DateLayout, dateStr)
	if err != nil {
		return dateStr
	}
	monKey := fmt.Sprintf("month.short.%02d", int(t.Month()))
	return tr.T("date.short",
		"day", fmt.Sprintf("%d", t.Day()),
		"month", tr.T(monKey),
	)
}

type ledgerDBRow struct {
	ID            string `db:"id"`
	Account       string `db:"account"`
	Direction     string `db:"direction"`
	AmountMinor   int64  `db:"amount_minor"`
	Category      string `db:"category"`
	OccurredOn    string `db:"occurred_on"`
	PaymentMethod string `db:"payment_method"`
	Note          string `db:"note"`
	Bill          string `db:"bill"`
}

func accountLedgerRows(t testing.TB, app core.App, accountID string) []ledgerDBRow {
	t.Helper()
	var rows []ledgerDBRow
	if err := app.DB().NewQuery(`
		SELECT id, account, direction, amount_minor, category, occurred_on, payment_method, note, COALESCE(bill, '') AS bill
		FROM ledger_entries
		WHERE account = {:acc}
		  AND (deleted_at = '' OR deleted_at IS NULL)
		ORDER BY created DESC, id DESC
	`).Bind(dbx.Params{"acc": accountID}).All(&rows); err != nil {
		t.Fatalf("query ledger_entries: %v", err)
	}
	return rows
}

func TestBillPayValidAndEditedAmount(t *testing.T) {
	b := newBillEnv(t, defaultBillNow(t))
	otherCat := getSeededCategoryID(t, b.app, b.acc, "Food & Dining")

	b1 := b.createBill(bills.Input{
		Name:          "Fiber Net",
		Amount:        "999.50",
		PaymentMethod: "upi",
		Cycle:         bills.CycleMonthly,
		DueDate:       "2026-12-12",
		Note:          "home broadband",
	})
	b2 := b.createBill(bills.Input{
		Name:          "Electricity",
		Amount:        "1200",
		PaymentMethod: "cash",
		Cycle:         bills.CycleMonthly,
		DueDate:       "2026-12-15",
		Note:          "monthly power",
	})

	en := b.tr("en")

	// Standalone GET /bills/{id}/pay renders pre-filled form without receipt input and includes hidden due.
	b.call("en", http.MethodGet, "/bills/"+b1.ID+"/pay", nil, false, http.StatusOK, func(t testing.TB, _ *http.Response, body string) {
		mustContain(t, body, "<html",
			esc(en.T("bills.pay_heading", "name", b1.Name)),
			esc(en.T("bills.pay_hint")),
			`value="999.50"`,
			`value="2026-12-10"`,
			`name="due" value="2026-12-12"`,
			`value="`+b.catID+`" selected`,
			`value="upi" selected`,
			`value="home broadband"`,
			esc(en.T("form.save")),
			esc(en.T("form.cancel")))
		mustNotContain(t, body, `type="file"`, `name="receipt"`)
	})

	// HTMX GET returns inline row fragment without page layout.
	b.call("en", http.MethodGet, "/bills/"+b1.ID+"/pay", nil, true, http.StatusOK, func(t testing.TB, _ *http.Response, body string) {
		mustContain(t, body, `id="bill-row-`+b1.ID+`"`, `bill-row-paying`, `hx-post="/bills/`+b1.ID+`/pay"`, `name="due" value="2026-12-12"`)
		mustNotContain(t, body, "<html", `type="file"`)
	})

	// Pay b1 with pre-filled values.
	b.call("en", http.MethodPost, "/bills/"+b1.ID+"/pay", url.Values{
		"amount":         {"999.50"},
		"category_id":    {b.catID},
		"occurred_on":    {"2026-12-10"},
		"payment_method": {"upi"},
		"note":           {"home broadband"},
		"due":            {"2026-12-12"},
	}, true, http.StatusOK, func(t testing.TB, _ *http.Response, body string) {
		mustContain(t, body, esc(en.T("bills.paid_status", "name", b1.Name, "amount", "₹999.50", "date", formatDateLongTest(en, "2027-01-12"))))
	})

	// Pay b2 with an edited amount, category, date, payment method, and note; bill's own default amount stays 120000.
	b.call("en", http.MethodPost, "/bills/"+b2.ID+"/pay", url.Values{
		"amount":         {"1450.75"},
		"category_id":    {otherCat},
		"occurred_on":    {"2026-12-09"},
		"payment_method": {"card"},
		"note":           {"adjusted meter reading"},
		"due":            {"2026-12-15"},
	}, true, http.StatusOK, func(t testing.TB, _ *http.Response, body string) {
		mustContain(t, body, esc(en.T("bills.paid_status", "name", b2.Name, "amount", "₹1,450.75", "date", formatDateLongTest(en, "2027-01-15"))))
	})

	rows := accountLedgerRows(t, b.app, b.acc)
	if len(rows) != 2 {
		t.Fatalf("ledger_entries count = %d, want 2 (%+v)", len(rows), rows)
	}
	byBill := map[string]ledgerDBRow{}
	for _, r := range rows {
		byBill[r.Bill] = r
	}
	e1 := byBill[b1.ID]
	if e1.Direction != "out" || e1.AmountMinor != 99950 || e1.Category != b.catID || !strings.HasPrefix(e1.OccurredOn, "2026-12-10") || e1.PaymentMethod != "upi" || e1.Note != "home broadband" {
		t.Errorf("entry 1 = %+v", e1)
	}
	e2 := byBill[b2.ID]
	if e2.Direction != "out" || e2.AmountMinor != 145075 || e2.Category != otherCat || !strings.HasPrefix(e2.OccurredOn, "2026-12-09") || e2.PaymentMethod != "card" || e2.Note != "adjusted meter reading" {
		t.Errorf("entry 2 = %+v", e2)
	}

	// Verify Ledger service reads both entries and bill default amount on b2 was not overwritten.
	listed, err := b.lsvc.List(t.Context(), b.acc, ledger.ListFilter{Month: "2026-12"}, "", 25)
	if err != nil || len(listed.Entries) != 2 {
		t.Fatalf("lsvc.List = (%d entries, %v), want 2", len(listed.Entries), err)
	}
	gotB1, _ := b.svc.Get(t.Context(), b.acc, b1.ID)
	gotB2, _ := b.svc.Get(t.Context(), b.acc, b2.ID)
	if gotB1.DueDateString() != "2027-01-12" || gotB2.DueDateString() != "2027-01-15" || gotB2.AmountMinor != 120000 {
		t.Errorf("after pay bills = (%+v, %+v)", gotB1, gotB2)
	}

	// Standalone non-HTMX POST redirects 303 to /bills and creates entry + advances due date.
	b.call("en", http.MethodPost, "/bills/"+b1.ID+"/pay", url.Values{
		"amount":      {"999.50"},
		"category_id": {b.catID},
		"occurred_on": {"2026-12-10"},
		"due":         {"2027-01-12"},
	}, false, http.StatusSeeOther, func(t testing.TB, res *http.Response, _ string) {
		if loc := res.Header.Get("Location"); loc != "/bills" {
			t.Errorf("Location = %q, want /bills", loc)
		}
	})
	gotB1AfterPlain, _ := b.svc.Get(t.Context(), b.acc, b1.ID)
	if gotB1AfterPlain.DueDateString() != "2027-02-12" {
		t.Errorf("b1 due after plain POST = %q, want 2027-02-12", gotB1AfterPlain.DueDateString())
	}
}

func TestBillPayAtomicityRollback(t *testing.T) {
	b := newBillEnv(t, defaultBillNow(t))
	bill := b.createBill(bills.Input{
		Name:    "Water",
		Amount:  "300",
		Cycle:   bills.CycleMonthly,
		DueDate: "2026-12-12",
	})

	// Fail after the ledger entry insert on the recurring_bills update inside the transaction.
	b.app.OnRecordUpdate("recurring_bills").BindFunc(func(e *core.RecordEvent) error {
		return errors.New("simulated recurring_bills update failure")
	})

	b.call("en", http.MethodPost, "/bills/"+bill.ID+"/pay", url.Values{
		"amount":      {"300"},
		"category_id": {b.catID},
		"occurred_on": {"2026-12-10"},
		"due":         {"2026-12-12"},
	}, true, http.StatusInternalServerError, nil)

	if rows := accountLedgerRows(t, b.app, b.acc); len(rows) != 0 {
		t.Errorf("atomicity violated: ledger_entries has %d rows after rollback: %+v", len(rows), rows)
	}
	got, err := b.svc.Get(t.Context(), b.acc, bill.ID)
	if err != nil {
		t.Fatal(err)
	}
	if got.DueDateString() != "2026-12-12" || !got.Active {
		t.Errorf("bill mutated after rollback: %+v", got)
	}
}

func TestBillPayAndSkipStale(t *testing.T) {
	b := newBillEnv(t, defaultBillNow(t))
	payBill := b.createBill(bills.Input{
		Name:    "Gas",
		Amount:  "850",
		Cycle:   bills.CycleMonthly,
		DueDate: "2026-12-12",
	})
	skipBill := b.createBill(bills.Input{
		Name:    "Club",
		Amount:  "500",
		Cycle:   bills.CycleMonthly,
		DueDate: "2026-12-14",
	})

	// First pay succeeds; second with stale due is refused in both EN and TA without adding a second entry.
	b.call("en", http.MethodPost, "/bills/"+payBill.ID+"/pay", url.Values{
		"amount":      {"850"},
		"category_id": {b.catID},
		"occurred_on": {"2026-12-10"},
		"due":         {"2026-12-12"},
	}, true, http.StatusOK, nil)

	for _, lang := range []string{"en", "ta"} {
		tr := b.tr(lang)
		for _, staleDue := range []string{"2026-12-12", ""} {
			b.call(lang, http.MethodPost, "/bills/"+payBill.ID+"/pay", url.Values{
				"amount":      {"850"},
				"category_id": {b.catID},
				"occurred_on": {"2026-12-10"},
				"due":         {staleDue},
			}, true, http.StatusUnprocessableEntity, func(t testing.TB, _ *http.Response, body string) {
				mustContain(t, body, `class="alert-error"`, esc(tr.T("bills.stale")))
			})
		}
	}

	if rows := accountLedgerRows(t, b.app, b.acc); len(rows) != 1 {
		t.Errorf("stale pay created extra entry: count = %d, want 1", len(rows))
	}
	gotPay, _ := b.svc.Get(t.Context(), b.acc, payBill.ID)
	if gotPay.DueDateString() != "2027-01-12" {
		t.Errorf("payBill due = %q, want 2027-01-12", gotPay.DueDateString())
	}

	// Skip succeeds once, then second skip with stale due fails with bills.stale and no ledger entries exist for skipBill.
	b.call("en", http.MethodPost, "/bills/"+skipBill.ID+"/skip", url.Values{"due": {"2026-12-14"}}, true, http.StatusOK, nil)
	for _, lang := range []string{"en", "ta"} {
		tr := b.tr(lang)
		for _, staleDue := range []string{"2026-12-14", ""} {
			b.call(lang, http.MethodPost, "/bills/"+skipBill.ID+"/skip", url.Values{"due": {staleDue}}, true, http.StatusUnprocessableEntity, func(t testing.TB, _ *http.Response, body string) {
				mustContain(t, body, `class="alert-error"`, esc(tr.T("bills.stale")))
			})
		}
	}
	gotSkip, _ := b.svc.Get(t.Context(), b.acc, skipBill.ID)
	if gotSkip.DueDateString() != "2027-01-14" {
		t.Errorf("skipBill due = %q, want 2027-01-14", gotSkip.DueDateString())
	}
}

func TestBillPayDateAdvancementAndSettled(t *testing.T) {
	t.Run("schedule anchor and cross-year cycles", func(t *testing.T) {
		cases := []struct {
			name    string
			now     time.Time
			cycle   bills.Cycle
			start   string
			wantDue []string
		}{
			{
				name:    "monthly 31st regular year",
				now:     time.Date(2026, time.January, 31, 10, 0, 0, 0, ist(t)),
				cycle:   bills.CycleMonthly,
				start:   "2026-01-31",
				wantDue: []string{"2026-02-28", "2026-03-31"},
			},
			{
				name:    "monthly 31st leap year",
				now:     time.Date(2028, time.January, 31, 10, 0, 0, 0, ist(t)),
				cycle:   bills.CycleMonthly,
				start:   "2028-01-31",
				wantDue: []string{"2028-02-29", "2028-03-31"},
			},
			{
				name:    "quarterly across year end",
				now:     time.Date(2026, time.November, 30, 10, 0, 0, 0, ist(t)),
				cycle:   bills.CycleQuarterly,
				start:   "2026-11-30",
				wantDue: []string{"2027-02-28", "2027-05-30"},
			},
			{
				name:    "yearly across year end",
				now:     time.Date(2026, time.December, 31, 10, 0, 0, 0, ist(t)),
				cycle:   bills.CycleYearly,
				start:   "2026-12-31",
				wantDue: []string{"2027-12-31"},
			},
		}

		for _, tc := range cases {
			t.Run(tc.name, func(t *testing.T) {
				b := newBillEnv(t, tc.now)
				created := b.createBill(bills.Input{
					Name:    tc.name,
					Amount:  "1000",
					Cycle:   tc.cycle,
					DueDate: tc.start,
				})
				curDue := tc.start
				occOn := tc.now.Format(bills.DateLayout)
				for _, want := range tc.wantDue {
					b.call("en", http.MethodPost, "/bills/"+created.ID+"/pay", url.Values{
						"amount":      {"1000"},
						"category_id": {b.catID},
						"occurred_on": {occOn},
						"due":         {curDue},
					}, true, http.StatusOK, nil)
					got, err := b.svc.Get(t.Context(), b.acc, created.ID)
					if err != nil {
						t.Fatal(err)
					}
					if got.DueDateString() != want {
						t.Fatalf("after pay from %s, due = %q, want %q", curDue, got.DueDateString(), want)
					}
					curDue = want
				}
			})
		}
	})

	t.Run("3 month overdue still overdue, one-time settled vs plain paused one-time", func(t *testing.T) {
		b := newBillEnv(t, defaultBillNow(t)) // 2026-12-10
		en := b.tr("en")

		late := b.createBill(bills.Input{
			Name:    "Old Lease",
			Amount:  "5000",
			Cycle:   bills.CycleMonthly,
			DueDate: "2026-09-05", // 3 months overdue
		})
		oncePaid := b.createBill(bills.Input{
			Name:    "Annual Repair",
			Amount:  "2500",
			Cycle:   bills.CycleOnce,
			DueDate: "2026-12-12",
		})
		oncePaused := b.createBill(bills.Input{
			Name:    "Hold OneTime",
			Amount:  "750",
			Cycle:   bills.CycleOnce,
			DueDate: "2026-12-20",
		})
		if _, err := b.svc.SetActive(t.Context(), b.acc, oncePaused.ID, false); err != nil {
			t.Fatal(err)
		}

		// Paying late moves 2026-09-05 -> 2026-10-05 (still < 2026-12-10) and keeps it overdue with still-overdue message.
		b.call("en", http.MethodPost, "/bills/"+late.ID+"/pay", url.Values{
			"amount":      {"5000"},
			"category_id": {b.catID},
			"occurred_on": {"2026-12-10"},
			"due":         {"2026-09-05"},
		}, true, http.StatusOK, func(t testing.TB, _ *http.Response, body string) {
			mustContain(t, body,
				`data-bill-section="overdue"`,
				esc(en.T("bills.paid_still_overdue_status", "name", late.Name, "amount", "₹5,000", "date", formatDateLongTest(en, "2026-10-05"))))
			lateRow := billRowHTML(t, body, late.ID)
			mustContain(t, lateRow, esc(en.T("bills.status_overdue")), "/bills/"+late.ID+"/pay")
		})

		// Paying one-time settles it: moves to Paused section with Settled badge and no Mark paid / Skip / Resume.
		b.call("en", http.MethodPost, "/bills/"+oncePaid.ID+"/pay", url.Values{
			"amount":      {"2500"},
			"category_id": {b.catID},
			"occurred_on": {"2026-12-10"},
			"due":         {"2026-12-12"},
		}, true, http.StatusOK, func(t testing.TB, _ *http.Response, body string) {
			mustContain(t, body, esc(en.T("bills.paid_once_status", "name", oncePaid.Name, "amount", "₹2,500")))

			settledRow := billRowHTML(t, body, oncePaid.ID)
			mustContain(t, settledRow, `bill-badge-settled`, esc(en.T("bills.status_settled")))
			mustNotContain(t, settledRow,
				"/bills/"+oncePaid.ID+"/pay",
				"/bills/"+oncePaid.ID+"/skip",
				"/bills/"+oncePaid.ID+"/resume")

			// Plain paused one-time bill stays Paused and keeps Resume button.
			pausedRow := billRowHTML(t, body, oncePaused.ID)
			mustContain(t, pausedRow, `bill-badge-paused`, esc(en.T("bills.status_paused")), "/bills/"+oncePaused.ID+"/resume")
			mustNotContain(t, pausedRow, esc(en.T("bills.status_settled")), "/bills/"+oncePaused.ID+"/pay", "/bills/"+oncePaused.ID+"/skip")
		})
	})
}

func TestBillPayAndSkipRefusalsAndForgedBillID(t *testing.T) {
	b := newBillEnv(t, defaultBillNow(t))
	en := b.tr("en")

	activeOwn := b.createBill(bills.Input{
		Name:    "Active Own",
		Amount:  "600",
		Cycle:   bills.CycleMonthly,
		DueDate: "2026-12-12",
	})
	otherOwn := b.createBill(bills.Input{
		Name:    "Other Own",
		Amount:  "400",
		Cycle:   bills.CycleMonthly,
		DueDate: "2026-12-18",
	})
	pausedBill := b.createBill(bills.Input{
		Name:    "Paused Bill",
		Amount:  "300",
		Cycle:   bills.CycleMonthly,
		DueDate: "2026-12-12",
	})
	if _, err := b.svc.SetActive(t.Context(), b.acc, pausedBill.ID, false); err != nil {
		t.Fatal(err)
	}
	settledBill := b.createBill(bills.Input{
		Name:    "Settled Bill",
		Amount:  "700",
		Cycle:   bills.CycleOnce,
		DueDate: "2026-12-12",
	})
	b.call("en", http.MethodPost, "/bills/"+settledBill.ID+"/pay", url.Values{
		"amount":      {"700"},
		"category_id": {b.catID},
		"occurred_on": {"2026-12-10"},
		"due":         {"2026-12-12"},
	}, true, http.StatusOK, nil)

	deletedBill := b.createBill(bills.Input{
		Name:    "Deleted Bill",
		Amount:  "200",
		Cycle:   bills.CycleMonthly,
		DueDate: "2026-12-12",
	})
	if _, err := b.svc.SoftDelete(t.Context(), b.acc, deletedBill.ID); err != nil {
		t.Fatal(err)
	}

	// Second account + category + bill.
	accCol, _ := b.app.FindCollectionByNameOrId("accounts")
	otherAcc := core.NewRecord(accCol)
	otherAcc.Set("name", "Second Account")
	otherAcc.Set("type", "personal")
	if err := b.app.Save(otherAcc); err != nil {
		t.Fatal(err)
	}
	catCol, _ := b.app.FindCollectionByNameOrId("categories")
	otherCat := core.NewRecord(catCol)
	otherCat.Set("account", otherAcc.Id)
	otherCat.Set("name", "Other Utilities")
	otherCat.Set("archived", false)
	if err := b.app.Save(otherCat); err != nil {
		t.Fatal(err)
	}
	otherBill, err := b.svc.Create(t.Context(), otherAcc.Id, bills.Input{
		Name:       "Other Account Bill",
		Amount:     "900",
		CategoryID: otherCat.Id,
		Cycle:      bills.CycleMonthly,
		DueDate:    "2026-12-12",
	})
	if err != nil {
		t.Fatal(err)
	}

	// Paused and settled bills return 422 error.bill.inactive_pay on GET pay, POST pay, and POST skip.
	for _, id := range []string{pausedBill.ID, settledBill.ID} {
		for _, htmx := range []bool{false, true} {
			b.call("en", http.MethodGet, "/bills/"+id+"/pay", nil, htmx, http.StatusUnprocessableEntity, func(t testing.TB, _ *http.Response, body string) {
				mustContain(t, body, esc(en.T("error.bill.inactive_pay")))
			})
			b.call("en", http.MethodPost, "/bills/"+id+"/pay", url.Values{
				"amount":      {"300"},
				"category_id": {b.catID},
				"occurred_on": {"2026-12-10"},
				"due":         {"2026-12-12"},
			}, htmx, http.StatusUnprocessableEntity, func(t testing.TB, _ *http.Response, body string) {
				mustContain(t, body, esc(en.T("error.bill.inactive_pay")))
			})
			b.call("en", http.MethodPost, "/bills/"+id+"/skip", url.Values{"due": {"2026-12-12"}}, htmx, http.StatusUnprocessableEntity, func(t testing.TB, _ *http.Response, body string) {
				mustContain(t, body, esc(en.T("error.bill.inactive_pay")))
			})
		}
	}

	// Deleted, other account's bill, and unknown ID return 404 error.bill.not_found on GET pay, POST pay, POST skip.
	for _, id := range []string{deletedBill.ID, otherBill.ID, "missing999"} {
		for _, htmx := range []bool{false, true} {
			b.call("en", http.MethodGet, "/bills/"+id+"/pay", nil, htmx, http.StatusNotFound, func(t testing.TB, _ *http.Response, body string) {
				mustContain(t, body, esc(en.T("error.bill.not_found")))
			})
			b.call("en", http.MethodPost, "/bills/"+id+"/pay", url.Values{
				"amount":      {"100"},
				"category_id": {b.catID},
				"occurred_on": {"2026-12-10"},
				"due":         {"2026-12-12"},
			}, htmx, http.StatusNotFound, func(t testing.TB, _ *http.Response, body string) {
				mustContain(t, body, esc(en.T("error.bill.not_found")))
			})
			b.call("en", http.MethodPost, "/bills/"+id+"/skip", url.Values{"due": {"2026-12-12"}}, htmx, http.StatusNotFound, func(t testing.TB, _ *http.Response, body string) {
				mustContain(t, body, esc(en.T("error.bill.not_found")))
			})
		}
	}

	// Forged bill/bill_id form fields are ignored; linked entry comes only from path/account-scoped bill.
	b.call("en", http.MethodPost, "/bills/"+activeOwn.ID+"/pay", url.Values{
		"amount":      {"600"},
		"category_id": {b.catID},
		"occurred_on": {"2026-12-10"},
		"due":         {"2026-12-12"},
		"bill":        {otherBill.ID},
		"bill_id":     {otherOwn.ID},
	}, true, http.StatusOK, nil)

	rows := accountLedgerRows(t, b.app, b.acc)
	var foundForgedMatch bool
	for _, r := range rows {
		if r.Bill == otherBill.ID || r.Bill == otherOwn.ID {
			t.Errorf("forged bill link applied: %+v", r)
		}
		if r.Bill == activeOwn.ID {
			foundForgedMatch = true
		}
	}
	if !foundForgedMatch {
		t.Errorf("expected entry linked to path bill %s; rows = %+v", activeOwn.ID, rows)
	}
	if gotOther, _ := b.svc.Get(t.Context(), otherAcc.Id, otherBill.ID); gotOther.DueDateString() != "2026-12-12" {
		t.Errorf("other account bill mutated: %+v", gotOther)
	}
}

func TestBillPayValidation(t *testing.T) {
	b := newBillEnv(t, defaultBillNow(t))
	en := b.tr("en")

	archCat, err := b.lsvc.CreateCategory(t.Context(), b.acc, "Discontinued")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := b.lsvc.ArchiveCategory(t.Context(), b.acc, archCat.ID); err != nil {
		t.Fatal(err)
	}

	accCol, _ := b.app.FindCollectionByNameOrId("accounts")
	otherAcc := core.NewRecord(accCol)
	otherAcc.Set("name", "Other Account")
	otherAcc.Set("type", "personal")
	_ = b.app.Save(otherAcc)
	catCol, _ := b.app.FindCollectionByNameOrId("categories")
	otherCat := core.NewRecord(catCol)
	otherCat.Set("account", otherAcc.Id)
	otherCat.Set("name", "Foreign Cat")
	_ = b.app.Save(otherCat)

	bill := b.createBill(bills.Input{
		Name:    "Phone",
		Amount:  "499",
		Cycle:   bills.CycleMonthly,
		DueDate: "2026-12-12",
	})

	cases := []struct {
		name    string
		form    url.Values
		wantKey string
	}{
		{"blank amount", url.Values{"amount": {""}, "category_id": {b.catID}, "occurred_on": {"2026-12-10"}, "due": {"2026-12-12"}}, "error.amount.empty"},
		{"zero amount", url.Values{"amount": {"0"}, "category_id": {b.catID}, "occurred_on": {"2026-12-10"}, "due": {"2026-12-12"}}, "error.amount.zero"},
		{"negative amount", url.Values{"amount": {"-5"}, "category_id": {b.catID}, "occurred_on": {"2026-12-10"}, "due": {"2026-12-12"}}, "error.amount.negative"},
		{"bad amount", url.Values{"amount": {"abc"}, "category_id": {b.catID}, "occurred_on": {"2026-12-10"}, "due": {"2026-12-12"}}, "error.amount.invalid_char"},
		{"empty date", url.Values{"amount": {"499"}, "category_id": {b.catID}, "occurred_on": {""}, "due": {"2026-12-12"}}, "error.date.required"},
		{"bad date", url.Values{"amount": {"499"}, "category_id": {b.catID}, "occurred_on": {"2026-13-40"}, "due": {"2026-12-12"}}, "error.date.invalid"},
		{"archived category", url.Values{"amount": {"499"}, "category_id": {archCat.ID}, "occurred_on": {"2026-12-10"}, "due": {"2026-12-12"}}, "error.category.archived"},
		{"unknown category", url.Values{"amount": {"499"}, "category_id": {"unknowncat"}, "occurred_on": {"2026-12-10"}, "due": {"2026-12-12"}}, "error.category.invalid"},
		{"other account category", url.Values{"amount": {"499"}, "category_id": {otherCat.Id}, "occurred_on": {"2026-12-10"}, "due": {"2026-12-12"}}, "error.category.invalid"},
		{"bad payment method", url.Values{"amount": {"499"}, "category_id": {b.catID}, "occurred_on": {"2026-12-10"}, "payment_method": {"crypto"}, "due": {"2026-12-12"}}, "error.payment_method.invalid"},
		{"overlong note", url.Values{"amount": {"499"}, "category_id": {b.catID}, "occurred_on": {"2026-12-10"}, "note": {strings.Repeat("n", ledger.MaxNoteLength+1)}, "due": {"2026-12-12"}}, "error.note.too_long"},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			for _, htmx := range []bool{true, false} {
				b.call("en", http.MethodPost, "/bills/"+bill.ID+"/pay", tc.form, htmx, http.StatusUnprocessableEntity, func(t testing.TB, _ *http.Response, body string) {
					mustContain(t, body, `aria-invalid="true"`, esc(en.T("form.validation_summary")), esc(en.T(tc.wantKey)))
				})
			}
		})
	}

	// Bill created with active category that is later archived:
	// GET pre-fills blank category selection; POST with empty category returns error.category.archived; choosing active succeeds.
	activeSoonArchived, err := b.lsvc.CreateCategory(t.Context(), b.acc, "Soon Archived")
	if err != nil {
		t.Fatal(err)
	}
	billArchLater := b.createBill(bills.Input{
		Name:       "Legacy Plan",
		Amount:     "250",
		CategoryID: activeSoonArchived.ID,
		Cycle:      bills.CycleMonthly,
		DueDate:    "2026-12-12",
	})
	if _, err := b.lsvc.ArchiveCategory(t.Context(), b.acc, activeSoonArchived.ID); err != nil {
		t.Fatal(err)
	}

	b.call("en", http.MethodGet, "/bills/"+billArchLater.ID+"/pay", nil, false, http.StatusOK, func(t testing.TB, _ *http.Response, body string) {
		mustNotContain(t, body, activeSoonArchived.ID, `" selected>`)
	})
	b.call("en", http.MethodPost, "/bills/"+billArchLater.ID+"/pay", url.Values{
		"amount":      {"250"},
		"category_id": {""},
		"occurred_on": {"2026-12-10"},
		"due":         {"2026-12-12"},
	}, true, http.StatusUnprocessableEntity, func(t testing.TB, _ *http.Response, body string) {
		mustContain(t, body, esc(en.T("error.category.archived")))
	})

	if rows := accountLedgerRows(t, b.app, b.acc); len(rows) != 0 {
		t.Errorf("validation errors persisted ledger rows: %+v", rows)
	}
	if got, _ := b.svc.Get(t.Context(), b.acc, bill.ID); got.DueDateString() != "2026-12-12" {
		t.Errorf("bill mutated on validation failure: %+v", got)
	}
	if got, _ := b.svc.Get(t.Context(), b.acc, billArchLater.ID); got.DueDateString() != "2026-12-12" {
		t.Errorf("billArchLater mutated on archived category failure: %+v", got)
	}

	// Choosing another active category allows Save to succeed cleanly.
	b.call("en", http.MethodPost, "/bills/"+billArchLater.ID+"/pay", url.Values{
		"amount":      {"250"},
		"category_id": {b.catID},
		"occurred_on": {"2026-12-10"},
		"due":         {"2026-12-12"},
	}, true, http.StatusOK, nil)
	if got, _ := b.svc.Get(t.Context(), b.acc, billArchLater.ID); got.DueDateString() != "2027-01-12" {
		t.Errorf("billArchLater after active category pay due = %q, want 2027-01-12", got.DueDateString())
	}
}

func TestBillSkipFlow(t *testing.T) {
	b := newBillEnv(t, defaultBillNow(t))
	en := b.tr("en")

	rec := b.createBill(bills.Input{
		Name:    "Newspaper",
		Amount:  "300",
		Cycle:   bills.CycleMonthly,
		DueDate: "2026-12-12",
	})
	once := b.createBill(bills.Input{
		Name:    "Workshop",
		Amount:  "1500",
		Cycle:   bills.CycleOnce,
		DueDate: "2026-12-20",
	})

	// Recurring bill row shows Skip with confirm naming next due date; one-time bill omits Skip.
	b.call("en", http.MethodGet, "/bills", nil, false, http.StatusOK, func(t testing.TB, _ *http.Response, body string) {
		recRow := billRowHTML(t, body, rec.ID)
		wantConfirm := en.T("bills.skip_confirm", "name", rec.Name, "date", formatDateLongTest(en, "2027-01-12"))
		mustContain(t, recRow, `action="/bills/`+rec.ID+`/skip"`, `hx-confirm="`+esc(wantConfirm)+`"`)

		onceRow := billRowHTML(t, body, once.ID)
		mustContain(t, onceRow, "/bills/"+once.ID+"/pay")
		mustNotContain(t, onceRow, "/bills/"+once.ID+"/skip", esc(en.T("bills.skip")))
	})

	// Skipping recurring bill advances due date without adding any ledger entry.
	b.call("en", http.MethodPost, "/bills/"+rec.ID+"/skip", url.Values{"due": {"2026-12-12"}}, true, http.StatusOK, func(t testing.TB, _ *http.Response, body string) {
		mustContain(t, body, esc(en.T("bills.skipped_status", "name", rec.Name, "date", formatDateLongTest(en, "2027-01-12"))))
	})
	gotRec, _ := b.svc.Get(t.Context(), b.acc, rec.ID)
	if gotRec.DueDateString() != "2027-01-12" || !gotRec.Active {
		t.Errorf("skipped recurring bill = %+v, want due=2027-01-12 active=true", gotRec)
	}

	// Non-HTMX skip redirects 303 to /bills and advances again.
	b.call("en", http.MethodPost, "/bills/"+rec.ID+"/skip", url.Values{"due": {"2027-01-12"}}, false, http.StatusSeeOther, func(t testing.TB, res *http.Response, _ string) {
		if loc := res.Header.Get("Location"); loc != "/bills" {
			t.Errorf("Location = %q, want /bills", loc)
		}
	})
	gotRec2, _ := b.svc.Get(t.Context(), b.acc, rec.ID)
	if gotRec2.DueDateString() != "2027-02-12" {
		t.Errorf("plain skip due = %q, want 2027-02-12", gotRec2.DueDateString())
	}

	// Forced skip on one-time bill is refused cleanly with 422 error.bill.inactive_pay and leaves it active.
	b.call("en", http.MethodPost, "/bills/"+once.ID+"/skip", url.Values{"due": {"2026-12-20"}}, true, http.StatusUnprocessableEntity, func(t testing.TB, _ *http.Response, body string) {
		mustContain(t, body, esc(en.T("error.bill.inactive_pay")))
	})
	gotOnce, _ := b.svc.Get(t.Context(), b.acc, once.ID)
	if !gotOnce.Active || gotOnce.DueDateString() != "2026-12-20" {
		t.Errorf("forced skip mutated one-time bill: %+v", gotOnce)
	}

	if rows := accountLedgerRows(t, b.app, b.acc); len(rows) != 0 {
		t.Errorf("Skip created %d ledger entries, want 0: %+v", len(rows), rows)
	}
}

// TestBillDueDatesShowYearEnglishAndTamil checks NS-081 (YD-1, YD-2): every
// bill due, next-due, and last-paid date renders with its 4-digit year in
// English and Tamil across /bills, /bills/{id}, Dashboard Due, confirmations,
// and status banners, including bills due in a different year than today.
func TestBillDueDatesShowYearEnglishAndTamil(t *testing.T) {
	ist, err := time.LoadLocation("Asia/Kolkata")
	if err != nil {
		t.Fatal(err)
	}
	now := time.Date(2026, 12, 28, 9, 0, 0, 0, ist) // today = 2026-12-28
	b := newBillEnv(t, now)

	overdue := b.createBill(bills.Input{
		Name:    "Year Overdue",
		Amount:  "1200",
		Cycle:   bills.CycleMonthly,
		DueDate: "2026-12-09",
	})
	dueSoonNextYear := b.createBill(bills.Input{
		Name:    "Year Jan Soon",
		Amount:  "850",
		Cycle:   bills.CycleMonthly,
		DueDate: "2027-01-02",
	})
	upcomingNextYear := b.createBill(bills.Input{
		Name:    "Year Jan Later",
		Amount:  "600",
		Cycle:   bills.CycleMonthly,
		DueDate: "2027-01-15",
	})
	pausedNextYear := b.createBill(bills.Input{
		Name:    "Year Feb Paused",
		Amount:  "300",
		Cycle:   bills.CycleMonthly,
		DueDate: "2027-02-01",
	})
	if _, err := b.svc.SetActive(t.Context(), b.acc, pausedNextYear.ID, false); err != nil {
		t.Fatal(err)
	}

	// Verify /bills and Dashboard Due in both English and Tamil, including cross-year 2027 dates.
	for _, lang := range []string{"en", "ta"} {
		tr := b.tr(lang)
		b.call(lang, http.MethodGet, "/bills", nil, false, http.StatusOK, func(t testing.TB, _ *http.Response, body string) {
			if lang == "ta" {
				assertLocalized(t, enKeys(t), body, true)
			}
			mustContain(t, billRowHTML(t, body, overdue.ID),
				esc(tr.T("bills.overdue_since", "date", formatDateLongTest(tr, "2026-12-09"))))
			mustContain(t, billRowHTML(t, body, dueSoonNextYear.ID),
				esc(tr.T("bills.due_on", "date", formatDateLongTest(tr, "2027-01-02"))),
				`hx-confirm="`+esc(tr.T("bills.skip_confirm", "name", dueSoonNextYear.Name, "date", formatDateLongTest(tr, "2027-02-02")))+`"`)
			mustContain(t, billRowHTML(t, body, upcomingNextYear.ID),
				esc(tr.T("bills.due_on", "date", formatDateLongTest(tr, "2027-01-15"))))
			mustContain(t, billRowHTML(t, body, pausedNextYear.ID),
				esc(tr.T("bills.due_on", "date", formatDateLongTest(tr, "2027-02-01"))))
		})

		b.call(lang, http.MethodGet, "/", nil, false, http.StatusOK, func(t testing.TB, _ *http.Response, body string) {
			if lang == "ta" {
				assertLocalized(t, enKeys(t), body, true)
			}
			_, cards := dashCards(body)
			due := cards["dashboard-due-heading"]
			mustContain(t, due,
				esc(tr.T("bills.overdue_since", "date", formatDateLongTest(tr, "2026-12-09"))),
				esc(tr.T("bills.due_on", "date", formatDateLongTest(tr, "2027-01-02"))),
			)
		})
	}

	// Skip from /bills (Tamil) and /bills/{id} (English & Tamil): confirm, status, and due line show the year.
	skipFromList := b.createBill(bills.Input{
		Name:    "Year Skip List",
		Amount:  "400",
		Cycle:   bills.CycleMonthly,
		DueDate: "2026-12-20",
	})
	ta := b.tr("ta")
	b.call("ta", http.MethodPost, "/bills/"+skipFromList.ID+"/skip", url.Values{"due": {"2026-12-20"}}, true, http.StatusOK, func(t testing.TB, _ *http.Response, body string) {
		assertLocalized(t, enKeys(t), body, false)
		mustContain(t, body, esc(ta.T("bills.skipped_status", "name", skipFromList.Name, "date", formatDateLongTest(ta, "2027-01-20"))))
	})

	skipOnDetail := b.createBill(bills.Input{
		Name:    "Year Skip Detail",
		Amount:  "450",
		Cycle:   bills.CycleMonthly,
		DueDate: "2026-12-30",
	})
	for _, lang := range []string{"en", "ta"} {
		tr := b.tr(lang)
		curDue := "2026-12-30"
		nextDue := "2027-01-30"
		if lang == "ta" {
			curDue = "2027-01-30"
			nextDue = "2027-02-28"
		}
		b.call(lang, http.MethodGet, "/bills/"+skipOnDetail.ID, nil, false, http.StatusOK, func(t testing.TB, _ *http.Response, body string) {
			if lang == "ta" {
				assertLocalized(t, enKeys(t), body, false)
			}
			mustContain(t, body,
				`hx-confirm="`+esc(tr.T("bills.skip_confirm", "name", skipOnDetail.Name, "date", formatDateLongTest(tr, nextDue)))+`"`,
			)
			if got := billDetailDueDateText(t, body, esc(tr.T("bills.due_date_label"))); got != formatDateLongTest(tr, curDue) {
				t.Errorf("due-date dd = %q, want %q", got, formatDateLongTest(tr, curDue))
			}
		})
		b.call(lang, http.MethodPost, "/bills/"+skipOnDetail.ID+"/skip", url.Values{
			"due":    {curDue},
			"return": {"detail"},
		}, true, http.StatusOK, func(t testing.TB, _ *http.Response, body string) {
			if lang == "ta" {
				assertLocalized(t, enKeys(t), body, false)
			}
			mustContain(t, body,
				esc(tr.T("bills.skipped_status", "name", skipOnDetail.Name, "date", formatDateLongTest(tr, nextDue))),
			)
			if got := billDetailDueDateText(t, body, esc(tr.T("bills.due_date_label"))); got != formatDateLongTest(tr, nextDue) {
				t.Errorf("due-date dd = %q, want %q", got, formatDateLongTest(tr, nextDue))
			}
		})
	}

	// Mark paid status (regular next-year + still-overdue) in English and Tamil.
	stillOverdueEn := b.createBill(bills.Input{
		Name:    "Year Late En",
		Amount:  "500",
		Cycle:   bills.CycleMonthly,
		DueDate: "2026-10-05",
	})
	stillOverdueTa := b.createBill(bills.Input{
		Name:    "Year Late Ta",
		Amount:  "500",
		Cycle:   bills.CycleMonthly,
		DueDate: "2026-10-06",
	})
	payRegularTa := b.createBill(bills.Input{
		Name:    "Year Pay Ta",
		Amount:  "750",
		Cycle:   bills.CycleMonthly,
		DueDate: "2026-12-28",
	})
	en := b.tr("en")
	b.call("en", http.MethodPost, "/bills/"+stillOverdueEn.ID+"/pay", url.Values{
		"amount": {"500"}, "category_id": {b.catID}, "occurred_on": {"2026-12-28"}, "due": {"2026-10-05"},
	}, true, http.StatusOK, func(t testing.TB, _ *http.Response, body string) {
		mustContain(t, body, esc(en.T("bills.paid_still_overdue_status", "name", stillOverdueEn.Name, "amount", "₹500", "date", formatDateLongTest(en, "2026-11-05"))))
	})
	b.call("ta", http.MethodPost, "/bills/"+stillOverdueTa.ID+"/pay", url.Values{
		"amount": {"500"}, "category_id": {b.catID}, "occurred_on": {"2026-12-28"}, "due": {"2026-10-06"},
	}, true, http.StatusOK, func(t testing.TB, _ *http.Response, body string) {
		assertLocalized(t, enKeys(t), body, false)
		mustContain(t, body, esc(ta.T("bills.paid_still_overdue_status", "name", stillOverdueTa.Name, "amount", "₹500", "date", formatDateLongTest(ta, "2026-11-06"))))
	})
	b.call("ta", http.MethodPost, "/bills/"+payRegularTa.ID+"/pay", url.Values{
		"amount": {"750"}, "category_id": {b.catID}, "occurred_on": {"2026-12-28"}, "due": {"2026-12-28"},
	}, true, http.StatusOK, func(t testing.TB, _ *http.Response, body string) {
		assertLocalized(t, enKeys(t), body, false)
		mustContain(t, body, esc(ta.T("bills.paid_status", "name", payRegularTa.Name, "amount", "₹750", "date", formatDateLongTest(ta, "2027-01-28"))))
	})

	// /bills/{id}: due line, last paid, undo-payment confirm (both dates), and undo-payment status in English and Tamil.
	for _, lang := range []string{"en", "ta"} {
		tr := b.tr(lang)
		ub := b.createBill(bills.Input{
			Name:    "Year Undo " + lang,
			Amount:  "900",
			Cycle:   bills.CycleMonthly,
			DueDate: "2026-12-30",
		})
		b.call(lang, http.MethodPost, "/bills/"+ub.ID+"/pay", url.Values{
			"amount": {"900"}, "category_id": {b.catID}, "occurred_on": {"2026-12-27"}, "due": {"2026-12-30"},
		}, true, http.StatusOK, nil)
		hist, err := b.lsvc.ListByBill(t.Context(), b.acc, ub.ID, "", 0)
		if err != nil || len(hist.Entries) != 1 {
			t.Fatalf("ListByBill = %+v, err=%v", hist, err)
		}
		payLong := formatDateLongTest(tr, "2026-12-27")
		dueLong := formatDateLongTest(tr, "2026-12-30")
		nextLong := formatDateLongTest(tr, "2027-01-30")
		b.call(lang, http.MethodGet, "/bills/"+ub.ID, nil, false, http.StatusOK, func(t testing.TB, _ *http.Response, body string) {
			if lang == "ta" {
				assertLocalized(t, enKeys(t), body, false)
			}
			mustContain(t, body,
				`<span class="bill-summary-value">`+esc(payLong)+`</span>`,
				`hx-confirm="`+esc(tr.T("bills.undo_payment_confirm", "amount", "₹900", "date", payLong, "due", dueLong))+`"`,
			)
			if got := billDetailDueDateText(t, body, esc(tr.T("bills.due_date_label"))); got != nextLong {
				t.Errorf("due-date dd = %q, want %q", got, nextLong)
			}
		})
		b.call(lang, http.MethodPost, "/bills/"+ub.ID+"/payments/"+hist.Entries[0].ID+"/undo", url.Values{
			"due": {"2027-01-30"},
		}, true, http.StatusOK, func(t testing.TB, _ *http.Response, body string) {
			if lang == "ta" {
				assertLocalized(t, enKeys(t), body, false)
			}
			mustContain(t, body,
				esc(tr.T("bills.undo_payment_status", "name", ub.Name, "date", dueLong)),
			)
			if got := billDetailDueDateText(t, body, esc(tr.T("bills.due_date_label"))); got != dueLong {
				t.Errorf("due-date dd = %q, want %q", got, dueLong)
			}
		})
	}
}
