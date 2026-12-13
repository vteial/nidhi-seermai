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
	"github.com/vteial/nidhi-seermai/internal/bills"
	"github.com/vteial/nidhi-seermai/internal/config"
	"github.com/vteial/nidhi-seermai/internal/money"
	"github.com/vteial/nidhi-seermai/internal/seed"
	_ "github.com/vteial/nidhi-seermai/migrations"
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

func TestApplyAdvanceAndPaidBillIDs(t *testing.T) {
	ctx := context.Background()
	f := newFixture(t, nil)

	// Month-end anchoring through 31 Jan -> 28 Feb (2026) -> 31 Mar.
	b31, err := f.svc.Create(ctx, f.accountA, bills.Input{
		Name:       "Rent 31st",
		Amount:     "15000",
		CategoryID: f.billsCatA,
		Cycle:      bills.CycleMonthly,
		DueDate:    "2026-01-31",
	})
	if err != nil {
		t.Fatalf("Create b31: %v", err)
	}

	// Wrong/blank due fails with ErrStale without mutating the record.
	for _, badDue := range []string{"", "2026-02-01", "not-a-date"} {
		if _, err := f.svc.ApplyAdvance(ctx, f.accountA, b31.ID, badDue, true); !errors.Is(err, bills.ErrStale) {
			t.Errorf("ApplyAdvance bad due %q err = %v, want ErrStale", badDue, err)
		}
	}

	advFeb, err := f.svc.ApplyAdvance(ctx, f.accountA, b31.ID, "2026-01-31", false)
	if err != nil {
		t.Fatalf("ApplyAdvance Jan->Feb: %v", err)
	}
	if advFeb.DueDateString() != "2026-02-28" || !advFeb.Active || advFeb.AnchorDay != 31 {
		t.Errorf("Feb advance = %+v, want due=2026-02-28 active=true anchor=31", advFeb)
	}

	// Using the stale Jan due date now fails.
	if _, err := f.svc.ApplyAdvance(ctx, f.accountA, b31.ID, "2026-01-31", false); !errors.Is(err, bills.ErrStale) {
		t.Errorf("stale Jan ApplyAdvance err = %v, want ErrStale", err)
	}

	advMar, err := f.svc.ApplyAdvance(ctx, f.accountA, b31.ID, "2026-02-28", false)
	if err != nil {
		t.Fatalf("ApplyAdvance Feb->Mar: %v", err)
	}
	if advMar.DueDateString() != "2026-03-31" {
		t.Errorf("Mar due = %q, want 2026-03-31", advMar.DueDateString())
	}

	// Quarterly & yearly across year end.
	qBill, err := f.svc.Create(ctx, f.accountA, bills.Input{
		Name: "Quarterly", Amount: "1200", CategoryID: f.billsCatA, Cycle: bills.CycleQuarterly, DueDate: "2026-11-30",
	})
	if err != nil {
		t.Fatal(err)
	}
	advQ, err := f.svc.ApplyAdvance(ctx, f.accountA, qBill.ID, "2026-11-30", false)
	if err != nil || advQ.DueDateString() != "2027-02-28" {
		t.Errorf("quarterly cross-year advance = (%q, %v), want 2027-02-28", advQ.DueDateString(), err)
	}

	// One-time bill rejects allowOnce=false (Skip) with ErrInactive, allows allowOnce=true (Pay) and settles.
	onceBill, err := f.svc.Create(ctx, f.accountA, bills.Input{
		Name: "Exam Fee", Amount: "500", CategoryID: f.billsCatA, Cycle: bills.CycleOnce, DueDate: "2026-12-20",
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f.svc.ApplyAdvance(ctx, f.accountA, onceBill.ID, "2026-12-20", false); !errors.Is(err, bills.ErrInactive) {
		t.Errorf("Skip once allowOnce=false err = %v, want ErrInactive", err)
	}
	settledOnce, err := f.svc.ApplyAdvance(ctx, f.accountA, onceBill.ID, "2026-12-20", true)
	if err != nil {
		t.Fatalf("Pay once allowOnce=true: %v", err)
	}
	if settledOnce.Active || settledOnce.DueDateString() != "2026-12-20" {
		t.Errorf("settled once = %+v, want active=false due=2026-12-20", settledOnce)
	}
	// Already settled -> ErrInactive.
	if _, err := f.svc.ApplyAdvance(ctx, f.accountA, onceBill.ID, "2026-12-20", true); !errors.Is(err, bills.ErrInactive) {
		t.Errorf("ApplyAdvance already settled err = %v, want ErrInactive", err)
	}

	// Paused -> ErrInactive; other account / unknown -> ErrNotFound.
	pausedBill, err := f.svc.Create(ctx, f.accountA, bills.Input{
		Name: "Paused", Amount: "100", CategoryID: f.billsCatA, Cycle: bills.CycleMonthly, DueDate: "2026-12-10",
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f.svc.SetActive(ctx, f.accountA, pausedBill.ID, false); err != nil {
		t.Fatal(err)
	}
	if _, err := f.svc.ApplyAdvance(ctx, f.accountA, pausedBill.ID, "2026-12-10", true); !errors.Is(err, bills.ErrInactive) {
		t.Errorf("ApplyAdvance paused err = %v, want ErrInactive", err)
	}
	if _, err := f.svc.ApplyAdvance(ctx, f.accountB, b31.ID, "2026-03-31", true); !errors.Is(err, bills.ErrNotFound) {
		t.Errorf("other account ApplyAdvance err = %v, want ErrNotFound", err)
	}
	if _, err := f.svc.ApplyAdvance(ctx, f.accountA, "missing999", "2026-03-31", true); !errors.Is(err, bills.ErrNotFound) {
		t.Errorf("unknown id ApplyAdvance err = %v, want ErrNotFound", err)
	}

	// PaidBillIDs returns only non-deleted linked entries for the requested account.
	leCol, err := f.app.FindCollectionByNameOrId("ledger_entries")
	if err != nil {
		t.Fatal(err)
	}
	usrA, _ := f.app.FindFirstRecordByFilter("users", "account = {:acc}", dbx.Params{"acc": f.accountA})
	usrCol, err := f.app.FindCollectionByNameOrId("users")
	if err != nil {
		t.Fatal(err)
	}
	usrB := core.NewRecord(usrCol)
	usrB.SetEmail("user-b@example.invalid")
	usrB.SetPassword("user-b-test-password")
	usrB.SetVerified(true)
	usrB.Set("account", f.accountB)
	if err := f.app.Save(usrB); err != nil {
		t.Fatalf("create userB: %v", err)
	}
	addEntry := func(acc, cat, billID, deletedAt string) {
		rec := core.NewRecord(leCol)
		rec.Set("account", acc)
		rec.Set("direction", "out")
		rec.Set("amount_minor", 10000)
		rec.Set("currency", "INR")
		rec.Set("category", cat)
		rec.Set("occurred_on", "2026-12-10 00:00:00.000Z")
		rec.Set("source", "manual")
		rec.Set("bill", billID)
		if deletedAt != "" {
			rec.Set("deleted_at", deletedAt)
		}
		if acc == f.accountA {
			rec.Set("created_by", usrA.Id)
		} else {
			rec.Set("created_by", usrB.Id)
		}
		if err := f.app.Save(rec); err != nil {
			t.Fatalf("save ledger_entries: %v", err)
		}
	}
	billB, err := f.svc.Create(ctx, f.accountB, bills.Input{
		Name: "Bill B", Amount: "200", CategoryID: f.catB, Cycle: bills.CycleOnce, DueDate: "2026-12-10",
	})
	if err != nil {
		t.Fatal(err)
	}
	addEntry(f.accountA, f.billsCatA, onceBill.ID, "")
	addEntry(f.accountA, f.billsCatA, pausedBill.ID, "2026-12-10 10:00:00.000Z") // soft-deleted entry ignored
	addEntry(f.accountA, f.billsCatA, "", "")                                    // unlinked entry ignored
	addEntry(f.accountB, f.catB, billB.ID, "")                                   // other account ignored

	paidA, err := f.svc.PaidBillIDs(ctx, f.accountA)
	if err != nil {
		t.Fatalf("PaidBillIDs accountA: %v", err)
	}
	if !paidA[onceBill.ID] || paidA[pausedBill.ID] || paidA[billB.ID] || len(paidA) != 1 {
		t.Errorf("PaidBillIDs(A) = %+v, want only %s", paidA, onceBill.ID)
	}
	paidB, err := f.svc.PaidBillIDs(ctx, f.accountB)
	if err != nil {
		t.Fatalf("PaidBillIDs accountB: %v", err)
	}
	if !paidB[billB.ID] || paidB[onceBill.ID] || len(paidB) != 1 {
		t.Errorf("PaidBillIDs(B) = %+v, want only %s", paidB, billB.ID)
	}
}

func TestRewindDue(t *testing.T) {
	f := newFixture(t, nil)
	ctx := context.Background()

	// 1. Monthly bill: advance twice (Jan 31 -> Feb 28 -> Mar 31), then RewindDue back to Feb 28.
	monthly, err := f.svc.Create(ctx, f.accountA, bills.Input{
		Name: "Rent", Amount: "15000", CategoryID: f.billsCatA, Cycle: bills.CycleMonthly, DueDate: "2026-01-31",
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f.svc.ApplyAdvance(ctx, f.accountA, monthly.ID, "2026-01-31", true); err != nil {
		t.Fatal(err)
	}
	if _, err := f.svc.ApplyAdvance(ctx, f.accountA, monthly.ID, "2026-02-28", true); err != nil {
		t.Fatal(err)
	}

	// Stale expectedDue fails with ErrStale and leaves due date at 2026-03-31.
	if _, err := f.svc.RewindDue(ctx, f.accountA, monthly.ID, "2026-02-28", "2026-02-28"); !errors.Is(err, bills.ErrStale) {
		t.Fatalf("stale RewindDue err = %v, want ErrStale", err)
	}
	got, err := f.svc.Get(ctx, f.accountA, monthly.ID)
	if err != nil || got.DueDateString() != "2026-03-31" {
		t.Fatalf("due after stale RewindDue = %q, err=%v", got.DueDateString(), err)
	}

	// Matching expectedDue rewinds to paidDue and keeps active=true & AnchorDay=31.
	rewound, err := f.svc.RewindDue(ctx, f.accountA, monthly.ID, "2026-02-28", "2026-03-31")
	if err != nil {
		t.Fatalf("RewindDue monthly failed: %v", err)
	}
	if rewound.DueDateString() != "2026-02-28" || !rewound.Active || rewound.AnchorDay != 31 {
		t.Errorf("rewound monthly = %+v, want due=2026-02-28 active=true anchor=31", rewound)
	}

	// 2. Paused recurring bill keeps active=false when rewound.
	if _, err := f.svc.SetActive(ctx, f.accountA, monthly.ID, false); err != nil {
		t.Fatal(err)
	}
	rewoundPaused, err := f.svc.RewindDue(ctx, f.accountA, monthly.ID, "2026-01-31", "2026-02-28")
	if err != nil {
		t.Fatalf("RewindDue paused monthly failed: %v", err)
	}
	if rewoundPaused.DueDateString() != "2026-01-31" || rewoundPaused.Active {
		t.Errorf("rewound paused monthly = %+v, want due=2026-01-31 active=false", rewoundPaused)
	}

	// 3. One-time bill: paid (becomes inactive), RewindDue reactivates it (active=true).
	once, err := f.svc.Create(ctx, f.accountA, bills.Input{
		Name: "Passport", Amount: "1500", CategoryID: f.billsCatA, Cycle: bills.CycleOnce, DueDate: "2026-12-15",
	})
	if err != nil {
		t.Fatal(err)
	}
	settled, err := f.svc.ApplyAdvance(ctx, f.accountA, once.ID, "2026-12-15", true)
	if err != nil || settled.Active {
		t.Fatalf("settled once = %+v, err=%v", settled, err)
	}
	rewoundOnce, err := f.svc.RewindDue(ctx, f.accountA, once.ID, "2026-12-15", "2026-12-15")
	if err != nil {
		t.Fatalf("RewindDue once failed: %v", err)
	}
	if rewoundOnce.DueDateString() != "2026-12-15" || !rewoundOnce.Active {
		t.Errorf("rewound once = %+v, want due=2026-12-15 active=true", rewoundOnce)
	}

	// 4. Other account and soft-deleted bill return ErrNotFound.
	if _, err := f.svc.RewindDue(ctx, f.accountB, monthly.ID, "2026-01-31", "2026-01-31"); !errors.Is(err, bills.ErrNotFound) {
		t.Errorf("cross-account RewindDue err = %v, want ErrNotFound", err)
	}
	if _, err := f.svc.SoftDelete(ctx, f.accountA, once.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := f.svc.RewindDue(ctx, f.accountA, once.ID, "2026-12-15", "2026-12-15"); !errors.Is(err, bills.ErrNotFound) {
		t.Errorf("deleted bill RewindDue err = %v, want ErrNotFound", err)
	}
}

func TestBillProjectValidationAndClosedRule(t *testing.T) {
	f := newFixture(t, nil)
	ctx := context.Background()

	projectsCol, err := f.app.FindCollectionByNameOrId("projects")
	if err != nil {
		t.Fatalf("find projects: %v", err)
	}
	makeProj := func(acc, name, status string) *core.Record {
		r := core.NewRecord(projectsCol)
		r.Set("account", acc)
		r.Set("name", name)
		r.Set("status", status)
		if err := f.app.Save(r); err != nil {
			t.Fatalf("save project %q: %v", name, err)
		}
		return r
	}

	openA := makeProj(f.accountA, "Kitchen", "open")
	otherOpenA := makeProj(f.accountA, "Bathroom", "open")
	closedA := makeProj(f.accountA, "Old Reno", "closed")
	openB := makeProj(f.accountB, "Foreign", "open")

	// 1. Foreign or nonexistent project rejected on Create.
	for _, badID := range []string{openB.Id, "doesnotexist"} {
		_, err := f.svc.Create(ctx, f.accountA, bills.Input{
			Name: "Internet", Amount: "999", CategoryID: f.billsCatA, Cycle: bills.CycleMonthly, DueDate: "2026-12-10",
			ProjectID: badID,
		})
		var ve *bills.ValidationError
		if !errors.As(err, &ve) {
			t.Fatalf("Create with bad project %q err = %v, want ValidationError", badID, err)
		}
		if fe, ok := ve.HasField("project"); !ok || fe.Reason != bills.ReasonProjectInvalid {
			t.Errorf("Create bad project %q field = (%+v, %v), want project_invalid", badID, fe, ok)
		}
	}

	// 2. Closed project rejected on Create.
	_, err = f.svc.Create(ctx, f.accountA, bills.Input{
		Name: "Internet", Amount: "999", CategoryID: f.billsCatA, Cycle: bills.CycleMonthly, DueDate: "2026-12-10",
		ProjectID: closedA.Id,
	})
	var ve *bills.ValidationError
	if !errors.As(err, &ve) {
		t.Fatalf("Create with closed project err = %v, want ValidationError", err)
	}
	if fe, ok := ve.HasField("project"); !ok || fe.Reason != bills.ReasonProjectClosed {
		t.Errorf("Create closed project field = (%+v, %v), want project_closed", fe, ok)
	}

	// 3. Open project accepted on Create and returned on Get and List.
	created, err := f.svc.Create(ctx, f.accountA, bills.Input{
		Name: "Tile Installment", Amount: "5000", CategoryID: f.billsCatA, Cycle: bills.CycleMonthly, DueDate: "2026-12-10",
		ProjectID: openA.Id,
	})
	if err != nil {
		t.Fatalf("Create with open project: %v", err)
	}
	if created.ProjectID != openA.Id || created.ProjectName != "Kitchen" {
		t.Fatalf("created bill project = (%q, %q), want (%q, Kitchen)", created.ProjectID, created.ProjectName, openA.Id)
	}
	got, err := f.svc.Get(ctx, f.accountA, created.ID)
	if err != nil || got.ProjectID != openA.Id || got.ProjectName != "Kitchen" {
		t.Fatalf("Get bill = (%+v, %v)", got, err)
	}
	list, err := f.svc.List(ctx, f.accountA, bills.ListOptions{})
	if err != nil || len(list) != 1 || list[0].ProjectID != openA.Id || list[0].ProjectName != "Kitchen" {
		t.Fatalf("List bills = (%+v, %v)", list, err)
	}

	// Bill without project cannot assign closed project on Update.
	plain, err := f.svc.Create(ctx, f.accountA, bills.Input{
		Name: "Plain", Amount: "100", CategoryID: f.billsCatA, Cycle: bills.CycleMonthly, DueDate: "2026-12-11",
	})
	if err != nil {
		t.Fatal(err)
	}
	_, err = f.svc.Update(ctx, f.accountA, plain.ID, bills.Input{
		Name: "Plain", Amount: "100", CategoryID: f.billsCatA, Cycle: bills.CycleMonthly, DueDate: "2026-12-11",
		ProjectID: closedA.Id,
	})
	if !errors.As(err, &ve) {
		t.Fatalf("Update plain bill to closed project err = %v", err)
	}
	if fe, ok := ve.HasField("project"); !ok || fe.Reason != bills.ReasonProjectClosed {
		t.Errorf("Update plain bill closed project field = (%+v, %v)", fe, ok)
	}

	// 4. Close openA: existing bill keeping openA on Update succeeds (PJ-8 / BP-1).
	openA.Set("status", "closed")
	if err := f.app.Save(openA); err != nil {
		t.Fatal(err)
	}
	kept, err := f.svc.Update(ctx, f.accountA, created.ID, bills.Input{
		Name: "Tile Installment 2", Amount: "5500", CategoryID: f.billsCatA, Cycle: bills.CycleMonthly, DueDate: "2026-12-10",
		ProjectID: openA.Id,
	})
	if err != nil {
		t.Fatalf("Update bill keeping closed project failed: %v", err)
	}
	if kept.ProjectID != openA.Id || kept.ProjectName != "Kitchen" {
		t.Fatalf("kept bill = %+v, want project Kitchen kept", kept)
	}

	// Switching away from closed project to another open project succeeds, and switching back to closed fails.
	switched, err := f.svc.Update(ctx, f.accountA, created.ID, bills.Input{
		Name: "Tile Installment 2", Amount: "5500", CategoryID: f.billsCatA, Cycle: bills.CycleMonthly, DueDate: "2026-12-10",
		ProjectID: otherOpenA.Id,
	})
	if err != nil || switched.ProjectID != otherOpenA.Id || switched.ProjectName != "Bathroom" {
		t.Fatalf("switch to other open project = (%+v, %v)", switched, err)
	}
	_, err = f.svc.Update(ctx, f.accountA, created.ID, bills.Input{
		Name: "Tile Installment 2", Amount: "5500", CategoryID: f.billsCatA, Cycle: bills.CycleMonthly, DueDate: "2026-12-10",
		ProjectID: openA.Id,
	})
	if !errors.As(err, &ve) {
		t.Fatalf("re-assign closed project err = %v", err)
	}
	if fe, ok := ve.HasField("project"); !ok || fe.Reason != bills.ReasonProjectClosed {
		t.Errorf("re-assign closed project field = (%+v, %v)", fe, ok)
	}

	// Update bill with foreign project fails.
	_, err = f.svc.Update(ctx, f.accountA, created.ID, bills.Input{
		Name: "Tile Installment 2", Amount: "5500", CategoryID: f.billsCatA, Cycle: bills.CycleMonthly, DueDate: "2026-12-10",
		ProjectID: openB.Id,
	})
	if !errors.As(err, &ve) {
		t.Fatalf("Update bill foreign project err = %v", err)
	}
	if fe, ok := ve.HasField("project"); !ok || fe.Reason != bills.ReasonProjectInvalid {
		t.Errorf("Update bill foreign project field = (%+v, %v)", fe, ok)
	}

	// SetActive, ApplyAdvance, RewindDue, SoftDelete, Restore preserve the bill's project.
	if paused, err := f.svc.SetActive(ctx, f.accountA, created.ID, false); err != nil || paused.ProjectID != otherOpenA.Id {
		t.Fatalf("SetActive(false) = (%+v, %v)", paused, err)
	}
	if resumed, err := f.svc.SetActive(ctx, f.accountA, created.ID, true); err != nil || resumed.ProjectID != otherOpenA.Id {
		t.Fatalf("SetActive(true) = (%+v, %v)", resumed, err)
	}
	if adv, err := f.svc.ApplyAdvance(ctx, f.accountA, created.ID, "2026-12-10", true); err != nil || adv.ProjectID != otherOpenA.Id {
		t.Fatalf("ApplyAdvance = (%+v, %v)", adv, err)
	}
	if rew, err := f.svc.RewindDue(ctx, f.accountA, created.ID, "2026-12-10", "2027-01-10"); err != nil || rew.ProjectID != otherOpenA.Id {
		t.Fatalf("RewindDue = (%+v, %v)", rew, err)
	}
	if del, err := f.svc.SoftDelete(ctx, f.accountA, created.ID); err != nil || del.ProjectID != otherOpenA.Id {
		t.Fatalf("SoftDelete = (%+v, %v)", del, err)
	}
	if rest, err := f.svc.Restore(ctx, f.accountA, created.ID); err != nil || rest.ProjectID != otherOpenA.Id {
		t.Fatalf("Restore = (%+v, %v)", rest, err)
	}
}
