package m3

import (
	"github.com/mago-ui/mago/paint"
	"github.com/mago-ui/mago/theme"
	"github.com/mago-ui/mago/ui"
)

// CardKind is the look of a card.
type CardKind uint8

// Card kinds. The zero value is ElevatedCard.
const (
	ElevatedCard CardKind = iota
	FilledCard
	OutlinedCard
)

// Card is the M3 card: a container with rounded corners for content
// about one subject. Padding goes around Child (cards set none of their
// own). With OnClick the whole card is a button, which rises on hover
// and is named by Label or its text; such a card must not hold other
// buttons. A card fills the width it is given when that is bounded.
type Card struct {
	Kind     CardKind
	Child    ui.Node
	Padding  ui.Insets
	OnClick  func()
	Label    string
	Disabled bool
}

// NewElement implements ui.Node.
func (Card) NewElement() ui.Element { return newComposite() }

func (k Card) build(_ *ui.Ctx, t *theme.Theme) ui.Node {
	c := &t.Colors
	var container, outline paint.Color
	level := 0
	switch k.Kind {
	case ElevatedCard:
		container, level = c.SurfaceContainerLow, 1
	case FilledCard:
		container = c.SurfaceContainerHighest
	case OutlinedCard:
		container, outline = c.Surface, c.OutlineVariant
	}
	if k.Disabled {
		// M3: an elevated card keeps elevation 1, the others have none.
		switch k.Kind {
		case ElevatedCard:
			container = c.Surface.WithAlpha(t.State.DisabledContent)
		case FilledCard:
			container, level = c.SurfaceVariant.WithAlpha(t.State.DisabledContent), 0
		case OutlinedCard:
			outline, level = c.Outline.WithAlpha(t.State.DisabledContainer), 0
		}
	}
	// A card fills the width given, as long as it is bounded.
	body := ui.Box{Width: ui.Inf, Padding: k.Padding, Child: k.Child}
	shape := t.Shape.Medium
	if k.OnClick == nil {
		return group{sem: ui.Semantics{Role: ui.RoleGroup, Label: k.Label, Disabled: k.Disabled},
			child: surface{radius: shape, color: container, outline: outline, width: 1, level: level, shadow: c.Shadow,
				disabled: k.Disabled, disabledShadow: k.Kind == ElevatedCard, child: body}}
	}
	return ui.Describe(ui.Semantics{Label: k.Label}, ui.Clickable{OnClick: k.OnClick, Disabled: k.Disabled, Content: func(s ui.Interaction) ui.Node {
		outline := outline
		if k.Kind == OutlinedCard && s.FocusVisible && !k.Disabled {
			outline = c.OnSurface // M3: the focused outlined card's outline
		}
		return surface{radius: shape, color: container, outline: outline, width: 1, level: level, shadow: c.Shadow,
			content: c.OnSurface, state: s, opacity: t.State, focus: c.Secondary, disabled: k.Disabled,
			disabledShadow: k.Kind == ElevatedCard, child: body}
	}})
}

// Divider is a thin line between groups of content: across the width
// given, or Vertical down the height given. Inset and EndInset leave
// space at its start and end (the right and left in a right-to-left
// locale).
type Divider struct {
	Vertical        bool
	Inset, EndInset float32
}

// NewElement implements ui.Node.
func (Divider) NewElement() ui.Element { return &dividerElem{} }

type dividerElem struct {
	n     Divider
	color paint.Color
	rtl   bool
}

func (e *dividerElem) Update(cx *ui.Ctx, n ui.Node) {
	e.n = n.(Divider)
	e.color = theme.Of(cx).Colors.OutlineVariant
	e.rtl = ui.LocaleOf(cx).RTL
}

func (e *dividerElem) Layout(_ *ui.Ctx, c ui.Constraints) ui.Size {
	if e.n.Vertical {
		h := c.Max.H
		if h >= ui.Inf {
			h = c.Min.H
		}
		return c.Constrain(ui.Size{W: 1, H: h})
	}
	w := c.Max.W
	if w >= ui.Inf {
		w = c.Min.W
	}
	return c.Constrain(ui.Size{W: w, H: 1})
}

func (e *dividerElem) Paint(cx *ui.Ctx, l *paint.List) {
	sz := cx.Size()
	a, b := e.n.Inset, e.n.EndInset
	if e.n.Vertical {
		l.FillRect(paint.Rect{X0: (sz.W - 1) / 2, Y0: a, X1: (sz.W + 1) / 2, Y1: sz.H - b}, paint.Solid(e.color))
		return
	}
	if e.rtl {
		a, b = b, a
	}
	l.FillRect(paint.Rect{X0: a, Y0: (sz.H - 1) / 2, X1: sz.W - b, Y1: (sz.H + 1) / 2}, paint.Solid(e.color))
}

// List is an M3 list of ListItems (or other rows), with Dividers
// between them if asked. It shows all its items; LazyList builds only
// those in view. Label names it for screen readers.
type List struct {
	Items    []ui.Node
	Dividers bool
	Label    string
}

// NewElement implements ui.Node.
func (List) NewElement() ui.Element { return newComposite() }

func (l List) build(*ui.Ctx, *theme.Theme) ui.Node {
	kids := make([]ui.Node, 0, 2*len(l.Items))
	for i, it := range l.Items {
		if l.Dividers && i > 0 {
			kids = append(kids, Divider{})
		}
		kids = append(kids, it)
	}
	col := ui.Column(kids...)
	col.Cross = ui.Stretch
	return ui.Describe(ui.Semantics{Role: ui.RoleList, Label: l.Label}, col)
}

// LazyList is a List of Count rows that scrolls and builds only the rows
// in view, over ui.List: Item builds row i, Key gives it an identity
// that survives inserts. ItemHeight, when all rows share it, lets the
// list jump over rows it does not show. The list fills the space given,
// which must have a bounded height.
type LazyList struct {
	Count      int
	Item       func(i int) ui.Node
	Key        func(i int) any
	ItemHeight float32
	Dividers   bool
	Label      string
}

// NewElement implements ui.Node.
func (LazyList) NewElement() ui.Element { return newComposite() }

func (l LazyList) build(_ *ui.Ctx, t *theme.Theme) ui.Node {
	item, h := l.Item, l.ItemHeight
	if l.Dividers {
		// Each row but the last carries the divider under it.
		item = func(i int) ui.Node {
			if i == l.Count-1 {
				return l.Item(i)
			}
			col := ui.Column(l.Item(i), Divider{})
			col.Cross = ui.Stretch
			return col
		}
		if h > 0 {
			h++ // the divider; the last row, without one, gets a blank pixel
		}
	}
	return ui.Describe(ui.Semantics{Label: l.Label},
		ui.List{Count: l.Count, Item: item, Key: l.Key, ItemHeight: h, BarColor: t.Colors.OnSurfaceVariant.WithAlpha(0.4)})
}

// group gives its child the semantics of a group. Unlike ui.Describe it
// never takes over a control inside: a card around one button stays a
// group with the button in it.
type group struct {
	sem   ui.Semantics
	child ui.Node
}

func (group) NewElement() ui.Element { return &groupElem{} }

type groupElem struct {
	ui.PassThrough
	sem ui.Semantics
}

func (e *groupElem) Update(cx *ui.Ctx, n ui.Node) {
	g := n.(group)
	e.sem = g.sem
	cx.SetChildren(g.child)
}

// Semantics implements ui.Semanticer.
func (e *groupElem) Semantics(*ui.Ctx) ui.Semantics { return e.sem }
