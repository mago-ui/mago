package ui

import "github.com/mago-ui/mago/paint"

// Node is a widget as Build returns it: a description of a piece of UI.
// Nodes are made anew on every build and are not changed after.
type Node interface {
	// NewElement makes the element that shows this node. The window calls
	// it once, when a node of this type first appears at its place in
	// the tree; later builds hand new nodes to Element.Update.
	NewElement() Element
}

// Element is the long-lived part of a widget.
type Element interface {
	// Update takes the node from the latest build, of the same type as
	// the node the element was made for. An element with children passes
	// them to cx.SetChildren.
	Update(cx *Ctx, n Node)
	// Layout returns the element's size within c, laying out and placing
	// children with Ctx.Layout and Ctx.Place.
	Layout(cx *Ctx, c Constraints) Size
	// Paint records the element into l in its own coordinates: the
	// origin is its top left corner. Children are painted with
	// Ctx.Paint or Ctx.PaintChildren; an element that paints none hides
	// them.
	Paint(cx *Ctx, l *paint.List)
}

// Handler is an Element that takes input. Event returns true if it
// handled e; unhandled pointer, scroll and key events go on to the
// parents.
type Handler interface {
	Event(cx *Ctx, e Event) bool
}

// Unmounter is an Element that cleans up when it leaves the tree.
type Unmounter interface {
	Unmount(cx *Ctx)
}

// TextInputter is an Element that edits text. While it has focus the
// window tells the system input method about it.
type TextInputter interface {
	TextInput(cx *Ctx) TextInputState
}

// Component is a piece of the application that builds its widgets from
// its own fields. The root of a window is a Component; components inside
// it are built by calling their Build from the parent's Build.
type Component interface {
	Build() Node
}

// Key gives n an identity among its siblings, so that its element (and
// the state the element keeps) follows it when the list is reordered.
// Keys must be comparable and unique among siblings.
func Key(k any, n Node) Node {
	if n == nil {
		return nil
	}
	return keyed{k, n}
}

type keyed struct {
	key any
	n   Node
}

func (k keyed) NewElement() Element { return k.n.NewElement() }

// If returns n when cond is true and nil otherwise. Containers skip nil
// children. n is built either way; use a plain if for costly subtrees.
func If(cond bool, n Node) Node {
	if cond {
		return n
	}
	return nil
}

// Size is a width and height in logical pixels.
type Size struct{ W, H float32 }

// Inf is an unbounded length in Constraints.
const Inf = float32(1e30)

// Constraints are the sizes a parent allows: Min ≤ size ≤ Max. Max may be
// Inf along an axis that scrolls or grows with its content.
type Constraints struct{ Min, Max Size }

// Tight allows exactly s.
func Tight(s Size) Constraints { return Constraints{s, s} }

// Loose allows anything up to s.
func Loose(s Size) Constraints { return Constraints{Max: s} }

// Constrain clamps s into c.
func (c Constraints) Constrain(s Size) Size {
	return Size{min(max(s.W, c.Min.W), c.Max.W), min(max(s.H, c.Min.H), c.Max.H)}
}

// Loosen drops the minimum.
func (c Constraints) Loosen() Constraints { return Constraints{Max: c.Max} }

// Deflate shrinks c by insets, keeping it valid.
func (c Constraints) Deflate(in Insets) Constraints {
	dw, dh := in.Left+in.Right, in.Top+in.Bottom
	shrink := func(v, d float32) float32 {
		if v >= Inf {
			return Inf
		}
		return max(v-d, 0)
	}
	return Constraints{
		Min: Size{shrink(c.Min.W, dw), shrink(c.Min.H, dh)},
		Max: Size{shrink(c.Max.W, dw), shrink(c.Max.H, dh)},
	}
}

// Insets are distances from the four edges.
type Insets struct{ Top, Right, Bottom, Left float32 }

// All returns equal insets on every side.
func All(v float32) Insets { return Insets{v, v, v, v} }

// Symmetric returns insets of h on the left and right and v on the top
// and bottom. Insets are not mirrored in a right-to-left locale.
func Symmetric(h, v float32) Insets { return Insets{v, h, v, h} }

// Align places a child inside a larger box: X runs from 0 (the start
// edge) to 1 (the end edge), Y from 0 (top) to 1 (bottom). The start is
// the left edge, or the right one in a right-to-left locale.
type Align struct{ X, Y float32 }

// Common alignments.
var (
	TopStart    = Align{0, 0}
	TopEnd      = Align{1, 0}
	Center      = Align{0.5, 0.5}
	CenterStart = Align{0, 0.5}
	CenterEnd   = Align{1, 0.5}
)

// rtlAt reports whether a's horizontal place depends on the direction
// and the locale at cx is right to left.
func (a Align) rtlAt(cx *Ctx) bool { return a.X != 0.5 && LocaleOf(cx).RTL }

func (a Align) place(box, child Size, rtl bool) paint.Point {
	x := a.X
	if rtl {
		x = 1 - x
	}
	return paint.Pt((box.W-child.W)*x, (box.H-child.H)*a.Y)
}
