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
// 4 dp thick; the circular one is Size across (48 dp by default). The
// active part is drawn in the primary color, the rest of the track in
// the secondary container color with a gap between; a linear one shows
// a stop dot at the end. Changes of Value move smoothly. Label names it
// for screen readers, which hear the percentage.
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
	progressGap   = 4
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

// ease runs the emphasized curve over the part of t from delay to
// delay+length.
func ease(t, delay, length float64) float32 {
	return float32(motion.Emphasized.At(min(max((t-delay)/length, 0), 1)))
}

func (e *progressElem) paintLinear(cx *ui.Ctx, l *paint.List, now time.Duration) {
	c := &e.t.Colors
	sz := cx.Size()
	w := sz.W
	var active []span
	determinate := !e.n.Indeterminate
	if determinate {
		if v := float32(e.shown(now)); v > 0 {
			active = []span{{0, v}}
		}
	} else {
		// Two bars cross the track every 1.8 s.
		const cycle = 1800 * time.Millisecond
		t := float64(now%cycle) / float64(cycle)
		active = []span{
			{ease(t, 0.2, 0.5), ease(t, 0, 0.5)},
			{ease(t, 0.75, 0.25), ease(t, 0.5, 0.45)},
		}
	}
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
		l.FillRRect(paint.RoundRect(paint.Rect{X0: x0, Y0: 0, X1: x1, Y1: sz.H}, sz.H/2), paint.Solid(col))
	}
	// The track fills what the active spans leave, a gap away from them.
	g := progressGap / max(w, 1)
	at := float32(0)
	for _, s := range active {
		if s.b <= s.a {
			continue
		}
		if s.a > 0 {
			bar(at, s.a-g, c.SecondaryContainer)
		}
		bar(s.a, s.b, c.Primary)
		at = s.b + g
	}
	bar(at, 1, c.SecondaryContainer)
	if determinate && at < 1 {
		var dot paint.Path
		dot.Circle(e.stopX(w), sz.H/2, progressThick/2)
		l.Fill(&dot, paint.NonZero, paint.Solid(c.Primary))
	}
}

// stopX is where the stop dot's center is.
func (e *progressElem) stopX(w float32) float32 {
	if e.rtl {
		return progressThick / 2
	}
	return w - progressThick/2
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
	stroke := paint.Stroke{Width: thick, Cap: paint.RoundCap}
	arc := func(start, sweep float32, col paint.Color) {
		if sweep <= 0 {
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
		// The arc grows and shrinks every 1.33 s, each time a quarter turn
		// further on, while the whole turns once in 2 s.
		const cycle = 1333 * time.Millisecond
		k := float64(now / cycle)
		f := float64(now%cycle) / float64(cycle)
		head := ease(f, 0, 0.5) * 250
		tail := ease(f, 0.5, 0.5) * 250
		rot := float32(float64(now%(2*time.Second))/float64(2*time.Second)) * 360
		start := float32(math.Mod(k*250, 360)) + tail + rot
		sweep := 10 + head - tail
		arc(top+dir*start*math.Pi/180, dir*sweep*math.Pi/180, c.Primary)
		return
	}
	v := float32(e.shown(now))
	full := float32(2 * math.Pi)
	gap := (progressGap + thick) / r // the track stays this far from the active arc
	switch {
	case v <= 0:
		arc(top, full, c.SecondaryContainer)
	case v >= 1:
		arc(top, full, c.Primary)
	default:
		sweep := v * full
		arc(top, dir*sweep, c.Primary)
		if rest := full - sweep - 2*gap; rest > 0 {
			arc(top+dir*(sweep+gap), dir*rest, c.SecondaryContainer)
		}
	}
}
