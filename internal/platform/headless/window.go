package headless

import (
	"errors"
	"image"
	"slices"

	"github.com/mago-ui/mago/internal/platform"
)

// maxStale is how many stale rectangles a buffer keeps before collapsing
// them into their bounding box.
const maxStale = 8

// Window implements platform.Window. The methods not in platform.Window
// are the test's side: they inspect the window or play the OS.
type Window struct {
	guard string  // the application's reason to ask before closing
	d     *Driver // d.mu guards every field

	title      string
	opts       platform.Options
	w, h       int
	scale      float32
	cursor     platform.Cursor
	textInput  *platform.TextInputState
	invalid    bool
	closed     bool
	maximized  bool
	fullscreen bool

	bufs     []buffer
	next     int // buffer Buffer hands out next
	acquired int // buffer handed out and not yet presented, or -1
	screen   int // last presented buffer, or -1
	presents int
	damage   []image.Rectangle

	focused bool
	mods    platform.Modifiers
	held    map[platform.Key]bool
	inside  bool
	px, py  float32
	buttons platform.Buttons

	capture   platform.Capture
	granted   platform.CaptureEvent
	denyKeys  bool // DenyKeys
	cursorImg image.Image
	cursorHot image.Point
	drag      dragState
	tb        titleBar
}

type buffer struct {
	b     platform.Buffer
	stale []image.Rectangle
}

var _ platform.Window = (*Window)(nil)

func (w *Window) resize(pw, ph int) {
	w.w, w.h = pw, ph
	full := image.Rect(0, 0, pw, ph)
	w.bufs = make([]buffer, w.d.cfg.Buffers)
	for i := range w.bufs {
		w.bufs[i] = buffer{
			b:     platform.Buffer{Pix: make([]byte, pw*ph*4), Stride: pw * 4, Width: pw, Height: ph},
			stale: []image.Rectangle{full},
		}
	}
	w.next, w.acquired, w.screen = 0, -1, -1
}

func (w *Window) config() platform.ConfigEvent {
	return platform.ConfigEvent{Window: w, Width: w.w, Height: w.h, Scale: w.scale, Maximized: w.maximized,
		Fullscreen: w.fullscreen, ClientDecorated: w.opts.CustomTitleBar || w.d.cfg.ClientDecorations, SystemEdges: w.opts.CustomTitleBar && w.tb.systemEdges,
		SystemButtons: w.tb.systemButtons}
}

func (w *Window) lock() func() {
	w.d.mu.Lock()
	return w.d.mu.Unlock
}

func (w *Window) push(e platform.Event) {
	if !w.closed {
		w.d.q.Push(e)
	}
}

// SetTitle implements platform.Window.
func (w *Window) SetTitle(s string) {
	defer w.lock()()
	w.title = s
}

// Size implements platform.Window.
func (w *Window) Size() (int, int, float32) {
	defer w.lock()()
	return w.w, w.h, w.scale
}

// Invalidate implements platform.Window; Driver.Advance sends the frame.
func (w *Window) Invalidate() {
	defer w.lock()()
	w.invalid = !w.closed
}

// SetCursor implements platform.Window; Cursor returns it.
func (w *Window) SetCursor(c platform.Cursor) {
	defer w.lock()()
	w.cursor = c
}

// SetTextInput implements platform.Window; TextInput returns it.
func (w *Window) SetTextInput(s *platform.TextInputState) {
	defer w.lock()()
	if s == nil {
		w.textInput = nil
		return
	}
	c := *s
	w.textInput = &c
}

// Native implements platform.Window: headless has no GPU surface.
func (w *Window) Native() platform.Native { return platform.Native{} }

var errClosed = errors.New("headless: window is closed")

// Buffer implements platform.Window: buffers rotate like an OS swap chain.
func (w *Window) Buffer() (*platform.Buffer, error) {
	defer w.lock()()
	if w.closed {
		return nil, errClosed
	}
	if w.acquired < 0 {
		w.acquired = w.next
	}
	b := &w.bufs[w.acquired]
	out := b.b
	out.Stale = slices.Clone(b.stale)
	return &out, nil
}

// Present implements platform.Window; Screen shows the result.
func (w *Window) Present(damage []image.Rectangle) error {
	defer w.lock()()
	if w.closed {
		return errClosed
	}
	if w.acquired < 0 {
		return errors.New("headless: Present without Buffer")
	}
	full := image.Rect(0, 0, w.w, w.h)
	var d []image.Rectangle
	if damage == nil {
		d = []image.Rectangle{full}
	}
	for _, r := range damage {
		if r = r.Intersect(full); !r.Empty() {
			d = append(d, r)
		}
	}
	for i := range w.bufs {
		if i == w.acquired {
			w.bufs[i].stale = nil
		} else {
			w.bufs[i].stale = addStale(w.bufs[i].stale, d)
		}
	}
	w.screen = w.acquired
	w.next = (w.acquired + 1) % len(w.bufs)
	w.acquired = -1
	w.presents++
	w.damage = d
	return nil
}

func addStale(s, add []image.Rectangle) []image.Rectangle {
next:
	for _, a := range add {
		for _, r := range s {
			if a.In(r) {
				continue next
			}
		}
		s = append(s, a)
	}
	if len(s) <= maxStale {
		return s
	}
	u := s[0]
	for _, r := range s[1:] {
		u = u.Union(r)
	}
	return append(s[:0], u)
}

// Close implements platform.Window.
func (w *Window) Close() {
	defer w.lock()()
	if w.closed {
		return
	}
	w.closed, w.invalid = true, false
	w.d.windows = slices.DeleteFunc(w.d.windows, func(x *Window) bool { return x == w })
}

// Inspection.

// Title returns the window title.
func (w *Window) Title() string {
	defer w.lock()()
	return w.title
}

// Options returns the options the window was opened with.
func (w *Window) Options() platform.Options {
	defer w.lock()()
	return w.opts
}

// Cursor returns the cursor shape last set.
func (w *Window) Cursor() platform.Cursor {
	defer w.lock()()
	return w.cursor
}

// TextInput returns the text field state last set, or nil.
func (w *Window) TextInput() *platform.TextInputState {
	defer w.lock()()
	if w.textInput == nil {
		return nil
	}
	c := *w.textInput
	return &c
}

// Invalidated reports whether the window waits for a frame.
func (w *Window) Invalidated() bool {
	defer w.lock()()
	return w.invalid
}

// Closed reports whether the application closed the window.
func (w *Window) Closed() bool {
	defer w.lock()()
	return w.closed
}

// Presents returns the number of frames presented.
func (w *Window) Presents() int {
	defer w.lock()()
	return w.presents
}

// Damage returns the damage of the last frame, clipped to the window.
func (w *Window) Damage() []image.Rectangle {
	defer w.lock()()
	return slices.Clone(w.damage)
}

// Screen returns what the window shows: the last presented buffer as RGBA,
// or nil before the first frame (and after a resize).
func (w *Window) Screen() *image.RGBA {
	defer w.lock()()
	if w.screen < 0 {
		return nil
	}
	b := w.bufs[w.screen].b
	m := image.NewRGBA(image.Rect(0, 0, b.Width, b.Height))
	for y := range b.Height {
		src, dst := b.Pix[y*b.Stride:y*b.Stride+b.Width*4], m.Pix[y*m.Stride:]
		for i := 0; i < len(src); i += 4 {
			dst[i], dst[i+1], dst[i+2], dst[i+3] = src[i+2], src[i+1], src[i], 0xff
		}
	}
	return m
}

// Playing the OS.

// Resize changes the size (physical pixels) and scale, as a user resize or
// a move to another monitor does. All buffers become stale and a frame is
// requested.
func (w *Window) Resize(width, height int, scale float32) {
	defer w.lock()()
	if w.closed {
		return
	}
	w.scale = scale
	w.resize(width, height)
	w.invalid = true
	w.push(w.config())
}

// SetMaximized changes the maximized state.
func (w *Window) SetMaximized(m bool) {
	defer w.lock()()
	w.maximized = m
	w.push(w.config())
}

// SetFullscreen implements platform.Fullscreener: the state changes, the
// size stays (there is no screen).
func (w *Window) SetFullscreen(on bool) {
	defer w.lock()()
	w.fullscreen = on
	w.push(w.config())
}

// Focus moves keyboard focus into or out of the window. Losing focus
// releases the keys held, without key events, as the OS does.
func (w *Window) Focus(in bool) {
	defer w.lock()()
	w.focused = in
	if !in {
		w.held, w.mods = nil, w.mods&(platform.ModCapsLock|platform.ModNumLock)
	}
	w.push(platform.FocusEvent{Window: w, Focused: in})
}

// RequestClose plays a click on the close button.
func (w *Window) RequestClose() {
	defer w.lock()()
	w.push(platform.CloseRequestEvent{Window: w})
}

// LoseDisplay plays the display going away: the window gets a close
// request it cannot answer.
func (w *Window) LoseDisplay() {
	defer w.lock()()
	w.push(platform.CloseRequestEvent{Window: w, Lost: true})
}

// SetCloseGuard implements platform.CloseGuarder.
func (w *Window) SetCloseGuard(reason string) {
	defer w.lock()()
	w.guard = reason
}

// CloseGuard returns the reason the application gave for asking before
// the window closes; "" if it does not ask.
func (w *Window) CloseGuard() string {
	defer w.lock()()
	return w.guard
}
