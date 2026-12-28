package ui

// AutoFocus gives the keyboard focus to the first focusable element in
// Child when it appears: the password field of a login screen, the
// terminal of a new tab, the search field of a dialog. It does so once,
// and later builds leave the focus where the user put it. A new value of
// Again, which must be comparable, focuses again: after a wrong password,
// for one.
//
// Nothing inside that can take the focus yet is no error: it takes it as
// soon as something can.
type AutoFocus struct {
	Child Node
	Again any
}

// NewElement implements Node.
func (AutoFocus) NewElement() Element { return &autoFocusElem{} }

type autoFocusElem struct {
	PassThrough
	done  bool
	again any
}

func (e *autoFocusElem) Update(cx *Ctx, n Node) {
	a := n.(AutoFocus)
	cx.SetChildren(a.Child)
	if e.done && a.Again != e.again {
		e.done = false
	}
	e.again = a.Again
	if !e.done {
		e.done = cx.FocusFirst()
	}
}
