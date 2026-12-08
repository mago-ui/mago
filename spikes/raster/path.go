package raster

import (
	"image"
	"math"
	"sync"

	"golang.org/x/image/vector"
)

// Path is a vector outline in device pixels. Holes are drawn in the opposite
// direction (nonzero winding).
type Path struct {
	ops    []pathOp
	bounds Rect
	empty  bool
}

type pathOp struct {
	kind byte // M, L, Q, C, Z
	p    [3][2]float64
}

// NewPath starts an empty path.
func NewPath() *Path { return &Path{empty: true} }

func (p *Path) grow(x, y float64) {
	if p.empty {
		p.bounds, p.empty = Rect{x, y, x, y}, false
		return
	}
	p.bounds = Rect{min(p.bounds.X0, x), min(p.bounds.Y0, y), max(p.bounds.X1, x), max(p.bounds.Y1, y)}
}

// MoveTo starts a subpath.
func (p *Path) MoveTo(x, y float64) *Path {
	p.grow(x, y)
	p.ops = append(p.ops, pathOp{kind: 'M', p: [3][2]float64{{x, y}}})
	return p
}

// LineTo adds a line.
func (p *Path) LineTo(x, y float64) *Path {
	p.grow(x, y)
	p.ops = append(p.ops, pathOp{kind: 'L', p: [3][2]float64{{x, y}}})
	return p
}

// CubeTo adds a cubic Bézier.
func (p *Path) CubeTo(x1, y1, x2, y2, x, y float64) *Path {
	p.grow(x1, y1)
	p.grow(x2, y2)
	p.grow(x, y)
	p.ops = append(p.ops, pathOp{kind: 'C', p: [3][2]float64{{x1, y1}, {x2, y2}, {x, y}}})
	return p
}

// Close closes the subpath.
func (p *Path) Close() *Path {
	p.ops = append(p.ops, pathOp{kind: 'Z'})
	return p
}

// Circle adds a full circle; ccw reverses direction to cut a hole.
func (p *Path) Circle(cx, cy, r float64, ccw bool) *Path {
	return p.Arc(cx, cy, r, 0, 2*math.Pi, ccw, true)
}

// Arc adds an arc as a polyline. With move it starts a new subpath.
func (p *Path) Arc(cx, cy, r, a0, a1 float64, ccw, move bool) *Path {
	if ccw {
		a0, a1 = a1, a0
	}
	n := max(8, int(math.Abs(a1-a0)*r/3)) // ≤ ~3 px chords
	for i := 0; i <= n; i++ {
		a := a0 + (a1-a0)*float64(i)/float64(n)
		x, y := cx+r*math.Cos(a), cy+r*math.Sin(a)
		if i == 0 && move {
			p.MoveTo(x, y)
		} else {
			p.LineTo(x, y)
		}
	}
	return p
}

var rasterizers = sync.Pool{New: func() any { return vector.NewRasterizer(0, 0) }}

// FillPath fills p with col.
func (c *Canvas) FillPath(p *Path, col Color) {
	if p.empty {
		return
	}
	box := p.bounds.Pixels().Inset(-1)
	if box.Intersect(c.Clip).Empty() {
		return
	}
	z := rasterizers.Get().(*vector.Rasterizer)
	defer rasterizers.Put(z)
	z.Reset(box.Dx(), box.Dy())
	ox, oy := float32(box.Min.X), float32(box.Min.Y)
	for _, op := range p.ops {
		pt := func(i int) (float32, float32) { return float32(op.p[i][0]) - ox, float32(op.p[i][1]) - oy }
		switch op.kind {
		case 'M':
			z.MoveTo(pt(0))
		case 'L':
			z.LineTo(pt(0))
		case 'C':
			x1, y1 := pt(0)
			x2, y2 := pt(1)
			x, y := pt(2)
			z.CubeTo(x1, y1, x2, y2, x, y)
		case 'Z':
			z.ClosePath()
		}
	}
	mask := image.NewAlpha(image.Rect(0, 0, box.Dx(), box.Dy()))
	z.Draw(mask, mask.Rect, image.Opaque, image.Point{})
	c.Mask(mask, box.Min.X, box.Min.Y, col)
}
