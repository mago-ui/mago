package m3

import (
	"github.com/mago-ui/mago/m3/icons"
	"github.com/mago-ui/mago/paint"
	"github.com/mago-ui/mago/theme"
	"github.com/mago-ui/mago/ui"
	"github.com/mago-ui/mago/ui/key"
)

// Option is a choice of a Dropdown or SelectRow.
type Option[T comparable] struct {
	Value    T
	Label    string
	Icon     icons.Icon
	Disabled bool
}

// menuItem is an entry of a menu.
type menuItem struct {
	label             string
	icon              icons.Icon
	trailing          string // a shortcut
	selected, disable bool
	divider           bool // a line before the item
	onClick           func()
}

// menu builds the M3 menu of items: the popup content of dropdowns. The
// selected item takes the focus when it opens.
func menu(t *theme.Theme, items []menuItem) ui.Node {
	c := &t.Colors
	var kids []ui.Node
	focus := 0
	for i, it := range items {
		if it.divider && i > 0 {
			kids = append(kids, ui.Pad(ui.Insets{Top: 8, Bottom: 8}, Divider{}))
		}
		if it.selected {
			focus = len(kids)
		}
		kids = append(kids, ui.Describe(ui.Semantics{Role: ui.RoleMenuItem, Selected: it.selected, Disabled: it.disable},
			ui.Clickable{OnClick: it.onClick, Disabled: it.disable, Content: func(s ui.Interaction) ui.Node {
				// Only dropdowns (M3 select) mark an item selected: their
				// token fills it with surface-container-highest.
				var bg paint.Color
				if it.selected {
					bg = c.SurfaceContainerHighest
				}
				fg := enabledColor(t, c.OnSurface, it.disable)
				var row []ui.Node
				if !it.icon.IsZero() {
					row = append(row, Icon{Icon: it.icon, Color: enabledColor(t, c.OnSurfaceVariant, it.disable)})
				}
				row = append(row, ui.Expanded(Text{Text: it.label, Style: LabelLarge, Color: fg, MaxLines: 1}))
				if it.trailing != "" {
					row = append(row, Text{Text: it.trailing, Style: LabelLarge, Color: enabledColor(t, c.OnSurfaceVariant, it.disable)})
				}
				r := ui.Row(row...)
				r.Gap, r.Cross = 12, ui.CrossCenter
				return surface{color: bg, content: c.OnSurface, state: s, opacity: t.State, disabled: it.disable,
					child: ui.Box{Width: ui.Inf, Height: dense(t, 48), Padding: ui.Symmetric(12, 0), Align: ui.CenterStart, Child: r}}
			}}))
	}
	return menuList{items: kids, focus: focus, t: t}
}

// menuList lays out menu items one under another, all as wide as the
// widest (and at least the width asked for: a dropdown's), on the menu
// container. Up and Down move the focus between them.
type menuList struct {
	items []ui.Node
	focus int
	t     *theme.Theme
}

func (menuList) NewElement() ui.Element { return &menuElem{} }

type menuElem struct {
	n       menuList
	mounted bool
}

const menuPad = 8

func (e *menuElem) Update(cx *ui.Ctx, n ui.Node) {
	e.n = n.(menuList)
	cx.SetChildren(e.n.items...)
	if !e.mounted && cx.Len() > 0 {
		e.mounted = true
		if !cx.Child(min(e.n.focus, cx.Len()-1)).FocusFirst() {
			cx.FocusFirst()
		}
	}
}

func (e *menuElem) Layout(cx *ui.Ctx, c ui.Constraints) ui.Size {
	w := max(c.Min.W, 112)
	for i := range cx.Len() {
		// Unbounded, items take their natural width.
		w = max(w, cx.Child(i).Layout(ui.Loose(ui.Size{W: ui.Inf, H: ui.Inf})).W)
	}
	w = min(w, c.Max.W)
	y := float32(menuPad)
	for i := range cx.Len() {
		k := cx.Child(i)
		s := k.Layout(ui.Constraints{Min: ui.Size{W: w}, Max: ui.Size{W: w, H: ui.Inf}})
		k.Place(paint.Pt(0, y))
		y += s.H
	}
	return c.Constrain(ui.Size{W: w, H: y + menuPad})
}

func (e *menuElem) Paint(cx *ui.Ctx, l *paint.List) {
	c := &e.n.t.Colors
	sz := cx.Size()
	rr := paint.RoundRect(paint.XYWH(0, 0, sz.W, sz.H), e.n.t.Shape.ExtraSmall)
	elevation(l, rr, 2, c.Shadow)
	l.FillRRect(rr, paint.Solid(c.SurfaceContainer))
	cx.PaintChildren(l)
}

// Semantics implements ui.Semanticer.
func (e *menuElem) Semantics(*ui.Ctx) ui.Semantics { return ui.Semantics{Role: ui.RoleMenu} }

// Event moves the focus with Up, Down, Home and End, skipping disabled
// items and wrapping around.
func (e *menuElem) Event(cx *ui.Ctx, ev ui.Event) bool {
	k, ok := ev.(ui.KeyEvent)
	if !ok || !k.Pressed || !k.Has(0) {
		return false
	}
	n := cx.Len()
	cur := -1
	for i := range n {
		if cx.Child(i).FocusWithin() {
			cur = i
		}
	}
	step, from := 1, cur
	switch k.Key {
	case key.Down:
	case key.Up:
		step = -1
	case key.Home:
		from = -1
	case key.End:
		step, from = -1, n
	default:
		return false
	}
	if from < 0 && step < 0 {
		from = n
	}
	for i, j := 0, from; i < n; i++ {
		j = ((j+step)%n + n) % n
		if cx.Child(j).FocusFirst() {
			break
		}
	}
	return true
}

// Dropdown is the M3 exposed dropdown menu: a field showing the chosen
// option that opens a menu of all of them below it. Space, Enter or Down
// opens it; in the menu the arrows move, Enter picks and Escape closes.
type Dropdown[T comparable] struct {
	Kind       FieldKind
	Label      string
	Value      T
	Options    []Option[T]
	OnChange   func(T)
	Leading    icons.Icon
	Supporting string
	Error      string
	Width      float32
	Disabled   bool
}

// NewElement implements ui.Node.
func (Dropdown[T]) NewElement() ui.Element { return &selectElem[T]{} }

// SelectRow is a list row that picks a value: the headline, and at its
// end the chosen option and an arrow. A click opens the menu of options
// under its end.
//
// Extension: M3 has no settings rows: it is an M3 list item that opens
// an M3 menu.
type SelectRow[T comparable] struct {
	Headline, Supporting string
	Leading              icons.Icon
	Value                T
	Options              []Option[T]
	OnChange             func(T)
	Disabled             bool
}

// NewElement implements ui.Node.
func (SelectRow[T]) NewElement() ui.Element { return &selectElem[T]{} }

// selectElem holds whether the menu of a Dropdown or SelectRow is open.
type selectElem[T comparable] struct {
	ui.PassThrough
	open     bool
	disabled bool
}

func (e *selectElem[T]) Update(cx *ui.Ctx, n ui.Node) {
	t := theme.Of(cx)
	var (
		value    T
		options  []Option[T]
		onChange func(T)
		label    string
	)
	switch d := n.(type) {
	case Dropdown[T]:
		value, options, onChange, label, e.disabled = d.Value, d.Options, d.OnChange, d.Label, d.Disabled
	case SelectRow[T]:
		value, options, onChange, label, e.disabled = d.Value, d.Options, d.OnChange, d.Headline, d.Disabled
	}
	if e.disabled {
		e.open = false
	}
	shown := ""
	items := make([]menuItem, len(options))
	for i, o := range options {
		sel := o.Value == value
		if sel {
			shown = o.Label
		}
		items[i] = menuItem{label: o.Label, icon: o.Icon, selected: sel, disable: o.Disabled, onClick: func() {
			e.open = false
			if onChange != nil {
				onChange(o.Value)
			}
		}}
	}
	toggle := func() { e.open = !e.open }
	arrow := icons.ArrowDropDown
	if e.open {
		arrow = icons.ArrowDropUp
	}
	sem := ui.Semantics{Role: ui.RoleComboBox, Label: label, Value: shown, Disabled: e.disabled}
	var anchor, below ui.Node
	popup := ui.Popup{Open: e.open, Content: menu(t, items), Exit: menuExit, OnDismiss: func() { e.open = false }}
	switch d := n.(type) {
	case Dropdown[T]:
		support, color := d.Supporting, t.Colors.OnSurfaceVariant
		if d.Error != "" {
			support, color = d.Error, t.Colors.Error
		}
		sem.Description = support
		anchor = ui.Clickable{OnClick: toggle, Disabled: d.Disabled, Content: func(s ui.Interaction) ui.Node {
			return TextField{Kind: d.Kind, Label: d.Label, Leading: d.Leading, Trailing: arrow, Width: d.Width,
				Error: d.Error, Disabled: d.Disabled, display: true, shown: shown, active: s.Focused || e.open}
		}}
		if support != "" {
			below = ui.Pad(ui.Insets{Top: 4, Left: 16, Right: 16}, ui.Describe(ui.Semantics{Hidden: true},
				Text{Text: support, Style: BodySmall, Color: enabledColor(t, color, d.Disabled)}))
		}
		popup.MatchWidth = true
	case SelectRow[T]:
		sem.Description = d.Supporting
		trail := ui.Row(Text{Text: shown, Style: LabelSmall, Color: enabledColor(t, t.Colors.OnSurfaceVariant, d.Disabled), MaxLines: 1},
			Icon{Icon: arrow, Color: enabledColor(t, t.Colors.OnSurfaceVariant, d.Disabled)})
		trail.Cross, trail.Gap = ui.CrossCenter, 4
		anchor = ui.Clickable{OnClick: toggle, Disabled: d.Disabled, Content: func(s ui.Interaction) ui.Node {
			return listRow(t, s, rowSpec{lead: d.Leading, head: d.Headline, sup: d.Supporting, trailing: trail,
				clickable: true, disabled: d.Disabled})
		}}
		popup.AlignEnd = true
	}
	popup.Child = ui.Describe(sem, anchor)
	if below == nil {
		cx.SetChildren(popup)
		return
	}
	col := ui.Column(popup, below)
	cx.SetChildren(col)
}

// Event opens the menu with Down from the field.
func (e *selectElem[T]) Event(cx *ui.Ctx, ev ui.Event) bool {
	k, ok := ev.(ui.KeyEvent)
	if !ok || e.open || e.disabled || !k.Pressed || k.Key != key.Down || !k.Has(0) {
		return false
	}
	e.open = true
	cx.Rebuild()
	return true
}
