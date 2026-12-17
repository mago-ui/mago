package headless

import (
	"slices"

	"github.com/mago-ui/mago/internal/platform"
)

var _ platform.AppMenu = (*Driver)(nil)

// HasMenuBar implements platform.AppMenu: Config.MenuBar.
func (d *Driver) HasMenuBar() bool { return d.cfg.MenuBar }

// SetMenu implements platform.AppMenu.
func (d *Driver) SetMenu(m []platform.Menu) {
	d.mu.Lock()
	defer d.mu.Unlock()
	d.menus = slices.Clone(m)
}

// Menus returns the menus the application gave last.
func (d *Driver) Menus() []platform.Menu {
	d.mu.Lock()
	defer d.mu.Unlock()
	return slices.Clone(d.menus)
}

// ChooseMenu plays the user choosing the menu item with id.
func (d *Driver) ChooseMenu(id int) { d.q.Push(platform.MenuEvent{ID: id}) }
