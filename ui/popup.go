package ui

import (
	"time"

	"github.com/mago-ui/mago/motion"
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
// OnDismiss; the owner closes the popup by setting Open to false. A press
// dismisses only the topmost popup it falls outside of, so a press that
// closes a menu over a dialog leaves the dialog open. When the popup
// closes with the focus inside it, the focus goes back to the anchor.
//
// A Modal popup (a dialog, a sheet) takes all input while open: the rest
// of the window gets no pointer or scroll events, Scrim (if set) dims
// it, and a press outside the content calls OnDismiss. Tab moves only
// among the content's elements, Escape reaches it even with nothing
// focused, the focus moves into the content when it opens and goes back
// to where it was when it closes.
//
// Exit keeps the content on screen that long after Open turns false,
// fading out with the scrim (or, with ExitTo, sliding that far: sheets
// and drawers); it takes no input and holds no focus meanwhile.
// Transform runs M3's container transform: the content grows out of the
// anchor's box when it opens and shrinks back into it as it closes, for
// that long each way. Both are skipped when the system asks for reduced
// motion.
type Popup struct {
	Child, Content Node
	Open           bool
	// MatchWidth makes the content at least as wide as the anchor.
	MatchWidth bool
	AlignEnd   bool
	// Gap is the space between the anchor and the content.
	Gap       float32
	OnDismiss func()
	// Beside keeps the content in the space below the anchor or above it,
	// whichever is larger, so that it never covers the anchor: its height
	// is bounded by that space. Menus that scroll use it.
	Beside bool

	Modal bool
	Scrim paint.Color
	// Place, if set, positions the content instead: it gets the window
	// size, the content size and the anchor's box in window
	// coordinates, and returns the content's top left corner.
	Place func(window, content Size, anchor paint.Rect) paint.Point

	Exit      time.Duration
	ExitTo    paint.Point
	Transform time.Duration
}

// NewElement implements Node.
func (Popup) NewElement() Element { return &popupElem{} }

type popupElem struct {
	n       Popup
	open    bool
	restore *Ctx // where the focus was when a modal popup opened
	// The exit: the content stays (last is its node) from closeAt while
	// closing.
	closing bool
	closeAt time.Duration
	last    Node
	openAt  time.Duration
}

// exitFor returns how long the content stays after closing.
func (e *popupElem) exitFor(cx *Ctx) time.Duration {
	if cx.Env().ReduceMotion {
		return 0
	}
	return max(e.n.Exit, e.n.Transform)
}

func (e *popupElem) Update(cx *Ctx, n Node) {
	np := n.(Popup)
	hadFocus := e.open && len(cx.kids) > 1 && cx.kids[1].FocusWithin()
	before := cx.w.focus // the content may move the focus as it mounts
	e.n = np
	var anchor = np.Child
	if anchor == nil {
		anchor = Box{}
	}
	was := e.open
	switch {
	case np.Open && np.Content != nil:
		cx.SetChildren(anchor, np.Content)
		e.last, e.closing = np.Content, false
		if !was {
			e.openAt = cx.Now()
		}
	case was && e.last != nil && e.exitFor(cx) > 0:
		// Closing: the content stays to fade or slide out.
		e.closing, e.closeAt = true, cx.Now()
		cx.SetChildren(anchor, e.last)
	case e.closing && cx.Now() < e.closeAt+e.exitFor(cx):
		cx.SetChildren(anchor, e.last)
	default:
		e.closing, e.last = false, nil
		cx.SetChildren(anchor)
	}
	e.open = np.Open && np.Content != nil
	switch {
	case e.open && !was && np.Modal:
		e.restore = before
		// The content may have put the focus where it wants it.
		if !cx.kids[1].FocusWithin() && !cx.kids[1].FocusFirst() {
			cx.w.setFocus(nil)
		}
	case !e.open && was && np.Modal:
		if r := e.restore; r != nil && r.mounted && r.focusable && (hadFocus || cx.w.focus == nil) {
			cx.w.setFocus(r)
		}
		e.restore = nil
	case hadFocus && !e.open:
		cx.kids[0].FocusFirst()
	}
	if e.closing && len(cx.kids) > 1 && cx.kids[1].FocusWithin() {
		cx.w.setFocus(nil) // a closing popup holds no focus
	}
}

// topModal returns the topmost open modal popup, or nil.
func (w *Window) topModal() *Ctx {
	for i := len(w.popups) - 1; i >= 0; i-- {
		c := w.popups[i]
		if e, ok := c.el.(*popupElem); ok && c.mounted && e.open && e.n.Modal {
			return c
		}
	}
	return nil
}

func (e *popupElem) Layout(cx *Ctx, c Constraints) Size {
	s := cx.kids[0].Layout(c)
	cx.kids[0].Place(paint.Point{})
	if len(cx.kids) > 1 {
		ws := cx.w.size
		var mw float32
		if e.n.MatchWidth {
			mw = min(s.W, ws.W)
		}
		room := ws
		if e.n.Beside && e.n.Place == nil {
			top := cx.ToWindow(paint.Point{}).Y // where the anchor was last placed
			below, above := ws.H-(top+s.H)-e.n.Gap, top-e.n.Gap
			room.H = min(ws.H, max(below, above, 0))
		}
		cx.kids[1].Layout(Constraints{Min: Size{W: mw}, Max: room})
	}
	return s
}

// Paint paints the anchor; the window paints the content last.
func (e *popupElem) Paint(cx *Ctx, l *paint.List) {
	cx.kids[0].Paint(l)
	if len(cx.kids) > 1 {
		cx.w.popups = append(cx.w.popups, cx)
	}
}

func (e *popupElem) Event(cx *Ctx, ev Event) bool {
	if e.open && e.n.Modal {
		switch ev.(type) {
		case PointerEvent, ScrollEvent:
			return true // the window behind gets nothing
		}
	}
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
		var at paint.Point
		if e.n.Place != nil {
			at = e.n.Place(w.size, s, a)
		} else {
			end := e.n.AlignEnd != LocaleOf(p).RTL
			x := a.X0
			if end {
				x = a.X1 - s.W
			}
			y := a.Y1 + e.n.Gap
			if y+s.H > w.size.H && a.Y0-e.n.Gap-s.H >= 0 {
				y = a.Y0 - e.n.Gap - s.H
			}
			at = paint.Pt(max(min(x, w.size.W-s.W), 0), max(min(y, w.size.H-s.H), 0))
		}
		k.Place(at)
		// How far in it is: 1 when open, down to 0 as it exits; the
		// transform's grow from the anchor.
		in, grow := float32(1), float32(1)
		reduce := p.Env().ReduceMotion
		if e.closing {
			d := e.exitFor(p)
			f := float32(1)
			if d > 0 {
				f = min(float32(w.now-e.closeAt)/float32(d), 1)
			}
			in = 1 - float32(motion.EmphasizedAccelerate.At(float64(f)))
			if e.n.Transform > 0 {
				grow = in
			}
			if f >= 1 {
				p.Rebuild() // the exit is over: unmount the content
			} else {
				p.RedrawAt(w.now + 16*time.Millisecond)
			}
		} else if e.n.Transform > 0 && !reduce {
			f := min(float32(w.now-e.openAt)/float32(e.n.Transform), 1)
			grow = float32(motion.EmphasizedDecelerate.At(float64(f)))
			if f < 1 {
				p.RedrawAt(w.now + 16*time.Millisecond)
			}
		}
		if e.n.Modal && e.n.Scrim != 0 {
			l.FillRect(paint.XYWH(0, 0, w.size.W, w.size.H), paint.Solid(e.n.Scrim.WithAlpha(min(in, grow))))
		}
		switch {
		case grow < 1:
			// The container transform: the content's box runs between
			// the anchor's and its own, clipped to it.
			cur := paint.Rect{
				X0: a.X0 + (at.X-a.X0)*grow, Y0: a.Y0 + (at.Y-a.Y0)*grow,
				X1: a.X1 + (at.X+s.W-a.X1)*grow, Y1: a.Y1 + (at.Y+s.H-a.Y1)*grow,
			}
			sx, sy := cur.W()/max(s.W, 1), cur.H()/max(s.H, 1)
			l.PushTransform(paint.Translate(cur.X0, cur.Y0).Mul(paint.Scale(sx, sy)).Mul(paint.Translate(-at.X, -at.Y)))
			l.PushLayer(min(grow*2, 1)) // the content shows over the first half
			k.Paint(l)
			l.Pop()
			l.Pop()
		case in < 1 && e.n.ExitTo != (paint.Point{}):
			l.PushTransform(paint.Translate(e.n.ExitTo.X*(1-in), e.n.ExitTo.Y*(1-in)))
			k.Paint(l)
			l.Pop()
		case in < 1:
			l.PushLayer(in)
			k.Paint(l)
			l.Pop()
		default:
			k.Paint(l)
		}
	}
}

// hitAll returns the element under device point p: in the open popups
// first, topmost first, then in the tree. Below a modal popup nothing
// is hit: the popup itself takes the point.
func (w *Window) hitAll(p paint.Point) *Ctx {
	for i := len(w.popups) - 1; i >= 0; i-- {
		c := w.popups[i]
		e, ok := c.el.(*popupElem)
		if !ok || !c.mounted || len(c.kids) < 2 || !e.open {
			continue // a closing popup takes no input
		}
		if h := w.hit(c.kids[1], p); h != nil {
			return h
		}
		if e.n.Modal {
			return c
		}
	}
	return w.hit(w.top, p)
}

// dismissPopups tells the open popups that a press landed on target:
// the topmost ones it falls outside of are dismissed, down to the first
// that holds it or the first modal one.
func (w *Window) dismissPopups(target *Ctx) {
	dismissed := false
	for i := len(w.popups) - 1; i >= 0; i-- {
		c := w.popups[i]
		e, ok := c.el.(*popupElem)
		if !ok || !c.mounted || !e.open {
			continue
		}
		inside := c.contains(target)
		if e.n.Modal {
			inside = len(c.kids) > 1 && c.kids[1].contains(target)
		}
		if inside {
			return
		}
		if (!e.n.Modal || !dismissed) && e.n.OnDismiss != nil {
			e.n.OnDismiss()
			w.needBuild = true
			dismissed = true
		}
		if e.n.Modal {
			return
		}
	}
}
