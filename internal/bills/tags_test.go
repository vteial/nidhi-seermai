package bills_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/pocketbase/pocketbase/core"
	"github.com/vteial/nidhi-seermai/internal/bills"
	"github.com/vteial/nidhi-seermai/internal/ledger"
)

func tagBillInput(f fixture, name string) bills.Input {
	return bills.Input{
		Name:       name,
		Amount:     "100",
		CategoryID: f.billsCatA,
		Cycle:      bills.CycleMonthly,
		DueDate:    "2026-12-20",
	}
}

func countRows(t *testing.T, app core.App, table string) int {
	t.Helper()
	var n int
	if err := app.DB().Select("COUNT(*)").From(table).Row(&n); err != nil {
		t.Fatalf("count %s: %v", table, err)
	}
	return n
}

// saveWithTags mirrors the UI handler: resolve tag names and save the bill in
// one transaction on a Service built on the transaction app.
func saveWithTags(t *testing.T, f fixture, id string, in bills.Input, names []string) (bills.Bill, error) {
	var out bills.Bill
	err := f.app.RunInTransaction(func(tx core.App) error {
		tags, err := ledger.New(tx, istLoc(t)).ResolveTags(context.Background(), f.accountA, names)
		if err != nil {
			return err
		}
		in.TagIDs = make([]string, len(tags))
		for i, tg := range tags {
			in.TagIDs[i] = tg.ID
		}
		svc := bills.New(tx, istLoc(t), func() time.Time { return time.Date(2026, time.December, 6, 10, 0, 0, 0, istLoc(t)) })
		if id == "" {
			out, err = svc.Create(context.Background(), f.accountA, in)
		} else {
			out, err = svc.Update(context.Background(), f.accountA, id, in)
		}
		return err
	})
	return out, err
}

func tagNames(tags []bills.Tag) []string {
	out := make([]string, len(tags))
	for i, tg := range tags {
		out[i] = tg.Name
	}
	return out
}

func equalStrings(a, b []string) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

func TestBillDefaultTagsCreateReadOrder(t *testing.T) {
	f := newFixture(t, nil)
	ctx := context.Background()
	created, err := saveWithTags(t, f, "", tagBillInput(f, "Internet"), []string{"reimbursable", "Office"})
	if err != nil {
		t.Fatalf("create with tags: %v", err)
	}
	want := []string{"Office", "reimbursable"}
	if !equalStrings(tagNames(created.Tags), want) {
		t.Errorf("created tags = %v, want %v", tagNames(created.Tags), want)
	}
	got, err := f.svc.Get(ctx, f.accountA, created.ID)
	if err != nil {
		t.Fatalf("Get: %v", err)
	}
	if !equalStrings(tagNames(got.Tags), want) {
		t.Errorf("Get tags = %v, want %v", tagNames(got.Tags), want)
	}
	plain, err := f.svc.Create(ctx, f.accountA, tagBillInput(f, "Plain"))
	if err != nil {
		t.Fatalf("create without tags: %v", err)
	}
	if len(plain.Tags) != 0 {
		t.Errorf("plain bill tags = %v, want none", plain.Tags)
	}
}

func TestBillDefaultTagsResolveCreatesAndReuses(t *testing.T) {
	f := newFixture(t, nil)
	if _, err := saveWithTags(t, f, "", tagBillInput(f, "First"), []string{"Office"}); err != nil {
		t.Fatalf("first: %v", err)
	}
	before := countRows(t, f.app, "tags")
	b, err := saveWithTags(t, f, "", tagBillInput(f, "Second"), []string{"OFFICE", "brand new"})
	if err != nil {
		t.Fatalf("second: %v", err)
	}
	if got := countRows(t, f.app, "tags"); got != before+1 {
		t.Errorf("tags after = %d, want %d (only brand new created)", got, before+1)
	}
	if want := []string{"brand new", "Office"}; !equalStrings(tagNames(b.Tags), want) {
		t.Errorf("tags = %v, want %v (stored spelling reused)", tagNames(b.Tags), want)
	}
}

func TestBillDefaultTagsInvalidCreatesNothing(t *testing.T) {
	f := newFixture(t, nil)
	long := "abcdefghijklmnopqrstuvwxyz01234" // 31 runes
	cases := map[string][]string{
		"six":       {"a", "b", "c", "d", "e", "f"},
		"too long":  {"ok", long},
		"comma":     {"a;b"},
		"semicolon": {"x", "a;b"},
	}
	for name, names := range cases {
		t.Run(name, func(t *testing.T) {
			tagsBefore, billsBefore := countRows(t, f.app, "tags"), countRows(t, f.app, "recurring_bills")
			_, err := saveWithTags(t, f, "", tagBillInput(f, "Bad"), names)
			var ve *ledger.ValidationError
			if !errors.As(err, &ve) {
				t.Fatalf("err = %v, want *ledger.ValidationError", err)
			}
			if tagsAfter, billsAfter := countRows(t, f.app, "tags"), countRows(t, f.app, "recurring_bills"); tagsAfter != tagsBefore || billsAfter != billsBefore {
				t.Errorf("tags %d->%d, bills %d->%d, want unchanged", tagsBefore, tagsAfter, billsBefore, billsAfter)
			}
		})
	}
	// Reasons match the entry rules.
	_, err := saveWithTags(t, f, "", tagBillInput(f, "Bad"), []string{"a", "b", "c", "d", "e", "f"})
	var ve *ledger.ValidationError
	if !errors.As(err, &ve) || ve.Fields[0].Field != "tags" || ve.Fields[0].Reason != ledger.ReasonTagsTooMany {
		t.Errorf("six tags err = %v, want tags_too_many", err)
	}
	_, err = saveWithTags(t, f, "", tagBillInput(f, "Bad"), []string{long})
	if !errors.As(err, &ve) || ve.Fields[0].Reason != ledger.ReasonTagNameTooLong {
		t.Errorf("long tag err = %v, want tag_name_too_long", err)
	}
}

func TestBillDefaultTagsInvalidBillCreatesNoTag(t *testing.T) {
	f := newFixture(t, nil)
	tagsBefore, billsBefore := countRows(t, f.app, "tags"), countRows(t, f.app, "recurring_bills")
	in := tagBillInput(f, "")
	_, err := saveWithTags(t, f, "", in, []string{"would-be-new"})
	var ve *bills.ValidationError
	if !errors.As(err, &ve) {
		t.Fatalf("err = %v, want *bills.ValidationError", err)
	}
	if tagsAfter, billsAfter := countRows(t, f.app, "tags"), countRows(t, f.app, "recurring_bills"); tagsAfter != tagsBefore || billsAfter != billsBefore {
		t.Errorf("tags %d->%d, bills %d->%d, want unchanged after invalid bill", tagsBefore, tagsAfter, billsBefore, billsAfter)
	}
}

func TestBillDefaultTagsUpdateChangesKeepsClears(t *testing.T) {
	f := newFixture(t, nil)
	ctx := context.Background()
	created, err := saveWithTags(t, f, "", tagBillInput(f, "Internet"), []string{"office", "reimbursable"})
	if err != nil {
		t.Fatalf("create: %v", err)
	}

	// nil TagIDs keeps the tags.
	in := tagBillInput(f, "Internet renamed")
	updated, err := f.svc.Update(ctx, f.accountA, created.ID, in)
	if err != nil {
		t.Fatalf("update keep: %v", err)
	}
	if want := []string{"office", "reimbursable"}; !equalStrings(tagNames(updated.Tags), want) {
		t.Errorf("kept tags = %v, want %v", tagNames(updated.Tags), want)
	}
	got, _ := f.svc.Get(ctx, f.accountA, created.ID)
	if len(got.Tags) != 2 {
		t.Errorf("Get after keep = %v, want 2 tags", got.Tags)
	}

	// Changing replaces them.
	changed, err := saveWithTags(t, f, created.ID, in, []string{"home"})
	if err != nil {
		t.Fatalf("update change: %v", err)
	}
	if want := []string{"home"}; !equalStrings(tagNames(changed.Tags), want) {
		t.Errorf("changed tags = %v, want %v", tagNames(changed.Tags), want)
	}

	// An explicit empty list clears them.
	in.TagIDs = []string{}
	cleared, err := f.svc.Update(ctx, f.accountA, created.ID, in)
	if err != nil {
		t.Fatalf("update clear: %v", err)
	}
	if len(cleared.Tags) != 0 {
		t.Errorf("cleared tags = %v, want none", cleared.Tags)
	}
	got, _ = f.svc.Get(ctx, f.accountA, created.ID)
	if len(got.Tags) != 0 {
		t.Errorf("Get after clear = %v, want none", got.Tags)
	}
}

func TestBillDefaultTagsForeignOrUnknownIDRefused(t *testing.T) {
	f := newFixture(t, nil)
	ctx := context.Background()
	tagCol, _ := f.app.FindCollectionByNameOrId("tags")
	foreign := core.NewRecord(tagCol)
	foreign.Set("account", f.accountB)
	foreign.Set("name", "theirs")
	if err := f.app.Save(foreign); err != nil {
		t.Fatalf("save foreign tag: %v", err)
	}
	billsBefore := countRows(t, f.app, "recurring_bills")
	in := tagBillInput(f, "Sneaky")
	for _, ids := range [][]string{{foreign.Id}, {"nosuchtagid00000"}, {""}} {
		in.TagIDs = ids
		if _, err := f.svc.Create(ctx, f.accountA, in); !errors.Is(err, bills.ErrNotFound) {
			t.Errorf("Create with ids %v err = %v, want ErrNotFound", ids, err)
		}
	}
	if got := countRows(t, f.app, "recurring_bills"); got != billsBefore {
		t.Errorf("bills = %d, want %d", got, billsBefore)
	}
	ok, err := f.svc.Create(ctx, f.accountA, tagBillInput(f, "Fine"))
	if err != nil {
		t.Fatalf("create fine: %v", err)
	}
	in.TagIDs = []string{foreign.Id}
	if _, err := f.svc.Update(ctx, f.accountA, ok.ID, in); !errors.Is(err, bills.ErrNotFound) {
		t.Errorf("Update with foreign id err = %v, want ErrNotFound", err)
	}
	got, _ := f.svc.Get(ctx, f.accountA, ok.ID)
	if len(got.Tags) != 0 {
		t.Errorf("tags after refused update = %v, want none", got.Tags)
	}
}

func TestBillDefaultTagsListReturnsEachBillsTags(t *testing.T) {
	f := newFixture(t, nil)
	ctx := context.Background()
	a, _ := saveWithTags(t, f, "", tagBillInput(f, "A bill"), []string{"zeta", "Alpha"})
	b, _ := saveWithTags(t, f, "", tagBillInput(f, "B bill"), []string{"alpha"})
	c, err := f.svc.Create(ctx, f.accountA, tagBillInput(f, "C bill"))
	if err != nil {
		t.Fatalf("create c: %v", err)
	}
	deleted, _ := saveWithTags(t, f, "", tagBillInput(f, "D deleted"), []string{"zeta"})
	if _, err := f.svc.SoftDelete(ctx, f.accountA, deleted.ID); err != nil {
		t.Fatalf("soft delete: %v", err)
	}
	all, err := f.svc.List(ctx, f.accountA, bills.ListOptions{IncludeDeleted: true})
	if err != nil {
		t.Fatalf("List: %v", err)
	}
	byID := map[string][]string{}
	for _, bl := range all {
		byID[bl.ID] = tagNames(bl.Tags)
	}
	for id, want := range map[string][]string{
		a.ID: {"Alpha", "zeta"}, b.ID: {"Alpha"}, c.ID: {}, deleted.ID: {"zeta"},
	} {
		if !equalStrings(byID[id], want) {
			t.Errorf("bill %s tags = %v, want %v", id, byID[id], want)
		}
	}
}
