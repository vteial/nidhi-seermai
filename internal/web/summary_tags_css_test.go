package web

import (
	"io/fs"
	"regexp"
	"testing"
)

// The Summary By tag and By project tables (.summary-tags) must wrap long names
// inside their cards on narrow viewports instead of overflowing the page, and
// .summary-trend must clip its visually-hidden accessible table inside the card.
func TestSummaryTagsWrapAndTrendClipRules(t *testing.T) {
	raw, err := fs.ReadFile(Static, "static/app.css")
	if err != nil {
		t.Fatal(err)
	}

	checks := []struct {
		name    string
		pattern string
	}{
		{
			name:    ".page flex children allow shrinking",
			pattern: `(?s)\.page > \*,\s*\.bills-body > \* \{\s*margin: 0;\s*min-width: 0;`,
		},
		{
			name:    ".summary-trend clips hidden accessible table",
			pattern: `(?s)\.summary-trend \{\s*position: relative;\s*overflow: hidden;\s*\}`,
		},
		{
			name:    ".summary-tags wraps tag names and first-column header",
			pattern: `(?s)\.summary-tags tbody th,\s*\.summary-tags thead th:first-child \{\s*min-width: 0;\s*overflow-wrap: anywhere;\s*\}`,
		},
		{
			name:    ".summary-tags keeps number cells compact on narrow viewports",
			pattern: `(?s)@media \(max-width: 640px\) \{.*?\.summary-tags \{\s*font-size: 0\.875rem;.*?\.summary-tags \.num \{\s*width: 1%;\s*\}`,
		},
	}

	for _, tc := range checks {
		re := regexp.MustCompile(tc.pattern)
		if !re.Match(raw) {
			t.Errorf("app.css check failed: %s", tc.name)
		}
	}
}
