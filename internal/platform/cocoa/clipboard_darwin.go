package cocoa

import (
	"bytes"
	"errors"
	"image"
	"image/png"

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
