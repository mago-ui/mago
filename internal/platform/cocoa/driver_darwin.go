package cocoa

import (
	"errors"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/ebitengine/purego/objc"

	"github.com/mago-ui/mago/internal/platform"
)

// Driver implements platform.Driver.
type Driver struct {
	q     *platform.Queue
	start time.Time

	mu       sync.Mutex
	calls    []func()
	running  bool
	stopped  bool                // Run is ending: no more calls
	windows  map[objc.ID]*Window // by view and by NSWindow
	settings platform.Settings
	refresh  time.Duration // the main screen's refresh interval
	vsync    chan struct{} // wakes the frame goroutine
	callWake chan struct{} // wakes a main thread waiting for a frame

	app      objc.ID // NSApp, main thread
	delegate objc.ID
	// lazy gives what WriteLazy promised; pasteboard types to MIME
	// types. Main thread.
	lazy      func(string) ([]byte, error)
	lazyTypes map[string]string
	provider  objc.ID // the MagoPasteboardProvider, made once
	// tap is the event tap (CFMachPort) that sends the system's
	// shortcuts to tapWin, made the first time a window asks. Main
	// thread.
	tap    uintptr
	tapWin *Window
}

var running atomic.Pointer[Driver]

// current returns the running driver, for the methods AppKit calls.
func current() *Driver { return running.Load() }

var (
	_ platform.Driver           = (*Driver)(nil)
	_ platform.IdleTimer        = (*Driver)(nil)
	_ platform.ClipboardWatcher = (*Driver)(nil)
	_ platform.URIOpener        = (*Driver)(nil)
	_ platform.AppMenu          = (*Driver)(nil)
)

var errNotRunning = errors.New("cocoa: the driver is not running")

// New makes the driver. One process has one.
func New() *Driver {
	return &Driver{
		q:        platform.NewQueue(),
		start:    time.Now(),
		windows:  map[objc.ID]*Window{},
		settings: platform.DefaultSettings,
		refresh:  time.Second / 60,
		vsync:    make(chan struct{}, 1),
		callWake: make(chan struct{}, 1),
	}
}

// Run runs the AppKit event loop on the main thread until main returns.
func (d *Driver) Run(main func()) error {
	if err := load(); err != nil {
		return err
	}
	if !isMainThread() {
		return errors.New("cocoa: Run must be called on the main thread, from the main function")
	}
	d.mu.Lock()
	if d.running {
		d.mu.Unlock()
		return errors.New("cocoa: Run called twice")
	}
	d.running = true
	d.mu.Unlock()
	if !running.CompareAndSwap(nil, d) {
		return errors.New("cocoa: another driver is running")
	}
	defer running.Store(nil)

	pool(func() {
		// The subclass passes Command key releases on (sendEvent:).
		d.app = class("MagoApplication").Send(sel("sharedApplication"))
		d.app.Send(sel("setActivationPolicy:"), 0) // regular: a Dock icon and a menu bar
		d.delegate = newObject("MagoAppDelegate")
		d.app.Send(sel("setDelegate:"), d.delegate)
		d.app.Send(sel("setMainMenu:"), d.mainMenu(nil))
		d.observeSettings()
		d.observeSession()
		d.mu.Lock()
		d.settings = readSettings()
		d.refresh = refreshInterval()
		d.mu.Unlock()
	})

	quit := make(chan struct{})
	go d.frames(quit)
	go d.watchPasteboard(quit)
	go func() {
		defer d.post(d.shutdown)
		main()
	}()
	d.app.Send(sel("run")) // until shutdown stops it
	close(quit)
	d.q.Close()
	return nil
}

// shutdown runs on the main thread after main returns.
func (d *Driver) shutdown() {
	d.mu.Lock()
	var ws []*Window
	for id, w := range d.windows {
		if id == w.view {
			ws = append(ws, w)
		}
	}
	d.stopped = true
	d.mu.Unlock()
	for _, w := range ws {
		w.destroy()
	}
	d.unobserve()
	d.app.Send(sel("stop:"), objc.ID(0))
	// stop: takes effect after the next event: send one.
	ev := class("NSEvent").Send(sel("otherEventWithType:location:modifierFlags:timestamp:windowNumber:context:subtype:data1:data2:"),
		uint(15), CGPoint{}, uint(0), 0.0, 0, objc.ID(0), int16(0), 0, 0) // NSEventTypeApplicationDefined
	d.app.Send(sel("postEvent:atStart:"), ev, true)
}

// post runs fn on the main thread, in order with other posts, and does
// not wait. It reports false if the driver is not running.
func (d *Driver) post(fn func()) bool {
	d.mu.Lock()
	if !d.running || d.stopped {
		d.mu.Unlock()
		return false
	}
	d.calls = append(d.calls, fn)
	d.mu.Unlock()
	dispatchAsyncF(dispatchMainQ, 0, runCallsFn)
	select {
	case d.callWake <- struct{}{}:
	default:
	}
	return true
}

// call runs fn on the main thread and waits for it.
func (d *Driver) call(fn func()) error {
	d.mu.Lock()
	ok := d.running && !d.stopped
	d.mu.Unlock()
	if !ok {
		return errNotRunning
	}
	if isMainThread() {
		fn()
		return nil
	}
	done := make(chan struct{})
	if !d.post(func() { defer close(done); fn() }) {
		return errNotRunning
	}
	<-done
	return nil
}

// runCalls runs the posted functions. Main thread only.
func (d *Driver) runCalls() {
	for {
		d.mu.Lock()
		calls := d.calls
		d.calls = nil
		d.mu.Unlock()
		if len(calls) == 0 {
			return
		}
		pool(func() {
			for _, fn := range calls {
				fn()
			}
		})
	}
}

// frames sends FrameEvents at the main screen's refresh rate while some
// window asks for one, and sleeps otherwise.
func (d *Driver) frames(quit chan struct{}) {
	next := time.Now()
	for {
		if !d.anyInvalid() {
			select {
			case <-d.vsync:
			case <-quit:
				return
			}
			continue // next stays: a window that asks again at once waits its turn
		}
		d.mu.Lock()
		interval := d.refresh
		d.mu.Unlock()
		if wait := time.Until(next); wait > 0 {
			select {
			case <-time.After(wait):
			case <-quit:
				return
			}
		}
		if next = next.Add(interval); next.Before(time.Now()) { // late: no catching up
			next = time.Now().Add(interval)
		}
		now := time.Since(d.start)
		d.mu.Lock()
		for id, w := range d.windows {
			if id != w.view {
				continue
			}
			w.mu.Lock()
			if w.invalid && !w.minimized && !w.closed {
				w.invalid = false
				d.q.Push(platform.FrameEvent{Window: w, Time: now})
			}
			w.mu.Unlock()
		}
		d.mu.Unlock()
	}
}

func (d *Driver) anyInvalid() bool {
	d.mu.Lock()
	defer d.mu.Unlock()
	for _, w := range d.windows {
		w.mu.Lock()
		inv := w.invalid && !w.minimized && !w.closed
		w.mu.Unlock()
		if inv {
			return true
		}
	}
	return false
}

func (d *Driver) wakeFrames() {
	select {
	case d.vsync <- struct{}{}:
	default:
	}
}

// window returns the window of a view or an NSWindow.
func (d *Driver) window(id objc.ID) *Window {
	d.mu.Lock()
	defer d.mu.Unlock()
	return d.windows[id]
}

// Events implements platform.Driver.
func (d *Driver) Events() <-chan platform.Event { return d.q.C() }

// Clipboard implements platform.Driver.
func (d *Driver) Clipboard() platform.Clipboard { return clipboard{d} }

// Dialogs implements platform.Driver.
func (d *Driver) Dialogs() platform.Dialogs { return dialogs{d} }

// Settings implements platform.Driver.
func (d *Driver) Settings() platform.Settings {
	d.mu.Lock()
	defer d.mu.Unlock()
	return d.settings
}

// OpenURI implements platform.URIOpener: links open in the application
// the user chose for them; a path without a scheme is a file.
func (d *Driver) OpenURI(uri string) error {
	var ok bool
	err := d.call(func() {
		var url objc.ID
		if strings.Contains(uri, ":") && !strings.HasPrefix(uri, "/") {
			url = class("NSURL").Send(sel("URLWithString:"), nsString(uri))
		} else {
			url = class("NSURL").Send(sel("fileURLWithPath:"), nsString(uri))
		}
		if url != 0 {
			ok = objc.Send[bool](class("NSWorkspace").Send(sel("sharedWorkspace")), sel("openURL:"), url)
		}
	})
	if err == nil && !ok {
		err = errors.New("cocoa: no application opens " + uri)
	}
	return err
}

// refreshSettings rereads the settings after the system announced a
// change, and reports one. Main thread.
func (d *Driver) refreshSettings() {
	s := readSettings()
	d.mu.Lock()
	changed := s != d.settings
	d.settings = s
	d.refresh = refreshInterval()
	d.mu.Unlock()
	if changed {
		d.q.Push(platform.SettingsEvent{Settings: s})
	}
}

// observeSettings asks for the notifications after which the settings
// may have changed: the accent color, and the reduce motion option.
// The appearance (dark mode) comes to the views. Main thread.
func (d *Driver) observeSettings() {
	center := class("NSNotificationCenter").Send(sel("defaultCenter"))
	for _, n := range []string{"NSSystemColorsDidChangeNotification", "NSApplicationDidChangeScreenParametersNotification"} {
		center.Send(sel("addObserver:selector:name:object:"), d.delegate, sel("settingsChanged:"), nsString(n), objc.ID(0))
	}
	ws := class("NSWorkspace").Send(sel("sharedWorkspace")).Send(sel("notificationCenter"))
	ws.Send(sel("addObserver:selector:name:object:"), d.delegate, sel("settingsChanged:"),
		nsString("NSWorkspaceAccessibilityDisplayOptionsDidChangeNotification"), objc.ID(0))
}

// sessionNotifications are the notifications of a change to the
// session, which the delegate's sessionChanged: hears: NSWorkspace's
// sleep and wake, and the screen lock, which only the distributed center
// tells.
var sessionNotifications = []struct {
	name        string
	change      platform.SessionChange
	distributed bool
}{
	{"NSWorkspaceWillSleepNotification", platform.SessionSleep, false},
	{"NSWorkspaceDidWakeNotification", platform.SessionWake, false},
	{"com.apple.screenIsLocked", platform.SessionLock, true},
	{"com.apple.screenIsUnlocked", platform.SessionUnlock, true},
}

// observeSession asks for the notifications of sessionNotifications.
// Main thread.
func (d *Driver) observeSession() {
	ws := class("NSWorkspace").Send(sel("sharedWorkspace")).Send(sel("notificationCenter"))
	dist := class("NSDistributedNotificationCenter").Send(sel("defaultCenter"))
	for _, n := range sessionNotifications {
		center := ws
		if n.distributed {
			center = dist
		}
		center.Send(sel("addObserver:selector:name:object:"), d.delegate, sel("sessionChanged:"), nsString(n.name), objc.ID(0))
	}
}

// unobserve stops the notifications of observeSettings and
// observeSession: a driver run again would get them twice, once by the
// delegate of each run. Main thread.
func (d *Driver) unobserve() {
	for _, c := range []objc.ID{
		class("NSNotificationCenter").Send(sel("defaultCenter")),
		class("NSWorkspace").Send(sel("sharedWorkspace")).Send(sel("notificationCenter")),
		class("NSDistributedNotificationCenter").Send(sel("defaultCenter")),
	} {
		c.Send(sel("removeObserver:"), d.delegate)
	}
}

// IdleTime implements platform.IdleTimer: the seconds since the last
// input event of the session, from CoreGraphics.
func (d *Driver) IdleTime() (time.Duration, bool) {
	if cgEventSourceSecondsSinceLastEventType == nil {
		return 0, false
	}
	// kCGEventSourceStateCombinedSessionState, kCGAnyInputEventType.
	s := cgEventSourceSecondsSinceLastEventType(0, ^uint32(0))
	if s < 0 {
		return 0, false
	}
	return time.Duration(s * float64(time.Second)), true
}

// readSettings reads the system settings. Main thread.
func readSettings() platform.Settings {
	s := platform.DefaultSettings
	app := class("NSApplication").Send(sel("sharedApplication"))
	if objc.Send[bool](app, sel("respondsToSelector:"), sel("effectiveAppearance")) {
		name := goString(app.Send(sel("effectiveAppearance")).Send(sel("name")))
		s.ColorScheme = platform.SchemeLight
		if strings.Contains(name, "Dark") {
			s.ColorScheme = platform.SchemeDark
		}
	}
	nsColor := class("NSColor")
	if objc.Send[bool](nsColor, sel("respondsToSelector:"), sel("controlAccentColor")) {
		c := nsColor.Send(sel("controlAccentColor")).Send(sel("colorUsingColorSpace:"),
			class("NSColorSpace").Send(sel("sRGBColorSpace")))
		if c != 0 {
			f := func(name string) uint8 {
				v := objc.Send[float64](c, sel(name))
				return uint8(min(max(v, 0), 1)*255 + 0.5)
			}
			s.Accent.R, s.Accent.G, s.Accent.B, s.Accent.A = f("redComponent"), f("greenComponent"), f("blueComponent"), 255
			s.HasAccent = true
		}
	}
	s.FontSize = float32(objc.Send[float64](class("NSFont"), sel("systemFontSize")))
	if dc := objc.Send[float64](class("NSEvent"), sel("doubleClickInterval")); dc > 0 {
		s.DoubleClick = time.Duration(dc * float64(time.Second))
	}
	ws := class("NSWorkspace").Send(sel("sharedWorkspace"))
	s.ReduceMotion = objc.Send[bool](ws, sel("accessibilityDisplayShouldReduceMotion"))
	return s
}

// refreshInterval is the refresh interval of the main screen.
func refreshInterval() time.Duration {
	screen := class("NSScreen").Send(sel("mainScreen"))
	if screen == 0 || !objc.Send[bool](screen, sel("respondsToSelector:"), sel("maximumFramesPerSecond")) {
		return time.Second / 60
	}
	fps := objc.Send[int](screen, sel("maximumFramesPerSecond"))
	if fps < 24 {
		fps = 60
	}
	return time.Second / time.Duration(fps)
}
