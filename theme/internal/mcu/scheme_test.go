package mcu

import (
	"fmt"
	"reflect"
	"testing"
)

type schemeCase struct {
	test     string
	variant  Variant
	seed     uint32
	dark     bool
	contrast float64
	role     string
	want     uint32
}

// TestSwiftSchemes checks the colors the Swift tests of the original
// expect (swift_cases_test.go is generated from them).
func TestSwiftSchemes(t *testing.T) {
	roles := reflect.ValueOf(MaterialColors).Elem()
	failed := map[string]int{}
	for _, c := range swiftCases {
		f := roles.FieldByName(c.role)
		if !f.IsValid() {
			t.Fatalf("%s: no role %s", c.test, c.role)
		}
		s := NewScheme(HctFromInt(c.seed), c.variant, c.dark, c.contrast)
		if got := f.Interface().(*DynamicColor).Argb(s); got != c.want {
			failed[fmt.Sprintf("%v", c.variant)]++
			t.Errorf("%s: %s = %08x, want %08x", c.test, c.role, got, c.want)
		}
	}
	if len(failed) > 0 {
		t.Logf("failures by variant: %v", failed)
	}
}

// TestPaletteTones is from palettes_test.dart.
func TestPaletteTones(t *testing.T) {
	p := PaletteFromHct(HctFromInt(0xff0000ff))
	for tone, want := range map[float64]uint32{
		0: 0xff000000, 10: 0xff00006e, 20: 0xff0001ac, 30: 0xff0000ef, 40: 0xff343dff,
		50: 0xff5a64ff, 60: 0xff7c84ff, 70: 0xff9da3ff, 80: 0xffbec2ff, 90: 0xffe0e0ff,
		95: 0xfff1efff, 99: 0xfffffbff, 100: 0xffffffff, 3: 0xff00003c,
	} {
		if got := p.Tone(tone); got != want {
			t.Errorf("tone %g: %08x, want %08x", tone, got, want)
		}
	}
}

// TestContrast is from dynamic_color_test.ts: text on its surface keeps
// 4.5:1 (3:1 at reduced contrast) in every scheme.
func TestContrast(t *testing.T) {
	r := MaterialColors
	pairs := [][2]*DynamicColor{
		{r.OnPrimary, r.Primary}, {r.OnPrimaryContainer, r.PrimaryContainer},
		{r.OnSecondary, r.Secondary}, {r.OnSecondaryContainer, r.SecondaryContainer},
		{r.OnTertiary, r.Tertiary}, {r.OnTertiaryContainer, r.TertiaryContainer},
		{r.OnError, r.Error}, {r.OnErrorContainer, r.ErrorContainer},
		{r.OnBackground, r.Background},
		{r.OnSurfaceVariant, r.SurfaceBright}, {r.OnSurfaceVariant, r.SurfaceDim},
	}
	for _, seed := range []uint32{0xffff0000, 0xffffff00, 0xff00ff00, 0xff0000ff} {
		for _, level := range []float64{-1, -0.75, -0.5, -0.25, 0, 0.25, 0.5, 0.75, 1} {
			for _, dark := range []bool{false, true} {
				for _, v := range []Variant{Content, Expressive, Fidelity, Monochrome, Neutral, TonalSpot, Vibrant} {
					s := NewScheme(HctFromInt(seed), v, dark, level)
					need := 4.5
					if level < 0 {
						need = 3
					}
					for _, p := range pairs {
						if c := ratioOfTones(p[0].Hct(s).Tone(), p[1].Hct(s).Tone()); c < need {
							t.Errorf("seed %08x variant %d dark %v level %g: %s on %s is %.2f",
								seed, v, dark, level, p[0].Name, p[1].Name, c)
						}
					}
				}
			}
		}
	}
}
