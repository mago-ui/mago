package ui

import (
	"time"

	"github.com/mago-ui/mago/internal/platform"
	"github.com/mago-ui/mago/paint"
	"github.com/mago-ui/mago/ui/key"
)

// Event is one of the event types below.
type Event interface{ isEvent() }

// PointerEvent is mouse, touch or pen input. Pos is in the coordinates of
// the element receiving it; the window takes it in window coordinates.
type PointerEvent struct {
	Kind   PointerKind
	Device PointerDevice
	ID     int // touch point or pen id; 0 for the mouse
	Pos    paint.Point
	// Button changed in a press or release; Buttons are held after the
	// event.
	Button  Buttons
	Buttons Buttons
	Mods    key.Modifiers
	// Clicks counts presses in a row close in time and place: 2 for a
	// double click, 3 for a triple click. Set on presses.
	Clicks int
	Time   time.Duration
}

// PointerKind is what happened to a pointer. Enter and Leave go to each
// element the pointer starts or stops hovering.
type PointerKind = platform.PointerKind

// Pointer event kinds.
const (
	PointerMove    = platform.PointerMove
	PointerPress   = platform.PointerPress
	PointerRelease = platform.PointerRelease
	PointerEnter   = platform.PointerEnter
	PointerLeave   = platform.PointerLeave
	PointerCancel  = platform.PointerCancel
)

// PointerDevice is the kind of pointing device.
type PointerDevice = platform.PointerDevice

// Pointer devices.
const (
	DeviceMouse = platform.DeviceMouse
	DeviceTouch = platform.DeviceTouch
	DevicePen   = platform.DevicePen
)

// Buttons is a set of pointer buttons.
type Buttons = platform.Buttons

// Pointer buttons.
const (
	ButtonLeft    = platform.ButtonLeft
	ButtonRight   = platform.ButtonRight
	ButtonMiddle  = platform.ButtonMiddle
	ButtonBack    = platform.ButtonBack
	ButtonForward = platform.ButtonForward
)

// ScrollEvent scrolls at Pos by Delta logical pixels; positive Y shows
// what is below.
type ScrollEvent struct {
	Pos   paint.Point
	Delta paint.Point
	Mods  key.Modifiers
	Time  time.Duration
}

// KeyEvent is a key press or release. It goes to the focused element and
// then its parents. Typed text comes separately as TextEvent.
type KeyEvent struct {
	Key     key.Code
	Pressed bool
	Repeat  bool
	// Rune is the character the key gives in the current layout without
	// modifiers (lower case), or 0.
	Rune rune
	Mods key.Modifiers
	Time time.Duration
}

// Is reports whether the key is the one that gives r, or physical key k
// on layouts where no key gives r (shortcuts on a Russian layout).
func (e KeyEvent) Is(r rune, k key.Code) bool {
	if e.Rune != 0 && e.Rune < 0x80 {
		return e.Rune == r
	}
	return e.Key == k
}

// Has reports whether exactly the modifiers m are held, ignoring locks.
func (e KeyEvent) Has(m key.Modifiers) bool {
	return e.Mods&^(key.ModCapsLock|key.ModNumLock) == m
}

// TextEvent inserts committed text at the caret of the focused element.
type TextEvent struct{ Text string }

// PreeditEvent replaces the text the input method is composing. Caret is
// a byte offset in Text.
type PreeditEvent struct {
	Text  string
	Caret int
}

// DeleteSurroundingEvent deletes Before bytes before and After bytes after
// the caret.
type DeleteSurroundingEvent struct{ Before, After int }

// FocusEvent tells an element it got or lost keyboard focus.
type FocusEvent struct{ Focused bool }

func (PointerEvent) isEvent()           {}
func (ScrollEvent) isEvent()            {}
func (KeyEvent) isEvent()               {}
func (TextEvent) isEvent()              {}
func (PreeditEvent) isEvent()           {}
func (DeleteSurroundingEvent) isEvent() {}
func (FocusEvent) isEvent()             {}

// TextInputState describes a focused text field to the input method.
type TextInputState struct {
	Kind InputKind
	// Caret is the caret rectangle in the element's coordinates; the
	// system candidate window opens next to it.
	Caret       paint.Rect
	Surrounding string
	// Selection is the caret (Start == End) or selection in Surrounding,
	// in bytes.
	Start, End int
}

// InputKind is the kind of a text field.
type InputKind = platform.InputKind

// Text field kinds.
const (
	InputText      = platform.InputText
	InputMultiline = platform.InputMultiline
	InputPassword  = platform.InputPassword
	InputNumber    = platform.InputNumber
	InputPhone     = platform.InputPhone
	InputEmail     = platform.InputEmail
	InputURL       = platform.InputURL
)

// Cursor is a mouse cursor shape.
type Cursor = platform.Cursor

// Cursor shapes.
const (
	CursorDefault    = platform.CursorDefault
	CursorText       = platform.CursorText
	CursorPointer    = platform.CursorPointer
	CursorCrosshair  = platform.CursorCrosshair
	CursorMove       = platform.CursorMove
	CursorGrab       = platform.CursorGrab
	CursorGrabbing   = platform.CursorGrabbing
	CursorNotAllowed = platform.CursorNotAllowed
	CursorWait       = platform.CursorWait
	CursorResizeEW   = platform.CursorResizeEW
	CursorResizeNS   = platform.CursorResizeNS
	// Diagonal resizing: up-right to down-left, and up-left to down-right.
	CursorResizeNESW   = platform.CursorResizeNESW
	CursorResizeNWSE   = platform.CursorResizeNWSE
	CursorResizeColumn = platform.CursorResizeColumn
	CursorResizeRow    = platform.CursorResizeRow
)
