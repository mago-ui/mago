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
// pane, about something the user should act on («Системное хранилище
// секретов недоступно»), with one or two actions (text buttons) at its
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
	var top []ui.Node
	if !b.Icon.IsZero() {
		top = append(top, ui.Box{Width: 40, Height: 40, Radius: 20, Color: c.PrimaryContainer, Align: ui.Center,
			Child: Icon{Icon: b.Icon, Color: c.OnPrimaryContainer}})
	}
	top = append(top, ui.Expanded(Text{Text: b.Text, Style: BodyMedium, Color: c.OnSurface}))
	head := ui.Row(top...)
	head.Gap, head.Cross = 16, ui.CrossCenter
	kids := []ui.Node{head}
	if len(b.Actions) > 0 {
		acts := ui.Row(b.Actions...)
		acts.Gap, acts.Main = 8, ui.MainEnd
		kids = append(kids, ui.Box{Width: ui.Inf, Child: acts})
	}
	col := ui.Column(kids...)
	col.Gap = 12
	body := ui.Column(ui.Box{Width: ui.Inf, Color: c.SurfaceContainerHigh,
		Padding: ui.Insets{Left: 16, Right: 8, Top: 16, Bottom: 8}, Child: col}, Divider{})
	body.Cross = ui.Stretch
	return group{sem: ui.Semantics{Role: ui.RoleGroup, Label: b.Text}, child: body}
}

// EmptyState fills the space given with a large icon, a title, a short
// explanation and an action, centered: a search that found nothing, a
// pane with nothing selected.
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
	l.Fill(e.n.icon.Path(false), paint.NonZero, paint.Solid(e.n.color))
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
