package web

import (
	"io/fs"
	"regexp"
	"strings"
	"testing"
)

func TestBillsCardCSSRules(t *testing.T) {
	raw, err := fs.ReadFile(Static, "static/app.css")
	if err != nil {
		t.Fatal(err)
	}
	css := string(raw)

	for _, want := range []struct {
		name string
		re   *regexp.Regexp
	}{
		{
			"row 4 single Delete stays at left end",
			regexp.MustCompile(`(?s)\.bill-row-main-actions > :only-child\s*\{[^}]*margin-inline-start:\s*0;`),
		},
		{
			"row 5 wraps and left-aligns",
			regexp.MustCompile(`(?s)\.bill-row-secondary-actions\s*\{[^}]*justify-content:\s*flex-start;[^}]*flex-wrap:\s*wrap;`),
		},
		{
			"row 5 resets last-child margin-inline-start",
			regexp.MustCompile(`(?s)\.bill-row-secondary-actions > :last-child\s*\{[^}]*margin-inline-start:\s*0;`),
		},
		{
			"row 5 phone rules do not stretch buttons across full width",
			regexp.MustCompile(`(?s)@media \(max-width:\s*479\.98px\)\s*\{[^}]*\.bill-row-secondary-actions form,\s*\.bill-row-secondary-actions > \.btn-compact\s*\{[^}]*flex:\s*0 0 auto;`),
		},
		{
			"row 5 phone 44px min-height",
			regexp.MustCompile(`(?s)@media \(max-width:\s*479\.98px\)\s*\{.*?\.bill-row-secondary-actions \.btn-compact\s*\{[^}]*width:\s*auto;[^}]*height:\s*auto;[^}]*min-height:\s*44px;`),
		},
	} {
		if !want.re.MatchString(css) {
			t.Errorf("app.css missing expected rule for %s", want.name)
		}
	}

	// Legacy bill-row classes must remain because Dashboard Due soon and Bill detail still use them.
	for _, kept := range []string{
		".bill-row-top,",
		".bill-row-bottom {",
		".bill-title {",
		".bill-name {",
		".bill-badge {",
		".bill-meta {",
		".bill-actions {",
		".bill-actions form {",
	} {
		if !strings.Contains(css, kept) {
			t.Errorf("app.css must retain %q for Dashboard and Bill detail", kept)
		}
	}
}
