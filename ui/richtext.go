package ui

import (
	"slices"
	"strings"

	"github.com/mago-ui/mago/paint"
	"github.com/mago-ui/mago/text"
)

// TextSpan is a part of a RichText in its own style.
type TextSpan struct {
	Text string
	// Style's zero fields and a zero Color come from the RichText.
	Style     text.Style
	Color     paint.Color
	Underline bool
	// OnClick makes the span a link: underlined, in the link color, with a
	// pointing hand over it, run on a click.
	OnClick func()
}

// RichText shows text whose parts have their own style, color and
// links: a match picked out in a search result, an address in a
// monospace font after a message, a link to a folder. It wraps as one
// paragraph, as Text does.
type RichText struct {
	Spans []TextSpan
	Style text.Style
	Color paint.Color
	// LinkColor colors the links; zero takes Color.
	LinkColor paint.Color
	Align     text.Align
	MaxLines  int
	NoWrap    bool
}

// NewElement implements Node.
func (RichText) NewElement() Element { return &richElem{} }

type richElem struct {
	n      RichText
	style  text.Style
	color  paint.Color
	dir    text.Direction
	text   string
	spans  []text.Span
	starts []int // where each span starts in text
	layout *text.Layout
	params text.Params
	dx     float32
	// The link pressed, or -1.
	pressed int
}

func (t *richElem) Update(cx *Ctx, n Node) {
	t.n = n.(RichText)
	d := DefaultTextOf(cx)
	t.style = fillStyle(t.n.Style, d.Style)
	t.color = orColor(t.n.Color, d.Color)
	t.dir = LocaleOf(cx).Direction()
	var b strings.Builder
	spans := make([]text.Span, 0, len(t.n.Spans))
	t.starts = t.starts[:0]
	for _, sp := range t.n.Spans {
		t.starts = append(t.starts, b.Len())
		b.WriteString(sp.Text)
		spans = append(spans, text.Span{End: b.Len(), Style: sp.Style})
	}
	s := b.String()
	if s != t.text || !slices.Equal(spans, t.spans) {
		t.text, t.spans = s, spans
		t.layout = nil
		cx.Relayout()
	}
	if t.pressed >= len(t.n.Spans) {
		t.pressed = -1
	}
	if t.layout == nil {
		t.pressed = -1
	}
}

// Semantics implements Semanticer: the text as a whole.
func (t *richElem) Semantics(*Ctx) Semantics { return Semantics{Role: RoleText, Label: t.text} }

func (t *richElem) Layout(cx *Ctx, c Constraints) Size {
	p := text.Params{Style: t.style, Align: t.n.Align, Direction: t.dir,
		MaxLines: t.n.MaxLines, Ellipsis: t.n.MaxLines > 0}
	if !t.n.NoWrap && c.Max.W < Inf {
		p.Width = c.Max.W
	}
	if t.layout == nil || p != t.params {
		t.layout = cx.w.env.Fonts.LayoutSpans(t.text, t.spans, p)
		t.params = p
	}
	w, h := t.layout.Size()
	size := c.Constrain(Size{w, h})
	t.dx = -lineLeft(t.layout) + (size.W-w)*alignX(t.n.Align, t.dir)
	return Size{w, h}
}

// alignX returns where text goes across a wider element: 0 at the left,
// 1 at the right.
func alignX(a text.Align, dir text.Direction) float32 {
	rtl := dir == text.RTL
	switch a {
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

// colorOf returns the color of span i.
func (t *richElem) colorOf(i int) paint.Color {
	if i < 0 || i >= len(t.n.Spans) {
		return t.color
	}
	sp := &t.n.Spans[i]
	switch {
	case sp.Color != 0:
		return sp.Color
	case sp.OnClick != nil && t.n.LinkColor != 0:
		return t.n.LinkColor
	}
	return t.color
}

func (t *richElem) Paint(_ *Ctx, l *paint.List) {
	at := paint.Pt(t.dx, 0)
	t.layout.DrawSpans(l, at, func(i int) paint.Brush { return paint.Solid(t.colorOf(i)) })
	// Underlines, of links too, under the baseline of each line.
	lines := t.layout.Lines()
	for i, sp := range t.n.Spans {
		if !sp.Underline && sp.OnClick == nil {
			continue
		}
		size := t.style.Size
		if sp.Style.Size > 0 {
			size = sp.Style.Size
		}
		th := max(size/14, 1)
		for _, r := range t.layout.Selection(t.starts[i], t.spans[i].End) {
			y := r.Y1 - th
			for _, ln := range lines {
				if r.Y0 >= ln.Top-0.5 && r.Y1 <= ln.Bottom+0.5 {
					y = min(ln.Baseline+2*th, ln.Bottom-th)
				}
			}
			l.FillRect(paint.Rect{X0: r.X0 + t.dx, Y0: y, X1: r.X1 + t.dx, Y1: y + th}, paint.Solid(t.colorOf(i)))
		}
	}
}

// linkAt returns the link under p, or -1.
func (t *richElem) linkAt(p paint.Point) int {
	if t.layout == nil {
		return -1
	}
	q := paint.Pt(p.X-t.dx, p.Y)
	for i, sp := range t.n.Spans {
		if sp.OnClick == nil {
			continue
		}
		for _, r := range t.layout.Selection(t.starts[i], t.spans[i].End) {
			if q.X >= r.X0 && q.X < r.X1 && q.Y >= r.Y0 && q.Y < r.Y1 {
				return i
			}
		}
	}
	return -1
}

func (t *richElem) Event(cx *Ctx, ev Event) bool {
	p, ok := ev.(PointerEvent)
	if !ok {
		return false
	}
	link := t.linkAt(p.Pos)
	switch p.Kind {
	case PointerMove, PointerEnter:
		cur := CursorDefault
		if link >= 0 {
			cur = CursorPointer
		}
		cx.SetCursor(cur)
		return false
	case PointerLeave:
		cx.SetCursor(CursorDefault)
	case PointerPress:
		if link < 0 || p.Button != ButtonLeft {
			return false
		}
		t.pressed = link
		return true
	case PointerRelease:
		if t.pressed < 0 {
			return false
		}
		if link == t.pressed {
			if f := t.n.Spans[link].OnClick; f != nil {
				f()
				cx.Changed()
			}
		}
		t.pressed = -1
		return true
	case PointerCancel:
		t.pressed = -1
	}
	return false
}
