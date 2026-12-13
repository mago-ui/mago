package soft

import (
	"math"

	"github.com/mago-ui/mago/paint"
)

// rasterizer accumulates the signed area of polygon edges per pixel cell
// (the font-rs technique); a running sum along a row gives each pixel's
// winding coverage. It covers columns [ox, ox+w) and rows [oy, oy+h).
// Edges left of ox are clamped onto ox, which keeps their winding, and
// edges right of the window are clamped onto its right side, where they
// no longer matter. Every row is computed from the edge endpoints alone,
// so a pixel's coverage does not depend on which rows are in the window.
type rasterizer struct {
	acc            []float32
	ox, oy, w, h   int
	stride         int
	xl, xr, yt, yb float32
	rule           paint.FillRule
}

func (r *rasterizer) reset(x0, x1, y0, y1 int, rule paint.FillRule) {
	r.ox, r.oy, r.w, r.h = x0, y0, max(x1-x0, 0), max(y1-y0, 0)
	r.stride = r.w + 2
	r.xl, r.xr, r.yt, r.yb = float32(x0), float32(x0+r.w), float32(y0), float32(y0+r.h)
	r.rule = rule
	n := r.stride * r.h
	if cap(r.acc) < n {
		r.acc = make([]float32, n)
	}
	r.acc = r.acc[:n]
	clear(r.acc)
}

// polygon adds the closed polygon pts. With positive false the edges are
// added reversed, which flips the winding.
func (r *rasterizer) polygon(pts []paint.Point, positive bool) {
	n := len(pts)
	if n < 2 {
		return
	}
	for i := range n {
		a, b := pts[i], pts[(i+1)%n]
		if positive {
			r.line(a.X, a.Y, b.X, b.Y)
		} else {
			r.line(b.X, b.Y, a.X, a.Y)
		}
	}
}

// line adds one edge in device pixels.
func (r *rasterizer) line(x0, y0, x1, y1 float32) {
	if y0 == y1 || (y0 < r.yt && y1 < r.yt) || (y0 >= r.yb && y1 >= r.yb) {
		return
	}
	if math.IsNaN(float64(x0 + y0 + x1 + y1)) {
		return
	}
	for _, e := range [2]float32{r.xl, r.xr} {
		if (x0 < e && x1 > e) || (x0 > e && x1 < e) {
			ym := y0 + (e-x0)/(x1-x0)*(y1-y0)
			r.line(x0, y0, e, ym)
			r.line(e, ym, x1, y1)
			return
		}
	}
	switch {
	case x0 < r.xl || x1 < r.xl:
		x0, x1 = r.xl, r.xl
	case x0 > r.xr || x1 > r.xr:
		x0, x1 = r.xr, r.xr
	}
	r.edge(x0-r.xl, y0, x1-r.xl, y1)
}

// edge accumulates an edge whose x lies in [0, w].
func (r *rasterizer) edge(x0, y0, x1, y1 float32) {
	dir := float32(1)
	if y0 > y1 {
		x0, y0, x1, y1 = x1, y1, x0, y0
		dir = -1
	}
	dxdy := (x1 - x0) / (y1 - y0)
	top := max(int(math.Floor(float64(y0))), r.oy)
	bot := min(int(math.Ceil(float64(y1))), r.oy+r.h)
	wf := float32(r.w)
	for y := top; y < bot; y++ {
		ya, yb := max(float32(y), y0), min(float32(y+1), y1)
		if yb <= ya {
			continue
		}
		d := (yb - ya) * dir
		xa := min(max(x0+(ya-y0)*dxdy, 0), wf)
		xb := min(max(x0+(yb-y0)*dxdy, 0), wf)
		row := r.acc[(y-r.oy)*r.stride : (y-r.oy+1)*r.stride]
		lo, hi := min(xa, xb), max(xa, xb)
		lof := float32(math.Floor(float64(lo)))
		hic := float32(math.Ceil(float64(hi)))
		loi, hii := int(lof), int(hic)
		if hii <= loi+1 {
			xm := 0.5*(xa+xb) - lof
			row[loi] += d - d*xm
			row[loi+1] += d * xm
			continue
		}
		s := 1 / (hi - lo)
		x0f := lo - lof
		a0 := 0.5 * s * (1 - x0f) * (1 - x0f)
		x1f := hi - hic + 1
		am := 0.5 * s * x1f * x1f
		row[loi] += d * a0
		if hii == loi+2 {
			row[loi+1] += d * (1 - a0 - am)
		} else {
			a1 := s * (1.5 - x0f)
			row[loi+1] += d * (a1 - a0)
			for xi := loi + 2; xi < hii-1; xi++ {
				row[xi] += d * s
			}
			a2 := a1 + float32(hii-loi-3)*s
			row[hii-1] += d * (1 - a2 - am)
		}
		row[hii] += d * am
	}
}

func (r *rasterizer) row(y, x0, _ int, cov []uint8) bool {
	if y < r.oy || y >= r.oy+r.h {
		return false
	}
	a := r.acc[(y-r.oy)*r.stride : (y-r.oy+1)*r.stride]
	var s float32
	i0 := x0 - r.ox
	for _, v := range a[:i0] {
		s += v
	}
	left := false
	evenOdd := r.rule == paint.EvenOdd
	for i := range cov {
		s += a[i0+i]
		v := abs32(s)
		if evenOdd {
			v -= 2 * float32(math.Floor(float64(v/2)))
			if v > 1 {
				v = 2 - v
			}
		}
		c := toCov(v)
		cov[i] = c
		left = left || c != 0
	}
	return left
}

// flattener turns paths into polygons.
type flattener struct {
	pts []paint.Point
	k   stroker
}

// subpaths flattens p after transform m with tolerance tol and calls emit
// for every subpath.
func (f *flattener) subpaths(p *paint.Path, m paint.Affine, tol float32, emit func(pts []paint.Point, closed bool)) {
	f.pts = f.pts[:0]
	flush := func(closed bool) {
		if len(f.pts) > 0 {
			emit(f.pts, closed)
		}
		f.pts = f.pts[:0]
	}
	var cur paint.Point
	i := 0
	for _, v := range p.Verbs {
		switch v {
		case paint.MoveTo:
			flush(false)
			cur = m.Apply(p.Points[i])
			f.pts = append(f.pts, cur)
		case paint.LineTo:
			cur = m.Apply(p.Points[i])
			f.pts = append(f.pts, cur)
		case paint.QuadTo:
			c, e := m.Apply(p.Points[i]), m.Apply(p.Points[i+1])
			dd := hypot(cur.X-2*c.X+e.X, cur.Y-2*c.Y+e.Y)
			n := segments(dd/4, tol)
			for j := 1; j <= n; j++ {
				t := float32(j) / float32(n)
				u := 1 - t
				f.pts = append(f.pts, paint.Point{
					X: u*u*cur.X + 2*u*t*c.X + t*t*e.X,
					Y: u*u*cur.Y + 2*u*t*c.Y + t*t*e.Y,
				})
			}
			cur = e
		case paint.CubeTo:
			c1, c2, e := m.Apply(p.Points[i]), m.Apply(p.Points[i+1]), m.Apply(p.Points[i+2])
			dd := max(hypot(cur.X-2*c1.X+c2.X, cur.Y-2*c1.Y+c2.Y), hypot(c1.X-2*c2.X+e.X, c1.Y-2*c2.Y+e.Y))
			n := segments(dd*0.75, tol)
			for j := 1; j <= n; j++ {
				t := float32(j) / float32(n)
				u := 1 - t
				a, b, c, d := u*u*u, 3*u*u*t, 3*u*t*t, t*t*t
				f.pts = append(f.pts, paint.Point{
					X: a*cur.X + b*c1.X + c*c2.X + d*e.X,
					Y: a*cur.Y + b*c1.Y + c*c2.Y + d*e.Y,
				})
			}
			cur = e
		case paint.Close:
			flush(true)
		}
		i += v.Points()
	}
	flush(false)
}

// segments returns how many lines approximate a curve whose deviation
// for one line is dev.
func segments(dev, tol float32) int {
	n := int(math.Ceil(math.Sqrt(float64(dev / tol))))
	return min(max(n, 1), 1000)
}

// fill adds the inside of p, transformed by m, to r.
func (f *flattener) fill(p *paint.Path, m paint.Affine, r *rasterizer) {
	f.subpaths(p, m, tolerance, func(pts []paint.Point, _ bool) {
		r.polygon(pts, true)
	})
}

// stroke adds the outline of p with style s to r. The outline is built in
// user space, so non-uniform transforms stretch it correctly.
func (f *flattener) stroke(p *paint.Path, m paint.Affine, s paint.Stroke, r *rasterizer) {
	scale := m.MaxScale()
	if !(scale > 0) {
		return
	}
	f.k.init(m, s, scale, r)
	f.subpaths(p, paint.Identity, tolerance/scale, f.k.subpath)
}
