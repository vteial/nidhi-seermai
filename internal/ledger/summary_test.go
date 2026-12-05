package ledger_test

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/pocketbase/dbx"
	"github.com/pocketbase/pocketbase/core"
	"github.com/vteial/oorangadi/internal/ledger"
)

func createCategoryForTest(t *testing.T, app core.App, accountID, name string, archived bool) string {
	t.Helper()
	col, err := app.FindCollectionByNameOrId("categories")
	if err != nil {
		t.Fatalf("find categories collection: %v", err)
	}
	rec := core.NewRecord(col)
	rec.Set("account", accountID)
	rec.Set("name", name)
	rec.Set("archived", archived)
	if err := app.Save(rec); err != nil {
		t.Fatalf("save category %q: %v", name, err)
	}
	return rec.Id
}

func TestSummaryTotalsMatchLedgerAndCategorySum(t *testing.T) {
	f := newFixture(t, nil)
	ctx := context.Background()

	transRec, err := f.app.FindFirstRecordByFilter("categories", "account = {:acc} && name = 'Transport'", dbx.Params{"acc": f.accountA})
	if err != nil {
		t.Fatalf("find Transport: %v", err)
	}
	healthRec, err := f.app.FindFirstRecordByFilter("categories", "account = {:acc} && name = 'Health'", dbx.Params{"acc": f.accountA})
	if err != nil {
		t.Fatalf("find Health: %v", err)
	}

	// Create entries across active categories, plus one category that will later be archived.
	legacyCatID := createCategoryForTest(t, f.app, f.accountA, "Legacy Travel", false)

	inputs := []ledger.Input{
		{Amount: "6200", CategoryID: f.foodCatA, OccurredOn: "2026-12-03"},
		{Amount: "800", CategoryID: transRec.Id, OccurredOn: "2026-12-04"},
		{Amount: "620", CategoryID: transRec.Id, OccurredOn: "2026-12-05"},
		{Amount: "500", CategoryID: legacyCatID, OccurredOn: "2026-12-06"},
		{Amount: "500", CategoryID: healthRec.Id, OccurredOn: "2026-12-07"},
	}
	for _, in := range inputs {
		if _, err := f.svc.Create(ctx, f.accountA, f.userA, in); err != nil {
			t.Fatalf("Create(%+v) failed: %v", in, err)
		}
	}

	// Archive Legacy Travel after creating its expense; Summary must still list it by name.
	legacyRec, err := f.app.FindRecordById("categories", legacyCatID)
	if err != nil {
		t.Fatalf("find Legacy Travel: %v", err)
	}
	legacyRec.Set("archived", true)
	if err := f.app.Save(legacyRec); err != nil {
		t.Fatalf("archive Legacy Travel: %v", err)
	}

	// Soft-deleted entry must be excluded from Summary.
	deletedEntry, err := f.svc.Create(ctx, f.accountA, f.userA, ledger.Input{
		Amount:     "9999",
		CategoryID: f.otherCatA,
		OccurredOn: "2026-12-10",
	})
	if err != nil {
		t.Fatalf("Create to-delete entry: %v", err)
	}
	if _, err := f.svc.SoftDelete(ctx, f.accountA, deletedEntry.ID); err != nil {
		t.Fatalf("SoftDelete: %v", err)
	}

	// Account B entry in same month must be excluded from Account A's Summary.
	if _, err := f.svc.Create(ctx, f.accountB, f.userB, ledger.Input{
		Amount:     "5000",
		CategoryID: f.catB,
		OccurredOn: "2026-12-08",
	}); err != nil {
		t.Fatalf("Create Account B: %v", err)
	}

	sum, err := f.svc.Summary(ctx, f.accountA, "2026-12")
	if err != nil {
		t.Fatalf("Summary failed: %v", err)
	}
	ledgerRes, err := f.svc.List(ctx, f.accountA, ledger.ListFilter{Month: "2026-12"}, "", 25)
	if err != nil {
		t.Fatalf("List failed: %v", err)
	}

	// Expected total: 6200 + 1420 + 500 + 500 = ₹8,620 = 862000 paise.
	const wantTotal int64 = 862000
	if sum.TotalMinor != wantTotal {
		t.Fatalf("Summary.TotalMinor = %d, want %d", sum.TotalMinor, wantTotal)
	}
	if sum.Count != 5 {
		t.Errorf("Summary.Count = %d, want 5", sum.Count)
	}
	if sum.TotalMinor != ledgerRes.TotalMinor {
		t.Errorf("Summary.TotalMinor (%d) != List.TotalMinor (%d)", sum.TotalMinor, ledgerRes.TotalMinor)
	}

	// Incoming ledger_entries row (direction=in) must be excluded from Summary (out only).
	leCol, _ := f.app.FindCollectionByNameOrId("ledger_entries")
	inRec := core.NewRecord(leCol)
	inRec.Set("account", f.accountA)
	inRec.Set("direction", "in")
	inRec.Set("amount_minor", 750000)
	inRec.Set("currency", "INR")
	inRec.Set("category", f.otherCatA)
	inRec.Set("occurred_on", "2026-12-09 00:00:00.000Z")
	inRec.Set("created_by", f.userA)
	if err := f.app.Save(inRec); err != nil {
		t.Fatalf("save direction=in record: %v", err)
	}
	sumAfterIn, err := f.svc.Summary(ctx, f.accountA, "2026-12")
	if err != nil {
		t.Fatalf("Summary after direction=in failed: %v", err)
	}
	if sumAfterIn.TotalMinor != wantTotal || sumAfterIn.Count != 5 {
		t.Errorf("Summary with direction=in row = (total %d, count %d), want (%d, 5)", sumAfterIn.TotalMinor, sumAfterIn.Count, wantTotal)
	}

	var catSum int64
	for _, c := range sum.Categories {
		catSum += c.TotalMinor
	}
	if catSum != sum.TotalMinor {
		t.Errorf("sum of category totals (%d) != Summary.TotalMinor (%d)", catSum, sum.TotalMinor)
	}

	// Sorted by TotalMinor DESC, then Name ASC:
	// 1. Food & Dining (620000), 2. Transport (142000), 3. Health (50000), 4. Legacy Travel (50000) [archived]
	if len(sum.Categories) != 4 {
		t.Fatalf("len(Categories) = %d, want 4 (%+v)", len(sum.Categories), sum.Categories)
	}
	wantOrder := []struct {
		id    string
		name  string
		total int64
	}{
		{f.foodCatA, "Food & Dining", 620000},
		{transRec.Id, "Transport", 142000},
		{healthRec.Id, "Health", 50000},
		{legacyCatID, "Legacy Travel", 50000},
	}
	for i, w := range wantOrder {
		got := sum.Categories[i]
		if got.CategoryID != w.id || got.CategoryName != w.name || got.TotalMinor != w.total {
			t.Errorf("Categories[%d] = %+v, want {ID:%s Name:%s Total:%d}", i, got, w.id, w.name, w.total)
		}
	}
}

func TestSummaryPercentRounding(t *testing.T) {
	t.Run("one third and two thirds", func(t *testing.T) {
		f := newFixture(t, nil)
		ctx := context.Background()
		cat1 := f.foodCatA
		cat2 := f.otherCatA

		if _, err := f.svc.Create(ctx, f.accountA, f.userA, ledger.Input{Amount: "1", CategoryID: cat1, OccurredOn: "2026-10-01"}); err != nil {
			t.Fatalf("create 1/3: %v", err)
		}
		if _, err := f.svc.Create(ctx, f.accountA, f.userA, ledger.Input{Amount: "2", CategoryID: cat2, OccurredOn: "2026-10-01"}); err != nil {
			t.Fatalf("create 2/3: %v", err)
		}

		sum, err := f.svc.Summary(ctx, f.accountA, "2026-10")
		if err != nil {
			t.Fatalf("Summary: %v", err)
		}
		if len(sum.Categories) != 2 {
			t.Fatalf("len = %d, want 2", len(sum.Categories))
		}
		if sum.Categories[0].Percent != 67 || sum.Categories[1].Percent != 33 {
			t.Errorf("percents = [%d, %d], want [67, 33]", sum.Categories[0].Percent, sum.Categories[1].Percent)
		}
	})

	t.Run("half percent 1 of 200 rounds half up to 1", func(t *testing.T) {
		f := newFixture(t, nil)
		ctx := context.Background()
		if _, err := f.svc.Create(ctx, f.accountA, f.userA, ledger.Input{Amount: "199", CategoryID: f.foodCatA, OccurredOn: "2026-11-01"}); err != nil {
			t.Fatalf("create 199: %v", err)
		}
		if _, err := f.svc.Create(ctx, f.accountA, f.userA, ledger.Input{Amount: "1", CategoryID: f.otherCatA, OccurredOn: "2026-11-01"}); err != nil {
			t.Fatalf("create 1: %v", err)
		}

		sum, err := f.svc.Summary(ctx, f.accountA, "2026-11")
		if err != nil {
			t.Fatalf("Summary: %v", err)
		}
		if len(sum.Categories) != 2 {
			t.Fatalf("len = %d, want 2", len(sum.Categories))
		}
		if sum.Categories[0].Percent != 100 || sum.Categories[1].Percent != 1 {
			t.Errorf("percents = [%d, %d], want [100, 1]", sum.Categories[0].Percent, sum.Categories[1].Percent)
		}
	})

	t.Run("less than half percent 1 of 201 rounds down to 0", func(t *testing.T) {
		f := newFixture(t, nil)
		ctx := context.Background()
		if _, err := f.svc.Create(ctx, f.accountA, f.userA, ledger.Input{Amount: "200", CategoryID: f.foodCatA, OccurredOn: "2026-09-01"}); err != nil {
			t.Fatalf("create 200: %v", err)
		}
		if _, err := f.svc.Create(ctx, f.accountA, f.userA, ledger.Input{Amount: "1", CategoryID: f.otherCatA, OccurredOn: "2026-09-01"}); err != nil {
			t.Fatalf("create 1: %v", err)
		}

		sum, err := f.svc.Summary(ctx, f.accountA, "2026-09")
		if err != nil {
			t.Fatalf("Summary: %v", err)
		}
		if sum.Categories[0].Percent != 100 || sum.Categories[1].Percent != 0 {
			t.Errorf("percents = [%d, %d], want [100, 0]", sum.Categories[0].Percent, sum.Categories[1].Percent)
		}
	})

	t.Run("single category equals 100 and empty month has zero total and no rows", func(t *testing.T) {
		f := newFixture(t, nil)
		ctx := context.Background()
		if _, err := f.svc.Create(ctx, f.accountA, f.userA, ledger.Input{Amount: "450", CategoryID: f.foodCatA, OccurredOn: "2026-08-05"}); err != nil {
			t.Fatalf("create single: %v", err)
		}

		single, err := f.svc.Summary(ctx, f.accountA, "2026-08")
		if err != nil {
			t.Fatalf("Summary 2026-08: %v", err)
		}
		if len(single.Categories) != 1 || single.Categories[0].Percent != 100 {
			t.Errorf("single category = %+v, want percent=100", single.Categories)
		}

		empty, err := f.svc.Summary(ctx, f.accountA, "2026-07")
		if err != nil {
			t.Fatalf("Summary 2026-07: %v", err)
		}
		if empty.TotalMinor != 0 || empty.Count != 0 || len(empty.Categories) != 0 {
			t.Errorf("empty month = %+v, want zero total and no category rows", empty)
		}
	})
}

func TestSummaryMonthBoundariesInAppTZAndMonthBounds(t *testing.T) {
	// 2026-11-30 20:00:00 UTC is 2026-12-01 01:30:00 in Asia/Kolkata (+05:30).
	f := newFixture(t, func() time.Time {
		return time.Date(2026, 11, 30, 20, 0, 0, 0, time.UTC)
	})
	ctx := context.Background()

	// Empty DB -> empty MonthBounds.
	boundsEmpty, err := f.svc.MonthBounds(ctx, f.accountA)
	if err != nil {
		t.Fatalf("MonthBounds empty: %v", err)
	}
	if boundsEmpty.Earliest != "" || boundsEmpty.Latest != "" {
		t.Errorf("empty MonthBounds = %+v, want empty strings", boundsEmpty)
	}

	for _, d := range []struct {
		date   string
		amount string
	}{
		{"2026-11-30", "100"},
		{"2026-12-01", "200"},
		{"2026-12-31", "300"},
		{"2027-01-01", "400"},
	} {
		if _, err := f.svc.Create(ctx, f.accountA, f.userA, ledger.Input{
			Amount:     d.amount,
			CategoryID: f.foodCatA,
			OccurredOn: d.date,
		}); err != nil {
			t.Fatalf("Create(%s): %v", d.date, err)
		}
	}

	// Deleted & other-account extreme months must not affect Account A's MonthBounds.
	delOld, err := f.svc.Create(ctx, f.accountA, f.userA, ledger.Input{
		Amount:     "50",
		CategoryID: f.foodCatA,
		OccurredOn: "2024-01-15",
	})
	if err != nil {
		t.Fatalf("Create 2024-01-15: %v", err)
	}
	if _, err := f.svc.SoftDelete(ctx, f.accountA, delOld.ID); err != nil {
		t.Fatalf("SoftDelete 2024-01-15: %v", err)
	}
	if _, err := f.svc.Create(ctx, f.accountB, f.userB, ledger.Input{
		Amount:     "50",
		CategoryID: f.catB,
		OccurredOn: "2029-05-01",
	}); err != nil {
		t.Fatalf("Create Account B 2029-05: %v", err)
	}

	// Empty month argument defaults to CurrentMonth in APP_TZ (2026-12) and captures Dec 1 + Dec 31 only.
	decSum, err := f.svc.Summary(ctx, f.accountA, "")
	if err != nil {
		t.Fatalf("Summary default month: %v", err)
	}
	if decSum.Month != "2026-12" || decSum.TotalMinor != 50000 || decSum.Count != 2 {
		t.Errorf("Summary('') = %+v, want month=2026-12 total=50000 count=2", decSum)
	}

	bounds, err := f.svc.MonthBounds(ctx, f.accountA)
	if err != nil {
		t.Fatalf("MonthBounds: %v", err)
	}
	if bounds.Earliest != "2026-11" || bounds.Latest != "2027-01" {
		t.Errorf("MonthBounds = %+v, want {2026-11, 2027-01}", bounds)
	}

	if _, err := f.svc.Summary(ctx, f.accountA, "2026-13"); !errors.Is(err, ledger.ErrMonthInvalid) {
		t.Errorf("invalid month err = %v, want ErrMonthInvalid", err)
	}

	cctx, cancel := context.WithCancel(ctx)
	cancel()
	if _, err := f.svc.Summary(cctx, f.accountA, "2026-12"); !errors.Is(err, context.Canceled) {
		t.Errorf("cancelled Summary err = %v, want context.Canceled", err)
	}
	if _, err := f.svc.MonthBounds(cctx, f.accountA); !errors.Is(err, context.Canceled) {
		t.Errorf("cancelled MonthBounds err = %v, want context.Canceled", err)
	}
	_ = strings.TrimSpace // keep imports minimal if refactored
}
