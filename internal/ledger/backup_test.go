package ledger_test

import (
	"archive/zip"
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/csv"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"image/color"
	"io"
	"reflect"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/pocketbase/dbx"
	"github.com/pocketbase/pocketbase/core"

	"github.com/vteial/nidhi-seermai/internal/ledger"
	"github.com/vteial/nidhi-seermai/internal/money"
)

var backupNow = time.Date(2026, 12, 5, 13, 30, 16, 0, time.UTC)

type testManifest struct {
	FormatVersion int    `json:"format_version"`
	App           string `json:"app"`
	CreatedAt     string `json:"created_at"`
	AppTZ         string `json:"app_tz"`
	Currency      string `json:"currency"`
	SchemaVersion string `json:"schema_version"`
	Counts        struct {
		Entries        int `json:"entries"`
		EntriesInTrash int `json:"entries_in_trash"`
		Categories     int `json:"categories"`
		Tags           int `json:"tags"`
		Receipts       int `json:"receipts"`
		Bills          int `json:"bills"`
		Projects       int `json:"projects"`
		SavedFilters   int `json:"saved_filters"`
	} `json:"counts"`
	Files []struct {
		Path   string `json:"path"`
		Bytes  int64  `json:"bytes"`
		SHA256 string `json:"sha256"`
	} `json:"files"`
	MissingReceipts []struct {
		EntryID    string `json:"entry_id"`
		StoredName string `json:"stored_name"`
	} `json:"missing_receipts"`
}

type backupResult struct {
	raw      []byte
	zr       *zip.Reader
	files    map[string][]byte
	order    []string
	manifest testManifest
	sum      ledger.BackupSummary
}

func runBackup(t *testing.T, f fixture, account string) backupResult {
	t.Helper()
	var buf bytes.Buffer
	sum, err := f.svc.BackupZip(context.Background(), account, ledger.BackupMeta{AppTZ: "Asia/Kolkata", Now: backupNow}, &buf)
	if err != nil {
		t.Fatalf("BackupZip: %v", err)
	}
	zr, err := zip.NewReader(bytes.NewReader(buf.Bytes()), int64(buf.Len()))
	if err != nil {
		t.Fatalf("open zip: %v", err)
	}
	res := backupResult{raw: buf.Bytes(), zr: zr, files: map[string][]byte{}, sum: sum}
	for _, zf := range zr.File {
		rc, err := zf.Open()
		if err != nil {
			t.Fatal(err)
		}
		b, err := io.ReadAll(rc)
		_ = rc.Close()
		if err != nil {
			t.Fatalf("read %s: %v", zf.Name, err)
		}
		res.files[zf.Name] = b
		res.order = append(res.order, zf.Name)
	}
	if err := json.Unmarshal(res.files["manifest.json"], &res.manifest); err != nil {
		t.Fatalf("manifest: %v", err)
	}
	return res
}

func parseCSVFile(t *testing.T, b []byte) [][]string {
	t.Helper()
	if !bytes.HasPrefix(b, []byte(bom)) {
		t.Fatalf("missing BOM")
	}
	recs, err := csv.NewReader(bytes.NewReader(bytes.TrimPrefix(b, []byte(bom)))).ReadAll()
	if err != nil {
		t.Fatalf("csv: %v", err)
	}
	return recs
}

func storeReceipt(t *testing.T, f fixture, account, user, date, note string, data []byte) ledger.Entry {
	t.Helper()
	return mustCreate(t, f, account, user, ledger.Input{
		Amount: "100", CategoryID: f.foodCatA, OccurredOn: date, Note: note,
		Receipt: newFile(t, data, "client.png"),
	})
}

func readStoredReceiptBytes(t testing.TB, f fixture, id string) []byte {
	t.Helper()
	fsys, err := f.app.NewFilesystem()
	if err != nil {
		t.Fatal(err)
	}
	defer fsys.Close()
	rc, err := fsys.GetReader(fileKey(t, f, id))
	if err != nil {
		t.Fatal(err)
	}
	defer rc.Close()
	b, err := io.ReadAll(rc)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func seedBackupAccount(t *testing.T, f fixture) (receipts map[string][]byte) {
	t.Helper()
	receipts = map[string][]byte{}
	ctx := context.Background()

	png1 := makeSolidPNG(t, 40, 30, color.NRGBA{R: 10, G: 120, B: 80, A: 255})
	png2 := makeSolidPNG(t, 50, 30, color.NRGBA{R: 200, G: 60, B: 40, A: 255})
	e1 := storeReceipt(t, f, f.accountA, f.userA, "2026-12-03", "with receipt", png1)
	e2 := storeReceipt(t, f, f.accountA, f.userA, "2026-12-01", "trashed receipt", png2)
	receipts[e1.ID] = readStoredReceiptBytes(t, f, e1.ID)
	receipts[e2.ID] = readStoredReceiptBytes(t, f, e2.ID)
	if _, err := f.svc.SoftDelete(ctx, f.accountA, e2.ID); err != nil {
		t.Fatal(err)
	}
	e3 := mustCreate(t, f, f.accountA, f.userA, ledger.Input{Amount: "1,250.50", CategoryID: f.foodCatA, OccurredOn: "2026-12-03", PaymentMethod: "upi", Note: `quote "x", comma` + "\nnewline பால் 🥛"})
	if _, err := f.svc.SoftDelete(ctx, f.accountA, e3.ID); err != nil {
		t.Fatal(err)
	}
	for _, n := range []string{"=1+1", "+91 98", "-x", "@home"} {
		mustCreate(t, f, f.accountA, f.userA, ledger.Input{Amount: "10", CategoryID: f.foodCatA, OccurredOn: "2026-12-04", Note: n})
	}
	mustCreate(t, f, f.accountA, f.userA, ledger.Input{Amount: "75", CategoryID: f.otherCatA, OccurredOn: "2026-11-30", PaymentMethod: "cash", Note: "quick", AISourceText: "75 quick =cash", AIConfidencePct: 80})
	// An entry that uses the archived category.
	arch := mustCreate(t, f, f.accountA, f.userA, ledger.Input{Amount: "5", CategoryID: f.otherCatA, OccurredOn: "2026-11-01", Note: "arch"})
	rec, _ := f.app.FindRecordById("ledger_entries", arch.ID)
	rec.Set("category", f.archCatA)
	if err := f.app.Save(rec); err != nil {
		t.Fatal(err)
	}

	// Another account: entries, a receipt and a category that must never appear.
	other := f.accountB
	catCol, _ := f.app.FindCollectionByNameOrId("categories")
	_ = catCol
	mustCreate(t, f, other, f.userB, ledger.Input{
		Amount: "9", CategoryID: f.catB, OccurredOn: "2026-12-03", Note: "SECRET-B-NOTE",
		Receipt: newFile(t, makeSolidPNG(t, 20, 20, color.NRGBA{R: 99, G: 11, B: 22, A: 255}), "b.png"),
	})
	return receipts
}

func TestBackupZipLayoutAndLedgerCSV(t *testing.T) {
	f := newFixture(t, csvFixedNow)
	receipts := seedBackupAccount(t, f)
	res := runBackup(t, f, f.accountA)

	// File list and order.
	wantFirst := []string{"ledger_entries.csv", "categories.csv", "tags.csv", "recurring_bills.csv", "projects.csv", "saved_filters.csv"}
	if len(res.order) < 8 || res.order[0] != wantFirst[0] || res.order[1] != wantFirst[1] || res.order[2] != wantFirst[2] || res.order[3] != wantFirst[3] || res.order[4] != wantFirst[4] || res.order[5] != wantFirst[5] ||
		res.order[len(res.order)-2] != "README.txt" || res.order[len(res.order)-1] != "manifest.json" {
		t.Fatalf("order = %v", res.order)
	}
	middle := res.order[6 : len(res.order)-2]
	if len(middle) != len(receipts) {
		t.Fatalf("receipt entries = %v, want %d", middle, len(receipts))
	}
	for _, name := range middle {
		if !strings.HasPrefix(name, "receipts/") {
			t.Errorf("unexpected entry %q", name)
		}
	}

	// Zip details: methods, modified time, no extra fields, safe names.
	safe := regexp.MustCompile(`^[A-Za-z0-9._-]+(/[A-Za-z0-9._-]+){0,2}$`)
	for _, zf := range res.zr.File {
		if !safe.MatchString(zf.Name) || strings.Contains(zf.Name, "..") {
			t.Errorf("unsafe zip name %q", zf.Name)
		}
		wantMethod := zip.Deflate
		if strings.HasPrefix(zf.Name, "receipts/") {
			wantMethod = zip.Store
		}
		if zf.Method != wantMethod {
			t.Errorf("%s method = %d, want %d", zf.Name, zf.Method, wantMethod)
		}
		if len(zf.Extra) != 0 {
			t.Errorf("%s has extra fields", zf.Name)
		}
		if got := zf.Modified.UTC(); !got.Equal(backupNow) {
			t.Errorf("%s modified = %v, want %v", zf.Name, got, backupNow)
		}
	}

	// ledger_entries.csv equals the database, row for row.
	recs := parseCSVFile(t, res.files["ledger_entries.csv"])
	if strings.Join(recs[0], ",") != strings.Join(ledger.BackupEntriesHeader, ",") {
		t.Fatalf("header = %v", recs[0])
	}
	rows := recs[1:]
	dbRecs, err := f.app.FindAllRecords("ledger_entries", dbx.HashExp{"account": f.accountA})
	if err != nil {
		t.Fatal(err)
	}
	if len(rows) != len(dbRecs) {
		t.Fatalf("csv rows = %d, db rows = %d", len(rows), len(dbRecs))
	}
	byID := map[string]*core.Record{}
	for _, r := range dbRecs {
		byID[r.Id] = r
	}
	rfc := func(s string) string {
		if s == "" {
			return ""
		}
		tm, err := time.Parse("2006-01-02 15:04:05.000Z", s)
		if err != nil {
			t.Fatalf("parse %q: %v", s, err)
		}
		return tm.UTC().Format(time.RFC3339)
	}
	trash := 0
	for i, r := range rows {
		rec := byID[r[5]]
		if rec == nil {
			t.Fatalf("row %d: unknown id %q", i, r[5])
		}
		catName := ""
		if c, err := f.app.FindRecordById("categories", rec.GetString("category")); err == nil {
			catName = c.GetString("name")
		}
		wantNote := rec.GetString("note")
		if strings.ContainsAny(wantNote[:min(1, len(wantNote))], "=+-@") {
			wantNote = "'" + wantNote
		}
		wantReceipt := ""
		if n := rec.GetString("receipt"); n != "" {
			wantReceipt = "receipts/" + rec.Id + "/" + n
		}
		wantAI := ""
		if rec.GetString("ai_source_text") != "" {
			wantAI = fmt.Sprintf("%.2f", rec.GetFloat("ai_confidence"))
		}
		wantProject := ""
		if pr, err := f.app.FindRecordById("projects", rec.GetString("project")); err == nil {
			wantProject = pr.GetString("name")
		}
		want := []string{
			rec.GetString("occurred_on")[:10], money.FormValue(int64(rec.GetInt("amount_minor"))), catName,
			rec.GetString("payment_method"), wantNote, rec.Id, rec.GetString("category"), wantReceipt,
			rfc(rec.GetString("deleted_at")), rfc(rec.GetString("created")), rfc(rec.GetString("updated")),
			rec.GetString("source"), rec.GetString("ai_source_text"), wantAI, rec.GetString("bill"),
			"", "", rec.GetString("paid_due"), wantProject, rec.GetString("project"),
		}
		if strings.Join(r, "\x1f") != strings.Join(want, "\x1f") {
			t.Errorf("row %d =\n%q\nwant\n%q", i, r, want)
		}
		if r[8] != "" {
			trash++
		}
		if i > 0 && r[0] < rows[i-1][0] {
			t.Errorf("rows not ascending by date at %d", i)
		}
	}
	if trash != 2 || res.manifest.Counts.EntriesInTrash != 2 {
		t.Errorf("trash rows = %d, manifest %d, want 2", trash, res.manifest.Counts.EntriesInTrash)
	}
	if res.manifest.Counts.Entries != len(dbRecs) || res.sum.Entries != len(dbRecs) {
		t.Errorf("entries count = %d / %d, want %d", res.manifest.Counts.Entries, res.sum.Entries, len(dbRecs))
	}
	// The AI row keeps its two-decimal confidence and the formula guard on AI text.
	if !strings.Contains(string(res.files["ledger_entries.csv"]), ",0.80,,,,,,\r\n") {
		t.Errorf("ai_confidence not exported with two decimals")
	}
	for _, n := range []string{"'=1+1", "'+91 98", "'-x", "'@home"} {
		if !strings.Contains(string(res.files["ledger_entries.csv"]), n) {
			t.Errorf("note %q not formula-guarded", n)
		}
	}

	// categories.csv: all categories of the account, archived included, none of B's.
	cats := parseCSVFile(t, res.files["categories.csv"])
	if strings.Join(cats[0], ",") != "id,name,archived,created,monthly_budget_minor" {
		t.Fatalf("categories header = %v", cats[0])
	}
	dbCats, _ := f.app.FindAllRecords("categories", dbx.HashExp{"account": f.accountA})
	if len(cats)-1 != len(dbCats) || res.manifest.Counts.Categories != len(dbCats) {
		t.Fatalf("categories = %d, db = %d", len(cats)-1, len(dbCats))
	}
	sawArchived := false
	for _, c := range cats[1:] {
		if c[1] == "Archived Cat" && c[2] == "true" {
			sawArchived = true
		}
		if c[1] == "Account B Food" {
			t.Errorf("other account's category leaked")
		}
	}
	if !sawArchived {
		t.Errorf("archived category missing")
	}

	// Receipts are byte-identical and the manifest hashes are right.
	if res.manifest.Counts.Receipts != 2 || res.sum.Receipts != 2 {
		t.Errorf("receipts count = %d", res.manifest.Counts.Receipts)
	}
	for id, data := range receipts {
		rec, _ := f.app.FindRecordById("ledger_entries", id)
		name := "receipts/" + id + "/" + rec.GetString("receipt")
		got, ok := res.files[name]
		if !ok || !bytes.Equal(got, data) {
			t.Errorf("receipt %s missing or different", name)
		}
	}
	listed := map[string]bool{}
	for _, mf := range res.manifest.Files {
		if listed[mf.Path] {
			t.Errorf("%s listed twice", mf.Path)
		}
		listed[mf.Path] = true
		body, ok := res.files[mf.Path]
		sum := sha256.Sum256(body)
		if !ok || mf.Bytes != int64(len(body)) || mf.SHA256 != hex.EncodeToString(sum[:]) {
			t.Errorf("manifest entry for %s is wrong: %+v", mf.Path, mf)
		}
	}
	for name := range res.files {
		if name != "manifest.json" && !listed[name] {
			t.Errorf("%s is not in the manifest", name)
		}
	}
	if listed["manifest.json"] {
		t.Errorf("manifest lists itself")
	}

	// Manifest header fields.
	var latest struct {
		File string `db:"file"`
	}
	if err := f.app.DB().NewQuery("SELECT file FROM _migrations ORDER BY applied DESC, file DESC LIMIT 1").One(&latest); err != nil {
		t.Fatal(err)
	}
	m := res.manifest
	if m.FormatVersion != 7 || m.App != "nidhi-seermai" || m.Currency != "INR" || m.AppTZ != "Asia/Kolkata" ||
		m.CreatedAt != "2026-12-05T13:30:16Z" || m.SchemaVersion != latest.File || m.SchemaVersion == "" || m.SchemaVersion == "unknown" {
		t.Errorf("manifest = %+v (latest migration %q)", m, latest.File)
	}
	if len(m.MissingReceipts) != 0 {
		t.Errorf("missing receipts = %v", m.MissingReceipts)
	}
	raw := string(res.files["manifest.json"])
	if !strings.HasPrefix(raw, "{\n  \"format_version\": 7,\n  \"app\": \"nidhi-seermai\",\n  \"created_at\"") || !strings.Contains(raw, `"missing_receipts": []`) {
		t.Errorf("manifest key order or indentation unexpected:\n%s", raw[:min(200, len(raw))])
	}
	if !strings.Contains(string(res.files["README.txt"]), "NOT encrypted") ||
		!strings.Contains(string(res.files["README.txt"]), "pb_data") ||
		!strings.Contains(string(res.files["README.txt"]), "tags.csv") ||
		!strings.Contains(string(res.files["README.txt"]), "saved_filters.csv") ||
		!strings.Contains(string(res.files["README.txt"]), "paid_due") ||
		!strings.Contains(string(res.files["README.txt"]), "Manifest format version: 7") ||
		!strings.Contains(string(res.files["README.txt"]), "projects.csv") ||
		!strings.Contains(string(res.files["README.txt"]), "project_id") {
		t.Errorf("README missing required statements:\n%s", res.files["README.txt"])
	}

	// Nothing from the other account.
	for name, body := range res.files {
		if bytes.Contains(body, []byte("SECRET-B")) {
			t.Errorf("%s contains another account's data", name)
		}
	}
}

func TestBackupHasNoCredentials(t *testing.T) {
	f := newFixture(t, csvFixedNow)
	seedBackupAccount(t, f)
	user, err := f.app.FindRecordById("users", f.userA)
	if err != nil {
		t.Fatal(err)
	}
	token, err := user.NewAuthToken()
	if err != nil {
		t.Fatal(err)
	}
	secrets := []string{
		user.Email(), "example.invalid", user.GetString("password"), user.GetString("tokenKey"), token,
		"user-test-password", "admin-test-password", "admin@",
	}
	res := runBackup(t, f, f.accountA)
	for name, body := range res.files {
		for _, s := range secrets {
			if s != "" && bytes.Contains(body, []byte(s)) {
				t.Errorf("%s contains %q", name, s)
			}
		}
	}
	if bytes.Contains(res.raw, []byte(user.Email())) {
		t.Errorf("raw zip contains the e-mail address")
	}
}

func TestBackupMissingReceiptIsSkippedAndListed(t *testing.T) {
	f := newFixture(t, csvFixedNow)
	e := storeReceipt(t, f, f.accountA, f.userA, "2026-12-03", "gone", makeSolidPNG(t, 20, 20, color.NRGBA{R: 1, G: 2, B: 3, A: 255}))
	keep := storeReceipt(t, f, f.accountA, f.userA, "2026-12-02", "kept", makeSolidPNG(t, 24, 24, color.NRGBA{R: 4, G: 5, B: 6, A: 255}))
	key := fileKey(t, f, e.ID)
	fsys, err := f.app.NewFilesystem()
	if err != nil {
		t.Fatal(err)
	}
	if err := fsys.Delete(key); err != nil {
		t.Fatal(err)
	}
	_ = fsys.Close()
	rec, _ := f.app.FindRecordById("ledger_entries", e.ID)

	res := runBackup(t, f, f.accountA)
	if res.manifest.Counts.Receipts != 1 || len(res.manifest.MissingReceipts) != 1 ||
		res.manifest.MissingReceipts[0].EntryID != e.ID || res.manifest.MissingReceipts[0].StoredName != rec.GetString("receipt") {
		t.Fatalf("manifest = %+v", res.manifest)
	}
	if len(res.sum.MissingReceipts) != 1 {
		t.Errorf("summary missing = %v", res.sum.MissingReceipts)
	}
	krec, _ := f.app.FindRecordById("ledger_entries", keep.ID)
	if _, ok := res.files["receipts/"+keep.ID+"/"+krec.GetString("receipt")]; !ok {
		t.Errorf("the other receipt is missing from the zip")
	}
	if res.manifest.Counts.Entries != 2 {
		t.Errorf("entries = %d", res.manifest.Counts.Entries)
	}
}

func TestBackupEmptyAccount(t *testing.T) {
	f := newFixture(t, csvFixedNow)
	acc, _ := newEmptyAccount(t, f)
	res := runBackup(t, f, acc)
	if len(res.order) != 8 {
		t.Fatalf("order = %v", res.order)
	}
	if got := string(res.files["ledger_entries.csv"]); got != bom+strings.Join(ledger.BackupEntriesHeader, ",")+"\r\n" {
		t.Errorf("entries csv = %q", got)
	}
	if got := string(res.files["categories.csv"]); got != bom+"id,name,archived,created,monthly_budget_minor\r\n" {
		t.Errorf("categories csv = %q", got)
	}
	if got := string(res.files["tags.csv"]); got != bom+"id,name,created\r\n" {
		t.Errorf("tags csv = %q", got)
	}
	if got := string(res.files["recurring_bills.csv"]); got != bom+strings.Join(ledger.BackupBillsHeader, ",")+"\r\n" {
		t.Errorf("recurring_bills csv = %q", got)
	}
	if got := string(res.files["projects.csv"]); got != bom+"id,name,start,end,budget_minor,status,created\r\n" {
		t.Errorf("projects csv = %q", got)
	}
	if got := string(res.files["saved_filters.csv"]); got != bom+strings.Join(ledger.BackupSavedFiltersHeader, ",")+"\r\n" {
		t.Errorf("saved_filters csv = %q", got)
	}
	if res.manifest.Counts != (testManifest{}).Counts || len(res.manifest.Files) != 7 {
		t.Errorf("manifest = %+v", res.manifest)
	}
}

func bulkEntries(t *testing.T, f fixture, n int) {
	t.Helper()
	col, _ := f.app.FindCollectionByNameOrId("ledger_entries")
	err := f.app.RunInTransaction(func(tx core.App) error {
		for i := 0; i < n; i++ {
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
		t.Fatal(err)
	}
}

func TestBackupStreamsAcrossBatches(t *testing.T) {
	f := newFixture(t, nil)
	bulkEntries(t, f, 1200)
	res := runBackup(t, f, f.accountA)
	rows := parseCSVFile(t, res.files["ledger_entries.csv"])[1:]
	if len(rows) != 1200 || res.manifest.Counts.Entries != 1200 {
		t.Fatalf("rows = %d, manifest = %d", len(rows), res.manifest.Counts.Entries)
	}
	seen := map[string]bool{}
	for i, r := range rows {
		if seen[r[5]] {
			t.Fatalf("duplicate id across batches: %s", r[5])
		}
		seen[r[5]] = true
		if i > 0 && r[0] < rows[i-1][0] {
			t.Fatalf("not ascending at row %d", i)
		}
	}
}

type cancelAfter struct {
	n      int
	cancel context.CancelFunc
	total  int
}

func (c *cancelAfter) Write(p []byte) (int, error) {
	c.total += len(p)
	if c.total > c.n {
		c.cancel()
	}
	return len(p), nil
}

func TestBackupCancellationStopsWork(t *testing.T) {
	f := newFixture(t, nil)
	bulkEntries(t, f, 1200)

	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := f.svc.BackupZip(ctx, f.accountA, ledger.BackupMeta{}, io.Discard); !errors.Is(err, context.Canceled) {
		t.Fatalf("pre-cancelled err = %v", err)
	}

	var full bytes.Buffer
	if _, err := f.svc.BackupZip(context.Background(), f.accountA, ledger.BackupMeta{}, &full); err != nil {
		t.Fatal(err)
	}
	ctx2, cancel2 := context.WithCancel(context.Background())
	defer cancel2()
	w := &cancelAfter{n: 2000, cancel: cancel2}
	_, err := f.svc.BackupZip(ctx2, f.accountA, ledger.BackupMeta{}, w)
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("mid-stream cancel err = %v", err)
	}
	if w.total >= full.Len() {
		t.Errorf("cancelled backup wrote %d bytes, a full one writes %d", w.total, full.Len())
	}
}

func TestCountBackup(t *testing.T) {
	f := newFixture(t, csvFixedNow)
	seedBackupAccount(t, f)
	got, err := f.svc.CountBackup(context.Background(), f.accountA)
	if err != nil {
		t.Fatal(err)
	}
	res := runBackup(t, f, f.accountA)
	if got.Entries != res.manifest.Counts.Entries || got.EntriesInTrash != res.manifest.Counts.EntriesInTrash ||
		got.Categories != res.manifest.Counts.Categories || got.Tags != res.manifest.Counts.Tags ||
		got.Receipts != res.manifest.Counts.Receipts || got.Bills != res.manifest.Counts.Bills ||
		got.SavedFilters != res.manifest.Counts.SavedFilters || got.Projects != res.manifest.Counts.Projects {
		t.Errorf("CountBackup = %+v, manifest = %+v", got, res.manifest.Counts)
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := f.svc.CountBackup(ctx, f.accountA); err == nil {
		t.Errorf("CountBackup ignored cancelled context")
	}
}

// --- B5a: recurring bills in the backup ----------------------------------------

var ist = time.FixedZone("IST", 5*3600+1800)

func mustBill(t *testing.T, f fixture, account, category, name string, minor int, cycle string, due time.Time, active bool, note string) *core.Record {
	t.Helper()
	col, err := f.app.FindCollectionByNameOrId("recurring_bills")
	if err != nil {
		t.Fatal(err)
	}
	rec := core.NewRecord(col)
	rec.Set("account", account)
	rec.Set("name", name)
	rec.Set("amount_minor", minor)
	rec.Set("category", category)
	rec.Set("payment_method", "upi")
	rec.Set("cycle", cycle)
	rec.Set("due_date", due)
	rec.Set("anchor_day", due.Day())
	rec.Set("active", active)
	rec.Set("note", note)
	if err := f.app.Save(rec); err != nil {
		t.Fatalf("save bill: %v", err)
	}
	return rec
}

func seedBills(t *testing.T, f fixture) (rent, quarterly, deleted *core.Record) {
	t.Helper()
	rent = mustBill(t, f, f.accountA, f.foodCatA, "Rent =cmd", 123456, "monthly", time.Date(2026, 12, 10, 0, 0, 0, 0, ist), true, "+note")
	quarterly = mustBill(t, f, f.accountA, f.archCatA, "-Insurance", 250000, "quarterly", time.Date(2027, 1, 1, 0, 0, 0, 0, ist), false, "@x")
	deleted = mustBill(t, f, f.accountA, f.otherCatA, "Old plan", 99, "once", time.Date(2026, 3, 31, 0, 0, 0, 0, ist), true, "")
	deleted.Set("deleted_at", time.Date(2026, 4, 1, 9, 0, 0, 0, time.UTC))
	if err := f.app.Save(deleted); err != nil {
		t.Fatal(err)
	}
	// Another account's bill must never appear.
	mustBill(t, f, f.accountB, f.catB, "SECRET-B-BILL", 500, "monthly", time.Date(2026, 12, 2, 0, 0, 0, 0, ist), true, "")
	return rent, quarterly, deleted
}

func TestBackupBillsCSV(t *testing.T) {
	f := newFixture(t, csvFixedNow)
	rent, quarterly, deleted := seedBills(t, f)
	// A category name that starts with a formula character (archived as well).
	cat, _ := f.app.FindRecordById("categories", f.archCatA)
	cat.Set("name", "=Archived Cat")
	if err := f.app.Save(cat); err != nil {
		t.Fatal(err)
	}
	billProj, err := f.svc.CreateProject(context.Background(), f.accountA, ledger.ProjectInput{Name: "Bill Default Project"})
	if err != nil {
		t.Fatal(err)
	}
	rent.Set("project", billProj.ID)
	// Default tags (NS-070): two on the rent bill (stored in reverse order), none
	// on the quarterly one, and one formula-looking name on the deleted bill.
	mustTag := func(name string) string {
		tg, err := f.svc.CreateTag(context.Background(), f.accountA, name)
		if err != nil {
			t.Fatal(err)
		}
		return tg.ID
	}
	rent.Set("tags", []string{mustTag("B"), mustTag("A")})
	deleted.Set("tags", []string{mustTag("=formula")})
	if err := f.app.Save(deleted); err != nil {
		t.Fatal(err)
	}
	if err := f.app.Save(rent); err != nil {
		t.Fatal(err)
	}
	res := runBackup(t, f, f.accountA)

	recs := parseCSVFile(t, res.files["recurring_bills.csv"])
	if strings.Join(recs[0], ",") != "id,name,amount,category,category_id,payment_method,cycle,due_date,anchor_day,active,note,deleted_at,created,updated,project_id,tags" {
		t.Fatalf("header = %v", recs[0])
	}
	if strings.Join(recs[0], ",") != strings.Join(ledger.BackupBillsHeader, ",") {
		t.Fatalf("header differs from BackupBillsHeader")
	}
	rows := recs[1:]
	if len(rows) != 3 {
		t.Fatalf("rows = %d, want 3 (deleted one included)", len(rows))
	}
	byID := map[string][]string{}
	for _, r := range rows {
		if len(r) != 16 {
			t.Fatalf("row width = %d", len(r))
		}
		byID[r[0]] = r
	}
	r := byID[rent.Id]
	if r[1] != "Rent =cmd" {
		t.Errorf("name = %q", r[1])
	}
	if r[2] != "1234.56" || r[3] != "Food & Dining" || r[4] != f.foodCatA || r[5] != "upi" || r[6] != "monthly" ||
		r[7] != "2026-12-10" || r[8] != "10" || r[9] != "true" || r[11] != "" {
		t.Errorf("rent row = %q", r)
	}
	if !strings.HasPrefix(r[10], "'") {
		t.Errorf("note %q is not formula-safe", r[10])
	}
	if r[14] != billProj.ID {
		t.Errorf("rent project_id = %q, want %q", r[14], billProj.ID)
	}
	if byID[quarterly.Id][14] != "" || byID[deleted.Id][14] != "" {
		t.Errorf("bills without a default project have project_id %q / %q", byID[quarterly.Id][14], byID[deleted.Id][14])
	}
	// tags is the last column: names joined by "; " in the order of the entries
	// file, formula-safe, empty when none, kept on a deleted bill.
	if r[15] != "A; B" {
		t.Errorf("rent tags = %q, want %q", r[15], "A; B")
	}
	if got := byID[quarterly.Id][15]; got != "" {
		t.Errorf("quarterly tags = %q, want empty", got)
	}
	if got := byID[deleted.Id][15]; got != "'=formula" {
		t.Errorf("deleted bill tags = %q, want %q", got, "'=formula")
	}
	q := byID[quarterly.Id]
	if q[2] != "2500.00" || q[6] != "quarterly" || q[7] != "2027-01-01" || q[9] != "false" {
		t.Errorf("quarterly row = %q", q)
	}
	// Archived category still exports with its name; leading - is formula-safe.
	if q[3] != "'=Archived Cat" || q[4] != f.archCatA {
		t.Errorf("archived category cells = %q %q", q[3], q[4])
	}
	if !strings.HasPrefix(q[1], "'") || !strings.HasPrefix(q[10], "'") {
		t.Errorf("quarterly name/note not formula-safe: %q %q", q[1], q[10])
	}
	// The manifest checksum covers the new column.
	var manifestHash string
	for _, mf := range res.manifest.Files {
		if mf.Path == "recurring_bills.csv" {
			manifestHash = mf.SHA256
		}
	}
	sumBytes := sha256.Sum256(res.files["recurring_bills.csv"])
	if manifestHash != hex.EncodeToString(sumBytes[:]) {
		t.Errorf("manifest sha256 for recurring_bills.csv = %q, want %x", manifestHash, sumBytes)
	}
	if res.manifest.FormatVersion != 7 {
		t.Errorf("format_version = %d, want 7", res.manifest.FormatVersion)
	}
	d := byID[deleted.Id]
	if d[2] != "0.99" || d[11] != "2026-04-01T09:00:00Z" || d[7] != "2026-03-31" {
		t.Errorf("deleted row = %q", d)
	}
	// Order: created then id.
	for i := 1; i < len(rows); i++ {
		if rows[i-1][12] > rows[i][12] {
			t.Errorf("rows not ordered by created: %v", rows)
		}
	}
	if strings.Contains(string(res.files["recurring_bills.csv"]), "SECRET-B-BILL") {
		t.Errorf("another account's bill is in the zip")
	}
	// Manifest.
	if res.manifest.Counts.Bills != 3 || res.sum.Bills != 3 || res.manifest.FormatVersion != 7 {
		t.Errorf("manifest = %+v", res.manifest)
	}
	found := false
	for _, mf := range res.manifest.Files {
		if mf.Path == "recurring_bills.csv" {
			found = true
			sum := sha256.Sum256(res.files[mf.Path])
			if mf.Bytes != int64(len(res.files[mf.Path])) || mf.SHA256 != hex.EncodeToString(sum[:]) {
				t.Errorf("manifest entry = %+v", mf)
			}
		}
	}
	if !found {
		t.Errorf("recurring_bills.csv not in the manifest")
	}
	if !strings.Contains(string(res.files["README.txt"]), "recurring_bills.csv") || !strings.Contains(string(res.files["README.txt"]), "bill_id") {
		t.Errorf("README does not mention the bills")
	}
	got, err := f.svc.CountBackup(context.Background(), f.accountA)
	if err != nil || got.Bills != 3 {
		t.Errorf("CountBackup = %+v, %v", got, err)
	}
	if other, _ := f.svc.CountBackup(context.Background(), f.accountB); other.Bills != 1 {
		t.Errorf("account B CountBackup bills = %d", other.Bills)
	}
}

func TestBackupEntriesBillIDColumn(t *testing.T) {
	f := newFixture(t, csvFixedNow)
	rent, _, _ := seedBills(t, f)
	paid := mustCreate(t, f, f.accountA, f.userA, ledger.Input{Amount: "1234.56", CategoryID: f.foodCatA, OccurredOn: "2026-12-04", Note: "paid"})
	free := mustCreate(t, f, f.accountA, f.userA, ledger.Input{Amount: "10", CategoryID: f.foodCatA, OccurredOn: "2026-12-03", Note: "free"})
	rec, _ := f.app.FindRecordById("ledger_entries", paid.ID)
	rec.Set("bill", rent.Id)
	if err := f.app.Save(rec); err != nil {
		t.Fatal(err)
	}
	res := runBackup(t, f, f.accountA)
	recs := parseCSVFile(t, res.files["ledger_entries.csv"])
	hdr := recs[0]
	if hdr[len(hdr)-6] != "bill_id" || hdr[len(hdr)-5] != "tags" || hdr[len(hdr)-4] != "tag_ids" || hdr[len(hdr)-3] != "paid_due" ||
		hdr[len(hdr)-2] != "project" || hdr[len(hdr)-1] != "project_id" ||
		strings.Join(hdr[:5], ",") != "date,amount,category,payment_method,note" {
		t.Fatalf("header = %v", hdr)
	}
	idCol := -1
	billCol := len(hdr) - 6
	for i, h := range hdr {
		if h == "id" {
			idCol = i
		}
	}
	seen := 0
	for _, r := range recs[1:] {
		if len(r) != len(hdr) {
			t.Fatalf("row width = %d", len(r))
		}
		switch r[idCol] {
		case paid.ID:
			seen++
			if r[billCol] != rent.Id {
				t.Errorf("paid bill_id = %q, want %q", r[billCol], rent.Id)
			}
		case free.ID:
			seen++
			if r[billCol] != "" {
				t.Errorf("unlinked bill_id = %q", r[billCol])
			}
		}
	}
	if seen != 2 {
		t.Fatalf("saw %d of the 2 entries", seen)
	}
	// The plain export keeps its own header.
	plain, _ := exportString(t, f, f.accountA, ledger.ExportFilter{Month: "all"})
	if strings.Contains(strings.SplitN(plain, "\r\n", 2)[0], "bill") {
		t.Errorf("plain export header changed: %q", plain[:80])
	}
}

func TestBackupEntriesCSVStillImports(t *testing.T) {
	f := newFixture(t, csvFixedNow)
	rent, _, _ := seedBills(t, f)
	e := mustCreate(t, f, f.accountA, f.userA, ledger.Input{Amount: "1234.56", CategoryID: f.foodCatA, OccurredOn: "2026-12-04", PaymentMethod: "upi", Note: "paid"})
	rec, _ := f.app.FindRecordById("ledger_entries", e.ID)
	rec.Set("bill", rent.Id)
	if err := f.app.Save(rec); err != nil {
		t.Fatal(err)
	}
	mustCreate(t, f, f.accountA, f.userA, ledger.Input{Amount: "75", CategoryID: f.otherCatA, OccurredOn: "2026-11-30", PaymentMethod: "cash", Note: "plain"})
	res := runBackup(t, f, f.accountA)
	full := string(res.files["ledger_entries.csv"])

	// The same rows with only the five import columns (what the file looked like before).
	recs := parseCSVFile(t, res.files["ledger_entries.csv"])
	var buf bytes.Buffer
	w := csv.NewWriter(&buf)
	w.UseCRLF = true
	for _, r := range recs {
		_ = w.Write(r[:5])
	}
	w.Flush()
	five := bom + buf.String()

	acc, user := newEmptyAccount(t, f, "Food & Dining", "Other")
	pvFive := previewOf(t, f, acc, five)
	rFive, err := f.svc.ImportCSV(context.Background(), acc, user, strings.NewReader(five), false)
	if err != nil {
		t.Fatal(err)
	}
	// Empty the account again so the full file meets the same starting state.
	if _, err := f.app.DB().NewQuery("DELETE FROM ledger_entries WHERE account = {:a}").Bind(dbx.Params{"a": acc}).Execute(); err != nil {
		t.Fatal(err)
	}
	pvFull := previewOf(t, f, acc, full)
	if pvFull.OK == 0 || !reflect.DeepEqual(pvFull, pvFive) {
		t.Fatalf("preview differs: full %+v, five %+v", pvFull, pvFive)
	}
	rFull, err := f.svc.ImportCSV(context.Background(), acc, user, strings.NewReader(full), false)
	if err != nil {
		t.Fatal(err)
	}
	if rFull != rFive || rFull.Created == 0 {
		t.Errorf("import result differs: full %+v, five %+v", rFull, rFive)
	}
}

func TestBackupBillsCancellation(t *testing.T) {
	f := newFixture(t, csvFixedNow)
	seedBills(t, f)
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := f.svc.BackupZip(ctx, f.accountA, ledger.BackupMeta{}, io.Discard); !errors.Is(err, context.Canceled) {
		t.Fatalf("err = %v", err)
	}
}

func TestBackupTagsCSVAndEntryColumns(t *testing.T) {
	f := newFixture(t, csvFixedNow)

	// Create tags out of alphabetical order, including a formula-like name, and a foreign tag in account B.
	tZebra, err := f.svc.CreateTag(context.Background(), f.accountA, "zebra")
	if err != nil {
		t.Fatal(err)
	}
	tAlpha, err := f.svc.CreateTag(context.Background(), f.accountA, "Alpha")
	if err != nil {
		t.Fatal(err)
	}
	tFormula, err := f.svc.CreateTag(context.Background(), f.accountA, "=tag")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f.svc.CreateTag(context.Background(), f.accountB, "SECRET-B-TAG"); err != nil {
		t.Fatal(err)
	}

	active := mustCreate(t, f, f.accountA, f.userA, ledger.Input{
		Amount: "100", CategoryID: f.foodCatA, OccurredOn: "2026-12-04", Note: "active tagged",
		Tags: []string{"zebra", "=tag", "Alpha"},
	})
	trashed := mustCreate(t, f, f.accountA, f.userA, ledger.Input{
		Amount: "200", CategoryID: f.foodCatA, OccurredOn: "2026-12-03", Note: "trashed tagged",
		Tags: []string{"zebra", "Alpha"},
	})
	if _, err := f.svc.SoftDelete(context.Background(), f.accountA, trashed.ID); err != nil {
		t.Fatal(err)
	}
	untagged := mustCreate(t, f, f.accountA, f.userA, ledger.Input{
		Amount: "50", CategoryID: f.otherCatA, OccurredOn: "2026-12-02", Note: "untagged",
	})
	mustCreate(t, f, f.accountB, f.userB, ledger.Input{
		Amount: "99", CategoryID: f.catB, OccurredOn: "2026-12-04", Note: "B tagged",
		Tags: []string{"SECRET-B-TAG"},
	})

	res := runBackup(t, f, f.accountA)

	// Manifest format_version 7, counts.tags, and tags.csv checksum.
	if res.manifest.FormatVersion != 7 || res.manifest.Counts.Tags != 3 || res.sum.Tags != 3 {
		t.Fatalf("manifest = %+v, sum = %+v", res.manifest, res.sum)
	}
	cnt, err := f.svc.CountBackup(context.Background(), f.accountA)
	if err != nil || cnt.Tags != 3 {
		t.Fatalf("CountBackup = %+v, err=%v", cnt, err)
	}
	if cntB, err := f.svc.CountBackup(context.Background(), f.accountB); err != nil || cntB.Tags != 1 {
		t.Fatalf("account B CountBackup = %+v, err=%v", cntB, err)
	}
	foundTagsManifest := false
	for _, mf := range res.manifest.Files {
		if mf.Path == "tags.csv" {
			foundTagsManifest = true
			sum := sha256.Sum256(res.files[mf.Path])
			if mf.Bytes != int64(len(res.files[mf.Path])) || mf.SHA256 != hex.EncodeToString(sum[:]) {
				t.Errorf("tags.csv manifest entry wrong: %+v", mf)
			}
		}
	}
	if !foundTagsManifest {
		t.Errorf("tags.csv missing from manifest.Files")
	}

	// tags.csv: header, ordered by folded name then id, formula-escaped, no account B tag.
	tagRecs := parseCSVFile(t, res.files["tags.csv"])
	if strings.Join(tagRecs[0], ",") != "id,name,created" {
		t.Fatalf("tags.csv header = %v", tagRecs[0])
	}
	if len(tagRecs) != 4 {
		t.Fatalf("tags.csv rows = %d, want 3 + header", len(tagRecs))
	}
	wantOrder := []struct {
		id   string
		name string
	}{
		{tFormula.ID, "'=tag"},
		{tAlpha.ID, "Alpha"},
		{tZebra.ID, "zebra"},
	}
	for i, w := range wantOrder {
		r := tagRecs[i+1]
		if r[0] != w.id || r[1] != w.name || r[2] == "" {
			t.Errorf("tags.csv row %d = %v, want id=%s name=%s non-empty created", i, r, w.id, w.name)
		}
	}
	if strings.Contains(string(res.files["tags.csv"]), "SECRET-B-TAG") {
		t.Errorf("tags.csv leaked foreign tag")
	}

	// ledger_entries.csv: tags, tag_ids, and paid_due appended last, sorted identically, trashed kept.
	entryRecs := parseCSVFile(t, res.files["ledger_entries.csv"])
	hdr := entryRecs[0]
	if hdr[len(hdr)-5] != "tags" || hdr[len(hdr)-4] != "tag_ids" || hdr[len(hdr)-3] != "paid_due" ||
		hdr[len(hdr)-2] != "project" || hdr[len(hdr)-1] != "project_id" {
		t.Fatalf("ledger_entries.csv tail headers = %v", hdr)
	}
	byID := map[string][]string{}
	for _, r := range entryRecs[1:] {
		byID[r[5]] = r
	}
	aRow := byID[active.ID]
	if aRow[15] != "'=tag; Alpha; zebra" || aRow[16] != tFormula.ID+"; "+tAlpha.ID+"; "+tZebra.ID {
		t.Errorf("active entry tags=%q tag_ids=%q", aRow[15], aRow[16])
	}
	tRow := byID[trashed.ID]
	if tRow[15] != "Alpha; zebra" || tRow[16] != tAlpha.ID+"; "+tZebra.ID {
		t.Errorf("trashed entry tags=%q tag_ids=%q", tRow[15], tRow[16])
	}
	uRow := byID[untagged.ID]
	if uRow[15] != "" || uRow[16] != "" {
		t.Errorf("untagged entry tags=%q tag_ids=%q", uRow[15], uRow[16])
	}
}

func TestBackupSavedFiltersCSVAndPaidDue(t *testing.T) {
	f := newFixture(t, csvFixedNow)
	ctx := context.Background()

	tagOffice, err := f.svc.CreateTag(ctx, f.accountA, "office")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f.svc.CreateTag(ctx, f.accountB, "secret-tag"); err != nil {
		t.Fatal(err)
	}

	// Create saved filters out of alphabetical order, with formula-like name/query, and one on account B.
	sfZebra, err := f.svc.CreateSavedFilter(ctx, f.accountA, ledger.SavedFilterInput{
		Name:       "Zebra range",
		Period:     ledger.PeriodRange,
		FromDate:   "2026-10-01",
		ToDate:     "2026-12-05",
		CategoryID: f.foodCatA,
		TagID:      tagOffice.ID,
		Query:      "+lunch",
	})
	if err != nil {
		t.Fatal(err)
	}
	sfAlpha, err := f.svc.CreateSavedFilter(ctx, f.accountA, ledger.SavedFilterInput{
		Name:   "alpha month",
		Period: ledger.PeriodThisMonth,
	})
	if err != nil {
		t.Fatal(err)
	}
	sfFormula, err := f.svc.CreateSavedFilter(ctx, f.accountA, ledger.SavedFilterInput{
		Name:   "=formula",
		Period: ledger.PeriodLast90,
		Query:  "-discount",
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f.svc.CreateSavedFilter(ctx, f.accountB, ledger.SavedFilterInput{
		Name:   "SECRET-B-FILTER",
		Period: ledger.PeriodThisYear,
	}); err != nil {
		t.Fatal(err)
	}

	// Entries: active paid_due, active unlinked, and trashed with cleared paid_due.
	rent, _, _ := seedBills(t, f)
	paid, err := f.svc.Create(ctx, f.accountA, f.userA, ledger.Input{
		Amount:     "1234.56",
		CategoryID: f.foodCatA,
		OccurredOn: "2026-12-04",
		Note:       "paid bill",
		BillID:     rent.Id,
		PaidDue:    "2026-11-10",
		Tags:       []string{"office"},
	})
	if err != nil {
		t.Fatal(err)
	}
	plain := mustCreate(t, f, f.accountA, f.userA, ledger.Input{
		Amount:     "50",
		CategoryID: f.otherCatA,
		OccurredOn: "2026-12-03",
		Note:       "plain",
	})
	trashed, err := f.svc.Create(ctx, f.accountA, f.userA, ledger.Input{
		Amount:     "200",
		CategoryID: f.foodCatA,
		OccurredOn: "2026-12-02",
		Note:       "trashed bill",
		BillID:     rent.Id,
		PaidDue:    "2026-10-10",
		Tags:       []string{"office"},
	})
	if err != nil {
		t.Fatal(err)
	}
	// Simulate Undo payment clearing bill and paid_due on soft delete, keeping tags.
	tRec, err := f.app.FindRecordById("ledger_entries", trashed.ID)
	if err != nil {
		t.Fatal(err)
	}
	tRec.Set("deleted_at", "2026-12-05 10:00:00.000Z")
	tRec.Set("bill", "")
	tRec.Set("paid_due", "")
	if err := f.app.Save(tRec); err != nil {
		t.Fatal(err)
	}

	res := runBackup(t, f, f.accountA)

	// Manifest counts, format version 7, and saved_filters.csv checksum.
	if res.manifest.FormatVersion != 7 || res.manifest.Counts.SavedFilters != 3 || res.sum.SavedFilters != 3 {
		t.Fatalf("manifest = %+v, sum = %+v", res.manifest, res.sum)
	}
	cnt, err := f.svc.CountBackup(ctx, f.accountA)
	if err != nil || cnt.SavedFilters != 3 {
		t.Fatalf("CountBackup = %+v, err=%v", cnt, err)
	}
	if cntB, err := f.svc.CountBackup(ctx, f.accountB); err != nil || cntB.SavedFilters != 1 {
		t.Fatalf("account B CountBackup = %+v, err=%v", cntB, err)
	}
	foundSF := false
	for _, mf := range res.manifest.Files {
		if mf.Path == "saved_filters.csv" {
			foundSF = true
			sum := sha256.Sum256(res.files[mf.Path])
			if mf.Bytes != int64(len(res.files[mf.Path])) || mf.SHA256 != hex.EncodeToString(sum[:]) {
				t.Errorf("saved_filters.csv manifest entry wrong: %+v", mf)
			}
		}
	}
	if !foundSF {
		t.Errorf("saved_filters.csv missing from manifest.Files")
	}

	// saved_filters.csv: header, foldName then id order, escapeCell, RFC 3339 created, no account B filters.
	sfRecs := parseCSVFile(t, res.files["saved_filters.csv"])
	if strings.Join(sfRecs[0], ",") != "id,name,period,from_date,to_date,category,tag,q,created,min_amount_minor,max_amount_minor" {
		t.Fatalf("saved_filters.csv header = %v", sfRecs[0])
	}
	if len(sfRecs) != 4 {
		t.Fatalf("saved_filters.csv rows = %d, want 4", len(sfRecs))
	}
	wantRows := [][]string{
		{sfFormula.ID, "'=formula", "last_90", "", "", "", "", "'-discount"},
		{sfAlpha.ID, "alpha month", "this_month", "", "", "", "", ""},
		{sfZebra.ID, "Zebra range", "range", "2026-10-01", "2026-12-05", f.foodCatA, tagOffice.ID, "'+lunch"},
	}
	for i, w := range wantRows {
		r := sfRecs[i+1]
		if len(r) != 11 {
			t.Fatalf("saved_filters.csv row %d width = %d", i, len(r))
		}
		for col := range w {
			if r[col] != w[col] {
				t.Errorf("row %d col %d = %q, want %q", i, col, r[col], w[col])
			}
		}
		if _, err := time.Parse(time.RFC3339, r[8]); err != nil {
			t.Errorf("row %d created %q not RFC3339: %v", i, r[8], err)
		}
		if r[9] != "" || r[10] != "" {
			t.Errorf("row %d amounts = (%q, %q), want empty", i, r[9], r[10])
		}
	}
	if strings.Contains(string(res.files["saved_filters.csv"]), "SECRET-B-FILTER") {
		t.Errorf("saved_filters.csv leaked foreign filter")
	}

	// ledger_entries.csv: paid_due last, round-trips for paid entry, empty for unlinked and trashed entries, trash keeps columns.
	entryRecs := parseCSVFile(t, res.files["ledger_entries.csv"])
	hdr := entryRecs[0]
	if hdr[len(hdr)-3] != "paid_due" || hdr[len(hdr)-2] != "project" || hdr[len(hdr)-1] != "project_id" {
		t.Fatalf("last columns = %q, want paid_due, project, project_id", hdr[len(hdr)-3:])
	}
	byID := map[string][]string{}
	for _, r := range entryRecs[1:] {
		if len(r) != len(hdr) {
			t.Fatalf("row width = %d, want %d", len(r), len(hdr))
		}
		byID[r[5]] = r
	}
	if got := byID[paid.ID]; got[14] != rent.Id || got[15] != "office" || got[16] != tagOffice.ID || got[17] != "2026-11-10" {
		t.Errorf("paid row tail = %q", got[14:])
	}
	if got := byID[plain.ID]; got[14] != "" || got[17] != "" {
		t.Errorf("plain row bill=%q paid_due=%q", got[14], got[17])
	}
	if got := byID[trashed.ID]; got[8] == "" || got[14] != "" || got[15] != "office" || got[16] != tagOffice.ID || got[17] != "" {
		t.Errorf("trashed row = %q", got)
	}
}

// --- NS-059: projects in the backup (format 5) -----------------------------------

func TestBackupProjectsCSVAndEntryColumns(t *testing.T) {
	ctx := context.Background()
	f := newFixture(t, csvFixedNow)
	open, err := f.svc.CreateProject(ctx, f.accountA, ledger.ProjectInput{Name: "Kitchen Reno", Start: "2026-11-01", End: "2027-01-31", Budget: "50000"})
	if err != nil {
		t.Fatal(err)
	}
	evil, err := f.svc.CreateProject(ctx, f.accountA, ledger.ProjectInput{Name: "=HYPERLINK(1)"})
	if err != nil {
		t.Fatal(err)
	}
	closed, err := f.svc.CreateProject(ctx, f.accountA, ledger.ProjectInput{Name: "Old Trip"})
	if err != nil {
		t.Fatal(err)
	}
	inOpen := mustCreate(t, f, f.accountA, f.userA, ledger.Input{Amount: "100", CategoryID: f.foodCatA, OccurredOn: "2026-12-01", Note: "in open", ProjectID: open.ID})
	inClosed := mustCreate(t, f, f.accountA, f.userA, ledger.Input{Amount: "200", CategoryID: f.foodCatA, OccurredOn: "2026-12-02", Note: "in closed", ProjectID: closed.ID})
	inEvil := mustCreate(t, f, f.accountA, f.userA, ledger.Input{Amount: "300", CategoryID: f.foodCatA, OccurredOn: "2026-12-03", Note: "in evil", ProjectID: evil.ID})
	plain := mustCreate(t, f, f.accountA, f.userA, ledger.Input{Amount: "400", CategoryID: f.foodCatA, OccurredOn: "2026-12-04", Note: "no project"})
	trashed := mustCreate(t, f, f.accountA, f.userA, ledger.Input{Amount: "500", CategoryID: f.foodCatA, OccurredOn: "2026-12-05", Note: "trashed", ProjectID: open.ID})
	if _, err := f.svc.CloseProject(ctx, f.accountA, closed.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := f.svc.SoftDelete(ctx, f.accountA, trashed.ID); err != nil {
		t.Fatal(err)
	}
	// Another account's project and entry never appear.
	foreign, err := f.svc.CreateProject(ctx, f.accountB, ledger.ProjectInput{Name: "SECRET-B-PROJECT"})
	if err != nil {
		t.Fatal(err)
	}
	mustCreate(t, f, f.accountB, f.userB, ledger.Input{Amount: "5", CategoryID: f.catB, OccurredOn: "2026-12-04", Note: "SECRET-B", ProjectID: foreign.ID})

	res := runBackup(t, f, f.accountA)

	// Exact headers and column order of the three changed files.
	const wantEntriesHeader = "date,amount,category,payment_method,note,id,category_id,receipt,deleted_at,created,updated,source,ai_source_text,ai_confidence,bill_id,tags,tag_ids,paid_due,project,project_id"
	const wantBillsHeader = "id,name,amount,category,category_id,payment_method,cycle,due_date,anchor_day,active,note,deleted_at,created,updated,project_id,tags"
	const wantProjectsHeader = "id,name,start,end,budget_minor,status,created"
	for file, want := range map[string]string{
		"ledger_entries.csv":  wantEntriesHeader,
		"recurring_bills.csv": wantBillsHeader,
		"projects.csv":        wantProjectsHeader,
	} {
		if got := strings.Join(parseCSVFile(t, res.files[file])[0], ","); got != want {
			t.Errorf("%s header =\n%s\nwant\n%s", file, got, want)
		}
	}
	if got := strings.Join(ledger.BackupProjectsHeader, ","); got != wantProjectsHeader {
		t.Errorf("BackupProjectsHeader = %s", got)
	}

	// projects.csv: all projects of the account, closed included, formula-safe names.
	projRecs := parseCSVFile(t, res.files["projects.csv"])
	if len(projRecs) != 4 {
		t.Fatalf("projects.csv has %d data rows, want 3: %v", len(projRecs)-1, projRecs)
	}
	byProj := map[string][]string{}
	for _, r := range projRecs[1:] {
		if len(r) != 7 {
			t.Fatalf("projects.csv row width = %d", len(r))
		}
		byProj[r[0]] = r
		if _, err := time.Parse(time.RFC3339, r[6]); err != nil {
			t.Errorf("created %q not RFC3339: %v", r[6], err)
		}
	}
	if r := byProj[open.ID]; r == nil || r[1] != "Kitchen Reno" || r[2] != "2026-11-01" || r[3] != "2027-01-31" || r[4] != "5000000" || r[5] != "open" {
		t.Errorf("open project row = %q", r)
	}
	if r := byProj[closed.ID]; r == nil || r[1] != "Old Trip" || r[2] != "" || r[3] != "" || r[4] != "" || r[5] != "closed" {
		t.Errorf("closed project row = %q", r)
	}
	if r := byProj[evil.ID]; r == nil || r[1] != "'=HYPERLINK(1)" || r[5] != "open" {
		t.Errorf("formula-named project row = %q", r)
	}
	if byProj[foreign.ID] != nil {
		t.Errorf("projects.csv leaked another account's project")
	}
	for name, body := range res.files {
		if bytes.Contains(body, []byte("SECRET-B")) {
			t.Errorf("%s contains another account's data", name)
		}
	}

	// ledger_entries.csv: project (name) and project_id are the last two columns; trash keeps its project.
	entryRecs := parseCSVFile(t, res.files["ledger_entries.csv"])
	byEntry := map[string][]string{}
	for _, r := range entryRecs[1:] {
		byEntry[r[5]] = r
	}
	for _, tc := range []struct {
		id, name, projectID string
	}{
		{inOpen.ID, "Kitchen Reno", open.ID},
		{inClosed.ID, "Old Trip", closed.ID},
		{inEvil.ID, "'=HYPERLINK(1)", evil.ID},
		{plain.ID, "", ""},
		{trashed.ID, "Kitchen Reno", open.ID},
	} {
		r := byEntry[tc.id]
		if r == nil || r[18] != tc.name || r[19] != tc.projectID {
			t.Errorf("entry %s project cells = %q, want %q / %q", tc.id, r, tc.name, tc.projectID)
		}
	}
	if byEntry[trashed.ID][8] == "" {
		t.Errorf("trashed entry has no deleted_at")
	}

	// Manifest: format 7, counts.projects, projects.csv checksum.
	if res.manifest.FormatVersion != 7 || res.manifest.Counts.Projects != 3 || res.sum.Projects != 3 {
		t.Errorf("manifest format %d, projects %d / %d", res.manifest.FormatVersion, res.manifest.Counts.Projects, res.sum.Projects)
	}
	if !strings.Contains(string(res.files["manifest.json"]), `"projects": 3`) {
		t.Errorf("manifest.json lacks counts.projects: %s", res.files["manifest.json"])
	}
	found := false
	for _, mf := range res.manifest.Files {
		if mf.Path != "projects.csv" {
			continue
		}
		found = true
		sum := sha256.Sum256(res.files["projects.csv"])
		if mf.Bytes != int64(len(res.files["projects.csv"])) || mf.SHA256 != hex.EncodeToString(sum[:]) {
			t.Errorf("manifest entry for projects.csv is wrong: %+v", mf)
		}
	}
	if !found {
		t.Errorf("projects.csv is not in the manifest")
	}
	got, err := f.svc.CountBackup(ctx, f.accountA)
	if err != nil || got.Projects != 3 {
		t.Errorf("CountBackup projects = %d, %v, want 3", got.Projects, err)
	}
	gotB, err := f.svc.CountBackup(ctx, f.accountB)
	if err != nil || gotB.Projects != 1 {
		t.Errorf("CountBackup (account B) projects = %d, %v, want 1", gotB.Projects, err)
	}
}

// A format 4 manifest (no counts.projects) still parses with the test reader.
func TestBackupFormat4ManifestStillParses(t *testing.T) {
	raw := `{"format_version": 4, "app": "nidhi-seermai", "counts": {"entries": 1, "bills": 2}, "files": [], "missing_receipts": []}`
	var m testManifest
	if err := json.Unmarshal([]byte(raw), &m); err != nil {
		t.Fatalf("format 4 manifest: %v", err)
	}
	if m.FormatVersion != 4 || m.Counts.Entries != 1 || m.Counts.Bills != 2 || m.Counts.Projects != 0 {
		t.Errorf("parsed = %+v", m)
	}
}

func TestBackupSavedFiltersAmountColumns(t *testing.T) {
	f := newFixture(t, csvFixedNow)
	ctx := context.Background()
	ptr := func(v int64) *int64 { return &v }

	for _, tc := range []struct {
		name     string
		min, max *int64
	}{
		{"a-both", ptr(50000), ptr(500000)},
		{"b-min", ptr(120000), nil},
		{"c-max", nil, ptr(25000)},
		{"d-none", nil, nil},
	} {
		if _, err := f.svc.CreateSavedFilter(ctx, f.accountA, ledger.SavedFilterInput{
			Name:     tc.name,
			Period:   ledger.PeriodThisMonth,
			MinMinor: tc.min,
			MaxMinor: tc.max,
		}); err != nil {
			t.Fatalf("create %s: %v", tc.name, err)
		}
	}

	res := runBackup(t, f, f.accountA)
	if res.manifest.FormatVersion != 7 {
		t.Fatalf("format_version = %d, want 7", res.manifest.FormatVersion)
	}
	sfRecs := parseCSVFile(t, res.files["saved_filters.csv"])
	wantHeader := []string{"id", "name", "period", "from_date", "to_date", "category", "tag", "q", "created", "min_amount_minor", "max_amount_minor"}
	if strings.Join(sfRecs[0], ",") != strings.Join(wantHeader, ",") {
		t.Fatalf("header = %v, want %v", sfRecs[0], wantHeader)
	}
	if len(sfRecs) != 5 {
		t.Fatalf("rows = %d, want 5", len(sfRecs))
	}
	wantCols := [][2]string{
		{"50000", "500000"},
		{"120000", ""},
		{"", "25000"},
		{"", ""},
	}
	for i, w := range wantCols {
		r := sfRecs[i+1]
		if len(r) != 11 {
			t.Fatalf("row %d len = %d, want 11", i, len(r))
		}
		if r[9] != w[0] || r[10] != w[1] {
			t.Errorf("row %d (%s) amount cols = (%q, %q), want (%q, %q)", i, r[1], r[9], r[10], w[0], w[1])
		}
	}

	var checked bool
	for _, mf := range res.manifest.Files {
		if mf.Path == "saved_filters.csv" {
			sum := sha256.Sum256(res.files["saved_filters.csv"])
			if mf.Bytes != int64(len(res.files["saved_filters.csv"])) || mf.SHA256 != hex.EncodeToString(sum[:]) {
				t.Errorf("manifest saved_filters.csv = %+v, mismatch", mf)
			}
			checked = true
		}
	}
	if !checked {
		t.Errorf("saved_filters.csv missing from manifest.Files")
	}
	if !strings.Contains(string(res.files["README.txt"]), "min_amount_minor") || !strings.Contains(string(res.files["README.txt"]), "max_amount_minor") {
		t.Errorf("README lacks amount columns:\n%s", res.files["README.txt"])
	}
}
