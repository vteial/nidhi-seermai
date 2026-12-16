package ui_test

import (
	"fmt"
	"html"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/vteial/nidhi-seermai/internal/ledger"
)

// OOR-039 tests. Every test runs on a fixed clock (savedFilterEnv takes "now"),
// so none depends on the real date.

var (
	tagRe        = regexp.MustCompile(`<[^>]*>`)
	spaceRe      = regexp.MustCompile(`\s+`)
	summaryRe    = regexp.MustCompile(`(?s)<p class="result-summary">(.*?)</p>`)
	pickRe       = regexp.MustCompile(`<a href="([^"]+)" class="quick-pick"( aria-current="true")?>([^<]*)</a>`)
	chipRe       = regexp.MustCompile(`(?s)<li class="filter-chip"><span>([^<]*)</span><a href="([^"]+)" aria-label="([^"]+)">`)
	sortRe       = regexp.MustCompile(`(?s)<div class="sort-control" role="group" aria-label="([^"]+)">\s*<a href="([^"]+)" aria-label="([^"]+)">([^<]*)<span aria-hidden="true">([^<]*)</span>`)
	inputValueRe = func(id string) *regexp.Regexp {
		return regexp.MustCompile(`id="` + id + `"\s+name="[a-z]+"\s+type="date"\s+value="([^"]*)"`)
	}
)

func ledgerAt(t *testing.T, now string) *savedFilterEnv {
	t.Helper()
	tm, err := time.ParseInLocation("2006-01-02 15:04", now, ist(t))
	if err != nil {
		t.Fatal(err)
	}
	return newSavedFilterEnv(t, tm)
}

func plainText(s string) string {
	return strings.TrimSpace(spaceRe.ReplaceAllString(html.UnescapeString(tagRe.ReplaceAllString(s, "")), " "))
}

func summaryText(t testing.TB, body string) string {
	t.Helper()
	m := summaryRe.FindStringSubmatch(body)
	if m == nil {
		t.Fatalf("result summary not found in:\n%s", body)
	}
	return plainText(m[1])
}

func dateInputs(t testing.TB, body string) (from, to string) {
	t.Helper()
	f := inputValueRe("filter-from").FindStringSubmatch(body)
	g := inputValueRe("filter-to").FindStringSubmatch(body)
	if f == nil || g == nil {
		t.Fatalf("From or To input not found in:\n%s", body)
	}
	return f[1], g[1]
}

type pick struct {
	href    string
	current bool
	label   string
}

func picksOf(t testing.TB, body string) []pick {
	t.Helper()
	var out []pick
	for _, m := range pickRe.FindAllStringSubmatch(body, -1) {
		out = append(out, pick{href: html.UnescapeString(m[1]), current: m[2] != "", label: m[3]})
	}
	return out
}

// D1, D4, D11: default range, month conversion, one-sided and old form URLs.
func TestLedgerDefaultRangeAndOldURLShapes(t *testing.T) {
	e := ledgerAt(t, "2026-12-09 10:00")
	cases := []struct {
		name     string
		path     string
		wantFrom string
		wantTo   string
	}{
		{"no params", "/ledger", "2026-12-01", "2026-12-31"},
		{"month only", "/ledger?month=2026-02", "2026-02-01", "2026-02-28"},
		{"month plus range, range wins", "/ledger?month=2026-02&from=2026-05-03&to=2026-05-09", "2026-05-03", "2026-05-09"},
		{"from only", "/ledger?from=2026-12-05", "2026-12-05", ""},
		{"to only", "/ledger?to=2026-11-10", "", "2026-11-10"},
		{"old form URL: month with empty from and to", "/ledger?month=2026-11&category=&tag=&from=&to=&q=", "2026-11-01", "2026-11-30"},
		{"bad month falls back to the current month", "/ledger?month=2026-13", "2026-12-01", "2026-12-31"},
		{"Summary category link", "/ledger?month=2026-12&category=nosuchcategory", "2026-12-01", "2026-12-31"},
	}
	for _, lang := range []string{"en", "ta"} {
		tr := e.tr(lang)
		for _, tc := range cases {
			t.Run(lang+"/"+tc.name, func(t *testing.T) {
				e.call(lang, http.MethodGet, tc.path, nil, false, http.StatusOK, func(t testing.TB, _ *http.Response, body string) {
					from, to := dateInputs(t, body)
					if from != tc.wantFrom || to != tc.wantTo {
						t.Errorf("inputs From=%q To=%q, want %q %q", from, to, tc.wantFrom, tc.wantTo)
					}
					mustContain(t, body,
						`<input type="hidden" name="f" value="1">`,
						`<input type="hidden" name="sort" value="desc">`,
						`<form
      id="ledger-filter-form"
      method="get"
      action="/ledger"`,
						`<a href="/ledger" role="button" class="secondary outline">`+esc(tr.T("ledger.reset"))+`</a>`,
						esc(tr.T("ledger.filter_apply")),
						esc(tr.T("ledger.filter_from")),
						esc(tr.T("ledger.filter_to")),
					)
					mustNotContain(t, body, `id="filter-month"`, `<select name="month"`, `hx-get="/ledger"`, `id="ledger-range-hint"`)
					if lang == "en" && hasTamil(body) {
						t.Error("English /ledger contains Tamil text")
					}
				})
			})
		}
	}
}

// D11: Export CSV link, Load more and Add-page total refresh keep working with the new URLs.
func TestLedgerOldLinksKeepWorking(t *testing.T) {
	e := ledgerAt(t, "2026-12-09 10:00")
	food := e.foodID()
	for i := 0; i < 27; i++ {
		if _, err := e.svc.Create(t.Context(), e.acc, e.user, ledger.Input{Amount: "10", CategoryID: food, OccurredOn: "2026-12-05", Note: fmt.Sprintf("row %02d", i)}); err != nil {
			t.Fatal(err)
		}
	}
	var more string
	e.call("en", http.MethodGet, "/ledger?month=2026-12&category="+food, nil, false, http.StatusOK, func(t testing.TB, _ *http.Response, body string) {
		mustContain(t, body, `href="/export.csv?category=`+food+`&amp;from=2026-12-01&amp;to=2026-12-31"`)
		m := regexp.MustCompile(`hx-get="([^"]+)"`).FindStringSubmatch(body[strings.Index(body, `id="load-more-wrap"`):])
		if m == nil {
			t.Fatal("no Load more link")
		}
		more = html.UnescapeString(m[1])
	})
	u, _ := url.Parse(more)
	if u.Query().Get("from") != "2026-12-01" || u.Query().Get("to") != "2026-12-31" || u.Query().Get("category") != food || u.Query().Get("cursor") == "" {
		t.Errorf("Load more URL = %q", more)
	}
	e.call("en", http.MethodGet, more, nil, true, http.StatusOK, func(t testing.TB, _ *http.Response, body string) {
		if got := strings.Count(body, `class="expense-row"`); got != 2 {
			t.Errorf("page 2 rows = %d, want 2", got)
		}
		mustNotContain(t, body, "<html")
	})
	// The old export URL with month still works and the export is newest first.
	e.call("en", http.MethodGet, "/export.csv?month=2026-12&category="+food, nil, false, http.StatusOK, func(t testing.TB, _ *http.Response, body string) {
		if got := len(parseExportRows(t, body)); got != 27 {
			t.Errorf("export rows = %d, want 27", got)
		}
	})
	// Saved filter apply redirects to a range URL that renders.
	sf, err := e.svc.CreateSavedFilter(t.Context(), e.acc, ledger.SavedFilterInput{Name: "Last month", Period: ledger.PeriodLastMonth})
	if err != nil {
		t.Fatal(err)
	}
	e.call("en", http.MethodGet, "/filters/"+sf.ID+"/apply", nil, false, http.StatusSeeOther, func(t testing.TB, res *http.Response, _ string) {
		loc := res.Header.Get("Location")
		if !strings.Contains(loc, "from=2026-11-01") || !strings.Contains(loc, "to=2026-11-30") {
			t.Errorf("apply Location = %q", loc)
		}
	})
}

// D5: the six quick-picks, in order, computed in APP_TZ on a fixed clock.
func TestLedgerQuickPickHrefs(t *testing.T) {
	cases := []struct {
		name string
		now  string
		want [6][2]string // from, to for: this, last, 2, 3, 6 months, this year
	}{
		{"December", "2026-12-09 10:00", [6][2]string{
			{"2026-12-01", "2026-12-31"}, {"2026-11-01", "2026-11-30"}, {"2026-11-01", "2026-12-31"},
			{"2026-10-01", "2026-12-31"}, {"2026-07-01", "2026-12-31"}, {"2026-01-01", "2026-12-31"}}},
		{"year boundary, January", "2027-01-15 10:00", [6][2]string{
			{"2027-01-01", "2027-01-31"}, {"2026-12-01", "2026-12-31"}, {"2026-12-01", "2027-01-31"},
			{"2026-11-01", "2027-01-31"}, {"2026-08-01", "2027-01-31"}, {"2027-01-01", "2027-12-31"}}},
		{"leap February", "2028-02-10 10:00", [6][2]string{
			{"2028-02-01", "2028-02-29"}, {"2028-01-01", "2028-01-31"}, {"2028-01-01", "2028-02-29"},
			{"2027-12-01", "2028-02-29"}, {"2027-09-01", "2028-02-29"}, {"2028-01-01", "2028-12-31"}}},
		{"March after a common February", "2027-03-05 10:00", [6][2]string{
			{"2027-03-01", "2027-03-31"}, {"2027-02-01", "2027-02-28"}, {"2027-02-01", "2027-03-31"},
			{"2027-01-01", "2027-03-31"}, {"2026-10-01", "2027-03-31"}, {"2027-01-01", "2027-12-31"}}},
		{"00:30 IST on the 1st is already the new month", "2027-01-01 00:30", [6][2]string{
			{"2027-01-01", "2027-01-31"}, {"2026-12-01", "2026-12-31"}, {"2026-12-01", "2027-01-31"},
			{"2026-11-01", "2027-01-31"}, {"2026-08-01", "2027-01-31"}, {"2027-01-01", "2027-12-31"}}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			e := ledgerAt(t, tc.now)
			for _, lang := range []string{"en", "ta"} {
				tr := e.tr(lang)
				labels := []string{"ledger.period_this_month", "ledger.period_last_month", "ledger.pick_2_months", "ledger.pick_3_months", "ledger.pick_6_months", "ledger.period_this_year"}
				e.call(lang, http.MethodGet, "/ledger", nil, false, http.StatusOK, func(t testing.TB, _ *http.Response, body string) {
					mustContain(t, body, `<div class="quick-picks" role="group" aria-label="`+esc(tr.T("ledger.picks_aria"))+`">`)
					got := picksOf(t, body)
					if len(got) != 6 {
						t.Fatalf("picks = %d, want 6", len(got))
					}
					for i, p := range got {
						want := fmt.Sprintf("/ledger?from=%s&to=%s", tc.want[i][0], tc.want[i][1])
						if p.href != want {
							t.Errorf("pick %d href = %q, want %q", i, p.href, want)
						}
						if html.UnescapeString(p.label) != tr.T(labels[i]) {
							t.Errorf("pick %d label = %q, want %q", i, p.label, tr.T(labels[i]))
						}
						if p.current != (i == 0) {
							t.Errorf("pick %d current = %v on the default range", i, p.current)
						}
					}
				})
			}
		})
	}
}

func TestLedgerQuickPickPressedStateAndKeptFilters(t *testing.T) {
	e := ledgerAt(t, "2026-12-09 10:00")
	food := e.foodID()
	trip := mustTag(t, e, "Trip")
	pressed := func(t testing.TB, body string) []int {
		var idx []int
		for i, p := range picksOf(t, body) {
			if p.current {
				idx = append(idx, i)
			}
		}
		return idx
	}
	for path, want := range map[string][]int{
		"/ledger":                                   {0},
		"/ledger?from=2026-11-01&to=2026-11-30":     {1},
		"/ledger?from=2026-11-01&to=2026-12-31":     {2},
		"/ledger?from=2026-10-01&to=2026-12-31":     {3},
		"/ledger?from=2026-07-01&to=2026-12-31":     {4},
		"/ledger?from=2026-01-01&to=2026-12-31":     {5},
		"/ledger?from=2026-12-02&to=2026-12-31":     nil,
		"/ledger?from=2026-12-01":                   nil,
		"/ledger?month=2026-11":                     {1},
		"/ledger?from=2026-11-01&to=2026-11-30&f=1": {1},
	} {
		e.call("en", http.MethodGet, path, nil, false, http.StatusOK, func(t testing.TB, _ *http.Response, body string) {
			got := pressed(t, body)
			if fmt.Sprint(got) != fmt.Sprint(want) {
				t.Errorf("%s: pressed = %v, want %v", path, got, want)
			}
			if len(want) > 0 {
				mustContain(t, body, `class="quick-pick" aria-current="true"`)
			}
		})
	}
	// Every pick keeps category, tag, q and sort.
	e.call("en", http.MethodGet, "/ledger?category="+food+"&tag="+trip+"&q=taxi&sort=asc", nil, false, http.StatusOK, func(t testing.TB, _ *http.Response, body string) {
		for i, p := range picksOf(t, body) {
			u, err := url.Parse(p.href)
			if err != nil {
				t.Fatal(err)
			}
			q := u.Query()
			if q.Get("category") != food || q.Get("tag") != trip || q.Get("q") != "taxi" || q.Get("sort") != "asc" || q.Get("from") == "" || q.Get("to") == "" {
				t.Errorf("pick %d href %q drops a filter", i, p.href)
			}
		}
	})
	// The default sort is not written into the links.
	e.call("en", http.MethodGet, "/ledger", nil, false, http.StatusOK, func(t testing.TB, _ *http.Response, body string) {
		for _, p := range picksOf(t, body) {
			if strings.Contains(p.href, "sort=") {
				t.Errorf("href %q carries the default sort", p.href)
			}
		}
	})
}

func mustTag(t testing.TB, e *savedFilterEnv, name string) string {
	t.Helper()
	tag, err := e.svc.CreateTag(t.Context(), e.acc, name)
	if err != nil {
		t.Fatal(err)
	}
	return tag.ID
}

// D6: required and existing range errors.
func TestLedgerRangeRequiredAndOtherErrors(t *testing.T) {
	e := ledgerAt(t, "2026-12-09 10:00")
	food := e.foodID()
	for _, d := range []struct{ date, note string }{{"2026-11-10", "prev-view-nov"}, {"2026-12-05", "default-view-dec"}} {
		if _, err := e.svc.Create(t.Context(), e.acc, e.user, ledger.Input{Amount: "10", CategoryID: food, OccurredOn: d.date, Note: d.note}); err != nil {
			t.Fatal(err)
		}
	}
	for _, lang := range []string{"en", "ta"} {
		tr := e.tr(lang)
		cases := []struct {
			name   string
			path   string
			key    string
			status int
		}{
			{"From empty with the form", "/ledger?f=1&from=&to=2026-12-05", "error.range.from_required", http.StatusUnprocessableEntity},
			{"To empty with the form", "/ledger?f=1&from=2026-12-01&to=", "error.range.to_required", http.StatusUnprocessableEntity},
			{"From after To", "/ledger?f=1&from=2026-12-10&to=2026-12-01", "error.range.order", http.StatusUnprocessableEntity},
			{"too wide", "/ledger?f=1&from=2023-01-01&to=2026-01-01", "error.range.too_wide", http.StatusUnprocessableEntity},
			{"one empty bound without the form marker still works (From)", "/ledger?from=2026-12-01", "", http.StatusOK},
			{"one empty bound without the form marker still works (To)", "/ledger?from=&to=2026-12-05", "", http.StatusOK},
			{"both empty with the form marker is the default range", "/ledger?f=1&from=&to=", "", http.StatusOK},
		}
		for _, tc := range cases {
			t.Run(lang+"/"+tc.name, func(t *testing.T) {
				call := langCall{method: http.MethodGet, url: tc.path, cookie: e.cookie(lang), status: tc.status,
					headers: map[string]string{"Referer": "/ledger?from=2026-11-01&to=2026-11-30"},
					check: func(t testing.TB, _ *http.Response, body string) {
						if tc.key == "" {
							mustNotContain(t, body, `id="ledger-range-error"`)
							return
						}
						mustContain(t, body, `<small id="ledger-range-error" class="field-error range-error" role="alert">`+esc(tr.T(tc.key))+`</small>`, `aria-invalid="true"`)
						// Previous results are kept (the November view the request came from).
						mustContain(t, body, "prev-view-nov")
						mustNotContain(t, body, "default-view-dec")
					}}
				runLang(t, e.app, lang+" "+tc.name, call)
			})
		}
	}
	// Without a Referer the previous results are the default month.
	e.call("en", http.MethodGet, "/ledger?f=1&from=&to=2026-12-05", nil, false, http.StatusUnprocessableEntity, func(t testing.TB, _ *http.Response, body string) {
		mustContain(t, body, "default-view-dec", "Enter a From date.")
		mustNotContain(t, body, "prev-view-nov")
		from, to := dateInputs(t, body)
		if from != "" || to != "2026-12-05" {
			t.Errorf("inputs keep what was typed: From=%q To=%q", from, to)
		}
	})
}

// D7: More filters line, open state and chips.
func TestLedgerMoreFiltersAndChips(t *testing.T) {
	e := ledgerAt(t, "2026-12-09 10:00")
	food := e.foodID()
	trip := mustTag(t, e, "Trip")
	for _, lang := range []string{"en", "ta"} {
		tr := e.tr(lang)
		e.call(lang, http.MethodGet, "/ledger", nil, false, http.StatusOK, func(t testing.TB, _ *http.Response, body string) {
			mustContain(t, body, `<details class="more-filters">`, `<summary>`+esc(tr.T("ledger.more_filters"))+`<svg`)
			mustNotContain(t, body, `<details class="more-filters" open>`, `class="filter-chips"`)
			mustContain(t, body, `id="filter-category"`, `id="filter-tag"`, `id="filter-q"`)
		})
		path := "/ledger?from=2026-12-01&to=2026-12-31&sort=asc&category=" + food + "&tag=" + trip + "&q=taxi"
		e.call(lang, http.MethodGet, path, nil, false, http.StatusOK, func(t testing.TB, _ *http.Response, body string) {
			mustContain(t, body, `<details class="more-filters" open>`, `<summary>`+esc(tr.T("ledger.more_filters_count", "count", 3))+`<svg`)
			chips := chipRe.FindAllStringSubmatch(body, -1)
			if len(chips) != 3 {
				t.Fatalf("chips = %d, want 3 (the date range is not a chip)", len(chips))
			}
			wantLabels := []string{"Food & Dining", "#Trip", tr.T("ledger.search_chip", "q", "taxi")}
			wantAria := []string{tr.T("ledger.chip_remove_aria", "name", "Food & Dining"), tr.T("ledger.chip_remove_aria", "name", "Trip"), tr.T("ledger.chip_remove_aria", "name", tr.T("ledger.search_chip", "q", "taxi"))}
			dropped := []string{"category", "tag", "q"}
			for i, m := range chips {
				if html.UnescapeString(m[1]) != wantLabels[i] {
					t.Errorf("chip %d label = %q, want %q", i, html.UnescapeString(m[1]), wantLabels[i])
				}
				if html.UnescapeString(m[3]) != wantAria[i] {
					t.Errorf("chip %d aria-label = %q, want %q", i, html.UnescapeString(m[3]), wantAria[i])
				}
				u, err := url.Parse(html.UnescapeString(m[2]))
				if err != nil {
					t.Fatal(err)
				}
				q := u.Query()
				for _, k := range []string{"category", "tag", "q"} {
					if has := q.Get(k) != ""; has == (k == dropped[i]) {
						t.Errorf("chip %d href %q: %s present = %v", i, m[2], k, has)
					}
				}
				if q.Get("from") != "2026-12-01" || q.Get("to") != "2026-12-31" || q.Get("sort") != "asc" {
					t.Errorf("chip %d href %q drops the range or the sort", i, m[2])
				}
			}
		})
	}
	// One filter: count text with 1 and a single chip. A search-only chip drops just q.
	e.call("en", http.MethodGet, "/ledger?q=rent", nil, false, http.StatusOK, func(t testing.TB, _ *http.Response, body string) {
		mustContain(t, body, `<details class="more-filters" open>`, `More filters (1)`)
		if got := len(chipRe.FindAllStringSubmatch(body, -1)); got != 1 {
			t.Errorf("chips = %d, want 1", got)
		}
	})
	// An archived category keeps its option text in the select.
	arch, err := e.svc.CreateCategory(t.Context(), e.acc, "Old stuff")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := e.svc.ArchiveCategory(t.Context(), e.acc, arch.ID); err != nil {
		t.Fatal(err)
	}
	e.call("en", http.MethodGet, "/ledger?category="+arch.ID, nil, false, http.StatusOK, func(t testing.TB, _ *http.Response, body string) {
		mustContain(t, body, "Old stuff (archived)", `<details class="more-filters" open>`)
	})
}

// D8: result header text, count, sort control, empty state.
func TestLedgerResultHeaderAndSortControl(t *testing.T) {
	e := ledgerAt(t, "2026-12-09 10:00")
	food := e.foodID()
	trip := mustTag(t, e, "Trip")
	mk := func(amount, date, note string, tags ...string) {
		in := ledger.Input{Amount: amount, CategoryID: food, OccurredOn: date, Note: note, Tags: tags}
		if _, err := e.svc.Create(t.Context(), e.acc, e.user, in); err != nil {
			t.Fatal(err)
		}
	}
	mk("820", "2026-12-12", "taxi one", "Trip")
	mk("640", "2026-12-11", "dinner")
	mk("100", "2026-12-01", "taxi two", "Trip")
	mk("55", "2026-11-30", "november")

	checks := []struct {
		lang, path, want string
	}{
		{"en", "/ledger", "1 Dec 2026 to 31 Dec 2026 · 3 expenses · Total this filter: ₹1,560"},
		{"en", "/ledger?category=" + food + "&tag=" + trip + "&q=taxi", "1 Dec 2026 to 31 Dec 2026 · Food & Dining · #Trip · Search: taxi · 2 expenses · Total this filter: ₹920"},
		{"en", "/ledger?q=dinner", "1 Dec 2026 to 31 Dec 2026 · Search: dinner · 1 expense · Total this filter: ₹640"},
		{"en", "/ledger?from=2026-12-05", "From 5 Dec 2026 · 2 expenses · Total this filter: ₹1,460"},
		{"en", "/ledger?to=2026-11-30", "Up to 30 Nov 2026 · 1 expense · Total this filter: ₹55"},
		{"en", "/ledger?from=2026-12-02&to=2026-12-10", "2 Dec 2026 to 10 Dec 2026 · 0 expenses · Total this filter: ₹0"},
	}
	for _, c := range checks {
		e.call(c.lang, http.MethodGet, c.path, nil, false, http.StatusOK, func(t testing.TB, _ *http.Response, body string) {
			got := summaryText(t, body)
			// Rupee amounts are written ₹1,560 or ₹1,560.00 depending on the list format.
			if strings.ReplaceAll(got, ".00", "") != c.want {
				t.Errorf("%s: header = %q, want %q", c.path, got, c.want)
			}
		})
	}
	// Tamil: same parts, translated; the separator is not translated.
	tr := e.tr("ta")
	e.call("ta", http.MethodGet, "/ledger?q=dinner", nil, false, http.StatusOK, func(t testing.TB, _ *http.Response, body string) {
		got := summaryText(t, body)
		wantParts := []string{
			tr.T("ledger.period_range_both", "from", "1 "+tr.T("month.short.12")+" 2026", "to", "31 "+tr.T("month.short.12")+" 2026"),
			tr.T("ledger.search_chip", "q", "dinner"),
			tr.T("ledger.result_count_one"),
		}
		for _, p := range wantParts {
			if !strings.Contains(got, p) {
				t.Errorf("Tamil header %q lacks %q", got, p)
			}
		}
		if strings.Count(got, " · ") != 3 {
			t.Errorf("Tamil header %q should have 3 separators", got)
		}
	})
	// Empty state keeps its message and the header still renders.
	e.call("en", http.MethodGet, "/ledger?from=2026-12-02&to=2026-12-10", nil, false, http.StatusOK, func(t testing.TB, _ *http.Response, body string) {
		mustContain(t, body, "No matching expenses.", `id="ledger-results" aria-live="polite"`)
	})
	// Sort control: label, state, arrow and hrefs.
	for _, lang := range []string{"en", "ta"} {
		tr := e.tr(lang)
		e.call(lang, http.MethodGet, "/ledger?category="+food+"&q=taxi", nil, false, http.StatusOK, func(t testing.TB, _ *http.Response, body string) {
			m := sortRe.FindStringSubmatch(body)
			if m == nil {
				t.Fatalf("sort control missing in:\n%s", body)
			}
			if html.UnescapeString(m[1]) != tr.T("ledger.sort_label") || html.UnescapeString(m[3]) != tr.T("ledger.sort_to_oldest_aria") || strings.TrimSpace(m[4]) != tr.T("ledger.sort_newest") {
				t.Errorf("newest-first control = %q", m[0])
			}
			if got := html.UnescapeString(m[2]); got != "/ledger?category="+food+"&from=2026-12-01&q=taxi&sort=asc&to=2026-12-31" {
				t.Errorf("flip-to-oldest href = %q", got)
			}
		})
		e.call(lang, http.MethodGet, "/ledger?sort=asc&q=taxi", nil, false, http.StatusOK, func(t testing.TB, _ *http.Response, body string) {
			m := sortRe.FindStringSubmatch(body)
			if m == nil {
				t.Fatal("sort control missing")
			}
			if html.UnescapeString(m[3]) != tr.T("ledger.sort_to_newest_aria") || strings.TrimSpace(m[4]) != tr.T("ledger.sort_oldest") {
				t.Errorf("oldest-first control = %q", m[0])
			}
			if got := html.UnescapeString(m[2]); got != "/ledger?from=2026-12-01&q=taxi&to=2026-12-31" {
				t.Errorf("flip-to-newest href = %q", got)
			}
			mustContain(t, body, `<input type="hidden" name="sort" value="asc">`)
		})
	}
	// Any other sort value means newest first.
	e.call("en", http.MethodGet, "/ledger?sort=sideways", nil, false, http.StatusOK, func(t testing.TB, _ *http.Response, body string) {
		mustContain(t, body, `<input type="hidden" name="sort" value="desc">`, "Newest first")
	})
}

// D2 in the handler: row order, Load more in both directions, cursor direction, CSV unchanged.
func TestLedgerSortOrderLoadMoreAndExport(t *testing.T) {
	e := ledgerAt(t, "2026-12-09 10:00")
	food := e.foodID()
	for i := 1; i <= 30; i++ {
		if _, err := e.svc.Create(t.Context(), e.acc, e.user, ledger.Input{Amount: "10", CategoryID: food, OccurredOn: fmt.Sprintf("2026-12-%02d", (i%15)+1), Note: fmt.Sprintf("n%02d", i)}); err != nil {
			t.Fatal(err)
		}
	}
	dates := func(body string) []string {
		var out []string
		for _, m := range regexp.MustCompile(`<h2 class="date-heading">([^<]*)</h2>`).FindAllStringSubmatch(body, -1) {
			out = append(out, m[1])
		}
		return out
	}
	loadMore := func(body string) string {
		i := strings.Index(body, `id="load-more-wrap"`)
		if i < 0 {
			return ""
		}
		return html.UnescapeString(regexp.MustCompile(`hx-get="([^"]+)"`).FindStringSubmatch(body[i:])[1])
	}
	for _, dir := range []string{"desc", "asc"} {
		var first, firstDate, lastDate string
		var next string
		e.call("en", http.MethodGet, "/ledger?sort="+dir, nil, false, http.StatusOK, func(t testing.TB, _ *http.Response, body string) {
			d := dates(body)
			firstDate = d[0]
			if got := strings.Count(body, `class="expense-row"`); got != 25 {
				t.Errorf("%s page 1 rows = %d, want 25", dir, got)
			}
			next = loadMore(body)
			if !strings.Contains(next, "cursor=") || (dir == "asc") != strings.Contains(next, "sort=asc") {
				t.Errorf("%s Load more URL = %q", dir, next)
			}
			first = body
		})
		e.call("en", http.MethodGet, next, nil, true, http.StatusOK, func(t testing.TB, _ *http.Response, body string) {
			if got := strings.Count(body, `class="expense-row"`); got != 5 {
				t.Errorf("%s page 2 rows = %d, want 5", dir, got)
			}
			d := dates(body)
			if len(d) > 0 {
				lastDate = d[len(d)-1]
			}
			// No row of page 1 appears again.
			for _, id := range regexp.MustCompile(`id="expense-([a-z0-9]+)"`).FindAllStringSubmatch(body, -1) {
				if strings.Contains(first, `id="expense-`+id[1]+`"`) {
					t.Errorf("%s: row %s is on both pages", dir, id[1])
				}
			}
		})
		if dir == "asc" && firstDate == lastDate && firstDate != "" {
			t.Errorf("asc: page 2 should end on a later date than page 1 starts")
		}
		// A cursor made for the other direction is refused like an invalid cursor: the first page comes back.
		other := "asc"
		if dir == "asc" {
			other = "desc"
		}
		wrong := strings.Replace(next, "sort=asc", "sort="+other, 1)
		if dir == "desc" {
			wrong = next + "&sort=asc"
		}
		e.call("en", http.MethodGet, wrong, nil, false, http.StatusOK, func(t testing.TB, _ *http.Response, body string) {
			if got := strings.Count(body, `class="expense-row"`); got != 25 {
				t.Errorf("%s with a wrong-direction cursor: rows = %d, want the first page of 25", dir, got)
			}
		})
	}
	// Oldest first starts on the earliest date, newest first on the latest.
	e.call("en", http.MethodGet, "/ledger?sort=asc", nil, false, http.StatusOK, func(t testing.TB, _ *http.Response, body string) {
		if d := dates(body); len(d) == 0 || !strings.Contains(d[0], "1 Dec") {
			t.Errorf("asc first heading = %v", d)
		}
	})
	e.call("en", http.MethodGet, "/ledger?sort=desc", nil, false, http.StatusOK, func(t testing.TB, _ *http.Response, body string) {
		if d := dates(body); len(d) == 0 || !strings.Contains(d[0], "15 Dec") {
			t.Errorf("desc first heading = %v", d)
		}
	})
	// Export CSV stays newest first whatever sort says (the link does not carry sort).
	e.call("en", http.MethodGet, "/ledger?sort=asc", nil, false, http.StatusOK, func(t testing.TB, _ *http.Response, body string) {
		mustContain(t, body, `href="/export.csv?from=2026-12-01&amp;to=2026-12-31"`)
	})
	e.call("en", http.MethodGet, "/export.csv?from=2026-12-01&to=2026-12-31&sort=asc", nil, false, http.StatusOK, func(t testing.TB, _ *http.Response, body string) {
		rows := parseExportRows(t, body)
		if len(rows) != 30 {
			t.Fatalf("export rows = %d, want 30", len(rows))
		}
		if rows[0][1] < rows[len(rows)-1][1] {
			t.Errorf("export is not newest first: first %q last %q", rows[0][1], rows[len(rows)-1][1])
		}
	})
}

// D9: the Saved menu holds the saved-filter controls and the separate block is gone.
func TestLedgerSavedMenuMarkup(t *testing.T) {
	e := ledgerAt(t, "2026-12-09 10:00")
	for _, lang := range []string{"en", "ta"} {
		tr := e.tr(lang)
		e.call(lang, http.MethodGet, "/ledger", nil, false, http.StatusOK, func(t testing.TB, _ *http.Response, body string) {
			i := strings.Index(body, `<details class="saved-menu">`)
			if i < 0 {
				t.Fatal("Saved menu missing")
			}
			menu := body[i:]
			menu = menu[:strings.Index(menu, "</details>")]
			mustContain(t, menu, `<summary>`+esc(tr.T("ledger.saved_menu"))+`<svg`, `id="ledger-status"`, `id="saved-filter-form"`, `id="saved-filters-list"`, esc(tr.T("ledger.saved_heading")))
			if strings.Count(body, `id="saved-filters-list"`) != 1 || strings.Count(body, `id="saved-filter-form"`) != 1 {
				t.Error("the saved filter block must appear once, inside the menu")
			}
			// The Saved menu is outside the GET form (forms cannot nest).
			form := body[strings.Index(body, `id="ledger-filter-form"`):]
			form = form[:strings.Index(form, "</form>")]
			mustNotContain(t, form, `saved-filter-form`, `saved-menu`)
		})
	}
}

// TestLedgerStickyHeaderStructure covers NS-073: one wrapper inside #ledger-results holds the chips
// (only when there are any) and then the result header, followed by the rows or the empty message.
func TestLedgerStickyHeaderStructure(t *testing.T) {
	e := ledgerAt(t, "2026-12-09 10:00")
	food := e.foodID()
	for _, x := range []struct{ amount, date, note string }{{"820", "2026-12-12", "taxi one"}, {"640", "2026-12-11", "dinner"}, {"55", "2026-11-30", "november"}} {
		in := ledger.Input{Amount: x.amount, CategoryID: food, OccurredOn: x.date, Note: x.note}
		if _, err := e.svc.Create(t.Context(), e.acc, e.user, in); err != nil {
			t.Fatal(err)
		}
	}
	ids := []string{`id="ledger-results"`, `id="ledger-count"`, `id="ledger-total"`, `id="ledger-rows"`}
	cases := []struct {
		name, path string
		chips      bool
		rows       bool
	}{
		{"no chips", "/ledger?from=2026-11-01&to=2026-11-30", false, true},
		{"chips", "/ledger?from=2026-01-01&to=2026-12-31&q=dinner", true, true},
		{"empty", "/ledger?from=2026-12-02&to=2026-12-10", false, false},
	}
	for _, lang := range []string{"en", "ta"} {
		for _, c := range cases {
			e.call(lang, http.MethodGet, c.path, nil, false, http.StatusOK, func(t testing.TB, _ *http.Response, body string) {
				if n := strings.Count(body, `class="ledger-sticky"`); n != 1 {
					t.Fatalf("%s/%s: %d sticky wrappers, want 1", lang, c.name, n)
				}
				for _, id := range ids {
					want := 1
					if id == `id="ledger-rows"` && !c.rows {
						want = 0
					}
					if n := strings.Count(body, id); n != want {
						t.Errorf("%s/%s: %s appears %d times, want %d", lang, c.name, id, n, want)
					}
				}
				res := strings.Index(body, `id="ledger-results" aria-live="polite"`)
				wrap := strings.Index(body, `class="ledger-sticky"`)
				chips := strings.Index(body, `class="filter-chips"`)
				head := strings.Index(body, `class="result-header"`)
				rows := strings.Index(body, `id="ledger-rows"`)
				if !(res >= 0 && res < wrap && wrap < head) {
					t.Errorf("%s/%s: want ledger-results, then wrapper, then result header", lang, c.name)
				}
				if c.chips {
					if !(wrap < chips && chips < head) {
						t.Errorf("%s/%s: chips must sit inside the wrapper before the result header", lang, c.name)
					}
				} else if chips != -1 {
					t.Errorf("%s/%s: chips list rendered without chips", lang, c.name)
				}
				if c.rows {
					if head > rows {
						t.Errorf("%s/%s: rows before the result header", lang, c.name)
					}
					// The wrapper closes before the rows start.
					if end := strings.Index(body[head:], `</div>`+"\n"+`</div>`); end < 0 || head+end > rows {
						t.Errorf("%s/%s: rows are inside the sticky wrapper", lang, c.name)
					}
				} else {
					mustContain(t, body, esc(e.tr(lang).T("ledger.empty")))
				}
			})
		}
	}
}
