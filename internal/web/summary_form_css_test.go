package web

import (
	"io/fs"
	"regexp"
	"strings"
	"testing"
)

func TestSummaryFormCSSRules(t *testing.T) {
	raw, err := fs.ReadFile(Static, "static/app.css")
	if err != nil {
		t.Fatal(err)
	}
	css := string(raw)

	// Legacy chip/disclosure/period-header rules removed (SF-5).
	for _, legacy := range []string{
		".summary-presets",
		".summary-custom",
		".summary-range-bar",
		".summary-range-form",
		"\n.summary-period {",
	} {
		if strings.Contains(css, legacy) {
			t.Errorf("app.css must not retain legacy selector %q", legacy)
		}
	}

	// Shared range-fields rules defined once.
	for _, c := range []struct {
		selector string
		want     int
	}{
		{"\n.range-fields {", 1},
		{"\n.range-inputs {", 1},
		{"\n.range-buttons {", 1},
		{"\n.summary-form-card {", 1},
		{"\n.summary-form-row3 {", 1},
		{"\n.summary-applied {", 1},
	} {
		if got := strings.Count(css, c.selector); got != c.want {
			t.Errorf("app.css %q count = %d, want %d", c.selector, got, c.want)
		}
	}

	for _, want := range []struct {
		name string
		re   *regexp.Regexp
	}{
		{
			"row 3 flex layout with stepper left and dropdown right",
			regexp.MustCompile(`(?s)\.summary-form-row3\s*\{[^}]*display:\s*flex;[^}]*flex-wrap:\s*wrap;[^}]*justify-content:\s*space-between;`),
		},
		{
			"stepper greyed inactive rule",
			regexp.MustCompile(`(?s)\.month-stepper-inactive \.stepper-current\s*\{[^}]*color:\s*var\(--pico-muted-color\);[^}]*opacity:\s*0\.45;`),
		},
		{
			"dropdown hidden without JS",
			regexp.MustCompile(`(?s)html:not\(\.js\)\s+\.summary-period-control\s*\{\s*display:\s*none;\s*\}`),
		},
		{
			"applied filter divider above heading",
			regexp.MustCompile(`(?s)\.summary-applied\s*\{[^}]*border-top:\s*1px solid var\(--pico-muted-border-color\);`),
		},
		{
			"stepper buttons fixed equal height for active and disabled states",
			regexp.MustCompile(`(?s)\.month-stepper-controls \.stepper-btn\s*\{[^}]*display:\s*inline-flex;[^}]*height:\s*2\.25rem;[^}]*min-width:\s*2\.25rem;`),
		},
		{
			"phone 44px min-height on all Summary form controls",
			regexp.MustCompile(`(?s)@media \(max-width:\s*479\.98px\)\s*\{[^}]*\.summary-form-card input\[type="date"\],\s*\.summary-form-card \.range-buttons button,\s*\.summary-form-card \.range-buttons a\[role="button"\],\s*\.summary-form-card \.month-stepper-controls \.stepper-btn,\s*\.summary-form-card \.summary-period-select\s*\{[^}]*min-height:\s*44px;`),
		},
	} {
		if !want.re.MatchString(css) {
			t.Errorf("app.css missing expected rule for %s", want.name)
		}
	}
}
