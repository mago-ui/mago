package win32

import (
	"image"
	"image/draw"
	"unsafe"

	"golang.org/x/sys/windows"

	"github.com/mago-ui/mago/internal/platform"
)

// Capturing input on Windows: a low-level keyboard hook takes the keys
// the system keeps (the Windows key, Alt+Tab, Alt+Esc, Ctrl+Esc, Alt+F4,
// Alt+Space) while a capturing window is in the foreground; ClipCursor
// keeps the pointer in the window, at one point when it is locked, and
// raw input reports the device's motion. The system drops ClipCursor
// when the window loses the focus, so it is applied again on every
// activation, move and resize.

var (
	procSetWindowsHookExW       = user32.NewProc("SetWindowsHookExW")
	procUnhookWindowsHookEx     = user32.NewProc("UnhookWindowsHookEx")
	procCallNextHookEx          = user32.NewProc("CallNextHookEx")
	procGetForegroundWindow     = user32.NewProc("GetForegroundWindow")
	procClipCursor              = user32.NewProc("ClipCursor")
	procRegisterRawInputDevices = user32.NewProc("RegisterRawInputDevices")
	procGetRawInputData         = user32.NewProc("GetRawInputData")
	procDestroyCursor           = user32.NewProc("DestroyCursor")
)

const (
	whKeyboardLL = 13
	wmMove       = 0x0003
	wmInput      = 0x00FF

	llkhfExtended = 0x01
	llkhfAltDown  = 0x20
	llkhfUp       = 0x80

	vkTab    = 0x09
	vkEscape = 0x1B
	vkSpace  = 0x20
	vkF4     = 0x73
	vkApps   = 0x5D

	ridInput      = 0x10000003
	rimTypeMouse  = 0
	ridevRemove   = 0x00000001
	mouseAbsolute = 0x01 // MOUSE_MOVE_ABSOLUTE
)

// kbdLLHookStruct is KBDLLHOOKSTRUCT.
type kbdLLHookStruct struct {
	vkCode, scanCode, flags uint32
	_                       uint32  // time
	_                       uintptr // dwExtraInfo
}

// rawInputDevice is RAWINPUTDEVICE.
type rawInputDevice struct {
	usagePage, usage uint16
	flags            uint32
	target           uintptr
}

// rawMouseInput is RAWINPUT for a mouse: RAWINPUTHEADER, then RAWMOUSE.
type rawMouseInput struct {
	typ, size        uint32
	device, wParam   uintptr
	flags            uint16
	_                uint16
	buttons          uint32
	rawButtons       uint32
	lastX, lastY     int32
	extraInformation uint32
}

// windowCapture is a window's capture state, on the window thread.
type windowCapture struct {
	want    platform.Capture
	granted platform.CaptureEvent
	clipped bool
	raw     bool
	cursor  uintptr // HCURSOR from SetCursorImage, 0 if none
	winHeld bool    // a Windows key press the hook took is held
}

// The hook is the driver's, installed while a window wants the keys.
var keyboardHook = windows.NewCallback(func(code, wParam, lParam uintptr) uintptr {
	if int32(code) == 0 {
		current.Lock()
		d := current.d
		current.Unlock()
		if d != nil && d.hookKey(lParam) {
			return 1
		}
	}
	r, _, _ := procCallNextHookEx.Call(0, code, wParam, lParam)
	return r
})

// SetCapture implements platform.Capturer.
func (w *Window) SetCapture(c platform.Capture) {
	w.d.post(func() {
		w.cap.want = c
		w.applyCapture()
	})
}

// SetCursorImage implements platform.Capturer.
func (w *Window) SetCursorImage(img image.Image, hot image.Point) {
	w.d.post(func() {
		if w.cap.cursor != 0 {
			procDestroyCursor.Call(w.cap.cursor)
			w.cap.cursor = 0
		}
		if img != nil {
			w.mu.Lock()
			s := w.scale
			w.mu.Unlock()
			w.cap.cursor = iconFromImage(scaleImage(img, s), false, image.Pt(int(float32(hot.X)*s), int(float32(hot.Y)*s)))
		}
		if w.inside {
			w.setCursorNow()
		}
	})
}

// setCursorNow shows the window's cursor: none while the pointer is
// locked, the image, or the shape.
func (w *Window) setCursorNow() {
	switch {
	case w.cap.granted.Pointer == platform.PointerLock:
		procSetCursor.Call(0)
	case w.cap.cursor != 0:
		procSetCursor.Call(w.cap.cursor)
	default:
		w.mu.Lock()
		c := w.cursor
		w.mu.Unlock()
		procSetCursor.Call(cursorHandle(c))
	}
}

// applyCapture makes the system's state match what the window wants,
// for as long as it is in the foreground.
func (w *Window) applyCapture() {
	d, k := w.d, &w.cap
	fg, _, _ := procGetForegroundWindow.Call()
	active := fg == w.hwnd && !w.isClosed()

	d.updateHook()
	keys := active && k.want.Keys && d.hook != 0

	ptr := platform.PointerFree
	if active && k.want.Pointer != platform.PointerFree {
		if r, ok := w.clipRect(); ok {
			if r, _, _ := procClipCursor.Call(uintptr(unsafe.Pointer(&r))); r != 0 {
				ptr, k.clipped = k.want.Pointer, true
			}
		}
	}
	if ptr == platform.PointerFree && k.clipped {
		procClipCursor.Call(0)
		k.clipped = false
	}
	w.setRawInput(ptr == platform.PointerLock)

	e := platform.CaptureEvent{Window: w, Keys: keys, Pointer: ptr}
	if e.Keys != k.granted.Keys || e.Pointer != k.granted.Pointer {
		k.granted = e
		d.q.Push(e)
		if w.inside {
			w.setCursorNow()
		}
	}
}

func (w *Window) isClosed() bool {
	w.mu.Lock()
	defer w.mu.Unlock()
	return w.closed
}

// clipRect is where ClipCursor keeps the pointer, in screen pixels: the
// area or the client area, or its center when locked.
func (w *Window) clipRect() (rect, bool) {
	var cr rect
	if r, _, _ := procGetClientRect.Call(w.hwnd, uintptr(unsafe.Pointer(&cr))); r == 0 {
		return rect{}, false
	}
	a := image.Rect(int(cr.left), int(cr.top), int(cr.right), int(cr.bottom))
	if w.cap.want.Pointer == platform.PointerConfine && !w.cap.want.Area.Empty() {
		a = w.cap.want.Area.Intersect(a)
	}
	if w.cap.want.Pointer == platform.PointerLock {
		c := image.Pt((a.Min.X+a.Max.X)/2, (a.Min.Y+a.Max.Y)/2)
		a = image.Rectangle{Min: c, Max: c.Add(image.Pt(1, 1))}
	}
	if a.Empty() {
		return rect{}, false
	}
	tl, br := point{int32(a.Min.X), int32(a.Min.Y)}, point{int32(a.Max.X), int32(a.Max.Y)}
	procClientToScreen.Call(w.hwnd, uintptr(unsafe.Pointer(&tl)))
	procClientToScreen.Call(w.hwnd, uintptr(unsafe.Pointer(&br)))
	return rect{tl.x, tl.y, br.x, br.y}, true
}

// setRawInput registers the mouse for WM_INPUT, or removes it.
func (w *Window) setRawInput(on bool) {
	if on == w.cap.raw {
		return
	}
	dev := rawInputDevice{usagePage: 1, usage: 2, target: w.hwnd} // generic desktop, mouse
	if !on {
		dev.flags, dev.target = ridevRemove, 0
	}
	if r, _, _ := procRegisterRawInputDevices.Call(uintptr(unsafe.Pointer(&dev)), 1, unsafe.Sizeof(dev)); r != 0 {
		w.cap.raw = on
	}
}

// rawInput reads a WM_INPUT message: relative mouse motion.
func (w *Window) rawInput(lParam uintptr) {
	var in rawMouseInput
	size := uint32(unsafe.Sizeof(in))
	r, _, _ := procGetRawInputData.Call(lParam, ridInput, uintptr(unsafe.Pointer(&in)), uintptr(unsafe.Pointer(&size)),
		unsafe.Offsetof(in.flags))
	if int32(r) <= 0 || in.typ != rimTypeMouse || in.flags&mouseAbsolute != 0 {
		return
	}
	if in.lastX == 0 && in.lastY == 0 {
		return
	}
	dx, dy := float32(in.lastX), float32(in.lastY)
	w.d.q.Push(platform.RelativeMotionEvent{Window: w, DX: dx, DY: dy, RawDX: dx, RawDY: dy, Time: w.now()})
}

// releaseCapture undoes the window's capture as it closes.
func (w *Window) releaseCapture() {
	w.cap.want = platform.Capture{}
	if w.cap.clipped {
		procClipCursor.Call(0)
		w.cap.clipped = false
	}
	w.setRawInput(false)
	if w.cap.cursor != 0 {
		procDestroyCursor.Call(w.cap.cursor)
		w.cap.cursor = 0
	}
	w.d.updateHook()
}

// updateHook installs the keyboard hook while a window wants the keys.
func (d *Driver) updateHook() {
	d.mu.Lock()
	need := false
	for _, w := range d.windows {
		need = need || w.cap.want.Keys
	}
	d.mu.Unlock()
	switch {
	case need && d.hook == 0:
		d.hook, _, _ = procSetWindowsHookExW.Call(whKeyboardLL, keyboardHook, 0, 0)
	case !need && d.hook != 0:
		procUnhookWindowsHookEx.Call(d.hook)
		d.hook = 0
	}
}

// hookKey runs in the keyboard hook on the window thread. It takes the
// keys the system would keep when the foreground window captures them,
// sends them to it and reports true.
func (d *Driver) hookKey(lParam uintptr) bool {
	s := *(**kbdLLHookStruct)(unsafe.Pointer(&lParam))
	fg, _, _ := procGetForegroundWindow.Call()
	d.mu.Lock()
	w := d.windows[fg]
	d.mu.Unlock()
	if w == nil || !w.cap.granted.Keys {
		return false
	}
	pressed := s.flags&llkhfUp == 0
	alt := s.flags&llkhfAltDown != 0
	ctrl := keyMods()&platform.ModCtrl != 0
	switch vk := s.vkCode; {
	case vk == vkLWin || vk == vkRWin:
		w.cap.winHeld = pressed
	case alt && (vk == vkTab || vk == vkEscape || vk == vkF4 || vk == vkSpace),
		ctrl && vk == vkEscape,
		w.cap.winHeld: // Windows+anything: the shell's shortcuts
	default:
		return false
	}
	code := uint16(s.scanCode & 0xff)
	if s.flags&llkhfExtended != 0 {
		code |= 0x100
	}
	k := scanKeys[code]
	if k == platform.KeyNone {
		return false
	}
	w.sendKey(k, uintptr(s.vkCode), pressed, false)
	return true
}

// iconFromImage makes an HICON, or an HCURSOR with its hot spot.
func iconFromImage(img image.Image, icon bool, hot image.Point) uintptr {
	b := img.Bounds()
	if b.Empty() {
		return 0
	}
	rgba := image.NewNRGBA(image.Rect(0, 0, b.Dx(), b.Dy()))
	draw.Draw(rgba, rgba.Bounds(), img, b.Min, draw.Src)
	bgra := make([]byte, len(rgba.Pix)) // a 32-bit bitmap: B, G, R, A, straight alpha
	for i := 0; i < len(bgra); i += 4 {
		bgra[i], bgra[i+1], bgra[i+2], bgra[i+3] = rgba.Pix[i+2], rgba.Pix[i+1], rgba.Pix[i], rgba.Pix[i+3]
	}
	wd, ht := uintptr(b.Dx()), uintptr(b.Dy())
	color, _, _ := procCreateBitmap.Call(wd, ht, 1, 32, uintptr(unsafe.Pointer(&bgra[0])))
	maskBits := make([]byte, ((b.Dx()+15)/16*2)*b.Dy()) // all 0: the alpha decides
	mask, _, _ := procCreateBitmap.Call(wd, ht, 1, 1, uintptr(unsafe.Pointer(&maskBits[0])))
	defer procDeleteObject.Call(color)
	defer procDeleteObject.Call(mask)
	if color == 0 || mask == 0 {
		return 0
	}
	ii := iconInfo{hbmMask: mask, hbmColor: color, xHotspot: uint32(max(hot.X, 0)), yHotspot: uint32(max(hot.Y, 0))}
	if icon {
		ii.fIcon = 1
	}
	h, _, _ := procCreateIconIndirect.Call(uintptr(unsafe.Pointer(&ii)))
	return h
}

// scaleImage scales img by s, nearest pixel: cursors are small and keep
// their hard edges.
func scaleImage(img image.Image, s float32) image.Image {
	if s <= 1.01 && s >= 0.99 {
		return img
	}
	b := img.Bounds()
	w, h := max(1, int(float32(b.Dx())*s+0.5)), max(1, int(float32(b.Dy())*s+0.5))
	out := image.NewNRGBA(image.Rect(0, 0, w, h))
	for y := range h {
		for x := range w {
			out.Set(x, y, img.At(b.Min.X+int(float32(x)/s), b.Min.Y+int(float32(y)/s)))
		}
	}
	return out
}
