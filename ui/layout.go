package ui

import (
	"slices"

	"github.com/mago-ui/mago/paint"
)

// Axis is a direction of layout.
type Axis uint8

// Axes.
const (
	Horizontal Axis = iota
	Vertical
)

// MainAlign distributes free space along a Flex's axis.
type MainAlign uint8

// Main axis alignments.
const (
	MainStart MainAlign = iota
	MainCenter
	MainEnd
	SpaceBetween // first and last child at the edges, equal gaps between
)

// CrossAlign places children across a Flex's axis.
type CrossAlign uint8

// Cross axis alignments.
const (
	CrossStart CrossAlign = iota
	CrossCenter
	CrossEnd
	Stretch // children fill the cross size
)

// Flex lays children out in a row or column. Children are as big as they
// want along the axis, except Expanded ones, which share the space left.
//
// Start and end follow the locale: in a right-to-left one (Arabic,
// Hebrew) a row starts at the right, and CrossStart of a column is the
// right edge.
type Flex struct {
	Axis     Axis
	Gap      float32 // between children
	Main     MainAlign
	Cross    CrossAlign
	Children []Node
}

// Row lays children out from the start: left to right, or right to left
// in a right-to-left locale.
func Row(kids ...Node) Flex { return Flex{Axis: Horizontal, Children: kids} }

// Column lays children out top to bottom.
func Column(kids ...Node) Flex { return Flex{Axis: Vertical, Children: kids} }

// NewElement implements Node.
func (Flex) NewElement() Element { return &flexElem{} }

type flexElem struct {
	n   Flex
	rtl bool
}

func (f *flexElem) Update(cx *Ctx, n Node) {
	nf := n.(Flex)
	rtl := LocaleOf(cx).RTL
	if nf.Axis != f.n.Axis || nf.Gap != f.n.Gap || nf.Main != f.n.Main || nf.Cross != f.n.Cross || rtl != f.rtl {
		cx.Relayout()
	}
	f.n, f.rtl = nf, rtl
	cx.SetChildren(f.n.Children...)
}

func (*flexElem) preciseLayout() {}

// along and across split sizes and points by axis.
func (f *flexElem) along(s Size) float32 {
	if f.n.Axis == Horizontal {
		return s.W
	}
	return s.H
}

func (f *flexElem) across(s Size) float32 {
	if f.n.Axis == Horizontal {
		return s.H
	}
	return s.W
}

func (f *flexElem) size(main, cross float32) Size {
	if f.n.Axis == Horizontal {
		return Size{main, cross}
	}
	return Size{cross, main}
}

func (f *flexElem) Layout(cx *Ctx, c Constraints) Size {
	n := &f.n
	maxMain, maxCross := f.along(c.Max), f.across(c.Max)
	stretch := n.Cross == Stretch && maxCross < Inf
	child := func(mainMin, mainMax float32) Constraints {
		cc := Constraints{Min: f.size(mainMin, 0), Max: f.size(mainMax, maxCross)}
		if stretch {
			cc = Constraints{Min: f.size(mainMin, maxCross), Max: f.size(mainMax, maxCross)}
		}
		return cc
	}
	var total, used, cross float32
	if len(cx.kids) > 1 {
		used = n.Gap * float32(len(cx.kids)-1)
	}
	for _, k := range cx.kids {
		if e, ok := k.el.(*expandElem); ok && e.n.Flex > 0 && maxMain < Inf {
			total += e.n.Flex
			continue
		}
		s := k.Layout(child(0, Inf))
		used += f.along(s)
		cross = max(cross, f.across(s))
	}
	if total > 0 {
		free := max(maxMain-used, 0)
		for _, k := range cx.kids {
			if e, ok := k.el.(*expandElem); ok && e.n.Flex > 0 {
				m := free * e.n.Flex / total
				s := k.Layout(child(m, m))
				used += m
				cross = max(cross, f.across(s))
			}
		}
	}
	mainSize := min(max(used, f.along(c.Min)), maxMain)
	if n.Main != MainStart && maxMain < Inf {
		mainSize = maxMain // there is space to distribute
	}
	if stretch {
		cross = maxCross
	}
	cross = min(max(cross, f.across(c.Min)), maxCross)

	// Place.
	free := max(mainSize-used, 0)
	pos, gap := float32(0), n.Gap
	switch n.Main {
	case MainCenter:
		pos = free / 2
	case MainEnd:
		pos = free
	case SpaceBetween:
		if len(cx.kids) > 1 {
			gap += free / float32(len(cx.kids)-1)
		}
	}
	for _, k := range cx.kids {
		s := k.Size()
		var off float32
		switch n.Cross {
		case CrossCenter:
			off = (cross - f.across(s)) / 2
		case CrossEnd:
			off = cross - f.across(s)
		}
		if n.Axis == Horizontal {
			k.Place(paint.Pt(pos, off))
		} else {
			k.Place(paint.Pt(off, pos))
		}
		pos += f.along(s) + gap
	}
	size := f.size(mainSize, cross)
	if f.rtl {
		// Mirror: the row runs from the right, the column's cross
		// start is the right edge.
		for _, k := range cx.kids {
			k.pos.X = size.W - k.pos.X - k.size.W
		}
	}
	return size
}

// Paint paints only the children that may show in the clip: in a long
// scrolled list it finds the first visible child by binary search.
func (f *flexElem) Paint(cx *Ctx, l *paint.List) {
	kids := cx.kids
	inv, ok := cx.xf.Invert()
	if len(kids) < 32 || !ok || !cx.xf.AxisAligned() || f.n.Gap < 0 || f.rtl && f.n.Axis == Horizontal {
		cx.PaintChildren(l)
		return
	}
	view := inv.TransformRect(paint.RectOf(l.Clip()))
	lo, hi := view.Y0-cullMargin, view.Y1+cullMargin
	start := func(k *Ctx) float32 { return k.pos.Y }
	end := func(k *Ctx) float32 { return k.pos.Y + k.size.H }
	if f.n.Axis == Horizontal {
		lo, hi = view.X0-cullMargin, view.X1+cullMargin
		start = func(k *Ctx) float32 { return k.pos.X }
		end = func(k *Ctx) float32 { return k.pos.X + k.size.W }
	}
	i, _ := slices.BinarySearchFunc(kids, lo, func(k *Ctx, v float32) int {
		if end(k) < v {
			return -1
		}
		return 1
	})
	for ; i < len(kids) && start(kids[i]) <= hi; i++ {
		kids[i].Paint(l)
	}
}

// Expand makes a child of a Flex take a share of the space left after the
// other children: Flex parts out of the sum of all Expand children. A nil
// Child leaves the space empty.
type Expand struct {
	Flex  float32
	Child Node
}

// Expanded gives n one share of the free space.
func Expanded(n Node) Expand { return Expand{Flex: 1, Child: n} }

// Spacer takes one share of the free space and shows nothing.
func Spacer() Expand { return Expand{Flex: 1} }

// NewElement implements Node.
func (Expand) NewElement() Element { return &expandElem{} }

type expandElem struct{ n Expand }

func (e *expandElem) Update(cx *Ctx, n Node) {
	ne := n.(Expand)
	if ne.Flex != e.n.Flex {
		cx.Relayout()
	}
	e.n = ne
	cx.SetChildren(e.n.Child)
}

func (*expandElem) preciseLayout() {}

func (e *expandElem) Layout(cx *Ctx, c Constraints) Size { return layoutChild(cx, c) }

func (e *expandElem) Paint(cx *Ctx, l *paint.List) { cx.PaintChildren(l) }

// layoutChild gives the only child the parent's constraints, if there is
// one, and takes its size.
func layoutChild(cx *Ctx, c Constraints) Size {
	if len(cx.kids) == 0 {
		return c.Min
	}
	k := cx.kids[0]
	s := k.Layout(c)
	k.Place(paint.Point{})
	return s
}

// Box draws a rounded rectangle around its child with padding. Width and
// Height fix the size (Inf fills the space given); zero fits the child.
// A larger box places the child by Align.
type Box struct {
	Width, Height       float32
	MinWidth, MinHeight float32
	Padding             Insets
	Color               paint.Color // fill; zero for none
	Radius              float32
	BorderWidth         float32
	BorderColor         paint.Color
	// Clip clips the child to the box's rounded shape inside the border.
	Clip  bool
	Align Align
	Child Node
}

// Pad surrounds n with insets.
func Pad(in Insets, n Node) Box { return Box{Padding: in, Child: n} }

// Sized gives n a fixed size; zero leaves that dimension to n.
func Sized(w, h float32, n Node) Box { return Box{Width: w, Height: h, Child: n} }

// Centered centers n in all the space given.
func Centered(n Node) Box { return Box{Width: Inf, Height: Inf, Align: Center, Child: n} }

// NewElement implements Node.
func (Box) NewElement() Element { return &boxElem{} }

type boxElem struct {
	n   Box
	rtl bool
}

func (b *boxElem) Update(cx *Ctx, n Node) {
	nb := n.(Box)
	was, now := b.n, nb
	was.Child, now.Child = nil, nil
	rtl := nb.Align.rtlAt(cx)
	if was != now || rtl != b.rtl {
		cx.Relayout() // paint-only changes too: cheap, and keeps this simple
	}
	b.n, b.rtl = nb, rtl
	cx.SetClip(b.n.Clip)
	cx.SetChildren(b.n.Child)
}

func (*boxElem) preciseLayout() {}

func (b *boxElem) Layout(cx *Ctx, c Constraints) Size {
	n := &b.n
	// A fixed size within c; Inf in unbounded space fits the child.
	if v := min(max(n.Width, c.Min.W), c.Max.W); n.Width > 0 && v < Inf {
		c.Min.W, c.Max.W = v, v
	}
	if v := min(max(n.Height, c.Min.H), c.Max.H); n.Height > 0 && v < Inf {
		c.Min.H, c.Max.H = v, v
	}
	c.Min.W = max(c.Min.W, min(n.MinWidth, c.Max.W))
	c.Min.H = max(c.Min.H, min(n.MinHeight, c.Max.H))
	p := n.Padding
	inner := c.Deflate(p)
	var cs Size
	if len(cx.kids) > 0 {
		cs = cx.kids[0].Layout(inner.Loosen())
	}
	content := Size{max(cs.W, inner.Min.W), max(cs.H, inner.Min.H)}
	if len(cx.kids) > 0 {
		cx.kids[0].Place(n.Align.place(content, cs, b.rtl).Add(paint.Pt(p.Left, p.Top)))
	}
	return Size{content.W + p.Left + p.Right, content.H + p.Top + p.Bottom}
}

func (b *boxElem) Paint(cx *Ctx, l *paint.List) {
	n := &b.n
	shape := paint.RoundRect(paint.XYWH(0, 0, cx.size.W, cx.size.H), n.Radius)
	if n.Color != 0 {
		l.FillRRect(shape, paint.Solid(n.Color))
	}
	if n.BorderWidth > 0 && n.BorderColor != 0 {
		h := n.BorderWidth / 2
		l.StrokeRRect(paint.RoundRect(shape.Rect.Inset(h), max(n.Radius-h, 0)), paint.Stroke{Width: n.BorderWidth}, paint.Solid(n.BorderColor))
	}
	if n.Clip {
		if w := n.BorderWidth; w > 0 {
			shape = paint.RoundRect(shape.Rect.Inset(w), max(n.Radius-w, 0))
		}
		l.PushClipRRect(shape)
		cx.PaintChildren(l)
		l.Pop()
		return
	}
	cx.PaintChildren(l)
}

// Stack lays children over each other, the first at the bottom. It is as
// big as its biggest child; smaller ones are placed by Align.
type Stack struct {
	Align    Align
	Children []Node
}

// NewElement implements Node.
func (Stack) NewElement() Element { return &stackElem{} }

type stackElem struct {
	n   Stack
	rtl bool
}

func (s *stackElem) Update(cx *Ctx, n Node) {
	ns := n.(Stack)
	rtl := ns.Align.rtlAt(cx)
	if ns.Align != s.n.Align || rtl != s.rtl {
		cx.Relayout()
	}
	s.n, s.rtl = ns, rtl
	cx.SetChildren(s.n.Children...)
}

func (*stackElem) preciseLayout() {}

func (s *stackElem) Layout(cx *Ctx, c Constraints) Size {
	size := c.Min
	for _, k := range cx.kids {
		ks := k.Layout(c.Loosen())
		size = Size{max(size.W, ks.W), max(size.H, ks.H)}
	}
	size = c.Constrain(size)
	for _, k := range cx.kids {
		k.Place(s.n.Align.place(size, k.Size(), s.rtl))
	}
	return size
}

func (s *stackElem) Paint(cx *Ctx, l *paint.List) { cx.PaintChildren(l) }
