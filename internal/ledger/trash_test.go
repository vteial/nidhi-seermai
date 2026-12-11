package ledger_test

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"image"
	"image/png"
	"strings"
	"testing"
	"time"

	"github.com/pocketbase/pocketbase/tools/filesystem"
	"github.com/vteial/nidhi-seermai/internal/ledger"
)

func minimalTestPNG(t testing.TB) []byte {
	t.Helper()
	var buf bytes.Buffer
	img := image.NewRGBA(image.Rect(0, 0, 1, 1))
	if err := png.Encode(&buf, img); err != nil {
		t.Fatalf("encode PNG: %v", err)
	}
	return buf.Bytes()
}

func TestTrashScopingOrderingPagingAndRestore(t *testing.T) {
	f := newFixture(t, nil)
	ctx := context.Background()

	// Seed 28 entries in Account A (plus 1 in archived category) and 2 in Account B.
	var deletedIDsNewestFirst []string
	archEntry, err := f.svc.Create(ctx, f.accountA, f.userA, ledger.Input{
		Amount:     "300",
		CategoryID: f.foodCatA,
		OccurredOn: "2026-12-04",
		Note:       "will archive category before restore",
	})
	if err != nil {
		t.Fatalf("create archEntry: %v", err)
	}
	// Move archEntry to Legacy Category then archive Legacy Category.
	legacyCatID := createCategoryForTest(t, f.app, f.accountA, "Old Club", false)
	if _, err := f.svc.Update(ctx, f.accountA, archEntry.ID, ledger.Input{
		Amount:     "300",
		CategoryID: legacyCatID,
		OccurredOn: "2026-12-04",
		Note:       "archived cat restore",
	}); err != nil {
		t.Fatalf("update archEntry category: %v", err)
	}

	var entriesA []ledger.Entry
	entriesA = append(entriesA, archEntry)
	for i := 1; i <= 27; i++ {
		e, err := f.svc.Create(ctx, f.accountA, f.userA, ledger.Input{
			Amount:     fmt.Sprintf("%d0", i),
			CategoryID: f.foodCatA,
			OccurredOn: "2026-12-04",
			Note:       fmt.Sprintf("trash-item-%02d", i),
		})
		if err != nil {
			t.Fatalf("create A %d: %v", i, err)
		}
		entriesA = append(entriesA, e)
	}

	// Keep 1 active entry in Account A (must never appear in Trash).
	activeKeep, err := f.svc.Create(ctx, f.accountA, f.userA, ledger.Input{
		Amount:     "999",
		CategoryID: f.foodCatA,
		OccurredOn: "2026-12-04",
		Note:       "active-stay",
	})
	if err != nil {
		t.Fatalf("create activeKeep: %v", err)
	}

	// Soft-delete Account A's 28 entries with strictly monotonic deleted_at timestamps.
	baseDel := time.Date(2026, 12, 4, 10, 0, 0, 0, time.UTC)
	for i, e := range entriesA {
		rec, err := f.app.FindRecordById("ledger_entries", e.ID)
		if err != nil {
			t.Fatalf("find entry %s: %v", e.ID, err)
		}
		rec.Set("deleted_at", baseDel.Add(time.Duration(i)*time.Minute).Format("2006-01-02 15:04:05.000Z"))
		if err := f.app.Save(rec); err != nil {
			t.Fatalf("soft-delete %s: %v", e.ID, err)
		}
	}
	for i := len(entriesA) - 1; i >= 0; i-- {
		deletedIDsNewestFirst = append(deletedIDsNewestFirst, entriesA[i].ID)
	}

	// Archive Legacy Category after entries were soft-deleted.
	legacyRec, _ := f.app.FindRecordById("categories", legacyCatID)
	legacyRec.Set("archived", true)
	if err := f.app.Save(legacyRec); err != nil {
		t.Fatalf("archive legacy category: %v", err)
	}

	// Seed & soft-delete Account B entries (must not leak into Account A's Trash).
	for i := 1; i <= 2; i++ {
		eb, err := f.svc.Create(ctx, f.accountB, f.userB, ledger.Input{
			Amount:     "77",
			CategoryID: f.catB,
			OccurredOn: "2026-12-04",
			Note:       fmt.Sprintf("b-trash-%d", i),
		})
		if err != nil {
			t.Fatalf("create B %d: %v", i, err)
		}
		if _, err := f.svc.SoftDelete(ctx, f.accountB, eb.ID); err != nil {
			t.Fatalf("delete B %d: %v", i, err)
		}
	}

	// Page 1: 25 items, newest deletion first, NextCursor non-empty.
	p1, err := f.svc.Trash(ctx, f.accountA, "", ledger.DefaultPageSize)
	if err != nil {
		t.Fatalf("Trash page 1: %v", err)
	}
	if len(p1.Entries) != 25 || p1.NextCursor == "" {
		t.Fatalf("Trash page 1 = (%d entries, cursor=%q), want (25, non-empty)", len(p1.Entries), p1.NextCursor)
	}

	// Page 2: remaining 3 items, empty NextCursor.
	p2, err := f.svc.Trash(ctx, f.accountA, p1.NextCursor, 0)
	if err != nil {
		t.Fatalf("Trash page 2: %v", err)
	}
	if len(p2.Entries) != 3 || p2.NextCursor != "" {
		t.Fatalf("Trash page 2 = (%d entries, cursor=%q), want (3, empty)", len(p2.Entries), p2.NextCursor)
	}

	allPaged := append(p1.Entries, p2.Entries...)
	for i, got := range allPaged {
		if got.ID == activeKeep.ID {
			t.Errorf("active entry %q leaked into Trash", activeKeep.ID)
		}
		if got.AccountID != f.accountA {
			t.Errorf("other account entry %q leaked into Trash A", got.ID)
		}
		if got.ID != deletedIDsNewestFirst[i] {
			t.Errorf("Trash[%d].ID = %q, want %q (ordering mismatch)", i, got.ID, deletedIDsNewestFirst[i])
		}
	}

	// Last trashed item belongs to the now-archived category; its name must still appear in Trash & Restore.
	lastTrash := allPaged[len(allPaged)-1]
	if lastTrash.ID != archEntry.ID || lastTrash.CategoryName != "Old Club" {
		t.Errorf("last trashed item = %+v, want archived category 'Old Club'", lastTrash)
	}

	// Restore archEntry: returns to List with its category name, and disappears from Trash.
	restored, err := f.svc.Restore(ctx, f.accountA, archEntry.ID)
	if err != nil {
		t.Fatalf("Restore archived-category entry: %v", err)
	}
	if restored.CategoryName != "Old Club" {
		t.Errorf("restored.CategoryName = %q, want 'Old Club'", restored.CategoryName)
	}

	listed, err := f.svc.List(ctx, f.accountA, ledger.ListFilter{Month: "2026-12"}, "", 25)
	if err != nil {
		t.Fatalf("List after restore: %v", err)
	}
	foundInList := false
	for _, e := range listed.Entries {
		if e.ID == archEntry.ID {
			foundInList = true
		}
	}
	if !foundInList {
		t.Errorf("restored entry %q did not return to List", archEntry.ID)
	}

	afterTrash, err := f.svc.Trash(ctx, f.accountA, "", 50)
	if err != nil {
		t.Fatalf("Trash after restore: %v", err)
	}
	if len(afterTrash.Entries) != 27 {
		t.Errorf("Trash len after restore = %d, want 27", len(afterTrash.Entries))
	}

	// Invalid cursors rejected.
	if _, err := f.svc.Trash(ctx, f.accountA, "!!!bad!!!", 25); !errors.Is(err, ledger.ErrCursorInvalid) {
		t.Errorf("invalid base64 cursor err = %v, want ErrCursorInvalid", err)
	}
	if _, err := f.svc.Trash(ctx, f.accountA, "e30", 25); !errors.Is(err, ledger.ErrCursorInvalid) {
		t.Errorf("empty JSON cursor err = %v, want ErrCursorInvalid", err)
	}

	// Cancelled context.
	cctx, cancel := context.WithCancel(ctx)
	cancel()
	if _, err := f.svc.Trash(cctx, f.accountA, "", 25); !errors.Is(err, context.Canceled) {
		t.Errorf("cancelled Trash err = %v, want context.Canceled", err)
	}
}

func TestParsePurgeDuration(t *testing.T) {
	tests := []struct {
		raw     string
		want    time.Duration
		wantErr bool
	}{
		{"1d", 24 * time.Hour, false},
		{"30d", 30 * 24 * time.Hour, false},
		{" 7D ", 7 * 24 * time.Hour, false},
		{"24h", 24 * time.Hour, false},
		{"36h", 36 * time.Hour, false},
		{"", 0, true},
		{"d", 0, true},
		{"0d", 0, true},
		{"23h", 0, true},
		{"0h", 0, true},
		{"-5d", 0, true},
		{"1.5d", 0, true},
		{"10m", 0, true},
		{"1y", 0, true},
		{"999999d", 0, true},
		{"9999999h", 0, true},
		{"abc", 0, true},
	}
	for _, tc := range tests {
		got, err := ledger.ParsePurgeDuration(tc.raw)
		if tc.wantErr {
			if !errors.Is(err, ledger.ErrDurationInvalid) {
				t.Errorf("ParsePurgeDuration(%q) err = %v, want ErrDurationInvalid", tc.raw, err)
			}
			continue
		}
		if err != nil || got != tc.want {
			t.Errorf("ParsePurgeDuration(%q) = (%v, %v), want (%v, nil)", tc.raw, got, err, tc.want)
		}
	}
}

func TestPurgeTrashCutoffDryRunAndReceipts(t *testing.T) {
	fixedNow := time.Date(2026, 12, 5, 12, 0, 0, 0, time.UTC)
	f := newFixture(t, func() time.Time { return fixedNow })
	ctx := context.Background()

	// Reject durations below 1 day (24h).
	if _, err := f.svc.PurgeTrash(ctx, 23*time.Hour, true); !errors.Is(err, ledger.ErrDurationInvalid) {
		t.Fatalf("PurgeTrash(23h) err = %v, want ErrDurationInvalid", err)
	}

	// 1. Account A active row with very old occurred_on (must NEVER be purged).
	activeOld, err := f.svc.Create(ctx, f.accountA, f.userA, ledger.Input{
		Amount:     "100",
		CategoryID: f.foodCatA,
		OccurredOn: "2020-01-01",
		Note:       "active old expense",
	})
	if err != nil {
		t.Fatalf("create activeOld: %v", err)
	}

	// 2. Account A trashed row 45 days ago WITH an attached receipt file (must be purged + file removed).
	oldA, err := f.svc.Create(ctx, f.accountA, f.userA, ledger.Input{
		Amount:     "200",
		CategoryID: f.foodCatA,
		OccurredOn: "2026-10-01",
		Note:       "old A with receipt",
	})
	if err != nil {
		t.Fatalf("create oldA: %v", err)
	}
	oldARec, err := f.app.FindRecordById("ledger_entries", oldA.ID)
	if err != nil {
		t.Fatalf("find oldA record: %v", err)
	}
	pngFile, err := filesystem.NewFileFromBytes(minimalTestPNG(t), "receipt.png")
	if err != nil {
		t.Fatalf("NewFileFromBytes: %v", err)
	}
	oldARec.Set("receipt", pngFile)
	oldARec.Set("deleted_at", fixedNow.Add(-45*24*time.Hour).Format("2006-01-02 15:04:05.000Z"))
	if err := f.app.Save(oldARec); err != nil {
		t.Fatalf("save oldA with receipt: %v", err)
	}
	receiptName := oldARec.GetString("receipt")
	if receiptName == "" {
		t.Fatal("expected non-empty receipt filename after save")
	}
	receiptKey := oldARec.BaseFilesPath() + "/" + receiptName

	// 3. Account B trashed row 40 days ago (operator purge spans ALL accounts).
	oldB, err := f.svc.Create(ctx, f.accountB, f.userB, ledger.Input{
		Amount:     "300",
		CategoryID: f.catB,
		OccurredOn: "2026-10-10",
		Note:       "old B",
	})
	if err != nil {
		t.Fatalf("create oldB: %v", err)
	}
	oldBRec, _ := f.app.FindRecordById("ledger_entries", oldB.ID)
	oldBRec.Set("deleted_at", fixedNow.Add(-40*24*time.Hour).Format("2006-01-02 15:04:05.000Z"))
	if err := f.app.Save(oldBRec); err != nil {
		t.Fatalf("save oldB: %v", err)
	}

	// 4. Account A recent trashed row 5 days ago (must NOT be purged for 30d cutoff).
	recentA, err := f.svc.Create(ctx, f.accountA, f.userA, ledger.Input{
		Amount:     "400",
		CategoryID: f.foodCatA,
		OccurredOn: "2026-11-28",
		Note:       "recent trash",
	})
	if err != nil {
		t.Fatalf("create recentA: %v", err)
	}
	recentRec, _ := f.app.FindRecordById("ledger_entries", recentA.ID)
	recentRec.Set("deleted_at", fixedNow.Add(-5*24*time.Hour).Format("2006-01-02 15:04:05.000Z"))
	if err := f.app.Save(recentRec); err != nil {
		t.Fatalf("save recentA: %v", err)
	}

	// Verify receipt exists in filesystem before purge.
	fsys, err := f.app.NewFilesystem()
	if err != nil {
		t.Fatalf("NewFilesystem: %v", err)
	}
	exists, err := fsys.Exists(receiptKey)
	_ = fsys.Close()
	if err != nil || !exists {
		t.Fatalf("expected receipt file %q to exist before purge (exists=%v, err=%v)", receiptKey, exists, err)
	}

	// Dry run: matches 2 old trashed rows (A + B), deletes 0, keeps receipt file.
	dry, err := f.svc.PurgeTrash(ctx, 30*24*time.Hour, true)
	if err != nil {
		t.Fatalf("PurgeTrash dryRun: %v", err)
	}
	if !dry.DryRun || dry.Matched != 2 || dry.Deleted != 0 {
		t.Fatalf("dryRun = %+v, want {DryRun:true, Matched:2, Deleted:0}", dry)
	}
	if total, _ := f.app.CountRecords("ledger_entries"); total != 4 {
		t.Fatalf("count after dryRun = %d, want 4", total)
	}

	// Actual run (--yes / dryRun=false): deletes the 2 old rows across both accounts,
	// preserves activeOld and recentA, and PocketBase removes the attached receipt file.
	execRes, err := f.svc.PurgeTrash(ctx, 30*24*time.Hour, false)
	if err != nil {
		t.Fatalf("PurgeTrash execute: %v", err)
	}
	if execRes.DryRun || execRes.Matched != 2 || execRes.Deleted != 2 {
		t.Fatalf("execute = %+v, want {DryRun:false, Matched:2, Deleted:2}", execRes)
	}

	if _, err := f.app.FindRecordById("ledger_entries", oldA.ID); err == nil {
		t.Errorf("oldA (%s) still exists after purge", oldA.ID)
	}
	if _, err := f.app.FindRecordById("ledger_entries", oldB.ID); err == nil {
		t.Errorf("oldB (%s) still exists after purge", oldB.ID)
	}
	if _, err := f.app.FindRecordById("ledger_entries", activeOld.ID); err != nil {
		t.Errorf("activeOld (%s) was unexpectedly removed: %v", activeOld.ID, err)
	}
	if _, err := f.app.FindRecordById("ledger_entries", recentA.ID); err != nil {
		t.Errorf("recentA (%s) was unexpectedly removed: %v", recentA.ID, err)
	}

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
		t.Errorf("attached receipt %q still exists after PocketBase record deletion", receiptKey)
	}

	// Second purge finds 0 remaining.
	second, err := f.svc.PurgeTrash(ctx, 30*24*time.Hour, false)
	if err != nil || second.Matched != 0 || second.Deleted != 0 {
		t.Errorf("second purge = (%+v, %v), want 0 matched/deleted", second, err)
	}

	cctx, cancel := context.WithCancel(ctx)
	cancel()
	if _, err := f.svc.PurgeTrash(cctx, 30*24*time.Hour, true); !errors.Is(err, context.Canceled) {
		t.Errorf("cancelled PurgeTrash err = %v, want context.Canceled", err)
	}
}

func TestPurgeTrashCommand(t *testing.T) {
	fixedNow := time.Date(2026, 12, 5, 12, 0, 0, 0, time.UTC)
	f := newFixture(t, func() time.Time { return fixedNow })
	ctx := context.Background()

	// 1. Missing --older-than flag via NewPurgeTrashCommand fails clearly.
	var missingBuf bytes.Buffer
	missingCmd := ledger.NewPurgeTrashCommand(f.app, &missingBuf)
	missingCmd.SetErr(&missingBuf)
	missingCmd.SetArgs([]string{})
	if err := missingCmd.Execute(); err == nil || !strings.Contains(err.Error(), "--older-than is required") {
		t.Fatalf("missing flag err = %v, want --older-than is required", err)
	}

	// 2. Below-minimum duration (< 1d) is refused.
	var badBuf bytes.Buffer
	badCmd := ledger.NewPurgeTrashCommandWithNow(f.app, &badBuf, func() time.Time { return fixedNow })
	badCmd.SetErr(&badBuf)
	badCmd.SetArgs([]string{"--older-than", "12h"})
	if err := badCmd.Execute(); err == nil || !strings.Contains(err.Error(), "minimum 1d") {
		t.Fatalf("sub-1d err = %v, want minimum 1d message", err)
	}

	// 3. Dry run with 0 matching trashed rows prints 0 without --yes hint.
	var zeroBuf bytes.Buffer
	zeroCmd := ledger.NewPurgeTrashCommandWithNow(f.app, &zeroBuf, func() time.Time { return fixedNow })
	zeroCmd.SetArgs([]string{"--older-than", "30d"})
	if err := zeroCmd.Execute(); err != nil {
		t.Fatalf("zero-match dry run Execute: %v", err)
	}
	if !strings.Contains(zeroBuf.String(), "Dry run: 0 trashed expense(s)") || strings.Contains(zeroBuf.String(), "Re-run with --yes") {
		t.Errorf("zero-match dry run output = %q", zeroBuf.String())
	}

	// Seed 1 old trashed row (45d ago), 1 recent trashed row (3d ago), and 1 active row.
	oldEntry, err := f.svc.Create(ctx, f.accountA, f.userA, ledger.Input{
		Amount:     "150",
		CategoryID: f.foodCatA,
		OccurredOn: "2026-10-15",
		Note:       "cli old trash",
	})
	if err != nil {
		t.Fatalf("create old: %v", err)
	}
	recOld, _ := f.app.FindRecordById("ledger_entries", oldEntry.ID)
	recOld.Set("deleted_at", fixedNow.Add(-45*24*time.Hour).Format("2006-01-02 15:04:05.000Z"))
	if err := f.app.Save(recOld); err != nil {
		t.Fatalf("save old: %v", err)
	}

	recentEntry, err := f.svc.Create(ctx, f.accountA, f.userA, ledger.Input{
		Amount:     "250",
		CategoryID: f.foodCatA,
		OccurredOn: "2026-12-01",
		Note:       "cli recent trash",
	})
	if err != nil {
		t.Fatalf("create recent: %v", err)
	}
	recRecent, _ := f.app.FindRecordById("ledger_entries", recentEntry.ID)
	recRecent.Set("deleted_at", fixedNow.Add(-3*24*time.Hour).Format("2006-01-02 15:04:05.000Z"))
	if err := f.app.Save(recRecent); err != nil {
		t.Fatalf("save recent: %v", err)
	}

	activeEntry, err := f.svc.Create(ctx, f.accountA, f.userA, ledger.Input{
		Amount:     "350",
		CategoryID: f.foodCatA,
		OccurredOn: "2026-10-01",
		Note:       "cli active stay",
	})
	if err != nil {
		t.Fatalf("create active: %v", err)
	}

	// 4. Dry run with 1 old trashed row prints 1 and --yes hint, deleting nothing.
	var dryBuf bytes.Buffer
	dryCmd := ledger.NewPurgeTrashCommandWithNow(f.app, &dryBuf, func() time.Time { return fixedNow })
	dryCmd.SetArgs([]string{"--older-than", "30d"})
	if err := dryCmd.Execute(); err != nil {
		t.Fatalf("dry run Execute: %v", err)
	}
	if !strings.Contains(dryBuf.String(), "Dry run: 1 trashed expense(s)") || !strings.Contains(dryBuf.String(), "Re-run with --yes") {
		t.Errorf("dry run output = %q", dryBuf.String())
	}
	if _, err := f.app.FindRecordById("ledger_entries", oldEntry.ID); err != nil {
		t.Fatalf("oldEntry deleted during dry run: %v", err)
	}

	// 5. Execute with --yes purges only oldEntry and keeps recentEntry and activeEntry.
	var execBuf bytes.Buffer
	execCmd := ledger.NewPurgeTrashCommandWithNow(f.app, &execBuf, func() time.Time { return fixedNow })
	execCmd.SetArgs([]string{"--older-than", "30d", "--yes"})
	if err := execCmd.Execute(); err != nil {
		t.Fatalf("execute Execute: %v", err)
	}
	if !strings.Contains(execBuf.String(), "Purged 1 trashed expense(s)") {
		t.Errorf("execute output = %q", execBuf.String())
	}
	if _, err := f.app.FindRecordById("ledger_entries", oldEntry.ID); err == nil {
		t.Errorf("oldEntry still exists after --yes")
	}
	if _, err := f.app.FindRecordById("ledger_entries", recentEntry.ID); err != nil {
		t.Errorf("recentEntry removed unexpectedly: %v", err)
	}
	if _, err := f.app.FindRecordById("ledger_entries", activeEntry.ID); err != nil {
		t.Errorf("activeEntry removed unexpectedly: %v", err)
	}
}

func TestTrashBillIDAndAccountScoping(t *testing.T) {
	f := newFixture(t, nil)
	ctx := context.Background()

	billA := createTestBillRecord(t, f, f.accountA, f.foodCatA, "Rent")
	billB := createTestBillRecord(t, f, f.accountB, f.catB, "Other Rent")

	linkedA, err := f.svc.Create(ctx, f.accountA, f.userA, ledger.Input{
		Amount:     "500",
		CategoryID: f.foodCatA,
		OccurredOn: "2026-12-08",
		Note:       "paid rent",
		BillID:     billA,
	})
	if err != nil {
		t.Fatalf("create linkedA: %v", err)
	}

	unlinkedA, err := f.svc.Create(ctx, f.accountA, f.userA, ledger.Input{
		Amount:     "120",
		CategoryID: f.foodCatA,
		OccurredOn: "2026-12-08",
		Note:       "coffee",
	})
	if err != nil {
		t.Fatalf("create unlinkedA: %v", err)
	}

	linkedB, err := f.svc.Create(ctx, f.accountB, f.userB, ledger.Input{
		Amount:     "800",
		CategoryID: f.catB,
		OccurredOn: "2026-12-08",
		Note:       "account B rent",
		BillID:     billB,
	})
	if err != nil {
		t.Fatalf("create linkedB: %v", err)
	}

	for _, tc := range []struct {
		acc string
		id  string
	}{
		{f.accountA, linkedA.ID},
		{f.accountA, unlinkedA.ID},
		{f.accountB, linkedB.ID},
	} {
		if _, err := f.svc.SoftDelete(ctx, tc.acc, tc.id); err != nil {
			t.Fatalf("SoftDelete(%s, %s): %v", tc.acc, tc.id, err)
		}
	}

	trashA, err := f.svc.Trash(ctx, f.accountA, "", ledger.DefaultPageSize)
	if err != nil {
		t.Fatalf("Trash(accountA): %v", err)
	}
	if len(trashA.Entries) != 2 {
		t.Fatalf("len(trashA.Entries) = %d, want 2", len(trashA.Entries))
	}
	gotByID := make(map[string]ledger.Entry, len(trashA.Entries))
	for _, e := range trashA.Entries {
		if e.AccountID != f.accountA {
			t.Errorf("trashA leaked entry from account %q", e.AccountID)
		}
		if e.BillID == billB {
			t.Errorf("trashA leaked billB (%q)", billB)
		}
		gotByID[e.ID] = e
	}
	if got, ok := gotByID[linkedA.ID]; !ok || got.BillID != billA {
		t.Errorf("trashed linkedA = (%+v, ok=%v), want BillID %q", got, ok, billA)
	}
	if got, ok := gotByID[unlinkedA.ID]; !ok || got.BillID != "" {
		t.Errorf("trashed unlinkedA = (%+v, ok=%v), want empty BillID", got, ok)
	}

	trashB, err := f.svc.Trash(ctx, f.accountB, "", ledger.DefaultPageSize)
	if err != nil {
		t.Fatalf("Trash(accountB): %v", err)
	}
	if len(trashB.Entries) != 1 {
		t.Fatalf("len(trashB.Entries) = %d, want 1", len(trashB.Entries))
	}
	if trashB.Entries[0].ID != linkedB.ID || trashB.Entries[0].BillID != billB || trashB.Entries[0].BillID == billA {
		t.Errorf("trashB.Entries[0] = %+v, want ID=%q BillID=%q (not %q)", trashB.Entries[0], linkedB.ID, billB, billA)
	}
}
