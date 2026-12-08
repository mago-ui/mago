package main

// Win32 backend: user32/gdi32 called through golang.org/x/sys/windows
// (LazyDLL + syscall), window procedure via windows.NewCallback. No cgo.
//
// HiDPI: the process is Per-Monitor-V2 aware; the window is sized for the
// DPI of its monitor and follows WM_DPICHANGED when moved between monitors.

import (
	"fmt"
	"image"
	"math"
	"runtime"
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
	procGetMessageW                   = user32.NewProc("GetMessageW")
	procTranslateMessage              = user32.NewProc("TranslateMessage")
	procDispatchMessageW              = user32.NewProc("DispatchMessageW")
	procPostQuitMessage               = user32.NewProc("PostQuitMessage")
	procBeginPaint                    = user32.NewProc("BeginPaint")
	procEndPaint                      = user32.NewProc("EndPaint")
	procInvalidateRect                = user32.NewProc("InvalidateRect")
	procSetTimer                      = user32.NewProc("SetTimer")
	procLoadCursorW                   = user32.NewProc("LoadCursorW")
	procGetClientRect                 = user32.NewProc("GetClientRect")
	procSetWindowPos                  = user32.NewProc("SetWindowPos")
	procSetProcessDpiAwarenessContext = user32.NewProc("SetProcessDpiAwarenessContext")
	procGetDpiForWindow               = user32.NewProc("GetDpiForWindow")
	procAdjustWindowRectExForDpi      = user32.NewProc("AdjustWindowRectExForDpi")
	procStretchDIBits                 = gdi32.NewProc("StretchDIBits")
)

const (
	wmDestroy     = 0x0002
	wmSize        = 0x0005
	wmPaint       = 0x000F
	wmClose       = 0x0010
	wmEraseBkgnd  = 0x0014
	wmKeyDown     = 0x0100
	wmTimer       = 0x0113
	wmLButtonDown = 0x0201
	wmDpiChanged  = 0x02E0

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
	o       options
	hwnd    uintptr
	scale   float64
	img     *image.RGBA
	bgra    []byte
	start   time.Time
	st      stats
	quitErr error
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
	procSetTimer.Call(hwnd, 1, 16, 0) // ~60 Hz repaint; a real backend would use DwmFlush/DXGI waitable swapchain

	var m winMsg
	for {
		r, _, err := procGetMessageW.Call(uintptr(unsafe.Pointer(&m)), 0, 0, 0)
		switch int32(r) {
		case -1:
			return w.st, fmt.Errorf("GetMessageW: %w", err)
		case 0: // WM_QUIT
			w.st.duration = time.Since(w.start)
			return w.st, w.quitErr
		}
		procTranslateMessage.Call(uintptr(unsafe.Pointer(&m)))
		procDispatchMessageW.Call(uintptr(unsafe.Pointer(&m)))
	}
}

func (w *win32Window) wndProc(hwnd, msg, wParam, lParam uintptr) uintptr {
	switch msg {
	case wmPaint:
		w.paint(hwnd)
		return 0
	case wmEraseBkgnd:
		return 1 // we paint every pixel; avoids flicker
	case wmSize:
		pw, ph := int(lParam&0xFFFF), int(lParam>>16&0xFFFF)
		eventf("resize: %s", sizeString(int(float64(pw)/w.scale), int(float64(ph)/w.scale), w.scale))
		return 0
	case wmDpiChanged:
		dpi := float64(wParam & 0xFFFF)
		w.scale = dpi / 96
		suggested := *(**rect)(unsafe.Pointer(&lParam)) // lParam points to a RECT owned by the system
		procSetWindowPos.Call(hwnd, 0, uintptr(suggested.left), uintptr(suggested.top),
			uintptr(suggested.right-suggested.left), uintptr(suggested.bottom-suggested.top), swpNoZOrder|swpNoActivate)
		eventf("dpi changed: %.0f (scale %.3g)", dpi, w.scale)
		return 0
	case wmTimer:
		if w.o.timeout > 0 && time.Since(w.start) >= w.o.timeout {
			eventf("timeout reached, closing")
			procDestroyWindow.Call(hwnd)
			return 0
		}
		procInvalidateRect.Call(hwnd, 0, 0)
		return 0
	case wmKeyDown:
		eventf("key down: vk 0x%02X", wParam)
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

	var rc rect
	procGetClientRect.Call(hwnd, uintptr(unsafe.Pointer(&rc)))
	pw, ph := int(rc.right-rc.left), int(rc.bottom-rc.top)
	if pw <= 0 || ph <= 0 {
		return
	}
	if w.img == nil || w.img.Rect.Dx() != pw || w.img.Rect.Dy() != ph {
		w.img = image.NewRGBA(image.Rect(0, 0, pw, ph))
		w.bgra = make([]byte, pw*ph*4)
	}
	paint(w.img, w.scale, time.Since(w.start))
	for i := 0; i < len(w.img.Pix); i += 4 { // RGBA → BGRA
		w.bgra[i], w.bgra[i+1], w.bgra[i+2], w.bgra[i+3] = w.img.Pix[i+2], w.img.Pix[i+1], w.img.Pix[i], 0xFF
	}
	bmi := bitmapInfoHeader{
		width:    int32(pw),
		height:   -int32(ph), // top-down rows
		planes:   1,
		bitCount: 32,
	}
	bmi.size = uint32(unsafe.Sizeof(bmi))
	procStretchDIBits.Call(hdc, 0, 0, uintptr(pw), uintptr(ph), 0, 0, uintptr(pw), uintptr(ph),
		uintptr(unsafe.Pointer(&w.bgra[0])), uintptr(unsafe.Pointer(&bmi)), dibRGBColors, srcCopy)
	w.st.frames++
}
