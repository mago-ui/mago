package wayland

import (
	"errors"
	"image"
	"strings"
	"testing"
	"time"

	"github.com/mago-ui/mago/internal/platform"
)

// next returns the first event of type T that matches, skipping others,
// or false after timeout.
func next[T platform.Event](d *Driver, timeout time.Duration, match func(T) bool) (T, bool) {
	deadline := time.After(timeout)
	for {
		select {
		case e := <-d.Events():
			if v, ok := e.(T); ok && (match == nil || match(v)) {
				return v, true
			}
		case <-deadline:
			var zero T
			return zero, false
		}
	}
}

// TestWindow opens a real window on the session's compositor: configure,
// frames by callback, buffers with stale regions, close. The application
// side runs on Run's main goroutine, so it reports with t.Error, not
// t.Fatal, and returns.
func TestWindow(t *testing.T) {
	if !Available() {
		t.Skip("no Wayland session")
	}
	d := New()
	var skip string
	err := d.Run(func() {
		pw, err := d.NewWindow(platform.Options{Title: "mago wayland test", Size: image.Pt(240, 120)})
		if err != nil {
			t.Error(err)
			return
		}
		w := pw.(*Window)
		defer w.Close()
		c, ok := next[platform.ConfigEvent](d, 5*time.Second, nil)
		if !ok || c.Width <= 0 || c.Scale <= 0 {
			t.Errorf("config %+v (%v)", c, ok)
			return
		}
		t.Logf("config %dx%d scale %v", c.Width, c.Height, c.Scale)
		if pw, ph, s := w.Size(); pw != c.Width || ph != c.Height || s != c.Scale {
			t.Errorf("Size %d %d %v", pw, ph, s)
		}
		if _, ok := next[platform.FrameEvent](d, 5*time.Second, nil); !ok {
			t.Error("no first frame")
			return
		}
		draw := func(v byte) *platform.Buffer {
			b, err := w.Buffer()
			if err != nil {
				t.Error(err)
				return nil
			}
			for i := range b.Pix {
				b.Pix[i] = v
			}
			if err := w.Present(nil); err != nil {
				t.Error(err)
			}
			return b
		}
		b := draw(0x80)
		if b == nil {
			return
		}
		if b.Width != c.Width || len(b.Stale) != 1 {
			t.Errorf("first buffer %dx%d stale %v", b.Width, b.Height, b.Stale)
		}
		// Later frames come from frame callbacks; buffers other than the
		// newest get their stale regions copied, so none come back stale
		// except fresh ones.
		for i := range 5 {
			w.Invalidate()
			if _, ok := next[platform.FrameEvent](d, 2*time.Second, nil); !ok {
				skip = "no frame callbacks: the window is not shown (screen locked?)"
				return
			}
			b := draw(byte(i))
			if b != nil && len(b.Stale) != 0 && b.Stale[0] != image.Rect(0, 0, b.Width, b.Height) {
				t.Errorf("frame %d: stale %v", i, b.Stale)
			}
		}
		w.SetTitle("mago wayland test: renamed")
		w.SetCursor(platform.CursorText)
		w.SetTextInput(&platform.TextInputState{Caret: image.Rect(10, 10, 12, 30), Surrounding: "abc"})
		w.SetTextInput(nil)
		w.Close()
		if _, err := w.Buffer(); !errors.Is(err, errClosed) {
			t.Errorf("Buffer after Close: %v", err)
		}
	})
	if err != nil {
		t.Fatal(err)
	}
	if skip != "" {
		t.Skip(skip)
	}
}

// TestTitleBar opens a window that draws its own title bar: it must be
// told so, and maximizing it should come back as a configure.
func TestTitleBar(t *testing.T) {
	if !Available() {
		t.Skip("no Wayland session")
	}
	d := New()
	err := d.Run(func() {
		pw, err := d.NewWindow(platform.Options{Title: "mago title bar test", Size: image.Pt(240, 120), CustomTitleBar: true})
		if err != nil {
			t.Error(err)
			return
		}
		defer pw.Close()
		c, ok := next[platform.ConfigEvent](d, 5*time.Second, nil)
		if !ok || !c.ClientDecorated {
			t.Errorf("config %+v (%v): want client decorations", c, ok)
			return
		}
		if _, ok := next[platform.FrameEvent](d, 5*time.Second, nil); !ok {
			t.Error("no first frame")
			return
		}
		b, err := pw.Buffer()
		if err != nil {
			t.Error(err)
			return
		}
		_ = pw.Present(nil)
		_ = b
		// Without a press the compositor ignores the menu; the
		// connection must survive it.
		pw.(platform.TitleBar).ShowMenu(10, 10)
		pw.(platform.TitleBar).SetMaximized(true)
		if m, ok := next[platform.ConfigEvent](d, 2*time.Second, func(c platform.ConfigEvent) bool { return c.Maximized }); ok {
			t.Logf("maximized to %dx%d", m.Width, m.Height)
		} else {
			t.Log("the compositor did not maximize the window")
		}
	})
	if err != nil {
		t.Skip(err)
	}
}

// TestFullscreenIcon opens a window with an icon and an app id, makes it
// fill the screen and brings it back.
func TestFullscreenIcon(t *testing.T) {
	if !Available() {
		t.Skip("no Wayland session")
	}
	d := New()
	err := d.Run(func() {
		icon := image.NewRGBA(image.Rect(0, 0, 32, 24)) // not square: padded
		for i := range icon.Pix {
			icon.Pix[i] = 0xc0
		}
		pw, err := d.NewWindow(platform.Options{Title: "mago fullscreen test", Size: image.Pt(240, 120),
			AppID: "org.mago.test", Icon: icon})
		if err != nil {
			t.Error(err)
			return
		}
		defer pw.Close()
		if _, ok := next[platform.FrameEvent](d, 5*time.Second, nil); !ok {
			t.Error("no first frame")
			return
		}
		if _, err := pw.Buffer(); err != nil {
			t.Error(err)
			return
		}
		_ = pw.Present(nil)
		t.Logf("xdg-toplevel-icon: %v", d.iconMgr != 0)
		fs, ok := pw.(platform.Fullscreener)
		if !ok {
			t.Fatal("the Wayland window cannot go fullscreen")
		}
		fs.SetFullscreen(true)
		if c, ok := next[platform.ConfigEvent](d, 2*time.Second, func(c platform.ConfigEvent) bool { return c.Fullscreen }); ok {
			t.Logf("fullscreen at %dx%d", c.Width, c.Height)
			fs.SetFullscreen(false)
			if _, ok := next[platform.ConfigEvent](d, 2*time.Second, func(c platform.ConfigEvent) bool { return !c.Fullscreen }); !ok {
				t.Error("the window stayed fullscreen")
			}
		} else {
			t.Log("the compositor did not make the window fullscreen")
		}
	})
	if err != nil {
		t.Skip(err)
	}
}

// TestCapture asks the compositor for every capture on a real window:
// shortcuts, a locked and a confined pointer, a cursor image, and lets
// go. What the compositor grants depends on focus and the pointer being
// over the window, so the test logs it; a protocol error fails it.
func TestCapture(t *testing.T) {
	if !Available() {
		t.Skip("no Wayland session")
	}
	d := New()
	err := d.Run(func() {
		pw, err := d.NewWindow(platform.Options{Title: "mago capture test", Size: image.Pt(240, 120)})
		if err != nil {
			t.Error(err)
			return
		}
		defer pw.Close()
		if _, ok := next[platform.FrameEvent](d, 5*time.Second, nil); !ok {
			t.Error("no first frame")
			return
		}
		if _, err := pw.Buffer(); err != nil {
			t.Error(err)
			return
		}
		_ = pw.Present(nil)
		t.Logf("inhibit %v, constraints %v, relative %v", d.inhibitMgr != 0, d.constraints != 0, d.relMgr != 0)
		c, ok := pw.(platform.Capturer)
		if !ok {
			t.Fatal("the Wayland window cannot capture")
		}
		cursor := image.NewRGBA(image.Rect(0, 0, 16, 16))
		for i := range cursor.Pix {
			cursor.Pix[i] = 0xff
		}
		c.SetCursorImage(cursor, image.Pt(8, 8))
		c.SetCapture(platform.Capture{Keys: true, Pointer: platform.PointerLock})
		if e, ok := next[platform.CaptureEvent](d, 2*time.Second, nil); ok {
			t.Logf("granted: keys %v, pointer %v", e.Keys, e.Pointer)
			if !e.Keys && e.Pointer == platform.PointerFree {
				t.Error("a CaptureEvent that grants nothing new")
			}
		} else {
			t.Log("nothing granted: the window has no focus or pointer")
		}
		c.SetCapture(platform.Capture{Pointer: platform.PointerConfine, Area: image.Rect(10, 10, 100, 60)})
		c.SetCapture(platform.Capture{})
		c.SetCursorImage(nil, image.Point{})
		// The connection still works: a frame comes.
		pw.Invalidate()
		if _, ok := next[platform.FrameEvent](d, 2*time.Second, nil); !ok {
			t.Log("no frame after the captures (the window is not shown?)")
		}
		d.mu.Lock()
		fatal := d.fatal
		d.mu.Unlock()
		if fatal != nil {
			t.Errorf("connection failed: %v", fatal)
		}
	})
	if err != nil {
		t.Fatal(err)
	}
}

// TestDragOut starts a drag on a real window. Without a button held the
// compositor refuses it and cancels the source: the drag ends with no
// action, and the connection survives.
func TestDragOut(t *testing.T) {
	if !Available() {
		t.Skip("no Wayland session")
	}
	d := New()
	err := d.Run(func() {
		pw, err := d.NewWindow(platform.Options{Title: "mago drag test", Size: image.Pt(240, 120)})
		if err != nil {
			t.Error(err)
			return
		}
		defer pw.Close()
		if _, ok := next[platform.FrameEvent](d, 5*time.Second, nil); !ok {
			t.Error("no first frame")
			return
		}
		if _, err := pw.Buffer(); err != nil {
			t.Error(err)
			return
		}
		_ = pw.Present(nil)
		dr := pw.(platform.Dragger)
		if err := dr.StartDrag(map[string][]byte{platform.MimeText: []byte("x")}, platform.DropCopy); err != nil {
			t.Error(err)
			return
		}
		if e, ok := next[platform.DragEndEvent](d, 2*time.Second, nil); ok {
			t.Logf("drag ended: %v", e.Action)
		} else {
			t.Log("the compositor kept the drag without a button")
		}
		dr.AcceptDrop(platform.DropCopy) // nothing over the window: ignored
		dr.FinishDrop()
		pw.Invalidate()
		next[platform.FrameEvent](d, 2*time.Second, nil)
		d.mu.Lock()
		fatal := d.fatal
		d.mu.Unlock()
		if fatal != nil {
			t.Errorf("connection failed: %v", fatal)
		}
	})
	if err != nil {
		t.Fatal(err)
	}
}

// TestIdleTime asks the session's compositor how long the user has been
// away: it says, where it has ext-idle-notify-v1 or GNOME's monitor.
func TestIdleTime(t *testing.T) {
	if !Available() {
		t.Skip("no Wayland session")
	}
	d := New()
	err := d.Run(func() {
		d.mu.Lock()
		known, bus := d.idle.known, d.session != nil
		d.mu.Unlock()
		idle, ok := d.IdleTime()
		t.Logf("idle %v (%v): the protocol %v, a bus %v", idle, ok, known, bus)
		if known && (!ok || idle < 0) {
			t.Errorf("idle %v, %v with the protocol", idle, ok)
		}
	})
	if err != nil {
		t.Fatal(err)
	}
}

// TestPrimary writes the primary selection and reads it back through
// the compositor, if it has the protocol.
func TestPrimary(t *testing.T) {
	if !Available() {
		t.Skip("no Wayland session")
	}
	d := New()
	err := d.Run(func() {
		p := d.PrimarySelection()
		if p == nil {
			t.Skip("the compositor lacks the primary selection")
		}
		if err := p.WriteText("выделено"); err != nil {
			t.Error(err)
			return
		}
		var s string
		var err error
		for range 20 { // the compositor sends the new offer
			if s, err = p.ReadText(); s == "выделено" {
				break
			}
			time.Sleep(50 * time.Millisecond)
		}
		t.Logf("read back %q, %v", s, err)
		if s != "выделено" && !errors.Is(err, platform.ErrNoData) {
			t.Errorf("read %q, %v", s, err)
		}
	})
	if err != nil {
		t.Fatal(err)
	}
}

// TestClipboardKinds writes files, a secret and data given when pasted,
// and reads them back where the compositor lets a window without input
// own the clipboard. KWin does not; try it by hand there.
func TestClipboardKinds(t *testing.T) {
	if !Available() {
		t.Skip("no Wayland session")
	}
	d := New()
	err := d.Run(func() {
		c := d.Clipboard()
		readBack := func(want string, read func() (string, error)) {
			var s string
			var err error
			for range 10 {
				if s, err = read(); s == want {
					return
				}
				time.Sleep(50 * time.Millisecond)
			}
			t.Logf("read back %q, %v", s, err)
			if s != "" && s != want {
				t.Errorf("read %q, want %q", s, want)
			}
		}
		if err := c.(platform.FileClipboard).WriteFiles([]string{"/tmp/a b"}); err != nil {
			t.Error(err)
			return
		}
		readBack("/tmp/a b", func() (string, error) {
			f, err := c.(platform.FileClipboard).ReadFiles()
			return strings.Join(f, ","), err
		})
		if err := c.(platform.SecretClipboard).WriteSecret("пароль"); err != nil {
			t.Error(err)
		}
		readBack("пароль", c.ReadText)
		if err := c.(platform.LazyClipboard).WriteLazy([]string{platform.MimeText}, func(string) ([]byte, error) {
			return []byte("по запросу"), nil
		}); err != nil {
			t.Error(err)
		}
		readBack("по запросу", c.ReadText)
	})
	if err != nil {
		t.Fatal(err)
	}
}
