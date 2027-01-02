package x11

import (
	"image"
	"image/draw"
	"time"

	"github.com/jezek/xgb/render"
	"github.com/jezek/xgb/xproto"

	"github.com/mago-ui/mago/internal/platform"
)

// Capturing input on X11: an active keyboard grab sends every key, the
// window manager's shortcuts too, to the window while it has the focus;
// a pointer grab confined to the window keeps the pointer in it, and a
// locked pointer is hidden and warped back to the window's center after
// each motion, which is reported as relative. A grab fails while another
// client holds one (the window manager during a click, a menu), so a
// refused grab is tried again for a few seconds.

var _ platform.Capturer = (*Window)(nil)

// windowCapture is a window's capture state. Loop goroutine.
type windowCapture struct {
	want     platform.Capture
	granted  platform.CaptureEvent
	keys     bool                    // the keyboard is grabbed
	pointer  bool                    // the pointer is grabbed
	as       platform.PointerCapture // how it is held
	area     xproto.Window           // an input-only child the pointer is confined to; 0 if none
	areaRect image.Rectangle
	center   image.Point   // where the locked pointer is held
	cursor   xproto.Cursor // from SetCursorImage; 0 if none
	retries  int           // refused grabs tried again
	retry    bool          // a try is waiting
}

// captureRetries and captureRetry are how often and how long apart a
// refused grab is tried again: five seconds in all.
const (
	captureRetries = 25
	captureRetry   = 200 * time.Millisecond
)

// SetCapture implements platform.Capturer.
func (w *Window) SetCapture(c platform.Capture) {
	w.d.post(func() {
		w.cap.want = c
		w.cap.retries = 0
		w.applyCapture()
	})
}

// applyCapture makes the grabs match what the window wants, for as
// long as it has the focus, and reports what holds. Loop goroutine.
func (w *Window) applyCapture() {
	d, k := w.d, &w.cap
	w.mu.Lock()
	closed := w.closed
	w.mu.Unlock()
	active := d.focus == w && !closed
	refused := false

	if active && k.want.Keys && !k.keys {
		r, err := xproto.GrabKeyboard(d.c, false, w.id, xproto.TimeCurrentTime,
			xproto.GrabModeAsync, xproto.GrabModeAsync).Reply()
		k.keys = err == nil && r.Status == xproto.GrabStatusSuccess
		refused = !k.keys
	} else if (!active || !k.want.Keys) && k.keys {
		xproto.UngrabKeyboard(d.c, xproto.TimeCurrentTime)
		k.keys = false
	}

	wantPtr := active && k.want.Pointer != platform.PointerFree
	if k.pointer && (!wantPtr || k.areaRect != w.confineArea() || k.as != k.want.Pointer) {
		w.ungrabPointer() // let go, to grab again with the new area
	}
	if wantPtr && !k.pointer {
		confine, r := w.id, w.confineArea()
		w.mu.Lock()
		all := image.Rect(0, 0, w.w, w.h)
		w.mu.Unlock()
		if k.want.Pointer == platform.PointerConfine && r != all {
			confine = w.areaWindow(r)
		}
		k.areaRect, k.as = r, k.want.Pointer
		cur := xproto.Cursor(xproto.CursorNone)
		if k.want.Pointer == platform.PointerLock {
			cur = d.cursor(platform.CursorNone)
		}
		const mask = xproto.EventMaskButtonPress | xproto.EventMaskButtonRelease | xproto.EventMaskPointerMotion |
			xproto.EventMaskEnterWindow | xproto.EventMaskLeaveWindow
		g, err := xproto.GrabPointer(d.c, true, w.id, mask, xproto.GrabModeAsync, xproto.GrabModeAsync,
			confine, cur, xproto.TimeCurrentTime).Reply()
		k.pointer = err == nil && g.Status == xproto.GrabStatusSuccess
		refused = refused || !k.pointer
		if k.pointer && k.want.Pointer == platform.PointerLock {
			w.mu.Lock()
			k.center = image.Pt(w.w/2, w.h/2)
			w.mu.Unlock()
			xproto.WarpPointer(d.c, xproto.WindowNone, w.id, 0, 0, 0, 0, int16(k.center.X), int16(k.center.Y))
		}
	}

	e := platform.CaptureEvent{Window: w, Keys: k.keys}
	if k.pointer {
		e.Pointer = k.as
	}
	if e != k.granted {
		k.granted = e
		d.q.Push(e)
		w.showCursor()
	}
	if refused && !k.retry && k.retries < captureRetries {
		k.retry = true
		k.retries++
		time.AfterFunc(captureRetry, func() {
			d.post(func() {
				k.retry = false
				w.applyCapture()
			})
		})
	}
}

// confineArea is where a confined pointer is kept, in the window's
// pixels: the asked area, or the whole window.
func (w *Window) confineArea() image.Rectangle {
	w.mu.Lock()
	all := image.Rect(0, 0, w.w, w.h)
	w.mu.Unlock()
	if a := w.cap.want.Area.Intersect(all); !a.Empty() {
		return a
	}
	return all
}

// areaWindow returns an input-only child over r, for the pointer grab
// to confine the pointer to: events in it go on to the window, as it
// selects none.
func (w *Window) areaWindow(r image.Rectangle) xproto.Window {
	d, k := w.d, &w.cap
	if k.area == 0 {
		id, err := xproto.NewWindowId(d.c)
		if err != nil {
			return w.id
		}
		xproto.CreateWindow(d.c, 0, id, w.id, int16(r.Min.X), int16(r.Min.Y), uint16(r.Dx()), uint16(r.Dy()), 0,
			xproto.WindowClassInputOnly, 0, 0, nil)
		xproto.MapWindow(d.c, id)
		k.area = id
		return id
	}
	xproto.ConfigureWindow(d.c, k.area, xproto.ConfigWindowX|xproto.ConfigWindowY|xproto.ConfigWindowWidth|
		xproto.ConfigWindowHeight, []uint32{uint32(r.Min.X), uint32(r.Min.Y), uint32(r.Dx()), uint32(r.Dy())})
	return k.area
}

func (w *Window) ungrabPointer() {
	xproto.UngrabPointer(w.d.c, xproto.TimeCurrentTime)
	w.cap.pointer = false
}

// lockedMotion reports the motion of the locked pointer and warps it
// back, and reports whether it took the motion. Loop goroutine.
func (w *Window) lockedMotion(x, y int16) bool {
	k := &w.cap
	if !k.pointer || k.as != platform.PointerLock {
		return false
	}
	dx, dy := float32(int(x)-k.center.X), float32(int(y)-k.center.Y)
	if dx != 0 || dy != 0 { // not the motion of the warp itself
		w.d.q.Push(platform.RelativeMotionEvent{Window: w, DX: dx, DY: dy, RawDX: dx, RawDY: dy, Time: w.d.now()})
		xproto.WarpPointer(w.d.c, xproto.WindowNone, w.id, 0, 0, 0, 0, int16(k.center.X), int16(k.center.Y))
	}
	return true
}

// releaseCapture lets everything go as the window closes. Loop
// goroutine.
func (w *Window) releaseCapture() {
	k := &w.cap
	k.want = platform.Capture{}
	if k.keys {
		xproto.UngrabKeyboard(w.d.c, xproto.TimeCurrentTime)
		k.keys = false
	}
	if k.pointer {
		w.ungrabPointer()
	}
	if k.area != 0 {
		xproto.DestroyWindow(w.d.c, k.area)
		k.area = 0
	}
	if k.cursor != 0 {
		xproto.FreeCursor(w.d.c, k.cursor)
		k.cursor = 0
	}
}

// SetCursorImage implements platform.Capturer: an ARGB cursor of the
// render extension.
func (w *Window) SetCursorImage(img image.Image, hot image.Point) {
	var rgba *image.RGBA
	if img != nil {
		rgba = image.NewRGBA(image.Rect(0, 0, img.Bounds().Dx(), img.Bounds().Dy()))
		draw.Draw(rgba, rgba.Bounds(), img, img.Bounds().Min, draw.Src)
	}
	w.d.post(func() {
		k := &w.cap
		if k.cursor != 0 {
			xproto.FreeCursor(w.d.c, k.cursor)
			k.cursor = 0
		}
		if rgba != nil {
			w.mu.Lock()
			s := w.scale
			w.mu.Unlock()
			k.cursor = w.d.imageCursor(scaleRGBA(rgba, s), image.Pt(int(float32(hot.X)*s), int(float32(hot.Y)*s)))
		}
		w.showCursor()
	})
}

// showCursor sets the window's cursor: the image, or the shape.
func (w *Window) showCursor() {
	w.mu.Lock()
	closed, shape := w.closed, w.shape
	w.mu.Unlock()
	if closed {
		return
	}
	cur := w.cap.cursor
	if cur == 0 {
		cur = w.d.cursor(shape)
	}
	xproto.ChangeWindowAttributes(w.d.c, w.id, xproto.CwCursor, []uint32{uint32(cur)})
}

// imageCursor makes a cursor of img, or returns 0 without the render
// extension or a 32-bit picture format. Loop goroutine.
func (d *Driver) imageCursor(img *image.RGBA, hot image.Point) xproto.Cursor {
	b := img.Bounds()
	if b.Empty() || b.Dx() > 1024 || b.Dy() > 1024 || b.Dx()*b.Dy()*4+64 > d.maxReq {
		return 0
	}
	if d.argb == 0 {
		if render.Init(d.c) != nil {
			return 0
		}
		fs, err := render.QueryPictFormats(d.c).Reply()
		if err != nil {
			return 0
		}
		for _, f := range fs.Formats {
			c := f.Direct
			if f.Type == render.PictTypeDirect && f.Depth == 32 && c.AlphaMask == 0xff && c.AlphaShift == 24 &&
				c.RedShift == 16 && c.GreenShift == 8 && c.BlueShift == 0 {
				d.argb = f.Id
				break
			}
		}
		if d.argb == 0 {
			return 0
		}
	}
	c := d.c
	pix, err1 := xproto.NewPixmapId(c)
	gc, err2 := xproto.NewGcontextId(c)
	pic, err3 := render.NewPictureId(c)
	cur, err4 := xproto.NewCursorId(c)
	if err1 != nil || err2 != nil || err3 != nil || err4 != nil {
		return 0
	}
	// ARGB32 in the server's byte order, little-endian here: B, G, R, A,
	// premultiplied as image.RGBA is.
	data := make([]byte, len(img.Pix))
	for i := 0; i < len(data); i += 4 {
		data[i], data[i+1], data[i+2], data[i+3] = img.Pix[i+2], img.Pix[i+1], img.Pix[i], img.Pix[i+3]
	}
	w, h := uint16(b.Dx()), uint16(b.Dy())
	xproto.CreatePixmap(c, 32, pix, xproto.Drawable(d.screen.Root), w, h)
	xproto.CreateGC(c, gc, xproto.Drawable(pix), 0, nil)
	xproto.PutImage(c, xproto.ImageFormatZPixmap, xproto.Drawable(pix), gc, w, h, 0, 0, 0, 32, data)
	render.CreatePicture(c, pic, xproto.Drawable(pix), d.argb, 0, nil)
	render.CreateCursor(c, cur, pic, uint16(min(max(hot.X, 0), b.Dx()-1)), uint16(min(max(hot.Y, 0), b.Dy()-1)))
	render.FreePicture(c, pic)
	xproto.FreeGC(c, gc)
	xproto.FreePixmap(c, pix)
	return cur
}

// scaleRGBA scales img by s, nearest pixel: cursors are small and keep
// their hard edges.
func scaleRGBA(img *image.RGBA, s float32) *image.RGBA {
	if s <= 1.01 && s >= 0.99 {
		return img
	}
	b := img.Bounds()
	w, h := max(1, int(float32(b.Dx())*s+0.5)), max(1, int(float32(b.Dy())*s+0.5))
	out := image.NewRGBA(image.Rect(0, 0, w, h))
	for y := range h {
		for x := range w {
			i, j := img.PixOffset(int(float32(x)/s), int(float32(y)/s)), out.PixOffset(x, y)
			copy(out.Pix[j:j+4], img.Pix[i:i+4])
		}
	}
	return out
}
