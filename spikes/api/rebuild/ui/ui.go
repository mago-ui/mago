// Package ui is variant B of spike 1.6: plain Go state and rebuild.
//
// State is ordinary struct fields. Widgets bind to them by pointer. After
// every event handler the framework calls Build again and reconciles the new
// tree with the old one (this spike simply replaces it). Conditionals and
// lists are plain Go if/for. Updates from other goroutines go through
// Host.Update.
package ui

import (
	"sync"

	"github.com/mago-ui/mago/spikes/api/tree"
)

// Node is a widget. A nil Node is skipped by containers.
type Node = *tree.Node

// Component is anything that can build its subtree.
type Component interface{ Build() Node }

// Host runs a root component.
type Host struct {
	root    Component
	tree    Node
	mu      sync.Mutex
	pending []func()
}

// Mount builds the root component.
func Mount(c Component) *Host {
	h := &Host{root: c}
	h.tree = c.Build()
	return h
}

// Root returns the current tree.
func (h *Host) Root() *tree.Node { return h.tree }

// Update queues f to run on the UI goroutine before the next rebuild.
// It is safe to call from any goroutine.
func (h *Host) Update(f func()) {
	h.mu.Lock()
	h.pending = append(h.pending, f)
	h.mu.Unlock()
}

// Flush applies queued updates and rebuilds. The event loop calls it after
// every input event.
func (h *Host) Flush() {
	h.mu.Lock()
	p := h.pending
	h.pending = nil
	h.mu.Unlock()
	for _, f := range p {
		f()
	}
	h.tree = h.root.Build()
}

// If returns n when cond is true, else nil. n is built either way; use a
// plain if for expensive subtrees.
func If(cond bool, n Node) Node {
	if cond {
		return n
	}
	return nil
}

// Key gives n a stable identity among its siblings.
func Key(k any, n Node) Node {
	n.Key = k
	return n
}
