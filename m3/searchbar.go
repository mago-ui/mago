package m3

import (
	"github.com/mago-ui/mago/m3/icons"
	"github.com/mago-ui/mago/theme"
	"github.com/mago-ui/mago/ui"
)

// SearchBar is the M3 search bar: a pill that invites to search and
// opens the search itself (a CommandPalette, the M3 search view) when
// clicked, or on Enter or Space with the focus. It shows a search icon
// (or Leading), the Placeholder, and Trailing items: icon buttons, or a
// hint of the keys that open it. It is 56 dp tall and fills the width
// given, up to 720 dp.
type SearchBar struct {
	Placeholder string
	Leading     icons.Icon
	Trailing    []ui.Node
	OnOpen      func()
}

// NewElement implements ui.Node.
func (SearchBar) NewElement() ui.Element { return newComposite() }

func (b SearchBar) build(_ *ui.Ctx, t *theme.Theme) ui.Node {
	c := &t.Colors
	lead := b.Leading
	if lead.IsZero() {
		lead = icons.Search
	}
	kids := []ui.Node{Icon{Icon: lead, Color: c.OnSurface},
		ui.Expanded(Text{Text: b.Placeholder, Style: BodyLarge, Color: c.OnSurfaceVariant, MaxLines: 1})}
	kids = append(kids, b.Trailing...)
	row := ui.Row(kids...)
	row.Gap, row.Cross = 16, ui.CrossCenter
	return ui.Describe(ui.Semantics{Label: b.Placeholder}, ui.Clickable{OnClick: b.OnOpen, Cursor: ui.CursorText,
		Content: func(s ui.Interaction) ui.Node {
			return widthLimit{max: 720, child: surface{radius: 28, color: c.SurfaceContainerHigh, level: 3, steady: true, shadow: c.Shadow, content: c.OnSurface, state: s,
				opacity: t.State, focus: c.Secondary,
				child: ui.Box{Width: ui.Inf, Height: 56, Padding: ui.Insets{Left: 16, Right: 16}, Align: ui.CenterStart, Child: row}}}
		}})
}
