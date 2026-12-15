package m3

import (
	"time"

	"github.com/mago-ui/mago/m3/icons"
	"github.com/mago-ui/mago/theme"
	"github.com/mago-ui/mago/ui"
	"github.com/mago-ui/mago/ui/key"
)

// SettingsRow is a setting: its row (a SwitchRow, a SelectRow, an
// EditRow, a ListItem with a Radio) and the words search finds it by.
type SettingsRow struct {
	Title    string
	Keywords string
	Row      ui.Node
}

// SettingsGroup is a titled card of settings rows on a page.
type SettingsGroup struct {
	Title, Description string
	Rows               []SettingsRow
}

// SettingsPage is a page of a SettingsDialog, with a tab at the bottom.
type SettingsPage struct {
	Title  string
	Icon   icons.Icon
	Groups []SettingsGroup
}

// SettingsDialog is the preferences of an application: a large modal
// sheet with the pages' tabs at the bottom, groups of settings on cards,
// and a search over all pages. The search button or Ctrl+F opens the
// search; rows whose title or keywords match every word typed show
// under their page and group, and Escape clears the search, then closes
// it. Escape, the close button or a press outside calls OnDismiss.
//
// Page is the page shown, with OnPage to keep it outside; without
// OnPage the dialog keeps it. Labels default to Russian.
type SettingsDialog struct {
	Open        bool
	Title       string
	Pages       []SettingsPage
	Page        int
	OnPage      func(int)
	OnDismiss   func()
	SearchLabel string // «Найти параметр» by default
	CloseLabel  string // «Закрыть» by default
	EmptyText   string // «Ничего не найдено» by default
}

// NewElement implements ui.Node.
func (SettingsDialog) NewElement() ui.Element { return &settingsElem{} }

type settingsElem struct {
	ui.PassThrough
	searching bool
	query     string
	page      int
	wasOpen   bool
}

func (e *settingsElem) Update(cx *ui.Ctx, n ui.Node) {
	d := n.(SettingsDialog)
	t := theme.Of(cx)
	c := &t.Colors
	if d.Open && !e.wasOpen {
		e.searching, e.query, e.page = false, "", d.Page
	}
	e.wasOpen = d.Open
	page := e.page
	if d.OnPage != nil {
		page = d.Page
	}
	page = min(max(page, 0), max(len(d.Pages)-1, 0))
	setPage := func(i int) {
		e.page = i
		if d.OnPage != nil {
			d.OnPage(i)
		}
	}
	searchLabel := orText(d.SearchLabel, "Найти параметр")
	toggleSearch := func() { e.searching, e.query = !e.searching, "" }

	// The header: search, the title or the search field, close.
	var middle ui.Node = Text{Text: d.Title, Style: TitleSmall, MaxLines: 1}
	if e.searching {
		middle = autofocus{child: SearchField{Value: &e.query, Placeholder: searchLabel, Width: ui.Inf}}
	}
	header := ui.Row(
		IconButton{Icon: icons.Search, Label: searchLabel, Toggle: true, Selected: e.searching, OnClick: toggleSearch},
		ui.Expanded(ui.Box{Align: ui.Center, Child: middle}),
		IconButton{Kind: TonalIcon, Icon: icons.Close, Label: orText(d.CloseLabel, "Закрыть"), OnClick: d.OnDismiss},
	)
	header.Cross, header.Gap = ui.CrossCenter, 8

	// The body: the page's groups, or what the search found.
	var groups []ui.Node
	var scrollKey any = page
	if e.searching && e.query != "" {
		scrollKey = "search"
		for _, p := range d.Pages {
			for _, g := range p.Groups {
				var rows []SettingsRow
				for _, r := range g.Rows {
					if matches(e.query, r.Title, r.Keywords, g.Title) {
						rows = append(rows, r)
					}
				}
				if len(rows) > 0 {
					groups = append(groups, settingsGroup(t, SettingsGroup{Title: p.Title + " · " + g.Title, Rows: rows}))
				}
			}
		}
	} else if len(d.Pages) > 0 {
		for _, g := range d.Pages[page].Groups {
			groups = append(groups, settingsGroup(t, g))
		}
	}
	var body ui.Node
	if len(groups) == 0 && e.searching && e.query != "" {
		body = EmptyState{Icon: icons.Search, Title: orText(d.EmptyText, "Ничего не найдено")}
	} else {
		col := ui.Column(groups...)
		col.Gap, col.Cross = 24, ui.Stretch
		body = ui.Key(scrollKey, ui.Scroll{Child: ui.Box{Width: ui.Inf, Padding: ui.Symmetric(32, 24), Child: col}})
	}

	kids := []ui.Node{ui.Box{Height: 56, Padding: ui.Symmetric(8, 0), Child: header}, ui.Expanded(body)}
	if !e.searching && len(d.Pages) > 1 {
		var tabs []ui.Node
		for i, p := range d.Pages {
			tabs = append(tabs, settingsTab(t, p, i == page, func() { setPage(i) }))
		}
		row := ui.Row(tabs...)
		row.Gap, row.Main = 4, ui.MainCenter
		kids = append(kids, Divider{}, group{sem: ui.Semantics{Role: ui.RoleTabList, Label: d.Title},
			child: ui.Box{Width: ui.Inf, Padding: ui.Symmetric(8, 4), Child: row}})
	}
	col := ui.Column(kids...)
	col.Cross = ui.Stretch

	ws := cx.WindowSize()
	box := ui.Box{Width: min(680, ws.W-48), Height: max(ws.H-64, 320), Child: col}
	// The key handler is the content's root: keys reach it even with
	// nothing focused in the dialog.
	onKey := func(k ui.KeyEvent) bool {
		sc := cx.Env().Behavior.Shortcut
		switch {
		case k.Has(sc) && k.Is('f', key.F):
			if !e.searching {
				toggleSearch()
			}
			return true
		case k.Has(0) && k.Key == key.Escape && e.searching:
			toggleSearch() // the field cleared the text on the Escape before
			return true
		}
		return false
	}
	content := keyHandler{onKey: onKey, child: appear{dur: 150 * time.Millisecond, child: group{
		sem:   ui.Semantics{Role: ui.RoleDialog, Label: d.Title},
		child: surface{radius: t.Shape.ExtraLarge, color: c.SurfaceContainer, level: 3, shadow: c.Shadow, child: box}}}}
	cx.SetChildren(ui.Popup{Open: d.Open, Modal: true, Scrim: c.Scrim.WithAlpha(0.32), Place: center,
		OnDismiss: d.OnDismiss, Content: content})
}

// settingsGroup draws a group: its title and description over a card
// of its rows.
func settingsGroup(t *theme.Theme, g SettingsGroup) ui.Node {
	c := &t.Colors
	var kids []ui.Node
	if g.Title != "" {
		kids = append(kids, Heading(g.Title, TitleSmall))
	}
	if g.Description != "" {
		kids = append(kids, Text{Text: g.Description, Style: BodyMedium, Color: c.OnSurfaceVariant})
	}
	var rows []ui.Node
	for i, r := range g.Rows {
		if i > 0 {
			rows = append(rows, Divider{})
		}
		rows = append(rows, r.Row)
	}
	card := ui.Column(rows...)
	card.Cross = ui.Stretch
	kids = append(kids, ui.Pad(ui.Insets{Top: 4}, surface{radius: t.Shape.Medium, color: c.SurfaceContainerLowest,
		level: 1, shadow: c.Shadow, child: ui.Box{Width: ui.Inf, Clip: true, Radius: t.Shape.Medium, Child: card}}))
	col := ui.Column(kids...)
	col.Gap, col.Cross = 4, ui.Stretch
	return col
}

// settingsTab is a page's tab: its icon over its title.
func settingsTab(t *theme.Theme, p SettingsPage, selected bool, click func()) ui.Node {
	c := &t.Colors
	return ui.Describe(ui.Semantics{Role: ui.RoleTab, Selected: selected}, ui.Clickable{OnClick: click, Content: func(s ui.Interaction) ui.Node {
		var bg = c.SurfaceContainer
		fg := c.OnSurfaceVariant
		if selected {
			bg, fg = c.SecondaryContainer, c.OnSecondaryContainer
		}
		col := ui.Column(Icon{Icon: p.Icon, Size: 18, Color: fg}, Text{Text: p.Title, Style: LabelMedium, Color: fg, MaxLines: 1})
		col.Gap, col.Cross = 2, ui.CrossCenter
		return surface{radius: t.Shape.Small, color: bg, content: fg, state: s, opacity: t.State, focus: c.Secondary,
			child: ui.Box{MinWidth: 96, Padding: ui.Symmetric(12, 6), Align: ui.Center, Child: col}}
	}})
}

// keyHandler gives the keys that reach it to onKey.
type keyHandler struct {
	child ui.Node
	onKey func(ui.KeyEvent) bool
}

func (keyHandler) NewElement() ui.Element { return &keyHandlerElem{} }

type keyHandlerElem struct {
	ui.PassThrough
	onKey func(ui.KeyEvent) bool
}

func (e *keyHandlerElem) Update(cx *ui.Ctx, n ui.Node) {
	k := n.(keyHandler)
	e.onKey = k.onKey
	cx.SetChildren(k.child)
}

func (e *keyHandlerElem) Event(cx *ui.Ctx, ev ui.Event) bool {
	k, ok := ev.(ui.KeyEvent)
	if !ok || !k.Pressed || e.onKey == nil || !e.onKey(k) {
		return false
	}
	cx.Changed()
	return true
}
