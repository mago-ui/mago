package m3

import (
	"strings"
	"time"

	"github.com/mago-ui/mago/ui/key"

	"github.com/mago-ui/mago/m3/icons"
	"github.com/mago-ui/mago/motion"
	"github.com/mago-ui/mago/paint"
	"github.com/mago-ui/mago/text"
	"github.com/mago-ui/mago/theme"
	"github.com/mago-ui/mago/ui"
)

// Tab is a tab of Tabs.
type Tab struct {
	Label    string
	Icon     icons.Icon
	Badge    Badge
	Disabled bool
	// OnClose, if set, puts a close button after the label, for tabs the
	// user opens and closes (sessions, documents); a middle click and
	// Delete on the focused tab close it too. Extension: M3 has no closable tabs:
	// the button follows its icon button, small. The owner removes the
	// tab and picks the next selection. CloseLabel names the button
	// ("Close tab" if empty).
	OnClose    func()
	CloseLabel string
	// Status, when set, shows a StatusIndicator before the label: the
	// state of the session in the tab. Screen readers hear its Label
	// with the tab's. Extension: M3 tabs have no status.
	Status *StatusIndicator
	// Menu is the tab's context menu, which a right click on the tab
	// opens, and the Menu key or Shift+F10 while it has the focus:
	// Duplicate, Close others. Extension: M3 tabs have no menu.
	Menu []MenuItem
}

// Tabs is the M3 tab row: primary tabs (a label, and an icon over it)
// for the main views of a screen, or Secondary ones (labels) for views
// within one. The indicator under the selected tab slides to the next
// one. Tabs share the width given equally; Scrollable tabs take their
// own widths and scroll sideways; when they do not fit, a button at the
// end lists them all. The arrows move between tabs and select them.
//
// With OnMove set, the user reorders tabs: a tab dragged along the row
// selects as the drag starts and moves where it is dropped, and
// Ctrl+Shift+Page Up and Page Down move the selected tab. Escape cancels
// a drag. The owner moves the tab, and the selection with it.
type Tabs struct {
	Tabs       []Tab
	Selected   int
	OnSelect   func(int)
	Secondary  bool
	Scrollable bool
	Label      string
	// OnMove reorders tabs, as above. Extension: M3 tabs do not move;
	// the dragged tab lifts on a surface container.
	OnMove func(from, to int)
	// MoreLabel names the button that lists all tabs ("All tabs").
	// Extension: M3 has no list of tabs: an icon button opening a menu.
	MoreLabel string
}

// NewElement implements ui.Node.
func (Tabs) NewElement() ui.Element { return newComposite() }

func (b Tabs) build(cx *ui.Ctx, t *theme.Theme) ui.Node {
	c := &t.Colors
	withIcons := false
	for _, tab := range b.Tabs {
		withIcons = withIcons || !tab.Icon.IsZero() && !b.Secondary
	}
	h := dense(t, 48)
	if withIcons {
		h = dense(t, 64)
	}
	fonts := cx.Env().Fonts
	kids := make([]ui.Node, len(b.Tabs))
	content := make([]float32, len(b.Tabs))
	for i, tab := range b.Tabs {
		sel := i == b.Selected
		fg := c.OnSurfaceVariant
		if sel {
			fg = c.Primary
			if b.Secondary {
				fg = c.OnSurface
			}
		}
		if tab.Disabled {
			fg = c.OnSurface.WithAlpha(t.State.DisabledContent)
		}
		lw, _ := fonts.Layout(tab.Label, text.Params{Style: t.Type.TitleSmall}).Size()
		content[i] = max(lw, 24)
		var parts []ui.Node
		if withIcons && !tab.Icon.IsZero() {
			var g ui.Node = Icon{Icon: tab.Icon, Color: fg, Filled: sel}
			if tab.Badge.shows() {
				g = Badged{Child: g, Badge: tab.Badge}
			}
			parts = append(parts, g)
		}
		var label ui.Node = Text{Text: tab.Label, Style: TitleSmall, Color: fg, MaxLines: 1}
		if st := tab.Status; st != nil {
			s := *st
			if s.Size == 0 {
				s.Size = 10
			}
			lr := ui.Row(s, label)
			lr.Gap, lr.Cross = 6, ui.CrossCenter
			label = lr
			content[i] += s.Size + 6
		}
		parts = append(parts, label)
		col := ui.Column(parts...)
		col.Gap, col.Cross = 2, ui.CrossCenter
		var body ui.Node = col
		pad := ui.Symmetric(16, 0)
		closable := tab.OnClose != nil && !tab.Disabled
		if closable {
			r := ui.Row(col, tabClose{onClose: tab.OnClose, color: fg, t: t})
			r.Gap, r.Cross = 4, ui.CrossCenter
			body, pad.Right = r, 8
			content[i] += 4 + 24
		}
		var click func()
		if b.OnSelect != nil {
			click = func() { b.OnSelect(i) }
		}
		sem := ui.Semantics{Role: ui.RoleTab, Label: tab.Label, Selected: sel, Disabled: tab.Disabled}
		if tab.Status != nil {
			sem.Description = tab.Status.Label
		}
		if tab.Badge.shows() {
			sem.Description = strings.TrimPrefix(sem.Description+"; "+tab.Badge.label(), "; ")
		}
		if closable {
			name := word(cx, tab.CloseLabel, "Close tab", "Закрыть вкладку")
			sem.Description = strings.TrimPrefix(sem.Description+"; "+name+": Delete", "; ")
		}
		layer := fg
		var item = ui.Describe(sem, ui.Clickable{OnClick: click, Disabled: tab.Disabled, Content: func(s ui.Interaction) ui.Node {
			return surface{content: layer, state: s, opacity: t.State, focus: c.Secondary, disabled: tab.Disabled,
				child: ui.Box{Height: h, MinWidth: 90, Padding: pad, Align: ui.Center, Child: body}}
		}})
		if closable {
			item = closableTab{onClose: tab.OnClose, child: item}
		}
		if len(tab.Menu) > 0 {
			item = ContextMenu{Child: item, Items: tab.Menu}
		}
		kids[i] = item
	}
	row := tabRow{items: kids, content: content, selected: b.Selected, secondary: b.Secondary,
		scrollable: b.Scrollable, t: t, tabs: b.Tabs, onSelect: b.OnSelect, onMove: b.OnMove,
		moreLabel: word(cx, b.MoreLabel, "All tabs", "Все вкладки")}
	body := roving{child: row, onMove: b.OnSelect}
	return group{sem: ui.Semantics{Role: ui.RoleTabList, Label: b.Label},
		child: ui.Box{Width: ui.Inf, Color: c.Surface, Child: body}}
}

// tabRow lays out tabs and draws the divider under them and the
// indicator under the selected one.
type tabRow struct {
	items      []ui.Node
	content    []float32 // the width of each tab's content
	selected   int
	secondary  bool
	scrollable bool
	t          *theme.Theme
	tabs       []Tab
	onSelect   func(int)
	onMove     func(from, to int)
	moreLabel  string
}

func (tabRow) NewElement() ui.Element { return &tabRowElem{press: -1} }

type tabRowElem struct {
	n tabRow
	// Scrollable tabs: how far they are scrolled from the start, the
	// view's width and theirs.
	offset, view, total float32
	revealed            int
	// The indicator moves from (fromX, fromW) since start; it was last
	// drawn at (x, w).
	seen         bool
	shown        int
	fromX, fromW float32
	x, w         float32
	start        time.Duration

	// The list of all tabs, when scrollable tabs do not fit.
	more, moreOpen bool

	// Dragging a tab: the tab pressed and where, in the row; the tab
	// dragged, how far, and the place it would land.
	press    int
	pressX   float32
	dragging bool
	from, to int
	dx       float32
}

// Update makes the tabs the children, and the button listing them when
// they do not fit: roving, around the row, moves the focus among them.
func (e *tabRowElem) Update(cx *ui.Ctx, n ui.Node) {
	e.n = n.(tabRow)
	kids := e.n.items
	if e.more {
		kids = append(kids[:len(kids):len(kids)], e.moreButton())
	}
	cx.SetChildren(kids...)
	cx.Redraw()
}

// moreButton lists all tabs in a menu, the selected one checked.
func (e *tabRowElem) moreButton() ui.Node {
	items := make([]MenuItem, len(e.n.tabs))
	for i, tab := range e.n.tabs {
		items[i] = MenuItem{Label: tab.Label, Disabled: tab.Disabled, OnClick: func() {
			if e.n.onSelect != nil {
				e.n.onSelect(i)
			}
		}}
		if i == e.n.selected {
			items[i].Icon = icons.Check
		}
	}
	return ui.Box{Color: e.n.t.Colors.Surface, Align: ui.Center, Padding: ui.Symmetric(4, 0),
		Child: Menu{Open: e.moreOpen, AlignEnd: true, Items: items, OnDismiss: func() { e.moreOpen = false },
			Anchor: IconButton{Icon: icons.ExpandMore, Label: e.n.moreLabel, OnClick: func() { e.moreOpen = !e.moreOpen }}}}
}

func (e *tabRowElem) Layout(cx *ui.Ctx, c ui.Constraints) ui.Size {
	n := len(e.n.items)
	if n == 0 || cx.Len() < n {
		return c.Min
	}
	var h float32
	widths := make([]float32, n)
	for i := range n {
		s := cx.Child(i).Layout(ui.Loose(ui.Size{W: ui.Inf, H: ui.Inf}))
		widths[i], h = s.W, max(h, s.H)
	}
	if !e.n.scrollable && c.Max.W < ui.Inf {
		for i := range widths {
			widths[i] = c.Max.W / float32(n)
		}
	}
	rtl := ui.LocaleOf(cx).RTL
	var total float32
	for _, w := range widths {
		total += w
	}
	view := total
	if c.Max.W < ui.Inf {
		view = c.Max.W
	}
	full := view
	// Scrollable tabs that do not fit get the button listing them, at
	// the end edge: the next build adds it or takes it away.
	if more := e.n.scrollable && total > view; more != e.more {
		e.more = more
		if !more {
			e.moreOpen = false
		}
		cx.Rebuild()
	}
	if cx.Len() > n {
		b := cx.Child(n)
		bs := b.Layout(ui.Tight(ui.Size{W: b.Layout(ui.Loose(ui.Size{W: ui.Inf, H: h})).W, H: h}))
		view = max(view-bs.W, 0)
		bx := view
		if rtl {
			bx = 0
		}
		b.Place(paint.Pt(bx, 0))
	}
	e.view, e.total = view, total
	// Bring the selected tab into view when the selection moves.
	if sel := e.n.selected; e.n.scrollable && sel >= 0 && sel < n && sel != e.revealed {
		e.revealed = sel
		var x0 float32
		for _, w := range widths[:sel] {
			x0 += w
		}
		x1 := x0 + widths[sel]
		switch {
		case x0 < e.offset:
			e.offset = x0
		case x1 > e.offset+view:
			e.offset = x1 - view
		}
	}
	e.offset = min(max(e.offset, 0), max(total-view, 0))
	// From the start edge, the right one in RTL. A dragged tab follows
	// the pointer and the others make room where it would land.
	pos := e.positions(widths, total)
	origin := float32(0)
	if rtl && cx.Len() > n {
		origin = full - view
	}
	for i := range n {
		k := cx.Child(i)
		k.Layout(ui.Tight(ui.Size{W: widths[i], H: h}))
		px := pos[i] - e.offset
		if rtl {
			px = origin + view - px - widths[i]
		}
		k.Place(paint.Pt(px, 0))
	}
	cx.SetClip(true)
	return c.Constrain(ui.Size{W: full, H: h + 1})
}

// positions returns where each tab starts, from the start edge. While a
// tab is dragged it sets where it would land.
func (e *tabRowElem) positions(widths []float32, total float32) []float32 {
	pos := make([]float32, len(widths))
	if !e.dragging || e.from >= len(widths) {
		var x float32
		for i, w := range widths {
			pos[i], x = x, x+w
		}
		return pos
	}
	var start float32
	for _, w := range widths[:e.from] {
		start += w
	}
	dw := widths[e.from]
	at := min(max(start+e.dx, 0), total-dw)
	mid := at + dw/2
	// The others in order, without the dragged one: it lands before the
	// first whose middle is past its own.
	e.to = 0
	var x float32
	for i, w := range widths {
		if i == e.from {
			continue
		}
		if x+w/2 < mid {
			e.to++
		}
		x += w
	}
	x = 0
	slot := 0
	for i, w := range widths {
		if i == e.from {
			continue
		}
		if slot == e.to {
			x += dw
		}
		pos[i], x = x, x+w
		slot++
	}
	pos[e.from] = at
	return pos
}

// InterceptPointer takes the press of a tab once it moves along the row:
// a drag that reorders tabs.
func (e *tabRowElem) InterceptPointer(cx *ui.Ctx, p ui.PointerEvent) bool {
	if e.n.onMove == nil {
		return false
	}
	switch p.Kind {
	case ui.PointerPress:
		e.press = -1
		if p.Button != ui.ButtonLeft {
			return false
		}
		for i := range e.n.items {
			k := cx.Child(i)
			if x := p.Pos.X - k.Pos().X; x >= 0 && x < k.Size().W && !e.n.tabs[i].Disabled {
				e.press, e.pressX = i, p.Pos.X
			}
		}
	case ui.PointerMove:
		if e.press < 0 || p.Buttons&ui.ButtonLeft == 0 || max(p.Pos.X-e.pressX, e.pressX-p.Pos.X) < 8 {
			return false
		}
		e.dragging, e.from, e.to = true, e.press, e.press
		cx.Child(e.from).FocusFirst() // for Escape
		e.drag(cx, p.Pos.X)
		if e.n.onSelect != nil && e.from != e.n.selected {
			e.n.onSelect(e.from)
			cx.Changed()
		}
		return true
	}
	return false
}

// drag moves the dragged tab with the pointer at x.
func (e *tabRowElem) drag(cx *ui.Ctx, x float32) {
	e.dx = x - e.pressX
	if ui.LocaleOf(cx).RTL {
		e.dx = -e.dx
	}
	cx.SetCursor(ui.CursorGrabbing)
	cx.Relayout()
}

// drop ends a drag, and moves the tab unless it was canceled.
func (e *tabRowElem) drop(cx *ui.Ctx, move bool) {
	if move && e.to != e.from {
		e.n.onMove(e.from, e.to)
		cx.Changed()
	}
	e.dragging, e.press = false, -1
	cx.SetCursor(ui.CursorDefault)
	cx.Relayout()
}

// Event scrolls scrollable tabs with the wheel, sideways or not, drags a
// tab, and moves the selected one with Ctrl+Shift+Page Up and Page Down.
func (e *tabRowElem) Event(cx *ui.Ctx, ev ui.Event) bool {
	switch ev := ev.(type) {
	case ui.PointerEvent:
		if !e.dragging {
			return false
		}
		switch ev.Kind {
		case ui.PointerMove:
			e.drag(cx, ev.Pos.X)
		case ui.PointerRelease:
			e.drop(cx, true)
		case ui.PointerCancel:
			e.drop(cx, false)
		default:
			return false
		}
		return true
	case ui.KeyEvent:
		if !ev.Pressed {
			return false
		}
		if ev.Key == key.Escape && e.dragging {
			e.drop(cx, false)
			return true
		}
		i, to := e.n.selected, -1
		switch {
		case e.n.onMove == nil || !ev.Has(key.ModCtrl|key.ModShift) || i < 0 || i >= len(e.n.items):
		case ev.Key == key.PageUp && i > 0:
			to = i - 1
		case ev.Key == key.PageDown && i < len(e.n.items)-1:
			to = i + 1
		}
		if to < 0 {
			return false
		}
		e.n.onMove(i, to)
		cx.Changed()
		return true
	}
	s, ok := ev.(ui.ScrollEvent)
	if !ok || !e.n.scrollable || e.total <= e.view {
		return false
	}
	d := s.Delta.X
	if d == 0 {
		d = s.Delta.Y
	}
	if ui.LocaleOf(cx).RTL {
		d = -d
	}
	e.offset = min(max(e.offset+d, 0), e.total-e.view)
	cx.Relayout()
	return true
}

// indicator returns where the indicator of tab i goes.
func (e *tabRowElem) indicator(cx *ui.Ctx, i int) (x, w float32) {
	k := cx.Child(i)
	p, s := k.Pos(), k.Size()
	if e.n.secondary {
		return p.X, s.W
	}
	w = min(e.n.content[i], s.W)
	return p.X + (s.W-w)/2, w
}

func (e *tabRowElem) Paint(cx *ui.Ctx, l *paint.List) {
	c := &e.n.t.Colors
	sz := cx.Size()
	l.PushClipRect(paint.XYWH(0, 0, sz.W, sz.H))
	defer l.Pop()
	n := min(len(e.n.items), cx.Len())
	// The dragged tab over the others, on a surface of its own; the
	// button listing them over all.
	for i := range n {
		if !e.dragging || i != e.from {
			cx.Child(i).Paint(l)
		}
	}
	if e.dragging && e.from < n {
		k := cx.Child(e.from)
		p, s := k.Pos(), k.Size()
		l.FillRect(paint.XYWH(p.X, p.Y, s.W, s.H), paint.Solid(c.SurfaceContainerHigh))
		k.Paint(l)
	}
	l.FillRect(paint.XYWH(0, sz.H-1, sz.W, 1), paint.Solid(c.SurfaceContainerHighest))
	defer func() {
		if cx.Len() > n {
			cx.Child(n).Paint(l)
		}
	}()
	i := e.n.selected
	if i < 0 || i >= n {
		return
	}
	now := cx.Now()
	if !e.seen || cx.Env().ReduceMotion {
		e.seen, e.shown, e.start = true, i, now-time.Second
	} else if i != e.shown {
		// From where it was drawn last, and not from the tab it was
		// under: that one may be closed.
		e.fromX, e.fromW = e.x, e.w
		e.shown, e.start = i, now
	}
	x, w := e.at(cx, now)
	e.x, e.w = x, w
	thick, r := float32(3), float32(3)
	if e.n.secondary {
		thick, r = 2, 0
	}
	l.FillRRect(paint.RRect{Rect: paint.XYWH(x, sz.H-1-thick, w, thick), Radii: paint.Radii{TL: r, TR: r}}, paint.Solid(c.Primary))
}

// at is where the indicator is at now.
func (e *tabRowElem) at(cx *ui.Ctx, now time.Duration) (float32, float32) {
	tx, tw := e.indicator(cx, e.shown)
	tween := motion.Tween{Start: e.start, Duration: 250 * time.Millisecond, Curve: motion.Emphasized}
	if tween.Done(now) {
		return tx, tw
	}
	cx.RedrawAt(now + 16*time.Millisecond)
	p := float32(tween.At(now))
	return e.fromX + (tx-e.fromX)*p, e.fromW + (tw-e.fromW)*p
}

// closableTab closes its tab on Delete while the tab has focus, and on a
// middle click, as browsers do.
type closableTab struct {
	onClose func()
	child   ui.Node
}

func (closableTab) NewElement() ui.Element { return &closableTabElem{} }

type closableTabElem struct {
	ui.PassThrough
	n closableTab
}

func (e *closableTabElem) Update(cx *ui.Ctx, n ui.Node) {
	e.n = n.(closableTab)
	cx.SetChildren(e.n.child)
}

func (e *closableTabElem) Event(cx *ui.Ctx, ev ui.Event) bool {
	switch ev := ev.(type) {
	case ui.KeyEvent:
		if !ev.Pressed || !ev.Has(0) || ev.Key != key.Delete {
			return false
		}
	case ui.PointerEvent:
		if ev.Kind != ui.PointerPress || ev.Button != ui.ButtonMiddle {
			return false
		}
	default:
		return false
	}
	e.n.onClose()
	cx.Changed()
	return true
}

// tabClose is the close button of a tab: a small icon button (24, a
// round state layer) that takes its press from the tab under it. It is
// not a focus stop; Delete closes the focused tab.
type tabClose struct {
	onClose func()
	color   paint.Color
	t       *theme.Theme
}

func (tabClose) NewElement() ui.Element { return &tabCloseElem{} }

type tabCloseElem struct {
	n                tabClose
	hovered, pressed bool
}

func (e *tabCloseElem) Update(cx *ui.Ctx, n ui.Node) {
	e.n = n.(tabClose)
	cx.Redraw()
}

func (e *tabCloseElem) Layout(_ *ui.Ctx, c ui.Constraints) ui.Size {
	return c.Constrain(ui.Size{W: 24, H: 24})
}

func (e *tabCloseElem) Semantics(*ui.Ctx) ui.Semantics { return ui.Semantics{Hidden: true} }

func (e *tabCloseElem) Event(cx *ui.Ctx, ev ui.Event) bool {
	p, ok := ev.(ui.PointerEvent)
	if !ok {
		return false
	}
	sz := cx.Size()
	inside := p.Pos.X >= 0 && p.Pos.Y >= 0 && p.Pos.X < sz.W && p.Pos.Y < sz.H
	switch p.Kind {
	case ui.PointerEnter, ui.PointerMove:
		if !e.hovered {
			e.hovered = true
			cx.Redraw()
		}
		return false
	case ui.PointerLeave:
		e.hovered = false
		cx.Redraw()
		return false
	case ui.PointerPress:
		if p.Button != ui.ButtonLeft {
			return false
		}
		e.pressed = true
		cx.Redraw()
		return true
	case ui.PointerRelease:
		if !e.pressed {
			return false
		}
		e.pressed = false
		cx.Redraw()
		if inside {
			e.n.onClose()
			cx.Changed()
		}
		return true
	case ui.PointerCancel:
		e.pressed = false
		cx.Redraw()
	}
	return false
}

func (e *tabCloseElem) Paint(cx *ui.Ctx, l *paint.List) {
	sz := cx.Size()
	st := e.n.t.State
	var a float32
	switch {
	case e.pressed:
		a = st.Pressed
	case e.hovered:
		a = st.Hover
	}
	if a > 0 {
		var p paint.Path
		p.Circle(sz.W/2, sz.H/2, 12)
		l.Fill(&p, paint.NonZero, paint.Solid(e.n.color.WithAlpha(a)))
	}
	const k = 18.0 / 24
	l.PushTransform(paint.Translate((sz.W-18)/2, (sz.H-18)/2).Mul(paint.Scale(k, k)))
	icons.Close.Draw(l, false, e.n.color)
	l.Pop()
}
