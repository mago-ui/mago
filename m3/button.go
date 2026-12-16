package m3

import (
	"github.com/mago-ui/mago/m3/icons"
	"github.com/mago-ui/mago/paint"
	"github.com/mago-ui/mago/theme"
	"github.com/mago-ui/mago/ui"
)

// ButtonKind is the emphasis of a button, from high to low.
type ButtonKind uint8

// Button kinds. The zero value is Filled.
const (
	Filled ButtonKind = iota
	Tonal
	Elevated
	Outlined
	TextButton
)

// Button is the M3 common button: a label, optionally after an icon.
type Button struct {
	Kind     ButtonKind
	Label    string
	Icon     icons.Icon
	OnClick  func()
	Disabled bool
	// Destructive gives the button M3's error colors, for actions that
	// delete or cannot be undone: a filled button in Error, a tonal one in
	// ErrorContainer, the others with an Error label. Extension: M3 has
	// no destructive button; these are its error roles.
	Destructive bool
}

// NewElement implements ui.Node.
func (Button) NewElement() ui.Element { return newComposite() }

func (b Button) build(_ *ui.Ctx, t *theme.Theme) ui.Node {
	c := &t.Colors
	var container, label, outline paint.Color
	level := -1 // no hover elevation
	switch b.Kind {
	case Filled:
		container, label, level = c.Primary, c.OnPrimary, 0
	case Tonal:
		container, label, level = c.SecondaryContainer, c.OnSecondaryContainer, 0
	case Elevated:
		container, label, level = c.SurfaceContainerLow, c.Primary, 1
	case Outlined:
		label, outline = c.Primary, c.Outline
	case TextButton:
		label = c.Primary
	}
	if b.Destructive {
		switch b.Kind {
		case Filled:
			container, label = c.Error, c.OnError
		case Tonal:
			container, label = c.ErrorContainer, c.OnErrorContainer
		default:
			label = c.Error
		}
	}
	if b.Disabled {
		label = c.OnSurface.WithAlpha(t.State.DisabledContent)
		if container != 0 {
			container = c.OnSurface.WithAlpha(t.State.DisabledContainer)
		}
		if outline != 0 {
			outline = c.OnSurface.WithAlpha(t.State.DisabledContainer)
		}
	}
	// Padding: 24 at the sides, 16 on the side of an icon; text buttons
	// 12 and 16.
	left, right := float32(24), float32(24)
	if b.Kind == TextButton {
		left, right = 12, 12
	}
	if !b.Icon.IsZero() {
		left = 16
		if b.Kind == TextButton {
			left, right = 12, 16
		}
	}
	kids := []ui.Node{Text{Text: b.Label, Style: LabelLarge, Color: label, MaxLines: 1}}
	if !b.Icon.IsZero() {
		kids = append([]ui.Node{Icon{Icon: b.Icon, Size: 18, Color: label}}, kids...)
	}
	row := ui.Row(kids...)
	row.Gap, row.Cross = 8, ui.CrossCenter
	return ui.Clickable{OnClick: b.OnClick, Disabled: b.Disabled, Content: func(s ui.Interaction) ui.Node {
		h := dense(t, 40)
		outline := outline
		if b.Kind == Outlined && s.FocusVisible && !b.Disabled {
			outline = c.Primary // M3: the focused outlined button's outline
			if b.Destructive {
				outline = c.Error
			}
		}
		return withTarget(t, false, surface{radius: h / 2, color: container, outline: outline, width: 1, level: level,
			content: label, state: s, opacity: t.State, shadow: c.Shadow, focus: c.Secondary, disabled: b.Disabled,
			child: ui.Box{Height: h, MinWidth: 48, Padding: ui.Insets{Left: left, Right: right}, Align: ui.Center, Child: row}})
	}}
}
