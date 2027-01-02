package win32

import (
	"errors"
	"fmt"
	"runtime"
	"sync"
	"sync/atomic"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"

	"github.com/mago-ui/mago/internal/platform"
)

// Driver implements platform.Driver.
type Driver struct {
	q     *platform.Queue
	start time.Time

	mu       sync.Mutex
	calls    []func()
	running  bool
	stopped  bool // Run is ending: no more calls
	tid      uint32
	instance windows.Handle
	msgHwnd  uintptr // message-only window that runs calls
	// powerNotify is the registration for sleep and wake; window thread.
	powerNotify uintptr
	// clipWatch is set once the message window listens to the
	// clipboard; lazy is what WriteLazy promised. Window thread.
	clipWatch atomic.Bool
	lazy      *lazyData
	windows   map[uintptr]*Window
	creating  *Window // window inside CreateWindowExW, not in windows yet
	ole       bool    // OLE started on the window thread: drag and drop
	// The system's drag image helper (IDropTargetHelper), window thread
	// only.
	helper      uintptr
	helperTried bool
	settings    platform.Settings
	vsync       chan struct{} // wakes the frame goroutine
	callWake    chan struct{} // wakes a window thread waiting for a frame
	hook        uintptr       // the low-level keyboard hook, on the window thread
}

// The window class is registered once per process; its procedure goes to
// the running driver.
var (
	classOnce sync.Once
	classErr  error
	className *uint16
	current   struct {
		sync.Mutex
		d *Driver
	}
)

func registerClass(instance windows.Handle) error {
	classOnce.Do(func() {
		className, _ = windows.UTF16PtrFromString("MagoWindow")
		arrow, _, _ := procLoadCursorW.Call(0, idcArrow)
		wc := wndClassEx{wndProc: windows.NewCallback(classProc), instance: instance, cursor: arrow, className: className}
		wc.size = uint32(unsafe.Sizeof(wc))
		if r, _, err := procRegisterClassExW.Call(uintptr(unsafe.Pointer(&wc))); r == 0 {
			classErr = fmt.Errorf("win32: RegisterClassExW: %w", err)
		}
	})
	return classErr
}

func classProc(hwnd, message, wParam, lParam uintptr) uintptr {
	current.Lock()
	d := current.d
	current.Unlock()
	if d == nil {
		r, _, _ := procDefWindowProcW.Call(hwnd, message, wParam, lParam)
		return r
	}
	return d.windowProc(hwnd, message, wParam, lParam)
}

var _ platform.Driver = (*Driver)(nil)

var errNotRunning = errors.New("win32: the driver is not running")

// New makes the driver. One process has one.
func New() *Driver {
	return &Driver{
		q:        platform.NewQueue(),
		start:    time.Now(),
		windows:  map[uintptr]*Window{},
		vsync:    make(chan struct{}, 1),
		callWake: make(chan struct{}, 1),
		settings: platform.DefaultSettings,
	}
}

// Run pumps window messages on the calling goroutine until main returns.
func (d *Driver) Run(main func()) error {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	d.mu.Lock()
	if d.running {
		d.mu.Unlock()
		return errors.New("win32: Run called twice")
	}
	d.running = true
	d.tid = windows.GetCurrentThreadId()
	d.mu.Unlock()

	// Fails harmlessly before Windows 10 1703: windows are then scaled by
	// the system.
	if procSetProcessDpiAwarenessContext.Find() == nil {
		procSetProcessDpiAwarenessContext.Call(dpiAwarenessPerMonitorV2)
	}
	if err := windows.GetModuleHandleEx(0, nil, &d.instance); err != nil {
		return fmt.Errorf("win32: GetModuleHandleEx: %w", err)
	}
	d.ole = startOLE()
	if d.ole {
		defer func() {
			comRelease(d.helper)
			procOleUninitialize.Call()
		}()
	}
	if err := registerClass(d.instance); err != nil {
		return err
	}
	current.Lock()
	if current.d != nil {
		current.Unlock()
		return errors.New("win32: another driver is running")
	}
	current.d = d
	current.Unlock()
	defer func() {
		current.Lock()
		current.d = nil
		current.Unlock()
	}()
	hwnd, _, err := procCreateWindowExW.Call(0, uintptr(unsafe.Pointer(className)), 0, 0, 0, 0, 0, 0,
		hwndMessage, 0, uintptr(d.instance), 0)
	if hwnd == 0 {
		return fmt.Errorf("win32: message window: %w", err)
	}
	d.mu.Lock()
	d.msgHwnd = hwnd
	d.settings = readSettings()
	d.mu.Unlock()
	d.watchSession(hwnd)
	d.watchClipboard(hwnd)

	quit := make(chan struct{})
	go d.frames(quit)
	go func() {
		defer func() {
			d.post(d.shutdown)
		}()
		main()
	}()

	var m msg
	for {
		r, _, _ := procGetMessageW.Call(uintptr(unsafe.Pointer(&m)), 0, 0, 0)
		if int32(r) <= 0 { // WM_QUIT or an error
			break
		}
		procTranslateMessage.Call(uintptr(unsafe.Pointer(&m)))
		procDispatchMessageW.Call(uintptr(unsafe.Pointer(&m)))
	}
	close(quit)
	d.q.Close()
	return nil
}

// shutdown runs on the window thread after main returns.
func (d *Driver) shutdown() {
	d.mu.Lock()
	ws := make([]*Window, 0, len(d.windows))
	for _, w := range d.windows {
		ws = append(ws, w)
	}
	d.stopped = true
	d.mu.Unlock()
	for _, w := range ws {
		w.destroy()
	}
	d.unwatchSession()
	procDestroyWindow.Call(d.msgHwnd)
	procPostQuitMessage.Call(0)
}

// post runs fn on the window thread, in order with other posts, and does
// not wait. It reports false if the driver is not running.
func (d *Driver) post(fn func()) bool {
	d.mu.Lock()
	if !d.running || d.stopped || d.msgHwnd == 0 {
		d.mu.Unlock()
		return false
	}
	d.calls = append(d.calls, fn)
	hwnd := d.msgHwnd
	d.mu.Unlock()
	procPostMessageW.Call(hwnd, wmApp, 0, 0)
	select {
	case d.callWake <- struct{}{}:
	default:
	}
	return true
}

// call runs fn on the window thread and waits for it.
func (d *Driver) call(fn func()) error {
	if d.onWindowThread() {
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

func (d *Driver) onWindowThread() bool {
	d.mu.Lock()
	defer d.mu.Unlock()
	return d.running && windows.GetCurrentThreadId() == d.tid
}

// runCalls runs the posted functions. Window thread only.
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

// frames sends FrameEvents at the compositor's pace: DwmFlush returns
// after the next composition (vsync). It sleeps while no window asks.
func (d *Driver) frames(quit chan struct{}) {
	const interval = time.Second / 60
	last := time.Now()
	for {
		if !d.anyInvalid() {
			select {
			case <-d.vsync:
			case <-quit:
				return
			}
			continue
		}
		if hr, _, _ := procDwmFlush.Call(); hr != 0 { // no composition (old RDP): a plain timer
			time.Sleep(interval)
		}
		// DwmFlush may return at once when nothing on screen changes;
		// keep at most one frame per refresh.
		if dt := time.Since(last); dt < interval/4 {
			time.Sleep(interval - dt)
		}
		last = time.Now()
		now := time.Since(d.start)
		d.mu.Lock()
		for _, w := range d.windows {
			w.mu.Lock()
			if w.invalid && !w.minimized && !w.closed {
				w.invalid = false
				d.q.Push(platform.FrameEvent{Window: w, Time: now})
			}
			w.mu.Unlock()
		}
		d.mu.Unlock()
		select {
		case <-quit:
			return
		default:
		}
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

// Events implements platform.Driver.
func (d *Driver) Events() <-chan platform.Event { return d.q.C() }

// Clipboard implements platform.Driver.
func (d *Driver) Clipboard() platform.Clipboard { return clipboard{d} }

// Dialogs implements platform.Driver. System dialogs are not done yet:
// every call returns errors.ErrUnsupported.
func (d *Driver) Dialogs() platform.Dialogs { return dialogs{d} }

// Settings implements platform.Driver.
func (d *Driver) Settings() platform.Settings {
	d.mu.Lock()
	defer d.mu.Unlock()
	return d.settings
}

// refreshSettings rereads the settings after WM_SETTINGCHANGE and similar
// broadcasts, and reports a change.
func (d *Driver) refreshSettings() {
	s := readSettings()
	d.mu.Lock()
	changed := s != d.settings
	d.settings = s
	ws := make([]*Window, 0, len(d.windows))
	for _, w := range d.windows {
		ws = append(ws, w)
	}
	d.mu.Unlock()
	if changed {
		for _, w := range ws {
			w.setDarkTitleBar(s.ColorScheme == platform.SchemeDark)
		}
		d.q.Push(platform.SettingsEvent{Settings: s})
	}
}

// windowProc is the window procedure of every Mago window and the message
// window.
func (d *Driver) windowProc(hwnd, message, wParam, lParam uintptr) uintptr {
	d.mu.Lock()
	w := d.windows[hwnd]
	if w == nil && d.creating != nil {
		w = d.creating
		w.hwnd = hwnd
		d.windows[hwnd] = w
		d.creating = nil
	}
	isMsgWindow := hwnd == d.msgHwnd
	d.mu.Unlock()
	if isMsgWindow && message == wmApp {
		d.runCalls()
		return 0
	}
	if isMsgWindow {
		if r, ok := d.sessionMessage(uint32(message), wParam); ok {
			return r
		}
		if d.clipboardMessage(uint32(message), wParam) {
			return 0
		}
	}
	if w != nil {
		if r, ok := w.handle(uint32(message), wParam, lParam); ok {
			return r
		}
	}
	r, _, _ := procDefWindowProcW.Call(hwnd, message, wParam, lParam)
	return r
}
