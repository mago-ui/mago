package m3_test

import (
	"testing"
	"time"

	"github.com/mago-ui/mago/m3"
	"github.com/mago-ui/mago/m3/icons"
	"github.com/mago-ui/mago/paint"
	"github.com/mago-ui/mago/theme"
	"github.com/mago-ui/mago/ui"
)

func (w *win) wheel(x, y, dy float32) {
	w.Event(ui.ScrollEvent{Pos: paint.Pt(x, y), Delta: paint.Pt(0, dy), Time: w.now})
	w.settle()
}

func rows(n int) ui.Node {
	kids := make([]ui.Node, n)
	for i := range kids {
		kids[i] = m3.ListItem{Headline: "Строка"}
	}
	col := ui.Column(kids...)
	col.Cross = ui.Stretch
	return col
}

func TestAppBarScroll(t *testing.T) {
	th := theme.Default(false)
	c := th.Colors
	for _, kind := range []m3.AppBarKind{m3.SmallAppBar, m3.LargeAppBar} {
		w := newWin(t, fn(func() ui.Node {
			return theme.Provide(th, m3.AppBarScroll{Bar: m3.TopAppBar{Kind: kind, Title: "Подключения"}, Content: rows(40)})
		}), 400, 500, false)
		bar := w.node(t, ui.RoleGroup, "Подключения")
		full := bar.Bounds.H()
		if p := paintedOf(w.settle()); has(p.fills, c.SurfaceContainer) {
			t.Fatalf("kind %d: tinted before any scroll", kind)
		}
		// top-app-bar on-scroll-container-color: surface-container.
		w.wheel(200, 300, 200)
		p := paintedOf(w.settle())
		if !has(p.fills, c.SurfaceContainer) {
			t.Errorf("kind %d: not tinted after scrolling: %v", kind, p.fills)
		}
		bar = w.node(t, ui.RoleGroup, "Подключения")
		switch kind {
		case m3.LargeAppBar:
			// The large bar (152 dp) folds to the small one's 64 dp; the
			// title is read once, from the top row now.
			if full != 152 || bar.Bounds.H() != 64 {
				t.Errorf("large bar %g, then %g after scrolling, want 152 then 64", full, bar.Bounds.H())
			}
			n := 0
			var count func(s *ui.SemNode)
			count = func(s *ui.SemNode) {
				if s.Role == ui.RoleHeading && s.Label == "Подключения" {
					n++
				}
				for _, k := range s.Children {
					count(k)
				}
			}
			count(w.Semantics())
			if n != 1 {
				t.Errorf("%d headings in the folded bar", n)
			}
		default:
			if bar.Bounds.H() != 64 {
				t.Errorf("small bar %g", bar.Bounds.H())
			}
		}
		// Back at the top it is untinted again.
		w.wheel(200, 300, -1000)
		if p := paintedOf(w.settle()); has(p.fills, c.SurfaceContainer) {
			t.Errorf("kind %d: still tinted at the top", kind)
		}
	}
}

func TestDensityFieldsAndInputChip(t *testing.T) {
	q, v := "", ""
	for _, d := range []int{0, -2} {
		th := theme.New(theme.Options{Density: d})
		w := newWin(t, fn(func() ui.Node {
			return theme.Provide(th, ui.Column(
				ui.Describe(ui.Semantics{Label: "поле"}, m3.TextField{Label: "Хост", Value: &v, Width: 280}),
				ui.Describe(ui.Semantics{Label: "поиск"}, m3.SearchField{Value: &q, Placeholder: "Поиск"}),
				m3.InputChip{Label: "метка", Icon: icons.Label, OnRemove: func() {}},
			))
		}), 400, 400, false)
		// M3 density takes 4 dp a step off the 56 dp field.
		want := float32(56 + 4*d)
		if h := w.node(t, ui.RoleNone, "поле").Bounds.H(); h != want {
			t.Errorf("density %d: text field %g, want %g", d, h, want)
		}
		if h := w.node(t, ui.RoleNone, "поиск").Bounds.H(); h != want {
			t.Errorf("density %d: search field %g, want %g", d, h, want)
		}
		// The input chip is pressed in a 48 dp target (less with
		// density), drawn in its 32 dp band.
		if h := w.node(t, ui.RoleButton, "метка").Bounds.H(); h != float32(48+4*d) {
			t.Errorf("density %d: input chip target %g", d, h)
		}
	}
}

func TestPaletteContainerTransform(t *testing.T) {
	open := false
	th := theme.Default(false)
	w := newWin(t, fn(func() ui.Node {
		return theme.Provide(th, ui.Column(m3.CommandPalette{Open: open, Placeholder: "Команда",
			Items:     []m3.PaletteItem{{Title: "web-01"}},
			OnDismiss: func() { open = false },
			Anchor:    ui.Sized(300, 0, m3.SearchBar{Placeholder: "Поиск", OnOpen: func() { open = true }})}))
	}), 900, 600, false)
	bar := w.node(t, ui.RoleButton, "Поиск").Bounds
	w.click(bar.X0+150, bar.Y0+28)
	if !open {
		t.Fatal("the search bar did not open the palette")
	}
	// It starts in the search bar's box…
	d := w.node(t, ui.RoleDialog, "Команда").Bounds
	if d.W() > bar.W()*1.2 || d.Y0 > bar.Y1 {
		t.Errorf("at the start the palette is at %v, the bar at %v", d, bar)
	}
	// …and ends as the docked search view, 360 to 720 wide.
	w.now += 400 * time.Millisecond
	w.frame()
	d = w.node(t, ui.RoleDialog, "Команда").Bounds
	if d.W() < 360 || d.W() > 720 {
		t.Errorf("after the transform the palette is %v", d)
	}
}
