package app

import (
	"image"
	"sync"
	"testing"
	"time"

	"github.com/mago-ui/mago/internal/platform"
	"github.com/mago-ui/mago/internal/platform/headless"
	"github.com/mago-ui/mago/ui"
)

// TestInputCapture runs a remote screen on the headless driver: a click
// focuses the surface, which asks for the keys and a locked pointer; the
// system grants them, motion comes as relative events, the remote cursor
// is shown, and the system ending the capture reaches the Env.
func TestInputCapture(t *testing.T) {
	d := headless.New(headless.Config{})
	var mu sync.Mutex
	var granted ui.InputCapture
	var needs bool
	var moved []ui.RelativeMotionEvent
	cursor := &ui.CursorImage{Image: image.NewRGBA(image.Rect(0, 0, 12, 12)), Hot: image.Pt(1, 1)}
	fb := ui.NewFramebuffer(100, 50)
	root := rootFn(func() ui.Node {
		return ui.Builder(func(cx *ui.Ctx) ui.Node {
			mu.Lock()
			granted, needs = cx.Env().Captured, cx.Env().CaptureNeedsPermission
			mu.Unlock()
			return ui.Surface{Buffer: fb, Fit: ui.FitContain, Label: "Удалённый экран",
				Capture: ui.InputCapture{Keys: true, Pointer: ui.PointerLock}, Cursor: cursor,
				OnRelative: func(e ui.RelativeMotionEvent) { mu.Lock(); moved = append(moved, e); mu.Unlock() }}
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
	w.Resize(400, 200, 2) // the surface scales 100×50 to 200×100 logical: 2 logical px a pixel
	tick := func() bool { d.Tick(); return true }
	eventually(t, &mu, func() bool { tick(); return w.Presents() > 0 }, "a frame")
	if c := w.Capture(); c != (platform.Capture{}) {
		t.Errorf("captured %+v before the surface had the focus", c)
	}

	w.Focus(true)
	w.Click(200, 100)
	eventually(t, &mu, func() bool { tick(); return granted.Keys && granted.Pointer == ui.PointerLock }, "the capture granted")
	if c := w.Capture(); !c.Keys || c.Pointer != platform.PointerLock {
		t.Errorf("asked %+v", c)
	}
	if img, hot := w.CursorImage(); img != cursor.Image || hot != cursor.Hot {
		t.Errorf("cursor image %v at %v", img, hot)
	}

	w.RelativeMotion(8, -4) // physical pixels: 4, -2 logical, 2, -1 framebuffer pixels
	eventually(t, &mu, func() bool { tick(); return len(moved) == 1 }, "relative motion")
	mu.Lock()
	m := moved[0]
	mu.Unlock()
	if m.Delta.X != 2 || m.Delta.Y != -1 || m.Raw.X != 8 {
		t.Errorf("motion %+v, want 2, -1 framebuffer pixels and raw 8", m)
	}

	w.DenyKeys(true) // macOS without the permission for accessibility
	eventually(t, &mu, func() bool { tick(); return !granted.Keys && needs }, "the permission asked")
	w.DenyKeys(false)
	eventually(t, &mu, func() bool { tick(); return granted.Keys && !needs }, "the permission given")

	w.EndCapture()
	eventually(t, &mu, func() bool { tick(); return !granted.Keys && granted.Pointer == ui.PointerFree }, "the end in the Env")

	w.RequestClose()
	select {
	case err := <-done:
		if err != nil {
			t.Fatal(err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("the application did not end")
	}
}
