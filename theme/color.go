package theme

import (
	"github.com/mago-ui/mago/paint"
	"github.com/mago-ui/mago/theme/internal/mcu"
)

// ColorScheme holds the color roles of Material 3.
type ColorScheme struct {
	Primary, OnPrimary, PrimaryContainer, OnPrimaryContainer, InversePrimary paint.Color
	Secondary, OnSecondary, SecondaryContainer, OnSecondaryContainer         paint.Color
	Tertiary, OnTertiary, TertiaryContainer, OnTertiaryContainer             paint.Color
	Error, OnError, ErrorContainer, OnErrorContainer                         paint.Color

	Surface, SurfaceDim, SurfaceBright, OnSurface                 paint.Color
	SurfaceContainerLowest, SurfaceContainerLow, SurfaceContainer paint.Color
	SurfaceContainerHigh, SurfaceContainerHighest                 paint.Color
	SurfaceVariant, OnSurfaceVariant                              paint.Color
	InverseSurface, InverseOnSurface                              paint.Color
	Background, OnBackground                                      paint.Color
	Outline, OutlineVariant, Shadow, Scrim, SurfaceTint           paint.Color

	PrimaryFixed, PrimaryFixedDim, OnPrimaryFixed, OnPrimaryFixedVariant         paint.Color
	SecondaryFixed, SecondaryFixedDim, OnSecondaryFixed, OnSecondaryFixedVariant paint.Color
	TertiaryFixed, TertiaryFixedDim, OnTertiaryFixed, OnTertiaryFixedVariant     paint.Color
}

// Variant is the style of a scheme made from a seed color.
type Variant int

// Variants, as in Material Color Utilities.
const (
	// TonalSpot is the default: calm colors of the seed's hue.
	TonalSpot Variant = iota
	// Neutral is nearly gray.
	Neutral
	// Vibrant is as colorful as the hue allows.
	Vibrant
	// Expressive rotates hues for playful contrast.
	Expressive
	// Fidelity keeps the seed color itself as primary container.
	Fidelity
	// Content is like Fidelity, for colors taken from content (images).
	Content
	// Monochrome is grayscale.
	Monochrome
	// Rainbow and FruitSalad are playful variants.
	Rainbow
	FruitSalad
)

var mcuVariants = map[Variant]mcu.Variant{
	TonalSpot: mcu.TonalSpot, Neutral: mcu.Neutral, Vibrant: mcu.Vibrant, Expressive: mcu.Expressive,
	Fidelity: mcu.Fidelity, Content: mcu.Content, Monochrome: mcu.Monochrome, Rainbow: mcu.Rainbow,
	FruitSalad: mcu.FruitSalad,
}

// Contrast levels of a scheme: -1 to 1, 0 is standard.
const (
	ContrastReduced  = -1.0
	ContrastStandard = 0.0
	ContrastMedium   = 0.5
	ContrastHigh     = 1.0
)

// NewColorScheme makes the scheme of a seed color, the way dynamic color
// does on Android: every role in the tones that keep text readable at
// the contrast level asked for.
func NewColorScheme(seed paint.Color, dark bool, v Variant, contrast float64) ColorScheme {
	s := mcu.NewScheme(mcu.HctFromInt(uint32(seed)|0xFF000000), mcuVariants[v], dark, contrast)
	r := mcu.MaterialColors
	var c ColorScheme
	for _, m := range []struct {
		dst  *paint.Color
		role *mcu.DynamicColor
	}{
		{&c.Primary, r.Primary}, {&c.OnPrimary, r.OnPrimary}, {&c.PrimaryContainer, r.PrimaryContainer},
		{&c.OnPrimaryContainer, r.OnPrimaryContainer}, {&c.InversePrimary, r.InversePrimary},
		{&c.Secondary, r.Secondary}, {&c.OnSecondary, r.OnSecondary}, {&c.SecondaryContainer, r.SecondaryContainer},
		{&c.OnSecondaryContainer, r.OnSecondaryContainer},
		{&c.Tertiary, r.Tertiary}, {&c.OnTertiary, r.OnTertiary}, {&c.TertiaryContainer, r.TertiaryContainer},
		{&c.OnTertiaryContainer, r.OnTertiaryContainer},
		{&c.Error, r.Error}, {&c.OnError, r.OnError}, {&c.ErrorContainer, r.ErrorContainer},
		{&c.OnErrorContainer, r.OnErrorContainer},
		{&c.Surface, r.Surface}, {&c.SurfaceDim, r.SurfaceDim}, {&c.SurfaceBright, r.SurfaceBright},
		{&c.OnSurface, r.OnSurface},
		{&c.SurfaceContainerLowest, r.SurfaceContainerLowest}, {&c.SurfaceContainerLow, r.SurfaceContainerLow},
		{&c.SurfaceContainer, r.SurfaceContainer}, {&c.SurfaceContainerHigh, r.SurfaceContainerHigh},
		{&c.SurfaceContainerHighest, r.SurfaceContainerHighest},
		{&c.SurfaceVariant, r.SurfaceVariant}, {&c.OnSurfaceVariant, r.OnSurfaceVariant},
		{&c.InverseSurface, r.InverseSurface}, {&c.InverseOnSurface, r.InverseOnSurface},
		{&c.Background, r.Background}, {&c.OnBackground, r.OnBackground},
		{&c.Outline, r.Outline}, {&c.OutlineVariant, r.OutlineVariant}, {&c.Shadow, r.Shadow},
		{&c.Scrim, r.Scrim}, {&c.SurfaceTint, r.SurfaceTint},
		{&c.PrimaryFixed, r.PrimaryFixed}, {&c.PrimaryFixedDim, r.PrimaryFixedDim},
		{&c.OnPrimaryFixed, r.OnPrimaryFixed}, {&c.OnPrimaryFixedVariant, r.OnPrimaryFixedVariant},
		{&c.SecondaryFixed, r.SecondaryFixed}, {&c.SecondaryFixedDim, r.SecondaryFixedDim},
		{&c.OnSecondaryFixed, r.OnSecondaryFixed}, {&c.OnSecondaryFixedVariant, r.OnSecondaryFixedVariant},
		{&c.TertiaryFixed, r.TertiaryFixed}, {&c.TertiaryFixedDim, r.TertiaryFixedDim},
		{&c.OnTertiaryFixed, r.OnTertiaryFixed}, {&c.OnTertiaryFixedVariant, r.OnTertiaryFixedVariant},
	} {
		*m.dst = paint.Color(m.role.Argb(s))
	}
	return c
}

// lerpColors interpolates every role of two schemes in sRGB.
func lerpColors(a, b *ColorScheme, t float32) ColorScheme {
	out := *a
	pa := colorFields(a)
	pb := colorFields(b)
	po := colorFields(&out)
	for i := range po {
		*po[i] = LerpColor(*pa[i], *pb[i], t)
	}
	return out
}

// colorFields returns pointers to every role, in order.
func colorFields(c *ColorScheme) []*paint.Color {
	return []*paint.Color{
		&c.Primary, &c.OnPrimary, &c.PrimaryContainer, &c.OnPrimaryContainer, &c.InversePrimary,
		&c.Secondary, &c.OnSecondary, &c.SecondaryContainer, &c.OnSecondaryContainer,
		&c.Tertiary, &c.OnTertiary, &c.TertiaryContainer, &c.OnTertiaryContainer,
		&c.Error, &c.OnError, &c.ErrorContainer, &c.OnErrorContainer,
		&c.Surface, &c.SurfaceDim, &c.SurfaceBright, &c.OnSurface,
		&c.SurfaceContainerLowest, &c.SurfaceContainerLow, &c.SurfaceContainer,
		&c.SurfaceContainerHigh, &c.SurfaceContainerHighest,
		&c.SurfaceVariant, &c.OnSurfaceVariant, &c.InverseSurface, &c.InverseOnSurface,
		&c.Background, &c.OnBackground, &c.Outline, &c.OutlineVariant, &c.Shadow, &c.Scrim, &c.SurfaceTint,
		&c.PrimaryFixed, &c.PrimaryFixedDim, &c.OnPrimaryFixed, &c.OnPrimaryFixedVariant,
		&c.SecondaryFixed, &c.SecondaryFixedDim, &c.OnSecondaryFixed, &c.OnSecondaryFixedVariant,
		&c.TertiaryFixed, &c.TertiaryFixedDim, &c.OnTertiaryFixed, &c.OnTertiaryFixedVariant,
	}
}

// LerpColor interpolates two colors in sRGB, alpha included.
func LerpColor(a, b paint.Color, t float32) paint.Color {
	mix := func(x, y uint8) uint8 { return uint8(float32(x) + (float32(y)-float32(x))*t + 0.5) }
	return paint.RGBA(mix(a.R(), b.R()), mix(a.G(), b.G()), mix(a.B(), b.B()), mix(a.A(), b.A()))
}

// Over blends c with opacity a over base: a state layer over a
// container.
func Over(base, c paint.Color, a float32) paint.Color {
	if base.A() == 0 {
		return c.WithAlpha(a)
	}
	return LerpColor(base, c.WithAlpha(1), a)
}
