package ledger

import "testing"

func TestSafeZipName(t *testing.T) {
	ok := []string{"manifest.json", "receipts/abc123/receipt_x.png", "a-b_c.d"}
	bad := []string{"", "/abs", "../x", "receipts/../x", "receipts/a/b/c", "a b", "a\\b", "receipts//x", "a..b", "./x", "naïve.txt", "x/", "x\x00y"}
	for _, n := range ok {
		if !safeZipName(n) {
			t.Errorf("safeZipName(%q) = false, want true", n)
		}
	}
	for _, n := range bad {
		if safeZipName(n) {
			t.Errorf("safeZipName(%q) = true, want false", n)
		}
	}
}
