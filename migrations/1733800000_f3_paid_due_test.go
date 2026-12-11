package migrations_test

import (
	"io"
	"log/slog"
	"strings"
	"testing"

	"github.com/pocketbase/dbx"
	"github.com/pocketbase/pocketbase/core"
	"github.com/pocketbase/pocketbase/tests"
	"github.com/vteial/nidhi-seermai/internal/config"
	"github.com/vteial/nidhi-seermai/internal/seed"
	_ "github.com/vteial/nidhi-seermai/migrations"
)

func TestF3PaidDueMigrationUpDownIdempotentAndExistingLedger(t *testing.T) {
	app, err := tests.NewTestApp(t.TempDir())
	if err != nil {
		t.Fatalf("NewTestApp failed: %v", err)
	}
	defer app.Cleanup()

	// 1. Verify up migration applied on fresh data dir and touched only ledger_entries.paid_due.
	ledgerCol, err := app.FindCollectionByNameOrId("ledger_entries")
	if err != nil {
		t.Fatalf("ledger_entries collection missing: %v", err)
	}
	paidDueField, ok := ledgerCol.Fields.GetByName("paid_due").(*core.TextField)
	if !ok || paidDueField == nil {
		t.Fatalf("ledger_entries missing paid_due text field")
	}
	if paidDueField.Required || paidDueField.Pattern != `^\d{4}-\d{2}-\d{2}$` {
		t.Errorf("ledger_entries.paid_due unexpected: %+v", paidDueField)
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

	// 3. Simulate pre-F3 database: Down to before F3, seed data + existing ledger_entries row, then Up().
	downSteps := stepsFromMigration(t, "1733800000_f3_paid_due.go")
	reverted, err := runner.Down(downSteps)
	if err != nil {
		t.Fatalf("runner.Down(%d) failed: %v", downSteps, err)
	}
	if len(reverted) != downSteps || !strings.Contains(reverted[len(reverted)-1], "f3_paid_due") {
		t.Fatalf("reverted = %v, want %d steps ending with 1733800000_f3_paid_due.go", reverted, downSteps)
	}
	ledgerAfterDown, err := app.FindCollectionByNameOrId("ledger_entries")
	if err != nil {
		t.Fatalf("ledger_entries missing after Down(%d): %v", downSteps, err)
	}
	if ledgerAfterDown.Fields.GetByName("paid_due") != nil {
		t.Fatalf("ledger_entries.paid_due still exists after Down(%d)", downSteps)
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
	existingEntry.Set("note", "pre-f3 expense")
	existingEntry.Set("created_by", usr.Id)
	if err := app.Save(existingEntry); err != nil {
		t.Fatalf("save pre-F3 ledger entry: %v", err)
	}

	// Upgrade to F3.
	reapplied, err := runner.Up()
	if err != nil {
		t.Fatalf("upgrade runner.Up() failed: %v", err)
	}
	if len(reapplied) != downSteps {
		t.Fatalf("upgrade runner.Up() applied %v, want %d", reapplied, downSteps)
	}
	loadedExisting, err := app.FindRecordById("ledger_entries", existingEntry.Id)
	if err != nil {
		t.Fatalf("existing ledger entry failed to load after F3 up: %v", err)
	}
	if loadedExisting.GetInt("amount_minor") != 45000 || loadedExisting.GetString("note") != "pre-f3 expense" || loadedExisting.GetString("paid_due") != "" {
		t.Errorf("loaded existing entry unexpected: amount=%d note=%q paid_due=%q",
			loadedExisting.GetInt("amount_minor"), loadedExisting.GetString("note"), loadedExisting.GetString("paid_due"))
	}

	// Second Up after upgrade changes nothing.
	again, err := runner.Up()
	if err != nil || len(again) != 0 {
		t.Fatalf("second upgrade runner.Up() = (%v, %v), want empty", again, err)
	}

	// 4. Save an entry with paid_due and an entry without, verify Down removes paid_due cleanly while keeping entries.
	ledgerCol2, err := app.FindCollectionByNameOrId("ledger_entries")
	if err != nil {
		t.Fatalf("find ledger_entries: %v", err)
	}
	withPaidDue := core.NewRecord(ledgerCol2)
	withPaidDue.Set("account", acc.Id)
	withPaidDue.Set("direction", "out")
	withPaidDue.Set("amount_minor", 99900)
	withPaidDue.Set("currency", "INR")
	withPaidDue.Set("category", cat.Id)
	withPaidDue.Set("occurred_on", "2026-12-10 00:00:00.000Z")
	withPaidDue.Set("source", "manual")
	withPaidDue.Set("paid_due", "2026-12-15")
	withPaidDue.Set("created_by", usr.Id)
	if err := app.Save(withPaidDue); err != nil {
		t.Fatalf("save entry with paid_due: %v", err)
	}

	// Invalid paid_due format rejected at schema level.
	invalidDue := core.NewRecord(ledgerCol2)
	invalidDue.Set("account", acc.Id)
	invalidDue.Set("direction", "out")
	invalidDue.Set("amount_minor", 10000)
	invalidDue.Set("currency", "INR")
	invalidDue.Set("category", cat.Id)
	invalidDue.Set("occurred_on", "2026-12-10 00:00:00.000Z")
	invalidDue.Set("source", "manual")
	invalidDue.Set("paid_due", "15-12-2026")
	invalidDue.Set("created_by", usr.Id)
	if err := app.Save(invalidDue); err == nil {
		t.Errorf("app.Save succeeded with invalid paid_due format, want validation error")
	}

	if _, err := runner.Down(downSteps); err != nil {
		t.Fatalf("Down(%d) failed: %v", downSteps, err)
	}
	ledgerAfterSecondDown, err := app.FindCollectionByNameOrId("ledger_entries")
	if err != nil {
		t.Fatalf("ledger_entries missing after second Down: %v", err)
	}
	if ledgerAfterSecondDown.Fields.GetByName("paid_due") != nil {
		t.Fatalf("ledger_entries.paid_due still exists after second Down")
	}
	for _, id := range []string{existingEntry.Id, withPaidDue.Id} {
		if _, err := app.FindRecordById("ledger_entries", id); err != nil {
			t.Errorf("ledger entry %s failed to load after Down(%d): %v", id, downSteps, err)
		}
	}

	if _, err := runner.Up(); err != nil {
		t.Fatalf("final runner.Up() failed: %v", err)
	}
}
