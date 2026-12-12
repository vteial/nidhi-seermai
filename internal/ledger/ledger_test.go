package ledger_test

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"strings"
	"testing"
	"time"

	"github.com/pocketbase/dbx"
	"github.com/pocketbase/pocketbase/core"
	"github.com/pocketbase/pocketbase/tests"
	"github.com/vteial/nidhi-seermai/internal/config"
	"github.com/vteial/nidhi-seermai/internal/ledger"
	"github.com/vteial/nidhi-seermai/internal/money"
	"github.com/vteial/nidhi-seermai/internal/seed"
	_ "github.com/vteial/nidhi-seermai/migrations"
)

type fixture struct {
	app       *tests.TestApp
	svc       *ledger.Service
	accountA  string
	userA     string
	foodCatA  string
	otherCatA string
	archCatA  string
	accountB  string
	userB     string
	catB      string
}

func newFixture(t *testing.T, nowFn func() time.Time) fixture {
	t.Helper()

	app, err := tests.NewTestApp(t.TempDir())
	if err != nil {
		t.Fatalf("NewTestApp failed: %v", err)
	}
	t.Cleanup(app.Cleanup)

	cfg := config.Config{
		AdminEmail:    "admin@example.invalid",
		AdminPassword: "admin-test-password",
		UserEmail:     "user@example.invalid",
		UserPassword:  "user-test-password",
	}
	if err := seed.Run(app, cfg, slog.New(slog.NewJSONHandler(io.Discard, nil))); err != nil {
		t.Fatalf("seed.Run failed: %v", err)
	}

	accA, err := app.FindFirstRecordByFilter("accounts", "type = 'personal'")
	if err != nil {
		t.Fatalf("find personal account failed: %v", err)
	}
	usrA, err := app.FindAuthRecordByEmail("users", cfg.UserEmail)
	if err != nil {
		t.Fatalf("find userA failed: %v", err)
	}
	foodA, err := app.FindFirstRecordByFilter("categories", "account = {:acc} && name = 'Food & Dining'", dbx.Params{"acc": accA.Id})
	if err != nil {
		t.Fatalf("find Food & Dining failed: %v", err)
	}
	otherA, err := app.FindFirstRecordByFilter("categories", "account = {:acc} && name = 'Other'", dbx.Params{"acc": accA.Id})
	if err != nil {
		t.Fatalf("find Other failed: %v", err)
	}

	catCol, _ := app.FindCollectionByNameOrId("categories")
	archA := core.NewRecord(catCol)
	archA.Set("account", accA.Id)
	archA.Set("name", "Archived Cat")
	archA.Set("archived", true)
	if err := app.Save(archA); err != nil {
		t.Fatalf("create archived category failed: %v", err)
	}

	// Second account + user + category for cross-account isolation tests.
	accCol, _ := app.FindCollectionByNameOrId("accounts")
	accB := core.NewRecord(accCol)
	accB.Set("name", "Second Account")
	accB.Set("type", "personal")
	if err := app.Save(accB); err != nil {
		t.Fatalf("create accountB failed: %v", err)
	}
	usrCol, _ := app.FindCollectionByNameOrId("users")
	usrB := core.NewRecord(usrCol)
	usrB.SetEmail("user-b@example.invalid")
	usrB.SetPassword("user-b-password")
	usrB.SetVerified(true)
	usrB.Set("account", accB.Id)
	if err := app.Save(usrB); err != nil {
		t.Fatalf("create userB failed: %v", err)
	}
	catB := core.NewRecord(catCol)
	catB.Set("account", accB.Id)
	catB.Set("name", "Account B Food")
	catB.Set("archived", false)
	if err := app.Save(catB); err != nil {
		t.Fatalf("create catB failed: %v", err)
	}

	ist, err := time.LoadLocation("Asia/Kolkata")
	if err != nil {
		t.Fatalf("LoadLocation(Asia/Kolkata) failed: %v", err)
	}
	svc := ledger.New(app, ist)
	if nowFn != nil {
		svc.WithNow(nowFn)
	}

	return fixture{
		app:       app,
		svc:       svc,
		accountA:  accA.Id,
		userA:     usrA.Id,
		foodCatA:  foodA.Id,
		otherCatA: otherA.Id,
		archCatA:  archA.Id,
		accountB:  accB.Id,
		userB:     usrB.Id,
		catB:      catB.Id,
	}
}

func TestCreateAndUpdateValidation(t *testing.T) {
	f := newFixture(t, nil)
	ctx := context.Background()

	// Valid create (including future date FR-5 and trimmed note).
	created, err := f.svc.Create(ctx, f.accountA, f.userA, ledger.Input{
		Amount:        "₹1,250.50",
		CategoryID:    f.foodCatA,
		OccurredOn:    "2027-01-15",
		PaymentMethod: "upi",
		Note:          "  team lunch  ",
	})
	if err != nil {
		t.Fatalf("Create valid failed: %v", err)
	}
	if created.AmountMinor != 125050 {
		t.Errorf("AmountMinor = %d, want 125050", created.AmountMinor)
	}
	if created.Direction != "out" || created.Currency != "INR" {
		t.Errorf("Direction/Currency = (%q, %q), want (out, INR)", created.Direction, created.Currency)
	}
	if created.OccurredOn != "2027-01-15" {
		t.Errorf("OccurredOn = %q, want 2027-01-15", created.OccurredOn)
	}
	if created.Note != "team lunch" {
		t.Errorf("Note = %q, want %q", created.Note, "team lunch")
	}
	if created.CategoryName != "Food & Dining" {
		t.Errorf("CategoryName = %q, want Food & Dining", created.CategoryName)
	}

	// Money reason rejections.
	moneyCases := []struct {
		name       string
		amount     string
		wantReason money.Reason
	}{
		{"empty amount", "", money.ReasonEmpty},
		{"zero amount", "0", money.ReasonZero},
		{"negative amount", "-50", money.ReasonNegative},
		{"invalid char", "abc", money.ReasonInvalidChar},
		{"invalid comma", "1,,000", money.ReasonInvalidComma},
		{"too many dots", "1.2.3", money.ReasonTooManyDots},
		{"too precise", "12.345", money.ReasonTooPrecise},
		{"too large", "100,00,00,000", money.ReasonTooLarge},
		{"no digits", "₹", money.ReasonNoDigits},
	}
	for _, tc := range moneyCases {
		t.Run("create_"+tc.name, func(t *testing.T) {
			_, err := f.svc.Create(ctx, f.accountA, f.userA, ledger.Input{
				Amount:     tc.amount,
				CategoryID: f.foodCatA,
				OccurredOn: "2026-12-04",
			})
			var ve *ledger.ValidationError
			if !errors.As(err, &ve) {
				t.Fatalf("expected ValidationError, got %T (%v)", err, err)
			}
			fe, ok := ve.HasField("amount")
			if !ok {
				t.Fatalf("expected amount field error in %v", ve)
			}
			if fe.Reason != ledger.ReasonInvalidAmount || fe.MoneyReason != tc.wantReason {
				t.Errorf("field error = (%q, %q), want (%q, %q)", fe.Reason, fe.MoneyReason, ledger.ReasonInvalidAmount, tc.wantReason)
			}
		})
	}

	// Non-amount field errors (including cross-account category == nonexistent category, and archived category).
	fieldCases := []struct {
		name       string
		in         ledger.Input
		wantField  string
		wantReason ledger.Reason
	}{
		{
			name:       "missing category",
			in:         ledger.Input{Amount: "100", CategoryID: "", OccurredOn: "2026-12-04"},
			wantField:  "category",
			wantReason: ledger.ReasonCategoryRequired,
		},
		{
			name:       "nonexistent category",
			in:         ledger.Input{Amount: "100", CategoryID: "doesnotexist123", OccurredOn: "2026-12-04"},
			wantField:  "category",
			wantReason: ledger.ReasonCategoryInvalid,
		},
		{
			name:       "category from another account treated identically to nonexistent",
			in:         ledger.Input{Amount: "100", CategoryID: f.catB, OccurredOn: "2026-12-04"},
			wantField:  "category",
			wantReason: ledger.ReasonCategoryInvalid,
		},
		{
			name:       "archived category rejected",
			in:         ledger.Input{Amount: "100", CategoryID: f.archCatA, OccurredOn: "2026-12-04"},
			wantField:  "category",
			wantReason: ledger.ReasonCategoryArchived,
		},
		{
			name:       "missing date",
			in:         ledger.Input{Amount: "100", CategoryID: f.foodCatA, OccurredOn: ""},
			wantField:  "occurred_on",
			wantReason: ledger.ReasonDateRequired,
		},
		{
			name:       "invalid calendar date",
			in:         ledger.Input{Amount: "100", CategoryID: f.foodCatA, OccurredOn: "2026-02-30"},
			wantField:  "occurred_on",
			wantReason: ledger.ReasonDateInvalid,
		},
		{
			name:       "invalid payment method",
			in:         ledger.Input{Amount: "100", CategoryID: f.foodCatA, OccurredOn: "2026-12-04", PaymentMethod: "crypto"},
			wantField:  "payment_method",
			wantReason: ledger.ReasonPaymentMethodInvalid,
		},
		{
			name:       "note over 500 runes",
			in:         ledger.Input{Amount: "100", CategoryID: f.foodCatA, OccurredOn: "2026-12-04", Note: strings.Repeat("a", 501)},
			wantField:  "note",
			wantReason: ledger.ReasonNoteTooLong,
		},
	}

	for _, tc := range fieldCases {
		t.Run("create_"+tc.name, func(t *testing.T) {
			_, err := f.svc.Create(ctx, f.accountA, f.userA, tc.in)
			var ve *ledger.ValidationError
			if !errors.As(err, &ve) {
				t.Fatalf("expected ValidationError, got %T (%v)", err, err)
			}
			fe, ok := ve.HasField(tc.wantField)
			if !ok || fe.Reason != tc.wantReason {
				t.Errorf("got field error (%v, %v), want (%q, %q)", ok, fe, tc.wantField, tc.wantReason)
			}
		})
	}

	// Update succeeds for owner and validates category/amount.
	updated, err := f.svc.Update(ctx, f.accountA, created.ID, ledger.Input{
		Amount:        "2k",
		CategoryID:    f.otherCatA,
		OccurredOn:    "2026-12-05",
		PaymentMethod: "cash",
		Note:          "updated note",
	})
	if err != nil {
		t.Fatalf("Update failed: %v", err)
	}
	if updated.AmountMinor != 200000 || updated.CategoryID != f.otherCatA || updated.Note != "updated note" {
		t.Errorf("unexpected updated entry: %+v", updated)
	}

	// Update with another account's category is rejected with ReasonCategoryInvalid.
	_, err = f.svc.Update(ctx, f.accountA, created.ID, ledger.Input{
		Amount:     "200",
		CategoryID: f.catB,
		OccurredOn: "2026-12-05",
	})
	var ve *ledger.ValidationError
	if !errors.As(err, &ve) {
		t.Fatalf("expected ValidationError on cross-account category update, got %v", err)
	}
	if fe, ok := ve.HasField("category"); !ok || fe.Reason != ledger.ReasonCategoryInvalid {
		t.Errorf("expected category invalid error, got %+v", fe)
	}
}

func TestAccountScopingSoftDeleteAndRestore(t *testing.T) {
	f := newFixture(t, nil)
	ctx := context.Background()

	eA, err := f.svc.Create(ctx, f.accountA, f.userA, ledger.Input{
		Amount:     "250",
		CategoryID: f.foodCatA,
		OccurredOn: "2026-12-04",
		Note:       "account A lunch",
	})
	if err != nil {
		t.Fatalf("Create A failed: %v", err)
	}
	_, err = f.svc.Create(ctx, f.accountB, f.userB, ledger.Input{
		Amount:     "900",
		CategoryID: f.catB,
		OccurredOn: "2026-12-04",
		Note:       "account B lunch",
	})
	if err != nil {
		t.Fatalf("Create B failed: %v", err)
	}

	// Account B cannot Get, Update, SoftDelete, or Restore Account A's entry -> ErrNotFound.
	if _, err := f.svc.Get(ctx, f.accountB, eA.ID); !errors.Is(err, ledger.ErrNotFound) {
		t.Errorf("Get other account = %v, want ErrNotFound", err)
	}
	if _, err := f.svc.Update(ctx, f.accountB, eA.ID, ledger.Input{Amount: "10", CategoryID: f.catB, OccurredOn: "2026-12-04"}); !errors.Is(err, ledger.ErrNotFound) {
		t.Errorf("Update other account = %v, want ErrNotFound", err)
	}
	if _, err := f.svc.SoftDelete(ctx, f.accountB, eA.ID); !errors.Is(err, ledger.ErrNotFound) {
		t.Errorf("SoftDelete other account = %v, want ErrNotFound", err)
	}
	if _, err := f.svc.Restore(ctx, f.accountB, eA.ID); !errors.Is(err, ledger.ErrNotFound) {
		t.Errorf("Restore other account = %v, want ErrNotFound", err)
	}

	// List for A only sees A's entry and total.
	resA, err := f.svc.List(ctx, f.accountA, ledger.ListFilter{Month: "2026-12"}, "", 25)
	if err != nil {
		t.Fatalf("List A failed: %v", err)
	}
	if len(resA.Entries) != 1 || resA.TotalMinor != 25000 {
		t.Fatalf("List A = (%d rows, total %d), want (1, 25000)", len(resA.Entries), resA.TotalMinor)
	}

	// Soft-delete hides row from List, Get, Recent, and Total.
	if _, err := f.svc.SoftDelete(ctx, f.accountA, eA.ID); err != nil {
		t.Fatalf("SoftDelete A failed: %v", err)
	}
	if _, err := f.svc.Get(ctx, f.accountA, eA.ID); !errors.Is(err, ledger.ErrNotFound) {
		t.Errorf("Get deleted entry = %v, want ErrNotFound", err)
	}
	resAfterDel, err := f.svc.List(ctx, f.accountA, ledger.ListFilter{Month: "2026-12"}, "", 25)
	if err != nil {
		t.Fatalf("List after delete failed: %v", err)
	}
	if len(resAfterDel.Entries) != 0 || resAfterDel.TotalMinor != 0 {
		t.Fatalf("List after delete = (%d rows, total %d), want (0, 0)", len(resAfterDel.Entries), resAfterDel.TotalMinor)
	}
	recentDel, err := f.svc.Recent(ctx, f.accountA, 5)
	if err != nil || len(recentDel) != 0 {
		t.Fatalf("Recent after delete = (%d, %v), want (0, nil)", len(recentDel), err)
	}

	// Restore brings it back.
	restored, err := f.svc.Restore(ctx, f.accountA, eA.ID)
	if err != nil {
		t.Fatalf("Restore A failed: %v", err)
	}
	if restored.ID != eA.ID || restored.DeletedAt != "" {
		t.Errorf("restored = %+v, want active entry %q", restored, eA.ID)
	}
	resAfterRestore, err := f.svc.List(ctx, f.accountA, ledger.ListFilter{Month: "2026-12"}, "", 25)
	if err != nil {
		t.Fatalf("List after restore failed: %v", err)
	}
	if len(resAfterRestore.Entries) != 1 || resAfterRestore.TotalMinor != 25000 {
		t.Fatalf("List after restore = (%d, %d), want (1, 25000)", len(resAfterRestore.Entries), resAfterRestore.TotalMinor)
	}
}

func TestKeysetPagingTotalAndMidPagingInsert(t *testing.T) {
	f := newFixture(t, nil)
	ctx := context.Background()

	// Create 32 entries ALL on the exact same date to stress tie-breaking on (occurred_on, created, id).
	var expectedTotal int64
	createdIDs := map[string]bool{}
	for i := 1; i <= 32; i++ {
		amt := fmt.Sprintf("%d", i*10)
		expectedTotal += int64(i * 10 * 100)
		e, err := f.svc.Create(ctx, f.accountA, f.userA, ledger.Input{
			Amount:     amt,
			CategoryID: f.foodCatA,
			OccurredOn: "2026-12-10",
			Note:       fmt.Sprintf("same-day entry %02d", i),
		})
		if err != nil {
			t.Fatalf("Create %d failed: %v", i, err)
		}
		createdIDs[e.ID] = true
	}

	// Page 1: 25 entries, TotalMinor covers ALL 32 rows.
	page1, err := f.svc.List(ctx, f.accountA, ledger.ListFilter{Month: "2026-12"}, "", 25)
	if err != nil {
		t.Fatalf("List page 1 failed: %v", err)
	}
	if len(page1.Entries) != 25 {
		t.Fatalf("page 1 count = %d, want 25", len(page1.Entries))
	}
	if page1.NextCursor == "" {
		t.Fatal("expected non-empty NextCursor on page 1")
	}
	if page1.TotalMinor != expectedTotal {
		t.Errorf("page 1 TotalMinor = %d, want %d (sum of all 32 entries)", page1.TotalMinor, expectedTotal)
	}

	// Insert a BRAND NEW entry on a newer date mid-paging; keyset paging must NOT duplicate or skip rows!
	inserted, err := f.svc.Create(ctx, f.accountA, f.userA, ledger.Input{
		Amount:     "500",
		CategoryID: f.foodCatA,
		OccurredOn: "2026-12-15",
		Note:       "mid-paging insert",
	})
	if err != nil {
		t.Fatalf("mid-paging Create failed: %v", err)
	}

	page2, err := f.svc.List(ctx, f.accountA, ledger.ListFilter{Month: "2026-12"}, page1.NextCursor, 25)
	if err != nil {
		t.Fatalf("List page 2 failed: %v", err)
	}
	if len(page2.Entries) != 7 {
		t.Fatalf("page 2 count = %d, want 7 (remaining rows without duplicates)", len(page2.Entries))
	}
	if page2.NextCursor != "" {
		t.Errorf("expected empty NextCursor on final page, got %q", page2.NextCursor)
	}
	if page2.TotalMinor != expectedTotal+50000 {
		t.Errorf("page 2 TotalMinor = %d, want %d", page2.TotalMinor, expectedTotal+50000)
	}

	// Verify page1 + page2 cover the exact original 32 IDs with zero duplicates and zero overlap.
	seen := map[string]bool{}
	for _, e := range append(page1.Entries, page2.Entries...) {
		if seen[e.ID] {
			t.Errorf("duplicate ID %q across keyset pages", e.ID)
		}
		if e.ID == inserted.ID {
			t.Errorf("newer mid-paging insert %q leaked into page 2", inserted.ID)
		}
		seen[e.ID] = true
	}
	if len(seen) != len(createdIDs) {
		t.Errorf("total distinct paged entries = %d, want %d", len(seen), len(createdIDs))
	}

	// Invalid cursor rejected with ErrCursorInvalid.
	if _, err := f.svc.List(ctx, f.accountA, ledger.ListFilter{Month: "2026-12"}, "!!!not-base64!!!", 25); !errors.Is(err, ledger.ErrCursorInvalid) {
		t.Errorf("invalid cursor err = %v, want ErrCursorInvalid", err)
	}
}

func TestMonthBoundariesInAppTZ(t *testing.T) {
	// 2026-11-30 20:00:00 UTC is ALREADY 2026-12-01 01:30:00 in Asia/Kolkata (+05:30)!
	utcTime := time.Date(2026, 11, 30, 20, 0, 0, 0, time.UTC)
	f := newFixture(t, func() time.Time { return utcTime })
	ctx := context.Background()

	if got := f.svc.Today(); got != "2026-12-01" {
		t.Fatalf("Today() in IST = %q, want 2026-12-01", got)
	}
	if got := f.svc.CurrentMonth(); got != "2026-12" {
		t.Fatalf("CurrentMonth() in IST = %q, want 2026-12", got)
	}

	// Seed boundary dates: Nov 30, Dec 1, Dec 31, Jan 1.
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
			t.Fatalf("Create(%s) failed: %v", d.date, err)
		}
	}

	// Default month filter (empty -> 2026-12 in IST) must include ONLY Dec 1 and Dec 31.
	res, err := f.svc.List(ctx, f.accountA, ledger.ListFilter{}, "", 25)
	if err != nil {
		t.Fatalf("List default month failed: %v", err)
	}
	if res.Month != "2026-12" {
		t.Errorf("resolved Month = %q, want 2026-12", res.Month)
	}
	if len(res.Entries) != 2 || res.TotalMinor != 50000 {
		t.Fatalf("Dec list = (%d entries, total %d), want (2, 50000)", len(res.Entries), res.TotalMinor)
	}
	if res.Entries[0].OccurredOn != "2026-12-31" || res.Entries[1].OccurredOn != "2026-12-01" {
		t.Errorf("unexpected Dec entry dates: %+v", res.Entries)
	}

	// Months includes 2027-01, 2026-12, 2026-11 newest first.
	months, err := f.svc.Months(ctx, f.accountA)
	if err != nil {
		t.Fatalf("Months failed: %v", err)
	}
	wantMonths := []string{"2027-01", "2026-12", "2026-11"}
	if strings.Join(months, ",") != strings.Join(wantMonths, ",") {
		t.Errorf("Months = %v, want %v", months, wantMonths)
	}

	// Invalid month rejected.
	if _, err := f.svc.List(ctx, f.accountA, ledger.ListFilter{Month: "2026-13"}, "", 25); !errors.Is(err, ledger.ErrMonthInvalid) {
		t.Errorf("invalid month err = %v, want ErrMonthInvalid", err)
	}
}

func TestSearchEscapesLikeWildcards(t *testing.T) {
	f := newFixture(t, nil)
	ctx := context.Background()

	notes := []string{
		"100% cotton shirt",
		"1000 cotton shirt",
		"tea_bag pack",
		"teaxbag pack",
	}
	for _, note := range notes {
		if _, err := f.svc.Create(ctx, f.accountA, f.userA, ledger.Input{
			Amount:     "100",
			CategoryID: f.foodCatA,
			OccurredOn: "2026-12-04",
			Note:       note,
		}); err != nil {
			t.Fatalf("Create(%q) failed: %v", note, err)
		}
	}

	// Searching "100%" must match ONLY "100% cotton shirt", not "1000 cotton shirt".
	resPct, err := f.svc.List(ctx, f.accountA, ledger.ListFilter{Month: "2026-12", Query: "100%"}, "", 25)
	if err != nil {
		t.Fatalf("List(100%%) failed: %v", err)
	}
	if len(resPct.Entries) != 1 || resPct.Entries[0].Note != "100% cotton shirt" {
		t.Errorf("List(100%%) = %+v, want only '100%% cotton shirt'", resPct.Entries)
	}

	// Searching "tea_bag" must match ONLY "tea_bag pack", not "teaxbag pack".
	resUnder, err := f.svc.List(ctx, f.accountA, ledger.ListFilter{Month: "2026-12", Query: "TEA_BAG"}, "", 25)
	if err != nil {
		t.Fatalf("List(TEA_BAG) failed: %v", err)
	}
	if len(resUnder.Entries) != 1 || resUnder.Entries[0].Note != "tea_bag pack" {
		t.Errorf("List(TEA_BAG) = %+v, want only 'tea_bag pack'", resUnder.Entries)
	}
}

func TestCategoriesOrderWithOtherLast(t *testing.T) {
	f := newFixture(t, nil)
	ctx := context.Background()

	// Add a category starting with "Z" to ensure "Other" still sorts LAST even after "Z...".
	catCol, _ := f.app.FindCollectionByNameOrId("categories")
	zCat := core.NewRecord(catCol)
	zCat.Set("account", f.accountA)
	zCat.Set("name", "Zebra Supplies")
	zCat.Set("archived", false)
	if err := f.app.Save(zCat); err != nil {
		t.Fatalf("save Zebra Supplies failed: %v", err)
	}

	cats, err := f.svc.Categories(ctx, f.accountA)
	if err != nil {
		t.Fatalf("Categories failed: %v", err)
	}
	if len(cats) != 11 { // 10 active defaults + Zebra Supplies (Archived Cat excluded!)
		t.Fatalf("Categories count = %d, want 11", len(cats))
	}
	for _, c := range cats {
		if c.Archived {
			t.Errorf("archived category %q returned by Categories()", c.Name)
		}
	}
	if cats[len(cats)-1].Name != "Other" {
		t.Errorf("last category = %q, want Other", cats[len(cats)-1].Name)
	}
	if cats[len(cats)-2].Name != "Zebra Supplies" {
		t.Errorf("second-to-last category = %q, want Zebra Supplies", cats[len(cats)-2].Name)
	}
	if cats[0].Name != "Bills & Utilities" {
		t.Errorf("first category = %q, want Bills & Utilities", cats[0].Name)
	}
}

func TestRecentDefaultLimitAndAccountScoping(t *testing.T) {
	f := newFixture(t, nil)
	ctx := context.Background()

	// Create 12 entries for Account A and 2 for Account B.
	var createdA []ledger.Entry
	for i := 1; i <= 12; i++ {
		e, err := f.svc.Create(ctx, f.accountA, f.userA, ledger.Input{
			Amount:     fmt.Sprintf("%d0", i),
			CategoryID: f.foodCatA,
			OccurredOn: "2026-12-04",
			Note:       fmt.Sprintf("A-entry-%d", i),
		})
		if err != nil {
			t.Fatalf("Create A %d: %v", i, err)
		}
		createdA = append(createdA, e)
		time.Sleep(5 * time.Millisecond)
	}
	for i := 1; i <= 2; i++ {
		if _, err := f.svc.Create(ctx, f.accountB, f.userB, ledger.Input{
			Amount:     "99",
			CategoryID: f.catB,
			OccurredOn: "2026-12-04",
			Note:       fmt.Sprintf("B-entry-%d", i),
		}); err != nil {
			t.Fatalf("Create B %d: %v", i, err)
		}
	}

	// Soft-delete the newest Account A entry; it must not appear in Recent.
	if _, err := f.svc.SoftDelete(ctx, f.accountA, createdA[11].ID); err != nil {
		t.Fatalf("SoftDelete newest A: %v", err)
	}

	// limit <= 0 must default to DefaultRecentLimit (10).
	recentA, err := f.svc.Recent(ctx, f.accountA, 0)
	if err != nil {
		t.Fatalf("Recent A: %v", err)
	}
	if len(recentA) != ledger.DefaultRecentLimit {
		t.Fatalf("Recent A len = %d, want %d", len(recentA), ledger.DefaultRecentLimit)
	}
	for _, e := range recentA {
		if e.ID == createdA[11].ID {
			t.Errorf("soft-deleted entry %q appeared in Recent", e.ID)
		}
		if e.AccountID != f.accountA {
			t.Errorf("other-account entry %q leaked into Recent A", e.ID)
		}
	}

	recentB, err := f.svc.Recent(ctx, f.accountB, 10)
	if err != nil {
		t.Fatalf("Recent B: %v", err)
	}
	if len(recentB) != 2 {
		t.Fatalf("Recent B len = %d, want 2", len(recentB))
	}
}

func TestMonthsCapCurrentMonthAndEdgeErrors(t *testing.T) {
	// Also exercise New(app, nil) defaulting location to UTC.
	f := newFixture(t, func() time.Time {
		return time.Date(2026, 12, 10, 12, 0, 0, 0, time.UTC)
	})
	utcSvc := ledger.New(f.app, nil).WithNow(func() time.Time {
		return time.Date(2026, 12, 10, 12, 0, 0, 0, time.UTC)
	})
	if got := utcSvc.Today(); got != "2026-12-10" {
		t.Fatalf("utcSvc.Today() = %q, want 2026-12-10", got)
	}

	ctx := context.Background()

	// Seed 38 distinct prior months for Account A (no entry in current month 2026-12),
	// plus 1 deleted month and 1 distinct month for Account B.
	base := time.Date(2026, 11, 15, 0, 0, 0, 0, time.UTC)
	for i := 0; i < 38; i++ {
		d := base.AddDate(0, -i, 0).Format(ledger.DateLayout)
		if _, err := f.svc.Create(ctx, f.accountA, f.userA, ledger.Input{
			Amount:     "10",
			CategoryID: f.foodCatA,
			OccurredOn: d,
		}); err != nil {
			t.Fatalf("Create month %d (%s): %v", i, d, err)
		}
	}
	delMonthEntry, err := f.svc.Create(ctx, f.accountA, f.userA, ledger.Input{
		Amount:     "10",
		CategoryID: f.foodCatA,
		OccurredOn: "2027-02-05",
	})
	if err != nil {
		t.Fatalf("Create deleted future month: %v", err)
	}
	if _, err := f.svc.SoftDelete(ctx, f.accountA, delMonthEntry.ID); err != nil {
		t.Fatalf("SoftDelete future month: %v", err)
	}
	if _, err := f.svc.Create(ctx, f.accountB, f.userB, ledger.Input{
		Amount:     "10",
		CategoryID: f.catB,
		OccurredOn: "2027-03-05",
	}); err != nil {
		t.Fatalf("Create Account B future month: %v", err)
	}

	months, err := f.svc.Months(ctx, f.accountA)
	if err != nil {
		t.Fatalf("Months: %v", err)
	}
	if len(months) != ledger.MaxMonthsReturned {
		t.Fatalf("Months len = %d, want cap %d", len(months), ledger.MaxMonthsReturned)
	}
	if months[0] != "2026-12" {
		t.Errorf("Months[0] = %q, want current month 2026-12", months[0])
	}
	for _, m := range months {
		if m == "2027-02" || m == "2027-03" {
			t.Errorf("unexpected deleted or other-account month %q in Months", m)
		}
	}

	// CRUD and cursor edge errors.
	if _, err := f.svc.Get(ctx, f.accountA, ""); !errors.Is(err, ledger.ErrNotFound) {
		t.Errorf("Get blank id err = %v, want ErrNotFound", err)
	}
	if _, err := f.svc.SoftDelete(ctx, f.accountA, delMonthEntry.ID); !errors.Is(err, ledger.ErrNotFound) {
		t.Errorf("SoftDelete already-deleted err = %v, want ErrNotFound", err)
	}
	if _, err := f.svc.Update(ctx, f.accountA, delMonthEntry.ID, ledger.Input{
		Amount: "20", CategoryID: f.foodCatA, OccurredOn: "2026-12-04",
	}); !errors.Is(err, ledger.ErrNotFound) {
		t.Errorf("Update deleted entry err = %v, want ErrNotFound", err)
	}

	active, err := f.svc.Create(ctx, f.accountA, f.userA, ledger.Input{
		Amount: "50", CategoryID: f.foodCatA, OccurredOn: "2026-12-04",
	})
	if err != nil {
		t.Fatalf("Create active: %v", err)
	}
	if _, err := f.svc.Restore(ctx, f.accountA, "nonexistentid999"); !errors.Is(err, ledger.ErrNotFound) {
		t.Errorf("Restore nonexistent err = %v, want ErrNotFound", err)
	}
	if restored, err := f.svc.Restore(ctx, f.accountA, active.ID); err != nil || restored.ID != active.ID {
		t.Errorf("idempotent Restore active = (%+v, %v), want active entry", restored, err)
	}
	if _, err := f.svc.Update(ctx, f.accountA, active.ID, ledger.Input{
		Amount: "-5", CategoryID: f.foodCatA, OccurredOn: "2026-12-04",
	}); err == nil {
		t.Fatal("Update invalid amount succeeded, want ValidationError")
	} else {
		var ve *ledger.ValidationError
		if !errors.As(err, &ve) {
			t.Errorf("Update validation error = %v, want *ValidationError", err)
		} else {
			_, hasAmount := ve.HasField("amount")
			_, hasNote := ve.HasField("note")
			if !hasAmount || hasNote || ve.Error() == "" {
				t.Errorf("Update validation error = %v (hasAmount=%v, hasNote=%v)", err, hasAmount, hasNote)
			}
		}
	}

	// Valid base64url but empty JSON object cursor rejected with ErrCursorInvalid.
	if _, err := f.svc.List(ctx, f.accountA, ledger.ListFilter{Month: "2026-12"}, "e30", 0); !errors.Is(err, ledger.ErrCursorInvalid) {
		t.Errorf("empty-json cursor err = %v, want ErrCursorInvalid", err)
	}

	// Error type methods distinguish reasons cleanly.
	if ledger.ErrNotFound.Error() == "" || errors.Is(ledger.ErrMonthInvalid, ledger.ErrCursorInvalid) {
		t.Errorf("Error.Error() or Error.Is() behaved unexpectedly")
	}

	// Cancelled context returns ctx.Err() promptly.
	cctx, cancel := context.WithCancel(ctx)
	cancel()
	if _, err := f.svc.List(cctx, f.accountA, ledger.ListFilter{}, "", 25); !errors.Is(err, context.Canceled) {
		t.Errorf("cancelled List err = %v, want context.Canceled", err)
	}
	if _, err := f.svc.Recent(cctx, f.accountA, 5); !errors.Is(err, context.Canceled) {
		t.Errorf("cancelled Recent err = %v, want context.Canceled", err)
	}
	if _, err := f.svc.Months(cctx, f.accountA); !errors.Is(err, context.Canceled) {
		t.Errorf("cancelled Months err = %v, want context.Canceled", err)
	}
	if _, err := f.svc.Categories(cctx, f.accountA); !errors.Is(err, context.Canceled) {
		t.Errorf("cancelled Categories err = %v, want context.Canceled", err)
	}
}

func TestCreateWithBillIDAccountIsolation(t *testing.T) {
	ctx := context.Background()
	f := newFixture(t, nil)

	billsCol, err := f.app.FindCollectionByNameOrId("recurring_bills")
	if err != nil {
		t.Fatalf("find recurring_bills: %v", err)
	}
	makeBill := func(acc, cat, name, deletedAt string) string {
		rec := core.NewRecord(billsCol)
		rec.Set("account", acc)
		rec.Set("name", name)
		rec.Set("amount_minor", 50000)
		rec.Set("category", cat)
		rec.Set("cycle", "monthly")
		rec.Set("due_date", "2026-12-10 00:00:00.000Z")
		rec.Set("anchor_day", 10)
		rec.Set("active", true)
		if deletedAt != "" {
			rec.Set("deleted_at", deletedAt)
		}
		if err := f.app.Save(rec); err != nil {
			t.Fatalf("save bill %s: %v", name, err)
		}
		return rec.Id
	}

	billA := makeBill(f.accountA, f.foodCatA, "Own Bill", "")
	deletedBillA := makeBill(f.accountA, f.foodCatA, "Deleted Bill", "2026-12-09 10:00:00.000Z")
	billB := makeBill(f.accountB, f.catB, "Account B Bill", "")

	// Valid own bill persists through Create, Get, List, Recent, and survives Update.
	created, err := f.svc.Create(ctx, f.accountA, f.userA, ledger.Input{
		Amount:        "500",
		CategoryID:    f.foodCatA,
		OccurredOn:    "2026-12-10",
		PaymentMethod: "upi",
		Note:          "Rent",
		BillID:        billA,
	})
	if err != nil {
		t.Fatalf("Create with valid BillID: %v", err)
	}
	if created.BillID != billA {
		t.Errorf("created.BillID = %q, want %q", created.BillID, billA)
	}

	got, err := f.svc.Get(ctx, f.accountA, created.ID)
	if err != nil {
		t.Fatalf("Get: %v", err)
	}
	if got.BillID != billA {
		t.Errorf("Get BillID = %q, want %q", got.BillID, billA)
	}

	listed, err := f.svc.List(ctx, f.accountA, ledger.ListFilter{Month: "2026-12"}, "", 25)
	if err != nil || len(listed.Entries) != 1 || listed.Entries[0].BillID != billA {
		t.Errorf("List = (%+v, %v), want BillID %q", listed, err, billA)
	}

	recent, err := f.svc.Recent(ctx, f.accountA, 5)
	if err != nil || len(recent) != 1 || recent[0].BillID != billA {
		t.Errorf("Recent = (%+v, %v), want BillID %q", recent, err, billA)
	}

	// Update does not clear or overwrite the existing bill link even if another BillID is passed.
	updated, err := f.svc.Update(ctx, f.accountA, created.ID, ledger.Input{
		Amount:     "550",
		CategoryID: f.foodCatA,
		OccurredOn: "2026-12-10",
		BillID:     billB,
	})
	if err != nil {
		t.Fatalf("Update: %v", err)
	}
	if updated.BillID != billA {
		t.Errorf("after Update, BillID = %q, want preserved %q", updated.BillID, billA)
	}

	// Unknown, soft-deleted, and second-account BillIDs are rejected cleanly.
	for _, tc := range []struct {
		name   string
		billID string
	}{
		{name: "unknown bill", billID: "missing999"},
		{name: "deleted bill", billID: deletedBillA},
		{name: "other account bill", billID: billB},
	} {
		t.Run(tc.name, func(t *testing.T) {
			_, err := f.svc.Create(ctx, f.accountA, f.userA, ledger.Input{
				Amount:     "100",
				CategoryID: f.foodCatA,
				OccurredOn: "2026-12-10",
				BillID:     tc.billID,
			})
			var ve *ledger.ValidationError
			if !errors.As(err, &ve) {
				t.Fatalf("err = %v, want *ValidationError", err)
			}
			fe, ok := ve.HasField("bill")
			if !ok || fe.Reason != ledger.ReasonNotFound {
				t.Errorf("ValidationError field bill = (%+v, %v), want ReasonNotFound", fe, ok)
			}
		})
	}
}

func TestListDateRangeAndValidation(t *testing.T) {
	// 2026-11-30 20:00:00 UTC is 2026-12-01 01:30:00 in Asia/Kolkata.
	utcTime := time.Date(2026, 11, 30, 20, 0, 0, 0, time.UTC)
	f := newFixture(t, func() time.Time { return utcTime })
	ctx := context.Background()

	tagTrip, err := f.svc.CreateTag(ctx, f.accountA, "Trip")
	if err != nil {
		t.Fatalf("CreateTag: %v", err)
	}

	// Account A active expenses across years/months.
	seed := []struct {
		date   string
		amount string
		cat    string
		note   string
		tags   []string
	}{
		{"2023-06-15", "100", f.foodCatA, "old-2023", nil},
		{"2026-01-01", "200", f.foodCatA, "start-boundary", []string{"Trip"}},
		{"2026-01-15", "300", f.otherCatA, "mid-jan-other", []string{"Trip"}},
		{"2026-02-10", "400", f.foodCatA, "feb-100%_match", []string{"Trip"}},
		{"2026-02-28", "500", f.foodCatA, "end-boundary", nil},
		{"2026-03-01", "600", f.foodCatA, "after-range", []string{"Trip"}},
	}
	for _, s := range seed {
		if _, err := f.svc.Create(ctx, f.accountA, f.userA, ledger.Input{
			Amount:     s.amount,
			CategoryID: s.cat,
			OccurredOn: s.date,
			Note:       s.note,
			Tags:       s.tags,
		}); err != nil {
			t.Fatalf("Create(%s): %v", s.date, err)
		}
	}

	// Trashed entry inside range must never appear.
	trashed, err := f.svc.Create(ctx, f.accountA, f.userA, ledger.Input{
		Amount:     "999",
		CategoryID: f.foodCatA,
		OccurredOn: "2026-01-20",
		Note:       "trashed-in-range",
		Tags:       []string{"Trip"},
	})
	if err != nil {
		t.Fatalf("Create trashed: %v", err)
	}
	if _, err := f.svc.SoftDelete(ctx, f.accountA, trashed.ID); err != nil {
		t.Fatalf("SoftDelete: %v", err)
	}

	// Incoming direction=in entry inside range must never appear.
	col, err := f.app.FindCollectionByNameOrId("ledger_entries")
	if err != nil {
		t.Fatalf("find ledger_entries: %v", err)
	}
	inRec := core.NewRecord(col)
	inRec.Set("account", f.accountA)
	inRec.Set("direction", "in")
	inRec.Set("amount_minor", 77700)
	inRec.Set("currency", "INR")
	inRec.Set("category", f.foodCatA)
	inRec.Set("occurred_on", "2026-01-25 00:00:00.000Z")
	inRec.Set("note", "income-in-range")
	inRec.Set("source", "manual")
	inRec.Set("created_by", f.userA)
	if err := f.app.Save(inRec); err != nil {
		t.Fatalf("save direction=in: %v", err)
	}

	// Account B entry inside range must never appear.
	if _, err := f.svc.Create(ctx, f.accountB, f.userB, ledger.Input{
		Amount:     "888",
		CategoryID: f.catB,
		OccurredOn: "2026-01-20",
		Note:       "account-b-in-range",
	}); err != nil {
		t.Fatalf("Create B: %v", err)
	}

	// 1. Inclusive on both ends; Month is ignored even if invalid/different.
	resBoth, err := f.svc.List(ctx, f.accountA, ledger.ListFilter{
		Month: "not-a-month",
		From:  "2026-01-01",
		To:    "2026-02-28",
	}, "", 25)
	if err != nil {
		t.Fatalf("List both ends: %v", err)
	}
	if resBoth.Month != "" {
		t.Errorf("range Month = %q, want empty", resBoth.Month)
	}
	if len(resBoth.Entries) != 4 || resBoth.TotalMinor != 140000 {
		t.Fatalf("both ends = (%d entries, total %d), want (4, 140000)", len(resBoth.Entries), resBoth.TotalMinor)
	}
	for _, e := range resBoth.Entries {
		if e.AccountID != f.accountA || e.Direction != "out" || e.Note == "trashed-in-range" || e.Note == "income-in-range" {
			t.Errorf("unexpected entry leaked into range: %+v", e)
		}
	}

	// 2. From only (open upper bound, >3 years from 2023-06-15 to 2026-03-01 is allowed since To is empty).
	resFromOnly, err := f.svc.List(ctx, f.accountA, ledger.ListFilter{
		Month: "2024-01",
		From:  "2026-02-10",
	}, "", 25)
	if err != nil {
		t.Fatalf("List from only: %v", err)
	}
	if len(resFromOnly.Entries) != 3 || resFromOnly.TotalMinor != 150000 {
		t.Fatalf("from only = (%d entries, total %d), want (3, 150000)", len(resFromOnly.Entries), resFromOnly.TotalMinor)
	}

	// 2b. Half-open range older than 1,096 days against today is allowed.
	resOldOpen, err := f.svc.List(ctx, f.accountA, ledger.ListFilter{
		From: "2020-01-01",
	}, "", 25)
	if err != nil {
		t.Fatalf("List half-open old From: %v", err)
	}
	if len(resOldOpen.Entries) != 6 || resOldOpen.TotalMinor != 210000 {
		t.Fatalf("half-open old From = (%d entries, total %d), want (6, 210000)", len(resOldOpen.Entries), resOldOpen.TotalMinor)
	}

	// 3. To only (open lower bound).
	resToOnly, err := f.svc.List(ctx, f.accountA, ledger.ListFilter{
		To: "2026-01-15",
	}, "", 25)
	if err != nil {
		t.Fatalf("List to only: %v", err)
	}
	if len(resToOnly.Entries) != 3 || resToOnly.TotalMinor != 60000 {
		t.Fatalf("to only = (%d entries, total %d), want (3, 60000)", len(resToOnly.Entries), resToOnly.TotalMinor)
	}

	// 4. Combined with category, tag, and query (with % wildcard escaped).
	resCombined, err := f.svc.List(ctx, f.accountA, ledger.ListFilter{
		From:       "2026-01-01",
		To:         "2026-03-01",
		CategoryID: f.foodCatA,
		TagID:      tagTrip.ID,
		Query:      "100%",
	}, "", 25)
	if err != nil {
		t.Fatalf("List combined: %v", err)
	}
	if len(resCombined.Entries) != 1 || resCombined.TotalMinor != 40000 || resCombined.Entries[0].Note != "feb-100%_match" {
		t.Fatalf("combined = (%+v, total %d), want 1 entry feb-100%%_match / 40000", resCombined.Entries, resCombined.TotalMinor)
	}

	// 5. Foreign tag ID returns 0 entries without leaking Account B's tag.
	foreignTag, err := f.svc.CreateTag(ctx, f.accountB, "ForeignTrip")
	if err != nil {
		t.Fatalf("CreateTag B: %v", err)
	}
	resForeignTag, err := f.svc.List(ctx, f.accountA, ledger.ListFilter{
		From:  "2026-01-01",
		To:    "2026-12-31",
		TagID: foreignTag.ID,
	}, "", 25)
	if err != nil || len(resForeignTag.Entries) != 0 || resForeignTag.TotalMinor != 0 {
		t.Fatalf("foreign tag list = (%+v, %v), want empty", resForeignTag, err)
	}

	// 6. 3-year boundary (1,096 days inclusive ok, 1,097 refused) & validation errors.
	okBoundaries := []struct {
		from, to string
	}{
		{"2023-01-01", "2025-12-31"}, // 365 + 366 + 365 = 1,096 days inclusive
		{"2021-01-01", "2024-01-01"}, // 365 + 365 + 365 + 1 = 1,096 days inclusive
		{"2024-02-29", "2024-02-29"}, // 1 day inclusive on leap day
	}
	for _, b := range okBoundaries {
		if _, err := f.svc.List(ctx, f.accountA, ledger.ListFilter{From: b.from, To: b.to}, "", 25); err != nil {
			t.Errorf("valid boundary %s..%s failed: %v", b.from, b.to, err)
		}
	}

	errCases := []struct {
		name string
		from string
		to   string
		want error
	}{
		{"malformed from", "2026-02-30", "", ledger.ErrRangeFromInvalid},
		{"short from", "2026-1-1", "2026-01-31", ledger.ErrRangeFromInvalid},
		{"malformed to", "2026-01-01", "not-a-date", ledger.ErrRangeToInvalid},
		{"non-leap to", "", "2026-02-29", ledger.ErrRangeToInvalid},
		{"from after to", "2026-02-01", "2026-01-31", ledger.ErrRangeOrder},
		{"1097 days leap span", "2023-01-01", "2026-01-01", ledger.ErrRangeTooWide},
		{"1097 days non-leap span", "2021-01-01", "2024-01-02", ledger.ErrRangeTooWide},
	}
	for _, tc := range errCases {
		t.Run(tc.name, func(t *testing.T) {
			_, err := f.svc.List(ctx, f.accountA, ledger.ListFilter{From: tc.from, To: tc.to}, "", 25)
			if !errors.Is(err, tc.want) {
				t.Errorf("List(%q, %q) err = %v, want %v", tc.from, tc.to, err, tc.want)
			}
		})
	}
}

func TestListDateRangeKeysetPagingAcrossMonths(t *testing.T) {
	f := newFixture(t, nil)
	ctx := context.Background()

	// Seed 32 active entries across 3 months with multiple entries sharing dates,
	// plus 1 trashed entry and 1 Account B entry inside the same range.
	var wantTotal int64
	wantIDs := map[string]bool{}
	dates := []string{"2026-10-15", "2026-11-05", "2026-11-05", "2026-12-01", "2026-12-01"}
	for i := 1; i <= 32; i++ {
		d := dates[i%len(dates)]
		wantTotal += int64(i * 1000)
		e, err := f.svc.Create(ctx, f.accountA, f.userA, ledger.Input{
			Amount:     fmt.Sprintf("%d", i*10),
			CategoryID: f.foodCatA,
			OccurredOn: d,
			Note:       fmt.Sprintf("range-row-%02d", i),
		})
		if err != nil {
			t.Fatalf("Create %d: %v", i, err)
		}
		wantIDs[e.ID] = true
	}
	trashed, err := f.svc.Create(ctx, f.accountA, f.userA, ledger.Input{
		Amount:     "999",
		CategoryID: f.foodCatA,
		OccurredOn: "2026-11-05",
		Note:       "trashed",
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f.svc.SoftDelete(ctx, f.accountA, trashed.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := f.svc.Create(ctx, f.accountB, f.userB, ledger.Input{
		Amount:     "888",
		CategoryID: f.catB,
		OccurredOn: "2026-11-05",
		Note:       "other-account",
	}); err != nil {
		t.Fatal(err)
	}

	filter := ledger.ListFilter{From: "2026-10-15", To: "2026-12-01"}
	page1, err := f.svc.List(ctx, f.accountA, filter, "", 25)
	if err != nil {
		t.Fatalf("page 1: %v", err)
	}
	if len(page1.Entries) != 25 || page1.NextCursor == "" || page1.TotalMinor != wantTotal {
		t.Fatalf("page 1 = (len=%d, cursor=%q, total=%d), want (25, non-empty, %d)", len(page1.Entries), page1.NextCursor, page1.TotalMinor, wantTotal)
	}

	page2, err := f.svc.List(ctx, f.accountA, filter, page1.NextCursor, 25)
	if err != nil {
		t.Fatalf("page 2: %v", err)
	}
	if len(page2.Entries) != 7 || page2.NextCursor != "" || page2.TotalMinor != wantTotal {
		t.Fatalf("page 2 = (len=%d, cursor=%q, total=%d), want (7, empty, %d)", len(page2.Entries), page2.NextCursor, page2.TotalMinor, wantTotal)
	}

	seen := map[string]bool{}
	for _, e := range append(page1.Entries, page2.Entries...) {
		if seen[e.ID] {
			t.Errorf("duplicate ID %q across range pages", e.ID)
		}
		if !wantIDs[e.ID] {
			t.Errorf("unexpected ID %q in range pages", e.ID)
		}
		seen[e.ID] = true
	}
	if len(seen) != len(wantIDs) {
		t.Errorf("paged %d distinct rows, want %d", len(seen), len(wantIDs))
	}
}
