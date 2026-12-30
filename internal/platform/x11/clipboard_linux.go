package x11

import (
	"bytes"
	"errors"
	"image"
	"image/png"
	"time"

	"github.com/jezek/xgb/xproto"

	"github.com/mago-ui/mago/internal/platform"
)

// clipOwner is what the application put on the clipboard, by target.
type clipOwner struct{ data map[xproto.Atom][]byte }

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
		if mine.data != nil && !d.owner(sel) {
			*mine = clipOwner{} // another client took it; its SelectionClear is on the way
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

// own puts data on a selection. Loop goroutine.
func (d *Driver) own(sel xproto.Atom, data map[xproto.Atom][]byte) {
	mine := d.owned(sel)
	*mine = clipOwner{data: data}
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
		b := []byte(s)
		c.d.own(c.d.atoms[sel], map[xproto.Atom][]byte{c.d.atoms["UTF8_STRING"]: b, c.d.atoms["TEXT"]: b,
			c.d.atoms["text/plain;charset=utf-8"]: b, xproto.AtomString: b})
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
