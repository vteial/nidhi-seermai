package bills_test

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"testing"
	"time"

	"github.com/pocketbase/dbx"
	"github.com/pocketbase/pocketbase/core"
	"github.com/pocketbase/pocketbase/tests"
	"github.com/vteial/oorangadi/internal/bills"
	"github.com/vteial/oorangadi/internal/config"
	"github.com/vteial/oorangadi/internal/money"
	"github.com/vteial/oorangadi/internal/seed"
	_ "github.com/vteial/oorangadi/migrations"
)

type fixture struct {
	app       *tests.TestApp
	svc       *bills.Service
	accountA  string
	billsCatA string
	foodCatA  string
	archCatA  string
	accountB  string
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
	billsA, err := app.FindFirstRecordByFilter("categories", "account = {:acc} && name = 'Bills & Utilities'", dbx.Params{"acc": accA.Id})
	if err != nil {
		t.Fatalf("find Bills & Utilities failed: %v", err)
	}
	foodA, err := app.FindFirstRecordByFilter("categories", "account = {:acc} && name = 'Food & Dining'", dbx.Params{"acc": accA.Id})
	if err != nil {
		t.Fatalf("find Food & Dining failed: %v", err)
	}

	catCol, _ := app.FindCollectionByNameOrId("categories")
	archA := core.NewRecord(catCol)
	archA.Set("account", accA.Id)
	archA.Set("name", "Archived Cat")
	archA.Set("archived", true)
	if err := app.Save(archA); err != nil {
		t.Fatalf("create archived category failed: %v", err)
	}

	accCol, _ := app.FindCollectionByNameOrId("accounts")
	accB := core.NewRecord(accCol)
	accB.Set("name", "Second Account")
	accB.Set("type", "personal")
	if err := app.Save(accB); err != nil {
		t.Fatalf("create accountB failed: %v", err)
	}
	catB := core.NewRecord(catCol)
	catB.Set("account", accB.Id)
	catB.Set("name", "Account B Bills")
	catB.Set("archived", false)
	if err := app.Save(catB); err != nil {
		t.Fatalf("create catB failed: %v", err)
	}

	loc := istLoc(t)
	if nowFn == nil {
		nowFn = func() time.Time {
			return time.Date(2026, time.December, 6, 10, 0, 0, 0, loc)
		}
	}
	svc := bills.New(app, loc, nowFn)

	return fixture{
		app:       app,
		svc:       svc,
		accountA:  accA.Id,
		billsCatA: billsA.Id,
		foodCatA:  foodA.Id,
		archCatA:  archA.Id,
		accountB:  accB.Id,
		catB:      catB.Id,
	}
}

func boolPtr(v bool) *bool { return &v }

func TestCreateGetUpdateSetActiveSoftDeleteRestore(t *testing.T) {
	// 2026-12-05 20:00 UTC is 2026-12-06 01:30 Asia/Kolkata.
	fixedUTC := time.Date(2026, time.December, 5, 20, 0, 0, 0, time.FixedZone("UTC0", 0))
	f := newFixture(t, func() time.Time { return fixedUTC })
	ctx := context.Background()

	// Verify Today() uses APP_TZ.
	today, err := f.svc.Today()
	if err != nil {
		t.Fatalf("Today(): %v", err)
	}
	if today.Format(bills.DateLayout) != "2026-12-06" || today.Location().String() != "Asia/Kolkata" {
		t.Fatalf("Today() = %v, want 2026-12-06 Asia/Kolkata", today)
	}

	// Create using money.Parse formats ("₹1,250.50") and auto anchor day from due_date.
	created, err := f.svc.Create(ctx, f.accountA, bills.Input{
		Name:          "  Broadband Fiber  ",
		Amount:        "₹1,250.50",
		CategoryID:    f.billsCatA,
		PaymentMethod: "upi",
		Cycle:         bills.CycleMonthly,
		DueDate:       "2026-01-31",
		Note:          "  ACT fibernet  ",
	})
	if err != nil {
		t.Fatalf("Create failed: %v", err)
	}
	if created.Name != "Broadband Fiber" {
		t.Errorf("Name = %q, want Broadband Fiber", created.Name)
	}
	if created.AmountMinor != 125050 {
		t.Errorf("AmountMinor = %d, want 125050", created.AmountMinor)
	}
	if created.CategoryID != f.billsCatA || created.CategoryName != "Bills & Utilities" {
		t.Errorf("Category = (%q, %q), want (%q, Bills & Utilities)", created.CategoryID, created.CategoryName, f.billsCatA)
	}
	if created.PaymentMethod != "upi" || created.Cycle != bills.CycleMonthly {
		t.Errorf("PaymentMethod/Cycle = (%q, %q), want (upi, monthly)", created.PaymentMethod, created.Cycle)
	}
	if created.DueDateString() != "2026-01-31" || created.DueDate.Location().String() != "Asia/Kolkata" {
		t.Errorf("DueDate = %v, want 2026-01-31 Asia/Kolkata", created.DueDate)
	}
	if created.AnchorDay != 31 {
		t.Errorf("AnchorDay = %d, want 31", created.AnchorDay)
	}
	if !created.Active {
		t.Errorf("Active = false, want true")
	}

	// Verify DB row stores midnight in APP_TZ (2026-01-30 18:30:00.000Z), not UTC midnight.
	rawRec, err := f.app.FindRecordById("recurring_bills", created.ID)
	if err != nil {
		t.Fatalf("FindRecordById failed: %v", err)
	}
	if gotRawDue := rawRec.GetString("due_date"); gotRawDue != "2026-01-30 18:30:00.000Z" {
		t.Errorf("stored due_date = %q, want 2026-01-30 18:30:00.000Z", gotRawDue)
	}

	// Get round-trips cleanly.
	got, err := f.svc.Get(ctx, f.accountA, created.ID)
	if err != nil {
		t.Fatalf("Get failed: %v", err)
	}
	if got.ID != created.ID || got.AmountMinor != 125050 || got.DueDateString() != "2026-01-31" || got.AnchorDay != 31 {
		t.Errorf("Get = %+v, unexpected fields", got)
	}

	// Update due_date to 2026-02-28 keeping explicit anchorDay=31, then update only amount with AnchorDay=0
	// and verify AnchorDay 31 is preserved (does not drift to 28).
	updated, err := f.svc.Update(ctx, f.accountA, created.ID, bills.Input{
		Name:          "Broadband Fiber",
		Amount:        "1.2k",
		CategoryID:    f.billsCatA,
		PaymentMethod: "card",
		Cycle:         bills.CycleMonthly,
		DueDate:       "2026-02-28",
		AnchorDay:     31,
		Note:          "updated",
	})
	if err != nil {
		t.Fatalf("Update failed: %v", err)
	}
	if updated.AmountMinor != 120000 || updated.DueDateString() != "2026-02-28" || updated.AnchorDay != 31 {
		t.Errorf("Update = %+v, want amount=120000 due=2026-02-28 anchor=31", updated)
	}

	updatedKeepAnchor, err := f.svc.Update(ctx, f.accountA, created.ID, bills.Input{
		Name:       "Broadband Pro",
		Amount:     "1399",
		CategoryID: f.foodCatA,
		Cycle:      bills.CycleMonthly,
		DueDate:    "2026-02-28",
	})
	if err != nil {
		t.Fatalf("Update keeping anchor failed: %v", err)
	}
	if updatedKeepAnchor.AnchorDay != 31 || updatedKeepAnchor.AmountMinor != 139900 || updatedKeepAnchor.CategoryName != "Food & Dining" {
		t.Errorf("Update keeping anchor = %+v", updatedKeepAnchor)
	}

	// Updating due_date with AnchorDay=0 updates AnchorDay to the new day.
	updatedNewDate, err := f.svc.Update(ctx, f.accountA, created.ID, bills.Input{
		Name:       "Broadband Pro",
		Amount:     "1399",
		CategoryID: f.billsCatA,
		Cycle:      bills.CycleMonthly,
		DueDate:    "2026-03-15",
	})
	if err != nil {
		t.Fatalf("Update with new due_date failed: %v", err)
	}
	if updatedNewDate.AnchorDay != 15 || updatedNewDate.DueDateString() != "2026-03-15" {
		t.Errorf("Update new date = %+v, want AnchorDay=15 due=2026-03-15", updatedNewDate)
	}

	// SetActive(false) pauses bill; List(ActiveOnly=true) hides it; List(ActiveOnly=false) keeps it.
	paused, err := f.svc.SetActive(ctx, f.accountA, created.ID, false)
	if err != nil || paused.Active {
		t.Fatalf("SetActive(false) = (%+v, %v), want active=false", paused, err)
	}
	// Idempotent SetActive(false).
	if again, err := f.svc.SetActive(ctx, f.accountA, created.ID, false); err != nil || again.Active {
		t.Fatalf("SetActive(false) idempotent = (%+v, %v)", again, err)
	}

	second, err := f.svc.Create(ctx, f.accountA, bills.Input{
		Name:       "Rent",
		Amount:     "15000",
		CategoryID: f.billsCatA,
		Cycle:      bills.CycleMonthly,
		DueDate:    "2026-12-05",
		Active:     boolPtr(true),
	})
	if err != nil {
		t.Fatalf("Create second failed: %v", err)
	}

	activeList, err := f.svc.List(ctx, f.accountA, bills.ListOptions{ActiveOnly: true})
	if err != nil {
		t.Fatalf("List ActiveOnly: %v", err)
	}
	if len(activeList) != 1 || activeList[0].ID != second.ID {
		t.Errorf("List ActiveOnly = %+v, want only %s", activeList, second.ID)
	}

	allList, err := f.svc.List(ctx, f.accountA, bills.ListOptions{})
	if err != nil {
		t.Fatalf("List all non-deleted: %v", err)
	}
	if len(allList) != 2 || allList[0].ID != second.ID || allList[1].ID != created.ID {
		t.Errorf("List ordering = %+v, want active (%s) before paused (%s)", allList, second.ID, created.ID)
	}

	// Resume created bill.
	resumed, err := f.svc.SetActive(ctx, f.accountA, created.ID, true)
	if err != nil || !resumed.Active {
		t.Fatalf("SetActive(true) = (%+v, %v), want active=true", resumed, err)
	}

	// SoftDelete hides from Get and normal List, visible with IncludeDeleted.
	deleted, err := f.svc.SoftDelete(ctx, f.accountA, created.ID)
	if err != nil {
		t.Fatalf("SoftDelete failed: %v", err)
	}
	if deleted.DeletedAt == "" {
		t.Errorf("SoftDelete returned empty DeletedAt")
	}
	if _, err := f.svc.Get(ctx, f.accountA, created.ID); !errors.Is(err, bills.ErrNotFound) {
		t.Errorf("Get after SoftDelete err = %v, want ErrNotFound", err)
	}
	if _, err := f.svc.SoftDelete(ctx, f.accountA, created.ID); !errors.Is(err, bills.ErrNotFound) {
		t.Errorf("second SoftDelete err = %v, want ErrNotFound", err)
	}

	listAfterDel, err := f.svc.List(ctx, f.accountA, bills.ListOptions{})
	if err != nil || len(listAfterDel) != 1 || listAfterDel[0].ID != second.ID {
		t.Errorf("List after SoftDelete = (%+v, %v), want [%s]", listAfterDel, err, second.ID)
	}
	listWithDeleted, err := f.svc.List(ctx, f.accountA, bills.ListOptions{IncludeDeleted: true})
	if err != nil || len(listWithDeleted) != 2 {
		t.Errorf("List IncludeDeleted = (%d, %v), want 2", len(listWithDeleted), err)
	}

	// Restore brings it back cleanly and is idempotent.
	restored, err := f.svc.Restore(ctx, f.accountA, created.ID)
	if err != nil || restored.DeletedAt != "" || restored.ID != created.ID {
		t.Fatalf("Restore = (%+v, %v)", restored, err)
	}
	if restored2, err := f.svc.Restore(ctx, f.accountA, created.ID); err != nil || restored2.ID != created.ID {
		t.Fatalf("idempotent Restore = (%+v, %v)", restored2, err)
	}
}

func TestValidationRejections(t *testing.T) {
	f := newFixture(t, nil)
	ctx := context.Background()

	validInput := func() bills.Input {
		return bills.Input{
			Name:       "Electricity",
			Amount:     "500",
			CategoryID: f.billsCatA,
			Cycle:      bills.CycleMonthly,
			DueDate:    "2026-12-10",
		}
	}

	cases := []struct {
		name            string
		mutate          func(in *bills.Input)
		wantField       string
		wantReason      bills.Reason
		wantMoneyReason money.Reason
	}{
		{
			name:            "zero amount rejected",
			mutate:          func(in *bills.Input) { in.Amount = "0" },
			wantField:       "amount",
			wantReason:      bills.ReasonInvalidAmount,
			wantMoneyReason: money.ReasonZero,
		},
		{
			name:            "zero decimal amount rejected",
			mutate:          func(in *bills.Input) { in.Amount = "0.00" },
			wantField:       "amount",
			wantReason:      bills.ReasonInvalidAmount,
			wantMoneyReason: money.ReasonZero,
		},
		{
			name:            "negative amount rejected",
			mutate:          func(in *bills.Input) { in.Amount = "-1" },
			wantField:       "amount",
			wantReason:      bills.ReasonInvalidAmount,
			wantMoneyReason: money.ReasonNegative,
		},
		{
			name:            "negative decimal amount rejected",
			mutate:          func(in *bills.Input) { in.Amount = "-250.50" },
			wantField:       "amount",
			wantReason:      bills.ReasonInvalidAmount,
			wantMoneyReason: money.ReasonNegative,
		},
		{
			name:            "empty amount rejected",
			mutate:          func(in *bills.Input) { in.Amount = "   " },
			wantField:       "amount",
			wantReason:      bills.ReasonInvalidAmount,
			wantMoneyReason: money.ReasonEmpty,
		},
		{
			name:            "three decimals rejected",
			mutate:          func(in *bills.Input) { in.Amount = "12.345" },
			wantField:       "amount",
			wantReason:      bills.ReasonInvalidAmount,
			wantMoneyReason: money.ReasonTooPrecise,
		},
		{
			name:            "non-numeric amount rejected",
			mutate:          func(in *bills.Input) { in.Amount = "abc" },
			wantField:       "amount",
			wantReason:      bills.ReasonInvalidAmount,
			wantMoneyReason: money.ReasonInvalidChar,
		},
		{
			name:       "empty name rejected",
			mutate:     func(in *bills.Input) { in.Name = "" },
			wantField:  "name",
			wantReason: bills.ReasonNameRequired,
		},
		{
			name:       "whitespace-only name rejected",
			mutate:     func(in *bills.Input) { in.Name = "   \t  " },
			wantField:  "name",
			wantReason: bills.ReasonNameRequired,
		},
		{
			name:       "control character in name rejected",
			mutate:     func(in *bills.Input) { in.Name = "Rent\nExtra" },
			wantField:  "name",
			wantReason: bills.ReasonNameInvalid,
		},
		{
			name:       "nul rune in name rejected",
			mutate:     func(in *bills.Input) { in.Name = string(make([]rune, 101)) },
			wantField:  "name",
			wantReason: bills.ReasonNameInvalid,
		},
		{
			name: "printable name exceeding 100 runes rejected",
			mutate: func(in *bills.Input) {
				b := make([]rune, 101)
				for i := range b {
					b[i] = 'a'
				}
				in.Name = string(b)
			},
			wantField:  "name",
			wantReason: bills.ReasonNameTooLong,
		},
		{
			name:       "empty category rejected",
			mutate:     func(in *bills.Input) { in.CategoryID = "" },
			wantField:  "category",
			wantReason: bills.ReasonCategoryRequired,
		},
		{
			name:       "archived category rejected",
			mutate:     func(in *bills.Input) { in.CategoryID = f.archCatA },
			wantField:  "category",
			wantReason: bills.ReasonCategoryArchived,
		},
		{
			name:       "nonexistent category rejected",
			mutate:     func(in *bills.Input) { in.CategoryID = "doesnotexist123" },
			wantField:  "category",
			wantReason: bills.ReasonCategoryInvalid,
		},
		{
			name:       "other account category rejected",
			mutate:     func(in *bills.Input) { in.CategoryID = f.catB },
			wantField:  "category",
			wantReason: bills.ReasonCategoryInvalid,
		},
		{
			name:       "invalid payment method rejected",
			mutate:     func(in *bills.Input) { in.PaymentMethod = "crypto" },
			wantField:  "payment_method",
			wantReason: bills.ReasonPaymentMethodInvalid,
		},
		{
			name:       "empty cycle rejected",
			mutate:     func(in *bills.Input) { in.Cycle = "" },
			wantField:  "cycle",
			wantReason: bills.ReasonCycleRequired,
		},
		{
			name:       "invalid cycle rejected",
			mutate:     func(in *bills.Input) { in.Cycle = "weekly" },
			wantField:  "cycle",
			wantReason: bills.ReasonCycleInvalid,
		},
		{
			name:       "empty due date rejected",
			mutate:     func(in *bills.Input) { in.DueDate = "" },
			wantField:  "due_date",
			wantReason: bills.ReasonDueDateRequired,
		},
		{
			name:       "impossible due date rejected",
			mutate:     func(in *bills.Input) { in.DueDate = "2026-02-29" },
			wantField:  "due_date",
			wantReason: bills.ReasonDueDateInvalid,
		},
		{
			name:       "negative anchor day rejected",
			mutate:     func(in *bills.Input) { in.AnchorDay = -1 },
			wantField:  "anchor_day",
			wantReason: bills.ReasonAnchorDayInvalid,
		},
		{
			name:       "anchor day above 31 rejected",
			mutate:     func(in *bills.Input) { in.AnchorDay = 32 },
			wantField:  "anchor_day",
			wantReason: bills.ReasonAnchorDayInvalid,
		},
		{
			name: "note exceeding 500 runes rejected",
			mutate: func(in *bills.Input) {
				b := make([]rune, 501)
				for i := range b {
					b[i] = 'x'
				}
				in.Note = string(b)
			},
			wantField:  "note",
			wantReason: bills.ReasonNoteTooLong,
		},
	}

	// Also seed one valid bill to verify Update applies identical validation.
	seedBill, err := f.svc.Create(ctx, f.accountA, validInput())
	if err != nil {
		t.Fatalf("Create seedBill: %v", err)
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			in := validInput()
			tc.mutate(&in)

			_, createErr := f.svc.Create(ctx, f.accountA, in)
			if createErr == nil {
				t.Fatalf("Create succeeded, expected ValidationError on %s", tc.wantField)
			}
			var ve *bills.ValidationError
			if !errors.As(createErr, &ve) {
				t.Fatalf("Create error = %v, want *bills.ValidationError", createErr)
			}
			fe, ok := ve.HasField(tc.wantField)
			if !ok {
				t.Fatalf("ValidationError missing field %q: %v", tc.wantField, ve)
			}
			if fe.Reason != tc.wantReason {
				t.Errorf("FieldError[%q].Reason = %q, want %q", tc.wantField, fe.Reason, tc.wantReason)
			}
			if tc.wantMoneyReason != "" && fe.MoneyReason != tc.wantMoneyReason {
				t.Errorf("FieldError[%q].MoneyReason = %q, want %q", tc.wantField, fe.MoneyReason, tc.wantMoneyReason)
			}

			_, updateErr := f.svc.Update(ctx, f.accountA, seedBill.ID, in)
			if updateErr == nil {
				t.Fatalf("Update succeeded, expected ValidationError on %s", tc.wantField)
			}
			var uve *bills.ValidationError
			if !errors.As(updateErr, &uve) {
				t.Fatalf("Update error = %v, want *bills.ValidationError", updateErr)
			}
			if ufe, ok := uve.HasField(tc.wantField); !ok || ufe.Reason != tc.wantReason {
				t.Errorf("Update ValidationError = %v, want field %s:%s", uve, tc.wantField, tc.wantReason)
			}
		})
	}
}

func TestAccountIsolation(t *testing.T) {
	f := newFixture(t, nil)
	ctx := context.Background()

	billA, err := f.svc.Create(ctx, f.accountA, bills.Input{
		Name:       "Home Rent",
		Amount:     "25000",
		CategoryID: f.billsCatA,
		Cycle:      bills.CycleMonthly,
		DueDate:    "2026-12-01",
		Note:       "account A private",
	})
	if err != nil {
		t.Fatalf("Create billA failed: %v", err)
	}

	// Account B cannot Get, List, Update, SetActive, or SoftDelete Account A's bill.
	if _, err := f.svc.Get(ctx, f.accountB, billA.ID); !errors.Is(err, bills.ErrNotFound) {
		t.Errorf("Account B Get(billA) err = %v, want ErrNotFound", err)
	}
	if _, err := f.svc.Get(ctx, "", billA.ID); !errors.Is(err, bills.ErrNotFound) {
		t.Errorf("blank account Get(billA) err = %v, want ErrNotFound", err)
	}
	if _, err := f.svc.Get(ctx, f.accountA, ""); !errors.Is(err, bills.ErrNotFound) {
		t.Errorf("blank id Get err = %v, want ErrNotFound", err)
	}

	listB, err := f.svc.List(ctx, f.accountB, bills.ListOptions{IncludeDeleted: true})
	if err != nil {
		t.Fatalf("Account B List failed: %v", err)
	}
	if len(listB) != 0 {
		t.Errorf("Account B List returned %d bills (%+v), want 0", len(listB), listB)
	}

	if _, err := f.svc.Update(ctx, f.accountB, billA.ID, bills.Input{
		Name:       "Hijacked",
		Amount:     "1",
		CategoryID: f.catB,
		Cycle:      bills.CycleMonthly,
		DueDate:    "2026-12-02",
	}); !errors.Is(err, bills.ErrNotFound) {
		t.Errorf("Account B Update(billA) err = %v, want ErrNotFound", err)
	}

	if _, err := f.svc.SetActive(ctx, f.accountB, billA.ID, false); !errors.Is(err, bills.ErrNotFound) {
		t.Errorf("Account B SetActive(billA) err = %v, want ErrNotFound", err)
	}

	if _, err := f.svc.SoftDelete(ctx, f.accountB, billA.ID); !errors.Is(err, bills.ErrNotFound) {
		t.Errorf("Account B SoftDelete(billA) err = %v, want ErrNotFound", err)
	}

	// Verify Account A's bill remained completely intact.
	checkA, err := f.svc.Get(ctx, f.accountA, billA.ID)
	if err != nil {
		t.Fatalf("Get(billA) after B attempts failed: %v", err)
	}
	if checkA.Name != "Home Rent" || checkA.AmountMinor != 2500000 || !checkA.Active || checkA.DeletedAt != "" {
		t.Errorf("billA mutated by Account B attempts: %+v", checkA)
	}

	// Even after Account A soft-deletes billA, Account B cannot Restore it.
	if _, err := f.svc.SoftDelete(ctx, f.accountA, billA.ID); err != nil {
		t.Fatalf("Account A SoftDelete failed: %v", err)
	}
	if _, err := f.svc.Restore(ctx, f.accountB, billA.ID); !errors.Is(err, bills.ErrNotFound) {
		t.Errorf("Account B Restore(billA) err = %v, want ErrNotFound", err)
	}

	// Verify nil clock and cancelled context edge cases.
	noClockSvc := bills.New(f.app, nil, nil)
	if _, err := noClockSvc.Today(); !errors.Is(err, bills.ErrClockRequired) {
		t.Errorf("nil clock Today() err = %v, want ErrClockRequired", err)
	}
	if _, err := noClockSvc.SoftDelete(ctx, f.accountA, billA.ID); !errors.Is(err, bills.ErrClockRequired) {
		t.Errorf("nil clock SoftDelete() err = %v, want ErrClockRequired", err)
	}

	cctx, cancel := context.WithCancel(ctx)
	cancel()
	if _, err := f.svc.List(cctx, f.accountA, bills.ListOptions{}); !errors.Is(err, context.Canceled) {
		t.Errorf("cancelled List err = %v, want context.Canceled", err)
	}
	if _, err := f.svc.Get(cctx, f.accountA, billA.ID); !errors.Is(err, context.Canceled) {
		t.Errorf("cancelled Get err = %v, want context.Canceled", err)
	}
}
