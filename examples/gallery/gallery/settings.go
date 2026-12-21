package gallery

import (
	"github.com/mago-ui/mago/m3"
	"github.com/mago-ui/mago/m3/icons"
	"github.com/mago-ui/mago/paint"
	"github.com/mago-ui/mago/ui"
)

// settingsState is what the gallery's settings, picker, banner and
// sections hold.
type settingsState struct {
	settings, picker, banner, advanced bool
	scheme, theme, folder              string
	keepAlive                          float64
	reconnect, notify                  bool
}

func newSettingsState() *settingsState {
	return &settingsState{banner: true, scheme: "light", theme: "indigo", folder: "london", keepAlive: 30, reconnect: true}
}

func (s *settingsState) pages() []m3.SettingsPage {
	schemes := []m3.Option[string]{{Value: "light", Label: "Light"}, {Value: "dark", Label: "Dark"}, {Value: "system", Label: "System"}}
	themeRow := func(key, title, sub string) m3.SettingsRow {
		return m3.SettingsRow{Title: title, Keywords: sub, Row: m3.ListItem{Headline: title, Supporting: sub,
			LeadingContent: m3.Radio{Selected: s.theme == key, OnSelect: func() { s.theme = key }},
			OnClick:        func() { s.theme = key }}}
	}
	return []m3.SettingsPage{
		{Title: "Appearance", Icon: icons.Palette, Groups: []m3.SettingsGroup{
			{Title: "Color", Rows: []m3.SettingsRow{{Title: "Color scheme", Keywords: "dark light", Row: m3.SelectRow[string]{
				Headline: "Color scheme", Value: s.scheme, Options: schemes, OnChange: func(v string) { s.scheme = v }}}}},
			{Title: "Theme", Description: "A theme changes the colors of the interface and of the folders; each one is checked for contrast.",
				Rows: []m3.SettingsRow{
					themeRow("indigo", "Indigo", "Quiet, with an indigo accent"),
					themeRow("graphite", "Graphite", "Neutral gray, with an orange accent"),
					themeRow("contrast", "High contrast", "Text contrast of at least 7:1"),
				}},
		}},
		{Title: "Connections", Icon: icons.Lan, Groups: []m3.SettingsGroup{
			{Title: "Sessions", Rows: []m3.SettingsRow{
				{Title: "Reconnect when the connection drops", Row: m3.SwitchRow{Headline: "Reconnect when the connection drops",
					Checked: s.reconnect, OnChange: func(v bool) { s.reconnect = v }}},
				{Title: "Keepalive", Keywords: "interval seconds", Row: m3.ListItem{Headline: "Keepalive, s",
					Trailing: m3.Stepper{Label: "Keepalive", Value: s.keepAlive, Min: 0, Max: 600, Step: 5,
						OnChange: func(v float64) { s.keepAlive = v }}}},
			}},
		}},
		{Title: "Notifications", Icon: icons.Notifications, Groups: []m3.SettingsGroup{
			{Title: "Notifications", Rows: []m3.SettingsRow{{Title: "Notify when disconnected", Row: m3.SwitchRow{
				Headline: "Notify when disconnected", Checked: s.notify, OnChange: func(v bool) { s.notify = v }}}}},
		}},
	}
}

var folders = []m3.PickItem[string]{
	{Key: "clients", Title: "Clients", Detail: "The library's root", Icon: icons.Folder},
	{Key: "daisy", Title: "Daisy Ltd", Detail: "Clients", Icon: icons.Work, IconColor: paint.Hex(0xB26A00)},
	{Key: "london", Title: "London, DC 1", Detail: "Clients › Daisy Ltd", Icon: icons.LocationOn, IconColor: paint.Hex(0x2E7D32)},
	{Key: "db-01", Title: "db-01", Detail: "Clients › Daisy Ltd › London, DC 1 › daisy.local", Icon: icons.Storage, IconColor: paint.Hex(0x6A1B9A)},
	{Key: "vector", Title: "Vector Inc", Detail: "Clients", Icon: icons.Work, IconColor: paint.Hex(0xB26A00)},
	{Key: "vector.corp", Title: "vector.corp", Detail: "Clients › Vector Inc", Icon: icons.Lan, IconColor: paint.Hex(0x1565C0)},
	{Key: "infra", Title: "Infrastructure", Detail: "The library's root", Icon: icons.Folder},
	{Key: "archive", Title: "Archive", Detail: "Read-only", Icon: icons.Lock, Disabled: true},
}

// settingsSection shows group 11 of the plan.
func (s *settingsState) section() []ui.Node {
	row := ui.Row(
		m3.Button{Kind: m3.Tonal, Label: "Settings", Icon: icons.Settings, OnClick: func() { s.settings = true }},
		m3.Button{Kind: m3.Tonal, Label: "Move to a folder", Icon: icons.DriveFileMove, OnClick: func() { s.picker = true }},
		m3.Button{Kind: m3.Tonal, Label: "Banner", OnClick: func() { s.banner = !s.banner }},
		// They take no room; in the row their gaps do not show.
		m3.SettingsDialog{Open: s.settings, Title: "Settings", Pages: s.pages(), OnDismiss: func() { s.settings = false }},
		m3.PickerDialog[string]{Open: s.picker, Title: "Move to a folder", Items: folders, Selected: s.folder,
			Placeholder: "Find a folder…", ConfirmLabel: "Move",
			Note:   "After the move, inherited values come from the new folder.",
			OnPick: func(k string) { s.folder, s.picker = k, false }, OnDismiss: func() { s.picker = false }},
	)
	row.Gap, row.Cross = 12, ui.CrossCenter
	return []ui.Node{
		row,
		ui.Box{Width: 660, Child: m3.Banner{Open: s.banner, Icon: icons.Key,
			Text:    "The system's secret store is unavailable. Passwords are not saved; you will be asked for them when you connect.",
			Actions: []ui.Node{m3.Button{Kind: m3.TextButton, Label: "Got it", OnClick: func() { s.banner = false }}}}},
		ui.Box{Width: 660, Height: 300, BorderWidth: 1, BorderColor: paint.Hex(0x79747E).WithAlpha(0.3), Child: m3.EmptyState{
			Icon: icons.Search, Title: "Nothing found", Text: "Check the search, or connect to the address directly.",
			Action: m3.Button{Kind: m3.Tonal, Label: "Quick connect to admin@10.0.0.5", OnClick: func() {}}}},
		ui.Box{Width: 560, Child: m3.Expandable{Title: "Advanced", Supporting: "Proxy, encoding, keepalive",
			Icon: icons.Tune, Open: s.advanced, OnToggle: func(v bool) { s.advanced = v },
			Child: ui.Column(
				m3.SwitchRow{Headline: "Reconnect when the connection drops", Checked: s.reconnect, OnChange: func(v bool) { s.reconnect = v }},
				m3.SwitchRow{Headline: "Notify when disconnected", Checked: s.notify, OnChange: func(v bool) { s.notify = v }},
			)}},
	}
}
