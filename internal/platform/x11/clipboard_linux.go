package x11

import (
	"bytes"
	"errors"
	"image"
	"image/png"
	"strings"
	"time"

	"github.com/jezek/xgb/xfixes"
	"github.com/jezek/xgb/xproto"

	"github.com/mago-ui/mago/internal/platform"
)

// clipOwner is what the application put on the clipboard, by target;
// or, with lazy set, the MIME type of each target it promised.
type clipOwner struct {
	data  map[xproto.Atom][]byte
	lazy  func(string) ([]byte, error)
	types map[xproto.Atom]string
}

// selRead is a read of a selection in progress, into a property of the
// helper window.
type selRead struct {
	done func([]byte) // nil data: none in that type
	incr bool         // the data comes in INCR chunks
	buf  []byte
}

// convert asks the owner of a selection for its data as target, into
// prop; done gets the data, or nil. Loop goroutine.
func (d *Driver) convert(selection, target, prop xproto.Atom, t xproto.Timestamp, done func([]byte)) bool {
	if d.reads[prop] != nil {
		return false
	}
	d.reads[prop] = &selRead{done: done}
	xproto.ConvertSelection(d.c, d.helper, selection, target, prop, t)
	return true
}

// clipboard is a selection: CLIPBOARD, or PRIMARY, the text selected
// last, which the middle button pastes.
type clipboard struct {
	d       *Driver
	primary bool
}

// names returns the selection's atom name and the property its reads
// go into.
func (c clipboard) names() (sel, prop string) {
	if c.primary {
		return "PRIMARY", "MAGO_PRIMARY"
	}
	return "CLIPBOARD", "MAGO_SELECTION"
}

// owned returns what the application put on a selection.
func (d *Driver) owned(sel xproto.Atom) *clipOwner {
	if sel == d.atoms["PRIMARY"] {
		return &d.primary
	}
	return &d.clip
}

const readTimeout = 3 * time.Second

var errBusy = errors.New("x11: a clipboard read is in progress")

// read asks the selection's owner for its data as target and waits.
func (c clipboard) read(target string) ([]byte, error) {
	d := c.d
	selName, propName := c.names()
	var own []byte
	var owned bool
	done := make(chan []byte, 1)
	var err error
	if e := d.call(func() {
		t, sel := d.atom(target), d.atoms[selName]
		mine := d.owned(sel)
		if mine.has() && !d.owner(sel) {
			*mine = clipOwner{} // another client took it; its SelectionClear is on the way
		}
		if mine.lazy != nil {
			lazy, mime := mine.lazy, mine.types[t]
			owned = true
			if mime != "" {
				go func() { // the data may take long to come; not on the loop
					b, _ := lazy(mime)
					done <- b
				}()
				owned = false
			}
			return
		}
		if mine.data != nil {
			own, owned = mine.data[t]
			owned = true
			return
		}
		if !d.convert(sel, t, d.atoms[propName], d.time, func(b []byte) { done <- b }) {
			err = errBusy
		}
	}); e != nil {
		return nil, e
	}
	if err != nil {
		return nil, err
	}
	if owned {
		if own == nil {
			return nil, platform.ErrNoData
		}
		return own, nil
	}
	select {
	case b := <-done:
		if b == nil {
			return nil, platform.ErrNoData
		}
		return b, nil
	case <-time.After(readTimeout):
		d.post(func() { delete(d.reads, d.atoms[propName]) })
		return nil, errors.New("x11: the clipboard's owner did not answer")
	}
}

// atom returns the atom of a name, interning it if new. Loop goroutine.
func (d *Driver) atom(name string) xproto.Atom {
	if a, ok := d.atoms[name]; ok {
		return a
	}
	r, err := xproto.InternAtom(d.c, false, uint16(len(name)), name).Reply()
	if err != nil {
		return 0
	}
	d.atoms[name] = r.Atom
	return r.Atom
}

// finishRead ends the read on prop with data.
func (d *Driver) finishRead(prop xproto.Atom, data []byte) {
	if r := d.reads[prop]; r != nil {
		delete(d.reads, prop)
		r.done(data)
	}
}

// selectionNotify is the owner's answer to ConvertSelection. A refusal
// names no property: it ends the read of that selection.
func (d *Driver) selectionNotify(e xproto.SelectionNotifyEvent) {
	if e.Requestor != d.helper {
		return
	}
	prop := e.Property
	if prop == 0 {
		prop = d.atoms["MAGO_SELECTION"]
		switch e.Selection {
		case d.atoms["XdndSelection"]:
			prop = d.atoms["MAGO_DND"]
		case d.atoms["PRIMARY"]:
			prop = d.atoms["MAGO_PRIMARY"]
		}
	}
	r := d.reads[prop]
	if r == nil {
		return
	}
	if e.Property == 0 { // refused: no data of that type
		d.finishRead(prop, nil)
		return
	}
	p, err := xproto.GetProperty(d.c, true, d.helper, prop, xproto.GetPropertyTypeAny, 0, 1<<28).Reply()
	if err != nil {
		d.finishRead(prop, nil)
		return
	}
	if p.Type == d.atoms["INCR"] {
		r.incr = true // deleting the property asked for the first chunk
		return
	}
	d.finishRead(prop, append([]byte{}, p.Value...))
}

// selectionProperty takes the chunks of an INCR transfer: each new value
// of the property is one, and an empty one ends it.
func (d *Driver) selectionProperty(e xproto.PropertyNotifyEvent) {
	prop := e.Atom
	r := d.reads[prop]
	if r == nil || !r.incr || e.State != xproto.PropertyNewValue {
		return
	}
	p, err := xproto.GetProperty(d.c, true, d.helper, prop, xproto.GetPropertyTypeAny, 0, 1<<28).Reply()
	if err != nil {
		d.finishRead(prop, nil)
		return
	}
	if len(p.Value) == 0 {
		d.finishRead(prop, r.buf)
		return
	}
	r.buf = append(r.buf, p.Value...)
}

func (o *clipOwner) has() bool { return o.data != nil || o.lazy != nil }

// own puts data on a selection. Loop goroutine.
func (d *Driver) own(sel xproto.Atom, data map[xproto.Atom][]byte) {
	d.ownAs(sel, clipOwner{data: data})
}

// ownAs makes o what the application has on a selection. Loop
// goroutine.
func (d *Driver) ownAs(sel xproto.Atom, o clipOwner) {
	mine := d.owned(sel)
	*mine = o
	xproto.SetSelectionOwner(d.c, d.helper, sel, d.time)
	if !d.owner(sel) { // the round trip also orders the change before later reads
		*mine = clipOwner{}
	}
}

// owner reports whether the driver owns a selection, asking the server.
func (d *Driver) owner(sel xproto.Atom) bool {
	r, err := xproto.GetSelectionOwner(d.c, sel).Reply()
	return err == nil && r.Owner == d.helper
}

// selectionRequest answers another client asking for the clipboard, or
// for the data of a drag out. Data larger than one request is refused
// (no INCR sending yet).
func (d *Driver) selectionRequest(e xproto.SelectionRequestEvent) {
	prop := e.Property
	if prop == 0 {
		prop = e.Target // obsolete clients
	}
	reply := xproto.SelectionNotifyEvent{Time: e.Time, Requestor: e.Requestor, Selection: e.Selection, Target: e.Target, Property: prop}
	var source map[xproto.Atom][]byte
	switch e.Selection {
	case d.atoms["CLIPBOARD"]:
		if d.clip.lazy != nil {
			d.lazyRequest(e, prop, d.clip)
			return
		}
		source = d.clip.data
	case d.atoms["PRIMARY"]:
		source = d.primary.data
	case d.atoms["XdndSelection"]:
		source = d.dragSource()
	}
	switch {
	case source == nil:
		reply.Property = 0
	case e.Target == d.atoms["TARGETS"]:
		targets := []uint32{uint32(d.atoms["TARGETS"])}
		for t := range source {
			targets = append(targets, uint32(t))
		}
		xproto.ChangeProperty(d.c, xproto.PropModeReplace, e.Requestor, prop, xproto.AtomAtom, 32, uint32(len(targets)), u32s(targets...))
	default:
		data, ok := source[e.Target]
		if !ok || len(data)+64 > d.maxReq {
			reply.Property = 0
			break
		}
		xproto.ChangeProperty(d.c, xproto.PropModeReplace, e.Requestor, prop, e.Target, 8, uint32(len(data)), data)
	}
	xproto.SendEvent(d.c, false, e.Requestor, 0, string(reply.Bytes()))
}

// lazyRequest answers a request for data the application promised: the
// data is asked for on a goroutine of its own, as it may take long to
// come, and the answer goes back from the loop.
func (d *Driver) lazyRequest(e xproto.SelectionRequestEvent, prop xproto.Atom, o clipOwner) {
	reply := xproto.SelectionNotifyEvent{Time: e.Time, Requestor: e.Requestor, Selection: e.Selection, Target: e.Target, Property: prop}
	if e.Target == d.atoms["TARGETS"] {
		targets := []uint32{uint32(d.atoms["TARGETS"])}
		for t := range o.types {
			targets = append(targets, uint32(t))
		}
		xproto.ChangeProperty(d.c, xproto.PropModeReplace, e.Requestor, prop, xproto.AtomAtom, 32, uint32(len(targets)), u32s(targets...))
		xproto.SendEvent(d.c, false, e.Requestor, 0, string(reply.Bytes()))
		return
	}
	mime := o.types[e.Target]
	if mime == "" {
		reply.Property = 0
		xproto.SendEvent(d.c, false, e.Requestor, 0, string(reply.Bytes()))
		return
	}
	go func() {
		data, err := o.lazy(mime)
		d.post(func() {
			if err != nil || len(data)+64 > d.maxReq {
				reply.Property = 0
			} else {
				xproto.ChangeProperty(d.c, xproto.PropModeReplace, e.Requestor, prop, e.Target, 8, uint32(len(data)), data)
			}
			xproto.SendEvent(d.c, false, e.Requestor, 0, string(reply.Bytes()))
		})
	}()
}

// watchClipboard asks XFixes to tell of each new owner of the
// clipboard. Loop goroutine, before the loop starts.
func (d *Driver) watchClipboard() {
	if xfixes.Init(d.c) != nil {
		return
	}
	if _, err := xfixes.QueryVersion(d.c, 5, 0).Reply(); err != nil {
		return
	}
	if xfixes.SelectSelectionInputChecked(d.c, d.helper, d.atoms["CLIPBOARD"], xfixes.SelectionEventMaskSetSelectionOwner).Check() != nil {
		return
	}
	d.mu.Lock()
	d.xfixes = true
	d.mu.Unlock()
}

// WatchesClipboard implements platform.ClipboardWatcher: where the
// server has XFixes.
func (d *Driver) WatchesClipboard() bool {
	d.mu.Lock()
	defer d.mu.Unlock()
	return d.xfixes
}

// textTargets are the targets of text.
func (d *Driver) textTargets(b []byte) map[xproto.Atom][]byte {
	return map[xproto.Atom][]byte{d.atoms["UTF8_STRING"]: b, d.atoms["TEXT"]: b,
		d.atoms["text/plain;charset=utf-8"]: b, xproto.AtomString: b}
}

// WriteSecret implements platform.SecretClipboard: text marked for
// KDE's Klipper, which then keeps no copy.
func (c clipboard) WriteSecret(s string) error {
	sel, _ := c.names()
	return c.d.call(func() {
		data := c.d.textTargets([]byte(s))
		data[c.d.atoms["x-kde-passwordManagerHint"]] = []byte("secret")
		c.d.own(c.d.atoms[sel], data)
	})
}

// ReadFiles implements platform.FileClipboard: a URI list, or what
// GNOME's file manager copies.
func (c clipboard) ReadFiles() ([]string, error) {
	b, err := c.read("text/uri-list")
	if errors.Is(err, platform.ErrNoData) {
		if b, err = c.read("x-special/gnome-copied-files"); err == nil {
			_, rest, _ := strings.Cut(string(b), "\n") // copy or cut
			b = []byte(rest)
		}
	}
	if err != nil {
		return nil, err
	}
	_, paths := platform.URIPaths(b)
	if len(paths) == 0 {
		return nil, platform.ErrNoData
	}
	return paths, nil
}

// WriteFiles implements platform.FileClipboard: as a URI list, as GNOME
// copies files, and as text, a path a line.
func (c clipboard) WriteFiles(paths []string) error {
	list := platform.URIList(paths)
	gnome := "copy\n" + strings.TrimSuffix(strings.ReplaceAll(string(list), "\r\n", "\n"), "\n")
	sel, _ := c.names()
	return c.d.call(func() {
		data := c.d.textTargets([]byte(strings.Join(paths, "\n")))
		data[c.d.atoms["text/uri-list"]] = list
		data[c.d.atoms["x-special/gnome-copied-files"]] = []byte(gnome)
		c.d.own(c.d.atoms[sel], data)
	})
}

// WriteLazy implements platform.LazyClipboard: the data is asked for
// when another client asks, or this one reads. Text goes by the targets
// of text, files by GNOME's too.
func (c clipboard) WriteLazy(types []string, data func(string) ([]byte, error)) error {
	sel, _ := c.names()
	return c.d.call(func() {
		d := c.d
		o := clipOwner{lazy: data, types: map[xproto.Atom]string{}}
		for _, m := range types {
			switch m {
			case platform.MimeText:
				for t := range d.textTargets(nil) {
					o.types[t] = m
				}
			default:
				if a := d.atom(m); a != 0 {
					o.types[a] = m
				}
			}
		}
		d.ownAs(d.atoms[sel], o)
	})
}

// ReadText implements platform.Clipboard.
func (c clipboard) ReadText() (string, error) {
	b, err := c.read("UTF8_STRING")
	if errors.Is(err, platform.ErrNoData) {
		b, err = c.read("STRING") // Latin-1
		if err == nil {
			r := make([]rune, len(b))
			for i, x := range b {
				r[i] = rune(x)
			}
			return string(r), nil
		}
	}
	return string(b), err
}

// WriteText implements platform.Clipboard.
func (c clipboard) WriteText(s string) error {
	sel, _ := c.names()
	return c.d.call(func() {
		c.d.own(c.d.atoms[sel], c.d.textTargets([]byte(s)))
	})
}

// ReadImage implements platform.Clipboard: PNG.
func (c clipboard) ReadImage() (image.Image, error) {
	b, err := c.read("image/png")
	if err != nil {
		return nil, err
	}
	return png.Decode(bytes.NewReader(b))
}

// WriteImage implements platform.Clipboard, as PNG.
func (c clipboard) WriteImage(img image.Image) error {
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		return err
	}
	sel, _ := c.names()
	return c.d.call(func() { c.d.own(c.d.atoms[sel], map[xproto.Atom][]byte{c.d.atoms["image/png"]: buf.Bytes()}) })
}
