package m3_test

import (
	"image/color"
	"testing"
	"time"

	"github.com/mago-ui/mago/m3"
	"github.com/mago-ui/mago/m3/icons"
	"github.com/mago-ui/mago/paint"
	"github.com/mago-ui/mago/theme"
	"github.com/mago-ui/mago/ui"
	"github.com/mago-ui/mago/ui/key"
)

// themed puts root on the baseline light theme's surface.
func themed(root func() ui.Node) fn {
	return fn(func() ui.Node {
		th := theme.Default(false)
		return theme.Provide(th, ui.Box{Width: ui.Inf, Height: ui.Inf, Color: th.Colors.Surface, Padding: ui.All(16), Child: root()})
	})
}

type dialogApp struct {
	open, dismissable bool
	menu              bool
	opened, behind    int
	deleted           int
}

func (a *dialogApp) root() ui.Node {
	var dismiss func()
	if a.dismissable {
		dismiss = func() { a.open = false }
	}
	return ui.Column(
		m3.Button{Label: "Открыть", OnClick: func() { a.open = true; a.opened++ }},
		m3.Button{Label: "Позади", OnClick: func() { a.behind++ }},
		m3.Dialog{Open: a.open, Icon: icons.Delete, Headline: "Удалить подключение?",
			Text:      "web-01 будет удалено.",
			OnDismiss: dismiss,
			Content: m3.Menu{Open: a.menu, OnDismiss: func() { a.menu = false },
				Items:  []m3.MenuItem{{Label: "Пункт"}},
				Anchor: m3.Button{Kind: m3.Outlined, Label: "Меню", OnClick: func() { a.menu = true }}},
			Actions: []ui.Node{
				m3.Button{Kind: m3.TextButton, Label: "Отмена", OnClick: func() { a.open = false }},
				m3.Button{Kind: m3.TextButton, Label: "Удалить", OnClick: func() { a.open = false; a.deleted++ }},
			}},
	)
}

func TestDialog(t *testing.T) {
	a := &dialogApp{dismissable: true}
	w := newWin(t, themed(a.root), 600, 500, false)
	opener := w.find(ui.RoleButton, "Открыть")
	w.Act(opener.ID, ui.ActionFocus)
	w.key(key.Enter)
	w.frame()
	d := w.find(ui.RoleDialog, "Удалить подключение?")
	if d == nil || d.Description != "web-01 будет удалено." {
		t.Fatalf("dialog:\n%s", w.Semantics())
	}
	if x, _ := center(d); x != 300 {
		t.Errorf("dialog at %v, not centered", d.Bounds)
	}
	if f := w.focused(); f == nil || f.Label != "Меню" {
		t.Errorf("focus in the dialog on %v", f)
	}
	// Tab stays inside.
	for _, want := range []string{"Отмена", "Удалить", "Меню", "Отмена"} {
		w.tab()
		if f := w.focused(); f == nil || f.Label != want {
			t.Fatalf("Tab went to %v, want %q", f, want)
		}
	}
	// A press behind the dialog dismisses it and clicks nothing.
	behind := w.find(ui.RoleButton, "Позади")
	w.click(center(behind))
	if a.open || a.behind != 0 {
		t.Errorf("press behind: open %v, behind %d", a.open, a.behind)
	}
	w.frame()
	if f := w.focused(); f == nil || f.Label != "Открыть" {
		t.Errorf("focus after closing on %v, want the opener", f)
	}
	// Escape dismisses.
	w.key(key.Enter)
	w.frame()
	w.key(key.Escape)
	if a.open {
		t.Error("Escape did not dismiss")
	}
	// The actions work.
	w.key(key.Enter)
	w.frame()
	w.click(center(w.find(ui.RoleButton, "Удалить")))
	if a.open || a.deleted != 1 {
		t.Errorf("Удалить: open %v, deleted %d", a.open, a.deleted)
	}
}

func TestDialogNotDismissable(t *testing.T) {
	a := &dialogApp{open: true}
	w := newWin(t, themed(a.root), 600, 500, false)
	w.frame()
	w.click(10, 480)
	w.key(key.Escape)
	if !a.open {
		t.Error("a dialog without OnDismiss closed")
	}
	// A menu in the dialog closes on its own: the dialog stays.
	a.dismissable = true
	w.Invalidate()
	w.frame()
	w.click(center(w.find(ui.RoleButton, "Меню")))
	w.frame()
	if w.find(ui.RoleMenuItem, "Пункт") == nil {
		t.Fatal("the menu did not open")
	}
	w.click(10, 480)
	if a.menu || !a.open {
		t.Errorf("press outside both: menu %v, dialog %v; want only the menu closed", a.menu, a.open)
	}
}

func TestDialogSnapshot(t *testing.T) {
	a := &dialogApp{open: true, dismissable: true}
	w := newWin(t, themed(a.root), 480, 400, false)
	w.animate()
	snapshot(t, "dialog", render(w.frame(), 480, 400))
}

func TestBottomSheet(t *testing.T) {
	open, picked := true, 0
	w := newWin(t, themed(func() ui.Node {
		return m3.BottomSheet{Open: open, Label: "Поделиться", OnDismiss: func() { open = false },
			Content: m3.List{Items: []ui.Node{
				m3.ListItem{Headline: "Копировать ссылку", Leading: icons.Link, OnClick: func() { picked++ }},
				m3.ListItem{Headline: "Отправить по почте", Leading: icons.Mail, OnClick: func() { picked++ }},
			}}}
	}), 800, 500, false)
	w.animate()
	s := w.find(ui.RoleDialog, "Поделиться")
	if s == nil || s.Bounds != paint.XYWH(80, 500-48-112, 640, 48+112) {
		t.Fatalf("sheet %v\n%s", s, w.Semantics())
	}
	snapshot(t, "bottom-sheet", render(w.frame(), 800, 500))
	w.click(center(w.find(ui.RoleButton, "Копировать ссылку")))
	if picked != 1 {
		t.Errorf("%d picks", picked)
	}
	// A short drag springs back; a long one dismisses.
	top := s.Bounds.Y0 + 20
	w.drag(paint.Pt(400, top), paint.Pt(400, top+30))
	w.release(paint.Pt(400, top+30))
	w.animate()
	if !open {
		t.Fatal("a short drag dismissed")
	}
	w.drag(paint.Pt(400, top), paint.Pt(400, top+100))
	w.release(paint.Pt(400, top+100))
	if open {
		t.Error("a long drag did not dismiss")
	}
}

func TestSnackbar(t *testing.T) {
	open, closed, undone, other := true, 0, 0, 0
	w := newWin(t, themed(func() ui.Node {
		return ui.Column(
			m3.Button{Label: "Другое", OnClick: func() { other++ }},
			m3.Snackbar{Open: open, Text: "Подключение удалено", Action: "Отменить", ShowClose: true,
				OnAction: func() { undone++ }, OnClose: func() { open = false; closed++ }},
		)
	}), 600, 300, false)
	w.animate()
	g := w.find(ui.RoleGroup, "Подключение удалено")
	if g == nil || g.Bounds.Y1 != 284 {
		t.Fatalf("snackbar %v\n%s", g, w.Semantics())
	}
	if x, _ := center(g); x != 300 {
		t.Errorf("snackbar at %v, not centered", g.Bounds)
	}
	snapshot(t, "snackbar", render(w.frame(), 600, 300))
	// It takes neither the focus nor the input.
	if w.focused() != nil {
		t.Error("the snackbar took the focus")
	}
	w.click(center(w.find(ui.RoleButton, "Другое")))
	if other != 1 || !open {
		t.Errorf("other %d, open %v", other, open)
	}
	w.click(center(w.find(ui.RoleButton, "Отменить")))
	if undone != 1 || open || closed != 1 {
		t.Errorf("action: undone %d, open %v, closed %d", undone, open, closed)
	}
	// It closes itself: 10 s with an action.
	open = true
	w.Invalidate()
	w.frame()
	w.now += 9 * time.Second
	w.frame()
	if !open {
		t.Fatal("closed before its time")
	}
	w.now += 2 * time.Second
	w.frame()
	w.frame()
	if open || closed != 2 {
		t.Errorf("after 11 s: open %v, closed %d", open, closed)
	}
}

func TestMenu(t *testing.T) {
	open, ran := false, ""
	w := newWin(t, themed(func() ui.Node {
		return ui.Column(m3.Menu{Open: open, OnDismiss: func() { open = false }, Items: []m3.MenuItem{
			{Label: "Подключиться", Icon: icons.PlayArrow, Shortcut: "Enter", OnClick: func() { ran = "подключиться" }},
			{Label: "Экспорт", Disabled: true},
			{Label: "Удалить", Icon: icons.Delete, Divider: true, OnClick: func() { ran = "удалить" }},
		}, Anchor: m3.IconButton{Icon: icons.MoreVert, Label: "Ещё", OnClick: func() { open = !open }}})
	}), 400, 300, false)
	w.Act(w.find(ui.RoleButton, "Ещё").ID, ui.ActionFocus)
	w.key(key.Enter)
	w.frame()
	m := w.find(ui.RoleMenu, "")
	if m == nil || len(m.Children) != 3 {
		t.Fatalf("menu:\n%s", w.Semantics())
	}
	if f := w.focused(); f == nil || f.Label != "Подключиться Enter" {
		t.Errorf("focus on %v", f)
	}
	snapshot(t, "menu", render(w.settle(), 400, 300))
	w.key(key.Down) // skips the disabled item and the divider
	if f := w.focused(); f == nil || f.Label != "Удалить" {
		t.Errorf("Down went to %v", f)
	}
	w.key(key.Enter)
	if ran != "удалить" || open {
		t.Errorf("ran %q, open %v", ran, open)
	}
	w.frame()
	if f := w.focused(); f == nil || f.Label != "Ещё" {
		t.Errorf("focus after the menu on %v", f)
	}
}

func TestContextMenu(t *testing.T) {
	ran := ""
	w := newWin(t, themed(func() ui.Node {
		return m3.ContextMenu{Items: []m3.MenuItem{{Label: "Копировать", OnClick: func() { ran = "копировать" }}},
			Child: ui.Box{Width: 300, Height: 200, Child: m3.Button{Label: "Внутри", OnClick: func() {}}}}
	}), 500, 400, false)
	w.Event(ui.PointerEvent{Kind: ui.PointerMove, Pos: paint.Pt(200, 150), Time: w.now})
	w.Event(ui.PointerEvent{Kind: ui.PointerPress, Pos: paint.Pt(200, 150), Button: ui.ButtonRight, Buttons: ui.ButtonRight, Time: w.now})
	w.Event(ui.PointerEvent{Kind: ui.PointerRelease, Pos: paint.Pt(200, 150), Button: ui.ButtonRight, Time: w.now})
	w.frame()
	w.frame()
	m := w.find(ui.RoleMenu, "")
	if m == nil || m.Bounds.X0 != 200 || m.Bounds.Y0 != 150 {
		t.Fatalf("context menu %v\n%s", m, w.Semantics())
	}
	w.click(center(w.find(ui.RoleMenuItem, "Копировать")))
	if ran != "копировать" || w.find(ui.RoleMenu, "") != nil {
		t.Errorf("ran %q", ran)
	}
	// Shift+F10 with the focus inside opens it at the center.
	w.Act(w.find(ui.RoleButton, "Внутри").ID, ui.ActionFocus)
	w.Event(ui.KeyEvent{Key: key.F10, Mods: key.ModShift, Pressed: true, Time: w.now})
	w.frame()
	w.frame()
	if m := w.find(ui.RoleMenu, ""); m == nil || m.Bounds.X0 != 166 {
		t.Errorf("Shift+F10 menu %v", m)
	}
}

func TestTooltip(t *testing.T) {
	w := newWin(t, themed(func() ui.Node {
		return ui.Column(m3.Tooltip{Text: "Синхронизировать", Child: m3.IconButton{Icon: icons.Sync, Label: "Синхронизировать", OnClick: func() {}}})
	}), 300, 200, false)
	b := w.find(ui.RoleButton, "Синхронизировать").Bounds
	inverse := theme.Default(false).Colors.InverseSurface
	tipShown := func() bool {
		img := render(w.frame(), 300, 200)
		c := img.At(int((b.X0+b.X1)/2), int(b.Y1+8)).(color.RGBA)
		return c.R == inverse.R() && c.G == inverse.G() && c.B == inverse.B()
	}
	w.Event(ui.PointerEvent{Kind: ui.PointerMove, Pos: paint.Pt((b.X0+b.X1)/2, (b.Y0+b.Y1)/2), Time: w.now})
	w.frame()
	w.now += 300 * time.Millisecond
	if tipShown() {
		t.Error("shown before the delay")
	}
	w.now += 300 * time.Millisecond
	w.frame()
	w.animate()
	if !tipShown() {
		t.Fatal("not shown after the delay")
	}
	snapshot(t, "tooltip", render(w.frame(), 300, 200))
	w.Event(ui.PointerEvent{Kind: ui.PointerMove, Pos: paint.Pt(280, 180), Time: w.now})
	w.frame()
	if tipShown() {
		t.Error("shown after the pointer left")
	}
	// Keyboard focus shows it at once.
	w.tab()
	w.animate()
	if !tipShown() {
		t.Error("not shown with keyboard focus")
	}
}
