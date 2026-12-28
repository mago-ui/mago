package ui

import (
	"reflect"
	"time"

	"github.com/mago-ui/mago/paint"
)

// Ctx is an element's place in the tree. The window passes it to every
// method of the element; through it the element reaches its children,
// lays them out and paints them, and asks the window for frames and
// focus. A Ctx is valid while its element is mounted.
type Ctx struct {
	w      *Window
	parent *Ctx
	el     Element
	node   Node
	typ    reflect.Type
	key    any
	kids   []*Ctx
	// prov is the nearest Provide above, so that Lookup skips the
	// elements between.
	prov *Ctx
	// semID identifies the element in the semantics tree; 0 until asked.
	semID uint64

	size Size
	pos  paint.Point
	// Layout cache: an element that is not dirty keeps its size and its
	// children's places under the same constraints. Dirty elements have
	// dirty parents.
	dirty bool
	lastC Constraints

	// Painting: the local-to-device transform and the indices of the
	// operations the element recorded, in this frame and the one before.
	xf           paint.Affine
	painted      uint64 // frame number of the last paint
	hadPrev      bool   // painted in the previous frame too
	ops, prevOps []int32

	mounted   bool
	queued    bool // waiting for a local rebuild
	focusable bool
	noTab     bool // focusable, but Tab passes it by
	keepFocus bool // a press in it leaves the focus where it is
	clip      bool
	hovered   bool
	cursor    Cursor
	cursorImg *CursorImage

	inputCapture InputCapture
}

// Element returns the element.
func (cx *Ctx) Element() Element { return cx.el }

// Node returns the node of the latest build.
func (cx *Ctx) Node() Node { return cx.node }

// Parent returns the parent, or nil at the root.
func (cx *Ctx) Parent() *Ctx {
	if cx.parent == cx.w.top {
		return nil
	}
	return cx.parent
}

// Env returns the window's environment.
func (cx *Ctx) Env() *Env { return cx.w.env }

// Now returns the time of the frame being drawn, or of the event being
// handled, on the platform's monotonic clock.
func (cx *Ctx) Now() time.Duration { return cx.w.now }

// Len returns the number of children.
func (cx *Ctx) Len() int { return len(cx.kids) }

// Child returns child i.
func (cx *Ctx) Child(i int) *Ctx { return cx.kids[i] }

// SetChildren reconciles the children with nodes: a child whose type and
// key match a node keeps its element and gets the node through Update;
// the others are made or unmounted. Nil nodes are skipped.
func (cx *Ctx) SetChildren(nodes ...Node) {
	old := cx.kids
	i := 0
	for _, n := range nodes {
		switch {
		case n == nil:
			continue
		case i >= len(old):
			// Appended nodes.
			cx.kids = append(cx.kids, cx.mount(n))
			cx.Relayout()
		case old[i].matches(n):
			old[i].update(n)
		default:
			// The lists diverge: reconcile the rest the slow way.
			cx.kids = cx.reconcile(old, i, nodes)
			cx.Relayout()
			return
		}
		i++
	}
	if i < len(old) {
		cx.Relayout()
		for _, c := range old[i:] {
			c.unmount()
		}
		clear(old[i:])
		cx.kids = old[:i]
	}
}

// reconcile matches nodes (from the one after the first i non-nil nodes)
// to the old children from i on: by key, and unkeyed ones by type in
// order.
func (cx *Ctx) reconcile(old []*Ctx, i int, nodes []Node) []*Ctx {
	rest := old[i:]
	byKey := map[any]*Ctx{}
	byType := map[reflect.Type][]*Ctx{}
	for _, c := range rest {
		if c.key != nil {
			byKey[c.key] = c
		} else {
			byType[c.typ] = append(byType[c.typ], c)
		}
	}
	kids := make([]*Ctx, i, len(nodes))
	copy(kids, old[:i])
	used := map[*Ctx]bool{}
	skip := i
	for _, n := range nodes {
		if n == nil {
			continue
		}
		if skip > 0 {
			skip--
			continue
		}
		k, inner := unwrap(n)
		var c *Ctx
		if k != nil {
			if m := byKey[k]; m != nil && m.typ == reflect.TypeOf(inner) && !used[m] {
				c = m
			}
		} else if q := byType[reflect.TypeOf(inner)]; len(q) > 0 {
			c, byType[reflect.TypeOf(inner)] = q[0], q[1:]
		}
		if c != nil {
			used[c] = true
			c.update(n)
		} else {
			c = cx.mount(n)
		}
		kids = append(kids, c)
	}
	for _, c := range rest {
		if !used[c] {
			c.unmount()
		}
	}
	return kids
}

func unwrap(n Node) (key any, inner Node) {
	if k, ok := n.(keyed); ok {
		return k.key, k.n
	}
	return nil, n
}

func (cx *Ctx) matches(n Node) bool {
	k, inner := unwrap(n)
	return cx.key == k && cx.typ == reflect.TypeOf(inner)
}

func (cx *Ctx) mount(n Node) *Ctx {
	k, inner := unwrap(n)
	c := &Ctx{w: cx.w, parent: cx, prov: cx.prov, key: k, typ: reflect.TypeOf(inner), mounted: true, dirty: true}
	if _, ok := cx.el.(providing); ok {
		c.prov = cx
	}
	c.el = inner.NewElement()
	c.update(n)
	return c
}

func (cx *Ctx) update(n Node) {
	_, cx.node = unwrap(n)
	if _, ok := cx.el.(preciseLayout); !ok {
		cx.Relayout()
	}
	cx.el.Update(cx, cx.node)
}

// preciseLayout is implemented by the elements of this package, which
// call Relayout themselves when a new node changes their layout. Other
// elements are laid out again after every update.
type preciseLayout interface{ preciseLayout() }

// Relayout makes the element (and so its parents) lay out again at the
// next frame. Elements call it when their size may change: new text, a
// different node.
func (cx *Ctx) Relayout() {
	for c := cx; c != nil && !c.dirty; c = c.parent {
		c.dirty = true
	}
	cx.w.needFrame = true
}

func (cx *Ctx) unmount() {
	for _, c := range cx.kids {
		c.unmount()
	}
	if u, ok := cx.el.(Unmounter); ok {
		u.Unmount(cx)
	}
	cx.mounted = false
	cx.w.forget(cx)
}

// Layout lays the element out within c and returns its size, clamped to
// c. Parents call it on each child they show, then Place.
func (cx *Ctx) Layout(c Constraints) Size {
	if cx.dirty || c != cx.lastC {
		cx.size = c.Constrain(cx.el.Layout(cx, c))
		cx.dirty, cx.lastC = false, c
	}
	return cx.size
}

// Size returns the size of the last layout.
func (cx *Ctx) Size() Size { return cx.size }

// Place sets the element's top left corner in its parent's coordinates.
func (cx *Ctx) Place(p paint.Point) { cx.pos = p }

// Pos returns the element's top left corner in its parent's coordinates.
func (cx *Ctx) Pos() paint.Point { return cx.pos }

// cullMargin is how far outside its box an element may paint (shadows)
// and still be skipped when the box is outside the clip.
const cullMargin = 32

// Paint paints the element at its place. Parents call it on each child
// they show. An element entirely outside the current clip is skipped.
func (cx *Ctx) Paint(l *paint.List) {
	w := cx.w
	l.PushTransform(paint.Translate(cx.pos.X, cx.pos.Y))
	defer l.Pop()
	xf := l.Transform()
	r := xf.TransformRect(paint.Rect{X0: -cullMargin, Y0: -cullMargin, X1: cx.size.W + cullMargin, Y1: cx.size.H + cullMargin})
	if r.Pixels().Intersect(l.Clip()).Empty() {
		return
	}
	w.flush(l)
	prev := w.owner
	w.owner = cx
	cx.xf = xf
	cx.hadPrev = cx.painted == w.frame-1 && cx.painted != 0
	cx.prevOps, cx.ops = cx.ops, cx.prevOps[:0]
	cx.painted = w.frame
	w.painted = append(w.painted, cx)
	cx.el.Paint(cx, l)
	w.flush(l)
	w.owner = prev
}

// PaintChildren paints every child in order.
func (cx *Ctx) PaintChildren(l *paint.List) {
	for _, c := range cx.kids {
		c.Paint(l)
	}
}

// Rebuild updates the element again with its last node before the next
// frame: for widgets that build children from their own state (hover).
func (cx *Ctx) Rebuild() {
	if !cx.queued {
		cx.queued = true
		cx.w.rebuilds = append(cx.w.rebuilds, cx)
	}
}

// Changed rebuilds the whole window before the next frame: call it after
// changing application state outside an event the element handled.
func (cx *Ctx) Changed() { cx.w.needBuild = true }

// Redraw asks for a frame: layout and paint, without a build.
func (cx *Ctx) Redraw() { cx.w.needFrame = true }

// RedrawAt asks for a frame at time t (see Now).
func (cx *Ctx) RedrawAt(t time.Duration) {
	if !cx.w.hasWake || t < cx.w.wake {
		cx.w.wake, cx.w.hasWake = t, true
	}
}

// SetTabStop sets whether Tab stops at a focusable element. Off, the
// element takes the focus only when clicked, as selectable text does.
func (cx *Ctx) SetTabStop(b bool) { cx.noTab = !b }

// SetFocusable makes the element reachable with Tab.
func (cx *Ctx) SetFocusable(b bool) {
	cx.focusable = b
	if !b && cx.w.focus == cx {
		cx.w.setFocus(nil)
	}
}

// Focus gives the element keyboard focus.
func (cx *Ctx) Focus() { cx.w.setFocus(cx) }

// SetKeepFocus makes a press in the element leave the focus where it is,
// instead of taking it from the focused element: a menu bar whose items
// act on the focused text field.
func (cx *Ctx) SetKeepFocus(b bool) { cx.keepFocus = b }

// Focused reports whether the element has keyboard focus.
func (cx *Ctx) Focused() bool { return cx.w.focus == cx }

// FocusFirst gives keyboard focus to the first focusable element in the
// subtree of cx, in tree order, and reports whether there was one.
func (cx *Ctx) FocusFirst() bool {
	if cx.focusable {
		cx.w.setFocus(cx)
		return true
	}
	for _, k := range cx.kids {
		if k.FocusFirst() {
			return true
		}
	}
	return false
}

// FocusWithin reports whether the element or one inside it has keyboard
// focus: a field around a text input. Focus changes build the window
// again, so Update sees the new value.
func (cx *Ctx) FocusWithin() bool { return cx.w.focus != nil && cx.contains(cx.w.focus) }

// FocusVisibleWithin reports whether the element or one inside it has
// focus that came from the keyboard: when a tooltip shows for it.
func (cx *Ctx) FocusVisibleWithin() bool { return cx.w.keyFocus && cx.FocusWithin() }

// FocusVisible reports whether the element has focus that came from the
// keyboard (Tab), when widgets show a focus ring; a click hides it.
func (cx *Ctx) FocusVisible() bool { return cx.w.focus == cx && cx.w.keyFocus }

// ToWindow converts a point from the element's coordinates to the
// window's (logical pixels), as of the last frame.
func (cx *Ctx) ToWindow(p paint.Point) paint.Point {
	q := cx.xf.Apply(p)
	return paint.Pt(q.X/cx.w.scale, q.Y/cx.w.scale)
}

// FromWindow converts a point from the window's coordinates to the
// element's, as of the last frame.
func (cx *Ctx) FromWindow(p paint.Point) paint.Point {
	return cx.local(paint.Pt(p.X*cx.w.scale, p.Y*cx.w.scale))
}

// WindowSize returns the size of the window in logical pixels. A resize
// builds the window again, so Update sees the new size.
func (cx *Ctx) WindowSize() Size { return cx.w.size }

// CapturePointer makes the element take the rest of the pointer events
// of the press being held, from the element that took the press: a row
// hands a drag to its list, which outlives it as it scrolls.
func (cx *Ctx) CapturePointer() {
	if cx.w.capture != nil {
		cx.w.capture = cx
	}
}

// PointerInterceptor is an Element that may take a press from the
// element below it that took it, once the press turns into a gesture of
// its own: a row of tabs dragging the tab the user pressed. It sees the
// press after that element took it, and each move while that element
// holds it, before that element does; not those of a popup it holds. Returning true takes the press:
// that element gets a PointerCancel, and the interceptor the rest.
type PointerInterceptor interface {
	InterceptPointer(cx *Ctx, e PointerEvent) bool
}

// ReleasePointer stops sending the element the pointer events of the
// press it took, when the rest of the drag goes elsewhere: to the system
// moving the window.
func (cx *Ctx) ReleasePointer() {
	if cx.w.capture == cx {
		cx.w.capture = nil
	}
}

// Hovered reports whether the pointer is over the element.
func (cx *Ctx) Hovered() bool { return cx.hovered }

// SetCursor sets the pointer shape over the element; CursorDefault leaves
// it to the parents.
func (cx *Ctx) SetCursor(c Cursor) { cx.cursor = c }

// SetClip tells hit testing that the element clips its children to its
// box, as it does when painting them.
func (cx *Ctx) SetClip(b bool) { cx.clip = b }

// local converts device pixels to the element's coordinates.
func (cx *Ctx) local(p paint.Point) paint.Point {
	inv, ok := cx.xf.Invert()
	if !ok {
		return paint.Point{}
	}
	return inv.Apply(p)
}

func (cx *Ctx) contains(c *Ctx) bool {
	for ; c != nil; c = c.parent {
		if c == cx {
			return true
		}
	}
	return false
}
