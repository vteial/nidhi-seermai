package ui_test

import (
	"net/http"
	"strings"
	"testing"

	"github.com/vteial/nidhi-seermai/internal/ledger"
	"github.com/vteial/nidhi-seermai/internal/money"
)

// dashProject creates a project in the test account with a budget (rupees, ""
// for none) and, when amount is not empty, one expense of that many rupees.
func (b *billEnv) dashProject(name, budget, amount, day string) ledger.Project {
	b.t.Helper()
	p, err := b.lsvc.CreateProject(b.t.Context(), b.acc, ledger.ProjectInput{Name: name, Budget: budget})
	if err != nil {
		b.t.Fatalf("CreateProject(%q): %v", name, err)
	}
	if amount != "" {
		cats, err := b.lsvc.ListAllCategories(b.t.Context(), b.acc)
		if err != nil || len(cats) == 0 {
			b.t.Fatalf("categories: %v", err)
		}
		cats = cats[:1]
		if _, err := b.lsvc.Create(b.t.Context(), b.acc, b.userID(), ledger.Input{
			Amount: amount, CategoryID: cats[0].ID, OccurredOn: day, ProjectID: p.ID,
		}); err != nil {
			b.t.Fatalf("Create: %v", err)
		}
	}
	return p
}

// dashProjectsCard returns the Open projects card ("" when absent).
func dashProjectsCard(t testing.TB, body string) string {
	t.Helper()
	_, cards := dashCards(body)
	return cards["dashboard-projects-heading"]
}

func TestDashboardProjectsCardPositionAndLines(t *testing.T) {
	b := newBillEnv(t, defaultBillNow(t))
	over := b.dashProject("Over run", "100", "150.25", "2026-12-02")
	exact := b.dashProject("Exact", "500", "500", "2026-12-03")
	under := b.dashProject("Under", "1000", "250", "2026-12-04")
	nobud := b.dashProject("Loose", "", "70", "2026-12-05")
	for _, lang := range []string{"en", "ta"} {
		tr := b.tr(lang)
		b.call(lang, http.MethodGet, "/", nil, false, http.StatusOK, func(t testing.TB, _ *http.Response, body string) {
			ids, _ := dashCards(body)
			want := "dashboard-due-heading,dashboard-month-heading,dashboard-projects-heading,dashboard-recent-heading"
			if strings.Join(ids, ",") != want {
				t.Fatalf("%s: card order = %v", lang, ids)
			}
			card := dashProjectsCard(t, body)
			mustContain(t, card, `<h2 id="dashboard-projects-heading">`+esc(tr.T("dashboard.projects_heading"))+`</h2>`)
			lines := []struct {
				p    ledger.Project
				text string
			}{
				{over, tr.T("dashboard.projects_line_over", "name", "Over run", "amount", fmtMinorRaw(t, "50.25"))},
				{exact, tr.T("dashboard.projects_line", "name", "Exact", "spent", fmtMinorRaw(t, "500"), "budget", fmtMinorRaw(t, "500"))},
				{under, tr.T("dashboard.projects_line", "name", "Under", "spent", fmtMinorRaw(t, "250"), "budget", fmtMinorRaw(t, "1000"))},
			}
			last := -1
			for _, l := range lines {
				href := `href="/projects/` + l.p.ID + `"`
				mustContain(t, card, href, `<span class="summary-category-name">`+esc(l.text)+`</span>`)
				i := strings.Index(card, href)
				if i <= last {
					t.Errorf("%s: %s out of order", lang, l.p.Name)
				}
				last = i
			}
			// The project without a budget does not fit under the cap of 3.
			mustNotContain(t, card, "projects/"+nobud.ID, "aria-label=")
			if n := strings.Count(card, "<li>"); n != 3 {
				t.Errorf("%s: %d lines, want 3", lang, n)
			}
			mustContain(t, card, `<p class="link-row"><a href="/projects">`+esc(tr.T("dashboard.projects_view_all"))+`</a></p>`)
			if lang == "ta" {
				mustContain(t, card, "பட்ஜெட்டை விட", "-இல் ", "திறந்த திட்டங்கள்")
			} else {
				mustContain(t, card, " over budget", " of ", "Open projects", "View all projects")
			}
		})
	}
}

func TestDashboardProjectsNoBudgetLineAndNoExpenses(t *testing.T) {
	b := newBillEnv(t, defaultBillNow(t))
	nobud := b.dashProject("Mom's birthday", "", "1234.5", "2026-12-02")
	empty := b.dashProject("Fresh", "", "", "")
	emptyBud := b.dashProject("Fresh budgeted", "800", "", "")
	for _, lang := range []string{"en", "ta"} {
		tr := b.tr(lang)
		b.call(lang, http.MethodGet, "/", nil, false, http.StatusOK, func(t testing.TB, _ *http.Response, body string) {
			card := dashProjectsCard(t, body)
			for _, l := range []struct {
				p    ledger.Project
				text string
			}{
				{emptyBud, tr.T("dashboard.projects_line", "name", "Fresh budgeted", "spent", money.Format(0, money.List), "budget", fmtMinorRaw(t, "800"))},
				{nobud, tr.T("dashboard.projects_line_no_budget", "name", "Mom's birthday", "spent", fmtMinorRaw(t, "1234.5"))},
				{empty, tr.T("dashboard.projects_line_no_budget", "name", "Fresh", "spent", money.Format(0, money.List))},
			} {
				mustContain(t, card, `href="/projects/`+l.p.ID+`"`, `<span class="summary-category-name">`+esc(l.text)+`</span>`)
			}
		})
	}
	b.call("en", http.MethodGet, "/", nil, false, http.StatusOK, func(t testing.TB, _ *http.Response, body string) {
		card := dashProjectsCard(t, body)
		mustContain(t, card, "Fresh: ₹0 (No budget set)", "Fresh budgeted: ₹0 of ₹800")
		// Budgeted first, then latest expense, then none.
		i1, i2, i3 := strings.Index(card, "Fresh budgeted:"), strings.Index(card, "Mom&#39;s birthday:"), strings.Index(card, "Fresh: ")
		if !(i1 >= 0 && i1 < i2 && i2 < i3) {
			t.Errorf("order %d %d %d in %s", i1, i2, i3, card)
		}
	})
}

func TestDashboardProjectsCapAndClosed(t *testing.T) {
	b := newBillEnv(t, defaultBillNow(t))
	b.dashProject("P1", "100", "10", "2026-12-01")
	b.dashProject("P2", "100", "40", "2026-12-01")
	b.dashProject("P3", "100", "30", "2026-12-01")
	b.dashProject("P4", "100", "20", "2026-12-01")
	closed := b.dashProject("Closed top", "100", "99", "2026-12-01")
	b.closeProject(closed.ID)
	b.call("en", http.MethodGet, "/", nil, false, http.StatusOK, func(t testing.TB, _ *http.Response, body string) {
		card := dashProjectsCard(t, body)
		if n := strings.Count(card, "<li>"); n != 3 {
			t.Fatalf("%d lines, want 3", n)
		}
		i2, i3, i4 := strings.Index(card, "P2:"), strings.Index(card, "P3:"), strings.Index(card, "P4:")
		if !(i2 >= 0 && i2 < i3 && i3 < i4) {
			t.Errorf("order wrong: %s", card)
		}
		mustNotContain(t, card, "P1:", "Closed top", "projects/"+closed.ID)
	})
}

func TestDashboardProjectsCardAbsent(t *testing.T) {
	t.Run("no projects", func(t *testing.T) {
		b := newBillEnv(t, defaultBillNow(t))
		b.call("en", http.MethodGet, "/", nil, false, http.StatusOK, func(t testing.TB, _ *http.Response, body string) {
			mustNotContain(t, body, "dashboard-projects-heading", "Open projects", "View all projects")
		})
	})
	t.Run("only closed", func(t *testing.T) {
		b := newBillEnv(t, defaultBillNow(t))
		p := b.dashProject("Wrapped trip", "100", "10", "2026-12-01")
		b.closeProject(p.ID)
		b.call("en", http.MethodGet, "/", nil, false, http.StatusOK, func(t testing.TB, _ *http.Response, body string) {
			mustNotContain(t, body, "dashboard-projects-heading", "Open projects", `href="/projects/`+p.ID+`"`)
		})
	})
	t.Run("other account only", func(t *testing.T) {
		b := newBillEnv(t, defaultBillNow(t))
		other := createOtherAccount(t, b)
		if _, err := b.lsvc.CreateProject(t.Context(), other, ledger.ProjectInput{Name: "Strangers", Budget: "100"}); err != nil {
			t.Fatal(err)
		}
		b.dashProject("Mine", "", "5", "2026-12-01")
		b.call("en", http.MethodGet, "/", nil, false, http.StatusOK, func(t testing.TB, _ *http.Response, body string) {
			mustContain(t, dashProjectsCard(t, body), "Mine: ")
			mustNotContain(t, body, "Strangers")
		})
	})
}

func TestDashboardProjectsEscapesName(t *testing.T) {
	b := newBillEnv(t, defaultBillNow(t))
	b.dashProject("R<b>&D>x", "100", "150", "2026-12-01")
	b.call("en", http.MethodGet, "/", nil, false, http.StatusOK, func(t testing.TB, _ *http.Response, body string) {
		card := dashProjectsCard(t, body)
		mustContain(t, card, "R&lt;b&gt;&amp;D&gt;x: "+fmtMinor(5000)+" over budget")
		mustNotContain(t, card, "R<b>", "D>x")
	})
}

func TestDashboardProjectsStringsEnglishAndTamil(t *testing.T) {
	b := newBillEnv(t, defaultBillNow(t))
	want := map[string]map[string]string{
		"en": {
			"dashboard.projects_heading":        "Open projects",
			"dashboard.projects_view_all":       "View all projects",
			"dashboard.projects_line":           "A: 1 of 2",
			"dashboard.projects_line_over":      "A: 1 over budget",
			"dashboard.projects_line_no_budget": "A: 1 (No budget set)",
		},
		"ta": {
			"dashboard.projects_heading":        "திறந்த திட்டங்கள்",
			"dashboard.projects_view_all":       "அனைத்துத் திட்டங்களையும் பார்",
			"dashboard.projects_line":           "A: 2-இல் 1",
			"dashboard.projects_line_over":      "A: பட்ஜெட்டை விட 1 அதிகம்",
			"dashboard.projects_line_no_budget": "A: 1 (பட்ஜெட் அமைக்கப்படவில்லை)",
		},
	}
	for lang, keys := range want {
		tr := b.tr(lang)
		for key, text := range keys {
			got := tr.T(key, "name", "A", "spent", "1", "budget", "2", "amount", "1")
			if got != text {
				t.Errorf("%s %s = %q, want %q", lang, key, got, text)
			}
		}
	}
}

func fmtMinorRaw(t testing.TB, rupees string) string {
	return money.Format(minor(t, rupees), money.List)
}
