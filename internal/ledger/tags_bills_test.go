package ledger_test

import (
	"context"
	"slices"
	"testing"

	"github.com/pocketbase/pocketbase/core"
	"github.com/vteial/nidhi-seermai/internal/ledger"
)

func TestDeleteTagRemovesTagFromBillsKeepingUpdated(t *testing.T) {
	f := newFixture(t, nil)
	ctx := context.Background()

	create := func(note string, tags []string) ledger.Entry {
		e, err := f.svc.Create(ctx, f.accountA, f.userA, ledger.Input{
			Amount: "100", CategoryID: f.foodCatA, OccurredOn: "2026-12-04", Note: note, Tags: tags,
		})
		if err != nil {
			t.Fatalf("Create %q: %v", note, err)
		}
		return e
	}
	e1 := create("one", []string{"trip", "keep"})
	e2 := create("two", []string{"trip"})

	tagID := func(e ledger.Entry, name string) string {
		for _, tg := range e.Tags {
			if tg.Name == name {
				return tg.ID
			}
		}
		t.Fatalf("tag %q not on %+v", name, e.Tags)
		return ""
	}
	trip, keep := tagID(e1, "trip"), tagID(e1, "keep")
	_ = e2

	billsCol, err := f.app.FindCollectionByNameOrId("recurring_bills")
	if err != nil {
		t.Fatal(err)
	}
	newBill := func(account, name string, tags []string, deletedAt string) *core.Record {
		r := core.NewRecord(billsCol)
		r.Set("account", account)
		r.Set("name", name)
		r.Set("amount_minor", 5000)
		r.Set("category", f.foodCatA)
		r.Set("cycle", "monthly")
		r.Set("due_date", "2026-12-20 00:00:00.000Z")
		r.Set("anchor_day", 20)
		r.Set("active", true)
		r.Set("note", "keep me")
		r.Set("tags", tags)
		if deletedAt != "" {
			r.Set("deleted_at", deletedAt)
		}
		if err := f.app.Save(r); err != nil {
			t.Fatalf("save bill %q: %v", name, err)
		}
		return r
	}
	live := newBill(f.accountA, "live", []string{trip, keep}, "")
	gone := newBill(f.accountA, "soft-deleted", []string{trip}, "2026-12-01 00:00:00.000Z")
	untouched := newBill(f.accountA, "no trip", []string{keep}, "")

	// Another account's bill with its own tag of the same name is outside the
	// account scope and must not change.
	tagCol, _ := f.app.FindCollectionByNameOrId("tags")
	theirTag := core.NewRecord(tagCol)
	theirTag.Set("account", f.accountB)
	theirTag.Set("name", "trip")
	if err := f.app.Save(theirTag); err != nil {
		t.Fatalf("save account B tag: %v", err)
	}
	other := newBill(f.accountB, "other account", []string{theirTag.Id}, "")

	pause()
	updatedOf := func(id string) string {
		rec, err := f.app.FindRecordById("recurring_bills", id)
		if err != nil {
			t.Fatal(err)
		}
		return rec.GetString("updated")
	}
	before := map[string]string{}
	for _, r := range []*core.Record{live, gone, untouched, other} {
		before[r.Id] = updatedOf(r.Id)
	}

	if _, err := f.svc.DeleteTag(ctx, f.accountA, trip); err != nil {
		t.Fatalf("DeleteTag: %v", err)
	}

	tagsOf := func(table, id string) []string {
		rec, err := f.app.FindRecordById(table, id)
		if err != nil {
			t.Fatal(err)
		}
		return rec.GetStringSlice("tags")
	}
	for _, id := range []string{e1.ID, e2.ID} {
		if slices.Contains(tagsOf("ledger_entries", id), trip) {
			t.Errorf("entry %s still has the deleted tag", id)
		}
	}
	if got := tagsOf("ledger_entries", e1.ID); !slices.Equal(got, []string{keep}) {
		t.Errorf("entry one tags = %v, want [keep]", got)
	}
	if got := tagsOf("recurring_bills", live.Id); !slices.Equal(got, []string{keep}) {
		t.Errorf("live bill tags = %v, want [keep]", got)
	}
	if got := tagsOf("recurring_bills", gone.Id); len(got) != 0 {
		t.Errorf("soft-deleted bill tags = %v, want none", got)
	}
	if got := tagsOf("recurring_bills", untouched.Id); !slices.Equal(got, []string{keep}) {
		t.Errorf("other tag on untouched bill = %v, want [keep]", got)
	}
	if got := tagsOf("recurring_bills", other.Id); !slices.Equal(got, []string{theirTag.Id}) {
		t.Errorf("other account bill tags = %v, want unchanged [%s]", got, theirTag.Id)
	}
	for id, want := range before {
		if got := updatedOf(id); got != want {
			t.Errorf("updated of bill %s = %q after DeleteTag, want %q", id, got, want)
		}
	}
	// Other fields stay.
	rec, _ := f.app.FindRecordById("recurring_bills", live.Id)
	if rec.GetString("note") != "keep me" || rec.GetInt("amount_minor") != 5000 || !rec.GetBool("active") {
		t.Errorf("live bill fields changed: %v", rec.PublicExport())
	}
	// Deleted soft-deleted state preserved.
	if rec, _ := f.app.FindRecordById("recurring_bills", gone.Id); rec.GetString("deleted_at") == "" {
		t.Errorf("soft-deleted bill lost deleted_at")
	}
}

func TestResolveTagsValidatesAndReuses(t *testing.T) {
	f := newFixture(t, nil)
	ctx := context.Background()
	if _, err := f.svc.CreateTag(ctx, f.accountA, "Office"); err != nil {
		t.Fatal(err)
	}
	tags, err := f.svc.ResolveTags(ctx, f.accountA, []string{" office ", "Home", "HOME"})
	if err != nil {
		t.Fatalf("ResolveTags: %v", err)
	}
	if got := tagNamesOf(tags); !slices.Equal(got, []string{"Office", "Home"}) {
		t.Errorf("tags = %v, want [Office Home]", got)
	}
	if tags, err := f.svc.ResolveTags(ctx, f.accountA, nil); err != nil || len(tags) != 0 {
		t.Errorf("ResolveTags(nil) = (%v, %v), want empty", tags, err)
	}
	_, err = f.svc.ResolveTags(ctx, f.accountA, []string{"a", "b", "c", "d", "e", "f"})
	wantValidationFieldReason(t, err, "tags", ledger.ReasonTagsTooMany)
	_, err = f.svc.ResolveTags(ctx, f.accountA, []string{"a,b"})
	wantValidationFieldReason(t, err, "tags", ledger.ReasonTagNameInvalid)
}
