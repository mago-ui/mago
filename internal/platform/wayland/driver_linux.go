package wayland

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"
	"unicode"

	"golang.org/x/sys/unix"

	"github.com/mago-ui/mago/internal/platform"
	"github.com/mago-ui/mago/internal/platform/evdev"
	"github.com/mago-ui/mago/internal/platform/portal"
	"github.com/mago-ui/mago/internal/platform/xkb"
)

// Driver implements platform.Driver.
type Driver struct {
	q     *platform.Queue
	start time.Time

	mu       sync.Mutex
	calls    []func()
	running  bool
	stopped  bool  // Run is ending or the connection failed: no more calls
	fatal    error // why the connection failed
	settings platform.Settings
	wake     chan struct{}

	// Everything below belongs to the loop goroutine.
	c        *conn
	protoErr error
	globals  map[string]global

	compositor, shm, wmBase                  uint32
	decoMgr, fracMgr, viewporter, shapeMgr   uint32
	tiMgr, ddMgr, iconMgr                    uint32
	inhibitMgr, constraints, relMgr, relPtr  uint32
	seat, keyboard, pointer, touch, shapeDev uint32
	dataDevice                               uint32
	appID                                    string
	desktop                                  *portal.Desktop        // nil without a session bus
	session                                  *portal.SessionWatcher // nil without a bus; under mu
	idle                                     idleState              // under mu

	windows map[uint32]*Window // by wl_surface id

	km      *xkb.Keymap
	xs      xkb.State
	compose *xkb.ComposeState
	kbFocus *Window
	serial  uint32 // last input serial, for set_selection

	repeatRate, repeatDelay int
	repeatCode              uint32
	repeatTimer             *time.Timer

	ptrFocus  *Window
	ptrSerial uint32 // of wl_pointer.enter, for cursors
	ptrX      float64
	ptrY      float64
	buttons   platform.Buttons
	scroll    scrollFrame
	touches   map[int32]*touchPoint

	ti *textInput

	offers    map[uint32]*offer
	selection *offer
	// The primary selection (zwp_primary_selection_device_manager_v1).
	primaryMgr, primaryDevice uint32
	primarySel                *offer
	dnd                       dnd
	dndX                      float64
	dndY                      float64
	drag                      *dragOut
	sources                   map[uint32]map[string][]byte
}

type global struct{ name, version uint32 }

type touchPoint struct {
	w    *Window
	x, y float64
}

var _ platform.Driver = (*Driver)(nil)

var errNotRunning = errors.New("wayland: the driver is not running")

// New makes the driver. Run connects to the compositor.
func New() *Driver {
	return &Driver{
		q:           platform.NewQueue(),
		start:       time.Now(),
		settings:    platform.DefaultSettings,
		wake:        make(chan struct{}, 1),
		globals:     map[string]global{},
		windows:     map[uint32]*Window{},
		touches:     map[int32]*touchPoint{},
		offers:      map[uint32]*offer{},
		sources:     map[uint32]map[string][]byte{},
		repeatRate:  25,
		repeatDelay: 600,
		appID:       filepath.Base(os.Args[0]),
	}
}

// Available reports whether a Wayland compositor is there to connect to.
func Available() bool { return os.Getenv("WAYLAND_DISPLAY") != "" }

// Run connects, runs main on a new goroutine and dispatches events until
// main returns.
func (d *Driver) Run(main func()) error {
	d.mu.Lock()
	if d.running {
		d.mu.Unlock()
		return errors.New("wayland: Run called twice")
	}
	d.running = true
	d.mu.Unlock()

	c, err := dial()
	if err != nil {
		return err
	}
	defer func() { _ = c.sock.Close() }()
	d.c = c
	c.listen(1, 1, func(op uint16, r *reader) { // wl_display
		switch op {
		case 0: // error(object, code, message)
			obj, code, msg := r.uint(), r.uint(), r.string()
			d.protoErr = fmt.Errorf("wayland: protocol error on object %d, code %d: %s", obj, code, msg)
		case 1: // delete_id
			id := r.uint()
			delete(c.handlers, id)
			delete(c.versions, id)
		}
	})
	msgs := make(chan message, 1024)
	errs := make(chan error, 1)
	go c.readLoop(msgs, errs)

	if err := d.setup(msgs, errs); err != nil {
		return err
	}
	if w, err := portal.Watch(d.settingsChanged); err == nil {
		defer func() { _ = w.Close() }()
		if s, err := w.Read(); err == nil {
			d.mu.Lock()
			d.settings = s
			d.mu.Unlock()
		}
	}
	if sw, err := portal.WatchSession(func(c platform.SessionChange) {
		d.q.Push(platform.SessionEvent{Change: c})
	}); err == nil {
		d.mu.Lock()
		d.session = sw
		d.mu.Unlock()
		defer sw.Close()
	}
	if dt, err := portal.NewDesktop(); err == nil {
		d.desktop = dt
		defer func() { _ = dt.Close() }()
	}
	if t, _, err := xkb.LoadCompose(xkb.ComposeEnv{}); err == nil {
		d.compose = t.NewState()
	}

	mainDone := make(chan struct{})
	go func() {
		defer close(mainDone)
		main()
	}()
	for {
		var repeat <-chan time.Time
		if d.repeatTimer != nil {
			repeat = d.repeatTimer.C
		}
		select {
		case m := <-msgs:
			c.dispatch(m)
		case <-d.wake:
			d.runCalls()
		case <-repeat:
			d.repeatFire()
		case err := <-errs:
			d.fail(err)
			errs = nil
		case <-mainDone:
			d.shutdown()
			d.mu.Lock()
			err := d.fatal
			d.mu.Unlock()
			return err
		}
		if d.protoErr != nil {
			d.fail(d.protoErr)
			d.protoErr = nil
		}
	}
}

// fail handles a dead connection: windows are gone, so the application
// is asked to close them and to quit; Run returns the error after main.
func (d *Driver) fail(err error) {
	d.mu.Lock()
	if d.fatal == nil {
		d.fatal = err
	}
	d.stopped = true
	calls := d.calls
	d.calls = nil
	d.mu.Unlock()
	for _, fn := range calls { // unblock waiting callers; c.send fails now
		fn()
	}
	for _, w := range d.windows {
		d.q.Push(platform.CloseRequestEvent{Window: w, Lost: true})
	}
	d.q.Push(platform.QuitRequestEvent{Lost: true})
}

func (d *Driver) shutdown() {
	d.mu.Lock()
	d.stopped = true
	calls := d.calls
	d.calls = nil
	d.mu.Unlock()
	for _, fn := range calls {
		fn()
	}
	for _, w := range d.windows {
		w.destroy()
	}
	d.q.Close()
}

// roundtrip sends wl_display.sync and dispatches until its callback fires.
func (d *Driver) roundtrip(msgs <-chan message, errs <-chan error) error {
	done := false
	cb := d.c.newObject(1, func(uint16, *reader) { done = true })
	if err := d.c.send(1, 0, cb); err != nil {
		return err
	}
	for !done {
		select {
		case m := <-msgs:
			d.c.dispatch(m)
		case err := <-errs:
			return err
		}
		if d.protoErr != nil {
			return d.protoErr
		}
	}
	return nil
}

func (d *Driver) bind(registry uint32, iface string, minV, maxV uint32, h handler) uint32 {
	g, ok := d.globals[iface]
	if !ok || g.version < minV {
		return 0
	}
	v := min(g.version, maxV)
	id := d.c.newObject(v, h)
	_ = d.c.send(registry, 0, g.name, iface, v, id) // wl_registry.bind(name, new_id<interface, version>)
	return id
}

// setup binds the globals Mago uses.
func (d *Driver) setup(msgs <-chan message, errs <-chan error) error {
	c := d.c
	registry := c.newObject(1, func(op uint16, r *reader) {
		if op == 0 { // global(name, interface, version)
			n, iface, v := r.uint(), r.string(), r.uint()
			d.globals[iface] = global{n, v}
		}
	})
	if err := c.send(1, 1, registry); err != nil { // wl_display.get_registry
		return err
	}
	if err := d.roundtrip(msgs, errs); err != nil {
		return err
	}
	if d.compositor = d.bind(registry, "wl_compositor", 4, 6, nil); d.compositor == 0 {
		return errors.New("wayland: the compositor lacks wl_compositor v4")
	}
	if d.shm = d.bind(registry, "wl_shm", 1, 1, nil); d.shm == 0 {
		return errors.New("wayland: the compositor lacks wl_shm")
	}
	d.wmBase = d.bind(registry, "xdg_wm_base", 1, 5, func(op uint16, r *reader) {
		if op == 0 { // ping(serial)
			_ = c.send(d.wmBase, 3, r.uint()) // pong
		}
	})
	if d.wmBase == 0 {
		return errors.New("wayland: the compositor lacks xdg_wm_base")
	}
	d.decoMgr = d.bind(registry, "zxdg_decoration_manager_v1", 1, 1, nil)
	d.fracMgr = d.bind(registry, "wp_fractional_scale_manager_v1", 1, 1, nil)
	d.viewporter = d.bind(registry, "wp_viewporter", 1, 1, nil)
	if d.fracMgr == 0 || d.viewporter == 0 {
		d.fracMgr = 0
	}
	d.shapeMgr = d.bind(registry, "wp_cursor_shape_manager_v1", 1, 1, nil)
	d.ddMgr = d.bind(registry, "wl_data_device_manager", 1, 3, nil)
	d.primaryMgr = d.bind(registry, "zwp_primary_selection_device_manager_v1", 1, 1, nil)
	d.iconMgr = d.bind(registry, "xdg_toplevel_icon_manager_v1", 1, 1, nil)
	d.inhibitMgr = d.bind(registry, "zwp_keyboard_shortcuts_inhibit_manager_v1", 1, 1, nil)
	d.constraints = d.bind(registry, "zwp_pointer_constraints_v1", 1, 1, nil)
	d.relMgr = d.bind(registry, "zwp_relative_pointer_manager_v1", 1, 1, nil)
	d.seat = d.bind(registry, "wl_seat", 1, 8, d.seatEvent)
	if d.seat != 0 {
		d.watchIdle(registry)
		// Version 1 is enough: v2 adds actions and input panel requests.
		d.tiMgr = d.bind(registry, "zwp_text_input_manager_v3", 1, 1, nil)
		if d.tiMgr != 0 {
			d.ti = &textInput{d: d}
			d.ti.id = c.newObject(1, d.ti.handle)
			_ = c.send(d.tiMgr, 1, d.ti.id, d.seat) // get_text_input
		}
		if d.ddMgr != 0 {
			d.dataDevice = c.newObject(c.versions[d.ddMgr], d.dataDeviceEvent)
			_ = c.send(d.ddMgr, 1, d.dataDevice, d.seat) // get_data_device
		}
		if d.primaryMgr != 0 {
			d.primaryDevice = c.newObject(1, d.primaryDeviceEvent)
			_ = c.send(d.primaryMgr, 1, d.primaryDevice, d.seat) // get_device
		}
	}
	return d.roundtrip(msgs, errs) // seat capabilities, keymap
}

// Calls from application goroutines.

// post runs fn on the loop goroutine and does not wait.
func (d *Driver) post(fn func()) bool {
	d.mu.Lock()
	if !d.running || d.stopped {
		d.mu.Unlock()
		return false
	}
	d.calls = append(d.calls, fn)
	d.mu.Unlock()
	select {
	case d.wake <- struct{}{}:
	default:
	}
	return true
}

// call runs fn on the loop goroutine and waits for it. If the driver
// stops first, fn still runs (with the connection gone) so callers do not
// hang.
func (d *Driver) call(fn func()) error {
	done := make(chan struct{})
	if !d.post(func() { defer close(done); fn() }) {
		return errNotRunning
	}
	<-done
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.fatal != nil {
		return d.fatal
	}
	return nil
}

func (d *Driver) runCalls() {
	for {
		d.mu.Lock()
		calls := d.calls
		d.calls = nil
		d.mu.Unlock()
		if len(calls) == 0 {
			return
		}
		for _, fn := range calls {
			fn()
		}
	}
}

func (d *Driver) now() time.Duration { return time.Since(d.start) }

// Events implements platform.Driver.
func (d *Driver) Events() <-chan platform.Event { return d.q.C() }

// Clipboard implements platform.Driver.
func (d *Driver) Clipboard() platform.Clipboard { return clipboard{d: d} }

// PrimarySelection implements platform.PrimarySelectioner: nil if the
// compositor lacks the primary selection protocol.
func (d *Driver) PrimarySelection() platform.Clipboard {
	if d.primaryMgr == 0 {
		return nil
	}
	return clipboard{d: d, primary: true}
}

// Dialogs implements platform.Driver. The portal's file chooser is not done
// yet: every call returns errors.ErrUnsupported.
// Dialogs implements platform.Driver: the portal's file chooser.
func (d *Driver) Dialogs() platform.Dialogs {
	if d.desktop != nil {
		return d.desktop
	}
	return noDialogs{}
}

// OpenURI implements platform.URIOpener: through the portal, or
// xdg-open.
func (d *Driver) OpenURI(uri string) error {
	if d.desktop != nil {
		return d.desktop.OpenURI(uri)
	}
	return portal.XDGOpen(uri)
}

// Settings implements platform.Driver.
func (d *Driver) Settings() platform.Settings {
	d.mu.Lock()
	defer d.mu.Unlock()
	return d.settings
}

func (d *Driver) settingsChanged(s platform.Settings) {
	d.mu.Lock()
	changed := s != d.settings
	d.settings = s
	d.mu.Unlock()
	if changed {
		d.q.Push(platform.SettingsEvent{Settings: s})
	}
}

type noDialogs struct{}

func (noDialogs) OpenFiles(platform.OpenOptions) ([]string, error) {
	return nil, errors.ErrUnsupported
}
func (noDialogs) SaveFile(platform.SaveOptions) (string, error) { return "", errors.ErrUnsupported }
func (noDialogs) Message(platform.MessageOptions) (int, error)  { return -1, errors.ErrUnsupported }

// Seat: keyboard, pointer, touch.

func (d *Driver) seatEvent(op uint16, r *reader) {
	if op != 0 { // capabilities(caps)
		return
	}
	caps := r.uint()
	c, v := d.c, d.c.versions[d.seat]
	if caps&2 != 0 && d.keyboard == 0 {
		d.keyboard = c.newObject(v, d.keyboardEvent)
		_ = c.send(d.seat, 1, d.keyboard) // get_keyboard
	}
	if caps&1 != 0 && d.pointer == 0 {
		d.pointer = c.newObject(v, d.pointerEvent)
		_ = c.send(d.seat, 0, d.pointer) // get_pointer
		if d.shapeMgr != 0 {
			d.shapeDev = c.newObject(1, nil)
			_ = c.send(d.shapeMgr, 1, d.shapeDev, d.pointer) // get_pointer
		}
		for _, w := range d.windows { // captures asked before the pointer came
			w.applyCapture()
		}
	}
	if caps&4 != 0 && d.touch == 0 {
		d.touch = c.newObject(v, d.touchEvent)
		_ = c.send(d.seat, 2, d.touch) // get_touch
	}
}

func (d *Driver) keyboardEvent(op uint16, r *reader) {
	switch op {
	case 0: // keymap(format, fd, size)
		format, size := r.uint(), r.uint()
		f := d.c.takeFD()
		if f < 0 {
			return
		}
		if format != 1 { // xkb_v1
			_ = unix.Close(f)
			return
		}
		if km, err := loadKeymap(f, size); err == nil {
			d.km = km
		}
	case 1: // enter(serial, surface, keys)
		d.serial = r.uint()
		w := d.windows[r.uint()]
		if w == nil {
			return
		}
		d.kbFocus = w
		d.q.Push(platform.FocusEvent{Window: w, Focused: true})
	case 2: // leave(serial, surface)
		r.uint()
		w := d.windows[r.uint()]
		d.stopRepeat()
		if d.compose != nil && d.compose.Status() == xkb.ComposeComposing {
			d.compose.Reset()
			if d.kbFocus != nil {
				d.q.Push(platform.PreeditEvent{Window: d.kbFocus})
			}
		}
		d.kbFocus = nil
		if w != nil {
			d.q.Push(platform.FocusEvent{Window: w, Focused: false})
		}
	case 3: // key(serial, time, key, state)
		d.serial = r.uint()
		r.uint()
		code, state := r.uint(), r.uint()
		d.key(code, state == 1, false)
	case 4: // modifiers(serial, depressed, latched, locked, group)
		r.uint()
		d.xs = xkb.State{Depressed: r.uint(), Latched: r.uint(), Locked: r.uint(), Group: r.uint()}
	case 5: // repeat_info(rate, delay)
		d.repeatRate, d.repeatDelay = int(r.int()), int(r.int())
	}
}

// loadKeymap reads and parses the keymap the compositor shares through f.
func loadKeymap(f int, size uint32) (*xkb.Keymap, error) {
	defer func() { _ = unix.Close(f) }()
	if size == 0 || size > 16<<20 {
		return nil, fmt.Errorf("wayland: keymap size %d", size)
	}
	mem, err := unix.Mmap(f, 0, int(size), unix.PROT_READ, unix.MAP_PRIVATE)
	if err != nil {
		return nil, fmt.Errorf("wayland: mmap keymap: %w", err)
	}
	text := strings.TrimRight(string(mem), "\x00")
	_ = unix.Munmap(mem)
	return xkb.Parse(text)
}

// Real modifier bits of wl_keyboard.modifiers: XKB keeps the eight real
// modifiers first, in this order.
const (
	modShift   = 1 << 0
	modLock    = 1 << 1
	modControl = 1 << 2
	modMod1    = 1 << 3 // Alt
	modMod2    = 1 << 4 // Num Lock
	modMod4    = 1 << 6 // Super
	// shortcutMods make a key a shortcut rather than text. Mod5 (AltGr)
	// types characters.
	shortcutMods = modControl | modMod1 | modMod4
)

func (d *Driver) rawMods() uint32 { return d.xs.Depressed | d.xs.Latched | d.xs.Locked }

func (d *Driver) mods() platform.Modifiers {
	m, raw := platform.Modifiers(0), d.rawMods()
	for bit, mod := range map[uint32]platform.Modifiers{
		modShift: platform.ModShift, modLock: platform.ModCapsLock, modControl: platform.ModCtrl,
		modMod1: platform.ModAlt, modMod2: platform.ModNumLock, modMod4: platform.ModSuper,
	} {
		if raw&bit != 0 {
			m |= mod
		}
	}
	return m
}

func (d *Driver) keysym(code uint32) uint32 {
	if d.km == nil {
		return 0
	}
	return d.km.Keysym(code+8, d.xs) // XKB keycodes are evdev + 8
}

// key handles a press, release or client-side repeat of an evdev key.
func (d *Driver) key(code uint32, pressed, repeat bool) {
	w := d.kbFocus
	if w == nil {
		return
	}
	sym := d.keysym(code)
	var logical rune
	if d.km != nil {
		logical = unicode.ToLower(xkb.Rune(d.km.Keysym(code+8, xkb.State{Group: d.xs.Group})))
		if logical < 0x20 || logical == 0x7f {
			logical = 0
		}
	}
	k := evdev.Key(code)
	d.q.Push(platform.KeyEvent{Window: w, Key: k, Pressed: pressed, Repeat: repeat,
		Logical: logical, Mods: keyMods(d.mods(), k, pressed), Time: d.now()})
	if !pressed {
		if code == d.repeatCode {
			d.stopRepeat()
		}
		return
	}
	d.text(w, sym)
	if !repeat && sym != 0 && !xkb.IsModifier(sym) && d.repeatRate > 0 {
		d.stopRepeat()
		d.repeatCode = code
		d.repeatTimer = time.NewTimer(time.Duration(d.repeatDelay) * time.Millisecond)
	}
}

func (d *Driver) repeatFire() {
	d.repeatTimer.Reset(time.Second / time.Duration(d.repeatRate))
	d.key(d.repeatCode, true, true)
}

func (d *Driver) stopRepeat() {
	if d.repeatTimer != nil {
		d.repeatTimer.Stop()
		d.repeatTimer = nil
	}
	d.repeatCode = 0
}

// text sends what a pressed key types: through Compose (dead keys and the
// Compose key; the sequence shows as a preedit, as in GTK and Qt), and
// nothing for shortcuts.
func (d *Driver) text(w *Window, sym uint32) {
	if sym == 0 || d.rawMods()&shortcutMods != 0 && !xkb.IsModifier(sym) {
		return
	}
	for _, e := range keyText(d.compose, w, sym) {
		d.q.Push(e)
	}
}

// Linux button codes (linux/input-event-codes.h).
var pointerButtons = map[uint32]platform.Buttons{
	0x110: platform.ButtonLeft, 0x111: platform.ButtonRight, 0x112: platform.ButtonMiddle,
	0x113: platform.ButtonBack, 0x114: platform.ButtonForward,
	0x115: platform.ButtonForward, 0x116: platform.ButtonBack, // BTN_FORWARD, BTN_BACK
}

func (d *Driver) pointerEvent(op uint16, r *reader) {
	switch op {
	case 0: // enter(serial, surface, x, y)
		serial := r.uint()
		w := d.windows[r.uint()]
		if w == nil {
			return
		}
		d.ptrFocus, d.ptrSerial, d.serial = w, serial, serial
		d.ptrX, d.ptrY = r.fixed(), r.fixed()
		d.applyCursor(w)
		d.pointerPush(platform.PointerEnter, 0)
	case 1: // leave(serial, surface)
		if d.ptrFocus != nil {
			d.pointerPush(platform.PointerLeave, 0)
		}
		d.ptrFocus, d.buttons = nil, 0
	case 2: // motion(time, x, y)
		r.uint()
		d.ptrX, d.ptrY = r.fixed(), r.fixed()
		d.pointerPush(platform.PointerMove, 0)
	case 3: // button(serial, time, button, state)
		d.serial = r.uint()
		r.uint()
		b, pressed := pointerButtons[r.uint()], r.uint() == 1
		if b == 0 {
			return
		}
		kind := platform.PointerRelease
		if pressed {
			d.buttons |= b
			kind = platform.PointerPress
		} else {
			d.buttons &^= b
		}
		d.pointerPush(kind, b)
	case 4: // axis(time, axis, value)
		r.uint()
		axis, v := r.uint(), r.fixed()
		if axis < 2 {
			d.scroll.value[axis] += v
			d.scroll.any = true
		}
		if d.c.versions[d.pointer] < 5 { // no frame events
			d.scrollFlush()
		}
	case 5: // frame
		d.scrollFlush()
	case 6: // axis_source(source)
		d.scroll.source, d.scroll.hasSource = r.uint(), true
	case 7: // axis_stop(time, axis)
		r.uint()
		if axis := r.uint(); axis < 2 {
			d.scroll.stop[axis], d.scroll.any = true, true
		}
	case 8: // axis_discrete(axis, discrete), before v8
		if axis := r.uint(); axis < 2 {
			d.scroll.value120[axis] += r.int() * 120
		}
	case 9: // axis_value120(axis, value120)
		if axis := r.uint(); axis < 2 {
			d.scroll.value120[axis] += r.int()
		}
	}
}

func (d *Driver) pointerPush(kind platform.PointerKind, b platform.Buttons) {
	w := d.ptrFocus
	if w == nil {
		return
	}
	s := w.scale()
	d.q.Push(platform.PointerEvent{Window: w, Kind: kind, X: float32(d.ptrX * s), Y: float32(d.ptrY * s),
		Button: b, Buttons: d.buttons, Mods: d.mods(), Time: d.now()})
}

func (d *Driver) scrollFlush() {
	f := d.scroll
	d.scroll = scrollFrame{}
	w := d.ptrFocus
	if w == nil {
		return
	}
	s := w.scale()
	if e, ok := f.event(w, float32(d.ptrX*s), float32(d.ptrY*s), s); ok {
		e.Mods, e.Time = d.mods(), d.now()
		d.q.Push(e)
	}
}

func (d *Driver) touchEvent(op uint16, r *reader) {
	push := func(kind platform.PointerKind, id int32, p *touchPoint) {
		s := p.w.scale()
		d.q.Push(platform.PointerEvent{Window: p.w, Kind: kind, Device: platform.DeviceTouch, ID: int(id),
			X: float32(p.x * s), Y: float32(p.y * s), Mods: d.mods(), Time: d.now()})
	}
	switch op {
	case 0: // down(serial, time, surface, id, x, y)
		d.serial = r.uint()
		r.uint()
		w := d.windows[r.uint()]
		id := r.int()
		if w == nil {
			return
		}
		p := &touchPoint{w: w, x: r.fixed(), y: r.fixed()}
		d.touches[id] = p
		push(platform.PointerPress, id, p)
	case 1: // up(serial, time, id)
		r.uint()
		r.uint()
		id := r.int()
		if p := d.touches[id]; p != nil {
			delete(d.touches, id)
			push(platform.PointerRelease, id, p)
		}
	case 2: // motion(time, id, x, y)
		r.uint()
		id := r.int()
		if p := d.touches[id]; p != nil {
			p.x, p.y = r.fixed(), r.fixed()
			push(platform.PointerMove, id, p)
		}
	case 4: // cancel
		for id, p := range d.touches {
			push(platform.PointerCancel, id, p)
		}
		clear(d.touches)
	}
}

// cursor-shape-v1 shapes.
var cursorShapes = map[platform.Cursor]uint32{
	platform.CursorDefault: 1, platform.CursorHelp: 3, platform.CursorPointer: 4, platform.CursorProgress: 5,
	platform.CursorWait: 6, platform.CursorCrosshair: 8, platform.CursorText: 9, platform.CursorMove: 13,
	platform.CursorNotAllowed: 15, platform.CursorGrab: 16, platform.CursorGrabbing: 17,
	platform.CursorResizeEW: 26, platform.CursorResizeNS: 27, platform.CursorResizeNESW: 28,
	platform.CursorResizeNWSE: 29, platform.CursorResizeColumn: 30, platform.CursorResizeRow: 31,
	platform.CursorZoomIn: 33, platform.CursorZoomOut: 34,
}

// applyCursor shows w's cursor if the pointer is over it. Without
// cursor-shape-v1 the compositor keeps whatever cursor it shows.
func (d *Driver) applyCursor(w *Window) {
	if d.ptrFocus != w || d.pointer == 0 {
		return
	}
	shape, ok := cursorShapes[w.cursor]
	k := &w.cap
	switch {
	case k.held && k.kind == platform.PointerLock: // a locked pointer is hidden
		_ = d.c.send(d.pointer, 0, d.ptrSerial, uint32(0), 0, 0) // set_cursor
	case k.cursor != nil:
		_ = d.c.send(d.pointer, 0, d.ptrSerial, k.curSurface, k.hot.X, k.hot.Y) // set_cursor
	case !ok: // CursorNone: no cursor surface
		_ = d.c.send(d.pointer, 0, d.ptrSerial, uint32(0), 0, 0) // set_cursor
	case d.shapeDev != 0:
		_ = d.c.send(d.shapeDev, 1, d.ptrSerial, shape) // set_shape
	}
}
