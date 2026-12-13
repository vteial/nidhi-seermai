package migrations_test

import (
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"slices"
	"strings"
	"testing"

	"github.com/pocketbase/dbx"
	"github.com/pocketbase/pocketbase/core"
	"github.com/pocketbase/pocketbase/tests"
	"github.com/vteial/nidhi-seermai/internal/config"
	"github.com/vteial/nidhi-seermai/internal/seed"
	_ "github.com/vteial/nidhi-seermai/migrations"
)

func TestNS052MigrationUpDownIdempotentAndExistingData(t *testing.T) {
	app, err := tests.NewTestApp(t.TempDir())
	if err != nil {
		t.Fatalf("NewTestApp failed: %v", err)
	}
	defer app.Cleanup()

	// 1. Verify up migration applied on fresh data dir.
	projectsCol, err := app.FindCollectionByNameOrId("projects")
	if err != nil {
		t.Fatalf("projects collection missing: %v", err)
	}

	expectedFields := []string{"account", "name", "start", "end", "budget_minor", "status", "created"}
	for _, f := range expectedFields {
		if projectsCol.Fields.GetByName(f) == nil {
			t.Errorf("projects missing field %q", f)
		}
	}
	if got := len(projectsCol.Fields.FieldNames()); got != len(expectedFields)+1 { // includes id
		t.Errorf("projects field names = %v, want id + %v", projectsCol.Fields.FieldNames(), expectedFields)
	}

	accountsCol, err := app.FindCollectionByNameOrId("accounts")
	if err != nil {
		t.Fatalf("accounts collection missing: %v", err)
	}

	accRel, ok := projectsCol.Fields.GetByName("account").(*core.RelationField)
	if !ok || !accRel.Required || accRel.MaxSelect != 1 || accRel.CollectionId != accountsCol.Id {
		t.Errorf("projects.account unexpected: %+v", accRel)
	}
	nameField, ok := projectsCol.Fields.GetByName("name").(*core.TextField)
	if !ok || !nameField.Required || nameField.Min != 1 || nameField.Max != 60 || nameField.Pattern == "" {
		t.Errorf("projects.name unexpected: %+v", nameField)
	}
	for _, dateCol := range []string{"start", "end"} {
		df, ok := projectsCol.Fields.GetByName(dateCol).(*core.DateField)
		if !ok || df.Required {
			t.Errorf("projects.%s unexpected: %+v", dateCol, df)
		}
	}
	budgetField, ok := projectsCol.Fields.GetByName("budget_minor").(*core.NumberField)
	if !ok || budgetField.Required || !budgetField.OnlyInt || budgetField.Min == nil || *budgetField.Min != 1 {
		t.Errorf("projects.budget_minor unexpected: %+v", budgetField)
	}
	statusField, ok := projectsCol.Fields.GetByName("status").(*core.SelectField)
	if !ok || !statusField.Required || statusField.MaxSelect != 1 || !slices.Equal(statusField.Values, []string{"open", "closed"}) {
		t.Errorf("projects.status unexpected: %+v", statusField)
	}
	createdField, ok := projectsCol.Fields.GetByName("created").(*core.AutodateField)
	if !ok || !createdField.OnCreate {
		t.Errorf("projects.created unexpected: %+v", createdField)
	}

	if projectsCol.ListRule == nil || projectsCol.ViewRule == nil || projectsCol.CreateRule == nil || projectsCol.UpdateRule == nil || projectsCol.DeleteRule != nil {
		t.Errorf("projects API rules unexpected: list=%v view=%v create=%v update=%v delete=%v",
			projectsCol.ListRule, projectsCol.ViewRule, projectsCol.CreateRule, projectsCol.UpdateRule, projectsCol.DeleteRule)
	}
	if !hasIndexContaining(projectsCol.Indexes, "account", "name") {
		t.Errorf("projects missing index on (account, name): %v", projectsCol.Indexes)
	}

	ledgerCol, err := app.FindCollectionByNameOrId("ledger_entries")
	if err != nil {
		t.Fatalf("ledger_entries collection missing: %v", err)
	}
	ledgerProjRel, ok := ledgerCol.Fields.GetByName("project").(*core.RelationField)
	if !ok || ledgerProjRel == nil {
		t.Fatalf("ledger_entries missing project relation field")
	}
	if ledgerProjRel.CollectionId != projectsCol.Id || ledgerProjRel.IsMultiple() || ledgerProjRel.MaxSelect != 1 || ledgerProjRel.Required || ledgerProjRel.CascadeDelete {
		t.Errorf("ledger_entries.project unexpected: %+v", ledgerProjRel)
	}
	if !hasIndexContaining(ledgerCol.Indexes, "account", "project") {
		t.Errorf("ledger_entries missing index on (account, project): %v", ledgerCol.Indexes)
	}

	billsCol, err := app.FindCollectionByNameOrId("recurring_bills")
	if err != nil {
		t.Fatalf("recurring_bills collection missing: %v", err)
	}
	billsProjRel, ok := billsCol.Fields.GetByName("project").(*core.RelationField)
	if !ok || billsProjRel == nil {
		t.Fatalf("recurring_bills missing project relation field")
	}
	if billsProjRel.CollectionId != projectsCol.Id || billsProjRel.IsMultiple() || billsProjRel.MaxSelect != 1 || billsProjRel.Required || billsProjRel.CascadeDelete {
		t.Errorf("recurring_bills.project unexpected: %+v", billsProjRel)
	}
	if !hasIndexContaining(billsCol.Indexes, "account", "project") {
		t.Errorf("recurring_bills missing index on (account, project): %v", billsCol.Indexes)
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

	// 3. Simulate pre-NS-052 database: Down, seed existing entry and bill, then Up().
	downSteps := stepsFromMigration(t, "1733900000_ns052_projects.go")
	reverted, err := runner.Down(downSteps)
	if err != nil {
		t.Fatalf("runner.Down(%d) failed: %v", downSteps, err)
	}
	if len(reverted) != downSteps || !strings.Contains(reverted[len(reverted)-1], "ns052_projects") {
		t.Fatalf("reverted = %v, want %d steps ending with 1733900000_ns052_projects.go", reverted, downSteps)
	}
	if _, err := app.FindCollectionByNameOrId("projects"); err == nil {
		t.Fatalf("projects still exists after Down(%d)", downSteps)
	}
	ledgerAfterDown, err := app.FindCollectionByNameOrId("ledger_entries")
	if err != nil {
		t.Fatalf("ledger_entries missing after Down(%d): %v", downSteps, err)
	}
	if ledgerAfterDown.Fields.GetByName("project") != nil {
		t.Fatalf("ledger_entries.project still exists after Down(%d)", downSteps)
	}
	billsAfterDown, err := app.FindCollectionByNameOrId("recurring_bills")
	if err != nil {
		t.Fatalf("recurring_bills missing after Down(%d): %v", downSteps, err)
	}
	if billsAfterDown.Fields.GetByName("project") != nil {
		t.Fatalf("recurring_bills.project still exists after Down(%d)", downSteps)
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
	cat, err := app.FindFirstRecordByFilter("categories", "account = {:acc} && name = 'Food & Dining'", dbx.Params{"acc": acc.Id})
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
	existingEntry.Set("note", "pre-ns052 expense")
	existingEntry.Set("created_by", usr.Id)
	if err := app.Save(existingEntry); err != nil {
		t.Fatalf("save pre-NS-052 ledger entry: %v", err)
	}

	existingBill := core.NewRecord(billsAfterDown)
	existingBill.Set("account", acc.Id)
	existingBill.Set("name", "Pre-NS-052 Bill")
	existingBill.Set("amount_minor", 120000)
	existingBill.Set("category", cat.Id)
	existingBill.Set("cycle", "monthly")
	existingBill.Set("due_date", "2026-12-15 00:00:00.000Z")
	existingBill.Set("anchor_day", 15)
	existingBill.Set("active", true)
	if err := app.Save(existingBill); err != nil {
		t.Fatalf("save pre-NS-052 bill: %v", err)
	}

	// Upgrade to NS-052.
	reapplied, err := runner.Up()
	if err != nil {
		t.Fatalf("upgrade runner.Up() failed: %v", err)
	}
	if len(reapplied) != downSteps {
		t.Fatalf("upgrade runner.Up() applied %v, want %d", reapplied, downSteps)
	}
	loadedEntry, err := app.FindRecordById("ledger_entries", existingEntry.Id)
	if err != nil {
		t.Fatalf("existing ledger entry failed to load after up: %v", err)
	}
	if loadedEntry.GetInt("amount_minor") != 45000 || loadedEntry.GetString("note") != "pre-ns052 expense" || loadedEntry.GetString("project") != "" {
		t.Errorf("loaded existing entry unexpected: amount=%d note=%q project=%q",
			loadedEntry.GetInt("amount_minor"), loadedEntry.GetString("note"), loadedEntry.GetString("project"))
	}
	loadedBill, err := app.FindRecordById("recurring_bills", existingBill.Id)
	if err != nil {
		t.Fatalf("existing bill failed to load after up: %v", err)
	}
	if loadedBill.GetInt("amount_minor") != 120000 || loadedBill.GetString("name") != "Pre-NS-052 Bill" || loadedBill.GetString("project") != "" {
		t.Errorf("loaded existing bill unexpected: amount=%d name=%q project=%q",
			loadedBill.GetInt("amount_minor"), loadedBill.GetString("name"), loadedBill.GetString("project"))
	}

	// Second Up after upgrade changes nothing.
	again, err := runner.Up()
	if err != nil || len(again) != 0 {
		t.Fatalf("second upgrade runner.Up() = (%v, %v), want empty", again, err)
	}

	// 4. Create project and link it to entry and bill, then run Down() and verify clean rollback.
	projectsCol2, _ := app.FindCollectionByNameOrId("projects")
	proj := core.NewRecord(projectsCol2)
	proj.Set("account", acc.Id)
	proj.Set("name", "Home Painting")
	proj.Set("status", "open")
	if err := app.Save(proj); err != nil {
		t.Fatalf("save project: %v", err)
	}

	loadedEntry.Set("project", proj.Id)
	if err := app.Save(loadedEntry); err != nil {
		t.Fatalf("link entry to project: %v", err)
	}
	loadedBill.Set("project", proj.Id)
	if err := app.Save(loadedBill); err != nil {
		t.Fatalf("link bill to project: %v", err)
	}

	if _, err := runner.Down(downSteps); err != nil {
		t.Fatalf("Down(%d) with linked entries/bills failed: %v", downSteps, err)
	}
	if _, err := app.FindCollectionByNameOrId("projects"); err == nil {
		t.Fatalf("projects still exists after second Down")
	}
	if _, err := app.FindRecordById("ledger_entries", existingEntry.Id); err != nil {
		t.Errorf("ledger entry failed to load after Down: %v", err)
	}
	if _, err := app.FindRecordById("recurring_bills", existingBill.Id); err != nil {
		t.Errorf("recurring bill failed to load after Down: %v", err)
	}

	// Re-apply Up() cleanly.
	if _, err := runner.Up(); err != nil {
		t.Fatalf("final runner.Up() failed: %v", err)
	}
}

func TestNS052ProjectsSchemaValidation(t *testing.T) {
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
	projectsCol, err := app.FindCollectionByNameOrId("projects")
	if err != nil {
		t.Fatalf("find projects: %v", err)
	}

	validRecord := func() *core.Record {
		r := core.NewRecord(projectsCol)
		r.Set("account", acc.Id)
		r.Set("name", "Kitchen Reno")
		r.Set("status", "open")
		return r
	}

	// Valid minimal and full records accepted.
	if err := app.Save(validRecord()); err != nil {
		t.Fatalf("minimal project save failed: %v", err)
	}
	full := validRecord()
	full.Set("name", strings.Repeat("த", 60)) // 60 Tamil runes
	full.Set("start", "2026-01-01 00:00:00.000Z")
	full.Set("end", "2026-12-31 00:00:00.000Z")
	full.Set("budget_minor", 5000000)
	full.Set("status", "closed")
	if err := app.Save(full); err != nil {
		t.Fatalf("full project with 60 Tamil runes save failed: %v", err)
	}

	for _, tc := range []struct {
		name   string
		mutate func(*core.Record)
	}{
		{name: "missing account", mutate: func(r *core.Record) { r.Set("account", "") }},
		{name: "empty name", mutate: func(r *core.Record) { r.Set("name", "") }},
		{name: "whitespace name", mutate: func(r *core.Record) { r.Set("name", "   ") }},
		{name: "newline in name", mutate: func(r *core.Record) { r.Set("name", "a\nb") }},
		{name: "tab in name", mutate: func(r *core.Record) { r.Set("name", "a\tb") }},
		{name: "nul in name", mutate: func(r *core.Record) { r.Set("name", "a\x00b") }},
		{name: "line sep in name", mutate: func(r *core.Record) { r.Set("name", "a\u2028b") }},
		{name: "61 runes name", mutate: func(r *core.Record) { r.Set("name", strings.Repeat("a", 61)) }},
		{name: "61 Tamil runes name", mutate: func(r *core.Record) { r.Set("name", strings.Repeat("த", 61)) }},
		{name: "negative budget", mutate: func(r *core.Record) { r.Set("budget_minor", -100) }},
		{name: "fractional budget", mutate: func(r *core.Record) { r.Set("budget_minor", 100.5) }},
		{name: "missing status", mutate: func(r *core.Record) { r.Set("status", "") }},
		{name: "invalid status", mutate: func(r *core.Record) { r.Set("status", "archived") }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			r := validRecord()
			tc.mutate(r)
			if err := app.Save(r); err == nil {
				t.Errorf("app.Save succeeded for %s, want validation error", tc.name)
			}
		})
	}
}

func TestNS052ProjectsAPIRules(t *testing.T) {
	type apiFixture struct {
		accountA *core.Record
		tokenA   string
		projA    *core.Record
		accountB *core.Record
		tokenB   string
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

		projectsCol, _ := app.FindCollectionByNameOrId("projects")
		projA := core.NewRecord(projectsCol)
		projA.Set("account", accountA.Id)
		projA.Set("name", "Home Reno")
		projA.Set("status", "open")
		if err := app.Save(projA); err != nil {
			t.Fatalf("save projA: %v", err)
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

		return app, apiFixture{
			accountA: accountA,
			tokenA:   tokenA,
			projA:    projA,
			accountB: accountB,
			tokenB:   tokenB,
		}
	}

	t.Run("unauthenticated list returns empty", func(t *testing.T) {
		(&tests.ApiScenario{
			Name:            "unauth list projects",
			Method:          http.MethodGet,
			URL:             "/api/collections/projects/records",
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
			Name:            "unauth create projects",
			Method:          http.MethodPost,
			URL:             "/api/collections/projects/records",
			Body:            strings.NewReader(fmt.Sprintf(`{"account":%q,"name":"Laptop","status":"open"}`, fix.accountA.Id)),
			ExpectedStatus:  http.StatusBadRequest,
			ExpectedContent: []string{`"status":400`},
			TestAppFactory:  func(t testing.TB) *tests.TestApp { return app },
		}).Test(t)
	})

	t.Run("userA can list view create and patch own project", func(t *testing.T) {
		app1, fix1 := setup(t)
		(&tests.ApiScenario{
			Name:            "userA list projects",
			Method:          http.MethodGet,
			URL:             "/api/collections/projects/records",
			Headers:         map[string]string{"Authorization": fix1.tokenA},
			ExpectedStatus:  http.StatusOK,
			ExpectedContent: []string{`"totalItems":1`, fix1.projA.Id},
			TestAppFactory:  func(t testing.TB) *tests.TestApp { return app1 },
		}).Test(t)

		app2, fix2 := setup(t)
		(&tests.ApiScenario{
			Name:            "userA view own project",
			Method:          http.MethodGet,
			URL:             "/api/collections/projects/records/" + fix2.projA.Id,
			Headers:         map[string]string{"Authorization": fix2.tokenA},
			ExpectedStatus:  http.StatusOK,
			ExpectedContent: []string{fix2.projA.Id, `"name":"Home Reno"`},
			TestAppFactory:  func(t testing.TB) *tests.TestApp { return app2 },
		}).Test(t)

		app3, fix3 := setup(t)
		(&tests.ApiScenario{
			Name:            "userA create own project",
			Method:          http.MethodPost,
			URL:             "/api/collections/projects/records",
			Headers:         map[string]string{"Authorization": fix3.tokenA},
			Body:            strings.NewReader(fmt.Sprintf(`{"account":%q,"name":"Wedding","status":"open","budget_minor":500000}`, fix3.accountA.Id)),
			ExpectedStatus:  http.StatusOK,
			ExpectedContent: []string{`"name":"Wedding"`, `"budget_minor":500000`},
			TestAppFactory:  func(t testing.TB) *tests.TestApp { return app3 },
		}).Test(t)

		app4, fix4 := setup(t)
		(&tests.ApiScenario{
			Name:            "userA patch own project",
			Method:          http.MethodPatch,
			URL:             "/api/collections/projects/records/" + fix4.projA.Id,
			Headers:         map[string]string{"Authorization": fix4.tokenA},
			Body:            strings.NewReader(`{"name":"Home Renovation","status":"closed"}`),
			ExpectedStatus:  http.StatusOK,
			ExpectedContent: []string{`"name":"Home Renovation"`, `"status":"closed"`},
			TestAppFactory:  func(t testing.TB) *tests.TestApp { return app4 },
		}).Test(t)

		app5, fix5 := setup(t)
		(&tests.ApiScenario{
			Name:            "userA cannot reassign own project account",
			Method:          http.MethodPatch,
			URL:             "/api/collections/projects/records/" + fix5.projA.Id,
			Headers:         map[string]string{"Authorization": fix5.tokenA},
			Body:            strings.NewReader(fmt.Sprintf(`{"account":%q}`, fix5.accountB.Id)),
			ExpectedStatus:  http.StatusNotFound,
			ExpectedContent: []string{`"status":404`},
			TestAppFactory:  func(t testing.TB) *tests.TestApp { return app5 },
		}).Test(t)
	})

	t.Run("userB cannot list view patch or create into accountA", func(t *testing.T) {
		app1, fix1 := setup(t)
		(&tests.ApiScenario{
			Name:               "userB list projects sees none of accountA",
			Method:             http.MethodGet,
			URL:                "/api/collections/projects/records",
			Headers:            map[string]string{"Authorization": fix1.tokenB},
			ExpectedStatus:     http.StatusOK,
			ExpectedContent:    []string{`"items":[]`, `"totalItems":0`},
			NotExpectedContent: []string{fix1.projA.Id},
			TestAppFactory:     func(t testing.TB) *tests.TestApp { return app1 },
		}).Test(t)

		app2, fix2 := setup(t)
		(&tests.ApiScenario{
			Name:            "userB view accountA project returns 404",
			Method:          http.MethodGet,
			URL:             "/api/collections/projects/records/" + fix2.projA.Id,
			Headers:         map[string]string{"Authorization": fix2.tokenB},
			ExpectedStatus:  http.StatusNotFound,
			ExpectedContent: []string{`"status":404`},
			TestAppFactory:  func(t testing.TB) *tests.TestApp { return app2 },
		}).Test(t)

		app3, fix3 := setup(t)
		(&tests.ApiScenario{
			Name:            "userB patch accountA project returns 404",
			Method:          http.MethodPatch,
			URL:             "/api/collections/projects/records/" + fix3.projA.Id,
			Headers:         map[string]string{"Authorization": fix3.tokenB},
			Body:            strings.NewReader(`{"name":"Hijacked"}`),
			ExpectedStatus:  http.StatusNotFound,
			ExpectedContent: []string{`"status":404`},
			TestAppFactory:  func(t testing.TB) *tests.TestApp { return app3 },
		}).Test(t)

		app4, fix4 := setup(t)
		(&tests.ApiScenario{
			Name:            "userB create project into accountA rejected",
			Method:          http.MethodPost,
			URL:             "/api/collections/projects/records",
			Headers:         map[string]string{"Authorization": fix4.tokenB},
			Body:            strings.NewReader(fmt.Sprintf(`{"account":%q,"name":"Injected","status":"open"}`, fix4.accountA.Id)),
			ExpectedStatus:  http.StatusBadRequest,
			ExpectedContent: []string{`"status":400`},
			TestAppFactory:  func(t testing.TB) *tests.TestApp { return app4 },
		}).Test(t)
	})

	t.Run("userA cannot hard-delete own project via API", func(t *testing.T) {
		app, fix := setup(t)
		(&tests.ApiScenario{
			Name:            "userA delete own project forbidden",
			Method:          http.MethodDelete,
			URL:             "/api/collections/projects/records/" + fix.projA.Id,
			Headers:         map[string]string{"Authorization": fix.tokenA},
			ExpectedStatus:  http.StatusForbidden,
			ExpectedContent: []string{`"status":403`},
			TestAppFactory:  func(t testing.TB) *tests.TestApp { return app },
		}).Test(t)
	})
}
