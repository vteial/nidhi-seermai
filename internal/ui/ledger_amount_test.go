package ui_test

import (
	"encoding/csv"
	"html"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"testing"

	"github.com/vteial/nidhi-seermai/internal/ledger"
	"github.com/vteial/nidhi-seermai/internal/money"
)

// Amounts in rupees, each used once as the note "n<amount>" in December 2026.
var amountSeed = []string{"50", "99.99", "100", "500", "1,250", "5000", "5000.01"}

const amountMonthQS = "from=2026-12-01&to=2026-12-31"

func (c *catEnv) seedAmounts() map[string]ledger.Entry {
	c.t.Helper()
	food := getSeededCategoryID(c.t, c.app, c.acc, "Food & Dining")
	out := map[string]ledger.Entry{}
	for i, a := range amountSeed {
		e, err := c.svc.Create(c.t.Context(), c.acc, c.user, ledger.Input{
			Amount: a, CategoryID: food, OccurredOn: "2026-12-" + []string{"01", "02", "03", "04", "05", "06", "07"}[i], Note: "n" + a,
		})
		if err != nil {
			c.t.Fatal(err)
		}
		out[a] = e
	}
	return out
}

func (c *catEnv) callHX(lang, method, path, currentURL string, status int, check func(t testing.TB, res *http.Response, body string)) {
	c.t.Helper()
	runLang(c.t, c.app, lang+" "+method+" "+path, langCall{
		method: method, url: path, status: status, cookie: c.cookie(lang),
		headers: map[string]string{"HX-Request": "true", "HX-Current-URL": currentURL},
		check:   check,
	})
}

func rupees(minor int64) string { return money.Format(minor, money.List) }

var amountChipRe = regexp.MustCompile(`<li class="filter-chip"><span>([^<]*)</span><a href="([^"]*)" aria-label="([^"]*)">`)

func chipsOf(body string) (labels, hrefs []string) {
	for _, m := range amountChipRe.FindAllStringSubmatch(body, -1) {
		labels = append(labels, html.UnescapeString(m[1]))
		hrefs = append(hrefs, html.UnescapeString(m[2]))
	}
	return labels, hrefs
}

func notesIn(body string) map[string]bool {
	got := map[string]bool{}
	for _, a := range amountSeed {
		if strings.Contains(body, ">n"+a+"<") || strings.Contains(body, "n"+a+"</") {
			got[a] = true
		}
	}
	return got
}

func wantNotes(t testing.TB, body string, want ...string) {
	t.Helper()
	got := notesIn(body)
	w := map[string]bool{}
	for _, a := range want {
		w[a] = true
	}
	for _, a := range amountSeed {
		if got[a] != w[a] {
			t.Errorf("row n%s present=%v, want %v", a, got[a], w[a])
		}
	}
}

func TestLedgerAmountFilterRowsFieldsAndChips(t *testing.T) {
	c := newCatEnv(t)
	c.seedAmounts()
	cases := []struct {
		name, qs string
		rows     []string
		chipKey  string // "min", "max" or "range"
		total    int64
	}{
		{"min only", "min=500", []string{"500", "1,250", "5000", "5000.01"}, "min", 50000 + 125000 + 500000 + 500001},
		{"max only", "max=100", []string{"50", "99.99", "100"}, "max", 5000 + 9999 + 10000},
		{"both", "min=500&max=5000", []string{"500", "1,250", "5000"}, "range", 50000 + 125000 + 500000},
		{"equal bounds", "min=100&max=100", []string{"100"}, "range", 10000},
		{"typed with k and commas", "min=1.2k&max=5,000", []string{"1,250", "5000"}, "range", 125000 + 500000},
	}
	for _, lang := range []string{"en", "ta"} {
		tr := c.tr(lang)
		for _, tc := range cases {
			c.call(lang, http.MethodGet, "/ledger?"+amountMonthQS+"&"+tc.qs, nil, false, http.StatusOK, func(t testing.TB, _ *http.Response, body string) {
				t.Helper()
				wantNotes(t, body, tc.rows...)
				// D3: two text fields with a decimal keypad, labels, open details, one counted filter.
				mustContain(t, body,
					`<label for="filter-min">`+esc(tr.T("ledger.filter_amount_min"))+`</label>`,
					`<label for="filter-max">`+esc(tr.T("ledger.filter_amount_max"))+`</label>`,
					`name="min"`, `name="max"`, `inputmode="decimal"`,
					`<details class="more-filters" open>`,
					esc(tr.T("ledger.more_filters_count", "count", 1)),
					esc(tr.T("ledger.total_this_filter", "amount", rupees(tc.total))),
				)
				mustNotContain(t, body, `aria-invalid`)
				// D4: one chip, with the right wording; the header carries the same text.
				var want string
				switch tc.chipKey {
				case "min":
					want = tr.T("ledger.amount_chip_min", "amount", rupees(50000))
				case "max":
					want = tr.T("ledger.amount_chip_max", "amount", rupees(10000))
				default:
					min, max := int64(50000), int64(500000)
					if tc.name == "equal bounds" {
						min, max = 10000, 10000
					}
					if tc.name == "typed with k and commas" {
						min, max = 120000, 500000
					}
					want = tr.T("ledger.amount_chip_range", "min", rupees(min), "max", rupees(max))
				}
				labels, hrefs := chipsOf(body)
				if len(labels) != 1 || labels[0] != want {
					t.Fatalf("chips = %q, want [%q]", labels, want)
				}
				summary := body[strings.Index(body, `<p class="result-summary">`):]
				summary = summary[:strings.Index(summary, "</p>")]
				mustContain(t, summary, esc(want)+" · ")
				// Remove drops both bounds and keeps the range.
				mustNotContain(t, hrefs[0], "min=", "max=")
				mustContain(t, hrefs[0], "from=2026-12-01", "to=2026-12-31")
			})
		}
	}
}

func TestLedgerAmountFilterKeepsTypedTextAndBlankMeansNoBound(t *testing.T) {
	c := newCatEnv(t)
	c.seedAmounts()
	// A submitted form with blank bounds is no filter: no chip, no count, details closed.
	c.call("en", http.MethodGet, "/ledger?f=1&"+amountMonthQS+"&min=&max=", nil, false, http.StatusOK, func(t testing.TB, _ *http.Response, body string) {
		wantNotes(t, body, amountSeed...)
		labels, _ := chipsOf(body)
		if len(labels) != 0 {
			t.Errorf("chips = %q, want none", labels)
		}
		mustContain(t, body, `<details class="more-filters">`, `value=""`)
	})
	c.call("en", http.MethodGet, "/ledger?"+amountMonthQS+"&min=1.2k", nil, false, http.StatusOK, func(t testing.TB, _ *http.Response, body string) {
		mustContain(t, body, `name="min"`, `value="1.2k"`)
	})
}

func TestLedgerAmountFilterErrors(t *testing.T) {
	c := newCatEnv(t)
	c.seedAmounts()
	cases := []struct {
		name, qs, field, key string
		rows                 []string // the list shown: without the invalid bound(s)
	}{
		{"bad text", "min=abc", "min", "error.amount.invalid_char", amountSeed},
		{"zero", "max=0", "max", "error.amount.zero", amountSeed},
		{"negative", "min=-5", "min", "error.amount.negative", amountSeed},
		{"too large", "max=99999999999999999999", "max", "error.amount.too_large", amountSeed},
		{"bad comma", "min=5,,5", "min", "error.amount.invalid_comma", amountSeed},
		{"too precise", "max=1.234", "max", "error.amount.too_precise", amountSeed},
		{"min above max", "min=900&max=100", "min", "error.amount_filter.min_over_max", amountSeed},
		{"bad max keeps valid min", "min=500&max=abc", "max", "error.amount.invalid_char", []string{"500", "1,250", "5000", "5000.01"}},
	}
	for _, lang := range []string{"en", "ta"} {
		tr := c.tr(lang)
		for _, tc := range cases {
			c.call(lang, http.MethodGet, "/ledger?f=1&"+amountMonthQS+"&"+tc.qs, nil, false, http.StatusUnprocessableEntity, func(t testing.TB, _ *http.Response, body string) {
				t.Helper()
				mustContain(t, body,
					esc(tr.T(tc.key)),
					`id="filter-`+tc.field+`-error"`,
					`aria-describedby="filter-`+tc.field+`-error"`,
					`aria-invalid="true"`,
					`<details class="more-filters" open>`,
				)
				wantNotes(t, body, tc.rows...)
				// The typed text stays in the field.
				typed := url.Values{}
				for _, kv := range strings.Split(tc.qs, "&") {
					k, v, _ := strings.Cut(kv, "=")
					typed.Set(k, v)
				}
				mustContain(t, body, `name="`+tc.field+`"`, `value="`+esc(typed.Get(tc.field))+`"`)
			})
		}
	}
	// The message sits beside the field it belongs to: Max only for a bad Max.
	c.call("en", http.MethodGet, "/ledger?f=1&"+amountMonthQS+"&max=abc", nil, false, http.StatusUnprocessableEntity, func(t testing.TB, _ *http.Response, body string) {
		mustNotContain(t, body, `id="filter-min-error"`)
	})
}

func TestLedgerAmountFilterErrorWithBadDateKeepsAmountMessage(t *testing.T) {
	c := newCatEnv(t)
	c.seedAmounts()
	c.call("en", http.MethodGet, "/ledger?f=1&from=2026-12-31&to=2026-12-01&min=abc", nil, false, http.StatusUnprocessableEntity, func(t testing.TB, _ *http.Response, body string) {
		mustContain(t, body, esc(c.tr("en").T("error.range.order")), esc(c.tr("en").T("error.amount.invalid_char")), `id="filter-min-error"`)
	})
}

func TestLedgerAmountFilterLinksCarryIt(t *testing.T) {
	c := newCatEnv(t)
	c.seedAmounts()
	food := getSeededCategoryID(t, c.app, c.acc, "Food & Dining")
	tag := "min=500.00&max=5000.00"
	c.call("en", http.MethodGet, "/ledger?"+amountMonthQS+"&category="+food+"&q=n&min=500&max=5,000&sort=asc", nil, false, http.StatusOK, func(t testing.TB, _ *http.Response, body string) {
		// Sort link, export link, quick picks and the other chips carry the canonical bounds.
		for _, want := range []string{
			`href="/export.csv?`,
		} {
			mustContain(t, body, want)
		}
		hrefs := regexp.MustCompile(`href="(/(?:ledger|export\.csv)\?[^"]*)"`).FindAllStringSubmatch(body, -1)
		if len(hrefs) < 8 {
			t.Fatalf("only %d ledger links found", len(hrefs))
		}
		for _, m := range hrefs {
			h := html.UnescapeString(m[1])
			if strings.Contains(h, "/ledger?") && strings.Contains(h, "f=1") {
				continue
			}
			_, rawq, _ := strings.Cut(h, "?")
			q, err := url.ParseQuery(rawq)
			if err != nil {
				t.Fatal(err)
			}
			// Every link except the chip that removes the amount keeps both bounds.
			chipLabels, chipHrefs := chipsOf(body)
			isAmountChipRemove := false
			for i, l := range chipLabels {
				if strings.HasPrefix(l, "Amount") && chipHrefs[i] == h {
					isAmountChipRemove = true
				}
			}
			if isAmountChipRemove {
				if q.Get("min") != "" || q.Get("max") != "" {
					t.Errorf("amount chip remove link keeps a bound: %s", h)
				}
				continue
			}
			if q.Get("min") != "500.00" || q.Get("max") != "5000.00" {
				t.Errorf("link %s lacks %s", h, tag)
			}
		}
	})
	// Another chip's remove link keeps the amount.
	c.call("en", http.MethodGet, "/ledger?"+amountMonthQS+"&category="+food+"&min=500&max=5000", nil, false, http.StatusOK, func(t testing.TB, _ *http.Response, body string) {
		labels, hrefs := chipsOf(body)
		if len(labels) != 2 {
			t.Fatalf("chips = %q, want category and amount", labels)
		}
		mustNotContain(t, hrefs[0], "category=")
		mustContain(t, hrefs[0], "min=500.00", "max=5000.00")
	})
	// The date Filter submit is the same form: the amount fields are inside it.
	c.call("en", http.MethodGet, "/ledger?"+amountMonthQS+"&min=500", nil, false, http.StatusOK, func(t testing.TB, _ *http.Response, body string) {
		form := body[strings.Index(body, `id="ledger-filter-form"`):]
		form = form[:strings.Index(form, "</form>")]
		mustContain(t, form, `name="min"`, `name="max"`, `name="from"`)
	})
	// Reset clears everything: /ledger has no amount, chip or error.
	c.call("en", http.MethodGet, "/ledger", nil, false, http.StatusOK, func(t testing.TB, _ *http.Response, body string) {
		labels, _ := chipsOf(body)
		if len(labels) != 0 {
			t.Errorf("chips after reset = %q", labels)
		}
		mustContain(t, body, `href="/ledger" role="button"`, `<details class="more-filters">`)
	})
}

func TestLedgerAmountFilterLoadMoreKeepsIt(t *testing.T) {
	c := newCatEnv(t)
	food := getSeededCategoryID(t, c.app, c.acc, "Food & Dining")
	for i := 0; i < ledger.DefaultPageSize+5; i++ {
		if _, err := c.svc.Create(t.Context(), c.acc, c.user, ledger.Input{Amount: "600", CategoryID: food, OccurredOn: "2026-12-10", Note: "bulk"}); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := c.svc.Create(t.Context(), c.acc, c.user, ledger.Input{Amount: "20", CategoryID: food, OccurredOn: "2026-12-11", Note: "small"}); err != nil {
		t.Fatal(err)
	}
	var next string
	c.call("en", http.MethodGet, "/ledger?"+amountMonthQS+"&min=500&max=5000", nil, false, http.StatusOK, func(t testing.TB, _ *http.Response, body string) {
		m := regexp.MustCompile(`hx-get="(/ledger\?[^"]*cursor=[^"]*)"`).FindStringSubmatch(body)
		if m == nil {
			t.Fatal("no Load more link")
		}
		next = html.UnescapeString(m[1])
		mustContain(t, next, "min=500.00", "max=5000.00")
		mustNotContain(t, body, "small")
	})
	c.callHX("en", http.MethodGet, next, "http://localhost/ledger?"+amountMonthQS+"&min=500&max=5000", http.StatusOK, func(t testing.TB, _ *http.Response, body string) {
		if got := strings.Count(body, ">bulk<"); got != 5 {
			t.Errorf("second page has %d bulk rows, want 5", got)
		}
		mustNotContain(t, body, "small")
	})
}

func TestLedgerAmountFilterHTMXDeleteAndRestoreKeepTotalAndCount(t *testing.T) {
	c := newCatEnv(t)
	entries := c.seedAmounts()
	cur := "http://localhost/ledger?" + amountMonthQS + "&min=500&max=5000"
	id := entries["1,250"].ID
	for _, lang := range []string{"en", "ta"} {
		tr := c.tr(lang)
		total := func(minor int64) string {
			return `<span id="ledger-total" class="ledger-total" hx-swap-oob="true">` + esc(tr.T("ledger.total_this_filter", "amount", rupees(minor))) + `</span>`
		}
		c.callHX(lang, http.MethodDelete, "/expenses/"+id, cur, http.StatusOK, func(t testing.TB, _ *http.Response, body string) {
			mustContain(t, body, total(50000+500000), `id="ledger-count"`)
			mustContain(t, body, esc(tr.T("ledger.result_count", "count", 2)))
		})
		c.callHX(lang, http.MethodPost, "/expenses/"+id+"/restore", cur, http.StatusOK, func(t testing.TB, _ *http.Response, body string) {
			mustContain(t, body, total(50000+125000+500000), esc(tr.T("ledger.result_count", "count", 3)))
		})
	}
}

func TestLedgerAmountFilterExportMatchesList(t *testing.T) {
	c := newCatEnv(t)
	c.seedAmounts()
	combos := []string{"min=500", "max=100", "min=100&max=500", "min=100&max=100", "min=1.2k&max=5,000", "min=6000", ""}
	for _, qs := range combos {
		var listed map[string]bool
		var exportHref string
		c.call("en", http.MethodGet, "/ledger?"+amountMonthQS+"&"+qs, nil, false, http.StatusOK, func(t testing.TB, _ *http.Response, body string) {
			listed = notesIn(body)
			m := regexp.MustCompile(`href="(/export\.csv\?[^"]*)"`).FindStringSubmatch(body)
			if m == nil {
				t.Fatal("no export link")
			}
			exportHref = html.UnescapeString(m[1])
		})
		if qs != "" && (strings.Contains(qs, "min=") != strings.Contains(exportHref, "min=") || strings.Contains(qs, "max=") != strings.Contains(exportHref, "max=")) {
			t.Errorf("%q: export href %s does not mirror the bounds", qs, exportHref)
		}
		c.call("en", http.MethodGet, exportHref, nil, false, http.StatusOK, func(t testing.TB, _ *http.Response, body string) {
			rows, err := csv.NewReader(strings.NewReader(strings.TrimPrefix(body, "\ufeff"))).ReadAll()
			if err != nil {
				t.Fatal(err)
			}
			exported := map[string]bool{}
			for _, r := range rows[1:] {
				exported[strings.TrimPrefix(r[4], "n")] = true
			}
			for _, a := range amountSeed {
				if exported[a] != listed[a] {
					t.Errorf("%q: n%s exported=%v listed=%v", qs, a, exported[a], listed[a])
				}
			}
			if len(rows)-1 != len(listed) {
				t.Errorf("%q: %d CSV rows, %d list rows", qs, len(rows)-1, len(listed))
			}
		})
	}
}

func TestLedgerAmountFilterExportRejectsBadAmount(t *testing.T) {
	c := newCatEnv(t)
	c.seedAmounts()
	for _, lang := range []string{"en", "ta"} {
		tr := c.tr(lang)
		c.call(lang, http.MethodGet, "/export.csv?"+amountMonthQS+"&min=abc", nil, false, http.StatusUnprocessableEntity, func(t testing.TB, _ *http.Response, body string) {
			mustContain(t, body, tr.T("error.amount.invalid_char"))
		})
		c.call(lang, http.MethodGet, "/export.csv?"+amountMonthQS+"&min=900&max=100", nil, false, http.StatusUnprocessableEntity, func(t testing.TB, _ *http.Response, body string) {
			mustContain(t, body, tr.T("error.amount_filter.min_over_max"))
		})
	}
}

func TestLedgerAmountFilterNotOnAddOrDashboard(t *testing.T) {
	c := newCatEnv(t)
	for _, path := range []string{"/", "/add"} {
		c.call("en", http.MethodGet, path, nil, false, http.StatusOK, func(t testing.TB, _ *http.Response, body string) {
			mustNotContain(t, body, `name="min"`, `name="max"`, "filter-amount")
		})
	}
}

// Saving a filter keeps the active Min and Max amount bounds (NS-088).
func TestSavedFilterKeepsAmountInNS088(t *testing.T) {
	c := newCatEnv(t)
	c.seedAmounts()
	food := getSeededCategoryID(t, c.app, c.acc, "Food & Dining")
	var params url.Values
	c.call("en", http.MethodGet, "/ledger?"+amountMonthQS+"&category="+food+"&min=500&max=5000", nil, false, http.StatusOK, func(t testing.TB, _ *http.Response, body string) {
		params = hiddenSavedParams(t, body)
	})
	if params.Get("category") != food || params.Get("min") != "500.00" || params.Get("max") != "5000.00" {
		t.Fatalf("saved params = %v, want category=%s min=500.00 max=5000.00", params, food)
	}
	params.Set("name", "Food mid")
	params.Set("period", "")
	c.call("en", http.MethodPost, "/filters", params, true, http.StatusOK, nil)
	list, err := c.svc.ListSavedFilters(t.Context(), c.acc)
	if err != nil || len(list) != 1 || list[0].CategoryID != food ||
		list[0].MinMinor == nil || *list[0].MinMinor != 50000 ||
		list[0].MaxMinor == nil || *list[0].MaxMinor != 500000 {
		t.Fatalf("saved filters = %+v, err %v", list, err)
	}
	c.call("en", http.MethodGet, "/filters/"+list[0].ID+"/apply", nil, false, http.StatusSeeOther, func(t testing.TB, res *http.Response, _ string) {
		loc := res.Header.Get("Location")
		u, err := url.Parse(loc)
		if err != nil {
			t.Fatal(err)
		}
		if u.Query().Get("category") != food || u.Query().Get("min") != "500.00" || u.Query().Get("max") != "5000.00" {
			t.Errorf("apply redirect = %q, want category, min=500.00 and max=5000.00", loc)
		}
	})
}
