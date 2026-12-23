package app

import (
	"sync"
	"testing"
	"time"

	"github.com/mago-ui/mago/internal/platform"
	"github.com/mago-ui/mago/internal/platform/headless"
	"github.com/mago-ui/mago/ui"
)

// TestDefaultFrame runs a window on a system that draws no frames, as
// GNOME does: a program that does not draw its title bar gets one, with
// the window's buttons. Elsewhere, and in a program that draws its own,
// nothing is added.
func TestDefaultFrame(t *testing.T) {
	for _, c := range []struct {
		name          string
		noFrames, own bool
		want          bool
	}{
		{"no frames", true, false, true},
		{"no frames, its own bar", true, true, false},
		{"frames", false, false, false},
	} {
		t.Run(c.name, func(t *testing.T) {
			d := headless.New(headless.Config{ClientDecorations: c.noFrames})
			var mu sync.Mutex
			built := false
			root := rootFn(func() ui.Node {
				mu.Lock()
				built = true
				mu.Unlock()
				return ui.Box{}
			})
			done := make(chan error, 1)
			go func() {
				done <- d.Run(func() {
					if err := run(d, Options{Title: "Notes", CustomTitleBar: c.own}, root); err != nil {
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
			w.Resize(600, 400, 1)
			eventually(t, &mu, func() bool { d.Tick(); return built && w.Presents() > 0 }, "a frame")
			// The title bar's maximize button is the system's to know.
			var controls []platform.ControlArea
			for range 20 {
				d.Tick()
				controls = w.Controls()
				time.Sleep(5 * time.Millisecond)
			}
			if got := len(controls) == 1 && controls[0].Control == platform.ControlMaximize; got != c.want {
				t.Errorf("a title bar: %v, want %v (controls %v)", got, c.want, controls)
			}
			w.RequestClose()
			select {
			case err := <-done:
				if err != nil {
					t.Fatal(err)
				}
			case <-time.After(5 * time.Second):
				t.Fatal("the window did not close")
			}
		})
	}
}
