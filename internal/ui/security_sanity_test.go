package ui_test

import (
	"archive/zip"
	"bytes"
	"io"
	"net/http"
	"net/url"
	"sort"
	"strings"
	"testing"
)

// secZipFiles unzips a backup and returns name -> content.
func secZipFiles(t testing.TB, raw []byte) map[string]string {
	t.Helper()
	zr, err := zip.NewReader(bytes.NewReader(raw), int64(len(raw)))
	if err != nil {
		t.Fatalf("open zip: %v", err)
	}
	out := map[string]string{}
	for _, f := range zr.File {
		rc, err := f.Open()
		if err != nil {
			t.Fatalf("open %s: %v", f.Name, err)
		}
		b, err := io.ReadAll(rc)
		rc.Close()
		if err != nil {
			t.Fatalf("read %s: %v", f.Name, err)
		}
		out[f.Name] = string(b)
	}
	return out
}

// secAllText is every file of a zip joined, with names, for marker scans.
func secAllText(files map[string]string) string {
	names := make([]string, 0, len(files))
	for n := range files {
		names = append(names, n)
	}
	sort.Strings(names)
	var sb strings.Builder
	for _, n := range names {
		sb.WriteString("\n=== " + n + " ===\n")
		sb.WriteString(files[n])
	}
	return sb.String()
}

// secUserPages returns the pages every cross-account scan uses for a user, as
// path -> body. Months are every month the given account has data in.
func (e *secEnv) userPages(who, acc string) map[string]string {
	e.t.Helper()
	months, err := e.led.Months(e.t.Context(), acc)
	e.must(err, "months")
	paths := []string{
		"/", "/ledger", "/summary", "/trash", "/tags", "/projects", "/categories",
		"/bills", "/settings", "/data", "/export.csv", "/add",
	}
	for _, m := range months {
		paths = append(paths, "/ledger?month="+m, "/summary?month="+m)
	}
	out := map[string]string{}
	for _, p := range paths {
		r := e.do(who, http.MethodGet, p, nil, nil)
		if r.status != http.StatusOK {
			e.t.Fatalf("%s GET %s = %d", who, p, r.status)
		}
		out[p] = r.body
	}
	z := e.do(who, http.MethodGet, "/settings/backup.zip", nil, nil)
	if z.status != http.StatusOK {
		e.t.Fatalf("%s backup.zip = %d", who, z.status)
	}
	out["/settings/backup.zip"] = secAllText(secZipFiles(e.t, z.raw))
	return out
}

func joinPages(m map[string]string) string {
	var sb strings.Builder
	for k, v := range m {
		sb.WriteString("\n#### " + k + "\n" + v)
	}
	return sb.String()
}

// D1: the fixture itself. A's pages show every marker, B's show none, and B's
// own markers are present on B's pages.
func TestSecurityFixtureSanity(t *testing.T) {
	e := newSecEnv(t)

	pagesA := joinPages(e.userPages("A", e.accA))
	wantA := []string{
		secCatBudgeted, secCatArchived, secTag1, secTag2, secProject, secProjClosed, secBill,
		secFilter, secNote, secNoteNov, secNoteTrash, secReceipt,
		"ZZSEC-A-bill-note", "ZZSEC-A-Plain",
		"7,654.32", "7654.32", "4,321.09", "4321.09", "1,111.11", "1111.11",
		"8,765.43", "876543", "54,321.98", "5432198", "3,210.98", "3210.98",
	}
	for _, m := range wantA {
		if !strings.Contains(pagesA, m) {
			t.Errorf("A's pages lack marker %q", m)
		}
	}
	// Every marker is on A's pages, so a leak to B could be seen.
	for _, m := range secAMarkers {
		if !strings.Contains(pagesA, m) {
			t.Errorf("secAMarkers entry %q never appears on A's pages", m)
		}
	}

	pagesB := joinPages(e.userPages("B", e.accB))
	if l := secLeaks(pagesB); len(l) > 0 {
		t.Errorf("B's pages show A markers %v", l)
	}
	for _, m := range secBMarkers {
		if !strings.Contains(pagesB, m) {
			t.Errorf("B's pages lack B marker %q", m)
		}
	}
	for _, id := range e.aIDs() {
		if strings.Contains(pagesB, id) {
			t.Errorf("B's pages show A's id %q", id)
		}
	}

	// The Dashboard and Summary carry the new v1.9.0 blocks for A.
	dashA := e.do("A", http.MethodGet, "/", nil, nil).body
	for _, m := range []string{secCatBudgeted, secProject} {
		if !strings.Contains(dashA, m) {
			t.Errorf("A's dashboard lacks %q (Near or over budget / Open projects)", m)
		}
	}
	sumA := e.do("A", http.MethodGet, "/summary?month=2026-12", nil, nil).body
	for _, m := range []string{secCatBudgeted, secProject, secTag1} {
		if !strings.Contains(sumA, m) {
			t.Errorf("A's December summary lacks %q (budget lines / By project / tags)", m)
		}
	}
	_ = url.Values{}
}
