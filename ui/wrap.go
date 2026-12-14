package ui

import "github.com/mago-ui/mago/paint"

// Wrap lays children out in a row that breaks onto new lines when the
// width runs out: chips, tags, buttons. Gap is the space between
// children on a line and LineGap between lines. Children on a line are
// centered across it. Lines start at the left, or at the right in a
// right-to-left locale.
type Wrap struct {
	Gap, LineGap float32
	Children     []Node
}

// NewElement implements Node.
func (Wrap) NewElement() Element { return &wrapElem{} }

type wrapElem struct {
	n   Wrap
	rtl bool
}

func (e *wrapElem) Update(cx *Ctx, n Node) {
	nw := n.(Wrap)
	rtl := LocaleOf(cx).RTL
	if nw.Gap != e.n.Gap || nw.LineGap != e.n.LineGap || rtl != e.rtl {
		cx.Relayout()
	}
	e.n, e.rtl = nw, rtl
	cx.SetChildren(nw.Children...)
}

func (*wrapElem) preciseLayout() {}

func (e *wrapElem) Layout(cx *Ctx, c Constraints) Size {
	maxW := c.Max.W
	var (
		x, y, lineH, width float32
		line               []*Ctx
	)
	// finish places the children of the line ending at x.
	finish := func() {
		for _, k := range line {
			p := k.Pos()
			p.Y = y + (lineH-k.Size().H)/2
			k.Place(p)
		}
		width = max(width, x)
		line = line[:0]
	}
	for _, k := range cx.kids {
		s := k.Layout(Loose(Size{W: maxW, H: Inf}))
		if len(line) > 0 && x+e.n.Gap+s.W > maxW {
			finish()
			y += lineH + e.n.LineGap
			x, lineH = 0, 0
		}
		if len(line) > 0 {
			x += e.n.Gap
		}
		k.Place(paint.Pt(x, 0))
		x += s.W
		lineH = max(lineH, s.H)
		line = append(line, k)
	}
	if len(line) > 0 {
		finish()
		y += lineH
	}
	size := c.Constrain(Size{W: width, H: y})
	if e.rtl {
		for _, k := range cx.kids {
			p := k.Pos()
			k.Place(paint.Pt(size.W-p.X-k.Size().W, p.Y))
		}
	}
	return size
}

func (e *wrapElem) Paint(cx *Ctx, l *paint.List) { cx.PaintChildren(l) }
