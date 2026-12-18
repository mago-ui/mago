package x11

import (
	"slices"
	"time"

	"github.com/jezek/xgb"
	"github.com/jezek/xgb/xproto"

	"github.com/mago-ui/mago/internal/platform"
)

// Drag and drop with other applications: XDND version 5. Windows say
// they take drops (XdndAware); a drag over them comes as client messages
// from the source, and the data as the XdndSelection. A drag out owns
// that selection, follows the pointer with an active grab and talks to
// the window under it.

const xdndVersion = 5

var _ platform.Dragger = (*Window)(nil)

// dndIn is a drag over one of the windows.
type dndIn struct {
	source  xproto.Window
	version uint32
	types   []xproto.Atom
	mimes   []string // the types as the application knows them
	allowed platform.DropAction
	win     *Window // the window under it, nil before the first position
	x, y    float32
	action  xproto.Atom // the drop's, for XdndFinished
}

// dndOut is a drag the application started.
type dndOut struct {
	win      *Window
	data     map[xproto.Atom][]byte
	types    []xproto.Atom
	action   xproto.Atom // the one the drag proposes
	target   xproto.Window
	version  uint32
	accepted bool
	answer   xproto.Atom // the target's action
	waiting  bool        // a position is out, its status not back
	pending  bool        // the pointer moved meanwhile
	rx, ry   int16
	dropped  bool // waiting for XdndFinished
}

// mimeOf names the type of dragged data as the application knows it, ""
// for one it does not take.
func mimeOf(name string) string {
	switch name {
	case platform.MimeURIList:
		return platform.MimeURIList
	case platform.MimeText, "UTF8_STRING":
		return platform.MimeText
	case "text/plain", "STRING":
		return "text/plain"
	}
	return ""
}

// dropActionOf converts an XDND action.
func (d *Driver) dropActionOf(a xproto.Atom) platform.DropAction {
	switch a {
	case d.atoms["XdndActionMove"]:
		return platform.DropMove
	case 0:
		return platform.DropNone
	}
	return platform.DropCopy // copy, and link, ask or private, which Mago does as a copy
}

// xdndAction is the action of a drop: the application's answer narrowed
// to what the source allows, copy first; 0 for none.
func (d *Driver) xdndAction(accept, allowed platform.DropAction) xproto.Atom {
	switch a := accept & allowed; {
	case a&platform.DropCopy != 0:
		return d.atoms["XdndActionCopy"]
	case a&platform.DropMove != 0:
		return d.atoms["XdndActionMove"]
	}
	return 0
}

// sendXdnd sends an XDND client message to a window of another client
// (or of this one).
func (d *Driver) sendXdnd(to xproto.Window, typ string, data ...uint32) {
	var d32 [5]uint32
	copy(d32[:], data)
	ev := xproto.ClientMessageEvent{Format: 32, Window: to, Type: d.atoms[typ], Data: xproto.ClientMessageDataUnionData32New(d32[:])}
	xproto.SendEvent(d.c, false, to, 0, string(ev.Bytes()))
}

// xdnd handles the XDND client messages; it reports whether e was one.
func (d *Driver) xdnd(e xproto.ClientMessageEvent) bool {
	a := d.atoms
	v := e.Data.Data32
	switch e.Type {
	case a["XdndEnter"]:
		d.dragEnter(e.Window, xproto.Window(v[0]), v)
	case a["XdndPosition"]:
		d.dragPosition(e.Window, xproto.Window(v[0]), int16(v[2]>>16), int16(v[2]), xproto.Atom(v[4]))
	case a["XdndLeave"]:
		if in := d.in; in != nil && in.source == xproto.Window(v[0]) {
			if in.win != nil {
				d.q.Push(platform.DragEvent{Window: in.win, Kind: platform.DragLeave, X: in.x, Y: in.y})
			}
			d.in = nil
		}
	case a["XdndDrop"]:
		d.dragDrop(xproto.Window(v[0]), xproto.Timestamp(v[2]))
	case a["XdndStatus"]:
		d.dragStatus(xproto.Window(v[0]), v[1]&1 != 0, xproto.Atom(v[4]))
	case a["XdndFinished"]:
		if out := d.out; out != nil && out.dropped && xproto.Window(v[0]) == out.target {
			action := out.answer
			if out.version >= 5 {
				action = xproto.Atom(v[2])
				if v[1]&1 == 0 {
					action = 0
				}
			}
			d.endDrag(d.dropActionOf(action))
		}
	default:
		return false
	}
	return true
}

// Drops on the windows.

func (d *Driver) dragEnter(to, source xproto.Window, v []uint32) {
	if d.windows[to] == nil {
		return
	}
	in := &dndIn{source: source, version: v[1] >> 24}
	if v[1]&1 != 0 { // more than three types: the list is on the source
		if r, err := xproto.GetProperty(d.c, false, source, d.atoms["XdndTypeList"], xproto.AtomAtom, 0, 256).Reply(); err == nil {
			for i := 0; i+4 <= len(r.Value); i += 4 {
				in.types = append(in.types, xproto.Atom(xgb.Get32(r.Value[i:])))
			}
		}
	} else {
		for _, t := range v[2:5] {
			if t != 0 {
				in.types = append(in.types, xproto.Atom(t))
			}
		}
	}
	for _, t := range in.types {
		if r, err := xproto.GetAtomName(d.c, t).Reply(); err == nil {
			if m := mimeOf(r.Name); m != "" && !slices.Contains(in.mimes, m) {
				in.mimes = append(in.mimes, m)
			}
		}
	}
	d.in = in
}

func (d *Driver) dragPosition(to, source xproto.Window, rx, ry int16, action xproto.Atom) {
	in, w := d.in, d.windows[to]
	if in == nil || in.source != source || w == nil {
		return
	}
	r, err := xproto.TranslateCoordinates(d.c, d.screen.Root, to, rx, ry).Reply()
	if err != nil {
		return
	}
	in.allowed = d.dropActionOf(action)
	kind := platform.DragMove
	if in.win != w {
		if in.win != nil {
			d.q.Push(platform.DragEvent{Window: in.win, Kind: platform.DragLeave, X: in.x, Y: in.y})
		}
		in.win, kind = w, platform.DragEnter
		w.mu.Lock()
		w.dropAccept = platform.DropNone // a new drag: no answer yet
		w.mu.Unlock()
	}
	in.x, in.y = float32(r.DstX), float32(r.DstY)
	d.q.Push(platform.DragEvent{Window: w, Kind: kind, X: in.x, Y: in.y, Types: in.mimes, Actions: in.allowed})
	// The answer is the application's last one: this event's comes
	// later, and the source asks again as the pointer moves.
	w.mu.Lock()
	accept := w.dropAccept
	w.mu.Unlock()
	act := d.xdndAction(accept, in.allowed)
	flags := uint32(2) // send positions inside the window too
	if act != 0 {
		flags |= 1
	}
	d.sendXdnd(source, "XdndStatus", uint32(to), flags, 0, 0, uint32(act))
}

// dragDrop reads the dropped data at once, as the source may go away,
// and reports the drop; FinishDrop tells the source.
func (d *Driver) dragDrop(source xproto.Window, t xproto.Timestamp) {
	in := d.in
	if in == nil || in.source != source || in.win == nil {
		return
	}
	w := in.win
	w.mu.Lock()
	accept := w.dropAccept
	w.mu.Unlock()
	in.action = d.xdndAction(accept, in.allowed)
	if in.action == 0 {
		d.q.Push(platform.DragEvent{Window: w, Kind: platform.DragLeave, X: in.x, Y: in.y})
		d.sendXdnd(source, "XdndFinished", uint32(w.id), 0, 0)
		d.in = nil
		return
	}
	// One target per type the application takes.
	want := map[string]xproto.Atom{}
	for _, t := range in.types {
		if r, err := xproto.GetAtomName(d.c, t).Reply(); err == nil {
			m := mimeOf(r.Name)
			if _, ok := want[m]; m != "" && (!ok || r.Name == platform.MimeText) {
				want[m] = t
			}
		}
	}
	data := map[string][]byte{}
	var next func()
	next = func() {
		for m, target := range want {
			delete(want, m)
			if !d.convert(d.atoms["XdndSelection"], target, d.atoms["MAGO_DND"], t, func(b []byte) {
				if b != nil {
					data[m] = b
				}
				next()
			}) {
				continue
			}
			return
		}
		// All read.
		if b, ok := data[platform.MimeText]; ok {
			data["text/plain"] = b
		} else if b, ok := data["text/plain"]; ok {
			data[platform.MimeText] = b
		}
		var types []string
		for _, m := range []string{platform.MimeURIList, platform.MimeText, "text/plain"} {
			if _, ok := data[m]; ok {
				types = append(types, m)
			}
		}
		w.mu.Lock()
		w.dropData = data
		w.mu.Unlock()
		d.q.Push(platform.DragEvent{Window: w, Kind: platform.DragDrop, X: in.x, Y: in.y, Types: types, Actions: in.allowed})
	}
	next()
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

// FinishDrop implements platform.Dragger: the source learns the drop is
// done.
func (w *Window) FinishDrop() {
	w.mu.Lock()
	w.dropData = nil
	w.mu.Unlock()
	w.d.post(func() {
		d := w.d
		if in := d.in; in != nil && in.win == w {
			d.sendXdnd(in.source, "XdndFinished", uint32(w.id), 1, uint32(in.action))
			d.in = nil
		}
	})
}

// Drags out.

// StartDrag implements platform.Dragger. The drag starts from the left
// button held now; the selection offers the data in its MIME types, text
// also as UTF8_STRING and STRING.
func (w *Window) StartDrag(data map[string][]byte, actions platform.DropAction) error {
	if !w.d.post(func() { w.startDrag(data, actions) }) {
		return errNotRunning
	}
	return nil
}

func (w *Window) startDrag(data map[string][]byte, actions platform.DropAction) {
	d := w.d
	if d.out != nil {
		d.endDrag(platform.DropNone)
	}
	if w.buttons&platform.ButtonLeft == 0 {
		d.q.Push(platform.DragEndEvent{Window: w})
		return
	}
	d.beginDrag(w, data, actions)
	const mask = xproto.EventMaskButtonRelease | xproto.EventMaskPointerMotion
	xproto.GrabPointer(d.c, false, w.id, mask, xproto.GrabModeAsync, xproto.GrabModeAsync, 0,
		d.cursor(platform.CursorGrabbing), d.time)
	d.dragMotion(d.rootX, d.rootY)
}

// beginDrag offers the data as the XdndSelection.
func (d *Driver) beginDrag(w *Window, data map[string][]byte, actions platform.DropAction) {
	out := &dndOut{win: w, data: map[xproto.Atom][]byte{}, action: d.atoms["XdndActionCopy"]}
	if actions&platform.DropCopy == 0 && actions&platform.DropMove != 0 {
		out.action = d.atoms["XdndActionMove"]
	}
	add := func(name string, b []byte) {
		if a := d.atom(name); a != 0 {
			if _, ok := out.data[a]; !ok {
				out.types = append(out.types, a)
			}
			out.data[a] = b
		}
	}
	for m, b := range data {
		add(m, b)
		if m == platform.MimeText {
			add("UTF8_STRING", b)
			add("STRING", b)
		}
	}
	xproto.ChangeProperty(d.c, xproto.PropModeReplace, d.helper, d.atoms["XdndTypeList"], xproto.AtomAtom, 32,
		uint32(len(out.types)), u32s(atomsU32(out.types)...))
	xproto.SetSelectionOwner(d.c, d.helper, d.atoms["XdndSelection"], d.time)
	d.out = out
}

func atomsU32(a []xproto.Atom) []uint32 {
	v := make([]uint32, len(a))
	for i, x := range a {
		v[i] = uint32(x)
	}
	return v
}

// xdndTarget finds the window under a point of the screen that takes
// drops, and its XDND version: down the tree from the root, through the
// window manager's frames.
func (d *Driver) xdndTarget(rx, ry int16) (xproto.Window, uint32) {
	w := d.screen.Root
	for range 16 {
		if w != d.screen.Root {
			if r, err := xproto.GetProperty(d.c, false, w, d.atoms["XdndAware"], xproto.AtomAtom, 0, 1).Reply(); err == nil && len(r.Value) >= 4 {
				if v := xgb.Get32(r.Value); v >= 3 {
					return w, min(v, xdndVersion)
				}
			}
		}
		r, err := xproto.TranslateCoordinates(d.c, d.screen.Root, w, rx, ry).Reply()
		if err != nil || r.Child == 0 {
			return 0, 0
		}
		w = r.Child
	}
	return 0, 0
}

// dragMotion follows the pointer: the target under it gets XdndEnter,
// XdndPosition and XdndLeave.
func (d *Driver) dragMotion(rx, ry int16) {
	out := d.out
	if out == nil || out.dropped {
		return
	}
	out.rx, out.ry = rx, ry
	target, version := d.xdndTarget(rx, ry)
	d.dragTo(target, version)
}

// dragTo moves the drag onto target (0 for none) at the pointer.
func (d *Driver) dragTo(target xproto.Window, version uint32) {
	out := d.out
	if target != out.target {
		if out.target != 0 {
			d.sendXdnd(out.target, "XdndLeave", uint32(d.helper))
		}
		out.target, out.version, out.accepted, out.answer, out.waiting, out.pending = target, version, false, 0, false, false
		if target != 0 {
			flags := version << 24
			if len(out.types) > 3 {
				flags |= 1
			}
			v := []uint32{uint32(d.helper), flags, 0, 0, 0}
			for i, t := range out.types {
				if i < 3 {
					v[2+i] = uint32(t)
				}
			}
			d.sendXdnd(target, "XdndEnter", v...)
		}
		d.dragCursor()
	}
	if out.target == 0 {
		return
	}
	if out.waiting { // one position at a time: the next when the status comes
		out.pending = true
		return
	}
	out.waiting = true
	d.sendXdnd(out.target, "XdndPosition", uint32(d.helper), 0, uint32(uint16(out.rx))<<16|uint32(uint16(out.ry)),
		uint32(d.time), uint32(out.action))
}

func (d *Driver) dragStatus(target xproto.Window, accepted bool, action xproto.Atom) {
	out := d.out
	if out == nil || target != out.target {
		return
	}
	out.accepted, out.answer, out.waiting = accepted, action, false
	d.dragCursor()
	if out.pending {
		out.pending = false
		d.dragTo(out.target, out.version)
	}
}

// dragCursor shows whether a drop here would be taken.
func (d *Driver) dragCursor() {
	c := platform.CursorNotAllowed
	if d.out.accepted {
		c = platform.CursorGrabbing
	}
	xproto.ChangeActivePointerGrab(d.c, d.cursor(c), d.time, xproto.EventMaskButtonRelease|xproto.EventMaskPointerMotion)
}

// dragRelease drops where the pointer is, or cancels.
func (d *Driver) dragRelease() {
	out := d.out
	xproto.UngrabPointer(d.c, d.time)
	if out.target == 0 || !out.accepted {
		if out.target != 0 {
			d.sendXdnd(out.target, "XdndLeave", uint32(d.helper))
		}
		d.endDrag(platform.DropNone)
		return
	}
	out.dropped = true
	d.sendXdnd(out.target, "XdndDrop", uint32(d.helper), 0, uint32(d.time))
	time.AfterFunc(5*time.Second, func() { // a target that never finishes
		d.post(func() {
			if d.out == out {
				d.endDrag(platform.DropNone)
			}
		})
	})
}

// endDrag ends the drag out with what the drop did.
func (d *Driver) endDrag(a platform.DropAction) {
	out := d.out
	if out == nil {
		return
	}
	d.out = nil
	if !out.dropped {
		xproto.UngrabPointer(d.c, d.time)
	}
	out.win.buttons = 0 // the release went to the drag
	d.q.Push(platform.DragEndEvent{Window: out.win, Action: a})
}

// dragSource returns the data a selection request for XdndSelection
// asks, while a drag is out.
func (d *Driver) dragSource() map[xproto.Atom][]byte {
	if d.out == nil {
		return nil
	}
	return d.out.data
}
