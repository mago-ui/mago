// Command events opens a window through the platform layer and prints every
// event it gets: the step 2 demo of docs/implementation-plan.md.
//
// It draws without fonts: a square moving across the window (frames keep
// coming while the window is moved or resized), a dot under the pointer, and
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
	"os"
	"reflect"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/mago-ui/mago/internal/platform"
	"github.com/mago-ui/mago/internal/platform/native"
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

// Drawing: BGRX pixels, full redraw every frame.

const box, gap, margin = 10, 3, 24

func caretRect(st *state) image.Rectangle {
	n := utf8.RuneCountInString(st.text) + utf8.RuneCountInString(st.preedit)
	s := float64(st.scale)
	x := int(float64(margin+n*(box+gap)) * s)
	y := int(float64(margin+60) * s)
	return image.Rect(x, y, x+int(2*s), y+int(22*s))
}

func draw(w platform.Window, st *state, t time.Duration) {
	b, err := w.Buffer()
	if err != nil {
		log.Printf("buffer: %v", err)
		return
	}
	dark := st.settings.ColorScheme == platform.SchemeDark
	bg, fg := color.NRGBA{0xfe, 0xf7, 0xff, 255}, color.NRGBA{0x1d, 0x1b, 0x20, 255}
	if dark {
		bg, fg = color.NRGBA{0x14, 0x12, 0x18, 255}, color.NRGBA{0xe6, 0xe0, 0xe9, 255}
	}
	accent := color.NRGBA{0x67, 0x50, 0xa4, 255}
	if st.settings.HasAccent {
		accent = st.settings.Accent
	}
	s := float64(st.scale)
	px := func(v float64) int { return int(v * s) }
	full := image.Rect(0, 0, b.Width, b.Height)
	fill(b, full, bg)

	// A square crossing the window every 3 seconds.
	travel := float64(b.Width) - 40*s
	phase := float64(t%(3*time.Second)) / float64(3*time.Second)
	x := int(travel * phase)
	fill(b, image.Rect(x, px(margin), x+px(40), px(margin+40)), accent)

	// The text line.
	y := px(margin + 60)
	i := 0
	for range st.text {
		x := px(float64(margin + i*(box+gap)))
		fill(b, image.Rect(x, y+px(4), x+px(box), y+px(20)), fg)
		i++
	}
	for off := range st.preedit {
		x := px(float64(margin + i*(box+gap)))
		c := fg
		if off >= st.caretStart && off < st.caretEnd {
			c = accent // the part the input method converts
		}
		outline(b, image.Rect(x, y+px(4), x+px(box), y+px(20)), c, max(1, px(1)))
		fill(b, image.Rect(x, y+px(22), x+px(box), y+px(23)), c)
		i++
	}
	fill(b, caretRect(st), fg)

	if st.inside {
		cx, cy := int(st.px), int(st.py)
		fill(b, image.Rect(cx-px(3), cy-px(3), cx+px(3), cy+px(3)), accent)
	}
	if err := w.Present(nil); err != nil {
		log.Printf("present: %v", err)
	}
}

func fill(b *platform.Buffer, r image.Rectangle, c color.NRGBA) {
	r = r.Intersect(image.Rect(0, 0, b.Width, b.Height))
	for y := r.Min.Y; y < r.Max.Y; y++ {
		row := b.Pix[y*b.Stride:]
		for x := r.Min.X; x < r.Max.X; x++ {
			row[x*4], row[x*4+1], row[x*4+2], row[x*4+3] = c.B, c.G, c.R, 0xff
		}
	}
}

func outline(b *platform.Buffer, r image.Rectangle, c color.NRGBA, t int) {
	fill(b, image.Rect(r.Min.X, r.Min.Y, r.Max.X, r.Min.Y+t), c)
	fill(b, image.Rect(r.Min.X, r.Max.Y-t, r.Max.X, r.Max.Y), c)
	fill(b, image.Rect(r.Min.X, r.Min.Y, r.Min.X+t, r.Max.Y), c)
	fill(b, image.Rect(r.Max.X-t, r.Min.Y, r.Max.X, r.Max.Y), c)
}
