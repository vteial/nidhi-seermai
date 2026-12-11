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

func TestG1MigrationUpDownIdempotentAndExistingLedger(t *testing.T) {
	app, err := tests.NewTestApp(t.TempDir())
	if err != nil {
		t.Fatalf("NewTestApp failed: %v", err)
	}
	defer app.Cleanup()

	// 1. Verify up migration applied on fresh data dir.
	tagsCol, err := app.FindCollectionByNameOrId("tags")
	if err != nil {
		t.Fatalf("tags collection missing: %v", err)
	}

	expectedFields := []string{"account", "name", "created"}
	for _, f := range expectedFields {
		if tagsCol.Fields.GetByName(f) == nil {
			t.Errorf("tags missing field %q", f)
		}
	}
	if got := len(tagsCol.Fields.FieldNames()); got != len(expectedFields)+1 { // includes id
		t.Errorf("tags field names = %v, want id + %v", tagsCol.Fields.FieldNames(), expectedFields)
	}

	accountsCol, err := app.FindCollectionByNameOrId("accounts")
	if err != nil {
		t.Fatalf("accounts collection missing: %v", err)
	}

	accRel, ok := tagsCol.Fields.GetByName("account").(*core.RelationField)
	if !ok || !accRel.Required || accRel.MaxSelect != 1 || accRel.CollectionId != accountsCol.Id {
		t.Errorf("tags.account unexpected: %+v", accRel)
	}
	nameField, ok := tagsCol.Fields.GetByName("name").(*core.TextField)
	if !ok || !nameField.Required || nameField.Pattern != `\S` {
		t.Errorf("tags.name unexpected: %+v", nameField)
	}
	createdField, ok := tagsCol.Fields.GetByName("created").(*core.AutodateField)
	if !ok || !createdField.OnCreate {
		t.Errorf("tags.created unexpected: %+v", createdField)
	}

	if tagsCol.ListRule == nil || tagsCol.ViewRule == nil || tagsCol.CreateRule == nil || tagsCol.UpdateRule == nil || tagsCol.DeleteRule != nil {
		t.Errorf("tags API rules unexpected: list=%v view=%v create=%v update=%v delete=%v",
			tagsCol.ListRule, tagsCol.ViewRule, tagsCol.CreateRule, tagsCol.UpdateRule, tagsCol.DeleteRule)
	}
	if !hasIndexContaining(tagsCol.Indexes, "account", "name") {
		t.Errorf("tags missing index on (account, name): %v", tagsCol.Indexes)
	}

	ledgerCol, err := app.FindCollectionByNameOrId("ledger_entries")
	if err != nil {
		t.Fatalf("ledger_entries collection missing: %v", err)
	}
	tagsRel, ok := ledgerCol.Fields.GetByName("tags").(*core.RelationField)
	if !ok || tagsRel == nil {
		t.Fatalf("ledger_entries missing tags relation field")
	}
	if tagsRel.CollectionId != tagsCol.Id || !tagsRel.IsMultiple() || tagsRel.MaxSelect != 5 || tagsRel.Required || tagsRel.CascadeDelete {
		t.Errorf("ledger_entries.tags unexpected: %+v", tagsRel)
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

	// 3. Simulate pre-G1 database: Down to before G1, seed data + an existing ledger_entries row, then Up().
	downSteps := stepsFromMigration(t, "1733600000_g1_tags.go")
	reverted, err := runner.Down(downSteps)
	if err != nil {
		t.Fatalf("runner.Down(%d) failed: %v", downSteps, err)
	}
	if len(reverted) != downSteps || !strings.Contains(reverted[len(reverted)-1], "g1_tags") {
		t.Fatalf("reverted = %v, want %d steps ending with 1733600000_g1_tags.go", reverted, downSteps)
	}
	if _, err := app.FindCollectionByNameOrId("tags"); err == nil {
		t.Fatalf("tags still exists after Down(%d)", downSteps)
	}
	ledgerAfterDown, err := app.FindCollectionByNameOrId("ledger_entries")
	if err != nil {
		t.Fatalf("ledger_entries missing after Down(%d): %v", downSteps, err)
	}
	if ledgerAfterDown.Fields.GetByName("tags") != nil {
		t.Fatalf("ledger_entries.tags still exists after Down(%d)", downSteps)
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
	existingEntry.Set("note", "pre-g1 expense")
	existingEntry.Set("created_by", usr.Id)
	if err := app.Save(existingEntry); err != nil {
		t.Fatalf("save pre-G1 ledger entry: %v", err)
	}

	// Upgrade to G1.
	reapplied, err := runner.Up()
	if err != nil {
		t.Fatalf("upgrade runner.Up() failed: %v", err)
	}
	if len(reapplied) != downSteps {
		t.Fatalf("upgrade runner.Up() applied %v, want %d", reapplied, downSteps)
	}
	loadedExisting, err := app.FindRecordById("ledger_entries", existingEntry.Id)
	if err != nil {
		t.Fatalf("existing ledger entry failed to load after G1 up: %v", err)
	}
	if loadedExisting.GetInt("amount_minor") != 45000 || loadedExisting.GetString("note") != "pre-g1 expense" || len(loadedExisting.GetStringSlice("tags")) != 0 {
		t.Errorf("loaded existing entry unexpected: amount=%d note=%q tags=%v",
			loadedExisting.GetInt("amount_minor"), loadedExisting.GetString("note"), loadedExisting.GetStringSlice("tags"))
	}
	var rawTags string
	if err := app.DB().NewQuery("SELECT tags FROM ledger_entries WHERE id = {:id}").Bind(dbx.Params{"id": existingEntry.Id}).Row(&rawTags); err != nil {
		t.Fatalf("select raw tags column: %v", err)
	}
	if rawTags != "[]" {
		t.Errorf("pre-G1 row raw tags = %q, want %q", rawTags, "[]")
	}

	// Second Up after upgrade changes nothing.
	again, err := runner.Up()
	if err != nil || len(again) != 0 {
		t.Fatalf("second upgrade runner.Up() = (%v, %v), want empty", again, err)
	}

	// 4. Create tags and link them to active and trashed ledger entries, then run Down() and verify clean rollback.
	tagsCol2, err := app.FindCollectionByNameOrId("tags")
	if err != nil {
		t.Fatalf("find tags: %v", err)
	}
	makeTag := func(name string) *core.Record {
		r := core.NewRecord(tagsCol2)
		r.Set("account", acc.Id)
		r.Set("name", name)
		if err := app.Save(r); err != nil {
			t.Fatalf("save tag %q: %v", name, err)
		}
		return r
	}
	tagGoa := makeTag("goa")
	tagWork := makeTag("work")

	ledgerCol2, err := app.FindCollectionByNameOrId("ledger_entries")
	if err != nil {
		t.Fatalf("find ledger_entries: %v", err)
	}
	activeEntry := core.NewRecord(ledgerCol2)
	activeEntry.Set("account", acc.Id)
	activeEntry.Set("direction", "out")
	activeEntry.Set("amount_minor", 99900)
	activeEntry.Set("currency", "INR")
	activeEntry.Set("category", cat.Id)
	activeEntry.Set("occurred_on", "2026-12-10 00:00:00.000Z")
	activeEntry.Set("source", "manual")
	activeEntry.Set("tags", []string{tagGoa.Id, tagWork.Id})
	activeEntry.Set("created_by", usr.Id)
	if err := app.Save(activeEntry); err != nil {
		t.Fatalf("save activeEntry: %v", err)
	}

	trashedEntry := core.NewRecord(ledgerCol2)
	trashedEntry.Set("account", acc.Id)
	trashedEntry.Set("direction", "out")
	trashedEntry.Set("amount_minor", 55000)
	trashedEntry.Set("currency", "INR")
	trashedEntry.Set("category", cat.Id)
	trashedEntry.Set("occurred_on", "2026-12-09 00:00:00.000Z")
	trashedEntry.Set("source", "manual")
	trashedEntry.Set("tags", []string{tagGoa.Id})
	trashedEntry.Set("deleted_at", "2026-12-09 12:00:00.000Z")
	trashedEntry.Set("created_by", usr.Id)
	if err := app.Save(trashedEntry); err != nil {
		t.Fatalf("save trashedEntry: %v", err)
	}

	if _, err := runner.Down(downSteps); err != nil {
		t.Fatalf("Down(%d) with tagged ledger entries failed: %v", downSteps, err)
	}
	if _, err := app.FindCollectionByNameOrId("tags"); err == nil {
		t.Fatalf("tags still exists after Down(%d)", downSteps)
	}
	ledgerAfterSecondDown, err := app.FindCollectionByNameOrId("ledger_entries")
	if err != nil {
		t.Fatalf("ledger_entries missing after second Down: %v", err)
	}
	if ledgerAfterSecondDown.Fields.GetByName("tags") != nil {
		t.Fatalf("ledger_entries.tags still exists after second Down")
	}
	for _, id := range []string{existingEntry.Id, activeEntry.Id, trashedEntry.Id} {
		if _, err := app.FindRecordById("ledger_entries", id); err != nil {
			t.Errorf("ledger entry %s failed to load after Down(%d): %v", id, downSteps, err)
		}
	}

	// Re-apply Up() cleanly.
	if _, err := runner.Up(); err != nil {
		t.Fatalf("final runner.Up() failed: %v", err)
	}
}

func TestG1TagsSchemaValidation(t *testing.T) {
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
	usr, _ := app.FindAuthRecordByEmail("users", cfg.UserEmail)
	cat, _ := app.FindFirstRecordByFilter("categories", "account = {:acc} && name = 'Food & Dining'", dbx.Params{"acc": acc.Id})
	tagsCol, err := app.FindCollectionByNameOrId("tags")
	if err != nil {
		t.Fatalf("find tags: %v", err)
	}
	ledgerCol, err := app.FindCollectionByNameOrId("ledger_entries")
	if err != nil {
		t.Fatalf("find ledger_entries: %v", err)
	}

	// Invalid tag records rejected.
	for _, tc := range []struct {
		name   string
		mutate func(*core.Record)
	}{
		{name: "empty name", mutate: func(r *core.Record) { r.Set("name", "") }},
		{name: "whitespace name", mutate: func(r *core.Record) { r.Set("name", "   ") }},
		{name: "missing account", mutate: func(r *core.Record) { r.Set("account", "") }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			r := core.NewRecord(tagsCol)
			r.Set("account", acc.Id)
			r.Set("name", "trip")
			tc.mutate(r)
			if err := app.Save(r); err == nil {
				t.Errorf("app.Save succeeded for %s, want validation error", tc.name)
			}
		})
	}

	// Create 6 valid tags and test MaxSelect: 5 on ledger_entries.tags.
	tagIDs := make([]string, 0, 6)
	for i := 1; i <= 6; i++ {
		r := core.NewRecord(tagsCol)
		r.Set("account", acc.Id)
		r.Set("name", fmt.Sprintf("tag-%d", i))
		if err := app.Save(r); err != nil {
			t.Fatalf("save tag-%d: %v", i, err)
		}
		tagIDs = append(tagIDs, r.Id)
	}

	makeEntry := func(tags []string) *core.Record {
		r := core.NewRecord(ledgerCol)
		r.Set("account", acc.Id)
		r.Set("direction", "out")
		r.Set("amount_minor", 10000)
		r.Set("currency", "INR")
		r.Set("category", cat.Id)
		r.Set("occurred_on", "2026-12-08 00:00:00.000Z")
		r.Set("source", "manual")
		r.Set("created_by", usr.Id)
		if tags != nil {
			r.Set("tags", tags)
		}
		return r
	}

	for _, count := range []int{0, 1, 5} {
		if err := app.Save(makeEntry(tagIDs[:count])); err != nil {
			t.Errorf("app.Save with %d tags failed: %v", count, err)
		}
	}
	if err := app.Save(makeEntry(tagIDs[:6])); err == nil {
		t.Errorf("app.Save with 6 tags succeeded, want MaxSelect=5 validation error")
	}
}

func TestG1TagsAPIRules(t *testing.T) {
	type apiFixture struct {
		accountA *core.Record
		tokenA   string
		tagA     *core.Record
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

		tagsCol, _ := app.FindCollectionByNameOrId("tags")
		tagA := core.NewRecord(tagsCol)
		tagA.Set("account", accountA.Id)
		tagA.Set("name", "goa")
		if err := app.Save(tagA); err != nil {
			t.Fatalf("save tagA: %v", err)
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
			tagA:     tagA,
			accountB: accountB,
			tokenB:   tokenB,
		}
	}

	t.Run("unauthenticated list returns empty", func(t *testing.T) {
		(&tests.ApiScenario{
			Name:            "unauth list tags",
			Method:          http.MethodGet,
			URL:             "/api/collections/tags/records",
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
			Name:            "unauth create tags",
			Method:          http.MethodPost,
			URL:             "/api/collections/tags/records",
			Body:            strings.NewReader(fmt.Sprintf(`{"account":%q,"name":"work"}`, fix.accountA.Id)),
			ExpectedStatus:  http.StatusBadRequest,
			ExpectedContent: []string{`"status":400`},
			TestAppFactory:  func(t testing.TB) *tests.TestApp { return app },
		}).Test(t)
	})

	t.Run("userA can list view create and patch own tag", func(t *testing.T) {
		app1, fix1 := setup(t)
		(&tests.ApiScenario{
			Name:            "userA list tags",
			Method:          http.MethodGet,
			URL:             "/api/collections/tags/records",
			Headers:         map[string]string{"Authorization": fix1.tokenA},
			ExpectedStatus:  http.StatusOK,
			ExpectedContent: []string{`"totalItems":1`, fix1.tagA.Id},
			TestAppFactory:  func(t testing.TB) *tests.TestApp { return app1 },
		}).Test(t)

		app2, fix2 := setup(t)
		(&tests.ApiScenario{
			Name:            "userA view own tag",
			Method:          http.MethodGet,
			URL:             "/api/collections/tags/records/" + fix2.tagA.Id,
			Headers:         map[string]string{"Authorization": fix2.tokenA},
			ExpectedStatus:  http.StatusOK,
			ExpectedContent: []string{fix2.tagA.Id, `"name":"goa"`},
			TestAppFactory:  func(t testing.TB) *tests.TestApp { return app2 },
		}).Test(t)

		app3, fix3 := setup(t)
		(&tests.ApiScenario{
			Name:            "userA create own tag",
			Method:          http.MethodPost,
			URL:             "/api/collections/tags/records",
			Headers:         map[string]string{"Authorization": fix3.tokenA},
			Body:            strings.NewReader(fmt.Sprintf(`{"account":%q,"name":"office"}`, fix3.accountA.Id)),
			ExpectedStatus:  http.StatusOK,
			ExpectedContent: []string{`"name":"office"`},
			TestAppFactory:  func(t testing.TB) *tests.TestApp { return app3 },
		}).Test(t)

		app4, fix4 := setup(t)
		(&tests.ApiScenario{
			Name:            "userA patch own tag name",
			Method:          http.MethodPatch,
			URL:             "/api/collections/tags/records/" + fix4.tagA.Id,
			Headers:         map[string]string{"Authorization": fix4.tokenA},
			Body:            strings.NewReader(`{"name":"goa-trip"}`),
			ExpectedStatus:  http.StatusOK,
			ExpectedContent: []string{`"name":"goa-trip"`},
			TestAppFactory:  func(t testing.TB) *tests.TestApp { return app4 },
		}).Test(t)

		app5, fix5 := setup(t)
		(&tests.ApiScenario{
			Name:            "userA cannot reassign own tag account",
			Method:          http.MethodPatch,
			URL:             "/api/collections/tags/records/" + fix5.tagA.Id,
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
			Name:               "userB list tags sees none of accountA",
			Method:             http.MethodGet,
			URL:                "/api/collections/tags/records",
			Headers:            map[string]string{"Authorization": fix1.tokenB},
			ExpectedStatus:     http.StatusOK,
			ExpectedContent:    []string{`"items":[]`, `"totalItems":0`},
			NotExpectedContent: []string{fix1.tagA.Id},
			TestAppFactory:     func(t testing.TB) *tests.TestApp { return app1 },
		}).Test(t)

		app2, fix2 := setup(t)
		(&tests.ApiScenario{
			Name:            "userB view accountA tag returns 404",
			Method:          http.MethodGet,
			URL:             "/api/collections/tags/records/" + fix2.tagA.Id,
			Headers:         map[string]string{"Authorization": fix2.tokenB},
			ExpectedStatus:  http.StatusNotFound,
			ExpectedContent: []string{`"status":404`},
			TestAppFactory:  func(t testing.TB) *tests.TestApp { return app2 },
		}).Test(t)

		app3, fix3 := setup(t)
		(&tests.ApiScenario{
			Name:            "userB patch accountA tag returns 404",
			Method:          http.MethodPatch,
			URL:             "/api/collections/tags/records/" + fix3.tagA.Id,
			Headers:         map[string]string{"Authorization": fix3.tokenB},
			Body:            strings.NewReader(`{"name":"Hijacked"}`),
			ExpectedStatus:  http.StatusNotFound,
			ExpectedContent: []string{`"status":404`},
			TestAppFactory:  func(t testing.TB) *tests.TestApp { return app3 },
		}).Test(t)

		app4, fix4 := setup(t)
		(&tests.ApiScenario{
			Name:            "userB create tag into accountA rejected",
			Method:          http.MethodPost,
			URL:             "/api/collections/tags/records",
			Headers:         map[string]string{"Authorization": fix4.tokenB},
			Body:            strings.NewReader(fmt.Sprintf(`{"account":%q,"name":"Injected"}`, fix4.accountA.Id)),
			ExpectedStatus:  http.StatusBadRequest,
			ExpectedContent: []string{`"status":400`},
			TestAppFactory:  func(t testing.TB) *tests.TestApp { return app4 },
		}).Test(t)
	})

	t.Run("userA cannot hard-delete own tag via API", func(t *testing.T) {
		app, fix := setup(t)
		(&tests.ApiScenario{
			Name:            "userA delete own tag forbidden",
			Method:          http.MethodDelete,
			URL:             "/api/collections/tags/records/" + fix.tagA.Id,
			Headers:         map[string]string{"Authorization": fix.tokenA},
			ExpectedStatus:  http.StatusForbidden,
			ExpectedContent: []string{`"status":403`},
			TestAppFactory:  func(t testing.TB) *tests.TestApp { return app },
		}).Test(t)
	})
}
