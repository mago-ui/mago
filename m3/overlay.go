package m3

import (
	"time"

	"github.com/mago-ui/mago/m3/icons"
	"github.com/mago-ui/mago/motion"
	"github.com/mago-ui/mago/paint"
	"github.com/mago-ui/mago/text"
	"github.com/mago-ui/mago/theme"
	"github.com/mago-ui/mago/ui"
	"github.com/mago-ui/mago/ui/key"
)

// center places popup content in the middle of the window.
func center(win, s ui.Size, _ paint.Rect) paint.Point {
	return paint.Pt((win.W-s.W)/2, (win.H-s.H)/2)
}

// appear fades its child in when it mounts: the entrance of dialogs,
// menus and snackbars.
type appear struct {
	child ui.Node
	dur   time.Duration
}

func (appear) NewElement() ui.Element { return &appearElem{} }

type appearElem struct {
	ui.PassThrough
	start time.Duration
	seen  bool
	dur   time.Duration
}

func (e *appearElem) Update(cx *ui.Ctx, n ui.Node) {
	a := n.(appear)
	if !e.seen {
		e.seen, e.start, e.dur = true, cx.Now(), a.dur
		if cx.Env().ReduceMotion {
			e.dur = 0
		}
	}
	cx.SetChildren(a.child)
}

func (e *appearElem) Paint(cx *ui.Ctx, l *paint.List) {
	now := cx.Now()
	tw := motion.Tween{Start: e.start, Duration: e.dur, Curve: motion.StandardDecelerate}
	if tw.Done(now) {
		cx.PaintChildren(l)
		return
	}
	cx.RedrawAt(now + 16*time.Millisecond)
	l.PushLayer(float32(tw.At(now)))
	cx.PaintChildren(l)
	l.Pop()
}

// widthLimit gives its child at most max of the width offered, less
// margin.
type widthLimit struct {
	max, margin float32
	child       ui.Node
}

func (widthLimit) NewElement() ui.Element { return &widthLimitElem{} }

type widthLimitElem struct {
	ui.PassThrough
	n widthLimit
}

func (e *widthLimitElem) Update(cx *ui.Ctx, n ui.Node) {
	e.n = n.(widthLimit)
	cx.SetChildren(e.n.child)
}

func (e *widthLimitElem) Layout(cx *ui.Ctx, c ui.Constraints) ui.Size {
	c.Max.W = min(c.Max.W-e.n.margin, e.n.max)
	c.Max.H -= e.n.margin
	c.Min.W = min(c.Min.W, c.Max.W)
	s := cx.Child(0).Layout(c)
	cx.Child(0).Place(paint.Point{})
	return s
}

// Dialog is the M3 basic dialog: a modal card in the middle of the
// window over a scrim, with an optional icon, a headline, supporting
// text, any content, and actions at the bottom end (text buttons, the
// confirming one last). While Open it takes all input: Tab stays inside,
// and Escape or a press on the scrim calls OnDismiss (nil keeps it open
// until an action closes it). The focus moves to its first control and
// back when it closes. It is 280 to 560 dp wide, or Width. Where the
// window is too short, the text and content scroll between the headline
// and the actions.
type Dialog struct {
	Open      bool
	Icon      icons.Icon
	Headline  string
	Text      string
	Content   ui.Node
	Actions   []ui.Node
	OnDismiss func()
	Width     float32
}

// NewElement implements ui.Node.
func (Dialog) NewElement() ui.Element { return newComposite() }

func (d Dialog) build(_ *ui.Ctx, t *theme.Theme) ui.Node {
	c := &t.Colors
	// The icon and the headline stay, and so do the actions; the text
	// and content between them scroll when the window is too small.
	var head, body []ui.Node
	align := ui.CrossStart
	if !d.Icon.IsZero() {
		align = ui.CrossCenter
		head = append(head, Icon{Icon: d.Icon, Color: c.Secondary})
	}
	if d.Headline != "" {
		ta := text.Start
		if !d.Icon.IsZero() {
			ta = text.Center
		}
		head = append(head, Text{Text: d.Headline, Style: HeadlineSmall, Color: c.OnSurface, Align: ta})
	}
	if d.Text != "" {
		body = append(body, ui.Box{Width: ui.Inf, Child: Text{Text: d.Text, Style: BodyMedium, Color: c.OnSurfaceVariant}})
	}
	if d.Content != nil {
		body = append(body, d.Content)
	}
	var top, middle, bottom ui.Node
	if len(head) > 0 {
		col := ui.Column(head...)
		col.Gap, col.Cross = 16, align
		top = col
	}
	if len(body) > 0 {
		col := ui.Column(body...)
		col.Gap, col.Cross = 16, align
		middle = ui.Scroll{Fit: true, Child: col}
	}
	if len(d.Actions) > 0 {
		acts := ui.Row(d.Actions...)
		acts.Gap, acts.Main = 8, ui.MainEnd
		bottom = ui.Box{Width: ui.Inf, Child: acts}
	}
	inner := dialogLayout{top: top, middle: middle, bottom: bottom, divider: c.OutlineVariant}
	box := ui.Box{MinWidth: 280, Width: d.Width, Padding: ui.All(24), Child: inner}
	content := appear{dur: 150 * time.Millisecond, child: widthLimit{max: 560, margin: 48,
		child: group{sem: ui.Semantics{Role: ui.RoleDialog, Label: d.Headline, Description: d.Text},
			child: surface{radius: t.Shape.ExtraLarge, color: c.SurfaceContainerHigh, level: 3, shadow: c.Shadow, child: box}}}}
	return ui.Popup{Open: d.Open, Modal: true, Scrim: c.Scrim.WithAlpha(0.32), Place: center, Exit: dialogExit,
		OnDismiss: d.OnDismiss, Content: content}
}

// dialogLayout stacks a dialog's parts: top and bottom as tall as they
// need, middle (a fitting Scroll) in what is left. While the middle
// scrolls, dividers part it from the others, as M3 has it.
type dialogLayout struct {
	top, middle, bottom ui.Node
	divider             paint.Color
}

func (dialogLayout) NewElement() ui.Element { return &dialogLayoutElem{} }

type dialogLayoutElem struct {
	n            dialogLayout
	parts        []int // the child of top, middle and bottom; -1 for none
	scrolls      bool
	lineA, lineB float32 // where the dividers are
}

func (e *dialogLayoutElem) Update(cx *ui.Ctx, n ui.Node) {
	e.n = n.(dialogLayout)
	var kids []ui.Node
	e.parts = e.parts[:0]
	for _, p := range []ui.Node{e.n.top, e.n.middle, e.n.bottom} {
		if p == nil {
			e.parts = append(e.parts, -1)
			continue
		}
		e.parts = append(e.parts, len(kids))
		kids = append(kids, p)
	}
	cx.SetChildren(kids...)
}

func (e *dialogLayoutElem) Layout(cx *ui.Ctx, c ui.Constraints) ui.Size {
	const gap, actionsGap = 16, 24
	w := c.Max.W
	if w >= ui.Inf {
		w = 0
	}
	sizes := [3]ui.Size{}
	layout := func(part int, maxH float32) {
		if i := e.parts[part]; i >= 0 {
			sizes[part] = cx.Child(i).Layout(ui.Constraints{Min: ui.Size{W: min(c.Min.W, w)}, Max: ui.Size{W: c.Max.W, H: maxH}})
		}
	}
	layout(0, ui.Inf)
	layout(2, ui.Inf)
	spaces := float32(0)
	if e.parts[0] >= 0 && e.parts[1] >= 0 {
		spaces += gap
	}
	if e.parts[2] >= 0 && (e.parts[0] >= 0 || e.parts[1] >= 0) {
		spaces += actionsGap
	}
	left := max(c.Max.H-sizes[0].H-sizes[2].H-spaces, 0)
	layout(1, left)
	// A fitting Scroll fills its space only when its content is longer.
	e.scrolls = e.parts[1] >= 0 && left < ui.Inf && sizes[1].H >= left-0.5
	// Every part as wide as the widest, as a stretched column has them.
	width := min(max(sizes[0].W, sizes[1].W, sizes[2].W, c.Min.W), c.Max.W)
	for part, maxH := range [3]float32{ui.Inf, left, ui.Inf} {
		if i := e.parts[part]; i >= 0 {
			sizes[part] = cx.Child(i).Layout(ui.Constraints{Min: ui.Size{W: width}, Max: ui.Size{W: width, H: maxH}})
		}
	}
	y := float32(0)
	for part := range 3 {
		i := e.parts[part]
		if i < 0 {
			continue
		}
		if y > 0 {
			if part == 2 {
				y += actionsGap
			} else {
				y += gap
			}
		}
		switch part {
		case 1:
			e.lineA = y - gap/2
		case 2:
			e.lineB = y - actionsGap/2
		}
		cx.Child(i).Place(paint.Pt(0, y))
		y += sizes[part].H
	}
	return c.Constrain(ui.Size{W: width, H: y})
}

func (e *dialogLayoutElem) Paint(cx *ui.Ctx, l *paint.List) {
	cx.PaintChildren(l)
	if !e.scrolls {
		return
	}
	w := cx.Size().W
	if e.parts[0] >= 0 {
		l.FillRect(paint.XYWH(-24, e.lineA, w+48, 1), paint.Solid(e.n.divider))
	}
	if e.parts[2] >= 0 {
		l.FillRect(paint.XYWH(-24, e.lineB, w+48, 1), paint.Solid(e.n.divider))
	}
}

// BottomSheet is the M3 modal bottom sheet: Content on a sheet that
// slides up from the bottom of the window over a scrim, up to 640 dp
// wide, with a drag handle. Dragging the handle down past a third of
// the sheet, Escape, or a press on the scrim calls OnDismiss. The
// content sets the height, up to the window's less 56 dp. It takes all
// input while open, as a Dialog does.
type BottomSheet struct {
	Open      bool
	Content   ui.Node
	Label     string
	OnDismiss func()
}

// NewElement implements ui.Node.
func (BottomSheet) NewElement() ui.Element { return newComposite() }

func (b BottomSheet) build(cx *ui.Ctx, t *theme.Theme) ui.Node {
	sheet := group{sem: ui.Semantics{Role: ui.RoleDialog, Label: b.Label},
		child: sheetBody{t: t, child: b.Content, onDismiss: b.OnDismiss}}
	return ui.Popup{Open: b.Open, Modal: true, Scrim: t.Colors.Scrim.WithAlpha(0.32), OnDismiss: b.OnDismiss,
		Exit: sheetExit, ExitTo: paint.Pt(0, cx.WindowSize().H), // slides back down
		Place:   func(win, s ui.Size, _ paint.Rect) paint.Point { return paint.Pt((win.W-s.W)/2, win.H-s.H) },
		Content: sheet}
}

// sheetBody draws the sheet, slides it in, and drags it by its handle.
type sheetBody struct {
	t         *theme.Theme
	child     ui.Node
	onDismiss func()
}

func (sheetBody) NewElement() ui.Element { return &sheetElem{} }

type sheetElem struct {
	n sheetBody
	// The sheet is drawn offset down by offset, which springs back from
	// back at backAt when a drag ends without dismissing.
	seen, dragging bool
	openAt         time.Duration
	offset, back   float32
	backAt         time.Duration
	pressY         float32
}

const sheetHandle = 48 // the top strip that drags

func (e *sheetElem) Update(cx *ui.Ctx, n ui.Node) {
	e.n = n.(sheetBody)
	if !e.seen {
		e.seen, e.openAt = true, cx.Now()
		if cx.Env().ReduceMotion {
			e.openAt -= time.Second
		}
	}
	cx.SetChildren(e.n.child)
	cx.Redraw()
}

func (e *sheetElem) Layout(cx *ui.Ctx, c ui.Constraints) ui.Size {
	w := min(c.Max.W, 640)
	maxH := max(c.Max.H-56, sheetHandle)
	s := cx.Child(0).Layout(ui.Constraints{Min: ui.Size{W: w}, Max: ui.Size{W: w, H: maxH - sheetHandle}})
	cx.Child(0).Place(paint.Pt(0, sheetHandle))
	return ui.Size{W: w, H: s.H + sheetHandle}
}

// shift is how far down the sheet is drawn now.
func (e *sheetElem) shift(cx *ui.Ctx) float32 {
	now := cx.Now()
	h := cx.Size().H
	in := motion.Tween{Start: e.openAt, Duration: 250 * time.Millisecond, Curve: motion.EmphasizedDecelerate}
	y := h * (1 - float32(in.At(now)))
	if e.dragging {
		return y + e.offset
	}
	back := motion.Tween{Start: e.backAt, Duration: 200 * time.Millisecond, Curve: motion.StandardDecelerate}
	y += e.back * (1 - float32(back.At(now)))
	if !in.Done(now) || !back.Done(now) {
		cx.RedrawAt(now + 16*time.Millisecond)
	}
	return y
}

func (e *sheetElem) Paint(cx *ui.Ctx, l *paint.List) {
	c := &e.n.t.Colors
	sz := cx.Size()
	l.PushTransform(paint.Translate(0, e.shift(cx)))
	defer l.Pop()
	r := e.n.t.Shape.ExtraLarge
	rr := paint.RRect{Rect: paint.XYWH(0, 0, sz.W, sz.H+r), Radii: paint.Radii{TL: r, TR: r}}
	elevation(l, rr, 1, c.Shadow)
	l.FillRRect(rr, paint.Solid(c.SurfaceContainerLow))
	l.FillRRect(paint.RoundRect(paint.XYWH((sz.W-32)/2, 22, 32, 4), 2), paint.Solid(c.OnSurfaceVariant))
	cx.PaintChildren(l)
}

func (e *sheetElem) Event(cx *ui.Ctx, ev ui.Event) bool {
	p, ok := ev.(ui.PointerEvent)
	if !ok {
		return false
	}
	switch p.Kind {
	case ui.PointerPress:
		if p.Button != ui.ButtonLeft || p.Pos.Y >= sheetHandle {
			return false
		}
		e.dragging, e.offset, e.pressY = true, 0, cx.ToWindow(p.Pos).Y
		return true
	case ui.PointerMove:
		if e.dragging {
			e.offset = max(cx.ToWindow(p.Pos).Y-e.pressY, 0)
			cx.Redraw()
			return true
		}
	case ui.PointerRelease, ui.PointerCancel:
		if !e.dragging {
			return false
		}
		e.dragging = false
		if p.Kind == ui.PointerRelease && e.offset > cx.Size().H/3 && e.n.onDismiss != nil {
			e.n.onDismiss()
			cx.Changed()
			return true
		}
		e.back, e.backAt, e.offset = e.offset, cx.Now(), 0
		cx.Redraw()
		return true
	}
	return false
}

// Snackbar is the M3 snackbar: a short message at the bottom of the
// window, with an optional action and close button, that closes itself
// after Duration (4 s by default; 10 s with an action, which needs time
// to reach). OnClose runs when it times out or its close button is
// clicked; the owner sets Open to false. A new Text restarts the time.
// It does not take the focus or block input.
type Snackbar struct {
	Open       bool
	Text       string
	Action     string
	OnAction   func()
	ShowClose  bool
	CloseLabel string // names the close button; "Close" by default
	OnClose    func()
	Duration   time.Duration
}

// NewElement implements ui.Node.
func (Snackbar) NewElement() ui.Element { return newComposite() }

func (s Snackbar) build(cx *ui.Ctx, t *theme.Theme) ui.Node {
	c := &t.Colors
	d := s.Duration
	if d == 0 {
		d = 4 * time.Second
		if s.Action != "" {
			d = 10 * time.Second
		}
	}
	// As wide as the text needs, up to 600 dp and the window less 32.
	lay := cx.Env().Fonts.Layout(s.Text, text.Params{Style: t.Type.BodyMedium})
	tw, _ := lay.Size()
	width := 16 + tw + 16
	kids := []ui.Node{ui.Expanded(Text{Text: s.Text, Style: BodyMedium, Color: c.InverseOnSurface, MaxLines: 2})}
	if s.Action != "" {
		al := cx.Env().Fonts.Layout(s.Action, text.Params{Style: t.Type.LabelLarge})
		aw, _ := al.Size()
		width += aw + 24
		act := s.OnAction
		kids = append(kids, ui.Clickable{OnClick: func() {
			if act != nil {
				act()
			}
			if s.OnClose != nil {
				s.OnClose()
			}
		}, Content: func(st ui.Interaction) ui.Node {
			return surface{radius: 20, content: c.InversePrimary, state: st, opacity: t.State, focus: c.InversePrimary,
				child: ui.Box{Height: 40, Padding: ui.Symmetric(12, 0), Align: ui.Center,
					Child: Text{Text: s.Action, Style: LabelLarge, Color: c.InversePrimary}}}
		}})
	}
	if s.ShowClose {
		width += 48
		name := word(cx, s.CloseLabel, "Close", "Закрыть")
		kids = append(kids, ui.Describe(ui.Semantics{Label: name}, ui.Clickable{OnClick: s.OnClose, Content: func(st ui.Interaction) ui.Node {
			return surface{radius: 20, content: c.InverseOnSurface, state: st, opacity: t.State, focus: c.InversePrimary,
				child: ui.Box{Width: 40, Height: 40, Align: ui.Center, Child: Icon{Icon: icons.Close, Color: c.InverseOnSurface}}}
		}}))
	}
	width = min(width, 600, cx.WindowSize().W-32)
	row := ui.Row(kids...)
	row.Cross, row.Gap = ui.CrossCenter, 4
	right := float32(16)
	if s.Action != "" || s.ShowClose {
		right = 8
	}
	body := surface{radius: t.Shape.ExtraSmall, color: c.InverseSurface, level: 3, shadow: c.Shadow,
		child: ui.Box{Width: width, MinHeight: 48, Padding: ui.Insets{Left: 16, Right: right, Top: 4, Bottom: 4},
			Align: ui.CenterStart, Child: row}}
	content := snackTimer{text: s.Text, dur: d, onTimeout: s.OnClose,
		child: appear{dur: 150 * time.Millisecond, child: group{sem: ui.Semantics{Role: ui.RoleGroup, Label: s.Text}, child: body}}}
	return ui.Popup{Open: s.Open, Content: content, Exit: dialogExit,
		Place: func(win, cs ui.Size, _ paint.Rect) paint.Point { return paint.Pt((win.W-cs.W)/2, win.H-cs.H-16) }}
}

// snackTimer closes a snackbar when its time is up.
type snackTimer struct {
	text      string
	dur       time.Duration
	onTimeout func()
	child     ui.Node
}

func (snackTimer) NewElement() ui.Element { return &snackTimerElem{} }

type snackTimerElem struct {
	ui.PassThrough
	n     snackTimer
	start time.Duration
	seen  bool
	fired bool
}

func (e *snackTimerElem) Update(cx *ui.Ctx, n ui.Node) {
	nt := n.(snackTimer)
	if !e.seen || nt.text != e.n.text {
		e.seen, e.start, e.fired = true, cx.Now(), false
	}
	e.n = nt
	cx.SetChildren(nt.child)
}

func (e *snackTimerElem) Paint(cx *ui.Ctx, l *paint.List) {
	cx.PaintChildren(l)
	end := e.start + e.n.dur
	switch now := cx.Now(); {
	case e.fired || e.n.onTimeout == nil:
	case now >= end:
		e.fired = true
		ui.Update(e.n.onTimeout) // not during a frame
	default:
		cx.RedrawAt(end)
	}
}

// MenuItem is an entry of a Menu or ContextMenu.
type MenuItem struct {
	Label    string
	Icon     icons.Icon
	Shortcut string // shown at the end: "Ctrl+N"
	// Keys, when Shortcut is empty, are shown at the end as the platform
	// writes them: "⌘N" on macOS, "Ctrl+N" elsewhere.
	Keys     ui.Shortcut
	OnClick  func()
	Disabled bool
	Divider  bool // a line before the item
}

func menuItems(cx *ui.Ctx, items []MenuItem, dismiss func()) []menuItem {
	out := make([]menuItem, len(items))
	for i, it := range items {
		click := it.OnClick
		out[i] = menuItem{label: it.Label, icon: it.Icon, trailing: keysLabel(cx, it.Shortcut, it.Keys), disable: it.Disabled,
			divider: it.Divider, onClick: func() {
				if dismiss != nil {
					dismiss()
				}
				if click != nil {
					click()
				}
			}}
	}
	return out
}

// Menu is the M3 menu: a list of actions that opens next to Anchor (an
// overflow "⋮" button), below it or above when there is no room, at its
// start edge or AlignEnd. A click on an item runs it and calls
// OnDismiss, as Escape and a press outside do; the owner sets Open to
// false. The arrows move between items.
type Menu struct {
	Open      bool
	Anchor    ui.Node
	Items     []MenuItem
	OnDismiss func()
	AlignEnd  bool
}

// NewElement implements ui.Node.
func (Menu) NewElement() ui.Element { return newComposite() }

func (m Menu) build(cx *ui.Ctx, t *theme.Theme) ui.Node {
	return ui.Popup{Open: m.Open, Beside: true, Child: m.Anchor, AlignEnd: m.AlignEnd, OnDismiss: m.OnDismiss, Exit: menuExit,
		Content: appear{dur: 100 * time.Millisecond, child: menu(t, menuItems(cx, m.Items, m.OnDismiss))}}
}

// ContextMenu opens a menu of Items at the pointer on a right click in
// Child (a Control click too on macOS), or at its center on the Menu key
// or Shift+F10 while the focus is in it. It keeps whether it is open
// itself.
type ContextMenu struct {
	Child ui.Node
	Items []MenuItem
	// OnOpen, when set, gives the items as the menu opens, in place of
	// Items: a list or a tree whose menu depends on the row the press
	// fell on. Nothing opens when it gives none.
	OnOpen func() []MenuItem
	// KeyAt, when set, says where the Menu key and Shift+F10 open the
	// menu, in window coordinates: at the selected row of a list. Without
	// it, or when it reports false, the menu opens in Child's middle.
	KeyAt func() (paint.Point, bool)
}

// NewElement implements ui.Node.
func (ContextMenu) NewElement() ui.Element { return &contextElem{} }

type contextElem struct {
	ui.PassThrough
	n     ContextMenu
	open  bool
	at    paint.Point // where, in window coordinates
	items []MenuItem  // what OnOpen gave as it opened
}

func (e *contextElem) Update(cx *ui.Ctx, n ui.Node) {
	m := n.(ContextMenu)
	e.n = m
	t := theme.Of(cx)
	dismiss := func() { e.open = false }
	at := e.at
	items := m.Items
	if m.OnOpen != nil {
		items = e.items
	}
	cx.SetChildren(ui.Popup{Open: e.open, Child: m.Child, OnDismiss: dismiss, Exit: menuExit,
		Content: appear{dur: 100 * time.Millisecond, child: menu(t, menuItems(cx, items, dismiss))},
		Place: func(win, s ui.Size, _ paint.Rect) paint.Point {
			x, y := at.X, at.Y
			if x+s.W > win.W {
				x -= s.W
			}
			if y+s.H > win.H {
				y -= s.H
			}
			return paint.Pt(max(min(x, win.W-s.W), 0), max(min(y, win.H-s.H), 0))
		}})
}

func (e *contextElem) Event(cx *ui.Ctx, ev ui.Event) bool {
	switch ev := ev.(type) {
	case ui.PointerEvent:
		if !cx.Env().Behavior.IsContextClick(ev) || !e.gather() {
			return false
		}
		e.open, e.at = true, cx.ToWindow(ev.Pos)
	case ui.KeyEvent:
		menuKey := ev.Key == key.ContextMenu && ev.Has(0) || ev.Key == key.F10 && ev.Has(key.ModShift)
		if !ev.Pressed || !menuKey || e.open || !e.gather() {
			return false
		}
		s := cx.Size()
		e.open, e.at = true, cx.ToWindow(paint.Pt(s.W/2, s.H/2))
		if e.n.KeyAt != nil {
			if p, ok := e.n.KeyAt(); ok {
				e.at = p
			}
		}
	default:
		return false
	}
	cx.Rebuild()
	return true
}

// gather takes the items of OnOpen as the menu opens, and reports
// whether there are any to show.
func (e *contextElem) gather() bool {
	if e.n.OnOpen == nil {
		return len(e.n.Items) > 0
	}
	e.items = e.n.OnOpen()
	return len(e.items) > 0
}

// Tooltip shows Text in a small label under Child (above it when there
// is no room) when the pointer rests on Child for half a second, or
// while the focus is in it after a key. It is plain text for what an
// icon button does; screen readers read the button's own label.
type Tooltip struct {
	Text string
	// Keys are shown after Text as the platform writes them: "Save
	// (Ctrl+S)", "Save (⌘S)".
	Keys  ui.Shortcut
	Child ui.Node
}

// NewElement implements ui.Node.
func (Tooltip) NewElement() ui.Element { return &tooltipElem{} }

type tooltipElem struct {
	ui.PassThrough
	hovering bool
	enterAt  time.Duration
	shown    bool
}

const tooltipDelay = 500 * time.Millisecond

// The exits of M3's motion: popups fade out on the emphasized
// accelerate curve, faster than they came; sheets and drawers slide
// back out; the container transform runs both ways.
const (
	tooltipExit        = 75 * time.Millisecond
	menuExit           = 100 * time.Millisecond
	dialogExit         = 150 * time.Millisecond
	sheetExit          = 200 * time.Millisecond
	containerTransform = 300 * time.Millisecond
)

func (e *tooltipElem) Update(cx *ui.Ctx, n ui.Node) {
	tt := n.(Tooltip)
	t := theme.Of(cx)
	c := &t.Colors
	text := tt.Text
	if k := ui.ShortcutLabel(cx, tt.Keys); k != "" && text != "" {
		text += " (" + k + ")"
	}
	e.shown = text != "" && (e.hovering && cx.Now() >= e.enterAt+tooltipDelay || cx.FocusVisibleWithin())
	tip := ui.Describe(ui.Semantics{Hidden: true}, appear{dur: 100 * time.Millisecond,
		child: widthLimit{max: 240, child: ui.Box{Color: c.InverseSurface, Radius: t.Shape.ExtraSmall,
			Padding: ui.Symmetric(8, 4), Child: Text{Text: text, Style: BodySmall, Color: c.InverseOnSurface}}}})
	cx.SetChildren(ui.Popup{Open: e.shown, Child: tt.Child, Content: tip, Exit: tooltipExit,
		Place: func(win, s ui.Size, a paint.Rect) paint.Point {
			x := (a.X0+a.X1)/2 - s.W/2
			y := a.Y1 + 4
			if y+s.H > win.H {
				y = a.Y0 - 4 - s.H
			}
			return paint.Pt(max(min(x, win.W-s.W), 0), max(y, 0))
		}})
}

func (e *tooltipElem) Paint(cx *ui.Ctx, l *paint.List) {
	cx.PaintChildren(l)
	if e.hovering && !e.shown {
		if now := cx.Now(); now >= e.enterAt+tooltipDelay {
			cx.Rebuild()
			cx.Redraw()
		} else {
			cx.RedrawAt(e.enterAt + tooltipDelay)
		}
	}
}

func (e *tooltipElem) Event(cx *ui.Ctx, ev ui.Event) bool {
	switch ev := ev.(type) {
	case ui.PointerEvent:
		switch ev.Kind {
		case ui.PointerEnter:
			e.hovering, e.enterAt = true, cx.Now()
			cx.Redraw()
		case ui.PointerLeave, ui.PointerPress:
			if e.hovering || e.shown {
				e.hovering = false
				cx.Rebuild()
			}
		}
	case ui.FocusEvent:
		cx.Rebuild()
	}
	return false
}

// RichTooltip is the M3 rich tooltip: a card under Child (above it when
// there is no room) with an optional Subhead, the Text and optional
// Actions (text buttons), when the pointer rests on Child for half a
// second or the focus is in it after a key. Without actions it is plain
// help and goes when the pointer leaves. With actions it is persistent:
// it stays while the pointer is over Child or the tooltip, so that the
// pointer can reach the buttons, and goes 300 ms after it leaves both,
// on Escape or on a press outside.
type RichTooltip struct {
	Subhead string
	Text    string
	Actions []ui.Node
	Child   ui.Node
}

// NewElement implements ui.Node.
func (RichTooltip) NewElement() ui.Element { return &richTipElem{} }

type richTipElem struct {
	ui.PassThrough
	overAnchor, overTip bool
	enterAt, leaveAt    time.Duration
	shown, dismissed    bool
}

const richTipGrace = 300 * time.Millisecond

func (e *richTipElem) Update(cx *ui.Ctx, n ui.Node) {
	tt := n.(RichTooltip)
	t := theme.Of(cx)
	c := &t.Colors
	now := cx.Now()
	persistent := len(tt.Actions) > 0
	over := e.overAnchor || e.overTip && persistent
	switch {
	case e.dismissed:
		e.shown = false
	case over && (e.shown || now >= e.enterAt+tooltipDelay):
		e.shown = true
	case cx.FocusVisibleWithin():
		e.shown = true
	case persistent && e.shown && now < e.leaveAt+richTipGrace:
		// The pointer is on its way from the anchor to the tooltip.
	default:
		e.shown = false
	}
	// M3 2021 rich-tooltip: surface-container at elevation 2, medium
	// corners; subhead title-small and text body-medium, both
	// on-surface-variant; actions are primary text buttons.
	var texts []ui.Node
	if tt.Subhead != "" {
		texts = append(texts, Text{Text: tt.Subhead, Style: TitleSmall, Color: c.OnSurfaceVariant})
	}
	texts = append(texts, Text{Text: tt.Text, Style: BodyMedium, Color: c.OnSurfaceVariant})
	tcol := ui.Column(texts...)
	tcol.Gap = 4
	parts := []ui.Node{ui.Box{Padding: ui.Insets{Left: 16, Right: 16, Top: 12, Bottom: 12}, Child: tcol}}
	if persistent {
		// Text buttons have 12 dp of their own: 4 more line their labels
		// up with the text.
		acts := ui.Row(tt.Actions...)
		acts.Gap = 8
		parts[0] = ui.Box{Padding: ui.Insets{Left: 16, Right: 16, Top: 12, Bottom: 4}, Child: tcol}
		parts = append(parts, ui.Box{Padding: ui.Insets{Left: 4, Right: 4, Bottom: 8}, Child: acts})
	}
	col := ui.Column(parts...)
	card := surface{radius: t.Shape.Medium, color: c.SurfaceContainer, level: 2, steady: true, shadow: c.Shadow, child: col}
	sem := ui.Semantics{Role: ui.RoleGroup, Label: tt.Subhead}
	if !persistent {
		sem = ui.Semantics{Hidden: true} // help the anchor's own label already says
	}
	tip := group{sem: sem, child: appear{dur: 100 * time.Millisecond,
		child: widthLimit{max: 320, child: hoverWatch{on: func(in bool) {
			e.overTip = in
			if !in {
				e.leaveAt = cx.Now()
			}
			cx.Rebuild()
		}, child: card}}}}
	cx.SetChildren(ui.Popup{Open: e.shown, Child: tt.Child, Content: tip, Exit: tooltipExit,
		OnDismiss: func() {
			e.dismissed, e.shown = true, false
			cx.Rebuild()
		},
		Place: func(win, s ui.Size, a paint.Rect) paint.Point {
			x := a.X0
			if ui.LocaleOf(cx).RTL {
				x = a.X1 - s.W
			}
			y := a.Y1 + 4
			if y+s.H > win.H {
				y = a.Y0 - 4 - s.H
			}
			return paint.Pt(max(min(x, win.W-s.W), 0), max(y, 0))
		}})
}

func (e *richTipElem) Paint(cx *ui.Ctx, l *paint.List) {
	cx.PaintChildren(l)
	now := cx.Now()
	switch {
	case e.overAnchor && !e.shown && !e.dismissed:
		if now >= e.enterAt+tooltipDelay {
			cx.Rebuild()
			cx.Redraw()
		} else {
			cx.RedrawAt(e.enterAt + tooltipDelay)
		}
	case e.shown && !e.overAnchor && !e.overTip && !cx.FocusVisibleWithin():
		if now >= e.leaveAt+richTipGrace {
			cx.Rebuild()
			cx.Redraw()
		} else {
			cx.RedrawAt(e.leaveAt + richTipGrace)
		}
	}
}

func (e *richTipElem) Event(cx *ui.Ctx, ev ui.Event) bool {
	switch ev := ev.(type) {
	case ui.PointerEvent:
		switch ev.Kind {
		case ui.PointerEnter:
			if !e.overAnchor {
				e.overAnchor, e.enterAt, e.dismissed = true, cx.Now(), false
				cx.Redraw()
			}
		case ui.PointerLeave:
			if e.overAnchor {
				e.overAnchor, e.leaveAt = false, cx.Now()
				cx.Rebuild()
			}
		}
	case ui.FocusEvent:
		e.dismissed = false
		cx.Rebuild()
	}
	return false
}

// hoverWatch tells on when the pointer comes over its child and leaves.
type hoverWatch struct {
	on    func(bool)
	child ui.Node
}

func (hoverWatch) NewElement() ui.Element { return &hoverWatchElem{} }

type hoverWatchElem struct {
	ui.PassThrough
	n hoverWatch
}

func (e *hoverWatchElem) Update(cx *ui.Ctx, n ui.Node) {
	e.n = n.(hoverWatch)
	cx.SetChildren(e.n.child)
}

func (e *hoverWatchElem) Event(_ *ui.Ctx, ev ui.Event) bool {
	if p, ok := ev.(ui.PointerEvent); ok && (p.Kind == ui.PointerEnter || p.Kind == ui.PointerLeave) {
		e.n.on(p.Kind == ui.PointerEnter)
	}
	return false
}

// keysLabel is the text at the end of a menu or palette row: given, or
// written from keys for the platform.
func keysLabel(cx *ui.Ctx, given string, keys ui.Shortcut) string {
	if given != "" {
		return given
	}
	return ui.ShortcutLabel(cx, keys)
}
