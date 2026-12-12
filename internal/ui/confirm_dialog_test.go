package ui_test

import (
	"net/http"
	"testing"
)

// The layout carries one static confirmation dialog (OOR-036). Its only
// translated string is the existing form.cancel.
func TestLayoutRendersConfirmDialog(t *testing.T) {
	e := newTagEnv(t)
	for _, lang := range []string{"en", "ta"} {
		tr := e.tr(lang)
		cancel := esc(tr.T("form.cancel"))
		if lang == "ta" && cancel != "ரத்துசெய்" {
			t.Fatalf("unexpected Tamil form.cancel: %q", cancel)
		}
		e.call(lang, http.MethodGet, "/tags", nil, false, http.StatusOK, func(t testing.TB, _ *http.Response, body string) {
			mustContain(t, body,
				`<dialog id="confirm-dialog" class="confirm-dialog" aria-labelledby="confirm-dialog-message">`,
				`<p id="confirm-dialog-message"></p>`,
				`<button type="button" class="secondary outline" data-confirm-cancel>`+cancel+`</button>`,
				`<button type="button" data-confirm-ok></button>`,
			)
		})
	}
}
