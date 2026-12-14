package ledger_test

import (
	"bytes"
	"context"
	"encoding/csv"
	"errors"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/pocketbase/dbx"
	"github.com/pocketbase/pocketbase/core"

	"github.com/vteial/nidhi-seermai/internal/ledger"
	"github.com/vteial/nidhi-seermai/internal/money"
)

const bom = "\xEF\xBB\xBF"

func csvFixedNow() time.Time {
	return time.Date(2026, 12, 15, 10, 0, 0, 0, time.UTC)
}

func mustCreate(t *testing.T, f fixture, account, user string, in ledger.Input) ledger.Entry {
	t.Helper()
	e, err := f.svc.Create(context.Background(), account, user, in)
	if err != nil {
		t.Fatalf("Create(%+v) failed: %v", in, err)
	}
	return e
}

func exportString(t *testing.T, f fixture, account string, flt ledger.ExportFilter) (string, int) {
	t.Helper()
	var buf bytes.Buffer
	n, err := f.svc.ExportCSV(context.Background(), account, flt, &buf)
	if err != nil {
		t.Fatalf("ExportCSV failed: %v", err)
	}
	return buf.String(), n
}

// parseExport strips the BOM and parses the CSV, returning the data rows.
func parseExport(t *testing.T, s string) [][]string {
	t.Helper()
	if !strings.HasPrefix(s, bom) {
		t.Fatalf("export does not start with a BOM: %q", s[:min(10, len(s))])
	}
	recs, err := csv.NewReader(strings.NewReader(strings.TrimPrefix(s, bom))).ReadAll()
	if err != nil {
		t.Fatalf("parse export: %v", err)
	}
	if len(recs) == 0 || strings.Join(recs[0], ",") != "date,amount,category,payment_method,note,tags,project" {
		t.Fatalf("unexpected header: %v", recs)
	}
	return recs[1:]
}

func countEntries(t *testing.T, app core.App) int {
	t.Helper()
	n, err := app.CountRecords("ledger_entries")
	if err != nil {
		t.Fatalf("CountRecords: %v", err)
	}
	return int(n)
}

// newEmptyAccount creates a second personal account with the same active
// category names as the seeded one, plus a user.
func newEmptyAccount(t *testing.T, f fixture, names ...string) (accountID, userID string) {
	t.Helper()
	accCol, _ := f.app.FindCollectionByNameOrId("accounts")
	acc := core.NewRecord(accCol)
	acc.Set("name", "Round Trip Account")
	acc.Set("type", "personal")
	if err := f.app.Save(acc); err != nil {
		t.Fatalf("save account: %v", err)
	}
	usrCol, _ := f.app.FindCollectionByNameOrId("users")
	usr := core.NewRecord(usrCol)
	usr.SetEmail("roundtrip@example.invalid")
	usr.SetPassword("round-trip-pass")
	usr.SetVerified(true)
	usr.Set("account", acc.Id)
	if err := f.app.Save(usr); err != nil {
		t.Fatalf("save user: %v", err)
	}
	catCol, _ := f.app.FindCollectionByNameOrId("categories")
	for _, n := range names {
		c := core.NewRecord(catCol)
		c.Set("account", acc.Id)
		c.Set("name", n)
		c.Set("archived", false)
		if err := f.app.Save(c); err != nil {
			t.Fatalf("save category %q: %v", n, err)
		}
	}
	return acc.Id, usr.Id
}

func listAll(t *testing.T, f fixture, account string, flt ledger.ListFilter) ([]ledger.Entry, int64) {
	t.Helper()
	var all []ledger.Entry
	cursor := ""
	var total int64
	for {
		res, err := f.svc.List(context.Background(), account, flt, cursor, 100)
		if err != nil {
			t.Fatalf("List failed: %v", err)
		}
		total = res.TotalMinor
		all = append(all, res.Entries...)
		if res.NextCursor == "" {
			return all, total
		}
		cursor = res.NextCursor
	}
}

func seedMixed(t *testing.T, f fixture) {
	t.Helper()
	seedRows := []ledger.Input{
		{Amount: "250", CategoryID: f.foodCatA, OccurredOn: "2026-12-04", PaymentMethod: "upi", Note: "dosai, coffee"},
		{Amount: "1250.50", CategoryID: f.foodCatA, OccurredOn: "2026-12-04", PaymentMethod: "", Note: `he said "hi"`},
		{Amount: "99", CategoryID: f.otherCatA, OccurredOn: "2026-12-04", PaymentMethod: "cash", Note: "line1\nline2"},
		{Amount: "10", CategoryID: f.otherCatA, OccurredOn: "2026-12-05", PaymentMethod: "card", Note: "பால் 🥛"},
		{Amount: "75", CategoryID: f.foodCatA, OccurredOn: "2026-11-30", PaymentMethod: "other", Note: "=1+1"},
		{Amount: "76", CategoryID: f.foodCatA, OccurredOn: "2026-11-30", Note: "+91 98"},
		{Amount: "77", CategoryID: f.foodCatA, OccurredOn: "2026-11-30", Note: "-x"},
		{Amount: "78", CategoryID: f.foodCatA, OccurredOn: "2026-11-29", Note: "@home"},
		{Amount: "79", CategoryID: f.foodCatA, OccurredOn: "2026-11-29", Note: "'quoted start"},
		{Amount: "80", CategoryID: f.foodCatA, OccurredOn: "2026-11-29", Note: "'=sneaky"},
		{Amount: "81", CategoryID: f.foodCatA, OccurredOn: "2026-11-29"},
		{Amount: "81", CategoryID: f.foodCatA, OccurredOn: "2026-11-29"},
	}
	for _, in := range seedRows {
		mustCreate(t, f, f.accountA, f.userA, in)
	}
}

func TestExportMatchesListForSameFilter(t *testing.T) {
	f := newFixture(t, csvFixedNow)
	seedMixed(t, f)
	// Rows in another account and a soft-deleted row must never appear.
	mustCreate(t, f, f.accountB, f.userB, ledger.Input{Amount: "5", CategoryID: f.catB, OccurredOn: "2026-12-04", Note: "B only"})
	del := mustCreate(t, f, f.accountA, f.userA, ledger.Input{Amount: "5", CategoryID: f.foodCatA, OccurredOn: "2026-12-04", Note: "deleted"})
	if _, err := f.svc.SoftDelete(context.Background(), f.accountA, del.ID); err != nil {
		t.Fatalf("SoftDelete: %v", err)
	}

	cases := []struct {
		name   string
		list   ledger.ListFilter
		export ledger.ExportFilter
	}{
		{"month", ledger.ListFilter{Month: "2026-12"}, ledger.ExportFilter{Month: "2026-12"}},
		{"month and category", ledger.ListFilter{Month: "2026-12", CategoryID: f.otherCatA}, ledger.ExportFilter{Month: "2026-12", CategoryID: f.otherCatA}},
		{"month and query", ledger.ListFilter{Month: "2026-11", Query: "QUOTED"}, ledger.ExportFilter{Month: "2026-11", Query: "QUOTED"}},
		{"query with LIKE wildcard", ledger.ListFilter{Month: "2026-12", Query: "%"}, ledger.ExportFilter{Month: "2026-12", Query: "%"}},
		{"empty month is all", ledger.ListFilter{Month: "2026-11"}, ledger.ExportFilter{Month: "2026-11"}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			entries, _ := listAll(t, f, f.accountA, tc.list)
			out, n := exportString(t, f, f.accountA, tc.export)
			rows := parseExport(t, out)
			if n != len(entries) || len(rows) != len(entries) {
				t.Fatalf("export count = %d (rows %d), list entries = %d", n, len(rows), len(entries))
			}
			for i, e := range entries {
				want := []string{e.OccurredOn, money.FormValue(e.AmountMinor), e.CategoryName, e.PaymentMethod, e.Note, "", e.ProjectName}
				got := rows[i]
				// Undo the formula prefix for comparison.
				if rest := strings.TrimLeft(got[4], "'"); strings.HasPrefix(got[4], "'") && rest != "" && strings.ContainsRune("=+-@", rune(rest[0])) {
					got[4] = got[4][1:]
				}
				if strings.Join(got, "|") != strings.Join(want, "|") {
					t.Errorf("row %d = %q, want %q", i, got, want)
				}
			}
		})
	}

	// "all" and "" export every active row of the account, nothing from B.
	all, nAll := exportString(t, f, f.accountA, ledger.ExportFilter{Month: "all"})
	blank, nBlank := exportString(t, f, f.accountA, ledger.ExportFilter{})
	if all != blank || nAll != nBlank || nAll != 12 {
		t.Fatalf("all export rows = %d / blank = %d, want 12 and identical", nAll, nBlank)
	}
	if strings.Contains(all, "B only") || strings.Contains(all, "deleted") {
		t.Fatalf("export leaked another account or a soft-deleted row:\n%s", all)
	}

	// Ledger total and export rows agree for the filtered month.
	entries, total := listAll(t, f, f.accountA, ledger.ListFilter{Month: "2026-11"})
	var sum int64
	for _, e := range entries {
		sum += e.AmountMinor
	}
	if sum != total {
		t.Fatalf("sum of listed entries %d != ledger total %d", sum, total)
	}

	if _, err := f.svc.ExportCSV(context.Background(), f.accountA, ledger.ExportFilter{Month: "2026-13"}, &bytes.Buffer{}); !errors.Is(err, ledger.ErrMonthInvalid) {
		t.Fatalf("invalid month err = %v, want ErrMonthInvalid", err)
	}
}

func TestExportEmptyHasBOMAndHeader(t *testing.T) {
	f := newFixture(t, csvFixedNow)
	out, n := exportString(t, f, f.accountA, ledger.ExportFilter{Month: "all"})
	if n != 0 || out != bom+"date,amount,category,payment_method,note,tags,project\r\n" {
		t.Fatalf("empty export = %q (n=%d)", out, n)
	}
}

func TestExportFormatQuotingAndText(t *testing.T) {
	f := newFixture(t, csvFixedNow)
	mustCreate(t, f, f.accountA, f.userA, ledger.Input{Amount: "1250", CategoryID: f.foodCatA, OccurredOn: "2026-12-04", PaymentMethod: "upi", Note: `a, "b"` + "\nc", Tags: []string{"trip", "office"}})
	mustCreate(t, f, f.accountA, f.userA, ledger.Input{Amount: "5", CategoryID: f.otherCatA, OccurredOn: "2026-12-03", Note: "பால் 🥛 ரூ"})
	out, _ := exportString(t, f, f.accountA, ledger.ExportFilter{Month: "all"})

	want := bom + "date,amount,category,payment_method,note,tags,project\r\n" +
		"2026-12-04,1250.00,Food & Dining,upi,\"a, \"\"b\"\"\r\nc\",office; trip,\r\n" +
		"2026-12-03,5.00,Other,,பால் 🥛 ரூ,,\r\n"
	if out != want {
		t.Fatalf("export =\n%q\nwant\n%q", out, want)
	}
	if strings.Count(out, "\n") != strings.Count(out, "\r\n") {
		t.Fatalf("bare LF in export: %q", out)
	}
}

func TestExportFormulaPrefixAndImportReversal(t *testing.T) {
	f := newFixture(t, csvFixedNow)
	notes := []string{"=1+1", "+91 98", "-x", "@home", "'hello", "'=x", "plain", "a=b"}
	for _, n := range notes {
		mustCreate(t, f, f.accountA, f.userA, ledger.Input{Amount: "10", CategoryID: f.foodCatA, OccurredOn: "2026-12-04", Note: n})
	}
	out, _ := exportString(t, f, f.accountA, ledger.ExportFilter{Month: "all"})
	rows := parseExport(t, out)
	got := map[string]string{} // original note -> exported cell
	for _, r := range rows {
		got[strings.TrimLeft(r[4], "'")] = r[4]
		if r[1] != "10.00" {
			t.Errorf("amount %q was altered", r[1])
		}
	}
	wantCells := map[string]string{
		"=1+1": "'=1+1", "+91 98": "'+91 98", "-x": "'-x", "@home": "'@home",
		"hello": "'hello", "=x": "''=x", "plain": "plain", "a=b": "a=b",
	}
	for k, v := range wantCells {
		if got[k] != v {
			t.Errorf("exported cell for %q = %q, want %q", k, got[k], v)
		}
	}

	// A category name that looks like a formula is prefixed on export too.
	accB, userB := newEmptyAccount(t, f, "=Evil", "Food & Dining")
	// Import into the empty account restores the exact notes.
	res, err := f.svc.ImportCSV(context.Background(), accB, userB, strings.NewReader(out), true)
	if err != nil || res.Created != len(notes) {
		t.Fatalf("ImportCSV = %+v, %v", res, err)
	}
	entries, _ := listAll(t, f, accB, ledger.ListFilter{Month: "2026-12"})
	have := map[string]bool{}
	for _, e := range entries {
		have[e.Note] = true
	}
	for _, n := range notes {
		if !have[n] {
			t.Errorf("note %q not restored; have %v", n, have)
		}
	}
	// A category literally named =Evil exports prefixed and imports back.
	cat, _ := f.app.FindFirstRecordByFilter("categories", "account = {:a} && name = '=Evil'", dbx.Params{"a": accB})
	mustCreate(t, f, accB, userB, ledger.Input{Amount: "3", CategoryID: cat.Id, OccurredOn: "2026-12-06"})
	out2, _ := exportString(t, f, accB, ledger.ExportFilter{Month: "2026-12"})
	if !strings.Contains(out2, "'=Evil") {
		t.Fatalf("category not prefixed: %q", out2)
	}
	pv, err := f.svc.PreviewCSV(context.Background(), accB, strings.NewReader(out2))
	if err != nil {
		t.Fatalf("preview: %v", err)
	}
	for _, r := range pv.Rows {
		if r.Status == ledger.StatusError {
			t.Fatalf("row %d error after prefix reversal: %+v", r.Line, r.Errors)
		}
	}
}

func TestRoundTripExportImportExport(t *testing.T) {
	f := newFixture(t, nil) // real clock so created timestamps are distinct per row
	seedMixed(t, f)
	for i := 0; i < 40; i++ {
		mustCreate(t, f, f.accountA, f.userA, ledger.Input{
			Amount: fmt.Sprintf("%d.%02d", 100+i, i), CategoryID: f.foodCatA,
			OccurredOn: fmt.Sprintf("2026-10-%02d", 1+i%5), PaymentMethod: []string{"", "cash", "upi"}[i%3],
			Note: fmt.Sprintf("invented %d", i),
		})
	}
	first, n1 := exportString(t, f, f.accountA, ledger.ExportFilter{Month: "all"})

	accB, userB := newEmptyAccount(t, f, "Food & Dining", "Other")
	res, err := f.svc.ImportCSV(context.Background(), accB, userB, strings.NewReader(first), true)
	if err != nil {
		t.Fatalf("ImportCSV: %v", err)
	}
	if res.Created != n1 || res.SkippedError != 0 || res.SkippedDuplicate != 0 {
		t.Fatalf("ImportCSV result = %+v, want %d created", res, n1)
	}
	second, n2 := exportString(t, f, accB, ledger.ExportFilter{Month: "all"})
	if n1 != n2 {
		t.Fatalf("row counts differ: %d vs %d", n1, n2)
	}
	if first != second {
		t.Fatalf("round trip differs.\nfirst:\n%s\nsecond:\n%s", first, second)
	}
	if res.EarliestMonth != "2026-10" {
		t.Errorf("EarliestMonth = %q, want 2026-10", res.EarliestMonth)
	}
	// Imported rows are normal manual entries owned by the importing user.
	rec, err := f.app.FindFirstRecordByFilter("ledger_entries", "account = {:a}", dbx.Params{"a": accB})
	if err != nil {
		t.Fatal(err)
	}
	if rec.GetString("source") != "manual" || rec.GetString("direction") != "out" || rec.GetString("currency") != "INR" ||
		rec.GetString("created_by") != userB || rec.GetString("ai_source_text") != "" || rec.GetString("receipt") != "" {
		t.Errorf("unexpected imported record fields: %v", rec.PublicExport())
	}
}

func TestExportStreamsAcrossBatches(t *testing.T) {
	f := newFixture(t, nil)
	const total = 1200
	col, _ := f.app.FindCollectionByNameOrId("ledger_entries")
	err := f.app.RunInTransaction(func(tx core.App) error {
		for i := 0; i < total; i++ {
			rec := core.NewRecord(col)
			rec.Set("account", f.accountA)
			rec.Set("direction", "out")
			rec.Set("amount_minor", 100+i)
			rec.Set("currency", "INR")
			rec.Set("category", f.foodCatA)
			rec.Set("occurred_on", fmt.Sprintf("2026-%02d-%02d 00:00:00.000Z", 1+i%12, 1+i%28))
			rec.Set("note", fmt.Sprintf("row %d", i))
			rec.Set("source", "manual")
			rec.Set("created_by", f.userA)
			if err := tx.Save(rec); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		t.Fatalf("seed rows: %v", err)
	}
	out, n := exportString(t, f, f.accountA, ledger.ExportFilter{Month: "all"})
	rows := parseExport(t, out)
	if n != total || len(rows) != total {
		t.Fatalf("export n=%d rows=%d, want %d", n, len(rows), total)
	}
	seen := map[string]bool{}
	for _, r := range rows {
		if seen[r[4]] {
			t.Fatalf("duplicate row across batches: %q", r[4])
		}
		seen[r[4]] = true
	}
	// Order is strictly the ledger order: date descending.
	for i := 1; i < len(rows); i++ {
		if rows[i][0] > rows[i-1][0] {
			t.Fatalf("rows %d and %d out of order: %s then %s", i-1, i, rows[i-1][0], rows[i][0])
		}
	}
}

func previewOf(t *testing.T, f fixture, account, body string) ledger.ImportPreview {
	t.Helper()
	pv, err := f.svc.PreviewCSV(context.Background(), account, strings.NewReader(body))
	if err != nil {
		t.Fatalf("PreviewCSV: %v", err)
	}
	return pv
}

func TestPreviewClassifiesRows(t *testing.T) {
	f := newFixture(t, csvFixedNow)
	mustCreate(t, f, f.accountA, f.userA, ledger.Input{Amount: "250", CategoryID: f.foodCatA, OccurredOn: "2026-12-04", PaymentMethod: "upi", Note: "exists"})
	// Soft-deleted rows are not duplicates.
	gone := mustCreate(t, f, f.accountA, f.userA, ledger.Input{Amount: "260", CategoryID: f.foodCatA, OccurredOn: "2026-12-04", Note: "was deleted"})
	if _, err := f.svc.SoftDelete(context.Background(), f.accountA, gone.ID); err != nil {
		t.Fatal(err)
	}
	long := strings.Repeat("x", 501)
	body := "date,amount,category,payment_method,note\n" +
		"2026-12-04,250.00,Food & Dining,upi,exists\n" + // 2 duplicate of DB
		"2026-12-05,10,food & dining,,fresh\n" + // 3 ok (case-insensitive category)
		"2026-12-05,10,Food & Dining,,fresh\n" + // 4 duplicate in file
		"\n" + // blank line skipped
		"2026-12-06,10,Nope,,\n" + // 6 unknown category
		"2026-12-06,10,Archived Cat,,\n" + // 7 archived category
		"4/12/2026,10,Other,cash,day-first slash\n" + // 8 ok
		"4-12-2026,10,Other,CARD,day-first dash\n" + // 9 ok
		"4.12.2026,10,Other,upi,day-first dot\n" + // 10 ok
		"04/12/26,10,Other,,two-digit year\n" + // 11 error
		"2026-13-01,10,Other,,bad month\n" + // 12 error
		"2026-02-30,10,Other,,impossible\n" + // 13 error
		"31/2/2026,10,Other,,impossible day-first\n" + // 14 error
		"12/31/2026,10,Other,,month-first\n" + // 15 error
		",10,Other,,blank date\n" + // 16 error
		"2026-12-07,0,Other,,\n" + // 17 zero
		"2026-12-07,-5,Other,,\n" + // 18 negative
		"2026-12-07,12.345,Other,,\n" + // 19 too precise
		"2026-12-07,Rs 250,Other,,rs\n" + // 20 ok
		"2026-12-07,1.2k,Other,,k\n" + // 21 ok
		"2026-12-07,1,250,Other,,bad\n" + // 22 error? extra cell shifts columns
		"2026-12-07,10,Other,paypal,\n" + // 23 bad payment
		"2026-12-07,10,Other,," + long + "\n" + // 24 note too long
		"2026-12-04,260.00,Food & Dining,,was deleted\n" // 25 ok (deleted row is not a duplicate)
	pv := previewOf(t, f, f.accountA, body)

	status := map[int]ledger.RowStatus{}
	for _, r := range pv.Rows {
		status[r.Line] = r.Status
	}
	want := map[int]ledger.RowStatus{
		2: ledger.StatusDuplicate, 3: ledger.StatusOK, 4: ledger.StatusDuplicate,
		6: ledger.StatusError, 7: ledger.StatusError,
		8: ledger.StatusOK, 9: ledger.StatusOK, 10: ledger.StatusOK,
		11: ledger.StatusError, 12: ledger.StatusError, 13: ledger.StatusError, 14: ledger.StatusError,
		15: ledger.StatusError, 16: ledger.StatusError, 17: ledger.StatusError, 18: ledger.StatusError,
		19: ledger.StatusError, 20: ledger.StatusOK, 21: ledger.StatusOK,
		23: ledger.StatusError, 24: ledger.StatusError, 25: ledger.StatusOK,
	}
	for line, st := range want {
		if status[line] != st {
			t.Errorf("line %d status = %q, want %q", line, status[line], st)
		}
	}
	if pv.OK+pv.Errors+pv.Duplicates != len(pv.Rows) || len(pv.Ready) != pv.OK {
		t.Fatalf("counts inconsistent: %+v", pv)
	}
	// Specific reasons.
	reason := func(line int, field string) (ledger.RowError, bool) {
		for _, r := range pv.Rows {
			if r.Line == line {
				for _, e := range r.Errors {
					if e.Field == field {
						return e, true
					}
				}
			}
		}
		return ledger.RowError{}, false
	}
	checks := []struct {
		line   int
		field  string
		reason ledger.Reason
		money  money.Reason
	}{
		{6, "category", ledger.ReasonCategoryInvalid, ""},
		{7, "category", ledger.ReasonCategoryArchived, ""},
		{11, "date", ledger.ReasonDateInvalid, ""},
		{12, "date", ledger.ReasonDateInvalid, ""},
		{16, "date", ledger.ReasonDateRequired, ""},
		{17, "amount", ledger.ReasonInvalidAmount, money.ReasonZero},
		{18, "amount", ledger.ReasonInvalidAmount, money.ReasonNegative},
		{19, "amount", ledger.ReasonInvalidAmount, money.ReasonTooPrecise},
		{23, "payment_method", ledger.ReasonPaymentMethodInvalid, ""},
		{24, "note", ledger.ReasonNoteTooLong, ""},
	}
	for _, c := range checks {
		e, ok := reason(c.line, c.field)
		if !ok || e.Reason != c.reason || e.MoneyReason != c.money {
			t.Errorf("line %d %s error = %+v (found %v), want %s/%s", c.line, c.field, e, ok, c.reason, c.money)
		}
	}
	// Parsed values for accepted forms.
	for _, r := range pv.Rows {
		switch r.Line {
		case 8, 9, 10:
			if r.Date != "2026-12-04" || r.AmountMinor != 1000 || r.CategoryName != "Other" {
				t.Errorf("line %d parsed wrong: %+v", r.Line, r)
			}
		case 20:
			if r.AmountMinor != 25000 {
				t.Errorf("Rs 250 = %d", r.AmountMinor)
			}
		case 21:
			if r.AmountMinor != 120000 {
				t.Errorf("1.2k = %d", r.AmountMinor)
			}
		}
	}
	for _, r := range pv.Rows {
		if r.Line == 9 && r.PaymentMethod != "card" {
			t.Errorf("CARD should normalise to card, got %q", r.PaymentMethod)
		}
	}
}

func TestPreviewHeaderVariants(t *testing.T) {
	f := newFixture(t, csvFixedNow)
	t.Run("reordered mixed case extra columns and BOM", func(t *testing.T) {
		body := bom + "Note,CATEGORY,Extra, Amount ,DATE\r\nhi,Other,zzz,10,2026-12-04\r\n"
		pv := previewOf(t, f, f.accountA, body)
		if pv.OK != 1 || pv.Rows[0].Note != "hi" || pv.Rows[0].CategoryName != "Other" || pv.Rows[0].AmountMinor != 1000 {
			t.Fatalf("unexpected preview: %+v", pv)
		}
	})
	t.Run("optional columns may be absent", func(t *testing.T) {
		pv := previewOf(t, f, f.accountA, "date,amount,category\n2026-12-04,10,Other\n")
		if pv.OK != 1 {
			t.Fatalf("unexpected preview: %+v", pv)
		}
	})
	t.Run("header only", func(t *testing.T) {
		pv := previewOf(t, f, f.accountA, "date,amount,category\n")
		if len(pv.Rows) != 0 {
			t.Fatalf("unexpected rows: %+v", pv)
		}
	})
	fileErrs := []struct {
		name   string
		body   string
		reason ledger.Reason
		detail string
	}{
		{"missing amount column", "date,category\n2026-12-04,Other\n", ledger.ReasonCSVMissingColumn, "amount"},
		{"missing two columns", "note\nx\n", ledger.ReasonCSVMissingColumn, "date, amount, category"},
		{"empty file", "", ledger.ReasonCSVEmpty, ""},
		{"only blank lines", "\r\n\r\n,,\n", ledger.ReasonCSVEmpty, ""},
		{"only BOM", bom, ledger.ReasonCSVEmpty, ""},
		{"non UTF-8", "date,amount,category,note\n2026-12-04,10,Other,caf\xe9\n", ledger.ReasonCSVEncoding, ""},
		{"malformed quote", "date,amount,category\n2026-12-04,10,\"Oth\"er\n", ledger.ReasonCSVMalformed, "2"},
	}
	for _, tc := range fileErrs {
		t.Run(tc.name, func(t *testing.T) {
			_, err := f.svc.PreviewCSV(context.Background(), f.accountA, strings.NewReader(tc.body))
			var le *ledger.Error
			if !errors.As(err, &le) || le.Reason != tc.reason || le.Detail != tc.detail {
				t.Fatalf("err = %v, want reason %s detail %q", err, tc.reason, tc.detail)
			}
		})
	}
}

func TestCSVLimits(t *testing.T) {
	f := newFixture(t, csvFixedNow)
	head := "date,amount,category,payment_method,note\n"

	t.Run("exactly 1 MiB is accepted, one byte more is not", func(t *testing.T) {
		row := "2026-12-04,10,Other,,"
		pad := ledger.MaxCSVBytes - len(head) - len(row) - 1
		// Spread the padding over notes of 500 runes so rows stay valid (they are
		// errors if too long, which is fine: only size matters here).
		body := head + row + strings.Repeat("a", pad) + "\n"
		if len(body) != ledger.MaxCSVBytes {
			t.Fatalf("body length = %d", len(body))
		}
		if _, err := f.svc.PreviewCSV(context.Background(), f.accountA, strings.NewReader(body)); err != nil {
			t.Fatalf("1 MiB file rejected: %v", err)
		}
		_, err := f.svc.PreviewCSV(context.Background(), f.accountA, strings.NewReader(body+"x"))
		if !errors.Is(err, &ledger.Error{Reason: ledger.ReasonCSVTooLarge}) {
			t.Fatalf("1 MiB + 1 err = %v, want too large", err)
		}
	})
	t.Run("2000 rows ok, 2001 rejected", func(t *testing.T) {
		build := func(n int) string {
			var b strings.Builder
			b.WriteString(head)
			for i := 0; i < n; i++ {
				fmt.Fprintf(&b, "2026-12-04,%d,Other,,n%d\n", i+1, i)
			}
			return b.String()
		}
		pv := previewOf(t, f, f.accountA, build(2000))
		if pv.OK != 2000 {
			t.Fatalf("OK = %d", pv.OK)
		}
		_, err := f.svc.PreviewCSV(context.Background(), f.accountA, strings.NewReader(build(2001)))
		if !errors.Is(err, &ledger.Error{Reason: ledger.ReasonCSVTooManyRows}) {
			t.Fatalf("2001 rows err = %v", err)
		}
		before := countEntries(t, f.app)
		_, err = f.svc.ImportCSV(context.Background(), f.accountA, f.userA, strings.NewReader(build(2001)), false)
		if !errors.Is(err, &ledger.Error{Reason: ledger.ReasonCSVTooManyRows}) || countEntries(t, f.app) != before {
			t.Fatalf("import of 2001 rows: err=%v", err)
		}
	})
}

func TestPreviewWritesNothingAndImportScopedToAccount(t *testing.T) {
	f := newFixture(t, csvFixedNow)
	body := "date,amount,category,payment_method,note\n" +
		"2026-12-04,10,Food & Dining,,one\n" +
		"2026-12-04,20,Account B Food,,belongs to B\n" + // another account's category
		"2026-12-04,30,Archived Cat,,arch\n"
	before := countEntries(t, f.app)
	pv := previewOf(t, f, f.accountA, body)
	if countEntries(t, f.app) != before {
		t.Fatalf("preview wrote rows")
	}
	if pv.OK != 1 || pv.Errors != 2 {
		t.Fatalf("preview = %+v, want 1 ok 2 errors (B's category must not match)", pv)
	}
	res, err := f.svc.ImportCSV(context.Background(), f.accountA, f.userA, strings.NewReader(body), false)
	if err != nil || res.Created != 1 || res.SkippedError != 2 || res.SkippedDuplicate != 0 {
		t.Fatalf("ImportCSV = %+v, %v", res, err)
	}
	if n, _ := f.svc.Months(context.Background(), f.accountB); len(n) != 1 { // only the current month
		t.Fatalf("account B months = %v", n)
	}
	var cnt int
	_ = f.app.DB().NewQuery("SELECT COUNT(*) FROM ledger_entries WHERE account = {:a}").Bind(dbx.Params{"a": f.accountB}).Row(&cnt)
	if cnt != 0 {
		t.Fatalf("account B has %d rows after importing into A", cnt)
	}
}

func TestImportDuplicates(t *testing.T) {
	f := newFixture(t, csvFixedNow)
	mustCreate(t, f, f.accountA, f.userA, ledger.Input{Amount: "250", CategoryID: f.foodCatA, OccurredOn: "2026-12-04", PaymentMethod: "upi", Note: "exists"})
	body := "date,amount,category,payment_method,note\n" +
		"2026-12-04,250.00,Food & Dining,upi,exists\n" +
		"2026-12-05,10,Other,,new\n" +
		"2026-12-05,10,Other,,new\n"
	pv := previewOf(t, f, f.accountA, body)
	if pv.OK != 1 || pv.Duplicates != 2 || pv.Errors != 0 {
		t.Fatalf("preview = %+v", pv)
	}
	res, err := f.svc.ImportCSV(context.Background(), f.accountA, f.userA, strings.NewReader(body), false)
	if err != nil || res.Created != 1 || res.SkippedDuplicate != 2 {
		t.Fatalf("exclude duplicates: %+v, %v", res, err)
	}
	// The same file again: everything is now a duplicate and is skipped.
	res, err = f.svc.ImportCSV(context.Background(), f.accountA, f.userA, strings.NewReader(body), false)
	if err != nil || res.Created != 0 || res.SkippedDuplicate != 3 || res.EarliestMonth != "" {
		t.Fatalf("second import: %+v, %v", res, err)
	}
	before := countEntries(t, f.app)
	res, err = f.svc.ImportCSV(context.Background(), f.accountA, f.userA, strings.NewReader(body), true)
	if err != nil || res.Created != 3 || res.SkippedDuplicate != 0 || countEntries(t, f.app) != before+3 {
		t.Fatalf("include duplicates: %+v, %v", res, err)
	}
}

func TestImportIsAllOrNothing(t *testing.T) {
	f := newFixture(t, csvFixedNow)
	calls := 0
	f.app.OnRecordCreateExecute("ledger_entries").BindFunc(func(e *core.RecordEvent) error {
		calls++
		if calls == 3 {
			return errors.New("forced failure")
		}
		return e.Next()
	})
	body := "date,amount,category\n2026-12-04,1,Other\n2026-12-04,2,Other\n2026-12-04,3,Other\n2026-12-04,4,Other\n"
	before := countEntries(t, f.app)
	res, err := f.svc.ImportCSV(context.Background(), f.accountA, f.userA, strings.NewReader(body), false)
	if err == nil {
		t.Fatalf("expected failure, got %+v", res)
	}
	if res != (ledger.ImportResult{}) {
		t.Errorf("result on failure = %+v, want zero", res)
	}
	if after := countEntries(t, f.app); after != before {
		t.Fatalf("rows after failed import = %d, want %d (rollback)", after, before)
	}
}

func TestSampleCSVMatchesFormat(t *testing.T) {
	f := newFixture(t, csvFixedNow)
	var buf bytes.Buffer
	if err := ledger.WriteSampleCSV(&buf); err != nil {
		t.Fatal(err)
	}
	s := buf.String()
	if !strings.HasPrefix(s, bom+"date,amount,category,payment_method,note,tags\r\n") {
		t.Fatalf("sample = %q", s)
	}
	pv := previewOf(t, f, f.accountA, s)
	if len(pv.Rows) != 3 || pv.OK != 3 || pv.NewTags != 2 {
		t.Fatalf("sample preview = %+v, want 3 ok rows and 2 new tags", pv)
	}
}

func TestImportContextCancelled(t *testing.T) {
	f := newFixture(t, csvFixedNow)
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	body := "date,amount,category\n2026-12-04,1,Other\n"
	if _, err := f.svc.PreviewCSV(ctx, f.accountA, strings.NewReader(body)); err == nil {
		t.Error("PreviewCSV ignored cancelled context")
	}
	if _, err := f.svc.ImportCSV(ctx, f.accountA, f.userA, strings.NewReader(body), false); err == nil {
		t.Error("ImportCSV ignored cancelled context")
	}
	if _, err := f.svc.ExportCSV(ctx, f.accountA, ledger.ExportFilter{}, &bytes.Buffer{}); err == nil {
		t.Error("ExportCSV ignored cancelled context")
	}
}

func TestExportTagFilter(t *testing.T) {
	f := newFixture(t, csvFixedNow)

	tripA, err := f.svc.CreateTag(context.Background(), f.accountA, "trip")
	if err != nil {
		t.Fatalf("CreateTag tripA: %v", err)
	}
	officeA, err := f.svc.CreateTag(context.Background(), f.accountA, "office")
	if err != nil {
		t.Fatalf("CreateTag officeA: %v", err)
	}
	tripB, err := f.svc.CreateTag(context.Background(), f.accountB, "trip")
	if err != nil {
		t.Fatalf("CreateTag tripB: %v", err)
	}

	mustCreate(t, f, f.accountA, f.userA, ledger.Input{Amount: "100", CategoryID: f.foodCatA, OccurredOn: "2026-12-04", Note: "flight", Tags: []string{"trip"}})
	mustCreate(t, f, f.accountA, f.userA, ledger.Input{Amount: "200", CategoryID: f.otherCatA, OccurredOn: "2026-12-05", Note: "taxi", Tags: []string{"trip", "office"}})
	mustCreate(t, f, f.accountA, f.userA, ledger.Input{Amount: "300", CategoryID: f.foodCatA, OccurredOn: "2026-11-28", Note: "hotel", Tags: []string{"trip"}})
	mustCreate(t, f, f.accountA, f.userA, ledger.Input{Amount: "400", CategoryID: f.foodCatA, OccurredOn: "2026-12-06", Note: "desk", Tags: []string{"office"}})
	mustCreate(t, f, f.accountA, f.userA, ledger.Input{Amount: "500", CategoryID: f.foodCatA, OccurredOn: "2026-12-07", Note: "lunch"})
	trashed := mustCreate(t, f, f.accountA, f.userA, ledger.Input{Amount: "600", CategoryID: f.foodCatA, OccurredOn: "2026-12-08", Note: "trashed trip", Tags: []string{"trip"}})
	if _, err := f.svc.SoftDelete(context.Background(), f.accountA, trashed.ID); err != nil {
		t.Fatalf("SoftDelete: %v", err)
	}
	mustCreate(t, f, f.accountB, f.userB, ledger.Input{Amount: "700", CategoryID: f.catB, OccurredOn: "2026-12-05", Note: "account B trip", Tags: []string{"trip"}})

	// 1. Month + TagID returns only matching non-deleted tagged rows of accountA.
	out, n := exportString(t, f, f.accountA, ledger.ExportFilter{Month: "2026-12", TagID: tripA.ID})
	rows := parseExport(t, out)
	if n != 2 || len(rows) != 2 || rows[0][4] != "taxi" || rows[1][4] != "flight" {
		t.Fatalf("month+tag export = %d rows %q, want [taxi, flight]", n, rows)
	}

	// 2. Month "all" + TagID returns tagged rows across months, excluding Trash and accountB.
	out, n = exportString(t, f, f.accountA, ledger.ExportFilter{Month: "all", TagID: tripA.ID})
	rows = parseExport(t, out)
	if n != 3 || len(rows) != 3 || rows[0][4] != "taxi" || rows[1][4] != "flight" || rows[2][4] != "hotel" {
		t.Fatalf("all+tag export = %d rows %q, want [taxi, flight, hotel]", n, rows)
	}

	// 3. TagID combined with CategoryID and Query.
	out, n = exportString(t, f, f.accountA, ledger.ExportFilter{
		Month:      "all",
		CategoryID: f.foodCatA,
		TagID:      tripA.ID,
		Query:      "FLI",
	})
	rows = parseExport(t, out)
	if n != 1 || len(rows) != 1 || rows[0][4] != "flight" {
		t.Fatalf("combined export = %d rows %q, want [flight]", n, rows)
	}

	// 4. TagID for office returns only office rows.
	out, n = exportString(t, f, f.accountA, ledger.ExportFilter{Month: "2026-12", TagID: officeA.ID})
	rows = parseExport(t, out)
	if n != 2 || len(rows) != 2 || rows[0][4] != "desk" || rows[1][4] != "taxi" {
		t.Fatalf("office tag export = %d rows %q, want [desk, taxi]", n, rows)
	}

	// 5. Foreign account tag ID returns 0 rows and no foreign data.
	out, n = exportString(t, f, f.accountA, ledger.ExportFilter{Month: "all", TagID: tripB.ID})
	if n != 0 || out != bom+"date,amount,category,payment_method,note,tags,project\r\n" {
		t.Fatalf("foreign tag export = %q (n=%d), want header only", out, n)
	}

	// 6. Empty TagID gives the exact same output as before (all 5 active rows of accountA).
	out, n = exportString(t, f, f.accountA, ledger.ExportFilter{Month: "all", TagID: ""})
	rows = parseExport(t, out)
	if n != 5 || len(rows) != 5 {
		t.Fatalf("empty TagID export = %d rows %q, want 5", n, rows)
	}
	if strings.Contains(out, "trashed trip") || strings.Contains(out, "account B trip") {
		t.Fatalf("export leaked trashed or foreign row:\n%s", out)
	}
}

func TestExportTagsFormulaSafeAndSorted(t *testing.T) {
	f := newFixture(t, csvFixedNow)
	mustCreate(t, f, f.accountA, f.userA, ledger.Input{
		Amount: "100", CategoryID: f.foodCatA, OccurredOn: "2026-12-04", Note: "formula tag",
		Tags: []string{"=cmd", "alpha"},
	})
	mustCreate(t, f, f.accountA, f.userA, ledger.Input{
		Amount: "200", CategoryID: f.foodCatA, OccurredOn: "2026-12-03", Note: "quoted tag",
		Tags: []string{"'hello"},
	})
	mustCreate(t, f, f.accountA, f.userA, ledger.Input{
		Amount: "300", CategoryID: f.foodCatA, OccurredOn: "2026-12-02", Note: "plain",
	})
	out, _ := exportString(t, f, f.accountA, ledger.ExportFilter{Month: "all"})
	rows := parseExport(t, out)
	if len(rows) != 3 {
		t.Fatalf("rows = %d, want 3", len(rows))
	}
	if rows[0][5] != "'=cmd; alpha" {
		t.Errorf("formula tag cell = %q, want '=cmd; alpha", rows[0][5])
	}
	if rows[1][5] != "'hello" {
		t.Errorf("quoted tag cell = %q, want 'hello", rows[1][5])
	}
	if rows[2][5] != "" {
		t.Errorf("untagged cell = %q, want empty", rows[2][5])
	}

	// Round-trip into an empty account preserves exact tags and cells.
	accB, userB := newEmptyAccount(t, f, "Food & Dining", "Other")
	res, err := f.svc.ImportCSV(context.Background(), accB, userB, strings.NewReader(out), true)
	if err != nil || res.Created != 3 || res.TagsCreated != 3 {
		t.Fatalf("round-trip import = %+v, err=%v", res, err)
	}
	out2, _ := exportString(t, f, accB, ledger.ExportFilter{Month: "all"})
	if out2 != out {
		t.Fatalf("round-trip export mismatch:\ngot:\n%s\nwant:\n%s", out2, out)
	}
}

func TestImportTagsPreviewConfirmErrorsAndScoping(t *testing.T) {
	f := newFixture(t, csvFixedNow)
	// Existing tag on account A (reused ignoring capitals) and foreign tag on account B.
	if _, err := f.svc.CreateTag(context.Background(), f.accountA, "Office"); err != nil {
		t.Fatal(err)
	}
	if _, err := f.svc.CreateTag(context.Background(), f.accountB, "SecretBTag"); err != nil {
		t.Fatal(err)
	}
	// Existing entry in A without tags, to verify duplicate detection ignores tags.
	mustCreate(t, f, f.accountA, f.userA, ledger.Input{
		Amount: "50", CategoryID: f.otherCatA, OccurredOn: "2026-12-01", PaymentMethod: "cash", Note: "existing",
	})

	longTag := strings.Repeat("x", 31)
	csvBody := bom + "date,amount,category,payment_method,note,tags\r\n" +
		"2026-12-04,100,Food & Dining,upi,ok one,\"  office ; ; trip ; TRIP ; SecretBTag  \"\r\n" + // 2: ok (Office reused, trip+SecretBTag new, TRIP collapsed)
		"2026-12-04,200,Food & Dining,upi,ok two,kids; festival; TRIP\r\n" + // 3: ok (kids+festival new, TRIP matches row 2)
		"2026-12-01,50.00,Other,cash,existing,dup-only-tag\r\n" + // 4: duplicate (tags ignored in dup check)
		"2026-12-05,10,Other,,too many,a; b; c; d; e; f\r\n" + // 5: error tags_too_many
		"2026-12-05,10,Other,,too long," + longTag + "\r\n" + // 6: error tag_too_long
		"2026-12-05,10,Other,,comma tag,\"bad, tag\"\r\n" + // 7: error tag_invalid (comma)
		"2026-12-05,10,Other,,ctrl tag,\"bad\x01tag\"\r\n" // 8: error tag_invalid (control char)

	pv := previewOf(t, f, f.accountA, csvBody)
	if pv.OK != 2 || pv.Duplicates != 1 || pv.Errors != 4 || pv.NewTags != 4 {
		t.Fatalf("preview = %+v, want OK=2 Dup=1 Err=4 NewTags=4", pv)
	}
	// Preview must create NOTHING.
	tagsA, err := f.svc.ListTags(context.Background(), f.accountA)
	if err != nil || len(tagsA) != 1 || tagsA[0].Name != "Office" {
		t.Fatalf("preview created tags in A: %+v, err=%v", tagsA, err)
	}
	if got := strings.Join(pv.Rows[0].Tags, "|"); got != "Office|trip|SecretBTag" {
		t.Errorf("row 1 tags = %q, want Office|trip|SecretBTag", got)
	}

	// Verify the three error reasons and Field="tags".
	wantErrs := map[int]ledger.Reason{
		5: ledger.ReasonTagsTooMany,
		6: ledger.ReasonTagNameTooLong,
		7: ledger.ReasonTagNameInvalid,
		8: ledger.ReasonTagNameInvalid,
	}
	for _, r := range pv.Rows {
		if wantR, ok := wantErrs[r.Line]; ok {
			if r.Status != ledger.StatusError || len(r.Errors) != 1 || r.Errors[0].Field != "tags" || r.Errors[0].Reason != wantR {
				t.Errorf("line %d errors = %+v, want Field=tags Reason=%s", r.Line, r.Errors, wantR)
			}
		}
	}

	// Confirm without duplicates creates the 2 OK rows and 4 new tags (trip, SecretBTag in A, kids, festival); error & dup tags are NOT created.
	res, err := f.svc.ImportCSV(context.Background(), f.accountA, f.userA, strings.NewReader(csvBody), false)
	if err != nil {
		t.Fatalf("ImportCSV: %v", err)
	}
	if res.Created != 2 || res.TagsCreated != 4 || res.SkippedDuplicate != 1 || res.SkippedError != 4 {
		t.Fatalf("ImportResult = %+v, want Created=2 TagsCreated=4 SkippedDup=1 SkippedErr=4", res)
	}
	tagsA, _ = f.svc.ListTags(context.Background(), f.accountA)
	if len(tagsA) != 5 {
		t.Fatalf("account A tags = %+v, want 5", tagsA)
	}
	// Foreign account B's tags are untouched and never linked into A.
	tagsB, _ := f.svc.ListTags(context.Background(), f.accountB)
	if len(tagsB) != 1 || tagsB[0].Name != "SecretBTag" {
		t.Fatalf("account B tags changed: %+v", tagsB)
	}
	entriesA, _ := listAll(t, f, f.accountA, ledger.ListFilter{Month: "2026-12"})
	for _, e := range entriesA {
		for _, tg := range e.Tags {
			if tg.ID == tagsB[0].ID {
				t.Fatalf("entry in A linked foreign tag ID %s from B", tg.ID)
			}
		}
	}
}

func TestImportWithTagsIsAllOrNothingRollback(t *testing.T) {
	f := newFixture(t, csvFixedNow)
	calls := 0
	f.app.OnRecordCreateExecute("ledger_entries").BindFunc(func(e *core.RecordEvent) error {
		calls++
		if calls == 2 {
			return errors.New("forced failure")
		}
		return e.Next()
	})
	body := "date,amount,category,payment_method,note,tags\n" +
		"2026-12-04,10,Other,,one,alpha\n" +
		"2026-12-04,20,Other,,two,beta\n"
	beforeEntries := countEntries(t, f.app)
	beforeTags, _ := f.app.CountRecords("tags")
	res, err := f.svc.ImportCSV(context.Background(), f.accountA, f.userA, strings.NewReader(body), false)
	if err == nil {
		t.Fatalf("expected error, got %+v", res)
	}
	if afterEntries := countEntries(t, f.app); afterEntries != beforeEntries {
		t.Errorf("entries after rollback = %d, want %d", afterEntries, beforeEntries)
	}
	if afterTags, _ := f.app.CountRecords("tags"); afterTags != beforeTags {
		t.Errorf("tags after rollback = %d, want %d (tags must roll back with entries)", afterTags, beforeTags)
	}
}

func TestExportDateRange(t *testing.T) {
	f := newFixture(t, csvFixedNow)
	ctx := context.Background()

	mustCreate(t, f, f.accountA, f.userA, ledger.Input{Amount: "100", CategoryID: f.foodCatA, OccurredOn: "2025-11-30", Note: "nov-end", Tags: []string{"trip"}})
	mustCreate(t, f, f.accountA, f.userA, ledger.Input{Amount: "200", CategoryID: f.foodCatA, OccurredOn: "2026-01-01", Note: "jan-start", Tags: []string{"trip"}})
	mustCreate(t, f, f.accountA, f.userA, ledger.Input{Amount: "300", CategoryID: f.otherCatA, OccurredOn: "2026-01-15", Note: "jan-other", Tags: []string{"office"}})
	mustCreate(t, f, f.accountA, f.userA, ledger.Input{Amount: "400", CategoryID: f.foodCatA, OccurredOn: "2026-02-28", Note: "feb-end", Tags: []string{"trip"}})
	del := mustCreate(t, f, f.accountA, f.userA, ledger.Input{Amount: "999", CategoryID: f.foodCatA, OccurredOn: "2026-01-10", Note: "trashed", Tags: []string{"trip"}})
	if _, err := f.svc.SoftDelete(ctx, f.accountA, del.ID); err != nil {
		t.Fatal(err)
	}
	mustCreate(t, f, f.accountB, f.userB, ledger.Input{Amount: "888", CategoryID: f.catB, OccurredOn: "2026-01-10", Note: "other-acc"})

	tagsA, err := f.svc.ListTags(ctx, f.accountA)
	if err != nil {
		t.Fatal(err)
	}
	var tripID string
	for _, tg := range tagsA {
		if tg.Name == "trip" {
			tripID = tg.ID
		}
	}

	// Both ends inclusive (Month ignored).
	outBoth, nBoth := exportString(t, f, f.accountA, ledger.ExportFilter{Month: "2024-01", From: "2026-01-01", To: "2026-02-28"})
	if nBoth != 3 || strings.Contains(outBoth, "nov-end") || strings.Contains(outBoth, "trashed") || strings.Contains(outBoth, "other-acc") {
		t.Fatalf("both ends export (n=%d):\n%s", nBoth, outBoth)
	}

	// From only.
	outFrom, nFrom := exportString(t, f, f.accountA, ledger.ExportFilter{From: "2026-01-15"})
	if nFrom != 2 || strings.Contains(outFrom, "jan-start") {
		t.Fatalf("from-only export (n=%d):\n%s", nFrom, outFrom)
	}

	// To only.
	outTo, nTo := exportString(t, f, f.accountA, ledger.ExportFilter{To: "2026-01-15"})
	if nTo != 3 || strings.Contains(outTo, "feb-end") {
		t.Fatalf("to-only export (n=%d):\n%s", nTo, outTo)
	}

	// Combined with category, tag, and query.
	outComb, nComb := exportString(t, f, f.accountA, ledger.ExportFilter{
		From:       "2025-11-01",
		To:         "2026-03-01",
		CategoryID: f.foodCatA,
		TagID:      tripID,
		Query:      "feb",
	})
	rows := parseExport(t, outComb)
	if nComb != 1 || len(rows) != 1 || rows[0][4] != "feb-end" {
		t.Fatalf("combined export = (n=%d, rows=%q), want feb-end", nComb, rows)
	}

	// Validation errors and 3-year boundary.
	if _, err := f.svc.ExportCSV(ctx, f.accountA, ledger.ExportFilter{From: "2023-01-01", To: "2025-12-31"}, &bytes.Buffer{}); err != nil {
		t.Errorf("1096-day export failed: %v", err)
	}
	for _, tc := range []struct {
		from, to string
		want     error
	}{
		{"bad", "", ledger.ErrRangeFromInvalid},
		{"", "2026-02-30", ledger.ErrRangeToInvalid},
		{"2026-02-01", "2026-01-01", ledger.ErrRangeOrder},
		{"2023-01-01", "2026-01-01", ledger.ErrRangeTooWide},
	} {
		if _, err := f.svc.ExportCSV(ctx, f.accountA, ledger.ExportFilter{From: tc.from, To: tc.to}, &bytes.Buffer{}); !errors.Is(err, tc.want) {
			t.Errorf("ExportCSV(%q, %q) err = %v, want %v", tc.from, tc.to, err, tc.want)
		}
	}
}

func TestExportCSVProjectFilter(t *testing.T) {
	ctx := context.Background()
	f := newFixture(t, nil)

	projA, err := f.svc.CreateProject(ctx, f.accountA, ledger.ProjectInput{Name: "Alpha"})
	if err != nil {
		t.Fatal(err)
	}
	projClosed, err := f.svc.CreateProject(ctx, f.accountA, ledger.ProjectInput{Name: "ClosedProj"})
	if err != nil {
		t.Fatal(err)
	}
	foreignProj, err := f.svc.CreateProject(ctx, f.accountB, ledger.ProjectInput{Name: "Foreign"})
	if err != nil {
		t.Fatal(err)
	}

	if _, err := f.svc.Create(ctx, f.accountA, f.userA, ledger.Input{
		Amount: "100", CategoryID: f.foodCatA, OccurredOn: "2026-12-01", Note: "alpha-food", ProjectID: projA.ID, Tags: []string{"Work"},
	}); err != nil {
		t.Fatal(err)
	}
	if _, err := f.svc.Create(ctx, f.accountA, f.userA, ledger.Input{
		Amount: "200", CategoryID: f.otherCatA, OccurredOn: "2026-12-02", Note: "alpha-rent", ProjectID: projA.ID,
	}); err != nil {
		t.Fatal(err)
	}
	if _, err := f.svc.Create(ctx, f.accountA, f.userA, ledger.Input{
		Amount: "300", CategoryID: f.foodCatA, OccurredOn: "2026-12-03", Note: "closed-food", ProjectID: projClosed.ID,
	}); err != nil {
		t.Fatal(err)
	}
	if _, err := f.svc.CloseProject(ctx, f.accountA, projClosed.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := f.svc.Create(ctx, f.accountA, f.userA, ledger.Input{
		Amount: "400", CategoryID: f.foodCatA, OccurredOn: "2026-12-04", Note: "no-project",
	}); err != nil {
		t.Fatal(err)
	}

	// Open project filter.
	outA, nA := exportString(t, f, f.accountA, ledger.ExportFilter{Month: "2026-12", ProjectID: projA.ID})
	rowsA := parseExport(t, outA)
	if nA != 2 || len(rowsA) != 2 || rowsA[0][4] != "alpha-rent" || rowsA[1][4] != "alpha-food" {
		t.Fatalf("open project export = (n=%d, rows=%q), want [alpha-rent, alpha-food]", nA, rowsA)
	}
	if len(rowsA[0]) != 7 || rowsA[0][6] != "Alpha" || rowsA[1][6] != "Alpha" {
		t.Fatalf("CSV rows = %q, want seven columns with project Alpha", rowsA)
	}

	// Closed project filter.
	outClosed, nClosed := exportString(t, f, f.accountA, ledger.ExportFilter{Month: "2026-12", ProjectID: projClosed.ID})
	rowsClosed := parseExport(t, outClosed)
	if nClosed != 1 || len(rowsClosed) != 1 || rowsClosed[0][4] != "closed-food" {
		t.Fatalf("closed project export = (n=%d, rows=%q), want [closed-food]", nClosed, rowsClosed)
	}

	// "No project" filter.
	outNone, nNone := exportString(t, f, f.accountA, ledger.ExportFilter{Month: "2026-12", ProjectID: ledger.ProjectFilterNone})
	rowsNone := parseExport(t, outNone)
	if nNone != 1 || len(rowsNone) != 1 || rowsNone[0][4] != "no-project" {
		t.Fatalf("none project export = (n=%d, rows=%q), want [no-project]", nNone, rowsNone)
	}

	// Combined with category.
	outComb, nComb := exportString(t, f, f.accountA, ledger.ExportFilter{Month: "2026-12", CategoryID: f.foodCatA, ProjectID: projA.ID})
	rowsComb := parseExport(t, outComb)
	if nComb != 1 || len(rowsComb) != 1 || rowsComb[0][4] != "alpha-food" {
		t.Fatalf("combined export = (n=%d, rows=%q), want [alpha-food]", nComb, rowsComb)
	}

	// Foreign project returns 0 rows.
	_, nForeign := exportString(t, f, f.accountA, ledger.ExportFilter{Month: "2026-12", ProjectID: foreignProj.ID})
	if nForeign != 0 {
		t.Fatalf("foreign project export count = %d, want 0", nForeign)
	}
}

// NS-059: the export gains a seventh column, project (the name).
func TestExportProjectColumn(t *testing.T) {
	ctx := context.Background()
	f := newFixture(t, csvFixedNow)
	alpha, err := f.svc.CreateProject(ctx, f.accountA, ledger.ProjectInput{Name: "Alpha, \"Phase 1\""})
	if err != nil {
		t.Fatal(err)
	}
	evil, err := f.svc.CreateProject(ctx, f.accountA, ledger.ProjectInput{Name: "=SUM(1+1)"})
	if err != nil {
		t.Fatal(err)
	}
	mustCreate(t, f, f.accountA, f.userA, ledger.Input{Amount: "10", CategoryID: f.foodCatA, OccurredOn: "2026-12-04", Note: "named", ProjectID: alpha.ID})
	mustCreate(t, f, f.accountA, f.userA, ledger.Input{Amount: "20", CategoryID: f.foodCatA, OccurredOn: "2026-12-03", Note: "none"})
	mustCreate(t, f, f.accountA, f.userA, ledger.Input{Amount: "30", CategoryID: f.foodCatA, OccurredOn: "2026-12-02", Note: "formula", ProjectID: evil.ID})
	if _, err := f.svc.CloseProject(ctx, f.accountA, alpha.ID); err != nil {
		t.Fatal(err)
	}
	// Another account's project never shows up in this account's export.
	foreign, err := f.svc.CreateProject(ctx, f.accountB, ledger.ProjectInput{Name: "Foreign"})
	if err != nil {
		t.Fatal(err)
	}
	mustCreate(t, f, f.accountB, f.userB, ledger.Input{Amount: "5", CategoryID: f.catB, OccurredOn: "2026-12-04", Note: "B", ProjectID: foreign.ID})

	out, n := exportString(t, f, f.accountA, ledger.ExportFilter{Month: "all"})
	want := bom + "date,amount,category,payment_method,note,tags,project\r\n" +
		"2026-12-04,10.00,Food & Dining,,named,,\"Alpha, \"\"Phase 1\"\"\"\r\n" +
		"2026-12-03,20.00,Food & Dining,,none,,\r\n" +
		"2026-12-02,30.00,Food & Dining,,formula,,'=SUM(1+1)\r\n"
	if n != 3 || out != want {
		t.Fatalf("export (n=%d) =\n%q\nwant\n%q", n, out, want)
	}
	if strings.Contains(out, "Foreign") {
		t.Fatalf("another account's project leaked into the export: %q", out)
	}
	rows := parseExport(t, out)
	if rows[0][6] != `Alpha, "Phase 1"` || rows[1][6] != "" || rows[2][6] != "'=SUM(1+1)" {
		t.Fatalf("project cells = %q, %q, %q", rows[0][6], rows[1][6], rows[2][6])
	}
	// Each formula-start character is prefixed in the project cell.
	for _, name := range []string{"+Plus", "-Minus", "@At"} {
		p, err := f.svc.CreateProject(ctx, f.accountA, ledger.ProjectInput{Name: name})
		if err != nil {
			t.Fatalf("CreateProject(%q): %v", name, err)
		}
		mustCreate(t, f, f.accountA, f.userA, ledger.Input{Amount: "1", CategoryID: f.foodCatA, OccurredOn: "2026-12-06", Note: "x" + name, ProjectID: p.ID})
	}
	out2, _ := exportString(t, f, f.accountA, ledger.ExportFilter{Month: "2026-12", Query: "x"})
	for _, w := range []string{",'+Plus\r\n", ",'-Minus\r\n", ",'@At\r\n"} {
		if !strings.Contains(out2, w) {
			t.Errorf("export lacks %q: %q", w, out2)
		}
	}
}

// NS-060 (replaces the NS-059 test that asserted the column was ignored):
// export then import into an empty account recreates the project, open with no
// dates and no budget, and links the entries.
func TestExportWithProjectColumnImportsRecreatingIt(t *testing.T) {
	ctx := context.Background()
	f := newFixture(t, csvFixedNow)
	proj, err := f.svc.CreateProject(ctx, f.accountA, ledger.ProjectInput{Name: "Roundtrip Project"})
	if err != nil {
		t.Fatal(err)
	}
	mustCreate(t, f, f.accountA, f.userA, ledger.Input{Amount: "12.50", CategoryID: f.foodCatA, OccurredOn: "2026-12-04", Note: "with project", Tags: []string{"trip"}, ProjectID: proj.ID})
	mustCreate(t, f, f.accountA, f.userA, ledger.Input{Amount: "7", CategoryID: f.foodCatA, OccurredOn: "2026-12-03", Note: "without"})
	out, _ := exportString(t, f, f.accountA, ledger.ExportFilter{Month: "all"})
	if !strings.Contains(out, "Roundtrip Project") {
		t.Fatalf("export lacks the project: %q", out)
	}

	accB, userB := newEmptyAccount(t, f, "Food & Dining")
	pv, err := f.svc.PreviewCSV(ctx, accB, strings.NewReader(out))
	if err != nil {
		t.Fatalf("PreviewCSV: %v", err)
	}
	if pv.Errors != 0 || pv.NewProjects != 1 {
		t.Fatalf("preview = %+v, want no errors and NewProjects=1", pv)
	}
	res, err := f.svc.ImportCSV(ctx, accB, userB, strings.NewReader(out), true)
	if err != nil || res.Created != 2 || res.ProjectsCreated != 1 {
		t.Fatalf("ImportCSV = %+v, %v", res, err)
	}
	projs, err := f.svc.ListProjects(ctx, accB)
	if err != nil || len(projs) != 1 {
		t.Fatalf("projects in B = %+v, %v", projs, err)
	}
	p := projs[0]
	if p.Name != "Roundtrip Project" || p.Status != ledger.ProjectStatusOpen || p.Start != "" || p.End != "" || p.BudgetMinor != 0 || p.EntryCount != 1 {
		t.Errorf("recreated project = %+v, want open, no dates, no budget, 1 entry", p)
	}
	entries, _ := listAll(t, f, accB, ledger.ListFilter{Month: "2026-12"})
	if len(entries) != 2 {
		t.Fatalf("entries = %d, want 2", len(entries))
	}
	for _, e := range entries {
		switch e.Note {
		case "with project":
			if e.ProjectID != p.ID || e.ProjectName != "Roundtrip Project" {
				t.Errorf("entry %q project = %q/%q, want %q", e.Note, e.ProjectID, e.ProjectName, p.ID)
			}
		case "without":
			if e.ProjectID != "" {
				t.Errorf("entry %q has a project: %+v", e.Note, e)
			}
		}
	}
	// The source account's project is untouched and a second export matches.
	srcProjs, err := f.svc.ListProjects(ctx, f.accountA)
	if err != nil || len(srcProjs) != 1 || srcProjs[0].ID != proj.ID {
		t.Fatalf("source projects = %+v, %v", srcProjs, err)
	}
	out2, _ := exportString(t, f, accB, ledger.ExportFilter{Month: "all"})
	if out2 != out {
		t.Errorf("second export differs:\n%q\n%q", out, out2)
	}
}

const projHeader = "date,amount,category,payment_method,note,tags,project\r\n"

func projectRowsByLine(pv ledger.ImportPreview) map[int]ledger.ImportRow {
	m := map[int]ledger.ImportRow{}
	for _, r := range pv.Rows {
		m[r.Line] = r
	}
	return m
}

func TestImportProjectClassify(t *testing.T) {
	ctx := context.Background()
	f := newFixture(t, csvFixedNow)
	open, err := f.svc.CreateProject(ctx, f.accountA, ledger.ProjectInput{Name: "Kitchen Reno"})
	if err != nil {
		t.Fatal(err)
	}
	closed, err := f.svc.CreateProject(ctx, f.accountA, ledger.ProjectInput{Name: "Old Trip"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f.svc.CloseProject(ctx, f.accountA, closed.ID); err != nil {
		t.Fatal(err)
	}
	// Another account's project must never match.
	if _, err := f.svc.CreateProject(ctx, f.accountB, ledger.ProjectInput{Name: "Secret B"}); err != nil {
		t.Fatal(err)
	}
	body := bom + projHeader +
		"2026-12-04,10,Other,,blank,,\r\n" + // 2: blank cell
		"2026-12-04,11,Other,,open,,kitchen RENO\r\n" + // 3: open match, other capitals
		"2026-12-04,12,Other,,closed,,old trip\r\n" + // 4: closed
		"2026-12-04,13,Other,,new,,Garden Shed\r\n" + // 5: new
		"2026-12-04,14,Other,,toolong,," + strings.Repeat("p", 61) + "\r\n" + // 6
		"2026-12-04,15,Other,,ctrl,,\"bad\x01name\"\r\n" + // 7
		"2026-12-04,16,Other,,same new,,GARDEN shed\r\n" + // 8: same new name, other capitals
		"2026-12-04,17,Other,,escaped,,'=Cost Centre\r\n" + // 9: escaped formula char
		"2026-12-04,18,Other,,other account,,secret b\r\n" + // 10: B's name is NEW in A
		"2026-12-04,19,Other,,sixty,," + strings.Repeat("p", 60) + "\r\n" // 11: exactly 60 is fine
	pv := previewOf(t, f, f.accountA, body)
	rows := projectRowsByLine(pv)
	if r := rows[2]; r.Status != ledger.StatusOK || r.Project != "" || r.ProjectID != "" || r.ProjectNew {
		t.Errorf("blank = %+v", r)
	}
	if r := rows[3]; r.Status != ledger.StatusOK || r.Project != "Kitchen Reno" || r.ProjectID != open.ID || r.ProjectNew {
		t.Errorf("open match = %+v", r)
	}
	if r := rows[4]; r.Status != ledger.StatusError || len(r.Errors) != 1 || r.Errors[0].Field != "project" || r.Errors[0].Reason != ledger.ReasonProjectClosed || r.Project != "Old Trip" {
		t.Errorf("closed = %+v", r)
	}
	if r := rows[5]; r.Status != ledger.StatusOK || r.Project != "Garden Shed" || !r.ProjectNew || r.ProjectID != "" {
		t.Errorf("new = %+v", r)
	}
	if r := rows[6]; r.Status != ledger.StatusError || len(r.Errors) != 1 || r.Errors[0].Field != "project" || r.Errors[0].Reason != ledger.ReasonProjectNameTooLong {
		t.Errorf("too long = %+v", r)
	}
	if r := rows[7]; r.Status != ledger.StatusError || len(r.Errors) != 1 || r.Errors[0].Field != "project" || r.Errors[0].Reason != ledger.ReasonProjectNameInvalid {
		t.Errorf("control char = %+v", r)
	}
	if r := rows[8]; r.Status != ledger.StatusOK || r.Project != "Garden Shed" || !r.ProjectNew {
		t.Errorf("same new name = %+v (first spelling must win)", r)
	}
	if r := rows[9]; r.Status != ledger.StatusOK || r.Project != "=Cost Centre" || !r.ProjectNew {
		t.Errorf("escaped = %+v (one leading quote must be removed)", r)
	}
	if r := rows[10]; r.Status != ledger.StatusOK || r.Project != "secret b" || !r.ProjectNew || r.ProjectID != "" {
		t.Errorf("other account name = %+v", r)
	}
	if r := rows[11]; r.Status != ledger.StatusOK || !r.ProjectNew {
		t.Errorf("60 chars = %+v", r)
	}
	// Garden Shed (once), =Cost Centre, secret b, the 60-char name.
	if pv.NewProjects != 4 || pv.OK != 7 || pv.Errors != 3 {
		t.Errorf("preview counts = OK %d Err %d NewProjects %d, want 7/3/4", pv.OK, pv.Errors, pv.NewProjects)
	}
}

func TestImportProjectAbsentColumnAndShortFilesUnchanged(t *testing.T) {
	f := newFixture(t, csvFixedNow)
	for name, body := range map[string]string{
		"six columns":  "date,amount,category,payment_method,note,tags\n2026-12-04,10,Other,,a,x\n",
		"five columns": "date,amount,category,payment_method,note\n2026-12-04,10,Other,,a\n",
		"three":        "date,amount,category\n2026-12-04,10,Other\n",
		"short row":    projHeader + "2026-12-04,10,Other\r\n",
	} {
		pv := previewOf(t, f, f.accountA, body)
		if pv.OK != 1 || pv.NewProjects != 0 || pv.Rows[0].Project != "" || pv.Rows[0].ProjectNew {
			t.Errorf("%s: %+v", name, pv)
		}
	}
}

func TestImportProjectPreviewWritesNothingAndConfirmLinks(t *testing.T) {
	ctx := context.Background()
	f := newFixture(t, csvFixedNow)
	open, err := f.svc.CreateProject(ctx, f.accountA, ledger.ProjectInput{Name: "Kitchen Reno", Budget: "5000.00"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f.svc.CreateProject(ctx, f.accountB, ledger.ProjectInput{Name: "Garden Shed"}); err != nil {
		t.Fatal(err)
	}
	body := projHeader +
		"2026-12-04,10,Other,,one,,kitchen reno\r\n" +
		"2026-12-04,11,Other,,two,,Garden Shed\r\n" +
		"2026-12-04,12,Other,,three,,GARDEN SHED\r\n" +
		"2026-12-04,13,Other,,four,,\r\n"
	beforeProjects, _ := f.app.CountRecords("projects")
	pv := previewOf(t, f, f.accountA, body)
	if pv.NewProjects != 1 {
		t.Fatalf("NewProjects = %d, want 1", pv.NewProjects)
	}
	if after, _ := f.app.CountRecords("projects"); after != beforeProjects {
		t.Fatalf("preview changed projects: %d -> %d", beforeProjects, after)
	}

	res, err := f.svc.ImportCSV(ctx, f.accountA, f.userA, strings.NewReader(body), false)
	if err != nil {
		t.Fatal(err)
	}
	if res.Created != 4 || res.ProjectsCreated != 1 {
		t.Fatalf("result = %+v, want Created 4, ProjectsCreated 1", res)
	}
	projs, _ := f.svc.ListProjects(ctx, f.accountA)
	if len(projs) != 2 {
		t.Fatalf("projects in A = %+v", projs)
	}
	var created, kitchen ledger.ProjectSummary
	for _, p := range projs {
		switch p.Name {
		case "Garden Shed":
			created = p
		case "Kitchen Reno":
			kitchen = p
		}
	}
	if created.ID == "" || created.Status != ledger.ProjectStatusOpen || created.Start != "" || created.End != "" || created.BudgetMinor != 0 || created.EntryCount != 2 {
		t.Errorf("created project = %+v", created)
	}
	if created.AccountID != f.accountA || created.ID == "" {
		t.Errorf("created project not in A: %+v", created)
	}
	if kitchen.ID != open.ID || kitchen.EntryCount != 1 || kitchen.BudgetMinor != open.BudgetMinor || kitchen.Status != ledger.ProjectStatusOpen {
		t.Errorf("existing project = %+v (want linked once, otherwise unchanged)", kitchen)
	}
	// Account B's project of the same name is neither matched nor touched.
	projsB, _ := f.svc.ListProjects(ctx, f.accountB)
	if len(projsB) != 1 || projsB[0].EntryCount != 0 || projsB[0].ID == created.ID {
		t.Errorf("account B projects = %+v", projsB)
	}
}

func TestImportProjectClosedRowSkippedNotReopened(t *testing.T) {
	ctx := context.Background()
	f := newFixture(t, csvFixedNow)
	closed, err := f.svc.CreateProject(ctx, f.accountA, ledger.ProjectInput{Name: "Old Trip"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f.svc.CloseProject(ctx, f.accountA, closed.ID); err != nil {
		t.Fatal(err)
	}
	body := projHeader +
		"2026-12-04,10,Other,,good,,\r\n" +
		"2026-12-04,11,Other,,bad,,Old Trip\r\n"
	res, err := f.svc.ImportCSV(ctx, f.accountA, f.userA, strings.NewReader(body), false)
	if err != nil || res.Created != 1 || res.SkippedError != 1 || res.ProjectsCreated != 0 {
		t.Fatalf("result = %+v, %v", res, err)
	}
	got, err := f.svc.GetProject(ctx, f.accountA, closed.ID)
	if err != nil || got.Status != ledger.ProjectStatusClosed || got.EntryCount != 0 {
		t.Errorf("closed project = %+v, %v", got, err)
	}
}

func TestImportProjectRowErrorsCreateNoProject(t *testing.T) {
	ctx := context.Background()
	f := newFixture(t, csvFixedNow)
	// The only row naming the new project has another error, so nothing is created.
	body := projHeader + "not-a-date,10,Other,,bad date,,Phantom\r\n"
	res, err := f.svc.ImportCSV(ctx, f.accountA, f.userA, strings.NewReader(body), false)
	if err != nil || res.Created != 0 || res.ProjectsCreated != 0 {
		t.Fatalf("result = %+v, %v", res, err)
	}
	if n, _ := f.app.CountRecords("projects", dbx.HashExp{"name": "Phantom"}); n != 0 {
		t.Errorf("Phantom created")
	}
}

func TestImportWithProjectsIsAllOrNothingRollback(t *testing.T) {
	f := newFixture(t, csvFixedNow)
	calls := 0
	f.app.OnRecordCreateExecute("ledger_entries").BindFunc(func(e *core.RecordEvent) error {
		calls++
		if calls == 2 {
			return errors.New("forced failure")
		}
		return e.Next()
	})
	body := projHeader +
		"2026-12-04,10,Other,,one,,Alpha Project\r\n" +
		"2026-12-04,20,Other,,two,,Beta Project\r\n"
	beforeEntries := countEntries(t, f.app)
	beforeProjects, _ := f.app.CountRecords("projects")
	if _, err := f.svc.ImportCSV(context.Background(), f.accountA, f.userA, strings.NewReader(body), false); err == nil {
		t.Fatal("expected error")
	}
	if got := countEntries(t, f.app); got != beforeEntries {
		t.Errorf("entries after rollback = %d, want %d", got, beforeEntries)
	}
	if got, _ := f.app.CountRecords("projects"); got != beforeProjects {
		t.Errorf("projects after rollback = %d, want %d", got, beforeProjects)
	}
}
