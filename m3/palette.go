package m3

import (
	"slices"
	"strings"
	"time"

	"github.com/mago-ui/mago/m3/icons"
	"github.com/mago-ui/mago/paint"
	"github.com/mago-ui/mago/theme"
	"github.com/mago-ui/mago/ui"
	"github.com/mago-ui/mago/ui/key"
)

// PaletteItem is an entry of a CommandPalette: a connection to open, a
// command to run.
type PaletteItem struct {
	Title    string
	Detail   string // a second line: a path, an address
	Keywords string // more words search finds it by
	Icon     icons.Icon
	// IconColor is OnSurfaceVariant unless set.
	IconColor paint.Color
	Shortcut  string // shown at the end: "Ctrl+N"
	// Keys, when Shortcut is empty, are shown at the end as the platform
	// writes them: "⌘N" on macOS, "Ctrl+N" elsewhere.
	Keys     ui.Shortcut
	Disabled bool
	OnRun    func()
	OnAlt    func() // a second action, on Alt+Enter: open properties
}

// CommandPalette finds and runs things by typing: the M3 search view
// over the window, docked at the top of a medium or larger window and
// full screen in a compact one. Typing filters Items, best matches
// first; a query that starts with CommandPrefix (">" by default) looks
// through Commands instead. The arrows move through the results with
// the focus in the field, Enter runs the active one and Alt+Enter its
// second action, closing the palette first (OnDismiss); Escape, the
// back arrow or a press outside closes it. It opens with an empty query.
// Open it from a window-wide ui.Shortcuts.
//
// Extension: M3 has no command palette: it is the M3 search view with M3
// list rows.
type CommandPalette struct {
	Open          bool
	Placeholder   string
	Items         []PaletteItem
	Commands      []PaletteItem
	CommandPrefix string
	OnDismiss     func()
	EmptyText     string // "Nothing found" by default
	BackLabel     string // names the back arrow; "Back" by default
	// Anchor, if set, is shown in place (a SearchBar that opens the
	// palette), and the palette grows out of it and shrinks back into
	// it: M3's container transform from search bar to search view.
	Anchor ui.Node
}

// NewElement implements ui.Node.
func (CommandPalette) NewElement() ui.Element { return &paletteElem{} }

type paletteElem struct {
	ui.PassThrough
	query    string
	active   int
	wasOpen  bool
	scroller ui.ListScroller
}

// paletteScore ranks how well item matches the words: -1 when one is
// missing. A word at the start of the title counts most, then at the
// start of a word in it, then anywhere in it, then in the rest.
func paletteScore(words []string, it PaletteItem) int {
	title := strings.ToLower(it.Title)
	rest := strings.ToLower(it.Detail + " " + it.Keywords)
	score := 0
	for _, w := range words {
		switch i := strings.Index(title, w); {
		case i == 0:
			score += 4
		case i > 0 && strings.ContainsAny(title[i-1:i], " -_./›·:«"):
			score += 3
		case i > 0:
			score += 2
		case strings.Contains(rest, w):
			score++
		default:
			return -1
		}
	}
	return score
}

// results returns the items that match the query, best first, keeping
// the given order among equals.
func (e *paletteElem) results(p CommandPalette) []PaletteItem {
	items, q := p.Items, e.query
	prefix := orText(p.CommandPrefix, ">")
	if len(p.Commands) > 0 && strings.HasPrefix(q, prefix) {
		items, q = p.Commands, strings.TrimPrefix(q, prefix)
	}
	words := strings.Fields(strings.ToLower(q))
	type scored struct {
		it    PaletteItem
		score int
	}
	var out []scored
	for _, it := range items {
		if s := paletteScore(words, it); s >= 0 {
			out = append(out, scored{it, s})
		}
	}
	slices.SortStableFunc(out, func(a, b scored) int { return b.score - a.score })
	res := make([]PaletteItem, len(out))
	for i, s := range out {
		res[i] = s.it
	}
	return res
}

func (e *paletteElem) Update(cx *ui.Ctx, n ui.Node) {
	p := n.(CommandPalette)
	t := theme.Of(cx)
	c := &t.Colors
	if p.Open && !e.wasOpen {
		e.query, e.active = "", 0
	}
	e.wasOpen = p.Open
	items := e.results(p)
	rows := make([]searchRow, len(items))
	for i, it := range items {
		rows[i] = searchRow{title: it.Title, detail: it.Detail, trailing: keysLabel(cx, it.Shortcut, it.Keys), icon: it.Icon,
			iconColor: it.IconColor, disabled: it.Disabled}
	}
	// Keep the active row on an enabled result.
	e.active = min(e.active, len(rows)-1)
	if e.active >= 0 && rows[e.active].disabled {
		e.active = slices.IndexFunc(rows, func(r searchRow) bool { return !r.disabled })
	}
	if e.active < 0 && len(rows) > 0 {
		e.active = slices.IndexFunc(rows, func(r searchRow) bool { return !r.disabled })
	}
	setActive := func(i int) {
		e.active = i
		e.scroller.Reveal(i)
		cx.Rebuild()
	}
	run := func(i int, alt bool) {
		if i < 0 || i >= len(items) || items[i].Disabled {
			return
		}
		f := items[i].OnRun
		if alt {
			f = items[i].OnAlt
		}
		if f == nil {
			return
		}
		if p.OnDismiss != nil {
			p.OnDismiss()
		}
		f()
		cx.Changed()
	}

	ws := cx.WindowSize()
	compact := ClassOf(ws.W) == Compact

	// The header: an icon (or the back arrow), the bare input, clear.
	var lead ui.Node = ui.Box{Width: 48, Height: 48, Align: ui.Center, Child: Icon{Icon: icons.Search, Color: c.OnSurface}}
	if compact {
		lead = IconButton{Icon: icons.ArrowBack, Label: word(cx, p.BackLabel, "Back", "Назад"), OnClick: p.OnDismiss}
	}
	input := ui.TextInput{Value: &e.query, Style: t.Type.BodyLarge, Color: c.OnSurface, CaretColor: c.Primary,
		SelectionColor: c.Primary.WithAlpha(0.3),
		OnChange:       func(string) { e.active = 0; e.scroller.Reveal(0) },
		OnKey: func(k ui.KeyEvent) bool {
			switch {
			case k.Key == key.Enter || k.Key == key.NumpadEnter:
				if k.Has(0) || k.Has(key.ModAlt) {
					run(e.active, k.Has(key.ModAlt))
					return true
				}
			case k.Key == key.Escape && k.Has(0):
				if p.OnDismiss != nil {
					p.OnDismiss()
				}
				return true
			}
			return searchKeys(k, rows, e.active, setActive)
		}}
	// Keys keep the input's element (and the focus) when the
	// placeholder goes.
	field := ui.Stack{Align: ui.CenterStart, Children: []ui.Node{
		ui.Key("hint", ui.If(e.query == "", ui.Describe(ui.Semantics{Hidden: true},
			Text{Text: p.Placeholder, Style: BodyLarge, Color: c.OnSurfaceVariant, MaxLines: 1}))),
		ui.Key("input", ui.Describe(ui.Semantics{Label: p.Placeholder}, input)),
	}}
	head := []ui.Node{lead, ui.Expanded(ui.AutoFocus{Child: field})}
	if e.query != "" {
		head = append(head, IconButton{Icon: icons.Close, Label: word(cx, "", "Clear", "Очистить"), OnClick: func() { e.query = "" }})
	}
	header := ui.Row(head...)
	header.Cross, header.Gap = ui.CrossCenter, 4

	list := searchList{rows: rows, active: e.active, onActive: setActive, scroller: &e.scroller, label: p.Placeholder,
		t: t, flat: true, onChoose: func(i int) { run(i, false) }}
	// The header is 56 dp docked, 72 full screen.
	headH := float32(56)
	rh := searchRowHeight(t)
	listH := min(float32(max(len(rows), 1))*rh, 8*rh)
	if compact {
		headH = 72
		listH = max(ws.H-headH-1, 0)
	}
	var results ui.Node = ui.Box{Height: listH, Child: list.node()}
	if len(rows) == 0 {
		results = ui.Box{Width: ui.Inf, Height: min(listH, 2*rh), Align: ui.Center,
			Child: Text{Text: word(cx, p.EmptyText, "Nothing found", "Ничего не найдено"), Style: BodyMedium, Color: c.OnSurfaceVariant}}
	}
	col := ui.Column(ui.Box{Height: headH, Padding: ui.Insets{Left: 4, Right: 4}, Align: ui.CenterStart, Child: header},
		Divider{}, results)
	col.Cross = ui.Stretch

	var view ui.Node
	place := func(win, s ui.Size, _ paint.Rect) paint.Point {
		return paint.Pt((win.W-s.W)/2, max(min(win.H*0.12, 96), 16))
	}
	if compact {
		// Full screen.
		view = ui.Box{Width: ws.W, Height: ws.H, Color: c.SurfaceContainerHigh, Child: col}
		place = func(ui.Size, ui.Size, paint.Rect) paint.Point { return paint.Point{} }
	} else {
		// Docked: 360 to 720 wide, the M3 docked search view.
		view = surface{radius: t.Shape.ExtraLarge, color: c.SurfaceContainerHigh, level: 3, shadow: c.Shadow,
			child: ui.Box{Width: min(720, max(ws.W-96, 360)), Padding: ui.Insets{Bottom: 12}, Clip: true,
				Radius: t.Shape.ExtraLarge, Child: col}}
	}
	content := appear{dur: 150 * time.Millisecond, child: group{sem: ui.Semantics{Role: ui.RoleDialog, Label: p.Placeholder}, child: view}}
	var transform time.Duration
	if p.Anchor != nil {
		transform = containerTransform
	}
	cx.SetChildren(ui.Popup{Open: p.Open, Modal: true, Scrim: c.Scrim.WithAlpha(0.32), Place: place,
		Child: p.Anchor, Exit: dialogExit, Transform: transform,
		OnDismiss: p.OnDismiss, Content: content})
}
