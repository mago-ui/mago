package paint

import "math"

// Verb is a path segment kind.
type Verb uint8

// Path verbs and the number of points each consumes.
const (
	MoveTo Verb = iota // 1 point
	LineTo             // 1 point
	QuadTo             // 2 points: control, end
	CubeTo             // 3 points: two controls, end
	Close              // 0 points
)

// Points returns how many points v consumes.
func (v Verb) Points() int {
	switch v {
	case MoveTo, LineTo:
		return 1
	case QuadTo:
		return 2
	case CubeTo:
		return 3
	}
	return 0
}

// FillRule decides which areas of a self-intersecting path are inside.
type FillRule uint8

// Fill rules.
const (
	NonZero FillRule = iota
	EvenOdd
)

// Path is a vector outline in user space. Filling closes open subpaths.
// The zero value is an empty path.
type Path struct {
	Verbs  []Verb
	Points []Point
	open   bool // a subpath is started
	start  Point
}

// Reset empties p, keeping its storage.
func (p *Path) Reset() {
	p.Verbs, p.Points, p.open = p.Verbs[:0], p.Points[:0], false
}

// Empty reports whether p has no segments.
func (p *Path) Empty() bool { return len(p.Verbs) == 0 }

// MoveTo starts a subpath at (x, y).
func (p *Path) MoveTo(x, y float32) *Path {
	p.Verbs = append(p.Verbs, MoveTo)
	p.Points = append(p.Points, Point{x, y})
	p.open, p.start = true, Point{x, y}
	return p
}

func (p *Path) ensure() {
	if !p.open {
		p.MoveTo(p.start.X, p.start.Y)
	}
}

// LineTo adds a line to (x, y).
func (p *Path) LineTo(x, y float32) *Path {
	p.ensure()
	p.Verbs = append(p.Verbs, LineTo)
	p.Points = append(p.Points, Point{x, y})
	return p
}

// QuadTo adds a quadratic Bézier curve.
func (p *Path) QuadTo(cx, cy, x, y float32) *Path {
	p.ensure()
	p.Verbs = append(p.Verbs, QuadTo)
	p.Points = append(p.Points, Point{cx, cy}, Point{x, y})
	return p
}

// CubeTo adds a cubic Bézier curve.
func (p *Path) CubeTo(c1x, c1y, c2x, c2y, x, y float32) *Path {
	p.ensure()
	p.Verbs = append(p.Verbs, CubeTo)
	p.Points = append(p.Points, Point{c1x, c1y}, Point{c2x, c2y}, Point{x, y})
	return p
}

// Close closes the current subpath. The next segment starts at its first
// point unless a MoveTo follows.
func (p *Path) Close() *Path {
	if p.open {
		p.Verbs = append(p.Verbs, Close)
		p.open = false
	}
	return p
}

// Rect adds r as a closed clockwise subpath.
func (p *Path) Rect(r Rect) *Path {
	return p.MoveTo(r.X0, r.Y0).LineTo(r.X1, r.Y0).LineTo(r.X1, r.Y1).LineTo(r.X0, r.Y1).Close()
}

// kappa places cubic control points for a quarter circle.
const kappa = 0.5522847498

// RRect adds rr as a closed clockwise subpath.
func (p *Path) RRect(rr RRect) *Path {
	rr = rr.Normalized()
	r, b := rr.Radii, rr.Rect
	k := float32(1 - kappa)
	p.MoveTo(b.X0+r.TL, b.Y0)
	p.LineTo(b.X1-r.TR, b.Y0)
	if r.TR > 0 {
		p.CubeTo(b.X1-r.TR*k, b.Y0, b.X1, b.Y0+r.TR*k, b.X1, b.Y0+r.TR)
	}
	p.LineTo(b.X1, b.Y1-r.BR)
	if r.BR > 0 {
		p.CubeTo(b.X1, b.Y1-r.BR*k, b.X1-r.BR*k, b.Y1, b.X1-r.BR, b.Y1)
	}
	p.LineTo(b.X0+r.BL, b.Y1)
	if r.BL > 0 {
		p.CubeTo(b.X0+r.BL*k, b.Y1, b.X0, b.Y1-r.BL*k, b.X0, b.Y1-r.BL)
	}
	p.LineTo(b.X0, b.Y0+r.TL)
	if r.TL > 0 {
		p.CubeTo(b.X0, b.Y0+r.TL*k, b.X0+r.TL*k, b.Y0, b.X0+r.TL, b.Y0)
	}
	return p.Close()
}

// Ellipse adds the ellipse inscribed in r as a closed clockwise subpath.
func (p *Path) Ellipse(r Rect) *Path {
	rx, ry := r.W()/2, r.H()/2
	cx, cy := r.X0+rx, r.Y0+ry
	kx, ky := rx*kappa, ry*kappa
	return p.MoveTo(cx, r.Y0).
		CubeTo(cx+kx, r.Y0, r.X1, cy-ky, r.X1, cy).
		CubeTo(r.X1, cy+ky, cx+kx, r.Y1, cx, r.Y1).
		CubeTo(cx-kx, r.Y1, r.X0, cy+ky, r.X0, cy).
		CubeTo(r.X0, cy-ky, cx-kx, r.Y0, cx, r.Y0).
		Close()
}

// Circle adds a circle as a closed clockwise subpath.
func (p *Path) Circle(cx, cy, r float32) *Path {
	return p.Arc(cx, cy, r, 0, 2*math.Pi).Close()
}

// Arc adds a circular arc around (cx, cy) from angle start sweeping by
// sweep radians (clockwise for positive sweep, y pointing down). It
// continues the current subpath with a line to the arc's start, or starts
// a subpath if there is none.
func (p *Path) Arc(cx, cy, r, start, sweep float32) *Path {
	sx, sy := cx+r*cos(start), cy+r*sin(start)
	if p.open {
		p.LineTo(sx, sy)
	} else {
		p.MoveTo(sx, sy)
	}
	n := int(math.Ceil(math.Abs(float64(sweep))/(math.Pi/2) - 1e-4)) // float32(2π) > 2π
	if n == 0 {
		return p
	}
	step := sweep / float32(n)
	h := float32(4.0/3.0) * tan(step/4)
	a := start
	for range n {
		b := a + step
		ca, sa, cb, sb := cos(a), sin(a), cos(b), sin(b)
		p.CubeTo(cx+r*(ca-h*sa), cy+r*(sa+h*ca), cx+r*(cb+h*sb), cy+r*(sb-h*cb), cx+r*cb, cy+r*sb)
		a = b
	}
	return p
}

func cos(v float32) float32 { return float32(math.Cos(float64(v))) }
func sin(v float32) float32 { return float32(math.Sin(float64(v))) }
func tan(v float32) float32 { return float32(math.Tan(float64(v))) }

// Bounds returns the bounding box of the path's points, control points
// included.
func (p *Path) Bounds() Rect {
	if len(p.Points) == 0 {
		return Rect{}
	}
	q := p.Points[0]
	r := Rect{q.X, q.Y, q.X, q.Y}
	for _, q := range p.Points[1:] {
		r = Rect{min(r.X0, q.X), min(r.Y0, q.Y), max(r.X1, q.X), max(r.Y1, q.Y)}
	}
	return r
}
