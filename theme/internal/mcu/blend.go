package mcu

import "math"

// Harmonize shifts the hue of design toward the hue of source, by half
// the difference and at most 15°, keeping its chroma and tone (Material
// Color Utilities' Blend.harmonize): brand and status colors that sit
// well with a scheme.
func Harmonize(design, source uint32) uint32 {
	from, to := HctFromInt(design), HctFromInt(source)
	diff := differenceDegrees(from.hue, to.hue)
	rot := math.Min(diff*0.5, 15)
	hue := sanitizeDegreesDouble(from.hue + rot*rotationDirection(from.hue, to.hue))
	return HctFrom(hue, from.chroma, from.tone).ToInt()
}

// differenceDegrees is the distance between two hues, 0 to 180.
func differenceDegrees(a, b float64) float64 { return 180 - math.Abs(math.Abs(a-b)-180) }

// rotationDirection is 1 when the shortest way from from to to goes up.
func rotationDirection(from, to float64) float64 {
	if sanitizeDegreesDouble(to-from) <= 180 {
		return 1
	}
	return -1
}
