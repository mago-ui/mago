package ui

import (
	"github.com/mago-ui/mago/paint"
	"github.com/mago-ui/mago/text"
)

// Text shows a string. It wraps at the width given unless NoWrap is set;
// zero Style fields and Color come from DefaultText. Its paragraph
// direction is the locale's, so Align Start is the right edge in an
// Arabic interface.
type Text struct {
	Text  string
	Style text.Style
	Color paint.Color
	Align text.Align
	// MaxLines cuts the text after that many lines with "…"; 0 shows all.
	MaxLines int
	NoWrap   bool
}

// Label is a Text with the default style.
func Label(s string) Text { return Text{Text: s} }

// NewElement implements Node.
func (Text) NewElement() Element { return &textElem{} }

type textElem struct {
	n      Text
	style  text.Style // n.Style with defaults applied
	dir    text.Direction
	color  paint.Color
	dx     float32 // where the text is drawn
	layout *text.Layout
	params text.Params
}

func (t *textElem) Update(cx *Ctx, n Node) {
	nt := n.(Text)
	d := DefaultTextOf(cx)
	st := fillStyle(nt.Style, d.Style)
	dir := LocaleOf(cx).Direction()
	if nt != t.n || st != t.style || dir != t.dir {
		t.n, t.style, t.dir = nt, st, dir
		cx.Relayout()
	}
	t.color = orColor(nt.Color, d.Color)
}

func (*textElem) preciseLayout() {}

// Semantics implements Semanticer.
func (t *textElem) Semantics(*Ctx) Semantics { return Semantics{Role: RoleText, Label: t.n.Text} }

func (t *textElem) Layout(cx *Ctx, c Constraints) Size {
	p := text.Params{Style: t.style, Align: t.n.Align, Direction: t.dir,
		MaxLines: t.n.MaxLines, Ellipsis: t.n.MaxLines > 0}
	if !t.n.NoWrap && c.Max.W < Inf {
		p.Width = c.Max.W
	}
	if t.layout == nil || p != t.params || t.layout.Text() != t.n.Text {
		t.layout = cx.w.env.Fonts.Layout(t.n.Text, p)
		t.params = p
	}
	w, h := t.layout.Size()
	// The element is as wide as the widest line; given more, it places
	// the text by its alignment.
	size := c.Constrain(Size{w, h})
	t.dx = -lineLeft(t.layout) + (size.W-w)*t.alignX()
	return Size{w, h}
}

// alignX returns where the text goes across a wider element: 0 at the
// left, 1 at the right.
func (t *textElem) alignX() float32 {
	rtl := t.dir == text.RTL
	switch t.n.Align {
	case text.Left:
		return 0
	case text.Right:
		return 1
	case text.Center:
		return 0.5
	case text.End:
		rtl = !rtl
	}
	if rtl {
		return 1
	}
	return 0
}

func (t *textElem) Paint(_ *Ctx, l *paint.List) {
	t.layout.Draw(l, paint.Pt(t.dx, 0), paint.Solid(t.color))
}

// lineLeft returns where the leftmost line starts: lines are aligned in
// the wrap width, the element is only as wide as the widest line.
func lineLeft(l *text.Layout) float32 {
	lines := l.Lines()
	if len(lines) == 0 {
		return 0
	}
	x := lines[0].X
	for _, ln := range lines[1:] {
		x = min(x, ln.X)
	}
	return x
}
