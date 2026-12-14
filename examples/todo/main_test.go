package main

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/mago-ui/mago/paint"
	"github.com/mago-ui/mago/text"
	"github.com/mago-ui/mago/ui"
	"github.com/mago-ui/mago/ui/key"
)

// TestScenario drives the app through a window without an OS: add tasks
// with the keyboard, tick one with the mouse, clear it, edit settings.
func TestScenario(t *testing.T) {
	fs := text.NewFonts()
	files, _ := filepath.Glob("../../text/testdata/fonts/*.[ot]tf")
	for _, f := range files {
		data, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		if err := fs.Add(data); err != nil {
			t.Fatal(err)
		}
	}
	a := NewApp()
	w := ui.NewWindow(a, &ui.Env{Fonts: fs, Behavior: ui.BehaviorFor("linux")})
	w.Resize(ui.Size{W: 520, H: 640}, 1)
	now := time.Duration(0)
	frame := func() { now += 20 * time.Millisecond; w.Frame(now) }
	click := func(x, y float32) {
		now += time.Second
		w.Event(ui.PointerEvent{Kind: ui.PointerMove, Pos: paint.Pt(x, y), Time: now})
		w.Event(ui.PointerEvent{Kind: ui.PointerPress, Pos: paint.Pt(x, y), Button: ui.ButtonLeft, Buttons: ui.ButtonLeft, Time: now})
		w.Event(ui.PointerEvent{Kind: ui.PointerRelease, Pos: paint.Pt(x, y), Button: ui.ButtonLeft, Time: now})
		frame()
	}
	press := func(k key.Code) {
		w.Event(ui.KeyEvent{Key: k, Pressed: true, Time: now})
		w.Event(ui.KeyEvent{Key: k, Time: now})
		frame()
	}
	frame()

	click(100, 114) // the new task field
	for _, s := range []string{"Купить молоко", "Написать ядро UI", "مرحبا — проверить RTL"} {
		w.Event(ui.TextEvent{Text: s})
		frame()
		press(key.Enter)
	}
	if len(a.todos.items) != 3 || a.todos.draft != "" {
		t.Fatalf("items %v, draft %q", a.todos.items, a.todos.draft)
	}
	click(60, 220) // the first checkbox
	if !a.todos.items[0].Done {
		t.Errorf("the first task is not done: %v", a.todos.items)
	}
	click(420, 604) // "Очистить готовые"
	if len(a.todos.items) != 2 || a.todos.items[0].Title != "Написать ядро UI" {
		t.Errorf("after clearing: %v", a.todos.items)
	}

	click(260, 36) // the settings tab
	if a.tab != tabSettings {
		t.Fatalf("tab %d", a.tab)
	}
	click(260, 114) // the name field
	press(key.Backspace)
	if a.settings.edit.Name != "Гофе" {
		t.Errorf("name %q", a.settings.edit.Name)
	}
	click(76, 344) // "Сохранить"
	if a.settings.saved.Name != "Гофе" {
		t.Errorf("saved name %q", a.settings.saved.Name)
	}
	click(260, 36) // back to the tasks: their state is kept
	if len(a.todos.items) != 2 {
		t.Errorf("tasks lost on a tab switch: %v", a.todos.items)
	}
}
