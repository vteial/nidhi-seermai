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

func TestNS088SavedFilterAmountMigration(t *testing.T) {
	app, err := tests.NewTestApp(t.TempDir())
	if err != nil {
		t.Fatalf("NewTestApp failed: %v", err)
	}
	defer app.Cleanup()

	sfCol, err := app.FindCollectionByNameOrId("saved_filters")
	if err != nil {
		t.Fatalf("saved_filters collection missing: %v", err)
	}
	for _, fieldName := range []string{"min_amount_minor", "max_amount_minor"} {
		f, ok := sfCol.Fields.GetByName(fieldName).(*core.NumberField)
		if !ok || f == nil {
			t.Fatalf("saved_filters missing number field %s: %T", fieldName, sfCol.Fields.GetByName(fieldName))
		}
		if f.Required || !f.OnlyInt || f.Min == nil || *f.Min != 1 {
			t.Errorf("%s = (required %v, onlyInt %v, min %v), want optional integer, min 1", fieldName, f.Required, f.OnlyInt, f.Min)
		}
	}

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
	rulesBefore := rules(sfCol)

	runner := core.NewMigrationsRunner(app, core.AppMigrations)
	if applied, err := runner.Up(); err != nil || len(applied) != 0 {
		t.Fatalf("second runner.Up() = (%v, %v), want empty", applied, err)
	}

	// Simulate pre-NS-088 saved_filters without min_amount_minor / max_amount_minor.
	downSteps := stepsFromMigration(t, "1734400000_ns088_saved_filter_amount.go")
	reverted, err := runner.Down(downSteps)
	if err != nil {
		t.Fatalf("runner.Down(%d) failed: %v", downSteps, err)
	}
	if len(reverted) != downSteps || !strings.Contains(reverted[len(reverted)-1], "ns088_saved_filter_amount") {
		t.Fatalf("reverted = %v, want %d steps ending with ns088_saved_filter_amount", reverted, downSteps)
	}
	sfAfterDown, err := app.FindCollectionByNameOrId("saved_filters")
	if err != nil {
		t.Fatalf("saved_filters missing after Down: %v", err)
	}
	for _, fieldName := range []string{"min_amount_minor", "max_amount_minor"} {
		if sfAfterDown.Fields.GetByName(fieldName) != nil {
			t.Fatalf("saved_filters.%s still exists after Down", fieldName)
		}
	}
	if err := app.Save(sfAfterDown); err != nil {
		t.Errorf("saved_filters collection invalid after Down: %v", err)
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

	oldFilter := core.NewRecord(sfAfterDown)
	oldFilter.Set("account", acc.Id)
	oldFilter.Set("name", "Legacy filter")
	oldFilter.Set("period", "this_month")
	if err := app.Save(oldFilter); err != nil {
		t.Fatalf("save pre-NS-088 saved filter: %v", err)
	}

	// Re-apply migration and confirm old filter loads cleanly with empty bounds.
	reapplied, err := runner.Up()
	if err != nil || len(reapplied) != downSteps {
		t.Fatalf("upgrade runner.Up() = (%v, %v), want %d steps", reapplied, err, downSteps)
	}
	loadedOld, err := app.FindRecordById("saved_filters", oldFilter.Id)
	if err != nil {
		t.Fatalf("load legacy saved filter: %v", err)
	}
	if loadedOld.GetInt("min_amount_minor") != 0 || loadedOld.GetInt("max_amount_minor") != 0 || loadedOld.GetString("name") != "Legacy filter" {
		t.Errorf("loaded legacy filter = (%d, %d, %q), want (0, 0, \"Legacy filter\")",
			loadedOld.GetInt("min_amount_minor"), loadedOld.GetInt("max_amount_minor"), loadedOld.GetString("name"))
	}

	sfUp, _ := app.FindCollectionByNameOrId("saved_filters")
	if rulesAfter := rules(sfUp); rulesBefore != rulesAfter {
		t.Errorf("API rules changed: %v -> %v", rulesBefore, rulesAfter)
	}

	newFilter := func(name string, minVal, maxVal any) *core.Record {
		rec := core.NewRecord(sfUp)
		rec.Set("account", acc.Id)
		rec.Set("name", name)
		rec.Set("period", "this_month")
		if minVal != nil {
			rec.Set("min_amount_minor", minVal)
		}
		if maxVal != nil {
			rec.Set("max_amount_minor", maxVal)
		}
		return rec
	}

	for _, tc := range []struct {
		name           string
		minVal, maxVal any
		wantMin        int
		wantMax        int
	}{
		{"Min only", 50000, nil, 50000, 0},
		{"Max only", nil, 500000, 0, 500000},
		{"Both", 50000, 500000, 50000, 500000},
		{"Neither", nil, nil, 0, 0},
	} {
		rec := newFilter(tc.name, tc.minVal, tc.maxVal)
		if err := app.Save(rec); err != nil {
			t.Fatalf("save %q failed: %v", tc.name, err)
		}
		got, err := app.FindRecordById("saved_filters", rec.Id)
		if err != nil || got.GetInt("min_amount_minor") != tc.wantMin || got.GetInt("max_amount_minor") != tc.wantMax {
			t.Errorf("saved filter %q = (%d, %d, %v), want (%d, %d)", tc.name,
				got.GetInt("min_amount_minor"), got.GetInt("max_amount_minor"), err, tc.wantMin, tc.wantMax)
		}
	}

	for _, bad := range []struct {
		name           string
		minVal, maxVal any
	}{
		{"Negative min", -5, nil},
		{"Fraction max", nil, 1.5},
	} {
		if err := app.Save(newFilter(bad.name, bad.minVal, bad.maxVal)); err == nil {
			t.Errorf("saving %q succeeded, want validation error", bad.name)
		}
	}
}
