package ui

// Edit is one step of an application's History: a change and how to take
// it back.
type Edit struct {
	// Label names the change for menus: «Отменить удаление».
	Label string
	// Undo takes the change back, Redo makes it again.
	Undo, Redo func()
}

// History is an application's undo stack, for changes outside text
// fields (a deleted row, a moved card): fields keep their own and take
// the undo keys while they have the focus. Use it from the UI goroutine.
//
//	h.Do(ui.Edit{Label: "Удаление", Redo: del, Undo: restore})
//	ui.Shortcuts{Keys: h.Shortcuts(), Child: page}
type History struct {
	// Limit is how many steps are kept; 0 means 1000.
	Limit      int
	undo, redo []Edit
}

// Do makes the change e.Redo and records it.
func (h *History) Do(e Edit) {
	if e.Redo != nil {
		e.Redo()
	}
	h.Push(e)
}

// Push records a change already made. It clears what was undone.
func (h *History) Push(e Edit) {
	limit := h.Limit
	if limit <= 0 {
		limit = 1000
	}
	h.undo = append(h.undo, e)
	if len(h.undo) > limit {
		h.undo = append(h.undo[:0], h.undo[len(h.undo)-limit:]...)
	}
	clear(h.redo)
	h.redo = h.redo[:0]
}

// Undo takes back the last change; it reports false when there is none.
func (h *History) Undo() bool {
	n := len(h.undo)
	if n == 0 {
		return false
	}
	e := h.undo[n-1]
	h.undo[n-1] = Edit{}
	h.undo = h.undo[:n-1]
	if e.Undo != nil {
		e.Undo()
	}
	h.redo = append(h.redo, e)
	return true
}

// Redo makes the last undone change again; it reports false when there is
// none.
func (h *History) Redo() bool {
	n := len(h.redo)
	if n == 0 {
		return false
	}
	e := h.redo[n-1]
	h.redo[n-1] = Edit{}
	h.redo = h.redo[:n-1]
	if e.Redo != nil {
		e.Redo()
	}
	h.undo = append(h.undo, e)
	return true
}

// CanUndo reports whether there is a step to undo; menus disable their
// items without one.
func (h *History) CanUndo() bool { return len(h.undo) > 0 }

// CanRedo reports whether there is a step to redo.
func (h *History) CanRedo() bool { return len(h.redo) > 0 }

// UndoLabel names the step Undo would take, "" if none.
func (h *History) UndoLabel() string {
	if n := len(h.undo); n > 0 {
		return h.undo[n-1].Label
	}
	return ""
}

// RedoLabel names the step Redo would take, "" if none.
func (h *History) RedoLabel() string {
	if n := len(h.redo); n > 0 {
		return h.redo[n-1].Label
	}
	return ""
}

// Clear forgets every step: after saving, on opening another document.
func (h *History) Clear() {
	clear(h.undo)
	clear(h.redo)
	h.undo, h.redo = h.undo[:0], h.redo[:0]
}

// Shortcuts are the platform's undo and redo keys for a window-wide
// ui.Shortcuts.
func (h *History) Shortcuts() []Shortcut {
	return []Shortcut{
		{Command: CommandUndo, Do: func() { h.Undo() }},
		{Command: CommandRedo, Do: func() { h.Redo() }},
	}
}
