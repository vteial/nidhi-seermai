package bills

import (
	"fmt"
	"strings"

	"github.com/vteial/nidhi-seermai/internal/money"
)

// Reason is a stable machine-readable code for bill service errors.
type Reason string

const (
	ReasonNotFound             Reason = "not_found"
	ReasonClockRequired        Reason = "clock_required"
	ReasonNameRequired         Reason = "name_required"
	ReasonNameInvalid          Reason = "name_invalid"
	ReasonNameTooLong          Reason = "name_too_long"
	ReasonInvalidAmount        Reason = "invalid_amount"
	ReasonCategoryRequired     Reason = "category_required"
	ReasonCategoryInvalid      Reason = "category_invalid"
	ReasonCategoryArchived     Reason = "category_archived"
	ReasonProjectInvalid       Reason = "project_invalid"
	ReasonProjectClosed        Reason = "project_closed"
	ReasonPaymentMethodInvalid Reason = "payment_method_invalid"
	ReasonCycleRequired        Reason = "cycle_required"
	ReasonCycleInvalid         Reason = "cycle_invalid"
	ReasonDueDateRequired      Reason = "due_date_required"
	ReasonDueDateInvalid       Reason = "due_date_invalid"
	ReasonAnchorDayInvalid     Reason = "anchor_day_invalid"
	ReasonNoteTooLong          Reason = "note_too_long"
	ReasonTagsTooMany          Reason = "tags_too_many"
	ReasonInactive             Reason = "inactive"
	ReasonStale                Reason = "stale"
)

// Error is a typed service error with a machine-readable Reason.
type Error struct {
	Reason Reason
	Detail string
}

func (e *Error) Error() string {
	if e.Detail != "" {
		return fmt.Sprintf("bills: %s (%s)", e.Reason, e.Detail)
	}
	return fmt.Sprintf("bills: %s", e.Reason)
}

func (e *Error) Is(target error) bool {
	if t, ok := target.(*Error); ok {
		return e.Reason == t.Reason
	}
	return false
}

// Sentinel errors for matching service errors with errors.Is.
var (
	ErrNotFound      = &Error{Reason: ReasonNotFound}
	ErrClockRequired = &Error{Reason: ReasonClockRequired}
	ErrInactive      = &Error{Reason: ReasonInactive}
	ErrStale         = &Error{Reason: ReasonStale}
)

// FieldError describes a single validation failure on a bill input field.
type FieldError struct {
	Field       string
	Reason      Reason
	MoneyReason money.Reason
}

// ValidationError collects one or more field-level validation failures.
type ValidationError struct {
	Fields []FieldError
}

func (e *ValidationError) Error() string {
	parts := make([]string, 0, len(e.Fields))
	for _, f := range e.Fields {
		if f.MoneyReason != "" {
			parts = append(parts, fmt.Sprintf("%s:%s(%s)", f.Field, f.Reason, f.MoneyReason))
		} else {
			parts = append(parts, fmt.Sprintf("%s:%s", f.Field, f.Reason))
		}
	}
	return "bills validation failed: " + strings.Join(parts, ", ")
}

// HasField reports whether field has a validation error and returns it.
func (e *ValidationError) HasField(field string) (FieldError, bool) {
	for _, f := range e.Fields {
		if f.Field == field {
			return f, true
		}
	}
	return FieldError{}, false
}
