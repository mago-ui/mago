package m3_test

import (
	"testing"

	"github.com/mago-ui/mago/m3"
	"github.com/mago-ui/mago/ui"
	"github.com/mago-ui/mago/ui/key"
)

func TestMenuBar(t *testing.T) {
	created := 0
	var text string
	w := newWin(t, fn(func() ui.Node {
		return ui.Column(
			m3.MenuBar{Menus: []ui.Menu{
				{Label: "Файл", Items: []ui.MenuItem{
					{Command: ui.CommandNew, Do: func() { created++ }},
					{Label: "Экспорт", Disabled: true, Do: func() {}},
				}},
				{Label: "Правка", Items: []ui.MenuItem{{Command: ui.CommandCopy}, {Label: "Перенос строк", Checked: true}}},
			}},
			ui.Box{Width: 200, Child: ui.TextInput{Value: &text}},
		)
	}), 600, 400, false)
	w.Env().Locale = ui.Locale{Language: "ru"}
	w.Invalidate()
	w.frame()
	file := w.find(ui.RoleMenuItem, "Файл")
	if file == nil || file.Expanded != ui.ExpansionCollapsed {
		t.Fatalf("no menu title:\n%s", w.Semantics())
	}
	// A click opens the menu, with the platform's keys at the items
	// (in their labels).
	w.click(center(file))
	w.settle()
	item := w.find(ui.RoleMenuItem, "Создать Ctrl+N")
	if item == nil {
		t.Fatalf("the menu did not open:\n%s", w.Semantics())
	}
	if ex := w.find(ui.RoleMenuItem, "Экспорт"); ex == nil || !ex.Disabled {
		t.Errorf("export: %+v", ex)
	}
	w.click(center(item))
	w.settle()
	if created != 1 || w.find(ui.RoleMenuItem, "Создать Ctrl+N") != nil {
		t.Errorf("after the click: %d created, menu open", created)
	}
	// Ctrl+N works without the menu.
	w.Event(ui.KeyEvent{Key: key.N, Rune: 'n', Mods: key.ModCtrl, Pressed: true, Time: w.now})
	w.frame()
	if created != 2 {
		t.Errorf("Ctrl+N: %d", created)
	}

	// F10 opens the first menu, Right the next one.
	w.key(key.F10)
	w.settle()
	if w.find(ui.RoleMenuItem, "Создать Ctrl+N") == nil {
		t.Fatalf("F10 did not open the menu:\n%s", w.Semantics())
	}
	w.key(key.Right)
	w.settle()
	if w.find(ui.RoleMenuItem, "Копировать Ctrl+C") == nil || w.find(ui.RoleMenuItem, "Создать Ctrl+N") != nil {
		t.Errorf("Right did not go to the next menu:\n%s", w.Semantics())
	}
	w.key(key.Escape)
	w.settle()

	// Copy from the menu copies from the field that had the focus.
	w.click(center(w.find(ui.RoleTextField, "")))
	w.Event(ui.TextEvent{Text: "строка"})
	w.Event(ui.KeyEvent{Key: key.A, Rune: 'a', Mods: key.ModCtrl, Pressed: true, Time: w.now})
	w.frame()
	w.click(center(w.find(ui.RoleMenuItem, "Правка")))
	w.settle()
	w.click(center(w.find(ui.RoleMenuItem, "Копировать Ctrl+C")))
	w.settle()
	if s, _ := w.Env().Clipboard.ReadText(); s != "строка" {
		t.Errorf("clipboard %q", s)
	}

	// With the system's menu bar the bar takes no room, and the system
	// gets the menus.
	w.Env().SystemMenu = true
	w.Invalidate()
	w.settle()
	if w.find(ui.RoleMenuItem, "Файл") != nil {
		t.Error("the bar is drawn beside the system's")
	}
	if m := w.SystemMenus(); len(m) != 2 || len(m[1].Items) != 2 || !m[1].Items[1].Checked {
		t.Errorf("system menus %+v", m)
	}
}
