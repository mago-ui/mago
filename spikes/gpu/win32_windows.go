package main

// Win32 window for the GPU spike: user32 through golang.org/x/sys/windows,
// Per-Monitor-V2 DPI, non-blocking message pump. wgpu gets HINSTANCE + HWND
// (D3D12 or Vulkan, whichever wgpu picks).

import (
	"fmt"
	"math"
	"unsafe"

	"golang.org/x/sys/windows"
)

var (
	user32                            = windows.NewLazySystemDLL("user32.dll")
	procRegisterClassExW              = user32.NewProc("RegisterClassExW")
	procCreateWindowExW               = user32.NewProc("CreateWindowExW")
	procDefWindowProcW                = user32.NewProc("DefWindowProcW")
	procShowWindow                    = user32.NewProc("ShowWindow")
	procPeekMessageW                  = user32.NewProc("PeekMessageW")
	procTranslateMessage              = user32.NewProc("TranslateMessage")
	procDispatchMessageW              = user32.NewProc("DispatchMessageW")
	procLoadCursorW                   = user32.NewProc("LoadCursorW")
	procGetClientRect                 = user32.NewProc("GetClientRect")
	procSetWindowPos                  = user32.NewProc("SetWindowPos")
	procSetProcessDpiAwarenessContext = user32.NewProc("SetProcessDpiAwarenessContext")
	procGetDpiForWindow               = user32.NewProc("GetDpiForWindow")
	procAdjustWindowRectExForDpi      = user32.NewProc("AdjustWindowRectExForDpi")
)

const (
	wmQuit             = 0x0012
	wmSize             = 0x0005
	wmClose            = 0x0010
	wmEraseBkgnd       = 0x0014
	wmDpiChanged       = 0x02E0
	wsOverlappedWindow = 0x00CF0000
	cwUseDefault       = 0x80000000
	swShow             = 5
	swpNoMove          = 0x0002
	swpNoZOrder        = 0x0004
	swpNoActivate      = 0x0010
	idcArrow           = 32512
	pmRemove           = 0x0001
)

var dpiAwarenessPerMonitorV2 = ^uintptr(3) // (DPI_AWARENESS_CONTEXT)-4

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

type winPoint struct{ x, y int32 }

type winMsg struct {
	hwnd    uintptr
	message uint32
	wParam  uintptr
	lParam  uintptr
	time    uint32
	pt      winPoint
	private uint32
}

type winRect struct{ left, top, right, bottom int32 }

type win32Window struct {
	hwnd, instance  uintptr
	w, h            int
	dpi             uint32
	closed, resized bool
	src             surfaceSourceHWND
}

func openWindow(title string, w, h int) (window, error) {
	if procSetProcessDpiAwarenessContext.Find() == nil {
		procSetProcessDpiAwarenessContext.Call(dpiAwarenessPerMonitorV2)
	}
	win := &win32Window{dpi: 96}
	var instance windows.Handle
	if err := windows.GetModuleHandleEx(0, nil, &instance); err != nil {
		return nil, fmt.Errorf("GetModuleHandleEx: %w", err)
	}
	win.instance = uintptr(instance)
	className, _ := windows.UTF16PtrFromString("MagoGPUSpike")
	titleW, _ := windows.UTF16PtrFromString(title)
	cursor, _, _ := procLoadCursorW.Call(0, idcArrow)
	wc := wndClassEx{wndProc: windows.NewCallback(win.wndProc), instance: instance, cursor: cursor, className: className}
	wc.size = uint32(unsafe.Sizeof(wc))
	if r, _, err := procRegisterClassExW.Call(uintptr(unsafe.Pointer(&wc))); r == 0 {
		return nil, fmt.Errorf("RegisterClassExW: %w", err)
	}
	hwnd, _, err := procCreateWindowExW.Call(0, uintptr(unsafe.Pointer(className)), uintptr(unsafe.Pointer(titleW)),
		wsOverlappedWindow, cwUseDefault, cwUseDefault, cwUseDefault, cwUseDefault, 0, 0, win.instance, 0)
	if hwnd == 0 {
		return nil, fmt.Errorf("CreateWindowExW: %w", err)
	}
	win.hwnd = hwnd
	if procGetDpiForWindow.Find() == nil {
		r, _, _ := procGetDpiForWindow.Call(hwnd)
		win.dpi = uint32(r)
	}
	scale := float64(win.dpi) / 96
	rc := winRect{0, 0, int32(math.Round(float64(w) * scale)), int32(math.Round(float64(h) * scale))}
	if procAdjustWindowRectExForDpi.Find() == nil {
		procAdjustWindowRectExForDpi.Call(uintptr(unsafe.Pointer(&rc)), wsOverlappedWindow, 0, 0, uintptr(win.dpi))
	}
	procSetWindowPos.Call(hwnd, 0, 0, 0, uintptr(rc.right-rc.left), uintptr(rc.bottom-rc.top), swpNoMove|swpNoZOrder|swpNoActivate)
	procShowWindow.Call(hwnd, swShow)
	win.readClientSize()
	win.resized = false
	return win, nil
}

func (win *win32Window) readClientSize() {
	var rc winRect
	procGetClientRect.Call(win.hwnd, uintptr(unsafe.Pointer(&rc)))
	w, h := int(rc.right-rc.left), int(rc.bottom-rc.top)
	if w != win.w || h != win.h {
		win.w, win.h, win.resized = w, h, true
	}
}

func (win *win32Window) wndProc(hwnd, msg, wParam, lParam uintptr) uintptr {
	switch msg {
	case wmSize:
		win.readClientSize()
		return 0
	case wmDpiChanged:
		win.dpi = uint32(wParam & 0xFFFF)
		r := *(**winRect)(unsafe.Pointer(&lParam)) // system-owned suggested RECT
		procSetWindowPos.Call(hwnd, 0, uintptr(r.left), uintptr(r.top), uintptr(r.right-r.left), uintptr(r.bottom-r.top),
			swpNoZOrder|swpNoActivate)
		return 0
	case wmEraseBkgnd:
		return 1
	case wmClose:
		win.closed = true // main exits; the process tears the window down
		return 0
	}
	r, _, _ := procDefWindowProcW.Call(hwnd, msg, wParam, lParam)
	return r
}

func (win *win32Window) poll() error {
	var m winMsg
	for {
		r, _, _ := procPeekMessageW.Call(uintptr(unsafe.Pointer(&m)), 0, 0, 0, pmRemove)
		if r == 0 {
			return nil
		}
		if m.message == wmQuit {
			win.closed = true
		}
		procTranslateMessage.Call(uintptr(unsafe.Pointer(&m)))
		procDispatchMessageW.Call(uintptr(unsafe.Pointer(&m)))
	}
}

func (win *win32Window) pixelSize() (int, int) { return win.w, win.h }
func (win *win32Window) shouldClose() bool     { return win.closed }

func (win *win32Window) takeResize() bool {
	r := win.resized
	win.resized = false
	return r
}

func (win *win32Window) describe() string {
	return fmt.Sprintf("Win32, dpi %d (scale %.3g)", win.dpi, float64(win.dpi)/96)
}

func (win *win32Window) surfaceSource() uintptr {
	win.src = surfaceSourceHWND{chain: chainedStruct{sType: sTypeSurfaceSourceWindowsHWND}, hinstance: win.instance, hwnd: win.hwnd}
	return uintptr(unsafe.Pointer(&win.src))
}
