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
	"github.com/mago-ui/mago/text"
	"github.com/mago-ui/mago/ui"
	"github.com/mago-ui/mago/ui/key"
)

// tableApp is a list of files: folders d0..d2, then files f0...
type tableApp struct {
	rows      []string
	sel       []string
	sortCol   int
	desc      bool
	activated [][]string
	drops     []string
	edits     []string
	resized   []string
	names     map[string]string
	ctl       m3.TableControl[string]
	menu      [][]string
}

func newTableApp(files int) *tableApp {
	a := &tableApp{names: map[string]string{}}
	for i := range 3 {
		a.rows = append(a.rows, fmt.Sprintf("d%d", i))
	}
	for i := range files {
		a.rows = append(a.rows, fmt.Sprintf("f%d", i))
	}
	return a
}

func (a *tableApp) name(k string) string {
	if n, ok := a.names[k]; ok {
		return n
	}
	return k
}

func (a *tableApp) Build() ui.Node {
	return m3.Table[string]{
		Label: "Файлы", Rows: a.rows, Selected: a.sel, Control: &a.ctl,
		Columns: []m3.TableColumn{
			{Title: "Имя", Sortable: true, Editable: true},
			{Title: "Размер", Width: 100, Align: text.End, Sortable: true},
			{Title: "Тип", Width: 120, HideBelow: 500},
		},
		Cell: func(k string, col int) m3.TableCell {
			switch col {
			case 0:
				ic := icons.Description
				if k[0] == 'd' {
					ic = icons.Folder
				}
				return m3.TableCell{Text: a.name(k), Icon: ic}
			case 1:
				return m3.TableCell{Text: fmt.Sprint(len(k) * 10)}
			}
			return m3.TableCell{Text: "файл"}
		},
		SortColumn: a.sortCol, SortDescending: a.desc,
		OnSort: func(c int, d bool) {
			a.sortCol, a.desc = c, d
			a.rows = slices.Clone(a.rows)
			slices.Reverse(a.rows)
		},
		OnResize:   func(c int, w float32) { a.resized = append(a.resized, fmt.Sprintf("%d %g", c, w)) },
		OnSelect:   func(s []string) { a.sel = s },
		OnActivate: func(s []string) { a.activated = append(a.activated, s) },
		CanDrop:    func(_ []string, t string) bool { return t[0] == 'd' },
		OnDrop: func(d []string, t string) {
			a.drops = append(a.drops, strings.Join(d, ",")+" > "+t)
		},
		OnEdit: func(k string, col int, s string) {
			a.edits = append(a.edits, fmt.Sprintf("%s %d %s", k, col, s))
			a.names[k] = s
		},
		Menu: func(s []string) []m3.MenuItem {
			a.menu = append(a.menu, s)
			return []m3.MenuItem{{Label: "Удалить"}}
		},
	}
}

func (w *win) row(label string) *ui.SemNode { return w.find(ui.RoleRow, label) }

func (w *win) clickMods(n *ui.SemNode, mods key.Modifiers) {
	x, y := center(n)
	w.Event(ui.PointerEvent{Kind: ui.PointerMove, Pos: paint.Pt(x, y), Time: w.now})
	w.Event(ui.PointerEvent{Kind: ui.PointerPress, Pos: paint.Pt(x, y), Button: ui.ButtonLeft, Buttons: ui.ButtonLeft, Mods: mods, Time: w.now})
	w.Event(ui.PointerEvent{Kind: ui.PointerRelease, Pos: paint.Pt(x, y), Button: ui.ButtonLeft, Mods: mods, Time: w.now})
	w.frame()
	w.now += time.Second // no double clicks
}

func (w *win) keyMods(k key.Code, mods key.Modifiers) {
	w.Event(ui.KeyEvent{Key: k, Mods: mods, Pressed: true, Time: w.now})
	w.Event(ui.KeyEvent{Key: k, Mods: mods, Time: w.now})
	w.frame()
}

func TestTable(t *testing.T) {
	a := newTableApp(20)
	w := newWin(t, a, 600, 400, false)
	s := w.Semantics().String()
	for _, want := range []string{`table "Файлы" count=23`, `columnheader "Имя" value="ascending"`,
		`columnheader "Размер"`, `columnheader "Тип"`, `row "d0" 1/23`, `cell "f0"`, `cell "20"`} {
		if !strings.Contains(s, want) {
			t.Errorf("no %s in\n%s", want, s)
		}
	}
	// The columns: Size and Type fixed, Name takes the rest.
	h := w.find(ui.RoleColumnHeader, "Размер").Bounds
	if h.X0 < 600-120-100 || h.X0 > 600-120 {
		t.Errorf("Size header at %v", h)
	}
	if r := w.row("d1"); r.Bounds.Y0 != 56+48 || r.Bounds.H() != 48 {
		t.Errorf("row d1 at %v", r.Bounds)
	}
	// Clicks select: alone, with Control one more, with Shift a range.
	w.clickMods(w.row("d1"), 0)
	w.clickMods(w.row("f1"), key.ModCtrl)
	if !slices.Equal(a.sel, []string{"d1", "f1"}) {
		t.Errorf("Ctrl click: %v", a.sel)
	}
	w.clickMods(w.row("f3"), key.ModShift)
	if !slices.Equal(a.sel, []string{"f1", "f2", "f3"}) { // from the row clicked last
		t.Errorf("Shift click: %v", a.sel)
	}
	w.clickMods(w.row("f1"), key.ModCtrl)
	if slices.Contains(a.sel, "f1") {
		t.Errorf("Ctrl click again: %v", a.sel)
	}
	if !w.row("f2").Selected || w.row("f1").Selected {
		t.Errorf("semantics of the selection:\n%s", w.Semantics())
	}
	// A click on a selected row selects it alone.
	w.clickMods(w.row("f2"), 0)
	if !slices.Equal(a.sel, []string{"f2"}) {
		t.Errorf("click on a selected row: %v", a.sel)
	}
	// A double click activates.
	x, y := center(w.row("f0"))
	w.click(x, y)
	w.click(x, y)
	if len(a.activated) != 1 || !slices.Equal(a.activated[0], []string{"f0"}) {
		t.Errorf("activated %v", a.activated)
	}
	// A click below the rows selects nothing.
	w.now += time.Second
	b := newTableApp(2)
	w2 := newWin(t, b, 600, 400, false)
	w2.clickMods(w2.row("f0"), 0)
	w2.click(300, 380)
	if len(b.sel) != 0 {
		t.Errorf("click below the rows: %v", b.sel)
	}
}

func TestTableKeys(t *testing.T) {
	a := newTableApp(100)
	w := newWin(t, a, 600, 400, false)
	w.clickMods(w.row("d0"), 0)
	w.key(key.Down)
	w.key(key.Down)
	if !slices.Equal(a.sel, []string{"d2"}) {
		t.Fatalf("Down: %v", a.sel)
	}
	w.keyMods(key.Down, key.ModShift)
	w.keyMods(key.Down, key.ModShift)
	if !slices.Equal(a.sel, []string{"d2", "f0", "f1"}) {
		t.Errorf("Shift+Down: %v", a.sel)
	}
	// Control moves without selecting; Control+Space adds.
	w.keyMods(key.Down, key.ModCtrl)
	w.keyMods(key.Down, key.ModCtrl)
	w.keyMods(key.Space, key.ModCtrl)
	if !slices.Equal(a.sel, []string{"d2", "f0", "f1", "f3"}) {
		t.Errorf("Ctrl+Space: %v", a.sel)
	}
	if f := w.focused(); f == nil || f.Role != ui.RoleTable {
		t.Errorf("focus on %v", f)
	}
	w.keyMods(key.A, key.ModCtrl)
	if len(a.sel) != 103 {
		t.Errorf("Ctrl+A: %d rows", len(a.sel))
	}
	w.key(key.End)
	if !slices.Equal(a.sel, []string{"f99"}) {
		t.Errorf("End: %v", a.sel)
	}
	if r := w.row("f99"); r == nil || r.Bounds.Y1 > 400 || r.Offscreen {
		t.Errorf("End: last row out of view: %v", r)
	}
	w.key(key.PageUp)
	if len(a.sel) != 1 || a.sel[0] == "f99" {
		t.Errorf("PageUp: %v", a.sel)
	}
	w.key(key.Enter)
	if len(a.activated) != 1 || !slices.Equal(a.activated[0], a.sel) {
		t.Errorf("Enter: %v", a.activated)
	}
	// Typing jumps to a row by its name.
	w.Event(ui.TextEvent{Text: "d"})
	w.Event(ui.TextEvent{Text: "1"})
	w.frame()
	if !slices.Equal(a.sel, []string{"d1"}) {
		t.Errorf("type-ahead: %v", a.sel)
	}
}

func TestTableColumns(t *testing.T) {
	a := newTableApp(5)
	w := newWin(t, a, 600, 400, false)
	// A click on a header sorts, again the other way.
	w.click(center(w.find(ui.RoleColumnHeader, "Размер")))
	if a.sortCol != 1 || a.desc || a.rows[0] != "f4" {
		t.Errorf("sort: column %d desc %v rows %v", a.sortCol, a.desc, a.rows)
	}
	w.now += time.Second
	w.click(center(w.find(ui.RoleColumnHeader, "Размер")))
	if a.sortCol != 1 || !a.desc {
		t.Errorf("sort again: column %d desc %v", a.sortCol, a.desc)
	}
	if h := w.find(ui.RoleColumnHeader, "Размер"); h.Value != "descending" {
		t.Errorf("header %v", h)
	}
	// Dragging the edge between Size and Type makes Size wider.
	edge := 600 - 120 // Size ends where Type starts
	from := paint.Pt(float32(edge), 28)
	w.drag(from, paint.Pt(float32(edge)+40, 28))
	w.release(paint.Pt(float32(edge)+40, 28))
	if !slices.Equal(a.resized, []string{"1 140"}) {
		t.Errorf("resized %v", a.resized)
	}
	if c := w.find(ui.RoleCell, "20"); c == nil || c.Bounds.W() != 140-2*16 { // Name, which shares the rest, gives way
		t.Errorf("Size cell after resizing: %v %v", c, c.Bounds)
	}
	// A narrow window hides Type.
	w.Resize(ui.Size{W: 450, H: 400}, 1)
	w.frame()
	w.frame()
	if w.find(ui.RoleColumnHeader, "Тип") != nil || w.find(ui.RoleCell, "файл") != nil {
		t.Errorf("Type still shown at 450:\n%s", w.Semantics())
	}
	w.Resize(ui.Size{W: 600, H: 400}, 1)
	w.frame()
	w.frame()
	if w.find(ui.RoleColumnHeader, "Тип") == nil {
		t.Errorf("Type not back at 600")
	}
}

func TestTableDrop(t *testing.T) {
	a := newTableApp(5)
	w := newWin(t, a, 600, 400, false)
	w.clickMods(w.row("f0"), 0)
	w.clickMods(w.row("f2"), key.ModShift)
	at := func(label string) paint.Point { x, y := center(w.row(label)); return paint.Pt(x, y) }
	// Onto a file: no.
	w.drag(at("f1"), at("f4"))
	w.release(at("f4"))
	// Onto a folder.
	w.drag(at("f1"), at("d1"))
	w.release(at("d1"))
	if !slices.Equal(a.drops, []string{"f0,f1,f2 > d1"}) {
		t.Errorf("drops %v", a.drops)
	}
	if !slices.Equal(a.sel, []string{"f0", "f1", "f2"}) {
		t.Errorf("selection after the drag: %v", a.sel)
	}
	// Escape cancels.
	w.drag(at("f1"), at("d0"))
	w.key(key.Escape)
	w.release(at("d0"))
	if len(a.drops) != 1 {
		t.Errorf("drops after Escape %v", a.drops)
	}
}

func TestTableEdit(t *testing.T) {
	a := newTableApp(5)
	w := newWin(t, a, 600, 400, false)
	w.clickMods(w.row("f1"), 0)
	w.key(key.F2)
	if !a.ctl.Editing() {
		t.Fatal("F2 does not edit")
	}
	if f := w.focused(); f == nil || f.Role != ui.RoleTextField || f.Value != "f1" {
		t.Fatalf("focus on %v", f)
	}
	w.key(key.Backspace)
	w.Event(ui.TextEvent{Text: "x"})
	w.key(key.Enter)
	if !slices.Equal(a.edits, []string{"f1 0 fx"}) || a.ctl.Editing() {
		t.Errorf("edits %v", a.edits)
	}
	if f := w.focused(); f == nil || f.Role != ui.RoleTable {
		t.Errorf("focus after Enter on %v", f)
	}
	// Escape drops the change.
	a.ctl.Edit("f2", 0)
	w.frame()
	w.Event(ui.TextEvent{Text: "zz"})
	w.key(key.Escape)
	if len(a.edits) != 1 || a.ctl.Editing() {
		t.Errorf("edits after Escape %v", a.edits)
	}
	// A click elsewhere commits.
	a.ctl.Edit("f3", 0)
	w.frame()
	w.Event(ui.TextEvent{Text: "!"})
	w.frame()
	w.clickMods(w.row("d0"), 0)
	w.frame()
	if len(a.edits) != 2 || a.edits[1] != "f3 0 f3!" {
		t.Errorf("edits after a click elsewhere %v", a.edits)
	}
}

func TestTableMenu(t *testing.T) {
	a := newTableApp(5)
	w := newWin(t, a, 600, 400, false)
	w.clickMods(w.row("f0"), 0)
	w.clickMods(w.row("f1"), key.ModCtrl)
	x, y := center(w.row("f1"))
	w.Event(ui.PointerEvent{Kind: ui.PointerPress, Pos: paint.Pt(x, y), Button: ui.ButtonRight, Buttons: ui.ButtonRight, Time: w.now})
	w.Event(ui.PointerEvent{Kind: ui.PointerRelease, Pos: paint.Pt(x, y), Button: ui.ButtonRight, Time: w.now})
	w.settle()
	if len(a.menu) != 1 || !slices.Equal(a.menu[0], []string{"f0", "f1"}) {
		t.Errorf("menu for %v", a.menu)
	}
	if w.find(ui.RoleMenuItem, "Удалить") == nil {
		t.Errorf("no menu:\n%s", w.Semantics())
	}
}

// TestTableLarge: a hundred thousand rows cost what a screenful does.
func TestTableLarge(t *testing.T) {
	a := newTableApp(100_000)
	w := newWin(t, a, 600, 400, false)
	start := time.Now()
	w.clickMods(w.row("f0"), 0)
	for range 20 {
		w.keyMods(key.PageDown, 0)
	}
	w.keyMods(key.End, 0)
	w.keyMods(key.A, key.ModCtrl)
	w.keyMods(key.Home, 0)
	if d := time.Since(start); d > 2*time.Second {
		t.Errorf("24 steps over 100 000 rows took %v", d)
	}
	if !slices.Equal(a.sel, []string{"d0"}) {
		t.Errorf("selection %v", a.sel)
	}
	tb := w.find(ui.RoleTable, "Файлы")
	if n := len(tb.Children[1].Children); n > 12 {
		t.Errorf("%d rows built", n)
	}
}
