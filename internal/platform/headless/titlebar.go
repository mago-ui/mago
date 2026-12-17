package headless

import (
	"image"
	"slices"

	"github.com/mago-ui/mago/internal/platform"
)

// titleBar is what the application asked of a window that draws its own
// title bar (Options.CustomTitleBar).
type titleBar struct {
	systemEdges   bool
	systemButtons image.Rectangle
	log           TitleBarLog
	controls      []platform.ControlArea
}

// TitleBarLog lists the requests of a title bar drawn by the
// application.
type TitleBarLog struct {
	Moves, Minimized int
	Resizes          []platform.Edges
	Menus            []image.Point
}

var (
	_ platform.TitleBar         = (*Window)(nil)
	_ platform.TitleBarControls = (*Window)(nil)
)

// StartMove implements platform.TitleBar.
func (w *Window) StartMove() {
	defer w.lock()()
	w.tb.log.Moves++
}

// StartResize implements platform.TitleBar.
func (w *Window) StartResize(e platform.Edges) {
	defer w.lock()()
	w.tb.log.Resizes = append(w.tb.log.Resizes, e)
}

// Minimize implements platform.TitleBar.
func (w *Window) Minimize() {
	defer w.lock()()
	w.tb.log.Minimized++
}

// ShowMenu implements platform.TitleBar.
func (w *Window) ShowMenu(x, y int) {
	defer w.lock()()
	w.tb.log.Menus = append(w.tb.log.Menus, image.Pt(x, y))
}

// SetControls implements platform.TitleBarControls.
func (w *Window) SetControls(c []platform.ControlArea) {
	defer w.lock()()
	w.tb.controls = slices.Clone(c)
}

// TitleBarLog returns what the title bar asked so far.
func (w *Window) TitleBarLog() TitleBarLog {
	defer w.lock()()
	l := w.tb.log
	l.Resizes, l.Menus = slices.Clone(l.Resizes), slices.Clone(l.Menus)
	return l
}

// Controls returns the areas of the title bar's controls the
// application gave last.
func (w *Window) Controls() []platform.ControlArea {
	defer w.lock()()
	return slices.Clone(w.tb.controls)
}

// SetSystemEdges plays a system that resizes a window with
// Options.CustomTitleBar from its edges itself, as Windows does.
func (w *Window) SetSystemEdges(on bool) {
	defer w.lock()()
	w.tb.systemEdges = on
	w.push(w.config())
}

// SetSystemButtons plays a system that draws the window's buttons at r
// over a title bar the application draws, as macOS does; an empty r
// takes them away.
func (w *Window) SetSystemButtons(r image.Rectangle) {
	defer w.lock()()
	if w.opts.CustomTitleBar {
		w.tb.systemButtons = r
	}
	w.push(w.config())
}
