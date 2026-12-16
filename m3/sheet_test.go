package m3_test

import (
	"testing"
	"time"

	"github.com/mago-ui/mago/m3"
	"github.com/mago-ui/mago/m3/icons"
	"github.com/mago-ui/mago/paint"
	"github.com/mago-ui/mago/ui"
	"github.com/mago-ui/mago/ui/key"
)

func TestRichTooltip(t *testing.T) {
	learned := 0
	w, c := tokenWin(t, func() ui.Node {
		return ui.Column(
			m3.RichTooltip{Subhead: "Ключи", Text: "Пароли хранятся в системном хранилище.",
				Actions: []ui.Node{m3.Button{Kind: m3.TextButton, Label: "Подробнее", OnClick: func() { learned++ }}},
				Child:   m3.IconButton{Icon: icons.Info, Label: "Справка", OnClick: func() {}}},
			ui.Box{Height: 200},
			m3.RichTooltip{Text: "Простая подсказка", Child: m3.IconButton{Icon: icons.Help, Label: "Помощь", OnClick: func() {}}},
		)
	})
	w.settle()
	ax, ay := center(w.node(t, ui.RoleButton, "Справка"))
	w.hover(ax, ay)
	w.now += 600 * time.Millisecond
	l := w.settle()
	more := w.Semantics().Find(ui.RoleButton, "Подробнее")
	if more == nil {
		t.Fatalf("the tooltip did not open:\n%s", w.Semantics())
	}
	// rich-tooltip: surface-container at elevation 2, subhead and text
	// on-surface-variant, the action primary.
	p := paintedOf(l)
	if !has(p.fills, c.SurfaceContainer) || p.shadows == 0 || !has(p.glyphs, c.OnSurfaceVariant) || !has(p.glyphs, c.Primary) {
		t.Errorf("tooltip: fills %v, glyphs %v, %d shadows", p.fills, p.glyphs, p.shadows)
	}
	// The pointer crosses to the tooltip and clicks its action.
	mx, my := center(more)
	w.hover(ax, (ay+my)/2)
	w.now += 100 * time.Millisecond
	w.frame()
	w.click(mx, my)
	w.settle()
	if learned != 1 {
		t.Fatalf("the action ran %d times", learned)
	}
	// Away from both, it goes after 300 ms.
	w.hover(500, 450)
	w.now += 400 * time.Millisecond
	w.settle()
	if w.Semantics().Find(ui.RoleButton, "Подробнее") != nil {
		t.Error("the persistent tooltip stays after the pointer left")
	}
	// Without actions it is plain help: hidden from screen readers, gone
	// when the pointer leaves.
	hx, hy := center(w.node(t, ui.RoleButton, "Помощь"))
	w.hover(hx, hy)
	w.now += 600 * time.Millisecond
	if p := paintedOf(w.settle()); !has(p.glyphs, c.OnSurfaceVariant) {
		t.Fatal("the plain rich tooltip did not open")
	}
	w.hover(500, 10)
	w.frame()
	w.now += 100 * time.Millisecond // past its 75 ms fade
	w.frame()
	if p := paintedOf(w.settle()); has(p.fills, c.SurfaceContainer) {
		t.Error("the plain rich tooltip stays")
	}
}

func TestSideSheet(t *testing.T) {
	open, closed := false, 0
	w, c := tokenWin(t, func() ui.Node {
		r := ui.Row(ui.Expanded(m3.Button{Label: "Открыть", OnClick: func() { open = true }}),
			m3.SideSheet{Title: "Свойства", Content: m3.Text{Text: "Содержимое"}, OnClose: func() { closed++ },
				Actions: []ui.Node{m3.Button{Label: "Сохранить", OnClick: func() {}}}})
		r.Cross = ui.Stretch
		return ui.Stack{Children: []ui.Node{ui.Box{Width: ui.Inf, Height: 400, Child: r},
			m3.ModalSideSheet{Open: open, OnDismiss: func() { open = false },
				Sheet: m3.SideSheet{Title: "Фильтры", Content: m3.Text{Text: "Внутри"}}}}}
	})
	l := w.settle()
	std := w.node(t, ui.RoleGroup, "Свойства")
	// docked-container-width 256, at the end; standard container
	// surface; the divider outline; the headline title-large
	// on-surface-variant.
	if std.Bounds.W() != 256 || std.Bounds.X1 != 600-24 {
		t.Errorf("standard sheet at %v", std.Bounds)
	}
	p := paintedOf(l)
	if !has(p.fills, c.Outline) || !has(p.glyphs, c.OnSurfaceVariant) {
		t.Errorf("standard sheet: fills %v, glyphs %v", p.fills, p.glyphs)
	}
	w.click(center(w.node(t, ui.RoleButton, "Закрыть")))
	if closed != 1 {
		t.Errorf("close ran %d times", closed)
	}
	// The modal sheet: at the window's end, surface-container-low at
	// elevation 1 with large corners on its inner side.
	w.click(center(w.node(t, ui.RoleButton, "Открыть")))
	w.now += 400 * time.Millisecond // past the slide
	w.frame()
	l = w.settle()
	m := w.node(t, ui.RoleDialog, "Фильтры")
	if m.Bounds.X1 != 600 || m.Bounds.W() != 256 || m.Bounds.H() != 500 {
		t.Errorf("modal sheet at %v", m.Bounds)
	}
	found := false
	for i := range l.Len() {
		op := l.Op(i)
		if op.Kind == paint.OpRRect && op.Brush.Color == c.SurfaceContainerLow {
			found = op.RRect.Radii == paint.Radii{TL: 16, BL: 16}
		}
	}
	if !found {
		t.Error("no surface-container-low sheet with large corners on its start side")
	}
	// Its close button and Escape dismiss it.
	w.key(key.Escape)
	w.settle()
	if open {
		t.Error("Escape left the modal sheet open")
	}
	open = true
	w.Invalidate()
	w.settle()
	w.now += 400 * time.Millisecond
	w.frame()
	w.click(center(w.node(t, ui.RoleDialog, "Фильтры").Find(ui.RoleButton, "Закрыть")))
	w.settle()
	if open {
		t.Error("the close button left the modal sheet open")
	}
}

func TestRichTooltipAndSideSheetSnapshots(t *testing.T) {
	w, _ := tokenWin(t, func() ui.Node {
		return m3.RichTooltip{Subhead: "Связка ключей", Text: "Пароли хранятся в системном хранилище и не попадают в файлы конфигурации.",
			Actions: []ui.Node{m3.Button{Kind: m3.TextButton, Label: "Подробнее", OnClick: func() {}}},
			Child:   m3.IconButton{Icon: icons.Info, Label: "Справка", OnClick: func() {}}}
	})
	w.settle()
	w.hover(center(w.node(t, ui.RoleButton, "Справка")))
	w.now += 700 * time.Millisecond
	w.frame()
	for range 2 { // the tooltip opens at the next frame, then fades in for 100 ms
		w.now += 200 * time.Millisecond
		w.frame()
	}
	snapshot(t, "rich-tooltip", render(w.settle(), 600, 500))

	w, _ = tokenWin(t, func() ui.Node {
		return m3.ModalSideSheet{Open: true, OnDismiss: func() {},
			Sheet: m3.SideSheet{Title: "Фильтры", OnBack: func() {}, Content: m3.Text{Text: "Протоколы, папки и метки."},
				Actions: []ui.Node{m3.Button{Label: "Применить", OnClick: func() {}},
					m3.Button{Kind: m3.Outlined, Label: "Сбросить", OnClick: func() {}}}}}
	})
	w.now += 400 * time.Millisecond
	w.frame()
	snapshot(t, "side-sheet", render(w.settle(), 600, 500))
}
