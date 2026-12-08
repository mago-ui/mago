// Package m3 is a minimal widget set for variant A (signals). Static props are
// plain values; dynamic ones are funcs or signals, bound through effects.
package m3

import (
	"github.com/mago-ui/mago/spikes/api/signals/ui"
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

// Column stacks children vertically.
func Column(kids ...ui.Node) ui.Node { return &tree.Node{Kind: "column", Children: kids} }

// Row places children horizontally.
func Row(kids ...ui.Node) ui.Node { return &tree.Node{Kind: "row", Children: kids} }

// Text shows a fixed string.
func Text(s string) ui.Node { return &tree.Node{Kind: "text", Text: s} }

// TextFn shows a string that follows signals read by f.
func TextFn(f func() string) ui.Node {
	n := &tree.Node{Kind: "text"}
	ui.Effect(func() { n.Text = f() })
	return n
}

// TextField edits a string signal.
func TextField(label string, v ui.Var[string], opts ...Opt) ui.Node {
	n := &tree.Node{Kind: "textfield", Label: label}
	ui.Effect(func() { n.Value = v.Get() })
	n.OnText = func(s string) { ui.Batch(func() { v.Set(s) }) }
	return apply(n, opts)
}

// OnSubmit runs f on Enter.
func OnSubmit(f func()) Opt {
	return func(n *tree.Node) { n.OnSubmit = func() { ui.Batch(f) } }
}

// ErrorFn shows a validation message under a field.
func ErrorFn(f func() string) Opt {
	return func(n *tree.Node) { ui.Effect(func() { n.Error = f() }) }
}

// DisabledFn disables a widget while f returns true.
func DisabledFn(f func() bool) Opt {
	return func(n *tree.Node) { ui.Effect(func() { n.Disabled = f() }) }
}

func button(style, label string, onClick func(), opts []Opt) ui.Node {
	n := &tree.Node{Kind: "button", Style: style, Label: label}
	n.OnClick = func() { ui.Batch(onClick) }
	return apply(n, opts)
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

func toggle(kind, label string, v ui.Var[bool]) ui.Node {
	n := &tree.Node{Kind: kind, Label: label}
	ui.Effect(func() { n.On = v.Get() })
	n.OnBool = func(b bool) { ui.Batch(func() { v.Set(b) }) }
	return n
}

// Checkbox edits a bool.
func Checkbox(label string, v ui.Var[bool]) ui.Node { return toggle("checkbox", label, v) }

// Switch edits a bool.
func Switch(label string, v ui.Var[bool]) ui.Node { return toggle("switch", label, v) }

// Slider edits a number in [lo, hi].
func Slider(label string, v ui.Var[float64], lo, hi float64) ui.Node {
	n := &tree.Node{Kind: "slider", Label: label, Min: lo, Max: hi}
	ui.Effect(func() { n.Num = v.Get() })
	n.OnNum = func(x float64) { ui.Batch(func() { v.Set(x) }) }
	return n
}

// Option is one choice of a segmented button.
type Option[T comparable] struct {
	Value T
	Label string
}

// Segmented picks one of options.
func Segmented[T comparable](label string, v ui.Var[T], options []Option[T]) ui.Node {
	n := &tree.Node{Kind: "segmented", Label: label}
	for _, o := range options {
		n.Options = append(n.Options, o.Label)
	}
	ui.Effect(func() {
		cur := v.Get()
		n.Selected = -1
		for i, o := range options {
			if o.Value == cur {
				n.Selected = i
			}
		}
	})
	n.OnSelect = func(i int) { ui.Batch(func() { v.Set(options[i].Value) }) }
	return n
}

// Choice makes an Option.
func Choice[T comparable](v T, label string) Option[T] { return Option[T]{Value: v, Label: label} }
