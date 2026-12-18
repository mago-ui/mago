package platform

// AppMenu is a Driver that shows the application's menu in a menu bar of
// the system's own: the one at the top of the screen on macOS. Where the
// system has none, the application draws its menu in the window.
type AppMenu interface {
	// HasMenuBar reports whether the system shows the menu.
	HasMenuBar() bool
	// SetMenu replaces the menus the application shows. The system adds
	// its own: on macOS the application menu (About, Settings, Hide,
	// Quit) takes the items with those roles, and the Window menu comes
	// last. Choosing an item sends a MenuEvent.
	SetMenu([]Menu)
}

// Menu is one menu of the menu bar.
type Menu struct {
	Title string
	Items []MenuItem
}

// MenuItem is an entry of a menu.
type MenuItem struct {
	// ID comes back in the MenuEvent of the item.
	ID    int
	Title string
	// Rune is the character of the item's shortcut (lower case), or 0;
	// Key is the key when no character names it (F5, the arrows). Mods
	// are its modifiers: ModSuper is Command on macOS.
	Rune rune
	Key  Key
	Mods Modifiers
	// Divider puts a line before the item.
	Divider  bool
	Disabled bool
	Checked  bool
	Role     MenuRole
	// Items make the item a submenu.
	Items []MenuItem
}

// MenuRole is the standard meaning of a menu item, for systems that put
// such items in places of their own.
type MenuRole uint8

// Menu roles.
const (
	RoleNone MenuRole = iota
	RoleAbout
	RoleSettings
	RoleQuit
)

// MenuEvent says the user chose the menu item with ID.
type MenuEvent struct{ ID int }

func (MenuEvent) isEvent() {}
