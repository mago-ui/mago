package m3

import (
	"github.com/mago-ui/mago/m3/icons"
	"github.com/mago-ui/mago/paint"
	"github.com/mago-ui/mago/theme"
	"github.com/mago-ui/mago/ui"
)

// WindowClass is an M3 window size class: the width range a layout is
// designed for.
type WindowClass uint8

// Window size classes, by width: compact below 600 dp (a phone, a narrow
// window), medium below 840, expanded below 1200, large below 1600, and
// extra large above.
const (
	Compact WindowClass = iota
	Medium
	Expanded
	Large
	ExtraLarge
)

// ClassOf returns the size class of a width.
func ClassOf(width float32) WindowClass {
	switch {
	case width < 600:
		return Compact
	case width < 840:
		return Medium
	case width < 1200:
		return Expanded
	case width < 1600:
		return Large
	}
	return ExtraLarge
}

// WindowClassOf returns the size class of the window cx is in. Windows
// build again when resized, so a Builder that reads it follows the
// width.
func WindowClassOf(cx *ui.Ctx) WindowClass { return ClassOf(cx.WindowSize().W) }

// TitleBar is the bar at the top of a window or of a pane, 64 dp tall as
// M3's top app bars are:
// Start items, then Center (or Title, centered), then End items. When the
// application draws the window's title bar (ui.Env.Frame is set), a drag
// on the bar's empty space moves the window, a double click maximizes it
// and a right click opens the system's window menu, and WindowButtons
// adds minimize, maximize and close at the end. In
// a split layout every pane has a bar; the one at the window's right
// corner shows the buttons.
//
// Extension: M3 has no window title bar: it is built from M3 type, icon
// buttons and the surface roles.
type TitleBar struct {
	Title         string
	Start, End    []ui.Node
	Center        ui.Node
	WindowButtons bool
	// Color fills the bar; zero leaves the pane's color.
	Color paint.Color
}

// NewElement implements ui.Node.
func (TitleBar) NewElement() ui.Element { return &titleBarElem{} }

type titleBarElem struct {
	ui.PassThrough
	frame    ui.WindowFrame
	max      bool
	pressed  bool
	pressPos paint.Point
	// The room left for the system's window buttons on the left and on
	// the right, where the bar runs under them (macOS).
	free [2]float32
}

func (e *titleBarElem) Update(cx *ui.Ctx, n ui.Node) {
	b := n.(TitleBar)
	t := theme.Of(cx)
	env := cx.Env()
	e.frame, e.max = env.Frame, env.Maximized
	center := b.Center
	if center == nil && b.Title != "" {
		center = Text{Text: b.Title, Style: TitleLarge, MaxLines: 1}
	}
	kids := append([]ui.Node{}, b.Start...)
	kids = append(kids, ui.Expanded(ui.Box{Align: ui.Center, Child: center}))
	kids = append(kids, b.End...)
	if b.WindowButtons && e.frame != nil && env.SystemButtons.Empty() {
		kids = append(kids, windowButtons(cx, t, e.frame, e.max))
	}
	row := ui.Row(kids...)
	row.Gap, row.Cross = 4, ui.CrossCenter
	pad := ui.Symmetric(8, 0)
	pad.Left += e.free[0]
	pad.Right += e.free[1]
	cx.SetChildren(ui.Describe(ui.Semantics{Role: ui.RoleGroup, Label: b.Title},
		ui.Box{Width: ui.Inf, Height: dense(t, 64), Color: b.Color, Padding: pad, Align: ui.CenterStart, Child: row}))
}

// Paint leaves room for the system's window buttons where the bar runs
// under them: the bar learns where it is only when painted, and builds
// again when that changes.
func (e *titleBarElem) Paint(cx *ui.Ctx, l *paint.List) {
	var free [2]float32
	if sb := cx.Env().SystemButtons; e.frame != nil && !sb.Empty() {
		p, s := cx.ToWindow(paint.Point{}), cx.Size()
		if p.Y < sb.Y1 && p.Y+s.H > sb.Y0 && p.X < sb.X1 && p.X+s.W > sb.X0 {
			if sb.X0+sb.X1 < 2*p.X+s.W { // nearer the left end
				free[0] = sb.X1 - p.X
			} else {
				free[1] = p.X + s.W - sb.X0
			}
		}
	}
	if free != e.free {
		e.free = free
		cx.Rebuild()
		cx.Redraw()
	}
	cx.PaintChildren(l)
}

// Event moves the window when a press on the bar's empty space drags,
// maximizes it on a double click and opens the window menu on a right
// click.
func (e *titleBarElem) Event(cx *ui.Ctx, ev ui.Event) bool {
	p, ok := ev.(ui.PointerEvent)
	if !ok || e.frame == nil {
		return false
	}
	switch p.Kind {
	case ui.PointerPress:
		if p.Button == ui.ButtonRight || cx.Env().Behavior.IsContextClick(p) {
			e.pressed = false
			e.frame.ShowMenu(p.Pos)
			cx.ReleasePointer() // the menu takes the pointer
			return true
		}
		if p.Button != ui.ButtonLeft {
			return false
		}
		if p.Clicks == 2 {
			e.pressed = false
			e.frame.SetMaximized(!e.max)
			return true
		}
		e.pressed, e.pressPos = true, p.Pos
		return true
	case ui.PointerMove:
		d := p.Pos.Sub(e.pressPos)
		if e.pressed && p.Buttons&ui.ButtonLeft != 0 && d.X*d.X+d.Y*d.Y > 16 {
			// The system takes the drag from here; its release never
			// comes to the window.
			e.pressed = false
			e.frame.StartMove()
			cx.ReleasePointer()
			return true
		}
	case ui.PointerRelease, ui.PointerCancel:
		e.pressed = false
	}
	return false
}

// windowButtons are the minimize, maximize (or restore) and close
// buttons of a window that draws its own title bar.
func windowButtons(cx *ui.Ctx, t *theme.Theme, f ui.WindowFrame, maximized bool) ui.Node {
	c := &t.Colors
	button := func(ic icons.Icon, label string, click func()) ui.Node {
		return ui.Describe(ui.Semantics{Label: label}, ui.Clickable{OnClick: click, Content: func(s ui.Interaction) ui.Node {
			return ui.Box{Width: target(t), Height: target(t), Align: ui.Center, Child: surface{radius: 12, color: c.SurfaceContainerHighest,
				content: c.OnSurface, state: s, opacity: t.State, focus: c.Secondary,
				child: ui.Box{Width: 24, Height: 24, Align: ui.Center, Child: Icon{Icon: ic, Size: 16, Color: c.OnSurfaceVariant}}}}
		}})
	}
	maxIcon, maxLabel := icons.ExpandLess, word(cx, "", "Maximize", "Развернуть")
	if maximized {
		maxIcon, maxLabel = icons.ExpandMore, word(cx, "", "Restore", "Восстановить")
	}
	row := ui.Row(
		button(icons.ExpandMore, word(cx, "", "Minimize", "Свернуть"), f.Minimize),
		ui.TitleBarControl{Control: ui.ControlMaximize, Child: button(maxIcon, maxLabel, func() { f.SetMaximized(!maximized) })},
		button(icons.Close, word(cx, "", "Close", "Закрыть"), f.Close),
	)
	row.Gap = 2
	return ui.Pad(ui.Insets{Left: 8}, row)
}

// ResizeEdges lets the user resize a window that draws its own frame by
// dragging its edges and corners: thin handles along them, over Child,
// with resize cursors. It does nothing while the system draws the frame
// (ui.Env.Frame is nil) or resizes the window from its edges itself
// (ui.Env.SystemEdges, on Windows), and while the window is maximized or
// fullscreen. Put it at the root.
//
// Extension: M3 has no window edges; they only give resize cursors and
// draw nothing.
type ResizeEdges struct {
	Child ui.Node
}

// NewElement implements ui.Node.
func (ResizeEdges) NewElement() ui.Element { return &edgesElem{} }

type edgesElem struct{ on bool }

const (
	edgeGrip   = 6  // how far in from the edge a handle reaches
	cornerGrip = 16 // the corners' handles along each edge
)

var edgeKinds = [...]ui.Edges{
	ui.EdgeTop, ui.EdgeBottom, ui.EdgeLeft, ui.EdgeRight,
	ui.EdgeTop | ui.EdgeLeft, ui.EdgeTop | ui.EdgeRight, ui.EdgeBottom | ui.EdgeLeft, ui.EdgeBottom | ui.EdgeRight,
}

func (e *edgesElem) Update(cx *ui.Ctx, n ui.Node) {
	env := cx.Env()
	e.on = env.Frame != nil && !env.SystemEdges && !env.Maximized && !env.Fullscreen
	kids := []ui.Node{n.(ResizeEdges).Child}
	if e.on {
		for _, k := range edgeKinds {
			kids = append(kids, edgeHandle{edges: k, frame: env.Frame})
		}
	}
	cx.SetChildren(kids...)
}

func (e *edgesElem) Layout(cx *ui.Ctx, c ui.Constraints) ui.Size {
	s := cx.Child(0).Layout(c)
	cx.Child(0).Place(paint.Point{})
	if !e.on {
		return s
	}
	w, h := s.W, s.H
	rects := [...]paint.Rect{
		{X0: cornerGrip, Y0: 0, X1: w - cornerGrip, Y1: edgeGrip},
		{X0: cornerGrip, Y0: h - edgeGrip, X1: w - cornerGrip, Y1: h},
		{X0: 0, Y0: cornerGrip, X1: edgeGrip, Y1: h - cornerGrip},
		{X0: w - edgeGrip, Y0: cornerGrip, X1: w, Y1: h - cornerGrip},
		{X0: 0, Y0: 0, X1: cornerGrip, Y1: cornerGrip},
		{X0: w - cornerGrip, Y0: 0, X1: w, Y1: cornerGrip},
		{X0: 0, Y0: h - cornerGrip, X1: cornerGrip, Y1: h},
		{X0: w - cornerGrip, Y0: h - cornerGrip, X1: w, Y1: h},
	}
	for i, r := range rects {
		k := cx.Child(i + 1)
		k.Layout(ui.Tight(ui.Size{W: max(r.W(), 0), H: max(r.H(), 0)}))
		k.Place(paint.Pt(r.X0, r.Y0))
	}
	return s
}

func (e *edgesElem) Paint(cx *ui.Ctx, l *paint.List) { cx.PaintChildren(l) }

// edgeHandle is an invisible handle that starts a resize.
type edgeHandle struct {
	edges ui.Edges
	frame ui.WindowFrame
}

func (edgeHandle) NewElement() ui.Element { return &edgeHandleElem{} }

type edgeHandleElem struct{ n edgeHandle }

func (e *edgeHandleElem) Update(cx *ui.Ctx, n ui.Node) {
	e.n = n.(edgeHandle)
	cur := ui.CursorResizeEW
	switch e.n.edges {
	case ui.EdgeTop, ui.EdgeBottom:
		cur = ui.CursorResizeNS
	case ui.EdgeTop | ui.EdgeLeft, ui.EdgeBottom | ui.EdgeRight:
		cur = ui.CursorResizeNWSE
	case ui.EdgeTop | ui.EdgeRight, ui.EdgeBottom | ui.EdgeLeft:
		cur = ui.CursorResizeNESW
	}
	cx.SetCursor(cur)
}

func (e *edgeHandleElem) Layout(_ *ui.Ctx, c ui.Constraints) ui.Size { return c.Min }

func (e *edgeHandleElem) Paint(*ui.Ctx, *paint.List) {}

func (e *edgeHandleElem) Event(_ *ui.Ctx, ev ui.Event) bool {
	p, ok := ev.(ui.PointerEvent)
	if !ok || p.Kind != ui.PointerPress || p.Button != ui.ButtonLeft {
		return false
	}
	e.n.frame.StartResize(e.n.edges)
	// Not taking the press leaves no capture behind: the system takes the
	// drag and the release never comes.
	return false
}

// Semantics implements ui.Semanticer: the handles are not for screen
// readers, which resize windows by their own means.
func (e *edgeHandleElem) Semantics(*ui.Ctx) ui.Semantics { return ui.Semantics{Hidden: true} }
