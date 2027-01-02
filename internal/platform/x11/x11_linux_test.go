package x11

import (
	"image"
	"image/color"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/jezek/xgb/xproto"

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

// TestWindow opens a real window on the session's X server (XWayland
// will do): configure, the first frame, the frame's pixels on the server
// (read back from a pixmap the frames go to), a partial update, the
// title, the cursor, close. The
// application side runs on Run's main goroutine, so it reports with
// t.Error and returns.
func TestWindow(t *testing.T) {
	if !Available() {
		t.Skip("no X server")
	}
	d := New()
	err := d.Run(func() {
		pw, err := d.NewWindow(platform.Options{Title: "mago x11 test", Size: image.Pt(240, 120), MinSize: image.Pt(100, 50)})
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
		if _, ok := next[platform.FrameEvent](d, 5*time.Second, nil); !ok {
			t.Error("no first frame")
			return
		}
		b, err := w.Buffer()
		if err != nil {
			t.Error(err)
			return
		}
		// Frames go to a pixmap the test reads back: a window the
		// window manager has not shown (a locked screen) has no pixels.
		pix, _ := xproto.NewPixmapId(d.c)
		xproto.CreatePixmap(d.c, d.screen.RootDepth, pix, xproto.Drawable(w.id), uint16(b.Width), uint16(b.Height))
		defer xproto.FreePixmap(d.c, pix)
		w.target = xproto.Drawable(pix)
		if len(b.Stale) != 1 || b.Width != c.Width {
			t.Errorf("first buffer %dx%d stale %v", b.Width, b.Height, b.Stale)
		}
		fill := func(r image.Rectangle, px [4]byte) {
			for y := r.Min.Y; y < r.Max.Y; y++ {
				for x := r.Min.X; x < r.Max.X; x++ {
					copy(b.Pix[y*b.Stride+x*4:], px[:])
				}
			}
		}
		full := image.Rect(0, 0, b.Width, b.Height)
		fill(full, [4]byte{0x30, 0x60, 0x90, 0})
		if err := w.Present(nil); err != nil {
			t.Error(err)
			return
		}
		pixel := func(x, y int) [3]byte {
			r, err := xproto.GetImage(d.c, xproto.ImageFormatZPixmap, xproto.Drawable(pix), int16(x), int16(y), 1, 1, 0xffffffff).Reply()
			if err != nil || len(r.Data) < 3 {
				t.Errorf("GetImage: %v", err)
				return [3]byte{}
			}
			return [3]byte{r.Data[0], r.Data[1], r.Data[2]}
		}
		if p := pixel(b.Width/2, b.Height/2); p != [3]byte{0x30, 0x60, 0x90} {
			t.Errorf("pixel on the server %x", p)
		}
		// Only the damage goes: a stripe, the rest keeps its color.
		b, _ = w.Buffer()
		if len(b.Stale) != 0 {
			t.Errorf("second buffer stale %v", b.Stale)
		}
		stripe := image.Rect(0, 0, b.Width, 10)
		fill(full, [4]byte{0xff, 0xff, 0xff, 0}) // outside the damage: must not be sent
		fill(stripe, [4]byte{0x10, 0x20, 0x30, 0})
		if err := w.Present([]image.Rectangle{stripe}); err != nil {
			t.Error(err)
		}
		if p, q := pixel(5, 5), pixel(5, 50); p != [3]byte{0x10, 0x20, 0x30} || q != [3]byte{0x30, 0x60, 0x90} {
			t.Errorf("after a partial update: %x in the stripe, %x below", p, q)
		}
		w.SetTitle("заголовок")
		w.SetCursor(platform.CursorText)
		var title string
		_ = d.call(func() {
			r, err := xproto.GetProperty(d.c, false, w.id, d.atoms["_NET_WM_NAME"], d.atoms["UTF8_STRING"], 0, 64).Reply()
			if err == nil {
				title = string(r.Value)
			}
		})
		if title != "заголовок" {
			t.Errorf("title %q", title)
		}
	})
	if err != nil {
		t.Fatal(err)
	}
}

// TestClipboard passes text and an image between two connections
// through the CLIPBOARD selection, one of them large enough for INCR
// on the reading side to be possible.
func TestClipboard(t *testing.T) {
	if !Available() {
		t.Skip("no X server")
	}
	a, b := New(), New()
	ready, done := make(chan struct{}), make(chan struct{})
	go func() {
		_ = b.Run(func() {
			close(ready)
			<-done
		})
	}()
	defer close(done)
	<-ready
	err := a.Run(func() {
		if err := a.Clipboard().WriteText("буфер обмена"); err != nil {
			t.Error(err)
			return
		}
		if s, err := b.Clipboard().ReadText(); err != nil || s != "буфер обмена" {
			t.Errorf("read %q, %v", s, err)
		}
		if s, err := a.Clipboard().ReadText(); s != "буфер обмена" {
			t.Errorf("own read %q, %v", s, err)
		}
		if _, err := b.Clipboard().ReadImage(); err == nil {
			t.Error("an image from text")
		}
		img := image.NewNRGBA(image.Rect(0, 0, 64, 32))
		img.Set(3, 4, color.NRGBA{200, 10, 20, 255})
		if err := b.Clipboard().WriteImage(img); err != nil {
			t.Error(err)
			return
		}
		got, err := a.Clipboard().ReadImage()
		if err != nil || got.Bounds().Dx() != 64 {
			t.Errorf("image %v, %v", got, err)
			return
		}
		if r, g, _, _ := got.At(3, 4).RGBA(); r>>8 != 200 || g>>8 != 10 {
			t.Errorf("pixel %v", got.At(3, 4))
		}
	})
	if err != nil {
		t.Fatal(err)
	}
}

// TestPrimary passes text through the PRIMARY selection, apart from the
// clipboard.
func TestPrimary(t *testing.T) {
	if !Available() {
		t.Skip("no X server")
	}
	a, b := New(), New()
	ready, done := make(chan struct{}), make(chan struct{})
	go func() {
		_ = b.Run(func() {
			close(ready)
			<-done
		})
	}()
	defer close(done)
	<-ready
	err := a.Run(func() {
		if err := a.Clipboard().WriteText("clipboard"); err != nil {
			t.Error(err)
			return
		}
		if err := a.PrimarySelection().WriteText("выделено"); err != nil {
			t.Error(err)
			return
		}
		if s, err := b.PrimarySelection().ReadText(); err != nil || s != "выделено" {
			t.Errorf("primary %q, %v", s, err)
		}
		if s, err := b.Clipboard().ReadText(); err != nil || s != "clipboard" {
			t.Errorf("clipboard %q, %v", s, err)
		}
		// Another client takes it.
		if err := b.PrimarySelection().WriteText("other"); err != nil {
			t.Error(err)
			return
		}
		if s, err := a.PrimarySelection().ReadText(); err != nil || s != "other" {
			t.Errorf("primary after b %q, %v", s, err)
		}
	})
	if err != nil {
		t.Fatal(err)
	}
}

// TestClipboardKinds passes files, a secret and data given when pasted
// between two clients, and hears the changes.
func TestClipboardKinds(t *testing.T) {
	if !Available() {
		t.Skip("no X server")
	}
	a, b := New(), New()
	ready, done := make(chan struct{}), make(chan struct{})
	go func() {
		_ = b.Run(func() {
			close(ready)
			<-done
		})
	}()
	defer close(done)
	<-ready
	err := a.Run(func() {
		if !b.WatchesClipboard() {
			t.Log("no XFixes: changes not heard")
		}
		files := []string{"/tmp/a b.txt", "/home/Документы"}
		if err := a.Clipboard().(platform.FileClipboard).WriteFiles(files); err != nil {
			t.Error(err)
			return
		}
		if b.WatchesClipboard() {
			if _, ok := next[platform.ClipboardEvent](b, 2*time.Second, nil); !ok {
				t.Error("no ClipboardEvent")
			}
		}
		if got, err := b.Clipboard().(platform.FileClipboard).ReadFiles(); err != nil || !slices.Equal(got, files) {
			t.Errorf("files %q, %v", got, err)
		}
		if s, _ := b.Clipboard().ReadText(); s != strings.Join(files, "\n") {
			t.Errorf("files as text %q", s)
		}
		bc := b.Clipboard().(clipboard)
		if g, err := bc.read("x-special/gnome-copied-files"); err != nil || !strings.HasPrefix(string(g), "copy\nfile:///tmp/a%20b.txt\n") {
			t.Errorf("GNOME files %q, %v", g, err)
		}
		if err := a.Clipboard().(platform.SecretClipboard).WriteSecret("пароль"); err != nil {
			t.Error(err)
			return
		}
		if h, err := bc.read("x-kde-passwordManagerHint"); err != nil || string(h) != "secret" {
			t.Errorf("secret hint %q, %v", h, err)
		}
		if s, _ := b.Clipboard().ReadText(); s != "пароль" {
			t.Errorf("secret %q", s)
		}
		var asked []string
		var mu sync.Mutex
		if err := a.Clipboard().(platform.LazyClipboard).WriteLazy([]string{platform.MimeText, "application/x-mago-test"},
			func(m string) ([]byte, error) {
				mu.Lock()
				asked = append(asked, m)
				mu.Unlock()
				return []byte("по запросу " + m), nil
			}); err != nil {
			t.Error(err)
			return
		}
		mu.Lock()
		if len(asked) != 0 { // a clipboard manager, as KDE's Klipper, reads the text at once
			t.Logf("asked before the paste: %v", asked)
		}
		mu.Unlock()
		if s, err := b.Clipboard().ReadText(); err != nil || s != "по запросу "+platform.MimeText {
			t.Errorf("lazy text %q, %v", s, err)
		}
		if g, err := bc.read("application/x-mago-test"); err != nil || string(g) != "по запросу application/x-mago-test" {
			t.Errorf("lazy type %q, %v", g, err)
		}
		if s, err := a.Clipboard().ReadText(); err != nil || s != "по запросу "+platform.MimeText {
			t.Errorf("own lazy text %q, %v", s, err)
		}
		if _, err := b.Clipboard().ReadImage(); err == nil {
			t.Error("an image not offered")
		}
	})
	if err != nil {
		t.Fatal(err)
	}
}

// TestCapture grabs the keyboard and confines the pointer while the
// window has the focus, shows a cursor of an image, and lets go.
func TestCapture(t *testing.T) {
	if !Available() {
		t.Skip("no X server")
	}
	d := New()
	err := d.Run(func() {
		pw, err := d.NewWindow(platform.Options{Title: "mago x11 capture", Size: image.Pt(200, 120)})
		if err != nil {
			t.Error(err)
			return
		}
		w := pw.(*Window)
		defer w.Close()
		if _, ok := next[platform.FrameEvent](d, 5*time.Second, nil); !ok {
			t.Error("no first frame")
			return
		}
		d.post(func() { xproto.SetInputFocus(d.c, xproto.InputFocusParent, w.id, xproto.TimeCurrentTime) })
		if _, ok := next[platform.FocusEvent](d, 3*time.Second, func(e platform.FocusEvent) bool { return e.Focused }); !ok {
			t.Log("the window got no focus: nothing to capture")
			return
		}
		w.SetCapture(platform.Capture{Keys: true, Pointer: platform.PointerConfine, Area: image.Rect(10, 10, 60, 60)})
		g, ok := next[platform.CaptureEvent](d, 6*time.Second, func(e platform.CaptureEvent) bool {
			return e.Keys && e.Pointer == platform.PointerConfine
		})
		if !ok {
			t.Errorf("capture not granted: %+v", g)
			return
		}
		img := image.NewRGBA(image.Rect(0, 0, 16, 16))
		for i := range img.Pix {
			img.Pix[i] = 0xff
		}
		w.SetCursorImage(img, image.Pt(2, 3))
		var cursor xproto.Cursor
		var area xproto.Window
		if err := d.call(func() { cursor, area = w.cap.cursor, w.cap.area }); err != nil {
			t.Error(err)
		}
		if cursor == 0 || area == 0 {
			t.Errorf("cursor %v, area window %v", cursor, area)
		}
		w.SetCapture(platform.Capture{})
		if g, ok := next[platform.CaptureEvent](d, 3*time.Second, nil); !ok || g.Keys || g.Pointer != platform.PointerFree {
			t.Errorf("not released: %+v %v", g, ok)
		}
	})
	if err != nil {
		t.Fatal(err)
	}
}
