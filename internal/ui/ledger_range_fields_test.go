package ui_test

import (
	"net/http"
	"strings"
	"testing"
)

// TestLedgerRangeFieldsByteIdentical verifies that parameterising the shared
// ledger_range_fields partial left the Ledger's rendered range-fields HTML
// byte-identical to its pre-NS-098 output (both valid and error states).
func TestLedgerRangeFieldsByteIdentical(t *testing.T) {
	e := ledgerAt(t, "2026-12-10 10:00")

	extract := func(t testing.TB, body string) string {
		t.Helper()
		const startMarker = `<div id="ledger-range-fields" class="range-fields">`
		const endMarker = "\n      <div class=\"quick-picks\""
		i := strings.Index(body, startMarker)
		if i < 0 {
			t.Fatalf("missing %s in ledger body", startMarker)
		}
		j := strings.Index(body[i:], endMarker)
		if j < 0 {
			t.Fatalf("missing end marker %q after ledger-range-fields", endMarker)
		}
		return strings.TrimSuffix(body[i:i+j], "\n")
	}

	const wantValid = `<div id="ledger-range-fields" class="range-fields">
  <div class="range-inputs">
    <div class="filter-field">
      <label for="filter-from">From</label>
      <input
        id="filter-from"
        name="from"
        type="date"
        value="2026-12-01"
        required>
    </div>
    <div class="filter-field">
      <label for="filter-to">To</label>
      <input
        id="filter-to"
        name="to"
        type="date"
        value="2026-12-31"
        required>
    </div>
  </div>
  <div class="range-buttons">
    <button type="submit">Filter</button>
    <a href="/ledger" role="button" class="secondary outline">Reset</a>
  </div>
  
</div>`

	e.call("en", http.MethodGet, "/ledger?from=2026-12-01&to=2026-12-31", nil, false, http.StatusOK, func(t testing.TB, _ *http.Response, body string) {
		got := extract(t, body)
		if got != wantValid {
			t.Errorf("valid ledger-range-fields HTML mismatch:\ngot:\n%q\nwant:\n%q", got, wantValid)
		}
	})

	const wantErr = `<div id="ledger-range-fields" class="range-fields">
  <div class="range-inputs">
    <div class="filter-field">
      <label for="filter-from">From</label>
      <input
        id="filter-from"
        name="from"
        type="date"
        value="2026-12-10"
        required
        aria-describedby="ledger-range-error"
        aria-invalid="true"
        class="needs-attention">
    </div>
    <div class="filter-field">
      <label for="filter-to">To</label>
      <input
        id="filter-to"
        name="to"
        type="date"
        value="2026-12-01"
        required
        aria-describedby="ledger-range-error"
        aria-invalid="true"
        class="needs-attention">
    </div>
  </div>
  <div class="range-buttons">
    <button type="submit">Filter</button>
    <a href="/ledger" role="button" class="secondary outline">Reset</a>
  </div>
  
  <small id="ledger-range-error" class="field-error range-error" role="alert">The From date must not be after the To date.</small>
  
</div>`

	e.call("en", http.MethodGet, "/ledger?f=1&from=2026-12-10&to=2026-12-01", nil, false, http.StatusUnprocessableEntity, func(t testing.TB, _ *http.Response, body string) {
		got := extract(t, body)
		if got != wantErr {
			t.Errorf("error ledger-range-fields HTML mismatch:\ngot:\n%q\nwant:\n%q", got, wantErr)
		}
	})
}
