// Package example is the spike 1.6 demo app written against variant C (Elm).
package example

import (
	"github.com/mago-ui/mago/spikes/api/elm/m3"
	"github.com/mago-ui/mago/spikes/api/elm/ui"
	"github.com/mago-ui/mago/spikes/api/model"
)

var tabs = []m3.Option[model.Tab]{m3.Choice(model.TabTodo, "Задачи"), m3.Choice(model.TabSettings, "Настройки")}

// Model is the whole app state.
type Model struct {
	Tab      model.Tab
	Todo     TodoModel
	Settings SettingsModel
}

type (
	tabSelected model.Tab
	todoMsg     struct{ ui.Msg }
	settingsMsg struct{ ui.Msg }
)

// Program returns the app.
func Program() ui.Program[Model] {
	s := model.DefaultSettings()
	return ui.Program[Model]{
		Model:  Model{Settings: SettingsModel{Saved: s, Edit: s}},
		Update: Update,
		View:   View,
	}
}

// Update routes messages to screens.
func Update(m Model, msg ui.Msg) Model {
	switch msg := msg.(type) {
	case tabSelected:
		m.Tab = model.Tab(msg)
	case todoMsg:
		m.Todo = UpdateTodo(m.Todo, msg.Msg)
	case settingsMsg:
		m.Settings = UpdateSettings(m.Settings, msg.Msg)
	}
	return m
}

// View builds the tree.
func View(m Model) ui.Node {
	var screen ui.Node
	switch m.Tab {
	case model.TabTodo:
		screen = ui.Map(func(x ui.Msg) ui.Msg { return todoMsg{x} },
			func() ui.Node { return ViewTodo(m.Todo) })
	case model.TabSettings:
		screen = ui.Map(func(x ui.Msg) ui.Msg { return settingsMsg{x} },
			func() ui.Node { return ViewSettings(m.Settings) })
	}
	return m3.Column(
		m3.Segmented("Раздел", m.Tab, tabs, func(t model.Tab) ui.Msg { return tabSelected(t) }),
		screen,
	)
}
