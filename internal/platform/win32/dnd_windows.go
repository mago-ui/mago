package win32

import (
	"errors"
	"slices"
	"unsafe"

	"golang.org/x/sys/windows"

	"github.com/mago-ui/mago/internal/platform"
)

// Files dropped from Explorer and other programs arrive as WM_DROPFILES
// (DragAcceptFiles): a drop with no drag over the window before it, and
// files only. Dragging text, and dragging out, take OLE drag and drop
// (IDropTarget, DoDragDrop), which is not done yet.

var (
	procDragAcceptFiles = shell32.NewProc("DragAcceptFiles")
	procDragQueryFileW  = shell32.NewProc("DragQueryFileW")
	procDragQueryPoint  = shell32.NewProc("DragQueryPoint")
	procDragFinish      = shell32.NewProc("DragFinish")
)

const wmDropFiles = 0x0233

// dropFiles reads a WM_DROPFILES message and reports a drop of its
// files as a URI list.
func (w *Window) dropFiles(hDrop uintptr) {
	defer procDragFinish.Call(hDrop)
	n, _, _ := procDragQueryFileW.Call(hDrop, 0xFFFFFFFF, 0, 0)
	var paths []string
	for i := range n {
		size, _, _ := procDragQueryFileW.Call(hDrop, i, 0, 0)
		buf := make([]uint16, size+1)
		procDragQueryFileW.Call(hDrop, i, uintptr(unsafe.Pointer(&buf[0])), size+1)
		paths = append(paths, windows.UTF16ToString(buf))
	}
	if len(paths) == 0 {
		return
	}
	var pt point
	procDragQueryPoint.Call(hDrop, uintptr(unsafe.Pointer(&pt)))
	w.mu.Lock()
	w.dropData = map[string][]byte{platform.MimeURIList: platform.URIList(paths)}
	w.mu.Unlock()
	w.d.q.Push(platform.DragEvent{Window: w, Kind: platform.DragDrop, X: float32(pt.x), Y: float32(pt.y),
		Types: []string{platform.MimeURIList}, Actions: platform.DropCopy})
}

// AcceptDrop implements platform.Dragger: WM_DROPFILES asks nothing
// before the drop.
func (w *Window) AcceptDrop(platform.DropAction) {}

// ReadDrop implements platform.Dragger.
func (w *Window) ReadDrop(mime string) ([]byte, error) {
	w.mu.Lock()
	defer w.mu.Unlock()
	b, ok := w.dropData[mime]
	if !ok {
		return nil, platform.ErrNoData
	}
	return slices.Clone(b), nil
}

// FinishDrop implements platform.Dragger.
func (w *Window) FinishDrop() {
	w.mu.Lock()
	w.dropData = nil
	w.mu.Unlock()
}

// StartDrag implements platform.Dragger: not on Windows yet.
func (w *Window) StartDrag(map[string][]byte, platform.DropAction) error {
	return errors.ErrUnsupported
}
