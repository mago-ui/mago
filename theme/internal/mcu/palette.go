package mcu

import (
	"math"
	"sync"
)

// contrast.ts

func ratioOfTones(a, b float64) float64 {
	return ratioOfYs(yFromLstar(clampDouble(0, 100, a)), yFromLstar(clampDouble(0, 100, b)))
}

func ratioOfYs(y1, y2 float64) float64 {
	lighter := max(y1, y2)
	darker := y2
	if lighter == y2 {
		darker = y1
	}
	return (lighter + 5) / (darker + 5)
}

func contrastLighter(tone, ratio float64) float64 {
	if tone < 0 || tone > 100 {
		return -1
	}
	darkY := yFromLstar(tone)
	lightY := ratio*(darkY+5) - 5
	got := ratioOfYs(lightY, darkY)
	if got < ratio && math.Abs(got-ratio) > 0.04 {
		return -1
	}
	if v := lstarFromY(lightY) + 0.4; v >= 0 && v <= 100 {
		return v
	}
	return -1
}

func contrastDarker(tone, ratio float64) float64 {
	if tone < 0 || tone > 100 {
		return -1
	}
	lightY := yFromLstar(tone)
	darkY := (lightY+5)/ratio - 5
	got := ratioOfYs(lightY, darkY)
	if got < ratio && math.Abs(got-ratio) > 0.04 {
		return -1
	}
	if v := lstarFromY(darkY) - 0.4; v >= 0 && v <= 100 {
		return v
	}
	return -1
}

func contrastLighterUnsafe(tone, ratio float64) float64 {
	if v := contrastLighter(tone, ratio); v >= 0 {
		return v
	}
	return 100
}

func contrastDarkerUnsafe(tone, ratio float64) float64 {
	if v := contrastDarker(tone, ratio); v >= 0 {
		return v
	}
	return 0
}

// tonal_palette.ts

// TonalPalette is the colors of one hue and chroma at every tone.
type TonalPalette struct {
	Hue, Chroma float64
	KeyColor    Hct

	mu    sync.Mutex
	cache map[float64]uint32
}

// PaletteFromInt returns the palette of a color's hue and chroma.
func PaletteFromInt(argb uint32) *TonalPalette { return PaletteFromHct(HctFromInt(argb)) }

// PaletteFromHct returns the palette of a color's hue and chroma.
func PaletteFromHct(h Hct) *TonalPalette {
	return &TonalPalette{Hue: h.hue, Chroma: h.chroma, KeyColor: h}
}

// PaletteFromHueAndChroma returns the palette of hue and chroma.
func PaletteFromHueAndChroma(hue, chroma float64) *TonalPalette {
	return &TonalPalette{Hue: hue, Chroma: chroma, KeyColor: keyColor(hue, chroma)}
}

// Tone returns the palette's color at tone.
func (p *TonalPalette) Tone(tone float64) uint32 {
	p.mu.Lock()
	argb, ok := p.cache[tone]
	p.mu.Unlock()
	if ok {
		return argb
	}
	if tone == 99 && isYellow(p.Hue) {
		argb = averageArgb(p.Tone(98), p.Tone(100))
	} else {
		argb = HctFrom(p.Hue, p.Chroma, tone).ToInt()
	}
	p.mu.Lock()
	if p.cache == nil {
		p.cache = map[float64]uint32{}
	}
	p.cache[tone] = argb
	p.mu.Unlock()
	return argb
}

func (p *TonalPalette) getHct(tone float64) Hct { return HctFromInt(p.Tone(tone)) }

func averageArgb(a, b uint32) uint32 {
	avg := func(x, y int) int { return int(jsRound(float64(x+y) / 2)) }
	return ArgbFromRgb(avg(redFromArgb(a), redFromArgb(b)), avg(greenFromArgb(a), greenFromArgb(b)),
		avg(blueFromArgb(a), blueFromArgb(b)))
}

// keyColor finds the tone closest to 50 where hue reaches chroma.
func keyColor(hue, requested float64) Hct {
	const pivot, step, epsilon = 50, 1, 0.01
	cache := map[int]float64{}
	maxChroma := func(tone int) float64 {
		if c, ok := cache[tone]; ok {
			return c
		}
		c := HctFrom(hue, 200, float64(tone)).Chroma()
		cache[tone] = c
		return c
	}
	lower, upper := 0, 100
	for lower < upper {
		mid := (lower + upper) / 2
		ascending := maxChroma(mid) < maxChroma(mid+step)
		switch {
		case maxChroma(mid) >= requested-epsilon:
			if abs(lower-pivot) < abs(upper-pivot) {
				upper = mid
			} else {
				if lower == mid {
					return HctFrom(hue, requested, float64(lower))
				}
				lower = mid
			}
		case ascending:
			lower = mid + step
		default:
			upper = mid
		}
	}
	return HctFrom(hue, requested, float64(lower))
}

// dislike_analyzer.ts

func isDisliked(h Hct) bool {
	hue := jsRound(h.hue)
	return hue >= 90 && hue <= 111 && jsRound(h.chroma) > 16 && jsRound(h.tone) < 65
}

func fixIfDisliked(h Hct) Hct {
	if isDisliked(h) {
		return HctFrom(h.hue, h.chroma, 70)
	}
	return h
}
