// Package kit is a small widget set for the todo example, built on the ui
// core alone: buttons, a text field, a checkbox, a switch, segmented
// buttons and a slider in Material 3 colors. The real components are the
// m3 package of step 7; this one shows that widgets outside ui are made
// the same way as the core's own.
package kit

import (
	"fmt"

	"github.com/mago-ui/mago/paint"
	"github.com/mago-ui/mago/text"
	"github.com/mago-ui/mago/ui"
	"github.com/mago-ui/mago/ui/key"
)

// Palette is a set of M3 color roles.
type Palette struct {
	Primary, OnPrimary, PrimaryContainer, OnPrimaryContainer paint.Color
	SecondaryContainer, OnSecondaryContainer                 paint.Color
	Surface, OnSurface, OnSurfaceVariant                     paint.Color
	SurfaceContainer, SurfaceContainerHigh                   paint.Color
	Outline, OutlineVariant, Error                           paint.Color
}

// Light and Dark are the M3 baseline schemes.
var (
	Light = Palette{
		Primary: paint.Hex(0x6750A4), OnPrimary: paint.Hex(0xFFFFFF),
		PrimaryContainer: paint.Hex(0xEADDFF), OnPrimaryContainer: paint.Hex(0x4F378B),
		SecondaryContainer: paint.Hex(0xE8DEF8), OnSecondaryContainer: paint.Hex(0x4A4458),
		Surface: paint.Hex(0xFEF7FF), OnSurface: paint.Hex(0x1D1B20), OnSurfaceVariant: paint.Hex(0x49454F),
		SurfaceContainer: paint.Hex(0xF3EDF7), SurfaceContainerHigh: paint.Hex(0xECE6F0),
		Outline: paint.Hex(0x79747E), OutlineVariant: paint.Hex(0xCAC4D0), Error: paint.Hex(0xB3261E),
	}
	Dark = Palette{
		Primary: paint.Hex(0xD0BCFF), OnPrimary: paint.Hex(0x381E72),
		PrimaryContainer: paint.Hex(0x4F378B), OnPrimaryContainer: paint.Hex(0xEADDFF),
		SecondaryContainer: paint.Hex(0x4A4458), OnSecondaryContainer: paint.Hex(0xE8DEF8),
		Surface: paint.Hex(0x141218), OnSurface: paint.Hex(0xE6E0E9), OnSurfaceVariant: paint.Hex(0xCAC4D0),
		SurfaceContainer: paint.Hex(0x211F26), SurfaceContainerHigh: paint.Hex(0x2B2930),
		Outline: paint.Hex(0x938F99), OutlineVariant: paint.Hex(0x49454F), Error: paint.Hex(0xF2B8B5),
	}
)

// P is the palette widgets use. Until the theme of step 6 there is no
// way to pass it down the tree, so the app sets it before building.
var P = Light

var (
	body  = text.Style{Size: 14, LineHeight: 20}
	label = text.Style{Size: 14, LineHeight: 20, Weight: text.Medium}
	small = text.Style{Size: 12, LineHeight: 16}
	title = text.Style{Size: 22, LineHeight: 28}
)

// Opt customizes a widget.
type Opt func(*opts)

type opts struct {
	disabled bool
	err      string
	submit   func()
}

func apply(o []Opt) opts {
	var v opts
	for _, f := range o {
		f(&v)
	}
	return v
}

// Disabled disables a widget.
func Disabled(b bool) Opt { return func(o *opts) { o.disabled = o.disabled || b } }

// Error shows a validation message under a field.
func Error(msg string) Opt { return func(o *opts) { o.err = msg } }

// OnSubmit runs f on Enter in a field.
func OnSubmit(f func()) Opt { return func(o *opts) { o.submit = f } }

// Text shows a line of body text.
func Text(s string) ui.Node { return ui.Text{Text: s, Style: body, Color: P.OnSurface} }

// Heading shows a title.
func Heading(s string) ui.Node { return ui.Text{Text: s, Style: title, Color: P.OnSurface} }

// stateLayer returns the M3 state layer opacity for an interaction.
func stateLayer(s ui.Interaction) float32 {
	switch {
	case s.Disabled:
		return 0
	case s.Pressed:
		return 0.10
	case s.Focused:
		return 0.10
	case s.Hovered:
		return 0.08
	}
	return 0
}

// over blends c over base with opacity a.
func over(base, c paint.Color, a float32) paint.Color {
	mix := func(x, y uint8) uint8 { return uint8(float32(x)*(1-a) + float32(y)*a + 0.5) }
	return paint.RGBA(mix(base.R(), c.R()), mix(base.G(), c.G()), mix(base.B(), c.B()), base.A())
}

func button(caption string, onClick func(), filled bool, o []Opt) ui.Node {
	v := apply(o)
	return ui.Clickable{OnClick: onClick, Disabled: v.disabled, Content: func(s ui.Interaction) ui.Node {
		bg, fg := P.Primary, P.OnPrimary
		if !filled {
			bg, fg = 0, P.Primary
		}
		if s.Disabled {
			bg, fg = 0, P.OnSurface.WithAlpha(0.38)
			if filled {
				bg = P.OnSurface.WithAlpha(0.12)
			}
		}
		if a := stateLayer(s); a > 0 {
			if bg == 0 {
				bg = fg.WithAlpha(a)
			} else {
				bg = over(bg, fg, a)
			}
		}
		return ui.Box{Color: bg, Radius: 20, Height: 40, Padding: ui.Symmetric(24, 0), Align: ui.Center,
			Child: ui.Text{Text: caption, Style: label, Color: fg}}
	}}
}

// FilledButton is the primary action.
func FilledButton(caption string, onClick func(), o ...Opt) ui.Node {
	return button(caption, onClick, true, o)
}

// TextButton is a low-emphasis action.
func TextButton(caption string, onClick func(), o ...Opt) ui.Node {
	return button(caption, onClick, false, o)
}

// IconButton is a round button with a symbol; name is for accessibility.
func IconButton(symbol, name string, onClick func()) ui.Node {
	_ = name // the semantics API comes later in step 5
	return ui.Clickable{OnClick: onClick, Content: func(s ui.Interaction) ui.Node {
		var bg paint.Color
		if a := stateLayer(s); a > 0 {
			bg = P.OnSurfaceVariant.WithAlpha(a)
		}
		return ui.Box{Width: 40, Height: 40, Radius: 20, Color: bg, Align: ui.Center,
			Child: ui.Text{Text: symbol, Style: text.Style{Size: 18}, Color: P.OnSurfaceVariant}}
	}}
}

// TextField edits *v: an outlined field with a label above and an error
// message below.
func TextField(labelText string, v *string, o ...Opt) ui.Node {
	op := apply(o)
	border, width := P.Outline, float32(1)
	if op.err != "" {
		border = P.Error
	}
	field := ui.Box{Radius: 4, BorderWidth: width, BorderColor: border, Padding: ui.Symmetric(16, 10),
		Child: ui.TextInput{Value: v, Style: text.Style{Size: 16, LineHeight: 24}, Color: P.OnSurface,
			CaretColor: P.Primary, OnSubmit: op.submit}}
	kids := []ui.Node{ui.Text{Text: labelText, Style: small, Color: P.OnSurfaceVariant}, field}
	if op.err != "" {
		kids = append(kids, ui.Text{Text: op.err, Style: small, Color: P.Error})
	}
	col := ui.Column(kids...)
	col.Gap, col.Cross = 4, ui.Stretch
	return col
}

func toggleRow(caption string, onClick func(), control func(ui.Interaction) ui.Node) ui.Node {
	return ui.Clickable{OnClick: onClick, Content: func(s ui.Interaction) ui.Node {
		row := ui.Row(control(s), ui.Text{Text: caption, Style: body, Color: P.OnSurface})
		row.Gap, row.Cross = 12, ui.CrossCenter
		return ui.Box{MinHeight: 40, Align: ui.CenterL, Child: row}
	}}
}

// Checkbox edits *v.
func Checkbox(caption string, v *bool) ui.Node {
	on := *v
	return toggleRow(caption, func() { *v = !*v }, func(s ui.Interaction) ui.Node {
		box := ui.Box{Width: 18, Height: 18, Radius: 2, BorderWidth: 2, BorderColor: P.OnSurfaceVariant}
		if on {
			box = ui.Box{Width: 18, Height: 18, Radius: 2, Color: P.Primary, Align: ui.Center,
				Child: ui.Text{Text: "✓", Style: text.Style{Size: 14, Weight: text.Bold}, Color: P.OnPrimary}}
		}
		var halo paint.Color
		if a := stateLayer(s); a > 0 {
			halo = P.OnSurface.WithAlpha(a)
		}
		return ui.Box{Width: 40, Height: 40, Radius: 20, Color: halo, Align: ui.Center, Child: box}
	})
}

// Switch edits *v.
func Switch(caption string, v *bool) ui.Node {
	on := *v
	return toggleRow(caption, func() { *v = !*v }, func(s ui.Interaction) ui.Node {
		track, thumb, border := P.SurfaceContainerHigh, P.Outline, P.Outline
		size, align := float32(16), ui.CenterL
		if on {
			track, thumb, border, size, align = P.Primary, P.OnPrimary, P.Primary, 24, ui.CenterR
		}
		if s.Pressed {
			size = 28
		}
		return ui.Box{Width: 52, Height: 32, Radius: 16, Color: track, BorderWidth: 2, BorderColor: border,
			Padding: ui.Symmetric(4, 0), Align: align,
			Child: ui.Box{Width: size, Height: size, Radius: size / 2, Color: thumb}}
	})
}

// Option is one choice of a segmented button.
type Option[T comparable] struct {
	Value T
	Label string
}

// Choice makes an Option.
func Choice[T comparable](v T, label string) Option[T] { return Option[T]{Value: v, Label: label} }

// Segmented picks one of options into *v.
func Segmented[T comparable](v *T, options []Option[T]) ui.Node {
	var segs []ui.Node
	for _, o := range options {
		selected := o.Value == *v
		segs = append(segs, ui.Expanded(ui.Clickable{OnClick: func() { *v = o.Value }, Content: func(s ui.Interaction) ui.Node {
			bg, fg := P.Surface, P.OnSurface
			if selected {
				bg, fg = P.SecondaryContainer, P.OnSecondaryContainer
			}
			if a := stateLayer(s); a > 0 {
				bg = over(bg, fg, a)
			}
			t := o.Label
			if selected {
				t = "✓ " + t
			}
			// Square segments: the clip of the outline rounds the ends.
			return ui.Box{Height: 38, Color: bg, Align: ui.Center,
				Child: ui.Text{Text: t, Style: label, Color: fg}}
		}}))
	}
	row := ui.Row(segs...)
	row.Gap = 1
	// The outline shows through the gaps between segments; the border
	// keeps the clip inside it, so the rounded ends keep their outline.
	return ui.Box{Radius: 20, Padding: ui.All(1), Clip: true, Color: P.Outline,
		BorderWidth: 1, BorderColor: P.Outline, Child: row}
}

// Slider edits *v in [lo, hi] in whole steps.
func Slider(labelText string, v *float64, lo, hi float64) ui.Node {
	row := ui.Row(
		ui.Text{Text: labelText, Style: body, Color: P.OnSurface},
		ui.Expanded(slider{v: v, lo: lo, hi: hi, value: *v}),
		ui.Text{Text: fmt.Sprintf("%.0f", *v), Style: label, Color: P.OnSurface},
	)
	row.Gap, row.Cross = 16, ui.CrossCenter
	return row
}

// slider is a widget with its own element: it handles dragging itself.
type slider struct {
	v      *float64
	lo, hi float64
	value  float64
}

func (s slider) NewElement() ui.Element { return &sliderElem{} }

type sliderElem struct {
	n        slider
	dragging bool
}

func (e *sliderElem) Update(cx *ui.Ctx, n ui.Node) {
	e.n = n.(slider)
	cx.SetFocusable(true)
	cx.SetCursor(ui.CursorPointer)
}

func (e *sliderElem) Layout(_ *ui.Ctx, c ui.Constraints) ui.Size {
	return c.Constrain(ui.Size{W: 200, H: 44})
}

func (e *sliderElem) Paint(cx *ui.Ctx, l *paint.List) {
	sz := cx.Size()
	const pad = 10
	frac := float32((e.n.value - e.n.lo) / (e.n.hi - e.n.lo))
	x := pad + frac*(sz.W-2*pad)
	y := sz.H / 2
	l.FillRRect(paint.RoundRect(paint.Rect{X0: pad, Y0: y - 8, X1: x - 6, Y1: y + 8}, 8), paint.Solid(P.Primary))
	l.FillRRect(paint.RoundRect(paint.Rect{X0: x + 6, Y0: y - 8, X1: sz.W - pad, Y1: y + 8}, 8), paint.Solid(P.SecondaryContainer))
	h := float32(44)
	if cx.Focused() || e.dragging {
		l.FillRRect(paint.RoundRect(paint.XYWH(x-6, y-h/2, 12, h), 6), paint.Solid(P.Primary.WithAlpha(0.2)))
	}
	l.FillRRect(paint.RoundRect(paint.XYWH(x-2, y-h/2, 4, h), 2), paint.Solid(P.Primary))
}

func (e *sliderElem) set(cx *ui.Ctx, x float32) {
	const pad = 10
	frac := min(max((x-pad)/(cx.Size().W-2*pad), 0), 1)
	v := e.n.lo + float64(frac)*(e.n.hi-e.n.lo)
	v = float64(int(v + 0.5))
	if v != *e.n.v {
		*e.n.v = v
		cx.Changed()
	}
}

func (e *sliderElem) Event(cx *ui.Ctx, ev ui.Event) bool {
	switch ev := ev.(type) {
	case ui.PointerEvent:
		switch {
		case ev.Kind == ui.PointerPress && ev.Button == ui.ButtonLeft:
			e.dragging = true
			e.set(cx, ev.Pos.X)
			return true
		case ev.Kind == ui.PointerMove && e.dragging:
			e.set(cx, ev.Pos.X)
			return true
		case ev.Kind == ui.PointerRelease || ev.Kind == ui.PointerCancel:
			e.dragging = false
			cx.Redraw()
			return true
		}
	case ui.KeyEvent:
		if !ev.Pressed {
			return false
		}
		d := 0.0
		switch ev.Key {
		case key.Left, key.Down:
			d = -1
		case key.Right, key.Up:
			d = 1
		default:
			return false
		}
		v := min(max(*e.n.v+d, e.n.lo), e.n.hi)
		*e.n.v = v
		cx.Changed()
		return true
	case ui.FocusEvent:
		cx.Redraw()
	}
	return false
}
