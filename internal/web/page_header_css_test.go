package web

import (
	"io/fs"
	"regexp"
	"testing"
)

// The page header is a column under 640 px. The base .page-desc rule has flex-basis 20rem, which
// would become a 20rem height in a column, so the phone block must reset it.
func TestPageHeaderPhoneRuleResetsDescFlex(t *testing.T) {
	raw, err := fs.ReadFile(Static, "static/app.css")
	if err != nil {
		t.Fatal(err)
	}
	re := regexp.MustCompile(`(?s)@media \(max-width: 640px\) \{\s*\.page-header \{\s*flex-direction: column;.*?\.page-desc \{\s*flex: 0 1 auto;\s*\}`)
	if !re.Match(raw) {
		t.Error("app.css lacks `.page-desc { flex: 0 1 auto; }` inside the 640px block that makes .page-header a column")
	}
}
