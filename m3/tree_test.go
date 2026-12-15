package m3_test

import (
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/mago-ui/mago/m3"
	"github.com/mago-ui/mago/m3/icons"
	"github.com/mago-ui/mago/paint"
	"github.com/mago-ui/mago/theme"
	"github.com/mago-ui/mago/ui"
	"github.com/mago-ui/mago/ui/key"
)

// treeApp is a small tree:
//
//	a
//	  a1
//	  a2
//	    a21
//	b
//	  b1
//	c
type treeApp struct {
	kids      map[string][]string
	open      map[string]bool
	sel       string
	activated []string
	drops     []string
	rtl       bool
	roots     []string
}

func newTreeApp() *treeApp {
	return &treeApp{
		roots: []string{"a", "b", "c"},
		kids:  map[string][]string{"a": {"a1", "a2"}, "a2": {"a21"}, "b": {"b1"}},
		open:  map[string]bool{"a": true},
		sel:   "a",
	}
}

func (a *treeApp) Build() ui.Node {
	return ui.Provide(ui.Locale{RTL: a.rtl}, m3.Tree[string]{
		Label: "Дерево", Roots: a.roots, Selected: a.sel,
		Children: func(k string) []string { return a.kids[k] },
		Item: func(k string) m3.TreeItem {
			return m3.TreeItem{Label: strings.ToUpper(k[:1]) + k[1:], Icon: icons.Folder, Count: len(a.kids[k])}
		},
		Expanded:   func(k string) bool { return a.open[k] },
		OnExpand:   func(k string, o bool) { a.open[k] = o },
		OnSelect:   func(k string) { a.sel = k },
		OnActivate: func(k string) { a.activated = append(a.activated, k) },
		CanDrop:    func(drag, target string, pos m3.DropPos) bool { return target != "c" },
		OnDrop: func(drag, target string, pos m3.DropPos) {
			a.drops = append(a.drops, fmt.Sprintf("%s %s %d", drag, target, pos))
		},
	})
}

func items(w *win) []string {
	var out []string
	tr := w.find(ui.RoleTree, "Дерево")
	for _, n := range tr.Children[0].Children { // tree > list > items
		out = append(out, n.Label)
	}
	return out
}

func TestTree(t *testing.T) {
	a := newTreeApp()
	w := newWin(t, a, 400, 400, false)
	tree := w.Semantics()
	if got := items(w); !slices.Equal(got, []string{"A", "A1", "A2", "B", "C"}) {
		t.Fatalf("rows %v\n%s", got, tree)
	}
	s := tree.String()
	for _, want := range []string{`treeitem "A" level=1 expanded selected`, `treeitem "A2" level=2 collapsed`,
		`treeitem "A1" level=2`, `treeitem "C" level=1`} {
		if !strings.Contains(s, want) {
			t.Errorf("no %s in\n%s", want, s)
		}
	}
	a2 := tree.Find(ui.RoleTreeItem, "A2")
	if a2.Bounds.H() != 48 || a2.Bounds.Y0 != 96 { // 48 dp rows at density 0
		t.Errorf("row A2 at %v", a2.Bounds)
	}
	// A click on the arrow opens; on the row it selects.
	w.click(a2.Bounds.X0+8+20+12, (a2.Bounds.Y0+a2.Bounds.Y1)/2)
	if !a.open["a2"] || a.sel != "a2" {
		t.Errorf("arrow click: open %v, selected %q", a.open["a2"], a.sel)
	}
	w.click(center(w.find(ui.RoleTreeItem, "B")))
	if a.sel != "b" || a.open["b"] {
		t.Errorf("row click: selected %q, open %v", a.sel, a.open["b"])
	}
	// A double click activates.
	w.now += time.Second
	x, y := center(w.find(ui.RoleTreeItem, "C"))
	w.click(x, y)
	w.click(x, y)
	if !slices.Equal(a.activated, []string{"c"}) {
		t.Errorf("activated %v", a.activated)
	}
}

func TestTreeKeys(t *testing.T) {
	a := newTreeApp()
	w := newWin(t, a, 400, 400, false)
	w.tab()
	if f := w.focused(); f == nil || f.Role != ui.RoleTree {
		t.Fatalf("focus on %v", f)
	}
	steps := []struct {
		k    key.Code
		sel  string
		open []string
	}{
		{key.Down, "a1", []string{"a"}},
		{key.Down, "a2", []string{"a"}},
		{key.Right, "a2", []string{"a", "a2"}},  // opens
		{key.Right, "a21", []string{"a", "a2"}}, // into the first child
		{key.Left, "a2", []string{"a", "a2"}},   // to the parent
		{key.Left, "a2", []string{"a"}},         // closes
		{key.Left, "a", []string{"a"}},          // to the parent
		{key.End, "c", []string{"a"}},           //
		{key.Home, "a", []string{"a"}},          //
		{key.Left, "a", nil},                    // closes the top
		{key.Down, "b", nil},                    //
		{key.Enter, "b", nil},                   // activates
	}
	for i, s := range steps {
		w.key(s.k)
		var open []string
		for k, o := range a.open {
			if o {
				open = append(open, k)
			}
		}
		slices.Sort(open)
		if a.sel != s.sel || !slices.Equal(open, s.open) {
			t.Fatalf("step %d (%v): selected %q, open %v; want %q, %v", i, s.k, a.sel, open, s.sel, s.open)
		}
	}
	if !slices.Equal(a.activated, []string{"b"}) {
		t.Errorf("activated %v", a.activated)
	}
	// Typing jumps to labels.
	w.Event(ui.TextEvent{Text: "c"})
	w.frame()
	if a.sel != "c" {
		t.Errorf("typing c selected %q", a.sel)
	}
	w.now += 2 * time.Second
	w.frame() // the window's clock moves with frames and pointer and key events
	w.Event(ui.TextEvent{Text: "a"})
	w.frame()
	if a.sel != "a" {
		t.Errorf("typing a selected %q", a.sel)
	}
}

func TestTreeRTL(t *testing.T) {
	a := newTreeApp()
	a.rtl, a.sel = true, "a2"
	w := newWin(t, a, 400, 400, false)
	w.tab()
	w.key(key.Left) // opens in a right-to-left tree
	if !a.open["a2"] {
		t.Error("Left did not open in RTL")
	}
	r := w.find(ui.RoleTreeItem, "A2").Bounds
	w.click(r.X1-8-20-12, (r.Y0+r.Y1)/2) // the arrow, at the right
	if a.open["a2"] {
		t.Error("the arrow at the right did not close")
	}
}

func TestTreeLong(t *testing.T) {
	a := newTreeApp()
	a.roots = nil
	for i := range 3000 {
		a.roots = append(a.roots, fmt.Sprintf("n%04d", i))
	}
	a.sel = "n0000"
	w := newWin(t, a, 400, 400, false)
	if n := len(items(w)); n > 12 {
		t.Errorf("%d rows built for 3000", n)
	}
	w.tab()
	w.key(key.End)
	w.frame()
	if r := w.find(ui.RoleTreeItem, "N2999"); a.sel != "n2999" || r == nil || r.Offscreen || r.Bounds.Y1 > 400 {
		t.Errorf("End: selected %q, row %v", a.sel, r)
	}
	w.key(key.PageUp)
	w.frame()
	if r := w.find(ui.RoleTreeItem, strings.ToUpper(a.sel[:1])+a.sel[1:]); r == nil || r.Bounds.Y0 < 0 {
		t.Errorf("PageUp to %q out of view: %v", a.sel, r)
	}
}

func (w *win) drag(from, to paint.Point) {
	w.press(from.X, from.Y)
	for i := 1; i <= 4; i++ {
		f := float32(i) / 4
		w.Event(ui.PointerEvent{Kind: ui.PointerMove, Pos: paint.Pt(from.X+(to.X-from.X)*f, from.Y+(to.Y-from.Y)*f),
			Buttons: ui.ButtonLeft, Time: w.now})
		w.frame()
	}
}

func (w *win) release(p paint.Point) {
	w.Event(ui.PointerEvent{Kind: ui.PointerRelease, Pos: p, Button: ui.ButtonLeft, Time: w.now})
	w.frame()
}

func TestTreeDrop(t *testing.T) {
	a := newTreeApp()
	w := newWin(t, a, 400, 400, false)
	row := func(label string) paint.Rect { return w.find(ui.RoleTreeItem, label).Bounds }
	at := func(label string, f float32) paint.Point {
		r := row(label)
		return paint.Pt(r.X0+200, r.Y0+r.H()*f)
	}
	cases := []struct {
		drag, target string
		f            float32
		want         string
	}{
		{"A1", "B", 0.1, "a1 b 0"}, // before
		{"A1", "B", 0.5, "a1 b 1"}, // into: B has children
		{"A1", "B", 0.9, "a1 b 2"}, // after
		{"B", "A1", 0.4, "b a1 0"}, // a leaf has no inside: before
		{"B", "A1", 0.6, "b a1 2"}, // ...or after
		{"A", "A2", 0.5, ""},       // not into its own descendant
		{"A1", "C", 0.5, ""},       // CanDrop refuses
	}
	for _, c := range cases {
		a.drops = nil
		w.now += time.Second // not a double click
		from, to := at(c.drag, 0.5), at(c.target, c.f)
		w.drag(from, to)
		w.release(to)
		got := ""
		if len(a.drops) > 0 {
			got = a.drops[0]
		}
		if got != c.want {
			t.Errorf("%s onto %s at %g: dropped %q, want %q", c.drag, c.target, c.f, got, c.want)
		}
	}
	// Escape cancels.
	a.drops = nil
	w.drag(at("A1", 0.5), at("B", 0.5))
	w.key(key.Escape)
	w.release(at("B", 0.5))
	if len(a.drops) != 0 {
		t.Errorf("dropped after Escape: %v", a.drops)
	}
}

func TestTreeDragging(t *testing.T) {
	a := newTreeApp()
	a.open["a2"] = true
	root := fn(func() ui.Node {
		th := theme.Default(false)
		return theme.Provide(th, ui.Box{Width: ui.Inf, Height: ui.Inf, Color: th.Colors.Surface, Child: a.Build()})
	})
	w := newWin(t, root, 360, 300, false)
	r := func(label string) paint.Rect { return w.find(ui.RoleTreeItem, label).Bounds }
	a1, b := r("A1"), r("B")
	w.drag(paint.Pt(a1.X0+120, (a1.Y0+a1.Y1)/2), paint.Pt(b.X0+140, b.Y0+b.H()/2))
	snapshot(t, "tree-dragging", render(w.frame(), 360, 300))
	w.release(paint.Pt(b.X0+140, b.Y0+b.H()/2))
	if !slices.Equal(a.drops, []string{"a1 b 1"}) {
		t.Errorf("drops %v", a.drops)
	}
}
