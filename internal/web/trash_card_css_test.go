package web

import (
	"io/fs"
	"regexp"
	"strings"
	"testing"
)

func TestTrashCardCSSRules(t *testing.T) {
	raw, err := fs.ReadFile(Static, "static/app.css")
	if err != nil {
		t.Fatal(err)
	}
	css := string(raw)

	// Shared four-row card rules: head, meta, actions, right-alignment at >= 480px.
	for _, want := range []struct {
		name string
		re   *regexp.Regexp
	}{
		{
			"card-row-head",
			regexp.MustCompile(`(?s)\.card-row-head\s*\{[^}]*display:\s*flex;[^}]*justify-content:\s*space-between;[^}]*align-items:\s*baseline;`),
		},
		{
			"card-row-meta",
			regexp.MustCompile(`(?s)\.card-row-meta\s*\{[^}]*overflow-wrap:\s*anywhere;`),
		},
		{
			"card-row-actions",
			regexp.MustCompile(`(?s)\.card-row-actions\s*\{[^}]*display:\s*flex;[^}]*justify-content:\s*space-between;[^}]*gap:\s*[^;]+;`),
		},
		{
			"card-row-actions last-child right-align",
			regexp.MustCompile(`(?s)\.card-row-actions > :last-child\s*\{[^}]*margin-inline-start:\s*auto;`),
		},
		{
			"phone 44px full-width rule",
			regexp.MustCompile(`(?s)@media \(max-width:\s*479\.98px\)\s*\{.*?\.card-row-actions form,\s*\.card-row-actions > \.btn-compact,\s*\.card-row-actions-group\s*\{[^}]*flex:\s*1 1 0;[^}]*\}\s*\.card-row-actions \.btn-compact\s*\{[^}]*width:\s*100%;[^}]*min-height:\s*44px;`),
		},
	} {
		if !want.re.MatchString(css) {
			t.Errorf("app.css missing expected rule for %s", want.name)
		}
	}

	if strings.Contains(css, ".trash-row-") {
		t.Errorf("app.css must remove legacy .trash-row-* rules after moving Trash onto shared .card-row-* classes")
	}

	// Dashboard, Bill history and Project detail row selectors must remain unedited.
	exactShared := []string{
		`.expense-row-top,
.expense-row-bottom {
  display: flex;
  justify-content: space-between;
  align-items: baseline;
  gap: 0.75rem;
}`,
		`.expense-row-top {
  margin-bottom: 0.25rem;
}`,
		`.expense-actions {
  display: inline-flex;
  flex-wrap: wrap;
  gap: 0.5rem;
  flex-shrink: 0;
  align-items: center;
}`,
		`.expense-actions form {
  margin: 0;
}`,
		`.expense-row-bottom {
  flex-wrap: wrap;
}`,
	}
	for _, block := range exactShared {
		if !strings.Contains(css, block) {
			t.Errorf("shared CSS rule altered or missing:\n%s", block)
		}
	}
	if got := strings.Count(css, ".expense-row-top"); got != 2 {
		t.Errorf(".expense-row-top occurrences = %d, want 2", got)
	}
	if got := strings.Count(css, ".expense-row-bottom"); got != 2 {
		t.Errorf(".expense-row-bottom occurrences = %d, want 2", got)
	}
	if got := strings.Count(css, ".expense-actions"); got != 2 {
		t.Errorf(".expense-actions occurrences = %d, want 2", got)
	}
}
