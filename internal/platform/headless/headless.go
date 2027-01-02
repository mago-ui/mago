// Package headless is a platform driver without a screen, for tests and CI.
//
// Windows draw into memory buffers that behave like an OS swap chain
// (several buffers, stale regions between them). The test drives everything
// an OS would: input (with a US keyboard layout), resizes and scale changes,
// focus, frame timing on a virtual clock, settings, the clipboard and
// dialogs. Events go out through the same Driver.Events channel as on a real
// OS; Drain collects them without waiting.
package headless

import (
	"errors"
	"image"
	"math"
	"slices"
	"sync"
	"time"

	"github.com/mago-ui/mago/internal/platform"
)

// Config sets up a driver. Zero values pick the defaults.
type Config struct {
	Scale         float32            // scale of new windows; default 1
	Buffers       int                // buffers per swap chain; default 2
	FrameInterval time.Duration      // Tick step; default 1/60 s
	Settings      *platform.Settings // default platform.DefaultSettings
	// MenuBar plays a system with a menu bar of its own (macOS): the
	// driver takes the application's menu (platform.AppMenu).
	MenuBar bool
	// ClientDecorations plays a compositor that draws no window frames
	// (GNOME): every window is ConfigEvent.ClientDecorated.
	ClientDecorations bool
}

// Driver implements platform.Driver.
type Driver struct {
	mu       sync.Mutex
	cfg      Config
	q        *platform.Queue
	clock    time.Duration
	windows  []*Window
	settings platform.Settings
	idle     time.Duration // what IdleTime says, once idleSet
	idleSet  bool
	clip     clipboard
	dialogs  platform.Dialogs
	opened   []string
	menus    []platform.Menu
	running  bool
}

var _ platform.Driver = (*Driver)(nil)

// New makes a driver. Close it when done (Run does it itself).
func New(cfg Config) *Driver {
	if cfg.Scale <= 0 {
		cfg.Scale = 1
	}
	if cfg.Buffers <= 0 {
		cfg.Buffers = 2
	}
	if cfg.FrameInterval <= 0 {
		cfg.FrameInterval = time.Second / 60
	}
	d := &Driver{cfg: cfg, q: platform.NewQueue(), settings: platform.DefaultSettings}
	d.clip.d = d
	if cfg.Settings != nil {
		d.settings = *cfg.Settings
	}
	d.dialogs = &Cancel{}
	return d
}

// Run runs main and returns when it returns, closing the windows left open.
func (d *Driver) Run(main func()) error {
	d.mu.Lock()
	if d.running {
		d.mu.Unlock()
		return errors.New("headless: Run called twice")
	}
	d.running = true
	d.mu.Unlock()
	done := make(chan struct{})
	go func() {
		defer close(done)
		main()
	}()
	<-done
	for _, w := range d.Windows() {
		w.Close()
	}
	d.Close()
	return nil
}

// Close stops event delivery.
func (d *Driver) Close() { d.q.Close() }

// NewWindow opens a window: Options.Size logical units (default 800×600)
// times the configured scale.
func (d *Driver) NewWindow(o platform.Options) (platform.Window, error) {
	d.mu.Lock()
	defer d.mu.Unlock()
	size := o.Size
	if size.X <= 0 || size.Y <= 0 {
		size = image.Pt(800, 600)
	}
	w := &Window{d: d, title: o.Title, opts: o, scale: d.cfg.Scale, invalid: true, acquired: -1, screen: -1}
	w.resize(physical(size.X, w.scale), physical(size.Y, w.scale))
	d.windows = append(d.windows, w)
	d.q.Push(w.config())
	return w, nil
}

func physical(v int, scale float32) int { return int(math.Round(float64(float32(v) * scale))) }

// Events implements platform.Driver.
func (d *Driver) Events() <-chan platform.Event { return d.q.C() }

// Clipboard implements platform.Driver: an in-memory clipboard.
func (d *Driver) Clipboard() platform.Clipboard { return &d.clip }

// Dialogs implements platform.Driver; SetDialogs sets the answers.
func (d *Driver) Dialogs() platform.Dialogs { return dialogsFunc{d} }

// Settings implements platform.Driver; SetSettings changes them.
func (d *Driver) Settings() platform.Settings {
	d.mu.Lock()
	defer d.mu.Unlock()
	return d.settings
}

// Drain returns every event sent so far, without waiting for new ones. Do
// not mix it with another receiver of Events.
func (d *Driver) Drain() []platform.Event { return d.q.Drain() }

// Now returns the virtual clock.
func (d *Driver) Now() time.Duration {
	d.mu.Lock()
	defer d.mu.Unlock()
	return d.clock
}

// Tick advances the clock by one frame interval; see Advance.
func (d *Driver) Tick() int { return d.Advance(d.cfg.FrameInterval) }

// Advance moves the virtual clock by dt and, like a vsync, sends one
// FrameEvent to each open window that asked for a frame. It returns the
// number of frames sent.
func (d *Driver) Advance(dt time.Duration) int {
	d.mu.Lock()
	defer d.mu.Unlock()
	d.clock += dt
	n := 0
	for _, w := range d.windows {
		if w.invalid {
			w.invalid = false
			d.q.Push(platform.FrameEvent{Window: w, Time: d.clock})
			n++
		}
	}
	return n
}

// Windows returns the open windows, oldest first.
func (d *Driver) Windows() []*Window {
	d.mu.Lock()
	defer d.mu.Unlock()
	return slices.Clone(d.windows)
}

// SetSettings changes the system settings and sends a SettingsEvent.
func (d *Driver) SetSettings(s platform.Settings) {
	d.mu.Lock()
	d.settings = s
	d.mu.Unlock()
	d.q.Push(platform.SettingsEvent{Settings: s})
}

// RequestQuit sends a QuitRequestEvent, as Cmd+Q does on macOS.
func (d *Driver) RequestQuit() { d.q.Push(platform.QuitRequestEvent{}) }

// ChangeSession plays a change to the user's session: the screen locks,
// the computer sleeps.
func (d *Driver) ChangeSession(c platform.SessionChange) {
	d.q.Push(platform.SessionEvent{Change: c})
}

// SetIdleTime sets what IdleTime reports; until it is called, the
// driver does not say.
func (d *Driver) SetIdleTime(t time.Duration) {
	d.mu.Lock()
	d.idle, d.idleSet = t, true
	d.mu.Unlock()
}

// IdleTime implements platform.IdleTimer.
func (d *Driver) IdleTime() (time.Duration, bool) {
	d.mu.Lock()
	defer d.mu.Unlock()
	return d.idle, d.idleSet
}

// SetDialogs replaces the dialog answers; by default every dialog is
// canceled (see Cancel).
func (d *Driver) SetDialogs(dl platform.Dialogs) {
	d.mu.Lock()
	d.dialogs = dl
	d.mu.Unlock()
}

// OpenURI implements platform.URIOpener: it records the link; Opened
// lists them.
func (d *Driver) OpenURI(uri string) error {
	d.mu.Lock()
	d.opened = append(d.opened, uri)
	d.mu.Unlock()
	return nil
}

// Opened returns the links OpenURI was given, in order.
func (d *Driver) Opened() []string {
	d.mu.Lock()
	defer d.mu.Unlock()
	return slices.Clone(d.opened)
}

// dialogsFunc forwards to whatever SetDialogs set at call time.
type dialogsFunc struct{ d *Driver }

func (f dialogsFunc) get() platform.Dialogs {
	f.d.mu.Lock()
	defer f.d.mu.Unlock()
	return f.d.dialogs
}

func (f dialogsFunc) OpenFiles(o platform.OpenOptions) ([]string, error) {
	return f.get().OpenFiles(o)
}
func (f dialogsFunc) SaveFile(o platform.SaveOptions) (string, error) { return f.get().SaveFile(o) }
func (f dialogsFunc) Message(o platform.MessageOptions) (int, error)  { return f.get().Message(o) }

// Cancel answers every dialog as if the user canceled it, and records what
// was asked.
type Cancel struct {
	mu    sync.Mutex
	Asked []any // OpenOptions, SaveOptions or MessageOptions, in call order
}

func (c *Cancel) record(o any) {
	c.mu.Lock()
	c.Asked = append(c.Asked, o)
	c.mu.Unlock()
}

// OpenFiles implements platform.Dialogs: no files.
func (c *Cancel) OpenFiles(o platform.OpenOptions) ([]string, error) { c.record(o); return nil, nil }

// SaveFile implements platform.Dialogs: no path.
func (c *Cancel) SaveFile(o platform.SaveOptions) (string, error) { c.record(o); return "", nil }

// Message implements platform.Dialogs: dismissed.
func (c *Cancel) Message(o platform.MessageOptions) (int, error) { c.record(o); return -1, nil }

// clipboard keeps one thing at a time, like a system clipboard, and
// tells of each write.
type clipboard struct {
	mu     sync.Mutex
	d      *Driver
	text   *string
	img    image.Image
	files  []string
	secret bool
	types  []string
	lazy   func(string) ([]byte, error)
}

func (c *clipboard) set(f func()) {
	c.mu.Lock()
	c.text, c.img, c.files, c.secret, c.types, c.lazy = nil, nil, nil, false, nil, nil
	f()
	c.mu.Unlock()
	if c.d != nil {
		c.d.q.Push(platform.ClipboardEvent{})
	}
}

func (c *clipboard) ReadText() (string, error) {
	c.mu.Lock()
	text, lazy, types := c.text, c.lazy, c.types
	c.mu.Unlock()
	switch {
	case text != nil:
		return *text, nil
	case lazy != nil && slices.Contains(types, platform.MimeText):
		b, err := lazy(platform.MimeText)
		return string(b), err
	}
	return "", platform.ErrNoData
}

func (c *clipboard) WriteText(s string) error {
	c.set(func() { c.text = &s })
	return nil
}

// WriteSecret implements platform.SecretClipboard.
func (c *clipboard) WriteSecret(s string) error {
	c.set(func() { c.text, c.secret = &s, true })
	return nil
}

func (c *clipboard) ReadImage() (image.Image, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.img == nil {
		return nil, platform.ErrNoData
	}
	return c.img, nil
}

func (c *clipboard) WriteImage(m image.Image) error {
	c.set(func() { c.img = m })
	return nil
}

// ReadFiles implements platform.FileClipboard.
func (c *clipboard) ReadFiles() ([]string, error) {
	c.mu.Lock()
	files, lazy, types := c.files, c.lazy, c.types
	c.mu.Unlock()
	switch {
	case files != nil:
		return slices.Clone(files), nil
	case lazy != nil && slices.Contains(types, platform.MimeURIList):
		b, err := lazy(platform.MimeURIList)
		if err != nil {
			return nil, err
		}
		_, paths := platform.URIPaths(b)
		return paths, nil
	}
	return nil, platform.ErrNoData
}

// WriteFiles implements platform.FileClipboard.
func (c *clipboard) WriteFiles(paths []string) error {
	c.set(func() { c.files = slices.Clone(paths) })
	return nil
}

// WriteLazy implements platform.LazyClipboard.
func (c *clipboard) WriteLazy(types []string, data func(string) ([]byte, error)) error {
	c.set(func() { c.types, c.lazy = slices.Clone(types), data })
	return nil
}

// ClipboardSecret reports whether the clipboard's text was written as a
// secret.
func (d *Driver) ClipboardSecret() bool {
	d.clip.mu.Lock()
	defer d.clip.mu.Unlock()
	return d.clip.secret
}

// WatchesClipboard implements platform.ClipboardWatcher.
func (d *Driver) WatchesClipboard() bool { return true }
