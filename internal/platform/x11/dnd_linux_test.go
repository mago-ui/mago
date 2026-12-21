package x11

import (
	"image"
	"slices"
	"testing"
	"time"

	"github.com/mago-ui/mago/internal/platform"
)

// TestDragAndDrop drags files and text from a window of one connection
// into a window of another through the X server: XdndEnter, positions
// answered by XdndStatus with the target application's answer, the drop,
// the data through the XdndSelection, XdndFinished, and DragEndEvent with
// the action at the source. The drag goes to the target window by id:
// finding the window under the pointer needs windows on screen.
func TestDragAndDrop(t *testing.T) {
	if !Available() {
		t.Skip("no X server")
	}
	src, dst := New(), New()
	ready, done := make(chan *Window, 1), make(chan struct{})
	go func() {
		_ = dst.Run(func() {
			pw, err := dst.NewWindow(platform.Options{Title: "mago dnd target", Size: image.Pt(200, 100)})
			if err != nil {
				t.Error(err)
				close(ready)
				return
			}
			ready <- pw.(*Window)
			<-done
			pw.Close()
		})
	}()
	target := <-ready
	if target == nil {
		return
	}
	paths := []string{"/tmp/один файл.txt", "/tmp/b"}
	err := src.Run(func() {
		defer close(done)
		pw, err := src.NewWindow(platform.Options{Title: "mago dnd source", Size: image.Pt(200, 100)})
		if err != nil {
			t.Error(err)
			return
		}
		w := pw.(*Window)
		defer w.Close()
		data := map[string][]byte{platform.MimeURIList: platform.URIList(paths), platform.MimeText: []byte("текст")}
		_ = src.call(func() {
			w.buttons = platform.ButtonLeft
			src.beginDrag(w, data, platform.DropCopy|platform.DropMove)
			src.out.rx, src.out.ry = 10, 10
			src.dragTo(target.id, xdndVersion)
		})
		enter, ok := next[platform.DragEvent](dst, 5*time.Second, func(e platform.DragEvent) bool { return e.Kind == platform.DragEnter })
		if !ok {
			t.Error("no DragEnter at the target")
			return
		}
		if !slices.Contains(enter.Types, platform.MimeURIList) || !slices.Contains(enter.Types, platform.MimeText) || enter.Actions != platform.DropCopy {
			t.Errorf("enter %+v", enter)
		}
		// The target accepts; the next position carries the answer.
		target.AcceptDrop(platform.DropCopy)
		var accepted bool
		for start := time.Now(); !accepted && time.Since(start) < 5*time.Second; time.Sleep(20 * time.Millisecond) {
			_ = src.call(func() {
				accepted = src.out.accepted
				if !accepted {
					src.dragTo(target.id, xdndVersion)
				}
			})
		}
		if !accepted {
			t.Error("the source never saw the target accept")
			return
		}
		_ = src.call(src.dragRelease)
		drop, ok := next[platform.DragEvent](dst, 5*time.Second, func(e platform.DragEvent) bool { return e.Kind == platform.DragDrop })
		if !ok {
			t.Error("no drop")
			return
		}
		list, err := target.ReadDrop(platform.MimeURIList)
		_, got := platform.URIPaths(list)
		text, _ := target.ReadDrop(platform.MimeText)
		if err != nil || !slices.Equal(got, paths) || string(text) != "текст" {
			t.Errorf("drop %+v: paths %q (%v), text %q", drop, got, err, text)
		}
		target.FinishDrop()
		end, ok := next[platform.DragEndEvent](src, 5*time.Second, nil)
		if !ok || end.Action != platform.DropCopy {
			t.Errorf("drag end %+v (%v)", end, ok)
		}

		// A target that takes nothing: the release leaves it, and the
		// drag ends with no action.
		_ = src.call(func() {
			w.buttons = platform.ButtonLeft
			src.beginDrag(w, map[string][]byte{platform.MimeText: []byte("нет")}, platform.DropCopy)
			src.dragTo(target.id, xdndVersion)
		})
		if _, ok := next[platform.DragEvent](dst, 5*time.Second, func(e platform.DragEvent) bool { return e.Kind == platform.DragEnter }); !ok {
			t.Error("no second DragEnter")
			return
		}
		target.AcceptDrop(platform.DropNone)
		time.Sleep(100 * time.Millisecond) // the status of the first position
		_ = src.call(src.dragRelease)
		if _, ok := next[platform.DragEvent](dst, 5*time.Second, func(e platform.DragEvent) bool { return e.Kind == platform.DragLeave }); !ok {
			t.Error("no DragLeave at the target")
		}
		if end, ok := next[platform.DragEndEvent](src, 5*time.Second, nil); !ok || end.Action != platform.DropNone {
			t.Errorf("refused drag end %+v (%v)", end, ok)
		}
	})
	if err != nil {
		t.Fatal(err)
	}
}
