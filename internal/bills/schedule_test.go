package bills_test

import (
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/vteial/nidhi-seermai/internal/bills"
)

func istLoc(t *testing.T) *time.Location {
	t.Helper()
	loc, err := time.LoadLocation("Asia/Kolkata")
	if err != nil {
		t.Fatalf("LoadLocation(Asia/Kolkata): %v", err)
	}
	return loc
}

func istDay(t *testing.T, y int, m time.Month, d int) time.Time {
	t.Helper()
	return bills.Day(y, m, d, istLoc(t))
}

func TestNextDue(t *testing.T) {
	loc := istLoc(t)

	cases := []struct {
		name      string
		due       time.Time
		cycle     bills.Cycle
		anchorDay int
		want      time.Time
		wantOK    bool
	}{
		{
			name:      "monthly 31 Jan to 28 Feb non-leap",
			due:       istDay(t, 2026, time.January, 31),
			cycle:     bills.CycleMonthly,
			anchorDay: 31,
			want:      istDay(t, 2026, time.February, 28),
			wantOK:    true,
		},
		{
			name:      "monthly 28 Feb back to 31 Mar with anchor 31",
			due:       istDay(t, 2026, time.February, 28),
			cycle:     bills.CycleMonthly,
			anchorDay: 31,
			want:      istDay(t, 2026, time.March, 31),
			wantOK:    true,
		},
		{
			name:      "monthly 31 Mar to 30 Apr with anchor 31",
			due:       istDay(t, 2026, time.March, 31),
			cycle:     bills.CycleMonthly,
			anchorDay: 31,
			want:      istDay(t, 2026, time.April, 30),
			wantOK:    true,
		},
		{
			name:      "monthly 30 Apr back to 31 May with anchor 31",
			due:       istDay(t, 2026, time.April, 30),
			cycle:     bills.CycleMonthly,
			anchorDay: 31,
			want:      istDay(t, 2026, time.May, 31),
			wantOK:    true,
		},
		{
			name:      "monthly 31 Jan to 29 Feb leap year",
			due:       istDay(t, 2028, time.January, 31),
			cycle:     bills.CycleMonthly,
			anchorDay: 31,
			want:      istDay(t, 2028, time.February, 29),
			wantOK:    true,
		},
		{
			name:      "monthly 29 Feb leap year back to 31 Mar",
			due:       istDay(t, 2028, time.February, 29),
			cycle:     bills.CycleMonthly,
			anchorDay: 31,
			want:      istDay(t, 2028, time.March, 31),
			wantOK:    true,
		},
		{
			name:      "monthly century non-leap 2100 Feb has 28 days",
			due:       istDay(t, 2100, time.January, 31),
			cycle:     bills.CycleMonthly,
			anchorDay: 31,
			want:      istDay(t, 2100, time.February, 28),
			wantOK:    true,
		},
		{
			name:      "monthly century leap 2000 Feb has 29 days",
			due:       istDay(t, 2000, time.January, 31),
			cycle:     bills.CycleMonthly,
			anchorDay: 31,
			want:      istDay(t, 2000, time.February, 29),
			wantOK:    true,
		},
		{
			name:      "monthly 30th anchor Jan to Feb non-leap",
			due:       istDay(t, 2026, time.January, 30),
			cycle:     bills.CycleMonthly,
			anchorDay: 30,
			want:      istDay(t, 2026, time.February, 28),
			wantOK:    true,
		},
		{
			name:      "monthly 30th anchor Feb back to Mar",
			due:       istDay(t, 2026, time.February, 28),
			cycle:     bills.CycleMonthly,
			anchorDay: 30,
			want:      istDay(t, 2026, time.March, 30),
			wantOK:    true,
		},
		{
			name:      "monthly 30th anchor Jan to Feb leap",
			due:       istDay(t, 2028, time.January, 30),
			cycle:     bills.CycleMonthly,
			anchorDay: 30,
			want:      istDay(t, 2028, time.February, 29),
			wantOK:    true,
		},
		{
			name:      "monthly 30th anchor leap Feb back to Mar",
			due:       istDay(t, 2028, time.February, 29),
			cycle:     bills.CycleMonthly,
			anchorDay: 30,
			want:      istDay(t, 2028, time.March, 30),
			wantOK:    true,
		},
		{
			name:      "monthly Dec to Jan across year end",
			due:       istDay(t, 2026, time.December, 15),
			cycle:     bills.CycleMonthly,
			anchorDay: 15,
			want:      istDay(t, 2027, time.January, 15),
			wantOK:    true,
		},
		{
			name:      "quarterly Nov 30 across year end to Feb 28 anchor 30",
			due:       istDay(t, 2026, time.November, 30),
			cycle:     bills.CycleQuarterly,
			anchorDay: 30,
			want:      istDay(t, 2027, time.February, 28),
			wantOK:    true,
		},
		{
			name:      "quarterly Feb 28 back to May 30 anchor 30",
			due:       istDay(t, 2027, time.February, 28),
			cycle:     bills.CycleQuarterly,
			anchorDay: 30,
			want:      istDay(t, 2027, time.May, 30),
			wantOK:    true,
		},
		{
			name:      "quarterly Nov 30 across year end with anchor 31",
			due:       istDay(t, 2026, time.November, 30),
			cycle:     bills.CycleQuarterly,
			anchorDay: 31,
			want:      istDay(t, 2027, time.February, 28),
			wantOK:    true,
		},
		{
			name:      "quarterly Feb 28 back to May 31 with anchor 31",
			due:       istDay(t, 2027, time.February, 28),
			cycle:     bills.CycleQuarterly,
			anchorDay: 31,
			want:      istDay(t, 2027, time.May, 31),
			wantOK:    true,
		},
		{
			name:      "quarterly Dec 15 across year end to Mar 15",
			due:       istDay(t, 2026, time.December, 15),
			cycle:     bills.CycleQuarterly,
			anchorDay: 15,
			want:      istDay(t, 2027, time.March, 15),
			wantOK:    true,
		},
		{
			name:      "quarterly Nov 30 into leap year Feb 29 then May 30",
			due:       istDay(t, 2027, time.November, 30),
			cycle:     bills.CycleQuarterly,
			anchorDay: 30,
			want:      istDay(t, 2028, time.February, 29),
			wantOK:    true,
		},
		{
			name:      "quarterly leap Feb 29 to May 30 anchor 30",
			due:       istDay(t, 2028, time.February, 29),
			cycle:     bills.CycleQuarterly,
			anchorDay: 30,
			want:      istDay(t, 2028, time.May, 30),
			wantOK:    true,
		},
		{
			name:      "yearly across year end Dec 31",
			due:       istDay(t, 2026, time.December, 31),
			cycle:     bills.CycleYearly,
			anchorDay: 31,
			want:      istDay(t, 2027, time.December, 31),
			wantOK:    true,
		},
		{
			name:      "yearly 29 Feb 2024 to 28 Feb 2025",
			due:       istDay(t, 2024, time.February, 29),
			cycle:     bills.CycleYearly,
			anchorDay: 29,
			want:      istDay(t, 2025, time.February, 28),
			wantOK:    true,
		},
		{
			name:      "yearly 28 Feb 2025 to 28 Feb 2026 anchor 29",
			due:       istDay(t, 2025, time.February, 28),
			cycle:     bills.CycleYearly,
			anchorDay: 29,
			want:      istDay(t, 2026, time.February, 28),
			wantOK:    true,
		},
		{
			name:      "yearly 28 Feb 2027 to 29 Feb 2028 leap anchor 29",
			due:       istDay(t, 2027, time.February, 28),
			cycle:     bills.CycleYearly,
			anchorDay: 29,
			want:      istDay(t, 2028, time.February, 29),
			wantOK:    true,
		},
		{
			name:      "once has no next date",
			due:       istDay(t, 2026, time.December, 15),
			cycle:     bills.CycleOnce,
			anchorDay: 15,
			want:      time.Time{},
			wantOK:    false,
		},
		{
			name:      "anchorDay zero falls back to due day",
			due:       istDay(t, 2026, time.January, 31),
			cycle:     bills.CycleMonthly,
			anchorDay: 0,
			want:      istDay(t, 2026, time.February, 28),
			wantOK:    true,
		},
		{
			name:      "anchorDay above 31 clamped to 31",
			due:       istDay(t, 2026, time.February, 28),
			cycle:     bills.CycleMonthly,
			anchorDay: 45,
			want:      istDay(t, 2026, time.March, 31),
			wantOK:    true,
		},
		{
			name:      "invalid cycle returns false",
			due:       istDay(t, 2026, time.December, 15),
			cycle:     bills.Cycle("weekly"),
			anchorDay: 15,
			want:      time.Time{},
			wantOK:    false,
		},
		{
			name:      "zero due returns false",
			due:       time.Time{},
			cycle:     bills.CycleMonthly,
			anchorDay: 15,
			want:      time.Time{},
			wantOK:    false,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got, ok := bills.NextDue(tc.due, tc.cycle, tc.anchorDay)
			if ok != tc.wantOK {
				t.Fatalf("NextDue() ok = %v, want %v (got=%v)", ok, tc.wantOK, got)
			}
			if !tc.wantOK {
				if !got.IsZero() {
					t.Fatalf("NextDue() when !ok returned non-zero time %v", got)
				}
				return
			}
			if !got.Equal(tc.want) {
				t.Errorf("NextDue() = %v, want %v", got, tc.want)
			}
			if got.Location().String() != loc.String() {
				t.Errorf("NextDue() location = %q, want %q", got.Location().String(), loc.String())
			}
			if got.Hour() != 0 || got.Minute() != 0 || got.Second() != 0 || got.Nanosecond() != 0 {
				t.Errorf("NextDue() not at midnight in APP_TZ: %v", got)
			}
		})
	}

	t.Run("multi-step chain keeps 31st and 29 Feb anchor", func(t *testing.T) {
		cur := istDay(t, 2026, time.January, 31)
		wantDates := []string{"2026-02-28", "2026-03-31", "2026-04-30", "2026-05-31"}
		for _, want := range wantDates {
			next, ok := bills.NextDue(cur, bills.CycleMonthly, 31)
			if !ok {
				t.Fatalf("NextDue(%s) failed", cur.Format(bills.DateLayout))
			}
			if next.Format(bills.DateLayout) != want {
				t.Fatalf("NextDue(%s) = %s, want %s", cur.Format(bills.DateLayout), next.Format(bills.DateLayout), want)
			}
			cur = next
		}

		ycur := istDay(t, 2024, time.February, 29)
		wantYearly := []string{"2025-02-28", "2026-02-28", "2027-02-28", "2028-02-29"}
		for _, want := range wantYearly {
			next, ok := bills.NextDue(ycur, bills.CycleYearly, 29)
			if !ok {
				t.Fatalf("yearly NextDue(%s) failed", ycur.Format(bills.DateLayout))
			}
			if next.Format(bills.DateLayout) != want {
				t.Fatalf("yearly NextDue(%s) = %s, want %s", ycur.Format(bills.DateLayout), next.Format(bills.DateLayout), want)
			}
			ycur = next
		}
	})
}

func TestStatus(t *testing.T) {
	loc := istLoc(t)
	today := istDay(t, 2026, time.December, 10)

	cases := []struct {
		name  string
		due   time.Time
		today time.Time
		want  bills.BillStatus
	}{
		{
			name:  "yesterday is overdue",
			due:   istDay(t, 2026, time.December, 9),
			today: today,
			want:  bills.StatusOverdue,
		},
		{
			name:  "far past is overdue",
			due:   istDay(t, 2025, time.January, 1),
			today: today,
			want:  bills.StatusOverdue,
		},
		{
			name:  "today is due_soon",
			due:   istDay(t, 2026, time.December, 10),
			today: today,
			want:  bills.StatusDueSoon,
		},
		{
			name:  "today late evening IST is still due_soon",
			due:   istDay(t, 2026, time.December, 10),
			today: time.Date(2026, time.December, 10, 23, 59, 59, 0, loc),
			want:  bills.StatusDueSoon,
		},
		{
			name:  "today+1 is due_soon",
			due:   istDay(t, 2026, time.December, 11),
			today: today,
			want:  bills.StatusDueSoon,
		},
		{
			name:  "today+6 is due_soon",
			due:   istDay(t, 2026, time.December, 16),
			today: today,
			want:  bills.StatusDueSoon,
		},
		{
			name:  "today+7 is upcoming",
			due:   istDay(t, 2026, time.December, 17),
			today: today,
			want:  bills.StatusUpcoming,
		},
		{
			name:  "today+30 is upcoming",
			due:   istDay(t, 2027, time.January, 9),
			today: today,
			want:  bills.StatusUpcoming,
		},
		{
			name:  "across year end today+6 is due_soon",
			due:   istDay(t, 2027, time.January, 3),
			today: istDay(t, 2026, time.December, 28),
			want:  bills.StatusDueSoon,
		},
		{
			name:  "across year end today+7 is upcoming",
			due:   istDay(t, 2027, time.January, 4),
			today: istDay(t, 2026, time.December, 28),
			want:  bills.StatusUpcoming,
		},
		{
			// 2026-12-05 20:00 UTC is 2026-12-06 01:30 IST (+05:30).
			name:  "UTC 20:00 resolves to next IST day for due_soon",
			due:   istDay(t, 2026, time.December, 6),
			today: time.Date(2026, time.December, 5, 20, 0, 0, 0, time.FixedZone("UTC0", 0)),
			want:  bills.StatusDueSoon,
		},
		{
			name:  "UTC 20:00 makes prior IST day overdue",
			due:   istDay(t, 2026, time.December, 5),
			today: time.Date(2026, time.December, 5, 20, 0, 0, 0, time.FixedZone("UTC0", 0)),
			want:  bills.StatusOverdue,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := bills.Status(tc.due, tc.today); got != tc.want {
				t.Errorf("Status(%v, %v) = %q, want %q", tc.due, tc.today, got, tc.want)
			}
		})
	}
}

func TestMonthlyNormalized(t *testing.T) {
	cases := []struct {
		name  string
		bills []bills.Bill
		want  int64
	}{
		{
			name:  "empty slice",
			bills: nil,
			want:  0,
		},
		{
			name: "monthly exact",
			bills: []bills.Bill{
				{Cycle: bills.CycleMonthly, AmountMinor: 150000, Active: true},
				{Cycle: bills.CycleMonthly, AmountMinor: 25050, Active: true},
			},
			want: 175050,
		},
		{
			name: "quarterly integer truncation",
			bills: []bills.Bill{
				{Cycle: bills.CycleQuarterly, AmountMinor: 10000, Active: true}, // 3333
				{Cycle: bills.CycleQuarterly, AmountMinor: 10001, Active: true}, // 3333
				{Cycle: bills.CycleQuarterly, AmountMinor: 2, Active: true},     // 0
				{Cycle: bills.CycleQuarterly, AmountMinor: 1, Active: true},     // 0
			},
			want: 6666,
		},
		{
			name: "yearly integer truncation",
			bills: []bills.Bill{
				{Cycle: bills.CycleYearly, AmountMinor: 10000, Active: true},  // 833
				{Cycle: bills.CycleYearly, AmountMinor: 11, Active: true},     // 0
				{Cycle: bills.CycleYearly, AmountMinor: 120000, Active: true}, // 10000
			},
			want: 10833,
		},
		{
			name: "mixed cycles excludes once paused and soft deleted",
			bills: []bills.Bill{
				{Cycle: bills.CycleMonthly, AmountMinor: 100000, Active: true},
				{Cycle: bills.CycleQuarterly, AmountMinor: 10000, Active: true}, // 3333
				{Cycle: bills.CycleYearly, AmountMinor: 10000, Active: true},    // 833
				{Cycle: bills.CycleOnce, AmountMinor: 50000, Active: true},      // excluded
				{Cycle: bills.CycleMonthly, AmountMinor: 99900, Active: false},  // paused
				{Cycle: bills.CycleMonthly, AmountMinor: 88800, Active: true, DeletedAt: "2026-12-01 00:00:00.000Z"},
				{Cycle: bills.CycleMonthly, AmountMinor: 0, Active: true},
			},
			want: 104166,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := bills.MonthlyNormalized(tc.bills); got != tc.want {
				t.Errorf("MonthlyNormalized() = %d, want %d", got, tc.want)
			}
		})
	}
}

func TestDue30(t *testing.T) {
	today := istDay(t, 2026, time.December, 10)

	cases := []struct {
		name  string
		bills []bills.Bill
		today time.Time
		want  int64
	}{
		{
			name:  "empty slice",
			bills: nil,
			today: today,
			want:  0,
		},
		{
			name: "window boundaries today through today+29",
			bills: []bills.Bill{
				{Cycle: bills.CycleMonthly, AmountMinor: 10000, DueDate: istDay(t, 2026, time.December, 9), Active: true},  // yesterday: excluded
				{Cycle: bills.CycleMonthly, AmountMinor: 20000, DueDate: istDay(t, 2026, time.December, 10), Active: true}, // today: included
				{Cycle: bills.CycleOnce, AmountMinor: 30000, DueDate: istDay(t, 2026, time.December, 16), Active: true},    // today+6 (once): included
				{Cycle: bills.CycleYearly, AmountMinor: 40000, DueDate: istDay(t, 2027, time.January, 8), Active: true},    // today+29: included
				{Cycle: bills.CycleMonthly, AmountMinor: 50000, DueDate: istDay(t, 2027, time.January, 9), Active: true},   // today+30: excluded
			},
			today: today,
			want:  90000,
		},
		{
			name: "excludes paused soft-deleted zero-due and non-positive",
			bills: []bills.Bill{
				{Cycle: bills.CycleMonthly, AmountMinor: 15000, DueDate: istDay(t, 2026, time.December, 12), Active: true},
				{Cycle: bills.CycleMonthly, AmountMinor: 25000, DueDate: istDay(t, 2026, time.December, 12), Active: false},
				{Cycle: bills.CycleMonthly, AmountMinor: 35000, DueDate: istDay(t, 2026, time.December, 12), Active: true, DeletedAt: "2026-12-01 00:00:00.000Z"},
				{Cycle: bills.CycleMonthly, AmountMinor: 45000, DueDate: time.Time{}, Active: true},
				{Cycle: bills.CycleMonthly, AmountMinor: -100, DueDate: istDay(t, 2026, time.December, 12), Active: true},
			},
			today: today,
			want:  15000,
		},
		{
			// 2026-12-05 20:00 UTC is 2026-12-06 01:30 IST (+05:30).
			name: "IST midnight vs UTC midnight boundary",
			bills: []bills.Bill{
				{Cycle: bills.CycleMonthly, AmountMinor: 11100, DueDate: istDay(t, 2026, time.December, 5), Active: true}, // overdue in IST
				{Cycle: bills.CycleMonthly, AmountMinor: 22200, DueDate: istDay(t, 2026, time.December, 6), Active: true}, // today in IST
				{Cycle: bills.CycleMonthly, AmountMinor: 33300, DueDate: istDay(t, 2027, time.January, 4), Active: true},  // today+29 in IST
				{Cycle: bills.CycleMonthly, AmountMinor: 44400, DueDate: istDay(t, 2027, time.January, 5), Active: true},  // today+30 in IST
			},
			today: time.Date(2026, time.December, 5, 20, 0, 0, 0, time.FixedZone("UTC0", 0)),
			want:  55500,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := bills.Due30(tc.bills, tc.today); got != tc.want {
				t.Errorf("Due30() = %d, want %d", got, tc.want)
			}
		})
	}
}

func TestAdvance(t *testing.T) {
	cases := []struct {
		name       string
		bill       bills.Bill
		wantDue    time.Time
		wantActive bool
	}{
		{
			name: "monthly 31 Jan advances to 28 Feb active",
			bill: bills.Bill{
				Cycle:     bills.CycleMonthly,
				DueDate:   istDay(t, 2026, time.January, 31),
				AnchorDay: 31,
				Active:    true,
			},
			wantDue:    istDay(t, 2026, time.February, 28),
			wantActive: true,
		},
		{
			name: "monthly 28 Feb returns to 31 Mar active",
			bill: bills.Bill{
				Cycle:     bills.CycleMonthly,
				DueDate:   istDay(t, 2026, time.February, 28),
				AnchorDay: 31,
				Active:    true,
			},
			wantDue:    istDay(t, 2026, time.March, 31),
			wantActive: true,
		},
		{
			name: "quarterly advances 3 months active",
			bill: bills.Bill{
				Cycle:     bills.CycleQuarterly,
				DueDate:   istDay(t, 2026, time.November, 30),
				AnchorDay: 30,
				Active:    true,
			},
			wantDue:    istDay(t, 2027, time.February, 28),
			wantActive: true,
		},
		{
			name: "yearly advances 12 months active",
			bill: bills.Bill{
				Cycle:     bills.CycleYearly,
				DueDate:   istDay(t, 2024, time.February, 29),
				AnchorDay: 29,
				Active:    true,
			},
			wantDue:    istDay(t, 2025, time.February, 28),
			wantActive: true,
		},
		{
			name: "once settles and becomes inactive keeping due date",
			bill: bills.Bill{
				Cycle:     bills.CycleOnce,
				DueDate:   istDay(t, 2026, time.December, 15),
				AnchorDay: 15,
				Active:    true,
			},
			wantDue:    istDay(t, 2026, time.December, 15),
			wantActive: false,
		},
		{
			name: "overdue bill advances one cycle from old due date (RB-12)",
			bill: bills.Bill{
				Cycle:     bills.CycleMonthly,
				DueDate:   istDay(t, 2026, time.October, 10),
				AnchorDay: 10,
				Active:    true,
			},
			wantDue:    istDay(t, 2026, time.November, 10),
			wantActive: true,
		},
		{
			name: "paused recurring bill preserves active=false",
			bill: bills.Bill{
				Cycle:     bills.CycleMonthly,
				DueDate:   istDay(t, 2026, time.December, 10),
				AnchorDay: 10,
				Active:    false,
			},
			wantDue:    istDay(t, 2027, time.January, 10),
			wantActive: false,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			gotDue, gotActive := bills.Advance(tc.bill)
			if !gotDue.Equal(tc.wantDue) {
				t.Errorf("Advance() due = %v, want %v", gotDue, tc.wantDue)
			}
			if gotActive != tc.wantActive {
				t.Errorf("Advance() active = %v, want %v", gotActive, tc.wantActive)
			}
		})
	}
}

func TestCanUndoPayment(t *testing.T) {
	cases := []struct {
		name    string
		bill    bills.Bill
		paidDue time.Time
		want    bool
	}{
		{
			name: "monthly regular latest payment",
			bill: bills.Bill{
				Cycle:     bills.CycleMonthly,
				DueDate:   istDay(t, 2027, time.January, 15),
				AnchorDay: 15,
				Active:    true,
			},
			paidDue: istDay(t, 2026, time.December, 15),
			want:    true,
		},
		{
			name: "monthly anchor 31 Jan paid -> Feb 28 (non-leap)",
			bill: bills.Bill{
				Cycle:     bills.CycleMonthly,
				DueDate:   istDay(t, 2026, time.February, 28),
				AnchorDay: 31,
				Active:    true,
			},
			paidDue: istDay(t, 2026, time.January, 31),
			want:    true,
		},
		{
			name: "monthly anchor 31 Feb 28 paid -> Mar 31 (newest undoable)",
			bill: bills.Bill{
				Cycle:     bills.CycleMonthly,
				DueDate:   istDay(t, 2026, time.March, 31),
				AnchorDay: 31,
				Active:    true,
			},
			paidDue: istDay(t, 2026, time.February, 28),
			want:    true,
		},
		{
			name: "monthly anchor 31 after two payments: older Jan 31 not undoable",
			bill: bills.Bill{
				Cycle:     bills.CycleMonthly,
				DueDate:   istDay(t, 2026, time.March, 31),
				AnchorDay: 31,
				Active:    true,
			},
			paidDue: istDay(t, 2026, time.January, 31),
			want:    false,
		},
		{
			name: "monthly anchor 31 leap Feb 29 -> Mar 31",
			bill: bills.Bill{
				Cycle:     bills.CycleMonthly,
				DueDate:   istDay(t, 2024, time.March, 31),
				AnchorDay: 31,
				Active:    true,
			},
			paidDue: istDay(t, 2024, time.February, 29),
			want:    true,
		},
		{
			name: "monthly anchor 31 Jan 31 -> leap Feb 29",
			bill: bills.Bill{
				Cycle:     bills.CycleMonthly,
				DueDate:   istDay(t, 2024, time.February, 29),
				AnchorDay: 31,
				Active:    true,
			},
			paidDue: istDay(t, 2024, time.January, 31),
			want:    true,
		},
		{
			name: "quarterly latest payment",
			bill: bills.Bill{
				Cycle:     bills.CycleQuarterly,
				DueDate:   istDay(t, 2027, time.February, 28),
				AnchorDay: 30,
				Active:    true,
			},
			paidDue: istDay(t, 2026, time.November, 30),
			want:    true,
		},
		{
			name: "quarterly older payment after second payment",
			bill: bills.Bill{
				Cycle:     bills.CycleQuarterly,
				DueDate:   istDay(t, 2027, time.May, 30),
				AnchorDay: 30,
				Active:    true,
			},
			paidDue: istDay(t, 2026, time.November, 30),
			want:    false,
		},
		{
			name: "yearly leap Feb 29 -> Feb 28",
			bill: bills.Bill{
				Cycle:     bills.CycleYearly,
				DueDate:   istDay(t, 2025, time.February, 28),
				AnchorDay: 29,
				Active:    true,
			},
			paidDue: istDay(t, 2024, time.February, 29),
			want:    true,
		},
		{
			name: "yearly older payment not undoable",
			bill: bills.Bill{
				Cycle:     bills.CycleYearly,
				DueDate:   istDay(t, 2026, time.February, 28),
				AnchorDay: 29,
				Active:    true,
			},
			paidDue: istDay(t, 2024, time.February, 29),
			want:    false,
		},
		{
			name: "one-time settled bill matching paidDue is undoable",
			bill: bills.Bill{
				Cycle:     bills.CycleOnce,
				DueDate:   istDay(t, 2026, time.December, 15),
				AnchorDay: 15,
				Active:    false,
			},
			paidDue: istDay(t, 2026, time.December, 15),
			want:    true,
		},
		{
			name: "one-time active bill is not undoable",
			bill: bills.Bill{
				Cycle:     bills.CycleOnce,
				DueDate:   istDay(t, 2026, time.December, 15),
				AnchorDay: 15,
				Active:    true,
			},
			paidDue: istDay(t, 2026, time.December, 15),
			want:    false,
		},
		{
			name: "one-time settled bill with mismatched due date is not undoable",
			bill: bills.Bill{
				Cycle:     bills.CycleOnce,
				DueDate:   istDay(t, 2026, time.December, 20),
				AnchorDay: 20,
				Active:    false,
			},
			paidDue: istDay(t, 2026, time.December, 15),
			want:    false,
		},
		{
			name: "monthly paused after payment still undoable when due matches",
			bill: bills.Bill{
				Cycle:     bills.CycleMonthly,
				DueDate:   istDay(t, 2027, time.January, 15),
				AnchorDay: 15,
				Active:    false,
			},
			paidDue: istDay(t, 2026, time.December, 15),
			want:    true,
		},
		{
			name: "deleted bill is not undoable",
			bill: bills.Bill{
				Cycle:     bills.CycleMonthly,
				DueDate:   istDay(t, 2027, time.January, 15),
				AnchorDay: 15,
				Active:    true,
				DeletedAt: "2026-12-10 00:00:00.000Z",
			},
			paidDue: istDay(t, 2026, time.December, 15),
			want:    false,
		},
		{
			name: "zero paidDue is not undoable",
			bill: bills.Bill{
				Cycle:     bills.CycleMonthly,
				DueDate:   istDay(t, 2027, time.January, 15),
				AnchorDay: 15,
				Active:    true,
			},
			paidDue: time.Time{},
			want:    false,
		},
		{
			name: "APP_TZ calendar date comparison ignores UTC time-of-day offset",
			bill: bills.Bill{
				Cycle:     bills.CycleMonthly,
				DueDate:   istDay(t, 2027, time.January, 15),
				AnchorDay: 15,
				Active:    true,
			},
			// 2026-12-14 20:00 UTC is 2026-12-15 01:30 IST.
			paidDue: time.Date(2026, time.December, 14, 20, 0, 0, 0, time.FixedZone("UTC0", 0)),
			want:    true,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := bills.CanUndoPayment(tc.bill, tc.paidDue); got != tc.want {
				t.Errorf("CanUndoPayment() = %v, want %v", got, tc.want)
			}
		})
	}
}

func TestPackageBoundary(t *testing.T) {
	entries, err := os.ReadDir(".")
	if err != nil {
		t.Fatalf("ReadDir: %v", err)
	}

	fset := token.NewFileSet()
	for _, entry := range entries {
		name := entry.Name()
		if entry.IsDir() || !strings.HasSuffix(name, ".go") || strings.HasSuffix(name, "_test.go") {
			continue
		}

		file, err := parser.ParseFile(fset, filepath.Clean(name), nil, parser.ParseComments)
		if err != nil {
			t.Fatalf("ParseFile(%s): %v", name, err)
		}

		if name == "schedule.go" {
			for _, imp := range file.Imports {
				path := strings.Trim(imp.Path.Value, `"`)
				if path != "time" && path != "time/tzdata" {
					t.Errorf("schedule.go has forbidden import %q (only time and time/tzdata allowed)", path)
				}
			}
		}

		ast.Inspect(file, func(n ast.Node) bool {
			switch node := n.(type) {
			case *ast.Ident:
				if node.Name == "float32" || node.Name == "float64" {
					t.Errorf("%s:%d uses forbidden float type %s", name, fset.Position(node.Pos()).Line, node.Name)
				}
			case *ast.BasicLit:
				if node.Kind == token.FLOAT {
					t.Errorf("%s:%d uses forbidden float literal %s", name, fset.Position(node.Pos()).Line, node.Value)
				}
			case *ast.SelectorExpr:
				if pkg, ok := node.X.(*ast.Ident); ok && pkg.Name == "time" {
					switch node.Sel.Name {
					case "Now", "Local", "UTC":
						t.Errorf("%s:%d uses forbidden time.%s", name, fset.Position(node.Pos()).Line, node.Sel.Name)
					}
				}
			}
			return true
		})
	}
}
