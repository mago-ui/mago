package cocoa

import (
	"image"
	"image/draw"
	"sync"
	"unsafe"

	"github.com/ebitengine/purego"
	"github.com/ebitengine/purego/objc"

	"github.com/mago-ui/mago/internal/platform"
)

var _ platform.Capturer = (*Window)(nil)

// SetCapture implements platform.Capturer. The system's shortcuts come
// through an event tap, which needs the user's permission for
// accessibility: the first time the keys are asked without it the
// system asks the user, and CaptureEvent.NeedsPermission reports it.
// The pointer can be locked but not confined.
func (w *Window) SetCapture(c platform.Capture) {
	w.mu.Lock()
	w.asked = c
	w.mu.Unlock()
	w.d.post(w.applyCapture)
}

// applyCapture locks the pointer while the window has the keyboard
// focus and the application asks, and reports what holds. Main thread.
func (w *Window) applyCapture() {
	if w.win == 0 {
		return
	}
	w.mu.Lock()
	asked := w.asked
	w.mu.Unlock()
	key := objc.Send[bool](w.win, sel("isKeyWindow"))
	lock := asked.Pointer == platform.PointerLock && key
	if lock != w.locked {
		connected := int32(1)
		if lock {
			connected = 0 // the cursor stays; the mouse moves only report deltas
		}
		cgAssociateMouseAndMouseCursorPosn(connected)
		w.locked = lock
		w.applyCursor()
	}
	var g platform.Capture
	if w.locked {
		g.Pointer = platform.PointerLock
	}
	denied := false
	if asked.Keys && key {
		g.Keys, denied = w.d.tapKeys(w)
	} else if w.d.tapWin == w {
		w.d.tapKeys(nil)
	}
	if g != w.granted || denied != w.denied {
		w.granted, w.denied = g, denied
		w.d.q.Push(platform.CaptureEvent{Window: w, Keys: g.Keys, Pointer: g.Pointer, NeedsPermission: denied})
	}
}

// The event tap: keys of the session go to tapped before the system's
// shortcuts see them.

var (
	tapOnce   sync.Once
	tapErr    error
	tapFn     uintptr // the C callback
	tapAsked  bool    // the system asked the user for the permission once
	tapLoaded struct {
		create      func(tap, place, options uint32, mask uint64, cb, info uintptr) uintptr
		enable      func(port uintptr, on bool)
		source      func(alloc, port uintptr, order int) uintptr
		mainLoop    func() uintptr
		addSource   func(loop, source, mode uintptr)
		trusted     func(options uintptr) bool
		commonModes uintptr
	}
)

const (
	cgSessionEventTap        = 1
	cgHeadInsertEventTap     = 0
	cgEventKeyDown           = 10
	cgEventKeyUp             = 11
	cgEventFlagsChanged      = 12
	cgEventTapDisabledByTime = 0xFFFFFFFE
	cgEventTapDisabledByUser = 0xFFFFFFFF
)

func loadTap() error {
	tapOnce.Do(func() {
		const fw = "/System/Library/Frameworks/"
		cg, err := purego.Dlopen(fw+"CoreGraphics.framework/CoreGraphics", purego.RTLD_GLOBAL|purego.RTLD_NOW)
		if err != nil {
			tapErr = err
			return
		}
		cf, err := purego.Dlopen(fw+"CoreFoundation.framework/CoreFoundation", purego.RTLD_GLOBAL|purego.RTLD_NOW)
		if err != nil {
			tapErr = err
			return
		}
		as, err := purego.Dlopen(fw+"ApplicationServices.framework/ApplicationServices", purego.RTLD_GLOBAL|purego.RTLD_NOW)
		if err != nil {
			tapErr = err
			return
		}
		l := &tapLoaded
		purego.RegisterLibFunc(&l.create, cg, "CGEventTapCreate")
		purego.RegisterLibFunc(&l.enable, cg, "CGEventTapEnable")
		purego.RegisterLibFunc(&l.source, cf, "CFMachPortCreateRunLoopSource")
		purego.RegisterLibFunc(&l.mainLoop, cf, "CFRunLoopGetMain")
		purego.RegisterLibFunc(&l.addSource, cf, "CFRunLoopAddSource")
		purego.RegisterLibFunc(&l.trusted, as, "AXIsProcessTrustedWithOptions")
		p, err := purego.Dlsym(cf, "kCFRunLoopCommonModes")
		if err != nil {
			tapErr = err
			return
		}
		l.commonModes = **(**uintptr)(unsafe.Pointer(&p)) // the symbol holds the string
		tapFn = purego.NewCallback(tapEvent)
	})
	return tapErr
}

// tapKeys sends the session's keys to w, or to no window with nil, and
// reports whether it does and whether the user's permission is missing.
// Main thread.
func (d *Driver) tapKeys(w *Window) (ok, denied bool) {
	if w == nil {
		if d.tap != 0 {
			tapLoaded.enable(d.tap, false)
		}
		d.tapWin = nil
		return false, false
	}
	if loadTap() != nil {
		return false, false
	}
	if d.tap == 0 {
		var opts uintptr
		if !tapAsked { // the system's dialog, once: it points to System Settings
			tapAsked = true
			opts = uintptr(class("NSDictionary").Send(sel("dictionaryWithObject:forKey:"),
				class("NSNumber").Send(sel("numberWithBool:"), true), nsString("AXTrustedCheckOptionPrompt")))
		}
		if !tapLoaded.trusted(opts) {
			return false, true
		}
		const mask = 1<<cgEventKeyDown | 1<<cgEventKeyUp | 1<<cgEventFlagsChanged
		d.tap = tapLoaded.create(cgSessionEventTap, cgHeadInsertEventTap, 0, mask, tapFn, 0)
		if d.tap == 0 {
			return false, true
		}
		src := tapLoaded.source(0, d.tap, 0)
		tapLoaded.addSource(tapLoaded.mainLoop(), src, tapLoaded.commonModes)
		cfRelease(src)
	}
	tapLoaded.enable(d.tap, true)
	d.tapWin = w
	return true, false
}

// tapEvent is the tap's callback, on the main thread: while a window
// takes the keys and the application is active, a key goes to it as
// AppKit would send it, and the system does not see it.
func tapEvent(_ uintptr, typ uint32, ev, _ uintptr) uintptr {
	d := current()
	if d == nil {
		return ev
	}
	if typ == cgEventTapDisabledByTime || typ == cgEventTapDisabledByUser {
		if d.tap != 0 && d.tapWin != nil {
			tapLoaded.enable(d.tap, true)
		}
		return ev
	}
	w := d.tapWin
	if w == nil || w.win == 0 || !objc.Send[bool](d.app, sel("isActive")) || !objc.Send[bool](w.win, sel("isKeyWindow")) {
		return ev
	}
	ns := class("NSEvent").Send(sel("eventWithCGEvent:"), objc.ID(ev))
	if ns == 0 {
		return ev
	}
	switch typ {
	case cgEventKeyDown:
		w.keyDown(ns)
	case cgEventKeyUp:
		w.keyUp(ns)
	case cgEventFlagsChanged:
		w.flagsChanged(ns)
	default:
		return ev
	}
	return 0
}

// releaseCapture gives the pointer and the keys back. Main thread.
func (w *Window) releaseCapture() {
	if w.d.tapWin == w {
		w.d.tapKeys(nil)
	}
	if w.locked {
		cgAssociateMouseAndMouseCursorPosn(1)
		w.locked = false
	}
}

// relative reports the motion of the locked pointer.
func (w *Window) relative(ev objc.ID) {
	w.mu.Lock()
	s := w.scale
	w.mu.Unlock()
	dx, dy := float32(objc.Send[float64](ev, sel("deltaX"))), float32(objc.Send[float64](ev, sel("deltaY")))
	w.d.q.Push(platform.RelativeMotionEvent{Window: w, DX: dx * s, DY: dy * s, RawDX: dx, RawDY: dy, Time: w.now()})
}

// SetCursorImage implements platform.Capturer.
func (w *Window) SetCursorImage(img image.Image, hot image.Point) {
	var rgba *image.RGBA
	if img != nil {
		b := img.Bounds()
		rgba = image.NewRGBA(image.Rect(0, 0, b.Dx(), b.Dy()))
		draw.Draw(rgba, rgba.Bounds(), img, b.Min, draw.Src)
	}
	w.d.post(func() {
		release(w.cursorImage)
		w.cursorImage = 0
		if rgba != nil {
			if im := nsImage(rgba); im != 0 {
				w.cursorImage = class("NSCursor").Send(sel("alloc")).Send(sel("initWithImage:hotSpot:"),
					im, CGPoint{float64(hot.X), float64(hot.Y)})
			}
		}
		w.applyCursor()
	})
}

// nsImage makes an autoreleased NSImage of img, one point per pixel.
// Main thread.
func nsImage(img *image.RGBA) objc.ID {
	b := img.Bounds()
	if b.Empty() {
		return 0
	}
	data := cfDataCreate(0, unsafe.Pointer(&img.Pix[0]), len(img.Pix))
	if data == 0 {
		return 0
	}
	provider := cgDataProviderCreateWithCFData(data)
	cfRelease(data)
	const premultipliedLast = 1 // kCGImageAlphaPremultipliedLast, bytes R, G, B, A
	cg := cgImageCreate(b.Dx(), b.Dy(), 8, 32, img.Stride, srgb, premultipliedLast, provider, 0, false, 0)
	cgDataProviderRelease(provider)
	if cg == 0 {
		return 0
	}
	defer cgImageRelease(cg)
	return class("NSImage").Send(sel("alloc")).Send(sel("initWithCGImage:size:"), objc.ID(cg),
		CGSize{float64(b.Dx()), float64(b.Dy())}).Send(sel("autorelease"))
}

// setAppIcon shows img as the application's icon in the Dock. Main
// thread.
func setAppIcon(img image.Image) {
	b := img.Bounds()
	rgba := image.NewRGBA(image.Rect(0, 0, b.Dx(), b.Dy()))
	draw.Draw(rgba, rgba.Bounds(), img, b.Min, draw.Src)
	if im := nsImage(rgba); im != 0 {
		class("NSApplication").Send(sel("sharedApplication")).Send(sel("setApplicationIconImage:"), im)
	}
}
