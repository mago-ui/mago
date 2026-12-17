package gallery

import (
	"github.com/mago-ui/mago/m3"
	"github.com/mago-ui/mago/m3/icons"
	"github.com/mago-ui/mago/ui"
	"github.com/mago-ui/mago/ui/key"
)

// overlays shows the components that open over the window.
func (g *Components) overlays() []ui.Node {
	act := func(name string) func() { return func() { g.lastAction = name } }
	menuItems := []m3.MenuItem{
		{Label: "Подключиться", Icon: icons.PlayArrow, Keys: ui.Shortcut{Key: key.Enter}, OnClick: act("подключиться")},
		{Label: "Копировать адрес", Icon: icons.ContentCopy, Keys: ui.Shortcut{Command: ui.CommandCopy}, OnClick: act("копировать")},
		{Label: "Переместить…", Icon: icons.DriveFileMove, Keys: moveKeys, OnClick: func() { g.prefs.picker = true }},
		{Label: "Удалить", Icon: icons.Delete, Divider: true, OnClick: func() { g.dialog = true }},
		{Label: "Экспорт", Icon: icons.Download, Disabled: true},
	}
	row := func(kids ...ui.Node) ui.Node {
		r := ui.Row(kids...)
		r.Gap, r.Cross = 12, ui.CrossCenter
		return r
	}
	return []ui.Node{
		row(
			m3.Button{Kind: m3.Tonal, Label: "Диалог", OnClick: func() { g.dialog = true }},
			m3.Button{Kind: m3.Tonal, Label: "Нижний лист", OnClick: func() { g.sheet = true }},
			m3.Button{Kind: m3.Tonal, Label: "Snackbar", OnClick: func() { g.snack = true }},
			m3.Menu{Open: g.menu, Items: menuItems, OnDismiss: func() { g.menu = false },
				Anchor: m3.Tooltip{Text: "Ещё", Child: m3.IconButton{Icon: icons.MoreVert, Label: "Ещё",
					OnClick: func() { g.menu = !g.menu }}}},
			m3.Tooltip{Text: "Синхронизировать библиотеку", Child: m3.IconButton{Icon: icons.Sync, Label: "Синхронизировать",
				OnClick: act("синхронизировать")}},
			m3.RichTooltip{Subhead: "Связка ключей", Text: "Пароли хранятся в системном хранилище и не попадают в файлы конфигурации.",
				Actions: []ui.Node{m3.Button{Kind: m3.TextButton, Label: "Подробнее", OnClick: act("подробнее")}},
				Child:   m3.IconButton{Icon: icons.Info, Label: "О хранении паролей", OnClick: act("о хранении")}},
			m3.Button{Kind: m3.Tonal, Label: "Боковой лист", OnClick: func() { g.sideSheet = true }},
			// They take no room; in the row their gaps do not show.
			m3.Dialog{Open: g.dialog, Icon: icons.Delete, Headline: "Удалить подключение?",
				Text:      "web-01 и его настройки будут удалены. Пароли останутся в связке ключей.",
				OnDismiss: func() { g.dialog = false },
				Actions: []ui.Node{
					m3.Button{Kind: m3.TextButton, Label: "Отмена", OnClick: func() { g.dialog = false }},
					m3.Button{Kind: m3.TextButton, Label: "Удалить", OnClick: func() { g.dialog, g.lastAction = false, "удалить" }},
				}},
			m3.BottomSheet{Open: g.sheet, Label: "Поделиться", OnDismiss: func() { g.sheet = false },
				Content: m3.List{Items: []ui.Node{
					m3.ListItem{Headline: "Копировать ссылку", Leading: icons.Link, OnClick: func() { g.sheet = false }},
					m3.ListItem{Headline: "Отправить по почте", Leading: icons.Mail, OnClick: func() { g.sheet = false }},
				}}},
			m3.ModalSideSheet{Open: g.sideSheet, OnDismiss: func() { g.sideSheet = false },
				Sheet: m3.SideSheet{Title: "Фильтры", Content: m3.Text{Text: "Протоколы, папки и метки для списка подключений."},
					Actions: []ui.Node{
						m3.Button{Label: "Применить", OnClick: func() { g.sideSheet = false }},
						m3.Button{Kind: m3.Outlined, Label: "Сбросить", OnClick: act("сбросить")},
					}}},
			m3.Snackbar{Open: g.snack, Text: "Подключение удалено", Action: "Отменить", ShowClose: true,
				OnAction: act("отменить"), OnClose: func() { g.snack = false }},
		),
		m3.ContextMenu{Items: menuItems, Child: m3.Card{Kind: m3.OutlinedCard, Padding: ui.All(16),
			Child: m3.Text{Text: "Щёлкните правой кнопкой или нажмите клавишу меню: " + orDash(g.lastAction)}}},
	}
}

func orDash(s string) string {
	if s == "" {
		return "—"
	}
	return s
}
