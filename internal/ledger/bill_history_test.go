package ledger_test

import (
	"context"
	"errors"
	"fmt"
	"testing"
	"time"

	"github.com/pocketbase/pocketbase/core"
	"github.com/vteial/nidhi-seermai/internal/ledger"
)

func createTestBillRecord(t *testing.T, f fixture, accountID, catID, name string) string {
	t.Helper()
	col, err := f.app.FindCollectionByNameOrId("recurring_bills")
	if err != nil {
		t.Fatalf("find recurring_bills collection: %v", err)
	}
	rec := core.NewRecord(col)
	rec.Set("account", accountID)
	rec.Set("name", name)
	rec.Set("amount_minor", 100000)
	rec.Set("category", catID)
	rec.Set("cycle", "monthly")
	rec.Set("due_date", "2026-12-15 00:00:00.000Z")
	rec.Set("anchor_day", 15)
	rec.Set("active", true)
	if err := f.app.Save(rec); err != nil {
		t.Fatalf("save recurring bill %q: %v", name, err)
	}
	return rec.Id
}

func TestListByBillOrderingScopeAndAggregates(t *testing.T) {
	fixed := time.Date(2026, time.December, 10, 10, 0, 0, 0, time.UTC)
	f := newFixture(t, func() time.Time { return fixed })
	ctx := context.Background()

	billA1 := createTestBillRecord(t, f, f.accountA, f.foodCatA, "Rent")
	billA2 := createTestBillRecord(t, f, f.accountA, f.foodCatA, "Internet")
	billB := createTestBillRecord(t, f, f.accountB, f.catB, "Other Account Bill")

	// Three linked entries on billA1, two on the same day to check created/id tie-breaking.
	eOld, err := f.svc.Create(ctx, f.accountA, f.userA, ledger.Input{
		Amount: "100.50", CategoryID: f.foodCatA, OccurredOn: "2026-11-10", Note: "nov", BillID: billA1,
	})
	if err != nil {
		t.Fatal(err)
	}
	eTie1, err := f.svc.Create(ctx, f.accountA, f.userA, ledger.Input{
		Amount: "200.25", CategoryID: f.foodCatA, OccurredOn: "2026-12-05", Note: "tie-first", BillID: billA1,
	})
	if err != nil {
		t.Fatal(err)
	}
	// Ensure eTie2 gets a strictly newer created timestamp if created within the same ms,
	// or deterministic id/created order either way.
	time.Sleep(5 * time.Millisecond)
	eTie2, err := f.svc.Create(ctx, f.accountA, f.userA, ledger.Input{
		Amount: "300.75", CategoryID: f.foodCatA, OccurredOn: "2026-12-05", Note: "tie-second", BillID: billA1,
	})
	if err != nil {
		t.Fatal(err)
	}

	// Unlinked entry and another bill's entry in accountA must be excluded.
	if _, err := f.svc.Create(ctx, f.accountA, f.userA, ledger.Input{
		Amount: "999", CategoryID: f.foodCatA, OccurredOn: "2026-12-09", Note: "unlinked",
	}); err != nil {
		t.Fatal(err)
	}
	if _, err := f.svc.Create(ctx, f.accountA, f.userA, ledger.Input{
		Amount: "500", CategoryID: f.foodCatA, OccurredOn: "2026-12-09", Note: "other bill", BillID: billA2,
	}); err != nil {
		t.Fatal(err)
	}
	// Entry in accountB linked to billB must be excluded from accountA queries.
	if _, err := f.svc.Create(ctx, f.accountB, f.userB, ledger.Input{
		Amount: "700", CategoryID: f.catB, OccurredOn: "2026-12-09", Note: "account B", BillID: billB,
	}); err != nil {
		t.Fatal(err)
	}

	got, err := f.svc.ListByBill(ctx, f.accountA, billA1, "", 0)
	if err != nil {
		t.Fatalf("ListByBill failed: %v", err)
	}
	if got.Count != 3 {
		t.Errorf("Count = %d, want 3", got.Count)
	}
	wantTotal := int64(10050 + 20025 + 30075)
	if got.TotalMinor != wantTotal {
		t.Errorf("TotalMinor = %d, want %d", got.TotalMinor, wantTotal)
	}
	if got.LastOccurredOn != "2026-12-05" {
		t.Errorf("LastOccurredOn = %q, want %q", got.LastOccurredOn, "2026-12-05")
	}
	if got.NextCursor != "" {
		t.Errorf("NextCursor = %q, want empty", got.NextCursor)
	}
	if len(got.Entries) != 3 {
		t.Fatalf("len(Entries) = %d, want 3", len(got.Entries))
	}
	if got.Entries[0].ID != eTie2.ID || got.Entries[1].ID != eTie1.ID || got.Entries[2].ID != eOld.ID {
		t.Errorf("order = [%s, %s, %s], want [%s, %s, %s]",
			got.Entries[0].ID, got.Entries[1].ID, got.Entries[2].ID,
			eTie2.ID, eTie1.ID, eOld.ID)
	}

	// Cross-account scope: accountA asking for billB returns nothing.
	cross, err := f.svc.ListByBill(ctx, f.accountA, billB, "", 0)
	if err != nil {
		t.Fatalf("ListByBill cross-account failed: %v", err)
	}
	if cross.Count != 0 || cross.TotalMinor != 0 || cross.LastOccurredOn != "" || len(cross.Entries) != 0 {
		t.Errorf("cross-account query leaked data: %+v", cross)
	}

	// Empty billID must never return unlinked expenses.
	emptyBill, err := f.svc.ListByBill(ctx, f.accountA, "", "", 0)
	if err != nil {
		t.Fatalf("ListByBill empty bill failed: %v", err)
	}
	if emptyBill.Count != 0 || emptyBill.TotalMinor != 0 || len(emptyBill.Entries) != 0 {
		t.Errorf("empty billID returned unexpected rows: %+v", emptyBill)
	}
}

func TestListByBillPagingAndWholeSetAggregates(t *testing.T) {
	fixed := time.Date(2026, time.December, 20, 10, 0, 0, 0, time.UTC)
	f := newFixture(t, func() time.Time { return fixed })
	ctx := context.Background()

	billID := createTestBillRecord(t, f, f.accountA, f.foodCatA, "Paged Bill")

	var wantTotal int64
	wantIDs := make([]string, 0, 15)
	for day := 1; day <= 15; day++ {
		minor := int64(10000 + day*101)
		wantTotal += minor
		amt := fmt.Sprintf("%d.%02d", minor/100, minor%100)
		e, err := f.svc.Create(ctx, f.accountA, f.userA, ledger.Input{
			Amount:     amt,
			CategoryID: f.foodCatA,
			OccurredOn: fmt.Sprintf("2026-12-%02d", day),
			Note:       fmt.Sprintf("pay-%02d", day),
			BillID:     billID,
		})
		if err != nil {
			t.Fatal(err)
		}
		wantIDs = append(wantIDs, e.ID)
	}

	page1, err := f.svc.ListByBill(ctx, f.accountA, billID, "", 0)
	if err != nil {
		t.Fatalf("page 1 failed: %v", err)
	}
	if len(page1.Entries) != ledger.BillHistoryPageSize {
		t.Fatalf("len(page1.Entries) = %d, want %d", len(page1.Entries), ledger.BillHistoryPageSize)
	}
	if page1.NextCursor == "" {
		t.Fatal("expected non-empty NextCursor on page 1")
	}
	if page1.Count != 15 || page1.TotalMinor != wantTotal || page1.LastOccurredOn != "2026-12-15" {
		t.Errorf("page 1 aggregates = (count=%d, total=%d, last=%q), want (15, %d, %q)",
			page1.Count, page1.TotalMinor, page1.LastOccurredOn, wantTotal, "2026-12-15")
	}

	page2, err := f.svc.ListByBill(ctx, f.accountA, billID, page1.NextCursor, 0)
	if err != nil {
		t.Fatalf("page 2 failed: %v", err)
	}
	if len(page2.Entries) != 3 {
		t.Fatalf("len(page2.Entries) = %d, want 3", len(page2.Entries))
	}
	if page2.NextCursor != "" {
		t.Errorf("page 2 NextCursor = %q, want empty", page2.NextCursor)
	}
	if page2.Count != 15 || page2.TotalMinor != wantTotal || page2.LastOccurredOn != "2026-12-15" {
		t.Errorf("page 2 aggregates = (count=%d, total=%d, last=%q), want whole-set (15, %d, %q)",
			page2.Count, page2.TotalMinor, page2.LastOccurredOn, wantTotal, "2026-12-15")
	}

	seen := map[string]bool{}
	var gotIDs []string
	for _, e := range append(page1.Entries, page2.Entries...) {
		if seen[e.ID] {
			t.Fatalf("duplicate entry %s across pages", e.ID)
		}
		seen[e.ID] = true
		gotIDs = append(gotIDs, e.ID)
	}
	for i := range wantIDs {
		wantID := wantIDs[len(wantIDs)-1-i]
		if gotIDs[i] != wantID {
			t.Errorf("entry[%d] = %s, want %s", i, gotIDs[i], wantID)
		}
	}
}

func TestListByBillTrashRestoreAndInvalidCursor(t *testing.T) {
	fixed := time.Date(2026, time.December, 10, 10, 0, 0, 0, time.UTC)
	f := newFixture(t, func() time.Time { return fixed })
	ctx := context.Background()

	billID := createTestBillRecord(t, f, f.accountA, f.foodCatA, "Trashable")
	e1, err := f.svc.Create(ctx, f.accountA, f.userA, ledger.Input{
		Amount: "400", CategoryID: f.foodCatA, OccurredOn: "2026-12-01", BillID: billID,
	})
	if err != nil {
		t.Fatal(err)
	}
	e2, err := f.svc.Create(ctx, f.accountA, f.userA, ledger.Input{
		Amount: "650", CategoryID: f.foodCatA, OccurredOn: "2026-12-08", BillID: billID,
	})
	if err != nil {
		t.Fatal(err)
	}

	// Trashing the newest entry removes it from Entries, Count, TotalMinor, and LastOccurredOn.
	if _, err := f.svc.SoftDelete(ctx, f.accountA, e2.ID); err != nil {
		t.Fatal(err)
	}
	afterTrash, err := f.svc.ListByBill(ctx, f.accountA, billID, "", 0)
	if err != nil {
		t.Fatal(err)
	}
	if afterTrash.Count != 1 || afterTrash.TotalMinor != 40000 || afterTrash.LastOccurredOn != "2026-12-01" || len(afterTrash.Entries) != 1 || afterTrash.Entries[0].ID != e1.ID {
		t.Errorf("after trash = %+v", afterTrash)
	}

	// Restoring brings it back.
	if _, err := f.svc.Restore(ctx, f.accountA, e2.ID); err != nil {
		t.Fatal(err)
	}
	afterRestore, err := f.svc.ListByBill(ctx, f.accountA, billID, "", 0)
	if err != nil {
		t.Fatal(err)
	}
	if afterRestore.Count != 2 || afterRestore.TotalMinor != 105000 || afterRestore.LastOccurredOn != "2026-12-08" || len(afterRestore.Entries) != 2 {
		t.Errorf("after restore = %+v", afterRestore)
	}

	// Invalid cursor returns ErrCursorInvalid even if billID/entries are empty.
	for _, bad := range []string{"not-base64!!!", "e30"} {
		_, err := f.svc.ListByBill(ctx, f.accountA, billID, bad, 0)
		if !errors.Is(err, ledger.ErrCursorInvalid) {
			t.Errorf("cursor %q: err = %v, want ErrCursorInvalid", bad, err)
		}
	}
}
