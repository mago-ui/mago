package m3

import (
	"github.com/mago-ui/mago/paint"
	"github.com/mago-ui/mago/theme"
	"github.com/mago-ui/mago/ui"
)

// dense returns a height at the theme's density: 4 dp less a step of
// M3's density scale.
func dense(t *theme.Theme, h float32) float32 { return h + 4*float32(min(max(t.Density, -3), 0)) }

// target returns the least side of a control's touch target: 48 dp, less
// 4 a step of density.
func target(t *theme.Theme) float32 { return dense(t, 48) }

// withTarget centers a control in a box at least as tall (and, if wide,
// as wide) as the touch target, so that a press near it still lands on
// it: the box is what takes the pointer. Across, the control keeps the
// constraints it is given, so that a button stretched to a width stays
// stretched.
func withTarget(t *theme.Theme, wide bool, child ui.Node) ui.Node {
	return targetBox{min: target(t), wide: wide, child: child}
}

type targetBox struct {
	min   float32
	wide  bool
	child ui.Node
}

func (targetBox) NewElement() ui.Element { return &targetBoxElem{} }

type targetBoxElem struct {
	ui.PassThrough
	n targetBox
}

func (e *targetBoxElem) Update(cx *ui.Ctx, n ui.Node) {
	e.n = n.(targetBox)
	cx.SetChildren(e.n.child)
}

func (e *targetBoxElem) Layout(cx *ui.Ctx, c ui.Constraints) ui.Size {
	cc := c
	cc.Min.H = 0
	if e.n.wide {
		cc.Min.W = 0
	}
	k := cx.Child(0)
	s := k.Layout(cc)
	out := ui.Size{W: s.W, H: max(s.H, e.n.min)}
	if e.n.wide {
		out.W = max(s.W, e.n.min)
	}
	out = c.Constrain(out)
	k.Place(paint.Pt((out.W-s.W)/2, (out.H-s.H)/2))
	return out
}
