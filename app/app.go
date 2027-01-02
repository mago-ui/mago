// Package app runs a Mago application: it opens a window on the OS, loads
// the system fonts and drives a ui.Window with input, frames and the
// renderer.
//
//	func main() {
//		if err := app.Run(app.Options{Title: "Counter"}, &Counter{}); err != nil {
//			log.Fatal(err)
//		}
//	}
package app

import (
	"bytes"
	"cmp"
	"errors"
	"image"
	"log"
	"math"
	"reflect"
	"runtime"
	"slices"
	"strings"
	"time"

	"github.com/mago-ui/mago/internal/gpu/soft"
	"github.com/mago-ui/mago/internal/hot"
	"github.com/mago-ui/mago/internal/platform"
	"github.com/mago-ui/mago/internal/platform/native"
	"github.com/mago-ui/mago/m3"
	"github.com/mago-ui/mago/paint"
	"github.com/mago-ui/mago/text"
	"github.com/mago-ui/mago/theme"
	"github.com/mago-ui/mago/ui"
)

// Options describe the application window. Sizes are logical pixels.
type Options struct {
	Title               string
	Width, Height       float32 // 0 picks a default
	MinWidth, MinHeight float32
	// Fonts are font files (TrueType, OpenType, collections) the
	// application brings, embedded with go:embed: its brand typeface, a
	// monospace font. Themes name them by family.
	Fonts [][]byte
	// CustomTitleBar lets the application draw the title bar
	// (m3.TitleBar) where the system allows: the window content then
	// fills the whole window. ui.Env.Frame is set while it must.
	//
	// Without it, where the system draws no frame (GNOME's Wayland
	// compositor), Run puts an M3 title bar with Title and the window's
	// buttons over root, and resize edges around it.
	CustomTitleBar bool
	// AppID names the application to the desktop: on Linux the name of
	// its .desktop file (org.example.App), whose icon the shell shows.
	// Empty uses the executable's name.
	AppID string
	// Icon is the window's icon on Windows, and on Wayland compositors
	// that take one from the application. A square PNG of 256 px or so,
	// read with paint.LoadImage or image.Decode.
	Icon image.Image
	// Fullscreen opens the window covering the screen; Env.SetFullscreen
	// changes it later.
	Fullscreen bool
	// Language is the language of the interface as a BCP 47 tag ("en",
	// "ja"): components' own labels and menu commands follow it, and the
	// writing direction. Empty follows the system.
	Language string
}

// Run opens the window, shows root in it and returns when the window is
// closed. On macOS it must be called from the main goroutine.
//
// Under mago run the window opens at the size the previous run had, and
// values kept with ui.Keep come back; when the command rebuilds the
// program, Run saves them and returns.
func Run(o Options, root ui.Component) error {
	d, err := native.New()
	if err != nil {
		return err
	}
	var runErr error
	if err := d.Run(func() { runErr = run(d, o, root) }); err != nil {
		return err
	}
	return runErr
}

func run(d platform.Driver, o Options, root ui.Component) error {
	var reload *hot.Conn
	if hot.Enabled() {
		if s, ok := hot.Load(); ok && s.Window.Width > 0 && s.Window.Height > 0 {
			o.Width, o.Height, o.Fullscreen = s.Window.Width, s.Window.Height, s.Window.Fullscreen
		}
		if h, err := hot.Connect(); err == nil {
			reload = h
		} else {
			log.Printf("app: mago run: %v", err)
		}
	}
	// The font index takes a while on the first run; open the window
	// meanwhile.
	fonts := text.NewFonts()
	for i, f := range o.Fonts {
		if err := fonts.Add(f); err != nil {
			log.Printf("app: font %d: %v", i, err)
		}
	}
	ready := make(chan error, 1)
	go func() { ready <- fonts.AddSystem() }()

	pw, err := d.NewWindow(platform.Options{Title: o.Title,
		Size:           image.Pt(int(o.Width), int(o.Height)),
		MinSize:        image.Pt(int(o.MinWidth), int(o.MinHeight)),
		CustomTitleBar: o.CustomTitleBar, AppID: o.AppID, Icon: o.Icon, Fullscreen: o.Fullscreen})
	if err != nil {
		return err
	}
	if err := <-ready; err != nil {
		log.Printf("app: system fonts: %v", err)
	}
	env := &ui.Env{Fonts: fonts, Clipboard: d.Clipboard(), Locale: ui.NewLocale(cmp.Or(o.Language, platform.Locale()))}
	applySettings(env, d.Settings())
	if ps, ok := d.(platform.PrimarySelectioner); ok {
		if p := ps.PrimarySelection(); p != nil {
			env.Primary = p
		}
	}
	if cw, ok := d.(platform.ClipboardWatcher); ok {
		env.ClipboardWatched = cw.WatchesClipboard()
	}
	if it, ok := d.(platform.IdleTimer); ok {
		env.IdleTime = it.IdleTime
	}
	if fs, ok := pw.(platform.Fullscreener); ok {
		env.SetFullscreen = fs.SetFullscreen
	}
	ui.SetDesktop(desktop{d})
	if !o.CustomTitleBar {
		root = framed{root: root, title: o.Title}
	}
	l := &loop{win: ui.NewWindow(root, env), pw: pw, scale: 1}
	env.Close = func() { l.closing = true } // on the UI goroutine, which runs the loop
	if m, ok := d.(platform.AppMenu); ok && m.HasMenuBar() {
		env.SystemMenu, l.menuBar = true, m
	}
	if dr, ok := pw.(platform.Dragger); ok {
		env.StartDrag = func(dd ui.DragData, onEnd func(ui.DropAction)) error {
			err := dr.StartDrag(dragMimes(dd), cmp.Or(dd.Actions, ui.DropCopy))
			if err == nil {
				l.dragEnd = onEnd
			}
			return err
		}
	}
	if reload != nil {
		l.hot, l.reload = reload, reload.Reload()
	}
	return l.run(d)
}

// applySettings follows the system preferences.
func applySettings(env *ui.Env, s platform.Settings) {
	b := ui.BehaviorFor(runtime.GOOS)
	if s.DoubleClick > 0 {
		b.DoubleClick = s.DoubleClick
	}
	if s.DoubleClickDistance > 0 {
		b.DoubleClickDistance = float32(s.DoubleClickDistance)
	}
	b.CaretBlink = s.CaretBlink
	env.Behavior = b
	env.Dark = s.ColorScheme == platform.SchemeDark
	env.Accent = 0
	if s.HasAccent {
		env.Accent = paint.RGBA(s.Accent.R, s.Accent.G, s.Accent.B, 255)
	}
	env.ReduceMotion = s.ReduceMotion
	env.TextScale = s.TextScale
	// The baseline theme's colors under an application without a theme.
	c := theme.Default(env.Dark).Colors
	env.Background, env.TextColor = c.Surface, c.OnSurface
}

type loop struct {
	win   *ui.Window
	pw    platform.Window
	r     soft.Renderer
	scale float32

	// The frame clock: the time of the last frame and when it came, to
	// turn Ctx.RedrawAt deadlines into timers.
	frameT    time.Duration
	frameWall time.Time

	input     *platform.TextInputState
	cursor    platform.Cursor
	cursorImg *ui.CursorImage
	capture   platform.Capture
	controls  []platform.ControlArea // the title bar's controls the platform knows
	requested bool                   // a frame was asked for and has not come yet
	closing   bool                   // the application asked to close the window
	guard     string                 // the CloseGuard's reason the platform knows
	dragEnd   func(ui.DropAction)
	hot       *hot.Conn        // the connection to mago run, nil without it
	reload    <-chan struct{}  // mago run rebuilt the program: save and quit
	menuBar   platform.AppMenu // the system's menu bar, if it has one
	menus     []platform.Menu  // the menus it shows
}

// desktop gives ui the driver's file chooser and link opening.
type desktop struct{ d platform.Driver }

func (d desktop) OpenFiles(o ui.OpenOptions) ([]string, error) { return d.d.Dialogs().OpenFiles(o) }
func (d desktop) SaveFile(o ui.SaveOptions) (string, error)    { return d.d.Dialogs().SaveFile(o) }
func (d desktop) OpenURI(uri string) error {
	if o, ok := d.d.(platform.URIOpener); ok {
		return o.OpenURI(uri)
	}
	return errors.ErrUnsupported
}

// frame lets a title bar drawn by the application drive the window.
type frame struct {
	l  *loop
	tb platform.TitleBar
}

func (f frame) StartMove()             { f.tb.StartMove() }
func (f frame) StartResize(e ui.Edges) { f.tb.StartResize(e) }
func (f frame) SetMaximized(on bool)   { f.tb.SetMaximized(on) }
func (f frame) Minimize()              { f.tb.Minimize() }
func (f frame) ShowMenu(at paint.Point) {
	s := f.l.scale
	f.tb.ShowMenu(int(math.Round(float64(at.X*s))), int(math.Round(float64(at.Y*s))))
}
func (f frame) Close() {
	if f.l.win.RequestClose() {
		f.l.closing = true
	}
}

func (l *loop) run(d platform.Driver) error {
	timer := time.NewTimer(time.Hour)
	timer.Stop()
	for {
		select {
		case e := <-d.Events():
			if done := l.event(e); done {
				return nil
			}
		case <-ui.Updates():
		case <-timer.C:
			l.requestFrame()
		case <-l.reload:
			w, h, s := l.pw.Size()
			if s <= 0 {
				s = 1
			}
			if err := hot.Save(hot.Window{Width: float32(w) / s, Height: float32(h) / s, Fullscreen: l.win.Env().Fullscreen}); err != nil {
				log.Printf("app: mago run: %v", err)
			}
			l.pw.Close()
			return nil
		}
		if l.closing { // Env.Close, or the title bar's close button
			l.pw.Close()
			return nil
		}
		if l.win.NeedsFrame() {
			l.requestFrame()
		}
		if t, ok := l.win.Wake(); ok && !l.requested && !l.frameWall.IsZero() {
			timer.Reset(time.Until(l.frameWall.Add(t - l.frameT)))
		}
		l.syncInput()
	}
}

func (l *loop) requestFrame() {
	if !l.requested {
		l.requested = true
		l.pw.Invalidate()
	}
}

// event handles one platform event and reports whether the application
// is done.
func (l *loop) event(e platform.Event) bool {
	w, s := l.win, l.scale
	pos := func(x, y float32) paint.Point { return paint.Pt(x/s, y/s) }
	switch e := e.(type) {
	case platform.ConfigEvent:
		l.scale = e.Scale
		w.Resize(ui.Size{W: float32(e.Width) / e.Scale, H: float32(e.Height) / e.Scale}, e.Scale)
		env := w.Env()
		var f ui.WindowFrame
		if tb, ok := l.pw.(platform.TitleBar); ok && e.ClientDecorated {
			f = frame{l, tb}
		}
		edges := f != nil && e.SystemEdges
		var buttons paint.Rect
		if r := e.SystemButtons; f != nil && !r.Empty() {
			buttons = paint.Rect{X0: float32(r.Min.X) / e.Scale, Y0: float32(r.Min.Y) / e.Scale,
				X1: float32(r.Max.X) / e.Scale, Y1: float32(r.Max.Y) / e.Scale}
		}
		if (f == nil) != (env.Frame == nil) || e.Maximized != env.Maximized || e.Fullscreen != env.Fullscreen ||
			edges != env.SystemEdges || buttons != env.SystemButtons {
			env.Frame, env.Maximized, env.Fullscreen, env.SystemEdges = f, e.Maximized, e.Fullscreen, edges
			env.SystemButtons = buttons
			w.Invalidate()
		}
	case platform.FrameEvent:
		l.requested = false
		l.frame(e.Time)
	case platform.CloseRequestEvent:
		// The window's CloseGuard may keep it open; a lost display
		// cannot be asked.
		if !e.Lost && !w.RequestClose() {
			return false
		}
		l.pw.Close()
		return true
	case platform.QuitRequestEvent:
		if !e.Lost && !w.RequestClose() {
			return false
		}
		l.pw.Close()
		return true
	case platform.CaptureEvent:
		env := w.Env()
		env.Captured = ui.InputCapture{Keys: e.Keys, Pointer: e.Pointer}
		env.CaptureNeedsPermission = e.NeedsPermission
		w.Invalidate()
	case platform.RelativeMotionEvent:
		w.Event(ui.RelativeMotionEvent{Delta: paint.Pt(e.DX/s, e.DY/s), Raw: paint.Pt(e.RawDX, e.RawDY), Time: e.Time})
	case platform.MenuEvent:
		w.MenuAction(e.ID)
	case platform.DragEvent:
		l.drag(e)
	case platform.DragEndEvent:
		if f := l.dragEnd; f != nil {
			l.dragEnd = nil
			f(e.Action)
			w.Invalidate()
		}
	case platform.SessionEvent:
		w.SessionChanged(e.Change)
	case platform.ClipboardEvent:
		w.ClipboardChanged()
	case platform.SettingsEvent:
		applySettings(w.Env(), e.Settings)
		w.Invalidate()
	case platform.KeyEvent:
		w.Event(ui.KeyEvent{Key: e.Key, Pressed: e.Pressed, Repeat: e.Repeat, Rune: e.Logical, Mods: e.Mods, Time: e.Time})
	case platform.TextEvent:
		w.Event(ui.TextEvent{Text: e.Text})
	case platform.PreeditEvent:
		w.Event(ui.PreeditEvent{Text: e.Text, Caret: e.CaretStart})
	case platform.DeleteSurroundingEvent:
		w.Event(ui.DeleteSurroundingEvent{Before: e.Before, After: e.After})
	case platform.PointerEvent:
		w.Event(ui.PointerEvent{Kind: e.Kind, Device: e.Device, ID: e.ID, Pos: pos(e.X, e.Y),
			Button: e.Button, Buttons: e.Buttons, Mods: e.Mods, Time: e.Time})
	case platform.ScrollEvent:
		delta := paint.Pt(e.DX/s, e.DY/s)
		if e.Unit == platform.ScrollLines {
			line := w.Env().Behavior.WheelLine
			delta = paint.Pt(e.DX*line, e.DY*line)
		}
		w.Event(ui.ScrollEvent{Pos: pos(e.X, e.Y), Delta: delta, Mods: e.Mods, Time: e.Time})
	}
	return false
}

// frame draws a frame into the next buffer, redrawing only what changed
// and what is stale in that buffer.
func (l *loop) frame(t time.Duration) {
	l.frameT, l.frameWall = t, time.Now()
	list, damage := l.win.Frame(t)
	if len(damage) == 0 {
		return
	}
	b, err := l.pw.Buffer()
	if err != nil {
		log.Printf("app: buffer: %v", err)
		return
	}
	regions := slices.Concat(damage, b.Stale)
	l.r.Render(soft.Target{Pix: b.Pix, Stride: b.Stride, Width: b.Width, Height: b.Height}, list, regions)
	if err := l.pw.Present(damage); err != nil {
		log.Printf("app: present: %v", err)
	}
	if l.hot != nil {
		l.hot.Ready()
	}
}

// syncInput tells the platform about the cursor and the focused text
// field when they change.
func (l *loop) syncInput() {
	if g, ok := l.pw.(platform.CloseGuarder); ok {
		reason := ""
		if on, r := l.win.CloseGuarded(); on {
			reason = cmp.Or(r, "Waiting for the program")
		}
		if reason != l.guard {
			l.guard = reason
			g.SetCloseGuard(reason)
		}
	}
	if c := l.win.Cursor(); c != l.cursor {
		l.cursor = c
		l.pw.SetCursor(c)
	}
	if cp, ok := l.pw.(platform.Capturer); ok {
		if img := l.win.CursorImage(); img != l.cursorImg {
			l.cursorImg = img
			if img == nil {
				cp.SetCursorImage(nil, image.Point{})
			} else {
				cp.SetCursorImage(img.Image, img.Hot)
			}
		}
		ic, r := l.win.InputCapture()
		c := platform.Capture{Keys: ic.Keys, Pointer: ic.Pointer}
		if c.Pointer == platform.PointerConfine {
			c.Area = image.Rect(int(r.X0), int(r.Y0), int(r.X1+0.999), int(r.Y1+0.999))
		}
		if c != l.capture {
			l.capture = c
			cp.SetCapture(c)
		}
	}
	if tc, ok := l.pw.(platform.TitleBarControls); ok {
		var areas []platform.ControlArea
		for _, a := range l.win.WindowControls() {
			r := a.Rect
			areas = append(areas, platform.ControlArea{Control: a.Control,
				Rect: image.Rect(int(r.X0), int(r.Y0), int(r.X1+0.999), int(r.Y1+0.999))})
		}
		if !slices.Equal(areas, l.controls) {
			l.controls = areas
			tc.SetControls(areas)
		}
	}
	if l.menuBar != nil {
		if m := l.win.SystemMenus(); !reflect.DeepEqual(m, l.menus) {
			l.menus = m
			l.menuBar.SetMenu(m)
		}
	}
	s, ok := l.win.TextInput()
	var in *platform.TextInputState
	if ok {
		r := s.Caret
		in = &platform.TextInputState{Kind: s.Kind, Surrounding: s.Surrounding,
			Caret: image.Rect(int(r.X0), int(r.Y0), int(r.X1+0.999), int(r.Y1+0.999))}
		in.Selection.Start, in.Selection.End = s.Start, s.End
	}
	if (in == nil) != (l.input == nil) || in != nil && *in != *l.input {
		l.input = in
		l.pw.SetTextInput(in)
	}
}

// drag hands data dragged over the window to its drop targets and, on a
// drop, reads the data away from the UI goroutine.
func (l *loop) drag(e platform.DragEvent) {
	dr, ok := l.pw.(platform.Dragger)
	if !ok {
		return
	}
	s := l.scale
	a := l.win.Drag(ui.DragEvent{Kind: e.Kind, Pos: paint.Pt(e.X/s, e.Y/s), Types: e.Types, Actions: e.Actions})
	switch e.Kind {
	case platform.DragEnter, platform.DragMove:
		dr.AcceptDrop(a)
	case platform.DragDrop:
		if a == ui.DropNone {
			dr.FinishDrop()
			return
		}
		go func() {
			var list []byte
			var text string
			if slices.Contains(e.Types, platform.MimeURIList) {
				list, _ = dr.ReadDrop(platform.MimeURIList)
			}
			for _, m := range []string{platform.MimeText, "text/plain"} {
				if slices.Contains(e.Types, m) {
					b, _ := dr.ReadDrop(m)
					text = string(bytes.ToValidUTF8(b, []byte("\uFFFD")))
					break
				}
			}
			dr.FinishDrop()
			d := ui.ParseDrop(list, text)
			ui.Update(func() { l.win.Dropped(d) })
		}()
	}
}

// dragMimes offers dragged data in the standard MIME types.
func dragMimes(d ui.DragData) map[string][]byte {
	m := map[string][]byte{}
	if len(d.Paths) > 0 {
		m[platform.MimeURIList] = ui.URIList(d.Paths)
	}
	text := d.Text
	if text == "" {
		text = strings.Join(d.Paths, "\n")
	}
	if text != "" {
		m[platform.MimeText] = []byte(text)
		m["text/plain"] = []byte(text)
	}
	return m
}

// framed draws a frame around root where the system leaves the window
// without one and the application did not ask to draw it: a title bar
// with the window's buttons, and edges to resize it by.
type framed struct {
	root  ui.Component
	title string
}

// Build implements ui.Component.
func (f framed) Build() ui.Node {
	return ui.Builder(func(cx *ui.Ctx) ui.Node {
		body := f.root.Build()
		if cx.Env().Frame == nil {
			return body
		}
		bar := ui.Builder(func(cx *ui.Ctx) ui.Node {
			return m3.TitleBar{Title: f.title, WindowButtons: true, Color: theme.Of(cx).Colors.SurfaceContainer}
		})
		col := ui.Column(bar, ui.Expanded(body))
		col.Cross = ui.Stretch
		return m3.ResizeEdges{Child: col}
	})
}
