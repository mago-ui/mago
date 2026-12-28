package m3_test

import (
	"testing"

	"github.com/mago-ui/mago/m3"
	"github.com/mago-ui/mago/magotest"
	"github.com/mago-ui/mago/ui"
)

// A window with work to lose asks before it closes: the request opens a
// dialog, Cancel keeps the window, and Close closes it.
func TestCloseGuard(t *testing.T) {
	sessions, asking := 2, false
	var env *ui.Env
	w := magotest.New(t, page(func() ui.Node {
		return ui.Builder(func(cx *ui.Ctx) ui.Node {
			env = cx.Env()
			return ui.CloseGuard{
				Ask: func() bool {
					if sessions == 0 {
						return true
					}
					asking = true
					return false
				},
				Reason: "Sessions are open",
				Child: ui.Column(m3.Text{Text: "Sessions open"},
					m3.Dialog{Open: asking, Headline: "Close the window?", Text: "Two sessions are open.",
						OnDismiss: func() { asking = false },
						Actions: []ui.Node{
							m3.Button{Kind: m3.TextButton, Label: "Cancel", OnClick: func() { asking = false }},
							m3.Button{Kind: m3.TextButton, Label: "Close", OnClick: func() { env.Close() }},
						}}),
			}
		})
	}), magotest.Options{Width: 500, Height: 400})

	w.RequestClose()
	w.Settle()
	if w.Closed() || w.Find(ui.RoleDialog, "Close the window?") == nil {
		t.Fatalf("closed %v, the dialog:\n%s", w.Closed(), w.Semantics())
	}
	w.Click(w.Get(ui.RoleButton, "Cancel"))
	w.Settle()
	if w.Closed() || w.Find(ui.RoleDialog, "Close the window?") != nil {
		t.Errorf("Cancel: closed %v", w.Closed())
	}
	w.RequestClose()
	w.Settle()
	w.Click(w.Get(ui.RoleButton, "Close"))
	if !w.Closed() {
		t.Error("Close did not close the window")
	}

	// With nothing to lose the guard lets it close at once.
	sessions = 0
	w2 := magotest.New(t, page(func() ui.Node {
		return ui.CloseGuard{Ask: func() bool { return sessions == 0 }, Child: m3.Text{Text: "Idle"}}
	}), magotest.Options{})
	w2.RequestClose()
	if !w2.Closed() {
		t.Error("an idle window did not close")
	}
}
