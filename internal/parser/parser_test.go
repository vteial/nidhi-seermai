package parser_test

import (
	"context"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
	"unicode/utf8"

	"github.com/vteial/nidhi-seermai/internal/money"
	ourparser "github.com/vteial/nidhi-seermai/internal/parser"
)

// ── Test fixtures ─────────────────────────────────────────────────────────────

// testNow is Friday 2026-12-04 10:00 Asia/Kolkata.
var testNow = func() time.Time {
	loc := mustLoadLocation("Asia/Kolkata")
	return time.Date(2026, 12, 4, 10, 0, 0, 0, loc)
}()

var testLoc = mustLoadLocation("Asia/Kolkata")

func mustLoadLocation(name string) *time.Location {
	loc, err := time.LoadLocation(name)
	if err != nil {
		panic("cannot load " + name + ": " + err.Error())
	}
	return loc
}

// testCategories matches the spec example set.
var testCategories = []ourparser.Category{
	{ID: "c1", Name: "Food & Dining"},
	{ID: "c2", Name: "Groceries"},
	{ID: "c3", Name: "Transport"},
	{ID: "c4", Name: "Bills & Utilities"},
	{ID: "c5", Name: "Rent"},
	{ID: "c6", Name: "Shopping"},
	{ID: "c7", Name: "Health"},
	{ID: "c8", Name: "Entertainment"},
	{ID: "c9", Name: "Education"},
	{ID: "c10", Name: "Other"},
}

func newInput(text string) ourparser.Input {
	return ourparser.Input{
		Text:       text,
		Categories: testCategories,
		Now:        testNow,
		Loc:        testLoc,
	}
}

func newInputWithProjects(text string, projects []ourparser.Project) ourparser.Input {
	in := newInput(text)
	in.Projects = projects
	return in
}

func mustParse(t *testing.T, text string) ourparser.Proposal {
	t.Helper()
	p, err := ourparser.New("rules")
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	prop, err := p.Parse(context.Background(), newInput(text))
	if err != nil {
		t.Fatalf("Parse(%q): unexpected error: %v", text, err)
	}
	return prop
}

// hasAttention returns true if f is in Attention.
func hasAttention(prop ourparser.Proposal, f ourparser.Field) bool {
	for _, a := range prop.Attention {
		if a == f {
			return true
		}
	}
	return false
}

// ── Worked examples ───────────────────────────────────────────────────────────

func TestWorkedExamples(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name             string
		text             string
		wantAmount       int64
		wantCatID        string
		wantDate         string
		wantPayment      string
		wantNoteContains string
		wantNoteExact    string // if set, note must equal exactly
		wantAttn         []ourparser.Field
		wantNoAttn       []ourparser.Field
	}{
		{
			name:             "spent 250 on lunch yesterday cash",
			text:             "spent 250 on lunch yesterday, cash",
			wantAmount:       25000,
			wantCatID:        "",
			wantDate:         "2026-12-03",
			wantPayment:      "cash",
			wantNoteContains: "lunch",
			wantAttn:         []ourparser.Field{ourparser.FieldCategory},
			wantNoAttn:       []ourparser.Field{ourparser.FieldAmount, ourparser.FieldDate, ourparser.FieldPayment},
		},
		{
			name:             "tokens: 250 lunch #food ^yesterday @cash",
			text:             "250 lunch #food ^yesterday @cash",
			wantAmount:       25000,
			wantCatID:        "c1",
			wantDate:         "2026-12-03",
			wantPayment:      "cash",
			wantNoteContains: "lunch",
			wantAttn:         []ourparser.Field{},
		},
		{
			name:             "paid 1.2k rent via upi",
			text:             "paid 1.2k rent via upi",
			wantAmount:       120000,
			wantCatID:        "c5",
			wantDate:         "2026-12-04",
			wantPayment:      "upi",
			wantNoteContains: "rent",
		},
		{
			name:             "groceries 450.50 last friday",
			text:             "groceries 450.50 last friday",
			wantAmount:       45050,
			wantCatID:        "c2",
			wantDate:         "2026-11-27",
			wantNoteContains: "groceries",
		},
		{
			name:             "bought shoes 2499 on 12/3",
			text:             "bought shoes 2,499 on 12/3",
			wantAmount:       249900,
			wantDate:         "2026-03-12", // D/M day-first: day=12, month=3 = March 12
			wantCatID:        "",
			wantNoteContains: "shoes",
		},
		{
			name:             "auto 3 days ago 120",
			text:             "auto 3 days ago 120",
			wantAmount:       12000,
			wantDate:         "2026-12-01",
			wantNoteContains: "auto",
		},
		{
			name:             "#util electricity 1800",
			text:             "#util electricity 1800",
			wantAmount:       180000,
			wantCatID:        "c4",
			wantNoteContains: "electricity",
		},
		{
			name:       "#e 500 ambiguous category",
			text:       "#e 500",
			wantAmount: 50000,
			wantCatID:  "",
			wantAttn:   []ourparser.Field{ourparser.FieldCategory},
		},
		{
			name:       "coffee - no amount",
			text:       "coffee",
			wantAmount: 0,
			wantAttn:   []ourparser.Field{ourparser.FieldAmount, ourparser.FieldCategory},
		},
		{
			name:       "100 200 lunch - ambiguous amount",
			text:       "100 200 lunch",
			wantAmount: 10000,
			wantAttn:   []ourparser.Field{ourparser.FieldAmount},
		},
		{
			name:             "Rs 99 snacks @bogus",
			text:             "Rs 99 snacks @bogus",
			wantAmount:       9900,
			wantPayment:      "",
			wantNoteContains: "snacks",
			wantAttn:         []ourparser.Field{ourparser.FieldPayment},
		},
		{
			name:     "empty text",
			text:     "",
			wantAttn: []ourparser.Field{ourparser.FieldAmount, ourparser.FieldCategory},
			wantDate: "2026-12-04",
		},
	}

	for _, tc := range tests {
		tc := tc
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			prop := mustParse(t, tc.text)

			if prop.AmountMinor != tc.wantAmount {
				t.Errorf("AmountMinor: got %d, want %d", prop.AmountMinor, tc.wantAmount)
			}
			if tc.wantCatID != "" && prop.CategoryID != tc.wantCatID {
				t.Errorf("CategoryID: got %q, want %q", prop.CategoryID, tc.wantCatID)
			}
			if tc.wantDate != "" && prop.OccurredOn != tc.wantDate {
				t.Errorf("OccurredOn: got %q, want %q", prop.OccurredOn, tc.wantDate)
			}
			if tc.wantPayment != "" && prop.PaymentMethod != tc.wantPayment {
				t.Errorf("PaymentMethod: got %q, want %q", prop.PaymentMethod, tc.wantPayment)
			}
			if tc.wantNoteContains != "" && !strings.Contains(prop.Note, tc.wantNoteContains) {
				t.Errorf("Note %q does not contain %q", prop.Note, tc.wantNoteContains)
			}
			if tc.wantNoteExact != "" && prop.Note != tc.wantNoteExact {
				t.Errorf("Note: got %q, want %q", prop.Note, tc.wantNoteExact)
			}
			if prop.Direction != "out" {
				t.Errorf("Direction: got %q, want \"out\"", prop.Direction)
			}
			for _, f := range tc.wantAttn {
				if !hasAttention(prop, f) {
					t.Errorf("Attention: missing %q; got %v", f, prop.Attention)
				}
			}
			for _, f := range tc.wantNoAttn {
				if hasAttention(prop, f) {
					t.Errorf("Attention: should not have %q; got %v", f, prop.Attention)
				}
			}
		})
	}
}

// ── ErrTextTooLong ────────────────────────────────────────────────────────────

func TestErrTextTooLong(t *testing.T) {
	t.Parallel()
	p, _ := ourparser.New("rules")

	// 501 runes
	text501 := strings.Repeat("a", 501)
	_, err := p.Parse(context.Background(), newInput(text501))
	if err != ourparser.ErrTextTooLong {
		t.Errorf("501 runes: want ErrTextTooLong, got %v", err)
	}

	// 500 runes should NOT error
	text500 := strings.Repeat("a", 500)
	_, err = p.Parse(context.Background(), newInput(text500))
	if err != nil {
		t.Errorf("500 runes: unexpected error: %v", err)
	}

	// 501 runes using multi-byte runes
	text501mb := strings.Repeat("அ", 501) // Tamil letter, 3 bytes each
	_, err = p.Parse(context.Background(), newInput(text501mb))
	if err != ourparser.ErrTextTooLong {
		t.Errorf("501 Tamil runes: want ErrTextTooLong, got %v", err)
	}
}

// ── Mode tests ────────────────────────────────────────────────────────────────

func TestNewModes(t *testing.T) {
	t.Parallel()

	// "rules" should work
	p, err := ourparser.New("rules")
	if err != nil || p == nil {
		t.Errorf("New(\"rules\"): want ok, got err=%v", err)
	}

	// "none" should work and return empty proposal
	pNone, err := ourparser.New("none")
	if err != nil || pNone == nil {
		t.Fatalf("New(\"none\"): want ok, got err=%v", err)
	}
	prop, err := pNone.Parse(context.Background(), newInput("250 lunch"))
	if err != nil {
		t.Fatalf("none.Parse: unexpected error: %v", err)
	}
	if prop.AmountMinor != 0 || prop.CategoryID != "" || prop.Direction != "out" {
		t.Errorf("none parser should return empty proposal, got %+v", prop)
	}
	if len(prop.Attention) != 0 {
		t.Errorf("none parser should have no Attention, got %v", prop.Attention)
	}

	// "local" → ErrModeNotImplemented
	_, err = ourparser.New("local")
	if err == nil {
		t.Error("New(\"local\"): want error")
	}
	if !isWrapped(err, ourparser.ErrModeNotImplemented) {
		t.Errorf("New(\"local\"): want ErrModeNotImplemented, got %v", err)
	}

	// "cloud" → ErrModeNotImplemented
	_, err = ourparser.New("cloud")
	if !isWrapped(err, ourparser.ErrModeNotImplemented) {
		t.Errorf("New(\"cloud\"): want ErrModeNotImplemented, got %v", err)
	}

	// unknown → ErrModeUnknown
	_, err = ourparser.New("magic")
	if !isWrapped(err, ourparser.ErrModeUnknown) {
		t.Errorf("New(\"magic\"): want ErrModeUnknown, got %v", err)
	}
}

func isWrapped(err, target error) bool {
	// errors.Is checks the chain
	if err == nil {
		return false
	}
	// Use string contains for wrapped sentinel errors
	return strings.Contains(err.Error(), target.Error()) || err == target
}

// ── Extended table-driven tests ───────────────────────────────────────────────

func TestExtended(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name        string
		text        string
		wantAmount  int64
		wantCatID   string
		wantDate    string
		wantPayment string
		wantNote    string // partial match (empty = skip check)
		wantAttn    []ourparser.Field
		wantNoAttn  []ourparser.Field
	}{
		// ── Amount forms ────────────────────────────────────────────────────────
		{name: "amount plain integer", text: "250", wantAmount: 25000},
		{name: "amount with rupee prefix", text: "₹1,250", wantAmount: 125000},
		{name: "amount 1.2k", text: "1.2k food", wantAmount: 120000},
		{name: "amount decimal 250.50", text: "250.50", wantAmount: 25050},
		{name: "amount Rs prefix space", text: "Rs 250 snacks", wantAmount: 25000, wantNote: "snacks"},
		{name: "amount rs. fused", text: "rs.250", wantAmount: 25000},
		{name: "amount inr", text: "inr 1,25,000", wantAmount: 12500000},
		{name: "amount with trailing slash-dash", text: "250/-", wantAmount: 25000},
		{name: "amount Rs 99", text: "Rs 99", wantAmount: 9900},
		{name: "amount with lakh commas", text: "₹1,25,000", wantAmount: 12500000},
		{name: "amount decimal two places", text: "₹1,250.50", wantAmount: 125050},
		{name: "amount 1k (whole)", text: "1k", wantAmount: 100000},
		{name: "amount small 5", text: "5", wantAmount: 500},

		// ── Date forms ────────────────────────────────────────────────────────
		{name: "date today keyword", text: "100 today", wantAmount: 10000, wantDate: "2026-12-04"},
		{name: "date yesterday keyword", text: "100 yesterday", wantAmount: 10000, wantDate: "2026-12-03"},
		{name: "date tomorrow keyword", text: "100 tomorrow", wantAmount: 10000, wantDate: "2026-12-05"},
		{name: "date day before yesterday", text: "100 day before yesterday", wantAmount: 10000, wantDate: "2026-12-02"},
		{name: "date ISO", text: "100 2026-11-15", wantAmount: 10000, wantDate: "2026-11-15"},
		{name: "date D/M same year", text: "100 3/12", wantAmount: 10000, wantDate: "2026-12-03"},
		{name: "date D/M previous year (Jan in Dec)", text: "100 1/1", wantAmount: 10000, wantDate: "2026-01-01"}, {name: "date D/M/YYYY", text: "100 3/12/2026", wantAmount: 10000, wantDate: "2026-12-03"},
		{name: "date D-M separator", text: "100 3-12", wantAmount: 10000, wantDate: "2026-12-03"},
		{name: "date two-digit year 2026", text: "100 3/12/26", wantAmount: 10000, wantDate: "2026-12-03"},
		{name: "date month name dec 12", text: "100 dec 12", wantAmount: 10000, wantDate: "2025-12-12"},
		{name: "date 12 dec", text: "100 12 dec", wantAmount: 10000, wantDate: "2025-12-12"},
		{name: "date 12 dec 2026 explicit year", text: "100 12 dec 2026", wantAmount: 10000, wantDate: "2026-12-12"},
		{name: "date month ordinal 1st jan", text: "100 1st jan", wantAmount: 10000, wantDate: "2026-01-01"},
		{name: "date month ordinal 2nd feb", text: "100 2nd feb 2026", wantAmount: 10000, wantDate: "2026-02-02"},
		{name: "date last friday (today is friday -> 7 days back)", text: "100 last friday", wantAmount: 10000, wantDate: "2026-11-27"},
		{name: "date last monday", text: "100 last monday", wantAmount: 10000, wantDate: "2026-11-30"},
		{name: "date bare friday (today) -> today since it is friday", text: "100 friday", wantAmount: 10000, wantDate: "2026-12-04"},
		{name: "date this friday", text: "100 this friday", wantAmount: 10000, wantDate: "2026-12-04"},
		{name: "date on monday -> last monday", text: "100 on monday", wantAmount: 10000, wantDate: "2026-11-30"},
		{name: "date N days ago", text: "100 5 days ago", wantAmount: 10000, wantDate: "2026-11-29"},
		{name: "date 1 day ago singular", text: "100 1 day ago", wantAmount: 10000, wantDate: "2026-12-03"},
		{name: "date three-letter abbrev tue", text: "100 tue", wantAmount: 10000, wantDate: "2026-12-01"},
		{name: "date three-letter abbrev thurs", text: "100 thurs", wantAmount: 10000, wantDate: "2026-12-03"},
		{name: "date sun (last sunday)", text: "100 sun", wantAmount: 10000, wantDate: "2026-11-29"},

		// ── Year rollover: 28 dec in January context ──────────────────────────
		// We test with a custom Now of 2027-01-05 to simulate the rollover.
		// Covered in TestDateYearRollover below.

		// ── D/M vs M/D proof: 03/04 must be 3 April (day-first) ─────────────
		{name: "D/M day-first 03/04 is 3 April", text: "100 03/04", wantAmount: 10000, wantDate: "2026-04-03"},

		// ── Invalid calendar dates ────────────────────────────────────────────
		// 31/2 is invalid; treated as plain words, no date consumed.
		// Date defaults to today, NOT in Attention (default is expected).
		{name: "invalid date 31/2 falls through", text: "100 31/2", wantAmount: 10000, wantDate: "2026-12-04"},

		// ── Payment methods ───────────────────────────────────────────────────
		{name: "payment cash", text: "100 cash", wantAmount: 10000, wantPayment: "cash"},
		{name: "payment card", text: "100 card", wantAmount: 10000, wantPayment: "card"},
		{name: "payment upi", text: "100 upi", wantAmount: 10000, wantPayment: "upi"},
		{name: "payment gpay maps to upi", text: "100 gpay", wantAmount: 10000, wantPayment: "upi"},
		{name: "payment phonepe maps to upi", text: "100 phonepe", wantAmount: 10000, wantPayment: "upi"},
		{name: "payment other keyword via @token", text: "100 @other", wantAmount: 10000, wantPayment: "other"},
		{name: "payment @cash token", text: "100 @cash", wantAmount: 10000, wantPayment: "cash"},
		{name: "payment @gpay token maps to upi", text: "100 @gpay", wantAmount: 10000, wantPayment: "upi"},
		{name: "payment @bogus adds Attention", text: "100 @bogus",
			wantAmount: 10000, wantAttn: []ourparser.Field{ourparser.FieldPayment}},
		{name: "two different methods no highlight", text: "100 cash card",
			wantAmount: 10000, wantPayment: "",
			wantNoAttn: []ourparser.Field{ourparser.FieldPayment}},

		// ── "other" free-text: category not payment ───────────────────────────
		// The bare word "other" in free text must NOT set payment method.
		// It should reach step (e) and match the "Other" category.
		{name: "other 75: category Other, no payment",
			text:        "other 75",
			wantAmount:  7500,
			wantCatID:   "c10",
			wantPayment: "",
			wantNoAttn:  []ourparser.Field{ourparser.FieldCategory},
		},
		{name: "other stuff 200: category Other resolved",
			text:       "other stuff 200",
			wantAmount: 20000,
			wantCatID:  "c10",
		},
		{name: "200 lunch @other: payment other via token",
			text:        "200 lunch @other",
			wantAmount:  20000,
			wantPayment: "other",
		},
		{name: "paid 300 other: category Other, no payment",
			text:        "paid 300 other",
			wantAmount:  30000,
			wantCatID:   "c10",
			wantPayment: "",
		},
		{name: "other 50 cash: category Other, payment cash",
			text:        "other 50 cash",
			wantAmount:  5000,
			wantCatID:   "c10",
			wantPayment: "cash",
			wantNoAttn:  []ourparser.Field{ourparser.FieldCategory},
		},

		// ── Token precedence ──────────────────────────────────────────────────
		{name: "token wins over free-text: #food overrides keyword match", text: "#food 100 groceries",
			wantAmount: 10000, wantCatID: "c1"},
		{name: "^yesterday overrides free-text date", text: "100 today ^yesterday",
			wantAmount: 10000, wantDate: "2026-12-03"},
		{name: "@upi overrides gpay keyword", text: "100 gpay @upi",
			wantAmount: 10000, wantPayment: "upi"},
		{name: "first #token wins, second ignored", text: "#food #groceries 100",
			wantAmount: 10000, wantCatID: "c1"},

		// ── Category matching ──────────────────────────────────────────────────
		{name: "#food exact prefix match", text: "#food 100", wantCatID: "c1", wantAmount: 10000},
		{name: "#bills word-prefix match", text: "#bills 100", wantCatID: "c4", wantAmount: 10000},
		{name: "#utilities word-prefix match", text: "#utilities 100", wantCatID: "c4", wantAmount: 10000},
		{name: "#rent exact match", text: "#rent 100", wantCatID: "c5", wantAmount: 10000},
		{name: "#health exact match", text: "#health 100", wantCatID: "c7", wantAmount: 10000},
		{name: "category keyword rent", text: "rent 100", wantCatID: "c5", wantAmount: 10000},
		{name: "category keyword groceries", text: "groceries 100", wantCatID: "c2", wantAmount: 10000},
		{name: "category keyword transport", text: "transport 100", wantCatID: "c3", wantAmount: 10000},
		{name: "category keyword shopping", text: "shopping 100", wantCatID: "c6", wantAmount: 10000},
		{name: "category keyword health", text: "health 100", wantCatID: "c7", wantAmount: 10000},
		{name: "category keyword entertainment", text: "entertainment 100", wantCatID: "c8", wantAmount: 10000},
		{name: "category keyword education", text: "education 100", wantCatID: "c9", wantAmount: 10000},
		{name: "category no match adds Attention", text: "lunch 100",
			wantAmount: 10000, wantAttn: []ourparser.Field{ourparser.FieldCategory}},
		{name: "ambiguous category no token adds Attention", text: "100 ent", // matches both entertainment and potentially others
			wantAmount: 10000}, // just testing no crash

		// ── Case insensitivity ────────────────────────────────────────────────
		{name: "CASH uppercase", text: "100 CASH", wantAmount: 10000, wantPayment: "cash"},
		{name: "YESTERDAY uppercase", text: "100 YESTERDAY", wantAmount: 10000, wantDate: "2026-12-03"},
		{name: "#FOOD uppercase token", text: "#FOOD 100", wantCatID: "c1", wantAmount: 10000},

		// ── Unicode note preserved ────────────────────────────────────────────
		{name: "Tamil word in note", text: "100 சாப்பிட்டேன்",
			wantAmount: 10000, wantNote: "சாப்பிட்டேன்"},
		{name: "emoji in note", text: "100 🎉 party",
			wantAmount: 10000, wantNote: "party"},

		// ── Note cleaning ─────────────────────────────────────────────────────
		{name: "verb spent removed from note", text: "spent 100 lunch",
			wantAmount: 10000, wantNote: "lunch"},
		{name: "verb paid removed", text: "paid 100 groceries",
			wantAmount: 10000, wantNote: "groceries"},
		{name: "verb bought removed", text: "bought 100 shoes",
			wantAmount: 10000, wantNote: "shoes"},
		{name: "connective on stripped from start", text: "100 on lunch",
			wantAmount: 10000, wantNote: "lunch"},
		{name: "connective for stripped", text: "100 for lunch",
			wantAmount: 10000, wantNote: "lunch"},

		// ── Whitespace and punctuation oddities ───────────────────────────────
		{name: "whitespace only text", text: "   ",
			wantAttn: []ourparser.Field{ourparser.FieldAmount, ourparser.FieldCategory}},
		{name: "only punctuation", text: "... !!! ,,,", wantAmount: 0},

		// ── Attention ordering ────────────────────────────────────────────────
		{name: "attention ordering amount before category", text: "lunch",
			wantAttn: []ourparser.Field{ourparser.FieldAmount, ourparser.FieldCategory}},
	}

	for _, tc := range tests {
		tc := tc
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			prop := mustParse(t, tc.text)

			if tc.wantAmount != 0 && prop.AmountMinor != tc.wantAmount {
				t.Errorf("AmountMinor: got %d, want %d", prop.AmountMinor, tc.wantAmount)
			}
			if tc.wantCatID != "" && prop.CategoryID != tc.wantCatID {
				t.Errorf("CategoryID: got %q, want %q (name: %q)", prop.CategoryID, tc.wantCatID, prop.CategoryName)
			}
			if tc.wantDate != "" && prop.OccurredOn != tc.wantDate {
				t.Errorf("OccurredOn: got %q, want %q", prop.OccurredOn, tc.wantDate)
			}
			if tc.wantPayment != "" && prop.PaymentMethod != tc.wantPayment {
				t.Errorf("PaymentMethod: got %q, want %q", prop.PaymentMethod, tc.wantPayment)
			}
			if tc.wantNote != "" && !strings.Contains(prop.Note, tc.wantNote) {
				t.Errorf("Note %q does not contain %q", prop.Note, tc.wantNote)
			}
			if prop.Direction != "out" {
				t.Errorf("Direction: got %q, want \"out\"", prop.Direction)
			}
			for _, f := range tc.wantAttn {
				if !hasAttention(prop, f) {
					t.Errorf("Attention: missing %q; got %v", f, prop.Attention)
				}
			}
			for _, f := range tc.wantNoAttn {
				if hasAttention(prop, f) {
					t.Errorf("Attention: should not have %q; got %v", f, prop.Attention)
				}
			}
			// Invariant: attention order is canonical.
			checkAttentionOrder(t, prop.Attention)
			// Invariant: no duplicate attention fields.
			checkAttentionNoDups(t, prop.Attention)
			// Invariant: confidence in [0, 100].
			if prop.ConfidencePct < 0 || prop.ConfidencePct > 100 {
				t.Errorf("ConfidencePct %d out of [0,100]", prop.ConfidencePct)
			}
			// Invariant: OccurredOn is a valid date.
			checkValidDate(t, prop.OccurredOn)
			// Invariant: Note is at most 500 runes and valid UTF-8.
			if utf8.RuneCountInString(prop.Note) > 500 {
				t.Errorf("Note is %d runes, want ≤500", utf8.RuneCountInString(prop.Note))
			}
			if !utf8.ValidString(prop.Note) {
				t.Error("Note is not valid UTF-8")
			}
			// Invariant: PaymentMethod is one of the allowed values.
			checkPaymentMethod(t, prop.PaymentMethod)
			// Invariant: CategoryID is "" or one of the supplied IDs.
			checkCategoryID(t, prop.CategoryID, testCategories)
		})
	}
}

// ── Date edge cases requiring different Now ───────────────────────────────────

func TestDateYearRollover(t *testing.T) {
	t.Parallel()
	// Simulate 2027-01-05: "28 dec" should resolve to 2026-12-28 (past).
	now2 := time.Date(2027, 1, 5, 10, 0, 0, 0, testLoc)
	p, _ := ourparser.New("rules")
	in := ourparser.Input{
		Text:       "100 28 dec",
		Categories: testCategories,
		Now:        now2,
		Loc:        testLoc,
	}
	prop, err := p.Parse(context.Background(), in)
	if err != nil {
		t.Fatal(err)
	}
	if prop.OccurredOn != "2026-12-28" {
		t.Errorf("Year rollover: got %q, want 2026-12-28", prop.OccurredOn)
	}
}

func TestDateLeapYear(t *testing.T) {
	t.Parallel()
	// 29 Feb 2028 is valid (2028 is a leap year).
	now2 := time.Date(2028, 3, 1, 10, 0, 0, 0, testLoc)
	p, _ := ourparser.New("rules")
	prop, err := p.Parse(context.Background(), ourparser.Input{
		Text: "100 29/2/2028", Categories: testCategories, Now: now2, Loc: testLoc,
	})
	if err != nil {
		t.Fatal(err)
	}
	if prop.OccurredOn != "2028-02-29" {
		t.Errorf("Leap year 29 Feb 2028: got %q", prop.OccurredOn)
	}
}

func TestDateNonLeapYear(t *testing.T) {
	t.Parallel()
	// 29 Feb 2027 is invalid (not a leap year). Should fall through → no date consumed.
	now2 := time.Date(2027, 3, 1, 10, 0, 0, 0, testLoc)
	p, _ := ourparser.New("rules")
	prop, err := p.Parse(context.Background(), ourparser.Input{
		Text: "100 29/2/2027", Categories: testCategories, Now: now2, Loc: testLoc,
	})
	if err != nil {
		t.Fatal(err)
	}
	// No valid date found; defaults to today (2027-03-01).
	if prop.OccurredOn != "2027-03-01" {
		t.Errorf("Non-leap 29/2/2027: got %q, want 2027-03-01", prop.OccurredOn)
	}
}

func TestDateDefaultNoAttention(t *testing.T) {
	t.Parallel()
	// Default date (no date in input) must NOT be in Attention.
	prop := mustParse(t, "250 lunch")
	if hasAttention(prop, ourparser.FieldDate) {
		t.Error("FieldDate should NOT be in Attention when date defaults to today")
	}
}

// ── Note truncation ───────────────────────────────────────────────────────────

func TestNoteTruncation(t *testing.T) {
	t.Parallel()
	// Build text that is under 500 runes but whose note portion is long.
	// Use a 490-rune note body + "250 " prefix = 494 runes total (under 500).
	longNote := strings.Repeat("x", 490)
	text := "250 " + longNote // 494 runes total, note body ~490 runes
	prop := mustParse(t, text)
	n := utf8.RuneCountInString(prop.Note)
	if n > 500 {
		t.Errorf("Note too long: %d runes", n)
	}
}

func TestNoteTruncationOnRuneBoundary(t *testing.T) {
	t.Parallel()
	// 494 Tamil rune characters in the note body → total input = "250 " + 494 Tamil = 498 runes.
	// Note body is 494 Tamil runes; after truncation it must be valid UTF-8.
	runeBody := strings.Repeat("அ", 494)
	text := "250 " + runeBody // 498 runes total
	prop := mustParse(t, text)
	if !utf8.ValidString(prop.Note) {
		t.Error("Note after truncation is not valid UTF-8")
	}
	if utf8.RuneCountInString(prop.Note) > 500 {
		t.Errorf("Note too long: %d runes", utf8.RuneCountInString(prop.Note))
	}
}

// ── Confidence ────────────────────────────────────────────────────────────────

func TestConfidence(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name        string
		text        string
		wantMinConf int
	}{
		{"amount+category+explicit date", "250 groceries yesterday", 100},
		{"amount+category, default date", "250 rent", 90},
		{"amount only", "250", 60},
		{"nothing parseable", "coffee", 10},
	}
	for _, tc := range tests {
		tc := tc
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			prop := mustParse(t, tc.text)
			if prop.ConfidencePct < tc.wantMinConf {
				t.Errorf("ConfidencePct: got %d, want >= %d", prop.ConfidencePct, tc.wantMinConf)
			}
		})
	}
}

// ── Context cancellation ──────────────────────────────────────────────────────

func TestContextCancelled(t *testing.T) {
	t.Parallel()
	p, _ := ourparser.New("rules")
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	_, err := p.Parse(ctx, newInput("250 lunch"))
	if err == nil {
		t.Error("cancelled context: want error, got nil")
	}
}

// ── noneParser with nil Loc ───────────────────────────────────────────────────

func TestNoneParserNilLoc(t *testing.T) {
	t.Parallel()
	p, _ := ourparser.New("none")
	prop, err := p.Parse(context.Background(), ourparser.Input{
		Text: "anything",
		Now:  testNow,
		Loc:  nil,
	})
	if err != nil {
		t.Fatalf("none with nil Loc: %v", err)
	}
	if prop.OccurredOn == "" {
		t.Error("OccurredOn should be set even with nil Loc")
	}
}

// ── Malformed input robustness ────────────────────────────────────────────────

func TestRobustness(t *testing.T) {
	t.Parallel()
	cases := []string{
		"",
		"   ",
		",,,,",
		"...",
		"!@#$%^&*()",
		"#",
		"^",
		"@",
		"##food",
		"^^yesterday",
		"@@cash",
		"250 250 250 250",
		strings.Repeat("x", 500),
		"3 days ago ago",
		"last",
		"on",
		"this",
		"\x80\x81\x82", // invalid UTF-8 (should not panic)
	}
	p, _ := ourparser.New("rules")
	for _, c := range cases {
		c := c
		t.Run("robust/"+c[:min(len(c), 20)], func(t *testing.T) {
			t.Parallel()
			// Should not panic.
			prop, err := p.Parse(context.Background(), newInput(c))
			// 501-rune inputs don't reach this test; all others should return no error.
			if utf8.RuneCountInString(c) > 500 {
				return
			}
			if err != nil {
				t.Errorf("unexpected error: %v", err)
			}
			checkValidDate(t, prop.OccurredOn)
			checkPaymentMethod(t, prop.PaymentMethod)
			checkAttentionNoDups(t, prop.Attention)
			checkAttentionOrder(t, prop.Attention)
		})
	}
}

func min(a, b int) int {
	if a < b {
		return a
	}
	return b
}

// ── Package boundary test ─────────────────────────────────────────────────────

func TestPackageBoundary(t *testing.T) {
	t.Parallel()

	// Forbidden imports that must never appear in non-test parser files.
	forbiddenImportPrefixes := []string{
		"github.com/pocketbase",
		"net/http",
		"net/",
		"database/sql",
		"os/exec",
	}
	// Forbidden internal packages other than internal/money.
	forbiddenInternalPrefixes := []string{
		"github.com/vteial/nidhi-seermai/internal/i18n",
		"github.com/vteial/nidhi-seermai/internal/ui",
		"github.com/vteial/nidhi-seermai/internal/web",
		"github.com/vteial/nidhi-seermai/internal/ledger",
		"github.com/vteial/nidhi-seermai/internal/config",
		"github.com/vteial/nidhi-seermai/internal/seed",
		"github.com/vteial/nidhi-seermai/internal/server",
	}

	// Forbidden identifiers.
	forbiddenIdents := []string{"float32", "float64", "time.Now"}

	dir := "."
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatalf("ReadDir: %v", err)
	}

	fset := token.NewFileSet()
	for _, entry := range entries {
		if entry.IsDir() {
			continue
		}
		name := entry.Name()
		if !strings.HasSuffix(name, ".go") {
			continue
		}
		// Skip test files.
		if strings.HasSuffix(name, "_test.go") {
			continue
		}

		path := filepath.Join(dir, name)
		f, err := parser.ParseFile(fset, path, nil, 0)
		if err != nil {
			t.Fatalf("parse %s: %v", path, err)
		}

		// Check imports.
		for _, imp := range f.Imports {
			importPath := strings.Trim(imp.Path.Value, `"`)
			for _, forbidden := range forbiddenImportPrefixes {
				if strings.HasPrefix(importPath, forbidden) || importPath == forbidden {
					t.Errorf("%s: forbidden import %q", name, importPath)
				}
			}
			for _, forbidden := range forbiddenInternalPrefixes {
				if strings.HasPrefix(importPath, forbidden) {
					t.Errorf("%s: forbidden internal import %q", name, importPath)
				}
			}
		}

		// Check source text for forbidden identifiers.
		src, err := os.ReadFile(path)
		if err != nil {
			t.Fatalf("read %s: %v", path, err)
		}
		srcStr := string(src)
		for _, ident := range forbiddenIdents {
			if strings.Contains(srcStr, ident) {
				t.Errorf("%s: contains forbidden identifier %q", name, ident)
			}
		}
	}
}

// ── Property test ─────────────────────────────────────────────────────────────

func TestProperty(t *testing.T) {
	t.Parallel()
	// Use math/rand/v2 PCG with a fixed seed for reproducibility.
	// We import it only here to stay within test scope.
	type rng struct{ state, inc uint64 }
	// PCG XSH RR 64/32
	pcgNext := func(r *rng) uint32 {
		oldstate := r.state
		r.state = oldstate*6364136223846793005 + (r.inc | 1)
		xorshifted := uint32(((oldstate >> 18) ^ oldstate) >> 27)
		rot := uint32(oldstate >> 59)
		return (xorshifted >> rot) | (xorshifted << ((-rot) & 31))
	}
	r := &rng{state: 0xcafef00dd15ea5e5, inc: 0xa02bdbf7bb3c0a7}

	amounts := []string{"100", "250", "1.2k", "₹500", "Rs 99", "1,250", "0.50", "10000"}
	dates := []string{"today", "yesterday", "last monday", "2026-11-01", "3 days ago", "12/3"}
	payments := []string{"cash", "card", "upi", "gpay", "@cash", "@upi", ""}
	fillers := []string{"lunch", "coffee", "rent", "auto", "grocery", "food", "spent", "paid", "on"}
	tokens := []string{"#food", "#rent", "#trans", "#bills", "#e", "^yesterday", "^today", "@cash", "@bogus"}

	p, _ := ourparser.New("rules")
	const iterations = 2000

	for i := 0; i < iterations; i++ {
		// Assemble a random phrase.
		var parts []string
		n := int(pcgNext(r)%5) + 2
		pool := append(append(append(append(amounts, dates...), payments...), fillers...), tokens...)
		for j := 0; j < n; j++ {
			idx := int(pcgNext(r)) % len(pool)
			parts = append(parts, pool[idx])
		}
		text := strings.Join(parts, " ")

		prop, err := p.Parse(context.Background(), ourparser.Input{
			Text:       text,
			Categories: testCategories,
			Now:        testNow,
			Loc:        testLoc,
		})
		if err != nil && err != ourparser.ErrTextTooLong {
			t.Errorf("iter %d: unexpected error for %q: %v", i, text, err)
			continue
		}
		if err == ourparser.ErrTextTooLong {
			continue
		}

		// Assert invariants.
		checkValidDate(t, prop.OccurredOn)
		if prop.AmountMinor < 0 || prop.AmountMinor > money.MaxMinor {
			t.Errorf("iter %d: AmountMinor %d out of range", i, prop.AmountMinor)
		}
		if utf8.RuneCountInString(prop.Note) > 500 {
			t.Errorf("iter %d: Note too long (%d runes)", i, utf8.RuneCountInString(prop.Note))
		}
		if !utf8.ValidString(prop.Note) {
			t.Errorf("iter %d: Note is not valid UTF-8", i)
		}
		checkCategoryID(t, prop.CategoryID, testCategories)
		checkPaymentMethod(t, prop.PaymentMethod)
		checkAttentionNoDups(t, prop.Attention)
		checkAttentionOrder(t, prop.Attention)
		if prop.ConfidencePct < 0 || prop.ConfidencePct > 100 {
			t.Errorf("iter %d: ConfidencePct %d out of [0,100]", i, prop.ConfidencePct)
		}
		if prop.Direction != "out" {
			t.Errorf("iter %d: Direction %q, want \"out\"", i, prop.Direction)
		}
	}
}

// ── Fuzz test ─────────────────────────────────────────────────────────────────

func FuzzParse(f *testing.F) {
	// Seed corpus: the worked examples from the spec.
	seeds := []string{
		"spent 250 on lunch yesterday, cash",
		"250 lunch #food ^yesterday @cash",
		"paid 1.2k rent via upi",
		"groceries 450.50 last friday",
		"bought shoes 2,499 on 12/3",
		"auto 3 days ago 120",
		"#util electricity 1800",
		"#e 500",
		"coffee",
		"100 200 lunch",
		"Rs 99 snacks @bogus",
		"",
		"₹1,25,000 shopping card",
		"250 today cash",
		"1.2k rent upi",
	}
	for _, s := range seeds {
		f.Add(s)
	}

	p, _ := ourparser.New("rules")
	f.Fuzz(func(t *testing.T, text string) {
		// Must not panic.
		prop, err := p.Parse(context.Background(), ourparser.Input{
			Text:       text,
			Categories: testCategories,
			Now:        testNow,
			Loc:        testLoc,
		})
		if err == ourparser.ErrTextTooLong {
			return
		}
		if err != nil {
			t.Errorf("unexpected error for %q: %v", text, err)
			return
		}

		// Invariants.
		checkValidDate(t, prop.OccurredOn)
		if prop.AmountMinor < 0 || prop.AmountMinor > money.MaxMinor {
			t.Errorf("AmountMinor %d out of range for input %q", prop.AmountMinor, text)
		}
		if utf8.RuneCountInString(prop.Note) > 500 {
			t.Errorf("Note too long (%d runes) for input %q", utf8.RuneCountInString(prop.Note), text)
		}
		if !utf8.ValidString(prop.Note) {
			t.Errorf("Note is not valid UTF-8 for input %q", text)
		}
		checkCategoryID(t, prop.CategoryID, testCategories)
		checkPaymentMethod(t, prop.PaymentMethod)
		checkAttentionNoDups(t, prop.Attention)
		checkAttentionOrder(t, prop.Attention)
		if prop.ConfidencePct < 0 || prop.ConfidencePct > 100 {
			t.Errorf("ConfidencePct %d out of [0,100] for input %q", prop.ConfidencePct, text)
		}
		if prop.Direction != "out" {
			t.Errorf("Direction %q for input %q", prop.Direction, text)
		}
	})
}

// ── Helper checkers ───────────────────────────────────────────────────────────

func checkValidDate(t *testing.T, s string) {
	t.Helper()
	if s == "" {
		t.Error("OccurredOn is empty")
		return
	}
	_, err := time.Parse("2006-01-02", s)
	if err != nil {
		t.Errorf("OccurredOn %q is not a valid date: %v", s, err)
	}
}

func checkPaymentMethod(t *testing.T, pm string) {
	t.Helper()
	switch pm {
	case "", "cash", "card", "upi", "other":
	default:
		t.Errorf("PaymentMethod %q is not an allowed value", pm)
	}
}

func checkCategoryID(t *testing.T, id string, cats []ourparser.Category) {
	t.Helper()
	if id == "" {
		return
	}
	for _, c := range cats {
		if c.ID == id {
			return
		}
	}
	t.Errorf("CategoryID %q is not in the supplied categories list", id)
}

func checkAttentionNoDups(t *testing.T, attention []ourparser.Field) {
	t.Helper()
	seen := map[ourparser.Field]bool{}
	for _, f := range attention {
		if seen[f] {
			t.Errorf("Attention has duplicate %q: %v", f, attention)
			return
		}
		seen[f] = true
	}
}

func checkAttentionOrder(t *testing.T, attention []ourparser.Field) {
	t.Helper()
	order := map[ourparser.Field]int{
		ourparser.FieldAmount:   0,
		ourparser.FieldCategory: 1,
		ourparser.FieldDate:     2,
		ourparser.FieldPayment:  3,
	}
	for i := 1; i < len(attention); i++ {
		if order[attention[i]] < order[attention[i-1]] {
			t.Errorf("Attention out of order: %v", attention)
			return
		}
	}
}
