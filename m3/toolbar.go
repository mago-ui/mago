package m3

import (
	"github.com/mago-ui/mago/theme"
	"github.com/mago-ui/mago/ui"
)

// Toolbar is the M3 docked toolbar: a bar across the bottom of a window
// or a pane, 64 tall, in SurfaceContainer, with the actions of what is
// shown: icon buttons, and a button or FAB that stands out. The actions
// spread over the width, the first and last 16 from the edges; Packed
// groups them in the middle, 8 apart, for few actions on a wide bar.
// Label names the toolbar for screen readers. It goes at the end of a
// column; a top one is a TopAppBar.
//
// Extension: the docked toolbar is from M3 Expressive (2025), not the M3
// 2021 spec Mago follows; it is kept as an extension, in 2021 roles.
type Toolbar struct {
	Actions []ui.Node
	Packed  bool
	Label   string
}

// NewElement implements ui.Node.
func (Toolbar) NewElement() ui.Element { return newComposite() }

func (b Toolbar) build(_ *ui.Ctx, t *theme.Theme) ui.Node {
	row := ui.Row(b.Actions...)
	row.Cross = ui.CrossCenter
	if b.Packed {
		row.Main, row.Gap = ui.MainCenter, 8
	} else {
		row.Main = ui.SpaceBetween
	}
	if len(b.Actions) == 1 {
		row.Main = ui.MainCenter
	}
	return group{sem: ui.Semantics{Role: ui.RoleToolbar, Label: b.Label},
		child: ui.Box{Width: ui.Inf, Height: dense(t, 64), Padding: ui.Symmetric(16, 0), Color: t.Colors.SurfaceContainer,
			Align: ui.Center, Child: row}}
}
