package m3_test

import (
	"testing"

	"github.com/mago-ui/mago/m3"
	"github.com/mago-ui/mago/m3/icons"
	"github.com/mago-ui/mago/ui"
	"github.com/mago-ui/mago/ui/key"
)

type paletteApp struct {
	open      bool
	ran, alts []string
	dismissed int
}

func (a *paletteApp) root() ui.Node {
	item := func(title, detail string) m3.PaletteItem {
		return m3.PaletteItem{Title: title, Detail: detail, Icon: icons.Terminal,
			OnRun: func() { a.ran = append(a.ran, title) }, OnAlt: func() { a.alts = append(a.alts, title) }}
	}
	return ui.Shortcuts{Keys: []ui.Shortcut{{Rune: 'k', Key: key.K, Primary: true, Mods: key.ModShift, Do: func() { a.open = true }}},
		Child: ui.Column(
			m3.Button{Label: "Открыть", OnClick: func() { a.open = true }},
			m3.CommandPalette{Open: a.open, Placeholder: "Подключиться или выполнить",
				OnDismiss: func() { a.open = false; a.dismissed++ },
				Items: []m3.PaletteItem{
					item("db-01", "romashka.local"),
					item("router", "192.168.1.1"),
					item("web-02", "web-02.romashka.local"),
					item("Консоль web", "db-01"),
					item("web-01", "web-01.romashka.local"),
				},
				Commands: []m3.PaletteItem{
					{Title: "Новое подключение", Shortcut: "Ctrl+N", OnRun: func() { a.ran = append(a.ran, "new") }},
					{Title: "Экспорт", Disabled: true},
					{Title: "Параметры", Shortcut: "Ctrl+,", OnRun: func() { a.ran = append(a.ran, "prefs") }},
				}},
		)}
}

// results lists the palette's rows, the active one marked with *.
func results(w *win) []string {
	var out []string
	for _, n := range w.find(ui.RoleDialog, "Подключиться или выполнить").Find(ui.RoleList, "").Children {
		s := n.Label
		if n.Selected {
			s = "*" + s
		}
		out = append(out, s)
	}
	return out
}

func eq(a, b []string) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

func TestCommandPalette(t *testing.T) {
	a := &paletteApp{}
	w := newWin(t, themed(a.root), 1000, 700, false)
	// The window-wide shortcut opens it with nothing focused.
	w.Event(ui.KeyEvent{Key: key.K, Rune: 'k', Mods: key.ModCtrl | key.ModShift, Pressed: true, Time: w.now})
	w.frame()
	d := w.find(ui.RoleDialog, "Подключиться или выполнить")
	if d == nil || d.Bounds.W() != 720 || d.Bounds.Y0 != 84 {
		t.Fatalf("palette %v\n%s", d, w.Semantics())
	}
	if f := w.focused(); f == nil || f.Role != ui.RoleTextField {
		t.Fatalf("focus on %v", f)
	}
	if got := results(w); len(got) != 5 || got[0] != "*db-01" {
		t.Errorf("empty query: %v", got)
	}
	// Best matches first: the title's start, a word's start, inside the
	// title, then the detail.
	w.Event(ui.TextEvent{Text: "web"})
	w.frame()
	if got, want := results(w), []string{"*web-02", "web-01", "Консоль web"}; !eq(got, want) {
		t.Errorf("web: %v, want %v", got, want)
	}
	w.key(key.Down)
	w.key(key.Enter)
	if a.open || len(a.ran) != 1 || a.ran[0] != "web-01" || a.dismissed != 1 {
		t.Errorf("Enter: open %v, ran %v", a.open, a.ran)
	}
	w.frame()
	// It opens empty again; ">" turns to the commands; Down skips the
	// disabled one; Alt+Enter runs the second action.
	w.Event(ui.KeyEvent{Key: key.K, Rune: 'k', Mods: key.ModCtrl | key.ModShift, Pressed: true, Time: w.now})
	w.frame()
	if got := results(w); len(got) != 5 {
		t.Errorf("reopened: %v", got)
	}
	w.Event(ui.TextEvent{Text: ">"})
	w.frame()
	if got, want := results(w), []string{"*Новое подключение", "Экспорт", "Параметры"}; !eq(got, want) {
		t.Errorf("commands: %v", got)
	}
	w.key(key.Down)
	if got := results(w); got[2] != "*Параметры" {
		t.Errorf("Down: %v", got)
	}
	w.Event(ui.TextEvent{Text: "zzz"})
	w.frame()
	if w.find(ui.RoleText, "Ничего не найдено") == nil {
		t.Errorf("no empty text:\n%s", w.Semantics())
	}
	// Escape closes at once, with text in the field.
	w.key(key.Escape)
	if a.open {
		t.Error("Escape with text did not close")
	}
	w.Event(ui.KeyEvent{Key: key.K, Rune: 'k', Mods: key.ModCtrl | key.ModShift, Pressed: true, Time: w.now})
	w.frame()
	w.Event(ui.TextEvent{Text: "rout"})
	w.frame()
	w.Event(ui.KeyEvent{Key: key.Enter, Mods: key.ModAlt, Pressed: true, Time: w.now})
	w.frame()
	if len(a.alts) != 1 || a.alts[0] != "router" || a.open {
		t.Errorf("Alt+Enter: %v, open %v", a.alts, a.open)
	}
}

func TestCommandPaletteFocusBack(t *testing.T) {
	a := &paletteApp{}
	w := newWin(t, themed(a.root), 1000, 700, false)
	w.Act(w.find(ui.RoleButton, "Открыть").ID, ui.ActionFocus)
	w.key(key.Enter)
	w.frame()
	w.key(key.Escape)
	w.frame()
	if f := w.focused(); f == nil || f.Label != "Открыть" {
		t.Errorf("focus after closing on %v", f)
	}
}

func TestCommandPaletteCompact(t *testing.T) {
	a := &paletteApp{open: true}
	w := newWin(t, themed(a.root), 480, 640, false)
	w.frame()
	d := w.find(ui.RoleDialog, "Подключиться или выполнить")
	if d == nil || d.Bounds.W() != 480 || d.Bounds.H() != 640 || d.Bounds.Y0 != 0 {
		t.Fatalf("compact palette %v", d)
	}
	w.animate()
	snapshot(t, "palette-compact", render(w.frame(), 480, 640))
	w.click(center(w.find(ui.RoleButton, "Назад")))
	if a.open {
		t.Error("the back arrow did not close")
	}
}

func TestCommandPaletteSnapshot(t *testing.T) {
	a := &paletteApp{open: true}
	w := newWin(t, themed(a.root), 900, 560, false)
	w.frame()
	w.Event(ui.TextEvent{Text: "web"})
	w.animate()
	snapshot(t, "palette", render(w.frame(), 900, 560))
}
