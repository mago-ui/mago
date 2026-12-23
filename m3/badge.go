package m3

import (
	"strconv"

	"github.com/mago-ui/mago/paint"
	"github.com/mago-ui/mago/text"
	"github.com/mago-ui/mago/theme"
	"github.com/mago-ui/mago/ui"
)

// Badge is the M3 badge: a small dot that something is new (Dot), or a
// pill with a count or a short Text. Counts above Max (999 by default)
// show as "999+". A badge with nothing to show draws nothing. Label is
// what screen readers say; the text by default, and nothing for a dot
// without it.
type Badge struct {
	Dot   bool
	Count int
	Text  string
	Max   int
	Label string
}

// shows reports whether the badge has something to show.
func (b Badge) shows() bool { return b.Dot || b.Count > 0 || b.Text != "" }

// text is what a large badge says.
func (b Badge) text() string {
	if b.Text != "" {
		return b.Text
	}
	if b.Count <= 0 {
		return ""
	}
	m := b.Max
	if m <= 0 {
		m = 999
	}
	if b.Count > m {
		return strconv.Itoa(m) + "+"
	}
	return strconv.Itoa(b.Count)
}

// label is what screen readers say.
func (b Badge) label() string {
	if b.Label != "" {
		return b.Label
	}
	return b.text()
}

// NewElement implements ui.Node.
func (Badge) NewElement() ui.Element { return &badgeElem{} }

type badgeElem struct {
	n      Badge
	t      *theme.Theme
	layout *text.Layout
}

func (e *badgeElem) Update(cx *ui.Ctx, n ui.Node) {
	b := n.(Badge)
	e.t = theme.Of(cx)
	if s := b.text(); !b.Dot && s != "" && (e.layout == nil || s != e.n.text() || e.n.Dot) {
		e.layout = cx.Env().Fonts.Layout(s, text.Params{Style: e.t.Type.LabelSmall})
	}
	e.n = b
}

func (e *badgeElem) large() bool { return !e.n.Dot && e.n.text() != "" }

func (e *badgeElem) Layout(_ *ui.Ctx, c ui.Constraints) ui.Size {
	switch {
	case e.large():
		w, _ := e.layout.Size()
		return c.Constrain(ui.Size{W: max(16, w+8), H: 16})
	case e.n.Dot:
		return c.Constrain(ui.Size{W: 6, H: 6})
	}
	return c.Min
}

func (e *badgeElem) Paint(cx *ui.Ctx, l *paint.List) {
	if !e.n.shows() {
		return
	}
	c := &e.t.Colors
	sz := cx.Size()
	l.FillRRect(paint.RoundRect(paint.XYWH(0, 0, sz.W, sz.H), sz.H/2), paint.Solid(c.Error))
	if e.large() {
		w, h := e.layout.Size()
		e.layout.Draw(l, paint.Pt((sz.W-w)/2, (sz.H-h)/2), paint.Solid(c.OnError))
	}
}

// Semantics implements ui.Semanticer.
func (e *badgeElem) Semantics(*ui.Ctx) ui.Semantics {
	if s := e.n.label(); s != "" && e.n.shows() {
		return ui.Semantics{Role: ui.RoleText, Label: s}
	}
	return ui.Semantics{Hidden: true}
}

// Badged puts Badge on the top end corner of Child, an icon: a dot on
// the corner, a count overlapping it. The badge takes no room in the
// layout.
type Badged struct {
	Child ui.Node
	Badge Badge
}

// NewElement implements ui.Node.
func (Badged) NewElement() ui.Element { return &badgedElem{} }

type badgedElem struct {
	n   Badged
	rtl bool
}

func (e *badgedElem) Update(cx *ui.Ctx, n ui.Node) {
	e.n = n.(Badged)
	e.rtl = ui.LocaleOf(cx).RTL
	cx.SetChildren(e.n.Child, e.n.Badge)
}

func (e *badgedElem) Layout(cx *ui.Ctx, c ui.Constraints) ui.Size {
	s := cx.Child(0).Layout(c)
	cx.Child(0).Place(paint.Point{})
	b := cx.Child(1).Layout(ui.Loose(ui.Size{W: ui.Inf, H: ui.Inf}))
	// A dot sits in the corner; a count starts 12 dp before the end and
	// rises 4 dp over the top, as M3 places them on a 24 dp icon.
	x, y := s.W-b.W, float32(0)
	if !e.n.Badge.Dot {
		x, y = s.W-12, -4
	}
	if e.rtl {
		x = s.W - x - b.W
	}
	cx.Child(1).Place(paint.Pt(x, y))
	return s
}

func (e *badgedElem) Paint(cx *ui.Ctx, l *paint.List) { cx.PaintChildren(l) }
