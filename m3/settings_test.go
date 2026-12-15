package m3_test

import (
	"strings"
	"testing"
	"time"

	"github.com/mago-ui/mago/m3"
	"github.com/mago-ui/mago/m3/icons"
	"github.com/mago-ui/mago/ui"
	"github.com/mago-ui/mago/ui/key"
)

type prefsApp struct {
	open, dark, wrap bool
	page, picked     int
	dismissed        int
}

func (a *prefsApp) dialog() m3.SettingsDialog {
	return m3.SettingsDialog{Open: a.open, Title: "Параметры", OnDismiss: func() { a.open = false; a.dismissed++ },
		Pages: []m3.SettingsPage{
			{Title: "Внешний вид", Icon: icons.Palette, Groups: []m3.SettingsGroup{
				{Title: "Цвет", Description: "Схема окна", Rows: []m3.SettingsRow{
					{Title: "Тёмная тема", Keywords: "ночь цвет", Row: m3.SwitchRow{Headline: "Тёмная тема", Checked: a.dark,
						OnChange: func(v bool) { a.dark = v }}},
				}},
			}},
			{Title: "Терминал", Icon: icons.Terminal, Groups: []m3.SettingsGroup{
				{Title: "Текст", Rows: []m3.SettingsRow{
					{Title: "Переносить строки", Row: m3.SwitchRow{Headline: "Переносить строки", Checked: a.wrap,
						OnChange: func(v bool) { a.wrap = v }}},
				}},
			}},
		}}
}

func TestSettingsDialog(t *testing.T) {
	a := &prefsApp{open: true}
	w := newWin(t, themed(func() ui.Node { return a.dialog() }), 900, 700, false)
	w.frame()
	d := w.find(ui.RoleDialog, "Параметры")
	if d == nil || d.Bounds.W() != 680 || d.Bounds.H() != 636 {
		t.Fatalf("dialog %v\n%s", d, w.Semantics())
	}
	s := w.Semantics().String()
	for _, want := range []string{`heading "Цвет"`, `switch "Тёмная тема" unchecked`, `tablist "Параметры"`,
		`tab "Внешний вид" selected`, `tab "Терминал"`} {
		if !strings.Contains(s, want) {
			t.Errorf("no %s in\n%s", want, s)
		}
	}
	w.click(center(w.find(ui.RoleSwitch, "Тёмная тема")))
	if !a.dark {
		t.Error("the switch in the dialog did not switch")
	}
	// Tabs switch pages; without OnPage the dialog keeps the page.
	w.click(center(w.find(ui.RoleTab, "Терминал")))
	if w.find(ui.RoleSwitch, "Переносить строки") == nil || w.find(ui.RoleSwitch, "Тёмная тема") != nil {
		t.Fatalf("page 2:\n%s", w.Semantics())
	}
	// Ctrl+F searches all pages; Escape clears, then closes the search,
	// then the dialog.
	w.Event(ui.KeyEvent{Key: key.F, Rune: 'f', Mods: key.ModCtrl, Pressed: true, Time: w.now})
	w.frame()
	f := w.focused()
	if f == nil || f.Role != ui.RoleTextField || f.Label != "Найти параметр" {
		t.Fatalf("Ctrl+F focused %v", f)
	}
	w.Event(ui.TextEvent{Text: "ночь"})
	w.frame()
	if w.find(ui.RoleSwitch, "Тёмная тема") == nil || w.find(ui.RoleHeading, "Внешний вид · Цвет") == nil ||
		w.find(ui.RoleSwitch, "Переносить строки") != nil {
		t.Errorf("search for ночь:\n%s", w.Semantics())
	}
	w.Event(ui.TextEvent{Text: " zzz"})
	w.frame()
	if w.find(ui.RoleHeading, "Ничего не найдено") == nil {
		t.Errorf("no empty state:\n%s", w.Semantics())
	}
	w.key(key.Escape) // clears
	if w.find(ui.RoleTextField, "Найти параметр") == nil || !a.open {
		t.Fatal("the first Escape closed the search")
	}
	w.key(key.Escape) // closes the search
	if w.find(ui.RoleTextField, "Найти параметр") != nil || !a.open || w.find(ui.RoleTab, "Терминал") == nil {
		t.Fatalf("the second Escape:\n%s", w.Semantics())
	}
	w.key(key.Escape) // closes the dialog
	if a.open || a.dismissed != 1 {
		t.Error("the third Escape did not close the dialog")
	}
}

func TestSettingsSnapshot(t *testing.T) {
	a := &prefsApp{open: true}
	w := newWin(t, themed(func() ui.Node { return a.dialog() }), 760, 560, false)
	w.animate()
	snapshot(t, "settings", render(w.frame(), 760, 560))
}

var pickItems = []m3.PickItem[string]{
	{Key: "clients", Title: "Клиенты", Detail: "Корень библиотеки", Icon: icons.Folder},
	{Key: "romashka", Title: "ООО «Ромашка»", Detail: "Клиенты", Icon: icons.Work},
	{Key: "archive", Title: "Архив", Detail: "Только чтение", Icon: icons.Lock, Disabled: true},
	{Key: "msk", Title: "Москва, ЦОД-1", Detail: "Клиенты › ООО «Ромашка»", Icon: icons.LocationOn},
	{Key: "infra", Title: "Инфраструктура", Detail: "Корень библиотеки", Icon: icons.Folder},
}

func TestPickerDialog(t *testing.T) {
	open, picked := false, ""
	w := newWin(t, themed(func() ui.Node {
		return ui.Column(
			m3.Button{Label: "Переместить", OnClick: func() { open = true }},
			m3.PickerDialog[string]{Open: open, Title: "Переместить в папку", Items: pickItems, Selected: "romashka",
				Placeholder: "Найти папку", ConfirmLabel: "Переместить", OnPick: func(k string) { picked, open = k, false },
				OnDismiss: func() { open = false }},
		)
	}), 700, 600, false)
	w.Act(w.find(ui.RoleButton, "Переместить").ID, ui.ActionFocus)
	w.key(key.Enter)
	w.frame()
	if f := w.focused(); f == nil || f.Label != "Найти папку" {
		t.Fatalf("focus on %v, want the search field", f)
	}
	active := func() string {
		for _, n := range w.find(ui.RoleDialog, "Переместить в папку").Find(ui.RoleList, "").Children {
			if n.Selected {
				return n.Label
			}
		}
		return ""
	}
	if a := active(); a != "ООО «Ромашка»" {
		t.Errorf("active %q, want the selected folder", a)
	}
	w.key(key.Down) // skips the disabled Архив
	if a := active(); a != "Москва, ЦОД-1" {
		t.Errorf("Down went to %q", a)
	}
	// Every word filters.
	w.Event(ui.TextEvent{Text: "корень инфра"})
	w.frame()
	list := w.find(ui.RoleDialog, "Переместить в папку").Find(ui.RoleList, "")
	if len(list.Children) != 1 || active() != "Инфраструктура" {
		t.Fatalf("filtered:\n%s", list)
	}
	w.key(key.Enter)
	if picked != "infra" || open {
		t.Errorf("Enter picked %q, open %v", picked, open)
	}
	w.frame()
	if f := w.focused(); f == nil || f.Label != "Переместить" {
		t.Errorf("focus after the picker on %v", f)
	}
	// It opens fresh: no query, the selected item active. A double click
	// picks; Cancel dismisses.
	w.key(key.Enter)
	w.frame()
	if active() != "ООО «Ромашка»" {
		t.Errorf("reopened with %q active", active())
	}
	w.now += time.Second
	x, y := center(w.find(ui.RoleListItem, "Клиенты"))
	w.click(x, y)
	w.click(x, y)
	if picked != "clients" {
		t.Errorf("double click picked %q", picked)
	}
	w.key(key.Enter)
	w.frame()
	w.click(center(w.find(ui.RoleButton, "Отмена")))
	if open || picked != "clients" {
		t.Errorf("Cancel: open %v, picked %q", open, picked)
	}
}

func TestPickerSnapshot(t *testing.T) {
	w := newWin(t, themed(func() ui.Node {
		return m3.PickerDialog[string]{Open: true, Title: "Переместить в папку", Items: pickItems, Selected: "msk",
			Placeholder: "Найти папку…", ConfirmLabel: "Переместить", Note: "Отменить перемещение можно из уведомления.",
			OnDismiss: func() {}}
	}), 640, 560, false)
	w.animate()
	snapshot(t, "picker", render(w.frame(), 640, 560))
}

func TestExpandable(t *testing.T) {
	open := false
	w := newWin(t, fn(func() ui.Node {
		return ui.Column(
			ui.Box{Width: 400, Child: m3.Expandable{Title: "Дополнительно", Icon: icons.Tune, Open: open,
				OnToggle: func(v bool) { open = v }, Child: ui.Box{Height: 100, Child: m3.Text{Text: "Внутри"}}}},
			m3.Text{Text: "Ниже"},
		)
	}), 400, 400, false)
	head := w.find(ui.RoleButton, "Дополнительно")
	if head == nil || head.Expanded != ui.ExpansionCollapsed || w.find(ui.RoleText, "Внутри") != nil {
		t.Fatalf("closed:\n%s", w.Semantics())
	}
	below := w.find(ui.RoleText, "Ниже").Bounds.Y0
	w.key(key.Tab)
	w.key(key.Space)
	if !open {
		t.Fatal("Space did not open")
	}
	// It slides open: the text under it moves down by the content's 100.
	for range 3 {
		w.frame()
	}
	mid := w.find(ui.RoleText, "Ниже").Bounds.Y0
	w.animate()
	end := w.find(ui.RoleText, "Ниже").Bounds.Y0
	if end != below+100 || mid <= below || mid >= end {
		t.Errorf("below the section: %g, then %g, then %g", below, mid, end)
	}
	if h := w.find(ui.RoleButton, "Дополнительно"); h.Expanded != ui.ExpansionExpanded {
		t.Errorf("open state %v", h.Expanded)
	}
	w.key(key.Space)
	w.animate()
	if y := w.find(ui.RoleText, "Ниже").Bounds.Y0; y != below || w.find(ui.RoleText, "Внутри") != nil {
		t.Errorf("closed again at %g", y)
	}
}

func TestBannerAndEmptyState(t *testing.T) {
	open := true
	w := newWin(t, fn(func() ui.Node {
		return ui.Column(
			ui.Box{Width: 500, Child: m3.Banner{Open: open, Icon: icons.Key, Text: "Хранилище недоступно",
				Actions: []ui.Node{m3.Button{Kind: m3.TextButton, Label: "Понятно", OnClick: func() { open = false }}}}},
			ui.Box{Width: 500, Height: 300, Child: m3.EmptyState{Icon: icons.Search, Title: "Ничего не найдено",
				Text: "Проверьте запрос", Action: m3.Button{Label: "Подключиться", OnClick: func() {}}}},
		)
	}), 600, 500, false)
	b := w.find(ui.RoleGroup, "Хранилище недоступно")
	if b == nil || b.Bounds.W() != 500 {
		t.Fatalf("banner:\n%s", w.Semantics())
	}
	h := w.find(ui.RoleHeading, "Ничего не найдено").Bounds
	if x, _ := center(&ui.SemNode{Bounds: h}); x != 250 {
		t.Errorf("empty state title at %v, not centered", h)
	}
	w.click(center(w.find(ui.RoleButton, "Понятно")))
	if open || w.find(ui.RoleGroup, "Хранилище недоступно") != nil {
		t.Error("the banner did not close")
	}
	if y := w.find(ui.RoleHeading, "Ничего не найдено").Bounds.Y0; y >= h.Y0 {
		t.Errorf("the closed banner left its room: title at %g, was %g", y, h.Y0)
	}
}
