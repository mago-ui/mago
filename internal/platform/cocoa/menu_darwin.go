package cocoa

import (
	"strings"

	"github.com/ebitengine/purego/objc"

	"github.com/mago-ui/mago/internal/platform"
)

// HasMenuBar implements platform.AppMenu: macOS shows the application's
// menu at the top of the screen.
func (d *Driver) HasMenuBar() bool { return true }

// SetMenu implements platform.AppMenu.
func (d *Driver) SetMenu(menus []platform.Menu) {
	d.post(func() { d.app.Send(sel("setMainMenu:"), d.mainMenu(menus)) })
}

// mainMenu builds the menu bar: the application menu (About, Settings,
// Hide, Quit), the application's menus, and the Window menu. Items of
// the application send MenuEvents with their IDs as tags; without an
// item of the Quit role, ⌘Q asks the application with a
// QuitRequestEvent. Main thread.
func (d *Driver) mainMenu(menus []platform.Menu) objc.ID {
	name := goString(class("NSProcessInfo").Send(sel("processInfo")).Send(sel("processName")))
	ru := strings.HasPrefix(platform.Locale(), "ru")
	tr := func(en, rus string) string {
		if ru {
			return rus
		}
		return en
	}
	add := func(menu objc.ID, title, action, key string, mask uint) objc.ID {
		var act objc.SEL // none for a submenu's item
		if action != "" {
			act = sel(action)
		}
		it := class("NSMenuItem").Send(sel("alloc")).Send(sel("initWithTitle:action:keyEquivalent:"),
			nsString(title), act, nsString(key))
		if mask != 0 {
			it.Send(sel("setKeyEquivalentModifierMask:"), mask)
		}
		menu.Send(sel("addItem:"), it)
		return it.Send(sel("autorelease"))
	}
	separator := func(menu objc.ID) { menu.Send(sel("addItem:"), class("NSMenuItem").Send(sel("separatorItem"))) }
	// own adds an item of the application, with its submenu.
	var own func(menu objc.ID, it platform.MenuItem)
	own = func(menu objc.ID, it platform.MenuItem) {
		if it.Divider {
			separator(menu)
		}
		if it.Items != nil {
			m := add(menu, it.Title, "", "", 0)
			sub := class("NSMenu").Send(sel("alloc")).Send(sel("initWithTitle:"), nsString(it.Title))
			sub.Send(sel("setAutoenablesItems:"), false)
			for _, s := range it.Items {
				own(sub, s)
			}
			m.Send(sel("setSubmenu:"), sub)
			m.Send(sel("setEnabled:"), !it.Disabled)
			release(sub)
			return
		}
		key := keyEquivalent(it.Rune, it.Key)
		m := add(menu, it.Title, "menuItem:", key, 0)
		if key != "" { // also without Command, which AppKit adds by default
			m.Send(sel("setKeyEquivalentModifierMask:"), modifierMask(it.Mods))
		}
		m.Send(sel("setTarget:"), d.delegate)
		m.Send(sel("setTag:"), it.ID)
		m.Send(sel("setEnabled:"), !it.Disabled)
		if it.Checked {
			m.Send(sel("setState:"), 1) // NSControlStateValueOn
		}
	}
	submenu := func(bar objc.ID, title string) objc.ID {
		m := class("NSMenu").Send(sel("alloc")).Send(sel("initWithTitle:"), nsString(title))
		m.Send(sel("setAutoenablesItems:"), false) // the application says what is enabled
		it := newObject("NSMenuItem")
		it.Send(sel("setSubmenu:"), m)
		bar.Send(sel("addItem:"), it)
		release(it)
		return m.Send(sel("autorelease"))
	}

	about, settings, quit, rest := appMenus(menus)
	bar := newObject("NSMenu").Send(sel("autorelease"))
	app := submenu(bar, name)
	if about != nil {
		own(app, *about)
	} else {
		add(app, tr("About ", "О программе ")+name, "orderFrontStandardAboutPanel:", "", 0)
	}
	if settings != nil {
		separator(app)
		s := *settings
		s.Divider = false
		own(app, s)
	}
	separator(app)
	add(app, tr("Hide ", "Скрыть ")+name, "hide:", "h", 0)
	add(app, tr("Hide Others", "Скрыть остальные"), "hideOtherApplications:", "h", flagCommand|flagOption)
	add(app, tr("Show All", "Показать все"), "unhideAllApplications:", "", 0)
	separator(app)
	if quit != nil {
		q := *quit
		q.Divider = false
		own(app, q)
	} else {
		add(app, tr("Quit ", "Завершить ")+name, "terminate:", "q", 0)
	}
	for _, m := range rest {
		menu := submenu(bar, m.Title)
		for _, it := range m.Items {
			own(menu, it)
		}
	}
	win := submenu(bar, tr("Window", "Окно"))
	win.Send(sel("setAutoenablesItems:"), true) // AppKit enables its own items
	add(win, tr("Minimize", "Свернуть"), "performMiniaturize:", "m", 0)
	add(win, tr("Zoom", "Изменить масштаб"), "performZoom:", "", 0)
	separator(win)
	add(win, tr("Bring All to Front", "Все окна — на передний план"), "arrangeInFront:", "", 0)
	d.app.Send(sel("setWindowsMenu:"), win)
	return bar
}
