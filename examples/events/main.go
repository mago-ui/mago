// Command events opens a window through the platform layer and prints every
// event it gets: the step 2 demo of docs/implementation-plan.md.
//
// It draws with paint and the software renderer: a card with a shadow
// moving across the window (frames keep coming while the window is moved
// or resized), a progress ring, a dot under the pointer, and a text editor
// on system fonts (the text package, step 4). Input method text being
// composed is underlined; the system candidate window should open at the
// caret.
//
// Editing keys work as in any editor: arrows (with Shift to select, Ctrl
// for words), Home, End, Backspace, Delete, Enter, Ctrl+A, Ctrl+Z,
// Ctrl+Y or Ctrl+Shift+Z, Ctrl+C, Ctrl+X, Ctrl+V; click, drag, double and
// triple click. F1 cycles the cursor shape, F2 changes the title.
package main

import (
	"flag"
	"fmt"
	"image"
	"image/color"
	"log"
	"math"
	"os"
	"reflect"
	"runtime"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/mago-ui/mago/internal/gpu/soft"
	"github.com/mago-ui/mago/internal/platform"
	"github.com/mago-ui/mago/internal/platform/native"
	"github.com/mago-ui/mago/paint"
	"github.com/mago-ui/mago/text"
)

func main() {
	timeout := flag.Duration("timeout", 0, "close after this long (0: when the window is closed)")
	flag.Parse()
	log.SetFlags(log.Lmicroseconds)
	d, err := native.New()
	if err != nil {
		log.Fatal(err)
	}
	if err := d.Run(func() { run(d, *timeout) }); err != nil {
		log.Fatal(err)
	}
	os.Exit(0)
}

type state struct {
	fonts    *text.Fonts
	title    *text.Layout
	ed       *text.Editor
	px, py   float32
	inside   bool
	cursor   platform.Cursor
	settings platform.Settings
	scale    float32
	// Clicks: the time and place of the last press, for double clicks;
	// dragging while the left button is held.
	lastPress  time.Duration
	pressX     float32
	pressY     float32
	clicks     int
	dragging   bool
	caretReset time.Duration // the caret blinks from here
	now        time.Duration
}

func run(d platform.Driver, timeout time.Duration) {
	st := &state{settings: d.Settings(), scale: 1}
	log.Printf("settings: %+v", st.settings)
	t0 := time.Now()
	st.fonts = text.NewFonts()
	if err := st.fonts.AddSystem(); err != nil {
		log.Printf("fonts: %v", err)
	}
	log.Printf("font index: %v", time.Since(t0).Round(time.Millisecond))
	st.ed = &text.Editor{Fonts: st.fonts, WordStarts: runtime.GOOS == "windows",
		Params: text.Params{Style: text.Style{Size: 16, LineHeight: 24}}}
	st.ed.SetText("Hello, Mago! 你好，世界 — こんにちは — مرحبا 123 — Привет 👋🏽")
	w, err := d.NewWindow(platform.Options{Title: "Mago: platform events", Size: image.Pt(720, 360), MinSize: image.Pt(200, 120)})
	if err != nil {
		log.Fatal(err)
	}
	var stop <-chan time.Time
	if timeout > 0 {
		stop = time.After(timeout)
	}
	frames, second := 0, time.Now()
	var input platform.TextInputState
	for {
		var e platform.Event
		select {
		case e = <-d.Events():
		case <-stop:
			log.Printf("timeout, closing")
			w.Close()
			return
		}
		if _, ok := e.(platform.FrameEvent); !ok {
			log.Printf("%s", describe(e))
		}
		switch e := e.(type) {
		case platform.ConfigEvent:
			st.scale = e.Scale
		case platform.FrameEvent:
			draw(w, st, e.Time)
			frames++
			if dt := time.Since(second); dt >= 5*time.Second {
				log.Printf("frames: %.1f fps", float64(frames)/dt.Seconds())
				frames, second = 0, time.Now()
			}
			w.Invalidate() // keep animating
		case platform.CloseRequestEvent:
			w.Close()
			return
		case platform.SettingsEvent:
			st.settings = e.Settings
		case platform.TextEvent:
			st.ed.Commit(e.Text)
			st.caretReset = st.now
		case platform.PreeditEvent:
			st.ed.SetPreedit(e.Text, e.CaretStart)
		case platform.DeleteSurroundingEvent:
			st.ed.DeleteSurrounding(e.Before, e.After)
		case platform.PointerEvent:
			st.px, st.py = e.X, e.Y
			st.inside = e.Kind != platform.PointerLeave
			pointer(st, e)
		case platform.KeyEvent:
			if e.Pressed {
				key(d, w, st, e)
				st.caretReset = st.now
			}
		}
		a, c := st.ed.Selection()
		in := platform.TextInputState{Caret: caretRect(st), Surrounding: st.ed.Text(),
			Selection: struct{ Start, End int }{min(a, c), max(a, c)}}
		if in != input {
			input = in
			w.SetTextInput(&in)
		}
	}
}

func key(d platform.Driver, w platform.Window, st *state, e platform.KeyEvent) {
	ed := st.ed
	ctrl := e.Mods&(platform.ModCtrl|platform.ModSuper) != 0
	shift := e.Mods&platform.ModShift != 0
	is := func(r rune, k platform.Key) bool { return e.Logical == r || e.Key == k }
	move := func(plain, word text.Movement) {
		if ctrl {
			ed.Move(word, shift)
		} else {
			ed.Move(plain, shift)
		}
	}
	del := func(plain, word text.Movement) {
		if ctrl {
			ed.Delete(word)
		} else {
			ed.Delete(plain)
		}
	}
	switch {
	case e.Key == platform.KeyLeft:
		move(text.MoveLeft, text.MoveWordLeft)
	case e.Key == platform.KeyRight:
		move(text.MoveRight, text.MoveWordRight)
	case e.Key == platform.KeyUp:
		ed.Move(text.MoveUp, shift)
	case e.Key == platform.KeyDown:
		ed.Move(text.MoveDown, shift)
	case e.Key == platform.KeyHome:
		move(text.MoveLineStart, text.MoveTextStart)
	case e.Key == platform.KeyEnd:
		move(text.MoveLineEnd, text.MoveTextEnd)
	case e.Key == platform.KeyBackspace:
		del(text.MoveBackward, text.MoveWordBackward)
	case e.Key == platform.KeyDelete:
		del(text.MoveForward, text.MoveWordForward)
	case e.Key == platform.KeyEnter || e.Key == platform.KeyNumpadEnter:
		ed.Insert("\n")
	case e.Key == platform.KeyEscape:
		_, c := ed.Selection()
		ed.SetSelection(c, c)
	case ctrl && is('a', platform.KeyA):
		ed.SelectAll()
	case ctrl && (is('y', platform.KeyY) || shift && is('z', platform.KeyZ)):
		ed.Redo()
	case ctrl && is('z', platform.KeyZ):
		ed.Undo()
	case ctrl && (is('c', platform.KeyC) || is('x', platform.KeyX)):
		s := ed.Selected()
		if is('x', platform.KeyX) {
			s = ed.Cut()
		}
		if s != "" {
			if err := d.Clipboard().WriteText(s); err != nil {
				log.Printf("copy: %v", err)
			}
		}
	case ctrl && is('v', platform.KeyV):
		s, err := d.Clipboard().ReadText()
		log.Printf("paste: %q %v", s, err)
		ed.Insert(s)
	case e.Key == platform.KeyF1:
		st.cursor = (st.cursor + 1) % (platform.CursorNone + 1)
		w.SetCursor(st.cursor)
		log.Printf("cursor %d", st.cursor)
	case e.Key == platform.KeyF2:
		w.SetTitle(fmt.Sprintf("Mago: %d characters", utf8.RuneCountInString(ed.Text())))
	}
}

// pointer turns presses and drags in the editor into clicks: a press
// close to the last one in time and place counts as a double or triple
// click.
func pointer(st *state, e platform.PointerEvent) {
	x, y := e.X/st.scale-editorX, e.Y/st.scale-editorY
	switch {
	case e.Kind == platform.PointerPress && e.Button == platform.ButtonLeft:
		dist := float32(st.settings.DoubleClickDistance)
		if e.Time-st.lastPress <= st.settings.DoubleClick && abs(x-st.pressX) <= dist && abs(y-st.pressY) <= dist {
			st.clicks = st.clicks%3 + 1
		} else {
			st.clicks = 1
		}
		st.lastPress, st.pressX, st.pressY = e.Time, x, y
		st.ed.Click(x, y, st.clicks, e.Mods&platform.ModShift != 0)
		st.dragging = st.clicks == 1
		st.caretReset = st.now
	case e.Kind == platform.PointerRelease && e.Button == platform.ButtonLeft:
		st.dragging = false
	case e.Kind == platform.PointerMove && st.dragging && e.Buttons&platform.ButtonLeft != 0:
		st.ed.Drag(x, y)
		st.caretReset = st.now
	}
}

func abs(v float32) float32 {
	if v < 0 {
		return -v
	}
	return v
}

// describe prints an event without its Window field.
func describe(e platform.Event) string {
	v := reflect.ValueOf(e)
	var b strings.Builder
	b.WriteString(v.Type().Name())
	for i := range v.NumField() {
		f := v.Type().Field(i)
		if f.Name == "Window" {
			continue
		}
		fmt.Fprintf(&b, " %s=%v", f.Name, v.Field(i).Interface())
	}
	return b.String()
}

// Drawing: a paint display list rendered by the software renderer, full
// redraw every frame.

const margin = 24

// The editor's top left corner, in logical pixels.
const editorX, editorY = margin, margin + 96

func caretRect(st *state) image.Rectangle {
	r := st.ed.CaretRect(2).Offset(editorX, editorY)
	s := st.scale
	return image.Rect(int(r.X0*s), int(r.Y0*s), int(r.X1*s+0.999), int(r.Y1*s+0.999))
}

var renderer soft.Renderer

func rgb(c color.NRGBA) paint.Color { return paint.RGBA(c.R, c.G, c.B, c.A) }

func draw(w platform.Window, st *state, t time.Duration) {
	b, err := w.Buffer()
	if err != nil {
		log.Printf("buffer: %v", err)
		return
	}
	dark := st.settings.ColorScheme == platform.SchemeDark
	bg, fg, card := paint.Hex(0xFEF7FF), paint.Hex(0x1D1B20), paint.Hex(0xF3EDF7)
	if dark {
		bg, fg, card = paint.Hex(0x141218), paint.Hex(0xE6E0E9), paint.Hex(0x211F26)
	}
	accent := paint.Hex(0x6750A4)
	if st.settings.HasAccent {
		accent = rgb(st.settings.Accent)
	}
	s := st.scale
	width := float32(b.Width) / s

	var l paint.List
	l.FillRect(paint.XYWH(0, 0, float32(b.Width), float32(b.Height)), paint.Solid(bg))
	l.PushTransform(paint.Scale(s, s))

	// A card with an elevation shadow crossing the window every 3 seconds,
	// turning as it goes, and a spinning progress ring.
	phase := float32(t%(3*time.Second)) / float32(3*time.Second)
	x := (width - 40) * phase
	l.PushTransform(paint.Translate(x+20, margin+20).Mul(paint.Rotate(phase * 2 * math.Pi)))
	cardShape := paint.RoundRect(paint.XYWH(-20, -20, 40, 40), 12)
	l.Shadow(paint.RRect{Rect: cardShape.Rect.Offset(0, 4).Inset(-3), Radii: paint.Uniform(15)}, 8, paint.Hex(0).WithAlpha(0.15))
	l.Shadow(paint.RRect{Rect: cardShape.Rect.Offset(0, 1), Radii: paint.Uniform(12)}, 3, paint.Hex(0).WithAlpha(0.3))
	l.FillRRect(cardShape, paint.Linear(paint.Pt(-20, -20), paint.Pt(20, 20), paint.Pad,
		paint.Stop{Offset: 0, Color: accent}, paint.Stop{Offset: 1, Color: accent.WithAlpha(0.6)}))
	l.Pop()
	var ring paint.Path
	ring.Arc(width-margin-12, margin+20, 12, phase*4*math.Pi, 1.5*math.Pi)
	l.Stroke(&ring, paint.Stroke{Width: 4, Cap: paint.RoundCap}, paint.Solid(accent))

	// A title and the editor on a card.
	if st.title == nil {
		st.title = st.fonts.Layout("Mago: text without cgo. Type something",
			text.Params{Style: text.Style{Size: 22, Weight: text.Medium}})
	}
	st.title.Draw(&l, paint.Pt(margin, margin+52), paint.Solid(fg))
	st.ed.Params.Width = max(width-2*editorX, 40)
	_, h := st.ed.Layout().Size()
	l.FillRRect(paint.RoundRect(paint.XYWH(editorX-12, editorY-8, st.ed.Params.Width+24, h+16), 12), paint.Solid(card))
	st.now = t
	blink := st.settings.CaretBlink
	on := blink <= 0 || (t-st.caretReset)%blink < blink/2
	st.ed.Draw(&l, paint.Pt(editorX, editorY), text.Colors{Text: paint.Solid(fg),
		Selection: paint.Solid(accent.WithAlpha(0.3)), Caret: paint.Solid(accent), CaretWidth: 2}, on)
	l.Pop()

	if st.inside {
		var dot paint.Path
		dot.Circle(st.px, st.py, 4*s)
		l.Fill(&dot, paint.NonZero, paint.Solid(accent.WithAlpha(0.8)))
	}
	renderer.Render(soft.Target{Pix: b.Pix, Stride: b.Stride, Width: b.Width, Height: b.Height}, &l,
		[]image.Rectangle{image.Rect(0, 0, b.Width, b.Height)})
	if err := w.Present(nil); err != nil {
		log.Printf("present: %v", err)
	}
}
