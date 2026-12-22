package m3_test

import (
	"fmt"
	"testing"

	"github.com/mago-ui/mago/m3"
	"github.com/mago-ui/mago/paint"
	"github.com/mago-ui/mago/ui"
	"github.com/mago-ui/mago/ui/key"
)

// inWindow reports whether n is drawn and inside a window of height h.
func inWindow(n *ui.SemNode, h float32) bool {
	return n != nil && !n.Offscreen && n.Bounds.Y0 >= 0 && n.Bounds.Y1 <= h
}

// A dropdown of more options than the window holds: the menu fits, the
// arrows and the wheel reach every item, and the last one can be chosen.
func TestLongMenu(t *testing.T) {
	var opts []m3.Option[int]
	for i := range 40 {
		opts = append(opts, m3.Option[int]{Value: i, Label: fmt.Sprint("Item ", i)})
	}
	picked := -1
	w := newWinIn(t, "en", fn(func() ui.Node {
		return ui.Pad(ui.All(16), m3.Dropdown[int]{Label: "Pick", Options: opts, Value: max(picked, 0), OnChange: func(v int) { picked = v }})
	}), 400, 400, false)
	w.click(center(w.find(ui.RoleComboBox, "Pick")))
	w.settle()
	if m := w.find(ui.RoleMenu, ""); m == nil || m.Bounds.Y0 < 0 || m.Bounds.Y1 > 400 {
		t.Fatalf("the menu %v, in a window 400 tall", m)
	}
	if !inWindow(w.find(ui.RoleMenuItem, "Item 0"), 400) || inWindow(w.find(ui.RoleMenuItem, "Item 39"), 400) {
		t.Fatal("the menu does not start at its first item")
	}
	w.key(key.End)
	w.settle()
	last := w.find(ui.RoleMenuItem, "Item 39")
	if !inWindow(last, 400) {
		t.Fatalf("End did not bring the last item into view: %v", last)
	}
	w.key(key.Home)
	w.settle()
	if !inWindow(w.find(ui.RoleMenuItem, "Item 0"), 400) {
		t.Fatal("Home did not scroll back")
	}
	// The wheel, then a click on the last item.
	m := w.find(ui.RoleMenu, "")
	w.Event(ui.ScrollEvent{Pos: paint.Pt(center(m)), Delta: paint.Pt(0, 4000), Time: w.now})
	w.settle()
	last = w.find(ui.RoleMenuItem, "Item 39")
	if !inWindow(last, 400) {
		t.Fatalf("the wheel did not reach the last item: %v", last)
	}
	w.click(center(last))
	w.settle()
	if picked != 39 {
		t.Errorf("picked %d", picked)
	}
	// It opens on the chosen item, in view.
	w.click(center(w.find(ui.RoleComboBox, "Pick")))
	w.settle()
	if n := w.find(ui.RoleMenuItem, "Item 39"); !inWindow(n, 400) {
		t.Errorf("the menu does not open on the chosen item: %v, focus %v", n, w.focused())
	}
}

// A dialog taller than the window keeps its headline and actions in it,
// and scrolls the content between them, after the focus too.
func TestLongDialog(t *testing.T) {
	lines := 40
	var field string
	w := newWinIn(t, "en", fn(func() ui.Node {
		var col []ui.Node
		for i := range lines {
			col = append(col, m3.Text{Text: fmt.Sprint("Line ", i)})
		}
		col = append(col, m3.TextField{Label: "Note", Value: &field})
		return m3.Dialog{Open: true, Headline: "Terms", Content: ui.Column(col...),
			Actions: []ui.Node{m3.Button{Label: "Accept", OnClick: func() {}}}}
	}), 500, 400, false)
	w.settle()
	if h, ok := w.find(ui.RoleDialog, "Terms"), w.find(ui.RoleButton, "Accept"); !inWindow(h, 400) || !inWindow(ok, 400) {
		t.Fatalf("dialog %v, button %v in a window 400 tall", h, ok)
	}
	// The focus goes to the field at the end of the content as the
	// dialog opens, and the field comes into view; the actions stay.
	if f := w.focused(); f == nil || f.Label != "Note" || !inWindow(f, 400) {
		t.Errorf("the dialog opened with the focus on %v", f)
	}
	if !inWindow(w.find(ui.RoleButton, "Accept"), 400) {
		t.Error("the actions scrolled away")
	}
	// Tab goes to the button and back.
	w.key(key.Tab)
	w.Event(ui.KeyEvent{Key: key.Tab, Mods: key.ModShift, Pressed: true, Time: w.now})
	w.Event(ui.KeyEvent{Key: key.Tab, Mods: key.ModShift, Time: w.now})
	w.settle()
	if f := w.focused(); f == nil || f.Label != "Note" || !inWindow(f, 400) {
		t.Errorf("Shift+Tab focused %v", f)
	}
	// The wheel scrolls the content back to its start, under the headline.
	head := w.find(ui.RoleDialog, "Terms").Bounds.Y0
	if l := w.find(ui.RoleNone, "Line 0"); l != nil && !l.Offscreen && l.Bounds.Y0 > head+60 {
		t.Fatalf("the content did not scroll to the field: Line 0 at %v", l.Bounds)
	}
	w.Event(ui.ScrollEvent{Pos: paint.Pt(center(w.find(ui.RoleDialog, "Terms"))), Delta: paint.Pt(0, -4000), Time: w.now})
	w.settle()
	if l := w.find(ui.RoleNone, "Line 0"); !inWindow(l, 400) {
		t.Errorf("the wheel did not scroll back: %v", l)
	}

	// A short dialog is as tall as its content.
	lines = 1
	w.Invalidate()
	w.settle()
	if d := w.find(ui.RoleDialog, "Terms"); d.Bounds.Y1-d.Bounds.Y0 > 260 {
		t.Errorf("a short dialog is %v tall", d.Bounds.Y1-d.Bounds.Y0)
	}
}

// ui.Scroll brings what takes the focus into view; Fit makes it only as
// tall as its child.
func TestScrollFollowsFocus(t *testing.T) {
	fields := make([]string, 12)
	w := newWinIn(t, "en", fn(func() ui.Node {
		var col []ui.Node
		for i := range fields {
			col = append(col, m3.TextField{Label: fmt.Sprint("Field ", i), Value: &fields[i]})
		}
		c := ui.Column(col...)
		c.Gap = 8
		return ui.Column(ui.Box{Height: 300, Child: ui.Scroll{Child: c}}, ui.Scroll{Fit: true, Child: m3.Text{Text: "After"}})
	}), 400, 400, false)
	for i := range fields {
		w.key(key.Tab)
		w.settle()
		if f := w.focused(); f == nil || f.Label != fmt.Sprint("Field ", i) || f.Bounds.Y0 < 0 || f.Bounds.Y1 > 300 {
			t.Fatalf("Tab %d focused %v", i+1, f)
		}
	}
	w.Event(ui.KeyEvent{Key: key.Tab, Mods: key.ModShift, Pressed: true, Time: w.now})
	w.Event(ui.KeyEvent{Key: key.Tab, Mods: key.ModShift, Time: w.now})
	w.settle()
	if f := w.focused(); f == nil || f.Bounds.Y0 < 0 {
		t.Errorf("Shift+Tab focused %v", f)
	}
	if a := w.find(ui.RoleNone, "After"); a == nil || a.Bounds.Y0 > 330 {
		t.Errorf("a fitting Scroll filled the space: %v", a)
	}
}
