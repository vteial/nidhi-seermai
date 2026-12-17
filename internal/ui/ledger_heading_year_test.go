package ui_test

import (
	"fmt"
	"html"
	"net/http"
	"regexp"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/vteial/nidhi-seermai/internal/i18n"
	"github.com/vteial/nidhi-seermai/internal/ledger"
)

// NS-080 (YR-1 to YR-3): every Ledger day heading carries the entry's own year.

var dateHeadingRe = regexp.MustCompile(`<h2 class="date-heading">([^<]*)</h2>`)

func headingsOf(body string) []string {
	var out []string
	for _, m := range dateHeadingRe.FindAllStringSubmatch(body, -1) {
		out = append(out, html.UnescapeString(m[1]))
	}
	return out
}

// wantHeading builds the expected heading from the same keys the app uses.
func wantHeading(tr *i18n.Translator, date string) string {
	d, err := time.Parse("2006-01-02", date)
	if err != nil {
		panic(err)
	}
	return tr.T("date.heading",
		"weekday", tr.T(fmt.Sprintf("weekday.short.%d", int(d.Weekday()))),
		"day", fmt.Sprint(d.Day()),
		"month", tr.T(fmt.Sprintf("month.short.%02d", int(d.Month()))),
		"year", fmt.Sprint(d.Year()),
	)
}

func seedDays(t *testing.T, e *savedFilterEnv, dates ...string) {
	t.Helper()
	food := e.foodID()
	for i, d := range dates {
		if _, err := e.svc.Create(t.Context(), e.acc, e.user, ledger.Input{Amount: "10", CategoryID: food, OccurredOn: d, Note: fmt.Sprintf("n%02d", i)}); err != nil {
			t.Fatal(err)
		}
	}
}

func TestLedgerHeadingYearAcrossTwoYears(t *testing.T) {
	e := ledgerAt(t, "2026-12-09 10:00")
	days := []string{"2025-12-30", "2025-12-31", "2026-01-01", "2026-01-02"}
	seedDays(t, e, days...)
	keys := enKeys(t)

	asc := slices.Clone(days)
	desc := slices.Clone(days)
	slices.Reverse(desc)

	for _, lang := range []string{"en", "ta"} {
		tr := e.tr(lang)
		for _, c := range []struct {
			sort  string
			order []string
		}{{"desc", desc}, {"asc", asc}} {
			var want []string
			for _, d := range c.order {
				want = append(want, wantHeading(tr, d))
			}
			e.call(lang, http.MethodGet, "/ledger?from=2025-12-30&to=2026-01-02&sort="+c.sort, nil, false, http.StatusOK, func(t testing.TB, _ *http.Response, body string) {
				if got := headingsOf(body); !slices.Equal(got, want) {
					t.Errorf("%s %s headings = %q, want %q", lang, c.sort, got, want)
				}
				if lang == "ta" {
					assertLocalized(t, keys, body, true)
				}
			})
		}
	}

	// English text spelled out, so a wrong template cannot pass by agreeing with itself.
	e.call("en", http.MethodGet, "/ledger?from=2025-12-30&to=2026-01-02", nil, false, http.StatusOK, func(t testing.TB, _ *http.Response, body string) {
		want := []string{"Fri 2 Jan 2026", "Thu 1 Jan 2026", "Wed 31 Dec 2025", "Tue 30 Dec 2025"}
		if got := headingsOf(body); !slices.Equal(got, want) {
			t.Errorf("headings = %q, want %q", got, want)
		}
	})
}

func TestLedgerHeadingSameDayOtherYearDiffersByYear(t *testing.T) {
	e := ledgerAt(t, "2026-12-09 10:00")
	seedDays(t, e, "2025-01-10", "2026-01-10")
	for _, lang := range []string{"en", "ta"} {
		tr := e.tr(lang)
		e.call(lang, http.MethodGet, "/ledger?from=2025-01-01&to=2026-12-31", nil, false, http.StatusOK, func(t testing.TB, _ *http.Response, body string) {
			got := headingsOf(body)
			want := []string{wantHeading(tr, "2026-01-10"), wantHeading(tr, "2025-01-10")}
			if !slices.Equal(got, want) {
				t.Fatalf("%s headings = %q, want %q", lang, got, want)
			}
			if got[0] == got[1] {
				t.Errorf("%s: the two Jan 10 headings are identical: %q", lang, got)
			}
			if lang == "en" && (got[0] != "Sat 10 Jan 2026" || got[1] != "Fri 10 Jan 2025") {
				t.Errorf("headings = %q", got)
			}
		})
	}
}

// YR-1: the format never depends on the filter (one-year range, This month, no range given).
func TestLedgerHeadingYearOnEveryRange(t *testing.T) {
	e := ledgerAt(t, "2026-12-09 10:00")
	seedDays(t, e, "2026-12-03", "2026-03-04")
	for _, lang := range []string{"en", "ta"} {
		tr := e.tr(lang)
		for _, c := range []struct {
			url  string
			days []string
		}{
			{"/ledger", []string{"2026-12-03"}},
			{"/ledger?from=2026-01-01&to=2026-12-31", []string{"2026-12-03", "2026-03-04"}},
			{"/ledger?from=2026-03-01&to=2026-03-31", []string{"2026-03-04"}},
		} {
			var want []string
			for _, d := range c.days {
				want = append(want, wantHeading(tr, d))
			}
			e.call(lang, http.MethodGet, c.url, nil, false, http.StatusOK, func(t testing.TB, _ *http.Response, body string) {
				got := headingsOf(body)
				if !slices.Equal(got, want) {
					t.Errorf("%s %s headings = %q, want %q", lang, c.url, got, want)
				}
				for _, h := range got {
					if !strings.Contains(h, "2026") {
						t.Errorf("%s %s heading %q has no year", lang, c.url, h)
					}
				}
			})
		}
	}
}

// Load more: a same-day continuation has no heading; a new day has one, with its year.
// The page holds ledger.DefaultPageSize rows, so 26 rows on one day and one on an older day
// make page 2 a same-day row followed by a new day.
func TestLedgerHeadingYearOnLoadMore(t *testing.T) {
	e := ledgerAt(t, "2026-12-09 10:00")
	same := make([]string, ledger.DefaultPageSize+1)
	for i := range same {
		same[i] = "2026-12-05"
	}
	seedDays(t, e, append(same, "2026-12-04")...)
	loadMore := func(body string) string {
		i := strings.Index(body, `id="load-more-wrap"`)
		if i < 0 {
			return ""
		}
		return html.UnescapeString(regexp.MustCompile(`hx-get="([^"]+)"`).FindStringSubmatch(body[i:])[1])
	}
	for _, lang := range []string{"en", "ta"} {
		tr := e.tr(lang)
		next := ""
		e.call(lang, http.MethodGet, "/ledger", nil, false, http.StatusOK, func(t testing.TB, _ *http.Response, body string) {
			if got, want := headingsOf(body), []string{wantHeading(tr, "2026-12-05")}; !slices.Equal(got, want) {
				t.Errorf("%s page 1 headings = %q, want %q", lang, got, want)
			}
			next = loadMore(body)
		})
		if next == "" {
			t.Fatalf("%s: no Load more link on page 1", lang)
		}
		e.call(lang, http.MethodGet, next, nil, true, http.StatusOK, func(t testing.TB, _ *http.Response, body string) {
			if got := strings.Count(body, `class="expense-row"`); got != 2 {
				t.Errorf("%s page 2 rows = %d, want 2", lang, got)
			}
			// The first row continues 5 Dec: no heading for it. Only 4 Dec gets one.
			if got, want := headingsOf(body), []string{wantHeading(tr, "2026-12-04")}; !slices.Equal(got, want) {
				t.Errorf("%s page 2 headings = %q, want %q", lang, got, want)
			}
			if lang == "en" {
				mustContain(t, body, "Fri 4 Dec 2026")
			} else {
				assertLocalized(t, enKeys(t), body, false)
			}
		})
	}
}
