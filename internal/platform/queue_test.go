package platform

import (
	"sync"
	"testing"
)

func TestQueueOrder(t *testing.T) {
	q := NewQueue()
	defer q.Close()
	const n = 10000
	var wg sync.WaitGroup
	wg.Add(1)
	go func() { // a producer that never blocks, like an OS thread
		defer wg.Done()
		for i := range n {
			q.Push(FrameEvent{Window: nil, Time: 0})
			q.Push(SettingsEvent{Settings: Settings{FontSize: float32(i)}})
		}
	}()
	wg.Wait() // all pushed before anyone receives: the queue is unbounded
	if q.Len() != 2*n {
		t.Fatalf("len %d", q.Len())
	}
	for i := range n {
		if _, ok := (<-q.C()).(FrameEvent); !ok {
			t.Fatal("order")
		}
		if e := (<-q.C()).(SettingsEvent); e.Settings.FontSize != float32(i) {
			t.Fatalf("event %d: %v", i, e.Settings.FontSize)
		}
	}
	if got := q.Drain(); len(got) != 0 || q.Len() != 0 {
		t.Fatalf("drain of an empty queue: %d", len(got))
	}
	q.Push(QuitRequestEvent{})
	q.Push(QuitRequestEvent{})
	if got := q.Drain(); len(got) != 2 {
		t.Fatalf("drain got %d", len(got))
	}
	q.Push(QuitRequestEvent{})
	q.Close()
	q.Drain() // must not hang after Close
}
