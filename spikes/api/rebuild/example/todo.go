package example

import (
	"fmt"
	"slices"
	"strings"

	"github.com/mago-ui/mago/spikes/api/model"
	"github.com/mago-ui/mago/spikes/api/rebuild/m3"
	"github.com/mago-ui/mago/spikes/api/rebuild/ui"
)

var filters = []m3.Option[model.Filter]{m3.Choice(model.All, "Все"), m3.Choice(model.Active, "Активные"), m3.Choice(model.Done, "Готовые")}

// TodoScreen is the task list. Its zero value is ready to use.
type TodoScreen struct {
	items  []model.Todo
	draft  string
	filter model.Filter
	nextID int
}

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
	var rows []ui.Node
	for i := range s.items {
		it := &s.items[i]
		if !s.filter.Match(*it) {
			continue
		}
		rows = append(rows, ui.Key(it.ID, m3.Row(
			m3.Checkbox(it.Title, &it.Done),
			m3.IconButton("Удалить «"+it.Title+"»", func() { s.remove(it.ID) }),
		)))
	}

	return m3.Column(
		m3.Row(
			m3.TextField("Новая задача", &s.draft, m3.OnSubmit(s.add)),
			m3.FilledButton("Добавить", s.add, m3.Disabled(strings.TrimSpace(s.draft) == "")),
		),
		m3.Segmented("Фильтр", &s.filter, filters),
		m3.Column(rows...),
		m3.Text(fmt.Sprintf("Осталось: %d", model.Left(s.items))),
		ui.If(model.AnyDone(s.items), m3.TextButton("Очистить готовые", s.clearDone)),
	)
}
