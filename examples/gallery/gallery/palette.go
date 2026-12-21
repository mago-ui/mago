package gallery

import (
	"github.com/mago-ui/mago/m3"
	"github.com/mago-ui/mago/m3/icons"
	"github.com/mago-ui/mago/ui"
	"github.com/mago-ui/mago/ui/key"
)

// Shortcuts are the gallery's window-wide keys: the window puts them at
// its root.
func (g *Components) Shortcuts() []ui.Shortcut {
	keys := []ui.Shortcut{paletteKeys, newKeys, moveKeys, settingsKeys}
	keys[0].Do = func() { g.palette = true }
	keys[1].Do = g.newConnection
	keys[2].Do = func() { g.prefs.picker = true }
	keys[3].Do = func() { g.prefs.settings = true }
	return append(keys, g.history.Shortcuts()...)
}

// Menus are the gallery's menu bar: in the window on Windows and Linux,
// at the top of the screen on macOS. Edit commands without Do go to the
// focused field, or to the gallery's history.
func (g *Components) Menus() []ui.Menu {
	return []ui.Menu{
		{Label: "File", Items: []ui.MenuItem{
			{Label: "New connection", Command: ui.CommandNew, Do: g.newConnection},
			{Label: "Command palette", Keys: paletteKeys, Do: func() { g.palette = true }},
			{Label: "Move…", Keys: moveKeys, Do: func() { g.prefs.picker = true }},
			{Command: ui.CommandSettings, Do: func() { g.prefs.settings = true }, Divider: true},
		}},
		{Label: "Edit", Items: []ui.MenuItem{
			{Command: ui.CommandUndo}, {Command: ui.CommandRedo},
			{Command: ui.CommandCut, Divider: true}, {Command: ui.CommandCopy}, {Command: ui.CommandPaste},
			{Command: ui.CommandSelectAll, Divider: true},
		}},
		{Label: "Help", Items: []ui.MenuItem{
			{Command: ui.CommandAbout, Label: "About the gallery", Do: func() { g.lastAction = "about the gallery" }},
		}},
	}
}

// The keys of the gallery's commands: the same values bind them and
// label them in menus and the palette, written for the platform.
var (
	paletteKeys  = ui.Shortcut{Rune: 'k', Key: key.K, Primary: true, Mods: key.ModShift}
	newKeys      = ui.Shortcut{Command: ui.CommandNew}
	moveKeys     = ui.Shortcut{Rune: 'm', Key: key.M, Primary: true, Mods: key.ModShift}
	settingsKeys = ui.Shortcut{Command: ui.CommandSettings}
)

func (g *Components) newConnection() { g.lastAction = "new connection" }

// paletteSection opens the command palette over the library's hosts and
// a few commands.
func (g *Components) paletteSection() []ui.Node {
	g.init()
	var items []m3.PaletteItem
	for _, id := range []string{"web-01", "web-02", "dc-01", "console", "ts-01", "nas", "router"} {
		it := g.lib.items[id]
		items = append(items, m3.PaletteItem{Title: it.Label, Detail: it.Detail, Icon: it.Icon,
			OnRun: func() { g.lib.selected, g.lastAction = id, "connect to "+it.Label },
			OnAlt: func() { g.lib.selected, g.lastAction = id, "properties of "+it.Label }})
	}
	cmd := func(title string, keys ui.Shortcut, ic icons.Icon, run func()) m3.PaletteItem {
		return m3.PaletteItem{Title: title, Keys: keys, Icon: ic, OnRun: run}
	}
	commands := []m3.PaletteItem{
		cmd("New connection", newKeys, icons.Add, g.newConnection),
		cmd("Settings", settingsKeys, icons.Settings, func() { g.prefs.settings = true }),
		cmd("Move to a folder", moveKeys, icons.DriveFileMove, func() { g.prefs.picker = true }),
		cmd("Dark theme", ui.Shortcut{}, icons.DarkMode, func() { g.lastAction = "dark theme" }),
		{Title: "Export the library", Icon: icons.Download, Disabled: true},
	}
	// The search bar opens the palette, which grows out of it: M3's
	// container transform from search bar to search view.
	row := ui.Row(
		m3.CommandPalette{Open: g.palette, Placeholder: "Connect or run a command…", Items: items, Commands: commands,
			OnDismiss: func() { g.palette = false },
			Anchor:    ui.Sized(320, 0, m3.SearchBar{Placeholder: "Command palette", OnOpen: func() { g.palette = true }})},
		ui.Builder(func(cx *ui.Ctx) ui.Node {
			return m3.Text{Text: ui.ShortcutLabel(cx, paletteKeys) + " anywhere. Last action: " + orDash(g.lastAction)}
		}),
	)
	row.Gap, row.Cross = 12, ui.CrossCenter
	return []ui.Node{row}
}
