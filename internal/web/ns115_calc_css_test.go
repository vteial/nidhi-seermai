package web

import (
	"io/fs"
	"regexp"
	"strings"
	"testing"
)

func TestNS115CalcCSS(t *testing.T) {
	raw, err := fs.ReadFile(Static, "static/app.css")
	if err != nil {
		t.Fatal(err)
	}
	css := string(raw)

	marker := "/* Calculator button and dialog (NS-115) */"
	start := strings.Index(css, marker)
	if start < 0 {
		t.Fatalf("app.css missing calculator section marker %q", marker)
	}
	section := css[start:]

	if strings.Contains(section, "!important") {
		t.Error("calculator CSS rules must not use !important")
	}

	baseHidden := regexp.MustCompile(`(?s)(?:^|\n)\.calc-open\s*\{[^}]*display:\s*none;`)
	if !baseHidden.MatchString(section) {
		t.Error(".calc-open must be hidden (display: none) by default")
	}

	jsShown := regexp.MustCompile(`(?s)html\.js\s+\.calc-open\s*\{[^}]*display:\s*inline-flex;`)
	if !jsShown.MatchString(section) {
		t.Error(".calc-open must be shown (display: inline-flex) only under html.js .calc-open")
	}

	// Ensure no bare .calc-open rule overrides display to something visible outside html.js.
	for _, m := range regexp.MustCompile(`(?s)(?:^|\n)\.calc-open\s*\{([^}]*)\}`).FindAllStringSubmatch(section, -1) {
		if !strings.Contains(m[1], "display: none") {
			t.Errorf("bare .calc-open rule without display: none found: %q", m[1])
		}
	}

	sheetMedia := "@media (max-width: 479.98px)"
	mediaStart := strings.Index(section, sheetMedia)
	if mediaStart < 0 {
		t.Fatalf("calculator CSS missing phone media query %q", sheetMedia)
	}
	blockStart := strings.Index(section[mediaStart:], "{")
	if blockStart < 0 {
		t.Fatal("phone media query block not found")
	}
	blockStart += mediaStart
	depth := 0
	blockEnd := -1
	for i := blockStart; i < len(section); i++ {
		switch section[i] {
		case '{':
			depth++
		case '}':
			depth--
			if depth == 0 {
				blockEnd = i + 1
				i = len(section)
			}
		}
	}
	if blockEnd < 0 {
		t.Fatal("phone media query block is unclosed")
	}
	phoneBlock := section[mediaStart:blockEnd]

	if !regexp.MustCompile(`(?s)\.calc-dialog-card\s*\{[^}]*width:\s*100%;`).MatchString(phoneBlock) {
		t.Error("phone media query must make .calc-dialog-card full-width (width: 100%)")
	}
	if !regexp.MustCompile(`(?s)dialog\.calc-dialog\s+button\s*\{[^}]*min-height:\s*44px;`).MatchString(phoneBlock) {
		t.Error("phone media query must set dialog.calc-dialog button min-height: 44px")
	}
	if !regexp.MustCompile(`(?s)html\.js\s+\.calc-open\s*\{[^}]*min-height:\s*44px;`).MatchString(phoneBlock) {
		t.Error("phone media query must set html.js .calc-open min-height: 44px")
	}
}
