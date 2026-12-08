package example

import (
	"fmt"
	"slices"
	"strings"

	"github.com/mago-ui/mago/spikes/api/model"
	"github.com/mago-ui/mago/spikes/api/signals/m3"
	"github.com/mago-ui/mago/spikes/api/signals/ui"
)

var filters = []m3.Option[model.Filter]{m3.Choice(model.All, "Все"), m3.Choice(model.Active, "Активные"), m3.Choice(model.Done, "Готовые")}

// Todos is the task list store.
type Todos struct {
	Items  *ui.Signal[[]model.Todo]
	Filter *ui.Signal[model.Filter]
	nextID int
}

// NewTodos creates an empty store.
func NewTodos() *Todos {
	return &Todos{Items: ui.State([]model.Todo(nil)), Filter: ui.State(model.All)}
}

// Add appends a task.
func (t *Todos) Add(title string) {
	t.nextID++
	t.Items.Update(func(l []model.Todo) []model.Todo {
		return append(slices.Clip(l), model.Todo{ID: t.nextID, Title: title})
	})
}

// SetDone marks a task.
func (t *Todos) SetDone(id int, done bool) {
	t.Items.Update(func(l []model.Todo) []model.Todo {
		l = slices.Clone(l)
		for i := range l {
			if l[i].ID == id {
				l[i].Done = done
			}
		}
		return l
	})
}

// Remove deletes a task.
func (t *Todos) Remove(id int) {
	t.Items.Update(func(l []model.Todo) []model.Todo {
		return slices.DeleteFunc(slices.Clone(l), func(x model.Todo) bool { return x.ID == id })
	})
}

// ClearDone deletes finished tasks.
func (t *Todos) ClearDone() {
	t.Items.Update(func(l []model.Todo) []model.Todo {
		return slices.DeleteFunc(slices.Clone(l), func(x model.Todo) bool { return x.Done })
	})
}

// TodoScreen renders the list. It runs once; dynamic parts are closures.
func TodoScreen(t *Todos) ui.Node {
	draft := ui.State("")
	visible := ui.Computed(func() []model.Todo { return model.Visible(t.Items.Get(), t.Filter.Get()) })
	add := func() {
		if title := strings.TrimSpace(draft.Get()); title != "" {
			t.Add(title)
			draft.Set("")
		}
	}

	return m3.Column(
		m3.Row(
			m3.TextField("Новая задача", draft, m3.OnSubmit(add)),
			m3.FilledButton("Добавить", add,
				m3.DisabledFn(func() bool { return strings.TrimSpace(draft.Get()) == "" })),
		),
		m3.Segmented("Фильтр", t.Filter, filters),
		m3.Column(ui.For(visible, func(it model.Todo) int { return it.ID }, func(it model.Todo) ui.Node {
			return m3.Row(
				m3.Checkbox(it.Title, ui.VarOf(
					func() bool { return it.Done },
					func(v bool) { t.SetDone(it.ID, v) })),
				m3.IconButton("Удалить «"+it.Title+"»", func() { t.Remove(it.ID) }),
			)
		})),
		m3.TextFn(func() string { return fmt.Sprintf("Осталось: %d", model.Left(t.Items.Get())) }),
		ui.If(func() bool { return model.AnyDone(t.Items.Get()) }, func() ui.Node {
			return m3.TextButton("Очистить готовые", t.ClearDone)
		}),
	)
}
