package m3_test

import (
	"testing"
	"time"

	"github.com/mago-ui/mago/m3"
	"github.com/mago-ui/mago/magotest"
	"github.com/mago-ui/mago/ui"
)

// A vault that locks itself: when the screen locks, and after five
// minutes without its user. Every OnSession hears the change, and one
// that left the tree no longer does.
func TestOnSession(t *testing.T) {
	locked, other, shown := false, 0, true
	var env *ui.Env
	w := magotest.New(t, page(func() ui.Node {
		return ui.Builder(func(cx *ui.Ctx) ui.Node {
			env = cx.Env()
			label := "Secrets"
			if locked {
				label = "Locked"
			}
			var extra ui.Node = ui.Column()
			if shown {
				extra = ui.OnSession{Do: func(ui.SessionChange) { other++ }, Child: m3.Text{Text: "Status"}}
			}
			return ui.OnSession{Do: func(c ui.SessionChange) {
				if c == ui.SessionLock || c == ui.SessionSleep {
					locked = true
				}
			}, Child: ui.Column(m3.Text{Text: label}, extra)}
		})
	}), magotest.Options{})
	if env.IdleTime != nil {
		t.Error("the test window says an idle time before SetIdleTime")
	}
	w.ChangeSession(ui.SessionLock)
	if w.FindText("Locked") == nil || other != 1 {
		t.Errorf("after the lock: other %d\n%s", other, w.Semantics())
	}
	shown, locked = false, false
	w.Invalidate()
	w.Frame()
	w.ChangeSession(ui.SessionUnlock)
	if other != 1 || locked {
		t.Errorf("after the unlock: other %d, locked %v", other, locked)
	}

	w.SetIdleTime(6 * time.Minute)
	if d, ok := env.IdleTime(); !ok || d < 5*time.Minute {
		t.Errorf("idle %v, %v", d, ok)
	}
}
