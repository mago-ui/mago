package m3_test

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

	"github.com/mago-ui/mago/examples/gallery/gallery"
	"github.com/mago-ui/mago/internal/gpu/soft"
	"github.com/mago-ui/mago/m3"
	"github.com/mago-ui/mago/m3/icons"
	"github.com/mago-ui/mago/paint"
	"github.com/mago-ui/mago/text"
	"github.com/mago-ui/mago/theme"
	"github.com/mago-ui/mago/ui"
	"github.com/mago-ui/mago/ui/key"
)

var update = flag.Bool("update", false, "rewrite the snapshots in testdata")

var (
	fontsOnce sync.Once
	fonts     *text.Fonts
)

func testFonts(t testing.TB) *text.Fonts {
	fontsOnce.Do(func() {
		fs := text.NewFonts()
		files, _ := filepath.Glob("../text/testdata/fonts/*.[ot]tf")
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

type fn func() ui.Node

func (f fn) Build() ui.Node { return f() }

// win is a window over root with a clock.
type win struct {
	*ui.Window
	now time.Duration
}

// newWin opens a window in Russian, the language of most tests; the
// defaults in English are in TestDefaultLabels and the gallery's tests.
func newWin(t testing.TB, root ui.Component, w, h float32, dark bool) *win {
	return newWinIn(t, "ru", root, w, h, dark)
}

func newWinIn(t testing.TB, lang string, root ui.Component, w, h float32, dark bool) *win {
	env := &ui.Env{Fonts: testFonts(t), Dark: dark, Behavior: ui.BehaviorFor("linux"), Locale: ui.NewLocale(lang)}
	ww := &win{Window: ui.NewWindow(root, env)}
	ww.Resize(ui.Size{W: w, H: h}, 1)
	ww.frame()
	return ww
}

func (w *win) frame() *paint.List {
	w.now += 16 * time.Millisecond
	l, _ := w.Frame(w.now)
	return l
}

// settle draws frames until nothing animates.
func (w *win) settle() *paint.List {
	l := w.frame()
	for i := 0; i < 200 && w.NeedsFrame(); i++ {
		if t, ok := w.Wake(); ok && t > w.now {
			w.now = t - 16*time.Millisecond
		}
		l = w.frame()
	}
	return l
}

func (w *win) click(x, y float32) {
	w.Event(ui.PointerEvent{Kind: ui.PointerMove, Pos: paint.Pt(x, y), Time: w.now})
	w.Event(ui.PointerEvent{Kind: ui.PointerPress, Pos: paint.Pt(x, y), Button: ui.ButtonLeft, Buttons: ui.ButtonLeft, Time: w.now})
	w.Event(ui.PointerEvent{Kind: ui.PointerRelease, Pos: paint.Pt(x, y), Button: ui.ButtonLeft, Time: w.now})
	w.frame()
}

func center(n *ui.SemNode) (float32, float32) {
	return (n.Bounds.X0 + n.Bounds.X1) / 2, (n.Bounds.Y0 + n.Bounds.Y1) / 2
}

func render(l *paint.List, w, h int) *image.RGBA {
	tg := soft.NewTarget(w, h)
	var r soft.Renderer
	r.Render(tg, l, []image.Rectangle{image.Rect(0, 0, w, h)})
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	for i := 0; i < len(tg.Pix); i += 4 {
		// Premultiplied BGRA to RGBA; the window background is opaque.
		img.Pix[i], img.Pix[i+1], img.Pix[i+2], img.Pix[i+3] = tg.Pix[i+2], tg.Pix[i+1], tg.Pix[i], tg.Pix[i+3]
	}
	return img
}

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
	if want.Bounds() != img.Bounds() {
		t.Fatalf("size %v, want %v", img.Bounds(), want.Bounds())
	}
	bad, worst := 0, 0
	for y := range img.Rect.Dy() {
		for x := range img.Rect.Dx() {
			r0, g0, b0, _ := want.At(x, y).RGBA()
			p := img.Pix[y*img.Stride+x*4:]
			d := max(abs(int(r0>>8)-int(p[0])), abs(int(g0>>8)-int(p[1])), abs(int(b0>>8)-int(p[2])))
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

func abs(x int) int {
	if x < 0 {
		return -x
	}
	return x
}

// TestGallery draws the gallery in the light and dark baseline themes.
func TestGallery(t *testing.T) {
	for _, dark := range []bool{false, true} {
		page := &gallery.Components{}
		root := fn(func() ui.Node {
			th := theme.Default(dark)
			return theme.Provide(th, ui.Box{Width: ui.Inf, Height: ui.Inf, Color: th.Colors.Surface,
				Padding: ui.All(24), Child: page.Build()})
		})
		const W, H = 720, 8420
		w := newWinIn(t, "en", root, W, H, dark)
		name := "gallery-light"
		if dark {
			name = "gallery-dark"
		}
		snapshot(t, name, render(w.settle(), W, H))
	}
}

func TestButtonClicks(t *testing.T) {
	var clicks int
	disabled := false
	w := newWin(t, fn(func() ui.Node {
		return ui.Column(
			m3.Button{Label: "Подключиться", Icon: icons.PlayArrow, OnClick: func() { clicks++ }, Disabled: disabled},
			m3.FAB{Icon: icons.Add, Text: "Новое", OnClick: func() { clicks += 10 }},
		)
	}), 400, 300, false)
	tree := w.Semantics()
	b := tree.Find(ui.RoleButton, "Подключиться")
	if b == nil {
		t.Fatalf("no button in\n%s", tree)
	}
	if b.Bounds.H() != 48 { // a 40 dp button in its 48 dp touch target
		t.Errorf("button height %g", b.Bounds.H())
	}
	w.click(center(b))
	if clicks != 1 {
		t.Errorf("%d clicks", clicks)
	}
	w.Act(tree.Find(ui.RoleButton, "Новое").ID, ui.ActionActivate)
	if clicks != 11 {
		t.Errorf("%d clicks after the FAB", clicks)
	}
	disabled = true
	w.Invalidate()
	w.frame()
	w.click(center(w.Semantics().Find(ui.RoleButton, "Подключиться")))
	if clicks != 11 || !w.Semantics().Find(ui.RoleButton, "Подключиться").Disabled {
		t.Errorf("a disabled button clicked: %d", clicks)
	}
}

func TestIconButtonToggle(t *testing.T) {
	on := false
	w := newWin(t, fn(func() ui.Node {
		return m3.IconButton{Kind: m3.FilledIcon, Icon: icons.Star, Label: "Избранное", Toggle: true, Selected: on,
			OnClick: func() { on = !on }}
	}), 200, 200, false)
	n := w.Semantics().Find(ui.RoleButton, "Избранное")
	if n == nil || n.Checked != ui.Unchecked {
		t.Fatalf("toggle: %v", n)
	}
	w.click(center(n))
	if !on || w.Semantics().Find(ui.RoleButton, "Избранное").Checked != ui.Checked {
		t.Errorf("not toggled on")
	}
}

// fills returns the colors of the solid fills of a list.
func strokes(l *paint.List) int {
	n := 0
	for i := range l.Len() {
		if l.Op(i).Kind == paint.OpStroke {
			n++
		}
	}
	return n
}

func TestFocusRing(t *testing.T) {
	w := newWin(t, fn(func() ui.Node {
		return ui.Column(m3.Button{Label: "Первая", OnClick: func() {}}, m3.Button{Label: "Вторая", OnClick: func() {}})
	}), 400, 200, false)
	if n := strokes(w.settle()); n != 0 {
		t.Fatalf("%d strokes before focus", n)
	}
	w.Event(ui.KeyEvent{Key: key.Tab, Pressed: true})
	w.Event(ui.KeyEvent{Key: key.Tab})
	if n := strokes(w.settle()); n != 1 {
		t.Errorf("%d strokes with keyboard focus, want the ring", n)
	}
	// A click hides the ring.
	w.click(5, 190)
	if n := strokes(w.settle()); n != 0 {
		t.Errorf("%d strokes after a click", n)
	}
}

func TestRipple(t *testing.T) {
	w := newWin(t, fn(func() ui.Node { return m3.Button{Label: "Нажми", OnClick: func() {}} }), 300, 100, false)
	w.settle()
	b := w.Semantics().Find(ui.RoleButton, "Нажми")
	x, y := center(b)
	w.Event(ui.PointerEvent{Kind: ui.PointerMove, Pos: paint.Pt(x, y), Time: w.now})
	w.Event(ui.PointerEvent{Kind: ui.PointerPress, Pos: paint.Pt(x, y), Button: ui.ButtonLeft, Buttons: ui.ButtonLeft, Time: w.now})
	w.frame()
	w.frame()
	if _, ok := w.Wake(); !ok {
		t.Fatal("the ripple asks for no frames")
	}
	w.Event(ui.PointerEvent{Kind: ui.PointerRelease, Pos: paint.Pt(x, y), Button: ui.ButtonLeft, Time: w.now})
	frames := 0
	for ; frames < 100; frames++ {
		w.now += 16 * time.Millisecond
		w.Frame(w.now)
		if _, ok := w.Wake(); !ok && !w.NeedsFrame() {
			break
		}
	}
	// Spread (225 ms) then fade (150 ms), at 16 ms a frame.
	if frames < 15 || frames > 30 {
		t.Errorf("the ripple took %d frames", frames)
	}
}

func TestGallerySemantics(t *testing.T) {
	page := &gallery.Components{}
	w := newWinIn(t, "en", fn(func() ui.Node { return page.Build() }), 720, 8420, false)
	s := w.Semantics().String()
	for _, want := range []string{
		`heading "Buttons"`, `button "Filled"`, `button "With an icon"`, `button "Disabled" disabled`,
		`button "Settings"`, `button "Favorites" unchecked`, `button "Favorites" checked`,
		`button "New connection"`, `button "Edit"`, `image "add"`, `button "中文"`, `button "日本語"`,
		`textfield "中文" value="你好，世界！"`, `textfield "日本語" value="こんにちは、世界！"`,
		`textfield "Address" (A name or an IP address)`, `textfield "Port" value="70000" (A number from 1 to 65535)`,
		`textfield "User" value="admin" disabled`, `button "Clear"`,
		`checkbox "Remember me" checked`, `checkbox "All files" mixed`, `checkbox "Disabled" checked disabled`,
		`radiogroup "Protocol"`, `radio "SSH" checked`, `radio "Telnet" unchecked disabled`,
		`switch "Wi-Fi" checked`, `switch "VPN" unchecked`, `slider "Quality" value="6" 6/0..10`,
		`slider "Disabled" value="0.7" 0.7/0..1 disabled`,
		`textfield "Find a connection" value="srv"`, `radiogroup "View"`, `radio "List" checked`,
		`radio "Light" unchecked disabled`, `combobox "Sort" value="By name" (The order in the library)`,
		`spinbutton "Port" value="22" 22/1..65535`, `button "Host name" value="srv-01"`,
		`switch "Connect on start" (Open a session when the application starts) checked`,
		`combobox "Sort" value="By name"`, `button "Delete"`, `button "Connection log"`,
		`switch "Disabled" checked disabled`,
		`button "srv-01 An elevated card, clickable"`, `list "Connections"`,
		`button "srv-01" (SSH · root) selected`, `listitem`, `checkbox unchecked`,
		`group "Actions and filters"`, `button "Open a terminal"`, `checkbox "SSH" checked`,
		`checkbox "Telnet" unchecked disabled`, `button "production" selected`, `button "Delete: production"`,
		`button "Delete: archive" disabled`,
		`group "Library"`, `slider "Library" value="200" 200/160..320`, `group "Content"`,
		`group "srv-01"`, `button "Properties" unchecked`, `button "Library" checked`,
		`tree "Library"`, `treeitem "Clients" level=1 expanded`, `treeitem "daisy.local" level=4 expanded`,
		`treeitem "web-01" (web-01.daisy.local) level=5 selected`, `treeitem "db-01" level=5 collapsed`,
		`button "Dialog"`, `button "Bottom sheet"`, `button "More"`, `button "Sync"`,
		`progressbar "Upload" value="40%" 0.4/0..1`, `progressbar "Connecting"`, `progressbar "Syncing" value="65%"`,
		`text "There are new ones"`, `text "3"`, `text "999+"`, `button "Notifications" (7 new)`, `text "New"`,
		`button "Settings"`, `button "Move to a folder"`, `group "The system's secret store is unavailable.`,
		`heading "Nothing found"`, `button "Advanced" (Proxy, encoding, keepalive) collapsed`,
		`heading "Command palette"`, `button "Command palette"`,
		`image "Remote screen"`, `textfield "Terminal" value="Mago: the x/terminal terminal.`,
		`group "Connections"`, `heading "Connections"`, `tablist "View"`, `tab "All" selected`,
		`tablist "Sections"`, `tab "Library" selected`, `tab "Sessions" (2)`, `tablist "Mago"`,
		`tab "All connections" (24) selected`, `heading "Clients"`, `tab "Archive" disabled`,
		`heading "Large, scrolled"`, `tablist "Details"`, `button "Modal drawer"`,
	} {
		if !strings.Contains(s, want) {
			t.Errorf("no %s in\n%s", want, s)
		}
	}
}
