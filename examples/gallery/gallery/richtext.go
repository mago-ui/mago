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
				{Text: "Найдено: "}, {Text: "web", Style: bold}, {Text: "-01 и "}, {Text: "web", Style: bold}, {Text: "-02"}}},
			m3.RichText{Style: m3.BodyMedium, Spans: []ui.TextSpan{
				{Text: "Хост не отвечает. Проверьте, что он включён и в сети.\n"},
				{Text: "admin@web-02.romashka.local:22 · timeout 15s", Style: mono, Color: c.OnSurfaceVariant}}},
			m3.RichText{Style: m3.BodyMedium, Spans: []ui.TextSpan{
				{Text: "Пользователь наследуется от "},
				{Text: "romashka.local", OnClick: func() { g.lastAction = "romashka.local" }},
				{Text: ". Последнее: " + orDash(g.lastAction)}}},
		)
		col.Gap = 12
		return ui.Box{Width: 560, Child: col}
	})}
}
