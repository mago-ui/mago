package m3_test

import (
	"slices"
	"strings"
	"testing"

	"github.com/mago-ui/mago/m3"
	"github.com/mago-ui/mago/m3/icons"
	"github.com/mago-ui/mago/paint"
	"github.com/mago-ui/mago/ui"
	"github.com/mago-ui/mago/ui/key"
)

var navItems = []m3.NavItem{
	{Label: "Библиотека", Icon: icons.Folder},
	{Label: "Сеансы", Icon: icons.Terminal, Badge: m3.Badge{Count: 2, Label: "2 открыто"}},
	{Label: "Архив", Icon: icons.Lock, Disabled: true},
	{Label: "Параметры", Icon: icons.Settings},
}

func TestNavigationBar(t *testing.T) {
	sel := 0
	w := newWin(t, fn(func() ui.Node {
		return ui.Column(ui.Box{Width: 400, Child: m3.NavigationBar{Label: "Разделы", Items: navItems, Selected: sel,
			OnSelect: func(i int) { sel = i }}})
	}), 400, 200, false)
	list := w.find(ui.RoleTabList, "Разделы")
	if list == nil || len(list.Children) != 4 || list.Bounds.H() != 80 {
		t.Fatalf("bar:\n%s", w.Semantics())
	}
	if n := list.Children[1]; n.Description != "2 открыто" || n.Selected {
		t.Errorf("Сеансы %v", n)
	}
	w.click(center(w.find(ui.RoleTab, "Сеансы")))
	if sel != 1 || !w.find(ui.RoleTab, "Сеансы").Selected {
		t.Errorf("click selected %d", sel)
	}
	// The indicator widens: frames until it is done.
	w.frame()
	if _, ok := w.Wake(); !ok {
		t.Error("the indicator does not animate")
	}
	// The arrows move the focus, past the disabled item, not the
	// selection.
	w.Act(w.find(ui.RoleTab, "Сеансы").ID, ui.ActionFocus)
	w.key(key.Right)
	if f := w.focused(); f == nil || f.Label != "Параметры" || sel != 1 {
		t.Errorf("Right: focus %v, selected %d", f, sel)
	}
	w.key(key.Enter)
	if sel != 3 {
		t.Errorf("Enter selected %d", sel)
	}
}

func TestNavigationRailAndDrawer(t *testing.T) {
	rail, drawer := 0, 0
	w := newWin(t, fn(func() ui.Node {
		return ui.Row(
			ui.Box{Height: 500, Child: m3.NavigationRail{Label: "Полоса", Items: navItems, Selected: rail,
				OnSelect: func(i int) { rail = i }, Header: m3.FAB{Icon: icons.Add, Label: "Новое", OnClick: func() {}}}},
			ui.Box{Height: 500, Child: m3.NavigationDrawer{Title: "Mago", Selected: drawer, OnSelect: func(i int) { drawer = i },
				Items: []m3.DrawerItem{
					{NavItem: m3.NavItem{Label: "Все", Icon: icons.Folder, Badge: m3.Badge{Count: 24}}},
					{NavItem: m3.NavItem{Label: "Ромашка", Icon: icons.Work}, Section: "Клиенты", Divider: true},
					{NavItem: m3.NavItem{Label: "Архив", Icon: icons.Lock, Disabled: true}},
					{NavItem: m3.NavItem{Label: "Вектор", Icon: icons.Work}},
				}}},
		)
	}), 600, 500, false)
	r := w.find(ui.RoleTabList, "Полоса")
	if r == nil || r.Bounds.W() != 80 || w.find(ui.RoleButton, "Новое") == nil {
		t.Fatalf("rail:\n%s", w.Semantics())
	}
	w.Act(w.find(ui.RoleTab, "Библиотека").ID, ui.ActionFocus)
	w.key(key.Down)
	if f := w.focused(); f == nil || f.Label != "Сеансы" {
		t.Errorf("rail Down focused %v", f)
	}
	d := w.find(ui.RoleTabList, "Mago")
	if d == nil || d.Bounds.W() != 360 || w.find(ui.RoleHeading, "Клиенты") == nil {
		t.Fatalf("drawer:\n%s", w.Semantics())
	}
	if n := w.find(ui.RoleTab, "Все"); !n.Selected || n.Description != "24" || n.Bounds.H() != 56 {
		t.Errorf("drawer item %v", n)
	}
	w.Act(w.find(ui.RoleTab, "Ромашка").ID, ui.ActionFocus)
	w.key(key.Down) // past the disabled Архив
	if f := w.focused(); f == nil || f.Label != "Вектор" {
		t.Errorf("drawer Down focused %v", f)
	}
	w.click(center(w.find(ui.RoleTab, "Вектор")))
	if drawer != 3 {
		t.Errorf("drawer selected %d", drawer)
	}
}

func TestModalDrawer(t *testing.T) {
	open, sel := true, 0
	rtl := false
	w := newWin(t, themed(func() ui.Node {
		return ui.Provide(ui.Locale{RTL: rtl}, m3.ModalDrawer{Open: open, OnDismiss: func() { open = false },
			Drawer: m3.NavigationDrawer{Title: "Mago", Selected: sel, OnSelect: func(i int) { sel = i },
				Items: []m3.DrawerItem{{NavItem: m3.NavItem{Label: "Все", Icon: icons.Folder}},
					{NavItem: m3.NavItem{Label: "Избранное", Icon: icons.Star}}}}})
	}), 700, 500, false)
	w.animate()
	d := w.find(ui.RoleTabList, "Mago")
	if d == nil || d.Bounds.X0 != 0 || d.Bounds.W() != 360 {
		t.Fatalf("modal drawer %v\n%s", d, w.Semantics())
	}
	snapshot(t, "modal-drawer", render(w.frame(), 700, 500))
	if f := w.focused(); f == nil || f.Label != "Все" {
		t.Errorf("focus %v", f)
	}
	w.click(center(w.find(ui.RoleTab, "Избранное")))
	if sel != 1 || open {
		t.Errorf("choice: selected %d, open %v", sel, open)
	}
	open, rtl = true, true
	w.Invalidate()
	w.animate()
	if d := w.find(ui.RoleTabList, "Mago"); d.Bounds.X1 != 700 {
		t.Errorf("RTL drawer at %v", d.Bounds)
	}
	w.click(10, 250) // the scrim
	if open {
		t.Error("the scrim did not close")
	}
}

func TestTabs(t *testing.T) {
	sel := 0
	rtl, scroll := false, false
	w := newWin(t, fn(func() ui.Node {
		return ui.Provide(ui.Locale{RTL: rtl}, ui.Column(ui.Box{Width: 600, Child: m3.Tabs{Label: "Вид", Selected: sel,
			Scrollable: scroll, OnSelect: func(i int) { sel = i },
			Tabs: []m3.Tab{{Label: "Все", Icon: icons.Folder}, {Label: "Сеансы", Icon: icons.Terminal}, {Label: "Журнал событий", Icon: icons.History}}}}))
	}), 600, 200, false)
	list := w.find(ui.RoleTabList, "Вид")
	if list == nil || len(list.Children) != 3 {
		t.Fatalf("tabs:\n%s", w.Semantics())
	}
	a, b := list.Children[0].Bounds, list.Children[1].Bounds
	if a.W() != 200 || b.X0 != 200 || a.H() != 64 {
		t.Errorf("fixed tabs %v %v", a, b)
	}
	// The arrows select.
	w.Act(list.Children[0].ID, ui.ActionFocus)
	w.key(key.Right)
	if sel != 1 || w.focused().Label != "Сеансы" {
		t.Errorf("Right selected %d", sel)
	}
	w.frame()
	if _, ok := w.Wake(); !ok {
		t.Error("the indicator does not slide")
	}
	w.click(center(w.find(ui.RoleTab, "Журнал событий")))
	if sel != 2 {
		t.Errorf("click selected %d", sel)
	}
	// Scrollable tabs take their own widths; RTL puts the first at the
	// right.
	scroll, rtl = true, true
	w.Invalidate()
	w.frame()
	list = w.find(ui.RoleTabList, "Вид")
	if c := list.Find(ui.RoleTab, "Все").Bounds; c.W() == 200 || c.X1 != 600 {
		t.Errorf("scrollable RTL first tab %v", c)
	}
}

func TestTopAppBar(t *testing.T) {
	w := newWin(t, fn(func() ui.Node {
		bar := func(k m3.AppBarKind, title string) ui.Node {
			return m3.TopAppBar{Kind: k, Title: title, Leading: m3.IconButton{Icon: icons.ArrowBack, Label: "Назад", OnClick: func() {}},
				Actions: []ui.Node{m3.IconButton{Icon: icons.Search, Label: "Поиск", OnClick: func() {}}}}
		}
		col := ui.Column(bar(m3.SmallAppBar, "Малая"), bar(m3.CenterAppBar, "Центр"), bar(m3.MediumAppBar, "Средняя"), bar(m3.LargeAppBar, "Большая"))
		col.Cross = ui.Stretch
		return col
	}), 500, 500, false)
	for title, h := range map[string]float32{"Малая": 64, "Центр": 64, "Средняя": 112, "Большая": 152} {
		g := w.find(ui.RoleGroup, title)
		if g == nil || g.Bounds.H() != h {
			t.Errorf("%s: %v, want %g tall", title, g, h)
		}
		if g.Find(ui.RoleHeading, title) == nil {
			t.Errorf("%s: no heading", title)
		}
	}
	if x, _ := center(w.find(ui.RoleHeading, "Центр")); x != 250 {
		t.Errorf("center title at %g", x)
	}
	_ = paint.Point{}
}

// TestClosableTabs closes session tabs with their button, a middle click
// and Delete; the tab itself still selects.
func TestClosableTabs(t *testing.T) {
	tabs := []string{"web-01", "db-01", "nas"}
	sel := 0
	w := newWin(t, fn(func() ui.Node {
		var ts []m3.Tab
		for _, name := range tabs {
			ts = append(ts, m3.Tab{Label: name, OnClose: func() {
				tabs = slices.DeleteFunc(tabs, func(s string) bool { return s == name })
			}})
		}
		return ui.Column(ui.Box{Width: 600, Child: m3.Tabs{Label: "Сеансы", Selected: sel, Scrollable: true,
			OnSelect: func(i int) { sel = i }, Secondary: true, Tabs: ts}})
	}), 600, 100, false)
	tab := w.find(ui.RoleTab, "db-01")
	if tab == nil || !strings.Contains(tab.Description, "Закрыть вкладку") {
		t.Fatalf("closable tab: %+v\n%s", tab, w.Semantics())
	}
	// The button sits at the tab's end, 8 from its edge.
	b := tab.Bounds
	w.click(b.X1-8-12, (b.Y0+b.Y1)/2)
	if !slices.Equal(tabs, []string{"web-01", "nas"}) || sel != 0 {
		t.Errorf("close button: tabs %q, selected %d", tabs, sel)
	}
	// A click on the label selects, and does not close.
	w.click(center(w.find(ui.RoleTab, "nas")))
	if sel != 1 || len(tabs) != 2 {
		t.Errorf("label click: tabs %q, selected %d", tabs, sel)
	}
	// A middle click closes.
	x, y := center(w.find(ui.RoleTab, "web-01"))
	w.Event(ui.PointerEvent{Kind: ui.PointerMove, Pos: paint.Pt(x, y), Time: w.now})
	w.Event(ui.PointerEvent{Kind: ui.PointerPress, Pos: paint.Pt(x, y), Button: ui.ButtonMiddle, Buttons: ui.ButtonMiddle, Time: w.now})
	w.Event(ui.PointerEvent{Kind: ui.PointerRelease, Pos: paint.Pt(x, y), Button: ui.ButtonMiddle, Time: w.now})
	w.frame()
	if !slices.Equal(tabs, []string{"nas"}) {
		t.Errorf("middle click: tabs %q", tabs)
	}
	// Delete closes the focused tab.
	w.Act(w.find(ui.RoleTab, "nas").ID, ui.ActionFocus)
	w.key(key.Delete)
	if len(tabs) != 0 {
		t.Errorf("Delete: tabs %q", tabs)
	}
}

// TestToolbar spreads actions over a docked toolbar, or packs them in
// the middle.
func TestToolbar(t *testing.T) {
	packed := false
	w := newWin(t, themed(func() ui.Node {
		col := ui.Column(ui.Expanded(ui.Box{}), m3.Toolbar{Label: "Сеанс", Packed: packed, Actions: []ui.Node{
			m3.IconButton{Icon: icons.ContentCopy, Label: "Копировать", OnClick: func() {}},
			m3.IconButton{Icon: icons.ContentPaste, Label: "Вставить", OnClick: func() {}},
			m3.IconButton{Icon: icons.Keyboard, Label: "Клавиши", OnClick: func() {}},
			m3.IconButton{Kind: m3.FilledIcon, Icon: icons.Fullscreen, Label: "Во весь экран", OnClick: func() {}},
		}})
		col.Cross = ui.Stretch
		return col
	}), 400, 200, false)
	bar := w.find(ui.RoleToolbar, "Сеанс")
	// themed pads the window by 16: the bar spans 16..384, at the bottom.
	if bar == nil || len(bar.Children) != 4 || bar.Bounds.H() != 64 || bar.Bounds.Y1 != 184 || bar.Bounds.W() != 368 {
		t.Fatalf("toolbar at %v: %+v\n%s", bar.Bounds, bar, w.Semantics())
	}
	first, last := bar.Children[0].Bounds, bar.Children[3].Bounds
	if first.X0 > 36 || last.X1 < 364 {
		t.Errorf("spread actions from %v to %v", first, last)
	}
	snapshot(t, "toolbar", render(w.frame(), 400, 200))
	packed = true
	w.Invalidate()
	w.frame()
	bar = w.find(ui.RoleToolbar, "Сеанс")
	first, last = bar.Children[0].Bounds, bar.Children[3].Bounds
	if mid := (first.X0 + last.X1) / 2; mid != 200 || last.X1-first.X0 != 4*48+3*8 {
		t.Errorf("packed actions from %v to %v", first, last)
	}
}

// The items of a rail stand in the middle of its 80 dp, however short
// their labels are.
func TestRailCentered(t *testing.T) {
	w := newWin(t, fn(func() ui.Node {
		return m3.NavigationRail{Label: "Rail", Items: []m3.NavItem{{Label: "A", Icon: icons.Folder}, {Label: "B", Icon: icons.Star}}}
	}), 80, 400, false)
	b := w.find(ui.RoleTab, "A").Bounds
	if mid := (b.X0 + b.X1) / 2; mid != 40 {
		t.Errorf("the item is at %v, its middle at %v, want 40", b, mid)
	}
}
