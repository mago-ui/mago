package mcu

import "math"

// variant.ts

// Variant is a style of scheme.
type Variant int

// Variants.
const (
	Monochrome Variant = iota
	Neutral
	TonalSpot
	Vibrant
	Expressive
	Fidelity
	Content
	Rainbow
	FruitSalad
)

// contrast_curve.ts

type contrastCurve struct{ low, normal, medium, high float64 }

func (c contrastCurve) get(level float64) float64 {
	switch {
	case level <= -1:
		return c.low
	case level < 0:
		return lerp(c.low, c.normal, (level+1)/1)
	case level < 0.5:
		return lerp(c.normal, c.medium, level/0.5)
	case level < 1:
		return lerp(c.medium, c.high, (level-0.5)/0.5)
	}
	return c.high
}

// tone_delta_pair.ts

type tonePolarity int

const (
	darker tonePolarity = iota
	lighter
	nearer
	farther
)

type toneDeltaPair struct {
	roleA, roleB *DynamicColor
	delta        float64
	polarity     tonePolarity
	stayTogether bool
}

// dynamic_color.ts

// DynamicColor is a color role: a tone of a palette that depends on the
// scheme, kept in contrast with its background.
type DynamicColor struct {
	Name             string
	palette          func(*DynamicScheme) *TonalPalette
	tone             func(*DynamicScheme) float64
	isBackground     bool
	background       func(*DynamicScheme) *DynamicColor
	secondBackground func(*DynamicScheme) *DynamicColor
	contrastCurve    *contrastCurve
	toneDeltaPair    func() toneDeltaPair // a function: the pair's roles refer to each other
}

// Argb returns the color in the scheme.
func (c *DynamicColor) Argb(s *DynamicScheme) uint32 { return c.Hct(s).ToInt() }

// Hct returns the color in the scheme.
func (c *DynamicColor) Hct(s *DynamicScheme) Hct { return c.palette(s).getHct(c.Tone(s)) }

func foregroundTone(bgTone, ratio float64) float64 {
	lighterTone := contrastLighterUnsafe(bgTone, ratio)
	darkerTone := contrastDarkerUnsafe(bgTone, ratio)
	lighterRatio := ratioOfTones(lighterTone, bgTone)
	darkerRatio := ratioOfTones(darkerTone, bgTone)
	if tonePrefersLightForeground(bgTone) {
		negligible := math.Abs(lighterRatio-darkerRatio) < 0.1 && lighterRatio < ratio && darkerRatio < ratio
		if lighterRatio >= ratio || lighterRatio >= darkerRatio || negligible {
			return lighterTone
		}
		return darkerTone
	}
	if darkerRatio >= ratio || darkerRatio >= lighterRatio {
		return darkerTone
	}
	return lighterTone
}

func tonePrefersLightForeground(tone float64) bool { return jsRound(tone) < 60 }

// Tone returns the color's tone in the scheme (the 2021 spec).
func (c *DynamicColor) Tone(s *DynamicScheme) float64 {
	decreasing := s.ContrastLevel < 0
	if c.toneDeltaPair != nil {
		p := c.toneDeltaPair()
		aIsNearer := p.polarity == nearer || p.polarity == lighter && !s.IsDark || p.polarity == darker && s.IsDark
		near, far := p.roleB, p.roleA
		if aIsNearer {
			near, far = p.roleA, p.roleB
		}
		amNearer := c.Name == near.Name
		dir := -1.0
		if s.IsDark {
			dir = 1
		}
		nTone, fTone := near.tone(s), far.tone(s)
		if c.background != nil && near.contrastCurve != nil && far.contrastCurve != nil {
			if bg := c.background(s); bg != nil {
				bgTone := bg.Tone(s)
				nContrast := near.contrastCurve.get(s.ContrastLevel)
				fContrast := far.contrastCurve.get(s.ContrastLevel)
				if ratioOfTones(bgTone, nTone) < nContrast {
					nTone = foregroundTone(bgTone, nContrast)
				}
				if ratioOfTones(bgTone, fTone) < fContrast {
					fTone = foregroundTone(bgTone, fContrast)
				}
				if decreasing {
					nTone = foregroundTone(bgTone, nContrast)
					fTone = foregroundTone(bgTone, fContrast)
				}
			}
		}
		if (fTone-nTone)*dir < p.delta {
			fTone = clampDouble(0, 100, nTone+p.delta*dir)
			if (fTone-nTone)*dir < p.delta {
				nTone = clampDouble(0, 100, fTone-p.delta*dir)
			}
		}
		awayFromMiddle := func() {
			if dir > 0 {
				nTone = 60
				fTone = max(fTone, nTone+p.delta*dir)
			} else {
				nTone = 49
				fTone = min(fTone, nTone+p.delta*dir)
			}
		}
		switch {
		case 50 <= nTone && nTone < 60:
			awayFromMiddle()
		case 50 <= fTone && fTone < 60:
			switch {
			case p.stayTogether:
				awayFromMiddle()
			case dir > 0:
				fTone = 60
			default:
				fTone = 49
			}
		}
		if amNearer {
			return nTone
		}
		return fTone
	}

	answer := c.tone(s)
	if c.background == nil || c.contrastCurve == nil {
		return answer
	}
	bg := c.background(s)
	if bg == nil {
		return answer
	}
	bgTone := bg.Tone(s)
	desired := c.contrastCurve.get(s.ContrastLevel)
	if ratioOfTones(bgTone, answer) < desired {
		answer = foregroundTone(bgTone, desired)
	}
	if decreasing {
		answer = foregroundTone(bgTone, desired)
	}
	if c.isBackground && 50 <= answer && answer < 60 {
		if ratioOfTones(49, bgTone) >= desired {
			answer = 49
		} else {
			answer = 60
		}
	}
	if c.secondBackground == nil {
		return answer
	}
	bg2 := c.secondBackground(s)
	if bg2 == nil {
		return answer
	}
	bgTone1, bgTone2 := bgTone, bg2.Tone(s)
	upper, lower := max(bgTone1, bgTone2), min(bgTone1, bgTone2)
	if ratioOfTones(upper, answer) >= desired && ratioOfTones(lower, answer) >= desired {
		return answer
	}
	lightOption := contrastLighter(upper, desired)
	darkOption := contrastDarker(lower, desired)
	var available []float64
	if lightOption != -1 {
		available = append(available, lightOption)
	}
	if darkOption != -1 {
		available = append(available, darkOption)
	}
	if tonePrefersLightForeground(bgTone1) || tonePrefersLightForeground(bgTone2) {
		if lightOption < 0 {
			return 100
		}
		return lightOption
	}
	if len(available) == 1 {
		return available[0]
	}
	if darkOption < 0 {
		return 0
	}
	return darkOption
}

// dynamic_scheme.ts

// DynamicScheme is a set of palettes for a source color, variant,
// brightness and contrast; color roles take their colors from it.
type DynamicScheme struct {
	SourceColorHct Hct
	Variant        Variant
	IsDark         bool
	// ContrastLevel runs from -1 (reduced) through 0 (standard), 0.5
	// (medium) to 1 (high).
	ContrastLevel float64

	PrimaryPalette, SecondaryPalette, TertiaryPalette *TonalPalette
	NeutralPalette, NeutralVariantPalette             *TonalPalette
	ErrorPalette                                      *TonalPalette
}

// NewScheme makes the scheme of a source color.
func NewScheme(source Hct, v Variant, isDark bool, contrastLevel float64) *DynamicScheme {
	s := &DynamicScheme{SourceColorHct: source, Variant: v, IsDark: isDark, ContrastLevel: contrastLevel}
	hue, chroma := source.hue, source.chroma
	fromHC := PaletteFromHueAndChroma
	switch v {
	case Content, Fidelity:
		s.PrimaryPalette = fromHC(hue, chroma)
		s.SecondaryPalette = fromHC(hue, max(chroma-32, chroma*0.5))
		tc := newTemperatureCache(source)
		if v == Content {
			s.TertiaryPalette = PaletteFromHct(fixIfDisliked(tc.analogous(3, 6)[2]))
		} else {
			s.TertiaryPalette = PaletteFromHct(fixIfDisliked(tc.complementHct()))
		}
		s.NeutralPalette = fromHC(hue, chroma/8)
		s.NeutralVariantPalette = fromHC(hue, chroma/8+4)
	case FruitSalad:
		s.PrimaryPalette = fromHC(sanitizeDegreesDouble(hue-50), 48)
		s.SecondaryPalette = fromHC(sanitizeDegreesDouble(hue-50), 36)
		s.TertiaryPalette = fromHC(hue, 36)
		s.NeutralPalette = fromHC(hue, 10)
		s.NeutralVariantPalette = fromHC(hue, 16)
	case Monochrome:
		s.PrimaryPalette = fromHC(hue, 0)
		s.SecondaryPalette = fromHC(hue, 0)
		s.TertiaryPalette = fromHC(hue, 0)
		s.NeutralPalette = fromHC(hue, 0)
		s.NeutralVariantPalette = fromHC(hue, 0)
	case Neutral:
		s.PrimaryPalette = fromHC(hue, 12)
		s.SecondaryPalette = fromHC(hue, 8)
		s.TertiaryPalette = fromHC(hue, 16)
		s.NeutralPalette = fromHC(hue, 2)
		s.NeutralVariantPalette = fromHC(hue, 2)
	case Rainbow:
		s.PrimaryPalette = fromHC(hue, 48)
		s.SecondaryPalette = fromHC(hue, 16)
		s.TertiaryPalette = fromHC(sanitizeDegreesDouble(hue+60), 24)
		s.NeutralPalette = fromHC(hue, 0)
		s.NeutralVariantPalette = fromHC(hue, 0)
	case TonalSpot:
		s.PrimaryPalette = fromHC(hue, 36)
		s.SecondaryPalette = fromHC(hue, 16)
		s.TertiaryPalette = fromHC(sanitizeDegreesDouble(hue+60), 24)
		s.NeutralPalette = fromHC(hue, 6)
		s.NeutralVariantPalette = fromHC(hue, 8)
	case Expressive:
		s.PrimaryPalette = fromHC(sanitizeDegreesDouble(hue+240), 40)
		s.SecondaryPalette = fromHC(rotatedHue(source,
			[]float64{0, 21, 51, 121, 151, 191, 271, 321, 360}, []float64{45, 95, 45, 20, 45, 90, 45, 45, 45}), 24)
		s.TertiaryPalette = fromHC(rotatedHue(source,
			[]float64{0, 21, 51, 121, 151, 191, 271, 321, 360}, []float64{120, 120, 20, 45, 20, 15, 20, 120, 120}), 32)
		s.NeutralPalette = fromHC(sanitizeDegreesDouble(hue+15), 8)
		s.NeutralVariantPalette = fromHC(sanitizeDegreesDouble(hue+15), 12)
	case Vibrant:
		s.PrimaryPalette = fromHC(hue, 200)
		s.SecondaryPalette = fromHC(rotatedHue(source,
			[]float64{0, 41, 61, 101, 131, 181, 251, 301, 360}, []float64{18, 15, 10, 12, 15, 18, 15, 12, 12}), 24)
		s.TertiaryPalette = fromHC(rotatedHue(source,
			[]float64{0, 41, 61, 101, 131, 181, 251, 301, 360}, []float64{35, 30, 20, 25, 30, 35, 30, 25, 25}), 32)
		s.NeutralPalette = fromHC(hue, 10)
		s.NeutralVariantPalette = fromHC(hue, 12)
	}
	s.ErrorPalette = fromHC(25, 84)
	return s
}

func piecewiseHue(source Hct, breakpoints, hues []float64) float64 {
	n := min(len(breakpoints)-1, len(hues))
	for i := range n {
		if source.hue >= breakpoints[i] && source.hue < breakpoints[i+1] {
			return sanitizeDegreesDouble(hues[i])
		}
	}
	return source.hue
}

func rotatedHue(source Hct, breakpoints, rotations []float64) float64 {
	r := piecewiseHue(source, breakpoints, rotations)
	if min(len(breakpoints)-1, len(rotations)) <= 0 {
		r = 0
	}
	return sanitizeDegreesDouble(source.hue + r)
}
