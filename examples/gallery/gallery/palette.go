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
	return []ui.Shortcut{{Rune: 'k', Key: key.K, Primary: true, Mods: key.ModShift, Do: func() { g.palette = true }}}
}

// paletteSection opens the command palette over the library's hosts and
// a few commands.
func (g *Components) paletteSection() []ui.Node {
	g.init()
	var items []m3.PaletteItem
	for _, id := range []string{"web-01", "web-02", "dc-01", "console", "ts-01", "nas", "router"} {
		it := g.lib.items[id]
		items = append(items, m3.PaletteItem{Title: it.Label, Detail: it.Detail, Icon: it.Icon,
			OnRun: func() { g.lib.selected, g.lastAction = id, "подключиться к "+it.Label },
			OnAlt: func() { g.lib.selected, g.lastAction = id, "свойства "+it.Label }})
	}
	cmd := func(title, shortcut string, ic icons.Icon, run func()) m3.PaletteItem {
		return m3.PaletteItem{Title: title, Shortcut: shortcut, Icon: ic, OnRun: run}
	}
	commands := []m3.PaletteItem{
		cmd("Новое подключение", "Ctrl+N", icons.Add, func() { g.lastAction = "новое подключение" }),
		cmd("Параметры", "Ctrl+,", icons.Settings, func() { g.prefs.settings = true }),
		cmd("Переместить в папку", "Ctrl+Shift+M", icons.DriveFileMove, func() { g.prefs.picker = true }),
		cmd("Тёмная тема", "", icons.DarkMode, func() { g.lastAction = "тёмная тема" }),
		{Title: "Экспорт библиотеки", Icon: icons.Download, Disabled: true},
	}
	// The search bar opens the palette, which grows out of it: M3's
	// container transform from search bar to search view.
	row := ui.Row(
		m3.CommandPalette{Open: g.palette, Placeholder: "Подключиться или выполнить…", Items: items, Commands: commands,
			OnDismiss: func() { g.palette = false },
			Anchor:    ui.Sized(320, 0, m3.SearchBar{Placeholder: "Палитра команд", OnOpen: func() { g.palette = true }})},
		m3.Text{Text: "Ctrl+Shift+K в любом месте; «>» — команды. Последнее: " + orDash(g.lastAction)},
	)
	row.Gap, row.Cross = 12, ui.CrossCenter
	return []ui.Node{row}
}
