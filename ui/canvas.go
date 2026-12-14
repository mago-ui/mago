package ui

import (
	"time"

	"github.com/mago-ui/mago/paint"
)

// Canvas paints with a function: for drawings, charts and custom
// decorations. It takes Width and Height, or the least size allowed where
// they are zero. With Animate it asks for a frame after every frame.
type Canvas struct {
	Width, Height float32
	Animate       bool
	// Paint draws in the canvas's coordinates at time now.
	Paint func(l *paint.List, size Size, now time.Duration)
}

// NewElement implements Node.
func (Canvas) NewElement() Element { return &canvasElem{} }

type canvasElem struct{ n Canvas }

func (c *canvasElem) Update(cx *Ctx, n Node) {
	nc := n.(Canvas)
	if nc.Width != c.n.Width || nc.Height != c.n.Height {
		cx.Relayout()
	}
	c.n = nc
}

func (*canvasElem) preciseLayout() {}

func (c *canvasElem) Layout(_ *Ctx, cs Constraints) Size {
	return cs.Constrain(Size{c.n.Width, c.n.Height})
}

func (c *canvasElem) Paint(cx *Ctx, l *paint.List) {
	if c.n.Paint != nil {
		c.n.Paint(l, cx.size, cx.Now())
	}
	if c.n.Animate {
		cx.Redraw()
	}
}
