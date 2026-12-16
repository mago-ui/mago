package wayland

import (
	"errors"
	"image"
	"image/draw"
	"math"
	"sync"

	"golang.org/x/sys/unix"

	"github.com/mago-ui/mago/internal/platform"
)

// buffersPerWindow: with two, the compositor often still holds one while
// the other is shown, and the next frame would wait.
const buffersPerWindow = 3

// Window implements platform.Window and platform.TitleBar.
type Window struct {
	d    *Driver
	opts platform.Options

	// mu guards what Size reads.
	mu     sync.Mutex
	pw, ph int
	pscale float32

	// The rest belongs to the loop goroutine.
	surface, xdgSurface, toplevel uint32
	deco, frac, viewport          uint32
	clientSide                    bool // the compositor chose client-side decorations

	logicalW, logicalH int
	pending            struct {
		w, h                  int
		maximized, fullscreen bool
	}
	maximized, fullscreen bool
	intScale              int
	fracScale             float64 // 0: not given
	// unacked holds the configures not acked yet, oldest first, each with
	// the surface configuration it asked for.
	unacked    []pendingConfigure
	configured bool
	mapped     bool          // a buffer was committed
	shown      surfaceConfig // configuration of the committed buffer
	callback   bool          // a frame callback is pending
	invalid    bool
	closed     bool
	cfg        platform.ConfigEvent

	pool     *pool
	acquired int // buffer handed out, or -1
	waiting  chan acquired

	cursor platform.Cursor
	text   *platform.TextInputState

	iconBuf uint32 // the icon's wl_buffer, 0 if none
}

// acquired is the loop's answer to Buffer.
type acquired struct {
	mem, last    []byte // the buffer, and the newest frame to copy stale regions from (nil if none)
	stride, w, h int
	stale        []image.Rectangle
	err          error
}

var _ platform.Window = (*Window)(nil)

var errClosed = errors.New("wayland: window is closed")

// NewWindow implements platform.Driver.
func (d *Driver) NewWindow(o platform.Options) (platform.Window, error) {
	w := &Window{d: d, opts: o, intScale: 1, acquired: -1}
	if o.Size.X > 0 && o.Size.Y > 0 {
		w.logicalW, w.logicalH = o.Size.X, o.Size.Y
	} else {
		w.logicalW, w.logicalH = 800, 600
	}
	if err := d.call(w.create); err != nil {
		return nil, err
	}
	return w, nil
}

// create makes the surface and its role. The first configure maps it.
func (w *Window) create() {
	d, c := w.d, w.d.c
	w.surface = c.newObject(c.versions[d.compositor], func(op uint16, r *reader) {
		if op == 2 { // preferred_buffer_scale(factor), wl_compositor v6
			w.intScale = max(1, int(r.int()))
			w.reconfigure()
		}
	})
	_ = c.send(d.compositor, 0, w.surface) // create_surface
	d.windows[w.surface] = w
	if d.fracMgr != 0 {
		w.frac = c.newObject(1, func(op uint16, r *reader) {
			if op == 0 { // preferred_scale(scale × 120)
				w.fracScale = float64(r.uint()) / 120
				w.reconfigure()
			}
		})
		_ = c.send(d.fracMgr, 1, w.frac, w.surface) // get_fractional_scale
		w.viewport = c.newObject(1, nil)
		_ = c.send(d.viewporter, 1, w.viewport, w.surface) // get_viewport
	}
	w.xdgSurface = c.newObject(c.versions[d.wmBase], func(op uint16, r *reader) {
		if op == 0 { // configure(serial)
			w.configure(r.uint())
		}
	})
	_ = c.send(d.wmBase, 2, w.xdgSurface, w.surface) // get_xdg_surface
	w.toplevel = c.newObject(c.versions[d.wmBase], func(op uint16, r *reader) {
		switch op {
		case 0: // configure(width, height, states)
			w.pending.w, w.pending.h = int(r.int()), int(r.int())
			w.pending.maximized, w.pending.fullscreen = false, false
			states := r.array()
			for i := 0; i+4 <= len(states); i += 4 {
				switch uint32(states[i]) | uint32(states[i+1])<<8 | uint32(states[i+2])<<16 | uint32(states[i+3])<<24 {
				case 1:
					w.pending.maximized = true
				case 2:
					w.pending.fullscreen = true
				}
			}
		case 1: // close
			d.q.Push(platform.CloseRequestEvent{Window: w})
		}
	})
	_ = c.send(w.xdgSurface, 1, w.toplevel) // get_toplevel
	_ = c.send(w.toplevel, 2, w.opts.Title) // set_title
	appID := d.appID
	if w.opts.AppID != "" {
		appID = w.opts.AppID
	}
	_ = c.send(w.toplevel, 3, appID) // set_app_id
	if w.opts.Icon != nil && d.iconMgr != 0 {
		w.setIcon(w.opts.Icon)
	}
	if w.opts.Fullscreen {
		_ = c.send(w.toplevel, 11, uint32(0)) // set_fullscreen(output: null)
	}
	if m := w.opts.MinSize; m.X > 0 || m.Y > 0 {
		_ = c.send(w.toplevel, 8, m.X, m.Y) // set_min_size
	}
	if d.decoMgr != 0 && !w.opts.CustomTitleBar {
		w.deco = c.newObject(1, func(op uint16, r *reader) {
			if op == 0 { // configure(mode)
				w.clientSide = r.uint() == 1
			}
		})
		_ = c.send(d.decoMgr, 1, w.deco, w.toplevel) // get_toplevel_decoration
		_ = c.send(w.deco, 1, uint32(2))             // set_mode(server_side)
	}
	_ = c.send(w.surface, 6) // commit: ask for the first configure
}

// configure applies a configure sequence. The ack is sent with the next
// buffer of the new size, so the compositor never sees a mismatch.
func (w *Window) configure(serial uint32) {
	if w.closed {
		return
	}
	if w.pending.w > 0 && w.pending.h > 0 {
		w.logicalW, w.logicalH = w.pending.w, w.pending.h
	}
	w.maximized, w.fullscreen = w.pending.maximized, w.pending.fullscreen
	w.configured = true
	w.unacked = append(w.unacked, pendingConfigure{serial, w.surfaceConfig()})
	if !w.reconfigure() && w.mapped && w.shown == w.surfaceConfig() {
		// Nothing the application draws changed (focus, say) and the
		// committed buffer already has this size: ack now. If a buffer of
		// an earlier configure's new size is still being drawn, acking here
		// would pair this serial with the old buffer, and the compositor
		// would move the window (KWin shifts the opposite edge during an
		// interactive resize); present acks it with that buffer instead.
		w.ack(len(w.unacked) - 1)
		_ = w.d.c.send(w.surface, 6) // commit
	}
}

func (w *Window) scaleFactor() float64 {
	if w.frac != 0 && w.fracScale > 0 {
		return w.fracScale
	}
	return float64(w.intScale)
}

// scale is the window's scale for event coordinates. Loop goroutine.
func (w *Window) scale() float64 { return w.scaleFactor() }

func (w *Window) surfaceConfig() surfaceConfig {
	return surfaceConfig{logicalW: w.logicalW, logicalH: w.logicalH, intScale: w.intScale,
		fractional: w.frac != 0 && w.fracScale > 0}
}

func (w *Window) physical() (int, int) {
	if w.frac != 0 && w.fracScale > 0 {
		return int(math.Round(float64(w.logicalW) * w.fracScale)), int(math.Round(float64(w.logicalH) * w.fracScale))
	}
	return w.logicalW * w.intScale, w.logicalH * w.intScale // integer scales need exact multiples
}

// reconfigure sends a ConfigEvent and asks for a frame at once if the size
// or scale changed; it reports whether they did.
func (w *Window) reconfigure() bool {
	if !w.configured || w.closed {
		return false
	}
	pw, ph := w.physical()
	c := platform.ConfigEvent{Window: w, Width: pw, Height: ph, Scale: float32(w.scaleFactor()),
		Maximized: w.maximized, Fullscreen: w.fullscreen, ClientDecorated: w.deco == 0 || w.clientSide}
	if c == w.cfg {
		return false
	}
	w.cfg = c
	w.mu.Lock()
	w.pw, w.ph, w.pscale = pw, ph, c.Scale
	w.mu.Unlock()
	w.d.q.Push(c)
	if w.d.ti != nil {
		w.d.ti.windowChanged(w)
	}
	// The compositor waits for a buffer of the new size: draw now, or at
	// the pending frame callback, so a live resize draws at most once per
	// refresh.
	w.invalid = true
	if !w.callback {
		w.sendFrame()
	}
	return true
}

// sendFrame gives the application its FrameEvent.
func (w *Window) sendFrame() {
	if w.closed || !w.configured {
		return
	}
	w.invalid = false
	w.d.q.Push(platform.FrameEvent{Window: w, Time: w.d.now()})
}

// invalidate asks for a frame. While a frame callback is pending (a frame
// was presented and the compositor has not shown it yet) the FrameEvent
// waits for it; otherwise it goes out now. An empty commit with a frame
// request is no substitute: compositors that see no damage (KWin) do not
// repaint, so the callback would never come.
func (w *Window) invalidate() {
	if w.closed {
		return
	}
	w.invalid = true
	if w.configured && !w.callback {
		w.sendFrame()
	}
}

func (w *Window) requestCallback() {
	cb := w.d.c.newObject(1, func(op uint16, _ *reader) {
		if op == 0 { // done(time)
			w.callback = false
			if w.invalid {
				w.sendFrame()
			}
		}
	})
	_ = w.d.c.send(w.surface, 3, cb) // frame
	w.callback = true
}

// acquire hands out a free buffer of the current size. Loop goroutine.
func (w *Window) acquire(reply chan acquired) {
	if w.closed {
		reply <- acquired{err: errClosed}
		return
	}
	pw, ph := w.physical()
	pw, ph = max(pw, 1), max(ph, 1)
	if w.pool == nil || w.pool.w != pw || w.pool.h != ph || w.pool.cfg != w.surfaceConfig() {
		if w.pool != nil && w.acquired < 0 {
			w.d.c.destroyPool(w.pool)
			w.pool = nil
		}
		if w.pool == nil {
			p, err := w.d.c.newPool(w.d.shm, pw, ph, buffersPerWindow, w.surfaceConfig(), w.released)
			if err != nil {
				reply <- acquired{err: err}
				return
			}
			w.pool = p
		}
	}
	if w.acquired < 0 {
		for i := range w.pool.bufs {
			if !w.pool.bufs[i].busy {
				w.acquired = i
				break
			}
		}
	}
	if w.acquired < 0 {
		w.waiting = reply // all held by the compositor: answer on release
		return
	}
	p := w.pool
	b := &p.bufs[w.acquired]
	a := acquired{mem: p.buffer(w.acquired), stride: p.stride, w: p.w, h: p.h,
		stale: append([]image.Rectangle(nil), b.stale...)}
	if p.last >= 0 && p.last != w.acquired {
		a.last = p.buffer(p.last)
	}
	reply <- a
}

func (w *Window) released(i int) {
	if w.pool == nil || i >= len(w.pool.bufs) {
		return
	}
	w.pool.bufs[i].busy = false
	if w.waiting != nil {
		reply := w.waiting
		w.waiting = nil
		w.acquire(reply)
	}
}

// present attaches the acquired buffer. Loop goroutine.
func (w *Window) present(damage []image.Rectangle) error {
	if w.closed {
		return errClosed
	}
	if w.acquired < 0 || w.pool == nil {
		return errors.New("wayland: Present without Buffer")
	}
	c, p := w.d.c, w.pool
	b := &p.bufs[w.acquired]
	full := image.Rect(0, 0, p.w, p.h)
	var dmg []image.Rectangle
	if damage == nil {
		dmg = []image.Rectangle{full}
	}
	for _, r := range damage {
		if r = r.Intersect(full); !r.Empty() {
			dmg = append(dmg, r)
		}
	}
	current := p.cfg == w.surfaceConfig()
	// Ack the newest configure this buffer answers. A buffer drawn for an
	// earlier configure of a live resize acks that configure, not none:
	// KWin places a commit by its acked configure, and a new size with no
	// ack makes it move the edge opposite the one being dragged.
	if current {
		w.ack(len(w.unacked) - 1)
	} else {
		for i := len(w.unacked) - 1; i >= 0; i-- {
			if w.unacked[i].cfg == p.cfg {
				w.ack(i)
				break
			}
		}
	}
	_ = c.send(w.surface, 1, b.id, 0, 0) // attach
	if p.cfg.fractional {
		_ = c.send(w.surface, 8, 1)                               // set_buffer_scale(1)
		_ = c.send(w.viewport, 2, p.cfg.logicalW, p.cfg.logicalH) // set_destination
	} else {
		_ = c.send(w.surface, 8, p.cfg.intScale) // set_buffer_scale
	}
	for _, r := range dmg {
		_ = c.send(w.surface, 9, r.Min.X, r.Min.Y, r.Dx(), r.Dy()) // damage_buffer
	}
	if !w.callback {
		w.requestCallback()
	}
	err := c.send(w.surface, 6) // commit
	b.busy = true
	for i := range p.bufs {
		if i == w.acquired {
			p.bufs[i].stale = p.bufs[i].stale[:0]
		} else {
			p.bufs[i].stale = addStale(p.bufs[i].stale, dmg)
		}
	}
	p.last, w.acquired, w.mapped, w.shown = w.acquired, -1, true, p.cfg
	if !current { // a configure came while the application drew: draw again at the callback
		w.invalid = true
	}
	return err
}

// pendingConfigure is a configure waiting for its buffer.
type pendingConfigure struct {
	serial uint32
	cfg    surfaceConfig
}

// ack acks unacked[i], which implicitly acks the older ones too.
func (w *Window) ack(i int) {
	if i < 0 || i >= len(w.unacked) {
		return
	}
	_ = w.d.c.send(w.xdgSurface, 4, w.unacked[i].serial) // ack_configure
	w.unacked = append(w.unacked[:0], w.unacked[i+1:]...)
}

// addStale adds regions, collapsing the list into its bounding box past 8.
func addStale(s, add []image.Rectangle) []image.Rectangle {
next:
	for _, a := range add {
		for _, r := range s {
			if a.In(r) {
				continue next
			}
		}
		s = append(s, a)
	}
	if len(s) <= 8 {
		return s
	}
	u := s[0]
	for _, r := range s[1:] {
		u = u.Union(r)
	}
	return append(s[:0], u)
}

// destroy destroys the window's objects. Loop goroutine.
func (w *Window) destroy() {
	if w.closed {
		return
	}
	w.closed = true
	d, c := w.d, w.d.c
	if d.ti != nil {
		d.ti.windowClosed(w)
	}
	if d.kbFocus == w {
		d.kbFocus = nil
		d.stopRepeat()
	}
	if d.ptrFocus == w {
		d.ptrFocus = nil
	}
	for id, t := range d.touches {
		if t.w == w {
			delete(d.touches, id)
		}
	}
	if w.waiting != nil {
		w.waiting <- acquired{err: errClosed}
		w.waiting = nil
	}
	if w.deco != 0 {
		_ = c.send(w.deco, 0)
	}
	if w.viewport != 0 {
		_ = c.send(w.viewport, 0)
		_ = c.send(w.frac, 0)
	}
	_ = c.send(w.toplevel, 0)
	_ = c.send(w.xdgSurface, 0)
	_ = c.send(w.surface, 0)
	if w.pool != nil {
		c.destroyPool(w.pool)
		w.pool = nil
	}
	if w.iconBuf != 0 {
		_ = c.send(w.iconBuf, 0) // wl_buffer.destroy
		delete(c.handlers, w.iconBuf)
		w.iconBuf = 0
	}
	delete(d.windows, w.surface)
}

// platform.Window methods, called from application goroutines.

// SetTitle implements platform.Window.
func (w *Window) SetTitle(s string) {
	w.d.post(func() {
		if !w.closed {
			_ = w.d.c.send(w.toplevel, 2, s)
		}
	})
}

// toplevelRequest sends an xdg_toplevel request from the loop goroutine.
func (w *Window) toplevelRequest(op uint16, args func(d *Driver) []any) {
	w.d.post(func() {
		if !w.closed {
			_ = w.d.c.send(w.toplevel, op, args(w.d)...)
		}
	})
}

// StartMove implements platform.TitleBar.
func (w *Window) StartMove() {
	w.toplevelRequest(5, func(d *Driver) []any { return []any{d.seat, d.serial} }) // move(seat, serial)
}

// StartResize implements platform.TitleBar. The bits of Edges are the
// xdg_toplevel resize_edge values.
func (w *Window) StartResize(e platform.Edges) {
	w.toplevelRequest(6, func(d *Driver) []any { return []any{d.seat, d.serial, uint32(e)} }) // resize(seat, serial, edges)
}

// SetMaximized implements platform.TitleBar.
func (w *Window) SetMaximized(on bool) {
	op := uint16(10) // unset_maximized
	if on {
		op = 9 // set_maximized
	}
	w.toplevelRequest(op, func(*Driver) []any { return nil })
}

// SetFullscreen implements platform.Fullscreener, on the output the
// compositor picks.
func (w *Window) SetFullscreen(on bool) {
	if on {
		w.toplevelRequest(11, func(*Driver) []any { return []any{uint32(0)} }) // set_fullscreen(output: null)
		return
	}
	w.toplevelRequest(12, func(*Driver) []any { return nil }) // unset_fullscreen
}

// setIcon gives the toplevel an icon through xdg-toplevel-icon: one
// square ARGB buffer (premultiplied), the picture centered in it. The
// buffer lives as long as the window; the pool and the icon object go at
// once, as the protocol allows.
func (w *Window) setIcon(img image.Image) {
	c, d := w.d.c, w.d
	b := img.Bounds()
	size := max(b.Dx(), b.Dy())
	if size == 0 {
		return
	}
	sq := image.NewRGBA(image.Rect(0, 0, size, size)) // premultiplied
	off := image.Pt((size-b.Dx())/2, (size-b.Dy())/2)
	draw.Draw(sq, b.Sub(b.Min).Add(off), img, b.Min, draw.Src)
	stride, n := size*4, size*size*4
	f, err := unix.MemfdCreate("mago-icon", unix.MFD_CLOEXEC)
	if err != nil {
		return
	}
	defer func() { _ = unix.Close(f) }()
	if unix.Ftruncate(f, int64(n)) != nil {
		return
	}
	mem, err := unix.Mmap(f, 0, n, unix.PROT_READ|unix.PROT_WRITE, unix.MAP_SHARED)
	if err != nil {
		return
	}
	for i := 0; i < n; i += 4 { // RGBA → B, G, R, A in memory: ARGB8888
		mem[i], mem[i+1], mem[i+2], mem[i+3] = sq.Pix[i+2], sq.Pix[i+1], sq.Pix[i], sq.Pix[i+3]
	}
	_ = unix.Munmap(mem)

	poolID := c.newObject(1, nil)
	_ = c.send(d.shm, 0, poolID, fd(f), n) // wl_shm.create_pool
	buf := c.newObject(1, nil)
	_ = c.send(poolID, 0, buf, 0, size, size, stride, uint32(0)) // create_buffer(…, format ARGB8888)
	_ = c.send(poolID, 1)                                        // wl_shm_pool.destroy
	delete(c.handlers, poolID)
	icon := c.newObject(1, nil)
	_ = c.send(d.iconMgr, 1, icon)             // create_icon
	_ = c.send(icon, 2, buf, 1)                // add_buffer(buffer, scale)
	_ = c.send(d.iconMgr, 2, w.toplevel, icon) // set_icon
	_ = c.send(icon, 0)                        // destroy
	delete(c.handlers, icon)
	if w.iconBuf != 0 {
		_ = c.send(w.iconBuf, 0) // wl_buffer.destroy
		delete(c.handlers, w.iconBuf)
	}
	w.iconBuf = buf
}

// Minimize implements platform.TitleBar.
func (w *Window) Minimize() {
	w.toplevelRequest(13, func(*Driver) []any { return nil }) // set_minimized
}

// Size implements platform.Window.
func (w *Window) Size() (int, int, float32) {
	w.mu.Lock()
	defer w.mu.Unlock()
	return w.pw, w.ph, w.pscale
}

// Invalidate implements platform.Window.
func (w *Window) Invalidate() { w.d.post(w.invalidate) }

// SetCursor implements platform.Window.
func (w *Window) SetCursor(cur platform.Cursor) {
	w.d.post(func() {
		w.cursor = cur
		w.d.applyCursor(w)
	})
}

// SetTextInput implements platform.Window.
func (w *Window) SetTextInput(s *platform.TextInputState) {
	if s != nil {
		c := *s
		s = &c
	}
	w.d.post(func() {
		if s == nil && w.text == nil || s != nil && w.text != nil && *s == *w.text {
			return
		}
		w.text = s
		if w.d.ti != nil {
			w.d.ti.windowChanged(w)
		}
	})
}

// Native implements platform.Window.
func (w *Window) Native() platform.Native { return platform.Native{} }

// Buffer implements platform.Window. Stale regions are brought up to date
// by copying them from the newest frame, which is cheaper than redrawing;
// only a new buffer comes back stale.
func (w *Window) Buffer() (*platform.Buffer, error) {
	reply := make(chan acquired, 1)
	if !w.d.post(func() { w.acquire(reply) }) {
		return nil, errNotRunning
	}
	a := <-reply
	if a.err != nil {
		return nil, a.err
	}
	b := &platform.Buffer{Pix: a.mem, Stride: a.stride, Width: a.w, Height: a.h}
	if a.last == nil {
		b.Stale = a.stale
		return b, nil
	}
	for _, r := range a.stale {
		for y := r.Min.Y; y < r.Max.Y; y++ {
			o := y*a.stride + r.Min.X*4
			copy(a.mem[o:o+r.Dx()*4], a.last[o:o+r.Dx()*4])
		}
	}
	return b, nil
}

// Present implements platform.Window.
func (w *Window) Present(damage []image.Rectangle) error {
	var err error
	if e := w.d.call(func() { err = w.present(damage) }); e != nil {
		return e
	}
	return err
}

// Close implements platform.Window.
func (w *Window) Close() { w.d.post(w.destroy) }

var _ platform.TitleBar = (*Window)(nil)
