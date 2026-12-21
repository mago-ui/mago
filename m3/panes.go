package m3

import (
	"slices"
	"strconv"

	"github.com/mago-ui/mago/paint"
	"github.com/mago-ui/mago/theme"
	"github.com/mago-ui/mago/ui"
	"github.com/mago-ui/mago/ui/key"
)

// Pane is a part of a Panes layout.
type Pane struct {
	// Key identifies the pane: its state follows it as it docks and
	// floats. Keys must be comparable and unique.
	Key   any
	Label string // names the pane for screen readers
	Child ui.Node
	// Width is the starting width of a side pane; 0 makes the pane the
	// flexible one, which takes the width the side panes leave. MinWidth
	// and MaxWidth bound the width a drag gives (MinWidth of the flexible
	// pane is the least it keeps; 320 dp if not set).
	Width, MinWidth, MaxWidth float32
	// Color fills the pane under its child.
	Color paint.Color
	// Open shows a side pane; the flexible pane is always shown.
	Open bool
}

// Panes lays out a window of panes side by side (M3 adaptive layout):
// one flexible pane and side panes around it, such as a library on the
// left and properties on the right, with dividers between them that
// drag (or take the arrow keys) to resize the side panes. Panes follow
// the locale's direction.
//
// When the open side panes leave the flexible pane less than its
// MinWidth, they stop docking and float over it, the last ones first,
// with a scrim behind: on a press on the scrim or Escape, OnClose asks
// the owner to close them. A floating pane without a Color gets the
// container color of an M3 side sheet. In a compact window (below 600 dp) every
// open side pane floats. OnResize reports the width a drag left a side
// pane, to keep for the next start.
//
// As M3's adaptive layouts have them, docked panes are separate
// containers with rounded corners, 24 dp apart, and the space between
// two holds a drag handle; put them on a background of their own (the
// window's margins are the owner's). Flush instead puts panes edge to
// edge with a 1 dp line between, for dense desktop layouts.
//
// Extension: M3 gives window classes, margins and pane spacing in its
// adaptive layouts, but no pane component; the floating panes take the
// modal side sheet's tokens.
type Panes struct {
	Panes    []Pane
	OnResize func(key any, width float32)
	OnClose  func(key any)
	Flush    bool
}

// gap returns the space between docked panes.
func (e *panesElem) gap() float32 {
	if e.n.Flush {
		return 1
	}
	return paneSpacer
}

// paneSpacer is M3's space between panes.
const paneSpacer = 24

// NewElement implements ui.Node.
func (Panes) NewElement() ui.Element { return &panesElem{} }

type panesElem struct {
	n        Panes
	t        *theme.Theme
	rtl      bool
	flex     int
	widths   map[any]float32 // side pane widths, as dragged
	given    map[any]float32 // the Width each had when its width was set
	floating []bool
	lastW    float32
	kids     []paneKid // what each child is
}

type paneKidKind uint8

const (
	kidDocked paneKidKind = iota
	kidDivider
	kidScrim
	kidFloating
)

type paneKid struct {
	kind paneKidKind
	pane int // the pane; for a divider, the one before it
}

func (e *panesElem) flexible() int {
	for i, p := range e.n.Panes {
		if p.Width == 0 {
			return i
		}
	}
	return len(e.n.Panes) - 1
}

// width returns the width of side pane i, within its bounds.
func (e *panesElem) width(i int) float32 {
	p := &e.n.Panes[i]
	w := e.widths[p.Key]
	w = max(w, p.MinWidth)
	if p.MaxWidth > 0 {
		w = min(w, p.MaxWidth)
	}
	return w
}

func (e *panesElem) flexMin() float32 {
	if m := e.n.Panes[e.flex].MinWidth; m > 0 {
		return m
	}
	return 320
}

// fit decides which open side panes float in a width.
func (e *panesElem) fit(w float32) []bool {
	f := make([]bool, len(e.n.Panes))
	compact := ClassOf(w) == Compact
	need := e.flexMin()
	for i, p := range e.n.Panes {
		if i != e.flex && p.Open {
			f[i] = compact
			need += e.width(i) + e.gap()
		}
	}
	for i := len(f) - 1; i >= 0 && need > w && !compact; i-- {
		if i != e.flex && e.n.Panes[i].Open {
			f[i] = true
			need -= e.width(i) + e.gap()
		}
	}
	return f
}

func (e *panesElem) Update(cx *ui.Ctx, n ui.Node) {
	e.n = n.(Panes)
	e.t = theme.Of(cx)
	e.rtl = ui.LocaleOf(cx).RTL
	if e.widths == nil {
		e.widths, e.given = map[any]float32{}, map[any]float32{}
	}
	for _, p := range e.n.Panes {
		if g, ok := e.given[p.Key]; !ok || g != p.Width {
			e.given[p.Key], e.widths[p.Key] = p.Width, p.Width
		}
	}
	if len(e.n.Panes) == 0 {
		cx.SetChildren()
		return
	}
	e.flex = e.flexible()
	w := e.lastW
	if w == 0 {
		w = cx.WindowSize().W
	}
	e.floating = e.fit(w)

	c := &e.t.Colors
	var nodes []ui.Node
	e.kids = e.kids[:0]
	pane := func(i int, floating bool) ui.Node {
		p := e.n.Panes[i]
		col := p.Color
		if floating && col == 0 {
			col = c.SurfaceContainerLow // a floating pane hides what is under it
		}
		var r float32
		if !e.n.Flush || floating {
			r = e.t.Shape.Large
		}
		return ui.Key(p.Key, group{sem: ui.Semantics{Role: ui.RoleGroup, Label: p.Label},
			child: ui.Box{Clip: true, Color: col, Radius: r, Child: p.Child}})
	}
	prev := -1
	for i, p := range e.n.Panes {
		if i != e.flex && (!p.Open || e.floating[i]) {
			continue
		}
		if prev >= 0 {
			// The divider resizes the side pane next to it, never the
			// flexible one.
			side, sign := prev, float32(1)
			if prev == e.flex {
				side, sign = i, -1
			}
			if e.rtl {
				sign = -sign
			}
			nodes = append(nodes, ui.Key(dividerKey{e.n.Panes[prev].Key}, e.divider(cx, side, sign)))
			e.kids = append(e.kids, paneKid{kidDivider, prev})
		}
		nodes = append(nodes, pane(i, false))
		e.kids = append(e.kids, paneKid{kidDocked, i})
		prev = i
	}
	if slices.Contains(e.floating, true) {
		nodes = append(nodes, ui.Key(scrimKey{}, scrim{color: c.Scrim.WithAlpha(0.32), onPress: e.closeFloating}))
		e.kids = append(e.kids, paneKid{kidScrim, -1})
		for i, f := range e.floating {
			if f {
				nodes = append(nodes, pane(i, true))
				e.kids = append(e.kids, paneKid{kidFloating, i})
			}
		}
	}
	cx.SetChildren(nodes...)
}

type (
	dividerKey struct{ after any }
	scrimKey   struct{}
)

// closeFloating asks to close the floating panes.
func (e *panesElem) closeFloating() bool {
	if e.n.OnClose == nil {
		return false
	}
	closed := false
	for i, f := range e.floating {
		if f {
			e.n.OnClose(e.n.Panes[i].Key)
			closed = true
		}
	}
	return closed
}

// divider makes the handle that resizes side pane i.
func (e *panesElem) divider(cx *ui.Ctx, i int, sign float32) paneDivider {
	p := e.n.Panes[i]
	most := p.MaxWidth
	if most == 0 {
		most = 4096
	}
	return paneDivider{
		label: p.Label, width: e.width(i), min: p.MinWidth, max: most, sign: sign, t: e.t, handle: !e.n.Flush,
		set: func(w float32) {
			e.widths[p.Key] = w
			cx.Relayout()
		},
		done: func() {
			if e.n.OnResize != nil {
				e.n.OnResize(p.Key, e.width(i))
			}
		},
	}
}

func (e *panesElem) Layout(cx *ui.Ctx, c ui.Constraints) ui.Size {
	W, H := c.Max.W, c.Max.H
	if W >= ui.Inf {
		W = cx.WindowSize().W
	}
	if H >= ui.Inf {
		H = cx.WindowSize().H
	}
	if W != e.lastW {
		e.lastW = W
		if len(e.n.Panes) > 0 && !slices.Equal(e.fit(W), e.floating) {
			cx.Rebuild() // dock or float panes at the next frame
		}
	}
	// Docked widths: the side panes', and the rest for the flexible one.
	var used float32
	docked := 0
	for _, k := range e.kids {
		if k.kind == kidDocked {
			docked++
			if k.pane != e.flex {
				used += e.width(k.pane)
			}
		}
	}
	gap := e.gap()
	flexW := max(W-used-gap*float32(max(docked-1, 0)), 0)
	mirror := func(x, w float32) float32 {
		if e.rtl {
			return W - x - w
		}
		return x
	}
	var x float32
	for j, k := range e.kids {
		kc := cx.Child(j)
		switch k.kind {
		case kidDocked:
			w := flexW
			if k.pane != e.flex {
				w = e.width(k.pane)
			}
			kc.Layout(ui.Tight(ui.Size{W: w, H: H}))
			kc.Place(paint.Pt(mirror(x, w), 0))
			x += w + gap
		case kidDivider:
			// x is just past the 1 dp gap; the handle centers on it.
			// x is just past the gap; the handle centers on it.
			grip := max(gap, dividerGrip)
			kc.Layout(ui.Tight(ui.Size{W: grip, H: H}))
			kc.Place(paint.Pt(mirror(x-gap/2-grip/2, grip), 0))
		case kidScrim:
			kc.Layout(ui.Tight(ui.Size{W: W, H: H}))
			kc.Place(paint.Point{})
		case kidFloating:
			w := min(e.width(k.pane), W-56)
			kc.Layout(ui.Tight(ui.Size{W: w, H: H}))
			fx := float32(0)
			if k.pane > e.flex {
				fx = W - w
			}
			kc.Place(paint.Pt(mirror(fx, w), 0))
		}
	}
	return ui.Size{W: W, H: H}
}

func (e *panesElem) Paint(cx *ui.Ctx, l *paint.List) {
	for j, k := range e.kids {
		kc := cx.Child(j)
		if k.kind == kidFloating {
			p, s := kc.Pos(), kc.Size()
			elevation(l, paint.RoundRect(paint.XYWH(p.X, p.Y, s.W, s.H), 0), 1, e.t.Colors.Shadow)
		}
		kc.Paint(l)
	}
}

// Event closes floating panes on Escape.
func (e *panesElem) Event(cx *ui.Ctx, ev ui.Event) bool {
	k, ok := ev.(ui.KeyEvent)
	if !ok || !k.Pressed || k.Key != key.Escape || !k.Has(0) || !slices.Contains(e.floating, true) {
		return false
	}
	if e.closeFloating() {
		cx.Changed()
		return true
	}
	return false
}

// dividerGrip is how wide a divider's handle is: the line is 1 dp.
const dividerGrip = 9

// paneDivider is the handle between two panes: a line that drags, or
// takes the arrow keys when focused, to resize a side pane.
type paneDivider struct {
	label    string
	width    float32
	min, max float32
	sign     float32 // +1 when dragging right widens the pane
	t        *theme.Theme
	handle   bool // M3's drag handle in a spacer, not a line
	set      func(float32)
	done     func()
}

func (paneDivider) NewElement() ui.Element { return &paneDividerElem{} }

type paneDividerElem struct {
	d              paneDivider
	dragging       bool
	startW, startX float32
}

func (e *paneDividerElem) clamp(w float32) float32 { return min(max(w, e.d.min), e.d.max) }

func (e *paneDividerElem) Update(cx *ui.Ctx, n ui.Node) {
	e.d = n.(paneDivider)
	cx.SetFocusable(true)
	cx.SetCursor(ui.CursorResizeEW)
	cx.Redraw()
}

func (e *paneDividerElem) Layout(_ *ui.Ctx, c ui.Constraints) ui.Size { return c.Min }

func (e *paneDividerElem) Paint(cx *ui.Ctx, l *paint.List) {
	c := &e.d.t.Colors
	sz := cx.Size()
	if e.d.handle {
		// The M3 pane drag handle: 4×48 dp, 12×52 while held or hovered.
		w, h, col := float32(4), float32(48), c.Outline
		if e.dragging || cx.Hovered() {
			w, h, col = 12, 52, c.OnSurface
		}
		r := paint.RoundRect(paint.XYWH((sz.W-w)/2, (sz.H-h)/2, w, h), w/2)
		l.FillRRect(r, paint.Solid(col))
		if cx.FocusVisible() {
			l.StrokeRRect(paint.RoundRect(r.Rect.Inset(-3.5), w/2+3.5), paint.Stroke{Width: 3}, paint.Solid(c.Secondary))
		}
		return
	}
	w, col := float32(1), c.OutlineVariant
	switch {
	case cx.FocusVisible():
		w, col = 3, c.Secondary
	case e.dragging || cx.Hovered():
		w, col = 3, c.Outline
	}
	l.FillRect(paint.XYWH((sz.W-w)/2, 0, w, sz.H), paint.Solid(col))
}

func (e *paneDividerElem) Event(cx *ui.Ctx, ev ui.Event) bool {
	switch ev := ev.(type) {
	case ui.PointerEvent:
		// x in the parent's coordinates, which do not move with the drag.
		x := ev.Pos.X + cx.Pos().X
		switch ev.Kind {
		case ui.PointerEnter, ui.PointerLeave:
			cx.Redraw()
		case ui.PointerPress:
			if ev.Button != ui.ButtonLeft {
				return false
			}
			e.dragging, e.startW, e.startX = true, e.d.width, x
			return true
		case ui.PointerMove:
			if e.dragging && ev.Buttons&ui.ButtonLeft != 0 {
				e.d.set(e.clamp(e.startW + e.d.sign*(x-e.startX)))
				return true
			}
		case ui.PointerRelease, ui.PointerCancel:
			if e.dragging {
				e.dragging = false
				e.d.done()
				cx.Redraw()
				return true
			}
		}
	case ui.FocusEvent:
		cx.Redraw()
	case ui.KeyEvent:
		if !ev.Pressed || !ev.Has(0) {
			return false
		}
		var dx float32
		switch ev.Key {
		case key.Left:
			dx = -16
		case key.Right:
			dx = 16
		default:
			return false
		}
		e.step(e.d.sign * dx)
		return true
	}
	return false
}

// step widens the pane by dw (narrows it when negative).
func (e *paneDividerElem) step(dw float32) {
	e.d.width = e.clamp(e.d.width + dw)
	e.d.set(e.d.width)
	e.d.done()
}

// Semantics implements ui.Semanticer: a slider for the pane's width.
func (e *paneDividerElem) Semantics(*ui.Ctx) ui.Semantics {
	return ui.Semantics{Role: ui.RoleSlider, Label: e.d.label, Value: strconv.Itoa(int(e.d.width)),
		Range:       ui.Range{Min: float64(e.d.min), Max: float64(e.d.max), Now: float64(e.d.width)},
		OnIncrement: func() { e.step(16) }, OnDecrement: func() { e.step(-16) }}
}

// scrim dims what is behind floating panes; a press on it closes them.
type scrim struct {
	color   paint.Color
	onPress func() bool
}

func (scrim) NewElement() ui.Element { return &scrimElem{} }

type scrimElem struct{ n scrim }

func (e *scrimElem) Update(_ *ui.Ctx, n ui.Node) { e.n = n.(scrim) }

func (e *scrimElem) Layout(_ *ui.Ctx, c ui.Constraints) ui.Size { return c.Min }

func (e *scrimElem) Paint(cx *ui.Ctx, l *paint.List) {
	l.FillRect(paint.XYWH(0, 0, cx.Size().W, cx.Size().H), paint.Solid(e.n.color))
}

func (e *scrimElem) Event(cx *ui.Ctx, ev ui.Event) bool {
	p, ok := ev.(ui.PointerEvent)
	if !ok || p.Kind != ui.PointerPress {
		return false
	}
	if e.n.onPress() {
		cx.Changed()
	}
	return true
}

// Semantics implements ui.Semanticer: screen readers close floating
// panes with Escape.
func (e *scrimElem) Semantics(*ui.Ctx) ui.Semantics { return ui.Semantics{Hidden: true} }
