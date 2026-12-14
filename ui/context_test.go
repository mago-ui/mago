package ui

import (
	"fmt"
	"slices"
	"testing"

	"github.com/mago-ui/mago/paint"
	"github.com/mago-ui/mago/text"
)

type testTheme struct{ name string }

func TestProvide(t *testing.T) {
	theme := testTheme{"light"}
	var seen []string
	look := func(tag string) Node {
		return Builder(func(cx *Ctx) Node {
			th, ok := Lookup[testTheme](cx)
			seen = append(seen, fmt.Sprintf("%s:%s:%v", tag, th.name, ok))
			return nil
		})
	}
	h := newHarness(t, fn(func() Node {
		return Column(
			look("outside"),
			Provide(theme, Column(
				look("inner"),
				Provide(testTheme{"nested"}, look("nested")),
			)),
		)
	}), 100, 100)
	want := []string{"outside::false", "inner:light:true", "nested:nested:true"}
	if !slices.Equal(seen, want) {
		t.Errorf("first build: %q, want %q", seen, want)
	}

	// A new value reaches readers at the next build.
	seen, theme = nil, testTheme{"dark"}
	h.w.rebuild()
	h.frame()
	want = []string{"outside::false", "inner:dark:true", "nested:nested:true"}
	if !slices.Equal(seen, want) {
		t.Errorf("after the change: %q, want %q", seen, want)
	}
}

func TestNewLocale(t *testing.T) {
	for _, c := range []struct {
		tag  string
		want Locale
	}{
		{"ru_RU.UTF-8", Locale{"ru-RU", false}},
		{"ar-EG", Locale{"ar-EG", true}},
		{"he_IL", Locale{"he-IL", true}},
		{"fa", Locale{"fa", true}},
		{"sr@latin", Locale{"sr", false}},
		{"en-US", Locale{"en-US", false}},
		{"", Locale{}},
	} {
		if got := NewLocale(c.tag); got != c.want {
			t.Errorf("NewLocale(%q) = %+v, want %+v", c.tag, got, c.want)
		}
	}
}

func TestRowRTL(t *testing.T) {
	box := func(w float32) Node { return Box{Width: w, Height: 10} }
	loc := NewLocale("ar")
	h := newHarness(t, fn(func() Node {
		row := Row(box(20), box(30))
		row.Gap = 10
		col := Column(box(40))
		aligned := Box{Width: 100, Height: 10, Align: CenterStart, Child: box(15)}
		return Provide(loc, Column(row, col, aligned))
	}), 200, 100)
	var got []string
	for _, c := range h.find(func(n Node) bool { b, ok := n.(Box); return ok && b.Width > 0 }) {
		r := rect(c)
		got = append(got, fmt.Sprintf("%g,%g", r.X0, r.Y0))
	}
	// The row (60 wide) sits at the right edge and runs from the right;
	// CenterStart in the 100 wide box is its right edge.
	want := []string{"180,0", "140,0", "160,10", "100,20", "185,20"}
	if !slices.Equal(got, want) {
		t.Errorf("RTL boxes at %q, want %q", got, want)
	}

	loc = NewLocale("en")
	h.w.rebuild()
	h.frame()
	got = got[:0]
	for _, c := range h.find(func(n Node) bool { b, ok := n.(Box); return ok && b.Width > 0 }) {
		r := rect(c)
		got = append(got, fmt.Sprintf("%g,%g", r.X0, r.Y0))
	}
	want = []string{"0,0", "30,0", "0,10", "0,20", "0,20"}
	if !slices.Equal(got, want) {
		t.Errorf("LTR boxes at %q, want %q", got, want)
	}
}

func TestDefaultText(t *testing.T) {
	d := DefaultText{Style: text.Style{Size: 20}, Color: paint.Hex(0x112233)}
	h := newHarness(t, fn(func() Node {
		return Column(
			Label("plain"),
			Provide(d, Column(Label("styled"), Text{Text: "own", Color: paint.Hex(0x445566)})),
		)
	}), 300, 200)
	el := func(s string) *textElem {
		return h.find(func(n Node) bool { t, ok := n.(Text); return ok && t.Text == s })[0].el.(*textElem)
	}
	env := h.w.Env()
	if e := el("plain"); e.style.Size != env.TextStyle.Size || e.color != env.TextColor {
		t.Errorf("plain: size %g color %v, want the Env's", e.style.Size, e.color)
	}
	if e := el("styled"); e.style.Size != 20 || e.color != d.Color {
		t.Errorf("styled: size %g color %v", e.style.Size, e.color)
	}
	if e := el("own"); e.style.Size != 20 || e.color != paint.Hex(0x445566) {
		t.Errorf("own: size %g color %v", e.style.Size, e.color)
	}
	_, h0 := el("styled").layout.Size()

	// A bigger default lays the text out again.
	d.Style.Size = 30
	h.w.rebuild()
	h.frame()
	if _, h1 := el("styled").layout.Size(); h1 <= h0 {
		t.Errorf("height %g after a bigger default, was %g", h1, h0)
	}
}

func TestTextInWideBox(t *testing.T) {
	loc := NewLocale("en")
	h := newHarness(t, fn(func() Node {
		col := Column(
			Text{Text: "start"},
			Text{Text: "center", Align: text.Center},
			Text{Text: "right", Align: text.Right},
		)
		col.Cross = Stretch // the texts get the full width
		return Provide(loc, col)
	}), 300, 100)
	check := func(want ...string) {
		t.Helper()
		var got []string
		for _, c := range h.find(func(n Node) bool { _, ok := n.(Text); return ok }) {
			e := c.el.(*textElem)
			w, _ := e.layout.Size()
			// The text's left edge as a share of the room left in the
			// 300 wide element.
			got = append(got, fmt.Sprintf("%.1f", (e.dx+lineLeft(e.layout))/(300-w)))
		}
		if !slices.Equal(got, want) {
			t.Errorf("text placed at %q of the free room, want %q", got, want)
		}
	}
	check("0.0", "0.5", "1.0")
	loc = NewLocale("he")
	h.w.rebuild()
	h.frame()
	check("1.0", "0.5", "1.0")
}
