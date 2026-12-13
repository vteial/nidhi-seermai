package ui_test

import (
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"testing"

	"github.com/pocketbase/pocketbase/tests"
	"github.com/vteial/nidhi-seermai/internal/bills"
	"github.com/vteial/nidhi-seermai/internal/i18n"
	"github.com/vteial/nidhi-seermai/internal/ledger"
	"github.com/vteial/nidhi-seermai/internal/ui"
)

type projEnv struct {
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

func newProjEnv(t *testing.T) *projEnv {
	t.Helper()
	app, user, tok, logs := newLoggedApp(t)
	b, err := i18n.New(nil)
	if err != nil {
		t.Fatal(err)
	}
	loc := ist(t)
	return &projEnv{
		t:      t,
		app:    app,
		svc:    ledger.New(app, loc),
		bsvc:   bills.New(app, loc, nil),
		acc:    user.GetString("account"),
		user:   user.Id,
		tok:    tok,
		logs:   logs,
		bundle: b,
	}
}

func (p *projEnv) tr(lang string) *i18n.Translator { return p.bundle.Translator(lang) }

func (p *projEnv) cookie(lang string) string {
	return ui.SessionCookieName + "=" + p.tok + "; lang=" + lang
}

func (p *projEnv) call(lang, method, path string, form url.Values, htmx bool, status int, check func(t testing.TB, res *http.Response, body string)) {
	p.t.Helper()
	call := langCall{method: method, url: path, status: status, cookie: p.cookie(lang), form: form, check: check}
	if htmx {
		call.headers = map[string]string{"HX-Request": "true"}
	}
	runLang(p.t, p.app, lang+" "+method+" "+path, call)
}

func (p *projEnv) createProject(in ledger.ProjectInput) ledger.Project {
	p.t.Helper()
	proj, err := p.svc.CreateProject(p.t.Context(), p.acc, in)
	if err != nil {
		p.t.Fatal(err)
	}
	return proj
}

func (p *projEnv) byID(id string) (ledger.ProjectSummary, bool) {
	p.t.Helper()
	proj, err := p.svc.GetProject(p.t.Context(), p.acc, id)
	if err != nil {
		return ledger.ProjectSummary{}, false
	}
	return proj, true
}

func (p *projEnv) foodID() string {
	return getSeededCategoryID(p.t, p.app, p.acc, "Food & Dining")
}

func (p *projEnv) addExpense(amount, projectID string) ledger.Entry {
	p.t.Helper()
	e, err := p.svc.Create(p.t.Context(), p.acc, p.user, ledger.Input{
		Amount:     amount,
		CategoryID: p.foodID(),
		OccurredOn: "2026-12-05",
		Note:       "proj-exp",
		ProjectID:  projectID,
	})
	if err != nil {
		p.t.Fatal(err)
	}
	return e
}

func projectRowHTML(t testing.TB, body, id string) string {
	t.Helper()
	re := regexp.MustCompile(`(?s)<tr id="project-row-` + regexp.QuoteMeta(id) + `".*?</tr>`)
	m := re.FindString(body)
	if m == "" {
		t.Fatalf("project row for %s not found in:\n%s", id, body)
	}
	return m
}

func TestProjectsPageRendersLabelsEmptyAndOrdering(t *testing.T) {
	p := newProjEnv(t)

	// Empty state first.
	for _, lang := range []string{"en", "ta"} {
		tr := p.tr(lang)
		p.call(lang, http.MethodGet, "/projects", nil, false, http.StatusOK, func(t testing.TB, _ *http.Response, body string) {
			mustContain(t, body,
				"<title>"+esc(tr.T("projects.title"))+"</title>",
				esc(tr.T("projects.heading")),
				esc(tr.T("projects.hint")),
				esc(tr.T("projects.add_heading")),
				esc(tr.T("projects.name_label")),
				esc(tr.T("projects.start_label")),
				esc(tr.T("projects.end_label")),
				esc(tr.T("projects.budget_label")),
				esc(tr.T("projects.add_button")),
				esc(tr.T("projects.list_heading")),
				esc(tr.T("projects.empty")),
				`<span class="rupee-prefix" aria-hidden="true">₹</span>`,
				`maxlength="60"`,
				`aria-current="page"`,
				`<html lang="`+lang+`">`,
			)
			mustNotContain(t, body, `<table class="projects-table">`)
			if n := strings.Count(body, "<h1"); n != 1 {
				t.Errorf("h1 count = %d, want 1", n)
			}
			if lang == "en" && hasTamil(body) {
				t.Error("English /projects page contains Tamil text")
			}
			if lang == "ta" {
				assertLocalized(t, enKeys(t), body, true)
			}
		})
	}

	// Create Open and Closed projects out of order to verify ListProjects ordering is preserved.
	zetaClosed := p.createProject(ledger.ProjectInput{Name: "Zeta Closed", Start: "2026-01-01"})
	if _, err := p.svc.CloseProject(t.Context(), p.acc, zetaClosed.ID); err != nil {
		t.Fatal(err)
	}
	betaOpen := p.createProject(ledger.ProjectInput{Name: "Beta Open", Start: "2026-12-01", End: "2026-12-31", Budget: "10000"})
	alphaClosed := p.createProject(ledger.ProjectInput{Name: "Alpha Closed", End: "2026-11-30"})
	if _, err := p.svc.CloseProject(t.Context(), p.acc, alphaClosed.ID); err != nil {
		t.Fatal(err)
	}
	alphaOpen := p.createProject(ledger.ProjectInput{Name: "Alpha Open"})

	for _, lang := range []string{"en", "ta"} {
		tr := p.tr(lang)
		p.call(lang, http.MethodGet, "/projects", nil, false, http.StatusOK, func(t testing.TB, _ *http.Response, body string) {
			for _, key := range []string{
				"projects.col_name", "projects.col_status", "projects.col_dates",
				"projects.col_spent", "projects.col_budget",
			} {
				mustContain(t, body, esc(tr.T(key)))
			}
			mustNotContain(t, body, esc(tr.T("projects.empty")))

			// Ordering: Open (Alpha Open, Beta Open), then Closed (Alpha Closed, Zeta Closed).
			order := []string{alphaOpen.ID, betaOpen.ID, alphaClosed.ID, zetaClosed.ID}
			prev := -1
			for _, id := range order {
				idx := strings.Index(body, `id="project-row-`+id+`"`)
				if idx < 0 {
					t.Fatalf("missing row for %s", id)
				}
				if idx <= prev {
					t.Errorf("row order wrong at %s (idx=%d <= prev=%d)", id, idx, prev)
				}
				prev = idx
			}

			// Row details and aria-labels for Open project with both dates.
			betaRow := projectRowHTML(t, body, betaOpen.ID)
			mustContain(t, betaRow,
				esc(tr.T("projects.status_open")),
				esc(tr.T("projects.dates_range", "start", formatDateLongTest(tr, "2026-12-01"), "end", formatDateLongTest(tr, "2026-12-31"))),
				`hx-confirm="`+esc(tr.T("projects.delete_confirm", "name", betaOpen.Name))+`"`,
			)
			editLink := extractTagBySubstr(t, betaRow, "<a", "</a>", `href="/projects/`+betaOpen.ID+`/edit"`)
			assertAriaLabelAndVisibleText(t, editLink, "<a", "</a>", true, tr.T("projects.edit_aria", "name", betaOpen.Name), tr.T("projects.edit"))
			closeBtn := extractFormSubmitButton(t, betaRow, "/projects/"+betaOpen.ID+"/close")
			assertAriaLabelAndVisibleText(t, closeBtn, "<button", "</button>", false, tr.T("projects.close_aria", "name", betaOpen.Name), tr.T("projects.close"))
			delBtn := extractFormSubmitButton(t, betaRow, "/projects/"+betaOpen.ID+"/delete")
			assertAriaLabelAndVisibleText(t, delBtn, "<button", "</button>", true, tr.T("projects.delete_aria", "name", betaOpen.Name), tr.T("projects.delete"))

			// Closed rows show start-only / end-only dates and Reopen button.
			alphaClosedRow := projectRowHTML(t, body, alphaClosed.ID)
			mustContain(t, alphaClosedRow,
				esc(tr.T("projects.status_closed")),
				esc(tr.T("projects.dates_until", "end", formatDateLongTest(tr, "2026-11-30"))),
			)
			reopenBtn := extractFormSubmitButton(t, alphaClosedRow, "/projects/"+alphaClosed.ID+"/reopen")
			assertAriaLabelAndVisibleText(t, reopenBtn, "<button", "</button>", true, tr.T("projects.reopen_aria", "name", alphaClosed.Name), tr.T("projects.reopen"))

			zetaClosedRow := projectRowHTML(t, body, zetaClosed.ID)
			mustContain(t, zetaClosedRow, esc(tr.T("projects.dates_from", "start", formatDateLongTest(tr, "2026-01-01"))))

			assertIconsDecorative(t, body)
			if lang == "ta" {
				assertLocalized(t, enKeys(t), body, true)
			}
		})
	}
}

func TestProjectsProgressBarTextAndValues(t *testing.T) {
	p := newProjEnv(t)

	under := p.createProject(ledger.ProjectInput{Name: "Under Budget", Budget: "5000"})
	p.addExpense("2000", under.ID)
	trashed := p.addExpense("9000", under.ID)
	if _, err := p.svc.SoftDelete(t.Context(), p.acc, trashed.ID); err != nil {
		t.Fatal(err)
	}

	exact := p.createProject(ledger.ProjectInput{Name: "Exact Budget", Budget: "5000"})
	p.addExpense("5000", exact.ID)

	over := p.createProject(ledger.ProjectInput{Name: "Over Budget", Budget: "5000"})
	p.addExpense("6500", over.ID)

	noBudget := p.createProject(ledger.ProjectInput{Name: "No Budget"})
	p.addExpense("1200", noBudget.ID)

	for _, lang := range []string{"en", "ta"} {
		tr := p.tr(lang)
		p.call(lang, http.MethodGet, "/projects", nil, false, http.StatusOK, func(t testing.TB, _ *http.Response, body string) {
			// Under budget: ₹2,000 of ₹5,000, ₹3,000 left, value=40, not over.
			uRow := projectRowHTML(t, body, under.ID)
			mustContain(t, uRow,
				esc(tr.T("projects.progress_text", "spent", "₹2,000", "budget", "₹5,000")),
				esc(tr.T("projects.left_text", "amount", "₹3,000")),
				`role="progressbar"`,
				`value="40"`,
				`max="100"`,
				`aria-valuenow="40"`,
				`aria-valuemin="0"`,
				`aria-valuemax="100"`,
				`aria-label="`+esc(tr.T("projects.progress_aria", "spent", "₹2,000", "budget", "₹5,000"))+`"`,
			)
			mustNotContain(t, uRow, "project-progress-over", "project-over")
			if strings.Index(uRow, esc(tr.T("projects.progress_text", "spent", "₹2,000", "budget", "₹5,000"))) > strings.Index(uRow, `role="progressbar"`) {
				t.Error("progress text must appear before progressbar")
			}

			// At budget: ₹5,000 of ₹5,000, ₹0 left, value=100, not over.
			eRow := projectRowHTML(t, body, exact.ID)
			mustContain(t, eRow,
				esc(tr.T("projects.progress_text", "spent", "₹5,000", "budget", "₹5,000")),
				esc(tr.T("projects.left_text", "amount", "₹0")),
				`role="progressbar"`,
				`value="100"`,
				`aria-valuenow="100"`,
				`aria-label="`+esc(tr.T("projects.progress_aria", "spent", "₹5,000", "budget", "₹5,000"))+`"`,
			)
			mustNotContain(t, eRow, "project-progress-over", "project-over")

			// Over budget: ₹6,500 of ₹5,000, ₹1,500 over budget, visually capped at 100%.
			oRow := projectRowHTML(t, body, over.ID)
			mustContain(t, oRow,
				esc(tr.T("projects.progress_text", "spent", "₹6,500", "budget", "₹5,000")),
				esc(tr.T("projects.over_text", "amount", "₹1,500")),
				`class="project-over"`,
				`class="project-progress project-progress-over"`,
				`role="progressbar"`,
				`value="100"`,
				`aria-valuenow="100"`,
				`aria-label="`+esc(tr.T("projects.progress_aria", "spent", "₹6,500", "budget", "₹5,000"))+`"`,
			)

			// No budget set: text "No budget set", spent ₹1,200, no progressbar.
			nRow := projectRowHTML(t, body, noBudget.ID)
			mustContain(t, nRow,
				"₹1,200",
				esc(tr.T("projects.no_budget")),
			)
			mustNotContain(t, nRow, `role="progressbar"`, `<progress`)

			if lang == "ta" {
				assertLocalized(t, enKeys(t), body, true)
			}
		})
	}
}

func TestProjectAddHTMXPlainAndErrors(t *testing.T) {
	p := newProjEnv(t)
	p.createProject(ledger.ProjectInput{Name: "Home Reno"})

	// Validation errors preserve values and mark invalid fields.
	for _, lang := range []string{"en", "ta"} {
		tr := p.tr(lang)
		for _, tc := range []struct {
			name, projName, start, end, budget string
			wantErrID, wantMsg                 string
		}{
			{"empty name", "  ", "", "", "", "project-add-name-error", tr.T("error.project_name.required")},
			{"long name", strings.Repeat("x", 61), "", "", "", "project-add-name-error", tr.T("error.project_name.too_long", "max", 60)},
			{"duplicate name", "HOME RENO", "", "", "", "project-add-name-error", tr.T("error.project_name.duplicate")},
			{"dates order", "Wedding", "2026-12-20", "2026-12-10", "", "project-add-end-error", tr.T("error.project.dates_order")},
			{"bad start date", "Wedding", "2026-99-99", "", "", "project-add-start-error", tr.T("error.date.invalid")},
			{"budget zero", "Wedding", "", "", "0", "project-add-budget-error", tr.T("error.project.budget_invalid")},
			{"budget negative", "Wedding", "", "", "-50", "project-add-budget-error", tr.T("error.project.budget_invalid")},
			{"budget invalid char", "Wedding", "", "", "abc", "project-add-budget-error", tr.T("error.amount.invalid_char")},
		} {
			form := url.Values{
				"name":   {tc.projName},
				"start":  {tc.start},
				"end":    {tc.end},
				"budget": {tc.budget},
			}
			for _, htmx := range []bool{true, false} {
				p.call(lang, http.MethodPost, "/projects", form, htmx, http.StatusUnprocessableEntity, func(t testing.TB, _ *http.Response, body string) {
					mustContain(t, body,
						esc(tr.T("form.validation_summary")),
						`aria-invalid="true"`,
						`<small id="`+tc.wantErrID+`" class="field-error">`+esc(tc.wantMsg)+`</small>`,
					)
					if lang == "ta" {
						assertLocalized(t, enKeys(t), body, !htmx)
					}
				})
			}
		}
	}

	// Happy path HTMX create.
	for _, lang := range []string{"en", "ta"} {
		tr := p.tr(lang)
		name := "Laptop " + lang
		p.call(lang, http.MethodPost, "/projects", url.Values{
			"name":   {"  " + name + "  "},
			"start":  {"2026-12-01"},
			"end":    {"2026-12-31"},
			"budget": {"1.2k"},
		}, true, http.StatusOK, func(t testing.TB, _ *http.Response, body string) {
			mustContain(t, body,
				`id="projects-list"`,
				name,
				"₹1,200",
				`id="projects-status"`,
				`role="status"`,
				`hx-swap-oob="outerHTML"`,
				esc(tr.T("projects.added_status", "name", name)),
				`id="project-add-form"`,
			)
			mustNotContain(t, body, `aria-invalid`)
			if lang == "ta" {
				assertLocalized(t, enKeys(t), body, false)
			}
		})
	}

	// Happy path plain POST redirects 303 to /projects.
	p.call("en", http.MethodPost, "/projects", url.Values{"name": {"Plain Project"}}, false, http.StatusSeeOther, func(t testing.TB, res *http.Response, _ string) {
		if loc := res.Header.Get("Location"); loc != "/projects" {
			t.Errorf("Location = %q, want /projects", loc)
		}
	})

	all, err := p.svc.ListProjects(t.Context(), p.acc)
	if err != nil {
		t.Fatal(err)
	}
	if len(all) != 4 {
		t.Errorf("got %d projects, want 4", len(all))
	}
}

func TestProjectEditFlow(t *testing.T) {
	p := newProjEnv(t)
	other := p.createProject(ledger.ProjectInput{Name: "Existing"})

	for _, lang := range []string{"en", "ta"} {
		tr := p.tr(lang)
		proj := p.createProject(ledger.ProjectInput{
			Name:   "Trip " + lang,
			Start:  "2026-12-01",
			End:    "2026-12-10",
			Budget: "25000",
		})

		// GET edit form (HTMX and plain).
		p.call(lang, http.MethodGet, "/projects/"+proj.ID+"/edit", nil, true, http.StatusOK, func(t testing.TB, _ *http.Response, body string) {
			mustContain(t, body,
				`<tr id="project-row-`+proj.ID+`"`,
				esc(tr.T("projects.edit_heading")),
				`id="project-edit-name-`+proj.ID+`"`,
				`value="`+proj.Name+`"`,
				`value="2026-12-01"`,
				`value="2026-12-10"`,
				`value="25000.00"`,
				esc(tr.T("form.save")),
				esc(tr.T("form.cancel")),
			)
			mustNotContain(t, body, "<html")
		})
		p.call(lang, http.MethodGet, "/projects/"+proj.ID+"/edit", nil, false, http.StatusOK, func(t testing.TB, _ *http.Response, body string) {
			mustContain(t, body, "<html", `id="project-edit-name-`+proj.ID+`"`)
		})

		// Edit validation error keeps typed values and leaves DB unchanged.
		p.call(lang, http.MethodPost, "/projects/"+proj.ID, url.Values{
			"name":   {""},
			"start":  {"2026-12-20"},
			"end":    {"2026-12-05"},
			"budget": {"0"},
		}, true, http.StatusUnprocessableEntity, func(t testing.TB, _ *http.Response, body string) {
			mustContain(t, body,
				`aria-invalid="true"`,
				esc(tr.T("error.project_name.required")),
				esc(tr.T("error.project.dates_order")),
				esc(tr.T("error.project.budget_invalid")),
			)
			if lang == "ta" {
				assertLocalized(t, enKeys(t), body, false)
			}
		})
		p.call(lang, http.MethodPost, "/projects/"+proj.ID, url.Values{
			"name": {other.Name},
		}, true, http.StatusUnprocessableEntity, func(t testing.TB, _ *http.Response, body string) {
			mustContain(t, body,
				`aria-invalid="true"`,
				esc(tr.T("error.project_name.duplicate")),
			)
			if lang == "ta" {
				assertLocalized(t, enKeys(t), body, false)
			}
		})
		got, _ := p.byID(proj.ID)
		if got.Name != proj.Name || got.BudgetMinor != 2500000 {
			t.Errorf("failed update mutated project: %+v", got)
		}

		// Edit success (including clearing dates and budget).
		newName := "Updated " + lang
		p.call(lang, http.MethodPost, "/projects/"+proj.ID, url.Values{
			"name":   {newName},
			"start":  {""},
			"end":    {""},
			"budget": {""},
		}, true, http.StatusOK, func(t testing.TB, _ *http.Response, body string) {
			mustContain(t, body,
				esc(tr.T("projects.updated_status", "name", newName)),
				esc(tr.T("projects.no_budget")),
				newName,
			)
			if lang == "ta" {
				assertLocalized(t, enKeys(t), body, false)
			}
		})
		got, _ = p.byID(proj.ID)
		if got.Name != newName || got.Start != "" || got.End != "" || got.BudgetMinor != 0 {
			t.Errorf("unexpected updated project: %+v", got)
		}

		// Plain POST edit redirects 303.
		p.call(lang, http.MethodPost, "/projects/"+proj.ID, url.Values{"name": {"Plain " + lang}}, false, http.StatusSeeOther, func(t testing.TB, res *http.Response, _ string) {
			if loc := res.Header.Get("Location"); loc != "/projects" {
				t.Errorf("Location = %q, want /projects", loc)
			}
		})
	}
}

func TestProjectCloseAndReopen(t *testing.T) {
	p := newProjEnv(t)

	for _, lang := range []string{"en", "ta"} {
		tr := p.tr(lang)
		proj := p.createProject(ledger.ProjectInput{Name: "Event " + lang, Budget: "10000"})

		// Close via HTMX.
		p.call(lang, http.MethodPost, "/projects/"+proj.ID+"/close", nil, true, http.StatusOK, func(t testing.TB, _ *http.Response, body string) {
			mustContain(t, body, esc(tr.T("projects.closed_status", "name", proj.Name)))
			row := projectRowHTML(t, body, proj.ID)
			mustContain(t, row, esc(tr.T("projects.status_closed")), "/reopen")
			mustNotContain(t, row, "/close")
			if lang == "ta" {
				assertLocalized(t, enKeys(t), body, false)
			}
		})
		if got, _ := p.byID(proj.ID); got.Status != ledger.ProjectStatusClosed || got.BudgetMinor != 1000000 {
			t.Errorf("after close = %+v", got)
		}

		// Reopen via HTMX.
		p.call(lang, http.MethodPost, "/projects/"+proj.ID+"/reopen", nil, true, http.StatusOK, func(t testing.TB, _ *http.Response, body string) {
			mustContain(t, body, esc(tr.T("projects.reopened_status", "name", proj.Name)))
			row := projectRowHTML(t, body, proj.ID)
			mustContain(t, row, esc(tr.T("projects.status_open")), "/close")
			mustNotContain(t, row, "/reopen")
			if lang == "ta" {
				assertLocalized(t, enKeys(t), body, false)
			}
		})
		if got, _ := p.byID(proj.ID); got.Status != ledger.ProjectStatusOpen {
			t.Errorf("after reopen = %+v", got)
		}

		// Plain POST redirects 303.
		for _, action := range []string{"close", "reopen"} {
			p.call(lang, http.MethodPost, "/projects/"+proj.ID+"/"+action, nil, false, http.StatusSeeOther, func(t testing.TB, res *http.Response, _ string) {
				if loc := res.Header.Get("Location"); loc != "/projects" {
					t.Errorf("%s Location = %q", action, loc)
				}
			})
		}
	}
}

func TestProjectDeleteHappyPathAndInUseRefusal(t *testing.T) {
	p := newProjEnv(t)

	// 1. Happy path delete (HTMX and plain).
	for _, lang := range []string{"en", "ta"} {
		tr := p.tr(lang)
		unused := p.createProject(ledger.ProjectInput{Name: "Temp " + lang})
		p.call(lang, http.MethodPost, "/projects/"+unused.ID+"/delete", nil, true, http.StatusOK, func(t testing.TB, _ *http.Response, body string) {
			mustContain(t, body, esc(tr.T("projects.deleted_status", "name", unused.Name)))
			mustNotContain(t, body, `id="project-row-`+unused.ID+`"`)
			if lang == "ta" {
				assertLocalized(t, enKeys(t), body, false)
			}
		})
		if _, ok := p.byID(unused.ID); ok {
			t.Errorf("deleted project %s still exists", unused.ID)
		}
	}
	unusedPlain := p.createProject(ledger.ProjectInput{Name: "Plain Unused"})
	p.call("en", http.MethodPost, "/projects/"+unusedPlain.ID+"/delete", nil, false, http.StatusSeeOther, func(t testing.TB, res *http.Response, _ string) {
		if loc := res.Header.Get("Location"); loc != "/projects" {
			t.Errorf("Location = %q, want /projects", loc)
		}
	})
	if _, ok := p.byID(unusedPlain.ID); ok {
		t.Errorf("plain deleted project still exists")
	}

	// 2. Delete refused when in use: active entry, trashed entry, and recurring bill.
	usedActive := p.createProject(ledger.ProjectInput{Name: "Active Entry Project"})
	p.addExpense("100", usedActive.ID)

	usedTrashed := p.createProject(ledger.ProjectInput{Name: "Trashed Entry Project"})
	trashed := p.addExpense("200", usedTrashed.ID)
	if _, err := p.svc.SoftDelete(t.Context(), p.acc, trashed.ID); err != nil {
		t.Fatal(err)
	}

	usedBill := p.createProject(ledger.ProjectInput{Name: "Bill Project"})
	bill, err := p.bsvc.Create(t.Context(), p.acc, bills.Input{
		Name:       "Internet",
		Amount:     "999",
		CategoryID: p.foodID(),
		Cycle:      bills.CycleMonthly,
		DueDate:    "2026-12-10",
	})
	if err != nil {
		t.Fatal(err)
	}
	billRec, err := p.app.FindRecordById("recurring_bills", bill.ID)
	if err != nil {
		t.Fatal(err)
	}
	billRec.Set("project", usedBill.ID)
	if err := p.app.Save(billRec); err != nil {
		t.Fatal(err)
	}

	for _, proj := range []ledger.Project{usedActive, usedTrashed, usedBill} {
		for _, lang := range []string{"en", "ta"} {
			tr := p.tr(lang)
			for _, htmx := range []bool{true, false} {
				p.call(lang, http.MethodPost, "/projects/"+proj.ID+"/delete", nil, htmx, http.StatusUnprocessableEntity, func(t testing.TB, _ *http.Response, body string) {
					mustContain(t, body,
						esc(tr.T("error.project.in_use", "name", proj.Name)),
					)
					row := projectRowHTML(t, body, proj.ID)
					mustContain(t, row,
						esc(tr.T("projects.in_use_note")),
						`action="/projects/`+proj.ID+`/close"`,
					)
					mustNotContain(t, row, `action="/projects/`+proj.ID+`/delete"`)
					if lang == "ta" {
						assertLocalized(t, enKeys(t), body, !htmx)
					}
				})
			}
		}
		if _, ok := p.byID(proj.ID); !ok {
			t.Errorf("in-use project %s was deleted", proj.ID)
		}
	}
}

func TestProjectRoutesAccountIsolation(t *testing.T) {
	p := newProjEnv(t)
	accB, _ := createSecondAccountUser(t, p.app)
	projB, err := p.svc.CreateProject(t.Context(), accB, ledger.ProjectInput{Name: "Secret B"})
	if err != nil {
		t.Fatal(err)
	}

	for _, lang := range []string{"en", "ta"} {
		tr := p.tr(lang)
		for _, tc := range []struct {
			method, path string
			form         url.Values
		}{
			{http.MethodGet, "/projects/" + projB.ID + "/edit", nil},
			{http.MethodPost, "/projects/" + projB.ID, url.Values{"name": {"Hijack"}}},
			{http.MethodPost, "/projects/" + projB.ID + "/close", nil},
			{http.MethodPost, "/projects/" + projB.ID + "/reopen", nil},
			{http.MethodPost, "/projects/" + projB.ID + "/delete", nil},
			{http.MethodPost, "/projects/doesnotexist/delete", nil},
		} {
			for _, htmx := range []bool{true, false} {
				p.call(lang, tc.method, tc.path, tc.form, htmx, http.StatusNotFound, func(t testing.TB, _ *http.Response, body string) {
					mustContain(t, body, tr.T("error.project.not_found"))
					mustNotContain(t, body, "Secret B")
				})
			}
		}
	}

	p.call("en", http.MethodGet, "/projects", nil, false, http.StatusOK, func(t testing.TB, _ *http.Response, body string) {
		mustNotContain(t, body, "Secret B", projB.ID)
	})
	gotB, err := p.svc.GetProject(t.Context(), accB, projB.ID)
	if err != nil || gotB.Name != "Secret B" || gotB.Status != ledger.ProjectStatusOpen {
		t.Errorf("account B project changed: %+v, err=%v", gotB, err)
	}
}

func TestProjectRoutesRefuseCrossSiteAndSignedOut(t *testing.T) {
	p := newProjEnv(t)
	proj := p.createProject(ledger.ProjectInput{Name: "Guarded"})

	posts := []struct {
		path string
		form url.Values
	}{
		{"/projects", url.Values{"name": {"Evil"}}},
		{"/projects/" + proj.ID, url.Values{"name": {"Evil"}}},
		{"/projects/" + proj.ID + "/close", nil},
		{"/projects/" + proj.ID + "/reopen", nil},
		{"/projects/" + proj.ID + "/delete", nil},
	}
	for _, post := range posts {
		form := post.form
		if form == nil {
			form = url.Values{}
		}
		runLang(t, p.app, "cross-site "+post.path, langCall{
			method: http.MethodPost, url: post.path, cookie: p.cookie("en"), form: form, status: http.StatusForbidden,
			headers: map[string]string{"Sec-Fetch-Site": "cross-site", "Origin": "https://evil.example"},
		})
		runLang(t, p.app, "signed out "+post.path, langCall{
			method: http.MethodPost, url: post.path, form: form, status: http.StatusSeeOther,
			check: func(t testing.TB, res *http.Response, _ string) {
				if loc := res.Header.Get("Location"); !strings.HasPrefix(loc, "/login") {
					t.Errorf("Location = %q, want /login", loc)
				}
			},
		})
		runLang(t, p.app, "signed out htmx "+post.path, langCall{
			method: http.MethodPost, url: post.path, form: form, status: http.StatusUnauthorized,
			headers: map[string]string{"HX-Request": "true"},
		})
	}

	for _, path := range []string{"/projects", "/projects/" + proj.ID + "/edit"} {
		runLang(t, p.app, "signed out GET "+path, langCall{
			method: http.MethodGet, url: path, status: http.StatusSeeOther,
			check: func(t testing.TB, res *http.Response, _ string) {
				if loc := res.Header.Get("Location"); !strings.HasPrefix(loc, "/login") {
					t.Errorf("Location = %q, want /login", loc)
				}
			},
		})
	}

	if got, ok := p.byID(proj.ID); !ok || got.Name != "Guarded" || got.Status != ledger.ProjectStatusOpen {
		t.Errorf("refused request mutated project: %+v, ok=%v", got, ok)
	}
	all, _ := p.svc.ListProjects(t.Context(), p.acc)
	for _, x := range all {
		if x.Name == "Evil" {
			t.Error("refused request created Evil project")
		}
	}
}

func TestTamilProjectsPageHasNoMissingKeys(t *testing.T) {
	p := newProjEnv(t)
	proj := p.createProject(ledger.ProjectInput{Name: "வீடு புதுப்பித்தல்", Budget: "50000"})
	used := p.createProject(ledger.ProjectInput{Name: "பயணம்", Budget: "10000"})
	p.addExpense("12000", used.ID)

	for _, call := range []struct {
		method, path string
		form         url.Values
		htmx         bool
		status       int
		full         bool
	}{
		{http.MethodGet, "/projects", nil, false, 200, true},
		{http.MethodGet, "/projects/" + proj.ID + "/edit", nil, true, 200, false},
		{http.MethodPost, "/projects", url.Values{"name": {""}}, true, 422, false},
		{http.MethodPost, "/projects", url.Values{"name": {"புதிய திட்டம்"}, "budget": {"1000"}}, true, 200, false},
		{http.MethodPost, "/projects/" + proj.ID, url.Values{"name": {"புதிய திட்டம்"}}, true, 422, false},
		{http.MethodPost, "/projects/" + proj.ID + "/close", nil, true, 200, false},
		{http.MethodPost, "/projects/" + proj.ID + "/reopen", nil, true, 200, false},
		{http.MethodPost, "/projects/" + used.ID + "/delete", nil, true, 422, false},
		{http.MethodPost, "/projects/" + proj.ID + "/delete", nil, true, 200, false},
		{http.MethodGet, "/projects/nope/edit", nil, true, 404, false},
	} {
		p.call("ta", call.method, call.path, call.form, call.htmx, call.status, func(t testing.TB, _ *http.Response, body string) {
			assertLocalized(t, enKeys(t), body, call.full)
		})
	}
	if out := p.logs.String(); strings.Contains(out, "missing i18n key") || strings.Contains(out, "odd number") || strings.Contains(out, `"level":"WARN"`) || strings.Contains(out, `"level":"ERROR"`) {
		t.Errorf("warnings or errors logged:\n%s", out)
	}
}

func formatDateLongTest(tr *i18n.Translator, dateStr string) string {
	return formatDateShort(tr, dateStr) + " " + dateStr[:4]
}
