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
	o := app.Options{Title: "Mago — компоненты M3", Width: 900, Height: 760, CustomTitleBar: true}
	if err := app.Run(o, &Gallery{}); err != nil {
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
		bar := m3.TitleBar{Title: "Компоненты Material 3", WindowButtons: true, Start: []ui.Node{m3.MenuBar{Menus: g.menus(dark)}}, End: []ui.Node{
			m3.IconButton{Icon: icons.Palette, Label: "Другой исходный цвет", OnClick: func() { g.seed = (g.seed + 1) % len(seeds) }},
			m3.IconButton{Icon: icons.Contrast, Label: "Высокий контраст", Toggle: true, Selected: g.contrast,
				OnClick: func() { g.contrast = !g.contrast }},
			m3.IconButton{Icon: icons.DarkMode, Label: "Тёмная тема", Toggle: true, Selected: dark,
				OnClick: func() { g.dark, g.darkSet = !dark, true }},
		}}
		body := ui.Builder(func(cx *ui.Ctx) ui.Node {
			c := theme.Of(cx).Colors
			col := ui.Column(
				ui.Box{Color: c.SurfaceContainer, Child: bar},
				ui.Expanded(ui.Scroll{Child: ui.Pad(ui.All(24), g.page.Build())}),
			)
			col.Cross = ui.Stretch
			return ui.Box{Width: ui.Inf, Height: ui.Inf, Color: c.Surface, Child: col}
		})
		return ui.Shortcuts{Keys: g.page.Shortcuts(), Child: m3.ResizeEdges{Child: theme.Animated(t, body)}}
	})
}

// menus are the gallery's menus with a View menu of the theme controls.
func (g *Gallery) menus(dark bool) []ui.Menu {
	ms := g.page.Menus()
	view := ui.Menu{Label: "Вид", Items: []ui.MenuItem{
		{Label: "Тема", Items: []ui.MenuItem{
			{Label: "Как в системе", Checked: !g.darkSet, Do: func() { g.darkSet = false }},
			{Label: "Светлая", Checked: g.darkSet && !dark, Do: func() { g.dark, g.darkSet = false, true }},
			{Label: "Тёмная", Checked: g.darkSet && dark, Do: func() { g.dark, g.darkSet = true, true }},
		}},
		{Label: "Высокий контраст", Checked: g.contrast, Do: func() { g.contrast = !g.contrast }},
		{Label: "Другой исходный цвет", Do: func() { g.seed = (g.seed + 1) % len(seeds) }, Divider: true},
	}}
	return append(ms[:len(ms)-1:len(ms)-1], view, ms[len(ms)-1]) // before Help
}
