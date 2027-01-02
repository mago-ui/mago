package win32

import (
	"errors"
	"image"
	"image/color"
	"math"
	"slices"
	"strings"
	"testing"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"

	"github.com/mago-ui/mago/internal/platform"
)

var procGetWindowRect = user32.NewProc("GetWindowRect")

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
			t.Errorf("no %T event", zero) // not Fatalf: this runs on Run's main goroutine
			return zero
		}
	}
}

func post(w *Window, msg uint32, wParam, lParam uintptr) {
	procPostMessageW.Call(w.hwnd, uintptr(msg), wParam, lParam)
}

func keyLParam(scan uint16, up bool) uintptr {
	l := uintptr(1) | uintptr(scan)<<16
	if up {
		l |= 1<<30 | 1<<31
	}
	return l
}

// TestWindow opens a real window and plays input into it with posted
// messages: the path from Win32 messages to platform events.
func TestWindow(t *testing.T) {
	d := New()
	err := d.Run(func() {
		pw, err := d.NewWindow(platform.Options{Title: "mago test", Size: image.Pt(200, 100), MinSize: image.Pt(50, 40)})
		if err != nil {
			t.Error(err)
			return
		}
		w := pw.(*Window)
		defer w.Close()

		c := next[platform.ConfigEvent](t, d, nil)
		if want := int(math.Round(200 * float64(c.Scale))); c.Width != want || c.Scale < 1 {
			t.Errorf("config %dx%d scale %v, want width %d", c.Width, c.Height, c.Scale, want)
		}
		next[platform.FrameEvent](t, d, nil)
		b, err := w.Buffer()
		if err != nil {
			t.Error(err)
			return
		}
		if len(b.Stale) != 1 || b.Stale[0] != image.Rect(0, 0, b.Width, b.Height) {
			t.Errorf("first buffer stale %v", b.Stale)
		}
		for i := 0; i < len(b.Pix); i += 4 {
			b.Pix[i], b.Pix[i+1], b.Pix[i+2] = 0x80, 0x40, 0x20
		}
		if err := w.Present(nil); err != nil {
			t.Error(err)
			return
		}
		t.Logf("present: DXGI %v (error: %v)", w.dx != nil, w.dxErr)
		if b, _ := w.Buffer(); b.Stale != nil {
			t.Errorf("second buffer stale %v", b.Stale)
		}
		if err := w.Present(nil); err != nil {
			t.Error(err)
			return
		}

		// Keys, then text, apart: the message loop makes a character of
		// each WM_KEYDOWN it translates, and one landing between the two
		// halves of a posted surrogate pair would break it (the system's
		// own pairs come together).
		post(w, wmKeyDown, 'A', keyLParam(0x1e, false))
		post(w, wmKeyDown, 'A', keyLParam(0x1e, false)|1<<30) // auto-repeat
		post(w, wmKeyUp, 'A', keyLParam(0x1e, true))
		post(w, wmKeyDown, 0x25, keyLParam(0x4b, false)|1<<24)   // VK_LEFT, extended
		post(w, wmKeyDown, vkProcessKey, keyLParam(0x1e, false)) // taken by the IME: no event
		post(w, wmKeyDown, 0x26, keyLParam(0x48, false)|1<<24)   // VK_UP
		var keys []platform.KeyEvent
		for timeout := time.After(5 * time.Second); len(keys) < 5; {
			select {
			case e := <-d.Events():
				if k, ok := e.(platform.KeyEvent); ok {
					keys = append(keys, k)
				}
			case <-timeout:
				t.Errorf("keys %+v", keys)
				return
			}
		}
		if k := keys[0]; k.Key != platform.KeyA || !k.Pressed || k.Repeat || k.Logical != 'a' {
			t.Errorf("key %+v", k)
		}
		if k := keys[1]; k.Key != platform.KeyA || !k.Repeat {
			t.Errorf("repeat %+v", k)
		}
		if k := keys[2]; k.Pressed || k.Key != platform.KeyA {
			t.Errorf("release %+v", k)
		}
		if k := keys[3]; k.Key != platform.KeyLeft {
			t.Errorf("left %+v", k)
		}
		if k := keys[4]; k.Key != platform.KeyUp {
			t.Errorf("VK_PROCESSKEY not skipped: %+v", k)
		}
		// drain takes what comes for a moment: the characters the keys
		// above were translated into.
		drain := func() []platform.Event {
			var got []platform.Event
			for end := time.After(300 * time.Millisecond); ; {
				select {
				case e := <-d.Events():
					got = append(got, e)
				case <-end:
					return got
				}
			}
		}
		drain()
		post(w, wmChar, 'a', keyLParam(0x1e, false))
		post(w, wmChar, 0xd83d, 0) // 😀 as a surrogate pair
		post(w, wmChar, 0xde00, 0)
		post(w, wmChar, 0x0d, 0) // Enter: a key, not text
		var texts []string
		for _, e := range drain() {
			switch e := e.(type) {
			case platform.TextEvent:
				texts = append(texts, e.Text)
			case platform.KeyEvent:
				t.Errorf("a key from WM_CHAR: %+v", e)
			}
		}
		if !slices.Equal(texts, []string{"a", "😀"}) {
			t.Errorf("texts %q, want a and 😀", texts)
		}

		// Mouse.
		post(w, wmMouseMove, 0, 20<<16|10)
		post(w, wmLButtonDown, 1, 20<<16|10)
		post(w, wmMouseMove, 1, 25<<16|15)
		post(w, wmLButtonUp, 0, 25<<16|15)
		pt := point{15, 25}
		procClientToScreen.Call(w.hwnd, uintptr(unsafe.Pointer(&pt)))
		post(w, wmMouseWheel, uintptr(uint16(120))<<16, uintptr(uint16(pt.y))<<16|uintptr(uint16(pt.x)))
		// The real cursor is elsewhere, so Windows may report a leave right
		// after the enter, and the next move enters again. When it is over
		// the window already, the first move is no enter.
		notLeave := func(p platform.PointerEvent) bool { return p.Kind != platform.PointerLeave }
		if p := next(t, d, notLeave); (p.Kind != platform.PointerEnter && p.Kind != platform.PointerMove) || p.X != 10 || p.Y != 20 {
			t.Errorf("enter %+v", p)
		}
		if p := next(t, d, notLeave); p.Kind != platform.PointerPress || p.Button != platform.ButtonLeft || p.Buttons != platform.ButtonLeft {
			t.Errorf("press %+v", p)
		}
		if p := next(t, d, notLeave); (p.Kind != platform.PointerMove && p.Kind != platform.PointerEnter) || p.Buttons != platform.ButtonLeft {
			t.Errorf("drag %+v", p)
		}
		if p := next(t, d, notLeave); p.Kind != platform.PointerRelease || p.Buttons != 0 {
			t.Errorf("release %+v", p)
		}
		if s := next[platform.ScrollEvent](t, d, nil); s.DY != -1 || s.X != 15 || s.Y != 25 || s.Unit != platform.ScrollLines {
			t.Errorf("wheel %+v", s)
		}

		// Input method state and cursor: no crash, no events.
		w.SetTextInput(&platform.TextInputState{Caret: image.Rect(10, 10, 12, 30)})
		w.SetCursor(platform.CursorText)
		w.SetTextInput(&platform.TextInputState{Kind: platform.InputPassword})
		w.SetTextInput(nil)
		w.SetTitle("mago test: renamed")

		// Resize: a ConfigEvent at the new size and a frame.
		if err := d.call(func() {
			procSetWindowPos.Call(w.hwnd, 0, 0, 0, 400, 300, swpNoMove|swpNoZOrder|swpNoActivate)
		}); err != nil {
			t.Error(err)
			return
		}
		c2 := next[platform.ConfigEvent](t, d, nil)
		if c2.Width == c.Width {
			t.Errorf("resize not reported: %+v", c2)
		}
		next[platform.FrameEvent](t, d, nil)
		if b, _ := w.Buffer(); b.Width != c2.Width || len(b.Stale) != 1 {
			t.Errorf("buffer after resize: %dx%d stale %v", b.Width, b.Height, b.Stale)
		}
		if err := w.Present(nil); err != nil {
			t.Error(err)
		}

		post(w, wmClose, 0, 0)
		next[platform.CloseRequestEvent](t, d, nil)
		w.Close()
		if _, err := w.Buffer(); !errors.Is(err, errClosed) {
			t.Errorf("Buffer after Close: %v", err)
		}
	})
	if err != nil {
		t.Fatal(err)
	}
}

func TestClipboard(t *testing.T) {
	d := New()
	err := d.Run(func() {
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
	if err != nil {
		t.Fatal(err)
	}
}

// TestClipboardKinds writes files, a secret and data given when pasted,
// reads them back, and hears each change.
func TestClipboardKinds(t *testing.T) {
	d := New()
	err := d.Run(func() {
		c := d.Clipboard()
		if !d.WatchesClipboard() {
			t.Error("no clipboard listener")
		}
		files := []string{`C:\Temp\a b.txt`, `D:\Документы`}
		if err := c.(platform.FileClipboard).WriteFiles(files); err != nil {
			t.Error(err)
			return
		}
		next[platform.ClipboardEvent](t, d, nil)
		if got, err := c.(platform.FileClipboard).ReadFiles(); err != nil || !slices.Equal(got, files) {
			t.Errorf("files %q, %v", got, err)
		}
		if s, _ := c.ReadText(); s != strings.Join(files, "\n") {
			t.Errorf("files as text %q", s)
		}
		if err := c.(platform.SecretClipboard).WriteSecret("пароль"); err != nil {
			t.Error(err)
			return
		}
		var hint bool
		_ = c.(clipboard).do(func() error {
			r, _, _ := procIsClipboardFormatAvailable.Call(format("CanIncludeInClipboardHistory"))
			hint = r != 0
			return nil
		})
		if s, _ := c.ReadText(); s != "пароль" || !hint {
			t.Errorf("secret %q, kept out of the history %v", s, hint)
		}
		asked := 0
		if err := c.(platform.LazyClipboard).WriteLazy([]string{platform.MimeText, platform.MimeURIList, "application/x-mago-test"},
			func(m string) ([]byte, error) {
				asked++
				if m == platform.MimeURIList {
					return platform.URIList([]string{`C:\srv\x`}), nil
				}
				return []byte("по запросу"), nil
			}); err != nil {
			t.Error(err)
			return
		}
		if asked != 0 {
			t.Errorf("asked %d times before the paste", asked)
		}
		if s, err := c.ReadText(); err != nil || s != "по запросу" {
			t.Errorf("lazy text %q, %v", s, err)
		}
		if f, err := c.(platform.FileClipboard).ReadFiles(); err != nil || !slices.Equal(f, []string{`C:\srv\x`}) {
			t.Errorf("lazy files %q, %v", f, err)
		}
		if asked != 2 {
			t.Errorf("asked %d times", asked)
		}
		_ = c.WriteText("")
	})
	if err != nil {
		t.Fatal(err)
	}
}

func TestSettings(t *testing.T) {
	s := readSettings()
	t.Logf("settings: %+v", s)
	if s.FontFamily == "" || s.FontSize <= 0 || s.DoubleClick <= 0 {
		t.Errorf("settings %+v", s)
	}
}

func TestDialogStrings(t *testing.T) {
	multi := utf16z("C:\\keys\x00a.pem\x00b.pem\x00")
	if got := splitPaths(multi); len(got) != 2 || got[0] != `C:\keys\a.pem` || got[1] != `C:\keys\b.pem` {
		t.Errorf("multiple: %q", got)
	}
	one := utf16z("C:\\keys\\a.pem\x00")
	if got := splitPaths(one); len(got) != 1 || got[0] != `C:\keys\a.pem` {
		t.Errorf("one: %q", got)
	}
	f := filterString([]platform.FileFilter{{Name: "Ключи", Patterns: []string{"*.pem", "*.key"}}})
	if want := utf16z("Ключи\x00*.pem;*.key\x00\x00"); !slices.Equal(f, want) {
		t.Errorf("filter %q", windows.UTF16ToString(f))
	}
}

// TestCapture asks for every capture on a real window. In the
// foreground it gets the keys and a locked pointer, hidden; motion comes
// from WM_INPUT; releasing frees the pointer. A window that is not in
// the foreground (another one has it in a test run) gets nothing, which
// is logged.
func TestCapture(t *testing.T) {
	d := New()
	err := d.Run(func() {
		pw, err := d.NewWindow(platform.Options{Title: "mago capture test", Size: image.Pt(200, 100)})
		if err != nil {
			t.Error(err)
			return
		}
		w := pw.(*Window)
		defer w.Close()
		next[platform.FrameEvent](t, d, nil)
		cursor := image.NewRGBA(image.Rect(0, 0, 16, 16))
		for i := range cursor.Pix {
			cursor.Pix[i] = 0xff
		}
		w.SetCursorImage(cursor, image.Pt(8, 8))
		w.SetCapture(platform.Capture{Keys: true, Pointer: platform.PointerLock})
		var granted platform.CaptureEvent
		if err := d.call(func() { granted = w.cap.granted }); err != nil {
			t.Error(err)
			return
		}
		if !granted.Keys {
			t.Log("not granted: the window is not in the foreground")
			w.SetCapture(platform.Capture{})
			return
		}
		if granted.Pointer != platform.PointerLock || d.hook == 0 {
			t.Errorf("granted %+v, hook %v", granted, d.hook)
		}
		w.SetCapture(platform.Capture{})
		next[platform.CaptureEvent](t, d, func(e platform.CaptureEvent) bool { return !e.Keys && e.Pointer == platform.PointerFree })
		if err := d.call(func() {
			if d.hook != 0 || w.cap.clipped || w.cap.raw {
				t.Errorf("after release: hook %v clipped %v raw %v", d.hook, w.cap.clipped, w.cap.raw)
			}
		}); err != nil {
			t.Error(err)
		}
	})
	if err != nil {
		t.Fatal(err)
	}
}

// TestCustomTitleBar opens a window that draws its own title bar: its
// client area is the size asked with no caption above, the top edge
// resizes, and the maximize button the application gave is the
// system's, with the pointer over it coming as client input.
func TestCustomTitleBar(t *testing.T) {
	d := New()
	err := d.Run(func() {
		pw, err := d.NewWindow(platform.Options{Title: "mago test", Size: image.Pt(300, 200), CustomTitleBar: true})
		if err != nil {
			t.Error(err)
			return
		}
		w := pw.(*Window)
		defer w.Close()
		c := next[platform.ConfigEvent](t, d, nil)
		if !c.ClientDecorated || !c.SystemEdges {
			t.Errorf("config %+v", c)
		}
		if want := int(math.Round(200 * float64(c.Scale))); c.Height != want {
			t.Errorf("client height %d, want %d", c.Height, want)
		}
		var wr, cr rect
		procGetWindowRect.Call(w.hwnd, uintptr(unsafe.Pointer(&wr)))
		pt := point{}
		procClientToScreen.Call(w.hwnd, uintptr(unsafe.Pointer(&pt)))
		procGetClientRect.Call(w.hwnd, uintptr(unsafe.Pointer(&cr)))
		if pt.y != wr.top {
			t.Errorf("client area starts at %d, the window at %d", pt.y, wr.top)
		}
		btn := image.Rect(int(cr.right)-100, 10, int(cr.right)-52, 58)
		w.SetControls([]platform.ControlArea{{Control: platform.ControlMaximize, Rect: btn}})
		hit := func(x, y int32) uintptr {
			p := point{x, y}
			procClientToScreen.Call(w.hwnd, uintptr(unsafe.Pointer(&p)))
			var r uintptr
			_ = d.call(func() {
				r, _, _ = procSendMessageW.Call(w.hwnd, wmNCHitTest, 0, uintptr(uint16(p.x))|uintptr(uint16(p.y))<<16)
			})
			return r
		}
		if h := hit(150, 1); h != htTop {
			t.Errorf("top edge hit %d", h)
		}
		if h := hit(150, 100); h != htClient {
			t.Errorf("middle hit %d", h)
		}
		if h := hit(int32(btn.Min.X+5), int32(btn.Min.Y+5)); h != htMaxButton {
			t.Errorf("maximize button hit %d", h)
		}
		// Over the button the pointer is the application's.
		p := point{int32(btn.Min.X + 5), int32(btn.Min.Y + 5)}
		procClientToScreen.Call(w.hwnd, uintptr(unsafe.Pointer(&p)))
		lp := uintptr(uint16(p.x)) | uintptr(uint16(p.y))<<16
		post(w, wmNCMouseMove, htMaxButton, lp)
		post(w, wmNCLButtonDown, htMaxButton, lp)
		e := next[platform.PointerEvent](t, d, func(e platform.PointerEvent) bool { return e.Kind == platform.PointerPress })
		if e.X != float32(btn.Min.X+5) || e.Y != float32(btn.Min.Y+5) || e.Button != platform.ButtonLeft {
			t.Errorf("press %+v", e)
		}
		post(w, wmLButtonUp, 0, uintptr(btn.Min.X+5)|uintptr(btn.Min.Y+5)<<16)
		next[platform.PointerEvent](t, d, func(e platform.PointerEvent) bool { return e.Kind == platform.PointerRelease })
		w.SetMaximized(true)
		if c := next[platform.ConfigEvent](t, d, func(c platform.ConfigEvent) bool { return c.Maximized }); !c.ClientDecorated {
			t.Errorf("maximized config %+v", c)
		}
		if h := hit(150, 1); h == htTop {
			t.Error("the top edge resizes a maximized window")
		}
	})
	if err != nil {
		t.Fatal(err)
	}
}

// TestOLEDragDrop plays a drag over a window through its IDropTarget,
// with the data object a drag out makes: the files and the text go
// through CF_HDROP and CF_UNICODETEXT and come back, the answer of the
// application reaches the system, and Ctrl narrows the drop to a copy.
func TestOLEDragDrop(t *testing.T) {
	d := New()
	err := d.Run(func() {
		pw, err := d.NewWindow(platform.Options{Title: "mago test", Size: image.Pt(200, 100)})
		if err != nil {
			t.Error(err)
			return
		}
		w := pw.(*Window)
		defer w.Close()
		next[platform.ConfigEvent](t, d, nil)
		if !d.ole || w.dropTarget == 0 {
			t.Errorf("OLE %v, drop target %x", d.ole, w.dropTarget) // not Fatalf: Run's goroutine
			return
		}
		paths := []string{`C:\Temp\a b.txt`, `D:\Документы\x.go`}
		obj := newDataObject(map[string][]byte{
			platform.MimeURIList: platform.URIList(paths),
			platform.MimeText:    []byte("строка 1\nстрока 2"),
		})
		defer comUnref(obj)
		if got := dataTypes(obj); !slices.Equal(got, []string{platform.MimeURIList, platform.MimeText}) {
			t.Errorf("types %v", got)
		}
		_, back := platform.URIPaths(readData(obj, platform.MimeURIList))
		if !slices.Equal(back, paths) {
			t.Errorf("paths %q", back)
		}
		if s := string(readData(obj, platform.MimeText)); s != "строка 1\nстрока 2" {
			t.Errorf("text %q", s)
		}

		at := point{20, 30}
		procClientToScreen.Call(w.hwnd, uintptr(unsafe.Pointer(&at)))
		pt := func() []uintptr {
			if wide {
				return []uintptr{uintptr(uint32(at.x)) | uintptr(uint32(at.y))<<32}
			}
			return []uintptr{uintptr(at.x), uintptr(at.y)}
		}
		call := func(method int, keys uintptr, data ...uintptr) uint32 {
			effect := uint32(dropEffectCopy | dropEffectMove)
			args := append(append(data, keys), pt()...)
			args = append(args, uintptr(unsafe.Pointer(&effect)))
			_ = d.call(func() { comCall(w.dropTarget, method, args...) })
			return effect
		}
		if e := call(3, mkLButton, obj); e != dropEffectNone { // DragEnter
			t.Errorf("effect %d before the application answered", e)
		}
		enter := next[platform.DragEvent](t, d, nil)
		if enter.Kind != platform.DragEnter || enter.X != 20 || enter.Y != 30 || len(enter.Types) != 2 ||
			enter.Actions != platform.DropCopy|platform.DropMove {
			t.Errorf("enter %+v", enter)
		}
		w.AcceptDrop(platform.DropMove)
		if e := call(4, mkLButton); e != dropEffectMove { // DragOver
			t.Errorf("effect %d, want move", e)
		}
		if e := call(4, mkLButton|mkControl); e != dropEffectCopy {
			t.Errorf("effect %d with Ctrl, want copy", e)
		}
		if m := next[platform.DragEvent](t, d, nil); m.Kind != platform.DragMove || m.Actions != platform.DropCopy {
			t.Errorf("move %+v", m)
		}
		if e := call(6, 0, obj); e != dropEffectMove { // Drop
			t.Errorf("drop effect %d", e)
		}
		drop := next[platform.DragEvent](t, d, func(e platform.DragEvent) bool { return e.Kind == platform.DragDrop })
		if drop.Actions != platform.DropMove || len(drop.Types) != 2 {
			t.Errorf("drop %+v", drop)
		}
		if b, err := w.ReadDrop(platform.MimeText); err != nil || string(b) != "строка 1\nстрока 2" {
			t.Errorf("read %q, %v", b, err)
		}
		w.FinishDrop()
		if _, err := w.ReadDrop(platform.MimeText); err == nil {
			t.Error("data after FinishDrop")
		}
		// A drag out with no button held ends at once.
		if err := w.StartDrag(map[string][]byte{platform.MimeText: []byte("x")}, platform.DropCopy); err != nil {
			t.Error(err)
		}
		if e := next[platform.DragEndEvent](t, d, nil); e.Action != platform.DropNone {
			t.Errorf("end %+v", e)
		}
	})
	if err != nil {
		t.Fatal(err)
	}
}

// TestEndSession ends the session with messages: a window without a
// guard lets it end, one with a guard holds it up and asks the
// application, and the end itself comes as a quit that cannot wait.
func TestEndSession(t *testing.T) {
	d := New()
	err := d.Run(func() {
		pw, err := d.NewWindow(platform.Options{Title: "mago end session test", Size: image.Pt(200, 100)})
		if err != nil {
			t.Error(err)
			return
		}
		w := pw.(*Window)
		defer w.Close()
		send := func(msg uint32, wParam uintptr) uintptr {
			var r uintptr
			_ = d.call(func() { r, _, _ = procSendMessageW.Call(w.hwnd, uintptr(msg), wParam, 0) })
			return r
		}
		if r := send(wmQueryEndSession, 0); r != 1 {
			t.Errorf("without a guard: %d, want 1", r)
		}
		w.SetCloseGuard("Unsaved changes")
		if r := send(wmQueryEndSession, 0); r != 0 {
			t.Errorf("with a guard: %d, want 0", r)
		}
		if q := next[platform.QuitRequestEvent](t, d, nil); q.Lost {
			t.Errorf("the question came as lost: %+v", q)
		}
		w.SetCloseGuard("")
		if r := send(wmQueryEndSession, 0); r != 1 {
			t.Errorf("after the guard: %d, want 1", r)
		}
		send(wmEndSession, 1)
		if q := next[platform.QuitRequestEvent](t, d, nil); !q.Lost {
			t.Errorf("the end of the session: %+v, want Lost", q)
		}
	})
	if err != nil {
		t.Fatal(err)
	}
}

// TestSession sends the message window the session's lock and the
// computer's sleep, and reads the idle time.
func TestSession(t *testing.T) {
	d := New()
	err := d.Run(func() {
		send := func(msg uint32, wParam uintptr) uintptr {
			var r uintptr
			_ = d.call(func() { r, _, _ = procSendMessageW.Call(d.msgHwnd, uintptr(msg), wParam, 0) })
			return r
		}
		for _, c := range []struct {
			msg    uint32
			wParam uintptr
			want   platform.SessionChange
		}{
			{wmWtsSessionChange, wtsSessionLock, platform.SessionLock},
			{wmWtsSessionChange, wtsSessionUnlock, platform.SessionUnlock},
			{wmPowerBroadcast, pbtApmSuspend, platform.SessionSleep},
			{wmPowerBroadcast, pbtApmResumeAutomatic, platform.SessionWake},
		} {
			send(c.msg, c.wParam)
			if e := next[platform.SessionEvent](t, d, nil); e.Change != c.want {
				t.Errorf("message %#x %#x: %v, want %v", c.msg, c.wParam, e.Change, c.want)
			}
		}
		if r := send(wmPowerBroadcast, 0x7); r != 1 { // PBT_APMRESUMESUSPEND: no event
			t.Errorf("power broadcast: %d, want TRUE", r)
		}
		if idle, ok := d.IdleTime(); !ok || idle < 0 || idle > 24*time.Hour*60 {
			t.Errorf("idle %v, %v", idle, ok)
		}
	})
	if err != nil {
		t.Fatal(err)
	}
}
