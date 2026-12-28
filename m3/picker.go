package m3

import (
	"strings"
	"time"

	"github.com/mago-ui/mago/m3/icons"
	"github.com/mago-ui/mago/paint"
	"github.com/mago-ui/mago/theme"
	"github.com/mago-ui/mago/ui"
	"github.com/mago-ui/mago/ui/key"
)

// matches reports whether every word of query is in one of the texts,
// ignoring case.
func matches(query string, texts ...string) bool {
	all := strings.ToLower(strings.Join(texts, " "))
	for _, w := range strings.Fields(strings.ToLower(query)) {
		if !strings.Contains(all, w) {
			return false
		}
	}
	return true
}

// searchRow is a row of a search list.
type searchRow struct {
	title, detail, trailing string
	icon                    icons.Icon
	iconColor               paint.Color
	disabled                bool
}

// searchList shows the rows that match a search, one of them active.
// The rows take no focus: the search field keeps it, and its arrows move
// the active row (searchKeys). Pickers and the command palette use it.
type searchList struct {
	rows     []searchRow
	active   int
	onActive func(i int) // a click
	onChoose func(i int) // a double click
	scroller *ui.ListScroller
	label    string
	t        *theme.Theme
	// flat draws M3 list rows, the active one tinted across the full
	// width; otherwise rows are inset with rounded corners.
	flat bool
}

// searchRowHeight is the height of a search list's rows.
func searchRowHeight(t *theme.Theme) float32 { return dense(t, 56) }

func (l searchList) node() ui.Node {
	return ui.Describe(ui.Semantics{Label: l.label}, ui.List{Count: len(l.rows), ItemHeight: searchRowHeight(l.t),
		Scroller: l.scroller, BarColor: l.t.Colors.OnSurfaceVariant.WithAlpha(0.4),
		Item: func(i int) ui.Node { return searchRowNode{l: l, i: i} }})
}

// searchKeys moves the active row of n rows with the arrows, Page Up and
// Page Down, skipping disabled ones, and reports whether the key was
// one of those.
func searchKeys(e ui.KeyEvent, rows []searchRow, active int, set func(int)) bool {
	if !e.Has(0) || len(rows) == 0 {
		return false
	}
	step := 0
	switch e.Key {
	case key.Down:
		step = 1
	case key.Up:
		step = -1
	case key.PageDown:
		step = 7
	case key.PageUp:
		step = -7
	default:
		return false
	}
	i := min(max(active+step, 0), len(rows)-1)
	dir := 1
	if step < 0 {
		dir = -1
	}
	for j := i; j >= 0 && j < len(rows); j += dir {
		if !rows[j].disabled {
			set(j)
			return true
		}
	}
	return true
}

type searchRowNode struct {
	l searchList
	i int
}

func (searchRowNode) NewElement() ui.Element { return &searchRowElem{} }

type searchRowElem struct {
	ui.PassThrough
	n searchRowNode
}

func (e *searchRowElem) Update(cx *ui.Ctx, n ui.Node) {
	e.n = n.(searchRowNode)
	r, t := e.n.l.rows[e.n.i], e.n.l.t
	c := &t.Colors
	var kids []ui.Node
	if !r.icon.IsZero() {
		col := r.iconColor
		if col == 0 || r.disabled {
			col = enabledColor(t, c.OnSurfaceVariant, r.disabled)
		}
		kids = append(kids, Icon{Icon: r.icon, Size: 20, Color: col})
	}
	texts := []ui.Node{Text{Text: r.title, Style: BodyLarge, Color: enabledColor(t, c.OnSurface, r.disabled), MaxLines: 1}}
	if r.detail != "" {
		texts = append(texts, Text{Text: r.detail, Style: BodySmall, Color: enabledColor(t, c.OnSurfaceVariant, r.disabled), MaxLines: 1})
	}
	kids = append(kids, ui.Expanded(ui.Column(texts...)))
	if r.trailing != "" {
		kids = append(kids, Text{Text: r.trailing, Style: LabelLarge, Color: c.OnSurfaceVariant})
	}
	row := ui.Row(kids...)
	row.Gap, row.Cross = 16, ui.CrossCenter
	pad := ui.Symmetric(24, 0)
	if e.n.l.flat {
		pad = ui.Insets{Left: 16, Right: 24}
	}
	cx.SetChildren(ui.Box{Width: ui.Inf, Height: searchRowHeight(t), Padding: pad, Align: ui.CenterStart, Child: row})
	cx.Redraw()
}

func (e *searchRowElem) Paint(cx *ui.Ctx, l *paint.List) {
	c := &e.n.l.t.Colors
	sz := cx.Size()
	bg := paint.RoundRect(paint.XYWH(8, 2, sz.W-16, sz.H-4), 12)
	if e.n.l.flat {
		bg = paint.RoundRect(paint.XYWH(0, 0, sz.W, sz.H), 0)
	}
	if e.n.i == e.n.l.active {
		l.FillRRect(bg, paint.Solid(c.SecondaryContainer))
	}
	if cx.Hovered() && !e.n.l.rows[e.n.i].disabled {
		l.FillRRect(bg, paint.Solid(c.OnSurface.WithAlpha(e.n.l.t.State.Hover)))
	}
	cx.PaintChildren(l)
}

func (e *searchRowElem) Event(cx *ui.Ctx, ev ui.Event) bool {
	p, ok := ev.(ui.PointerEvent)
	if !ok {
		return false
	}
	switch p.Kind {
	case ui.PointerEnter, ui.PointerLeave:
		cx.Redraw()
	case ui.PointerPress:
		if p.Button != ui.ButtonLeft || e.n.l.rows[e.n.i].disabled {
			return false
		}
		if e.n.l.onActive != nil {
			e.n.l.onActive(e.n.i)
		}
		if p.Clicks == 2 && e.n.l.onChoose != nil {
			e.n.l.onChoose(e.n.i)
		}
		return true
	}
	return false
}

// Semantics implements ui.Semanticer.
func (e *searchRowElem) Semantics(*ui.Ctx) ui.Semantics {
	r := e.n.l.rows[e.n.i]
	return ui.Semantics{Role: ui.RoleListItem, Label: r.title, Description: r.detail, Merge: true,
		Selected: e.n.i == e.n.l.active, Disabled: r.disabled,
		OnActivate: func() {
			if e.n.l.onChoose != nil {
				e.n.l.onChoose(e.n.i)
			}
		}}
}

// PickItem is a choice of a PickerDialog.
type PickItem[K comparable] struct {
	Key       K
	Title     string
	Detail    string // a second line: a path, an address
	Icon      icons.Icon
	IconColor paint.Color
	Disabled  bool
}

// PickerDialog picks one of many items, as moving a connection to a
// folder does: a modal dialog with a search field that filters the
// items by title and detail as one types, every word counting. The
// arrows move through the items with the focus in the search field;
// Enter, a double click or the confirm button calls OnPick with the
// active item; Escape (after it clears the search), the cancel button or
// a press outside calls OnDismiss. It opens with Selected active. Labels
// of the buttons and the empty list follow the language of the interface.
//
// Extension: M3 has no picker dialog: it is the M3 simple dialog with a
// text field and a list.
type PickerDialog[K comparable] struct {
	Open         bool
	Title        string
	Items        []PickItem[K]
	Selected     K
	Placeholder  string
	ConfirmLabel string // "Choose" by default
	CancelLabel  string // "Cancel" by default
	EmptyText    string // "Nothing found" by default
	Note         string // a hint at the bottom
	OnPick       func(K)
	OnDismiss    func()
}

// NewElement implements ui.Node.
func (PickerDialog[K]) NewElement() ui.Element { return &pickerElem[K]{} }

type pickerElem[K comparable] struct {
	ui.PassThrough
	query    string
	active   K
	has      bool // active is set
	wasOpen  bool
	scroller ui.ListScroller
}

func orText(s, def string) string {
	if s == "" {
		return def
	}
	return s
}

func (e *pickerElem[K]) Update(cx *ui.Ctx, n ui.Node) {
	p := n.(PickerDialog[K])
	t := theme.Of(cx)
	c := &t.Colors
	opening := p.Open && !e.wasOpen
	if opening {
		e.query, e.active, e.has = "", p.Selected, true
	}
	e.wasOpen = p.Open
	// The items that match, and the active one among them.
	var keys []K
	var rows []searchRow
	active := -1
	for _, it := range p.Items {
		if !matches(e.query, it.Title, it.Detail) {
			continue
		}
		if e.has && it.Key == e.active && !it.Disabled {
			active = len(rows)
		}
		keys = append(keys, it.Key)
		rows = append(rows, searchRow{title: it.Title, detail: it.Detail, icon: it.Icon, iconColor: it.IconColor, disabled: it.Disabled})
	}
	if active < 0 {
		for i, r := range rows {
			if !r.disabled {
				active = i
				break
			}
		}
	}
	e.has = active >= 0
	if e.has {
		e.active = keys[active]
		if opening {
			e.scroller.Reveal(active) // the current choice in view
		}
	}
	setActive := func(i int) {
		e.active, e.has = keys[i], true
		e.scroller.Reveal(i)
		cx.Rebuild()
	}
	pick := func() {
		if e.has && p.OnPick != nil {
			p.OnPick(e.active)
			cx.Changed()
		}
	}
	list := searchList{rows: rows, active: active, onActive: setActive, scroller: &e.scroller, label: p.Title, t: t,
		flat: true, onChoose: func(i int) { setActive(i); pick() }}

	// An M3 dialog: the headline, the content between dividers when it
	// scrolls, text buttons at the bottom end.
	headline := ui.Describe(ui.Semantics{Role: ui.RoleHeading}, Text{Text: p.Title, Style: HeadlineSmall, Color: c.OnSurface})
	actions := ui.Row(
		Button{Kind: TextButton, Label: word(cx, p.CancelLabel, "Cancel", "Отмена"), OnClick: p.OnDismiss},
		Button{Kind: TextButton, Label: word(cx, p.ConfirmLabel, "Choose", "Выбрать"), OnClick: pick, Disabled: !e.has},
	)
	actions.Gap, actions.Main = 8, ui.MainEnd
	search := ui.AutoFocus{Child: TextField{Kind: OutlinedField, Value: &e.query, Placeholder: p.Placeholder,
		Leading: icons.Search, Width: ui.Inf,
		OnChange: func(string) { e.scroller.Reveal(0) },
		OnKey: func(k ui.KeyEvent) bool {
			if k.Has(0) && (k.Key == key.Enter || k.Key == key.NumpadEnter) {
				pick()
				return true
			}
			return searchKeys(k, rows, active, setActive)
		}}}
	// The list takes what the window leaves: up to six and a half rows.
	rest := float32(300) // the headline, the field, the note and the actions
	if p.Note == "" {
		rest -= 44
	}
	rh := searchRowHeight(t)
	h := min(float32(max(len(rows), 1))*rh, 6.5*rh, max(cx.WindowSize().H-48-rest, 2*rh))
	var body ui.Node = ui.Box{Height: h, Child: list.node()}
	if len(rows) == 0 {
		body = ui.Box{Width: ui.Inf, Height: h, Align: ui.Center,
			Child: Text{Text: word(cx, p.EmptyText, "Nothing found", "Ничего не найдено"), Style: BodyMedium, Color: c.OnSurfaceVariant}}
	}
	kids := []ui.Node{
		ui.Pad(ui.Insets{Left: 24, Right: 24, Top: 24, Bottom: 16}, headline),
		ui.Pad(ui.Insets{Left: 24, Right: 24, Bottom: 16}, search),
		Divider{},
		body,
		Divider{},
	}
	if p.Note != "" {
		kids = append(kids, ui.Pad(ui.Insets{Left: 24, Right: 24, Top: 16},
			Text{Text: p.Note, Style: BodyMedium, Color: c.OnSurfaceVariant}))
	}
	kids = append(kids, ui.Box{Width: ui.Inf, Padding: ui.Insets{Left: 24, Right: 24, Top: 24, Bottom: 24}, Child: actions})
	col := ui.Column(kids...)
	col.Cross = ui.Stretch
	content := appear{dur: 150 * time.Millisecond, child: widthLimit{max: 560, margin: 48,
		child: group{sem: ui.Semantics{Role: ui.RoleDialog, Label: p.Title},
			child: surface{radius: t.Shape.ExtraLarge, color: c.SurfaceContainerHigh, level: 3, shadow: c.Shadow,
				child: ui.Box{Width: 480, Child: col}}}}}
	cx.SetChildren(ui.Popup{Open: p.Open, Modal: true, Scrim: c.Scrim.WithAlpha(0.32), Place: center, Exit: dialogExit,
		OnDismiss: p.OnDismiss, Content: content})
}
