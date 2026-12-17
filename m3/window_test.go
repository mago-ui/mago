package m3_test

import (
	"testing"

	"github.com/mago-ui/mago/m3"
	"github.com/mago-ui/mago/paint"
	"github.com/mago-ui/mago/theme"
	"github.com/mago-ui/mago/ui"
	"github.com/mago-ui/mago/ui/key"
)

// fakeFrame records what a title bar asks of the window.
type fakeFrame struct {
	moves, minimized, closed int
	resizes                  []ui.Edges
	maximized                []bool
	menus                    []paint.Point
}

func (f *fakeFrame) StartMove()              { f.moves++ }
func (f *fakeFrame) StartResize(e ui.Edges)  { f.resizes = append(f.resizes, e) }
func (f *fakeFrame) SetMaximized(on bool)    { f.maximized = append(f.maximized, on) }
func (f *fakeFrame) Minimize()               { f.minimized++ }
func (f *fakeFrame) Close()                  { f.closed++ }
func (f *fakeFrame) ShowMenu(at paint.Point) { f.menus = append(f.menus, at) }
func (w *win) press(x, y float32) {
	w.Event(ui.PointerEvent{Kind: ui.PointerMove, Pos: paint.Pt(x, y), Time: w.now})
	w.Event(ui.PointerEvent{Kind: ui.PointerPress, Pos: paint.Pt(x, y), Button: ui.ButtonLeft, Buttons: ui.ButtonLeft, Time: w.now})
}

func TestWindowClass(t *testing.T) {
	for _, c := range []struct {
		w    float32
		want m3.WindowClass
	}{{320, m3.Compact}, {599, m3.Compact}, {600, m3.Medium}, {839, m3.Medium}, {840, m3.Expanded},
		{1199, m3.Expanded}, {1200, m3.Large}, {1600, m3.ExtraLarge}} {
		if got := m3.ClassOf(c.w); got != c.want {
			t.Errorf("ClassOf(%g) = %v, want %v", c.w, got, c.want)
		}
	}
	var seen []m3.WindowClass
	w := newWin(t, fn(func() ui.Node {
		return ui.Builder(func(cx *ui.Ctx) ui.Node {
			seen = append(seen, m3.WindowClassOf(cx))
			return ui.Box{}
		})
	}), 500, 400, false)
	w.Resize(ui.Size{W: 1000, H: 400}, 1)
	w.frame()
	if seen[len(seen)-1] != m3.Expanded {
		t.Errorf("classes %v: a resize did not build again", seen)
	}
}

func TestTitleBar(t *testing.T) {
	f := &fakeFrame{}
	w := newWin(t, fn(func() ui.Node {
		return ui.Column(m3.TitleBar{Title: "Mago", WindowButtons: true,
			End: []ui.Node{m3.Button{Label: "Меню", OnClick: func() {}}}})
	}), 600, 200, false)
	if w.find(ui.RoleButton, "Закрыть") != nil {
		t.Fatal("window buttons while the system draws the frame")
	}
	w.Env().Frame = f
	w.Invalidate()
	w.frame()
	bar := w.find(ui.RoleGroup, "Mago")
	if bar == nil || bar.Bounds.H() != 64 {
		t.Fatalf("bar: %v\n%s", bar, w.Semantics())
	}
	// A drag on empty space moves the window, once, and leaves the
	// pointer free: the system takes the rest of the drag.
	w.press(100, 24)
	w.Event(ui.PointerEvent{Kind: ui.PointerMove, Pos: paint.Pt(102, 25), Buttons: ui.ButtonLeft, Time: w.now})
	if f.moves != 0 {
		t.Error("moved before the drag passed the threshold")
	}
	w.Event(ui.PointerEvent{Kind: ui.PointerMove, Pos: paint.Pt(130, 30), Buttons: ui.ButtonLeft, Time: w.now})
	w.Event(ui.PointerEvent{Kind: ui.PointerMove, Pos: paint.Pt(160, 30), Buttons: ui.ButtonLeft, Time: w.now})
	w.frame()
	if f.moves != 1 {
		t.Errorf("%d moves", f.moves)
	}
	// A right click on empty space opens the window menu there.
	w.Event(ui.PointerEvent{Kind: ui.PointerPress, Pos: paint.Pt(120, 20), Button: ui.ButtonRight, Buttons: ui.ButtonRight, Time: w.now})
	w.Event(ui.PointerEvent{Kind: ui.PointerRelease, Pos: paint.Pt(120, 20), Button: ui.ButtonRight, Time: w.now})
	if len(f.menus) != 1 || f.menus[0] != paint.Pt(120, 20) || f.moves != 1 {
		t.Errorf("menus %v, moves %d", f.menus, f.moves)
	}
	// The maximize button is known to the system, where it is drawn.
	areas := w.WindowControls()
	if max := w.find(ui.RoleButton, "Развернуть"); len(areas) != 1 || areas[0].Control != ui.ControlMaximize ||
		areas[0].Rect != max.Bounds {
		t.Errorf("controls %v, button %v", areas, max.Bounds)
	}
	// A press on a button in the bar is the button's.
	w.press(center(w.find(ui.RoleButton, "Меню")))
	w.Event(ui.PointerEvent{Kind: ui.PointerMove, Pos: paint.Pt(10, 10), Buttons: ui.ButtonLeft, Time: w.now})
	w.Event(ui.PointerEvent{Kind: ui.PointerRelease, Pos: paint.Pt(10, 10), Button: ui.ButtonLeft, Time: w.now})
	if f.moves != 1 {
		t.Error("a drag from a button moved the window")
	}
	// A double click maximizes.
	w.now += 2e9
	w.click(100, 24)
	w.press(100, 24)
	w.Event(ui.PointerEvent{Kind: ui.PointerRelease, Pos: paint.Pt(100, 24), Button: ui.ButtonLeft, Time: w.now})
	w.frame()
	if len(f.maximized) != 1 || !f.maximized[0] {
		t.Errorf("maximize calls %v", f.maximized)
	}
	w.Env().Maximized = true
	w.Invalidate()
	w.frame()
	w.Act(w.find(ui.RoleButton, "Восстановить").ID, ui.ActionActivate)
	w.Act(w.find(ui.RoleButton, "Свернуть").ID, ui.ActionActivate)
	w.click(center(w.find(ui.RoleButton, "Закрыть")))
	if len(f.maximized) != 2 || f.maximized[1] || f.minimized != 1 || f.closed != 1 {
		t.Errorf("buttons: %+v", f)
	}
	if areas := w.WindowControls(); len(areas) != 1 {
		t.Errorf("controls when maximized: %v", areas)
	}
	// Without its own frame the window has no controls.
	w.Env().Frame = nil
	w.Invalidate()
	w.frame()
	if areas := w.WindowControls(); len(areas) != 0 {
		t.Errorf("controls with the system's frame: %v", areas)
	}
}

// Where the system draws the window buttons over the bar (macOS), the
// bar leaves them room and draws none of its own.
func TestTitleBarSystemButtons(t *testing.T) {
	w := newWin(t, fn(func() ui.Node {
		return ui.Column(
			m3.TitleBar{Title: "Верх", WindowButtons: true, Start: []ui.Node{m3.Button{Label: "Назад", OnClick: func() {}}}},
			m3.TitleBar{Title: "Низ", Start: []ui.Node{m3.Button{Label: "Ниже", OnClick: func() {}}}},
		)
	}), 600, 300, false)
	w.Env().Frame = &fakeFrame{}
	w.Env().SystemButtons = paint.XYWH(0, 0, 76, 28)
	w.Invalidate()
	w.frame()
	w.frame()
	if w.find(ui.RoleButton, "Закрыть") != nil {
		t.Error("own window buttons beside the system's")
	}
	if b := w.find(ui.RoleButton, "Назад").Bounds; b.X0 < 76 {
		t.Errorf("the first item at %v, under the system's buttons", b)
	}
	if b := w.find(ui.RoleButton, "Ниже").Bounds; b.X0 >= 76 {
		t.Errorf("a bar below the buttons moved its items to %v", b)
	}
	// They go away in fullscreen: the bar takes the room back.
	w.Env().SystemButtons = paint.Rect{}
	w.Invalidate()
	w.frame()
	w.frame()
	if b := w.find(ui.RoleButton, "Назад").Bounds; b.X0 >= 76 {
		t.Errorf("the first item stays at %v", b)
	}
	if w.find(ui.RoleButton, "Закрыть") == nil {
		t.Error("no window buttons without the system's")
	}
}

func TestResizeEdges(t *testing.T) {
	f := &fakeFrame{}
	clicks := 0
	w := newWin(t, fn(func() ui.Node {
		return m3.ResizeEdges{Child: ui.Box{Width: ui.Inf, Height: ui.Inf, Child: ui.Clickable{OnClick: func() { clicks++ },
			Content: func(ui.Interaction) ui.Node { return ui.Box{Width: ui.Inf, Height: ui.Inf} }}}}
	}), 400, 300, false)
	w.press(1, 150)
	if len(f.resizes) != 0 {
		t.Fatal("resized without a frame")
	}
	w.Event(ui.PointerEvent{Kind: ui.PointerRelease, Pos: paint.Pt(1, 150), Button: ui.ButtonLeft, Time: w.now})
	w.Env().Frame = f
	w.Invalidate()
	w.frame()
	for _, c := range []struct {
		x, y   float32
		edges  ui.Edges
		cursor ui.Cursor
	}{
		{1, 150, ui.EdgeLeft, ui.CursorResizeEW}, {398, 150, ui.EdgeRight, ui.CursorResizeEW},
		{200, 1, ui.EdgeTop, ui.CursorResizeNS}, {2, 2, ui.EdgeTop | ui.EdgeLeft, ui.CursorResizeNWSE},
		{398, 298, ui.EdgeBottom | ui.EdgeRight, ui.CursorResizeNWSE}, {398, 2, ui.EdgeTop | ui.EdgeRight, ui.CursorResizeNESW},
	} {
		f.resizes = nil
		w.press(c.x, c.y)
		if cur := w.Cursor(); cur != c.cursor {
			t.Errorf("at %g,%g cursor %v, want %v", c.x, c.y, cur, c.cursor)
		}
		if len(f.resizes) != 1 || f.resizes[0] != c.edges {
			t.Errorf("at %g,%g resized %v, want %v", c.x, c.y, f.resizes, c.edges)
		}
		w.Event(ui.PointerEvent{Kind: ui.PointerRelease, Pos: paint.Pt(c.x, c.y), Button: ui.ButtonLeft, Time: w.now})
	}
	// The content keeps its clicks away from the edges.
	clicks = 0
	w.click(200, 150)
	if clicks != 1 {
		t.Errorf("%d clicks in the middle", clicks)
	}
	w.Env().Maximized = true
	w.Invalidate()
	w.frame()
	f.resizes = nil
	w.press(1, 150)
	if len(f.resizes) != 0 {
		t.Error("resized a maximized window")
	}
	w.Event(ui.PointerEvent{Kind: ui.PointerRelease, Pos: paint.Pt(1, 150), Button: ui.ButtonLeft, Time: w.now})
	// Where the system resizes from the edges, or fullscreen, the
	// handles are gone.
	for _, env := range []func(*ui.Env){
		func(e *ui.Env) { e.SystemEdges = true },
		func(e *ui.Env) { e.Fullscreen = true },
	} {
		e := w.Env()
		e.Maximized, e.SystemEdges, e.Fullscreen = false, false, false
		env(e)
		w.Invalidate()
		w.frame()
		f.resizes = nil
		w.press(1, 150)
		if len(f.resizes) != 0 {
			t.Errorf("resized with %+v", *e)
		}
		w.Event(ui.PointerEvent{Kind: ui.PointerRelease, Pos: paint.Pt(1, 150), Button: ui.ButtonLeft, Time: w.now})
	}
}

// panesApp is a window of three panes.
type panesApp struct {
	lib, props bool
	libW       float32
	resized    int
	closed     []any
	rtl        bool
	spacer     bool // M3's 24 dp spacer, not the flush 1 dp line
}

func (a *panesApp) Build() ui.Node {
	return ui.Provide(ui.Locale{RTL: a.rtl}, m3.Panes{Flush: !a.spacer,
		OnResize: func(_ any, w float32) { a.libW = w; a.resized++ },
		OnClose: func(k any) {
			a.closed = append(a.closed, k)
			if k == "lib" {
				a.lib = false
			} else {
				a.props = false
			}
		},
		Panes: []m3.Pane{
			{Key: "lib", Label: "Библиотека", Width: a.libW, MinWidth: 150, MaxWidth: 400, Open: a.lib,
				Child: ui.TextInput{}},
			{Key: "main", Label: "Содержимое", MinWidth: 320, Child: m3.Text{Text: "Содержимое"}},
			{Key: "props", Label: "Свойства", Width: 250, Open: a.props, Child: m3.Text{Text: "Свойства"}},
		},
	})
}

func paneBounds(w *win, label string) paint.Rect { return w.find(ui.RoleGroup, label).Bounds }

func TestPanes(t *testing.T) {
	a := &panesApp{lib: true, props: true, libW: 200}
	w := newWin(t, a, 1000, 500, false)
	w.frame()
	lib, main, props := paneBounds(w, "Библиотека"), paneBounds(w, "Содержимое"), paneBounds(w, "Свойства")
	if lib != paint.XYWH(0, 0, 200, 500) || main != paint.XYWH(201, 0, 548, 500) || props != paint.XYWH(750, 0, 250, 500) {
		t.Fatalf("docked: %v %v %v", lib, main, props)
	}
	// Drag the divider after the library by 50.
	d := w.find(ui.RoleSlider, "Библиотека")
	if d == nil || d.Bounds.X0 != 196 {
		t.Fatalf("divider %v", d)
	}
	x, y := center(d)
	w.press(x, y)
	w.Event(ui.PointerEvent{Kind: ui.PointerMove, Pos: paint.Pt(x+30, y), Buttons: ui.ButtonLeft, Time: w.now})
	w.Event(ui.PointerEvent{Kind: ui.PointerMove, Pos: paint.Pt(x+50, y), Buttons: ui.ButtonLeft, Time: w.now})
	w.frame()
	if b := paneBounds(w, "Библиотека"); b.W() != 250 {
		t.Errorf("dragged library %v", b)
	}
	w.Event(ui.PointerEvent{Kind: ui.PointerRelease, Pos: paint.Pt(x+50, y), Button: ui.ButtonLeft, Time: w.now})
	w.frame()
	if a.libW != 250 || a.resized != 1 {
		t.Errorf("OnResize %g (%d)", a.libW, a.resized)
	}
	// Keys move it by 16, within the bounds.
	w.Act(w.find(ui.RoleSlider, "Библиотека").ID, ui.ActionFocus)
	w.key(key.Left)
	if a.libW != 234 {
		t.Errorf("Left gave %g", a.libW)
	}
	// The properties divider widens its pane to the left.
	pd := w.find(ui.RoleSlider, "Свойства")
	x, y = center(pd)
	w.press(x, y)
	w.Event(ui.PointerEvent{Kind: ui.PointerMove, Pos: paint.Pt(x-20, y), Buttons: ui.ButtonLeft, Time: w.now})
	w.frame()
	if b := paneBounds(w, "Свойства"); b.W() != 270 {
		t.Errorf("dragged properties %v", b)
	}
	w.Event(ui.PointerEvent{Kind: ui.PointerRelease, Pos: paint.Pt(x-20, y), Button: ui.ButtonLeft, Time: w.now})

	// Narrower, the properties float over the content; the library's
	// state stays.
	w.Act(w.find(ui.RoleTextField, "").ID, ui.ActionFocus)
	w.Event(ui.TextEvent{Text: "web"})
	w.Resize(ui.Size{W: 800, H: 500}, 1)
	w.frame()
	w.frame()
	main, props = paneBounds(w, "Содержимое"), paneBounds(w, "Свойства")
	if main.X1 != 800 || props != paint.XYWH(530, 0, 270, 500) {
		t.Errorf("floating: content %v, properties %v", main, props)
	}
	if v := w.find(ui.RoleTextField, "").Value; v != "web" {
		t.Errorf("library text %q after the layout changed", v)
	}
	w.click(100, 250) // on the scrim
	if len(a.closed) != 1 || a.closed[0] != "props" || a.props {
		t.Errorf("scrim closed %v", a.closed)
	}
	// Compact: the library floats too; Escape closes it.
	w.Resize(ui.Size{W: 500, H: 500}, 1)
	w.frame()
	w.frame()
	if b := paneBounds(w, "Содержимое"); b.W() != 500 {
		t.Errorf("compact content %v", b)
	}
	w.Act(w.find(ui.RoleTextField, "").ID, ui.ActionFocus) // the scrim's press took the focus
	w.key(key.Escape)
	if len(a.closed) != 2 || a.lib {
		t.Errorf("Escape closed %v", a.closed)
	}
}

func TestPanesRTL(t *testing.T) {
	a := &panesApp{lib: true, libW: 200, rtl: true}
	w := newWin(t, a, 1000, 500, false)
	w.frame()
	if b := paneBounds(w, "Библиотека"); b != paint.XYWH(800, 0, 200, 500) {
		t.Fatalf("RTL library %v", b)
	}
	d := w.find(ui.RoleSlider, "Библиотека")
	x, y := center(d)
	w.press(x, y)
	w.Event(ui.PointerEvent{Kind: ui.PointerMove, Pos: paint.Pt(x-40, y), Buttons: ui.ButtonLeft, Time: w.now})
	w.frame()
	if b := paneBounds(w, "Библиотека"); b.W() != 240 {
		t.Errorf("dragging left in RTL gave %v", b)
	}
}

func TestPanesFloating(t *testing.T) {
	a := &panesApp{lib: true, props: true, libW: 200}
	root := fn(func() ui.Node {
		th := theme.Default(false)
		return theme.Provide(th, ui.Box{Width: ui.Inf, Height: ui.Inf, Color: th.Colors.Surface, Child: a.Build()})
	})
	w := newWin(t, root, 520, 240, false)
	w.frame()
	snapshot(t, "panes-floating", render(w.settle(), 520, 240))
}

func TestPanesSpacer(t *testing.T) {
	a := &panesApp{lib: true, props: true, libW: 200, spacer: true}
	w := newWin(t, a, 1000, 500, false)
	w.frame()
	lib, main, props := paneBounds(w, "Библиотека"), paneBounds(w, "Содержимое"), paneBounds(w, "Свойства")
	if lib != paint.XYWH(0, 0, 200, 500) || main != paint.XYWH(224, 0, 502, 500) || props != paint.XYWH(750, 0, 250, 500) {
		t.Fatalf("panes 24 dp apart: %v %v %v", lib, main, props)
	}
	// The handle fills the spacer and drags.
	d := w.find(ui.RoleSlider, "Библиотека")
	if d == nil || d.Bounds.X0 != 200 || d.Bounds.W() != 24 {
		t.Fatalf("handle %v", d)
	}
	x, y := center(d)
	w.press(x, y)
	w.Event(ui.PointerEvent{Kind: ui.PointerMove, Pos: paint.Pt(x+40, y), Buttons: ui.ButtonLeft, Time: w.now})
	w.frame()
	if b := paneBounds(w, "Библиотека"); b.W() != 240 {
		t.Errorf("dragged library %v", b)
	}
	w.Event(ui.PointerEvent{Kind: ui.PointerRelease, Pos: paint.Pt(x+40, y), Button: ui.ButtonLeft, Time: w.now})
}
