package mcu

import "testing"

// The cases of Material Color Utilities' blend tests.
func TestHarmonize(t *testing.T) {
	const red, blue, green, yellow = 0xffff0000, 0xff0000ff, 0xff00ff00, 0xffffff00
	for _, c := range []struct{ design, source, want uint32 }{
		{red, blue, 0xffFB0057},
		{red, green, 0xffD85600},
		{red, yellow, 0xffD85600},
		{blue, green, 0xff0047A3},
		{blue, red, 0xff5700DC},
		{blue, yellow, 0xff0047A3},
		{green, blue, 0xff00FC94},
		{green, red, 0xffB1F000},
		{green, yellow, 0xffB1F000},
		{yellow, blue, 0xffEBFFBA},
		{yellow, green, 0xffEBFFBA},
		{yellow, red, 0xffFFF6E3},
	} {
		if got := Harmonize(c.design, c.source); got != c.want {
			t.Errorf("Harmonize(%08x, %08x) = %08x, want %08x", c.design, c.source, got, c.want)
		}
	}
}
