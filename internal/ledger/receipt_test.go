package ledger_test

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"errors"
	"hash/crc32"
	"image"
	"image/color"
	"image/gif"
	"image/jpeg"
	"image/png"
	"io"
	"math/rand/v2"
	"strings"
	"testing"
	"time"

	"github.com/pocketbase/pocketbase/tools/filesystem"
	"github.com/vteial/nidhi-seermai/internal/ledger"
)

// Generated test bytes only: passthrough binary headers plus programmatic valid images.
var (
	pngHead  = []byte("\x89PNG\r\n\x1a\n\x00\x00\x00\rIHDR")
	jpegHead = []byte("\xff\xd8\xff\xe0\x00\x10JFIF\x00")
	gifHead  = []byte("GIF89a\x01\x00\x01\x00\x00\x00\x00")
	webpHead = []byte("RIFF\x24\x00\x00\x00WEBPVP8 ")
	pdfHead  = []byte("%PDF-1.4\n%\xe2\xe3\xcf\xd3\n")
	heicHead = []byte("\x00\x00\x00\x18ftypheic\x00\x00\x00\x00mif1heic")
	heifHead = []byte("\x00\x00\x00\x18ftypmif1\x00\x00\x00\x00mif1heic")
	avifHead = []byte("\x00\x00\x00\x1cftypavif\x00\x00\x00\x00avifmif1miaf")
)

func padded(head []byte, size int) []byte {
	b := make([]byte, size)
	copy(b, head)
	return b
}

func makeSolidRGBA(w, h int, c color.NRGBA) *image.NRGBA {
	img := image.NewNRGBA(image.Rect(0, 0, w, h))
	for y := range h {
		for x := range w {
			img.SetNRGBA(x, y, c)
		}
	}
	return img
}

func makeSolidPNG(t testing.TB, w, h int, c color.NRGBA) []byte {
	t.Helper()
	var buf bytes.Buffer
	if err := png.Encode(&buf, makeSolidRGBA(w, h, c)); err != nil {
		t.Fatalf("png.Encode: %v", err)
	}
	return buf.Bytes()
}

func makeSolidJPEG(t testing.TB, w, h int, c color.NRGBA, quality int) []byte {
	t.Helper()
	var buf bytes.Buffer
	if err := jpeg.Encode(&buf, makeSolidRGBA(w, h, c), &jpeg.Options{Quality: quality}); err != nil {
		t.Fatalf("jpeg.Encode: %v", err)
	}
	return buf.Bytes()
}

func makeSolidGIF(t testing.TB, w, h int, frames ...color.NRGBA) []byte {
	t.Helper()
	g := &gif.GIF{}
	for _, c := range frames {
		pal := color.Palette{c, color.Black}
		img := image.NewPaletted(image.Rect(0, 0, w, h), pal)
		g.Image = append(g.Image, img)
		g.Delay = append(g.Delay, 10)
	}
	var buf bytes.Buffer
	if err := gif.EncodeAll(&buf, g); err != nil {
		t.Fatalf("gif.EncodeAll: %v", err)
	}
	return buf.Bytes()
}

// makeSolidWebP builds a minimal valid lossless VP8L WebP image in pure Go.
func makeSolidWebP(w, h int, c color.NRGBA) []byte {
	var bits uint64
	var nbits uint
	var payload []byte
	writeBits := func(v uint64, n uint) {
		bits |= (v & ((1 << n) - 1)) << nbits
		nbits += n
		for nbits >= 8 {
			payload = append(payload, byte(bits))
			bits >>= 8
			nbits -= 8
		}
	}
	payload = append(payload, 0x2f) // VP8L signature
	alphaUsed := uint64(0)
	if c.A < 255 {
		alphaUsed = 1
	}
	writeBits(uint64(w-1), 14)
	writeBits(uint64(h-1), 14)
	writeBits(alphaUsed, 1)
	writeBits(0, 3) // version
	writeBits(0, 1) // no transforms
	writeBits(0, 1) // no color cache
	writeBits(0, 1) // no meta prefix codes
	for _, sym := range []uint64{uint64(c.G), uint64(c.R), uint64(c.B), uint64(c.A), 0} {
		writeBits(1, 1) // simple code
		writeBits(0, 1) // 1 symbol
		writeBits(1, 1) // 8-bit symbol
		writeBits(sym, 8)
	}
	if nbits > 0 {
		payload = append(payload, byte(bits))
	}
	var out bytes.Buffer
	chunkLen := uint32(len(payload))
	pad := chunkLen & 1
	out.WriteString("RIFF")
	_ = binary.Write(&out, binary.LittleEndian, uint32(4+8+chunkLen+pad))
	out.WriteString("WEBP")
	out.WriteString("VP8L")
	_ = binary.Write(&out, binary.LittleEndian, chunkLen)
	out.Write(payload)
	if pad == 1 {
		out.WriteByte(0)
	}
	return out.Bytes()
}

// makePNGHeaderOnly creates a 33-byte PNG containing only signature + IHDR (no
// IDAT) so DecodeConfig reports w x h while Decode would fail.
func makePNGHeaderOnly(w, h uint32) []byte {
	var ihdr [17]byte
	copy(ihdr[0:4], "IHDR")
	binary.BigEndian.PutUint32(ihdr[4:8], w)
	binary.BigEndian.PutUint32(ihdr[8:12], h)
	ihdr[12] = 8 // bit depth
	ihdr[13] = 2 // RGB
	crc := crc32.ChecksumIEEE(ihdr[:])

	var out bytes.Buffer
	out.WriteString("\x89PNG\r\n\x1a\n")
	_ = binary.Write(&out, binary.BigEndian, uint32(13))
	out.Write(ihdr[:])
	_ = binary.Write(&out, binary.BigEndian, crc)
	return out.Bytes()
}

// injectJPEGEXIF inserts an APP1 Exif segment right after the SOI marker.
// byteOrder must be "II" (little-endian) or "MM" (big-endian).
func injectJPEGEXIF(t testing.TB, jpegBytes []byte, byteOrder string, orientation uint16, includeMakeAndGPS bool) []byte {
	t.Helper()
	if len(jpegBytes) < 2 || jpegBytes[0] != 0xFF || jpegBytes[1] != 0xD8 {
		t.Fatal("not a JPEG")
	}
	var bo binary.ByteOrder
	switch byteOrder {
	case "II":
		bo = binary.LittleEndian
	case "MM":
		bo = binary.BigEndian
	default:
		t.Fatalf("bad byteOrder %q", byteOrder)
	}

	var tiff bytes.Buffer
	tiff.WriteString(byteOrder)
	_ = binary.Write(&tiff, bo, uint16(42))
	_ = binary.Write(&tiff, bo, uint32(8)) // IFD0 offset

	entries := 1
	if includeMakeAndGPS {
		entries = 3
	}
	ifdSize := 2 + entries*12 + 4
	dataStart := uint32(8 + ifdSize)
	cameraMake := "ExamplePhone\x00"
	gpsOff := dataStart + uint32(len(cameraMake))

	_ = binary.Write(&tiff, bo, uint16(entries))
	// Entry 1: Orientation (0x0112), SHORT (3), count 1.
	_ = binary.Write(&tiff, bo, uint16(0x0112))
	_ = binary.Write(&tiff, bo, uint16(3))
	_ = binary.Write(&tiff, bo, uint32(1))
	_ = binary.Write(&tiff, bo, orientation)
	_ = binary.Write(&tiff, bo, uint16(0))

	if includeMakeAndGPS {
		// Entry 2: Make (0x010F), ASCII (2).
		_ = binary.Write(&tiff, bo, uint16(0x010F))
		_ = binary.Write(&tiff, bo, uint16(2))
		_ = binary.Write(&tiff, bo, uint32(len(cameraMake)))
		_ = binary.Write(&tiff, bo, dataStart)

		// Entry 3: GPSInfo IFD pointer (0x8825), LONG (4).
		_ = binary.Write(&tiff, bo, uint16(0x8825))
		_ = binary.Write(&tiff, bo, uint16(4))
		_ = binary.Write(&tiff, bo, uint32(1))
		_ = binary.Write(&tiff, bo, gpsOff)
	}
	_ = binary.Write(&tiff, bo, uint32(0)) // next IFD offset = 0

	if includeMakeAndGPS {
		tiff.WriteString(cameraMake)
		// GPS sub-IFD with 1 tag: GPSLatitudeRef (0x0001) = "N\x00".
		_ = binary.Write(&tiff, bo, uint16(1))
		_ = binary.Write(&tiff, bo, uint16(0x0001))
		_ = binary.Write(&tiff, bo, uint16(2))
		_ = binary.Write(&tiff, bo, uint32(2))
		tiff.Write([]byte{'N', 0, 0, 0})
		_ = binary.Write(&tiff, bo, uint32(0))
	}

	app1Payload := append([]byte("Exif\x00\x00"), tiff.Bytes()...)
	var out bytes.Buffer
	out.Write(jpegBytes[:2])
	out.Write([]byte{0xFF, 0xE1})
	_ = binary.Write(&out, binary.BigEndian, uint16(len(app1Payload)+2))
	out.Write(app1Payload)
	out.Write(jpegBytes[2:])
	return out.Bytes()
}

func hasEXIFOrGPS(jpegBytes []byte) bool {
	if bytes.Contains(jpegBytes, []byte("Exif")) ||
		bytes.Contains(jpegBytes, []byte("GPS")) ||
		bytes.Contains(jpegBytes, []byte("ExamplePhone")) {
		return true
	}
	i := 2
	for i+1 < len(jpegBytes) {
		if jpegBytes[i] != 0xFF {
			break
		}
		for i < len(jpegBytes) && jpegBytes[i] == 0xFF {
			i++
		}
		if i >= len(jpegBytes) {
			break
		}
		m := jpegBytes[i]
		i++
		if m == 0xD9 || m == 0xDA {
			break
		}
		if m == 0x00 || m == 0x01 || m == 0xD8 || (m >= 0xD0 && m <= 0xD7) {
			continue
		}
		if m >= 0xE1 && m <= 0xEF {
			return true
		}
		if i+2 > len(jpegBytes) {
			break
		}
		segLen := int(binary.BigEndian.Uint16(jpegBytes[i : i+2]))
		if segLen < 2 {
			break
		}
		i += segLen
	}
	return false
}

func decodeStoredJPEG(t testing.TB, b []byte) image.Image {
	t.Helper()
	img, err := jpeg.Decode(bytes.NewReader(b))
	if err != nil {
		t.Fatalf("stored receipt is not a valid JPEG: %v", err)
	}
	return img
}

func assertRGBNear(t testing.TB, got color.Color, wantR, wantG, wantB uint8, label string) {
	t.Helper()
	r32, g32, b32, _ := got.RGBA()
	r, g, b := int(r32>>8), int(g32>>8), int(b32>>8)
	diff := func(a, b int) int {
		if a > b {
			return a - b
		}
		return b - a
	}
	const tol = 30
	if diff(r, int(wantR)) > tol || diff(g, int(wantG)) > tol || diff(b, int(wantB)) > tol {
		t.Errorf("%s RGB = (%d,%d,%d), want ~(%d,%d,%d)", label, r, g, b, wantR, wantG, wantB)
	}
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

	green := color.NRGBA{R: 30, G: 190, B: 60, A: 255}
	imageTypes := []struct {
		name string
		data []byte
	}{
		{"png", makeSolidPNG(t, 40, 30, green)},
		{"jpeg", makeSolidJPEG(t, 40, 30, green, 90)},
		{"gif", makeSolidGIF(t, 40, 30, green)},
		{"webp", makeSolidWebP(40, 30, green)},
	}
	for _, tc := range imageTypes {
		t.Run(tc.name, func(t *testing.T) {
			// A hostile client name must never reach storage; images store as receipt_<random>.jpg.
			e, err := f.svc.Create(ctx, f.accountA, f.userA, receiptInput(f, newFile(t, tc.data, "../../etc/passwd; evil name.exe")))
			if err != nil {
				t.Fatalf("Create failed: %v", err)
			}
			if !strings.HasPrefix(e.ReceiptName, "receipt_") || !strings.HasSuffix(e.ReceiptName, ".jpg") {
				t.Errorf("stored name = %q, want receipt_<random>.jpg", e.ReceiptName)
			}
			if strings.Contains(e.ReceiptName, "evil") || strings.Contains(e.ReceiptName, "passwd") || strings.Contains(e.ReceiptName, "/") {
				t.Errorf("stored name %q leaks the client filename", e.ReceiptName)
			}

			rc, ct, name, err := f.svc.OpenReceipt(ctx, f.accountA, e.ID)
			if err != nil {
				t.Fatalf("OpenReceipt failed: %v", err)
			}
			defer rc.Close()
			got, _ := io.ReadAll(rc)
			if ct != "image/jpeg" || name != e.ReceiptName {
				t.Errorf("OpenReceipt ct=%q name=%q, want image/jpeg and %q", ct, name, e.ReceiptName)
			}
			if hasEXIFOrGPS(got) {
				t.Errorf("stored JPEG still carries APP1/EXIF")
			}
			img := decodeStoredJPEG(t, got)
			if img.Bounds().Dx() != 40 || img.Bounds().Dy() != 30 {
				t.Errorf("decoded bounds = %v, want 40x30", img.Bounds())
			}
			assertRGBNear(t, img.At(20, 15), 30, 190, 60, tc.name)
		})
	}

	passthroughTypes := []struct {
		name    string
		data    []byte
		wantExt string
		wantCT  string
	}{
		{"pdf", padded(pdfHead, 64), "pdf", "application/pdf"},
		{"heic", padded(heicHead, 64), "heic", "image/heic"},
		{"heif", padded(heifHead, 64), "heif", "image/heif"},
		{"avif", padded(avifHead, 64), "avif", "image/avif"},
	}
	for _, tc := range passthroughTypes {
		t.Run(tc.name, func(t *testing.T) {
			e, err := f.svc.Create(ctx, f.accountA, f.userA, receiptInput(f, newFile(t, tc.data, "scan."+tc.wantExt)))
			if err != nil {
				t.Fatalf("Create failed: %v", err)
			}
			if !strings.HasPrefix(e.ReceiptName, "receipt_") || !strings.HasSuffix(e.ReceiptName, "."+tc.wantExt) {
				t.Errorf("stored name = %q, want receipt_<random>.%s", e.ReceiptName, tc.wantExt)
			}
			rc, ct, name, err := f.svc.OpenReceipt(ctx, f.accountA, e.ID)
			if err != nil {
				t.Fatalf("OpenReceipt failed: %v", err)
			}
			defer rc.Close()
			got, _ := io.ReadAll(rc)
			if !bytes.Equal(got, tc.data) {
				t.Errorf("OpenReceipt bytes differ: got %d, want %d", len(got), len(tc.data))
			}
			if ct != tc.wantCT || name != e.ReceiptName {
				t.Errorf("OpenReceipt ct=%q name=%q, want %q and %q", ct, name, tc.wantCT, e.ReceiptName)
			}
		})
	}
}

func TestReceiptExactlyFiveMiBAccepted(t *testing.T) {
	ctx := context.Background()
	for _, tc := range []struct {
		name string
		head []byte
		file string
	}{
		{"pdf", pdfHead, "doc.pdf"},
		{"heic", heicHead, "photo.heic"},
	} {
		t.Run(tc.name+" exact 5 MiB", func(t *testing.T) {
			f := newFixture(t, nil)
			data := padded(tc.head, int(ledger.MaxReceiptBytes))
			e, err := f.svc.Create(ctx, f.accountA, f.userA, receiptInput(f, newFile(t, data, tc.file)))
			if err != nil {
				t.Fatalf("5 MiB %s rejected: %v", tc.name, err)
			}
			rc, _, _, err := f.svc.OpenReceipt(ctx, f.accountA, e.ID)
			if err != nil {
				t.Fatal(err)
			}
			defer rc.Close()
			got, _ := io.ReadAll(rc)
			if !bytes.Equal(got, data) {
				t.Errorf("stored %s differs from uploaded bytes", tc.name)
			}
		})

		t.Run(tc.name+" 5 MiB plus 1 rejected", func(t *testing.T) {
			f := newFixture(t, nil)
			data := padded(tc.head, int(ledger.MaxReceiptBytes)+1)
			_, err := f.svc.Create(ctx, f.accountA, f.userA, receiptInput(f, newFile(t, data, tc.file)))
			var ve *ledger.ValidationError
			if !errors.As(err, &ve) {
				t.Fatalf("err = %v, want ValidationError", err)
			}
			if fe, ok := ve.HasField("receipt"); !ok || fe.Reason != ledger.ReasonReceiptTooLarge {
				t.Errorf("receipt error = %+v, want %q", fe, ledger.ReasonReceiptTooLarge)
			}
			if storedFileCount(t, f) != 0 {
				t.Errorf("stored file after rejection")
			}
		})
	}
}

func TestReceiptPhotoSizeLimits(t *testing.T) {
	ctx := context.Background()
	validJPG := makeSolidJPEG(t, 120, 80, color.NRGBA{R: 100, G: 120, B: 140, A: 255}, 85)

	t.Run("25 MiB photo accepted and stored as small JPEG", func(t *testing.T) {
		f := newFixture(t, nil)
		big := make([]byte, ledger.MaxPhotoReceiptBytes)
		copy(big, validJPG)
		e, err := f.svc.Create(ctx, f.accountA, f.userA, receiptInput(f, newFile(t, big, "phone.jpg")))
		if err != nil {
			t.Fatalf("25 MiB JPEG rejected: %v", err)
		}
		if !strings.HasSuffix(e.ReceiptName, ".jpg") {
			t.Errorf("stored name = %q, want .jpg", e.ReceiptName)
		}
		rc, _, _, err := f.svc.OpenReceipt(ctx, f.accountA, e.ID)
		if err != nil {
			t.Fatal(err)
		}
		defer rc.Close()
		out, _ := io.ReadAll(rc)
		if int64(len(out)) > ledger.MaxReceiptBytes {
			t.Errorf("stored JPEG size %d > 5 MiB", len(out))
		}
		_ = decodeStoredJPEG(t, out)
	})

	t.Run("25 MiB plus 1 byte JPEG refused", func(t *testing.T) {
		f := newFixture(t, nil)
		over := make([]byte, ledger.MaxPhotoReceiptBytes+1)
		copy(over, validJPG)
		_, err := f.svc.Create(ctx, f.accountA, f.userA, receiptInput(f, newFile(t, over, "too-big.jpg")))
		var ve *ledger.ValidationError
		if !errors.As(err, &ve) {
			t.Fatalf("err = %v, want ValidationError", err)
		}
		if fe, ok := ve.HasField("receipt"); !ok || fe.Reason != ledger.ReasonReceiptPhotoTooLarge {
			t.Errorf("receipt error = %+v, want %q", fe, ledger.ReasonReceiptPhotoTooLarge)
		}
		if storedFileCount(t, f) != 0 {
			t.Errorf("stored file after rejection")
		}
	})

	t.Run("25 MiB plus 1 byte PNG refused", func(t *testing.T) {
		f := newFixture(t, nil)
		validPNG := makeSolidPNG(t, 40, 40, color.NRGBA{R: 10, G: 20, B: 30, A: 255})
		over := make([]byte, ledger.MaxPhotoReceiptBytes+1)
		copy(over, validPNG)
		_, err := f.svc.Create(ctx, f.accountA, f.userA, receiptInput(f, newFile(t, over, "too-big.png")))
		var ve *ledger.ValidationError
		if !errors.As(err, &ve) {
			t.Fatalf("err = %v, want ValidationError", err)
		}
		if fe, ok := ve.HasField("receipt"); !ok || fe.Reason != ledger.ReasonReceiptPhotoTooLarge {
			t.Errorf("receipt error = %+v, want %q", fe, ledger.ReasonReceiptPhotoTooLarge)
		}
	})
}

func TestReceiptPixelLimitsRefusedBeforeDecode(t *testing.T) {
	ctx := context.Background()
	cases := []struct {
		name string
		w, h uint32
	}{
		{"over 40M pixels (8000x5001)", 8000, 5001},
		{"side over 20000 (20001x1)", 20001, 1},
		{"side over 20000 (1x20001)", 1, 20001},
		{"both over (20000x2001)", 20000, 2001},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			f := newFixture(t, nil)
			// Header-only PNG proves DecodeConfig refuses before Decode runs (Decode would fail EOF).
			data := makePNGHeaderOnly(tc.w, tc.h)
			_, err := f.svc.Create(ctx, f.accountA, f.userA, receiptInput(f, newFile(t, data, "bomb.png")))
			var ve *ledger.ValidationError
			if !errors.As(err, &ve) {
				t.Fatalf("err = %v, want ValidationError", err)
			}
			if fe, ok := ve.HasField("receipt"); !ok || fe.Reason != ledger.ReasonReceiptPixels {
				t.Errorf("receipt error = %+v, want %q", fe, ledger.ReasonReceiptPixels)
			}
			if storedFileCount(t, f) != 0 {
				t.Errorf("stored file after pixel rejection")
			}
		})
	}
}

func TestReceiptEXIFOrientationAllEight(t *testing.T) {
	ctx := context.Background()
	// Expected upright image: 120x80 with 4 colored quadrants:
	// TL=Red, TR=Green, BL=Blue, BR=Yellow.
	const w, h = 120, 80
	upright := image.NewNRGBA(image.Rect(0, 0, w, h))
	red := color.NRGBA{R: 220, G: 20, B: 20, A: 255}
	green := color.NRGBA{R: 20, G: 200, B: 20, A: 255}
	blue := color.NRGBA{R: 20, G: 20, B: 220, A: 255}
	yellow := color.NRGBA{R: 230, G: 220, B: 20, A: 255}
	for y := range h {
		for x := range w {
			var c color.NRGBA
			switch {
			case x < w/2 && y < h/2:
				c = red
			case x >= w/2 && y < h/2:
				c = green
			case x < w/2 && y >= h/2:
				c = blue
			default:
				c = yellow
			}
			upright.SetNRGBA(x, y, c)
		}
	}

	// Build raw pixel buffer for each EXIF orientation tag 1..8 (exact inverse transform).
	rawForOrientation := func(o uint16) *image.NRGBA {
		var raw *image.NRGBA
		if o >= 5 {
			raw = image.NewNRGBA(image.Rect(0, 0, h, w))
		} else {
			raw = image.NewNRGBA(image.Rect(0, 0, w, h))
		}
		rw, rh := raw.Bounds().Dx(), raw.Bounds().Dy()
		for sy := range rh {
			for sx := range rw {
				var ux, uy int
				switch o {
				case 1:
					ux, uy = sx, sy
				case 2:
					ux, uy = w-1-sx, sy
				case 3:
					ux, uy = w-1-sx, h-1-sy
				case 4:
					ux, uy = sx, h-1-sy
				case 5:
					ux, uy = sy, sx
				case 6:
					ux, uy = w-1-sy, sx
				case 7:
					ux, uy = w-1-sy, h-1-sx
				case 8:
					ux, uy = sy, h-1-sx
				}
				raw.SetNRGBA(sx, sy, upright.NRGBAAt(ux, uy))
			}
		}
		return raw
	}

	for _, bo := range []string{"II", "MM"} {
		for o := uint16(1); o <= 8; o++ {
			t.Run(bo+" orientation "+string(rune('0'+o)), func(t *testing.T) {
				f := newFixture(t, nil)
				var rawBuf bytes.Buffer
				if err := jpeg.Encode(&rawBuf, rawForOrientation(o), &jpeg.Options{Quality: 95}); err != nil {
					t.Fatal(err)
				}
				withEXIF := injectJPEGEXIF(t, rawBuf.Bytes(), bo, o, false)
				e, err := f.svc.Create(ctx, f.accountA, f.userA, receiptInput(f, newFile(t, withEXIF, "rot.jpg")))
				if err != nil {
					t.Fatalf("Create failed: %v", err)
				}
				rc, _, _, err := f.svc.OpenReceipt(ctx, f.accountA, e.ID)
				if err != nil {
					t.Fatal(err)
				}
				defer rc.Close()
				stored, _ := io.ReadAll(rc)
				if hasEXIFOrGPS(stored) {
					t.Errorf("EXIF still present in output")
				}
				got := decodeStoredJPEG(t, stored)
				if got.Bounds().Dx() != w || got.Bounds().Dy() != h {
					t.Fatalf("output dims = %dx%d, want %dx%d", got.Bounds().Dx(), got.Bounds().Dy(), w, h)
				}
				assertRGBNear(t, got.At(w/4, h/4), 220, 20, 20, "TL")
				assertRGBNear(t, got.At(3*w/4, h/4), 20, 200, 20, "TR")
				assertRGBNear(t, got.At(w/4, 3*h/4), 20, 20, 220, "BL")
				assertRGBNear(t, got.At(3*w/4, 3*h/4), 230, 220, 20, "BR")
			})
		}
	}
}

func TestReceiptAlphaFlattenedOnWhite(t *testing.T) {
	ctx := context.Background()

	t.Run("PNG with transparent, 50% red, and opaque blue", func(t *testing.T) {
		f := newFixture(t, nil)
		img := image.NewNRGBA(image.Rect(0, 0, 90, 30))
		for y := range 30 {
			for x := range 90 {
				switch {
				case x < 30:
					img.SetNRGBA(x, y, color.NRGBA{R: 0, G: 0, B: 0, A: 0})
				case x < 60:
					img.SetNRGBA(x, y, color.NRGBA{R: 255, G: 0, B: 0, A: 128})
				default:
					img.SetNRGBA(x, y, color.NRGBA{R: 0, G: 40, B: 220, A: 255})
				}
			}
		}
		var buf bytes.Buffer
		if err := png.Encode(&buf, img); err != nil {
			t.Fatal(err)
		}
		e, err := f.svc.Create(ctx, f.accountA, f.userA, receiptInput(f, newFile(t, buf.Bytes(), "alpha.png")))
		if err != nil {
			t.Fatal(err)
		}
		rc, _, _, err := f.svc.OpenReceipt(ctx, f.accountA, e.ID)
		if err != nil {
			t.Fatal(err)
		}
		defer rc.Close()
		b, _ := io.ReadAll(rc)
		got := decodeStoredJPEG(t, b)
		assertRGBNear(t, got.At(15, 15), 255, 255, 255, "transparent -> white")
		assertRGBNear(t, got.At(45, 15), 255, 127, 127, "50% red over white -> pink")
		assertRGBNear(t, got.At(75, 15), 0, 40, 220, "opaque blue")
	})

	t.Run("transparent WebP flattened on white", func(t *testing.T) {
		f := newFixture(t, nil)
		wb := makeSolidWebP(40, 40, color.NRGBA{R: 0, G: 0, B: 0, A: 0})
		e, err := f.svc.Create(ctx, f.accountA, f.userA, receiptInput(f, newFile(t, wb, "alpha.webp")))
		if err != nil {
			t.Fatal(err)
		}
		rc, _, _, err := f.svc.OpenReceipt(ctx, f.accountA, e.ID)
		if err != nil {
			t.Fatal(err)
		}
		defer rc.Close()
		b, _ := io.ReadAll(rc)
		got := decodeStoredJPEG(t, b)
		assertRGBNear(t, got.At(20, 20), 255, 255, 255, "transparent webp -> white")
	})
}

func TestReceiptGIFFirstFrame(t *testing.T) {
	f := newFixture(t, nil)
	ctx := context.Background()
	frame0 := color.NRGBA{R: 20, G: 210, B: 40, A: 255}
	frame1 := color.NRGBA{R: 220, G: 20, B: 20, A: 255}
	anim := makeSolidGIF(t, 40, 40, frame0, frame1)

	e, err := f.svc.Create(ctx, f.accountA, f.userA, receiptInput(f, newFile(t, anim, "anim.gif")))
	if err != nil {
		t.Fatal(err)
	}
	rc, ct, _, err := f.svc.OpenReceipt(ctx, f.accountA, e.ID)
	if err != nil {
		t.Fatal(err)
	}
	defer rc.Close()
	if ct != "image/jpeg" {
		t.Fatalf("ct = %q, want image/jpeg", ct)
	}
	b, _ := io.ReadAll(rc)
	got := decodeStoredJPEG(t, b)
	assertRGBNear(t, got.At(20, 20), 20, 210, 40, "GIF first frame")
}

func TestReceiptDecodeFailureKeepsOldReceipt(t *testing.T) {
	ctx := context.Background()
	corruptCases := []struct {
		name string
		data []byte
		file string
	}{
		{"corrupt png", append(append([]byte{}, pngHead...), []byte("garbage-not-valid-png")...), "bad.png"},
		{"corrupt jpeg", append(append([]byte{}, jpegHead...), []byte("garbage-not-valid-jpeg")...), "bad.jpg"},
		{"corrupt gif", append(append([]byte{}, gifHead...), []byte("garbage")...), "bad.gif"},
		{"corrupt webp", append(append([]byte{}, webpHead...), []byte("garbage-not-valid-webp")...), "bad.webp"},
	}

	for _, tc := range corruptCases {
		t.Run("create "+tc.name, func(t *testing.T) {
			f := newFixture(t, nil)
			before, _ := f.app.CountRecords("ledger_entries")
			_, err := f.svc.Create(ctx, f.accountA, f.userA, receiptInput(f, newFile(t, tc.data, tc.file)))
			var ve *ledger.ValidationError
			if !errors.As(err, &ve) {
				t.Fatalf("err = %v, want ValidationError", err)
			}
			if fe, ok := ve.HasField("receipt"); !ok || fe.Reason != ledger.ReasonReceiptType {
				t.Errorf("receipt error = %+v, want %q", fe, ledger.ReasonReceiptType)
			}
			after, _ := f.app.CountRecords("ledger_entries")
			if before != after || storedFileCount(t, f) != 0 {
				t.Errorf("corrupt image wrote record or stored file")
			}
		})
	}

	t.Run("update keeps old receipt on decode failure", func(t *testing.T) {
		f := newFixture(t, nil)
		origPNG := makeSolidPNG(t, 40, 40, color.NRGBA{R: 15, G: 80, B: 200, A: 255})
		e, err := f.svc.Create(ctx, f.accountA, f.userA, receiptInput(f, newFile(t, origPNG, "ok.png")))
		if err != nil {
			t.Fatal(err)
		}
		oldKey := fileKey(t, f, e.ID)
		rc1, _, _, err := f.svc.OpenReceipt(ctx, f.accountA, e.ID)
		if err != nil {
			t.Fatal(err)
		}
		oldBytes, _ := io.ReadAll(rc1)
		_ = rc1.Close()

		bad := append(append([]byte{}, pngHead...), []byte("not-a-real-png-stream")...)
		_, err = f.svc.Update(ctx, f.accountA, e.ID, receiptInput(f, newFile(t, bad, "bad.png")))
		var ve *ledger.ValidationError
		if !errors.As(err, &ve) {
			t.Fatalf("Update err = %v, want ValidationError", err)
		}
		if fe, ok := ve.HasField("receipt"); !ok || fe.Reason != ledger.ReasonReceiptType {
			t.Errorf("receipt error = %+v, want %q", fe, ledger.ReasonReceiptType)
		}
		if fileKey(t, f, e.ID) != oldKey || !fileExists(t, f, oldKey) {
			t.Errorf("existing receipt was lost after decode failure")
		}
		rc2, _, _, err := f.svc.OpenReceipt(ctx, f.accountA, e.ID)
		if err != nil {
			t.Fatal(err)
		}
		newBytes, _ := io.ReadAll(rc2)
		_ = rc2.Close()
		if !bytes.Equal(oldBytes, newBytes) {
			t.Errorf("existing receipt bytes changed after failed update")
		}
	})
}

func TestReceiptScalingBoundaries(t *testing.T) {
	ctx := context.Background()
	cases := []struct {
		name         string
		inW, inH     int
		wantW, wantH int
	}{
		{"small 400x300 not upscaled", 400, 300, 400, 300},
		{"exact long side 2000x1500 unchanged", 2000, 1500, 2000, 1500},
		{"exact tall side 1500x2000 unchanged", 1500, 2000, 1500, 2000},
		{"4000x3000 scaled to 2000x1500", 4000, 3000, 2000, 1500},
		{"3000x4000 scaled to 1500x2000", 3000, 4000, 1500, 2000},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			f := newFixture(t, nil)
			src := makeSolidPNG(t, tc.inW, tc.inH, color.NRGBA{R: 120, G: 130, B: 140, A: 255})
			e, err := f.svc.Create(ctx, f.accountA, f.userA, receiptInput(f, newFile(t, src, "pic.png")))
			if err != nil {
				t.Fatalf("Create failed: %v", err)
			}
			rc, _, _, err := f.svc.OpenReceipt(ctx, f.accountA, e.ID)
			if err != nil {
				t.Fatal(err)
			}
			defer rc.Close()
			out, _ := io.ReadAll(rc)
			got := decodeStoredJPEG(t, out)
			if got.Bounds().Dx() != tc.wantW || got.Bounds().Dy() != tc.wantH {
				t.Errorf("dims = %dx%d, want %dx%d", got.Bounds().Dx(), got.Bounds().Dy(), tc.wantW, tc.wantH)
			}
		})
	}

	t.Run("12MP phone photo before and after size", func(t *testing.T) {
		f := newFixture(t, nil)
		const w, h = 4000, 3000
		img := image.NewRGBA(image.Rect(0, 0, w, h))
		rng := rand.New(rand.NewPCG(7, 13))
		// Textured receipt-like gray paper with crisp horizontal dark bands.
		for y := range h {
			isLine := (y/16)%4 == 1
			for x := range w {
				noise := uint8(rng.IntN(24))
				v := uint8(230 + noise/2)
				if isLine && x > 400 && x < w-400 {
					v = uint8(40 + noise)
				}
				off := img.PixOffset(x, y)
				img.Pix[off] = v
				img.Pix[off+1] = v
				img.Pix[off+2] = v
				img.Pix[off+3] = 255
			}
		}
		var buf bytes.Buffer
		if err := jpeg.Encode(&buf, img, &jpeg.Options{Quality: 95}); err != nil {
			t.Fatal(err)
		}
		withEXIF := injectJPEGEXIF(t, buf.Bytes(), "MM", 6, true)

		e, err := f.svc.Create(ctx, f.accountA, f.userA, receiptInput(f, newFile(t, withEXIF, "IMG_0001.JPG")))
		if err != nil {
			t.Fatalf("12 MP Create failed: %v", err)
		}
		rc, _, _, err := f.svc.OpenReceipt(ctx, f.accountA, e.ID)
		if err != nil {
			t.Fatal(err)
		}
		defer rc.Close()
		out, _ := io.ReadAll(rc)
		if hasEXIFOrGPS(out) {
			t.Errorf("12 MP output still has EXIF/GPS")
		}
		got := decodeStoredJPEG(t, out)
		// Input had Orientation=6 on 4000x3000 -> upright 3000x4000 -> scaled to 1500x2000.
		if got.Bounds().Dx() != 1500 || got.Bounds().Dy() != 2000 {
			t.Errorf("12 MP rotated dims = %dx%d, want 1500x2000", got.Bounds().Dx(), got.Bounds().Dy())
		}
		if int64(len(out)) >= int64(len(withEXIF)) || int64(len(out)) > ledger.MaxReceiptBytes {
			t.Errorf("unexpected output size: before=%d after=%d", len(withEXIF), len(out))
		}
		t.Logf("12 MP synthetic phone photo (4000x3000 JPEG q95 + EXIF): before=%d bytes (%.2f MiB), after=%d bytes (%.2f MiB, 1500x2000 JPEG q85, EXIF stripped)",
			len(withEXIF), float64(len(withEXIF))/(1024*1024), len(out), float64(len(out))/(1024*1024))
	})
}

func TestReceiptStripsEXIFAndGPS(t *testing.T) {
	f := newFixture(t, nil)
	ctx := context.Background()
	baseJPG := makeSolidJPEG(t, 200, 100, color.NRGBA{R: 50, G: 100, B: 150, A: 255}, 90)
	dirty := injectJPEGEXIF(t, baseJPG, "II", 1, true)
	if !hasEXIFOrGPS(dirty) {
		t.Fatal("fixture setup failed: expected dirty JPEG to contain EXIF/GPS")
	}

	e, err := f.svc.Create(ctx, f.accountA, f.userA, receiptInput(f, newFile(t, dirty, "gps.jpg")))
	if err != nil {
		t.Fatal(err)
	}
	rc, _, _, err := f.svc.OpenReceipt(ctx, f.accountA, e.ID)
	if err != nil {
		t.Fatal(err)
	}
	defer rc.Close()
	out, _ := io.ReadAll(rc)
	if hasEXIFOrGPS(out) {
		t.Errorf("stored JPEG still contains APP1/Exif/GPS/camera metadata")
	}
}

func TestReceiptBackupCarriesStoredJPEG(t *testing.T) {
	f := newFixture(t, nil)
	ctx := context.Background()

	largePNG := makeSolidPNG(t, 3000, 2000, color.NRGBA{R: 40, G: 120, B: 200, A: 128})
	e, err := f.svc.Create(ctx, f.accountA, f.userA, receiptInput(f, newFile(t, largePNG, "big-alpha.png")))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasSuffix(e.ReceiptName, ".jpg") {
		t.Fatalf("stored name = %q, want .jpg", e.ReceiptName)
	}

	rc, ct, _, err := f.svc.OpenReceipt(ctx, f.accountA, e.ID)
	if err != nil {
		t.Fatal(err)
	}
	storedBytes, _ := io.ReadAll(rc)
	_ = rc.Close()
	if ct != "image/jpeg" {
		t.Fatalf("ct = %q, want image/jpeg", ct)
	}

	res := runBackup(t, f, f.accountA)
	zipPath := "receipts/" + e.ID + "/" + e.ReceiptName
	zipBytes, ok := res.files[zipPath]
	if !ok {
		t.Fatalf("backup missing %s", zipPath)
	}
	if !bytes.Equal(zipBytes, storedBytes) {
		t.Errorf("backup receipt bytes differ from stored JPEG (%d vs %d)", len(zipBytes), len(storedBytes))
	}
	if hasEXIFOrGPS(zipBytes) {
		t.Errorf("backup JPEG has EXIF")
	}
	gotImg := decodeStoredJPEG(t, zipBytes)
	if gotImg.Bounds().Dx() != 2000 || gotImg.Bounds().Dy() != 1333 {
		t.Errorf("backup JPEG dims = %dx%d, want 2000x1333", gotImg.Bounds().Dx(), gotImg.Bounds().Dy())
	}

	sum := sha256.Sum256(storedBytes)
	wantHash := hex.EncodeToString(sum[:])
	foundManifest := false
	for _, mf := range res.manifest.Files {
		if mf.Path == zipPath {
			foundManifest = true
			if mf.Bytes != int64(len(storedBytes)) || mf.SHA256 != wantHash {
				t.Errorf("manifest = %+v, want bytes=%d sha256=%s", mf, len(storedBytes), wantHash)
			}
		}
	}
	if !foundManifest {
		t.Errorf("manifest missing entry for %s", zipPath)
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
		{"5 MiB plus 1 byte pdf", padded(pdfHead, int(ledger.MaxReceiptBytes)+1), "big.pdf", ledger.ReasonReceiptTooLarge},
		{"25 MiB plus 1 byte png", padded(pngHead, int(ledger.MaxPhotoReceiptBytes)+1), "big.png", ledger.ReasonReceiptPhotoTooLarge},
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
	e, err := f.svc.Create(ctx, f.accountA, f.userA, receiptInput(f, newFile(t, makeSolidPNG(t, 20, 20, color.NRGBA{R: 1, G: 2, B: 3, A: 255}), "a.png")))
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

	e, err := f.svc.Create(ctx, f.accountA, f.userA, receiptInput(f, newFile(t, makeSolidPNG(t, 20, 20, color.NRGBA{R: 10, G: 20, B: 30, A: 255}), "a.png")))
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

	// Replace with PDF: the old file disappears from storage.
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
	in = receiptInput(f, newFile(t, makeSolidJPEG(t, 20, 20, color.NRGBA{R: 50, G: 60, B: 70, A: 255}, 85), "c.jpg"))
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

	e, err := f.svc.Create(ctx, f.accountA, f.userA, receiptInput(f, newFile(t, makeSolidPNG(t, 20, 20, color.NRGBA{R: 10, G: 20, B: 30, A: 255}), "a.png")))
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
