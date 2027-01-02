package platform

import (
	"image"
	"time"
)

// Event is one of the event types below.
type Event interface{ isEvent() }

// ConfigEvent reports the size and scale of a window: once after it opens,
// then on every resize, scale change (moving to another monitor) or state
// change.
type ConfigEvent struct {
	Window        Window
	Width, Height int     // physical pixels
	Scale         float32 // physical pixels per logical unit
	Maximized     bool
	Fullscreen    bool
	// ClientDecorated is set when the application must draw the title
	// bar and window borders itself.
	ClientDecorated bool
	// SystemEdges is set when, though the application draws the title
	// bar, the system still resizes the window from its edges: Windows
	// keeps its frame on the sides and the bottom, and its top edge.
	SystemEdges bool
	// SystemButtons is where the system draws the window's buttons over
	// the content, in physical pixels, when the application draws the
	// rest of the title bar (the traffic lights on macOS); empty if it
	// does not. The application leaves that place free and draws no
	// buttons of its own.
	SystemButtons image.Rectangle
}

// FrameEvent says the window is ready for a frame asked by Invalidate. Time
// is the expected presentation time on the driver's monotonic clock;
// animations step to it.
type FrameEvent struct {
	Window Window
	Time   time.Duration
}

// FocusEvent reports keyboard focus moving into or out of a window.
type FocusEvent struct {
	Window  Window
	Focused bool
}

// CloseRequestEvent says the user asked to close a window (the close
// button, Alt+F4). The window stays open until the application closes it.
// Lost says the display went away instead: there is no one to ask, and
// the application closes the window.
type CloseRequestEvent struct {
	Window Window
	Lost   bool
}

// QuitRequestEvent says the user asked to quit the application (Cmd+Q on
// macOS, the end of the session on Windows and macOS). Lost says the
// display went away instead.
type QuitRequestEvent struct{ Lost bool }

// ClipboardEvent says the clipboard changed: another application, or
// this one, put something new on it.
type ClipboardEvent struct{}

// SessionEvent says something happened to the user's session, for
// every window: the screen locked or unlocked, the computer is going to
// sleep or woke up.
type SessionEvent struct{ Change SessionChange }

// SessionChange is what happened to the session.
type SessionChange uint8

// Session changes.
const (
	SessionLock SessionChange = iota + 1
	SessionUnlock
	SessionSleep
	SessionWake
)

// SettingsEvent reports new system settings.
type SettingsEvent struct{ Settings Settings }

// KeyEvent is a key press or release. Text typed by keys comes separately
// as TextEvent, after the keyboard layout, Compose and the input method.
type KeyEvent struct {
	Window  Window
	Key     Key // physical key, independent of the layout
	Pressed bool
	Repeat  bool // an auto-repeated press
	// Logical is the character the key gives in the current layout
	// without modifiers (lower case), or 0. Shortcuts match on it, so
	// Ctrl+Z follows the layout; on non-Latin layouts they fall back to
	// Key.
	Logical rune
	Mods    Modifiers // modifiers held, including this key's own on press
	Time    time.Duration
}

// TextEvent inserts committed text at the caret, replacing the preedit. It
// holds no control characters: Enter, Tab and Backspace are KeyEvents only.
type TextEvent struct {
	Window Window
	Text   string
}

// PreeditEvent replaces the preedit (text the input method is still
// composing, shown underlined at the caret). Empty Text removes it.
// CaretStart and CaretEnd are byte offsets in Text: the input method's
// cursor, or the part it highlights.
type PreeditEvent struct {
	Window               Window
	Text                 string
	CaretStart, CaretEnd int
}

// DeleteSurroundingEvent deletes Before bytes before and After bytes after
// the caret (input methods that rewrite committed text). It comes before the
// TextEvent and PreeditEvent of the same input method update.
type DeleteSurroundingEvent struct {
	Window        Window
	Before, After int
}

// CandidatesEvent gives the application the input method's candidate list
// to draw itself, where the system cannot place its own next to the caret
// (IBus on Wayland without text-input-v3). Empty Items hides the list.
type CandidatesEvent struct {
	Window   Window
	Items    []string
	Labels   []string // "1", "2", …; may be empty
	Selected int      // -1 if none
}

// PointerEvent is mouse, touch or pen input.
type PointerEvent struct {
	Window Window
	Kind   PointerKind
	Device PointerDevice
	ID     int // touch point or pen id; 0 for the mouse
	X, Y   float32
	// Button changed in a press or release; Buttons are held after the
	// event.
	Button  Buttons
	Buttons Buttons
	Mods    Modifiers
	Time    time.Duration
}

// PointerKind is what happened to a pointer.
type PointerKind uint8

// Pointer event kinds.
const (
	PointerMove PointerKind = iota
	PointerPress
	PointerRelease
	PointerEnter
	PointerLeave
	PointerCancel // the OS took the touch or pen over (a system gesture)
)

// PointerDevice is the kind of pointing device.
type PointerDevice uint8

// Pointer devices.
const (
	DeviceMouse PointerDevice = iota
	DeviceTouch
	DevicePen
)

// Buttons is a set of pointer buttons.
type Buttons uint8

// Pointer buttons.
const (
	ButtonLeft Buttons = 1 << iota
	ButtonRight
	ButtonMiddle
	ButtonBack
	ButtonForward
)

// ScrollEvent is a wheel or touchpad scroll at X, Y. Positive DY scrolls the
// content up (shows what is below).
type ScrollEvent struct {
	Window Window
	X, Y   float32
	DX, DY float32
	Unit   ScrollUnit
	// Phase is PhaseNone for wheels; touchpads report the gesture and
	// then the momentum (inertia) the OS adds after the fingers lift.
	Phase Phase
	// Inverted is set when the user has "natural" scrolling on; the
	// deltas already follow it.
	Inverted bool
	Mods     Modifiers
	Time     time.Duration
}

// ScrollUnit is the unit of scroll deltas.
type ScrollUnit uint8

// Scroll units.
const (
	ScrollPixels ScrollUnit = iota // touchpads: smooth, physical pixels
	ScrollLines                    // wheels: notches
)

// Phase is the phase of a touchpad gesture.
type Phase uint8

// Gesture phases.
const (
	PhaseNone Phase = iota
	PhaseBegin
	PhaseUpdate
	PhaseEnd
	PhaseMomentum
	PhaseCancel
)

// GestureEvent is a touchpad pinch or rotation around X, Y.
type GestureEvent struct {
	Window   Window
	X, Y     float32
	Scale    float32 // factor since the previous event; 1 means no change
	Rotation float32 // radians since the previous event, clockwise
	Phase    Phase
	Time     time.Duration
}

func (ConfigEvent) isEvent()            {}
func (FrameEvent) isEvent()             {}
func (FocusEvent) isEvent()             {}
func (CloseRequestEvent) isEvent()      {}
func (QuitRequestEvent) isEvent()       {}
func (SettingsEvent) isEvent()          {}
func (SessionEvent) isEvent()           {}
func (ClipboardEvent) isEvent()         {}
func (KeyEvent) isEvent()               {}
func (TextEvent) isEvent()              {}
func (PreeditEvent) isEvent()           {}
func (DeleteSurroundingEvent) isEvent() {}
func (CandidatesEvent) isEvent()        {}
func (PointerEvent) isEvent()           {}
func (ScrollEvent) isEvent()            {}
func (GestureEvent) isEvent()           {}
