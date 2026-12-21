package m3

import (
	"github.com/mago-ui/mago/m3/icons"
	"github.com/mago-ui/mago/paint"
	"github.com/mago-ui/mago/theme"
	"github.com/mago-ui/mago/ui"
)

// SideSheet is the M3 side sheet: supporting content beside the main
// one, at the window's end. The standard sheet sits in the layout (put
// it at the end of a row, given the window's height); ModalSideSheet
// puts one over the window.
//
// The header holds the Title and, if set, a back button (OnBack) and a
// close button (OnClose); Content fills the middle and scrolls if it is
// long; Actions (buttons) go at the bottom over a divider. Width is 256
// unless set. CloseLabel and BackLabel name the buttons for screen
// readers ("Close", "Back" if empty).
type SideSheet struct {
	Title      string
	Content    ui.Node
	Actions    []ui.Node
	OnClose    func()
	OnBack     func()
	Width      float32
	CloseLabel string
	BackLabel  string
}

// NewElement implements ui.Node.
func (SideSheet) NewElement() ui.Element { return newComposite() }

// The M3 2021 side sheet: docked-container-width 256; the standard one
// on surface at elevation 0 with an outline divider on its inner edge,
// the modal one on surface-container-low at elevation 1 with large
// corners on its inner side; the headline title-large on-surface-variant.
const sideSheetWidth = 256

func (s SideSheet) build(cx *ui.Ctx, t *theme.Theme) ui.Node {
	c := &t.Colors
	sheet := s.body(cx, t)
	// The standard sheet: a divider on its start edge, toward the
	// content.
	row := ui.Row(ui.Box{Width: 1, Height: ui.Inf, Color: c.Outline}, ui.Expanded(sheet)) // docked-divider-color: outline
	row.Cross = ui.Stretch
	return group{sem: ui.Semantics{Role: ui.RoleGroup, Label: s.Title},
		child: ui.Box{Width: s.width(), Height: ui.Inf, Color: c.Surface, Child: row}}
}

func (s SideSheet) width() float32 {
	if s.Width > 0 {
		return s.Width
	}
	return sideSheetWidth
}

// body lays out the header, the content and the actions.
func (s SideSheet) body(cx *ui.Ctx, t *theme.Theme) ui.Node {
	c := &t.Colors
	var head []ui.Node
	if s.OnBack != nil {
		head = append(head, IconButton{Icon: icons.ArrowBack, Label: word(cx, s.BackLabel, "Back", "Назад"), OnClick: s.OnBack})
	}
	head = append(head, ui.Expanded(ui.Describe(ui.Semantics{Role: ui.RoleHeading},
		Text{Text: s.Title, Style: TitleLarge, Color: c.OnSurfaceVariant, MaxLines: 1})))
	if s.OnClose != nil {
		head = append(head, IconButton{Icon: icons.Close, Label: word(cx, s.CloseLabel, "Close", "Закрыть"), OnClick: s.OnClose})
	}
	hr := ui.Row(head...)
	hr.Cross, hr.Gap = ui.CrossCenter, 4
	left := float32(24)
	if s.OnBack != nil {
		left = 16
	}
	parts := []ui.Node{
		ui.Box{Width: ui.Inf, Padding: ui.Insets{Left: left, Right: 16, Top: 16, Bottom: 16}, Child: hr},
		ui.Expanded(ui.Scroll{Child: ui.Box{Width: ui.Inf, Padding: ui.Insets{Left: 24, Right: 24, Bottom: 16}, Child: s.Content}}),
	}
	if len(s.Actions) > 0 {
		acts := ui.Wrap{Gap: 8, LineGap: 8, Children: s.Actions} // a narrow sheet puts them on lines
		parts = append(parts, Divider{},
			ui.Box{Width: ui.Inf, Padding: ui.Insets{Left: 24, Right: 24, Top: 16, Bottom: 24}, Child: acts})
	}
	col := ui.Column(parts...)
	col.Cross = ui.Stretch
	return col
}

// ModalSideSheet puts a SideSheet over the window from its end edge,
// over a scrim: it slides in, takes all input, and a press on the scrim
// or Escape calls OnDismiss. Detached keeps it 16 dp off the window's
// edges with all its corners rounded.
type ModalSideSheet struct {
	Open      bool
	Sheet     SideSheet
	Detached  bool
	OnDismiss func()
}

// NewElement implements ui.Node.
func (ModalSideSheet) NewElement() ui.Element { return newComposite() }

func (m ModalSideSheet) build(cx *ui.Ctx, t *theme.Theme) ui.Node {
	c := &t.Colors
	rtl := ui.LocaleOf(cx).RTL
	r := t.Shape.Large
	radii := paint.Radii{TL: r, BL: r} // the inner side: start in LTR
	if rtl {
		radii = paint.Radii{TR: r, BR: r}
	}
	margin := float32(0)
	if m.Detached {
		radii, margin = paint.Radii{TL: r, TR: r, BR: r, BL: r}, 16
	}
	ws := cx.WindowSize()
	sheet := m.Sheet
	if sheet.OnClose == nil {
		sheet.OnClose = m.OnDismiss
	}
	body := group{sem: ui.Semantics{Role: ui.RoleDialog, Label: sheet.Title},
		child: surface{corners: radii, color: c.SurfaceContainerLow, level: 1, steady: true, shadow: c.Shadow,
			child: ui.Box{Width: min(sheet.width(), max(ws.W-2*margin-56, 0)), Height: max(ws.H-2*margin, 0),
				Child: sheet.body(cx, t)}}}
	exitTo := paint.Pt(sheet.width()+margin, 0) // slides back out at the end edge
	if rtl {
		exitTo.X = -exitTo.X
	}
	return ui.Popup{Open: m.Open, Modal: true, Scrim: c.Scrim.WithAlpha(0.32), OnDismiss: m.OnDismiss,
		Exit: sheetExit, ExitTo: exitTo,
		Place: func(win, s ui.Size, _ paint.Rect) paint.Point {
			if rtl {
				return paint.Pt(margin, margin)
			}
			return paint.Pt(win.W-s.W-margin, margin)
		},
		Content: slideIn{child: body, rtl: !rtl}} // in from the end edge
}
