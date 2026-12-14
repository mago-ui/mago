package ui

import (
	"fmt"
	"slices"
	"strconv"
	"testing"

	"github.com/mago-ui/mago/paint"
)

// rows returns the texts of the rows a list shows, top to bottom, with
// their tops.
func listRows(h *harness) []string {
	var out []string
	for _, c := range h.find(func(n Node) bool { _, ok := n.(Text); return ok }) {
		if r := rect(c); r.Y1 > 0 && r.Y0 < h.w.size.H {
			out = append(out, fmt.Sprintf("%s@%g", c.node.(Text).Text, r.Y0))
		}
	}
	return out
}

func (h *harness) wheel(dy float32) {
	h.w.Event(ScrollEvent{Pos: paint.Pt(10, 10), Delta: paint.Pt(0, dy)})
	h.frame()
}

func TestListFixed(t *testing.T) {
	const n = 1_000_000
	builds := 0
	h := newHarness(t, fn(func() Node {
		return List{Count: n, ItemHeight: 20, Item: func(i int) Node {
			builds++
			return Label(fmt.Sprintf("%d", i))
		}}
	}), 200, 100)
	if got := listRows(h); !slices.Equal(got, []string{"0@0", "1@20", "2@40", "3@60", "4@80"}) {
		t.Errorf("first screen %q", got)
	}
	if builds > 10 {
		t.Errorf("%d items built for a screen of 5", builds)
	}
	v := h.find(func(n Node) bool { _, ok := n.(List); return ok })[0]
	if len(v.kids) != 5 {
		t.Errorf("%d rows mounted", len(v.kids))
	}

	h.wheel(-50) // at the top already: the wheel goes to the parent
	h.wheel(30)
	if got := listRows(h)[0]; got != "1@-10" {
		t.Errorf("after 30 px the top row is %q", got)
	}
	builds = 0
	h.wheel(500_000 * 20) // far down: jumps, builds only what shows
	if got := listRows(h)[0]; got != "500001@-10" {
		t.Errorf("after a jump the top row is %q", got)
	}
	if builds > 15 { // the rows in view are built again after the event
		t.Errorf("%d items built for a jump", builds)
	}
	h.wheel(1e9) // past the end: the last row at the bottom
	got := listRows(h)
	if last := got[len(got)-1]; last != fmt.Sprintf("%d@80", n-1) {
		t.Errorf("the last row is %q at the end", last)
	}
	if h.w.Event(ScrollEvent{Pos: paint.Pt(10, 10), Delta: paint.Pt(0, 10)}); listRows(h)[0] != got[0] {
		t.Error("scrolled past the end")
	}
	h.wheel(-1e9)
	if got := listRows(h)[0]; got != "0@0" {
		t.Errorf("back at the top the first row is %q", got)
	}
}

func TestListMeasured(t *testing.T) {
	height := func(i int) float32 { return float32(10 + i%3*15) } // 10, 25, 40
	h := newHarness(t, fn(func() Node {
		return List{Count: 30, Gap: 2, Item: func(i int) Node {
			return Sized(0, height(i), Label(fmt.Sprint(i)))
		}}
	}), 200, 100)
	want := []string{"0@0", "1@12", "2@39", "3@81", "4@93"}
	if got := listRows(h); !slices.Equal(got, want) {
		t.Errorf("first screen %q, want %q", got, want)
	}
	// Small steps down to the end, then up: rows stay where they were.
	for range 100 {
		h.wheel(13)
	}
	got := listRows(h)
	if last := got[len(got)-1]; last != "29@60" { // 29 is 40 tall, at the bottom
		t.Errorf("at the end: %q", got)
	}
	for range 200 {
		h.wheel(-7)
	}
	if got := listRows(h); !slices.Equal(got, want) {
		t.Errorf("back at the top %q, want %q", got, want)
	}
}

func TestListKeysAndUpdate(t *testing.T) {
	items := []string{"a", "b", "c"}
	probeMounts = 0
	h := newHarness(t, fn(func() Node {
		return List{Count: len(items), ItemHeight: 20,
			Key: func(i int) any { return items[i] },
			Item: func(i int) Node {
				return Row(probe{int(items[i][0])}, Label(items[i]))
			}}
	}), 200, 100)
	if probeMounts != 3 {
		t.Fatalf("%d mounts", probeMounts)
	}
	items = append([]string{"z"}, items...)
	h.w.rebuild()
	h.frame()
	if probeMounts != 4 {
		t.Errorf("%d mounts after inserting one keyed item, want 4", probeMounts)
	}
	if got := listRows(h); !slices.Equal(got, []string{"z@0", "a@20", "b@40", "c@60"}) {
		t.Errorf("rows %q", got)
	}
	items = items[:1]
	h.w.rebuild()
	h.frame()
	if got := listRows(h); !slices.Equal(got, []string{"z@0"}) {
		t.Errorf("rows after removing %q", got)
	}
}

func TestGrid(t *testing.T) {
	h := newHarness(t, fn(func() Node {
		return Grid{Count: 7, MinItemWidth: 60, Gap: 10, RowHeight: 30, Item: func(i int) Node {
			return Label(fmt.Sprint(i))
		}}
	}), 200, 100)
	cells := func() []string {
		var out []string
		for _, c := range h.find(func(n Node) bool { _, ok := n.(Text); return ok }) {
			r := rect(c)
			out = append(out, fmt.Sprintf("%s@%g,%g", c.node.(Text).Text, r.X0, r.Y0))
		}
		return out
	}
	// 200 px fit 3 columns of at least 60 with gaps of 10.
	want := []string{"0@0,0", "1@70,0", "2@140,0", "3@0,40", "4@70,40", "5@140,40", "6@0,80"}
	if got := cells(); !slices.Equal(got, want) {
		t.Errorf("cells %q, want %q", got, want)
	}
	h.w.Resize(Size{130, 100}, 1)
	h.frame()
	want = []string{"0@0,0", "1@70,0", "2@0,40", "3@70,40", "4@0,80", "5@70,80"}
	if got := cells(); !slices.Equal(got[:len(want)], want) {
		t.Errorf("cells at 130 px %q, want %q", got, want)
	}
}

func TestListKeepsFocus(t *testing.T) {
	texts := make([]string, 100)
	h := newHarness(t, fn(func() Node {
		return List{Count: 100, ItemHeight: 30, Item: func(i int) Node { return TextInput{Value: &texts[i]} }}
	}), 200, 100)
	h.click(50, 10)
	h.wheel(1000)
	h.typeText("x")
	if texts[0] != "x" {
		t.Errorf("typing after scrolling the focused row away: %q", texts[0])
	}
	h.wheel(-1000)
	h.typeText("y")
	if texts[0] != "xy" {
		t.Errorf("typing after scrolling back: %q", texts[0])
	}
}

func BenchmarkListUpdate1M(b *testing.B) {
	const n = 1_000_000
	labels := make([]string, n)
	for i := range labels {
		labels[i] = fmt.Sprintf("строка %d", i)
	}
	h := newHarness(b, fn(func() Node {
		return List{Count: n, ItemHeight: 24, Item: func(i int) Node { return Label(labels[i]) }}
	}), 400, 800)
	h.wheel(n / 2 * 24)
	b.ResetTimer()
	for i := range b.N {
		labels[n/2+5] = fmt.Sprintf("изменено %d", i)
		h.w.rebuild()
		h.frame()
	}
}

func TestListScroller(t *testing.T) {
	var s ListScroller
	fixed := true
	h := newHarness(t, fn(func() Node {
		l := List{Count: 1000, Scroller: &s, Item: func(i int) Node {
			return Box{Height: 20 + float32(i%3)*10, Child: Text{Text: "строка " + strconv.Itoa(i)}}
		}}
		if fixed {
			l.ItemHeight = 20
		}
		return l
	}), 200, 100)
	shown := func(i int) bool {
		want := "строка " + strconv.Itoa(i)
		for _, c := range h.find(func(n Node) bool { t, ok := n.(Text); return ok && t.Text == want }) {
			r := rect(c)
			if r.Y0 >= 0 && r.Y1 <= 100 {
				return true
			}
		}
		return false
	}
	for _, fx := range []bool{true, false} {
		fixed = fx
		h.w.Invalidate()
		h.frame()
		s.Reveal(500)
		h.frame()
		if !shown(500) {
			t.Errorf("fixed %v: row 500 not in view after Reveal", fx)
		}
		s.Reveal(503) // a little further: scrolls just enough
		h.frame()
		if !shown(503) || !shown(502) {
			t.Errorf("fixed %v: rows 502 and 503 not both in view", fx)
		}
		s.Reveal(10)
		h.frame()
		if !shown(10) {
			t.Errorf("fixed %v: row 10 not in view", fx)
		}
		s.ScrollBy(-1000)
		h.frame()
		if !shown(0) {
			t.Errorf("fixed %v: ScrollBy did not reach the top", fx)
		}
	}
}
