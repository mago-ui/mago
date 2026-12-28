package ui

// CloseGuard asks before the window closes, while it is in the tree: a
// program with work to lose (unsaved changes, open sessions) puts one
// around its content. When the user asks to close the window (its close
// button, Alt+F4, ⌘Q, the window's buttons in m3.TitleBar), Ask runs
// on the UI goroutine. True lets the window close; false keeps it open,
// typically after opening a dialog whose button then calls Env.Close.
// A nil Ask, or no CloseGuard, lets the window close.
//
// Reason is what Windows shows when the user ends the session while the
// guard asks: "Unsaved changes". The window then holds the shutdown up
// and gets the question too.
//
// A window whose display went away (the Wayland compositor or the X
// server ended) closes without asking. A window has one CloseGuard; the
// last one built counts.
type CloseGuard struct {
	Ask    func() bool
	Reason string
	Child  Node
}

// NewElement implements Node.
func (CloseGuard) NewElement() Element { return &closeGuardElem{} }

type closeGuardElem struct{ PassThrough }

func (e *closeGuardElem) Update(cx *Ctx, n Node) {
	g := n.(CloseGuard)
	cx.w.closeGuard, cx.w.guard = cx, g
	cx.SetChildren(g.Child)
}

// RequestClose asks the window's CloseGuard whether the window may close,
// as the system's close button does, and reports the answer; true when
// there is no guard. The caller closes the window on true.
func (w *Window) RequestClose() bool {
	if w.closeGuard == nil || !w.closeGuard.mounted || w.guard.Ask == nil {
		return true
	}
	ok := w.guard.Ask()
	w.needBuild = true // Ask may have opened a dialog
	return ok
}

// CloseGuarded reports whether a CloseGuard asks before the window
// closes, and its reason.
func (w *Window) CloseGuarded() (bool, string) {
	if w.closeGuard == nil || !w.closeGuard.mounted || w.guard.Ask == nil {
		return false, ""
	}
	return true, w.guard.Reason
}
