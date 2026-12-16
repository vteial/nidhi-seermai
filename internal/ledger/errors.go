package ledger

import (
	"fmt"
	"strings"

	"github.com/vteial/nidhi-seermai/internal/money"
)

// Reason is a stable machine-readable code for service errors so callers can
// map them to i18n keys without relying on English error text.
type Reason string

const (
	ReasonNotFound             Reason = "not_found"
	ReasonInvalidAmount        Reason = "invalid_amount"
	ReasonCategoryRequired     Reason = "category_required"
	ReasonCategoryInvalid      Reason = "category_invalid"
	ReasonCategoryArchived     Reason = "category_archived"
	ReasonDateRequired         Reason = "date_required"
	ReasonDateInvalid          Reason = "date_invalid"
	ReasonPaymentMethodInvalid Reason = "payment_method_invalid"
	ReasonNoteTooLong          Reason = "note_too_long"
	ReasonMonthInvalid         Reason = "month_invalid"
	ReasonCursorInvalid        Reason = "cursor_invalid"
	ReasonReceiptTooLarge      Reason = "receipt_too_large"
	ReasonReceiptEmpty         Reason = "receipt_empty"
	ReasonReceiptType          Reason = "receipt_type"

	// Category management (decision 30).
	ReasonCategoryNameRequired  Reason = "category_name_required"
	ReasonCategoryNameTooLong   Reason = "category_name_too_long"
	ReasonCategoryNameDuplicate Reason = "category_name_duplicate"
	ReasonCategoryProtected     Reason = "category_protected"
	ReasonCategoryBudgetInvalid Reason = "category_budget_invalid"

	// Tags (decision 37).
	ReasonTagNameRequired  Reason = "tag_name_required"
	ReasonTagNameTooLong   Reason = "tag_name_too_long"
	ReasonTagNameInvalid   Reason = "tag_name_invalid"
	ReasonTagNameDuplicate Reason = "tag_name_duplicate"
	ReasonTagsTooMany      Reason = "tags_too_many"

	// Date range filter (decision 41).
	ReasonRangeFromInvalid Reason = "range_from_invalid"
	ReasonRangeToInvalid   Reason = "range_to_invalid"
	ReasonRangeOrder       Reason = "range_order"
	ReasonRangeTooWide     Reason = "range_too_wide"

	// Undo a bill payment (decision 41).
	ReasonNotUndoable Reason = "not_undoable"

	// Projects (decision 49).
	ReasonProjectNameRequired  Reason = "project_name_required"
	ReasonProjectNameInvalid   Reason = "project_name_invalid"
	ReasonProjectNameTooLong   Reason = "project_name_too_long"
	ReasonProjectNameDuplicate Reason = "project_name_duplicate"
	ReasonProjectInvalid       Reason = "project_invalid"
	ReasonProjectClosed        Reason = "project_closed"
	ReasonProjectDatesOrder    Reason = "project_dates_order"
	ReasonProjectBudgetInvalid Reason = "project_budget_invalid"
	ReasonProjectInUse         Reason = "project_in_use"
)

// Error is a typed service error with a machine-readable Reason.
type Error struct {
	Reason Reason
	Detail string
}

func (e *Error) Error() string {
	if e.Detail != "" {
		return fmt.Sprintf("ledger: %s (%s)", e.Reason, e.Detail)
	}
	return fmt.Sprintf("ledger: %s", e.Reason)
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
	ErrMonthInvalid  = &Error{Reason: ReasonMonthInvalid}
	ErrCursorInvalid = &Error{Reason: ReasonCursorInvalid}

	ErrCategoryNameRequired  = &Error{Reason: ReasonCategoryNameRequired}
	ErrCategoryNameTooLong   = &Error{Reason: ReasonCategoryNameTooLong}
	ErrCategoryNameDuplicate = &Error{Reason: ReasonCategoryNameDuplicate}
	ErrCategoryProtected     = &Error{Reason: ReasonCategoryProtected}

	ErrTagNameRequired  = &Error{Reason: ReasonTagNameRequired}
	ErrTagNameTooLong   = &Error{Reason: ReasonTagNameTooLong}
	ErrTagNameInvalid   = &Error{Reason: ReasonTagNameInvalid}
	ErrTagNameDuplicate = &Error{Reason: ReasonTagNameDuplicate}
	ErrTagsTooMany      = &Error{Reason: ReasonTagsTooMany}

	ErrRangeFromInvalid = &Error{Reason: ReasonRangeFromInvalid}
	ErrRangeToInvalid   = &Error{Reason: ReasonRangeToInvalid}
	ErrRangeOrder       = &Error{Reason: ReasonRangeOrder}
	ErrRangeTooWide     = &Error{Reason: ReasonRangeTooWide}

	ErrNotUndoable = &Error{Reason: ReasonNotUndoable}

	ErrProjectNameRequired  = &Error{Reason: ReasonProjectNameRequired}
	ErrProjectNameInvalid   = &Error{Reason: ReasonProjectNameInvalid}
	ErrProjectNameTooLong   = &Error{Reason: ReasonProjectNameTooLong}
	ErrProjectNameDuplicate = &Error{Reason: ReasonProjectNameDuplicate}
	ErrProjectInvalid       = &Error{Reason: ReasonProjectInvalid}
	ErrProjectClosed        = &Error{Reason: ReasonProjectClosed}
	ErrProjectDatesOrder    = &Error{Reason: ReasonProjectDatesOrder}
	ErrProjectBudgetInvalid = &Error{Reason: ReasonProjectBudgetInvalid}
	ErrProjectInUse         = &Error{Reason: ReasonProjectInUse}
)

// FieldError describes a single validation failure on an expense input field.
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
	return "ledger validation failed: " + strings.Join(parts, ", ")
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
