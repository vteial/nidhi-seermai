package ledger_test

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"strings"
	"testing"

	"github.com/vteial/nidhi-seermai/internal/ledger"
)

func TestBackupCategoriesBudgetColumn(t *testing.T) {
	f := newFixture(t, csvFixedNow)
	setBudget(t, f, f.foodCatA, "6,000.50")
	setBudget(t, f, f.otherCatA, "1")
	// An archived category keeps its budget and the backup still exports it.
	archivedBudgeted := createCategoryForTest(t, f.app, f.accountA, "Old Travel", false)
	setBudget(t, f, archivedBudgeted, "250")
	if _, err := f.svc.ArchiveCategory(context.Background(), f.accountA, archivedBudgeted); err != nil {
		t.Fatalf("archive: %v", err)
	}
	// Another account's budget never appears.
	if _, err := f.svc.SetCategoryBudget(context.Background(), f.accountB, f.catB, "999"); err != nil {
		t.Fatalf("account B budget: %v", err)
	}

	res := runBackup(t, f, f.accountA)
	if ledger.BackupFormatVersion != 7 || res.manifest.FormatVersion != 7 {
		t.Errorf("format version = (%d, %d), want 7", ledger.BackupFormatVersion, res.manifest.FormatVersion)
	}
	rows := parseCSVFile(t, res.files["categories.csv"])
	wantHeader := []string{"id", "name", "archived", "created", "monthly_budget_minor"}
	if strings.Join(rows[0], ",") != strings.Join(wantHeader, ",") || strings.Join(ledger.BackupCategoriesHeader, ",") != strings.Join(wantHeader, ",") {
		t.Fatalf("header = %v, want %v (new column last)", rows[0], wantHeader)
	}
	want := map[string]string{
		"Food & Dining": "600050",
		"Other":         "100",
		"Old Travel":    "25000",
		"Archived Cat":  "", // never had a budget: empty cell, not 0
		"Transport":     "",
	}
	seen := map[string]bool{}
	for _, r := range rows[1:] {
		if len(r) != 5 {
			t.Fatalf("row %v has %d cells, want 5", r, len(r))
		}
		if r[1] == "Account B Food" {
			t.Errorf("other account's category leaked")
		}
		if w, ok := want[r[1]]; ok {
			seen[r[1]] = true
			if r[4] != w {
				t.Errorf("%q budget cell = %q, want %q", r[1], r[4], w)
			}
		}
		if r[4] == "0" {
			t.Errorf("%q has a 0 cell; none must be empty", r[1])
		}
	}
	for name := range want {
		if !seen[name] {
			t.Errorf("category %q missing from categories.csv", name)
		}
	}

	var checked bool
	for _, mf := range res.manifest.Files {
		if mf.Path != "categories.csv" {
			continue
		}
		sum := sha256.Sum256(res.files["categories.csv"])
		if mf.SHA256 != hex.EncodeToString(sum[:]) || mf.Bytes != int64(len(res.files["categories.csv"])) {
			t.Errorf("manifest entry for categories.csv = %+v, does not match the file", mf)
		}
		checked = true
	}
	if !checked {
		t.Errorf("categories.csv not listed in manifest")
	}
	if res.manifest.Counts.Categories != len(rows)-1 {
		t.Errorf("manifest categories = %d, rows = %d", res.manifest.Counts.Categories, len(rows)-1)
	}
	readme := string(res.files["README.txt"])
	if !strings.Contains(readme, "Manifest format version: 7") || !strings.Contains(readme, "monthly_budget_minor") {
		t.Errorf("README lacks format 7 and the budget column:\n%s", readme)
	}
}

func TestCSVImportNeverTouchesBudgets(t *testing.T) {
	f := newFixture(t, csvFixedNow)
	ctx := context.Background()
	setBudget(t, f, f.foodCatA, "6000")

	before, _ := f.svc.ListAllCategories(ctx, f.accountA)
	body := "date,amount,category,payment_method,note,monthly_budget_minor\n" +
		"2026-12-04,10,Food & Dining,,known,1\n" + // known category, tries to change its budget
		"2026-12-04,20,Other,,known other,5000\n" + // known category without a budget
		"2026-12-04,30,Brand New,,unknown,7000\n" // unknown category is a row error; none is created
	res, err := f.svc.ImportCSV(ctx, f.accountA, f.userA, strings.NewReader(body), false)
	if err != nil || res.Created != 2 || res.SkippedError != 1 {
		t.Fatalf("ImportCSV = %+v, %v; want 2 created, 1 error", res, err)
	}
	after, _ := f.svc.ListAllCategories(ctx, f.accountA)
	if len(after) != len(before) {
		t.Fatalf("categories = %d, want %d (import must not create categories)", len(after), len(before))
	}
	for i := range before {
		if before[i] != after[i] {
			t.Errorf("category changed by import: %+v -> %+v", before[i], after[i])
		}
	}
	if b := budgetOf(t, f, f.accountA, f.foodCatA); b != 600000 {
		t.Errorf("food budget = %d, want 600000", b)
	}
	if b := budgetOf(t, f, f.accountA, f.otherCatA); b != 0 {
		t.Errorf("other budget = %d, want 0", b)
	}
}

// A zip made before format 6 had no budget column; its categories.csv must still
// be a valid reading of the first four columns. The importer reads ledger CSVs
// only, so the check here is that the earlier columns keep their positions.
func TestBackupCategoriesEarlierColumnsDidNotMove(t *testing.T) {
	f := newFixture(t, csvFixedNow)
	res := runBackup(t, f, f.accountA)
	rows := parseCSVFile(t, res.files["categories.csv"])
	for i, name := range []string{"id", "name", "archived", "created"} {
		if rows[0][i] != name {
			t.Errorf("column %d = %q, want %q", i, rows[0][i], name)
		}
	}
}
