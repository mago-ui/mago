package ui

import (
	"image"
	"time"

	"github.com/mago-ui/mago/internal/platform"
	"github.com/mago-ui/mago/paint"
)

// InputCapture is input an element takes from the system while it has
// the keyboard focus: the view of a remote screen or a virtual machine.
// The system may refuse it, ask the user, or end it on its own;
// Env.Captured says what holds.
type InputCapture struct {
	// Keys sends the system's shortcuts (Alt+Tab, the Windows or Super
	// key) to the element as ordinary key events.
	Keys bool
	// Pointer keeps the pointer in the element (PointerConfine) or holds
	// it hidden in place (PointerLock), with RelativeMotionEvents.
	Pointer PointerCapture
}

// PointerCapture is how an element holds the pointer.
type PointerCapture = platform.PointerCapture

// Pointer captures.
const (
	PointerFree    = platform.PointerFree
	PointerConfine = platform.PointerConfine
	PointerLock    = platform.PointerLock
)

// RelativeMotionEvent is motion of the pointer device while the pointer
// is held, unbound by the screen's edges. It goes to the focused
// element.
type RelativeMotionEvent struct {
	// Delta is the motion in logical pixels with the system's pointer
	// acceleration; Raw is in the device's own units, without it.
	Delta, Raw paint.Point
	Time       time.Duration
}

func (RelativeMotionEvent) isEvent() {}

// CursorImage is a picture shown as the pointer: the cursor of a remote
// machine. Its pixels are logical pixels; Hot is the point that points.
// Keep the same *CursorImage while the picture stays: a new one is sent
// to the system again.
type CursorImage struct {
	Image image.Image
	Hot   image.Point
}

// SetInputCapture asks for c while the element has the keyboard focus.
func (cx *Ctx) SetInputCapture(c InputCapture) { cx.inputCapture = c }

// SetCursorImage shows img as the pointer over the element in place of
// a cursor shape; nil leaves the shape.
func (cx *Ctx) SetCursorImage(img *CursorImage) { cx.cursorImg = img }

// InputCapture returns what the focused element asks to capture, and
// its box in device pixels of the window, where a confined pointer is
// kept.
func (w *Window) InputCapture() (InputCapture, paint.Rect) {
	c := w.focus
	if c == nil || !c.mounted || c.inputCapture == (InputCapture{}) {
		return InputCapture{}, paint.Rect{}
	}
	return c.inputCapture, c.xf.TransformRect(paint.Rect{X1: c.size.W, Y1: c.size.H})
}

// CursorImage returns the cursor image the hovered elements ask for, or
// nil for the shape Cursor returns.
func (w *Window) CursorImage() *CursorImage {
	if c := w.cursorOwner(); c != nil {
		return c.cursorImg
	}
	return nil
}
