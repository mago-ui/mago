package m3

import (
	"time"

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
	sub               []menuItem // a submenu, opening beside the item
}

// menu builds the M3 menu of items: the popup content of dropdowns. The
// selected item takes the focus when it opens.
func menu(t *theme.Theme, items []menuItem) ui.Node { return menuList{specs: items, t: t} }

// menuList lays out menu items one under another, all as wide as the
// widest (and at least the width asked for: a dropdown's), on the menu
// container. Up and Down move the focus between them; an item with a
// submenu opens it on a click, on the pointer resting on it, or with the
// arrow toward its side.
type menuList struct {
	specs []menuItem
	t     *theme.Theme
	// close, for a submenu, closes it: Left (Right in a right-to-left
	// locale) does.
	close func()
}

func (menuList) NewElement() ui.Element { return &menuElem{open: -1, refocus: -1, revealed: -1} }

type menuElem struct {
	n       menuList
	mounted bool
	open    int   // the item whose submenu is open, -1 for none
	refocus int   // the item to focus once its submenu closed, -1 for none
	focusIn bool  // move the focus into the open submenu (opened by a key)
	kid     []int // the child of each item
	// A menu taller than the window scrolls: by offset, over items
	// extent tall in a view of height view.
	offset, extent, view float32
	revealed             int // the child last scrolled into view as it took the focus
}

const menuPad = 8

func (e *menuElem) Update(cx *ui.Ctx, n ui.Node) {
	e.n = n.(menuList)
	t := e.n.t
	c := &t.Colors
	rtl := ui.LocaleOf(cx).RTL
	icon := false
	for _, it := range e.n.specs {
		icon = icon || !it.icon.IsZero()
	}
	if e.open >= len(e.n.specs) {
		e.open = -1
	}
	var kids []ui.Node
	focus := 0
	e.kid = e.kid[:0]
	for i, it := range e.n.specs {
		if it.divider && i > 0 {
			kids = append(kids, ui.Pad(ui.Insets{Top: 8, Bottom: 8}, Divider{}))
		}
		if it.selected {
			focus = len(kids)
		}
		e.kid = append(e.kid, len(kids))
		click := it.onClick
		if it.sub != nil {
			click = func() {
				if e.open == i {
					e.open = -1
				} else {
					e.open, e.focusIn = i, true
				}
				cx.Rebuild()
			}
		}
		row := ui.Describe(ui.Semantics{Role: ui.RoleMenuItem, Selected: it.selected, Disabled: it.disable},
			ui.Clickable{OnClick: click, Disabled: it.disable, Content: func(s ui.Interaction) ui.Node {
				// Only dropdowns (M3 select) mark an item selected: their
				// token fills it with surface-container-highest.
				var bg paint.Color
				if it.selected || it.sub != nil && e.open == i {
					bg = c.SurfaceContainerHighest
				}
				fg := enabledColor(t, c.OnSurface, it.disable)
				var row []ui.Node
				switch {
				case !it.icon.IsZero():
					row = append(row, Icon{Icon: it.icon, Color: enabledColor(t, c.OnSurfaceVariant, it.disable)})
				case icon: // line the labels up with the items that have icons
					row = append(row, ui.Box{Width: 24, Height: 24})
				}
				row = append(row, ui.Expanded(Text{Text: it.label, Style: LabelLarge, Color: fg, MaxLines: 1}))
				if it.trailing != "" {
					row = append(row, Text{Text: it.trailing, Style: LabelLarge, Color: enabledColor(t, c.OnSurfaceVariant, it.disable)})
				}
				if it.sub != nil {
					arrow := icons.ChevronRight
					if rtl {
						arrow = icons.ChevronLeft
					}
					row = append(row, Icon{Icon: arrow, Color: enabledColor(t, c.OnSurfaceVariant, it.disable)})
				}
				r := ui.Row(row...)
				r.Gap, r.Cross = 12, ui.CrossCenter
				return surface{color: bg, content: c.OnSurface, state: s, opacity: t.State, disabled: it.disable,
					child: ui.Box{Width: ui.Inf, Height: dense(t, 48), Padding: ui.Symmetric(12, 0), Align: ui.CenterStart, Child: r}}
			}})
		if it.sub == nil {
			kids = append(kids, row)
			continue
		}
		closeSub := func() {
			if e.open == i {
				e.open, e.refocus = -1, i
				cx.Rebuild()
			}
		}
		kids = append(kids, ui.Popup{Open: e.open == i && !it.disable, Child: row, OnDismiss: closeSub, Exit: menuExit,
			Content: appear{dur: 100 * time.Millisecond, child: menuList{specs: it.sub, t: t, close: closeSub}},
			Place: func(win, s ui.Size, a paint.Rect) paint.Point {
				x := a.X1 // beside the item, the first items level
				if rtl {
					x = a.X0 - s.W
				}
				if x+s.W > win.W || x < 0 {
					x = a.X0 - s.W
					if rtl {
						x = a.X1
					}
				}
				y := a.Y0 - menuPad
				return paint.Pt(max(min(x, win.W-s.W), 0), max(min(y, win.H-s.H), 0))
			}})
	}
	cx.SetChildren(kids...)
	switch {
	case !e.mounted && cx.Len() > 0:
		// A menu takes the focus as it opens; a submenu only when a key
		// opened it (the pointer resting on its item leaves the focus).
		e.mounted = true
		if e.n.close == nil && !cx.Child(min(focus, cx.Len()-1)).FocusFirst() {
			cx.FocusFirst()
		}
	case e.focusIn && e.open >= 0 && e.open < len(e.kid):
		e.focusIn = false
		if p := cx.Child(e.kid[e.open]); p.Len() > 1 {
			p.Child(1).FocusFirst()
		}
	case e.refocus >= 0 && e.refocus < len(e.kid):
		cx.Child(e.kid[e.refocus]).FocusFirst()
		e.refocus = -1
	}
}

// menuMargin keeps a menu that fills the window's height off its edges.
const menuMargin = 8

func (e *menuElem) Layout(cx *ui.Ctx, c ui.Constraints) ui.Size {
	w := max(c.Min.W, 112)
	for i := range cx.Len() {
		// Unbounded, items take their natural width.
		w = max(w, cx.Child(i).Layout(ui.Loose(ui.Size{W: ui.Inf, H: ui.Inf})).W)
	}
	w = min(w, c.Max.W)
	heights := make([]float32, cx.Len())
	e.extent = 2 * menuPad
	for i := range cx.Len() {
		heights[i] = cx.Child(i).Layout(ui.Constraints{Min: ui.Size{W: w}, Max: ui.Size{W: w, H: ui.Inf}}).H
		e.extent += heights[i]
	}
	e.view = e.extent
	if c.Max.H < ui.Inf {
		e.view = min(e.extent, max(c.Max.H-2*menuMargin, 2*menuPad+48))
	}
	// The item that just took the focus comes into view.
	focused, top := -1, float32(menuPad)
	for i := range cx.Len() {
		if cx.Child(i).FocusWithin() {
			focused = i
			break
		}
		top += heights[i]
	}
	if focused >= 0 && focused != e.revealed {
		switch bottom := top + heights[focused]; {
		case top-menuPad < e.offset:
			e.offset = top - menuPad
		case bottom+menuPad > e.offset+e.view:
			e.offset = bottom + menuPad - e.view
		}
	}
	e.revealed = focused
	e.offset = min(max(e.offset, 0), e.extent-e.view)
	y := menuPad - e.offset
	for i := range cx.Len() {
		cx.Child(i).Place(paint.Pt(0, y))
		y += heights[i]
	}
	cx.SetClip(e.extent > e.view)
	return c.Constrain(ui.Size{W: w, H: e.view})
}

func (e *menuElem) Paint(cx *ui.Ctx, l *paint.List) {
	c := &e.n.t.Colors
	sz := cx.Size()
	rr := paint.RoundRect(paint.XYWH(0, 0, sz.W, sz.H), e.n.t.Shape.ExtraSmall)
	elevation(l, rr, 2, c.Shadow)
	l.FillRRect(rr, paint.Solid(c.SurfaceContainer))
	if e.extent <= e.view {
		cx.PaintChildren(l)
		return
	}
	l.PushClipRRect(rr)
	cx.PaintChildren(l)
	l.Pop()
	// Where the view is, as ui.Scroll shows it.
	length := max(e.view*e.view/e.extent, 24)
	at := (e.view - length) * e.offset / (e.extent - e.view)
	l.FillRRect(paint.RoundRect(paint.XYWH(sz.W-6, at, 4, length), 2), paint.Solid(c.OnSurfaceVariant.WithAlpha(0.5)))
}

// Semantics implements ui.Semanticer.
func (e *menuElem) Semantics(*ui.Ctx) ui.Semantics { return ui.Semantics{Role: ui.RoleMenu} }

// item returns the item at a point of the menu, -1 for none.
func (e *menuElem) item(cx *ui.Ctx, p paint.Point) int {
	if p.X < 0 || p.X >= cx.Size().W {
		return -1
	}
	for i, k := range e.kid {
		c := cx.Child(k)
		if y := c.Pos().Y; p.Y >= y && p.Y < y+c.Size().H {
			return i
		}
	}
	return -1
}

// Event moves the focus with Up, Down, Home and End, skipping disabled
// items and wrapping around; opens and closes submenus with the arrows
// across, and as the pointer rests on items.
func (e *menuElem) Event(cx *ui.Ctx, ev ui.Event) bool {
	if s, ok := ev.(ui.ScrollEvent); ok {
		old := e.offset
		e.offset = min(max(e.offset+s.Delta.Y, 0), max(e.extent-e.view, 0))
		if e.offset == old {
			return false
		}
		cx.Relayout()
		return true
	}
	if p, ok := ev.(ui.PointerEvent); ok {
		if p.Kind != ui.PointerMove {
			return false
		}
		i := e.item(cx, p.Pos)
		if i < 0 || i == e.open {
			return false
		}
		switch {
		case e.n.specs[i].sub != nil && !e.n.specs[i].disable:
			e.open = i
		case e.open >= 0:
			e.open = -1
		default:
			return false
		}
		cx.Rebuild()
		return false
	}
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
	into, out := key.Right, key.Left
	if ui.LocaleOf(cx).RTL {
		into, out = out, into
	}
	switch k.Key {
	case into:
		for i, kid := range e.kid {
			if kid == cur && e.n.specs[i].sub != nil && !e.n.specs[i].disable && e.open != i {
				e.open, e.focusIn = i, true
				cx.Rebuild()
				return true
			}
		}
		return false
	case out:
		if e.n.close == nil {
			return false // a top menu: the menu bar goes to the next menu
		}
		e.n.close()
		return true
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
	popup := ui.Popup{Open: e.open, Beside: true, Content: menu(t, items), Exit: menuExit, OnDismiss: func() { e.open = false }}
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
