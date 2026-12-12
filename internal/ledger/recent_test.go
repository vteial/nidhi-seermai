package ledger_test

import (
	"context"
	"fmt"
	"slices"
	"testing"
	"time"

	"github.com/vteial/nidhi-seermai/internal/ledger"
)

// pause keeps two writes out of the same millisecond, because updated and
// created come from the real clock.
func pause() { time.Sleep(5 * time.Millisecond) }

func recentIDs(t *testing.T, f fixture, limit int) []string {
	t.Helper()
	got, err := f.svc.Recent(context.Background(), f.accountA, limit)
	if err != nil {
		t.Fatalf("Recent(%d): %v", limit, err)
	}
	ids := make([]string, len(got))
	for i, e := range got {
		ids[i] = e.ID
	}
	return ids
}

func createRecent(t *testing.T, f fixture, occurredOn, note string) ledger.Entry {
	t.Helper()
	e, err := f.svc.Create(context.Background(), f.accountA, f.userA, ledger.Input{
		Amount:     "100",
		CategoryID: f.foodCatA,
		OccurredOn: occurredOn,
		Note:       note,
	})
	if err != nil {
		t.Fatalf("Create %q: %v", note, err)
	}
	pause()
	return e
}

func TestRecentOrdersByLastAddedOrEdited(t *testing.T) {
	f := newFixture(t, func() time.Time { return time.Date(2026, 12, 12, 10, 0, 0, 0, time.UTC) })
	ctx := context.Background()

	old := createRecent(t, f, "2026-12-01", "old")
	mid := createRecent(t, f, "2026-12-05", "mid")
	// Back-dated to last month, created last: it is first in Recent.
	back := createRecent(t, f, "2026-11-03", "back-dated")
	if got, want := recentIDs(t, f, 10), []string{back.ID, mid.ID, old.ID}; !slices.Equal(got, want) {
		t.Fatalf("Recent after back-dated add = %v, want %v", got, want)
	}

	// Editing the oldest expense moves it to the top.
	if _, err := f.svc.Update(ctx, f.accountA, old.ID, ledger.Input{
		Amount: "100", CategoryID: f.foodCatA, OccurredOn: "2026-12-01", Note: "old, edited",
	}); err != nil {
		t.Fatalf("Update: %v", err)
	}
	pause()
	if got, want := recentIDs(t, f, 10), []string{old.ID, back.ID, mid.ID}; !slices.Equal(got, want) {
		t.Fatalf("Recent after edit = %v, want %v", got, want)
	}

	// A soft-deleted entry leaves Recent; Restore puts it back at the top.
	if _, err := f.svc.SoftDelete(ctx, f.accountA, mid.ID); err != nil {
		t.Fatalf("SoftDelete: %v", err)
	}
	pause()
	if got, want := recentIDs(t, f, 10), []string{old.ID, back.ID}; !slices.Equal(got, want) {
		t.Fatalf("Recent after delete = %v, want %v", got, want)
	}
	if _, err := f.svc.Restore(ctx, f.accountA, mid.ID); err != nil {
		t.Fatalf("Restore: %v", err)
	}
	pause()
	if got, want := recentIDs(t, f, 10), []string{mid.ID, old.ID, back.ID}; !slices.Equal(got, want) {
		t.Fatalf("Recent after restore = %v, want %v", got, want)
	}

	// Ledger order is unchanged: it still sorts by expense date.
	listed, err := f.svc.List(ctx, f.accountA, ledger.ListFilter{Month: "2026-12"}, "", 0)
	if err != nil {
		t.Fatalf("List: %v", err)
	}
	var listIDs []string
	for _, e := range listed.Entries {
		listIDs = append(listIDs, e.ID)
	}
	if want := []string{mid.ID, old.ID}; !slices.Equal(listIDs, want) {
		t.Errorf("Ledger December order = %v, want %v (by occurred_on)", listIDs, want)
	}
}

func TestRecentMarkPaidAppearsFirst(t *testing.T) {
	f := newFixture(t, nil)
	ctx := context.Background()
	billA := createTestBillRecord(t, f, f.accountA, f.foodCatA, "Rent")

	other := createRecent(t, f, "2026-12-10", "other")
	paid, err := f.svc.Create(ctx, f.accountA, f.userA, ledger.Input{
		Amount: "12000", CategoryID: f.foodCatA, OccurredOn: "2026-11-30",
		Note: "Nov rent", BillID: billA, PaidDue: "2026-11-30",
	})
	if err != nil {
		t.Fatalf("Create paid: %v", err)
	}
	if got, want := recentIDs(t, f, 10), []string{paid.ID, other.ID}; !slices.Equal(got, want) {
		t.Fatalf("Recent after Mark paid = %v, want %v", got, want)
	}
	pause()
	if _, err := f.svc.UndoPayment(ctx, f.accountA, paid.ID); err != nil {
		t.Fatalf("UndoPayment: %v", err)
	}
	if got, want := recentIDs(t, f, 10), []string{other.ID}; !slices.Equal(got, want) {
		t.Fatalf("Recent after Undo payment = %v, want %v", got, want)
	}
}

func TestRecentHonoursLimit(t *testing.T) {
	f := newFixture(t, nil)
	var ids []string
	for i := 1; i <= 12; i++ {
		ids = append(ids, createRecent(t, f, "2026-12-04", fmt.Sprintf("e%d", i)).ID)
	}
	newestFirst := slices.Clone(ids)
	slices.Reverse(newestFirst)
	for _, limit := range []int{10, 5} {
		if got, want := recentIDs(t, f, limit), newestFirst[:limit]; !slices.Equal(got, want) {
			t.Errorf("Recent(%d) = %v, want %v", limit, got, want)
		}
	}
	if got := recentIDs(t, f, 0); len(got) != ledger.DefaultRecentLimit || ledger.DefaultRecentLimit != 10 {
		t.Errorf("Recent(0) len = %d, DefaultRecentLimit = %d, want 10", len(got), ledger.DefaultRecentLimit)
	}
}

func TestDeleteTagKeepsUpdatedAndRecentOrder(t *testing.T) {
	f := newFixture(t, nil)
	ctx := context.Background()

	create := func(note string, tags []string) ledger.Entry {
		e, err := f.svc.Create(ctx, f.accountA, f.userA, ledger.Input{
			Amount: "100", CategoryID: f.foodCatA, OccurredOn: "2026-12-04", Note: note, Tags: tags,
		})
		if err != nil {
			t.Fatalf("Create %q: %v", note, err)
		}
		pause()
		return e
	}
	activeTagged := create("active tagged", []string{"trip", "work"})
	trashedTagged := create("trashed tagged", []string{"trip"})
	plain := create("plain", nil)
	if _, err := f.svc.SoftDelete(ctx, f.accountA, trashedTagged.ID); err != nil {
		t.Fatal(err)
	}
	pause()

	updatedOf := func(id string) string {
		rec, err := f.app.FindRecordById("ledger_entries", id)
		if err != nil {
			t.Fatal(err)
		}
		return rec.GetString("updated")
	}
	before := map[string]string{}
	for _, id := range []string{activeTagged.ID, trashedTagged.ID, plain.ID} {
		before[id] = updatedOf(id)
	}
	orderBefore := recentIDs(t, f, 10)

	var tripID string
	for _, tg := range activeTagged.Tags {
		if tg.Name == "trip" {
			tripID = tg.ID
		}
	}
	if tripID == "" {
		t.Fatalf("trip tag not found on %+v", activeTagged.Tags)
	}
	if _, err := f.svc.DeleteTag(ctx, f.accountA, tripID); err != nil {
		t.Fatalf("DeleteTag: %v", err)
	}

	for id, want := range before {
		if got := updatedOf(id); got != want {
			t.Errorf("updated of %s = %q after DeleteTag, want %q", id, got, want)
		}
	}
	if got := recentIDs(t, f, 10); !slices.Equal(got, orderBefore) {
		t.Errorf("Recent order changed by DeleteTag: %v -> %v", orderBefore, got)
	}
	// The tag really is gone from both the active and the trashed entry.
	for _, id := range []string{activeTagged.ID, trashedTagged.ID} {
		rec, _ := f.app.FindRecordById("ledger_entries", id)
		if slices.Contains(rec.GetStringSlice("tags"), tripID) {
			t.Errorf("entry %s still carries the deleted tag", id)
		}
	}
}
