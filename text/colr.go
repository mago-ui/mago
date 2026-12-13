package text

// A COLR renderer: enough of the COLRv1 paint graph to draw Noto Color
// Emoji, and COLRv0 layers (Segoe UI Emoji in Windows 10). Layers are
// premultiplied float32 RGBA buffers of the glyph box. Ported from spike
// 1.4 (spikes/text/colr.go).
//
// Supported: ColrLayers, Solid, Linear/Radial/Sweep gradients (pad, repeat,
// reflect), Glyph (clip), ColrGlyph, all transforms, Composite (Porter-Duff,
// plus, screen, multiply; other blend modes fall back to src-over).
// Not supported: variations (Var* tables use their default values). The
// foreground color (palette index 0xFFFF) is black: paint.Font does not
// pass the text color.

import (
	"image"
	"image/color"
	"math"
	"slices"

	"github.com/go-text/typesetting/font"
	ot "github.com/go-text/typesetting/font/opentype"
	"github.com/go-text/typesetting/font/opentype/tables"
	"golang.org/x/image/vector"

	"github.com/mago-ui/mago/paint"
)

// colorGlyph renders a COLR glyph at size pixels per em. The image covers
// dst, relative to the glyph origin with y down, one pixel per pixel.
func colorGlyph(face *font.Face, data font.GlyphColor, gid font.GID, size float32) (*paint.Image, paint.Rect, bool) {
	x0, y0, x1, y1 := colorBox(face, gid)
	scale := size / float32(face.Upem())
	const pad = 1
	left := int(math.Floor(float64(x0*scale))) - pad
	top := int(math.Floor(float64(-y1*scale))) - pad
	right := int(math.Ceil(float64(x1*scale))) + pad
	bottom := int(math.Ceil(float64(-y0*scale))) + pad
	w, h := right-left, bottom-top
	if w <= 2*pad || h <= 2*pad || w*h > 1<<22 {
		return nil, paint.Rect{}, false
	}
	ctx := &colrCtx{face: face, fg: color.RGBA{0, 0, 0, 255}, w: w, h: h}
	s := float64(scale)
	l := ctx.render(data.Paint, aff{s, 0, 0, -s, -float64(left), -float64(top)})
	img := &paint.Image{Pix: make([]uint32, w*h), Width: w, Height: h}
	for i := range img.Pix {
		p := l.pix[i*4 : i*4+4]
		ch := func(v float32) uint32 { return uint32(min(max(v, 0), 1)*255 + 0.5) }
		a := ch(p[3])
		r, g, b := min(ch(p[0]), a), min(ch(p[1]), a), min(ch(p[2]), a)
		img.Pix[i] = a<<24 | r<<16 | g<<8 | b
	}
	return img, paint.Rect{X0: float32(left), Y0: float32(top), X1: float32(right), Y1: float32(bottom)}, true
}

// colorBox returns a color glyph's box in font units (y up): its ClipBox,
// or the em box. COLRv1 base glyphs usually have an empty outline, so their
// extents say nothing.
func colorBox(face *font.Face, gid font.GID) (x0, y0, x1, y1 float32) {
	up := float32(face.Upem())
	x0, y0, x1, y1 = 0, -0.25*up, up, up
	if box, ok := face.COLR.ClipList.Search(tables.GlyphID(gid)); ok {
		switch b := box.(type) {
		case tables.ClipBoxFormat1:
			x0, y0, x1, y1 = float32(b.XMin), float32(b.YMin), float32(b.XMax), float32(b.YMax)
		case tables.ClipBoxFormat2:
			x0, y0, x1, y1 = float32(b.XMin), float32(b.YMin), float32(b.XMax), float32(b.YMax)
		}
	} else if e, ok := face.GlyphExtents(gid); ok && e.Width > 0 && e.Height < 0 {
		// COLRv0: the base glyph has an outline.
		x0, y0, x1, y1 = e.XBearing, e.YBearing+e.Height, e.XBearing+e.Width, e.YBearing
	}
	return
}

// outline adds a glyph outline to a vector rasterizer.
func outline(z *vector.Rasterizer, o font.GlyphOutline, tr func(ot.SegmentPoint) (float32, float32)) {
	open := false
	for _, s := range o.Segments {
		switch s.Op {
		case ot.SegmentOpMoveTo:
			if open {
				z.ClosePath()
			}
			z.MoveTo(tr(s.Args[0]))
			open = true
		case ot.SegmentOpLineTo:
			z.LineTo(tr(s.Args[0]))
		case ot.SegmentOpQuadTo:
			x1, y1 := tr(s.Args[0])
			x2, y2 := tr(s.Args[1])
			z.QuadTo(x1, y1, x2, y2)
		case ot.SegmentOpCubeTo:
			x1, y1 := tr(s.Args[0])
			x2, y2 := tr(s.Args[1])
			x3, y3 := tr(s.Args[2])
			z.CubeTo(x1, y1, x2, y2, x3, y3)
		}
	}
	if open {
		z.ClosePath()
	}
}

// aff is a 2D affine transform: x' = a*x + c*y + e, y' = b*x + d*y + f.
type aff struct{ a, b, c, d, e, f float64 }

func (m aff) apply(x, y float64) (float64, float64) {
	return m.a*x + m.c*y + m.e, m.b*x + m.d*y + m.f
}

// mul returns m∘n: apply n first, then m.
func (m aff) mul(n aff) aff {
	return aff{
		a: m.a*n.a + m.c*n.b,
		b: m.b*n.a + m.d*n.b,
		c: m.a*n.c + m.c*n.d,
		d: m.b*n.c + m.d*n.d,
		e: m.a*n.e + m.c*n.f + m.e,
		f: m.b*n.e + m.d*n.f + m.f,
	}
}

func (m aff) invert() aff {
	det := m.a*m.d - m.b*m.c
	if det == 0 {
		return aff{}
	}
	ia, ib, ic, id := m.d/det, -m.b/det, -m.c/det, m.a/det
	return aff{ia, ib, ic, id, -(ia*m.e + ic*m.f), -(ib*m.e + id*m.f)}
}

func translate(x, y float64) aff  { return aff{1, 0, 0, 1, x, y} }
func scaleAff(sx, sy float64) aff { return aff{sx, 0, 0, sy, 0, 0} }
func around(cx, cy float64, t aff) aff {
	return translate(cx, cy).mul(t).mul(translate(-cx, -cy))
}

func f214(v tables.Coord) float64 { return float64(v) / 16384 }

// layer is a premultiplied RGBA float buffer.
type layer struct {
	w, h int
	pix  []float32
}

func newLayer(w, h int) *layer { return &layer{w, h, make([]float32, w*h*4)} }

type colrCtx struct {
	face *font.Face
	fg   color.RGBA
	w, h int
	rast vector.Rasterizer
	// depth guards against cycles in malformed fonts.
	depth int
}

func (ctx *colrCtx) render(p tables.PaintTable, m aff) *layer {
	ctx.depth++
	defer func() { ctx.depth-- }()
	out := newLayer(ctx.w, ctx.h)
	if ctx.depth > 64 || p == nil {
		return out
	}
	colr := ctx.face.COLR
	switch p := p.(type) {
	case tables.PaintColrLayers:
		children, err := colr.LayerList.Resolve(p)
		if err != nil {
			return out
		}
		for _, c := range children {
			composite(out, ctx.render(c, m), tables.CompositeSrcOver)
		}
	case tables.PaintColrLayersResolved:
		// COLRv0 (Segoe UI Emoji on Windows 10, Apple's old fonts): a stack
		// of outlines, each filled with one palette color.
		for _, ly := range p {
			layer := tables.PaintGlyph{GlyphID: ly.GlyphID, Paint: tables.PaintSolid{PaletteIndex: ly.PaletteIndex, Alpha: 1 << 14}}
			composite(out, ctx.render(layer, m), tables.CompositeSrcOver)
		}
	case tables.PaintSolid:
		ctx.fillSolid(out, p.PaletteIndex, f214(p.Alpha))
	case tables.PaintVarSolid:
		ctx.fillSolid(out, p.PaletteIndex, f214(p.Alpha))
	case tables.PaintLinearGradient:
		ctx.linear(out, p.ColorLine.Extend, ctx.stops(p.ColorLine.ColorStops), m, p.X0, p.Y0, p.X1, p.Y1, p.X2, p.Y2)
	case tables.PaintVarLinearGradient:
		ctx.linear(out, p.ColorLine.Extend, ctx.varStops(p.ColorLine.ColorStops), m, p.X0, p.Y0, p.X1, p.Y1, p.X2, p.Y2)
	case tables.PaintRadialGradient:
		ctx.radial(out, p.ColorLine.Extend, ctx.stops(p.ColorLine.ColorStops), m, p.X0, p.Y0, p.Radius0, p.X1, p.Y1, p.Radius1)
	case tables.PaintVarRadialGradient:
		ctx.radial(out, p.ColorLine.Extend, ctx.varStops(p.ColorLine.ColorStops), m, p.X0, p.Y0, p.Radius0, p.X1, p.Y1, p.Radius1)
	case tables.PaintSweepGradient:
		ctx.sweep(out, p.ColorLine.Extend, ctx.stops(p.ColorLine.ColorStops), m, p.CenterX, p.CenterY, p.StartAngle, p.EndAngle)
	case tables.PaintVarSweepGradient:
		ctx.sweep(out, p.ColorLine.Extend, ctx.varStops(p.ColorLine.ColorStops), m, p.CenterX, p.CenterY, p.StartAngle, p.EndAngle)
	case tables.PaintGlyph:
		mask := ctx.glyphMask(font.GID(p.GlyphID), m)
		content := ctx.render(p.Paint, m)
		for i := range ctx.w * ctx.h {
			a := mask[i]
			for c := range 4 {
				out.pix[i*4+c] = content.pix[i*4+c] * a
			}
		}
	case tables.PaintColrGlyph:
		if child, ok := colr.Search(p.GlyphID); ok {
			return ctx.render(child, m)
		}
	case tables.PaintTransform:
		t := p.Transform
		return ctx.render(p.Paint, m.mul(aff{float64(t.Xx), float64(t.Yx), float64(t.Xy), float64(t.Yy), float64(t.Dx), float64(t.Dy)}))
	case tables.PaintVarTransform:
		t := p.Transform
		return ctx.render(p.Paint, m.mul(aff{float64(t.Xx), float64(t.Yx), float64(t.Xy), float64(t.Yy), float64(t.Dx), float64(t.Dy)}))
	case tables.PaintTranslate:
		return ctx.render(p.Paint, m.mul(translate(float64(p.Dx), float64(p.Dy))))
	case tables.PaintVarTranslate:
		return ctx.render(p.Paint, m.mul(translate(float64(p.Dx), float64(p.Dy))))
	case tables.PaintScale:
		return ctx.render(p.Paint, m.mul(scaleAff(f214(p.ScaleX), f214(p.ScaleY))))
	case tables.PaintVarScale:
		return ctx.render(p.Paint, m.mul(scaleAff(f214(p.ScaleX), f214(p.ScaleY))))
	case tables.PaintScaleAroundCenter:
		return ctx.render(p.Paint, m.mul(around(float64(p.CenterX), float64(p.CenterY), scaleAff(f214(p.ScaleX), f214(p.ScaleY)))))
	case tables.PaintVarScaleAroundCenter:
		return ctx.render(p.Paint, m.mul(around(float64(p.CenterX), float64(p.CenterY), scaleAff(f214(p.ScaleX), f214(p.ScaleY)))))
	case tables.PaintScaleUniform:
		return ctx.render(p.Paint, m.mul(scaleAff(f214(p.Scale), f214(p.Scale))))
	case tables.PaintVarScaleUniform:
		return ctx.render(p.Paint, m.mul(scaleAff(f214(p.Scale), f214(p.Scale))))
	case tables.PaintScaleUniformAroundCenter:
		return ctx.render(p.Paint, m.mul(around(float64(p.CenterX), float64(p.CenterY), scaleAff(f214(p.Scale), f214(p.Scale)))))
	case tables.PaintVarScaleUniformAroundCenter:
		return ctx.render(p.Paint, m.mul(around(float64(p.CenterX), float64(p.CenterY), scaleAff(f214(p.Scale), f214(p.Scale)))))
	case tables.PaintRotate:
		return ctx.render(p.Paint, m.mul(rotate(f214(p.Angle))))
	case tables.PaintVarRotate:
		return ctx.render(p.Paint, m.mul(rotate(f214(p.Angle))))
	case tables.PaintRotateAroundCenter:
		return ctx.render(p.Paint, m.mul(around(float64(p.CenterX), float64(p.CenterY), rotate(f214(p.Angle)))))
	case tables.PaintVarRotateAroundCenter:
		return ctx.render(p.Paint, m.mul(around(float64(p.CenterX), float64(p.CenterY), rotate(f214(p.Angle)))))
	case tables.PaintSkew:
		return ctx.render(p.Paint, m.mul(skew(f214(p.XSkewAngle), f214(p.YSkewAngle))))
	case tables.PaintVarSkew:
		return ctx.render(p.Paint, m.mul(skew(f214(p.XSkewAngle), f214(p.YSkewAngle))))
	case tables.PaintSkewAroundCenter:
		return ctx.render(p.Paint, m.mul(around(float64(p.CenterX), float64(p.CenterY), skew(f214(p.XSkewAngle), f214(p.YSkewAngle)))))
	case tables.PaintVarSkewAroundCenter:
		return ctx.render(p.Paint, m.mul(around(float64(p.CenterX), float64(p.CenterY), skew(f214(p.XSkewAngle), f214(p.YSkewAngle)))))
	case tables.PaintComposite:
		backdrop := ctx.render(p.BackdropPaint, m)
		composite(backdrop, ctx.render(p.SourcePaint, m), p.CompositeMode)
		return backdrop
	}
	return out
}

// rotate: angle in half-turns, counter-clockwise in font space (y up).
func rotate(halfTurns float64) aff {
	s, c := math.Sincos(halfTurns * math.Pi)
	return aff{c, s, -s, c, 0, 0}
}

func skew(xHalfTurns, yHalfTurns float64) aff {
	return aff{1, math.Tan(yHalfTurns * math.Pi), -math.Tan(xHalfTurns * math.Pi), 1, 0, 0}
}

// glyphMask rasterizes glyph gid's outline under m into a coverage buffer.
func (ctx *colrCtx) glyphMask(gid font.GID, m aff) []float32 {
	cov := make([]float32, ctx.w*ctx.h)
	o, ok := ctx.face.GlyphDataOutline(gid)
	if !ok || len(o.Segments) == 0 {
		return cov
	}
	ctx.rast.Reset(ctx.w, ctx.h)
	outline(&ctx.rast, o, func(p ot.SegmentPoint) (float32, float32) {
		x, y := m.apply(float64(p.X), float64(p.Y))
		return float32(x), float32(y)
	})
	a := image.NewAlpha(image.Rect(0, 0, ctx.w, ctx.h))
	ctx.rast.Draw(a, a.Rect, image.Opaque, image.Point{})
	for i, v := range a.Pix {
		cov[i] = float32(v) / 255
	}
	return cov
}

// premul is a premultiplied color.
type premul [4]float32

type stop struct {
	off float64
	c   premul
}

func (ctx *colrCtx) color(index uint16, alpha float64) premul {
	var r, g, b, a float32
	if index == 0xFFFF || len(ctx.face.CPAL) == 0 || int(index) >= len(ctx.face.CPAL[0]) {
		r, g, b, a = float32(ctx.fg.R)/255, float32(ctx.fg.G)/255, float32(ctx.fg.B)/255, float32(ctx.fg.A)/255
	} else {
		c := ctx.face.CPAL[0][index]
		r, g, b, a = float32(c.Red)/255, float32(c.Green)/255, float32(c.Blue)/255, float32(c.Alpha)/255
	}
	a *= float32(alpha)
	return premul{r * a, g * a, b * a, a}
}

func (ctx *colrCtx) stops(cs []tables.ColorStop) []stop {
	out := make([]stop, len(cs))
	for i, s := range cs {
		out[i] = stop{f214(s.StopOffset), ctx.color(s.PaletteIndex, f214(s.Alpha))}
	}
	slices.SortStableFunc(out, func(a, b stop) int {
		switch {
		case a.off < b.off:
			return -1
		case a.off > b.off:
			return 1
		}
		return 0
	})
	return out
}

func (ctx *colrCtx) varStops(cs []tables.VarColorStop) []stop {
	plain := make([]tables.ColorStop, len(cs))
	for i, s := range cs {
		plain[i] = tables.ColorStop{StopOffset: s.StopOffset, PaletteIndex: s.PaletteIndex, Alpha: s.Alpha}
	}
	return ctx.stops(plain)
}

func (ctx *colrCtx) fillSolid(l *layer, index uint16, alpha float64) {
	c := ctx.color(index, alpha)
	for i := 0; i < len(l.pix); i += 4 {
		copy(l.pix[i:i+4], c[:])
	}
}

// sampleLine evaluates the color line at t, honoring the extend mode.
func sampleLine(stops []stop, ext tables.Extend, t float64) premul {
	if len(stops) == 0 {
		return premul{}
	}
	first, last := stops[0].off, stops[len(stops)-1].off
	if span := last - first; span > 0 {
		switch ext {
		case tables.ExtendRepeat:
			t = first + math.Mod(math.Mod(t-first, span)+span, span)
		case tables.ExtendReflect:
			u := math.Mod(math.Mod(t-first, 2*span)+2*span, 2*span)
			if u > span {
				u = 2*span - u
			}
			t = first + u
		}
	}
	if t <= first {
		return stops[0].c
	}
	if t >= last {
		return stops[len(stops)-1].c
	}
	for i := 1; i < len(stops); i++ {
		if t <= stops[i].off {
			a, b := stops[i-1], stops[i]
			k := float32(0)
			if b.off > a.off {
				k = float32((t - a.off) / (b.off - a.off))
			}
			var c premul
			for j := range 4 {
				c[j] = a.c[j] + (b.c[j]-a.c[j])*k
			}
			return c
		}
	}
	return stops[len(stops)-1].c
}

// fillGradient evaluates tf(x, y) in font space for every pixel center.
func (ctx *colrCtx) fillGradient(l *layer, stops []stop, ext tables.Extend, m aff, tf func(x, y float64) (float64, bool)) {
	inv := m.invert()
	for py := range l.h {
		for px := range l.w {
			x, y := inv.apply(float64(px)+0.5, float64(py)+0.5)
			t, ok := tf(x, y)
			if !ok {
				continue
			}
			c := sampleLine(stops, ext, t)
			copy(l.pix[(py*l.w+px)*4:], c[:])
		}
	}
}

func (ctx *colrCtx) linear(l *layer, ext tables.Extend, stops []stop, m aff, x0, y0, x1, y1, x2, y2 int16) {
	p0x, p0y := float64(x0), float64(y0)
	// p3: p1 projected onto the line through p0 perpendicular to p0→p2.
	nx, ny := float64(y2-y0), -float64(x2-x0) // perpendicular to p0→p2
	vx, vy := float64(x1)-p0x, float64(y1)-p0y
	nn := nx*nx + ny*ny
	if nn == 0 {
		nx, ny, nn = vx, vy, vx*vx+vy*vy
	}
	k := (vx*nx + vy*ny) / nn
	dx, dy := nx*k, ny*k
	dd := dx*dx + dy*dy
	if dd == 0 {
		return
	}
	ctx.fillGradient(l, stops, ext, m, func(x, y float64) (float64, bool) {
		return ((x-p0x)*dx + (y-p0y)*dy) / dd, true
	})
}

func (ctx *colrCtx) radial(l *layer, ext tables.Extend, stops []stop, m aff, x0, y0 int16, r0 uint16, x1, y1 int16, r1 uint16) {
	c0x, c0y, rr0 := float64(x0), float64(y0), float64(r0)
	cdx, cdy, dr := float64(x1)-c0x, float64(y1)-c0y, float64(r1)-rr0
	a := cdx*cdx + cdy*cdy - dr*dr
	ctx.fillGradient(l, stops, ext, m, func(x, y float64) (float64, bool) {
		pqx, pqy := x-c0x, y-c0y
		b := pqx*cdx + pqy*cdy + rr0*dr
		c := pqx*pqx + pqy*pqy - rr0*rr0
		if math.Abs(a) < 1e-9 {
			if b == 0 {
				return 0, false
			}
			t := c / (2 * b)
			return t, rr0+t*dr >= 0
		}
		disc := b*b - a*c
		if disc < 0 {
			return 0, false
		}
		sq := math.Sqrt(disc)
		t1, t2 := (b+sq)/a, (b-sq)/a
		if t1 < t2 {
			t1, t2 = t2, t1
		}
		if rr0+t1*dr >= 0 {
			return t1, true
		}
		if rr0+t2*dr >= 0 {
			return t2, true
		}
		return 0, false
	})
}

func (ctx *colrCtx) sweep(l *layer, ext tables.Extend, stops []stop, m aff, cx, cy int16, start, end tables.Coord) {
	s := (f214(start) + 1) * 180
	e := (f214(end) + 1) * 180
	if e == s {
		return
	}
	ctx.fillGradient(l, stops, ext, m, func(x, y float64) (float64, bool) {
		ang := math.Atan2(y-float64(cy), x-float64(cx)) * 180 / math.Pi
		if ang < 0 {
			ang += 360
		}
		return (ang - s) / (e - s), true
	})
}

// composite combines src into dst (both premultiplied) with the given mode.
func composite(dst, src *layer, mode tables.CompositeMode) {
	for i := 0; i < len(dst.pix); i += 4 {
		s := dst.pix[i : i+4 : i+4] // backdrop, updated in place
		sc := src.pix[i : i+4 : i+4]
		sa, da := sc[3], s[3]
		var fs, fd float32 // Porter-Duff factors
		switch mode {
		case tables.CompositeClear:
			fs, fd = 0, 0
		case tables.CompositeSrc:
			fs, fd = 1, 0
		case tables.CompositeDest:
			fs, fd = 0, 1
		case tables.CompositeDestOver:
			fs, fd = 1-da, 1
		case tables.CompositeSrcIn:
			fs, fd = da, 0
		case tables.CompositeDestIn:
			fs, fd = 0, sa
		case tables.CompositeSrcOut:
			fs, fd = 1-da, 0
		case tables.CompositeDestOut:
			fs, fd = 0, 1-sa
		case tables.CompositeSrcAtop:
			fs, fd = da, 1-sa
		case tables.CompositeDestAtop:
			fs, fd = 1-da, sa
		case tables.CompositeXor:
			fs, fd = 1-da, 1-sa
		case tables.CompositePlus:
			for c := range 4 {
				s[c] = min(1, sc[c]+s[c])
			}
			continue
		case tables.CompositeMultiply, tables.CompositeScreen:
			for c := range 3 {
				var blend float32
				if mode == tables.CompositeMultiply {
					blend = sc[c] * s[c]
				} else {
					blend = sc[c] + s[c] - sc[c]*s[c]
				}
				s[c] = blend + sc[c]*(1-da) + s[c]*(1-sa)
			}
			s[3] = sa + da - sa*da
			continue
		default: // src-over and unsupported blend modes
			fs, fd = 1, 1-sa
		}
		for c := range 4 {
			s[c] = sc[c]*fs + s[c]*fd
		}
	}
}
