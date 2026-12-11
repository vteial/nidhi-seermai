package ui_test

import (
	"encoding/csv"
	"fmt"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"testing"

	"github.com/pocketbase/pocketbase/core"
	"github.com/pocketbase/pocketbase/tests"

	"github.com/vteial/nidhi-seermai/internal/ledger"
	"github.com/vteial/nidhi-seermai/internal/money"
)

// optionTag returns the <option ...>...</option> element whose value is id.
func optionTag(t testing.TB, body, id string) string {
	t.Helper()
	start := strings.Index(body, `<option value="`+id+`"`)
	if start < 0 {
		t.Fatalf("no option for %s", id)
	}
	end := strings.Index(body[start:], "</option>")
	if end < 0 {
		t.Fatalf("unterminated option for %s", id)
	}
	return body[start : start+end+len("</option>")]
}

// archivedFilterFixture creates an archived category that holds one entry and
// an active-category entry, both in 2026-12.
func archivedFilterFixture(t *testing.T, c *catEnv) (arch ledger.Category, active string, archEntry ledger.Entry) {
	t.Helper()
	arch = c.create("Aardvark")
	var err error
	archEntry, err = c.svc.Create(t.Context(), c.acc, c.user, ledger.Input{Amount: "75", CategoryID: arch.ID, OccurredOn: "2026-12-04", Note: "in-archived"})
	if err != nil {
		t.Fatal(err)
	}
	active = getSeededCategoryID(t, c.app, c.acc, "Food & Dining")
	addEntry(t, c.app, c.acc, c.user, ledger.Input{Amount: "40", CategoryID: active, OccurredOn: "2026-12-05", Note: "in-active"})
	if _, err := c.svc.ArchiveCategory(t.Context(), c.acc, arch.ID); err != nil {
		t.Fatal(err)
	}
	return arch, active, archEntry
}

func TestLedgerFilterListsArchivedCategoryAfterActive(t *testing.T) {
	c := newCatEnv(t)
	arch, active, _ := archivedFilterFixture(t, c)
	for _, lang := range []string{"en", "ta"} {
		tr := c.tr(lang)
		c.call(lang, http.MethodGet, "/ledger?month=2026-12", nil, false, http.StatusOK, func(t testing.TB, _ *http.Response, body string) {
			opt := optionTag(t, body, arch.ID)
			mustContain(t, opt, esc(tr.T("ledger.filter_category_archived", "name", arch.Name)))
			mustNotContain(t, opt, "selected")
			if strings.Index(body, `<option value="`+arch.ID+`"`) < strings.Index(body, `<option value="`+active+`"`) {
				t.Errorf("archived option listed before active option")
			}
			// Active options carry no archived mark.
			activeOpt := optionTag(t, body, active)
			mustContain(t, activeOpt, ">Food &amp; Dining</option>")
			mustNotContain(t, activeOpt, esc(tr.T("ledger.filter_category_archived", "name", "")))
		})
	}
}

func TestLedgerFilterByArchivedCategory(t *testing.T) {
	c := newCatEnv(t)
	arch, _, _ := archivedFilterFixture(t, c)
	for _, lang := range []string{"en", "ta"} {
		tr := c.tr(lang)
		c.call(lang, http.MethodGet, "/ledger?month=2026-12&category="+arch.ID, nil, false, http.StatusOK, func(t testing.TB, _ *http.Response, body string) {
			mustContain(t, body, "in-archived", esc(tr.T("ledger.total_this_filter", "amount", money.Format(7500, money.List))))
			mustNotContain(t, body, "in-active")
			mustContain(t, optionTag(t, body, arch.ID), " selected")
			// Export CSV keeps the category parameter.
			mustContain(t, body, "/export.csv?category="+arch.ID+"&amp;month=2026-12")
		})
	}
}

func TestLedgerFilterArchivedCategoryOfOtherAccountIsHidden(t *testing.T) {
	c := newCatEnv(t)
	archivedFilterFixture(t, c)

	otherAcc, _ := createSecondAccountUser(t, c.app)
	foreign := newArchivedCategory(t, c.app, otherAcc, "Zebra foreign")

	c.call("en", http.MethodGet, "/ledger?month=2026-12", nil, false, http.StatusOK, func(t testing.TB, _ *http.Response, body string) {
		mustNotContain(t, body, foreign, "Zebra foreign")
	})
	// Filtering by the foreign id matches nothing and never selects an option.
	c.call("en", http.MethodGet, "/ledger?month=2026-12&category="+foreign, nil, false, http.StatusOK, func(t testing.TB, _ *http.Response, body string) {
		mustNotContain(t, body, "in-archived", "in-active", "Zebra foreign")
		mustNotContain(t, body, `<option value="`+foreign+`"`)
	})
}

func TestAddAndEditFormsOfferActiveCategoriesOnly(t *testing.T) {
	c := newCatEnv(t)
	arch, active, _ := archivedFilterFixture(t, c)
	entries, err := c.svc.List(t.Context(), c.acc, ledger.ListFilter{Month: "2026-12", CategoryID: active}, "", ledger.DefaultPageSize)
	if err != nil || len(entries.Entries) == 0 {
		t.Fatalf("list: %v", err)
	}
	for _, lang := range []string{"en", "ta"} {
		c.call(lang, http.MethodGet, "/add", nil, false, http.StatusOK, func(t testing.TB, _ *http.Response, body string) {
			mustContain(t, body, active)
			mustNotContain(t, body, arch.ID)
		})
		c.call(lang, http.MethodGet, "/expenses/"+entries.Entries[0].ID+"/edit", nil, true, http.StatusOK, func(t testing.TB, _ *http.Response, body string) {
			mustContain(t, body, active)
			mustNotContain(t, body, arch.ID)
		})
	}
}

func newArchivedCategory(t testing.TB, app *tests.TestApp, account, name string) string {
	t.Helper()
	col, err := app.FindCollectionByNameOrId("categories")
	if err != nil {
		t.Fatal(err)
	}
	rec := core.NewRecord(col)
	rec.Set("account", account)
	rec.Set("name", name)
	rec.Set("archived", true)
	if err := app.Save(rec); err != nil {
		t.Fatalf("save foreign category: %v", err)
	}
	return rec.Id
}

func tagSelectHTML(t testing.TB, body string) string {
	t.Helper()
	re := regexp.MustCompile(`(?s)<select id="filter-tag" name="tag">.*?</select>`)
	m := re.FindString(body)
	if m == "" {
		t.Fatalf("filter-tag select not found in:\n%s", body)
	}
	return m
}

func parseExportRows(t testing.TB, body string) [][]string {
	t.Helper()
	if !strings.HasPrefix(body, csvBOM+csvExportHeader+"\r\n") {
		t.Fatalf("csv missing BOM+header: %q", body[:min(80, len(body))])
	}
	recs, err := csv.NewReader(strings.NewReader(strings.TrimPrefix(body, csvBOM))).ReadAll()
	if err != nil {
		t.Fatalf("parse csv: %v", err)
	}
	return recs[1:]
}

func TestLedgerFilterTagSelectRendersAndPreservesState(t *testing.T) {
	e := newTagEnv(t)
	trip := e.createTag("Trip")
	alpha := e.createTag("alpha")
	food := e.foodID()

	for _, lang := range []string{"en", "ta"} {
		tr := e.tr(lang)
		e.call(lang, http.MethodGet, "/ledger?month=2026-12", nil, false, http.StatusOK, func(t testing.TB, _ *http.Response, body string) {
			sel := tagSelectHTML(t, body)
			mustContain(t, body, `<label for="filter-tag">`+esc(tr.T("ledger.filter_tag"))+"</label>")
			mustContain(t, sel, `<option value="" selected>`+esc(tr.T("ledger.filter_tag_all"))+"</option>")
			// ListTags sorts alphabetically ignoring capitals: alpha before Trip.
			idxAll := strings.Index(sel, `value=""`)
			idxAlpha := strings.Index(sel, `value="`+alpha.ID+`"`)
			idxTrip := strings.Index(sel, `value="`+trip.ID+`"`)
			if idxAll < 0 || idxAlpha < 0 || idxTrip < 0 || !(idxAll < idxAlpha && idxAlpha < idxTrip) {
				t.Errorf("tag select ordering wrong: all=%d alpha=%d trip=%d in %s", idxAll, idxAlpha, idxTrip, sel)
			}
			mustNotContain(t, optionTag(t, sel, alpha.ID), "selected")
			mustNotContain(t, optionTag(t, sel, trip.ID), "selected")
		})

		// Selected state follows ?tag=<id> and preserves month, category, and q.
		path := "/ledger?month=2026-12&category=" + food + "&tag=" + trip.ID + "&q=taxi"
		e.call(lang, http.MethodGet, path, nil, false, http.StatusOK, func(t testing.TB, _ *http.Response, body string) {
			sel := tagSelectHTML(t, body)
			mustNotContain(t, optionTag(t, sel, ""), "selected")
			mustNotContain(t, optionTag(t, sel, alpha.ID), "selected")
			mustContain(t, optionTag(t, sel, trip.ID), " selected")
			mustContain(t, optionTag(t, body, "2026-12"), " selected")
			mustContain(t, optionTag(t, body, food), " selected")
			mustContain(t, body, `value="taxi"`)
		})
	}
}

func TestLedgerFilterByTagAndCombinations(t *testing.T) {
	e := newTagEnv(t)
	food := e.foodID()
	transport := getSeededCategoryID(t, e.app, e.acc, "Transport")
	trip := e.createTag("Trip")
	_ = e.createTag("Office")

	addEntry(t, e.app, e.acc, e.user, ledger.Input{Amount: "100", CategoryID: food, OccurredOn: "2026-12-04", Note: "flight", Tags: []string{"Trip"}})
	addEntry(t, e.app, e.acc, e.user, ledger.Input{Amount: "200", CategoryID: transport, OccurredOn: "2026-12-05", Note: "taxi", Tags: []string{"Trip", "Office"}})
	addEntry(t, e.app, e.acc, e.user, ledger.Input{Amount: "400", CategoryID: food, OccurredOn: "2026-12-06", Note: "dinner", Tags: []string{"Office"}})
	addEntry(t, e.app, e.acc, e.user, ledger.Input{Amount: "500", CategoryID: food, OccurredOn: "2026-12-07", Note: "lunch"})
	addEntry(t, e.app, e.acc, e.user, ledger.Input{Amount: "300", CategoryID: food, OccurredOn: "2026-11-20", Note: "hotel", Tags: []string{"Trip"}})
	trashed, err := e.svc.Create(t.Context(), e.acc, e.user, ledger.Input{Amount: "999", CategoryID: food, OccurredOn: "2026-12-08", Note: "trashed trip", Tags: []string{"Trip"}})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := e.svc.SoftDelete(t.Context(), e.acc, trashed.ID); err != nil {
		t.Fatal(err)
	}

	cases := []struct {
		name      string
		path      string
		wantTotal int64
		want      []string
		notWant   []string
		wantCSV   string
	}{
		{
			name:      "tag only in dec",
			path:      "/ledger?month=2026-12&tag=" + trip.ID,
			wantTotal: 30000,
			want:      []string{"flight", "taxi"},
			notWant:   []string{"dinner", "lunch", "hotel", "trashed trip"},
			wantCSV:   "/export.csv?month=2026-12&amp;tag=" + trip.ID,
		},
		{
			name:      "tag and different month",
			path:      "/ledger?month=2026-11&tag=" + trip.ID,
			wantTotal: 30000,
			want:      []string{"hotel"},
			notWant:   []string{"flight", "taxi", "trashed trip"},
			wantCSV:   "/export.csv?month=2026-11&amp;tag=" + trip.ID,
		},
		{
			name:      "tag and category",
			path:      "/ledger?month=2026-12&category=" + food + "&tag=" + trip.ID,
			wantTotal: 10000,
			want:      []string{"flight"},
			notWant:   []string{"taxi", "dinner", "lunch", "trashed trip"},
			wantCSV:   "/export.csv?category=" + food + "&amp;month=2026-12&amp;tag=" + trip.ID,
		},
		{
			name:      "tag and note search",
			path:      "/ledger?month=2026-12&tag=" + trip.ID + "&q=taxi",
			wantTotal: 20000,
			want:      []string{"taxi"},
			notWant:   []string{"flight", "dinner", "lunch", "trashed trip"},
			wantCSV:   "/export.csv?month=2026-12&amp;q=taxi&amp;tag=" + trip.ID,
		},
		{
			name:      "tag category month and note search",
			path:      "/ledger?month=2026-12&category=" + food + "&tag=" + trip.ID + "&q=flight",
			wantTotal: 10000,
			want:      []string{"flight"},
			notWant:   []string{"taxi", "dinner", "lunch", "hotel", "trashed trip"},
			wantCSV:   "/export.csv?category=" + food + "&amp;month=2026-12&amp;q=flight&amp;tag=" + trip.ID,
		},
	}

	for _, lang := range []string{"en", "ta"} {
		tr := e.tr(lang)
		for _, tc := range cases {
			t.Run(lang+"/"+tc.name, func(t *testing.T) {
				e.call(lang, http.MethodGet, tc.path, nil, false, http.StatusOK, func(t testing.TB, _ *http.Response, body string) {
					mustContain(t, body, esc(tr.T("ledger.total_this_filter", "amount", money.Format(tc.wantTotal, money.List))), tc.wantCSV)
					mustContain(t, body, tc.want...)
					mustNotContain(t, body, tc.notWant...)
				})
			})
		}
	}

	// Empty filter result reuses ledger.empty.
	for _, lang := range []string{"en", "ta"} {
		tr := e.tr(lang)
		e.call(lang, http.MethodGet, "/ledger?month=2026-12&category="+transport+"&tag="+trip.ID+"&q=flight", nil, false, http.StatusOK, func(t testing.TB, _ *http.Response, body string) {
			mustContain(t, body, esc(tr.T("ledger.empty")), esc(tr.T("ledger.total_this_filter", "amount", money.Format(0, money.List))))
			mustNotContain(t, body, `class="expense-row"`)
		})
	}

	// htmx filter submit swaps #ledger-results with tag total and export URL.
	runLang(t, e.app, "htmx filter submit with tag", langCall{
		method: http.MethodGet,
		url:    "/ledger?month=2026-12&tag=" + trip.ID,
		status: http.StatusOK,
		cookie: e.cookie("en"),
		headers: map[string]string{
			"HX-Request": "true",
			"HX-Target":  "ledger-results",
		},
		check: func(t testing.TB, _ *http.Response, body string) {
			mustContain(t, body, "Total this filter: ₹300", "/export.csv?month=2026-12&amp;tag="+trip.ID, "flight", "taxi")
			mustNotContain(t, body, "dinner", "trashed trip", "<html")
		},
	})
}

func TestLedgerFilterTagExportCSVHandler(t *testing.T) {
	e := newTagEnv(t)
	food := e.foodID()
	transport := getSeededCategoryID(t, e.app, e.acc, "Transport")
	trip := e.createTag("Trip")
	_ = e.createTag("Office")

	addEntry(t, e.app, e.acc, e.user, ledger.Input{Amount: "100", CategoryID: food, OccurredOn: "2026-12-04", Note: "flight", Tags: []string{"Trip"}})
	addEntry(t, e.app, e.acc, e.user, ledger.Input{Amount: "200", CategoryID: transport, OccurredOn: "2026-12-05", Note: "taxi", Tags: []string{"Trip", "Office"}})
	addEntry(t, e.app, e.acc, e.user, ledger.Input{Amount: "400", CategoryID: food, OccurredOn: "2026-12-06", Note: "dinner", Tags: []string{"Office"}})
	addEntry(t, e.app, e.acc, e.user, ledger.Input{Amount: "300", CategoryID: food, OccurredOn: "2026-11-20", Note: "hotel", Tags: []string{"Trip"}})
	trashed, err := e.svc.Create(t.Context(), e.acc, e.user, ledger.Input{Amount: "999", CategoryID: food, OccurredOn: "2026-12-08", Note: "trashed trip", Tags: []string{"Trip"}})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := e.svc.SoftDelete(t.Context(), e.acc, trashed.ID); err != nil {
		t.Fatal(err)
	}

	otherAcc, _ := createSecondAccountUser(t, e.app)
	foreignTag, err := e.svc.CreateTag(t.Context(), otherAcc, "ForeignTag")
	if err != nil {
		t.Fatal(err)
	}

	e.call("en", http.MethodGet, "/export.csv?month=2026-12&tag="+trip.ID, nil, false, http.StatusOK, func(t testing.TB, _ *http.Response, body string) {
		rows := parseExportRows(t, body)
		if len(rows) != 2 || rows[0][4] != "taxi" || rows[1][4] != "flight" {
			t.Fatalf("dec+tag csv rows = %q, want [taxi, flight]", rows)
		}
	})

	e.call("en", http.MethodGet, "/export.csv?month=all&tag="+trip.ID, nil, false, http.StatusOK, func(t testing.TB, _ *http.Response, body string) {
		rows := parseExportRows(t, body)
		if len(rows) != 3 || rows[0][4] != "taxi" || rows[1][4] != "flight" || rows[2][4] != "hotel" {
			t.Fatalf("all+tag csv rows = %q, want [taxi, flight, hotel]", rows)
		}
	})

	e.call("en", http.MethodGet, "/export.csv?month=2026-12&category="+food+"&tag="+trip.ID+"&q=fli", nil, false, http.StatusOK, func(t testing.TB, _ *http.Response, body string) {
		rows := parseExportRows(t, body)
		if len(rows) != 1 || rows[0][4] != "flight" {
			t.Fatalf("combined csv rows = %q, want [flight]", rows)
		}
	})

	// Foreign/unknown tag ID in /export.csv normalizes to "All" (exports all 3 active dec entries of this account, never trashed).
	for _, bad := range []string{"unknown-id", foreignTag.ID} {
		e.call("en", http.MethodGet, "/export.csv?month=2026-12&tag="+bad, nil, false, http.StatusOK, func(t testing.TB, _ *http.Response, body string) {
			rows := parseExportRows(t, body)
			if len(rows) != 3 {
				t.Fatalf("bad tag %q csv rows = %d (%q), want 3", bad, len(rows), rows)
			}
			mustNotContain(t, body, "trashed trip")
		})
	}
}

func TestLedgerFilterTagLoadMorePaging(t *testing.T) {
	e := newTagEnv(t)
	food := e.foodID()
	trip := e.createTag("Trip")

	// Seed 27 active tagged entries (₹100 each = ₹2,700), 3 untagged entries (₹500 each), and 1 trashed tagged entry (₹999).
	for i := 1; i <= 27; i++ {
		day := (i % 20) + 1
		addEntry(t, e.app, e.acc, e.user, ledger.Input{
			Amount:     "100",
			CategoryID: food,
			OccurredOn: fmt.Sprintf("2026-12-%02d", day),
			Note:       fmt.Sprintf("trip-item-%02d", i),
			Tags:       []string{"Trip"},
		})
	}
	for i := 1; i <= 3; i++ {
		addEntry(t, e.app, e.acc, e.user, ledger.Input{
			Amount:     "500",
			CategoryID: food,
			OccurredOn: "2026-12-22",
			Note:       fmt.Sprintf("untagged-%02d", i),
		})
	}
	trashed, err := e.svc.Create(t.Context(), e.acc, e.user, ledger.Input{
		Amount:     "999",
		CategoryID: food,
		OccurredOn: "2026-12-23",
		Note:       "trashed-trip-row",
		Tags:       []string{"Trip"},
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := e.svc.SoftDelete(t.Context(), e.acc, trashed.ID); err != nil {
		t.Fatal(err)
	}

	var loadMoreURL string
	loadMoreRe := regexp.MustCompile(`hx-get="([^"]+)"`)

	e.call("en", http.MethodGet, "/ledger?month=2026-12&tag="+trip.ID, nil, false, http.StatusOK, func(t testing.TB, _ *http.Response, body string) {
		mustContain(t, body, "Total this filter: ₹2,700", "Load more")
		mustNotContain(t, body, "untagged-01", "trashed-trip-row")
		if got := strings.Count(body, `class="expense-row"`); got != 25 {
			t.Errorf("page 1 rendered %d rows, want 25", got)
		}
		idx := strings.Index(body, `id="load-more-wrap"`)
		if idx < 0 {
			t.Fatal("missing load-more-wrap")
		}
		m := loadMoreRe.FindStringSubmatch(body[idx:])
		if len(m) < 2 {
			t.Fatal("missing hx-get in load-more-wrap")
		}
		loadMoreURL = strings.ReplaceAll(m[1], "&amp;", "&")
		u, err := url.Parse(loadMoreURL)
		if err != nil {
			t.Fatal(err)
		}
		if u.Query().Get("tag") != trip.ID {
			t.Errorf("LoadMoreURL tag = %q, want %q", u.Query().Get("tag"), trip.ID)
		}
	})

	// Page 2 via htmx Load more returns the remaining 2 tagged entries and no Load more button.
	e.call("en", http.MethodGet, loadMoreURL, nil, true, http.StatusOK, func(t testing.TB, _ *http.Response, body string) {
		if got := strings.Count(body, `class="expense-row"`); got != 2 {
			t.Errorf("page 2 rendered %d rows, want 2", got)
		}
		mustNotContain(t, body, `id="load-more-wrap"`, "Load more", "untagged-01", "trashed-trip-row")
	})
}

func TestLedgerFilterTagUnknownDeletedForeignShowsAll(t *testing.T) {
	e := newTagEnv(t)
	food := e.foodID()
	keep := e.createTag("Keep")
	oldTag := e.createTag("OldTag")

	addEntry(t, e.app, e.acc, e.user, ledger.Input{Amount: "150", CategoryID: food, OccurredOn: "2026-12-04", Note: "keep-note", Tags: []string{"Keep"}})
	addEntry(t, e.app, e.acc, e.user, ledger.Input{Amount: "250", CategoryID: food, OccurredOn: "2026-12-05", Note: "old-note", Tags: []string{"OldTag"}})
	if _, err := e.svc.DeleteTag(t.Context(), e.acc, oldTag.ID); err != nil {
		t.Fatal(err)
	}

	otherAcc, _ := createSecondAccountUser(t, e.app)
	foreignTag, err := e.svc.CreateTag(t.Context(), otherAcc, "SecretForeignTag")
	if err != nil {
		t.Fatal(err)
	}
	otherCat, err := e.svc.CreateCategory(t.Context(), otherAcc, "Food & Dining")
	if err != nil {
		t.Fatal(err)
	}
	usrB, err := e.app.FindFirstRecordByFilter("users", "account = {:acc}", map[string]any{"acc": otherAcc})
	if err != nil {
		t.Fatal(err)
	}
	addEntry(t, e.app, otherAcc, usrB.Id, ledger.Input{Amount: "888", CategoryID: otherCat.ID, OccurredOn: "2026-12-05", Note: "foreign-expense", Tags: []string{"SecretForeignTag"}})

	for _, tc := range []struct {
		name string
		tag  string
	}{
		{"unknown", "not-a-tag-id"},
		{"deleted", oldTag.ID},
		{"foreign", foreignTag.ID},
	} {
		t.Run(tc.name, func(t *testing.T) {
			e.call("en", http.MethodGet, "/ledger?month=2026-12&tag="+tc.tag, nil, false, http.StatusOK, func(t testing.TB, _ *http.Response, body string) {
				mustContain(t, body, "keep-note", "old-note", "Total this filter: ₹400")
				mustNotContain(t, body, "SecretForeignTag", "foreign-expense", "&amp;tag=", "tag="+tc.tag)
				sel := tagSelectHTML(t, body)
				mustContain(t, optionTag(t, sel, ""), " selected")
				mustNotContain(t, optionTag(t, sel, keep.ID), "selected")
				mustNotContain(t, sel, foreignTag.ID, oldTag.ID)
			})
		})
	}
}

func TestLedgerFilterTagTotalOOBRefresh(t *testing.T) {
	e := newTagEnv(t)
	food := e.foodID()
	trip := e.createTag("Trip")
	_ = e.createTag("Other")

	today := e.svc.Today()
	curMonth := e.svc.CurrentMonth()

	e1, err := e.svc.Create(t.Context(), e.acc, e.user, ledger.Input{Amount: "100", CategoryID: food, OccurredOn: today, Note: "trip-1", Tags: []string{"Trip"}})
	if err != nil {
		t.Fatal(err)
	}
	addEntry(t, e.app, e.acc, e.user, ledger.Input{Amount: "250", CategoryID: food, OccurredOn: today, Note: "trip-2", Tags: []string{"Trip"}})
	addEntry(t, e.app, e.acc, e.user, ledger.Input{Amount: "500", CategoryID: food, OccurredOn: today, Note: "other-only", Tags: []string{"Other"}})

	filteredURL := fmt.Sprintf("http://127.0.0.1:8090/ledger?month=%s&tag=%s", curMonth, trip.ID)

	// PUT updates amount 100 -> 175 -> filtered tag total becomes ₹425 (175+250).
	editForm := url.Values{
		"amount":      {"175"},
		"category_id": {food},
		"occurred_on": {today},
		"note":        {"trip-1"},
		"tags":        {"Trip"},
	}
	runLang(t, e.app, "PUT OOB total with tag", langCall{
		method: http.MethodPut,
		url:    "/expenses/" + e1.ID,
		cookie: e.cookie("en"),
		form:   editForm,
		headers: map[string]string{
			"HX-Request":     "true",
			"HX-Current-URL": filteredURL,
		},
		status: http.StatusOK,
		check: func(t testing.TB, _ *http.Response, body string) {
			mustContain(t, body, `<p id="ledger-total" class="ledger-total" hx-swap-oob="true">Total this filter: ₹425</p>`)
		},
	})

	// DELETE moves e1 to Trash -> filtered tag total becomes ₹250.
	runLang(t, e.app, "DELETE OOB total with tag", langCall{
		method: http.MethodDelete,
		url:    "/expenses/" + e1.ID,
		cookie: e.cookie("en"),
		headers: map[string]string{
			"HX-Request":     "true",
			"HX-Current-URL": filteredURL,
		},
		status: http.StatusOK,
		check: func(t testing.TB, _ *http.Response, body string) {
			mustContain(t, body, `<p id="ledger-total" class="ledger-total" hx-swap-oob="true">Total this filter: ₹250</p>`)
		},
	})

	// POST restore brings e1 back -> filtered tag total returns to ₹425.
	runLang(t, e.app, "POST restore OOB total with tag", langCall{
		method: http.MethodPost,
		url:    "/expenses/" + e1.ID + "/restore",
		cookie: e.cookie("en"),
		headers: map[string]string{
			"HX-Request":     "true",
			"HX-Current-URL": filteredURL,
		},
		status: http.StatusOK,
		check: func(t testing.TB, _ *http.Response, body string) {
			mustContain(t, body, `<p id="ledger-total" class="ledger-total" hx-swap-oob="true">Total this filter: ₹425</p>`)
		},
	})
}

func TestLedgerDateRangeFilterCombinationsAndExport(t *testing.T) {
	e := newTagEnv(t)
	food := e.foodID()
	transport := getSeededCategoryID(t, e.app, e.acc, "Transport")
	trip := e.createTag("Trip")
	_ = e.createTag("Office")

	addEntry(t, e.app, e.acc, e.user, ledger.Input{Amount: "100", CategoryID: food, OccurredOn: "2026-10-15", Note: "oct-meal", Tags: []string{"Trip"}})
	addEntry(t, e.app, e.acc, e.user, ledger.Input{Amount: "200", CategoryID: transport, OccurredOn: "2026-11-10", Note: "nov-taxi", Tags: []string{"Trip"}})
	addEntry(t, e.app, e.acc, e.user, ledger.Input{Amount: "300", CategoryID: food, OccurredOn: "2026-12-05", Note: "dec-lunch", Tags: []string{"Office"}})
	addEntry(t, e.app, e.acc, e.user, ledger.Input{Amount: "400", CategoryID: food, OccurredOn: "2026-12-20", Note: "dec-flight", Tags: []string{"Trip"}})

	trashed, err := e.svc.Create(t.Context(), e.acc, e.user, ledger.Input{Amount: "999", CategoryID: food, OccurredOn: "2026-11-20", Note: "trashed-range-row", Tags: []string{"Trip"}})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := e.svc.SoftDelete(t.Context(), e.acc, trashed.ID); err != nil {
		t.Fatal(err)
	}

	otherAcc, _ := createSecondAccountUser(t, e.app)
	otherCat, err := e.svc.CreateCategory(t.Context(), otherAcc, "Food & Dining")
	if err != nil {
		t.Fatal(err)
	}
	usrB, err := e.app.FindFirstRecordByFilter("users", "account = {:acc}", map[string]any{"acc": otherAcc})
	if err != nil {
		t.Fatal(err)
	}
	addEntry(t, e.app, otherAcc, usrB.Id, ledger.Input{Amount: "888", CategoryID: otherCat.ID, OccurredOn: "2026-11-20", Note: "foreign-range-row"})

	cases := []struct {
		name       string
		path       string
		wantTotal  int64
		want       []string
		notWant    []string
		wantExport string
		wantFrom   string
		wantTo     string
	}{
		{
			name:       "both from and to (ignores month)",
			path:       "/ledger?month=2025-01&from=2026-11-10&to=2026-12-05",
			wantTotal:  50000,
			want:       []string{"nov-taxi", "dec-lunch"},
			notWant:    []string{"oct-meal", "dec-flight", "trashed-range-row", "foreign-range-row"},
			wantExport: "/export.csv?from=2026-11-10&amp;to=2026-12-05",
			wantFrom:   "2026-11-10",
			wantTo:     "2026-12-05",
		},
		{
			name:       "from only",
			path:       "/ledger?from=2026-12-05",
			wantTotal:  70000,
			want:       []string{"dec-lunch", "dec-flight"},
			notWant:    []string{"oct-meal", "nov-taxi", "trashed-range-row", "foreign-range-row"},
			wantExport: "/export.csv?from=2026-12-05",
			wantFrom:   "2026-12-05",
		},
		{
			name:       "to only",
			path:       "/ledger?to=2026-11-10",
			wantTotal:  30000,
			want:       []string{"oct-meal", "nov-taxi"},
			notWant:    []string{"dec-lunch", "dec-flight", "trashed-range-row", "foreign-range-row"},
			wantExport: "/export.csv?to=2026-11-10",
			wantTo:     "2026-11-10",
		},
		{
			name:       "range with category, tag, and search",
			path:       "/ledger?from=2026-10-01&to=2026-12-31&category=" + food + "&tag=" + trip.ID + "&q=flight",
			wantTotal:  40000,
			want:       []string{"dec-flight"},
			notWant:    []string{"oct-meal", "nov-taxi", "dec-lunch", "trashed-range-row", "foreign-range-row"},
			wantExport: "/export.csv?category=" + food + "&amp;from=2026-10-01&amp;q=flight&amp;tag=" + trip.ID + "&amp;to=2026-12-31",
			wantFrom:   "2026-10-01",
			wantTo:     "2026-12-31",
		},
		{
			name:       "month only when no range is set",
			path:       "/ledger?month=2026-11",
			wantTotal:  20000,
			want:       []string{"nov-taxi"},
			notWant:    []string{"oct-meal", "dec-lunch", "dec-flight", "trashed-range-row", "foreign-range-row"},
			wantExport: "/export.csv?month=2026-11",
		},
	}

	for _, lang := range []string{"en", "ta"} {
		tr := e.tr(lang)
		for _, tc := range cases {
			t.Run(lang+"/"+tc.name, func(t *testing.T) {
				// Plain request.
				e.call(lang, http.MethodGet, tc.path, nil, false, http.StatusOK, func(t testing.TB, _ *http.Response, body string) {
					mustContain(t, body,
						esc(tr.T("ledger.filter_range")),
						esc(tr.T("ledger.filter_from")),
						esc(tr.T("ledger.filter_to")),
						esc(tr.T("ledger.range_hint")),
						esc(tr.T("ledger.total_this_filter", "amount", money.Format(tc.wantTotal, money.List))),
						tc.wantExport,
						`id="filter-from"`,
						`id="filter-to"`,
						`value="`+tc.wantFrom+`"`,
						`value="`+tc.wantTo+`"`,
					)
					mustContain(t, body, tc.want...)
					mustNotContain(t, body, tc.notWant...)
				})

				// htmx filter submit targeting #ledger-results.
				runLang(t, e.app, lang+" htmx "+tc.name, langCall{
					method: http.MethodGet,
					url:    tc.path,
					cookie: e.cookie(lang),
					headers: map[string]string{
						"HX-Request": "true",
						"HX-Target":  "ledger-results",
					},
					status: http.StatusOK,
					check: func(t testing.TB, _ *http.Response, body string) {
						mustContain(t, body,
							esc(tr.T("ledger.total_this_filter", "amount", money.Format(tc.wantTotal, money.List))),
							tc.wantExport,
							`id="ledger-range-fields" class="filter-range" hx-swap-oob="true"`,
						)
						mustContain(t, body, tc.want...)
						mustNotContain(t, body, tc.notWant...)
						mustNotContain(t, body, "<html")
					},
				})
			})
		}
	}

	// Export CSV handler follows range and names files properly.
	datePart := `\d{4}-\d{2}-\d{2}`
	exportCases := []struct {
		name     string
		url      string
		wantCD   *regexp.Regexp
		wantNote []string
	}{
		{
			name:     "both ends",
			url:      "/export.csv?from=2026-11-10&to=2026-12-05",
			wantCD:   regexp.MustCompile(`^attachment; filename="nidhi-seermai-2026-11-10-to-2026-12-05-` + datePart + `\.csv"$`),
			wantNote: []string{"dec-lunch", "nov-taxi"},
		},
		{
			name:     "from only",
			url:      "/export.csv?from=2026-12-05",
			wantCD:   regexp.MustCompile(`^attachment; filename="nidhi-seermai-from-2026-12-05-` + datePart + `\.csv"$`),
			wantNote: []string{"dec-flight", "dec-lunch"},
		},
		{
			name:     "to only",
			url:      "/export.csv?to=2026-11-10",
			wantCD:   regexp.MustCompile(`^attachment; filename="nidhi-seermai-to-2026-11-10-` + datePart + `\.csv"$`),
			wantNote: []string{"nov-taxi", "oct-meal"},
		},
	}
	for _, tc := range exportCases {
		t.Run("export_"+tc.name, func(t *testing.T) {
			e.call("en", http.MethodGet, tc.url, nil, false, http.StatusOK, func(t testing.TB, res *http.Response, body string) {
				if got := res.Header.Get("Content-Disposition"); !tc.wantCD.MatchString(got) {
					t.Errorf("Content-Disposition = %q, want match %s", got, tc.wantCD)
				}
				rows := parseExportRows(t, body)
				if len(rows) != len(tc.wantNote) {
					t.Fatalf("export rows = %q, want %d rows", rows, len(tc.wantNote))
				}
				for i, n := range tc.wantNote {
					if rows[i][4] != n {
						t.Errorf("row %d note = %q, want %q", i, rows[i][4], n)
					}
				}
				mustNotContain(t, body, "trashed-range-row", "foreign-range-row")
			})
		})
	}

	// Invalid range on /export.csv returns 422 with translated error instead of a broken CSV.
	e.call("en", http.MethodGet, "/export.csv?from=2026-12-10&to=2026-12-01", nil, false, http.StatusUnprocessableEntity, func(t testing.TB, _ *http.Response, body string) {
		mustContain(t, body, "The From date must not be after the To date.")
	})
}

func TestLedgerDateRangeErrorsKeepTypedAndPreviousResult(t *testing.T) {
	e := newTagEnv(t)
	food := e.foodID()

	// Seed a valid November expense and a valid December expense.
	addEntry(t, e.app, e.acc, e.user, ledger.Input{Amount: "150", CategoryID: food, OccurredOn: "2026-11-10", Note: "prev-valid-nov"})
	addEntry(t, e.app, e.acc, e.user, ledger.Input{Amount: "250", CategoryID: food, OccurredOn: "2026-12-05", Note: "fallback-dec"})

	errCases := []struct {
		name        string
		from        string
		to          string
		key         string
		invalidFrom bool
		invalidTo   bool
	}{
		{"from invalid", "2026-02-30", "2026-12-31", "error.range.from_invalid", true, false},
		{"to invalid", "2026-01-01", "not-a-date", "error.range.to_invalid", false, true},
		{"from after to", "2026-12-10", "2026-12-01", "error.range.order", true, true},
		{"too wide 1097 days", "2023-01-01", "2026-01-01", "error.range.too_wide", true, true},
	}

	for _, lang := range []string{"en", "ta"} {
		tr := e.tr(lang)
		for _, tc := range errCases {
			t.Run(lang+"/plain/"+tc.name, func(t *testing.T) {
				q := url.Values{
					"month": {"2026-12"},
					"from":  {tc.from},
					"to":    {tc.to},
				}
				// Plain GET with Referer pointing to previous valid November view keeps prev-valid-nov.
				runLang(t, e.app, lang+" plain error "+tc.name, langCall{
					method: http.MethodGet,
					url:    "/ledger?" + q.Encode(),
					cookie: e.cookie(lang),
					headers: map[string]string{
						"Referer": "/ledger?from=2026-11-01&to=2026-11-30",
					},
					status: http.StatusUnprocessableEntity,
					check: func(t testing.TB, _ *http.Response, body string) {
						mustContain(t, body,
							esc(tr.T(tc.key)),
							`id="filter-from"`,
							`id="filter-to"`,
							`value="`+tc.from+`"`,
							`value="`+tc.to+`"`,
							"prev-valid-nov",
						)
						mustNotContain(t, body, "fallback-dec")
					},
				})

				// Plain GET without Referer falls back to submitted month (2026-12) instead of empty/500.
				runLang(t, e.app, lang+" plain fallback "+tc.name, langCall{
					method: http.MethodGet,
					url:    "/ledger?" + q.Encode(),
					cookie: e.cookie(lang),
					status: http.StatusUnprocessableEntity,
					check: func(t testing.TB, _ *http.Response, body string) {
						mustContain(t, body,
							esc(tr.T(tc.key)),
							`value="`+tc.from+`"`,
							`value="`+tc.to+`"`,
							"fallback-dec",
						)
					},
				})
			})

			t.Run(lang+"/htmx/"+tc.name, func(t *testing.T) {
				q := url.Values{
					"month": {"2026-12"},
					"from":  {tc.from},
					"to":    {tc.to},
				}
				runLang(t, e.app, lang+" htmx error "+tc.name, langCall{
					method: http.MethodGet,
					url:    "/ledger?" + q.Encode(),
					cookie: e.cookie(lang),
					headers: map[string]string{
						"HX-Request": "true",
						"HX-Target":  "ledger-results",
					},
					status: http.StatusUnprocessableEntity,
					check: func(t testing.TB, res *http.Response, body string) {
						if got := res.Header.Get("HX-Retarget"); got != "#ledger-range-fields" {
							t.Errorf("HX-Retarget = %q, want #ledger-range-fields", got)
						}
						if got := res.Header.Get("HX-Reswap"); got != "outerHTML" {
							t.Errorf("HX-Reswap = %q, want outerHTML", got)
						}
						if got := res.Header.Get("HX-Push-Url"); got != "false" {
							t.Errorf("HX-Push-Url = %q, want false", got)
						}
						mustContain(t, body,
							esc(tr.T(tc.key)),
							`value="`+tc.from+`"`,
							`value="`+tc.to+`"`,
						)
						if tc.invalidFrom && !strings.Contains(body, `id="filter-from"`) {
							t.Errorf("missing filter-from in %s", body)
						}
						if tc.invalidTo && !strings.Contains(body, `id="filter-to"`) {
							t.Errorf("missing filter-to in %s", body)
						}
					},
				})
			})
		}
	}

	// 1,096 days inclusive is accepted.
	e.call("en", http.MethodGet, "/ledger?from=2023-01-01&to=2025-12-31", nil, false, http.StatusOK, func(t testing.TB, _ *http.Response, body string) {
		mustNotContain(t, body, `id="ledger-range-error"`)
	})
}

func TestLedgerDateRangeLoadMoreAndOOBTotal(t *testing.T) {
	e := newTagEnv(t)
	food := e.foodID()

	// Seed 28 entries across 2026-10 and 2026-11 (with shared dates).
	for i := 1; i <= 28; i++ {
		month := "2026-10"
		if i > 14 {
			month = "2026-11"
		}
		day := (i % 7) + 10
		addEntry(t, e.app, e.acc, e.user, ledger.Input{
			Amount:     "100",
			CategoryID: food,
			OccurredOn: fmt.Sprintf("%s-%02d", month, day),
			Note:       fmt.Sprintf("range-page-%02d", i),
		})
	}
	// Entry outside range + trashed entry inside range.
	addEntry(t, e.app, e.acc, e.user, ledger.Input{Amount: "500", CategoryID: food, OccurredOn: "2026-12-01", Note: "outside-range"})
	trashed, err := e.svc.Create(t.Context(), e.acc, e.user, ledger.Input{Amount: "999", CategoryID: food, OccurredOn: "2026-11-12", Note: "trashed-range"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := e.svc.SoftDelete(t.Context(), e.acc, trashed.ID); err != nil {
		t.Fatal(err)
	}

	var loadMoreURL string
	loadMoreRe := regexp.MustCompile(`hx-get="([^"]+)"`)

	e.call("en", http.MethodGet, "/ledger?from=2026-10-01&to=2026-11-30", nil, false, http.StatusOK, func(t testing.TB, _ *http.Response, body string) {
		mustContain(t, body, "Total this filter: ₹2,800", "Load more")
		mustNotContain(t, body, "outside-range", "trashed-range")
		if got := strings.Count(body, `class="expense-row"`); got != 25 {
			t.Errorf("page 1 rendered %d rows, want 25", got)
		}
		idx := strings.Index(body, `id="load-more-wrap"`)
		if idx < 0 {
			t.Fatal("missing load-more-wrap")
		}
		m := loadMoreRe.FindStringSubmatch(body[idx:])
		if len(m) < 2 {
			t.Fatal("missing hx-get on load-more")
		}
		loadMoreURL = strings.ReplaceAll(m[1], "&amp;", "&")
		u, err := url.Parse(loadMoreURL)
		if err != nil {
			t.Fatal(err)
		}
		if u.Query().Get("from") != "2026-10-01" || u.Query().Get("to") != "2026-11-30" {
			t.Errorf("LoadMoreURL range = (%q, %q), want (2026-10-01, 2026-11-30)", u.Query().Get("from"), u.Query().Get("to"))
		}
	})

	// Page 2 via htmx Load more renders remaining 3 rows.
	e.call("en", http.MethodGet, loadMoreURL, nil, true, http.StatusOK, func(t testing.TB, _ *http.Response, body string) {
		if got := strings.Count(body, `class="expense-row"`); got != 3 {
			t.Errorf("page 2 rendered %d rows, want 3", got)
		}
		mustNotContain(t, body, `id="load-more-wrap"`, "Load more", "outside-range", "trashed-range")
	})

	// Plain non-HTMX Load more also works.
	e.call("en", http.MethodGet, loadMoreURL, nil, false, http.StatusOK, func(t testing.TB, _ *http.Response, body string) {
		if got := strings.Count(body, `class="expense-row"`); got != 3 {
			t.Errorf("plain page 2 rendered %d rows, want 3", got)
		}
		mustContain(t, body, "Total this filter: ₹2,800")
	})

	// OOB total refresh on PUT when HX-Current-URL carries a date range.
	target, err := e.svc.Create(t.Context(), e.acc, e.user, ledger.Input{Amount: "100", CategoryID: food, OccurredOn: "2026-11-15", Note: "oob-range-item"})
	if err != nil {
		t.Fatal(err)
	}
	rangeURL := "http://127.0.0.1:8090/ledger?from=2026-10-01&to=2026-11-30"
	runLang(t, e.app, "PUT OOB total with date range", langCall{
		method: http.MethodPut,
		url:    "/expenses/" + target.ID,
		cookie: e.cookie("en"),
		form: url.Values{
			"amount":      {"250"},
			"category_id": {food},
			"occurred_on": {"2026-11-15"},
			"note":        {"oob-range-item"},
		},
		headers: map[string]string{
			"HX-Request":     "true",
			"HX-Current-URL": rangeURL,
		},
		status: http.StatusOK,
		check: func(t testing.TB, _ *http.Response, body string) {
			mustContain(t, body, `<p id="ledger-total" class="ledger-total" hx-swap-oob="true">Total this filter: ₹3,050</p>`)
		},
	})
}
