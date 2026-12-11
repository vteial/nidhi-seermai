package parser_test

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"testing"

	ourparser "github.com/vteial/nidhi-seermai/internal/parser"
)

type tagTestCase struct {
	Name         string   `json:"name"`
	Text         string   `json:"text"`
	ExistingTags []string `json:"existing_tags"`
	WantTags     []string `json:"want_tags"`
	WantNote     string   `json:"want_note"`
	WantAmount   int64    `json:"want_amount"`
	WantCatID    string   `json:"want_cat_id"`
	WantDate     string   `json:"want_date"`
	WantPayment  string   `json:"want_payment"`
	BaselineText string   `json:"baseline_text"`
}

func TestTagTokens(t *testing.T) {
	t.Parallel()

	raw, err := os.ReadFile(filepath.Join("testdata", "tags.json"))
	if err != nil {
		t.Fatalf("read testdata/tags.json: %v", err)
	}
	var cases []tagTestCase
	if err := json.Unmarshal(raw, &cases); err != nil {
		t.Fatalf("parse testdata/tags.json: %v", err)
	}
	if len(cases) == 0 {
		t.Fatal("testdata/tags.json has no cases")
	}

	p, err := ourparser.New("rules")
	if err != nil {
		t.Fatalf("New: %v", err)
	}

	for _, tc := range cases {
		tc := tc
		t.Run(tc.Name, func(t *testing.T) {
			t.Parallel()
			in := newInput(tc.Text)
			in.Tags = tc.ExistingTags
			prop, err := p.Parse(context.Background(), in)
			if err != nil {
				t.Fatalf("Parse(%q): unexpected error: %v", tc.Text, err)
			}

			if !reflect.DeepEqual(prop.Tags, tc.WantTags) {
				t.Errorf("Tags: got %#v, want %#v", prop.Tags, tc.WantTags)
			}
			if prop.Note != tc.WantNote {
				t.Errorf("Note: got %q, want %q", prop.Note, tc.WantNote)
			}
			if prop.AmountMinor != tc.WantAmount {
				t.Errorf("AmountMinor: got %d, want %d", prop.AmountMinor, tc.WantAmount)
			}
			if tc.WantCatID != "" && prop.CategoryID != tc.WantCatID {
				t.Errorf("CategoryID: got %q, want %q", prop.CategoryID, tc.WantCatID)
			}
			if tc.WantDate != "" && prop.OccurredOn != tc.WantDate {
				t.Errorf("OccurredOn: got %q, want %q", prop.OccurredOn, tc.WantDate)
			}
			if tc.WantPayment != "" && prop.PaymentMethod != tc.WantPayment {
				t.Errorf("PaymentMethod: got %q, want %q", prop.PaymentMethod, tc.WantPayment)
			}

			// Verify Attention, ConfidencePct, and non-tag fields match baseline without tags.
			if tc.BaselineText != "" || tc.Text == "+office +trip" {
				base, err := p.Parse(context.Background(), newInput(tc.BaselineText))
				if err != nil {
					t.Fatalf("baseline Parse(%q): %v", tc.BaselineText, err)
				}
				if prop.ConfidencePct != base.ConfidencePct {
					t.Errorf("ConfidencePct changed by tags: got %d, baseline %d", prop.ConfidencePct, base.ConfidencePct)
				}
				if !reflect.DeepEqual(prop.Attention, base.Attention) {
					t.Errorf("Attention changed by tags: got %v, baseline %v", prop.Attention, base.Attention)
				}
				if prop.AmountMinor != base.AmountMinor || prop.CategoryID != base.CategoryID ||
					prop.CategoryName != base.CategoryName || prop.OccurredOn != base.OccurredOn ||
					prop.PaymentMethod != base.PaymentMethod || prop.Direction != base.Direction {
					t.Errorf("non-tag fields differed from baseline:\n got: %+v\nbase: %+v", prop, base)
				}
			}
		})
	}
}

func TestNoTagLeavesProposalUnchanged(t *testing.T) {
	t.Parallel()
	p, err := ourparser.New("rules")
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	phrases := []string{
		"",
		"coffee",
		"250 lunch #food ^yesterday @cash",
		"paid 1.2k rent via upi",
		"250 + taxi",
	}
	for _, phrase := range phrases {
		without := newInput(phrase)
		with := newInput(phrase)
		with.Tags = []string{"Office", "Trip"}

		pWithout, err := p.Parse(context.Background(), without)
		if err != nil {
			t.Fatalf("Parse(%q) without tags: %v", phrase, err)
		}
		pWith, err := p.Parse(context.Background(), with)
		if err != nil {
			t.Fatalf("Parse(%q) with tags: %v", phrase, err)
		}
		if !reflect.DeepEqual(pWith, pWithout) {
			t.Errorf("Parse(%q) differed when Input.Tags supplied:\nwith:    %+v\nwithout: %+v", phrase, pWith, pWithout)
		}
		if pWith.Tags != nil {
			t.Errorf("Parse(%q): expected nil Tags, got %#v", phrase, pWith.Tags)
		}
	}
}

func TestNoneParserIgnoresTags(t *testing.T) {
	t.Parallel()
	p, err := ourparser.New("none")
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	in := newInput("250 taxi +office +trip")
	in.Tags = []string{"Office", "Trip"}
	prop, err := p.Parse(context.Background(), in)
	if err != nil {
		t.Fatalf("none.Parse: %v", err)
	}
	if prop.Tags != nil {
		t.Errorf("none parser returned Tags=%#v, want nil", prop.Tags)
	}
}
