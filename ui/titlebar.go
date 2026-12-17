package ui

import (
	"cmp"
	"slices"

	"github.com/mago-ui/mago/internal/platform"
	"github.com/mago-ui/mago/paint"
)

// WindowControl is a control of a title bar drawn by the application
// that the system must know of.
type WindowControl = platform.WindowControl

// Window controls.
const (
	ControlNone = platform.ControlNone
	// ControlMaximize is the maximize (and restore) button: Windows 11
	// shows its snap layouts over it.
	ControlMaximize = platform.ControlMaximize
)

// ControlArea is where a window control is, in device pixels of the
// window.
type ControlArea struct {
	Control WindowControl
	Rect    paint.Rect
}

// TitleBarControl tells the system that Child is a control of the title
// bar the application draws (Env.Frame is set): the maximize button of
// m3.TitleBar is one. Child still gets the pointer as any element does.
type TitleBarControl struct {
	Control WindowControl
	Child   Node
}

// NewElement implements Node.
func (TitleBarControl) NewElement() Element { return &titleBarControlElem{} }

type titleBarControlElem struct{ PassThrough }

func (e *titleBarControlElem) Update(cx *Ctx, n Node) {
	b := n.(TitleBarControl)
	cx.SetWindowControl(b.Control)
	cx.SetChildren(b.Child)
}

// SetWindowControl marks the element as a control of the window's title
// bar; ControlNone unmarks it.
func (cx *Ctx) SetWindowControl(c WindowControl) {
	w := cx.w
	if c == ControlNone {
		delete(w.controls, cx)
		return
	}
	if w.controls == nil {
		w.controls = map[*Ctx]WindowControl{}
	}
	w.controls[cx] = c
}

// WindowControls returns where the window controls painted in the last
// frame are, top to bottom and left to right.
func (w *Window) WindowControls() []ControlArea {
	var areas []ControlArea
	for c, k := range w.controls {
		if c.mounted && c.painted == w.frame {
			areas = append(areas, ControlArea{Control: k, Rect: c.xf.TransformRect(paint.Rect{X1: c.size.W, Y1: c.size.H})})
		}
	}
	slices.SortFunc(areas, func(a, b ControlArea) int {
		return cmp.Or(cmp.Compare(a.Rect.Y0, b.Rect.Y0), cmp.Compare(a.Rect.X0, b.Rect.X0), cmp.Compare(a.Control, b.Control))
	})
	return areas
}
