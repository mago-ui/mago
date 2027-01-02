package headless

import (
	"errors"
	"fmt"
	"image"
	"image/color"
	"math/rand/v2"
	"path/filepath"
	"reflect"
	"testing"
	"time"

	"github.com/mago-ui/mago/internal/platform"
)

func newDriver(t *testing.T, cfg Config) *Driver {
	d := New(cfg)
	t.Cleanup(d.Close)
	return d
}

func open(t *testing.T, d *Driver, o platform.Options) *Window {
	pw, err := d.NewWindow(o)
	if err != nil {
		t.Fatal(err)
	}
	return pw.(*Window)
}

// fill paints r in buffer b with c.
func fill(b *platform.Buffer, r image.Rectangle, c color.NRGBA) {
	r = r.Intersect(image.Rect(0, 0, b.Width, b.Height))
	for y := r.Min.Y; y < r.Max.Y; y++ {
		for x := r.Min.X; x < r.Max.X; x++ {
			i := y*b.Stride + x*4
			b.Pix[i], b.Pix[i+1], b.Pix[i+2], b.Pix[i+3] = c.B, c.G, c.R, 0
		}
	}
}

// An application written against platform.Driver, the way the UI layer
// will use it: open a window, draw on FrameEvent, close on request.
func TestRunApp(t *testing.T) {
	d := New(Config{Scale: 2})
	opened := make(chan *Window)
	type result struct {
		configs, frames int
		text            string
	}
	res := make(chan result, 1)
	go func() {
		err := d.Run(func() {
			pw, err := d.NewWindow(platform.Options{Title: "demo", Size: image.Pt(100, 50)})
			if err != nil {
				t.Error(err)
				return
			}
			opened <- pw.(*Window)
			var r result
			for e := range d.Events() {
				switch e := e.(type) {
				case platform.ConfigEvent:
					r.configs++
				case platform.FrameEvent:
					r.frames++
					b, err := e.Window.Buffer()
					if err != nil {
						t.Error(err)
						return
					}
					fill(b, image.Rect(0, 0, b.Width, b.Height), color.NRGBA{R: 0x20, G: 0x40, B: 0x80})
					if err := e.Window.Present(nil); err != nil {
						t.Error(err)
					}
				case platform.TextEvent:
					r.text += e.Text
					e.Window.Invalidate()
				case platform.CloseRequestEvent:
					e.Window.Close()
					res <- r
					return
				}
			}
		})
		if err != nil {
			t.Error(err)
		}
	}()
	w := <-opened
	if pw, ph, s := w.Size(); pw != 200 || ph != 100 || s != 2 {
		t.Fatalf("size %dx%d scale %v, want 200x100 scale 2", pw, ph, s)
	}
	if d.Tick() != 1 {
		t.Fatal("no first frame")
	}
	waitFor(t, func() bool { return w.Presents() == 1 })
	if got := w.Screen().RGBAAt(10, 10); got != (color.RGBA{0x20, 0x40, 0x80, 0xff}) {
		t.Fatalf("screen pixel %v", got)
	}
	if d.Tick() != 0 {
		t.Fatal("frame without Invalidate")
	}
	w.Type("ok")
	waitFor(t, w.Invalidated)
	d.Tick()
	waitFor(t, func() bool { return w.Presents() == 2 })
	w.RequestClose()
	r := <-res
	if r.configs != 1 || r.frames != 2 || r.text != "ok" {
		t.Fatalf("got %+v", r)
	}
	if !w.Closed() || len(d.Windows()) != 0 {
		t.Fatal("window not closed")
	}
}

func waitFor(t *testing.T, cond func() bool) {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for !cond() {
		if time.Now().After(deadline) {
			t.Fatal("timed out")
		}
		time.Sleep(time.Millisecond)
	}
}

func TestSwapChainStale(t *testing.T) {
	d := newDriver(t, Config{Buffers: 2})
	w := open(t, d, platform.Options{Size: image.Pt(40, 30)})
	full := image.Rect(0, 0, 40, 30)
	b0, _ := w.Buffer()
	if !reflect.DeepEqual(b0.Stale, []image.Rectangle{full}) {
		t.Fatalf("new buffer stale %v", b0.Stale)
	}
	if again, _ := w.Buffer(); &again.Pix[0] != &b0.Pix[0] {
		t.Fatal("Buffer twice before Present gave another buffer")
	}
	a := image.Rect(1, 1, 5, 5)
	if err := w.Present([]image.Rectangle{a, image.Rect(100, 100, 120, 120)}); err != nil { // second one is outside: dropped
		t.Fatal(err)
	}
	if !reflect.DeepEqual(w.Damage(), []image.Rectangle{a}) {
		t.Fatalf("damage %v", w.Damage())
	}
	b1, _ := w.Buffer()
	if &b1.Pix[0] == &b0.Pix[0] || !reflect.DeepEqual(b1.Stale, []image.Rectangle{full}) {
		t.Fatalf("second buffer stale %v", b1.Stale)
	}
	bb := image.Rect(10, 10, 20, 20)
	if err := w.Present([]image.Rectangle{bb}); err != nil {
		t.Fatal(err)
	}
	b0, _ = w.Buffer()
	if !reflect.DeepEqual(b0.Stale, []image.Rectangle{bb}) {
		t.Fatalf("first buffer stale %v, want only what the second drew", b0.Stale)
	}
	if err := w.Present(nil); err != nil {
		t.Fatal(err)
	}
	if err := w.Present(nil); err == nil {
		t.Fatal("Present without Buffer")
	}
	w.Resize(20, 10, 1.5)
	b, _ := w.Buffer()
	if b.Width != 20 || b.Height != 10 || !reflect.DeepEqual(b.Stale, []image.Rectangle{image.Rect(0, 0, 20, 10)}) || w.Screen() != nil {
		t.Fatalf("after resize: %dx%d stale %v", b.Width, b.Height, b.Stale)
	}
	if !w.Invalidated() {
		t.Fatal("resize does not ask for a frame")
	}
	evs := d.Drain()
	last := evs[len(evs)-1].(platform.ConfigEvent)
	if last.Width != 20 || last.Height != 10 || last.Scale != 1.5 {
		t.Fatalf("config %+v", last)
	}
}

// A renderer that redraws only damage plus stale regions must show the same
// screen as one that redraws everything (ADR 0004), whatever the number of
// buffers. This is the contract real drivers keep too.
func TestDamageRendering(t *testing.T) {
	for _, n := range []int{1, 2, 3} {
		d := newDriver(t, Config{Buffers: n})
		w := open(t, d, platform.Options{Size: image.Pt(64, 48)})
		rng := rand.New(rand.NewPCG(1, uint64(n)))
		type box struct {
			r image.Rectangle
			c color.NRGBA
		}
		var boxes []box
		scene := func(b *platform.Buffer, clip image.Rectangle) {
			fill(b, clip, color.NRGBA{A: 0xff})
			for _, x := range boxes {
				fill(b, x.r.Intersect(clip), x.c)
			}
		}
		for frame := range 60 {
			var damage []image.Rectangle
			if frame > 0 {
				i := rng.IntN(len(boxes))
				damage = append(damage, boxes[i].r) // old place
				x, y := rng.IntN(60), rng.IntN(44)
				boxes[i].r = image.Rect(x, y, x+rng.IntN(20)+1, y+rng.IntN(20)+1)
				boxes[i].c = color.NRGBA{R: uint8(rng.IntN(256)), G: uint8(frame), B: 0x80}
				damage = append(damage, boxes[i].r) // new place
			} else {
				for range 6 {
					x, y := rng.IntN(60), rng.IntN(44)
					boxes = append(boxes, box{image.Rect(x, y, x+8, y+8), color.NRGBA{R: 0xff, B: uint8(x)}})
				}
			}
			b, _ := w.Buffer()
			for _, r := range append(damage, b.Stale...) {
				scene(b, r)
			}
			if frame == 0 {
				damage = nil // first frame: everything
			}
			if err := w.Present(damage); err != nil {
				t.Fatal(err)
			}
			want := &platform.Buffer{Pix: make([]byte, len(b.Pix)), Stride: b.Stride, Width: b.Width, Height: b.Height}
			scene(want, image.Rect(0, 0, b.Width, b.Height))
			ref := (&Window{bufs: []buffer{{b: *want}}, screen: 0, d: d}).Screen()
			if got := w.Screen(); !reflect.DeepEqual(got.Pix, ref.Pix) {
				t.Fatalf("%d buffers, frame %d: screen differs from a full redraw", n, frame)
			}
		}
	}
}

func keys(evs []platform.Event) (ks []string, text string) {
	for _, e := range evs {
		switch e := e.(type) {
		case platform.KeyEvent:
			s := "-"
			if e.Pressed {
				s = "+"
			}
			if e.Repeat {
				s = "*"
			}
			ks = append(ks, s+e.Key.String()+"/"+e.Mods.String())
		case platform.TextEvent:
			text += e.Text
		}
	}
	return
}

func TestKeyboard(t *testing.T) {
	d := newDriver(t, Config{})
	w := open(t, d, platform.Options{})
	d.Drain()

	w.Type("Hi!")
	ks, text := keys(d.Drain())
	want := []string{
		"+ShiftLeft/Shift", "+KeyH/Shift", "-KeyH/Shift", "-ShiftLeft/0",
		"+KeyI/0", "-KeyI/0",
		"+ShiftLeft/Shift", "+Digit1/Shift", "-Digit1/Shift", "-ShiftLeft/0",
	}
	if text != "Hi!" || !reflect.DeepEqual(ks, want) {
		t.Fatalf("Type: %q %v", text, ks)
	}

	w.Shortcut(platform.ModCtrl|platform.ModShift, platform.KeyZ)
	ks, text = keys(d.Drain())
	want = []string{"+ControlLeft/Ctrl", "+ShiftLeft/Shift+Ctrl", "+KeyZ/Shift+Ctrl", "-KeyZ/Shift+Ctrl", "-ShiftLeft/Ctrl", "-ControlLeft/0"}
	if text != "" || !reflect.DeepEqual(ks, want) {
		t.Fatalf("Shortcut: %q %v", text, ks)
	}

	w.Press(platform.KeyCapsLock)
	w.Type("aB")
	w.KeyDown(platform.KeyX)
	w.KeyDown(platform.KeyX) // auto-repeat
	w.KeyUp(platform.KeyX)
	w.Press(platform.KeyCapsLock)
	w.Press(platform.KeyNumpad1) // Num Lock off: no digit
	w.Press(platform.KeyNumpadAdd)
	w.Press(platform.KeyEnter) // no text
	_, text = keys(d.Drain())
	if text != "AbXX+" {
		t.Fatalf("Caps Lock and numpad: %q", text)
	}

	// Two Shift keys: releasing one keeps Shift.
	w.KeyDown(platform.KeyShiftLeft)
	w.KeyDown(platform.KeyShiftRight)
	w.KeyUp(platform.KeyShiftLeft)
	w.Press(platform.KeyA)
	w.Focus(false) // releases the right Shift silently
	w.Focus(true)
	w.Press(platform.KeyA)
	_, text = keys(d.Drain())
	if text != "Aa" {
		t.Fatalf("Shift tracking: %q", text)
	}

	w.Type("日本")
	w.Preedit("にほん", 0, 9)
	w.DeleteSurrounding(3, 0)
	w.Candidates([]string{"日本", "二本"}, nil, 0)
	evs := d.Drain()
	wantEvs := []platform.Event{
		platform.TextEvent{Window: w, Text: "日"},
		platform.TextEvent{Window: w, Text: "本"},
		platform.PreeditEvent{Window: w, Text: "にほん", CaretStart: 0, CaretEnd: 9},
		platform.DeleteSurroundingEvent{Window: w, Before: 3},
		platform.CandidatesEvent{Window: w, Items: []string{"日本", "二本"}, Selected: 0},
	}
	if !reflect.DeepEqual(evs, wantEvs) {
		t.Fatalf("IME events:\n%#v", evs)
	}
}

func TestKeyLogical(t *testing.T) {
	d := newDriver(t, Config{})
	w := open(t, d, platform.Options{})
	d.Drain()
	w.Shortcut(platform.ModShift, platform.KeySlash)
	for _, e := range d.Drain() {
		if k, ok := e.(platform.KeyEvent); ok && k.Key == platform.KeySlash && k.Logical != '/' {
			t.Fatalf("logical %q, want unshifted '/'", k.Logical)
		}
	}
}

func TestPointer(t *testing.T) {
	d := newDriver(t, Config{})
	w := open(t, d, platform.Options{})
	d.Drain()
	d.Advance(5 * time.Millisecond)
	w.Click(10, 20)
	w.MoveTo(11, 21)
	w.ButtonDown(platform.ButtonRight)
	w.Scroll(0, 3, platform.ScrollLines, platform.PhaseNone)
	w.Gesture(1.1, 0, platform.PhaseBegin)
	w.Leave()
	w.Touch(platform.PointerPress, 7, 1, 2)
	var got []string
	for _, e := range d.Drain() {
		switch e := e.(type) {
		case platform.PointerEvent:
			got = append(got, fmtPointer(e))
			if e.Time != 5*time.Millisecond {
				t.Errorf("time %v", e.Time)
			}
		case platform.ScrollEvent:
			if e.X != 11 || e.DY != 3 || e.Unit != platform.ScrollLines {
				t.Errorf("scroll %+v", e)
			}
		case platform.GestureEvent:
			if e.Scale != 1.1 || e.Phase != platform.PhaseBegin {
				t.Errorf("gesture %+v", e)
			}
		}
	}
	want := []string{
		"enter 10,20 b0 held0", "press 10,20 b1 held1", "release 10,20 b1 held0",
		"move 11,21 b0 held0", "press 11,21 b2 held2", "leave 11,21 b0 held2",
		"touch7 press 1,2 b0 held0",
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("pointer events:\n%q", got)
	}
}

func fmtPointer(e platform.PointerEvent) string {
	kind := []string{"move", "press", "release", "enter", "leave", "cancel"}[e.Kind]
	if e.Device == platform.DeviceTouch {
		kind = fmt.Sprintf("touch%d %s", e.ID, kind)
	}
	return fmt.Sprintf("%s %g,%g b%d held%d", kind, e.X, e.Y, e.Button, e.Buttons)
}

func TestWindowState(t *testing.T) {
	d := newDriver(t, Config{})
	w := open(t, d, platform.Options{Title: "a", Size: image.Pt(30, 20), CustomTitleBar: true})
	w.SetTitle("b")
	w.SetCursor(platform.CursorText)
	ti := &platform.TextInputState{Kind: platform.InputPassword, Caret: image.Rect(1, 2, 3, 4)}
	w.SetTextInput(ti)
	ti.Kind = platform.InputText // the window keeps its own copy
	if w.Title() != "b" || w.Cursor() != platform.CursorText || w.TextInput().Kind != platform.InputPassword || !w.Options().CustomTitleBar {
		t.Fatal("state not kept")
	}
	w.SetTextInput(nil)
	if w.TextInput() != nil {
		t.Fatal("text input not cleared")
	}
	if w.Native().Kind != platform.NativeNone {
		t.Fatal("headless has a native surface")
	}
	w.SetMaximized(true)
	w.Focus(true)
	w.RequestClose()
	d.RequestQuit()
	evs := d.Drain()
	want := []platform.Event{
		platform.ConfigEvent{Window: w, Width: 30, Height: 20, Scale: 1, ClientDecorated: true},
		platform.ConfigEvent{Window: w, Width: 30, Height: 20, Scale: 1, Maximized: true, ClientDecorated: true},
		platform.FocusEvent{Window: w, Focused: true},
		platform.CloseRequestEvent{Window: w},
		platform.QuitRequestEvent{},
	}
	if !reflect.DeepEqual(evs, want) {
		t.Fatalf("events:\n%#v", evs)
	}
	w.Close()
	w.Invalidate()
	w.Press(platform.KeyA)
	if d.Tick() != 0 || len(d.Drain()) != 0 {
		t.Fatal("closed window still sends events")
	}
	if _, err := w.Buffer(); err == nil {
		t.Fatal("Buffer on a closed window")
	}
}

func TestServices(t *testing.T) {
	d := newDriver(t, Config{})
	c := d.Clipboard()
	if _, err := c.ReadText(); !errors.Is(err, platform.ErrNoData) {
		t.Fatalf("empty clipboard: %v", err)
	}
	if err := c.WriteText("привет"); err != nil {
		t.Fatal(err)
	}
	if s, _ := c.ReadText(); s != "привет" {
		t.Fatalf("text %q", s)
	}
	if err := c.WriteImage(image.NewRGBA(image.Rect(0, 0, 1, 1))); err != nil {
		t.Fatal(err)
	}
	if _, err := c.ReadText(); !errors.Is(err, platform.ErrNoData) {
		t.Fatal("image did not replace text")
	}
	if m, err := c.ReadImage(); err != nil || m.Bounds().Dx() != 1 {
		t.Fatal("image lost")
	}
	fc := c.(platform.FileClipboard)
	if err := fc.WriteFiles([]string{"/tmp/a b.txt", "/tmp/c"}); err != nil {
		t.Fatal(err)
	}
	if f, err := fc.ReadFiles(); err != nil || !reflect.DeepEqual(f, []string{"/tmp/a b.txt", "/tmp/c"}) {
		t.Fatalf("files %v %v", f, err)
	}
	if err := c.(platform.SecretClipboard).WriteSecret("пароль"); err != nil || !d.ClipboardSecret() {
		t.Fatal("secret not marked")
	}
	asked := 0
	lc := c.(platform.LazyClipboard)
	if err := lc.WriteLazy([]string{platform.MimeURIList}, func(string) ([]byte, error) {
		asked++
		return platform.URIList([]string{"/srv/x"}), nil
	}); err != nil || asked != 0 || d.ClipboardSecret() {
		t.Fatal("lazy data asked for before the paste")
	}
	if f, err := fc.ReadFiles(); err != nil || !reflect.DeepEqual(f, []string{filepath.FromSlash("/srv/x")}) || asked != 1 {
		t.Fatalf("lazy files %v %v, asked %d", f, err, asked)
	}
	if ev := d.Drain(); len(ev) != 5 || ev[0] != (platform.ClipboardEvent{}) {
		t.Fatalf("clipboard events %v", ev)
	}

	dl := d.Dialogs()
	if files, err := dl.OpenFiles(platform.OpenOptions{Title: "open"}); files != nil || err != nil {
		t.Fatal("default dialogs do not cancel")
	}
	if n, _ := dl.Message(platform.MessageOptions{Text: "?"}); n != -1 {
		t.Fatal("message not dismissed")
	}
	rec := &Cancel{}
	d.SetDialogs(rec)
	if _, err := dl.SaveFile(platform.SaveOptions{Name: "a.txt"}); err != nil { // the old handle follows SetDialogs
		t.Fatal(err)
	}
	if len(rec.Asked) != 1 || rec.Asked[0].(platform.SaveOptions).Name != "a.txt" {
		t.Fatalf("asked %v", rec.Asked)
	}

	if d.Settings().DoubleClick != platform.DefaultSettings.DoubleClick {
		t.Fatal("default settings")
	}
	s := d.Settings()
	s.ColorScheme, s.ReduceMotion = platform.SchemeDark, true
	d.SetSettings(s)
	if !reflect.DeepEqual(d.Drain(), []platform.Event{platform.SettingsEvent{Settings: s}}) || d.Settings().ColorScheme != platform.SchemeDark {
		t.Fatal("settings change")
	}
}
