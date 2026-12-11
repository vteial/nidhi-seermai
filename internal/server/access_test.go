package server

import (
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"strings"
	"testing"

	"github.com/pocketbase/dbx"
	"github.com/pocketbase/pocketbase/core"
	"github.com/pocketbase/pocketbase/tests"
	"github.com/vteial/nidhi-seermai/internal/config"
	"github.com/vteial/nidhi-seermai/internal/seed"
	_ "github.com/vteial/nidhi-seermai/migrations"
)

func testSeedConfig() config.Config {
	return config.Config{
		Port:          8090,
		Bind:          "127.0.0.1",
		PBDataDir:     "./pb_data",
		AuthMode:      "single",
		AppTZ:         "Asia/Kolkata",
		AIMode:        "rules",
		AdminEmail:    "admin@example.invalid",
		AdminPassword: "admin-test-pass",
		UserEmail:     "user@example.invalid",
		UserPassword:  "user-test-pass",
	}
}

func discardLogger() *slog.Logger {
	return slog.New(slog.NewJSONHandler(io.Discard, nil))
}

func TestSchemaAfterFreshStart(t *testing.T) {
	app, err := tests.NewTestApp(t.TempDir())
	if err != nil {
		t.Fatalf("NewTestApp failed: %v", err)
	}
	defer app.Cleanup()

	// 1. accounts
	accounts, err := app.FindCollectionByNameOrId("accounts")
	if err != nil {
		t.Fatalf("accounts collection missing: %v", err)
	}
	for _, field := range []string{"name", "type", "created", "updated"} {
		if accounts.Fields.GetByName(field) == nil {
			t.Errorf("accounts missing field %q", field)
		}
	}
	if accounts.CreateRule != nil || accounts.UpdateRule != nil || accounts.DeleteRule != nil {
		t.Errorf("accounts write rules must be nil (superuser-only)")
	}

	// 2. users
	users, err := app.FindCollectionByNameOrId("users")
	if err != nil {
		t.Fatalf("users collection missing: %v", err)
	}
	accRel, ok := users.Fields.GetByName("account").(*core.RelationField)
	if !ok || accRel == nil {
		t.Fatalf("users missing relation field 'account'")
	}
	if accRel.CollectionId != accounts.Id || accRel.MaxSelect != 1 {
		t.Errorf("users.account relation = (collectionId=%q, maxSelect=%d), want (%q, 1)", accRel.CollectionId, accRel.MaxSelect, accounts.Id)
	}
	if users.ListRule != nil || users.CreateRule != nil || users.DeleteRule != nil {
		t.Errorf("users list/create/delete rules must be nil (signups off)")
	}

	// 3. categories
	categories, err := app.FindCollectionByNameOrId("categories")
	if err != nil {
		t.Fatalf("categories collection missing: %v", err)
	}
	for _, field := range []string{"account", "name", "archived", "created", "updated"} {
		if categories.Fields.GetByName(field) == nil {
			t.Errorf("categories missing field %q", field)
		}
	}
	if categories.DeleteRule != nil {
		t.Errorf("categories DeleteRule must be nil (superuser-only)")
	}
	if !hasIndexContaining(categories.Indexes, "UNIQUE", "account", "lower(name)") {
		t.Errorf("categories missing unique index on (account, lower(name)); got %v", categories.Indexes)
	}

	// 4. ledger_entries
	ledger, err := app.FindCollectionByNameOrId("ledger_entries")
	if err != nil {
		t.Fatalf("ledger_entries collection missing: %v", err)
	}
	expectedLedgerFields := []string{
		"account", "direction", "amount_minor", "currency", "category",
		"occurred_on", "payment_method", "note", "receipt", "source",
		"ai_source_text", "ai_confidence", "created_by", "deleted_at",
		"created", "updated",
	}
	for _, field := range expectedLedgerFields {
		if ledger.Fields.GetByName(field) == nil {
			t.Errorf("ledger_entries missing field %q", field)
		}
	}
	if ledger.DeleteRule != nil {
		t.Errorf("ledger_entries DeleteRule must be nil (superuser-only)")
	}
	receiptField, ok := ledger.Fields.GetByName("receipt").(*core.FileField)
	if !ok || receiptField == nil {
		t.Fatalf("ledger_entries.receipt is not a FileField")
	}
	if receiptField.MaxSelect != 1 || receiptField.MaxSize != 5*1024*1024 {
		t.Errorf("receipt field limits = (maxSelect=%d, maxSize=%d), want (1, %d)", receiptField.MaxSelect, receiptField.MaxSize, 5*1024*1024)
	}
	if !receiptField.Protected {
		t.Errorf("receipt field must be protected so /api/files URLs need a file token")
	}
	if !hasIndexContaining(ledger.Indexes, "account", "deleted_at", "occurred_on") {
		t.Errorf("ledger_entries missing index on (account, deleted_at, occurred_on); got %v", ledger.Indexes)
	}
	if !hasIndexContaining(ledger.Indexes, "account", "category") {
		t.Errorf("ledger_entries missing index on (account, category); got %v", ledger.Indexes)
	}
}

func hasIndexContaining(indexes []string, substrings ...string) bool {
	for _, idx := range indexes {
		lower := strings.ToLower(idx)
		all := true
		for _, sub := range substrings {
			if !strings.Contains(lower, strings.ToLower(sub)) {
				all = false
				break
			}
		}
		if all {
			return true
		}
	}
	return false
}

type twoAccountFixture struct {
	accountA  *core.Record
	userA     *core.Record
	tokenA    string
	foodCatA  *core.Record
	otherCatA *core.Record
	entryA    *core.Record
	accountB  *core.Record
	userB     *core.Record
	tokenB    string
	categoryB *core.Record
}

func setupTwoAccountFixture(t testing.TB, app core.App) twoAccountFixture {
	t.Helper()

	cfg := testSeedConfig()
	if err := seed.Run(app, cfg, discardLogger()); err != nil {
		t.Fatalf("seed.Run failed: %v", err)
	}

	accountA, err := app.FindFirstRecordByFilter("accounts", "type = 'personal'")
	if err != nil {
		t.Fatalf("find personal account failed: %v", err)
	}
	userA, err := app.FindAuthRecordByEmail("users", cfg.UserEmail)
	if err != nil {
		t.Fatalf("find userA failed: %v", err)
	}
	tokenA, err := userA.NewAuthToken()
	if err != nil {
		t.Fatalf("userA.NewAuthToken failed: %v", err)
	}
	foodCatA, err := app.FindFirstRecordByFilter("categories", "account = {:acc} && name = 'Food & Dining'", dbx.Params{"acc": accountA.Id})
	if err != nil {
		t.Fatalf("find Food & Dining category failed: %v", err)
	}
	otherCatA, err := app.FindFirstRecordByFilter("categories", "account = {:acc} && name = 'Other'", dbx.Params{"acc": accountA.Id})
	if err != nil {
		t.Fatalf("find Other category failed: %v", err)
	}

	ledgerCol, err := app.FindCollectionByNameOrId("ledger_entries")
	if err != nil {
		t.Fatalf("find ledger_entries collection failed: %v", err)
	}
	entryA := core.NewRecord(ledgerCol)
	entryA.Set("account", accountA.Id)
	entryA.Set("direction", "out")
	entryA.Set("amount_minor", 25000)
	entryA.Set("category", foodCatA.Id)
	entryA.Set("occurred_on", "2026-12-01 00:00:00.000Z")
	entryA.Set("payment_method", "upi")
	entryA.Set("note", "lunch fixture")
	entryA.Set("created_by", userA.Id)
	if err := app.Save(entryA); err != nil {
		t.Fatalf("save entryA failed: %v", err)
	}
	if entryA.GetString("currency") != "INR" {
		t.Fatalf("entryA currency = %q, want INR", entryA.GetString("currency"))
	}
	if entryA.GetString("source") != "manual" {
		t.Fatalf("entryA source = %q, want manual", entryA.GetString("source"))
	}

	// Second account + user + category for cross-account isolation tests.
	accountsCol, _ := app.FindCollectionByNameOrId("accounts")
	accountB := core.NewRecord(accountsCol)
	accountB.Set("name", "Second Account")
	accountB.Set("type", "personal")
	if err := app.Save(accountB); err != nil {
		t.Fatalf("save accountB failed: %v", err)
	}

	usersCol, _ := app.FindCollectionByNameOrId("users")
	userB := core.NewRecord(usersCol)
	userB.SetEmail("other-user@example.invalid")
	userB.SetPassword("other-user-pass")
	userB.SetVerified(true)
	userB.Set("account", accountB.Id)
	if err := app.Save(userB); err != nil {
		t.Fatalf("save userB failed: %v", err)
	}
	tokenB, err := userB.NewAuthToken()
	if err != nil {
		t.Fatalf("userB.NewAuthToken failed: %v", err)
	}

	catCol, _ := app.FindCollectionByNameOrId("categories")
	categoryB := core.NewRecord(catCol)
	categoryB.Set("account", accountB.Id)
	categoryB.Set("name", "Food & Dining")
	categoryB.Set("archived", false)
	if err := app.Save(categoryB); err != nil {
		t.Fatalf("save categoryB failed: %v", err)
	}

	return twoAccountFixture{
		accountA:  accountA,
		userA:     userA,
		tokenA:    tokenA,
		foodCatA:  foodCatA,
		otherCatA: otherCatA,
		entryA:    entryA,
		accountB:  accountB,
		userB:     userB,
		tokenB:    tokenB,
		categoryB: categoryB,
	}
}

func TestAccessRulesAndCategoryProtection(t *testing.T) {
	newApp := func(t testing.TB) (*tests.TestApp, twoAccountFixture) {
		app, err := tests.NewTestApp(t.TempDir())
		if err != nil {
			t.Fatalf("NewTestApp failed: %v", err)
		}
		Register(app, testSeedConfig(), discardLogger())
		fix := setupTwoAccountFixture(t, app)
		return app, fix
	}

	t.Run("unauthenticated list ledger_entries returns empty", func(t *testing.T) {
		scenario := tests.ApiScenario{
			Name:           "unauth list ledger_entries",
			Method:         http.MethodGet,
			URL:            "/api/collections/ledger_entries/records",
			ExpectedStatus: http.StatusOK,
			ExpectedContent: []string{
				`"items":[]`,
				`"totalItems":0`,
			},
			TestAppFactory: func(t testing.TB) *tests.TestApp {
				app, _ := newApp(t)
				return app
			},
		}
		scenario.Test(t)
	})

	t.Run("unauthenticated list categories returns empty", func(t *testing.T) {
		scenario := tests.ApiScenario{
			Name:           "unauth list categories",
			Method:         http.MethodGet,
			URL:            "/api/collections/categories/records",
			ExpectedStatus: http.StatusOK,
			ExpectedContent: []string{
				`"items":[]`,
				`"totalItems":0`,
			},
			TestAppFactory: func(t testing.TB) *tests.TestApp {
				app, _ := newApp(t)
				return app
			},
		}
		scenario.Test(t)
	})

	t.Run("unauthenticated create ledger_entries is rejected", func(t *testing.T) {
		app, fix := newApp(t)
		scenario := tests.ApiScenario{
			Name:   "unauth create ledger_entries",
			Method: http.MethodPost,
			URL:    "/api/collections/ledger_entries/records",
			Body: strings.NewReader(fmt.Sprintf(
				`{"account":%q,"direction":"out","amount_minor":500,"category":%q,"occurred_on":"2026-12-02 00:00:00.000Z","created_by":%q}`,
				fix.accountA.Id, fix.foodCatA.Id, fix.userA.Id,
			)),
			ExpectedStatus: http.StatusBadRequest,
			ExpectedContent: []string{
				`"status":400`,
				`Failed to create record.`,
			},
			TestAppFactory: func(t testing.TB) *tests.TestApp { return app },
			AfterTestFunc: func(t testing.TB, app *tests.TestApp, res *http.Response) {
				n, err := app.CountRecords("ledger_entries")
				if err != nil || n != 1 {
					t.Errorf("ledger_entries count = %d (err=%v), want 1", n, err)
				}
			},
		}
		scenario.Test(t)
	})

	t.Run("public user signup is rejected", func(t *testing.T) {
		scenario := tests.ApiScenario{
			Name:   "public user signup rejected",
			Method: http.MethodPost,
			URL:    "/api/collections/users/records",
			Body: strings.NewReader(
				`{"email":"signup@example.invalid","password":"signup-password","passwordConfirm":"signup-password"}`,
			),
			ExpectedStatus: http.StatusForbidden,
			ExpectedContent: []string{
				`"status":403`,
			},
			TestAppFactory: func(t testing.TB) *tests.TestApp {
				app, _ := newApp(t)
				return app
			},
		}
		scenario.Test(t)
	})

	t.Run("second account user cannot see account A categories or ledger entries", func(t *testing.T) {
		app, fix := newApp(t)
		scenario := tests.ApiScenario{
			Name:           "userB list ledger_entries sees none of accountA",
			Method:         http.MethodGet,
			URL:            "/api/collections/ledger_entries/records",
			Headers:        map[string]string{"Authorization": fix.tokenB},
			ExpectedStatus: http.StatusOK,
			ExpectedContent: []string{
				`"items":[]`,
				`"totalItems":0`,
			},
			NotExpectedContent: []string{fix.entryA.Id},
			TestAppFactory:     func(t testing.TB) *tests.TestApp { return app },
		}
		scenario.Test(t)

		app2, fix2 := newApp(t)
		scenarioCat := tests.ApiScenario{
			Name:               "userB list categories sees only accountB",
			Method:             http.MethodGet,
			URL:                "/api/collections/categories/records",
			Headers:            map[string]string{"Authorization": fix2.tokenB},
			ExpectedStatus:     http.StatusOK,
			ExpectedContent:    []string{`"totalItems":1`, fix2.categoryB.Id},
			NotExpectedContent: []string{fix2.foodCatA.Id, fix2.otherCatA.Id},
			TestAppFactory:     func(t testing.TB) *tests.TestApp { return app2 },
		}
		scenarioCat.Test(t)
	})

	t.Run("second account user cannot update or create into account A categories or ledger entries", func(t *testing.T) {
		// Update account A's category as userB -> 404 (filtered out by UpdateRule).
		app1, fix1 := newApp(t)
		(&tests.ApiScenario{
			Name:            "userB cannot update accountA category",
			Method:          http.MethodPatch,
			URL:             "/api/collections/categories/records/" + fix1.foodCatA.Id,
			Headers:         map[string]string{"Authorization": fix1.tokenB},
			Body:            strings.NewReader(`{"name":"Hijacked"}`),
			ExpectedStatus:  http.StatusNotFound,
			ExpectedContent: []string{`"status":404`},
			TestAppFactory:  func(t testing.TB) *tests.TestApp { return app1 },
		}).Test(t)

		// Create category into account A as userB -> 400 (CreateRule fails).
		app2, fix2 := newApp(t)
		(&tests.ApiScenario{
			Name:            "userB cannot create category in accountA",
			Method:          http.MethodPost,
			URL:             "/api/collections/categories/records",
			Headers:         map[string]string{"Authorization": fix2.tokenB},
			Body:            strings.NewReader(fmt.Sprintf(`{"account":%q,"name":"Injected"}`, fix2.accountA.Id)),
			ExpectedStatus:  http.StatusBadRequest,
			ExpectedContent: []string{`"status":400`, `Failed to create record.`},
			TestAppFactory:  func(t testing.TB) *tests.TestApp { return app2 },
			AfterTestFunc: func(t testing.TB, app *tests.TestApp, res *http.Response) {
				n, err := app.CountRecords("categories", dbx.HashExp{"account": fix2.accountA.Id})
				if err != nil || n != 10 {
					t.Errorf("accountA categories count = %d (err=%v), want 10", n, err)
				}
			},
		}).Test(t)

		// Update account A's ledger entry as userB -> 404.
		app3, fix3 := newApp(t)
		(&tests.ApiScenario{
			Name:            "userB cannot update accountA ledger entry",
			Method:          http.MethodPatch,
			URL:             "/api/collections/ledger_entries/records/" + fix3.entryA.Id,
			Headers:         map[string]string{"Authorization": fix3.tokenB},
			Body:            strings.NewReader(`{"note":"hijacked"}`),
			ExpectedStatus:  http.StatusNotFound,
			ExpectedContent: []string{`"status":404`},
			TestAppFactory:  func(t testing.TB) *tests.TestApp { return app3 },
		}).Test(t)

		// Create ledger entry into account A as userB -> 400 (CreateRule fails).
		app4, fix4 := newApp(t)
		(&tests.ApiScenario{
			Name:    "userB cannot create ledger entry in accountA",
			Method:  http.MethodPost,
			URL:     "/api/collections/ledger_entries/records",
			Headers: map[string]string{"Authorization": fix4.tokenB},
			Body: strings.NewReader(fmt.Sprintf(
				`{"account":%q,"direction":"out","amount_minor":1000,"category":%q,"occurred_on":"2026-12-02 00:00:00.000Z","created_by":%q}`,
				fix4.accountA.Id, fix4.foodCatA.Id, fix4.userB.Id,
			)),
			ExpectedStatus:  http.StatusBadRequest,
			ExpectedContent: []string{`"status":400`, `Failed to create record.`},
			TestAppFactory:  func(t testing.TB) *tests.TestApp { return app4 },
			AfterTestFunc: func(t testing.TB, app *tests.TestApp, res *http.Response) {
				n, err := app.CountRecords("ledger_entries")
				if err != nil || n != 1 {
					t.Errorf("ledger_entries count = %d (err=%v), want 1", n, err)
				}
			},
		}).Test(t)

		// Create ledger entry in own account spoofing created_by = userA -> 400 (CreateRule fails).
		app5, fix5 := newApp(t)
		(&tests.ApiScenario{
			Name:    "userB cannot spoof created_by",
			Method:  http.MethodPost,
			URL:     "/api/collections/ledger_entries/records",
			Headers: map[string]string{"Authorization": fix5.tokenB},
			Body: strings.NewReader(fmt.Sprintf(
				`{"account":%q,"direction":"out","amount_minor":1000,"category":%q,"occurred_on":"2026-12-02 00:00:00.000Z","created_by":%q}`,
				fix5.accountB.Id, fix5.categoryB.Id, fix5.userA.Id,
			)),
			ExpectedStatus:  http.StatusBadRequest,
			ExpectedContent: []string{`"status":400`, `Failed to create record.`},
			TestAppFactory:  func(t testing.TB) *tests.TestApp { return app5 },
			AfterTestFunc: func(t testing.TB, app *tests.TestApp, res *http.Response) {
				n, err := app.CountRecords("ledger_entries")
				if err != nil || n != 1 {
					t.Errorf("ledger_entries count = %d (err=%v), want 1", n, err)
				}
			},
		}).Test(t)
	})

	t.Run("user cannot delete category or ledger entry", func(t *testing.T) {
		app1, fix1 := newApp(t)
		(&tests.ApiScenario{
			Name:            "userA cannot delete own category",
			Method:          http.MethodDelete,
			URL:             "/api/collections/categories/records/" + fix1.foodCatA.Id,
			Headers:         map[string]string{"Authorization": fix1.tokenA},
			ExpectedStatus:  http.StatusForbidden,
			ExpectedContent: []string{`"status":403`},
			TestAppFactory:  func(t testing.TB) *tests.TestApp { return app1 },
		}).Test(t)

		app2, fix2 := newApp(t)
		(&tests.ApiScenario{
			Name:            "userA cannot delete own ledger entry",
			Method:          http.MethodDelete,
			URL:             "/api/collections/ledger_entries/records/" + fix2.entryA.Id,
			Headers:         map[string]string{"Authorization": fix2.tokenA},
			ExpectedStatus:  http.StatusForbidden,
			ExpectedContent: []string{`"status":403`},
			TestAppFactory:  func(t testing.TB) *tests.TestApp { return app2 },
		}).Test(t)
	})

	t.Run("userA can read own account, create own ledger entry, and cannot reassign users.account", func(t *testing.T) {
		app1, fix1 := newApp(t)
		(&tests.ApiScenario{
			Name:               "userA lists only own account",
			Method:             http.MethodGet,
			URL:                "/api/collections/accounts/records",
			Headers:            map[string]string{"Authorization": fix1.tokenA},
			ExpectedStatus:     http.StatusOK,
			ExpectedContent:    []string{`"totalItems":1`, fix1.accountA.Id},
			NotExpectedContent: []string{fix1.accountB.Id},
			TestAppFactory:     func(t testing.TB) *tests.TestApp { return app1 },
		}).Test(t)

		app2, fix2 := newApp(t)
		(&tests.ApiScenario{
			Name:    "userA creates own ledger entry with defaults",
			Method:  http.MethodPost,
			URL:     "/api/collections/ledger_entries/records",
			Headers: map[string]string{"Authorization": fix2.tokenA},
			Body: strings.NewReader(fmt.Sprintf(
				`{"account":%q,"direction":"out","amount_minor":12500,"category":%q,"occurred_on":"2026-12-03 00:00:00.000Z","created_by":%q}`,
				fix2.accountA.Id, fix2.foodCatA.Id, fix2.userA.Id,
			)),
			ExpectedStatus:  http.StatusOK,
			ExpectedContent: []string{`"currency":"INR"`, `"source":"manual"`, `"amount_minor":12500`},
			TestAppFactory:  func(t testing.TB) *tests.TestApp { return app2 },
		}).Test(t)

		app3, fix3 := newApp(t)
		(&tests.ApiScenario{
			Name:            "userA cannot reassign own users.account",
			Method:          http.MethodPatch,
			URL:             "/api/collections/users/records/" + fix3.userA.Id,
			Headers:         map[string]string{"Authorization": fix3.tokenA},
			Body:            strings.NewReader(fmt.Sprintf(`{"account":%q}`, fix3.accountB.Id)),
			ExpectedStatus:  http.StatusNotFound,
			ExpectedContent: []string{`"status":404`},
			TestAppFactory:  func(t testing.TB) *tests.TestApp { return app3 },
		}).Test(t)
	})

	t.Run("Other category cannot be renamed or archived while another category can", func(t *testing.T) {
		app1, fix1 := newApp(t)
		(&tests.ApiScenario{
			Name:            "renaming Other is rejected",
			Method:          http.MethodPatch,
			URL:             "/api/collections/categories/records/" + fix1.otherCatA.Id,
			Headers:         map[string]string{"Authorization": fix1.tokenA},
			Body:            strings.NewReader(`{"name":"Misc"}`),
			ExpectedStatus:  http.StatusBadRequest,
			ExpectedContent: []string{`Other`, `renamed`},
			TestAppFactory:  func(t testing.TB) *tests.TestApp { return app1 },
		}).Test(t)

		app2, fix2 := newApp(t)
		(&tests.ApiScenario{
			Name:            "archiving Other is rejected",
			Method:          http.MethodPatch,
			URL:             "/api/collections/categories/records/" + fix2.otherCatA.Id,
			Headers:         map[string]string{"Authorization": fix2.tokenA},
			Body:            strings.NewReader(`{"archived":true}`),
			ExpectedStatus:  http.StatusBadRequest,
			ExpectedContent: []string{`Other`, `archived`},
			TestAppFactory:  func(t testing.TB) *tests.TestApp { return app2 },
		}).Test(t)

		app3, fix3 := newApp(t)
		(&tests.ApiScenario{
			Name:            "renaming and archiving another category is allowed",
			Method:          http.MethodPatch,
			URL:             "/api/collections/categories/records/" + fix3.foodCatA.Id,
			Headers:         map[string]string{"Authorization": fix3.tokenA},
			Body:            strings.NewReader(`{"name":"Dining Out","archived":true}`),
			ExpectedStatus:  http.StatusOK,
			ExpectedContent: []string{`"name":"Dining Out"`, `"archived":true`},
			TestAppFactory:  func(t testing.TB) *tests.TestApp { return app3 },
		}).Test(t)
	})
}

func TestUniqueCategoryNamePerAccountCaseInsensitive(t *testing.T) {
	app, err := tests.NewTestApp(t.TempDir())
	if err != nil {
		t.Fatalf("NewTestApp failed: %v", err)
	}
	defer app.Cleanup()

	Register(app, testSeedConfig(), discardLogger())
	fix := setupTwoAccountFixture(t, app)

	catCol, err := app.FindCollectionByNameOrId("categories")
	if err != nil {
		t.Fatalf("find categories collection failed: %v", err)
	}

	// Same account, different case ("groceries" vs seeded "Groceries") -> must fail.
	dup := core.NewRecord(catCol)
	dup.Set("account", fix.accountA.Id)
	dup.Set("name", "groceries")
	if err := app.Save(dup); err == nil {
		t.Fatal("expected case-insensitive duplicate category in same account to fail, got nil")
	}

	// Different account, same name ("Groceries") -> must succeed.
	otherAccCat := core.NewRecord(catCol)
	otherAccCat.Set("account", fix.accountB.Id)
	otherAccCat.Set("name", "Groceries")
	if err := app.Save(otherAccCat); err != nil {
		t.Fatalf("expected same category name in a different account to succeed, got error: %v", err)
	}
}
