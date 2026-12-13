package soft

import (
	"image"

	"github.com/mago-ui/mago/paint"
)

// surface is a premultiplied pixel buffer covering rect in device space.
type surface struct {
	pix    []uint32
	stride int
	rect   image.Rectangle
}

func (s *surface) row(y, x0, x1 int) []uint32 {
	off := (y-s.rect.Min.Y)*s.stride - s.rect.Min.X
	return s.pix[off+x0 : off+x1]
}

// mask is clip coverage over rect.
type mask struct {
	a    []uint8
	rect image.Rectangle
}

func (m *mask) row(y, x0, x1 int) []uint8 {
	off := (y-m.rect.Min.Y)*m.rect.Dx() - m.rect.Min.X
	return m.a[off+x0 : off+x1]
}

// state is what a push saves.
type state struct {
	dst     *surface
	clip    image.Rectangle
	mask    *mask
	layer   bool
	opacity float32
}

// worker draws one band at a time with its own scratch memory.
type worker struct {
	dst    *surface
	target image.Rectangle
	clip   image.Rectangle
	mask   *mask
	stack  []state

	cov    []uint8
	colors []uint32
	ras    rasterizer
	flat   flattener
	shapes shapes
	src    source
	cache  *glyphCache // read-only while drawing

	freeSurf []*surface
	freeMask []*mask
}

func (w *worker) render(dst *surface, l *paint.List, band image.Rectangle, bg uint32) {
	w.dst, w.target, w.clip, w.mask = dst, dst.rect, band, nil
	w.stack = w.stack[:0]
	for y := band.Min.Y; y < band.Max.Y; y++ {
		fill32(dst.row(y, band.Min.X, band.Max.X), bg)
	}
	n := l.Len()
	for i := 0; i < n; i++ {
		op := l.Op(i)
		switch op.Kind {
		case paint.OpPop:
			w.pop()
		case paint.OpClipRRect, paint.OpClipPath, paint.OpLayer:
			r := op.Bounds.Intersect(w.clip)
			if r.Empty() {
				i = n
				if op.End >= 0 {
					i = op.End
				}
				continue
			}
			if op.Kind == paint.OpLayer {
				w.pushLayer(op, r)
			} else {
				w.pushClip(op, r)
			}
		default:
			if op.Bounds.Overlaps(w.clip) {
				w.draw(l, i)
			}
		}
	}
	for len(w.stack) > 0 {
		w.pop()
	}
	w.dst = nil
}

func (w *worker) scratch(n int) ([]uint8, []uint32) {
	if cap(w.cov) < n {
		w.cov = make([]uint8, n)
		w.colors = make([]uint32, n)
	}
	return w.cov[:n], w.colors[:n]
}

// draw fills operation i inside the current clip.
func (w *worker) draw(l *paint.List, i int) {
	op := l.Op(i)
	area := op.Bounds.Intersect(w.clip)
	if op.Kind == paint.OpShadow {
		w.shapes.cover, w.shapes.hasCover = rrectShape{}, false
		if w.mask == nil {
			w.shapes.cover, w.shapes.hasCover = covered(l, i)
		}
	}
	w.fill(op, area)
	if op.Kind == paint.OpGlyphs {
		w.drawColorGlyphs(op, area)
	}
}

// fill blends the brush of op through its coverage over area.
func (w *worker) fill(op *paint.Op, area image.Rectangle) {
	sh := w.shapeFor(op, area)
	if sh == nil {
		return
	}
	src, ok := w.source(op)
	if !ok {
		return
	}
	cov, colors := w.scratch(area.Dx())
	for y := area.Min.Y; y < area.Max.Y; y++ {
		if !sh.row(y, area.Min.X, area.Max.X, cov) {
			continue
		}
		if w.mask != nil && !applyMask(cov, w.mask.row(y, area.Min.X, area.Max.X)) {
			continue
		}
		dst := w.dst.row(y, area.Min.X, area.Max.X)
		if src.solid {
			blendSolid(dst, cov, src.color)
		} else {
			src.shade(y, area.Min.X, colors)
			blendColors(dst, cov, colors)
		}
	}
}

// covered returns the first opaque solid rounded rectangle drawn after
// operation i with no clip or layer starting or ending in between. Where
// it covers a pixel fully it overwrites it, so a shadow under it can skip
// that pixel: most of a card's shadow lies under the card.
func covered(l *paint.List, i int) (rrectShape, bool) {
	for j := i + 1; j < l.Len() && j < i+8; j++ {
		op := l.Op(j)
		switch op.Kind {
		case paint.OpRRect:
		case paint.OpPath, paint.OpStroke, paint.OpShadow, paint.OpGlyphs:
			continue
		default:
			return rrectShape{}, false
		}
		b := op.Brush
		if b.Gradient != nil || b.Image != nil || b.Color.A() != 255 {
			continue
		}
		if s, ok := analytic(op.RRect, op.Transform); ok {
			return s, true
		}
	}
	return rrectShape{}, false
}

// pushClip narrows the clip to r and, unless the shape is a pixel-aligned
// rectangle, multiplies the clip mask by its coverage.
func (w *worker) pushClip(op *paint.Op, r image.Rectangle) {
	w.stack = append(w.stack, state{dst: w.dst, clip: w.clip, mask: w.mask})
	if op.Kind == paint.OpClipRRect && pixelAligned(op) {
		w.clip = r
		if w.mask != nil {
			w.mask = w.subMask(w.mask, r)
		}
		return
	}
	sh := w.shapeFor(op, r)
	m := w.newMask(r)
	for y := r.Min.Y; y < r.Max.Y; y++ {
		row := m.row(y, r.Min.X, r.Max.X)
		if sh == nil || !sh.row(y, r.Min.X, r.Max.X, row) {
			clear(row)
			continue
		}
		if w.mask != nil {
			applyMask(row, w.mask.row(y, r.Min.X, r.Max.X))
		}
	}
	w.clip, w.mask = r, m
}

// subMask copies the part of m inside r, so masks always match the clip.
func (w *worker) subMask(m *mask, r image.Rectangle) *mask {
	n := w.newMask(r)
	for y := r.Min.Y; y < r.Max.Y; y++ {
		copy(n.row(y, r.Min.X, r.Max.X), m.row(y, r.Min.X, r.Max.X))
	}
	return n
}

// pixelAligned reports whether a clip rectangle has whole-pixel edges and
// square corners, so it needs no mask.
func pixelAligned(op *paint.Op) bool {
	if !op.RRect.Radii.IsZero() || !op.Transform.AxisAligned() {
		return false
	}
	d := op.Transform.TransformRect(op.RRect.Rect)
	return whole(d.X0) && whole(d.Y0) && whole(d.X1) && whole(d.Y1)
}

func whole(v float32) bool { return v == float32(int(v)) }

func (w *worker) pushLayer(op *paint.Op, r image.Rectangle) {
	w.stack = append(w.stack, state{dst: w.dst, clip: w.clip, mask: w.mask, layer: true, opacity: op.Opacity})
	s := w.newSurface(r)
	w.dst, w.clip, w.mask = s, r, nil
}

func (w *worker) pop() {
	n := len(w.stack) - 1
	if n < 0 {
		return
	}
	st := w.stack[n]
	w.stack = w.stack[:n]
	if w.mask != nil && w.mask != st.mask {
		w.freeMask = append(w.freeMask, w.mask)
	}
	if st.layer {
		w.composite(w.dst, st)
		w.freeSurf = append(w.freeSurf, w.dst)
	}
	w.dst, w.clip, w.mask = st.dst, st.clip, st.mask
}

// composite blends a finished layer onto the surface below.
func (w *worker) composite(layer *surface, st state) {
	r := layer.rect
	k := uint32(st.opacity*256 + 0.5)
	cov, _ := w.scratch(r.Dx())
	for y := r.Min.Y; y < r.Max.Y; y++ {
		fill8(cov, 255)
		if st.mask != nil && !applyMask(cov, st.mask.row(y, r.Min.X, r.Max.X)) {
			continue
		}
		blendLayer(st.dst.row(y, r.Min.X, r.Max.X), cov, layer.row(y, r.Min.X, r.Max.X), k)
	}
}

func (w *worker) newSurface(r image.Rectangle) *surface {
	n := r.Dx() * r.Dy()
	var s *surface
	if k := len(w.freeSurf); k > 0 {
		s, w.freeSurf = w.freeSurf[k-1], w.freeSurf[:k-1]
	} else {
		s = &surface{}
	}
	if cap(s.pix) < n {
		s.pix = make([]uint32, n)
	}
	s.pix, s.stride, s.rect = s.pix[:n], r.Dx(), r
	clear(s.pix)
	return s
}

func (w *worker) newMask(r image.Rectangle) *mask {
	n := r.Dx() * r.Dy()
	var m *mask
	if k := len(w.freeMask); k > 0 {
		m, w.freeMask = w.freeMask[k-1], w.freeMask[:k-1]
	} else {
		m = &mask{}
	}
	if cap(m.a) < n {
		m.a = make([]uint8, n)
	}
	m.a, m.rect = m.a[:n], r
	return m
}
