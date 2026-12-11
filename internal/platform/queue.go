package platform

import (
	"runtime"
	"sync"
)

// Queue is an unbounded event queue: Push never blocks, so the OS thread
// never waits for the application. Events come out of C in push order.
type Queue struct {
	mu     sync.Mutex
	items  []Event
	queued int // pushed and not yet received
	wake   chan struct{}
	out    chan Event
	done   chan struct{}
	once   sync.Once
}

// NewQueue starts a queue; Close stops it.
func NewQueue() *Queue {
	q := &Queue{wake: make(chan struct{}, 1), out: make(chan Event), done: make(chan struct{})}
	go q.pump()
	return q
}

// Push adds an event.
func (q *Queue) Push(e Event) {
	q.mu.Lock()
	q.items = append(q.items, e)
	q.queued++
	q.mu.Unlock()
	select {
	case q.wake <- struct{}{}:
	default:
	}
}

// C delivers the events.
func (q *Queue) C() <-chan Event { return q.out }

// Len returns the number of events pushed and not yet received from C.
func (q *Queue) Len() int {
	q.mu.Lock()
	defer q.mu.Unlock()
	return q.queued
}

// Drain receives every event pushed so far without waiting for new ones.
func (q *Queue) Drain() []Event {
	var got []Event
	for {
		select {
		case e := <-q.out:
			got = append(got, e)
		case <-q.done:
			return got
		default:
			if q.Len() == 0 {
				return got
			}
			runtime.Gosched() // an event is on its way to out
		}
	}
}

// Close stops delivery. Events not yet received are dropped and C is never
// closed, so a receiver must stop on its own.
func (q *Queue) Close() { q.once.Do(func() { close(q.done) }) }

func (q *Queue) pump() {
	for {
		q.mu.Lock()
		if len(q.items) == 0 {
			q.mu.Unlock()
			select {
			case <-q.wake:
			case <-q.done:
				return
			}
			continue
		}
		e := q.items[0]
		q.items[0] = nil
		q.items = q.items[1:]
		q.mu.Unlock()
		select {
		case q.out <- e:
		case <-q.done:
			return
		}
		q.mu.Lock()
		q.queued-- // only now: Len stays above 0 while e is in flight
		q.mu.Unlock()
	}
}
