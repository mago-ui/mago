package win32

import (
	"errors"
	"image"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"

	"github.com/mago-ui/mago/internal/platform"
)

// clipboard implements platform.Clipboard. Every call runs on the window
// thread with the message window as the clipboard owner.
type clipboard struct{ d *Driver }

var errClipboardBusy = errors.New("win32: the clipboard is held by another program")

// do opens the clipboard, runs fn and closes it. Another program may hold
// it for a moment, so opening is retried.
func (c clipboard) do(fn func() error) error {
	var err error
	if e := c.d.call(func() {
		opened := false
		for range clipboardOpenAttempts {
			if r, _, _ := procOpenClipboard.Call(c.d.msgHwnd); r != 0 {
				opened = true
				break
			}
			time.Sleep(clipboardOpenRetryInterval * time.Millisecond)
		}
		if !opened {
			err = errClipboardBusy
			return
		}
		defer procCloseClipboard.Call()
		err = fn()
	}); e != nil {
		return e
	}
	return err
}

// data copies the clipboard's data in format, or returns ErrNoData.
func data(format uintptr) ([]byte, error) {
	if r, _, _ := procIsClipboardFormatAvailable.Call(format); r == 0 {
		return nil, platform.ErrNoData
	}
	h, _, _ := procGetClipboardData.Call(format)
	if h == 0 {
		return nil, platform.ErrNoData
	}
	p, _, _ := procGlobalLock.Call(h)
	if p == 0 {
		return nil, platform.ErrNoData
	}
	defer procGlobalUnlock.Call(h)
	n, _, _ := procGlobalSize.Call(h)
	return append([]byte(nil), unsafe.Slice(*(**byte)(unsafe.Pointer(&p)), n)...), nil
}

// setData puts b on the emptied clipboard in format.
func setData(format uintptr, b []byte) error {
	if _, _, err := procEmptyClipboard.Call(); err != nil && !errors.Is(err, windows.ERROR_SUCCESS) {
		return err
	}
	h, _, err := procGlobalAlloc.Call(gmemMoveable, uintptr(len(b)))
	if h == 0 {
		return err
	}
	p, _, _ := procGlobalLock.Call(h)
	copy(unsafe.Slice(*(**byte)(unsafe.Pointer(&p)), len(b)), b)
	procGlobalUnlock.Call(h)
	if r, _, err := procSetClipboardData.Call(format, h); r == 0 {
		procGlobalFree.Call(h) // the clipboard did not take it
		return err
	}
	return nil
}

func (c clipboard) ReadText() (string, error) {
	var s string
	err := c.do(func() error {
		b, err := data(cfUnicodeText)
		if err != nil {
			return err
		}
		if len(b) >= 2 {
			s = windows.UTF16ToString(unsafe.Slice((*uint16)(unsafe.Pointer(&b[0])), len(b)/2))
		}
		return nil
	})
	return fromClipboardText(s), err
}

func (c clipboard) WriteText(s string) error {
	u, err := windows.UTF16FromString(toClipboardText(s))
	if err != nil {
		return err // s holds a NUL
	}
	return c.do(func() error {
		return setData(cfUnicodeText, unsafe.Slice((*byte)(unsafe.Pointer(&u[0])), len(u)*2))
	})
}

func (c clipboard) ReadImage() (image.Image, error) {
	var m image.Image
	err := c.do(func() error {
		b, err := data(cfDIBV5)
		if err != nil {
			if b, err = data(cfDIB); err != nil {
				return err
			}
		}
		m, err = decodeDIB(b)
		return err
	})
	return m, err
}

func (c clipboard) WriteImage(m image.Image) error {
	b := encodeDIBV5(m)
	return c.do(func() error { return setData(cfDIBV5, b) })
}
