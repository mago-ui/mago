package m3

import (
	"time"

	"github.com/mago-ui/mago/m3/icons"
	"github.com/mago-ui/mago/motion"
	"github.com/mago-ui/mago/paint"
	"github.com/mago-ui/mago/theme"
	"github.com/mago-ui/mago/ui"
	"github.com/mago-ui/mago/ui/key"
)

// control lays out a checkbox or radio button: the mark in its 40 dp
// state layer inside a 48 dp touch target, then the label. The whole row
// is the Clickable, so a click on the label toggles too.
//
// layer colors the hovered and focused state layer, press the pressed
// one and the ripple: M3 swaps them, so that a press on a selected
// control shows on-surface and on an unselected one primary.
func control(t *theme.Theme, s ui.Interaction, layer, press paint.Color, disabled bool, mark ui.Node, label string) ui.Node {
	s.PressPos = paint.Pt(20, 20) // selection controls ripple from the center
	box := ui.Box{Width: target(t), Height: target(t), Align: ui.Center, Child: surface{radius: 20, content: layer, pressLayer: press, state: s,
		opacity: t.State, focus: t.Colors.Secondary, disabled: disabled,
		child: ui.Box{Width: 40, Height: 40, Align: ui.Center, Child: mark}}}
	if label == "" {
		return box
	}
	row := ui.Row(box, Text{Text: label, Style: BodyLarge, Color: enabledColor(t, t.Colors.OnSurface, disabled)})
	row.Cross = ui.CrossCenter
	return row
}

// enabledColor returns c, or the disabled content color.
func enabledColor(t *theme.Theme, c paint.Color, disabled bool) paint.Color {
	if disabled {
		return t.Colors.OnSurface.WithAlpha(t.State.DisabledContent)
	}
	return c
}

// selectTween is how long a mark takes to appear.
const selectTween = 150 * time.Millisecond

// markAnim animates a mark between states: it restarts when the state
// changes after the first update.
type markAnim struct {
	seen  bool
	state uint8
	start time.Duration
}

// progress takes the new state and returns the progress of the change, 0 to
// 1, asking for frames until it is done.
func (a *markAnim) progress(cx *ui.Ctx, state uint8) float32 {
	now := cx.Now()
	if !a.seen || cx.Env().ReduceMotion {
		a.seen, a.state, a.start = true, state, -selectTween
	} else if state != a.state {
		a.state, a.start = state, now
	}
	tw := motion.Tween{Start: a.start, Duration: selectTween, Curve: motion.StandardDecelerate}
	if !tw.Done(now) {
		cx.RedrawAt(now + 16*time.Millisecond)
	}
	return float32(tw.At(now))
}

// Checkbox is the M3 checkbox, with an optional label after it.
// Indeterminate shows a dash for a group that is partly checked; a click
// on it checks. Error draws it in the error color, for a required box
// left empty.
type Checkbox struct {
	Checked       bool
	Indeterminate bool
	Label         string
	OnChange      func(checked bool)
	Error         bool
	Disabled      bool
}

// NewElement implements ui.Node.
func (Checkbox) NewElement() ui.Element { return newComposite() }

func (b Checkbox) build(_ *ui.Ctx, t *theme.Theme) ui.Node {
	c := &t.Colors
	state := checkOff
	switch {
	case b.Indeterminate:
		state = checkDash
	case b.Checked:
		state = checkOn
	}
	box, mark, outline, layer, press := c.Primary, c.OnPrimary, c.OnSurfaceVariant, c.Primary, c.OnSurface
	if state == checkOff {
		layer, press = c.OnSurface, c.Primary
	}
	if b.Error {
		box, mark, outline, layer, press = c.Error, c.OnError, c.Error, c.Error, c.Error
	}
	if b.Disabled {
		box, mark = c.OnSurface.WithAlpha(t.State.DisabledContent), c.Surface
		outline = box
	}
	sem := ui.Semantics{Role: ui.RoleCheckBox, Checked: ui.Unchecked, Disabled: b.Disabled}
	switch state {
	case checkOn:
		sem.Checked = ui.Checked
	case checkDash:
		sem.Checked = ui.Mixed
	}
	var click func()
	if b.OnChange != nil {
		next := b.Indeterminate || !b.Checked
		click = func() { b.OnChange(next) }
	}
	return ui.Describe(sem, ui.Clickable{OnClick: click, Disabled: b.Disabled, Content: func(s ui.Interaction) ui.Node {
		o := outline
		if state == checkOff && !b.Error && !b.Disabled && (s.Hovered || s.Focused || s.Pressed) {
			o = c.OnSurface
		}
		return control(t, s, layer, press, b.Disabled, checkMark{state: state, box: box, mark: mark, outline: o}, b.Label)
	}})
}

const (
	checkOff uint8 = iota
	checkOn
	checkDash
)

// checkMark draws the 18 dp box of a checkbox.
type checkMark struct {
	state              uint8
	box, mark, outline paint.Color
}

func (checkMark) NewElement() ui.Element { return &checkElem{} }

type checkElem struct {
	n    checkMark
	anim markAnim
}

func (e *checkElem) Update(cx *ui.Ctx, n ui.Node) { e.n = n.(checkMark) }

func (e *checkElem) Layout(_ *ui.Ctx, c ui.Constraints) ui.Size {
	return c.Constrain(ui.Size{W: 18, H: 18})
}

func (e *checkElem) Paint(cx *ui.Ctx, l *paint.List) {
	n := &e.n
	p := e.anim.progress(cx, n.state)
	sz := cx.Size()
	l.PushTransform(paint.Translate((sz.W-18)/2, (sz.H-18)/2))
	defer l.Pop()
	if n.state == checkOff {
		l.StrokeRRect(paint.RoundRect(paint.XYWH(1, 1, 16, 16), 1), paint.Stroke{Width: 2}, paint.Solid(n.outline))
		return
	}
	l.FillRRect(paint.RoundRect(paint.XYWH(0, 0, 18, 18), 2), paint.Solid(n.box))
	var m paint.Path
	if n.state == checkOn {
		m.MoveTo(4.5, 9.5).LineTo(7.5, 12.5).LineTo(13.5, 6)
	} else {
		m.MoveTo(5, 9).LineTo(13, 9)
	}
	// The mark draws in from the start.
	l.PushClipRect(paint.XYWH(0, 0, 18*p, 18))
	l.Stroke(&m, paint.Stroke{Width: 2, Join: paint.RoundJoin}, paint.Solid(n.mark))
	l.Pop()
}

// Radio is the M3 radio button, with an optional label after it.
// RadioGroup handles a set of them with the arrow keys.
type Radio struct {
	Selected bool
	Label    string
	OnSelect func()
	Disabled bool
}

// NewElement implements ui.Node.
func (Radio) NewElement() ui.Element { return newComposite() }

func (r Radio) build(_ *ui.Ctx, t *theme.Theme) ui.Node {
	c := &t.Colors
	ring, layer, press := c.OnSurfaceVariant, c.OnSurface, c.Primary
	if r.Selected {
		ring, layer, press = c.Primary, c.Primary, c.OnSurface
	}
	if r.Disabled {
		ring = c.OnSurface.WithAlpha(t.State.DisabledContent)
	}
	sem := ui.Semantics{Role: ui.RoleRadioButton, Checked: ui.Unchecked, Disabled: r.Disabled}
	if r.Selected {
		sem.Checked = ui.Checked
	}
	return ui.Describe(sem, ui.Clickable{OnClick: r.OnSelect, Disabled: r.Disabled, Content: func(s ui.Interaction) ui.Node {
		col := ring
		if !r.Selected && !r.Disabled && (s.Hovered || s.Focused || s.Pressed) {
			col = c.OnSurface
		}
		return control(t, s, layer, press, r.Disabled, radioMark{on: r.Selected, color: col}, r.Label)
	}})
}

// radioMark draws the 20 dp ring of a radio button and its dot.
type radioMark struct {
	on    bool
	color paint.Color
}

func (radioMark) NewElement() ui.Element { return &radioElem{} }

type radioElem struct {
	n    radioMark
	anim markAnim
}

func (e *radioElem) Update(cx *ui.Ctx, n ui.Node) { e.n = n.(radioMark) }

func (e *radioElem) Layout(_ *ui.Ctx, c ui.Constraints) ui.Size {
	return c.Constrain(ui.Size{W: 20, H: 20})
}

func (e *radioElem) Paint(cx *ui.Ctx, l *paint.List) {
	var state uint8
	if e.n.on {
		state = 1
	}
	p := e.anim.progress(cx, state)
	sz := cx.Size()
	x, y := sz.W/2, sz.H/2
	var ring paint.Path
	ring.Circle(x, y, 9)
	l.Stroke(&ring, paint.Stroke{Width: 2}, paint.Solid(e.n.color))
	if !e.n.on {
		return
	}
	var dot paint.Path
	dot.Circle(x, y, 5*p)
	l.Fill(&dot, paint.NonZero, paint.Solid(e.n.color))
}

// RadioOption is a choice of a RadioGroup.
type RadioOption[T comparable] struct {
	Value    T
	Label    string
	Disabled bool
}

// RadioGroup is a column of radio buttons, one per option, with Value
// selected. The arrow keys move the selection and the focus along the
// group, as platform radio groups do. Label names the group for screen
// readers.
type RadioGroup[T comparable] struct {
	Value    T
	Options  []RadioOption[T]
	OnChange func(T)
	Label    string
	Disabled bool
}

// NewElement implements ui.Node.
func (RadioGroup[T]) NewElement() ui.Element { return &radioGroupElem[T]{} }

type radioGroupElem[T comparable] struct {
	ui.PassThrough
	n RadioGroup[T]
}

func (e *radioGroupElem[T]) Update(cx *ui.Ctx, n ui.Node) {
	e.n = n.(RadioGroup[T])
	kids := make([]ui.Node, len(e.n.Options))
	for i, o := range e.n.Options {
		var sel func()
		if e.n.OnChange != nil {
			sel = func() { e.n.OnChange(o.Value) }
		}
		kids[i] = Radio{Selected: o.Value == e.n.Value, Label: o.Label, OnSelect: sel, Disabled: o.Disabled || e.n.Disabled}
	}
	cx.SetChildren(ui.Column(kids...))
}

// Semantics implements ui.Semanticer.
func (e *radioGroupElem[T]) Semantics(*ui.Ctx) ui.Semantics {
	return ui.Semantics{Role: ui.RoleRadioGroup, Label: e.n.Label, Disabled: e.n.Disabled}
}

// Event moves the selection with the arrow keys from the focused radio
// button, skipping disabled ones and wrapping around.
func (e *radioGroupElem[T]) Event(cx *ui.Ctx, ev ui.Event) bool {
	k, ok := ev.(ui.KeyEvent)
	if !ok || !k.Pressed || !k.Has(0) || cx.Len() == 0 || e.n.Disabled {
		return false
	}
	step := 0
	rtl := ui.LocaleOf(cx).RTL
	switch k.Key {
	case key.Up:
		step = -1
	case key.Down:
		step = 1
	case key.Left, key.Right:
		step = 1
		if (k.Key == key.Left) != rtl {
			step = -1
		}
	default:
		return false
	}
	col := cx.Child(0)
	n := col.Len()
	cur := -1
	for i := range n {
		if col.Child(i).FocusWithin() {
			cur = i
		}
	}
	if cur < 0 {
		return false
	}
	for i, j := 0, cur; i < n; i++ {
		j = (j + step + n) % n
		if o := e.n.Options[j]; !o.Disabled {
			if e.n.OnChange != nil {
				e.n.OnChange(o.Value)
			}
			col.Child(j).FocusFirst()
			cx.Changed()
			return true
		}
	}
	return true
}

// Switch is the M3 switch, after its label when it has one. With Icons
// the handle shows a check when on and a cross when off.
type Switch struct {
	Checked  bool
	Label    string
	Icons    bool
	OnChange func(checked bool)
	Disabled bool
}

// NewElement implements ui.Node.
func (Switch) NewElement() ui.Element { return newComposite() }

func (w Switch) build(_ *ui.Ctx, t *theme.Theme) ui.Node {
	sem := ui.Semantics{Role: ui.RoleSwitch, Checked: ui.Unchecked, Disabled: w.Disabled}
	if w.Checked {
		sem.Checked = ui.Checked
	}
	var click func()
	if w.OnChange != nil {
		click = func() { w.OnChange(!w.Checked) }
	}
	return ui.Describe(sem, ui.Clickable{OnClick: click, Disabled: w.Disabled, Content: func(s ui.Interaction) ui.Node {
		track := switchTrack{on: w.Checked, icons: w.Icons, state: s, t: t}
		if w.Label == "" {
			return track
		}
		row := ui.Row(Text{Text: w.Label, Style: BodyLarge, Color: enabledColor(t, t.Colors.OnSurface, w.Disabled)}, track)
		row.Gap, row.Cross = 16, ui.CrossCenter
		return row
	}})
}

// switchTrack draws a switch: the 52×32 dp track in a 48 dp tall
// target, and the handle that slides along it.
type switchTrack struct {
	on, icons bool
	state     ui.Interaction
	t         *theme.Theme
}

func (switchTrack) NewElement() ui.Element { return &switchElem{} }

type switchElem struct {
	n switchTrack
	// The handle moves from pos0 (0 off, 1 on) since start.
	seen       bool
	pos0, pos1 float32
	start      time.Duration
}

const switchSlide = 250 * time.Millisecond

func (e *switchElem) Update(cx *ui.Ctx, n ui.Node) {
	ns := n.(switchTrack)
	var target float32
	if ns.on {
		target = 1
	}
	now := cx.Now()
	switch {
	case !e.seen || cx.Env().ReduceMotion:
		e.seen, e.pos0, e.pos1, e.start = true, target, target, now-switchSlide
	case target != e.pos1:
		e.pos0, e.pos1, e.start = e.pos(now), target, now
	}
	e.n = ns
	cx.Redraw()
}

func (e *switchElem) pos(now time.Duration) float32 {
	p := motion.Tween{Start: e.start, Duration: switchSlide, Curve: motion.Emphasized}.At(now)
	return e.pos0 + (e.pos1-e.pos0)*float32(p)
}

func (e *switchElem) Layout(_ *ui.Ctx, c ui.Constraints) ui.Size {
	return c.Constrain(ui.Size{W: 52, H: 48})
}

func (e *switchElem) Paint(cx *ui.Ctx, l *paint.List) {
	n, t := &e.n, e.n.t
	c := &t.Colors
	now := cx.Now()
	p := e.pos(now)
	if p != e.pos1 {
		cx.RedrawAt(now + 16*time.Millisecond)
	}
	s := n.state
	active := !s.Disabled && (s.Hovered || s.Focused || s.Pressed)
	track, outline, handle, icon, layer := c.SurfaceContainerHighest, c.Outline, c.Outline, c.SurfaceContainerHighest, c.OnSurface
	if active {
		handle = c.OnSurfaceVariant
	}
	if n.on {
		track, outline, handle, icon, layer = c.Primary, 0, c.OnPrimary, c.OnPrimaryContainer, c.Primary
		if active {
			handle = c.PrimaryContainer
		}
	}
	if s.Disabled {
		dc, dk := c.OnSurface.WithAlpha(t.State.DisabledContainer), c.OnSurface.WithAlpha(t.State.DisabledContent)
		if n.on {
			track, handle, icon = dc, c.Surface, dk
		} else {
			track, outline, handle, icon = c.SurfaceContainerHighest.WithAlpha(t.State.DisabledContainer), dc, dk, c.SurfaceContainerHighest.WithAlpha(t.State.DisabledContent)
		}
	}
	y := cx.Size().H/2 - 16
	rr := paint.RoundRect(paint.XYWH(0, y, 52, 32), 16)
	l.FillRRect(rr, paint.Solid(track))
	if outline != 0 {
		l.StrokeRRect(paint.RoundRect(rr.Rect.Inset(1), 15), paint.Stroke{Width: 2}, paint.Solid(outline))
	}
	// The handle: 16 dp off, 24 on or with icons, 28 while pressed.
	d := 16 + 8*p
	if n.icons {
		d = 24
	}
	if s.Pressed && !s.Disabled {
		d = 28
	}
	hx := 16 + 20*p
	if ui.LocaleOf(cx).RTL {
		hx = 52 - hx
	}
	hy := y + 16
	var a float32
	switch {
	case s.Disabled:
	case s.Pressed:
		a = t.State.Pressed
	case s.Focused:
		a = t.State.Focus
	case s.Hovered:
		a = t.State.Hover
	}
	if a > 0 {
		var sl paint.Path
		sl.Circle(hx, hy, 20)
		l.Fill(&sl, paint.NonZero, paint.Solid(layer.WithAlpha(a)))
	}
	var h paint.Path
	h.Circle(hx, hy, d/2)
	l.Fill(&h, paint.NonZero, paint.Solid(handle))
	if n.icons {
		ic := icons.Close
		if n.on {
			ic = icons.Check
		}
		const k = 16.0 / 24
		l.PushTransform(paint.Translate(hx-8, hy-8).Mul(paint.Scale(k, k)))
		ic.Draw(l, false, icon)
		l.Pop()
	}
	if s.FocusVisible {
		l.StrokeRRect(paint.RoundRect(rr.Rect.Inset(-3.5), 19.5), paint.Stroke{Width: 3}, paint.Solid(c.Secondary))
	}
}
