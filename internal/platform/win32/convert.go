package win32

import (
	"encoding/binary"
	"errors"
	"image"
	"image/color"
	"strings"
	"unicode/utf16"
)

// Conversions that need no Windows API, kept portable so they are tested on
// every OS.

// utf16ToByteOffset converts an offset in UTF-16 code units of s to a byte
// offset (IMM32 counts in UTF-16, Mago in UTF-8 bytes).
func utf16ToByteOffset(s string, units int) int {
	n := 0
	for i, r := range s {
		if n >= units {
			return i
		}
		n += utf16.RuneLen(r)
	}
	return len(s)
}

// IMM32 clause attributes (GCS_COMPATTR), one per UTF-16 unit.
const (
	attrTargetConverted    = 1
	attrTargetNotConverted = 3
)

// preeditCaret returns the part of the composition to highlight, as byte
// offsets: the clause being converted (the IME's target) if there is one,
// else the cursor.
func preeditCaret(s string, cursor int, attrs []byte) (start, end int) {
	first, last := -1, -1
	for i, a := range attrs {
		if a == attrTargetConverted || a == attrTargetNotConverted {
			if first < 0 {
				first = i
			}
			last = i + 1
		}
	}
	if first >= 0 && (first > 0 || last < len(attrs)) {
		return utf16ToByteOffset(s, first), utf16ToByteOffset(s, last)
	}
	c := utf16ToByteOffset(s, cursor)
	return c, c
}

// toClipboardText and fromClipboardText convert line ends: Windows
// clipboard text uses CRLF.
func toClipboardText(s string) string {
	return strings.ReplaceAll(strings.ReplaceAll(s, "\r\n", "\n"), "\n", "\r\n")
}

func fromClipboardText(s string) string { return strings.ReplaceAll(s, "\r\n", "\n") }

// textChar collects WM_CHAR code units into text: it joins surrogate
// pairs and drops control characters (Enter, Tab, Backspace and Ctrl+key
// combinations arrive as keys).
type textChar struct{ high uint16 }

func (t *textChar) add(c uint16) string {
	switch {
	case c >= 0xd800 && c < 0xdc00:
		t.high = c
		return ""
	case c >= 0xdc00 && c < 0xe000:
		h := t.high
		t.high = 0
		if h == 0 {
			return ""
		}
		return string(utf16.DecodeRune(rune(h), rune(c)))
	}
	t.high = 0
	if c < 0x20 || c == 0x7f || c >= 0x80 && c < 0xa0 {
		return ""
	}
	return string(rune(c))
}

var errDIB = errors.New("win32: unsupported clipboard bitmap")

// decodeDIB reads a packed DIB (CF_DIB or CF_DIBV5: a BITMAPINFOHEADER or
// a later version, masks, pixels) with 24 or 32 bits per pixel.
func decodeDIB(b []byte) (image.Image, error) {
	if len(b) < 40 {
		return nil, errDIB
	}
	le := binary.LittleEndian
	hsize := int(le.Uint32(b))
	w, h := int(int32(le.Uint32(b[4:]))), int(int32(le.Uint32(b[8:])))
	bpp, comp := int(le.Uint16(b[14:])), le.Uint32(b[16:])
	if hsize < 40 || hsize > len(b) || w <= 0 || h == 0 || (bpp != 24 && bpp != 32) {
		return nil, errDIB
	}
	off := hsize
	masks := [4]uint32{0xff0000, 0xff00, 0xff, 0}
	switch comp {
	case 0: // BI_RGB
	case 3, 6: // BI_BITFIELDS, BI_ALPHABITFIELDS
		if bpp != 32 {
			return nil, errDIB
		}
		if hsize == 40 { // masks follow the header
			n := 3
			if comp == 6 {
				n = 4
			}
			if len(b) < off+4*n {
				return nil, errDIB
			}
			for i := range n {
				masks[i] = le.Uint32(b[off+4*i:])
			}
			off += 4 * n
		} else if hsize >= 56 { // V4/V5 headers carry the masks
			for i := range 4 {
				masks[i] = le.Uint32(b[40+4*i:])
			}
		}
	default:
		return nil, errDIB
	}
	topDown := h < 0
	if topDown {
		h = -h
	}
	stride := (w*bpp/8 + 3) &^ 3
	if len(b) < off+stride*h {
		return nil, errDIB
	}
	m := image.NewNRGBA(image.Rect(0, 0, w, h))
	opaque := true
	for y := range h {
		row := b[off+stride*y:]
		dy := h - 1 - y
		if topDown {
			dy = y
		}
		for x := range w {
			var c color.NRGBA
			if bpp == 24 {
				p := row[x*3:]
				c = color.NRGBA{p[2], p[1], p[0], 0xff}
			} else {
				v := le.Uint32(row[x*4:])
				c = color.NRGBA{field(v, masks[0]), field(v, masks[1]), field(v, masks[2]), 0xff}
				if comp == 0 || masks[3] != 0 {
					a := uint8(v >> 24)
					if masks[3] != 0 {
						a = field(v, masks[3])
					}
					c.A = a
					if a != 0 {
						opaque = false
					}
				}
			}
			m.SetNRGBA(x, dy, c)
		}
	}
	if bpp == 32 && opaque { // alpha all zero: the writer did not use it
		for i := 3; i < len(m.Pix); i += 4 {
			m.Pix[i] = 0xff
		}
	}
	return m, nil
}

// field extracts an 8-bit channel by mask.
func field(v, mask uint32) uint8 {
	if mask == 0 {
		return 0
	}
	shift := 0
	for mask>>shift&1 == 0 {
		shift++
	}
	bits := 0
	for mask>>(shift+bits)&1 == 1 {
		bits++
	}
	x := (v & mask) >> shift
	if bits >= 8 {
		return uint8(x >> (bits - 8))
	}
	return uint8(x * 255 / (1<<bits - 1))
}

// encodeDIBV5 writes m as a bottom-up 32-bit CF_DIBV5 with straight alpha;
// Windows makes CF_DIB and CF_BITMAP from it for older readers.
func encodeDIBV5(m image.Image) []byte {
	r := m.Bounds()
	w, h := r.Dx(), r.Dy()
	const hsize = 124
	b := make([]byte, hsize+w*h*4)
	le := binary.LittleEndian
	le.PutUint32(b, hsize)
	le.PutUint32(b[4:], uint32(w))
	le.PutUint32(b[8:], uint32(h))
	le.PutUint16(b[12:], 1)  // planes
	le.PutUint16(b[14:], 32) // bits
	le.PutUint32(b[16:], 3)  // BI_BITFIELDS
	le.PutUint32(b[20:], uint32(w*h*4))
	le.PutUint32(b[40:], 0x00ff0000) // red mask
	le.PutUint32(b[44:], 0x0000ff00)
	le.PutUint32(b[48:], 0x000000ff)
	le.PutUint32(b[52:], 0xff000000)
	le.PutUint32(b[56:], 0x73524742) // LCS_sRGB
	le.PutUint32(b[108:], 4)         // LCS_GM_IMAGES
	for y := range h {
		row := b[hsize+(h-1-y)*w*4:]
		for x := range w {
			c := color.NRGBAModel.Convert(m.At(r.Min.X+x, r.Min.Y+y)).(color.NRGBA)
			row[x*4], row[x*4+1], row[x*4+2], row[x*4+3] = c.B, c.G, c.R, c.A
		}
	}
	return b
}
