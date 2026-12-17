package win32

import (
	"image"
	"math"
	"slices"
	"unsafe"

	"github.com/mago-ui/mago/internal/platform"
)

// A window with Options.CustomTitleBar keeps the system's frame on the
// sides and the bottom (with its resize borders and shadow) and loses
// the caption: WM_NCCALCSIZE gives the client area the whole top, and
// WM_NCHITTEST makes its top edge resize the window and the maximize
// button drawn by the application the system's own, so that Windows 11
// shows the snap layouts over it. The pointer over that button comes to
// the application as over the client area.

var (
	procGetSystemMenu  = user32.NewProc("GetSystemMenu")
	procEnableMenuItem = user32.NewProc("EnableMenuItem")
	procTrackPopupMenu = user32.NewProc("TrackPopupMenu")
	procGetCursorPos   = user32.NewProc("GetCursorPos")
)

const (
	wmNCCalcSize      = 0x0083
	wmNCHitTest       = 0x0084
	wmNCMouseMove     = 0x00A0
	wmNCLButtonDown   = 0x00A1
	wmNCLButtonUp     = 0x00A2
	wmNCLButtonDblClk = 0x00A3
	wmNCRButtonDown   = 0x00A4
	wmNCRButtonUp     = 0x00A5
	wmNCMouseLeave    = 0x02A2

	htCaption     = 2
	htMaxButton   = 9
	htLeft        = 10
	htRight       = 11
	htTop         = 12
	htTopLeft     = 13
	htTopRight    = 14
	htBottom      = 15
	htBottomLeft  = 16
	htBottomRight = 17

	wsMaximize   = 0x01000000
	wsCaption    = 0x00C00000
	wsThickFrame = 0x00040000

	smCySizeFrame    = 33
	smCxPaddedBorder = 92

	swMaximize = 3
	swMinimize = 6
	swRestore  = 9

	scSize     = 0xF000
	scMove     = 0xF010
	scMinimize = 0xF020
	scMaximize = 0xF030
	scClose    = 0xF060
	scRestore  = 0xF120

	mfByCommand    = 0
	mfEnabled      = 0
	mfGrayed       = 1
	tpmReturnCmd   = 0x0100
	tpmRightButton = 0x0002
	tmeNonClient   = 0x00000010
)

type ncCalcSizeParams struct {
	rgrc [3]rect
	pos  uintptr
}

var (
	_ platform.TitleBar         = (*Window)(nil)
	_ platform.TitleBarControls = (*Window)(nil)
)

// custom reports whether the window draws its title bar now: not while
// fullscreen, where it has no frame at all.
func (w *Window) custom() bool {
	return w.opts.CustomTitleBar && windowLong(w.hwnd, gwlStyle)&wsCaption != 0
}

// frameThickness is the height of the resize border at the window's DPI.
func (w *Window) frameThickness() int32 {
	dpi := w.dpi()
	if procGetSystemMetricsForDpi.Find() != nil {
		return int32(math.Round(8 * float64(dpi) / defaultDPI))
	}
	f, _, _ := procGetSystemMetricsForDpi.Call(smCySizeFrame, uintptr(dpi))
	p, _, _ := procGetSystemMetricsForDpi.Call(smCxPaddedBorder, uintptr(dpi))
	return int32(f) + int32(p)
}

// ncCalcSize makes the client area take the caption: the top stays where
// the window's top is, or, maximized, where the screen begins (the
// window then reaches past the screen by its frame).
func (w *Window) ncCalcSize(wParam, lParam uintptr) (uintptr, bool) {
	if wParam == 0 || !w.opts.CustomTitleBar {
		return 0, false
	}
	p := *(**ncCalcSizeParams)(unsafe.Pointer(&lParam))
	top := p.rgrc[0].top
	if r, _, _ := procDefWindowProcW.Call(w.hwnd, wmNCCalcSize, wParam, lParam); r != 0 {
		return r, true
	}
	p.rgrc[0].top = top
	if style := windowLong(w.hwnd, gwlStyle); style&wsMaximize != 0 && style&wsCaption != 0 {
		p.rgrc[0].top += w.frameThickness()
	}
	return 0, true
}

// ncHitTest adds the top resize border and the maximize button to what
// the system finds.
func (w *Window) ncHitTest(lParam uintptr) (uintptr, bool) {
	if !w.opts.CustomTitleBar {
		return 0, false
	}
	r, _, _ := procDefWindowProcW.Call(w.hwnd, wmNCHitTest, 0, lParam)
	if r != htClient {
		return r, true
	}
	pt := point{int32(int16(lParam)), int32(int16(lParam >> 16))}
	procScreenToClient.Call(w.hwnd, uintptr(unsafe.Pointer(&pt)))
	style := windowLong(w.hwnd, gwlStyle)
	if style&wsCaption != 0 && style&wsThickFrame != 0 && style&wsMaximize == 0 {
		if t := w.frameThickness(); pt.y < t {
			var rc rect
			procGetClientRect.Call(w.hwnd, uintptr(unsafe.Pointer(&rc)))
			switch {
			case pt.x < 2*t:
				return htTopLeft, true
			case pt.x >= rc.right-2*t:
				return htTopRight, true
			}
			return htTop, true
		}
	}
	w.mu.Lock()
	defer w.mu.Unlock()
	for _, c := range w.controls {
		if c.Control == platform.ControlMaximize && image.Pt(int(pt.x), int(pt.y)).In(c.Rect) {
			return htMaxButton, true
		}
	}
	return htClient, true
}

// ncMouse passes the pointer over the maximize button to the application
// as if over the client area, and keeps the system from pressing its own
// button there.
func (w *Window) ncMouse(msg uint32, wParam, lParam uintptr) (uintptr, bool) {
	if msg == wmNCMouseLeave {
		if w.ncInside {
			w.ncInside = false
			w.pointer(platform.PointerLeave, 0, 0)
		}
		return 0, true
	}
	if wParam != htMaxButton {
		if msg == wmNCMouseMove && w.ncInside { // still out of the client area, off the button
			w.ncInside = false
			w.pointer(platform.PointerLeave, 0, 0)
		}
		return 0, false
	}
	pt := point{int32(int16(lParam)), int32(int16(lParam >> 16))}
	procScreenToClient.Call(w.hwnd, uintptr(unsafe.Pointer(&pt)))
	lp := uintptr(uint16(pt.x)) | uintptr(uint16(pt.y))<<16
	switch msg {
	case wmNCMouseMove:
		kind := platform.PointerMove
		if w.track(true) {
			kind = platform.PointerEnter
		}
		w.pointer(kind, 0, lp)
	case wmNCLButtonDown, wmNCLButtonDblClk:
		w.button(wmLButtonDown, 0, lp)
	case wmNCLButtonUp:
		w.button(wmLButtonUp, 0, lp)
	case wmNCRButtonDown:
		w.button(wmRButtonDown, 0, lp)
	case wmNCRButtonUp:
		w.button(wmRButtonUp, 0, lp)
	}
	return 0, true
}

// track asks for the leave message of the client area, or of the
// non-client area, once the pointer is over it, and reports whether the
// pointer just entered the window. Only one of the two is tracked.
func (w *Window) track(nc bool) bool {
	if nc && w.ncInside || !nc && w.inside {
		return false
	}
	entered := !w.inside && !w.ncInside
	flags := uint32(tmeLeave)
	if nc {
		flags |= tmeNonClient
	}
	tme := trackMouseEvent{flags: flags, hwnd: w.hwnd}
	tme.size = uint32(unsafe.Sizeof(tme))
	procTrackMouseEvent.Call(uintptr(unsafe.Pointer(&tme)))
	w.inside, w.ncInside = !nc, nc
	return entered
}

// onWindowThread runs fn on the window thread unless the window is
// closed.
func (w *Window) onWindowThread(fn func()) {
	w.d.post(func() {
		if !w.isClosed() {
			fn()
		}
	})
}

// sysDrag hands the drag of the held left button to the system, as a
// press on the frame at hit would.
func (w *Window) sysDrag(hit uintptr) {
	w.onWindowThread(func() {
		var pt point
		procGetCursorPos.Call(uintptr(unsafe.Pointer(&pt)))
		procReleaseCapture.Call()
		procPostMessageW.Call(w.hwnd, wmNCLButtonDown, hit, uintptr(uint16(pt.x))|uintptr(uint16(pt.y))<<16)
	})
}

// StartMove implements platform.TitleBar.
func (w *Window) StartMove() { w.sysDrag(htCaption) }

// StartResize implements platform.TitleBar.
func (w *Window) StartResize(e platform.Edges) {
	hit := map[platform.Edges]uintptr{
		platform.EdgeTop: htTop, platform.EdgeBottom: htBottom, platform.EdgeLeft: htLeft, platform.EdgeRight: htRight,
		platform.EdgeTop | platform.EdgeLeft: htTopLeft, platform.EdgeTop | platform.EdgeRight: htTopRight,
		platform.EdgeBottom | platform.EdgeLeft: htBottomLeft, platform.EdgeBottom | platform.EdgeRight: htBottomRight,
	}[e]
	if hit != 0 {
		w.sysDrag(hit)
	}
}

// SetMaximized implements platform.TitleBar.
func (w *Window) SetMaximized(on bool) {
	cmd := uintptr(swRestore)
	if on {
		cmd = swMaximize
	}
	w.onWindowThread(func() { procShowWindow.Call(w.hwnd, cmd) })
}

// Minimize implements platform.TitleBar.
func (w *Window) Minimize() {
	w.onWindowThread(func() { procShowWindow.Call(w.hwnd, swMinimize) })
}

// ShowMenu implements platform.TitleBar: the window's system menu, its
// items enabled as the system's own caption would.
func (w *Window) ShowMenu(x, y int) {
	w.onWindowThread(func() {
		menu, _, _ := procGetSystemMenu.Call(w.hwnd, 0)
		if menu == 0 {
			return
		}
		zoomed := windowLong(w.hwnd, gwlStyle)&wsMaximize != 0
		for id, on := range map[uintptr]bool{scRestore: zoomed, scMove: !zoomed, scSize: !zoomed,
			scMinimize: true, scMaximize: !zoomed, scClose: true} {
			flag := uintptr(mfGrayed)
			if on {
				flag = mfEnabled
			}
			procEnableMenuItem.Call(menu, id, mfByCommand|flag)
		}
		pt := point{int32(x), int32(y)}
		procClientToScreen.Call(w.hwnd, uintptr(unsafe.Pointer(&pt)))
		procReleaseCapture.Call()
		cmd, _, _ := procTrackPopupMenu.Call(menu, tpmReturnCmd|tpmRightButton, uintptr(pt.x), uintptr(pt.y), 0, w.hwnd, 0)
		if cmd != 0 {
			procPostMessageW.Call(w.hwnd, wmSysCommand, cmd, 0)
		}
	})
}

// SetControls implements platform.TitleBarControls.
func (w *Window) SetControls(c []platform.ControlArea) {
	w.mu.Lock()
	w.controls = slices.Clone(c)
	w.mu.Unlock()
}
