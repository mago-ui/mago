package win32

import (
	"errors"
	"slices"
	"strings"
	"unsafe"

	"golang.org/x/sys/windows"

	"github.com/mago-ui/mago/internal/platform"
)

// Drag and drop with other programs goes through OLE: every window is a
// drop target (IDropTarget) for files (CF_HDROP) and text
// (CF_UNICODETEXT), the system's drag image follows the pointer over it
// (IDropTargetHelper), and StartDrag drags files and text out with
// DoDragDrop. The calls of OLE are synchronous, the application's answer
// is not: a drag over the window gets the answer to the previous event,
// and a drop reads all of its data at once, before the application
// reads it with ReadDrop. Where OLE does not start, files dropped still
// come as WM_DROPFILES (DragAcceptFiles), with no drag before the drop.

var (
	procDragAcceptFiles       = shell32.NewProc("DragAcceptFiles")
	procDragQueryFileW        = shell32.NewProc("DragQueryFileW")
	procDragQueryPoint        = shell32.NewProc("DragQueryPoint")
	procDragFinish            = shell32.NewProc("DragFinish")
	procSHCreateStdEnumFmtEtc = shell32.NewProc("SHCreateStdEnumFmtEtc")
	procOleInitialize         = ole32.NewProc("OleInitialize")
	procOleUninitialize       = ole32.NewProc("OleUninitialize")
	procRegisterDragDrop      = ole32.NewProc("RegisterDragDrop")
	procRevokeDragDrop        = ole32.NewProc("RevokeDragDrop")
	procDoDragDrop            = ole32.NewProc("DoDragDrop")
	procReleaseStgMedium      = ole32.NewProc("ReleaseStgMedium")
	procCoCreateInstance      = ole32.NewProc("CoCreateInstance")
)

const (
	wmDropFiles = 0x0233

	dropEffectNone = 0
	dropEffectCopy = 1
	dropEffectMove = 2

	mkLButton = 0x01
	mkRButton = 0x02
	mkShift   = 0x04
	mkControl = 0x08
	mkMButton = 0x10

	dragdropSDrop              = 0x00040100
	dragdropSCancel            = 0x00040101
	dragdropSUseDefaultCursors = 0x00040102
	dvEFormatEtc               = 0x80040064
	oleEAdviseNotSupported     = 0x80040003

	cfHDrop            = 15
	tymedHGlobal       = 1
	dvaspectContent    = 1
	datadirGet         = 1
	clsctxInprocServer = 1
	ghnd               = 0x0042 // GMEM_MOVEABLE | GMEM_ZEROINIT
)

var (
	iidIDropTarget       = windows.GUID{Data1: 0x00000122, Data4: [8]byte{0xC0, 0, 0, 0, 0, 0, 0, 0x46}}
	iidIDropSource       = windows.GUID{Data1: 0x00000121, Data4: [8]byte{0xC0, 0, 0, 0, 0, 0, 0, 0x46}}
	iidIDataObject       = windows.GUID{Data1: 0x0000010E, Data4: [8]byte{0xC0, 0, 0, 0, 0, 0, 0, 0x46}}
	clsidDragDropHelper  = windows.GUID{Data1: 0x4657278A, Data2: 0x411B, Data3: 0x11D2, Data4: [8]byte{0x83, 0x9A, 0x00, 0xC0, 0x4F, 0xD9, 0x18, 0xD0}}
	iidIDropTargetHelper = windows.GUID{Data1: 0x4657278B, Data2: 0x411B, Data3: 0x11D2, Data4: [8]byte{0x83, 0x9A, 0x00, 0xC0, 0x4F, 0xD9, 0x18, 0xD0}}
)

type formatEtc struct {
	cf     uint16
	ptd    uintptr
	aspect uint32
	lindex int32
	tymed  uint32
}

type stgMedium struct {
	tymed  uint32
	handle uintptr
	unk    uintptr // pUnkForRelease
}

// dropFilesHeader is DROPFILES: the paths follow it.
type dropFilesHeader struct {
	files uint32 // offset of the paths
	pt    point
	nc    int32
	wide  int32
}

func formatOf(cf uint16) formatEtc {
	return formatEtc{cf: cf, aspect: dvaspectContent, lindex: -1, tymed: tymedHGlobal}
}

// startOLE readies the window thread for drag and drop; it reports
// whether OLE started.
func startOLE() bool {
	hr, _, _ := procOleInitialize.Call(0)
	return hr == sOK || hr == sFalse
}

// Drop actions as DROPEFFECT bits.

func toEffect(a platform.DropAction) uint32 {
	var e uint32
	if a&platform.DropCopy != 0 {
		e |= dropEffectCopy
	}
	if a&platform.DropMove != 0 {
		e |= dropEffectMove
	}
	return e
}

func fromEffect(e uint32) platform.DropAction {
	var a platform.DropAction
	if e&dropEffectCopy != 0 {
		a |= platform.DropCopy
	}
	if e&dropEffectMove != 0 {
		a |= platform.DropMove
	}
	return a
}

// keyActions narrows the actions a source allows by the keys held, as
// Windows does: Ctrl copies, Shift moves.
func keyActions(allowed platform.DropAction, keys uintptr) platform.DropAction {
	switch {
	case keys&mkControl != 0 && keys&mkShift == 0 && allowed&platform.DropCopy != 0:
		return platform.DropCopy
	case keys&mkShift != 0 && keys&mkControl == 0 && allowed&platform.DropMove != 0:
		return platform.DropMove
	}
	return allowed
}

// one picks the single action a drop does: the accepted one if offered,
// else copy before move.
func one(accepted, offered platform.DropAction) platform.DropAction {
	switch {
	case accepted == platform.DropNone || offered == platform.DropNone:
		return platform.DropNone
	case accepted&offered == platform.DropCopy || accepted&offered == platform.DropMove:
		return accepted & offered
	case offered&platform.DropCopy != 0:
		return platform.DropCopy
	}
	return platform.DropMove
}

// The drop target of a window.

type dropTarget struct {
	comBase
	w       *Window
	data    uintptr // the IDataObject over the window, held
	types   []string
	allowed platform.DropAction // by the source
	at      point               // client coordinates of the last event
	keys    uintptr
}

var dropTargetVtbl = [...]uintptr{
	cbQueryInterface, cbAddRef, cbRelease,
	dragEnterCallback(), dragOverCallback(), windows.NewCallback(func(this uintptr) uintptr {
		if t, ok := comFindAs[*dropTarget](this); ok {
			t.leave()
		}
		return sOK
	}), dropCallback(),
}

func dragEnterCallback() uintptr {
	if wide {
		return windows.NewCallback(func(this, data, keys, pt uintptr, effect *uint32) uintptr {
			return targetCall(this, func(t *dropTarget) { t.enter(data, keys, pointl(pt), effect) })
		})
	}
	return windows.NewCallback(func(this, data, keys, x, y uintptr, effect *uint32) uintptr {
		return targetCall(this, func(t *dropTarget) { t.enter(data, keys, point{int32(x), int32(y)}, effect) })
	})
}

func dragOverCallback() uintptr {
	if wide {
		return windows.NewCallback(func(this, keys, pt uintptr, effect *uint32) uintptr {
			return targetCall(this, func(t *dropTarget) { t.over(keys, pointl(pt), effect) })
		})
	}
	return windows.NewCallback(func(this, keys, x, y uintptr, effect *uint32) uintptr {
		return targetCall(this, func(t *dropTarget) { t.over(keys, point{int32(x), int32(y)}, effect) })
	})
}

func dropCallback() uintptr {
	if wide {
		return windows.NewCallback(func(this, data, keys, pt uintptr, effect *uint32) uintptr {
			return targetCall(this, func(t *dropTarget) { t.drop(data, keys, pointl(pt), effect) })
		})
	}
	return windows.NewCallback(func(this, data, keys, x, y uintptr, effect *uint32) uintptr {
		return targetCall(this, func(t *dropTarget) { t.drop(data, keys, point{int32(x), int32(y)}, effect) })
	})
}

func targetCall(this uintptr, f func(*dropTarget)) uintptr {
	if t, ok := comFindAs[*dropTarget](this); ok {
		f(t)
	}
	return sOK
}

// registerDropTarget makes the window a drop target, through OLE if it
// started, else for WM_DROPFILES.
func (w *Window) registerDropTarget() {
	if w.d.ole {
		t := &dropTarget{w: w}
		p := comNew(t, &dropTargetVtbl[0], iidIDropTarget)
		if hr, _, _ := procRegisterDragDrop.Call(w.hwnd, p); hr == sOK {
			w.dropTarget = p
			return
		}
		comUnref(p)
	}
	procDragAcceptFiles.Call(w.hwnd, 1)
}

// revokeDropTarget undoes registerDropTarget, before the window goes.
func (w *Window) revokeDropTarget() {
	if w.dropTarget == 0 {
		return
	}
	procRevokeDragDrop.Call(w.hwnd)
	if t, ok := comFindAs[*dropTarget](w.dropTarget); ok {
		t.release()
	}
	comUnref(w.dropTarget)
	w.dropTarget = 0
}

func (t *dropTarget) release() {
	comRelease(t.data)
	t.data, t.types = 0, nil
}

// client turns a screen point into the window's coordinates.
func (t *dropTarget) client(pt point) point {
	procScreenToClient.Call(t.w.hwnd, uintptr(unsafe.Pointer(&pt)))
	return pt
}

// effect answers the system with what the application accepted last.
func (t *dropTarget) effect(keys uintptr, effect *uint32) {
	t.w.mu.Lock()
	accepted := t.w.dropAccept
	t.w.mu.Unlock()
	*effect = toEffect(one(accepted, keyActions(t.allowed, keys)))
}

func (t *dropTarget) push(kind platform.DragKind, keys uintptr) {
	t.w.d.q.Push(platform.DragEvent{Window: t.w, Kind: kind, X: float32(t.at.x), Y: float32(t.at.y),
		Types: t.types, Actions: keyActions(t.allowed, keys)})
}

func (t *dropTarget) enter(data, keys uintptr, pt point, effect *uint32) {
	t.release()
	comCall(data, 1) // AddRef
	t.data = data
	t.types = dataTypes(data)
	t.allowed = fromEffect(*effect)
	t.at, t.keys = t.client(pt), keys
	t.w.mu.Lock()
	t.w.dropAccept = platform.DropNone
	t.w.mu.Unlock()
	if len(t.types) == 0 {
		*effect = dropEffectNone
	} else {
		t.push(platform.DragEnter, keys)
		t.effect(keys, effect)
	}
	if h := t.w.d.dropHelper(); h != 0 {
		comCall(h, 3, t.w.hwnd, data, uintptr(unsafe.Pointer(&pt)), uintptr(*effect)) // DragEnter
	}
}

func (t *dropTarget) over(keys uintptr, pt point, effect *uint32) {
	if t.data == 0 || len(t.types) == 0 {
		*effect = dropEffectNone
	} else {
		if at := t.client(pt); at != t.at || keys&(mkControl|mkShift) != t.keys&(mkControl|mkShift) {
			t.at, t.keys = at, keys
			t.push(platform.DragMove, keys)
		}
		t.effect(keys, effect)
	}
	if h := t.w.d.dropHelper(); h != 0 {
		comCall(h, 5, uintptr(unsafe.Pointer(&pt)), uintptr(*effect)) // DragOver
	}
}

func (t *dropTarget) leave() {
	if h := t.w.d.dropHelper(); h != 0 {
		comCall(h, 4) // DragLeave
	}
	if len(t.types) > 0 {
		t.push(platform.DragLeave, t.keys)
	}
	t.release()
}

// drop reads the data in every type offered and hands it to the
// application, or leaves if it accepted nothing.
func (t *dropTarget) drop(data, keys uintptr, pt point, effect *uint32) {
	t.allowed = fromEffect(*effect)
	t.at = t.client(pt)
	t.effect(keys, effect)
	if h := t.w.d.dropHelper(); h != 0 {
		comCall(h, 6, data, uintptr(unsafe.Pointer(&pt)), uintptr(*effect)) // Drop
	}
	read := map[string][]byte{}
	if *effect != dropEffectNone {
		for _, typ := range dataTypes(data) {
			if b := readData(data, typ); b != nil {
				read[typ] = b
			}
		}
	}
	if len(read) == 0 {
		*effect = dropEffectNone
		if len(t.types) > 0 {
			t.push(platform.DragLeave, keys)
		}
		t.release()
		return
	}
	types := make([]string, 0, len(read))
	for _, typ := range dataTypes(data) {
		if read[typ] != nil {
			types = append(types, typ)
		}
	}
	t.w.mu.Lock()
	t.w.dropData = read
	t.w.mu.Unlock()
	t.w.d.q.Push(platform.DragEvent{Window: t.w, Kind: platform.DragDrop, X: float32(t.at.x), Y: float32(t.at.y),
		Types: types, Actions: fromEffect(*effect)})
	t.release()
}

// dataTypes lists the MIME types an IDataObject offers.
func dataTypes(data uintptr) []string {
	var types []string
	for _, f := range []struct {
		cf   uint16
		mime string
	}{{cfHDrop, platform.MimeURIList}, {cfUnicodeText, platform.MimeText}} {
		fe := formatOf(f.cf)
		if comCall(data, 5, uintptr(unsafe.Pointer(&fe))) == sOK { // QueryGetData
			types = append(types, f.mime)
		}
	}
	return types
}

// readData reads an IDataObject in a MIME type of dataTypes.
func readData(data uintptr, mime string) []byte {
	cf := uint16(cfUnicodeText)
	if mime == platform.MimeURIList {
		cf = cfHDrop
	}
	fe := formatOf(cf)
	var m stgMedium
	if comCall(data, 3, uintptr(unsafe.Pointer(&fe)), uintptr(unsafe.Pointer(&m))) != sOK { // GetData
		return nil
	}
	defer procReleaseStgMedium.Call(uintptr(unsafe.Pointer(&m)))
	if m.tymed != tymedHGlobal || m.handle == 0 {
		return nil
	}
	if cf == cfHDrop {
		if paths := hdropPaths(m.handle); len(paths) > 0 {
			return platform.URIList(paths)
		}
		return nil
	}
	p, _, _ := procGlobalLock.Call(m.handle)
	if p == 0 {
		return nil
	}
	defer procGlobalUnlock.Call(m.handle)
	n, _, _ := procGlobalSize.Call(m.handle)
	return []byte(fromClipboardText(windows.UTF16ToString(unsafe.Slice(*(**uint16)(unsafe.Pointer(&p)), n/2))))
}

// dropHelper returns the system's drag image helper, made at first use;
// 0 if there is none.
func (d *Driver) dropHelper() uintptr {
	if !d.helperTried {
		d.helperTried = true
		procCoCreateInstance.Call(uintptr(unsafe.Pointer(&clsidDragDropHelper)), 0, clsctxInprocServer,
			uintptr(unsafe.Pointer(&iidIDropTargetHelper)), uintptr(unsafe.Pointer(&d.helper)))
	}
	return d.helper
}

// hdropPaths returns the paths of an HDROP.
func hdropPaths(hDrop uintptr) []string {
	n, _, _ := procDragQueryFileW.Call(hDrop, 0xFFFFFFFF, 0, 0)
	var paths []string
	for i := range n {
		size, _, _ := procDragQueryFileW.Call(hDrop, i, 0, 0)
		buf := make([]uint16, size+1)
		procDragQueryFileW.Call(hDrop, i, uintptr(unsafe.Pointer(&buf[0])), size+1)
		paths = append(paths, windows.UTF16ToString(buf))
	}
	return paths
}

// dropFiles reads a WM_DROPFILES message and reports a drop of its
// files as a URI list.
func (w *Window) dropFiles(hDrop uintptr) {
	defer procDragFinish.Call(hDrop)
	paths := hdropPaths(hDrop)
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

// AcceptDrop implements platform.Dragger: the answer goes to the system
// at the next move of the drag, or at the drop.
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
	return slices.Clone(b), nil
}

// FinishDrop implements platform.Dragger.
func (w *Window) FinishDrop() {
	w.mu.Lock()
	w.dropData = nil
	w.mu.Unlock()
}

// Dragging out.

// dataObject is the IDataObject of a drag out: files as CF_HDROP, text
// as CF_UNICODETEXT.
type dataObject struct {
	comBase
	formats []formatEtc
	data    map[uint16][]byte // the HGLOBAL's bytes by format
}

var dataObjectVtbl = [...]uintptr{
	cbQueryInterface, cbAddRef, cbRelease,
	windows.NewCallback(func(this uintptr, in *formatEtc, out *stgMedium) uintptr { // GetData
		o, ok := comFindAs[*dataObject](this)
		if !ok || in == nil || out == nil {
			return ePointer
		}
		b, ok := o.find(in)
		if !ok {
			return dvEFormatEtc
		}
		h, _, _ := procGlobalAlloc.Call(ghnd, uintptr(len(b)))
		if h == 0 {
			return 0x8007000E // E_OUTOFMEMORY
		}
		p, _, _ := procGlobalLock.Call(h)
		copy(unsafe.Slice(*(**byte)(unsafe.Pointer(&p)), len(b)), b)
		procGlobalUnlock.Call(h)
		*out = stgMedium{tymed: tymedHGlobal, handle: h}
		return sOK
	}),
	windows.NewCallback(func(this uintptr, in *formatEtc, out *stgMedium) uintptr { return eNotImpl }), // GetDataHere
	windows.NewCallback(func(this uintptr, in *formatEtc) uintptr { // QueryGetData
		o, ok := comFindAs[*dataObject](this)
		if !ok || in == nil {
			return ePointer
		}
		if _, ok := o.find(in); !ok {
			return dvEFormatEtc
		}
		return sOK
	}),
	windows.NewCallback(func(this uintptr, in, out *formatEtc) uintptr { // GetCanonicalFormatEtc
		if out != nil {
			out.ptd = 0
		}
		return eNotImpl
	}),
	windows.NewCallback(func(this uintptr, f *formatEtc, m *stgMedium, release uintptr) uintptr { return eNotImpl }), // SetData
	windows.NewCallback(func(this uintptr, dir uintptr, out *uintptr) uintptr { // EnumFormatEtc
		o, ok := comFindAs[*dataObject](this)
		if !ok || out == nil {
			return ePointer
		}
		if dir != datadirGet {
			return eNotImpl
		}
		hr, _, _ := procSHCreateStdEnumFmtEtc.Call(uintptr(len(o.formats)), uintptr(unsafe.Pointer(&o.formats[0])),
			uintptr(unsafe.Pointer(out)))
		return hr
	}),
	windows.NewCallback(func(this, f, advf, sink, conn uintptr) uintptr { return oleEAdviseNotSupported }), // DAdvise
	windows.NewCallback(func(this, conn uintptr) uintptr { return oleEAdviseNotSupported }),                // DUnadvise
	windows.NewCallback(func(this, out uintptr) uintptr { return oleEAdviseNotSupported }),                 // EnumDAdvise
}

func (o *dataObject) find(f *formatEtc) ([]byte, bool) {
	if f.aspect != dvaspectContent || f.tymed&tymedHGlobal == 0 {
		return nil, false
	}
	b, ok := o.data[f.cf]
	return b, ok
}

// newDataObject makes the data object of a drag out, with one reference.
// It returns 0 if the data has no type Windows takes.
func newDataObject(data map[string][]byte) uintptr {
	o := &dataObject{data: map[uint16][]byte{}}
	if _, paths := platform.URIPaths(data[platform.MimeURIList]); len(paths) > 0 {
		o.data[cfHDrop] = hdrop(paths)
	}
	if t, ok := data[platform.MimeText]; ok {
		if u, err := windows.UTF16FromString(toClipboardText(strings.ToValidUTF8(string(t), "�"))); err == nil {
			o.data[cfUnicodeText] = unsafe.Slice((*byte)(unsafe.Pointer(&u[0])), len(u)*2)
		}
	}
	for _, cf := range []uint16{cfHDrop, cfUnicodeText} {
		if _, ok := o.data[cf]; ok {
			o.formats = append(o.formats, formatOf(cf))
		}
	}
	if len(o.formats) == 0 {
		return 0
	}
	return comNew(o, &dataObjectVtbl[0], iidIDataObject)
}

// hdrop makes the bytes of a DROPFILES of paths.
func hdrop(paths []string) []byte {
	var u []uint16
	for _, p := range paths {
		s, err := windows.UTF16FromString(p)
		if err != nil {
			continue // a NUL in the path
		}
		u = append(u, s...)
	}
	u = append(u, 0)
	h := dropFilesHeader{files: uint32(unsafe.Sizeof(dropFilesHeader{})), wide: 1}
	b := make([]byte, int(h.files)+len(u)*2)
	copy(b, unsafe.Slice((*byte)(unsafe.Pointer(&h)), h.files))
	copy(b[h.files:], unsafe.Slice((*byte)(unsafe.Pointer(&u[0])), len(u)*2))
	return b
}

// dropSource is the IDropSource of a drag out: the drop comes when the
// button that started it is released, Escape cancels.
type dropSource struct {
	comBase
	button uintptr // MK_ bit of the button held
}

var dropSourceVtbl = [...]uintptr{
	cbQueryInterface, cbAddRef, cbRelease,
	windows.NewCallback(func(this, escape, keys uintptr) uintptr { // QueryContinueDrag
		s, ok := comFindAs[*dropSource](this)
		switch {
		case !ok || escape != 0:
			return dragdropSCancel
		case keys&s.button == 0:
			return dragdropSDrop
		}
		return sOK
	}),
	windows.NewCallback(func(this, effect uintptr) uintptr { return dragdropSUseDefaultCursors }), // GiveFeedback
}

// StartDrag implements platform.Dragger with DoDragDrop, which runs the
// drag on the window thread until the drop.
func (w *Window) StartDrag(data map[string][]byte, actions platform.DropAction) error {
	if !w.d.ole {
		return errors.ErrUnsupported
	}
	if actions == platform.DropNone {
		actions = platform.DropCopy
	}
	obj := newDataObject(data)
	if obj == 0 {
		return platform.ErrNoData
	}
	if !w.d.post(func() { w.dragOut(obj, actions) }) {
		comUnref(obj)
		return errClosed
	}
	return nil
}

func (w *Window) dragOut(obj uintptr, actions platform.DropAction) {
	defer comUnref(obj)
	end := func(a platform.DropAction) { w.d.q.Push(platform.DragEndEvent{Window: w, Action: a}) }
	var button uintptr
	switch {
	case w.buttons&platform.ButtonLeft != 0:
		button = mkLButton
	case w.buttons&platform.ButtonRight != 0:
		button = mkRButton
	case w.buttons&platform.ButtonMiddle != 0:
		button = mkMButton
	}
	if w.isClosed() || button == 0 { // the button went up before the drag began
		end(platform.DropNone)
		return
	}
	w.buttons = 0 // DoDragDrop takes the mouse; its release is the drop
	procReleaseCapture.Call()
	src := comNew(&dropSource{button: button}, &dropSourceVtbl[0], iidIDropSource)
	defer comUnref(src)
	var effect uint32
	hr, _, _ := procDoDragDrop.Call(obj, src, uintptr(toEffect(actions)), uintptr(unsafe.Pointer(&effect)))
	if hr != dragdropSDrop {
		end(platform.DropNone)
		return
	}
	end(one(fromEffect(effect), fromEffect(effect)))
}
