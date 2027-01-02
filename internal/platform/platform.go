// Package platform is the small interface every OS implements: windows,
// input, IME, clipboard, scale, dialogs and system settings. Everything above
// it (render, text, UI) is written once against these types.
//
// Drivers live in subpackages: headless (tests, CI), win32, cocoa and
// wayland; x11 comes later.
//
// # Threads
//
// Driver.Run takes over the calling goroutine, which on macOS must be the
// main goroutine of the program, and runs the OS event loop on it. The
// application runs in the main function given to Run, on another goroutine.
// Every method of Driver and Window is safe to call from any goroutine;
// drivers hand the work to the OS thread themselves. The OS thread never
// waits for the application: events go into an unbounded queue (see Queue).
//
// # Units
//
// Positions and sizes in events and in Window methods are physical pixels of
// the window's surface, with the origin at the top-left corner of its content
// area. ConfigEvent reports the scale (physical pixels per logical unit); the
// UI layer converts. Only Options takes logical units, because the OS picks
// the scale of a window before it exists.
//
// # Frames
//
// Window.Invalidate asks for a frame. When the OS is ready for one (vsync),
// the driver sends a FrameEvent. The application then either renders through
// the GPU into the surface given by Native, or draws into Buffer and calls
// Present with the changed regions.
package platform

import (
	"errors"
	"image"
	"image/color"
	"time"
)

// Driver is one OS backend. There is one driver per process.
type Driver interface {
	// Run runs the OS event loop on the calling goroutine and main on a new
	// goroutine. It returns after main returns; windows still open are
	// closed. Run is called once.
	Run(main func()) error
	// NewWindow opens a window. Its first ConfigEvent and FrameEvent follow
	// on Events.
	NewWindow(Options) (Window, error)
	// Events delivers input and window events of every window in order.
	Events() <-chan Event
	Clipboard() Clipboard
	Dialogs() Dialogs
	// Settings returns the current system settings; SettingsEvent reports
	// changes.
	Settings() Settings
}

// Window is one top-level window.
type Window interface {
	SetTitle(string)
	// Size returns the size of the content area in physical pixels and the
	// scale (physical pixels per logical unit).
	Size() (w, h int, scale float32)
	// Invalidate asks for a FrameEvent at the next vsync. Calls between two
	// frames collapse into one.
	Invalidate()
	SetCursor(Cursor)
	// SetTextInput tells the input method about the focused text field;
	// nil means no text field has focus and the input method is off.
	SetTextInput(*TextInputState)
	// Native returns OS handles for a GPU surface.
	Native() Native
	// Buffer returns the next buffer to draw a frame into, for the software
	// renderer. Present shows it.
	Buffer() (*Buffer, error)
	// Present shows the buffer from the last Buffer call. damage lists the
	// regions that changed since the previous frame; nil means the whole
	// buffer.
	Present(damage []image.Rectangle) error
	// Close destroys the window. Events already queued for it may still
	// arrive.
	Close()
}

// IdleTimer is a Driver that knows how long the user has not touched the
// keyboard or the pointer, in any window of any program.
type IdleTimer interface {
	// IdleTime returns that time, and false when the system does not
	// say.
	IdleTime() (time.Duration, bool)
}

// CloseGuarder is a Window that can hold the end of the session up while
// the application asks the user before closing it (Windows). Drivers
// that can do so implement it.
type CloseGuarder interface {
	// SetCloseGuard tells the system that closing the window needs the
	// user's answer, and why ("Unsaved changes"); "" clears it.
	SetCloseGuard(reason string)
}

// TitleBar is a Window that lets the application drive it from a title
// bar of its own: a window made with Options.CustomTitleBar, or one the
// system leaves undecorated (ConfigEvent.ClientDecorated). Drivers that
// can do so implement it.
type TitleBar interface {
	// StartMove lets the user move the window with the pointer button
	// held now; call it while the button is down.
	StartMove()
	// StartResize does the same for resizing from the given edges.
	StartResize(Edges)
	SetMaximized(bool)
	Minimize()
	// ShowMenu opens the system's window menu (move, size, minimize,
	// maximize, close) at x, y in physical pixels of the window; call it
	// while the pointer button that asks for it is down.
	ShowMenu(x, y int)
}

// TitleBarControls is a TitleBar whose system must know where some of
// the controls the application draws are: on Windows 11 the maximize
// button shows the snap layouts.
type TitleBarControls interface {
	// SetControls gives the areas of the controls, in physical pixels of
	// the window; it replaces the areas given before.
	SetControls([]ControlArea)
}

// WindowControl is a control of a title bar drawn by the application.
type WindowControl uint8

// Window controls.
const (
	ControlNone WindowControl = iota
	// ControlMaximize maximizes and restores the window.
	ControlMaximize
)

// ControlArea is where a window control is.
type ControlArea struct {
	Control WindowControl
	Rect    image.Rectangle
}

// Edges are the sides of a window being resized, as bits.
type Edges uint8

// Window edges. Corners combine two.
const (
	EdgeTop    Edges = 1
	EdgeBottom Edges = 2
	EdgeLeft   Edges = 4
	EdgeRight  Edges = 8
)

// Options describe a new window. Sizes are logical units.
type Options struct {
	Title   string
	Size    image.Point // 0 means a default size
	MinSize image.Point
	// CustomTitleBar makes the content fill the whole window, and the
	// application draws the title bar. Without it the OS draws the title
	// bar where it can (on GNOME Wayland the application always draws it).
	CustomTitleBar bool
	// AppID names the application to the desktop: on Wayland the app_id
	// that matches its .desktop file, from which the shell takes its
	// name and icon. Empty uses the executable's name.
	AppID string
	// Icon is the window's icon where the system takes one from the
	// application: Windows, and Wayland compositors with
	// xdg-toplevel-icon. Elsewhere the icon comes from the .desktop file.
	Icon image.Image
	// Fullscreen opens the window filling the screen.
	Fullscreen bool
}

// Fullscreener is a Window that can fill the screen, without its frame,
// and go back. ConfigEvent.Fullscreen reports the state. Drivers that can
// do so implement it.
type Fullscreener interface {
	SetFullscreen(bool)
}

// URIOpener is a Driver that opens links in the applications the user
// chose for them: web pages, mailto:, file:// folders.
type URIOpener interface {
	OpenURI(string) error
}

// Buffer is a frame buffer for the software renderer. Pixels are 4 bytes,
// B, G, R, X in memory order (XRGB8888 little-endian), which Wayland shm,
// X11, DXGI and Core Graphics take without conversion.
type Buffer struct {
	Pix           []byte
	Stride        int // bytes per row
	Width, Height int
	// Stale lists regions that are out of date in this buffer because
	// frames were drawn into other buffers of the swap chain since. The
	// renderer must redraw them along with its own damage. After a resize
	// the whole buffer is stale.
	Stale []image.Rectangle
}

// Native holds the OS handles a GPU surface is created from.
type Native struct {
	Kind NativeKind
	// Display is wl_display*, Display* (X11) or HINSTANCE.
	Display uintptr
	// Window is wl_surface*, the X11 window id, HWND or CAMetalLayer*.
	Window uintptr
}

// NativeKind says which handles Native holds.
type NativeKind uint8

// Native handle kinds.
const (
	NativeNone NativeKind = iota // no GPU surface (headless)
	NativeWayland
	NativeX11
	NativeWin32
	NativeMetal
)

// Cursor is a mouse cursor shape.
type Cursor uint8

// Cursor shapes.
const (
	CursorDefault Cursor = iota
	CursorText
	CursorPointer // a hand, over links
	CursorCrosshair
	CursorMove
	CursorGrab
	CursorGrabbing
	CursorNotAllowed
	CursorWait
	CursorProgress
	CursorHelp
	CursorResizeEW
	CursorResizeNS
	CursorResizeNESW
	CursorResizeNWSE
	CursorResizeColumn
	CursorResizeRow
	CursorZoomIn
	CursorZoomOut
	CursorNone // hidden
)

// TextInputState describes the focused text field to the input method
// (ADR 0006: caret rectangle, surrounding text, field kind).
type TextInputState struct {
	Kind InputKind
	// Caret is the caret rectangle in physical pixels; the system
	// candidate window opens next to it.
	Caret image.Rectangle
	// Surrounding is text around the caret, at most a few kilobytes.
	// Selection is the caret (Start == End) or selection inside it, in
	// bytes.
	Surrounding string
	Selection   struct{ Start, End int }
}

// InputKind is the kind of a text field.
type InputKind uint8

// Text field kinds.
const (
	InputText InputKind = iota
	InputMultiline
	InputPassword // the input method must not learn or show it
	InputNumber
	InputPhone
	InputEmail
	InputURL
)

// Clipboard is the system clipboard. Calls block until the owning
// application answers, so call them from the application goroutine.
type Clipboard interface {
	// ReadText returns ErrNoData if the clipboard holds no text.
	ReadText() (string, error)
	WriteText(string) error
	// ReadImage returns ErrNoData if the clipboard holds no image.
	ReadImage() (image.Image, error)
	WriteImage(image.Image) error
}

// FileClipboard is a Clipboard that holds lists of files, as file
// managers copy them. ReadFiles returns ErrNoData if it holds none.
type FileClipboard interface {
	ReadFiles() ([]string, error)
	WriteFiles(paths []string) error
}

// SecretClipboard is a Clipboard that can hold text the system's
// clipboard history and its sync between devices must not keep: a
// password. WriteSecret writes text as WriteText does, marked so where
// the system has a mark for it.
type SecretClipboard interface {
	WriteSecret(string) error
}

// LazyClipboard is a Clipboard that takes data promised rather than
// given: the owner offers its MIME types, and data gives the bytes of
// one only when an application pastes it, on the application's
// goroutine or the driver's. A file on a remote machine is fetched only
// when it is pasted. MimeText and MimeURIList are text and files as the
// system holds them.
type LazyClipboard interface {
	WriteLazy(types []string, data func(mime string) ([]byte, error)) error
}

// ClipboardWatcher is a Driver that sends a ClipboardEvent when the
// clipboard changes.
type ClipboardWatcher interface {
	WatchesClipboard() bool
}

// PrimarySelectioner is a Driver with a primary selection, as X11 and
// Wayland have: the text selected last, which the middle button pastes.
// PrimarySelection returns nil if the system lacks it.
type PrimarySelectioner interface {
	PrimarySelection() Clipboard
}

// ErrNoData is returned by Clipboard when it has nothing of the asked kind.
var ErrNoData = errors.New("platform: clipboard has no data of this kind")

// Dialogs are the system file and message dialogs. Calls block until the
// user answers.
type Dialogs interface {
	// OpenFiles returns the chosen paths, or none if the user canceled.
	OpenFiles(OpenOptions) ([]string, error)
	// SaveFile returns the chosen path, or "" if the user canceled.
	SaveFile(SaveOptions) (string, error)
	// Message returns the index of the pressed button, or -1 if the
	// dialog was dismissed.
	Message(MessageOptions) (int, error)
}

// OpenOptions configure Dialogs.OpenFiles.
type OpenOptions struct {
	Title    string
	Dir      string
	Filters  []FileFilter
	Multiple bool
	Folders  bool // choose folders instead of files
}

// SaveOptions configure Dialogs.SaveFile.
type SaveOptions struct {
	Title   string
	Dir     string
	Name    string // suggested file name
	Filters []FileFilter
}

// FileFilter is one entry of a dialog's file type list.
type FileFilter struct {
	Name     string   // "Images"
	Patterns []string // "*.png", "*.jpg"
}

// MessageOptions configure Dialogs.Message.
type MessageOptions struct {
	Kind    MessageKind
	Title   string
	Text    string
	Buttons []string // empty means one "OK" button
}

// MessageKind sets the icon and sound of a message dialog.
type MessageKind uint8

// Message dialog kinds.
const (
	MessageInfo MessageKind = iota
	MessageWarning
	MessageError
	MessageQuestion
)

// Settings are system preferences the UI follows.
type Settings struct {
	ColorScheme ColorScheme
	// Accent is the system accent color; HasAccent is false if the
	// system has none.
	Accent    color.NRGBA
	HasAccent bool
	// FontFamily and FontSize (points) are the system UI font.
	FontFamily string
	FontSize   float32
	// DoubleClick is the longest time and DoubleClickDistance the largest
	// distance in logical units between clicks of a double click.
	DoubleClick         time.Duration
	DoubleClickDistance int
	// CaretBlink is the caret blink period; 0 means no blinking.
	CaretBlink   time.Duration
	ReduceMotion bool
	// TextScale is how much larger the user wants text: 1.5 for 150%.
	TextScale float32
}

// DefaultSettings are used where the system does not say.
var DefaultSettings = Settings{
	FontSize:            10,
	DoubleClick:         500 * time.Millisecond,
	DoubleClickDistance: 4,
	CaretBlink:          time.Second,
	TextScale:           1,
}

// ColorScheme is the light or dark preference of the system.
type ColorScheme uint8

// Color schemes.
const (
	SchemeNoPreference ColorScheme = iota
	SchemeLight
	SchemeDark
)
