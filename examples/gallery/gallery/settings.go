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
	return &settingsState{banner: true, scheme: "light", theme: "indigo", folder: "msk", keepAlive: 30, reconnect: true}
}

func (s *settingsState) pages() []m3.SettingsPage {
	schemes := []m3.Option[string]{{Value: "light", Label: "Светлая"}, {Value: "dark", Label: "Тёмная"}, {Value: "system", Label: "Как в системе"}}
	themeRow := func(key, title, sub string) m3.SettingsRow {
		return m3.SettingsRow{Title: title, Keywords: sub, Row: m3.ListItem{Headline: title, Supporting: sub,
			LeadingContent: m3.Radio{Selected: s.theme == key, OnSelect: func() { s.theme = key }},
			OnClick:        func() { s.theme = key }}}
	}
	return []m3.SettingsPage{
		{Title: "Внешний вид", Icon: icons.Palette, Groups: []m3.SettingsGroup{
			{Title: "Цвет", Rows: []m3.SettingsRow{{Title: "Цветовая схема", Keywords: "тёмная светлая", Row: m3.SelectRow[string]{
				Headline: "Цветовая схема", Value: s.scheme, Options: schemes, OnChange: func(v string) { s.scheme = v }}}}},
			{Title: "Тема", Description: "Тема меняет цвета интерфейса и цвета типов папок; каждая тема проверена на контраст.",
				Rows: []m3.SettingsRow{
					themeRow("indigo", "Indigo", "Сдержанная, индиго-акцент"),
					themeRow("graphite", "Graphite", "Нейтральная серая, оранжевый акцент"),
					themeRow("contrast", "Высокий контраст", "Контраст текста не ниже 7:1"),
				}},
		}},
		{Title: "Подключения", Icon: icons.Lan, Groups: []m3.SettingsGroup{
			{Title: "Сеансы", Rows: []m3.SettingsRow{
				{Title: "Переподключаться при обрыве", Row: m3.SwitchRow{Headline: "Переподключаться при обрыве",
					Checked: s.reconnect, OnChange: func(v bool) { s.reconnect = v }}},
				{Title: "Keepalive", Keywords: "интервал секунды", Row: m3.ListItem{Headline: "Keepalive, с",
					Trailing: m3.Stepper{Label: "Keepalive", Value: s.keepAlive, Min: 0, Max: 600, Step: 5,
						OnChange: func(v float64) { s.keepAlive = v }}}},
			}},
		}},
		{Title: "Уведомления", Icon: icons.Notifications, Groups: []m3.SettingsGroup{
			{Title: "Уведомления", Rows: []m3.SettingsRow{{Title: "Сообщать о разрыве", Row: m3.SwitchRow{
				Headline: "Сообщать о разрыве", Checked: s.notify, OnChange: func(v bool) { s.notify = v }}}}},
		}},
	}
}

var folders = []m3.PickItem[string]{
	{Key: "clients", Title: "Клиенты", Detail: "Корень библиотеки", Icon: icons.Folder},
	{Key: "romashka", Title: "ООО «Ромашка»", Detail: "Клиенты", Icon: icons.Work, IconColor: paint.Hex(0xB26A00)},
	{Key: "msk", Title: "Москва, ЦОД-1", Detail: "Клиенты › ООО «Ромашка»", Icon: icons.LocationOn, IconColor: paint.Hex(0x2E7D32)},
	{Key: "db-01", Title: "db-01", Detail: "Клиенты › ООО «Ромашка» › Москва, ЦОД-1 › romashka.local", Icon: icons.Storage, IconColor: paint.Hex(0x6A1B9A)},
	{Key: "vector", Title: "АО «Вектор»", Detail: "Клиенты", Icon: icons.Work, IconColor: paint.Hex(0xB26A00)},
	{Key: "vector.corp", Title: "vector.corp", Detail: "Клиенты › АО «Вектор»", Icon: icons.Lan, IconColor: paint.Hex(0x1565C0)},
	{Key: "infra", Title: "Инфраструктура", Detail: "Корень библиотеки", Icon: icons.Folder},
	{Key: "archive", Title: "Архив", Detail: "Только для чтения", Icon: icons.Lock, Disabled: true},
}

// settingsSection shows group 11 of the plan.
func (s *settingsState) section() []ui.Node {
	row := ui.Row(
		m3.Button{Kind: m3.Tonal, Label: "Параметры", Icon: icons.Settings, OnClick: func() { s.settings = true }},
		m3.Button{Kind: m3.Tonal, Label: "Переместить в папку", Icon: icons.DriveFileMove, OnClick: func() { s.picker = true }},
		m3.Button{Kind: m3.Tonal, Label: "Баннер", OnClick: func() { s.banner = !s.banner }},
		// They take no room; in the row their gaps do not show.
		m3.SettingsDialog{Open: s.settings, Title: "Параметры", Pages: s.pages(), OnDismiss: func() { s.settings = false }},
		m3.PickerDialog[string]{Open: s.picker, Title: "Переместить в папку", Items: folders, Selected: s.folder,
			Placeholder: "Найти папку…", ConfirmLabel: "Переместить",
			Note:   "После перемещения унаследованные значения возьмутся из новой папки.",
			OnPick: func(k string) { s.folder, s.picker = k, false }, OnDismiss: func() { s.picker = false }},
	)
	row.Gap, row.Cross = 12, ui.CrossCenter
	return []ui.Node{
		row,
		ui.Box{Width: 660, Child: m3.Banner{Open: s.banner, Icon: icons.Key,
			Text:    "Системное хранилище секретов недоступно. Пароли не сохраняются и будут запрошены при подключении.",
			Actions: []ui.Node{m3.Button{Kind: m3.TextButton, Label: "Понятно", OnClick: func() { s.banner = false }}}}},
		ui.Box{Width: 660, Height: 300, BorderWidth: 1, BorderColor: paint.Hex(0x79747E).WithAlpha(0.3), Child: m3.EmptyState{
			Icon: icons.Search, Title: "Ничего не найдено", Text: "Проверьте запрос или подключитесь к адресу напрямую.",
			Action: m3.Button{Kind: m3.Tonal, Label: "Быстрое подключение к «admin@10.0.0.5»", OnClick: func() {}}}},
		ui.Box{Width: 560, Child: m3.Expandable{Title: "Дополнительно", Supporting: "Прокси, кодировка, keepalive",
			Icon: icons.Tune, Open: s.advanced, OnToggle: func(v bool) { s.advanced = v },
			Child: ui.Column(
				m3.SwitchRow{Headline: "Переподключаться при обрыве", Checked: s.reconnect, OnChange: func(v bool) { s.reconnect = v }},
				m3.SwitchRow{Headline: "Сообщать о разрыве", Checked: s.notify, OnChange: func(v bool) { s.notify = v }},
			)}},
	}
}
