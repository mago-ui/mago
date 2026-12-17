package ui

import (
	"github.com/mago-ui/mago/paint"
	"github.com/mago-ui/mago/ui/key"
)

// Interaction is the state a Clickable shows.
type Interaction struct {
	Hovered, Pressed, Focused, Disabled bool
	// FocusVisible is set when focus came from the keyboard: the time
	// to show a focus ring.
	FocusVisible bool
	// Presses counts presses; PressPos is where the last one was, in
	// the Clickable's coordinates (its center for keys). Ripples start
	// there.
	Presses  int
	PressPos paint.Point
}

// Clickable runs OnClick when its content is clicked, or on Enter or
// Space while it has focus (Tab reaches it). Content builds what it shows
// for the current interaction state; it is called again when the state
// changes. Buttons, checkboxes and list items are built on it.
type Clickable struct {
	OnClick  func()
	Disabled bool
	// Cursor defaults to the pointing hand.
	Cursor  Cursor
	Content func(Interaction) Node
}

// NewElement implements Node.
func (Clickable) NewElement() Element { return &clickElem{} }

type clickElem struct {
	n     Clickable
	state Interaction
}

func (c *clickElem) Update(cx *Ctx, n Node) {
	c.n = n.(Clickable)
	c.state.Disabled = c.n.Disabled
	c.state.Focused = cx.Focused()
	c.state.FocusVisible = cx.FocusVisible()
	c.state.Hovered = cx.Hovered()
	if c.n.Disabled {
		c.state.Pressed = false
	}
	cx.SetFocusable(!c.n.Disabled)
	cur := c.n.Cursor
	if cur == CursorDefault && !c.n.Disabled {
		cur = CursorPointer
	}
	cx.SetCursor(cur)
	var kid Node
	if c.n.Content != nil {
		kid = c.n.Content(c.state)
	}
	cx.SetChildren(kid)
}

func (*clickElem) preciseLayout() {}

// Semantics implements Semanticer: a button, labeled by its content.
func (c *clickElem) Semantics(*Ctx) Semantics {
	return Semantics{Role: RoleButton, Disabled: c.n.Disabled, OnActivate: c.n.OnClick}
}

func (c *clickElem) Layout(cx *Ctx, cs Constraints) Size { return layoutChild(cx, cs) }

func (c *clickElem) Paint(cx *Ctx, l *paint.List) { cx.PaintChildren(l) }

func (c *clickElem) set(cx *Ctx, pressed bool) {
	if c.state.Pressed != pressed {
		c.state.Pressed = pressed
		cx.Rebuild()
	}
}

func (c *clickElem) click(cx *Ctx) {
	if c.n.OnClick != nil && !c.n.Disabled {
		c.n.OnClick()
		cx.Changed()
	}
}

func (c *clickElem) Event(cx *Ctx, e Event) bool {
	switch e := e.(type) {
	case PointerEvent:
		inside := e.Pos.X >= 0 && e.Pos.Y >= 0 && e.Pos.X < cx.size.W && e.Pos.Y < cx.size.H
		switch e.Kind {
		case PointerEnter, PointerLeave:
			cx.Rebuild()
			return false
		case PointerPress:
			if c.n.Disabled || e.Button != ButtonLeft || cx.Env().Behavior.IsContextClick(e) {
				return false
			}
			c.state.Presses++
			c.state.PressPos = e.Pos
			c.set(cx, true)
			return true
		case PointerMove:
			if e.Buttons&ButtonLeft != 0 && cx.w.capture == cx {
				c.set(cx, inside)
				return true
			}
		case PointerRelease:
			if c.state.Pressed && inside {
				c.click(cx)
			}
			c.set(cx, false)
			return true
		case PointerCancel:
			c.set(cx, false)
			return true
		}
	case KeyEvent:
		activate := e.Key == key.Enter || e.Key == key.Space || e.Key == key.NumpadEnter
		if c.n.Disabled || !activate || !e.Has(0) {
			return false
		}
		switch {
		case e.Pressed && !e.Repeat:
			c.state.Presses++
			c.state.PressPos = paint.Pt(cx.Size().W/2, cx.Size().H/2)
			c.set(cx, true)
			c.click(cx)
		case !e.Pressed:
			c.set(cx, false)
		}
		return true
	case FocusEvent:
		cx.Rebuild()
	}
	return false
}
