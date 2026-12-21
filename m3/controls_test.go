package m3_test

import (
	"strings"
	"testing"

	"github.com/mago-ui/mago/m3"
	"github.com/mago-ui/mago/m3/icons"
	"github.com/mago-ui/mago/paint"
	"github.com/mago-ui/mago/theme"
	"github.com/mago-ui/mago/ui"
	"github.com/mago-ui/mago/ui/key"
)

func (w *win) key(k key.Code) {
	w.Event(ui.KeyEvent{Key: k, Pressed: true, Time: w.now})
	w.Event(ui.KeyEvent{Key: k, Time: w.now})
	w.frame()
}

// animate draws frames as the elements ask for them, until they stop,
// and reports whether they did within two seconds.
func (w *win) animate() bool {
	for range 125 {
		w.frame()
		if _, ok := w.Wake(); !ok && !w.NeedsFrame() {
			return true
		}
	}
	return false
}

func (w *win) find(r ui.Role, label string) *ui.SemNode {
	return w.Semantics().Find(r, label)
}

func TestCheckbox(t *testing.T) {
	on, files := false, [2]bool{true, false}
	disabled := true
	w := newWin(t, fn(func() ui.Node {
		return ui.Column(
			m3.Checkbox{Label: "Запомнить", Checked: on, OnChange: func(v bool) { on = v }},
			m3.Checkbox{Label: "Все", Checked: files[0] && files[1], Indeterminate: files[0] != files[1],
				OnChange: func(v bool) { files = [2]bool{v, v} }},
			m3.Checkbox{Label: "Нельзя", Checked: disabled, Disabled: true, OnChange: func(v bool) { disabled = v }},
		)
	}), 400, 300, false)
	n := w.find(ui.RoleCheckBox, "Запомнить")
	if n == nil || n.Checked != ui.Unchecked || n.Bounds.H() != 48 {
		t.Fatalf("checkbox: %v", n)
	}
	// A click on the label toggles.
	w.click(n.Bounds.X1-5, (n.Bounds.Y0+n.Bounds.Y1)/2)
	if !on || w.find(ui.RoleCheckBox, "Запомнить").Checked != ui.Checked {
		t.Errorf("label click did not check")
	}
	// Space with keyboard focus toggles back.
	w.Event(ui.KeyEvent{Key: key.Tab, Pressed: true})
	w.key(key.Space)
	if on {
		t.Errorf("Space did not uncheck")
	}
	if m := w.find(ui.RoleCheckBox, "Все"); m.Checked != ui.Mixed {
		t.Errorf("indeterminate shows %v", m.Checked)
	} else {
		w.click(center(m))
		if files != [2]bool{true, true} {
			t.Errorf("a click on a mixed box gave %v, want all checked", files)
		}
	}
	w.click(center(w.find(ui.RoleCheckBox, "Нельзя")))
	if !disabled || !w.find(ui.RoleCheckBox, "Нельзя").Disabled {
		t.Errorf("a disabled checkbox changed")
	}
}

func TestRadioGroup(t *testing.T) {
	v := "ssh"
	w := newWin(t, fn(func() ui.Node {
		return m3.RadioGroup[string]{Label: "Протокол", Value: v, OnChange: func(s string) { v = s },
			Options: []m3.RadioOption[string]{{Value: "ssh", Label: "SSH"}, {Value: "rdp", Label: "RDP"},
				{Value: "telnet", Label: "Telnet", Disabled: true}, {Value: "vnc", Label: "VNC"}}}
	}), 300, 300, false)
	tree := w.Semantics()
	if g := tree.Find(ui.RoleRadioGroup, "Протокол"); g == nil || len(g.Children) != 4 {
		t.Fatalf("no group of four in\n%s", tree)
	}
	if tree.Find(ui.RoleRadioButton, "SSH").Checked != ui.Checked || tree.Find(ui.RoleRadioButton, "RDP").Checked != ui.Unchecked {
		t.Fatalf("selection wrong in\n%s", tree)
	}
	w.click(center(tree.Find(ui.RoleRadioButton, "VNC")))
	if v != "vnc" {
		t.Fatalf("click selected %q", v)
	}
	// The arrows move selection and focus, skip the disabled option and
	// wrap around.
	w.Event(ui.KeyEvent{Key: key.Tab, Pressed: true})
	w.frame()
	for _, step := range []struct {
		k    key.Code
		want string
	}{{key.Down, "rdp"}, {key.Down, "vnc"}, {key.Down, "ssh"}, {key.Up, "vnc"}, {key.Right, "ssh"}} {
		w.key(step.k)
		if v != step.want {
			t.Fatalf("%v selected %q, want %q", step.k, v, step.want)
		}
		label := strings.ToUpper(v)
		if n := w.find(ui.RoleRadioButton, label); !n.Focused || n.Checked != ui.Checked {
			t.Fatalf("%s not focused and checked: %s", label, w.Semantics())
		}
	}
}

func TestRadioGroupRTL(t *testing.T) {
	v := 1
	w := newWin(t, fn(func() ui.Node {
		return ui.Provide(ui.Locale{RTL: true}, m3.RadioGroup[int]{Value: v, OnChange: func(i int) { v = i },
			Options: []m3.RadioOption[int]{{Value: 1, Label: "א"}, {Value: 2, Label: "ב"}}})
	}), 300, 300, false)
	w.Event(ui.KeyEvent{Key: key.Tab, Pressed: true})
	w.frame()
	w.key(key.Left) // forward in a right-to-left layout
	if v != 2 {
		t.Errorf("Left in RTL selected %d", v)
	}
}

func TestSwitch(t *testing.T) {
	on := false
	w := newWin(t, fn(func() ui.Node {
		return m3.Switch{Label: "Wi-Fi", Icons: true, Checked: on, OnChange: func(v bool) { on = v }}
	}), 300, 100, false)
	w.settle()
	n := w.find(ui.RoleSwitch, "Wi-Fi")
	if n == nil || n.Checked != ui.Unchecked {
		t.Fatalf("switch: %v", n)
	}
	w.click(center(n))
	if !on || w.find(ui.RoleSwitch, "Wi-Fi").Checked != ui.Checked {
		t.Fatal("not switched on")
	}
	// The handle slides.
	w.frame()
	if _, ok := w.Wake(); !ok {
		t.Error("the handle does not animate")
	}
	if !w.animate() {
		t.Error("the handle never settles")
	}
	w.Act(w.find(ui.RoleSwitch, "Wi-Fi").ID, ui.ActionActivate)
	if on {
		t.Error("the screen reader action did not switch off")
	}
}

func TestSlider(t *testing.T) {
	v, ended := 2.0, 0
	disabled := false
	var w *win //nolint:staticcheck // the closure uses w
	w = newWin(t, fn(func() ui.Node {
		return ui.Box{Width: 220, Child: m3.Slider{Label: "Качество", Value: v, Min: 0, Max: 10, Step: 1,
			OnChange: func(x float64) { v = x }, OnChangeEnd: func(float64) { ended++ }, Disabled: disabled}}
	}), 300, 100, false)
	n := w.find(ui.RoleSlider, "Качество")
	if n == nil || n.Range != (ui.Range{Min: 0, Max: 10, Now: 2}) || n.Value != "2" {
		t.Fatalf("slider: %v", n)
	}
	// The track runs 10 px in from the ends.
	y := (n.Bounds.Y0 + n.Bounds.Y1) / 2
	at := func(v float32) float32 { return n.Bounds.X0 + 10 + (n.Bounds.W()-20)*v/10 }
	w.click(at(7.4), y)
	if v != 7 || ended != 1 {
		t.Errorf("click gave %g (ended %d), want 7", v, ended)
	}
	// A drag snaps to steps and ends once.
	w.Event(ui.PointerEvent{Kind: ui.PointerPress, Pos: paint.Pt(50, y), Button: ui.ButtonLeft, Buttons: ui.ButtonLeft, Time: w.now})
	w.frame()
	w.Event(ui.PointerEvent{Kind: ui.PointerMove, Pos: paint.Pt(500, y), Buttons: ui.ButtonLeft, Time: w.now})
	w.frame()
	if v != 10 {
		t.Errorf("dragged past the end to %g", v)
	}
	w.Event(ui.PointerEvent{Kind: ui.PointerRelease, Pos: paint.Pt(500, y), Button: ui.ButtonLeft, Time: w.now})
	w.frame()
	if ended != 2 {
		t.Errorf("%d drag ends", ended)
	}
	for _, step := range []struct {
		k    key.Code
		want float64
	}{{key.Home, 0}, {key.Right, 1}, {key.Up, 2}, {key.PageUp, 10}, {key.Left, 9}, {key.End, 10}} {
		w.key(step.k)
		if v != step.want {
			t.Errorf("%v gave %g, want %g", step.k, v, step.want)
		}
	}
	w.Act(w.find(ui.RoleSlider, "Качество").ID, ui.ActionDecrement)
	if v != 9 {
		t.Errorf("decrement gave %g", v)
	}
	disabled = true
	w.Invalidate()
	w.frame()
	w.click(at(0), y)
	w.key(key.Home)
	if v != 9 {
		t.Errorf("a disabled slider moved to %g", v)
	}
}

func TestSliderRTL(t *testing.T) {
	v := 0.5
	w := newWin(t, fn(func() ui.Node {
		return ui.Provide(ui.Locale{RTL: true}, ui.Box{Width: 220, Child: m3.Slider{Value: v, OnChange: func(x float64) { v = x }}})
	}), 300, 100, false)
	w.click(12, 22)
	if v < 0.98 {
		t.Errorf("the left end of an RTL slider gave %g", v)
	}
	w.key(key.Right)
	if v > 0.995 {
		t.Errorf("Right in RTL did not decrease: %g", v)
	}
}

func TestTextField(t *testing.T) {
	host, search, user := "", "старый", "admin"
	var changes []string
	w := newWin(t, fn(func() ui.Node {
		return ui.Column(
			m3.TextField{Label: "Адрес", Value: &host, Supporting: "Имя или IP-адрес",
				OnChange: func(s string) { changes = append(changes, s) }},
			m3.TextField{Kind: m3.OutlinedField, Placeholder: "Поиск", Value: &search,
				Trailing: icons.Close, TrailingLabel: "Очистить", OnTrailing: func() { search = "" }},
			m3.TextField{Label: "Пользователь", Value: &user, Error: "Нет доступа", Disabled: true},
		)
	}), 400, 400, false)
	tree := w.Semantics()
	f := tree.Find(ui.RoleTextField, "Адрес")
	if f == nil || f.Description != "Имя или IP-адрес" || f.Bounds.X0 != 16 {
		t.Fatalf("field: %v in\n%s", f, tree)
	}
	if s := tree.String(); strings.Contains(s, `text "Адрес"`) || strings.Contains(s, `text "Имя`) {
		t.Errorf("the label shows twice to screen readers:\n%s", s)
	}
	// A press in the container, off the input, focuses it.
	w.click(2, 2)
	if !w.find(ui.RoleTextField, "Адрес").Focused {
		t.Fatal("a press on the container did not focus the input")
	}
	w.Event(ui.TextEvent{Text: "srv1"})
	w.frame()
	if host != "srv1" || len(changes) != 1 {
		t.Errorf("typed %q, changes %v", host, changes)
	}
	w.Act(w.find(ui.RoleButton, "Очистить").ID, ui.ActionActivate)
	w.frame()
	if search != "" || w.find(ui.RoleTextField, "Поиск").Value != "" {
		t.Errorf("clear left %q", search)
	}
	d := w.find(ui.RoleTextField, "Пользователь")
	if !d.Disabled || d.Description != "Нет доступа" {
		t.Errorf("disabled field: %v", d)
	}
	w.click(center(d))
	w.Event(ui.TextEvent{Text: "x"})
	w.frame()
	if user != "admin" || w.find(ui.RoleTextField, "Пользователь").Focused {
		t.Errorf("a disabled field took input: %q", user)
	}
}

// TestFieldsFocused draws focused fields with the label up and the
// outline's notch.
func TestFieldsFocused(t *testing.T) {
	a, b := "", "70000"
	root := fn(func() ui.Node {
		th := theme.Default(false)
		col := ui.Column(
			m3.TextField{Label: "Адрес", Value: &a, Placeholder: "example.com"},
			m3.TextField{Kind: m3.OutlinedField, Label: "Порт", Value: &b},
			m3.TextField{Kind: m3.OutlinedField, Label: "Порт", Value: &b, Error: "Число от 1 до 65535"},
			ui.Provide(ui.Locale{RTL: true}, m3.TextField{Kind: m3.OutlinedField, Label: "פורט", Value: &b, Leading: icons.Dns}),
		)
		col.Gap = 12
		return theme.Provide(th, ui.Box{Width: ui.Inf, Height: ui.Inf, Color: th.Colors.Surface, Padding: ui.All(16), Child: col})
	})
	w := newWin(t, root, 320, 320, false)
	w.Event(ui.KeyEvent{Key: key.Tab, Pressed: true})
	w.Env().Behavior.CaretBlink = 0
	if !w.animate() {
		t.Fatal("the label never settles")
	}
	snapshot(t, "fields-focused", render(w.frame(), 320, 320))
}

func TestPasswordField(t *testing.T) {
	pass := ""
	w := newWin(t, fn(func() ui.Node {
		return ui.Column(m3.TextField{Kind: m3.OutlinedField, Label: "Пароль", Value: &pass, Input: ui.InputPassword})
	}), 400, 200, false)
	f := w.find(ui.RoleTextField, "Пароль")
	w.click(center(f))
	w.Event(ui.TextEvent{Text: "s3cret"})
	w.frame()
	f = w.find(ui.RoleTextField, "Пароль")
	if pass != "s3cret" || !f.Password || f.Value != "" {
		t.Fatalf("typed %q; semantics %v", pass, f)
	}
	// The toggle reveals the text and hides it again.
	show := w.find(ui.RoleButton, "Показать пароль")
	if show == nil || show.Checked != ui.NotCheckable && show.Checked != ui.Unchecked {
		t.Fatalf("no toggle:\n%s", w.Semantics())
	}
	w.click(center(show))
	if w.find(ui.RoleButton, "Скрыть пароль") == nil {
		t.Errorf("the toggle did not reveal:\n%s", w.Semantics())
	}
}

// TestPasswordSnapshot draws a password hidden: dots, no text.
func TestPasswordSnapshot(t *testing.T) {
	pass := "s3cret"
	w := newWin(t, themed(func() ui.Node {
		return ui.Column(m3.TextField{Kind: m3.OutlinedField, Label: "Пароль", Value: &pass, Input: ui.InputPassword})
	}), 360, 120, false)
	snapshot(t, "password", render(w.settle(), 360, 120))
}
