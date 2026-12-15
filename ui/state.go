package ui

import "sync"

// updates is the queue of Update calls, run on the UI goroutine.
var updates struct {
	mu      sync.Mutex
	fns     []func()
	pending bool
	frame   bool // a frame without a build (Redraw)
	wake    chan struct{}
}

func init() { updates.wake = make(chan struct{}, 1) }

// Update runs f on the UI goroutine before the next build, then rebuilds.
// It is safe to call from any goroutine: background work hands its results
// to the UI through it. f may be nil to only rebuild.
func Update(f func()) {
	updates.mu.Lock()
	if f != nil {
		updates.fns = append(updates.fns, f)
	}
	updates.pending = true
	updates.mu.Unlock()
	select {
	case updates.wake <- struct{}{}:
	default:
	}
}

// Redraw asks every window for a frame, laid out and painted but not
// built: for content that changes outside the tree of nodes, such as a
// Framebuffer a remote session draws into. It is safe to call from any
// goroutine.
func Redraw() {
	updates.mu.Lock()
	updates.frame = true
	updates.mu.Unlock()
	select {
	case updates.wake <- struct{}{}:
	default:
	}
}

// Updates delivers a value after Update or Redraw was called; the app's event loop
// waits on it to start a frame.
func Updates() <-chan struct{} { return updates.wake }

func pendingUpdates() bool {
	updates.mu.Lock()
	defer updates.mu.Unlock()
	return updates.pending || updates.frame
}

// runUpdates runs the queued functions and reports whether there were
// any calls.
func runUpdates() bool {
	updates.mu.Lock()
	fns, pending := updates.fns, updates.pending
	updates.fns, updates.pending, updates.frame = nil, false, false
	updates.mu.Unlock()
	for _, f := range fns {
		f()
	}
	return pending
}

// State is a value shared between goroutines or screens: reading it is
// safe anywhere, and setting it rebuilds the UI. Use it for data that
// changes outside input events (timers, progress, results of background
// work); state that only event handlers change is better kept in plain
// fields. The zero State holds the zero value.
type State[T any] struct {
	mu sync.Mutex
	v  T
}

// NewState returns a State holding v.
func NewState[T any](v T) *State[T] { return &State[T]{v: v} }

// Get returns the value.
func (s *State[T]) Get() T {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.v
}

// Set stores v and rebuilds the UI.
func (s *State[T]) Set(v T) {
	s.mu.Lock()
	s.v = v
	s.mu.Unlock()
	Update(nil)
}

// Change replaces the value with f of it atomically and rebuilds the UI.
func (s *State[T]) Change(f func(T) T) {
	s.mu.Lock()
	s.v = f(s.v)
	s.mu.Unlock()
	Update(nil)
}
