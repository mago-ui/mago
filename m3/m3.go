// Package m3 holds the Material 3 components: buttons, fields, lists,
// dialogs and the rest, drawn from the theme of package theme with all M3 states,
// keyboard use and semantics.
//
// Components are plain structs; set the fields you need:
//
//	m3.Button{Label: "Save", OnClick: save}
//	m3.Button{Kind: m3.Outlined, Label: "Cancel", Icon: icons.Close, OnClick: cancel}
//	m3.IconButton{Icon: icons.Star, Label: "Favorite", Toggle: true, Selected: fav, OnClick: flip}
//
// Colors, type and shapes come from theme.Of at the component's place in
// the tree.
//
// # The M3 edition
//
// Components follow the M3 2021 spec: the Material Web component tokens
// of tokens/versions/v0_192, which tokens_test.go checks; values of M3
// 2024 and M3 Expressive are not used.
//
// # Extensions
//
// A desktop application needs some elements M3 does not have. They are
// built from M3 roles, type, shapes and state layers, and their
// documentation says "Extension:" and how: TitleBar, MenuBar, ResizeEdges, Panes,
// Tree, Table, Stepper, SearchField, EditRow, SwitchRow, SelectRow, ActionRow,
// SettingsDialog, PickerDialog, CommandPalette, EmptyState, Expandable,
// StatusIndicator and Toolbar (M3 Expressive's docked toolbar), and the
// fields Button.Destructive, Tab.OnClose, Tab.Status, Tab.Menu,
// Tabs.OnMove, Tabs.MoreLabel and ListItem.Selected.
package m3

import (
	"github.com/mago-ui/mago/paint"
	"github.com/mago-ui/mago/text"
	"github.com/mago-ui/mago/theme"
	"github.com/mago-ui/mago/ui"
)

// composite is a component built from other nodes when it updates.
type composite interface {
	ui.Node
	build(cx *ui.Ctx, t *theme.Theme) ui.Node
}

type compositeElem struct{ ui.PassThrough }

func (compositeElem) Update(cx *ui.Ctx, n ui.Node) {
	cx.SetChildren(n.(composite).build(cx, theme.Of(cx)))
}

func newComposite() ui.Element { return compositeElem{} }

// TypeStyle names a style of the M3 type scale.
type TypeStyle uint8

// The type scale. The zero value is BodyMedium, the default text.
const (
	BodyMedium TypeStyle = iota
	BodyLarge
	BodySmall
	DisplayLarge
	DisplayMedium
	DisplaySmall
	HeadlineLarge
	HeadlineMedium
	HeadlineSmall
	TitleLarge
	TitleMedium
	TitleSmall
	LabelLarge
	LabelMedium
	LabelSmall
	// Mono is for addresses, ports, keys and logs (theme.Typography.Mono).
	Mono
)

// Style returns the text style of s in the theme.
func (s TypeStyle) Style(t *theme.Theme) text.Style {
	ty := &t.Type
	return [...]text.Style{
		ty.BodyMedium, ty.BodyLarge, ty.BodySmall, ty.DisplayLarge, ty.DisplayMedium, ty.DisplaySmall,
		ty.HeadlineLarge, ty.HeadlineMedium, ty.HeadlineSmall, ty.TitleLarge, ty.TitleMedium, ty.TitleSmall,
		ty.LabelLarge, ty.LabelMedium, ty.LabelSmall, ty.Mono,
	}[s]
}

// Text shows text in a style of the type scale; Color zero is the
// default text color (OnSurface under a theme).
type Text struct {
	Text     string
	Style    TypeStyle
	Color    paint.Color
	Align    text.Align
	MaxLines int
	// Selectable lets the user select the text and copy it: with the
	// mouse, the keys, and a context menu of Copy and Select All.
	Selectable bool
}

// NewElement implements ui.Node.
func (Text) NewElement() ui.Element { return newComposite() }

func (x Text) build(cx *ui.Ctx, t *theme.Theme) ui.Node {
	n := ui.Text{Text: x.Text, Style: x.Style.Style(t), Color: x.Color, Align: x.Align, MaxLines: x.MaxLines,
		Selectable: x.Selectable, SelectionColor: t.Colors.Primary.WithAlpha(0.3)}
	if !x.Selectable {
		return n
	}
	return ContextMenu{Child: n, Items: editMenu(cx, []editCommand{{ui.CommandCopy, false}, {ui.CommandSelectAll, false}})}
}

// Heading is a Text that screen readers announce as a heading.
func Heading(s string, style TypeStyle) ui.Node {
	return ui.Describe(ui.Semantics{Role: ui.RoleHeading}, Text{Text: s, Style: style})
}

// RichText is text whose parts have their own style, color and links
// (ui.RichText), in a style of the type scale: links take the primary
// color.
type RichText struct {
	Spans    []ui.TextSpan
	Style    TypeStyle
	Color    paint.Color
	Align    text.Align
	MaxLines int
}

// NewElement implements ui.Node.
func (RichText) NewElement() ui.Element { return newComposite() }

func (x RichText) build(_ *ui.Ctx, t *theme.Theme) ui.Node {
	return ui.RichText{Spans: x.Spans, Style: x.Style.Style(t), Color: x.Color, LinkColor: t.Colors.Primary,
		Align: x.Align, MaxLines: x.MaxLines}
}
