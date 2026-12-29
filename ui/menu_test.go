package ui

import (
	"reflect"
	"testing"

	"github.com/mago-ui/mago/internal/platform"
	"github.com/mago-ui/mago/ui/key"
)

func TestAppMenu(t *testing.T) {
	var created, quits, opened int
	disabled := true
	var text string
	h := newHarness(t, fn(func() Node {
		return AppMenu{
			Menus: []Menu{
				{Label: "Файл", Items: []MenuItem{
					{Command: CommandNew, Do: func() { created++ }},
					{Label: "Экспорт", Keys: Shortcut{Rune: 'e', Key: key.E, Primary: true, Mods: key.ModShift}, Do: func() {}, Disabled: disabled},
					{Command: CommandQuit, Do: func() { quits++ }, Divider: true},
				}},
				{Label: "Правка", Items: []MenuItem{{Command: CommandSelectAll}, {Command: CommandCopy}, {Command: CommandAbout}}},
			},
			OnMenuKey: func() { opened++ },
			Child:     Box{Width: 200, Child: TextInput{Value: &text}},
		}
	}), 300, 200)
	h.w.Env().Locale = Locale{Language: "ru-RU"}
	h.w.Invalidate()
	h.frame()

	// The description for a system menu bar: labels of the commands in
	// the window's language, keys of the platform, roles.
	m := h.w.SystemMenus()
	if len(m) != 2 || m[0].Title != "Файл" || len(m[0].Items) != 3 || len(m[1].Items) != 3 {
		t.Fatalf("menus %+v", m)
	}
	want := []platform.MenuItem{
		{ID: 0, Title: "Создать", Rune: 'n', Key: key.N, Mods: key.ModCtrl},
		{ID: 1, Title: "Экспорт", Rune: 'e', Key: key.E, Mods: key.ModCtrl | key.ModShift, Disabled: true},
		{ID: 2, Title: "Выйти", Rune: 'q', Key: key.Q, Mods: key.ModCtrl, Divider: true, Role: platform.RoleQuit},
	}
	if !reflect.DeepEqual(m[0].Items, want) {
		t.Errorf("items\n%+v\nwant\n%+v", m[0].Items, want)
	}
	if a := m[1].Items[2]; a.ID != 5 || a.Title != "О программе" || a.Role != platform.RoleAbout || a.Rune != 0 {
		t.Errorf("about: %+v", a)
	}

	// Keys no element takes run the items; disabled ones do not run.
	h.key(key.N, 'n', key.ModCtrl)
	h.key(key.E, 'e', key.ModCtrl|key.ModShift)
	if created != 1 {
		t.Errorf("Ctrl+N: %d", created)
	}
	h.key(key.F10, 0, 0)
	if opened != 1 {
		t.Errorf("F10: %d", opened)
	}

	// An item without Do sends its command's keys to the focus: Select
	// All, then Copy from the field.
	in := h.find(func(n Node) bool { _, ok := n.(TextInput); return ok })[0]
	h.click(center(in))
	h.typeText("меню")
	h.w.MenuAction(3) // Выбрать все
	h.frame()
	h.w.MenuAction(4) // Копировать
	h.frame()
	if s, _ := h.w.Env().Clipboard.ReadText(); s != "меню" {
		t.Errorf("clipboard %q after Select All and Copy", s)
	}
	// Typing is still the field's: Ctrl+N from it creates.
	h.key(key.N, 'n', key.ModCtrl)
	if created != 2 || text != "меню" {
		t.Errorf("from the field: %d, %q", created, text)
	}
	h.w.MenuAction(2)
	if quits != 1 {
		t.Errorf("quit: %d", quits)
	}

	// The system's menu bar takes its keys itself.
	h.w.Env().SystemMenu = true
	h.key(key.N, 'n', key.ModCtrl)
	h.key(key.F10, 0, 0)
	if created != 2 || opened != 1 {
		t.Errorf("with the system's menu: %d, %d", created, opened)
	}
}

func TestMenuItemText(t *testing.T) {
	// text gives the item's label at a Ctx in lang, under tr if set.
	text := func(it MenuItem, lang string, tr Translator) string {
		var got string
		var n Node = Builder(func(cx *Ctx) Node { got = it.Text(cx); return Column() })
		if tr != nil {
			n = Provide(tr, n)
		}
		newHarness(t, fn(func() Node { return Provide(Locale{Language: lang}, n) }), 100, 100)
		return got
	}
	it := MenuItem{Command: CommandSettings}
	if en, ru := text(it, "en-US", nil), text(it, "ru", nil); en != "Settings…" || ru != "Настройки…" {
		t.Errorf("labels %q, %q", en, ru)
	}
	if got := text(MenuItem{Label: "Свой", Command: CommandSave}, "", nil); got != "Свой" {
		t.Errorf("own label: %q", got)
	}
	de := Translator(func(en string) string { return map[string]string{"Settings…": "Einstellungen…"}[en] })
	if got := text(it, "ru", de); got != "Einstellungen…" {
		t.Errorf("translated: %q", got)
	}
	if got := text(MenuItem{Command: CommandQuit}, "ru", de); got != "Выйти" {
		t.Errorf("not translated: %q", got)
	}
	for c := CommandUndo; c <= CommandAbout; c++ {
		if _, ok := commandNames[c]; !ok {
			t.Errorf("command %d has no name", c)
		}
	}
	if w := Words(); len(w) != len(commandNames) || w[0] != "About" {
		t.Errorf("Words: %q", w)
	}
}

func TestAppSubmenu(t *testing.T) {
	var ran []string
	run := func(s string) func() { return func() { ran = append(ran, s) } }
	h := newHarness(t, fn(func() Node {
		return AppMenu{Menus: []Menu{
			{Label: "Вид", Items: []MenuItem{
				{Label: "Масштаб", Items: []MenuItem{
					{Label: "Крупнее", Keys: Shortcut{Rune: '=', Key: key.Equal, Primary: true}, Do: run("in")},
					{Label: "Мельче", Do: run("out")},
				}},
				{Label: "Панель", Do: run("panel")},
			}},
			{Label: "Окно", Items: []MenuItem{{Label: "Свернуть", Do: run("min")}}},
		}, Child: Box{}}
	}), 200, 100)
	m := h.w.SystemMenus()
	zoom := m[0].Items[0]
	if zoom.ID != 0 || len(zoom.Items) != 2 || zoom.Items[0].ID != 1 || zoom.Items[1].ID != 2 ||
		m[0].Items[1].ID != 3 || m[1].Items[0].ID != 4 {
		t.Fatalf("ids %+v", m)
	}
	if zoom.Items[0].Rune != '=' || zoom.Rune != 0 {
		t.Errorf("keys: %+v", zoom)
	}
	for _, id := range []int{0, 2, 3, 4} { // the submenu's own item runs nothing
		h.w.MenuAction(id)
	}
	h.key(key.Equal, '=', key.ModCtrl)
	if want := []string{"out", "panel", "min", "in"}; !reflect.DeepEqual(ran, want) {
		t.Errorf("ran %v, want %v", ran, want)
	}
}
