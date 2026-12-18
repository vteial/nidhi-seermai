package ui_test

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"net/http"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/pocketbase/pocketbase/core"
	"github.com/pocketbase/pocketbase/tests"
	"github.com/vteial/nidhi-seermai/internal/ledger"
	"github.com/vteial/nidhi-seermai/internal/ui"
)

func TestSummaryAndTrashRequireAuth(t *testing.T) {
	for _, tc := range []struct {
		path     string
		wantNext string
	}{
		{"/summary", "/login?next=%2Fsummary"},
		{"/trash", "/login?next=%2Ftrash"},
	} {
		t.Run("redirect "+tc.path, func(t *testing.T) {
			app, _, _ := newSeededApp(t)
			(&tests.ApiScenario{
				Name:           "unauth GET " + tc.path,
				Method:         http.MethodGet,
				URL:            tc.path,
				ExpectedStatus: http.StatusSeeOther,
				TestAppFactory: func(t testing.TB) *tests.TestApp { return app },
				AfterTestFunc: func(t testing.TB, app *tests.TestApp, res *http.Response) {
					if got := res.Header.Get("Location"); got != tc.wantNext {
						t.Errorf("Location = %q, want %q", got, tc.wantNext)
					}
				},
			}).Test(t)
		})

		t.Run("htmx 401 "+tc.path, func(t *testing.T) {
			app, _, _ := newSeededApp(t)
			(&tests.ApiScenario{
				Name:   "unauth htmx GET " + tc.path,
				Method: http.MethodGet,
				URL:    tc.path,
				Headers: map[string]string{
					"HX-Request": "true",
				},
				ExpectedStatus:  http.StatusUnauthorized,
				ExpectedContent: []string{"Sign in required."},
				TestAppFactory:  func(t testing.TB) *tests.TestApp { return app },
				AfterTestFunc: func(t testing.TB, app *tests.TestApp, res *http.Response) {
					if got := res.Header.Get("HX-Redirect"); got != "/login" {
						t.Errorf("HX-Redirect = %q, want /login", got)
					}
				},
			}).Test(t)
		})
	}
}

func TestSummaryPageMonthsLinksStepperAndEmpty(t *testing.T) {
	// Empty database first: both Previous and Next disabled on current month, empty state with /add link.
	t.Run("empty database disables both steppers and shows empty state", func(t *testing.T) {
		app, _, tok := newSeededApp(t)
		curMonth := ledger.New(app, mustIST(t)).CurrentMonth()

		(&tests.ApiScenario{
			Name:   "empty summary",
			Method: http.MethodGet,
			URL:    "/summary",
			Headers: map[string]string{
				"Cookie": ui.SessionCookieName + "=" + tok,
			},
			ExpectedStatus: http.StatusOK,
			ExpectedContent: []string{
				`Total spent`,
				`₹0`,
				`href="/add"`,
				`Add an expense`,
				`<span` + "\n" + `            class="btn-compact stepper-btn stepper-disabled"` + "\n" + `            aria-disabled="true"` + "\n" + `            aria-label="Previous month">&lt;</span>`,
				`<span` + "\n" + `            class="btn-compact stepper-btn stepper-disabled"` + "\n" + `            aria-disabled="true"` + "\n" + `            aria-label="Next month">&gt;</span>`,
			},
			NotExpectedContent: []string{
				`/summary?month=`,
				`<progress`,
				`By category`,
			},
			TestAppFactory: func(t testing.TB) *tests.TestApp { return app },
			AfterTestFunc: func(t testing.TB, app *tests.TestApp, res *http.Response) {
				_ = curMonth
			},
		}).Test(t)
	})

	// Seed multi-month dataset across Oct, Dec (leaving Nov empty) + archived category + second account isolation.
	app, user, tok := newSeededApp(t)
	defer app.Cleanup()

	accID := user.GetString("account")
	foodID := getSeededCategoryID(t, app, accID, "Food & Dining")
	rentID := getSeededCategoryID(t, app, accID, "Rent")
	transID := getSeededCategoryID(t, app, accID, "Transport")

	catCol, _ := app.FindCollectionByNameOrId("categories")
	archCat := func() string {
		rec, err := app.FindFirstRecordByFilter("categories", "account = {:acc} && name = 'Entertainment'", map[string]any{"acc": accID})
		if err != nil {
			t.Fatalf("find Entertainment: %v", err)
		}
		return rec.Id
	}()
	_ = catCol

	svc := ledger.New(app, mustIST(t))
	curMonth := svc.CurrentMonth()
	curTime, _ := time.Parse(ledger.MonthLayout, curMonth)
	prev1Month := curTime.AddDate(0, -1, 0).Format(ledger.MonthLayout) // empty middle month
	prev2Month := curTime.AddDate(0, -2, 0).Format(ledger.MonthLayout) // earliest month with entries
	tooOldMonth := curTime.AddDate(0, -3, 0).Format(ledger.MonthLayout)
	futureMonth := curTime.AddDate(0, 1, 0).Format(ledger.MonthLayout)

	// Current month: Food 6200, Rent 8000, Transport 1420, Entertainment (to be archived) 1000 => ₹16,620
	for _, in := range []ledger.Input{
		{Amount: "6200", CategoryID: foodID, OccurredOn: curMonth + "-03", Note: "groceries"},
		{Amount: "8000", CategoryID: rentID, OccurredOn: curMonth + "-01", Note: "flat rent"},
		{Amount: "1420", CategoryID: transID, OccurredOn: curMonth + "-05", Note: "metro"},
		{Amount: "1000", CategoryID: archCat, OccurredOn: curMonth + "-06", Note: "cinema"},
	} {
		if _, err := svc.Create(context.Background(), accID, user.Id, in); err != nil {
			t.Fatalf("seed current month: %v", err)
		}
	}
	// Archive Entertainment after creating an expense in it.
	entRec, _ := app.FindRecordById("categories", archCat)
	entRec.Set("archived", true)
	if err := app.Save(entRec); err != nil {
		t.Fatalf("archive Entertainment: %v", err)
	}

	// Earliest month entry (2 months ago).
	if _, err := svc.Create(context.Background(), accID, user.Id, ledger.Input{
		Amount:     "550",
		CategoryID: foodID,
		OccurredOn: prev2Month + "-12",
		Note:       "older lunch",
	}); err != nil {
		t.Fatalf("seed prev2Month: %v", err)
	}

	// Fetch Ledger total for curMonth so we prove Summary total equals Ledger "Total this filter".
	var ledgerBody string
	(&tests.ApiScenario{
		Name:   "GET /ledger current month for total comparison",
		Method: http.MethodGet,
		URL:    "/ledger?month=" + curMonth,
		Headers: map[string]string{
			"Cookie": ui.SessionCookieName + "=" + tok,
		},
		ExpectedStatus:        http.StatusOK,
		ExpectedContent:       []string{`Total this filter: ₹16,620`},
		DisableTestAppCleanup: true,
		TestAppFactory:        func(t testing.TB) *tests.TestApp { return app },
		AfterTestFunc: func(t testing.TB, app *tests.TestApp, res *http.Response) {
			b, _ := io.ReadAll(res.Body)
			ledgerBody = string(b)
		},
	}).Test(t)
	if !strings.Contains(ledgerBody, "Total this filter: ₹16,620") {
		t.Fatalf("expected Ledger total ₹16,620")
	}

	// Current month Summary: total matches ₹16,620, progress bars without inline style, category links,
	// archived Entertainment visible, Previous enabled to prev1Month, Next disabled.
	(&tests.ApiScenario{
		Name:   "GET /summary current month with archived cat and disabled next",
		Method: http.MethodGet,
		URL:    "/summary",
		Headers: map[string]string{
			"Cookie": ui.SessionCookieName + "=" + tok,
		},
		ExpectedStatus: http.StatusOK,
		ExpectedContent: []string{
			`Total spent`,
			`₹16,620`,
			`By category`,
			`Rent`,
			`₹8,000`,
			`48%`,
			`Food &amp; Dining`,
			`₹6,200`,
			`37%`,
			`Transport`,
			`₹1,420`,
			`9%`,
			`Entertainment`,
			`₹1,000`,
			`6%`,
			`<progress class="summary-progress" value="48" max="100"`,
			fmt.Sprintf(`href="/ledger?month=%s&amp;category=%s"`, curMonth, rentID),
			fmt.Sprintf(`href="/ledger?month=%s&amp;category=%s"`, curMonth, foodID),
			fmt.Sprintf(`href="/summary?month=%s"`, prev1Month),
			`aria-disabled="true"`,
		},
		NotExpectedContent: []string{
			`style=`,
			`href="/summary?month=` + futureMonth + `"`,
		},
		DisableTestAppCleanup: true,
		TestAppFactory:        func(t testing.TB) *tests.TestApp { return app },
	}).Test(t)

	// Middle empty month (?month=prev1Month): both Prev and Next enabled, shows empty state + /add button.
	(&tests.ApiScenario{
		Name:   "GET /summary empty middle month enables both steppers",
		Method: http.MethodGet,
		URL:    "/summary?month=" + prev1Month,
		Headers: map[string]string{
			"Cookie": ui.SessionCookieName + "=" + tok,
		},
		ExpectedStatus: http.StatusOK,
		ExpectedContent: []string{
			`₹0`,
			`href="/add"`,
			fmt.Sprintf(`href="/summary?month=%s"`, prev2Month),
			fmt.Sprintf(`href="/summary?month=%s"`, curMonth),
		},
		NotExpectedContent:    []string{`aria-disabled="true"`},
		DisableTestAppCleanup: true,
		TestAppFactory:        func(t testing.TB) *tests.TestApp { return app },
	}).Test(t)

	// Earliest month (?month=prev2Month): Previous disabled, Next link enabled to prev1Month.
	(&tests.ApiScenario{
		Name:   "GET /summary earliest month disables Previous stepper",
		Method: http.MethodGet,
		URL:    "/summary?month=" + prev2Month,
		Headers: map[string]string{
			"Cookie": ui.SessionCookieName + "=" + tok,
		},
		ExpectedStatus: http.StatusOK,
		ExpectedContent: []string{
			`₹550`,
			`100%`,
			fmt.Sprintf(`href="/summary?month=%s"`, prev1Month),
			`aria-disabled="true"`,
		},
		NotExpectedContent:    []string{fmt.Sprintf(`href="/summary?month=%s"`, tooOldMonth)},
		DisableTestAppCleanup: true,
		TestAppFactory:        func(t testing.TB) *tests.TestApp { return app },
	}).Test(t)

	// Invalid, too-old, and empty future month params all fall back cleanly to current month (₹16,620).
	for _, bad := range []string{"not-a-month", "2026-13", tooOldMonth, futureMonth} {
		(&tests.ApiScenario{
			Name:   "GET /summary invalid or out-of-range month falls back: " + bad,
			Method: http.MethodGet,
			URL:    "/summary?month=" + bad,
			Headers: map[string]string{
				"Cookie": ui.SessionCookieName + "=" + tok,
			},
			ExpectedStatus:        http.StatusOK,
			ExpectedContent:       []string{`₹16,620`},
			DisableTestAppCleanup: true,
			TestAppFactory:        func(t testing.TB) *tests.TestApp { return app },
		}).Test(t)
	}

	// Future month WITH an entry is allowed and disables Next after that future month.
	if _, err := svc.Create(context.Background(), accID, user.Id, ledger.Input{
		Amount:     "75",
		CategoryID: foodID,
		OccurredOn: futureMonth + "-02",
		Note:       "future booking",
	}); err != nil {
		t.Fatalf("seed futureMonth: %v", err)
	}
	(&tests.ApiScenario{
		Name:   "GET /summary future month with entry renders and disables Next",
		Method: http.MethodGet,
		URL:    "/summary?month=" + futureMonth,
		Headers: map[string]string{
			"Cookie": ui.SessionCookieName + "=" + tok,
		},
		ExpectedStatus: http.StatusOK,
		ExpectedContent: []string{
			`₹75`,
			fmt.Sprintf(`href="/summary?month=%s"`, curMonth),
			`aria-disabled="true"`,
		},
		TestAppFactory: func(t testing.TB) *tests.TestApp { return app },
	}).Test(t)
}

func TestTrashPageListPagingRestoreAndIsolation(t *testing.T) {
	app, user, tok := newSeededApp(t)
	defer app.Cleanup()

	accID := user.GetString("account")
	accB, _ := createSecondAccountUser(t, app)
	foodID := getSeededCategoryID(t, app, accID, "Food & Dining")
	svc := ledger.New(app, mustIST(t))

	// 1. Fresh DB -> More nav has Trash between Settings and Sign out, and Trash shows empty state + note.
	(&tests.ApiScenario{
		Name:   "GET /trash empty shows retention note and nav order",
		Method: http.MethodGet,
		URL:    "/trash",
		Headers: map[string]string{
			"Cookie": ui.SessionCookieName + "=" + tok,
		},
		ExpectedStatus: http.StatusOK,
		ExpectedContent: []string{
			`Items stay here until you delete them permanently.`,
			`Trash is empty.`,
			`href="/trash" aria-current="page"`,
		},
		DisableTestAppCleanup: true,
		TestAppFactory:        func(t testing.TB) *tests.TestApp { return app },
		AfterTestFunc: func(t testing.TB, app *tests.TestApp, res *http.Response) {
			raw, _ := io.ReadAll(res.Body)
			body := string(raw)
			sIdx := strings.Index(body, `href="/settings"`)
			tIdx := strings.Index(body, `href="/trash"`)
			lIdx := strings.Index(body, `action="/logout"`)
			if !(tIdx > 0 && sIdx > tIdx && lIdx > sIdx) {
				t.Errorf("shell order wrong (column Trash, then account panel Settings and Sign out): trash=%d settings=%d logout=%d", tIdx, sIdx, lIdx)
			}
		},
	}).Test(t)

	// 2. Seed 28 trashed entries in Account A (so Trash has 2 pages: 25 + 3) + 1 in Account B.
	var trashedIDs []string
	baseDel := time.Date(2026, 12, 4, 9, 0, 0, 0, time.UTC)
	for i := 1; i <= 28; i++ {
		e, err := svc.Create(context.Background(), accID, user.Id, ledger.Input{
			Amount:     fmt.Sprintf("%d0", i),
			CategoryID: foodID,
			OccurredOn: "2026-12-04",
			Note:       fmt.Sprintf("trashed-note-%02d", i),
		})
		if err != nil {
			t.Fatalf("seed trash %d: %v", i, err)
		}
		rec, _ := app.FindRecordById("ledger_entries", e.ID)
		rec.Set("deleted_at", baseDel.Add(time.Duration(i)*time.Minute).Format("2006-01-02 15:04:05.000Z"))
		if err := app.Save(rec); err != nil {
			t.Fatalf("mark deleted %d: %v", i, err)
		}
		trashedIDs = append(trashedIDs, e.ID)
	}

	// Create trashed entry in Account B to confirm cross-account restore 404.
	catCol, _ := app.FindCollectionByNameOrId("categories")
	catBRec := func() string {
		c := core.NewRecord(catCol)
		c.Set("account", accB)
		c.Set("name", "B Food")
		_ = app.Save(c)
		return c.Id
	}()
	usrB, _ := app.FindAuthRecordByEmail("users", "second@example.invalid")
	entryB, err := svc.Create(context.Background(), accB, usrB.Id, ledger.Input{
		Amount:     "88",
		CategoryID: catBRec,
		OccurredOn: "2026-12-04",
		Note:       "secret b",
	})
	if err != nil {
		t.Fatalf("create B entry: %v", err)
	}
	if _, err := svc.SoftDelete(context.Background(), accB, entryB.ID); err != nil {
		t.Fatalf("delete B entry: %v", err)
	}

	// Page 1: 25 rows + Load more link + Deleted date string.
	var loadMoreURL string
	loadMoreRe := regexp.MustCompile(`hx-get="([^"]+)"`)
	(&tests.ApiScenario{
		Name:   "GET /trash page 1 renders 25 rows and Load more",
		Method: http.MethodGet,
		URL:    "/trash",
		Headers: map[string]string{
			"Cookie": ui.SessionCookieName + "=" + tok,
		},
		ExpectedStatus: http.StatusOK,
		ExpectedContent: []string{
			`Deleted 4 Dec`,
			`Load more`,
			`Restore`,
		},
		NotExpectedContent:    []string{`secret b`},
		DisableTestAppCleanup: true,
		TestAppFactory:        func(t testing.TB) *tests.TestApp { return app },
		AfterTestFunc: func(t testing.TB, app *tests.TestApp, res *http.Response) {
			raw, _ := io.ReadAll(res.Body)
			body := string(raw)
			if got := strings.Count(body, `id="trash-row-`); got != 25 {
				t.Errorf("page 1 trash row count = %d, want 25", got)
			}
			idx := strings.Index(body, `id="trash-load-more-wrap"`)
			if idx == -1 {
				t.Fatal("missing trash-load-more-wrap")
			}
			m := loadMoreRe.FindStringSubmatch(body[idx:])
			if len(m) < 2 {
				t.Fatal("missing hx-get in trash-load-more-wrap")
			}
			loadMoreURL = strings.ReplaceAll(m[1], "&amp;", "&")
		},
	}).Test(t)

	// Page 2 (htmx Load more): remaining 3 rows and no Load more button.
	(&tests.ApiScenario{
		Name:   "GET /trash Load more renders remaining 3 rows",
		Method: http.MethodGet,
		URL:    loadMoreURL,
		Headers: map[string]string{
			"Cookie":     ui.SessionCookieName + "=" + tok,
			"HX-Request": "true",
		},
		ExpectedStatus:        http.StatusOK,
		ExpectedContent:       []string{`id="trash-row-`, `trashed-note-01`},
		NotExpectedContent:    []string{`id="trash-load-more-wrap"`, `Load more`},
		DisableTestAppCleanup: true,
		TestAppFactory:        func(t testing.TB) *tests.TestApp { return app },
		AfterTestFunc: func(t testing.TB, app *tests.TestApp, res *http.Response) {
			raw, _ := io.ReadAll(res.Body)
			if got := strings.Count(string(raw), `id="trash-row-`); got != 3 {
				t.Errorf("page 2 trash row count = %d, want 3", got)
			}
		},
	}).Test(t)

	// Restore via htmx removes row, emits role="status" message, omits #ledger-total, and works with archived category.
	foodRec, _ := app.FindRecordById("categories", foodID)
	foodRec.Set("archived", true)
	if err := app.Save(foodRec); err != nil {
		t.Fatalf("archive foodID before restore: %v", err)
	}
	restoreHTMXID := trashedIDs[27] // ₹280 Food & Dining
	(&tests.ApiScenario{
		Name:   "POST /expenses/{id}/restore?from=trash htmx restores with status banner",
		Method: http.MethodPost,
		URL:    "/expenses/" + restoreHTMXID + "/restore?from=trash",
		Headers: map[string]string{
			"Cookie":         ui.SessionCookieName + "=" + tok,
			"HX-Request":     "true",
			"HX-Current-URL": "http://127.0.0.1:8090/trash",
		},
		ExpectedStatus: http.StatusOK,
		ExpectedContent: []string{
			`role="status"`,
			`Restored: ₹280 Food &amp; Dining.`,
		},
		NotExpectedContent:    []string{`id="ledger-total"`, `id="trash-row-`},
		DisableTestAppCleanup: true,
		TestAppFactory:        func(t testing.TB) *tests.TestApp { return app },
	}).Test(t)

	// Restore via non-htmx redirects 303 to /trash and restores entry back to Ledger.
	restorePlainID := trashedIDs[26]
	(&tests.ApiScenario{
		Name:   "POST /expenses/{id}/restore?from=trash non-htmx redirects 303 to /trash",
		Method: http.MethodPost,
		URL:    "/expenses/" + restorePlainID + "/restore?from=trash",
		Headers: map[string]string{
			"Cookie": ui.SessionCookieName + "=" + tok,
		},
		ExpectedStatus:        http.StatusSeeOther,
		DisableTestAppCleanup: true,
		TestAppFactory:        func(t testing.TB) *tests.TestApp { return app },
		AfterTestFunc: func(t testing.TB, app *tests.TestApp, res *http.Response) {
			if got := res.Header.Get("Location"); got != "/trash" {
				t.Errorf("Location = %q, want /trash", got)
			}
		},
	}).Test(t)

	if _, err := svc.Get(context.Background(), accID, restoreHTMXID); err != nil {
		t.Errorf("htmx restored entry %q not active in ledger: %v", restoreHTMXID, err)
	}
	if _, err := svc.Get(context.Background(), accID, restorePlainID); err != nil {
		t.Errorf("non-htmx restored entry %q not active in ledger: %v", restorePlainID, err)
	}

	// Other account's entry ID on restore from trash returns 404.
	(&tests.ApiScenario{
		Name:   "POST /expenses/{otherID}/restore?from=trash returns 404",
		Method: http.MethodPost,
		URL:    "/expenses/" + entryB.ID + "/restore?from=trash",
		Headers: map[string]string{
			"Cookie":     ui.SessionCookieName + "=" + tok,
			"HX-Request": "true",
		},
		ExpectedStatus:  http.StatusNotFound,
		ExpectedContent: []string{`Expense not found.`},
		TestAppFactory:  func(t testing.TB) *tests.TestApp { return app },
	}).Test(t)
}

func TestPurgeTrashSubcommand(t *testing.T) {
	app, user, _ := newSeededApp(t)
	defer app.Cleanup()

	accID := user.GetString("account")
	foodID := getSeededCategoryID(t, app, accID, "Food & Dining")
	fixedNow := time.Date(2026, 12, 5, 12, 0, 0, 0, time.UTC)
	svc := ledger.New(app, time.UTC).WithNow(func() time.Time { return fixedNow })

	oldEntry, err := svc.Create(context.Background(), accID, user.Id, ledger.Input{
		Amount:     "125",
		CategoryID: foodID,
		OccurredOn: "2026-10-15",
		Note:       "very old trash",
	})
	if err != nil {
		t.Fatalf("create old: %v", err)
	}
	recOld, _ := app.FindRecordById("ledger_entries", oldEntry.ID)
	recOld.Set("deleted_at", fixedNow.Add(-45*24*time.Hour).Format("2006-01-02 15:04:05.000Z"))
	if err := app.Save(recOld); err != nil {
		t.Fatalf("save old: %v", err)
	}

	recentEntry, err := svc.Create(context.Background(), accID, user.Id, ledger.Input{
		Amount:     "225",
		CategoryID: foodID,
		OccurredOn: "2026-12-01",
		Note:       "recent trash",
	})
	if err != nil {
		t.Fatalf("create recent: %v", err)
	}
	recRecent, _ := app.FindRecordById("ledger_entries", recentEntry.ID)
	recRecent.Set("deleted_at", fixedNow.Add(-3*24*time.Hour).Format("2006-01-02 15:04:05.000Z"))
	if err := app.Save(recRecent); err != nil {
		t.Fatalf("save recent: %v", err)
	}

	// Missing or below-minimum (< 1d) duration fails cleanly.
	var badBuf bytes.Buffer
	badCmd := ledger.NewPurgeTrashCommandWithNow(app, &badBuf, func() time.Time { return fixedNow })
	badCmd.SetErr(&badBuf)
	badCmd.SetArgs([]string{"--older-than", "12h"})
	if err := badCmd.Execute(); err == nil {
		t.Fatal("expected error for --older-than 12h")
	}

	// Default dry run prints match count and does NOT delete.
	var dryBuf bytes.Buffer
	dryCmd := ledger.NewPurgeTrashCommandWithNow(app, &dryBuf, func() time.Time { return fixedNow })
	dryCmd.SetArgs([]string{"--older-than", "30d"})
	if err := dryCmd.Execute(); err != nil {
		t.Fatalf("dry run Execute: %v", err)
	}
	if !strings.Contains(dryBuf.String(), "Dry run: 1 trashed expense(s)") || !strings.Contains(dryBuf.String(), "--yes") {
		t.Errorf("unexpected dry run output: %q", dryBuf.String())
	}
	if _, err := app.FindRecordById("ledger_entries", oldEntry.ID); err != nil {
		t.Fatalf("oldEntry deleted during dry run: %v", err)
	}

	// With --yes, deletes only oldEntry and keeps recentEntry.
	var execBuf bytes.Buffer
	execCmd := ledger.NewPurgeTrashCommandWithNow(app, &execBuf, func() time.Time { return fixedNow })
	execCmd.SetArgs([]string{"--older-than", "30d", "--yes"})
	if err := execCmd.Execute(); err != nil {
		t.Fatalf("execute Execute: %v", err)
	}
	if !strings.Contains(execBuf.String(), "Purged 1 trashed expense(s)") {
		t.Errorf("unexpected purge output: %q", execBuf.String())
	}
	if _, err := app.FindRecordById("ledger_entries", oldEntry.ID); err == nil {
		t.Errorf("oldEntry still exists after --yes")
	}
	if _, err := app.FindRecordById("ledger_entries", recentEntry.ID); err != nil {
		t.Errorf("recentEntry removed unexpectedly: %v", err)
	}
}

func mustIST(t testing.TB) *time.Location {
	t.Helper()
	loc, err := time.LoadLocation("Asia/Kolkata")
	if err != nil {
		t.Fatalf("LoadLocation(Asia/Kolkata): %v", err)
	}
	return loc
}
