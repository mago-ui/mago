// Package motion holds the motion tokens of Material 3: easing curves,
// durations and springs, and the math to run them. Widgets animate by
// asking for frames (ui.Ctx.RedrawAt, Ctx.Rebuild) and reading the
// progress of a curve or spring at the frame's time.
package motion

import (
	"math"
	"time"
)

// Curve maps the progress of an animation in time, 0 to 1, to the
// progress of its value.
type Curve interface {
	At(t float64) float64
}

// CubicBezier is a CSS-style easing curve through (0,0) and (1,1) with
// control points (X1,Y1) and (X2,Y2).
type CubicBezier struct{ X1, Y1, X2, Y2 float64 }

// At implements Curve.
func (c CubicBezier) At(t float64) float64 {
	switch {
	case t <= 0:
		return 0
	case t >= 1:
		return 1
	}
	// Solve x(s) = t for s by Newton's method, falling back to bisection.
	x := func(s float64) float64 { return bezier(s, c.X1, c.X2) }
	s := t
	for range 8 {
		e := x(s) - t
		if math.Abs(e) < 1e-7 {
			return bezier(s, c.Y1, c.Y2)
		}
		d := bezierSlope(s, c.X1, c.X2)
		if math.Abs(d) < 1e-6 {
			break
		}
		s -= e / d
	}
	lo, hi := 0.0, 1.0
	s = t
	for range 40 {
		if x(s) < t {
			lo = s
		} else {
			hi = s
		}
		s = (lo + hi) / 2
	}
	return bezier(s, c.Y1, c.Y2)
}

// bezier is a 1D cubic Bézier from 0 to 1 with control values p1 and p2.
func bezier(s, p1, p2 float64) float64 {
	u := 1 - s
	return 3*u*u*s*p1 + 3*u*s*s*p2 + s*s*s
}

func bezierSlope(s, p1, p2 float64) float64 {
	u := 1 - s
	return 3*u*u*p1 + 6*u*s*(p2-p1) + 3*s*s*(1-p2)
}

type linear struct{}

func (linear) At(t float64) float64 { return min(max(t, 0), 1) }

// Easing tokens of M3.
var (
	Linear Curve = linear{}
	// Emphasized is for most transitions: begins quickly, settles slowly.
	Emphasized           Curve = CubicBezier{0.2, 0, 0, 1}
	EmphasizedDecelerate Curve = CubicBezier{0.05, 0.7, 0.1, 1}
	EmphasizedAccelerate Curve = CubicBezier{0.3, 0, 0.8, 0.15}
	// Standard is for small utility transitions.
	Standard           Curve = CubicBezier{0.2, 0, 0, 1}
	StandardDecelerate Curve = CubicBezier{0, 0, 0, 1}
	StandardAccelerate Curve = CubicBezier{0.3, 0, 1, 1}
)

// Duration tokens of M3.
const (
	Short1      = 50 * time.Millisecond
	Short2      = 100 * time.Millisecond
	Short3      = 150 * time.Millisecond
	Short4      = 200 * time.Millisecond
	Medium1     = 250 * time.Millisecond
	Medium2     = 300 * time.Millisecond
	Medium3     = 350 * time.Millisecond
	Medium4     = 400 * time.Millisecond
	Long1       = 450 * time.Millisecond
	Long2       = 500 * time.Millisecond
	Long3       = 550 * time.Millisecond
	Long4       = 600 * time.Millisecond
	ExtraLong1  = 700 * time.Millisecond
	ExtraLong2  = 800 * time.Millisecond
	ExtraLong3  = 900 * time.Millisecond
	ExtraLong4  = 1000 * time.Millisecond
	frameBudget = 16 * time.Millisecond
)

// Tween is a run of a curve over a duration from a start time.
type Tween struct {
	Start    time.Duration
	Duration time.Duration
	Curve    Curve
}

// At returns the eased progress at time now, 0 to 1.
func (tw Tween) At(now time.Duration) float64 {
	if tw.Duration <= 0 || now >= tw.Start+tw.Duration {
		return 1
	}
	if now <= tw.Start {
		return 0
	}
	c := tw.Curve
	if c == nil {
		c = Emphasized
	}
	return c.At(float64(now-tw.Start) / float64(tw.Duration))
}

// Done reports whether the tween has finished at now.
func (tw Tween) Done(now time.Duration) bool { return now >= tw.Start+tw.Duration }

// Spring is a damped spring as M3 Expressive specifies them: a damping
// ratio (1 is critical, below 1 overshoots) and a stiffness, with unit
// mass.
type Spring struct{ Damping, Stiffness float64 }

// Spring tokens of M3 Expressive. Spatial springs move things (position,
// size, rotation); effects springs change color and opacity and do not
// overshoot.
var (
	SpatialFast    = Spring{0.9, 1400}
	SpatialDefault = Spring{0.9, 700}
	SpatialSlow    = Spring{0.9, 300}
	EffectsFast    = Spring{1, 3800}
	EffectsDefault = Spring{1, 1600}
	EffectsSlow    = Spring{1, 800}

	ExpressiveSpatialFast    = Spring{0.6, 800}
	ExpressiveSpatialDefault = Spring{0.8, 380}
	ExpressiveSpatialSlow    = Spring{0.8, 200}
)

// At returns the progress from 0 to 1 of a spring released at rest from
// 0 toward 1, after t. It may pass 1 if the spring is underdamped.
func (s Spring) At(t time.Duration) float64 {
	x := s.offset(t.Seconds())
	return 1 - x
}

// offset is the distance from the target, starting at 1 with no
// velocity.
func (s Spring) offset(t float64) float64 {
	if t <= 0 {
		return 1
	}
	w := math.Sqrt(s.Stiffness) // natural frequency, unit mass
	z := s.Damping
	switch {
	case z < 1:
		wd := w * math.Sqrt(1-z*z)
		return math.Exp(-z*w*t) * (math.Cos(wd*t) + z*w/wd*math.Sin(wd*t))
	case z == 1:
		return math.Exp(-w*t) * (1 + w*t)
	}
	r := w * math.Sqrt(z*z-1)
	r1, r2 := -z*w+r, -z*w-r
	// x(t) = a e^(r1 t) + b e^(r2 t), x(0)=1, x'(0)=0
	a := -r2 / (r1 - r2)
	b := r1 / (r1 - r2)
	return a*math.Exp(r1*t) + b*math.Exp(r2*t)
}

// Settled reports whether the spring is within a thousandth of its
// target and nearly still at t.
func (s Spring) Settled(t time.Duration) bool {
	const eps = 1e-3
	sec := t.Seconds()
	return math.Abs(s.offset(sec)) < eps && math.Abs(s.offset(sec+0.001)-s.offset(sec)) < eps/10
}

// Duration returns about how long the spring takes to settle.
func (s Spring) Duration() time.Duration {
	for t := time.Duration(0); t < 10*time.Second; t += frameBudget {
		if s.Settled(t) {
			return t
		}
	}
	return 10 * time.Second
}

// Lerp interpolates between a and b.
func Lerp(a, b, t float64) float64 { return a + (b-a)*t }
