// Command gallery shows every m3 component in its states, with the
// theme switchable: light or dark, seed color, contrast.
package main

import (
	"log"

	"github.com/mago-ui/mago/app"
	"github.com/mago-ui/mago/examples/gallery/gallery"
	"github.com/mago-ui/mago/m3"
	"github.com/mago-ui/mago/m3/icons"
	"github.com/mago-ui/mago/paint"
	"github.com/mago-ui/mago/theme"
	"github.com/mago-ui/mago/ui"
)

func main() {
	if err := app.Run(app.Options{Title: "Mago — компоненты M3", Width: 900, Height: 760}, &Gallery{}); err != nil {
		log.Fatal(err)
	}
}

// Gallery is the window: a bar with theme controls over the components.
type Gallery struct {
	dark, darkSet bool
	seed          int
	contrast      bool
	page          gallery.Components
}

var seeds = []paint.Color{theme.Baseline, paint.Hex(0x0061A4), paint.Hex(0x386A20), paint.Hex(0x984061), paint.Hex(0x8B5000)}

// Build implements ui.Component.
func (g *Gallery) Build() ui.Node {
	return ui.Builder(func(cx *ui.Ctx) ui.Node {
		dark := cx.Env().Dark
		if g.darkSet {
			dark = g.dark
		}
		o := theme.Options{Seed: seeds[g.seed], Dark: dark}
		if g.contrast {
			o.Contrast = theme.ContrastHigh
		}
		t := theme.New(o)
		bar := ui.Row(
			ui.Expanded(m3.Text{Text: "Компоненты Material 3", Style: m3.TitleLarge}),
			m3.IconButton{Icon: icons.Palette, Label: "Другой исходный цвет", OnClick: func() { g.seed = (g.seed + 1) % len(seeds) }},
			m3.IconButton{Icon: icons.Contrast, Label: "Высокий контраст", Toggle: true, Selected: g.contrast,
				OnClick: func() { g.contrast = !g.contrast }},
			m3.IconButton{Icon: icons.DarkMode, Label: "Тёмная тема", Toggle: true, Selected: dark,
				OnClick: func() { g.dark, g.darkSet = !dark, true }},
		)
		bar.Cross, bar.Gap = ui.CrossCenter, 4
		body := ui.Builder(func(cx *ui.Ctx) ui.Node {
			c := theme.Of(cx).Colors
			col := ui.Column(
				ui.Box{Color: c.SurfaceContainer, Padding: ui.Symmetric(16, 8), Child: bar},
				ui.Expanded(ui.Scroll{Child: ui.Pad(ui.All(24), g.page.Build())}),
			)
			col.Cross = ui.Stretch
			return ui.Box{Width: ui.Inf, Height: ui.Inf, Color: c.Surface, Child: col}
		})
		return theme.Animated(t, body)
	})
}
