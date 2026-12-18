package ui_test

import (
	"net/http"
	"regexp"
	"strings"
	"testing"

	"github.com/vteial/nidhi-seermai/internal/bills"
	"github.com/vteial/nidhi-seermai/internal/ledger"
)

var headingRE = regexp.MustCompile(`<h[1-6][\s>]`)

// pageHeaderHTML returns the page header block (up to the first card or id-bearing block), or "".
func pageHeaderHTML(body string) string {
	i := strings.Index(body, `<div class="page-header">`)
	if i < 0 {
		return ""
	}
	rest := body[i+len(`<div class="page-header">`):]
	end := len(rest)
	for _, m := range []string{"<article", `<div id="`, "</section>"} {
		if k := strings.Index(rest, m); k >= 0 && k < end {
			end = k
		}
	}
	return rest[:end]
}

func mainBody(body string) string {
	return body[strings.Index(body, "<main"):strings.Index(body, "</main>")]
}

func TestPagePatternHeaderAndCards(t *testing.T) {
	b := newBillEnv(t, defaultBillNow(t))
	bill := b.createBill(bills.Input{Name: "Rent", Amount: "12000", Cycle: bills.CycleMonthly, DueDate: "2026-12-09"})
	usr, err := b.app.FindAuthRecordByEmail("users", testConfig().UserEmail)
	if err != nil {
		t.Fatal(err)
	}
	entry, err := b.lsvc.Create(t.Context(), b.acc, usr.Id, ledger.Input{Amount: "250", CategoryID: b.catID, OccurredOn: "2026-12-04", Note: "lunch"})
	if err != nil {
		t.Fatal(err)
	}
	proj, err := b.lsvc.CreateProject(t.Context(), b.acc, ledger.ProjectInput{Name: "Home Reno", Budget: "5000"})
	if err != nil {
		t.Fatal(err)
	}
	for _, lang := range []string{"en", "ta"} {
		tr := b.tr(lang)
		for _, c := range []struct {
			name, path string
			status     int
			descKey    string   // "" when the page has no description in its header
			header     bool     // a .page-header is rendered
			minCards   int      // at least this many <article> cards in <main>
			ids        []string // ids htmx or tests rely on, unchanged
		}{
			{"add", "/add", 200, "add.flow_hint", true, 3, []string{`id="expense-form-wrap"`, `id="recent-list"`, `id="add-status"`}},
			{"dashboard", "/", 200, "", false, 3, []string{`id="dashboard-due-heading"`, `id="dashboard-month-heading"`, `id="dashboard-recent-heading"`}},
			{"bills", "/bills", 200, "bills.hint", true, 2, []string{`id="bills-body"`, `id="bills-status"`, `id="bills-cashflow"`}},
			{"pay", "/bills/" + bill.ID + "/pay", 200, "bills.pay_hint", true, 1, []string{`id="bills-status"`}},
			{"bill detail", "/bills/" + bill.ID, 200, "", true, 2, []string{`id="bill-detail-body"`, `id="bill-detail-status"`}},
			{"categories", "/categories", 200, "categories.hint", true, 2, []string{`id="categories-list"`, `id="categories-status"`, `id="category-add-form"`}},
			{"tags", "/tags", 200, "tags.hint", true, 2, []string{`id="tags-list"`, `id="tags-status"`}},
			{"projects", "/projects", 200, "projects.hint", true, 2, []string{`id="projects-list"`, `id="projects-status"`, `id="project-add-form"`}},
			{"project detail", "/projects/" + proj.ID, 200, "", true, 2, []string{`id="project-detail-body"`, `id="project-detail-status"`, `id="project-detail-badge"`, `id="project-detail-actions"`}},
			{"trash", "/trash", 200, "trash.retention_note", true, 1, []string{`id="trash-rows"`, `id="trash-status"`}},
			{"data", "/data", 200, "", false, 2, nil},
			{"settings", "/settings", 200, "", false, 2, nil},
			{"summary", "/summary?month=2026-12", 200, "", false, 3, nil},
			{"edit", "/expenses/" + entry.ID + "/edit", 200, "", false, 1, []string{`id="expense-row-` + entry.ID + `"`}},
		} {
			b.call(lang, http.MethodGet, c.path, nil, false, c.status, func(t testing.TB, _ *http.Response, body string) {
				m := mainBody(body)
				if n := strings.Count(m, `<section class="page">`); n != 1 {
					t.Errorf("%s: page sections = %d, want 1", c.name, n)
				}
				if n := strings.Count(m, "<article"); n < c.minCards {
					t.Errorf("%s: cards = %d, want at least %d", c.name, n, c.minCards)
				}
				if n := strings.Count(body, "<h1"); n != 1 {
					t.Errorf("%s: h1 count = %d, want 1", c.name, n)
				}
				mustNotContain(t, m, "<h1")
				for _, id := range c.ids {
					mustContain(t, body, id)
				}
				hdr := pageHeaderHTML(m)
				if got := hdr != ""; got != c.header {
					t.Fatalf("%s: page header present = %v, want %v", c.name, got, c.header)
				}
				if hdr == "" {
					return
				}
				if headingRE.MatchString(hdr) {
					t.Errorf("%s: heading element inside the page header: %s", c.name, hdr)
				}
				if c.descKey != "" {
					mustContain(t, hdr, `<p class="page-desc muted">`+esc(tr.T(c.descKey))+`</p>`)
				}
			})
		}
	}
}

func TestPagePatternSpecifics(t *testing.T) {
	b := newBillEnv(t, defaultBillNow(t))
	bill := b.createBill(bills.Input{Name: "Rent", Amount: "12000", Cycle: bills.CycleMonthly, DueDate: "2026-12-09"})
	proj, err := b.lsvc.CreateProject(t.Context(), b.acc, ledger.ProjectInput{Name: "Kitchen", Budget: "5000"})
	if err != nil {
		t.Fatal(err)
	}
	tr := b.tr("en")
	// Add: the expense form card is the htmx target wrapper.
	b.call("en", http.MethodGet, "/add", nil, false, 200, func(t testing.TB, _ *http.Response, body string) {
		mustContain(t, body, `<article id="expense-form-wrap">`, `hx-target="#expense-form-wrap"`, `<article class="recent-section">`)
	})
	// Dashboard: four cards (the fixture has an open project, NS-065) and no page header.
	b.call("en", http.MethodGet, "/", nil, false, 200, func(t testing.TB, _ *http.Response, body string) {
		mustNotContain(t, body, "page-header")
		ids, _ := dashCards(body)
		if len(ids) != 4 {
			t.Errorf("dashboard cards = %v", ids)
		}
	})
	// Bills: a bill section is a card.
	b.call("en", http.MethodGet, "/bills", nil, false, 200, func(t testing.TB, _ *http.Response, body string) {
		mustContain(t, body, `<article class="bills-section" data-bill-section=`, `hx-target="#bills-body"`)
		mustNotContain(t, body, "<section class=\"bills-section\"")
	})
	// Bill detail: the back link and status badge share the first line of the page header; summary and history are cards.
	b.call("en", http.MethodGet, "/bills/"+bill.ID, nil, false, 200, func(t testing.TB, _ *http.Response, body string) {
		hdr := pageHeaderHTML(mainBody(body))
		backLink := `<a href="/bills">` + esc(tr.T("bills.back")) + `</a>`
		badge := `<span class="bill-badge bill-badge-overdue">` + esc(tr.T("bills.status_overdue")) + `</span>`
		mustContain(t, hdr, backLink, badge)
		if strings.Index(hdr, backLink) >= strings.Index(hdr, badge) {
			t.Errorf("back link must come before badge in bill detail header: %s", hdr)
		}
		mustContain(t, body, `<article class="bill-detail-card">`, `<article class="bill-history-section">`)
		mustNotContain(t, body, "bill-detail-header")
	})
	// Project detail: back link, badge and Edit/Close/Delete sit in the page header; overview and latest entries are cards.
	b.call("en", http.MethodGet, "/projects/"+proj.ID, nil, false, 200, func(t testing.TB, _ *http.Response, body string) {
		hdr := pageHeaderHTML(mainBody(body))
		mustContain(t, hdr, `<a href="/projects">`+esc(tr.T("projects.back"))+`</a>`, esc(tr.T("projects.edit")), esc(tr.T("projects.close")), esc(tr.T("projects.delete")))
		mustContain(t, body, `<article class="project-detail-overview">`, `<article class="project-detail-entries">`)
	})
	// Summary (NS-098): no page header; the form card (with stepper and period dropdown) sits above Applied filter and the cards.
	b.call("en", http.MethodGet, "/summary?month=2026-12", nil, false, 200, func(t testing.TB, _ *http.Response, body string) {
		m := mainBody(body)
		mustNotContain(t, m, "page-header", "page-actions")
		mustContain(t, m, `<article class="summary-form-card">`, `class="month-stepper"`, `class="summary-applied"`, `<article class="summary-total">`, `<article class="summary-empty">`)
		formIdx := strings.Index(m, `<article class="summary-form-card">`)
		appliedIdx := strings.Index(m, `class="summary-applied"`)
		totalIdx := strings.Index(m, `<article class="summary-total">`)
		if !(formIdx < appliedIdx && appliedIdx < totalIdx) {
			t.Errorf("expected form card (%d) < applied filter (%d) < total (%d)", formIdx, appliedIdx, totalIdx)
		}
	})
	// Data keeps its cards and has no page header.
	b.call("en", http.MethodGet, "/data", nil, false, 200, func(t testing.TB, _ *http.Response, body string) {
		mustContain(t, body, `<section class="page">`, `action="/import"`)
		mustNotContain(t, body, "page-header")
	})
	// Ledger (NS-082): no page header; Export CSV sits in the result header; the range bar is a card.
	b.call("en", http.MethodGet, "/ledger", nil, false, 200, func(t testing.TB, _ *http.Response, body string) {
		m := mainBody(body)
		mustContain(t, m, `<section class="page">`, `<article class="ledger-bar">`, "Export CSV")
		mustNotContain(t, m, "page-header", "page-actions")
	})
}
