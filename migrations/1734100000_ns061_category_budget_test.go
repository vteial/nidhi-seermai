package migrations_test

import (
	"io"
	"log/slog"
	"strings"
	"testing"

	"github.com/pocketbase/pocketbase/core"
	"github.com/pocketbase/pocketbase/tests"
	"github.com/vteial/nidhi-seermai/internal/config"
	"github.com/vteial/nidhi-seermai/internal/seed"
	_ "github.com/vteial/nidhi-seermai/migrations"
)

func TestNS061CategoryBudgetMigration(t *testing.T) {
	app, err := tests.NewTestApp(t.TempDir())
	if err != nil {
		t.Fatalf("NewTestApp failed: %v", err)
	}
	defer app.Cleanup()

	col, err := app.FindCollectionByNameOrId("categories")
	if err != nil {
		t.Fatalf("categories collection missing: %v", err)
	}
	f, ok := col.Fields.GetByName("monthly_budget_minor").(*core.NumberField)
	if !ok || f == nil {
		t.Fatalf("categories missing number field monthly_budget_minor: %T", col.Fields.GetByName("monthly_budget_minor"))
	}
	if f.Required || !f.OnlyInt || f.Min == nil || *f.Min != 1 {
		t.Errorf("monthly_budget_minor = (required %v, onlyInt %v, min %v), want optional integer, min 1", f.Required, f.OnlyInt, f.Min)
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

	newCat := func(c *core.Collection, name string, budget any) *core.Record {
		rec := core.NewRecord(c)
		rec.Set("account", acc.Id)
		rec.Set("name", name)
		rec.Set("archived", false)
		if budget != nil {
			rec.Set("monthly_budget_minor", budget)
		}
		return rec
	}

	with := newCat(col, "Budgeted", 600000)
	without := newCat(col, "Unbudgeted", nil)
	for _, r := range []*core.Record{with, without} {
		if err := app.Save(r); err != nil {
			t.Fatalf("save %q: %v", r.GetString("name"), err)
		}
	}
	if err := app.Save(newCat(col, "Negative", -5)); err == nil {
		t.Errorf("saving a category with budget -5 succeeded, want validation error")
	}
	if err := app.Save(newCat(col, "Fraction", 1.5)); err == nil {
		t.Errorf("saving a category with budget 1.5 succeeded, want validation error")
	}
	if got, _ := app.FindRecordById("categories", with.Id); got == nil || got.GetInt("monthly_budget_minor") != 600000 {
		t.Errorf("budgeted category reads back %v, want 600000", got)
	}
	if got, _ := app.FindRecordById("categories", without.Id); got == nil || got.GetInt("monthly_budget_minor") != 0 {
		t.Errorf("unbudgeted category reads back %v, want 0", got)
	}

	// API rules are unchanged by this migration: compare with a sibling collection state.
	rules := func(c *core.Collection) [5]string {
		out := [5]string{}
		for i, r := range []*string{c.ListRule, c.ViewRule, c.CreateRule, c.UpdateRule, c.DeleteRule} {
			if r == nil {
				out[i] = "<nil>"
			} else {
				out[i] = "=" + *r
			}
		}
		return out
	}
	rulesBefore := rules(col)

	runner := core.NewMigrationsRunner(app, core.AppMigrations)
	if applied, err := runner.Up(); err != nil || len(applied) != 0 {
		t.Fatalf("second runner.Up() = (%v, %v), want empty", applied, err)
	}

	steps := stepsFromMigration(t, "1734100000_ns061_category_budget.go")
	reverted, err := runner.Down(steps)
	if err != nil {
		t.Fatalf("runner.Down(%d) failed: %v", steps, err)
	}
	if len(reverted) != steps || !strings.Contains(reverted[len(reverted)-1], "ns061_category_budget") {
		t.Fatalf("reverted = %v, want %d steps ending with ns061_category_budget", reverted, steps)
	}
	down, err := app.FindCollectionByNameOrId("categories")
	if err != nil {
		t.Fatalf("categories missing after Down: %v", err)
	}
	if down.Fields.GetByName("monthly_budget_minor") != nil {
		t.Fatalf("monthly_budget_minor still exists after Down")
	}
	if err := app.Save(down); err != nil {
		t.Errorf("categories collection invalid after Down: %v", err)
	}
	legacy := newCat(down, "Legacy", nil)
	if err := app.Save(legacy); err != nil {
		t.Fatalf("save category after Down: %v", err)
	}

	reapplied, err := runner.Up()
	if err != nil || len(reapplied) != steps {
		t.Fatalf("upgrade runner.Up() = (%v, %v), want %d steps", reapplied, err, steps)
	}
	up, _ := app.FindCollectionByNameOrId("categories")
	rulesAfter := rules(up)
	if rulesBefore != rulesAfter {
		t.Errorf("API rules changed: %v -> %v", rulesBefore, rulesAfter)
	}
	got, err := app.FindRecordById("categories", legacy.Id)
	if err != nil || got.GetInt("monthly_budget_minor") != 0 || got.GetString("name") != "Legacy" {
		t.Errorf("legacy category after Up = (%v, %v), want name Legacy, budget empty", got, err)
	}
}
