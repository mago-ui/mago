package m3

import (
	"math"

	"github.com/mago-ui/mago/m3/icons"
	"github.com/mago-ui/mago/motion"
	"github.com/mago-ui/mago/paint"
	"github.com/mago-ui/mago/text"
	"github.com/mago-ui/mago/theme"
	"github.com/mago-ui/mago/ui"
)

// Banner is the M3 banner: a prominent message across the top of a
// pane, about something the user should act on ("The system's
// secret store is unavailable"), with one or two actions (text buttons) at its
// end. It stays until an action closes it. Closed, it takes no room.
type Banner struct {
	Open    bool
	Icon    icons.Icon
	Text    string
	Actions []ui.Node
}

// NewElement implements ui.Node.
func (Banner) NewElement() ui.Element { return newComposite() }

func (b Banner) build(_ *ui.Ctx, t *theme.Theme) ui.Node {
	if !b.Open {
		return ui.Box{}
	}
	c := &t.Colors
	var lead ui.Node
	if !b.Icon.IsZero() {
		lead = ui.Box{Width: 40, Height: 40, Radius: 20, Color: c.PrimaryContainer, Align: ui.Center,
			Child: Icon{Icon: b.Icon, Color: c.OnPrimaryContainer}}
	}
	var acts ui.Node
	if len(b.Actions) > 0 {
		r := ui.Row(b.Actions...)
		r.Gap, r.Cross = 8, ui.CrossCenter
		acts = r
	}
	body := bannerLayout{lead: lead, text: Text{Text: b.Text, Style: BodyMedium, Color: c.OnSurfaceVariant}, actions: acts}
	// M3: surface-container-low at elevation 1, square corners.
	return group{sem: ui.Semantics{Role: ui.RoleGroup, Label: b.Text},
		child: surface{color: c.SurfaceContainerLow, level: 1, steady: true, shadow: c.Shadow, child: body}}
}

// bannerLayout places a banner's parts as M3 does on desktop: the icon,
// the text and the actions in one line 52 dp tall when the text fits on
// one line beside the actions; otherwise the actions go under the text,
// at the end.
type bannerLayout struct {
	lead, text, actions ui.Node
}

func (bannerLayout) NewElement() ui.Element { return &bannerElem{} }

type bannerElem struct {
	n   bannerLayout
	rtl bool
}

func (e *bannerElem) Update(cx *ui.Ctx, n ui.Node) {
	e.n = n.(bannerLayout)
	e.rtl = ui.LocaleOf(cx).RTL
	cx.SetChildren(ui.Key(0, e.n.lead), ui.Key(1, e.n.text), ui.Key(2, e.n.actions))
}

const (
	bannerStart, bannerEnd = 16, 8 // padding; the actions are text buttons with their own
	bannerGap              = 16
	bannerLineH            = 52
)

func (e *bannerElem) Layout(cx *ui.Ctx, c ui.Constraints) ui.Size {
	var lead, txt, acts *ui.Ctx
	i := 0
	if e.n.lead != nil {
		lead, i = cx.Child(0), 1
	}
	txt = cx.Child(i)
	if e.n.actions != nil {
		acts = cx.Child(i + 1)
	}
	w := c.Max.W
	if w >= ui.Inf {
		w = 600
	}
	x := float32(bannerStart)
	var ls ui.Size
	if lead != nil {
		ls = lead.Layout(ui.Loose(ui.Size{W: w, H: ui.Inf}))
		x += ls.W + bannerGap
	}
	var as ui.Size
	if acts != nil {
		as = acts.Layout(ui.Loose(ui.Size{W: w, H: ui.Inf}))
	}
	place := func(k *ui.Ctx, at, y float32) {
		if e.rtl {
			at = w - at - k.Size().W
		}
		k.Place(paint.Pt(at, y))
	}
	// One line: the text's natural width fits between the icon and the
	// actions.
	room := w - x - bannerEnd
	if acts != nil {
		room -= as.W + bannerGap
	}
	nat := txt.Layout(ui.Loose(ui.Size{W: ui.Inf, H: ui.Inf}))
	if nat.W <= room {
		h := max(float32(bannerLineH), ls.H+16, as.H+8)
		if lead != nil {
			place(lead, bannerStart, (h-ls.H)/2)
		}
		txt.Layout(ui.Loose(ui.Size{W: room, H: ui.Inf}))
		place(txt, x, (h-nat.H)/2)
		if acts != nil {
			place(acts, w-bannerEnd-as.W, (h-as.H)/2)
		}
		return c.Constrain(ui.Size{W: w, H: h})
	}
	// Two parts: the text (beside the icon) over the actions.
	ts := txt.Layout(ui.Loose(ui.Size{W: max(w-x-bannerStart, 0), H: ui.Inf}))
	top := max(ts.H, ls.H)
	y := float32(24)
	if lead != nil {
		place(lead, bannerStart, y+(top-ls.H)/2)
	}
	place(txt, x, y+(top-ts.H)/2)
	h := y + top + 20
	if acts != nil {
		h = y + top + 12
		place(acts, w-bannerEnd-as.W, h)
		h += as.H + 8
	}
	return c.Constrain(ui.Size{W: w, H: h})
}

func (e *bannerElem) Paint(cx *ui.Ctx, l *paint.List) { cx.PaintChildren(l) }

// EmptyState fills the space given with a large icon, a title, a short
// explanation and an action, centered: a search that found nothing, a
// pane with nothing selected.
//
// Extension: M3 has no empty state component: it is M3 type, an icon and
// a button.
type EmptyState struct {
	Icon   icons.Icon
	Title  string
	Text   string
	Action ui.Node
}

// NewElement implements ui.Node.
func (EmptyState) NewElement() ui.Element { return newComposite() }

func (s EmptyState) build(_ *ui.Ctx, t *theme.Theme) ui.Node {
	c := &t.Colors
	var kids []ui.Node
	if !s.Icon.IsZero() {
		kids = append(kids, Icon{Icon: s.Icon, Size: 96, Color: c.OnSurfaceVariant.WithAlpha(0.8)})
	}
	if s.Title != "" {
		kids = append(kids, Heading(s.Title, TitleLarge))
	}
	if s.Text != "" {
		kids = append(kids, widthLimit{max: 320, child: Text{Text: s.Text, Style: BodyMedium,
			Color: c.OnSurfaceVariant, Align: text.Center}})
	}
	if s.Action != nil {
		kids = append(kids, ui.Pad(ui.Insets{Top: 8}, s.Action))
	}
	col := ui.Column(kids...)
	col.Gap, col.Cross = 12, ui.CrossCenter
	return ui.Box{Width: ui.Inf, Height: ui.Inf, Padding: ui.All(24), Align: ui.Center, Child: col}
}

// Expandable is a section that opens to show Child under its header
// row: a title, supporting text, an icon, and an arrow that turns as it
// opens. A click, Enter or Space on the header calls OnToggle; the
// owner keeps Open. The content slides open and closed.
//
// Extension: M3 has no expandable block: the header is an M3 list item.
type Expandable struct {
	Title, Supporting string
	Icon              icons.Icon
	Open              bool
	OnToggle          func(open bool)
	Child             ui.Node
	Disabled          bool
}

// NewElement implements ui.Node.
func (Expandable) NewElement() ui.Element { return &expandableElem{} }

type expandableElem struct {
	open    markAnim
	shown   float32 // how much of the body shows, 0 to 1
	isOpen  bool
	headerH float32
}

func (e *expandableElem) Update(cx *ui.Ctx, n ui.Node) {
	x := n.(Expandable)
	t := theme.Of(cx)
	e.isOpen = x.Open
	sem := ui.Semantics{Label: x.Title, Description: x.Supporting, Expanded: ui.ExpansionCollapsed}
	if x.Open {
		sem.Expanded = ui.ExpansionExpanded
	}
	var click func()
	if x.OnToggle != nil {
		click = func() { x.OnToggle(!x.Open) }
	}
	head := ui.Describe(sem, ui.Clickable{OnClick: click, Disabled: x.Disabled, Content: func(s ui.Interaction) ui.Node {
		return listRow(t, s, rowSpec{lead: x.Icon, head: x.Title, sup: x.Supporting, clickable: true, disabled: x.Disabled,
			trailing: turnIcon{icon: icons.ExpandMore, open: x.Open, color: enabledColor(t, t.Colors.OnSurfaceVariant, x.Disabled)}})
	}})
	// The body stays while it slides closed.
	if x.Open || e.shown > 0 {
		cx.SetChildren(head, ui.Box{Width: ui.Inf, Child: x.Child})
	} else {
		cx.SetChildren(head)
	}
	cx.Redraw()
}

func (e *expandableElem) Layout(cx *ui.Ctx, c ui.Constraints) ui.Size {
	hs := cx.Child(0).Layout(ui.Constraints{Min: ui.Size{W: c.Min.W}, Max: ui.Size{W: c.Max.W, H: ui.Inf}})
	cx.Child(0).Place(paint.Point{})
	e.headerH = hs.H
	h := hs.H
	if cx.Len() > 1 {
		bs := cx.Child(1).Layout(ui.Constraints{Min: ui.Size{W: hs.W}, Max: ui.Size{W: hs.W, H: ui.Inf}})
		cx.Child(1).Place(paint.Pt(0, hs.H))
		h += bs.H * e.shown
	}
	return c.Constrain(ui.Size{W: hs.W, H: h})
}

func (e *expandableElem) Paint(cx *ui.Ctx, l *paint.List) {
	var state uint8
	if e.isOpen {
		state = 1
	}
	p := e.open.progress(cx, state)
	shown := float32(motion.EmphasizedDecelerate.At(float64(p)))
	if !e.isOpen {
		shown = 1 - float32(motion.EmphasizedAccelerate.At(float64(p)))
	}
	if shown != e.shown {
		e.shown = shown
		cx.Relayout()
		if shown == 0 {
			cx.Rebuild() // unmount the closed body
		}
	}
	cx.Child(0).Paint(l)
	if cx.Len() > 1 && e.shown > 0 {
		sz := cx.Size()
		l.PushClipRect(paint.XYWH(0, e.headerH, sz.W, sz.H-e.headerH))
		cx.Child(1).Paint(l)
		l.Pop()
	}
}

// turnIcon is an icon that turns half a turn as open changes: the arrow
// of a section that opens.
type turnIcon struct {
	icon  icons.Icon
	open  bool
	color paint.Color
}

func (turnIcon) NewElement() ui.Element { return &turnIconElem{} }

type turnIconElem struct {
	n    turnIcon
	anim markAnim
}

func (e *turnIconElem) Update(cx *ui.Ctx, n ui.Node) { e.n = n.(turnIcon); cx.Redraw() }

func (e *turnIconElem) Layout(_ *ui.Ctx, c ui.Constraints) ui.Size {
	return c.Constrain(ui.Size{W: 24, H: 24})
}

func (e *turnIconElem) Paint(cx *ui.Ctx, l *paint.List) {
	var state uint8
	if e.n.open {
		state = 1
	}
	p := e.anim.progress(cx, state)
	if !e.n.open {
		p = 1 - p
	}
	sz := cx.Size()
	l.PushTransform(paint.Translate(sz.W/2, sz.H/2).Mul(paint.Rotate(p * math.Pi)).Mul(paint.Translate(-12, -12)))
	e.n.icon.Draw(l, false, e.n.color)
	l.Pop()
}

// Semantics implements ui.Semanticer: decoration.
func (e *turnIconElem) Semantics(*ui.Ctx) ui.Semantics { return ui.Semantics{Hidden: true} }

// autofocus gives the focus to the first control in its child when it
// appears: the search field of a picker.
type autofocus struct{ child ui.Node }

func (autofocus) NewElement() ui.Element { return &autofocusElem{} }

type autofocusElem struct {
	ui.PassThrough
	done bool
}

func (e *autofocusElem) Update(cx *ui.Ctx, n ui.Node) {
	cx.SetChildren(n.(autofocus).child)
	if !e.done {
		e.done = cx.FocusFirst()
	}
}
