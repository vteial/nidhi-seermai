package ledger_test

import (
	"context"
	"database/sql"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/pocketbase/dbx"
	"github.com/pocketbase/pocketbase/core"
	"github.com/vteial/nidhi-seermai/internal/ledger"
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

func TestMonthlyTotals(t *testing.T) {
	f := newFixture(t, nil)
	ctx := context.Background()

	// Seed entries across a 12-month window ending 2024-05 (2023-06 through 2024-05),
	// crossing a year boundary and including leap-day 2024-02-29, plus boundary exclusions.
	for _, in := range []ledger.Input{
		{Amount: "100", CategoryID: f.foodCatA, OccurredOn: "2023-05-31"}, // outside window (before 2023-06)
		{Amount: "250", CategoryID: f.foodCatA, OccurredOn: "2023-06-01"}, // start of window
		{Amount: "400", CategoryID: f.foodCatA, OccurredOn: "2023-12-15"}, // 2023 year-end
		{Amount: "150.50", CategoryID: f.otherCatA, OccurredOn: "2024-01-10"},
		{Amount: "300", CategoryID: f.foodCatA, OccurredOn: "2024-02-29"}, // leap-day February
		{Amount: "50", CategoryID: f.otherCatA, OccurredOn: "2024-02-01"}, // second entry in Feb 2024
		{Amount: "725", CategoryID: f.foodCatA, OccurredOn: "2024-05-31"}, // end of window
		{Amount: "999", CategoryID: f.foodCatA, OccurredOn: "2024-06-01"}, // outside window (after 2024-05)
	} {
		if _, err := f.svc.Create(ctx, f.accountA, f.userA, in); err != nil {
			t.Fatalf("Create(%+v): %v", in, err)
		}
	}

	// Trashed entry inside the window must be excluded.
	trashed, err := f.svc.Create(ctx, f.accountA, f.userA, ledger.Input{
		Amount:     "888",
		CategoryID: f.foodCatA,
		OccurredOn: "2024-03-10",
	})
	if err != nil {
		t.Fatalf("Create trashed: %v", err)
	}
	if _, err := f.svc.SoftDelete(ctx, f.accountA, trashed.ID); err != nil {
		t.Fatalf("SoftDelete: %v", err)
	}

	// Incoming direction=in entry inside the window must be excluded.
	leCol, err := f.app.FindCollectionByNameOrId("ledger_entries")
	if err != nil {
		t.Fatalf("find ledger_entries: %v", err)
	}
	inRec := core.NewRecord(leCol)
	inRec.Set("account", f.accountA)
	inRec.Set("direction", "in")
	inRec.Set("amount_minor", 750000)
	inRec.Set("currency", "INR")
	inRec.Set("category", f.otherCatA)
	inRec.Set("occurred_on", "2024-04-12 00:00:00.000Z")
	inRec.Set("created_by", f.userA)
	if err := f.app.Save(inRec); err != nil {
		t.Fatalf("save direction=in: %v", err)
	}

	// Account B entry inside the same window must never be counted for Account A.
	if _, err := f.svc.Create(ctx, f.accountB, f.userB, ledger.Input{
		Amount:     "5000",
		CategoryID: f.catB,
		OccurredOn: "2024-04-20",
	}); err != nil {
		t.Fatalf("Create Account B: %v", err)
	}

	// Capture SQL queries to prove MonthlyTotals runs ONE grouped query over the window.
	var queries []string
	concDB, ok := f.app.ConcurrentDB().(*dbx.DB)
	if !ok {
		t.Fatalf("ConcurrentDB type = %T, want *dbx.DB", f.app.ConcurrentDB())
	}
	nonconcDB, ok := f.app.NonconcurrentDB().(*dbx.DB)
	if !ok {
		t.Fatalf("NonconcurrentDB type = %T, want *dbx.DB", f.app.NonconcurrentDB())
	}
	origConcLog := concDB.QueryLogFunc
	origNonconcLog := nonconcDB.QueryLogFunc
	logQuery := func(_ context.Context, _ time.Duration, q string, _ *sql.Rows, _ error) {
		queries = append(queries, q)
	}
	concDB.QueryLogFunc = logQuery
	nonconcDB.QueryLogFunc = logQuery
	defer func() {
		concDB.QueryLogFunc = origConcLog
		nonconcDB.QueryLogFunc = origNonconcLog
	}()

	got, err := f.svc.MonthlyTotals(ctx, f.accountA, "2024-05", 12)
	if err != nil {
		t.Fatalf("MonthlyTotals: %v", err)
	}

	concDB.QueryLogFunc = origConcLog
	nonconcDB.QueryLogFunc = origNonconcLog

	if len(queries) != 1 {
		t.Fatalf("MonthlyTotals executed %d queries, want exactly 1: %v", len(queries), queries)
	}
	upperSQL := strings.ToUpper(queries[0])
	if !strings.Contains(upperSQL, "GROUP BY") {
		t.Errorf("expected single query to use GROUP BY, got: %s", queries[0])
	}

	want := []ledger.MonthTotal{
		{Month: "2023-06", TotalMinor: 25000, Count: 1},
		{Month: "2023-07", TotalMinor: 0, Count: 0},
		{Month: "2023-08", TotalMinor: 0, Count: 0},
		{Month: "2023-09", TotalMinor: 0, Count: 0},
		{Month: "2023-10", TotalMinor: 0, Count: 0},
		{Month: "2023-11", TotalMinor: 0, Count: 0},
		{Month: "2023-12", TotalMinor: 40000, Count: 1},
		{Month: "2024-01", TotalMinor: 15050, Count: 1},
		{Month: "2024-02", TotalMinor: 35000, Count: 2},
		{Month: "2024-03", TotalMinor: 0, Count: 0}, // trashed entry excluded
		{Month: "2024-04", TotalMinor: 0, Count: 0}, // direction=in and account B excluded
		{Month: "2024-05", TotalMinor: 72500, Count: 1},
	}
	if len(got) != len(want) {
		t.Fatalf("len(MonthlyTotals) = %d, want %d", len(got), len(want))
	}
	for i := range want {
		if got[i] != want[i] {
			t.Errorf("MonthlyTotals[%d] = %+v, want %+v", i, got[i], want[i])
		}
	}

	// Verify Account B still sees its own entry and does not see Account A's.
	gotB, err := f.svc.MonthlyTotals(ctx, f.accountB, "2024-05", 12)
	if err != nil {
		t.Fatalf("MonthlyTotals accountB: %v", err)
	}
	for _, mt := range gotB {
		wantMinor := int64(0)
		wantCount := 0
		if mt.Month == "2024-04" {
			wantMinor = 500000
			wantCount = 1
		}
		if mt.TotalMinor != wantMinor || mt.Count != wantCount {
			t.Errorf("accountB %s = %+v, want total=%d count=%d", mt.Month, mt, wantMinor, wantCount)
		}
	}

	// Invalid endMonth returns ReasonMonthInvalid.
	for _, bad := range []string{"", "2024-13", "2024-00", "2024-5", "not-a-month"} {
		if _, err := f.svc.MonthlyTotals(ctx, f.accountA, bad, 12); !errors.Is(err, ledger.ErrMonthInvalid) {
			t.Errorf("MonthlyTotals(%q) err = %v, want ErrMonthInvalid", bad, err)
		}
	}

	cctx, cancel := context.WithCancel(ctx)
	cancel()
	if _, err := f.svc.MonthlyTotals(cctx, f.accountA, "2024-05", 12); !errors.Is(err, context.Canceled) {
		t.Errorf("cancelled MonthlyTotals err = %v, want context.Canceled", err)
	}
}

func TestSummaryRangeProjectAndTagParityAndBounds(t *testing.T) {
	f := newFixture(t, nil)
	ctx := context.Background()

	transRec, err := f.app.FindFirstRecordByFilter("categories", "account = {:acc} && name = 'Transport'", dbx.Params{"acc": f.accountA})
	if err != nil {
		t.Fatalf("find Transport: %v", err)
	}
	projA, err := f.svc.CreateProject(ctx, f.accountA, ledger.ProjectInput{Name: "Renovation"})
	if err != nil {
		t.Fatalf("CreateProject A: %v", err)
	}
	projB, err := f.svc.CreateProject(ctx, f.accountB, ledger.ProjectInput{Name: "Foreign Project"})
	if err != nil {
		t.Fatalf("CreateProject B: %v", err)
	}

	mk := func(acc, user, cat, amount, date, project string, tags ...string) ledger.Entry {
		t.Helper()
		e, err := f.svc.Create(ctx, acc, user, ledger.Input{
			Amount: amount, CategoryID: cat, OccurredOn: date, ProjectID: project, Tags: tags,
		})
		if err != nil {
			t.Fatalf("Create(%s %s): %v", date, amount, err)
		}
		return e
	}

	// Range [2026-04-01, 2026-06-15]: boundary exclusions on 2026-03-31 and 2026-06-16.
	mk(f.accountA, f.userA, f.foodCatA, "900", "2026-03-31", projA.ID, "Trip") // before from
	mk(f.accountA, f.userA, f.foodCatA, "100", "2026-04-01", projA.ID, "Trip", "Food")
	mk(f.accountA, f.userA, transRec.Id, "250.50", "2026-05-10", "", "Trip")
	mk(f.accountA, f.userA, f.otherCatA, "49.50", "2026-06-15", projA.ID)      // on to (inclusive)
	mk(f.accountA, f.userA, f.foodCatA, "800", "2026-06-16", projA.ID, "Trip") // after to

	// Soft-deleted entry inside range must be excluded.
	del := mk(f.accountA, f.userA, f.foodCatA, "777", "2026-05-12", projA.ID, "Trip")
	if _, err := f.svc.SoftDelete(ctx, f.accountA, del.ID); err != nil {
		t.Fatalf("SoftDelete: %v", err)
	}

	// Incoming direction=in entry inside range must be excluded.
	leCol, err := f.app.FindCollectionByNameOrId("ledger_entries")
	if err != nil {
		t.Fatalf("find ledger_entries: %v", err)
	}
	inRec := core.NewRecord(leCol)
	inRec.Set("account", f.accountA)
	inRec.Set("direction", "in")
	inRec.Set("amount_minor", 500000)
	inRec.Set("currency", "INR")
	inRec.Set("category", f.foodCatA)
	inRec.Set("project", projA.ID)
	inRec.Set("occurred_on", "2026-05-01 00:00:00.000Z")
	inRec.Set("created_by", f.userA)
	if err := f.app.Save(inRec); err != nil {
		t.Fatalf("save direction=in: %v", err)
	}

	// Account B entry inside same range must never appear in Account A.
	mk(f.accountB, f.userB, f.catB, "6000", "2026-05-05", projB.ID, "ForeignTag")

	from, to := "2026-04-01", "2026-06-15"
	sum, err := f.svc.SummaryRange(ctx, f.accountA, from, to)
	if err != nil {
		t.Fatalf("SummaryRange: %v", err)
	}
	listRes, err := f.svc.List(ctx, f.accountA, ledger.ListFilter{From: from, To: to}, "", 50)
	if err != nil {
		t.Fatalf("List: %v", err)
	}

	const wantTotal int64 = 40000 // 100 + 250.50 + 49.50 = ₹400.00
	if sum.From != from || sum.To != to || sum.TotalMinor != wantTotal || sum.Count != 3 {
		t.Fatalf("SummaryRange = %+v, want from=%s to=%s total=%d count=3", sum, from, to, wantTotal)
	}
	if sum.TotalMinor != listRes.TotalMinor || sum.Count != listRes.Count {
		t.Errorf("SummaryRange (%d, %d) != List (%d, %d)", sum.TotalMinor, sum.Count, listRes.TotalMinor, listRes.Count)
	}
	var catSum int64
	for _, c := range sum.Categories {
		catSum += c.TotalMinor
		catList, err := f.svc.List(ctx, f.accountA, ledger.ListFilter{From: from, To: to, CategoryID: c.CategoryID}, "", 50)
		if err != nil {
			t.Fatalf("List cat %s: %v", c.CategoryID, err)
		}
		if c.TotalMinor != catList.TotalMinor || c.Count != catList.Count {
			t.Errorf("category %s (%d, %d) != List (%d, %d)", c.CategoryName, c.TotalMinor, c.Count, catList.TotalMinor, catList.Count)
		}
	}
	if catSum != sum.TotalMinor {
		t.Errorf("category sum %d != TotalMinor %d", catSum, sum.TotalMinor)
	}

	proj, err := f.svc.ProjectSummariesRange(ctx, f.accountA, from, to)
	if err != nil {
		t.Fatalf("ProjectSummariesRange: %v", err)
	}
	if len(proj.Rows) != 1 || proj.Rows[0].ProjectID != projA.ID || proj.Rows[0].TotalMinor != 14950 || proj.Rows[0].Count != 2 {
		t.Errorf("ProjectSummariesRange rows = %+v", proj.Rows)
	}
	if proj.None.TotalMinor != 25050 || proj.None.Count != 1 {
		t.Errorf("ProjectSummariesRange None = %+v", proj.None)
	}
	if proj.Rows[0].TotalMinor+proj.None.TotalMinor != sum.TotalMinor {
		t.Errorf("projects + None != TotalMinor")
	}

	tags, err := f.svc.TagSummariesRange(ctx, f.accountA, from, to)
	if err != nil {
		t.Fatalf("TagSummariesRange: %v", err)
	}
	if len(tags) != 2 || tags[0].TagName != "Trip" || tags[0].TotalMinor != 35050 || tags[0].Count != 2 || tags[1].TagName != "Food" || tags[1].TotalMinor != 10000 {
		t.Errorf("TagSummariesRange = %+v", tags)
	}
	// Tag rows exceed total because of multi-tag entry (10000 counted twice -> 45050 > 40000).
	if tags[0].TotalMinor+tags[1].TotalMinor <= sum.TotalMinor {
		t.Errorf("expected tag sum > total, got %d vs %d", tags[0].TotalMinor+tags[1].TotalMinor, sum.TotalMinor)
	}

	// Empty range returns zeros and no rows.
	emptySum, err := f.svc.SummaryRange(ctx, f.accountA, "2025-01-01", "2025-03-31")
	if err != nil || emptySum.TotalMinor != 0 || emptySum.Count != 0 || len(emptySum.Categories) != 0 {
		t.Errorf("empty SummaryRange = %+v, err=%v", emptySum, err)
	}
	emptyProj, err := f.svc.ProjectSummariesRange(ctx, f.accountA, "2025-01-01", "2025-03-31")
	if err != nil || len(emptyProj.Rows) != 0 || emptyProj.None != (ledger.ProjectMonthNone{}) {
		t.Errorf("empty ProjectSummariesRange = %+v, err=%v", emptyProj, err)
	}
	emptyTags, err := f.svc.TagSummariesRange(ctx, f.accountA, "2025-01-01", "2025-03-31")
	if err != nil || len(emptyTags) != 0 {
		t.Errorf("empty TagSummariesRange = %+v, err=%v", emptyTags, err)
	}

	// Invalid range bounds return typed errors.
	for _, tc := range []struct {
		from, to string
		want     error
	}{
		{"", "2026-06-15", ledger.ErrRangeFromInvalid},
		{"2026-04-01", "", ledger.ErrRangeToInvalid},
		{"2026-02-30", "2026-04-01", ledger.ErrRangeFromInvalid},
		{"2026-04-01", "2026-02-30", ledger.ErrRangeToInvalid},
		{"2026-06-16", "2026-04-01", ledger.ErrRangeOrder},
		{"2023-01-01", "2026-01-01", ledger.ErrRangeTooWide},
	} {
		if _, err := f.svc.SummaryRange(ctx, f.accountA, tc.from, tc.to); !errors.Is(err, tc.want) {
			t.Errorf("SummaryRange(%q, %q) err = %v, want %v", tc.from, tc.to, err, tc.want)
		}
		if _, err := f.svc.ProjectSummariesRange(ctx, f.accountA, tc.from, tc.to); !errors.Is(err, tc.want) {
			t.Errorf("ProjectSummariesRange(%q, %q) err = %v, want %v", tc.from, tc.to, err, tc.want)
		}
		if _, err := f.svc.TagSummariesRange(ctx, f.accountA, tc.from, tc.to); !errors.Is(err, tc.want) {
			t.Errorf("TagSummariesRange(%q, %q) err = %v, want %v", tc.from, tc.to, err, tc.want)
		}
	}

	cctx, cancel := context.WithCancel(ctx)
	cancel()
	if _, err := f.svc.SummaryRange(cctx, f.accountA, from, to); !errors.Is(err, context.Canceled) {
		t.Errorf("cancelled SummaryRange err = %v", err)
	}
	if _, err := f.svc.ProjectSummariesRange(cctx, f.accountA, from, to); !errors.Is(err, context.Canceled) {
		t.Errorf("cancelled ProjectSummariesRange err = %v", err)
	}
	if _, err := f.svc.TagSummariesRange(cctx, f.accountA, from, to); !errors.Is(err, context.Canceled) {
		t.Errorf("cancelled TagSummariesRange err = %v", err)
	}
}

func TestPeriodGrainForRangeCutoffs(t *testing.T) {
	cases := []struct {
		name string
		from string
		to   string
		want ledger.PeriodGrain
	}{
		{"1 day", "2026-12-01", "2026-12-01", ledger.GrainDay},
		{"31 days cut-off", "2026-12-01", "2026-12-31", ledger.GrainDay},
		{"32 days becomes week", "2026-11-30", "2026-12-31", ledger.GrainWeek},
		{"186 days cut-off", "2026-06-29", "2026-12-31", ledger.GrainWeek},
		{"187 days becomes month", "2026-06-28", "2026-12-31", ledger.GrainMonth},
		{"3 years", "2023-01-15", "2026-01-14", ledger.GrainMonth},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got, err := ledger.PeriodGrainForRange(tc.from, tc.to)
			if err != nil {
				t.Fatalf("PeriodGrainForRange(%q, %q): %v", tc.from, tc.to, err)
			}
			if got != tc.want {
				t.Errorf("PeriodGrainForRange(%q, %q) = %q, want %q", tc.from, tc.to, got, tc.want)
			}
		})
	}
}

func TestPeriodTotalsGrainsClippingParityAndIsolation(t *testing.T) {
	f := newFixture(t, nil)
	ctx := context.Background()

	mk := func(acc, usr, cat, amount, day string) {
		t.Helper()
		if _, err := f.svc.Create(ctx, acc, usr, ledger.Input{
			Amount: amount, CategoryID: cat, OccurredOn: day,
		}); err != nil {
			t.Fatalf("Create(%s, %s): %v", amount, day, err)
		}
	}

	// Account A entries across 2023..2026 (with gaps, year boundary, week boundaries, soft-delete, direction=in).
	mk(f.accountA, f.userA, f.foodCatA, "100", "2023-01-20")
	mk(f.accountA, f.userA, f.foodCatA, "250.50", "2024-02-29")
	mk(f.accountA, f.userA, f.foodCatA, "300", "2026-12-03") // Thu
	mk(f.accountA, f.userA, f.foodCatA, "120", "2026-12-06") // Sun (same week as Dec 3)
	mk(f.accountA, f.userA, f.foodCatA, "80", "2026-12-07")  // Mon (next week)
	mk(f.accountA, f.userA, f.foodCatA, "50", "2026-12-31")  // Thu (year boundary)
	mk(f.accountA, f.userA, f.foodCatA, "90", "2027-01-01")  // Fri (same week as Dec 31!)

	// Soft-deleted and direction=in rows must be excluded.
	delEntry, err := f.svc.Create(ctx, f.accountA, f.userA, ledger.Input{
		Amount: "777", CategoryID: f.foodCatA, OccurredOn: "2026-12-04",
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f.svc.SoftDelete(ctx, f.accountA, delEntry.ID); err != nil {
		t.Fatal(err)
	}
	col, _ := f.app.FindCollectionByNameOrId("ledger_entries")
	inRec := core.NewRecord(col)
	inRec.Set("account", f.accountA)
	inRec.Set("direction", "in")
	inRec.Set("amount_minor", 88800)
	inRec.Set("currency", "INR")
	inRec.Set("category", f.foodCatA)
	inRec.Set("occurred_on", "2026-12-05 00:00:00.000Z")
	inRec.Set("created_by", f.userA)
	if err := f.app.Save(inRec); err != nil {
		t.Fatal(err)
	}

	// Account B spending inside all windows must never appear.
	mk(f.accountB, f.userB, f.catB, "9999", "2026-12-03")
	mk(f.accountB, f.userB, f.catB, "9999", "2024-02-29")

	checkParity := func(t *testing.T, from, to string, buckets []ledger.PeriodBucket) {
		t.Helper()
		sum, err := f.svc.SummaryRange(ctx, f.accountA, from, to)
		if err != nil {
			t.Fatalf("SummaryRange(%s, %s): %v", from, to, err)
		}
		var bTotal int64
		var bCount int
		for _, b := range buckets {
			bTotal += b.TotalMinor
			bCount += b.Count
		}
		if bTotal != sum.TotalMinor || bCount != sum.Count {
			t.Errorf("bucket sum (%d, %d) != SummaryRange (%d, %d) for %s..%s", bTotal, bCount, sum.TotalMinor, sum.Count, from, to)
		}
	}

	t.Run("day grain zero-filled across year boundary", func(t *testing.T) {
		from, to := "2026-12-30", "2027-01-02"
		buckets, err := f.svc.PeriodTotals(ctx, f.accountA, from, to, ledger.GrainDay)
		if err != nil {
			t.Fatal(err)
		}
		if len(buckets) != 4 {
			t.Fatalf("len = %d, want 4", len(buckets))
		}
		want := []ledger.PeriodBucket{
			{From: "2026-12-30", To: "2026-12-30", TotalMinor: 0, Count: 0},
			{From: "2026-12-31", To: "2026-12-31", TotalMinor: 5000, Count: 1},
			{From: "2027-01-01", To: "2027-01-01", TotalMinor: 9000, Count: 1},
			{From: "2027-01-02", To: "2027-01-02", TotalMinor: 0, Count: 0},
		}
		for i := range want {
			if buckets[i] != want[i] {
				t.Errorf("day[%d] = %+v, want %+v", i, buckets[i], want[i])
			}
		}
		checkParity(t, from, to, buckets)
	})

	t.Run("week grain starts Monday and clips first and last buckets", func(t *testing.T) {
		// 2026-12-02 is Wed; first week clips Wed..Sun (Dec 2..Dec 6).
		// 2026-12-07..2026-12-13 is Mon..Sun.
		// 2026-12-14..2026-12-20 is Mon..Sun (zero).
		// 2026-12-21..2026-12-27 is Mon..Sun (zero).
		// 2026-12-28..2027-01-02 clips Mon..Sat across year boundary!
		from, to := "2026-12-02", "2027-01-02"
		buckets, err := f.svc.PeriodTotals(ctx, f.accountA, from, to, ledger.GrainWeek)
		if err != nil {
			t.Fatal(err)
		}
		want := []ledger.PeriodBucket{
			{From: "2026-12-02", To: "2026-12-06", TotalMinor: 42000, Count: 2},
			{From: "2026-12-07", To: "2026-12-13", TotalMinor: 8000, Count: 1},
			{From: "2026-12-14", To: "2026-12-20", TotalMinor: 0, Count: 0},
			{From: "2026-12-21", To: "2026-12-27", TotalMinor: 0, Count: 0},
			{From: "2026-12-28", To: "2027-01-02", TotalMinor: 14000, Count: 2},
		}
		if len(buckets) != len(want) {
			t.Fatalf("len = %d, want %d: %+v", len(buckets), len(want), buckets)
		}
		for i := range want {
			if buckets[i] != want[i] {
				t.Errorf("week[%d] = %+v, want %+v", i, buckets[i], want[i])
			}
		}
		checkParity(t, from, to, buckets)
	})

	t.Run("month grain clips first and last buckets and handles 3-year 37-month range", func(t *testing.T) {
		from, to := "2023-01-15", "2026-01-14"
		buckets, err := f.svc.PeriodTotals(ctx, f.accountA, from, to, "")
		if err != nil {
			t.Fatal(err)
		}
		if len(buckets) != 37 {
			t.Fatalf("len = %d, want 37", len(buckets))
		}
		if buckets[0].From != "2023-01-15" || buckets[0].To != "2023-01-31" || buckets[0].TotalMinor != 10000 {
			t.Errorf("first clipped month = %+v", buckets[0])
		}
		// Feb 2024 (index 13) is leap year and full month.
		if buckets[13].From != "2024-02-01" || buckets[13].To != "2024-02-29" || buckets[13].TotalMinor != 25050 {
			t.Errorf("leap feb month = %+v", buckets[13])
		}
		last := buckets[len(buckets)-1]
		if last.From != "2026-01-01" || last.To != "2026-01-14" || last.TotalMinor != 0 {
			t.Errorf("last clipped month = %+v", last)
		}
		checkParity(t, from, to, buckets)
	})
}
