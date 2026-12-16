package gallery

import (
	"github.com/mago-ui/mago/m3"
	"github.com/mago-ui/mago/m3/icons"
	"github.com/mago-ui/mago/paint"
	"github.com/mago-ui/mago/ui"
)

// navState is what the navigation demos hold.
type navState struct {
	bar, rail, drawer, tab, subTab int
	modal                          bool
	sessions                       []string // open session tabs
	session                        int
}

var destinations = []m3.NavItem{
	{Label: "Библиотека", Icon: icons.Folder},
	{Label: "Сеансы", Icon: icons.Terminal, Badge: m3.Badge{Count: 2}},
	{Label: "Избранное", Icon: icons.Star},
	{Label: "Параметры", Icon: icons.Settings},
}

func (n *navState) drawerItems() []m3.DrawerItem {
	return []m3.DrawerItem{
		{NavItem: m3.NavItem{Label: "Все подключения", Icon: icons.Folder, Badge: m3.Badge{Count: 24}}},
		{NavItem: m3.NavItem{Label: "Избранное", Icon: icons.Star, Badge: m3.Badge{Count: 3}}},
		{NavItem: m3.NavItem{Label: "Недавние", Icon: icons.History}},
		{NavItem: m3.NavItem{Label: "ООО «Ромашка»", Icon: icons.Work}, Section: "Клиенты", Divider: true},
		{NavItem: m3.NavItem{Label: "АО «Вектор»", Icon: icons.Work}},
		{NavItem: m3.NavItem{Label: "Архив", Icon: icons.Lock, Disabled: true}},
	}
}

func (n *navState) section() []ui.Node {
	border := paint.Hex(0x79747E).WithAlpha(0.3)
	phone := ui.Box{Width: 360, BorderWidth: 1, BorderColor: border, Padding: ui.All(1), Child: func() ui.Node {
		col := ui.Column(
			m3.TopAppBar{Title: "Подключения", Leading: m3.IconButton{Icon: icons.Menu, Label: "Меню", OnClick: func() { n.modal = true }},
				Actions: []ui.Node{m3.IconButton{Icon: icons.Search, Label: "Поиск", OnClick: func() {}},
					m3.IconButton{Icon: icons.MoreVert, Label: "Ещё", OnClick: func() {}}}},
			m3.Tabs{Label: "Вид", Selected: n.tab, OnSelect: func(i int) { n.tab = i }, Tabs: []m3.Tab{
				{Label: "Все", Icon: icons.Folder}, {Label: "Сеансы", Icon: icons.Terminal, Badge: m3.Badge{Dot: true}},
				{Label: "Журнал", Icon: icons.History}}},
			ui.Box{Width: ui.Inf, Height: 120, Align: ui.Center, Child: m3.Text{Text: destinations[n.bar].Label}},
			m3.NavigationBar{Label: "Разделы", Items: destinations, Selected: n.bar, OnSelect: func(i int) { n.bar = i }},
		)
		col.Cross = ui.Stretch
		return col
	}()}
	rail := ui.Box{Height: 400, BorderWidth: 1, BorderColor: border, Padding: ui.All(1), Child: m3.NavigationRail{Label: "Разделы",
		Items: destinations, Selected: n.rail, OnSelect: func(i int) { n.rail = i },
		Header: m3.FAB{Icon: icons.Add, Label: "Новое", Size: m3.FABStandard, Color: m3.FABSecondary, Lowered: true, OnClick: func() {}}}}
	drawer := ui.Box{Height: 400, BorderWidth: 1, BorderColor: border, Padding: ui.All(1), Child: m3.NavigationDrawer{Title: "Atlas",
		Items: n.drawerItems(), Selected: n.drawer, OnSelect: func(i int) { n.drawer = i }}}
	sides := ui.Row(rail, drawer)
	sides.Gap = 16
	bars := ui.Column(
		m3.TopAppBar{Kind: m3.CenterAppBar, Title: "По центру", Leading: m3.IconButton{Icon: icons.ArrowBack, Label: "Назад", OnClick: func() {}},
			Actions: []ui.Node{m3.IconButton{Icon: icons.AccountCircle, Label: "Профиль", OnClick: func() {}}}},
		m3.TopAppBar{Kind: m3.MediumAppBar, Title: "Средняя", Leading: m3.IconButton{Icon: icons.ArrowBack, Label: "Назад", OnClick: func() {}}},
		m3.TopAppBar{Kind: m3.LargeAppBar, Title: "Большая, при прокрутке", Scrolled: true,
			Leading: m3.IconButton{Icon: icons.ArrowBack, Label: "Назад", OnClick: func() {}}},
		m3.Tabs{Label: "Подробности", Secondary: true, Scrollable: true, Selected: n.subTab, OnSelect: func(i int) { n.subTab = i },
			Tabs: []m3.Tab{{Label: "Подключение"}, {Label: "Аутентификация"}, {Label: "Туннели"}, {Label: "Переменные"}, {Label: "Журнал"}}},
	)
	bars.Gap, bars.Cross = 8, ui.Stretch
	row := ui.Row(m3.Button{Kind: m3.Tonal, Label: "Модальная панель", Icon: icons.Menu, OnClick: func() { n.modal = true }},
		m3.ModalDrawer{Open: n.modal, OnDismiss: func() { n.modal = false },
			Drawer: m3.NavigationDrawer{Title: "Atlas", Items: n.drawerItems(), Selected: n.drawer, OnSelect: func(i int) { n.drawer = i }}})
	return []ui.Node{phone, sides, ui.Box{Width: 560, BorderWidth: 1, BorderColor: border, Padding: ui.All(1), Child: bars}, row,
		ui.Box{Width: 560, BorderWidth: 1, BorderColor: border, Padding: ui.All(1), Child: n.sessionsDemo()}}
}

// sessionsDemo shows session tabs that close, over a docked toolbar.
func (n *navState) sessionsDemo() ui.Node {
	var tabs []m3.Tab
	for i, name := range n.sessions {
		tabs = append(tabs, m3.Tab{Label: name, OnClose: func() {
			n.sessions = append(n.sessions[:i:i], n.sessions[i+1:]...)
			if n.session >= len(n.sessions) {
				n.session = max(len(n.sessions)-1, 0)
			}
		}})
	}
	body := "Все сеансы закрыты"
	if n.session < len(n.sessions) {
		body = n.sessions[n.session]
	}
	act := func(ic icons.Icon, label string) ui.Node {
		return m3.IconButton{Icon: ic, Label: label, OnClick: func() {}}
	}
	col := ui.Column(
		m3.Tabs{Label: "Сеансы", Secondary: true, Scrollable: true, Selected: n.session,
			OnSelect: func(i int) { n.session = i }, Tabs: tabs},
		ui.Box{Width: ui.Inf, Height: 96, Align: ui.Center, Child: m3.Text{Text: body}},
		m3.Toolbar{Label: "Сеанс", Actions: []ui.Node{
			act(icons.ContentCopy, "Копировать"), act(icons.ContentPaste, "Вставить"), act(icons.Keyboard, "Клавиши"),
			act(icons.Refresh, "Переподключить"),
			m3.IconButton{Kind: m3.FilledIcon, Icon: icons.Fullscreen, Label: "Во весь экран", OnClick: func() {}}}},
	)
	col.Cross = ui.Stretch
	return col
}
