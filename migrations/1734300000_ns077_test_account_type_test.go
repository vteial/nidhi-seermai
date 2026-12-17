package migrations_test

import (
	"slices"
	"strings"
	"testing"

	"github.com/pocketbase/pocketbase/core"
	"github.com/pocketbase/pocketbase/tests"
	_ "github.com/vteial/nidhi-seermai/migrations"
)

func TestNS077AccountTypeTestMigration(t *testing.T) {
	app, err := tests.NewTestApp(t.TempDir())
	if err != nil {
		t.Fatalf("NewTestApp failed: %v", err)
	}
	defer app.Cleanup()

	accounts, err := app.FindCollectionByNameOrId("accounts")
	if err != nil {
		t.Fatalf("accounts collection missing: %v", err)
	}
	typeField, ok := accounts.Fields.GetByName("type").(*core.SelectField)
	if !ok || typeField == nil {
		t.Fatalf("accounts.type = %T, want *core.SelectField", accounts.Fields.GetByName("type"))
	}
	for _, want := range []string{"personal", "shop", "test"} {
		if !slices.Contains(typeField.Values, want) {
			t.Errorf("accounts.type values %v missing %q", typeField.Values, want)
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
	rulesBefore := rules(accounts)

	personalAcc := core.NewRecord(accounts)
	personalAcc.Set("name", "Personal")
	personalAcc.Set("type", "personal")
	if err := app.Save(personalAcc); err != nil {
		t.Fatalf("save personal account: %v", err)
	}

	testAcc := core.NewRecord(accounts)
	testAcc.Set("name", "Test")
	testAcc.Set("type", "test")
	if err := app.Save(testAcc); err != nil {
		t.Fatalf("save test account: %v", err)
	}

	invalidAcc := core.NewRecord(accounts)
	invalidAcc.Set("name", "Invalid")
	invalidAcc.Set("type", "bogus")
	if err := app.Save(invalidAcc); err == nil {
		t.Errorf("saving account with invalid type succeeded, want validation error")
	}

	runner := core.NewMigrationsRunner(app, core.AppMigrations)
	if applied, err := runner.Up(); err != nil || len(applied) != 0 {
		t.Fatalf("second runner.Up() = (%v, %v), want empty", applied, err)
	}

	steps := stepsFromMigration(t, "1734300000_ns077_test_account_type.go")

	// Down must fail while a test account exists and must never delete it.
	if _, err := runner.Down(steps); err == nil {
		t.Fatalf("runner.Down(%d) succeeded while a test account exists, want error", steps)
	}
	if got, err := app.FindRecordById("accounts", testAcc.Id); err != nil || got.GetString("type") != "test" {
		t.Fatalf("test account missing or altered after refused Down: (%v, %v)", got, err)
	}

	// Delete the test account; Down must then succeed and remove "test" from values.
	if err := app.Delete(testAcc); err != nil {
		t.Fatalf("delete test account: %v", err)
	}
	reverted, err := runner.Down(steps)
	if err != nil {
		t.Fatalf("runner.Down(%d) failed after deleting test account: %v", steps, err)
	}
	if len(reverted) != steps || !strings.Contains(reverted[len(reverted)-1], "ns077_test_account_type") {
		t.Fatalf("reverted = %v, want %d steps ending with ns077_test_account_type", reverted, steps)
	}

	downCol, err := app.FindCollectionByNameOrId("accounts")
	if err != nil {
		t.Fatalf("accounts missing after Down: %v", err)
	}
	downField, ok := downCol.Fields.GetByName("type").(*core.SelectField)
	if !ok || downField == nil {
		t.Fatalf("accounts.type missing after Down")
	}
	if slices.Contains(downField.Values, "test") {
		t.Errorf("accounts.type still contains %q after Down: %v", "test", downField.Values)
	}
	for _, want := range []string{"personal", "shop"} {
		if !slices.Contains(downField.Values, want) {
			t.Errorf("accounts.type missing %q after Down: %v", want, downField.Values)
		}
	}

	rejectedTest := core.NewRecord(downCol)
	rejectedTest.Set("name", "Test")
	rejectedTest.Set("type", "test")
	if err := app.Save(rejectedTest); err == nil {
		t.Errorf("saving account with type test after Down succeeded, want validation error")
	}

	// Re-apply Up and confirm "test" works again and existing records/rules are intact.
	reapplied, err := runner.Up()
	if err != nil || len(reapplied) != steps {
		t.Fatalf("runner.Up() = (%v, %v), want %d steps", reapplied, err, steps)
	}
	upCol, _ := app.FindCollectionByNameOrId("accounts")
	if rulesBefore != rules(upCol) {
		t.Errorf("API rules changed: %v -> %v", rulesBefore, rules(upCol))
	}
	if got, err := app.FindRecordById("accounts", personalAcc.Id); err != nil || got.GetString("name") != "Personal" {
		t.Errorf("personal account after Up = (%v, %v), want Personal", got, err)
	}
	testAccAgain := core.NewRecord(upCol)
	testAccAgain.Set("name", "Test")
	testAccAgain.Set("type", "test")
	if err := app.Save(testAccAgain); err != nil {
		t.Fatalf("save test account after re-Up: %v", err)
	}
}
