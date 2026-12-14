package ui

import (
	"github.com/mago-ui/mago/paint"
	"github.com/mago-ui/mago/ui/key"
)

// Popup shows Content above the rest of the window next to Child, its
// anchor: menus, dropdowns, tooltips. Child is laid out and painted in
// place. While Open, Content is laid out at its own size within the
// window, painted after everything else and outside any clip, and placed
// below the anchor, or above it when there is no room below. It lines up
// with the anchor's start edge (the end edge with AlignEnd; both follow
// the locale's direction) and stays inside the window.
//
// A press outside the anchor and the content, or Escape, calls
// OnDismiss; the owner closes the popup by setting Open to false. When
// it closes with the focus inside it, the focus goes back to the anchor.
type Popup struct {
	Child, Content Node
	Open           bool
	// MatchWidth makes the content at least as wide as the anchor.
	MatchWidth bool
	AlignEnd   bool
	// Gap is the space between the anchor and the content.
	Gap       float32
	OnDismiss func()
}

// NewElement implements Node.
func (Popup) NewElement() Element { return &popupElem{} }

type popupElem struct {
	n    Popup
	open bool
}

func (e *popupElem) Update(cx *Ctx, n Node) {
	np := n.(Popup)
	hadFocus := e.open && len(cx.kids) > 1 && cx.kids[1].FocusWithin()
	e.n = np
	var anchor Node = np.Child
	if anchor == nil {
		anchor = Box{}
	}
	if np.Open && np.Content != nil {
		cx.SetChildren(anchor, np.Content)
	} else {
		cx.SetChildren(anchor)
	}
	e.open = len(cx.kids) > 1
	if hadFocus && !e.open {
		cx.kids[0].FocusFirst()
	}
}

func (e *popupElem) Layout(cx *Ctx, c Constraints) Size {
	s := cx.kids[0].Layout(c)
	cx.kids[0].Place(paint.Point{})
	if e.open {
		ws := cx.w.size
		var mw float32
		if e.n.MatchWidth {
			mw = min(s.W, ws.W)
		}
		cx.kids[1].Layout(Constraints{Min: Size{W: mw}, Max: ws})
	}
	return s
}

// Paint paints the anchor; the window paints the content last.
func (e *popupElem) Paint(cx *Ctx, l *paint.List) {
	cx.kids[0].Paint(l)
	if e.open {
		cx.w.popups = append(cx.w.popups, cx)
	}
}

func (e *popupElem) Event(cx *Ctx, ev Event) bool {
	k, ok := ev.(KeyEvent)
	if !ok || !e.open || !k.Pressed || k.Key != key.Escape || !k.Has(0) || e.n.OnDismiss == nil {
		return false
	}
	e.n.OnDismiss()
	cx.Changed()
	return true
}

// paintPopups paints the content of the open popups over the tree, in
// window coordinates; l is scaled to device pixels.
func (w *Window) paintPopups(l *paint.List) {
	toLogical := paint.Scale(1/w.scale, 1/w.scale)
	for i := 0; i < len(w.popups); i++ { // painting may open more
		p := w.popups[i]
		e := p.el.(*popupElem)
		a := toLogical.Mul(p.xf).TransformRect(paint.XYWH(0, 0, p.size.W, p.size.H))
		k := p.kids[1]
		s := k.size
		end := e.n.AlignEnd != LocaleOf(p).RTL
		x := a.X0
		if end {
			x = a.X1 - s.W
		}
		y := a.Y1 + e.n.Gap
		if y+s.H > w.size.H && a.Y0-e.n.Gap-s.H >= 0 {
			y = a.Y0 - e.n.Gap - s.H
		}
		x = max(min(x, w.size.W-s.W), 0)
		y = max(min(y, w.size.H-s.H), 0)
		k.Place(paint.Pt(x, y))
		k.Paint(l)
	}
}

// hitAll returns the element under device point p: in the open popups
// first, topmost first, then in the tree.
func (w *Window) hitAll(p paint.Point) *Ctx {
	for i := len(w.popups) - 1; i >= 0; i-- {
		if c := w.popups[i]; c.mounted && len(c.kids) > 1 {
			if h := w.hit(c.kids[1], p); h != nil {
				return h
			}
		}
	}
	return w.hit(w.top, p)
}

// dismissPopups tells the open popups that a press landed on target.
func (w *Window) dismissPopups(target *Ctx) {
	for i := len(w.popups) - 1; i >= 0; i-- {
		c := w.popups[i]
		e, ok := c.el.(*popupElem)
		if !ok || !c.mounted || !e.open || c.contains(target) || e.n.OnDismiss == nil {
			continue
		}
		e.n.OnDismiss()
		w.needBuild = true
	}
}
