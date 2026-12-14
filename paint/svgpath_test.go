package paint

import (
	"math"
	"testing"
)

func TestSVGPath(t *testing.T) {
	for _, c := range []struct {
		d     string
		verbs []Verb
		last  Point
	}{
		{"M1 2L3 4", []Verb{MoveTo, LineTo}, Point{3, 4}},
		{"m1,2 l3,4 h5 v-6 z", []Verb{MoveTo, LineTo, LineTo, LineTo, Close}, Point{9, 0}},
		{"M0 0 10 0 10 10Z", []Verb{MoveTo, LineTo, LineTo, Close}, Point{10, 10}}, // implicit line-tos
		{"M.5.5-1-1", []Verb{MoveTo, LineTo}, Point{-1, -1}},                       // packed numbers
		{"M0 0C1 1 2 2 3 3S5 5 6 6", []Verb{MoveTo, CubeTo, CubeTo}, Point{6, 6}},
		{"M0 0Q1 1 2 0T4 0", []Verb{MoveTo, QuadTo, QuadTo}, Point{4, 0}},
		{"M1e1 2E-1", []Verb{MoveTo}, Point{10, 0.2}},
	} {
		p, err := ParseSVGPath(c.d)
		if err != nil {
			t.Errorf("%q: %v", c.d, err)
			continue
		}
		if len(p.Verbs) != len(c.verbs) {
			t.Errorf("%q: verbs %v, want %v", c.d, p.Verbs, c.verbs)
			continue
		}
		for i := range c.verbs {
			if p.Verbs[i] != c.verbs[i] {
				t.Errorf("%q: verbs %v, want %v", c.d, p.Verbs, c.verbs)
				break
			}
		}
		if last := p.Points[len(p.Points)-1]; math.Abs(float64(last.X-c.last.X)) > 1e-5 || math.Abs(float64(last.Y-c.last.Y)) > 1e-5 {
			t.Errorf("%q: ends at %v, want %v", c.d, last, c.last)
		}
	}
	// The smooth curve reflects the previous control point.
	p, _ := ParseSVGPath("M0 0C1 1 2 2 3 3S5 5 6 6")
	if c1 := p.Points[4]; c1 != (Point{4, 4}) {
		t.Errorf("reflected control point %v", c1)
	}
	for _, bad := range []string{"L1 2", "M1", "M1 2Zx", "M0 0A1 1 0 2 0 1 1", "M0 0Z5"} {
		if _, err := ParseSVGPath(bad); err == nil {
			t.Errorf("%q parsed", bad)
		}
	}
}

func TestSVGArc(t *testing.T) {
	// A circle of radius 5 around (5, 0) as two half arcs, flags packed.
	p, err := ParseSVGPath("M0 0A5 5 0 1010 0A5 5 0 1 0 0 0Z")
	if err != nil {
		t.Fatal(err)
	}
	// Every curve point (ends and the curve at t=1/2) is on the circle.
	at := func(p0, c1, c2, p1 Point, u float32) Point {
		v := 1 - u
		return Point{
			v*v*v*p0.X + 3*v*v*u*c1.X + 3*v*u*u*c2.X + u*u*u*p1.X,
			v*v*v*p0.Y + 3*v*v*u*c1.Y + 3*v*u*u*c2.Y + u*u*u*p1.Y,
		}
	}
	pts := p.Points
	cur := pts[0]
	i := 1
	curves := 0
	for _, v := range p.Verbs[1:] {
		if v != CubeTo {
			continue
		}
		c1, c2, end := pts[i], pts[i+1], pts[i+2]
		i += 3
		for _, u := range []float32{0.5, 1} {
			q := at(cur, c1, c2, end, u)
			if d := math.Hypot(float64(q.X-5), float64(q.Y)); math.Abs(d-5) > 0.01 {
				t.Errorf("point %v is %.4f from the center", q, d)
			}
		}
		cur = end
		curves++
	}
	if curves != 4 {
		t.Errorf("%d curves for a circle", curves)
	}
	if b := p.Bounds(); b.Y1 < 4.9 && b.Y0 > -4.9 {
		t.Errorf("bounds %v", b)
	}
}
