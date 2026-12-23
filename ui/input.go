package ui

import (
	"time"

	"github.com/mago-ui/mago/paint"
	"github.com/mago-ui/mago/text"
	"github.com/mago-ui/mago/ui/key"
)

// TextInput edits the string Value points to: the bare editable text,
// without a frame or label (m3.TextField adds those). It fills the width
// given; a single-line input scrolls sideways to keep the caret in view.
type TextInput struct {
	Value     *string
	Style     text.Style
	Multiline bool
	Kind      InputKind
	// Colors; a zero Color comes from DefaultText, the others from it.
	Color, SelectionColor, CaretColor paint.Color
	// OnChange runs after each change of the text by the user.
	OnChange func(string)
	// OnSubmit runs on Enter in a single-line input.
	OnSubmit func()
	// Disabled shows the text but takes no focus or input.
	Disabled bool
	// OnKey, if set, sees each key press first; returning true keeps it
	// from the input. A search field uses it to move through results
	// with the arrows.
	OnKey func(KeyEvent) bool
	// Reveal shows the text of a password (Kind InputPassword), which is
	// otherwise shown as dots.
	Reveal bool
}

// NewElement implements Node.
func (TextInput) NewElement() Element { return &inputElem{} }

type inputElem struct {
	n       TextInput
	ed      text.Editor
	scroll  float32       // sideways scroll of a single-line input
	fg      paint.Color   // the text color with defaults applied
	blinkAt time.Duration // the caret blink starts here
}

func (t *inputElem) Update(cx *Ctx, n Node) {
	t.n = n.(TextInput)
	env := cx.Env()
	t.ed.Fonts = env.Fonts
	d := DefaultTextOf(cx)
	t.ed.Params.Style = fillStyle(t.n.Style, d.Style)
	t.fg = orColor(t.n.Color, d.Color)
	t.ed.SingleLine = !t.n.Multiline
	t.ed.Mask = 0
	if t.n.Kind == InputPassword && !t.n.Reveal {
		t.ed.Mask = '•'
	}
	t.ed.WordStarts = env.Behavior.WordStarts
	if v := t.n.Value; v != nil && *v != t.ed.Text() {
		if p, _ := t.ed.Preedit(); p == "" {
			t.ed.SetText(*v)
		}
	}
	cx.SetFocusable(!t.n.Disabled)
	if t.n.Disabled {
		cx.SetCursor(CursorDefault)
	} else {
		cx.SetCursor(CursorText)
	}
}

// Semantics implements Semanticer: a text field with its text as value.
func (t *inputElem) Semantics(*Ctx) Semantics {
	return Semantics{Role: RoleTextField, Value: t.ed.Text(), Disabled: t.n.Disabled,
		Password: t.n.Kind == InputPassword, Multiline: t.n.Multiline}
}

func (t *inputElem) Layout(_ *Ctx, c Constraints) Size {
	if t.n.Multiline && c.Max.W < Inf {
		t.ed.Params.Width = c.Max.W
	} else {
		t.ed.Params.Width = 0
	}
	l := t.ed.Layout()
	w, h := l.Size()
	if c.Max.W < Inf {
		w = c.Max.W
	} else {
		w += 2 // room for the caret
	}
	if h == 0 {
		h = t.ed.Params.Size * 1.2
	}
	t.keepCaretVisible(w)
	return Size{w, h}
}

// keepCaretVisible scrolls a single-line input sideways.
func (t *inputElem) keepCaretVisible(width float32) {
	if t.n.Multiline {
		t.scroll = 0
		return
	}
	r := t.ed.CaretRect(2)
	tw, _ := t.ed.Layout().Size()
	switch {
	case r.X0 < t.scroll:
		t.scroll = r.X0
	case r.X1 > t.scroll+width:
		t.scroll = r.X1 - width
	}
	t.scroll = min(max(t.scroll, 0), max(tw+2-width, 0))
}

func (t *inputElem) Paint(cx *Ctx, l *paint.List) {
	env := cx.Env()
	fg := t.fg
	caret := orColor(t.n.CaretColor, paint.Hex(0x6750A4))
	sel := orColor(t.n.SelectionColor, caret.WithAlpha(0.3))
	show := false
	if cx.Focused() {
		show = true
		if blink := env.Behavior.CaretBlink; blink > 0 {
			half := blink / 2
			phase := (cx.Now() - t.blinkAt) % blink
			show = phase < half
			cx.RedrawAt(cx.Now() + half - phase%half)
		}
	}
	clip := !t.n.Multiline
	if clip {
		l.PushClipRect(paint.XYWH(-2, 0, cx.size.W+4, cx.size.H))
	}
	t.ed.Draw(l, paint.Pt(-t.scroll, 0), text.Colors{Text: paint.Solid(fg), Selection: paint.Solid(sel),
		Caret: paint.Solid(caret), CaretWidth: 2}, show)
	if clip {
		l.Pop()
	}
}

func (t *inputElem) TextInput(*Ctx) TextInputState {
	kind := t.n.Kind
	if kind == InputText && t.n.Multiline {
		kind = InputMultiline
	}
	a, b := t.ed.SelectionRange()
	return TextInputState{Kind: kind, Caret: t.ed.CaretRect(2).Offset(-t.scroll, 0),
		Surrounding: t.ed.Text(), Start: a, End: b}
}

func (t *inputElem) Event(cx *Ctx, e Event) bool {
	if t.n.Disabled {
		return false
	}
	before := t.ed.Text()
	handled := t.event(cx, e)
	if handled {
		t.blinkAt = cx.Now()
		cx.Relayout() // the text or the caret (and so the scroll) moved
	}
	if s := t.ed.Text(); s != before {
		if t.n.Value != nil {
			*t.n.Value = s
		}
		if t.n.OnChange != nil {
			t.n.OnChange(s)
		}
		cx.Changed()
	}
	return handled
}

func (t *inputElem) event(cx *Ctx, e Event) bool {
	ed := &t.ed
	switch e := e.(type) {
	case FocusEvent:
		if !e.Focused {
			ed.SetPreedit("", 0)
		}
		return true
	case PointerEvent:
		x, y := e.Pos.X+t.scroll, e.Pos.Y
		switch {
		case cx.Env().Behavior.IsContextClick(e):
			// The focus, and the caret unless the press is in the
			// selection, for a context menu around the input to act on;
			// the press goes on to it.
			cx.Focus()
			i := ed.Layout().IndexAt(x, y)
			if a, b := ed.SelectionRange(); i < a || i > b || a == b {
				ed.Click(x, y, 1, false)
			}
			cx.Relayout()
			return false
		case e.Kind == PointerPress && e.Button == ButtonLeft:
			cx.Focus()
			ed.Click(x, y, e.Clicks, e.Mods&key.ModShift != 0)
			return true
		case e.Kind == PointerMove && e.Buttons&ButtonLeft != 0:
			ed.Drag(x, y)
			return true
		case e.Kind == PointerRelease:
			return true
		}
	case KeyEvent:
		if e.Pressed && t.n.OnKey != nil && t.n.OnKey(e) {
			cx.Changed()
			return true
		}
		if e.Pressed {
			return t.key(cx, e)
		}
	case TextEvent:
		ed.Commit(e.Text)
		return true
	case PreeditEvent:
		ed.SetPreedit(e.Text, e.Caret)
		return true
	case DeleteSurroundingEvent:
		ed.DeleteSurrounding(e.Before, e.After)
		return true
	}
	return false
}

// key handles editing keys by the platform's rules.
func (t *inputElem) key(cx *Ctx, e KeyEvent) bool {
	ed := &t.ed
	b := &cx.Env().Behavior
	mac := b.OS == "darwin"
	shift := e.Mods&key.ModShift != 0
	mods := e.Mods &^ (key.ModShift | key.ModCapsLock | key.ModNumLock)
	plain, word, sc := mods == 0, mods == b.Word, mods == b.Shortcut
	move := func(m text.Movement) bool { ed.Move(m, shift); return true }
	switch e.Key {
	case key.Left, key.Right:
		left := e.Key == key.Left
		switch {
		case plain:
			return move(pick(left, text.MoveLeft, text.MoveRight))
		case word:
			return move(pick(left, text.MoveWordLeft, text.MoveWordRight))
		case mac && sc:
			return move(pick(left, text.MoveLineStart, text.MoveLineEnd))
		}
	case key.Up, key.Down:
		up := e.Key == key.Up
		switch {
		case plain && t.n.Multiline:
			return move(pick(up, text.MoveUp, text.MoveDown))
		case plain && mac, mac && sc:
			return move(pick(up, text.MoveTextStart, text.MoveTextEnd))
		}
	case key.Home, key.End:
		home := e.Key == key.Home
		switch {
		case plain && !mac:
			return move(pick(home, text.MoveLineStart, text.MoveLineEnd))
		case plain && mac, sc && !mac:
			return move(pick(home, text.MoveTextStart, text.MoveTextEnd))
		}
	case key.Backspace, key.Delete:
		back := e.Key == key.Backspace
		switch {
		case e.Key == key.Delete && shift && plain && !mac:
			return t.copy(cx, true)
		case plain:
			ed.Delete(pick(back, text.MoveBackward, text.MoveForward))
			return true
		case word:
			ed.Delete(pick(back, text.MoveWordBackward, text.MoveWordForward))
			return true
		case mac && sc:
			ed.Delete(pick(back, text.MoveLineStart, text.MoveLineEnd))
			return true
		}
	case key.Insert:
		switch {
		case mac:
		case sc:
			return t.copy(cx, false)
		case shift && plain:
			return t.paste(cx)
		}
	case key.Enter, key.NumpadEnter:
		if !plain {
			return false
		}
		if t.n.Multiline {
			ed.Insert("\n")
			return true
		}
		if t.n.OnSubmit != nil {
			t.n.OnSubmit()
			cx.Changed()
			return true
		}
		return false
	case key.Escape:
		if a, c := ed.Selection(); plain && a != c {
			ed.SetSelection(c, c)
			return true
		}
		return false
	}
	if !sc {
		return false
	}
	switch {
	case e.Is('a', key.A) && !shift:
		ed.SelectAll()
	case e.Is('c', key.C) && !shift:
		return t.copy(cx, false)
	case e.Is('x', key.X) && !shift:
		return t.copy(cx, true)
	case e.Is('v', key.V) && !shift:
		return t.paste(cx)
	case e.Is('z', key.Z):
		if shift {
			ed.Redo()
		} else {
			ed.Undo()
		}
	case e.Is('y', key.Y) && !shift && !mac:
		ed.Redo()
	default:
		return false
	}
	return true
}

func pick[T any](first bool, a, b T) T {
	if first {
		return a
	}
	return b
}

func (t *inputElem) copy(cx *Ctx, cut bool) bool {
	s := t.ed.Selected()
	if s == "" || t.n.Kind == InputPassword {
		return true
	}
	if cut {
		t.ed.Cut()
	}
	_ = cx.Env().Clipboard.WriteText(s)
	return true
}

func (t *inputElem) paste(cx *Ctx) bool {
	if s, err := cx.Env().Clipboard.ReadText(); err == nil && s != "" {
		t.ed.Insert(s)
	}
	return true
}
