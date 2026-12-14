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

func TestNS054SavedFilterProjectMigration(t *testing.T) {
	app, err := tests.NewTestApp(t.TempDir())
	if err != nil {
		t.Fatalf("NewTestApp failed: %v", err)
	}
	defer app.Cleanup()

	sfCol, err := app.FindCollectionByNameOrId("saved_filters")
	if err != nil {
		t.Fatalf("saved_filters collection missing: %v", err)
	}
	projField, ok := sfCol.Fields.GetByName("project").(*core.TextField)
	if !ok || projField == nil {
		t.Fatalf("saved_filters missing text field project: %T", sfCol.Fields.GetByName("project"))
	}
	if projField.Required {
		t.Errorf("saved_filters.project should not be required")
	}

	runner := core.NewMigrationsRunner(app, core.AppMigrations)
	if applied, err := runner.Up(); err != nil || len(applied) != 0 {
		t.Fatalf("second runner.Up() = (%v, %v), want empty", applied, err)
	}

	// Simulate pre-NS-054 saved filter without a project field.
	downSteps := stepsFromMigration(t, "1734000000_ns054_saved_filter_project.go")
	reverted, err := runner.Down(downSteps)
	if err != nil {
		t.Fatalf("runner.Down(%d) failed: %v", downSteps, err)
	}
	if len(reverted) != downSteps || !strings.Contains(reverted[len(reverted)-1], "ns054_saved_filter_project") {
		t.Fatalf("reverted = %v, want %d steps ending with ns054_saved_filter_project", reverted, downSteps)
	}
	sfAfterDown, err := app.FindCollectionByNameOrId("saved_filters")
	if err != nil {
		t.Fatalf("saved_filters missing after Down: %v", err)
	}
	if sfAfterDown.Fields.GetByName("project") != nil {
		t.Fatalf("saved_filters.project still exists after Down")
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
		t.Fatalf("save pre-NS-054 saved filter: %v", err)
	}

	// Re-apply migration and confirm old filter loads cleanly with empty project.
	reapplied, err := runner.Up()
	if err != nil || len(reapplied) != downSteps {
		t.Fatalf("upgrade runner.Up() = (%v, %v), want %d steps", reapplied, err, downSteps)
	}
	loadedOld, err := app.FindRecordById("saved_filters", oldFilter.Id)
	if err != nil {
		t.Fatalf("load legacy saved filter: %v", err)
	}
	if loadedOld.GetString("project") != "" || loadedOld.GetString("name") != "Legacy filter" {
		t.Errorf("loaded legacy filter = (%q, %q), want (\"\", \"Legacy filter\")", loadedOld.GetString("project"), loadedOld.GetString("name"))
	}

	// Confirm empty string, project ID, and "none" all save cleanly.
	sfUp, _ := app.FindCollectionByNameOrId("saved_filters")
	for _, tc := range []struct {
		name    string
		project string
	}{
		{"With project ID", "proj12345678901"},
		{"No project", "none"},
		{"All projects", ""},
	} {
		rec := core.NewRecord(sfUp)
		rec.Set("account", acc.Id)
		rec.Set("name", tc.name)
		rec.Set("period", "this_month")
		rec.Set("project", tc.project)
		if err := app.Save(rec); err != nil {
			t.Fatalf("save %q failed: %v", tc.name, err)
		}
		got, err := app.FindRecordById("saved_filters", rec.Id)
		if err != nil || got.GetString("project") != tc.project {
			t.Errorf("saved filter %q project = %q (%v), want %q", tc.name, got.GetString("project"), err, tc.project)
		}
	}
}
