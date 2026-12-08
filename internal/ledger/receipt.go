package ledger

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"image"
	"image/gif"
	"image/jpeg"
	"image/png"
	"io"
	"net/http"
	"reflect"
	"strings"

	"github.com/pocketbase/pocketbase/tools/filesystem"
	"github.com/pocketbase/pocketbase/tools/security"
	xdraw "golang.org/x/image/draw"
	"golang.org/x/image/webp"
)

const (
	// MaxReceiptBytes is the largest stored receipt (and upload cap for PDF/HEIC/HEIF/AVIF): 5 MiB.
	MaxReceiptBytes int64 = 5 * 1024 * 1024
	// MaxPhotoReceiptBytes is the upload cap for processable image types (RC-1): 25 MiB.
	MaxPhotoReceiptBytes int64 = 25 * 1024 * 1024
	// MaxReceiptPixels and MaxReceiptDimension guard against decompression bombs (RC-2).
	MaxReceiptPixels    int64 = 40_000_000
	MaxReceiptDimension       = 20000
	// MaxReceiptLongSide is the maximum width or height of processed image receipts (RC-2).
	MaxReceiptLongSide = 2000

	receiptJPEGQuality      = 85
	receiptJPEGRetryQuality = 75
)

const (
	ReasonReceiptPhotoTooLarge Reason = "receipt_photo_too_large"
	ReasonReceiptPixels        Reason = "receipt_pixels"
)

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

func isProcessableImage(ct string) bool {
	switch ct {
	case "image/jpeg", "image/png", "image/gif", "image/webp":
		return true
	}
	return false
}

// exceedsPixelLimit checks against the 40M pixel and 20000 px side decompression bomb limits (RC-2).
func exceedsPixelLimit(w, h int) bool {
	if w > MaxReceiptDimension || h > MaxReceiptDimension {
		return true
	}
	return int64(w)*int64(h) > MaxReceiptPixels
}

func decodeReceiptConfig(ct string, r io.Reader) (image.Config, error) {
	switch ct {
	case "image/jpeg":
		return jpeg.DecodeConfig(r)
	case "image/png":
		return png.DecodeConfig(r)
	case "image/gif":
		return gif.DecodeConfig(r)
	case "image/webp":
		return webp.DecodeConfig(r)
	default:
		return image.Config{}, errors.New("unsupported image type")
	}
}

func decodeReceiptImage(ct string, r io.Reader) (image.Image, error) {
	switch ct {
	case "image/jpeg":
		return jpeg.Decode(r)
	case "image/png":
		return png.Decode(r)
	case "image/gif":
		// gif.Decode returns only the first frame (RC-2).
		return gif.Decode(r)
	case "image/webp":
		return webp.Decode(r)
	default:
		return nil, errors.New("unsupported image type")
	}
}

func flattenOnWhite(img image.Image) *image.RGBA {
	b := img.Bounds()
	dst := image.NewRGBA(image.Rect(0, 0, b.Dx(), b.Dy()))
	xdraw.Draw(dst, dst.Bounds(), image.White, image.Point{}, xdraw.Src)
	xdraw.Draw(dst, dst.Bounds(), img, b.Min, xdraw.Over)
	return dst
}

func downscaleIfNeeded(src *image.RGBA, maxLongSide int) *image.RGBA {
	b := src.Bounds()
	w, h := b.Dx(), b.Dy()
	if w <= maxLongSide && h <= maxLongSide {
		return src
	}
	var newW, newH int
	if w >= h {
		newW = maxLongSide
		newH = max(1, int((int64(h)*int64(maxLongSide)+int64(w)/2)/int64(w)))
	} else {
		newH = maxLongSide
		newW = max(1, int((int64(w)*int64(maxLongSide)+int64(h)/2)/int64(h)))
	}
	dst := image.NewRGBA(image.Rect(0, 0, newW, newH))
	xdraw.CatmullRom.Scale(dst, dst.Bounds(), src, b, xdraw.Src, nil)
	return dst
}

func encodeReceiptJPEG(img image.Image, maxOutBytes int64) ([]byte, Reason) {
	var buf bytes.Buffer
	if err := jpeg.Encode(&buf, img, &jpeg.Options{Quality: receiptJPEGQuality}); err != nil {
		return nil, ReasonReceiptType
	}
	if int64(buf.Len()) <= maxOutBytes {
		return buf.Bytes(), ""
	}
	buf.Reset()
	if err := jpeg.Encode(&buf, img, &jpeg.Options{Quality: receiptJPEGRetryQuality}); err != nil {
		return nil, ReasonReceiptType
	}
	if int64(buf.Len()) > maxOutBytes {
		return nil, ReasonReceiptTooLarge
	}
	return buf.Bytes(), ""
}

// validateReceipt validates and (for JPEG/PNG/WebP/GIF) downscales and strips
// metadata into a JPEG receipt. The client-supplied name is never used for storage.
func validateReceipt(f *filesystem.File) (*filesystem.File, Reason) {
	return validateReceiptWithMaxOutput(f, MaxReceiptBytes)
}

func validateReceiptWithMaxOutput(f *filesystem.File, maxOutBytes int64) (*filesystem.File, Reason) {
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

	if !isProcessableImage(ct) {
		if size > MaxReceiptBytes {
			return nil, ReasonReceiptTooLarge
		}
		name := "receipt_" + security.RandomStringWithAlphabet(16, receiptNameAlphabet) + "." + receiptExtensions[ct]
		return &filesystem.File{
			Reader:       f.Reader,
			Name:         name,
			OriginalName: name,
			Size:         size,
		}, ""
	}

	if size > MaxPhotoReceiptBytes {
		return nil, ReasonReceiptPhotoTooLarge
	}
	if _, err := rc.Seek(0, io.SeekStart); err != nil {
		return nil, ReasonReceiptType
	}
	cfg, err := decodeReceiptConfig(ct, rc)
	if err != nil || cfg.Width <= 0 || cfg.Height <= 0 {
		return nil, ReasonReceiptType
	}
	if exceedsPixelLimit(cfg.Width, cfg.Height) {
		return nil, ReasonReceiptPixels
	}

	orientation := 1
	if ct == "image/jpeg" {
		if _, err := rc.Seek(0, io.SeekStart); err != nil {
			return nil, ReasonReceiptType
		}
		orientation = readJPEGOrientation(rc)
	}

	if _, err := rc.Seek(0, io.SeekStart); err != nil {
		return nil, ReasonReceiptType
	}
	img, err := decodeReceiptImage(ct, rc)
	if err != nil {
		return nil, ReasonReceiptType
	}
	b := img.Bounds()
	if b.Dx() <= 0 || b.Dy() <= 0 {
		return nil, ReasonReceiptType
	}
	if exceedsPixelLimit(b.Dx(), b.Dy()) {
		return nil, ReasonReceiptPixels
	}

	rgba := flattenOnWhite(img)
	if orientation != 1 {
		rgba = applyOrientation(rgba, orientation)
	}
	rgba = downscaleIfNeeded(rgba, MaxReceiptLongSide)

	out, reason := encodeReceiptJPEG(rgba, maxOutBytes)
	if reason != "" {
		return nil, reason
	}
	name := "receipt_" + security.RandomStringWithAlphabet(16, receiptNameAlphabet) + ".jpg"
	return &filesystem.File{
		Reader:       &filesystem.BytesReader{Bytes: out},
		Name:         name,
		OriginalName: name,
		Size:         int64(len(out)),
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
