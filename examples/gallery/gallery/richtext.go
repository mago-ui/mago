package gallery

import (
	"github.com/mago-ui/mago/m3"
	"github.com/mago-ui/mago/text"
	"github.com/mago-ui/mago/theme"
	"github.com/mago-ui/mago/ui"
)

// richText shows text with parts in their own style: a match, an
// address in a monospace font, a link.
func (g *Components) richText() []ui.Node {
	return []ui.Node{ui.Builder(func(cx *ui.Ctx) ui.Node {
		c := theme.Of(cx).Colors
		mono := text.Style{Family: "monospace"}
		bold := text.Style{Weight: text.Bold}
		col := ui.Column(
			m3.RichText{Style: m3.BodyLarge, Spans: []ui.TextSpan{
				{Text: "Found: "}, {Text: "web", Style: bold}, {Text: "-01 and "}, {Text: "web", Style: bold}, {Text: "-02"}}},
			m3.RichText{Style: m3.BodyMedium, Spans: []ui.TextSpan{
				{Text: "The host does not answer. Check that it is on and connected.\n"},
				{Text: "admin@web-02.daisy.local:22 · timeout 15s", Style: mono, Color: c.OnSurfaceVariant}}},
			m3.RichText{Style: m3.BodyMedium, Spans: []ui.TextSpan{
				{Text: "The user is inherited from "},
				{Text: "daisy.local", OnClick: func() { g.lastAction = "daisy.local" }},
				{Text: ". Last action: " + orDash(g.lastAction)}}},
		)
		col.Children = append(col.Children,
			m3.Text{Text: "Selectable: srv-01.example.org, port 2222. Drag, double-click, or right-click to copy.",
				Style: m3.BodyMedium, Selectable: true})
		col.Gap = 12
		return ui.Box{Width: 560, Child: col}
	})}
}
