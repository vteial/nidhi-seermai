package ui_test

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/pocketbase/dbx"
	"github.com/pocketbase/pocketbase/core"
	"github.com/pocketbase/pocketbase/tests"
	"github.com/vteial/nidhi-seermai/internal/ledger"
	"github.com/vteial/nidhi-seermai/internal/ui"
)

func getSeededCategoryID(t testing.TB, app core.App, accountID, name string) string {
	t.Helper()
	rec, err := app.FindFirstRecordByFilter("categories", "account = {:acc} && name = {:name}", dbx.Params{
		"acc":  accountID,
		"name": name,
	})
	if err != nil || rec == nil {
		t.Fatalf("find category %q failed: %v", name, err)
	}
	return rec.Id
}

func createSecondAccountUser(t testing.TB, app core.App) (accountID string, token string) {
	t.Helper()
	accCol, _ := app.FindCollectionByNameOrId("accounts")
	acc := core.NewRecord(accCol)
	acc.Set("name", "Second Account")
	acc.Set("type", "personal")
	if err := app.Save(acc); err != nil {
		t.Fatalf("save second account failed: %v", err)
	}
	usrCol, _ := app.FindCollectionByNameOrId("users")
	usr := core.NewRecord(usrCol)
	usr.SetEmail("second@example.invalid")
	usr.SetPassword("second-user-pass")
	usr.SetVerified(true)
	usr.Set("account", acc.Id)
	if err := app.Save(usr); err != nil {
		t.Fatalf("save second user failed: %v", err)
	}
	tok, err := usr.NewAuthToken()
	if err != nil {
		t.Fatalf("second user token failed: %v", err)
	}
	return acc.Id, tok
}

func TestExpenseRoutesRequireAuth(t *testing.T) {
	routes := []struct {
		method string
		path   string
	}{
		{http.MethodPost, "/expenses"},
		{http.MethodGet, "/expenses/fakeid123"},
		{http.MethodGet, "/expenses/fakeid123/edit"},
		{http.MethodPut, "/expenses/fakeid123"},
		{http.MethodDelete, "/expenses/fakeid123"},
		{http.MethodPost, "/expenses/fakeid123/restore"},
	}

	for _, r := range routes {
		t.Run(r.method+" "+r.path, func(t *testing.T) {
			app, _, _ := newSeededApp(t)
			(&tests.ApiScenario{
				Name:           "unauth " + r.method + " " + r.path,
				Method:         r.method,
				URL:            r.path,
				ExpectedStatus: http.StatusSeeOther,
				TestAppFactory: func(t testing.TB) *tests.TestApp { return app },
				AfterTestFunc: func(t testing.TB, app *tests.TestApp, res *http.Response) {
					if loc := res.Header.Get("Location"); !strings.HasPrefix(loc, "/login") {
						t.Errorf("Location = %q, want /login prefix", loc)
					}
				},
			}).Test(t)
		})
	}
}

func TestExpenseCreateNormalAndHTMX(t *testing.T) {
	t.Run("normal form POST creates expense and redirects 303 to /add", func(t *testing.T) {
		app, user, tok := newSeededApp(t)
		accID := user.GetString("account")
		foodID := getSeededCategoryID(t, app, accID, "Food & Dining")

		form := url.Values{
			"amount":         {"250.50"},
			"category_id":    {foodID},
			"occurred_on":    {"2026-12-04"},
			"payment_method": {"upi"},
			"note":           {"dosai"},
		}
		(&tests.ApiScenario{
			Name:   "normal POST /expenses",
			Method: http.MethodPost,
			URL:    "/expenses",
			Headers: map[string]string{
				"Cookie":       ui.SessionCookieName + "=" + tok,
				"Content-Type": "application/x-www-form-urlencoded",
			},
			Body:           strings.NewReader(form.Encode()),
			ExpectedStatus: http.StatusSeeOther,
			TestAppFactory: func(t testing.TB) *tests.TestApp { return app },
			AfterTestFunc: func(t testing.TB, app *tests.TestApp, res *http.Response) {
				if loc := res.Header.Get("Location"); loc != "/add" {
					t.Errorf("Location = %q, want /add", loc)
				}
				n, err := app.CountRecords("ledger_entries")
				if err != nil || n != 1 {
					t.Errorf("ledger_entries count = %d (err=%v), want 1", n, err)
				}
			},
		}).Test(t)
	})

	t.Run("htmx POST /expenses returns fresh form, OOB status with Undo, and OOB recent list", func(t *testing.T) {
		app, user, tok := newSeededApp(t)
		accID := user.GetString("account")
		foodID := getSeededCategoryID(t, app, accID, "Food & Dining")

		form := url.Values{
			"amount":         {"1.2k"},
			"category_id":    {foodID},
			"occurred_on":    {"2026-12-04"},
			"payment_method": {"cash"},
			"note":           {"team dinner"},
		}
		(&tests.ApiScenario{
			Name:   "htmx POST /expenses",
			Method: http.MethodPost,
			URL:    "/expenses",
			Headers: map[string]string{
				"Cookie":       ui.SessionCookieName + "=" + tok,
				"Content-Type": "application/x-www-form-urlencoded",
				"HX-Request":   "true",
			},
			Body:           strings.NewReader(form.Encode()),
			ExpectedStatus: http.StatusOK,
			ExpectedContent: []string{
				`hx-swap-oob="innerHTML"`,
				`Saved: ₹1,200 Food &amp; Dining, 4 Dec.`,
				`Undo`,
				`team dinner`,
				`id="recent-list"`,
			},
			TestAppFactory: func(t testing.TB) *tests.TestApp { return app },
		}).Test(t)
	})

	t.Run("invalid amount returns 422 with keyed error and preserves entered values", func(t *testing.T) {
		app, user, tok := newSeededApp(t)
		accID := user.GetString("account")
		foodID := getSeededCategoryID(t, app, accID, "Food & Dining")

		form := url.Values{
			"amount":      {"12.345"},
			"category_id": {foodID},
			"occurred_on": {"2026-12-04"},
			"note":        {"keep this note"},
		}
		(&tests.ApiScenario{
			Name:   "htmx POST /expenses invalid amount",
			Method: http.MethodPost,
			URL:    "/expenses",
			Headers: map[string]string{
				"Cookie":       ui.SessionCookieName + "=" + tok,
				"Content-Type": "application/x-www-form-urlencoded",
				"HX-Request":   "true",
			},
			Body:           strings.NewReader(form.Encode()),
			ExpectedStatus: http.StatusUnprocessableEntity,
			ExpectedContent: []string{
				`Use at most 2 decimal places.`,
				`aria-invalid="true"`,
				`needs-attention`,
				`role="alert"`,
				`value="12.345"`,
				`value="keep this note"`,
			},
			TestAppFactory: func(t testing.TB) *tests.TestApp { return app },
		}).Test(t)
	})
}

func TestExpenseEditUpdateDeleteAndUndo(t *testing.T) {
	app, user, tok := newSeededApp(t)
	accID := user.GetString("account")
	foodID := getSeededCategoryID(t, app, accID, "Food & Dining")
	transportID := getSeededCategoryID(t, app, accID, "Transport")

	svc := ledger.New(app, time.UTC)
	entry, err := svc.Create(context.Background(), accID, user.Id, ledger.Input{
		Amount:        "250",
		CategoryID:    foodID,
		OccurredOn:    "2026-12-04",
		PaymentMethod: "cash",
		Note:          "original lunch",
	})
	if err != nil {
		t.Fatalf("seed entry failed: %v", err)
	}

	// 1. GET /expenses/{id}/edit (htmx) returns inline edit form with plain FormValue amount.
	(&tests.ApiScenario{
		Name:   "GET /expenses/{id}/edit htmx",
		Method: http.MethodGet,
		URL:    "/expenses/" + entry.ID + "/edit",
		Headers: map[string]string{
			"Cookie":     ui.SessionCookieName + "=" + tok,
			"HX-Request": "true",
		},
		ExpectedStatus: http.StatusOK,
		ExpectedContent: []string{
			`hx-put="/expenses/` + entry.ID + `"`,
			`value="250.00"`,
			`value="original lunch"`,
		},
		DisableTestAppCleanup: true,
		TestAppFactory:        func(t testing.TB) *tests.TestApp { return app },
	}).Test(t)

	// 2. GET /expenses/{id} (Cancel) returns the plain row.
	(&tests.ApiScenario{
		Name:   "GET /expenses/{id} cancel row",
		Method: http.MethodGet,
		URL:    "/expenses/" + entry.ID,
		Headers: map[string]string{
			"Cookie":     ui.SessionCookieName + "=" + tok,
			"HX-Request": "true",
		},
		ExpectedStatus:        http.StatusOK,
		ExpectedContent:       []string{`Food &amp; Dining`, `₹250`, `original lunch`},
		DisableTestAppCleanup: true,
		TestAppFactory:        func(t testing.TB) *tests.TestApp { return app },
	}).Test(t)

	// 3. PUT /expenses/{id} updates the row.
	updateForm := url.Values{
		"amount":         {"450.50"},
		"category_id":    {transportID},
		"occurred_on":    {"2026-12-04"},
		"payment_method": {"upi"},
		"note":           {"auto ride"},
	}
	(&tests.ApiScenario{
		Name:   "PUT /expenses/{id} updates row",
		Method: http.MethodPut,
		URL:    "/expenses/" + entry.ID,
		Headers: map[string]string{
			"Cookie":       ui.SessionCookieName + "=" + tok,
			"Content-Type": "application/x-www-form-urlencoded",
			"HX-Request":   "true",
		},
		Body:                  strings.NewReader(updateForm.Encode()),
		ExpectedStatus:        http.StatusOK,
		ExpectedContent:       []string{`Transport`, `₹450.50`, `auto ride`, `UPI`},
		DisableTestAppCleanup: true,
		TestAppFactory:        func(t testing.TB) *tests.TestApp { return app },
	}).Test(t)

	// 4. DELETE /expenses/{id} soft-deletes and returns status with Undo.
	(&tests.ApiScenario{
		Name:   "DELETE /expenses/{id} soft-deletes with Undo",
		Method: http.MethodDelete,
		URL:    "/expenses/" + entry.ID,
		Headers: map[string]string{
			"Cookie":     ui.SessionCookieName + "=" + tok,
			"HX-Request": "true",
		},
		ExpectedStatus: http.StatusOK,
		ExpectedContent: []string{
			`role="status"`,
			`Deleted: ₹450.50 Transport.`,
			`hx-post="/expenses/` + entry.ID + `/restore"`,
			`Undo`,
		},
		DisableTestAppCleanup: true,
		TestAppFactory:        func(t testing.TB) *tests.TestApp { return app },
	}).Test(t)

	// 5. POST /expenses/{id}/restore brings the row back.
	(&tests.ApiScenario{
		Name:   "POST /expenses/{id}/restore brings row back",
		Method: http.MethodPost,
		URL:    "/expenses/" + entry.ID + "/restore",
		Headers: map[string]string{
			"Cookie":     ui.SessionCookieName + "=" + tok,
			"HX-Request": "true",
		},
		ExpectedStatus:  http.StatusOK,
		ExpectedContent: []string{`Transport`, `₹450.50`, `auto ride`},
		TestAppFactory:  func(t testing.TB) *tests.TestApp { return app },
	}).Test(t)
}

func TestOtherAccountExpenseReturns404(t *testing.T) {
	app, userA, _ := newSeededApp(t)
	defer app.Cleanup()

	accA := userA.GetString("account")
	foodA := getSeededCategoryID(t, app, accA, "Food & Dining")
	_, tokenB := createSecondAccountUser(t, app)

	svc := ledger.New(app, time.UTC)
	entryA, err := svc.Create(context.Background(), accA, userA.Id, ledger.Input{
		Amount:     "300",
		CategoryID: foodA,
		OccurredOn: "2026-12-04",
		Note:       "private A expense",
	})
	if err != nil {
		t.Fatalf("seed entryA failed: %v", err)
	}

	cases := []struct {
		name   string
		method string
		path   string
		body   string
	}{
		{"GET row", http.MethodGet, "/expenses/" + entryA.ID, ""},
		{"GET edit", http.MethodGet, "/expenses/" + entryA.ID + "/edit", ""},
		{"PUT update", http.MethodPut, "/expenses/" + entryA.ID, "amount=100&occurred_on=2026-12-04"},
		{"DELETE soft-delete", http.MethodDelete, "/expenses/" + entryA.ID, ""},
		{"POST restore", http.MethodPost, "/expenses/" + entryA.ID + "/restore", ""},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			headers := map[string]string{
				"Cookie":     ui.SessionCookieName + "=" + tokenB,
				"HX-Request": "true",
			}
			var bodyReader *strings.Reader
			if tc.body != "" {
				headers["Content-Type"] = "application/x-www-form-urlencoded"
				bodyReader = strings.NewReader(tc.body)
			} else {
				bodyReader = strings.NewReader("")
			}
			(&tests.ApiScenario{
				Name:                  "other account " + tc.name + " returns 404",
				Method:                tc.method,
				URL:                   tc.path,
				Headers:               headers,
				Body:                  bodyReader,
				ExpectedStatus:        http.StatusNotFound,
				ExpectedContent:       []string{"Expense not found."},
				DisableTestAppCleanup: true,
				TestAppFactory:        func(t testing.TB) *tests.TestApp { return app },
			}).Test(t)
		})
	}
}

func TestLedgerLoadMoreAndFilters(t *testing.T) {
	app, user, tok := newSeededApp(t)
	defer app.Cleanup()

	accID := user.GetString("account")
	foodID := getSeededCategoryID(t, app, accID, "Food & Dining")
	transportID := getSeededCategoryID(t, app, accID, "Transport")

	svc := ledger.New(app, time.UTC)
	// Seed 28 Food entries (₹100 each = ₹2,800) + 2 Transport entries (₹500 each = ₹1,000) in 2026-12.
	// Total for 2026-12 = ₹3,800 across 30 rows (2 pages: 25 + 5).
	for i := 1; i <= 28; i++ {
		day := (i % 20) + 1
		if _, err := svc.Create(context.Background(), accID, user.Id, ledger.Input{
			Amount:     "100",
			CategoryID: foodID,
			OccurredOn: fmt.Sprintf("2026-12-%02d", day),
			Note:       fmt.Sprintf("meal %02d", i),
		}); err != nil {
			t.Fatalf("seed food %d failed: %v", i, err)
		}
	}
	for i := 1; i <= 2; i++ {
		if _, err := svc.Create(context.Background(), accID, user.Id, ledger.Input{
			Amount:     "500",
			CategoryID: transportID,
			OccurredOn: "2026-12-22",
			Note:       fmt.Sprintf("cab %02d", i),
		}); err != nil {
			t.Fatalf("seed transport %d failed: %v", i, err)
		}
	}

	// Page 1: Total this filter = ₹3,800 (all 30 rows), 25 rows rendered, Load more present.
	var loadMoreURL string
	loadMoreRe := regexp.MustCompile(`hx-get="([^"]+)"`)

	(&tests.ApiScenario{
		Name:   "GET /ledger page 1 shows full-filter total and Load more",
		Method: http.MethodGet,
		URL:    "/ledger?month=2026-12",
		Headers: map[string]string{
			"Cookie": ui.SessionCookieName + "=" + tok,
		},
		ExpectedStatus: http.StatusOK,
		ExpectedContent: []string{
			`Total this filter: ₹3,800`,
			`Load more`,
			`class="ledger-sticky"`,
		},
		DisableTestAppCleanup: true,
		TestAppFactory:        func(t testing.TB) *tests.TestApp { return app },
		AfterTestFunc: func(t testing.TB, app *tests.TestApp, res *http.Response) {
			raw, err := io.ReadAll(res.Body)
			if err != nil {
				t.Fatalf("ReadAll page 1 failed: %v", err)
			}
			body := string(raw)
			if got := strings.Count(body, `class="expense-row"`); got != 25 {
				t.Errorf("page 1 rendered %d expense rows, want 25", got)
			}
			idx := strings.Index(body, `id="load-more-wrap"`)
			if idx == -1 {
				t.Fatal("missing load-more-wrap on page 1")
			}
			m := loadMoreRe.FindStringSubmatch(body[idx:])
			if len(m) < 2 {
				t.Fatalf("failed to extract hx-get from load-more-wrap")
			}
			loadMoreURL = strings.ReplaceAll(m[1], "&amp;", "&")
		},
	}).Test(t)

	if loadMoreURL == "" {
		t.Fatal("loadMoreURL was empty after page 1")
	}

	// Page 2 (htmx Load more): returns remaining 5 rows and NO Load more button.
	(&tests.ApiScenario{
		Name:   "GET /ledger Load more returns remaining 5 rows and removes button",
		Method: http.MethodGet,
		URL:    loadMoreURL,
		Headers: map[string]string{
			"Cookie":     ui.SessionCookieName + "=" + tok,
			"HX-Request": "true",
		},
		ExpectedStatus:        http.StatusOK,
		ExpectedContent:       []string{`class="expense-row"`},
		NotExpectedContent:    []string{`id="load-more-wrap"`, `Load more`, `ledger-sticky`},
		DisableTestAppCleanup: true,
		TestAppFactory:        func(t testing.TB) *tests.TestApp { return app },
		AfterTestFunc: func(t testing.TB, app *tests.TestApp, res *http.Response) {
			raw, err := io.ReadAll(res.Body)
			if err != nil {
				t.Fatalf("ReadAll page 2 failed: %v", err)
			}
			if got := strings.Count(string(raw), `class="expense-row"`); got != 5 {
				t.Errorf("page 2 rendered %d expense rows, want 5", got)
			}
		},
	}).Test(t)

	// Category filter narrows to Transport (2 rows, Total = ₹1,000, no Load more).
	(&tests.ApiScenario{
		Name:   "GET /ledger filtered by category updates rows and total",
		Method: http.MethodGet,
		URL:    "/ledger?month=2026-12&category=" + transportID,
		Headers: map[string]string{
			"Cookie":     ui.SessionCookieName + "=" + tok,
			"HX-Request": "true",
			"HX-Target":  "ledger-results",
		},
		ExpectedStatus:        http.StatusOK,
		ExpectedContent:       []string{`Total this filter: ₹1,000`, `cab 01`, `cab 02`},
		NotExpectedContent:    []string{`Load more`, `meal 01`},
		DisableTestAppCleanup: true,
		TestAppFactory:        func(t testing.TB) *tests.TestApp { return app },
	}).Test(t)

	// Search filter narrows to "cab 02" (1 row, Total = ₹500).
	(&tests.ApiScenario{
		Name:   "GET /ledger filtered by search q updates rows and total",
		Method: http.MethodGet,
		URL:    "/ledger?month=2026-12&q=cab+02",
		Headers: map[string]string{
			"Cookie":     ui.SessionCookieName + "=" + tok,
			"HX-Request": "true",
			"HX-Target":  "ledger-results",
		},
		ExpectedStatus:        http.StatusOK,
		ExpectedContent:       []string{`Total this filter: ₹500`, `cab 02`},
		NotExpectedContent:    []string{`cab 01`, `meal 01`},
		DisableTestAppCleanup: true,
		TestAppFactory:        func(t testing.TB) *tests.TestApp { return app },
	}).Test(t)
}

func TestLedgerTotalOOBRefresh(t *testing.T) {
	app, user, tok := newSeededApp(t)
	defer app.Cleanup()

	accID := user.GetString("account")
	foodID := getSeededCategoryID(t, app, accID, "Food & Dining")
	transportID := getSeededCategoryID(t, app, accID, "Transport")

	ist, err := time.LoadLocation("Asia/Kolkata")
	if err != nil {
		t.Fatalf("load Asia/Kolkata: %v", err)
	}
	svc := ledger.New(app, ist)
	today := svc.Today()
	curMonth := svc.CurrentMonth()

	// Seed 4 entries in the current month:
	//   entry1: Food, ₹100, "filter coffee morning"   (matches category=Food & q=coffee)
	//   entry2: Food, ₹250, "filter coffee evening"   (matches category=Food & q=coffee)
	//   entry3: Food, ₹400, "lunch thali"             (Food only)
	//   entry4: Transport, ₹500, "coffee shop auto"   (q=coffee only)
	// Filtered total = ₹350; unfiltered current-month total = ₹1,250.
	entry1, err := svc.Create(context.Background(), accID, user.Id, ledger.Input{
		Amount:     "100",
		CategoryID: foodID,
		OccurredOn: today,
		Note:       "filter coffee morning",
	})
	if err != nil {
		t.Fatalf("seed entry1: %v", err)
	}
	for _, in := range []ledger.Input{
		{Amount: "250", CategoryID: foodID, OccurredOn: today, Note: "filter coffee evening"},
		{Amount: "400", CategoryID: foodID, OccurredOn: today, Note: "lunch thali"},
		{Amount: "500", CategoryID: transportID, OccurredOn: today, Note: "coffee shop auto"},
	} {
		if _, err := svc.Create(context.Background(), accID, user.Id, in); err != nil {
			t.Fatalf("seed entry (%s): %v", in.Note, err)
		}
	}

	filteredURL := fmt.Sprintf("http://127.0.0.1:8090/ledger?month=%s&category=%s&q=coffee", curMonth, foodID)

	// Confirm GET /ledger exposes stable id="ledger-total" with initial filtered total ₹350.
	(&tests.ApiScenario{
		Name:   "GET /ledger exposes stable id=ledger-total",
		Method: http.MethodGet,
		URL:    fmt.Sprintf("/ledger?month=%s&category=%s&q=coffee", curMonth, foodID),
		Headers: map[string]string{
			"Cookie": ui.SessionCookieName + "=" + tok,
		},
		ExpectedStatus: http.StatusOK,
		ExpectedContent: []string{
			`<span id="ledger-total" class="ledger-total">Total this filter: ₹350</span>`,
		},
		DisableTestAppCleanup: true,
		TestAppFactory:        func(t testing.TB) *tests.TestApp { return app },
	}).Test(t)

	// (a) PUT /expenses/{id} changing amount ₹100 -> ₹175 refreshes filtered OOB total to ₹425.
	editForm := url.Values{
		"amount":      {"175"},
		"category_id": {foodID},
		"occurred_on": {today},
		"note":        {"filter coffee morning"},
	}
	(&tests.ApiScenario{
		Name:   "PUT /expenses/{id} emits OOB total for active filter",
		Method: http.MethodPut,
		URL:    "/expenses/" + entry1.ID,
		Headers: map[string]string{
			"Cookie":         ui.SessionCookieName + "=" + tok,
			"Content-Type":   "application/x-www-form-urlencoded",
			"HX-Request":     "true",
			"HX-Current-URL": filteredURL,
		},
		Body:           strings.NewReader(editForm.Encode()),
		ExpectedStatus: http.StatusOK,
		ExpectedContent: []string{
			`₹175`,
			`<span id="ledger-total" class="ledger-total" hx-swap-oob="true">Total this filter: ₹425</span>`,
		},
		DisableTestAppCleanup: true,
		TestAppFactory:        func(t testing.TB) *tests.TestApp { return app },
	}).Test(t)

	// (b) DELETE /expenses/{id} refreshes filtered OOB total to ₹250.
	(&tests.ApiScenario{
		Name:   "DELETE /expenses/{id} emits OOB total for active filter",
		Method: http.MethodDelete,
		URL:    "/expenses/" + entry1.ID,
		Headers: map[string]string{
			"Cookie":         ui.SessionCookieName + "=" + tok,
			"HX-Request":     "true",
			"HX-Current-URL": filteredURL,
		},
		ExpectedStatus: http.StatusOK,
		ExpectedContent: []string{
			`Deleted: ₹175 Food &amp; Dining.`,
			`<span id="ledger-total" class="ledger-total" hx-swap-oob="true">Total this filter: ₹250</span>`,
		},
		DisableTestAppCleanup: true,
		TestAppFactory:        func(t testing.TB) *tests.TestApp { return app },
	}).Test(t)

	// (c) POST /expenses/{id}/restore refreshes filtered OOB total back to ₹425.
	(&tests.ApiScenario{
		Name:   "POST /expenses/{id}/restore emits OOB total for active filter",
		Method: http.MethodPost,
		URL:    "/expenses/" + entry1.ID + "/restore",
		Headers: map[string]string{
			"Cookie":         ui.SessionCookieName + "=" + tok,
			"HX-Request":     "true",
			"HX-Current-URL": filteredURL,
		},
		ExpectedStatus: http.StatusOK,
		ExpectedContent: []string{
			`₹175`,
			`<span id="ledger-total" class="ledger-total" hx-swap-oob="true">Total this filter: ₹425</span>`,
		},
		DisableTestAppCleanup: true,
		TestAppFactory:        func(t testing.TB) *tests.TestApp { return app },
	}).Test(t)

	// (d) Missing or garbage HX-Current-URL falls back safely to current month with no filters (never errors).
	// Update entry1 to ₹200 so unfiltered current-month total becomes 200 + 250 + 400 + 500 = ₹1,350.
	fallbackCases := []struct {
		name       string
		currentURL string
		amount     string
		wantTotal  string
	}{
		{"missing HX-Current-URL", "", "200", "₹1,350"},
		{"unparseable HX-Current-URL", "://not-a-valid-url", "200", "₹1,350"},
		{"malformed query escape in HX-Current-URL", "http://127.0.0.1:8090/ledger?q=%ZZ", "200", "₹1,350"},
		{"invalid month in HX-Current-URL", "http://127.0.0.1:8090/ledger?month=not-a-month", "200", "₹1,350"},
	}
	for _, tc := range fallbackCases {
		t.Run(tc.name, func(t *testing.T) {
			f := url.Values{
				"amount":      {tc.amount},
				"category_id": {foodID},
				"occurred_on": {today},
				"note":        {"filter coffee morning"},
			}
			hdrs := map[string]string{
				"Cookie":       ui.SessionCookieName + "=" + tok,
				"Content-Type": "application/x-www-form-urlencoded",
				"HX-Request":   "true",
			}
			if tc.currentURL != "" {
				hdrs["HX-Current-URL"] = tc.currentURL
			}
			(&tests.ApiScenario{
				Name:           "fallback " + tc.name,
				Method:         http.MethodPut,
				URL:            "/expenses/" + entry1.ID,
				Headers:        hdrs,
				Body:           strings.NewReader(f.Encode()),
				ExpectedStatus: http.StatusOK,
				ExpectedContent: []string{
					`<span id="ledger-total" class="ledger-total" hx-swap-oob="true">Total this filter: ` + tc.wantTotal + `</span>`,
				},
				DisableTestAppCleanup: true,
				TestAppFactory:        func(t testing.TB) *tests.TestApp { return app },
			}).Test(t)
		})
	}

	// (e) Undo from /add (?from=add) skips #ledger-total OOB since total is not shown on /add.
	(&tests.ApiScenario{
		Name:   "DELETE /expenses/{id}?from=add omits ledger-total OOB",
		Method: http.MethodDelete,
		URL:    "/expenses/" + entry1.ID + "?from=add",
		Headers: map[string]string{
			"Cookie":         ui.SessionCookieName + "=" + tok,
			"HX-Request":     "true",
			"HX-Current-URL": "http://127.0.0.1:8090/add",
		},
		ExpectedStatus:        http.StatusOK,
		ExpectedContent:       []string{`id="recent-list"`},
		NotExpectedContent:    []string{`id="ledger-total"`},
		DisableTestAppCleanup: true,
		TestAppFactory:        func(t testing.TB) *tests.TestApp { return app },
	}).Test(t)
}
