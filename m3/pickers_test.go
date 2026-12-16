package m3_test

import (
	"strings"
	"testing"

	"github.com/mago-ui/mago/m3"
	"github.com/mago-ui/mago/m3/icons"
	"github.com/mago-ui/mago/theme"
	"github.com/mago-ui/mago/ui"
	"github.com/mago-ui/mago/ui/key"
)

func (w *win) tab() {
	w.Event(ui.KeyEvent{Key: key.Tab, Pressed: true, Time: w.now})
	w.frame()
}

func (w *win) focused() *ui.SemNode {
	var f *ui.SemNode
	var walk func(n *ui.SemNode)
	walk = func(n *ui.SemNode) {
		if n.Focused {
			f = n
		}
		for _, k := range n.Children {
			walk(k)
		}
	}
	walk(w.Semantics())
	return f
}

func TestSearchField(t *testing.T) {
	q := ""
	var changes []string
	w := newWin(t, fn(func() ui.Node {
		return m3.SearchField{Value: &q, Placeholder: "Поиск", OnChange: func(s string) { changes = append(changes, s) }}
	}), 400, 100, false)
	f := w.find(ui.RoleTextField, "Поиск")
	if f == nil || f.Bounds.H() != 24 {
		t.Fatalf("search: %v\n%s", f, w.Semantics())
	}
	if w.find(ui.RoleButton, "Очистить") != nil {
		t.Error("a clear button on an empty field")
	}
	w.click(center(f))
	w.Event(ui.TextEvent{Text: "srv"})
	w.frame()
	clear := w.find(ui.RoleButton, "Очистить")
	if q != "srv" || clear == nil {
		t.Fatalf("typed %q, clear %v", q, clear)
	}
	w.click(center(clear))
	if q != "" || w.find(ui.RoleTextField, "Поиск").Value != "" {
		t.Errorf("clear left %q", q)
	}
	w.click(center(w.find(ui.RoleTextField, "Поиск")))
	w.Event(ui.TextEvent{Text: "db"})
	w.frame()
	w.key(key.Escape)
	if q != "" || changes[len(changes)-1] != "" {
		t.Errorf("Escape left %q, changes %q", q, changes)
	}
}

func TestSegmentedButton(t *testing.T) {
	v := "list"
	rtl := false
	w := newWin(t, fn(func() ui.Node {
		return ui.Provide(ui.Locale{RTL: rtl}, ui.Box{Child: m3.SegmentedButton[string]{Label: "Вид", Value: v,
			OnChange: func(s string) { v = s },
			Segments: []m3.Segment[string]{{Value: "list", Label: "Список"}, {Value: "grid", Label: "Плитка из многих"},
				{Value: "tree", Label: "Дерево", Disabled: true}}}})
	}), 600, 100, false)
	tree := w.Semantics()
	g := tree.Find(ui.RoleRadioGroup, "Вид")
	if g == nil || len(g.Children) != 3 {
		t.Fatalf("group in\n%s", tree)
	}
	a, b := g.Children[0].Bounds, g.Children[1].Bounds
	if a.W() != b.W() || a.X1-1 != b.X0 || a.H() != 40 {
		t.Errorf("segments %v and %v: want equal widths overlapping by 1", a, b)
	}
	w.click(center(tree.Find(ui.RoleRadioButton, "Плитка из многих")))
	if v != "grid" || w.find(ui.RoleRadioButton, "Плитка из многих").Checked != ui.Checked {
		t.Errorf("selected %q", v)
	}
	w.click(center(tree.Find(ui.RoleRadioButton, "Дерево")))
	if v != "grid" {
		t.Errorf("a disabled segment selected")
	}
	rtl = true
	w.Invalidate()
	w.frame()
	g = w.find(ui.RoleRadioGroup, "Вид")
	if g.Children[0].Bounds.X0 <= g.Children[2].Bounds.X0 {
		t.Errorf("RTL keeps the first segment on the left")
	}
}

var sorts = []m3.Option[string]{{Value: "name", Label: "По имени"}, {Value: "date", Label: "По дате"},
	{Value: "type", Label: "По типу", Disabled: true}, {Value: "size", Label: "По размеру"}}

func TestDropdown(t *testing.T) {
	v := "date"
	w := newWin(t, fn(func() ui.Node {
		return ui.Column(
			m3.Dropdown[string]{Label: "Сортировка", Value: v, Options: sorts, OnChange: func(s string) { v = s },
				Supporting: "Порядок"},
			m3.Button{Label: "Ниже", OnClick: func() {}},
		)
	}), 400, 400, false)
	cb := w.find(ui.RoleComboBox, "Сортировка")
	if cb == nil || cb.Value != "По дате" || cb.Description != "Порядок" || cb.Bounds.H() != 56 {
		t.Fatalf("combobox: %v\n%s", cb, w.Semantics())
	}
	w.click(center(cb))
	m := w.find(ui.RoleMenu, "")
	if m == nil || len(m.Children) != 4 {
		t.Fatalf("no menu of four in\n%s", w.Semantics())
	}
	if m.Bounds.Y0 != cb.Bounds.Y1 || m.Bounds.W() < cb.Bounds.W() {
		t.Errorf("menu %v under field %v", m.Bounds, cb.Bounds)
	}
	// The selected item has the focus; Down skips the disabled one.
	if f := w.focused(); f == nil || f.Label != "По дате" || !f.Selected {
		t.Fatalf("focus on %v", f)
	}
	w.key(key.Down)
	if f := w.focused(); f.Label != "По размеру" {
		t.Errorf("Down went to %q", f.Label)
	}
	w.key(key.Enter)
	if v != "size" || w.find(ui.RoleMenu, "") != nil {
		t.Errorf("Enter picked %q, menu still open: %v", v, w.find(ui.RoleMenu, "") != nil)
	}
	w.frame()
	if f := w.focused(); f == nil || f.Role != ui.RoleComboBox {
		t.Errorf("focus after picking: %v", f)
	}
	// Down opens, Escape closes; a press outside closes too.
	w.key(key.Down)
	if w.find(ui.RoleMenu, "") == nil {
		t.Fatal("Down did not open")
	}
	w.key(key.Escape)
	w.frame()
	if w.find(ui.RoleMenu, "") != nil || w.focused().Role != ui.RoleComboBox {
		t.Error("Escape did not close and return the focus")
	}
	w.click(center(w.find(ui.RoleComboBox, "Сортировка")))
	w.click(390, 390)
	if w.find(ui.RoleMenu, "") != nil {
		t.Error("an outside press did not close")
	}
	// A click on an item over the button below picks it.
	w.click(center(w.find(ui.RoleComboBox, "Сортировка")))
	w.click(center(w.find(ui.RoleMenuItem, "По имени")))
	if v != "name" {
		t.Errorf("click picked %q", v)
	}
}

func TestDropdownOpen(t *testing.T) {
	v := "date"
	root := fn(func() ui.Node {
		th := theme.Default(false)
		return theme.Provide(th, ui.Box{Width: ui.Inf, Height: ui.Inf, Color: th.Colors.Surface, Padding: ui.All(16),
			Child: ui.Column(
				m3.Dropdown[string]{Kind: m3.OutlinedField, Label: "Сортировка", Value: v, Options: sorts,
					OnChange: func(s string) { v = s }, Leading: icons.Sort},
				m3.Text{Text: "Текст под меню"},
			)})
	})
	w := newWin(t, root, 320, 300, false)
	w.click(center(w.find(ui.RoleComboBox, "Сортировка")))
	w.animate()
	snapshot(t, "dropdown-open", render(w.frame(), 320, 300))
}

func TestSelectRow(t *testing.T) {
	v := "name"
	w := newWin(t, fn(func() ui.Node {
		return ui.Column(m3.SelectRow[string]{Headline: "Сортировка", Value: v, Options: sorts, OnChange: func(s string) { v = s }})
	}), 500, 400, false)
	r := w.find(ui.RoleComboBox, "Сортировка")
	if r == nil || r.Value != "По имени" || r.Bounds.H() != 56 || len(r.Children) != 0 {
		t.Fatalf("row: %v", r)
	}
	w.click(center(r))
	m := w.find(ui.RoleMenu, "")
	if m == nil || m.Bounds.X1 != r.Bounds.X1 {
		t.Fatalf("menu %v not at the row's end %v", m, r)
	}
	w.click(center(w.find(ui.RoleMenuItem, "По дате")))
	if v != "date" {
		t.Errorf("picked %q", v)
	}
}

func TestStepper(t *testing.T) {
	v := 2.0
	w := newWin(t, fn(func() ui.Node {
		return m3.Stepper{Label: "Сеансов", Value: v, Min: 1, Max: 3, OnChange: func(x float64) { v = x }}
	}), 300, 100, false)
	s := w.find(ui.RoleSpinButton, "Сеансов")
	if s == nil || s.Value != "2" || s.Range != (ui.Range{Min: 1, Max: 3, Now: 2}) {
		t.Fatalf("stepper: %v\n%s", s, w.Semantics())
	}
	w.click(center(w.find(ui.RoleButton, "+")))
	if v != 3 || !w.find(ui.RoleButton, "+").Disabled {
		t.Errorf("+ gave %g; + enabled at the max", v)
	}
	// Keys from the − button; at the bound the focus stays inside.
	w.tab()
	if f := w.focused(); f == nil || f.Label != "−" {
		t.Fatalf("focus on %v", f)
	}
	w.key(key.Down)
	w.key(key.Down)
	w.key(key.Down)
	if v != 1 {
		t.Errorf("Down three times gave %g", v)
	}
	if f := w.focused(); f == nil || f.Label != "+" {
		t.Errorf("focus after − was disabled: %v", f)
	}
	w.key(key.End)
	w.Act(w.find(ui.RoleSpinButton, "Сеансов").ID, ui.ActionDecrement)
	if v != 2 {
		t.Errorf("End then decrement gave %g", v)
	}
}

func TestSwitchAndActionRows(t *testing.T) {
	on, acted := false, 0
	w := newWin(t, fn(func() ui.Node {
		return ui.Column(
			m3.SwitchRow{Headline: "Автоподключение", Supporting: "При запуске", Checked: on, OnChange: func(v bool) { on = v }},
			m3.ActionRow{Headline: "Ключ", Action: "Удалить", OnAction: func() { acted++ }},
		)
	}), 500, 300, false)
	sw := w.find(ui.RoleSwitch, "Автоподключение")
	if sw == nil || sw.Description != "При запуске" || sw.Bounds.H() != 72 {
		t.Fatalf("switch row: %v\n%s", sw, w.Semantics())
	}
	w.click(sw.Bounds.X0+30, (sw.Bounds.Y0+sw.Bounds.Y1)/2)
	if !on {
		t.Error("a click on the row did not switch")
	}
	if s := w.Semantics().String(); !strings.Contains(s, `listitem`) || !strings.Contains(s, `button "Удалить"`) {
		t.Errorf("action row:\n%s", s)
	}
	w.click(center(w.find(ui.RoleButton, "Удалить")))
	if acted != 1 {
		t.Errorf("%d actions", acted)
	}
}

func TestEditRow(t *testing.T) {
	name := "srv-01"
	w := newWin(t, fn(func() ui.Node {
		return ui.Column(
			m3.EditRow{Headline: "Имя хоста", Value: name, OnChange: func(s string) { name = s },
				Validate: func(s string) string {
					if s == "" {
						return "Пусто"
					}
					return ""
				}},
			m3.Button{Label: "Другое", OnClick: func() {}},
		)
	}), 500, 300, false)
	r := w.find(ui.RoleButton, "Имя хоста")
	if r == nil || r.Value != "srv-01" {
		t.Fatalf("row: %v\n%s", r, w.Semantics())
	}
	edit := func() *ui.SemNode { return w.find(ui.RoleTextField, "Имя хоста") }
	w.click(center(r))
	if f := edit(); f == nil || !f.Focused || f.Value != "srv-01" {
		t.Fatalf("editing: %v", f)
	}
	w.Event(ui.TextEvent{Text: "x"})
	w.frame()
	w.key(key.Enter)
	if name != "srv-01x" || edit() != nil {
		t.Fatalf("Enter committed %q, still editing %v", name, edit() != nil)
	}
	if f := w.focused(); f == nil || f.Label != "Имя хоста" {
		t.Errorf("focus after commit: %v", f)
	}
	// F2 edits, Escape drops the change.
	w.key(key.F2)
	w.Event(ui.TextEvent{Text: "y"})
	w.frame()
	w.key(key.Escape)
	if name != "srv-01x" || edit() != nil {
		t.Errorf("Escape kept %q", name)
	}
	// An invalid value keeps the field open with the error.
	w.key(key.F2)
	w.key(key.Home)
	w.Event(ui.KeyEvent{Key: key.End, Mods: key.ModShift, Pressed: true, Time: w.now})
	w.key(key.Delete)
	w.key(key.Enter)
	if f := edit(); f == nil || f.Description != "Пусто" || name != "srv-01x" {
		t.Fatalf("invalid commit: %v, name %q", f, name)
	}
	// Leaving the field commits a valid value.
	w.Event(ui.TextEvent{Text: "db"})
	w.frame()
	w.click(center(w.find(ui.RoleButton, "Другое")))
	if name != "db" || edit() != nil {
		t.Errorf("leaving committed %q, editing %v", name, edit() != nil)
	}
}

// TestEditRowAction shows an inherited value, resets the row with its
// action, and keeps a password out of sight.
func TestEditRowAction(t *testing.T) {
	port, secret := "2222", "hunter2"
	w := newWin(t, fn(func() ui.Node {
		col := ui.Column(
			m3.EditRow{Headline: "Порт", Value: port, Placeholder: "22 — из папки «Клиенты»", OnChange: func(s string) { port = s },
				Action: icons.Undo, ActionLabel: "Взять из папки", OnAction: func() { port = "" }},
			m3.EditRow{Headline: "Пароль", Value: secret, Password: true, OnChange: func(s string) { secret = s }},
		)
		col.Cross = ui.Stretch
		return ui.Box{Width: 400, Child: col}
	}), 400, 300, false)
	reset := w.find(ui.RoleButton, "Взять из папки")
	if reset == nil {
		t.Fatalf("no action button:\n%s", w.Semantics())
	}
	w.click(center(reset))
	if port != "" {
		t.Errorf("the action did not reset the port: %q", port)
	}
	if w.find(ui.RoleButton, "Порт") == nil || w.find(ui.RoleTextField, "Порт") != nil {
		t.Errorf("the action started editing:\n%s", w.Semantics())
	}
	if !strings.Contains(w.Semantics().String(), "22 — из папки") {
		t.Errorf("the inherited value is not shown:\n%s", w.Semantics())
	}
	pw := w.find(ui.RoleButton, "Пароль")
	if pw == nil || pw.Value != "" || !pw.Password || strings.Contains(w.Semantics().String(), "hunter2") {
		t.Errorf("password row: %+v", pw)
	}
	w.click(center(pw))
	f := w.find(ui.RoleTextField, "Пароль")
	if f == nil || !f.Password {
		t.Fatalf("password edit field: %+v\n%s", f, w.Semantics())
	}
}
