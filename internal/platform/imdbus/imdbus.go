// Package imdbus talks to the input methods of Linux desktops over
// D-Bus, for windows whose system gives them no input method protocol of
// its own (X11): Fcitx 5 through its own interface, IBus through its bus.
// Both are clients in pure Go on github.com/godbus/dbus (ADR 0006).
//
// A Context is one input context of the application. The window that has
// a focused text field gives it the keys first; keys it takes do not go
// to the application, and what it types comes back as Events: committed
// text, the preedit and keys it passes back. Its own panel shows the
// candidates next to the cursor rectangle the window gives, in screen
// coordinates.
package imdbus

import (
	"errors"
	"unicode/utf8"
)

// Context is an input context.
type Context interface {
	// Name is the input method: "fcitx5" or "ibus".
	Name() string
	FocusIn() error
	FocusOut() error
	// Reset drops the composition in progress.
	Reset() error
	// SetCursor places the candidate window next to the cursor
	// rectangle, in screen pixels.
	SetCursor(x, y, w, h int32) error
	// ProcessKey offers a key to the input method: its keysym, the X
	// keycode (evdev + 8), the X modifier state and whether it is a
	// release. It reports whether the input method took the key.
	ProcessKey(keysym, keycode, state uint32, release bool, time uint32) (bool, error)
	// Events delivers what the input method sends. It closes with the
	// connection.
	Events() <-chan Event
	Close() error
}

// EventKind tells what an Event carries.
type EventKind uint8

// Event kinds.
const (
	Commit  EventKind = iota // Text is committed
	Preedit                  // Text is the composition; Cursor its cursor in bytes; "" hides it
	Forward                  // the input method passes a key back: Keysym, Keycode (0 if unknown), State, Release
)

// Event is something the input method sends.
type Event struct {
	Kind    EventKind
	Text    string
	Cursor  int
	Keysym  uint32
	Keycode uint32
	State   uint32
	Release bool
}

// ErrNone says no input method runs in the session.
var ErrNone = errors.New("imdbus: no input method (Fcitx 5 or IBus) in the session")

// Open connects to the session's input method: Fcitx 5 if it runs, else
// IBus. program names the application; display is "x11:" and the
// DISPLAY.
func Open(program, display string) (Context, error) {
	if c, err := openFcitx(program, display); err == nil {
		return c, nil
	}
	if addr, err := IBusAddress(); err == nil {
		return OpenIBus(addr, program)
	}
	return nil, ErrNone
}

// runeOffset converts an offset in characters to bytes, clamped to s.
func runeOffset(s string, n int) int {
	for i := range s {
		if n <= 0 {
			return i
		}
		n--
	}
	return len(s)
}

// clampByte checks a byte offset into s: inside, on a character boundary.
func clampByte(s string, n int) int {
	if n < 0 || n > len(s) {
		return len(s)
	}
	for n > 0 && n < len(s) && !utf8.RuneStart(s[n]) {
		n--
	}
	return n
}
