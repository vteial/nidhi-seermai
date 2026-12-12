package ledger_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/pocketbase/pocketbase/core"
	"github.com/vteial/nidhi-seermai/internal/ledger"
)

func TestPaidDueValidationStorageAndQueries(t *testing.T) {
	fixed := time.Date(2026, time.December, 10, 10, 0, 0, 0, time.UTC)
	f := newFixture(t, func() time.Time { return fixed })
	ctx := context.Background()

	billA := createTestBillRecord(t, f, f.accountA, f.foodCatA, "Rent")

	// PaidDue without BillID is ignored with no error (even if malformed).
	plain, err := f.svc.Create(ctx, f.accountA, f.userA, ledger.Input{
		Amount:     "100",
		CategoryID: f.foodCatA,
		OccurredOn: "2026-12-10",
		PaidDue:    "not-a-date",
	})
	if err != nil {
		t.Fatalf("Create without BillID failed: %v", err)
	}
	if plain.PaidDue != "" {
		t.Errorf("plain.PaidDue = %q, want empty", plain.PaidDue)
	}

	// PaidDue with BillID validates YYYY-MM-DD.
	for _, bad := range []string{"bad", "2026-02-30", "15-12-2026"} {
		_, err := f.svc.Create(ctx, f.accountA, f.userA, ledger.Input{
			Amount:     "100",
			CategoryID: f.foodCatA,
			OccurredOn: "2026-12-10",
			BillID:     billA,
			PaidDue:    bad,
		})
		var ve *ledger.ValidationError
		if !errors.As(err, &ve) {
			t.Fatalf("Create with BillID + bad PaidDue %q: err=%v, want ValidationError", bad, err)
		}
		if fErr, ok := ve.HasField("paid_due"); !ok || fErr.Reason != ledger.ReasonDateInvalid {
			t.Errorf("bad PaidDue %q field error = (%+v, %v), want paid_due:%s", bad, fErr, ok, ledger.ReasonDateInvalid)
		}
	}

	// Valid BillID + PaidDue stores paid_due and surfaces across Get, List, Recent, ListByBill, Trash.
	paid, err := f.svc.Create(ctx, f.accountA, f.userA, ledger.Input{
		Amount:     "12000",
		CategoryID: f.foodCatA,
		OccurredOn: "2026-12-10",
		Note:       "Dec rent",
		BillID:     billA,
		PaidDue:    "2026-12-15",
	})
	if err != nil {
		t.Fatalf("Create with BillID + PaidDue failed: %v", err)
	}
	if paid.PaidDue != "2026-12-15" || paid.BillID != billA {
		t.Fatalf("created entry = %+v, want BillID=%q PaidDue=2026-12-15", paid, billA)
	}

	got, err := f.svc.Get(ctx, f.accountA, paid.ID)
	if err != nil || got.PaidDue != "2026-12-15" {
		t.Errorf("Get PaidDue = %q, err=%v", got.PaidDue, err)
	}
	listed, err := f.svc.List(ctx, f.accountA, ledger.ListFilter{Month: "2026-12"}, "", 0)
	if err != nil || len(listed.Entries) < 2 {
		t.Fatalf("List failed: %v", err)
	}
	foundInList := false
	for _, e := range listed.Entries {
		if e.ID == paid.ID && e.PaidDue == "2026-12-15" {
			foundInList = true
		}
	}
	if !foundInList {
		t.Errorf("List did not return PaidDue=2026-12-15 for %s: %+v", paid.ID, listed.Entries)
	}
	// Look the entry up by id: two creates in the same millisecond tie on
	// created, so the position in Recent is not deterministic.
	recent, err := f.svc.Recent(ctx, f.accountA, 5)
	if err != nil {
		t.Fatalf("Recent: %v", err)
	}
	foundInRecent := false
	for _, e := range recent {
		if e.ID == paid.ID {
			foundInRecent = true
			if e.PaidDue != "2026-12-15" {
				t.Errorf("Recent PaidDue = %q, want 2026-12-15", e.PaidDue)
			}
		}
	}
	if !foundInRecent {
		t.Errorf("Recent did not include paid entry %s: %+v", paid.ID, recent)
	}
	hist, err := f.svc.ListByBill(ctx, f.accountA, billA, "", 0)
	if err != nil || len(hist.Entries) != 1 || hist.Entries[0].PaidDue != "2026-12-15" {
		t.Errorf("ListByBill = %+v, err=%v", hist, err)
	}

	// Update never changes paid_due (or bill) even if passed.
	updated, err := f.svc.Update(ctx, f.accountA, paid.ID, ledger.Input{
		Amount:     "12500",
		CategoryID: f.foodCatA,
		OccurredOn: "2026-12-10",
		Note:       "Updated rent",
		BillID:     "other-bill",
		PaidDue:    "2027-01-15",
	})
	if err != nil {
		t.Fatalf("Update failed: %v", err)
	}
	if updated.BillID != billA || updated.PaidDue != "2026-12-15" {
		t.Errorf("Update modified bill/paid_due: got BillID=%q PaidDue=%q, want (%q, 2026-12-15)",
			updated.BillID, updated.PaidDue, billA)
	}
	afterUpdate, err := f.svc.Get(ctx, f.accountA, paid.ID)
	if err != nil || afterUpdate.BillID != billA || afterUpdate.PaidDue != "2026-12-15" {
		t.Errorf("Get after Update = %+v, err=%v", afterUpdate, err)
	}

	// SoftDelete keeps paid_due and bill in Trash (only UndoPayment clears them).
	if _, err := f.svc.SoftDelete(ctx, f.accountA, paid.ID); err != nil {
		t.Fatalf("SoftDelete failed: %v", err)
	}
	trash, err := f.svc.Trash(ctx, f.accountA, "", 0)
	if err != nil || len(trash.Entries) != 1 || trash.Entries[0].PaidDue != "2026-12-15" || trash.Entries[0].BillID != billA {
		t.Errorf("Trash after SoftDelete = %+v, err=%v", trash, err)
	}
}

func TestUndoPaymentServiceAndTransactionRollback(t *testing.T) {
	fixed := time.Date(2026, time.December, 10, 10, 0, 0, 0, time.UTC)
	f := newFixture(t, func() time.Time { return fixed })
	ctx := context.Background()

	billA := createTestBillRecord(t, f, f.accountA, f.foodCatA, "Fiber")
	billB := createTestBillRecord(t, f, f.accountB, f.catB, "Other Account Bill")

	plainEntry, err := f.svc.Create(ctx, f.accountA, f.userA, ledger.Input{
		Amount: "200", CategoryID: f.foodCatA, OccurredOn: "2026-12-10",
	})
	if err != nil {
		t.Fatal(err)
	}
	legacyBillEntry, err := f.svc.Create(ctx, f.accountA, f.userA, ledger.Input{
		Amount: "500", CategoryID: f.foodCatA, OccurredOn: "2026-12-10", BillID: billA,
	})
	if err != nil {
		t.Fatal(err)
	}
	trashedBillEntry, err := f.svc.Create(ctx, f.accountA, f.userA, ledger.Input{
		Amount: "600", CategoryID: f.foodCatA, OccurredOn: "2026-12-10", BillID: billA, PaidDue: "2026-11-15",
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f.svc.SoftDelete(ctx, f.accountA, trashedBillEntry.ID); err != nil {
		t.Fatal(err)
	}
	entryB, err := f.svc.Create(ctx, f.accountB, f.userB, ledger.Input{
		Amount: "900", CategoryID: f.catB, OccurredOn: "2026-12-10", BillID: billB, PaidDue: "2026-12-15",
	})
	if err != nil {
		t.Fatal(err)
	}
	validEntry, err := f.svc.Create(ctx, f.accountA, f.userA, ledger.Input{
		Amount: "1049", CategoryID: f.foodCatA, OccurredOn: "2026-12-10", BillID: billA, PaidDue: "2026-12-15", Note: "Fiber Dec",
	})
	if err != nil {
		t.Fatal(err)
	}

	// Refusal cases: other account / unknown -> ErrNotFound; plain / no paid_due / trashed -> ErrNotUndoable.
	for _, tc := range []struct {
		name    string
		account string
		entryID string
		wantErr error
	}{
		{"unknown entry", f.accountA, "missing-id", ledger.ErrNotFound},
		{"other account entry", f.accountA, entryB.ID, ledger.ErrNotFound},
		{"empty account", "", validEntry.ID, ledger.ErrNotFound},
		{"no bill link", f.accountA, plainEntry.ID, ledger.ErrNotUndoable},
		{"no paid_due", f.accountA, legacyBillEntry.ID, ledger.ErrNotUndoable},
		{"already trashed", f.accountA, trashedBillEntry.ID, ledger.ErrNotUndoable},
	} {
		t.Run(tc.name, func(t *testing.T) {
			_, err := f.svc.UndoPayment(ctx, tc.account, tc.entryID)
			if !errors.Is(err, tc.wantErr) {
				t.Errorf("UndoPayment(%q, %q) err = %v, want %v", tc.account, tc.entryID, err, tc.wantErr)
			}
		})
	}

	// Verify entryB and legacyBillEntry were untouched.
	checkB, err := f.svc.Get(ctx, f.accountB, entryB.ID)
	if err != nil || checkB.BillID != billB || checkB.PaidDue != "2026-12-15" {
		t.Errorf("entryB mutated on cross-account refusal: %+v, err=%v", checkB, err)
	}
	checkLegacy, err := f.svc.Get(ctx, f.accountA, legacyBillEntry.ID)
	if err != nil || checkLegacy.BillID != billA {
		t.Errorf("legacyBillEntry mutated: %+v, err=%v", checkLegacy, err)
	}

	// Forced failure inside caller's RunInTransaction rolls back UndoPayment completely.
	forcedErr := errors.New("forced rollback")
	err = f.app.RunInTransaction(func(txApp core.App) error {
		txSvc := ledger.New(txApp, time.UTC)
		if _, err := txSvc.UndoPayment(ctx, f.accountA, validEntry.ID); err != nil {
			return err
		}
		return forcedErr
	})
	if !errors.Is(err, forcedErr) {
		t.Fatalf("RunInTransaction err = %v, want forcedErr", err)
	}
	stillActive, err := f.svc.Get(ctx, f.accountA, validEntry.ID)
	if err != nil || stillActive.BillID != billA || stillActive.PaidDue != "2026-12-15" || stillActive.DeletedAt != "" {
		t.Errorf("validEntry not rolled back cleanly: %+v, err=%v", stillActive, err)
	}

	// Successful UndoPayment inside RunInTransaction soft-deletes and clears bill + paid_due.
	var undone ledger.Entry
	err = f.app.RunInTransaction(func(txApp core.App) error {
		txSvc := ledger.New(txApp, time.UTC)
		u, err := txSvc.UndoPayment(ctx, f.accountA, validEntry.ID)
		if err != nil {
			return err
		}
		undone = u
		return nil
	})
	if err != nil {
		t.Fatalf("UndoPayment in tx failed: %v", err)
	}
	if undone.DeletedAt == "" || undone.BillID != "" || undone.PaidDue != "" {
		t.Errorf("undone returned = %+v, want non-empty DeletedAt and empty BillID/PaidDue", undone)
	}
	if _, err := f.svc.Get(ctx, f.accountA, validEntry.ID); !errors.Is(err, ledger.ErrNotFound) {
		t.Errorf("Get after UndoPayment = %v, want ErrNotFound", err)
	}
	incDel, err := f.svc.GetIncludingDeleted(ctx, f.accountA, validEntry.ID)
	if err != nil || incDel.DeletedAt == "" || incDel.BillID != "" || incDel.PaidDue != "" {
		t.Errorf("GetIncludingDeleted after UndoPayment = %+v, err=%v", incDel, err)
	}

	// Restore brings it back as a plain unlinked expense.
	restored, err := f.svc.Restore(ctx, f.accountA, validEntry.ID)
	if err != nil {
		t.Fatalf("Restore after UndoPayment failed: %v", err)
	}
	if restored.DeletedAt != "" || restored.BillID != "" || restored.PaidDue != "" {
		t.Errorf("restored = %+v, want active with empty BillID/PaidDue", restored)
	}
	histAfter, err := f.svc.ListByBill(ctx, f.accountA, billA, "", 0)
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range histAfter.Entries {
		if e.ID == validEntry.ID {
			t.Errorf("restored entry %s reappeared in bill history", validEntry.ID)
		}
	}
}
