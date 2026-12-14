package m3

import (
	"math"
	"strconv"

	"github.com/mago-ui/mago/paint"
	"github.com/mago-ui/mago/text"
	"github.com/mago-ui/mago/theme"
	"github.com/mago-ui/mago/ui"
	"github.com/mago-ui/mago/ui/key"
)

// Slider is the M3 slider: a value from Min to Max picked along a
// track. With Step above zero it is discrete: the value snaps to steps
// from Min, the track shows tick marks, and a bubble above the handle
// shows the value while it is dragged or has keyboard focus.
//
// The slider shows Value; OnChange runs as the user drags or presses
// keys, and OnChangeEnd once when a drag ends. The arrow keys move one
// step (1% of the range when continuous), Page Up and Page Down ten,
// Home and End to the ends. Label names it for screen readers; Format
// writes a value for the bubble and screen readers (%g by default).
type Slider struct {
	Value, Min, Max float64
	Step            float64
	OnChange        func(float64)
	OnChangeEnd     func(float64)
	Label           string
	Format          func(float64) string
	Disabled        bool
}

// NewElement implements ui.Node.
func (Slider) NewElement() ui.Element { return &sliderElem{} }

type sliderElem struct {
	n        Slider
	t        *theme.Theme
	dragging bool
	rtl      bool
}

const (
	sliderHeight = 44
	sliderHandle = 20
	sliderTrack  = 4
	// The track ends this far in, so the handle stays inside at the
	// ends.
	sliderInset = sliderHandle / 2
)

func (e *sliderElem) Update(cx *ui.Ctx, n ui.Node) {
	e.n = n.(Slider)
	e.t = theme.Of(cx)
	e.rtl = ui.LocaleOf(cx).RTL
	if e.n.Disabled {
		e.dragging = false
	}
	cx.SetFocusable(!e.n.Disabled)
	if e.n.Disabled {
		cx.SetCursor(ui.CursorDefault)
	} else {
		cx.SetCursor(ui.CursorPointer)
	}
	cx.Redraw()
}

func (e *sliderElem) Layout(_ *ui.Ctx, c ui.Constraints) ui.Size {
	w := c.Max.W
	if w >= ui.Inf {
		w = 240
	}
	return c.Constrain(ui.Size{W: w, H: sliderHeight})
}

// bounds returns the range, 0..1 when Max is not above Min.
func (e *sliderElem) bounds() (float64, float64) {
	if e.n.Max > e.n.Min {
		return e.n.Min, e.n.Max
	}
	return 0, 1
}

// fraction is where v lies along the range, 0 to 1.
func (e *sliderElem) fraction(v float64) float32 {
	lo, hi := e.bounds()
	return float32(min(max((v-lo)/(hi-lo), 0), 1))
}

// snap clamps v to the range and rounds it to a step.
func (e *sliderElem) snap(v float64) float64 {
	lo, hi := e.bounds()
	if s := e.n.Step; s > 0 {
		v = lo + math.Round((v-lo)/s)*s
		if v > hi {
			v -= s
		}
	}
	return min(max(v, lo), hi)
}

// stepSize is how far an arrow key moves.
func (e *sliderElem) stepSize() float64 {
	if e.n.Step > 0 {
		return e.n.Step
	}
	lo, hi := e.bounds()
	return (hi - lo) / 100
}

func (e *sliderElem) set(cx *ui.Ctx, v float64) {
	v = e.snap(v)
	if v != e.n.Value && e.n.OnChange != nil {
		e.n.OnChange(v)
		e.n.Value = v
		cx.Changed()
	}
}

// x returns where fraction f lies across the slider, in its coordinates.
func (e *sliderElem) x(cx *ui.Ctx, f float32) float32 {
	w := cx.Size().W - 2*sliderInset
	if e.rtl {
		f = 1 - f
	}
	return sliderInset + f*w
}

// valueAt is the value under x.
func (e *sliderElem) valueAt(cx *ui.Ctx, x float32) float64 {
	w := cx.Size().W - 2*sliderInset
	f := float64(min(max((x-sliderInset)/max(w, 1), 0), 1))
	if e.rtl {
		f = 1 - f
	}
	lo, hi := e.bounds()
	return lo + f*(hi-lo)
}

func (e *sliderElem) format(v float64) string {
	if e.n.Format != nil {
		return e.n.Format(v)
	}
	return strconv.FormatFloat(v, 'g', 6, 64)
}

func (e *sliderElem) Event(cx *ui.Ctx, ev ui.Event) bool {
	if e.n.Disabled {
		return false
	}
	switch ev := ev.(type) {
	case ui.PointerEvent:
		switch ev.Kind {
		case ui.PointerEnter, ui.PointerLeave:
			cx.Redraw()
			return false
		case ui.PointerPress:
			if ev.Button != ui.ButtonLeft {
				return false
			}
			cx.Focus()
			e.dragging = true
			e.set(cx, e.valueAt(cx, ev.Pos.X))
			cx.Redraw()
			return true
		case ui.PointerMove:
			if e.dragging && ev.Buttons&ui.ButtonLeft != 0 {
				e.set(cx, e.valueAt(cx, ev.Pos.X))
				return true
			}
		case ui.PointerRelease, ui.PointerCancel:
			if e.dragging {
				e.dragging = false
				if e.n.OnChangeEnd != nil {
					e.n.OnChangeEnd(e.n.Value)
				}
				cx.Changed()
				return true
			}
		}
	case ui.FocusEvent:
		cx.Redraw()
	case ui.KeyEvent:
		if !ev.Pressed || !ev.Has(0) {
			return false
		}
		lo, hi := e.bounds()
		v, s := e.n.Value, e.stepSize()
		switch ev.Key {
		case key.Right, key.Left:
			if (ev.Key == key.Left) != e.rtl {
				s = -s
			}
			v += s
		case key.Up:
			v += s
		case key.Down:
			v -= s
		case key.PageUp:
			v += 10 * s
		case key.PageDown:
			v -= 10 * s
		case key.Home:
			v = lo
		case key.End:
			v = hi
		default:
			return false
		}
		e.set(cx, v)
		return true
	}
	return false
}

// Semantics implements ui.Semanticer: a slider that screen readers can
// step.
func (e *sliderElem) Semantics(cx *ui.Ctx) ui.Semantics {
	lo, hi := e.bounds()
	return ui.Semantics{Role: ui.RoleSlider, Label: e.n.Label, Value: e.format(e.n.Value),
		Range: ui.Range{Min: lo, Max: hi, Now: e.n.Value}, Disabled: e.n.Disabled,
		OnIncrement: func() { e.set(cx, e.n.Value+e.stepSize()) },
		OnDecrement: func() { e.set(cx, e.n.Value-e.stepSize()) }}
}

func (e *sliderElem) Paint(cx *ui.Ctx, l *paint.List) {
	t := e.t
	c := &t.Colors
	sz := cx.Size()
	cy := sz.H / 2
	f := e.fraction(e.n.Value)
	x0, x1, hx := e.x(cx, 0), e.x(cx, 1), e.x(cx, f)
	active, inactive, handle := c.Primary, c.SurfaceContainerHighest, c.Primary
	tickOn, tickOff := c.OnPrimary.WithAlpha(0.38), c.OnSurfaceVariant.WithAlpha(0.38)
	if e.n.Disabled {
		active, handle = c.OnSurface.WithAlpha(t.State.DisabledContent), c.OnSurface.WithAlpha(t.State.DisabledContent)
		inactive = c.OnSurface.WithAlpha(t.State.DisabledContainer)
		tickOn, tickOff = c.Surface.WithAlpha(0.38), c.OnSurface.WithAlpha(0.38)
	}
	track := func(a, b float32, col paint.Color) {
		if a > b {
			a, b = b, a
		}
		l.FillRRect(paint.RoundRect(paint.Rect{X0: a - sliderTrack/2, Y0: cy - sliderTrack/2, X1: b + sliderTrack/2, Y1: cy + sliderTrack/2}, sliderTrack/2), paint.Solid(col))
	}
	track(x0, x1, inactive)
	track(x0, hx, active)
	// Tick marks, when there is room for them.
	if s := e.n.Step; s > 0 {
		lo, hi := e.bounds()
		if n := int(math.Round((hi - lo) / s)); n > 0 && float32(n)*8 <= x1-x0 && n <= 1000 {
			var on, off paint.Path
			for i := 0; i <= n; i++ {
				tf := e.fraction(lo + float64(i)*s)
				p := &off
				if tf <= f {
					p = &on
				}
				p.Circle(e.x(cx, tf), cy, 1)
			}
			l.Fill(&on, paint.NonZero, paint.Solid(tickOn))
			l.Fill(&off, paint.NonZero, paint.Solid(tickOff))
		}
	}
	// The state layer around the handle.
	focused, hovered := cx.Focused(), cx.Hovered()
	if !e.n.Disabled {
		var a float32
		switch {
		case e.dragging:
			a = t.State.Dragged
		case focused:
			a = t.State.Focus
		case hovered:
			a = t.State.Hover
		}
		if a > 0 {
			var sl paint.Path
			sl.Circle(hx, cy, 20)
			l.Fill(&sl, paint.NonZero, paint.Solid(c.Primary.WithAlpha(a)))
		}
	}
	hr := paint.RoundRect(paint.XYWH(hx-sliderHandle/2, cy-sliderHandle/2, sliderHandle, sliderHandle), sliderHandle/2)
	if !e.n.Disabled {
		elevation(l, hr, 1, c.Shadow)
	}
	l.FillRRect(hr, paint.Solid(handle))
	if cx.FocusVisible() {
		const o = 2 + 1.5
		l.StrokeRRect(paint.RoundRect(hr.Rect.Inset(-o), sliderHandle/2+o), paint.Stroke{Width: 3}, paint.Solid(c.Secondary))
	}
	// The value bubble of a discrete slider.
	if e.n.Step > 0 && !e.n.Disabled && (e.dragging || cx.FocusVisible()) {
		lay := cx.Env().Fonts.Layout(e.format(e.n.Value), text.Params{Style: t.Type.LabelMedium})
		tw, th := lay.Size()
		w := max(28, tw+16)
		b := paint.RoundRect(paint.XYWH(hx-w/2, cy-sliderHandle/2-6-28, w, 28), 14)
		l.FillRRect(b, paint.Solid(c.Primary))
		lay.Draw(l, paint.Pt(hx-tw/2, b.Rect.Y0+(28-th)/2), paint.Solid(c.OnPrimary))
	}
}
