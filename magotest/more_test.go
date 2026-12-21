package magotest_test

import (
	"path/filepath"
	"slices"
	"testing"

	"github.com/mago-ui/mago/m3"
	"github.com/mago-ui/mago/magotest"
	"github.com/mago-ui/mago/ui"
)

// files is an application with a menu, a drop zone and a chip it drags
// out.
type files struct {
	ran     []string
	dropped ui.Drop
	ended   []ui.DropAction
	text    string
}

func (f *files) Build() ui.Node {
	run := func(s string) func() { return func() { f.ran = append(f.ran, s) } }
	return ui.Builder(func(cx *ui.Ctx) ui.Node {
		return ui.Column(
			m3.MenuBar{Menus: []ui.Menu{
				{Label: "Файл", Items: []ui.MenuItem{
					{Command: ui.CommandNew, Do: run("new")},
					{Label: "Экспорт", Disabled: true, Do: run("export")},
				}},
				{Label: "Вид", Items: []ui.MenuItem{
					{Label: "Тема", Items: []ui.MenuItem{{Label: "Тёмная", Do: run("dark")}}},
				}},
				{Label: "Правка", Items: []ui.MenuItem{{Command: ui.CommandSelectAll}, {Command: ui.CommandCopy}}},
			}},
			ui.Box{Width: 200, Child: ui.TextInput{Value: &f.text}},
			ui.DropTarget{OnDrop: func(d ui.Drop) { f.dropped = d },
				Child: ui.Describe(ui.Semantics{Role: ui.RoleGroup, Label: "Зона"}, ui.Box{Width: 200, Height: 80})},
			m3.Button{Label: "Тащить", OnClick: func() {
				_ = cx.StartDrag(ui.DragData{Text: "привет"}, func(a ui.DropAction) { f.ended = append(f.ended, a) })
			}},
		)
	})
}

func TestMenusAndDrops(t *testing.T) {
	for _, system := range []bool{false, true} {
		f := &files{}
		w := magotest.New(t, f, magotest.Options{Locale: ui.Locale{Language: "ru"}, SystemMenu: system})
		if drawn := w.Find(ui.RoleMenuItem, "Файл") != nil; drawn == system {
			t.Errorf("system menu %v: the bar drawn %v", system, drawn)
		}
		// Items by their labels, through submenus; a standard command
		// without Do goes to the focused field.
		w.Menu("Файл", "Создать")
		w.Menu("Вид", "Тема", "Тёмная")
		if !slices.Equal(f.ran, []string{"new", "dark"}) {
			t.Errorf("system menu %v: ran %v", system, f.ran)
		}
		w.Click(w.Get(ui.RoleTextField, ""))
		w.Type("строка")
		w.Menu("Правка", "Выбрать все")
		w.Menu("Правка", "Копировать")
		if s, _ := w.Env().Clipboard.ReadText(); s != "строка" {
			t.Errorf("system menu %v: clipboard %q", system, s)
		}
	}

	f := &files{}
	w := magotest.New(t, f, magotest.Options{})
	// Drops from other applications.
	zone := w.Get(ui.RoleGroup, "Зона")
	if a := w.DropFiles(zone, "/tmp/a b.txt", "/tmp/c"); a != ui.DropCopy {
		t.Errorf("drop files: %v", a)
	}
	if !slices.Equal(f.dropped.Paths, []string{filepath.FromSlash("/tmp/a b.txt"), filepath.FromSlash("/tmp/c")}) {
		t.Errorf("dropped %+v", f.dropped)
	}
	w.DropText(zone, "текст")
	if f.dropped.Text != "текст" {
		t.Errorf("dropped text %q", f.dropped.Text)
	}
	if a := w.DropText(w.Get(ui.RoleButton, "Тащить"), "мимо"); a != ui.DropNone {
		t.Errorf("a drop off the zone: %v", a)
	}
	// A drag out: the data, then the end the test chooses.
	if _, ok := w.Dragged(); ok {
		t.Error("a drag before one started")
	}
	w.Click(w.Get(ui.RoleButton, "Тащить"))
	if d, ok := w.Dragged(); !ok || d.Text != "привет" {
		t.Errorf("dragged %+v %v", d, ok)
	}
	w.EndDrag(ui.DropMove)
	if _, ok := w.Dragged(); ok || !slices.Equal(f.ended, []ui.DropAction{ui.DropMove}) {
		t.Errorf("after the end: %v, ended %v", ok, f.ended)
	}
}
