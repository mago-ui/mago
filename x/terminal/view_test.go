package terminal

import (
	"bytes"
	"flag"
	"image"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/mago-ui/mago/internal/gpu/soft"
	"github.com/mago-ui/mago/paint"
	"github.com/mago-ui/mago/text"
	"github.com/mago-ui/mago/theme"
	"github.com/mago-ui/mago/ui"
	"github.com/mago-ui/mago/ui/key"
)

var (
	fontsOnce sync.Once
	fonts     *text.Fonts
)

func testFonts(t testing.TB) *text.Fonts {
	fontsOnce.Do(func() {
		fs := text.NewFonts()
		files, _ := filepath.Glob("../../text/testdata/fonts/*.[ot]tf")
		for _, f := range files {
			data, err := os.ReadFile(f)
			if err != nil {
				t.Fatal(err)
			}
			if err := fs.Add(data); err != nil {
				t.Fatal(err)
			}
		}
		// The same fonts and looks on every OS.
		fs.SetFallback(text.DefaultFallback("linux")...)
		fonts = fs
	})
	return fonts
}

type harness struct {
	*ui.Window
	now time.Duration
}

func newHarness(t testing.TB, root ui.Component, w, h float32) *harness {
	env := &ui.Env{Fonts: testFonts(t), Behavior: ui.BehaviorFor("linux")}
	hw := &harness{Window: ui.NewWindow(root, env)}
	hw.Resize(ui.Size{W: w, H: h}, 1)
	hw.frame()
	hw.frame()
	return hw
}

func (h *harness) frame() []image.Rectangle {
	h.now += 16 * time.Millisecond
	_, d := h.Frame(h.now)
	return d
}

func (h *harness) key(k key.Code, r rune, mods key.Modifiers) {
	h.Event(ui.KeyEvent{Key: k, Rune: r, Mods: mods, Pressed: true, Time: h.now})
	h.Event(ui.KeyEvent{Key: k, Rune: r, Mods: mods, Time: h.now})
	h.frame()
}

func (h *harness) pointer(kind ui.PointerKind, x, y float32, b ui.Buttons, mods key.Modifiers) {
	held := ui.Buttons(0)
	if kind == ui.PointerPress || kind == ui.PointerMove && b != 0 {
		held = ui.ButtonLeft
	}
	h.Event(ui.PointerEvent{Kind: kind, Pos: paint.Pt(x, y), Button: b, Buttons: held, Mods: mods, Time: h.now})
}

// viewApp is a window of one terminal view.
type viewApp struct {
	term    *Terminal
	input   bytes.Buffer
	resized [][2]int
	control Control
	onPaste func(string) bool
	opened  []string
}

func newViewApp() *viewApp { return &viewApp{term: New(80, 24)} }

func (a *viewApp) Build() ui.Node {
	th := theme.Default(true)
	return theme.Provide(th, View{Term: a.term, Label: "Терминал", Size: 14,
		OnInput:  func(b []byte) { a.input.Write(b) },
		OnResize: func(c, r int) { a.resized = append(a.resized, [2]int{c, r}) },
		OnPaste:  a.onPaste, Control: &a.control,
		OnLink: func(u string) { a.opened = append(a.opened, u) }})
}

func (a *viewApp) take() string {
	s := a.input.String()
	a.input.Reset()
	return s
}

func TestViewResize(t *testing.T) {
	a := newViewApp()
	h := newHarness(t, a, 400, 300)
	cols, rows := a.term.Size()
	if cols < 30 || cols > 60 || rows < 10 || rows > 20 {
		t.Fatalf("size %dx%d for 400×300", cols, rows)
	}
	if len(a.resized) == 0 || a.resized[len(a.resized)-1] != [2]int{cols, rows} {
		t.Errorf("OnResize %v, size %dx%d", a.resized, cols, rows)
	}
	h.Resize(ui.Size{W: 600, H: 300}, 1)
	h.frame()
	h.frame()
	if c, _ := a.term.Size(); c <= cols {
		t.Errorf("wider window, %d columns", c)
	}
	s := h.Semantics().Find(ui.RoleTextField, "Терминал")
	if s == nil || !s.Multiline {
		t.Errorf("semantics %v", s)
	}
}

func TestViewKeys(t *testing.T) {
	a := newViewApp()
	h := newHarness(t, a, 400, 300)
	h.Event(ui.KeyEvent{Key: key.Tab, Pressed: true}) // focus the view
	h.frame()
	a.take()
	steps := []struct {
		k    key.Code
		r    rune
		mods key.Modifiers
		want string
	}{
		{key.Enter, 0, 0, "\r"},
		{key.Tab, 0, 0, "\t"},
		{key.Tab, 0, key.ModShift, "\x1b[Z"},
		{key.Escape, 0, 0, "\x1b"},
		{key.Backspace, 0, 0, "\x7f"},
		{key.Up, 0, 0, "\x1b[A"},
		{key.Right, 0, key.ModCtrl, "\x1b[1;5C"},
		{key.PageDown, 0, 0, "\x1b[6~"},
		{key.F1, 0, 0, "\x1bOP"},
		{key.F12, 0, key.ModShift, "\x1b[24;2~"},
		{key.C, 'c', key.ModCtrl, "\x03"},
		{key.C, 'с', key.ModCtrl, "\x03"}, // Russian layout: the physical key
		{key.BracketLeft, '[', key.ModCtrl, "\x1b"},
		{key.B, 'b', key.ModAlt, "\x1bb"},
	}
	for _, s := range steps {
		h.key(s.k, s.r, s.mods)
		if got := a.take(); got != s.want {
			t.Errorf("key %v %q mods %v: sent %q, want %q", s.k, s.r, s.mods, got, s.want)
		}
	}
	// The text of Alt+b is not sent twice; other text is.
	h.Event(ui.TextEvent{Text: "b"})
	h.Event(ui.TextEvent{Text: "ls -l"})
	if got := a.take(); got != "ls -l" {
		t.Errorf("text %q", got)
	}
	// Application cursor keys.
	a.term.WriteString("\x1b[?1h")
	h.frame()
	h.key(key.Up, 0, 0)
	if got := a.take(); got != "\x1bOA" {
		t.Errorf("application Up %q", got)
	}
	// Tab did not move the focus away.
	if f := h.Semantics().Find(ui.RoleTextField, "Терминал"); !f.Focused {
		t.Error("the view lost the focus to Tab")
	}
}

func TestViewSelectionAndPaste(t *testing.T) {
	a := newViewApp()
	h := newHarness(t, a, 400, 300)
	a.term.WriteString("hello world\r\nsecond line")
	h.frame()
	v := h.view()
	cw, ch, pad := v.cellW, v.cellH, v.pad
	at := func(x, y int) (float32, float32) { return pad + (float32(x)+0.5)*cw, pad + (float32(y)+0.5)*ch }
	// Drag from "world" to "second".
	x0, y0 := at(6, 0)
	x1, y1 := at(5, 1)
	h.pointer(ui.PointerMove, x0, y0, 0, 0)
	h.pointer(ui.PointerPress, x0, y0, ui.ButtonLeft, 0)
	h.pointer(ui.PointerMove, x1, y1, ui.ButtonLeft, 0)
	h.pointer(ui.PointerRelease, x1, y1, ui.ButtonLeft, 0)
	h.frame()
	h.key(key.C, 'c', key.ModCtrl|key.ModShift)
	if s, _ := h.Env().Clipboard.ReadText(); s != "world\nsecond" {
		t.Errorf("copied %q", s)
	}
	// A double click takes a word.
	h.now += time.Second
	h.pointer(ui.PointerPress, x0, y0, ui.ButtonLeft, 0)
	h.pointer(ui.PointerRelease, x0, y0, ui.ButtonLeft, 0)
	h.pointer(ui.PointerPress, x0, y0, ui.ButtonLeft, 0)
	h.pointer(ui.PointerRelease, x0, y0, ui.ButtonLeft, 0)
	h.frame()
	h.key(key.C, 'c', key.ModCtrl|key.ModShift)
	if s, _ := h.Env().Clipboard.ReadText(); s != "world" {
		t.Errorf("double click copied %q", s)
	}
	// Paste, bracketed when the program asks.
	_ = h.Env().Clipboard.WriteText("echo 1\necho 2")
	a.take()
	h.key(key.V, 'v', key.ModCtrl|key.ModShift)
	if got := a.take(); got != "echo 1\recho 2" {
		t.Errorf("paste %q", got)
	}
	a.term.WriteString("\x1b[?2004h")
	h.frame()
	_ = h.Env().Clipboard.WriteText("rm -rf /tmp/x\x1b[201~oops")
	h.key(key.Insert, 0, key.ModShift)
	if got := a.take(); got != "\x1b[200~rm -rf /tmp/x[201~oops\x1b[201~" {
		t.Errorf("bracketed paste %q", got)
	}
}

func (h *harness) view() *viewElem {
	var found *viewElem
	var walk func(c *ui.Ctx)
	walk = func(c *ui.Ctx) {
		if v, ok := c.Element().(*viewElem); ok {
			found = v
			return
		}
		for i := range c.Len() {
			walk(c.Child(i))
		}
	}
	walk(h.Root())
	return found
}

func TestViewMouseAndScroll(t *testing.T) {
	a := newViewApp()
	h := newHarness(t, a, 400, 300)
	h.Event(ui.KeyEvent{Key: key.Tab, Pressed: true}) // focus the view
	_, rows := a.term.Size()
	for i := range rows + 30 {
		a.term.WriteString("line " + strings.Repeat("x", i%5) + "\r\n")
	}
	h.frame()
	v := h.view()
	// The wheel scrolls back through the scrollback.
	h.Event(ui.ScrollEvent{Pos: paint.Pt(50, 50), Delta: paint.Pt(0, -5*v.cellH)})
	h.frame()
	if v.scroll != 5 {
		t.Errorf("scrolled %d lines", v.scroll)
	}
	// Typing goes back to the bottom.
	h.Event(ui.TextEvent{Text: "x"})
	h.frame()
	if v.scroll != 0 {
		t.Errorf("still scrolled %d after typing", v.scroll)
	}
	// A program that takes the mouse gets SGR reports.
	a.term.WriteString("\x1b[?1000h\x1b[?1006h")
	h.frame()
	a.take()
	x, y := v.pad+2.5*v.cellW, v.pad+3.5*v.cellH
	h.pointer(ui.PointerMove, x, y, 0, 0)
	h.pointer(ui.PointerPress, x, y, ui.ButtonLeft, 0)
	h.pointer(ui.PointerRelease, x, y, ui.ButtonLeft, 0)
	h.Event(ui.ScrollEvent{Pos: paint.Pt(x, y), Delta: paint.Pt(0, v.cellH)})
	if got := a.take(); got != "\x1b[<0;3;4M\x1b[<0;3;4m\x1b[<65;3;4M" {
		t.Errorf("mouse reports %q", got)
	}
}

func TestViewDamage(t *testing.T) {
	a := newViewApp()
	h := newHarness(t, a, 400, 300)
	a.term.WriteString("first\r\nsecond")
	h.frame()
	a.term.WriteString("!")
	damage := h.frame()
	v := h.view()
	for _, d := range damage {
		// Glyphs may reach a little past their row.
		if float32(d.Min.Y) < v.pad+v.cellH-6 || float32(d.Max.Y) > v.pad+2*v.cellH+6 {
			t.Errorf("damage %v beyond the second row", damage)
		}
	}
}

func TestViewSnapshot(t *testing.T) {
	a := newViewApp()
	h := newHarness(t, a, 480, 200)
	a.term.WriteString("\x1b[1;32muser@srv\x1b[0m:\x1b[1;34m~\x1b[0m$ ls\r\n" +
		"\x1b[34mbin\x1b[0m  \x1b[32mrun.sh\x1b[0m  \x1b[4mREADME\x1b[0m  \x1b[7m inverse \x1b[0m\r\n")
	for i := range 16 {
		a.term.WriteString("\x1b[48;5;" + string(rune('0'+i/10)) + string(rune('0'+i%10)) + "m  ")
	}
	a.term.WriteString("\x1b[0m\r\n\x1b[38;2;255;128;0mtruecolor\x1b[0m ┌─┬┐ ┏━┓ ╭╮ █▀▄▌▐░▒▓ 中文\r\n$ ")
	h.Event(ui.KeyEvent{Key: key.Tab, Pressed: true})
	h.frame()
	list := h.frameList()
	tg := soft.NewTarget(480, 200)
	var r soft.Renderer
	r.Render(tg, list, []image.Rectangle{image.Rect(0, 0, 480, 200)})
	img := image.NewRGBA(image.Rect(0, 0, 480, 200))
	for i := 0; i < len(tg.Pix); i += 4 {
		img.Pix[i], img.Pix[i+1], img.Pix[i+2], img.Pix[i+3] = tg.Pix[i+2], tg.Pix[i+1], tg.Pix[i], tg.Pix[i+3]
	}
	snapshot(t, "view", img)
}

func (h *harness) frameList() *paint.List {
	h.now += 16 * time.Millisecond
	l, _ := h.Frame(h.now)
	return l
}

var update = flag.Bool("update", false, "rewrite the snapshots in testdata")

func snapshot(t *testing.T, name string, img *image.RGBA) {
	t.Helper()
	file := filepath.Join("testdata", name+".png")
	if *update {
		var buf bytes.Buffer
		if err := png.Encode(&buf, img); err != nil {
			t.Fatal(err)
		}
		if err := os.MkdirAll("testdata", 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(file, buf.Bytes(), 0o644); err != nil {
			t.Fatal(err)
		}
		return
	}
	data, err := os.ReadFile(file)
	if err != nil {
		t.Fatalf("%v (run with -update to create it)", err)
	}
	want, err := png.Decode(bytes.NewReader(data))
	if err != nil {
		t.Fatal(err)
	}
	bad, worst := 0, 0
	for y := range img.Rect.Dy() {
		for x := range img.Rect.Dx() {
			r0, g0, b0, _ := want.At(x, y).RGBA()
			p := img.Pix[y*img.Stride+x*4:]
			d := max(diff(int(r0>>8), int(p[0])), diff(int(g0>>8), int(p[1])), diff(int(b0>>8), int(p[2])))
			worst = max(worst, d)
			if d > 2 {
				bad++
			}
		}
	}
	if bad*1000 > img.Rect.Dx()*img.Rect.Dy() || worst > 32 {
		t.Errorf("%s: %d pixels differ by more than 2, worst %d; run with -update after an intended change", name, bad, worst)
	}
}

func diff(a, b int) int {
	if a > b {
		return a - b
	}
	return b - a
}

// TestViewFlood writes 100 MB to a terminal while the window draws:
// the frames keep coming, as the writes let go of the terminal often.
func TestViewFlood(t *testing.T) {
	size := 100 << 20
	if testing.Short() {
		size = 10 << 20
	}
	a := newViewApp()
	h := newHarness(t, a, 800, 600)
	chunk := bytes.Repeat([]byte("\x1b[32mINFO\x1b[0m request handled in 12ms path=/api/v1/items status=200 中文\r\n"), 400)
	done := make(chan time.Duration)
	go func() {
		start := time.Now()
		for n := 0; n < size; n += len(chunk) {
			a.term.Write(chunk)
		}
		done <- time.Since(start)
	}()
	var frames int
	var worst time.Duration
	for {
		select {
		case d := <-done:
			t.Logf("%d MB in %v, %d frames, the slowest %v", size>>20, d, frames, worst)
			if frames < 10 {
				t.Errorf("%d frames while writing", frames)
			}
			if worst > time.Second {
				t.Errorf("a frame took %v", worst)
			}
			return
		default:
		}
		start := time.Now()
		h.frame()
		worst = max(worst, time.Since(start))
		frames++
	}
}
