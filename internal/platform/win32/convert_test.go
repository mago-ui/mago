package win32

import (
	"encoding/binary"
	"image"
	"image/color"
	"testing"

	"github.com/mago-ui/mago/internal/platform"
)

func TestKeyFromLParam(t *testing.T) {
	lp := func(sc uint16, ext bool) uintptr {
		v := uintptr(sc) << 16
		if ext {
			v |= 1 << 24
		}
		return v
	}
	for _, c := range []struct {
		sc   uint16
		ext  bool
		want platform.Key
	}{
		{0x1e, false, platform.KeyA}, {0x10, false, platform.KeyQ}, {0x0b, false, platform.Key0},
		{0x1c, false, platform.KeyEnter}, {0x1c, true, platform.KeyNumpadEnter},
		{0x1d, false, platform.KeyControlLeft}, {0x1d, true, platform.KeyControlRight},
		{0x38, true, platform.KeyAltRight}, {0x48, false, platform.KeyNumpad8}, {0x48, true, platform.KeyUp},
		{0x45, false, platform.KeyPause}, {0x45, true, platform.KeyNumLock},
		{0x5b, true, platform.KeyMetaLeft}, {0x56, false, platform.KeyIntlBackslash},
		{0x37, true, platform.KeyPrintScreen}, {0x79, false, platform.KeyConvert},
	} {
		if got := keyFromLParam(lp(c.sc, c.ext) | 1); got != c.want {
			t.Errorf("scan %#x ext %v: %v, want %v", c.sc, c.ext, got, c.want)
		}
	}
	seen := map[platform.Key]uint16{}
	for sc, k := range scanKeys {
		if prev, ok := seen[k]; ok && k != platform.KeyPause {
			t.Errorf("%v from both %#x and %#x", k, prev, sc)
		}
		seen[k] = sc
	}
}

func TestPreeditCaret(t *testing.T) {
	s := "にほんご変換" // 6 UTF-16 units, 3 bytes each
	for _, c := range []struct {
		cursor     int
		attrs      []byte
		start, end int
	}{
		{3, nil, 9, 9},                        // cursor after ん
		{1 << 30, nil, len(s), len(s)},        // no cursor given: the end
		{0, []byte{0, 0, 0, 0, 1, 1}, 12, 18}, // converting 変換
		{6, []byte{1, 1, 1, 1, 1, 1}, 18, 18}, // everything is the target: show the cursor
		{2, []byte{2, 2, 3, 3, 2, 2}, 6, 12},  // target not converted yet
	} {
		start, end := preeditCaret(s, c.cursor, c.attrs)
		if start != c.start || end != c.end {
			t.Errorf("cursor %d attrs %v: %d..%d, want %d..%d", c.cursor, c.attrs, start, end, c.start, c.end)
		}
	}
	if got := utf16ToByteOffset("a😀b", 3); got != 5 { // the emoji is a surrogate pair
		t.Errorf("offset after the pair: %d", got)
	}
}

func TestTextChar(t *testing.T) {
	var tc textChar
	var got string
	for _, c := range []uint16{'a', 0x08, 0x0d, 0x1a, 0xd83d, 0xde00, 0xdc00, 'я', 0x7f, 0x85} {
		got += tc.add(c)
	}
	if got != "a😀я" {
		t.Errorf("text %q", got)
	}
}

func TestClipboardText(t *testing.T) {
	if s := toClipboardText("a\nb\r\nc"); s != "a\r\nb\r\nc" {
		t.Errorf("to: %q", s)
	}
	if s := fromClipboardText("a\r\nb"); s != "a\nb" {
		t.Errorf("from: %q", s)
	}
}

func TestDIBRoundTrip(t *testing.T) {
	m := image.NewNRGBA(image.Rect(0, 0, 3, 2))
	m.SetNRGBA(0, 0, color.NRGBA{255, 0, 0, 255})
	m.SetNRGBA(2, 1, color.NRGBA{0, 0, 255, 128})
	m.SetNRGBA(1, 0, color.NRGBA{10, 20, 30, 0})
	got, err := decodeDIB(encodeDIBV5(m))
	if err != nil {
		t.Fatal(err)
	}
	for y := range 2 {
		for x := range 3 {
			if g, w := got.At(x, y), m.At(x, y); g != w {
				t.Errorf("%d,%d: %v, want %v", x, y, g, w)
			}
		}
	}
}

// dib builds a BITMAPINFOHEADER DIB.
func dib(w, h, bpp int, comp uint32, extra, pix []byte) []byte {
	b := make([]byte, 40)
	le := binary.LittleEndian
	le.PutUint32(b, 40)
	le.PutUint32(b[4:], uint32(w))
	le.PutUint32(b[8:], uint32(int32(h)))
	le.PutUint16(b[12:], 1)
	le.PutUint16(b[14:], uint16(bpp))
	le.PutUint32(b[16:], comp)
	return append(append(b, extra...), pix...)
}

func TestDecodeDIB(t *testing.T) {
	// 24-bit bottom-up, 2×2: rows padded to 8 bytes.
	m, err := decodeDIB(dib(2, 2, 24, 0, nil, []byte{
		0, 0, 255, 0, 255, 0, 0, 0, // bottom row: red, green
		255, 0, 0, 255, 255, 255, 0, 0, // top row: blue, white
	}))
	if err != nil {
		t.Fatal(err)
	}
	want := map[image.Point]color.NRGBA{
		{0, 0}: {0, 0, 255, 255}, {1, 0}: {255, 255, 255, 255},
		{0, 1}: {255, 0, 0, 255}, {1, 1}: {0, 255, 0, 255},
	}
	for p, c := range want {
		if got := m.At(p.X, p.Y); got != c {
			t.Errorf("24-bit %v: %v, want %v", p, got, c)
		}
	}
	// 32-bit BI_RGB top-down with alpha all zero: opaque.
	m, err = decodeDIB(dib(1, -1, 32, 0, nil, []byte{1, 2, 3, 0}))
	if err != nil || m.At(0, 0) != (color.NRGBA{3, 2, 1, 255}) {
		t.Errorf("32-bit no alpha: %v %v", m.At(0, 0), err)
	}
	// 32-bit BI_BITFIELDS with 5-6-5-like masks after the header.
	masks := make([]byte, 12)
	binary.LittleEndian.PutUint32(masks, 0xf800)
	binary.LittleEndian.PutUint32(masks[4:], 0x07e0)
	binary.LittleEndian.PutUint32(masks[8:], 0x001f)
	m, err = decodeDIB(dib(1, 1, 32, 3, masks, []byte{0xff, 0xff, 0, 0}))
	if err != nil || m.At(0, 0) != (color.NRGBA{255, 255, 255, 255}) {
		t.Errorf("bitfields: %v %v", m.At(0, 0), err)
	}
	for _, bad := range [][]byte{nil, dib(1, 1, 8, 0, nil, []byte{0, 0, 0, 0}), dib(4, 4, 32, 0, nil, []byte{1})} {
		if _, err := decodeDIB(bad); err == nil {
			t.Errorf("accepted a bad DIB of %d bytes", len(bad))
		}
	}
}
