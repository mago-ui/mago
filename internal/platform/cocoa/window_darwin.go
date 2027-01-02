package cocoa

import (
	"errors"
	"image"
	"math"
	"sync"
	"time"
	"unsafe"

	"github.com/ebitengine/purego/objc"

	"github.com/mago-ui/mago/internal/platform"
)

// Window implements platform.Window.
type Window struct {
	d    *Driver
	opts platform.Options

	// The NSWindow, its content view (MagoView, also the window's
	// delegate) and the view's layer. Set on the main thread before the
	// window is known to the application.
	win, view, layer objc.ID

	// mu guards what the main thread and the application share. Lock
	// order: Driver.mu before Window.mu.
	mu         sync.Mutex
	w, h       int
	scale      float32
	maximized  bool
	minimized  bool
	fullscreen bool
	invalid    bool
	closed     bool
	shown      bool
	cursor     platform.Cursor
	text       *platform.TextInputState
	cfg        platform.ConfigEvent // last sent
	dropData   map[string][]byte    // the data of the last drop, until FinishDrop
	dropAccept platform.DropAction  // the application's answer to the drag over the window
	asked      platform.Capture     // the capture the application asked for

	// pmu guards the frame, used on the application's goroutine.
	pmu       sync.Mutex
	frame     []byte
	fw, fh    int
	fresh     bool // frame just allocated: all of it is stale
	acquired  bool
	presented chan image.Point

	// Main thread only.
	metal        objc.ID // CAMetalLayer, once Native was asked
	pressed      map[platform.Key]bool
	buttons      platform.Buttons
	inside       bool    // the pointer is over the view
	lastX, lastY float32 // where the pointer was last
	lastDown     objc.ID // the last left button press, for window drags and drags out
	cursorHidden bool
	cursorImage  objc.ID // NSCursor of SetCursorImage, 0 if none
	locked       bool    // the pointer is locked (PointerLock granted)
	granted      platform.Capture
	denied       bool // the keys need the user's permission for accessibility
	liveResize   bool
	dragActions  platform.DropAction // what a drag out allows
	// The input method: the preedit, and the events of the key being
	// handled, held back until it is known whether the input method took
	// the key.
	marked     string
	collecting bool
	collected  []platform.Event
	imeTouched bool
}

var (
	_ platform.Window       = (*Window)(nil)
	_ platform.TitleBar     = (*Window)(nil)
	_ platform.Fullscreener = (*Window)(nil)
)

var errClosed = errors.New("cocoa: window is closed")

// How long the main thread waits, during a live resize, for a frame at
// the new size.
const frameWaitDuringLiveResize = 100 * time.Millisecond

// NSWindow style mask bits.
const (
	styleTitled          = 1 << 0
	styleClosable        = 1 << 1
	styleMiniaturizable  = 1 << 2
	styleResizable       = 1 << 3
	styleFullScreen      = 1 << 14
	styleFullSizeContent = 1 << 15
)

// NewWindow implements platform.Driver.
func (d *Driver) NewWindow(o platform.Options) (platform.Window, error) {
	w := &Window{d: d, opts: o, scale: 1, presented: make(chan image.Point, 1)}
	var err error
	if e := d.call(func() { err = w.create() }); e != nil {
		return nil, e
	}
	if err != nil {
		return nil, err
	}
	return w, nil
}

// create opens the window. Main thread.
func (w *Window) create() error {
	size := w.opts.Size
	if size.X <= 0 || size.Y <= 0 {
		size = image.Pt(800, 600)
	}
	style := uint(styleTitled | styleClosable | styleMiniaturizable | styleResizable)
	if w.opts.CustomTitleBar {
		style |= styleFullSizeContent
	}
	rect := CGRect{Size: CGSize{float64(size.X), float64(size.Y)}}
	win := class("NSWindow").Send(sel("alloc")).Send(sel("initWithContentRect:styleMask:backing:defer:"),
		rect, style, uint(2), false) // NSBackingStoreBuffered
	if win == 0 {
		return errors.New("cocoa: NSWindow did not open")
	}
	win.Send(sel("setReleasedWhenClosed:"), false)
	win.Send(sel("setTitle:"), nsString(w.opts.Title))
	win.Send(sel("setCollectionBehavior:"), uint(1<<7)) // NSWindowCollectionBehaviorFullScreenPrimary
	if w.opts.CustomTitleBar {
		win.Send(sel("setTitlebarAppearsTransparent:"), true)
		win.Send(sel("setTitleVisibility:"), 1) // NSWindowTitleHidden
	}
	if m := w.opts.MinSize; m.X > 0 || m.Y > 0 {
		win.Send(sel("setContentMinSize:"), CGSize{float64(m.X), float64(m.Y)})
	}

	view := class("MagoView").Send(sel("alloc")).Send(sel("initWithFrame:"), rect)
	// A layer of our own (a layer-hosting view): AppKit leaves its
	// contents to us.
	layer := retain(class("CALayer").Send(sel("layer")))
	layer.Send(sel("setContentsGravity:"), nsString("topLeft"))
	layer.Send(sel("setOpaque:"), true)
	view.Send(sel("setLayer:"), layer)
	view.Send(sel("setWantsLayer:"), true)
	const trackingOptions = 0x01 | 0x02 | 0x04 | 0x80 | 0x200 // entered and exited, moved, cursor update, always, in the visible rect
	area := class("NSTrackingArea").Send(sel("alloc")).Send(sel("initWithRect:options:owner:userInfo:"),
		CGRect{}, uint(trackingOptions), view, objc.ID(0))
	view.Send(sel("addTrackingArea:"), area)
	release(area)
	view.Send(sel("registerForDraggedTypes:"), nsArray(nsString(typeFileURL), nsString(typeString)))

	win.Send(sel("setContentView:"), view)
	win.Send(sel("setDelegate:"), view)
	w.win, w.view, w.layer = win, view, layer
	w.d.mu.Lock()
	w.d.windows[view] = w
	w.d.windows[win] = w
	w.d.mu.Unlock()

	if w.opts.Icon != nil && len(w.d.windowList()) == 1 {
		setAppIcon(w.opts.Icon) // macOS shows the application's icon, not a window's
	}
	win.Send(sel("center"))
	win.Send(sel("makeKeyAndOrderFront:"), objc.ID(0))
	win.Send(sel("makeFirstResponder:"), view)
	w.d.app.Send(sel("activateIgnoringOtherApps:"), true)
	w.mu.Lock()
	w.shown = true
	w.mu.Unlock()
	w.configure()
	if w.opts.Fullscreen {
		win.Send(sel("toggleFullScreen:"), objc.ID(0))
	}
	return nil
}

// windowList returns the open windows.
func (d *Driver) windowList() []*Window {
	d.mu.Lock()
	defer d.mu.Unlock()
	var ws []*Window
	for id, w := range d.windows {
		if id == w.view {
			ws = append(ws, w)
		}
	}
	return ws
}

// configure sends a ConfigEvent if the size, scale or state changed, and
// asks for a frame. It reports whether the size changed. Main thread.
func (w *Window) configure() bool {
	if w.view == 0 {
		return false
	}
	b := objc.Send[CGRect](w.view, sel("bounds"))
	s := objc.Send[float64](w.win, sel("backingScaleFactor"))
	if s <= 0 {
		s = 1
	}
	full := objc.Send[uint](w.win, sel("styleMask"))&styleFullScreen != 0
	zoomed := !full && objc.Send[bool](w.win, sel("isZoomed"))
	mini := objc.Send[bool](w.win, sel("isMiniaturized"))
	if w.metal != 0 {
		w.metal.Send(sel("setContentsScale:"), s)
		w.metal.Send(sel("setDrawableSize:"), CGSize{math.Round(b.Size.Width * s), math.Round(b.Size.Height * s)})
	}
	w.layer.Send(sel("setContentsScale:"), s)
	custom := w.opts.CustomTitleBar && !full
	var buttons image.Rectangle
	if custom {
		buttons = w.systemButtons(b, s)
	}
	w.mu.Lock()
	w.minimized, w.maximized, w.fullscreen = mini, zoomed, full
	if !w.shown || w.closed || w.minimized {
		w.mu.Unlock()
		return false
	}
	w.w, w.h = int(math.Round(b.Size.Width*s)), int(math.Round(b.Size.Height*s))
	w.scale = float32(s)
	c := platform.ConfigEvent{Window: w, Width: w.w, Height: w.h, Scale: w.scale, Maximized: zoomed,
		Fullscreen: full, ClientDecorated: custom, SystemEdges: custom, SystemButtons: buttons}
	resized := c.Width != w.cfg.Width || c.Height != w.cfg.Height
	changed := c != w.cfg
	if changed {
		w.cfg = c
		w.invalid = true
	}
	w.mu.Unlock()
	if changed {
		w.d.q.Push(c)
		w.d.wakeFrames()
	}
	return resized
}

// systemButtons returns where the close, minimize and zoom buttons are
// over the content, in physical pixels from the top-left corner.
func (w *Window) systemButtons(bounds CGRect, s float64) image.Rectangle {
	var r image.Rectangle
	for kind := range 3 { // NSWindowCloseButton, NSWindowMiniaturizeButton, NSWindowZoomButton
		b := w.win.Send(sel("standardWindowButton:"), uint(kind))
		if b == 0 || objc.Send[bool](b, sel("isHidden")) {
			continue
		}
		f := objc.Send[CGRect](b, sel("convertRect:toView:"), objc.Send[CGRect](b, sel("bounds")), objc.ID(0))
		f = objc.Send[CGRect](w.view, sel("convertRect:fromView:"), f, objc.ID(0))
		top := bounds.Size.Height - f.Origin.Y - f.Size.Height
		br := image.Rect(int(math.Floor(f.Origin.X*s)), int(math.Floor(top*s)),
			int(math.Ceil((f.Origin.X+f.Size.Width)*s)), int(math.Ceil((top+f.Size.Height)*s)))
		r = r.Union(br)
	}
	return r
}

// waitFrame waits, briefly, for the application to present a frame at
// the new size, so a live resize shows content instead of an empty
// area. Calls the application makes meanwhile still run.
func (w *Window) waitFrame() {
	w.mu.Lock()
	want := image.Pt(w.w, w.h)
	w.mu.Unlock()
	deadline := time.After(frameWaitDuringLiveResize)
	for {
		select {
		case p := <-w.presented:
			if p == want {
				return
			}
		case <-w.d.callWake:
			w.d.runCalls()
		case <-deadline:
			return
		}
	}
}

func (w *Window) now() time.Duration { return time.Since(w.d.start) }

// emit sends an event of the window, or holds it while a key goes
// through the input method.
func (w *Window) emit(e platform.Event) {
	if w.collecting {
		w.collected = append(w.collected, e)
		return
	}
	w.d.q.Push(e)
}

// position returns where an event happened in the view, in physical
// pixels from the top-left corner.
func (w *Window) position(ev objc.ID) (x, y float32) {
	return w.fromWindow(objc.Send[CGPoint](ev, sel("locationInWindow")))
}

// fromWindow converts a point in window coordinates to physical pixels
// of the view from its top-left corner.
func (w *Window) fromWindow(p CGPoint) (x, y float32) {
	p = objc.Send[CGPoint](w.view, sel("convertPoint:fromView:"), p, objc.ID(0))
	b := objc.Send[CGRect](w.view, sel("bounds"))
	w.mu.Lock()
	s := float64(w.scale)
	w.mu.Unlock()
	return float32(p.X * s), float32((b.Size.Height - p.Y) * s)
}

// Delegate and view callbacks, on the main thread.

func (w *Window) resized() {
	if w.configure() && w.liveResize {
		w.waitFrame()
	}
	w.d.wakeFrames()
}

func (w *Window) focused(on bool) {
	if !on {
		w.releaseKeys()
	}
	w.d.q.Push(platform.FocusEvent{Window: w, Focused: on})
	w.applyCapture()
}

// releaseKeys sends the releases of the keys held: they go to the
// window that has the focus now.
func (w *Window) releaseKeys() {
	for k := range w.pressed {
		w.d.q.Push(platform.KeyEvent{Window: w, Key: k, Mods: mods(objc.Send[uint](class("NSEvent"), sel("modifierFlags"))), Time: w.now()})
	}
	clear(w.pressed)
}

// Keyboard.

func (w *Window) keyDown(ev objc.ID) {
	code := objc.Send[uint16](ev, sel("keyCode"))
	flags := objc.Send[uint](ev, sel("modifierFlags"))
	k := keyCodes[code]
	key := platform.KeyEvent{Window: w, Key: k, Pressed: true, Repeat: objc.Send[bool](ev, sel("isARepeat")),
		Logical: keyLogical(ev), Mods: mods(flags), Time: w.now()}
	composing := w.marked != ""
	w.mu.Lock()
	t := w.text
	w.mu.Unlock()
	if t == nil || t.Kind == platform.InputPassword || flags&(flagCommand|flagControl) != 0 {
		// No input method: shortcuts, no text field, or a password.
		if !composing {
			w.sendKey(key)
		}
		if flags&(flagCommand|flagControl) == 0 {
			if s := textOnly(goString(ev.Send(sel("characters")))); s != "" {
				w.d.q.Push(platform.TextEvent{Window: w, Text: s})
			}
		}
		return
	}
	w.collecting, w.collected, w.imeTouched = true, nil, false
	if ctx := w.view.Send(sel("inputContext")); ctx != 0 {
		objc.Send[bool](ctx, sel("handleEvent:"), ev)
	} else {
		w.view.Send(sel("interpretKeyEvents:"), nsArray(ev))
	}
	w.collecting = false
	if !composing && !w.imeTouched { // the input method did not take the key
		w.sendKey(key)
	}
	for _, e := range w.collected {
		w.d.q.Push(e)
	}
	w.collected = nil
}

func (w *Window) sendKey(e platform.KeyEvent) {
	if e.Key == platform.KeyNone {
		return
	}
	if w.pressed == nil {
		w.pressed = map[platform.Key]bool{}
	}
	if e.Pressed {
		e.Repeat = e.Repeat || w.pressed[e.Key]
		w.pressed[e.Key] = true
	} else {
		if !w.pressed[e.Key] {
			return // the press went to the input method or to another window
		}
		delete(w.pressed, e.Key)
	}
	w.d.q.Push(e)
}

func (w *Window) keyUp(ev objc.ID) {
	k := keyCodes[objc.Send[uint16](ev, sel("keyCode"))]
	w.sendKey(platform.KeyEvent{Window: w, Key: k, Logical: keyLogical(ev),
		Mods: mods(objc.Send[uint](ev, sel("modifierFlags"))), Time: w.now()})
}

// flagsChanged turns the presses and releases of modifier keys into key
// events.
func (w *Window) flagsChanged(ev objc.ID) {
	k := keyCodes[objc.Send[uint16](ev, sel("keyCode"))]
	flags := objc.Send[uint](ev, sel("modifierFlags"))
	down, ok := modifierDown(k, flags)
	if !ok {
		return
	}
	e := platform.KeyEvent{Window: w, Key: k, Mods: mods(flags), Time: w.now()}
	if k == platform.KeyCapsLock { // one event per press: the lock changed
		e.Pressed = true
		w.sendKey(e)
		e.Pressed = false
		w.sendKey(e)
		return
	}
	if down != w.pressed[k] {
		e.Pressed = down
		w.sendKey(e)
	}
}

// keyLogical returns the character the key gives without modifiers in
// the current layout.
func keyLogical(ev objc.ID) rune {
	if objc.Send[bool](ev, sel("respondsToSelector:"), sel("charactersByApplyingModifiers:")) { // macOS 10.15
		return logical(goString(ev.Send(sel("charactersByApplyingModifiers:"), uint(0))))
	}
	return logical(goString(ev.Send(sel("charactersIgnoringModifiers"))))
}

// Pointer.

func eventButton(ev objc.ID) platform.Buttons {
	switch objc.Send[int](ev, sel("buttonNumber")) {
	case 0:
		return platform.ButtonLeft
	case 1:
		return platform.ButtonRight
	case 2:
		return platform.ButtonMiddle
	case 3:
		return platform.ButtonBack
	case 4:
		return platform.ButtonForward
	}
	return 0
}

// mouse sends a pointer event for a mouse event of the view.
func (w *Window) mouse(ev objc.ID, kind platform.PointerKind) {
	var b platform.Buttons
	switch kind {
	case platform.PointerPress:
		b = eventButton(ev)
		w.buttons |= b
		if b == platform.ButtonLeft {
			release(w.lastDown)
			w.lastDown = retain(ev)
		}
	case platform.PointerRelease:
		b = eventButton(ev)
		if w.buttons&b == 0 {
			return // pressed elsewhere, or the system took the press
		}
		w.buttons &^= b
	case platform.PointerMove:
		w.syncButtons()
		if w.locked {
			w.relative(ev)
			return
		}
		w.applyCursor()
	}
	dev := platform.DeviceMouse
	if objc.Send[int16](ev, sel("subtype")) == 1 { // NSEventSubtypeTabletPoint
		dev = platform.DevicePen
	}
	x, y := w.position(ev)
	w.lastX, w.lastY = x, y
	w.d.q.Push(platform.PointerEvent{Window: w, Kind: kind, Device: dev, X: x, Y: y,
		Button: b, Buttons: w.buttons, Mods: mods(objc.Send[uint](ev, sel("modifierFlags"))), Time: w.now()})
}

// syncButtons releases the buttons the window thinks held but are up: a
// window drag or a drag out took their releases.
func (w *Window) syncButtons() {
	if w.buttons == 0 {
		return
	}
	held := objc.Send[uint](class("NSEvent"), sel("pressedMouseButtons"))
	for i, b := range []platform.Buttons{platform.ButtonLeft, platform.ButtonRight, platform.ButtonMiddle, platform.ButtonBack, platform.ButtonForward} {
		if w.buttons&b != 0 && held&(1<<i) == 0 {
			w.buttons &^= b
			w.d.q.Push(platform.PointerEvent{Window: w, Kind: platform.PointerRelease, Button: b, Buttons: w.buttons,
				X: w.lastX, Y: w.lastY, Time: w.now()})
		}
	}
}

func (w *Window) crossing(ev objc.ID, entered bool) {
	w.inside = entered
	kind := platform.PointerLeave
	if entered {
		kind = platform.PointerEnter
		w.applyCursor()
	} else if w.cursorHidden && !w.locked {
		class("NSCursor").Send(sel("unhide"))
		w.cursorHidden = false
	}
	x, y := w.position(ev)
	w.lastX, w.lastY = x, y
	w.d.q.Push(platform.PointerEvent{Window: w, Kind: kind, X: x, Y: y, Buttons: w.buttons,
		Mods: mods(objc.Send[uint](ev, sel("modifierFlags"))), Time: w.now()})
}

func (w *Window) scroll(ev objc.ID) {
	x, y := w.position(ev)
	dx, dy := objc.Send[float64](ev, sel("scrollingDeltaX")), objc.Send[float64](ev, sel("scrollingDeltaY"))
	e := platform.ScrollEvent{Window: w, X: x, Y: y,
		Phase:    gesturePhase(objc.Send[uint](ev, sel("phase")), objc.Send[uint](ev, sel("momentumPhase"))),
		Inverted: objc.Send[bool](ev, sel("isDirectionInvertedFromDevice")),
		Mods:     mods(objc.Send[uint](ev, sel("modifierFlags"))), Time: w.now()}
	// AppKit's deltas move the content: positive shows what is above
	// and to the left.
	if objc.Send[bool](ev, sel("hasPreciseScrollingDeltas")) {
		w.mu.Lock()
		s := float64(w.scale)
		w.mu.Unlock()
		e.Unit, e.DX, e.DY = platform.ScrollPixels, float32(-dx*s), float32(-dy*s)
	} else {
		e.Unit, e.DX, e.DY = platform.ScrollLines, float32(-dx), float32(-dy)
	}
	if e.DX == 0 && e.DY == 0 && e.Phase == platform.PhaseNone {
		return
	}
	w.d.q.Push(e)
}

func (w *Window) gesture(ev objc.ID, magnify bool) {
	x, y := w.position(ev)
	e := platform.GestureEvent{Window: w, X: x, Y: y, Scale: 1,
		Phase: gesturePhase(objc.Send[uint](ev, sel("phase")), 0), Time: w.now()}
	if magnify {
		e.Scale = float32(1 + objc.Send[float64](ev, sel("magnification")))
	} else { // degrees, counterclockwise
		e.Rotation = float32(-float64(objc.Send[float32](ev, sel("rotation"))) * math.Pi / 180)
	}
	w.d.q.Push(e)
}

// Input method (NSTextInputClient, ADR 0006). Ranges are UTF-16 offsets
// in the text around the caret the application gave.

func (w *Window) insertText(str objc.ID) {
	s := textOnly(goString(str))
	had := w.marked != ""
	w.marked = ""
	if had {
		w.imeTouched = true
	}
	switch {
	case s != "":
		w.emit(platform.TextEvent{Window: w, Text: s}) // replaces the preedit
	case had:
		w.emit(platform.PreeditEvent{Window: w})
	}
}

func (w *Window) setMarkedText(str objc.ID, selected _NSRange) {
	s := goString(str)
	w.marked = s
	w.imeTouched = true
	start := byteOffset(s, int(selected.Location))
	end := byteOffset(s, int(selected.Location+selected.Length))
	w.emit(platform.PreeditEvent{Window: w, Text: s, CaretStart: start, CaretEnd: end})
}

func (w *Window) unmarkText() {
	if w.marked == "" {
		return
	}
	s := w.marked
	w.marked = ""
	w.imeTouched = true
	w.emit(platform.TextEvent{Window: w, Text: textOnly(s)})
}

func (w *Window) selectedRange() _NSRange {
	w.mu.Lock()
	t := w.text
	w.mu.Unlock()
	if t == nil {
		return _NSRange{nsNotFound, 0}
	}
	a, b := utf16Offset(t.Surrounding, t.Selection.Start), utf16Offset(t.Surrounding, t.Selection.End)
	if a > b {
		a, b = b, a
	}
	return _NSRange{uint(a), uint(b - a)}
}

func (w *Window) markedRange() _NSRange {
	if w.marked == "" {
		return _NSRange{nsNotFound, 0}
	}
	r := w.selectedRange()
	if r.Location == nsNotFound {
		r.Location = 0
	}
	return _NSRange{r.Location, uint(utf16Len(w.marked))}
}

// caretOnScreen returns the caret in screen coordinates: the input
// method opens its candidate window next to it.
func (w *Window) caretOnScreen() CGRect {
	w.mu.Lock()
	t, s := w.text, float64(w.scale)
	w.mu.Unlock()
	if t == nil || s <= 0 {
		return CGRect{}
	}
	c := t.Caret
	b := objc.Send[CGRect](w.view, sel("bounds"))
	r := CGRect{Origin: CGPoint{float64(c.Min.X) / s, b.Size.Height - float64(c.Max.Y)/s},
		Size: CGSize{float64(c.Dx()) / s, float64(c.Dy()) / s}}
	r = objc.Send[CGRect](w.view, sel("convertRect:toView:"), r, objc.ID(0))
	return objc.Send[CGRect](w.win, sel("convertRectToScreen:"), r)
}

// applyTextInput tells the input method about the text field. Main
// thread.
func (w *Window) applyTextInput(changedField bool) {
	ctx := w.view.Send(sel("inputContext"))
	if ctx == 0 {
		return
	}
	if changedField && w.marked != "" {
		ctx.Send(sel("discardMarkedText"))
		w.marked = ""
		w.d.q.Push(platform.PreeditEvent{Window: w})
	}
	ctx.Send(sel("invalidateCharacterCoordinates"))
}

// Cursor.

// cursorSelectors are the NSCursor class methods of each shape, the
// first one the system has. The private diagonal ones have no public
// counterpart before macOS 15. No other private ones: NSCursor says it
// responds to _moveCursor, and throws when it is called.
var cursorSelectors = map[platform.Cursor][]string{
	platform.CursorDefault:      {"arrowCursor"},
	platform.CursorText:         {"IBeamCursor"},
	platform.CursorPointer:      {"pointingHandCursor"},
	platform.CursorCrosshair:    {"crosshairCursor"},
	platform.CursorMove:         {"openHandCursor"},
	platform.CursorGrab:         {"openHandCursor"},
	platform.CursorGrabbing:     {"closedHandCursor"},
	platform.CursorNotAllowed:   {"operationNotAllowedCursor"},
	platform.CursorWait:         {"arrowCursor"},
	platform.CursorProgress:     {"arrowCursor"},
	platform.CursorHelp:         {"arrowCursor"},
	platform.CursorResizeEW:     {"resizeLeftRightCursor"},
	platform.CursorResizeNS:     {"resizeUpDownCursor"},
	platform.CursorResizeNESW:   {"_windowResizeNorthEastSouthWestCursor", "crosshairCursor"},
	platform.CursorResizeNWSE:   {"_windowResizeNorthWestSouthEastCursor", "crosshairCursor"},
	platform.CursorResizeColumn: {"columnResizeCursor", "resizeLeftRightCursor"},
	platform.CursorResizeRow:    {"rowResizeCursor", "resizeUpDownCursor"},
	platform.CursorZoomIn:       {"zoomInCursor", "arrowCursor"},
	platform.CursorZoomOut:      {"zoomOutCursor", "arrowCursor"},
}

func nsCursor(c platform.Cursor) objc.ID {
	cls := class("NSCursor")
	for _, name := range cursorSelectors[c] {
		if objc.Send[bool](cls, sel("respondsToSelector:"), sel(name)) {
			return cls.Send(sel(name))
		}
	}
	return cls.Send(sel("arrowCursor"))
}

// applyCursor shows the cursor the application asked for while the
// pointer is over the view. Main thread.
func (w *Window) applyCursor() {
	if !w.inside && !w.locked {
		return
	}
	w.mu.Lock()
	c := w.cursor
	w.mu.Unlock()
	hide := w.locked || c == platform.CursorNone && w.cursorImage == 0
	if hide {
		if !w.cursorHidden {
			class("NSCursor").Send(sel("hide"))
			w.cursorHidden = true
		}
		return
	}
	if w.cursorHidden {
		class("NSCursor").Send(sel("unhide"))
		w.cursorHidden = false
	}
	if w.cursorImage != 0 {
		w.cursorImage.Send(sel("set"))
		return
	}
	nsCursor(c).Send(sel("set"))
}

// platform.Window methods, called from application goroutines.

// SetTitle implements platform.Window.
func (w *Window) SetTitle(s string) {
	w.d.post(func() {
		if w.win != 0 {
			w.win.Send(sel("setTitle:"), nsString(s))
		}
	})
}

// Size implements platform.Window.
func (w *Window) Size() (int, int, float32) {
	w.mu.Lock()
	defer w.mu.Unlock()
	return w.w, w.h, w.scale
}

// Invalidate implements platform.Window.
func (w *Window) Invalidate() {
	w.mu.Lock()
	w.invalid = !w.closed
	w.mu.Unlock()
	w.d.wakeFrames()
}

// SetCursor implements platform.Window.
func (w *Window) SetCursor(c platform.Cursor) {
	w.mu.Lock()
	w.cursor = c
	w.mu.Unlock()
	w.d.post(w.applyCursor)
}

// SetTextInput implements platform.Window.
func (w *Window) SetTextInput(s *platform.TextInputState) {
	w.mu.Lock()
	same := s == nil && w.text == nil || s != nil && w.text != nil && *s == *w.text
	field := (s == nil) != (w.text == nil) || s != nil && w.text != nil && s.Kind != w.text.Kind
	if s != nil {
		c := *s
		s = &c
	}
	w.text = s
	w.mu.Unlock()
	if !same {
		w.d.post(func() {
			if w.view != 0 {
				w.applyTextInput(field)
			}
		})
	}
}

// Native implements platform.Window: a CAMetalLayer, which replaces the
// layer the software renderer presents to.
func (w *Window) Native() platform.Native {
	var layer objc.ID
	_ = w.d.call(func() {
		if w.metal == 0 && w.view != 0 {
			w.metal = retain(class("CAMetalLayer").Send(sel("layer")))
			w.view.Send(sel("setLayer:"), w.metal)
			w.configure()
		}
		layer = w.metal
	})
	return platform.Native{Kind: platform.NativeMetal, Window: uintptr(layer)}
}

// Buffer implements platform.Window. The frame persists between frames
// (Present copies all of it), so it is stale only when new.
func (w *Window) Buffer() (*platform.Buffer, error) {
	w.mu.Lock()
	pw, ph, closed := w.w, w.h, w.closed
	w.mu.Unlock()
	if closed {
		return nil, errClosed
	}
	pw, ph = max(pw, 1), max(ph, 1)
	w.pmu.Lock()
	defer w.pmu.Unlock()
	if pw != w.fw || ph != w.fh {
		w.frame, w.fw, w.fh, w.fresh = make([]byte, pw*ph*4), pw, ph, true
	}
	w.acquired = true
	b := &platform.Buffer{Pix: w.frame, Stride: w.fw * 4, Width: w.fw, Height: w.fh}
	if w.fresh {
		b.Stale = []image.Rectangle{image.Rect(0, 0, w.fw, w.fh)}
	}
	return b, nil
}

// Present implements platform.Window: a copy of the frame becomes a
// CGImage, the contents of the view's layer.
func (w *Window) Present([]image.Rectangle) error {
	w.pmu.Lock()
	defer w.pmu.Unlock()
	w.mu.Lock()
	closed := w.closed
	w.mu.Unlock()
	if closed {
		return errClosed
	}
	if !w.acquired {
		return errors.New("cocoa: Present without Buffer")
	}
	w.acquired, w.fresh = false, false
	data := cfDataCreate(0, unsafe.Pointer(&w.frame[0]), len(w.frame))
	if data == 0 {
		return errors.New("cocoa: CFDataCreate failed")
	}
	provider := cgDataProviderCreateWithCFData(data)
	cfRelease(data)
	img := cgImageCreate(w.fw, w.fh, 8, 32, w.fw*4, srgb, bitmapBGRX, provider, 0, false, 0)
	cgDataProviderRelease(provider)
	if img == 0 {
		return errors.New("cocoa: CGImageCreate failed")
	}
	size := image.Pt(w.fw, w.fh)
	if !w.d.post(func() { w.show(img, size) }) {
		cgImageRelease(img)
		return errNotRunning
	}
	return nil
}

// show puts a frame on the screen. Main thread.
func (w *Window) show(img uintptr, size image.Point) {
	defer cgImageRelease(img)
	if w.layer == 0 {
		return
	}
	tx := class("CATransaction")
	tx.Send(sel("begin"))
	tx.Send(sel("setDisableActions:"), true) // no fade between frames
	w.layer.Send(sel("setContents:"), objc.ID(img))
	tx.Send(sel("commit"))
	select { // keep only the latest size for waitFrame
	case <-w.presented:
	default:
	}
	w.presented <- size
}

// Close implements platform.Window.
func (w *Window) Close() {
	w.mu.Lock()
	if w.closed {
		w.mu.Unlock()
		return
	}
	w.closed, w.invalid = true, false
	w.mu.Unlock()
	w.d.post(w.destroy)
}

// destroy closes the window and lets its objects go. Main thread.
func (w *Window) destroy() {
	w.mu.Lock()
	w.closed = true
	w.mu.Unlock()
	if w.win == 0 {
		return
	}
	w.releaseCapture()
	if w.cursorHidden {
		class("NSCursor").Send(sel("unhide"))
		w.cursorHidden = false
	}
	w.view.Send(sel("unregisterDraggedTypes"))
	w.win.Send(sel("setDelegate:"), objc.ID(0))
	w.win.Send(sel("orderOut:"), objc.ID(0))
	w.win.Send(sel("close"))
	w.d.mu.Lock()
	delete(w.d.windows, w.view)
	delete(w.d.windows, w.win)
	w.d.mu.Unlock()
	for _, o := range []objc.ID{w.lastDown, w.cursorImage, w.metal, w.layer, w.view, w.win} {
		release(o)
	}
	w.lastDown, w.cursorImage, w.metal, w.layer, w.view, w.win = 0, 0, 0, 0, 0, 0
}

// The title bar (Options.CustomTitleBar): the content goes under a
// transparent title bar, and the system keeps its buttons at the top
// left and resizes the window from its edges.

// StartMove implements platform.TitleBar.
func (w *Window) StartMove() {
	w.d.post(func() {
		if w.win != 0 && w.lastDown != 0 && w.buttons&platform.ButtonLeft != 0 {
			w.win.Send(sel("performWindowDragWithEvent:"), w.lastDown)
			w.syncButtons()
		}
	})
}

// StartResize implements platform.TitleBar. The system resizes the
// window from its edges itself (ConfigEvent.SystemEdges).
func (w *Window) StartResize(platform.Edges) {}

// SetMaximized implements platform.TitleBar: macOS zooms the window.
func (w *Window) SetMaximized(on bool) {
	w.d.post(func() {
		if w.win != 0 && objc.Send[bool](w.win, sel("isZoomed")) != on {
			w.win.Send(sel("zoom:"), objc.ID(0))
		}
	})
}

// Minimize implements platform.TitleBar.
func (w *Window) Minimize() {
	w.d.post(func() {
		if w.win != 0 {
			w.win.Send(sel("miniaturize:"), objc.ID(0))
		}
	})
}

// ShowMenu implements platform.TitleBar. macOS windows have no window
// menu: nothing opens.
func (w *Window) ShowMenu(_, _ int) {}

// SetFullscreen implements platform.Fullscreener: the window gets a
// space of its own, as the green button does.
func (w *Window) SetFullscreen(on bool) {
	w.d.post(func() {
		if w.win == 0 {
			return
		}
		full := objc.Send[uint](w.win, sel("styleMask"))&styleFullScreen != 0
		if full != on {
			w.win.Send(sel("toggleFullScreen:"), objc.ID(0))
		}
	})
}
