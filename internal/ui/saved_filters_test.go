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

	"github.com/vteial/nidhi-seermai/internal/i18n"
	"github.com/vteial/nidhi-seermai/internal/ledger"
	"github.com/vteial/nidhi-seermai/internal/money"
	"github.com/vteial/nidhi-seermai/internal/seed"
	"github.com/vteial/nidhi-seermai/internal/ui"
)

type savedFilterEnv struct {
	t      *testing.T
	app    *tests.TestApp
	svc    *ledger.Service
	acc    string
	user   string
	tok    string
	logs   *syncBuffer
	bundle *i18n.Bundle
}

func newSavedFilterEnv(t *testing.T, now time.Time) *savedFilterEnv {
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
	return &savedFilterEnv{
		t:      t,
		app:    app,
		svc:    ledger.New(app, loc).WithNow(nowFn),
		acc:    acc,
		user:   user.Id,
		tok:    tok,
		logs:   logs,
		bundle: bundle,
	}
}

func (e *savedFilterEnv) tr(lang string) *i18n.Translator { return e.bundle.Translator(lang) }

func (e *savedFilterEnv) cookie(lang string) string {
	return ui.SessionCookieName + "=" + e.tok + "; lang=" + lang
}

func (e *savedFilterEnv) call(lang, method, path string, form url.Values, htmx bool, status int, check func(t testing.TB, res *http.Response, body string)) {
	e.t.Helper()
	call := langCall{method: method, url: path, status: status, cookie: e.cookie(lang), form: form, check: check}
	if htmx {
		call.headers = map[string]string{"HX-Request": "true"}
	}
	runLang(e.t, e.app, lang+" "+method+" "+path, call)
}

func (e *savedFilterEnv) foodID() string {
	return getSeededCategoryID(e.t, e.app, e.acc, "Food & Dining")
}

func periodSelectHTML(t testing.TB, body string) string {
	t.Helper()
	re := regexp.MustCompile(`(?s)<select id="saved-filter-period" name="period">.*?</select>`)
	m := re.FindString(body)
	if m == "" {
		t.Fatalf("saved-filter-period select not found in:\n%s", body)
	}
	return m
}

func TestLedgerSavedFiltersEmptyAndControlsEnAndTa(t *testing.T) {
	now := time.Date(2026, time.December, 9, 10, 0, 0, 0, ist(t))
	e := newSavedFilterEnv(t, now)

	for _, lang := range []string{"en", "ta"} {
		tr := e.tr(lang)
		e.call(lang, http.MethodGet, "/ledger?month=2026-12", nil, false, http.StatusOK, func(t testing.TB, _ *http.Response, body string) {
			mustContain(t, body,
				`id="saved-filter-form"`,
				`<label for="saved-filter-name">`+esc(tr.T("ledger.saved_name_label"))+"</label>",
				`<label for="saved-filter-period">`+esc(tr.T("ledger.saved_period_label"))+"</label>",
				esc(tr.T("ledger.saved_save")),
				esc(tr.T("ledger.saved_heading")),
				esc(tr.T("ledger.saved_empty")),
			)
			sel := periodSelectHTML(t, body)
			// Order: As shown above (selected), This month, Last month, Last 30 days, Last 90 days, This year.
			opts := []struct {
				val  string
				text string
			}{
				{"", tr.T("ledger.saved_period_asis")},
				{"this_month", tr.T("ledger.period_this_month")},
				{"last_month", tr.T("ledger.period_last_month")},
				{"last_30", tr.T("ledger.period_last_30")},
				{"last_90", tr.T("ledger.period_last_90")},
				{"this_year", tr.T("ledger.period_this_year")},
			}
			prevIdx := -1
			for _, o := range opts {
				idx := strings.Index(sel, `value="`+o.val+`"`)
				if idx < 0 {
					t.Fatalf("option %q missing in %s", o.val, sel)
				}
				if idx <= prevIdx {
					t.Errorf("option %q out of order in %s", o.val, sel)
				}
				prevIdx = idx
				mustContain(t, sel, esc(o.text))
			}
			mustContain(t, optionTag(t, sel, ""), "selected")

			if lang == "en" && hasTamil(body) {
				t.Error("English /ledger contains Tamil text")
			}
			if lang == "ta" {
				assertLocalized(t, enKeys(t), body, true)
			}
		})
	}
}

func TestSavedFilterSaveEachPeriodPlainAndHTMX(t *testing.T) {
	now := time.Date(2026, time.December, 9, 10, 0, 0, 0, ist(t))
	e := newSavedFilterEnv(t, now)
	food := e.foodID()
	tag, err := e.svc.CreateTag(t.Context(), e.acc, "Trip")
	if err != nil {
		t.Fatal(err)
	}

	// 1. Plain POST "As shown above" with From & To -> 303 redirect back with same query.
	e.call("en", http.MethodPost, "/filters", url.Values{
		"name":     {"Nov Range"},
		"period":   {""},
		"from":     {"2026-11-01"},
		"to":       {"2026-11-20"},
		"category": {food},
		"tag":      {tag.ID},
		"q":        {"taxi"},
	}, false, http.StatusSeeOther, func(t testing.TB, res *http.Response, _ string) {
		loc := res.Header.Get("Location")
		u, err := url.Parse(loc)
		if err != nil {
			t.Fatal(err)
		}
		if u.Path != "/ledger" || u.Query().Get("from") != "2026-11-01" || u.Query().Get("to") != "2026-11-20" ||
			u.Query().Get("category") != food || u.Query().Get("tag") != tag.ID || u.Query().Get("q") != "taxi" {
			t.Errorf("unexpected redirect Location = %q", loc)
		}
	})

	// 2. "As shown above" with no From/To saves the selected month (leap Feb 2024) as fixed range.
	e.call("en", http.MethodPost, "/filters", url.Values{
		"name":   {"Leap Feb"},
		"period": {""},
		"month":  {"2024-02"},
	}, false, http.StatusSeeOther, func(t testing.TB, res *http.Response, _ string) {
		if got := res.Header.Get("Location"); got != "/ledger?month=2024-02" {
			t.Errorf("Location = %q, want /ledger?month=2024-02", got)
		}
	})

	// 3. One-sided ranges via As shown above.
	e.call("en", http.MethodPost, "/filters", url.Values{
		"name":   {"Open End"},
		"period": {""},
		"from":   {"2026-10-01"},
	}, false, http.StatusSeeOther, nil)
	e.call("en", http.MethodPost, "/filters", url.Values{
		"name":   {"Open Start"},
		"period": {""},
		"to":     {"2026-12-31"},
	}, false, http.StatusSeeOther, nil)

	// 4. All 5 named periods via HTMX (ignoring screen dates).
	named := []struct {
		period ledger.SavedFilterPeriod
		name   string
		key    string
	}{
		{ledger.PeriodThisMonth, "Current Month", "ledger.period_this_month"},
		{ledger.PeriodLastMonth, "Prev Month", "ledger.period_last_month"},
		{ledger.PeriodLast30, "Rolling 30", "ledger.period_last_30"},
		{ledger.PeriodLast90, "Rolling 90", "ledger.period_last_90"},
		{ledger.PeriodThisYear, "Whole Year", "ledger.period_this_year"},
	}
	for _, tc := range named {
		e.call("en", http.MethodPost, "/filters", url.Values{
			"name":   {tc.name},
			"period": {string(tc.period)},
			"from":   {"2025-01-01"},
			"to":     {"2025-01-31"},
		}, true, http.StatusOK, func(t testing.TB, _ *http.Response, body string) {
			mustContain(t, body,
				`id="saved-filters-list"`,
				`id="ledger-status"`,
				`hx-swap-oob="outerHTML"`,
				esc("Filter saved: "+tc.name+"."),
				esc(tc.name),
			)
		})
	}

	// Verify stored filters and rendered labels in both English and Tamil.
	list, err := e.svc.ListSavedFilters(t.Context(), e.acc)
	if err != nil {
		t.Fatal(err)
	}
	if len(list) != 9 {
		t.Fatalf("saved filter count = %d, want 9", len(list))
	}
	byName := map[string]ledger.SavedFilter{}
	for _, sf := range list {
		byName[sf.Name] = sf
	}
	if sf := byName["Leap Feb"]; sf.Period != ledger.PeriodRange || sf.FromDate != "2024-02-01" || sf.ToDate != "2024-02-29" {
		t.Errorf("Leap Feb stored = %+v", sf)
	}
	if sf := byName["Rolling 30"]; sf.Period != ledger.PeriodLast30 || sf.FromDate != "" || sf.ToDate != "" {
		t.Errorf("Rolling 30 should ignore dates: %+v", sf)
	}

	for _, lang := range []string{"en", "ta"} {
		tr := e.tr(lang)
		e.call(lang, http.MethodGet, "/ledger?month=2026-12", nil, false, http.StatusOK, func(t testing.TB, _ *http.Response, body string) {
			mustContain(t, body,
				esc(tr.T("ledger.period_range_both", "from", "2026-11-01", "to", "2026-11-20")),
				esc(tr.T("ledger.period_range_both", "from", "2024-02-01", "to", "2024-02-29")),
				esc(tr.T("ledger.period_range_from", "from", "2026-10-01")),
				esc(tr.T("ledger.period_range_to", "to", "2026-12-31")),
				esc(tr.T("ledger.period_this_month")),
				esc(tr.T("ledger.period_last_month")),
				esc(tr.T("ledger.period_last_30")),
				esc(tr.T("ledger.period_last_90")),
				esc(tr.T("ledger.period_this_year")),
			)
			mustNotContain(t, body, esc(tr.T("ledger.saved_empty")))
			// Check aria-labels and confirm prompt on a row.
			novID := byName["Nov Range"].ID
			mustContain(t, body,
				`aria-label="`+esc(tr.T("ledger.saved_apply_aria", "name", "Nov Range"))+`"`,
				`aria-label="`+esc(tr.T("ledger.saved_delete_aria", "name", "Nov Range"))+`"`,
				`hx-confirm="`+esc(tr.T("ledger.saved_delete_confirm", "name", "Nov Range"))+`"`,
				`/filters/`+novID+`/apply`,
				`/filters/`+novID+`/delete`,
			)
			if lang == "ta" {
				assertLocalized(t, enKeys(t), body, true)
			}
		})
	}
}

func TestSavedFilterSaveVerifiesForeignCategoryAndTag(t *testing.T) {
	now := time.Date(2026, time.December, 9, 10, 0, 0, 0, ist(t))
	e := newSavedFilterEnv(t, now)

	otherAcc, _ := createSecondAccountUser(t, e.app)
	otherCat, err := e.svc.CreateCategory(t.Context(), otherAcc, "Foreign Secret Cat")
	if err != nil {
		t.Fatal(err)
	}
	otherTag, err := e.svc.CreateTag(t.Context(), otherAcc, "ForeignSecretTag")
	if err != nil {
		t.Fatal(err)
	}

	e.call("en", http.MethodPost, "/filters", url.Values{
		"name":     {"Safe Save"},
		"period":   {"this_month"},
		"category": {otherCat.ID},
		"tag":      {otherTag.ID},
	}, false, http.StatusSeeOther, func(t testing.TB, res *http.Response, _ string) {
		loc := res.Header.Get("Location")
		if strings.Contains(loc, otherCat.ID) || strings.Contains(loc, otherTag.ID) {
			t.Errorf("redirect leaked foreign IDs: %s", loc)
		}
	})

	list, err := e.svc.ListSavedFilters(t.Context(), e.acc)
	if err != nil || len(list) != 1 {
		t.Fatalf("list = (%+v, %v)", list, err)
	}
	if list[0].CategoryID != "" || list[0].TagID != "" {
		t.Errorf("foreign category/tag stored: %+v", list[0])
	}
}

func TestSavedFilterSaveErrorsKeepTypedValues(t *testing.T) {
	now := time.Date(2026, time.December, 9, 10, 0, 0, 0, ist(t))
	e := newSavedFilterEnv(t, now)

	if _, err := e.svc.CreateSavedFilter(t.Context(), e.acc, ledger.SavedFilterInput{
		Name:   "Existing Filter",
		Period: ledger.PeriodThisMonth,
	}); err != nil {
		t.Fatal(err)
	}

	for _, lang := range []string{"en", "ta"} {
		tr := e.tr(lang)
		errCases := []struct {
			name   string
			input  string
			period string
			msg    string
		}{
			{"empty", "   ", "last_30", tr.T("error.saved_filter.required")},
			{"too long", strings.Repeat("x", 41), "last_90", tr.T("error.saved_filter.too_long", "max", ledger.MaxSavedFilterNameLength)},
			{"control char", "bad\nname", "this_year", tr.T("error.saved_filter.invalid")},
			{"duplicate case", "EXISTING FILTER", "last_month", tr.T("error.saved_filter.duplicate")},
		}
		for _, tc := range errCases {
			for _, htmx := range []bool{true, false} {
				e.call(lang, http.MethodPost, "/filters", url.Values{
					"name":   {tc.input},
					"period": {tc.period},
					"month":  {"2026-12"},
				}, htmx, http.StatusUnprocessableEntity, func(t testing.TB, _ *http.Response, body string) {
					mustContain(t, body,
						`aria-invalid="true"`,
						`aria-describedby="saved-filter-name-error"`,
						`<small id="saved-filter-name-error" class="field-error saved-filter-error" role="alert">`+esc(tc.msg)+`</small>`,
						`value="`+esc(tc.input)+`"`,
					)
					sel := periodSelectHTML(t, body)
					mustContain(t, optionTag(t, sel, tc.period), "selected")
					if lang == "ta" {
						assertLocalized(t, enKeys(t), body, !htmx)
					}
				})
			}
		}
	}

	// Fill up to 20 and assert 21st returns limit error.
	for i := 2; i <= ledger.MaxSavedFiltersPerAccount; i++ {
		if _, err := e.svc.CreateSavedFilter(t.Context(), e.acc, ledger.SavedFilterInput{
			Name:   fmt.Sprintf("Slot %02d", i),
			Period: ledger.PeriodThisMonth,
		}); err != nil {
			t.Fatal(err)
		}
	}
	for _, lang := range []string{"en", "ta"} {
		tr := e.tr(lang)
		e.call(lang, http.MethodPost, "/filters", url.Values{
			"name":   {"Filter 21"},
			"period": {"last_30"},
		}, true, http.StatusUnprocessableEntity, func(t testing.TB, _ *http.Response, body string) {
			mustContain(t, body, esc(tr.T("error.saved_filter.limit")), `value="Filter 21"`)
		})
	}
}

func TestSavedFilterApplyResolvesDatesDropsMissingTagKeepsArchivedCategory(t *testing.T) {
	// Set clock to 2026-01-01 00:15 IST (still 2025-12-31 UTC) to also prove APP_TZ.
	istLoc := ist(t)
	now := time.Date(2026, time.January, 1, 0, 15, 0, 0, istLoc)
	e := newSavedFilterEnv(t, now)

	archCat, err := e.svc.CreateCategory(t.Context(), e.acc, "Old Hobby")
	if err != nil {
		t.Fatal(err)
	}
	addEntry(t, e.app, e.acc, e.user, ledger.Input{
		Amount: "150", CategoryID: archCat.ID, OccurredOn: "2025-12-15", Note: "archived-last-month",
	})
	if _, err := e.svc.ArchiveCategory(t.Context(), e.acc, archCat.ID); err != nil {
		t.Fatal(err)
	}

	tempTag, err := e.svc.CreateTag(t.Context(), e.acc, "TempTag")
	if err != nil {
		t.Fatal(err)
	}

	// Save a filter pointing to last_month, archived category, tempTag, and search q.
	sf, err := e.svc.CreateSavedFilter(t.Context(), e.acc, ledger.SavedFilterInput{
		Name:       "Last Month Hobby",
		Period:     ledger.PeriodLastMonth,
		CategoryID: archCat.ID,
		TagID:      tempTag.ID,
		Query:      "archived-last-month",
	})
	if err != nil {
		t.Fatal(err)
	}

	// Delete TempTag after saving; saved_filters holds plain text so it stays intact.
	if _, err := e.svc.DeleteTag(t.Context(), e.acc, tempTag.ID); err != nil {
		t.Fatal(err)
	}

	var appliedURL string
	e.call("en", http.MethodGet, "/filters/"+sf.ID+"/apply", nil, false, http.StatusSeeOther, func(t testing.TB, res *http.Response, _ string) {
		appliedURL = res.Header.Get("Location")
		u, err := url.Parse(appliedURL)
		if err != nil {
			t.Fatal(err)
		}
		q := u.Query()
		if u.Path != "/ledger" ||
			q.Get("from") != "2025-12-01" ||
			q.Get("to") != "2025-12-31" ||
			q.Get("category") != archCat.ID ||
			q.Get("tag") != "" ||
			q.Get("q") != "archived-last-month" {
			t.Errorf("applied redirect = %q, unexpected query %v", appliedURL, q)
		}
	})

	// Following the redirect shows the archived category entry, Tag=All, and resolved dates in From/To.
	e.call("en", http.MethodGet, appliedURL, nil, false, http.StatusOK, func(t testing.TB, _ *http.Response, body string) {
		mustContain(t, body,
			"archived-last-month",
			`value="2025-12-01"`,
			`value="2025-12-31"`,
			`value="archived-last-month"`,
		)
		mustContain(t, optionTag(t, body, archCat.ID), "selected")
		mustContain(t, optionTag(t, tagSelectHTML(t, body), ""), "selected")
	})

	// Also verify Apply drops a foreign category if one somehow exists in DB.
	otherAcc, _ := createSecondAccountUser(t, e.app)
	otherCat, _ := e.svc.CreateCategory(t.Context(), otherAcc, "OtherAccCat")
	sfForeignCat, err := e.svc.CreateSavedFilter(t.Context(), e.acc, ledger.SavedFilterInput{
		Name:       "Foreign Cat Check",
		Period:     ledger.PeriodLast30,
		CategoryID: otherCat.ID,
	})
	if err != nil {
		t.Fatal(err)
	}
	e.call("en", http.MethodGet, "/filters/"+sfForeignCat.ID+"/apply", nil, false, http.StatusSeeOther, func(t testing.TB, res *http.Response, _ string) {
		loc := res.Header.Get("Location")
		if strings.Contains(loc, otherCat.ID) || strings.Contains(loc, "category=") {
			t.Errorf("Apply leaked foreign category: %s", loc)
		}
		if loc != "/ledger?from=2025-12-03&to=2026-01-01" {
			t.Errorf("Location = %q, want /ledger?from=2025-12-03&to=2026-01-01", loc)
		}
	})
}

func TestSavedFilterDeleteAndAccountIsolation(t *testing.T) {
	now := time.Date(2026, time.December, 9, 10, 0, 0, 0, ist(t))
	e := newSavedFilterEnv(t, now)

	sf1, err := e.svc.CreateSavedFilter(t.Context(), e.acc, ledger.SavedFilterInput{
		Name:   "To Delete HTMX",
		Period: ledger.PeriodThisMonth,
	})
	if err != nil {
		t.Fatal(err)
	}
	sf2, err := e.svc.CreateSavedFilter(t.Context(), e.acc, ledger.SavedFilterInput{
		Name:   "To Delete Plain",
		Period: ledger.PeriodThisYear,
	})
	if err != nil {
		t.Fatal(err)
	}

	// HTMX delete removes sf1, renders status banner OOB, keeps sf2.
	for _, lang := range []string{"ta"} {
		tr := e.tr(lang)
		e.call(lang, http.MethodPost, "/filters/"+sf1.ID+"/delete", url.Values{}, true, http.StatusOK, func(t testing.TB, _ *http.Response, body string) {
			mustContain(t, body,
				`id="saved-filters-list"`,
				`id="ledger-status"`,
				`hx-swap-oob="outerHTML"`,
				esc(tr.T("ledger.saved_deleted_status", "name", sf1.Name)),
				esc(sf2.Name),
			)
			mustNotContain(t, body, `id="saved-filter-row-`+sf1.ID+`"`)
			assertLocalized(t, enKeys(t), body, false)
		})
	}

	// Plain delete redirects 303 back to /ledger (preserving Referer query if present).
	runLang(t, e.app, "plain delete with referer", langCall{
		method:  http.MethodPost,
		url:     "/filters/" + sf2.ID + "/delete",
		cookie:  e.cookie("en"),
		form:    url.Values{},
		headers: map[string]string{"Referer": "/ledger?from=2026-12-01&to=2026-12-09"},
		status:  http.StatusSeeOther,
		check: func(t testing.TB, res *http.Response, _ string) {
			if loc := res.Header.Get("Location"); loc != "/ledger?from=2026-12-01&to=2026-12-09" {
				t.Errorf("Location = %q, want /ledger?from=2026-12-01&to=2026-12-09", loc)
			}
		},
	})

	// Foreign and missing IDs return 404 without leaking.
	otherAcc, _ := createSecondAccountUser(t, e.app)
	foreignSF, err := e.svc.CreateSavedFilter(t.Context(), otherAcc, ledger.SavedFilterInput{
		Name:   "Secret B Filter",
		Period: ledger.PeriodThisMonth,
	})
	if err != nil {
		t.Fatal(err)
	}

	for _, lang := range []string{"en", "ta"} {
		tr := e.tr(lang)
		for _, tc := range []struct {
			method, path string
		}{
			{http.MethodGet, "/filters/" + foreignSF.ID + "/apply"},
			{http.MethodPost, "/filters/" + foreignSF.ID + "/delete"},
			{http.MethodGet, "/filters/doesnotexist/apply"},
			{http.MethodPost, "/filters/doesnotexist/delete"},
		} {
			e.call(lang, tc.method, tc.path, url.Values{}, false, http.StatusNotFound, func(t testing.TB, _ *http.Response, body string) {
				mustContain(t, body, tr.T("expense.not_found"))
				mustNotContain(t, body, "Secret B Filter", foreignSF.ID)
			})
		}
	}

	// Cross-site and signed-out refused.
	runLang(t, e.app, "cross-site POST /filters", langCall{
		method:  http.MethodPost,
		url:     "/filters",
		cookie:  e.cookie("en"),
		form:    url.Values{"name": {"Evil"}, "period": {"this_month"}},
		status:  http.StatusForbidden,
		headers: map[string]string{"Sec-Fetch-Site": "cross-site", "Origin": "https://evil.example"},
	})
	runLang(t, e.app, "signed out GET apply", langCall{
		method: http.MethodGet,
		url:    "/filters/" + foreignSF.ID + "/apply",
		status: http.StatusSeeOther,
		check: func(t testing.TB, res *http.Response, _ string) {
			if loc := res.Header.Get("Location"); !strings.HasPrefix(loc, "/login") {
				t.Errorf("Location = %q, want /login", loc)
			}
		},
	})
}

// hiddenSavedParams reads the hidden inputs of #saved-filter-params the way a browser would post them.
func hiddenSavedParams(t testing.TB, body string) url.Values {
	t.Helper()
	i := strings.Index(body, `id="saved-filter-params"`)
	if i < 0 {
		t.Fatalf("saved-filter-params missing in:\n%s", body)
	}
	chunk := body[i:]
	chunk = chunk[:strings.Index(chunk, "</div>")]
	re := regexp.MustCompile(`<input type="hidden" name="([a-z]+)" value="([^"]*)">`)
	v := url.Values{}
	for _, m := range re.FindAllStringSubmatch(chunk, -1) {
		v.Set(m[1], html.UnescapeString(m[2]))
	}
	return v
}

// OOR-039 D9: "As shown above" saves the range on screen as a fixed From and To.
func TestSavedFilterAsShownAboveStoresShownRange(t *testing.T) {
	now := time.Date(2026, time.December, 9, 10, 0, 0, 0, ist(t))
	e := newSavedFilterEnv(t, now)
	food := e.foodID()
	cases := []struct {
		name         string
		path         string
		wantFrom     string
		wantTo       string
		wantCategory string
		wantQ        string
	}{
		{"default range", "/ledger", "2026-12-01", "2026-12-31", "", ""},
		{"explicit range with filters", "/ledger?from=2026-11-01&to=2026-11-30&category=" + food + "&q=tea", "2026-11-01", "2026-11-30", food, "tea"},
		{"old month URL", "/ledger?month=2026-02", "2026-02-01", "2026-02-28", "", ""},
	}
	for i, tc := range cases {
		var params url.Values
		e.call("en", http.MethodGet, tc.path, nil, false, http.StatusOK, func(t testing.TB, _ *http.Response, body string) {
			params = hiddenSavedParams(t, body)
		})
		if params.Get("from") != tc.wantFrom || params.Get("to") != tc.wantTo {
			t.Errorf("%s: hidden params from=%q to=%q, want %q %q", tc.name, params.Get("from"), params.Get("to"), tc.wantFrom, tc.wantTo)
		}
		params.Set("name", fmt.Sprintf("Shown %d", i))
		params.Set("period", "")
		e.call("en", http.MethodPost, "/filters", params, true, http.StatusOK, nil)
	}
	list, err := e.svc.ListSavedFilters(t.Context(), e.acc)
	if err != nil {
		t.Fatal(err)
	}
	byName := map[string]ledger.SavedFilter{}
	for _, sf := range list {
		byName[sf.Name] = sf
	}
	for i, tc := range cases {
		sf, ok := byName[fmt.Sprintf("Shown %d", i)]
		if !ok {
			t.Fatalf("%s: saved filter missing", tc.name)
		}
		if sf.Period != ledger.PeriodRange || sf.FromDate != tc.wantFrom || sf.ToDate != tc.wantTo || sf.CategoryID != tc.wantCategory || sf.Query != tc.wantQ {
			t.Errorf("%s: stored %+v, want range %s..%s category %q q %q", tc.name, sf, tc.wantFrom, tc.wantTo, tc.wantCategory, tc.wantQ)
		}
	}
}

func TestSavedFilterAmountCreateApplyAndListEnAndTa(t *testing.T) {
	now := time.Date(2026, time.December, 9, 10, 0, 0, 0, ist(t))
	e := newSavedFilterEnv(t, now)
	food := e.foodID()

	// Seed entries across amounts: 200 (below), 500 (at min), 2500 (mid), 5000 (at max), 7000 (above).
	for _, tc := range []struct {
		amount, note string
	}{
		{"200", "amt-below"},
		{"500", "amt-min"},
		{"2500", "amt-mid"},
		{"5000", "amt-max"},
		{"7000", "amt-above"},
	} {
		addEntry(t, e.app, e.acc, e.user, ledger.Input{
			Amount:     tc.amount,
			CategoryID: food,
			OccurredOn: "2026-12-05",
			Note:       tc.note,
		})
	}

	// 1. Ledger with min=500&max=5000 puts FormValue bounds into hidden #saved-filter-params.
	var params url.Values
	e.call("en", http.MethodGet, "/ledger?from=2026-12-01&to=2026-12-31&min=500&max=5000", nil, false, http.StatusOK, func(t testing.TB, _ *http.Response, body string) {
		params = hiddenSavedParams(t, body)
	})
	if params.Get("min") != "500.00" || params.Get("max") != "5000.00" {
		t.Fatalf("hidden params min=%q max=%q, want 500.00 and 5000.00", params.Get("min"), params.Get("max"))
	}

	// 2. Plain POST /filters with min=500&max=5000 saves 50000 and 500000 paise and keeps min/max in redirect URL.
	e.call("en", http.MethodPost, "/filters", url.Values{
		"name":   {"Mid spend"},
		"period": {""},
		"from":   {"2026-12-01"},
		"to":     {"2026-12-31"},
		"min":    {"500"},
		"max":    {"5000"},
	}, false, http.StatusSeeOther, func(t testing.TB, res *http.Response, _ string) {
		loc := res.Header.Get("Location")
		u, err := url.Parse(loc)
		if err != nil {
			t.Fatal(err)
		}
		if u.Query().Get("min") != "500.00" || u.Query().Get("max") != "5000.00" {
			t.Errorf("create redirect = %q, want min=500.00 and max=5000.00", loc)
		}
	})

	// 3. HTMX POST /filters with min only and max only keeps hidden params in OOB form (and on error).
	e.call("en", http.MethodPost, "/filters", url.Values{
		"name":   {"Min only"},
		"period": {"this_month"},
		"min":    {"1.2k"},
	}, true, http.StatusOK, func(t testing.TB, _ *http.Response, body string) {
		hp := hiddenSavedParams(t, body)
		if hp.Get("min") != "1200.00" || hp.Get("max") != "" {
			t.Errorf("htmx OOB hidden params = %v, want min=1200.00 max=''", hp)
		}
	})
	e.call("en", http.MethodPost, "/filters", url.Values{
		"name":   {"Max only"},
		"period": {"last_30"},
		"max":    {"250"},
	}, true, http.StatusOK, nil)
	e.call("en", http.MethodPost, "/filters", url.Values{
		"name":   {"No amount"},
		"period": {"this_month"},
	}, false, http.StatusSeeOther, func(t testing.TB, res *http.Response, _ string) {
		loc := res.Header.Get("Location")
		if strings.Contains(loc, "min=") || strings.Contains(loc, "max=") {
			t.Errorf("no-amount redirect leaked amount params: %q", loc)
		}
	})
	// Error response also keeps min/max in hidden params.
	e.call("en", http.MethodPost, "/filters", url.Values{
		"name":   {"   "},
		"period": {"this_month"},
		"min":    {"500"},
		"max":    {"5000"},
	}, true, http.StatusUnprocessableEntity, func(t testing.TB, _ *http.Response, body string) {
		hp := hiddenSavedParams(t, body)
		if hp.Get("min") != "500.00" || hp.Get("max") != "5000.00" {
			t.Errorf("error OOB hidden params = %v, want min=500.00 max=5000.00", hp)
		}
	})

	// Invalid / min>max amounts normalize to nil with no error.
	e.call("en", http.MethodPost, "/filters", url.Values{
		"name":   {"Bad bounds"},
		"period": {"this_month"},
		"min":    {"5000"},
		"max":    {"500"},
	}, true, http.StatusOK, nil)

	list, err := e.svc.ListSavedFilters(t.Context(), e.acc)
	if err != nil {
		t.Fatal(err)
	}
	byName := map[string]ledger.SavedFilter{}
	for _, sf := range list {
		byName[sf.Name] = sf
	}
	if sf := byName["Mid spend"]; sf.MinMinor == nil || *sf.MinMinor != 50000 || sf.MaxMinor == nil || *sf.MaxMinor != 500000 {
		t.Fatalf("Mid spend stored = (%v, %v), want (50000, 500000)", sf.MinMinor, sf.MaxMinor)
	}
	if sf := byName["No amount"]; sf.MinMinor != nil || sf.MaxMinor != nil {
		t.Fatalf("No amount stored = (%v, %v), want (nil, nil)", sf.MinMinor, sf.MaxMinor)
	}
	if sf := byName["Bad bounds"]; sf.MinMinor != nil || sf.MaxMinor != nil {
		t.Fatalf("Bad bounds stored = (%v, %v), want (nil, nil)", sf.MinMinor, sf.MaxMinor)
	}

	// 4. Apply Mid spend -> redirect carries min & max, Ledger renders chip, matching rows and total.
	var appliedMid string
	e.call("en", http.MethodGet, "/filters/"+byName["Mid spend"].ID+"/apply", nil, false, http.StatusSeeOther, func(t testing.TB, res *http.Response, _ string) {
		appliedMid = res.Header.Get("Location")
		u, err := url.Parse(appliedMid)
		if err != nil {
			t.Fatal(err)
		}
		if u.Query().Get("min") != "500.00" || u.Query().Get("max") != "5000.00" {
			t.Errorf("apply Mid spend redirect = %q, want min=500.00 max=5000.00", appliedMid)
		}
	})
	e.call("en", http.MethodGet, appliedMid, nil, false, http.StatusOK, func(t testing.TB, _ *http.Response, body string) {
		tr := e.tr("en")
		wantChip := tr.T("ledger.amount_chip_range", "min", money.Format(50000, money.List), "max", money.Format(500000, money.List))
		wantTotal := tr.T("ledger.total_this_filter", "amount", money.Format(50000+250000+500000, money.List))
		mustContain(t, body, esc(wantChip), esc(wantTotal), "amt-min", "amt-mid", "amt-max")
		mustNotContain(t, body, "amt-below", "amt-above")
	})

	// Apply No amount -> redirects as before with no min/max.
	e.call("en", http.MethodGet, "/filters/"+byName["No amount"].ID+"/apply", nil, false, http.StatusSeeOther, func(t testing.TB, res *http.Response, _ string) {
		loc := res.Header.Get("Location")
		if strings.Contains(loc, "min=") || strings.Contains(loc, "max=") {
			t.Errorf("apply No amount leaked amount params: %q", loc)
		}
	})

	// 5. Saved-filters list in en and ta shows amountChipLabel in muted span when set, nothing when unset.
	for _, lang := range []string{"en", "ta"} {
		tr := e.tr(lang)
		wantRange := tr.T("ledger.amount_chip_range", "min", money.Format(50000, money.List), "max", money.Format(500000, money.List))
		wantMin := tr.T("ledger.amount_chip_min", "amount", money.Format(120000, money.List))
		wantMax := tr.T("ledger.amount_chip_max", "amount", money.Format(25000, money.List))

		e.call(lang, http.MethodGet, "/ledger?month=2026-12", nil, false, http.StatusOK, func(t testing.TB, _ *http.Response, body string) {
			rowChunk := func(id string) string {
				start := strings.Index(body, `id="saved-filter-row-`+id+`"`)
				if start < 0 {
					t.Fatalf("missing row %s", id)
				}
				end := strings.Index(body[start:], "</li>")
				return body[start : start+end]
			}

			midRow := rowChunk(byName["Mid spend"].ID)
			mustContain(t, midRow, `<span class="saved-filter-period saved-filter-amount muted">`+esc(wantRange)+`</span>`)

			minRow := rowChunk(byName["Min only"].ID)
			mustContain(t, minRow, `<span class="saved-filter-period saved-filter-amount muted">`+esc(wantMin)+`</span>`)

			maxRow := rowChunk(byName["Max only"].ID)
			mustContain(t, maxRow, `<span class="saved-filter-period saved-filter-amount muted">`+esc(wantMax)+`</span>`)

			noAmtRow := rowChunk(byName["No amount"].ID)
			mustNotContain(t, noAmtRow, `saved-filter-amount`)

			if lang == "ta" {
				assertLocalized(t, enKeys(t), body, true)
			}
		})
	}
}
