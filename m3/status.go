package m3

import (
	"math"
	"time"

	"github.com/mago-ui/mago/paint"
	"github.com/mago-ui/mago/theme"
	"github.com/mago-ui/mago/ui"
)

// Status is the state a StatusIndicator shows.
type Status uint8

// Statuses. Each has its own shape, so they tell apart without color.
const (
	// StatusOK: a filled circle (connected, running, valid).
	StatusOK Status = iota
	// StatusOff: a ring (offline, stopped, not checked).
	StatusOff
	// StatusBusy: an arc that turns (connecting, working); still when
	// motion is reduced.
	StatusBusy
	// StatusWarning: a triangle.
	StatusWarning
	// StatusError: a diamond.
	StatusError
)

// StatusIndicator is a small shape for the state of a thing in a row or
// a tree: a connection, a service, a check. The shape carries the state,
// as WCAG asks of meaning that is not color alone; the color follows it:
// green and amber harmonized with the theme for OK and warning, Error
// for errors, Outline for off, Primary for busy. Color overrides it.
// Size is the box, 12 by default. Label is what screen readers hear ("В
// сети"); without one the indicator is decoration and the row's text
// must say the state.
//
// Extension: M3 has no status indicator: shapes in M3 roles (primary,
// error, outline) so that the state shows by shape and not only by
// color.
type StatusIndicator struct {
	Status Status
	Label  string
	Size   float32
	Color  paint.Color
}

// NewElement implements ui.Node.
func (StatusIndicator) NewElement() ui.Element { return &statusElem{} }

type statusElem struct {
	n     StatusIndicator
	color paint.Color
	still bool
}

// Seeds of the status colors that M3 has no role for.
const (
	statusGreen = paint.Color(0xff2e7d32)
	statusAmber = paint.Color(0xffe8a200)
)

// StatusColor returns the color of a status in theme t.
func StatusColor(t *theme.Theme, s Status) paint.Color {
	c := &t.Colors
	switch s {
	case StatusOK:
		return theme.Custom(t, statusGreen).Color
	case StatusWarning:
		return theme.Custom(t, statusAmber).Color
	case StatusError:
		return c.Error
	case StatusBusy:
		return c.Primary
	}
	return c.Outline
}

func (e *statusElem) Update(cx *ui.Ctx, n ui.Node) {
	e.n = n.(StatusIndicator)
	e.color = e.n.Color
	if e.color == 0 {
		e.color = StatusColor(theme.Of(cx), e.n.Status)
	}
	e.still = cx.Env().ReduceMotion
	cx.Redraw()
}

func (e *statusElem) size() float32 {
	if e.n.Size > 0 {
		return e.n.Size
	}
	return 12
}

func (e *statusElem) Layout(_ *ui.Ctx, c ui.Constraints) ui.Size {
	s := e.size()
	return c.Constrain(ui.Size{W: s, H: s})
}

// Semantics implements ui.Semanticer.
func (e *statusElem) Semantics(*ui.Ctx) ui.Semantics {
	if e.n.Label == "" {
		return ui.Semantics{Hidden: true}
	}
	return ui.Semantics{Role: ui.RoleImage, Label: e.n.Label}
}

func (e *statusElem) Paint(cx *ui.Ctx, l *paint.List) {
	sz := cx.Size()
	s := e.size()
	x, y := (sz.W-s)/2, (sz.H-s)/2
	mx, my := x+s/2, y+s/2
	fill := paint.Solid(e.color)
	var p paint.Path
	switch e.n.Status {
	case StatusOK:
		p.Circle(mx, my, s*5/12)
		l.Fill(&p, paint.NonZero, fill)
	case StatusOff:
		w := max(s/8, 1.5)
		p.Circle(mx, my, s*5/12-w/2)
		l.Stroke(&p, paint.Stroke{Width: w}, fill)
	case StatusBusy:
		w := max(s/8, 1.5)
		start := float32(-math.Pi / 2)
		if !e.still {
			now := cx.Now()
			start += float32(math.Mod(now.Seconds(), 1)) * 2 * math.Pi // a turn a second
			cx.RedrawAt(now + 16*time.Millisecond)
		}
		p.Arc(mx, my, s*5/12-w/2, start, 1.5*math.Pi)
		l.Stroke(&p, paint.Stroke{Width: w, Cap: paint.RoundCap}, fill)
	case StatusWarning:
		// An equilateral triangle on its base, as tall as it fits.
		h := s * 0.84
		half := h / float32(math.Sqrt(3))
		top := my - h/2
		p.MoveTo(mx, top).LineTo(mx+half, top+h).LineTo(mx-half, top+h).Close()
		l.Fill(&p, paint.NonZero, fill)
	case StatusError:
		r := s * 0.47
		p.MoveTo(mx, my-r).LineTo(mx+r, my).LineTo(mx, my+r).LineTo(mx-r, my).Close()
		l.Fill(&p, paint.NonZero, fill)
	}
}
