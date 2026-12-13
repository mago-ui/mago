// Command events opens a window through the platform layer and prints every
// event it gets: the step 2 demo of docs/implementation-plan.md.
//
// It draws with paint and the software renderer, still without fonts: a
// card with a shadow moving across the window (frames keep coming while the
// window is moved or resized), a progress ring, a dot under the pointer, and
// a text line where each typed character is a box. Input method text being
// composed shows as underlined boxes; the system candidate window should
// open at the caret after them.
//
// Keys: Backspace deletes, Escape clears, Ctrl+C copies the text, Ctrl+V
// pastes, F1 cycles the cursor shape, F2 changes the title.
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
	"strings"
	"time"
	"unicode/utf8"

	"github.com/mago-ui/mago/internal/gpu/soft"
	"github.com/mago-ui/mago/internal/platform"
	"github.com/mago-ui/mago/internal/platform/native"
	"github.com/mago-ui/mago/paint"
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
	text       string
	preedit    string
	caretStart int // bytes in preedit
	caretEnd   int
	px, py     float32
	inside     bool
	cursor     platform.Cursor
	settings   platform.Settings
	scale      float32
}

func run(d platform.Driver, timeout time.Duration) {
	st := &state{settings: d.Settings(), scale: 1}
	log.Printf("settings: %+v", st.settings)
	w, err := d.NewWindow(platform.Options{Title: "Mago — события платформы", Size: image.Pt(720, 360), MinSize: image.Pt(200, 120)})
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
			st.text += e.Text
			st.preedit = ""
		case platform.PreeditEvent:
			st.preedit, st.caretStart, st.caretEnd = e.Text, e.CaretStart, e.CaretEnd
		case platform.DeleteSurroundingEvent:
			st.text = st.text[:max(0, len(st.text)-e.Before)]
		case platform.PointerEvent:
			st.px, st.py = e.X, e.Y
			st.inside = e.Kind != platform.PointerLeave
		case platform.KeyEvent:
			if e.Pressed {
				key(d, w, st, e)
			}
		}
		in := platform.TextInputState{Caret: caretRect(st), Surrounding: st.text,
			Selection: struct{ Start, End int }{len(st.text), len(st.text)}}
		if in != input {
			input = in
			w.SetTextInput(&in)
		}
	}
}

func key(d platform.Driver, w platform.Window, st *state, e platform.KeyEvent) {
	ctrl := e.Mods&platform.ModCtrl != 0
	switch {
	case e.Key == platform.KeyBackspace && st.preedit == "":
		_, n := utf8.DecodeLastRuneInString(st.text)
		st.text = st.text[:len(st.text)-n]
	case e.Key == platform.KeyEscape:
		st.text = ""
	case ctrl && (e.Logical == 'c' || e.Key == platform.KeyC):
		if err := d.Clipboard().WriteText(st.text); err != nil {
			log.Printf("copy: %v", err)
		}
	case ctrl && (e.Logical == 'v' || e.Key == platform.KeyV):
		s, err := d.Clipboard().ReadText()
		log.Printf("paste: %q %v", s, err)
		st.text += strings.ReplaceAll(s, "\n", " ")
	case e.Key == platform.KeyF1:
		st.cursor = (st.cursor + 1) % (platform.CursorNone + 1)
		w.SetCursor(st.cursor)
		log.Printf("cursor %d", st.cursor)
	case e.Key == platform.KeyF2:
		w.SetTitle(fmt.Sprintf("Mago — %d символов", utf8.RuneCountInString(st.text)))
	}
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

const box, gap, margin = 10, 3, 24

func caretRect(st *state) image.Rectangle {
	n := utf8.RuneCountInString(st.text) + utf8.RuneCountInString(st.preedit)
	s := float64(st.scale)
	x := int(float64(margin+n*(box+gap)) * s)
	y := int(float64(margin+60) * s)
	return image.Rect(x, y, x+int(2*s), y+int(22*s))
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

	// The text line on a card.
	y := float32(margin + 60)
	n := utf8.RuneCountInString(st.text) + utf8.RuneCountInString(st.preedit)
	l.FillRRect(paint.RoundRect(paint.XYWH(margin-8, y-6, float32(n*(box+gap))+20, 36), 12), paint.Solid(card))
	i := 0
	for range st.text {
		x := float32(margin + i*(box+gap))
		l.FillRRect(paint.RoundRect(paint.XYWH(x, y+4, box, 16), 2), paint.Solid(fg))
		i++
	}
	for off := range st.preedit {
		x := float32(margin + i*(box+gap))
		c := fg
		if off >= st.caretStart && off < st.caretEnd {
			c = accent // the part the input method converts
		}
		l.StrokeRRect(paint.RoundRect(paint.XYWH(x+0.5, y+4.5, box-1, 15), 2), paint.Stroke{Width: 1}, paint.Solid(c))
		l.FillRect(paint.XYWH(x, y+22, box, 1), paint.Solid(c))
		i++
	}
	l.Pop()
	l.FillRect(paint.RectOf(caretRect(st)), paint.Solid(fg))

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
