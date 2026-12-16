package m3

import (
	"github.com/mago-ui/mago/text"
	"github.com/mago-ui/mago/theme"
	"github.com/mago-ui/mago/ui"
)

// AppBarKind is the size of a top app bar.
type AppBarKind uint8

// Top app bar kinds. The zero value is SmallAppBar.
const (
	SmallAppBar  AppBarKind = iota // 64 dp, the title after the navigation button
	CenterAppBar                   // 64 dp, the title in the middle
	MediumAppBar                   // 112 dp, the title on a second row
	LargeAppBar                    // 152 dp, a larger title on a second row
)

// TopAppBar is the M3 top app bar: a navigation button at the start
// (Leading: back, menu), the screen's title, and actions at the end
// (icon buttons). Scrolled tints it, as M3 does when the content under
// it is scrolled.
type TopAppBar struct {
	Kind     AppBarKind
	Title    string
	Leading  ui.Node
	Actions  []ui.Node
	Scrolled bool
}

// NewElement implements ui.Node.
func (TopAppBar) NewElement() ui.Element { return newComposite() }

func (b TopAppBar) build(_ *ui.Ctx, t *theme.Theme) ui.Node {
	c := &t.Colors
	bg := c.Surface
	if b.Scrolled {
		bg = c.SurfaceContainer
	}
	var lead ui.Node = ui.Box{Width: 4}
	if b.Leading != nil {
		lead = ui.Provide(iconColor(c.OnSurface), b.Leading) // M3: the navigation icon is on-surface
	}
	acts := ui.Row(b.Actions...)
	acts.Cross = ui.CrossCenter
	top := func(middle ui.Node) ui.Node {
		r := ui.Row(lead, ui.Expanded(middle), acts)
		r.Cross, r.Gap = ui.CrossCenter, 4
		return ui.Box{Width: ui.Inf, Height: 64, Padding: ui.Symmetric(4, 0), Align: ui.CenterStart, Child: r}
	}
	title := func(style TypeStyle, align text.Align) ui.Node {
		return ui.Describe(ui.Semantics{Role: ui.RoleHeading},
			Text{Text: b.Title, Style: style, Color: c.OnSurface, MaxLines: 1, Align: align})
	}
	var body ui.Node
	switch b.Kind {
	case SmallAppBar:
		body = top(ui.Pad(ui.Insets{Left: 4}, title(TitleLarge, text.Start)))
	case CenterAppBar:
		// The title is centered in the bar, not between the buttons.
		body = ui.Stack{Align: ui.Center, Children: []ui.Node{top(ui.Box{}),
			ui.Box{Width: ui.Inf, Height: 64, Padding: ui.Symmetric(64, 0), Align: ui.Center, Child: title(TitleLarge, text.Center)}}}
	case MediumAppBar, LargeAppBar:
		style, h, bottom := HeadlineSmall, float32(112), float32(24)
		if b.Kind == LargeAppBar {
			style, h, bottom = HeadlineMedium, 152, 28
		}
		col := ui.Column(top(ui.Box{}), ui.Expanded(ui.Box{Width: ui.Inf, Padding: ui.Insets{Left: 16, Right: 16, Bottom: bottom},
			Align: ui.Align{X: 0, Y: 1}, Child: title(style, text.Start)}))
		col.Cross = ui.Stretch
		body = ui.Box{Height: h, Child: col}
	}
	return group{sem: ui.Semantics{Role: ui.RoleGroup, Label: b.Title},
		child: ui.Box{Width: ui.Inf, Color: bg, Child: body}}
}
