package m3

import (
	"time"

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
		var click func()
		if b.OnSelect != nil {
			click = func() { b.OnSelect(i) }
		}
		sem := ui.Semantics{Role: ui.RoleTab, Label: tab.Label, Selected: sel, Disabled: tab.Disabled}
		if tab.Badge.shows() {
			sem.Description = tab.Badge.label()
		}
		layer := fg
		kids[i] = ui.Describe(sem, ui.Clickable{OnClick: click, Disabled: tab.Disabled, Content: func(s ui.Interaction) ui.Node {
			return surface{content: layer, state: s, opacity: t.State, focus: c.Secondary, disabled: tab.Disabled,
				child: ui.Box{Height: h, MinWidth: 90, Padding: ui.Symmetric(16, 0), Align: ui.Center, Child: col}}
		}})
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
	// The indicator moves from (fromX, fromW) since start.
	seen         bool
	shown        int
	fromX, fromW float32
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
		// From where the indicator is drawn now.
		e.fromX, e.fromW = e.at(cx, now)
		e.shown, e.start = i, now
	}
	x, w := e.at(cx, now)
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
