package m3_test

import (
	"image/color"
	"strings"
	"testing"
	"time"

	"github.com/mago-ui/mago/m3"
	"github.com/mago-ui/mago/m3/icons"
	"github.com/mago-ui/mago/paint"
	"github.com/mago-ui/mago/theme"
	"github.com/mago-ui/mago/ui"
)

func TestProgress(t *testing.T) {
	v := 0.4
	w := newWin(t, fn(func() ui.Node {
		return ui.Column(
			ui.Row(m3.Progress{Label: "Загрузка", Value: v}),
			m3.Progress{Kind: m3.CircularProgress, Label: "Круг", Indeterminate: true},
			m3.Progress{Kind: m3.CircularProgress, Label: "Малый", Size: 24, Value: 0.5},
		)
	}), 400, 300, false)
	s := w.Semantics().String()
	for _, want := range []string{`progressbar "Загрузка" value="40%" 0.4/0..1`, `progressbar "Круг"` + "\n",
		`progressbar "Малый" value="50%"`} {
		if !strings.Contains(s, want) {
			t.Errorf("no %q in\n%s", want, s)
		}
	}
	if b := w.find(ui.RoleProgressBar, "Загрузка").Bounds; b.W() != 240 || b.H() != 4 {
		t.Errorf("linear %v", b)
	}
	if b := w.find(ui.RoleProgressBar, "Круг").Bounds; b.W() != 48 || b.H() != 48 {
		t.Errorf("circular %v", b)
	}
	if b := w.find(ui.RoleProgressBar, "Малый").Bounds; b.W() != 24 {
		t.Errorf("small circular %v", b)
	}
	// The indeterminate one keeps drawing.
	w.frame()
	if _, ok := w.Wake(); !ok {
		t.Error("the indeterminate indicator asks for no frames")
	}
	// A new value moves there smoothly: the screen reader hears it at
	// once, the bar takes 300 ms.
	v = 0.8
	w.Invalidate()
	w.frame()
	if n := w.find(ui.RoleProgressBar, "Загрузка"); n.Range.Now != 0.8 {
		t.Errorf("value %v", n.Range)
	}
}

// pixel returns the color at x, y of a frame.
func pixel(w *win, width, height int, x, y float32) color.RGBA {
	return render(w.frame(), width, height).At(int(x), int(y)).(color.RGBA)
}

func same(c color.RGBA, p paint.Color) bool {
	d := func(a, b uint8) bool { return a-b < 8 || b-a < 8 }
	return d(c.R, p.R()) && d(c.G, p.G()) && d(c.B, p.B())
}

func TestProgressRTL(t *testing.T) {
	rtl := false
	w := newWin(t, themed(func() ui.Node {
		return ui.Provide(ui.Locale{RTL: rtl}, ui.Column(ui.Row(m3.Progress{Value: 0.25})))
	}), 300, 100, false)
	c := theme.Default(false).Colors
	// The bar is at 16..256, y 16..20: the active quarter is at the start.
	if p := pixel(w, 300, 100, 30, 18); !same(p, c.Primary) {
		t.Errorf("LTR start %v, want primary", p)
	}
	if p := pixel(w, 300, 100, 200, 18); !same(p, c.SurfaceContainerHighest) {
		t.Errorf("LTR end %v, want the track", p)
	}
	rtl = true
	w.Invalidate()
	if p := pixel(w, 300, 100, 242, 18); !same(p, c.Primary) {
		t.Errorf("RTL start %v, want primary at the right", p)
	}
}

func TestProgressSnapshot(t *testing.T) {
	w := newWin(t, themed(func() ui.Node {
		col := ui.Column(
			ui.Row(m3.Progress{Value: 0}),
			ui.Row(m3.Progress{Value: 0.6}),
			ui.Row(m3.Progress{Indeterminate: true}),
			ui.Row(
				m3.Progress{Kind: m3.CircularProgress, Value: 0.3},
				m3.Progress{Kind: m3.CircularProgress, Value: 1},
				m3.Progress{Kind: m3.CircularProgress, Indeterminate: true},
			),
		)
		col.Gap = 16
		return col
	}), 300, 180, false)
	w.now = 700 * time.Millisecond // a fixed moment of the indeterminate motion
	snapshot(t, "progress", render(w.frame(), 300, 180))
}

func TestBadge(t *testing.T) {
	rtl := false
	w := newWin(t, fn(func() ui.Node {
		return ui.Provide(ui.Locale{RTL: rtl}, ui.Column(
			m3.Badged{Child: m3.Icon{Icon: icons.Mail}, Badge: m3.Badge{Count: 1200}},
			m3.Badged{Child: m3.Icon{Icon: icons.Mail}, Badge: m3.Badge{Count: 120, Max: 99}},
			m3.Badged{Child: m3.Icon{Icon: icons.Notifications}, Badge: m3.Badge{Dot: true}},
			m3.Badged{Child: m3.Icon{Icon: icons.Notifications}, Badge: m3.Badge{Dot: true, Label: "Есть новые"}},
			m3.Badged{Child: m3.Icon{Icon: icons.Mail}, Badge: m3.Badge{}},
			m3.IconButton{Icon: icons.Mail, Label: "Почта", Badge: m3.Badge{Count: 3, Label: "3 новых"}},
		))
	}), 300, 300, false)
	s := w.Semantics().String()
	for _, want := range []string{`text "999+"`, `text "99+"`, `text "Есть новые"`, `button "Почта" (3 новых)`} {
		if !strings.Contains(s, want) {
			t.Errorf("no %s in\n%s", want, s)
		}
	}
	if strings.Count(s, "text") != 3 {
		t.Errorf("a dot without a label, or an empty badge, speaks:\n%s", s)
	}
	b := w.find(ui.RoleText, "999+").Bounds
	if b.X0 != 12 || b.Y0 != -4 || b.H() != 16 || b.W() < 24 {
		t.Errorf("count badge at %v", b)
	}
	d := w.find(ui.RoleText, "Есть новые").Bounds
	if d.X0 != 18 || d.W() != 6 {
		t.Errorf("dot at %v", d)
	}
	rtl = true
	w.Invalidate()
	w.frame()
	// The column is at the right in RTL: icons at 276..300.
	if b := w.find(ui.RoleText, "999+").Bounds; b.X1 != 276+12 {
		t.Errorf("RTL count badge at %v", b)
	}
}

// TestStatusIndicator draws the statuses, which differ in shape, and
// names them to screen readers when labeled.
func TestStatusIndicator(t *testing.T) {
	w := newWin(t, themed(func() ui.Node {
		row := func(s m3.Status, label string) ui.Node {
			r := ui.Row(m3.StatusIndicator{Status: s, Label: label}, m3.StatusIndicator{Status: s, Size: 24},
				m3.Text{Text: label, Style: m3.BodyMedium})
			r.Gap, r.Cross = 8, ui.CrossCenter
			return r
		}
		col := ui.Column(row(m3.StatusOK, "В сети"), row(m3.StatusOff, "Не в сети"), row(m3.StatusBusy, "Подключение"),
			row(m3.StatusWarning, "Медленно"), row(m3.StatusError, "Ошибка"))
		col.Gap = 8
		return ui.Pad(ui.All(8), col)
	}), 200, 180, false)
	if w.find(ui.RoleImage, "Подключение") == nil {
		t.Fatalf("labeled status not named:\n%s", w.Semantics())
	}
	if s := w.Semantics().String(); strings.Count(s, "image") != 5 {
		t.Errorf("unlabeled statuses speak:\n%s", s)
	}
	if _, ok := w.Wake(); !ok {
		t.Error("busy does not turn")
	}
	snapshot(t, "status", render(w.frame(), 200, 180))
}
