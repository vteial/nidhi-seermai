// Package bills implements recurring bill schedules, due status classification,
// cash-flow aggregations, and account-scoped storage operations.
package bills

import (
	"time"
	_ "time/tzdata"
)

const (
	// DefaultAppTZ is the default configured application timezone (NFR-9).
	DefaultAppTZ = "Asia/Kolkata"

	// DateLayout is the calendar date format used for bill due dates.
	DateLayout = "2006-01-02"

	// DueSoonDays is the inclusive day window for StatusDueSoon (today through today+6).
	DueSoonDays = 7

	// Due30Days is the inclusive day window for Due30 (today through today+29).
	Due30Days = 30
)

// Cycle classifies how a bill recurs.
type Cycle string

const (
	CycleMonthly   Cycle = "monthly"
	CycleQuarterly Cycle = "quarterly"
	CycleYearly    Cycle = "yearly"
	CycleOnce      Cycle = "once"
)

// ValidCycles lists all supported bill cycles.
var ValidCycles = []Cycle{
	CycleMonthly,
	CycleQuarterly,
	CycleYearly,
	CycleOnce,
}

// IsValid reports whether c is a supported bill cycle.
func (c Cycle) IsValid() bool {
	switch c {
	case CycleMonthly, CycleQuarterly, CycleYearly, CycleOnce:
		return true
	default:
		return false
	}
}

// BillStatus classifies a bill's urgency relative to today in APP_TZ.
type BillStatus string

const (
	StatusOverdue  BillStatus = "overdue"
	StatusDueSoon  BillStatus = "due_soon"
	StatusUpcoming BillStatus = "upcoming"
)

// Bill represents a recurring or one-time bill belonging to an account.
type Bill struct {
	ID            string
	AccountID     string
	Name          string
	AmountMinor   int64
	CategoryID    string
	CategoryName  string
	ProjectID     string
	ProjectName   string
	PaymentMethod string
	Cycle         Cycle
	DueDate       time.Time // midnight in APP_TZ
	AnchorDay     int
	Note          string
	Active        bool
	Created       string
	Updated       string
	DeletedAt     string

	// Tags are the bill's default tags, ordered by name ignoring capitals, then
	// id. Mark paid pre-fills them; they never change when a bill is paid.
	Tags []Tag
}

// DueDateString returns DueDate formatted as YYYY-MM-DD, or empty if zero.
func (b Bill) DueDateString() string {
	if b.DueDate.IsZero() {
		return ""
	}
	return b.DueDate.Format(DateLayout)
}

var defaultLoc = loadDefaultLocation()

func loadDefaultLocation() *time.Location {
	loc, err := time.LoadLocation(DefaultAppTZ)
	if err != nil {
		return time.FixedZone("IST", 5*3600+30*60)
	}
	return loc
}

// DefaultLocation returns the default APP_TZ location (Asia/Kolkata).
func DefaultLocation() *time.Location {
	return defaultLoc
}

// Day constructs a calendar day at 00:00:00 in loc (defaulting to Asia/Kolkata).
func Day(year int, month time.Month, day int, loc *time.Location) time.Time {
	if loc == nil {
		loc = DefaultLocation()
	}
	return time.Date(year, month, day, 0, 0, 0, 0, loc)
}

// StartOfDay normalizes t to 00:00:00 of its calendar day in loc (defaulting to Asia/Kolkata).
func StartOfDay(t time.Time, loc *time.Location) time.Time {
	if loc == nil {
		loc = DefaultLocation()
	}
	y, m, d := t.In(loc).Date()
	return time.Date(y, m, d, 0, 0, 0, 0, loc)
}

func isLeapYear(year int) bool {
	return year%4 == 0 && (year%100 != 0 || year%400 == 0)
}

func daysInMonth(year int, month time.Month) int {
	switch month {
	case time.April, time.June, time.September, time.November:
		return 30
	case time.February:
		if isLeapYear(year) {
			return 29
		}
		return 28
	default:
		return 31
	}
}

// civilDays converts a Gregorian calendar date to an integer day count using
// pure integer arithmetic (Howard Hinnant's civil-from/to-days algorithm).
func civilDays(y int, m time.Month, d int) int64 {
	year := int64(y)
	month := int64(m)
	day := int64(d)
	if month <= 2 {
		year--
	}
	var era int64
	if year >= 0 {
		era = year / 400
	} else {
		era = (year - 399) / 400
	}
	yoe := year - era*400
	var mAdj int64
	if month > 2 {
		mAdj = month - 3
	} else {
		mAdj = month + 9
	}
	doy := (153*mAdj+2)/5 + day - 1
	doe := yoe*365 + yoe/4 - yoe/100 + doy
	return era*146097 + doe - 719468
}

// daysDiff returns the signed calendar day difference (due - today) evaluated in due's location.
func daysDiff(due, today time.Time) int64 {
	loc := due.Location()
	dy, dm, dd := due.Date()
	ty, tm, td := today.In(loc).Date()
	return civilDays(dy, dm, dd) - civilDays(ty, tm, td)
}

// NextDue advances due by one billing cycle while preserving anchorDay across
// short months (RB-7). A one-time bill returns (zero time, false).
func NextDue(due time.Time, cycle Cycle, anchorDay int) (time.Time, bool) {
	if due.IsZero() || cycle == CycleOnce {
		return time.Time{}, false
	}

	var monthsToAdd int
	switch cycle {
	case CycleMonthly:
		monthsToAdd = 1
	case CycleQuarterly:
		monthsToAdd = 3
	case CycleYearly:
		monthsToAdd = 12
	default:
		return time.Time{}, false
	}

	loc := due.Location()
	y, m, d := due.Date()

	anchor := anchorDay
	if anchor < 1 {
		anchor = d
	} else if anchor > 31 {
		anchor = 31
	}

	m0 := int(m-1) + monthsToAdd
	targetYear := y + m0/12
	targetMonth := time.Month(m0%12 + 1)

	targetDay := min(anchor, daysInMonth(targetYear, targetMonth))
	return time.Date(targetYear, targetMonth, targetDay, 0, 0, 0, 0, loc), true
}

// Status classifies due relative to today in due's location:
// overdue (< today), due_soon (today through today+6), or upcoming (>= today+7).
func Status(due, today time.Time) BillStatus {
	diff := daysDiff(due, today)
	if diff < 0 {
		return StatusOverdue
	}
	if diff < DueSoonDays {
		return StatusDueSoon
	}
	return StatusUpcoming
}

// Due30 sums AmountMinor (integer paise) for active, non-deleted bills whose
// due date falls in [today, today+29] inclusive (next 30 days, RB-13).
func Due30(bills []Bill, today time.Time) int64 {
	var total int64
	for _, b := range bills {
		if !b.Active || b.DeletedAt != "" || b.DueDate.IsZero() || b.AmountMinor <= 0 {
			continue
		}
		diff := daysDiff(b.DueDate, today)
		if diff >= 0 && diff < Due30Days {
			total += b.AmountMinor
		}
	}
	return total
}

// MonthlyNormalized sums the monthly-equivalent burden in integer paise across
// active, non-deleted recurring bills (RB-13): monthly is exact, quarterly is /3
// truncated, yearly is /12 truncated, and once contributes 0.
func MonthlyNormalized(bills []Bill) int64 {
	var total int64
	for _, b := range bills {
		if !b.Active || b.DeletedAt != "" || b.AmountMinor <= 0 {
			continue
		}
		switch b.Cycle {
		case CycleMonthly:
			total += b.AmountMinor
		case CycleQuarterly:
			total += b.AmountMinor / 3
		case CycleYearly:
			total += b.AmountMinor / 12
		case CycleOnce:
			// One-time bills have no recurring monthly burn.
		}
	}
	return total
}

// Advance computes the post-payment state of bill without modifying storage:
// one-time bills keep their due date and become inactive; recurring bills
// advance by one cycle preserving AnchorDay and keep bill.Active.
func Advance(bill Bill) (nextDue time.Time, active bool) {
	if bill.Cycle == CycleOnce {
		return bill.DueDate, false
	}
	next, ok := NextDue(bill.DueDate, bill.Cycle, bill.AnchorDay)
	if !ok {
		return bill.DueDate, bill.Active
	}
	return next, bill.Active
}

// CanUndoPayment reports whether a payment recorded against paidDue is bill's
// latest movement: Advance from paidDue must land on bill.DueDate (same
// calendar date in APP_TZ), and a one-time bill must currently be settled
// (Active == false).
func CanUndoPayment(bill Bill, paidDue time.Time) bool {
	if bill.DeletedAt != "" || bill.DueDate.IsZero() || paidDue.IsZero() || !bill.Cycle.IsValid() {
		return false
	}
	loc := DefaultLocation()
	billDue := StartOfDay(bill.DueDate, loc)
	paid := StartOfDay(paidDue, loc)

	nextDue, nextActive := Advance(Bill{
		Cycle:     bill.Cycle,
		DueDate:   paid,
		AnchorDay: bill.AnchorDay,
		Active:    true,
	})
	if nextDue.IsZero() {
		return false
	}

	by, bm, bd := billDue.Date()
	ny, nm, nd := StartOfDay(nextDue, loc).Date()
	if by != ny || bm != nm || bd != nd {
		return false
	}
	if bill.Cycle == CycleOnce {
		return !bill.Active && !nextActive
	}
	return true
}
