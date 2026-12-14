package ui

import (
	"github.com/mago-ui/mago/paint"
	"github.com/mago-ui/mago/text"
)

// Text shows a string. It wraps at the width given unless NoWrap is set;
// zero Style fields and Color come from the window's Env.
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
	layout *text.Layout
	params text.Params
}

func (t *textElem) Update(cx *Ctx, n Node) {
	if nt := n.(Text); nt != t.n {
		t.n = nt
		cx.Relayout()
	}
}

func (*textElem) preciseLayout() {}

func (t *textElem) Layout(cx *Ctx, c Constraints) Size {
	p := text.Params{Style: cx.w.defaultStyle(t.n.Style), Align: t.n.Align,
		MaxLines: t.n.MaxLines, Ellipsis: t.n.MaxLines > 0}
	if !t.n.NoWrap && c.Max.W < Inf {
		p.Width = c.Max.W
	}
	if t.layout == nil || p != t.params || t.layout.Text() != t.n.Text {
		t.layout = cx.w.env.Fonts.Layout(t.n.Text, p)
		t.params = p
	}
	w, h := t.layout.Size()
	return Size{w, h}
}

func (t *textElem) Paint(cx *Ctx, l *paint.List) {
	c := t.n.Color
	if c == 0 {
		c = cx.w.env.TextColor
	}
	t.layout.Draw(l, paint.Pt(-lineLeft(t.layout), 0), paint.Solid(c))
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
