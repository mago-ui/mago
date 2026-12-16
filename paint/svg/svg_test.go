package svg

import (
	"image"
	"testing"

	"github.com/mago-ui/mago/internal/gpu/soft"
	"github.com/mago-ui/mago/paint"
)

// render draws doc into a w×h box and returns the pixels, RGBA.
func render(doc *Doc, w, h int, current paint.Color) []uint8 {
	var l paint.List
	l.FillRect(paint.XYWH(0, 0, float32(w), float32(h)), paint.Solid(paint.Hex(0xffffff)))
	doc.Draw(&l, paint.XYWH(0, 0, float32(w), float32(h)), current)
	tg := soft.NewTarget(w, h)
	var r soft.Renderer
	r.Render(tg, &l, []image.Rectangle{image.Rect(0, 0, w, h)})
	out := make([]uint8, len(tg.Pix))
	for i := 0; i < len(tg.Pix); i += 4 {
		out[i], out[i+1], out[i+2], out[i+3] = tg.Pix[i+2], tg.Pix[i+1], tg.Pix[i], tg.Pix[i+3]
	}
	return out
}

func at(pix []uint8, w, x, y int) [3]uint8 {
	i := (y*w + x) * 4
	return [3]uint8{pix[i], pix[i+1], pix[i+2]}
}

// A Lucide icon: strokes in currentColor, round caps.
const lucideMinus = `<svg xmlns="http://www.w3.org/2000/svg" width="24" height="24" viewBox="0 0 24 24"
	fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round">
	<path d="M5 12h14"/></svg>`

func TestStrokeIcon(t *testing.T) {
	doc, err := Parse([]byte(lucideMinus))
	if err != nil {
		t.Fatal(err)
	}
	if doc.Width != 24 || doc.ViewBox != paint.XYWH(0, 0, 24, 24) {
		t.Errorf("size %g, viewBox %v", doc.Width, doc.ViewBox)
	}
	pix := render(doc, 48, 48, paint.Hex(0x0000ff))
	if c := at(pix, 48, 24, 24); c != [3]uint8{0, 0, 255} {
		t.Errorf("the stroke's middle is %v, want the current color", c)
	}
	if c := at(pix, 48, 24, 10); c != [3]uint8{255, 255, 255} {
		t.Errorf("above the stroke %v, want nothing (fill none)", c)
	}
	// Round caps reach past the line's ends: 5–19 at 24 units, ×2.
	if c := at(pix, 48, 9, 24); c == [3]uint8{255, 255, 255} {
		t.Errorf("no round cap before the start")
	}
}

const logo = `<?xml version="1.0"?>
<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 100 50">
	<title>logo</title>
	<defs><linearGradient id="g"><stop offset="0" stop-color="red"/></linearGradient></defs>
	<g transform="translate(50 0)" fill="#0f0">
		<rect x="0" y="0" width="50" height="50" rx="10"/>
		<circle cx="25" cy="25" r="10" fill="#00f"/>
	</g>
	<polygon points="0,0 40,0 40,40" style="fill: rgb(255, 0, 0); fill-opacity: 0.5"/>
	<rect x="0" y="45" width="10" height="5" fill="url(#g) #f0f"/>
</svg>`

func TestShapes(t *testing.T) {
	doc, err := Parse([]byte(logo))
	if err != nil {
		t.Fatal(err)
	}
	// 100×50 into 200×100: twice the size.
	pix := render(doc, 200, 100, 0)
	for _, c := range []struct {
		x, y int
		want [3]uint8
		what string
	}{
		{150, 50, [3]uint8{0, 0, 255}, "the circle over the group's rect"},
		{110, 20, [3]uint8{0, 255, 0}, "the rect, filled from its group"},
		{102, 2, [3]uint8{255, 255, 255}, "the rect's rounded corner"},
		{70, 10, [3]uint8{255, 128, 128}, "the half-opaque red triangle on white"},
		{10, 70, [3]uint8{255, 255, 255}, "below the triangle"},
		{5, 95, [3]uint8{255, 0, 255}, "the gradient's fallback color"},
	} {
		got := at(pix, 200, c.x, c.y)
		d := 0
		for i := range 3 {
			d = max(d, abs(int(got[i])-int(c.want[i])))
		}
		if d > 3 {
			t.Errorf("%s at %d,%d: %v, want %v", c.what, c.x, c.y, got, c.want)
		}
	}
	if _, err := Parse([]byte("<html/>")); err == nil {
		t.Error("a document without svg parsed")
	}
}

func abs(v int) int {
	if v < 0 {
		return -v
	}
	return v
}
