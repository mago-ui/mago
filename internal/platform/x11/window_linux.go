package x11

import (
	"errors"
	"fmt"
	"image"
	"math"
	"os"
	"sync"

	"github.com/jezek/xgb"
	"github.com/jezek/xgb/xproto"

	"github.com/mago-ui/mago/internal/platform"
	"github.com/mago-ui/mago/internal/platform/evdev"
	"github.com/mago-ui/mago/internal/platform/xkb"
)

// Window implements platform.Window.
type Window struct {
	d    *Driver
	opts platform.Options
	id   xproto.Window
	gc   xproto.Gcontext
	// target is where frames go: the window, or a pixmap in tests (the
	// pixels of a window not on screen cannot be read back).
	target xproto.Drawable

	// mu guards what the loop goroutine and the application share.
	mu         sync.Mutex
	w, h       int
	scale      float32
	iconic     bool // unmapped by the window manager: minimized
	maximized  bool
	fullscreen bool
	hidden     bool
	invalid    bool
	closed     bool
	exposed    bool // the server lost pixels the next Present must send
	cfg        platform.ConfigEvent
	dropData   map[string][]byte   // the data of the last drop, until FinishDrop
	dropAccept platform.DropAction // the application's answer to the drag over the window
	shape      platform.Cursor     // the cursor asked for

	// pmu guards the frame, drawn on the application's goroutine.
	pmu      sync.Mutex
	frame    []byte
	fw, fh   int
	fresh    bool
	acquired bool
	band     []byte // reused for PutImage

	text *platform.TextInputState // the focused text field; nil if none

	// Loop goroutine only.
	pressed map[platform.Key]bool
	imTook  map[platform.Key]bool // keys the input method took
	preedit bool                  // the input method's preedit is shown
	buttons platform.Buttons
	inside  bool
	cap     windowCapture
}

var (
	_ platform.Window       = (*Window)(nil)
	_ platform.TitleBar     = (*Window)(nil)
	_ platform.Fullscreener = (*Window)(nil)
)

var errClosed = errors.New("x11: window is closed")

// NewWindow implements platform.Driver.
func (d *Driver) NewWindow(o platform.Options) (platform.Window, error) {
	w := &Window{d: d, opts: o, scale: 1}
	var err error
	if e := d.call(func() { err = w.create() }); e != nil {
		return nil, e
	}
	if err != nil {
		return nil, err
	}
	return w, nil
}

const windowEvents = xproto.EventMaskExposure | xproto.EventMaskStructureNotify | xproto.EventMaskPropertyChange |
	xproto.EventMaskKeyPress | xproto.EventMaskKeyRelease | xproto.EventMaskButtonPress |
	xproto.EventMaskButtonRelease | xproto.EventMaskPointerMotion | xproto.EventMaskEnterWindow |
	xproto.EventMaskLeaveWindow | xproto.EventMaskFocusChange

// create opens the window. Loop goroutine.
func (w *Window) create() error {
	d, c := w.d, w.d.c
	size := w.opts.Size
	if size.X <= 0 || size.Y <= 0 {
		size = image.Pt(800, 600)
	}
	pw, ph := w.physical(size)
	id, err := xproto.NewWindowId(c)
	if err != nil {
		return err
	}
	// No background: a resize keeps the old pixels until the next frame
	// instead of flashing a color.
	err = xproto.CreateWindowChecked(c, d.screen.RootDepth, id, d.screen.Root, 0, 0, uint16(pw), uint16(ph), 0,
		xproto.WindowClassInputOutput, d.screen.RootVisual,
		xproto.CwBackPixmap|xproto.CwBitGravity|xproto.CwEventMask,
		[]uint32{0, xproto.GravityNorthWest, windowEvents}).Check()
	if err != nil {
		return fmt.Errorf("x11: create window: %w", err)
	}
	w.id, w.target = id, xproto.Drawable(id)
	gc, err := xproto.NewGcontextId(c)
	if err != nil {
		return err
	}
	xproto.CreateGC(c, gc, xproto.Drawable(id), xproto.GcGraphicsExposures, []uint32{0})
	w.gc = gc

	a := d.atoms
	w.setAtoms("WM_PROTOCOLS", xproto.AtomAtom, a["WM_DELETE_WINDOW"], a["_NET_WM_PING"])
	w.setAtoms("_NET_WM_WINDOW_TYPE", xproto.AtomAtom, a["_NET_WM_WINDOW_TYPE_NORMAL"])
	w.setAtomsRaw("XdndAware", xproto.AtomAtom, xdndVersion) // takes drops
	w.setTitle(w.opts.Title)
	appID := w.opts.AppID
	if appID == "" {
		appID = d.appID
	}
	class := appID + "\x00" + appID + "\x00"
	xproto.ChangeProperty(c, xproto.PropModeReplace, id, xproto.AtomWmClass, xproto.AtomString, 8, uint32(len(class)), []byte(class))
	w.setCardinals("_NET_WM_PID", uint32(os.Getpid()))
	if m := w.opts.MinSize; m.X > 0 || m.Y > 0 {
		mw, mh := w.physical(m)
		hints := make([]uint32, 18) // WM_SIZE_HINTS
		hints[0] = 16               // PMinSize
		hints[5], hints[6] = uint32(mw), uint32(mh)
		xproto.ChangeProperty(c, xproto.PropModeReplace, id, xproto.AtomWmNormalHints, xproto.AtomWmSizeHints, 32, 18, u32s(hints...))
	}
	if w.opts.CustomTitleBar {
		// _MOTIF_WM_HINTS: flags (decorations), functions, decorations
		// (none), input mode, status.
		w.setAtomsRaw("_MOTIF_WM_HINTS", a["_MOTIF_WM_HINTS"], 2, 0, 0, 0, 0)
	}
	if w.opts.Icon != nil {
		w.setIcon(w.opts.Icon)
	}
	if w.opts.Fullscreen {
		w.setAtoms("_NET_WM_STATE", xproto.AtomAtom, a["_NET_WM_STATE_FULLSCREEN"])
	}
	d.windows[id] = w
	xproto.MapWindow(c, id)
	w.mu.Lock()
	w.w, w.h, w.scale = pw, ph, float32(d.scale)
	w.mu.Unlock()
	w.configure() // the window manager may map it later, or not while the screen is locked
	return nil
}

// physical converts a logical size at the driver's scale.
func (w *Window) physical(p image.Point) (int, int) {
	s := w.d.scale
	return max(1, int(math.Round(float64(p.X)*s))), max(1, int(math.Round(float64(p.Y)*s)))
}

func u32s(v ...uint32) []byte {
	b := make([]byte, 4*len(v))
	for i, x := range v {
		xgb.Put32(b[4*i:], x)
	}
	return b
}

func (w *Window) setAtoms(prop string, typ xproto.Atom, atoms ...xproto.Atom) {
	v := make([]uint32, len(atoms))
	for i, a := range atoms {
		v[i] = uint32(a)
	}
	xproto.ChangeProperty(w.d.c, xproto.PropModeReplace, w.id, w.d.atoms[prop], typ, 32, uint32(len(v)), u32s(v...))
}

func (w *Window) setAtomsRaw(prop string, typ xproto.Atom, v ...uint32) {
	xproto.ChangeProperty(w.d.c, xproto.PropModeReplace, w.id, w.d.atoms[prop], typ, 32, uint32(len(v)), u32s(v...))
}

func (w *Window) setCardinals(prop string, v ...uint32) {
	w.setAtomsRaw(prop, xproto.AtomCardinal, v...)
}

func (w *Window) setTitle(s string) {
	c := w.d.c
	xproto.ChangeProperty(c, xproto.PropModeReplace, w.id, w.d.atoms["_NET_WM_NAME"], w.d.atoms["UTF8_STRING"], 8, uint32(len(s)), []byte(s))
	xproto.ChangeProperty(c, xproto.PropModeReplace, w.id, xproto.AtomWmName, w.d.atoms["UTF8_STRING"], 8, uint32(len(s)), []byte(s))
}

// setIcon sets _NET_WM_ICON: width, height and ARGB pixels, at the
// image's size and a 64-pixel copy for taskbars.
func (w *Window) setIcon(img image.Image) {
	var v []uint32
	add := func(img image.Image, size int) {
		dst := image.NewNRGBA(image.Rect(0, 0, size, size))
		b := img.Bounds()
		for y := range size {
			for x := range size {
				dst.Set(x, y, img.At(b.Min.X+x*b.Dx()/size, b.Min.Y+y*b.Dy()/size))
			}
		}
		v = append(v, uint32(size), uint32(size))
		for i := 0; i < len(dst.Pix); i += 4 {
			p := dst.Pix[i : i+4]
			v = append(v, uint32(p[3])<<24|uint32(p[0])<<16|uint32(p[1])<<8|uint32(p[2]))
		}
	}
	size := min(img.Bounds().Dx(), img.Bounds().Dy(), 256)
	if size <= 0 {
		return
	}
	add(img, size)
	if size > 64 {
		add(img, 64)
	}
	if len(v)*4+64 > w.d.maxReq {
		return
	}
	w.setCardinals("_NET_WM_ICON", v...)
}

// configure sends a ConfigEvent if the size, scale or state changed, and
// asks for a frame. Loop goroutine.
func (w *Window) configure() {
	w.mu.Lock()
	if w.closed {
		w.mu.Unlock()
		return
	}
	w.scale = float32(w.d.scale)
	custom := w.opts.CustomTitleBar && !w.fullscreen
	c := platform.ConfigEvent{Window: w, Width: w.w, Height: w.h, Scale: w.scale, Maximized: w.maximized,
		Fullscreen: w.fullscreen, ClientDecorated: custom}
	changed := c != w.cfg
	if changed {
		w.cfg = c
		w.invalid = true
	}
	w.mu.Unlock()
	if changed {
		w.d.q.Push(c)
	}
}

func (w *Window) resized(width, height int) {
	w.mu.Lock()
	w.w, w.h = width, height
	w.mu.Unlock()
	w.configure()
	w.placeIM() // the window may have moved
	if w.cap.pointer {
		w.applyCapture() // the new size: the area and the center
	}
}

func (w *Window) setMapped(on bool) {
	w.mu.Lock()
	w.iconic = !on
	if on {
		w.exposed, w.invalid = true, true
	}
	w.mu.Unlock()
	if on {
		w.readState()
	}
}

// readState reads _NET_WM_STATE: maximized, fullscreen, minimized.
func (w *Window) readState() {
	a := w.d.atoms
	r, err := xproto.GetProperty(w.d.c, false, w.id, a["_NET_WM_STATE"], xproto.AtomAtom, 0, 64).Reply()
	if err != nil {
		return
	}
	var vert, horz, full, hidden bool
	for i := 0; i+4 <= len(r.Value); i += 4 {
		switch xproto.Atom(xgb.Get32(r.Value[i:])) {
		case a["_NET_WM_STATE_MAXIMIZED_VERT"]:
			vert = true
		case a["_NET_WM_STATE_MAXIMIZED_HORZ"]:
			horz = true
		case a["_NET_WM_STATE_FULLSCREEN"]:
			full = true
		case a["_NET_WM_STATE_HIDDEN"]:
			hidden = true
		}
	}
	w.mu.Lock()
	w.maximized, w.fullscreen, w.hidden = vert && horz, full, hidden
	w.mu.Unlock()
	w.configure()
}

// expose puts back pixels the server lost from the last frame, or has
// the next Present send everything.
func (w *Window) expose(x, y, width, height int) {
	if w.pmu.TryLock() {
		if w.frame != nil && !w.acquired {
			r := image.Rect(x, y, x+width, y+height).Intersect(image.Rect(0, 0, w.fw, w.fh))
			w.put([]image.Rectangle{r})
			w.pmu.Unlock()
			return
		}
		w.pmu.Unlock()
	}
	w.mu.Lock()
	w.exposed, w.invalid = true, true
	w.mu.Unlock()
}

// put sends regions of the frame to the window in bands that fit a
// request. pmu held.
func (w *Window) put(rs []image.Rectangle) {
	const header = 24
	c, depth := w.d.c, w.d.screen.RootDepth
	for _, r := range rs {
		if r.Empty() {
			continue
		}
		rowBytes := r.Dx() * 4
		rows := max(1, (w.d.maxReq-header)/rowBytes)
		for y := r.Min.Y; y < r.Max.Y; y += rows {
			n := min(rows, r.Max.Y-y)
			w.band = w.band[:0]
			for yy := y; yy < y+n; yy++ {
				o := yy*w.fw*4 + r.Min.X*4
				w.band = append(w.band, w.frame[o:o+rowBytes]...)
			}
			xproto.PutImage(c, xproto.ImageFormatZPixmap, w.target, w.gc, uint16(r.Dx()), uint16(n),
				int16(r.Min.X), int16(y), 0, depth, w.band)
		}
	}
}

// Keyboard.

func (w *Window) key(code byte, state uint16, pressed bool) {
	k := evdev.Key(uint32(code) - 8) // X keycodes are evdev + 8
	if k == platform.KeyNone || w.imKey(code, state, pressed, k) {
		return
	}
	w.keyToApp(code, state, pressed)
}

// keyToApp sends a key to the application, with the text it types.
func (w *Window) keyToApp(code byte, state uint16, pressed bool) {
	d := w.d
	k := evdev.Key(uint32(code) - 8)
	if k == platform.KeyNone {
		return
	}
	if w.pressed == nil {
		w.pressed = map[platform.Key]bool{}
	}
	if !pressed && !w.pressed[k] {
		return
	}
	repeat := pressed && w.pressed[k] // detectable auto-repeat: presses without releases
	if pressed {
		w.pressed[k] = true
	} else {
		delete(w.pressed, k)
	}
	km := d.km
	// The state is the one before the key, and may lack a modifier the
	// layout uses for itself (Shift under Ctrl with grp:ctrl_shift_toggle
	// switches the group): the modifier keys held count too.
	held := w.heldMods()
	mods := km.mods(state) | held
	if m := platform.ModifierOf(k); m != 0 && !pressed && held&m == 0 {
		mods &^= m // the state before the release still has it
	}
	d.q.Push(platform.KeyEvent{Window: w, Key: k, Pressed: pressed, Repeat: repeat,
		Logical: km.logical(code, state), Mods: mods, Time: d.now()})
	if !pressed {
		return
	}
	sym := km.keysym(code, state)
	if sym == 0 || km.shortcut(state) && !xkb.IsModifier(sym) {
		return
	}
	for _, e := range keyText(d.compose, w, sym) {
		d.q.Push(e)
	}
}

// heldMods returns the modifiers of the modifier keys held.
func (w *Window) heldMods() platform.Modifiers {
	var m platform.Modifiers
	for k := range w.pressed {
		m |= platform.ModifierOf(k)
	}
	return m
}

func (w *Window) focused(on bool) {
	d := w.d
	if on {
		d.focus = w
	} else {
		if d.focus == w {
			d.focus = nil
		}
		for k := range w.pressed {
			d.q.Push(platform.KeyEvent{Window: w, Key: k, Time: d.now()})
		}
		clear(w.pressed)
		if d.compose != nil && d.compose.Status() == xkb.ComposeComposing {
			d.compose.Reset()
			d.q.Push(platform.PreeditEvent{Window: w})
		}
	}
	d.q.Push(platform.FocusEvent{Window: w, Focused: on})
	w.applyIM()
	w.cap.retries = 0
	w.applyCapture()
}

// Pointer.

// Core pointer buttons: 4 to 7 are wheel steps.
var buttonOf = map[xproto.Button]platform.Buttons{
	1: platform.ButtonLeft, 2: platform.ButtonMiddle, 3: platform.ButtonRight,
	8: platform.ButtonBack, 9: platform.ButtonForward,
}

func (w *Window) button(detail xproto.Button, state uint16, x, y int16, pressed bool) {
	d := w.d
	if detail >= 4 && detail <= 7 {
		if !pressed {
			return
		}
		e := platform.ScrollEvent{Window: w, X: float32(x), Y: float32(y), Unit: platform.ScrollLines,
			Mods: d.km.mods(state) | w.heldMods(), Time: d.now()}
		switch detail {
		case 4: // up: shows what is above
			e.DY = -1
		case 5:
			e.DY = 1
		case 6: // left
			e.DX = -1
		case 7:
			e.DX = 1
		}
		d.q.Push(e)
		return
	}
	b, ok := buttonOf[detail]
	if !ok {
		return
	}
	kind := platform.PointerRelease
	if pressed {
		kind = platform.PointerPress
		w.buttons |= b
	} else {
		if w.buttons&b == 0 {
			return
		}
		w.buttons &^= b
	}
	d.q.Push(platform.PointerEvent{Window: w, Kind: kind, X: float32(x), Y: float32(y), Button: b,
		Buttons: w.buttons, Mods: d.km.mods(state) | w.heldMods(), Time: d.now()})
}

func (w *Window) motion(kind platform.PointerKind, state uint16, x, y int16) {
	if kind == platform.PointerMove && w.lockedMotion(x, y) {
		return
	}
	switch kind {
	case platform.PointerEnter:
		w.inside = true
	case platform.PointerLeave:
		if !w.inside {
			return
		}
		w.inside = false
	}
	w.d.q.Push(platform.PointerEvent{Window: w, Kind: kind, X: float32(x), Y: float32(y), Buttons: w.buttons,
		Mods: w.d.km.mods(state) | w.heldMods(), Time: w.d.now()})
}

// Cursors from the core cursor font (X11/cursorfont.h).
var cursorGlyphs = map[platform.Cursor]uint16{
	platform.CursorDefault: 68, platform.CursorText: 152, platform.CursorPointer: 60, platform.CursorCrosshair: 34,
	platform.CursorMove: 52, platform.CursorGrab: 58, platform.CursorGrabbing: 52, platform.CursorNotAllowed: 0,
	platform.CursorWait: 150, platform.CursorProgress: 150, platform.CursorHelp: 92,
	platform.CursorResizeEW: 108, platform.CursorResizeNS: 116, platform.CursorResizeNESW: 136,
	platform.CursorResizeNWSE: 134, platform.CursorResizeColumn: 108, platform.CursorResizeRow: 116,
	platform.CursorZoomIn: 68, platform.CursorZoomOut: 68,
}

// cursor returns the X cursor of a shape, made once. Loop goroutine.
func (d *Driver) cursor(cur platform.Cursor) xproto.Cursor {
	if x, ok := d.cursors[cur]; ok {
		return x
	}
	c := d.c
	id, err := xproto.NewCursorId(c)
	if err != nil {
		return 0
	}
	if cur == platform.CursorNone { // a blank one-pixel cursor
		pix, err := xproto.NewPixmapId(c)
		if err != nil {
			return 0
		}
		xproto.CreatePixmap(c, 1, pix, xproto.Drawable(d.screen.Root), 1, 1)
		xproto.CreateCursor(c, id, pix, pix, 0, 0, 0, 0, 0, 0, 0, 0)
		xproto.FreePixmap(c, pix)
	} else {
		if d.cursorFont == 0 {
			f, err := xproto.NewFontId(c)
			if err != nil {
				return 0
			}
			if xproto.OpenFontChecked(c, f, 6, "cursor").Check() != nil {
				return 0
			}
			d.cursorFont = f
		}
		g := cursorGlyphs[cur]
		xproto.CreateGlyphCursor(c, id, d.cursorFont, d.cursorFont, g, g+1, 0, 0, 0, 0xffff, 0xffff, 0xffff)
	}
	d.cursors[cur] = id
	return id
}

// platform.Window methods, called from application goroutines.

// SetTitle implements platform.Window.
func (w *Window) SetTitle(s string) { w.d.post(func() { w.setTitle(s) }) }

// Size implements platform.Window.
func (w *Window) Size() (int, int, float32) {
	w.mu.Lock()
	defer w.mu.Unlock()
	return w.w, w.h, w.scale
}

// Invalidate implements platform.Window.
func (w *Window) Invalidate() {
	w.mu.Lock()
	w.invalid = !w.closed
	w.mu.Unlock()
	w.d.poke()
}

// SetCursor implements platform.Window.
func (w *Window) SetCursor(c platform.Cursor) {
	w.mu.Lock()
	w.shape = c
	w.mu.Unlock()
	w.d.post(w.showCursor)
}

// SetTextInput implements platform.Window: the input method (Fcitx 5 or
// IBus) composes in the field while it has the focus; without one, keys
// type through the layout and Compose.
func (w *Window) SetTextInput(s *platform.TextInputState) {
	w.mu.Lock()
	same := s == nil && w.text == nil || s != nil && w.text != nil && *s == *w.text
	if s != nil {
		c := *s
		s = &c
	}
	w.text = s
	w.mu.Unlock()
	if !same {
		w.d.post(w.applyIM)
	}
}

// Native implements platform.Window: no GPU surface yet (the Vulkan
// surface needs a libxcb connection, ADR 0002).
func (w *Window) Native() platform.Native { return platform.Native{} }

// Buffer implements platform.Window. The frame persists between frames
// (Present sends what changed), so it is stale only when new.
func (w *Window) Buffer() (*platform.Buffer, error) {
	w.mu.Lock()
	pw, ph, closed := w.w, w.h, w.closed
	w.mu.Unlock()
	if closed {
		return nil, errClosed
	}
	w.pmu.Lock()
	defer w.pmu.Unlock()
	if pw != w.fw || ph != w.fh {
		w.frame, w.fw, w.fh, w.fresh = make([]byte, pw*ph*4), pw, ph, true
	}
	w.acquired = true
	b := &platform.Buffer{Pix: w.frame, Stride: w.fw * 4, Width: w.fw, Height: w.fh}
	if w.fresh {
		b.Stale = []image.Rectangle{image.Rect(0, 0, w.fw, w.fh)}
	}
	return b, nil
}

// Present implements platform.Window: the changed regions go to the
// server, and a round trip waits until it has them, which paces the
// application to what the server takes.
func (w *Window) Present(damage []image.Rectangle) error {
	w.pmu.Lock()
	defer w.pmu.Unlock()
	w.mu.Lock()
	closed, exposed := w.closed, w.exposed
	w.exposed = false
	w.mu.Unlock()
	if closed {
		return errClosed
	}
	if !w.acquired {
		return errors.New("x11: Present without Buffer")
	}
	full := image.Rect(0, 0, w.fw, w.fh)
	if damage == nil || w.fresh || exposed && w.target == xproto.Drawable(w.id) { // the window lost pixels
		damage = []image.Rectangle{full}
	}
	w.acquired, w.fresh = false, false
	rs := make([]image.Rectangle, 0, len(damage))
	for _, r := range damage {
		rs = append(rs, r.Intersect(full))
	}
	w.put(rs)
	_, err := xproto.GetInputFocus(w.d.c).Reply()
	return err
}

// Close implements platform.Window.
func (w *Window) Close() {
	w.mu.Lock()
	if w.closed {
		w.mu.Unlock()
		return
	}
	w.closed, w.invalid = true, false
	w.mu.Unlock()
	w.d.post(w.destroy)
}

// destroy destroys the window. Loop goroutine.
func (w *Window) destroy() {
	w.mu.Lock()
	w.closed = true
	w.mu.Unlock()
	if _, ok := w.d.windows[w.id]; !ok {
		return
	}
	w.releaseCapture()
	delete(w.d.windows, w.id)
	if w.d.focus == w {
		w.d.focus = nil
	}
	if w.d.imWin == w {
		w.imOff()
		w.d.imWin = nil
	}
	xproto.FreeGC(w.d.c, w.gc)
	xproto.DestroyWindow(w.d.c, w.id)
}

// The title bar (Options.CustomTitleBar): the window manager draws no
// frame (_MOTIF_WM_HINTS), and moves, resizes and maximizes the window
// when asked.

// moveResize hands the pointer drag to the window manager.
func (w *Window) moveResize(direction uint32) {
	w.d.post(func() {
		d := w.d
		xproto.UngrabPointer(d.c, xproto.TimeCurrentTime) // the implicit grab of the press
		d.sendToRoot(w.id, d.atoms["_NET_WM_MOVERESIZE"], uint32(d.rootX), uint32(d.rootY), direction, 1, 1)
		w.buttons = 0 // the window manager takes the release
	})
}

// StartMove implements platform.TitleBar.
func (w *Window) StartMove() { w.moveResize(8) } // _NET_WM_MOVERESIZE_MOVE

// StartResize implements platform.TitleBar.
func (w *Window) StartResize(e platform.Edges) {
	dir, ok := map[platform.Edges]uint32{
		platform.EdgeTop | platform.EdgeLeft: 0, platform.EdgeTop: 1, platform.EdgeTop | platform.EdgeRight: 2,
		platform.EdgeRight: 3, platform.EdgeBottom | platform.EdgeRight: 4, platform.EdgeBottom: 5,
		platform.EdgeBottom | platform.EdgeLeft: 6, platform.EdgeLeft: 7,
	}[e]
	if ok {
		w.moveResize(dir)
	}
}

// setState adds or removes _NET_WM_STATE values.
func (w *Window) setState(on bool, atoms ...string) {
	w.d.post(func() {
		action := uint32(0) // _NET_WM_STATE_REMOVE
		if on {
			action = 1 // _NET_WM_STATE_ADD
		}
		a := w.d.atoms
		data := []uint32{action, uint32(a[atoms[0]]), 0, 1}
		if len(atoms) > 1 {
			data[2] = uint32(a[atoms[1]])
		}
		w.d.sendToRoot(w.id, a["_NET_WM_STATE"], data...)
	})
}

// SetMaximized implements platform.TitleBar.
func (w *Window) SetMaximized(on bool) {
	w.setState(on, "_NET_WM_STATE_MAXIMIZED_VERT", "_NET_WM_STATE_MAXIMIZED_HORZ")
}

// Minimize implements platform.TitleBar.
func (w *Window) Minimize() {
	w.d.post(func() { w.d.sendToRoot(w.id, w.d.atoms["WM_CHANGE_STATE"], 3) }) // IconicState
}

// ShowMenu implements platform.TitleBar: the window manager's menu
// (_GTK_SHOW_WINDOW_MENU, which KWin, Mutter and others take).
func (w *Window) ShowMenu(x, y int) {
	w.d.post(func() {
		d := w.d
		r, err := xproto.TranslateCoordinates(d.c, w.id, d.screen.Root, int16(x), int16(y)).Reply()
		if err != nil {
			return
		}
		xproto.UngrabPointer(d.c, xproto.TimeCurrentTime)
		d.sendToRoot(w.id, d.atoms["_GTK_SHOW_WINDOW_MENU"], 0, uint32(r.DstX), uint32(r.DstY))
		w.buttons = 0
	})
}

// SetFullscreen implements platform.Fullscreener.
func (w *Window) SetFullscreen(on bool) { w.setState(on, "_NET_WM_STATE_FULLSCREEN") }
