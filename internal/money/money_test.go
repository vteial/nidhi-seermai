package money_test

import (
	"errors"
	"math"
	"math/rand/v2"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/vteial/nidhi-seermai/internal/money"
)

func TestParseValid(t *testing.T) {
	tests := []struct {
		name  string
		input string
		want  int64
	}{
		{name: "plain integer", input: "1250", want: 125000},
		{name: "comma grouped thousands", input: "1,250", want: 125000},
		{name: "indian lakh grouping", input: "1,25,000", want: 12500000},
		{name: "western thousand grouping", input: "125,000", want: 12500000},
		{name: "decimal two places", input: "250.50", want: 25050},
		{name: "decimal one place", input: "250.5", want: 25050},
		{name: "leading dot", input: ".5", want: 50},
		{name: "leading dot two places", input: ".05", want: 5},
		{name: "trailing dot", input: "5.", want: 500},
		{name: "lowercase k suffix", input: "1.2k", want: 120000},
		{name: "uppercase K suffix", input: "1.5K", want: 150000},
		{name: "k suffix four decimals exact", input: "1.2345k", want: 123450},
		{name: "k suffix five decimals exact", input: "1.23456k", want: 123456},
		{name: "k suffix one paisa", input: "0.00001k", want: 1},
		{name: "rupee sign prefix", input: "₹1,250", want: 125000},
		{name: "rupee sign with spaces", input: "  ₹  1,250.50  ", want: 125050},
		{name: "surrounding spaces", input: " 250 ", want: 25000},
		{name: "leading zeros", input: "00250", want: 25000},
		{name: "many leading zeros", input: "000000000000000000000001", want: 100},
		{name: "minimum valid one paisa", input: "0.01", want: 1},
		{name: "maximum allowed rupees", input: "99,99,99,999.99", want: money.MaxMinor},
		{name: "maximum allowed plain", input: "999999999.99", want: money.MaxMinor},
		{name: "maximum allowed with k", input: "999999.99999k", want: money.MaxMinor},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got, err := money.Parse(tc.input)
			if err != nil {
				t.Fatalf("Parse(%q) returned unexpected error: %v", tc.input, err)
			}
			if got != tc.want {
				t.Errorf("Parse(%q) = %d, want %d", tc.input, got, tc.want)
			}
		})
	}
}

func TestParseInvalid(t *testing.T) {
	tests := []struct {
		name     string
		input    string
		wantErr  error
		wantCode money.Reason
	}{
		{name: "empty string", input: "", wantErr: money.ErrEmpty, wantCode: money.ReasonEmpty},
		{name: "whitespace only", input: "   \t\n ", wantErr: money.ErrEmpty, wantCode: money.ReasonEmpty},
		{name: "zero integer", input: "0", wantErr: money.ErrZero, wantCode: money.ReasonZero},
		{name: "zero decimals", input: "0.00", wantErr: money.ErrZero, wantCode: money.ReasonZero},
		{name: "zero with k", input: "0k", wantErr: money.ErrZero, wantCode: money.ReasonZero},
		{name: "zero trailing dot", input: "0.", wantErr: money.ErrZero, wantCode: money.ReasonZero},
		{name: "zero leading dot", input: ".0", wantErr: money.ErrZero, wantCode: money.ReasonZero},
		{name: "negative integer", input: "-250", wantErr: money.ErrNegative, wantCode: money.ReasonNegative},
		{name: "negative with rupee after minus", input: "-₹250", wantErr: money.ErrNegative, wantCode: money.ReasonNegative},
		{name: "negative with rupee before minus", input: "₹-250", wantErr: money.ErrNegative, wantCode: money.ReasonNegative},
		{name: "negative with rupee space minus", input: "₹ -250", wantErr: money.ErrNegative, wantCode: money.ReasonNegative},
		{name: "leading plus prefix", input: "+250", wantErr: money.ErrInvalidChar, wantCode: money.ReasonInvalidChar},
		{name: "dollar prefix", input: "$250", wantErr: money.ErrInvalidChar, wantCode: money.ReasonInvalidChar},
		{name: "Rs prefix", input: "Rs 250", wantErr: money.ErrInvalidChar, wantCode: money.ReasonInvalidChar},
		{name: "trailing non-k letter", input: "250m", wantErr: money.ErrInvalidChar, wantCode: money.ReasonInvalidChar},
		{name: "double k suffix", input: "1.2kk", wantErr: money.ErrInvalidChar, wantCode: money.ReasonInvalidChar},
		{name: "space before k", input: "1.2 k", wantErr: money.ErrInvalidChar, wantCode: money.ReasonInvalidChar},
		{name: "embedded space", input: "1 250", wantErr: money.ErrInvalidChar, wantCode: money.ReasonInvalidChar},
		{name: "non-ASCII digits", input: "௨௫௦", wantErr: money.ErrInvalidChar, wantCode: money.ReasonInvalidChar},
		{name: "leading comma", input: ",250", wantErr: money.ErrInvalidComma, wantCode: money.ReasonInvalidComma},
		{name: "trailing comma", input: "250,", wantErr: money.ErrInvalidComma, wantCode: money.ReasonInvalidComma},
		{name: "trailing comma before k", input: "1,k", wantErr: money.ErrInvalidComma, wantCode: money.ReasonInvalidComma},
		{name: "doubled comma", input: "1,,250", wantErr: money.ErrInvalidComma, wantCode: money.ReasonInvalidComma},
		{name: "comma before dot", input: "1,.50", wantErr: money.ErrInvalidComma, wantCode: money.ReasonInvalidComma},
		{name: "comma after dot", input: "1.,50", wantErr: money.ErrInvalidComma, wantCode: money.ReasonInvalidComma},
		{name: "comma in fractional digits", input: "1.2,3", wantErr: money.ErrInvalidComma, wantCode: money.ReasonInvalidComma},
		{name: "two dots", input: "1.2.3", wantErr: money.ErrTooManyDots, wantCode: money.ReasonTooManyDots},
		{name: "more than two decimals", input: "250.505", wantErr: money.ErrTooPrecise, wantCode: money.ReasonTooPrecise},
		{name: "three decimals trailing zero", input: "250.500", wantErr: money.ErrTooPrecise, wantCode: money.ReasonTooPrecise},
		{name: "k suffix six decimals too precise", input: "1.234567k", wantErr: money.ErrTooPrecise, wantCode: money.ReasonTooPrecise},
		{name: "dot only", input: ".", wantErr: money.ErrNoDigits, wantCode: money.ReasonNoDigits},
		{name: "rupee sign only", input: "₹", wantErr: money.ErrNoDigits, wantCode: money.ReasonNoDigits},
		{name: "k suffix only", input: "k", wantErr: money.ErrNoDigits, wantCode: money.ReasonNoDigits},
		{name: "dot and k only", input: ".k", wantErr: money.ErrNoDigits, wantCode: money.ReasonNoDigits},
		{name: "max plus one paisa", input: "100,00,00,000.00", wantErr: money.ErrTooLarge, wantCode: money.ReasonTooLarge},
		{name: "max plus one via integer", input: "1000000000", wantErr: money.ErrTooLarge, wantCode: money.ReasonTooLarge},
		{name: "max plus one via k", input: "1000000k", wantErr: money.ErrTooLarge, wantCode: money.ReasonTooLarge},
		{name: "huge overflow input", input: "999999999999999999999999", wantErr: money.ErrTooLarge, wantCode: money.ReasonTooLarge},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got, err := money.Parse(tc.input)
			if err == nil {
				t.Fatalf("Parse(%q) = %d, want error %v", tc.input, got, tc.wantCode)
			}
			if !errors.Is(err, tc.wantErr) {
				t.Errorf("Parse(%q) error = %v, does not match errors.Is(%v)", tc.input, err, tc.wantErr)
			}
			var pe *money.ParseError
			if !errors.As(err, &pe) {
				t.Fatalf("Parse(%q) error type = %T, want *money.ParseError", tc.input, err)
			}
			if pe.Reason != tc.wantCode {
				t.Errorf("Parse(%q) Reason = %q, want %q", tc.input, pe.Reason, tc.wantCode)
			}
			if pe.Error() == "" {
				t.Errorf("Parse(%q) Error() returned empty string", tc.input)
			}
		})
	}

	// Verify sentinel Error() without Detail and non-ParseError Is() branch.
	if money.ErrEmpty.Error() == "" {
		t.Error("ErrEmpty.Error() returned empty string")
	}
	if errors.Is(money.ErrEmpty, errors.New("other")) {
		t.Error("ErrEmpty should not match unrelated error")
	}
}

func TestFormat(t *testing.T) {
	tests := []struct {
		name     string
		minor    int64
		wantList string
		wantForm string
	}{
		{name: "zero", minor: 0, wantList: "₹0", wantForm: "₹0.00"},
		{name: "five paise", minor: 5, wantList: "₹0.05", wantForm: "₹0.05"},
		{name: "ninety-nine paise", minor: 99, wantList: "₹0.99", wantForm: "₹0.99"},
		{name: "one rupee", minor: 100, wantList: "₹1", wantForm: "₹1.00"},
		{name: "123.45", minor: 12345, wantList: "₹123.45", wantForm: "₹123.45"},
		{name: "1250 whole", minor: 125000, wantList: "₹1,250", wantForm: "₹1,250.00"},
		{name: "1,25,000.50", minor: 12500050, wantList: "₹1,25,000.50", wantForm: "₹1,25,000.50"},
		{name: "1,23,45,678.90", minor: 1234567890, wantList: "₹1,23,45,678.90", wantForm: "₹1,23,45,678.90"},
		{name: "12,34,56,789 whole", minor: 12345678900, wantList: "₹12,34,56,789", wantForm: "₹12,34,56,789.00"},
		{name: "max minor", minor: money.MaxMinor, wantList: "₹99,99,99,999.99", wantForm: "₹99,99,99,999.99"},
		{name: "negative whole", minor: -25000, wantList: "-₹250", wantForm: "-₹250.00"},
		{name: "negative fractional", minor: -25050, wantList: "-₹250.50", wantForm: "-₹250.50"},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			if got := money.Format(tc.minor, money.List); got != tc.wantList {
				t.Errorf("Format(%d, List) = %q, want %q", tc.minor, got, tc.wantList)
			}
			if got := money.Format(tc.minor, money.Form); got != tc.wantForm {
				t.Errorf("Format(%d, Form) = %q, want %q", tc.minor, got, tc.wantForm)
			}
		})
	}

	t.Run("MinInt64 does not panic", func(t *testing.T) {
		got := money.Format(math.MinInt64, money.Form)
		if !strings.HasPrefix(got, "-₹") || !strings.HasSuffix(got, ".08") {
			t.Errorf("Format(MinInt64, Form) = %q, unexpected format", got)
		}
	})
}

func TestFormValue(t *testing.T) {
	tests := []struct {
		name  string
		minor int64
		want  string
	}{
		{name: "zero", minor: 0, want: "0.00"},
		{name: "five paise", minor: 5, want: "0.05"},
		{name: "two fifty", minor: 25000, want: "250.00"},
		{name: "one lakh twenty five thousand", minor: 12500000, want: "125000.00"},
		{name: "max minor", minor: money.MaxMinor, want: "999999999.99"},
		{name: "negative", minor: -25000, want: "-250.00"},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			if got := money.FormValue(tc.minor); got != tc.want {
				t.Errorf("FormValue(%d) = %q, want %q", tc.minor, got, tc.want)
			}
		})
	}
}

func TestRoundTripProperty(t *testing.T) {
	rng := rand.New(rand.NewPCG(20261204, 42))

	// Check boundary values plus 5,000 pseudo-random valid values across the full range.
	boundary := []int64{1, 2, 9, 10, 99, 100, 101, 999, 1000, 100000, 12500050, money.MaxMinor - 1, money.MaxMinor}
	for _, x := range boundary {
		checkRoundTrip(t, x)
	}

	for range 5000 {
		x := 1 + rng.Int64N(money.MaxMinor)
		checkRoundTrip(t, x)
	}
}

func checkRoundTrip(t *testing.T, x int64) {
	t.Helper()

	fv := money.FormValue(x)
	got, err := money.Parse(fv)
	if err != nil || got != x {
		t.Fatalf("Parse(FormValue(%d) = %q) = (%d, %v), want (%d, nil)", x, fv, got, err, x)
	}

	for _, style := range []money.Style{money.List, money.Form} {
		formatted := money.Format(x, style)
		gotFmt, err := money.Parse(formatted)
		if err != nil || gotFmt != x {
			t.Fatalf("Parse(Format(%d, %d) = %q) = (%d, %v), want (%d, nil)", x, style, formatted, gotFmt, err, x)
		}
	}
}

func TestNoFloatsInNonTestFiles(t *testing.T) {
	matches, err := filepath.Glob("*.go")
	if err != nil {
		t.Fatalf("filepath.Glob failed: %v", err)
	}
	if len(matches) == 0 {
		t.Fatal("expected Go files in internal/money")
	}

	for _, file := range matches {
		if strings.HasSuffix(file, "_test.go") {
			continue
		}
		raw, err := os.ReadFile(file)
		if err != nil {
			t.Fatalf("ReadFile(%s) failed: %v", file, err)
		}
		src := string(raw)
		for _, forbidden := range []string{"float32", "float64", `"math"`} {
			if strings.Contains(src, forbidden) {
				t.Errorf("non-test file %s contains forbidden token %s", file, forbidden)
			}
		}
	}
}
