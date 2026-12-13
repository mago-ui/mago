package soft

import (
	"image"
	"image/color"
	"math"
	"sync/atomic"
	"testing"

	"github.com/mago-ui/mago/paint"
)

// testFont has three glyphs in a 1000-unit em, y down, origin on the
// baseline: 1 is an "H" of rectangles, 2 an "o" (a ring), 3 a color glyph
// (a 2×2 image). paths counts GlyphPath calls.
type testFont struct{ paths atomic.Int64 }

const (
	glyphH paint.GlyphID = iota + 1
	glyphO
	glyphColor
)

func (f *testFont) GlyphBounds(_ paint.GlyphID, size float32) paint.Rect {
	k := size / 1000
	return paint.Rect{X0: 50 * k, Y0: -700 * k, X1: 650 * k, Y1: 0}
}

func (f *testFont) GlyphPath(id paint.GlyphID, size float32, p *paint.Path) bool {
	f.paths.Add(1)
	k := size / 1000
	switch id {
	case glyphH:
		p.Rect(paint.Rect{X0: 50 * k, Y0: -700 * k, X1: 150 * k, Y1: 0})
		p.Rect(paint.Rect{X0: 550 * k, Y0: -700 * k, X1: 650 * k, Y1: 0})
		p.Rect(paint.Rect{X0: 150 * k, Y0: -400 * k, X1: 550 * k, Y1: -300 * k})
	case glyphO:
		p.Circle(350*k, -350*k, 300*k)
		// Inner circle reversed: a hole under nonzero.
		var in paint.Path
		in.Circle(350*k, -350*k, 200*k)
		reversed(p, &in)
	case glyphColor:
		return false
	}
	return true
}

func (f *testFont) GlyphImage(id paint.GlyphID, size float32) (*paint.Image, paint.Rect, bool) {
	if id != glyphColor {
		return nil, paint.Rect{}, false
	}
	n := max(int(math.Round(float64(size*0.6))), 1)
	img := image.NewNRGBA(image.Rect(0, 0, n, n))
	for y := range n {
		for x := range n {
			c := color.NRGBA{0xFF, 0xB0, 0x20, 255}
			if (x*2/n+y*2/n)%2 == 1 {
				c = color.NRGBA{0x20, 0x90, 0xFF, 200}
			}
			img.Set(x, y, c)
		}
	}
	k := size / 1000
	return paint.NewImage(img), paint.Rect{X0: 50 * k, Y0: -700 * k, X1: 50*k + float32(n), Y1: -700*k + float32(n)}, true
}

// reversed appends the polygonized reverse of a closed path of cubics:
// enough for a circle.
func reversed(dst, src *paint.Path) {
	pts := src.Points
	n := len(pts)
	dst.MoveTo(pts[n-1].X, pts[n-1].Y)
	for i := n - 2; i >= 0; i-- {
		dst.LineTo(pts[i].X, pts[i].Y)
	}
	dst.Close()
}

func run(_ paint.Font, text string, x, y, size float32) []paint.Glyph {
	var gs []paint.Glyph
	for _, r := range text {
		id := map[rune]paint.GlyphID{'H': glyphH, 'o': glyphO, '*': glyphColor}[r]
		gs = append(gs, paint.Glyph{ID: id, X: x, Y: y})
		x += size * 0.7
	}
	return gs
}

var sceneFont = &testFont{}

func sceneGlyphs(l *paint.List) {
	background(l, 256, 256, m3Surface)
	f := sceneFont
	ink := paint.Solid(paint.Hex(0x1D1B20))
	// Sizes, and the quarter-pixel positions of one size.
	y := float32(20)
	for _, size := range []float32{9, 12, 16, 24} {
		l.DrawGlyphs(f, size, run(f, "HoHo*", 8, y, size), ink)
		y += size + 4
	}
	for i := range 4 {
		l.DrawGlyphs(f, 14, run(f, "Ho", 120+float32(i)*0.25, 20+float32(i)*16, 14), ink)
	}
	// Gradient ink, a translucent ink, a clip through the middle of a run.
	l.DrawGlyphs(f, 32, run(f, "HoH", 8, 140, 32), paint.Linear(paint.Pt(8, 0), paint.Pt(80, 0), paint.Pad,
		paint.Stop{Offset: 0, Color: m3Primary}, paint.Stop{Offset: 1, Color: m3Tertiary}))
	l.DrawGlyphs(f, 32, run(f, "oHo", 90, 140, 32), paint.Solid(m3Primary.WithAlpha(0.5)))
	l.PushClipRRect(paint.RoundRect(paint.XYWH(170, 110, 80, 18), 9))
	l.DrawGlyphs(f, 32, run(f, "Ho*", 175, 140, 32), ink)
	l.Pop()
	// Scaled by the transform (cached at the device size), rotated and
	// stretched (filled as paths).
	l.PushTransform(paint.Translate(8, 200).Mul(paint.Scale(2, 2)))
	l.DrawGlyphs(f, 12, run(f, "Ho*", 0, 0, 12), ink)
	l.Pop()
	l.PushTransform(paint.Translate(110, 230).Mul(paint.Rotate(-0.4)))
	l.DrawGlyphs(f, 20, run(f, "HoH*", 0, 0, 20), paint.Solid(m3Secondary))
	l.Pop()
	l.PushTransform(paint.Translate(190, 240).Mul(paint.Scale(1, 2)))
	l.DrawGlyphs(f, 16, run(f, "Ho", 0, 0, 16), ink)
	l.Pop()
}

func init() {
	scenes = append(scenes, scene{"glyphs", 256, 256, sceneGlyphs})
}

// TestGlyphCoverage checks that a glyph's total coverage matches its area
// at every subpixel offset, and that the cache rasterizes each variant
// once.
func TestGlyphCoverage(t *testing.T) {
	f := &testFont{}
	const size = 20 // H: two 2×14 stems and an 8×2 bar
	want := float64(2*2*14 + 8*2)
	var r Renderer
	for i := range 8 {
		x := 10 + float32(i)/8
		var l paint.List
		l.DrawGlyphs(f, size, []paint.Glyph{{ID: glyphH, X: x, Y: 30}}, paint.Solid(paint.RGB(0, 0, 0)))
		tg := NewTarget(40, 40)
		r.Render(tg, &l, []image.Rectangle{image.Rect(0, 0, 40, 40)})
		var sum float64
		for p := 3; p < len(tg.Pix); p += 4 {
			sum += float64(tg.Pix[p]) / 255
		}
		if math.Abs(sum-want) > 0.5 {
			t.Errorf("x=%v: coverage %.2f, want %.2f", x, sum, want)
		}
	}
	if n := f.paths.Load(); n != subpixel {
		t.Errorf("GlyphPath called %d times for 8 positions, want %d (one per subpixel offset)", n, subpixel)
	}
}

// TestGlyphCacheEviction fills the cache past its limit and checks that
// glyphs not used by the last frame go.
func TestGlyphCacheEviction(t *testing.T) {
	f := &testFont{}
	var r Renderer
	tg := NewTarget(64, 64)
	all := []image.Rectangle{image.Rect(0, 0, 64, 64)}
	for i := range maxGlyphs + 10 {
		var l paint.List
		l.DrawGlyphs(f, 10+float32(i)/64, []paint.Glyph{{ID: glyphH, X: 4, Y: 30}}, paint.Solid(paint.RGB(0, 0, 0)))
		r.Render(tg, &l, all)
	}
	if n := len(r.glyphs.m); n > maxGlyphs+1 {
		t.Errorf("cache holds %d glyphs, limit %d", n, maxGlyphs)
	}
}
