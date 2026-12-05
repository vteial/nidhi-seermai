package ledger

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"reflect"
	"strings"

	"github.com/pocketbase/pocketbase/tools/filesystem"
	"github.com/pocketbase/pocketbase/tools/security"
)

// MaxReceiptBytes is the largest accepted receipt file (FR-A3): 5 MiB.
const MaxReceiptBytes int64 = 5 * 1024 * 1024

const receiptNameAlphabet = "abcdefghijklmnopqrstuvwxyz0123456789"

// receiptExtensions maps each accepted content type to the extension used for
// the stored name and for download filenames.
var receiptExtensions = map[string]string{
	"image/jpeg":      "jpg",
	"image/png":       "png",
	"image/gif":       "gif",
	"image/webp":      "webp",
	"image/heic":      "heic",
	"image/heif":      "heif",
	"image/avif":      "avif",
	"application/pdf": "pdf",
}

// ReceiptExtension returns the file extension (no dot) for an accepted receipt
// content type, or "" for anything else.
func ReceiptExtension(contentType string) string {
	return receiptExtensions[contentType]
}

// ISO base media "ftyp" major brands accepted for HEIC, HEIF and AVIF receipts.
var receiptBrands = map[string]string{
	"heic": "image/heic",
	"heix": "image/heic",
	"hevc": "image/heic",
	"heim": "image/heic",
	"mif1": "image/heif",
	"avif": "image/avif",
	"avis": "image/avif",
}

// detectReceiptType decides the content type from the file CONTENT only (the
// first bytes), never from a client-supplied name or content type. It returns
// ok=false for anything that is not an accepted receipt type.
func detectReceiptType(head []byte) (string, bool) {
	if len(head) >= 12 && string(head[4:8]) == "ftyp" {
		ct, ok := receiptBrands[string(head[8:12])]
		return ct, ok
	}
	ct := http.DetectContentType(head)
	if i := strings.IndexByte(ct, ';'); i >= 0 {
		ct = ct[:i]
	}
	switch ct {
	case "image/jpeg", "image/png", "image/gif", "image/webp", "application/pdf":
		return ct, true
	}
	return "", false
}

// validateReceipt checks size and content type and returns a copy of the file
// renamed to a generated name. The client-supplied name is never used for
// storage. A non-empty reason means the file must not be stored.
func validateReceipt(f *filesystem.File) (*filesystem.File, Reason) {
	if f == nil || f.Reader == nil {
		return nil, ReasonReceiptEmpty
	}
	rc, err := f.Reader.Open()
	if err != nil {
		return nil, ReasonReceiptType
	}
	defer rc.Close()

	// Measure the real length instead of trusting the declared size.
	size, err := rc.Seek(0, io.SeekEnd)
	if err != nil {
		return nil, ReasonReceiptType
	}
	if size == 0 {
		return nil, ReasonReceiptEmpty
	}
	if size > MaxReceiptBytes {
		return nil, ReasonReceiptTooLarge
	}
	if _, err := rc.Seek(0, io.SeekStart); err != nil {
		return nil, ReasonReceiptType
	}
	head := make([]byte, 512)
	n, err := io.ReadFull(rc, head)
	if err != nil && !errors.Is(err, io.ErrUnexpectedEOF) && !errors.Is(err, io.EOF) {
		return nil, ReasonReceiptType
	}
	ct, ok := detectReceiptType(head[:n])
	if !ok {
		return nil, ReasonReceiptType
	}

	name := "receipt_" + security.RandomStringWithAlphabet(16, receiptNameAlphabet) + "." + receiptExtensions[ct]
	return &filesystem.File{
		Reader:       f.Reader,
		Name:         name,
		OriginalName: name,
		Size:         size,
	}, ""
}

// isReceiptFieldError reports whether err is a PocketBase validation error for
// the receipt field (a map keyed by field name) that reached Save.
func isReceiptFieldError(err error) bool {
	for e := err; e != nil; e = errors.Unwrap(e) {
		v := reflect.ValueOf(e)
		if v.Kind() == reflect.Map && v.Type().Key().Kind() == reflect.String {
			if v.MapIndex(reflect.ValueOf("receipt")).IsValid() {
				return true
			}
		}
	}
	return false
}

func receiptTypeError() error {
	return &ValidationError{Fields: []FieldError{{Field: "receipt", Reason: ReasonReceiptType}}}
}

type receiptReader struct {
	io.Reader
	closers []io.Closer
}

func (r *receiptReader) Close() error {
	var first error
	for _, c := range r.closers {
		if err := c.Close(); err != nil && first == nil {
			first = err
		}
	}
	return first
}

// OpenReceipt opens the stored receipt of an ACTIVE entry that belongs to
// accountID. It returns the reader, the content type (from the file content,
// never from the stored name) and the stored name. Anything else, including a
// soft-deleted entry, an entry without a receipt and another account's entry,
// is ErrNotFound. The caller closes the reader.
func (s *Service) OpenReceipt(ctx context.Context, accountID, id string) (io.ReadCloser, string, string, error) {
	if err := ctx.Err(); err != nil {
		return nil, "", "", err
	}
	rec, err := s.findActiveRecord(accountID, id)
	if err != nil {
		return nil, "", "", err
	}
	name := rec.GetString("receipt")
	if name == "" {
		return nil, "", "", ErrNotFound
	}

	fsys, err := s.app.NewFilesystem()
	if err != nil {
		return nil, "", "", fmt.Errorf("open filesystem: %w", err)
	}
	blob, err := fsys.GetReader(rec.BaseFilesPath() + "/" + name)
	if err != nil {
		_ = fsys.Close()
		return nil, "", "", ErrNotFound
	}

	head := make([]byte, 512)
	n, err := io.ReadFull(blob, head)
	if err != nil && !errors.Is(err, io.ErrUnexpectedEOF) && !errors.Is(err, io.EOF) {
		_ = blob.Close()
		_ = fsys.Close()
		return nil, "", "", fmt.Errorf("read receipt: %w", err)
	}
	ct, ok := detectReceiptType(head[:n])
	if !ok {
		ct = "application/octet-stream"
	}
	return &receiptReader{
		Reader:  io.MultiReader(bytes.NewReader(head[:n]), blob),
		closers: []io.Closer{blob, fsys},
	}, ct, name, nil
}
