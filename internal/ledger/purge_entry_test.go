package ledger_test

import (
	"context"
	"errors"
	"testing"

	"github.com/pocketbase/pocketbase/tools/filesystem"
	"github.com/vteial/nidhi-seermai/internal/ledger"
)

func TestPurgeEntryDeletesTrashedEntryReceiptAndTagLinks(t *testing.T) {
	f := newFixture(t, nil)
	ctx := context.Background()

	proj, err := f.svc.CreateProject(ctx, f.accountA, ledger.ProjectInput{Name: "Kitchen"})
	if err != nil {
		t.Fatalf("create project: %v", err)
	}
	billID := createTestBillRecord(t, f, f.accountA, f.foodCatA, "Rent")

	// Keep an active payment on the same bill so we verify bill history keeps active entries
	// and never lists the purged one.
	activeBillPay, err := f.svc.Create(ctx, f.accountA, f.userA, ledger.Input{
		Amount:     "1000",
		CategoryID: f.foodCatA,
		OccurredOn: "2026-11-15",
		Note:       "nov rent",
		BillID:     billID,
		PaidDue:    "2026-11-15",
	})
	if err != nil {
		t.Fatalf("create activeBillPay: %v", err)
	}

	// Create a trashed entry with receipt, tags, project, and bill relation.
	trashed, err := f.svc.Create(ctx, f.accountA, f.userA, ledger.Input{
		Amount:     "450.50",
		CategoryID: f.foodCatA,
		OccurredOn: "2026-12-05",
		Note:       "trashed with receipt",
		ProjectID:  proj.ID,
		Tags:       []string{"Groceries", "Urgent"},
		BillID:     billID,
		PaidDue:    "2026-12-15",
	})
	if err != nil {
		t.Fatalf("create trashed: %v", err)
	}

	rec, err := f.app.FindRecordById("ledger_entries", trashed.ID)
	if err != nil {
		t.Fatalf("find trashed record: %v", err)
	}
	pngFile, err := filesystem.NewFileFromBytes(minimalTestPNG(t), "receipt.png")
	if err != nil {
		t.Fatalf("NewFileFromBytes: %v", err)
	}
	rec.Set("receipt", pngFile)
	if err := f.app.Save(rec); err != nil {
		t.Fatalf("attach receipt: %v", err)
	}
	receiptName := rec.GetString("receipt")
	if receiptName == "" {
		t.Fatal("expected non-empty receipt filename")
	}
	receiptKey := rec.BaseFilesPath() + "/" + receiptName

	if _, err := f.svc.SoftDelete(ctx, f.accountA, trashed.ID); err != nil {
		t.Fatalf("SoftDelete: %v", err)
	}

	// Verify receipt exists before purge.
	fsys, err := f.app.NewFilesystem()
	if err != nil {
		t.Fatalf("NewFilesystem: %v", err)
	}
	existsBefore, err := fsys.Exists(receiptKey)
	_ = fsys.Close()
	if err != nil || !existsBefore {
		t.Fatalf("expected receipt %q before purge (exists=%v, err=%v)", receiptKey, existsBefore, err)
	}

	// Capture bill record state before purge.
	billBefore, err := f.app.FindRecordById("recurring_bills", billID)
	if err != nil {
		t.Fatalf("find bill before purge: %v", err)
	}

	purged, err := f.svc.PurgeEntry(ctx, f.accountA, trashed.ID)
	if err != nil {
		t.Fatalf("PurgeEntry: %v", err)
	}
	if purged.ID != trashed.ID || purged.AmountMinor != 45050 || purged.CategoryName != "Food & Dining" || purged.OccurredOn != "2026-12-05" {
		t.Errorf("PurgeEntry returned = %+v", purged)
	}

	// Record is gone from DB.
	if _, err := f.app.FindRecordById("ledger_entries", trashed.ID); err == nil {
		t.Errorf("ledger entry %s still exists after PurgeEntry", trashed.ID)
	}
	if _, err := f.svc.GetIncludingDeleted(ctx, f.accountA, trashed.ID); !errors.Is(err, ledger.ErrNotFound) {
		t.Errorf("GetIncludingDeleted after PurgeEntry = %v, want ErrNotFound", err)
	}

	// Receipt file is gone from storage.
	fsys2, err := f.app.NewFilesystem()
	if err != nil {
		t.Fatalf("NewFilesystem after purge: %v", err)
	}
	existsAfter, err := fsys2.Exists(receiptKey)
	_ = fsys2.Close()
	if err != nil {
		t.Fatalf("fsys2.Exists(%q): %v", receiptKey, err)
	}
	if existsAfter {
		t.Errorf("receipt %q still exists in storage after PurgeEntry", receiptKey)
	}

	// Tags themselves remain, while tag counts reflect zero active entries.
	tags, err := f.svc.ListTags(ctx, f.accountA)
	if err != nil {
		t.Fatalf("ListTags: %v", err)
	}
	if len(tags) != 2 {
		t.Errorf("len(ListTags) = %d, want 2 (tags remain)", len(tags))
	}
	for _, tg := range tags {
		if tg.Count != 0 {
			t.Errorf("tag %q Count = %d, want 0", tg.Name, tg.Count)
		}
	}

	// Project and category remain unchanged.
	if _, err := f.svc.GetProject(ctx, f.accountA, proj.ID); err != nil {
		t.Errorf("project missing after PurgeEntry: %v", err)
	}
	if _, err := f.app.FindRecordById("categories", f.foodCatA); err != nil {
		t.Errorf("category missing after PurgeEntry: %v", err)
	}

	// Bill record is unchanged and bill history lists only the active payment.
	billAfter, err := f.app.FindRecordById("recurring_bills", billID)
	if err != nil {
		t.Fatalf("find bill after purge: %v", err)
	}
	if billAfter.GetString("due_date") != billBefore.GetString("due_date") ||
		billAfter.GetString("name") != billBefore.GetString("name") ||
		billAfter.GetInt("amount_minor") != billBefore.GetInt("amount_minor") {
		t.Errorf("bill changed after PurgeEntry: before=%v after=%v", billBefore, billAfter)
	}
	hist, err := f.svc.ListByBill(ctx, f.accountA, billID, "", 10)
	if err != nil {
		t.Fatalf("ListByBill: %v", err)
	}
	if hist.Count != 1 || len(hist.Entries) != 1 || hist.Entries[0].ID != activeBillPay.ID {
		t.Errorf("bill history = %+v, want only active payment %s", hist, activeBillPay.ID)
	}

	// Second call on the same id returns ErrNotFound.
	if _, err := f.svc.PurgeEntry(ctx, f.accountA, trashed.ID); !errors.Is(err, ledger.ErrNotFound) {
		t.Errorf("second PurgeEntry err = %v, want ErrNotFound", err)
	}
}

func TestPurgeEntryRejectsOtherAccountNonTrashedAndUnknown(t *testing.T) {
	f := newFixture(t, nil)
	ctx := context.Background()

	// Active (non-trashed) entry in Account A.
	activeA, err := f.svc.Create(ctx, f.accountA, f.userA, ledger.Input{
		Amount:     "200",
		CategoryID: f.foodCatA,
		OccurredOn: "2026-12-05",
		Note:       "active entry",
	})
	if err != nil {
		t.Fatalf("create activeA: %v", err)
	}

	// Trashed entry in Account B.
	trashedB, err := f.svc.Create(ctx, f.accountB, f.userB, ledger.Input{
		Amount:     "300",
		CategoryID: f.catB,
		OccurredOn: "2026-12-05",
		Note:       "B trashed entry",
	})
	if err != nil {
		t.Fatalf("create trashedB: %v", err)
	}
	if _, err := f.svc.SoftDelete(ctx, f.accountB, trashedB.ID); err != nil {
		t.Fatalf("SoftDelete trashedB: %v", err)
	}

	// 1. Unknown id -> ErrNotFound.
	if _, err := f.svc.PurgeEntry(ctx, f.accountA, "nonexistent12345"); !errors.Is(err, ledger.ErrNotFound) {
		t.Errorf("unknown id err = %v, want ErrNotFound", err)
	}

	// 2. Entry not in trash -> ErrNotFound and record remains.
	if _, err := f.svc.PurgeEntry(ctx, f.accountA, activeA.ID); !errors.Is(err, ledger.ErrNotFound) {
		t.Errorf("non-trashed entry err = %v, want ErrNotFound", err)
	}
	if _, err := f.svc.Get(ctx, f.accountA, activeA.ID); err != nil {
		t.Errorf("activeA removed or broken after rejected PurgeEntry: %v", err)
	}

	// 3. Another account's trashed entry -> ErrNotFound and record remains.
	if _, err := f.svc.PurgeEntry(ctx, f.accountA, trashedB.ID); !errors.Is(err, ledger.ErrNotFound) {
		t.Errorf("cross-account trashed entry err = %v, want ErrNotFound", err)
	}
	if _, err := f.svc.GetIncludingDeleted(ctx, f.accountB, trashedB.ID); err != nil {
		t.Errorf("trashedB removed or broken after rejected PurgeEntry: %v", err)
	}

	// 4. Empty accountID or id -> ErrNotFound.
	if _, err := f.svc.PurgeEntry(ctx, "", trashedB.ID); !errors.Is(err, ledger.ErrNotFound) {
		t.Errorf("empty account err = %v, want ErrNotFound", err)
	}
	if _, err := f.svc.PurgeEntry(ctx, f.accountB, ""); !errors.Is(err, ledger.ErrNotFound) {
		t.Errorf("empty id err = %v, want ErrNotFound", err)
	}

	// 5. Cancelled context -> context.Canceled.
	cctx, cancel := context.WithCancel(ctx)
	cancel()
	if _, err := f.svc.PurgeEntry(cctx, f.accountB, trashedB.ID); !errors.Is(err, context.Canceled) {
		t.Errorf("cancelled context err = %v, want context.Canceled", err)
	}
}
