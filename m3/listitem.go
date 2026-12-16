package m3

import (
	"github.com/mago-ui/mago/m3/icons"
	"github.com/mago-ui/mago/paint"
	"github.com/mago-ui/mago/theme"
	"github.com/mago-ui/mago/ui"
	"github.com/mago-ui/mago/ui/key"
)

// rowSpec is what a list row shows.
type rowSpec struct {
	lead                     icons.Icon
	leadNode                 ui.Node // in place of lead: an avatar, a checkbox
	overline, head, sup      string
	trailing                 ui.Node
	clickable, disabled, sel bool
}

// listRow lays out an M3 list item: the leading icon, the headline with
// an overline over it and supporting text under it, and trailing content
// at the end, 16 dp from both edges; 56 dp tall with one line, 72 with
// two, 88 with three. A
// clickable row gets the state layer.
func listRow(t *theme.Theme, s ui.Interaction, r rowSpec) ui.Node {
	c := &t.Colors
	var kids []ui.Node
	switch {
	case r.leadNode != nil:
		kids = append(kids, r.leadNode)
	case !r.lead.IsZero():
		kids = append(kids, Icon{Icon: r.lead, Color: enabledColor(t, c.OnSurfaceVariant, r.disabled)})
	}
	var texts []ui.Node
	if r.overline != "" {
		texts = append(texts, Text{Text: r.overline, Style: LabelSmall, Color: enabledColor(t, c.OnSurfaceVariant, r.disabled), MaxLines: 1})
	}
	head := c.OnSurface
	if r.disabled {
		head = c.OnSurface.WithAlpha(0.3) // M3 list: 0.3, not the usual 0.38
	}
	texts = append(texts, Text{Text: r.head, Style: BodyLarge, Color: head, MaxLines: 1})
	if r.sup != "" {
		texts = append(texts, Text{Text: r.sup, Style: BodyMedium, Color: enabledColor(t, c.OnSurfaceVariant, r.disabled), MaxLines: 2})
	}
	kids = append(kids, ui.Expanded(ui.Column(texts...)))
	if r.trailing != nil {
		kids = append(kids, r.trailing)
	}
	row := ui.Row(kids...)
	row.Gap, row.Cross = 16, ui.CrossCenter
	h := float32(56)
	switch {
	case r.overline != "" && r.sup != "":
		h = 88
	case r.overline != "" || r.sup != "":
		h = 72
	}
	box := ui.Box{Width: ui.Inf, MinHeight: dense(t, h), Padding: ui.Insets{Left: 16, Right: 16, Top: 8, Bottom: 8},
		Align: ui.CenterStart, Child: row}
	if !r.clickable {
		return box
	}
	var bg paint.Color
	if r.sel {
		bg = c.SecondaryContainer
	}
	return surface{color: bg, content: c.OnSurface, state: s, opacity: t.State, focus: c.Secondary,
		disabled: r.disabled, child: box}
}

// ListItem is a row of an M3 list: a headline, optional supporting text
// under it (up to two lines) and an overline over it, a leading icon or
// other leading content (an avatar, a checkbox), and trailing content
// such as a button or a short text. With OnClick the whole row is a
// button; Selected tints it.
type ListItem struct {
	Overline             string
	Headline, Supporting string
	Leading              icons.Icon
	LeadingContent       ui.Node
	Trailing             ui.Node
	OnClick              func()
	// Extension: M3 list items have no selected state; Selected fills
	// the row with secondary-container, as the navigation drawer marks
	// its active item.
	Selected bool
	Disabled bool
}

// NewElement implements ui.Node.
func (ListItem) NewElement() ui.Element { return newComposite() }

func (it ListItem) build(_ *ui.Ctx, t *theme.Theme) ui.Node {
	r := rowSpec{lead: it.Leading, leadNode: it.LeadingContent, overline: it.Overline, head: it.Headline,
		sup: it.Supporting, trailing: it.Trailing, disabled: it.Disabled, sel: it.Selected}
	if it.OnClick == nil {
		return ui.Describe(ui.Semantics{Role: ui.RoleListItem, Selected: it.Selected, Disabled: it.Disabled},
			listRow(t, ui.Interaction{}, r))
	}
	r.clickable = true
	return ui.Describe(ui.Semantics{Label: it.Headline, Description: it.Supporting, Selected: it.Selected},
		ui.Clickable{OnClick: it.OnClick, Disabled: it.Disabled, Content: func(s ui.Interaction) ui.Node {
			return listRow(t, s, r)
		}})
}

// SwitchRow is a list row with a switch at its end; a click anywhere on
// the row flips it.
//
// Extension: M3 has no settings rows: it is an M3 list item with an M3
// switch.
type SwitchRow struct {
	Headline, Supporting string
	Leading              icons.Icon
	Checked              bool
	OnChange             func(bool)
	Disabled             bool
}

// NewElement implements ui.Node.
func (SwitchRow) NewElement() ui.Element { return newComposite() }

func (r SwitchRow) build(_ *ui.Ctx, t *theme.Theme) ui.Node {
	sem := ui.Semantics{Role: ui.RoleSwitch, Label: r.Headline, Description: r.Supporting, Checked: ui.Unchecked, Disabled: r.Disabled}
	if r.Checked {
		sem.Checked = ui.Checked
	}
	var click func()
	if r.OnChange != nil {
		click = func() { r.OnChange(!r.Checked) }
	}
	return ui.Describe(sem, ui.Clickable{OnClick: click, Disabled: r.Disabled, Content: func(s ui.Interaction) ui.Node {
		// The row shows the state layer; the switch shows only its own
		// pressed handle.
		ts := ui.Interaction{Pressed: s.Pressed, Disabled: s.Disabled}
		return listRow(t, s, rowSpec{lead: r.Leading, head: r.Headline, sup: r.Supporting, clickable: true,
			disabled: r.Disabled, trailing: switchTrack{on: r.Checked, state: ts, t: t}})
	}})
}

// ActionRow is a list row with a text button at its end that does
// something about the row: «Подключить», «Сбросить».
//
// Extension: M3 has no settings rows: it is an M3 list item with an M3
// text button.
type ActionRow struct {
	Headline, Supporting string
	Leading              icons.Icon
	Action               string
	ActionIcon           icons.Icon
	OnAction             func()
	Disabled             bool
}

// NewElement implements ui.Node.
func (ActionRow) NewElement() ui.Element { return newComposite() }

func (r ActionRow) build(*ui.Ctx, *theme.Theme) ui.Node {
	return ListItem{Headline: r.Headline, Supporting: r.Supporting, Leading: r.Leading, Disabled: r.Disabled,
		Trailing: Button{Kind: TextButton, Label: r.Action, Icon: r.ActionIcon, OnClick: r.OnAction, Disabled: r.Disabled}}
}

// EditRow is a list row whose value is edited in place: it shows the
// headline over the value (or Placeholder when empty), and a click,
// Enter or F2 turns it into a text field. Enter or the check button
// commits the text through OnChange, as does leaving the field; Escape
// drops it. Validate, if set, returns an error message that keeps the
// field open.
//
// Placeholder can show a value that applies while the row has none of
// its own, such as one inherited from a folder ("22 — из папки
// «Клиенты»"). Action adds an icon button at the end of the row while
// it is not edited, for what goes with the value: resetting it to the
// inherited one, choosing a file. Password shows dots in place of the
// value and edits it in a password field.
//
// Extension: M3 has no settings rows: it is an M3 list item, edited in a
// filled text field.
type EditRow struct {
	Headline    string
	Leading     icons.Icon
	Value       string
	Placeholder string
	OnChange    func(string)
	Validate    func(string) string
	DoneLabel   string // names the check button; «Готово» by default
	Disabled    bool
	Password    bool

	Action      icons.Icon
	ActionLabel string
	OnAction    func()
}

// NewElement implements ui.Node.
func (EditRow) NewElement() ui.Element { return &editRowElem{} }

type editRowElem struct {
	ui.PassThrough
	n        EditRow
	editing  bool
	draft    string
	errText  string
	hadFocus bool // the field had focus at the last update
	focusNow bool // give the field or the row the focus after this update
}

func (e *editRowElem) start() {
	e.editing, e.draft, e.errText, e.focusNow = true, e.n.Value, "", true
}

// commit ends editing with the draft, unless it is invalid.
func (e *editRowElem) commit() bool {
	if e.n.Validate != nil {
		if msg := e.n.Validate(e.draft); msg != "" {
			e.errText = msg
			return false
		}
	}
	e.editing, e.errText, e.focusNow = false, "", true
	if e.draft != e.n.Value && e.n.OnChange != nil {
		e.n.OnChange(e.draft)
	}
	return true
}

func (e *editRowElem) cancel() { e.editing, e.errText, e.focusNow = false, "", true }

func (e *editRowElem) Update(cx *ui.Ctx, n ui.Node) {
	e.n = n.(EditRow)
	t := theme.Of(cx)
	if e.n.Disabled {
		e.editing = false
	}
	// Leaving the field commits it, or keeps it open on an error.
	if e.editing && e.hadFocus && !cx.FocusWithin() && !e.commit() {
		e.focusNow = true
	}
	if !e.editing {
		value, semValue := e.n.Value, e.n.Value
		if e.n.Password && value != "" {
			value, semValue = "••••••••", "" // not even the length
		}
		var hint string // what applies without a value, for screen readers too
		if value == "" {
			value, hint = e.n.Placeholder, e.n.Placeholder
		}
		var row ui.Node = ui.Describe(ui.Semantics{Label: e.n.Headline, Value: semValue, Description: hint, Password: e.n.Password},
			ui.Clickable{OnClick: e.start, Disabled: e.n.Disabled, Content: func(s ui.Interaction) ui.Node {
				return listRow(t, s, rowSpec{lead: e.n.Leading, head: e.n.Headline, sup: value, clickable: true, disabled: e.n.Disabled,
					trailing: ui.Describe(ui.Semantics{Hidden: true}, Icon{Icon: icons.Edit, Color: enabledColor(t, t.Colors.OnSurfaceVariant, e.n.Disabled)})})
			}})
		if !e.n.Action.IsZero() {
			// Beside the row, not in it: a control of its own for the
			// keyboard and screen readers.
			r := ui.Row(ui.Expanded(row), ui.Pad(ui.Insets{Right: 12}, IconButton{Icon: e.n.Action, Label: e.n.ActionLabel,
				OnClick: e.n.OnAction, Disabled: e.n.Disabled || e.n.OnAction == nil}))
			r.Cross = ui.CrossCenter
			row = r
		}
		cx.SetChildren(row)
	} else {
		done := e.n.DoneLabel
		if done == "" {
			done = "Готово"
		}
		var input ui.InputKind
		if e.n.Password {
			input = ui.InputPassword
		}
		f := TextField{Label: e.n.Headline, Value: &e.draft, Leading: e.n.Leading, Placeholder: e.n.Placeholder, Input: input,
			Error: e.errText, Trailing: icons.Check, TrailingLabel: done,
			OnTrailing: func() { e.commit() },
			OnChange:   func(string) { e.errText = "" },
			OnSubmit:   func() { e.commit() }}
		cx.SetChildren(ui.Pad(ui.Symmetric(16, 8), f))
	}
	if e.focusNow {
		e.focusNow = false
		cx.FocusFirst()
	}
	e.hadFocus = e.editing && cx.FocusWithin()
}

// Event starts editing on F2 and drops the edit on Escape.
func (e *editRowElem) Event(cx *ui.Ctx, ev ui.Event) bool {
	k, ok := ev.(ui.KeyEvent)
	if !ok || !k.Pressed || !k.Has(0) || e.n.Disabled {
		return false
	}
	switch {
	case k.Key == key.F2 && !e.editing:
		e.start()
	case k.Key == key.Escape && e.editing:
		e.cancel()
	default:
		return false
	}
	cx.Rebuild()
	return true
}
