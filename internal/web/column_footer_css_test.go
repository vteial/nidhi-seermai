package web

import (
	"io/fs"
	"regexp"
	"strings"
	"testing"
)

func TestColumnFooterCSSRules(t *testing.T) {
	raw, err := fs.ReadFile(Static, "static/app.css")
	if err != nil {
		t.Fatal(err)
	}
	css := string(raw)

	// Outside icon-only mode, [data-theme-cycle] is hidden by default.
	defaultCycle := regexp.MustCompile(`(?s)\.sidebar-account\s+\[data-theme-cycle\]\s*\{[^}]*\bdisplay:\s*none\b`)
	if !defaultCycle.MatchString(css) {
		t.Error("app.css must hide .sidebar-account [data-theme-cycle] by default")
	}

	// Path 1: html[data-nav="icon"] inside @media (min-width: 768px).
	iconNavHideRow := regexp.MustCompile(`(?s)@media\s*\(min-width:\s*768px\)\s*\{.*?html\[data-nav="icon"\]\s+\.app-sidebar\s+\[data-theme-control\]\s*\{\s*display:\s*none;\s*\}`)
	if !iconNavHideRow.MatchString(css) {
		t.Error("app.css must hide [data-theme-control] in html[data-nav=\"icon\"] path")
	}
	iconNavShowCycle := regexp.MustCompile(`(?s)@media\s*\(min-width:\s*768px\)\s*\{.*?html\[data-nav="icon"\]\s+\.app-sidebar\s+\[data-theme-cycle\]\s*\{\s*display:\s*inline-flex;\s*\}`)
	if !iconNavShowCycle.MatchString(css) {
		t.Error("app.css must show [data-theme-cycle] in html[data-nav=\"icon\"] path")
	}

	// Path 2: html:not([data-nav]) inside @media (min-width: 768px) and (max-width: 1023.98px).
	autoNavBlock := regexp.MustCompile(`(?s)@media\s*\(min-width:\s*768px\)\s*and\s*\(max-width:\s*1023\.98px\)\s*\{.*?\n\}`)
	m := autoNavBlock.FindString(css)
	if m == "" {
		t.Fatal("app.css missing @media (min-width: 768px) and (max-width: 1023.98px) block")
	}
	if !regexp.MustCompile(`html:not\(\[data-nav\]\)\s+\.app-sidebar\s+\[data-theme-control\]\s*\{\s*display:\s*none;\s*\}`).MatchString(m) {
		t.Error("app.css must hide [data-theme-control] in html:not([data-nav]) 768-1023.98px path")
	}
	if !regexp.MustCompile(`html:not\(\[data-nav\]\)\s+\.app-sidebar\s+\[data-theme-cycle\]\s*\{\s*display:\s*inline-flex;\s*\}`).MatchString(m) {
		t.Error("app.css must show [data-theme-cycle] in html:not([data-nav]) 768-1023.98px path")
	}

	// No-JS rule hides both theme controls and appears after the media queries so it wins at 768-1023.98px.
	noJSRe := regexp.MustCompile(`(?s)html:not\(\.js\)\s+\.app-sidebar\s+\[data-theme-control\],\s*html:not\(\.js\)\s+\.app-sidebar\s+\[data-theme-cycle\]\s*\{\s*display:\s*none;\s*\}`)
	loc := noJSRe.FindStringIndex(css)
	if loc == nil {
		t.Fatal("app.css must hide both [data-theme-control] and [data-theme-cycle] under html:not(.js)")
	}
	autoLoc := autoNavBlock.FindStringIndex(css)
	if autoLoc != nil && loc[0] < autoLoc[1] {
		t.Error("html:not(.js) theme-hide rule must come after the 768-1023.98px icon-only media block")
	}

	// Removed account panel selectors should not remain in app.css.
	for _, old := range []string{"account-panel", "account-close", "account-links", "account-theme", "avatar-button", "noscript-account", "data-account-open"} {
		if strings.Contains(css, old) {
			t.Errorf("app.css still contains removed selector %q", old)
		}
	}
}
