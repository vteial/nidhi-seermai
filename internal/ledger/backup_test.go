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
	"io"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/pocketbase/dbx"
	"github.com/pocketbase/pocketbase/core"

	"github.com/vteial/oorangadi/internal/ledger"
	"github.com/vteial/oorangadi/internal/money"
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
		Receipts       int `json:"receipts"`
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

func seedBackupAccount(t *testing.T, f fixture) (receipts map[string][]byte) {
	t.Helper()
	receipts = map[string][]byte{}
	ctx := context.Background()

	png1 := padded(pngHead, 300)
	png2 := append(padded(pngHead, 64), []byte("second receipt bytes")...)
	e1 := storeReceipt(t, f, f.accountA, f.userA, "2026-12-03", "with receipt", png1)
	e2 := storeReceipt(t, f, f.accountA, f.userA, "2026-12-01", "trashed receipt", png2)
	receipts[e1.ID] = png1
	receipts[e2.ID] = png2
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
		Receipt: newFile(t, append(padded(pngHead, 40), []byte("SECRET-B-RECEIPT")...), "b.png"),
	})
	return receipts
}

func TestBackupZipLayoutAndLedgerCSV(t *testing.T) {
	f := newFixture(t, csvFixedNow)
	receipts := seedBackupAccount(t, f)
	res := runBackup(t, f, f.accountA)

	// File list and order.
	wantFirst := []string{"ledger_entries.csv", "categories.csv"}
	if len(res.order) < 4 || res.order[0] != wantFirst[0] || res.order[1] != wantFirst[1] ||
		res.order[len(res.order)-2] != "README.txt" || res.order[len(res.order)-1] != "manifest.json" {
		t.Fatalf("order = %v", res.order)
	}
	middle := res.order[2 : len(res.order)-2]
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
		want := []string{
			rec.GetString("occurred_on")[:10], money.FormValue(int64(rec.GetInt("amount_minor"))), catName,
			rec.GetString("payment_method"), wantNote, rec.Id, rec.GetString("category"), wantReceipt,
			rfc(rec.GetString("deleted_at")), rfc(rec.GetString("created")), rfc(rec.GetString("updated")),
			rec.GetString("source"), rec.GetString("ai_source_text"), wantAI,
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
	if !strings.Contains(string(res.files["ledger_entries.csv"]), ",0.80\r\n") {
		t.Errorf("ai_confidence not exported with two decimals")
	}
	for _, n := range []string{"'=1+1", "'+91 98", "'-x", "'@home"} {
		if !strings.Contains(string(res.files["ledger_entries.csv"]), n) {
			t.Errorf("note %q not formula-guarded", n)
		}
	}

	// categories.csv: all categories of the account, archived included, none of B's.
	cats := parseCSVFile(t, res.files["categories.csv"])
	if strings.Join(cats[0], ",") != "id,name,archived,created" {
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
	if m.FormatVersion != 1 || m.App != "oorangadi" || m.Currency != "INR" || m.AppTZ != "Asia/Kolkata" ||
		m.CreatedAt != "2026-12-05T13:30:16Z" || m.SchemaVersion != latest.File || m.SchemaVersion == "" || m.SchemaVersion == "unknown" {
		t.Errorf("manifest = %+v (latest migration %q)", m, latest.File)
	}
	if len(m.MissingReceipts) != 0 {
		t.Errorf("missing receipts = %v", m.MissingReceipts)
	}
	raw := string(res.files["manifest.json"])
	if !strings.HasPrefix(raw, "{\n  \"format_version\": 1,\n  \"app\": \"oorangadi\",\n  \"created_at\"") || !strings.Contains(raw, `"missing_receipts": []`) {
		t.Errorf("manifest key order or indentation unexpected:\n%s", raw[:min(200, len(raw))])
	}
	if !strings.Contains(string(res.files["README.txt"]), "NOT encrypted") ||
		!strings.Contains(string(res.files["README.txt"]), "pb_data") ||
		!strings.Contains(string(res.files["README.txt"]), "Manifest format version: 1") {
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
	e := storeReceipt(t, f, f.accountA, f.userA, "2026-12-03", "gone", padded(pngHead, 100))
	keep := storeReceipt(t, f, f.accountA, f.userA, "2026-12-02", "kept", padded(pngHead, 120))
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
	if len(res.order) != 4 {
		t.Fatalf("order = %v", res.order)
	}
	if got := string(res.files["ledger_entries.csv"]); got != bom+strings.Join(ledger.BackupEntriesHeader, ",")+"\r\n" {
		t.Errorf("entries csv = %q", got)
	}
	if got := string(res.files["categories.csv"]); got != bom+"id,name,archived,created\r\n" {
		t.Errorf("categories csv = %q", got)
	}
	if res.manifest.Counts != (testManifest{}).Counts || len(res.manifest.Files) != 3 {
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
		got.Categories != res.manifest.Counts.Categories || got.Receipts != res.manifest.Counts.Receipts {
		t.Errorf("CountBackup = %+v, manifest = %+v", got, res.manifest.Counts)
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := f.svc.CountBackup(ctx, f.accountA); err == nil {
		t.Errorf("CountBackup ignored cancelled context")
	}
}
