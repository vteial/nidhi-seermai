package ui_test

import (
	"net/http"
	"regexp"
	"strconv"
	"strings"
	"testing"

	"github.com/vteial/nidhi-seermai/internal/ledger"
	"github.com/vteial/nidhi-seermai/internal/money"
)

var budgetBarRE = regexp.MustCompile(`<progress class="budget-progress[^"]*" value="(\d+)" max="(\d+)" aria-label="([^"]*)"></progress>`)

// budgetCat creates an active category with a budget (rupees, "" for none) and
// one expense of amount rupees on day of the given month.
func (b *billEnv) budgetCat(name, budget, month, day, amount string) ledger.Category {
	b.t.Helper()
	c, err := b.lsvc.CreateCategoryWithBudget(b.t.Context(), b.acc, name, budget)
	if err != nil {
		b.t.Fatalf("CreateCategoryWithBudget(%q): %v", name, err)
	}
	if amount != "" {
		b.addEntry(c.ID, amount, month+"-"+day, "")
	}
	return c
}

// summaryRowLI returns the <li> of the by-category list that holds category id.
func summaryRowLI(t testing.TB, body, id string) string {
	t.Helper()
	i := strings.Index(body, "category="+id+`"`)
	if i < 0 {
		return ""
	}
	start := strings.LastIndex(body[:i], "<li>")
	end := strings.Index(body[i:], "</li>")
	if start < 0 || end < 0 {
		t.Fatalf("malformed <li> for %s", id)
	}
	return body[start : i+end]
}

func minor(t testing.TB, raw string) int64 {
	t.Helper()
	v, err := money.Parse(raw)
	if err != nil {
		t.Fatal(err)
	}
	return v
}

func fmtMinor(v int64) string { return esc(money.Format(v, money.List)) }

func TestSummaryBudgetLines(t *testing.T) {
	b := newBillEnv(t, defaultBillNow(t))
	month := "2026-12"
	under := b.budgetCat("Under", "1000", month, "03", "400.50")
	exact := b.budgetCat("Exact", "500", month, "04", "500")
	over := b.budgetCat("Over", "300", month, "05", "450.25")
	plain := b.budgetCat("Plain", "", month, "06", "70")
	old := b.budgetCat("Old", "200", month, "07", "50")
	if _, err := b.lsvc.ArchiveCategory(t.Context(), b.acc, old.ID); err != nil {
		t.Fatal(err)
	}
	idle := b.budgetCat("Idle", "900", month, "", "")

	for _, lang := range []string{"en", "ta"} {
		tr := b.tr(lang)
		b.call(lang, http.MethodGet, "/summary", nil, false, http.StatusOK, func(t testing.TB, _ *http.Response, body string) {
			check := func(c ledger.Category, spent, budget int64, wantOver bool, status string) {
				t.Helper()
				li := summaryRowLI(t, body, c.ID)
				if li == "" {
					t.Fatalf("%s: no row for %s", lang, c.Name)
				}
				// The row link, amount, share bar and percent are unchanged, and hold no budget markup.
				a := li[:strings.Index(li, "</a>")]
				mustContain(t, a, `<a class="summary-category-row"`, `class="summary-progress"`, `aria-hidden="true"`,
					`<span class="amount">`+fmtMinor(spent)+`</span>`, `summary-percent`)
				mustNotContain(t, a, "budget")
				// The budget block sits after the link, inside the same li.
				rest := li[strings.Index(li, "</a>"):]
				text := esc(tr.T("summary.budget_text", "spent", money.Format(spent, money.List), "budget", money.Format(budget, money.List)))
				mustContain(t, rest, `<div class="summary-budget">`, `<span>`+text+`</span> · `, esc(status))
				if wantOver != strings.Contains(rest, "summary-budget-over") || wantOver != strings.Contains(rest, "budget-progress-over") {
					t.Errorf("%s %s: over styling = %v, want %v", lang, c.Name, !wantOver, wantOver)
				}
				m := budgetBarRE.FindStringSubmatch(rest)
				if m == nil {
					t.Fatalf("%s %s: no budget bar in %s", lang, c.Name, rest)
				}
				wantVal := spent
				if wantVal > budget {
					wantVal = budget
				}
				if m[1] != itoa(wantVal) || m[2] != itoa(budget) {
					t.Errorf("%s %s: bar value/max = %s/%s, want %d/%d", lang, c.Name, m[1], m[2], wantVal, budget)
				}
				wantAria := esc(tr.T("summary.budget_aria", "category", c.Name, "spent", money.Format(spent, money.List), "budget", money.Format(budget, money.List)))
				if m[3] != wantAria {
					t.Errorf("%s %s: aria-label = %q, want %q", lang, c.Name, m[3], wantAria)
				}
			}
			check(under, minor(t, "400.50"), minor(t, "1000"), false,
				tr.T("summary.budget_left", "amount", money.Format(minor(t, "599.50"), money.List)))
			check(exact, minor(t, "500"), minor(t, "500"), false,
				tr.T("summary.budget_left", "amount", money.Format(0, money.List)))
			check(over, minor(t, "450.25"), minor(t, "300"), true,
				tr.T("summary.budget_over", "amount", money.Format(minor(t, "150.25"), money.List)))

			if lang == "en" {
				mustContain(t, summaryRowLI(t, body, exact.ID), fmtMinor(0)+" left")
			}
			if li := summaryRowLI(t, body, plain.ID); li == "" || strings.Contains(li, "summary-budget") {
				t.Errorf("%s: plain category row = %q, want a row with no budget block", lang, li)
			}
			if li := summaryRowLI(t, body, old.ID); li == "" || strings.Contains(li, "summary-budget") {
				t.Errorf("%s: archived category row = %q, want a row with no budget block", lang, li)
			}
			if summaryRowLI(t, body, idle.ID) != "" {
				t.Errorf("%s: budgeted category with no spending has a row", lang)
			}
			if n := len(budgetBarRE.FindAllString(body, -1)); n != 3 {
				t.Errorf("%s: %d budget bars, want 3", lang, n)
			}
		})
	}
}

func itoa(v int64) string { return strconv.FormatInt(v, 10) }

func TestSummaryBudgetStepperUsesCurrentBudgetForPastMonth(t *testing.T) {
	b := newBillEnv(t, defaultBillNow(t))
	food := b.budgetCat("Stepper cat", "1000", "2026-12", "03", "100")
	b.addEntry(food.ID, "1200", "2026-11-15", "")
	b.call("en", http.MethodGet, "/summary?month=2026-11", nil, false, http.StatusOK, func(t testing.TB, _ *http.Response, body string) {
		li := summaryRowLI(t, body, food.ID)
		mustContain(t, li, fmtMinor(120000)+" of "+fmtMinor(100000), fmtMinor(20000)+" over budget")
		m := budgetBarRE.FindStringSubmatch(li)
		if m == nil || m[1] != "100000" || m[2] != "100000" {
			t.Errorf("bar = %v, want full 100000/100000", m)
		}
	})
	b.call("en", http.MethodGet, "/summary", nil, false, http.StatusOK, func(t testing.TB, _ *http.Response, body string) {
		mustContain(t, summaryRowLI(t, body, food.ID), fmtMinor(10000)+" of "+fmtMinor(100000), fmtMinor(90000)+" left")
	})
}

func TestSummaryBudgetEscapesCategoryName(t *testing.T) {
	b := newBillEnv(t, defaultBillNow(t))
	c := b.budgetCat("R<b>&D", "100", "2026-12", "03", "10")
	b.call("en", http.MethodGet, "/summary", nil, false, http.StatusOK, func(t testing.TB, _ *http.Response, body string) {
		li := summaryRowLI(t, body, c.ID)
		mustContain(t, li, `aria-label="R&lt;b&gt;&amp;D: `)
		mustNotContain(t, li, "R<b>")
	})
}

// dashBudget returns the Near or over budget part of the This month card ("" when absent).
func dashBudget(t testing.TB, body string) string {
	t.Helper()
	_, cards := dashCards(body)
	card := cards["dashboard-month-heading"]
	i := strings.Index(card, `dashboard-budget-lines`)
	if i < 0 {
		return ""
	}
	return card[strings.LastIndex(card[:i], "<h3") : i+strings.Index(card[i:], "</ul>")]
}

func TestDashboardBudgetBlockLinesAndOrder(t *testing.T) {
	b := newBillEnv(t, defaultBillNow(t))
	month := "2026-12"
	eighty := b.budgetCat("Eighty", "1000", month, "02", "800")     // exactly 80%: shown
	seventy9 := b.budgetCat("Seventy9", "1000", month, "02", "790") // 79%: hidden
	b.budgetCat("Calm", "1000", month, "02", "100")
	full := b.budgetCat("Full", "500", month, "02", "500") // exactly 100%
	over := b.budgetCat("Over", "300", month, "03", "450.25")
	for _, lang := range []string{"en", "ta"} {
		tr := b.tr(lang)
		b.call(lang, http.MethodGet, "/", nil, false, http.StatusOK, func(t testing.TB, _ *http.Response, body string) {
			blk := dashBudget(t, body)
			if blk == "" {
				t.Fatalf("%s: no budget block", lang)
			}
			mustContain(t, blk, `<h3 class="dashboard-subheading">`+esc(tr.T("dashboard.budget_heading"))+`</h3>`)
			mustNotContain(t, blk, "category="+seventy9.ID, "Calm")
			lines := []struct {
				c    ledger.Category
				text string
			}{
				{over, tr.T("dashboard.budget_line_over", "category", "Over", "amount", money.Format(minor(t, "150.25"), money.List))},
				{full, tr.T("dashboard.budget_line", "category", "Full", "spent", money.Format(minor(t, "500"), money.List), "budget", money.Format(minor(t, "500"), money.List))},
				{eighty, tr.T("dashboard.budget_line", "category", "Eighty", "spent", money.Format(minor(t, "800"), money.List), "budget", money.Format(minor(t, "1000"), money.List))},
			}
			last := -1
			for _, l := range lines {
				href := `href="/ledger?month=` + month + `&amp;category=` + l.c.ID + `"`
				aria := `aria-label="` + esc(tr.T("dashboard.budget_link_aria", "category", l.c.Name)) + `"`
				mustContain(t, blk, href, aria, `<span class="summary-category-name">`+esc(l.text)+`</span>`)
				i := strings.Index(blk, href)
				if i <= last {
					t.Errorf("%s: %s out of order", lang, l.c.Name)
				}
				last = i
			}
			if n := strings.Count(blk, "<li>"); n != 3 {
				t.Errorf("%s: %d lines, want 3", lang, n)
			}
			// The block sits under Top categories and above the full month link.
			_, cards := dashCards(body)
			card := cards["dashboard-month-heading"]
			iTop := strings.Index(card, esc(tr.T("dashboard.month_top")))
			iBlk := strings.Index(card, esc(tr.T("dashboard.budget_heading")))
			iLink := strings.Index(card, `href="/summary"`)
			if !(iTop >= 0 && iTop < iBlk && iBlk < iLink) {
				t.Errorf("%s: order top %d block %d link %d", lang, iTop, iBlk, iLink)
			}
		})
	}
}

func TestDashboardBudgetBlockCapsAtThree(t *testing.T) {
	b := newBillEnv(t, defaultBillNow(t))
	for i, amt := range []string{"90", "95", "100", "85", "99"} {
		b.budgetCat("Cat"+string(rune('A'+i)), "100", "2026-12", "02", amt)
	}
	b.call("en", http.MethodGet, "/", nil, false, http.StatusOK, func(t testing.TB, _ *http.Response, body string) {
		blk := dashBudget(t, body)
		if n := strings.Count(blk, "<li>"); n != 3 {
			t.Fatalf("%d lines, want 3", n)
		}
		// Most used first: 100, 99, 95.
		iC, iE, iB := strings.Index(blk, "CatC:"), strings.Index(blk, "CatE:"), strings.Index(blk, "CatB:")
		if !(iC >= 0 && iC < iE && iE < iB) || strings.Contains(blk, "CatA:") || strings.Contains(blk, "CatD:") {
			t.Errorf("wrong lines or order: %s", blk)
		}
	})
}

func TestDashboardBudgetBlockAbsentCases(t *testing.T) {
	t.Run("no budgets", func(t *testing.T) {
		b := newBillEnv(t, defaultBillNow(t))
		b.budgetCat("Plain", "", "2026-12", "02", "500")
		b.call("en", http.MethodGet, "/", nil, false, http.StatusOK, func(t testing.TB, _ *http.Response, body string) {
			if blk := dashBudget(t, body); blk != "" {
				t.Errorf("block present: %s", blk)
			}
			mustNotContain(t, body, "Near or over budget")
		})
	})
	t.Run("nothing near", func(t *testing.T) {
		b := newBillEnv(t, defaultBillNow(t))
		b.budgetCat("Calm", "1000", "2026-12", "02", "100")
		b.call("en", http.MethodGet, "/", nil, false, http.StatusOK, func(t testing.TB, _ *http.Response, body string) {
			mustNotContain(t, body, "Near or over budget")
		})
	})
	t.Run("no month data", func(t *testing.T) {
		b := newBillEnv(t, defaultBillNow(t))
		b.budgetCat("Idle", "100", "2026-12", "", "")
		b.budgetCat("LastMonth", "100", "2026-11", "02", "500") // spent in another month only
		b.call("en", http.MethodGet, "/", nil, false, http.StatusOK, func(t testing.TB, _ *http.Response, body string) {
			mustNotContain(t, body, "Near or over budget")
		})
	})
	t.Run("archived", func(t *testing.T) {
		b := newBillEnv(t, defaultBillNow(t))
		old := b.budgetCat("Old", "100", "2026-12", "02", "500")
		b.budgetCat("Calm", "1000", "2026-12", "02", "100")
		if _, err := b.lsvc.ArchiveCategory(t.Context(), b.acc, old.ID); err != nil {
			t.Fatal(err)
		}
		b.call("en", http.MethodGet, "/", nil, false, http.StatusOK, func(t testing.TB, _ *http.Response, body string) {
			mustNotContain(t, body, "Near or over budget")
		})
	})
	t.Run("other account", func(t *testing.T) {
		b := newBillEnv(t, defaultBillNow(t))
		other := createOtherAccount(t, b)
		oc, err := b.lsvc.CreateCategoryWithBudget(t.Context(), other, "Strangers", "100")
		if err != nil {
			t.Fatal(err)
		}
		if _, err := b.lsvc.Create(t.Context(), other, b.userID(), ledger.Input{Amount: "500", CategoryID: oc.ID, OccurredOn: "2026-12-02"}); err != nil {
			t.Fatal(err)
		}
		b.budgetCat("Mine", "", "2026-12", "02", "10")
		b.call("en", http.MethodGet, "/", nil, false, http.StatusOK, func(t testing.TB, _ *http.Response, body string) {
			mustNotContain(t, body, "Near or over budget", "Strangers")
		})
		b.call("en", http.MethodGet, "/summary", nil, false, http.StatusOK, func(t testing.TB, _ *http.Response, body string) {
			mustNotContain(t, body, "Strangers", "summary-budget")
		})
	})
}

func TestDashboardBudgetEscapesCategoryName(t *testing.T) {
	b := newBillEnv(t, defaultBillNow(t))
	b.budgetCat("R<b>&D", "100", "2026-12", "02", "150")
	b.call("en", http.MethodGet, "/", nil, false, http.StatusOK, func(t testing.TB, _ *http.Response, body string) {
		blk := dashBudget(t, body)
		mustContain(t, blk, "R&lt;b&gt;&amp;D: "+fmtMinor(5000)+" over budget", `aria-label="View R&lt;b&gt;&amp;D expenses`)
		mustNotContain(t, blk, "R<b>")
	})
}
