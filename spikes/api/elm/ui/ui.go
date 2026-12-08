// Package ui is variant C of spike 1.6: The Elm Architecture (as in
// bubbletea).
//
// The whole app state is one immutable-by-convention Model. Widgets do not
// take callbacks; they emit messages. Update(model, msg) returns the next
// model, and View(model) builds the tree from scratch. Child screens wrap
// their messages with Map.
package ui

import (
	"sync"

	"github.com/mago-ui/mago/spikes/api/tree"
)

// Node is a widget. A nil Node is skipped by containers.
type Node = *tree.Node

// Msg is any message a widget or a background task can send.
type Msg = any

// Program describes an app.
type Program[M any] struct {
	Model  M
	Update func(M, Msg) M
	View   func(M) Node
}

// dispatch is valid only while View runs; widgets capture it.
var dispatch func(Msg)

// Dispatcher returns the send function for widgets being built now.
func Dispatcher() func(Msg) {
	if dispatch == nil {
		panic("ui: widget built outside of View")
	}
	return dispatch
}

// Map builds a child view whose messages are wrapped by wrap before they
// reach the parent's Update.
func Map(wrap func(Msg) Msg, view func() Node) Node {
	prev := dispatch
	dispatch = func(m Msg) { prev(wrap(m)) }
	defer func() { dispatch = prev }()
	return view()
}

// Host runs a Program.
type Host[M any] struct {
	p     Program[M]
	tree  Node
	mu    sync.Mutex
	queue []Msg
}

// Run starts p.
func Run[M any](p Program[M]) *Host[M] {
	h := &Host[M]{p: p}
	h.render()
	return h
}

// Send queues a message. It is safe to call from any goroutine.
func (h *Host[M]) Send(m Msg) {
	h.mu.Lock()
	h.queue = append(h.queue, m)
	h.mu.Unlock()
}

// Root returns the current tree.
func (h *Host[M]) Root() *tree.Node { return h.tree }

// Model returns the current model.
func (h *Host[M]) Model() M { return h.p.Model }

// Flush applies queued messages and re-renders.
func (h *Host[M]) Flush() {
	for {
		h.mu.Lock()
		q := h.queue
		h.queue = nil
		h.mu.Unlock()
		if len(q) == 0 {
			break
		}
		for _, m := range q {
			h.p.Model = h.p.Update(h.p.Model, m)
		}
	}
	h.render()
}

func (h *Host[M]) render() {
	dispatch = h.Send
	defer func() { dispatch = nil }()
	h.tree = h.p.View(h.p.Model)
}

// If returns n when cond is true, else nil.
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
