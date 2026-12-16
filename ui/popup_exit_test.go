package ui

import (
	"testing"
	"time"

	"github.com/mago-ui/mago/paint"
)

// popupApp is an anchor at the top left and, under where its popup
// shows, a button the popup covers while open.
type popupApp struct {
	open  bool
	under int
	p     Popup
}

func (a *popupApp) Build() Node {
	p := a.p
	p.Open = a.open
	p.Child = Box{Width: 100, Height: 40}
	p.Content = Box{Width: 200, Height: 100, Color: paint.Hex(0x336699), Child: button("Внутри", func() {})}
	return Stack{Children: []Node{
		Column(p),
		Pad(Insets{Top: 60}, button("Под окном", func() { a.under++ })),
	}}
}

func (h *harness) contentRect() (paint.Rect, bool) {
	for _, c := range h.find(func(n Node) bool { b, ok := n.(Box); return ok && b.Color == paint.Hex(0x336699) }) {
		return rect(c), true
	}
	return paint.Rect{}, false
}

func (h *harness) advance(d time.Duration) {
	h.now += d - 16*time.Millisecond
	h.frame()
}

func TestPopupExit(t *testing.T) {
	a := &popupApp{open: true, p: Popup{Exit: 150 * time.Millisecond}}
	h := newHarness(t, a, 400, 300)
	h.frame()
	if _, ok := h.contentRect(); !ok {
		t.Fatal("not open")
	}
	under := h.find(func(n Node) bool { c, ok := n.(Clickable); return ok && c.Content != nil })
	ux, uy := center(under[len(under)-1])
	a.open = false
	h.w.Invalidate()
	h.frame()
	// Closing: still painted, but takes no input and has no semantics.
	if _, ok := h.contentRect(); !ok {
		t.Fatal("the content went at once")
	}
	if h.w.Semantics().Find(RoleButton, "Внутри") != nil {
		t.Error("closing content is still in the semantics tree")
	}
	h.click(ux, uy)
	if a.under != 1 {
		t.Errorf("the press went to the closing popup: %d clicks under it", a.under)
	}
	// Fading: a layer below full opacity.
	found := false
	l, _ := h.w.Frame(h.now)
	for i := range l.Len() {
		if op := l.Op(i); op.Kind == paint.OpLayer && op.Opacity < 1 {
			found = true
		}
	}
	if !found {
		t.Error("no fading layer while closing")
	}
	h.advance(200 * time.Millisecond)
	h.frame()
	if _, ok := h.contentRect(); ok {
		t.Error("the content stays after its exit")
	}
}

func TestPopupExitSlides(t *testing.T) {
	a := &popupApp{open: true, p: Popup{Exit: 200 * time.Millisecond, ExitTo: paint.Pt(300, 0)}}
	h := newHarness(t, a, 400, 300)
	h.frame()
	r0, _ := h.contentRect()
	a.open = false
	h.w.Invalidate()
	h.frame()
	h.advance(100 * time.Millisecond)
	r1, ok := h.contentRect()
	if !ok || r1.X0 <= r0.X0 || r1.Y0 != r0.Y0 {
		t.Errorf("mid-exit at %v, from %v: not sliding to the right", r1, r0)
	}
}

func TestPopupTransform(t *testing.T) {
	a := &popupApp{p: Popup{Transform: 300 * time.Millisecond}}
	h := newHarness(t, a, 400, 300)
	a.open = true
	h.w.Invalidate()
	h.frame()
	// At the start the content fills the anchor's box (100×40 at the
	// top left); at the end its own (200×100 under the anchor).
	r, _ := h.contentRect()
	if r.W() > 110 || r.H() > 45 || r.X0 > 2 || r.Y0 > 2 {
		t.Errorf("at the start of the transform the content is at %v, want about the anchor's box", r)
	}
	h.advance(400 * time.Millisecond)
	h.frame()
	r, _ = h.contentRect()
	if r.W() != 200 || r.H() != 100 || r.Y0 != 40 {
		t.Errorf("after the transform the content is at %v", r)
	}
	// Closing shrinks it back toward the anchor.
	a.open = false
	h.w.Invalidate()
	h.frame()
	h.advance(200 * time.Millisecond)
	r2, ok := h.contentRect()
	if !ok || r2.W() >= 200 {
		t.Errorf("closing: the content at %v does not shrink", r2)
	}
	h.advance(200 * time.Millisecond)
	h.frame()
	if _, ok := h.contentRect(); ok {
		t.Error("the content stays after the transform back")
	}
}

func TestPopupReducedMotion(t *testing.T) {
	a := &popupApp{open: true, p: Popup{Exit: 150 * time.Millisecond, Transform: 300 * time.Millisecond}}
	h := newHarness(t, a, 400, 300)
	h.w.Env().ReduceMotion = true
	h.frame()
	a.open = false
	h.w.Invalidate()
	h.frame()
	if _, ok := h.contentRect(); ok {
		t.Error("with reduced motion the popup lingers")
	}
}
