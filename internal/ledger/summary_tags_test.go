package ledger_test

import (
	"context"
	"testing"

	"github.com/vteial/nidhi-seermai/internal/ledger"
)

func TestTagSummaries(t *testing.T) {
	f := newFixture(t, nil)
	ctx := context.Background()
	mk := func(acc, user, amount, date string, tags ...string) ledger.Entry {
		t.Helper()
		e, err := f.svc.Create(ctx, acc, user, ledger.Input{
			Amount: amount, CategoryID: f.foodCatA, OccurredOn: date, Tags: tags,
		})
		if err != nil {
			t.Fatalf("Create: %v", err)
		}
		return e
	}
	mk(f.accountA, f.userA, "100", "2026-12-02", "Trip", "Gift") // 10000 paise under both
	mk(f.accountA, f.userA, "50", "2026-12-03", "Trip")          // 5000
	mk(f.accountA, f.userA, "30", "2026-12-04")                  // untagged
	mk(f.accountA, f.userA, "999", "2026-11-30", "Trip")         // other month
	del := mk(f.accountA, f.userA, "777", "2026-12-05", "Trip")
	if _, err := f.svc.SoftDelete(ctx, f.accountA, del.ID); err != nil {
		t.Fatalf("SoftDelete: %v", err)
	}
	// Another account's tagged spending must not leak in.
	catB := f.catB
	if _, err := f.svc.Create(ctx, f.accountB, f.userB, ledger.Input{
		Amount: "5000", CategoryID: catB, OccurredOn: "2026-12-06", Tags: []string{"Trip"},
	}); err != nil {
		t.Fatalf("Create B: %v", err)
	}

	rows, err := f.svc.TagSummaries(ctx, f.accountA, "2026-12")
	if err != nil {
		t.Fatalf("TagSummaries: %v", err)
	}
	if len(rows) != 2 {
		t.Fatalf("rows = %+v, want Trip and Gift only", rows)
	}
	if rows[0].TagName != "Trip" || rows[0].TotalMinor != 15000 || rows[0].Count != 2 {
		t.Errorf("row 0 = %+v, want Trip 15000 x2", rows[0])
	}
	if rows[1].TagName != "Gift" || rows[1].TotalMinor != 10000 || rows[1].Count != 1 {
		t.Errorf("row 1 = %+v, want Gift 10000 x1 (multi-tag entry counted under each tag)", rows[1])
	}

	// TT-2 guard: the rows are not additive. The 10000-paise entry is in both
	// rows, so their sum exceeds the month total.
	sum, err := f.svc.Summary(ctx, f.accountA, "2026-12")
	if err != nil {
		t.Fatalf("Summary: %v", err)
	}
	var rowSum int64
	for _, r := range rows {
		rowSum += r.TotalMinor
	}
	if sum.TotalMinor != 18000 {
		t.Fatalf("month total = %d, want 18000", sum.TotalMinor)
	}
	if rowSum == sum.TotalMinor {
		t.Errorf("by-tag rows sum to the month total (%d); they must not (TT-2)", rowSum)
	}

	empty, err := f.svc.TagSummaries(ctx, f.accountA, "2026-10")
	if err != nil {
		t.Fatalf("TagSummaries empty: %v", err)
	}
	if len(empty) != 0 {
		t.Errorf("empty month rows = %+v, want none", empty)
	}
}
