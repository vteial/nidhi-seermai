package web

import (
	"io/fs"
	"regexp"
	"strings"
	"testing"
)

func TestLedgerCardCSSRules(t *testing.T) {
	raw, err := fs.ReadFile(Static, "static/app.css")
	if err != nil {
		t.Fatal(err)
	}
	css := string(raw)

	// Shared card rules defined once; no legacy .trash-row-* selectors.
	if strings.Contains(css, ".trash-row-") {
		t.Errorf("app.css must not retain .trash-row-* rules")
	}

	singleRuleCounts := []struct {
		selector string
		want     int
	}{
		{"\n.card-row-head {", 1},
		{"\n.card-row-meta {", 1},
		{"\n.card-row-labels,", 1},
		{"\n.card-row-labels .tag-chips,", 1},
		{"\n.card-row-actions {", 1},
		{"\n.card-row-actions > :last-child {", 1},
		{"\n.card-row-actions-group {", 1},
		{"\n.receipt-chip {", 1},
	}
	for _, c := range singleRuleCounts {
		if got := strings.Count(css, c.selector); got != c.want {
			t.Errorf("app.css %q count = %d, want %d", c.selector, got, c.want)
		}
	}

	for _, want := range []struct {
		name string
		re   *regexp.Regexp
	}{
		{
			"wide alignment: Delete left, group right, no-wrap buttons",
			regexp.MustCompile(`(?s)\.card-row-actions\s*\{[^}]*display:\s*flex;[^}]*justify-content:\s*space-between;[^}]*\}.*?\.card-row-actions > :last-child\s*\{[^}]*margin-inline-start:\s*auto;[^}]*\}.*?\.card-row-actions-group\s*\{[^}]*display:\s*inline-flex;[^}]*\}.*?@media \(min-width:\s*480px\)\s*\{[^}]*\.card-row-actions \.btn-compact\s*\{[^}]*white-space:\s*nowrap;`),
		},
		{
			"phone 44px min-height on all card action buttons",
			regexp.MustCompile(`(?s)@media \(max-width:\s*479\.98px\)\s*\{.*?\.card-row-actions \.btn-compact\s*\{[^}]*width:\s*100%;[^}]*min-height:\s*44px;`),
		},
		{
			"phone equal halves without Duplicate",
			regexp.MustCompile(`(?s)@media \(max-width:\s*479\.98px\)\s*\{.*?\.card-row-actions form,\s*\.card-row-actions > \.btn-compact,\s*\.card-row-actions-group\s*\{[^}]*flex:\s*1 1 0;[^}]*min-width:\s*0;[^}]*display:\s*flex;`),
		},
		{
			"phone Edit+Duplicate halves on first line and full-width Delete below",
			regexp.MustCompile(`(?s)@media \(max-width:\s*479\.98px\)\s*\{.*?\.card-row-actions:has\(\.card-row-actions-group > :nth-child\(2\)\)\s*\{[^}]*flex-wrap:\s*wrap;[^}]*\}.*?\.card-row-actions:has\(\.card-row-actions-group > :nth-child\(2\)\) > \.card-row-actions-group\s*\{[^}]*order:\s*-1;[^}]*flex:\s*1 1 100%;[^}]*\}.*?\.card-row-actions:has\(\.card-row-actions-group > :nth-child\(2\)\) > \.card-row-actions-group > \.btn-compact\s*\{[^}]*flex:\s*1 1 0;[^}]*\}.*?\.card-row-actions:has\(\.card-row-actions-group > :nth-child\(2\)\) > \.btn-compact\s*\{[^}]*flex:\s*1 1 100%;`),
		},
		{
			"receipt-chip pill styling",
			regexp.MustCompile(`(?s)\.receipt-chip\s*\{[^}]*display:\s*inline-flex;[^}]*border-radius:\s*999px;`),
		},
	} {
		if !want.re.MatchString(css) {
			t.Errorf("app.css missing expected rule for %s", want.name)
		}
	}
}
