package ledger_test

import (
	"context"
	"strings"
	"testing"

	"github.com/vteial/nidhi-seermai/internal/ledger"
)

// aiFields reloads the stored record and returns its quick-add metadata.
func aiFields(t *testing.T, f fixture, id string) (string, float64) {
	t.Helper()
	rec, err := f.app.FindRecordById("ledger_entries", id)
	if err != nil {
		t.Fatalf("reload entry %s failed: %v", id, err)
	}
	return rec.GetString("ai_source_text"), rec.GetFloat("ai_confidence")
}

func aiInput(f fixture, text string, pct int) ledger.Input {
	return ledger.Input{
		Amount:          "250",
		CategoryID:      f.foodCatA,
		OccurredOn:      "2026-12-03",
		AISourceText:    text,
		AIConfidencePct: pct,
	}
}

func TestCreateStoresAIFields(t *testing.T) {
	f := newFixture(t, nil)
	ctx := context.Background()

	runes500 := strings.Repeat("அ", 500)
	runes501 := strings.Repeat("அ", 501)

	tests := []struct {
		name     string
		text     string
		pct      int
		wantText string
		wantConf float64
	}{
		{"text and 100 percent", "250 lunch #food", 100, "250 lunch #food", 1},
		{"confidence 0 is valid", "coffee", 0, "coffee", 0},
		{"confidence 70 becomes 0.7", "paid 1.2k rent", 70, "paid 1.2k rent", 0.7},
		{"text is trimmed", "  250 lunch  ", 50, "250 lunch", 0.5},
		{"exactly 500 runes is kept", runes500, 40, runes500, 0.4},
		{"501 runes ignores both", runes501, 90, "", 0},
		{"blank text ignores both", "   ", 90, "", 0},
		{"empty text ignores both", "", 90, "", 0},
		{"invalid UTF-8 ignores both", "250 \xff\xfe", 90, "", 0},
		{"confidence 101 ignored, text kept", "250 lunch", 101, "250 lunch", 0},
		{"confidence -1 ignored, text kept", "250 lunch", -1, "250 lunch", 0},
		{"confidence -5 ignored, text kept", "250 lunch", -5, "250 lunch", 0},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			e, err := f.svc.Create(ctx, f.accountA, f.userA, aiInput(f, tc.text, tc.pct))
			if err != nil {
				t.Fatalf("Create failed: %v", err)
			}
			gotText, gotConf := aiFields(t, f, e.ID)
			if gotText != tc.wantText {
				t.Errorf("ai_source_text = %q, want %q", gotText, tc.wantText)
			}
			if gotConf != tc.wantConf {
				t.Errorf("ai_confidence = %v, want %v", gotConf, tc.wantConf)
			}
			rec, _ := f.app.FindRecordById("ledger_entries", e.ID)
			if got := rec.GetString("source"); got != "manual" {
				t.Errorf("source = %q, want manual", got)
			}
		})
	}
}

func TestCreateWithoutAIFieldsLeavesThemEmpty(t *testing.T) {
	f := newFixture(t, nil)
	e, err := f.svc.Create(context.Background(), f.accountA, f.userA, ledger.Input{
		Amount:     "250",
		CategoryID: f.foodCatA,
		OccurredOn: "2026-12-03",
	})
	if err != nil {
		t.Fatalf("Create failed: %v", err)
	}
	text, conf := aiFields(t, f, e.ID)
	if text != "" || conf != 0 {
		t.Errorf("manual create stored ai fields: text=%q conf=%v", text, conf)
	}
}

func TestUpdateNeverTouchesAIFields(t *testing.T) {
	f := newFixture(t, nil)
	ctx := context.Background()

	e, err := f.svc.Create(ctx, f.accountA, f.userA, aiInput(f, "250 lunch", 80))
	if err != nil {
		t.Fatalf("Create failed: %v", err)
	}

	upd := aiInput(f, "something else entirely", 5)
	upd.Amount = "300"
	if _, err := f.svc.Update(ctx, f.accountA, e.ID, upd); err != nil {
		t.Fatalf("Update failed: %v", err)
	}

	text, conf := aiFields(t, f, e.ID)
	if text != "250 lunch" || conf != 0.8 {
		t.Errorf("Update changed ai fields: text=%q conf=%v", text, conf)
	}
}

func TestInvalidAIMetadataNeverBlocksSave(t *testing.T) {
	f := newFixture(t, nil)
	in := aiInput(f, strings.Repeat("x", 600), 999)
	if _, err := f.svc.Create(context.Background(), f.accountA, f.userA, in); err != nil {
		t.Fatalf("Create with junk ai metadata failed: %v", err)
	}
}
