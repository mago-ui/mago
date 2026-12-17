package headless

import (
	"errors"
	"maps"
	"slices"

	"github.com/mago-ui/mago/internal/platform"
)

// Drag and drop: the test plays another application dragging data over
// the window (DragOver, Drop, DragLeave) or taking a drag the window
// started (Dragged, EndDrag).

type dragState struct {
	data     map[string][]byte // over the window, nil if nothing
	actions  platform.DropAction
	accepted platform.DropAction
	dropped  bool
	finished bool

	out        map[string][]byte // the window's own drag, nil if none
	outActions platform.DropAction
}

// AcceptDrop implements platform.Dragger.
func (w *Window) AcceptDrop(a platform.DropAction) {
	defer w.lock()()
	if w.drag.data != nil && !w.drag.dropped {
		w.drag.accepted = a
	}
}

// ReadDrop implements platform.Dragger.
func (w *Window) ReadDrop(mime string) ([]byte, error) {
	defer w.lock()()
	if !w.drag.dropped || w.drag.finished {
		return nil, platform.ErrNoData
	}
	b, ok := w.drag.data[mime]
	if !ok {
		return nil, platform.ErrNoData
	}
	return slices.Clone(b), nil
}

// FinishDrop implements platform.Dragger.
func (w *Window) FinishDrop() {
	defer w.lock()()
	if w.drag.dropped {
		w.drag.finished = true
	}
}

// StartDrag implements platform.Dragger; it needs a button held.
func (w *Window) StartDrag(data map[string][]byte, actions platform.DropAction) error {
	defer w.lock()()
	if w.buttons == 0 {
		return errors.New("headless: StartDrag without a button held")
	}
	w.drag.out, w.drag.outActions = maps.Clone(data), actions
	w.buttons = 0 // the system takes the pointer
	return nil
}

func (w *Window) dragEvent(kind platform.DragKind, x, y float32) {
	types := slices.Sorted(maps.Keys(w.drag.data))
	w.push(platform.DragEvent{Window: w, Kind: kind, X: x, Y: y, Types: types, Actions: w.drag.actions})
}

// DragOver drags data, by MIME type, over the window to x, y: it enters
// first if nothing was over it.
func (w *Window) DragOver(data map[string][]byte, actions platform.DropAction, x, y float32) {
	defer w.lock()()
	kind := platform.DragMove
	if w.drag.data == nil || w.drag.dropped {
		w.drag = dragState{data: data, actions: actions, out: w.drag.out, outActions: w.drag.outActions}
		kind = platform.DragEnter
	}
	w.dragEvent(kind, x, y)
}

// DragLeave takes the dragged data away.
func (w *Window) DragLeave() {
	defer w.lock()()
	if w.drag.data != nil && !w.drag.dropped {
		w.dragEvent(platform.DragLeave, 0, 0)
		w.drag.data = nil
	}
}

// Drop drops the dragged data at x, y. It reports what the window
// accepted last; the source only drops when that is not DropNone, as
// systems do, and otherwise the drag leaves.
func (w *Window) Drop(x, y float32) platform.DropAction {
	defer w.lock()()
	if w.drag.data == nil || w.drag.dropped {
		return platform.DropNone
	}
	if w.drag.accepted == platform.DropNone {
		w.dragEvent(platform.DragLeave, 0, 0)
		w.drag.data = nil
		return platform.DropNone
	}
	w.drag.dropped = true
	w.dragEvent(platform.DragDrop, x, y)
	return w.drag.accepted
}

// DropFinished reports whether the window finished the last drop.
func (w *Window) DropFinished() bool {
	defer w.lock()()
	return w.drag.finished
}

// Dragged returns the data of the drag the window started, nil if none.
func (w *Window) Dragged() (map[string][]byte, platform.DropAction) {
	defer w.lock()()
	return w.drag.out, w.drag.outActions
}

// EndDrag ends the window's drag with what the target did.
func (w *Window) EndDrag(a platform.DropAction) {
	defer w.lock()()
	if w.drag.out != nil {
		w.drag.out = nil
		w.push(platform.DragEndEvent{Window: w, Action: a})
	}
}
