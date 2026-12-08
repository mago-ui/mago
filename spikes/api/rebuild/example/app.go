// Package example is the spike 1.6 demo app written against variant B (rebuild).
package example

import (
	"github.com/mago-ui/mago/spikes/api/model"
	"github.com/mago-ui/mago/spikes/api/rebuild/m3"
	"github.com/mago-ui/mago/spikes/api/rebuild/ui"
)

var tabs = []m3.Option[model.Tab]{m3.Choice(model.TabTodo, "Задачи"), m3.Choice(model.TabSettings, "Настройки")}

// App is the root: two tabs. Screens are fields, so their state survives a
// tab switch without extra work.
type App struct {
	tab      model.Tab
	todos    TodoScreen
	settings SettingsForm
}

// NewApp creates the app with default settings.
func NewApp() *App {
	return &App{settings: NewSettingsForm(model.DefaultSettings())}
}

// Build implements ui.Component.
func (a *App) Build() ui.Node {
	var screen ui.Node
	switch a.tab {
	case model.TabTodo:
		screen = a.todos.Build()
	case model.TabSettings:
		screen = a.settings.Build()
	}
	return m3.Column(
		m3.Segmented("Раздел", &a.tab, tabs),
		screen,
	)
}
