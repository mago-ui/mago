// Package theme holds the design tokens of Material 3 (step 6 of
// docs/implementation-plan.md): color roles made from a seed color with
// dynamic color, the type scale, shapes, elevation, state layer
// opacities and motion. A Theme is passed down the widget tree with
// Provide and read with Of; Animated changes it with a transition.
//
//	t := theme.New(theme.Options{Seed: paint.Hex(0x6750A4), Dark: dark})
//	return theme.Animated(t, app)
//
// Colors come from a Go port of Material Color Utilities (the 2021 color
// spec, as Android and Flutter use), checked against its tests.
package theme

import (
	"time"

	"github.com/mago-ui/mago/motion"
	"github.com/mago-ui/mago/paint"
	"github.com/mago-ui/mago/text"
	"github.com/mago-ui/mago/ui"
)

// Theme is the full set of tokens.
type Theme struct {
	Colors    ColorScheme
	Type      Typography
	Shape     Shapes
	Elevation Elevations
	State     StateLayers
	Motion    Motion
	Dark      bool
	// Density is the density scale, 0 to -3 (Options.Density).
	Density int
}

// Options choose a theme.
type Options struct {
	// Seed is the color the scheme is made from; zero takes the M3
	// baseline purple.
	Seed    paint.Color
	Dark    bool
	Variant Variant
	// Contrast runs from -1 (reduced) to 1 (high); 0 is standard.
	Contrast float64
	// Font is the family of all text; empty uses the system UI font.
	Font string
	// Density is M3's density scale, 0 to -3: each step takes 4 dp off
	// the height of controls and of their touch targets, for desktops
	// used with a mouse. 0 keeps the 48 dp targets touch needs.
	Density int
}

// Baseline is the seed of the M3 baseline scheme.
const Baseline = paint.Color(0xFF6750A4)

// New makes a theme. Themes are cached: the same options return the
// same theme, which must not be changed.
func New(o Options) *Theme { return cached(o, func() *Theme { return newTheme(o) }) }

func newTheme(o Options) *Theme {
	seed := o.Seed
	if seed == 0 {
		seed = Baseline
	}
	return &Theme{
		Colors:    NewColorScheme(seed, o.Dark, o.Variant, o.Contrast),
		Type:      NewTypography(o.Font),
		Shape:     DefaultShapes,
		Elevation: DefaultElevations,
		State:     DefaultStateLayers,
		Motion:    DefaultMotion,
		Dark:      o.Dark,
		Density:   min(max(o.Density, -3), 0),
	}
}

var defaultLight, defaultDark = New(Options{}), New(Options{Dark: true})

// Default returns the baseline theme.
func Default(dark bool) *Theme {
	if dark {
		return defaultDark
	}
	return defaultLight
}

// Of returns the theme provided above cx, or the baseline theme in the
// window's color scheme.
func Of(cx *ui.Ctx) *Theme {
	if t, ok := ui.Lookup[*Theme](cx); ok {
		return t
	}
	return Default(cx.Env().Dark)
}

// Provide gives child the theme t, and body text in its style and color
// as the default text.
func Provide(t *Theme, child ui.Node) ui.Node {
	return ui.Provide(t, ui.Provide(ui.DefaultText{Style: t.Type.BodyMedium, Color: t.Colors.OnSurface}, child))
}

// Typography is the type scale of M3.
type Typography struct {
	DisplayLarge, DisplayMedium, DisplaySmall    text.Style
	HeadlineLarge, HeadlineMedium, HeadlineSmall text.Style
	TitleLarge, TitleMedium, TitleSmall          text.Style
	BodyLarge, BodyMedium, BodySmall             text.Style
	LabelLarge, LabelMedium, LabelSmall          text.Style
}

// NewTypography returns the M3 type scale in a font family ("" for the
// system UI font): size, line height, weight and letter spacing of
// every style, as M3's type tokens give them.
func NewTypography(family string) Typography {
	st := func(size, line float32, w text.Weight, tracking float32) text.Style {
		return text.Style{Family: family, Size: size, LineHeight: line, Weight: w, Tracking: tracking}
	}
	const regular, medium = text.Regular, text.Medium
	return Typography{
		DisplayLarge: st(57, 64, regular, -0.25), DisplayMedium: st(45, 52, regular, 0), DisplaySmall: st(36, 44, regular, 0),
		HeadlineLarge: st(32, 40, regular, 0), HeadlineMedium: st(28, 36, regular, 0), HeadlineSmall: st(24, 32, regular, 0),
		TitleLarge: st(22, 28, regular, 0), TitleMedium: st(16, 24, medium, 0.15), TitleSmall: st(14, 20, medium, 0.1),
		BodyLarge: st(16, 24, regular, 0.5), BodyMedium: st(14, 20, regular, 0.25), BodySmall: st(12, 16, regular, 0.4),
		LabelLarge: st(14, 20, medium, 0.1), LabelMedium: st(12, 16, medium, 0.5), LabelSmall: st(11, 16, medium, 0.5),
	}
}

// Shapes are the corner radii of M3, in logical pixels. Full rounds the
// short side completely: use it with ui.Box sizes, as Radius: h/2.
type Shapes struct {
	None, ExtraSmall, Small, Medium, Large, LargeIncreased float32
	ExtraLarge, ExtraLargeIncreased, ExtraExtraLarge       float32
}

// DefaultShapes are the M3 corner tokens.
var DefaultShapes = Shapes{
	None: 0, ExtraSmall: 4, Small: 8, Medium: 12, Large: 16, LargeIncreased: 20,
	ExtraLarge: 28, ExtraLargeIncreased: 32, ExtraExtraLarge: 48,
}

// Elevations are the M3 elevation levels in logical pixels.
type Elevations struct{ Level0, Level1, Level2, Level3, Level4, Level5 float32 }

// DefaultElevations are the M3 levels.
var DefaultElevations = Elevations{0, 1, 3, 6, 8, 12}

// StateLayers are the opacities of the layer over a widget in each
// interaction state, and of disabled widgets.
type StateLayers struct {
	Hover, Focus, Pressed, Dragged float32
	// DisabledContent and DisabledContainer are the opacities of the
	// OnSurface color for disabled text and icons and their containers.
	DisabledContent, DisabledContainer float32
}

// DefaultStateLayers are the M3 opacities.
var DefaultStateLayers = StateLayers{
	Hover: 0.08, Focus: 0.10, Pressed: 0.10, Dragged: 0.16,
	DisabledContent: 0.38, DisabledContainer: 0.12,
}

// Motion is the motion scheme: the springs widgets move and fade with.
type Motion struct {
	SpatialFast, SpatialDefault, SpatialSlow motion.Spring
	EffectsFast, EffectsDefault, EffectsSlow motion.Spring
	// ThemeChange is how long a change of theme takes.
	ThemeChange time.Duration
}

// DefaultMotion is the standard M3 motion scheme.
var DefaultMotion = Motion{
	SpatialFast: motion.SpatialFast, SpatialDefault: motion.SpatialDefault, SpatialSlow: motion.SpatialSlow,
	EffectsFast: motion.EffectsFast, EffectsDefault: motion.EffectsDefault, EffectsSlow: motion.EffectsSlow,
	ThemeChange: motion.Medium4,
}

// Lerp interpolates two themes: colors blend, the rest is b's.
func Lerp(a, b *Theme, t float32) *Theme {
	out := *b
	out.Colors = lerpColors(&a.Colors, &b.Colors, t)
	return &out
}
