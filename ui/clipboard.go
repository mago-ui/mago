package ui

import (
	"image"
	"slices"
	"strings"
	"sync"

	"github.com/mago-ui/mago/internal/platform"
)

// ErrNoData is what a clipboard returns when it holds nothing of the
// kind asked for.
var ErrNoData = platform.ErrNoData

// ImageClipboard is a Clipboard that holds images; the system's does.
// ReadImage returns ErrNoData when it holds none.
type ImageClipboard interface {
	ReadImage() (image.Image, error)
	WriteImage(image.Image) error
}

// FileClipboard is a Clipboard that holds lists of files, as file
// managers copy them: paths of local files. The system's does.
type FileClipboard = platform.FileClipboard

// SecretClipboard is a Clipboard that holds text the system's clipboard
// history and its sync between devices must not keep: a password. On
// Windows it is left out of the history and the cloud clipboard, on
// macOS marked concealed for clipboard managers, on KDE marked so for
// Klipper. WriteSecret is a way to write one to any Clipboard.
type SecretClipboard = platform.SecretClipboard

// LazyClipboard is a Clipboard that takes data promised rather than
// given: the application offers MIME types, and data gives the bytes of
// one only when something pastes it, on the UI goroutine or another. A
// file of a remote machine is fetched only when it is pasted. MIMEText
// and MIMEURIList are text and files as the system holds them; other
// types reach the applications that ask for them by name. The promise
// holds until something else is written to the clipboard, and, where
// the system asks the owner for the data (X11, Wayland, Windows), while
// the application runs. Clipboard managers read what they keep at once:
// promise large data in types of its own, which they do not take, and
// text only if it is cheap. macOS promises text and other types, not
// files.
type LazyClipboard = platform.LazyClipboard

// Types of LazyClipboard for text and files.
const (
	MIMEText    = platform.MimeText
	MIMEURIList = platform.MimeURIList
)

// WriteSecret writes text as a secret where the clipboard can mark it
// (SecretClipboard), and as plain text where it cannot.
func WriteSecret(c Clipboard, s string) error {
	if sc, ok := c.(SecretClipboard); ok {
		return sc.WriteSecret(s)
	}
	return c.WriteText(s)
}

// OnClipboard calls Do on the UI goroutine when the clipboard changes,
// while it is in the tree: another application or this one put
// something new on it. A remote desktop tells the remote end. The
// window builds again after.
//
// The systems say: Windows (clipboard format listeners), macOS (the
// pasteboard's change count, checked twice a second), X11 (XFixes) and
// Wayland (only while a window of the application has the keyboard
// focus, and when it gets it). Env.ClipboardWatched tells whether the
// system says.
type OnClipboard struct {
	Do    func()
	Child Node
}

// NewElement implements Node.
func (OnClipboard) NewElement() Element { return &onClipboardElem{} }

type onClipboardElem struct {
	PassThrough
	do func()
}

func (e *onClipboardElem) Update(cx *Ctx, n Node) {
	s := n.(OnClipboard)
	e.do = s.Do
	if !slices.Contains(cx.w.clipWatch, cx) {
		cx.w.clipWatch = append(cx.w.clipWatch, cx)
	}
	cx.SetChildren(s.Child)
}

// ClipboardChanged tells the window's OnClipboard nodes that the
// clipboard changed.
func (w *Window) ClipboardChanged() {
	for _, cx := range slices.Clone(w.clipWatch) {
		if e, ok := cx.el.(*onClipboardElem); ok && cx.mounted && e.do != nil {
			e.do()
		}
	}
	w.needBuild = true
}

// MemClipboard is a clipboard in memory, with all the kinds of data the
// system's holds: the clipboard of a window whose Env has none, as in
// tests. Like the system's it holds one thing at a time, and each write
// is heard by the OnClipboard nodes of the window, at the next frame.
type MemClipboard struct {
	mu     sync.Mutex
	text   *string
	img    image.Image
	files  []string
	secret bool
	types  []string
	lazy   func(string) ([]byte, error)
	// OnChange, if set, is called after each write. A window sets it.
	OnChange func()
}

func (c *MemClipboard) set(f func()) {
	c.mu.Lock()
	c.text, c.img, c.files, c.secret, c.types, c.lazy = nil, nil, nil, false, nil, nil
	f()
	ch := c.OnChange
	c.mu.Unlock()
	if ch != nil {
		ch()
	}
}

// ReadText implements Clipboard; files read as their paths, one a line.
func (c *MemClipboard) ReadText() (string, error) {
	c.mu.Lock()
	text, files, lazy, types := c.text, c.files, c.lazy, c.types
	c.mu.Unlock()
	switch {
	case text != nil:
		return *text, nil
	case files != nil:
		return strings.Join(files, "\n"), nil
	case lazy != nil && slices.Contains(types, MIMEText):
		b, err := lazy(MIMEText)
		return string(b), err
	}
	return "", ErrNoData
}

// WriteText implements Clipboard.
func (c *MemClipboard) WriteText(s string) error {
	c.set(func() { c.text = &s })
	return nil
}

// WriteSecret implements SecretClipboard.
func (c *MemClipboard) WriteSecret(s string) error {
	c.set(func() { c.text, c.secret = &s, true })
	return nil
}

// Secret reports whether the text was written as a secret.
func (c *MemClipboard) Secret() bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.secret
}

// ReadImage implements ImageClipboard.
func (c *MemClipboard) ReadImage() (image.Image, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.img == nil {
		return nil, ErrNoData
	}
	return c.img, nil
}

// WriteImage implements ImageClipboard.
func (c *MemClipboard) WriteImage(m image.Image) error {
	c.set(func() { c.img = m })
	return nil
}

// ReadFiles implements FileClipboard.
func (c *MemClipboard) ReadFiles() ([]string, error) {
	c.mu.Lock()
	files, lazy, types := c.files, c.lazy, c.types
	c.mu.Unlock()
	switch {
	case files != nil:
		return slices.Clone(files), nil
	case lazy != nil && slices.Contains(types, MIMEURIList):
		b, err := lazy(MIMEURIList)
		if err != nil {
			return nil, err
		}
		_, paths := platform.URIPaths(b)
		return paths, nil
	}
	return nil, ErrNoData
}

// WriteFiles implements FileClipboard.
func (c *MemClipboard) WriteFiles(paths []string) error {
	c.set(func() { c.files = slices.Clone(paths) })
	return nil
}

// WriteLazy implements LazyClipboard.
func (c *MemClipboard) WriteLazy(types []string, data func(string) ([]byte, error)) error {
	c.set(func() { c.types, c.lazy = slices.Clone(types), data })
	return nil
}

// Types returns the MIME types the clipboard holds.
func (c *MemClipboard) Types() []string {
	c.mu.Lock()
	defer c.mu.Unlock()
	switch {
	case c.lazy != nil:
		return slices.Clone(c.types)
	case c.text != nil:
		return []string{MIMEText}
	case c.files != nil:
		return []string{MIMEURIList, MIMEText}
	case c.img != nil:
		return []string{"image/png"}
	}
	return nil
}

// Read returns the data of a MIME type the clipboard holds, as another
// application would paste it: lazy data is asked for now.
func (c *MemClipboard) Read(mime string) ([]byte, error) {
	c.mu.Lock()
	lazy, types := c.lazy, c.types
	c.mu.Unlock()
	if lazy != nil && slices.Contains(types, mime) {
		return lazy(mime)
	}
	switch mime {
	case MIMEText:
		s, err := c.ReadText()
		return []byte(s), err
	case MIMEURIList:
		f, err := c.ReadFiles()
		if err != nil {
			return nil, err
		}
		return platform.URIList(f), nil
	}
	return nil, ErrNoData
}
