package ledger_test

import (
	"context"
	"testing"

	"github.com/pocketbase/pocketbase/core"
	"github.com/vteial/nidhi-seermai/internal/ledger"
)

func TestProjectSummaries(t *testing.T) {
	f := newFixture(t, nil)
	ctx := context.Background()

	mkProject := func(acc, name string) ledger.Project {
		t.Helper()
		p, err := f.svc.CreateProject(ctx, acc, ledger.ProjectInput{Name: name})
		if err != nil {
			t.Fatalf("CreateProject %q: %v", name, err)
		}
		return p
	}
	spend := func(acc, user, cat, amount, date, project string) ledger.Entry {
		t.Helper()
		e, err := f.svc.Create(ctx, acc, user, ledger.Input{
			Amount: amount, CategoryID: cat, OccurredOn: date, ProjectID: project,
		})
		if err != nil {
			t.Fatalf("Create: %v", err)
		}
		return e
	}

	kitchen := mkProject(f.accountA, "Kitchen")
	goa := mkProject(f.accountA, "goa trip")
	other := mkProject(f.accountA, "Other month only")
	closed := mkProject(f.accountA, "Closed one")
	projB := mkProject(f.accountB, "B project")

	spend(f.accountA, f.userA, f.foodCatA, "100", "2026-12-01", kitchen.ID) // first day
	spend(f.accountA, f.userA, f.foodCatA, "50", "2026-12-31", kitchen.ID)  // last day
	spend(f.accountA, f.userA, f.foodCatA, "300", "2026-12-15", goa.ID)
	spend(f.accountA, f.userA, f.foodCatA, "10", "2026-12-20", closed.ID)
	spend(f.accountA, f.userA, f.foodCatA, "7", "2026-12-10", "")         // no project
	spend(f.accountA, f.userA, f.foodCatA, "3", "2026-12-11", "")         // no project
	spend(f.accountA, f.userA, f.foodCatA, "999", "2026-11-30", other.ID) // day before
	spend(f.accountA, f.userA, f.foodCatA, "888", "2027-01-01", other.ID) // day after
	if _, err := f.svc.CloseProject(ctx, f.accountA, closed.ID); err != nil {
		t.Fatalf("CloseProject: %v", err)
	}
	trashed := spend(f.accountA, f.userA, f.foodCatA, "777", "2026-12-05", kitchen.ID)
	if _, err := f.svc.SoftDelete(ctx, f.accountA, trashed.ID); err != nil {
		t.Fatalf("SoftDelete: %v", err)
	}
	spend(f.accountB, f.userB, f.catB, "5000", "2026-12-06", projB.ID)
	spend(f.accountB, f.userB, f.catB, "4000", "2026-12-06", "")

	leCol, _ := f.app.FindCollectionByNameOrId("ledger_entries")
	in := core.NewRecord(leCol)
	in.Set("account", f.accountA)
	in.Set("direction", "in")
	in.Set("amount_minor", 123400)
	in.Set("currency", "INR")
	in.Set("category", f.foodCatA)
	in.Set("project", kitchen.ID)
	in.Set("occurred_on", "2026-12-09 00:00:00.000Z")
	in.Set("created_by", f.userA)
	if err := f.app.Save(in); err != nil {
		t.Fatalf("save direction=in: %v", err)
	}

	got, err := f.svc.ProjectSummaries(ctx, f.accountA, "2026-12")
	if err != nil {
		t.Fatalf("ProjectSummaries: %v", err)
	}
	want := []ledger.ProjectMonthRow{
		{ProjectID: goa.ID, Name: "goa trip", TotalMinor: 30000, Count: 1},
		{ProjectID: kitchen.ID, Name: "Kitchen", TotalMinor: 15000, Count: 2},
		{ProjectID: closed.ID, Name: "Closed one", TotalMinor: 1000, Count: 1},
	}
	if len(got.Rows) != len(want) {
		t.Fatalf("rows = %+v, want %+v", got.Rows, want)
	}
	for i := range want {
		if got.Rows[i] != want[i] {
			t.Errorf("row %d = %+v, want %+v", i, got.Rows[i], want[i])
		}
	}
	if got.None.TotalMinor != 1000 || got.None.Count != 2 {
		t.Errorf("None = %+v, want 1000 x2", got.None)
	}

	sum, err := f.svc.Summary(ctx, f.accountA, "2026-12")
	if err != nil {
		t.Fatalf("Summary: %v", err)
	}
	rowTotal, rowCount := got.None.TotalMinor, got.None.Count
	for _, r := range got.Rows {
		rowTotal += r.TotalMinor
		rowCount += r.Count
	}
	if rowTotal != sum.TotalMinor || rowCount != sum.Count {
		t.Errorf("rows+None = %d x%d, Summary = %d x%d", rowTotal, rowCount, sum.TotalMinor, sum.Count)
	}

	// Month with no spending: no rows, zero None.
	empty, err := f.svc.ProjectSummaries(ctx, f.accountA, "2026-10")
	if err != nil {
		t.Fatalf("ProjectSummaries empty: %v", err)
	}
	if len(empty.Rows) != 0 || empty.None != (ledger.ProjectMonthNone{}) {
		t.Errorf("empty month = %+v, want nothing", empty)
	}

	// Month with spending but no projects: only None.
	onlyNone, err := f.svc.ProjectSummaries(ctx, f.accountB, "2026-11")
	if err != nil {
		t.Fatalf("ProjectSummaries B nov: %v", err)
	}
	if len(onlyNone.Rows) != 0 {
		t.Errorf("rows = %+v, want none", onlyNone.Rows)
	}
	spend(f.accountB, f.userB, f.catB, "12", "2026-11-05", "")
	onlyNone, err = f.svc.ProjectSummaries(ctx, f.accountB, "2026-11")
	if err != nil {
		t.Fatalf("ProjectSummaries B nov: %v", err)
	}
	if len(onlyNone.Rows) != 0 || onlyNone.None.TotalMinor != 1200 || onlyNone.None.Count != 1 {
		t.Errorf("only-None month = %+v", onlyNone)
	}

	// Another account's project never appears for account A.
	for _, r := range got.Rows {
		if r.ProjectID == projB.ID {
			t.Errorf("account B project leaked: %+v", r)
		}
	}

	// Invalid month returns the same error as Summary.
	_, errP := f.svc.ProjectSummaries(ctx, f.accountA, "2026-13")
	_, errS := f.svc.Summary(ctx, f.accountA, "2026-13")
	if errP == nil || errS == nil || errP.Error() != errS.Error() {
		t.Errorf("invalid month errors differ: %v vs %v", errP, errS)
	}
}
