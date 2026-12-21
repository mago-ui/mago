// Package ui is the core of Mago: the tree of widgets, layout, painting and
// input routing (step 5 of docs/implementation-plan.md, ADR 0007).
//
// # Model
//
// An application is plain Go structs. A Component builds its part of the
// screen from its fields:
//
//	type Counter struct{ n int }
//
//	func (c *Counter) Build() ui.Node {
//		return ui.Column(
//			ui.Label(fmt.Sprintf("Clicked %d times", c.n)),
//			ui.Clickable{OnClick: func() { c.n++ }, Content: func(ui.Interaction) ui.Node {
//				return ui.Pad(ui.All(8), ui.Label("Click"))
//			}},
//		)
//	}
//
// (m3 adds styled buttons on top of Clickable.)
//
// After every input event that reaches a handler the window calls Build of
// the root component again and reconciles the new tree with the old one.
// Conditions and lists are plain if and for. State lives in the fields;
// inputs bind to it by pointer (TextInput.Value). Changes from other
// goroutines go through Update or a State, never by writing the fields
// directly.
//
// # Widgets and elements
//
// Build returns Nodes: short-lived descriptions, made anew every time. The
// window keeps an Element for each node while its type, key and place
// among its siblings stay the same, so elements hold what must survive a
// rebuild: a text editor, a scroll offset, hover state. Each element sits
// in a Ctx, its place in the tree, which gives access to children, layout,
// focus and the window.
//
// Widgets outside this package (m3, applications) implement Node and
// Element the same way the widgets here do.
//
// # Values passed down the tree
//
// Provide makes a value (a theme, a locale, a text style) visible to every
// widget under it, and Lookup finds the nearest one; Builder makes a node
// with access to its place in the tree, for widgets that read them:
//
//	ui.Provide(myTheme, content)
//
//	ui.Builder(func(cx *ui.Ctx) ui.Node {
//		th, _ := ui.Lookup[Theme](cx)
//		return ui.Box{Color: th.Surface, Child: child}
//	})
//
// The core reads two such values itself: Locale (the language, and the
// direction in which Flex rows and Align run) and DefaultText (the style
// and color of Text and TextInput). Both default to the window's Env.
//
// # Semantics
//
// Every widget can describe itself to assistive technology: a role, a
// label, a value, a state and the actions it supports (Semantics). Text,
// TextInput, Clickable and Scroll do it themselves; Describe adds or
// overrides semantics for any node:
//
//	ui.Describe(ui.Semantics{Role: ui.RoleCheckBox, Checked: ui.Checked}, row)
//
// Window.Semantics returns the tree as screen readers see it, and
// Window.Act performs an action on a node. Tests can drive an application
// through it by role and name instead of by coordinates.
//
// # Units and frames
//
// Sizes and positions are logical pixels with the origin at the top left.
// A frame builds (if needed), lays out and paints the whole tree into a
// paint.List; the window compares the list with the previous one and
// reports the device pixels that changed, so the renderer redraws only
// those.
package ui
