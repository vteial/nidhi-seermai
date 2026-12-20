package web

import (
	"io/fs"
	"strings"
	"testing"
)

func TestNS117CalcAnnounceJS(t *testing.T) {
	raw, err := fs.ReadFile(Static, "static/app.js")
	if err != nil {
		t.Fatal(err)
	}
	js := string(raw)

	marker := "// Calculator dialog (NS-115)"
	start := strings.Index(js, marker)
	if start < 0 {
		t.Fatalf("app.js missing calculator marker %q", marker)
	}
	rest := js[start:]
	endRel := strings.Index(rest, "\n})();")
	if endRel < 0 {
		t.Fatal("calculator IIFE closing })(); not found")
	}
	block := rest[:endRel+len("\n})();")]

	for _, want := range []string{"calc-announce", "textContent"} {
		if !strings.Contains(block, want) {
			t.Errorf("calculator IIFE missing %q", want)
		}
	}
	for _, forbidden := range []string{"innerHTML", "eval(", "new Function"} {
		if strings.Contains(block, forbidden) {
			t.Errorf("calculator IIFE must not contain %q", forbidden)
		}
	}
}
