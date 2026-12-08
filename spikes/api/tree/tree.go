// Package tree is the headless widget tree shared by every API variant of
// spike 1.6. All variants build the same nodes, so one scenario can drive all
// of them and compare the results as text.
package tree

import (
	"fmt"
	"strings"
)

// Node is one widget. Only the fields its Kind needs are set.
type Node struct {
	Kind  string // column, row, fragment, text, textfield, button, checkbox, switch, slider, segmented
	Style string // button: filled, text, icon
	Key   any    // identity for reconciliation of lists

	Label, Text, Value, Error string
	Num, Min, Max             float64
	On, Disabled              bool
	Options                   []string
	Selected                  int

	OnClick, OnSubmit func()
	OnText            func(string)
	OnBool            func(bool)
	OnNum             func(float64)
	OnSelect          func(int)

	Children []*Node
}

// Host owns a mounted app: the current root and a way to apply pending updates.
type Host interface {
	Root() *Node
	Flush()
}

// Dump renders n as indented text. Fragments are transparent.
func Dump(n *Node) string {
	var b strings.Builder
	dump(&b, n, 0)
	return b.String()
}

func dump(b *strings.Builder, n *Node, depth int) {
	if n == nil {
		return
	}
	if n.Kind == "fragment" {
		for _, c := range n.Children {
			dump(b, c, depth)
		}
		return
	}
	b.WriteString(strings.Repeat("  ", depth))
	switch n.Kind {
	case "text":
		fmt.Fprintf(b, "text %q", n.Text)
	case "textfield":
		fmt.Fprintf(b, "textfield %q value=%q", n.Label, n.Value)
		if n.Error != "" {
			fmt.Fprintf(b, " error=%q", n.Error)
		}
	case "button":
		fmt.Fprintf(b, "%s-button %q", n.Style, n.Label)
	case "checkbox", "switch":
		state := "off"
		if n.On {
			state = "on"
		}
		fmt.Fprintf(b, "%s %q %s", n.Kind, n.Label, state)
	case "slider":
		fmt.Fprintf(b, "slider %q %g [%g..%g]", n.Label, n.Num, n.Min, n.Max)
	case "segmented":
		fmt.Fprintf(b, "segmented %q", n.Label)
		for i, o := range n.Options {
			if i == n.Selected {
				fmt.Fprintf(b, " [%s]", o)
			} else {
				fmt.Fprintf(b, " %s", o)
			}
		}
	default:
		b.WriteString(n.Kind)
	}
	if n.Disabled {
		b.WriteString(" disabled")
	}
	b.WriteByte('\n')
	for _, c := range n.Children {
		dump(b, c, depth+1)
	}
}

// Find returns the first node with the given label, depth first.
func Find(n *Node, label string) *Node {
	if n == nil {
		return nil
	}
	if n.Label == label && n.Kind != "fragment" {
		return n
	}
	for _, c := range n.Children {
		if f := Find(c, label); f != nil {
			return f
		}
	}
	return nil
}

// Driver plays user input against a Host, the way a test or a window would.
// After every action it calls Host.Flush, like the event loop does.
type Driver struct {
	Host Host
	Fail func(format string, args ...any)
}

func (d *Driver) find(label string) *Node {
	n := Find(d.Host.Root(), label)
	switch {
	case n == nil:
		d.Fail("no node %q in\n%s", label, Dump(d.Host.Root()))
	case n.Disabled:
		d.Fail("node %q is disabled", label)
	default:
		return n
	}
	return nil
}

func (d *Driver) do(label string, ok func(*Node) bool, act func(*Node)) {
	n := d.find(label)
	if n == nil {
		return
	}
	if !ok(n) {
		d.Fail("node %q (%s) does not support this action", label, n.Kind)
		return
	}
	act(n)
	d.Host.Flush()
}

// Click presses a button.
func (d *Driver) Click(label string) {
	d.do(label, func(n *Node) bool { return n.OnClick != nil }, func(n *Node) { n.OnClick() })
}

// Type replaces the text of a field.
func (d *Driver) Type(label, text string) {
	d.do(label, func(n *Node) bool { return n.OnText != nil }, func(n *Node) { n.OnText(text) })
}

// Submit presses Enter in a field.
func (d *Driver) Submit(label string) {
	d.do(label, func(n *Node) bool { return n.OnSubmit != nil }, func(n *Node) { n.OnSubmit() })
}

// Toggle flips a checkbox or switch.
func (d *Driver) Toggle(label string) {
	d.do(label, func(n *Node) bool { return n.OnBool != nil }, func(n *Node) { n.OnBool(!n.On) })
}

// Slide moves a slider.
func (d *Driver) Slide(label string, v float64) {
	d.do(label, func(n *Node) bool { return n.OnNum != nil }, func(n *Node) { n.OnNum(v) })
}

// Select picks an option of a segmented button by its text.
func (d *Driver) Select(label, option string) {
	d.do(label, func(n *Node) bool { return n.OnSelect != nil }, func(n *Node) {
		for i, o := range n.Options {
			if o == option {
				n.OnSelect(i)
				return
			}
		}
		d.Fail("segmented %q has no option %q", label, option)
	})
}
