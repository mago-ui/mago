package paint

import (
	"image"
	"image/color"
	"image/draw"
)

// Brush says what fills a shape: a solid color, a gradient or an image.
// Exactly one of Gradient and Image may be set; with neither, Color is used.
type Brush struct {
	Color    Color
	Gradient *Gradient
	Image    *Image
	// ImageRect is where the whole image is placed in user space.
	ImageRect Rect
	// Filter samples the image; the default is bilinear.
	Filter Filter
}

// Solid returns a solid color brush.
func Solid(c Color) Brush { return Brush{Color: c} }

// Linear returns a linear gradient running from p0 to p1.
func Linear(p0, p1 Point, extend Extend, stops ...Stop) Brush {
	return Brush{Gradient: &Gradient{Kind: LinearGradient, P0: p0, P1: p1, Extend: extend, Stops: stops}}
}

// Radial returns a radial gradient: offset 0 at center, 1 at radius.
func Radial(center Point, radius float32, extend Extend, stops ...Stop) Brush {
	return Brush{Gradient: &Gradient{Kind: RadialGradient, P0: center, Radius: radius, Extend: extend, Stops: stops}}
}

// ImageBrush returns a brush that stretches img over dst.
func ImageBrush(img *Image, dst Rect, f Filter) Brush {
	return Brush{Image: img, ImageRect: dst, Filter: f}
}

// GradientKind is the gradient geometry.
type GradientKind uint8

// Gradient kinds.
const (
	LinearGradient GradientKind = iota
	RadialGradient
)

// Extend says how a gradient continues outside offsets [0, 1].
type Extend uint8

// Extend modes.
const (
	Pad     Extend = iota // repeat the end colors
	Repeat                // tile
	Reflect               // tile, mirroring every other copy
)

// Gradient is a linear gradient from P0 to P1 or a radial gradient around
// P0 with the given Radius. Colors between stops are interpolated in sRGB
// with straight alpha, as CSS does.
type Gradient struct {
	Kind   GradientKind
	P0, P1 Point
	Radius float32
	Stops  []Stop // in increasing Offset order
	Extend Extend
}

// Stop is a gradient color at an offset in [0, 1].
type Stop struct {
	Offset float32
	Color  Color
}

// Filter selects image sampling.
type Filter uint8

// Image filters.
const (
	Bilinear Filter = iota
	Nearest
)

// Image is an immutable bitmap prepared for drawing: premultiplied
// 0xAARRGGBB pixels, row by row.
type Image struct {
	Pix    []uint32
	Width  int
	Height int
}

// NewImage converts img. Backends may cache uploads by pointer, so an
// Image must not be changed after it is drawn.
func NewImage(img image.Image) *Image {
	b := img.Bounds()
	rgba, ok := img.(*image.RGBA)
	if !ok || rgba.Rect.Min != (image.Point{}) {
		rgba = image.NewRGBA(image.Rect(0, 0, b.Dx(), b.Dy()))
		draw.Draw(rgba, rgba.Rect, img, b.Min, draw.Src)
	}
	out := &Image{Pix: make([]uint32, b.Dx()*b.Dy()), Width: b.Dx(), Height: b.Dy()}
	for y := range out.Height {
		row := rgba.Pix[y*rgba.Stride:]
		for x := range out.Width {
			p := row[x*4:]
			out.Pix[y*out.Width+x] = uint32(p[3])<<24 | uint32(p[0])<<16 | uint32(p[1])<<8 | uint32(p[2])
		}
	}
	return out
}

// At returns the pixel at (x, y) as a premultiplied color.
func (m *Image) At(x, y int) color.RGBA {
	p := m.Pix[y*m.Width+x]
	return color.RGBA{uint8(p >> 16), uint8(p >> 8), uint8(p), uint8(p >> 24)}
}
