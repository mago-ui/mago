package m3_test

// The tests here check the colors components paint against the Material
// Web tokens of the M3 2021 spec (tokens/versions/v0_192), the edition
// Mago follows (docs/m3-audit.md). Each names the token it checks.

import (
	"testing"
	"time"

	"github.com/mago-ui/mago/m3"
	"github.com/mago-ui/mago/m3/icons"
	"github.com/mago-ui/mago/paint"
	"github.com/mago-ui/mago/theme"
	"github.com/mago-ui/mago/ui"
)

// tokenWin shows n in the light baseline theme.
func tokenWin(t *testing.T, n func() ui.Node) (*win, *theme.ColorScheme) {
	t.Helper()
	th := theme.Default(false)
	w := newWin(t, fn(func() ui.Node {
		return theme.Provide(th, ui.Box{Width: ui.Inf, Height: ui.Inf, Color: th.Colors.Surface, Padding: ui.All(24), Child: n()})
	}), 600, 500, false)
	return w, &th.Colors
}

// painted lists the colors the list paints with, by kind of operation.
type painted struct {
	fills, strokes, glyphs []paint.Color
	shadows                int
}

func paintedOf(l *paint.List) painted {
	var p painted
	for i := range l.Len() {
		op := l.Op(i)
		switch op.Kind {
		case paint.OpRRect, paint.OpPath:
			p.fills = append(p.fills, op.Brush.Color)
		case paint.OpStroke:
			p.strokes = append(p.strokes, op.Brush.Color)
		case paint.OpGlyphs:
			p.glyphs = append(p.glyphs, op.Brush.Color)
		case paint.OpShadow:
			p.shadows++
		}
	}
	return p
}

func has(cs []paint.Color, c paint.Color) bool {
	for _, x := range cs {
		if x == c {
			return true
		}
	}
	return false
}

// hasRGB matches the color whatever its alpha: state layers and
// ripples.
func hasRGB(cs []paint.Color, c paint.Color) bool {
	for _, x := range cs {
		if x&0xFFFFFF == c&0xFFFFFF && x.A() > 0 {
			return true
		}
	}
	return false
}

func (w *win) hover(x, y float32) {
	w.Event(ui.PointerEvent{Kind: ui.PointerMove, Pos: paint.Pt(x, y), Time: w.now})
}

// node finds a semantics node or fails.
func (w *win) node(t *testing.T, r ui.Role, label string) *ui.SemNode {
	t.Helper()
	n := w.Semantics().Find(r, label)
	if n == nil {
		t.Fatalf("no %v %q in\n%s", r, label, w.Semantics())
	}
	return n
}

func TestTokensOutlinedButtons(t *testing.T) {
	w, c := tokenWin(t, func() ui.Node {
		return ui.Column(m3.Button{Kind: m3.Outlined, Label: "Отмена", OnClick: func() {}},
			m3.IconButton{Kind: m3.OutlinedIcon, Icon: icons.Star, Label: "Звезда", OnClick: func() {}})
	})
	p := paintedOf(w.settle())
	// outlined-button outline-color, outlined-icon-button unselected-outline-color: outline.
	if !has(p.strokes, c.Outline) || has(p.strokes, c.OutlineVariant) {
		t.Errorf("outlines %v, want outline %v", p.strokes, c.Outline)
	}
	// outlined-button focus-outline-color: primary.
	w.tab()
	if p := paintedOf(w.settle()); !has(p.strokes, c.Primary) {
		t.Errorf("focused outlined button: strokes %v, no primary", p.strokes)
	}
	// outlined-icon-button unselected-pressed-icon-color: on-surface.
	w.press(center(w.node(t, ui.RoleButton, "Звезда")))
	if p := paintedOf(w.frame()); !has(p.fills, c.OnSurface) {
		t.Errorf("pressed outlined icon button: no on-surface icon in %v", p.fills)
	}
}

func TestTokensLoweredSurfaceFAB(t *testing.T) {
	w, c := tokenWin(t, func() ui.Node {
		return m3.FAB{Icon: icons.Add, Label: "Добавить", Color: m3.FABSurface, Lowered: true}
	})
	// fab-surface lowered-container-color: surface-container-low.
	if p := paintedOf(w.settle()); !has(p.fills, c.SurfaceContainerLow) || has(p.fills, c.SurfaceContainerHigh) {
		t.Errorf("lowered surface FAB fills %v", p.fills)
	}
}

func TestTokensChips(t *testing.T) {
	w, c := tokenWin(t, func() ui.Node {
		return ui.Column(
			m3.AssistChip{Label: "Помощь", Icon: icons.Help, OnClick: func() {}},
			m3.FilterChip{Label: "Фильтр", Icon: icons.FilterList},
			m3.InputChip{Label: "Ввод", Icon: icons.Label, Selected: true},
			m3.FilterChip{Label: "Выбран", Selected: true},
		)
	})
	p := paintedOf(w.settle())
	// flat-outline-color: outline.
	if !has(p.strokes, c.Outline) || has(p.strokes, c.OutlineVariant) {
		t.Errorf("chip outlines %v", p.strokes)
	}
	// filter-chip with-leading-icon-unselected-leading-icon-color and
	// input-chip with-leading-icon-selected-leading-icon-color: primary.
	if n := countOf(p.fills, c.Primary); n < 3 { // the assist, filter and input icons
		t.Errorf("%d primary icons, want 3: %v", n, p.fills)
	}
	// assist-chip flat-focus-outline-color: on-surface.
	w.tab()
	if p := paintedOf(w.settle()); !has(p.strokes, c.OnSurface) {
		t.Errorf("focused assist chip strokes %v", p.strokes)
	}
	// filter-chip flat-selected-hover-container-elevation: level1.
	before := paintedOf(w.settle()).shadows
	w.hover(center(w.node(t, ui.RoleCheckBox, "Выбран")))
	if p := paintedOf(w.settle()); p.shadows <= before {
		t.Errorf("a hovered selected filter chip casts no shadow")
	}
}

func countOf(cs []paint.Color, c paint.Color) int {
	n := 0
	for _, x := range cs {
		if x == c {
			n++
		}
	}
	return n
}

func TestTokensSelectionPressed(t *testing.T) {
	for _, tc := range []struct {
		name    string
		on      bool
		pressed func(c *theme.ColorScheme) paint.Color
	}{
		// checkbox selected-pressed-state-layer-color: on-surface;
		// unselected-pressed-state-layer-color: primary. The radio
		// button's are the same.
		{"выбран", true, func(c *theme.ColorScheme) paint.Color { return c.OnSurface }},
		{"не выбран", false, func(c *theme.ColorScheme) paint.Color { return c.Primary }},
	} {
		w, c := tokenWin(t, func() ui.Node {
			return ui.Column(m3.Checkbox{Label: "Флажок", Checked: tc.on, OnChange: func(bool) {}},
				m3.Radio{Label: "Кнопка", Selected: tc.on, OnSelect: func() {}})
		})
		w.settle()
		for _, n := range []*ui.SemNode{w.node(t, ui.RoleCheckBox, "Флажок"), w.node(t, ui.RoleRadioButton, "Кнопка")} {
			x, y := n.Bounds.X0+24, (n.Bounds.Y0+n.Bounds.Y1)/2
			w.press(x, y)
			w.now += 100 * time.Millisecond
			if p := paintedOf(w.frame()); !hasRGB(p.fills, tc.pressed(c)) {
				t.Errorf("%s %s pressed: no layer of %v in %v", n.Role, tc.name, tc.pressed(c), p.fills)
			}
			w.Event(ui.PointerEvent{Kind: ui.PointerRelease, Pos: paint.Pt(x, y), Button: ui.ButtonLeft, Time: w.now})
			w.settle()
		}
	}
}

func TestTokensSwitchAndSlider(t *testing.T) {
	w, c := tokenWin(t, func() ui.Node {
		return ui.Column(m3.Switch{Label: "Выкл", Icons: true, Disabled: true},
			m3.Slider{Value: 5, Min: 0, Max: 10, Step: 1, Disabled: true, Label: "Шаги"})
	})
	p := paintedOf(w.settle())
	// switch disabled-unselected-icon-color: surface-container-highest at 0.38.
	if !has(p.fills, c.SurfaceContainerHighest.WithAlpha(0.38)) {
		t.Errorf("disabled switch icon: fills %v", p.fills)
	}
	// slider with-tick-marks-disabled-container-color: on-surface at 0.38.
	if has(p.fills, c.Surface.WithAlpha(0.38)) {
		t.Errorf("disabled slider ticks in surface: %v", p.fills)
	}
}

func TestTokensTextField(t *testing.T) {
	v, e := "", ""
	w, c := tokenWin(t, func() ui.Node {
		return ui.Column(m3.TextField{Kind: m3.OutlinedField, Label: "Хост", Value: &v, Width: 280},
			m3.TextField{Kind: m3.OutlinedField, Label: "Порт", Value: &e, Error: "Не число", Width: 280})
	})
	w.settle()
	// outlined-text-field hover-label-text-color: on-surface.
	w.hover(center(w.node(t, ui.RoleTextField, "Хост")))
	if p := paintedOf(w.settle()); !has(p.glyphs, c.OnSurface) {
		t.Errorf("hovered outlined field: label glyphs %v", p.glyphs)
	}
	// error-hover-label-text-color: on-error-container.
	w.hover(center(w.node(t, ui.RoleTextField, "Порт")))
	if p := paintedOf(w.settle()); !has(p.glyphs, c.OnErrorContainer) {
		t.Errorf("hovered field with an error: label glyphs %v", p.glyphs)
	}
}

func TestTokensDropdown(t *testing.T) {
	v := "b"
	w, c := tokenWin(t, func() ui.Node {
		return m3.Dropdown[string]{Label: "Выбор", Value: v, OnChange: func(s string) { v = s },
			Options: []m3.Option[string]{{Value: "a", Label: "А"}, {Value: "b", Label: "Б"}}}
	})
	if p := paintedOf(w.settle()); has(p.fills, c.Primary) {
		t.Fatalf("a closed dropdown already has a primary fill: %v", p.fills)
	}
	w.click(center(w.node(t, ui.RoleComboBox, "Выбор")))
	p := paintedOf(w.settle())
	// outlined-select menu-list-item-selected-container-color: surface-container-highest.
	if !has(p.fills, c.SurfaceContainerHighest) || has(p.fills, c.SecondaryContainer) {
		t.Errorf("open dropdown fills %v", p.fills)
	}
	// text-field-focus-trailing-icon-color: primary. The field has no
	// other primary fill: the outline is a stroke, the label a glyph.
	if !has(p.fills, c.Primary) {
		t.Errorf("open dropdown: the arrow is not primary: %v", p.fills)
	}
}

func TestTokensBars(t *testing.T) {
	w, c := tokenWin(t, func() ui.Node {
		col := ui.Column(
			m3.SearchBar{Placeholder: "Поиск"},
			m3.Banner{Open: true, Text: "Сообщение"},
			m3.NavigationBar{Items: []m3.NavItem{{Label: "Один", Icon: icons.Home}, {Label: "Два", Icon: icons.Star}}},
		)
		col.Cross = ui.Stretch
		return col
	})
	p := paintedOf(w.settle())
	// banner container-color surface-container-low, supporting-text-color on-surface-variant.
	if !has(p.fills, c.SurfaceContainerLow) || !has(p.glyphs, c.OnSurfaceVariant) {
		t.Errorf("banner: fills %v, glyphs %v", p.fills, p.glyphs)
	}
	// search-bar elevation level3, banner level1, navigation-bar level2:
	// two shadows each.
	if p.shadows < 6 {
		t.Errorf("%d shadows, want the search bar's, the banner's and the navigation bar's", p.shadows)
	}
}

func TestTokensAppBar(t *testing.T) {
	w, c := tokenWin(t, func() ui.Node {
		return m3.TopAppBar{Title: "Заголовок", Leading: m3.IconButton{Icon: icons.Menu, Label: "Меню", OnClick: func() {}},
			Actions: []ui.Node{m3.IconButton{Icon: icons.Search, Label: "Поиск", OnClick: func() {}}}}
	})
	p := paintedOf(w.settle())
	// top-app-bar-small leading-icon-color on-surface, trailing-icon-color
	// on-surface-variant.
	if !has(p.fills, c.OnSurface) || !has(p.fills, c.OnSurfaceVariant) {
		t.Errorf("app bar icons %v", p.fills)
	}
}

func TestTokensListAndCards(t *testing.T) {
	w, c := tokenWin(t, func() ui.Node {
		return ui.Column(
			ui.Box{Width: 400, Child: m3.ListItem{Headline: "Строка", Disabled: true, Trailing: m3.Icon{Icon: icons.Star, Label: "конец"}}},
			m3.Card{Kind: m3.OutlinedCard, Label: "Карточка", OnClick: func() {}, Child: m3.Text{Text: "Текст"}},
			m3.Card{Kind: m3.OutlinedCard, Disabled: true, Child: m3.Text{Text: "Недоступна"}},
			m3.Card{Kind: m3.ElevatedCard, Disabled: true, Child: m3.Text{Text: "Недоступна"}},
		)
	})
	p := paintedOf(w.settle())
	// list-item-disabled-label-text-opacity: 0.3.
	if !has(p.glyphs, c.OnSurface.WithAlpha(0.3)) {
		t.Errorf("disabled list item glyphs %v", p.glyphs)
	}
	// list-item-trailing-space: 16.
	end := w.node(t, ui.RoleImage, "конец").Bounds.X1
	if want := float32(24 + 400 - 16); end != want {
		t.Errorf("the trailing icon ends at %g, want %g", end, want)
	}
	// outlined-card disabled-outline-color: outline at 0.12;
	// elevated-card disabled-container-elevation: level1.
	if !has(p.strokes, c.Outline.WithAlpha(0.12)) || p.shadows == 0 {
		t.Errorf("disabled cards: strokes %v, %d shadows", p.strokes, p.shadows)
	}
	// outlined-card focus-outline-color: on-surface.
	w.tab()
	if p := paintedOf(w.settle()); !has(p.strokes, c.OnSurface) {
		t.Errorf("focused outlined card strokes %v", p.strokes)
	}
}

func TestTokensProgress(t *testing.T) {
	rtl := false
	w, c := tokenWin(t, func() ui.Node {
		return ui.Provide(ui.Locale{RTL: rtl}, ui.Column(
			ui.Row(m3.Progress{Value: 0.5}),
			m3.Progress{Kind: m3.CircularProgress, Value: 0.3},
		))
	})
	l := w.settle()
	p := paintedOf(l)
	// linear-progress-indicator track-color surface-container-highest,
	// active-indicator-color primary; no 2024 secondary-container track.
	if !has(p.fills, c.SurfaceContainerHighest) || !has(p.fills, c.Primary) || has(p.fills, c.SecondaryContainer) {
		t.Errorf("linear fills %v", p.fills)
	}
	// track-shape and active-indicator-shape corner-none; no stop dot.
	for i := range l.Len() {
		op := l.Op(i)
		if op.Kind == paint.OpRRect && (op.Brush.Color == c.Primary || op.Brush.Color == c.SurfaceContainerHighest) && op.RRect.Radii != (paint.Radii{}) {
			t.Errorf("rounded linear indicator: %v", op.RRect.Radii)
		}
		if op.Kind == paint.OpPath && op.Brush.Color == c.Primary {
			t.Error("a stop dot on the linear indicator")
		}
	}
	// circular-progress-indicator: the primary arc alone, square ends.
	strokes := 0
	for i := range l.Len() {
		if op := l.Op(i); op.Kind == paint.OpStroke {
			strokes++
			if op.Brush.Color != c.Primary || op.Stroke.Cap != paint.ButtCap || op.Stroke.Width != 4 {
				t.Errorf("circular stroke %v %+v", op.Brush.Color, op.Stroke)
			}
		}
	}
	if strokes != 1 {
		t.Errorf("%d strokes in the circular indicator, want the arc alone", strokes)
	}
	// Right to left, the arc still shows.
	rtl = true
	w.Invalidate()
	n := 0
	l = w.settle()
	for i := range l.Len() {
		if l.Op(i).Kind == paint.OpStroke {
			n++
		}
	}
	if n != 1 {
		t.Errorf("RTL: %d arcs", n)
	}
}
