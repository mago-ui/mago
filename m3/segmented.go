package m3

import (
	"strconv"

	"github.com/mago-ui/mago/m3/icons"
	"github.com/mago-ui/mago/paint"
	"github.com/mago-ui/mago/text"
	"github.com/mago-ui/mago/theme"
	"github.com/mago-ui/mago/ui"
	"github.com/mago-ui/mago/ui/key"
)

// Segment is a choice of a SegmentedButton.
type Segment[T comparable] struct {
	Value    T
	Label    string
	Icon     icons.Icon
	Disabled bool
}

// SegmentedButton is the M3 segmented button with one choice: outlined
// segments of equal width side by side, the selected one filled and
// marked with a check. Label names the group for screen readers; a
// segment with only an icon should have a Label too, as its name.
type SegmentedButton[T comparable] struct {
	Segments []Segment[T]
	Value    T
	OnChange func(T)
	Label    string
	Disabled bool
}

// NewElement implements ui.Node.
func (SegmentedButton[T]) NewElement() ui.Element { return &segmentedElem[T]{} }

type segmentedElem[T comparable] struct {
	n   SegmentedButton[T]
	rtl bool
	h   float32 // the segments' height at the theme's density
}

func (e *segmentedElem[T]) Update(cx *ui.Ctx, n ui.Node) {
	e.n = n.(SegmentedButton[T])
	e.rtl = ui.LocaleOf(cx).RTL
	t := theme.Of(cx)
	c := &t.Colors
	e.h = dense(t, 40)
	last := len(e.n.Segments) - 1
	kids := make([]ui.Node, len(e.n.Segments))
	for i, sg := range e.n.Segments {
		sel := sg.Value == e.n.Value
		dis := sg.Disabled || e.n.Disabled
		var corners paint.Radii
		start, end := i == 0, i == last
		if e.rtl {
			start, end = end, start
		}
		if start {
			corners.TL, corners.BL = 20, 20
		}
		if end {
			corners.TR, corners.BR = 20, 20
		}
		var bg paint.Color
		fg, outline := c.OnSurface, c.Outline
		if sel {
			bg, fg = c.SecondaryContainer, c.OnSecondaryContainer
		}
		if dis {
			fg, outline = c.OnSurface.WithAlpha(t.State.DisabledContent), c.OnSurface.WithAlpha(t.State.DisabledContainer)
			if sel {
				bg = 0
			}
		}
		ic := sg.Icon
		if sel {
			ic = icons.Check
		}
		var row []ui.Node
		if !ic.IsZero() {
			row = append(row, Icon{Icon: ic, Size: 18, Color: fg})
		}
		if sg.Label != "" {
			// Expanded: a segment narrower than its label (larger text, a
			// narrow pane) cuts it with an ellipsis instead of overlapping.
			row = append(row, ui.Expand{Flex: 1, Child: Text{Text: sg.Label, Style: LabelLarge, Color: fg, MaxLines: 1, Align: text.Center}})
		}
		r := ui.Row(row...)
		r.Gap, r.Cross = 8, ui.CrossCenter
		content := shrinkWrap{child: r} // centered as a group; the label cut when narrow
		var click func()
		if e.n.OnChange != nil {
			click = func() { e.n.OnChange(sg.Value) }
		}
		sem := ui.Semantics{Role: ui.RoleRadioButton, Label: sg.Label, Checked: ui.Unchecked, Disabled: dis}
		if sel {
			sem.Checked = ui.Checked
		}
		kids[i] = ui.Describe(sem, ui.Clickable{OnClick: click, Disabled: dis, Content: func(s ui.Interaction) ui.Node {
			return surface{corners: corners, color: bg, outline: outline, width: 1, content: fg, state: s,
				opacity: t.State, focus: c.Secondary, disabled: dis, level: -1,
				child: ui.Box{Height: dense(t, 40), MinWidth: 48, Padding: ui.Symmetric(12, 0), Align: ui.Center, Child: content}}
		}})
	}
	cx.SetChildren(kids...)
}

// Layout makes the segments equally wide, the widest one's width or
// less to fit, and overlaps their outlines.
func (e *segmentedElem[T]) Layout(cx *ui.Ctx, c ui.Constraints) ui.Size {
	n := cx.Len()
	if n == 0 {
		return c.Min
	}
	var w float32
	h := e.h
	for i := range n {
		w = max(w, cx.Child(i).Layout(ui.Loose(ui.Size{W: ui.Inf, H: h})).W)
	}
	if c.Max.W < ui.Inf {
		w = min(w, (c.Max.W+float32(n-1))/float32(n))
	}
	for i := range n {
		k := cx.Child(i)
		k.Layout(ui.Tight(ui.Size{W: w, H: h}))
		j := i
		if e.rtl {
			j = n - 1 - i
		}
		k.Place(paint.Pt(float32(j)*(w-1), 0))
	}
	return c.Constrain(ui.Size{W: float32(n)*(w-1) + 1, H: h})
}

func (e *segmentedElem[T]) Paint(cx *ui.Ctx, l *paint.List) { cx.PaintChildren(l) }

// Semantics implements ui.Semanticer.
func (e *segmentedElem[T]) Semantics(*ui.Ctx) ui.Semantics {
	return ui.Semantics{Role: ui.RoleRadioGroup, Label: e.n.Label, Disabled: e.n.Disabled}
}

// Stepper changes a number by steps with − and + buttons around it, or
// with the arrow keys while one of the buttons has focus (Page Up and
// Page Down move ten steps, Home and End to the ends). Step is 1 unless
// set; Min and Max bound the value when Max is above Min. Format writes
// the value (%g by default).
//
// Extension: M3 has no stepper: it is two standard icon buttons around
// the value in BodyLarge.
type Stepper struct {
	Value, Min, Max, Step float64
	OnChange              func(float64)
	Label                 string
	Format                func(float64) string
	Disabled              bool
}

// NewElement implements ui.Node.
func (Stepper) NewElement() ui.Element { return &stepperElem{} }

type stepperElem struct {
	ui.PassThrough
	n Stepper
}

func (e *stepperElem) bounded() bool { return e.n.Max > e.n.Min }

func (e *stepperElem) step() float64 {
	if e.n.Step > 0 {
		return e.n.Step
	}
	return 1
}

func (e *stepperElem) set(v float64) {
	if e.bounded() {
		v = min(max(v, e.n.Min), e.n.Max)
	}
	if v != e.n.Value && e.n.OnChange != nil && !e.n.Disabled {
		e.n.OnChange(v)
		e.n.Value = v
	}
}

func (e *stepperElem) Update(cx *ui.Ctx, n ui.Node) {
	e.n = n.(Stepper)
	t := theme.Of(cx)
	c := &t.Colors
	s := strconv.FormatFloat(e.n.Value, 'g', -1, 64)
	if e.n.Format != nil {
		s = e.n.Format(e.n.Value)
	}
	atMin := e.bounded() && e.n.Value <= e.n.Min
	atMax := e.bounded() && e.n.Value >= e.n.Max
	dec := IconButton{Icon: icons.Remove, Label: "−", Disabled: e.n.Disabled || atMin, OnClick: func() { e.set(e.n.Value - e.step()) }}
	inc := IconButton{Icon: icons.Add, Label: "+", Disabled: e.n.Disabled || atMax, OnClick: func() { e.set(e.n.Value + e.step()) }}
	value := ui.Box{MinWidth: 40, Padding: ui.Symmetric(4, 0), Align: ui.Center,
		Child: ui.Describe(ui.Semantics{Hidden: true}, Text{Text: s, Style: BodyLarge, Color: enabledColor(t, c.OnSurface, e.n.Disabled)})}
	row := ui.Row(dec, value, inc)
	row.Cross = ui.CrossCenter
	border := c.Outline
	if e.n.Disabled {
		border = c.OnSurface.WithAlpha(t.State.DisabledContainer)
	}
	sem := ui.Semantics{Role: ui.RoleSpinButton, Label: e.n.Label, Value: s, Disabled: e.n.Disabled,
		OnIncrement: func() { e.set(e.n.Value + e.step()) }, OnDecrement: func() { e.set(e.n.Value - e.step()) }}
	if e.bounded() {
		sem.Range = ui.Range{Min: e.n.Min, Max: e.n.Max, Now: e.n.Value}
	}
	hadFocus := cx.FocusWithin()
	cx.SetChildren(ui.Describe(sem, ui.Box{Height: dense(t, 40), Radius: dense(t, 40) / 2, BorderWidth: 1, BorderColor: border, Child: row}))
	// A button disabled at a bound loses the focus: pass it to the other.
	if hadFocus && !cx.FocusWithin() {
		cx.FocusFirst()
	}
}

func (e *stepperElem) Event(cx *ui.Ctx, ev ui.Event) bool {
	k, ok := ev.(ui.KeyEvent)
	if !ok || !k.Pressed || !k.Has(0) || e.n.Disabled {
		return false
	}
	v, s := e.n.Value, e.step()
	switch k.Key {
	case key.Up:
		v += s
	case key.Down:
		v -= s
	case key.PageUp:
		v += 10 * s
	case key.PageDown:
		v -= 10 * s
	case key.Home, key.End:
		if !e.bounded() {
			return false
		}
		v = e.n.Min
		if k.Key == key.End {
			v = e.n.Max
		}
	default:
		return false
	}
	e.set(v)
	cx.Changed()
	return true
}

// shrinkWrap lays its child out no wider than the child wants: a row
// with an expanding label then keeps its natural width, centered, and
// cuts the label only when the space given is narrower.
type shrinkWrap struct{ child ui.Node }

func (shrinkWrap) NewElement() ui.Element { return &shrinkWrapElem{} }

type shrinkWrapElem struct{ ui.PassThrough }

func (e *shrinkWrapElem) Update(cx *ui.Ctx, n ui.Node) { cx.SetChildren(n.(shrinkWrap).child) }

func (e *shrinkWrapElem) Layout(cx *ui.Ctx, c ui.Constraints) ui.Size {
	k := cx.Child(0)
	natural := k.Layout(ui.Loose(ui.Size{W: ui.Inf, H: c.Max.H}))
	if natural.W > c.Max.W {
		cc := c
		cc.Min.W = 0
		natural = k.Layout(ui.Constraints{Max: ui.Size{W: c.Max.W, H: c.Max.H}})
	}
	k.Place(paint.Point{})
	return c.Constrain(natural)
}
