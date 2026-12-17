package ui

import (
	"errors"
	"net/url"
	"slices"
	"strings"

	"github.com/mago-ui/mago/internal/platform"
	"github.com/mago-ui/mago/paint"
)

// DropAction is what a drop does with the data.
type DropAction = platform.DropAction

// Drop actions.
const (
	DropNone = platform.DropNone
	DropCopy = platform.DropCopy
	DropMove = platform.DropMove
)

// DropOffer describes data dragged over a DropTarget.
type DropOffer struct {
	// Files is set when the data holds files (a URI list), Text when it
	// holds text. Types are all the MIME types offered.
	Files, Text bool
	Types       []string
	// Actions are what the source allows.
	Actions DropAction
}

// Drop is data dropped on a DropTarget.
type Drop struct {
	// Paths are the local files dropped; URIs every URI of the list,
	// files too. Text is the text dropped, if any.
	Paths  []string
	URIs   []string
	Text   string
	Action DropAction
}

// DropTarget takes data dragged over it from other applications, and
// from this one through the system: files from a file manager, text from
// an editor.
//
// Accept says what a drop of the offer there would do, which the system
// shows at the pointer; nil accepts files and text, copying them.
// OnHover tells when an accepted drag comes over the target and when it
// leaves, to highlight it. OnDrop gets the data once it is read.
type DropTarget struct {
	Accept  func(DropOffer) DropAction
	OnHover func(over bool)
	OnDrop  func(Drop)
	Child   Node
}

// NewElement implements Node.
func (DropTarget) NewElement() Element { return &dropTargetElem{} }

type dropTargetElem struct {
	passThrough
	n     DropTarget
	hover bool
}

func (e *dropTargetElem) Update(cx *Ctx, n Node) {
	e.n = n.(DropTarget)
	cx.SetChildren(e.n.Child)
}

func (e *dropTargetElem) accept(o DropOffer) DropAction {
	if e.n.Accept != nil {
		return e.n.Accept(o) & o.Actions
	}
	switch {
	case !o.Files && !o.Text:
		return DropNone
	case o.Actions&DropCopy != 0:
		return DropCopy
	}
	return o.Actions & DropMove
}

func (e *dropTargetElem) setHover(on bool) {
	if e.hover != on {
		e.hover = on
		if e.n.OnHover != nil {
			e.n.OnHover(on)
		}
	}
}

// DragKind is what happened to a drag over the window.
type DragKind = platform.DragKind

// Drag kinds.
const (
	DragEnter = platform.DragEnter
	DragMove  = platform.DragMove
	DragLeave = platform.DragLeave
	DragDrop  = platform.DragDrop
)

// DragEvent is data dragged over the window, in window coordinates; the
// application loop gives it to Window.Drag.
type DragEvent struct {
	Kind    DragKind
	Pos     paint.Point
	Types   []string
	Actions DropAction
}

var textTypes = []string{platform.MimeText, "text/plain", "UTF8_STRING", "STRING", "TEXT"}

func offerOf(e DragEvent) DropOffer {
	o := DropOffer{Types: e.Types, Actions: e.Actions,
		Files: slices.Contains(e.Types, platform.MimeURIList),
		Text:  slices.ContainsFunc(e.Types, func(t string) bool { return slices.Contains(textTypes, t) })}
	if o.Actions == DropNone {
		o.Actions = DropCopy // a source that does not say
	}
	return o
}

// Drag routes data dragged over the window to the DropTarget under it
// and returns what a drop there would do. After a DragDrop with an
// action, the loop reads the data and hands it to Dropped.
func (w *Window) Drag(e DragEvent) DropAction {
	var t *Ctx
	if e.Kind != DragLeave {
		for c := w.hitAll(e.Pos.Mul(w.scale)); c != nil; c = c.parent {
			if _, ok := c.el.(*dropTargetElem); ok && c.mounted {
				t = c
				break
			}
		}
	}
	if old := w.dropOver; old != nil && old != t {
		old.el.(*dropTargetElem).setHover(false)
	}
	w.dropOver = t
	w.needBuild = true
	if t == nil {
		return DropNone
	}
	el := t.el.(*dropTargetElem)
	a := el.accept(offerOf(e))
	if e.Kind == DragDrop {
		el.setHover(false)
		w.dropOver = nil
		if a != DropNone {
			w.dropping, w.dropAction = t, a
		}
		return a
	}
	el.setHover(a != DropNone)
	return a
}

// Dropped gives the data of the last drop to its target.
func (w *Window) Dropped(d Drop) {
	t := w.dropping
	w.dropping = nil
	if t == nil || !t.mounted {
		return
	}
	d.Action = w.dropAction
	if f := t.el.(*dropTargetElem).n.OnDrop; f != nil {
		f(d)
		w.needBuild = true
	}
}

// ParseDrop makes a Drop of the data read: a URI list (RFC 2483) and
// text.
func ParseDrop(uriList []byte, text string) Drop {
	d := Drop{Text: text}
	for line := range strings.SplitSeq(string(uriList), "\n") {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		d.URIs = append(d.URIs, line)
		if u, err := url.Parse(line); err == nil && u.Scheme == "file" && (u.Host == "" || u.Host == "localhost") {
			p := u.Path
			if len(p) > 2 && p[0] == '/' && p[2] == ':' { // file:///C:/… on Windows
				p = p[1:]
			}
			d.Paths = append(d.Paths, p)
		}
	}
	return d
}

// DragData is data an element drags out to other applications.
type DragData struct {
	// Paths are files, sent as a URI list; Text is text. Without Text,
	// the paths are the text too.
	Paths []string
	Text  string
	// Actions are what the target may do; 0 means DropCopy.
	Actions DropAction
}

// URIList writes paths as a URI list.
func URIList(paths []string) []byte { return platform.URIList(paths) }

// StartDrag drags data out of the window with the pointer button held
// now: call it from a pointer event of a press the element took. The
// system takes the pointer, so the element gets no release. onEnd, if
// not nil, gets what the drop did, DropNone when it was canceled. It
// returns errors.ErrUnsupported where the system cannot drag out.
func (cx *Ctx) StartDrag(d DragData, onEnd func(DropAction)) error {
	start := cx.w.env.StartDrag
	if start == nil {
		return errors.ErrUnsupported
	}
	cx.ReleasePointer()
	return start(d, onEnd)
}
