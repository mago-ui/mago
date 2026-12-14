package ui

import (
	"fmt"
	"image"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/mago-ui/mago/paint"
	"github.com/mago-ui/mago/text"
	"github.com/mago-ui/mago/ui/key"
)

var (
	fontsOnce sync.Once
	fonts     *text.Fonts
)

func testFonts(t testing.TB) *text.Fonts {
	fontsOnce.Do(func() {
		fs := text.NewFonts()
		files, err := filepath.Glob("../text/testdata/fonts/*.[ot]tf")
		if err != nil || len(files) == 0 {
			t.Fatalf("no test fonts: %v", err)
		}
		for _, f := range files {
			data, err := os.ReadFile(f)
			if err != nil {
				t.Fatal(err)
			}
			if err := fs.Add(data); err != nil {
				t.Fatalf("%s: %v", f, err)
			}
		}
		fs.SetFallback("Noto Sans", "Noto Sans Arabic", "Noto Sans Hebrew", "Noto Sans CJK SC", "Noto Color Emoji")
		fonts = fs
	})
	return fonts
}

// harness drives a Window like the app does.
type harness struct {
	t   testing.TB
	w   *Window
	now time.Duration
}

func newHarness(t testing.TB, root Component, w, h float32) *harness {
	env := &Env{Fonts: testFonts(t), Behavior: BehaviorFor("linux")}
	env.Behavior.CaretBlink = 0
	hs := &harness{t: t, w: NewWindow(root, env)}
	hs.w.Resize(Size{w, h}, 1)
	hs.frame()
	return hs
}

// frame draws a frame and returns its damage.
func (h *harness) frame() []image.Rectangle {
	h.now += 16 * time.Millisecond
	_, d := h.w.Frame(h.now)
	return d
}

func (h *harness) pointer(kind PointerKind, x, y float32, buttons Buttons) {
	h.now += time.Millisecond
	b := Buttons(0)
	if kind == PointerPress || kind == PointerRelease {
		b = ButtonLeft
	}
	h.w.Event(PointerEvent{Kind: kind, Pos: paint.Pt(x, y), Button: b, Buttons: buttons, Time: h.now})
}

func (h *harness) click(x, y float32) {
	h.pointer(PointerMove, x, y, 0)
	h.pointer(PointerPress, x, y, ButtonLeft)
	h.pointer(PointerRelease, x, y, 0)
	h.frame()
}

func (h *harness) key(k key.Code, r rune, mods key.Modifiers) {
	h.now += time.Millisecond
	h.w.Event(KeyEvent{Key: k, Rune: r, Mods: mods, Pressed: true, Time: h.now})
	h.w.Event(KeyEvent{Key: k, Rune: r, Mods: mods, Time: h.now})
	h.frame()
}

func (h *harness) typeText(s string) {
	h.w.Event(TextEvent{Text: s})
	h.frame()
}

// find returns the elements whose node satisfies f, in tree order.
func (h *harness) find(f func(Node) bool) []*Ctx {
	var out []*Ctx
	var walk func(c *Ctx)
	walk = func(c *Ctx) {
		if c.node != nil && f(c.node) {
			out = append(out, c)
		}
		for _, k := range c.kids {
			walk(k)
		}
	}
	walk(h.w.top)
	return out
}

// texts returns the strings of all Text nodes in tree order.
func (h *harness) texts() []string {
	var s []string
	for _, c := range h.find(func(n Node) bool { _, ok := n.(Text); return ok }) {
		s = append(s, c.node.(Text).Text)
	}
	return s
}

// rect returns an element's box in window coordinates.
func rect(c *Ctx) paint.Rect {
	return c.xf.TransformRect(paint.XYWH(0, 0, c.size.W, c.size.H))
}

func center(c *Ctx) (float32, float32) {
	r := rect(c)
	return (r.X0 + r.X1) / 2, (r.Y0 + r.Y1) / 2
}

// fn is a Component from a function.
type fn func() Node

func (f fn) Build() Node { return f() }

func TestFlexLayout(t *testing.T) {
	box := func(w, h float32) Node { return Box{Width: w, Height: h} }
	h := newHarness(t, fn(func() Node {
		return Column(
			Flex{Axis: Horizontal, Gap: 10, Children: []Node{box(20, 10), Expanded(box(0, 30)), box(40, 10)}},
			Flex{Axis: Horizontal, Main: SpaceBetween, Cross: CrossCenter, Children: []Node{box(10, 10), box(10, 20)}},
			Pad(All(5), box(10, 10)),
			Box{Width: 50, Height: 50, Align: Center, Child: box(10, 10)},
		)
	}), 200, 300)
	boxes := h.find(func(n Node) bool {
		b, ok := n.(Box)
		return ok && b.Width == 10 || ok && b.Width == 20 || ok && b.Height == 30 || ok && b.Width == 40
	})
	var got []string
	for _, c := range boxes {
		r := rect(c)
		got = append(got, fmt.Sprintf("%g,%g %gx%g", r.X0, r.Y0, r.W(), r.H()))
	}
	want := []string{
		"0,0 20x10", "30,0 120x30", "160,0 40x10", // row: the middle one takes the rest
		"0,35 10x10", "190,30 10x20", // space between, centered across
		"5,55 10x10",  // padding
		"20,90 10x10", // centered in 50x50 at y=70
	}
	if !slices.Equal(got, want) {
		t.Errorf("boxes:\n got %q\nwant %q", got, want)
	}
}

// probe is a test widget that counts its elements.
type probe struct{ id int }

type probeElem struct {
	id      int
	updates int
}

var probeMounts int

func (p probe) NewElement() Element                { probeMounts++; return &probeElem{} }
func (p *probeElem) Update(_ *Ctx, n Node)         { p.id = n.(probe).id; p.updates++ }
func (p *probeElem) Layout(*Ctx, Constraints) Size { return Size{10, 10} }
func (p *probeElem) Paint(*Ctx, *paint.List)       {}
func probesOf(h *harness) (ids []int, els []*probeElem) {
	for _, c := range h.find(func(n Node) bool { _, ok := n.(probe); return ok }) {
		e := c.el.(*probeElem)
		ids, els = append(ids, e.id), append(els, e)
	}
	return ids, els
}

func TestReconcileKeys(t *testing.T) {
	order := []int{1, 2, 3, 4}
	keyed := true
	h := newHarness(t, fn(func() Node {
		var kids []Node
		for _, id := range order {
			if keyed {
				kids = append(kids, Key(id, probe{id}))
			} else {
				kids = append(kids, probe{id})
			}
		}
		return Column(kids...)
	}), 100, 100)
	_, before := probesOf(h)
	mounts := probeMounts

	// Reorder and drop one: keyed elements follow their keys.
	order = []int{4, 2, 1}
	h.w.rebuild()
	h.frame()
	ids, after := probesOf(h)
	if !slices.Equal(ids, order) {
		t.Fatalf("ids %v, want %v", ids, order)
	}
	if after[0] != before[3] || after[1] != before[1] || after[2] != before[0] || probeMounts != mounts {
		t.Errorf("keyed elements were not reused (%d new)", probeMounts-mounts)
	}

	// Insert in the middle.
	order = []int{4, 5, 2, 1}
	h.w.rebuild()
	h.frame()
	_, ins := probesOf(h)
	if ins[0] != after[0] || ins[2] != after[1] || ins[3] != after[2] || probeMounts != mounts+1 {
		t.Errorf("insert: elements not reused (%d new)", probeMounts-mounts)
	}

	// Without keys elements stay by position.
	keyed = false
	h.w.rebuild()
	h.frame()
	_, plain := probesOf(h)
	order = []int{1, 4}
	h.w.rebuild()
	h.frame()
	ids, plain2 := probesOf(h)
	if !slices.Equal(ids, order) || plain2[0] != plain[0] || plain2[1] != plain[1] {
		t.Errorf("unkeyed: ids %v, reused %v %v", ids, plain2[0] == plain[0], plain2[1] == plain[1])
	}
}

// counter is the counter of step 1.6.
type counter struct{ n int }

func (c *counter) Build() Node {
	return Column(
		Text{Text: fmt.Sprintf("Нажато %d раз", c.n)},
		button("Ещё", func() { c.n++ }),
	)
}

// button is a minimal button for tests.
func button(label string, onClick func()) Node {
	return Clickable{OnClick: onClick, Content: func(s Interaction) Node {
		bg := paint.Hex(0x6750A4)
		if s.Pressed {
			bg = paint.Hex(0x4F378B)
		}
		return Box{Color: bg, Radius: 20, Padding: Symmetric(24, 10), Child: Text{Text: label, Color: paint.Hex(0xFFFFFF)}}
	}}
}

func TestCounter(t *testing.T) {
	c := &counter{}
	h := newHarness(t, c, 300, 200)
	btn := h.find(func(n Node) bool { _, ok := n.(Clickable); return ok })[0]
	x, y := center(btn)
	h.click(x, y)
	h.click(x, y)
	if c.n != 2 || h.texts()[0] != "Нажато 2 раз" {
		t.Errorf("n = %d, texts %q", c.n, h.texts())
	}
	// A press that leaves the button before release does not click.
	h.pointer(PointerPress, x, y, ButtonLeft)
	h.pointer(PointerMove, x, y+100, ButtonLeft)
	h.pointer(PointerRelease, x, y+100, 0)
	h.frame()
	// Keyboard: Tab to the button, then Space.
	h.key(key.Tab, '\t', 0)
	h.key(key.Space, ' ', 0)
	if c.n != 3 {
		t.Errorf("n = %d after keyboard click, want 3", c.n)
	}
	h.pointer(PointerMove, x, y, 0)
	if h.w.Cursor() != CursorPointer {
		t.Errorf("cursor %v over the button", h.w.Cursor())
	}
}

func TestHoverRebuild(t *testing.T) {
	var states []Interaction
	h := newHarness(t, fn(func() Node {
		return Clickable{Content: func(s Interaction) Node {
			states = append(states, s)
			return Box{Width: 50, Height: 50}
		}}
	}), 100, 100)
	h.pointer(PointerMove, 10, 10, 0)
	h.frame()
	h.pointer(PointerLeave, 0, 0, 0)
	h.frame()
	var hovered []bool
	for _, s := range states {
		hovered = append(hovered, s.Hovered)
	}
	if !slices.Equal(hovered, []bool{false, true, false}) {
		t.Errorf("hover states %v", hovered)
	}
}

// form binds two inputs to fields.
type form struct {
	name, notes string
	submitted   int
}

func (f *form) Build() Node {
	return Column(
		TextInput{Value: &f.name, OnSubmit: func() { f.submitted++ }},
		TextInput{Value: &f.notes, Multiline: true},
		Text{Text: "Привет, " + f.name},
	)
}

func TestTextInput(t *testing.T) {
	f := &form{name: "Ma"}
	h := newHarness(t, f, 300, 200)
	inputs := h.find(func(n Node) bool { _, ok := n.(TextInput); return ok })
	x, y := center(inputs[0])
	h.click(x+100, y) // after the text
	h.typeText("go")
	h.w.Event(PreeditEvent{Text: "に", Caret: 3})
	h.frame()
	if f.name != "Mago" {
		t.Errorf("preedit leaked into the value: %q", f.name)
	}
	if s, ok := h.w.TextInput(); !ok || s.Surrounding != "Mago" || s.Start != 4 {
		t.Errorf("text input state %+v %v", s, ok)
	}
	h.w.Event(PreeditEvent{})
	h.key(key.Backspace, 0, 0)
	if f.name != "Mag" || h.texts()[0] != "Привет, Mag" {
		t.Errorf("name %q, texts %q", f.name, h.texts())
	}
	h.key(key.Z, 'z', key.ModCtrl)
	if f.name != "Mago" {
		t.Errorf("undo: %q", f.name)
	}
	h.key(key.Enter, '\r', 0)
	if f.submitted != 1 {
		t.Errorf("submitted %d", f.submitted)
	}
	// Tab goes to the multiline input; Enter there is a line break.
	h.key(key.Tab, '\t', 0)
	h.typeText("a")
	h.key(key.Enter, '\r', 0)
	h.typeText("b")
	if f.notes != "a\nb" {
		t.Errorf("notes %q", f.notes)
	}
	// Changing the field from code shows in the input.
	f.name = "Reset"
	h.w.rebuild()
	h.frame()
	if got := inputs[0].el.(*inputElem).ed.Text(); got != "Reset" {
		t.Errorf("input shows %q after the field changed", got)
	}
	// Clicking elsewhere takes the focus away.
	h.click(290, 190)
	if _, ok := h.w.TextInput(); ok {
		t.Errorf("focus stayed in the input")
	}
}

// Shortcuts follow the platform: Command on macOS, Ctrl+Y only off macOS.
func TestTextInputMac(t *testing.T) {
	f := &form{}
	h := newHarness(t, f, 300, 200)
	h.w.env.Behavior = BehaviorFor("darwin")
	h.w.env.Behavior.CaretBlink = 0
	in := h.find(func(n Node) bool { _, ok := n.(TextInput); return ok })[0]
	h.click(center(in))
	h.typeText("one two")
	h.key(key.Backspace, 0, key.ModAlt) // a word
	if f.name != "one " {
		t.Errorf("Option+Backspace: %q", f.name)
	}
	h.key(key.Z, 'z', key.ModSuper)
	if f.name != "one two" {
		t.Errorf("Cmd+Z: %q", f.name)
	}
	h.key(key.A, 'a', key.ModCtrl) // not a shortcut on macOS
	h.key(key.A, 'a', key.ModSuper)
	h.key(key.X, 'x', key.ModSuper)
	if f.name != "" {
		t.Errorf("Cmd+A, Cmd+X: %q", f.name)
	}
	h.key(key.V, 'v', key.ModSuper)
	h.key(key.V, 'v', key.ModSuper)
	if f.name != "one twoone two" {
		t.Errorf("Cmd+V twice: %q", f.name)
	}
}

// list shows n rows in a scroll; row i says label(i).
type list struct {
	n     int
	label func(int) string
}

func (l *list) Build() Node {
	rows := make([]Node, l.n)
	for i := range rows {
		rows[i] = Key(i, Box{Height: 20, Child: Text{Text: l.label(i)}})
	}
	return Scroll{Child: Column(rows...)}
}

func TestDamage(t *testing.T) {
	changed := -1
	l := &list{n: 10, label: func(i int) string {
		if i == changed {
			return "изменено"
		}
		return fmt.Sprintf("строка %d", i)
	}}
	h := newHarness(t, l, 200, 200)
	if d := h.frame(); len(d) != 0 {
		t.Errorf("damage without changes: %v", d)
	}
	changed = 3
	h.w.rebuild()
	d := h.frame()
	if len(d) != 1 || d[0].Min.Y < 60 || d[0].Max.Y > 80 {
		t.Errorf("damage %v, want one rectangle inside row 3 (y 60–80)", d)
	}
	// Removing the last row damages where it was.
	l.n = 9
	h.w.rebuild()
	d = h.frame()
	if len(d) != 1 || d[0].Min.Y < 180 || d[0].Max.Y > 200 {
		t.Errorf("damage %v, want row 9 (y 180–200)", d)
	}
}

func TestScroll(t *testing.T) {
	l := &list{n: 100, label: func(i int) string { return fmt.Sprintf("строка %d", i) }}
	h := newHarness(t, l, 200, 200)
	painted := len(h.w.painted)
	if painted > 50 {
		t.Errorf("%d elements painted; rows outside the view should be skipped", painted)
	}
	h.w.Event(ScrollEvent{Pos: paint.Pt(100, 100), Delta: paint.Pt(0, 1000)})
	d := h.frame()
	if len(d) == 0 {
		t.Error("no damage after scrolling")
	}
	// The row now at the top is row 50.
	var top string
	for _, c := range h.w.painted {
		if tx, ok := c.node.(Text); ok && rect(c).Y0 >= 0 {
			top = tx.Text
			break
		}
	}
	if top != "строка 50" {
		t.Errorf("top row %q after scrolling 1000 px", top)
	}
	// Scrolling past the end stops at the end.
	h.w.Event(ScrollEvent{Pos: paint.Pt(100, 100), Delta: paint.Pt(0, 1e6)})
	h.frame()
	s := h.find(func(n Node) bool { _, ok := n.(Scroll); return ok })[0].el.(*scrollElem)
	if s.offset != 100*20-200 {
		t.Errorf("offset %g at the end", s.offset)
	}
}

func TestUpdateAndState(t *testing.T) {
	var shared State[string]
	h := newHarness(t, fn(func() Node { return Text{Text: "v=" + shared.Get()} }), 100, 50)
	done := make(chan struct{})
	go func() {
		shared.Set("из горутины")
		close(done)
	}()
	<-done
	if !h.w.NeedsFrame() {
		t.Fatal("Set did not ask for a frame")
	}
	select {
	case <-Updates():
	default:
		t.Error("Updates was not signaled")
	}
	h.frame()
	if got := h.texts(); got[0] != "v=из горутины" {
		t.Errorf("texts %q", got)
	}
	ran := false
	Update(func() { ran = true })
	h.frame()
	if !ran {
		t.Error("Update did not run")
	}
}

func TestTextWrapsInColumn(t *testing.T) {
	long := strings.Repeat("слово ", 30)
	h := newHarness(t, fn(func() Node { return Column(Text{Text: long}) }), 200, 400)
	c := h.find(func(n Node) bool { _, ok := n.(Text); return ok })[0]
	if c.size.W > 200 || c.size.H < 60 {
		t.Errorf("text %vx%v, want wrapped to 200 px", c.size.W, c.size.H)
	}
}

// BenchmarkUpdate10k is the step 5 budget: toggle one row of 10 000 and
// draw the frame (build, reconcile, layout, paint, damage).
func BenchmarkUpdate10k(b *testing.B) {
	sel := 0
	l := &list{n: 10000, label: func(i int) string {
		if i == sel {
			return "выбрано"
		}
		return "строка"
	}}
	h := newHarness(b, l, 400, 800)
	b.ResetTimer()
	for i := range b.N {
		sel = i % 30
		h.w.rebuild()
		h.frame()
	}
}
