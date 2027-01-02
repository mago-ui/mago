package ui

import (
	"image"
	"strings"
	"time"

	"github.com/mago-ui/mago/internal/platform"
	"github.com/mago-ui/mago/paint"
	"github.com/mago-ui/mago/ui/key"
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
	// Release gives the capture back, as the host key of a virtual
	// machine does, until the element is clicked or focused again; zero
	// means DefaultCaptureRelease. Show it to the user as the capture
	// starts (CaptureRelease.Label): with the keys captured, nothing
	// else lets them switch away.
	Release CaptureRelease
}

// CaptureRelease is the keys that give a capture back.
type CaptureRelease struct {
	// Key pressed with Mods held releases; the element gets neither its
	// press nor its release. With Key zero, pressing exactly Mods and
	// letting go of one without another key between releases, so Mods
	// with a key still reach the element.
	Key  key.Code
	Mods key.Modifiers
}

// DefaultCaptureRelease is Ctrl and Alt pressed together and let go:
// ⌃⌥ on macOS.
var DefaultCaptureRelease = CaptureRelease{Mods: key.ModCtrl | key.ModAlt}

// Label writes the keys as the platform shows them: "Ctrl+Alt", "⌃⌥",
// "Right Ctrl".
func (r CaptureRelease) Label(b Behavior) string {
	if r == (CaptureRelease{}) {
		r = DefaultCaptureRelease
	}
	if r.Key == key.None {
		s := Shortcut{Key: key.A, Mods: r.Mods}.Label(b)
		return strings.TrimSuffix(strings.TrimSuffix(s, "A"), "+")
	}
	if m := platform.ModifierOf(r.Key); m != 0 && r.Mods&^m == 0 {
		name := strings.TrimSuffix(strings.TrimSuffix(Shortcut{Key: key.A, Mods: m}.Label(b), "A"), "+")
		side := "Left "
		if r.Key == key.ControlRight || r.Key == key.ShiftRight || r.Key == key.AltRight || r.Key == key.MetaRight {
			side = "Right "
		}
		return side + name
	}
	return Shortcut{Key: r.Key, Mods: r.Mods}.Label(b)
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
	if c == nil || !c.mounted || c.inputCapture == (InputCapture{}) || c == w.released {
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

// CaptureReleased reports whether the user gave the capture of the
// focused element back with its release keys; it holds again once the
// element is clicked or focused anew.
func (w *Window) CaptureReleased() bool { return w.released != nil && w.released == w.focus }

// releaseKey watches the keys for the release of the focused element's
// capture, and reports whether it took e.
func (w *Window) releaseKey(e KeyEvent) bool {
	r := &w.release
	if e.Key == r.swallow && e.Key != key.None {
		if !e.Pressed {
			r.swallow = key.None
		}
		return true
	}
	c := w.focus
	if c == nil || !c.mounted || c.inputCapture == (InputCapture{}) || c == w.released {
		r.held, r.armed = 0, false
		return false
	}
	k := c.inputCapture.Release
	if k == (CaptureRelease{}) {
		k = DefaultCaptureRelease
	}
	m := platform.ModifierOf(e.Key)
	if k.Key != key.None {
		if e.Pressed && e.Key == k.Key && e.Mods&k.Mods == k.Mods {
			r.swallow = e.Key
			w.released = c
			return true
		}
		return false
	}
	switch {
	case e.Pressed && m != 0:
		r.held |= m
		r.armed = r.held == k.Mods
	case e.Pressed:
		r.armed = false
	case m != 0:
		if r.armed {
			w.released = c // the element still gets the release
		}
		r.held &^= m
		r.armed = false
	}
	return false
}

// releaseWatch is what releaseKey keeps between keys.
type releaseWatch struct {
	held    key.Modifiers // modifiers pressed since the capture began
	armed   bool          // exactly the release modifiers are held
	swallow key.Code      // the release key, whose release the element does not get
}
