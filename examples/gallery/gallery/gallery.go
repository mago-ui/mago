// Package gallery is the page of every m3 component in its states: the
// gallery application shows it, and the m3 snapshot tests draw it.
package gallery

import (
	"slices"
	"strconv"

	"github.com/mago-ui/mago/m3"
	"github.com/mago-ui/mago/m3/icons"
	"github.com/mago-ui/mago/theme"
	"github.com/mago-ui/mago/ui"
)

// Components shows the components built so far. Clicks change state
// held in the gallery itself.
type Components struct {
	clicks  int
	starred [4]bool

	host, port, search, user string
	chinese, japanese        string
	chineseSearch            string
	japaneseSearch           string
	edited                   bool // the fields have their first values
	saveLogin, notify        bool
	files                    [2]bool
	proto                    string
	wifi, vpn                bool
	volume, quality          float64

	query               string
	view, sortBy, theme string
	sessions, sshPort   float64
	hostName            string
	rowPort, rowSecret  string
	autoConnect         bool

	opened       int
	pinned       bool
	selectedHost int
	filters      [3]bool
	tags         []string
	history      ui.History // removed tags come back on undo
	dnd          dnd

	showLib, showProps bool
	libWidth           float32
	lib                *library
	fileTable          *files

	dialog, sheet, snack, menu bool
	sideSheet                  bool
	lastAction                 string
	upload                     float64
	prefs                      *settingsState
	palette                    bool
	remote                     *remote
	nav                        navState
}

// init gives the controls their first values, which show every state.
func (g *Components) init() {
	if g.edited {
		return
	}
	g.edited = true
	g.port, g.user = "70000", "admin"
	g.chinese, g.japanese = "你好，世界！", "こんにちは、世界！"
	g.saveLogin, g.files = true, [2]bool{true, false}
	g.proto, g.wifi = "ssh", true
	g.volume, g.quality = 0.4, 6
	g.query, g.view, g.sortBy, g.theme = "srv", "list", "name", "system"
	g.sessions, g.sshPort, g.hostName, g.autoConnect = 2, 22, "srv-01", true
	g.rowPort, g.rowSecret = "2222", "hunter2"
	g.nav.sessions = []string{"web-01", "db-01", "nas"}
	g.filters = [3]bool{true, false, false}
	g.tags = []string{"production", "database", "london"}
	g.showLib, g.libWidth = true, 200
	g.lib = newLibrary()
	g.fileTable = newFiles()
	g.upload = 0.4
	g.prefs = newSettingsState()
	g.remote = newRemote()
}

// Build implements ui.Component.
func (g *Components) Build() ui.Node {
	click := func() { g.clicks++ }
	section := func(title string, rows ...ui.Node) ui.Node {
		col := ui.Column(append([]ui.Node{m3.Heading(title, m3.TitleMedium)}, rows...)...)
		col.Gap = 12
		return col
	}
	row := func(kids ...ui.Node) ui.Node {
		r := ui.Row(kids...)
		r.Gap, r.Cross = 12, ui.CrossCenter
		return r
	}

	var buttons []ui.Node
	for _, k := range []m3.ButtonKind{m3.Filled, m3.Tonal, m3.Elevated, m3.Outlined, m3.TextButton} {
		buttons = append(buttons, row(
			m3.Button{Kind: k, Label: kindName[k], OnClick: click},
			m3.Button{Kind: k, Label: "With an icon", Icon: icons.Add, OnClick: click},
			m3.Button{Kind: k, Label: "Disabled", Disabled: true},
		))
	}
	buttons = append(buttons, row(
		m3.Button{Label: "Delete", Icon: icons.Delete, Destructive: true, OnClick: click},
		m3.Button{Kind: m3.Tonal, Label: "Delete", Destructive: true, OnClick: click},
		m3.Button{Kind: m3.Outlined, Label: "Delete", Destructive: true, OnClick: click},
		m3.Button{Kind: m3.TextButton, Label: "Delete", Destructive: true, OnClick: click},
	))

	buttons = append(buttons, row( // any script the system has a font for
		m3.Button{Label: "中文", OnClick: click},
		m3.Button{Kind: m3.Tonal, Label: "日本語", OnClick: click},
	))

	var iconRows []ui.Node
	for i, k := range []m3.IconButtonKind{m3.Standard, m3.FilledIcon, m3.TonalIcon, m3.OutlinedIcon} {
		iconRows = append(iconRows, row(
			m3.IconButton{Kind: k, Icon: icons.Settings, Label: "Settings", OnClick: click},
			m3.IconButton{Kind: k, Icon: icons.Star, Label: "Favorites", Toggle: true, Selected: g.starred[i],
				OnClick: func() { g.starred[i] = !g.starred[i] }},
			m3.IconButton{Kind: k, Icon: icons.Star, Label: "Favorites", Toggle: true, Selected: !g.starred[i],
				OnClick: func() { g.starred[i] = !g.starred[i] }},
			m3.IconButton{Kind: k, Icon: icons.Delete, Label: "Delete", Disabled: true},
		))
	}

	fabs := row(
		m3.FAB{Icon: icons.Edit, Label: "Edit", Size: m3.FABSmall, OnClick: click},
		m3.FAB{Icon: icons.Edit, Label: "Edit", OnClick: click},
		m3.FAB{Icon: icons.Edit, Label: "Edit", Size: m3.FABLarge, OnClick: click},
		m3.FAB{Icon: icons.Add, Text: "New connection", Color: m3.FABSurface, OnClick: click},
	)
	fabColors := row(
		m3.FAB{Icon: icons.Terminal, Label: "Terminal", Color: m3.FABSecondary, OnClick: click},
		m3.FAB{Icon: icons.DesktopWindows, Label: "Desktop", Color: m3.FABTertiary, OnClick: click},
		m3.FAB{Icon: icons.Dns, Label: "Server", Color: m3.FABSurface, Lowered: true, OnClick: click},
	)

	var iconGrid []ui.Node
	for _, ic := range icons.All[:20] {
		iconGrid = append(iconGrid, m3.Icon{Icon: ic, Label: ic.Name})
	}
	ig := ui.Row(iconGrid...)
	ig.Gap = 8

	g.init()
	portErr := ""
	if n, err := strconv.Atoi(g.port); err != nil || n < 1 || n > 65535 {
		portErr = "A number from 1 to 65535"
	}
	fields := []ui.Node{
		row(
			m3.TextField{Label: "Address", Value: &g.host, Leading: icons.Dns, Supporting: "A name or an IP address"},
			m3.TextField{Kind: m3.OutlinedField, Label: "Port", Value: &g.port, Input: ui.InputNumber, Error: portErr},
		),
		row(
			m3.TextField{Placeholder: "Search", Value: &g.search, Leading: icons.Search,
				Trailing: icons.Close, TrailingLabel: "Clear", OnTrailing: func() { g.search = "" }},
			m3.TextField{Kind: m3.OutlinedField, Label: "User", Value: &g.user, Disabled: true},
		),
		// Chinese and Japanese: an input method composes the text in the
		// field, underlined, with its candidates at the caret.
		row(
			m3.TextField{Label: "中文", Value: &g.chinese, Supporting: "Chinese: type nihao, then Space"},
			m3.TextField{Kind: m3.OutlinedField, Label: "日本語", Value: &g.japanese, Supporting: "Japanese: type konnichiha, then Enter"},
		),
		row(
			m3.TextField{Placeholder: "中文", Value: &g.chineseSearch, Leading: icons.Search},
			m3.TextField{Kind: m3.OutlinedField, Placeholder: "日本語", Value: &g.japaneseSearch, Leading: icons.Edit},
		),
	}

	mixed := g.files[0] != g.files[1]
	checks := row(
		m3.Checkbox{Label: "Remember me", Checked: g.saveLogin, OnChange: func(v bool) { g.saveLogin = v }},
		m3.Checkbox{Label: "All files", Checked: g.files[0] && g.files[1], Indeterminate: mixed,
			OnChange: func(v bool) { g.files = [2]bool{v, v} }},
		m3.Checkbox{Label: "Terms", Checked: g.notify, Error: !g.notify, OnChange: func(v bool) { g.notify = v }},
		m3.Checkbox{Label: "Disabled", Checked: true, Disabled: true},
	)
	radios := m3.RadioGroup[string]{Label: "Protocol", Value: g.proto, OnChange: func(v string) { g.proto = v },
		Options: []m3.RadioOption[string]{{Value: "ssh", Label: "SSH"}, {Value: "rdp", Label: "RDP"},
			{Value: "vnc", Label: "VNC"}, {Value: "telnet", Label: "Telnet", Disabled: true}}}
	switches := ui.Column(
		m3.Switch{Label: "Wi-Fi", Checked: g.wifi, OnChange: func(v bool) { g.wifi = v }},
		m3.Switch{Label: "VPN", Icons: true, Checked: g.vpn, OnChange: func(v bool) { g.vpn = v }},
		m3.Switch{Label: "Disabled", Checked: true, Disabled: true},
	)
	switches.Cross = ui.CrossEnd
	selection := ui.Row(radios, switches)
	selection.Gap = 48

	slider := func(s m3.Slider) ui.Node { return ui.Box{Width: 420, Child: s} }
	sliders := []ui.Node{
		slider(m3.Slider{Label: "Volume", Value: g.volume, OnChange: func(v float64) { g.volume = v }}),
		slider(m3.Slider{Label: "Quality", Value: g.quality, Min: 0, Max: 10, Step: 1,
			OnChange: func(v float64) { g.quality = v }}),
		slider(m3.Slider{Label: "Disabled", Value: 0.7, Disabled: true}),
	}

	views := m3.SegmentedButton[string]{Label: "View", Value: g.view, OnChange: func(v string) { g.view = v },
		Segments: []m3.Segment[string]{{Value: "list", Label: "List"}, {Value: "grid", Label: "Grid"},
			{Value: "tree", Label: "Tree", Icon: icons.SubdirectoryArrowRight}}}
	sorts := []m3.Option[string]{{Value: "name", Label: "By name"}, {Value: "date", Label: "By date"},
		{Value: "type", Label: "By type"}, {Value: "size", Label: "By size", Disabled: true}}
	pickers := []ui.Node{
		m3.SearchField{Value: &g.query, Placeholder: "Find a connection", Width: 420},
		row(views, m3.SegmentedButton[string]{Label: "Theme", Value: g.theme, Disabled: true,
			Segments: []m3.Segment[string]{{Value: "light", Label: "Light"}, {Value: "system", Label: "System"}}}),
		row(
			m3.Dropdown[string]{Label: "Sort", Value: g.sortBy, Options: sorts, OnChange: func(v string) { g.sortBy = v }},
			m3.Dropdown[string]{Kind: m3.OutlinedField, Label: "Sort", Value: g.sortBy, Options: sorts,
				OnChange: func(v string) { g.sortBy = v }, Supporting: "The order in the library"},
		),
		row(
			m3.Stepper{Label: "Sessions", Value: g.sessions, Min: 1, Max: 8, OnChange: func(v float64) { g.sessions = v }},
			m3.Stepper{Label: "Port", Value: g.sshPort, Min: 1, Max: 65535, OnChange: func(v float64) { g.sshPort = v }},
			m3.Stepper{Label: "Disabled", Value: 3, Disabled: true},
		),
	}
	rows := ui.Box{Width: 560, Child: ui.Column(
		m3.EditRow{Headline: "Host name", Leading: icons.Dns, Value: g.hostName, Placeholder: "Not set",
			OnChange: func(v string) { g.hostName = v },
			Validate: func(v string) string {
				if v == "" {
					return "The name cannot be empty"
				}
				return ""
			}},
		m3.EditRow{Headline: "Port", Leading: icons.Lan, Value: g.rowPort, Placeholder: "22, from the folder Clients",
			OnChange: func(v string) { g.rowPort = v },
			Action:   icons.Undo, ActionLabel: "Use the folder's value", OnAction: func() { g.rowPort = "" }},
		m3.EditRow{Headline: "Password", Leading: icons.Key, Value: g.rowSecret, Password: true,
			OnChange: func(v string) { g.rowSecret = v }},
		m3.SwitchRow{Headline: "Connect on start", Supporting: "Open a session when the application starts",
			Leading: icons.PlayArrow, Checked: g.autoConnect, OnChange: func(v bool) { g.autoConnect = v }},
		m3.SelectRow[string]{Headline: "Sort", Leading: icons.Sort, Value: g.sortBy, Options: sorts,
			OnChange: func(v string) { g.sortBy = v }},
		m3.ActionRow{Headline: "Key in the keyring", Supporting: "The password is kept in the system's keyring",
			Leading: icons.Key, Action: "Delete", OnAction: click},
		m3.ListItem{Headline: "Connection log", Leading: icons.History, OnClick: click,
			Trailing: m3.Icon{Icon: icons.ChevronRight}},
		m3.SwitchRow{Headline: "Disabled", Leading: icons.Lock, Checked: true, Disabled: true},
	)}

	card := func(kind m3.CardKind, title, body string, onClick func()) ui.Node {
		col := ui.Column(m3.Text{Text: title, Style: m3.TitleMedium}, m3.Text{Text: body, Style: m3.BodyMedium})
		col.Gap = 4
		return ui.Box{Width: 210, Child: m3.Card{Kind: kind, Padding: ui.All(16), OnClick: onClick, Child: col}}
	}
	cards := row(
		card(m3.ElevatedCard, "srv-01", "An elevated card, clickable", func() { g.opened++ }),
		card(m3.FilledCard, "db-02", "A filled card", nil),
		card(m3.OutlinedCard, "web-03", "An outlined card", nil),
	)
	hosts := []string{"srv-01", "db-02", "web-03"}
	var hostItems []ui.Node
	for i, h := range hosts {
		hostItems = append(hostItems, m3.ListItem{Headline: h, Supporting: "SSH · root", Leading: icons.Dns,
			Selected: g.selectedHost == i, OnClick: func() { g.selectedHost = i }})
	}
	lists := []ui.Node{
		ui.Box{Width: 560, Child: m3.List{Label: "Connections", Dividers: true, Items: append(hostItems,
			m3.ListItem{Overline: "Last session", Headline: "Yesterday, 18:40",
				Supporting: "The session took two hours and closed without errors; the log is kept for a week", Leading: icons.History},
			m3.ListItem{Headline: "Pinned to the side panel", LeadingContent: m3.Checkbox{Checked: g.pinned,
				OnChange: func(v bool) { g.pinned = v }}, Trailing: m3.Text{Text: "3", Style: m3.LabelSmall}},
		)}},
		row(m3.Text{Text: "Left"}, ui.Box{Height: 24, Child: m3.Divider{Vertical: true}}, m3.Text{Text: "Right"}),
	}

	filterNames := []string{"SSH", "RDP", "VNC"}
	var chips []ui.Node
	chips = append(chips,
		m3.AssistChip{Label: "Open a terminal", Icon: icons.Terminal, OnClick: click},
		m3.AssistChip{Label: "Share", Icon: icons.Share, Elevated: true, OnClick: click},
		m3.SuggestionChip{Label: "srv-*", OnClick: func() { g.query = "srv-" }},
	)
	for i, f := range filterNames {
		chips = append(chips, m3.FilterChip{Label: f, Selected: g.filters[i], OnChange: func(v bool) { g.filters[i] = v }})
	}
	chips = append(chips, m3.FilterChip{Label: "Telnet", Disabled: true})
	var tagChips []ui.Node
	for i, tag := range g.tags {
		tagChips = append(tagChips, ui.Key(tag, m3.InputChip{Label: tag, Icon: icons.Sell, Selected: i == 0,
			OnRemove: func() { g.removeTag(i, tag) }}))
	}
	tagChips = append(tagChips, m3.InputChip{Label: "archive", Disabled: true, OnRemove: func() {}})

	panes := ui.Builder(func(cx *ui.Ctx) ui.Node {
		c := theme.Of(cx).Colors
		column := func(kids ...ui.Node) ui.Node {
			col := ui.Column(kids...)
			col.Cross = ui.Stretch
			return col
		}
		var libRows []ui.Node
		for _, h := range []string{"srv-01", "db-02", "web-03"} {
			libRows = append(libRows, m3.ListItem{Headline: h, Leading: icons.Dns, Selected: h == "srv-01", OnClick: click})
		}
		return ui.Box{Width: 660, Height: 300, BorderWidth: 1, BorderColor: c.OutlineVariant, Padding: ui.All(1), Child: m3.Panes{
			OnResize: func(_ any, w float32) { g.libWidth = w },
			OnClose: func(k any) {
				if k == "library" {
					g.showLib = false
				} else {
					g.showProps = false
				}
			},
			Panes: []m3.Pane{
				{Key: "library", Label: "Library", Width: g.libWidth, MinWidth: 160, MaxWidth: 320,
					Color: c.SurfaceContainerLow, Open: g.showLib,
					Child: column(m3.TitleBar{Title: "Library"}, m3.List{Items: libRows})},
				{Key: "content", Label: "Content", MinWidth: 240, Child: column(
					m3.TitleBar{Title: "srv-01",
						Start: []ui.Node{m3.IconButton{Icon: icons.DockToLeft, Label: "Library", Toggle: true,
							Selected: g.showLib, OnClick: func() { g.showLib = !g.showLib }}},
						End: []ui.Node{m3.IconButton{Icon: icons.DockToRight, Label: "Properties", Toggle: true,
							Selected: g.showProps, OnClick: func() { g.showProps = !g.showProps }}}},
					ui.Pad(ui.All(16), m3.Text{Text: "Drag the divider to change the width of the library. " +
						"Properties do not fit beside it, and open over it."}),
				)},
				{Key: "props", Label: "Properties", Width: 220, MinWidth: 180, Color: c.SurfaceContainerLow, Open: g.showProps,
					Child: column(m3.TitleBar{Title: "Connection"},
						m3.SwitchRow{Headline: "Connect automatically", Checked: g.autoConnect, OnChange: func(v bool) { g.autoConnect = v }})},
			},
		}}
	})

	col := ui.Column(
		section("Buttons", buttons...),
		section("Icon buttons", iconRows...),
		section("Floating action buttons", fabs, fabColors),
		section("Icons", ig),
		section("Text fields", fields...),
		section("Checkboxes, radio buttons and switches", checks, selection),
		section("Sliders", sliders...),
		section("Search, segments, choices and steppers", pickers...),
		section("List rows", rows),
		section("Cards", cards),
		section("Lists and dividers", lists...),
		section("Chips", m3.ChipSet{Label: "Actions and filters", Chips: chips},
			m3.ChipSet{Label: "Tags", Chips: tagChips}),
		section("Window panes", panes),
		section("Tree", treeSection(g.lib)),
		section("Table", g.fileTable.section()...),
		section("Dialogs, sheets, menus and tooltips", g.overlays()...),
		section("Progress and badges", g.progress()...),
		section("Settings, picker, banner, empty state", g.prefs.section()...),
		section("Command palette", g.paletteSection()...),
		section("Remote screen and terminal", g.remote.section()...),
		section("Drag and drop between applications", g.dndSection()...),
		section("Navigation, tabs and app bars", g.nav.section()...),
		section("Rich text", g.richText()...),
	)
	col.Gap = 28
	return col
}

var kindName = map[m3.ButtonKind]string{
	m3.Filled: "Filled", m3.Tonal: "Tonal", m3.Elevated: "Elevated",
	m3.Outlined: "Outlined", m3.TextButton: "Text",
}

// removeTag removes a tag and records the removal: Ctrl+Z (⌘Z) outside
// the fields brings it back.
func (g *Components) removeTag(i int, tag string) {
	g.history.Do(ui.Edit{Label: "Remove tag “" + tag + "”",
		Redo: func() { g.tags = slices.Delete(g.tags, i, i+1) },
		Undo: func() { g.tags = slices.Insert(g.tags, i, tag) }})
}
