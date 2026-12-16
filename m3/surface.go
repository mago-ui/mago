package m3

import (
	"math"
	"time"

	"github.com/mago-ui/mago/motion"
	"github.com/mago-ui/mago/paint"
	"github.com/mago-ui/mago/theme"
	"github.com/mago-ui/mago/ui"
)

// surface is the container of an interactive component: the shape with
// its fill, outline and elevation shadow, and over it the M3 state layer,
// the ripple of a press and the focus ring. The child sets its size.
type surface struct {
	radius  float32
	corners paint.Radii // per corner, in place of radius when set
	color   paint.Color // container; zero for none
	outline paint.Color // zero for none
	width   float32     // outline width
	level   int         // elevation level 0..5
	content paint.Color // the state layer and ripple color
	// steady keeps the elevation while hovered (the search bar);
	// disabledShadow keeps the shadow when disabled (the elevated card).
	steady, disabledShadow bool
	// pressLayer, if set, colors the pressed layer and the ripple
	// instead of content: M3 gives some controls another color there.
	pressLayer paint.Color
	state      ui.Interaction
	opacity    theme.StateLayers
	shadow     paint.Color
	focus      paint.Color // the focus ring
	disabled   bool
	child      ui.Node
}

func (surface) NewElement() ui.Element { return &surfaceElem{} }

type surfaceElem struct {
	ui.PassThrough
	n surface
	// The ripple: where and when the last press began, and when it was
	// released (zero while held).
	presses            int
	rippleAt           paint.Point
	rippleStart, letGo time.Duration
	rippling           bool
}

func (e *surfaceElem) Update(cx *ui.Ctx, n ui.Node) {
	ns := n.(surface)
	now := cx.Now()
	if ns.state.Presses != e.presses {
		e.presses = ns.state.Presses
		if ns.state.Pressed {
			e.rippleAt, e.rippleStart, e.letGo, e.rippling = ns.state.PressPos, now, 0, true
		}
	}
	if e.rippling && !ns.state.Pressed && e.letGo == 0 {
		// Let go no sooner than the ripple has spread.
		e.letGo = max(now, e.rippleStart+rippleSpread)
	}
	e.n = ns
	cx.SetChildren(ns.child)
}

const (
	rippleSpread = 225 * time.Millisecond
	rippleFade   = 150 * time.Millisecond
)

func (e *surfaceElem) Paint(cx *ui.Ctx, l *paint.List) {
	n := &e.n
	sz := cx.Size()
	rr := paint.RoundRect(paint.XYWH(0, 0, sz.W, sz.H), min(n.radius, min(sz.W, sz.H)/2))
	if n.corners != (paint.Radii{}) {
		rr.Radii = n.corners
	}
	level := n.level
	if n.state.Hovered && !n.disabled && level >= 0 && !n.steady {
		level++ // M3 raises hovered containers one level
	}
	if n.color != 0 && n.color.A() > 0 && (!n.disabled || n.disabledShadow) {
		elevation(l, rr, level, n.shadow)
	}
	if n.color != 0 {
		l.FillRRect(rr, paint.Solid(n.color))
	}
	if n.outline != 0 {
		h := n.width / 2
		l.StrokeRRect(paint.RRect{Rect: rr.Rect.Inset(h), Radii: grow(rr.Radii, -h)}, paint.Stroke{Width: n.width}, paint.Solid(n.outline))
	}
	// The state layer.
	if !n.disabled {
		var a float32
		switch {
		case n.state.Pressed && e.rippling:
			// The ripple is the pressed layer.
		case n.state.Pressed:
			a = n.opacity.Pressed
		case n.state.Focused:
			a = n.opacity.Focus
		case n.state.Hovered:
			a = n.opacity.Hover
		}
		if a > 0 {
			col := n.content
			if n.state.Pressed && n.pressLayer != 0 {
				col = n.pressLayer
			}
			l.FillRRect(rr, paint.Solid(col.WithAlpha(a)))
		}
		e.paintRipple(cx, l, rr)
	}
	cx.PaintChildren(l)
	if n.state.FocusVisible && n.focus != 0 {
		// The M3 focus indicator: 3 dp, 2 dp outside the container.
		const width, offset = 3, 2
		o := float32(offset + width/2.0)
		ring := paint.RRect{Rect: rr.Rect.Inset(-o), Radii: grow(rr.Radii, o)}
		l.StrokeRRect(ring, paint.Stroke{Width: width}, paint.Solid(n.focus))
	}
}

// paintRipple draws the ripple: a circle that spreads from the press
// over the container while held, then fades.
func (e *surfaceElem) paintRipple(cx *ui.Ctx, l *paint.List, rr paint.RRect) {
	if !e.rippling {
		return
	}
	now := cx.Now()
	if cx.Env().ReduceMotion {
		e.rippling = false
		return
	}
	spread := motion.Tween{Start: e.rippleStart, Duration: rippleSpread, Curve: motion.StandardDecelerate}.At(now)
	alpha := float64(e.n.opacity.Pressed)
	if e.letGo != 0 && now >= e.letGo {
		f := float64(now-e.letGo) / float64(rippleFade)
		if f >= 1 {
			e.rippling = false
			return
		}
		alpha *= 1 - f
	}
	// The radius reaches the farthest corner.
	p := e.rippleAt
	w, h := float64(rr.Rect.W()), float64(rr.Rect.H())
	far := math.Max(math.Hypot(float64(p.X), float64(p.Y)), math.Hypot(w-float64(p.X), float64(p.Y)))
	far = math.Max(far, math.Max(math.Hypot(float64(p.X), h-float64(p.Y)), math.Hypot(w-float64(p.X), h-float64(p.Y))))
	r := float32(far * (0.2 + 0.8*spread))
	l.PushClipRRect(rr)
	var c paint.Path
	c.Circle(p.X, p.Y, r)
	col := e.n.content
	if e.n.pressLayer != 0 {
		col = e.n.pressLayer
	}
	l.Fill(&c, paint.NonZero, paint.Solid(col.WithAlpha(float32(alpha))))
	l.Pop()
	cx.RedrawAt(now + 16*time.Millisecond)
}

// elevation draws the M3 shadow of a level under rr: a key and an
// ambient shadow, as the M3 web tokens give them.
func elevation(l *paint.List, rr paint.RRect, level int, c paint.Color) {
	if level <= 0 {
		return
	}
	level = min(level, 5)
	if c == 0 {
		c = paint.Hex(0)
	}
	// y offset, blur and spread of the key and ambient shadows.
	key := [...][3]float32{{1, 2, 0}, {1, 2, 0}, {1, 3, 0}, {2, 3, 0}, {4, 4, 0}}[level-1]
	amb := [...][3]float32{{1, 3, 1}, {2, 6, 2}, {4, 8, 3}, {6, 10, 4}, {8, 12, 6}}[level-1]
	for _, s := range []struct {
		v [3]float32
		a float32
	}{{amb, 0.15}, {key, 0.3}} {
		r := rr
		r.Rect = r.Rect.Offset(0, s.v[0]).Inset(-s.v[2])
		g := s.v[2]
		r.Radii = paint.Radii{TL: r.Radii.TL + g, TR: r.Radii.TR + g, BR: r.Radii.BR + g, BL: r.Radii.BL + g}
		l.Shadow(r, s.v[1], c.WithAlpha(s.a))
	}
}

// grow adds d to every radius, keeping them at zero or above.
func grow(r paint.Radii, d float32) paint.Radii {
	return paint.Radii{TL: max(r.TL+d, 0), TR: max(r.TR+d, 0), BR: max(r.BR+d, 0), BL: max(r.BL+d, 0)}
}
