package ui

import (
	"github.com/mago-ui/mago/internal/platform"
	"github.com/mago-ui/mago/ui/key"
)

// Menu is a menu of the application's menu bar (AppMenu).
type Menu struct {
	Label string
	Items []MenuItem
}

// MenuItem is an entry of a Menu.
type MenuItem struct {
	// Label is the item's text; empty takes the name of Command in the
	// window's language.
	Label string
	// Command makes the item a standard command: its keys come from the
	// platform's table, and on macOS About, Settings and Quit move to the
	// application menu. Without Do the item sends the command's keys to
	// the focused element: Copy copies from the focused text field, Undo
	// goes to the field or to the window's History.
	Command Command
	// Keys is the item's shortcut when it has no Command; its Do is not
	// used.
	Keys     Shortcut
	Do       func()
	Disabled bool
	Checked  bool
	// Divider puts a line before the item.
	Divider bool
	// Items make the item a submenu: it opens them beside it and runs
	// nothing itself.
	Items []MenuItem
}

// Text returns the item's label: its Label, or the name of its Command
// in the language of the interface at cx, as Word gives it.
func (it MenuItem) Text(cx *Ctx) string {
	if it.Label != "" || it.Command == CommandNone {
		return it.Label
	}
	n := commandNames[it.Command]
	return Word(cx, n[0], n[1])
}

// Shortcut returns the item's keys, without Do.
func (it MenuItem) Shortcut() Shortcut {
	if it.Command != CommandNone {
		return Shortcut{Command: it.Command}
	}
	s := it.Keys
	s.Do = nil
	return s
}

// commandNames are the menu labels of the standard commands, in English
// and Russian.
var commandNames = map[Command][2]string{
	CommandUndo: {"Undo", "Отменить"}, CommandRedo: {"Redo", "Повторить"},
	CommandCut: {"Cut", "Вырезать"}, CommandCopy: {"Copy", "Копировать"}, CommandPaste: {"Paste", "Вставить"},
	CommandSelectAll: {"Select All", "Выбрать все"}, CommandFind: {"Find…", "Найти…"},
	CommandFindNext: {"Find Next", "Найти далее"}, CommandNew: {"New", "Создать"}, CommandOpen: {"Open…", "Открыть…"},
	CommandSave: {"Save", "Сохранить"}, CommandSaveAs: {"Save As…", "Сохранить как…"},
	CommandPrint: {"Print…", "Напечатать…"}, CommandClose: {"Close", "Закрыть"},
	CommandSettings: {"Settings…", "Настройки…"}, CommandQuit: {"Quit", "Выйти"}, CommandAbout: {"About", "О программе"},
}

// AppMenu declares the application's menu bar. Where the system shows a
// menu bar of its own (macOS, Env.SystemMenu) the menus go there;
// elsewhere m3.MenuBar draws them in the window. Either way the keys of
// the items work anywhere in the window: a key press no element takes
// runs the item it is the shortcut of, and on Windows and Linux F10 calls
// OnMenuKey. A window has one AppMenu; the last one built counts.
type AppMenu struct {
	Menus     []Menu
	OnMenuKey func()
	Child     Node
}

// NewElement implements Node.
func (AppMenu) NewElement() Element { return &appMenuElem{} }

type appMenuElem struct{ PassThrough }

func (e *appMenuElem) Update(cx *Ctx, n Node) {
	m := n.(AppMenu)
	w := cx.w
	w.appMenu, w.menus, w.onMenuKey = cx, m.Menus, m.OnMenuKey
	cx.SetChildren(m.Child)
}

// RunMenuItem does what choosing it does: runs Do, or sends the keys of
// its Command to the focused element once the frame is built (after a
// menu that had the focus has closed and given it back).
func (cx *Ctx) RunMenuItem(it MenuItem) { cx.w.runMenuItem(it) }

func (w *Window) runMenuItem(it MenuItem) {
	if it.Disabled {
		return
	}
	if it.Do != nil {
		it.Do()
		w.needBuild = true
		return
	}
	if it.Command == CommandNone {
		return
	}
	keys := CommandKeys(it.Command, w.env.Behavior.OS)
	if len(keys) == 0 {
		return
	}
	k := keys[0]
	mods := k.Mods
	if k.Primary {
		mods |= w.env.Behavior.Shortcut
	}
	w.afterBuild = append(w.afterBuild, func() {
		e := KeyEvent{Key: k.Key, Rune: k.Rune, Mods: mods, Pressed: true, Time: w.now}
		w.Event(e)
		e.Pressed = false
		w.Event(e)
	})
	w.needBuild = true
}

// menuKey runs the menu item whose shortcut a key press no element took
// is, and opens the drawn menu bar on F10. The system's menu bar takes
// its keys itself.
func (w *Window) menuKey(e KeyEvent) bool {
	if w.appMenu == nil || !w.appMenu.mounted || w.env.SystemMenu || !e.Pressed {
		return false
	}
	var find func([]MenuItem) bool
	find = func(items []MenuItem) bool {
		for _, it := range items {
			if it.Disabled {
				continue
			}
			if it.Items != nil {
				if find(it.Items) {
					return true
				}
				continue
			}
			if it.Do != nil && it.Shortcut().Matches(e, w.env.Behavior) {
				w.runMenuItem(it)
				return true
			}
		}
		return false
	}
	for _, m := range w.menus {
		if find(m.Items) {
			return true
		}
	}
	if e.Key == key.F10 && e.Has(0) && w.env.Behavior.OS != "darwin" && w.onMenuKey != nil {
		w.onMenuKey()
		w.needBuild = true
		return true
	}
	return false
}

// SystemMenus describes the window's AppMenu to the system's menu bar;
// item IDs count the items of all menus in order, each submenu's after
// its item.
func (w *Window) SystemMenus() []platform.Menu {
	if w.appMenu == nil || !w.appMenu.mounted {
		return nil
	}
	b := w.env.Behavior
	id := 0
	var items func([]MenuItem) []platform.MenuItem
	items = func(in []MenuItem) []platform.MenuItem {
		var out []platform.MenuItem
		for _, it := range in {
			p := platform.MenuItem{ID: id, Title: it.Text(w.appMenu), Divider: it.Divider,
				Disabled: it.Disabled, Checked: it.Checked}
			id++
			if it.Items != nil {
				p.Items = items(it.Items)
				out = append(out, p)
				continue
			}
			switch it.Command {
			case CommandAbout:
				p.Role = platform.RoleAbout
			case CommandSettings:
				p.Role = platform.RoleSettings
			case CommandQuit:
				p.Role = platform.RoleQuit
			}
			if cs := it.Shortcut().combos(b.OS); len(cs) > 0 {
				c := cs[0]
				p.Rune, p.Key, p.Mods = c.r, c.k, c.mods
				if c.primary {
					p.Mods |= b.Shortcut
				}
			}
			out = append(out, p)
		}
		return out
	}
	out := make([]platform.Menu, len(w.menus))
	for i, m := range w.menus {
		out[i] = platform.Menu{Title: m.Label, Items: items(m.Items)}
	}
	return out
}

// MenuAction runs the item of the system's menu bar with id.
func (w *Window) MenuAction(id int) {
	if w.appMenu == nil || !w.appMenu.mounted || id < 0 {
		return
	}
	var find func([]MenuItem) bool
	find = func(items []MenuItem) bool {
		for _, it := range items {
			if id == 0 {
				if it.Items == nil {
					w.runMenuItem(it)
				}
				return true
			}
			id--
			if find(it.Items) {
				return true
			}
		}
		return false
	}
	for _, m := range w.menus {
		if find(m.Items) {
			return
		}
	}
}
