package migrations_test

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

func stepsFromMigration(t *testing.T, targetFile string) int {
	t.Helper()
	items := core.AppMigrations.Items()
	for i, item := range items {
		if item.File == targetFile {
			return len(items) - i
		}
	}
	t.Fatalf("migration %q not registered in core.AppMigrations", targetFile)
	return 0
}

func TestB1MigrationUpDownIdempotentAndExistingLedger(t *testing.T) {
	app, err := tests.NewTestApp(t.TempDir())
	if err != nil {
		t.Fatalf("NewTestApp failed: %v", err)
	}
	defer app.Cleanup()

	// 1. Verify up migration applied on fresh data dir.
	billsCol, err := app.FindCollectionByNameOrId("recurring_bills")
	if err != nil {
		t.Fatalf("recurring_bills collection missing: %v", err)
	}

	expectedFields := []string{
		"account", "name", "amount_minor", "category", "payment_method",
		"cycle", "due_date", "anchor_day", "note", "active", "deleted_at",
		"created", "updated",
	}
	for _, f := range expectedFields {
		if billsCol.Fields.GetByName(f) == nil {
			t.Errorf("recurring_bills missing field %q", f)
		}
	}

	accountsCol, err := app.FindCollectionByNameOrId("accounts")
	if err != nil {
		t.Fatalf("accounts collection missing: %v", err)
	}
	categoriesCol, err := app.FindCollectionByNameOrId("categories")
	if err != nil {
		t.Fatalf("categories collection missing: %v", err)
	}

	accRel, ok := billsCol.Fields.GetByName("account").(*core.RelationField)
	if !ok || !accRel.Required || accRel.MaxSelect != 1 || accRel.CollectionId != accountsCol.Id {
		t.Errorf("recurring_bills.account unexpected: %+v", accRel)
	}
	nameField, ok := billsCol.Fields.GetByName("name").(*core.TextField)
	if !ok || !nameField.Required || nameField.Pattern != `\S` {
		t.Errorf("recurring_bills.name unexpected: %+v", nameField)
	}
	amtField, ok := billsCol.Fields.GetByName("amount_minor").(*core.NumberField)
	if !ok || !amtField.OnlyInt || !amtField.Required || amtField.Min == nil || *amtField.Min != 1 {
		t.Errorf("recurring_bills.amount_minor unexpected: %+v", amtField)
	}
	catRel, ok := billsCol.Fields.GetByName("category").(*core.RelationField)
	if !ok || !catRel.Required || catRel.MaxSelect != 1 || catRel.CollectionId != categoriesCol.Id {
		t.Errorf("recurring_bills.category unexpected: %+v", catRel)
	}
	pmField, ok := billsCol.Fields.GetByName("payment_method").(*core.SelectField)
	if !ok || pmField.Required || pmField.MaxSelect != 1 || strings.Join(pmField.Values, ",") != "cash,card,upi,other" {
		t.Errorf("recurring_bills.payment_method unexpected: %+v", pmField)
	}
	cycleField, ok := billsCol.Fields.GetByName("cycle").(*core.SelectField)
	if !ok || !cycleField.Required || cycleField.MaxSelect != 1 || strings.Join(cycleField.Values, ",") != "monthly,quarterly,yearly,once" {
		t.Errorf("recurring_bills.cycle unexpected: %+v", cycleField)
	}
	dueField, ok := billsCol.Fields.GetByName("due_date").(*core.DateField)
	if !ok || !dueField.Required {
		t.Errorf("recurring_bills.due_date unexpected: %+v", dueField)
	}
	anchorField, ok := billsCol.Fields.GetByName("anchor_day").(*core.NumberField)
	if !ok || !anchorField.OnlyInt || anchorField.Min == nil || *anchorField.Min != 1 || anchorField.Max == nil || *anchorField.Max != 31 {
		t.Errorf("recurring_bills.anchor_day unexpected: %+v", anchorField)
	}

	if billsCol.ListRule == nil || billsCol.ViewRule == nil || billsCol.CreateRule == nil || billsCol.UpdateRule == nil || billsCol.DeleteRule != nil {
		t.Errorf("recurring_bills API rules unexpected: list=%v view=%v create=%v update=%v delete=%v",
			billsCol.ListRule, billsCol.ViewRule, billsCol.CreateRule, billsCol.UpdateRule, billsCol.DeleteRule)
	}
	if !hasIndexContaining(billsCol.Indexes, "account", "deleted_at", "due_date") {
		t.Errorf("recurring_bills missing index on (account, deleted_at, due_date): %v", billsCol.Indexes)
	}
	if !hasIndexContaining(billsCol.Indexes, "account", "category") {
		t.Errorf("recurring_bills missing index on (account, category): %v", billsCol.Indexes)
	}

	ledgerCol, err := app.FindCollectionByNameOrId("ledger_entries")
	if err != nil {
		t.Fatalf("ledger_entries collection missing: %v", err)
	}
	billRel, ok := ledgerCol.Fields.GetByName("bill").(*core.RelationField)
	if !ok || billRel == nil {
		t.Fatalf("ledger_entries missing bill relation field")
	}
	if billRel.CollectionId != billsCol.Id || billRel.Required || billRel.MaxSelect != 1 || billRel.CascadeDelete {
		t.Errorf("ledger_entries.bill unexpected: %+v", billRel)
	}
	if !hasIndexContaining(ledgerCol.Indexes, "account", "bill") {
		t.Errorf("ledger_entries missing index on (account, bill): %v", ledgerCol.Indexes)
	}

	// 2. Second Up run changes nothing.
	runner := core.NewMigrationsRunner(app, core.AppMigrations)
	applied, err := runner.Up()
	if err != nil {
		t.Fatalf("second runner.Up() failed: %v", err)
	}
	if len(applied) != 0 {
		t.Errorf("second runner.Up() applied %v, want 0", applied)
	}

	// 3. Simulate pre-B1 database: Down back to B1, seed M1 data + an existing ledger_entries row, then Up().
	downSteps := stepsFromMigration(t, "1733500000_b1_recurring_bills.go")
	reverted, err := runner.Down(downSteps)
	if err != nil {
		t.Fatalf("runner.Down(%d) failed: %v", downSteps, err)
	}
	if len(reverted) != downSteps || !strings.Contains(reverted[len(reverted)-1], "b1_recurring_bills") {
		t.Fatalf("reverted = %v, want %d steps ending with 1733500000_b1_recurring_bills.go", reverted, downSteps)
	}
	if _, err := app.FindCollectionByNameOrId("recurring_bills"); err == nil {
		t.Fatalf("recurring_bills still exists after Down(%d)", downSteps)
	}
	ledgerAfterDown, err := app.FindCollectionByNameOrId("ledger_entries")
	if err != nil {
		t.Fatalf("ledger_entries missing after Down(%d): %v", downSteps, err)
	}
	if ledgerAfterDown.Fields.GetByName("bill") != nil {
		t.Fatalf("ledger_entries.bill still exists after Down(%d)", downSteps)
	}

	cfg := config.Config{
		AdminEmail:    "admin@example.invalid",
		AdminPassword: "admin-test-password",
		UserEmail:     "user@example.invalid",
		UserPassword:  "user-test-password",
	}
	if err := seed.Run(app, cfg, slog.New(slog.NewJSONHandler(io.Discard, nil))); err != nil {
		t.Fatalf("seed.Run failed: %v", err)
	}
	acc, err := app.FindFirstRecordByFilter("accounts", "type = 'personal'")
	if err != nil {
		t.Fatalf("find personal account: %v", err)
	}
	usr, err := app.FindAuthRecordByEmail("users", cfg.UserEmail)
	if err != nil {
		t.Fatalf("find user: %v", err)
	}
	cat, err := app.FindFirstRecordByFilter("categories", "account = {:acc} && name = 'Bills & Utilities'", dbx.Params{"acc": acc.Id})
	if err != nil {
		t.Fatalf("find category: %v", err)
	}

	existingEntry := core.NewRecord(ledgerAfterDown)
	existingEntry.Set("account", acc.Id)
	existingEntry.Set("direction", "out")
	existingEntry.Set("amount_minor", 45000)
	existingEntry.Set("currency", "INR")
	existingEntry.Set("category", cat.Id)
	existingEntry.Set("occurred_on", "2026-12-01 00:00:00.000Z")
	existingEntry.Set("source", "manual")
	existingEntry.Set("note", "pre-b1 expense")
	existingEntry.Set("created_by", usr.Id)
	if err := app.Save(existingEntry); err != nil {
		t.Fatalf("save pre-B1 ledger entry: %v", err)
	}

	// Upgrade to B1 (and any later migrations).
	reapplied, err := runner.Up()
	if err != nil {
		t.Fatalf("upgrade runner.Up() failed: %v", err)
	}
	if len(reapplied) != downSteps {
		t.Fatalf("upgrade runner.Up() applied %v, want %d", reapplied, downSteps)
	}
	loadedExisting, err := app.FindRecordById("ledger_entries", existingEntry.Id)
	if err != nil {
		t.Fatalf("existing ledger entry failed to load after B1 up: %v", err)
	}
	if loadedExisting.GetInt("amount_minor") != 45000 || loadedExisting.GetString("note") != "pre-b1 expense" || loadedExisting.GetString("bill") != "" {
		t.Errorf("loaded existing entry unexpected: amount=%d note=%q bill=%q",
			loadedExisting.GetInt("amount_minor"), loadedExisting.GetString("note"), loadedExisting.GetString("bill"))
	}

	// Second Up after upgrade changes nothing.
	again, err := runner.Up()
	if err != nil || len(again) != 0 {
		t.Fatalf("second upgrade runner.Up() = (%v, %v), want empty", again, err)
	}

	// 4. Create a bill and a linked ledger entry, then run Down(downSteps) and verify clean rollback.
	billsCol2, err := app.FindCollectionByNameOrId("recurring_bills")
	if err != nil {
		t.Fatalf("find recurring_bills: %v", err)
	}
	billRec := core.NewRecord(billsCol2)
	billRec.Set("account", acc.Id)
	billRec.Set("name", "Internet")
	billRec.Set("amount_minor", 99900)
	billRec.Set("category", cat.Id)
	billRec.Set("cycle", "monthly")
	billRec.Set("due_date", "2026-12-10 00:00:00.000Z")
	billRec.Set("anchor_day", 10)
	billRec.Set("active", true)
	if err := app.Save(billRec); err != nil {
		t.Fatalf("save billRec: %v", err)
	}

	ledgerCol2, err := app.FindCollectionByNameOrId("ledger_entries")
	if err != nil {
		t.Fatalf("find ledger_entries: %v", err)
	}
	linkedEntry := core.NewRecord(ledgerCol2)
	linkedEntry.Set("account", acc.Id)
	linkedEntry.Set("direction", "out")
	linkedEntry.Set("amount_minor", 99900)
	linkedEntry.Set("currency", "INR")
	linkedEntry.Set("category", cat.Id)
	linkedEntry.Set("occurred_on", "2026-12-10 00:00:00.000Z")
	linkedEntry.Set("source", "manual")
	linkedEntry.Set("bill", billRec.Id)
	linkedEntry.Set("created_by", usr.Id)
	if err := app.Save(linkedEntry); err != nil {
		t.Fatalf("save linkedEntry: %v", err)
	}

	if _, err := runner.Down(downSteps); err != nil {
		t.Fatalf("Down(%d) with linked ledger entry failed: %v", downSteps, err)
	}
	if _, err := app.FindCollectionByNameOrId("recurring_bills"); err == nil {
		t.Fatalf("recurring_bills still exists after Down(%d)", downSteps)
	}
	if _, err := app.FindRecordById("ledger_entries", existingEntry.Id); err != nil {
		t.Errorf("existing ledger entry failed to load after Down(%d): %v", downSteps, err)
	}
	if _, err := app.FindRecordById("ledger_entries", linkedEntry.Id); err != nil {
		t.Errorf("linked ledger entry failed to load after Down(%d): %v", downSteps, err)
	}

	// Re-apply Up() cleanly.
	if _, err := runner.Up(); err != nil {
		t.Fatalf("final runner.Up() failed: %v", err)
	}
}

func TestB1RecurringBillsSchemaValidation(t *testing.T) {
	app, err := tests.NewTestApp(t.TempDir())
	if err != nil {
		t.Fatalf("NewTestApp failed: %v", err)
	}
	defer app.Cleanup()

	cfg := config.Config{
		AdminEmail:    "admin@example.invalid",
		AdminPassword: "admin-test-password",
		UserEmail:     "user@example.invalid",
		UserPassword:  "user-test-password",
	}
	if err := seed.Run(app, cfg, slog.New(slog.NewJSONHandler(io.Discard, nil))); err != nil {
		t.Fatalf("seed.Run failed: %v", err)
	}

	acc, _ := app.FindFirstRecordByFilter("accounts", "type = 'personal'")
	cat, _ := app.FindFirstRecordByFilter("categories", "account = {:acc} && name = 'Bills & Utilities'", dbx.Params{"acc": acc.Id})
	col, err := app.FindCollectionByNameOrId("recurring_bills")
	if err != nil {
		t.Fatalf("find recurring_bills: %v", err)
	}

	validRecord := func() *core.Record {
		r := core.NewRecord(col)
		r.Set("account", acc.Id)
		r.Set("name", "Rent")
		r.Set("amount_minor", 150000)
		r.Set("category", cat.Id)
		r.Set("cycle", "monthly")
		r.Set("due_date", "2026-12-01 00:00:00.000Z")
		r.Set("anchor_day", 1)
		r.Set("active", true)
		return r
	}

	cases := []struct {
		name   string
		mutate func(*core.Record)
	}{
		{name: "zero amount_minor", mutate: func(r *core.Record) { r.Set("amount_minor", 0) }},
		{name: "negative amount_minor", mutate: func(r *core.Record) { r.Set("amount_minor", -50) }},
		{name: "non-int amount_minor", mutate: func(r *core.Record) { r.Set("amount_minor", 10.5) }},
		{name: "empty name", mutate: func(r *core.Record) { r.Set("name", "") }},
		{name: "whitespace name", mutate: func(r *core.Record) { r.Set("name", "   ") }},
		{name: "invalid cycle", mutate: func(r *core.Record) { r.Set("cycle", "weekly") }},
		{name: "anchor_day negative", mutate: func(r *core.Record) { r.Set("anchor_day", -1) }},
		{name: "anchor_day above 31", mutate: func(r *core.Record) { r.Set("anchor_day", 32) }},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			rec := validRecord()
			tc.mutate(rec)
			if err := app.Save(rec); err == nil {
				t.Errorf("app.Save succeeded for %s, expected validation error", tc.name)
			}
		})
	}
}

func TestB1RecurringBillsAPIRules(t *testing.T) {
	type apiFixture struct {
		accountA *core.Record
		tokenA   string
		catA     *core.Record
		billA    *core.Record
		accountB *core.Record
		tokenB   string
		catB     *core.Record
	}

	setup := func(t testing.TB) (*tests.TestApp, apiFixture) {
		t.Helper()
		app, err := tests.NewTestApp(t.TempDir())
		if err != nil {
			t.Fatalf("NewTestApp failed: %v", err)
		}
		cfg := config.Config{
			AdminEmail:    "admin@example.invalid",
			AdminPassword: "admin-test-password",
			UserEmail:     "user@example.invalid",
			UserPassword:  "user-test-password",
		}
		if err := seed.Run(app, cfg, slog.New(slog.NewJSONHandler(io.Discard, nil))); err != nil {
			t.Fatalf("seed.Run failed: %v", err)
		}

		accountA, _ := app.FindFirstRecordByFilter("accounts", "type = 'personal'")
		userA, _ := app.FindAuthRecordByEmail("users", cfg.UserEmail)
		tokenA, err := userA.NewAuthToken()
		if err != nil {
			t.Fatalf("userA token: %v", err)
		}
		catA, _ := app.FindFirstRecordByFilter("categories", "account = {:acc} && name = 'Bills & Utilities'", dbx.Params{"acc": accountA.Id})

		billsCol, _ := app.FindCollectionByNameOrId("recurring_bills")
		billA := core.NewRecord(billsCol)
		billA.Set("account", accountA.Id)
		billA.Set("name", "Rent A")
		billA.Set("amount_minor", 100000)
		billA.Set("category", catA.Id)
		billA.Set("cycle", "monthly")
		billA.Set("due_date", "2026-12-05 00:00:00.000Z")
		billA.Set("anchor_day", 5)
		billA.Set("active", true)
		if err := app.Save(billA); err != nil {
			t.Fatalf("save billA: %v", err)
		}

		accountsCol, _ := app.FindCollectionByNameOrId("accounts")
		accountB := core.NewRecord(accountsCol)
		accountB.Set("name", "Second Account")
		accountB.Set("type", "personal")
		if err := app.Save(accountB); err != nil {
			t.Fatalf("save accountB: %v", err)
		}

		usersCol, _ := app.FindCollectionByNameOrId("users")
		userB := core.NewRecord(usersCol)
		userB.SetEmail("other-user@example.invalid")
		userB.SetPassword("other-user-pass")
		userB.SetVerified(true)
		userB.Set("account", accountB.Id)
		if err := app.Save(userB); err != nil {
			t.Fatalf("save userB: %v", err)
		}
		tokenB, err := userB.NewAuthToken()
		if err != nil {
			t.Fatalf("userB token: %v", err)
		}

		catCol, _ := app.FindCollectionByNameOrId("categories")
		catB := core.NewRecord(catCol)
		catB.Set("account", accountB.Id)
		catB.Set("name", "Bills & Utilities")
		if err := app.Save(catB); err != nil {
			t.Fatalf("save catB: %v", err)
		}

		return app, apiFixture{
			accountA: accountA,
			tokenA:   tokenA,
			catA:     catA,
			billA:    billA,
			accountB: accountB,
			tokenB:   tokenB,
			catB:     catB,
		}
	}

	t.Run("unauthenticated list returns empty", func(t *testing.T) {
		(&tests.ApiScenario{
			Name:            "unauth list recurring_bills",
			Method:          http.MethodGet,
			URL:             "/api/collections/recurring_bills/records",
			ExpectedStatus:  http.StatusOK,
			ExpectedContent: []string{`"items":[]`, `"totalItems":0`},
			TestAppFactory: func(t testing.TB) *tests.TestApp {
				app, _ := setup(t)
				return app
			},
		}).Test(t)
	})

	t.Run("unauthenticated create rejected", func(t *testing.T) {
		app, fix := setup(t)
		(&tests.ApiScenario{
			Name:   "unauth create recurring_bills",
			Method: http.MethodPost,
			URL:    "/api/collections/recurring_bills/records",
			Body: strings.NewReader(fmt.Sprintf(
				`{"account":%q,"name":"Water","amount_minor":1000,"category":%q,"cycle":"monthly","due_date":"2026-12-05 00:00:00.000Z"}`,
				fix.accountA.Id, fix.catA.Id,
			)),
			ExpectedStatus:  http.StatusBadRequest,
			ExpectedContent: []string{`"status":400`},
			TestAppFactory:  func(t testing.TB) *tests.TestApp { return app },
		}).Test(t)
	})

	t.Run("userA can create view list and patch own bill", func(t *testing.T) {
		app1, fix1 := setup(t)
		(&tests.ApiScenario{
			Name:            "userA list recurring_bills",
			Method:          http.MethodGet,
			URL:             "/api/collections/recurring_bills/records",
			Headers:         map[string]string{"Authorization": fix1.tokenA},
			ExpectedStatus:  http.StatusOK,
			ExpectedContent: []string{`"totalItems":1`, fix1.billA.Id},
			TestAppFactory:  func(t testing.TB) *tests.TestApp { return app1 },
		}).Test(t)

		app2, fix2 := setup(t)
		(&tests.ApiScenario{
			Name:   "userA create own recurring_bill",
			Method: http.MethodPost,
			URL:    "/api/collections/recurring_bills/records",
			Headers: map[string]string{
				"Authorization": fix2.tokenA,
			},
			Body: strings.NewReader(fmt.Sprintf(
				`{"account":%q,"name":"Phone","amount_minor":39900,"category":%q,"cycle":"monthly","due_date":"2026-12-10 00:00:00.000Z","anchor_day":10,"active":true}`,
				fix2.accountA.Id, fix2.catA.Id,
			)),
			ExpectedStatus:  http.StatusOK,
			ExpectedContent: []string{`"name":"Phone"`, `"amount_minor":39900`},
			TestAppFactory:  func(t testing.TB) *tests.TestApp { return app2 },
		}).Test(t)

		app3, fix3 := setup(t)
		(&tests.ApiScenario{
			Name:            "userA patch own recurring_bill",
			Method:          http.MethodPatch,
			URL:             "/api/collections/recurring_bills/records/" + fix3.billA.Id,
			Headers:         map[string]string{"Authorization": fix3.tokenA},
			Body:            strings.NewReader(`{"name":"Rent Updated"}`),
			ExpectedStatus:  http.StatusOK,
			ExpectedContent: []string{`"name":"Rent Updated"`},
			TestAppFactory:  func(t testing.TB) *tests.TestApp { return app3 },
		}).Test(t)
	})

	t.Run("userB cannot list view patch or create into accountA", func(t *testing.T) {
		app1, fix1 := setup(t)
		(&tests.ApiScenario{
			Name:               "userB list recurring_bills sees none of accountA",
			Method:             http.MethodGet,
			URL:                "/api/collections/recurring_bills/records",
			Headers:            map[string]string{"Authorization": fix1.tokenB},
			ExpectedStatus:     http.StatusOK,
			ExpectedContent:    []string{`"items":[]`, `"totalItems":0`},
			NotExpectedContent: []string{fix1.billA.Id},
			TestAppFactory:     func(t testing.TB) *tests.TestApp { return app1 },
		}).Test(t)

		app2, fix2 := setup(t)
		(&tests.ApiScenario{
			Name:            "userB view accountA bill returns 404",
			Method:          http.MethodGet,
			URL:             "/api/collections/recurring_bills/records/" + fix2.billA.Id,
			Headers:         map[string]string{"Authorization": fix2.tokenB},
			ExpectedStatus:  http.StatusNotFound,
			ExpectedContent: []string{`"status":404`},
			TestAppFactory:  func(t testing.TB) *tests.TestApp { return app2 },
		}).Test(t)

		app3, fix3 := setup(t)
		(&tests.ApiScenario{
			Name:            "userB patch accountA bill returns 404",
			Method:          http.MethodPatch,
			URL:             "/api/collections/recurring_bills/records/" + fix3.billA.Id,
			Headers:         map[string]string{"Authorization": fix3.tokenB},
			Body:            strings.NewReader(`{"name":"Hijacked"}`),
			ExpectedStatus:  http.StatusNotFound,
			ExpectedContent: []string{`"status":404`},
			TestAppFactory:  func(t testing.TB) *tests.TestApp { return app3 },
		}).Test(t)

		app4, fix4 := setup(t)
		(&tests.ApiScenario{
			Name:    "userB create into accountA rejected",
			Method:  http.MethodPost,
			URL:     "/api/collections/recurring_bills/records",
			Headers: map[string]string{"Authorization": fix4.tokenB},
			Body: strings.NewReader(fmt.Sprintf(
				`{"account":%q,"name":"Injected","amount_minor":500,"category":%q,"cycle":"monthly","due_date":"2026-12-10 00:00:00.000Z"}`,
				fix4.accountA.Id, fix4.catA.Id,
			)),
			ExpectedStatus:  http.StatusBadRequest,
			ExpectedContent: []string{`"status":400`},
			TestAppFactory:  func(t testing.TB) *tests.TestApp { return app4 },
		}).Test(t)
	})

	t.Run("userA cannot hard-delete own bill", func(t *testing.T) {
		app, fix := setup(t)
		(&tests.ApiScenario{
			Name:            "userA delete own bill forbidden",
			Method:          http.MethodDelete,
			URL:             "/api/collections/recurring_bills/records/" + fix.billA.Id,
			Headers:         map[string]string{"Authorization": fix.tokenA},
			ExpectedStatus:  http.StatusForbidden,
			ExpectedContent: []string{`"status":403`},
			TestAppFactory:  func(t testing.TB) *tests.TestApp { return app },
		}).Test(t)
	})
}
