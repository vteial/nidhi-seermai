package ledger

import (
	"bytes"
	"image"
	"image/jpeg"
	"image/png"
	"io"
	"math/rand/v2"
	"strings"
	"testing"

	"github.com/pocketbase/pocketbase/tools/filesystem"
)

type bytesFileReader struct{ data []byte }

type nopReadSeekCloser struct{ *bytes.Reader }

func (nopReadSeekCloser) Close() error { return nil }

func (r bytesFileReader) Open() (io.ReadSeekCloser, error) {
	return nopReadSeekCloser{bytes.NewReader(r.data)}, nil
}

func TestExceedsPixelLimit(t *testing.T) {
	tests := []struct {
		name string
		w, h int
		want bool
	}{
		{"exact 40M square-ish", 8000, 5000, false},
		{"exact 40M at max side", 20000, 2000, false},
		{"one pixel row over 40M", 8000, 5001, true},
		{"one column over 40M", 2000, 20001, true},
		{"width over 20000 with small pixel count", 20001, 1, true},
		{"height over 20000 with small pixel count", 1, 20001, true},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			if got := exceedsPixelLimit(tc.w, tc.h); got != tc.want {
				t.Errorf("exceedsPixelLimit(%d, %d) = %v, want %v", tc.w, tc.h, got, tc.want)
			}
		})
	}
}

func TestReceiptEncodeQualityRetryAndRefusal(t *testing.T) {
	// High-entropy noise at 2000x2000 stresses JPEG encoding (largest byte output at max long side).
	img := image.NewRGBA(image.Rect(0, 0, 2000, 2000))
	rng := rand.New(rand.NewPCG(42, 99))
	for i := 0; i < len(img.Pix); i += 4 {
		v := rng.Uint32()
		img.Pix[i] = byte(v)
		img.Pix[i+1] = byte(v >> 8)
		img.Pix[i+2] = byte(v >> 16)
		img.Pix[i+3] = 255
	}

	var buf95 bytes.Buffer
	if err := jpeg.Encode(&buf95, img, &jpeg.Options{Quality: 95}); err != nil {
		t.Fatal(err)
	}
	inputBytes := buf95.Bytes()

	// Normal 5 MiB cap: even worst-case 2000x2000 noise encodes well under 5 MiB.
	inFile := &filesystem.File{Reader: bytesFileReader{inputBytes}, Name: "noise.jpg", OriginalName: "noise.jpg"}
	stored, reason := validateReceipt(inFile)
	if reason != "" {
		t.Fatalf("2000x2000 noise failed under 5 MiB cap: reason=%q", reason)
	}
	if stored.Size > MaxReceiptBytes || !strings.HasSuffix(stored.Name, ".jpg") {
		t.Errorf("stored size=%d name=%q, want <= %d and .jpg", stored.Size, stored.Name, MaxReceiptBytes)
	}

	// Verify q75 retry path deterministically with lossless PNG source so q85/q75 sizes are exact.
	smallImg := image.NewRGBA(image.Rect(0, 0, 256, 256))
	for i := 0; i < len(smallImg.Pix); i += 4 {
		v := rng.Uint32()
		smallImg.Pix[i] = byte(v)
		smallImg.Pix[i+1] = byte(v >> 8)
		smallImg.Pix[i+2] = byte(v >> 16)
		smallImg.Pix[i+3] = 255
	}
	var sSrc, s85, s75 bytes.Buffer
	if err := png.Encode(&sSrc, smallImg); err != nil {
		t.Fatal(err)
	}
	if err := jpeg.Encode(&s85, smallImg, &jpeg.Options{Quality: 85}); err != nil {
		t.Fatal(err)
	}
	if err := jpeg.Encode(&s75, smallImg, &jpeg.Options{Quality: 75}); err != nil {
		t.Fatal(err)
	}
	if s75.Len() >= s85.Len() {
		t.Fatalf("expected q75 (%d) < q85 (%d)", s75.Len(), s85.Len())
	}

	// Budget between q75 and q85 -> succeeds via the q75 retry.
	retryCap := int64((s75.Len() + s85.Len()) / 2)
	retryFile := &filesystem.File{Reader: bytesFileReader{sSrc.Bytes()}, Name: "retry.png", OriginalName: "retry.png"}
	retried, reason := validateReceiptWithMaxOutput(retryFile, retryCap)
	if reason != "" {
		t.Fatalf("q75 retry failed with cap=%d (q75=%d q85=%d): reason=%q", retryCap, s75.Len(), s85.Len(), reason)
	}
	if retried.Size != int64(s75.Len()) {
		t.Errorf("retried size=%d, want exact q75 size %d", retried.Size, s75.Len())
	}

	// Budget strictly below q75 -> refused with ReasonReceiptTooLarge ({max}=5).
	tooTightCap := int64(s75.Len() - 1)
	tightFile := &filesystem.File{Reader: bytesFileReader{sSrc.Bytes()}, Name: "tight.png", OriginalName: "tight.png"}
	if _, reason := validateReceiptWithMaxOutput(tightFile, tooTightCap); reason != ReasonReceiptTooLarge {
		t.Errorf("expected ReasonReceiptTooLarge when q75 still exceeds cap, got %q", reason)
	}
}
