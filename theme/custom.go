package theme

import (
	"sync"

	"github.com/mago-ui/mago/paint"
	"github.com/mago-ui/mago/theme/internal/mcu"
)

// CustomColors are the M3 roles of a color of the application's own (a
// kind of folder, a status), as the scheme's own colors have them: the
// color itself for icons and text, the color on it, a container and the
// color on the container. Their tones keep the contrast of the scheme's
// roles.
type CustomColors struct {
	Color, OnColor, Container, OnContainer paint.Color
}

type customKey struct {
	c, primary paint.Color
	dark       bool
}

var customCache sync.Map

// Custom returns the roles of c in theme t, with c harmonized with the
// theme's primary color: its hue turned toward it by up to 15°, so that
// it sits with the scheme whatever the seed. The tones are M3's for
// custom colors: 40, 100, 90 and 10 in a light scheme, 80, 20, 30 and 90
// in a dark one.
func Custom(t *Theme, c paint.Color) CustomColors {
	k := customKey{c, t.Colors.Primary, t.Dark}
	if v, ok := customCache.Load(k); ok {
		return v.(CustomColors)
	}
	h := mcu.Harmonize(uint32(c)|0xff000000, uint32(t.Colors.Primary)|0xff000000)
	p := mcu.PaletteFromInt(h)
	tone := func(v float64) paint.Color { return paint.Color(p.Tone(v)) }
	var cc CustomColors
	if t.Dark {
		cc = CustomColors{tone(80), tone(20), tone(30), tone(90)}
	} else {
		cc = CustomColors{tone(40), tone(100), tone(90), tone(10)}
	}
	customCache.Store(k, cc)
	return cc
}
