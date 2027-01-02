package x11

import (
	"errors"
	"fmt"
	"log"
	"net"
	"os"
	"path/filepath"
	"sync"
	"time"

	"github.com/jezek/xgb"
	"github.com/jezek/xgb/render"
	"github.com/jezek/xgb/screensaver"
	"github.com/jezek/xgb/xfixes"
	"github.com/jezek/xgb/xproto"

	"github.com/mago-ui/mago/internal/platform"
	"github.com/mago-ui/mago/internal/platform/imdbus"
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
	session  *portal.SessionWatcher // nil without a bus
	saver    bool                   // the server has the screen saver extension
	xfixes   bool                   // the server tells of new clipboard owners

	// c is safe for concurrent use; the rest belongs to the loop
	// goroutine, except what Window methods read under their locks.
	c      *xgb.Conn
	screen *xproto.ScreenInfo
	maxReq int // the largest request in bytes
	atoms  map[string]xproto.Atom
	appID  string

	windows map[xproto.Window]*Window
	helper  xproto.Window // an unmapped window for selections
	km      *keymap
	compose *xkb.ComposeState
	scale   float64 // from Xft.dpi
	focus   *Window
	rootX   int16 // where the pointer was last on the screen
	rootY   int16
	time    xproto.Timestamp // of the last input event

	cursorFont xproto.Font
	argb       render.Pictformat // for cursors of images; 0 until one is made
	cursors    map[platform.Cursor]xproto.Cursor

	im       imdbus.Context // the input method; nil if none
	imEvents <-chan imdbus.Event
	imWin    *Window // the window whose field has the input method's focus

	in  *dndIn  // a drag over the windows
	out *dndOut // a drag the application started

	clip    clipOwner
	primary clipOwner
	reads   map[xproto.Atom]*selRead // selection reads by property
	desktop *portal.Desktop          // nil without a session bus
}

var (
	_ platform.Driver    = (*Driver)(nil)
	_ platform.URIOpener = (*Driver)(nil)
	_ platform.IdleTimer = (*Driver)(nil)
)

// IdleTime implements platform.IdleTimer: the screen saver extension's
// time since the last input, or the desktop's on the session bus.
func (d *Driver) IdleTime() (time.Duration, bool) {
	d.mu.Lock()
	saver, sw, stopped := d.saver, d.session, d.stopped
	d.mu.Unlock()
	if saver && !stopped {
		if r, err := screensaver.QueryInfo(d.c, xproto.Drawable(d.screen.Root)).Reply(); err == nil {
			return time.Duration(r.MsSinceUserInput) * time.Millisecond, true
		}
	}
	if sw != nil {
		return sw.IdleTime()
	}
	return 0, false
}

var errNotRunning = errors.New("x11: the driver is not running")

// New makes the driver. Run connects to the X server.
func New() *Driver {
	return &Driver{
		q:        platform.NewQueue(),
		start:    time.Now(),
		settings: platform.DefaultSettings,
		wake:     make(chan struct{}, 1),
		windows:  map[xproto.Window]*Window{},
		cursors:  map[platform.Cursor]xproto.Cursor{},
		reads:    map[xproto.Atom]*selRead{},
		scale:    1,
		appID:    filepath.Base(os.Args[0]),
	}
}

// Available reports whether an X server is there to connect to.
func Available() bool { return os.Getenv("DISPLAY") != "" }

// The atoms the driver uses.
var atomNames = []string{
	"WM_PROTOCOLS", "WM_DELETE_WINDOW", "WM_CHANGE_STATE", "UTF8_STRING", "_NET_WM_NAME", "_NET_WM_PID",
	"_NET_WM_PING", "_NET_WM_ICON", "_NET_WM_STATE", "_NET_WM_STATE_MAXIMIZED_VERT",
	"_NET_WM_STATE_MAXIMIZED_HORZ", "_NET_WM_STATE_FULLSCREEN", "_NET_WM_STATE_HIDDEN",
	"_NET_WM_WINDOW_TYPE", "_NET_WM_WINDOW_TYPE_NORMAL", "_NET_WM_MOVERESIZE", "_MOTIF_WM_HINTS",
	"_GTK_SHOW_WINDOW_MENU", "CLIPBOARD", "TARGETS", "INCR", "TEXT", "text/plain;charset=utf-8",
	"image/png", "MAGO_SELECTION", "MAGO_DND", "PRIMARY", "MAGO_PRIMARY",
	"XdndAware", "XdndEnter", "XdndPosition", "XdndStatus", "XdndLeave", "XdndDrop", "XdndFinished",
	"XdndSelection", "XdndTypeList", "XdndActionCopy", "XdndActionMove", "XdndActionLink", "XdndActionAsk",
	"XdndActionPrivate", "text/uri-list", "text/plain", "x-special/gnome-copied-files",
	"x-kde-passwordManagerHint",
}

// Run connects, runs main on a new goroutine and handles events until
// main returns.
func (d *Driver) Run(main func()) error {
	d.mu.Lock()
	if d.running {
		d.mu.Unlock()
		return errors.New("x11: Run called twice")
	}
	d.running = true
	d.mu.Unlock()

	xgb.Logger = log.New(discard{}, "", 0) // X errors come back to the requests that check them
	c, err := connect()
	if err != nil {
		return fmt.Errorf("x11: connect: %w", err)
	}
	defer c.Close()
	d.c = c
	if err := d.setup(); err != nil {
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
	if screensaver.Init(c) == nil {
		d.mu.Lock()
		d.saver = true
		d.mu.Unlock()
	}
	if dt, err := portal.NewDesktop(); err == nil {
		d.desktop = dt
		defer func() { _ = dt.Close() }()
	}
	if t, _, err := xkb.LoadCompose(xkb.ComposeEnv{}); err == nil {
		d.compose = t.NewState()
	}
	d.openIM()
	defer d.closeIM()

	events := make(chan xgb.Event, 1024)
	closed := make(chan error, 1)
	go func() {
		for {
			ev, xerr := c.WaitForEvent()
			switch {
			case ev == nil && xerr == nil:
				closed <- errors.New("x11: the connection to the X server closed")
				return
			case ev != nil:
				events <- ev
			}
		}
	}()

	mainDone := make(chan struct{})
	go func() {
		defer close(mainDone)
		main()
	}()
	var ticker *time.Ticker
	for {
		var tick <-chan time.Time
		if ticker != nil {
			tick = ticker.C
		}
		select {
		case ev := <-events:
			d.event(ev)
		case <-d.wake:
			d.runCalls()
		case e, ok := <-d.imEvents:
			if !ok { // the input method went away
				d.imEvents, d.im, d.imWin = nil, nil, nil
				break
			}
			d.imEvent(e)
		case <-tick:
			d.frames()
		case err := <-closed:
			d.fail(err)
			closed = nil
		case <-mainDone:
			if ticker != nil {
				ticker.Stop()
			}
			d.shutdown()
			d.mu.Lock()
			err := d.fatal
			d.mu.Unlock()
			return err
		}
		switch invalid := d.anyInvalid(); {
		case invalid && ticker == nil:
			ticker = time.NewTicker(time.Second / 60)
		case !invalid && ticker != nil:
			ticker.Stop()
			ticker = nil
		}
	}
}

// connect connects to DISPLAY. A local server is also tried on its
// abstract socket, which sandboxes without /tmp/.X11-unix still reach.
func connect() (*xgb.Conn, error) {
	c, err := xgb.NewConn()
	if err == nil {
		return c, nil
	}
	num, ok := displayNumber(os.Getenv("DISPLAY"))
	if !ok {
		return nil, err
	}
	nc, derr := net.Dial("unix", "@/tmp/.X11-unix/X"+num)
	if derr != nil {
		return nil, err
	}
	host, _ := os.Hostname()
	if cookie := xauthCookie(readXauth(), num, host); cookie != "" {
		return xgb.NewConnNetWithCookieHex(nc, cookie)
	}
	return xgb.NewConnNet(nc)
}

type discard struct{}

func (discard) Write(p []byte) (int, error) { return len(p), nil }

// setup reads what the driver needs from the server.
func (d *Driver) setup() error {
	c := d.c
	setup := xproto.Setup(c)
	d.screen = setup.DefaultScreen(c)
	if setup.ImageByteOrder != xproto.ImageOrderLSBFirst || !hasZPixmap32(setup, d.screen.RootDepth) {
		return fmt.Errorf("x11: the screen (depth %d, byte order %d) does not take 32-bit little-endian pixels",
			d.screen.RootDepth, setup.ImageByteOrder)
	}
	d.maxReq = int(setup.MaximumRequestLength) * 4
	d.atoms = map[string]xproto.Atom{}
	cookies := make([]xproto.InternAtomCookie, len(atomNames))
	for i, n := range atomNames {
		cookies[i] = xproto.InternAtom(c, false, uint16(len(n)), n)
	}
	for i, n := range atomNames {
		r, err := cookies[i].Reply()
		if err != nil {
			return fmt.Errorf("x11: atom %s: %w", n, err)
		}
		d.atoms[n] = r.Atom
	}
	useXKB(c)
	d.loadKeymap()
	d.scale = xftScale(c, d.screen.Root)
	// The root's properties: Xft.dpi changes with the display scale.
	xproto.ChangeWindowAttributes(c, d.screen.Root, xproto.CwEventMask, []uint32{xproto.EventMaskPropertyChange})

	id, err := xproto.NewWindowId(c)
	if err != nil {
		return err
	}
	if err := xproto.CreateWindowChecked(c, 0, id, d.screen.Root, -10, -10, 1, 1, 0, xproto.WindowClassInputOnly,
		0, xproto.CwEventMask, []uint32{xproto.EventMaskPropertyChange}).Check(); err != nil {
		return fmt.Errorf("x11: selection window: %w", err)
	}
	d.helper = id
	d.watchClipboard()
	return nil
}

// useXKB tells the server the client knows XKB: events then carry the
// keyboard group in their state, and auto-repeat sends no releases
// between presses.
func useXKB(c *xgb.Conn) {
	ext, err := xproto.QueryExtension(c, 9, "XKEYBOARD").Reply()
	if err != nil || !ext.Present {
		return
	}
	op := ext.MajorOpcode
	use := make([]byte, 8)
	use[0], use[1] = op, 0 // XkbUseExtension
	xgb.Put16(use[2:], 2)
	xgb.Put16(use[4:], 1) // version 1.0
	ck := c.NewCookie(true, true)
	c.NewRequest(use, ck)
	if r, err := ck.Reply(); err != nil || len(r) < 2 || r[1] == 0 {
		return
	}
	flags := make([]byte, 28)
	flags[0], flags[1] = op, 21 // XkbPerClientFlags
	xgb.Put16(flags[2:], 7)
	xgb.Put16(flags[4:], 0x100) // XkbUseCoreKbd
	xgb.Put32(flags[8:], 1)     // change: XkbPCF_DetectableAutoRepeat
	xgb.Put32(flags[12:], 1)    // value
	ck = c.NewCookie(true, true)
	c.NewRequest(flags, ck)
	_, _ = ck.Reply()
}

// loadKeymap reads the core keyboard mapping and the modifier mapping.
func (d *Driver) loadKeymap() {
	setup := xproto.Setup(d.c)
	first, count := setup.MinKeycode, int(setup.MaxKeycode)-int(setup.MinKeycode)+1
	r, err := xproto.GetKeyboardMapping(d.c, first, byte(count)).Reply()
	if err != nil {
		return
	}
	k := &keymap{first: byte(first), per: int(r.KeysymsPerKeycode)}
	k.syms = make([]uint32, len(r.Keysyms))
	for i, s := range r.Keysyms {
		k.syms[i] = uint32(s)
	}
	if m, err := xproto.GetModifierMapping(d.c).Reply(); err == nil {
		codes := make([]byte, len(m.Keycodes))
		for i, kc := range m.Keycodes {
			codes[i] = byte(kc)
		}
		k.setModifiers(codes, int(m.KeycodesPerModifier))
	} else {
		k.setModifiers(nil, 0)
	}
	d.km = k
}

func hasZPixmap32(setup *xproto.SetupInfo, depth byte) bool {
	for _, f := range setup.PixmapFormats {
		if f.Depth == depth && f.BitsPerPixel == 32 {
			return true
		}
	}
	return false
}

// xftScale reads Xft.dpi from the RESOURCE_MANAGER property: the de
// facto display scale on X11 (GNOME, KDE and XWayland set it).
func xftScale(c *xgb.Conn, root xproto.Window) float64 {
	r, err := xproto.GetProperty(c, false, root, xproto.AtomResourceManager, xproto.AtomString, 0, 1<<16).Reply()
	if err != nil {
		return 1
	}
	return parseXftScale(string(r.Value))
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
	for _, fn := range calls { // unblock waiting callers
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
	d.c.Sync()
	d.q.Close()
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
	d.poke()
	return true
}

// poke wakes the loop goroutine.
func (d *Driver) poke() {
	select {
	case d.wake <- struct{}{}:
	default:
	}
}

// call runs fn on the loop goroutine and waits for it. If the driver
// stops first, fn still runs so callers do not hang.
func (d *Driver) call(fn func()) error {
	done := make(chan struct{})
	if !d.post(func() { defer close(done); fn() }) {
		return errNotRunning
	}
	<-done
	d.mu.Lock()
	defer d.mu.Unlock()
	return d.fatal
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

// frames sends a FrameEvent to every window that asked and is shown.
func (d *Driver) frames() {
	now := d.now()
	for _, w := range d.windows {
		w.mu.Lock()
		if w.invalid && !w.iconic && !w.closed {
			w.invalid = false
			d.q.Push(platform.FrameEvent{Window: w, Time: now})
		}
		w.mu.Unlock()
	}
}

func (d *Driver) anyInvalid() bool {
	for _, w := range d.windows {
		w.mu.Lock()
		inv := w.invalid && !w.iconic && !w.closed
		w.mu.Unlock()
		if inv {
			return true
		}
	}
	return false
}

// Events implements platform.Driver.
func (d *Driver) Events() <-chan platform.Event { return d.q.C() }

// Clipboard implements platform.Driver.
func (d *Driver) Clipboard() platform.Clipboard { return clipboard{d: d} }

// PrimarySelection implements platform.PrimarySelectioner.
func (d *Driver) PrimarySelection() platform.Clipboard { return clipboard{d: d, primary: true} }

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

// Events of the server, on the loop goroutine.

func (d *Driver) event(ev xgb.Event) {
	switch e := ev.(type) {
	case xproto.KeyPressEvent:
		d.time = e.Time
		if w := d.windows[e.Event]; w != nil {
			w.key(byte(e.Detail), e.State, true)
		}
	case xproto.KeyReleaseEvent:
		d.time = e.Time
		if w := d.windows[e.Event]; w != nil {
			w.key(byte(e.Detail), e.State, false)
		}
	case xproto.ButtonPressEvent:
		d.time, d.rootX, d.rootY = e.Time, e.RootX, e.RootY
		if w := d.windows[e.Event]; w != nil {
			w.button(e.Detail, e.State, e.EventX, e.EventY, true)
		}
	case xproto.ButtonReleaseEvent:
		d.time, d.rootX, d.rootY = e.Time, e.RootX, e.RootY
		if d.out != nil && !d.out.dropped {
			if e.Detail == 1 {
				d.dragRelease()
			}
			return
		}
		if w := d.windows[e.Event]; w != nil {
			w.button(e.Detail, e.State, e.EventX, e.EventY, false)
		}
	case xproto.MotionNotifyEvent:
		d.rootX, d.rootY = e.RootX, e.RootY
		if d.out != nil { // the drag out takes the pointer
			d.time = e.Time
			d.dragMotion(e.RootX, e.RootY)
			return
		}
		if w := d.windows[e.Event]; w != nil {
			w.motion(platform.PointerMove, e.State, e.EventX, e.EventY)
		}
	case xproto.EnterNotifyEvent:
		d.rootX, d.rootY = e.RootX, e.RootY
		if w := d.windows[e.Event]; w != nil && e.Detail != xproto.NotifyDetailInferior {
			w.motion(platform.PointerEnter, e.State, e.EventX, e.EventY)
		}
	case xproto.LeaveNotifyEvent:
		if w := d.windows[e.Event]; w != nil && e.Detail != xproto.NotifyDetailInferior && e.Mode == xproto.NotifyModeNormal {
			w.motion(platform.PointerLeave, e.State, e.EventX, e.EventY)
		}
	case xproto.FocusInEvent:
		if w := d.windows[e.Event]; w != nil && e.Detail != xproto.NotifyDetailPointer && !grabMode(e.Mode) {
			w.focused(true)
		}
	case xproto.FocusOutEvent:
		if w := d.windows[e.Event]; w != nil && e.Detail != xproto.NotifyDetailPointer && !grabMode(e.Mode) {
			w.focused(false)
		}
	case xproto.ConfigureNotifyEvent:
		if w := d.windows[e.Window]; w != nil {
			w.resized(int(e.Width), int(e.Height))
		}
	case xproto.MapNotifyEvent:
		if w := d.windows[e.Window]; w != nil {
			w.setMapped(true)
		}
	case xproto.UnmapNotifyEvent:
		if w := d.windows[e.Window]; w != nil {
			w.setMapped(false)
		}
	case xproto.ExposeEvent:
		if w := d.windows[e.Window]; w != nil {
			w.expose(int(e.X), int(e.Y), int(e.Width), int(e.Height))
		}
	case xproto.PropertyNotifyEvent:
		switch {
		case e.Window == d.screen.Root && e.Atom == xproto.AtomResourceManager:
			if s := xftScale(d.c, d.screen.Root); s != d.scale {
				d.scale = s
				for _, w := range d.windows {
					w.configure()
				}
			}
		case e.Window == d.helper:
			d.selectionProperty(e)
		default:
			if w := d.windows[e.Window]; w != nil && e.Atom == d.atoms["_NET_WM_STATE"] {
				w.readState()
			}
		}
	case xproto.ClientMessageEvent:
		d.clientMessage(e)
	case xproto.SelectionRequestEvent:
		d.selectionRequest(e)
	case xproto.SelectionNotifyEvent:
		d.selectionNotify(e)
	case xfixes.SelectionNotifyEvent:
		if e.Selection == d.atoms["CLIPBOARD"] {
			d.q.Push(platform.ClipboardEvent{})
		}
	case xproto.SelectionClearEvent:
		if e.Selection == d.atoms["CLIPBOARD"] || e.Selection == d.atoms["PRIMARY"] {
			*d.owned(e.Selection) = clipOwner{}
		}
	case xproto.MappingNotifyEvent:
		if e.Request == xproto.MappingKeyboard || e.Request == xproto.MappingModifier {
			d.loadKeymap()
		}
	}
}

func (d *Driver) clientMessage(e xproto.ClientMessageEvent) {
	if e.Format == 32 && d.xdnd(e) {
		return
	}
	w := d.windows[e.Window]
	if w == nil || e.Type != d.atoms["WM_PROTOCOLS"] || e.Format != 32 {
		return
	}
	switch xproto.Atom(e.Data.Data32[0]) {
	case d.atoms["WM_DELETE_WINDOW"]:
		d.q.Push(platform.CloseRequestEvent{Window: w})
	case d.atoms["_NET_WM_PING"]: // the window manager checks we are alive
		e.Window = d.screen.Root
		xproto.SendEvent(d.c, false, d.screen.Root,
			xproto.EventMaskSubstructureNotify|xproto.EventMaskSubstructureRedirect, string(e.Bytes()))
	}
}

// sendToRoot sends a client message about w to the window manager.
func (d *Driver) sendToRoot(w xproto.Window, typ xproto.Atom, data ...uint32) {
	var d32 [5]uint32
	copy(d32[:], data)
	ev := xproto.ClientMessageEvent{Format: 32, Window: w, Type: typ, Data: xproto.ClientMessageDataUnionData32New(d32[:])}
	xproto.SendEvent(d.c, false, d.screen.Root,
		xproto.EventMaskSubstructureNotify|xproto.EventMaskSubstructureRedirect, string(ev.Bytes()))
}

// readXauth reads the user's Xauthority file.
func readXauth() []byte {
	path := os.Getenv("XAUTHORITY")
	if path == "" {
		home, _ := os.UserHomeDir()
		path = home + "/.Xauthority"
	}
	b, _ := os.ReadFile(path)
	return b
}

// grabMode reports focus events a grab makes as it starts or ends: the
// focus stays where it was. A focus moved during a grab comes with
// NotifyModeWhileGrabbed and counts.
func grabMode(mode byte) bool {
	return mode == xproto.NotifyModeGrab || mode == xproto.NotifyModeUngrab
}
