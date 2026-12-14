package ledger_test

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"testing"

	"github.com/pocketbase/dbx"
	"github.com/pocketbase/pocketbase/core"
	"github.com/vteial/nidhi-seermai/internal/ledger"
	"github.com/vteial/nidhi-seermai/internal/money"
)

func TestProjectCreateUpdateCloseReopenAndOrdering(t *testing.T) {
	f := newFixture(t, nil)
	ctx := context.Background()

	// Create open project with dates and rupee budget.
	reno, err := f.svc.CreateProject(ctx, f.accountA, ledger.ProjectInput{
		Name:   "  Home Renovation  ",
		Start:  "2026-01-15",
		End:    "2026-06-30",
		Budget: "₹1,50,000.50",
	})
	if err != nil {
		t.Fatalf("CreateProject reno: %v", err)
	}
	if reno.ID == "" || reno.AccountID != f.accountA || reno.Name != "Home Renovation" ||
		reno.Start != "2026-01-15" || reno.End != "2026-06-30" ||
		reno.BudgetMinor != 15000050 || reno.Status != ledger.ProjectStatusOpen {
		t.Fatalf("created reno = %+v", reno)
	}

	// Optional fields omitted; "k" shorthand budget.
	laptop, err := f.svc.CreateProject(ctx, f.accountA, ledger.ProjectInput{
		Name:   "Laptop",
		Budget: "80k",
	})
	if err != nil {
		t.Fatalf("CreateProject laptop: %v", err)
	}
	if laptop.Start != "" || laptop.End != "" || laptop.BudgetMinor != 8000000 || laptop.Status != ledger.ProjectStatusOpen {
		t.Fatalf("created laptop = %+v", laptop)
	}

	apple, err := f.svc.CreateProject(ctx, f.accountA, ledger.ProjectInput{Name: "apple trip"})
	if err != nil {
		t.Fatalf("CreateProject apple: %v", err)
	}

	// Close laptop (and closing twice is idempotent).
	closed, err := f.svc.CloseProject(ctx, f.accountA, laptop.ID)
	if err != nil || closed.Status != ledger.ProjectStatusClosed {
		t.Fatalf("CloseProject = (%+v, %v)", closed, err)
	}
	closedAgain, err := f.svc.CloseProject(ctx, f.accountA, laptop.ID)
	if err != nil || closedAgain.Status != ledger.ProjectStatusClosed {
		t.Fatalf("second CloseProject = (%+v, %v)", closedAgain, err)
	}

	// UpdateProject edits name/dates/budget and keeps closed status unchanged.
	updatedClosed, err := f.svc.UpdateProject(ctx, f.accountA, laptop.ID, ledger.ProjectInput{
		Name:   "Work Laptop",
		Start:  "2026-02-01",
		End:    "2026-02-01", // same day allowed
		Budget: "90000",
	})
	if err != nil {
		t.Fatalf("UpdateProject closed: %v", err)
	}
	if updatedClosed.Name != "Work Laptop" || updatedClosed.Start != "2026-02-01" ||
		updatedClosed.End != "2026-02-01" || updatedClosed.BudgetMinor != 9000000 ||
		updatedClosed.Status != ledger.ProjectStatusClosed {
		t.Fatalf("updatedClosed = %+v", updatedClosed)
	}

	// Clearing optional fields on UpdateProject works.
	cleared, err := f.svc.UpdateProject(ctx, f.accountA, reno.ID, ledger.ProjectInput{
		Name: "Home Renovation",
	})
	if err != nil {
		t.Fatalf("UpdateProject clear optional: %v", err)
	}
	if cleared.Start != "" || cleared.End != "" || cleared.BudgetMinor != 0 || cleared.Status != ledger.ProjectStatusOpen {
		t.Fatalf("cleared = %+v", cleared)
	}

	// ListProjects orders Open first (by foldName), then Closed (by foldName).
	all, err := f.svc.ListProjects(ctx, f.accountA)
	if err != nil {
		t.Fatalf("ListProjects: %v", err)
	}
	if len(all) != 3 {
		t.Fatalf("len(ListProjects) = %d, want 3", len(all))
	}
	if all[0].ID != apple.ID || all[1].ID != reno.ID || all[2].ID != laptop.ID {
		t.Errorf("ListProjects order = [%s(%s), %s(%s), %s(%s)], want [apple trip, Home Renovation, Work Laptop]",
			all[0].Name, all[0].Status, all[1].Name, all[1].Status, all[2].Name, all[2].Status)
	}

	// ListOpenProjects excludes closed projects and orders by foldName.
	openOnly, err := f.svc.ListOpenProjects(ctx, f.accountA)
	if err != nil {
		t.Fatalf("ListOpenProjects: %v", err)
	}
	if len(openOnly) != 2 || openOnly[0].ID != apple.ID || openOnly[1].ID != reno.ID {
		t.Errorf("ListOpenProjects = %+v, want [apple trip, Home Renovation]", openOnly)
	}

	// Reopen restores status to open (idempotent on open).
	reopened, err := f.svc.ReopenProject(ctx, f.accountA, laptop.ID)
	if err != nil || reopened.Status != ledger.ProjectStatusOpen {
		t.Fatalf("ReopenProject = (%+v, %v)", reopened, err)
	}
	if reAgain, err := f.svc.ReopenProject(ctx, f.accountA, laptop.ID); err != nil || reAgain.Status != ledger.ProjectStatusOpen {
		t.Fatalf("second ReopenProject = (%+v, %v)", reAgain, err)
	}
	openNow, err := f.svc.ListOpenProjects(ctx, f.accountA)
	if err != nil || len(openNow) != 3 {
		t.Fatalf("ListOpenProjects after reopen = (%d, %v), want 3", len(openNow), err)
	}
}

func TestProjectNameRulesAndUniqueness(t *testing.T) {
	f := newFixture(t, nil)
	ctx := context.Background()

	// Empty / whitespace -> ReasonProjectNameRequired.
	for _, bad := range []string{"", "   ", "\t\n "} {
		_, err := f.svc.CreateProject(ctx, f.accountA, ledger.ProjectInput{Name: bad})
		wantValidationFieldReason(t, err, "name", ledger.ReasonProjectNameRequired)
	}

	// Control characters and invalid UTF-8 -> ReasonProjectNameInvalid.
	for _, bad := range []string{"a\nb", "a\rb", "a\tb", "a\x00b", "a\x7fb", "a\u2028b", "a\u2029b", "bad\xffutf8"} {
		_, err := f.svc.CreateProject(ctx, f.accountA, ledger.ProjectInput{Name: bad})
		wantValidationFieldReason(t, err, "name", ledger.ReasonProjectNameInvalid)
	}

	// 60 runes pass, 61 fail (Latin and Tamil, measured in runes after trimming).
	ok60 := strings.Repeat("a", 60)
	if p, err := f.svc.CreateProject(ctx, f.accountA, ledger.ProjectInput{Name: "  " + ok60 + "  "}); err != nil || p.Name != ok60 {
		t.Fatalf("60 Latin runes: (%+v, %v)", p, err)
	}
	_, err := f.svc.CreateProject(ctx, f.accountA, ledger.ProjectInput{Name: strings.Repeat("a", 61)})
	wantValidationFieldReason(t, err, "name", ledger.ReasonProjectNameTooLong)

	ta60 := strings.Repeat("த", 60)
	if p, err := f.svc.CreateProject(ctx, f.accountA, ledger.ProjectInput{Name: ta60}); err != nil || p.Name != ta60 {
		t.Fatalf("60 Tamil runes: (%+v, %v)", p, err)
	}
	_, err = f.svc.CreateProject(ctx, f.accountA, ledger.ProjectInput{Name: strings.Repeat("த", 61)})
	wantValidationFieldReason(t, err, "name", ledger.ReasonProjectNameTooLong)

	// Case-fold uniqueness (ASCII + Unicode via foldName).
	kitchen, err := f.svc.CreateProject(ctx, f.accountA, ledger.ProjectInput{Name: "Kitchen"})
	if err != nil {
		t.Fatal(err)
	}
	for _, dup := range []string{"kitchen", "KITCHEN", "  kItChEn "} {
		_, err := f.svc.CreateProject(ctx, f.accountA, ledger.ProjectInput{Name: dup})
		wantValidationFieldReason(t, err, "name", ledger.ReasonProjectNameDuplicate)
	}

	if _, err := f.svc.CreateProject(ctx, f.accountA, ledger.ProjectInput{Name: "Café"}); err != nil {
		t.Fatal(err)
	}
	for _, dup := range []string{"CAFÉ", "café"} {
		_, err := f.svc.CreateProject(ctx, f.accountA, ledger.ProjectInput{Name: dup})
		wantValidationFieldReason(t, err, "name", ledger.ReasonProjectNameDuplicate)
	}
	if _, err := f.svc.CreateProject(ctx, f.accountA, ledger.ProjectInput{Name: "Ärger"}); err != nil {
		t.Fatal(err)
	}
	_, err = f.svc.CreateProject(ctx, f.accountA, ledger.ProjectInput{Name: "ärger"})
	wantValidationFieldReason(t, err, "name", ledger.ReasonProjectNameDuplicate)

	if _, err := f.svc.CreateProject(ctx, f.accountA, ledger.ProjectInput{Name: "ǅungla"}); err != nil {
		t.Fatal(err)
	}
	_, err = f.svc.CreateProject(ctx, f.accountA, ledger.ProjectInput{Name: "ǆungla"})
	wantValidationFieldReason(t, err, "name", ledger.ReasonProjectNameDuplicate)

	// Same name allowed in Account B.
	if _, err := f.svc.CreateProject(ctx, f.accountB, ledger.ProjectInput{Name: "kitchen"}); err != nil {
		t.Fatalf("same name in account B: %v", err)
	}

	// UpdateProject allows renaming to own name with different capitals, rejects collision with another project.
	if res, err := f.svc.UpdateProject(ctx, f.accountA, kitchen.ID, ledger.ProjectInput{Name: "KITCHEN"}); err != nil || res.Name != "KITCHEN" {
		t.Fatalf("own capitals update = (%+v, %v)", res, err)
	}
	_, err = f.svc.UpdateProject(ctx, f.accountA, kitchen.ID, ledger.ProjectInput{Name: "café"})
	wantValidationFieldReason(t, err, "name", ledger.ReasonProjectNameDuplicate)
}

func TestProjectDatesAndBudgetValidation(t *testing.T) {
	f := newFixture(t, nil)
	ctx := context.Background()

	// Start after end rejected (PJ-2).
	_, err := f.svc.CreateProject(ctx, f.accountA, ledger.ProjectInput{
		Name:  "Bad Dates",
		Start: "2026-06-02",
		End:   "2026-06-01",
	})
	wantValidationFieldReason(t, err, "end", ledger.ReasonProjectDatesOrder)

	// Invalid calendar dates rejected.
	_, err = f.svc.CreateProject(ctx, f.accountA, ledger.ProjectInput{
		Name:  "Bad Start",
		Start: "2026-02-29",
	})
	wantValidationFieldReason(t, err, "start", ledger.ReasonDateInvalid)

	_, err = f.svc.CreateProject(ctx, f.accountA, ledger.ProjectInput{
		Name: "Bad End",
		End:  "not-a-date",
	})
	wantValidationFieldReason(t, err, "end", ledger.ReasonDateInvalid)

	// UpdateProject also enforces start <= end.
	p, err := f.svc.CreateProject(ctx, f.accountA, ledger.ProjectInput{
		Name:  "Wedding",
		Start: "2026-05-01",
		End:   "2026-05-10",
	})
	if err != nil {
		t.Fatal(err)
	}
	_, err = f.svc.UpdateProject(ctx, f.accountA, p.ID, ledger.ProjectInput{
		Name:  "Wedding",
		Start: "2026-05-11",
		End:   "2026-05-10",
	})
	wantValidationFieldReason(t, err, "end", ledger.ReasonProjectDatesOrder)

	// Informational dates (PJ-2): entries outside project dates are still allowed.
	before := mustCreate(t, f, f.accountA, f.userA, ledger.Input{
		Amount: "100", CategoryID: f.foodCatA, OccurredOn: "2026-04-01", ProjectID: p.ID,
	})
	after := mustCreate(t, f, f.accountA, f.userA, ledger.Input{
		Amount: "200", CategoryID: f.foodCatA, OccurredOn: "2026-07-01", ProjectID: p.ID,
	})
	if before.ProjectID != p.ID || after.ProjectID != p.ID {
		t.Fatalf("entries outside project dates = (%+v, %+v)", before, after)
	}

	// Budget validation (PJ-3): > 0, <= MaxMinor, valid rupee format.
	for _, tc := range []struct {
		budget     string
		wantReason money.Reason
	}{
		{"0", money.ReasonZero},
		{"0.00", money.ReasonZero},
		{"-1", money.ReasonNegative},
		{"-500.00", money.ReasonNegative},
		{"12.345", money.ReasonTooPrecise},
		{"abc", money.ReasonInvalidChar},
		{"1000000000", money.ReasonTooLarge}, // 10^11 paise > money.MaxMinor (99,999,999,999)
	} {
		_, err := f.svc.CreateProject(ctx, f.accountA, ledger.ProjectInput{
			Name:   "Budget Test",
			Budget: tc.budget,
		})
		var ve *ledger.ValidationError
		if !errors.As(err, &ve) {
			t.Fatalf("budget %q: err = %T (%v), want *ValidationError", tc.budget, err, err)
		}
		fe, ok := ve.HasField("budget")
		if !ok || fe.Reason != ledger.ReasonProjectBudgetInvalid || fe.MoneyReason != tc.wantReason {
			t.Errorf("budget %q: field error = (%+v, %v), want (%s, %s)",
				tc.budget, fe, ok, ledger.ReasonProjectBudgetInvalid, tc.wantReason)
		}
	}

	// MaxMinor itself is accepted.
	maxProj, err := f.svc.CreateProject(ctx, f.accountA, ledger.ProjectInput{
		Name:   "Max Budget",
		Budget: "999999999.99",
	})
	if err != nil || maxProj.BudgetMinor != money.MaxMinor {
		t.Fatalf("max budget = (%+v, %v), want %d", maxProj, err, money.MaxMinor)
	}
}

func TestProjectAccountIsolation(t *testing.T) {
	f := newFixture(t, nil)
	ctx := context.Background()

	projA, err := f.svc.CreateProject(ctx, f.accountA, ledger.ProjectInput{
		Name:   "Alpha",
		Budget: "5000",
	})
	if err != nil {
		t.Fatal(err)
	}
	projB, err := f.svc.CreateProject(ctx, f.accountB, ledger.ProjectInput{
		Name:   "Beta",
		Budget: "3000",
	})
	if err != nil {
		t.Fatal(err)
	}

	// Every read and write on foreign or empty/missing project ID returns ErrNotFound.
	for _, badID := range []string{projB.ID, "", "   ", "nonexistent123"} {
		if _, err := f.svc.GetProject(ctx, f.accountA, badID); !errors.Is(err, ledger.ErrNotFound) {
			t.Errorf("GetProject(%q) err = %v, want ErrNotFound", badID, err)
		}
		if _, err := f.svc.UpdateProject(ctx, f.accountA, badID, ledger.ProjectInput{Name: "Hijack"}); !errors.Is(err, ledger.ErrNotFound) {
			t.Errorf("UpdateProject(%q) err = %v, want ErrNotFound", badID, err)
		}
		if _, err := f.svc.CloseProject(ctx, f.accountA, badID); !errors.Is(err, ledger.ErrNotFound) {
			t.Errorf("CloseProject(%q) err = %v, want ErrNotFound", badID, err)
		}
		if _, err := f.svc.ReopenProject(ctx, f.accountA, badID); !errors.Is(err, ledger.ErrNotFound) {
			t.Errorf("ReopenProject(%q) err = %v, want ErrNotFound", badID, err)
		}
		if _, err := f.svc.DeleteProject(ctx, f.accountA, badID); !errors.Is(err, ledger.ErrNotFound) {
			t.Errorf("DeleteProject(%q) err = %v, want ErrNotFound", badID, err)
		}
	}

	// ListProjects and ListOpenProjects only see own account.
	listB, err := f.svc.ListProjects(ctx, f.accountB)
	if err != nil || len(listB) != 1 || listB[0].ID != projB.ID {
		t.Fatalf("accountB ListProjects = (%+v, %v), want only projB", listB, err)
	}
	openB, err := f.svc.ListOpenProjects(ctx, f.accountB)
	if err != nil || len(openB) != 1 || openB[0].ID != projB.ID {
		t.Fatalf("accountB ListOpenProjects = (%+v, %v), want only projB", openB, err)
	}

	// Account B's project wasn't modified by failed Account A calls.
	gotB, err := f.svc.GetProject(ctx, f.accountB, projB.ID)
	if err != nil || gotB.Name != "Beta" || gotB.Status != ledger.ProjectStatusOpen {
		t.Fatalf("projB mutated = (%+v, %v)", gotB, err)
	}

	// Entry Create and Update reject a foreign project ID (PJ-6, PJ-7).
	_, err = f.svc.Create(ctx, f.accountA, f.userA, ledger.Input{
		Amount: "100", CategoryID: f.foodCatA, OccurredOn: "2026-12-05", ProjectID: projB.ID,
	})
	wantValidationFieldReason(t, err, "project", ledger.ReasonProjectInvalid)

	entryA := mustCreate(t, f, f.accountA, f.userA, ledger.Input{
		Amount: "100", CategoryID: f.foodCatA, OccurredOn: "2026-12-05", ProjectID: projA.ID,
	})
	_, err = f.svc.Update(ctx, f.accountA, entryA.ID, ledger.Input{
		Amount: "100", CategoryID: f.foodCatA, OccurredOn: "2026-12-05", ProjectID: projB.ID,
	})
	wantValidationFieldReason(t, err, "project", ledger.ReasonProjectInvalid)

	// Foreign project filter yields 0 entries.
	res, err := f.svc.List(ctx, f.accountA, ledger.ListFilter{Month: "2026-12", ProjectID: projB.ID}, "", 25)
	if err != nil || len(res.Entries) != 0 || res.TotalMinor != 0 || res.Count != 0 {
		t.Fatalf("List with foreign project = (%+v, %v), want empty", res, err)
	}
}

func TestProjectClosedAssignmentRule(t *testing.T) {
	f := newFixture(t, nil)
	ctx := context.Background()

	proj, err := f.svc.CreateProject(ctx, f.accountA, ledger.ProjectInput{Name: "Trip"})
	if err != nil {
		t.Fatal(err)
	}
	otherProj, err := f.svc.CreateProject(ctx, f.accountA, ledger.ProjectInput{Name: "Other Proj"})
	if err != nil {
		t.Fatal(err)
	}

	// Link entry while open.
	linked := mustCreate(t, f, f.accountA, f.userA, ledger.Input{
		Amount: "500", CategoryID: f.foodCatA, OccurredOn: "2026-12-05", Note: "hotel", ProjectID: proj.ID,
	})
	unlinked := mustCreate(t, f, f.accountA, f.userA, ledger.Input{
		Amount: "100", CategoryID: f.foodCatA, OccurredOn: "2026-12-05", Note: "coffee",
	})
	onOther := mustCreate(t, f, f.accountA, f.userA, ledger.Input{
		Amount: "200", CategoryID: f.foodCatA, OccurredOn: "2026-12-05", Note: "other", ProjectID: otherProj.ID,
	})

	// Close proj.
	if _, err := f.svc.CloseProject(ctx, f.accountA, proj.ID); err != nil {
		t.Fatal(err)
	}

	// 1. New entry cannot assign closed project.
	_, err = f.svc.Create(ctx, f.accountA, f.userA, ledger.Input{
		Amount: "300", CategoryID: f.foodCatA, OccurredOn: "2026-12-06", ProjectID: proj.ID,
	})
	wantValidationFieldReason(t, err, "project", ledger.ReasonProjectClosed)

	// 2. Existing entry without project or on another project cannot newly assign closed project.
	_, err = f.svc.Update(ctx, f.accountA, unlinked.ID, ledger.Input{
		Amount: "100", CategoryID: f.foodCatA, OccurredOn: "2026-12-05", ProjectID: proj.ID,
	})
	wantValidationFieldReason(t, err, "project", ledger.ReasonProjectClosed)

	_, err = f.svc.Update(ctx, f.accountA, onOther.ID, ledger.Input{
		Amount: "200", CategoryID: f.foodCatA, OccurredOn: "2026-12-05", ProjectID: proj.ID,
	})
	wantValidationFieldReason(t, err, "project", ledger.ReasonProjectClosed)

	// 3. Existing entry that already references closed project keeps it unchanged when edited (PJ-8).
	edited, err := f.svc.Update(ctx, f.accountA, linked.ID, ledger.Input{
		Amount: "550", CategoryID: f.foodCatA, OccurredOn: "2026-12-05", Note: "hotel + tax", ProjectID: proj.ID,
	})
	if err != nil {
		t.Fatalf("Update keeping closed project failed: %v", err)
	}
	if edited.ProjectID != proj.ID || edited.ProjectName != "Trip" || edited.AmountMinor != 55000 {
		t.Fatalf("edited entry = %+v, want project=%s kept", edited, proj.ID)
	}

	// Clearing the project on that entry succeeds, and re-assigning the closed project is then rejected.
	cleared, err := f.svc.Update(ctx, f.accountA, linked.ID, ledger.Input{
		Amount: "550", CategoryID: f.foodCatA, OccurredOn: "2026-12-05", Note: "cleared", ProjectID: "",
	})
	if err != nil || cleared.ProjectID != "" {
		t.Fatalf("clear project = (%+v, %v)", cleared, err)
	}
	_, err = f.svc.Update(ctx, f.accountA, linked.ID, ledger.Input{
		Amount: "550", CategoryID: f.foodCatA, OccurredOn: "2026-12-05", ProjectID: proj.ID,
	})
	wantValidationFieldReason(t, err, "project", ledger.ReasonProjectClosed)

	// 4. After ReopenProject, it can be assigned again.
	if _, err := f.svc.ReopenProject(ctx, f.accountA, proj.ID); err != nil {
		t.Fatal(err)
	}
	reassigned, err := f.svc.Update(ctx, f.accountA, linked.ID, ledger.Input{
		Amount: "550", CategoryID: f.foodCatA, OccurredOn: "2026-12-05", ProjectID: proj.ID,
	})
	if err != nil || reassigned.ProjectID != proj.ID {
		t.Fatalf("reassign after reopen = (%+v, %v)", reassigned, err)
	}
}

func TestProjectDeleteRefusalAndCloseFallback(t *testing.T) {
	f := newFixture(t, nil)
	ctx := context.Background()

	// 1. Unused project can be deleted.
	unused, err := f.svc.CreateProject(ctx, f.accountA, ledger.ProjectInput{Name: "Unused"})
	if err != nil {
		t.Fatal(err)
	}
	del, err := f.svc.DeleteProject(ctx, f.accountA, unused.ID)
	if err != nil || del.ID != unused.ID {
		t.Fatalf("DeleteProject unused = (%+v, %v)", del, err)
	}
	if _, err := f.svc.GetProject(ctx, f.accountA, unused.ID); !errors.Is(err, ledger.ErrNotFound) {
		t.Fatalf("GetProject after delete = %v, want ErrNotFound", err)
	}

	// 2. Used by an active entry -> refused with ErrProjectInUse, Close works.
	withEntry, err := f.svc.CreateProject(ctx, f.accountA, ledger.ProjectInput{Name: "Active Entry Proj"})
	if err != nil {
		t.Fatal(err)
	}
	e := mustCreate(t, f, f.accountA, f.userA, ledger.Input{
		Amount: "100", CategoryID: f.foodCatA, OccurredOn: "2026-12-05", ProjectID: withEntry.ID,
	})
	if _, err := f.svc.DeleteProject(ctx, f.accountA, withEntry.ID); !errors.Is(err, ledger.ErrProjectInUse) {
		t.Fatalf("DeleteProject with active entry = %v, want ErrProjectInUse", err)
	}
	if closed, err := f.svc.CloseProject(ctx, f.accountA, withEntry.ID); err != nil || closed.Status != ledger.ProjectStatusClosed {
		t.Fatalf("CloseProject with active entry = (%+v, %v)", closed, err)
	}

	// 3. Soft-deleted (trashed) entry STILL blocks DeleteProject (PJ-5), Close still works.
	if _, err := f.svc.SoftDelete(ctx, f.accountA, e.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := f.svc.DeleteProject(ctx, f.accountA, withEntry.ID); !errors.Is(err, ledger.ErrProjectInUse) {
		t.Fatalf("DeleteProject with trashed entry = %v, want ErrProjectInUse", err)
	}
	// Restore, clear project, then delete succeeds.
	if _, err := f.svc.Restore(ctx, f.accountA, e.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := f.svc.Update(ctx, f.accountA, e.ID, ledger.Input{
		Amount: "100", CategoryID: f.foodCatA, OccurredOn: "2026-12-05", ProjectID: "",
	}); err != nil {
		t.Fatal(err)
	}
	if _, err := f.svc.DeleteProject(ctx, f.accountA, withEntry.ID); err != nil {
		t.Fatalf("DeleteProject after clearing entry project = %v", err)
	}

	// 4. Used by a recurring bill -> refused with ErrProjectInUse, Close works.
	withBill, err := f.svc.CreateProject(ctx, f.accountA, ledger.ProjectInput{Name: "Bill Proj"})
	if err != nil {
		t.Fatal(err)
	}
	billsCol, _ := f.app.FindCollectionByNameOrId("recurring_bills")
	billRec := core.NewRecord(billsCol)
	billRec.Set("account", f.accountA)
	billRec.Set("name", "Contractor")
	billRec.Set("amount_minor", 50000)
	billRec.Set("category", f.foodCatA)
	billRec.Set("cycle", "monthly")
	billRec.Set("due_date", "2026-12-15 00:00:00.000Z")
	billRec.Set("anchor_day", 15)
	billRec.Set("active", true)
	billRec.Set("project", withBill.ID)
	if err := f.app.Save(billRec); err != nil {
		t.Fatalf("save bill: %v", err)
	}

	if _, err := f.svc.DeleteProject(ctx, f.accountA, withBill.ID); !errors.Is(err, ledger.ErrProjectInUse) {
		t.Fatalf("DeleteProject with bill = %v, want ErrProjectInUse", err)
	}
	if closed, err := f.svc.CloseProject(ctx, f.accountA, withBill.ID); err != nil || closed.Status != ledger.ProjectStatusClosed {
		t.Fatalf("CloseProject with bill = (%+v, %v)", closed, err)
	}

	// Even a soft-deleted bill blocks DeleteProject until unlinked.
	billRec.Set("deleted_at", "2026-12-10 00:00:00.000Z")
	if err := f.app.Save(billRec); err != nil {
		t.Fatal(err)
	}
	if _, err := f.svc.DeleteProject(ctx, f.accountA, withBill.ID); !errors.Is(err, ledger.ErrProjectInUse) {
		t.Fatalf("DeleteProject with trashed bill = %v, want ErrProjectInUse", err)
	}
	billRec.Set("project", "")
	if err := f.app.Save(billRec); err != nil {
		t.Fatal(err)
	}
	if _, err := f.svc.DeleteProject(ctx, f.accountA, withBill.ID); err != nil {
		t.Fatalf("DeleteProject after unlinking bill = %v", err)
	}
}

func TestProjectSpentTotalsExcludeTrashedEntries(t *testing.T) {
	f := newFixture(t, nil)
	ctx := context.Background()

	p1, err := f.svc.CreateProject(ctx, f.accountA, ledger.ProjectInput{Name: "Reno"})
	if err != nil {
		t.Fatal(err)
	}
	p2, err := f.svc.CreateProject(ctx, f.accountA, ledger.ProjectInput{Name: "Laptop"})
	if err != nil {
		t.Fatal(err)
	}
	pOther, err := f.svc.CreateProject(ctx, f.accountB, ledger.ProjectInput{Name: "Reno"})
	if err != nil {
		t.Fatal(err)
	}

	e1 := mustCreate(t, f, f.accountA, f.userA, ledger.Input{
		Amount: "1200.50", CategoryID: f.foodCatA, OccurredOn: "2026-12-01", ProjectID: p1.ID,
	})
	e2 := mustCreate(t, f, f.accountA, f.userA, ledger.Input{
		Amount: "300", CategoryID: f.foodCatA, OccurredOn: "2026-12-02", ProjectID: p1.ID,
	})
	// Unrelated entries (other project, no project, other account).
	_ = mustCreate(t, f, f.accountA, f.userA, ledger.Input{
		Amount: "5000", CategoryID: f.foodCatA, OccurredOn: "2026-12-02", ProjectID: p2.ID,
	})
	_ = mustCreate(t, f, f.accountA, f.userA, ledger.Input{
		Amount: "999", CategoryID: f.foodCatA, OccurredOn: "2026-12-02",
	})
	_ = mustCreate(t, f, f.accountB, f.userB, ledger.Input{
		Amount: "777", CategoryID: f.catB, OccurredOn: "2026-12-02", ProjectID: pOther.ID,
	})

	// Initial totals: p1 = 150050 (2 entries), p2 = 500000 (1 entry).
	gotP1, err := f.svc.GetProject(ctx, f.accountA, p1.ID)
	if err != nil {
		t.Fatal(err)
	}
	if gotP1.SpentMinor != 150050 || gotP1.EntryCount != 2 {
		t.Fatalf("initial GetProject p1 = %+v, want spent=150050 count=2", gotP1)
	}

	// SoftDelete e2 -> spent drops to 120050 (1 entry), Trash still keeps ProjectID & ProjectName (PJ-10).
	if _, err := f.svc.SoftDelete(ctx, f.accountA, e2.ID); err != nil {
		t.Fatal(err)
	}
	afterTrash, err := f.svc.GetProject(ctx, f.accountA, p1.ID)
	if err != nil {
		t.Fatal(err)
	}
	if afterTrash.SpentMinor != 120050 || afterTrash.EntryCount != 1 {
		t.Fatalf("after trash GetProject p1 = %+v, want spent=120050 count=1", afterTrash)
	}

	all, err := f.svc.ListProjects(ctx, f.accountA)
	if err != nil {
		t.Fatal(err)
	}
	byID := map[string]ledger.ProjectSummary{}
	for _, s := range all {
		byID[s.ID] = s
	}
	if byID[p1.ID].SpentMinor != 120050 || byID[p1.ID].EntryCount != 1 {
		t.Errorf("ListProjects p1 after trash = %+v", byID[p1.ID])
	}
	if byID[p2.ID].SpentMinor != 500000 || byID[p2.ID].EntryCount != 1 {
		t.Errorf("ListProjects p2 = %+v", byID[p2.ID])
	}

	trash, err := f.svc.Trash(ctx, f.accountA, "", 25)
	if err != nil || len(trash.Entries) != 1 || trash.Entries[0].ID != e2.ID ||
		trash.Entries[0].ProjectID != p1.ID || trash.Entries[0].ProjectName != "Reno" {
		t.Fatalf("Trash = (%+v, %v), want e2 keeping project Reno", trash, err)
	}

	// Restore e2 -> spent returns to 150050 (2 entries) and keeps project.
	restored, err := f.svc.Restore(ctx, f.accountA, e2.ID)
	if err != nil || restored.ProjectID != p1.ID || restored.ProjectName != "Reno" {
		t.Fatalf("Restore = (%+v, %v)", restored, err)
	}
	afterRestore, err := f.svc.GetProject(ctx, f.accountA, p1.ID)
	if err != nil || afterRestore.SpentMinor != 150050 || afterRestore.EntryCount != 2 {
		t.Fatalf("after restore GetProject = (%+v, %v), want spent=150050 count=2", afterRestore, err)
	}

	// Verify Get and Recent return ProjectID and ProjectName too.
	gotE1, err := f.svc.Get(ctx, f.accountA, e1.ID)
	if err != nil || gotE1.ProjectID != p1.ID || gotE1.ProjectName != "Reno" {
		t.Fatalf("Get e1 = (%+v, %v)", gotE1, err)
	}
	recent, err := f.svc.Recent(ctx, f.accountA, 10)
	if err != nil {
		t.Fatal(err)
	}
	for _, r := range recent {
		if r.ID == e1.ID && (r.ProjectID != p1.ID || r.ProjectName != "Reno") {
			t.Errorf("Recent e1 = %+v, want project Reno", r)
		}
	}
}

func TestListFilterProjectAndNoProjectWithPaging(t *testing.T) {
	f := newFixture(t, nil)
	ctx := context.Background()

	projA, err := f.svc.CreateProject(ctx, f.accountA, ledger.ProjectInput{Name: "Project A"})
	if err != nil {
		t.Fatal(err)
	}
	projClosed, err := f.svc.CreateProject(ctx, f.accountA, ledger.ProjectInput{Name: "Project Closed"})
	if err != nil {
		t.Fatal(err)
	}
	projB, err := f.svc.CreateProject(ctx, f.accountB, ledger.ProjectInput{Name: "Project B"})
	if err != nil {
		t.Fatal(err)
	}

	// Seed 5 entries in projA across pages, 1 trashed in projA, 1 in projClosed, 2 with no project, 1 in accountB.
	for i := 1; i <= 5; i++ {
		mustCreate(t, f, f.accountA, f.userA, ledger.Input{
			Amount:     fmt.Sprintf("%d", i*100),
			CategoryID: f.foodCatA,
			OccurredOn: fmt.Sprintf("2026-12-%02d", i),
			Note:       fmt.Sprintf("projA-%d", i),
			ProjectID:  projA.ID,
			Tags:       []string{"reno"},
		})
	}
	trashed := mustCreate(t, f, f.accountA, f.userA, ledger.Input{
		Amount: "999", CategoryID: f.foodCatA, OccurredOn: "2026-12-06", Note: "projA-trashed", ProjectID: projA.ID,
	})
	if _, err := f.svc.SoftDelete(ctx, f.accountA, trashed.ID); err != nil {
		t.Fatal(err)
	}

	closedEntry := mustCreate(t, f, f.accountA, f.userA, ledger.Input{
		Amount: "250", CategoryID: f.otherCatA, OccurredOn: "2026-12-07", Note: "closed-entry", ProjectID: projClosed.ID,
	})
	if _, err := f.svc.CloseProject(ctx, f.accountA, projClosed.ID); err != nil {
		t.Fatal(err)
	}

	noProj1 := mustCreate(t, f, f.accountA, f.userA, ledger.Input{
		Amount: "40", CategoryID: f.foodCatA, OccurredOn: "2026-12-08", Note: "plain-1",
	})
	noProj2 := mustCreate(t, f, f.accountA, f.userA, ledger.Input{
		Amount: "60", CategoryID: f.otherCatA, OccurredOn: "2026-12-09", Note: "plain-2",
	})
	_ = mustCreate(t, f, f.accountB, f.userB, ledger.Input{
		Amount: "500", CategoryID: f.catB, OccurredOn: "2026-12-05", Note: "acct-b", ProjectID: projB.ID,
	})

	// 1. All (empty ProjectID): 8 active entries (5 projA + 1 closed + 2 none).
	allRes, err := f.svc.List(ctx, f.accountA, ledger.ListFilter{Month: "2026-12"}, "", 25)
	if err != nil {
		t.Fatal(err)
	}
	if allRes.Count != 8 || len(allRes.Entries) != 8 {
		t.Fatalf("All filter = count:%d len:%d, want 8", allRes.Count, len(allRes.Entries))
	}

	// 2. Single project with keyset paging (limit=2): 5 entries, total 150000 paise.
	var paged []ledger.Entry
	cursor := ""
	for page := 0; ; page++ {
		res, err := f.svc.List(ctx, f.accountA, ledger.ListFilter{
			From: "2026-12-01", To: "2026-12-31", ProjectID: projA.ID,
		}, cursor, 2)
		if err != nil {
			t.Fatalf("page %d: %v", page, err)
		}
		if res.TotalMinor != 150000 || res.Count != 5 {
			t.Fatalf("page %d totals = (minor:%d, count:%d), want (150000, 5)", page, res.TotalMinor, res.Count)
		}
		paged = append(paged, res.Entries...)
		if res.NextCursor == "" {
			break
		}
		cursor = res.NextCursor
	}
	if len(paged) != 5 {
		t.Fatalf("paged len = %d, want 5", len(paged))
	}
	for _, e := range paged {
		if e.ProjectID != projA.ID || e.ProjectName != "Project A" {
			t.Errorf("paged entry %+v missing Project A", e)
		}
	}

	// 3. Closed project still filters properly (PJ-4).
	closedRes, err := f.svc.List(ctx, f.accountA, ledger.ListFilter{
		Month: "2026-12", ProjectID: projClosed.ID,
	}, "", 25)
	if err != nil || closedRes.Count != 1 || closedRes.TotalMinor != 25000 || closedRes.Entries[0].ID != closedEntry.ID {
		t.Fatalf("closed project filter = (%+v, %v)", closedRes, err)
	}

	// 4. "No project" filter (ProjectFilterNone).
	noneRes, err := f.svc.List(ctx, f.accountA, ledger.ListFilter{
		Month: "2026-12", ProjectID: ledger.ProjectFilterNone,
	}, "", 25)
	if err != nil {
		t.Fatal(err)
	}
	if noneRes.Count != 2 || noneRes.TotalMinor != 10000 || len(noneRes.Entries) != 2 {
		t.Fatalf("no-project filter = (%+v), want 2 entries totaling 10000", noneRes)
	}
	if noneRes.Entries[0].ID != noProj2.ID || noneRes.Entries[1].ID != noProj1.ID {
		t.Errorf("no-project entries = [%s, %s], want [%s, %s]",
			noneRes.Entries[0].ID, noneRes.Entries[1].ID, noProj2.ID, noProj1.ID)
	}

	// 5. Combined with CategoryID and Query.
	combRes, err := f.svc.List(ctx, f.accountA, ledger.ListFilter{
		Month:      "2026-12",
		ProjectID:  ledger.ProjectFilterNone,
		CategoryID: f.otherCatA,
		Query:      "plain",
	}, "", 25)
	if err != nil || combRes.Count != 1 || combRes.Entries[0].ID != noProj2.ID {
		t.Fatalf("combined no-project filter = (%+v, %v), want noProj2", combRes, err)
	}

	// Confirm foreign project filter returns empty even with DB check.
	var foreignCount int
	if err := f.app.DB().NewQuery("SELECT COUNT(*) FROM ledger_entries WHERE account = {:a} AND project != ''").
		Bind(dbx.Params{"a": f.accountA}).Row(&foreignCount); err != nil || foreignCount == 0 {
		t.Fatalf("expected project-linked entries in accountA, got %d (%v)", foreignCount, err)
	}
	foreignRes, err := f.svc.List(ctx, f.accountA, ledger.ListFilter{
		Month: "2026-12", ProjectID: projB.ID,
	}, "", 25)
	if err != nil || foreignRes.Count != 0 || foreignRes.TotalMinor != 0 {
		t.Fatalf("foreign project filter = (%+v, %v), want 0", foreignRes, err)
	}
}

func TestProjectDetailCategoriesMathOrderingAndIsolation(t *testing.T) {
	f := newFixture(t, nil)
	ctx := context.Background()

	projA, err := f.svc.CreateProject(ctx, f.accountA, ledger.ProjectInput{
		Name:   "Kitchen Upgrade",
		Start:  "2026-10-01",
		End:    "2026-12-31",
		Budget: "5000",
	})
	if err != nil {
		t.Fatal(err)
	}
	otherProj, err := f.svc.CreateProject(ctx, f.accountA, ledger.ProjectInput{Name: "Other Effort"})
	if err != nil {
		t.Fatal(err)
	}
	projB, err := f.svc.CreateProject(ctx, f.accountB, ledger.ProjectInput{Name: "Foreign Effort"})
	if err != nil {
		t.Fatal(err)
	}

	// Empty project returns zero counts, no categories, no entries, empty LatestEntryOn.
	emptyDetail, err := f.svc.ProjectDetail(ctx, f.accountA, projA.ID, 10)
	if err != nil {
		t.Fatalf("ProjectDetail empty: %v", err)
	}
	if emptyDetail.Project.ID != projA.ID || emptyDetail.Project.SpentMinor != 0 || emptyDetail.Project.EntryCount != 0 ||
		len(emptyDetail.Categories) != 0 || len(emptyDetail.LatestEntries) != 0 || emptyDetail.LatestEntryOn != "" {
		t.Fatalf("unexpected empty ProjectDetail: %+v", emptyDetail)
	}

	// Account isolation and missing ID return ErrNotFound.
	if _, err := f.svc.ProjectDetail(ctx, f.accountB, projA.ID, 10); !errors.Is(err, ledger.ErrNotFound) {
		t.Errorf("accountB ProjectDetail err = %v, want ErrNotFound", err)
	}
	if _, err := f.svc.ProjectDetail(ctx, f.accountA, projB.ID, 10); !errors.Is(err, ledger.ErrNotFound) {
		t.Errorf("foreign project ProjectDetail err = %v, want ErrNotFound", err)
	}
	if _, err := f.svc.ProjectDetail(ctx, f.accountA, "doesnotexist", 10); !errors.Is(err, ledger.ErrNotFound) {
		t.Errorf("missing project ProjectDetail err = %v, want ErrNotFound", err)
	}

	catHardware, err := f.svc.CreateCategory(ctx, f.accountA, "Hardware")
	if err != nil {
		t.Fatal(err)
	}
	catLighting, err := f.svc.CreateCategory(ctx, f.accountA, "Lighting")
	if err != nil {
		t.Fatal(err)
	}
	catZero, err := f.svc.CreateCategory(ctx, f.accountA, "Zero Unused")
	if err != nil {
		t.Fatal(err)
	}

	// Active entries for projA:
	// - Food & Dining: 2000 (1000 + 1000) -> 67% of 3000 (round_half_up(2000*100/3000) = 67)
	// - Hardware:       500                -> 17% of 3000 (round_half_up(500*100/3000)  = 17)
	// - Lighting:       500                -> 17% of 3000 (ties with Hardware, ordered H < L)
	// Total = 3000 (300000 paise), 4 active entries.
	if _, err := f.svc.Create(ctx, f.accountA, f.userA, ledger.Input{
		Amount: "1000", CategoryID: f.foodCatA, OccurredOn: "2026-10-05", Note: "f1", ProjectID: projA.ID,
	}); err != nil {
		t.Fatal(err)
	}
	if _, err := f.svc.Create(ctx, f.accountA, f.userA, ledger.Input{
		Amount: "1000", CategoryID: f.foodCatA, OccurredOn: "2026-11-12", Note: "f2", ProjectID: projA.ID, Tags: []string{"kitchen"},
	}); err != nil {
		t.Fatal(err)
	}
	if _, err := f.svc.Create(ctx, f.accountA, f.userA, ledger.Input{
		Amount: "500", CategoryID: catLighting.ID, OccurredOn: "2026-12-01", Note: "l1", ProjectID: projA.ID,
	}); err != nil {
		t.Fatal(err)
	}
	if _, err := f.svc.Create(ctx, f.accountA, f.userA, ledger.Input{
		Amount: "500", CategoryID: catHardware.ID, OccurredOn: "2026-12-10", Note: "h1", ProjectID: projA.ID,
	}); err != nil {
		t.Fatal(err)
	}

	// Noise that must be excluded: trashed entry in projA (under catZero), other project, and accountB.
	trashed, err := f.svc.Create(ctx, f.accountA, f.userA, ledger.Input{
		Amount: "9000", CategoryID: catZero.ID, OccurredOn: "2026-12-15", Note: "trashed", ProjectID: projA.ID,
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f.svc.SoftDelete(ctx, f.accountA, trashed.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := f.svc.Create(ctx, f.accountA, f.userA, ledger.Input{
		Amount: "4000", CategoryID: catZero.ID, OccurredOn: "2026-12-09", Note: "other proj", ProjectID: otherProj.ID,
	}); err != nil {
		t.Fatal(err)
	}
	if _, err := f.svc.Create(ctx, f.accountB, f.userB, ledger.Input{
		Amount: "7000", CategoryID: f.catB, OccurredOn: "2026-12-09", Note: "foreign", ProjectID: projB.ID,
	}); err != nil {
		t.Fatal(err)
	}

	detail, err := f.svc.ProjectDetail(ctx, f.accountA, projA.ID, 3)
	if err != nil {
		t.Fatalf("ProjectDetail: %v", err)
	}
	if detail.Project.SpentMinor != 300000 || detail.Project.EntryCount != 4 {
		t.Fatalf("ProjectSummary = (%d, %d), want (300000, 4)", detail.Project.SpentMinor, detail.Project.EntryCount)
	}
	if detail.LatestEntryOn != "2026-12-10" {
		t.Errorf("LatestEntryOn = %q, want 2026-12-10 (trashed 2026-12-15 ignored)", detail.LatestEntryOn)
	}
	if len(detail.Categories) != 3 {
		t.Fatalf("len(Categories) = %d, want 3: %+v", len(detail.Categories), detail.Categories)
	}
	wantCats := []struct {
		id, name string
		minor    int64
		count    int
		pct      int
	}{
		{f.foodCatA, "Food & Dining", 200000, 2, 67},
		{catHardware.ID, "Hardware", 50000, 1, 17},
		{catLighting.ID, "Lighting", 50000, 1, 17},
	}
	for i, w := range wantCats {
		got := detail.Categories[i]
		if got.CategoryID != w.id || got.CategoryName != w.name || got.TotalMinor != w.minor || got.Count != w.count || got.Percent != w.pct {
			t.Errorf("category[%d] = %+v, want %+v", i, got, w)
		}
	}
	if len(detail.LatestEntries) != 3 {
		t.Fatalf("len(LatestEntries) = %d, want 3 (capped by latestLimit)", len(detail.LatestEntries))
	}
	if detail.LatestEntries[0].Note != "h1" || detail.LatestEntries[1].Note != "l1" || detail.LatestEntries[2].Note != "f2" {
		t.Errorf("LatestEntries order = [%s, %s, %s], want [h1, l1, f2]",
			detail.LatestEntries[0].Note, detail.LatestEntries[1].Note, detail.LatestEntries[2].Note)
	}
	if len(detail.LatestEntries[2].Tags) != 1 || detail.LatestEntries[2].Tags[0].Name != "kitchen" {
		t.Errorf("LatestEntries[2] tags = %+v, want [kitchen]", detail.LatestEntries[2].Tags)
	}
}
