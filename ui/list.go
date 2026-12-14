package ui

import (
	"reflect"

	"github.com/mago-ui/mago/paint"
)

// List shows Count items in a scrolling column and builds only the items
// in view: a list of a million rows costs what a screenful does. Item
// builds item i; it is called when the item scrolls into view and on
// every build of the list for the items in view.
//
// The list fills the space given; its height must be bounded. Items get
// the list's width and are as tall as they want, unless ItemHeight fixes
// it. With fixed heights the list jumps over items it does not show;
// otherwise it measures items as they come into view, and the scroll
// indicator is an estimate.
//
// An item scrolled out of view loses its element and the state in it,
// except the item with keyboard focus, which is kept.
type List struct {
	Count int
	Item  func(i int) Node
	// Key gives item i a stable identity, so that its element follows it
	// when items are inserted or removed; nil uses the index.
	Key        func(i int) any
	ItemHeight float32
	Gap        float32
	// BarColor is the color of the scroll position indicator; zero picks
	// a translucent gray.
	BarColor paint.Color
	// Scroller, if set, scrolls the list from outside: give the same one
	// in every build.
	Scroller *ListScroller
}

// ListScroller scrolls a List from outside it: to keep the row the
// keyboard moved to in view, to scroll while dragging near an edge.
// Requests take effect at the next layout.
type ListScroller struct {
	cx     *Ctx
	reveal int // the row to bring into view, or -1
	by     float32
}

// Reveal scrolls as little as needed to show row i whole.
func (s *ListScroller) Reveal(i int) {
	s.reveal = i + 1 // 0 is no request
	s.relayout()
}

// ScrollBy scrolls by dy logical pixels; positive shows what is below.
func (s *ListScroller) ScrollBy(dy float32) {
	s.by += dy
	s.relayout()
}

func (s *ListScroller) relayout() {
	if s.cx != nil && s.cx.mounted {
		s.cx.Relayout()
	}
}

// NewElement implements Node.
func (List) NewElement() Element { return &virtElem{src: &listSrc{}} }

// Grid shows Count items in a scrolling grid, row by row, and builds only
// the rows in view, like List. Columns fixes the number of columns;
// otherwise as many columns at least MinItemWidth wide fit as there is
// room for. Columns share the width equally; a row is as tall as its
// tallest item, unless RowHeight fixes it.
type Grid struct {
	Count        int
	Item         func(i int) Node
	Key          func(i int) any
	Columns      int
	MinItemWidth float32
	RowHeight    float32
	Gap          float32
	BarColor     paint.Color
}

// NewElement implements Node.
func (Grid) NewElement() Element { return &virtElem{src: &gridSrc{}} }

// virtSource is what a virtElem shows: rows of a List or a Grid.
type virtSource interface {
	set(n Node)
	// prepare is called with the width before a layout; it reports
	// whether the rows changed and must be built again.
	prepare(width float32) bool
	count() int
	key(i int) any
	node(i int) Node
	extent() float32 // a fixed row height, or 0
	gap() float32
	bar() paint.Color
}

type listSrc struct{ n List }

func (s *listSrc) set(n Node)           { s.n = n.(List) }
func (s *listSrc) prepare(float32) bool { return false }
func (s *listSrc) count() int           { return s.n.Count }
func (s *listSrc) extent() float32      { return s.n.ItemHeight }
func (s *listSrc) gap() float32         { return s.n.Gap }
func (s *listSrc) bar() paint.Color     { return s.n.BarColor }
func (s *listSrc) scroller() *ListScroller {
	return s.n.Scroller
}
func (s *listSrc) node(i int) Node { return s.n.Item(i) }
func (s *listSrc) key(i int) any   { return itemKey(s.n.Key, i) }
func itemKey(f func(int) any, i int) any {
	if f != nil {
		return f(i)
	}
	return i
}

type gridSrc struct {
	n    Grid
	cols int
}

// gridRowKey identifies a row by the key of its first item and the
// column count.
type gridRowKey struct {
	cols  int
	first any
}

func (s *gridSrc) set(n Node)       { s.n = n.(Grid) }
func (s *gridSrc) extent() float32  { return s.n.RowHeight }
func (s *gridSrc) gap() float32     { return s.n.Gap }
func (s *gridSrc) bar() paint.Color { return s.n.BarColor }

func (s *gridSrc) prepare(width float32) bool {
	cols := s.n.Columns
	if cols <= 0 {
		cols = 1
		if w := s.n.MinItemWidth; w > 0 && width < Inf {
			cols = max(int((width+s.n.Gap)/(w+s.n.Gap)), 1)
		}
	}
	changed := cols != s.cols
	s.cols = cols
	return changed
}

func (s *gridSrc) count() int {
	if s.cols == 0 {
		s.prepare(Inf)
	}
	return (s.n.Count + s.cols - 1) / s.cols
}

func (s *gridSrc) key(r int) any {
	return gridRowKey{s.cols, itemKey(s.n.Key, r*s.cols)}
}

func (s *gridSrc) node(r int) Node {
	cells := make([]Node, s.cols)
	for j := range cells {
		i := r*s.cols + j
		if i < s.n.Count {
			cells[j] = Expanded(Key(itemKey(s.n.Key, i), orEmpty(s.n.Item(i))))
		} else {
			cells[j] = Spacer() // the last row keeps the column widths
		}
	}
	return Flex{Axis: Horizontal, Gap: s.n.Gap, Children: cells}
}

func orEmpty(n Node) Node {
	if n == nil {
		return Box{}
	}
	return n
}

// virtElem scrolls rows and builds those in view. Its scroll position is
// an anchor: the first row in view and how far it is scrolled above the
// top, so that rows of unknown height above it never need measuring.
type virtElem struct {
	src   virtSource
	first int     // the anchor row
	off   float32 // how far the anchor row is scrolled above the top, >= 0
	idx   []int   // the row of each child
	pool  map[any]*Ctx
	stale bool // reused rows must be built again
	// outdated rows were not built in the last Update: kept for layout to
	// reuse, they are built again before.
	outdated map[*Ctx]bool

	atStart, atEnd bool
	avg            float32 // the average height of the rows in view
}

func (*virtElem) preciseLayout() {}

// Semantics implements Semanticer.
func (*virtElem) Semantics(*Ctx) Semantics { return Semantics{Role: RoleList} }

func (v *virtElem) Update(cx *Ctx, n Node) {
	v.src.set(n)
	if s, ok := v.src.(*listSrc); ok && s.n.Scroller != nil {
		s.n.Scroller.cx = cx
	}
	cx.SetClip(true)
	// Build the rows in view again; layout finds the rest.
	v.begin(cx)
	v.stale = true
	var kids []*Ctx
	var idx []int
	for _, i := range v.idx {
		if i >= 0 && i < v.src.count() { // not the focused row out of view
			kids = append(kids, v.get(cx, i))
			idx = append(idx, i)
		}
	}
	v.stale = false
	// Keep the other rows for layout, which may need them: after an
	// insertion the rows in view are not the ones that were.
	if v.outdated == nil {
		v.outdated = map[*Ctx]bool{}
	}
	shown := make(map[*Ctx]bool, len(kids))
	for _, c := range kids {
		shown[c] = true
	}
	for k, c := range v.pool {
		delete(v.pool, k)
		if !shown[c] && c.mounted {
			v.outdated[c] = true
			kids = append(kids, c)
			idx = append(idx, -1)
		}
	}
	cx.kids, v.idx = kids, idx
	cx.Relayout()
}

// begin puts the children in the pool for get.
func (v *virtElem) begin(cx *Ctx) {
	if v.pool == nil {
		v.pool = map[any]*Ctx{}
	}
	for _, c := range cx.kids {
		v.pool[c.key] = c
	}
	cx.kids = nil
}

// get returns the element of row i, from the pool or new.
func (v *virtElem) get(cx *Ctx, i int) *Ctx {
	k := v.src.key(i)
	c := v.pool[k]
	if c != nil && !c.mounted {
		c = nil
	}
	if c != nil && !v.stale && !v.outdated[c] {
		return c
	}
	delete(v.outdated, c)
	n := orEmpty(v.src.node(i))
	if c != nil && c.typ == reflect.TypeOf(n) {
		c.update(Key(k, n))
		return c
	}
	if c != nil {
		c.unmount()
	}
	c = cx.mount(Key(k, n))
	v.pool[k] = c
	return c
}

// end makes kids the children and unmounts the rest of the pool, but for
// the row with keyboard focus.
func (v *virtElem) end(cx *Ctx, kids []*Ctx, idx []int) {
	shown := make(map[*Ctx]bool, len(kids))
	for _, c := range kids {
		shown[c] = true
	}
	for k, c := range v.pool {
		delete(v.pool, k)
		if shown[c] || !c.mounted {
			continue
		}
		if f := cx.w.focus; f != nil && c.contains(f) {
			kids = append(kids, c)
			idx = append(idx, -1) // kept out of view
			continue
		}
		delete(v.outdated, c)
		c.unmount()
	}
	cx.kids, v.idx = kids, idx
}

func (v *virtElem) Layout(cx *Ctx, c Constraints) Size {
	// Rows mounted now are laid out now: they need not mark the parents
	// for another layout or ask for another frame.
	cx.dirty = true
	needFrame := cx.w.needFrame
	defer func() { cx.w.needFrame = needFrame }()

	width, view := c.Max.W, c.Max.H
	if v.src.prepare(width) {
		v.stale = true
	}
	n, gap, fixed := v.src.count(), v.src.gap(), v.src.extent()
	rowC := Constraints{Min: Size{width, 0}, Max: Size{width, Inf}}
	if fixed > 0 {
		rowC = Tight(Size{width, fixed})
	}
	if width >= Inf {
		rowC.Min.W = 0
	}
	v.begin(cx)
	height := func(i int) float32 {
		if fixed > 0 {
			return fixed
		}
		return v.get(cx, i).Layout(rowC).H
	}

	if s, ok := v.src.(*listSrc); ok && s.n.Scroller != nil {
		v.scrollRequests(s.n.Scroller, n, gap, view, height)
	}
	var kids []*Ctx
	var idx []int
	var bottom float32
	for range 2 { // again if the end came into view with room under it
		if n == 0 {
			v.first, v.off = 0, 0
		}
		v.first = min(max(v.first, 0), max(n-1, 0))
		// Move the anchor up while its top is in view...
		if fixed > 0 && v.off < 0 {
			k := min(int(-v.off/(fixed+gap))+1, v.first)
			v.first -= k
			v.off += float32(k) * (fixed + gap)
		}
		for v.off < 0 && v.first > 0 {
			v.first--
			v.off += height(v.first) + gap
		}
		if v.first == 0 && v.off < 0 {
			v.off = 0
		}
		// ...and down while it is scrolled out of view.
		if fixed > 0 && n > 0 {
			k := min(int(v.off/(fixed+gap)), n-1-v.first)
			v.first += k
			v.off -= float32(k) * (fixed + gap)
		}
		for v.first < n-1 {
			h := height(v.first) + gap
			if v.off < h {
				break
			}
			v.off -= h
			v.first++
		}
		if n > 0 && v.first == n-1 {
			// Past the end; keep the offset small for float precision.
			v.off = min(v.off, height(v.first))
		}
		// Fill the view.
		kids, idx = kids[:0], idx[:0]
		y := -v.off
		i := v.first
		for ; i < n && (y < view || len(kids) == 0); i++ {
			k := v.get(cx, i)
			s := k.Layout(rowC)
			k.Place(paint.Pt(0, y))
			kids = append(kids, k)
			idx = append(idx, i)
			y += s.H + gap
		}
		bottom = y
		if len(kids) > 0 {
			bottom -= gap
		}
		v.atEnd = i == n && bottom <= view+0.5
		if !v.atEnd || bottom >= view || v.first == 0 && v.off <= 0 || view >= Inf {
			break
		}
		v.off -= view - bottom // scrolled past the end: pull back
	}
	v.atStart = v.first == 0 && v.off <= 0
	v.stale = false
	if len(kids) > 0 {
		v.avg = (bottom + v.off - gap*float32(len(kids)-1)) / float32(len(kids))
	}
	v.end(cx, kids, idx)
	for _, k := range cx.kids[len(kids):] {
		k.Layout(rowC) // the focused row, out of view
		k.Place(paint.Pt(0, -2*Inf))
	}
	if view >= Inf {
		view = max(bottom, 0)
	}
	return c.Constrain(Size{width, view})
}

// scrollRequests applies what a ListScroller asked for to the anchor.
func (v *virtElem) scrollRequests(s *ListScroller, n int, gap, view float32, height func(int) float32) {
	v.off += s.by
	s.by = 0
	i := s.reveal - 1
	s.reveal = 0
	if i < 0 || i >= n || view >= Inf {
		return
	}
	switch {
	case i <= v.first:
		v.first, v.off = i, 0
	case i-v.first > 1000:
		v.first, v.off = i, height(i)-view
	default:
		// The row's bottom in the view, from the anchor.
		y := -v.off
		for j := v.first; j < i; j++ {
			y += height(j) + gap
		}
		if bottom := y + height(i); bottom > view {
			v.off += bottom - view
		}
	}
}

func (v *virtElem) Paint(cx *Ctx, l *paint.List) {
	l.PushClipRect(paint.XYWH(0, 0, cx.size.W, cx.size.H))
	cx.PaintChildren(l)
	l.Pop()
	// The position indicator, from the average row height.
	if v.atStart && v.atEnd {
		return
	}
	gap := v.src.gap()
	h := v.src.extent()
	if h == 0 {
		h = v.avg
	}
	view := cx.size.H
	total := float32(v.src.count())*(h+gap) - gap
	before := float32(v.first)*(h+gap) + v.off
	if v.atEnd {
		before = total - view
	}
	if total <= view || h <= 0 {
		return
	}
	c := v.src.bar()
	if c == 0 {
		c = paint.Hex(0x79747E).WithAlpha(0.5)
	}
	length := max(view*view/total, 24)
	at := (view - length) * min(max(before/(total-view), 0), 1)
	const thick, inset = 4, 2
	l.FillRRect(paint.RoundRect(paint.XYWH(cx.size.W-thick-inset, at, thick, length), thick/2), paint.Solid(c))
}

func (v *virtElem) Event(cx *Ctx, e Event) bool {
	se, ok := e.(ScrollEvent)
	if !ok {
		return false
	}
	d := se.Delta.Y
	if d == 0 || d < 0 && v.atStart || d > 0 && v.atEnd {
		return false // let an outer scroll take it
	}
	v.off += d
	cx.Relayout()
	return true
}
