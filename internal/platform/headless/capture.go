package headless

import (
	"image"

	"github.com/mago-ui/mago/internal/platform"
)

// The headless system grants every capture at once; tests end one with
// EndCapture, as a user switching away does.

// SetCapture implements platform.Capturer.
func (w *Window) SetCapture(c platform.Capture) {
	defer w.lock()()
	w.capture = c
	w.grant(platform.CaptureEvent{Window: w, Keys: c.Keys && !w.denyKeys, Pointer: c.Pointer,
		NeedsPermission: c.Keys && w.denyKeys})
}

// DenyKeys makes the system refuse the keys of a capture as needing the
// user's permission, as macOS does without it.
func (w *Window) DenyKeys(deny bool) {
	defer w.lock()()
	w.denyKeys = deny
	c := w.capture
	w.grant(platform.CaptureEvent{Window: w, Keys: c.Keys && !deny, Pointer: c.Pointer, NeedsPermission: c.Keys && deny})
}

func (w *Window) grant(e platform.CaptureEvent) {
	if e != w.granted {
		w.granted = e
		w.push(e)
	}
}

// SetCursorImage implements platform.Capturer.
func (w *Window) SetCursorImage(img image.Image, hot image.Point) {
	defer w.lock()()
	w.cursorImg, w.cursorHot = img, hot
}

// Capture returns what the application asks to capture.
func (w *Window) Capture() platform.Capture {
	defer w.lock()()
	return w.capture
}

// Granted returns what the system grants now.
func (w *Window) Granted() platform.CaptureEvent {
	defer w.lock()()
	return w.granted
}

// EndCapture ends the capture as the system does on its own; the
// application's request stays.
func (w *Window) EndCapture() {
	defer w.lock()()
	w.grant(platform.CaptureEvent{Window: w})
}

// CursorImage returns the cursor image and its hot spot, nil for the
// shape.
func (w *Window) CursorImage() (image.Image, image.Point) {
	defer w.lock()()
	return w.cursorImg, w.cursorHot
}

// RelativeMotion plays motion of the pointer device while the pointer is
// held: raw units equal pixels.
func (w *Window) RelativeMotion(dx, dy float32) {
	defer w.lock()()
	if w.granted.Pointer != platform.PointerFree {
		w.push(platform.RelativeMotionEvent{Window: w, DX: dx, DY: dy, RawDX: dx, RawDY: dy, Time: w.d.clock})
	}
}
