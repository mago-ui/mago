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
	g.saveLogin, g.files = true, [2]bool{true, false}
	g.proto, g.wifi = "ssh", true
	g.volume, g.quality = 0.4, 6
	g.query, g.view, g.sortBy, g.theme = "srv", "list", "name", "system"
	g.sessions, g.sshPort, g.hostName, g.autoConnect = 2, 22, "srv-01", true
	g.rowPort, g.rowSecret = "2222", "hunter2"
	g.nav.sessions = []string{"web-01", "db-01", "nas"}
	g.filters = [3]bool{true, false, false}
	g.tags = []string{"прод", "база данных", "москва"}
	g.showLib, g.libWidth = true, 200
	g.lib = newLibrary()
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
			m3.Button{Kind: k, Label: "Со значком", Icon: icons.Add, OnClick: click},
			m3.Button{Kind: k, Label: "Недоступна", Disabled: true},
		))
	}
	buttons = append(buttons, row(
		m3.Button{Label: "Удалить", Icon: icons.Delete, Destructive: true, OnClick: click},
		m3.Button{Kind: m3.Tonal, Label: "Удалить", Destructive: true, OnClick: click},
		m3.Button{Kind: m3.Outlined, Label: "Удалить", Destructive: true, OnClick: click},
		m3.Button{Kind: m3.TextButton, Label: "Удалить", Destructive: true, OnClick: click},
	))

	var iconRows []ui.Node
	for i, k := range []m3.IconButtonKind{m3.Standard, m3.FilledIcon, m3.TonalIcon, m3.OutlinedIcon} {
		iconRows = append(iconRows, row(
			m3.IconButton{Kind: k, Icon: icons.Settings, Label: "Настройки", OnClick: click},
			m3.IconButton{Kind: k, Icon: icons.Star, Label: "Избранное", Toggle: true, Selected: g.starred[i],
				OnClick: func() { g.starred[i] = !g.starred[i] }},
			m3.IconButton{Kind: k, Icon: icons.Star, Label: "Избранное", Toggle: true, Selected: !g.starred[i],
				OnClick: func() { g.starred[i] = !g.starred[i] }},
			m3.IconButton{Kind: k, Icon: icons.Delete, Label: "Удалить", Disabled: true},
		))
	}

	fabs := row(
		m3.FAB{Icon: icons.Edit, Label: "Изменить", Size: m3.FABSmall, OnClick: click},
		m3.FAB{Icon: icons.Edit, Label: "Изменить", OnClick: click},
		m3.FAB{Icon: icons.Edit, Label: "Изменить", Size: m3.FABLarge, OnClick: click},
		m3.FAB{Icon: icons.Add, Text: "Новое подключение", Color: m3.FABSurface, OnClick: click},
	)
	fabColors := row(
		m3.FAB{Icon: icons.Terminal, Label: "Терминал", Color: m3.FABSecondary, OnClick: click},
		m3.FAB{Icon: icons.DesktopWindows, Label: "Рабочий стол", Color: m3.FABTertiary, OnClick: click},
		m3.FAB{Icon: icons.Dns, Label: "Сервер", Color: m3.FABSurface, Lowered: true, OnClick: click},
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
		portErr = "Число от 1 до 65535"
	}
	fields := []ui.Node{
		row(
			m3.TextField{Label: "Адрес", Value: &g.host, Leading: icons.Dns, Supporting: "Имя или IP-адрес"},
			m3.TextField{Kind: m3.OutlinedField, Label: "Порт", Value: &g.port, Input: ui.InputNumber, Error: portErr},
		),
		row(
			m3.TextField{Placeholder: "Поиск", Value: &g.search, Leading: icons.Search,
				Trailing: icons.Close, TrailingLabel: "Очистить", OnTrailing: func() { g.search = "" }},
			m3.TextField{Kind: m3.OutlinedField, Label: "Пользователь", Value: &g.user, Disabled: true},
		),
	}

	mixed := g.files[0] != g.files[1]
	checks := row(
		m3.Checkbox{Label: "Запомнить", Checked: g.saveLogin, OnChange: func(v bool) { g.saveLogin = v }},
		m3.Checkbox{Label: "Все файлы", Checked: g.files[0] && g.files[1], Indeterminate: mixed,
			OnChange: func(v bool) { g.files = [2]bool{v, v} }},
		m3.Checkbox{Label: "Условия", Checked: g.notify, Error: !g.notify, OnChange: func(v bool) { g.notify = v }},
		m3.Checkbox{Label: "Недоступен", Checked: true, Disabled: true},
	)
	radios := m3.RadioGroup[string]{Label: "Протокол", Value: g.proto, OnChange: func(v string) { g.proto = v },
		Options: []m3.RadioOption[string]{{Value: "ssh", Label: "SSH"}, {Value: "rdp", Label: "RDP"},
			{Value: "vnc", Label: "VNC"}, {Value: "telnet", Label: "Telnet", Disabled: true}}}
	switches := ui.Column(
		m3.Switch{Label: "Wi-Fi", Checked: g.wifi, OnChange: func(v bool) { g.wifi = v }},
		m3.Switch{Label: "VPN", Icons: true, Checked: g.vpn, OnChange: func(v bool) { g.vpn = v }},
		m3.Switch{Label: "Недоступен", Checked: true, Disabled: true},
	)
	switches.Cross = ui.CrossEnd
	selection := ui.Row(radios, switches)
	selection.Gap = 48

	slider := func(s m3.Slider) ui.Node { return ui.Box{Width: 420, Child: s} }
	sliders := []ui.Node{
		slider(m3.Slider{Label: "Громкость", Value: g.volume, OnChange: func(v float64) { g.volume = v }}),
		slider(m3.Slider{Label: "Качество", Value: g.quality, Min: 0, Max: 10, Step: 1,
			OnChange: func(v float64) { g.quality = v }}),
		slider(m3.Slider{Label: "Недоступен", Value: 0.7, Disabled: true}),
	}

	views := m3.SegmentedButton[string]{Label: "Вид", Value: g.view, OnChange: func(v string) { g.view = v },
		Segments: []m3.Segment[string]{{Value: "list", Label: "Список"}, {Value: "grid", Label: "Плитка"},
			{Value: "tree", Label: "Дерево", Icon: icons.SubdirectoryArrowRight}}}
	sorts := []m3.Option[string]{{Value: "name", Label: "По имени"}, {Value: "date", Label: "По дате"},
		{Value: "type", Label: "По типу"}, {Value: "size", Label: "По размеру", Disabled: true}}
	pickers := []ui.Node{
		m3.SearchField{Value: &g.query, Placeholder: "Поиск подключений", Width: 420},
		row(views, m3.SegmentedButton[string]{Label: "Тема", Value: g.theme, Disabled: true,
			Segments: []m3.Segment[string]{{Value: "light", Label: "Светлая"}, {Value: "system", Label: "Как в системе"}}}),
		row(
			m3.Dropdown[string]{Label: "Сортировка", Value: g.sortBy, Options: sorts, OnChange: func(v string) { g.sortBy = v }},
			m3.Dropdown[string]{Kind: m3.OutlinedField, Label: "Сортировка", Value: g.sortBy, Options: sorts,
				OnChange: func(v string) { g.sortBy = v }, Supporting: "Порядок в библиотеке"},
		),
		row(
			m3.Stepper{Label: "Сеансов", Value: g.sessions, Min: 1, Max: 8, OnChange: func(v float64) { g.sessions = v }},
			m3.Stepper{Label: "Порт", Value: g.sshPort, Min: 1, Max: 65535, OnChange: func(v float64) { g.sshPort = v }},
			m3.Stepper{Label: "Недоступен", Value: 3, Disabled: true},
		),
	}
	rows := ui.Box{Width: 560, Child: ui.Column(
		m3.EditRow{Headline: "Имя хоста", Leading: icons.Dns, Value: g.hostName, Placeholder: "Не задано",
			OnChange: func(v string) { g.hostName = v },
			Validate: func(v string) string {
				if v == "" {
					return "Имя не может быть пустым"
				}
				return ""
			}},
		m3.EditRow{Headline: "Порт", Leading: icons.Lan, Value: g.rowPort, Placeholder: "22 — из папки «Клиенты»",
			OnChange: func(v string) { g.rowPort = v },
			Action:   icons.Undo, ActionLabel: "Взять из папки", OnAction: func() { g.rowPort = "" }},
		m3.EditRow{Headline: "Пароль", Leading: icons.Key, Value: g.rowSecret, Password: true,
			OnChange: func(v string) { g.rowSecret = v }},
		m3.SwitchRow{Headline: "Подключаться при запуске", Supporting: "Открывать сеанс при запуске приложения",
			Leading: icons.PlayArrow, Checked: g.autoConnect, OnChange: func(v bool) { g.autoConnect = v }},
		m3.SelectRow[string]{Headline: "Сортировка", Leading: icons.Sort, Value: g.sortBy, Options: sorts,
			OnChange: func(v string) { g.sortBy = v }},
		m3.ActionRow{Headline: "Ключ в связке", Supporting: "Пароль хранится в системной связке ключей",
			Leading: icons.Key, Action: "Удалить", OnAction: click},
		m3.ListItem{Headline: "Журнал подключений", Leading: icons.History, OnClick: click,
			Trailing: m3.Icon{Icon: icons.ChevronRight}},
		m3.SwitchRow{Headline: "Недоступно", Leading: icons.Lock, Checked: true, Disabled: true},
	)}

	card := func(kind m3.CardKind, title, body string, onClick func()) ui.Node {
		col := ui.Column(m3.Text{Text: title, Style: m3.TitleMedium}, m3.Text{Text: body, Style: m3.BodyMedium})
		col.Gap = 4
		return ui.Box{Width: 210, Child: m3.Card{Kind: kind, Padding: ui.All(16), OnClick: onClick, Child: col}}
	}
	cards := row(
		card(m3.ElevatedCard, "srv-01", "Приподнятая карточка, нажимается", func() { g.opened++ }),
		card(m3.FilledCard, "db-02", "Залитая карточка", nil),
		card(m3.OutlinedCard, "web-03", "Карточка с рамкой", nil),
	)
	hosts := []string{"srv-01", "db-02", "web-03"}
	var hostItems []ui.Node
	for i, h := range hosts {
		hostItems = append(hostItems, m3.ListItem{Headline: h, Supporting: "SSH · root", Leading: icons.Dns,
			Selected: g.selectedHost == i, OnClick: func() { g.selectedHost = i }})
	}
	lists := []ui.Node{
		ui.Box{Width: 560, Child: m3.List{Label: "Подключения", Dividers: true, Items: append(hostItems,
			m3.ListItem{Overline: "Последний сеанс", Headline: "Вчера, 18:40",
				Supporting: "Сеанс длился два часа и закрылся без ошибок; журнал хранится неделю", Leading: icons.History},
			m3.ListItem{Headline: "Закреплено в боковой панели", LeadingContent: m3.Checkbox{Checked: g.pinned,
				OnChange: func(v bool) { g.pinned = v }}, Trailing: m3.Text{Text: "3", Style: m3.LabelSmall}},
		)}},
		row(m3.Text{Text: "Слева"}, ui.Box{Height: 24, Child: m3.Divider{Vertical: true}}, m3.Text{Text: "Справа"}),
	}

	filterNames := []string{"SSH", "RDP", "VNC"}
	var chips []ui.Node
	chips = append(chips,
		m3.AssistChip{Label: "Открыть терминал", Icon: icons.Terminal, OnClick: click},
		m3.AssistChip{Label: "Поделиться", Icon: icons.Share, Elevated: true, OnClick: click},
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
	tagChips = append(tagChips, m3.InputChip{Label: "архив", Disabled: true, OnRemove: func() {}})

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
				{Key: "library", Label: "Библиотека", Width: g.libWidth, MinWidth: 160, MaxWidth: 320,
					Color: c.SurfaceContainerLow, Open: g.showLib,
					Child: column(m3.TitleBar{Title: "Библиотека"}, m3.List{Items: libRows})},
				{Key: "content", Label: "Содержимое", MinWidth: 240, Child: column(
					m3.TitleBar{Title: "srv-01",
						Start: []ui.Node{m3.IconButton{Icon: icons.DockToLeft, Label: "Библиотека", Toggle: true,
							Selected: g.showLib, OnClick: func() { g.showLib = !g.showLib }}},
						End: []ui.Node{m3.IconButton{Icon: icons.DockToRight, Label: "Свойства", Toggle: true,
							Selected: g.showProps, OnClick: func() { g.showProps = !g.showProps }}}},
					ui.Pad(ui.All(16), m3.Text{Text: "Перетащите разделитель, чтобы изменить ширину библиотеки. " +
						"Свойства не помещаются рядом и открываются поверх."}),
				)},
				{Key: "props", Label: "Свойства", Width: 220, MinWidth: 180, Color: c.SurfaceContainerLow, Open: g.showProps,
					Child: column(m3.TitleBar{Title: "Подключение"},
						m3.SwitchRow{Headline: "Автоподключение", Checked: g.autoConnect, OnChange: func(v bool) { g.autoConnect = v }})},
			},
		}}
	})

	col := ui.Column(
		section("Кнопки", buttons...),
		section("Кнопки-значки", iconRows...),
		section("Плавающие кнопки", fabs, fabColors),
		section("Значки", ig),
		section("Поля ввода", fields...),
		section("Флажки, радиокнопки и переключатели", checks, selection),
		section("Ползунки", sliders...),
		section("Поиск, сегменты, выбор и счётчики", pickers...),
		section("Строки списка", rows),
		section("Карточки", cards),
		section("Списки и разделители", lists...),
		section("Чипы", m3.ChipSet{Label: "Действия и фильтры", Chips: chips},
			m3.ChipSet{Label: "Метки", Chips: tagChips}),
		section("Панели окна", panes),
		section("Дерево", treeSection(g.lib)),
		section("Диалоги, листы, меню и подсказки", g.overlays()...),
		section("Индикаторы и бейджи", g.progress()...),
		section("Параметры, выбор, баннер, пустое состояние", g.prefs.section()...),
		section("Палитра команд", g.paletteSection()...),
		section("Удалённый экран и терминал", g.remote.section()...),
		section("Перетаскивание между приложениями", g.dndSection()...),
		section("Навигация, вкладки и верхние панели", g.nav.section()...),
		section("Текст с разметкой", g.richText()...),
	)
	col.Gap = 28
	return col
}

var kindName = map[m3.ButtonKind]string{
	m3.Filled: "Основная", m3.Tonal: "Тональная", m3.Elevated: "Приподнятая",
	m3.Outlined: "С рамкой", m3.TextButton: "Текстовая",
}

// removeTag removes a tag and records the removal: Ctrl+Z (⌘Z) outside
// the fields brings it back.
func (g *Components) removeTag(i int, tag string) {
	g.history.Do(ui.Edit{Label: "Удаление метки «" + tag + "»",
		Redo: func() { g.tags = slices.Delete(g.tags, i, i+1) },
		Undo: func() { g.tags = slices.Insert(g.tags, i, tag) }})
}
