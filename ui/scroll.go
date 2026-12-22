package ui

import "github.com/mago-ui/mago/paint"

// Scroll shows a part of a child that is longer than the space given and
// scrolls it with the wheel or touchpad. The child gets unbounded length
// along the axis and exactly the scroll's width across it.
type Scroll struct {
	Horizontal bool
	Child      Node
	// BarColor is the color of the scroll position indicator; zero picks
	// a translucent gray.
	BarColor paint.Color
	// OnScroll, if set, gets the offset (how far the child is scrolled,
	// 0 at the start) whenever it changes: an app bar that reacts to the
	// content scrolled under it.
	OnScroll func(offset float32)
	// Fit makes the scroll only as long as its child when the child is
	// shorter than the space given, instead of filling that space: the
	// content of a dialog, which scrolls only when the window is small.
	Fit bool
}

// NewElement implements Node.
func (Scroll) NewElement() Element { return &scrollElem{} }

type scrollElem struct {
	n        Scroll
	offset   float32
	extent   float32 // the child's length
	reported float32 // the offset last given to OnScroll
	revealed *Ctx    // the focused element last brought into view
}

// report tells OnScroll about a new offset.
func (s *scrollElem) report() {
	if s.n.OnScroll != nil && s.offset != s.reported {
		s.reported = s.offset
		s.n.OnScroll(s.offset)
	}
}

func (*scrollElem) preciseLayout() {}

// Semantics implements Semanticer.
func (*scrollElem) Semantics(*Ctx) Semantics { return Semantics{Role: RoleScrollView} }

func (s *scrollElem) Update(cx *Ctx, n Node) {
	if ns := n.(Scroll); ns.Horizontal != s.n.Horizontal {
		cx.Relayout()
	}
	s.n = n.(Scroll)
	cx.SetClip(true)
	cx.SetChildren(s.n.Child)
}

func (s *scrollElem) view(cx *Ctx) float32 {
	if s.n.Horizontal {
		return cx.size.W
	}
	return cx.size.H
}

func (s *scrollElem) Layout(cx *Ctx, c Constraints) Size {
	size := c.Max
	if len(cx.kids) == 0 {
		return c.Constrain(Size{})
	}
	k := cx.kids[0]
	var cs Size
	if s.n.Horizontal {
		cc := Constraints{Min: Size{0, c.Max.H}, Max: Size{Inf, c.Max.H}}
		if c.Max.H >= Inf {
			cc = Constraints{Max: Size{Inf, Inf}}
		}
		cs = k.Layout(cc)
		s.extent = cs.W
		if size.W >= Inf {
			size.W = cs.W
		}
		if size.H >= Inf {
			size.H = cs.H
		}
	} else {
		cc := Constraints{Min: Size{c.Max.W, 0}, Max: Size{c.Max.W, Inf}}
		if c.Max.W >= Inf {
			cc = Constraints{Max: Size{Inf, Inf}}
		}
		cs = k.Layout(cc)
		s.extent = cs.H
		if size.H >= Inf {
			size.H = cs.H
		}
		if size.W >= Inf {
			size.W = cs.W
		}
	}
	if s.n.Fit {
		if s.n.Horizontal {
			size.W = min(size.W, cs.W)
		} else {
			size.H = min(size.H, cs.H)
		}
	}
	size = c.Constrain(size)
	cx.size = size
	s.clamp(cx)
	s.place(k)
	if unbounded := s.n.Horizontal && c.Max.W >= Inf || !s.n.Horizontal && c.Max.H >= Inf; !unbounded {
		s.reveal(cx, k) // a measuring pass without bounds shows everything, and proves nothing
	}
	s.report()
	return size
}

func (s *scrollElem) place(k *Ctx) {
	if s.n.Horizontal {
		k.Place(paint.Pt(-s.offset, 0))
	} else {
		k.Place(paint.Pt(0, -s.offset))
	}
}

// reveal scrolls an element inside that just got the focus into view:
// Tab, the arrows of a list, a menu opening on its chosen item.
func (s *scrollElem) reveal(cx, k *Ctx) {
	f := cx.w.focus
	if f == nil || !k.contains(f) {
		s.revealed = nil
		return
	}
	if f == s.revealed {
		return
	}
	s.revealed = f
	// Where it is in the view, from the positions this layout gave: the
	// transforms of ToWindow are those of the last frame painted.
	var at paint.Point
	for c := f; c != cx; c = c.parent {
		at = at.Add(c.pos)
	}
	from, length, view := at.Y, f.size.H, cx.size.H
	if s.n.Horizontal {
		from, length, view = at.X, f.size.W, cx.size.W
	}
	switch {
	case from < 0 || length > view:
		s.offset += from
	case from+length > view:
		s.offset += from + length - view
	default:
		return
	}
	s.clamp(cx)
	s.place(k)
}

func (s *scrollElem) clamp(cx *Ctx) {
	s.offset = min(max(s.offset, 0), max(s.extent-s.view(cx), 0))
}

func (s *scrollElem) Paint(cx *Ctx, l *paint.List) {
	box := paint.XYWH(0, 0, cx.size.W, cx.size.H)
	l.PushClipRect(box)
	cx.PaintChildren(l)
	l.Pop()
	// The position indicator.
	view := s.view(cx)
	if s.extent <= view+0.5 {
		return
	}
	c := s.n.BarColor
	if c == 0 {
		c = paint.Hex(0x79747E).WithAlpha(0.5)
	}
	length := max(view*view/s.extent, 24)
	at := (view - length) * s.offset / (s.extent - view)
	const thick, inset = 4, 2
	if s.n.Horizontal {
		l.FillRRect(paint.RoundRect(paint.XYWH(at, cx.size.H-thick-inset, length, thick), thick/2), paint.Solid(c))
	} else {
		l.FillRRect(paint.RoundRect(paint.XYWH(cx.size.W-thick-inset, at, thick, length), thick/2), paint.Solid(c))
	}
}

func (s *scrollElem) Event(cx *Ctx, e Event) bool {
	se, ok := e.(ScrollEvent)
	if !ok {
		return false
	}
	d := se.Delta.Y
	if s.n.Horizontal {
		d = se.Delta.X
		if d == 0 {
			d = se.Delta.Y // a plain wheel scrolls horizontal lists too
		}
	}
	old := s.offset
	s.offset += d
	s.clamp(cx)
	s.report()
	if s.offset == old {
		return false // let an outer scroll take it
	}
	cx.Relayout() // to place the child
	return true
}
