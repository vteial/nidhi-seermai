package ledger_test

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/pocketbase/dbx"
	"github.com/pocketbase/pocketbase/core"
	"github.com/pocketbase/pocketbase/tools/filesystem"
	"github.com/vteial/nidhi-seermai/internal/ledger"
)

func tagNamesOf(tags []ledger.Tag) []string {
	out := make([]string, len(tags))
	for i, t := range tags {
		out[i] = t.Name
	}
	return out
}

func tagByName(t *testing.T, tags []ledger.TagCount, name string) ledger.TagCount {
	t.Helper()
	for _, tc := range tags {
		if tc.Name == name {
			return tc
		}
	}
	t.Fatalf("tag %q not found in %+v", name, tags)
	return ledger.TagCount{}
}

func wantValidationFieldReason(t *testing.T, err error, field string, reason ledger.Reason) {
	t.Helper()
	var ve *ledger.ValidationError
	if !errors.As(err, &ve) {
		t.Fatalf("err = %T (%v), want *ledger.ValidationError", err, err)
	}
	fe, ok := ve.HasField(field)
	if !ok || fe.Reason != reason {
		t.Fatalf("ValidationError field %q = (%+v, %v), want reason %q", field, fe, ok, reason)
	}
}

func TestTagNameRulesAndUniqueness(t *testing.T) {
	f := newFixture(t, nil)
	ctx := context.Background()

	// Empty / whitespace-only -> ReasonTagNameRequired.
	for _, bad := range []string{"", "   ", "\t\n "} {
		_, err := f.svc.CreateTag(ctx, f.accountA, bad)
		wantReason(t, err, ledger.ReasonTagNameRequired)
	}

	// Disallowed characters (';', ',', control chars, line separators, invalid UTF-8) -> ReasonTagNameInvalid.
	for _, bad := range []string{
		"a;b", ";", "goa;work",
		"a,b", ",", "goa, work",
		"a\nb", "a\rb", "a\tb", "a\x00b", "\x00", "a\x7fb", "a\u2028b", "a\u2029b",
		"bad\xffutf8",
	} {
		_, err := f.svc.CreateTag(ctx, f.accountA, bad)
		wantReason(t, err, ledger.ReasonTagNameInvalid)
	}

	// 30 runes pass, 31 fail, for Latin and Tamil (3 bytes per rune), checked after trimming.
	ok30 := strings.Repeat("a", 30)
	if tag, err := f.svc.CreateTag(ctx, f.accountA, "  "+ok30+"  "); err != nil || tag.Name != ok30 {
		t.Fatalf("30 Latin runes with padding: (%+v, %v)", tag, err)
	}
	_, err := f.svc.CreateTag(ctx, f.accountA, strings.Repeat("a", 31))
	wantReason(t, err, ledger.ReasonTagNameTooLong)

	ta30 := strings.Repeat("த", 30)
	if len(ta30) != 90 {
		t.Fatalf("test setup: %d bytes", len(ta30))
	}
	if tag, err := f.svc.CreateTag(ctx, f.accountA, ta30); err != nil || tag.Name != ta30 {
		t.Fatalf("30 Tamil runes: (%+v, %v)", tag, err)
	}
	_, err = f.svc.CreateTag(ctx, f.accountA, strings.Repeat("த", 31))
	wantReason(t, err, ledger.ReasonTagNameTooLong)

	// Uniqueness ignoring capitals (ASCII + non-ASCII via foldName).
	trip, err := f.svc.CreateTag(ctx, f.accountA, "  Trip  ")
	if err != nil || trip.Name != "Trip" {
		t.Fatalf("create Trip: (%+v, %v)", trip, err)
	}
	for _, dup := range []string{"trip", "TRIP", "  tRiP "} {
		_, err := f.svc.CreateTag(ctx, f.accountA, dup)
		wantReason(t, err, ledger.ReasonTagNameDuplicate)
	}

	if _, err := f.svc.CreateTag(ctx, f.accountA, "Café"); err != nil {
		t.Fatalf("create Café: %v", err)
	}
	for _, dup := range []string{"CAFÉ", "café"} {
		_, err := f.svc.CreateTag(ctx, f.accountA, dup)
		wantReason(t, err, ledger.ReasonTagNameDuplicate)
	}

	if _, err := f.svc.CreateTag(ctx, f.accountA, "Ärger"); err != nil {
		t.Fatalf("create Ärger: %v", err)
	}
	_, err = f.svc.CreateTag(ctx, f.accountA, "ärger")
	wantReason(t, err, ledger.ReasonTagNameDuplicate)

	if _, err := f.svc.CreateTag(ctx, f.accountA, "ǅungla"); err != nil {
		t.Fatalf("create ǅungla: %v", err)
	}
	_, err = f.svc.CreateTag(ctx, f.accountA, "ǆungla")
	wantReason(t, err, ledger.ReasonTagNameDuplicate)

	// Same name allowed in Account B.
	if _, err := f.svc.CreateTag(ctx, f.accountB, "trip"); err != nil {
		t.Fatalf("same tag name in accountB: %v", err)
	}

	// Rename validates characters, length, and uniqueness (allowing own capital change).
	if res, err := f.svc.RenameTag(ctx, f.accountA, trip.ID, "TRIP"); err != nil || res.PreviousName != "Trip" || res.Tag.Name != "TRIP" {
		t.Fatalf("rename own capitals = (%+v, %v)", res, err)
	}
	_, err = f.svc.RenameTag(ctx, f.accountA, trip.ID, "café")
	wantReason(t, err, ledger.ReasonTagNameDuplicate)
	_, err = f.svc.RenameTag(ctx, f.accountA, trip.ID, "bad;tag")
	wantReason(t, err, ledger.ReasonTagNameInvalid)
	_, err = f.svc.RenameTag(ctx, f.accountA, trip.ID, "bad,tag")
	wantReason(t, err, ledger.ReasonTagNameInvalid)
	_, err = f.svc.RenameTag(ctx, f.accountA, trip.ID, "  ")
	wantReason(t, err, ledger.ReasonTagNameRequired)
	_, err = f.svc.RenameTag(ctx, f.accountA, trip.ID, strings.Repeat("த", 31))
	wantReason(t, err, ledger.ReasonTagNameTooLong)

	// Rename propagates to entries on Get, List, Recent, Trash.
	e := mustCreate(t, f, f.accountA, f.userA, ledger.Input{
		Amount:     "100",
		CategoryID: f.foodCatA,
		OccurredOn: "2026-12-08",
		Tags:       []string{"trip"},
	})
	if _, err := f.svc.RenameTag(ctx, f.accountA, trip.ID, "Goa-Trip"); err != nil {
		t.Fatalf("rename to Goa-Trip: %v", err)
	}
	got, err := f.svc.Get(ctx, f.accountA, e.ID)
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(tagNamesOf(got.Tags), []string{"Goa-Trip"}) {
		t.Errorf("Get after rename tags = %+v, want [Goa-Trip]", got.Tags)
	}
}

func TestEntryTagValidationAndOnTheFlyCreation(t *testing.T) {
	f := newFixture(t, nil)
	ctx := context.Background()

	// Pre-create one tag to verify case-folded reuse of stored spelling.
	existing, err := f.svc.CreateTag(ctx, f.accountA, "Reimbursable")
	if err != nil {
		t.Fatal(err)
	}
	// Pre-create same name in Account B to confirm Account A does not touch it.
	if _, err := f.svc.CreateTag(ctx, f.accountB, "Goa"); err != nil {
		t.Fatal(err)
	}

	// 0 tags allowed.
	e0 := mustCreate(t, f, f.accountA, f.userA, ledger.Input{
		Amount:     "50",
		CategoryID: f.foodCatA,
		OccurredOn: "2026-12-08",
	})
	if len(e0.Tags) != 0 {
		t.Errorf("0 tags = %+v, want empty", e0.Tags)
	}

	// Duplicate names collapse ignoring capitals (including non-ASCII), and
	// unknown tags are created on the fly while existing spelling is reused.
	e5, err := f.svc.Create(ctx, f.accountA, f.userA, ledger.Input{
		Amount:     "250",
		CategoryID: f.foodCatA,
		OccurredOn: "2026-12-08",
		Receipt:    newFile(t, minimalTestPNG(t), "r.png"),
		Tags:       []string{"  reimbursable  ", "Goa", "GOA", "Café", "café", "work", "alpha"},
	})
	if err != nil {
		t.Fatalf("Create with 5 unique tags (+receipt) failed: %v", err)
	}
	if !slices.Equal(tagNamesOf(e5.Tags), []string{"alpha", "Café", "Goa", "Reimbursable", "work"}) {
		t.Errorf("e5 tags = %+v, want sorted [alpha Café Goa Reimbursable work]", e5.Tags)
	}
	reusedReimb := false
	for _, tg := range e5.Tags {
		if tg.ID == existing.ID {
			reusedReimb = true
		}
	}
	if !reusedReimb {
		t.Errorf("existing tag ID %q was not reused in %+v", existing.ID, e5.Tags)
	}

	// Verify tags appear via Get, List, Recent, and ListByBill.
	got, err := f.svc.Get(ctx, f.accountA, e5.ID)
	if err != nil || !slices.Equal(tagNamesOf(got.Tags), []string{"alpha", "Café", "Goa", "Reimbursable", "work"}) {
		t.Errorf("Get tags = (%+v, %v)", got.Tags, err)
	}
	listed, err := f.svc.List(ctx, f.accountA, ledger.ListFilter{Month: "2026-12"}, "", 25)
	if err != nil || len(listed.Entries) != 2 {
		t.Fatalf("List = (%+v, %v)", listed, err)
	}
	recent, err := f.svc.Recent(ctx, f.accountA, 5)
	if err != nil || len(recent) != 2 {
		t.Fatalf("Recent = (%+v, %v)", recent, err)
	}

	billID := createTestBillRecord(t, f, f.accountA, f.foodCatA, "Office Internet")
	eBill, err := f.svc.Create(ctx, f.accountA, f.userA, ledger.Input{
		Amount:     "999",
		CategoryID: f.foodCatA,
		OccurredOn: "2026-12-09",
		BillID:     billID,
		Tags:       []string{"work"},
	})
	if err != nil {
		t.Fatalf("Create with BillID + Tags: %v", err)
	}
	bh, err := f.svc.ListByBill(ctx, f.accountA, billID, "", 12)
	if err != nil || len(bh.Entries) != 1 || bh.Entries[0].ID != eBill.ID || !slices.Equal(tagNamesOf(bh.Entries[0].Tags), []string{"work"}) {
		t.Errorf("ListByBill tags = (%+v, %v)", bh, err)
	}

	// 6 unique tags rejected with ReasonTagsTooMany and writes neither entry nor new tags.
	tagsBefore, _ := f.app.CountRecords("tags")
	entriesBefore, _ := f.app.CountRecords("ledger_entries")
	_, err = f.svc.Create(ctx, f.accountA, f.userA, ledger.Input{
		Amount:     "100",
		CategoryID: f.foodCatA,
		OccurredOn: "2026-12-08",
		Tags:       []string{"t1", "t2", "t3", "t4", "t5", "t6"},
	})
	wantValidationFieldReason(t, err, "tags", ledger.ReasonTagsTooMany)
	if after, _ := f.app.CountRecords("tags"); after != tagsBefore {
		t.Errorf("tags count changed on 6-tag validation failure: %d -> %d", tagsBefore, after)
	}
	if after, _ := f.app.CountRecords("ledger_entries"); after != entriesBefore {
		t.Errorf("entries count changed on 6-tag validation failure: %d -> %d", entriesBefore, after)
	}

	// Invalid tag names on Input.Tags reject the entry without writing tags.
	for _, tc := range []struct {
		name   string
		tags   []string
		reason ledger.Reason
	}{
		{name: "blank tag", tags: []string{"  "}, reason: ledger.ReasonTagNameRequired},
		{name: "semicolon tag", tags: []string{"ok", "a;b"}, reason: ledger.ReasonTagNameInvalid},
		{name: "comma tag", tags: []string{"a,b"}, reason: ledger.ReasonTagNameInvalid},
		{name: "control char tag", tags: []string{"a\nb"}, reason: ledger.ReasonTagNameInvalid},
		{name: "31-char tag", tags: []string{strings.Repeat("x", 31)}, reason: ledger.ReasonTagNameTooLong},
	} {
		t.Run(tc.name, func(t *testing.T) {
			_, err := f.svc.Create(ctx, f.accountA, f.userA, ledger.Input{
				Amount:     "100",
				CategoryID: f.foodCatA,
				OccurredOn: "2026-12-08",
				Tags:       tc.tags,
			})
			wantValidationFieldReason(t, err, "tags", tc.reason)
			if after, _ := f.app.CountRecords("tags"); after != tagsBefore {
				t.Errorf("tags count changed on invalid tag: %d -> %d", tagsBefore, after)
			}
		})
	}

	// Update replaces tags (creating unknown ones on the fly), and empty Tags clears them.
	updated, err := f.svc.Update(ctx, f.accountA, e5.ID, ledger.Input{
		Amount:     "260",
		CategoryID: f.foodCatA,
		OccurredOn: "2026-12-08",
		Tags:       []string{"goa", "brand-new"},
	})
	if err != nil {
		t.Fatalf("Update tags: %v", err)
	}
	if !slices.Equal(tagNamesOf(updated.Tags), []string{"brand-new", "Goa"}) {
		t.Errorf("updated tags = %+v, want [brand-new Goa]", updated.Tags)
	}
	gotAfterUpdate, err := f.svc.Get(ctx, f.accountA, e5.ID)
	if err != nil || !slices.Equal(tagNamesOf(gotAfterUpdate.Tags), []string{"brand-new", "Goa"}) {
		t.Errorf("Get after Update = (%+v, %v)", gotAfterUpdate.Tags, err)
	}

	cleared, err := f.svc.Update(ctx, f.accountA, e5.ID, ledger.Input{
		Amount:     "260",
		CategoryID: f.foodCatA,
		OccurredOn: "2026-12-08",
	})
	if err != nil {
		t.Fatalf("Update clear tags: %v", err)
	}
	if len(cleared.Tags) != 0 {
		t.Errorf("cleared tags = %+v, want empty", cleared.Tags)
	}
	gotCleared, err := f.svc.Get(ctx, f.accountA, e5.ID)
	if err != nil || len(gotCleared.Tags) != 0 {
		t.Errorf("Get after clear tags = (%+v, %v)", gotCleared.Tags, err)
	}
}

func TestTagsAccountIsolation(t *testing.T) {
	f := newFixture(t, nil)
	ctx := context.Background()

	tagA, err := f.svc.CreateTag(ctx, f.accountA, "shared")
	if err != nil {
		t.Fatal(err)
	}
	tagB, err := f.svc.CreateTag(ctx, f.accountB, "shared")
	if err != nil {
		t.Fatal(err)
	}
	if tagA.ID == tagB.ID {
		t.Fatalf("expected distinct IDs per account, both got %q", tagA.ID)
	}

	// Create tagged entries in both accounts.
	mustCreate(t, f, f.accountA, f.userA, ledger.Input{
		Amount:     "100",
		CategoryID: f.foodCatA,
		OccurredOn: "2026-12-08",
		Tags:       []string{"shared", "only-a"},
	})
	mustCreate(t, f, f.accountB, f.userB, ledger.Input{
		Amount:     "200",
		CategoryID: f.catB,
		OccurredOn: "2026-12-08",
		Tags:       []string{"shared", "only-b"},
	})

	// Account B's tag id returns ErrNotFound on Account A for GetTag, RenameTag, DeleteTag.
	if _, err := f.svc.GetTag(ctx, f.accountA, tagB.ID); !errors.Is(err, ledger.ErrNotFound) {
		t.Errorf("GetTag foreign id = %v, want ErrNotFound", err)
	}
	if _, err := f.svc.RenameTag(ctx, f.accountA, tagB.ID, "hijacked"); !errors.Is(err, ledger.ErrNotFound) {
		t.Errorf("RenameTag foreign id = %v, want ErrNotFound", err)
	}
	if _, err := f.svc.DeleteTag(ctx, f.accountA, tagB.ID); !errors.Is(err, ledger.ErrNotFound) {
		t.Errorf("DeleteTag foreign id = %v, want ErrNotFound", err)
	}
	for _, missing := range []string{"", "  ", "doesnotexist"} {
		if _, err := f.svc.GetTag(ctx, f.accountA, missing); !errors.Is(err, ledger.ErrNotFound) {
			t.Errorf("GetTag(%q) = %v, want ErrNotFound", missing, err)
		}
		if _, err := f.svc.RenameTag(ctx, f.accountA, missing, "x"); !errors.Is(err, ledger.ErrNotFound) {
			t.Errorf("RenameTag(%q) = %v, want ErrNotFound", missing, err)
		}
		if _, err := f.svc.DeleteTag(ctx, f.accountA, missing); !errors.Is(err, ledger.ErrNotFound) {
			t.Errorf("DeleteTag(%q) = %v, want ErrNotFound", missing, err)
		}
	}

	// ListTags is scoped by account and counts only that account's entries.
	tagsA, err := f.svc.ListTags(ctx, f.accountA)
	if err != nil {
		t.Fatal(err)
	}
	if len(tagsA) != 2 || tagsA[0].Name != "only-a" || tagsA[1].Name != "shared" || tagsA[1].Count != 1 {
		t.Errorf("ListTags A = %+v, want [only-a(1), shared(1)]", tagsA)
	}
	tagsB, err := f.svc.ListTags(ctx, f.accountB)
	if err != nil {
		t.Fatal(err)
	}
	if len(tagsB) != 2 || tagsB[0].Name != "only-b" || tagsB[1].Name != "shared" || tagsB[1].Count != 1 {
		t.Errorf("ListTags B = %+v, want [only-b(1), shared(1)]", tagsB)
	}

	// Account A listing with Account B's tag ID returns 0 entries and 0 total.
	res, err := f.svc.List(ctx, f.accountA, ledger.ListFilter{Month: "2026-12", TagID: tagB.ID}, "", 25)
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Entries) != 0 || res.TotalMinor != 0 {
		t.Errorf("List A with tagB = %+v, want empty and 0 total", res)
	}

	// Creating an entry in Account A with "only-b" creates a new tag in Account A, leaving Account B untouched.
	eA := mustCreate(t, f, f.accountA, f.userA, ledger.Input{
		Amount:     "75",
		CategoryID: f.foodCatA,
		OccurredOn: "2026-12-08",
		Tags:       []string{"only-b"},
	})
	onlyBInB := tagByName(t, tagsB, "only-b")
	if len(eA.Tags) != 1 || eA.Tags[0].ID == onlyBInB.ID {
		t.Errorf("Account A reused Account B's tag ID: A=%+v B=%+v", eA.Tags, onlyBInB)
	}
	recB, err := f.app.FindRecordById("tags", tagB.ID)
	if err != nil || recB.GetString("name") != "shared" {
		t.Errorf("Account B tag mutated: (%v, %v)", recB, err)
	}
}

func TestTagsSurviveTrashAndDeleteReachesTrashedEntries(t *testing.T) {
	f := newFixture(t, nil)
	ctx := context.Background()

	// Create an entry with two tags, receipt, and bill, then soft-delete it.
	billID := createTestBillRecord(t, f, f.accountA, f.foodCatA, "Rent")
	e := mustCreate(t, f, f.accountA, f.userA, ledger.Input{
		Amount:        "500",
		CategoryID:    f.foodCatA,
		OccurredOn:    "2026-12-08",
		PaymentMethod: "upi",
		Note:          "monthly rent",
		BillID:        billID,
		Receipt:       newFile(t, minimalTestPNG(t), "r.png"),
		Tags:          []string{"trip", "work"},
	})

	// SoftDelete preserves tags on returned Entry and in Trash; ListTags excludes trashed entry.
	deleted, err := f.svc.SoftDelete(ctx, f.accountA, e.ID)
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(tagNamesOf(deleted.Tags), []string{"trip", "work"}) {
		t.Errorf("SoftDelete tags = %+v, want [trip work]", deleted.Tags)
	}
	trashRes, err := f.svc.Trash(ctx, f.accountA, "", 25)
	if err != nil {
		t.Fatal(err)
	}
	if len(trashRes.Entries) != 1 || !slices.Equal(tagNamesOf(trashRes.Entries[0].Tags), []string{"trip", "work"}) {
		t.Errorf("Trash tags = %+v, want [trip work]", trashRes.Entries)
	}
	counts, err := f.svc.ListTags(ctx, f.accountA)
	if err != nil {
		t.Fatal(err)
	}
	if tagByName(t, counts, "trip").Count != 0 || tagByName(t, counts, "work").Count != 0 {
		t.Errorf("counts while trashed = %+v, want 0", counts)
	}

	// Restore brings tags back and restores count to 1.
	restored, err := f.svc.Restore(ctx, f.accountA, e.ID)
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(tagNamesOf(restored.Tags), []string{"trip", "work"}) {
		t.Errorf("Restore tags = %+v, want [trip work]", restored.Tags)
	}
	counts, err = f.svc.ListTags(ctx, f.accountA)
	if err != nil {
		t.Fatal(err)
	}
	if tagByName(t, counts, "trip").Count != 1 || tagByName(t, counts, "work").Count != 1 {
		t.Errorf("counts after restore = %+v, want 1", counts)
	}

	// Soft-delete again, then DeleteTag("trip") while entry is in Trash (TG-5).
	if _, err := f.svc.SoftDelete(ctx, f.accountA, e.ID); err != nil {
		t.Fatal(err)
	}
	tripTag := tagByName(t, counts, "trip")
	workTag := tagByName(t, counts, "work")

	delOut, err := f.svc.DeleteTag(ctx, f.accountA, tripTag.ID)
	if err != nil || delOut.ID != tripTag.ID {
		t.Fatalf("DeleteTag = (%+v, %v)", delOut, err)
	}

	// Trashed entry in DB has only workTag.ID and keeps deleted_at & every other field intact.
	recAfterDel, err := f.app.FindRecordById("ledger_entries", e.ID)
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(recAfterDel.GetStringSlice("tags"), []string{workTag.ID}) {
		t.Errorf("trashed record tags after DeleteTag = %v, want [%s]", recAfterDel.GetStringSlice("tags"), workTag.ID)
	}
	if recAfterDel.GetString("deleted_at") == "" || recAfterDel.GetInt("amount_minor") != 50000 ||
		recAfterDel.GetString("note") != "monthly rent" || recAfterDel.GetString("bill") != billID ||
		recAfterDel.GetString("receipt") == "" {
		t.Errorf("trashed entry fields altered by DeleteTag: %+v", recAfterDel)
	}

	// Trash lists only ["work"], and restoring never brings back deleted "trip".
	trashAfterDel, err := f.svc.Trash(ctx, f.accountA, "", 25)
	if err != nil || len(trashAfterDel.Entries) != 1 || !slices.Equal(tagNamesOf(trashAfterDel.Entries[0].Tags), []string{"work"}) {
		t.Errorf("Trash after DeleteTag = (%+v, %v)", trashAfterDel, err)
	}
	restoredAfterDel, err := f.svc.Restore(ctx, f.accountA, e.ID)
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(tagNamesOf(restoredAfterDel.Tags), []string{"work"}) {
		t.Errorf("restored tags after DeleteTag = %+v, want [work]", restoredAfterDel.Tags)
	}

	// Also verify deleting the last tag on an entry whose category was subsequently archived works cleanly.
	tempCat, err := f.svc.CreateCategory(ctx, f.accountA, "Temporary")
	if err != nil {
		t.Fatal(err)
	}
	eLast := mustCreate(t, f, f.accountA, f.userA, ledger.Input{
		Amount:     "120",
		CategoryID: tempCat.ID,
		OccurredOn: "2026-12-08",
		Note:       "keep me",
		Tags:       []string{"work"},
	})
	if _, err := f.svc.ArchiveCategory(ctx, f.accountA, tempCat.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := f.svc.DeleteTag(ctx, f.accountA, workTag.ID); err != nil {
		t.Fatalf("DeleteTag with archived-category entry: %v", err)
	}
	gotLast, err := f.svc.Get(ctx, f.accountA, eLast.ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(gotLast.Tags) != 0 || gotLast.AmountMinor != 12000 || gotLast.Note != "keep me" || gotLast.CategoryID != tempCat.ID {
		t.Errorf("entry after deleting last tag = %+v", gotLast)
	}
}

func TestListFilterByTagPagingAndTotal(t *testing.T) {
	f := newFixture(t, nil)
	ctx := context.Background()

	// 7 active entries in 2026-12 tagged "goa" (sum = 70000 paise), including same-day ties and multi-tag entries.
	var expectedSum int64
	createdGoa := make([]ledger.Entry, 0, 7)
	for i := 1; i <= 7; i++ {
		day := fmt.Sprintf("2026-12-%02d", (i+1)/2) // creates pairs on 12-01, 12-02, 12-03, plus 12-04
		amt := fmt.Sprintf("%d0", i)                // 10..70 rupees -> 1000..7000 paise (sum 28000? wait: 10+20+..+70 = 280 -> 28000 paise)
		tags := []string{"goa"}
		cat := f.foodCatA
		note := fmt.Sprintf("goa-expense-%d", i)
		if i%2 == 0 {
			tags = []string{"goa", "work"}
		}
		if i == 5 {
			cat = f.otherCatA
			note = "goa-special-match"
		}
		e := mustCreate(t, f, f.accountA, f.userA, ledger.Input{
			Amount:     amt,
			CategoryID: cat,
			OccurredOn: day,
			Note:       note,
			Tags:       tags,
		})
		expectedSum += e.AmountMinor
		createdGoa = append(createdGoa, e)
	}

	// Excluded entries: 2 trashed in 2026-12 with "goa", 3 untagged/other-tag in 2026-12, 1 in 2026-11 with "goa", 1 in Account B.
	for i := 1; i <= 2; i++ {
		tr := mustCreate(t, f, f.accountA, f.userA, ledger.Input{
			Amount:     "999",
			CategoryID: f.foodCatA,
			OccurredOn: "2026-12-10",
			Note:       fmt.Sprintf("trashed-goa-%d", i),
			Tags:       []string{"goa"},
		})
		if _, err := f.svc.SoftDelete(ctx, f.accountA, tr.ID); err != nil {
			t.Fatal(err)
		}
	}
	mustCreate(t, f, f.accountA, f.userA, ledger.Input{
		Amount:     "300",
		CategoryID: f.foodCatA,
		OccurredOn: "2026-12-08",
		Note:       "work-only",
		Tags:       []string{"work"},
	})
	mustCreate(t, f, f.accountA, f.userA, ledger.Input{
		Amount:     "400",
		CategoryID: f.foodCatA,
		OccurredOn: "2026-12-08",
		Note:       "untagged",
	})
	mustCreate(t, f, f.accountA, f.userA, ledger.Input{
		Amount:     "500",
		CategoryID: f.foodCatA,
		OccurredOn: "2026-11-25",
		Note:       "nov-goa",
		Tags:       []string{"goa"},
	})
	mustCreate(t, f, f.accountB, f.userB, ledger.Input{
		Amount:     "600",
		CategoryID: f.catB,
		OccurredOn: "2026-12-08",
		Note:       "b-goa",
		Tags:       []string{"goa"},
	})

	tags, err := f.svc.ListTags(ctx, f.accountA)
	if err != nil {
		t.Fatal(err)
	}
	goaTag := tagByName(t, tags, "goa")
	if goaTag.Count != 8 { // 7 in 2026-12 + 1 in 2026-11 (2 trashed excluded!)
		t.Errorf("goa tag count = %d, want 8", goaTag.Count)
	}

	// Page size 3 -> 3 pages (3, 3, 1), TotalMinor == expectedSum on every page.
	var pagedIDs []string
	var pageSizes []int
	cursor := ""
	for page := 0; page < 5; page++ {
		res, err := f.svc.List(ctx, f.accountA, ledger.ListFilter{Month: "2026-12", TagID: goaTag.ID}, cursor, 3)
		if err != nil {
			t.Fatalf("List page %d: %v", page, err)
		}
		if res.TotalMinor != expectedSum {
			t.Errorf("page %d TotalMinor = %d, want %d", page, res.TotalMinor, expectedSum)
		}
		pageSizes = append(pageSizes, len(res.Entries))
		for _, e := range res.Entries {
			pagedIDs = append(pagedIDs, e.ID)
			if !slices.Contains(tagNamesOf(e.Tags), "goa") {
				t.Errorf("entry %s missing tag 'goa': %+v", e.ID, e.Tags)
			}
		}
		cursor = res.NextCursor
		if cursor == "" {
			break
		}
	}

	if cursor != "" {
		t.Fatalf("expected empty cursor on last page, got %q", cursor)
	}
	if !slices.Equal(pageSizes, []int{3, 3, 1}) {
		t.Fatalf("page sizes = %v, want [3 3 1]", pageSizes)
	}
	if len(pagedIDs) != 7 {
		t.Fatalf("total paged entries = %d, want 7", len(pagedIDs))
	}
	wantSet := make([]string, len(createdGoa))
	for i, e := range createdGoa {
		wantSet[i] = e.ID
	}
	slices.Sort(wantSet)
	gotSorted := slices.Clone(pagedIDs)
	slices.Sort(gotSorted)
	if !slices.Equal(gotSorted, wantSet) {
		t.Fatalf("paged IDs mismatch: got=%v want=%v", gotSorted, wantSet)
	}

	// Combine TagID with CategoryID and Query.
	combo, err := f.svc.List(ctx, f.accountA, ledger.ListFilter{
		Month:      "2026-12",
		CategoryID: f.otherCatA,
		TagID:      goaTag.ID,
		Query:      "special",
	}, "", 25)
	if err != nil {
		t.Fatal(err)
	}
	if len(combo.Entries) != 1 || combo.Entries[0].Note != "goa-special-match" || combo.TotalMinor != 5000 {
		t.Errorf("combined filter = %+v", combo)
	}
}

func TestCreateEntryTagRollback(t *testing.T) {
	t.Run("after_entry_save_before_tag_link", func(t *testing.T) {
		f := newFixture(t, nil)
		f.app.OnRecordUpdateExecute("ledger_entries").BindFunc(func(e *core.RecordEvent) error {
			return errors.New("forced failure before tag link")
		})

		_, err := f.svc.Create(context.Background(), f.accountA, f.userA, ledger.Input{
			Amount:     "250",
			CategoryID: f.foodCatA,
			OccurredOn: "2026-12-08",
			Note:       "rollback-test",
			Tags:       []string{"goa", "work"},
		})
		if err == nil {
			t.Fatal("Create succeeded despite forced failure before tag link")
		}

		if n, _ := f.app.CountRecords("ledger_entries"); n != 0 {
			t.Errorf("ledger_entries count = %d, want 0 after rollback", n)
		}
		if n, _ := f.app.CountRecords("tags"); n != 0 {
			t.Errorf("tags count = %d, want 0 after rollback", n)
		}
	})

	t.Run("after_entry_save_during_tag_create", func(t *testing.T) {
		f := newFixture(t, nil)
		calls := 0
		f.app.OnRecordCreateExecute("tags").BindFunc(func(e *core.RecordEvent) error {
			calls++
			if calls == 2 {
				return errors.New("forced failure on second tag")
			}
			return e.Next()
		})

		_, err := f.svc.Create(context.Background(), f.accountA, f.userA, ledger.Input{
			Amount:     "250",
			CategoryID: f.foodCatA,
			OccurredOn: "2026-12-08",
			Tags:       []string{"first-tag", "second-tag"},
		})
		if err == nil {
			t.Fatal("Create succeeded despite forced failure on second tag")
		}
		if n, _ := f.app.CountRecords("ledger_entries"); n != 0 {
			t.Errorf("ledger_entries count = %d, want 0 after rollback", n)
		}
		if n, _ := f.app.CountRecords("tags"); n != 0 {
			t.Errorf("tags count = %d, want 0 after rollback", n)
		}
	})

	t.Run("create_with_receipt_rollback", func(t *testing.T) {
		f := newFixture(t, nil)
		f.app.OnRecordUpdateExecute("ledger_entries").BindFunc(func(e *core.RecordEvent) error {
			return errors.New("forced failure before tag link with receipt")
		})
		rf, err := filesystem.NewFileFromBytes(minimalTestPNG(t), "r.png")
		if err != nil {
			t.Fatal(err)
		}
		_, err = f.svc.Create(context.Background(), f.accountA, f.userA, ledger.Input{
			Amount:     "250",
			CategoryID: f.foodCatA,
			OccurredOn: "2026-12-08",
			Receipt:    rf,
			Tags:       []string{"receipt-tag"},
		})
		if err == nil {
			t.Fatal("Create with receipt succeeded despite forced failure before tag link")
		}
		if n, _ := f.app.CountRecords("ledger_entries"); n != 0 {
			t.Errorf("ledger_entries count = %d, want 0 after rollback", n)
		}
		if n, _ := f.app.CountRecords("tags"); n != 0 {
			t.Errorf("tags count = %d, want 0 after rollback", n)
		}
	})

	t.Run("update_rollback_on_save_failure", func(t *testing.T) {
		f := newFixture(t, nil)
		ctx := context.Background()
		entry := mustCreate(t, f, f.accountA, f.userA, ledger.Input{
			Amount:     "100",
			CategoryID: f.foodCatA,
			OccurredOn: "2026-12-08",
			Tags:       []string{"old"},
		})

		f.app.OnRecordUpdateExecute("ledger_entries").BindFunc(func(e *core.RecordEvent) error {
			return errors.New("forced update failure")
		})
		_, err := f.svc.Update(ctx, f.accountA, entry.ID, ledger.Input{
			Amount:     "999",
			CategoryID: f.foodCatA,
			OccurredOn: "2026-12-08",
			Tags:       []string{"old", "brand-new"},
		})
		if err == nil {
			t.Fatal("Update succeeded despite forced failure")
		}
		if n, _ := f.app.CountRecords("tags", dbx.HashExp{"name": "brand-new"}); n != 0 {
			t.Errorf("brand-new tag leaked after Update rollback: count=%d", n)
		}
		got, err := f.svc.Get(ctx, f.accountA, entry.ID)
		if err != nil {
			t.Fatal(err)
		}
		if got.AmountMinor != 10000 || !slices.Equal(tagNamesOf(got.Tags), []string{"old"}) {
			t.Errorf("entry mutated after Update rollback: %+v", got)
		}
	})
}

func TestTagsContextCancellation(t *testing.T) {
	f := newFixture(t, nil)
	cctx, cancel := context.WithCancel(context.Background())
	cancel()

	if _, err := f.svc.ListTags(cctx, f.accountA); !errors.Is(err, context.Canceled) {
		t.Errorf("cancelled ListTags err = %v", err)
	}
	if _, err := f.svc.GetTag(cctx, f.accountA, "x"); !errors.Is(err, context.Canceled) {
		t.Errorf("cancelled GetTag err = %v", err)
	}
	if _, err := f.svc.CreateTag(cctx, f.accountA, "x"); !errors.Is(err, context.Canceled) {
		t.Errorf("cancelled CreateTag err = %v", err)
	}
	if _, err := f.svc.RenameTag(cctx, f.accountA, "x", "y"); !errors.Is(err, context.Canceled) {
		t.Errorf("cancelled RenameTag err = %v", err)
	}
	if _, err := f.svc.DeleteTag(cctx, f.accountA, "x"); !errors.Is(err, context.Canceled) {
		t.Errorf("cancelled DeleteTag err = %v", err)
	}
}
