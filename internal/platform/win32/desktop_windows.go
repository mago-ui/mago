package win32

// The window's icon and fullscreen state, links and file dialogs.

import (
	"errors"
	"fmt"
	"image"
	"image/draw"
	"path/filepath"
	"strings"
	"unsafe"

	"golang.org/x/sys/windows"

	"github.com/mago-ui/mago/internal/platform"
)

var (
	shell32  = windows.NewLazySystemDLL("shell32.dll")
	comdlg32 = windows.NewLazySystemDLL("comdlg32.dll")
	ole32    = windows.NewLazySystemDLL("ole32.dll")

	procGetWindowLongPtrW   = user32.NewProc("GetWindowLongPtrW") // 64-bit only
	procSetWindowLongPtrW   = user32.NewProc("SetWindowLongPtrW")
	procGetWindowLongW      = user32.NewProc("GetWindowLongW")
	procSetWindowLongW      = user32.NewProc("SetWindowLongW")
	procGetWindowPlacement  = user32.NewProc("GetWindowPlacement")
	procSetWindowPlacement  = user32.NewProc("SetWindowPlacement")
	procMonitorFromWindow   = user32.NewProc("MonitorFromWindow")
	procGetMonitorInfoW     = user32.NewProc("GetMonitorInfoW")
	procSendMessageW        = user32.NewProc("SendMessageW")
	procCreateIconIndirect  = user32.NewProc("CreateIconIndirect")
	procDestroyIcon         = user32.NewProc("DestroyIcon")
	procCreateBitmap        = gdi32.NewProc("CreateBitmap")
	procDeleteObject        = gdi32.NewProc("DeleteObject")
	procShellExecuteW       = shell32.NewProc("ShellExecuteW")
	procSHBrowseForFolderW  = shell32.NewProc("SHBrowseForFolderW")
	procSHGetPathFromIDList = shell32.NewProc("SHGetPathFromIDListW")
	procGetOpenFileNameW    = comdlg32.NewProc("GetOpenFileNameW")
	procGetSaveFileNameW    = comdlg32.NewProc("GetSaveFileNameW")
	procCommDlgExtendedErr  = comdlg32.NewProc("CommDlgExtendedError")
	procCoInitializeEx      = ole32.NewProc("CoInitializeEx")
	procCoTaskMemFree       = ole32.NewProc("CoTaskMemFree")
)

const (
	gwlStyle              = ^uintptr(15) // GWL_STYLE, -16
	swpNoOwnerZOrder      = 0x0200
	swpFrameChanged       = 0x0020
	swpNoSize             = 0x0001
	monitorDefaultNearest = 2
	wmSetIcon             = 0x0080
	iconSmall, iconBig    = 0, 1
	swShowNormal          = 1

	ofnOverwritePrompt   = 0x00000002
	ofnNoChangeDir       = 0x00000008
	ofnAllowMultiSelect  = 0x00000200
	ofnPathMustExist     = 0x00000800
	ofnFileMustExist     = 0x00001000
	ofnExplorer          = 0x00080000
	bifReturnOnlyFSDirs  = 0x0001
	bifNewDialogStyle    = 0x0040
	coinitApartment      = 0x2
	maxDialogPathsBuffer = 64 << 10 // UTF-16 units for the chosen paths
)

type windowPlacement struct {
	length, flags, showCmd uint32
	minPos, maxPos         point
	normal                 rect
}

type monitorInfo struct {
	size          uint32
	monitor, work rect
	flags         uint32
}

type iconInfo struct {
	fIcon              int32
	xHotspot, yHotspot uint32
	hbmMask, hbmColor  uintptr
}

// openFileName is OPENFILENAMEW.
type openFileName struct {
	structSize    uint32
	owner         uintptr
	instance      uintptr
	filter        *uint16
	customFilter  *uint16
	maxCustFilter uint32
	filterIndex   uint32
	file          *uint16
	maxFile       uint32
	fileTitle     *uint16
	maxFileTitle  uint32
	initialDir    *uint16
	title         *uint16
	flags         uint32
	fileOffset    uint16
	fileExtension uint16
	defExt        *uint16
	custData      uintptr
	hook          uintptr
	templateName  *uint16
	reserved      uintptr
	reserved2     uint32
	flagsEx       uint32
}

// browseInfo is BROWSEINFOW.
type browseInfo struct {
	owner       uintptr
	root        uintptr
	displayName *uint16
	title       *uint16
	flags       uint32
	fn          uintptr
	lParam      uintptr
	image       int32
}

func windowLong(hwnd, index uintptr) uintptr {
	if procGetWindowLongPtrW.Find() == nil {
		r, _, _ := procGetWindowLongPtrW.Call(hwnd, index)
		return r
	}
	r, _, _ := procGetWindowLongW.Call(hwnd, index)
	return r
}

func setWindowLong(hwnd, index, v uintptr) {
	if procSetWindowLongPtrW.Find() == nil {
		procSetWindowLongPtrW.Call(hwnd, index, v)
		return
	}
	procSetWindowLongW.Call(hwnd, index, v)
}

// SetFullscreen implements platform.Fullscreener: the window loses its
// frame and covers the monitor it is on; leaving puts back the frame and
// the place it had.
func (w *Window) SetFullscreen(on bool) {
	w.d.post(func() {
		w.mu.Lock()
		was, closed := w.fullscreen, w.closed
		w.mu.Unlock()
		if closed || was == on {
			return
		}
		style := windowLong(w.hwnd, gwlStyle)
		if on {
			w.placement = windowPlacement{length: uint32(unsafe.Sizeof(windowPlacement{}))}
			procGetWindowPlacement.Call(w.hwnd, uintptr(unsafe.Pointer(&w.placement)))
			mi := monitorInfo{size: uint32(unsafe.Sizeof(monitorInfo{}))}
			mon, _, _ := procMonitorFromWindow.Call(w.hwnd, monitorDefaultNearest)
			if r, _, _ := procGetMonitorInfoW.Call(mon, uintptr(unsafe.Pointer(&mi))); r == 0 {
				return
			}
			w.mu.Lock()
			w.fullscreen = true
			w.mu.Unlock()
			setWindowLong(w.hwnd, gwlStyle, style&^wsOverlappedWindow)
			m := mi.monitor
			procSetWindowPos.Call(w.hwnd, 0, uintptr(m.left), uintptr(m.top), uintptr(m.right-m.left), uintptr(m.bottom-m.top),
				swpNoOwnerZOrder|swpFrameChanged)
		} else {
			w.mu.Lock()
			w.fullscreen = false
			w.mu.Unlock()
			setWindowLong(w.hwnd, gwlStyle, style|wsOverlappedWindow)
			procSetWindowPlacement.Call(w.hwnd, uintptr(unsafe.Pointer(&w.placement)))
			procSetWindowPos.Call(w.hwnd, 0, 0, 0, 0, 0, swpNoMove|swpNoSize|swpNoZOrder|swpNoOwnerZOrder|swpFrameChanged)
		}
		w.configure()
	})
}

// setIcon gives the window img as its title bar and taskbar icon. It
// runs on the window thread.
func (w *Window) setIcon(img image.Image) {
	b := img.Bounds()
	if b.Empty() {
		return
	}
	rgba := image.NewNRGBA(image.Rect(0, 0, b.Dx(), b.Dy()))
	draw.Draw(rgba, rgba.Bounds(), img, b.Min, draw.Src)
	bgra := make([]byte, len(rgba.Pix)) // a 32-bit bitmap: B, G, R, A, straight alpha
	for i := 0; i < len(bgra); i += 4 {
		bgra[i], bgra[i+1], bgra[i+2], bgra[i+3] = rgba.Pix[i+2], rgba.Pix[i+1], rgba.Pix[i], rgba.Pix[i+3]
	}
	wd, ht := uintptr(b.Dx()), uintptr(b.Dy())
	color, _, _ := procCreateBitmap.Call(wd, ht, 1, 32, uintptr(unsafe.Pointer(&bgra[0])))
	maskBits := make([]byte, ((b.Dx()+15)/16*2)*b.Dy()) // all 0: the alpha decides
	mask, _, _ := procCreateBitmap.Call(wd, ht, 1, 1, uintptr(unsafe.Pointer(&maskBits[0])))
	defer procDeleteObject.Call(color)
	defer procDeleteObject.Call(mask)
	if color == 0 || mask == 0 {
		return
	}
	ii := iconInfo{fIcon: 1, hbmMask: mask, hbmColor: color}
	icon, _, _ := procCreateIconIndirect.Call(uintptr(unsafe.Pointer(&ii)))
	if icon == 0 {
		return
	}
	procSendMessageW.Call(w.hwnd, wmSetIcon, iconBig, icon)
	procSendMessageW.Call(w.hwnd, wmSetIcon, iconSmall, icon)
	if w.icon != 0 {
		procDestroyIcon.Call(w.icon)
	}
	w.icon = icon
}

// OpenURI implements platform.URIOpener: the shell opens the link in the
// application registered for it.
func (d *Driver) OpenURI(uri string) error {
	verb, _ := windows.UTF16PtrFromString("open")
	u, err := windows.UTF16PtrFromString(uri)
	if err != nil {
		return err
	}
	r, _, _ := procShellExecuteW.Call(0, uintptr(unsafe.Pointer(verb)), uintptr(unsafe.Pointer(u)), 0, 0, swShowNormal)
	if r <= 32 {
		return fmt.Errorf("win32: ShellExecute %q: error %d", uri, r)
	}
	return nil
}

// dialogs are the system's common file dialogs, run on the window thread
// with the first window as owner, so they are modal to it.
type dialogs struct{ d *Driver }

// owner returns a window of the application, or 0.
func (d *Driver) owner() uintptr {
	d.mu.Lock()
	defer d.mu.Unlock()
	for _, w := range d.windows {
		return w.hwnd
	}
	return 0
}

// filterString is "Name\0*.a;*.b\0…\0\0".
func filterString(fs []platform.FileFilter) []uint16 {
	if len(fs) == 0 {
		return nil
	}
	var b strings.Builder
	for _, f := range fs {
		b.WriteString(f.Name)
		b.WriteByte(0)
		b.WriteString(strings.Join(f.Patterns, ";"))
		b.WriteByte(0)
	}
	b.WriteByte(0)
	return windows.StringToUTF16(b.String()) // and one more NUL
}

func utf16Ptr(s string) *uint16 {
	if s == "" {
		return nil
	}
	p, _ := windows.UTF16PtrFromString(s)
	return p
}

// splitPaths reads the buffer of a multiple choice: the folder, then the
// names, each ending in NUL; or one full path.
func splitPaths(buf []uint16) []string {
	var parts []string
	start := 0
	for i, c := range buf {
		if c != 0 {
			continue
		}
		if i == start {
			break
		}
		parts = append(parts, windows.UTF16ToString(buf[start:i]))
		start = i + 1
	}
	if len(parts) <= 1 {
		return parts
	}
	out := make([]string, 0, len(parts)-1)
	for _, name := range parts[1:] {
		out = append(out, filepath.Join(parts[0], name))
	}
	return out
}

// OpenFiles implements platform.Dialogs.
func (g dialogs) OpenFiles(o platform.OpenOptions) ([]string, error) {
	if o.Folders {
		return g.folder(o)
	}
	var paths []string
	var err error
	callErr := g.d.call(func() {
		buf := make([]uint16, maxDialogPathsBuffer)
		ofn := openFileName{structSize: uint32(unsafe.Sizeof(openFileName{})), owner: g.d.owner(),
			file: &buf[0], maxFile: uint32(len(buf)), initialDir: utf16Ptr(o.Dir), title: utf16Ptr(o.Title),
			flags: ofnExplorer | ofnFileMustExist | ofnPathMustExist | ofnNoChangeDir}
		if f := filterString(o.Filters); f != nil {
			ofn.filter, ofn.filterIndex = &f[0], 1
		}
		if o.Multiple {
			ofn.flags |= ofnAllowMultiSelect
		}
		if r, _, _ := procGetOpenFileNameW.Call(uintptr(unsafe.Pointer(&ofn))); r == 0 {
			err = dialogError()
			return
		}
		paths = splitPaths(buf)
	})
	if callErr != nil {
		return nil, callErr
	}
	return paths, err
}

// SaveFile implements platform.Dialogs.
func (g dialogs) SaveFile(o platform.SaveOptions) (string, error) {
	var path string
	var err error
	callErr := g.d.call(func() {
		buf := make([]uint16, maxDialogPathsBuffer)
		copy(buf, windows.StringToUTF16(o.Name))
		ofn := openFileName{structSize: uint32(unsafe.Sizeof(openFileName{})), owner: g.d.owner(),
			file: &buf[0], maxFile: uint32(len(buf)), initialDir: utf16Ptr(o.Dir), title: utf16Ptr(o.Title),
			flags: ofnExplorer | ofnOverwritePrompt | ofnPathMustExist | ofnNoChangeDir}
		if f := filterString(o.Filters); f != nil {
			ofn.filter, ofn.filterIndex = &f[0], 1
		}
		if r, _, _ := procGetSaveFileNameW.Call(uintptr(unsafe.Pointer(&ofn))); r == 0 {
			err = dialogError()
			return
		}
		path = windows.UTF16ToString(buf)
	})
	if callErr != nil {
		return "", callErr
	}
	return path, err
}

// dialogError is nil when the user canceled, else the dialog's error.
func dialogError() error {
	if code, _, _ := procCommDlgExtendedErr.Call(); code != 0 {
		return fmt.Errorf("win32: file dialog error %#x", code)
	}
	return nil
}

// folder chooses one folder.
func (g dialogs) folder(o platform.OpenOptions) ([]string, error) {
	var paths []string
	callErr := g.d.call(func() {
		procCoInitializeEx.Call(0, coinitApartment) // the new dialog style needs COM; S_FALSE if done
		name := make([]uint16, windows.MAX_PATH)
		bi := browseInfo{owner: g.d.owner(), displayName: &name[0], title: utf16Ptr(o.Title),
			flags: bifReturnOnlyFSDirs | bifNewDialogStyle}
		pidl, _, _ := procSHBrowseForFolderW.Call(uintptr(unsafe.Pointer(&bi)))
		if pidl == 0 {
			return // canceled
		}
		defer procCoTaskMemFree.Call(pidl)
		buf := make([]uint16, 32<<10)
		if r, _, _ := procSHGetPathFromIDList.Call(pidl, uintptr(unsafe.Pointer(&buf[0]))); r != 0 {
			paths = []string{windows.UTF16ToString(buf)}
		}
	})
	return paths, callErr
}

// Message implements platform.Dialogs: the application draws its own.
func (dialogs) Message(platform.MessageOptions) (int, error) { return -1, errors.ErrUnsupported }
