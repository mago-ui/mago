package ui

import "testing"

func TestWrap(t *testing.T) {
	rtl := false
	box := func(w, h float32) Node { return Box{Width: w, Height: h} }
	h := newHarness(t, fn(func() Node {
		return Provide(Locale{RTL: rtl}, Column(Box{Width: 100, Child: Wrap{Gap: 10, LineGap: 5,
			Children: []Node{box(40, 20), box(40, 10), box(30, 20), box(100, 30)}}}))
	}), 300, 300)
	ks := h.find(func(n Node) bool { b, ok := n.(Box); return ok && b.Width < 100 && b.Width > 0 })
	ks = append(ks, h.find(func(n Node) bool { b, ok := n.(Box); return ok && b.Height == 30 })...)
	want := [][2]float32{{0, 0}, {50, 5}, {0, 25}, {0, 50}} // the 10 tall box centered on its line
	for i, k := range ks {
		if r := rect(k); r.X0 != want[i][0] || r.Y0 != want[i][1] {
			t.Errorf("child %d at %v, want %v", i, r, want[i])
		}
	}
	if s := h.find(func(n Node) bool { _, ok := n.(Wrap); return ok })[0].Size(); s != (Size{100, 80}) {
		t.Errorf("size %v", s)
	}
	rtl = true
	h.w.Invalidate()
	h.frame()
	wrap := rect(h.find(func(n Node) bool { _, ok := n.(Wrap); return ok })[0])
	if r := rect(ks[0]); r.X0-wrap.X0 != 60 {
		t.Errorf("RTL: first child at %v, want at the right", r)
	}
}
