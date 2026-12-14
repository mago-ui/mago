// Package gallery is the page of every m3 component in its states: the
// gallery application shows it, and the m3 snapshot tests draw it.
package gallery

import (
	"github.com/mago-ui/mago/m3"
	"github.com/mago-ui/mago/m3/icons"
	"github.com/mago-ui/mago/ui"
)

// Components shows the components built so far. Clicks change state
// held in the gallery itself.
type Components struct {
	clicks  int
	starred [4]bool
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

	col := ui.Column(
		section("Кнопки", buttons...),
		section("Кнопки-значки", iconRows...),
		section("Плавающие кнопки", fabs, fabColors),
		section("Значки", ig),
	)
	col.Gap = 28
	return col
}

var kindName = map[m3.ButtonKind]string{
	m3.Filled: "Основная", m3.Tonal: "Тональная", m3.Elevated: "Приподнятая",
	m3.Outlined: "С рамкой", m3.TextButton: "Текстовая",
}
