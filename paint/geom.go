package paint

import (
	"image"
	"math"
)

// Point is a position in user space.
type Point struct{ X, Y float32 }

// Pt returns a Point.
func Pt(x, y float32) Point { return Point{x, y} }

// Add returns p + q.
func (p Point) Add(q Point) Point { return Point{p.X + q.X, p.Y + q.Y} }

// Sub returns p - q.
func (p Point) Sub(q Point) Point { return Point{p.X - q.X, p.Y - q.Y} }

// Mul returns p scaled by k.
func (p Point) Mul(k float32) Point { return Point{p.X * k, p.Y * k} }

// Rect is an axis-aligned rectangle; X1 and Y1 are exclusive.
type Rect struct{ X0, Y0, X1, Y1 float32 }

// XYWH returns a Rect from its origin and size.
func XYWH(x, y, w, h float32) Rect { return Rect{x, y, x + w, y + h} }

// RectOf converts an integer rectangle.
func RectOf(r image.Rectangle) Rect {
	return Rect{float32(r.Min.X), float32(r.Min.Y), float32(r.Max.X), float32(r.Max.Y)}
}

// W returns the width.
func (r Rect) W() float32 { return r.X1 - r.X0 }

// H returns the height.
func (r Rect) H() float32 { return r.Y1 - r.Y0 }

// Empty reports whether r contains no area.
func (r Rect) Empty() bool { return !(r.X0 < r.X1 && r.Y0 < r.Y1) }

// Inset shrinks r by d on every side; negative d grows it.
func (r Rect) Inset(d float32) Rect { return Rect{r.X0 + d, r.Y0 + d, r.X1 - d, r.Y1 - d} }

// Offset moves r by (dx, dy).
func (r Rect) Offset(dx, dy float32) Rect { return Rect{r.X0 + dx, r.Y0 + dy, r.X1 + dx, r.Y1 + dy} }

// Union returns the smallest rectangle containing r and s. Empty
// rectangles are ignored.
func (r Rect) Union(s Rect) Rect {
	switch {
	case r.Empty():
		return s
	case s.Empty():
		return r
	}
	return Rect{min(r.X0, s.X0), min(r.Y0, s.Y0), max(r.X1, s.X1), max(r.Y1, s.Y1)}
}

// Intersect returns the overlap of r and s.
func (r Rect) Intersect(s Rect) Rect {
	return Rect{max(r.X0, s.X0), max(r.Y0, s.Y0), min(r.X1, s.X1), min(r.Y1, s.Y1)}
}

// Pixels returns the smallest integer rectangle covering r.
func (r Rect) Pixels() image.Rectangle {
	if r.Empty() {
		return image.Rectangle{}
	}
	return image.Rect(floor(r.X0), floor(r.Y0), ceil(r.X1), ceil(r.Y1))
}

func floor(v float32) int { return int(math.Floor(float64(v))) }
func ceil(v float32) int  { return int(math.Ceil(float64(v))) }

// Radii are corner radii of a rounded rectangle, clockwise from top left.
type Radii struct{ TL, TR, BR, BL float32 }

// Uniform returns the same radius for all four corners.
func Uniform(r float32) Radii { return Radii{r, r, r, r} }

// IsZero reports whether all corners are square.
func (r Radii) IsZero() bool { return r.TL <= 0 && r.TR <= 0 && r.BR <= 0 && r.BL <= 0 }

// RRect is a rectangle with elliptical corners of equal axes, the Material
// 3 shape. Corners that do not fit are scaled down together, as in CSS.
type RRect struct {
	Rect  Rect
	Radii Radii
}

// RoundRect returns r with every corner rounded by radius.
func RoundRect(r Rect, radius float32) RRect { return RRect{r, Uniform(radius)} }

// Normalized returns rr with negative radii set to zero and radii scaled
// down so that adjacent corners do not overlap.
func (rr RRect) Normalized() RRect {
	r := rr.Radii
	r.TL, r.TR, r.BR, r.BL = max(r.TL, 0), max(r.TR, 0), max(r.BR, 0), max(r.BL, 0)
	w, h := max(rr.Rect.W(), 0), max(rr.Rect.H(), 0)
	f := float32(1)
	for _, s := range [...][2]float32{{r.TL + r.TR, w}, {r.BL + r.BR, w}, {r.TL + r.BL, h}, {r.TR + r.BR, h}} {
		if s[0] > s[1] {
			f = min(f, s[1]/s[0])
		}
	}
	if f < 1 {
		r.TL, r.TR, r.BR, r.BL = r.TL*f, r.TR*f, r.BR*f, r.BL*f
	}
	return RRect{rr.Rect, r}
}

// Affine is a 2D affine transform mapping (x, y) to
// (A*x + C*y + E, B*x + D*y + F).
type Affine struct{ A, B, C, D, E, F float32 }

// Identity is the transform that changes nothing.
var Identity = Affine{A: 1, D: 1}

// Translate returns a translation.
func Translate(dx, dy float32) Affine { return Affine{1, 0, 0, 1, dx, dy} }

// Scale returns a scale about the origin.
func Scale(sx, sy float32) Affine { return Affine{sx, 0, 0, sy, 0, 0} }

// Rotate returns a clockwise rotation (y points down) by rad radians about
// the origin.
func Rotate(rad float32) Affine {
	s, c := math.Sincos(float64(rad))
	return Affine{float32(c), float32(s), float32(-s), float32(c), 0, 0}
}

// Mul returns the transform that applies b first, then a.
func (a Affine) Mul(b Affine) Affine {
	return Affine{
		A: a.A*b.A + a.C*b.B,
		B: a.B*b.A + a.D*b.B,
		C: a.A*b.C + a.C*b.D,
		D: a.B*b.C + a.D*b.D,
		E: a.A*b.E + a.C*b.F + a.E,
		F: a.B*b.E + a.D*b.F + a.F,
	}
}

// Apply transforms p.
func (a Affine) Apply(p Point) Point {
	return Point{a.A*p.X + a.C*p.Y + a.E, a.B*p.X + a.D*p.Y + a.F}
}

// Invert returns the inverse transform; ok is false when a is singular.
func (a Affine) Invert() (inv Affine, ok bool) {
	det := float64(a.A)*float64(a.D) - float64(a.B)*float64(a.C)
	if det == 0 || math.IsNaN(det) || math.IsInf(det, 0) {
		return Affine{}, false
	}
	id := 1 / det
	A, B, C, D := float64(a.D)*id, -float64(a.B)*id, -float64(a.C)*id, float64(a.A)*id
	E := -(A*float64(a.E) + C*float64(a.F))
	F := -(B*float64(a.E) + D*float64(a.F))
	return Affine{float32(A), float32(B), float32(C), float32(D), float32(E), float32(F)}, true
}

// AxisAligned reports whether a maps axis-aligned rectangles to
// axis-aligned rectangles without mirroring or swapping axes.
func (a Affine) AxisAligned() bool { return a.B == 0 && a.C == 0 && a.A > 0 && a.D > 0 }

// MaxScale returns an upper bound of how much a stretches any length.
func (a Affine) MaxScale() float32 {
	return max(abs(a.A)+abs(a.C), abs(a.B)+abs(a.D))
}

// TransformRect returns the bounding box of r after a.
func (a Affine) TransformRect(r Rect) Rect {
	p := [4]Point{a.Apply(Point{r.X0, r.Y0}), a.Apply(Point{r.X1, r.Y0}), a.Apply(Point{r.X1, r.Y1}), a.Apply(Point{r.X0, r.Y1})}
	out := Rect{p[0].X, p[0].Y, p[0].X, p[0].Y}
	for _, q := range p[1:] {
		out = Rect{min(out.X0, q.X), min(out.Y0, q.Y), max(out.X1, q.X), max(out.Y1, q.Y)}
	}
	return out
}

func abs(v float32) float32 {
	if v < 0 {
		return -v
	}
	return v
}
