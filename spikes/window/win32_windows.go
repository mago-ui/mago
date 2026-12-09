package main

// Win32 backend: user32/gdi32 called through golang.org/x/sys/windows
// (LazyDLL + syscall), window procedure via windows.NewCallback. No cgo.
//
// HiDPI: the process is Per-Monitor-V2 aware; the window is sized for the
// DPI of its monitor and follows WM_DPICHANGED when moved between monitors.

import (
	"fmt"
	"math"
	"runtime"
	"sync"
	"sync/atomic"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
)

const backendNames = "win32"

func init() { runtime.LockOSThread() } // the window must live on one OS thread

var (
	user32 = windows.NewLazySystemDLL("user32.dll")
	gdi32  = windows.NewLazySystemDLL("gdi32.dll")

	procRegisterClassExW              = user32.NewProc("RegisterClassExW")
	procCreateWindowExW               = user32.NewProc("CreateWindowExW")
	procDefWindowProcW                = user32.NewProc("DefWindowProcW")
	procDestroyWindow                 = user32.NewProc("DestroyWindow")
	procShowWindow                    = user32.NewProc("ShowWindow")
	procTranslateMessage              = user32.NewProc("TranslateMessage")
	procDispatchMessageW              = user32.NewProc("DispatchMessageW")
	procPostQuitMessage               = user32.NewProc("PostQuitMessage")
	procBeginPaint                    = user32.NewProc("BeginPaint")
	procEndPaint                      = user32.NewProc("EndPaint")
	procInvalidateRect                = user32.NewProc("InvalidateRect")
	procSetTimer                      = user32.NewProc("SetTimer")
	procKillTimer                     = user32.NewProc("KillTimer")
	procPeekMessageW                  = user32.NewProc("PeekMessageW")
	procUpdateWindow                  = user32.NewProc("UpdateWindow")
	procIsIconic                      = user32.NewProc("IsIconic")
	procWaitMessage                   = user32.NewProc("WaitMessage")
	procDwmFlush                      = windows.NewLazySystemDLL("dwmapi.dll").NewProc("DwmFlush")
	procLoadCursorW                   = user32.NewProc("LoadCursorW")
	procGetClientRect                 = user32.NewProc("GetClientRect")
	procSetWindowPos                  = user32.NewProc("SetWindowPos")
	procSetProcessDpiAwarenessContext = user32.NewProc("SetProcessDpiAwarenessContext")
	procGetDpiForWindow               = user32.NewProc("GetDpiForWindow")
	procAdjustWindowRectExForDpi      = user32.NewProc("AdjustWindowRectExForDpi")
	procStretchDIBits                 = gdi32.NewProc("StretchDIBits")
	procGdiFlush                      = gdi32.NewProc("GdiFlush")
	procGetDC                         = user32.NewProc("GetDC")
	procReleaseDC                     = user32.NewProc("ReleaseDC")
	procValidateRect                  = user32.NewProc("ValidateRect")
	procClientToScreen                = user32.NewProc("ClientToScreen")

	imm32                       = windows.NewLazySystemDLL("imm32.dll")
	procImmGetContext           = imm32.NewProc("ImmGetContext")
	procImmReleaseContext       = imm32.NewProc("ImmReleaseContext")
	procImmGetCompositionString = imm32.NewProc("ImmGetCompositionStringW")
	procImmSetCompositionWindow = imm32.NewProc("ImmSetCompositionWindow")
	procImmSetCandidateWindow   = imm32.NewProc("ImmSetCandidateWindow")
	procImmGetOpenStatus        = imm32.NewProc("ImmGetOpenStatus")
	procImmGetConversionStatus  = imm32.NewProc("ImmGetConversionStatus")
	procGetKeyboardLayout       = user32.NewProc("GetKeyboardLayout")
)

const (
	wmDestroy       = 0x0002
	wmSize          = 0x0005
	wmPaint         = 0x000F
	wmClose         = 0x0010
	wmEraseBkgnd    = 0x0014
	wmKeyDown       = 0x0100
	wmTimer         = 0x0113
	wmQuit          = 0x0012
	wmEnterSizeMove = 0x0231
	wmExitSizeMove  = 0x0232
	pmRemove        = 0x0001
	wmLButtonDown   = 0x0201
	wmDpiChanged    = 0x02E0
	wmSetFocus      = 0x0007
	wmKillFocus     = 0x0008
	wmChar          = 0x0102

	// IMM32 (spike 1.5)
	wmImeStartComposition = 0x010D
	wmImeEndComposition   = 0x010E
	wmImeComposition      = 0x010F
	wmImeSetContext       = 0x0281
	wmImeNotify           = 0x0282
	wmImeRequest          = 0x0288
	wmInputLangChange     = 0x0051
	vkProcessKey          = 0xE5
	imrQueryCharPosition  = 0x0006
	iscShowUICompWindow   = 0x80000000
	gcsCompStr            = 0x0008
	gcsCursorPos          = 0x0080
	gcsResultStr          = 0x0800
	cfsPoint              = 0x0002
	cfsExclude            = 0x0080

	wsOverlappedWindow = 0x00CF0000
	cwUseDefault       = 0x80000000
	swShow             = 5
	swpNoMove          = 0x0002
	swpNoZOrder        = 0x0004
	swpNoActivate      = 0x0010
	idcArrow           = 32512
	csHRedraw          = 0x0002
	csVRedraw          = 0x0001
	dibRGBColors       = 0
	srcCopy            = 0x00CC0020
)

// DPI_AWARENESS_CONTEXT_PER_MONITOR_AWARE_V2 == (DPI_AWARENESS_CONTEXT)-4
var dpiAwarenessPerMonitorV2 = ^uintptr(3)

type wndClassEx struct {
	size       uint32
	style      uint32
	wndProc    uintptr
	clsExtra   int32
	wndExtra   int32
	instance   windows.Handle
	icon       uintptr
	cursor     uintptr
	background uintptr
	menuName   *uint16
	className  *uint16
	iconSm     uintptr
}

type point struct{ x, y int32 }

type winMsg struct {
	hwnd    uintptr
	message uint32
	wParam  uintptr
	lParam  uintptr
	time    uint32
	pt      point
	private uint32
}

type rect struct{ left, top, right, bottom int32 }

type paintStruct struct {
	hdc       uintptr
	erase     int32
	rcPaint   rect
	restore   int32
	incUpdate int32
	reserved  [32]byte
}

type bitmapInfoHeader struct {
	size          uint32
	width         int32
	height        int32
	planes        uint16
	bitCount      uint16
	compression   uint32
	sizeImage     uint32
	xPelsPerMeter int32
	yPelsPerMeter int32
	clrUsed       uint32
	clrImportant  uint32
}

type win32Window struct {
	o         options
	hwnd      uintptr
	scale     float64
	rend      renderer
	ime       textInput // non-nil for scenes that take text (ime)
	frame     []byte    // BGRX, which is what a 32-bit BI_RGB DIB is
	fw, fh    int
	pending   uint16 // high surrogate waiting for its pair in WM_CHAR
	start     time.Time
	st        stats
	quitErr   error
	closing   bool // DestroyWindow called; WM_QUIT is on its way
	watch     watchdog
	blitFails int // StretchDIBits calls that copied nothing
	dx        *dxgiPresenter
	dxFailed  bool
	sizing    sizeMoveStats
}

// compositionForm and candidateForm are COMPOSITIONFORM and CANDIDATEFORM.
type compositionForm struct {
	style uint32
	pos   point
	area  rect
}

type candidateForm struct {
	index uint32
	style uint32
	pos   point
	area  rect
}

func run(o options) (stats, error) {
	if o.backend != "auto" && o.backend != "win32" {
		return stats{}, fmt.Errorf("unknown backend %q (have: %s)", o.backend, backendNames)
	}
	// Fails harmlessly on Windows < 10 1703; the window is then DPI-unaware.
	if procSetProcessDpiAwarenessContext.Find() == nil {
		procSetProcessDpiAwarenessContext.Call(dpiAwarenessPerMonitorV2)
	}

	w := &win32Window{o: o, scale: 1, start: time.Now()}
	rend, err := newRenderer(o)
	if err != nil {
		return stats{}, err
	}
	w.rend = rend
	if ti, ok := rend.(textInput); ok {
		w.ime = ti
	}
	var instance windows.Handle
	if err := windows.GetModuleHandleEx(0, nil, &instance); err != nil {
		return stats{}, fmt.Errorf("GetModuleHandleEx: %w", err)
	}
	className, _ := windows.UTF16PtrFromString("MagoSpikeWindow")
	title, _ := windows.UTF16PtrFromString(o.title)
	cursor, _, _ := procLoadCursorW.Call(0, idcArrow)
	wc := wndClassEx{
		style:     csHRedraw | csVRedraw,
		wndProc:   windows.NewCallback(w.wndProc),
		instance:  instance,
		cursor:    cursor,
		className: className,
	}
	wc.size = uint32(unsafe.Sizeof(wc))
	if r, _, err := procRegisterClassExW.Call(uintptr(unsafe.Pointer(&wc))); r == 0 {
		return stats{}, fmt.Errorf("RegisterClassExW: %w", err)
	}
	hwnd, _, err := procCreateWindowExW.Call(0,
		uintptr(unsafe.Pointer(className)), uintptr(unsafe.Pointer(title)),
		wsOverlappedWindow, cwUseDefault, cwUseDefault, cwUseDefault, cwUseDefault,
		0, 0, uintptr(instance), 0)
	if hwnd == 0 {
		return stats{}, fmt.Errorf("CreateWindowExW: %w", err)
	}
	w.hwnd = hwnd

	// Size the window for the DPI of the monitor it landed on.
	dpi := uint32(96)
	if procGetDpiForWindow.Find() == nil {
		r, _, _ := procGetDpiForWindow.Call(hwnd)
		dpi = uint32(r)
	}
	w.scale = float64(dpi) / 96
	rc := rect{0, 0, int32(math.Round(float64(o.width) * w.scale)), int32(math.Round(float64(o.height) * w.scale))}
	if procAdjustWindowRectExForDpi.Find() == nil {
		procAdjustWindowRectExForDpi.Call(uintptr(unsafe.Pointer(&rc)), wsOverlappedWindow, 0, 0, uintptr(dpi))
	}
	procSetWindowPos.Call(hwnd, 0, 0, 0, uintptr(rc.right-rc.left), uintptr(rc.bottom-rc.top), swpNoMove|swpNoZOrder|swpNoActivate)
	eventf("win32: dpi %d, scale %.3g", dpi, w.scale)

	procShowWindow.Call(hwnd, swShow)

	// Frame pacing: drain messages, draw, then DwmFlush blocks until the
	// compositor's next vsync. The first Windows test drew on SetTimer(16 ms)
	// and got ~40 fps on a 60 Hz screen: USER timers tick at 15.6 ms, so a
	// 16 ms timer fires every 2nd tick at best. During a move or resize
	// Windows runs its own modal loop and this one stalls; a timer keeps
	// frames coming then (wmEnterSizeMove/wmExitSizeMove).
	var m winMsg
	for {
		for {
			r, _, _ := procPeekMessageW.Call(uintptr(unsafe.Pointer(&m)), 0, 0, 0, pmRemove)
			if r == 0 {
				break
			}
			if m.message == wmQuit {
				w.st.duration = time.Since(w.start)
				if w.blitFails > 0 {
					eventf("StretchDIBits copied nothing %d times in %d frames", w.blitFails, w.st.frames)
				}
				if w.dx != nil {
					w.dx.close()
				}
				return w.st, w.quitErr
			}
			procTranslateMessage.Call(uintptr(unsafe.Pointer(&m)))
			procDispatchMessageW.Call(uintptr(unsafe.Pointer(&m)))
		}
		if w.checkTimeout(hwnd) {
			continue // WM_DESTROY → WM_QUIT arrives on the next drain
		}
		if r, _, _ := procIsIconic.Call(hwnd); r != 0 {
			procWaitMessage.Call() // minimized: nothing to draw, don't spin
			continue
		}
		w.redraw(hwnd)
		if w.dx != nil {
			// Present(1) already waited for vsync.
		} else if err := procDwmFlush.Find(); err != nil {
			time.Sleep(16 * time.Millisecond)
		} else if hr, _, _ := procDwmFlush.Call(); hr != 0 {
			time.Sleep(16 * time.Millisecond) // DWM unavailable (e.g. RDP without composition)
		}
	}
}

// sizeMoveStats counts frames drawn inside one modal move/resize loop, to
// tell a starved timer from missing WM_SIZE redraws in test logs.
type sizeMoveStats struct {
	active        bool
	start         time.Time
	frames        int
	timer, resize int
	blitFails     int // w.blitFails when the loop started
}

// redraw draws a frame and puts it on screen now. -present dxgi (the
// default) goes through a DXGI swap chain (present_dxgi_windows.go).
// The GDI modes stay for comparison: paint goes through WM_PAINT
// (InvalidateRect + UpdateWindow send it synchronously), dc blits through
// GetDC outside WM_PAINT and flushes GDI. On Windows 10 both GDI modes
// lost frames: StretchDIBits copied nothing for 16% of frames during live
// resize (the square froze) and the IME window stayed white until the
// first resize. DXGI lost none.
func (w *win32Window) redraw(hwnd uintptr) {
	if w.o.present == "dxgi" {
		if w.render(hwnd) {
			w.presentDXGI(hwnd)
			procValidateRect.Call(hwnd, 0)
		}
		return
	}
	if w.o.present != "dc" {
		procInvalidateRect.Call(hwnd, 0, 0)
		procUpdateWindow.Call(hwnd)
		return
	}
	if !w.render(hwnd) {
		return
	}
	hdc, _, _ := procGetDC.Call(hwnd)
	if hdc == 0 {
		return
	}
	w.blit(hdc)
	procReleaseDC.Call(hwnd, hdc)
	procGdiFlush.Call()
	procValidateRect.Call(hwnd, 0) // this frame covers any pending WM_PAINT
}

// checkTimeout closes the window once -timeout has passed.
func (w *win32Window) checkTimeout(hwnd uintptr) bool {
	if w.o.timeout > 0 && !w.closing && time.Since(w.start) >= w.o.timeout {
		w.closing = true
		eventf("timeout reached, closing")
		procDestroyWindow.Call(hwnd)
		return true
	}
	return false
}

func (w *win32Window) wndProc(hwnd, msg, wParam, lParam uintptr) uintptr {
	w.watch.enter(uint32(msg))
	defer w.watch.leave()
	switch msg {
	case wmPaint:
		w.paint(hwnd)
		return 0
	case wmEraseBkgnd:
		return 1 // we paint every pixel; avoids flicker
	case wmSize:
		pw, ph := int(lParam&0xFFFF), int(lParam>>16&0xFFFF)
		eventf("resize: %s", sizeString(int(float64(pw)/w.scale), int(float64(ph)/w.scale), w.scale))
		// Draw now instead of waiting for WM_PAINT: inside the modal
		// resize loop WM_PAINT and WM_TIMER are synthesized only when the
		// queue is empty, and a fast drag keeps it full of mouse input,
		// so the animation would freeze while the edge moves.
		if w.sizing.active && pw > 0 && ph > 0 {
			w.sizing.resize++
			w.redraw(hwnd)
		}
		return 0
	case wmDpiChanged:
		dpi := float64(wParam & 0xFFFF)
		w.scale = dpi / 96
		suggested := *(**rect)(unsafe.Pointer(&lParam)) // lParam points to a RECT owned by the system
		procSetWindowPos.Call(hwnd, 0, uintptr(suggested.left), uintptr(suggested.top),
			uintptr(suggested.right-suggested.left), uintptr(suggested.bottom-suggested.top), swpNoZOrder|swpNoActivate)
		eventf("dpi changed: %.0f (scale %.3g)", dpi, w.scale)
		return 0
	case wmEnterSizeMove:
		w.sizing = sizeMoveStats{active: true, start: time.Now(), frames: w.st.frames, blitFails: w.blitFails}
		procSetTimer.Call(hwnd, 1, 16, 0)
		return 0
	case wmExitSizeMove:
		procKillTimer.Call(hwnd, 1)
		d := time.Since(w.sizing.start)
		n := w.st.frames - w.sizing.frames
		eventf("move/resize loop: %d frames in %v (%.1f fps; %d from timer, %d from resize; %d blits copied nothing)",
			n, d.Round(time.Millisecond), float64(n)/d.Seconds(), w.sizing.timer, w.sizing.resize, w.blitFails-w.sizing.blitFails)
		w.sizing = sizeMoveStats{}
		return 0
	case wmTimer: // only inside the modal move/resize loop
		if !w.checkTimeout(hwnd) {
			w.sizing.timer++
			w.redraw(hwnd)
		}
		return 0
	case wmSetFocus, wmKillFocus:
		if w.ime != nil {
			w.ime.SetFocused(msg == wmSetFocus)
		}
	case wmImeSetContext:
		if w.ime != nil { // the field draws the preedit itself: hide the IME's composition window
			eventf("ime: WM_IME_SETCONTEXT active=%d lParam=0x%X", wParam, lParam)
			lParam &^= iscShowUICompWindow
		}
	case wmInputLangChange:
		eventf("input language: HKL 0x%X (lang 0x%04X)", lParam, lParam&0xFFFF)
	case wmImeNotify:
		if w.ime != nil {
			eventf("ime: WM_IME_NOTIFY 0x%X 0x%X", wParam, lParam)
		}
	case wmImeRequest:
		if w.ime != nil {
			if wParam == imrQueryCharPosition && lParam != 0 {
				w.charPosition(hwnd, lParam)
				return 1
			}
			eventf("ime: WM_IME_REQUEST 0x%X (not handled)", wParam)
		}
	case wmImeStartComposition:
		if w.ime != nil {
			eventf("ime: start composition")
			w.placeIME(hwnd)
			return 0 // no default composition window
		}
	case wmImeComposition:
		if w.ime != nil {
			w.composition(hwnd, lParam)
			return 0 // handled: DefWindowProc would turn the result into WM_IME_CHAR
		}
	case wmImeEndComposition:
		if w.ime != nil {
			eventf("ime: end composition")
			w.ime.SetPreedit("", 0)
			return 0
		}
	case wmChar:
		if w.ime != nil {
			eventf("char: U+%04X", wParam)
			w.char(uint16(wParam))
			return 0
		}
	case wmKeyDown:
		if w.ime != nil {
			eventf("key down: vk 0x%02X, %s", wParam, imeState(hwnd))
		} else {
			eventf("key down: vk 0x%02X", wParam)
		}
	case wmLButtonDown:
		eventf("left button at %d,%d", int16(lParam&0xFFFF), int16(lParam>>16&0xFFFF))
	case wmClose:
		eventf("close requested")
		procDestroyWindow.Call(hwnd)
		return 0
	case wmDestroy:
		procPostQuitMessage.Call(0)
		return 0
	}
	r, _, _ := procDefWindowProcW.Call(hwnd, msg, wParam, lParam)
	return r
}

func (w *win32Window) paint(hwnd uintptr) {
	var ps paintStruct
	hdc, _, _ := procBeginPaint.Call(hwnd, uintptr(unsafe.Pointer(&ps)))
	defer procEndPaint.Call(hwnd, uintptr(unsafe.Pointer(&ps)))
	// In dc mode frames are drawn by redraw; WM_PAINT (window shown,
	// uncovered) only puts the last frame back unless the size changed.
	if w.o.present == "dxgi" && !w.dxFailed {
		if (w.frame != nil && !w.sizeChanged(hwnd)) || w.render(hwnd) {
			w.presentDXGI(hwnd)
		}
		return
	}
	if w.o.present == "dc" && w.frame != nil && !w.sizeChanged(hwnd) {
		w.blit(hdc)
		return
	}
	if w.render(hwnd) {
		w.blit(hdc)
	}
}

// presentDXGI shows w.frame through the swap chain; on any error it logs
// once and falls back to GDI for the rest of the run.
func (w *win32Window) presentDXGI(hwnd uintptr) {
	if w.dxFailed {
		hdc, _, _ := procGetDC.Call(hwnd)
		w.blit(hdc)
		procReleaseDC.Call(hwnd, hdc)
		return
	}
	if w.dx == nil {
		dx, err := newDXGIPresenter(hwnd, w.fw, w.fh)
		if err != nil {
			eventf("dxgi: %v; falling back to GDI", err)
			w.dxFailed = true
			w.presentDXGI(hwnd)
			return
		}
		eventf("dxgi: Direct3D 11 %s", dx.driver)
		w.dx = dx
	}
	if err := w.dx.present(w.frame, w.fw, w.fh); err != nil {
		eventf("dxgi: %v; falling back to GDI", err)
		w.dx.close()
		w.dx, w.dxFailed = nil, true
	}
}

// sizeChanged reports whether the client area no longer matches the frame.
func (w *win32Window) sizeChanged(hwnd uintptr) bool {
	var rc rect
	procGetClientRect.Call(hwnd, uintptr(unsafe.Pointer(&rc)))
	return int(rc.right-rc.left) != w.fw || int(rc.bottom-rc.top) != w.fh
}

// render draws the next frame into w.frame at the client size; false if
// the window has no area.
func (w *win32Window) render(hwnd uintptr) bool {
	var rc rect
	procGetClientRect.Call(hwnd, uintptr(unsafe.Pointer(&rc)))
	pw, ph := int(rc.right-rc.left), int(rc.bottom-rc.top)
	if pw <= 0 || ph <= 0 {
		return false
	}
	if pw != w.fw || ph != w.fh {
		w.frame, w.fw, w.fh = make([]byte, pw*ph*4), pw, ph
		w.rend.Invalidate()
	}
	// The frame buffer persists, so only the regions the renderer reports
	// change; the whole DIB is still blitted (simple, fine for a spike).
	t0 := time.Now()
	w.rend.Render(w.frame, pw*4, pw, ph, w.scale, time.Since(w.start), nil)
	if w.st.frames == 0 {
		eventf("first frame: %dx%d px, rendered in %v, %v after start, present=%s",
			pw, ph, time.Since(t0).Round(time.Microsecond), time.Since(w.start).Round(time.Millisecond), w.o.present)
	}
	w.st.frames++
	return true
}

// blit copies w.frame to the device context.
func (w *win32Window) blit(hdc uintptr) {
	bmi := bitmapInfoHeader{
		width:    int32(w.fw),
		height:   -int32(w.fh), // top-down rows
		planes:   1,
		bitCount: 32,
	}
	bmi.size = uint32(unsafe.Sizeof(bmi))
	r, _, _ := procStretchDIBits.Call(hdc, 0, 0, uintptr(w.fw), uintptr(w.fh), 0, 0, uintptr(w.fw), uintptr(w.fh),
		uintptr(unsafe.Pointer(&w.frame[0])), uintptr(unsafe.Pointer(&bmi)), dibRGBColors, srcCopy)
	if r == 0 {
		if w.blitFails == 0 {
			eventf("StretchDIBits copied nothing (frame %dx%d); counting further cases", w.fw, w.fh)
		}
		w.blitFails++
	}
}

// charPosition answers IMR_QUERYCHARPOSITION: the IME asks where a
// character of the composition is (screen coordinates) to place its
// candidate window. The field knows only its caret, which is where the
// composition being converted sits.
func (w *win32Window) charPosition(hwnd, lParam uintptr) {
	type imeCharPosition struct {
		size, charPos uint32
		pt            point
		lineHeight    uint32
		document      rect
	}
	cp := *(**imeCharPosition)(unsafe.Pointer(&lParam)) // lParam points to a struct owned by the IME
	c := w.ime.CaretRect()
	pt := point{int32(c.Min.X), int32(c.Min.Y)}
	procClientToScreen.Call(hwnd, uintptr(unsafe.Pointer(&pt)))
	cp.pt, cp.lineHeight = pt, uint32(c.Dy())
	var rc rect
	procGetClientRect.Call(hwnd, uintptr(unsafe.Pointer(&rc)))
	tl, br := point{rc.left, rc.top}, point{rc.right, rc.bottom}
	procClientToScreen.Call(hwnd, uintptr(unsafe.Pointer(&tl)))
	procClientToScreen.Call(hwnd, uintptr(unsafe.Pointer(&br)))
	cp.document = rect{tl.x, tl.y, br.x, br.y}
}

// placeIME puts the IME's windows at the field's caret: the composition
// window (hidden, but some IMEs use its position) and the candidate list,
// which must not cover the caret line (CFS_EXCLUDE).
func (w *win32Window) placeIME(hwnd uintptr) {
	himc, _, _ := procImmGetContext.Call(hwnd)
	if himc == 0 {
		return
	}
	defer procImmReleaseContext.Call(hwnd, himc)
	c := w.ime.CaretRect()
	cf := compositionForm{style: cfsPoint, pos: point{int32(c.Min.X), int32(c.Min.Y)}}
	procImmSetCompositionWindow.Call(himc, uintptr(unsafe.Pointer(&cf)))
	cand := candidateForm{style: cfsExclude, pos: point{int32(c.Min.X), int32(c.Max.Y)},
		area: rect{int32(c.Min.X), int32(c.Min.Y), int32(c.Max.X), int32(c.Max.Y)}}
	procImmSetCandidateWindow.Call(himc, uintptr(unsafe.Pointer(&cand)))
}

// composition reads the result and/or the composition string.
func (w *win32Window) composition(hwnd, lParam uintptr) {
	himc, _, _ := procImmGetContext.Call(hwnd)
	if himc == 0 {
		return
	}
	defer procImmReleaseContext.Call(hwnd, himc)
	read := func(kind uintptr) string {
		n, _, _ := procImmGetCompositionString.Call(himc, kind, 0, 0) // size in bytes
		if int32(n) <= 0 {
			return ""
		}
		buf := make([]uint16, n/2)
		procImmGetCompositionString.Call(himc, kind, uintptr(unsafe.Pointer(&buf[0])), n)
		return windows.UTF16ToString(buf)
	}
	if lParam&gcsResultStr != 0 {
		if s := read(gcsResultStr); s != "" {
			w.ime.Commit(s)
			eventf("ime: commit %q", s)
		}
	}
	eventf("ime: composition flags 0x%X", lParam)
	if lParam&gcsCompStr != 0 {
		s := read(gcsCompStr)
		cur := 0
		if lParam&gcsCursorPos != 0 {
			r, _, _ := procImmGetCompositionString.Call(himc, gcsCursorPos, 0, 0) // UTF-16 offset
			cur = runesInUTF16Prefix(s, int(int32(r)))
		}
		w.ime.SetPreedit(s, cur)
		eventf("ime: preedit %q cursor %d", s, cur)
	} else if lParam&gcsResultStr != 0 {
		w.ime.SetPreedit("", 0)
	}
	w.placeIME(hwnd)
}

// char handles typed characters that did not go through composition.
func (w *win32Window) char(c uint16) {
	switch {
	case c == 0x08:
		w.ime.Backspace()
	case c == 0x1B:
		w.ime.Clear()
	case c < 0x20:
	case c >= 0xD800 && c < 0xDC00:
		w.pending = c
	case c >= 0xDC00 && c < 0xE000:
		if w.pending != 0 {
			w.ime.Commit(windows.UTF16ToString([]uint16{w.pending, c}))
			w.pending = 0
		}
	default:
		w.ime.Commit(string(rune(c)))
	}
}

// imeState describes the keyboard layout and the IME's open/conversion
// state for the log: with the Japanese IME on, keys arrive as VK_PROCESSKEY.
func imeState(hwnd uintptr) string {
	hkl, _, _ := procGetKeyboardLayout.Call(0)
	himc, _, _ := procImmGetContext.Call(hwnd)
	if himc == 0 {
		return fmt.Sprintf("HKL 0x%X, no input context", hkl)
	}
	defer procImmReleaseContext.Call(hwnd, himc)
	open, _, _ := procImmGetOpenStatus.Call(himc)
	var conv, sent uint32
	procImmGetConversionStatus.Call(himc, uintptr(unsafe.Pointer(&conv)), uintptr(unsafe.Pointer(&sent)))
	return fmt.Sprintf("HKL 0x%X, ime open %d, conversion 0x%X", hkl, open, conv)
}

// watchdog logs when the window thread is inside a message and has not
// dispatched another one for 500 ms (a hang shows up in the log with the message that
// caused it) and when it gets out again.
type watchdog struct {
	once  sync.Once
	depth atomic.Int32
	msg   atomic.Uint32
	since atomic.Int64 // unix nanos when the outermost message started
}

// Nested messages count as progress: the modal move/resize loop and the
// IME's own loops run inside one outer message but keep dispatching.
func (d *watchdog) enter(msg uint32) {
	d.once.Do(func() { go d.run() })
	d.depth.Add(1)
	d.msg.Store(msg)
	d.since.Store(time.Now().UnixNano())
}

func (d *watchdog) leave() {
	if d.depth.Add(-1) == 0 {
		d.since.Store(0)
	} else {
		d.since.Store(time.Now().UnixNano())
	}
}

func (d *watchdog) run() {
	var reported int64
	for range time.Tick(100 * time.Millisecond) {
		since := d.since.Load()
		switch {
		case since != 0 && reported != since && time.Since(time.Unix(0, since)) > 500*time.Millisecond:
			reported = since
			eventf("watchdog: window thread stuck in message 0x%04X for >500 ms", d.msg.Load())
		case reported != 0 && since != reported:
			eventf("watchdog: window thread free again")
			reported = 0
		}
	}
}
