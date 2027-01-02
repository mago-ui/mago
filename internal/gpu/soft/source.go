package soft

import (
	"math"

	"github.com/mago-ui/mago/paint"
)

// source produces the premultiplied colors a brush paints.
type source struct {
	solid bool
	color uint32

	kind   paint.GradientKind
	image  *paint.Image
	inv    paint.Affine // device to user (gradients) or image pixels
	extend paint.Extend
	filter paint.Filter
	// Linear gradients: t = ax*x + ay*y + c at the pixel center.
	ax, ay, c float64
	center    paint.Point
	radius    float32
	lut       [256]uint32
	// The columns of a scaled image for a row from x0 of n pixels, the
	// same for every row: the left source column and its weight.
	colX0, colN int
	cols        []imageCol
}

type imageCol struct {
	a, b int32
	w    uint32
}

// source prepares w.src for the brush of op.
func (w *worker) source(op *paint.Op) (*source, bool) {
	s := &w.src
	b := op.Brush
	cols := s.cols[:0] // kept for the next image
	*s = source{}
	s.cols, s.colN = cols, -1
	switch {
	case b.Gradient != nil:
		return s, s.gradient(b.Gradient, op.Transform)
	case b.Image != nil:
		return s, s.picture(b, op.Transform)
	}
	s.solid, s.color = true, b.Color.Premul()
	return s, s.color != 0
}

func (s *source) gradient(g *paint.Gradient, m paint.Affine) bool {
	inv, ok := m.Invert()
	if !ok || len(g.Stops) == 0 {
		return false
	}
	s.kind, s.inv, s.extend = g.Kind, inv, g.Extend
	switch g.Kind {
	case paint.LinearGradient:
		dx, dy := float64(g.P1.X-g.P0.X), float64(g.P1.Y-g.P0.Y)
		dd := dx*dx + dy*dy
		if dd == 0 {
			s.solid, s.color = true, g.Stops[len(g.Stops)-1].Color.Premul()
			return true
		}
		// t = ((inv(p) - P0) · d) / |d|²
		s.ax = (float64(inv.A)*dx + float64(inv.B)*dy) / dd
		s.ay = (float64(inv.C)*dx + float64(inv.D)*dy) / dd
		s.c = ((float64(inv.E)-float64(g.P0.X))*dx + (float64(inv.F)-float64(g.P0.Y))*dy) / dd
	case paint.RadialGradient:
		if !(g.Radius > 0) {
			s.solid, s.color = true, g.Stops[len(g.Stops)-1].Color.Premul()
			return true
		}
		s.center, s.radius = g.P0, g.Radius
	}
	buildLUT(g.Stops, &s.lut)
	return true
}

func (s *source) picture(b paint.Brush, m paint.Affine) bool {
	img := b.Image
	r := b.ImageRect
	if r.Empty() {
		return false
	}
	// Image pixels to user space, then to device.
	place := paint.Affine{A: r.W() / float32(img.Width), D: r.H() / float32(img.Height), E: r.X0, F: r.Y0}
	inv, ok := m.Mul(place).Invert()
	if !ok {
		return false
	}
	s.image, s.inv, s.filter = img, inv, b.Filter
	return true
}

// shade writes the colors of pixels [x0, x0+len(out)) of row y.
func (s *source) shade(y, x0 int, out []uint32) {
	py := float64(y) + 0.5
	switch {
	case s.image != nil:
		s.shadeImage(y, x0, out)
	case s.kind == paint.LinearGradient:
		for i := range out {
			px := float64(x0+i) + 0.5
			out[i] = s.lut[s.index(float32(s.ax*px+s.ay*py+s.c))]
		}
	default:
		for i := range out {
			p := s.inv.Apply(paint.Point{X: float32(x0+i) + 0.5, Y: float32(py)})
			t := hypot(p.X-s.center.X, p.Y-s.center.Y) / s.radius
			out[i] = s.lut[s.index(t)]
		}
	}
}

// index applies the extend mode and maps t to a LUT entry.
func (s *source) index(t float32) int {
	switch s.extend {
	case paint.Repeat:
		t -= float32(math.Floor(float64(t)))
	case paint.Reflect:
		t = abs32(t)
		t -= 2 * float32(math.Floor(float64(t/2)))
		if t > 1 {
			t = 2 - t
		}
	}
	if !(t > 0) {
		return 0
	}
	if t >= 1 {
		return 255
	}
	return int(t*255 + 0.5)
}

// buildLUT samples the gradient at 256 offsets, interpolating straight
// colors and premultiplying the result.
func buildLUT(stops []paint.Stop, lut *[256]uint32) {
	j := 0
	for i := range lut {
		t := float32(i) / 255
		for j < len(stops) && stops[j].Offset < t {
			j++
		}
		var c paint.Color
		switch {
		case j == 0:
			c = stops[0].Color
		case j == len(stops):
			c = stops[len(stops)-1].Color
		default:
			a, b := stops[j-1], stops[j]
			f := float32(1)
			if b.Offset > a.Offset {
				f = (t - a.Offset) / (b.Offset - a.Offset)
			}
			c = mix(a.Color, b.Color, f)
		}
		lut[i] = c.Premul()
	}
}

func mix(a, b paint.Color, f float32) paint.Color {
	ch := func(x, y uint8) uint8 { return uint8(float32(x) + (float32(y)-float32(x))*f + 0.5) }
	return paint.RGBA(ch(a.R(), b.R()), ch(a.G(), b.G()), ch(a.B(), b.B()), ch(a.A(), b.A()))
}

func (s *source) shadeImage(y, x0 int, out []uint32) {
	if s.inv.B == 0 && s.inv.C == 0 {
		s.shadeAxis(y, x0, out)
		return
	}
	img := s.image
	w, h := img.Width, img.Height
	py := float32(y) + 0.5
	for i := range out {
		p := s.inv.Apply(paint.Point{X: float32(x0+i) + 0.5, Y: py})
		if s.filter == paint.Nearest {
			x := clampInt(int(math.Floor(float64(p.X))), 0, w-1)
			y := clampInt(int(math.Floor(float64(p.Y))), 0, h-1)
			out[i] = img.Pix[y*w+x]
			continue
		}
		fx, fy := float64(p.X-0.5), float64(p.Y-0.5)
		ix, iy := math.Floor(fx), math.Floor(fy)
		wx, wy := uint32((fx-ix)*256), uint32((fy-iy)*256)
		xa, xb := clampInt(int(ix), 0, w-1), clampInt(int(ix)+1, 0, w-1)
		ya, yb := clampInt(int(iy), 0, h-1), clampInt(int(iy)+1, 0, h-1)
		top := lerp(img.Pix[ya*w+xa], img.Pix[ya*w+xb], wx)
		bot := lerp(img.Pix[yb*w+xa], img.Pix[yb*w+xb], wx)
		out[i] = lerp(top, bot, wy)
	}
}

// lerp mixes premultiplied colors: f/256 of b.
func lerp(a, b, f uint32) uint32 { return scale(a, 256-f) + scale(b, f) }

func clampInt(v, lo, hi int) int { return min(max(v, lo), hi) }

// shadeAxis is shadeImage for an image neither rotated nor skewed, as
// pictures and remote screens are: a row of the image, or two, serve the
// whole row, and the same pixels are copied when it is drawn pixel for
// pixel.
func (s *source) shadeAxis(y, x0 int, out []uint32) {
	img := s.image
	w, h := img.Width, img.Height
	m := s.inv
	// Through Affine.Apply, as the general path: the same rounding, fused
	// multiplications included, picks the same pixels.
	yc := float32(y) + 0.5
	py := m.Apply(paint.Point{X: float32(x0) + 0.5, Y: yc}).Y
	px := func(i int) float32 { return m.Apply(paint.Point{X: float32(x0+i) + 0.5, Y: yc}).X }
	if s.filter == paint.Nearest {
		row := img.Pix[clampInt(int(math.Floor(float64(py))), 0, h-1)*w:][:w]
		if m.A == 1 && m.E == float32(math.Floor(float64(m.E))) && math.Abs(float64(m.E)) < 1<<22 {
			// Pixel for pixel: a copy, clamped at the edges.
			sx := x0 + int(m.E)
			i := 0
			for ; i < len(out) && sx+i < 0; i++ {
				out[i] = row[0]
			}
			if sx+i < w {
				i += copy(out[i:], row[sx+i:])
			}
			for ; i < len(out); i++ {
				out[i] = row[w-1]
			}
			return
		}
		for i := range out {
			out[i] = row[clampInt(int(math.Floor(float64(px(i)))), 0, w-1)]
		}
		return
	}
	fy := float64(py - 0.5)
	iy := math.Floor(fy)
	wy := uint32((fy - iy) * 256)
	ra := img.Pix[clampInt(int(iy), 0, h-1)*w:][:w]
	rb := img.Pix[clampInt(int(iy)+1, 0, h-1)*w:][:w]
	if s.colX0 != x0 || s.colN != len(out) {
		s.colX0, s.colN = x0, len(out)
		s.cols = s.cols[:0]
		for i := range out {
			fx := float64(px(i) - 0.5)
			ix := math.Floor(fx)
			s.cols = append(s.cols, imageCol{int32(clampInt(int(ix), 0, w-1)), int32(clampInt(int(ix)+1, 0, w-1)),
				uint32((fx - ix) * 256)})
		}
	}
	cols := s.cols[:len(out)]
	wy64 := uint64(wy)
	for i, c := range cols {
		f := uint64(c.w)
		top := lerp64(spread(ra[c.a]), spread(ra[c.b]), f)
		bot := lerp64(spread(rb[c.a]), spread(rb[c.b]), f)
		out[i] = pack(lerp64(top, bot, wy64))
	}
}

// spread puts the four channels of a pixel in 16-bit lanes, so that one
// multiplication scales them all.
func spread(p uint32) uint64 {
	q := uint64(p)
	return q&0xff00ff | (q&0xff00ff00)<<24
}

// pack undoes spread.
func pack(q uint64) uint32 { return uint32(q&0xff00ff | q>>24&0xff00ff00) }

// lerp64 mixes spread pixels: f/256 of b, rounding each part down as
// lerp does.
func lerp64(a, b, f uint64) uint64 {
	const m = 0x00ff00ff00ff00ff
	return (a*(256-f))>>8&m + (b*f)>>8&m
}
