package platform

import (
	"net/url"
	"path/filepath"
	"strings"
)

// Dragger is a Window that takes part in drag and drop with other
// applications: data dragged over it arrives as DragEvents, and it can
// drag data out. Drivers that can do so implement it.
type Dragger interface {
	// AcceptDrop answers the last DragEnter or DragMove: the action a
	// drop there would do, DropNone for none. The system shows it at the
	// pointer.
	AcceptDrop(DropAction)
	// ReadDrop reads the dropped data in a MIME type of the DragDrop
	// event, from any goroutine; it may wait for the source. FinishDrop
	// ends the drop after the reads.
	ReadDrop(mime string) ([]byte, error)
	FinishDrop()
	// StartDrag drags data out, by MIME type, with the pointer button
	// held now: call it while the button is down. The window gets
	// DragEndEvent when the drag ends.
	StartDrag(data map[string][]byte, actions DropAction) error
}

// DropAction is what a drop does with the data, as bits.
type DropAction uint8

// Drop actions.
const (
	DropNone DropAction = 0
	DropCopy DropAction = 1
	DropMove DropAction = 2
)

// DragKind is what happened to a drag over a window.
type DragKind uint8

// Drag kinds.
const (
	DragEnter DragKind = iota
	DragMove
	DragLeave
	DragDrop
)

// DragEvent is data dragged over a window: entering it, moving, leaving
// or dropped. Types are the MIME types offered, Actions what the source
// allows. After DragDrop the window reads the data with ReadDrop.
type DragEvent struct {
	Window  Window
	Kind    DragKind
	X, Y    float32 // physical pixels
	Types   []string
	Actions DropAction
}

// DragEndEvent ends a drag the window started: Action is what the drop
// did, DropNone when it was canceled or refused.
type DragEndEvent struct {
	Window Window
	Action DropAction
}

// Standard MIME types of dragged data.
const (
	MimeURIList = "text/uri-list"
	MimeText    = "text/plain;charset=utf-8"
)

func (DragEvent) isEvent()    {}
func (DragEndEvent) isEvent() {}

// URIList writes paths as a URI list (RFC 2483) of file URIs; Windows
// paths become file:///C:/….
func URIList(paths []string) []byte {
	var b strings.Builder
	for _, p := range paths {
		p = strings.ReplaceAll(p, "\\", "/")
		if !strings.HasPrefix(p, "/") {
			p = "/" + p
		}
		b.WriteString((&url.URL{Scheme: "file", Path: p}).String())
		b.WriteString("\r\n")
	}
	return []byte(b.String())
}

// URIPaths reads a URI list (RFC 2483): its URIs, and the paths of the
// local files among them; file:///C:/… is C:\… on Windows.
func URIPaths(list []byte) (uris, paths []string) {
	for line := range strings.SplitSeq(string(list), "\n") {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		uris = append(uris, line)
		if u, err := url.Parse(line); err == nil && u.Scheme == "file" && (u.Host == "" || u.Host == "localhost") {
			p := u.Path
			if len(p) > 2 && p[0] == '/' && p[2] == ':' { // file:///C:/…
				p = p[1:]
			}
			paths = append(paths, filepath.FromSlash(p))
		}
	}
	return uris, paths
}
