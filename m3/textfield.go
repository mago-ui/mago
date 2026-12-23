package m3

import (
	"math"

	"github.com/mago-ui/mago/m3/icons"
	"github.com/mago-ui/mago/paint"
	"github.com/mago-ui/mago/theme"
	"github.com/mago-ui/mago/ui"
	"github.com/mago-ui/mago/ui/key"
)

// FieldKind is the look of a text field.
type FieldKind uint8

// Text field kinds. The zero value is FilledField.
const (
	FilledField FieldKind = iota
	OutlinedField
	searchBar // SearchField: a pill with no label
)

// TextField is the M3 text field: a ui.TextInput in a filled or
// outlined container, with a label that rises out of the way when the
// field has focus or text, optional icons, and supporting text below.
//
//	m3.TextField{Label: "Address", Value: &host, Supporting: "A name or an IP address"}
//	m3.TextField{Kind: m3.OutlinedField, Label: "Port", Value: &port, Error: "A number from 1 to 65535"}
//
// A non-empty Error replaces Supporting and draws the field in the
// error color. Placeholder shows in an empty field with focus, or always
// when there is no Label. Trailing with OnTrailing is an icon button
// (clear, show password), named by TrailingLabel. The field takes the
// width given, or Width, or 280 dp in an unbounded row.
type TextField struct {
	Kind        FieldKind
	Label       string
	Placeholder string
	Value       *string
	Supporting  string
	Error       string

	Leading, Trailing icons.Icon
	TrailingLabel     string
	OnTrailing        func()

	Input     ui.InputKind
	Multiline bool
	Width     float32
	OnChange  func(string)
	OnSubmit  func()
	// OnKey sees key presses before the input (ui.TextInput.OnKey).
	OnKey    func(ui.KeyEvent) bool
	Disabled bool
	// RevealLabel and HideLabel name the visibility toggle a password
	// field (Input ui.InputPassword) gets at its end: "Show password"
	// and "Hide password" by default.
	RevealLabel, HideLabel string

	// A display field shows shown as plain text in place of the input,
	// and looks focused when active: the anchor of a Dropdown.
	display bool
	shown   string
	active  bool
}

// NewElement implements ui.Node.
func (TextField) NewElement() ui.Element { return &fieldElem{} }

// The children of a field, in this order; missing ones are empty boxes.
const (
	fieldInput = iota
	fieldLabel
	fieldPlaceholder
	fieldLeading
	fieldTrailing
	fieldSupporting
)

type fieldElem struct {
	n        TextField
	t        *theme.Theme
	text     string // the text, kept when Value is nil
	focused  bool
	revealed bool // a password shows its text
	rtl      bool
	float    markAnim // 1 while the label is up
	// From layout.
	w, h, left, top float32
	labelW          float32
}

func (e *fieldElem) Update(cx *ui.Ctx, n ui.Node) {
	f := n.(TextField)
	// A password gets M3's visibility toggle at its end, unless the
	// field has an icon there.
	if f.Input == ui.InputPassword && f.Trailing.IsZero() && !f.display {
		f.Trailing, f.TrailingLabel = icons.Visibility, word(cx, f.RevealLabel, "Show password", "Показать пароль")
		if e.revealed {
			f.Trailing, f.TrailingLabel = icons.VisibilityOff, word(cx, f.HideLabel, "Hide password", "Скрыть пароль")
		}
		f.OnTrailing = func() { e.revealed = !e.revealed }
	}
	e.n, e.t = f, theme.Of(cx)
	if f.Value != nil {
		e.text = *f.Value
	}
	if f.display {
		e.text = f.shown
	}
	e.focused = cx.FocusWithin() || f.active
	e.rtl = ui.LocaleOf(cx).RTL
	c := &e.t.Colors
	dis := func(col paint.Color) paint.Color { return enabledColor(e.t, col, f.Disabled) }
	isErr := f.Error != ""

	// The label: primary with focus; while hovered, on-surface in an
	// outlined field; error in an error state, on-error-container while
	// hovered there.
	hovered := cx.Hovered() && !f.Disabled && !e.focused
	labelColor := c.OnSurfaceVariant
	switch {
	case isErr && hovered:
		labelColor = c.OnErrorContainer
	case isErr:
		labelColor = c.Error
	case e.focused:
		labelColor = c.Primary
	case hovered && f.Kind == OutlinedField:
		labelColor = c.OnSurface
	}
	caret := c.Primary
	if isErr {
		caret = c.Error
	}
	trailColor := c.OnSurfaceVariant
	switch {
	case isErr && hovered:
		trailColor = c.OnErrorContainer
	case isErr:
		trailColor = c.Error
	case f.display && e.focused:
		trailColor = c.Primary // a dropdown's arrow (M3 select)
	}
	support := f.Supporting
	supportColor := c.OnSurfaceVariant
	if isErr {
		support, supportColor = f.Error, c.Error
	}

	name := f.Label
	if name == "" {
		name = f.Placeholder
	}
	input := ui.Describe(ui.Semantics{Label: name, Description: support, Disabled: f.Disabled}, ui.TextInput{
		Value: f.Value, Style: e.t.Type.BodyLarge, Multiline: f.Multiline, Kind: f.Input,
		Color: dis(c.OnSurface), CaretColor: caret, SelectionColor: caret.WithAlpha(0.3),
		OnChange: func(s string) {
			e.text = s
			if f.OnChange != nil {
				f.OnChange(s)
			}
		},
		OnSubmit: f.OnSubmit, OnKey: f.OnKey, Disabled: f.Disabled, Reveal: e.revealed,
	})
	switch {
	case f.display:
		input = ui.Describe(ui.Semantics{Hidden: true}, Text{Text: f.shown, Style: BodyLarge, Color: dis(c.OnSurface), MaxLines: 1})
	case !f.Disabled:
		// A right click, the Menu key or Shift+F10 open the edit menu.
		secret := f.Input == ui.InputPassword
		input = ContextMenu{Child: input, Items: editMenu(cx, []editCommand{
			{ui.CommandCut, secret}, {ui.CommandCopy, secret}, {ui.CommandPaste, false}, {ui.CommandSelectAll, false}})}
	}
	hidden := func(s string, style TypeStyle, col paint.Color) ui.Node {
		if s == "" {
			return ui.Box{}
		}
		return ui.Describe(ui.Semantics{Hidden: true}, Text{Text: s, Style: style, Color: col, MaxLines: 1})
	}
	var leading, trailing ui.Node = ui.Box{}, ui.Box{}
	if !f.Leading.IsZero() {
		leading = Icon{Icon: f.Leading, Color: dis(c.OnSurfaceVariant)}
	}
	switch {
	case !f.Trailing.IsZero() && f.OnTrailing != nil:
		trailing = IconButton{Icon: f.Trailing, Label: f.TrailingLabel, OnClick: f.OnTrailing, Disabled: f.Disabled}
	case !f.Trailing.IsZero():
		trailing = Icon{Icon: f.Trailing, Color: dis(trailColor)}
	}
	cx.SetChildren(input,
		hidden(f.Label, BodyLarge, dis(labelColor)),
		hidden(f.Placeholder, BodyLarge, dis(c.OnSurfaceVariant)),
		leading, trailing,
		hidden(support, BodySmall, dis(supportColor)))
	cx.SetFocusable(false)
	if f.Disabled || f.display {
		cx.SetCursor(ui.CursorDefault)
	} else {
		cx.SetCursor(ui.CursorText)
	}
	cx.Redraw()
}

func (e *fieldElem) Layout(cx *ui.Ctx, c ui.Constraints) ui.Size {
	f := &e.n
	w := f.Width
	if w <= 0 {
		w = c.Max.W
		if w >= ui.Inf {
			w = 280
		}
	}
	w = min(max(w, c.Min.W), c.Max.W)
	left, right := float32(16), float32(16)
	if !f.Leading.IsZero() {
		left = 52
	}
	if !f.Trailing.IsZero() {
		right = 52
	}
	// The icons' centers.
	lead, trail := float32(24), w-24
	if f.Kind == searchBar {
		lead, trail = 28, w-28
		left = max(left, 56)
	}
	inW := max(w-left-right, 1)
	loose := func(mw float32) ui.Constraints { return ui.Constraints{Max: ui.Size{W: mw, H: ui.Inf}} }
	ih := cx.Child(fieldInput).Layout(ui.Constraints{Min: ui.Size{W: inW}, Max: ui.Size{W: inW, H: ui.Inf}}).H
	// M3 density takes 4 dp a step off the 56 dp container, 2 at the
	// top and 2 at the bottom.
	base := dense(e.t, 56)
	d := (56 - base) / 2
	top, bottom := 16-d, 16-d
	if f.Kind == FilledField && f.Label != "" {
		top, bottom = 24-d, 8-d
	}
	h := max(base, top+ih+bottom)
	e.w, e.h, e.left, e.top = w, h, left, top

	place := func(i int, x, y, cw float32) {
		k := cx.Child(i)
		if e.rtl {
			x = w - x - cw
		}
		k.Place(paint.Pt(x, y))
	}
	place(fieldInput, left, top, inW)
	e.labelW = cx.Child(fieldLabel).Layout(loose(inW)).W
	cx.Child(fieldLabel).Place(paint.Point{}) // Paint moves it
	place(fieldPlaceholder, left, top, cx.Child(fieldPlaceholder).Layout(loose(inW)).W)
	ls := cx.Child(fieldLeading).Layout(loose(24))
	place(fieldLeading, lead-ls.W/2, base/2-ls.H/2, ls.W)
	ts := cx.Child(fieldTrailing).Layout(loose(48))
	place(fieldTrailing, trail-ts.W/2, base/2-ts.H/2, ts.W)
	total := h
	if ss := cx.Child(fieldSupporting).Layout(loose(max(w-32, 1))); ss.H > 0 {
		place(fieldSupporting, 16, h+4, ss.W)
		total += 4 + ss.H
	}
	return c.Constrain(ui.Size{W: w, H: total})
}

// raised reports whether the label is up: the field has focus or text.
func (e *fieldElem) raised() bool { return e.focused || e.text != "" }

func (e *fieldElem) Paint(cx *ui.Ctx, l *paint.List) {
	f, t := &e.n, e.t
	c := &t.Colors
	isErr := f.Error != ""
	hovered := cx.Hovered() && !f.Disabled
	var state uint8
	if e.raised() {
		state = 1
	}
	up := e.float.progress(cx, state)
	if state == 0 {
		up = 1 - up
	}

	// The border: the filled field's active indicator or the outline.
	border, width := c.OnSurfaceVariant, float32(1)
	if f.Kind == OutlinedField {
		border = c.Outline
	}
	switch {
	case f.Disabled && f.Kind == OutlinedField:
		border = c.OnSurface.WithAlpha(t.State.DisabledContainer)
	case f.Disabled:
		border = c.OnSurface.WithAlpha(t.State.DisabledContent)
	case e.focused && isErr:
		border, width = c.Error, 2
	case e.focused:
		border, width = c.Primary, 2
	case isErr && hovered:
		border = c.OnErrorContainer
	case isErr:
		border = c.Error
	case hovered:
		border = c.OnSurface
	}

	// Where the label goes: over the input, or up in the corner at 3/4
	// size.
	const small = 0.75
	lh := t.Type.BodyLarge.LineHeight
	d := (56 - dense(t, 56)) / 2 // density
	x0, y0 := e.left, 16-d
	x1, y1 := e.left, 8-d
	if f.Kind == OutlinedField {
		x1, y1 = 16, -lh*small/2
	}
	lerp := func(a, b float32) float32 { return a + (b-a)*up }
	scale := lerp(1, small)
	lx, ly := lerp(x0, x1), lerp(y0, y1)
	if e.rtl {
		lx = e.w - lx - e.labelW*scale
	}

	switch f.Kind {
	case searchBar:
		rr := paint.RoundRect(paint.XYWH(0, 0, e.w, e.h), e.h/2)
		bg := c.SurfaceContainerHigh
		if f.Disabled {
			bg = c.OnSurface.WithAlpha(0.04)
		}
		l.FillRRect(rr, paint.Solid(bg))
		if hovered {
			l.FillRRect(rr, paint.Solid(c.OnSurface.WithAlpha(t.State.Hover)))
		}
	case FilledField:
		rr := paint.RRect{Rect: paint.XYWH(0, 0, e.w, e.h), Radii: paint.Radii{TL: 4, TR: 4}}
		bg := c.SurfaceContainerHighest
		if f.Disabled {
			bg = c.OnSurface.WithAlpha(0.04)
		}
		l.FillRRect(rr, paint.Solid(bg))
		if hovered {
			l.FillRRect(rr, paint.Solid(c.OnSurface.WithAlpha(t.State.Hover)))
		}
		l.FillRect(paint.XYWH(0, e.h-width, e.w, width), paint.Solid(border))
	default:
		// The notch: a gap in the outline under the raised label.
		var g0, g1 float32
		if f.Label != "" && up > 0 {
			a, b := x1-4, x1+e.labelW*small+4
			if e.rtl {
				a, b = e.w-b, e.w-a
			}
			mid, half := (a+b)/2, (b-a)/2*up
			g0, g1 = mid-half, mid+half
		}
		l.Stroke(outlinePath(paint.XYWH(0, 0, e.w, e.h).Inset(width/2), 4, g0, g1), paint.Stroke{Width: width}, paint.Solid(border))
	}

	for i := range cx.Len() {
		k := cx.Child(i)
		switch i {
		case fieldLabel:
			l.PushTransform(paint.Translate(lx, ly).Mul(paint.Scale(scale, scale)))
			k.Paint(l)
			l.Pop()
		case fieldPlaceholder:
			if e.text == "" && (e.focused || f.Label == "") {
				k.Paint(l)
			}
		default:
			k.Paint(l)
		}
	}
}

// outlinePath is a rounded rectangle open between x = g0 and g1 along
// its top edge (no gap when g1 <= g0).
func outlinePath(r paint.Rect, rad, g0, g1 float32) *paint.Path {
	var p paint.Path
	const q = math.Pi / 2
	gap := g1 > g0
	if gap {
		p.MoveTo(g1, r.Y0)
	} else {
		p.MoveTo(r.X0+rad, r.Y0)
	}
	p.Arc(r.X1-rad, r.Y0+rad, rad, -q, q)
	p.Arc(r.X1-rad, r.Y1-rad, rad, 0, q)
	p.Arc(r.X0+rad, r.Y1-rad, rad, q, q)
	p.Arc(r.X0+rad, r.Y0+rad, rad, 2*q, q)
	if gap {
		p.LineTo(g0, r.Y0)
	} else {
		p.Close()
	}
	return &p
}

// Event focuses the input on a press anywhere in the field, shows hover,
// and clears a search field on Escape.
func (e *fieldElem) Event(cx *ui.Ctx, ev ui.Event) bool {
	if e.n.Disabled || e.n.display {
		return false
	}
	if k, ok := ev.(ui.KeyEvent); ok {
		if e.n.Kind != searchBar || !k.Pressed || k.Key != key.Escape || !k.Has(0) || e.text == "" || e.n.Value == nil {
			return false
		}
		*e.n.Value, e.text = "", ""
		if e.n.OnChange != nil {
			e.n.OnChange("")
		}
		cx.Changed()
		return true
	}
	p, ok := ev.(ui.PointerEvent)
	if !ok {
		return false
	}
	switch p.Kind {
	case ui.PointerEnter, ui.PointerLeave:
		cx.Rebuild() // the label and icons change color while hovered
	case ui.PointerPress:
		if p.Button == ui.ButtonLeft && p.Pos.Y < e.h {
			cx.Child(fieldInput).FocusFirst()
			return true
		}
	}
	return false
}

// SearchField is the M3 search bar: a pill-shaped field with a search
// icon, Placeholder as its hint, and a button that clears the text when
// there is some. Escape clears it too. ClearLabel names that button for
// screen readers ("Clear" by default); Leading replaces the search
// icon. Value must be set.
//
// Extension: M3's search bar opens a search view; this is the same pill
// as an editable field, for filtering in place.
type SearchField struct {
	Value       *string
	Placeholder string
	OnChange    func(string)
	OnSubmit    func()
	OnKey       func(ui.KeyEvent) bool
	Leading     icons.Icon
	ClearLabel  string
	Width       float32
	Disabled    bool
}

// NewElement implements ui.Node.
func (SearchField) NewElement() ui.Element { return newComposite() }

func (s SearchField) build(cx *ui.Ctx, _ *theme.Theme) ui.Node {
	f := TextField{Kind: searchBar, Placeholder: s.Placeholder, Value: s.Value, Leading: s.Leading,
		OnChange: s.OnChange, OnSubmit: s.OnSubmit, OnKey: s.OnKey, Width: s.Width, Disabled: s.Disabled}
	if f.Leading.IsZero() {
		f.Leading = icons.Search
	}
	if s.Value != nil && *s.Value != "" && !s.Disabled {
		f.Trailing, f.TrailingLabel = icons.Close, word(cx, s.ClearLabel, "Clear", "Очистить")
		f.OnTrailing = func() {
			*s.Value = ""
			if s.OnChange != nil {
				s.OnChange("")
			}
		}
	}
	return f
}
