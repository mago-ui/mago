package cocoa

import (
	"image"
	"image/draw"
	"unsafe"

	"github.com/ebitengine/purego/objc"

	"github.com/mago-ui/mago/internal/platform"
)

var _ platform.Capturer = (*Window)(nil)

// SetCapture implements platform.Capturer. macOS grants the pointer lock
// only: the system's shortcuts need an event tap, which needs the
// user's permission for accessibility, and the pointer cannot be
// confined.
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
	lock := asked.Pointer == platform.PointerLock && objc.Send[bool](w.win, sel("isKeyWindow"))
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
	if g != w.granted {
		w.granted = g
		w.d.q.Push(platform.CaptureEvent{Window: w, Keys: g.Keys, Pointer: g.Pointer})
	}
}

// releaseCapture gives the pointer back. Main thread.
func (w *Window) releaseCapture() {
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
