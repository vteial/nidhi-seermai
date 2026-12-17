package ledger_test

import (
	"context"
	"reflect"
	"sort"
	"testing"

	"github.com/vteial/nidhi-seermai/internal/ledger"
)

func p64(v int64) *int64 { return &v }

// seedAmounts creates entries of known amounts for account A, one trashed
// entry and one entry of account B with an amount inside every range used below.
func seedAmounts(t *testing.T, f fixture) {
	t.Helper()
	ctx := context.Background()
	mk := func(acc, user, amount, cat, date, note string, tags []string) ledger.Entry {
		t.Helper()
		e, err := f.svc.Create(ctx, acc, user, ledger.Input{Amount: amount, CategoryID: cat, OccurredOn: date, Note: note, Tags: tags})
		if err != nil {
			t.Fatalf("create %s: %v", note, err)
		}
		return e
	}
	mk(f.accountA, f.userA, "99.99", f.foodCatA, "2026-12-01", "n-9999", nil)
	mk(f.accountA, f.userA, "100.00", f.foodCatA, "2026-12-02", "n-10000", []string{"Work"})
	mk(f.accountA, f.userA, "100.01", f.otherCatA, "2026-12-03", "n-10001", nil)
	mk(f.accountA, f.userA, "500", f.foodCatA, "2026-12-04", "n-500", nil)
	mk(f.accountA, f.userA, "1,250", f.otherCatA, "2026-12-05", "n-1250", []string{"Work"})
	mk(f.accountA, f.userA, "5000", f.foodCatA, "2026-12-06", "n-5000", nil)
	mk(f.accountA, f.userA, "5000.01", f.foodCatA, "2026-11-20", "n-500001", nil)
	trashed := mk(f.accountA, f.userA, "300", f.foodCatA, "2026-12-07", "n-trashed", nil)
	if _, err := f.svc.SoftDelete(ctx, f.accountA, trashed.ID); err != nil {
		t.Fatal(err)
	}
	mk(f.accountB, f.userB, "300", f.catB, "2026-12-08", "n-other-account", nil)
	mk(f.accountB, f.userB, "100", f.catB, "2026-12-08", "n-other-account-100", nil)
}

// listNotes lists every page of the filter and returns the sorted notes.
func listNotes(t *testing.T, f fixture, flt ledger.ListFilter) (notes []string, total int64, count int) {
	t.Helper()
	ctx := context.Background()
	cursor := ""
	for {
		res, err := f.svc.List(ctx, f.accountA, flt, cursor, 2)
		if err != nil {
			t.Fatalf("List: %v", err)
		}
		for _, e := range res.Entries {
			notes = append(notes, e.Note)
		}
		total, count = res.TotalMinor, res.Count
		if res.NextCursor == "" {
			break
		}
		cursor = res.NextCursor
	}
	sort.Strings(notes)
	return notes, total, count
}

func sorted(s ...string) []string {
	sort.Strings(s)
	return s
}

func TestAmountFilterList(t *testing.T) {
	f := newFixture(t, nil)
	seedAmounts(t, f)
	dec := "2026-12"
	cases := []struct {
		name  string
		flt   ledger.ListFilter
		notes []string
		total int64
	}{
		{"no bounds", ledger.ListFilter{Month: dec}, sorted("n-9999", "n-10000", "n-10001", "n-500", "n-1250", "n-5000"), 9999 + 10000 + 10001 + 50000 + 125000 + 500000},
		{"min only", ledger.ListFilter{Month: dec, MinMinor: p64(50000)}, sorted("n-500", "n-1250", "n-5000"), 50000 + 125000 + 500000},
		{"max only", ledger.ListFilter{Month: dec, MaxMinor: p64(10000)}, sorted("n-9999", "n-10000"), 9999 + 10000},
		{"both", ledger.ListFilter{Month: dec, MinMinor: p64(10000), MaxMinor: p64(50000)}, sorted("n-10000", "n-10001", "n-500"), 10000 + 10001 + 50000},
		{"equal bounds is an exact amount", ledger.ListFilter{Month: dec, MinMinor: p64(50000), MaxMinor: p64(50000)}, sorted("n-500"), 50000},
		{"min boundary included, one paisa below excluded", ledger.ListFilter{Month: dec, MinMinor: p64(10000), MaxMinor: p64(10000)}, sorted("n-10000"), 10000},
		{"max boundary included, one paisa above excluded", ledger.ListFilter{Month: dec, MinMinor: p64(500000), MaxMinor: p64(500000)}, sorted("n-5000"), 500000},
		{"zero results", ledger.ListFilter{Month: dec, MinMinor: p64(600000)}, nil, 0},
		{"max of zero paise is a real bound", ledger.ListFilter{Month: dec, MaxMinor: p64(0)}, nil, 0},
		{"min of zero paise matches everything", ledger.ListFilter{Month: dec, MinMinor: p64(0)}, sorted("n-9999", "n-10000", "n-10001", "n-500", "n-1250", "n-5000"), 9999 + 10000 + 10001 + 50000 + 125000 + 500000},
		{"with date range", ledger.ListFilter{From: "2026-11-01", To: "2026-12-31", MinMinor: p64(500000)}, sorted("n-5000", "n-500001"), 500000 + 500001},
		{"with category", ledger.ListFilter{Month: dec, CategoryID: f.otherCatA, MinMinor: p64(10000)}, sorted("n-10001", "n-1250"), 10001 + 125000},
		{"with tag", ledger.ListFilter{Month: dec, TagID: tagID(t, f, "Work"), MaxMinor: p64(10000)}, sorted("n-10000"), 10000},
		{"with search", ledger.ListFilter{Month: dec, Query: "n-1", MinMinor: p64(10001)}, sorted("n-10001", "n-1250"), 10001 + 125000},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			notes, total, count := listNotes(t, f, tc.flt)
			if !reflect.DeepEqual(notes, tc.notes) {
				t.Errorf("notes = %v, want %v", notes, tc.notes)
			}
			if total != tc.total || count != len(tc.notes) {
				t.Errorf("total/count = %d/%d, want %d/%d", total, count, tc.total, len(tc.notes))
			}
			// The CSV export follows the same WHERE (D6): same rows, same count.
			out, n := exportString(t, f, f.accountA, ledger.ExportFilter{
				Month: tc.flt.Month, From: tc.flt.From, To: tc.flt.To, CategoryID: tc.flt.CategoryID,
				TagID: tc.flt.TagID, Query: tc.flt.Query, MinMinor: tc.flt.MinMinor, MaxMinor: tc.flt.MaxMinor,
			})
			var exported []string
			for _, r := range parseExport(t, out) {
				exported = append(exported, r[4])
			}
			sort.Strings(exported)
			if !reflect.DeepEqual(exported, tc.notes) || n != len(tc.notes) {
				t.Errorf("export = %v (n=%d), want %v", exported, n, tc.notes)
			}
		})
	}
}

func tagID(t *testing.T, f fixture, name string) string {
	t.Helper()
	tags, err := f.svc.ListTags(context.Background(), f.accountA)
	if err != nil {
		t.Fatal(err)
	}
	for _, tg := range tags {
		if tg.Name == name {
			return tg.ID
		}
	}
	t.Fatalf("tag %q not found", name)
	return ""
}

// The amount clause never reaches another account's entries and never shows trashed ones.
func TestAmountFilterScopeAndTrash(t *testing.T) {
	f := newFixture(t, nil)
	seedAmounts(t, f)
	flt := ledger.ListFilter{Month: "2026-12", MinMinor: p64(30000), MaxMinor: p64(30000)}
	notes, total, count := listNotes(t, f, flt)
	if len(notes) != 0 || total != 0 || count != 0 {
		t.Errorf("A sees %v total %d count %d; the only 300 rows are trashed or in account B", notes, total, count)
	}
	res, err := f.svc.List(context.Background(), f.accountB, flt, "", 10)
	if err != nil {
		t.Fatal(err)
	}
	if res.Count != 1 || res.TotalMinor != 30000 || res.Entries[0].Note != "n-other-account" {
		t.Errorf("B list = %+v", res)
	}
	// A bound that matches B's 100 must not leak it into A's count.
	notes, _, _ = listNotes(t, f, ledger.ListFilter{Month: "2026-12", MinMinor: p64(10000), MaxMinor: p64(10000)})
	if !reflect.DeepEqual(notes, []string{"n-10000"}) {
		t.Errorf("A at exactly 100.00 = %v, want only n-10000", notes)
	}
}
