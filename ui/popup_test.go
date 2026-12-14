package ui

import (
	"testing"

	"github.com/mago-ui/mago/ui/key"
)

func TestPopup(t *testing.T) {
	open, picked, under, dismissed := false, "", 0, 0
	var top float32
	h := newHarness(t, fn(func() Node {
		menu := Column(
			button("Один", func() { picked, open = "один", false }),
			button("Два", func() { picked, open = "два", false }),
		)
		col := Column(
			Box{Height: top},
			// The clip would hide the menu if it were painted in place.
			Box{Height: 50, Clip: true, Child: Popup{Open: open, MatchWidth: true, Gap: 4,
				OnDismiss: func() { open = false; dismissed++ },
				Child:     button("Открыть", func() { open = !open }),
				Content:   menu}},
			button("Под меню", func() { under++ }),
		)
		return col
	}), 400, 400)
	anchor := h.find(func(n Node) bool { _, ok := n.(Popup); return ok })[0]
	h.click(center(anchor))
	if !open {
		t.Fatal("not opened")
	}
	h.frame()
	items := h.find(func(n Node) bool { c, ok := n.(Clickable); return ok && c.Content != nil })
	if len(items) != 4 {
		t.Fatalf("%d clickables", len(items))
	}
	two := items[2] // tree order: anchor, the menu's two, the button under
	ar, mr := rect(anchor), rect(two.parent)
	if mr.Y0 != ar.Y1+4 || mr.X0 != ar.X0 || mr.W() < ar.W() {
		t.Errorf("menu at %v for anchor %v", mr, ar)
	}
	// The second item lies over the button below the anchor and outside
	// the clip: the press goes to the menu.
	h.click(center(two))
	if picked != "два" || under != 0 || open {
		t.Errorf("picked %q, under %d, open %v", picked, under, open)
	}

	// A press outside dismisses; Escape too, and the focus goes back.
	h.click(center(anchor))
	h.click(390, 390)
	if open || dismissed != 1 {
		t.Errorf("outside press: open %v, dismissed %d", open, dismissed)
	}
	h.click(center(anchor))
	h.frame()
	h.find(func(n Node) bool { c, ok := n.(Clickable); return ok && c.Content != nil })[1].Focus()
	h.key(key.Escape, 0, 0)
	h.frame()
	if open || dismissed != 2 {
		t.Errorf("Escape: open %v, dismissed %d", open, dismissed)
	}
	if h.w.focus == nil || !anchor.contains(h.w.focus) {
		t.Errorf("focus did not go back to the anchor")
	}

	// Near the bottom the menu opens above.
	top = 330
	h.w.Invalidate()
	h.frame()
	h.click(center(anchor))
	h.frame()
	ar, mr = rect(anchor), rect(h.find(func(n Node) bool { c, ok := n.(Clickable); return ok && c.Content != nil })[1].parent)
	if mr.Y1 != ar.Y0-4 {
		t.Errorf("menu at %v, want above %v", mr, ar)
	}
}
