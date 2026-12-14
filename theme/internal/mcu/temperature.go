package mcu

import (
	"math"
	"slices"
)

// temperature_cache.ts: warm and cool colors, analogous colors and
// complements by temperature.

type tempHct struct {
	h    Hct
	temp float64
}

type temperatureCache struct {
	input      tempHct
	byHue      []tempHct // hues 0..360 at the input's chroma and tone
	byTemp     []tempHct
	inputRel   float64
	complement *Hct
}

func newTemperatureCache(input Hct) *temperatureCache {
	c := &temperatureCache{input: tempHct{input, rawTemperature(input)}, inputRel: -1}
	for hue := 0.0; hue <= 360; hue++ {
		h := HctFrom(hue, input.chroma, input.tone)
		c.byHue = append(c.byHue, tempHct{h, rawTemperature(h)})
	}
	c.byTemp = append(slices.Clone(c.byHue), c.input)
	slices.SortStableFunc(c.byTemp, func(a, b tempHct) int {
		switch {
		case a.temp < b.temp:
			return -1
		case a.temp > b.temp:
			return 1
		}
		return 0
	})
	return c
}

func (c *temperatureCache) warmest() tempHct { return c.byTemp[len(c.byTemp)-1] }
func (c *temperatureCache) coldest() tempHct { return c.byTemp[0] }

func (c *temperatureCache) relativeTemperature(t tempHct) float64 {
	r := c.warmest().temp - c.coldest().temp
	if r == 0 {
		return 0.5
	}
	return (t.temp - c.coldest().temp) / r
}

func (c *temperatureCache) inputRelativeTemperature() float64 {
	if c.inputRel < 0 {
		c.inputRel = c.relativeTemperature(c.input)
	}
	return c.inputRel
}

func (c *temperatureCache) analogous(count, divisions int) []Hct {
	startHue := int(jsRound(c.input.h.hue))
	start := c.byHue[startHue]
	last := c.relativeTemperature(start)
	all := []tempHct{start}
	total := 0.0
	for i := range 360 {
		t := c.relativeTemperature(c.byHue[sanitizeDegreesInt(startHue+i)])
		total += math.Abs(t - last)
		last = t
	}
	hueAddend := 1
	step := total / float64(divisions)
	sum := 0.0
	last = c.relativeTemperature(start)
	for len(all) < divisions {
		h := c.byHue[sanitizeDegreesInt(startHue+hueAddend)]
		t := c.relativeTemperature(h)
		sum += math.Abs(t - last)
		satisfied := sum >= float64(len(all))*step
		indexAddend := 1
		for satisfied && len(all) < divisions {
			all = append(all, h)
			satisfied = sum >= float64(len(all)+indexAddend)*step
			indexAddend++
		}
		last = t
		hueAddend++
		if hueAddend > 360 {
			for len(all) < divisions {
				all = append(all, h)
			}
			break
		}
	}
	answers := []Hct{c.input.h}
	inc := (count - 1) / 2
	for i := 1; i < inc+1; i++ {
		index := -i
		for index < 0 {
			index += len(all)
		}
		index %= len(all)
		answers = slices.Insert(answers, 0, all[index].h)
	}
	dec := count - inc - 1
	for i := 1; i < dec+1; i++ {
		answers = append(answers, all[i%len(all)].h)
	}
	return answers
}

func (c *temperatureCache) complementHct() Hct {
	if c.complement != nil {
		return *c.complement
	}
	coldest, warmest := c.coldest(), c.warmest()
	r := warmest.temp - coldest.temp
	coldToWarm := isBetween(c.input.h.hue, coldest.h.hue, warmest.h.hue)
	startHue, endHue := coldest.h.hue, warmest.h.hue
	if coldToWarm {
		startHue, endHue = warmest.h.hue, coldest.h.hue
	}
	smallest := 1000.0
	answer := c.byHue[int(jsRound(c.input.h.hue))].h
	want := 1 - c.inputRelativeTemperature()
	for add := 0.0; add <= 360; add++ {
		hue := sanitizeDegreesDouble(startHue + add)
		if !isBetween(hue, startHue, endHue) {
			continue
		}
		p := c.byHue[int(jsRound(hue))]
		if e := math.Abs(want - (p.temp-coldest.temp)/r); e < smallest {
			smallest, answer = e, p.h
		}
	}
	c.complement = &answer
	return answer
}

func isBetween(angle, a, b float64) bool {
	if a < b {
		return a <= angle && angle <= b
	}
	return a <= angle || angle <= b
}

func rawTemperature(h Hct) float64 {
	lab := labFromArgb(h.argb)
	hue := sanitizeDegreesDouble(math.Atan2(lab[2], lab[1]) * 180 / math.Pi)
	chroma := math.Sqrt(lab[1]*lab[1] + lab[2]*lab[2])
	return -0.5 + 0.02*math.Pow(chroma, 1.07)*math.Cos(sanitizeDegreesDouble(hue-50)*math.Pi/180)
}
