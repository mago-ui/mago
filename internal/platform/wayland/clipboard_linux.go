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
	"strings"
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
		// Sent when the selection changes while the application has the
		// keyboard focus, and when it gets it.
		d.q.Push(platform.ClipboardEvent{})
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

// source is what the application put on a selection: data by MIME
// type, or data promised.
type source struct {
	data map[string][]byte
	lazy func(string) ([]byte, error)
	as   map[string]string // the MIME type of lazy data each offered type asks for
}

// offerData becomes the selection, answering requests for each MIME type.
func (c clipboard) offerData(data map[string][]byte) error {
	return c.offer(source{data: data})
}

// offer becomes the selection with the data of so.
func (c clipboard) offer(so source) error {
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
				so := d.sources[src]
				go func() { // the reader may be slow, the data too; never block the loop
					w := os.NewFile(uintptr(f), "clipboard")
					b := so.data[mime]
					if so.lazy != nil {
						if m, ok := so.as[mime]; ok {
							b, _ = so.lazy(m)
						}
					}
					_, _ = w.Write(b)
					_ = w.Close()
				}()
			case canceled: // another program took the selection
				_ = d.c.send(src, 1) // destroy
				delete(d.sources, src)
			}
		})
		_ = d.c.send(mgr, 0, src) // create_data_source, create_source
		for mime := range so.data {
			_ = d.c.send(src, 0, mime) // offer
		}
		for mime := range so.as {
			_ = d.c.send(src, 0, mime)
		}
		d.sources[src] = so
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
func (c clipboard) WriteText(s string) error { return c.offerData(textData(s)) }

func textData(s string) map[string][]byte {
	data := map[string][]byte{}
	for _, m := range textMimes {
		data[m] = []byte(s)
	}
	return data
}

const (
	uriListMime = "text/uri-list"
	gnomeFiles  = "x-special/gnome-copied-files"
	kdeSecret   = "x-kde-passwordManagerHint"
)

// WriteSecret implements platform.SecretClipboard: text marked for
// KDE's Klipper, which then keeps no copy.
func (c clipboard) WriteSecret(s string) error {
	data := textData(s)
	data[kdeSecret] = []byte("secret")
	return c.offerData(data)
}

// ReadFiles implements platform.FileClipboard: a URI list, or what
// GNOME's file manager copies.
func (c clipboard) ReadFiles() ([]string, error) {
	b, err := c.receive([]string{uriListMime})
	if errors.Is(err, platform.ErrNoData) {
		if b, err = c.receive([]string{gnomeFiles}); err == nil {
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
	data := textData(strings.Join(paths, "\n"))
	data[uriListMime] = list
	data[gnomeFiles] = []byte("copy\n" + strings.TrimSuffix(strings.ReplaceAll(string(list), "\r\n", "\n"), "\n"))
	return c.offerData(data)
}

// WriteLazy implements platform.LazyClipboard: the data is asked for
// when a program pastes it, this one too.
func (c clipboard) WriteLazy(types []string, data func(string) ([]byte, error)) error {
	so := source{lazy: data, as: map[string]string{}}
	for _, m := range types {
		if m == platform.MimeText {
			for _, t := range textMimes {
				so.as[t] = m
			}
			continue
		}
		so.as[m] = m
	}
	return c.offer(so)
}

// WatchesClipboard implements platform.ClipboardWatcher: the compositor
// tells of the selection while a window has the keyboard focus.
func (d *Driver) WatchesClipboard() bool {
	var ok bool
	_ = d.call(func() { ok = d.dataDevice != 0 })
	return ok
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
