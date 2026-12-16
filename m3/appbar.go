package m3

import (
	"github.com/mago-ui/mago/text"
	"github.com/mago-ui/mago/theme"
	"github.com/mago-ui/mago/ui"
)

// AppBarKind is the size of a top app bar.
type AppBarKind uint8

// Top app bar kinds. The zero value is SmallAppBar.
const (
	SmallAppBar  AppBarKind = iota // 64 dp, the title after the navigation button
	CenterAppBar                   // 64 dp, the title in the middle
	MediumAppBar                   // 112 dp, the title on a second row
	LargeAppBar                    // 152 dp, a larger title on a second row
)

// TopAppBar is the M3 top app bar: a navigation button at the start
// (Leading: back, menu), the screen's title, and actions at the end
// (icon buttons). Scrolled tints it surface-container, as M3 does when
// the content under it is scrolled. Collapse, from 0 to 1, folds a
// medium or large bar toward the small bar's 64 dp as the content
// scrolls: the big title fades out, the top row's title in, and the
// bar takes surface-container. AppBarScroll sets both from a scroll.
type TopAppBar struct {
	Kind     AppBarKind
	Title    string
	Leading  ui.Node
	Actions  []ui.Node
	Scrolled bool
	Collapse float32
}

// NewElement implements ui.Node.
func (TopAppBar) NewElement() ui.Element { return newComposite() }

func (b TopAppBar) build(_ *ui.Ctx, t *theme.Theme) ui.Node {
	c := &t.Colors
	fold := min(max(b.Collapse, 0), 1)
	if b.Kind != MediumAppBar && b.Kind != LargeAppBar {
		fold = 0
	}
	bg := theme.LerpColor(c.Surface, c.SurfaceContainer, fold)
	if b.Scrolled {
		bg = c.SurfaceContainer
	}
	var lead ui.Node = ui.Box{Width: 4}
	if b.Leading != nil {
		lead = ui.Provide(iconColor(c.OnSurface), b.Leading) // M3: the navigation icon is on-surface
	}
	acts := ui.Row(b.Actions...)
	acts.Cross = ui.CrossCenter
	top := func(middle ui.Node) ui.Node {
		r := ui.Row(lead, ui.Expanded(middle), acts)
		r.Cross, r.Gap = ui.CrossCenter, 4
		return ui.Box{Width: ui.Inf, Height: 64, Padding: ui.Symmetric(4, 0), Align: ui.CenterStart, Child: r}
	}
	title := func(style TypeStyle, align text.Align) ui.Node {
		return ui.Describe(ui.Semantics{Role: ui.RoleHeading},
			Text{Text: b.Title, Style: style, Color: c.OnSurface, MaxLines: 1, Align: align})
	}
	// faded shows a title at alpha a, for screen readers only when it
	// shows.
	faded := func(style TypeStyle, a float32) ui.Node {
		n := Text{Text: b.Title, Style: style, Color: c.OnSurface.WithAlpha(a), MaxLines: 1}
		if a < 0.5 {
			return ui.Describe(ui.Semantics{Hidden: true}, n)
		}
		return ui.Describe(ui.Semantics{Role: ui.RoleHeading}, n)
	}
	var body ui.Node
	switch b.Kind {
	case SmallAppBar:
		body = top(ui.Pad(ui.Insets{Left: 4}, title(TitleLarge, text.Start)))
	case CenterAppBar:
		// The title is centered in the bar, not between the buttons.
		body = ui.Stack{Align: ui.Center, Children: []ui.Node{top(ui.Box{}),
			ui.Box{Width: ui.Inf, Height: 64, Padding: ui.Symmetric(64, 0), Align: ui.Center, Child: title(TitleLarge, text.Center)}}}
	case MediumAppBar, LargeAppBar:
		style, h, bottom := HeadlineSmall, float32(112), float32(24)
		if b.Kind == LargeAppBar {
			style, h, bottom = HeadlineMedium, 152, 28
		}
		// Folding: the big title fades out over the first half, the top
		// row's over the second; the bar's height follows the fold.
		small := ui.Pad(ui.Insets{Left: 4}, faded(TitleLarge, max(fold*2-1, 0)))
		col := ui.Column(top(small), ui.Expanded(ui.Box{Width: ui.Inf, Padding: ui.Insets{Left: 16, Right: 16, Bottom: bottom},
			Align: ui.Align{X: 0, Y: 1}, Clip: true, Child: faded(style, max(1-fold*2, 0))}))
		col.Cross = ui.Stretch
		body = ui.Box{Height: h - (h-64)*fold, Clip: true, Child: col}
	}
	return group{sem: ui.Semantics{Role: ui.RoleGroup, Label: b.Title},
		child: ui.Box{Width: ui.Inf, Color: bg, Child: body}}
}

// AppBarScroll puts Bar over Content, which scrolls under it, and makes
// the bar react as M3 has it: a small or center bar takes
// surface-container once anything is scrolled under it; a medium or
// large one folds to 64 dp over the first part of the scroll (Collapse)
// and is tinted while folded. The bar's own Scrolled and Collapse are
// set from the scroll.
type AppBarScroll struct {
	Bar     TopAppBar
	Content ui.Node
}

// NewElement implements ui.Node.
func (AppBarScroll) NewElement() ui.Element { return &appBarScrollElem{} }

type appBarScrollElem struct {
	ui.PassThrough
	offset float32 // of the content, from the last scroll
}

func (e *appBarScrollElem) Update(cx *ui.Ctx, n ui.Node) {
	a := n.(AppBarScroll)
	bar := a.Bar
	switch bar.Kind {
	case MediumAppBar, LargeAppBar:
		full := float32(112)
		if bar.Kind == LargeAppBar {
			full = 152
		}
		bar.Collapse = min(e.offset/(full-64), 1)
	default:
		bar.Scrolled = e.offset > 0
	}
	col := ui.Column(bar, ui.Expanded(ui.Scroll{Child: a.Content, OnScroll: func(o float32) {
		if o != e.offset {
			e.offset = o
			cx.Rebuild()
		}
	}}))
	col.Cross = ui.Stretch
	cx.SetChildren(col)
}
