package m3

import (
	"math"
	"strconv"
	"time"

	"github.com/mago-ui/mago/motion"
	"github.com/mago-ui/mago/paint"
	"github.com/mago-ui/mago/theme"
	"github.com/mago-ui/mago/ui"
)

// ProgressKind is the shape of a progress indicator.
type ProgressKind uint8

// Progress indicator kinds. The zero value is LinearProgress.
const (
	LinearProgress ProgressKind = iota
	CircularProgress
)

// Progress is the M3 progress indicator: how far an operation has come,
// Value from 0 to 1, or that it is under way when Indeterminate. The
// linear one takes the width given (240 dp in an unbounded row) and is
// 4 dp thick; the circular one is Size across (48 dp by default). As
// the M3 2021 tokens have them: the linear one's active part, primary,
// lies over a track of surface-container-highest, with square ends; the
// circular one is the primary arc alone, 4 dp thick. Changes of Value
// move smoothly. Label names it for screen readers, which hear the
// percentage.
type Progress struct {
	Kind          ProgressKind
	Value         float64
	Indeterminate bool
	Size          float32 // circular: the diameter, 48 by default
	Label         string
}

// NewElement implements ui.Node.
func (Progress) NewElement() ui.Element { return &progressElem{} }

type progressElem struct {
	n   Progress
	t   *theme.Theme
	rtl bool
	// The shown value moves from from to to since start.
	seen     bool
	from, to float64
	start    time.Duration
}

const (
	progressThick = 4
	progressMove  = 300 * time.Millisecond
)

func (e *progressElem) Update(cx *ui.Ctx, n ui.Node) {
	p := n.(Progress)
	v := min(max(p.Value, 0), 1)
	now := cx.Now()
	switch {
	case !e.seen || cx.Env().ReduceMotion:
		e.seen, e.from, e.to, e.start = true, v, v, now-progressMove
	case v != e.to:
		e.from, e.to, e.start = e.shown(now), v, now
	}
	e.n, e.t = p, theme.Of(cx)
	e.rtl = ui.LocaleOf(cx).RTL
	cx.Redraw()
}

// shown is the value drawn at now.
func (e *progressElem) shown(now time.Duration) float64 {
	f := motion.Tween{Start: e.start, Duration: progressMove, Curve: motion.StandardDecelerate}.At(now)
	return e.from + (e.to-e.from)*f
}

func (e *progressElem) Layout(_ *ui.Ctx, c ui.Constraints) ui.Size {
	if e.n.Kind == CircularProgress {
		s := e.n.Size
		if s <= 0 {
			s = 48
		}
		return c.Constrain(ui.Size{W: s, H: s})
	}
	w := c.Max.W
	if w >= ui.Inf {
		w = 240
	}
	return c.Constrain(ui.Size{W: w, H: progressThick})
}

// Semantics implements ui.Semanticer.
func (e *progressElem) Semantics(*ui.Ctx) ui.Semantics {
	s := ui.Semantics{Role: ui.RoleProgressBar, Label: e.n.Label}
	if !e.n.Indeterminate {
		s.Range = ui.Range{Min: 0, Max: 1, Now: e.to}
		s.Value = strconv.Itoa(int(math.Round(e.to*100))) + "%"
	}
	return s
}

func (e *progressElem) Paint(cx *ui.Ctx, l *paint.List) {
	now := cx.Now()
	if e.n.Indeterminate || now < e.start+progressMove {
		cx.RedrawAt(now + 16*time.Millisecond)
	}
	if e.n.Kind == CircularProgress {
		e.paintCircular(cx, l, now)
		return
	}
	e.paintLinear(cx, l, now)
}

// span is a part of a track, from a to b, in fractions of it.
type span struct{ a, b float32 }

// The indeterminate linear indicator of M3 2021 (as Jetpack Compose's
// Material 3 draws it): two lines cross the track every 1.8 s, each
// with its head and tail on their own curve and time, in milliseconds.
var (
	lineHead1 = lineMove{0, 750, motion.CubicBezier{X1: 0.2, Y1: 0, X2: 0.8, Y2: 1}}
	lineTail1 = lineMove{333, 850, motion.CubicBezier{X1: 0.4, Y1: 0, X2: 1, Y2: 1}}
	lineHead2 = lineMove{1000, 567, motion.CubicBezier{X1: 0, Y1: 0, X2: 0.65, Y2: 1}}
	lineTail2 = lineMove{1267, 533, motion.CubicBezier{X1: 0.1, Y1: 0, X2: 0.45, Y2: 1}}
)

const lineCycle = 1800 * time.Millisecond

type lineMove struct {
	delay, length float64 // ms
	curve         motion.Curve
}

// at returns how far the move has gone at ms into the cycle.
func (m lineMove) at(ms float64) float32 {
	return float32(m.curve.At(min(max((ms-m.delay)/m.length, 0), 1)))
}

func (e *progressElem) paintLinear(cx *ui.Ctx, l *paint.List, now time.Duration) {
	c := &e.t.Colors
	sz := cx.Size()
	w := sz.W
	x := func(f float32) float32 {
		if e.rtl {
			return w * (1 - f)
		}
		return w * f
	}
	bar := func(a, b float32, col paint.Color) {
		x0, x1 := x(a), x(b)
		if x0 > x1 {
			x0, x1 = x1, x0
		}
		if x1-x0 < 0.5 {
			return
		}
		l.FillRect(paint.Rect{X0: x0, Y0: 0, X1: x1, Y1: sz.H}, paint.Solid(col))
	}
	bar(0, 1, c.SurfaceContainerHighest)
	if !e.n.Indeterminate {
		bar(0, float32(e.shown(now)), c.Primary)
		return
	}
	ms := float64(now%lineCycle) / float64(time.Millisecond)
	for _, s := range []span{{lineTail1.at(ms), lineHead1.at(ms)}, {lineTail2.at(ms), lineHead2.at(ms)}} {
		if s.b > s.a {
			bar(s.a, s.b, c.Primary)
		}
	}
}

func (e *progressElem) paintCircular(cx *ui.Ctx, l *paint.List, now time.Duration) {
	c := &e.t.Colors
	sz := cx.Size()
	d := min(sz.W, sz.H)
	thick := float32(progressThick)
	if d < 32 {
		thick = max(d/8, 2)
	}
	// M3 draws a 40 dp indicator in a 48 dp box: r is the stroke's middle.
	r := d*5/12 - thick/2
	cxp, cyp := sz.W/2, sz.H/2
	stroke := paint.Stroke{Width: thick} // square ends: M3 2021's corner-none
	arc := func(start, sweep float32, col paint.Color) {
		if sweep == 0 { // negative sweeps run counterclockwise (RTL)
			return
		}
		var p paint.Path
		p.Arc(cxp, cyp, r, start, sweep)
		l.Stroke(&p, stroke, paint.Solid(col))
	}
	dir := float32(1)
	if e.rtl {
		dir = -1
	}
	const top = -math.Pi / 2
	if e.n.Indeterminate {
		// M3 2021, as Jetpack Compose's Material 3 draws it: the arc's
		// head runs 290° in the first half of each 1332 ms turn, its
		// tail in the second; the whole turns 286° a turn and jumps
		// 216° more after each, five turns a cycle.
		const turn = 1332 * time.Millisecond
		ms := float64(now%turn) / float64(time.Millisecond)
		k := float64(int64(now/turn) % 5)
		curve := motion.CubicBezier{X1: 0.4, Y1: 0, X2: 0.2, Y2: 1}
		head := 290 * curve.At(min(ms/666, 1))
		tail := 290 * curve.At(min(max((ms-666)/666, 0), 1))
		base := 286 * ms / 1332
		start := tail + math.Mod(k*216, 360) + base
		sweep := head - tail
		rad := func(deg float64) float32 { return float32(deg * math.Pi / 180) }
		arc(top+dir*rad(start), dir*rad(sweep), c.Primary)
		return
	}
	// Determinate: the arc alone, from the top, without a track.
	v := float32(e.shown(now))
	arc(top, dir*v*2*math.Pi, c.Primary)
}
