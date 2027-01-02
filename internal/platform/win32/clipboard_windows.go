package win32

import (
	"errors"
	"image"
	"strings"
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
	if err := emptyClipboard(); err != nil {
		return err
	}
	return putData(format, b)
}

func emptyClipboard() error {
	if _, _, err := procEmptyClipboard.Call(); err != nil && !errors.Is(err, windows.ERROR_SUCCESS) {
		return err
	}
	return nil
}

// putData adds b to the clipboard in format.
func putData(format uintptr, b []byte) error {
	h, _, err := procGlobalAlloc.Call(gmemMoveable, uintptr(max(len(b), 1)))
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
	b, err := utf16Text(s)
	if err != nil {
		return err
	}
	return c.do(func() error { return setData(cfUnicodeText, b) })
}

// utf16Text is text as CF_UNICODETEXT holds it.
func utf16Text(s string) ([]byte, error) {
	u, err := windows.UTF16FromString(toClipboardText(s))
	if err != nil {
		return nil, err // s holds a NUL
	}
	return unsafe.Slice((*byte)(unsafe.Pointer(&u[0])), len(u)*2), nil
}

// format returns the clipboard format registered under name, 0 if it
// cannot be.
func format(name string) uintptr {
	p, err := windows.UTF16PtrFromString(name)
	if err != nil {
		return 0
	}
	f, _, _ := procRegisterClipboardFormatW.Call(uintptr(unsafe.Pointer(p)))
	return f
}

// WriteSecret implements platform.SecretClipboard: text kept out of the
// clipboard history and the cloud clipboard, and marked for clipboard
// monitors to leave alone.
func (c clipboard) WriteSecret(s string) error {
	b, err := utf16Text(s)
	if err != nil {
		return err
	}
	no := []byte{0, 0, 0, 0} // a DWORD 0
	return c.do(func() error {
		if err := setData(cfUnicodeText, b); err != nil {
			return err
		}
		for name, v := range map[string][]byte{"ExcludeClipboardContentFromMonitorProcessing": no,
			"CanIncludeInClipboardHistory": no, "CanUploadToCloudClipboard": no} {
			if f := format(name); f != 0 {
				_ = putData(f, v)
			}
		}
		return nil
	})
}

// ReadFiles implements platform.FileClipboard: CF_HDROP, as Explorer
// copies files.
func (c clipboard) ReadFiles() ([]string, error) {
	var paths []string
	err := c.do(func() error {
		if r, _, _ := procIsClipboardFormatAvailable.Call(cfHDrop); r == 0 {
			return platform.ErrNoData
		}
		h, _, _ := procGetClipboardData.Call(cfHDrop)
		if h == 0 {
			return platform.ErrNoData
		}
		paths = hdropPaths(h)
		return nil
	})
	if err == nil && len(paths) == 0 {
		err = platform.ErrNoData
	}
	return paths, err
}

// WriteFiles implements platform.FileClipboard: as CF_HDROP, and as
// text, a path a line.
func (c clipboard) WriteFiles(paths []string) error {
	text, err := utf16Text(strings.Join(paths, "\n"))
	if err != nil {
		return err
	}
	drop := hdrop(paths)
	return c.do(func() error {
		if err := setData(cfHDrop, drop); err != nil {
			return err
		}
		return putData(cfUnicodeText, text)
	})
}

// lazyData is what WriteLazy promised: the format of each MIME type,
// and what gives the data. Window thread.
type lazyData struct {
	formats map[uintptr]string
	data    func(string) ([]byte, error)
}

// WriteLazy implements platform.LazyClipboard through delayed
// rendering: the clipboard holds the formats with no data, and Windows
// asks for one (WM_RENDERFORMAT) when a program pastes it, or for all
// as the application quits (WM_RENDERALLFORMATS). data runs on the
// window thread; the program pasting waits for it.
func (c clipboard) WriteLazy(types []string, data func(string) ([]byte, error)) error {
	return c.do(func() error {
		if err := emptyClipboard(); err != nil {
			return err
		}
		l := &lazyData{formats: map[uintptr]string{}, data: data}
		for _, m := range types {
			f := uintptr(0)
			switch m {
			case platform.MimeText:
				f = cfUnicodeText
			case platform.MimeURIList:
				f = cfHDrop
			default:
				f = format(m)
			}
			if f != 0 {
				l.formats[f] = m
				procSetClipboardData.Call(f, 0) // the data comes when asked for
			}
		}
		c.d.lazy = l
		return nil
	})
}

// render gives the data of a promised format. The clipboard is open:
// by the program pasting, or by renderAll. Window thread.
func (d *Driver) render(f uintptr) {
	l := d.lazy
	if l == nil {
		return
	}
	m, ok := l.formats[f]
	if !ok {
		return
	}
	b, err := l.data(m)
	if err != nil {
		return
	}
	switch f {
	case cfUnicodeText:
		if b, err = utf16Text(string(b)); err != nil {
			return
		}
	case cfHDrop:
		_, paths := platform.URIPaths(b)
		b = hdrop(paths)
	}
	_ = putData(f, b)
}

// clipboardMessage handles the message window's clipboard messages.
// Window thread.
func (d *Driver) clipboardMessage(msg uint32, wParam uintptr) bool {
	switch msg {
	case wmClipboardUpdate:
		d.q.Push(platform.ClipboardEvent{})
	case wmRenderFormat:
		d.render(wParam)
	case wmRenderAllFormats:
		// Quitting: the promises are kept now, if the clipboard is still
		// the application's.
		if r, _, _ := procOpenClipboard.Call(d.msgHwnd); r != 0 {
			if o, _, _ := procGetClipboardOwner.Call(); o == d.msgHwnd && d.lazy != nil {
				for f := range d.lazy.formats {
					d.render(f)
				}
			}
			procCloseClipboard.Call()
		}
	case wmDestroyClipboard:
		d.lazy = nil // another program emptied it
	default:
		return false
	}
	return true
}

// watchClipboard listens for changes of the clipboard at the message
// window. Window thread.
func (d *Driver) watchClipboard(hwnd uintptr) {
	if procAddClipboardFormatListener.Find() == nil {
		r, _, _ := procAddClipboardFormatListener.Call(hwnd)
		d.clipWatch.Store(r != 0)
	}
}

// WatchesClipboard implements platform.ClipboardWatcher.
func (d *Driver) WatchesClipboard() bool { return d.clipWatch.Load() }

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
