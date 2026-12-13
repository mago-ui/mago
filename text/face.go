package text

import (
	"bytes"
	"image"
	"image/png"
	"sync"

	"github.com/go-text/typesetting/font"
	ot "github.com/go-text/typesetting/font/opentype"
	xdraw "golang.org/x/image/draw"

	"github.com/mago-ui/mago/paint"
)

// Face is a font at a weight. It implements paint.Font, so layouts draw
// their glyphs through any paint backend, which caches them.
type Face struct {
	family string
	weight Weight
	// shape is used for shaping, under Fonts.mu; draw for glyph data,
	// under mu. go-text faces keep caches and are not safe for concurrent
	// use, and drawing runs on the render goroutine.
	shape *font.Face
	mu    sync.Mutex
	draw  *font.Face
	upem  float32
	// Line metrics in font units: ascent up, descent down (positive).
	ascent, descent, gap float32
}

func newFace(f *font.Font, w Weight) *Face {
	fc := &Face{weight: w, shape: font.NewFace(f), draw: font.NewFace(f), upem: float32(f.Upem())}
	if fc.upem <= 0 {
		fc.upem = 1000
	}
	// Variable fonts default to their default instance, which for Noto
	// Sans CJK is the thinnest (spike 1.5): always set the weight.
	v := []font.Variation{{Tag: ot.MustNewTag("wght"), Value: float32(w)}}
	fc.shape.SetVariations(v)
	fc.draw.SetVariations(v)
	if e, ok := fc.shape.FontHExtents(); ok {
		fc.ascent, fc.descent, fc.gap = e.Ascender, -e.Descender, e.LineGap
	}
	if fc.ascent+fc.descent <= 0 {
		fc.ascent, fc.descent = 0.8*fc.upem, 0.2*fc.upem
	}
	return fc
}

// Family returns the face's family name.
func (f *Face) Family() string { return f.family }

// Metrics returns the ascent, descent (positive, down) and line gap at
// size pixels per em.
func (f *Face) Metrics(size float32) (ascent, descent, gap float32) {
	k := size / f.upem
	return f.ascent * k, f.descent * k, f.gap * k
}

// GlyphBounds implements paint.Font.
func (f *Face) GlyphBounds(id paint.GlyphID, size float32) paint.Rect {
	f.mu.Lock()
	defer f.mu.Unlock()
	k := size / f.upem
	gid := font.GID(id)
	if _, ok := f.draw.GlyphDataColor(gid); ok {
		x0, y0, x1, y1 := colorBox(f.draw, gid)
		return paint.Rect{X0: x0 * k, Y0: -y1 * k, X1: x1 * k, Y1: -y0 * k}.Inset(-1)
	}
	e, ok := f.draw.GlyphExtents(gid)
	if !ok || e.Width == 0 || e.Height == 0 {
		return paint.Rect{}
	}
	return paint.Rect{X0: e.XBearing * k, Y0: -e.YBearing * k, X1: (e.XBearing + e.Width) * k, Y1: -(e.YBearing + e.Height) * k}
}

// GlyphPath implements paint.Font.
func (f *Face) GlyphPath(id paint.GlyphID, size float32, p *paint.Path) bool {
	f.mu.Lock()
	defer f.mu.Unlock()
	var o font.GlyphOutline
	switch d := f.draw.GlyphData(font.GID(id)).(type) {
	case font.GlyphOutline:
		o = d
	case font.GlyphSVG: // SVG glyphs are not drawn: their outline fallback
		o = d.Outline
	case font.GlyphColor, font.GlyphBitmap:
		return false
	default: // no glyph
		return true
	}
	k := size / f.upem
	pt := func(q ot.SegmentPoint) (float32, float32) { return q.X * k, -q.Y * k }
	for _, s := range o.Segments {
		switch s.Op {
		case ot.SegmentOpMoveTo:
			if len(p.Verbs) > 0 && p.Verbs[len(p.Verbs)-1] != paint.Close {
				p.Close()
			}
			p.MoveTo(pt(s.Args[0]))
		case ot.SegmentOpLineTo:
			p.LineTo(pt(s.Args[0]))
		case ot.SegmentOpQuadTo:
			x1, y1 := pt(s.Args[0])
			x2, y2 := pt(s.Args[1])
			p.QuadTo(x1, y1, x2, y2)
		case ot.SegmentOpCubeTo:
			x1, y1 := pt(s.Args[0])
			x2, y2 := pt(s.Args[1])
			x3, y3 := pt(s.Args[2])
			p.CubeTo(x1, y1, x2, y2, x3, y3)
		}
	}
	if len(p.Verbs) > 0 && p.Verbs[len(p.Verbs)-1] != paint.Close {
		p.Close()
	}
	return true
}

// GlyphImage implements paint.Font: COLR glyphs and PNG bitmap glyphs
// (CBDT, sbix).
func (f *Face) GlyphImage(id paint.GlyphID, size float32) (*paint.Image, paint.Rect, bool) {
	f.mu.Lock()
	defer f.mu.Unlock()
	gid := font.GID(id)
	if d, ok := f.draw.GlyphDataColor(gid); ok {
		return colorGlyph(f.draw, d, gid, size)
	}
	ppem := uint16(min(max(size, 1), 65535))
	f.draw.SetPpem(ppem, ppem) // picks the bitmap strike
	d, ok := f.draw.GlyphDataBitmap(gid)
	if !ok || d.Format != font.PNG {
		return nil, paint.Rect{}, false
	}
	src, err := png.Decode(bytes.NewReader(d.Data))
	if err != nil {
		return nil, paint.Rect{}, false
	}
	e, ok := f.draw.GlyphExtents(gid)
	if !ok || e.Width <= 0 || e.Height >= 0 {
		return nil, paint.Rect{}, false
	}
	k := size / f.upem
	r := paint.Rect{X0: e.XBearing * k, Y0: -e.YBearing * k, X1: (e.XBearing + e.Width) * k, Y1: -(e.YBearing + e.Height) * k}
	px := r.Pixels()
	if px.Empty() || px.Dx()*px.Dy() > 1<<22 {
		return nil, paint.Rect{}, false
	}
	dst := image.NewRGBA(image.Rect(0, 0, px.Dx(), px.Dy()))
	xdraw.CatmullRom.Scale(dst, dst.Rect, src, src.Bounds(), xdraw.Over, nil)
	return paint.NewImage(dst), paint.Rect{X0: float32(px.Min.X), Y0: float32(px.Min.Y), X1: float32(px.Max.X), Y1: float32(px.Max.Y)}, true
}
