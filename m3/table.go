package m3

import (
	"strings"
	"time"
	"unicode/utf8"
	"unsafe"

	"github.com/mago-ui/mago/m3/icons"
	"github.com/mago-ui/mago/paint"
	"github.com/mago-ui/mago/text"
	"github.com/mago-ui/mago/theme"
	"github.com/mago-ui/mago/ui"
	"github.com/mago-ui/mago/ui/key"
)

// TableColumn is a column of a Table.
type TableColumn struct {
	Title string
	// Width is the column's width at the start; columns without one
	// share the room the others leave. The user can drag the edge of a
	// column's header to change its width.
	Width, MinWidth float32
	// Align places the cells' text: text.End for numbers and sizes.
	Align text.Align
	// Sortable columns sort the table with a click on their header,
	// through Table.OnSort.
	Sortable bool
	// HideBelow hides the column while the table is narrower: the least
	// needed columns go first as the window narrows.
	HideBelow float32
	// Editable cells can be changed in place, through Table.OnEdit.
	Editable bool
}

// TableCell is what a cell of a Table shows.
type TableCell struct {
	Text string
	Icon icons.Icon
	// IconColor is OnSurfaceVariant and Color OnSurface unless set.
	IconColor, Color paint.Color
}

// Table shows rows of cells under a header, on a virtual list: only the
// rows in view are built, so a table of a hundred thousand rows costs
// what a screenful does. It fills the space given, which must have a
// bounded height.
//
// Rows are keys of type K, in the order shown; Cell gives what a cell
// shows. The owner keeps the order: a click on the header of a sortable
// column calls OnSort, which sorts Rows. It keeps the selection too:
// Selected is the selected rows, and OnSelect gets a new slice each time
// the user changes it. Give the table a new slice when the selection
// changes rather than changing the old one in place.
//
// A click selects a row; with Control (Command on macOS) it adds the row
// or takes it away, with Shift it selects the rows from the last one
// clicked. The arrows, Home, End and the page keys move and select,
// extending the selection with Shift and moving without selecting with
// Control, which Control+Space then toggles; Control+A selects all, and
// typing jumps to the next row whose first cell starts with the letters
// typed. Enter or a double click calls OnActivate with the selection.
//
// A right click opens Menu for the selection (selecting the row first
// when it was not selected); below the rows it opens EmptyMenu.
//
// With OnDrop set the selected rows drag: dropped on a row that CanDrop
// accepts (a folder), they go to OnDrop. Dragged out of the table, they
// leave the window as DragOut gives them, to other applications.
//
// F2 edits the first editable cell of the current row in place, and
// Control.Edit any cell: Enter or a click elsewhere gives the new text to
// OnEdit, Escape drops it.
//
// Extension: M3 has no data table; this one follows the M3 list for its
// rows and the navigation drawer's active indicator for selection.
type Table[K comparable] struct {
	Label   string
	Columns []TableColumn
	Rows    []K
	Cell    func(row K, col int) TableCell
	// RowHeight is 48 dp at the theme's density unless set.
	RowHeight float32

	SortColumn     int
	SortDescending bool
	OnSort         func(col int, descending bool)
	// OnResize gets a column's width after the user drags its edge.
	OnResize func(col int, width float32)

	Selected   []K
	OnSelect   func([]K)
	OnActivate func([]K)

	Menu      func(selected []K) []MenuItem
	EmptyMenu []MenuItem

	CanDrop func(drag []K, target K) bool
	OnDrop  func(drag []K, target K)
	DragOut func(drag []K) (ui.DragData, bool)

	OnEdit func(row K, col int, text string)

	// Control, if set, works the table from outside: give the same one
	// in every build.
	Control *TableControl[K]
}

// TableControl works a Table from outside it: from a menu, a toolbar.
type TableControl[K comparable] struct{ e *tableElem[K] }

// Edit starts editing a cell in place, scrolling it into view. It
// reports false when the row is not in the table or the column is not
// shown.
func (c *TableControl[K]) Edit(row K, col int) bool {
	if c.e == nil {
		return false
	}
	return c.e.startEdit(row, col)
}

// Editing reports whether a cell is being edited.
func (c *TableControl[K]) Editing() bool { return c.e != nil && c.e.edit != nil }

// Reveal scrolls the row into view.
func (c *TableControl[K]) Reveal(row K) {
	if c.e == nil {
		return
	}
	if i := c.e.find(row); i >= 0 {
		c.e.scroller.Reveal(i)
	}
}

// Current returns the row the keyboard is on.
func (c *TableControl[K]) Current() (K, bool) {
	if c.e == nil || c.e.find(c.e.cur) < 0 {
		var zero K
		return zero, false
	}
	return c.e.cur, true
}

// NewElement implements ui.Node.
func (Table[K]) NewElement() ui.Element { return &tableMenuElem[K]{st: &tableMenuState[K]{}} }

// tableMenuState is what the table tells its context menu.
type tableMenuState[K comparable] struct {
	onRow bool
	tab   *tableElem[K]
}

// tableMenuElem puts the context menu around the table, as a tree does.
type tableMenuElem[K comparable] struct {
	ui.PassThrough
	st *tableMenuState[K]
}

func (e *tableMenuElem[K]) Update(cx *ui.Ctx, n ui.Node) {
	t := n.(Table[K])
	st := e.st
	inner := tableInner[K]{n: t, st: st}
	if t.Menu == nil && t.EmptyMenu == nil {
		cx.SetChildren(inner)
		return
	}
	cx.SetChildren(ContextMenu{Child: inner,
		OnOpen: func() []MenuItem {
			onRow := st.onRow
			st.onRow = false
			switch {
			case onRow && t.Menu != nil && st.tab != nil:
				return t.Menu(st.tab.selection())
			case onRow:
				return nil
			}
			return t.EmptyMenu
		},
		KeyAt: func() (paint.Point, bool) {
			tb := st.tab
			if tb == nil {
				return paint.Point{}, false
			}
			rc, ok := tb.painted[tb.find(tb.cur)]
			if !ok {
				return paint.Point{}, false
			}
			s := rc.Size()
			return rc.ToWindow(paint.Pt(min(s.W/2, 120), s.H)), true
		}})
}

type tableInner[K comparable] struct {
	n  Table[K]
	st *tableMenuState[K]
}

func (tableInner[K]) NewElement() ui.Element { return &tableElem[K]{} }

const tablePad = 16 // inside a cell, at each side

// colGeo is where a shown column is, in the table.
type colGeo struct {
	col  int
	x, w float32
}

type tableEdit[K comparable] struct {
	row  K
	col  int
	text string
}

type tableElem[K comparable] struct {
	n        Table[K]
	menu     *tableMenuState[K]
	cx       *ui.Ctx
	t        *theme.Theme
	rtl      bool
	rowH     float32
	headH    float32
	scroller ui.ListScroller
	painted  map[int]*ui.Ctx

	// The selection as a set, built again when Selected is a new slice.
	sel              map[K]bool
	selData          unsafe.Pointer
	selLen           int
	cur, anchor      K // the row the keyboard is on, and where Shift selects from
	hint             int
	widths           []float32 // set by dragging, 0 where not
	shown            []int     // the columns shown
	geo              []colGeo
	width            float32 // as last laid out
	edit             *tableEdit[K]
	typed            string
	typeAt           time.Duration
	pressRow         int // -1 for none
	pressAt          paint.Point
	pressPending     bool // a press on a selected row selects it alone on release
	dragging         bool
	pointer          paint.Point
	target           int
	valid            bool
	resizing         int // the column being resized, -1 for none
	resizeX, resizeW float32
	hoverEdge        int // the column whose edge the pointer is on, -1 for none
}

func (e *tableElem[K]) Update(cx *ui.Ctx, n ui.Node) {
	in := n.(tableInner[K])
	first := e.cx == nil
	e.n, e.menu, e.cx = in.n, in.st, cx
	e.menu.tab = e
	if first {
		e.painted = map[int]*ui.Ctx{}
		e.pressRow, e.target, e.resizing, e.hoverEdge = -1, -1, -1, -1
	}
	if c := e.n.Control; c != nil {
		c.e = e
	}
	e.t = theme.Of(cx)
	e.rtl = ui.LocaleOf(cx).RTL
	e.rowH = e.n.RowHeight
	if e.rowH <= 0 {
		e.rowH = dense(e.t, 48)
	}
	e.headH = dense(e.t, 56)
	if len(e.widths) != len(e.n.Columns) {
		e.widths = make([]float32, len(e.n.Columns))
	}
	e.buildSel()
	if e.edit != nil && (e.find(e.edit.row) < 0 || e.edit.col >= len(e.n.Columns)) {
		e.edit = nil
	}
	w := e.width
	if w <= 0 {
		w = cx.WindowSize().W
	}
	e.shown = e.visible(w, nil)

	ring := cx.FocusVisible()
	rows := e.n.Rows
	cx.SetChildren(tableHeader[K]{tab: e, cols: append([]int(nil), e.shown...)},
		ui.List{Count: len(rows), ItemHeight: e.rowH, Scroller: &e.scroller,
			BarColor: e.t.Colors.OnSurfaceVariant.WithAlpha(0.4),
			Key:      func(i int) any { return rows[i] },
			Item: func(i int) ui.Node {
				k := rows[i]
				r := tableRowNode[K]{tab: e, i: i, key: k, selected: e.sel[k], ring: ring && k == e.cur,
					cells: make([]TableCell, len(e.shown)), cols: e.shown, editCol: -1}
				for j, c := range e.shown {
					if e.n.Cell != nil {
						r.cells[j] = e.n.Cell(k, c)
					}
				}
				if e.edit != nil && e.edit.row == k {
					r.editCol = e.edit.col
				}
				return r
			}})
	cx.SetFocusable(true)
	cx.SetClip(true)
	switch {
	case e.dragging && e.valid:
		cx.SetCursor(ui.CursorGrabbing)
	case e.dragging:
		cx.SetCursor(ui.CursorNotAllowed)
	default:
		cx.SetCursor(ui.CursorDefault)
	}
}

// Unmount implements ui.Unmounter.
func (e *tableElem[K]) Unmount(*ui.Ctx) {
	if c := e.n.Control; c != nil && c.e == e {
		c.e = nil
	}
}

func (e *tableElem[K]) buildSel() {
	s := e.n.Selected
	d := unsafe.Pointer(unsafe.SliceData(s))
	if e.sel != nil && d == e.selData && len(s) == e.selLen {
		return
	}
	e.selData, e.selLen = d, len(s)
	e.sel = make(map[K]bool, len(s))
	for _, k := range s {
		e.sel[k] = true
	}
}

// visible appends the columns shown at the width.
func (e *tableElem[K]) visible(w float32, out []int) []int {
	for i, c := range e.n.Columns {
		if c.HideBelow <= 0 || w >= c.HideBelow {
			out = append(out, i)
		}
	}
	if len(out) == 0 && len(e.n.Columns) > 0 {
		out = append(out, 0)
	}
	return out
}

func (e *tableElem[K]) minWidth(c int) float32 {
	if m := e.n.Columns[c].MinWidth; m > 0 {
		return m
	}
	return 48
}

func (e *tableElem[K]) colWidth(c int) float32 {
	if w := e.widths[c]; w > 0 {
		return w
	}
	return e.n.Columns[c].Width
}

// layoutCols places the shown columns across the width.
func (e *tableElem[K]) layoutCols(width float32) {
	e.geo = e.geo[:0]
	var fixed float32
	flex := 0
	for _, c := range e.shown {
		if w := e.colWidth(c); w > 0 {
			fixed += max(w, e.minWidth(c))
		} else {
			flex++
		}
	}
	share := float32(0)
	if flex > 0 {
		share = (width - fixed) / float32(flex)
	}
	x := float32(0)
	for _, c := range e.shown {
		w := e.colWidth(c)
		if w <= 0 {
			w = share
		}
		w = max(w, e.minWidth(c))
		g := colGeo{col: c, x: x, w: w}
		if e.rtl {
			g.x = width - x - w
		}
		e.geo = append(e.geo, g)
		x += w
	}
}

// find returns the index of a row, or -1.
func (e *tableElem[K]) find(k K) int {
	rows := e.n.Rows
	if e.hint < len(rows) && rows[e.hint] == k {
		return e.hint
	}
	for i, r := range rows {
		if r == k {
			e.hint = i
			return i
		}
	}
	return -1
}

// selection returns the selected rows in the table's order.
func (e *tableElem[K]) selection() []K {
	if len(e.sel) == 0 {
		return nil
	}
	out := make([]K, 0, len(e.sel))
	for _, k := range e.n.Rows {
		if e.sel[k] {
			out = append(out, k)
		}
	}
	return out
}

func (e *tableElem[K]) setSel(s []K) {
	e.sel = make(map[K]bool, len(s))
	for _, k := range s {
		e.sel[k] = true
	}
	e.selData, e.selLen = nil, -1 // the next Selected is taken as new
	if e.n.OnSelect != nil {
		e.n.OnSelect(s)
	}
	e.cx.Changed()
}

// selectOnly selects row i alone and makes it the current row and the
// anchor.
func (e *tableElem[K]) selectOnly(i int) {
	k := e.n.Rows[i]
	e.cur, e.anchor = k, k
	e.setSel([]K{k})
	e.scroller.Reveal(i)
}

// selectRange selects the rows from the anchor to i, added to the
// selection when add is set, and makes i current.
func (e *tableElem[K]) selectRange(i int, add bool) {
	a := e.find(e.anchor)
	if a < 0 {
		a = i
		e.anchor = e.n.Rows[i]
	}
	lo, hi := min(a, i), max(a, i)
	var s []K
	if add {
		for _, k := range e.n.Rows[:lo] {
			if e.sel[k] {
				s = append(s, k)
			}
		}
	}
	s = append(s, e.n.Rows[lo:hi+1]...)
	if add {
		for _, k := range e.n.Rows[hi+1:] {
			if e.sel[k] {
				s = append(s, k)
			}
		}
	}
	e.cur = e.n.Rows[i]
	e.setSel(s)
	e.scroller.Reveal(i)
}

// toggle adds row i to the selection or takes it away.
func (e *tableElem[K]) toggle(i int) {
	k := e.n.Rows[i]
	e.cur, e.anchor = k, k
	s := e.selection()
	if e.sel[k] {
		s = deleteKey(s, k)
	} else {
		s = nil
		for _, r := range e.n.Rows {
			if e.sel[r] || r == k {
				s = append(s, r)
			}
		}
	}
	e.setSel(s)
	e.scroller.Reveal(i)
}

func deleteKey[K comparable](s []K, k K) []K {
	out := s[:0]
	for _, r := range s {
		if r != k {
			out = append(out, r)
		}
	}
	return out
}

func (e *tableElem[K]) moveCur(i int) {
	e.cur = e.n.Rows[i]
	e.scroller.Reveal(i)
	e.cx.Rebuild()
}

func (e *tableElem[K]) activate() {
	s := e.selection()
	if len(s) == 0 && e.find(e.cur) >= 0 {
		s = []K{e.cur}
	}
	if len(s) > 0 && e.n.OnActivate != nil {
		e.n.OnActivate(s)
		e.cx.Changed()
	}
}

func (e *tableElem[K]) Layout(cx *ui.Ctx, c ui.Constraints) ui.Size {
	w := c.Max.W
	if w != e.width {
		e.width = w
		if vis := e.visible(w, nil); !equalInts(vis, e.shown) {
			cx.Rebuild() // other columns: the rows build again
		}
	}
	e.layoutCols(w)
	h := cx.Child(0).Layout(ui.Tight(ui.Size{W: w, H: e.headH}))
	cx.Child(0).Place(paint.Point{})
	lh := max(c.Max.H-h.H, 0)
	cx.Child(1).Layout(ui.Constraints{Min: ui.Size{W: w, H: 0}, Max: ui.Size{W: w, H: lh}})
	cx.Child(1).Place(paint.Pt(0, h.H))
	return c.Constrain(ui.Size{W: w, H: c.Max.H})
}

func equalInts(a, b []int) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

// Semantics implements ui.Semanticer.
func (e *tableElem[K]) Semantics(*ui.Ctx) ui.Semantics {
	return ui.Semantics{Role: ui.RoleTable, Label: e.n.Label, Count: len(e.n.Rows)}
}

func (e *tableElem[K]) Event(cx *ui.Ctx, ev ui.Event) bool {
	switch ev := ev.(type) {
	case ui.FocusEvent:
		cx.Rebuild() // the ring on the current row
	case ui.KeyEvent:
		if !ev.Pressed {
			return false
		}
		return e.key(ev)
	case ui.TextEvent:
		return e.typeAhead(ev.Text)
	case ui.PointerEvent:
		switch {
		case e.dragging && ev.Kind == ui.PointerMove && ev.Buttons&ui.ButtonLeft != 0:
			e.move(cx.ToWindow(ev.Pos))
			return true
		case e.dragging && ev.Kind == ui.PointerRelease:
			e.endDrag(true)
			return true
		case e.dragging && ev.Kind == ui.PointerCancel:
			e.endDrag(false)
			return true
		case ev.Kind == ui.PointerPress && !e.menu.onRow:
			// Below the rows: nothing selected.
			cx.Focus()
			if ev.Button == ui.ButtonLeft && len(e.sel) > 0 && !cx.Env().Behavior.IsContextClick(ev) {
				e.setSel(nil)
			}
			return false
		}
	}
	return false
}

func (e *tableElem[K]) key(ev ui.KeyEvent) bool {
	if e.edit != nil {
		return false // keys the editor left
	}
	if ev.Key == key.Escape && e.dragging {
		e.endDrag(false)
		return true
	}
	if ev.Key == key.ContextMenu && ev.Has(0) || ev.Key == key.F10 && ev.Has(key.ModShift) {
		if i := e.find(e.cur); i >= 0 && !e.sel[e.cur] {
			e.selectOnly(i)
		}
		e.menu.onRow = len(e.sel) > 0
		return false // the context menu around opens
	}
	n := len(e.n.Rows)
	if n == 0 {
		return false
	}
	sc := e.cx.Env().Behavior.Shortcut
	if ev.Key == key.A && ev.Has(sc) {
		e.setSel(append([]K(nil), e.n.Rows...))
		return true
	}
	if ev.Key == key.Space && ev.Has(sc) {
		if i := e.find(e.cur); i >= 0 {
			e.toggle(i)
		}
		return true
	}
	i := e.find(e.cur)
	page := max(int(e.cx.Size().H/e.rowH)-2, 1)
	var to int
	switch ev.Key {
	case key.Down:
		to = min(i+1, n-1)
	case key.Up:
		to = max(i-1, 0)
	case key.Home:
		to = 0
	case key.End:
		to = n - 1
	case key.PageDown:
		to = min(max(i, 0)+page, n-1)
	case key.PageUp:
		to = max(i-page, 0)
	case key.Enter, key.NumpadEnter:
		if !ev.Has(0) {
			return false
		}
		e.activate()
		return true
	case key.F2:
		if !ev.Has(0) || i < 0 {
			return false
		}
		for _, c := range e.shown {
			if e.n.Columns[c].Editable {
				return e.startEdit(e.cur, c)
			}
		}
		return false
	default:
		return false
	}
	switch {
	case ev.Has(0):
		e.selectOnly(to)
	case ev.Has(key.ModShift):
		e.selectRange(to, false)
	case ev.Has(sc | key.ModShift):
		e.selectRange(to, true)
	case ev.Has(sc):
		e.moveCur(to)
	default:
		return false
	}
	return true
}

// typeAhead selects the next row whose first cell starts with what was
// typed in the last second.
func (e *tableElem[K]) typeAhead(s string) bool {
	n := len(e.n.Rows)
	if s == "" || s == " " && e.typed == "" || n == 0 || e.n.Cell == nil {
		return false
	}
	now := e.cx.Now()
	if now-e.typeAt > time.Second {
		e.typed = ""
	}
	e.typeAt = now
	e.typed += strings.ToLower(s)
	start := max(e.find(e.cur), 0)
	if utf8.RuneCountInString(e.typed) == 1 {
		start++
	}
	for j := range n {
		i := (start + j) % n
		if strings.HasPrefix(strings.ToLower(e.n.Cell(e.n.Rows[i], 0).Text), e.typed) {
			e.selectOnly(i)
			return true
		}
	}
	return true
}

// Pressing, dragging.

func (e *tableElem[K]) press(i int, p ui.PointerEvent, wp paint.Point) {
	e.cx.Focus()
	b := e.cx.Env().Behavior
	k := e.n.Rows[i]
	e.pressPending = false
	switch {
	case p.Mods&key.ModShift != 0:
		e.selectRange(i, p.Mods&b.Shortcut != 0)
	case p.Mods&b.Shortcut != 0:
		e.toggle(i)
	case e.sel[k]:
		// It may start a drag of the selection; a click selects it alone.
		e.cur, e.anchor = k, k
		e.pressPending = true
		e.cx.Rebuild()
	default:
		e.selectOnly(i)
	}
	e.pressRow, e.pressAt = i, wp
}

func (e *tableElem[K]) release() {
	if e.pressPending && e.pressRow >= 0 && e.pressRow < len(e.n.Rows) && !e.dragging {
		e.selectOnly(e.pressRow)
	}
	e.pressPending = false
	e.endDrag(true)
}

func (e *tableElem[K]) move(wp paint.Point) {
	if e.pressRow < 0 || e.pressRow >= len(e.n.Rows) || !e.sel[e.n.Rows[e.pressRow]] ||
		e.n.OnDrop == nil && e.n.DragOut == nil {
		return
	}
	if !e.dragging {
		d := wp.Sub(e.pressAt)
		if d.X*d.X+d.Y*d.Y <= 16 {
			return
		}
		e.dragging = true
		e.pressPending = false
		e.cx.CapturePointer() // rows scroll away; the table stays
	}
	e.pointer = wp
	// Out of the table: to other applications.
	if p, sz := e.cx.FromWindow(wp), e.cx.Size(); e.n.DragOut != nil && (p.X < 0 || p.Y < 0 || p.X >= sz.W || p.Y >= sz.H) {
		if d, ok := e.n.DragOut(e.selection()); ok && e.cx.StartDrag(d, nil) == nil {
			e.dragging, e.pressRow, e.target = false, -1, -1
			e.cx.Changed()
			return
		}
	}
	e.findTarget()
	e.cx.Rebuild()
	e.cx.Redraw()
}

func (e *tableElem[K]) findTarget() {
	e.target, e.valid = -1, false
	for i, c := range e.painted {
		p := c.FromWindow(e.pointer)
		if p.Y < 0 || p.Y >= c.Size().H || i >= len(e.n.Rows) {
			continue
		}
		e.target = i
		break
	}
	if e.target < 0 || e.n.OnDrop == nil {
		return
	}
	t := e.n.Rows[e.target]
	if e.sel[t] {
		return // not onto itself
	}
	e.valid = e.n.CanDrop == nil || e.n.CanDrop(e.selection(), t)
}

func (e *tableElem[K]) endDrag(drop bool) {
	if e.dragging && drop && e.valid && e.n.OnDrop != nil && e.target < len(e.n.Rows) {
		e.n.OnDrop(e.selection(), e.n.Rows[e.target])
	}
	was := e.dragging
	e.dragging, e.pressRow, e.target = false, -1, -1
	if was {
		e.cx.Changed()
	}
}

// Editing.

func (e *tableElem[K]) startEdit(row K, col int) bool {
	i := e.find(row)
	if i < 0 || col < 0 || col >= len(e.n.Columns) || !containsInt(e.shown, col) {
		return false
	}
	var s string
	if e.n.Cell != nil {
		s = e.n.Cell(row, col).Text
	}
	e.edit = &tableEdit[K]{row: row, col: col, text: s}
	e.cur = row
	e.scroller.Reveal(i)
	e.cx.Changed()
	return true
}

func containsInt(s []int, v int) bool {
	for _, x := range s {
		if x == v {
			return true
		}
	}
	return false
}

// endEdit ends editing, giving the text to OnEdit when commit is set.
func (e *tableElem[K]) endEdit(commit bool) {
	ed := e.edit
	if ed == nil {
		return
	}
	e.edit = nil
	if commit && e.n.OnEdit != nil {
		old := ""
		if e.n.Cell != nil {
			old = e.n.Cell(ed.row, ed.col).Text
		}
		if ed.text != old {
			e.n.OnEdit(ed.row, ed.col, ed.text)
		}
	}
	e.cx.Changed()
}

func (e *tableElem[K]) Paint(cx *ui.Ctx, l *paint.List) {
	clear(e.painted)
	l.PushClipRect(paint.XYWH(0, 0, cx.Size().W, cx.Size().H))
	cx.PaintChildren(l)
	l.Pop()
	if !e.dragging {
		return
	}
	sz := cx.Size()
	p := cx.FromWindow(e.pointer)
	top := e.headH
	switch {
	case p.Y < top+24:
		e.scroller.ScrollBy(-8)
	case p.Y > sz.H-24:
		e.scroller.ScrollBy(8)
	}
	if p.Y < top+24 || p.Y > sz.H-24 {
		cx.RedrawAt(cx.Now() + 16*time.Millisecond)
		e.findTarget()
	}
	c := &e.t.Colors
	if r, ok := e.painted[e.target]; ok && e.valid {
		o := cx.FromWindow(r.ToWindow(paint.Point{}))
		rs := r.Size()
		l.StrokeRRect(paint.RoundRect(paint.XYWH(o.X+4, o.Y+1, rs.W-8, rs.H-2), 8), paint.Stroke{Width: 2}, paint.Solid(c.Primary))
	}
	// What is dragged follows the pointer: the first row's text, and how
	// many rows there are.
	if s := e.selection(); len(s) > 0 && e.n.Cell != nil {
		label := e.n.Cell(s[0], 0).Text
		if len(s) > 1 {
			label += " +" + itoa(len(s)-1)
		}
		lay := cx.Env().Fonts.Layout(label, text.Params{Style: e.t.Type.LabelLarge})
		tw, th := lay.Size()
		r := paint.RoundRect(paint.XYWH(p.X+12, p.Y+12, tw+24, 32), 8)
		elevation(l, r, 2, c.Shadow)
		l.FillRRect(r, paint.Solid(c.SurfaceContainerHigh))
		lay.Draw(l, paint.Pt(r.Rect.X0+12, r.Rect.Y0+(32-th)/2), paint.Solid(c.OnSurface))
	}
}

func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	var b [20]byte
	i := len(b)
	for ; n > 0; n /= 10 {
		i--
		b[i] = byte('0' + n%10)
	}
	return string(b[i:])
}

// relayoutRows lays the rows in view out again: the columns changed.
func (e *tableElem[K]) relayoutRows() {
	for _, r := range e.painted {
		r.Relayout()
	}
	e.cx.Relayout()
	e.cx.Redraw()
}

// The header.

type tableHeader[K comparable] struct {
	tab  *tableElem[K]
	cols []int
}

func (tableHeader[K]) NewElement() ui.Element { return &tableHeaderElem[K]{press: -1} }

type tableHeaderElem[K comparable] struct {
	n      tableHeader[K]
	press  int       // the column pressed for sorting, -1 for none
	arrowX []float32 // where each column's sort arrow goes
}

func (h *tableHeaderElem[K]) Update(cx *ui.Ctx, n ui.Node) {
	h.n = n.(tableHeader[K])
	tb := h.n.tab
	c := &tb.t.Colors
	kids := make([]ui.Node, len(h.n.cols))
	for j, col := range h.n.cols {
		tc := tb.n.Columns[col]
		s := ui.Semantics{Role: ui.RoleColumnHeader, Label: tc.Title, Merge: true}
		if tc.Sortable && tb.n.OnSort != nil {
			if col == tb.n.SortColumn {
				s.Value = "ascending"
				if tb.n.SortDescending {
					s.Value = "descending"
				}
			}
			s.OnActivate = func() { h.sort(col) }
		}
		kids[j] = ui.Describe(s, Text{Text: tc.Title, Style: TitleSmall, Color: c.OnSurfaceVariant, MaxLines: 1, Align: tc.Align})
	}
	cx.SetChildren(kids...)
	if tb.resizing >= 0 || tb.hoverEdge >= 0 {
		cx.SetCursor(ui.CursorResizeColumn)
	} else {
		cx.SetCursor(ui.CursorDefault)
	}
	cx.Redraw()
}

func (h *tableHeaderElem[K]) sort(col int) {
	tb := h.n.tab
	if tb.n.OnSort == nil || !tb.n.Columns[col].Sortable {
		return
	}
	desc := false
	if col == tb.n.SortColumn {
		desc = !tb.n.SortDescending
	}
	tb.n.OnSort(col, desc)
	tb.cx.Changed()
}

// arrowSpace is the room a sort arrow takes after a title.
const arrowSpace = 20

func (h *tableHeaderElem[K]) Layout(cx *ui.Ctx, c ui.Constraints) ui.Size {
	tb := h.n.tab
	sz := c.Max
	h.arrowX = h.arrowX[:0]
	for j := range h.n.cols {
		if j >= len(tb.geo) {
			break
		}
		g := tb.geo[j]
		k := cx.Child(j)
		s := k.Layout(ui.Constraints{Max: ui.Size{W: max(g.w-2*tablePad-arrowSpace, 0), H: sz.H}})
		// From the column's start: the title, and the arrow after it; at
		// the end, the arrow before it.
		x, ax := float32(tablePad), tablePad+s.W+2
		if a := tb.n.Columns[h.n.cols[j]].Align; a == text.End || a == text.Right && !tb.rtl {
			x = g.w - tablePad - s.W
			ax = x - arrowSpace + 2
		}
		if tb.rtl {
			x, ax = g.w-x-s.W, g.w-ax-arrowSpace+4
		}
		k.Place(paint.Pt(g.x+x, (sz.H-s.H)/2))
		h.arrowX = append(h.arrowX, g.x+ax)
	}
	return sz
}

// Semantics implements ui.Semanticer: the header is a row of column
// headers.
func (h *tableHeaderElem[K]) Semantics(*ui.Ctx) ui.Semantics {
	return ui.Semantics{Role: ui.RoleRow}
}

func (h *tableHeaderElem[K]) Paint(cx *ui.Ctx, l *paint.List) {
	tb := h.n.tab
	c := &tb.t.Colors
	sz := cx.Size()
	cx.PaintChildren(l)
	for j, col := range h.n.cols {
		if j >= len(tb.geo) {
			break
		}
		g := tb.geo[j]
		tc := tb.n.Columns[col]
		// The sort arrow, after the title.
		if tc.Sortable && tb.n.OnSort != nil && col == tb.n.SortColumn {
			x := h.arrowX[j]
			ic := icons.ArrowUpward
			if tb.n.SortDescending {
				ic = icons.ArrowDownward
			}
			l.PushTransform(paint.Translate(x, (sz.H-18)/2).Mul(paint.Scale(0.75, 0.75)))
			ic.Draw(l, false, c.OnSurface)
			l.Pop()
		}
		// The edge to drag, shown under the pointer.
		if col == tb.hoverEdge || col == tb.resizing {
			x := h.edgeX(g)
			l.FillRect(paint.Rect{X0: x - 1, Y0: 8, X1: x + 1, Y1: sz.H - 8}, paint.Solid(c.Primary))
		}
	}
	l.FillRect(paint.Rect{X0: 0, Y0: sz.H - 1, X1: sz.W, Y1: sz.H}, paint.Solid(c.OutlineVariant))
}

// edgeX is where a column ends: its right edge, or its left one right to
// left.
func (h *tableHeaderElem[K]) edgeX(g colGeo) float32 {
	if h.n.tab.rtl {
		return g.x
	}
	return g.x + g.w
}

// at finds the column at x, and the column whose edge x is on (-1 for
// none).
func (h *tableHeaderElem[K]) at(x float32) (col, edge int) {
	col, edge = -1, -1
	for _, g := range h.n.tab.geo {
		if e := h.edgeX(g); x >= e-4 && x < e+4 {
			edge = g.col
		}
		if x >= g.x && x < g.x+g.w {
			col = g.col
		}
	}
	return col, edge
}

func (h *tableHeaderElem[K]) Event(cx *ui.Ctx, ev ui.Event) bool {
	p, ok := ev.(ui.PointerEvent)
	if !ok {
		return false
	}
	tb := h.n.tab
	col, edge := h.at(p.Pos.X)
	switch p.Kind {
	case ui.PointerMove:
		if tb.resizing >= 0 {
			d := p.Pos.X - tb.resizeX
			if tb.rtl {
				d = -d
			}
			w := max(tb.resizeW+d, tb.minWidth(tb.resizing))
			if w != tb.widths[tb.resizing] {
				tb.widths[tb.resizing] = w
				tb.relayoutRows()
			}
			return true
		}
		if edge != tb.hoverEdge {
			tb.hoverEdge = edge
			cx.Rebuild()
		}
	case ui.PointerLeave:
		if tb.hoverEdge >= 0 && tb.resizing < 0 {
			tb.hoverEdge = -1
			cx.Rebuild()
		}
	case ui.PointerPress:
		if p.Button != ui.ButtonLeft {
			return false
		}
		if edge >= 0 {
			tb.resizing, tb.resizeX = edge, p.Pos.X
			for _, g := range tb.geo {
				if g.col == edge {
					tb.resizeW = g.w
				}
			}
			cx.CapturePointer()
			cx.Rebuild()
			return true
		}
		h.press = col
		return col >= 0
	case ui.PointerRelease:
		if tb.resizing >= 0 {
			r := tb.resizing
			tb.resizing = -1
			cx.ReleasePointer()
			cx.Rebuild()
			if tb.n.OnResize != nil {
				tb.n.OnResize(r, tb.widths[r])
				tb.cx.Changed()
			}
			return true
		}
		if h.press >= 0 && h.press == col {
			h.sort(col)
		}
		h.press = -1
		return true
	case ui.PointerCancel:
		tb.resizing, h.press = -1, -1
		cx.Rebuild()
	}
	return false
}

// A row.

type tableRowNode[K comparable] struct {
	tab            *tableElem[K]
	i              int
	key            K
	cells          []TableCell
	cols           []int
	selected, ring bool
	editCol        int
}

func (tableRowNode[K]) NewElement() ui.Element { return &tableRowElem[K]{} }

type tableRowElem[K comparable] struct {
	n tableRowNode[K]
}

func (e *tableRowElem[K]) Update(cx *ui.Ctx, n ui.Node) {
	e.n = n.(tableRowNode[K])
	tb := e.n.tab
	c := &tb.t.Colors
	kids := make([]ui.Node, len(e.n.cells))
	for j, cell := range e.n.cells {
		col := e.n.cols[j]
		if col == e.n.editCol {
			kids[j] = tableEditor[K]{tab: tb}
			continue
		}
		fg := cell.Color
		if fg == 0 {
			fg = c.OnSurface
			if e.n.selected {
				fg = c.OnSecondaryContainer
			}
		}
		var parts []ui.Node
		if !cell.Icon.IsZero() {
			ic := cell.IconColor
			if ic == 0 {
				ic = c.OnSurfaceVariant
			}
			parts = append(parts, Icon{Icon: cell.Icon, Size: 20, Color: ic})
		}
		parts = append(parts, ui.Expanded(Text{Text: cell.Text, Style: BodyMedium, Color: fg, MaxLines: 1,
			Align: tb.n.Columns[col].Align}))
		row := ui.Row(parts...)
		row.Gap, row.Cross = 8, ui.CrossCenter
		kids[j] = ui.Describe(ui.Semantics{Role: ui.RoleCell, Label: cell.Text, Merge: true}, row)
	}
	cx.SetChildren(kids...)
	cx.Redraw()
}

func (e *tableRowElem[K]) Layout(cx *ui.Ctx, c ui.Constraints) ui.Size {
	tb := e.n.tab
	sz := ui.Size{W: c.Max.W, H: tb.rowH}
	for j := range e.n.cells {
		if j >= len(tb.geo) || j >= cx.Len() {
			break
		}
		g := tb.geo[j]
		w := max(g.w-2*tablePad, 0)
		pad := float32(tablePad)
		if e.n.cols[j] == e.n.editCol {
			w += tablePad // the field's own padding
			pad /= 2
		}
		k := cx.Child(j)
		s := k.Layout(ui.Constraints{Min: ui.Size{W: w}, Max: ui.Size{W: w, H: sz.H}})
		k.Place(paint.Pt(g.x+pad, (sz.H-s.H)/2))
	}
	return c.Constrain(sz)
}

func (e *tableRowElem[K]) Paint(cx *ui.Ctx, l *paint.List) {
	tb := e.n.tab
	tb.painted[e.n.i] = cx
	c := &tb.t.Colors
	sz := cx.Size()
	bg := paint.RoundRect(paint.XYWH(4, 2, sz.W-8, sz.H-4), 8)
	if e.n.selected {
		l.FillRRect(bg, paint.Solid(c.SecondaryContainer))
	}
	if cx.Hovered() && !tb.dragging {
		l.FillRRect(bg, paint.Solid(c.OnSurface.WithAlpha(tb.t.State.Hover)))
	}
	if e.n.ring {
		l.StrokeRRect(paint.RoundRect(bg.Rect.Inset(1.5), 6.5), paint.Stroke{Width: 3}, paint.Solid(c.Secondary))
	}
	l.PushClipRect(paint.XYWH(0, 0, sz.W, sz.H))
	for j := range cx.Len() {
		if j < len(tb.geo) {
			g := tb.geo[j]
			l.PushClipRect(paint.XYWH(g.x, 0, g.w, sz.H))
			cx.Child(j).Paint(l)
			l.Pop()
		}
	}
	l.Pop()
}

func (e *tableRowElem[K]) Event(cx *ui.Ctx, ev ui.Event) bool {
	p, ok := ev.(ui.PointerEvent)
	if !ok {
		return false
	}
	tb := e.n.tab
	wp := cx.ToWindow(p.Pos)
	switch p.Kind {
	case ui.PointerEnter, ui.PointerLeave:
		cx.Redraw()
	case ui.PointerPress:
		if cx.Env().Behavior.IsContextClick(p) {
			tb.cx.Focus()
			if !tb.sel[e.n.key] {
				tb.selectOnly(e.n.i)
			} else {
				tb.cur = e.n.key
			}
			tb.menu.onRow = true
			return false // the context menu around opens
		}
		if p.Button != ui.ButtonLeft {
			return false
		}
		if p.Clicks == 2 && p.Mods == 0 {
			tb.activate()
			return true
		}
		tb.press(e.n.i, p, wp)
		return true
	case ui.PointerMove:
		if p.Buttons&ui.ButtonLeft != 0 {
			tb.move(wp)
			return true
		}
	case ui.PointerRelease:
		if tb.pressRow >= 0 {
			tb.release()
			return true
		}
	case ui.PointerCancel:
		tb.endDrag(false)
		return true
	}
	return false
}

// Semantics implements ui.Semanticer: a row with its position, which
// screen readers can select.
func (e *tableRowElem[K]) Semantics(*ui.Ctx) ui.Semantics {
	label := ""
	if len(e.n.cells) > 0 {
		label = e.n.cells[0].Text
	}
	tb := e.n.tab
	return ui.Semantics{Role: ui.RoleRow, Label: label, Selected: e.n.selected,
		Index: e.n.i + 1, Count: len(tb.n.Rows),
		OnActivate: func() {
			if e.n.i < len(tb.n.Rows) {
				tb.selectOnly(e.n.i)
			}
		}}
}

// The editor of a cell.

type tableEditor[K comparable] struct{ tab *tableElem[K] }

func (tableEditor[K]) NewElement() ui.Element { return &tableEditorElem[K]{} }

type tableEditorElem[K comparable] struct {
	ui.PassThrough
	tab *tableElem[K]
	had bool // the focus was inside
}

func (e *tableEditorElem[K]) Update(cx *ui.Ctx, n ui.Node) {
	e.tab = n.(tableEditor[K]).tab
	tb := e.tab
	c := &tb.t.Colors
	ed := tb.edit
	if ed == nil {
		cx.SetChildren(ui.Box{})
		return
	}
	in := ui.TextInput{Value: &ed.text, Style: tb.t.Type.BodyMedium, Color: c.OnSurface,
		CaretColor: c.Primary, SelectionColor: c.Primary.WithAlpha(0.3),
		OnSubmit: func() { tb.endEdit(true); tb.cx.Focus() },
		OnKey: func(k ui.KeyEvent) bool {
			if k.Key == key.Escape && k.Has(0) {
				tb.endEdit(false)
				tb.cx.Focus()
				return true
			}
			return false
		}}
	cx.SetChildren(ui.Box{Padding: ui.Insets{Left: 8, Right: 8, Top: 6, Bottom: 6}, Color: c.SurfaceContainerHighest,
		Radius: 4, Child: ui.AutoFocus{Child: in}})
}

func (e *tableEditorElem[K]) Paint(cx *ui.Ctx, l *paint.List) {
	cx.PaintChildren(l)
	c := &e.tab.t.Colors
	sz := cx.Size()
	l.StrokeRRect(paint.RoundRect(paint.XYWH(0.5, 0.5, sz.W-1, sz.H-1), 4), paint.Stroke{Width: 1}, paint.Solid(c.Primary))
	// A click elsewhere takes the focus away: that commits.
	in := cx.FocusWithin()
	if e.had && !in && e.tab.edit != nil {
		e.tab.endEdit(true)
	}
	e.had = in
}

// Semantics implements ui.Semanticer.
func (e *tableEditorElem[K]) Semantics(*ui.Ctx) ui.Semantics {
	return ui.Semantics{Role: ui.RoleCell}
}
