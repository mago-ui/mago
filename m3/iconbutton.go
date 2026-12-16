package m3

import (
	"github.com/mago-ui/mago/m3/icons"
	"github.com/mago-ui/mago/paint"
	"github.com/mago-ui/mago/theme"
	"github.com/mago-ui/mago/ui"
)

// iconColor, provided by a container, colors the standard icon buttons
// in it, as M3's top app bar gives its navigation icon on-surface.
type iconColor paint.Color

// IconButtonKind is the look of an icon button.
type IconButtonKind uint8

// Icon button kinds. The zero value is Standard: no container.
const (
	Standard IconButtonKind = iota
	FilledIcon
	TonalIcon
	OutlinedIcon
)

// IconButton is a button with only an icon. Label names it for screen
// readers and the tooltip, and must be set. A Toggle button shows
// Selected with the filled icon and its selected colors.
type IconButton struct {
	Kind     IconButtonKind
	Icon     icons.Icon
	Label    string
	Toggle   bool
	Selected bool
	OnClick  func()
	Disabled bool
	// Badge marks the icon: a dot, or a count that screen readers hear
	// after the label.
	Badge Badge
}

// NewElement implements ui.Node.
func (IconButton) NewElement() ui.Element { return newComposite() }

func (b IconButton) build(cx *ui.Ctx, t *theme.Theme) ui.Node {
	c := &t.Colors
	sel := b.Toggle && b.Selected
	var container, icon, outline paint.Color
	switch b.Kind {
	case Standard:
		icon = c.OnSurfaceVariant
		if v, ok := ui.Lookup[iconColor](cx); ok && v != 0 {
			icon = paint.Color(v) // a container's own icon color: the app bar's navigation icon
		}
		if sel {
			icon = c.Primary
		}
	case FilledIcon:
		container, icon = c.Primary, c.OnPrimary
		if b.Toggle && !sel {
			container, icon = c.SurfaceContainerHighest, c.Primary
		}
	case TonalIcon:
		container, icon = c.SecondaryContainer, c.OnSecondaryContainer
		if b.Toggle && !sel {
			container, icon = c.SurfaceContainerHighest, c.OnSurfaceVariant
		}
	case OutlinedIcon:
		icon, outline = c.OnSurfaceVariant, c.Outline
		if sel {
			container, icon, outline = c.InverseSurface, c.InverseOnSurface, 0
		}
	}
	if b.Disabled {
		icon = c.OnSurface.WithAlpha(t.State.DisabledContent)
		if container != 0 {
			container = c.OnSurface.WithAlpha(t.State.DisabledContainer)
		}
		if outline != 0 {
			outline = c.OnSurface.WithAlpha(t.State.DisabledContainer)
		}
	}
	sem := ui.Semantics{Label: b.Label}
	if b.Badge.shows() {
		sem.Description = b.Badge.label()
	}
	var glyph ui.Node = Icon{Icon: b.Icon, Color: icon, Filled: sel}
	if b.Badge.shows() {
		glyph = Badged{Child: glyph, Badge: b.Badge} // the button says it as the description
	}
	if b.Toggle {
		sem.Checked = ui.Unchecked
		if sel {
			sem.Checked = ui.Checked
		}
	}
	return ui.Describe(sem, ui.Clickable{OnClick: b.OnClick, Disabled: b.Disabled, Content: func(s ui.Interaction) ui.Node {
		icon, glyph := icon, glyph
		if b.Kind == OutlinedIcon && !sel && !b.Disabled && s.Pressed {
			// M3: an unselected outlined icon button turns on-surface
			// while pressed.
			icon = c.OnSurface
			glyph = Icon{Icon: b.Icon, Color: icon}
			if b.Badge.shows() {
				glyph = Badged{Child: glyph, Badge: b.Badge}
			}
		}
		return withTarget(t, true, surface{radius: dense(t, 40) / 2, color: container, outline: outline, width: 1, level: -1,
			content: icon, state: s, opacity: t.State, focus: c.Secondary, disabled: b.Disabled,
			child: ui.Box{Width: dense(t, 40), Height: dense(t, 40), Align: ui.Center, Child: glyph}})
	}})
}

// FABSize is the size of a floating action button.
type FABSize uint8

// FAB sizes. The zero value is the standard 56 dp FAB.
const (
	FABStandard FABSize = iota
	FABSmall
	FABLarge
)

// FABColor is the color set of a floating action button.
type FABColor uint8

// FAB colors. The zero value takes the primary container.
const (
	FABPrimary FABColor = iota
	FABSurface
	FABSecondary
	FABTertiary
)

// FAB is the floating action button: the main action of a screen. With
// Text it is the extended FAB, the icon before the text. Label names an
// icon-only FAB for screen readers.
type FAB struct {
	Icon    icons.Icon
	Text    string
	Label   string
	Size    FABSize
	Color   FABColor
	Lowered bool // for FABs on a surface: less elevation
	OnClick func()
}

// NewElement implements ui.Node.
func (FAB) NewElement() ui.Element { return newComposite() }

func (f FAB) build(_ *ui.Ctx, t *theme.Theme) ui.Node {
	c := &t.Colors
	container, content := c.PrimaryContainer, c.OnPrimaryContainer
	switch f.Color {
	case FABSurface:
		container, content = c.SurfaceContainerHigh, c.Primary
	case FABSecondary:
		container, content = c.SecondaryContainer, c.OnSecondaryContainer
	case FABTertiary:
		container, content = c.TertiaryContainer, c.OnTertiaryContainer
	}
	level := 3
	if f.Lowered {
		level = 1
		if f.Color == FABSurface {
			container = c.SurfaceContainerLow
		}
	}
	size, radius, iconSize := float32(56), float32(16), float32(24)
	switch f.Size {
	case FABSmall:
		size, radius = 40, 12
	case FABLarge:
		size, radius, iconSize = 96, 28, 36
	}
	var child ui.Node = ui.Box{Width: size, Height: size, Align: ui.Center,
		Child: Icon{Icon: f.Icon, Size: iconSize, Color: content}}
	if f.Text != "" {
		kids := []ui.Node{Text{Text: f.Text, Style: LabelLarge, Color: content, MaxLines: 1}}
		if !f.Icon.IsZero() {
			kids = append([]ui.Node{Icon{Icon: f.Icon, Color: content}}, kids...)
		}
		row := ui.Row(kids...)
		row.Gap, row.Cross = 12, ui.CrossCenter
		radius = 16
		child = ui.Box{Height: 56, MinWidth: 80, Padding: ui.Insets{Left: 16, Right: 20}, Align: ui.Center, Child: row}
	}
	return ui.Describe(ui.Semantics{Label: f.Label}, ui.Clickable{OnClick: f.OnClick, Content: func(s ui.Interaction) ui.Node {
		return surface{radius: radius, color: container, level: level, content: content, state: s,
			opacity: t.State, shadow: c.Shadow, focus: c.Secondary, child: child}
	}})
}
