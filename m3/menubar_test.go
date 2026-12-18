package m3_test

import (
	"testing"

	"github.com/mago-ui/mago/m3"
	"github.com/mago-ui/mago/paint"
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

func TestMenuBarSubmenus(t *testing.T) {
	var ran []string
	run := func(s string) func() { return func() { ran = append(ran, s) } }
	w := newWin(t, fn(func() ui.Node {
		return ui.Column(m3.MenuBar{Menus: []ui.Menu{
			{Label: "Вид", Items: []ui.MenuItem{
				{Label: "Масштаб", Items: []ui.MenuItem{{Label: "Крупнее", Do: run("in")}, {Label: "Мельче", Do: run("out")}}},
				{Label: "Панель", Do: run("panel")},
			}},
			{Label: "Окно", Items: []ui.MenuItem{{Label: "Свернуть", Do: run("min")}}},
		}})
	}), 600, 400, false)
	move := func(x, y float32) {
		w.Event(ui.PointerEvent{Kind: ui.PointerMove, Pos: paint.Pt(x, y), Time: w.now})
		w.settle()
	}
	w.click(center(w.find(ui.RoleMenuItem, "Вид")))
	w.settle()
	zoom := w.find(ui.RoleMenuItem, "Масштаб")
	if zoom == nil || w.find(ui.RoleMenuItem, "Крупнее") != nil {
		t.Fatalf("the menu, submenu closed:\n%s", w.Semantics())
	}
	// The pointer resting on the item opens its submenu beside it.
	move(center(zoom))
	in := w.find(ui.RoleMenuItem, "Крупнее")
	if in == nil || in.Bounds.X0 < zoom.Bounds.X1-1 {
		t.Fatalf("submenu %v beside %v:\n%s", in, zoom.Bounds, w.Semantics())
	}
	// Onto another item: it closes.
	move(center(w.find(ui.RoleMenuItem, "Панель")))
	if w.find(ui.RoleMenuItem, "Крупнее") != nil {
		t.Error("the submenu stayed open")
	}
	// The keyboard: Right opens it with the focus in it, Left closes it
	// and gives the focus back to its item (the focus stayed on the
	// first item while the pointer moved).
	w.key(key.Right)
	w.settle()
	if f := w.focused(); f == nil || f.Label != "Крупнее" {
		t.Fatalf("focus after Right: %v\n%s", f, w.Semantics())
	}
	w.key(key.Left)
	w.settle()
	if f := w.focused(); w.find(ui.RoleMenuItem, "Крупнее") != nil || f == nil || f.Label != "Масштаб" {
		t.Errorf("after Left: focus %v\n%s", f, w.Semantics())
	}
	// A nested item runs and closes the menus.
	w.key(key.Right)
	w.settle()
	w.click(center(w.find(ui.RoleMenuItem, "Мельче")))
	w.settle()
	if len(ran) != 1 || ran[0] != "out" || w.find(ui.RoleMenuItem, "Масштаб") != nil {
		t.Errorf("ran %v; menu open: %v", ran, w.find(ui.RoleMenuItem, "Масштаб") != nil)
	}
	// With a menu open, the pointer onto another label opens that menu.
	w.click(center(w.find(ui.RoleMenuItem, "Вид")))
	w.settle()
	move(center(w.find(ui.RoleMenuItem, "Окно")))
	if w.find(ui.RoleMenuItem, "Свернуть") == nil || w.find(ui.RoleMenuItem, "Масштаб") != nil {
		t.Errorf("hover did not switch the menus:\n%s", w.Semantics())
	}
}
