package theme

import (
	"testing"
	"time"

	"github.com/mago-ui/mago/paint"
	"github.com/mago-ui/mago/text"
	"github.com/mago-ui/mago/ui"
)

func TestBaseline(t *testing.T) {
	// The M3 baseline seed through tonal spot, as in the MCU tests.
	l, d := Default(false).Colors, Default(true).Colors
	for _, c := range []struct {
		name      string
		got, want paint.Color
	}{
		{"light primary", l.Primary, 0xff65558f}, {"light secondary", l.Secondary, 0xff625b71},
		{"light tertiary", l.Tertiary, 0xff7e5260}, {"light surface", l.Surface, 0xfffdf7ff},
		{"light on surface", l.OnSurface, 0xff1d1b20},
		{"dark primary", d.Primary, 0xffcfbdfe}, {"dark secondary", d.Secondary, 0xffcbc2db},
		{"dark tertiary", d.Tertiary, 0xffefb8c8}, {"dark surface", d.Surface, 0xff141218},
		{"dark on surface", d.OnSurface, 0xffe6e0e9},
	} {
		if c.got != c.want {
			t.Errorf("%s = %08x, want %08x", c.name, uint32(c.got), uint32(c.want))
		}
	}
	if New(Options{}) != Default(false) {
		t.Error("New is not cached")
	}
	if hc := New(Options{Contrast: ContrastHigh}).Colors; hc.Primary == l.Primary {
		t.Error("high contrast changes nothing")
	}
}

type fn func() ui.Node

func (f fn) Build() ui.Node { return f() }

func TestAnimated(t *testing.T) {
	th := Default(false)
	var seen []paint.Color
	w := ui.NewWindow(fn(func() ui.Node {
		return Animated(th, ui.Builder(func(cx *ui.Ctx) ui.Node {
			seen = append(seen, Of(cx).Colors.Surface)
			return nil
		}))
	}), &ui.Env{Fonts: text.NewFonts()})
	w.Resize(ui.Size{W: 100, H: 100}, 1)
	now := time.Second
	w.Frame(now)
	if seen[len(seen)-1] != th.Colors.Surface {
		t.Fatal("first theme not provided")
	}

	// Change to dark: frames come by themselves until the end.
	th = Default(true)
	w.Invalidate()
	seen = seen[:0]
	frames := 0
	for w.NeedsFrame() && frames < 100 {
		now += 16 * time.Millisecond
		w.Frame(now)
		frames++
	}
	if got := seen[len(seen)-1]; got != th.Colors.Surface {
		t.Errorf("ends at %08x, want %08x", uint32(got), uint32(th.Colors.Surface))
	}
	// About ThemeChange / 16 ms frames, with colors in between.
	if want := int(th.Motion.ThemeChange / (16 * time.Millisecond)); frames < want-2 || frames > want+3 {
		t.Errorf("%d frames for a %v transition", frames, th.Motion.ThemeChange)
	}
	mid := seen[len(seen)/3]
	if mid == Default(false).Colors.Surface || mid == th.Colors.Surface {
		t.Errorf("no color in between: %08x", uint32(mid))
	}

	// Reduced motion: at once.
	w.Env().ReduceMotion = true
	th = Default(false)
	w.Invalidate()
	now += 16 * time.Millisecond
	w.Frame(now)
	if w.NeedsFrame() || seen[len(seen)-1] != th.Colors.Surface {
		t.Error("the change was animated under ReduceMotion")
	}
}

func BenchmarkNewScheme(b *testing.B) {
	for i := range b.N {
		NewColorScheme(paint.Color(0xFF000000|uint32(i*7919)&0xFFFFFF), i%2 == 0, TonalSpot, 0)
	}
}
