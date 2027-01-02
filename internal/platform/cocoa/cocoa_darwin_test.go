package cocoa

import (
	"errors"
	"image"
	"image/color"
	"math"
	"os"
	"runtime"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"
	"unsafe"

	"github.com/ebitengine/purego"
	"github.com/ebitengine/purego/objc"
	"golang.org/x/text/unicode/norm"

	"github.com/mago-ui/mago/internal/platform"
)

// These tests open real windows, so they need a user logged in to the
// desktop (GitHub's macOS runners have one). Input is made as NSEvents
// and handed to the window and the view the way AppKit does: every
// Objective-C signature of the driver that is easy to get wrong without
// a compiler is called from the outside at least once.

// mainCalls runs functions on the process's main thread: AppKit works
// only there, and tests run on goroutines of their own.
var mainCalls = make(chan func())

func TestMain(m *testing.M) {
	code := make(chan int)
	go func() { code <- m.Run() }()
	for { // on the main thread: the package's init locked this goroutine to it
		select {
		case fn := <-mainCalls:
			fn()
		case c := <-code:
			os.Exit(c)
		}
	}
}

// run runs fn as an application of a new driver. In fn use t.Error and
// return, not t.Fatal: it is not the test's goroutine.
func run(t *testing.T, fn func(d *Driver)) {
	t.Helper()
	d := New()
	done := make(chan error, 1)
	mainCalls <- func() { done <- d.Run(func() { fn(d) }) }
	if err := <-done; err != nil {
		t.Fatal(err)
	}
}

// next returns the first event of type T that matches, skipping others.
func next[T platform.Event](t *testing.T, d *Driver, match func(T) bool) T {
	t.Helper()
	timeout := time.After(5 * time.Second)
	for {
		select {
		case e := <-d.Events():
			if v, ok := e.(T); ok && (match == nil || match(v)) {
				return v
			}
		case <-timeout:
			var zero T
			t.Errorf("no %T event", zero)
			return zero
		}
	}
}

// open opens a window and waits for its first ConfigEvent.
func open(t *testing.T, d *Driver, o platform.Options) (*Window, platform.ConfigEvent) {
	t.Helper()
	pw, err := d.NewWindow(o)
	if err != nil {
		t.Error(err)
		return nil, platform.ConfigEvent{}
	}
	return pw.(*Window), next[platform.ConfigEvent](t, d, nil)
}

// onMain runs fn on the main thread, in an autorelease pool.
func onMain(t *testing.T, d *Driver, fn func()) {
	t.Helper()
	if err := d.call(fn); err != nil {
		t.Error(err)
	}
}

// keyEvent makes a key event of the window. Main thread.
func keyEvent(w *Window, typ, flags uint, chars string, repeat bool, code uint16) objc.ID {
	args := []any{typ, CGPoint{}, flags, 0.0, objc.Send[int](w.win, sel("windowNumber")), objc.ID(0),
		nsString(chars), nsString(chars)}
	if runtime.GOARCH == "arm64" {
		// The last two go on the stack, which macOS packs on arm64 and
		// purego does not for variadic calls: a byte, then the code at
		// offset 2.
		last := uint64(code) << 16
		if repeat {
			last |= 1
		}
		args = append(args, last)
	} else {
		args = append(args, repeat, code)
	}
	return class("NSEvent").Send(sel("keyEventWithType:location:modifierFlags:timestamp:windowNumber:context:characters:charactersIgnoringModifiers:isARepeat:keyCode:"), args...)
}

// mouseEvent makes a mouse event at x, y in points from the top-left
// corner of the content. Main thread.
func mouseEvent(w *Window, typ uint, x, y float64) objc.ID {
	h := objc.Send[CGRect](w.view, sel("bounds")).Size.Height
	return class("NSEvent").Send(sel("mouseEventWithType:location:modifierFlags:timestamp:windowNumber:context:eventNumber:clickCount:pressure:"),
		typ, CGPoint{x, h - y}, uint(0), 0.0, objc.Send[int](w.win, sel("windowNumber")), objc.ID(0), 0, 1, float32(1))
}

// NSEventType values.
const (
	evLeftDown  = 1
	evLeftUp    = 2
	evMoved     = 5
	evKeyDown   = 10
	evKeyUp     = 11
	evFlagsEdit = 12
)

func TestWindow(t *testing.T) {
	run(t, func(d *Driver) {
		w, c := open(t, d, platform.Options{Title: "mago test", Size: image.Pt(300, 200), MinSize: image.Pt(50, 40)})
		if w == nil {
			return
		}
		defer w.Close()
		if c.Scale < 1 || c.Width != int(math.Round(300*float64(c.Scale))) || c.Height != int(math.Round(200*float64(c.Scale))) {
			t.Errorf("config %dx%d scale %v, want 300x200 points", c.Width, c.Height, c.Scale)
		}
		if c.ClientDecorated || !c.SystemButtons.Empty() {
			t.Errorf("a system title bar reported as the application's: %+v", c)
		}
		next[platform.FrameEvent](t, d, nil)
		if !present(t, w) {
			return
		}
		checkFrame(t, d, w)

		// A second frame: the first one is kept, so nothing is stale.
		w.Invalidate()
		next[platform.FrameEvent](t, d, nil)
		if b, err := w.Buffer(); err != nil || b.Stale != nil {
			t.Errorf("second buffer stale %v (%v)", b, err)
		}
		if err := w.Present(nil); err != nil {
			t.Error(err)
		}

		// An animation gets the screen's rate, not all the processor has.
		var interval time.Duration
		onMain(t, d, func() { interval = refreshInterval() })
		const span = 500 * time.Millisecond
		frames := 0
		for end := time.After(span); end != nil; {
			w.Invalidate()
			select {
			case e := <-d.Events():
				if _, ok := e.(platform.FrameEvent); ok {
					frames++
				}
			case <-end:
				end = nil
			}
		}
		t.Logf("%d frames in %v at %v a frame", frames, span, interval)
		if most := int(span/interval) + 2; frames > most || frames < 3 {
			t.Errorf("%d frames in %v, want at most %d", frames, span, most)
		}

		w.SetTitle("mago test: переименовано")
		onMain(t, d, func() {
			if s := goString(w.win.Send(sel("title"))); s != "mago test: переименовано" {
				t.Errorf("title %q", s)
			}
		})

		// Resize: a ConfigEvent at the new size, then a frame.
		onMain(t, d, func() { w.win.Send(sel("setContentSize:"), CGSize{400, 260}) })
		want := int(math.Round(400 * float64(c.Scale)))
		c2 := next(t, d, func(e platform.ConfigEvent) bool { return e.Width == want })
		next[platform.FrameEvent](t, d, nil)
		if b, err := w.Buffer(); err != nil || b.Width != c2.Width || b.Height != c2.Height || len(b.Stale) != 1 {
			t.Errorf("buffer after the resize: %+v (%v)", b, err)
		}
		if err := w.Present(nil); err != nil {
			t.Error(err)
		}

		// The close button and ⌘Q ask the application.
		onMain(t, d, func() { w.win.Send(sel("performClose:"), objc.ID(0)) })
		next[platform.CloseRequestEvent](t, d, nil)
		onMain(t, d, func() {
			if r := objc.Send[uint](d.delegate, sel("applicationShouldTerminate:"), d.app); r != 0 {
				t.Errorf("applicationShouldTerminate: %d, want NSTerminateCancel", r)
			}
		})
		next[platform.QuitRequestEvent](t, d, nil)

		w.Close()
		if _, err := w.Buffer(); !errors.Is(err, errClosed) {
			t.Errorf("Buffer after Close: %v", err)
		}
	})
}

// The test frame: the top half in one color, the bottom in another.
var (
	topColor    = color.RGBA{0x20, 0x40, 0x80, 0xff}
	bottomColor = color.RGBA{0xc0, 0x60, 0x10, 0xff}
)

func present(t *testing.T, w *Window) bool {
	t.Helper()
	b, err := w.Buffer()
	if err != nil {
		t.Error(err)
		return false
	}
	if len(b.Stale) != 1 || b.Stale[0] != image.Rect(0, 0, b.Width, b.Height) {
		t.Errorf("first buffer stale %v", b.Stale)
	}
	for y := range b.Height {
		c := topColor
		if y >= b.Height/2 {
			c = bottomColor
		}
		row := b.Pix[y*b.Stride:]
		for x := range b.Width {
			row[x*4], row[x*4+1], row[x*4+2] = c.B, c.G, c.R
		}
	}
	if err := w.Present(nil); err != nil {
		t.Error(err)
		return false
	}
	return true
}

// checkFrame draws the view's layer into a bitmap and compares colors:
// the channel order, the orientation and that the frame got there.
// Reading the screen itself would need the user's permission.
func checkFrame(t *testing.T, d *Driver, w *Window) {
	t.Helper()
	var cgBitmapContextCreate func(data unsafe.Pointer, w, h, bits, stride int, space uintptr, info uint32) uintptr
	var cgContextRelease func(uintptr)
	onMain(t, d, func() {
		lib, err := purego.Dlopen("/System/Library/Frameworks/CoreGraphics.framework/CoreGraphics", purego.RTLD_NOW)
		if err != nil {
			t.Error(err)
			return
		}
		purego.RegisterLibFunc(&cgBitmapContextCreate, lib, "CGBitmapContextCreate")
		purego.RegisterLibFunc(&cgContextRelease, lib, "CGContextRelease")
		img := image.NewRGBA(image.Rect(0, 0, 300, 200))                                           // a pixel per point
		cx := cgBitmapContextCreate(unsafe.Pointer(&img.Pix[0]), 300, 200, 8, img.Stride, srgb, 1) // kCGImageAlphaPremultipliedLast
		if cx == 0 {
			t.Error("CGBitmapContextCreate failed")
			return
		}
		w.layer.Send(sel("renderInContext:"), cx)
		cgContextRelease(cx)
		for _, p := range []struct {
			at   image.Point
			want color.RGBA
		}{{image.Pt(150, 40), topColor}, {image.Pt(150, 160), bottomColor}} {
			if got := img.RGBAAt(p.at.X, p.at.Y); !near(got, p.want) {
				t.Errorf("pixel %v is %v, want %v", p.at, got, p.want)
			}
		}
	})
}

func near(a, b color.RGBA) bool {
	d := func(x, y uint8) bool { return max(x, y)-min(x, y) <= 3 }
	return d(a.R, b.R) && d(a.G, b.G) && d(a.B, b.B) && d(a.A, b.A)
}

func TestInput(t *testing.T) {
	run(t, func(d *Driver) {
		w, c := open(t, d, platform.Options{Title: "mago input test", Size: image.Pt(300, 200)})
		if w == nil {
			return
		}
		defer w.Close()
		s := c.Scale

		// Keys, without a text field: a press gives the key and its text.
		onMain(t, d, func() {
			w.win.Send(sel("sendEvent:"), keyEvent(w, evKeyDown, 0, "a", false, 0x00))
			w.win.Send(sel("sendEvent:"), keyEvent(w, evKeyDown, 0, "a", true, 0x00))
			w.win.Send(sel("sendEvent:"), keyEvent(w, evKeyUp, 0, "a", false, 0x00))
			w.win.Send(sel("sendEvent:"), keyEvent(w, evKeyDown, 0, "\uf702", false, 0x7b)) // ←: a key, no text
			w.win.Send(sel("sendEvent:"), keyEvent(w, evKeyUp, 0, "\uf702", false, 0x7b))
		})
		if k := next[platform.KeyEvent](t, d, nil); k.Key != platform.KeyA || !k.Pressed || k.Repeat || k.Logical == 0 {
			t.Errorf("press %+v", k) // Logical follows the current layout
		}
		if x := next[platform.TextEvent](t, d, nil); x.Text != "a" {
			t.Errorf("text %q", x.Text)
		}
		if k := next[platform.KeyEvent](t, d, nil); k.Key != platform.KeyA || !k.Pressed || !k.Repeat {
			t.Errorf("repeat %+v", k)
		}
		if k := next[platform.KeyEvent](t, d, nil); k.Key != platform.KeyA || k.Pressed {
			t.Errorf("release %+v", k)
		}
		if k := next[platform.KeyEvent](t, d, nil); k.Key != platform.KeyLeft || !k.Pressed {
			t.Errorf("left %+v", k)
		}

		// The application gets Command key releases, which AppKit keeps.
		onMain(t, d, func() {
			w.view.Send(sel("keyDown:"), keyEvent(w, evKeyDown, flagCommand, "k", false, 0x28))
			w.view.Send(sel("keyUp:"), keyEvent(w, evKeyUp, flagCommand, "k", false, 0x28))
		})
		for _, pressed := range []bool{true, false} {
			k := next(t, d, func(k platform.KeyEvent) bool { return k.Key == platform.KeyK })
			if k.Pressed != pressed || k.Mods&platform.ModSuper == 0 {
				t.Errorf("⌘K %+v, want pressed %v", k, pressed)
			}
		}

		// Modifier keys come as flags.
		onMain(t, d, func() {
			w.view.Send(sel("flagsChanged:"), keyEvent(w, evFlagsEdit, flagShift|0x0002, "", false, 0x38))
			w.view.Send(sel("flagsChanged:"), keyEvent(w, evFlagsEdit, 0, "", false, 0x38))
		})
		for _, pressed := range []bool{true, false} {
			if k := next[platform.KeyEvent](t, d, nil); k.Key != platform.KeyShiftLeft || k.Pressed != pressed {
				t.Errorf("shift %+v, want pressed %v", k, pressed)
			}
		}

		// The mouse: positions are pixels from the top-left corner.
		onMain(t, d, func() {
			w.view.Send(sel("mouseMoved:"), mouseEvent(w, evMoved, 100, 60))
			w.win.Send(sel("sendEvent:"), mouseEvent(w, evLeftDown, 110, 70))
			w.win.Send(sel("sendEvent:"), mouseEvent(w, evLeftUp, 110, 70))
		})
		// The real pointer may be over the window too and send its own
		// events: look for the ones made here.
		at := func(kind platform.PointerKind, x, y float32) platform.PointerEvent {
			return next(t, d, func(p platform.PointerEvent) bool { return p.Kind == kind && p.X == x*s && p.Y == y*s })
		}
		at(platform.PointerMove, 100, 60)
		if p := at(platform.PointerPress, 110, 70); p.Button != platform.ButtonLeft || p.Buttons != platform.ButtonLeft {
			t.Errorf("press %+v", p)
		}
		if p := at(platform.PointerRelease, 110, 70); p.Button != platform.ButtonLeft || p.Buttons != 0 {
			t.Errorf("release %+v", p)
		}

		// A wheel notch up shows what is above: a negative delta.
		onMain(t, d, func() {
			lib, err := purego.Dlopen("/System/Library/Frameworks/CoreGraphics.framework/CoreGraphics", purego.RTLD_NOW)
			if err != nil {
				t.Error(err)
				return
			}
			var wheel func(source uintptr, units, wheels uint32, lines int32) uintptr
			purego.RegisterLibFunc(&wheel, lib, "CGEventCreateScrollWheelEvent")
			ev := wheel(0, 1, 1, 1) // kCGScrollEventUnitLine, one wheel
			w.view.Send(sel("scrollWheel:"), class("NSEvent").Send(sel("eventWithCGEvent:"), ev))
			cfRelease(ev)
		})
		if e := next[platform.ScrollEvent](t, d, nil); e.DY >= 0 || e.DX != 0 || e.Unit != platform.ScrollLines {
			t.Errorf("wheel %+v", e)
		}
	})
}

// TestTextInput is the input method's side of NSTextInputClient: the
// methods with ranges and rectangles, which go by value.
func TestTextInput(t *testing.T) {
	run(t, func(d *Driver) {
		w, c := open(t, d, platform.Options{Title: "mago text test", Size: image.Pt(300, 200)})
		if w == nil {
			return
		}
		defer w.Close()
		px := func(v int) int { return int(float32(v) * c.Scale) }
		st := platform.TextInputState{Surrounding: "жук", Caret: image.Rect(px(40), px(50), px(42), px(70))}
		st.Selection.Start, st.Selection.End = 4, 4 // after two letters of two bytes
		w.SetTextInput(&st)

		none := _NSRange{nsNotFound, 0}
		onMain(t, d, func() {
			if r := objc.Send[_NSRange](w.view, sel("selectedRange")); r != (_NSRange{2, 0}) {
				t.Errorf("selectedRange %v", r)
			}
			if r := objc.Send[_NSRange](w.view, sel("markedRange")); r != none {
				t.Errorf("markedRange without a preedit %v", r)
			}
			w.view.Send(sel("setMarkedText:selectedRange:replacementRange:"), nsString("にほ"), _NSRange{1, 1}, none)
			if !objc.Send[bool](w.view, sel("hasMarkedText")) {
				t.Error("hasMarkedText is false")
			}
			if r := objc.Send[_NSRange](w.view, sel("markedRange")); r != (_NSRange{2, 2}) {
				t.Errorf("markedRange %v", r)
			}
			// The caret on the screen: y goes up from the bottom.
			content := objc.Send[CGRect](w.win, sel("convertRectToScreen:"),
				objc.Send[CGRect](w.view, sel("convertRect:toView:"), objc.Send[CGRect](w.view, sel("bounds")), objc.ID(0)))
			want := CGRect{CGPoint{content.Origin.X + 40, content.Origin.Y + 200 - 70}, CGSize{2, 20}}
			if r := objc.Send[CGRect](w.view, sel("firstRectForCharacterRange:actualRange:"), _NSRange{2, 2}, uintptr(0)); r != want {
				t.Errorf("caret on the screen %v, want %v", r, want)
			}
			w.view.Send(sel("insertText:replacementRange:"), nsString("日本"), none)
			if objc.Send[bool](w.view, sel("hasMarkedText")) {
				t.Error("hasMarkedText after the text")
			}
		})
		if e := next[platform.PreeditEvent](t, d, nil); e.Text != "にほ" || e.CaretStart != 3 || e.CaretEnd != 6 {
			t.Errorf("preedit %+v", e)
		}
		if e := next[platform.TextEvent](t, d, nil); e.Text != "日本" {
			t.Errorf("text %q", e.Text)
		}
		w.SetTextInput(&platform.TextInputState{Kind: platform.InputPassword})
		w.SetTextInput(nil)
		onMain(t, d, func() {
			if r := objc.Send[_NSRange](w.view, sel("selectedRange")); r != none {
				t.Errorf("selectedRange without a field %v", r)
			}
		})
	})
}

func TestCustomTitleBar(t *testing.T) {
	run(t, func(d *Driver) {
		w, c := open(t, d, platform.Options{Title: "mago title bar test", Size: image.Pt(400, 200), CustomTitleBar: true})
		if w == nil {
			return
		}
		defer w.Close()
		if !c.ClientDecorated || !c.SystemEdges {
			t.Errorf("config %+v", c)
		}
		// The content starts at the top of the window, under the system's
		// buttons at the top left.
		b, limit := c.SystemButtons, image.Rect(0, 0, int(120*c.Scale), int(60*c.Scale))
		if b.Empty() || !b.In(limit) {
			t.Errorf("system buttons %v, want them in %v", b, limit)
		}
		onMain(t, d, func() {
			frame := objc.Send[CGRect](w.win, sel("frame"))
			if view := objc.Send[CGRect](w.view, sel("frame")); view.Size != frame.Size {
				t.Errorf("the content is %v in a window of %v", view.Size, frame.Size)
			}
		})
	})
}

func TestMenu(t *testing.T) {
	run(t, func(d *Driver) {
		d.SetMenu([]platform.Menu{{Title: "Файл", Items: []platform.MenuItem{
			{ID: 7, Title: "Открыть", Rune: 'o', Mods: platform.ModSuper},
			{ID: 8, Title: "Недоступно", Disabled: true},
			{ID: 9, Title: "Ещё", Items: []platform.MenuItem{{ID: 10, Title: "Внутри", Checked: true}}},
			{ID: 11, Title: "Выйти", Role: platform.RoleQuit, Rune: 'q', Mods: platform.ModSuper},
		}}})
		item := func(menu objc.ID, i int) objc.ID { return menu.Send(sel("itemAtIndex:"), i) }
		onMain(t, d, func() {
			bar := d.app.Send(sel("mainMenu"))
			if n := objc.Send[int](bar, sel("numberOfItems")); n != 3 { // application, Файл, Window
				t.Errorf("%d menus in the bar", n)
				return
			}
			app := item(bar, 0).Send(sel("submenu"))
			quit := item(app, objc.Send[int](app, sel("numberOfItems"))-1)
			if s, n := goString(quit.Send(sel("title"))), objc.Send[int](quit, sel("tag")); s != "Выйти" || n != 11 {
				t.Errorf("the last item of the application menu is %q, ID %d", s, n)
			}
			file := item(bar, 1).Send(sel("submenu"))
			if n := objc.Send[int](file, sel("numberOfItems")); n != 3 {
				t.Errorf("%d items in the menu", n)
				return
			}
			if it := item(file, 0); goString(it.Send(sel("keyEquivalent"))) != "o" ||
				objc.Send[uint](it, sel("keyEquivalentModifierMask")) != flagCommand {
				t.Error("the item has no ⌘O")
			}
			if objc.Send[bool](item(file, 1), sel("isEnabled")) {
				t.Error("the disabled item is enabled")
			}
			sub := item(file, 2).Send(sel("submenu"))
			if objc.Send[int](item(sub, 0), sel("state")) != 1 {
				t.Error("the checked item is not")
			}
			file.Send(sel("performActionForItemAtIndex:"), 0)
			sub.Send(sel("performActionForItemAtIndex:"), 0)
		})
		for _, id := range []int{7, 10} {
			if e := next[platform.MenuEvent](t, d, nil); e.ID != id {
				t.Errorf("menu event %d, want %d", e.ID, id)
			}
		}
	})
}

// TestClipboardKinds writes files, a secret and data given when pasted,
// reads them back, and hears each change.
func TestClipboardKinds(t *testing.T) {
	run(t, func(d *Driver) {
		c := d.Clipboard()
		dir := t.TempDir()
		files := []string{dir + "/a b.txt", dir + "/Документ"}
		for _, f := range files {
			if err := os.WriteFile(f, nil, 0o600); err != nil {
				t.Error(err)
				return
			}
		}
		if err := c.(platform.FileClipboard).WriteFiles(files); err != nil {
			t.Error(err)
			return
		}
		next[platform.ClipboardEvent](t, d, nil)
		got, err := c.(platform.FileClipboard).ReadFiles()
		if err != nil || len(got) != 2 || !strings.HasSuffix(got[0], "/a b.txt") {
			t.Errorf("files %q, %v", got, err)
		}
		if err := c.(platform.SecretClipboard).WriteSecret("пароль"); err != nil {
			t.Error(err)
			return
		}
		var concealed bool
		onMain(t, d, func() {
			concealed = pasteboard().Send(sel("dataForType:"), nsString(typeConcealed)) != 0
		})
		if s, _ := c.ReadText(); s != "пароль" || !concealed {
			t.Errorf("secret %q, concealed %v", s, concealed)
		}
		var mu sync.Mutex
		asked := 0
		if err := c.(platform.LazyClipboard).WriteLazy([]string{platform.MimeText}, func(string) ([]byte, error) {
			mu.Lock()
			asked++
			mu.Unlock()
			return []byte("по запросу"), nil
		}); err != nil {
			t.Error(err)
			return
		}
		if s, err := c.ReadText(); err != nil || s != "по запросу" {
			t.Errorf("lazy text %q, %v", s, err)
		}
		mu.Lock()
		if asked != 1 {
			t.Errorf("asked %d times", asked)
		}
		mu.Unlock()
		_ = c.WriteText("")
	})
}

func TestClipboard(t *testing.T) {
	run(t, func(d *Driver) {
		c := d.Clipboard()
		saved, savedErr := c.ReadText()
		defer func() {
			if savedErr == nil {
				_ = c.WriteText(saved)
			}
		}()
		if err := c.WriteText("строка 1\nline 2 😀"); err != nil {
			t.Error(err)
			return
		}
		if s, err := c.ReadText(); err != nil || s != "строка 1\nline 2 😀" {
			t.Errorf("text %q %v", s, err)
		}
		m := image.NewNRGBA(image.Rect(0, 0, 4, 3))
		m.SetNRGBA(1, 2, color.NRGBA{10, 200, 30, 255})
		if err := c.WriteImage(m); err != nil {
			t.Error(err)
			return
		}
		if _, err := c.ReadText(); !errors.Is(err, platform.ErrNoData) {
			t.Errorf("text after an image: %v", err)
		}
		got, err := c.ReadImage()
		if err != nil {
			t.Error(err)
			return
		}
		if got.Bounds() != m.Bounds() || got.At(1, 2) != m.At(1, 2) {
			t.Errorf("image %v, pixel %v", got.Bounds(), got.At(1, 2))
		}
	})
}

func TestSettings(t *testing.T) {
	run(t, func(d *Driver) {
		s := d.Settings()
		t.Logf("settings: %+v", s)
		if s.FontSize <= 0 || s.DoubleClick <= 0 || !s.HasAccent {
			t.Errorf("settings %+v", s)
		}
		onMain(t, d, func() {
			if r := refreshInterval(); r <= 0 || r > time.Second/24 {
				t.Errorf("refresh interval %v", r)
			}
		})
	})
}

// TestCapture locks the pointer. A window that is not in the foreground
// gets nothing, which is logged.
func TestCapture(t *testing.T) {
	run(t, func(d *Driver) {
		w, _ := open(t, d, platform.Options{Title: "mago capture test", Size: image.Pt(200, 100)})
		if w == nil {
			return
		}
		defer w.Close()
		onMain(t, d, func() { // every shape is a cursor
			for c := range cursorSelectors {
				t.Logf("cursor %v: %v", c, cursorSelectors[c]) // an exception ends the process
				if nsCursor(c) == 0 {
					t.Errorf("no cursor %v", c)
				}
			}
		})
		cursor := image.NewRGBA(image.Rect(0, 0, 16, 16))
		for i := range cursor.Pix {
			cursor.Pix[i] = 0xff
		}
		w.SetCursorImage(cursor, image.Pt(8, 8))
		w.SetCapture(platform.Capture{Pointer: platform.PointerLock})
		var made, key, locked bool
		onMain(t, d, func() {
			made, key, locked = w.cursorImage != 0, objc.Send[bool](w.win, sel("isKeyWindow")), w.locked
		})
		if !made {
			t.Error("no cursor from the image")
		}
		if locked != key {
			t.Errorf("locked %v in a window with focus %v", locked, key)
		}
		w.SetCapture(platform.Capture{})
		if !key {
			t.Log("not granted: the window is not in the foreground")
			return
		}
		next(t, d, func(e platform.CaptureEvent) bool { return e.Pointer == platform.PointerLock })
		next(t, d, func(e platform.CaptureEvent) bool { return e.Pointer == platform.PointerFree })

		// The keys: granted with the permission for accessibility, or
		// refused as needing it. The system's dialog is not shown.
		tapAsked = true
		w.SetCapture(platform.Capture{Keys: true})
		g := next(t, d, func(e platform.CaptureEvent) bool { return e.Keys || e.NeedsPermission })
		t.Logf("keys: %+v", g)
		// A key through the tap goes to the window and not on.
		var taken uintptr = 1
		onMain(t, d, func() {
			cg, err := purego.Dlopen("/System/Library/Frameworks/CoreGraphics.framework/CoreGraphics", purego.RTLD_NOW)
			if err != nil || loadTap() != nil {
				t.Error(err, tapErr)
				return
			}
			var keyboard func(source uintptr, code uint16, down bool) uintptr
			purego.RegisterLibFunc(&keyboard, cg, "CGEventCreateKeyboardEvent")
			ev := keyboard(0, 0x30, true) // Tab
			defer cfRelease(ev)
			d.tapWin = w
			if objc.Send[bool](d.app, sel("isActive")) {
				taken = tapEvent(0, cgEventKeyDown, ev, 0)
			}
		})
		if taken == 0 {
			next(t, d, func(e platform.KeyEvent) bool { return e.Key == platform.KeyTab && e.Pressed })
		} else {
			t.Log("the application is not active: the tap lets keys go")
		}
		w.SetCapture(platform.Capture{})
		next(t, d, func(e platform.CaptureEvent) bool { return !e.Keys && !e.NeedsPermission })
	})
}

// dropPasteboard is what the test's NSDraggingInfo carries.
var dropPasteboard objc.ID

var registerDraggingInfo = sync.OnceValue(func() error {
	_, err := objc.RegisterClass("MagoTestDraggingInfo", objc.GetClass("NSObject"), nil, nil, []objc.MethodDef{
		{Cmd: sel("draggingPasteboard"), Fn: func(objc.ID, objc.SEL) objc.ID { return dropPasteboard }},
		{Cmd: sel("draggingSourceOperationMask"), Fn: func(objc.ID, objc.SEL) uint { return dragOpCopy | dragOpMove }},
		{Cmd: sel("draggingLocation"), Fn: func(objc.ID, objc.SEL) CGPoint { return CGPoint{30, 200 - 40} }},
	})
	return err
})

// TestDrop drags a file over the window, with an object in
// the place of AppKit's NSDraggingInfo.
func TestDrop(t *testing.T) {
	run(t, func(d *Driver) {
		w, c := open(t, d, platform.Options{Title: "mago drop test", Size: image.Pt(300, 200)})
		if w == nil {
			return
		}
		defer w.Close()
		const path = "/tmp/mago файл 1.txt"
		var info, pb objc.ID
		onMain(t, d, func() {
			pb = retain(class("NSPasteboard").Send(sel("pasteboardWithUniqueName")))
			dropPasteboard = pb
			if err := registerDraggingInfo(); err != nil {
				t.Error(err)
				return
			}
			info = newObject("MagoTestDraggingInfo")
			pb.Send(sel("clearContents"))
			if !objc.Send[bool](pb, sel("writeObjects:"), nsArray(class("NSURL").Send(sel("fileURLWithPath:"), nsString(path)))) {
				t.Error("the pasteboard did not take the file")
			}
			// The answer to an event comes with the next one.
			if op := objc.Send[uint](w.view, sel("draggingEntered:"), info); op != dragOpNone {
				t.Errorf("entered: operation %d before an answer", op)
			}
		})
		if info == 0 {
			return
		}
		defer onMain(t, d, func() {
			pb.Send(sel("releaseGlobally"))
			release(pb)
			release(info)
		})
		e := next[platform.DragEvent](t, d, nil)
		if e.Kind != platform.DragEnter || e.X != 30*c.Scale || e.Y != 40*c.Scale ||
			!slices.Contains(e.Types, platform.MimeURIList) || e.Actions != platform.DropCopy|platform.DropMove {
			t.Errorf("enter %+v", e)
		}
		w.AcceptDrop(platform.DropCopy)
		onMain(t, d, func() {
			if op := objc.Send[uint](w.view, sel("draggingUpdated:"), info); op != dragOpCopy {
				t.Errorf("updated: operation %d, want copy", op)
			}
			if !objc.Send[bool](w.view, sel("performDragOperation:"), info) {
				t.Error("the drop was refused")
			}
		})
		next(t, d, func(e platform.DragEvent) bool { return e.Kind == platform.DragDrop })
		data, err := w.ReadDrop(platform.MimeURIList)
		// NSURL decomposes the letters of file paths (й is и and a breve),
		// as macOS names files; the driver passes the path on as it is.
		if _, paths := platform.URIPaths(data); err != nil || len(paths) != 1 || norm.NFC.String(paths[0]) != path {
			t.Errorf("dropped %+q (%v)", paths, err)
		}
		w.FinishDrop()
		if _, err := w.ReadDrop(platform.MimeURIList); !errors.Is(err, platform.ErrNoData) {
			t.Errorf("ReadDrop after FinishDrop: %v", err)
		}
	})
}

// TestSession posts sleep and wake to the workspace's center, which is
// the program's own, and calls the delegate with the lock's
// notifications as the distributed center would: posting there would
// tell every program on the computer.
func TestSession(t *testing.T) {
	run(t, func(d *Driver) {
		onMain(t, d, func() {
			ws := class("NSWorkspace").Send(sel("sharedWorkspace")).Send(sel("notificationCenter"))
			for _, n := range []string{"NSWorkspaceWillSleepNotification", "NSWorkspaceDidWakeNotification"} {
				ws.Send(sel("postNotificationName:object:"), nsString(n), objc.ID(0))
			}
			for _, n := range []string{"com.apple.screenIsLocked", "com.apple.screenIsUnlocked"} {
				note := class("NSNotification").Send(sel("notificationWithName:object:"), nsString(n), objc.ID(0))
				d.delegate.Send(sel("sessionChanged:"), note)
			}
		})
		for _, want := range []platform.SessionChange{platform.SessionSleep, platform.SessionWake,
			platform.SessionLock, platform.SessionUnlock} {
			if e := next[platform.SessionEvent](t, d, nil); e.Change != want {
				t.Errorf("%v, want %v", e.Change, want)
			}
		}
		if idle, ok := d.IdleTime(); !ok || idle < 0 {
			t.Errorf("idle %v, %v", idle, ok)
		} else {
			t.Logf("idle %v", idle)
		}
	})
}
