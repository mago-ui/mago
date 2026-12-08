// Package raster is spike 1.3: a software renderer in pure Go.
//
// Pixels are premultiplied 0xAARRGGBB uint32, which on little-endian CPUs is
// the BGRA byte order that Wayland shm (XRGB8888), X11 ZPixmap, Win32 DIBs and
// CoreGraphics (32-bit little, premultiplied first) take without conversion.
//
// Rounded rectangles and shadows use analytic signed distance coverage, so
// they need no path rasterization; only interior spans are filled in bulk and
// only the corner and edge pixels compute a distance. Paths (icons, arcs) go
// through golang.org/x/image/vector. Everything respects a clip rectangle, so
// a frame can be redrawn only where it changed.
package raster

import (
	"image"
	"math"
	"unsafe"
)

// Color is premultiplied 0xAARRGGBB.
type Color uint32

// Hex returns an opaque color from 0xRRGGBB.
func Hex(rgb uint32) Color { return Color(0xFF000000 | rgb) }

// Alpha scales the color's opacity by a in [0, 1].
func (c Color) Alpha(a float64) Color { return Color(scale(uint32(c), cov256(a))) }

// Rect is a rectangle in device pixels.
type Rect struct{ X0, Y0, X1, Y1 float64 }

// R makes a Rect from origin and size.
func R(x, y, w, h float64) Rect { return Rect{x, y, x + w, y + h} }

// Inset shrinks r by d on every side (grows when d < 0).
func (r Rect) Inset(d float64) Rect { return Rect{r.X0 + d, r.Y0 + d, r.X1 - d, r.Y1 - d} }

// Offset moves r.
func (r Rect) Offset(dx, dy float64) Rect { return Rect{r.X0 + dx, r.Y0 + dy, r.X1 + dx, r.Y1 + dy} }

// Pixels returns the smallest pixel rectangle covering r.
func (r Rect) Pixels() image.Rectangle {
	return image.Rect(int(math.Floor(r.X0)), int(math.Floor(r.Y0)), int(math.Ceil(r.X1)), int(math.Ceil(r.Y1)))
}

// Canvas is a pixel buffer with a clip rectangle. Copies share pixels, so
// goroutines can draw disjoint clips of one frame in parallel.
type Canvas struct {
	Pix    []uint32
	W, H   int
	Stride int // in pixels
	Clip   image.Rectangle
}

// NewCanvas allocates a w×h canvas.
func NewCanvas(w, h int) *Canvas {
	return &Canvas{Pix: make([]uint32, w*h), W: w, H: h, Stride: w, Clip: image.Rect(0, 0, w, h)}
}

// Bytes views the pixels as BGRA bytes.
func (c *Canvas) Bytes() []byte {
	if len(c.Pix) == 0 {
		return nil
	}
	return unsafe.Slice((*byte)(unsafe.Pointer(&c.Pix[0])), len(c.Pix)*4)
}

// WithClip returns a copy of c clipped further to r.
func (c *Canvas) WithClip(r image.Rectangle) *Canvas {
	cc := *c
	cc.Clip = c.Clip.Intersect(r)
	return &cc
}

// cov256 maps coverage in [0, 1] to 0..256.
func cov256(a float64) uint32 {
	switch {
	case a <= 0:
		return 0
	case a >= 1:
		return 256
	}
	return uint32(a*256 + 0.5)
}

// scale multiplies all four premultiplied channels by k/256.
func scale(s, k uint32) uint32 {
	if k >= 256 {
		return s
	}
	return (((s & 0x00ff00ff) * k >> 8) & 0x00ff00ff) | ((((s >> 8) & 0x00ff00ff) * k) & 0xff00ff00)
}

// over composites premultiplied s over d.
func over(d, s uint32) uint32 {
	ia := 255 - s>>24
	if ia == 0 {
		return s
	}
	ia += ia >> 7
	return s + scale(d, ia)
}

// span blends color s with coverage k over pixels [x0, x1) of row y.
// Bounds must already be clipped.
func (c *Canvas) span(y, x0, x1 int, s uint32, k uint32) {
	if x0 >= x1 || k == 0 {
		return
	}
	row := c.Pix[y*c.Stride+x0 : y*c.Stride+x1]
	s = scale(s, k)
	if s>>24 == 255 {
		row[0] = s
		for n := 1; n < len(row); n *= 2 {
			copy(row[n:], row[:n])
		}
		return
	}
	ia := 255 - s>>24
	ia += ia >> 7
	for i, d := range row {
		row[i] = s + scale(d, ia)
	}
}

// FillRect fills whole pixels.
func (c *Canvas) FillRect(r image.Rectangle, col Color) {
	r = r.Intersect(c.Clip)
	for y := r.Min.Y; y < r.Max.Y; y++ {
		c.span(y, r.Min.X, r.Max.X, uint32(col), 256)
	}
}

// rrect describes a rounded rectangle for distance queries.
type rrect struct{ cx, cy, hx, hy, r float64 }

func newRRect(b Rect, radius float64) rrect {
	hx, hy := (b.X1-b.X0)/2, (b.Y1-b.Y0)/2
	return rrect{b.X0 + hx, b.Y0 + hy, hx, hy, max(0, min(radius, hx, hy))}
}

// dist is the signed distance from (px, py) to the shape's edge (< 0 inside).
func (q rrect) dist(px, py float64) float64 {
	dx := math.Abs(px-q.cx) - (q.hx - q.r)
	dy := math.Abs(py-q.cy) - (q.hy - q.r)
	ox, oy := max(dx, 0), max(dy, 0)
	return math.Sqrt(ox*ox+oy*oy) + min(max(dx, dy), 0) - q.r
}

// coverage maps a distance to coverage: a 1-px antialiased edge when soft is
// 0, otherwise a smooth falloff over [-soft, soft] (a cheap blur).
func coverage(d, soft float64) float64 {
	if soft <= 0 {
		return 0.5 - d
	}
	t := (d + soft) / (2 * soft)
	switch {
	case t <= 0:
		return 1
	case t >= 1:
		return 0
	}
	return 1 - t*t*(3-2*t)
}

// sdfFill draws a rounded rectangle with edge softness soft. Pixels inside
// skip are not touched in the interior span: callers use it when an opaque
// shape will cover them anyway (a card over its own shadow).
func (c *Canvas) sdfFill(b Rect, radius, soft float64, col Color, skip image.Rectangle) {
	q := newRRect(b, radius)
	m := soft + 1 // distance band where coverage is partial
	area := b.Inset(-m).Pixels().Intersect(c.Clip)
	if area.Empty() {
		return
	}
	// Columns whose distance depends on y only: |x - cx| <= hx - r - m.
	inner := q.hx - q.r - m
	ix0, ix1 := area.Max.X, area.Max.X
	if inner > 0 {
		ix0 = max(area.Min.X, int(math.Ceil(q.cx-inner-0.5)))
		ix1 = min(area.Max.X, int(math.Floor(q.cx+inner-0.5))+1)
		if ix0 >= ix1 {
			ix0, ix1 = area.Max.X, area.Max.X
		}
	}
	// Rows with |y - cy| <= hy - r - m are "middle" rows: there the distance
	// of every column depends on x only (and saturates in the interior), so
	// the edge coverage is computed once and reused.
	midY := q.hy - q.r - m
	var midCov []uint32
	s := uint32(col)
	edgeCov := func(x int, py float64) uint32 { return cov256(coverage(q.dist(float64(x)+0.5, py), soft)) }
	blend := func(y, x int, k uint32) {
		if k > 0 {
			i := y*c.Stride + x
			c.Pix[i] = over(c.Pix[i], scale(s, k))
		}
	}
	for y := area.Min.Y; y < area.Max.Y; y++ {
		py := float64(y) + 0.5
		dy := math.Abs(py-q.cy) - (q.hy - q.r)
		if dy-q.r >= m { // row entirely outside
			continue
		}
		if math.Abs(py-q.cy) <= midY {
			if midCov == nil {
				midCov = make([]uint32, 0, (ix0-area.Min.X)+(area.Max.X-ix1))
				for x := area.Min.X; x < ix0; x++ {
					midCov = append(midCov, edgeCov(x, py))
				}
				for x := ix1; x < area.Max.X; x++ {
					midCov = append(midCov, edgeCov(x, py))
				}
			}
			j := 0
			for x := area.Min.X; x < ix0; x++ {
				blend(y, x, midCov[j])
				j++
			}
			c.spanSkip(y, ix0, ix1, s, 256, skip)
			for x := ix1; x < area.Max.X; x++ {
				blend(y, x, midCov[j])
				j++
			}
			continue
		}
		for x := area.Min.X; x < ix0; x++ {
			blend(y, x, edgeCov(x, py))
		}
		c.spanSkip(y, ix0, ix1, s, cov256(coverage(dy-q.r, soft)), skip)
		for x := ix1; x < area.Max.X; x++ {
			blend(y, x, edgeCov(x, py))
		}
	}
}

// spanSkip is span with the part inside skip left out.
func (c *Canvas) spanSkip(y, x0, x1 int, s, k uint32, skip image.Rectangle) {
	if y < skip.Min.Y || y >= skip.Max.Y || skip.Min.X >= x1 || skip.Max.X <= x0 {
		c.span(y, x0, x1, s, k)
		return
	}
	c.span(y, x0, max(x0, skip.Min.X), s, k)
	c.span(y, min(x1, skip.Max.X), x1, s, k)
}

// RoundRect fills an antialiased rounded rectangle.
func (c *Canvas) RoundRect(b Rect, radius float64, col Color) {
	c.sdfFill(b, radius, 0, col, image.Rectangle{})
}

// Shadow draws a soft shadow of a rounded rectangle; blur is the falloff
// width in pixels on each side of the edge.
func (c *Canvas) Shadow(b Rect, radius, blur float64, col Color) {
	c.sdfFill(b, radius+blur/2, blur, col, image.Rectangle{})
}

// ShadowUnder is Shadow for a shape that the caller then covers with the
// opaque rounded rectangle cover: the shadow's interior hidden under cover is
// skipped instead of blended.
func (c *Canvas) ShadowUnder(b Rect, radius, blur float64, col Color, cover Rect, coverRadius float64) {
	hidden := image.Rect(int(math.Ceil(cover.X0)), int(math.Ceil(cover.Y0+coverRadius)),
		int(math.Floor(cover.X1)), int(math.Floor(cover.Y1-coverRadius)))
	c.sdfFill(b, radius+blur/2, blur, col, hidden)
}

// Ripple fills a circle clipped to a rounded rectangle: the M3 press ripple.
func (c *Canvas) Ripple(b Rect, radius, cx, cy, rad float64, col Color) {
	q := newRRect(b, radius)
	circle := Rect{cx - rad, cy - rad, cx + rad, cy + rad}
	area := Rect{max(b.X0, circle.X0), max(b.Y0, circle.Y0), min(b.X1, circle.X1), min(b.Y1, circle.Y1)}.
		Pixels().Intersect(c.Clip)
	s := uint32(col)
	for y := area.Min.Y; y < area.Max.Y; y++ {
		py := float64(y) + 0.5
		for x := area.Min.X; x < area.Max.X; x++ {
			px := float64(x) + 0.5
			kc := coverage(math.Hypot(px-cx, py-cy)-rad, 0)
			if kc <= 0 {
				continue
			}
			k := cov256(min(kc, 1) * min(1, coverage(q.dist(px, py), 0)))
			if k > 0 {
				i := y*c.Stride + x
				c.Pix[i] = over(c.Pix[i], scale(s, k))
			}
		}
	}
}

// Mask blends col through an 8-bit coverage mask placed at (x, y).
func (c *Canvas) Mask(m *image.Alpha, x, y int, col Color) {
	dst := m.Rect.Sub(m.Rect.Min).Add(image.Pt(x, y))
	r := dst.Intersect(c.Clip)
	s := uint32(col)
	for py := r.Min.Y; py < r.Max.Y; py++ {
		src := m.Pix[(py-y)*m.Stride:]
		row := c.Pix[py*c.Stride:]
		for px := r.Min.X; px < r.Max.X; px++ {
			a := uint32(src[px-x])
			if a == 0 {
				continue
			}
			row[px] = over(row[px], scale(s, a+a>>7))
		}
	}
}

// CanvasOver wraps an existing BGRA buffer (for example, a Wayland shm
// buffer) so frames are drawn in place without a copy. stride is in bytes.
func CanvasOver(b []byte, w, h, stride int) *Canvas {
	pix := unsafe.Slice((*uint32)(unsafe.Pointer(&b[0])), len(b)/4)
	return &Canvas{Pix: pix, W: w, H: h, Stride: stride / 4, Clip: image.Rect(0, 0, w, h)}
}
