package gallery

import (
	"slices"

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
	{Label: "Library", Icon: icons.Folder},
	{Label: "Sessions", Icon: icons.Terminal, Badge: m3.Badge{Count: 2}},
	{Label: "Favorites", Icon: icons.Star},
	{Label: "Settings", Icon: icons.Settings},
}

func (n *navState) drawerItems() []m3.DrawerItem {
	return []m3.DrawerItem{
		{NavItem: m3.NavItem{Label: "All connections", Icon: icons.Folder, Badge: m3.Badge{Count: 24}}},
		{NavItem: m3.NavItem{Label: "Favorites", Icon: icons.Star, Badge: m3.Badge{Count: 3}}},
		{NavItem: m3.NavItem{Label: "Recent", Icon: icons.History}},
		{NavItem: m3.NavItem{Label: "Daisy Ltd", Icon: icons.Work}, Section: "Clients", Divider: true},
		{NavItem: m3.NavItem{Label: "Vector Inc", Icon: icons.Work}},
		{NavItem: m3.NavItem{Label: "Archive", Icon: icons.Lock, Disabled: true}},
	}
}

func (n *navState) section() []ui.Node {
	border := paint.Hex(0x79747E).WithAlpha(0.3)
	phone := ui.Box{Width: 360, BorderWidth: 1, BorderColor: border, Padding: ui.All(1), Child: func() ui.Node {
		col := ui.Column(
			m3.TopAppBar{Title: "Connections", Leading: m3.IconButton{Icon: icons.Menu, Label: "Menu", OnClick: func() { n.modal = true }},
				Actions: []ui.Node{m3.IconButton{Icon: icons.Search, Label: "Search", OnClick: func() {}},
					m3.IconButton{Icon: icons.MoreVert, Label: "More", OnClick: func() {}}}},
			m3.Tabs{Label: "View", Selected: n.tab, OnSelect: func(i int) { n.tab = i }, Tabs: []m3.Tab{
				{Label: "All", Icon: icons.Folder}, {Label: "Sessions", Icon: icons.Terminal, Badge: m3.Badge{Dot: true}},
				{Label: "Log", Icon: icons.History}}},
			ui.Box{Width: ui.Inf, Height: 120, Align: ui.Center, Child: m3.Text{Text: destinations[n.bar].Label}},
			m3.NavigationBar{Label: "Sections", Items: destinations, Selected: n.bar, OnSelect: func(i int) { n.bar = i }},
		)
		col.Cross = ui.Stretch
		return col
	}()}
	rail := ui.Box{Height: 400, BorderWidth: 1, BorderColor: border, Padding: ui.All(1), Child: m3.NavigationRail{Label: "Sections",
		Items: destinations, Selected: n.rail, OnSelect: func(i int) { n.rail = i },
		Header: m3.FAB{Icon: icons.Add, Label: "New", Size: m3.FABStandard, Color: m3.FABSecondary, Lowered: true, OnClick: func() {}}}}
	drawer := ui.Box{Height: 400, BorderWidth: 1, BorderColor: border, Padding: ui.All(1), Child: m3.NavigationDrawer{Title: "Mago",
		Items: n.drawerItems(), Selected: n.drawer, OnSelect: func(i int) { n.drawer = i }}}
	sides := ui.Row(rail, drawer)
	sides.Gap = 16
	bars := ui.Column(
		m3.TopAppBar{Kind: m3.CenterAppBar, Title: "Centered", Leading: m3.IconButton{Icon: icons.ArrowBack, Label: "Back", OnClick: func() {}},
			Actions: []ui.Node{m3.IconButton{Icon: icons.AccountCircle, Label: "Profile", OnClick: func() {}}}},
		m3.TopAppBar{Kind: m3.MediumAppBar, Title: "Medium", Leading: m3.IconButton{Icon: icons.ArrowBack, Label: "Back", OnClick: func() {}}},
		m3.TopAppBar{Kind: m3.LargeAppBar, Title: "Large, scrolled", Scrolled: true,
			Leading: m3.IconButton{Icon: icons.ArrowBack, Label: "Back", OnClick: func() {}}},
		m3.Tabs{Label: "Details", Secondary: true, Scrollable: true, Selected: n.subTab, OnSelect: func(i int) { n.subTab = i },
			Tabs: []m3.Tab{{Label: "Connection"}, {Label: "Authentication"}, {Label: "Tunnels"}, {Label: "Variables"}, {Label: "Log"}}},
	)
	bars.Gap, bars.Cross = 8, ui.Stretch
	row := ui.Row(m3.Button{Kind: m3.Tonal, Label: "Modal drawer", Icon: icons.Menu, OnClick: func() { n.modal = true }},
		m3.ModalDrawer{Open: n.modal, OnDismiss: func() { n.modal = false },
			Drawer: m3.NavigationDrawer{Title: "Mago", Items: n.drawerItems(), Selected: n.drawer, OnSelect: func(i int) { n.drawer = i }}})
	return []ui.Node{phone, sides, ui.Box{Width: 560, BorderWidth: 1, BorderColor: border, Padding: ui.All(1), Child: bars}, row,
		ui.Box{Width: 560, BorderWidth: 1, BorderColor: border, Padding: ui.All(1), Child: n.sessionsDemo()}}
}

// sessionsDemo shows session tabs over a docked toolbar: they close,
// move, show their state and have a menu.
func (n *navState) sessionsDemo() ui.Node {
	var tabs []m3.Tab
	closeTab := func(i int) {
		n.sessions = append(n.sessions[:i:i], n.sessions[i+1:]...)
		if n.session >= len(n.sessions) {
			n.session = max(len(n.sessions)-1, 0)
		}
	}
	for i, name := range n.sessions {
		st := &m3.StatusIndicator{Status: m3.StatusOK, Label: "Connected"}
		if name == "nas" {
			st = &m3.StatusIndicator{Status: m3.StatusOff, Label: "Disconnected"}
		}
		tabs = append(tabs, m3.Tab{Label: name, Status: st, OnClose: func() { closeTab(i) },
			Menu: []m3.MenuItem{
				{Label: "Duplicate", Icon: icons.ContentCopy, OnClick: func() {
					n.sessions = slices.Insert(n.sessions, i+1, name)
					n.session = i + 1
				}},
				{Label: "Close", Icon: icons.Close, Divider: true, OnClick: func() { closeTab(i) }},
				{Label: "Close others", Disabled: len(n.sessions) < 2, OnClick: func() {
					n.sessions, n.session = []string{name}, 0
				}},
			}})
	}
	body := "All sessions are closed"
	if n.session < len(n.sessions) {
		body = n.sessions[n.session]
	}
	act := func(ic icons.Icon, label string) ui.Node {
		return m3.IconButton{Icon: ic, Label: label, OnClick: func() {}}
	}
	col := ui.Column(
		m3.Tabs{Label: "Sessions", Secondary: true, Scrollable: true, Selected: n.session,
			OnSelect: func(i int) { n.session = i }, Tabs: tabs,
			OnMove: func(from, to int) {
				s := n.sessions[from]
				n.sessions = slices.Insert(slices.Delete(n.sessions, from, from+1), to, s)
				n.session = to
			}},
		ui.Box{Width: ui.Inf, Height: 96, Align: ui.Center, Child: m3.Text{Text: body}},
		m3.Toolbar{Label: "Session", Actions: []ui.Node{
			act(icons.ContentCopy, "Copy"), act(icons.ContentPaste, "Paste"), act(icons.Keyboard, "Keys"),
			act(icons.Refresh, "Reconnect"),
			m3.IconButton{Kind: m3.FilledIcon, Icon: icons.Fullscreen, Label: "Full screen", OnClick: func() {}}}},
	)
	col.Cross = ui.Stretch
	return col
}
