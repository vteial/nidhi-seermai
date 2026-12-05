package ledger_test

import (
	"bytes"
	"context"
	"errors"
	"io"
	"strings"
	"testing"
	"time"

	"github.com/pocketbase/pocketbase/tools/filesystem"
	"github.com/vteial/oorangadi/internal/ledger"
)

// Generated test bytes only: just enough of each format header for content sniffing.
var (
	pngHead  = []byte("\x89PNG\r\n\x1a\n\x00\x00\x00\rIHDR")
	jpegHead = []byte("\xff\xd8\xff\xe0\x00\x10JFIF\x00")
	gifHead  = []byte("GIF89a\x01\x00\x01\x00\x00\x00\x00")
	webpHead = []byte("RIFF\x24\x00\x00\x00WEBPVP8 ")
	pdfHead  = []byte("%PDF-1.4\n%\xe2\xe3\xcf\xd3\n")
	heicHead = []byte("\x00\x00\x00\x18ftypheic\x00\x00\x00\x00mif1heic")
	avifHead = []byte("\x00\x00\x00\x1cftypavif\x00\x00\x00\x00avifmif1miaf")
)

func padded(head []byte, size int) []byte {
	b := make([]byte, size)
	copy(b, head)
	return b
}

type bytesReader struct{ data []byte }

type nopSeekCloser struct{ *bytes.Reader }

func (nopSeekCloser) Close() error { return nil }

func (b bytesReader) Open() (io.ReadSeekCloser, error) {
	return nopSeekCloser{bytes.NewReader(b.data)}, nil
}

func newFile(t testing.TB, data []byte, clientName string) *filesystem.File {
	t.Helper()
	if len(data) == 0 {
		// NewFileFromBytes refuses empty input; a browser can still send an empty named part.
		return &filesystem.File{Reader: bytesReader{data}, Name: clientName, OriginalName: clientName}
	}
	f, err := filesystem.NewFileFromBytes(data, clientName)
	if err != nil {
		t.Fatalf("NewFileFromBytes: %v", err)
	}
	return f
}

func receiptInput(f fixture, file *filesystem.File) ledger.Input {
	return ledger.Input{
		Amount:     "250",
		CategoryID: f.foodCatA,
		OccurredOn: "2026-12-03",
		Receipt:    file,
	}
}

func fileKey(t testing.TB, f fixture, id string) string {
	t.Helper()
	rec, err := f.app.FindRecordById("ledger_entries", id)
	if err != nil {
		t.Fatalf("reload entry: %v", err)
	}
	name := rec.GetString("receipt")
	if name == "" {
		return ""
	}
	return rec.BaseFilesPath() + "/" + name
}

func fileExists(t testing.TB, f fixture, key string) bool {
	t.Helper()
	fsys, err := f.app.NewFilesystem()
	if err != nil {
		t.Fatalf("NewFilesystem: %v", err)
	}
	defer fsys.Close()
	ok, err := fsys.Exists(key)
	if err != nil {
		t.Fatalf("Exists(%q): %v", key, err)
	}
	return ok
}

// waitGone polls because PocketBase removes replaced and deleted files asynchronously.
func waitGone(t testing.TB, f fixture, key string) {
	t.Helper()
	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		if !fileExists(t, f, key) {
			return
		}
		time.Sleep(20 * time.Millisecond)
	}
	t.Errorf("file %q still in storage", key)
}

func storedFileCount(t testing.TB, f fixture) int {
	t.Helper()
	fsys, err := f.app.NewFilesystem()
	if err != nil {
		t.Fatal(err)
	}
	defer fsys.Close()
	objs, err := fsys.List("")
	if err != nil {
		t.Fatal(err)
	}
	n := 0
	for _, o := range objs {
		if !strings.Contains(o.Key, "thumbs_") {
			n++
		}
	}
	return n
}

func TestReceiptAcceptedTypes(t *testing.T) {
	f := newFixture(t, nil)
	ctx := context.Background()

	tests := []struct {
		name    string
		data    []byte
		wantExt string
		wantCT  string
	}{
		{"png", padded(pngHead, 64), "png", "image/png"},
		{"jpeg", padded(jpegHead, 64), "jpg", "image/jpeg"},
		{"gif", padded(gifHead, 64), "gif", "image/gif"},
		{"webp", padded(webpHead, 64), "webp", "image/webp"},
		{"pdf", padded(pdfHead, 64), "pdf", "application/pdf"},
		{"heic", padded(heicHead, 64), "heic", "image/heic"},
		{"avif", padded(avifHead, 64), "avif", "image/avif"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			// A hostile client name must never reach storage.
			e, err := f.svc.Create(ctx, f.accountA, f.userA, receiptInput(f, newFile(t, tc.data, "../../etc/passwd; evil name.exe")))
			if err != nil {
				t.Fatalf("Create failed: %v", err)
			}
			if !strings.HasPrefix(e.ReceiptName, "receipt_") || !strings.HasSuffix(e.ReceiptName, "."+tc.wantExt) {
				t.Errorf("stored name = %q, want receipt_<random>.%s", e.ReceiptName, tc.wantExt)
			}
			if strings.Contains(e.ReceiptName, "evil") || strings.Contains(e.ReceiptName, "passwd") || strings.Contains(e.ReceiptName, "/") {
				t.Errorf("stored name %q leaks the client filename", e.ReceiptName)
			}
			if !fileExists(t, f, fileKey(t, f, e.ID)) {
				t.Errorf("file missing from storage")
			}

			rc, ct, name, err := f.svc.OpenReceipt(ctx, f.accountA, e.ID)
			if err != nil {
				t.Fatalf("OpenReceipt failed: %v", err)
			}
			defer rc.Close()
			got, _ := io.ReadAll(rc)
			if !bytes.Equal(got, tc.data) {
				t.Errorf("OpenReceipt bytes differ: got %d bytes, want %d", len(got), len(tc.data))
			}
			if ct != tc.wantCT || name != e.ReceiptName {
				t.Errorf("OpenReceipt ct=%q name=%q, want %q and %q", ct, name, tc.wantCT, e.ReceiptName)
			}
		})
	}
}

func TestReceiptExactlyFiveMiBAccepted(t *testing.T) {
	f := newFixture(t, nil)
	data := padded(pngHead, int(ledger.MaxReceiptBytes))
	if _, err := f.svc.Create(context.Background(), f.accountA, f.userA, receiptInput(f, newFile(t, data, "big.png"))); err != nil {
		t.Fatalf("5 MiB receipt rejected: %v", err)
	}
}

func TestReceiptRejected(t *testing.T) {
	f := newFixture(t, nil)
	ctx := context.Background()

	tests := []struct {
		name string
		data []byte
		file string
		want ledger.Reason
	}{
		{"svg", []byte(`<svg xmlns="http://www.w3.org/2000/svg"><script>alert(1)</script></svg>`), "r.svg", ledger.ReasonReceiptType},
		{"svg renamed png", []byte(`<?xml version="1.0"?><svg xmlns="http://www.w3.org/2000/svg"/>`), "r.png", ledger.ReasonReceiptType},
		{"html", []byte("<!DOCTYPE html><html><body>hi</body></html>"), "r.html", ledger.ReasonReceiptType},
		{"text renamed png", []byte("just some plain text, not an image"), "x.png", ledger.ReasonReceiptType},
		{"exe-like blob", append([]byte("MZ\x90\x00\x03\x00\x00\x00"), make([]byte, 128)...), "r.exe", ledger.ReasonReceiptType},
		{"unknown binary", []byte{0x01, 0x02, 0x03, 0x04, 0x05}, "r.bin", ledger.ReasonReceiptType},
		{"ftyp with unknown brand", []byte("\x00\x00\x00\x18ftypmp42\x00\x00\x00\x00mp42isom"), "r.mp4", ledger.ReasonReceiptType},
		{"empty", []byte{}, "empty.png", ledger.ReasonReceiptEmpty},
		{"5 MiB plus 1 byte", padded(pngHead, int(ledger.MaxReceiptBytes)+1), "big.png", ledger.ReasonReceiptTooLarge},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			before, _ := f.app.CountRecords("ledger_entries")
			_, err := f.svc.Create(ctx, f.accountA, f.userA, receiptInput(f, newFile(t, tc.data, tc.file)))
			var ve *ledger.ValidationError
			if !errors.As(err, &ve) {
				t.Fatalf("err = %v, want ValidationError", err)
			}
			fe, ok := ve.HasField("receipt")
			if !ok || fe.Reason != tc.want {
				t.Errorf("receipt error = %+v (found=%v), want reason %q", fe, ok, tc.want)
			}
			after, _ := f.app.CountRecords("ledger_entries")
			if before != after {
				t.Errorf("a rejected receipt still created a row (%d -> %d)", before, after)
			}
			if n := storedFileCount(t, f); n != 0 {
				t.Errorf("%d file(s) in storage after rejection, want 0", n)
			}
		})
	}
}

func TestReceiptRejectedOnUpdateKeepsOldFile(t *testing.T) {
	f := newFixture(t, nil)
	ctx := context.Background()
	e, err := f.svc.Create(ctx, f.accountA, f.userA, receiptInput(f, newFile(t, padded(pngHead, 32), "a.png")))
	if err != nil {
		t.Fatal(err)
	}
	key := fileKey(t, f, e.ID)

	in := receiptInput(f, newFile(t, []byte("not an image"), "b.png"))
	if _, err := f.svc.Update(ctx, f.accountA, e.ID, in); err == nil {
		t.Fatal("Update with a bad receipt should fail")
	}
	if !fileExists(t, f, key) || fileKey(t, f, e.ID) != key {
		t.Errorf("a rejected replacement must keep the existing receipt")
	}
}

func TestReceiptReplaceRemoveAndKeep(t *testing.T) {
	f := newFixture(t, nil)
	ctx := context.Background()

	e, err := f.svc.Create(ctx, f.accountA, f.userA, receiptInput(f, newFile(t, padded(pngHead, 32), "a.png")))
	if err != nil {
		t.Fatal(err)
	}
	oldKey := fileKey(t, f, e.ID)

	// Neither set: unchanged.
	in := receiptInput(f, nil)
	in.Amount = "300"
	if _, err := f.svc.Update(ctx, f.accountA, e.ID, in); err != nil {
		t.Fatalf("Update without receipt failed: %v", err)
	}
	if fileKey(t, f, e.ID) != oldKey || !fileExists(t, f, oldKey) {
		t.Errorf("update with neither Receipt nor RemoveReceipt changed the file")
	}

	// Replace: the old file disappears from storage.
	in = receiptInput(f, newFile(t, padded(pdfHead, 32), "b.pdf"))
	upd, err := f.svc.Update(ctx, f.accountA, e.ID, in)
	if err != nil {
		t.Fatalf("replace failed: %v", err)
	}
	newKey := fileKey(t, f, e.ID)
	if newKey == oldKey || !strings.HasSuffix(upd.ReceiptName, ".pdf") {
		t.Errorf("receipt not replaced: %q -> %q", oldKey, newKey)
	}
	waitGone(t, f, oldKey)
	if !fileExists(t, f, newKey) {
		t.Errorf("replacement file missing")
	}

	// Both set: the replacement wins.
	in = receiptInput(f, newFile(t, padded(jpegHead, 32), "c.jpg"))
	in.RemoveReceipt = true
	if _, err := f.svc.Update(ctx, f.accountA, e.ID, in); err != nil {
		t.Fatalf("replace+remove failed: %v", err)
	}
	winnerKey := fileKey(t, f, e.ID)
	if winnerKey == "" || !strings.HasSuffix(winnerKey, ".jpg") {
		t.Errorf("replacement should win over RemoveReceipt, key=%q", winnerKey)
	}
	waitGone(t, f, newKey)

	// Remove: the file disappears and the field is empty.
	in = receiptInput(f, nil)
	in.RemoveReceipt = true
	got, err := f.svc.Update(ctx, f.accountA, e.ID, in)
	if err != nil {
		t.Fatalf("remove failed: %v", err)
	}
	if got.ReceiptName != "" || fileKey(t, f, e.ID) != "" {
		t.Errorf("receipt not removed: %q", got.ReceiptName)
	}
	waitGone(t, f, winnerKey)
	if _, _, _, err := f.svc.OpenReceipt(ctx, f.accountA, e.ID); !errors.Is(err, ledger.ErrNotFound) {
		t.Errorf("OpenReceipt after remove err = %v, want ErrNotFound", err)
	}
}

func TestReceiptScopingDeletedAndListings(t *testing.T) {
	f := newFixture(t, nil)
	ctx := context.Background()

	e, err := f.svc.Create(ctx, f.accountA, f.userA, receiptInput(f, newFile(t, padded(pngHead, 32), "a.png")))
	if err != nil {
		t.Fatal(err)
	}

	// Another account sees nothing.
	if _, _, _, err := f.svc.OpenReceipt(ctx, f.accountB, e.ID); !errors.Is(err, ledger.ErrNotFound) {
		t.Errorf("account B OpenReceipt err = %v, want ErrNotFound", err)
	}

	// An entry without a receipt is not found.
	plain, err := f.svc.Create(ctx, f.accountA, f.userA, receiptInput(f, nil))
	if err != nil {
		t.Fatal(err)
	}
	if _, _, _, err := f.svc.OpenReceipt(ctx, f.accountA, plain.ID); !errors.Is(err, ledger.ErrNotFound) {
		t.Errorf("no-receipt OpenReceipt err = %v, want ErrNotFound", err)
	}

	// Listings carry the stored name.
	got, err := f.svc.Get(ctx, f.accountA, e.ID)
	if err != nil || got.ReceiptName != e.ReceiptName {
		t.Errorf("Get ReceiptName = %q (err %v), want %q", got.ReceiptName, err, e.ReceiptName)
	}
	recent, err := f.svc.Recent(ctx, f.accountA, 10)
	if err != nil {
		t.Fatal(err)
	}
	found := false
	for _, r := range recent {
		if r.ID == e.ID && r.ReceiptName == e.ReceiptName {
			found = true
		}
		if r.ID == plain.ID && r.ReceiptName != "" {
			t.Errorf("entry without receipt reports %q", r.ReceiptName)
		}
	}
	if !found {
		t.Errorf("Recent did not include the receipt name")
	}
	list, err := f.svc.List(ctx, f.accountA, ledger.ListFilter{Month: "2026-12"}, "", 25)
	if err != nil {
		t.Fatal(err)
	}
	foundList := false
	for _, r := range list.Entries {
		if r.ID == e.ID && r.ReceiptName == e.ReceiptName {
			foundList = true
		}
	}
	if !foundList {
		t.Errorf("List did not include the receipt name")
	}

	// Soft-deleted: not served, file kept; restore brings it back.
	if _, err := f.svc.SoftDelete(ctx, f.accountA, e.ID); err != nil {
		t.Fatal(err)
	}
	if _, _, _, err := f.svc.OpenReceipt(ctx, f.accountA, e.ID); !errors.Is(err, ledger.ErrNotFound) {
		t.Errorf("deleted OpenReceipt err = %v, want ErrNotFound", err)
	}
	if !fileExists(t, f, fileKey(t, f, e.ID)) {
		t.Errorf("soft delete must keep the receipt file")
	}
	tr, err := f.svc.Trash(ctx, f.accountA, "", 25)
	if err != nil {
		t.Fatal(err)
	}
	inTrash := false
	for _, r := range tr.Entries {
		if r.ID == e.ID && r.ReceiptName == e.ReceiptName {
			inTrash = true
		}
	}
	if !inTrash {
		t.Errorf("Trash did not include the receipt name")
	}
	if _, err := f.svc.Restore(ctx, f.accountA, e.ID); err != nil {
		t.Fatal(err)
	}
	rc, _, _, err := f.svc.OpenReceipt(ctx, f.accountA, e.ID)
	if err != nil {
		t.Fatalf("OpenReceipt after restore: %v", err)
	}
	rc.Close()
}

// A "hevc" brand passes the ftyp check, but PocketBase's own MIME check does not
// list it. The Save-time field error must map to a typed receipt error and leave
// nothing behind.
func TestReceiptPocketBaseVetoIsMapped(t *testing.T) {
	f := newFixture(t, nil)
	data := padded([]byte("\x00\x00\x00\x18ftyphevc\x00\x00\x00\x00hevcmif1"), 64)

	before, _ := f.app.CountRecords("ledger_entries")
	_, err := f.svc.Create(context.Background(), f.accountA, f.userA, receiptInput(f, newFile(t, data, "x.heic")))
	var ve *ledger.ValidationError
	if !errors.As(err, &ve) {
		t.Fatalf("err = %v, want a typed ValidationError", err)
	}
	if fe, ok := ve.HasField("receipt"); !ok || fe.Reason != ledger.ReasonReceiptType {
		t.Errorf("receipt error = %+v, want reason %q", fe, ledger.ReasonReceiptType)
	}
	if after, _ := f.app.CountRecords("ledger_entries"); after != before {
		t.Errorf("row created despite the veto")
	}
	if n := storedFileCount(t, f); n != 0 {
		t.Errorf("%d file(s) stored after the veto", n)
	}
}
