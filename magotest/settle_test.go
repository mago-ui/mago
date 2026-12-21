package magotest_test

import (
	"testing"
	"time"

	"github.com/mago-ui/mago/m3"
	"github.com/mago-ui/mago/magotest"
	"github.com/mago-ui/mago/ui"
)

type screen func() ui.Node

func (s screen) Build() ui.Node { return s() }

// Settle ends the animations, which ask for their frames with
// Ctx.RedrawAt, and leaves a snackbar's timer alone.
func TestSettle(t *testing.T) {
	tab, open := 0, true
	w := magotest.New(t, screen(func() ui.Node {
		return ui.Column(m3.Tabs{Selected: tab, OnSelect: func(i int) { tab = i }, Tabs: []m3.Tab{{Label: "One"}, {Label: "Two"}}},
			m3.Snackbar{Open: open, Text: "Deleted", Action: "Undo", OnClose: func() { open = false }})
	}), magotest.Options{Width: 400, Height: 300})
	w.Click(w.Get(ui.RoleTab, "Two"))
	w.Settle()
	settled := w.Image()
	if !open {
		t.Fatal("the snackbar closed while settling")
	}
	w.Advance(time.Second)
	if later := w.Image(); string(settled.Pix) != string(later.Pix) {
		t.Error("the window still moves after Settle")
	}
	w.Advance(15 * time.Second)
	if open {
		t.Error("the snackbar did not close itself")
	}
}
