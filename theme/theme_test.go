package theme

import (
	"math"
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

func TestCustom(t *testing.T) {
	orange := paint.Hex(0xB26A00)
	for _, dark := range []bool{false, true} {
		th := New(Options{Dark: dark})
		cc := Custom(th, orange)
		bg := th.Colors.Surface
		if r := contrastRatio(cc.Color, bg); r < 4.5 {
			t.Errorf("dark %v: the color on the surface has contrast %.2f", dark, r)
		}
		if r := contrastRatio(cc.OnContainer, cc.Container); r < 4.5 {
			t.Errorf("dark %v: on container contrast %.2f", dark, r)
		}
	}
}

// contrastRatio is the WCAG contrast of two colors.
func contrastRatio(a, b paint.Color) float64 {
	l := func(c paint.Color) float64 {
		ch := func(v uint8) float64 {
			x := float64(v) / 255
			if x <= 0.04045 {
				return x / 12.92
			}
			return math.Pow((x+0.055)/1.055, 2.4)
		}
		return 0.2126*ch(c.R()) + 0.7152*ch(c.G()) + 0.0722*ch(c.B())
	}
	la, lb := l(a), l(b)
	if la < lb {
		la, lb = lb, la
	}
	return (la + 0.05) / (lb + 0.05)
}

func TestFontsAndScale(t *testing.T) {
	th := New(Options{Font: "Inter", BrandFont: "Unbounded", MonoFont: "JetBrains Mono"})
	ty := th.Type
	if ty.DisplayLarge.Family != "Unbounded" || ty.HeadlineSmall.Family != "Unbounded" || ty.TitleLarge.Family != "Unbounded" {
		t.Errorf("brand typeface not on display, headline, title large: %q %q %q",
			ty.DisplayLarge.Family, ty.HeadlineSmall.Family, ty.TitleLarge.Family)
	}
	if ty.TitleMedium.Family != "Inter" || ty.BodyMedium.Family != "Inter" || ty.Mono.Family != "JetBrains Mono" {
		t.Errorf("plain and mono: %q %q %q", ty.TitleMedium.Family, ty.BodyMedium.Family, ty.Mono.Family)
	}
	if New(Options{}).Type.Mono.Family != "monospace" {
		t.Error("Mono is not monospace by default")
	}
	s := th.Scaled(1.5)
	if s.Type.BodyLarge.Size != 24 || s.Type.BodyLarge.LineHeight != 36 || s.Type.BodyLarge.Tracking != 0.75 {
		t.Errorf("scaled body large %+v", s.Type.BodyLarge)
	}
	if th.Scaled(1) != th || th.Scaled(1.5) != s {
		t.Error("Scaled does not reuse")
	}
	if th.Type.BodyLarge.Size != 16 {
		t.Error("Scaled changed the theme")
	}
}

// TestProvideScale lays out text in a window whose user asked for larger
// text.
func TestProvideScale(t *testing.T) {
	var sizes []float32
	for _, scale := range []float32{0, 1.5} {
		root := fn(func() ui.Node {
			return Provide(Default(false), ui.Builder(func(cx *ui.Ctx) ui.Node {
				sizes = append(sizes, Of(cx).Type.BodyMedium.Size)
				return ui.Box{}
			}))
		})
		w := ui.NewWindow(root, &ui.Env{Fonts: text.NewFonts(), TextScale: scale})
		w.Resize(ui.Size{W: 100, H: 100}, 1)
		w.Frame(0)
	}
	if len(sizes) != 2 || sizes[0] != 14 || sizes[1] != 21 {
		t.Errorf("body medium sizes %v, want 14 then 21", sizes)
	}
}
