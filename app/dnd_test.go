package app

import (
	"path/filepath"
	"slices"
	"sync"
	"testing"
	"time"

	"github.com/mago-ui/mago/internal/platform"
	"github.com/mago-ui/mago/internal/platform/headless"
	"github.com/mago-ui/mago/ui"
)

// dragNode starts a drag when the pointer moves with the button held.
type dragNode struct {
	child  ui.Node
	onDrag func(*ui.Ctx)
}

func (dragNode) NewElement() ui.Element { return &dragElem{} }

type dragElem struct {
	ui.PassThrough
	n       dragNode
	started bool
}

func (e *dragElem) Update(cx *ui.Ctx, n ui.Node) {
	e.n = n.(dragNode)
	cx.SetChildren(e.n.child)
}

func (e *dragElem) Event(cx *ui.Ctx, ev ui.Event) bool {
	p, ok := ev.(ui.PointerEvent)
	if !ok {
		return false
	}
	switch p.Kind {
	case ui.PointerPress:
		e.started = false
		return true
	case ui.PointerMove:
		if p.Buttons != 0 && !e.started {
			e.started = true
			e.n.onDrag(cx)
		}
		return true
	}
	return false
}

// TestDragAndDrop plays other applications on the headless driver: a
// file manager drops files on the target, an editor's text is refused
// by a target that takes files only, and a drag out of the window
// offers files and reports what the drop did.
func TestDragAndDrop(t *testing.T) {
	d := headless.New(headless.Config{})
	var mu sync.Mutex
	var drops []ui.Drop
	var hovers []bool
	var ended []ui.DropAction
	var dragErr error
	root := rootFn(func() ui.Node {
		target := ui.DropTarget{
			Accept: func(o ui.DropOffer) ui.DropAction {
				if o.Files {
					return ui.DropCopy
				}
				return ui.DropNone
			},
			OnHover: func(over bool) { mu.Lock(); hovers = append(hovers, over); mu.Unlock() },
			OnDrop:  func(dr ui.Drop) { mu.Lock(); drops = append(drops, dr); mu.Unlock() },
			Child:   ui.Box{Width: 100, Height: 100}}
		source := dragNode{child: ui.Box{Width: 100, Height: 100}, onDrag: func(cx *ui.Ctx) {
			err := cx.StartDrag(ui.DragData{Paths: []string{"/home/u/отчёт 1.pdf"}}, func(a ui.DropAction) {
				mu.Lock()
				ended = append(ended, a)
				mu.Unlock()
			})
			mu.Lock()
			dragErr = err
			mu.Unlock()
		}}
		return ui.Row(target, source)
	})
	done := make(chan error, 1)
	go func() {
		done <- d.Run(func() {
			if err := run(d, Options{Title: "t"}, root); err != nil {
				t.Error(err)
			}
		})
	}()
	var w *headless.Window
	eventually(t, &mu, func() bool {
		if ws := d.Windows(); len(ws) > 0 {
			w = ws[0]
		}
		return w != nil
	}, "the window")
	w.Resize(200, 100, 1)
	tick := func() bool { d.Tick(); return true }
	eventually(t, &mu, func() bool { tick(); return w.Presents() > 0 }, "a frame")

	files := map[string][]byte{platform.MimeURIList: []byte("# a comment\r\nfile:///home/u/a%20b.txt\r\nfile:///tmp/c\r\nhttps://example.org/\r\n")}
	w.DragOver(files, platform.DropCopy|platform.DropMove, 150, 50) // over the source: no target
	eventually(t, &mu, func() bool { tick(); return true }, "")
	w.DragOver(files, 0, 50, 50)
	eventually(t, &mu, func() bool { tick(); return len(hovers) == 1 && hovers[0] }, "the hover")
	if a := w.Drop(50, 50); a != platform.DropCopy {
		t.Fatalf("drop did %v", a)
	}
	eventually(t, &mu, func() bool { tick(); return len(drops) == 1 }, "the drop")
	mu.Lock()
	got := drops[0]
	mu.Unlock()
	if !slices.Equal(got.Paths, []string{filepath.FromSlash("/home/u/a b.txt"), filepath.FromSlash("/tmp/c")}) || len(got.URIs) != 3 || got.Action != ui.DropCopy {
		t.Errorf("drop %+v", got)
	}
	if !w.DropFinished() {
		t.Error("the drop was not finished")
	}
	mu.Lock()
	if len(hovers) != 2 || hovers[1] {
		t.Errorf("hovers %v", hovers)
	}
	mu.Unlock()

	// Text only: the target refuses, the system does not drop.
	w.DragOver(map[string][]byte{platform.MimeText: []byte("текст")}, platform.DropCopy, 50, 50)
	eventually(t, &mu, func() bool { tick(); return true }, "")
	if a := w.Drop(50, 50); a != platform.DropNone {
		t.Errorf("text dropped with %v", a)
	}

	// A drag out of the window.
	w.MoveTo(150, 50)
	w.ButtonDown(platform.ButtonLeft)
	w.MoveTo(160, 55)
	var out map[string][]byte
	eventually(t, &mu, func() bool { tick(); out, _ = w.Dragged(); return out != nil }, "the drag out")
	if string(out[platform.MimeURIList]) != "file:///home/u/%D0%BE%D1%82%D1%87%D1%91%D1%82%201.pdf\r\n" ||
		string(out[platform.MimeText]) != "/home/u/отчёт 1.pdf" {
		t.Errorf("dragged %q", out)
	}
	w.EndDrag(platform.DropMove)
	eventually(t, &mu, func() bool { tick(); return len(ended) == 1 }, "the drag's end")
	mu.Lock()
	if ended[0] != ui.DropMove || dragErr != nil {
		t.Errorf("ended %v, err %v", ended, dragErr)
	}
	mu.Unlock()

	w.RequestClose()
	select {
	case err := <-done:
		if err != nil {
			t.Fatal(err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("the application did not end")
	}
}
