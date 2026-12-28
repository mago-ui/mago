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
// OnPage the dialog keeps it. Labels follow the language of the interface.
//
// Extension: M3 has no settings dialog: it is built from the M3 dialog,
// tabs, search and lists.
type SettingsDialog struct {
	Open        bool
	Title       string
	Pages       []SettingsPage
	Page        int
	OnPage      func(int)
	OnDismiss   func()
	SearchLabel string // "Find a setting" by default
	CloseLabel  string // "Close" by default
	EmptyText   string // "Nothing found" by default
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
	searchLabel := word(cx, d.SearchLabel, "Find a setting", "Найти параметр")
	toggleSearch := func() { e.searching, e.query = !e.searching, "" }

	ws := cx.WindowSize()
	compact := ClassOf(ws.W) == Compact

	// The header, as M3's full-screen dialogs have it: close at the
	// start, the title (or the search field), search at the end.
	var middle = ui.Describe(ui.Semantics{Role: ui.RoleHeading},
		Text{Text: d.Title, Style: TitleLarge, Color: c.OnSurface, MaxLines: 1})
	if e.searching {
		middle = ui.AutoFocus{Child: TextField{Kind: OutlinedField, Value: &e.query, Placeholder: searchLabel,
			Leading: icons.Search, Width: ui.Inf}}
	}
	header := ui.Row(
		IconButton{Icon: icons.Close, Label: word(cx, d.CloseLabel, "Close", "Закрыть"), OnClick: d.OnDismiss},
		ui.Expanded(ui.Pad(ui.Insets{Left: 8, Right: 8}, middle)),
		IconButton{Icon: icons.Search, Label: searchLabel, Toggle: true, Selected: e.searching, OnClick: toggleSearch},
	)
	header.Cross, header.Gap = ui.CrossCenter, 4

	// The detail: the page's groups, or what the search found.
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
	var detail ui.Node
	if len(groups) == 0 && e.searching && e.query != "" {
		detail = EmptyState{Icon: icons.Search, Title: word(cx, d.EmptyText, "Nothing found", "Ничего не найдено")}
	} else {
		col := ui.Column(groups...)
		col.Gap, col.Cross = 16, ui.Stretch
		detail = ui.Key(scrollKey, ui.Scroll{Child: ui.Box{Width: ui.Inf, Padding: ui.Insets{Top: 8, Bottom: 24}, Child: col}})
	}

	// The pages: a list beside the detail (list-detail), or tabs over it
	// in a compact window; none while searching.
	kids := []ui.Node{ui.Box{Width: ui.Inf, Height: 64, Padding: ui.Symmetric(8, 0), Align: ui.CenterStart, Child: header}}
	switch {
	case e.searching || len(d.Pages) < 2:
		kids = append(kids, ui.Expanded(detail))
	case compact:
		tabs := make([]Tab, len(d.Pages))
		for i, p := range d.Pages {
			tabs[i] = Tab{Label: p.Title}
		}
		kids = append(kids, Tabs{Label: d.Title, Tabs: tabs, Selected: page, OnSelect: setPage, Secondary: true, Scrollable: true},
			ui.Expanded(detail))
	default:
		items := make([]DrawerItem, len(d.Pages))
		for i, p := range d.Pages {
			items[i] = DrawerItem{NavItem: NavItem{Label: p.Title, Icon: p.Icon}}
		}
		nav := NavigationDrawer{Label: d.Title, Items: items, Selected: page, OnSelect: setPage}
		row := ui.Row(nav.body(t, 0, 260, nil), ui.Expanded(detail))
		row.Cross = ui.Stretch
		kids = append(kids, ui.Expanded(row))
	}
	col := ui.Column(kids...)
	col.Cross = ui.Stretch

	// Full screen in a compact window; a large dialog otherwise.
	radius := t.Shape.ExtraLarge
	box := ui.Box{Width: min(840, ws.W-48), Height: max(ws.H-64, 320), Child: col}
	if compact {
		radius = 0
		box = ui.Box{Width: ws.W, Height: ws.H, Child: col}
	}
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
		case k.Has(0) && k.Key == key.Escape && e.searching && e.query != "":
			e.query = "" // Escape clears the search, then closes it
			return true
		case k.Has(0) && k.Key == key.Escape && e.searching:
			toggleSearch()
			return true
		}
		return false
	}
	content := keyHandler{onKey: onKey, child: appear{dur: 150 * time.Millisecond, child: group{
		sem:   ui.Semantics{Role: ui.RoleDialog, Label: d.Title},
		child: surface{radius: radius, color: c.SurfaceContainerHigh, level: 3, shadow: c.Shadow, child: box}}}}
	cx.SetChildren(ui.Popup{Open: d.Open, Modal: true, Scrim: c.Scrim.WithAlpha(0.32), Place: center, Exit: dialogExit,
		OnDismiss: d.OnDismiss, Content: content})
}

// settingsGroup draws a group as an M3 list section: a subheader in
// the primary color, an optional description, then its rows.
func settingsGroup(t *theme.Theme, g SettingsGroup) ui.Node {
	c := &t.Colors
	var kids []ui.Node
	if g.Title != "" {
		kids = append(kids, ui.Box{Height: 48, Padding: ui.Symmetric(16, 0), Align: ui.Align{X: 0, Y: 1},
			Child: ui.Describe(ui.Semantics{Role: ui.RoleHeading}, Text{Text: g.Title, Style: TitleSmall, Color: c.Primary})})
	}
	if g.Description != "" {
		kids = append(kids, ui.Pad(ui.Insets{Left: 16, Right: 16, Top: 4, Bottom: 4},
			Text{Text: g.Description, Style: BodyMedium, Color: c.OnSurfaceVariant}))
	}
	for _, r := range g.Rows {
		kids = append(kids, r.Row)
	}
	col := ui.Column(kids...)
	col.Cross = ui.Stretch
	return col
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
