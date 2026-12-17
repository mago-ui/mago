package wayland

import (
	"image"
	"image/draw"

	"golang.org/x/sys/unix"

	"github.com/mago-ui/mago/internal/platform"
)

// Capturing input: zwp_keyboard_shortcuts_inhibit_v1 for the system's
// shortcuts, zwp_pointer_constraints_v1 to lock or confine the pointer,
// zwp_relative_pointer_v1 for motion beyond the screen's edges, and a
// cursor surface for cursor images.

// capture is a window's capture state. It belongs to the loop goroutine.
type capture struct {
	want platform.Capture

	inhibitor uint32 // 0 if none
	inhibited bool   // the compositor says it is active

	constraint uint32 // locked or confined pointer, 0 if none
	kind       platform.PointerCapture
	area       image.Rectangle
	held       bool // the compositor says the constraint is active

	reported platform.CaptureEvent

	cursor     image.Image // nil: the shape
	hot        image.Point
	curSurface uint32
	curBuf     uint32
}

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
		w.setCursorImage(img, hot)
		w.d.applyCursor(w)
	})
}

// applyCapture makes the protocol objects match what the window wants.
func (w *Window) applyCapture() {
	if w.closed {
		return
	}
	d, c, k := w.d, w.d.c, &w.cap
	if k.want.Keys && k.inhibitor == 0 && d.inhibitMgr != 0 && d.seat != 0 {
		k.inhibitor = c.newObject(1, func(op uint16, _ *reader) {
			k.inhibited = op == 0 // active; 1 is inactive
			w.reportCapture()
		})
		_ = c.send(d.inhibitMgr, 1, k.inhibitor, w.surface, d.seat) // inhibit_shortcuts
	}
	if !k.want.Keys && k.inhibitor != 0 {
		_ = c.send(k.inhibitor, 0) // destroy
		delete(c.handlers, k.inhibitor)
		k.inhibitor, k.inhibited = 0, false
	}

	kind, area := k.want.Pointer, k.want.Area
	if kind != platform.PointerConfine {
		area = image.Rectangle{}
	}
	if k.constraint != 0 && (kind != k.kind || area != k.area) {
		_ = c.send(k.constraint, 0) // destroy
		delete(c.handlers, k.constraint)
		k.constraint, k.held, k.kind = 0, false, platform.PointerFree
	}
	if kind != platform.PointerFree && k.constraint == 0 && d.constraints != 0 && d.pointer != 0 {
		region := uint32(0)
		if !area.Empty() {
			s := w.scale()
			region = c.newObject(1, nil)
			_ = c.send(d.compositor, 1, region) // create_region
			_ = c.send(region, 1, int(float64(area.Min.X)/s), int(float64(area.Min.Y)/s),
				int(float64(area.Dx())/s+0.5), int(float64(area.Dy())/s+0.5)) // add
		}
		k.constraint = c.newObject(1, func(op uint16, _ *reader) {
			k.held = op == 0 // locked or confined; 1 is unlocked or unconfined
			d.applyCursor(w)
			w.reportCapture()
		})
		op := uint16(1) // lock_pointer
		if kind == platform.PointerConfine {
			op = 2 // confine_pointer
		}
		const persistent = 2
		_ = c.send(d.constraints, op, k.constraint, w.surface, d.pointer, region, uint32(persistent))
		if region != 0 {
			_ = c.send(region, 0) // destroy
			delete(c.handlers, region)
		}
		k.kind, k.area = kind, area
	}
	d.updateRelative()
	d.applyCursor(w)
	w.reportCapture()
}

// reportCapture sends a CaptureEvent when what the compositor grants
// changed.
func (w *Window) reportCapture() {
	k := &w.cap
	e := platform.CaptureEvent{Window: w, Keys: k.inhibited}
	if k.held {
		e.Pointer = k.kind
	}
	if e.Keys != k.reported.Keys || e.Pointer != k.reported.Pointer {
		k.reported = e
		w.d.q.Push(e)
	}
}

// releaseCapture destroys the window's capture objects.
func (w *Window) releaseCapture() {
	w.cap.want = platform.Capture{}
	w.applyCapture()
	w.setCursorImage(nil, image.Point{})
}

// updateRelative keeps a relative pointer while a window holds the
// pointer: it reports every motion, so only then.
func (d *Driver) updateRelative() {
	need := false
	for _, w := range d.windows {
		need = need || w.cap.constraint != 0
	}
	c := d.c
	switch {
	case need && d.relPtr == 0 && d.relMgr != 0 && d.pointer != 0:
		d.relPtr = c.newObject(1, d.relativeEvent)
		_ = c.send(d.relMgr, 1, d.relPtr, d.pointer) // get_relative_pointer
	case !need && d.relPtr != 0:
		_ = c.send(d.relPtr, 0) // destroy
		delete(c.handlers, d.relPtr)
		d.relPtr = 0
	}
}

func (d *Driver) relativeEvent(op uint16, r *reader) {
	if op != 0 { // relative_motion(utime_hi, utime_lo, dx, dy, dx_unaccel, dy_unaccel)
		return
	}
	r.uint()
	r.uint()
	dx, dy, rx, ry := r.fixed(), r.fixed(), r.fixed(), r.fixed()
	w := d.ptrFocus
	if w == nil || w.cap.constraint == 0 {
		return
	}
	s := w.scale()
	d.q.Push(platform.RelativeMotionEvent{Window: w, DX: float32(dx * s), DY: float32(dy * s),
		RawDX: float32(rx), RawDY: float32(ry), Time: d.now()})
}

// setCursorImage makes the cursor surface for img, or removes it.
func (w *Window) setCursorImage(img image.Image, hot image.Point) {
	c, k := w.d.c, &w.cap
	if k.curBuf != 0 {
		_ = c.send(k.curBuf, 0) // wl_buffer.destroy
		delete(c.handlers, k.curBuf)
		k.curBuf = 0
	}
	k.cursor, k.hot = nil, hot
	if img == nil || img.Bounds().Empty() {
		return
	}
	b := img.Bounds()
	buf := w.d.argbBuffer(img, b.Size(), image.Point{})
	if buf == 0 {
		return
	}
	if k.curSurface == 0 {
		k.curSurface = c.newObject(c.versions[w.d.compositor], nil)
		_ = c.send(w.d.compositor, 0, k.curSurface) // create_surface
	}
	_ = c.send(k.curSurface, 1, buf, 0, 0)            // attach
	_ = c.send(k.curSurface, 2, 0, 0, b.Dx(), b.Dy()) // damage
	_ = c.send(k.curSurface, 6)                       // commit
	k.cursor, k.curBuf = img, buf
}

// destroyCursorSurface is part of closing a window.
func (w *Window) destroyCursorSurface() {
	if k := &w.cap; k.curSurface != 0 {
		_ = w.d.c.send(k.curSurface, 0) // wl_surface.destroy
		delete(w.d.c.handlers, k.curSurface)
		k.curSurface = 0
	}
}

// argbBuffer copies img into a new shm buffer of size, at off, as
// premultiplied ARGB8888. It returns 0 on failure.
func (d *Driver) argbBuffer(img image.Image, size, off image.Point) uint32 {
	c := d.c
	if size.X <= 0 || size.Y <= 0 {
		return 0
	}
	b := img.Bounds()
	rgba := image.NewRGBA(image.Rectangle{Max: size}) // premultiplied
	draw.Draw(rgba, b.Sub(b.Min).Add(off), img, b.Min, draw.Src)
	stride, n := size.X*4, size.X*size.Y*4
	f, err := unix.MemfdCreate("mago-image", unix.MFD_CLOEXEC)
	if err != nil {
		return 0
	}
	defer func() { _ = unix.Close(f) }()
	if unix.Ftruncate(f, int64(n)) != nil {
		return 0
	}
	mem, err := unix.Mmap(f, 0, n, unix.PROT_READ|unix.PROT_WRITE, unix.MAP_SHARED)
	if err != nil {
		return 0
	}
	for i := 0; i < n; i += 4 { // RGBA → B, G, R, A in memory: ARGB8888
		mem[i], mem[i+1], mem[i+2], mem[i+3] = rgba.Pix[i+2], rgba.Pix[i+1], rgba.Pix[i], rgba.Pix[i+3]
	}
	_ = unix.Munmap(mem)
	poolID := c.newObject(1, nil)
	_ = c.send(d.shm, 0, poolID, fd(f), n) // wl_shm.create_pool
	buf := c.newObject(1, nil)
	_ = c.send(poolID, 0, buf, 0, size.X, size.Y, stride, uint32(0)) // create_buffer(…, format ARGB8888)
	_ = c.send(poolID, 1)                                            // wl_shm_pool.destroy
	delete(c.handlers, poolID)
	return buf
}
