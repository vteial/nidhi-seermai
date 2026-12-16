package parser_test

import (
	"context"
	"reflect"
	"strings"
	"testing"

	ourparser "github.com/vteial/nidhi-seermai/internal/parser"
)

var testProjects = []ourparser.Project{
	{ID: "p1", Name: "Kitchen refresh"},
	{ID: "p2", Name: "Goa trip"},
	{ID: "p3", Name: "Goa wedding"},
	{ID: "p4", Name: "Roof"},
	{ID: "p5", Name: "Roof repair"},
	{ID: "p6", Name: "சமையலறை புதுப்பிப்பு"},
	{ID: "p7", Name: "Mom's birthday"},
	{ID: "p8", Name: "Phase-2"},
}

func parseWithProjects(t *testing.T, text string, projects []ourparser.Project) ourparser.Proposal {
	t.Helper()
	p, err := ourparser.New("rules")
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	prop, err := p.Parse(context.Background(), newInputWithProjects(text, projects))
	if err != nil {
		t.Fatalf("Parse(%q): %v", text, err)
	}
	return prop
}

func TestProjectToken(t *testing.T) {
	t.Parallel()
	long60 := "a" + strings.Repeat("b", 59)
	long61 := "a" + strings.Repeat("b", 60)
	tests := []struct {
		name     string
		text     string
		projects []ourparser.Project
		wantID   string
		wantName string
		wantAttn bool   // FieldProject in Attention
		wantNote string // expected note
	}{
		{"prefix at word boundary", "250 tiles ~kitchen", testProjects, "p1", "Kitchen refresh", false, "tiles"},
		{"exact full name with underscore", "250 tiles ~Kitchen_refresh", testProjects, "p1", "Kitchen refresh", false, "tiles"},
		{"exact full name with dash", "250 tiles ~kitchen-refresh", testProjects, "p1", "Kitchen refresh", false, "tiles"},
		{"capitals ignored", "250 tiles ~KITCHEN", testProjects, "p1", "Kitchen refresh", false, "tiles"},
		{"partial word is not a prefix", "250 tiles ~kit", testProjects, "", "", true, "tiles"},
		{"no match", "250 tiles ~garage", testProjects, "", "", true, "tiles"},
		{"ambiguous prefix", "250 fuel ~goa", testProjects, "", "", true, "fuel"},
		{"exact beats prefix", "250 tar ~roof", testProjects, "p4", "Roof", false, "tar"},
		{"longer prefix disambiguates", "250 tar ~roof-repair", testProjects, "p5", "Roof repair", false, "tar"},
		{"closed project is not passed", "250 tiles ~kitchen", []ourparser.Project{{ID: "p2", Name: "Goa trip"}}, "", "", true, "tiles"},
		{"no open projects", "250 tiles ~kitchen", nil, "", "", true, "tiles"},
		{"token at start", "~kitchen 250 tiles", testProjects, "p1", "Kitchen refresh", false, "tiles"},
		{"token in middle", "250 ~kitchen tiles", testProjects, "p1", "Kitchen refresh", false, "tiles"},
		{"token at end", "tiles 250 ~kitchen", testProjects, "p1", "Kitchen refresh", false, "tiles"},
		{"second token stays in note", "250 tiles ~kitchen ~goa", testProjects, "p1", "Kitchen refresh", false, "tiles ~goa"},
		{"second token stays even if first unresolved", "250 tiles ~garage ~kitchen", testProjects, "", "", true, "tiles ~kitchen"},
		{"with other tokens", "250 tiles #food ^today @upi +site ~kitchen", testProjects, "p1", "Kitchen refresh", false, "tiles"},
		{"60 characters is a token", "250 x ~" + long60, []ourparser.Project{{ID: "pl", Name: long60}}, "pl", long60, false, "x"},
		{"61 characters is not a token", "250 x ~" + long61, []ourparser.Project{{ID: "pl", Name: long61}}, "", "", false, "x ~" + long61},
		{"tamil full name", "250 ~சமையலறை_புதுப்பிப்பு", testProjects, "p6", "சமையலறை புதுப்பிப்பு", false, ""},
		{"tamil leading word", "250 ~சமையலறை", testProjects, "p6", "சமையலறை புதுப்பிப்பு", false, ""},
		{"duplicates after folding are ambiguous", "250 tiles ~kitchen", []ourparser.Project{{ID: "a", Name: "Kitchen"}, {ID: "b", Name: "KITCHEN"}}, "", "", true, "tiles"},
		{"spaces collapsed in project name", "250 tiles ~goa-trip", []ourparser.Project{{ID: "a", Name: "Goa   trip"}}, "a", "Goa   trip", false, "tiles"},
		{"apostrophe name by leading word", "250 gift ~mom", testProjects, "p7", "Mom's birthday", false, "gift"},
		{"apostrophe name by full key", "250 gift ~mom-s-birthday", testProjects, "p7", "Mom's birthday", false, "gift"},
		{"apostrophe name, joined word is no match", "250 gift ~moms", testProjects, "", "", true, "gift"},
		{"dash name exact", "250 x ~phase-2", testProjects, "p8", "Phase-2", false, "x"},
		{"dash name by leading word", "250 x ~phase", testProjects, "p8", "Phase-2", false, "x"},
		{"dash and space names normalise to one key", "250 x ~phase-2", []ourparser.Project{{ID: "a", Name: "Phase-2"}, {ID: "b", Name: "Phase 2"}}, "", "", true, "x"},
		{"digits allowed after the first letter", "250 ~q4-budget", []ourparser.Project{{ID: "q", Name: "Q4 budget"}}, "q", "Q4 budget", false, ""},
	}
	for _, tc := range tests {
		tc := tc
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			prop := parseWithProjects(t, tc.text, tc.projects)
			if prop.ProjectID != tc.wantID || prop.ProjectName != tc.wantName {
				t.Errorf("project = (%q, %q), want (%q, %q)", prop.ProjectID, prop.ProjectName, tc.wantID, tc.wantName)
			}
			if got := hasAttention(prop, ourparser.FieldProject); got != tc.wantAttn {
				t.Errorf("FieldProject attention = %v, want %v (attention %v)", got, tc.wantAttn, prop.Attention)
			}
			if prop.Note != tc.wantNote {
				t.Errorf("note = %q, want %q", prop.Note, tc.wantNote)
			}
			if prop.AmountMinor != 25000 {
				t.Errorf("amount = %d, want 25000", prop.AmountMinor)
			}
		})
	}
}

func TestProjectTokenAttentionOrder(t *testing.T) {
	t.Parallel()
	prop := parseWithProjects(t, "tiles ~garage", testProjects)
	want := []ourparser.Field{ourparser.FieldAmount, ourparser.FieldCategory, ourparser.FieldProject}
	if !reflect.DeepEqual(prop.Attention, want) {
		t.Errorf("Attention = %v, want %v", prop.Attention, want)
	}
}

func TestProjectTokenLeavesConfidenceAlone(t *testing.T) {
	t.Parallel()
	base := parseWithProjects(t, "250 tiles", testProjects)
	for _, text := range []string{"250 tiles ~kitchen", "250 tiles ~garage"} {
		got := parseWithProjects(t, text, testProjects)
		if got.ConfidencePct != base.ConfidencePct {
			t.Errorf("%q confidence = %d, want %d", text, got.ConfidencePct, base.ConfidencePct)
		}
	}
}

// TestProjectTokenGolden pins non-tokens to the Proposal that origin/main
// (before NS-066) produced for the same text. The expected values were captured
// by running the old parser first and hard-coded here. Projects are supplied
// so that a regression that treats these words as tokens would show.
func TestProjectTokenGolden(t *testing.T) {
	t.Parallel()
	const day = "2026-12-04"
	catAttn := []ourparser.Field{"category"}
	tests := []struct {
		text string
		want ourparser.Proposal
	}{
		{"250 tiles ~250", ourparser.Proposal{AmountMinor: 25000, OccurredOn: day, Note: "tiles ~250", Direction: "out", ConfidencePct: 60, Attention: catAttn}},
		{"250 tiles ~", ourparser.Proposal{AmountMinor: 25000, OccurredOn: day, Note: "tiles ~", Direction: "out", ConfidencePct: 60, Attention: catAttn}},
		{"250 tiles ~-x", ourparser.Proposal{AmountMinor: 25000, OccurredOn: day, Note: "tiles ~-x", Direction: "out", ConfidencePct: 60, Attention: catAttn}},
		{"250 tiles ~kit.chen", ourparser.Proposal{AmountMinor: 25000, OccurredOn: day, Note: "tiles ~kit.chen", Direction: "out", ConfidencePct: 60, Attention: catAttn}},
		{"250 ~kit,chen food", ourparser.Proposal{AmountMinor: 25000, CategoryID: "c1", CategoryName: "Food & Dining", OccurredOn: day, Note: "~kit,chen food", Direction: "out", ConfidencePct: 90}},
		{"~250 300 tiles", ourparser.Proposal{AmountMinor: 25000, OccurredOn: day, Note: "300 tiles", Direction: "out", ConfidencePct: 60, Attention: []ourparser.Field{"amount", "category"}}},
		{"food 120 ~ #food ^today +site", ourparser.Proposal{AmountMinor: 12000, CategoryID: "c1", CategoryName: "Food & Dining", OccurredOn: day, Note: "food ~", Tags: []string{"site"}, Direction: "out", ConfidencePct: 100}},
		{"tiles ~-x 250", ourparser.Proposal{AmountMinor: 25000, OccurredOn: day, Note: "tiles ~-x", Direction: "out", ConfidencePct: 60, Attention: catAttn}},
		{"250 ~kit.chen @upi", ourparser.Proposal{AmountMinor: 25000, PaymentMethod: "upi", OccurredOn: day, Note: "~kit.chen", Direction: "out", ConfidencePct: 60, Attention: catAttn}},
	}
	for _, tc := range tests {
		tc := tc
		t.Run(tc.text, func(t *testing.T) {
			t.Parallel()
			got := parseWithProjects(t, tc.text, testProjects)
			if !reflect.DeepEqual(got, tc.want) {
				t.Errorf("Parse(%q)\n got  %#v\n want %#v", tc.text, got, tc.want)
			}
		})
	}
}
