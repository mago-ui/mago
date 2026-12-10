package main

// Wayland backend: a minimal client of the Wayland wire protocol written
// from scratch — no libwayland-client, no cgo, no third-party library.
//
// Protocols used: wl_display, wl_registry, wl_compositor (v4–6), wl_shm,
// xdg_wm_base (xdg-shell), and optionally zxdg_decoration_manager_v1
// (server-side decorations), wp_fractional_scale_manager_v1 + wp_viewporter
// (fractional HiDPI). Buffers live in a memfd shared via SCM_RIGHTS.

import (
	"encoding/binary"
	"fmt"
	"image"
	"math"
	"net"
	"os"
	"path/filepath"
	"strings"
	"time"

	"golang.org/x/sys/unix"

	"github.com/mago-ui/mago/spikes/xkb"
)

// --- wire protocol -----------------------------------------------------------

type wlMsg struct {
	obj  uint32
	op   uint16
	data []byte
}

type wlReader struct{ b []byte }

func (r *wlReader) uint() uint32 {
	if len(r.b) < 4 {
		return 0
	}
	v := binary.LittleEndian.Uint32(r.b)
	r.b = r.b[4:]
	return v
}
func (r *wlReader) int() int32 { return int32(r.uint()) }
func (r *wlReader) string() string {
	n := int(r.uint())
	if n == 0 || n > len(r.b) {
		return ""
	}
	s := string(r.b[:n-1]) // drop NUL
	r.b = r.b[min((n+3)&^3, len(r.b)):]
	return s
}
func (r *wlReader) array() []byte {
	n := int(r.uint())
	if n > len(r.b) {
		return nil
	}
	a := r.b[:n]
	r.b = r.b[min((n+3)&^3, len(r.b)):]
	return a
}

type wlFD int // argument marker: sent as ancillary data, not inline

type wlConn struct {
	sock     *net.UnixConn
	nextID   uint32
	handlers map[uint32]func(op uint16, r *wlReader)
	versions map[uint32]uint32
	releases int      // wl_buffer.release events, for diagnostics
	fds      chan int // received file descriptors, in order
}

// takeFD returns the next file descriptor the compositor sent, or -1.
// readLoop queues a chunk's descriptors before its messages, so the one
// belonging to the event being dispatched is already there.
func (c *wlConn) takeFD() int {
	select {
	case fd := <-c.fds:
		return fd
	default:
		return -1
	}
}

// loadKeymap reads and parses the keymap the compositor shares through fd.
func loadKeymap(fd int, size uint32) (*xkb.Keymap, error) {
	defer unix.Close(fd)
	if size == 0 || size > 16<<20 {
		return nil, fmt.Errorf("keymap size %d", size)
	}
	mem, err := unix.Mmap(fd, 0, int(size), unix.PROT_READ, unix.MAP_PRIVATE)
	if err != nil {
		return nil, fmt.Errorf("mmap keymap: %w", err)
	}
	text := strings.TrimRight(string(mem), "\x00")
	unix.Munmap(mem)
	return xkb.Parse(text)
}

func (c *wlConn) newObject(version uint32, h func(op uint16, r *wlReader)) uint32 {
	c.nextID++
	if h != nil {
		c.handlers[c.nextID] = h
	}
	c.versions[c.nextID] = version
	return c.nextID
}

func (c *wlConn) send(obj uint32, op uint16, args ...any) error {
	var body []byte
	var fds []int
	for _, a := range args {
		switch v := a.(type) {
		case uint32:
			body = binary.LittleEndian.AppendUint32(body, v)
		case int32:
			body = binary.LittleEndian.AppendUint32(body, uint32(v))
		case int:
			body = binary.LittleEndian.AppendUint32(body, uint32(int32(v)))
		case string:
			body = binary.LittleEndian.AppendUint32(body, uint32(len(v)+1))
			body = append(body, v...)
			body = append(body, 0)
			for len(body)%4 != 0 {
				body = append(body, 0)
			}
		case wlFD:
			fds = append(fds, int(v))
		default:
			return fmt.Errorf("wayland: unsupported argument type %T", a)
		}
	}
	msg := binary.LittleEndian.AppendUint32(nil, obj)
	msg = binary.LittleEndian.AppendUint32(msg, uint32(8+len(body))<<16|uint32(op))
	msg = append(msg, body...)
	var oob []byte
	if len(fds) > 0 {
		oob = unix.UnixRights(fds...)
	}
	_, _, err := c.sock.WriteMsgUnix(msg, oob, nil)
	return err
}

// readLoop parses incoming messages. File descriptors the compositor sends
// (the keymap) are queued in c.fds; extra ones are closed.
func (c *wlConn) readLoop(out chan<- wlMsg, errs chan<- error) {
	buf := make([]byte, 0, 64<<10)
	tmp := make([]byte, 32<<10)
	oob := make([]byte, unix.CmsgSpace(28*4))
	for {
		n, oobn, _, _, err := c.sock.ReadMsgUnix(tmp, oob)
		if err != nil {
			errs <- fmt.Errorf("wayland: read: %w", err)
			return
		}
		if oobn > 0 {
			if cmsgs, err := unix.ParseSocketControlMessage(oob[:oobn]); err == nil {
				for _, m := range cmsgs {
					if fds, err := unix.ParseUnixRights(&m); err == nil {
						for _, fd := range fds {
							select {
							case c.fds <- fd:
							default:
								unix.Close(fd)
							}
						}
					}
				}
			}
		}
		buf = append(buf, tmp[:n]...)
		for len(buf) >= 8 {
			size := int(binary.LittleEndian.Uint32(buf[4:]) >> 16)
			if size < 8 || len(buf) < size {
				break
			}
			m := wlMsg{
				obj:  binary.LittleEndian.Uint32(buf),
				op:   uint16(binary.LittleEndian.Uint32(buf[4:])),
				data: append([]byte(nil), buf[8:size]...),
			}
			buf = buf[size:]
			out <- m
		}
		buf = append(buf[:0:0], buf...) // compact
	}
}

// --- shared-memory buffers -----------------------------------------------------

type shmBuffer struct {
	id    uint32
	busy  bool
	stale []image.Rectangle // regions changed since this buffer was last filled
}

type shmPool struct {
	id           uint32
	fd           int
	mem          []byte
	w, h, stride int
	bufs         [2]shmBuffer
	last         int // index of the buffer holding the newest frame, -1 if none
}

const wlShmFormatXRGB8888 = 1

func (c *wlConn) newPool(shm uint32, w, h int) (*shmPool, error) {
	stride := w * 4
	size := stride * h * 2
	fd, err := unix.MemfdCreate("mago-shm", unix.MFD_CLOEXEC)
	if err != nil {
		return nil, err
	}
	if err := unix.Ftruncate(fd, int64(size)); err != nil {
		unix.Close(fd)
		return nil, err
	}
	mem, err := unix.Mmap(fd, 0, size, unix.PROT_READ|unix.PROT_WRITE, unix.MAP_SHARED)
	if err != nil {
		unix.Close(fd)
		return nil, err
	}
	p := &shmPool{fd: fd, mem: mem, w: w, h: h, stride: stride, last: -1}
	for i := range p.bufs {
		p.bufs[i].stale = []image.Rectangle{image.Rect(0, 0, w, h)}
	}
	p.id = c.newObject(1, nil)
	if err := c.send(shm, 0, p.id, wlFD(fd), size); err != nil { // wl_shm.create_pool
		return nil, err
	}
	for i := range p.bufs {
		b := &p.bufs[i]
		b.id = c.newObject(1, func(op uint16, _ *wlReader) {
			if op == 0 { // wl_buffer.release
				b.busy = false
				c.releases++
			}
		})
		// wl_shm_pool.create_buffer(id, offset, width, height, stride, format)
		if err := c.send(p.id, 0, b.id, i*stride*h, w, h, stride, uint32(wlShmFormatXRGB8888)); err != nil {
			return nil, err
		}
	}
	return p, nil
}

func (c *wlConn) destroyPool(p *shmPool) {
	for _, b := range p.bufs {
		c.send(b.id, 0) // wl_buffer.destroy
		delete(c.handlers, b.id)
	}
	c.send(p.id, 1) // wl_shm_pool.destroy
	unix.Munmap(p.mem)
	unix.Close(p.fd)
}

// --- the window ---------------------------------------------------------------------

func runWayland(o options) (stats, error) {
	name := os.Getenv("WAYLAND_DISPLAY")
	if name == "" {
		name = "wayland-0"
	}
	if !filepath.IsAbs(name) {
		name = filepath.Join(os.Getenv("XDG_RUNTIME_DIR"), name)
	}
	sock, err := net.DialUnix("unix", nil, &net.UnixAddr{Name: name, Net: "unix"})
	if err != nil {
		return stats{}, fmt.Errorf("connect to Wayland compositor: %w", err)
	}
	defer sock.Close()

	c := &wlConn{sock: sock, nextID: 1, handlers: map[uint32]func(uint16, *wlReader){}, versions: map[uint32]uint32{}, fds: make(chan int, 8)}
	var protoErr error
	c.handlers[1] = func(op uint16, r *wlReader) { // wl_display
		switch op {
		case 0: // error(object, code, message)
			obj, code, msg := r.uint(), r.uint(), r.string()
			protoErr = fmt.Errorf("wayland protocol error: object %d, code %d: %s", obj, code, msg)
		case 1: // delete_id
			id := r.uint()
			delete(c.handlers, id)
		}
	}

	msgs := make(chan wlMsg, 256)
	errs := make(chan error, 1)
	go c.readLoop(msgs, errs)

	debug := os.Getenv("SPIKE_DEBUG") != ""
	dispatch := func(m wlMsg) {
		if debug {
			eventf("wl <- obj %d op %d (%d bytes)", m.obj, m.op, len(m.data))
		}
		if h := c.handlers[m.obj]; h != nil {
			h(m.op, &wlReader{m.data})
		}
	}
	// roundtrip sends wl_display.sync and dispatches until its callback fires.
	roundtrip := func() error {
		done := false
		cb := c.newObject(1, func(uint16, *wlReader) { done = true })
		if err := c.send(1, 0, cb); err != nil {
			return err
		}
		for !done {
			select {
			case m := <-msgs:
				dispatch(m)
			case err := <-errs:
				return err
			}
			if protoErr != nil {
				return protoErr
			}
		}
		return nil
	}

	type global struct {
		name, version uint32
	}
	globals := map[string]global{}
	registry := c.newObject(1, func(op uint16, r *wlReader) {
		if op == 0 { // global(name, interface, version)
			n, iface, v := r.uint(), r.string(), r.uint()
			globals[iface] = global{n, v}
		}
	})
	if err := c.send(1, 1, registry); err != nil { // wl_display.get_registry
		return stats{}, err
	}
	if err := roundtrip(); err != nil {
		return stats{}, err
	}
	bind := func(iface string, minV, maxV uint32, h func(uint16, *wlReader)) (uint32, error) {
		g, ok := globals[iface]
		if !ok || g.version < minV {
			return 0, fmt.Errorf("compositor lacks %s v%d", iface, minV)
		}
		v := min(g.version, maxV)
		id := c.newObject(v, h)
		// wl_registry.bind(name, new_id<interface, version, id>)
		return id, c.send(registry, 0, g.name, iface, v, id)
	}
	optional := func(id uint32, err error) uint32 {
		if err != nil {
			eventf("wayland: optional: %v", err)
			return 0
		}
		return id
	}

	compositor, err := bind("wl_compositor", 4, 6, nil)
	if err != nil {
		return stats{}, err
	}
	shm, err := bind("wl_shm", 1, 1, nil)
	if err != nil {
		return stats{}, err
	}
	var wmBase uint32
	wmBase, err = bind("xdg_wm_base", 1, 5, func(op uint16, r *wlReader) {
		if op == 0 { // ping(serial)
			c.send(wmBase, 3, r.uint()) // pong
		}
	})
	if err != nil {
		return stats{}, err
	}
	decoMgr := optional(bind("zxdg_decoration_manager_v1", 1, 1, nil))
	if o.scene == "ime" && o.im != "ibus" && o.im != "none" {
		if _, ok := globals["zwp_text_input_manager_v3"]; ok {
			o.textInput = true
		} else if o.im == "text-input" {
			return stats{}, fmt.Errorf("compositor lacks zwp_text_input_manager_v3")
		} else {
			eventf("wayland: no text-input-v3, using IBus")
		}
	}
	rend, err := newRenderer(o)
	if err != nil {
		return stats{}, err
	}
	// Keyboard input for scenes that take it (spike 1.5). Keys become
	// keysyms through the compositor's keymap (package xkb); until it
	// arrives, or if it cannot be parsed, a fixed US table is used.
	var seat uint32
	if kh, ok := rend.(keyHandler); ok {
		var keyboard uint32
		var km *xkb.Keymap
		var xs xkb.State
		pressed := map[uint32]bool{}
		mods := func() uint32 { return xs.Depressed | xs.Latched | xs.Locked }
		sym := func(key uint32) uint32 {
			if km == nil {
				return 0
			}
			return km.Keysym(key+8, xs) // XKB keycodes are evdev + 8
		}
		seat = optional(bind("wl_seat", 1, 5, func(op uint16, r *wlReader) {
			if op == 0 && r.uint()&2 != 0 && keyboard == 0 { // capabilities: keyboard
				keyboard = c.newObject(c.versions[seat], func(op uint16, r *wlReader) {
					switch op {
					case 0: // keymap(format, fd, size)
						format := r.uint()
						size := r.uint()
						fd := c.takeFD()
						if fd < 0 {
							eventf("keymap: no file descriptor")
							return
						}
						if format != 1 { // xkb_v1
							unix.Close(fd)
							eventf("keymap: format %d, using the US table", format)
							return
						}
						var err error
						t0 := time.Now()
						km, err = loadKeymap(fd, size)
						if err != nil {
							km = nil
							eventf("keymap: %v; using the US table", err)
							return
						}
						eventf("keymap: %d bytes, layouts %q, parsed in %v", size, km.Layouts, time.Since(t0).Round(time.Microsecond))
					case 1: // enter(serial, surface, keys)
						kh.Focus(true)
					case 2: // leave(serial, surface)
						for k := range pressed {
							kh.Key(k, sym(k), false, mods())
						}
						clear(pressed)
						kh.Focus(false)
					case 3: // key(serial, time, key, state)
						r.uint()
						r.uint()
						key, state := r.uint(), r.uint()
						pressed[key] = state == 1
						kh.Key(key, sym(key), state == 1, mods())
					case 4: // modifiers(serial, depressed, latched, locked, group)
						r.uint()
						g := xs.Group
						xs = xkb.State{Depressed: r.uint(), Latched: r.uint(), Locked: r.uint(), Group: r.uint()}
						if km != nil && xs.Group != g && int(xs.Group) < len(km.Layouts) {
							eventf("keyboard layout: %s", km.Layouts[xs.Group])
						}
					}
				})
				c.send(seat, 1, keyboard) // get_keyboard
			}
		}))
	}
	var textIn *textInputV3
	if field, ok := rend.(textInputTarget); ok && o.textInput && seat != 0 {
		// Version 1 is enough: v2 adds actions and input panel requests.
		if mgr := optional(bind("zwp_text_input_manager_v3", 1, 1, nil)); mgr != 0 {
			textIn = &textInputV3{field: field}
			id := c.newObject(1, textIn.handle)
			textIn.send = func(op uint16, args ...any) error { return c.send(id, op, args...) }
			c.send(mgr, 1, id, seat) // get_text_input
		}
	}
	fracMgr := optional(bind("wp_fractional_scale_manager_v1", 1, 1, nil))
	viewporter := optional(bind("wp_viewporter", 1, 1, nil))
	eventf("wayland: compositor v%d, xdg_wm_base v%d, %d globals", c.versions[compositor], c.versions[wmBase], len(globals))

	// State driven by events.
	var (
		logicalW, logicalH = o.width, o.height
		intScale           = 1
		fracScale          = 0.0 // 0 = not provided
		configured         bool
		closeRequested     bool
		frameReady         = true
	)
	scale := func() float64 {
		if fracScale > 0 {
			return fracScale
		}
		return float64(intScale)
	}

	surfaceVersion := c.versions[compositor]
	surface := c.newObject(surfaceVersion, func(op uint16, r *wlReader) {
		switch op {
		case 2: // preferred_buffer_scale (v6)
			intScale = int(r.int())
			eventf("preferred buffer scale: %d", intScale)
		}
	})
	if err := c.send(compositor, 0, surface); err != nil { // create_surface
		return stats{}, err
	}

	var viewport uint32
	if fracMgr != 0 && viewporter != 0 {
		frac := c.newObject(1, func(op uint16, r *wlReader) {
			if op == 0 { // preferred_scale(scale * 120)
				fracScale = float64(r.uint()) / 120
				eventf("fractional scale: %.4g", fracScale)
			}
		})
		c.send(fracMgr, 1, frac, surface) // get_fractional_scale
		viewport = c.newObject(1, nil)
		c.send(viewporter, 1, viewport, surface) // get_viewport
	}

	var xdgSurface uint32
	xdgSurface = c.newObject(1, func(op uint16, r *wlReader) {
		if op == 0 { // configure(serial)
			c.send(xdgSurface, 4, r.uint()) // ack_configure
			configured = true
		}
	})
	c.send(wmBase, 2, xdgSurface, surface) // get_xdg_surface
	toplevel := c.newObject(1, func(op uint16, r *wlReader) {
		switch op {
		case 0: // configure(width, height, states)
			w, h := int(r.int()), int(r.int())
			if w > 0 && h > 0 && (w != logicalW || h != logicalH) {
				logicalW, logicalH = w, h
				eventf("resize: %s", sizeString(w, h, scale()))
			}
		case 1: // close
			closeRequested = true
		}
	})
	c.send(xdgSurface, 1, toplevel) // get_toplevel
	c.send(toplevel, 2, o.title)    // set_title
	c.send(toplevel, 3, "dev.mago.spike")
	if decoMgr != 0 {
		deco := c.newObject(1, func(op uint16, r *wlReader) {
			if op == 0 {
				modes := map[uint32]string{1: "client-side", 2: "server-side"}
				eventf("decorations: %s", modes[r.uint()])
			}
		})
		c.send(decoMgr, 1, deco, toplevel) // get_toplevel_decoration
		c.send(deco, 1, uint32(2))         // set_mode(server_side)
	}
	c.send(surface, 6) // commit: ask for the first configure

	var pool *shmPool
	start := time.Now()
	var st stats
	var timeout <-chan time.Time
	if o.timeout > 0 {
		timeout = time.After(o.timeout)
	}
	lastScale := 0.0

	draw := func() error {
		s := scale()
		pw, ph := int(math.Round(float64(logicalW)*s)), int(math.Round(float64(logicalH)*s))
		if s != lastScale {
			eventf("scale: %s", sizeString(logicalW, logicalH, s))
			lastScale = s
		}
		if pool == nil || pool.w != pw || pool.h != ph {
			if pool != nil {
				c.destroyPool(pool)
			}
			var err error
			if pool, err = c.newPool(shm, pw, ph); err != nil {
				return err
			}
		}
		var buf *shmBuffer
		var off int
		for i := range pool.bufs {
			if !pool.bufs[i].busy {
				buf, off = &pool.bufs[i], i*pool.stride*ph
				break
			}
		}
		if buf == nil {
			return nil // both buffers still held by the compositor; skip
		}
		t0 := time.Now()
		mem := pool.mem[off : off+pool.stride*ph]
		stale := buf.stale
		if last := pool.last; last >= 0 && &pool.bufs[last] != buf {
			// Bring this buffer up to date from the last frame shown: a copy
			// is far cheaper than redrawing those regions.
			src := pool.mem[last*pool.stride*ph : (last+1)*pool.stride*ph]
			for _, r := range stale {
				for y := r.Min.Y; y < r.Max.Y; y++ {
					o := y*pool.stride + r.Min.X*4
					copy(mem[o:o+r.Dx()*4], src[o:o+r.Dx()*4])
				}
			}
			stale = nil
		}
		damage := rend.Render(mem, pool.stride, pw, ph, s, time.Since(start), stale)
		st.render += time.Since(t0)
		st.pixels += int64(area(damage))
		for i := range pool.bufs {
			pool.bufs[i].stale = mergeDamage(pool.bufs[i].stale, damage, 8)
		}
		buf.stale = buf.stale[:0]
		pool.last = off / (pool.stride * ph)
		buf.busy = true
		c.send(surface, 1, buf.id, 0, 0) // attach
		if viewport != 0 && fracScale > 0 {
			c.send(surface, 8, 1)                   // set_buffer_scale(1)
			c.send(viewport, 2, logicalW, logicalH) // set_destination
		} else {
			c.send(surface, 8, intScale) // set_buffer_scale
		}
		for _, r := range damage {
			c.send(surface, 9, r.Min.X, r.Min.Y, r.Dx(), r.Dy()) // damage_buffer (v4)
		}
		if textIn != nil {
			textIn.frameDrawn(s)
		}
		frameReady = false
		cb := c.newObject(1, func(op uint16, _ *wlReader) { frameReady = true })
		c.send(surface, 3, cb) // frame
		st.frames++
		return c.send(surface, 6) // commit
	}

	// Compositors stop sending frame callbacks for hidden surfaces (locked
	// screen, minimized window). That is correct and a real toolkit should
	// stop drawing. For diagnostics the spike falls back to a timer and
	// reports it, so the buffer path can still be exercised.
	watchdog := time.NewTicker(250 * time.Millisecond)
	defer watchdog.Stop()
	lastFrames, timerMode := 0, false
	for {
		select {
		case m := <-msgs:
			dispatch(m)
		case <-watchdog.C:
			if configured && !frameReady && st.frames == lastFrames {
				if !timerMode {
					eventf("no frame callbacks for 250 ms (surface hidden?): drawing on a timer")
					timerMode = true
				}
				frameReady = true
			}
			lastFrames = st.frames
		case err := <-errs:
			return st, err
		case <-timeout:
			eventf("timeout reached, closing (buffers released by compositor: %d)", c.releases)
			st.duration = time.Since(start)
			return st, nil
		}
		if protoErr != nil {
			return st, protoErr
		}
		if closeRequested {
			eventf("close requested by compositor")
			st.duration = time.Since(start)
			return st, nil
		}
		// Drain pending events before drawing so resize/scale apply at once.
		if configured && frameReady && len(msgs) == 0 {
			if err := draw(); err != nil {
				return st, err
			}
		}
	}
}
