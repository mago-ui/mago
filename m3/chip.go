package m3

import (
	"github.com/mago-ui/mago/m3/icons"
	"github.com/mago-ui/mago/paint"
	"github.com/mago-ui/mago/theme"
	"github.com/mago-ui/mago/ui"
	"github.com/mago-ui/mago/ui/key"
)

// chipSpec is what a chip shows.
type chipSpec struct {
	label                  string
	lead                   icons.Icon
	leadColor              paint.Color
	container, outline, fg paint.Color
	level                  int
	disabled               bool
	corners                paint.Radii
	// focusOutline is the outline with keyboard focus; pressLayer the
	// color of the pressed layer, when M3 gives it another one.
	focusOutline, pressLayer   paint.Color
	padLeft, padRight, minWide float32
}

// chipColors returns the colors of an unselected chip: outlined, or on
// a raised container when elevated.
func chipColors(t *theme.Theme, elevated, disabled bool, fg, lead paint.Color) chipSpec {
	c := &t.Colors
	sp := chipSpec{outline: c.Outline, focusOutline: c.OnSurfaceVariant, fg: fg, leadColor: lead, level: -1}
	if elevated {
		sp.container, sp.outline, sp.level = c.SurfaceContainerLow, 0, 1
	}
	if disabled {
		sp.disable(t)
	}
	return sp
}

// disable turns the colors to the disabled ones.
func (sp *chipSpec) disable(t *theme.Theme) {
	c := &t.Colors
	sp.disabled = true
	sp.fg = c.OnSurface.WithAlpha(t.State.DisabledContent)
	sp.leadColor = sp.fg
	if sp.outline != 0 {
		sp.outline = c.OnSurface.WithAlpha(t.State.DisabledContainer)
	}
	if sp.container != 0 {
		sp.container, sp.level = c.OnSurface.WithAlpha(t.State.DisabledContainer), 0
	}
}

// chipBody draws a chip: 32 dp tall, 8 dp corners, the icon and label
// with 16 dp at the sides (8 on the side of an icon).
func chipBody(t *theme.Theme, s ui.Interaction, sp chipSpec) ui.Node {
	var kids []ui.Node
	left := float32(16)
	if !sp.lead.IsZero() {
		kids = append(kids, Icon{Icon: sp.lead, Size: 18, Color: sp.leadColor})
		left = 8
	}
	if sp.padLeft > 0 {
		left = sp.padLeft
	}
	right := float32(16)
	if sp.padRight > 0 {
		right = sp.padRight
	}
	kids = append(kids, Text{Text: sp.label, Style: LabelLarge, Color: sp.fg, MaxLines: 1})
	row := ui.Row(kids...)
	row.Gap, row.Cross = 8, ui.CrossCenter
	outline := sp.outline
	if s.FocusVisible && outline != 0 && sp.focusOutline != 0 && !sp.disabled {
		outline = sp.focusOutline
	}
	return surface{radius: t.Shape.Small, corners: sp.corners, color: sp.container, outline: outline, width: 1,
		level: sp.level, shadow: t.Colors.Shadow, content: sp.fg, pressLayer: sp.pressLayer, state: s, opacity: t.State, focus: t.Colors.Secondary,
		disabled: sp.disabled, child: ui.Box{Height: dense(t, 32), MinWidth: sp.minWide, Padding: ui.Insets{Left: left, Right: right}, Align: ui.Center, Child: row}}
}

// AssistChip is the M3 assist chip: a smart shortcut to an action about
// the content ("Открыть в терминале"), with an optional icon. Elevated
// puts it on a raised container instead of an outline, for chips over
// images or busy backgrounds.
type AssistChip struct {
	Label    string
	Icon     icons.Icon
	OnClick  func()
	Elevated bool
	Disabled bool
}

// NewElement implements ui.Node.
func (AssistChip) NewElement() ui.Element { return newComposite() }

func (a AssistChip) build(_ *ui.Ctx, t *theme.Theme) ui.Node {
	sp := chipColors(t, a.Elevated, a.Disabled, t.Colors.OnSurface, t.Colors.Primary)
	sp.label, sp.lead, sp.focusOutline = a.Label, a.Icon, t.Colors.OnSurface
	return ui.Clickable{OnClick: a.OnClick, Disabled: a.Disabled, Content: func(s ui.Interaction) ui.Node {
		return withTarget(t, false, chipBody(t, s, sp))
	}}
}

// SuggestionChip is the M3 suggestion chip: a suggested reply or search
// that fills in when clicked.
type SuggestionChip struct {
	Label    string
	Icon     icons.Icon
	OnClick  func()
	Elevated bool
	Disabled bool
}

// NewElement implements ui.Node.
func (SuggestionChip) NewElement() ui.Element { return newComposite() }

func (a SuggestionChip) build(_ *ui.Ctx, t *theme.Theme) ui.Node {
	sp := chipColors(t, a.Elevated, a.Disabled, t.Colors.OnSurfaceVariant, t.Colors.Primary)
	sp.label, sp.lead = a.Label, a.Icon
	return ui.Clickable{OnClick: a.OnClick, Disabled: a.Disabled, Content: func(s ui.Interaction) ui.Node {
		return withTarget(t, false, chipBody(t, s, sp))
	}}
}

// FilterChip is the M3 filter chip: an option of a filter that is on or
// off, as a checkbox is. Selected fills it and shows a check in place of
// the icon.
type FilterChip struct {
	Label    string
	Icon     icons.Icon
	Selected bool
	OnChange func(selected bool)
	Elevated bool
	Disabled bool
}

// NewElement implements ui.Node.
func (FilterChip) NewElement() ui.Element { return newComposite() }

func (f FilterChip) build(_ *ui.Ctx, t *theme.Theme) ui.Node {
	c := &t.Colors
	sp := chipColors(t, f.Elevated, false, c.OnSurfaceVariant, c.Primary)
	sp.label, sp.lead = f.Label, f.Icon
	// M3 swaps the pressed layer: on-secondary-container on an
	// unselected chip, on-surface-variant on a selected one.
	sp.pressLayer = c.OnSecondaryContainer
	if f.Selected {
		sp.container, sp.outline, sp.fg, sp.leadColor = c.SecondaryContainer, 0, c.OnSecondaryContainer, c.OnSecondaryContainer
		sp.lead, sp.pressLayer = icons.Check, c.OnSurfaceVariant
		sp.level = 0 // raised to level 1 while hovered
		if f.Elevated {
			sp.level = 1
		}
	}
	if f.Disabled {
		sp.disable(t)
	}
	sem := ui.Semantics{Role: ui.RoleCheckBox, Checked: ui.Unchecked, Disabled: f.Disabled}
	if f.Selected {
		sem.Checked = ui.Checked
	}
	var click func()
	if f.OnChange != nil {
		click = func() { f.OnChange(!f.Selected) }
	}
	return ui.Describe(sem, ui.Clickable{OnClick: click, Disabled: f.Disabled, Content: func(s ui.Interaction) ui.Node {
		return withTarget(t, false, chipBody(t, s, sp))
	}})
}

// InputChip is the M3 input chip: a piece of information the user
// entered, such as a tag or an address, with a button that removes it.
// Backspace or Delete on the focused chip removes it too. RemoveLabel
// names the button for screen readers («Удалить» by default, followed by
// the label).
type InputChip struct {
	Label       string
	Icon        icons.Icon
	Selected    bool
	OnClick     func()
	OnRemove    func()
	RemoveLabel string
	Disabled    bool
}

// NewElement implements ui.Node.
func (InputChip) NewElement() ui.Element { return &inputChipElem{} }

type inputChipElem struct {
	ui.PassThrough
	n InputChip
	// The outline, drawn over the two parts: focusOutline while one of
	// them has keyboard focus.
	outline, focusOutline paint.Color
	container             paint.Color
	radius, band          float32
}

func (e *inputChipElem) Update(cx *ui.Ctx, n ui.Node) {
	e.n = n.(InputChip)
	t := theme.Of(cx)
	c := &t.Colors
	in := e.n
	r := t.Shape.Small
	start, end := paint.Radii{TL: r, BL: r}, paint.Radii{TR: r, BR: r}
	if ui.LocaleOf(cx).RTL {
		start, end = end, start
	}
	fg, outline := c.OnSurfaceVariant, c.Outline
	lead := c.OnSurfaceVariant
	var container paint.Color
	if in.Selected {
		fg, outline, container, lead = c.OnSecondaryContainer, 0, c.SecondaryContainer, c.Primary
	}
	if in.Disabled {
		fg = c.OnSurface.WithAlpha(t.State.DisabledContent)
		if outline != 0 {
			outline = c.OnSurface.WithAlpha(t.State.DisabledContainer)
		}
		if container != 0 {
			container = c.OnSurface.WithAlpha(t.State.DisabledContainer)
		}
	}
	if in.Disabled {
		lead = fg
	}
	main := chipSpec{label: in.Label, lead: in.Icon, leadColor: lead, fg: fg, level: -1, disabled: in.Disabled,
		corners: start, padLeft: 12, padRight: 8}
	if !in.Icon.IsZero() {
		main.padLeft = 8
	}
	if in.OnRemove == nil {
		main.corners, main.padRight = paint.Radii{}, 12
	}
	kids := []ui.Node{ui.Describe(ui.Semantics{Selected: in.Selected},
		ui.Clickable{OnClick: in.OnClick, Disabled: in.Disabled, Content: func(s ui.Interaction) ui.Node {
			return withTarget(t, false, chipBody(t, s, main)) // 48 dp to press, 32 dp drawn
		}})}
	if in.OnRemove != nil {
		name := in.RemoveLabel
		if name == "" {
			name = "Удалить"
		}
		kids = append(kids, ui.Describe(ui.Semantics{Label: name + ": " + in.Label},
			ui.Clickable{OnClick: in.OnRemove, Disabled: in.Disabled, Content: func(s ui.Interaction) ui.Node {
				return withTarget(t, false, surface{corners: end, content: fg, state: s, opacity: t.State, focus: c.Secondary, disabled: in.Disabled,
					child: ui.Box{Width: 26, Height: dense(t, 32), Padding: ui.Insets{Right: 8}, Align: ui.CenterStart,
						Child: Icon{Icon: icons.Close, Size: 18, Color: fg}}})
			}}))
	}
	row := ui.Row(kids...)
	row.Cross = ui.CrossCenter
	e.outline, e.focusOutline, e.radius = outline, c.OnSurfaceVariant, r
	e.container, e.band = container, dense(t, 32)
	if in.Disabled {
		e.focusOutline = outline
	}
	cx.SetChildren(row)
}

// Paint draws the parts, then the outline: on-surface-variant while a
// part has keyboard focus, as M3 has it.
//
// The parts are 48 dp tall to press; the chip is drawn in the 32 dp band
// across their middle.
func (e *inputChipElem) Paint(cx *ui.Ctx, l *paint.List) {
	sz := cx.Size()
	band := paint.XYWH(0, (sz.H-e.band)/2, sz.W, e.band)
	if e.container != 0 {
		l.FillRRect(paint.RoundRect(band, e.radius), paint.Solid(e.container))
	}
	cx.PaintChildren(l)
	o := e.outline
	if o == 0 {
		return
	}
	if cx.FocusVisibleWithin() {
		o = e.focusOutline
	}
	l.StrokeRRect(paint.RoundRect(band.Inset(0.5), e.radius-0.5), paint.Stroke{Width: 1}, paint.Solid(o))
}

// Event removes the chip on Backspace or Delete.
func (e *inputChipElem) Event(cx *ui.Ctx, ev ui.Event) bool {
	k, ok := ev.(ui.KeyEvent)
	if !ok || !k.Pressed || !k.Has(0) || e.n.Disabled || e.n.OnRemove == nil ||
		(k.Key != key.Backspace && k.Key != key.Delete) {
		return false
	}
	e.n.OnRemove()
	cx.Changed()
	return true
}

// ChipSet lays chips out in lines that wrap, 8 dp apart. Label names
// the set for screen readers.
type ChipSet struct {
	Chips []ui.Node
	Label string
}

// NewElement implements ui.Node.
func (ChipSet) NewElement() ui.Element { return newComposite() }

func (s ChipSet) build(*ui.Ctx, *theme.Theme) ui.Node {
	return group{sem: ui.Semantics{Role: ui.RoleGroup, Label: s.Label}, child: ui.Wrap{Gap: 8, LineGap: 8, Children: s.Chips}}
}
