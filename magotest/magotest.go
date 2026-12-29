// Package magotest runs a Mago window inside a Go test: no OS, no
// screen, a clock the test moves, and the software renderer for
// snapshots. Tests find widgets the way screen readers do, by role and
// label, and act on them as a user would.
//
//	func TestSave(t *testing.T) {
//		app := &Editor{}
//		w := magotest.New(t, app, magotest.Options{})
//		w.Click(w.Get(ui.RoleTextField, "Name"))
//		w.Type("srv-01")
//		w.Press(key.Enter)
//		w.Click(w.Get(ui.RoleButton, "Save"))
//		if app.saved != "srv-01" {
//			t.Errorf("saved %q", app.saved)
//		}
//		w.Snapshot("saved")
//	}
//
// Menu chooses items of the application's menu by their labels, in the
// drawn menu bar or the system's (Options.SystemMenu); DropFiles and
// DropText drop data from another application on a widget; Dragged and
// EndDrag see and end what the application drags out.
//
// Text is set in the Noto Sans that the package carries (OFL), so
// snapshots come out the same on every machine; Options.Fonts gives
// others, such as the application's own.
package magotest

import (
	"bytes"
	"embed"
	"flag"
	"fmt"
	"image"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/mago-ui/mago/internal/gpu/soft"
	"github.com/mago-ui/mago/internal/platform"
	"github.com/mago-ui/mago/paint"
	"github.com/mago-ui/mago/text"
	"github.com/mago-ui/mago/theme"
	"github.com/mago-ui/mago/ui"
	"github.com/mago-ui/mago/ui/key"
)

//go:embed fonts/*.ttf
var fontFiles embed.FS

var (
	fontsOnce sync.Once
	fonts     *text.Fonts
	fontsErr  error
)

// Fonts returns the fonts tests use: Noto Sans regular, bold and italic.
// Add the application's own to a copy with text.Fonts.Add.
func Fonts() (*text.Fonts, error) {
	fontsOnce.Do(func() {
		fs := text.NewFonts()
		entries, _ := fontFiles.ReadDir("fonts")
		for _, e := range entries {
			data, err := fontFiles.ReadFile("fonts/" + e.Name())
			if err == nil {
				err = fs.Add(data)
			}
			if err != nil {
				fontsErr = fmt.Errorf("magotest: font %s: %w", e.Name(), err)
				return
			}
		}
		fonts = fs
	})
	return fonts, fontsErr
}

// Options describe the window of a test. The zero value is an 800×600
// light window at scale 1 that behaves as on Linux, without a blinking
// caret.
type Options struct {
	Width, Height float32
	Scale         float32 // device pixels per logical pixel; 1 if 0
	Dark          bool
	// Platform picks the behavior: "linux", "windows", "darwin".
	Platform     string
	Locale       ui.Locale // zero: the default (English, left to right)
	TextScale    float32
	ReduceMotion bool
	// Fonts replaces the package's fonts.
	Fonts *text.Fonts
	// Testdata is the folder of snapshots, "testdata" if empty.
	Testdata string
	// SystemMenu plays a system with a menu bar of its own (macOS): the
	// application's menu (ui.AppMenu) is not drawn in the window.
	SystemMenu bool
}

// Window is a window in a test. Its time starts at 0 and moves 16 ms a
// frame; every action draws a frame after it, so semantics and pixels
// are current.
type Window struct {
	*ui.Window
	t      testing.TB
	o      Options
	now    time.Duration
	pixels *paint.List
	// The drag out the application started, until EndDrag.
	dragging bool
	dragData ui.DragData
	dragEnd  func(ui.DropAction)
	closed   bool
}

// FrameInterval is the time between two frames.
const FrameInterval = 16 * time.Millisecond

// New opens a window over root and draws its first frame.
func New(t testing.TB, root ui.Component, o Options) *Window {
	t.Helper()
	if o.Width <= 0 {
		o.Width = 800
	}
	if o.Height <= 0 {
		o.Height = 600
	}
	if o.Scale <= 0 {
		o.Scale = 1
	}
	if o.Platform == "" {
		o.Platform = "linux"
	}
	if o.Testdata == "" {
		o.Testdata = "testdata"
	}
	fs := o.Fonts
	if fs == nil {
		var err error
		if fs, err = Fonts(); err != nil {
			t.Fatal(err)
		}
	}
	b := ui.BehaviorFor(o.Platform)
	b.CaretBlink = 0 // a caret that blinks makes snapshots flaky
	c := theme.Default(o.Dark).Colors
	env := &ui.Env{Fonts: fs, Behavior: b, Dark: o.Dark, ReduceMotion: o.ReduceMotion, TextScale: o.TextScale,
		Locale: o.Locale, Background: c.Surface, TextColor: c.OnSurface, SystemMenu: o.SystemMenu}
	w := &Window{Window: ui.NewWindow(root, env), t: t, o: o}
	env.Close = func() { w.closed = true }
	env.StartDrag = func(d ui.DragData, onEnd func(ui.DropAction)) error {
		w.dragging, w.dragData, w.dragEnd = true, d, onEnd
		return nil
	}
	w.Window.Resize(ui.Size{W: o.Width, H: o.Height}, o.Scale)
	w.Frame()
	return w
}

// Now is the window's clock.
func (w *Window) Now() time.Duration { return w.now }

// Frame moves the clock by a frame and draws one.
func (w *Window) Frame() {
	w.now += FrameInterval
	w.pixels, _ = w.Window.Frame(w.now)
}

// Advance moves the clock by d, drawing the frames on the way, as a
// running application would: timers fire, animations run.
func (w *Window) Advance(d time.Duration) {
	end := w.now + d
	for w.now+FrameInterval <= end {
		w.Frame()
	}
	w.now = end
}

// Settle draws frames until nothing animates: menus have opened, ripples
// have faded. What never ends, such as a progress indicator, runs for two
// seconds of window time. Timers further off stay ahead (a caret's blink,
// a tooltip, a snackbar that closes itself): Advance reaches them.
func (w *Window) Settle() {
	w.Frame()
	for end := w.now + 2*time.Second; w.now < end; {
		t, waits := w.Wake()
		if !w.NeedsFrame() && (!waits || t > w.now+FrameInterval) {
			return
		}
		w.Frame()
	}
}

// RequestClose plays the user's asking to close the window (its close
// button, Alt+F4, ⌘Q): the window's ui.CloseGuard answers, and the window
// closes unless it says no. It draws a frame after.
func (w *Window) RequestClose() {
	if w.Window.RequestClose() {
		w.closed = true
	}
	w.Frame()
}

// Closed reports whether the window has closed: the user's request was
// granted, or the application called Env.Close.
func (w *Window) Closed() bool { return w.closed }

// ChangeSession plays a change to the user's session (the screen locks,
// the computer sleeps) to the window's ui.OnSession nodes, and draws a
// frame.
func (w *Window) ChangeSession(c ui.SessionChange) {
	w.SessionChanged(c)
	w.Frame()
}

// SetIdleTime makes Env.IdleTime report that the user has been away
// for t.
func (w *Window) SetIdleTime(t time.Duration) {
	w.Env().IdleTime = func() (time.Duration, bool) { return t, true }
}

// Resize changes the window's size.
func (w *Window) Resize(width, height float32) {
	w.o.Width, w.o.Height = width, height
	w.Window.Resize(ui.Size{W: width, H: height}, w.o.Scale)
	w.Frame()
}

// Semantics is the window's semantics tree after the last frame.
func (w *Window) Semantics() *ui.SemNode { return w.Window.Semantics() }

// Find returns the first widget with the role and label, in tree order,
// or nil. ui.RoleNone or "" match any.
func (w *Window) Find(r ui.Role, label string) *ui.SemNode { return w.Semantics().Find(r, label) }

// Get is Find that fails the test, showing the tree, when there is no
// such widget.
func (w *Window) Get(r ui.Role, label string) *ui.SemNode {
	w.t.Helper()
	n := w.Find(r, label)
	if n == nil {
		w.t.Fatalf("magotest: no %v %q in\n%s", r, label, w.Semantics())
	}
	return n
}

// FindText returns the first widget whose label or value contains s, or
// nil.
func (w *Window) FindText(s string) *ui.SemNode {
	var found *ui.SemNode
	var walk func(n *ui.SemNode)
	walk = func(n *ui.SemNode) {
		if found != nil {
			return
		}
		if n.Role != ui.RoleWindow && (strings.Contains(n.Label, s) || strings.Contains(n.Value, s)) {
			found = n
			return
		}
		for _, k := range n.Children {
			walk(k)
		}
	}
	walk(w.Semantics())
	return found
}

// Focused returns the widget with the keyboard focus, or nil.
func (w *Window) Focused() *ui.SemNode {
	var found *ui.SemNode
	var walk func(n *ui.SemNode)
	walk = func(n *ui.SemNode) {
		if n.Focused {
			found = n
		}
		for _, k := range n.Children {
			walk(k)
		}
	}
	walk(w.Semantics())
	return found
}

// center is the middle of a widget.
func center(n *ui.SemNode) paint.Point {
	return paint.Pt((n.Bounds.X0+n.Bounds.X1)/2, (n.Bounds.Y0+n.Bounds.Y1)/2)
}

// Click clicks the middle of a widget with the left mouse button.
func (w *Window) Click(n *ui.SemNode) {
	w.t.Helper()
	if n == nil {
		w.t.Fatal("magotest: Click on nil")
	}
	w.ClickAt(center(n), ui.ButtonLeft)
}

// DoubleClick clicks a widget twice in a row.
func (w *Window) DoubleClick(n *ui.SemNode) {
	w.t.Helper()
	if n == nil {
		w.t.Fatal("magotest: DoubleClick on nil")
	}
	p := center(n)
	w.Event(ui.PointerEvent{Kind: ui.PointerMove, Pos: p, Time: w.now})
	for i := 1; i <= 2; i++ {
		w.Event(ui.PointerEvent{Kind: ui.PointerPress, Pos: p, Button: ui.ButtonLeft, Buttons: ui.ButtonLeft,
			Clicks: i, Time: w.now})
		w.Event(ui.PointerEvent{Kind: ui.PointerRelease, Pos: p, Button: ui.ButtonLeft, Time: w.now})
	}
	w.Frame()
}

// ClickAt moves the mouse to p (window coordinates) and clicks button
// there.
func (w *Window) ClickAt(p paint.Point, button ui.Buttons) {
	w.Event(ui.PointerEvent{Kind: ui.PointerMove, Pos: p, Time: w.now})
	w.Event(ui.PointerEvent{Kind: ui.PointerPress, Pos: p, Button: button, Buttons: button, Clicks: 1, Time: w.now})
	w.Event(ui.PointerEvent{Kind: ui.PointerRelease, Pos: p, Button: button, Time: w.now})
	w.Frame()
}

// Hover moves the mouse over a widget.
func (w *Window) Hover(n *ui.SemNode) {
	w.Event(ui.PointerEvent{Kind: ui.PointerMove, Pos: center(n), Time: w.now})
	w.Frame()
}

// Drag presses the left button at from, moves to to in steps, and lets
// go there.
func (w *Window) Drag(from, to paint.Point) {
	w.Event(ui.PointerEvent{Kind: ui.PointerMove, Pos: from, Time: w.now})
	w.Event(ui.PointerEvent{Kind: ui.PointerPress, Pos: from, Button: ui.ButtonLeft, Buttons: ui.ButtonLeft,
		Clicks: 1, Time: w.now})
	const steps = 8
	for i := 1; i <= steps; i++ {
		f := float32(i) / steps
		p := paint.Pt(from.X+(to.X-from.X)*f, from.Y+(to.Y-from.Y)*f)
		w.Event(ui.PointerEvent{Kind: ui.PointerMove, Pos: p, Buttons: ui.ButtonLeft, Time: w.now})
		w.Frame()
	}
	w.Event(ui.PointerEvent{Kind: ui.PointerRelease, Pos: to, Button: ui.ButtonLeft, Time: w.now})
	w.Frame()
}

// Scroll turns the wheel over a widget by d logical pixels (positive
// down and to the right).
func (w *Window) Scroll(n *ui.SemNode, d paint.Point) {
	w.Event(ui.ScrollEvent{Pos: center(n), Delta: d, Time: w.now})
	w.Frame()
}

// Press presses and releases a key with modifiers held:
// Press(key.Enter), Press(key.C, key.ModCtrl).
func (w *Window) Press(k key.Code, mods ...key.Modifiers) {
	var m key.Modifiers
	for _, x := range mods {
		m |= x
	}
	w.Event(ui.KeyEvent{Key: k, Pressed: true, Mods: m, Time: w.now})
	w.Event(ui.KeyEvent{Key: k, Mods: m, Time: w.now})
	w.Frame()
}

// Type types text into the focused widget, as an input method commits
// it.
func (w *Window) Type(s string) {
	w.Event(ui.TextEvent{Text: s})
	w.Frame()
}

// Focus gives a widget the keyboard focus, as a screen reader does.
func (w *Window) Focus(n *ui.SemNode) { w.act(n, ui.ActionFocus) }

// Activate presses a widget through its semantics, as a screen reader
// does: no pointer, no position.
func (w *Window) Activate(n *ui.SemNode) { w.act(n, ui.ActionActivate) }

func (w *Window) act(n *ui.SemNode, a ui.Action) {
	w.t.Helper()
	if n == nil {
		w.t.Fatal("magotest: action on nil")
	}
	if !w.Act(n.ID, a) {
		w.t.Fatalf("magotest: %v %q does not take the action", n.Role, n.Label)
	}
	w.Frame()
}

// Menu chooses an item of the application's menu (ui.AppMenu) by the
// labels on the way to it, as the user reads them: Menu("File",
// "New"), Menu("View", "Theme", "Dark"). It runs as the system's
// menu bar or the drawn one would; the test fails if the item is
// missing or disabled.
func (w *Window) Menu(path ...string) {
	w.t.Helper()
	items := []platform.MenuItem{}
	for _, m := range w.SystemMenus() {
		if len(path) > 0 && m.Title == path[0] {
			items = m.Items
			break
		}
	}
	if len(path) < 2 || len(items) == 0 {
		w.t.Fatalf("magotest: no menu %q", path)
	}
	for i, label := range path[1:] {
		var it *platform.MenuItem
		for j := range items {
			if items[j].Title == label {
				it = &items[j]
				break
			}
		}
		switch {
		case it == nil:
			w.t.Fatalf("magotest: no menu item %q in %q", label, path[:i+1])
		case it.Disabled:
			w.t.Fatalf("magotest: the menu item %q is disabled", path[:i+2])
		case i == len(path)-2:
			if it.Items != nil {
				w.t.Fatalf("magotest: %q is a submenu", path)
			}
			w.MenuAction(it.ID)
			w.Frame()
			return
		}
		items = it.Items
	}
}

// Dragged returns the data the application dragged out with
// Ctx.StartDrag; ok is false if no drag is going on. EndDrag ends it.
func (w *Window) Dragged() (d ui.DragData, ok bool) { return w.dragData, w.dragging }

// EndDrag ends the drag out as another application's drop would, with
// the action it did (DropNone for a refused or canceled drag).
func (w *Window) EndDrag(a ui.DropAction) {
	w.t.Helper()
	if !w.dragging {
		w.t.Fatal("magotest: EndDrag without a drag")
	}
	f := w.dragEnd
	w.dragging, w.dragData, w.dragEnd = false, ui.DragData{}, nil
	if f != nil {
		f(a)
	}
	w.Frame()
}

// DropFiles drops files from another application on a widget (its drop
// target), offering copy and move; it returns what the target did,
// DropNone if it refused them.
func (w *Window) DropFiles(n *ui.SemNode, paths ...string) ui.DropAction {
	w.t.Helper()
	return w.drop(n, []string{platform.MimeURIList}, platform.URIList(paths), "")
}

// DropText drops text from another application on a widget.
func (w *Window) DropText(n *ui.SemNode, s string) ui.DropAction {
	w.t.Helper()
	return w.drop(n, []string{platform.MimeText, "text/plain"}, nil, s)
}

// drop plays a drag over a widget from another application: it enters,
// moves, and drops where the target accepts.
func (w *Window) drop(n *ui.SemNode, types []string, list []byte, s string) ui.DropAction {
	w.t.Helper()
	if n == nil {
		w.t.Fatal("magotest: drop on nil")
	}
	p := center(n)
	e := ui.DragEvent{Pos: p, Types: types, Actions: ui.DropCopy | ui.DropMove}
	for _, k := range []ui.DragKind{ui.DragEnter, ui.DragMove} {
		e.Kind = k
		w.Window.Drag(e)
		w.Frame()
	}
	e.Kind = ui.DragDrop
	a := w.Window.Drag(e)
	if a != ui.DropNone {
		w.Dropped(ui.ParseDrop(list, s))
	}
	w.Frame()
	return a
}

// Image draws the last frame into an image, in device pixels.
func (w *Window) Image() *image.RGBA {
	pw, ph := int(w.o.Width*w.o.Scale+0.5), int(w.o.Height*w.o.Scale+0.5)
	tg := soft.NewTarget(pw, ph)
	var r soft.Renderer
	r.Render(tg, w.pixels, []image.Rectangle{image.Rect(0, 0, pw, ph)})
	img := image.NewRGBA(image.Rect(0, 0, pw, ph))
	for i := 0; i < len(tg.Pix); i += 4 { // premultiplied BGRA: the window is opaque
		img.Pix[i], img.Pix[i+1], img.Pix[i+2], img.Pix[i+3] = tg.Pix[i+2], tg.Pix[i+1], tg.Pix[i], 0xff
	}
	return img
}

// Updating reports whether snapshots are rewritten rather than
// compared: with MAGOTEST_UPDATE set, or with the test binary's -update
// flag if the package's tests define one.
func Updating() bool {
	if os.Getenv("MAGOTEST_UPDATE") != "" {
		return true
	}
	f := flag.Lookup("update")
	return f != nil && f.Value.String() == "true"
}

// Snapshot compares the window's pixels with testdata/name.png, after
// Settle. It fails the test when more than 0.1% of the pixels differ by
// more than 2 levels, or any by more than 32, and then writes what it
// drew beside the file as name.got.png. When Updating it writes the
// file instead.
func (w *Window) Snapshot(name string) {
	w.t.Helper()
	w.Settle()
	img := w.Image()
	file := filepath.Join(w.o.Testdata, name+".png")
	got := filepath.Join(w.o.Testdata, name+".got.png")
	if Updating() {
		if err := writePNG(file, img); err != nil {
			w.t.Fatal(err)
		}
		_ = os.Remove(got)
		return
	}
	data, err := os.ReadFile(file)
	if err != nil {
		w.t.Fatalf("magotest: %v (set MAGOTEST_UPDATE=1 to create it)", err)
	}
	want, err := png.Decode(bytes.NewReader(data))
	if err != nil {
		w.t.Fatalf("magotest: %s: %v", file, err)
	}
	if msg := compare(want, img); msg != "" {
		_ = writePNG(got, img)
		w.t.Errorf("magotest: snapshot %s: %s; see %s, or set MAGOTEST_UPDATE=1 after an intended change", name, msg, got)
		return
	}
	_ = os.Remove(got)
}

func writePNG(file string, img image.Image) error {
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(file), 0o755); err != nil {
		return err
	}
	return os.WriteFile(file, buf.Bytes(), 0o644)
}

// compare returns why img is not want, or "".
func compare(want image.Image, img *image.RGBA) string {
	if want.Bounds() != img.Bounds() {
		return fmt.Sprintf("size %v, want %v", img.Bounds().Size(), want.Bounds().Size())
	}
	bad, worst := 0, 0
	for y := range img.Rect.Dy() {
		for x := range img.Rect.Dx() {
			r0, g0, b0, _ := want.At(x, y).RGBA()
			p := img.Pix[y*img.Stride+x*4:]
			d := max(absDiff(int(r0>>8), int(p[0])), absDiff(int(g0>>8), int(p[1])), absDiff(int(b0>>8), int(p[2])))
			worst = max(worst, d)
			if d > 2 {
				bad++
			}
		}
	}
	if bad*1000 > img.Rect.Dx()*img.Rect.Dy() || worst > 32 {
		return fmt.Sprintf("%d pixels differ by more than 2, worst by %d", bad, worst)
	}
	return ""
}

func absDiff(a, b int) int {
	if a > b {
		return a - b
	}
	return b - a
}
