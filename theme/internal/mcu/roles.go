package mcu

// color_spec_2021.ts and material_dynamic_colors.ts: the color roles of
// Material 3.

// Roles are the color roles of the 2021 spec.
type Roles struct {
	PrimaryPaletteKeyColor, SecondaryPaletteKeyColor, TertiaryPaletteKeyColor   *DynamicColor
	NeutralPaletteKeyColor, NeutralVariantPaletteKeyColor, ErrorPaletteKeyColor *DynamicColor

	Background, OnBackground                                                 *DynamicColor
	Surface, SurfaceDim, SurfaceBright                                       *DynamicColor
	SurfaceContainerLowest, SurfaceContainerLow, SurfaceContainer            *DynamicColor
	SurfaceContainerHigh, SurfaceContainerHighest                            *DynamicColor
	OnSurface, SurfaceVariant, OnSurfaceVariant                              *DynamicColor
	InverseSurface, InverseOnSurface, Outline, OutlineVariant                *DynamicColor
	Shadow, Scrim, SurfaceTint                                               *DynamicColor
	Primary, OnPrimary, PrimaryContainer, OnPrimaryContainer, InversePrimary *DynamicColor
	Secondary, OnSecondary, SecondaryContainer, OnSecondaryContainer         *DynamicColor
	Tertiary, OnTertiary, TertiaryContainer, OnTertiaryContainer             *DynamicColor
	Error, OnError, ErrorContainer, OnErrorContainer                         *DynamicColor
	PrimaryFixed, PrimaryFixedDim, OnPrimaryFixed, OnPrimaryFixedVariant     *DynamicColor
	SecondaryFixed, SecondaryFixedDim, OnSecondaryFixed                      *DynamicColor
	OnSecondaryFixedVariant                                                  *DynamicColor
	TertiaryFixed, TertiaryFixedDim, OnTertiaryFixed, OnTertiaryFixedVariant *DynamicColor
}

// MaterialColors are the roles; their colors come from a DynamicScheme.
var MaterialColors = newRoles()

func isFidelity(s *DynamicScheme) bool   { return s.Variant == Fidelity || s.Variant == Content }
func isMonochrome(s *DynamicScheme) bool { return s.Variant == Monochrome }

func pick(cond bool, a, b float64) float64 {
	if cond {
		return a
	}
	return b
}

func findDesiredChromaByTone(hue, chroma, tone float64, byDecreasingTone bool) float64 {
	answer := tone
	closest := HctFrom(hue, chroma, tone)
	if closest.chroma < chroma {
		peak := closest.chroma
		for closest.chroma < chroma {
			answer += pick(byDecreasingTone, -1, 1)
			potential := HctFrom(hue, chroma, answer)
			if peak > potential.chroma || abs64(potential.chroma-chroma) < 0.4 {
				break
			}
			if abs64(potential.chroma-chroma) < abs64(closest.chroma-chroma) {
				closest = potential
			}
			peak = max(peak, potential.chroma)
		}
	}
	return answer
}

func abs64(x float64) float64 {
	if x < 0 {
		return -x
	}
	return x
}

func newRoles() *Roles {
	r := &Roles{}
	primary := func(s *DynamicScheme) *TonalPalette { return s.PrimaryPalette }
	secondary := func(s *DynamicScheme) *TonalPalette { return s.SecondaryPalette }
	tertiary := func(s *DynamicScheme) *TonalPalette { return s.TertiaryPalette }
	neutral := func(s *DynamicScheme) *TonalPalette { return s.NeutralPalette }
	neutralVariant := func(s *DynamicScheme) *TonalPalette { return s.NeutralVariantPalette }
	errorP := func(s *DynamicScheme) *TonalPalette { return s.ErrorPalette }
	// dark returns d in dark schemes and l in light ones.
	dark := func(d, l float64) func(*DynamicScheme) float64 {
		return func(s *DynamicScheme) float64 { return pick(s.IsDark, d, l) }
	}
	darkCurve := func(d float64, l contrastCurve) func(*DynamicScheme) float64 {
		return func(s *DynamicScheme) float64 { return pick(s.IsDark, d, l.get(s.ContrastLevel)) }
	}
	lightCurve := func(d contrastCurve, l float64) func(*DynamicScheme) float64 {
		return func(s *DynamicScheme) float64 { return pick(s.IsDark, d.get(s.ContrastLevel), l) }
	}
	curves := func(d, l contrastCurve) func(*DynamicScheme) float64 {
		return func(s *DynamicScheme) float64 {
			if s.IsDark {
				return d.get(s.ContrastLevel)
			}
			return l.get(s.ContrastLevel)
		}
	}
	highestSurface := func(s *DynamicScheme) *DynamicColor {
		if s.IsDark {
			return r.SurfaceBright
		}
		return r.SurfaceDim
	}
	is := func(c **DynamicColor) func(*DynamicScheme) *DynamicColor {
		return func(*DynamicScheme) *DynamicColor { return *c }
	}
	curve := func(low, normal, medium, high float64) *contrastCurve {
		return &contrastCurve{low, normal, medium, high}
	}
	pair := func(a, b **DynamicColor, polarity tonePolarity, together bool) func() toneDeltaPair {
		return func() toneDeltaPair { return toneDeltaPair{*a, *b, 10, polarity, together} }
	}
	key := func(name string, p func(*DynamicScheme) *TonalPalette) *DynamicColor {
		return &DynamicColor{Name: name, palette: p, tone: func(s *DynamicScheme) float64 { return p(s).KeyColor.tone }}
	}
	surface := func(name string, tone func(*DynamicScheme) float64) *DynamicColor {
		return &DynamicColor{Name: name, palette: neutral, tone: tone, isBackground: true}
	}

	r.PrimaryPaletteKeyColor = key("primary_palette_key_color", primary)
	r.SecondaryPaletteKeyColor = key("secondary_palette_key_color", secondary)
	r.TertiaryPaletteKeyColor = key("tertiary_palette_key_color", tertiary)
	r.NeutralPaletteKeyColor = key("neutral_palette_key_color", neutral)
	r.NeutralVariantPaletteKeyColor = key("neutral_variant_palette_key_color", neutralVariant)
	r.ErrorPaletteKeyColor = key("error_palette_key_color", errorP)

	r.Background = surface("background", dark(6, 98))
	r.OnBackground = &DynamicColor{Name: "on_background", palette: neutral, tone: dark(90, 10),
		background: is(&r.Background), contrastCurve: curve(3, 3, 4.5, 7)}
	r.Surface = surface("surface", dark(6, 98))
	r.SurfaceDim = surface("surface_dim", darkCurve(6, contrastCurve{87, 87, 80, 75}))
	r.SurfaceBright = surface("surface_bright", lightCurve(contrastCurve{24, 24, 29, 34}, 98))
	r.SurfaceContainerLowest = surface("surface_container_lowest", lightCurve(contrastCurve{4, 4, 2, 0}, 100))
	r.SurfaceContainerLow = surface("surface_container_low", curves(contrastCurve{10, 10, 11, 12}, contrastCurve{96, 96, 96, 95}))
	r.SurfaceContainer = surface("surface_container", curves(contrastCurve{12, 12, 16, 20}, contrastCurve{94, 94, 92, 90}))
	r.SurfaceContainerHigh = surface("surface_container_high", curves(contrastCurve{17, 17, 21, 25}, contrastCurve{92, 92, 88, 85}))
	r.SurfaceContainerHighest = surface("surface_container_highest", curves(contrastCurve{22, 22, 26, 30}, contrastCurve{90, 90, 84, 80}))
	r.OnSurface = &DynamicColor{Name: "on_surface", palette: neutral, tone: dark(90, 10),
		background: highestSurface, contrastCurve: curve(4.5, 7, 11, 21)}
	r.SurfaceVariant = &DynamicColor{Name: "surface_variant", palette: neutralVariant, tone: dark(30, 90), isBackground: true}
	r.OnSurfaceVariant = &DynamicColor{Name: "on_surface_variant", palette: neutralVariant, tone: dark(80, 30),
		background: highestSurface, contrastCurve: curve(3, 4.5, 7, 11)}
	r.InverseSurface = surface("inverse_surface", dark(90, 20))
	r.InverseOnSurface = &DynamicColor{Name: "inverse_on_surface", palette: neutral, tone: dark(20, 95),
		background: is(&r.InverseSurface), contrastCurve: curve(4.5, 7, 11, 21)}
	r.Outline = &DynamicColor{Name: "outline", palette: neutralVariant, tone: dark(60, 50),
		background: highestSurface, contrastCurve: curve(1.5, 3, 4.5, 7)}
	r.OutlineVariant = &DynamicColor{Name: "outline_variant", palette: neutralVariant, tone: dark(30, 80),
		background: highestSurface, contrastCurve: curve(1, 1, 3, 4.5)}
	r.Shadow = &DynamicColor{Name: "shadow", palette: neutral, tone: dark(0, 0)}
	r.Scrim = &DynamicColor{Name: "scrim", palette: neutral, tone: dark(0, 0)}
	r.SurfaceTint = &DynamicColor{Name: "surface_tint", palette: primary, tone: dark(80, 40), isBackground: true}

	// Accent roles: tone(s, monochrome dark, monochrome light, dark, light).
	mono := func(md, ml, d, l float64) func(*DynamicScheme) float64 {
		return func(s *DynamicScheme) float64 {
			if isMonochrome(s) {
				return pick(s.IsDark, md, ml)
			}
			return pick(s.IsDark, d, l)
		}
	}

	r.Primary = &DynamicColor{Name: "primary", palette: primary, tone: mono(100, 0, 80, 40), isBackground: true,
		background: highestSurface, contrastCurve: curve(3, 4.5, 7, 7),
		toneDeltaPair: pair(&r.PrimaryContainer, &r.Primary, nearer, false)}
	r.OnPrimary = &DynamicColor{Name: "on_primary", palette: primary, tone: mono(10, 90, 20, 100),
		background: is(&r.Primary), contrastCurve: curve(4.5, 7, 11, 21)}
	r.PrimaryContainer = &DynamicColor{Name: "primary_container", palette: primary, isBackground: true,
		tone: func(s *DynamicScheme) float64 {
			switch {
			case isFidelity(s):
				return s.SourceColorHct.tone
			case isMonochrome(s):
				return pick(s.IsDark, 85, 25)
			}
			return pick(s.IsDark, 30, 90)
		},
		background: highestSurface, contrastCurve: curve(1, 1, 3, 4.5),
		toneDeltaPair: pair(&r.PrimaryContainer, &r.Primary, nearer, false)}
	r.OnPrimaryContainer = &DynamicColor{Name: "on_primary_container", palette: primary,
		tone: func(s *DynamicScheme) float64 {
			switch {
			case isFidelity(s):
				return foregroundTone(r.PrimaryContainer.tone(s), 4.5)
			case isMonochrome(s):
				return pick(s.IsDark, 0, 100)
			}
			return pick(s.IsDark, 90, 30)
		},
		background: is(&r.PrimaryContainer), contrastCurve: curve(3, 4.5, 7, 11)}
	r.InversePrimary = &DynamicColor{Name: "inverse_primary", palette: primary, tone: dark(40, 80),
		background: is(&r.InverseSurface), contrastCurve: curve(3, 4.5, 7, 7)}

	r.Secondary = &DynamicColor{Name: "secondary", palette: secondary, tone: dark(80, 40), isBackground: true,
		background: highestSurface, contrastCurve: curve(3, 4.5, 7, 7),
		toneDeltaPair: pair(&r.SecondaryContainer, &r.Secondary, nearer, false)}
	r.OnSecondary = &DynamicColor{Name: "on_secondary", palette: secondary, tone: mono(10, 100, 20, 100),
		background: is(&r.Secondary), contrastCurve: curve(4.5, 7, 11, 21)}
	r.SecondaryContainer = &DynamicColor{Name: "secondary_container", palette: secondary, isBackground: true,
		tone: func(s *DynamicScheme) float64 {
			initial := pick(s.IsDark, 30, 90)
			switch {
			case isMonochrome(s):
				return pick(s.IsDark, 30, 85)
			case !isFidelity(s):
				return initial
			}
			return findDesiredChromaByTone(s.SecondaryPalette.Hue, s.SecondaryPalette.Chroma, initial, !s.IsDark)
		},
		background: highestSurface, contrastCurve: curve(1, 1, 3, 4.5),
		toneDeltaPair: pair(&r.SecondaryContainer, &r.Secondary, nearer, false)}
	r.OnSecondaryContainer = &DynamicColor{Name: "on_secondary_container", palette: secondary,
		tone: func(s *DynamicScheme) float64 {
			switch {
			case isMonochrome(s):
				return pick(s.IsDark, 90, 10)
			case !isFidelity(s):
				return pick(s.IsDark, 90, 30)
			}
			return foregroundTone(r.SecondaryContainer.tone(s), 4.5)
		},
		background: is(&r.SecondaryContainer), contrastCurve: curve(3, 4.5, 7, 11)}

	r.Tertiary = &DynamicColor{Name: "tertiary", palette: tertiary, tone: mono(90, 25, 80, 40), isBackground: true,
		background: highestSurface, contrastCurve: curve(3, 4.5, 7, 7),
		toneDeltaPair: pair(&r.TertiaryContainer, &r.Tertiary, nearer, false)}
	r.OnTertiary = &DynamicColor{Name: "on_tertiary", palette: tertiary, tone: mono(10, 90, 20, 100),
		background: is(&r.Tertiary), contrastCurve: curve(4.5, 7, 11, 21)}
	r.TertiaryContainer = &DynamicColor{Name: "tertiary_container", palette: tertiary, isBackground: true,
		tone: func(s *DynamicScheme) float64 {
			switch {
			case isMonochrome(s):
				return pick(s.IsDark, 60, 49)
			case !isFidelity(s):
				return pick(s.IsDark, 30, 90)
			}
			return fixIfDisliked(s.TertiaryPalette.getHct(s.SourceColorHct.tone)).tone
		},
		background: highestSurface, contrastCurve: curve(1, 1, 3, 4.5),
		toneDeltaPair: pair(&r.TertiaryContainer, &r.Tertiary, nearer, false)}
	r.OnTertiaryContainer = &DynamicColor{Name: "on_tertiary_container", palette: tertiary,
		tone: func(s *DynamicScheme) float64 {
			switch {
			case isMonochrome(s):
				return pick(s.IsDark, 0, 100)
			case !isFidelity(s):
				return pick(s.IsDark, 90, 30)
			}
			return foregroundTone(r.TertiaryContainer.tone(s), 4.5)
		},
		background: is(&r.TertiaryContainer), contrastCurve: curve(3, 4.5, 7, 11)}

	r.Error = &DynamicColor{Name: "error", palette: errorP, tone: dark(80, 40), isBackground: true,
		background: highestSurface, contrastCurve: curve(3, 4.5, 7, 7),
		toneDeltaPair: pair(&r.ErrorContainer, &r.Error, nearer, false)}
	r.OnError = &DynamicColor{Name: "on_error", palette: errorP, tone: dark(20, 100),
		background: is(&r.Error), contrastCurve: curve(4.5, 7, 11, 21)}
	r.ErrorContainer = &DynamicColor{Name: "error_container", palette: errorP, tone: dark(30, 90), isBackground: true,
		background: highestSurface, contrastCurve: curve(1, 1, 3, 4.5),
		toneDeltaPair: pair(&r.ErrorContainer, &r.Error, nearer, false)}
	r.OnErrorContainer = &DynamicColor{Name: "on_error_container", palette: errorP, tone: mono(90, 10, 90, 30),
		background: is(&r.ErrorContainer), contrastCurve: curve(3, 4.5, 7, 11)}

	// Fixed roles keep their tone in light and dark schemes.
	fixed := func(name string, p func(*DynamicScheme) *TonalPalette, monoTone, tone float64, a, b **DynamicColor) *DynamicColor {
		return &DynamicColor{Name: name, palette: p, tone: mono(monoTone, monoTone, tone, tone), isBackground: true,
			background: highestSurface, contrastCurve: curve(1, 1, 3, 4.5), toneDeltaPair: pair(a, b, lighter, true)}
	}
	onFixed := func(name string, p func(*DynamicScheme) *TonalPalette, monoTone, tone float64, dim, bright **DynamicColor, c *contrastCurve) *DynamicColor {
		return &DynamicColor{Name: name, palette: p, tone: mono(monoTone, monoTone, tone, tone),
			background: is(dim), secondBackground: is(bright), contrastCurve: c}
	}
	r.PrimaryFixed = fixed("primary_fixed", primary, 40, 90, &r.PrimaryFixed, &r.PrimaryFixedDim)
	r.PrimaryFixedDim = fixed("primary_fixed_dim", primary, 30, 80, &r.PrimaryFixed, &r.PrimaryFixedDim)
	r.OnPrimaryFixed = onFixed("on_primary_fixed", primary, 100, 10, &r.PrimaryFixedDim, &r.PrimaryFixed, curve(4.5, 7, 11, 21))
	r.OnPrimaryFixedVariant = onFixed("on_primary_fixed_variant", primary, 90, 30, &r.PrimaryFixedDim, &r.PrimaryFixed, curve(3, 4.5, 7, 11))
	r.SecondaryFixed = fixed("secondary_fixed", secondary, 80, 90, &r.SecondaryFixed, &r.SecondaryFixedDim)
	r.SecondaryFixedDim = fixed("secondary_fixed_dim", secondary, 70, 80, &r.SecondaryFixed, &r.SecondaryFixedDim)
	r.OnSecondaryFixed = onFixed("on_secondary_fixed", secondary, 10, 10, &r.SecondaryFixedDim, &r.SecondaryFixed, curve(4.5, 7, 11, 21))
	r.OnSecondaryFixedVariant = onFixed("on_secondary_fixed_variant", secondary, 25, 30, &r.SecondaryFixedDim, &r.SecondaryFixed, curve(3, 4.5, 7, 11))
	r.TertiaryFixed = fixed("tertiary_fixed", tertiary, 40, 90, &r.TertiaryFixed, &r.TertiaryFixedDim)
	r.TertiaryFixedDim = fixed("tertiary_fixed_dim", tertiary, 30, 80, &r.TertiaryFixed, &r.TertiaryFixedDim)
	r.OnTertiaryFixed = onFixed("on_tertiary_fixed", tertiary, 100, 10, &r.TertiaryFixedDim, &r.TertiaryFixed, curve(4.5, 7, 11, 21))
	r.OnTertiaryFixedVariant = onFixed("on_tertiary_fixed_variant", tertiary, 90, 30, &r.TertiaryFixedDim, &r.TertiaryFixed, curve(3, 4.5, 7, 11))
	return r
}
