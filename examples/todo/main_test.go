package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/mago-ui/mago/examples/todo/model"
	"github.com/mago-ui/mago/paint"
	"github.com/mago-ui/mago/text"
	"github.com/mago-ui/mago/theme"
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
	save := w.Semantics().Find(ui.RoleButton, "Сохранить").Bounds
	click((save.X0+save.X1)/2, (save.Y0+save.Y1)/2)
	if a.settings.saved.Name != "Гофе" {
		t.Errorf("saved name %q", a.settings.saved.Name)
	}
	click(260, 36) // back to the tasks: their state is kept
	if len(a.todos.items) != 2 {
		t.Errorf("tasks lost on a tab switch: %v", a.todos.items)
	}
}

// TestTheme checks that the colors follow the theme setting, and the
// system's when it is "system", with a transition.
func TestTheme(t *testing.T) {
	a := NewApp()
	env := &ui.Env{Fonts: text.NewFonts(), Dark: true}
	w := ui.NewWindow(a, env)
	w.Resize(ui.Size{W: 400, H: 300}, 1)
	now := time.Duration(0)
	// surface draws frames until the transition ends and returns the
	// color of the root box: the first fill after the window background.
	surface := func() paint.Color {
		var l *paint.List
		for i := 0; i == 0 || w.NeedsFrame() && i < 100; i++ {
			now += 16 * time.Millisecond
			l, _ = w.Frame(now)
		}
		var fills []paint.Color
		for i := range l.Len() {
			if op := l.Op(i); op.Kind == paint.OpRRect {
				fills = append(fills, op.Brush.Color)
			}
		}
		return fills[1]
	}
	if got := surface(); got != theme.Default(true).Colors.Surface {
		t.Errorf("system dark: surface %v", got)
	}
	a.settings.edit.Theme = model.ThemeLight
	w.Invalidate()
	if got := surface(); got != theme.Default(false).Colors.Surface {
		t.Errorf("light: surface %v", got)
	}
	a.settings.edit.Seed = model.SeedGreen
	w.Invalidate()
	if got, want := surface(), theme.New(theme.Options{Seed: seeds[model.SeedGreen]}).Colors.Surface; got != want {
		t.Errorf("green: surface %v, want %v", got, want)
	}
}

// TestAccessible drives the app only through the semantics tree, as a
// screen reader or voice control would: find by role and name, act.
func TestAccessible(t *testing.T) {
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
	w := ui.NewWindow(a, &ui.Env{Fonts: fs})
	w.Resize(ui.Size{W: 520, H: 640}, 1)
	now := time.Duration(0)
	tree := func() *ui.SemNode {
		now += 20 * time.Millisecond
		w.Frame(now)
		return w.Semantics()
	}
	act := func(r ui.Role, label string, a ui.Action) {
		t.Helper()
		n := tree().Find(r, label)
		if n == nil {
			t.Fatalf("no %v %q in\n%s", r, label, tree())
		}
		if !w.Act(n.ID, a) {
			t.Fatalf("%v %q refused action %b", r, label, a)
		}
	}

	act(ui.RoleTextField, "Новая задача", ui.ActionFocus)
	w.Event(ui.TextEvent{Text: "Полить цветы"})
	act(ui.RoleButton, "Добавить", ui.ActionActivate)
	act(ui.RoleCheckBox, "Полить цветы", ui.ActionActivate)
	if s := tree().String(); !strings.Contains(s, `checkbox "Полить цветы" checked`) {
		t.Errorf("after ticking:\n%s", s)
	}
	act(ui.RoleRadioButton, "Настройки", ui.ActionActivate)
	act(ui.RoleSlider, "Размер шрифта", ui.ActionIncrement)
	act(ui.RoleSlider, "Размер шрифта", ui.ActionIncrement)
	if n := tree().Find(ui.RoleSlider, "Размер шрифта"); n.Value != "16" || n.Range != (ui.Range{Min: 12, Max: 20, Now: 16}) {
		t.Errorf("slider %s", n)
	}
	act(ui.RoleTextField, "Имя", ui.ActionFocus)
	for range len([]rune("Гофер")) {
		w.Event(ui.KeyEvent{Key: key.Backspace, Pressed: true})
	}
	if n := tree().Find(ui.RoleTextField, "Имя"); n.Description != "Введите имя" {
		t.Errorf("empty name: %s", n)
	}
	if n := tree().Find(ui.RoleButton, "Сохранить"); !n.Disabled || n.Actions&ui.ActionActivate != 0 {
		t.Errorf("save with an invalid name: %s", n)
	}
}
