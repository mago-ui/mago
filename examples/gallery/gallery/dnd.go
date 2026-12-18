package gallery

import (
	"strings"

	"github.com/mago-ui/mago/m3"
	"github.com/mago-ui/mago/m3/icons"
	"github.com/mago-ui/mago/theme"
	"github.com/mago-ui/mago/ui"
)

// dnd is the gallery's drag and drop with other applications: a zone
// files and text drop on, and a row that drags its text out.
type dnd struct {
	over    bool
	dropped string
	ended   string
}

func (g *Components) dndSection() []ui.Node {
	s := &g.dnd
	zone := ui.Builder(func(cx *ui.Ctx) ui.Node {
		t := theme.Of(cx)
		c := t.Colors
		border, fill := c.OutlineVariant, c.SurfaceContainerLow
		if s.over {
			border, fill = c.Primary, c.PrimaryContainer
		}
		text := "Перетащите сюда файлы из файлового менеджера или текст из редактора."
		if s.dropped != "" {
			text = s.dropped
		}
		return ui.DropTarget{
			OnHover: func(over bool) { s.over = over },
			OnDrop: func(d ui.Drop) {
				switch {
				case len(d.Paths) > 0:
					s.dropped = "Файлы: " + strings.Join(d.Paths, ", ")
				case len(d.URIs) > 0:
					s.dropped = "Ссылки: " + strings.Join(d.URIs, ", ")
				default:
					s.dropped = "Текст: " + d.Text
				}
			},
			Child: ui.Box{Width: 480, Height: 96, Color: fill, Radius: t.Shape.Medium, BorderWidth: 1, BorderColor: border,
				Padding: ui.All(16), Child: m3.Text{Text: text, Style: m3.BodyMedium, Color: c.OnSurfaceVariant}}}
	})
	// Drawn as an assist chip, without the chip's button: a button would
	// take the press, and the drag would never start.
	chip := ui.Builder(func(cx *ui.Ctx) ui.Node {
		t := theme.Of(cx)
		c := t.Colors
		row := ui.Row(m3.Icon{Icon: icons.OpenInNew, Size: 18, Color: c.Primary},
			m3.Text{Text: "Тащите меня в другое приложение", Style: m3.LabelLarge, Color: c.OnSurface})
		row.Gap, row.Cross = 8, ui.CrossCenter
		chip := ui.Box{Height: 32, Radius: t.Shape.Small, BorderWidth: 1, BorderColor: c.Outline,
			Padding: ui.Insets{Left: 8, Right: 16}, Align: ui.CenterStart, Child: row}
		return ui.Box{Height: 48, Align: ui.CenterStart, Child: chip} // the chip's 48 dp target
	})
	source := dragOut{child: chip,
		data: ui.DragData{Text: "Привет из Mago"}, onEnd: func(a ui.DropAction) {
			s.ended = map[ui.DropAction]string{ui.DropNone: "отменено", ui.DropCopy: "скопировано", ui.DropMove: "перенесено"}[a]
		}}
	row := ui.Row(source, m3.Text{Text: "Последнее перетаскивание: " + orDash(s.ended)})
	row.Gap, row.Cross = 12, ui.CrossCenter
	return []ui.Node{zone, row}
}

// dragOut drags data out when the pointer moves with the button held
// over its child.
type dragOut struct {
	child ui.Node
	data  ui.DragData
	onEnd func(ui.DropAction)
}

func (dragOut) NewElement() ui.Element { return &dragOutElem{} }

type dragOutElem struct {
	ui.PassThrough
	n       dragOut
	pressed bool
}

func (e *dragOutElem) Update(cx *ui.Ctx, n ui.Node) {
	e.n = n.(dragOut)
	cx.SetChildren(e.n.child)
	cx.SetCursor(ui.CursorGrab)
}

func (e *dragOutElem) Event(cx *ui.Ctx, ev ui.Event) bool {
	p, ok := ev.(ui.PointerEvent)
	if !ok {
		return false
	}
	switch p.Kind {
	case ui.PointerPress:
		e.pressed = p.Button == ui.ButtonLeft
		return e.pressed
	case ui.PointerMove:
		if e.pressed && p.Buttons&ui.ButtonLeft != 0 {
			e.pressed = false
			_ = cx.StartDrag(e.n.data, e.n.onEnd)
			return true
		}
	case ui.PointerRelease:
		e.pressed = false
	}
	return false
}
