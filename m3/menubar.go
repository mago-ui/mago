package m3

import (
	"time"

	"github.com/mago-ui/mago/m3/icons"
	"github.com/mago-ui/mago/paint"
	"github.com/mago-ui/mago/theme"
	"github.com/mago-ui/mago/ui"
	"github.com/mago-ui/mago/ui/key"
)

// MenuBar is the application's menu bar (ui.AppMenu). Where the system
// shows the menus in a bar of its own (macOS, ui.Env.SystemMenu) it
// takes no room in the window. Elsewhere it is a row of the menus'
// labels; each opens an M3 menu of its items under it, with the items'
// shortcuts as the platform writes them; an item with Items opens its
// submenu beside it on a click, as the pointer rests on it, or with the
// arrow toward it. F10 opens the first menu; in an open menu Left and
// Right go to the menus beside it, and so does the pointer moving onto
// their labels. The items' keys work anywhere in the window.
//
// Extension: M3 has no menu bar: it is a row of labels in the type and
// state layers of text buttons that open M3 menus.
type MenuBar struct {
	Menus []ui.Menu
}

// NewElement implements ui.Node.
func (MenuBar) NewElement() ui.Element { return &menuBarElem{open: -1} }

type menuBarElem struct {
	ui.PassThrough
	open  int // the open menu, -1 for none
	count int
}

func (e *menuBarElem) Update(cx *ui.Ctx, n ui.Node) {
	b := n.(MenuBar)
	env := cx.Env()
	e.count = len(b.Menus)
	if env.SystemMenu || e.open >= e.count {
		e.open = -1
	}
	if env.SystemMenu {
		cx.SetKeepFocus(false)
		cx.SetChildren(ui.AppMenu{Menus: b.Menus})
		return
	}
	cx.SetKeepFocus(true) // the items act on the focused element
	t := theme.Of(cx)
	c := &t.Colors
	titles := make([]ui.Node, len(b.Menus))
	for i, m := range b.Menus {
		items := e.items(cx, m.Items)
		open := e.open == i
		exp := ui.ExpansionCollapsed
		if open {
			exp = ui.ExpansionExpanded
		}
		titles[i] = ui.Popup{Open: open, Beside: true, Exit: menuExit,
			OnDismiss: func() {
				if e.open == i {
					e.open = -1
				}
			},
			Content: appear{dur: 100 * time.Millisecond, child: menu(t, items)},
			Child: ui.Describe(ui.Semantics{Role: ui.RoleMenuItem, Label: m.Label, Expanded: exp},
				barTitle{onEnter: func() {
					if e.open >= 0 && e.open != i { // a menu is open: the pointer moves it here
						e.open = i
						cx.Rebuild()
					}
				}, child: ui.Clickable{OnClick: func() {
					if e.open == i {
						e.open = -1
					} else {
						e.open = i
					}
				}, Content: func(s ui.Interaction) ui.Node {
					var bg paint.Color
					if open {
						bg = c.SecondaryContainer
					}
					return surface{radius: t.Shape.ExtraSmall, color: bg, content: c.OnSurface, state: s, opacity: t.State,
						focus: c.Secondary, child: ui.Box{Height: dense(t, 32), Padding: ui.Symmetric(12, 0), Align: ui.Center,
							Child: Text{Text: m.Label, Style: LabelLarge, Color: c.OnSurface, MaxLines: 1}}}
				}}})}
	}
	row := ui.Row(titles...)
	row.Gap, row.Cross = 2, ui.CrossCenter
	cx.SetChildren(ui.AppMenu{Menus: b.Menus, Child: ui.Describe(ui.Semantics{Role: ui.RoleToolbar, Label: word(cx, "", "Menu", "Меню")}, row),
		OnMenuKey: func() {
			if e.count > 0 {
				e.open = 0
				cx.Rebuild()
			}
		}})
}

// items converts menu items, submenus too.
func (e *menuBarElem) items(cx *ui.Ctx, in []ui.MenuItem) []menuItem {
	env := cx.Env()
	out := make([]menuItem, len(in))
	for j, it := range in {
		var ic icons.Icon
		if it.Checked {
			ic = icons.Check
		}
		out[j] = menuItem{label: it.Text(env.Locale), icon: ic, disable: it.Disabled, divider: it.Divider}
		if it.Items != nil {
			out[j].sub = e.items(cx, it.Items)
			continue
		}
		out[j].trailing = ui.ShortcutLabel(cx, it.Shortcut())
		out[j].onClick = func() {
			e.open = -1
			cx.RunMenuItem(it)
		}
	}
	return out
}

// Event goes to the menus beside the open one with Left and Right (in
// the order the row shows them).
func (e *menuBarElem) Event(cx *ui.Ctx, ev ui.Event) bool {
	k, ok := ev.(ui.KeyEvent)
	if !ok || !k.Pressed || e.open < 0 || e.count == 0 || !k.Has(0) || k.Key != key.Left && k.Key != key.Right {
		return false
	}
	step := 1
	if k.Key == key.Left != ui.LocaleOf(cx).RTL {
		step = -1
	}
	e.open = ((e.open+step)%e.count + e.count) % e.count
	cx.Rebuild()
	return true
}

// barTitle tells the menu bar the pointer came onto a menu's label.
type barTitle struct {
	onEnter func()
	child   ui.Node
}

func (barTitle) NewElement() ui.Element { return &barTitleElem{} }

type barTitleElem struct {
	ui.PassThrough
	onEnter func()
}

func (e *barTitleElem) Update(cx *ui.Ctx, n ui.Node) {
	b := n.(barTitle)
	e.onEnter = b.onEnter
	cx.SetChildren(b.child)
}

func (e *barTitleElem) Event(_ *ui.Ctx, ev ui.Event) bool {
	if p, ok := ev.(ui.PointerEvent); ok && (p.Kind == ui.PointerEnter || p.Kind == ui.PointerMove) && e.onEnter != nil {
		e.onEnter()
	}
	return false
}
