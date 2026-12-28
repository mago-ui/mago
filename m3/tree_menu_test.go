package m3_test

import (
	"testing"

	"github.com/mago-ui/mago/m3"
	"github.com/mago-ui/mago/magotest"
	"github.com/mago-ui/mago/paint"
	"github.com/mago-ui/mago/ui"
	"github.com/mago-ui/mago/ui/key"
)

// The tree's context menus: a right click selects the row and opens its
// menu at the pointer; below the rows opens the empty menu; the Menu key
// and Shift+F10 open the selected row's at the row.
func TestTreeMenu(t *testing.T) {
	sel, ran := "a", ""
	withMenu := true
	w := magotest.New(t, page(func() ui.Node {
		tr := m3.Tree[string]{Label: "Files", Roots: []string{"a", "b", "c"}, Selected: sel,
			Item:     func(k string) m3.TreeItem { return m3.TreeItem{Label: "Item " + k} },
			OnSelect: func(k string) { sel = k }}
		if withMenu {
			tr.Menu = func(k string) []m3.MenuItem {
				return []m3.MenuItem{
					{Label: "Open " + k, OnClick: func() { ran = "open " + k }},
					{Label: "Delete", Divider: true, OnClick: func() { ran = "delete " + k }},
				}
			}
			tr.EmptyMenu = []m3.MenuItem{{Label: "New folder", OnClick: func() { ran = "new" }}}
		}
		return ui.Box{Width: 300, Height: 400, Child: tr}
	}), magotest.Options{Width: 300, Height: 400})
	right := func(p paint.Point) {
		t.Helper()
		w.ClickAt(p, ui.ButtonRight)
		w.Settle()
	}
	mid := func(n *ui.SemNode) paint.Point {
		return paint.Pt((n.Bounds.X0+n.Bounds.X1)/2, (n.Bounds.Y0+n.Bounds.Y1)/2)
	}

	right(mid(w.Get(ui.RoleTreeItem, "Item b")))
	if sel != "b" {
		t.Errorf("a right click selected %q", sel)
	}
	if w.Find(ui.RoleMenuItem, "Open b") == nil || w.Find(ui.RoleMenuItem, "New folder") != nil {
		t.Fatalf("the menu of b:\n%s", w.Semantics())
	}
	w.Click(w.Get(ui.RoleMenuItem, "Open b"))
	w.Settle()
	if ran != "open b" {
		t.Errorf("ran %q", ran)
	}

	// Below the rows: the empty menu.
	last := w.Get(ui.RoleTreeItem, "Item c").Bounds
	right(paint.Pt(150, last.Y1+60))
	if w.Find(ui.RoleMenuItem, "New folder") == nil || w.Find(ui.RoleMenuItem, "Delete") != nil {
		t.Fatalf("the empty menu:\n%s", w.Semantics())
	}
	w.Press(key.Escape)
	w.Settle()

	// The keys: the selected row's menu, at the row.
	w.Press(key.Down) // b to c
	w.Press(key.F10, key.ModShift)
	w.Settle()
	open := w.Find(ui.RoleMenuItem, "Open c")
	row := w.Get(ui.RoleTreeItem, "Item c").Bounds
	if open == nil {
		t.Fatalf("Shift+F10 on c:\n%s", w.Semantics())
	}
	if m := w.Get(ui.RoleMenu, ""); m.Bounds.Y0 < row.Y0 || m.Bounds.Y0 > row.Y1+8 {
		t.Errorf("the menu at %v, the row at %v", m.Bounds, row)
	}
	w.Press(key.Escape)
	w.Settle()
	w.Press(key.ContextMenu)
	w.Settle()
	if w.Find(ui.RoleMenuItem, "Open c") == nil {
		t.Errorf("the Menu key on c:\n%s", w.Semantics())
	}
	w.Press(key.Escape)
	w.Settle()

	// A tree without menus opens none, and still selects on a right click.
	withMenu = false
	w.Invalidate()
	w.Frame()
	right(mid(w.Get(ui.RoleTreeItem, "Item a")))
	if w.Find(ui.RoleMenu, "") != nil || sel != "a" {
		t.Errorf("a tree without menus: selected %q\n%s", sel, w.Semantics())
	}
}
