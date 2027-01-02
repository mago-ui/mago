package ui

import (
	"time"

	"github.com/mago-ui/mago/internal/platform"

	"github.com/mago-ui/mago/paint"
	"github.com/mago-ui/mago/text"
	"github.com/mago-ui/mago/ui/key"
)

// Behavior collects the rules that differ between operating systems, so
// widgets follow the platform and tests can pick one.
type Behavior struct {
	OS string // a GOOS value
	// Shortcut is the modifier of standard shortcuts: Command on macOS,
	// Ctrl elsewhere.
	Shortcut key.Modifiers
	// Word makes arrows and Backspace work on words: Option on macOS,
	// Ctrl elsewhere.
	Word key.Modifiers
	// WordStarts makes word moves forward stop at the start of the next
	// word (Windows) instead of the end of the current one.
	WordStarts bool
	// DoubleClick is the longest time and DoubleClickDistance the largest
	// distance in logical pixels between clicks of a double click.
	DoubleClick         time.Duration
	DoubleClickDistance float32
	// CaretBlink is the caret blink period; 0 means no blinking.
	CaretBlink time.Duration
	// WheelLine is how far one line of a mouse wheel scrolls.
	WheelLine float32
	// ContextClick, when not 0, makes a left click with these modifiers
	// open context menus as a right click does: Control on macOS.
	ContextClick key.Modifiers
}

// IsContextClick reports whether a pointer press opens a context menu:
// the right button, or the left one with ContextClick.
func (b Behavior) IsContextClick(ev PointerEvent) bool {
	if ev.Kind != PointerPress {
		return false
	}
	if ev.Button == ButtonRight {
		return true
	}
	return b.ContextClick != 0 && ev.Button == ButtonLeft &&
		ev.Mods&^(key.ModCapsLock|key.ModNumLock) == b.ContextClick
}

// BehaviorFor returns the rules of an operating system.
func BehaviorFor(goos string) Behavior {
	b := Behavior{OS: goos, Shortcut: key.ModCtrl, Word: key.ModCtrl,
		DoubleClick: 500 * time.Millisecond, DoubleClickDistance: 4,
		CaretBlink: time.Second, WheelLine: 40}
	switch goos {
	case "darwin":
		b.Shortcut, b.Word, b.ContextClick = key.ModSuper, key.ModAlt, key.ModCtrl
	case "windows":
		b.WordStarts = true
	}
	return b
}

// Clipboard is the system clipboard, or the primary selection. The
// system's also hold images, files, secrets and data given when pasted:
// see ImageClipboard, FileClipboard, SecretClipboard and LazyClipboard.
type Clipboard interface {
	ReadText() (string, error)
	WriteText(string) error
}

// Env is what a window gives every element: fonts, platform rules and
// defaults. Change it only between frames.
type Env struct {
	Fonts     *text.Fonts
	Behavior  Behavior
	Clipboard Clipboard
	// Primary is the primary selection of X11 and Wayland: the text
	// selected last, which the middle button pastes. It is nil on
	// systems without one, Windows and macOS among them.
	Primary Clipboard
	// ClipboardWatched is set when OnClipboard hears the changes other
	// applications make to the clipboard.
	ClipboardWatched bool
	// Dark is set when the system prefers a dark color scheme.
	Dark bool
	// Accent is the system accent color, zero if there is none: a seed
	// for the theme.
	Accent paint.Color
	// ReduceMotion asks for no animations but the essential.
	ReduceMotion bool
	// Locale is the system's; Provide another for a part of the tree.
	Locale Locale
	// TextStyle and TextColor are the defaults of Text and TextInput
	// where no DefaultText is provided.
	TextStyle text.Style
	TextColor paint.Color
	// Background fills the window under the root.
	Background paint.Color
	// Frame moves, resizes and closes the window when the application
	// draws its title bar (m3.TitleBar); nil when the system draws it.
	Frame WindowFrame
	// SystemEdges is set when the system resizes the window from its
	// edges though the application draws the title bar (Windows):
	// ResizeEdges then does nothing.
	SystemEdges bool
	// SystemButtons is where the system draws the window's buttons over
	// a title bar the application draws (macOS), in logical pixels;
	// empty if it does not. m3.TitleBar leaves it free and draws no
	// window buttons of its own.
	SystemButtons paint.Rect
	// SystemMenu is set when the system shows the application's menu
	// (AppMenu) in a menu bar of its own, at the top of the screen on
	// macOS: m3.MenuBar then takes no room in the window.
	SystemMenu bool
	// Maximized is set while the window fills the screen's work area.
	Maximized bool
	// Fullscreen is set while the window covers the screen, without its
	// frame. SetFullscreen enters and leaves that state; it is nil where
	// the window cannot.
	Fullscreen    bool
	SetFullscreen func(bool)
	// StartDrag drags data out of the window (Ctx.StartDrag); nil where
	// the system cannot.
	StartDrag func(DragData, func(DropAction)) error
	// IdleTime returns how long the user has not touched the keyboard or
	// the pointer, anywhere on the computer, and false where the system
	// does not say (a Wayland compositor other than GNOME's or KDE's).
	// Nil there too. A program locks itself after a while without its
	// user with it.
	IdleTime func() (time.Duration, bool)
	// Close closes the window without asking its CloseGuard: the button
	// of a dialog that asked "Close anyway?". Nil where nothing runs the
	// window, as in tests of ui alone.
	Close func()
	// Captured is the input capture the system grants the window now
	// (Ctx.SetInputCapture asks for one).
	Captured InputCapture
	// CaptureNeedsPermission is set while the system refuses the keys
	// until the user allows them: on macOS, the application in System
	// Settings, Privacy & Security, Accessibility. Say so next to the
	// capture; the system asks the user itself only the first time.
	CaptureNeedsPermission bool
	// TextScale is how much larger the user wants text, from the
	// system's settings: 1.5 for 150%; 0 means 1. Themes scale their type
	// scale by it (theme.Provide).
	TextScale float32
}

// WindowFrame is what a title bar drawn by the application does to its
// window.
type WindowFrame interface {
	// StartMove and StartResize hand a drag that began with the press of
	// the pointer button held now to the system.
	StartMove()
	StartResize(Edges)
	SetMaximized(bool)
	Minimize()
	// ShowMenu opens the system's window menu at a point of the window;
	// call it while the pointer button that asks for it is down.
	ShowMenu(at paint.Point)
	// Close asks to close the window, as the system's close button does.
	Close()
}

// Edges are the sides of a window being resized, as bits.
type Edges = platform.Edges

// Window edges. Corners combine two.
const (
	EdgeTop    = platform.EdgeTop
	EdgeBottom = platform.EdgeBottom
	EdgeLeft   = platform.EdgeLeft
	EdgeRight  = platform.EdgeRight
)
