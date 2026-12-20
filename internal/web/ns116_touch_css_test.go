package web

import (
	"io/fs"
	"regexp"
	"strings"
	"testing"
)

func TestNS116TouchTabletCSS(t *testing.T) {
	raw, err := fs.ReadFile(Static, "static/app.css")
	if err != nil {
		t.Fatal(err)
	}
	css := string(raw)

	media := "@media (pointer: coarse) and (min-width: 480px) and (max-width: 1024px)"
	if got := strings.Count(css, media); got != 1 {
		t.Fatalf("app.css count of %q = %d, want 1", media, got)
	}

	mediaStart := strings.Index(css, media)
	blockStart := strings.Index(css[mediaStart:], "{")
	if blockStart < 0 {
		t.Fatal("touch tablet media query opening brace not found")
	}
	blockStart += mediaStart
	blockEnd := cssBlockEnd(css, blockStart)
	if blockEnd < 0 {
		t.Fatal("touch tablet media query block is unclosed")
	}
	block := css[mediaStart:blockEnd]

	if strings.Contains(block, "!important") {
		t.Error("touch tablet media query block must not use !important")
	}

	wantRule := regexp.MustCompile(`(?s)\.card-row-actions\s+\.btn-compact\s*\{[^}]*min-height:\s*44px;`)
	if !wantRule.MatchString(block) {
		t.Errorf("touch tablet media query block must set .card-row-actions .btn-compact min-height: 44px; got:\n%s", block)
	}

	baseRule := ".card-row-actions .btn-compact {"
	baseIdx := strings.Index(css, baseRule)
	if baseIdx < 0 {
		t.Fatalf("app.css missing base rule %q", baseRule)
	}
	if mediaStart <= baseIdx {
		t.Error("touch tablet media query must appear after the base .card-row-actions .btn-compact rule")
	}

	calcMarker := "/* Calculator button and dialog (NS-115) */"
	calcIdx := strings.Index(css, calcMarker)
	if calcIdx < 0 {
		t.Fatalf("app.css missing calculator section marker %q", calcMarker)
	}
	if mediaStart >= calcIdx {
		t.Error("touch tablet media query must appear before the NS-115 calculator section marker")
	}

	phoneMedia := "@media (max-width: 479.98px)"
	phoneIdx := strings.LastIndex(css[:calcIdx], phoneMedia)
	if phoneIdx < 0 {
		t.Fatalf("app.css missing phone card media query %q before NS-115 marker", phoneMedia)
	}
	phoneBrace := strings.Index(css[phoneIdx:], "{")
	if phoneBrace < 0 {
		t.Fatal("phone card media query opening brace not found")
	}
	phoneEnd := cssBlockEnd(css, phoneIdx+phoneBrace)
	if phoneEnd < 0 {
		t.Fatal("phone card media query block is unclosed")
	}
	if mediaStart < phoneEnd {
		t.Error("touch tablet media query must appear after the @media (max-width: 479.98px) card blocks")
	}
}

func cssBlockEnd(css string, openBrace int) int {
	depth := 0
	for i := openBrace; i < len(css); i++ {
		switch css[i] {
		case '{':
			depth++
		case '}':
			depth--
			if depth == 0 {
				return i + 1
			}
		}
	}
	return -1
}
