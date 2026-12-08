package example

import (
	"fmt"
	"slices"
	"strings"

	"github.com/mago-ui/mago/spikes/api/elm/m3"
	"github.com/mago-ui/mago/spikes/api/elm/ui"
	"github.com/mago-ui/mago/spikes/api/model"
)

var filters = []m3.Option[model.Filter]{m3.Choice(model.All, "Все"), m3.Choice(model.Active, "Активные"), m3.Choice(model.Done, "Готовые")}

// TodoModel is the task list state.
type TodoModel struct {
	Items  []model.Todo
	Draft  string
	Filter model.Filter
	NextID int
}

type (
	draftChanged string
	addTodo      struct{}
	setDone      struct {
		ID   int
		Done bool
	}
	removeTodo     struct{ ID int }
	filterSelected model.Filter
	clearDone      struct{}
)

// UpdateTodo applies one message.
func UpdateTodo(m TodoModel, msg ui.Msg) TodoModel {
	switch msg := msg.(type) {
	case draftChanged:
		m.Draft = string(msg)
	case addTodo:
		if title := strings.TrimSpace(m.Draft); title != "" {
			m.NextID++
			m.Items = append(slices.Clip(m.Items), model.Todo{ID: m.NextID, Title: title})
			m.Draft = ""
		}
	case setDone:
		m.Items = slices.Clone(m.Items)
		for i := range m.Items {
			if m.Items[i].ID == msg.ID {
				m.Items[i].Done = msg.Done
			}
		}
	case removeTodo:
		m.Items = slices.DeleteFunc(slices.Clone(m.Items), func(t model.Todo) bool { return t.ID == msg.ID })
	case filterSelected:
		m.Filter = model.Filter(msg)
	case clearDone:
		m.Items = slices.DeleteFunc(slices.Clone(m.Items), func(t model.Todo) bool { return t.Done })
	}
	return m
}

// ViewTodo builds the task list.
func ViewTodo(m TodoModel) ui.Node {
	var rows []ui.Node
	for _, it := range model.Visible(m.Items, m.Filter) {
		rows = append(rows, ui.Key(it.ID, m3.Row(
			m3.Checkbox(it.Title, it.Done, func(v bool) ui.Msg { return setDone{it.ID, v} }),
			m3.IconButton("Удалить «"+it.Title+"»", removeTodo{it.ID}),
		)))
	}

	return m3.Column(
		m3.Row(
			m3.TextField("Новая задача", m.Draft, func(s string) ui.Msg { return draftChanged(s) },
				m3.OnSubmit(addTodo{})),
			m3.FilledButton("Добавить", addTodo{}, m3.Disabled(strings.TrimSpace(m.Draft) == "")),
		),
		m3.Segmented("Фильтр", m.Filter, filters, func(f model.Filter) ui.Msg { return filterSelected(f) }),
		m3.Column(rows...),
		m3.Text(fmt.Sprintf("Осталось: %d", model.Left(m.Items))),
		ui.If(model.AnyDone(m.Items), m3.TextButton("Очистить готовые", clearDone{})),
	)
}
