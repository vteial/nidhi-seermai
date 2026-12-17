package ledger_test

import (
	"context"
	"errors"
	"math"
	"testing"
	"time"

	"github.com/pocketbase/pocketbase/core"
	"github.com/vteial/nidhi-seermai/internal/ledger"
	"github.com/vteial/nidhi-seermai/internal/money"
)

func budgetOf(t *testing.T, f fixture, accountID, id string) int64 {
	t.Helper()
	cats, err := f.svc.ListAllCategories(context.Background(), accountID)
	if err != nil {
		t.Fatalf("ListAllCategories: %v", err)
	}
	for _, c := range cats {
		if c.ID == id {
			return c.MonthlyBudgetMinor
		}
	}
	t.Fatalf("category %s not listed", id)
	return -1
}

func setBudget(t *testing.T, f fixture, id, raw string) {
	t.Helper()
	if _, err := f.svc.SetCategoryBudget(context.Background(), f.accountA, id, raw); err != nil {
		t.Fatalf("SetCategoryBudget(%q): %v", raw, err)
	}
}

func spend(t *testing.T, f fixture, catID, amount, day string) ledger.Entry {
	t.Helper()
	e, err := f.svc.Create(context.Background(), f.accountA, f.userA, ledger.Input{Amount: amount, CategoryID: catID, OccurredOn: day})
	if err != nil {
		t.Fatalf("Create(%s, %s): %v", amount, day, err)
	}
	return e
}

func TestBudgetCategoryReadsBack(t *testing.T) {
	f := newFixture(t, nil)
	ctx := context.Background()
	setBudget(t, f, f.foodCatA, "6000")

	if got := budgetOf(t, f, f.accountA, f.foodCatA); got != 600000 {
		t.Errorf("ListAllCategories budget = %d, want 600000", got)
	}
	active, err := f.svc.Categories(ctx, f.accountA)
	if err != nil {
		t.Fatalf("Categories: %v", err)
	}
	var sawFood bool
	for _, c := range active {
		want := int64(0)
		if c.ID == f.foodCatA {
			want, sawFood = 600000, true
		}
		if c.MonthlyBudgetMinor != want {
			t.Errorf("Categories %q budget = %d, want %d", c.Name, c.MonthlyBudgetMinor, want)
		}
	}
	if !sawFood {
		t.Fatalf("Food category missing from Categories")
	}
	renamed, err := f.svc.RenameCategory(ctx, f.accountA, f.foodCatA, "Food & Drink")
	if err != nil || renamed.Category.MonthlyBudgetMinor != 600000 {
		t.Errorf("RenameCategory keeps budget = (%d, %v), want 600000", renamed.Category.MonthlyBudgetMinor, err)
	}
}

func TestBudgetSetCategoryBudgetTable(t *testing.T) {
	f := newFixture(t, nil)
	ctx := context.Background()

	cases := []struct {
		name      string
		accountID string
		id        string
		raw       string
		want      int64
		wantMoney money.Reason
	}{
		{"blank clears", f.accountA, f.foodCatA, "   ", 0, ""},
		{"six thousand", f.accountA, f.foodCatA, "6000", 600000, ""},
		{"grouped with paise", f.accountA, f.foodCatA, "6,000.50", 600050, ""},
		{"padded", f.accountA, f.foodCatA, " 12 ", 1200, ""},
		{"Other can have a budget", f.accountA, f.otherCatA, "250", 25000, ""},
		{"maximum", f.accountA, f.foodCatA, "999999999.99", money.MaxMinor, ""},
		{"zero", f.accountA, f.foodCatA, "0", -1, money.ReasonZero},
		{"negative", f.accountA, f.foodCatA, "-5", -1, money.ReasonNegative},
		{"non-numeric", f.accountA, f.foodCatA, "abc", -1, money.ReasonInvalidChar},
		{"three decimals", f.accountA, f.foodCatA, "1.234", -1, money.ReasonTooPrecise},
		{"too large", f.accountA, f.foodCatA, "1000000000000", -1, money.ReasonTooLarge},
		{"one rupee over maximum", f.accountA, f.foodCatA, "1000000000", -1, money.ReasonTooLarge},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			// Start every case from a known budget so a failed call is seen to leave it alone.
			if _, err := f.svc.SetCategoryBudget(ctx, f.accountA, tc.id, "77"); err != nil {
				t.Fatalf("prime budget: %v", err)
			}
			got, err := f.svc.SetCategoryBudget(ctx, tc.accountID, tc.id, tc.raw)
			if tc.want < 0 {
				var ve *ledger.ValidationError
				if !errors.As(err, &ve) || len(ve.Fields) != 1 {
					t.Fatalf("err = %v, want *ValidationError with one field", err)
				}
				fe := ve.Fields[0]
				if fe.Field != "budget" || fe.Reason != ledger.ReasonCategoryBudgetInvalid || fe.MoneyReason != tc.wantMoney {
					t.Errorf("field error = %+v, want budget/%s/%s", fe, ledger.ReasonCategoryBudgetInvalid, tc.wantMoney)
				}
				if b := budgetOf(t, f, f.accountA, tc.id); b != 7700 {
					t.Errorf("budget after rejected input = %d, want unchanged 7700", b)
				}
				return
			}
			if err != nil {
				t.Fatalf("SetCategoryBudget: %v", err)
			}
			if got.MonthlyBudgetMinor != tc.want || budgetOf(t, f, f.accountA, tc.id) != tc.want {
				t.Errorf("budget = %d (stored %d), want %d", got.MonthlyBudgetMinor, budgetOf(t, f, f.accountA, tc.id), tc.want)
			}
		})
	}

	t.Run("other keeps its rules", func(t *testing.T) {
		if _, err := f.svc.RenameCategory(ctx, f.accountA, f.otherCatA, "Misc"); !errors.Is(err, ledger.ErrCategoryProtected) {
			t.Errorf("rename Other err = %v, want protected", err)
		}
		if _, err := f.svc.ArchiveCategory(ctx, f.accountA, f.otherCatA); !errors.Is(err, ledger.ErrCategoryProtected) {
			t.Errorf("archive Other err = %v, want protected", err)
		}
	})

	t.Run("another account's id", func(t *testing.T) {
		if _, err := f.svc.SetCategoryBudget(ctx, f.accountA, f.catB, "100"); !errors.Is(err, ledger.ErrNotFound) {
			t.Errorf("err = %v, want not found", err)
		}
		if _, err := f.svc.SetCategoryBudget(ctx, f.accountB, f.foodCatA, "100"); !errors.Is(err, ledger.ErrNotFound) {
			t.Errorf("err = %v, want not found", err)
		}
		if b := budgetOf(t, f, f.accountB, f.catB); b != 0 {
			t.Errorf("account B budget = %d, want 0", b)
		}
	})

	t.Run("missing and blank id", func(t *testing.T) {
		for _, id := range []string{"doesnotexist123", "", "  "} {
			if _, err := f.svc.SetCategoryBudget(ctx, f.accountA, id, "100"); !errors.Is(err, ledger.ErrNotFound) {
				t.Errorf("id %q err = %v, want not found", id, err)
			}
		}
	})

	t.Run("archived keeps budget and is not editable", func(t *testing.T) {
		setBudget(t, f, f.foodCatA, "500")
		if _, err := f.svc.ArchiveCategory(ctx, f.accountA, f.foodCatA); err != nil {
			t.Fatalf("archive: %v", err)
		}
		for _, raw := range []string{"900", ""} {
			_, err := f.svc.SetCategoryBudget(ctx, f.accountA, f.foodCatA, raw)
			var se *ledger.Error
			if !errors.As(err, &se) || se.Reason != ledger.ReasonCategoryArchived {
				t.Errorf("raw %q err = %v, want category_archived", raw, err)
			}
		}
		if b := budgetOf(t, f, f.accountA, f.foodCatA); b != 50000 {
			t.Errorf("archived budget = %d, want kept 50000", b)
		}
		restored, err := f.svc.RestoreCategory(ctx, f.accountA, f.foodCatA)
		if err != nil || restored.MonthlyBudgetMinor != 50000 {
			t.Errorf("restore = (%d, %v), want budget 50000", restored.MonthlyBudgetMinor, err)
		}
		setBudget(t, f, f.foodCatA, "900")
	})

	t.Run("cancelled context", func(t *testing.T) {
		cctx, cancel := context.WithCancel(ctx)
		cancel()
		if _, err := f.svc.SetCategoryBudget(cctx, f.accountA, f.foodCatA, "1"); !errors.Is(err, context.Canceled) {
			t.Errorf("err = %v, want context.Canceled", err)
		}
	})
}

func TestBudgetCategorySpentMonthEdges(t *testing.T) {
	f := newFixture(t, func() time.Time { return time.Date(2026, 12, 15, 12, 0, 0, 0, time.UTC) })
	ctx := context.Background()

	spend(t, f, f.foodCatA, "1", "2026-11-30") // day before December
	spend(t, f, f.foodCatA, "2", "2026-12-01") // first day
	spend(t, f, f.foodCatA, "4", "2026-12-31") // last day
	spend(t, f, f.foodCatA, "8", "2027-01-01") // day after
	spend(t, f, f.otherCatA, "16", "2026-12-15")

	trashed := spend(t, f, f.foodCatA, "32", "2026-12-10")
	if _, err := f.svc.SoftDelete(ctx, f.accountA, trashed.ID); err != nil {
		t.Fatalf("SoftDelete: %v", err)
	}
	if _, err := f.svc.Create(ctx, f.accountB, f.userB, ledger.Input{Amount: "64", CategoryID: f.catB, OccurredOn: "2026-12-10"}); err != nil {
		t.Fatalf("create account B entry: %v", err)
	}
	leCol, _ := f.app.FindCollectionByNameOrId("ledger_entries")
	in := core.NewRecord(leCol)
	in.Set("account", f.accountA)
	in.Set("direction", "in")
	in.Set("amount_minor", 12800)
	in.Set("currency", "INR")
	in.Set("category", f.foodCatA)
	in.Set("occurred_on", "2026-12-09 00:00:00.000Z")
	in.Set("created_by", f.userA)
	if err := f.app.Save(in); err != nil {
		t.Fatalf("save direction=in: %v", err)
	}

	dec, err := f.svc.CategorySpent(ctx, f.accountA, "2026-12")
	if err != nil {
		t.Fatalf("CategorySpent: %v", err)
	}
	if len(dec) != 2 || dec[f.foodCatA] != 600 || dec[f.otherCatA] != 1600 {
		t.Errorf("December = %v, want food 600 (2+4 rupees), other 1600", dec)
	}
	if _, ok := dec[f.catB]; ok {
		t.Errorf("another account's category present: %v", dec)
	}
	jan, _ := f.svc.CategorySpent(ctx, f.accountA, "2027-01")
	if len(jan) != 1 || jan[f.foodCatA] != 800 {
		t.Errorf("January = %v, want food 800 only", jan)
	}
	nov, _ := f.svc.CategorySpent(ctx, f.accountA, "2026-11")
	if len(nov) != 1 || nov[f.foodCatA] != 100 {
		t.Errorf("November = %v, want food 100 only", nov)
	}
	cur, err := f.svc.CategorySpent(ctx, f.accountA, "")
	if err != nil || cur[f.foodCatA] != 600 {
		t.Errorf("blank month = (%v, %v), want the current month, December", cur, err)
	}
	empty, err := f.svc.CategorySpent(ctx, f.accountA, "2020-01")
	if err != nil || len(empty) != 0 {
		t.Errorf("empty month = (%v, %v), want empty map", empty, err)
	}
	if _, err := f.svc.CategorySpent(ctx, f.accountA, "2026-13"); !errors.Is(err, ledger.ErrMonthInvalid) {
		t.Errorf("bad month err = %v, want month_invalid", err)
	}
}

// budgetFixture holds categories with a budget of ₹1,000 (100000 paise) and
// helpers to put an exact spend into December 2026.
type budgetFixture struct {
	fixture
	ids map[string]string
}

func newBudgetFixture(t *testing.T) budgetFixture {
	f := newFixture(t, func() time.Time { return time.Date(2026, 12, 15, 12, 0, 0, 0, time.UTC) })
	return budgetFixture{fixture: f, ids: map[string]string{}}
}

func (b budgetFixture) cat(t *testing.T, name, budget string) string {
	id := createCategoryForTest(t, b.app, b.accountA, name, false)
	b.ids[name] = id
	if budget != "" {
		setBudget(t, b.fixture, id, budget)
	}
	return id
}

func TestBudgetLinesThresholdsOrderAndCap(t *testing.T) {
	b := newBudgetFixture(t)
	ctx := context.Background()

	at79 := b.cat(t, "A79", "1000")
	at80 := b.cat(t, "A80", "1000")
	over := b.cat(t, "Over", "1000")
	at90 := b.cat(t, "A90", "1000")
	tieB := b.cat(t, "Tie b", "1000")
	tieA := b.cat(t, "tie A", "1000")
	noBudget := b.cat(t, "NoBudget", "")
	archived := b.cat(t, "Archived", "1000")

	spend(t, b.fixture, at79, "790", "2026-12-02")
	spend(t, b.fixture, at80, "800", "2026-12-02")
	spend(t, b.fixture, over, "1300", "2026-12-02")
	spend(t, b.fixture, at90, "900", "2026-12-31")
	spend(t, b.fixture, tieB, "850", "2026-12-02")
	spend(t, b.fixture, tieA, "850", "2026-12-02")
	spend(t, b.fixture, noBudget, "99999", "2026-12-02")
	spend(t, b.fixture, archived, "5000", "2026-12-02")
	spend(t, b.fixture, at80, "5000", "2027-01-01") // next month, ignored
	if _, err := b.svc.ArchiveCategory(ctx, b.accountA, archived); err != nil {
		t.Fatalf("archive: %v", err)
	}
	other := b.catB
	if _, err := b.svc.Create(ctx, b.accountB, b.userB, ledger.Input{Amount: "5000", CategoryID: other, OccurredOn: "2026-12-02"}); err != nil {
		t.Fatalf("account B entry: %v", err)
	}
	if _, err := b.svc.SetCategoryBudget(ctx, b.accountB, other, "100"); err != nil {
		t.Fatalf("account B budget: %v", err)
	}

	// Large cap sees every qualifying category: 130%, 90%, 85% x2 (name order), 80%.
	all, err := b.svc.BudgetLines(ctx, b.accountA, "2026-12", ledger.BudgetNearPercent, 50)
	if err != nil {
		t.Fatalf("BudgetLines: %v", err)
	}
	var names []string
	for _, l := range all {
		names = append(names, l.Name)
	}
	want := []string{"Over", "A90", "tie A", "Tie b", "A80"}
	if len(names) != len(want) {
		t.Fatalf("names = %v, want %v", names, want)
	}
	for i := range want {
		if names[i] != want[i] {
			t.Fatalf("names = %v, want %v", names, want)
		}
	}
	if all[0].BudgetMinor != 100000 || all[0].SpentMinor != 130000 || all[0].CategoryID != over {
		t.Errorf("first line = %+v, want over category 130000 of 100000", all[0])
	}

	capped, err := b.svc.BudgetLines(ctx, b.accountA, "2026-12", ledger.BudgetNearPercent, ledger.BudgetDashboardLimit)
	if err != nil || len(capped) != ledger.BudgetDashboardLimit || capped[2].Name != "tie A" {
		t.Errorf("capped = (%+v, %v), want 3 rows ending with tie A", capped, err)
	}

	if none, err := b.svc.BudgetLines(ctx, b.accountA, "2026-12", ledger.BudgetNearPercent, 0); err != nil || len(none) != 0 {
		t.Errorf("limit 0 = (%v, %v), want empty", none, err)
	}
	if empty, err := b.svc.BudgetLines(ctx, b.accountA, "2026-11", ledger.BudgetNearPercent, 3); err != nil || len(empty) != 0 || empty == nil {
		t.Errorf("empty month = (%v, %v), want empty non-nil slice", empty, err)
	}
	if bl, err := b.svc.BudgetLines(ctx, b.accountB, "2026-12", ledger.BudgetNearPercent, 3); err != nil || len(bl) != 1 || bl[0].CategoryID != other {
		t.Errorf("account B lines = (%v, %v), want only its own category", bl, err)
	}
	// 79% passes a 79 threshold and 80% is the boundary at 80.
	at79Lines, _ := b.svc.BudgetLines(ctx, b.accountA, "2026-12", 79, 50)
	if len(at79Lines) != len(want)+1 {
		t.Errorf("threshold 79 returned %d lines, want %d", len(at79Lines), len(want)+1)
	}
	for _, l := range all {
		if l.CategoryID == at79 {
			t.Errorf("79%% category is listed at threshold 80")
		}
	}
}

func TestBudgetLinesNoQualifyingAndNoBudget(t *testing.T) {
	b := newBudgetFixture(t)
	ctx := context.Background()
	spend(t, b.fixture, b.foodCatA, "9999", "2026-12-02") // no budget set
	lines, err := b.svc.BudgetLines(ctx, b.accountA, "2026-12", ledger.BudgetNearPercent, 3)
	if err != nil || len(lines) != 0 {
		t.Errorf("no budgets = (%v, %v), want empty", lines, err)
	}
	setBudget(t, b.fixture, b.foodCatA, "100000")
	lines, err = b.svc.BudgetLines(ctx, b.accountA, "2026-12", ledger.BudgetNearPercent, 3)
	if err != nil || len(lines) != 0 {
		t.Errorf("under threshold = (%v, %v), want empty", lines, err)
	}
}

func TestBudgetCategoryBudgetStatus(t *testing.T) {
	b := newBudgetFixture(t)
	ctx := context.Background()
	zeta := b.cat(t, "zeta", "500")
	alpha := b.cat(t, "Alpha", "1000")
	b.cat(t, "NoBudget", "")
	gone := b.cat(t, "Gone", "300")
	spend(t, b.fixture, alpha, "10.50", "2026-12-02")
	spend(t, b.fixture, gone, "10", "2026-12-02")
	if _, err := b.svc.ArchiveCategory(ctx, b.accountA, gone); err != nil {
		t.Fatalf("archive: %v", err)
	}

	got, err := b.svc.CategoryBudgetStatus(ctx, b.accountA, "2026-12")
	if err != nil {
		t.Fatalf("CategoryBudgetStatus: %v", err)
	}
	wantLines := []ledger.BudgetLine{
		{CategoryID: alpha, Name: "Alpha", BudgetMinor: 100000, SpentMinor: 1050},
		{CategoryID: zeta, Name: "zeta", BudgetMinor: 50000, SpentMinor: 0},
	}
	if len(got) != len(wantLines) {
		t.Fatalf("status = %+v, want %+v", got, wantLines)
	}
	for i := range wantLines {
		if got[i] != wantLines[i] {
			t.Errorf("line %d = %+v, want %+v", i, got[i], wantLines[i])
		}
	}
	if other, _ := b.svc.CategoryBudgetStatus(ctx, b.accountB, "2026-12"); len(other) != 0 {
		t.Errorf("account B status = %+v, want empty", other)
	}
	if _, err := b.svc.CategoryBudgetStatus(ctx, b.accountA, "bad"); !errors.Is(err, ledger.ErrMonthInvalid) {
		t.Errorf("bad month err = %v, want month_invalid", err)
	}
}

func TestBudgetLinesLargeSumsDoNotOverflow(t *testing.T) {
	b := newBudgetFixture(t)
	ctx := context.Background()
	big := b.cat(t, "Big", "999999999.99") // MaxMinor
	small := b.cat(t, "Small", "0.01")     // 1 paise
	leCol, _ := b.app.FindCollectionByNameOrId("ledger_entries")
	for i := 0; i < 3; i++ {
		for _, cat := range []string{big, small} {
			rec := core.NewRecord(leCol)
			rec.Set("account", b.accountA)
			rec.Set("direction", "out")
			rec.Set("amount_minor", money.MaxMinor)
			rec.Set("currency", "INR")
			rec.Set("category", cat)
			rec.Set("occurred_on", "2026-12-02 00:00:00.000Z")
			rec.Set("created_by", b.userA)
			if err := b.app.Save(rec); err != nil {
				t.Fatalf("save: %v", err)
			}
		}
	}
	lines, err := b.svc.BudgetLines(ctx, b.accountA, "2026-12", ledger.BudgetNearPercent, 3)
	if err != nil || len(lines) != 2 {
		t.Fatalf("lines = (%v, %v), want 2", lines, err)
	}
	if lines[0].Name != "Small" || lines[1].Name != "Big" || lines[1].SpentMinor != 3*money.MaxMinor {
		t.Errorf("lines = %+v, want Small (huge ratio) then Big at 300%%", lines)
	}
}

func countCategories(t *testing.T, f fixture, accountID string) int {
	t.Helper()
	cats, err := f.svc.ListAllCategories(context.Background(), accountID)
	if err != nil {
		t.Fatalf("ListAllCategories: %v", err)
	}
	return len(cats)
}

func TestCreateCategoryWithBudget(t *testing.T) {
	ctx := context.Background()

	t.Run("valid name and budget", func(t *testing.T) {
		f := newFixture(t, nil)
		c, err := f.svc.CreateCategoryWithBudget(ctx, f.accountA, "Pets", "2500.50")
		if err != nil {
			t.Fatalf("CreateCategoryWithBudget: %v", err)
		}
		if c.MonthlyBudgetMinor != 250050 || budgetOf(t, f, f.accountA, c.ID) != 250050 {
			t.Errorf("budget = %d, want 250050", c.MonthlyBudgetMinor)
		}
	})

	t.Run("valid name and blank budget", func(t *testing.T) {
		f := newFixture(t, nil)
		c, err := f.svc.CreateCategoryWithBudget(ctx, f.accountA, "Pets", "  ")
		if err != nil {
			t.Fatalf("CreateCategoryWithBudget: %v", err)
		}
		if c.MonthlyBudgetMinor != 0 || budgetOf(t, f, f.accountA, c.ID) != 0 {
			t.Errorf("budget = %d, want 0", c.MonthlyBudgetMinor)
		}
	})

	t.Run("CreateCategory still works", func(t *testing.T) {
		f := newFixture(t, nil)
		c, err := f.svc.CreateCategory(ctx, f.accountA, "Pets")
		if err != nil || c.MonthlyBudgetMinor != 0 {
			t.Fatalf("CreateCategory = %+v, %v", c, err)
		}
	})

	for _, raw := range []string{"0", "-5", "abc", "1.234"} {
		t.Run("invalid budget "+raw+" creates nothing", func(t *testing.T) {
			f := newFixture(t, nil)
			before := countCategories(t, f, f.accountA)
			_, err := f.svc.CreateCategoryWithBudget(ctx, f.accountA, "Pets", raw)
			var ve *ledger.ValidationError
			if !errors.As(err, &ve) || len(ve.Fields) != 1 || ve.Fields[0].Field != "budget" {
				t.Fatalf("err = %v, want *ValidationError on budget", err)
			}
			if after := countCategories(t, f, f.accountA); after != before {
				t.Errorf("categories %d -> %d, want unchanged", before, after)
			}
		})
	}

	t.Run("duplicate name with valid budget creates nothing", func(t *testing.T) {
		f := newFixture(t, nil)
		if _, err := f.svc.CreateCategoryWithBudget(ctx, f.accountA, "Pets", "100"); err != nil {
			t.Fatal(err)
		}
		before := countCategories(t, f, f.accountA)
		_, err := f.svc.CreateCategoryWithBudget(ctx, f.accountA, "pets", "200")
		var se *ledger.Error
		if !errors.As(err, &se) || se.Reason != ledger.ReasonCategoryNameDuplicate {
			t.Fatalf("err = %v, want duplicate name", err)
		}
		if after := countCategories(t, f, f.accountA); after != before {
			t.Errorf("categories %d -> %d, want unchanged", before, after)
		}
	})

	t.Run("both invalid reports the name error first", func(t *testing.T) {
		f := newFixture(t, nil)
		before := countCategories(t, f, f.accountA)
		_, err := f.svc.CreateCategoryWithBudget(ctx, f.accountA, "   ", "abc")
		var se *ledger.Error
		if !errors.As(err, &se) || se.Reason != ledger.ReasonCategoryNameRequired {
			t.Fatalf("err = %v, want name required", err)
		}
		if _, berr := ledger.ParseCategoryBudget("abc"); berr == nil {
			t.Error("ParseCategoryBudget(abc) = nil error")
		}
		if after := countCategories(t, f, f.accountA); after != before {
			t.Errorf("categories %d -> %d, want unchanged", before, after)
		}
	})
}

func TestMonthsTouchedAndScaleBudget(t *testing.T) {
	cases := []struct {
		name    string
		from    string
		to      string
		want    int
		wantErr error
	}{
		{"single day", "2026-12-15", "2026-12-15", 1, nil},
		{"partial same month", "2026-12-02", "2026-12-31", 1, nil},
		{"full single month", "2026-12-01", "2026-12-31", 1, nil},
		{"leap year feb", "2024-02-01", "2024-02-29", 1, nil},
		{"leap feb boundary", "2024-02-29", "2024-03-01", 2, nil},
		{"year boundary", "2026-12-31", "2027-01-01", 2, nil},
		{"three months", "2026-10-01", "2026-12-31", 3, nil},
		{"financial year", "2026-04-01", "2027-03-31", 12, nil},
		{"37 months at 3-year cap", "2023-01-15", "2026-01-14", 37, nil},
		{"over 3 years rejected", "2023-01-01", "2026-01-01", 0, ledger.ErrRangeTooWide},
		{"reversed order rejected", "2026-12-31", "2026-12-01", 0, ledger.ErrRangeOrder},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got, err := ledger.MonthsTouched(tc.from, tc.to)
			if tc.wantErr != nil {
				if !errors.Is(err, tc.wantErr) {
					t.Fatalf("MonthsTouched(%q, %q) err = %v, want %v", tc.from, tc.to, err, tc.wantErr)
				}
				return
			}
			if err != nil {
				t.Fatalf("MonthsTouched(%q, %q): %v", tc.from, tc.to, err)
			}
			if got != tc.want {
				t.Errorf("MonthsTouched(%q, %q) = %d, want %d", tc.from, tc.to, got, tc.want)
			}
		})
	}

	t.Run("scaling with maximum budget does not wrap", func(t *testing.T) {
		got := ledger.ScaleBudgetMinor(money.MaxMinor, 37)
		const want int64 = 3_699_999_999_963
		if got != want || got <= money.MaxMinor {
			t.Errorf("ScaleBudgetMinor(MaxMinor, 37) = %d, want %d", got, want)
		}
		if sat := ledger.ScaleBudgetMinor(math.MaxInt64, 37); sat != math.MaxInt64 {
			t.Errorf("ScaleBudgetMinor(MaxInt64, 37) = %d, want MaxInt64", sat)
		}
		if zero := ledger.ScaleBudgetMinor(0, 12); zero != 0 {
			t.Errorf("ScaleBudgetMinor(0, 12) = %d, want 0", zero)
		}
	})
}

func TestCategoryBudgetStatusRange(t *testing.T) {
	f := newFixture(t, nil)
	ctx := context.Background()
	setBudget(t, f, f.foodCatA, "500")
	// Archived category with budget must be excluded.
	arch, err := f.svc.CreateCategoryWithBudget(ctx, f.accountA, "Old", "200")
	if err != nil {
		t.Fatal(err)
	}
	spend(t, f, arch.ID, "150", "2026-12-05")
	if _, err := f.svc.ArchiveCategory(ctx, f.accountA, arch.ID); err != nil {
		t.Fatal(err)
	}
	// Second account spending and budget must never leak.
	if _, err := f.svc.SetCategoryBudget(ctx, f.accountB, f.catB, "100"); err != nil {
		t.Fatal(err)
	}
	if _, err := f.svc.Create(ctx, f.accountB, f.userB, ledger.Input{Amount: "900", CategoryID: f.catB, OccurredOn: "2026-12-10"}); err != nil {
		t.Fatal(err)
	}

	spend(t, f, f.foodCatA, "300", "2026-11-30")
	spend(t, f, f.foodCatA, "400", "2026-12-05")

	lines, n, err := f.svc.CategoryBudgetStatusRange(ctx, f.accountA, "2026-11-30", "2026-12-15")
	if err != nil {
		t.Fatalf("CategoryBudgetStatusRange: %v", err)
	}
	if n != 2 {
		t.Fatalf("months = %d, want 2", n)
	}
	if len(lines) != 1 {
		t.Fatalf("len(lines) = %d, want 1 (%+v)", len(lines), lines)
	}
	if lines[0].CategoryID != f.foodCatA || lines[0].BudgetMinor != 100000 || lines[0].SpentMinor != 70000 {
		t.Errorf("line = %+v, want foodCatA budget=100000 spent=70000", lines[0])
	}
}
