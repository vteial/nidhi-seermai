package ui_test

import (
	"fmt"
	"html"
	"log/slog"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/pocketbase/pocketbase/core"
	"github.com/pocketbase/pocketbase/tests"
	"github.com/vteial/nidhi-seermai/internal/bills"
	"github.com/vteial/nidhi-seermai/internal/i18n"
	"github.com/vteial/nidhi-seermai/internal/ledger"
	"github.com/vteial/nidhi-seermai/internal/seed"
	"github.com/vteial/nidhi-seermai/internal/ui"
)

type projDetailEnv struct {
	t      *testing.T
	app    *tests.TestApp
	svc    *ledger.Service
	bsvc   *bills.Service
	acc    string
	user   string
	tok    string
	logs   *syncBuffer
	bundle *i18n.Bundle
}

func newProjDetailEnv(t *testing.T, now time.Time) *projDetailEnv {
	t.Helper()
	app, err := tests.NewTestApp(t.TempDir())
	if err != nil {
		t.Fatalf("NewTestApp failed: %v", err)
	}
	t.Cleanup(app.Cleanup)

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
		t.Fatalf("find user: %v", err)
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
	return &projDetailEnv{
		t:      t,
		app:    app,
		svc:    ledger.New(app, loc).WithNow(nowFn),
		bsvc:   bills.New(app, loc, nowFn),
		acc:    acc,
		user:   user.Id,
		tok:    tok,
		logs:   logs,
		bundle: bundle,
	}
}

func (p *projDetailEnv) tr(lang string) *i18n.Translator { return p.bundle.Translator(lang) }

func (p *projDetailEnv) cookie(lang string) string {
	return ui.SessionCookieName + "=" + p.tok + "; lang=" + lang
}

func (p *projDetailEnv) call(lang, method, path string, form url.Values, htmx bool, status int, check func(t testing.TB, res *http.Response, body string)) {
	p.t.Helper()
	call := langCall{method: method, url: path, status: status, cookie: p.cookie(lang), form: form, check: check}
	if htmx {
		call.headers = map[string]string{"HX-Request": "true"}
	}
	runLang(p.t, p.app, lang+" "+method+" "+path, call)
}

func (p *projDetailEnv) createProject(in ledger.ProjectInput) ledger.Project {
	p.t.Helper()
	proj, err := p.svc.CreateProject(p.t.Context(), p.acc, in)
	if err != nil {
		p.t.Fatal(err)
	}
	return proj
}

func (p *projDetailEnv) catID(name string) string {
	return getSeededCategoryID(p.t, p.app, p.acc, name)
}

func (p *projDetailEnv) addEntry(amount, categoryID, date, note, projectID string, tags ...string) ledger.Entry {
	p.t.Helper()
	e, err := p.svc.Create(p.t.Context(), p.acc, p.user, ledger.Input{
		Amount:        amount,
		CategoryID:    categoryID,
		OccurredOn:    date,
		PaymentMethod: "upi",
		Note:          note,
		ProjectID:     projectID,
		Tags:          tags,
	})
	if err != nil {
		p.t.Fatal(err)
	}
	return e
}

func extractProjectLedgerHref(t testing.TB, body, linkText string) string {
	t.Helper()
	re := regexp.MustCompile(`<a href="([^"]+)">` + regexp.QuoteMeta(esc(linkText)) + `</a>`)
	m := re.FindStringSubmatch(body)
	if len(m) < 2 {
		t.Fatalf("ledger link %q not found in body:\n%s", linkText, body)
	}
	return html.UnescapeString(m[1])
}

func TestProjectDetailAccountIsolationAuthAndNotFound(t *testing.T) {
	now := time.Date(2026, time.December, 14, 10, 0, 0, 0, ist(t))
	p := newProjDetailEnv(t, now)

	projA := p.createProject(ledger.ProjectInput{
		Name:   "Secret Renovation A",
		Start:  "2026-12-01",
		End:    "2026-12-31",
		Budget: "25000",
	})
	p.addEntry("1250", p.catID("Food & Dining"), "2026-12-05", "account A secret paint", projA.ID)

	// Signed-out redirects to /login?next=... and htmx returns 401 HX-Redirect.
	runLang(t, p.app, "signed out GET /projects/{id}", langCall{
		method: http.MethodGet, url: "/projects/" + projA.ID, status: http.StatusSeeOther,
		check: func(t testing.TB, res *http.Response, _ string) {
			if loc := res.Header.Get("Location"); !strings.HasPrefix(loc, "/login") {
				t.Errorf("Location = %q, want /login prefix", loc)
			}
		},
	})
	runLang(t, p.app, "signed out htmx GET /projects/{id}", langCall{
		method: http.MethodGet, url: "/projects/" + projA.ID, status: http.StatusUnauthorized,
		headers: map[string]string{"HX-Request": "true"},
		check: func(t testing.TB, res *http.Response, _ string) {
			if got := res.Header.Get("HX-Redirect"); got != "/login" {
				t.Errorf("HX-Redirect = %q, want /login", got)
			}
		},
	})

	// Cross-origin POSTs with return=detail are refused 403.
	for _, action := range []struct {
		path string
		form url.Values
	}{
		{"/projects/" + projA.ID, url.Values{"name": {"Hijack"}, "return": {"detail"}}},
		{"/projects/" + projA.ID + "/close", url.Values{"return": {"detail"}}},
		{"/projects/" + projA.ID + "/reopen", url.Values{"return": {"detail"}}},
		{"/projects/" + projA.ID + "/delete", url.Values{"return": {"detail"}}},
	} {
		runLang(t, p.app, "cross-site "+action.path, langCall{
			method: http.MethodPost, url: action.path, cookie: p.cookie("en"), form: action.form,
			headers: map[string]string{"Origin": "https://evil.example.invalid", "Sec-Fetch-Site": "cross-site"},
			status:  http.StatusForbidden,
		})
	}

	// Second account cannot view or mutate projA; missing id returns same 404.
	_, tokB := createSecondAccountUser(t, p.app)
	for _, lang := range []string{"en", "ta"} {
		tr := p.tr(lang)
		cookieB := ui.SessionCookieName + "=" + tokB + "; lang=" + lang
		for _, tc := range []struct {
			name, method, path string
			form               url.Values
			cookie             string
		}{
			{"other account detail", http.MethodGet, "/projects/" + projA.ID, nil, cookieB},
			{"missing project detail", http.MethodGet, "/projects/doesnotexist999", nil, p.cookie(lang)},
			{"other account edit return=detail", http.MethodGet, "/projects/" + projA.ID + "/edit?return=detail", nil, cookieB},
			{"other account update return=detail", http.MethodPost, "/projects/" + projA.ID, url.Values{"name": {"Hijack"}, "return": {"detail"}}, cookieB},
			{"other account close return=detail", http.MethodPost, "/projects/" + projA.ID + "/close", url.Values{"return": {"detail"}}, cookieB},
			{"other account reopen return=detail", http.MethodPost, "/projects/" + projA.ID + "/reopen", url.Values{"return": {"detail"}}, cookieB},
			{"other account delete return=detail", http.MethodPost, "/projects/" + projA.ID + "/delete", url.Values{"return": {"detail"}}, cookieB},
		} {
			for _, htmx := range []bool{false, true} {
				var hdrs map[string]string
				if htmx {
					hdrs = map[string]string{"HX-Request": "true"}
				}
				runLang(t, p.app, lang+" "+tc.name, langCall{
					method: tc.method, url: tc.path, cookie: tc.cookie, form: tc.form, headers: hdrs, status: http.StatusNotFound,
					check: func(t testing.TB, _ *http.Response, body string) {
						mustContain(t, body, tr.T("error.project.not_found"))
						mustNotContain(t, body, projA.Name, "account A secret paint", "₹1,250")
					},
				})
			}
		}
	}

	got, err := p.svc.GetProject(t.Context(), p.acc, projA.ID)
	if err != nil || got.Name != projA.Name || got.Status != ledger.ProjectStatusOpen {
		t.Errorf("account A project mutated: %+v, err=%v", got, err)
	}
}

func TestProjectDetailContentCategoriesAndBudget(t *testing.T) {
	now := time.Date(2026, time.December, 14, 10, 0, 0, 0, ist(t))
	p := newProjDetailEnv(t, now)

	food := p.catID("Food & Dining")
	transport := p.catID("Transport")
	utilities := p.catID("Bills & Utilities")
	other := p.catID("Other")

	// Under-budget open project with both dates and >10 entries (latest 10 shown, oldest omitted).
	under := p.createProject(ledger.ProjectInput{
		Name:   "Home Reno",
		Start:  "2026-12-01",
		End:    "2026-12-31",
		Budget: "10000",
	})

	// List page links project name to /projects/{id}.
	p.call("en", http.MethodGet, "/projects", nil, false, http.StatusOK, func(t testing.TB, _ *http.Response, body string) {
		mustContain(t, body, `<a href="/projects/`+under.ID+`">Home Reno</a>`)
	})

	// Add 12 entries across 3 categories (Other has 0 entries in this project, plus a trashed entry in Other):
	// Transport: 6000 (1 entry), Food & Dining: 2500 (10 entries * 250), Bills & Utilities: 500 (1 entry).
	// Total = 9000 -> Transport 67% (6000/9000=66.67->67), Food & Dining 28% (2500/9000=27.78->28), Bills 6% (500/9000=5.56->6).
	for day := 1; day <= 10; day++ {
		var tags []string
		if day == 10 {
			tags = []string{"kitchen"}
		}
		p.addEntry("250", food, fmt.Sprintf("2026-12-%02d", day), fmt.Sprintf("reno-food-%02d", day), under.ID, tags...)
	}
	p.addEntry("500", utilities, "2026-12-11", "wire-fee", under.ID)
	p.addEntry("6000", transport, "2026-12-12", "sand-truck", under.ID)
	trashed := p.addEntry("4000", other, "2026-12-13", "trashed-item", under.ID)
	if _, err := p.svc.SoftDelete(t.Context(), p.acc, trashed.ID); err != nil {
		t.Fatal(err)
	}

	for _, lang := range []string{"en", "ta"} {
		tr := p.tr(lang)
		p.call(lang, http.MethodGet, "/projects/"+under.ID, nil, false, http.StatusOK, func(t testing.TB, _ *http.Response, body string) {
			wantTitle := tr.T("projects.detail_title", "name", under.Name)
			m := titleTagRE.FindStringSubmatch(body)
			if len(m) < 2 || m[1] != esc(wantTitle) {
				t.Errorf("%s <title> = %v, want %q", lang, m, wantTitle)
			}
			mustContain(t, body,
				`<html lang="`+lang+`">`,
				`>Home Reno</h1>`,
				`<a href="/projects">`+esc(tr.T("projects.back"))+`</a>`,
				esc(tr.T("projects.status_open")),
				esc(tr.T("summary.total_spent")), `₹9,000`,
				esc(tr.T("projects.detail_entries", "n", 12)),
				esc(tr.T("projects.dates_range", "start", formatDateLongTest(tr, "2026-12-01"), "end", formatDateLongTest(tr, "2026-12-31"))),
				esc(tr.T("projects.progress_text", "spent", "₹9,000", "budget", "₹10,000")),
				esc(tr.T("projects.left_text", "amount", "₹1,000")),
				`role="progressbar"`, `value="90"`, `aria-valuenow="90"`,
				esc(tr.T("summary.by_category")),
				esc(tr.T("projects.col_share")),
				esc(tr.T("projects.detail_latest")),
				esc(tr.T("projects.detail_view_all")),
				`sand-truck`, `wire-fee`, `reno-food-10`, `reno-food-03`, `kitchen`,
			)
			// Latest 10 entries shown, oldest two food entries and trashed entry omitted.
			mustNotContain(t, body, `reno-food-01`, `reno-food-02`, `trashed-item`, `Other`, `hx-delete`)
			if n := strings.Count(body, `<article class="expense-row">`); n != 10 {
				t.Errorf("%s latest entries rendered = %d, want 10", lang, n)
			}
			// Categories ordered largest first: Transport (₹6,000, 67%) > Food & Dining (₹2,500, 28%) > Bills & Utilities (₹500, 6%).
			catSection := body[strings.Index(body, `<table class="project-categories-table">`):]
			catSection = catSection[:strings.Index(catSection, `</table>`)]
			iTrans := strings.Index(catSection, "Transport")
			iFood := strings.Index(catSection, "Food &amp; Dining")
			iBills := strings.Index(catSection, "Bills &amp; Utilities")
			if !(iTrans > 0 && iTrans < iFood && iFood < iBills) {
				t.Errorf("category order wrong: trans=%d food=%d bills=%d", iTrans, iFood, iBills)
			}
			mustContain(t, catSection,
				`₹6,000`, esc(tr.T("summary.percent", "percent", 67)),
				`₹2,500`, esc(tr.T("summary.percent", "percent", 28)),
				`₹500`, esc(tr.T("summary.percent", "percent", 6)),
			)
			// Latest entries ordered newest first: sand-truck (Dec 12) > wire-fee (Dec 11) > reno-food-10 (Dec 10).
			iSand := strings.Index(body, "sand-truck")
			iWire := strings.Index(body, "wire-fee")
			iF10 := strings.Index(body, "reno-food-10")
			if !(iSand > 0 && iSand < iWire && iWire < iF10) {
				t.Errorf("latest entries order wrong: sand=%d wire=%d f10=%d", iSand, iWire, iF10)
			}
			assertIconsDecorative(t, body)
			if lang == "ta" {
				assertLocalized(t, enKeys(t), body, false)
			}
		})
	}

	// Over-budget project with start-only date caps progressbar at 100 and shows over_text; no-budget project shows no_budget.
	over := p.createProject(ledger.ProjectInput{Name: "Over Trip", Start: "2026-11-01", Budget: "1000"})
	p.addEntry("1500", transport, "2026-11-05", "flight", over.ID)
	noBudget := p.createProject(ledger.ProjectInput{Name: "Untimed", End: "2026-12-25"})
	p.addEntry("400", food, "2026-12-01", "snack", noBudget.ID)

	for _, lang := range []string{"en", "ta"} {
		tr := p.tr(lang)
		p.call(lang, http.MethodGet, "/projects/"+over.ID, nil, false, http.StatusOK, func(t testing.TB, _ *http.Response, body string) {
			mustContain(t, body,
				esc(tr.T("projects.dates_from", "start", formatDateLongTest(tr, "2026-11-01"))),
				esc(tr.T("projects.progress_text", "spent", "₹1,500", "budget", "₹1,000")),
				esc(tr.T("projects.over_text", "amount", "₹500")),
				`class="project-progress project-progress-over"`,
				`value="100"`, `aria-valuenow="100"`,
			)
		})
		p.call(lang, http.MethodGet, "/projects/"+noBudget.ID, nil, false, http.StatusOK, func(t testing.TB, _ *http.Response, body string) {
			mustContain(t, body,
				esc(tr.T("projects.dates_until", "end", formatDateLongTest(tr, "2026-12-25"))),
				esc(tr.T("projects.no_budget")),
			)
			mustNotContain(t, body, `class="project-progress`)
		})
	}

	if out := p.logs.String(); strings.Contains(out, "missing i18n key") || strings.Contains(out, "odd number") || strings.Contains(out, `"level":"WARN"`) || strings.Contains(out, `"level":"ERROR"`) {
		t.Errorf("warnings or errors logged:\n%s", out)
	}
}

func TestProjectDetailEmptyState(t *testing.T) {
	now := time.Date(2026, time.December, 14, 10, 0, 0, 0, ist(t))
	p := newProjDetailEnv(t, now)

	emptyProj := p.createProject(ledger.ProjectInput{Name: "Fresh Effort", Budget: "5000"})
	emptyTamil := p.createProject(ledger.ProjectInput{Name: "புதிய முயற்சி", Budget: "5000"})
	onlyTrashed := p.createProject(ledger.ProjectInput{Name: "Trashed Only"})
	trEntry := p.addEntry("900", p.catID("Food & Dining"), "2026-12-08", "gone", onlyTrashed.ID)
	if _, err := p.svc.SoftDelete(t.Context(), p.acc, trEntry.ID); err != nil {
		t.Fatal(err)
	}

	for _, proj := range []ledger.Project{emptyProj, emptyTamil, onlyTrashed} {
		for _, lang := range []string{"en", "ta"} {
			tr := p.tr(lang)
			p.call(lang, http.MethodGet, "/projects/"+proj.ID, nil, false, http.StatusOK, func(t testing.TB, _ *http.Response, body string) {
				mustContain(t, body,
					esc(tr.T("projects.detail_entries", "n", 0)),
					`₹0`,
					esc(tr.T("projects.detail_latest")),
					esc(tr.T("projects.detail_empty")),
					esc(tr.T("projects.detail_view_all")),
				)
				mustNotContain(t, body,
					`<table class="project-categories-table">`,
					esc(tr.T("summary.by_category")),
					`<article class="expense-row">`,
					`gone`,
				)
				if lang == "ta" {
					assertLocalized(t, enKeys(t), body, proj.ID == emptyTamil.ID)
				}
			})
		}
	}
}

func TestProjectDetailLedgerLinkDateRange(t *testing.T) {
	now := time.Date(2026, time.December, 14, 10, 0, 0, 0, ist(t))
	p := newProjDetailEnv(t, now)
	tr := p.tr("en")
	food := p.catID("Food & Dining")

	// 1. Both dates set within 3-year limit.
	both := p.createProject(ledger.ProjectInput{Name: "Bounded", Start: "2026-03-01", End: "2026-08-31"})
	p.addEntry("750", food, "2026-04-10", "bounded-exp", both.ID)

	// 2. Both dates set > 3-year limit -> clamped to 1096 inclusive days ending at End.
	wide := p.createProject(ledger.ProjectInput{Name: "Multi Year", Start: "2020-01-01", End: "2026-12-31"})

	// 3. No dates set -> 1096 inclusive days ending today (2023-12-15..2026-12-14).
	undated := p.createProject(ledger.ProjectInput{Name: "Undated"})
	p.addEntry("300", food, "2025-05-01", "undated-exp", undated.ID)

	// 4. Start-only and end-only -> same 3-year default window ending today.
	startOnly := p.createProject(ledger.ProjectInput{Name: "Start Only", Start: "2026-01-01"})
	endOnly := p.createProject(ledger.ProjectInput{Name: "End Only", End: "2026-12-31"})

	// 5. No dates set + future entry -> window shifts up to latest entry date.
	future := p.createProject(ledger.ProjectInput{Name: "Future Plan"})
	p.addEntry("1200", food, "2027-02-01", "advance-booking", future.ID)

	// 6. No dates set + entries only older than 3 years -> window ends on latest entry date so Ledger stays non-empty.
	historic := p.createProject(ledger.ProjectInput{Name: "Historic"})
	p.addEntry("450", food, "2021-06-15", "old-receipt", historic.ID)

	cases := []struct {
		name     string
		proj     ledger.Project
		wantFrom string
		wantTo   string
		wantNote string
	}{
		{"both dates", both, "2026-03-01", "2026-08-31", "bounded-exp"},
		{"both dates > 3y clamped", wide, "2024-01-01", "2026-12-31", ""},
		{"no dates", undated, "2023-12-15", "2026-12-14", "undated-exp"},
		{"start only", startOnly, "2023-12-15", "2026-12-14", ""},
		{"end only", endOnly, "2023-12-15", "2026-12-14", ""},
		{"no dates with future entry", future, "2024-02-02", "2027-02-01", "advance-booking"},
		{"no dates with >3y old entry", historic, "2018-06-16", "2021-06-15", "old-receipt"},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var href string
			p.call("en", http.MethodGet, "/projects/"+tc.proj.ID, nil, false, http.StatusOK, func(t testing.TB, _ *http.Response, body string) {
				href = extractProjectLedgerHref(t, body, tr.T("projects.detail_view_all"))
			})
			u, err := url.Parse(href)
			if err != nil {
				t.Fatalf("parse href %q: %v", href, err)
			}
			q := u.Query()
			if u.Path != "/ledger" || q.Get("project") != tc.proj.ID || q.Get("from") != tc.wantFrom || q.Get("to") != tc.wantTo {
				t.Fatalf("href = %q, want /ledger?from=%s&project=%s&to=%s", href, tc.wantFrom, tc.proj.ID, tc.wantTo)
			}

			// Follow the derived URL directly on /ledger: returns 200, keeps range & project chip, finds entries.
			p.call("en", http.MethodGet, href, nil, false, http.StatusOK, func(t testing.TB, _ *http.Response, body string) {
				gotFrom, gotTo := dateInputs(t, body)
				if gotFrom != tc.wantFrom || gotTo != tc.wantTo {
					t.Errorf("Ledger inputs From=%q To=%q, want %q..%q", gotFrom, gotTo, tc.wantFrom, tc.wantTo)
				}
				mustContain(t, body, esc(tc.proj.Name))
				if tc.wantNote != "" {
					mustContain(t, body, tc.wantNote)
				}
			})
		})
	}

	// Category breakdown row links to /ledger filtered by both project and category with the derived range.
	p.call("en", http.MethodGet, "/projects/"+both.ID, nil, false, http.StatusOK, func(t testing.TB, _ *http.Response, body string) {
		catHref := extractProjectLedgerHref(t, body, "Food & Dining")
		u, err := url.Parse(catHref)
		if err != nil {
			t.Fatal(err)
		}
		q := u.Query()
		if q.Get("project") != both.ID || q.Get("category") != food || q.Get("from") != "2026-03-01" || q.Get("to") != "2026-08-31" {
			t.Fatalf("category href = %q, unexpected params", catHref)
		}
		p.call("en", http.MethodGet, catHref, nil, false, http.StatusOK, func(t testing.TB, _ *http.Response, body string) {
			mustContain(t, body, "bounded-exp", "Food &amp; Dining", "Bounded")
		})
	})
}

func TestProjectDetailHeaderActions(t *testing.T) {
	now := time.Date(2026, time.December, 14, 10, 0, 0, 0, ist(t))
	p := newProjDetailEnv(t, now)

	existing := p.createProject(ledger.ProjectInput{Name: "Taken Name"})

	for _, lang := range []string{"en", "ta"} {
		tr := p.tr(lang)
		proj := p.createProject(ledger.ProjectInput{
			Name:   "Solar " + lang,
			Start:  "2026-10-01",
			End:    "2026-12-31",
			Budget: "50000",
		})

		// 1. Header on detail page shows Back, status badge, Edit, Close, Delete with matching aria-labels & icons.
		p.call(lang, http.MethodGet, "/projects/"+proj.ID, nil, false, http.StatusOK, func(t testing.TB, _ *http.Response, body string) {
			hdr := pageHeaderHTML(mainBody(body))
			mustContain(t, hdr,
				`<a href="/projects">`+esc(tr.T("projects.back"))+`</a>`,
				`id="project-detail-badge"`, esc(tr.T("projects.status_open")),
				`hx-confirm="`+esc(tr.T("projects.delete_confirm", "name", proj.Name))+`"`,
				`name="return" value="detail"`,
			)
			editLink := extractTagBySubstr(t, hdr, "<a", "</a>", `/projects/`+proj.ID+`/edit?return=detail`)
			assertAriaLabelAndVisibleText(t, editLink, "<a", "</a>", true, tr.T("projects.edit_aria", "name", proj.Name), tr.T("projects.edit"))
			closeBtn := extractFormSubmitButton(t, hdr, "/projects/"+proj.ID+"/close")
			assertAriaLabelAndVisibleText(t, closeBtn, "<button", "</button>", false, tr.T("projects.close_aria", "name", proj.Name), tr.T("projects.close"))
			delBtn := extractFormSubmitButton(t, hdr, "/projects/"+proj.ID+"/delete")
			assertAriaLabelAndVisibleText(t, delBtn, "<button", "</button>", true, tr.T("projects.delete_aria", "name", proj.Name), tr.T("projects.delete"))
		})

		// 2. Edit GET (HTMX & plain) pre-fills form; validation failure returns 422 and preserves DB; valid HTMX edit updates OOB header/title/body.
		p.call(lang, http.MethodGet, "/projects/"+proj.ID+"/edit?return=detail", nil, true, http.StatusOK, func(t testing.TB, _ *http.Response, body string) {
			mustContain(t, body,
				`id="project-detail-edit-name-`+proj.ID+`"`,
				`value="`+proj.Name+`"`,
				`value="50000.00"`,
				`name="return" value="detail"`,
				esc(tr.T("form.save")), esc(tr.T("form.cancel")),
			)
			mustNotContain(t, body, "<html")
		})
		p.call(lang, http.MethodGet, "/projects/"+proj.ID+"/edit?return=detail", nil, false, http.StatusOK, func(t testing.TB, _ *http.Response, body string) {
			mustContain(t, body, "<html", `id="project-detail-edit-name-`+proj.ID+`"`)
		})

		p.call(lang, http.MethodPost, "/projects/"+proj.ID, url.Values{
			"name":   {proj.Name},
			"start":  {"2026-12-20"},
			"end":    {"2026-12-01"},
			"budget": {"0"},
			"return": {"detail"},
		}, true, http.StatusUnprocessableEntity, func(t testing.TB, _ *http.Response, body string) {
			mustContain(t, body,
				`aria-invalid="true"`,
				esc(tr.T("error.project.dates_order")),
				esc(tr.T("error.project.budget_invalid")),
			)
			if lang == "ta" {
				assertLocalized(t, enKeys(t), body, false)
			}
		})
		p.call(lang, http.MethodPost, "/projects/"+proj.ID, url.Values{
			"name":   {existing.Name},
			"return": {"detail"},
		}, true, http.StatusUnprocessableEntity, func(t testing.TB, _ *http.Response, body string) {
			mustContain(t, body,
				`aria-invalid="true"`,
				esc(tr.T("error.project_name.duplicate")),
			)
			if lang == "ta" {
				assertLocalized(t, enKeys(t), body, false)
			}
		})

		renamed := "Solar Renamed " + lang
		p.call(lang, http.MethodPost, "/projects/"+proj.ID, url.Values{
			"name":   {renamed},
			"start":  {"2026-11-01"},
			"end":    {"2026-11-30"},
			"budget": {"60000"},
			"return": {"detail"},
		}, true, http.StatusOK, func(t testing.TB, _ *http.Response, body string) {
			mustContain(t, body,
				`id="project-detail-body"`,
				`id="project-detail-badge"`, `hx-swap-oob="outerHTML"`,
				`id="project-detail-actions"`,
				`hx-swap-oob="outerHTML:.topbar-title"`, `>`+renamed+`</h1>`,
				`<title>`+esc(tr.T("projects.detail_title", "name", renamed))+`</title>`,
				esc(tr.T("projects.updated_status", "name", renamed)),
				`₹60,000`,
			)
			if lang == "ta" {
				assertLocalized(t, enKeys(t), body, false)
			}
		})

		// Plain POST edit redirects 303 back to /projects/{id}.
		p.call(lang, http.MethodPost, "/projects/"+proj.ID, url.Values{
			"name":   {renamed},
			"budget": {"60000"},
			"return": {"detail"},
		}, false, http.StatusSeeOther, func(t testing.TB, res *http.Response, _ string) {
			if loc := res.Header.Get("Location"); loc != "/projects/"+proj.ID {
				t.Errorf("plain edit Location = %q, want /projects/%s", loc, proj.ID)
			}
		})

		// 3. Close & Reopen (HTMX & plain).
		p.call(lang, http.MethodPost, "/projects/"+proj.ID+"/close", url.Values{"return": {"detail"}}, true, http.StatusOK, func(t testing.TB, _ *http.Response, body string) {
			mustContain(t, body,
				esc(tr.T("projects.closed_status", "name", renamed)),
				`project-badge-closed`, esc(tr.T("projects.status_closed")),
				`/projects/`+proj.ID+`/reopen`,
			)
			mustNotContain(t, body, `/projects/`+proj.ID+`/close`)
			if lang == "ta" {
				assertLocalized(t, enKeys(t), body, false)
			}
		})
		if got, _ := p.svc.GetProject(t.Context(), p.acc, proj.ID); got.Status != ledger.ProjectStatusClosed {
			t.Errorf("after close status = %s, want closed", got.Status)
		}

		p.call(lang, http.MethodPost, "/projects/"+proj.ID+"/reopen", url.Values{"return": {"detail"}}, true, http.StatusOK, func(t testing.TB, _ *http.Response, body string) {
			mustContain(t, body,
				esc(tr.T("projects.reopened_status", "name", renamed)),
				`project-badge-open`, esc(tr.T("projects.status_open")),
				`/projects/`+proj.ID+`/close`,
			)
			mustNotContain(t, body, `/projects/`+proj.ID+`/reopen`)
			if lang == "ta" {
				assertLocalized(t, enKeys(t), body, false)
			}
		})
		for _, act := range []string{"close", "reopen"} {
			p.call(lang, http.MethodPost, "/projects/"+proj.ID+"/"+act, url.Values{"return": {"detail"}}, false, http.StatusSeeOther, func(t testing.TB, res *http.Response, _ string) {
				if loc := res.Header.Get("Location"); loc != "/projects/"+proj.ID {
					t.Errorf("plain %s Location = %q", act, loc)
				}
			})
		}

		// 4. Delete unused project: HTMX sets HX-Redirect: /projects; plain returns 303 to /projects.
		p.call(lang, http.MethodPost, "/projects/"+proj.ID+"/delete", url.Values{"return": {"detail"}}, true, http.StatusOK, func(t testing.TB, res *http.Response, _ string) {
			if got := res.Header.Get("HX-Redirect"); got != "/projects" {
				t.Errorf("HX-Redirect = %q, want /projects", got)
			}
		})
		if _, err := p.svc.GetProject(t.Context(), p.acc, proj.ID); err == nil {
			t.Errorf("deleted project %s still exists", proj.ID)
		}
	}

	plainDel := p.createProject(ledger.ProjectInput{Name: "Plain Del"})
	p.call("en", http.MethodPost, "/projects/"+plainDel.ID+"/delete", url.Values{"return": {"detail"}}, false, http.StatusSeeOther, func(t testing.TB, res *http.Response, _ string) {
		if loc := res.Header.Get("Location"); loc != "/projects" {
			t.Errorf("plain delete Location = %q, want /projects", loc)
		}
	})

	// 5. Delete refused when in use (active entry, trashed entry, and bill): 422, shows error & Close instead of Delete.
	inUseActive := p.createProject(ledger.ProjectInput{Name: "In Use Active"})
	p.addEntry("100", p.catID("Food & Dining"), "2026-12-05", "used", inUseActive.ID)

	inUseTrashed := p.createProject(ledger.ProjectInput{Name: "In Use Trashed"})
	te := p.addEntry("100", p.catID("Food & Dining"), "2026-12-05", "trashed", inUseTrashed.ID)
	if _, err := p.svc.SoftDelete(t.Context(), p.acc, te.ID); err != nil {
		t.Fatal(err)
	}

	inUseBill := p.createProject(ledger.ProjectInput{Name: "In Use Bill"})
	bill, err := p.bsvc.Create(t.Context(), p.acc, bills.Input{
		Name: "Fiber", Amount: "999", CategoryID: p.catID("Bills & Utilities"), Cycle: bills.CycleMonthly, DueDate: "2026-12-10",
	})
	if err != nil {
		t.Fatal(err)
	}
	billRec, err := p.app.FindRecordById("recurring_bills", bill.ID)
	if err != nil {
		t.Fatal(err)
	}
	billRec.Set("project", inUseBill.ID)
	if err := p.app.Save(billRec); err != nil {
		t.Fatal(err)
	}

	for _, proj := range []ledger.Project{inUseActive, inUseTrashed, inUseBill} {
		for _, lang := range []string{"en", "ta"} {
			tr := p.tr(lang)
			for _, htmx := range []bool{true, false} {
				p.call(lang, http.MethodPost, "/projects/"+proj.ID+"/delete", url.Values{"return": {"detail"}}, htmx, http.StatusUnprocessableEntity, func(t testing.TB, _ *http.Response, body string) {
					mustContain(t, body,
						esc(tr.T("error.project.in_use", "name", proj.Name)),
						esc(tr.T("projects.in_use_note")),
						`/projects/`+proj.ID+`/close`,
					)
					mustNotContain(t, body, `action="/projects/`+proj.ID+`/delete"`)
					if lang == "ta" {
						assertLocalized(t, enKeys(t), body, false)
					}
				})
			}
		}
		if _, err := p.svc.GetProject(t.Context(), p.acc, proj.ID); err != nil {
			t.Errorf("in-use project %s was deleted", proj.ID)
		}
	}
}
