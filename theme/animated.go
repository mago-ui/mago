package theme

import (
	"sync"

	"github.com/mago-ui/mago/motion"
	"github.com/mago-ui/mago/paint"
	"github.com/mago-ui/mago/ui"
)

// Animated provides t like Provide; when t changes, the colors move from
// the old theme to the new one over Motion.ThemeChange. With
// Env.ReduceMotion the change is immediate.
func Animated(t *Theme, child ui.Node) ui.Node { return animated{t, child} }

type animated struct {
	t     *Theme
	child ui.Node
}

func (animated) NewElement() ui.Element { return &animatedElem{} }

type animatedElem struct {
	from, to, shown *Theme
	tween           motion.Tween
	running         bool
	child           ui.Node
}

func (e *animatedElem) Update(cx *ui.Ctx, n ui.Node) {
	a := n.(animated)
	e.child = a.child
	switch {
	case e.to == nil:
		e.to, e.shown = a.t, a.t
	case *a.t != *e.to:
		e.from, e.to = e.shown, a.t
		e.tween = motion.Tween{Start: cx.Now(), Duration: a.t.Motion.ThemeChange, Curve: motion.Emphasized}
		e.running = !cx.Env().ReduceMotion && e.tween.Duration > 0
	default:
		e.to = a.t
	}
	if e.running && !e.tween.Done(cx.Now()) {
		e.shown = Lerp(e.from, e.to, float32(e.tween.At(cx.Now())))
	} else {
		e.running, e.shown = false, e.to
	}
	cx.SetChildren(Provide(e.shown, e.child))
}

func (e *animatedElem) Layout(cx *ui.Ctx, c ui.Constraints) ui.Size {
	if cx.Len() == 0 {
		return c.Min
	}
	k := cx.Child(0)
	s := k.Layout(c)
	k.Place(paint.Point{})
	return s
}

func (e *animatedElem) Paint(cx *ui.Ctx, l *paint.List) {
	cx.PaintChildren(l)
	if e.running {
		cx.Rebuild() // the next step of the transition, at the next frame
	}
}

// themes caches New: a scheme takes a while to make, and applications
// make their theme on every build.
var themes struct {
	sync.Mutex
	m map[Options]*Theme
}

func cached(o Options, build func() *Theme) *Theme {
	themes.Lock()
	defer themes.Unlock()
	if t, ok := themes.m[o]; ok {
		return t
	}
	if themes.m == nil || len(themes.m) >= 16 {
		themes.m = map[Options]*Theme{}
	}
	t := build()
	themes.m[o] = t
	return t
}
