package ui

import (
	"image"
	"runtime"
	"slices"
	"time"

	"github.com/mago-ui/mago/paint"
	"github.com/mago-ui/mago/ui/key"
)

// Window runs a root component: it builds, lays out and paints the tree
// and routes input to it. The app package drives it from a platform
// window; tests drive it directly. All methods must be called from one
// goroutine, the UI goroutine.
type Window struct {
	env   *Env
	top   *Ctx
	size  Size
	scale float32
	now   time.Duration

	frame       uint64
	lists       [2]paint.List
	cur         int
	painted     []*Ctx // in this frame, in paint order
	prevPainted []*Ctx
	owner       *Ctx // element whose operations are being recorded
	mark        int  // operations up to here have an owner
	fullDamage  bool

	needBuild, needFrame bool
	rebuilds             []*Ctx
	wake                 time.Duration
	hasWake              bool

	semActs   map[uint64]semTarget // the nodes of the last Semantics call
	lastSemID uint64

	focus *Ctx
	// released is the element whose capture the user gave back, until
	// it is clicked or focused again.
	released *Ctx
	release  releaseWatch
	// selection is the selectable text with a selection, if any.
	selection *Ctx
	keyFocus  bool   // focus came from the keyboard: show the focus ring
	hover     []*Ctx // the elements under the pointer, deepest first
	capture   *Ctx   // the element that took the press of the held buttons
	popups    []*Ctx // the open Popups, in paint order
	pointer   paint.Point
	inside    bool
	// Multiple clicks.
	pressAt     time.Duration
	pressPos    paint.Point
	pressClicks int

	// Drag and drop from other applications: the target under the drag,
	// and the one a drop's data goes to once read.
	dropOver   *Ctx
	dropping   *Ctx
	dropAction DropAction

	controls map[*Ctx]WindowControl // the title bar's controls (TitleBarControl)

	// The application's menu (AppMenu), and what runs once the frame is
	// built: commands of menu items sent to the focus.
	appMenu    *Ctx
	closeGuard *Ctx   // the CloseGuard in the tree, guard its node
	sessions   []*Ctx // the OnSession nodes in the tree
	clipWatch  []*Ctx // the OnClipboard nodes
	guard      CloseGuard
	menus      []Menu
	onMenuKey  func()
	afterBuild []func()
}

// NewWindow makes a window for root. env.Fonts must be set; zero fields
// of env get defaults.
func NewWindow(root Component, env *Env) *Window {
	if env.Behavior.OS == "" {
		env.Behavior = BehaviorFor(runtime.GOOS)
	}
	var mem *MemClipboard
	if env.Clipboard == nil {
		mem = &MemClipboard{}
		env.Clipboard = mem
		env.ClipboardWatched = true
	}
	if env.TextStyle.Size == 0 {
		env.TextStyle.Size = 14
	}
	if env.TextColor == 0 {
		env.TextColor = paint.Hex(0x1D1B20)
	}
	if env.Background == 0 {
		env.Background = paint.Hex(0xFEF7FF)
	}
	w := &Window{env: env, scale: 1, needBuild: true, fullDamage: true}
	if mem != nil {
		mem.OnChange = func() { Update(w.ClipboardChanged) }
	}
	w.top = &Ctx{w: w, el: &topElem{root: root}, mounted: true}
	return w
}

// rootShortcuts gives a key pressed with nothing focused to the
// Shortcuts along the chain of only children at the root (themes,
// providers, boxes), and only to them: other elements get keys only
// with the focus in them.
func (w *Window) rootShortcuts(e KeyEvent) bool {
	c := w.top
	for len(c.kids) == 1 {
		c = c.kids[0]
	}
	for ; c != nil && c != w.top; c = c.parent {
		if s, ok := c.el.(*shortcutsElem); ok && s.Event(c, e) {
			return true
		}
	}
	return false
}

// Root returns the place of the window's root, for tests and tools that
// walk the tree of elements.
func (w *Window) Root() *Ctx { return w.top }

// Env returns the environment. Changes take effect at the next frame;
// call Invalidate after them.
func (w *Window) Env() *Env { return w.env }

// Resize sets the size in logical pixels and the scale (device pixels
// per logical pixel).
func (w *Window) Resize(s Size, scale float32) {
	if s != w.size || scale != w.scale {
		w.size, w.scale = s, scale
		w.needBuild, w.needFrame, w.fullDamage = true, true, true
	}
}

// Invalidate rebuilds, lays out and redraws everything at the next frame:
// after changing the Env.
func (w *Window) Invalidate() {
	w.needBuild, w.needFrame, w.fullDamage = true, true, true
	var walk func(c *Ctx)
	walk = func(c *Ctx) {
		c.dirty = true
		for _, k := range c.kids {
			walk(k)
		}
	}
	walk(w.top)
}

// rebuild builds the root again at the next frame.
func (w *Window) rebuild() { w.needBuild = true }

// NeedsFrame reports whether something changed since the last frame.
func (w *Window) NeedsFrame() bool {
	return w.needBuild || w.needFrame || len(w.rebuilds) > 0 || pendingUpdates()
}

// Wake returns the time an element asked for a frame at (Ctx.RedrawAt).
func (w *Window) Wake() (time.Duration, bool) { return w.wake, w.hasWake }

// Frame builds what changed, lays out and paints the whole tree at time
// now. It returns the display list, valid until the frame after next,
// and the device pixels that changed since the previous frame.
func (w *Window) Frame(now time.Duration) (*paint.List, []image.Rectangle) {
	w.now = now
	if runUpdates() {
		w.needBuild = true
	}
	if w.hasWake && w.wake <= now {
		w.hasWake = false
	}
	w.build()
	for len(w.afterBuild) > 0 {
		fns := w.afterBuild
		w.afterBuild = nil
		for _, f := range fns {
			f()
		}
		w.build()
	}
	w.needFrame = false
	w.top.Layout(Tight(w.size))

	w.frame++
	w.cur = 1 - w.cur
	l := &w.lists[w.cur]
	l.Reset()
	w.prevPainted, w.painted = w.painted, w.prevPainted[:0]
	w.owner, w.mark = nil, 0
	l.PushTransform(paint.Scale(w.scale, w.scale))
	w.popups = w.popups[:0]
	w.top.Paint(l)
	w.paintPopups(l)
	l.Pop()
	w.flush(l)

	damage := w.damage()
	if w.inside && w.capture == nil {
		w.updateHover(w.pointer)
	}
	return l, damage
}

// build updates what changed: the whole tree, or the elements that asked.
func (w *Window) build() {
	if w.needBuild {
		w.needBuild = false
		w.top.update(nil)
	}
	for len(w.rebuilds) > 0 {
		r := w.rebuilds
		w.rebuilds = nil
		for _, c := range r {
			c.queued = false
			if c.mounted {
				c.update(c.node)
			}
		}
	}
}

// flush gives the operations recorded since the last flush to the
// current owner.
func (w *Window) flush(l *paint.List) {
	if w.owner != nil {
		for i := w.mark; i < l.Len(); i++ {
			w.owner.ops = append(w.owner.ops, int32(i))
		}
	}
	w.mark = l.Len()
}

// damage compares each element's operations with the previous frame.
func (w *Window) damage() []image.Rectangle {
	full := image.Rect(0, 0, int(w.size.W*w.scale+0.999), int(w.size.H*w.scale+0.999))
	if w.fullDamage {
		w.fullDamage = false
		return []image.Rectangle{full}
	}
	cur, prev := &w.lists[w.cur], &w.lists[1-w.cur]
	var d damageSet
	for _, c := range w.painted {
		switch {
		case !c.hadPrev:
			d.addOps(cur, c.ops)
		case !sameOps(prev, c.prevOps, cur, c.ops):
			d.addOps(prev, c.prevOps)
			d.addOps(cur, c.ops)
		}
	}
	for _, c := range w.prevPainted {
		if c.painted != w.frame {
			d.addOps(prev, c.ops)
		}
	}
	return d.result(full)
}

// topElem holds the root component's tree.
type topElem struct{ root Component }

func (t *topElem) Update(cx *Ctx, _ Node) { cx.SetChildren(t.root.Build()) }

func (t *topElem) Layout(cx *Ctx, c Constraints) Size {
	for _, k := range cx.kids {
		k.Layout(c)
		k.Place(paint.Point{})
	}
	return c.Max
}

func (t *topElem) Paint(cx *Ctx, l *paint.List) {
	l.FillRect(paint.XYWH(0, 0, cx.size.W, cx.size.H), paint.Solid(cx.w.env.Background))
	cx.PaintChildren(l)
}

// Input.

// Event routes input to the tree. Pointer and scroll positions are in
// window coordinates (logical pixels).
func (w *Window) Event(e Event) {
	switch e := e.(type) {
	case PointerEvent:
		w.now = e.Time
		w.pointerEvent(e)
	case ScrollEvent:
		w.now = e.Time
		p := e.Pos.Mul(w.scale)
		w.bubble(w.hitAll(p), func(c *Ctx) Event {
			e := e
			e.Pos = c.local(p)
			return e
		})
		w.needBuild = true
	case KeyEvent:
		w.now = e.Time
		if w.releaseKey(e) {
			w.needBuild = true
			return
		}
		from := w.focus
		if m := w.topModal(); m != nil && (from == nil || !m.contains(from)) {
			// Keys reach a modal popup with nothing focused in it, from
			// the root of its content down to the popup.
			from = m
			if len(m.kids) > 1 {
				from = m.kids[1]
			}
		}
		if from == nil && w.rootShortcuts(e) {
			w.needBuild = true
			return
		}
		if from != nil && w.bubble(from, func(*Ctx) Event { return e }) != nil {
			w.needBuild = true
			return
		}
		if w.menuKey(e) {
			return
		}
		if e.Pressed && e.Key == key.Tab && (e.Has(0) || e.Has(key.ModShift)) {
			w.moveFocus(e.Has(key.ModShift))
		}
	case RelativeMotionEvent:
		w.now = e.Time
		if w.focus != nil {
			if h, ok := w.focus.el.(Handler); ok {
				h.Event(w.focus, e)
				w.needBuild = true
			}
		}
	case TextEvent, PreeditEvent, DeleteSurroundingEvent:
		if w.focus != nil {
			if h, ok := w.focus.el.(Handler); ok {
				h.Event(w.focus, e)
				w.needBuild = true
			}
		}
	}
}

func (w *Window) pointerEvent(e PointerEvent) {
	p := e.Pos.Mul(w.scale)
	w.pointer = p
	localize := func(c *Ctx) Event {
		e := e
		e.Pos = c.local(p)
		return e
	}
	switch e.Kind {
	case PointerLeave:
		w.inside = false
		if w.capture == nil {
			w.setHover(nil)
		}
		return
	case PointerEnter:
		e.Kind = PointerMove
	}
	w.inside = true
	if w.capture != nil && e.Kind != PointerPress {
		if e.Kind == PointerMove && w.intercept(localize) {
			return
		}
		c := w.capture
		if h, ok := c.el.(Handler); ok && c.mounted {
			h.Event(c, localize(c))
		}
		if e.Kind == PointerRelease || e.Kind == PointerCancel {
			if e.Buttons == 0 || e.Kind == PointerCancel {
				w.capture = nil
				w.updateHover(p)
			}
			w.needBuild = true
		}
		return
	}
	target := w.hitAll(p)
	switch e.Kind {
	case PointerMove:
		w.setHover(target)
		w.bubble(target, localize)
	case PointerPress:
		e.Clicks = w.clicks(e)
		w.dismissPopups(target)
		w.keyFocus = false
		// A press elsewhere takes the focus away, but not one in the
		// popup that holds it: a click on another item of a menu would
		// leave the menu without the focus it gives back as it closes.
		// A press outside a selected text, and outside the menus that act
		// on it, drops its selection.
		if s := w.selection; s != nil && !s.contains(target) && popupContent(target) == nil {
			w.selected(nil)
		}
		if w.released != nil && w.released.contains(target) {
			w.released, w.release = nil, releaseWatch{} // a click takes the capture again
		}
		if w.focus != nil && !w.focus.contains(target) && !keepsFocus(target) &&
			(popupContent(w.focus) == nil || popupContent(w.focus) != popupContent(target)) {
			w.setFocus(nil)
		}
		if h := w.bubble(target, localize); h != nil {
			w.capture = h
			w.intercept(localize)
		}
		w.needBuild = true
	default:
		w.bubble(target, localize)
		w.needBuild = true
	}
}

// intercept shows the ancestors of the element holding the press the
// event, nearest first, and hands the press to the first that takes it.
func (w *Window) intercept(ev func(*Ctx) Event) bool {
	h := w.capture
	// Not past a popup: its content is no part of what it opens from.
	pc := popupContent(h)
	for a := h.parent; a != nil && a != w.top && (pc == nil || pc.contains(a)); a = a.parent {
		ic, ok := a.el.(PointerInterceptor)
		if !ok || !a.mounted || !ic.InterceptPointer(a, ev(a).(PointerEvent)) {
			continue
		}
		if hh, ok := h.el.(Handler); ok && h.mounted {
			c := ev(h).(PointerEvent)
			c.Kind = PointerCancel
			hh.Event(h, c)
		}
		w.capture = a
		return true
	}
	return false
}

// clicks counts presses in a row.
func (w *Window) clicks(e PointerEvent) int {
	b := &w.env.Behavior
	d := e.Pos.Sub(w.pressPos)
	if w.pressClicks > 0 && e.Time-w.pressAt <= b.DoubleClick &&
		abs32(d.X) <= b.DoubleClickDistance && abs32(d.Y) <= b.DoubleClickDistance {
		w.pressClicks = w.pressClicks%3 + 1
	} else {
		w.pressClicks = 1
	}
	w.pressAt, w.pressPos = e.Time, e.Pos
	return w.pressClicks
}

func abs32(v float32) float32 {
	if v < 0 {
		return -v
	}
	return v
}

// bubble gives the event to c and its parents until a Handler takes it,
// and returns that element.
func (w *Window) bubble(c *Ctx, ev func(*Ctx) Event) *Ctx {
	for ; c != nil && c != w.top; c = c.parent {
		if h, ok := c.el.(Handler); ok && h.Event(c, ev(c)) {
			return c
		}
	}
	return nil
}

// hit returns the deepest painted element under device point p.
func (w *Window) hit(c *Ctx, p paint.Point) *Ctx {
	if c.painted != w.frame {
		return nil
	}
	q := c.local(p)
	inside := q.X >= 0 && q.Y >= 0 && q.X < c.size.W && q.Y < c.size.H
	if c.clip && !inside {
		return nil
	}
	for i := len(c.kids) - 1; i >= 0; i-- {
		if h := w.hit(c.kids[i], p); h != nil {
			return h
		}
	}
	if inside {
		return c
	}
	return nil
}

func (w *Window) updateHover(p paint.Point) { w.setHover(w.hitAll(p)) }

// setHover makes target and its parents the hovered elements, sending
// Enter and Leave to those that change.
func (w *Window) setHover(target *Ctx) {
	var chain []*Ctx
	for c := target; c != nil && c != w.top; c = c.parent {
		chain = append(chain, c)
	}
	for _, c := range w.hover {
		if !slices.Contains(chain, c) {
			c.hovered = false
			w.send(c, PointerEvent{Kind: PointerLeave, Pos: c.local(w.pointer), Time: w.now})
		}
	}
	for i := len(chain) - 1; i >= 0; i-- {
		if c := chain[i]; !c.hovered {
			c.hovered = true
			w.send(c, PointerEvent{Kind: PointerEnter, Pos: c.local(w.pointer), Time: w.now})
		}
	}
	w.hover = chain
}

func (w *Window) send(c *Ctx, e Event) {
	if h, ok := c.el.(Handler); ok && c.mounted {
		h.Event(c, e)
	}
}

// Cursor returns the pointer shape the hovered elements ask for.
func (w *Window) Cursor() Cursor {
	if c := w.cursorOwner(); c != nil {
		return c.cursor
	}
	return CursorDefault
}

// cursorOwner returns the element that decides the cursor: the nearest
// one under the pointer (or holding it) that sets a shape or an image.
func (w *Window) cursorOwner() *Ctx {
	sets := func(c *Ctx) bool { return c.cursor != CursorDefault || c.cursorImg != nil }
	if c := w.capture; c != nil {
		for ; c != nil; c = c.parent {
			if sets(c) {
				return c
			}
		}
		return nil
	}
	for _, c := range w.hover {
		if sets(c) {
			return c
		}
	}
	return nil
}

// Focus.

func (w *Window) setFocus(c *Ctx) {
	if w.focus == c {
		return
	}
	old := w.focus
	w.focus = c
	w.released, w.release = nil, releaseWatch{}
	if old != nil {
		w.send(old, FocusEvent{Focused: false})
	}
	if c != nil {
		w.send(c, FocusEvent{Focused: true})
		c.Relayout() // a Scroll around it brings it into view
	}
	w.needBuild = true
}

// moveFocus moves focus to the next (or previous) focusable element in
// tree order.
func (w *Window) moveFocus(back bool) {
	w.keyFocus = true
	var all []*Ctx
	var walk func(c *Ctx)
	walk = func(c *Ctx) {
		if c.focusable && !c.noTab {
			all = append(all, c)
		}
		for _, k := range c.kids {
			walk(k)
		}
	}
	root := w.top
	if m := w.topModal(); m != nil {
		root = m.kids[1] // Tab stays in a modal popup
	}
	walk(root)
	if len(all) == 0 {
		return
	}
	i := slices.Index(all, w.focus)
	switch {
	case i < 0 && back:
		i = len(all) - 1
	case i < 0:
		i = 0
	case back:
		i = (i + len(all) - 1) % len(all)
	default:
		i = (i + 1) % len(all)
	}
	w.setFocus(all[i])
}

// keepsFocus reports whether c or an element around it keeps the focus
// on a press (Ctx.SetKeepFocus).
func keepsFocus(c *Ctx) bool {
	for ; c != nil; c = c.parent {
		if c.keepFocus {
			return true
		}
	}
	return false
}

// forget drops references to an unmounted element.
func (w *Window) forget(c *Ctx) {
	if w.focus == c {
		w.focus = nil
	}
	if w.capture == c {
		w.capture = nil
	}
	if w.dropOver == c {
		w.dropOver = nil
	}
	if w.dropping == c {
		w.dropping = nil
	}
	delete(w.controls, c)
	if w.appMenu == c {
		w.appMenu, w.menus, w.onMenuKey = nil, nil, nil
	}
	if w.closeGuard == c {
		w.closeGuard, w.guard = nil, CloseGuard{}
	}
	if i := slices.Index(w.sessions, c); i >= 0 {
		w.sessions = slices.Delete(w.sessions, i, i+1)
	}
	if i := slices.Index(w.clipWatch, c); i >= 0 {
		w.clipWatch = slices.Delete(w.clipWatch, i, i+1)
	}
	if i := slices.Index(w.hover, c); i >= 0 {
		w.hover = slices.Delete(w.hover, i, i+1)
	}
}

// TextInput describes the focused text field, with the caret in device
// pixels of the window; ok is false when no text field has focus.
func (w *Window) TextInput() (s TextInputState, ok bool) {
	c := w.focus
	if c == nil {
		return s, false
	}
	t, ok := c.el.(TextInputter)
	if !ok {
		return s, false
	}
	s = t.TextInput(c)
	s.Caret = c.xf.TransformRect(s.Caret)
	return s, true
}

// popupContent returns the content of the popup c is in, the innermost,
// or nil.
func popupContent(c *Ctx) *Ctx {
	for ; c != nil && c.parent != nil; c = c.parent {
		if _, ok := c.parent.el.(*popupElem); ok && len(c.parent.kids) > 1 && c.parent.kids[1] == c {
			return c
		}
	}
	return nil
}
