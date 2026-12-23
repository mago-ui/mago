package ui

import (
	"strings"

	"github.com/mago-ui/mago/paint"
	"github.com/mago-ui/mago/text"
	"github.com/mago-ui/mago/ui/key"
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
	// Selectable lets the user select the text with the mouse and copy
	// it (Ctrl+C or ⌘C, the key of CommandCopy). The text takes the focus
	// when clicked, but Tab passes it by. SelectionColor fills the
	// selection; zero takes Color at 30%.
	Selectable     bool
	SelectionColor paint.Color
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
	// The selection of a Selectable text, as byte offsets.
	anchor, caret int
}

func (t *textElem) Update(cx *Ctx, n Node) {
	nt := n.(Text)
	d := DefaultTextOf(cx)
	st := fillStyle(nt.Style, d.Style)
	dir := LocaleOf(cx).Direction()
	if nt.Text != t.n.Text {
		t.anchor, t.caret = 0, 0
	}
	if nt != t.n || st != t.style || dir != t.dir {
		t.n, t.style, t.dir = nt, st, dir
		cx.Relayout()
	}
	t.color = orColor(nt.Color, d.Color)
	cx.SetFocusable(nt.Selectable)
	cx.SetTabStop(false)
	if nt.Selectable {
		cx.SetCursor(CursorText)
	} else {
		cx.SetCursor(CursorDefault)
		t.anchor, t.caret = 0, 0
	}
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
	if a, b := t.selection(); a != b {
		sel := orColor(t.n.SelectionColor, t.color.WithAlpha(0.3))
		for _, r := range t.layout.Selection(a, b) {
			l.FillRect(r.Offset(t.dx, 0), paint.Solid(sel))
		}
	}
	t.layout.Draw(l, paint.Pt(t.dx, 0), paint.Solid(t.color))
}

// selection returns the selected bytes of a Selectable text, in order.
func (t *textElem) selection() (int, int) {
	a, b := min(t.anchor, t.caret), max(t.anchor, t.caret)
	n := len(t.n.Text)
	return min(a, n), min(b, n)
}

// Event selects with the mouse, and copies and selects all with the
// keys, in a Selectable text.
func (t *textElem) Event(cx *Ctx, e Event) bool {
	if !t.n.Selectable || t.layout == nil {
		return false
	}
	switch e := e.(type) {
	case PointerEvent:
		i := t.layout.IndexAt(e.Pos.X-t.dx, e.Pos.Y)
		switch {
		case cx.Env().Behavior.IsContextClick(e):
			cx.Focus() // for a context menu around it; the press goes on
			if a, b := t.selection(); i < a || i > b {
				t.anchor, t.caret = i, i
			}
			cx.Redraw()
			return false
		case e.Kind == PointerPress && e.Button == ButtonLeft:
			cx.Focus()
			cx.w.selected(cx)
			switch {
			case e.Clicks == 2:
				t.anchor, t.caret = t.layout.WordAt(i)
			case e.Clicks >= 3:
				t.anchor, t.caret = paragraphAt(t.n.Text, i)
			case e.Mods&key.ModShift != 0:
				t.caret = i
			default:
				t.anchor, t.caret = i, i
			}
		case e.Kind == PointerMove && e.Buttons&ButtonLeft != 0:
			t.caret = i
		case e.Kind == PointerRelease && e.Button == ButtonLeft:
		default:
			return false
		}
		cx.Redraw()
		return true
	case KeyEvent:
		b := cx.Env().Behavior
		mods := e.Mods &^ (key.ModCapsLock | key.ModNumLock)
		switch {
		case !e.Pressed:
			return false
		case mods == b.Shortcut && e.Is('c', key.C):
			if a, z := t.selection(); a != z && cx.Env().Clipboard != nil {
				_ = cx.Env().Clipboard.WriteText(t.n.Text[a:z])
			}
		case mods == b.Shortcut && e.Is('a', key.A):
			t.anchor, t.caret = 0, len(t.n.Text)
			cx.w.selected(cx)
		case mods == 0 && e.Key == key.Escape && t.anchor != t.caret:
			t.anchor = t.caret
		default:
			return false
		}
		cx.Redraw()
		return true
	}
	return false
}

// paragraphAt returns the paragraph of s that holds byte i.
func paragraphAt(s string, i int) (int, int) {
	a := strings.LastIndexAny(s[:i], "\n\u2029") + 1
	if a > 0 && s[a-1] != '\n' {
		a += len("\u2029") - 1
	}
	b := strings.IndexAny(s[i:], "\n\u2029")
	if b < 0 {
		return a, len(s)
	}
	return a, i + b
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

// clearSelection drops the selection of a Selectable text.
func (t *textElem) clearSelection() { t.anchor = t.caret }

// selected makes c the element with the window's text selection, and
// drops the one another had: one selection on the screen at a time.
func (w *Window) selected(c *Ctx) {
	if old := w.selection; old != nil && old != c && old.mounted {
		if s, ok := old.el.(interface{ clearSelection() }); ok {
			s.clearSelection()
			old.Redraw()
		}
	}
	w.selection = c
}
