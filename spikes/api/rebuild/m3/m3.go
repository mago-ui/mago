// Package m3 is a minimal widget set for variant B (rebuild). Inputs bind to
// state by pointer; everything else takes plain values.
package m3

import (
	"slices"

	"github.com/mago-ui/mago/spikes/api/rebuild/ui"
	"github.com/mago-ui/mago/spikes/api/tree"
)

// Opt customizes a widget.
type Opt func(*tree.Node)

func apply(n *tree.Node, opts []Opt) ui.Node {
	for _, o := range opts {
		o(n)
	}
	return n
}

func nonNil(kids []ui.Node) []ui.Node {
	return slices.DeleteFunc(kids, func(n ui.Node) bool { return n == nil })
}

// Column stacks children vertically. Nil children are skipped.
func Column(kids ...ui.Node) ui.Node { return &tree.Node{Kind: "column", Children: nonNil(kids)} }

// Row places children horizontally. Nil children are skipped.
func Row(kids ...ui.Node) ui.Node { return &tree.Node{Kind: "row", Children: nonNil(kids)} }

// Text shows a string.
func Text(s string) ui.Node { return &tree.Node{Kind: "text", Text: s} }

// TextField edits *v.
func TextField(label string, v *string, opts ...Opt) ui.Node {
	n := &tree.Node{Kind: "textfield", Label: label, Value: *v}
	n.OnText = func(s string) { *v = s }
	return apply(n, opts)
}

// OnSubmit runs f on Enter.
func OnSubmit(f func()) Opt { return func(n *tree.Node) { n.OnSubmit = f } }

// Error shows a validation message under a field.
func Error(msg string) Opt { return func(n *tree.Node) { n.Error = msg } }

// Disabled disables a widget.
func Disabled(b bool) Opt { return func(n *tree.Node) { n.Disabled = b } }

func button(style, label string, onClick func(), opts []Opt) ui.Node {
	return apply(&tree.Node{Kind: "button", Style: style, Label: label, OnClick: onClick}, opts)
}

// FilledButton is the primary action.
func FilledButton(label string, onClick func(), opts ...Opt) ui.Node {
	return button("filled", label, onClick, opts)
}

// TextButton is a low-emphasis action.
func TextButton(label string, onClick func(), opts ...Opt) ui.Node {
	return button("text", label, onClick, opts)
}

// IconButton is an icon action; label is its accessible name.
func IconButton(label string, onClick func(), opts ...Opt) ui.Node {
	return button("icon", label, onClick, opts)
}

func toggle(kind, label string, v *bool) ui.Node {
	return &tree.Node{Kind: kind, Label: label, On: *v, OnBool: func(b bool) { *v = b }}
}

// Checkbox edits *v.
func Checkbox(label string, v *bool) ui.Node { return toggle("checkbox", label, v) }

// Switch edits *v.
func Switch(label string, v *bool) ui.Node { return toggle("switch", label, v) }

// Slider edits *v in [lo, hi].
func Slider(label string, v *float64, lo, hi float64) ui.Node {
	return &tree.Node{Kind: "slider", Label: label, Num: *v, Min: lo, Max: hi, OnNum: func(x float64) { *v = x }}
}

// Option is one choice of a segmented button.
type Option[T comparable] struct {
	Value T
	Label string
}

// Segmented picks one of options into *v.
func Segmented[T comparable](label string, v *T, options []Option[T]) ui.Node {
	n := &tree.Node{Kind: "segmented", Label: label, Selected: -1}
	for i, o := range options {
		n.Options = append(n.Options, o.Label)
		if o.Value == *v {
			n.Selected = i
		}
	}
	n.OnSelect = func(i int) { *v = options[i].Value }
	return n
}

// Choice makes an Option.
func Choice[T comparable](v T, label string) Option[T] { return Option[T]{Value: v, Label: label} }
