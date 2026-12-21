// Command todo is a small complete application on the m3 components: a
// list of tasks with undo, a settings form with checks, and a counter
// that a goroutine changes. docs/guide.md builds it step by step.
package main

import (
	"fmt"
	"log"
	"slices"
	"strings"
	"time"

	"github.com/mago-ui/mago/app"
	"github.com/mago-ui/mago/examples/todo/model"
	"github.com/mago-ui/mago/m3"
	"github.com/mago-ui/mago/m3/icons"
	"github.com/mago-ui/mago/paint"
	"github.com/mago-ui/mago/theme"
	"github.com/mago-ui/mago/ui"
)

func main() {
	o := app.Options{Title: "Tasks", Width: 520, Height: 680, MinWidth: 360, MinHeight: 480, Language: "en"}
	a := NewApp()
	a.counter.start()
	if err := app.Run(o, a); err != nil {
		log.Fatal(err)
	}
}

// Tabs of the application.
const (
	tabTasks = iota
	tabSettings
	tabCounter
)

// App is the root component. Its screens are fields, so they keep their
// state while another tab shows.
type App struct {
	tab      int
	tasks    Tasks
	settings Settings
	counter  Counter
}

// NewApp makes the application with its first tasks and settings.
func NewApp() *App {
	a := &App{settings: Settings{saved: model.DefaultSettings(), edit: model.DefaultSettings()}}
	for _, title := range []string{"Buy milk", "Greet the neighbors: 你好", "Learn for the trip: こんにちは"} {
		a.tasks.append(title)
	}
	return a
}

// Build implements ui.Component: it describes the window from the
// fields, and runs again after every event.
func (a *App) Build() ui.Node {
	// Under mago run these live through the restarts after an edit.
	ui.Keep("tab", &a.tab)
	ui.Keep("tasks", &a.tasks.Items)

	return ui.Builder(func(cx *ui.Ctx) ui.Node {
		// The settings being edited show at once, as a preview.
		return theme.Animated(look(a.settings.edit, cx.Env()), ui.Builder(a.window))
	})
}

func (a *App) window(cx *ui.Ctx) ui.Node {
	var screen ui.Node
	switch a.tab {
	case tabTasks:
		screen = a.tasks.Build()
	case tabSettings:
		screen = a.settings.Build()
	case tabCounter:
		screen = a.counter.Build()
	}
	tabs := m3.Tabs{Label: "Screens", Selected: a.tab, OnSelect: func(i int) { a.tab = i }, Tabs: []m3.Tab{
		{Label: "Tasks", Icon: icons.Check, Badge: m3.Badge{Count: model.Left(a.tasks.Items)}},
		{Label: "Settings", Icon: icons.Settings},
		{Label: "Counter", Icon: icons.Add},
	}}
	col := ui.Column(tabs, ui.Expanded(ui.Pad(ui.All(16), screen)))
	col.Cross = ui.Stretch
	page := ui.Box{Width: ui.Inf, Height: ui.Inf, Color: theme.Of(cx).Colors.Surface, Child: col}
	// Ctrl+Z (⌘Z on macOS) anywhere but in a text field with text to undo.
	return ui.Shortcuts{Keys: a.tasks.history.Shortcuts(), Child: page}
}

// Tasks is the list of tasks. Its zero value is ready to use.
type Tasks struct {
	Items   []model.Todo
	draft   string
	filter  model.Filter
	history ui.History
	lastID  int
	message string // what the snackbar says; "" hides it
}

func (s *Tasks) append(title string) {
	for _, t := range s.Items {
		s.lastID = max(s.lastID, t.ID)
	}
	s.lastID++
	s.Items = append(s.Items, model.Todo{ID: s.lastID, Title: title})
}

func (s *Tasks) add() {
	if title := strings.TrimSpace(s.draft); title != "" {
		s.append(title)
		s.draft = ""
	}
}

// drop deletes the tasks that match, as a step of the history. Undo puts
// back only them: what changed since stays.
func (s *Tasks) drop(what string, match func(model.Todo) bool) {
	type place struct {
		index int
		todo  model.Todo
	}
	var gone []place
	for i, t := range s.Items {
		if match(t) {
			gone = append(gone, place{i, t})
		}
	}
	s.history.Do(ui.Edit{Label: what,
		Redo: func() {
			s.Items = slices.DeleteFunc(s.Items, func(t model.Todo) bool {
				return slices.ContainsFunc(gone, func(p place) bool { return p.todo.ID == t.ID })
			})
		},
		Undo: func() {
			for _, p := range gone {
				s.Items = slices.Insert(s.Items, min(p.index, len(s.Items)), p.todo)
			}
			s.message = ""
		}})
	s.message = what
}

func (s *Tasks) remove(t model.Todo) {
	s.drop("Deleted “"+t.Title+"”", func(x model.Todo) bool { return x.ID == t.ID })
}

func (s *Tasks) clearDone() {
	s.drop("Cleared the finished tasks", func(x model.Todo) bool { return x.Done })
}

// Build shows the screen.
func (s *Tasks) Build() ui.Node {
	add := ui.Row(
		ui.Expanded(m3.TextField{Label: "New task", Value: &s.draft, OnSubmit: s.add}),
		m3.Button{Label: "Add", Icon: icons.Add, OnClick: s.add, Disabled: strings.TrimSpace(s.draft) == ""},
	)
	add.Gap, add.Cross = 12, ui.CrossCenter

	filter := m3.SegmentedButton[model.Filter]{Label: "Show", Value: s.filter, OnChange: func(f model.Filter) { s.filter = f },
		Segments: []m3.Segment[model.Filter]{{Value: model.All, Label: "All"}, {Value: model.Active, Label: "Active"}, {Value: model.Done, Label: "Done"}}}

	footer := ui.Row(
		ui.Expanded(m3.Text{Text: fmt.Sprintf("%d left", model.Left(s.Items)), Style: m3.BodyMedium}),
		m3.Button{Kind: m3.TextButton, Label: "Clear done", OnClick: s.clearDone, Disabled: !model.AnyDone(s.Items)},
	)
	footer.Cross = ui.CrossCenter

	col := ui.Column(add, filter, ui.Expanded(s.list()), footer,
		m3.Snackbar{Open: s.message != "", Text: s.message, Action: "Undo",
			OnAction: func() { s.history.Undo() }, OnClose: func() { s.message = "" }})
	col.Gap, col.Cross = 16, ui.Stretch
	return col
}

func (s *Tasks) list() ui.Node {
	var shown []*model.Todo
	for i := range s.Items {
		if t := &s.Items[i]; s.filter.Match(*t) {
			shown = append(shown, t)
		}
	}
	if len(shown) == 0 {
		return m3.EmptyState{Icon: icons.Check, Title: "Nothing here", Text: "Add a task above, or show the others."}
	}
	// Only the rows in view are built. The key keeps a row's focus and
	// animations with its task when others come and go.
	return m3.LazyList{Label: "Tasks", Count: len(shown), Key: func(i int) any { return shown[i].ID }, Item: func(i int) ui.Node {
		t := shown[i]
		row := ui.Row(
			ui.Expanded(m3.Checkbox{Label: t.Title, Checked: t.Done, OnChange: func(done bool) { t.Done = done }}),
			m3.IconButton{Icon: icons.Delete, Label: "Delete “" + t.Title + "”", OnClick: func() { s.remove(*t) }},
		)
		row.Cross = ui.CrossCenter
		return ui.Describe(ui.Semantics{Role: ui.RoleListItem}, row)
	}}
}

// Settings edits a copy of the saved settings.
type Settings struct {
	saved, edit model.Settings
}

// Build shows the form.
func (f *Settings) Build() ui.Node {
	e := &f.edit
	dirty := f.edit != f.saved
	buttons := ui.Row(
		m3.Button{Label: "Save", OnClick: func() { f.saved = f.edit }, Disabled: !dirty || !e.Valid()},
		m3.Button{Kind: m3.TextButton, Label: "Reset", OnClick: func() { f.edit = f.saved }, Disabled: !dirty},
		m3.Text{Text: model.Status(dirty), Style: m3.BodyMedium},
	)
	buttons.Gap, buttons.Cross = 8, ui.CrossCenter

	email := ui.If(e.Notify, m3.TextField{Kind: m3.OutlinedField, Label: "Email", Value: &e.Email, Input: ui.InputEmail,
		Width: ui.Inf, Error: model.ValidateEmail(e.Email)})
	col := ui.Column(
		m3.TextField{Kind: m3.OutlinedField, Label: "Name", Value: &e.Name, Width: ui.Inf, Error: model.ValidateName(e.Name)},
		m3.SwitchRow{Headline: "Send me mail", Supporting: "A summary every morning", Leading: icons.Mail,
			Checked: e.Notify, OnChange: func(on bool) { e.Notify = on }},
		email,
		m3.SelectRow[model.Theme]{Headline: "Theme", Leading: icons.DarkMode, Value: e.Theme, Options: themes,
			OnChange: func(t model.Theme) { e.Theme = t }},
		m3.SelectRow[model.Seed]{Headline: "Color", Leading: icons.Palette, Value: e.Seed, Options: colors,
			OnChange: func(s model.Seed) { e.Seed = s }},
		m3.Text{Text: fmt.Sprintf("Text size: %.0f%%", e.TextScale*100), Style: m3.BodyLarge},
		m3.Slider{Label: "Text size", Value: e.TextScale * 100, Min: 80, Max: 150, Step: 10,
			OnChange: func(v float64) { e.TextScale = v / 100 }},
		buttons,
	)
	col.Gap, col.Cross = 16, ui.Stretch
	// The label of an outlined field stands on its border, over the top.
	return ui.Scroll{Child: ui.Pad(ui.Insets{Top: 8}, col)}
}

// look makes the theme of the settings, following the system where they
// say so.
func look(s model.Settings, env *ui.Env) *theme.Theme {
	dark := s.Theme == model.ThemeDark || s.Theme == model.ThemeSystem && env.Dark
	seed := map[model.Seed]paint.Color{
		model.SeedSystem: env.Accent, // zero without one: the baseline purple
		model.SeedPurple: theme.Baseline,
		model.SeedBlue:   paint.Hex(0x0061A4),
		model.SeedGreen:  paint.Hex(0x386A20),
		model.SeedPink:   paint.Hex(0x984061),
	}[s.Seed]
	return theme.New(theme.Options{Seed: seed, Dark: dark}).Scaled(float32(s.TextScale))
}

var themes = []m3.Option[model.Theme]{
	{Value: model.ThemeSystem, Label: "System"}, {Value: model.ThemeLight, Label: "Light"}, {Value: model.ThemeDark, Label: "Dark"},
}

var colors = []m3.Option[model.Seed]{
	{Value: model.SeedSystem, Label: "System"}, {Value: model.SeedPurple, Label: "Purple"}, {Value: model.SeedBlue, Label: "Blue"},
	{Value: model.SeedGreen, Label: "Green"}, {Value: model.SeedPink, Label: "Pink"},
}

// Counter counts clicks, and seconds in the background: ui.State is safe
// to change from any goroutine, and rebuilds the window.
type Counter struct {
	clicks  int
	seconds ui.State[int]
}

func (c *Counter) start() {
	go func() {
		for range time.Tick(time.Second) {
			c.seconds.Change(func(n int) int { return n + 1 })
		}
	}()
}

// Build shows the screen.
func (c *Counter) Build() ui.Node {
	col := ui.Column(
		m3.Text{Text: fmt.Sprint(c.clicks), Style: m3.DisplayLarge},
		m3.Button{Label: "Click", Icon: icons.Add, OnClick: func() { c.clicks++ }},
		m3.Text{Text: fmt.Sprintf("Running for %d s", c.seconds.Get()), Style: m3.BodyMedium},
	)
	col.Gap, col.Cross = 16, ui.CrossCenter
	return ui.Centered(col)
}
