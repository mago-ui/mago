// Package kit is a small widget set for the todo example, built on the ui
// core alone: buttons, a text field, a checkbox, a switch, segmented
// buttons and a slider in the colors of the theme. The real components
// are the m3 package of step 7; this one shows that widgets outside ui
// are made the same way as the core's own.
package kit

import (
	"fmt"

	"github.com/mago-ui/mago/paint"
	"github.com/mago-ui/mago/text"
	"github.com/mago-ui/mago/theme"
	"github.com/mago-ui/mago/ui"
	"github.com/mago-ui/mago/ui/key"
)

// Palette is the color roles widgets use: the theme's.
type Palette = theme.ColorScheme

// PaletteOf returns the colors of the theme above cx.
func PaletteOf(cx *ui.Ctx) Palette { return theme.Of(cx).Colors }

// themed builds a widget with the palette at its place in the tree.
func themed(f func(p Palette) ui.Node) ui.Node {
	return ui.Builder(func(cx *ui.Ctx) ui.Node { return f(PaletteOf(cx)) })
}

var (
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

// Text shows body text.
func Text(s string) ui.Node { return ui.Text{Text: s} }

// Heading shows a title.
func Heading(s string) ui.Node {
	return ui.Describe(ui.Semantics{Role: ui.RoleHeading}, ui.Text{Text: s, Style: title})
}

// hidden leaves n out of the semantics: decoration, or text a control
// already says.
func hidden(n ui.Node) ui.Node { return ui.Describe(ui.Semantics{Hidden: true}, n) }

// stateLayer returns the M3 state layer opacity for an interaction.
func stateLayer(s ui.Interaction) float32 {
	l := theme.DefaultStateLayers
	switch {
	case s.Disabled:
		return 0
	case s.Pressed:
		return l.Pressed
	case s.Focused:
		return l.Focus
	case s.Hovered:
		return l.Hover
	}
	return 0
}

// over blends c over base with opacity a.
func over(base, c paint.Color, a float32) paint.Color { return theme.Over(base, c, a) }

func button(caption string, onClick func(), filled bool, o []Opt) ui.Node {
	v := apply(o)
	return themed(func(p Palette) ui.Node {
		return ui.Clickable{OnClick: onClick, Disabled: v.disabled, Content: func(s ui.Interaction) ui.Node {
			bg, fg := p.Primary, p.OnPrimary
			if !filled {
				bg, fg = 0, p.Primary
			}
			if s.Disabled {
				bg, fg = 0, p.OnSurface.WithAlpha(0.38)
				if filled {
					bg = p.OnSurface.WithAlpha(0.12)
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
	})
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
	return ui.Describe(ui.Semantics{Label: name}, themed(func(p Palette) ui.Node {
		return ui.Clickable{OnClick: onClick, Content: func(s ui.Interaction) ui.Node {
			var bg paint.Color
			if a := stateLayer(s); a > 0 {
				bg = p.OnSurfaceVariant.WithAlpha(a)
			}
			return ui.Box{Width: 40, Height: 40, Radius: 20, Color: bg, Align: ui.Center,
				Child: ui.Text{Text: symbol, Style: text.Style{Size: 18}, Color: p.OnSurfaceVariant}}
		}}
	}))
}

// TextField edits *v: an outlined field with a label above and an error
// message below.
func TextField(labelText string, v *string, o ...Opt) ui.Node {
	op := apply(o)
	return themed(func(p Palette) ui.Node { return textField(p, labelText, v, op) })
}

func textField(p Palette, labelText string, v *string, op opts) ui.Node {
	border, width := p.Outline, float32(1)
	if op.err != "" {
		border = p.Error
	}
	// The field is named by the label and described by the error, which
	// are hidden as texts of their own.
	field := ui.Box{Radius: 4, BorderWidth: width, BorderColor: border, Padding: ui.Symmetric(16, 10),
		Child: ui.TextInput{Value: v, Style: text.Style{Size: 16, LineHeight: 24},
			CaretColor: p.Primary, OnSubmit: op.submit}}
	kids := []ui.Node{
		hidden(ui.Text{Text: labelText, Style: small, Color: p.OnSurfaceVariant}),
		ui.Describe(ui.Semantics{Label: labelText, Description: op.err}, field),
	}
	if op.err != "" {
		kids = append(kids, hidden(ui.Text{Text: op.err, Style: small, Color: p.Error}))
	}
	col := ui.Column(kids...)
	col.Gap, col.Cross = 4, ui.Stretch
	return col
}

// toggleRow is a control with a caption, clickable as a whole: a
// checkbox or a switch, named by the caption.
func toggleRow(role ui.Role, on bool, caption string, onClick func(), control func(Palette, ui.Interaction) ui.Node) ui.Node {
	state := ui.Unchecked
	if on {
		state = ui.Checked
	}
	return ui.Describe(ui.Semantics{Role: role, Checked: state}, themed(func(p Palette) ui.Node {
		return ui.Clickable{OnClick: onClick, Content: func(s ui.Interaction) ui.Node {
			row := ui.Row(control(p, s), ui.Text{Text: caption})
			row.Gap, row.Cross = 12, ui.CrossCenter
			return ui.Box{MinHeight: 40, Align: ui.CenterStart, Child: row}
		}}
	}))
}

// Checkbox edits *v.
func Checkbox(caption string, v *bool) ui.Node {
	on := *v
	return toggleRow(ui.RoleCheckBox, on, caption, func() { *v = !*v }, func(p Palette, s ui.Interaction) ui.Node {
		box := ui.Box{Width: 18, Height: 18, Radius: 2, BorderWidth: 2, BorderColor: p.OnSurfaceVariant}
		if on {
			box = ui.Box{Width: 18, Height: 18, Radius: 2, Color: p.Primary, Align: ui.Center,
				Child: hidden(ui.Text{Text: "✓", Style: text.Style{Size: 14, Weight: text.Bold}, Color: p.OnPrimary})}
		}
		var halo paint.Color
		if a := stateLayer(s); a > 0 {
			halo = p.OnSurface.WithAlpha(a)
		}
		return ui.Box{Width: 40, Height: 40, Radius: 20, Color: halo, Align: ui.Center, Child: box}
	})
}

// Switch edits *v.
func Switch(caption string, v *bool) ui.Node {
	on := *v
	return toggleRow(ui.RoleSwitch, on, caption, func() { *v = !*v }, func(p Palette, s ui.Interaction) ui.Node {
		track, thumb, border := p.SurfaceContainerHigh, p.Outline, p.Outline
		size, align := float32(16), ui.CenterStart
		if on {
			track, thumb, border, size, align = p.Primary, p.OnPrimary, p.Primary, 24, ui.CenterEnd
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
	return themed(func(p Palette) ui.Node { return segmented(p, v, options) })
}

func segmented[T comparable](p Palette, v *T, options []Option[T]) ui.Node {
	var segs []ui.Node
	for _, o := range options {
		selected := o.Value == *v
		state := ui.Unchecked
		if selected {
			state = ui.Checked
		}
		sem := ui.Semantics{Role: ui.RoleRadioButton, Label: o.Label, Checked: state}
		segs = append(segs, ui.Expanded(ui.Describe(sem, ui.Clickable{OnClick: func() { *v = o.Value }, Content: func(s ui.Interaction) ui.Node {
			bg, fg := p.Surface, p.OnSurface
			if selected {
				bg, fg = p.SecondaryContainer, p.OnSecondaryContainer
			}
			if a := stateLayer(s); a > 0 {
				bg = over(bg, fg, a)
			}
			t := o.Label
			if selected {
				t = "✓ " + t
			}
			// Square segments: the clip of the outline rounds the ends. The
			// label keeps to one line, cut with "…" if the segment is narrow.
			return ui.Box{Height: 38, Color: bg, Align: ui.Center,
				Child: ui.Text{Text: t, Style: label, Color: fg, MaxLines: 1}}
		}})))
	}
	row := ui.Row(segs...)
	row.Gap = 1
	// The outline shows through the gaps between segments; the border
	// keeps the clip inside it, so the rounded ends keep their outline.
	return ui.Describe(ui.Semantics{Role: ui.RoleRadioGroup}, ui.Box{Radius: 20, Padding: ui.All(1), Clip: true,
		Color: p.Outline, BorderWidth: 1, BorderColor: p.Outline, Child: row})
}

// Slider edits *v in [lo, hi] in whole steps.
func Slider(labelText string, v *float64, lo, hi float64) ui.Node {
	row := ui.Row(
		hidden(ui.Text{Text: labelText}),
		ui.Expanded(slider{label: labelText, v: v, lo: lo, hi: hi, value: *v}),
		hidden(ui.Text{Text: fmt.Sprintf("%.0f", *v), Style: label}),
	)
	row.Gap, row.Cross = 16, ui.CrossCenter
	return row
}

// slider is a widget with its own element: it handles dragging itself.
type slider struct {
	label  string
	v      *float64
	lo, hi float64
	value  float64
}

func (s slider) NewElement() ui.Element { return &sliderElem{} }

type sliderElem struct {
	n        slider
	p        Palette
	dragging bool
}

func (e *sliderElem) Update(cx *ui.Ctx, n ui.Node) {
	e.n = n.(slider)
	e.p = PaletteOf(cx)
	cx.SetFocusable(true)
	cx.SetCursor(ui.CursorPointer)
}

func (e *sliderElem) Layout(_ *ui.Ctx, c ui.Constraints) ui.Size {
	return c.Constrain(ui.Size{W: 200, H: 44})
}

func (e *sliderElem) Paint(cx *ui.Ctx, l *paint.List) {
	p := &e.p
	sz := cx.Size()
	const pad = 10
	frac := float32((e.n.value - e.n.lo) / (e.n.hi - e.n.lo))
	x := pad + frac*(sz.W-2*pad)
	y := sz.H / 2
	l.FillRRect(paint.RoundRect(paint.Rect{X0: pad, Y0: y - 8, X1: x - 6, Y1: y + 8}, 8), paint.Solid(p.Primary))
	l.FillRRect(paint.RoundRect(paint.Rect{X0: x + 6, Y0: y - 8, X1: sz.W - pad, Y1: y + 8}, 8), paint.Solid(p.SecondaryContainer))
	h := float32(44)
	if cx.Focused() || e.dragging {
		l.FillRRect(paint.RoundRect(paint.XYWH(x-6, y-h/2, 12, h), 6), paint.Solid(p.Primary.WithAlpha(0.2)))
	}
	l.FillRRect(paint.RoundRect(paint.XYWH(x-2, y-h/2, 4, h), 2), paint.Solid(p.Primary))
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

// Semantics implements ui.Semanticer: a slider stepped by one.
func (e *sliderElem) Semantics(*ui.Ctx) ui.Semantics {
	n := e.n
	step := func(d float64) func() {
		return func() { *n.v = min(max(*n.v+d, n.lo), n.hi) }
	}
	return ui.Semantics{Role: ui.RoleSlider, Label: n.label, Value: fmt.Sprintf("%.0f", n.value),
		Range: ui.Range{Min: n.lo, Max: n.hi, Now: n.value}, OnIncrement: step(1), OnDecrement: step(-1)}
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
