package ui

import (
	"github.com/mago-ui/mago/paint"
	"github.com/mago-ui/mago/paint/svg"
)

// ImageFit is how an Image fills its box.
type ImageFit uint8

// Image fits. The zero value is ImageContain.
const (
	// ImageContain shows all of the picture, as large as fits, centered.
	ImageContain ImageFit = iota
	// ImageCover fills the box, cutting what overflows, centered.
	ImageCover
	// ImageFill stretches the picture to the box.
	ImageFill
)

// Image shows a picture: a raster Src (paint.LoadImage reads PNG and
// JPEG) or a Vector drawing (an SVG document), which takes Color as its
// currentColor. Width and Height set its box; without them it takes the
// picture's own size (a raster's pixels in device pixels), keeping its
// proportions when one of them is set. Radius rounds its corners. Label
// describes it for screen readers; without one it is decoration.
type Image struct {
	Src           *paint.Image
	Vector        *svg.Doc
	Width, Height float32
	Fit           ImageFit
	Radius        float32
	Color         paint.Color
	Label         string
}

// NewElement implements Node.
func (Image) NewElement() Element { return &imageElem{} }

type imageElem struct{ n Image }

func (e *imageElem) Update(cx *Ctx, n Node) {
	e.n = n.(Image)
	if e.n.Color == 0 {
		e.n.Color = DefaultTextOf(cx).Color
	}
}

// natural returns the picture's own size in logical pixels.
func (e *imageElem) natural(scale float32) Size {
	switch {
	case e.n.Src != nil:
		return Size{float32(e.n.Src.Width) / scale, float32(e.n.Src.Height) / scale}
	case e.n.Vector != nil:
		return Size{e.n.Vector.Width, e.n.Vector.Height}
	}
	return Size{}
}

func (e *imageElem) Layout(cx *Ctx, c Constraints) Size {
	nat := e.natural(cx.w.scale)
	w, h := e.n.Width, e.n.Height
	switch {
	case w > 0 && h <= 0 && nat.W > 0:
		h = w * nat.H / nat.W
	case h > 0 && w <= 0 && nat.H > 0:
		w = h * nat.W / nat.H
	case w <= 0 && h <= 0:
		w, h = nat.W, nat.H
	}
	return c.Constrain(Size{w, h})
}

// Semantics implements Semanticer.
func (e *imageElem) Semantics(*Ctx) Semantics {
	if e.n.Label == "" {
		return Semantics{Hidden: true}
	}
	return Semantics{Role: RoleImage, Label: e.n.Label}
}

func (e *imageElem) Paint(cx *Ctx, l *paint.List) {
	sz := cx.Size()
	nat := e.natural(1)
	if sz.W <= 0 || sz.H <= 0 || nat.W <= 0 || nat.H <= 0 {
		return
	}
	box := paint.XYWH(0, 0, sz.W, sz.H)
	dst := box
	if e.n.Fit != ImageFill {
		s := min(sz.W/nat.W, sz.H/nat.H)
		if e.n.Fit == ImageCover {
			s = max(sz.W/nat.W, sz.H/nat.H)
		}
		w, h := nat.W*s, nat.H*s
		dst = paint.XYWH((sz.W-w)/2, (sz.H-h)/2, w, h)
	}
	clip := e.n.Radius > 0 || e.n.Fit == ImageCover
	if clip {
		l.PushClipRRect(paint.RoundRect(box, e.n.Radius))
	}
	switch {
	case e.n.Src != nil:
		l.DrawImage(e.n.Src, dst, paint.Bilinear)
	case e.n.Vector != nil:
		// The drawing fills dst; Draw fits the viewBox and keeps its
		// proportions, which ImageFill would not, so stretch it here.
		vb := e.n.Vector.ViewBox
		l.PushTransform(paint.Translate(dst.X0, dst.Y0).Mul(paint.Scale(dst.W()/vb.W(), dst.H()/vb.H())).
			Mul(paint.Translate(-vb.X0, -vb.Y0)))
		e.n.Vector.Draw(l, paint.XYWH(0, 0, vb.W(), vb.H()).Offset(vb.X0, vb.Y0), e.n.Color)
		l.Pop()
	}
	if clip {
		l.Pop()
	}
}
