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

func TestNS070BillDefaultTagsMigration(t *testing.T) {
	app, err := tests.NewTestApp(t.TempDir())
	if err != nil {
		t.Fatalf("NewTestApp failed: %v", err)
	}
	defer app.Cleanup()

	bills, err := app.FindCollectionByNameOrId("recurring_bills")
	if err != nil {
		t.Fatalf("recurring_bills collection missing: %v", err)
	}
	tagsCol, err := app.FindCollectionByNameOrId("tags")
	if err != nil {
		t.Fatalf("tags collection missing: %v", err)
	}
	f, ok := bills.Fields.GetByName("tags").(*core.RelationField)
	if !ok || f == nil {
		t.Fatalf("recurring_bills.tags = %T, want *core.RelationField", bills.Fields.GetByName("tags"))
	}
	if f.CollectionId != tagsCol.Id || f.MaxSelect != 5 || f.CascadeDelete || f.Required {
		t.Errorf("tags field = (collection %q, max %d, cascade %v, required %v), want tags collection, 5, false, false",
			f.CollectionId, f.MaxSelect, f.CascadeDelete, f.Required)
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
	cat := core.NewRecord(mustCollection(t, app, "categories"))
	cat.Set("account", acc.Id)
	cat.Set("name", "NS070 category")
	if err := app.Save(cat); err != nil {
		t.Fatalf("save category: %v", err)
	}
	newTag := func(name string) *core.Record {
		r := core.NewRecord(tagsCol)
		r.Set("account", acc.Id)
		r.Set("name", name)
		if err := app.Save(r); err != nil {
			t.Fatalf("save tag %q: %v", name, err)
		}
		return r
	}
	newBill := func(c *core.Collection, name string, tagIDs []string) *core.Record {
		r := core.NewRecord(c)
		r.Set("account", acc.Id)
		r.Set("name", name)
		r.Set("amount_minor", 10000)
		r.Set("category", cat.Id)
		r.Set("cycle", "monthly")
		r.Set("due_date", "2026-12-20 00:00:00.000Z")
		r.Set("anchor_day", 20)
		r.Set("active", true)
		if tagIDs != nil {
			r.Set("tags", tagIDs)
		}
		return r
	}
	t1, t2 := newTag("office"), newTag("reimbursable")

	with := newBill(bills, "With tags", []string{t1.Id, t2.Id})
	without := newBill(bills, "Without tags", nil)
	for _, r := range []*core.Record{with, without} {
		if err := app.Save(r); err != nil {
			t.Fatalf("save bill %q: %v", r.GetString("name"), err)
		}
	}
	if got, _ := app.FindRecordById("recurring_bills", with.Id); got == nil || len(got.GetStringSlice("tags")) != 2 {
		t.Errorf("bill with tags reads back %v, want 2 tags", got)
	}
	if got, _ := app.FindRecordById("recurring_bills", without.Id); got == nil || len(got.GetStringSlice("tags")) != 0 {
		t.Errorf("bill without tags reads back %v, want none", got)
	}
	six := make([]string, 0, 6)
	for _, n := range []string{"a", "b", "c", "d", "e", "f"} {
		six = append(six, newTag(n).Id)
	}
	if err := app.Save(newBill(bills, "Six tags", six)); err == nil {
		t.Errorf("saving a bill with 6 tags succeeded, want validation error")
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
	rulesBefore := rules(bills)

	runner := core.NewMigrationsRunner(app, core.AppMigrations)
	steps := stepsFromMigration(t, "1734200000_ns070_bill_default_tags.go")
	reverted, err := runner.Down(steps)
	if err != nil {
		t.Fatalf("runner.Down(%d) failed: %v", steps, err)
	}
	if len(reverted) != steps || !strings.Contains(reverted[len(reverted)-1], "ns070_bill_default_tags") {
		t.Fatalf("reverted = %v, want %d steps ending with ns070_bill_default_tags", reverted, steps)
	}
	down, err := app.FindCollectionByNameOrId("recurring_bills")
	if err != nil {
		t.Fatalf("recurring_bills missing after Down: %v", err)
	}
	if down.Fields.GetByName("tags") != nil {
		t.Fatalf("tags field still exists after Down")
	}
	if err := app.Save(down); err != nil {
		t.Errorf("recurring_bills invalid after Down: %v", err)
	}
	legacy := newBill(down, "Legacy", nil)
	if err := app.Save(legacy); err != nil {
		t.Fatalf("save bill after Down: %v", err)
	}

	reapplied, err := runner.Up()
	if err != nil || len(reapplied) != steps {
		t.Fatalf("runner.Up() = (%v, %v), want %d steps", reapplied, err, steps)
	}
	up, _ := app.FindCollectionByNameOrId("recurring_bills")
	if rulesBefore != rules(up) {
		t.Errorf("API rules changed: %v -> %v", rulesBefore, rules(up))
	}
	got, err := app.FindRecordById("recurring_bills", legacy.Id)
	if err != nil || got.GetString("name") != "Legacy" || len(got.GetStringSlice("tags")) != 0 {
		t.Errorf("legacy bill after Up = (%v, %v), want name Legacy, no tags", got, err)
	}
}

func mustCollection(t *testing.T, app core.App, name string) *core.Collection {
	t.Helper()
	c, err := app.FindCollectionByNameOrId(name)
	if err != nil {
		t.Fatalf("collection %q: %v", name, err)
	}
	return c
}
