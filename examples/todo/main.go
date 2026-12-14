// Command todo is the spike 1.6 application on the real ui core (variant B
// of ADR 0007): a task list, a settings form and a counter on three tabs.
// State is plain struct fields; after every event the window builds the
// screen again.
package main

import (
	"fmt"
	"log"
	"slices"
	"strings"
	"time"

	"github.com/mago-ui/mago/app"
	"github.com/mago-ui/mago/examples/todo/kit"
	"github.com/mago-ui/mago/examples/todo/model"
	"github.com/mago-ui/mago/ui"
)

func main() {
	if err := app.Run(app.Options{Title: "Mago — задачи", Width: 520, Height: 640, MinWidth: 360, MinHeight: 400}, NewApp()); err != nil {
		log.Fatal(err)
	}
}

// Tabs of the app.
const (
	tabTodo = iota
	tabSettings
	tabCounter
)

var tabs = []kit.Option[int]{kit.Choice(tabTodo, "Задачи"), kit.Choice(tabSettings, "Настройки"), kit.Choice(tabCounter, "Счётчик")}

// App is the root. Screens are fields, so their state survives a tab
// switch without extra work.
type App struct {
	tab      int
	todos    TodoScreen
	settings SettingsForm
	counter  Counter
}

// NewApp creates the app with default settings.
func NewApp() *App {
	a := &App{settings: NewSettingsForm(model.DefaultSettings())}
	a.counter.start()
	return a
}

// Build implements ui.Component.
func (a *App) Build() ui.Node {
	var screen ui.Node
	switch a.tab {
	case tabTodo:
		screen = a.todos.Build()
	case tabSettings:
		screen = a.settings.Build()
	case tabCounter:
		screen = a.counter.Build()
	}
	col := ui.Column(kit.Segmented(&a.tab, tabs), ui.Expanded(screen))
	col.Gap, col.Cross = 16, ui.Stretch
	saved := a.settings.saved
	// The palette follows the saved theme, or the system's: Builder
	// reads the Env at its place in the tree.
	return ui.Builder(func(cx *ui.Ctx) ui.Node {
		p := kit.Light
		if saved.Theme == model.ThemeDark || saved.Theme == model.ThemeSystem && cx.Env().Dark {
			p = kit.Dark
		}
		return kit.Theme(p, float32(saved.FontSize),
			ui.Box{Width: ui.Inf, Height: ui.Inf, Color: p.Surface, Padding: ui.All(16), Child: col})
	})
}

// TodoScreen is the task list. Its zero value is ready to use.
type TodoScreen struct {
	items  []model.Todo
	draft  string
	filter model.Filter
	nextID int
}

var filters = []kit.Option[model.Filter]{kit.Choice(model.All, "Все"), kit.Choice(model.Active, "Активные"), kit.Choice(model.Done, "Готовые")}

func (s *TodoScreen) add() {
	if title := strings.TrimSpace(s.draft); title != "" {
		s.nextID++
		s.items = append(s.items, model.Todo{ID: s.nextID, Title: title})
		s.draft = ""
	}
}

func (s *TodoScreen) remove(id int) {
	s.items = slices.DeleteFunc(s.items, func(t model.Todo) bool { return t.ID == id })
}

func (s *TodoScreen) clearDone() {
	s.items = slices.DeleteFunc(s.items, func(t model.Todo) bool { return t.Done })
}

// Build implements ui.Component.
func (s *TodoScreen) Build() ui.Node {
	var shown []*model.Todo
	for i := range s.items {
		if it := &s.items[i]; s.filter.Match(*it) {
			shown = append(shown, it)
		}
	}
	// A virtual list: only the rows in view are built.
	list := ui.List{Count: len(shown), Key: func(i int) any { return shown[i].ID }, Item: func(i int) ui.Node {
		it := shown[i]
		row := ui.Row(
			ui.Expanded(kit.Checkbox(it.Title, &it.Done)),
			kit.IconButton("✕", "Удалить «"+it.Title+"»", func() { s.remove(it.ID) }),
		)
		row.Cross = ui.CrossCenter
		return ui.Describe(ui.Semantics{Role: ui.RoleListItem}, row)
	}}

	add := ui.Row(
		ui.Expanded(kit.TextField("Новая задача", &s.draft, kit.OnSubmit(s.add))),
		kit.FilledButton("Добавить", s.add, kit.Disabled(strings.TrimSpace(s.draft) == "")),
	)
	add.Gap, add.Cross = 8, ui.CrossEnd

	footer := ui.Row(
		ui.Expanded(kit.Text(fmt.Sprintf("Осталось: %d", model.Left(s.items)))),
		ui.If(model.AnyDone(s.items), kit.TextButton("Очистить готовые", s.clearDone)),
	)
	footer.Cross = ui.CrossCenter

	col := ui.Column(add, kit.Segmented(&s.filter, filters), ui.Expanded(list), footer)
	col.Gap, col.Cross = 12, ui.Stretch
	return col
}

// SettingsForm edits a copy of the saved settings.
type SettingsForm struct {
	saved, edit model.Settings
}

var themes = []kit.Option[model.Theme]{
	kit.Choice(model.ThemeSystem, "Системная"), kit.Choice(model.ThemeLight, "Светлая"), kit.Choice(model.ThemeDark, "Тёмная"),
}

// NewSettingsForm starts editing s.
func NewSettingsForm(s model.Settings) SettingsForm { return SettingsForm{saved: s, edit: s} }

// Build implements ui.Component.
func (f *SettingsForm) Build() ui.Node {
	e := &f.edit
	dirty := f.edit != f.saved

	buttons := ui.Row(
		kit.FilledButton("Сохранить", func() { f.saved = f.edit }, kit.Disabled(!dirty || !e.Valid())),
		kit.TextButton("Сбросить", func() { f.edit = f.saved }, kit.Disabled(!dirty)),
	)
	buttons.Gap = 8
	col := ui.Column(
		kit.TextField("Имя", &e.Name, kit.Error(model.ValidateName(e.Name))),
		kit.Segmented(&e.Theme, themes),
		kit.Switch("Уведомления на почту", &e.Notify),
		ui.If(e.Notify, kit.TextField("Email", &e.Email, kit.Error(model.ValidateEmail(e.Email)))),
		kit.Slider("Размер шрифта", &e.FontSize, 12, 20),
		buttons,
		kit.Text(model.Status(dirty)),
	)
	col.Gap, col.Cross = 16, ui.Stretch
	return ui.Scroll{Child: col}
}

// Counter counts clicks, and seconds in the background: a goroutine
// changes a State, which rebuilds the screen.
type Counter struct {
	n       int
	seconds ui.State[int]
}

func (c *Counter) start() {
	go func() {
		for range time.Tick(time.Second) {
			c.seconds.Change(func(n int) int { return n + 1 })
		}
	}()
}

// Build implements ui.Component.
func (c *Counter) Build() ui.Node {
	col := ui.Column(
		kit.Heading(fmt.Sprintf("Нажато %d раз", c.n)),
		kit.FilledButton("Ещё", func() { c.n++ }),
		kit.Text(fmt.Sprintf("Приложение работает %d с", c.seconds.Get())),
	)
	col.Gap, col.Cross = 16, ui.CrossCenter
	return ui.Centered(col)
}
