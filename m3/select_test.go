package m3_test

import (
	"testing"

	"github.com/mago-ui/mago/m3"
	"github.com/mago-ui/mago/magotest"
	"github.com/mago-ui/mago/paint"
	"github.com/mago-ui/mago/ui"
	"github.com/mago-ui/mago/ui/key"
)

type page func() ui.Node

func (p page) Build() ui.Node { return p() }

func clipboard(t *testing.T, w *magotest.Window) string {
	t.Helper()
	s, _ := w.Env().Clipboard.ReadText()
	return s
}

// A selectable text: drag, double and triple click, the keys, the
// context menu; it is no Tab stop, and plain text takes no focus.
func TestSelectableText(t *testing.T) {
	w := magotest.New(t, page(func() ui.Node {
		col := ui.Column(
			m3.TextField{Label: "Before", Value: new(string)},
			m3.Text{Text: "Copy this address: srv-01.example.org", Selectable: true},
			m3.Text{Text: "Plain text"},
			m3.TextField{Label: "After", Value: new(string)},
		)
		col.Gap = 16
		return ui.Pad(ui.All(16), col)
	}), magotest.Options{Width: 500, Height: 300})
	txt := w.Get(ui.RoleText, "Copy this address: srv-01.example.org")
	b := txt.Bounds
	y := (b.Y0 + b.Y1) / 2

	// A drag from the start selects; the keys copy it.
	w.Drag(paint.Pt(b.X0+1, y), paint.Pt(b.X0+30, y))
	if f := w.Focused(); f == nil || f.Label != txt.Label {
		t.Fatalf("the text did not take the focus: %v", f)
	}
	w.Press(key.C, key.ModCtrl)
	if got := clipboard(t, w); got == "" || got[:2] != "Co" {
		t.Errorf("a drag copied %q", got)
	}
	// A double click selects a word, Ctrl+A everything.
	w.DoubleClick(txt)
	w.Press(key.C, key.ModCtrl)
	if got := clipboard(t, w); got == "" || len(got) > 20 {
		t.Errorf("a double click copied %q", got)
	}
	w.Press(key.A, key.ModCtrl)
	w.Press(key.C, key.ModCtrl)
	if got := clipboard(t, w); got != txt.Label {
		t.Errorf("Select All copied %q", got)
	}

	// The context menu copies the selection.
	_ = w.Env().Clipboard.WriteText("")
	w.ClickAt(paint.Pt(b.X0+40, y), ui.ButtonRight)
	w.Settle()
	w.Click(w.Get(ui.RoleMenuItem, "Copy Ctrl+C"))
	w.Settle()
	if got := clipboard(t, w); got != txt.Label {
		t.Errorf("the menu copied %q", got)
	}

	// Tab goes from field to field, past the text.
	w.Click(w.Get(ui.RoleTextField, "Before"))
	w.Press(key.Tab)
	if f := w.Focused(); f == nil || f.Label != "After" {
		t.Errorf("Tab went to %v", f)
	}
	// Plain text takes no focus.
	w.Click(w.Get(ui.RoleText, "Plain text"))
	if f := w.Focused(); f != nil && f.Label == "Plain text" {
		t.Error("plain text took the focus")
	}
}

// The context menu of a text field: Cut, Copy, Paste and Select All act
// on the field, by the platform's keys; a password cannot be copied out,
// and a disabled field has no menu.
func TestFieldMenu(t *testing.T) {
	value, secret := "hello world", "hunter2"
	w := magotest.New(t, page(func() ui.Node {
		col := ui.Column(
			m3.TextField{Label: "Name", Value: &value},
			m3.TextField{Label: "Password", Value: &secret, Input: ui.InputPassword},
			m3.TextField{Label: "Off", Value: new(string), Disabled: true},
		)
		col.Gap = 16
		return ui.Pad(ui.All(16), col)
	}), magotest.Options{Width: 500, Height: 400})
	field := w.Get(ui.RoleTextField, "Name")
	right := func(n *ui.SemNode) {
		t.Helper()
		w.ClickAt(paint.Pt((n.Bounds.X0+n.Bounds.X1)/2, (n.Bounds.Y0+n.Bounds.Y1)/2), ui.ButtonRight)
		w.Settle()
	}
	choose := func(label string) {
		t.Helper()
		w.Click(w.Get(ui.RoleMenuItem, label))
		w.Settle()
	}

	right(field)
	if f := w.Focused(); f == nil || f.Role != ui.RoleMenuItem {
		t.Fatalf("no menu, the focus is on %v", f)
	}
	for _, l := range []string{"Cut Ctrl+X", "Copy Ctrl+C", "Paste Ctrl+V", "Select All Ctrl+A"} {
		w.Get(ui.RoleMenuItem, l)
	}
	choose("Select All Ctrl+A")
	right(field) // in the selection: it stays
	choose("Copy Ctrl+C")
	if got := clipboard(t, w); got != "hello world" {
		t.Errorf("copied %q", got)
	}
	right(field)
	choose("Cut Ctrl+X")
	if value != "" || clipboard(t, w) != "hello world" {
		t.Errorf("after Cut: field %q, clipboard %q", value, clipboard(t, w))
	}
	_ = w.Env().Clipboard.WriteText("pasted")
	right(field)
	choose("Paste Ctrl+V")
	if value != "pasted" {
		t.Errorf("after Paste: %q", value)
	}
	// Shift+F10 opens it from the keyboard.
	w.Press(key.F10, key.ModShift)
	w.Settle()
	if f := w.Focused(); f == nil || f.Role != ui.RoleMenuItem {
		t.Errorf("Shift+F10: the focus is on %v", f)
	}
	w.Press(key.Escape)
	w.Settle()

	right(w.Get(ui.RoleTextField, "Password"))
	if !w.Get(ui.RoleMenuItem, "Copy Ctrl+C").Disabled || !w.Get(ui.RoleMenuItem, "Cut Ctrl+X").Disabled {
		t.Error("a password can be copied from its menu")
	}
	w.Press(key.Escape)
	w.Settle()

	right(w.Get(ui.RoleTextField, "Off"))
	if w.Find(ui.RoleMenuItem, "Paste Ctrl+V") != nil {
		t.Error("a disabled field has a menu")
	}
}

// One selection on the screen at a time: selecting in another text, or
// a press elsewhere, drops it.
func TestOneSelection(t *testing.T) {
	w := magotest.New(t, page(func() ui.Node {
		col := ui.Column(m3.Text{Text: "First text", Selectable: true}, m3.Text{Text: "Second text", Selectable: true},
			m3.Button{Label: "Elsewhere", OnClick: func() {}})
		col.Gap = 16
		return ui.Pad(ui.All(16), col)
	}), magotest.Options{Width: 400, Height: 300})
	copied := func() string {
		w.Press(key.C, key.ModCtrl)
		return clipboard(t, w)
	}
	w.Click(w.Get(ui.RoleText, "First text"))
	w.Press(key.A, key.ModCtrl)
	w.Click(w.Get(ui.RoleText, "Second text"))
	w.Press(key.A, key.ModCtrl)
	if got := copied(); got != "Second text" {
		t.Errorf("copied %q", got)
	}
	before := w.Image()
	w.Click(w.Get(ui.RoleText, "First text")) // no selection in it, and none left in the second
	_ = w.Env().Clipboard.WriteText("")
	if got := copied(); got != "" {
		t.Errorf("a click left %q selected", got)
	}
	w.Click(w.Get(ui.RoleText, "Second text"))
	w.Press(key.A, key.ModCtrl)
	w.Click(w.Get(ui.RoleButton, "Elsewhere"))
	w.Settle()
	if after := w.Image(); string(after.Pix) == string(before.Pix) {
		t.Error("the selection is still drawn after a press elsewhere")
	}
}
