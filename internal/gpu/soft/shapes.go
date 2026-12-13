package soft

import (
	"image"
	"math"

	"github.com/mago-ui/mago/paint"
)

// shape produces coverage row by row. row writes coverage for pixels
// [x0, x1) of row y into cov and reports false, leaving cov unspecified,
// when the whole row is empty. The value of a pixel must not depend on x0,
// x1 or the order of calls.
type shape interface {
	row(y, x0, x1 int, cov []uint8) bool
}

// shapes holds reusable shape state for one worker.
type shapes struct {
	rr     rrectShape
	shadow shadowShape
	glyphs glyphShape
	path   paint.Path
	// cover is what covered found for the shadow being drawn.
	cover    rrectShape
	hasCover bool
}

// tolerance is the flattening error in device pixels.
const tolerance = 0.1

// shapeFor prepares the coverage of op for rows of area.
func (w *worker) shapeFor(op *paint.Op, area image.Rectangle) shape {
	m := op.Transform
	switch op.Kind {
	case paint.OpRRect, paint.OpClipRRect:
		if s, ok := analytic(op.RRect, m); ok {
			w.shapes.rr = s
			return &w.shapes.rr
		}
		w.shapes.path.Reset()
		w.shapes.path.RRect(op.RRect)
		return w.fillPath(op, &w.shapes.path, paint.NonZero, area)
	case paint.OpPath, paint.OpClipPath:
		return w.fillPath(op, &op.Path, op.Rule, area)
	case paint.OpStroke:
		w.prepare(op, area, paint.NonZero)
		w.flat.stroke(&op.Path, m, op.Stroke, &w.ras)
		return &w.ras
	case paint.OpShadow:
		if s, ok := newShadow(op.RRect, m, op.Blur); ok {
			s.cache, s.hideBuf = w.shapes.shadow.cache[:0], w.shapes.shadow.hideBuf // keep allocations
			s.cover, s.hasCover = w.shapes.cover, w.shapes.hasCover
			w.shapes.shadow = s
			return &w.shapes.shadow
		}
		if s, ok := analytic(op.RRect, m); ok {
			w.shapes.rr = s
			return &w.shapes.rr
		}
		w.shapes.path.Reset()
		w.shapes.path.RRect(op.RRect)
		return w.fillPath(op, &w.shapes.path, paint.NonZero, area)
	case paint.OpGlyphs:
		return w.glyphs(op, area)
	}
	return nil
}

func (w *worker) fillPath(op *paint.Op, p *paint.Path, rule paint.FillRule, area image.Rectangle) shape {
	w.prepare(op, area, rule)
	w.flat.fill(p, op.Transform, &w.ras)
	return &w.ras
}

// prepare sizes the rasterizer: rows of area, columns of the operation's
// bounds inside the target. The columns must not depend on the band, so
// pixels come out the same in every band.
func (w *worker) prepare(op *paint.Op, area image.Rectangle, rule paint.FillRule) {
	cols := op.Bounds.Intersect(w.target)
	w.ras.reset(cols.Min.X, cols.Max.X, area.Min.Y, area.Max.Y, rule)
}

// rrectShape is an axis-aligned rounded rectangle in device pixels.
type rrectShape struct {
	x0, y0, x1, y1 float32
	tl, tr, br, bl float32
}

// analytic converts rr to device space if the transform keeps it an
// axis-aligned rounded rectangle with circular corners.
func analytic(rr paint.RRect, m paint.Affine) (rrectShape, bool) {
	if !m.AxisAligned() {
		return rrectShape{}, false
	}
	if !rr.Radii.IsZero() && math.Abs(float64(m.A-m.D)) > 1e-6*float64(m.A) {
		return rrectShape{}, false
	}
	d := m.TransformRect(rr.Rect)
	k := m.A
	return rrectShape{d.X0, d.Y0, d.X1, d.Y1, rr.Radii.TL * k, rr.Radii.TR * k, rr.Radii.BR * k, rr.Radii.BL * k}, true
}

func clamp01(v float32) float32 { return min(max(v, 0), 1) }

func (s *rrectShape) row(y, x0, x1 int, cov []uint8) bool {
	fy := float32(y)
	cy := clamp01(min(fy+1, s.y1) - max(fy, s.y0))
	if toCov(cy) == 0 {
		return false
	}
	py := fy + 0.5
	var c corners
	switch {
	case py < s.y0+s.tl:
		c.lr, c.lcy = s.tl, s.y0+s.tl
	case py > s.y1-s.bl:
		c.lr, c.lcy = s.bl, s.y1-s.bl
	}
	switch {
	case py < s.y0+s.tr:
		c.rr, c.rcy = s.tr, s.y0+s.tr
	case py > s.y1-s.br:
		c.rr, c.rcy = s.br, s.y1-s.br
	}
	// Columns in [xa, xb) are fully inside horizontally and clear of the
	// corners, so their coverage is the row's vertical coverage.
	// Columns outside [xs, xe) do not touch the rectangle at all.
	xs := min(max(int(math.Floor(float64(s.x0))), x0), x1)
	xe := min(max(int(math.Ceil(float64(s.x1))), xs), x1)
	xa := min(max(int(math.Ceil(float64(s.x0+c.lr))), xs), xe)
	xb := min(max(int(math.Floor(float64(s.x1-c.rr))), xa), xe)
	clear(cov[:xs-x0])
	full := toCov(cy)
	if c.lr > 0 {
		// Pixels far enough outside or inside the arc get the value at()
		// would give them; only those near it are computed.
		ccx := s.x0 + c.lr
		out, in := arcSpan(c.lr, py-c.lcy)
		for x := xs; x < xa; x++ {
			switch px := float32(x) + 0.5; {
			case ccx-px >= out:
				cov[x-x0] = 0
			case ccx-px <= in:
				cov[x-x0] = full
			default:
				cov[x-x0] = s.at(x, py, cy, &c)
			}
		}
	} else {
		for x := xs; x < xa; x++ {
			cov[x-x0] = s.at(x, py, cy, &c)
		}
	}
	fill8(cov[xa-x0:xb-x0], full)
	if c.rr > 0 {
		ccx := s.x1 - c.rr
		out, in := arcSpan(c.rr, py-c.rcy)
		for x := xb; x < xe; x++ {
			switch px := float32(x) + 0.5; {
			case px-ccx >= out:
				cov[x-x0] = 0
			case px-ccx <= in:
				cov[x-x0] = full
			default:
				cov[x-x0] = s.at(x, py, cy, &c)
			}
		}
	} else {
		for x := xb; x < xe; x++ {
			cov[x-x0] = s.at(x, py, cy, &c)
		}
	}
	clear(cov[xe-x0:])
	return true
}

// arcSpan returns, for a corner of radius r at vertical offset dy from its
// center, the horizontal offsets beyond which a pixel center is surely
// outside the antialiased edge (coverage 0) and within which it is surely
// inside (coverage 1). The 0.01 margins absorb rounding, so the shortcut
// gives exactly what at() computes.
func arcSpan(r, dy float32) (out, in float32) {
	out = float32(math.Sqrt(float64(max((r+0.5)*(r+0.5)-dy*dy, 0)))) + 0.01
	in = -1
	if t := (r-0.5)*(r-0.5) - dy*dy; r > 0.5 && t > 0 {
		in = float32(math.Sqrt(float64(t))) - 0.01
	}
	return out, in
}

// corners are the corner circles that reach the current row: radius and
// center y on the left and on the right.
type corners struct{ lr, lcy, rr, rcy float32 }

func (s *rrectShape) at(x int, py, cy float32, c *corners) uint8 {
	fx := float32(x)
	px := fx + 0.5
	v := clamp01(min(fx+1, s.x1)-max(fx, s.x0)) * cy
	switch {
	case c.lr > 0 && px < s.x0+c.lr:
		d := hypot(px-(s.x0+c.lr), py-c.lcy) - c.lr
		v = min(v, clamp01(0.5-d))
	case c.rr > 0 && px > s.x1-c.rr:
		d := hypot(px-(s.x1-c.rr), py-c.rcy) - c.rr
		v = min(v, clamp01(0.5-d))
	}
	return toCov(v)
}

func hypot(x, y float32) float32 { return float32(math.Sqrt(float64(x*x + y*y))) }

// shadowShape is a rounded rectangle blurred by a Gaussian, evaluated in
// closed form: exact along straight edges, with the corner integral
// approximated by four samples (Evan Wallace, "Fast rounded rectangle
// shadows").
type shadowShape struct {
	cx, cy, hx, hy float32
	r              [4]float32 // TL, TR, BR, BL
	sigma          float32
	k              float32 // sqrt(1/2)/sigma
	norm           float32 // 1/(sqrt(2π)·sigma)
	// Rows with |py-cy| < midY and columns with |px-cx| < midX are away
	// from every corner: there the value depends on one coordinate only.
	midX, midY float32
	reach      float32
	// cover is an opaque shape drawn later: where it covers a pixel
	// fully, the shadow is skipped.
	cover    rrectShape
	hasCover bool
	hideBuf  []uint8
	// mirror is x + x' for pixels symmetric about cx, or -1.
	mirror int
	// local shapes are evaluated at inv(pixel center) in user space.
	local bool
	inv   paint.Affine

	cache      []uint8
	cx0, cx1   int
	cacheValid bool
}

func newShadow(rr paint.RRect, m paint.Affine, blur float32) (shadowShape, bool) {
	scale := m.MaxScale()
	sigma := blur / 2 * scale
	if !(sigma >= 0.25) {
		return shadowShape{}, false
	}
	var d paint.Rect
	var k float32
	var inv paint.Affine
	local := false
	if a, ok := analytic(rr, m); ok {
		d, k = paint.Rect{X0: a.x0, Y0: a.y0, X1: a.x1, Y1: a.y1}, 1
		rr.Radii = paint.Radii{TL: a.tl, TR: a.tr, BR: a.br, BL: a.bl}
	} else {
		// Rotated: the blur is isotropic, so evaluate it in the shape's own
		// space, exact for rotation with uniform scale. Skew is approximate.
		if inv, ok = m.Invert(); !ok {
			return shadowShape{}, false
		}
		d, k, local, sigma = rr.Rect, 1, true, blur/2
	}
	s := shadowShape{
		cx: (d.X0 + d.X1) / 2, cy: (d.Y0 + d.Y1) / 2,
		hx: d.W() / 2, hy: d.H() / 2,
		r:     [4]float32{rr.Radii.TL * k, rr.Radii.TR * k, rr.Radii.BR * k, rr.Radii.BL * k},
		sigma: sigma,
		k:     float32(math.Sqrt(0.5)) / sigma,
		norm:  1 / (float32(math.Sqrt(2*math.Pi)) * sigma),
		reach: 3 * sigma,
		local: local,
		inv:   inv,
	}
	s.mirror = -1
	if c2 := 2 * s.cx; c2 == float32(int(c2)) {
		s.mirror = int(c2) - 1
	}
	rmax := max(s.r[0], s.r[1], s.r[2], s.r[3])
	s.midX, s.midY = s.hx-rmax-s.reach, s.hy-rmax-s.reach
	return s, true
}

func (s *shadowShape) row(y, x0, x1 int, cov []uint8) bool {
	py := float32(y) + 0.5
	if s.local {
		for x := x0; x < x1; x++ {
			p := s.inv.Apply(paint.Point{X: float32(x) + 0.5, Y: py})
			cov[x-x0] = toCov(s.value(p.X, p.Y))
		}
		return true
	}
	dy := py - s.cy
	if abs32(dy) >= s.hy+s.reach {
		return false
	}
	hide := s.coverRow(y, x0, x1)
	if abs32(dy) < s.midY {
		if !s.cacheValid || s.cx0 != x0 || s.cx1 != x1 {
			s.fillCache(x0, x1)
		}
		copy(cov, s.cache)
		for i, h := range hide {
			if h == 255 {
				cov[i] = 0
			}
		}
		return true
	}
	sm := s.samples(py)
	mid := toCov(s.valueAt(s.cx, &sm))
	// With equal spans on both sides and pixel centers symmetric about
	// cx, the right half mirrors the left bit for bit: erf is computed
	// exactly odd.
	mirror := s.mirror >= 0 && sm.left == sm.right
	for x := x0; x < x1; x++ {
		i := x - x0
		if hide != nil && hide[i] == 255 {
			cov[i] = 0
			continue
		}
		px := float32(x) + 0.5
		switch {
		case abs32(px-s.cx) < s.midX:
			cov[i] = mid
		case mirror && px > s.cx && s.mirror-x >= x0 && (hide == nil || hide[s.mirror-x-x0] != 255):
			cov[i] = cov[s.mirror-x-x0]
		default:
			cov[i] = toCov(s.valueAt(px, &sm))
		}
	}
	return true
}

// coverRow returns the coverage of the opaque shape drawn later over this
// row, or nil. Pixels where it is 255 are overwritten anyway.
func (s *shadowShape) coverRow(y, x0, x1 int) []uint8 {
	if !s.hasCover {
		return nil
	}
	if cap(s.hideBuf) < x1-x0 {
		s.hideBuf = make([]uint8, x1-x0)
	}
	buf := s.hideBuf[:x1-x0]
	if !s.cover.row(y, x0, x1, buf) {
		return nil
	}
	return buf
}

// fillCache computes the profile of middle rows, evaluated at the center
// row so that it does not depend on which row asks first.
func (s *shadowShape) fillCache(x0, x1 int) {
	if cap(s.cache) < x1-x0 {
		s.cache = make([]uint8, x1-x0)
	}
	s.cache = s.cache[:x1-x0]
	sm := s.samples(s.cy)
	mid := toCov(s.valueAt(s.cx, &sm))
	for x := x0; x < x1; x++ {
		px := float32(x) + 0.5
		if abs32(px-s.cx) < s.midX {
			s.cache[x-x0] = mid
		} else {
			s.cache[x-x0] = toCov(s.valueAt(px, &sm))
		}
	}
	s.cx0, s.cx1, s.cacheValid = x0, x1, true
}

// samples are the four Gaussian samples along y used for one row: their
// offsets from the row and their weights. They depend on y only.
// samples are the four Gaussian samples along y used for one row: their
// weights and, for the left and right halves (whose corners may differ),
// the scaled half-width of the rounded rectangle at each sample. They
// depend on y only.
type samples struct {
	ws          [4]float32
	left, right [4]float32 // curved half-width times k
}

func (s *shadowShape) samples(py float32) samples {
	y := py - s.cy
	low, high := y-s.hy, y+s.hy
	start := min(max(-s.reach, low), high)
	end := min(max(s.reach, low), high)
	step := (end - start) / 4
	t := start + step/2
	rl, rr := s.r[3], s.r[2] // bottom corners
	if y < 0 {
		rl, rr = s.r[0], s.r[1]
	}
	var sm samples
	for i := range 4 {
		yi := abs32(y - t)
		sm.ws[i] = float32(math.Exp(float64(-t*t*s.k*s.k))) * s.norm * step * 0.5
		sm.left[i] = s.curved(yi, rl) * s.k
		sm.right[i] = s.curved(yi, rr) * s.k
		t += step
	}
	return sm
}

// curved returns the half-width of the rounded rectangle at height y from
// its center.
func (s *shadowShape) curved(y, corner float32) float32 {
	delta := min(s.hy-corner-y, 0)
	return s.hx - corner + float32(math.Sqrt(float64(max(0, corner*corner-delta*delta))))
}

func (s *shadowShape) value(px, py float32) float32 {
	sm := s.samples(py)
	return s.valueAt(px, &sm)
}

// valueAt evaluates the blurred shape at px in the row sm describes: for
// each sample, the Gaussian integral across the row's span.
func (s *shadowShape) valueAt(px float32, sm *samples) float32 {
	x := (px - s.cx) * s.k
	c := &sm.right
	if x < 0 {
		c = &sm.left
	}
	var v float32
	for i := range 4 {
		v += (erf(x+c[i]) - erf(x-c[i])) * sm.ws[i]
	}
	return v
}

// erfTable holds erf on [0, erfMax] in erfSteps steps.
const (
	erfMax   = 3
	erfSteps = 1536
)

var erfTable = func() (t [erfSteps + 2]float32) {
	for i := range t {
		t[i] = float32(math.Erf(float64(i) * erfMax / erfSteps))
	}
	return t
}()

// erf is the error function from a table with linear interpolation
// (error below 1e-5; 1 - erf(3) is 2e-5).
func erf(x float32) float32 {
	sign := float32(1)
	if x < 0 {
		sign, x = -1, -x
	}
	if x >= erfMax {
		return sign
	}
	f := x * (erfSteps / erfMax)
	i := int(f)
	a := erfTable[i]
	return sign * (a + (erfTable[i+1]-a)*(f-float32(i)))
}

func abs32(v float32) float32 {
	if v < 0 {
		return -v
	}
	return v
}
