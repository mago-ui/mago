package m3

import "github.com/mago-ui/mago/ui"

// editCommand is an item of an edit menu: a standard command, and
// whether it is disabled.
type editCommand struct {
	command  ui.Command
	disabled bool
}

// editMenu returns the items of a context menu that runs standard
// commands on the element with the focus, the one the menu opened
// from: labeled in the interface's language, with the platform's keys.
// Select All comes after a divider.
func editMenu(cx *ui.Ctx, commands []editCommand) []MenuItem {
	lang := ui.LocaleOf(cx)
	items := make([]MenuItem, len(commands))
	for i, c := range commands {
		it := ui.MenuItem{Command: c.command}
		items[i] = MenuItem{Label: it.Text(lang), Keys: ui.Shortcut{Command: c.command}, Disabled: c.disabled,
			Divider: c.command == ui.CommandSelectAll && i > 0,
			OnClick: func() { cx.RunMenuItem(it) }}
	}
	return items
}
