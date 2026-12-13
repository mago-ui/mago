package soft

import (
	"math"

	"github.com/mago-ui/mago/paint"
)

// stroker turns polylines in user space into positively wound polygons in
// device space: a quadrilateral per segment plus join and cap pieces. The
// rasterizer's nonzero rule unions the overlapping pieces, so translucent
// strokes are not darker where pieces overlap.
type stroker struct {
	m     paint.Affine
	s     paint.Stroke
	hw    float32 // half width
	scale float32
	r     *rasterizer

	dash  []float32
	pts   []paint.Point // deduplicated input
	piece []paint.Point // one dash
	poly  []paint.Point // device polygon
}

func (k *stroker) init(m paint.Affine, s paint.Stroke, scale float32, r *rasterizer) {
	k.m, k.s, k.hw, k.scale, k.r = m, s, s.Width/2, scale, r
	k.dash = k.dash[:0]
	total := float32(0)
	for _, d := range s.Dash {
		k.dash = append(k.dash, max(d, 0))
		total += max(d, 0)
	}
	if len(k.dash)%2 == 1 {
		k.dash = append(k.dash, k.dash...)
	}
	if !(total > 0) {
		k.dash = k.dash[:0]
	}
}

func (k *stroker) subpath(in []paint.Point, closed bool) {
	pts := k.pts[:0]
	for _, p := range in {
		if n := len(pts); n == 0 || !near(pts[n-1], p) {
			pts = append(pts, p)
		}
	}
	if closed && len(pts) > 1 && near(pts[0], pts[len(pts)-1]) {
		pts = pts[:len(pts)-1]
	}
	k.pts = pts
	if len(k.dash) > 0 {
		if closed && len(pts) > 1 {
			pts = append(pts, pts[0])
			k.pts = pts
		}
		k.dashed(pts)
		return
	}
	if closed && len(pts) > 2 {
		k.closedLine(pts)
		return
	}
	k.openLine(pts)
}

func near(a, b paint.Point) bool {
	return abs32(a.X-b.X) < 1e-5 && abs32(a.Y-b.Y) < 1e-5
}

// dashed splits pts by the dash pattern and strokes every dash as an open
// line.
func (k *stroker) dashed(pts []paint.Point) {
	var total float32
	for _, d := range k.dash {
		total += d
	}
	off := float32(math.Mod(float64(k.s.DashOffset), float64(total)))
	if off < 0 {
		off += total
	}
	i := 0
	for off >= k.dash[i] {
		off -= k.dash[i]
		i = (i + 1) % len(k.dash)
	}
	left := k.dash[i] - off // length left in the current dash or gap
	on := i%2 == 0
	k.piece = k.piece[:0]
	if on {
		k.piece = append(k.piece, pts[0])
	}
	for j := 1; j < len(pts); j++ {
		a, b := pts[j-1], pts[j]
		seg := hypot(b.X-a.X, b.Y-a.Y)
		pos := float32(0)
		for seg-pos > left {
			pos += left
			t := pos / seg
			p := paint.Point{X: a.X + (b.X-a.X)*t, Y: a.Y + (b.Y-a.Y)*t}
			if on {
				k.piece = append(k.piece, p)
				k.openLine(k.piece)
				k.piece = k.piece[:0]
			} else {
				k.piece = append(k.piece, p)
			}
			on = !on
			i = (i + 1) % len(k.dash)
			left = k.dash[i]
		}
		left -= seg - pos
		if on {
			k.piece = append(k.piece, b)
		}
	}
	if on && len(k.piece) > 0 {
		k.openLine(k.piece)
	}
	k.piece = k.piece[:0]
}

func (k *stroker) openLine(pts []paint.Point) {
	if len(pts) == 1 {
		k.dot(pts[0])
		return
	}
	for i := 1; i < len(pts); i++ {
		k.segment(pts[i-1], pts[i])
		if i+1 < len(pts) {
			k.join(pts[i-1], pts[i], pts[i+1])
		}
	}
	n := len(pts)
	k.capAt(pts[0], pts[1])
	k.capAt(pts[n-1], pts[n-2])
}

func (k *stroker) closedLine(pts []paint.Point) {
	n := len(pts)
	for i := range n {
		a, b, c := pts[i], pts[(i+1)%n], pts[(i+2)%n]
		k.segment(a, b)
		k.join(a, b, c)
	}
}

// unit returns the unit direction from a to b.
func unit(a, b paint.Point) paint.Point {
	l := hypot(b.X-a.X, b.Y-a.Y)
	return paint.Point{X: (b.X - a.X) / l, Y: (b.Y - a.Y) / l}
}

// normal returns d rotated by 90°.
func normal(d paint.Point) paint.Point { return paint.Point{X: -d.Y, Y: d.X} }

func (k *stroker) segment(a, b paint.Point) {
	n := normal(unit(a, b)).Mul(k.hw)
	k.emit(a.Add(n), b.Add(n), b.Sub(n), a.Sub(n))
}

// join fills the outer side of the corner at b.
func (k *stroker) join(a, b, c paint.Point) {
	u, v := unit(a, b), unit(b, c)
	cross := u.X*v.Y - u.Y*v.X
	dot := u.X*v.X + u.Y*v.Y
	if abs32(cross) < 1e-6 && dot > 0 {
		return // straight on
	}
	if k.s.Join == paint.RoundJoin {
		k.circle(b)
		return
	}
	// The outer side is where the offset normal points away from the turn.
	nu, nv := normal(u), normal(v)
	side := float32(1)
	if nu.X*v.X+nu.Y*v.Y > 0 {
		side = -1
	}
	pu, pv := b.Add(nu.Mul(side*k.hw)), b.Add(nv.Mul(side*k.hw))
	c2 := nu.X*nv.X + nu.Y*nv.Y // cosine between the normals
	if k.s.Join == paint.MiterJoin {
		lim := k.s.Miter()
		if 1+c2 >= 2/(lim*lim) {
			m := nu.Add(nv).Mul(side * k.hw / (1 + c2))
			k.emit(b, pu, b.Add(m), pv)
			return
		}
	}
	k.emit(b, pu, pv)
}

// capAt adds the cap at end p of a line whose neighbor point is q.
func (k *stroker) capAt(p, q paint.Point) {
	switch k.s.Cap {
	case paint.RoundCap:
		k.circle(p)
	case paint.SquareCap:
		d := unit(q, p).Mul(k.hw)
		n := normal(d)
		k.emit(p.Add(n), p.Add(n).Add(d), p.Sub(n).Add(d), p.Sub(n))
	}
}

// dot draws a zero-length line: round and square caps still show.
func (k *stroker) dot(p paint.Point) {
	switch k.s.Cap {
	case paint.RoundCap:
		k.circle(p)
	case paint.SquareCap:
		h := k.hw
		k.emit(paint.Point{X: p.X - h, Y: p.Y - h}, paint.Point{X: p.X + h, Y: p.Y - h},
			paint.Point{X: p.X + h, Y: p.Y + h}, paint.Point{X: p.X - h, Y: p.Y + h})
	}
}

func (k *stroker) circle(c paint.Point) {
	rd := k.hw * k.scale
	n := 8
	if rd > tolerance {
		n = max(n, int(math.Ceil(math.Pi/math.Acos(float64(1-tolerance/rd)))))
	}
	n = min(n, 512)
	k.poly = k.poly[:0]
	for i := range n {
		a := 2 * math.Pi * float64(i) / float64(n)
		k.poly = append(k.poly, k.m.Apply(paint.Point{X: c.X + k.hw*float32(math.Cos(a)), Y: c.Y + k.hw*float32(math.Sin(a))}))
	}
	k.r.polygon(k.poly, area(k.poly) >= 0)
}

// emit adds a polygon given in user space.
func (k *stroker) emit(pts ...paint.Point) {
	k.poly = k.poly[:0]
	for _, p := range pts {
		k.poly = append(k.poly, k.m.Apply(p))
	}
	k.r.polygon(k.poly, area(k.poly) >= 0)
}

// area returns twice the signed area of a polygon.
func area(pts []paint.Point) float32 {
	var s float32
	for i := range pts {
		a, b := pts[i], pts[(i+1)%len(pts)]
		s += a.X*b.Y - b.X*a.Y
	}
	return s
}
