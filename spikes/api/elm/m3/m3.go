// Package m3 is a minimal widget set for variant C (Elm). Widgets take the
// current value and a message (or a func that makes one from the new value).
package m3

import (
	"slices"

	"github.com/mago-ui/mago/spikes/api/elm/ui"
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

// TextField shows value and sends onChange(new) on edit.
func TextField(label, value string, onChange func(string) ui.Msg, opts ...Opt) ui.Node {
	send := ui.Dispatcher()
	n := &tree.Node{Kind: "textfield", Label: label, Value: value}
	n.OnText = func(s string) { send(onChange(s)) }
	return apply(n, opts)
}

// OnSubmit sends msg on Enter.
func OnSubmit(msg ui.Msg) Opt {
	return func(n *tree.Node) {
		send := ui.Dispatcher()
		n.OnSubmit = func() { send(msg) }
	}
}

// Error shows a validation message under a field.
func Error(msg string) Opt { return func(n *tree.Node) { n.Error = msg } }

// Disabled disables a widget.
func Disabled(b bool) Opt { return func(n *tree.Node) { n.Disabled = b } }

func button(style, label string, msg ui.Msg, opts []Opt) ui.Node {
	send := ui.Dispatcher()
	n := &tree.Node{Kind: "button", Style: style, Label: label, OnClick: func() { send(msg) }}
	return apply(n, opts)
}

// FilledButton is the primary action.
func FilledButton(label string, msg ui.Msg, opts ...Opt) ui.Node {
	return button("filled", label, msg, opts)
}

// TextButton is a low-emphasis action.
func TextButton(label string, msg ui.Msg, opts ...Opt) ui.Node {
	return button("text", label, msg, opts)
}

// IconButton is an icon action; label is its accessible name.
func IconButton(label string, msg ui.Msg, opts ...Opt) ui.Node {
	return button("icon", label, msg, opts)
}

func toggle(kind, label string, on bool, onChange func(bool) ui.Msg) ui.Node {
	send := ui.Dispatcher()
	return &tree.Node{Kind: kind, Label: label, On: on, OnBool: func(b bool) { send(onChange(b)) }}
}

// Checkbox shows on and sends onChange(new).
func Checkbox(label string, on bool, onChange func(bool) ui.Msg) ui.Node {
	return toggle("checkbox", label, on, onChange)
}

// Switch shows on and sends onChange(new).
func Switch(label string, on bool, onChange func(bool) ui.Msg) ui.Node {
	return toggle("switch", label, on, onChange)
}

// Slider shows v in [lo, hi] and sends onChange(new).
func Slider(label string, v, lo, hi float64, onChange func(float64) ui.Msg) ui.Node {
	send := ui.Dispatcher()
	return &tree.Node{Kind: "slider", Label: label, Num: v, Min: lo, Max: hi,
		OnNum: func(x float64) { send(onChange(x)) }}
}

// Option is one choice of a segmented button.
type Option[T comparable] struct {
	Value T
	Label string
}

// Segmented shows v among options and sends onChange(new).
func Segmented[T comparable](label string, v T, options []Option[T], onChange func(T) ui.Msg) ui.Node {
	send := ui.Dispatcher()
	n := &tree.Node{Kind: "segmented", Label: label, Selected: -1}
	for i, o := range options {
		n.Options = append(n.Options, o.Label)
		if o.Value == v {
			n.Selected = i
		}
	}
	n.OnSelect = func(i int) { send(onChange(options[i].Value)) }
	return n
}

// Choice makes an Option.
func Choice[T comparable](v T, label string) Option[T] { return Option[T]{Value: v, Label: label} }
