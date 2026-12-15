package m3_test

import (
	"fmt"
	"strings"
	"testing"

	"github.com/mago-ui/mago/m3"
	"github.com/mago-ui/mago/m3/icons"
	"github.com/mago-ui/mago/paint"
	"github.com/mago-ui/mago/ui"
	"github.com/mago-ui/mago/ui/key"
)

func TestCard(t *testing.T) {
	opened := 0
	w := newWin(t, fn(func() ui.Node {
		return ui.Column(
			ui.Box{Width: 200, Child: m3.Card{Padding: ui.All(16), OnClick: func() { opened++ }, Child: m3.Text{Text: "srv-01"}}},
			ui.Box{Width: 200, Child: m3.Card{Kind: m3.OutlinedCard, Label: "Сведения", Child: m3.Button{Label: "Подключить", OnClick: func() {}}}},
		)
	}), 400, 300, false)
	b := w.find(ui.RoleButton, "srv-01")
	if b == nil || b.Bounds.W() != 200 || b.Bounds.H() != 52 {
		t.Fatalf("clickable card: %v\n%s", b, w.Semantics())
	}
	w.click(center(b))
	if opened != 1 {
		t.Errorf("%d opens", opened)
	}
	// A plain card is a group that keeps its buttons.
	g := w.find(ui.RoleGroup, "Сведения")
	if g == nil || g.Find(ui.RoleButton, "Подключить") == nil {
		t.Errorf("plain card:\n%s", w.Semantics())
	}
}

func TestDivider(t *testing.T) {
	w := newWin(t, fn(func() ui.Node {
		return ui.Column(ui.Box{Width: 300, Child: m3.Divider{Inset: 16}},
			ui.Box{Height: 40, Child: m3.Divider{Vertical: true}})
	}), 400, 300, false)
	l := w.settle()
	var rects []paint.Rect
	for i := range l.Len() {
		if op := l.Op(i); op.Kind == paint.OpRRect && op.RRect.Rect.W() < 400 {
			rects = append(rects, op.RRect.Rect)
		}
	}
	if len(rects) != 2 || rects[0].W() != 284 || rects[0].H() != 1 || rects[1].W() != 1 || rects[1].H() != 40 {
		t.Errorf("divider fills %v", rects)
	}
}

func TestList(t *testing.T) {
	sel := 0
	w := newWin(t, fn(func() ui.Node {
		var items []ui.Node
		for i, h := range []string{"srv-01", "db-02"} {
			items = append(items, m3.ListItem{Headline: h, Supporting: "SSH", Selected: sel == i, OnClick: func() { sel = i }})
		}
		items = append(items, m3.ListItem{Overline: "Сеанс", Headline: "Вчера", Supporting: "Два часа", Leading: icons.History})
		return ui.Column(ui.Box{Width: 360, Child: m3.List{Label: "Хосты", Dividers: true, Items: items}})
	}), 400, 400, false)
	l := w.find(ui.RoleList, "Хосты")
	if l == nil || len(l.Children) != 3 {
		t.Fatalf("list:\n%s", w.Semantics())
	}
	db := l.Children[1]
	if db.Label != "db-02" || db.Description != "SSH" || db.Bounds.H() != 72 || db.Bounds.Y0 != 73 {
		t.Errorf("second item %v: want 72 tall after a row and a divider", db)
	}
	if three := l.Children[2]; three.Role != ui.RoleListItem || three.Bounds.H() != 88 {
		t.Errorf("three-line item %v", three)
	}
	w.click(center(db))
	if sel != 1 || !w.find(ui.RoleButton, "db-02").Selected {
		t.Errorf("selection %d", sel)
	}
}

func TestLazyList(t *testing.T) {
	built := map[int]bool{}
	w := newWin(t, fn(func() ui.Node {
		return m3.LazyList{Count: 10000, ItemHeight: 56, Dividers: true, Label: "Журнал", Item: func(i int) ui.Node {
			built[i] = true
			return m3.ListItem{Headline: fmt.Sprintf("Запись %d", i)}
		}}
	}), 400, 300, false)
	if len(built) > 12 || !built[0] {
		t.Errorf("built %d items", len(built))
	}
	if !strings.Contains(w.Semantics().String(), `list "Журнал"`) {
		t.Errorf("no labeled list:\n%s", w.Semantics())
	}
}

func TestChips(t *testing.T) {
	filters := [2]bool{true, false}
	tags := []string{"прод", "москва"}
	assisted := 0
	w := newWin(t, fn(func() ui.Node {
		var tagChips []ui.Node
		for i, tag := range tags {
			tagChips = append(tagChips, ui.Key(tag, m3.InputChip{Label: tag,
				OnRemove: func() { tags = append(tags[:i:i], tags[i+1:]...) }}))
		}
		return ui.Column(
			ui.Box{Width: 200, Child: m3.ChipSet{Label: "Фильтры", Chips: []ui.Node{
				m3.AssistChip{Label: "Терминал", Icon: icons.Terminal, OnClick: func() { assisted++ }},
				m3.FilterChip{Label: "SSH", Selected: filters[0], OnChange: func(v bool) { filters[0] = v }},
				m3.FilterChip{Label: "RDP", Selected: filters[1], OnChange: func(v bool) { filters[1] = v }},
				m3.FilterChip{Label: "Telnet", Disabled: true},
			}}},
			m3.ChipSet{Label: "Метки", Chips: tagChips},
		)
	}), 400, 300, false)
	tree := w.Semantics()
	a := tree.Find(ui.RoleButton, "Терминал")
	if a == nil || a.Bounds.H() != 48 { // a 32 dp chip in its 48 dp touch target
		t.Fatalf("assist chip in\n%s", tree)
	}
	// The set wraps in its 200 px.
	if r := tree.Find(ui.RoleCheckBox, "Telnet"); r == nil || r.Bounds.Y0 <= a.Bounds.Y0 {
		t.Errorf("the set did not wrap:\n%s", tree)
	}
	w.click(center(a))
	ssh := tree.Find(ui.RoleCheckBox, "SSH")
	if assisted != 1 || ssh.Checked != ui.Checked {
		t.Errorf("assist %d, SSH %v", assisted, ssh.Checked)
	}
	w.click(center(tree.Find(ui.RoleCheckBox, "RDP")))
	if !filters[1] || w.find(ui.RoleCheckBox, "RDP").Checked != ui.Checked {
		t.Error("filter chip not selected")
	}
	w.click(center(w.find(ui.RoleButton, "Удалить: прод")))
	if len(tags) != 1 || tags[0] != "москва" {
		t.Fatalf("remove button left %v", tags)
	}
	// Backspace on the focused chip removes it.
	w.Act(w.find(ui.RoleButton, "москва").ID, ui.ActionFocus)
	w.key(key.Backspace)
	if len(tags) != 0 {
		t.Errorf("Backspace left %v", tags)
	}
}
