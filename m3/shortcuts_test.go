package m3_test

import (
	"image/color"
	"testing"
	"time"

	"github.com/mago-ui/mago/m3"
	"github.com/mago-ui/mago/m3/icons"
	"github.com/mago-ui/mago/paint"
	"github.com/mago-ui/mago/theme"
	"github.com/mago-ui/mago/ui"
	"github.com/mago-ui/mago/ui/key"
)

// Menus write their keys as the platform does, and a Control click on
// macOS opens a context menu.
func TestMenuKeysAndControlClick(t *testing.T) {
	for _, c := range []struct{ os, label string }{
		{"darwin", "Копировать ⌘C"}, {"linux", "Копировать Ctrl+C"},
		{"windows", "Копировать Ctrl+C"},
	} {
		clicks := 0
		w := newWin(t, themed(func() ui.Node {
			return m3.ContextMenu{Items: []m3.MenuItem{{Label: "Копировать", Keys: ui.Shortcut{Command: ui.CommandCopy}}},
				Child: ui.Box{Width: 300, Height: 200, Child: m3.Button{Label: "Внутри", OnClick: func() { clicks++ }}}}
		}), 500, 400, false)
		w.Env().Behavior = ui.BehaviorFor(c.os)
		x, y := center(w.find(ui.RoleButton, "Внутри"))
		w.Event(ui.PointerEvent{Kind: ui.PointerPress, Pos: paint.Pt(x, y), Button: ui.ButtonLeft, Buttons: ui.ButtonLeft, Mods: key.ModCtrl, Time: w.now})
		w.Event(ui.PointerEvent{Kind: ui.PointerRelease, Pos: paint.Pt(x, y), Button: ui.ButtonLeft, Mods: key.ModCtrl, Time: w.now})
		w.frame()
		w.frame()
		opened := w.find(ui.RoleMenu, "") != nil
		if mac := c.os == "darwin"; opened != mac || clicks == 1 == mac {
			t.Errorf("%s: Control click opened the menu %v, clicked the button %d times", c.os, opened, clicks)
		}
		if !opened {
			w.Act(w.find(ui.RoleButton, "Внутри").ID, ui.ActionFocus)
			w.Event(ui.KeyEvent{Key: key.F10, Mods: key.ModShift, Pressed: true, Time: w.now})
			w.frame()
			w.frame()
		}
		if w.find(ui.RoleMenuItem, c.label) == nil {
			t.Errorf("%s: no item %q\n%s", c.os, c.label, w.Semantics())
		}
	}
}

// A tooltip adds its keys after the text: wider for «(Ctrl+S)» than
// for «(⌘S)».
func TestTooltipKeys(t *testing.T) {
	inverse := theme.Default(false).Colors.InverseSurface
	width := func(os string, keys ui.Shortcut) int {
		w := newWin(t, themed(func() ui.Node {
			return ui.Column(m3.Tooltip{Text: "Сохранить", Keys: keys,
				Child: m3.IconButton{Icon: icons.Save, Label: "Сохранить", OnClick: func() {}}})
		}), 400, 200, false)
		w.Env().Behavior = ui.BehaviorFor(os)
		b := w.find(ui.RoleButton, "Сохранить").Bounds
		w.Event(ui.PointerEvent{Kind: ui.PointerMove, Pos: paint.Pt((b.X0+b.X1)/2, (b.Y0+b.Y1)/2), Time: w.now})
		w.frame()
		w.now += 600 * time.Millisecond
		w.frame()
		w.animate()
		img := render(w.frame(), 400, 200)
		n := 0
		for x := 0; x < 400; x++ {
			if c := img.At(x, int(b.Y1+8)).(color.RGBA); c.R == inverse.R() && c.G == inverse.G() && c.B == inverse.B() {
				n++
			}
		}
		return n
	}
	plain := width("linux", ui.Shortcut{})
	mac := width("darwin", ui.Shortcut{Command: ui.CommandSave})
	lin := width("linux", ui.Shortcut{Command: ui.CommandSave})
	if plain == 0 || !(plain < mac && mac < lin) {
		t.Errorf("tooltip widths: plain %d, «(⌘S)» %d, «(Ctrl+S)» %d", plain, mac, lin)
	}
}
