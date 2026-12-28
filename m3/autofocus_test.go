package m3_test

import (
	"testing"

	"github.com/mago-ui/mago/m3"
	"github.com/mago-ui/mago/magotest"
	"github.com/mago-ui/mago/ui"
	"github.com/mago-ui/mago/ui/key"
)

// AutoFocus focuses the first field as it appears, once: the user moves
// on with Tab and stays there; it focuses again when shown anew, or when
// Again changes.
func TestAutoFocus(t *testing.T) {
	var pass, name string
	shown, tries := true, 0
	w := magotest.New(t, page(func() ui.Node {
		form := ui.Column(
			m3.TextField{Label: "Name", Value: &name},
			ui.AutoFocus{Again: tries, Child: m3.TextField{Label: "Password", Value: &pass, Input: ui.InputPassword}},
		)
		return ui.Column(m3.Button{Label: "Toggle", OnClick: func() { shown = !shown }}, ui.If(shown, form))
	}), magotest.Options{Width: 400, Height: 400})
	focused := func() string {
		if f := w.Focused(); f != nil {
			return f.Label
		}
		return ""
	}
	if got := focused(); got != "Password" {
		t.Fatalf("on start the focus is on %q", got)
	}
	// Tab moves on; a rebuild leaves the focus there.
	w.Press(key.Tab, key.ModShift)
	w.Type("x")
	if got := focused(); got != "Name" {
		t.Errorf("after Shift+Tab and typing, the focus is on %q", got)
	}
	// A new value of Again focuses again: a wrong password.
	tries++
	w.Invalidate()
	w.Frame()
	if got := focused(); got != "Password" {
		t.Errorf("after Again changed, the focus is on %q", got)
	}
	// Hidden and shown anew, it focuses again.
	w.Click(w.Get(ui.RoleButton, "Toggle"))
	w.Click(w.Get(ui.RoleButton, "Toggle"))
	if got := focused(); got != "Password" {
		t.Errorf("shown anew, the focus is on %q", got)
	}
}
