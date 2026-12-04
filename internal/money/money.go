package money

import (
	"fmt"
	"strconv"
	"strings"
)

// MaxMinor is the maximum supported amount in paise: ₹99,99,99,999.99.
const MaxMinor int64 = 99_999_999_999

const rupeePrefix = "₹"

// Style selects how Format renders whole-rupee amounts.
type Style int

const (
	// List drops ".00" for whole rupees ("₹250") and keeps two decimals otherwise ("₹250.50").
	List Style = iota
	// Form always includes two decimal places ("₹250.00").
	Form
)

// Reason classifies why Parse rejected an input string.
type Reason string

const (
	ReasonEmpty        Reason = "empty"
	ReasonNegative     Reason = "negative"
	ReasonZero         Reason = "zero"
	ReasonInvalidChar  Reason = "invalid_char"
	ReasonInvalidComma Reason = "invalid_comma"
	ReasonTooManyDots  Reason = "too_many_dots"
	ReasonTooPrecise   Reason = "too_precise"
	ReasonTooLarge     Reason = "too_large"
	ReasonNoDigits     Reason = "no_digits"
)

// ParseError is a typed error returned by Parse with a machine-readable Reason.
type ParseError struct {
	Input  string
	Reason Reason
	Detail string
}

// Error returns a developer-facing English description of the parse failure.
func (e *ParseError) Error() string {
	if e.Detail != "" {
		return fmt.Sprintf("money.Parse(%q): %s (%s)", e.Input, e.Reason, e.Detail)
	}
	return fmt.Sprintf("money.Parse(%q): %s", e.Input, e.Reason)
}

// Is allows matching a ParseError against sentinel errors by Reason.
func (e *ParseError) Is(target error) bool {
	if t, ok := target.(*ParseError); ok {
		return e.Reason == t.Reason
	}
	return false
}

// Sentinel errors for matching Parse failures with errors.Is.
var (
	ErrEmpty        = &ParseError{Reason: ReasonEmpty}
	ErrNegative     = &ParseError{Reason: ReasonNegative}
	ErrZero         = &ParseError{Reason: ReasonZero}
	ErrInvalidChar  = &ParseError{Reason: ReasonInvalidChar}
	ErrInvalidComma = &ParseError{Reason: ReasonInvalidComma}
	ErrTooManyDots  = &ParseError{Reason: ReasonTooManyDots}
	ErrTooPrecise   = &ParseError{Reason: ReasonTooPrecise}
	ErrTooLarge     = &ParseError{Reason: ReasonTooLarge}
	ErrNoDigits     = &ParseError{Reason: ReasonNoDigits}
)

func newParseError(input string, reason Reason, detail string) error {
	return &ParseError{
		Input:  input,
		Reason: reason,
		Detail: detail,
	}
}

// Parse normalises a user-entered or quick-add amount string into an exact
// positive integer count of paise (minor units), using integer arithmetic only.
func Parse(input string) (int64, error) {
	s := strings.TrimSpace(input)
	if s == "" {
		return 0, newParseError(input, ReasonEmpty, "input is empty")
	}

	if strings.HasPrefix(s, "-") {
		return 0, newParseError(input, ReasonNegative, "negative amount")
	}

	if strings.HasPrefix(s, rupeePrefix) {
		s = strings.TrimSpace(strings.TrimPrefix(s, rupeePrefix))
		if s == "" {
			return 0, newParseError(input, ReasonNoDigits, "rupee sign without digits")
		}
		if strings.HasPrefix(s, "-") {
			return 0, newParseError(input, ReasonNegative, "negative amount")
		}
	}

	shift := 2 // rupees -> paise (10^2)
	if last := s[len(s)-1]; last == 'k' || last == 'K' {
		shift = 5 // thousands of rupees -> paise (10^5)
		s = s[:len(s)-1]
		if s == "" {
			return 0, newParseError(input, ReasonNoDigits, "suffix without digits")
		}
	}

	var intDigits []byte
	var fracDigits []byte
	seenDot := false

	for i := 0; i < len(s); i++ {
		ch := s[i]
		switch {
		case ch >= '0' && ch <= '9':
			if seenDot {
				fracDigits = append(fracDigits, ch)
			} else {
				intDigits = append(intDigits, ch)
			}
		case ch == ',':
			if seenDot || i == 0 || i == len(s)-1 || s[i-1] == ',' || s[i-1] == '.' || s[i+1] == '.' {
				return 0, newParseError(input, ReasonInvalidComma, "misplaced comma")
			}
		case ch == '.':
			if seenDot {
				return 0, newParseError(input, ReasonTooManyDots, "more than one decimal point")
			}
			seenDot = true
		default:
			return 0, newParseError(input, ReasonInvalidChar, "unexpected character")
		}
	}

	if len(intDigits) == 0 && len(fracDigits) == 0 {
		return 0, newParseError(input, ReasonNoDigits, "no digits found")
	}

	if len(fracDigits) > shift {
		return 0, newParseError(input, ReasonTooPrecise, "more than 2 decimal places in final value")
	}

	// Trim leading zeros from the integer portion so long zero-padded inputs do not trigger false overflow.
	for len(intDigits) > 0 && intDigits[0] == '0' {
		intDigits = intDigits[1:]
	}

	var minor int64
	for _, b := range intDigits {
		d := int64(b - '0')
		if minor > (MaxMinor-d)/10 {
			return 0, newParseError(input, ReasonTooLarge, "exceeds maximum allowed amount")
		}
		minor = minor*10 + d
	}

	for i := 0; i < shift; i++ {
		var d int64
		if i < len(fracDigits) {
			d = int64(fracDigits[i] - '0')
		}
		if minor > (MaxMinor-d)/10 {
			return 0, newParseError(input, ReasonTooLarge, "exceeds maximum allowed amount")
		}
		minor = minor*10 + d
	}

	if minor == 0 {
		return 0, newParseError(input, ReasonZero, "amount must be greater than zero")
	}

	return minor, nil
}

// Format renders an integer paise count with the ₹ prefix, Western digits, and
// Indian lakh/crore grouping. List drops ".00" for whole rupees; Form always
// emits two decimal places.
func Format(minor int64, style Style) string {
	neg, rupees, paise := splitMinor(minor)

	var b strings.Builder
	if neg {
		b.WriteByte('-')
	}
	b.WriteString(rupeePrefix)
	b.WriteString(groupIndian(strconv.FormatUint(rupees, 10)))

	if style == Form || paise != 0 {
		b.WriteByte('.')
		writeTwoDigits(&b, paise)
	}

	return b.String()
}

// FormValue renders an integer paise count as plain editable decimal text with
// no currency symbol and no grouping (e.g. "250.00", "125000.00").
func FormValue(minor int64) string {
	neg, rupees, paise := splitMinor(minor)

	var b strings.Builder
	if neg {
		b.WriteByte('-')
	}
	b.WriteString(strconv.FormatUint(rupees, 10))
	b.WriteByte('.')
	writeTwoDigits(&b, paise)
	return b.String()
}

func splitMinor(minor int64) (neg bool, rupees uint64, paise uint64) {
	var abs uint64
	if minor < 0 {
		neg = true
		abs = uint64(-(minor + 1)) + 1
	} else {
		abs = uint64(minor)
	}
	return neg, abs / 100, abs % 100
}

func writeTwoDigits(b *strings.Builder, v uint64) {
	b.WriteByte(byte('0' + v/10))
	b.WriteByte(byte('0' + v%10))
}

func groupIndian(digits string) string {
	n := len(digits)
	if n <= 3 {
		return digits
	}

	head := digits[:n-3]
	tail := digits[n-3:]

	var b strings.Builder
	b.Grow(n + (len(head)+1)/2)

	rem := len(head) % 2
	if rem == 1 {
		b.WriteByte(head[0])
		head = head[1:]
		if len(head) > 0 {
			b.WriteByte(',')
		}
	}

	for i := 0; i < len(head); i += 2 {
		if i > 0 {
			b.WriteByte(',')
		}
		b.WriteString(head[i : i+2])
	}

	b.WriteByte(',')
	b.WriteString(tail)
	return b.String()
}
