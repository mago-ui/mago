package m3

import (
	"time"

	"github.com/mago-ui/mago/m3/icons"
	"github.com/mago-ui/mago/motion"
	"github.com/mago-ui/mago/paint"
	"github.com/mago-ui/mago/theme"
	"github.com/mago-ui/mago/ui"
	"github.com/mago-ui/mago/ui/key"
)

// NavItem is a destination of a NavigationBar, NavigationRail or
// NavigationDrawer.
type NavItem struct {
	Label    string
	Icon     icons.Icon
	Badge    Badge
	Disabled bool
}

// pill is the active indicator of a navigation item: it widens from the
// middle when the item is selected, and carries the item's state layer
// and focus ring.
type pill struct {
	w, h      float32
	on        bool
	color     paint.Color // the indicator
	layer     paint.Color // the state layer
	state     ui.Interaction
	opacities theme.StateLayers
	focus     paint.Color
	child     ui.Node
}

func (pill) NewElement() ui.Element { return &pillElem{} }

type pillElem struct {
	n    pill
	anim markAnim
}

func (e *pillElem) Update(cx *ui.Ctx, n ui.Node) {
	e.n = n.(pill)
	cx.SetChildren(ui.Box{Width: e.n.w, Height: e.n.h, Align: ui.Center, Child: e.n.child})
	cx.Redraw()
}

func (e *pillElem) Layout(cx *ui.Ctx, c ui.Constraints) ui.Size {
	s := cx.Child(0).Layout(ui.Loose(c.Max))
	cx.Child(0).Place(paint.Point{})
	return c.Constrain(s)
}

func (e *pillElem) Paint(cx *ui.Ctx, l *paint.List) {
	n := &e.n
	var state uint8
	if n.on {
		state = 1
	}
	p := e.anim.progress(cx, state)
	if !n.on {
		p = 1 - p
	}
	r := n.h / 2
	if p > 0 {
		w := n.w * p
		l.FillRRect(paint.RoundRect(paint.XYWH((n.w-w)/2, 0, w, n.h), r), paint.Solid(n.color))
	}
	full := paint.RoundRect(paint.XYWH(0, 0, n.w, n.h), r)
	var a float32
	switch s := n.state; {
	case s.Disabled:
	case s.Pressed:
		a = n.opacities.Pressed
	case s.Focused:
		a = n.opacities.Focus
	case s.Hovered:
		a = n.opacities.Hover
	}
	if a > 0 {
		l.FillRRect(full, paint.Solid(n.layer.WithAlpha(a)))
	}
	cx.PaintChildren(l)
	if n.state.FocusVisible {
		l.StrokeRRect(paint.RoundRect(full.Rect.Inset(-3.5), r+3.5), paint.Stroke{Width: 3}, paint.Solid(n.focus))
	}
}

// roving moves the focus among the items of a row or column with the
// arrow keys (in a right-to-left row, Left goes forward), skipping the
// ones that take no focus; onMove, if set, hears where it went.
type roving struct {
	child    ui.Node // a Flex of the items
	vertical bool
	onMove   func(i int)
}

func (roving) NewElement() ui.Element { return &rovingElem{} }

type rovingElem struct {
	ui.PassThrough
	n roving
}

func (e *rovingElem) Update(cx *ui.Ctx, n ui.Node) {
	e.n = n.(roving)
	cx.SetChildren(e.n.child)
}

func (e *rovingElem) Event(cx *ui.Ctx, ev ui.Event) bool {
	k, ok := ev.(ui.KeyEvent)
	if !ok || !k.Pressed || !k.Has(0) || cx.Len() == 0 {
		return false
	}
	items := cx.Child(0)
	n := items.Len()
	cur := -1
	for i := range n {
		if items.Child(i).FocusWithin() {
			cur = i
		}
	}
	if cur < 0 {
		return false
	}
	// Where to look from, and which way.
	next, prev := key.Right, key.Left
	if e.n.vertical {
		next, prev = key.Down, key.Up
	} else if ui.LocaleOf(cx).RTL {
		next, prev = prev, next
	}
	var from, dir int
	switch k.Key {
	case next:
		from, dir = cur+1, 1
	case prev:
		from, dir = cur-1, -1
	case key.Home:
		from, dir = 0, 1
	case key.End:
		from, dir = n-1, -1
	default:
		return false
	}
	for i := from; i >= 0 && i < n; i += dir {
		if items.Child(i).FocusFirst() {
			if e.n.onMove != nil {
				e.n.onMove(i)
				cx.Changed()
			}
			break
		}
	}
	return true
}

// navColors are the colors of a navigation item.
func navColors(t *theme.Theme, selected, disabled bool) (icon, label paint.Color) {
	c := &t.Colors
	icon, label = c.OnSurfaceVariant, c.OnSurfaceVariant
	if selected {
		icon, label = c.OnSecondaryContainer, c.OnSurface
	}
	if disabled {
		icon, label = c.OnSurface.WithAlpha(t.State.DisabledContent), c.OnSurface.WithAlpha(t.State.DisabledContent)
	}
	return icon, label
}

// navItem builds an item of a bar or rail: the icon in its indicator
// over the label.
func navItem(t *theme.Theme, it NavItem, selected bool, pw float32, click func()) ui.Node {
	c := &t.Colors
	ic, lc := navColors(t, selected, it.Disabled)
	sem := ui.Semantics{Role: ui.RoleTab, Label: it.Label, Selected: selected, Disabled: it.Disabled}
	if it.Badge.shows() {
		sem.Description = it.Badge.label()
	}
	return ui.Describe(sem, ui.Clickable{OnClick: click, Disabled: it.Disabled, Content: func(s ui.Interaction) ui.Node {
		var glyph ui.Node = Icon{Icon: it.Icon, Color: ic, Filled: selected}
		if it.Badge.shows() {
			glyph = Badged{Child: glyph, Badge: it.Badge}
		}
		col := ui.Column(
			pill{w: pw, h: 32, on: selected, color: c.SecondaryContainer, layer: c.OnSurface, state: s,
				opacities: t.State, focus: c.Secondary, child: glyph},
			Text{Text: it.Label, Style: LabelMedium, Color: lc, MaxLines: 1},
		)
		col.Gap, col.Cross = 4, ui.CrossCenter
		return col
	}})
}

// NavigationBar is the M3 navigation bar at the bottom of a compact
// window: three to five destinations, each an icon over its label, the
// selected one with its icon filled in an indicator. The arrows move
// between them; Enter or Space selects.
type NavigationBar struct {
	Items    []NavItem
	Selected int
	OnSelect func(int)
	Label    string
}

// NewElement implements ui.Node.
func (NavigationBar) NewElement() ui.Element { return newComposite() }

func (b NavigationBar) build(_ *ui.Ctx, t *theme.Theme) ui.Node {
	kids := make([]ui.Node, len(b.Items))
	for i, it := range b.Items {
		var click func()
		if b.OnSelect != nil {
			click = func() { b.OnSelect(i) }
		}
		kids[i] = ui.Expanded(ui.Box{Align: ui.Center, Child: navItem(t, it, i == b.Selected, 64, click)})
	}
	row := ui.Row(kids...)
	row.Gap, row.Cross = 8, ui.CrossCenter
	return group{sem: ui.Semantics{Role: ui.RoleTabList, Label: b.Label},
		child: surface{color: t.Colors.SurfaceContainer, level: 2, steady: true, shadow: t.Colors.Shadow, // M3: elevation 2
			child: ui.Box{Width: ui.Inf, Height: 80, Padding: ui.Insets{Top: 12, Bottom: 16}, Child: roving{child: row}}}}
}

// NavigationRail is the M3 navigation rail at the side of a medium
// window: destinations one under another, 80 dp wide, with Header (a
// menu button, a FAB) above them. The arrows move between them.
type NavigationRail struct {
	Items    []NavItem
	Selected int
	OnSelect func(int)
	Header   ui.Node
	Label    string
}

// NewElement implements ui.Node.
func (NavigationRail) NewElement() ui.Element { return newComposite() }

func (r NavigationRail) build(_ *ui.Ctx, t *theme.Theme) ui.Node {
	kids := make([]ui.Node, len(r.Items))
	for i, it := range r.Items {
		var click func()
		if r.OnSelect != nil {
			click = func() { r.OnSelect(i) }
		}
		kids[i] = navItem(t, it, i == r.Selected, 56, click)
	}
	items := ui.Column(kids...)
	items.Gap, items.Cross = 12, ui.CrossCenter
	col := []ui.Node{}
	if r.Header != nil {
		col = append(col, ui.Pad(ui.Insets{Bottom: 28}, r.Header))
	}
	col = append(col, roving{child: items, vertical: true})
	c := ui.Column(col...)
	c.Cross = ui.CrossCenter
	return group{sem: ui.Semantics{Role: ui.RoleTabList, Label: r.Label},
		child: ui.Box{Width: 80, Color: t.Colors.Surface, Padding: ui.Insets{Top: 44}, Align: ui.Align{X: 0.5}, Child: c}}
}

// DrawerItem is an entry of a NavigationDrawer: a destination, after an
// optional section title or divider.
type DrawerItem struct {
	NavItem
	Section string // a title before the item, starting a section
	Divider bool   // a line before the item
}

// NavigationDrawer is the M3 navigation drawer: destinations as rows of
// an icon, a label and a badge (as text: a count), the selected one in a
// pill, with section titles and dividers. It is 360 dp wide; the
// standard one sits in the layout (a side pane), ModalDrawer puts one
// over the window. The arrows move between the destinations.
type NavigationDrawer struct {
	Title    string
	Label    string // names it for screen readers; Title by default
	Items    []DrawerItem
	Selected int
	OnSelect func(int)
}

// NewElement implements ui.Node.
func (NavigationDrawer) NewElement() ui.Element { return newComposite() }

func (d NavigationDrawer) build(_ *ui.Ctx, t *theme.Theme) ui.Node {
	return d.body(t, 0, 360, nil)
}

// body builds the drawer w wide on bg (zero for none), calling also
// after a selection (to close a modal drawer).
func (d NavigationDrawer) body(t *theme.Theme, bg paint.Color, w float32, also func()) ui.Node {
	c := &t.Colors
	var kids []ui.Node
	if d.Title != "" {
		kids = append(kids, ui.Box{Height: 56, Padding: ui.Symmetric(16, 0), Align: ui.CenterStart,
			Child: Heading(d.Title, TitleSmall)})
	}
	for i, it := range d.Items {
		if it.Divider {
			kids = append(kids, ui.Pad(ui.Symmetric(16, 4), Divider{}))
		}
		if it.Section != "" {
			kids = append(kids, ui.Box{Height: 56, Padding: ui.Symmetric(16, 0), Align: ui.CenterStart,
				Child: Heading(it.Section, TitleSmall)})
		}
		sel := i == d.Selected
		ic, lc := navColors(t, sel, it.Disabled)
		if sel && !it.Disabled {
			lc = c.OnSecondaryContainer
		}
		var click func()
		if d.OnSelect != nil {
			click = func() {
				d.OnSelect(i)
				if also != nil {
					also()
				}
			}
		}
		var bgc paint.Color
		if sel {
			bgc = c.SecondaryContainer
		}
		row := []ui.Node{}
		if !it.Icon.IsZero() {
			row = append(row, Icon{Icon: it.Icon, Color: ic, Filled: sel})
		}
		row = append(row, ui.Expanded(Text{Text: it.Label, Style: LabelLarge, Color: lc, MaxLines: 1}))
		if t := it.Badge.text(); t != "" {
			row = append(row, Text{Text: t, Style: LabelLarge, Color: lc})
		}
		r := ui.Row(row...)
		r.Gap, r.Cross = 12, ui.CrossCenter
		sem := ui.Semantics{Role: ui.RoleTab, Label: it.Label, Selected: sel, Disabled: it.Disabled, Description: it.Badge.label()}
		kids = append(kids, ui.Describe(sem, ui.Clickable{OnClick: click, Disabled: it.Disabled, Content: func(s ui.Interaction) ui.Node {
			return surface{radius: 28, color: bgc, content: c.OnSurface, state: s, opacity: t.State, focus: c.Secondary,
				disabled: it.Disabled, child: ui.Box{Width: ui.Inf, Height: dense(t, 56), Padding: ui.Insets{Left: 16, Right: 24},
					Align: ui.CenterStart, Child: r}}
		}}))
	}
	col := ui.Column(kids...)
	col.Cross = ui.Stretch
	return group{sem: ui.Semantics{Role: ui.RoleTabList, Label: orText(d.Label, d.Title)},
		child: ui.Box{Width: w, Color: bg, Padding: ui.All(12), Child: roving{child: col, vertical: true}}}
}

// ModalDrawer puts a NavigationDrawer over the window from its start
// edge, over a scrim: it slides in, takes all input, and a press on the
// scrim, Escape or a choice calls OnDismiss.
type ModalDrawer struct {
	Open      bool
	Drawer    NavigationDrawer
	OnDismiss func()
}

// NewElement implements ui.Node.
func (ModalDrawer) NewElement() ui.Element { return newComposite() }

func (m ModalDrawer) build(cx *ui.Ctx, t *theme.Theme) ui.Node {
	c := &t.Colors
	rtl := ui.LocaleOf(cx).RTL
	radii := paint.Radii{TR: t.Shape.Large, BR: t.Shape.Large}
	if rtl {
		radii = paint.Radii{TL: t.Shape.Large, BL: t.Shape.Large}
	}
	ws := cx.WindowSize()
	body := surface{corners: radii, color: c.SurfaceContainerLow, level: 1, shadow: c.Shadow,
		child: ui.Box{Height: ws.H, Child: m.Drawer.body(t, 0, 360, m.OnDismiss)}}
	exitTo := paint.Pt(-360, 0) // slides back out at the start edge
	if rtl {
		exitTo.X = 360
	}
	return ui.Popup{Open: m.Open, Modal: true, Scrim: c.Scrim.WithAlpha(0.32), OnDismiss: m.OnDismiss,
		Exit: sheetExit, ExitTo: exitTo,
		Place: func(win, s ui.Size, _ paint.Rect) paint.Point {
			if rtl {
				return paint.Pt(win.W-s.W, 0)
			}
			return paint.Point{}
		},
		Content: slideIn{child: body, rtl: rtl}}
}

// slideIn slides its child in from the start edge when it appears.
type slideIn struct {
	child ui.Node
	rtl   bool
}

func (slideIn) NewElement() ui.Element { return &slideInElem{} }

type slideInElem struct {
	ui.PassThrough
	n     slideIn
	start time.Duration
	seen  bool
}

func (e *slideInElem) Update(cx *ui.Ctx, n ui.Node) {
	e.n = n.(slideIn)
	if !e.seen {
		e.seen, e.start = true, cx.Now()
		if cx.Env().ReduceMotion {
			e.start -= time.Second
		}
	}
	cx.SetChildren(e.n.child)
}

func (e *slideInElem) Paint(cx *ui.Ctx, l *paint.List) {
	now := cx.Now()
	tw := motion.Tween{Start: e.start, Duration: 250 * time.Millisecond, Curve: motion.EmphasizedDecelerate}
	if tw.Done(now) {
		cx.PaintChildren(l)
		return
	}
	cx.RedrawAt(now + 16*time.Millisecond)
	dx := -cx.Size().W * (1 - float32(tw.At(now)))
	if e.n.rtl {
		dx = -dx
	}
	l.PushTransform(paint.Translate(dx, 0))
	cx.PaintChildren(l)
	l.Pop()
}
