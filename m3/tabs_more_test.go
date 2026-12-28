package m3_test

import (
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/mago-ui/mago/m3"
	"github.com/mago-ui/mago/magotest"
	"github.com/mago-ui/mago/paint"
	"github.com/mago-ui/mago/ui"
	"github.com/mago-ui/mago/ui/key"
)

func mid(n *ui.SemNode) paint.Point {
	return paint.Pt((n.Bounds.X0+n.Bounds.X1)/2, (n.Bounds.Y0+n.Bounds.Y1)/2)
}

// Tabs that move: a drag reorders them and Escape cancels it, the keys
// move the selected one, a tab has a menu and a status, and tabs that do
// not fit get a list of all.
func TestTabsMove(t *testing.T) {
	names := []string{"A", "B", "C", "D"}
	sel, ran, width := 0, "", float32(600)
	w := magotest.New(t, page(func() ui.Node {
		tabs := make([]m3.Tab, len(names))
		for i, n := range names {
			tabs[i] = m3.Tab{Label: n, Menu: []m3.MenuItem{{Label: "Duplicate " + n, OnClick: func() { ran = "dup " + n }}}}
		}
		if i := slices.Index(names, "B"); i >= 0 {
			tabs[i].Status = &m3.StatusIndicator{Status: m3.StatusError, Label: "Disconnected"}
		}
		return ui.Box{Width: width, Child: m3.Tabs{Tabs: tabs, Selected: sel, Scrollable: true, Label: "Sessions",
			OnSelect: func(i int) { sel = i },
			OnMove: func(from, to int) {
				n := names[from]
				names = slices.Insert(slices.Delete(names, from, from+1), to, n)
				sel = to
			}}}
	}), magotest.Options{Width: 600, Height: 300})
	order := func() string { return strings.Join(names, "") }

	// A to after C.
	a, c := w.Get(ui.RoleTab, "A"), w.Get(ui.RoleTab, "C")
	w.Drag(mid(a), mid(c).Add(paint.Pt(-10, 0)))
	w.Settle()
	if order() != "BCAD" || sel != 2 {
		t.Errorf("after the drag: %s, selected %d", order(), sel)
	}
	if w.Find(ui.RoleTab, "B").Description != "Disconnected" {
		t.Errorf("B's status: %q", w.Find(ui.RoleTab, "B").Description)
	}

	// The keys move the selected tab, A, back to the start.
	w.Focus(w.Get(ui.RoleTab, "A"))
	w.Press(key.PageUp, key.ModCtrl|key.ModShift)
	w.Press(key.PageUp, key.ModCtrl|key.ModShift)
	w.Press(key.PageUp, key.ModCtrl|key.ModShift) // at the start: nothing
	if order() != "ABCD" || sel != 0 {
		t.Errorf("after the keys: %s, selected %d", order(), sel)
	}

	// A click is no drag.
	w.Click(w.Get(ui.RoleTab, "C"))
	if order() != "ABCD" || sel != 2 {
		t.Errorf("after a click: %s, selected %d", order(), sel)
	}

	// The tab's menu.
	w.ClickAt(mid(w.Get(ui.RoleTab, "D")), ui.ButtonRight)
	w.Settle()
	w.Click(w.Get(ui.RoleMenuItem, "Duplicate D"))
	if ran != "dup D" {
		t.Errorf("the menu ran %q", ran)
	}

	// Many tabs in a narrow row: the list of all of them.
	if w.Find(ui.RoleButton, "All tabs") != nil {
		t.Error("tabs that fit have a list")
	}
	for i := range 8 {
		names = append(names, fmt.Sprintf("Session %d", i))
	}
	width = 400
	w.Invalidate()
	w.Settle()
	w.Click(w.Get(ui.RoleButton, "All tabs"))
	w.Settle()
	w.Press(key.End) // the menu scrolls to the last tab
	w.Press(key.Enter)
	w.Settle()
	if sel != 11 {
		t.Errorf("the list selected %d", sel)
	}
	b, more := w.Get(ui.RoleTab, "Session 7").Bounds, w.Get(ui.RoleButton, "All tabs").Bounds
	if list := w.Get(ui.RoleTabList, "Sessions").Bounds; b.X0 < list.X0 || b.X1 > more.X0+1 {
		t.Errorf("the selected tab is out of view: %v, the list %v, the button %v", b, list, more)
	}
}

// Escape cancels a drag: the tab goes back.
func TestTabsDragCancel(t *testing.T) {
	names := []string{"A", "B", "C"}
	moved := false
	w := magotest.New(t, page(func() ui.Node {
		tabs := make([]m3.Tab, len(names))
		for i, n := range names {
			tabs[i] = m3.Tab{Label: n}
		}
		return m3.Tabs{Tabs: tabs, OnMove: func(int, int) { moved = true }}
	}), magotest.Options{Width: 600, Height: 200})
	a := mid(w.Get(ui.RoleTab, "A"))
	w.Event(ui.PointerEvent{Kind: ui.PointerMove, Pos: a})
	w.Event(ui.PointerEvent{Kind: ui.PointerPress, Pos: a, Button: ui.ButtonLeft, Buttons: ui.ButtonLeft, Clicks: 1})
	w.Event(ui.PointerEvent{Kind: ui.PointerMove, Pos: a.Add(paint.Pt(150, 0)), Buttons: ui.ButtonLeft})
	w.Frame()
	if x := w.Get(ui.RoleTab, "A").Bounds.X0; x < 100 {
		t.Errorf("the dragged tab stays at %v", x)
	}
	w.Press(key.Escape)
	w.Event(ui.PointerEvent{Kind: ui.PointerRelease, Pos: a.Add(paint.Pt(150, 0)), Button: ui.ButtonLeft})
	w.Settle()
	if moved || w.Get(ui.RoleTab, "A").Bounds.X0 > 10 {
		t.Errorf("Escape: moved %v, A at %v", moved, w.Get(ui.RoleTab, "A").Bounds)
	}
}
