package m3

import (
	"math"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/mago-ui/mago/m3/icons"
	"github.com/mago-ui/mago/paint"
	"github.com/mago-ui/mago/text"
	"github.com/mago-ui/mago/theme"
	"github.com/mago-ui/mago/ui"
	"github.com/mago-ui/mago/ui/key"
)

// TreeItem is what a row of a Tree shows.
type TreeItem struct {
	Label string
	Icon  icons.Icon
	// IconColor is OnSurfaceVariant unless set: folders, places and
	// kinds of nodes can have colors of their own.
	IconColor paint.Color
	// Detail is secondary text after the label, cut short to fit: an
	// address, a path.
	Detail string
	// Count shows at the end when above zero: how many items a folder
	// holds.
	Count int
	// Badge is a small icon at the end: a favorite, a warning.
	Badge      icons.Icon
	BadgeColor paint.Color
	BadgeLabel string // names the badge for screen readers
}

// DropPos is where a dragged row lands relative to the row under it.
type DropPos uint8

// Drop positions.
const (
	DropBefore DropPos = iota
	DropInto
	DropAfter
)

// Tree shows a hierarchy as indented rows that expand and collapse, on a
// virtual list: only the rows in view are built, so a tree of thousands
// of nodes costs what a screenful does. It fills the space given, which
// must have a bounded height.
//
// The tree is one stop for Tab. The arrows move the selection (Right
// opens a node or goes to its first child, Left closes it or goes to its
// parent), Home and End go to the ends, Enter activates, and typing
// jumps to the next row whose label starts with the letters typed. A
// click selects; a click on the arrow or a double click on a node opens
// or closes it, and a double click activates when OnActivate is set.
//
// Nodes are keys of type K. Children returns a node's children (none for
// a leaf); Expanded and OnExpand hold which nodes are open, so the owner
// keeps that state. Selected is the selected node: when the zero K is a
// node of the tree, it starts selected.
//
// With OnDrop set, rows drag: a drag shows where the row would land
// (before, into or after the row under the pointer) where CanDrop allows
// it, scrolls near the edges, and Escape cancels it. A node never lands
// in itself or its descendants.
//
// Extension: M3 has no tree: rows follow the M3 list item, selection the
// navigation drawer's active indicator.
type Tree[K comparable] struct {
	Roots      []K
	Children   func(K) []K
	Item       func(K) TreeItem
	Expanded   func(K) bool
	OnExpand   func(K, bool)
	Selected   K
	OnSelect   func(K)
	OnActivate func(K)
	CanDrop    func(drag, target K, pos DropPos) bool
	OnDrop     func(drag, target K, pos DropPos)
	Label      string
	// Menu gives the context menu of a node. A right click (a Control
	// click on macOS) selects the row and opens it at the pointer; the
	// Menu key and Shift+F10 open the selected row's at the row.
	// EmptyMenu opens on a right click below the rows: New folder.
	Menu      func(K) []MenuItem
	EmptyMenu []MenuItem
}

// NewElement implements ui.Node.
func (Tree[K]) NewElement() ui.Element { return &treeMenuElem[K]{st: &treeMenuState[K]{}} }

// treeMenuState is what the tree tells its context menu: the row a
// right click or the Menu key fell on, and where it is.
type treeMenuState[K comparable] struct {
	onRow bool
	key   K
	tree  *treeElem[K]
}

// treeMenuElem puts the context menu around the tree, where the keys of
// the focused tree reach it.
type treeMenuElem[K comparable] struct {
	ui.PassThrough
	st *treeMenuState[K]
}

func (e *treeMenuElem[K]) Update(cx *ui.Ctx, n ui.Node) {
	t := n.(Tree[K])
	st := e.st
	inner := treeInner[K]{n: t, st: st}
	if t.Menu == nil && t.EmptyMenu == nil {
		cx.SetChildren(inner)
		return
	}
	cx.SetChildren(ContextMenu{Child: inner,
		OnOpen: func() []MenuItem {
			onRow := st.onRow
			st.onRow = false // the next press below the rows is on none
			if onRow && t.Menu != nil {
				return t.Menu(st.key)
			}
			if onRow {
				return nil
			}
			return t.EmptyMenu
		},
		KeyAt: func() (paint.Point, bool) {
			tr := st.tree
			if tr == nil {
				return paint.Point{}, false
			}
			i := tr.selected()
			rc, ok := tr.painted[i]
			if i < 0 || !ok {
				return paint.Point{}, false
			}
			s := rc.Size()
			return rc.ToWindow(paint.Pt(min(s.W/2, 120), s.H)), true
		}})
}

// treeInner is the tree itself, inside its context menu.
type treeInner[K comparable] struct {
	n  Tree[K]
	st *treeMenuState[K]
}

func (treeInner[K]) NewElement() ui.Element { return &treeElem[K]{} }

const (
	treeIndent = 20
	treePad    = 8 // before the first level
	treeArrow  = 24
)

type treeRow[K comparable] struct {
	key    K
	depth  int
	kids   bool
	open   bool
	parent int // index of the parent row, -1 at the top
}

type treeElem[K comparable] struct {
	rowH     float32 // the row height at the theme's density: 48 dp at 0
	n        Tree[K]
	menu     *treeMenuState[K]
	cx       *ui.Ctx
	t        *theme.Theme
	rtl      bool
	rows     []treeRow[K]
	index    map[K]int
	scroller ui.ListScroller
	// Rows painted in the last frame, by index: for hit testing drags
	// and drawing drop marks.
	painted map[int]*ui.Ctx

	// Type-ahead.
	typed  string
	typeAt time.Duration

	// Drag and drop.
	pressRow int // the row pressed, -1 for none
	pressAt  paint.Point
	dragging bool
	pointer  paint.Point // in window coordinates
	target   int         // the row under the pointer, -1 for none
	pos      DropPos
	valid    bool
}

func (e *treeElem[K]) Update(cx *ui.Ctx, n ui.Node) {
	in := n.(treeInner[K])
	e.n, e.menu, e.cx = in.n, in.st, cx
	e.menu.tree = e
	e.t = theme.Of(cx)
	e.rowH = dense(e.t, 48)
	e.rtl = ui.LocaleOf(cx).RTL
	if e.painted == nil {
		e.painted = map[int]*ui.Ctx{}
		e.pressRow = -1
	}
	e.flatten()
	ring := cx.FocusVisible()
	cx.SetChildren(ui.List{Count: len(e.rows), ItemHeight: e.rowH, Scroller: &e.scroller,
		BarColor: e.t.Colors.OnSurfaceVariant.WithAlpha(0.4),
		Key:      func(i int) any { return e.rows[i].key },
		Item: func(i int) ui.Node {
			r := e.rows[i]
			sel := r.key == e.n.Selected
			return treeRowNode[K]{tree: e, i: i, row: r, item: e.item(r.key), selected: sel, ring: sel && ring}
		}})
	cx.SetFocusable(true)
	switch {
	case e.dragging && e.valid:
		cx.SetCursor(ui.CursorGrabbing)
	case e.dragging:
		cx.SetCursor(ui.CursorNotAllowed)
	default:
		cx.SetCursor(ui.CursorDefault)
	}
}

func (e *treeElem[K]) item(k K) TreeItem {
	if e.n.Item == nil {
		return TreeItem{}
	}
	return e.n.Item(k)
}

// flatten lists the rows in view order: the roots and, under open
// nodes, their children.
func (e *treeElem[K]) flatten() {
	e.rows = e.rows[:0]
	if e.index == nil {
		e.index = map[K]int{}
	}
	clear(e.index)
	var walk func(keys []K, depth, parent int)
	walk = func(keys []K, depth, parent int) {
		for _, k := range keys {
			var kids []K
			if e.n.Children != nil {
				kids = e.n.Children(k)
			}
			open := len(kids) > 0 && e.n.Expanded != nil && e.n.Expanded(k)
			e.index[k] = len(e.rows)
			e.rows = append(e.rows, treeRow[K]{key: k, depth: depth, kids: len(kids) > 0, open: open, parent: parent})
			if open {
				walk(kids, depth+1, len(e.rows)-1)
			}
		}
	}
	walk(e.n.Roots, 0, -1)
}

func (e *treeElem[K]) selected() int {
	if i, ok := e.index[e.n.Selected]; ok {
		return i
	}
	return -1
}

func (e *treeElem[K]) selectRow(i int) {
	if i < 0 || i >= len(e.rows) {
		return
	}
	if e.n.OnSelect != nil && e.rows[i].key != e.n.Selected {
		e.n.OnSelect(e.rows[i].key)
	}
	e.scroller.Reveal(i)
	e.cx.Changed()
}

func (e *treeElem[K]) setOpen(i int, open bool) {
	if r := e.rows[i]; r.kids && r.open != open && e.n.OnExpand != nil {
		e.n.OnExpand(r.key, open)
		e.cx.Changed()
	}
}

func (e *treeElem[K]) activate(i int) {
	switch {
	case e.n.OnActivate != nil:
		e.n.OnActivate(e.rows[i].key)
		e.cx.Changed()
	case e.rows[i].kids:
		e.setOpen(i, !e.rows[i].open)
	}
}

func (e *treeElem[K]) Layout(cx *ui.Ctx, c ui.Constraints) ui.Size {
	s := cx.Child(0).Layout(c)
	cx.Child(0).Place(paint.Point{})
	return s
}

// Semantics implements ui.Semanticer.
func (e *treeElem[K]) Semantics(*ui.Ctx) ui.Semantics {
	return ui.Semantics{Role: ui.RoleTree, Label: e.n.Label}
}

func (e *treeElem[K]) Event(cx *ui.Ctx, ev ui.Event) bool {
	switch ev := ev.(type) {
	case ui.FocusEvent:
		cx.Rebuild() // the ring on the selected row
	case ui.KeyEvent:
		if !ev.Pressed {
			return false
		}
		return e.key(ev)
	case ui.TextEvent:
		return e.typeAhead(ev.Text)
	case ui.PointerEvent:
		// The rest of a drag, once the tree took it from the row.
		switch {
		case !e.dragging:
		case ev.Kind == ui.PointerMove && ev.Buttons&ui.ButtonLeft != 0:
			e.move(cx.ToWindow(ev.Pos))
			return true
		case ev.Kind == ui.PointerRelease:
			e.endDrag(true)
			return true
		case ev.Kind == ui.PointerCancel:
			e.endDrag(false)
			return true
		}
	}
	return false
}

func (e *treeElem[K]) key(ev ui.KeyEvent) bool {
	if ev.Key == key.Escape && e.dragging {
		e.endDrag(false)
		return true
	}
	menuKey := ev.Key == key.ContextMenu && ev.Has(0) || ev.Key == key.F10 && ev.Has(key.ModShift)
	if menuKey { // the selected row's menu, which the context menu around opens
		if i := e.selected(); i >= 0 {
			e.menu.onRow, e.menu.key = true, e.rows[i].key
		}
		return false
	}
	if !ev.Has(0) || len(e.rows) == 0 {
		return false
	}
	i := e.selected()
	right, left := key.Right, key.Left
	if e.rtl {
		right, left = left, right
	}
	switch ev.Key {
	case key.Down:
		e.selectRow(min(i+1, len(e.rows)-1))
	case key.Up:
		e.selectRow(max(i-1, 0))
	case key.Home:
		e.selectRow(0)
	case key.End:
		e.selectRow(len(e.rows) - 1)
	case key.PageDown, key.PageUp:
		page := max(int(e.cx.Size().H/e.rowH)-1, 1)
		if ev.Key == key.PageUp {
			page = -page
		}
		e.selectRow(min(max(i+page, 0), len(e.rows)-1))
	case right:
		switch {
		case i < 0:
			e.selectRow(0)
		case e.rows[i].kids && !e.rows[i].open:
			e.setOpen(i, true)
		case e.rows[i].open:
			e.selectRow(i + 1)
		}
	case left:
		switch {
		case i < 0:
			e.selectRow(0)
		case e.rows[i].open:
			e.setOpen(i, false)
		case e.rows[i].parent >= 0:
			e.selectRow(e.rows[i].parent)
		}
	case key.Enter, key.NumpadEnter:
		if i >= 0 {
			e.activate(i)
		}
	default:
		return false
	}
	return true
}

// typeAhead selects the next row whose label starts with what was typed
// in the last second.
func (e *treeElem[K]) typeAhead(s string) bool {
	if s == "" || s == " " && e.typed == "" || len(e.rows) == 0 {
		return false
	}
	now := e.cx.Now()
	if now-e.typeAt > time.Second {
		e.typed = ""
	}
	e.typeAt = now
	e.typed += strings.ToLower(s)
	start := max(e.selected(), 0)
	if utf8.RuneCountInString(e.typed) == 1 {
		start++ // a first letter moves on to the next match
	}
	for j := range len(e.rows) {
		i := (start + j) % len(e.rows)
		if strings.HasPrefix(strings.ToLower(e.item(e.rows[i].key).Label), e.typed) {
			e.selectRow(i)
			return true
		}
	}
	return true
}

// Dragging.

func (e *treeElem[K]) press(i int, wp paint.Point) {
	e.cx.Focus()
	e.selectRow(i)
	e.pressRow, e.pressAt = i, wp
}

func (e *treeElem[K]) move(wp paint.Point) {
	if e.pressRow < 0 || e.n.OnDrop == nil {
		return
	}
	if !e.dragging {
		d := wp.Sub(e.pressAt)
		if d.X*d.X+d.Y*d.Y <= 16 {
			return
		}
		e.dragging = true
		e.cx.CapturePointer() // rows scroll away; the tree stays
	}
	e.pointer = wp
	e.findTarget()
	e.cx.Rebuild() // the cursor
	e.cx.Redraw()
}

// findTarget finds the row under the pointer and where a drop would
// land on it.
func (e *treeElem[K]) findTarget() {
	e.target, e.valid = -1, false
	for i, c := range e.painted {
		p := c.FromWindow(e.pointer)
		h := c.Size().H
		if p.Y < 0 || p.Y >= h || i >= len(e.rows) {
			continue
		}
		e.target = i
		switch f := p.Y / h; {
		case f < 0.25 || !e.rows[i].kids && f < 0.5:
			e.pos = DropBefore
		case f > 0.75 || !e.rows[i].kids:
			e.pos = DropAfter
		default:
			e.pos = DropInto
		}
		break
	}
	if e.target < 0 {
		return
	}
	// Not into itself or its descendants.
	for j := e.target; j >= 0; j = e.rows[j].parent {
		if j == e.pressRow {
			return
		}
	}
	drag, target := e.rows[e.pressRow].key, e.rows[e.target].key
	e.valid = e.n.CanDrop == nil || e.n.CanDrop(drag, target, e.pos)
}

func (e *treeElem[K]) endDrag(drop bool) {
	if e.dragging && drop && e.valid && e.n.OnDrop != nil {
		e.n.OnDrop(e.rows[e.pressRow].key, e.rows[e.target].key, e.pos)
	}
	e.dragging, e.pressRow, e.target = false, -1, -1
	e.cx.Changed()
}

func (e *treeElem[K]) Paint(cx *ui.Ctx, l *paint.List) {
	clear(e.painted)
	cx.PaintChildren(l)
	if !e.dragging {
		return
	}
	// Scroll near the edges, and find the target again under the
	// scrolled rows.
	sz := cx.Size()
	p := cx.FromWindow(e.pointer)
	switch {
	case p.Y < 24:
		e.scroller.ScrollBy(-8)
	case p.Y > sz.H-24:
		e.scroller.ScrollBy(8)
	}
	if p.Y < 24 || p.Y > sz.H-24 {
		cx.RedrawAt(cx.Now() + 16*time.Millisecond)
		e.findTarget()
	}
	c := &e.t.Colors
	if r, ok := e.painted[e.target]; ok && e.valid {
		o := cx.FromWindow(r.ToWindow(paint.Point{}))
		rs := r.Size()
		x0 := treePad + float32(e.rows[e.target].depth)*treeIndent
		x1 := rs.W - 8
		if e.rtl {
			x0, x1 = 8, rs.W-x0
		}
		switch e.pos {
		case DropInto:
			l.StrokeRRect(paint.RoundRect(paint.XYWH(o.X+4, o.Y+1, rs.W-8, rs.H-2), 8), paint.Stroke{Width: 2}, paint.Solid(c.Primary))
		default:
			y := o.Y
			if e.pos == DropAfter {
				y += rs.H
			}
			l.FillRect(paint.Rect{X0: o.X + x0, Y0: y - 1, X1: o.X + x1, Y1: y + 1}, paint.Solid(c.Primary))
			var dot paint.Path
			end := x0
			if e.rtl {
				end = x1
			}
			dot.Circle(o.X+end, y, 4)
			l.Fill(&dot, paint.NonZero, paint.Solid(c.Primary))
		}
	}
	// The dragged row's label follows the pointer.
	if e.pressRow >= 0 && e.pressRow < len(e.rows) {
		lay := cx.Env().Fonts.Layout(e.item(e.rows[e.pressRow].key).Label, text.Params{Style: e.t.Type.LabelLarge})
		tw, th := lay.Size()
		r := paint.RoundRect(paint.XYWH(p.X+12, p.Y+12, tw+24, 32), 8)
		elevation(l, r, 2, c.Shadow)
		l.FillRRect(r, paint.Solid(c.SurfaceContainerHigh))
		lay.Draw(l, paint.Pt(r.Rect.X0+12, r.Rect.Y0+(32-th)/2), paint.Solid(c.OnSurface))
	}
}

// treeRowNode is a row of a tree.
type treeRowNode[K comparable] struct {
	tree           *treeElem[K]
	i              int
	row            treeRow[K]
	item           TreeItem
	selected, ring bool
}

func (treeRowNode[K]) NewElement() ui.Element { return &treeRowElem[K]{} }

type treeRowElem[K comparable] struct {
	ui.PassThrough
	n    treeRowNode[K]
	turn markAnim // the arrow turning as the node opens
}

func (e *treeRowElem[K]) Update(cx *ui.Ctx, n ui.Node) {
	e.n = n.(treeRowNode[K])
	tr, it := e.n.tree, e.n.item
	t := tr.t
	c := &t.Colors
	var kids []ui.Node
	if !it.Icon.IsZero() {
		col := it.IconColor
		if col == 0 {
			col = c.OnSurfaceVariant
		}
		kids = append(kids, Icon{Icon: it.Icon, Size: 20, Color: col})
	}
	fg := c.OnSurface
	if e.n.selected {
		fg = c.OnSecondaryContainer
	}
	kids = append(kids, ui.Expand{Flex: 3, Child: Text{Text: it.Label, Style: LabelLarge, Color: fg, MaxLines: 1}})
	if it.Detail != "" {
		kids = append(kids, ui.Expand{Flex: 2, Child: Text{Text: it.Detail, Style: BodySmall, Color: c.OnSurfaceVariant, MaxLines: 1}})
	}
	if it.Count > 0 {
		kids = append(kids, Text{Text: strconv.Itoa(it.Count), Style: LabelSmall, Color: c.OnSurfaceVariant})
	}
	if !it.Badge.IsZero() {
		col := it.BadgeColor
		if col == 0 {
			col = c.Primary
		}
		kids = append(kids, Icon{Icon: it.Badge, Size: 18, Color: col, Label: it.BadgeLabel})
	}
	row := ui.Row(kids...)
	row.Gap, row.Cross = 8, ui.CrossCenter
	lead := e.lead() + treeArrow + 4
	cx.SetChildren(ui.Box{Width: ui.Inf, Height: tr.rowH, Align: ui.CenterStart,
		Padding: ui.Insets{Left: lead, Right: 12}, Child: row})
	cx.Redraw()
}

// lead is where the arrow starts, from the row's start.
func (e *treeRowElem[K]) lead() float32 {
	return treePad + float32(e.n.row.depth)*treeIndent
}

func (e *treeRowElem[K]) Paint(cx *ui.Ctx, l *paint.List) {
	tr := e.n.tree
	tr.painted[e.n.i] = cx
	c := &tr.t.Colors
	sz := cx.Size()
	bg := paint.RoundRect(paint.XYWH(4, 2, sz.W-8, sz.H-4), 8)
	if e.n.selected {
		l.FillRRect(bg, paint.Solid(c.SecondaryContainer))
	}
	if cx.Hovered() && !tr.dragging {
		l.FillRRect(bg, paint.Solid(c.OnSurface.WithAlpha(tr.t.State.Hover)))
	}
	if e.n.ring {
		l.StrokeRRect(paint.RoundRect(bg.Rect.Inset(1.5), 6.5), paint.Stroke{Width: 3}, paint.Solid(c.Secondary))
	}
	// The arrow: pointing along the row when closed, down when open.
	if e.n.row.kids {
		var state uint8
		if e.n.row.open {
			state = 1
		}
		p := e.turn.progress(cx, state)
		if !e.n.row.open {
			p = 1 - p
		}
		closed := float32(-math.Pi / 2)
		if tr.rtl {
			closed = -closed
		}
		x := e.lead() + treeArrow/2
		if tr.rtl {
			x = sz.W - x
		}
		l.PushTransform(paint.Translate(x, sz.H/2).Mul(paint.Rotate(closed * (1 - p))).Mul(paint.Translate(-12, -12)))
		icons.ArrowDropDown.Draw(l, false, c.OnSurfaceVariant)
		l.Pop()
	}
	cx.PaintChildren(l)
}

// onArrow reports whether x (in the row) is on the arrow.
func (e *treeRowElem[K]) onArrow(cx *ui.Ctx, x float32) bool {
	a := e.lead()
	if e.n.tree.rtl {
		x = cx.Size().W - x
	}
	return e.n.row.kids && x >= a-4 && x < a+treeArrow+4
}

func (e *treeRowElem[K]) Event(cx *ui.Ctx, ev ui.Event) bool {
	p, ok := ev.(ui.PointerEvent)
	if !ok {
		return false
	}
	tr := e.n.tree
	wp := cx.ToWindow(p.Pos)
	switch p.Kind {
	case ui.PointerEnter, ui.PointerLeave:
		cx.Redraw()
	case ui.PointerPress:
		if cx.Env().Behavior.IsContextClick(p) {
			// Select the row and leave the press to the context menu
			// around the tree, which asks for the row's menu.
			tr.cx.Focus()
			tr.selectRow(e.n.i)
			tr.menu.onRow, tr.menu.key = true, e.n.row.key
			return false
		}
		if p.Button != ui.ButtonLeft {
			return false
		}
		switch {
		case e.onArrow(cx, p.Pos.X):
			tr.cx.Focus()
			tr.selectRow(e.n.i)
			tr.setOpen(e.n.i, !e.n.row.open)
		case p.Clicks == 2:
			tr.activate(e.n.i)
		default:
			tr.press(e.n.i, wp)
		}
		return true
	case ui.PointerMove:
		if p.Buttons&ui.ButtonLeft != 0 {
			tr.move(wp)
			return true
		}
	case ui.PointerRelease:
		if tr.pressRow >= 0 {
			tr.endDrag(true)
			return true
		}
	case ui.PointerCancel:
		tr.endDrag(false)
		return true
	}
	return false
}

// Semantics implements ui.Semanticer: a tree item with its level and
// state, which screen readers can select.
func (e *treeRowElem[K]) Semantics(*ui.Ctx) ui.Semantics {
	s := ui.Semantics{Role: ui.RoleTreeItem, Label: e.n.item.Label, Description: e.n.item.Detail,
		Selected: e.n.selected, Level: e.n.row.depth + 1, Merge: true,
		OnActivate: func() { e.n.tree.selectRow(e.n.i) }}
	if e.n.row.kids {
		s.Expanded = ui.ExpansionCollapsed
		if e.n.row.open {
			s.Expanded = ui.ExpansionExpanded
		}
	}
	return s
}
