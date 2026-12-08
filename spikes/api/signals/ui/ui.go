// Package ui is variant A of spike 1.6: fine-grained signals.
//
// A component function runs once. It creates signals and returns nodes whose
// dynamic parts are effects. Changing a signal re-runs only the effects that
// read it, so there is no tree diffing. Conditionals and lists need special
// nodes (If, For) because plain Go if/for would run only once.
package ui

import "github.com/mago-ui/mago/spikes/api/tree"

// Node is a widget.
type Node = *tree.Node

type source interface{ drop(*effect) }

type effect struct {
	fn      func()
	sources []source
	dead    bool
	queued  bool
}

// owner groups effects created by one component instance so they can be
// disposed together when the instance leaves the tree.
type owner struct {
	parent  *owner
	effects []*effect
	kids    []*owner
}

var (
	listener *effect
	current  = &owner{}
	depth    int
	queue    []*effect
	flushing bool
)

// Effect runs fn now and again whenever a signal it read changes.
func Effect(fn func()) {
	e := &effect{fn: fn}
	current.effects = append(current.effects, e)
	e.run()
}

func (e *effect) run() {
	if e.dead {
		return
	}
	e.untrack()
	prev := listener
	listener = e
	defer func() { listener = prev }()
	e.fn()
}

func (e *effect) untrack() {
	for _, s := range e.sources {
		s.drop(e)
	}
	e.sources = e.sources[:0]
}

func (o *owner) dispose() {
	for _, e := range o.effects {
		e.dead = true
		e.untrack()
	}
	for _, k := range o.kids {
		k.parent = nil
		k.dispose()
	}
	o.effects, o.kids = nil, nil
	if p := o.parent; p != nil {
		for i, k := range p.kids {
			if k == o {
				p.kids = append(p.kids[:i], p.kids[i+1:]...)
				break
			}
		}
	}
}

// scope runs f untracked under a new child owner of parent.
func scope(parent *owner, f func()) *owner {
	o := &owner{parent: parent}
	parent.kids = append(parent.kids, o)
	prevL, prevO := listener, current
	listener, current = nil, o
	defer func() { listener, current = prevL, prevO }()
	f()
	return o
}

// Batch defers effects until f returns. Event handlers run inside a batch.
func Batch(f func()) {
	depth++
	defer func() {
		depth--
		if depth == 0 {
			flush()
		}
	}()
	f()
}

func flush() {
	if flushing {
		return
	}
	flushing = true
	defer func() { flushing = false }()
	for len(queue) > 0 {
		e := queue[0]
		queue = queue[1:]
		e.queued = false
		e.run()
	}
}

// Signal is a reactive value.
type Signal[T any] struct {
	v    T
	subs map[*effect]struct{}
}

// State creates a signal.
func State[T any](v T) *Signal[T] { return &Signal[T]{v: v} }

// Get returns the value and subscribes the running effect.
func (s *Signal[T]) Get() T {
	if e := listener; e != nil {
		if s.subs == nil {
			s.subs = map[*effect]struct{}{}
		}
		if _, ok := s.subs[e]; !ok {
			s.subs[e] = struct{}{}
			e.sources = append(e.sources, s)
		}
	}
	return s.v
}

// Peek returns the value without subscribing.
func (s *Signal[T]) Peek() T { return s.v }

// Set stores v and re-runs subscribers.
func (s *Signal[T]) Set(v T) {
	s.v = v
	Batch(func() {
		for e := range s.subs {
			if !e.queued {
				e.queued = true
				queue = append(queue, e)
			}
		}
	})
}

// Update sets the value to f(old).
func (s *Signal[T]) Update(f func(T) T) { s.Set(f(s.v)) }

func (s *Signal[T]) drop(e *effect) { delete(s.subs, e) }

// Memo is a derived read-only signal.
type Memo[T any] struct{ s Signal[T] }

// Computed derives a value from other signals.
func Computed[T any](f func() T) *Memo[T] {
	m := &Memo[T]{}
	Effect(func() { m.s.Set(f()) })
	return m
}

// Get returns the value and subscribes the running effect.
func (m *Memo[T]) Get() T { return m.s.Get() }

// Getter is anything readable: *Signal, *Memo.
type Getter[T any] interface{ Get() T }

// Var is a two-way binding for input widgets.
type Var[T any] interface {
	Get() T
	Set(T)
}

type funcVar[T any] struct {
	get func() T
	set func(T)
}

func (v funcVar[T]) Get() T  { return v.get() }
func (v funcVar[T]) Set(x T) { v.set(x) }

// VarOf adapts a getter and a setter to a Var.
func VarOf[T any](get func() T, set func(T)) Var[T] { return funcVar[T]{get, set} }

// If shows then() while cond() is true.
func If(cond func() bool, then func() Node) Node {
	frag := &tree.Node{Kind: "fragment"}
	parent := current
	var child *owner
	shown, started := false, false
	Effect(func() {
		c := cond()
		if started && c == shown {
			return
		}
		started, shown = true, c
		if child != nil {
			child.dispose()
			child = nil
		}
		frag.Children = nil
		if c {
			child = scope(parent, func() { frag.Children = []*tree.Node{then()} })
		}
	})
	return frag
}

// For renders one row per item. A row is created once per key and recreated
// only when its item changes.
func For[T comparable, K comparable](items Getter[[]T], key func(T) K, row func(T) Node) Node {
	frag := &tree.Node{Kind: "fragment"}
	parent := current
	type entry struct {
		item T
		node Node
		own  *owner
	}
	cache := map[K]*entry{}
	Effect(func() {
		list := items.Get()
		next := make(map[K]*entry, len(list))
		kids := make([]*tree.Node, 0, len(list))
		for _, it := range list {
			k := key(it)
			e, ok := cache[k]
			if ok && e.item != it {
				e.own.dispose()
				ok = false
			}
			if !ok {
				e = &entry{item: it}
				e.own = scope(parent, func() { e.node = row(it) })
				e.node.Key = k
			}
			delete(cache, k)
			next[k] = e
			kids = append(kids, e.node)
		}
		for _, e := range cache {
			e.own.dispose()
		}
		cache = next
		frag.Children = kids
	})
	return frag
}

type host struct{ root Node }

func (h *host) Root() *tree.Node { return h.root }
func (h *host) Flush()           { flush() }

// Mount runs the root component once.
func Mount(build func() Node) tree.Host {
	h := &host{}
	scope(current, func() { h.root = build() })
	return h
}
