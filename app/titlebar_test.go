package app

import (
	"image"
	"slices"
	"sync"
	"testing"

	"github.com/mago-ui/mago/internal/platform"
	"github.com/mago-ui/mago/internal/platform/headless"
	"github.com/mago-ui/mago/paint"
	"github.com/mago-ui/mago/ui"
)

// TestTitleBar runs a window that draws its own title bar on the
// headless driver: the Env gets the frame and learns that the system
// keeps the edges, the maximize button's area reaches the system in
// device pixels, the system's own buttons reach the Env in logical
// pixels, and the window menu opens where asked.
func TestTitleBar(t *testing.T) {
	d := headless.New(headless.Config{})
	var mu sync.Mutex
	var frame ui.WindowFrame
	var edges bool
	var buttons paint.Rect
	root := rootFn(func() ui.Node {
		return ui.Builder(func(cx *ui.Ctx) ui.Node {
			env := cx.Env()
			mu.Lock()
			frame, edges, buttons = env.Frame, env.SystemEdges, env.SystemButtons
			mu.Unlock()
			return ui.Row(ui.Box{Width: 300, Height: 40},
				ui.TitleBarControl{Control: ui.ControlMaximize, Child: ui.Box{Width: 48, Height: 40}})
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
	w.Resize(800, 400, 2)
	tick := func() bool { d.Tick(); return true }
	eventually(t, &mu, func() bool { tick(); return frame != nil }, "the frame")
	if edges {
		t.Error("system edges before the system said so")
	}
	want := []platform.ControlArea{{Control: platform.ControlMaximize, Rect: image.Rect(600, 0, 696, 80)}}
	eventually(t, &mu, func() bool { tick(); return slices.Equal(w.Controls(), want) }, "the maximize button's area")

	w.SetSystemEdges(true)
	eventually(t, &mu, func() bool { tick(); return edges }, "the system's edges")
	w.SetSystemButtons(image.Rect(14, 12, 140, 44))
	eventually(t, &mu, func() bool { tick(); return buttons == paint.Rect{X0: 7, Y0: 6, X1: 70, Y1: 22} },
		"the system's buttons in logical pixels")

	mu.Lock()
	f := frame
	mu.Unlock()
	ui.Update(func() { f.ShowMenu(paint.Pt(10, 5.4)) })
	eventually(t, &mu, func() bool {
		tick()
		m := w.TitleBarLog().Menus
		return len(m) == 1 && m[0] == image.Pt(20, 11)
	}, "the window menu at 20,11")

	w.RequestClose()
	if err := <-done; err != nil {
		t.Fatal(err)
	}
}
