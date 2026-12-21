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
}

// Tabs is the M3 tab row: primary tabs (a label, and an icon over it)
// for the main views of a screen, or Secondary ones (labels) for views
// within one. The indicator under the selected tab slides to the next
// one. Tabs share the width given equally; Scrollable tabs take their
// own widths and scroll sideways. The arrows move between tabs and
// select them.
type Tabs struct {
	Tabs       []Tab
	Selected   int
	OnSelect   func(int)
	Secondary  bool
	Scrollable bool
	Label      string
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
		parts = append(parts, Text{Text: tab.Label, Style: TitleSmall, Color: fg, MaxLines: 1})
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
		if tab.Badge.shows() {
			sem.Description = tab.Badge.label()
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
		kids[i] = item
	}
	row := tabRow{items: kids, content: content, selected: b.Selected, secondary: b.Secondary,
		scrollable: b.Scrollable, t: t}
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
}

func (tabRow) NewElement() ui.Element { return &tabRowElem{} }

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
}

// Update makes the tabs the children: roving, around the row, moves
// the focus among them.
func (e *tabRowElem) Update(cx *ui.Ctx, n ui.Node) {
	e.n = n.(tabRow)
	cx.SetChildren(e.n.items...)
	cx.Redraw()
}

func (e *tabRowElem) Layout(cx *ui.Ctx, c ui.Constraints) ui.Size {
	n := cx.Len()
	if n == 0 {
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
	// From the start edge, the right one in RTL.
	x := -e.offset
	for i := range n {
		k := cx.Child(i)
		k.Layout(ui.Tight(ui.Size{W: widths[i], H: h}))
		px := x
		if rtl {
			px = view - x - widths[i]
		}
		k.Place(paint.Pt(px, 0))
		x += widths[i]
	}
	cx.SetClip(true)
	return c.Constrain(ui.Size{W: view, H: h + 1})
}

// Event scrolls scrollable tabs with the wheel, sideways or not.
func (e *tabRowElem) Event(cx *ui.Ctx, ev ui.Event) bool {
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
	cx.PaintChildren(l)
	l.FillRect(paint.XYWH(0, sz.H-1, sz.W, 1), paint.Solid(c.SurfaceContainerHighest))
	i := e.n.selected
	if i < 0 || i >= cx.Len() {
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
