package platform

import (
	"image"
	"time"
)

// Capturer is a Window that can take input the system keeps for itself:
// for a remote screen, a virtual machine or a game. Drivers that can do
// so implement it. The system may refuse a capture, ask the user first
// or end it (the user switched away, pressed the compositor's escape
// shortcut): CaptureEvent reports what holds.
type Capturer interface {
	// SetCapture asks for c in place of the capture asked before; the
	// zero Capture releases everything.
	SetCapture(Capture)
	// SetCursorImage shows img as the pointer over the window, with its
	// hot spot at hot, in place of the SetCursor shape: the cursor of a
	// remote machine. Its pixels are logical units. nil goes back to the
	// shape.
	SetCursorImage(img image.Image, hot image.Point)
}

// Capture is what a window asks to take.
type Capture struct {
	// Keys sends the system's shortcuts (Alt+Tab, the Windows or Super
	// key, Alt+F4) to the window while it has the keyboard focus, as
	// ordinary KeyEvents.
	Keys bool
	// Pointer keeps the pointer in the window.
	Pointer PointerCapture
	// Area is where PointerConfine keeps the pointer, in physical pixels
	// of the window; empty means the whole window.
	Area image.Rectangle
}

// PointerCapture is how a window holds the pointer.
type PointerCapture uint8

// Pointer captures.
const (
	PointerFree PointerCapture = iota
	// PointerConfine keeps the pointer inside Capture.Area; it moves
	// and reports positions as usual.
	PointerConfine
	// PointerLock hides the pointer and holds it in place: motion comes
	// as RelativeMotionEvents only.
	PointerLock
)

// CaptureEvent reports what the system grants a window now: after
// SetCapture, and when it starts or ends a capture on its own (the window
// lost the focus, the user ended it).
type CaptureEvent struct {
	Window  Window
	Keys    bool
	Pointer PointerCapture
	// NeedsPermission is set when the keys are refused until the user
	// allows them: on macOS, the application in System Settings,
	// Privacy & Security, Accessibility.
	NeedsPermission bool
}

// RelativeMotionEvent is motion of the pointer device not bound by the
// screen's edges, while the pointer is locked (and on Wayland while it
// is confined too).
type RelativeMotionEvent struct {
	Window Window
	// DX and DY are the motion in physical pixels, with the system's
	// pointer acceleration.
	DX, DY float32
	// RawDX and RawDY are the motion in the device's own units, without
	// acceleration: what games and virtual machines want.
	RawDX, RawDY float32
	Time         time.Duration
}

func (CaptureEvent) isEvent()        {}
func (RelativeMotionEvent) isEvent() {}
