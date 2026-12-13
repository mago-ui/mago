package soft

import (
	"image"
	"math"

	"github.com/mago-ui/mago/paint"
)

// Glyphs drawn with a transform that only translates and scales uniformly
// (all text in a normal UI) are rasterized once per font, glyph, device
// size and quarter-pixel horizontal offset and cached in the Renderer.
// Baselines snap to whole device pixels, which keeps stems sharp and
// limits the variants to four. Before the bands are drawn, Render rasterizes
// every glyph the regions need, so workers only read the cache.
//
// Any other transform (rotation, skew, uneven scale) fills the glyph
// outlines as one path, uncached.

// subpixel is the number of horizontal glyph positions per pixel.
const subpixel = 4

// maxGlyphs is the cache size above which glyphs not used by the last
// Render are dropped.
const maxGlyphs = 4096

type glyphKey struct {
	font paint.Font
	id   paint.GlyphID
	ppem float32
	sub  uint8
}

// glyphMask is a rasterized glyph. Coordinates are relative to the pen,
// the integer device pixel the glyph origin snapped to.
type glyphMask struct {
	rect image.Rectangle
	a    []uint8 // rect.Dx() × rect.Dy() coverage; nil when empty
	// Color glyphs: img covers rect, one image pixel per device pixel.
	img  *paint.Image
	used uint64
}

type glyphCache struct {
	m    map[glyphKey]*glyphMask
	gen  uint64
	ras  rasterizer
	flat flattener
	path paint.Path
}

// uniformScale returns the scale of a transform that only translates and
// scales uniformly.
func uniformScale(m paint.Affine) (float32, bool) {
	return m.A, m.B == 0 && m.C == 0 && m.A > 0 && m.A == m.D
}

// place returns the subpixel offset and the pen of glyph g.
func place(m paint.Affine, g paint.Glyph) (sub uint8, x, y int) {
	dx := float64(m.A*g.X + m.E)
	dy := float64(m.D*g.Y + m.F)
	fx := math.Floor(dx)
	q := int(math.Round((dx - fx) * subpixel))
	x = int(fx)
	if q == subpixel {
		x, q = x+1, 0
	}
	return uint8(q), x, int(math.Round(dy))
}

// prepare rasterizes the missing glyphs of glyph operations that touch
// regions.
func (c *glyphCache) prepare(l *paint.List, regions []image.Rectangle) {
	c.gen++
	for i := range l.Len() {
		op := l.Op(i)
		if op.Kind != paint.OpGlyphs || !touches(op.Bounds, regions) {
			continue
		}
		s, ok := uniformScale(op.Transform)
		if !ok {
			continue
		}
		ppem := op.Size * s
		for _, g := range op.Glyphs {
			sub, _, _ := place(op.Transform, g)
			c.get(glyphKey{op.Font, g.ID, ppem, sub})
		}
	}
	if len(c.m) > maxGlyphs {
		for k, e := range c.m {
			if e.used != c.gen {
				delete(c.m, k)
			}
		}
	}
}

func touches(r image.Rectangle, regions []image.Rectangle) bool {
	for _, g := range regions {
		if r.Overlaps(g) {
			return true
		}
	}
	return false
}

func (c *glyphCache) get(k glyphKey) *glyphMask {
	if e, ok := c.m[k]; ok {
		e.used = c.gen
		return e
	}
	if c.m == nil {
		c.m = make(map[glyphKey]*glyphMask)
	}
	e := c.rasterize(k)
	e.used = c.gen
	c.m[k] = e
	return e
}

func (c *glyphCache) rasterize(k glyphKey) *glyphMask {
	e := &glyphMask{}
	c.path.Reset()
	if !k.font.GlyphPath(k.id, k.ppem, &c.path) {
		img, dst, ok := k.font.GlyphImage(k.id, k.ppem)
		if ok && img != nil && img.Width > 0 && img.Height > 0 {
			x0, y0 := int(math.Round(float64(dst.X0))), int(math.Round(float64(dst.Y0)))
			e.img, e.rect = img, image.Rect(x0, y0, x0+img.Width, y0+img.Height)
		}
		return e
	}
	if c.path.Empty() {
		return e
	}
	dx := float32(k.sub) / subpixel
	b := c.path.Bounds().Offset(dx, 0).Pixels()
	if b.Empty() {
		return e
	}
	c.ras.reset(b.Min.X, b.Max.X, b.Min.Y, b.Max.Y, paint.NonZero)
	c.flat.fill(&c.path, paint.Translate(dx, 0), &c.ras)
	e.rect, e.a = b, make([]uint8, b.Dx()*b.Dy())
	hit := false
	for y := b.Min.Y; y < b.Max.Y; y++ {
		row := e.a[(y-b.Min.Y)*b.Dx() : (y-b.Min.Y+1)*b.Dx()]
		if c.ras.row(y, b.Min.X, b.Max.X, row) {
			hit = true
		}
	}
	if !hit {
		e.rect, e.a = image.Rectangle{}, nil
	}
	return e
}

// placed is a cached glyph at a pen position in device pixels.
type placed struct {
	m    *glyphMask
	x, y int
}

// glyphShape is the coverage of the outline glyphs of one operation: the
// sum of their masks, which is exact where glyphs only touch (joined
// Arabic letters) and close enough where marks overlap.
type glyphShape struct {
	masks  []placed
	colors []placed
}

// glyphs prepares the glyphs of op that fall into area.
func (w *worker) glyphs(op *paint.Op, area image.Rectangle) shape {
	gs := &w.shapes.glyphs
	gs.masks, gs.colors = gs.masks[:0], gs.colors[:0]
	s, ok := uniformScale(op.Transform)
	if !ok {
		return w.glyphPath(op, area)
	}
	ppem := op.Size * s
	for _, g := range op.Glyphs {
		sub, x, y := place(op.Transform, g)
		e := w.cache.m[glyphKey{op.Font, g.ID, ppem, sub}]
		if e == nil || e.rect.Empty() || !e.rect.Add(image.Pt(x, y)).Overlaps(area) {
			continue
		}
		if e.img != nil {
			gs.colors = append(gs.colors, placed{e, x, y})
		} else {
			gs.masks = append(gs.masks, placed{e, x, y})
		}
	}
	return gs
}

func (s *glyphShape) row(y, x0, x1 int, cov []uint8) bool {
	hit := false
	for _, p := range s.masks {
		r := p.m.rect.Add(image.Pt(p.x, p.y))
		if y < r.Min.Y || y >= r.Max.Y || r.Max.X <= x0 || r.Min.X >= x1 {
			continue
		}
		if !hit {
			clear(cov)
			hit = true
		}
		a, b := max(r.Min.X, x0), min(r.Max.X, x1)
		off := (y-r.Min.Y)*r.Dx() + a - r.Min.X
		src := p.m.a[off : off+b-a]
		dst := cov[a-x0 : b-x0]
		for i, v := range src {
			dst[i] = uint8(min(int(dst[i])+int(v), 255))
		}
	}
	return hit
}

// glyphPath fills the outline glyphs of op as one path in user space, for
// transforms the cache does not handle. Color glyphs become images placed
// in user space.
func (w *worker) glyphPath(op *paint.Op, area image.Rectangle) shape {
	p := &w.shapes.path
	p.Reset()
	var g1 paint.Path
	for _, g := range op.Glyphs {
		g1.Reset()
		if !op.Font.GlyphPath(g.ID, op.Size, &g1) {
			continue
		}
		appendPath(p, &g1, g.X, g.Y)
	}
	if p.Empty() {
		return nil
	}
	return w.fillPath(op, p, paint.NonZero, area)
}

func appendPath(dst, src *paint.Path, dx, dy float32) {
	dst.Verbs = append(dst.Verbs, src.Verbs...)
	for _, q := range src.Points {
		dst.Points = append(dst.Points, paint.Point{X: q.X + dx, Y: q.Y + dy})
	}
}

// drawColorGlyphs draws the color glyphs of op: cached images for the
// uniform case, images rendered at the device size and placed in user
// space otherwise.
func (w *worker) drawColorGlyphs(op *paint.Op, area image.Rectangle) {
	if _, ok := uniformScale(op.Transform); ok {
		for _, p := range w.shapes.glyphs.colors {
			r := p.m.rect.Add(image.Pt(p.x, p.y))
			dr := paint.Rect{X0: float32(r.Min.X), Y0: float32(r.Min.Y), X1: float32(r.Max.X), Y1: float32(r.Max.Y)}
			w.drawImage(paint.Identity, dr, p.m.img, paint.Nearest, r.Intersect(area))
		}
		return
	}
	s := op.Transform.MaxScale()
	if !(s > 0) {
		return
	}
	var g1 paint.Path
	for _, g := range op.Glyphs {
		g1.Reset()
		if op.Font.GlyphPath(g.ID, op.Size, &g1) {
			continue
		}
		img, dst, ok := op.Font.GlyphImage(g.ID, op.Size*s)
		if !ok || img == nil {
			continue
		}
		k := 1 / s // rendered at op.Size*s: back to user units
		ur := paint.Rect{X0: g.X + dst.X0*k, Y0: g.Y + dst.Y0*k, X1: g.X + dst.X1*k, Y1: g.Y + dst.Y1*k}
		b := op.Transform.TransformRect(ur).Inset(-1).Pixels().Intersect(area)
		w.drawImage(op.Transform, ur, img, paint.Bilinear, b)
	}
}

// drawImage blends img placed over r (user space, transform m) into the
// pixels of area.
func (w *worker) drawImage(m paint.Affine, r paint.Rect, img *paint.Image, f paint.Filter, area image.Rectangle) {
	if area.Empty() {
		return
	}
	tmp := paint.Op{Kind: paint.OpRRect, Transform: m, RRect: paint.RRect{Rect: r},
		Brush: paint.ImageBrush(img, r, f), Bounds: area}
	w.fill(&tmp, area)
}
