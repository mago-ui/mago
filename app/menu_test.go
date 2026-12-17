package app

import (
	"sync"
	"testing"

	"github.com/mago-ui/mago/internal/platform"
	"github.com/mago-ui/mago/internal/platform/headless"
	"github.com/mago-ui/mago/ui"
)

// TestSystemMenu runs an application with a menu on a driver that has
// a menu bar of its own: the Env says so, the menus reach the driver
// and follow changes, and choosing an item runs it.
func TestSystemMenu(t *testing.T) {
	d := headless.New(headless.Config{MenuBar: true})
	var mu sync.Mutex
	var system bool
	saved, disabled := 0, true
	root := rootFn(func() ui.Node {
		return ui.Builder(func(cx *ui.Ctx) ui.Node {
			mu.Lock()
			defer mu.Unlock()
			system = cx.Env().SystemMenu
			return ui.AppMenu{Menus: []ui.Menu{{Label: "File", Items: []ui.MenuItem{
				{Command: ui.CommandSave, Disabled: disabled, Do: func() {
					mu.Lock()
					saved++
					mu.Unlock()
				}},
			}}}, Child: ui.Box{Width: 100, Height: 100}}
		})
	})
	done := make(chan error, 1)
	go func() {
		done <- d.Run(func() {
			if err := run(d, Options{Title: "t"}, root); err != nil {
				t.Error(err)
			}
		})
	}()
	var w *headless.Window
	eventually(t, &mu, func() bool {
		if ws := d.Windows(); len(ws) > 0 {
			w = ws[0]
		}
		return w != nil
	}, "the window")
	w.Resize(400, 300, 1)
	tick := func() bool { d.Tick(); return true }
	item := func() platform.MenuItem {
		if m := d.Menus(); len(m) == 1 && len(m[0].Items) == 1 {
			return m[0].Items[0]
		}
		return platform.MenuItem{ID: -1}
	}
	eventually(t, &mu, func() bool { tick(); return system && item().Disabled }, "the menu, with Save disabled")
	if it := item(); it.Title != "Save" && it.Title != "Сохранить" || it.Rune != 's' {
		t.Errorf("item %+v", it)
	}
	ui.Update(func() {
		mu.Lock()
		disabled = false
		mu.Unlock()
	})
	eventually(t, &mu, func() bool { tick(); return !item().Disabled }, "Save enabled")
	d.ChooseMenu(item().ID)
	eventually(t, &mu, func() bool { tick(); return saved == 1 }, "Save run from the menu")

	w.RequestClose()
	if err := <-done; err != nil {
		t.Fatal(err)
	}
}
