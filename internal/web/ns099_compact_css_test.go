package web

import (
	"io/fs"
	"regexp"
	"strings"
	"testing"
)

func TestNS099CompactCSS(t *testing.T) {
	raw, err := fs.ReadFile(Static, "static/app.css")
	if err != nil {
		t.Fatal(err)
	}
	css := string(raw)

	desktopMedia := "@media (min-width: 1024px) and (hover: hover) and (pointer: fine)"
	if !strings.Contains(css, desktopMedia) {
		t.Fatalf("app.css missing desktop footer media query %q", desktopMedia)
	}
	if got := strings.Count(css, "min-height: 2.1rem"); got != 1 {
		t.Fatalf("app.css compact footer height count = %d, want 1", got)
	}

	mediaStart := strings.Index(css, desktopMedia)
	if mediaStart < 0 {
		t.Fatal("desktop footer media query not found")
	}
	blockStart := strings.Index(css[mediaStart:], "{")
	if blockStart < 0 {
		t.Fatal("desktop footer media query block not found")
	}
	blockStart += mediaStart
	depth := 0
	blockEnd := -1
	for i := blockStart; i < len(css); i++ {
		switch css[i] {
		case '{':
			depth++
		case '}':
			depth--
			if depth == 0 {
				blockEnd = i + 1
				i = len(css)
			}
		}
	}
	if blockEnd < 0 {
		t.Fatal("desktop footer media query block is unclosed")
	}
	desktopBlock := css[mediaStart:blockEnd]
	if !strings.Contains(desktopBlock, "min-height: 2.1rem") {
		t.Error("desktop footer media query does not contain compact height")
	}
	if strings.Contains(desktopBlock, ".app-sidebar nav li a") &&
		(regexp.MustCompile(`(?s)\.app-sidebar nav li a,\s*\.app-sidebar nav details\.nav-group > summary\s*\{[^}]*font-size\s*:`).MatchString(desktopBlock) ||
			regexp.MustCompile(`(?s)\.app-sidebar nav li a,\s*\.app-sidebar nav details\.nav-group > summary\s*\{[^}]*line-height\s*:`).MatchString(desktopBlock)) {
		t.Error("desktop nav link block must not override font-size or line-height")
	}
	if strings.Contains(css[:mediaStart], "min-height: 2.1rem") || strings.Contains(css[blockEnd:], "min-height: 2.1rem") {
		t.Error("compact footer height must appear only inside desktop footer media query")
	}
	baseNavLink := ".app-sidebar nav li a {"
	baseNavIndex := strings.Index(css, baseNavLink)
	if baseNavIndex < 0 {
		t.Fatalf("app.css missing base nav link rule %q", baseNavLink)
	}
	compactNavRule := "@media (min-width: 1024px) and (hover: hover) and (pointer: fine) {\n  .app-sidebar nav li a { padding-block: 0.15rem; }\n}"
	compactNavIndex := strings.Index(css, compactNavRule)
	if compactNavIndex < 0 {
		t.Fatalf("app.css missing compact nav link rule %q", compactNavRule)
	}
	if compactNavIndex <= baseNavIndex {
		t.Error("compact nav link padding rule must appear after the base nav link rule")
	}

	baseFooter := regexp.MustCompile(`(?s)\.sidebar-account > a,\s*\.account-signout button\s*\{[^}]*min-height:\s*2\.75rem;`)
	if !baseFooter.MatchString(css[:mediaStart]) {
		t.Error("base 2.75rem footer item rule is missing")
	}
	baseTheme := regexp.MustCompile(`(?s)\.sidebar-account \[data-theme-control\]\[role="group"\] > \.theme-choice,\s*\.sidebar-account \[data-theme-cycle\]\s*\{[^}]*min-height:\s*2\.75rem;`)
	if !baseTheme.MatchString(css[:mediaStart]) {
		t.Error("base 2.75rem theme control rule is missing")
	}
}
