package web

import (
	"io/fs"
	"regexp"
	"testing"
)

// The Ledger filter form uses display: contents inside .ledger-bar (a 2-column
// grid), so .ledger-bar .draft-bar must span the full grid width and omit the
// default bottom margin to avoid doubling the grid gap.
func TestLedgerDraftBarGridRule(t *testing.T) {
	raw, err := fs.ReadFile(Static, "static/app.css")
	if err != nil {
		t.Fatal(err)
	}
	re := regexp.MustCompile(`(?s)\.ledger-bar \.draft-bar \{\s*grid-column:\s*1 / -1;\s*margin-bottom:\s*0;\s*\}`)
	if !re.Match(raw) {
		t.Error("app.css lacks `.ledger-bar .draft-bar { grid-column: 1 / -1; margin-bottom: 0; }`")
	}
}
