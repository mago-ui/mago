package ui

import (
	"fmt"
	"strings"

	"github.com/mago-ui/mago/paint"
)

// Semantics describes a widget to assistive technology: screen readers,
// voice control, UI automation and tests. The window collects them into
// a tree of SemNodes (Window.Semantics), which tests use. The bridge to
// the system's accessibility API (UI Automation, NSAccessibility, AT-SPI),
// which screen readers need, is not there yet.
//
// Widgets give semantics in two ways: an Element implements Semanticer
// (Text, TextInput, Clickable and Scroll do), or a node is wrapped in
// Describe. Elements without semantics are transparent: their children
// show up under the nearest described parent.
type Semantics struct {
	Role Role
	// Label names the widget ("Save"). Buttons, checkboxes and other
	// controls with no label take the text inside them.
	Label string
	// Value is the current value as text: of a field, a slider.
	Value string
	// Description adds to the label: a hint, a validation error.
	Description string
	Checked     Toggle
	Range       Range
	Selected    bool
	Disabled    bool
	// Expanded is the state of a tree item or a section that opens.
	Expanded Expansion
	// Level is the depth of a tree item, from 1; 0 elsewhere.
	Level int
	// Index is the position of a row from 1, and Count how many rows a
	// table has: a virtual table builds only the rows in view, so these
	// tell where a row is and how many there are.
	Index, Count int
	// Password hides the value; Multiline marks a text area.
	Password, Multiline bool
	// Merge shows the subtree as this one node: its labels are joined
	// into the label, its actions are lost. Controls merge by default.
	Merge bool
	// Hidden leaves the subtree out: decoration, text repeated elsewhere.
	Hidden bool
	// Actions that assistive technology can perform. After one runs the
	// window builds again, as after an input event.
	OnActivate, OnIncrement, OnDecrement func()
}

// Semanticer is an Element that describes itself.
type Semanticer interface {
	Semantics(cx *Ctx) Semantics
}

// Role is the kind of a widget for assistive technology.
type Role uint8

// Roles. RoleNone in Describe keeps the role of the widget described.
const (
	RoleNone Role = iota
	RoleGroup
	RoleWindow
	RoleText
	RoleHeading
	RoleImage
	RoleButton
	RoleLink
	RoleCheckBox
	RoleSwitch
	RoleRadioButton
	RoleRadioGroup
	RoleTab
	RoleTabList
	RoleSlider
	RoleProgressBar
	RoleTextField
	RoleList
	RoleListItem
	RoleScrollView
	RoleMenu
	RoleMenuItem
	RoleDialog
	RoleComboBox   // a button that opens a list to pick a value from
	RoleSpinButton // a number stepped with buttons or arrows
	RoleTree
	RoleTreeItem
	RoleToolbar // a row of the actions of a screen
	RoleTable
	RoleRow
	RoleCell
	RoleColumnHeader
)

var roleNames = [...]string{"none", "group", "window", "text", "heading", "image", "button", "link",
	"checkbox", "switch", "radio", "radiogroup", "tab", "tablist", "slider", "progressbar",
	"textfield", "list", "listitem", "scrollview", "menu", "menuitem", "dialog", "combobox", "spinbutton", "tree", "treeitem", "toolbar",
	"table", "row", "cell", "columnheader"}

func (r Role) String() string {
	if int(r) < len(roleNames) {
		return roleNames[r]
	}
	return fmt.Sprintf("role(%d)", r)
}

// merges reports whether a widget of the role shows its content as its
// label rather than as children.
func (r Role) merges() bool {
	switch r {
	case RoleButton, RoleLink, RoleCheckBox, RoleSwitch, RoleRadioButton, RoleTab, RoleMenuItem, RoleComboBox:
		return true
	}
	return false
}

// Toggle is the checked state of a checkbox, switch or radio button.
type Toggle uint8

// Toggle states.
const (
	NotCheckable Toggle = iota
	Unchecked
	Checked
	Mixed // a checkbox for a partly checked group
)

// Expansion is whether a tree item or section is open.
type Expansion uint8

// Expansion states.
const (
	ExpansionNone Expansion = iota
	ExpansionCollapsed
	ExpansionExpanded
)

// Range is the value of a slider or progress bar; it is set when Max >
// Min.
type Range struct{ Min, Max, Now float64 }

// Action is something assistive technology asks a widget to do.
type Action uint8

// Actions, as bits of SemNode.Actions.
const (
	ActionActivate Action = 1 << iota
	ActionIncrement
	ActionDecrement
	ActionFocus
)

// Describe gives child the semantics s. If child (or the only element
// under it) describes itself, s is laid over that: its non-zero fields
// win, so Describe(Semantics{Label: "Delete"}, button) renames a button
// and keeps its role and action.
func Describe(s Semantics, child Node) Node { return described{s, child} }

type described struct {
	s     Semantics
	child Node
}

func (described) NewElement() Element { return &describedElem{} }

type describedElem struct {
	passThrough
	s Semantics
}

func (d *describedElem) Update(cx *Ctx, n Node) {
	nd := n.(described)
	d.s = nd.s
	cx.SetChildren(nd.child)
}

// SemNode is a node of the semantics tree.
type SemNode struct {
	// ID is stable while the widget stays in the tree.
	ID          uint64
	Role        Role
	Label       string
	Value       string
	Description string
	Checked     Toggle
	Range       Range
	Selected    bool
	Disabled    bool
	Expanded    Expansion
	Level       int
	Index       int
	Count       int
	Password    bool
	Multiline   bool
	Focusable   bool
	Focused     bool
	// Offscreen is set when the widget was not painted in the last frame:
	// scrolled away or clipped. Its Bounds may be out of date.
	Offscreen bool
	Actions   Action
	// Bounds is the widget's box in window coordinates (logical pixels).
	Bounds   paint.Rect
	Children []*SemNode
}

// Semantics returns the semantics tree as of the last frame. Its root is
// the window.
func (w *Window) Semantics() *SemNode {
	w.semActs = map[uint64]semTarget{}
	root := &SemNode{Role: RoleWindow, Bounds: paint.XYWH(0, 0, w.size.W, w.size.H)}
	for _, k := range w.top.kids {
		w.collectSem(k, &root.Children)
	}
	return root
}

// semTarget is what Act needs of a node.
type semTarget struct {
	cx *Ctx
	s  Semantics
}

// semanticsOf returns the semantics an element gives itself.
func semanticsOf(c *Ctx) (Semantics, bool) {
	if d, ok := c.el.(*describedElem); ok {
		return d.s, true
	}
	if s, ok := c.el.(Semanticer); ok {
		return s.Semantics(c), true
	}
	return Semantics{}, false
}

func (w *Window) collectSem(c *Ctx, out *[]*SemNode) {
	s, ok := semanticsOf(c)
	if !ok {
		kids := c.kids
		if p, isPopup := c.el.(*popupElem); isPopup && p.closing && len(kids) > 1 {
			kids = kids[:1] // a closing popup's content is gone for screen readers
		}
		for _, k := range kids {
			w.collectSem(k, out)
		}
		return
	}
	if s.Hidden {
		return
	}
	// Describe lays its semantics over those of the element it wraps.
	content := c
	if _, ok := c.el.(*describedElem); ok {
		for d := c; len(d.kids) == 1; {
			d = d.kids[0]
			if base, ok := semanticsOf(d); ok {
				if base.Hidden {
					break
				}
				s = overlay(base, s)
				content = d
				break
			}
		}
	}
	n := &SemNode{ID: w.semID(c), Role: s.Role, Label: s.Label, Value: s.Value,
		Description: s.Description, Checked: s.Checked, Range: s.Range, Selected: s.Selected,
		Expanded: s.Expanded, Level: s.Level, Index: s.Index, Count: s.Count,
		Disabled: s.Disabled, Password: s.Password, Multiline: s.Multiline,
		Focusable: content.focusable, Focused: w.focus == content,
		Offscreen: c.painted != w.frame,
		Bounds:    paint.Scale(1/w.scale, 1/w.scale).Mul(c.xf).TransformRect(paint.XYWH(0, 0, c.size.W, c.size.H)),
	}
	if n.Role == RoleNone {
		n.Role = RoleGroup
	}
	if n.Password {
		n.Value = ""
	}
	if !s.Disabled {
		if s.OnActivate != nil {
			n.Actions |= ActionActivate
		}
		if s.OnIncrement != nil {
			n.Actions |= ActionIncrement
		}
		if s.OnDecrement != nil {
			n.Actions |= ActionDecrement
		}
		if n.Focusable {
			n.Actions |= ActionFocus
		}
	}
	w.semActs[n.ID] = semTarget{content, s}
	if s.Merge || n.Role.merges() {
		if n.Label == "" {
			var labels []string
			for _, k := range content.kids {
				semLabels(k, &labels)
			}
			n.Label = strings.Join(labels, " ")
		}
	} else {
		for _, k := range content.kids {
			w.collectSem(k, &n.Children)
		}
	}
	*out = append(*out, n)
}

// semLabels gathers the labels of a merged subtree.
func semLabels(c *Ctx, out *[]string) {
	if s, ok := semanticsOf(c); ok {
		if s.Hidden {
			return
		}
		if s.Label != "" {
			*out = append(*out, s.Label)
			return
		}
	}
	for _, k := range c.kids {
		semLabels(k, out)
	}
}

// overlay lays the non-zero fields of top over base.
func overlay(base, top Semantics) Semantics {
	if top.Role != RoleNone {
		base.Role = top.Role
	}
	for _, f := range []struct{ dst, src *string }{
		{&base.Label, &top.Label}, {&base.Value, &top.Value}, {&base.Description, &top.Description},
	} {
		if *f.src != "" {
			*f.dst = *f.src
		}
	}
	if top.Checked != NotCheckable {
		base.Checked = top.Checked
	}
	if top.Range.Max > top.Range.Min {
		base.Range = top.Range
	}
	if top.Expanded != ExpansionNone {
		base.Expanded = top.Expanded
	}
	if top.Level != 0 {
		base.Level = top.Level
	}
	if top.Index != 0 {
		base.Index = top.Index
	}
	if top.Count != 0 {
		base.Count = top.Count
	}
	base.Selected = base.Selected || top.Selected
	base.Disabled = base.Disabled || top.Disabled
	base.Password = base.Password || top.Password
	base.Multiline = base.Multiline || top.Multiline
	base.Merge = base.Merge || top.Merge
	for _, f := range []struct{ dst, src *func() }{
		{&base.OnActivate, &top.OnActivate}, {&base.OnIncrement, &top.OnIncrement}, {&base.OnDecrement, &top.OnDecrement},
	} {
		if *f.src != nil {
			*f.dst = *f.src
		}
	}
	return base
}

func (w *Window) semID(c *Ctx) uint64 {
	if c.semID == 0 {
		w.lastSemID++
		c.semID = w.lastSemID
	}
	return c.semID
}

// Act performs action a on the node with the given ID from the last
// Semantics call. It reports whether the node is still there and can do
// a.
func (w *Window) Act(id uint64, a Action) bool {
	t, ok := w.semActs[id]
	if !ok || !t.cx.mounted || t.s.Disabled {
		return false
	}
	var f func()
	switch a {
	case ActionActivate:
		f = t.s.OnActivate
	case ActionIncrement:
		f = t.s.OnIncrement
	case ActionDecrement:
		f = t.s.OnDecrement
	case ActionFocus:
		if !t.cx.focusable {
			return false
		}
		w.setFocus(t.cx)
		return true
	}
	if f == nil {
		return false
	}
	f()
	w.needBuild = true
	return true
}

// String prints the subtree one node a line, for tests and debugging:
//
//	button "Save" disabled
func (n *SemNode) String() string {
	var b strings.Builder
	n.dump(&b, 0)
	return b.String()
}

func (n *SemNode) dump(b *strings.Builder, depth int) {
	b.WriteString(strings.Repeat("  ", depth))
	b.WriteString(n.Role.String())
	if n.Label != "" {
		fmt.Fprintf(b, " %q", n.Label)
	}
	if n.Value != "" {
		fmt.Fprintf(b, " value=%q", n.Value)
	}
	if n.Description != "" {
		fmt.Fprintf(b, " (%s)", n.Description)
	}
	switch n.Checked {
	case Unchecked:
		b.WriteString(" unchecked")
	case Checked:
		b.WriteString(" checked")
	case Mixed:
		b.WriteString(" mixed")
	}
	if n.Range.Max > n.Range.Min {
		fmt.Fprintf(b, " %g/%g..%g", n.Range.Now, n.Range.Min, n.Range.Max)
	}
	if n.Level > 0 {
		fmt.Fprintf(b, " level=%d", n.Level)
	}
	switch {
	case n.Index > 0 && n.Count > 0:
		fmt.Fprintf(b, " %d/%d", n.Index, n.Count)
	case n.Index > 0:
		fmt.Fprintf(b, " #%d", n.Index)
	case n.Count > 0:
		fmt.Fprintf(b, " count=%d", n.Count)
	}
	switch n.Expanded {
	case ExpansionCollapsed:
		b.WriteString(" collapsed")
	case ExpansionExpanded:
		b.WriteString(" expanded")
	}
	for _, f := range []struct {
		on   bool
		name string
	}{{n.Selected, "selected"}, {n.Disabled, "disabled"}, {n.Password, "password"},
		{n.Multiline, "multiline"}, {n.Focused, "focused"}, {n.Offscreen, "offscreen"}} {
		if f.on {
			b.WriteString(" " + f.name)
		}
	}
	b.WriteByte('\n')
	for _, k := range n.Children {
		k.dump(b, depth+1)
	}
}

// Find returns the first node in the subtree, in tree order, with the
// role and label; RoleNone or an empty label match any.
func (n *SemNode) Find(r Role, label string) *SemNode {
	if (r == RoleNone || n.Role == r) && (label == "" || n.Label == label) {
		return n
	}
	for _, k := range n.Children {
		if f := k.Find(r, label); f != nil {
			return f
		}
	}
	return nil
}
