package win32

import (
	"errors"
	"fmt"
	"image"
	"math"
	"sync"
	"time"
	"unicode"
	"unsafe"

	"golang.org/x/sys/windows"

	"github.com/mago-ui/mago/internal/platform"
)

// Window implements platform.Window.
type Window struct {
	d    *Driver
	hwnd uintptr
	opts platform.Options

	// mu guards what the window thread and the application share. Lock
	// order: Driver.mu before Window.mu.
	mu         sync.Mutex
	guard      string // why closing needs the user's answer; "" if it does not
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
	cfg        platform.ConfigEvent   // last sent
	dropData   map[string][]byte      // the files of the last drop, until FinishDrop
	controls   []platform.ControlArea // the title bar's controls (CustomTitleBar)
	dropAccept platform.DropAction    // the application's answer to the drag over the window

	// pmu guards the frame and the presenter, used on the application's
	// goroutine.
	pmu       sync.Mutex
	frame     []byte
	fw, fh    int
	fresh     bool // frame just allocated: all of it is stale
	acquired  bool
	dx        *dxgiPresenter
	dxErr     error // why DXGI is not used; GDI then
	presented chan image.Point

	// Window thread only.
	pressed    map[platform.Key]bool // keys whose press was sent
	inside     bool                  // the pointer is in the client area
	ncInside   bool                  // the pointer is over the maximize button (CustomTitleBar)
	buttons    platform.Buttons
	chars      textChar
	imeOn      bool
	composing  bool
	placement  windowPlacement // where the window was before fullscreen
	icon       uintptr         // HICON, 0 if none
	cap        windowCapture
	dropTarget uintptr // its IDropTarget, registered with OLE; 0 if none
}

var (
	_ platform.Window       = (*Window)(nil)
	_ platform.CloseGuarder = (*Window)(nil)
)

var errClosed = errors.New("win32: window is closed")

// NewWindow implements platform.Driver.
func (d *Driver) NewWindow(o platform.Options) (platform.Window, error) {
	w := &Window{d: d, opts: o, scale: 1, presented: make(chan image.Point, 1), imeOn: true}
	var err error
	if e := d.call(func() { err = w.create() }); e != nil {
		return nil, e
	}
	if err != nil {
		return nil, err
	}
	return w, nil
}

// create opens the window on the window thread, sized for the DPI of the
// monitor it lands on.
func (w *Window) create() error {
	d := w.d
	title, err := windows.UTF16PtrFromString(w.opts.Title)
	if err != nil {
		return fmt.Errorf("win32: title: %w", err)
	}
	d.mu.Lock()
	d.creating = w
	d.mu.Unlock()
	hwnd, _, callErr := procCreateWindowExW.Call(0, uintptr(unsafe.Pointer(className)), uintptr(unsafe.Pointer(title)),
		wsOverlappedWindow, cwUseDefault, cwUseDefault, cwUseDefault, cwUseDefault, 0, 0, uintptr(d.instance), 0)
	d.mu.Lock()
	d.creating = nil
	d.mu.Unlock()
	if hwnd == 0 {
		return fmt.Errorf("win32: CreateWindowExW: %w", callErr)
	}
	w.hwnd = hwnd
	dpi := w.dpi()
	w.mu.Lock()
	w.scale = float32(dpi) / defaultDPI
	w.mu.Unlock()
	size := w.opts.Size
	if size.X <= 0 || size.Y <= 0 {
		size = image.Pt(800, 600)
	}
	cx, cy := w.outerSize(size, dpi)
	// The frame changes: CreateWindowExW computed the client area before
	// the window was known to the driver.
	procSetWindowPos.Call(hwnd, 0, 0, 0, uintptr(cx), uintptr(cy), swpNoMove|swpNoZOrder|swpNoActivate|swpFrameChanged)
	w.setDarkTitleBar(d.Settings().ColorScheme == platform.SchemeDark)
	if w.opts.Icon != nil {
		w.setIcon(w.opts.Icon)
	}
	w.applyTextInput() // no text field yet: IME off
	w.registerDropTarget()
	procShowWindow.Call(hwnd, swShow)
	w.mu.Lock()
	w.shown = true
	w.mu.Unlock()
	w.configure()
	if w.opts.Fullscreen {
		w.SetFullscreen(true)
	}
	return nil
}

func (w *Window) dpi() uint32 {
	if procGetDpiForWindow.Find() != nil {
		return defaultDPI
	}
	r, _, _ := procGetDpiForWindow.Call(w.hwnd)
	if r == 0 {
		return defaultDPI
	}
	return uint32(r)
}

// outerSize returns the window size for a client area of logical size at
// dpi.
func (w *Window) outerSize(size image.Point, dpi uint32) (int32, int32) {
	s := float64(dpi) / defaultDPI
	rc := rect{0, 0, int32(math.Round(float64(size.X) * s)), int32(math.Round(float64(size.Y) * s))}
	if procAdjustWindowRectExForDpi.Find() == nil {
		procAdjustWindowRectExForDpi.Call(uintptr(unsafe.Pointer(&rc)), wsOverlappedWindow, 0, 0, uintptr(dpi))
	}
	if w.opts.CustomTitleBar {
		rc.top = 0 // the client area takes the caption and the top border
	}
	return rc.right - rc.left, rc.bottom - rc.top
}

// configure sends a ConfigEvent if the size, scale or state changed, and
// asks for a frame. It reports whether the size changed.
func (w *Window) configure() bool {
	var rc rect
	procGetClientRect.Call(w.hwnd, uintptr(unsafe.Pointer(&rc)))
	w.mu.Lock()
	if !w.shown || w.closed || w.minimized {
		w.mu.Unlock()
		return false
	}
	w.w, w.h = int(rc.right-rc.left), int(rc.bottom-rc.top)
	custom := w.opts.CustomTitleBar && !w.fullscreen
	c := platform.ConfigEvent{Window: w, Width: w.w, Height: w.h, Scale: w.scale, Maximized: w.maximized,
		Fullscreen: w.fullscreen, ClientDecorated: custom, SystemEdges: custom}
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

// waitFrame waits, briefly, for the application to present a frame at the
// new size, so a live resize shows content instead of a stretched or empty
// area. Calls the application makes meanwhile still run.
func (w *Window) waitFrame() {
	w.mu.Lock()
	want := image.Pt(w.w, w.h)
	w.mu.Unlock()
	deadline := time.After(frameWaitDuringLiveResize * time.Millisecond)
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

// handle processes a message; ok false passes it to DefWindowProc.
func (w *Window) handle(msg uint32, wParam, lParam uintptr) (r uintptr, ok bool) {
	switch msg {
	case wmSize:
		w.mu.Lock()
		w.minimized = wParam == sizeMinimized
		w.maximized = wParam == sizeMaximized
		w.mu.Unlock()
		if wParam != sizeMinimized && w.configure() {
			w.waitFrame()
		}
		w.d.wakeFrames() // a frame asked while minimized comes now
		w.applyCapture()
		return 0, true
	case wmMove:
		w.applyCapture()
	case wmInput:
		w.rawInput(lParam)
	case wmDropFiles:
		w.dropFiles(wParam)
		return 0, true
	case wmDpiChanged:
		w.mu.Lock()
		w.scale = float32(wParam&0xffff) / defaultDPI
		w.mu.Unlock()
		suggested := *(**rect)(unsafe.Pointer(&lParam)) // the system's RECT
		procSetWindowPos.Call(w.hwnd, 0, uintptr(suggested.left), uintptr(suggested.top),
			uintptr(suggested.right-suggested.left), uintptr(suggested.bottom-suggested.top), swpNoZOrder|swpNoActivate)
		w.configure() // the scale changed even if the size did not
		return 0, true
	case wmGetMinMaxInfo:
		if m := w.opts.MinSize; m.X > 0 || m.Y > 0 {
			mmi := *(**minMaxInfo)(unsafe.Pointer(&lParam))
			cx, cy := w.outerSize(m, w.dpi())
			mmi.minTrackSize = point{cx, cy}
			return 0, true
		}
	case wmPaint:
		var ps paintStruct
		hdc, _, _ := procBeginPaint.Call(w.hwnd, uintptr(unsafe.Pointer(&ps)))
		if w.pmu.TryLock() { // GDI fallback: put the last frame back
			if w.dx == nil && w.frame != nil {
				w.blit(hdc)
			}
			w.pmu.Unlock()
		}
		procEndPaint.Call(w.hwnd, uintptr(unsafe.Pointer(&ps)))
		return 0, true
	case wmEraseBkgnd:
		return 1, true
	case wmClose:
		w.d.q.Push(platform.CloseRequestEvent{Window: w})
		return 0, true
	case wmQueryEndSession:
		// The session is ending. A window that must ask holds it up:
		// Windows shows its reason while the application asks the user.
		w.mu.Lock()
		reason := w.guard
		w.mu.Unlock()
		if reason == "" {
			return 1, true
		}
		if p, err := windows.UTF16PtrFromString(reason); err == nil {
			procShutdownBlockReasonCreate.Call(w.hwnd, uintptr(unsafe.Pointer(p)))
		}
		w.d.q.Push(platform.QuitRequestEvent{})
		return 0, true
	case wmEndSession:
		if wParam != 0 { // it ends now, whatever the answer
			w.d.q.Push(platform.QuitRequestEvent{Lost: true})
		}
		return 0, true
	case wmNCDestroy:
		w.d.mu.Lock()
		delete(w.d.windows, w.hwnd)
		w.d.mu.Unlock()
	case wmSetFocus, wmKillFocus:
		if msg == wmKillFocus {
			clear(w.pressed) // releases go to the window that has focus now
		}
		w.d.q.Push(platform.FocusEvent{Window: w, Focused: msg == wmSetFocus})
		w.applyCapture()
	case wmSetCursor:
		if lParam&0xffff == htClient {
			w.setCursorNow()
			return 1, true
		}
	case wmKeyDown, wmKeyUp:
		w.key(msg == wmKeyDown, wParam, lParam)
		return 0, true
	case wmSysKeyDown, wmSysKeyUp:
		w.key(msg == wmSysKeyDown, wParam, lParam)
		return 0, false // DefWindowProc keeps Alt+F4 and Alt+Space
	case wmChar:
		if s := w.chars.add(uint16(wParam)); s != "" {
			w.d.q.Push(platform.TextEvent{Window: w, Text: s})
		}
		return 0, true
	case wmSysChar:
		if wParam != ' ' { // Alt+letter: no beep for a missing menu mnemonic
			return 0, true
		}
	case wmSysCommand:
		if wParam&0xfff0 == scKeyMenu && lParam == 0 { // Alt or F10 alone: no system menu focus
			return 0, true
		}
	case wmNCCalcSize:
		return w.ncCalcSize(wParam, lParam)
	case wmNCHitTest:
		return w.ncHitTest(lParam)
	case wmNCMouseMove, wmNCMouseLeave, wmNCLButtonDown, wmNCLButtonUp, wmNCLButtonDblClk, wmNCRButtonDown, wmNCRButtonUp:
		if w.opts.CustomTitleBar {
			return w.ncMouse(msg, wParam, lParam)
		}
	case wmMouseMove:
		kind := platform.PointerMove
		if w.track(false) {
			kind = platform.PointerEnter
		}
		w.pointer(kind, 0, lParam)
		return 0, true
	case wmMouseLeave:
		if w.inside {
			w.inside = false
			w.pointer(platform.PointerLeave, 0, lParam)
		}
		return 0, true
	case wmLButtonDown, wmRButtonDown, wmMButtonDown, wmXButtonDown,
		wmLButtonUp, wmRButtonUp, wmMButtonUp, wmXButtonUp:
		w.button(msg, wParam, lParam)
		return xButtonResult(msg), true
	case wmCaptureChanged:
		if w.buttons != 0 { // another window took the mouse mid-drag
			w.buttons = 0
			w.pointer(platform.PointerCancel, 0, 0)
		}
	case wmMouseWheel, wmMouseHWheel:
		w.wheel(msg == wmMouseHWheel, wParam, lParam)
		return 0, true
	case wmImeSetContext:
		if wParam != 0 { // the application draws the preedit: hide the IME's window
			lParam &^= iscShowUICompWindow
		}
		r, _, _ := procDefWindowProcW.Call(w.hwnd, uintptr(msg), wParam, lParam)
		return r, true
	case wmImeStartComposition:
		w.composing = true
		w.placeIME()
		return 0, true
	case wmImeComposition:
		w.composition(lParam)
		return 0, true // DefWindowProc would turn the result into WM_IME_CHAR
	case wmImeEndComposition:
		if w.composing {
			w.composing = false
			w.d.q.Push(platform.PreeditEvent{Window: w})
		}
		return 0, true
	case wmImeRequest:
		if wParam == imrQueryCharPosition && lParam != 0 && w.charPosition(lParam) {
			return 1, true
		}
	case wmSettingChange, wmThemeChanged, wmDwmColorizationChanged:
		w.d.refreshSettings()
	}
	return 0, false
}

// Keyboard.

func (w *Window) key(pressed bool, wParam, lParam uintptr) {
	vk := wParam
	if vk == vkProcessKey {
		return // the IME took the key
	}
	k := keyFromLParam(lParam)
	if k == platform.KeyNone { // synthesized input without a scan code
		sc, _, _ := procMapVirtualKeyW.Call(vk, mapvkVKToVscEx) // 0xE0xx for extended keys
		code := uint16(sc & 0xff)
		if sc>>8&0xff == 0xe0 {
			code |= 0x100
		}
		k = scanKeys[code]
	}
	w.sendKey(k, vk, pressed, pressed && lParam>>30&1 != 0)
}

// sendKey sends a key event for k, of virtual key vk.
func (w *Window) sendKey(k platform.Key, vk uintptr, pressed, repeat bool) {
	if w.pressed == nil {
		w.pressed = map[platform.Key]bool{}
	}
	if !pressed && !w.pressed[k] {
		return // the press went to the IME (or to another window)
	}
	repeat = repeat || pressed && w.pressed[k]
	if pressed {
		w.pressed[k] = true
	} else {
		delete(w.pressed, k)
	}
	var logical rune
	if c, _, _ := procMapVirtualKeyW.Call(vk, mapvkVKToChar); c&0x7fffffff >= 0x20 {
		logical = unicode.ToLower(rune(c & 0x7fffffff)) // the top bit marks dead keys
	}
	mods := keyMods()
	if w.cap.winHeld { // the hook took the Windows key from the system
		mods |= platform.ModSuper
	}
	w.d.q.Push(platform.KeyEvent{
		Window: w, Key: k, Pressed: pressed, Repeat: repeat,
		Logical: logical, Mods: mods, Time: w.now(),
	})
}

func keyMods() platform.Modifiers {
	state := func(vk uintptr) int16 {
		r, _, _ := procGetKeyState.Call(vk)
		return int16(r)
	}
	var m platform.Modifiers
	if state(vkShift) < 0 {
		m |= platform.ModShift
	}
	if state(vkControl) < 0 {
		m |= platform.ModCtrl
	}
	if state(vkMenu) < 0 {
		m |= platform.ModAlt
	}
	if state(vkLWin) < 0 || state(vkRWin) < 0 {
		m |= platform.ModSuper
	}
	if state(vkCapital)&1 != 0 {
		m |= platform.ModCapsLock
	}
	if state(vkNumLock)&1 != 0 {
		m |= platform.ModNumLock
	}
	return m
}

// Pointer.

func mouseButton(msg uint32, wParam uintptr) platform.Buttons {
	switch msg {
	case wmLButtonDown, wmLButtonUp:
		return platform.ButtonLeft
	case wmRButtonDown, wmRButtonUp:
		return platform.ButtonRight
	case wmMButtonDown, wmMButtonUp:
		return platform.ButtonMiddle
	}
	if wParam>>16&0xffff == 2 {
		return platform.ButtonForward
	}
	return platform.ButtonBack
}

// xButtonResult is what the button messages return: TRUE for XBUTTON.
func xButtonResult(msg uint32) uintptr {
	if msg == wmXButtonDown || msg == wmXButtonUp {
		return 1
	}
	return 0
}

// button sends the press or release of a mouse button, at lParam in
// client coordinates, and holds the mouse while a button is down.
func (w *Window) button(msg uint32, wParam, lParam uintptr) {
	b := mouseButton(msg, wParam)
	switch msg {
	case wmLButtonDown, wmRButtonDown, wmMButtonDown, wmXButtonDown:
		if w.buttons == 0 {
			procSetCapture.Call(w.hwnd)
		}
		w.buttons |= b
		w.pointer(platform.PointerPress, b, lParam)
	default:
		w.buttons &^= b
		w.pointer(platform.PointerRelease, b, lParam)
		if w.buttons == 0 {
			procReleaseCapture.Call()
		}
	}
}

func (w *Window) pointer(kind platform.PointerKind, b platform.Buttons, lParam uintptr) {
	dev := platform.DeviceMouse
	if extra, _, _ := procGetMessageExtraInfo.Call(); extra&penOrTouchSignatureMask == penOrTouchSignature {
		dev = platform.DevicePen // mouse messages Windows made from pen or touch input
		if extra&penOrTouchTouchFlag != 0 {
			dev = platform.DeviceTouch
		}
	}
	w.d.q.Push(platform.PointerEvent{
		Window: w, Kind: kind, Device: dev,
		X: float32(int16(lParam)), Y: float32(int16(lParam >> 16)),
		Button: b, Buttons: w.buttons, Mods: keyMods(), Time: w.now(),
	})
}

func (w *Window) wheel(horizontal bool, wParam, lParam uintptr) {
	delta := float32(int16(wParam>>16)) / 120 // WHEEL_DELTA: one notch
	pt := point{int32(int16(lParam)), int32(int16(lParam >> 16))}
	procScreenToClient.Call(w.hwnd, uintptr(unsafe.Pointer(&pt)))
	e := platform.ScrollEvent{Window: w, X: float32(pt.x), Y: float32(pt.y), Unit: platform.ScrollLines, Mods: keyMods(), Time: w.now()}
	if horizontal {
		e.DX = delta // positive: tilted right
	} else {
		e.DY = -delta // positive wheel delta: rotated away from the user, content moves down
	}
	w.d.q.Push(e)
}

// Input method (IMM32, ADR 0006).

// applyTextInput turns the IME on for text fields (off for none and for
// passwords) and moves its windows to the caret. Window thread.
func (w *Window) applyTextInput() {
	w.mu.Lock()
	t := w.text
	w.mu.Unlock()
	on := t != nil && t.Kind != platform.InputPassword
	if on != w.imeOn {
		flags := uintptr(0) // no context: the IME is off
		if on {
			flags = iaceDefault
		}
		procImmAssociateContextEx.Call(w.hwnd, 0, flags)
		w.imeOn = on
	}
	if on {
		w.placeIME()
	}
}

// placeIME puts the IME's windows at the caret: the composition window
// (hidden, but some IMEs read its position) and the candidate list, which
// must not cover the caret line (CFS_EXCLUDE).
func (w *Window) placeIME() {
	w.mu.Lock()
	t := w.text
	w.mu.Unlock()
	if t == nil {
		return
	}
	himc, _, _ := procImmGetContext.Call(w.hwnd)
	if himc == 0 {
		return
	}
	defer procImmReleaseContext.Call(w.hwnd, himc)
	c := t.Caret
	cf := compositionForm{style: cfsPoint, pos: point{int32(c.Min.X), int32(c.Min.Y)}}
	procImmSetCompositionWindow.Call(himc, uintptr(unsafe.Pointer(&cf)))
	cand := candidateForm{style: cfsExclude, pos: point{int32(c.Min.X), int32(c.Max.Y)},
		area: rect{int32(c.Min.X), int32(c.Min.Y), int32(c.Max.X), int32(c.Max.Y)}}
	procImmSetCandidateWindow.Call(himc, uintptr(unsafe.Pointer(&cand)))
}

// composition reads the result and the composition string.
func (w *Window) composition(lParam uintptr) {
	himc, _, _ := procImmGetContext.Call(w.hwnd)
	if himc == 0 {
		return
	}
	defer procImmReleaseContext.Call(w.hwnd, himc)
	read := func(kind uintptr) []byte {
		n, _, _ := procImmGetCompositionString.Call(himc, kind, 0, 0) // size in bytes
		if int32(n) <= 0 {
			return nil
		}
		buf := make([]byte, n)
		procImmGetCompositionString.Call(himc, kind, uintptr(unsafe.Pointer(&buf[0])), n)
		return buf
	}
	str := func(b []byte) string {
		if len(b) < 2 {
			return ""
		}
		return windows.UTF16ToString(unsafe.Slice((*uint16)(unsafe.Pointer(&b[0])), len(b)/2))
	}
	if lParam&gcsResultStr != 0 {
		if s := str(read(gcsResultStr)); s != "" {
			w.d.q.Push(platform.TextEvent{Window: w, Text: s})
		}
	}
	if lParam&gcsCompStr != 0 {
		s := str(read(gcsCompStr))
		cursor := math.MaxInt
		if lParam&gcsCursorPos != 0 {
			r, _, _ := procImmGetCompositionString.Call(himc, gcsCursorPos, 0, 0) // UTF-16 offset
			cursor = int(int32(r))
		}
		var attrs []byte
		if lParam&gcsCompAttr != 0 {
			attrs = read(gcsCompAttr)
		}
		start, end := preeditCaret(s, cursor, attrs)
		w.d.q.Push(platform.PreeditEvent{Window: w, Text: s, CaretStart: start, CaretEnd: end})
	}
	w.placeIME()
}

// charPosition answers IMR_QUERYCHARPOSITION: where on screen the
// composition is, to place the candidate window.
func (w *Window) charPosition(lParam uintptr) bool {
	w.mu.Lock()
	t := w.text
	w.mu.Unlock()
	if t == nil {
		return false
	}
	cp := *(**imeCharPosition)(unsafe.Pointer(&lParam)) // owned by the IME
	c := t.Caret
	pt := point{int32(c.Min.X), int32(c.Min.Y)}
	procClientToScreen.Call(w.hwnd, uintptr(unsafe.Pointer(&pt)))
	cp.pt, cp.lineHeight = pt, uint32(c.Dy())
	var rc rect
	procGetClientRect.Call(w.hwnd, uintptr(unsafe.Pointer(&rc)))
	tl, br := point{rc.left, rc.top}, point{rc.right, rc.bottom}
	procClientToScreen.Call(w.hwnd, uintptr(unsafe.Pointer(&tl)))
	procClientToScreen.Call(w.hwnd, uintptr(unsafe.Pointer(&br)))
	cp.document = rect{tl.x, tl.y, br.x, br.y}
	return true
}

// platform.Window methods, called from application goroutines.

// SetTitle implements platform.Window.
func (w *Window) SetTitle(s string) {
	t, err := windows.UTF16PtrFromString(s)
	if err != nil {
		return
	}
	w.d.post(func() { procSetWindowTextW.Call(w.hwnd, uintptr(unsafe.Pointer(t))) })
}

// SetCloseGuard implements platform.CloseGuarder.
func (w *Window) SetCloseGuard(reason string) {
	w.mu.Lock()
	was := w.guard
	w.guard = reason
	w.mu.Unlock()
	if was != "" && reason == "" {
		w.d.post(func() { procShutdownBlockReasonDestroy.Call(w.hwnd) })
	}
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
	w.d.post(func() {
		if w.inside {
			w.setCursorNow()
		}
	})
}

// SetTextInput implements platform.Window.
func (w *Window) SetTextInput(s *platform.TextInputState) {
	w.mu.Lock()
	same := s == nil && w.text == nil || s != nil && w.text != nil && *s == *w.text
	if s != nil {
		c := *s
		s = &c
	}
	w.text = s
	w.mu.Unlock()
	if !same {
		w.d.post(w.applyTextInput)
	}
}

// Native implements platform.Window.
func (w *Window) Native() platform.Native {
	return platform.Native{Kind: platform.NativeWin32, Display: uintptr(w.d.instance), Window: w.hwnd}
}

// Buffer implements platform.Window. The frame persists between frames
// (DXGI copies all of it each time), so it is stale only when new.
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

// Present implements platform.Window: the whole frame goes to a DXGI swap
// chain, or through GDI if Direct3D 11 is not available.
func (w *Window) Present([]image.Rectangle) error {
	w.pmu.Lock()
	defer w.pmu.Unlock()
	w.mu.Lock()
	closed := w.closed
	w.mu.Unlock()
	if closed {
		w.releasePresenter()
		return errClosed
	}
	if !w.acquired {
		return errors.New("win32: Present without Buffer")
	}
	w.acquired, w.fresh = false, false
	if w.dx == nil && w.dxErr == nil {
		var dx *dxgiPresenter
		var err error
		if e := w.d.call(func() { dx, err = newDXGIPresenter(w.hwnd, w.fw, w.fh) }); e != nil {
			return e
		}
		w.dx, w.dxErr = dx, err
	}
	if w.dx != nil {
		err := w.dx.resize(w.fw, w.fh)
		if err == nil {
			err = w.dx.present(w.frame, w.fw*4)
		}
		if err != nil {
			w.releasePresenter()
			w.dxErr = err
		}
	}
	if w.dx == nil {
		hdc, _, _ := procGetDC.Call(w.hwnd)
		if hdc != 0 {
			w.blit(hdc)
			procReleaseDC.Call(w.hwnd, hdc)
		}
	}
	select { // keep only the latest size for waitFrame
	case <-w.presented:
	default:
	}
	w.presented <- image.Pt(w.fw, w.fh)
	return nil
}

// releasePresenter drops the swap chain. pmu held.
func (w *Window) releasePresenter() {
	if w.dx != nil {
		w.dx.close()
		w.dx = nil
	}
}

// blit copies the frame with GDI. pmu held.
func (w *Window) blit(hdc uintptr) {
	bmi := bitmapInfoHeader{width: int32(w.fw), height: -int32(w.fh), planes: 1, bitCount: 32} // top-down rows
	bmi.size = uint32(unsafe.Sizeof(bmi))
	procStretchDIBits.Call(hdc, 0, 0, uintptr(w.fw), uintptr(w.fh), 0, 0, uintptr(w.fw), uintptr(w.fh),
		uintptr(unsafe.Pointer(&w.frame[0])), uintptr(unsafe.Pointer(&bmi)), dibRGBColors, srcCopy)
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

// destroy destroys the window on the window thread. The swap chain is
// released here if the application is not presenting, else by Present.
func (w *Window) destroy() {
	w.mu.Lock()
	w.closed = true
	w.mu.Unlock()
	if w.pmu.TryLock() {
		w.releasePresenter()
		w.pmu.Unlock()
	}
	w.releaseCapture()
	w.revokeDropTarget()
	procDestroyWindow.Call(w.hwnd)
	if w.icon != 0 {
		procDestroyIcon.Call(w.icon)
		w.icon = 0
	}
}

// setDarkTitleBar follows the system dark mode in the title bar (Windows
// 10 20H1 and later; ignored before).
func (w *Window) setDarkTitleBar(dark bool) {
	if procDwmSetWindowAttribute.Find() != nil {
		return
	}
	v := int32(0)
	if dark {
		v = 1
	}
	procDwmSetWindowAttribute.Call(w.hwnd, dwmwaUseImmersiveDarkMode, uintptr(unsafe.Pointer(&v)), 4)
}

// Cursors (IDC_* resource ids).
const (
	idcArrow       = 32512
	idcIBeam       = 32513
	idcWait        = 32514
	idcCross       = 32515
	idcSizeNWSE    = 32642
	idcSizeNESW    = 32643
	idcSizeWE      = 32644
	idcSizeNS      = 32645
	idcSizeAll     = 32646
	idcNo          = 32648
	idcHand        = 32649
	idcAppStarting = 32650
	idcHelp        = 32651
)

var cursorIDs = map[platform.Cursor]uintptr{
	platform.CursorDefault: idcArrow, platform.CursorText: idcIBeam, platform.CursorPointer: idcHand,
	platform.CursorCrosshair: idcCross, platform.CursorMove: idcSizeAll,
	platform.CursorGrab: idcHand, platform.CursorGrabbing: idcSizeAll, // Windows has no grab hands
	platform.CursorNotAllowed: idcNo, platform.CursorWait: idcWait, platform.CursorProgress: idcAppStarting,
	platform.CursorHelp: idcHelp, platform.CursorResizeEW: idcSizeWE, platform.CursorResizeNS: idcSizeNS,
	platform.CursorResizeNESW: idcSizeNESW, platform.CursorResizeNWSE: idcSizeNWSE,
	platform.CursorResizeColumn: idcSizeWE, platform.CursorResizeRow: idcSizeNS,
	platform.CursorZoomIn: idcArrow, platform.CursorZoomOut: idcArrow,
}

// cursorHandle returns the system cursor for c; 0 hides it.
func cursorHandle(c platform.Cursor) uintptr {
	id, ok := cursorIDs[c]
	if !ok {
		return 0 // CursorNone
	}
	h, _, _ := procLoadCursorW.Call(0, id)
	return h
}
