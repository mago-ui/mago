package cocoa

import (
	"bytes"
	"errors"
	"image"
	"image/png"
	"time"

	"github.com/ebitengine/purego/objc"
	"golang.org/x/image/tiff"

	"github.com/mago-ui/mago/internal/platform"
)

// clipboard is the general pasteboard.
type clipboard struct{ d *Driver }

func pasteboard() objc.ID { return class("NSPasteboard").Send(sel("generalPasteboard")) }

// ReadText implements platform.Clipboard.
func (c clipboard) ReadText() (string, error) {
	var s string
	var ok bool
	if err := c.d.call(func() {
		if str := pasteboard().Send(sel("stringForType:"), nsString(typeString)); str != 0 {
			s, ok = goString(str), true
		}
	}); err != nil {
		return "", err
	}
	if !ok {
		return "", platform.ErrNoData
	}
	return s, nil
}

// WriteText implements platform.Clipboard.
func (c clipboard) WriteText(s string) error {
	var ok bool
	if err := c.d.call(func() {
		pb := pasteboard()
		pb.Send(sel("clearContents"))
		ok = objc.Send[bool](pb, sel("setString:forType:"), nsString(s), nsString(typeString))
	}); err != nil {
		return err
	}
	if !ok {
		return errors.New("cocoa: the pasteboard did not take the text")
	}
	return nil
}

// ReadImage implements platform.Clipboard: PNG, or TIFF, which macOS
// applications put there most.
func (c clipboard) ReadImage() (image.Image, error) {
	var data []byte
	var tiffData bool
	if err := c.d.call(func() {
		pb := pasteboard()
		if d := pb.Send(sel("dataForType:"), nsString(typePNG)); d != 0 {
			data = goBytes(d)
		} else if d := pb.Send(sel("dataForType:"), nsString(typeTIFF)); d != 0 {
			data, tiffData = goBytes(d), true
		}
	}); err != nil {
		return nil, err
	}
	if data == nil {
		return nil, platform.ErrNoData
	}
	if tiffData {
		return tiff.Decode(bytes.NewReader(data))
	}
	return png.Decode(bytes.NewReader(data))
}

// WriteImage implements platform.Clipboard, as PNG.
func (c clipboard) WriteImage(img image.Image) error {
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		return err
	}
	var ok bool
	if err := c.d.call(func() {
		pb := pasteboard()
		pb.Send(sel("clearContents"))
		ok = objc.Send[bool](pb, sel("setData:forType:"), nsData(buf.Bytes()), nsString(typePNG))
	}); err != nil {
		return err
	}
	if !ok {
		return errors.New("cocoa: the pasteboard did not take the image")
	}
	return nil
}

// typeConcealed marks a secret for clipboard managers
// (nspasteboard.org).
const typeConcealed = "org.nspasteboard.ConcealedType"

// WriteSecret implements platform.SecretClipboard: text marked
// concealed, which clipboard managers then keep no copy of.
func (c clipboard) WriteSecret(s string) error {
	var ok bool
	if err := c.d.call(func() {
		pb := pasteboard()
		pb.Send(sel("clearContents"))
		ok = objc.Send[bool](pb, sel("setString:forType:"), nsString(s), nsString(typeString))
		pb.Send(sel("setData:forType:"), nsData(nil), nsString(typeConcealed))
	}); err != nil {
		return err
	}
	if !ok {
		return errors.New("cocoa: the pasteboard did not take the text")
	}
	return nil
}

// ReadFiles implements platform.FileClipboard: the file URLs, as Finder
// copies files.
func (c clipboard) ReadFiles() ([]string, error) {
	var paths []string
	if err := c.d.call(func() {
		opts := class("NSDictionary").Send(sel("dictionaryWithObject:forKey:"),
			class("NSNumber").Send(sel("numberWithBool:"), true), nsString("NSPasteboardURLReadingFileURLsOnlyKey"))
		if urls := pasteboard().Send(sel("readObjectsForClasses:options:"), nsArray(class("NSURL")), opts); urls != 0 {
			each(urls, func(u objc.ID) {
				if p := goString(u.Send(sel("path"))); p != "" {
					paths = append(paths, p)
				}
			})
		}
	}); err != nil {
		return nil, err
	}
	if len(paths) == 0 {
		return nil, platform.ErrNoData
	}
	return paths, nil
}

// WriteFiles implements platform.FileClipboard: file URLs, which Finder
// pastes as the files.
func (c clipboard) WriteFiles(paths []string) error {
	var ok bool
	if err := c.d.call(func() {
		urls := make([]objc.ID, len(paths))
		for i, p := range paths {
			urls[i] = class("NSURL").Send(sel("fileURLWithPath:"), nsString(p))
		}
		pb := pasteboard()
		pb.Send(sel("clearContents"))
		ok = objc.Send[bool](pb, sel("writeObjects:"), nsArray(urls...))
	}); err != nil {
		return err
	}
	if !ok {
		return errors.New("cocoa: the pasteboard did not take the files")
	}
	return nil
}

// WriteLazy implements platform.LazyClipboard through an item with a
// data provider: the pasteboard asks for a type when an application
// pastes it, or as this one quits. Text goes as a string; other MIME
// types go by their own names. Files cannot be promised this way, so
// MimeURIList is left out.
func (c clipboard) WriteLazy(types []string, data func(string) ([]byte, error)) error {
	var ok bool
	if err := c.d.call(func() {
		d := c.d
		if d.provider == 0 {
			d.provider = newObject("MagoPasteboardProvider")
		}
		d.lazy, d.lazyTypes = data, map[string]string{}
		var names []objc.ID
		for _, m := range types {
			t := m
			switch m {
			case platform.MimeText:
				t = typeString
			case platform.MimeURIList:
				continue
			}
			d.lazyTypes[t] = m
			names = append(names, nsString(t))
		}
		item := class("NSPasteboardItem").Send(sel("alloc")).Send(sel("init")).Send(sel("autorelease"))
		item.Send(sel("setDataProvider:forTypes:"), d.provider, nsArray(names...))
		pb := pasteboard()
		pb.Send(sel("clearContents"))
		ok = objc.Send[bool](pb, sel("writeObjects:"), nsArray(item))
	}); err != nil {
		return err
	}
	if !ok {
		return errors.New("cocoa: the pasteboard did not take the item")
	}
	return nil
}

// provide gives the data of a promised type. Main thread.
func (d *Driver) provide(item objc.ID, typ string) {
	m, ok := d.lazyTypes[typ]
	if !ok || d.lazy == nil {
		return
	}
	b, err := d.lazy(m)
	if err != nil {
		return
	}
	item.Send(sel("setData:forType:"), nsData(b), nsString(typ))
}

// watchPasteboard looks at the pasteboard's change count twice a second:
// macOS tells no one of changes. Until quit is closed.
func (d *Driver) watchPasteboard(quit <-chan struct{}) {
	var last int
	_ = d.call(func() { last = objc.Send[int](pasteboard(), sel("changeCount")) })
	t := time.NewTicker(500 * time.Millisecond)
	defer t.Stop()
	for {
		select {
		case <-quit:
			return
		case <-t.C:
		}
		var n int
		if d.call(func() { n = objc.Send[int](pasteboard(), sel("changeCount")) }) != nil {
			return
		}
		if n != last {
			last = n
			d.q.Push(platform.ClipboardEvent{})
		}
	}
}

// WatchesClipboard implements platform.ClipboardWatcher.
func (d *Driver) WatchesClipboard() bool { return true }
