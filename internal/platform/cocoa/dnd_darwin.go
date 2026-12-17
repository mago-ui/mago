package cocoa

import (
	"errors"
	"slices"

	"github.com/ebitengine/purego/objc"

	"github.com/mago-ui/mago/internal/platform"
)

// Pasteboard types (UTIs).
const (
	typeFileURL = "public.file-url"
	typeString  = "public.utf8-plain-text"
	typePNG     = "public.png"
	typeTIFF    = "public.tiff"
)

var _ platform.Dragger = (*Window)(nil)

// dragTypes returns the MIME types of the data on a pasteboard.
func dragTypes(pb objc.ID) []string {
	var types []string
	each(pb.Send(sel("types")), func(t objc.ID) {
		switch goString(t) {
		case typeFileURL:
			if !slices.Contains(types, platform.MimeURIList) {
				types = append(types, platform.MimeURIList)
			}
		case typeString:
			if !slices.Contains(types, platform.MimeText) {
				types = append(types, platform.MimeText, "text/plain")
			}
		}
	})
	return types
}

// dragOver reports data dragged over the view and answers with the
// operation the application accepted last: the answer to this event
// comes later.
func (w *Window) dragOver(info objc.ID, kind platform.DragKind) uint {
	allowed := objc.Send[uint](info, sel("draggingSourceOperationMask"))
	x, y := w.fromWindow(objc.Send[CGPoint](info, sel("draggingLocation")))
	w.mu.Lock()
	if kind == platform.DragEnter {
		w.dropAccept = platform.DropNone // a new drag: no answer yet
	}
	accept := w.dropAccept
	w.mu.Unlock()
	e := platform.DragEvent{Window: w, Kind: kind, X: x, Y: y}
	if kind != platform.DragLeave {
		e.Types = dragTypes(info.Send(sel("draggingPasteboard")))
		e.Actions = dropActions(allowed)
	}
	w.d.q.Push(e)
	return dragOp(accept, allowed)
}

// drop reads the dropped data at once, as the pasteboard may change
// after, and reports the drop; ReadDrop gives the data.
func (w *Window) drop(info objc.ID) bool {
	pb := info.Send(sel("draggingPasteboard"))
	allowed := objc.Send[uint](info, sel("draggingSourceOperationMask"))
	x, y := w.fromWindow(objc.Send[CGPoint](info, sel("draggingLocation")))
	data := map[string][]byte{}
	opts := class("NSDictionary").Send(sel("dictionaryWithObject:forKey:"),
		class("NSNumber").Send(sel("numberWithBool:"), true), nsString("NSPasteboardURLReadingFileURLsOnlyKey"))
	var paths []string
	if urls := pb.Send(sel("readObjectsForClasses:options:"), nsArray(class("NSURL")), opts); urls != 0 {
		each(urls, func(u objc.ID) {
			if p := goString(u.Send(sel("path"))); p != "" {
				paths = append(paths, p)
			}
		})
	}
	if len(paths) > 0 {
		data[platform.MimeURIList] = platform.URIList(paths)
	}
	if s := pb.Send(sel("stringForType:"), nsString(typeString)); s != 0 {
		text := []byte(goString(s))
		data[platform.MimeText], data["text/plain"] = text, text
	}
	types := make([]string, 0, len(data))
	for _, m := range []string{platform.MimeURIList, platform.MimeText, "text/plain"} {
		if _, ok := data[m]; ok {
			types = append(types, m)
		}
	}
	w.mu.Lock()
	accept := w.dropAccept
	if dragOp(accept, allowed) != dragOpNone {
		w.dropData = data
	}
	w.mu.Unlock()
	if dragOp(accept, allowed) == dragOpNone {
		w.d.q.Push(platform.DragEvent{Window: w, Kind: platform.DragLeave, X: x, Y: y})
		return false
	}
	w.d.q.Push(platform.DragEvent{Window: w, Kind: platform.DragDrop, X: x, Y: y, Types: types, Actions: dropActions(allowed)})
	return true
}

// AcceptDrop implements platform.Dragger.
func (w *Window) AcceptDrop(a platform.DropAction) {
	w.mu.Lock()
	w.dropAccept = a
	w.mu.Unlock()
}

// ReadDrop implements platform.Dragger.
func (w *Window) ReadDrop(mime string) ([]byte, error) {
	w.mu.Lock()
	defer w.mu.Unlock()
	b, ok := w.dropData[mime]
	if !ok {
		return nil, platform.ErrNoData
	}
	return b, nil
}

// FinishDrop implements platform.Dragger.
func (w *Window) FinishDrop() {
	w.mu.Lock()
	w.dropData = nil
	w.mu.Unlock()
}

// StartDrag implements platform.Dragger: files go out as file URLs, else
// the text as a string. The drag starts from the last press of the left
// button, if it is still down.
func (w *Window) StartDrag(data map[string][]byte, actions platform.DropAction) error {
	_, paths := platform.URIPaths(data[platform.MimeURIList])
	text, hasText := data[platform.MimeText]
	if !hasText {
		text, hasText = data["text/plain"]
	}
	if len(paths) == 0 && !hasText {
		return errors.New("cocoa: no data to drag in a type macOS takes")
	}
	if !w.d.post(func() { w.dragOut(paths, string(text), actions) }) {
		return errNotRunning
	}
	return nil
}

// dragOut starts the drag session. Main thread.
func (w *Window) dragOut(paths []string, text string, actions platform.DropAction) {
	held := objc.Send[uint](class("NSEvent"), sel("pressedMouseButtons"))&1 != 0
	if w.view == 0 || w.lastDown == 0 || !held {
		w.d.q.Push(platform.DragEndEvent{Window: w})
		return
	}
	at := objc.Send[CGPoint](w.view, sel("convertPoint:fromView:"), objc.Send[CGPoint](w.lastDown, sel("locationInWindow")), objc.ID(0))
	ws := class("NSWorkspace").Send(sel("sharedWorkspace"))
	var items []objc.ID
	add := func(writer, icon objc.ID) {
		it := class("NSDraggingItem").Send(sel("alloc")).Send(sel("initWithPasteboardWriter:"), writer)
		n := float64(len(items)) * 8 // a small fan of icons
		it.Send(sel("setDraggingFrame:contents:"), CGRect{Origin: CGPoint{at.X - 16 + n, at.Y - 16 - n}, Size: CGSize{32, 32}}, icon)
		items = append(items, it)
	}
	for _, p := range paths {
		s := nsString(p)
		add(class("NSURL").Send(sel("fileURLWithPath:"), s), ws.Send(sel("iconForFile:"), s))
	}
	if len(paths) == 0 {
		add(nsString(text), ws.Send(sel("iconForFileType:"), nsString("public.plain-text")))
	}
	w.dragActions = actions
	w.view.Send(sel("beginDraggingSessionWithItems:event:source:"), nsArray(items...), w.lastDown, w.view)
	for _, it := range items {
		release(it)
	}
}

// dragEnded reports the end of a drag out. Main thread.
func (w *Window) dragEnded(op uint) {
	w.d.q.Push(platform.DragEndEvent{Window: w, Action: dropAction(op)})
	w.syncButtons() // the session took the release
}
