package wayland

// The clipboard through wl_data_device: the compositor announces the
// selection as an offer with MIME types; reading asks the owner to write
// into a pipe. Writing makes a data source that answers such requests.

import (
	"bytes"
	"errors"
	"image"
	"image/png"
	"io"
	"os"
	"slices"
	"time"

	"golang.org/x/sys/unix"

	"github.com/mago-ui/mago/internal/platform"
)

type offer struct {
	id      uint32
	mimes   []string
	actions uint32 // drag and drop: what the source allows
}

var textMimes = []string{"text/plain;charset=utf-8", "UTF8_STRING", "text/plain", "TEXT", "STRING"}

const pngMime = "image/png"

// clipboardTimeout bounds waiting for another program to send its data.
const clipboardTimeout = 2 * time.Second

func (d *Driver) dataDeviceEvent(op uint16, r *reader) {
	switch op {
	case 0: // data_offer(id): a new offer, its MIME types follow
		o := &offer{id: r.uint()}
		d.offers[o.id] = o
		d.c.listen(o.id, d.c.versions[d.dataDevice], func(op uint16, r *reader) {
			switch op {
			case 0: // offer(mime_type)
				o.mimes = append(o.mimes, r.string())
			case 1: // source_actions(source_actions)
				o.actions = r.uint()
			}
		})
	case 1, 2, 3, 4: // enter, leave, motion, drop
		d.dndEvent(op, r)
	case 5: // selection(id or null)
		id := r.uint()
		if d.selection != nil && d.selection.id != id {
			d.dropOffer(d.selection)
		}
		d.selection = d.offers[id]
	}
}

func (d *Driver) dropOffer(o *offer) {
	_ = d.c.send(o.id, 2) // wl_data_offer.destroy
	delete(d.offers, o.id)
	if d.selection == o {
		d.selection = nil
	}
}

// primaryDeviceEvent is an event of zwp_primary_selection_device_v1:
// the primary selection, the text selected last, as offers like the
// clipboard's.
func (d *Driver) primaryDeviceEvent(op uint16, r *reader) {
	switch op {
	case 0: // data_offer(id)
		o := &offer{id: r.uint()}
		d.offers[o.id] = o
		d.c.listen(o.id, 1, func(op uint16, r *reader) {
			if op == 0 { // offer(mime_type)
				o.mimes = append(o.mimes, r.string())
			}
		})
	case 1: // selection(id or null)
		id := r.uint()
		if o := d.primarySel; o != nil && o.id != id {
			_ = d.c.send(o.id, 1) // zwp_primary_selection_offer_v1.destroy
			delete(d.offers, o.id)
		}
		d.primarySel = d.offers[id]
	}
}

// clipboard implements platform.Clipboard: the clipboard, or the
// primary selection.
type clipboard struct {
	d       *Driver
	primary bool
}

// receive asks the selection's owner for data in the first available MIME
// type of want and reads it.
func (c clipboard) receive(want []string) ([]byte, error) {
	d := c.d
	var rfd int
	var err error
	if e := d.call(func() {
		if d.dataDevice == 0 || c.primary && d.primaryDevice == 0 {
			err = errors.ErrUnsupported
			return
		}
		o, receive := d.selection, uint16(1) // wl_data_offer.receive
		if c.primary {
			o, receive = d.primarySel, 0 // zwp_primary_selection_offer_v1.receive
		}
		if o == nil {
			err = platform.ErrNoData
			return
		}
		i := slices.IndexFunc(want, func(m string) bool { return slices.Contains(o.mimes, m) })
		if i < 0 {
			err = platform.ErrNoData
			return
		}
		var p [2]int
		if err = unix.Pipe2(p[:], unix.O_CLOEXEC); err != nil {
			return
		}
		err = d.c.send(o.id, receive, want[i], fd(p[1])) // receive(mime_type, fd)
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
	_ = unix.SetNonblock(rfd, true) // so the read can time out
	f := os.NewFile(uintptr(rfd), "clipboard")
	defer func() { _ = f.Close() }()
	_ = f.SetReadDeadline(time.Now().Add(clipboardTimeout))
	return io.ReadAll(f)
}

// offerData becomes the selection, answering requests for each MIME type.
func (c clipboard) offerData(data map[string][]byte) error {
	d := c.d
	var err error
	if e := d.call(func() {
		if d.dataDevice == 0 || c.primary && d.primaryDevice == 0 {
			err = errors.ErrUnsupported
			return
		}
		// The events of wl_data_source, and of the primary selection's
		// source, which has no target event before them.
		send, canceled := uint16(1), uint16(2)
		mgr, version, device := d.ddMgr, d.c.versions[d.ddMgr], d.dataDevice
		if c.primary {
			send, canceled = 0, 1
			mgr, version, device = d.primaryMgr, 1, d.primaryDevice
		}
		var src uint32
		src = d.c.newObject(version, func(op uint16, r *reader) {
			switch op {
			case send: // send(mime_type, fd)
				mime, f := r.string(), d.c.takeFD()
				if f < 0 {
					return
				}
				b := d.sources[src][mime]
				go func() { // the reader may be slow; never block the loop
					w := os.NewFile(uintptr(f), "clipboard")
					_, _ = w.Write(b)
					_ = w.Close()
				}()
			case canceled: // another program took the selection
				_ = d.c.send(src, 1) // destroy
				delete(d.sources, src)
			}
		})
		_ = d.c.send(mgr, 0, src) // create_data_source, create_source
		for mime := range data {
			_ = d.c.send(src, 0, mime) // offer
		}
		d.sources[src] = data
		setSelection := uint16(1) // wl_data_device.set_selection
		if c.primary {
			setSelection = 0
		}
		err = d.c.send(device, setSelection, src, d.serial) // set_selection(source, serial)
	}); e != nil {
		return e
	}
	return err
}

// ReadText implements platform.Clipboard.
func (c clipboard) ReadText() (string, error) {
	b, err := c.receive(textMimes)
	return string(bytes.ToValidUTF8(b, []byte("�"))), err
}

// WriteText implements platform.Clipboard.
func (c clipboard) WriteText(s string) error {
	data := map[string][]byte{}
	for _, m := range textMimes {
		data[m] = []byte(s)
	}
	return c.offerData(data)
}

// ReadImage implements platform.Clipboard.
func (c clipboard) ReadImage() (image.Image, error) {
	b, err := c.receive([]string{pngMime})
	if err != nil {
		return nil, err
	}
	return png.Decode(bytes.NewReader(b))
}

// WriteImage implements platform.Clipboard.
func (c clipboard) WriteImage(m image.Image) error {
	var buf bytes.Buffer
	if err := png.Encode(&buf, m); err != nil {
		return err
	}
	return c.offerData(map[string][]byte{pngMime: buf.Bytes()})
}
