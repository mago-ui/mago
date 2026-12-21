package main

import (
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/mago-ui/mago/examples/todo/model"
	"github.com/mago-ui/mago/magotest"
	"github.com/mago-ui/mago/text"
	"github.com/mago-ui/mago/ui"
	"github.com/mago-ui/mago/ui/key"
)

// fonts are the test fonts with Chinese and Japanese.
func fonts(t *testing.T) *text.Fonts {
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
	fs.SetFallback(text.DefaultFallback("linux")...)
	return fs
}

func open(t *testing.T) (*App, *magotest.Window) {
	a := NewApp()
	return a, magotest.New(t, a, magotest.Options{Width: 520, Height: 680, Fonts: fonts(t)})
}

func titles(a *App) []string {
	var s []string
	for _, t := range a.tasks.Items {
		s = append(s, t.Title)
	}
	return s
}

func TestTasks(t *testing.T) {
	a, w := open(t)
	w.Click(w.Get(ui.RoleTextField, "New task"))
	w.Type("Water the plants")
	w.Press(key.Enter, 0)
	w.Type("  ") // no task of spaces
	w.Press(key.Enter, 0)
	if got := titles(a); len(got) != 4 || got[3] != "Water the plants" {
		t.Fatalf("tasks %q", got)
	}

	// Delete one, change the others, and undo: only the deletion goes.
	w.Click(w.Get(ui.RoleButton, "Delete “Buy milk”"))
	w.Click(w.Get(ui.RoleCheckBox, "Water the plants"))
	w.Settle()
	w.Click(w.Get(ui.RoleButton, "Undo"))
	w.Settle()
	if got := titles(a); len(got) != 4 || got[0] != "Buy milk" || !a.tasks.Items[3].Done {
		t.Errorf("after undo: %+v", a.tasks.Items)
	}

	w.Click(w.Get(ui.RoleRadioButton, "Done"))
	if w.Find(ui.RoleCheckBox, "Buy milk") != nil || w.Find(ui.RoleCheckBox, "Water the plants") == nil {
		t.Errorf("the filter shows\n%s", w.Semantics())
	}
	w.Click(w.Get(ui.RoleButton, "Clear done"))
	if got := titles(a); slices.Contains(got, "Water the plants") || len(got) != 3 {
		t.Errorf("after clearing: %q", got)
	}
	// A new task never takes the identity of a deleted one.
	a.tasks.append("New")
	a.tasks.history.Undo()
	seen := map[int]bool{}
	for _, x := range a.tasks.Items {
		if seen[x.ID] {
			t.Errorf("two tasks with ID %d: %+v", x.ID, a.tasks.Items)
		}
		seen[x.ID] = true
	}
}

func TestSettings(t *testing.T) {
	a, w := open(t)
	w.Click(w.Get(ui.RoleTab, "Settings"))
	w.Settle()
	name := w.Get(ui.RoleTextField, "Name")
	w.DoubleClick(name)
	w.Press(key.Delete, 0)
	if n := w.Get(ui.RoleTextField, "Name"); n.Description != "Enter a name" {
		t.Errorf("an empty name: %s", n)
	}
	if !w.Get(ui.RoleButton, "Save").Disabled {
		t.Error("Save takes an empty name")
	}
	w.Type("你好")
	w.Click(w.Get(ui.RoleButton, "Save"))
	if a.settings.saved.Name != "你好" {
		t.Errorf("saved %+v", a.settings.saved)
	}

	a.settings.edit.Theme = model.ThemeDark
	if !look(a.settings.edit, w.Env()).Dark || look(model.Settings{Theme: model.ThemeLight, TextScale: 1}, &ui.Env{Dark: true}).Dark {
		t.Error("the theme does not follow the setting")
	}
	w.Click(w.Get(ui.RoleTab, "Tasks")) // the other screens keep their state
	w.Settle()
	if len(a.tasks.Items) != 3 {
		t.Errorf("tasks %q", titles(a))
	}
}

func TestCounter(t *testing.T) {
	a, w := open(t)
	w.Click(w.Get(ui.RoleTab, "Counter"))
	w.Settle()
	w.Click(w.Get(ui.RoleButton, "Click"))
	a.counter.seconds.Set(5)
	w.Settle()
	if a.counter.clicks != 1 || w.FindText("Running for 5 s") == nil {
		t.Errorf("clicks %d\n%s", a.counter.clicks, w.Semantics())
	}
}

// TestScreens compares the screens with pictures the guide shows too.
func TestScreens(t *testing.T) {
	a := NewApp()
	w := magotest.New(t, a, magotest.Options{Width: 520, Height: 680, Fonts: fonts(t), Testdata: "../../docs/images"})
	a.tasks.Items[0].Done = true
	w.Invalidate()
	w.Settle()
	w.Snapshot("todo-tasks")
	w.Click(w.Get(ui.RoleTab, "Settings"))
	w.Settle()
	w.Snapshot("todo-settings")
}
