// Package example is the spike 1.6 demo app written against variant A (signals).
package example

import (
	"github.com/mago-ui/mago/spikes/api/model"
	"github.com/mago-ui/mago/spikes/api/signals/m3"
	"github.com/mago-ui/mago/spikes/api/signals/ui"
)

var tabs = []m3.Option[model.Tab]{m3.Choice(model.TabTodo, "Задачи"), m3.Choice(model.TabSettings, "Настройки")}

// App is the root: two tabs. State that must survive a tab switch lives here,
// because signals created inside a hidden screen are dropped with it.
func App() ui.Node {
	tab := ui.State(model.TabTodo)
	todos := NewTodos()
	saved := ui.State(model.DefaultSettings())

	return m3.Column(
		m3.Segmented("Раздел", tab, tabs),
		ui.If(func() bool { return tab.Get() == model.TabTodo }, func() ui.Node { return TodoScreen(todos) }),
		ui.If(func() bool { return tab.Get() == model.TabSettings }, func() ui.Node { return SettingsForm(saved) }),
	)
}
