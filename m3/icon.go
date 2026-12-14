package m3

import (
	"github.com/mago-ui/mago/m3/icons"
	"github.com/mago-ui/mago/paint"
	"github.com/mago-ui/mago/ui"
)

// Icon shows a Material Symbol. Size is 24 unless set; Color zero is the
// default text color, as in M3 content color. An icon is decoration for
// screen readers unless it has a Label.
type Icon struct {
	Icon   icons.Icon
	Size   float32
	Color  paint.Color
	Filled bool
	Label  string
}

// NewElement implements ui.Node.
func (Icon) NewElement() ui.Element { return &iconElem{} }

type iconElem struct {
	n     Icon
	color paint.Color
}

func (e *iconElem) Update(cx *ui.Ctx, n ui.Node) {
	ni := n.(Icon)
	if ni.Size != e.n.Size {
		cx.Relayout()
	}
	e.n = ni
	e.color = ni.Color
	if e.color == 0 {
		e.color = ui.DefaultTextOf(cx).Color
	}
}

func (e *iconElem) size() float32 {
	if e.n.Size > 0 {
		return e.n.Size
	}
	return 24
}

func (e *iconElem) Layout(_ *ui.Ctx, c ui.Constraints) ui.Size {
	s := e.size()
	return c.Constrain(ui.Size{W: s, H: s})
}

func (e *iconElem) Paint(cx *ui.Ctx, l *paint.List) {
	if e.n.Icon.IsZero() {
		return
	}
	sz := cx.Size()
	s := e.size()
	k := s / 24
	l.PushTransform(paint.Translate((sz.W-s)/2, (sz.H-s)/2).Mul(paint.Scale(k, k)))
	l.Fill(e.n.Icon.Path(e.n.Filled), paint.NonZero, paint.Solid(e.color))
	l.Pop()
}

// Semantics implements ui.Semanticer.
func (e *iconElem) Semantics(*ui.Ctx) ui.Semantics {
	if e.n.Label == "" {
		return ui.Semantics{Hidden: true}
	}
	return ui.Semantics{Role: ui.RoleImage, Label: e.n.Label}
}
