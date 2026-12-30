package app

import (
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/mago-ui/mago/internal/platform/headless"
	"github.com/mago-ui/mago/m3"
	"github.com/mago-ui/mago/ui"
)

// TestCloseGuard runs a guarded window on the headless driver: the close
// button, ⌘Q and the title bar's close button ask; the system learns the
// reason; Env.Close closes; a lost display closes without asking.
func TestCloseGuard(t *testing.T) {
	for _, how := range []string{"close button", "quit", "title bar", "lost display"} {
		t.Run(how, func(t *testing.T) {
			d := headless.New(headless.Config{})
			var mu sync.Mutex
			// Ask runs inside the frames Tick draws, which eventually
			// calls with mu held: no mu in the UI.
			var asked atomic.Int32
			var env atomic.Pointer[ui.Env]
			root := rootFn(func() ui.Node {
				return ui.Builder(func(cx *ui.Ctx) ui.Node {
					env.Store(cx.Env())
					return ui.CloseGuard{Reason: "Unsaved changes", Ask: func() bool { asked.Add(1); return false },
						Child: m3.TitleBar{Title: "t", WindowButtons: true}}
				})
			})
			done := make(chan error, 1)
			go func() {
				done <- d.Run(func() {
					if err := run(d, Options{Title: "t", CustomTitleBar: true}, root); err != nil {
						t.Error(err)
					}
				})
			}()
			var w *headless.Window
			eventually(t, &mu, func() bool {
				if ws := d.Windows(); len(ws) > 0 {
					w = ws[0]
				}
				return w != nil
			}, "the window")
			w.Resize(600, 300, 1)
			eventually(t, &mu, func() bool { d.Tick(); return env.Load() != nil && w.Presents() > 0 }, "a frame")
			eventually(t, &mu, func() bool { d.Tick(); return w.CloseGuard() == "Unsaved changes" }, "the reason at the system")

			// closed draws frames for a while and reports whether Run
			// returned meanwhile.
			closed := func() bool {
				for end := time.After(300 * time.Millisecond); ; {
					d.Tick()
					select {
					case err := <-done:
						if err != nil {
							t.Error(err)
						}
						return true
					case <-end:
						return false
					case <-time.After(10 * time.Millisecond):
					}
				}
			}
			switch how {
			case "close button":
				w.RequestClose()
			case "quit":
				d.RequestQuit()
			case "title bar": // what the close button of m3.TitleBar does
				ui.Update(func() { env.Load().Frame.Close() })
			case "lost display":
				w.LoseDisplay()
				if !closed() {
					t.Fatal("the window stayed open without its display")
				}
				if n := asked.Load(); n != 0 {
					t.Errorf("asked %d times without a display", n)
				}
				return
			}
			eventually(t, &mu, func() bool { d.Tick(); return asked.Load() == 1 }, "the question")
			if closed() {
				t.Fatal("the window closed though the guard said no")
			}
			ui.Update(func() { env.Load().Close() })
			if !closed() {
				t.Fatal("Env.Close did not close the window")
			}
		})
	}
}

// TestSession runs a window on the headless driver: a change to the
// session reaches OnSession, and Env.IdleTime asks the driver.
func TestSession(t *testing.T) {
	d := headless.New(headless.Config{})
	d.SetIdleTime(3 * time.Minute)
	var mu sync.Mutex
	var got atomic.Int32
	var env atomic.Pointer[ui.Env]
	root := rootFn(func() ui.Node {
		return ui.Builder(func(cx *ui.Ctx) ui.Node {
			env.Store(cx.Env())
			return ui.OnSession{Do: func(c ui.SessionChange) { got.Store(int32(c)) }, Child: m3.Text{Text: "t"}}
		})
	})
	done := make(chan error, 1)
	go func() {
		done <- d.Run(func() {
			if err := run(d, Options{Title: "t"}, root); err != nil {
				t.Error(err)
			}
		})
	}()
	var w *headless.Window
	eventually(t, &mu, func() bool {
		if ws := d.Windows(); len(ws) > 0 {
			w = ws[0]
		}
		return w != nil
	}, "the window")
	w.Resize(300, 200, 1)
	eventually(t, &mu, func() bool { d.Tick(); return env.Load() != nil }, "a frame")
	d.ChangeSession(ui.SessionSleep)
	eventually(t, &mu, func() bool { d.Tick(); return got.Load() == int32(ui.SessionSleep) }, "the sleep")
	if e := env.Load(); e.IdleTime == nil {
		t.Error("no IdleTime")
	} else if idle, ok := e.IdleTime(); !ok || idle != 3*time.Minute {
		t.Errorf("idle %v, %v", idle, ok)
	}
	w.RequestClose()
	if err := <-done; err != nil {
		t.Fatal(err)
	}
}
