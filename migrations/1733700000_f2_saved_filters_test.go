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

func TestF2MigrationUpDownIdempotentAndPlainTextRefs(t *testing.T) {
	app, err := tests.NewTestApp(t.TempDir())
	if err != nil {
		t.Fatalf("NewTestApp failed: %v", err)
	}
	defer app.Cleanup()

	sfCol, err := app.FindCollectionByNameOrId("saved_filters")
	if err != nil {
		t.Fatalf("saved_filters collection missing: %v", err)
	}

	expectedFields := []string{"account", "name", "period", "from_date", "to_date", "category", "tag", "q", "created"}
	for _, f := range expectedFields {
		if sfCol.Fields.GetByName(f) == nil {
			t.Errorf("saved_filters missing field %q", f)
		}
	}
	if got := len(sfCol.Fields.FieldNames()); got != len(expectedFields)+1 { // includes id
		t.Errorf("saved_filters field names = %v, want id + %v", sfCol.Fields.FieldNames(), expectedFields)
	}

	accountsCol, err := app.FindCollectionByNameOrId("accounts")
	if err != nil {
		t.Fatalf("accounts collection missing: %v", err)
	}

	accRel, ok := sfCol.Fields.GetByName("account").(*core.RelationField)
	if !ok || !accRel.Required || accRel.MaxSelect != 1 || accRel.CollectionId != accountsCol.Id {
		t.Errorf("saved_filters.account unexpected: %+v", accRel)
	}
	nameField, ok := sfCol.Fields.GetByName("name").(*core.TextField)
	if !ok || !nameField.Required || nameField.Pattern != `\S` {
		t.Errorf("saved_filters.name unexpected: %+v", nameField)
	}
	periodField, ok := sfCol.Fields.GetByName("period").(*core.SelectField)
	wantPeriods := []string{"this_month", "last_month", "last_30", "last_90", "this_year", "range"}
	if !ok || !periodField.Required || periodField.MaxSelect != 1 || !slices.Equal(periodField.Values, wantPeriods) {
		t.Errorf("saved_filters.period unexpected: %+v", periodField)
	}
	for _, textCol := range []string{"from_date", "to_date", "category", "tag", "q"} {
		tf, ok := sfCol.Fields.GetByName(textCol).(*core.TextField)
		if !ok || tf.Required {
			t.Errorf("saved_filters.%s must be optional TextField, got %T (%+v)", textCol, sfCol.Fields.GetByName(textCol), sfCol.Fields.GetByName(textCol))
		}
	}
	createdField, ok := sfCol.Fields.GetByName("created").(*core.AutodateField)
	if !ok || !createdField.OnCreate {
		t.Errorf("saved_filters.created unexpected: %+v", createdField)
	}

	if sfCol.ListRule == nil || sfCol.ViewRule == nil || sfCol.CreateRule == nil || sfCol.UpdateRule == nil || sfCol.DeleteRule != nil {
		t.Errorf("saved_filters API rules unexpected: list=%v view=%v create=%v update=%v delete=%v",
			sfCol.ListRule, sfCol.ViewRule, sfCol.CreateRule, sfCol.UpdateRule, sfCol.DeleteRule)
	}
	if !hasIndexContaining(sfCol.Indexes, "account", "name") {
		t.Errorf("saved_filters missing index on (account, name): %v", sfCol.Indexes)
	}

	// Second Up run changes nothing.
	runner := core.NewMigrationsRunner(app, core.AppMigrations)
	applied, err := runner.Up()
	if err != nil {
		t.Fatalf("second runner.Up() failed: %v", err)
	}
	if len(applied) != 0 {
		t.Errorf("second runner.Up() applied %v, want 0", applied)
	}

	// Simulate pre-F2 database: Down to before F2, seed data + an existing tag & category, then Up().
	downSteps := stepsFromMigration(t, "1733700000_f2_saved_filters.go")
	reverted, err := runner.Down(downSteps)
	if err != nil {
		t.Fatalf("runner.Down(%d) failed: %v", downSteps, err)
	}
	if len(reverted) != downSteps || !strings.Contains(reverted[len(reverted)-1], "f2_saved_filters") {
		t.Fatalf("reverted = %v, want %d steps ending with 1733700000_f2_saved_filters.go", reverted, downSteps)
	}
	if _, err := app.FindCollectionByNameOrId("saved_filters"); err == nil {
		t.Fatalf("saved_filters still exists after Down(%d)", downSteps)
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
	cat, err := app.FindFirstRecordByFilter("categories", "account = {:acc} && name = 'Food & Dining'", dbx.Params{"acc": acc.Id})
	if err != nil {
		t.Fatalf("find category: %v", err)
	}
	tagsCol, err := app.FindCollectionByNameOrId("tags")
	if err != nil {
		t.Fatalf("find tags: %v", err)
	}
	tagRec := core.NewRecord(tagsCol)
	tagRec.Set("account", acc.Id)
	tagRec.Set("name", "trip")
	if err := app.Save(tagRec); err != nil {
		t.Fatalf("save tag: %v", err)
	}

	// Upgrade to F2.
	reapplied, err := runner.Up()
	if err != nil {
		t.Fatalf("upgrade runner.Up() failed: %v", err)
	}
	if len(reapplied) != downSteps {
		t.Fatalf("upgrade runner.Up() applied %v, want %d", reapplied, downSteps)
	}

	// Deleting a referenced tag does not touch saved_filters (plain text ID).
	sfCol2, err := app.FindCollectionByNameOrId("saved_filters")
	if err != nil {
		t.Fatalf("find saved_filters: %v", err)
	}
	sfRec := core.NewRecord(sfCol2)
	sfRec.Set("account", acc.Id)
	sfRec.Set("name", "Trip Food")
	sfRec.Set("period", "this_month")
	sfRec.Set("category", cat.Id)
	sfRec.Set("tag", tagRec.Id)
	sfRec.Set("q", "lunch")
	if err := app.Save(sfRec); err != nil {
		t.Fatalf("save saved_filter: %v", err)
	}

	if err := app.Delete(tagRec); err != nil {
		t.Fatalf("delete tag failed while saved_filter held its ID: %v", err)
	}
	loadedSF, err := app.FindRecordById("saved_filters", sfRec.Id)
	if err != nil {
		t.Fatalf("saved_filter missing after tag delete: %v", err)
	}
	if loadedSF.GetString("tag") != tagRec.Id || loadedSF.GetString("category") != cat.Id {
		t.Errorf("saved_filter modified on tag delete: tag=%q category=%q", loadedSF.GetString("tag"), loadedSF.GetString("category"))
	}

	// Down() cleanly removes saved_filters, and Up() re-applies cleanly.
	if _, err := runner.Down(downSteps); err != nil {
		t.Fatalf("Down(%d) failed: %v", downSteps, err)
	}
	if _, err := app.FindCollectionByNameOrId("saved_filters"); err == nil {
		t.Fatalf("saved_filters still exists after Down")
	}
	if _, err := runner.Up(); err != nil {
		t.Fatalf("final runner.Up() failed: %v", err)
	}
}

func TestF2SavedFiltersSchemaValidation(t *testing.T) {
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
	sfCol, err := app.FindCollectionByNameOrId("saved_filters")
	if err != nil {
		t.Fatalf("find saved_filters: %v", err)
	}

	for _, tc := range []struct {
		name   string
		mutate func(*core.Record)
	}{
		{name: "empty name", mutate: func(r *core.Record) { r.Set("name", "") }},
		{name: "whitespace name", mutate: func(r *core.Record) { r.Set("name", "   ") }},
		{name: "missing account", mutate: func(r *core.Record) { r.Set("account", "") }},
		{name: "missing period", mutate: func(r *core.Record) { r.Set("period", "") }},
		{name: "invalid period", mutate: func(r *core.Record) { r.Set("period", "weekly") }},
		{name: "none period not allowed", mutate: func(r *core.Record) { r.Set("period", "none") }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			r := core.NewRecord(sfCol)
			r.Set("account", acc.Id)
			r.Set("name", "Food")
			r.Set("period", "this_month")
			tc.mutate(r)
			if err := app.Save(r); err == nil {
				t.Errorf("app.Save succeeded for %s, want validation error", tc.name)
			}
		})
	}

	for _, period := range []string{"this_month", "last_month", "last_30", "last_90", "this_year", "range"} {
		r := core.NewRecord(sfCol)
		r.Set("account", acc.Id)
		r.Set("name", "Filter-"+period)
		r.Set("period", period)
		if err := app.Save(r); err != nil {
			t.Errorf("app.Save failed for valid period %q: %v", period, err)
		}
	}
}

func TestF2SavedFiltersAPIRules(t *testing.T) {
	type apiFixture struct {
		accountA *core.Record
		tokenA   string
		sfA      *core.Record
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

		sfCol, _ := app.FindCollectionByNameOrId("saved_filters")
		sfA := core.NewRecord(sfCol)
		sfA.Set("account", accountA.Id)
		sfA.Set("name", "Monthly Food")
		sfA.Set("period", "this_month")
		if err := app.Save(sfA); err != nil {
			t.Fatalf("save sfA: %v", err)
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
			sfA:      sfA,
			accountB: accountB,
			tokenB:   tokenB,
		}
	}

	t.Run("unauthenticated list returns empty", func(t *testing.T) {
		(&tests.ApiScenario{
			Name:            "unauth list saved_filters",
			Method:          http.MethodGet,
			URL:             "/api/collections/saved_filters/records",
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
			Name:            "unauth create saved_filters",
			Method:          http.MethodPost,
			URL:             "/api/collections/saved_filters/records",
			Body:            strings.NewReader(fmt.Sprintf(`{"account":%q,"name":"Work","period":"this_month"}`, fix.accountA.Id)),
			ExpectedStatus:  http.StatusBadRequest,
			ExpectedContent: []string{`"status":400`},
			TestAppFactory:  func(t testing.TB) *tests.TestApp { return app },
		}).Test(t)
	})

	t.Run("userA can list view create and patch own saved filter", func(t *testing.T) {
		app1, fix1 := setup(t)
		(&tests.ApiScenario{
			Name:            "userA list saved_filters",
			Method:          http.MethodGet,
			URL:             "/api/collections/saved_filters/records",
			Headers:         map[string]string{"Authorization": fix1.tokenA},
			ExpectedStatus:  http.StatusOK,
			ExpectedContent: []string{`"totalItems":1`, fix1.sfA.Id},
			TestAppFactory:  func(t testing.TB) *tests.TestApp { return app1 },
		}).Test(t)

		app2, fix2 := setup(t)
		(&tests.ApiScenario{
			Name:            "userA view own saved filter",
			Method:          http.MethodGet,
			URL:             "/api/collections/saved_filters/records/" + fix2.sfA.Id,
			Headers:         map[string]string{"Authorization": fix2.tokenA},
			ExpectedStatus:  http.StatusOK,
			ExpectedContent: []string{fix2.sfA.Id, `"name":"Monthly Food"`},
			TestAppFactory:  func(t testing.TB) *tests.TestApp { return app2 },
		}).Test(t)

		app3, fix3 := setup(t)
		(&tests.ApiScenario{
			Name:            "userA create own saved filter",
			Method:          http.MethodPost,
			URL:             "/api/collections/saved_filters/records",
			Headers:         map[string]string{"Authorization": fix3.tokenA},
			Body:            strings.NewReader(fmt.Sprintf(`{"account":%q,"name":"Last 30","period":"last_30"}`, fix3.accountA.Id)),
			ExpectedStatus:  http.StatusOK,
			ExpectedContent: []string{`"name":"Last 30"`},
			TestAppFactory:  func(t testing.TB) *tests.TestApp { return app3 },
		}).Test(t)

		app4, fix4 := setup(t)
		(&tests.ApiScenario{
			Name:            "userA cannot reassign own saved filter account",
			Method:          http.MethodPatch,
			URL:             "/api/collections/saved_filters/records/" + fix4.sfA.Id,
			Headers:         map[string]string{"Authorization": fix4.tokenA},
			Body:            strings.NewReader(fmt.Sprintf(`{"account":%q}`, fix4.accountB.Id)),
			ExpectedStatus:  http.StatusNotFound,
			ExpectedContent: []string{`"status":404`},
			TestAppFactory:  func(t testing.TB) *tests.TestApp { return app4 },
		}).Test(t)
	})

	t.Run("userB cannot list view patch or create into accountA", func(t *testing.T) {
		app1, fix1 := setup(t)
		(&tests.ApiScenario{
			Name:               "userB list saved_filters sees none of accountA",
			Method:             http.MethodGet,
			URL:                "/api/collections/saved_filters/records",
			Headers:            map[string]string{"Authorization": fix1.tokenB},
			ExpectedStatus:     http.StatusOK,
			ExpectedContent:    []string{`"items":[]`, `"totalItems":0`},
			NotExpectedContent: []string{fix1.sfA.Id},
			TestAppFactory:     func(t testing.TB) *tests.TestApp { return app1 },
		}).Test(t)

		app2, fix2 := setup(t)
		(&tests.ApiScenario{
			Name:            "userB view accountA saved filter returns 404",
			Method:          http.MethodGet,
			URL:             "/api/collections/saved_filters/records/" + fix2.sfA.Id,
			Headers:         map[string]string{"Authorization": fix2.tokenB},
			ExpectedStatus:  http.StatusNotFound,
			ExpectedContent: []string{`"status":404`},
			TestAppFactory:  func(t testing.TB) *tests.TestApp { return app2 },
		}).Test(t)

		app3, fix3 := setup(t)
		(&tests.ApiScenario{
			Name:            "userB patch accountA saved filter returns 404",
			Method:          http.MethodPatch,
			URL:             "/api/collections/saved_filters/records/" + fix3.sfA.Id,
			Headers:         map[string]string{"Authorization": fix3.tokenB},
			Body:            strings.NewReader(`{"name":"Hijacked"}`),
			ExpectedStatus:  http.StatusNotFound,
			ExpectedContent: []string{`"status":404`},
			TestAppFactory:  func(t testing.TB) *tests.TestApp { return app3 },
		}).Test(t)

		app4, fix4 := setup(t)
		(&tests.ApiScenario{
			Name:            "userB create saved filter into accountA rejected",
			Method:          http.MethodPost,
			URL:             "/api/collections/saved_filters/records",
			Headers:         map[string]string{"Authorization": fix4.tokenB},
			Body:            strings.NewReader(fmt.Sprintf(`{"account":%q,"name":"Injected","period":"this_month"}`, fix4.accountA.Id)),
			ExpectedStatus:  http.StatusBadRequest,
			ExpectedContent: []string{`"status":400`},
			TestAppFactory:  func(t testing.TB) *tests.TestApp { return app4 },
		}).Test(t)
	})

	t.Run("userA cannot hard-delete own saved filter via API", func(t *testing.T) {
		app, fix := setup(t)
		(&tests.ApiScenario{
			Name:            "userA delete own saved filter forbidden",
			Method:          http.MethodDelete,
			URL:             "/api/collections/saved_filters/records/" + fix.sfA.Id,
			Headers:         map[string]string{"Authorization": fix.tokenA},
			ExpectedStatus:  http.StatusForbidden,
			ExpectedContent: []string{`"status":403`},
			TestAppFactory:  func(t testing.TB) *tests.TestApp { return app },
		}).Test(t)
	})
}
