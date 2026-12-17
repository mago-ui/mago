package wayland

// Drag and drop through wl_data_device. Dragged data arrives as an offer
// like the clipboard's: enter, motion, leave and drop follow the
// pointer; the window answers with accept and set_actions, reads the
// data after the drop and finishes. Dragging out makes a data source and
// starts the drag with the press that is held.

import (
	"errors"
	"io"
	"os"
	"slices"
	"time"

	"golang.org/x/sys/unix"

	"github.com/mago-ui/mago/internal/platform"
)

// dnd is the drag over a window of the application, on the loop
// goroutine.
type dnd struct {
	offer   *offer // nil when nothing is dragged over a window
	win     *Window
	serial  uint32 // of enter, for accept
	dropped bool   // dropped and not finished yet
}

// dragOut is a drag the application started.
type dragOut struct {
	src    uint32
	win    *Window
	action uint32
	data   map[string][]byte
}

// dropTimeout bounds waiting for the source to send dropped data.
const dropTimeout = 5 * time.Second

func (d *Driver) dndEvent(op uint16, r *reader) {
	switch op {
	case 1: // enter(serial, surface, x, y, id or null)
		serial, surface := r.uint(), r.uint()
		x, y := r.fixed(), r.fixed()
		o, w := d.offers[r.uint()], d.windows[surface]
		if d.dnd.offer != nil && !d.dnd.dropped {
			d.dropOffer(d.dnd.offer)
		}
		d.dnd = dnd{}
		if o == nil || w == nil {
			return
		}
		d.dnd = dnd{offer: o, win: w, serial: serial}
		d.pushDrag(platform.DragEnter, x, y)
	case 2: // leave
		if d.dnd.offer == nil || d.dnd.dropped {
			return // a drop ended it; FinishDrop lets the offer go
		}
		d.pushDrag(platform.DragLeave, 0, 0)
		d.dropOffer(d.dnd.offer)
		d.dnd = dnd{}
	case 3: // motion(time, x, y)
		r.uint()
		x, y := r.fixed(), r.fixed()
		if d.dnd.offer != nil && !d.dnd.dropped {
			d.pushDrag(platform.DragMove, x, y)
		}
	case 4: // drop
		if d.dnd.offer != nil {
			d.dnd.dropped = true
			d.pushDrag(platform.DragDrop, d.dndX, d.dndY)
		}
	}
}

func (d *Driver) pushDrag(kind platform.DragKind, x, y float64) {
	w, o := d.dnd.win, d.dnd.offer
	if kind == platform.DragEnter || kind == platform.DragMove {
		d.dndX, d.dndY = x, y
	}
	s := w.scale()
	d.q.Push(platform.DragEvent{Window: w, Kind: kind, X: float32(x * s), Y: float32(y * s),
		Types: slices.Clone(o.mimes), Actions: platform.DropAction(o.actions & 3)})
}

// AcceptDrop implements platform.Dragger.
func (w *Window) AcceptDrop(a platform.DropAction) {
	d := w.d
	d.post(func() {
		o := d.dnd.offer
		if o == nil || d.dnd.win != w || d.dnd.dropped {
			return
		}
		if a == platform.DropNone {
			_ = d.c.send(o.id, 0, d.dnd.serial, nil) // accept(serial, null)
		} else {
			_ = d.c.send(o.id, 0, d.dnd.serial, preferredMime(o.mimes)) // accept(serial, mime_type)
		}
		if d.c.versions[d.dataDevice] >= 3 {
			_ = d.c.send(o.id, 4, uint32(a), uint32(a)) // set_actions(dnd_actions, preferred_action)
		}
	})
}

// preferredMime is the type accept names: files, then text, then the
// first offered.
func preferredMime(mimes []string) string {
	for _, m := range []string{platform.MimeURIList, platform.MimeText, "text/plain"} {
		if slices.Contains(mimes, m) {
			return m
		}
	}
	if len(mimes) > 0 {
		return mimes[0]
	}
	return ""
}

// ReadDrop implements platform.Dragger.
func (w *Window) ReadDrop(mime string) ([]byte, error) {
	d := w.d
	var rfd int
	var err error
	if e := d.call(func() {
		o := d.dnd.offer
		if o == nil || !d.dnd.dropped || d.dnd.win != w {
			err = platform.ErrNoData
			return
		}
		if !slices.Contains(o.mimes, mime) {
			err = platform.ErrNoData
			return
		}
		var p [2]int
		if err = unix.Pipe2(p[:], unix.O_CLOEXEC); err != nil {
			return
		}
		err = d.c.send(o.id, 1, mime, fd(p[1])) // receive(mime_type, fd)
		_ = unix.Close(p[1])
		if err != nil {
			_ = unix.Close(p[0])
			return
		}
		rfd = p[0]
	}); e != nil {
		return nil, e
	}
	if err != nil {
		return nil, err
	}
	_ = unix.SetNonblock(rfd, true)
	f := os.NewFile(uintptr(rfd), "drop")
	defer func() { _ = f.Close() }()
	_ = f.SetReadDeadline(time.Now().Add(dropTimeout))
	return io.ReadAll(f)
}

// FinishDrop implements platform.Dragger.
func (w *Window) FinishDrop() {
	d := w.d
	d.post(func() {
		o := d.dnd.offer
		if o == nil || !d.dnd.dropped || d.dnd.win != w {
			return
		}
		if d.c.versions[d.dataDevice] >= 3 {
			_ = d.c.send(o.id, 3) // finish
		}
		d.dropOffer(o)
		d.dnd = dnd{}
	})
}

// StartDrag implements platform.Dragger.
func (w *Window) StartDrag(data map[string][]byte, actions platform.DropAction) error {
	d := w.d
	var err error
	if e := d.call(func() {
		if d.dataDevice == 0 {
			err = errors.ErrUnsupported
			return
		}
		if d.drag != nil {
			d.endDrag(platform.DropNone)
		}
		out := &dragOut{win: w, data: data}
		c := d.c
		out.src = c.newObject(c.versions[d.ddMgr], func(op uint16, r *reader) {
			switch op {
			case 1: // send(mime_type, fd)
				mime, f := r.string(), c.takeFD()
				if f < 0 {
					return
				}
				b := out.data[mime]
				go func() {
					wf := os.NewFile(uintptr(f), "drag")
					_, _ = wf.Write(b)
					_ = wf.Close()
				}()
			case 2: // cancelled
				if d.drag == out {
					d.endDrag(platform.DropNone)
				}
			case 4: // dnd_finished
				if d.drag == out {
					d.endDrag(platform.DropAction(out.action & 3))
				}
			case 5: // action(dnd_action)
				out.action = r.uint()
			}
		})
		_ = c.send(d.ddMgr, 0, out.src) // create_data_source
		for m := range data {
			_ = c.send(out.src, 0, m) // offer
		}
		if c.versions[d.ddMgr] >= 3 {
			_ = c.send(out.src, 2, uint32(actions)) // set_actions
		}
		d.drag = out
		err = c.send(d.dataDevice, 0, out.src, w.surface, uint32(0), d.serial) // start_drag(source, origin, icon, serial)
	}); e != nil {
		return e
	}
	return err
}

// endDrag reports the end of the application's drag and lets its
// source go.
func (d *Driver) endDrag(a platform.DropAction) {
	out := d.drag
	d.drag = nil
	_ = d.c.send(out.src, 1) // destroy
	delete(d.c.handlers, out.src)
	if !out.win.closed {
		d.q.Push(platform.DragEndEvent{Window: out.win, Action: a})
	}
}
