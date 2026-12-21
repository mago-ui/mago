package gallery

import (
	"github.com/mago-ui/mago/m3"
	"github.com/mago-ui/mago/m3/icons"
	"github.com/mago-ui/mago/ui"
	"github.com/mago-ui/mago/ui/key"
)

// overlays shows the components that open over the window.
func (g *Components) overlays() []ui.Node {
	act := func(name string) func() { return func() { g.lastAction = name } }
	menuItems := []m3.MenuItem{
		{Label: "Connect", Icon: icons.PlayArrow, Keys: ui.Shortcut{Key: key.Enter}, OnClick: act("connect")},
		{Label: "Copy the address", Icon: icons.ContentCopy, Keys: ui.Shortcut{Command: ui.CommandCopy}, OnClick: act("copy")},
		{Label: "Move…", Icon: icons.DriveFileMove, Keys: moveKeys, OnClick: func() { g.prefs.picker = true }},
		{Label: "Delete", Icon: icons.Delete, Divider: true, OnClick: func() { g.dialog = true }},
		{Label: "Export", Icon: icons.Download, Disabled: true},
	}
	row := func(kids ...ui.Node) ui.Node {
		r := ui.Row(kids...)
		r.Gap, r.Cross = 12, ui.CrossCenter
		return r
	}
	return []ui.Node{
		row(
			m3.Button{Kind: m3.Tonal, Label: "Dialog", OnClick: func() { g.dialog = true }},
			m3.Button{Kind: m3.Tonal, Label: "Bottom sheet", OnClick: func() { g.sheet = true }},
			m3.Button{Kind: m3.Tonal, Label: "Snackbar", OnClick: func() { g.snack = true }},
			m3.Menu{Open: g.menu, Items: menuItems, OnDismiss: func() { g.menu = false },
				Anchor: m3.Tooltip{Text: "More", Child: m3.IconButton{Icon: icons.MoreVert, Label: "More",
					OnClick: func() { g.menu = !g.menu }}}},
			m3.Tooltip{Text: "Sync the library", Child: m3.IconButton{Icon: icons.Sync, Label: "Sync",
				OnClick: act("sync")}},
			m3.RichTooltip{Subhead: "Keyring", Text: "Passwords stay in the system's store and never reach the configuration files.",
				Actions: []ui.Node{m3.Button{Kind: m3.TextButton, Label: "Learn more", OnClick: act("learn more")}},
				Child:   m3.IconButton{Icon: icons.Info, Label: "About stored passwords", OnClick: act("about passwords")}},
			m3.Button{Kind: m3.Tonal, Label: "Side sheet", OnClick: func() { g.sideSheet = true }},
			// They take no room; in the row their gaps do not show.
			m3.Dialog{Open: g.dialog, Icon: icons.Delete, Headline: "Delete the connection?",
				Text:      "web-01 and its settings will be deleted. The passwords stay in the keyring.",
				OnDismiss: func() { g.dialog = false },
				Actions: []ui.Node{
					m3.Button{Kind: m3.TextButton, Label: "Cancel", OnClick: func() { g.dialog = false }},
					m3.Button{Kind: m3.TextButton, Label: "Delete", OnClick: func() { g.dialog, g.lastAction = false, "delete" }},
				}},
			m3.BottomSheet{Open: g.sheet, Label: "Share", OnDismiss: func() { g.sheet = false },
				Content: m3.List{Items: []ui.Node{
					m3.ListItem{Headline: "Copy the link", Leading: icons.Link, OnClick: func() { g.sheet = false }},
					m3.ListItem{Headline: "Send by mail", Leading: icons.Mail, OnClick: func() { g.sheet = false }},
				}}},
			m3.ModalSideSheet{Open: g.sideSheet, OnDismiss: func() { g.sideSheet = false },
				Sheet: m3.SideSheet{Title: "Filters", Content: m3.Text{Text: "Protocols, folders and tags for the list of connections."},
					Actions: []ui.Node{
						m3.Button{Label: "Apply", OnClick: func() { g.sideSheet = false }},
						m3.Button{Kind: m3.Outlined, Label: "Reset", OnClick: act("reset")},
					}}},
			m3.Snackbar{Open: g.snack, Text: "Connection deleted", Action: "Undo", ShowClose: true,
				OnAction: act("undo"), OnClose: func() { g.snack = false }},
		),
		m3.ContextMenu{Items: menuItems, Child: m3.Card{Kind: m3.OutlinedCard, Padding: ui.All(16),
			Child: m3.Text{Text: "Right-click, or press the Menu key: " + orDash(g.lastAction)}}},
	}
}

func orDash(s string) string {
	if s == "" {
		return "—"
	}
	return s
}
