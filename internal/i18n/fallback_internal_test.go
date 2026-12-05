package i18n

import (
	"bytes"
	"log/slog"
	"testing"
)

// A key that is in en but not in ta (a string whose register row is not yet
// approved) shows English without a warning.
func TestFallsBackToEnglishWhenTamilKeyAbsent(t *testing.T) {
	var logBuf bytes.Buffer
	b := &Bundle{
		messages: map[string]map[string]string{
			"en": {"only.en": "English text"},
			"ta": {},
		},
		logger: slog.New(slog.NewJSONHandler(&logBuf, nil)),
	}
	if got := b.Translator("ta").T("only.en"); got != "English text" {
		t.Errorf("got %q, want English fallback", got)
	}
	if logBuf.Len() != 0 {
		t.Errorf("expected no warning on en fallback, got %q", logBuf.String())
	}
}
