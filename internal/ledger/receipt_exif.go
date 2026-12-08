package ledger

import (
	"encoding/binary"
	"image"
	"io"
)

// readJPEGOrientation inspects JPEG APP1 EXIF metadata for the TIFF Orientation
// tag (0x0112) and returns its value (1..8). Missing, truncated, or malformed
// metadata returns 1 so decoding proceeds normally.
func readJPEGOrientation(r io.Reader) int {
	var hdr [2]byte
	if _, err := io.ReadFull(r, hdr[:]); err != nil || hdr[0] != 0xFF || hdr[1] != 0xD8 {
		return 1
	}

	var b [2]byte
	for range 256 {
		// Scan to the next marker prefix 0xFF.
		for {
			if _, err := io.ReadFull(r, b[:1]); err != nil {
				return 1
			}
			if b[0] == 0xFF {
				break
			}
		}
		// Consume any 0xFF padding bytes before the marker code.
		var m byte
		for {
			if _, err := io.ReadFull(r, b[:1]); err != nil {
				return 1
			}
			if b[0] != 0xFF {
				m = b[0]
				break
			}
		}

		if m == 0xD9 || m == 0xDA { // EOI or SOS (start of image scan data)
			return 1
		}
		if m == 0x00 || m == 0x01 || m == 0xD8 || (m >= 0xD0 && m <= 0xD7) {
			continue
		}

		if _, err := io.ReadFull(r, b[:2]); err != nil {
			return 1
		}
		segLen := int(binary.BigEndian.Uint16(b[:2]))
		if segLen < 2 {
			return 1
		}
		payloadLen := segLen - 2

		if m == 0xE1 && payloadLen >= 14 {
			payload := make([]byte, payloadLen)
			if _, err := io.ReadFull(r, payload); err != nil {
				return 1
			}
			if string(payload[:6]) == "Exif\x00\x00" {
				if o := parseTIFFOrientation(payload[6:]); o >= 1 && o <= 8 {
					return o
				}
			}
			continue
		}

		if _, err := io.CopyN(io.Discard, r, int64(payloadLen)); err != nil {
			return 1
		}
	}
	return 1
}

func parseTIFFOrientation(tiff []byte) int {
	if len(tiff) < 8 {
		return 0
	}
	var bo binary.ByteOrder
	switch string(tiff[0:2]) {
	case "II":
		bo = binary.LittleEndian
	case "MM":
		bo = binary.BigEndian
	default:
		return 0
	}
	if bo.Uint16(tiff[2:4]) != 42 {
		return 0
	}
	ifdOff := int(bo.Uint32(tiff[4:8]))
	if ifdOff < 8 || ifdOff+2 > len(tiff) {
		return 0
	}
	count := int(bo.Uint16(tiff[ifdOff : ifdOff+2]))
	for i := range count {
		off := ifdOff + 2 + i*12
		if off+12 > len(tiff) {
			break
		}
		tag := bo.Uint16(tiff[off : off+2])
		if tag != 0x0112 {
			continue
		}
		typ := bo.Uint16(tiff[off+2 : off+4])
		num := bo.Uint32(tiff[off+4 : off+8])
		if typ == 3 && num == 1 {
			val := int(bo.Uint16(tiff[off+8 : off+10]))
			if val >= 1 && val <= 8 {
				return val
			}
		}
		return 0
	}
	return 0
}

// applyOrientation returns a new RGBA image rotated/flipped according to EXIF
// orientation 1..8 so the pixels appear upright. src must have Min == (0, 0).
func applyOrientation(src *image.RGBA, orientation int) *image.RGBA {
	if orientation <= 1 || orientation > 8 {
		return src
	}
	w, h := src.Bounds().Dx(), src.Bounds().Dy()
	var dst *image.RGBA
	if orientation >= 5 {
		dst = image.NewRGBA(image.Rect(0, 0, h, w))
	} else {
		dst = image.NewRGBA(image.Rect(0, 0, w, h))
	}
	dw, dh := dst.Bounds().Dx(), dst.Bounds().Dy()
	for dy := range dh {
		for dx := range dw {
			var sx, sy int
			switch orientation {
			case 2: // flip horizontally
				sx, sy = w-1-dx, dy
			case 3: // rotate 180
				sx, sy = w-1-dx, h-1-dy
			case 4: // flip vertically
				sx, sy = dx, h-1-dy
			case 5: // transpose
				sx, sy = dy, dx
			case 6: // rotate 90 CW
				sx, sy = dy, h-1-dx
			case 7: // transverse
				sx, sy = w-1-dy, h-1-dx
			case 8: // rotate 270 CW (90 CCW)
				sx, sy = w-1-dy, dx
			}
			si := src.PixOffset(sx, sy)
			di := dst.PixOffset(dx, dy)
			copy(dst.Pix[di:di+4], src.Pix[si:si+4])
		}
	}
	return dst
}
