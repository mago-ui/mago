package wayland

// Wayland text-input-v3: the compositor's input method (fcitx5 or IBus on
// KWin, IBus on GNOME Shell) talks to the application through the
// compositor. It draws its own candidate window next to the caret rectangle
// the window reports; the application draws the preedit (ADR 0006).

import (
	"github.com/mago-ui/mago/internal/platform"
)

// text-input-v3 requests.
const (
	tiDestroy = iota
	tiEnable
	tiDisable
	tiSetSurroundingText
	tiSetTextChangeCause
	tiSetContentType
	tiSetCursorRectangle
	tiCommit
)

// surroundingLimit keeps set_surrounding_text under the 4 KiB request
// size, with room for the header.
const surroundingLimit = 4000

const (
	causeInputMethod = 0
	causeOther       = 1
)

// textInput is the seat's zwp_text_input_v3. It follows keyboard focus;
// it is enabled while the focused window has a text field.
type textInput struct {
	d       *Driver
	id      uint32
	focus   *Window // between enter and leave
	enabled bool
	sent    platform.TextInputState // last state sent, valid while enabled
	rect    [4]int
	batch   tiBatch
	preedit string // shown now
	edited  bool   // the input method changed the text since the last state
}

func (t *textInput) handle(op uint16, r *reader) {
	switch op {
	case 0: // enter(surface)
		t.focus = t.d.windows[r.uint()]
		t.enabled = false
		if t.focus != nil {
			t.windowChanged(t.focus)
		}
	case 1: // leave(surface)
		if t.enabled {
			t.send(tiDisable)
			t.commit()
		}
		if t.focus != nil && t.preedit != "" {
			t.d.q.Push(platform.PreeditEvent{Window: t.focus})
		}
		t.focus, t.enabled, t.preedit, t.batch = nil, false, "", tiBatch{}
	case 2: // preedit_string(text, cursor_begin, cursor_end)
		t.batch.preedit, t.batch.begin, t.batch.end = r.string(), r.int(), r.int()
	case 3: // commit_string(text)
		t.batch.commit = r.string()
	case 4: // delete_surrounding_text(before_length, after_length)
		t.batch.before, t.batch.after = r.uint(), r.uint()
	case 5: // done(serial)
		// A done for an older commit still applies (the protocol says so);
		// the next state the application sends brings both sides in sync.
		b := t.batch
		t.batch = tiBatch{}
		if t.focus == nil {
			return
		}
		for _, e := range b.events(t.focus, t.preedit) {
			t.d.q.Push(e)
		}
		t.preedit = b.preedit
		if b.commit != "" || b.before > 0 || b.after > 0 {
			t.edited = true
		}
	}
}

func (t *textInput) send(op uint16, args ...any) { _ = t.d.c.send(t.id, op, args...) }

func (t *textInput) commit() { t.send(tiCommit) }

// windowChanged sends w's text field state if w has the focus: enable or
// disable the input method, surrounding text, field kind, caret.
func (t *textInput) windowChanged(w *Window) {
	if t.focus != w || w.closed {
		return
	}
	s := w.text
	if s == nil {
		if t.enabled {
			t.send(tiDisable)
			t.commit()
			t.enabled = false
		}
		return
	}
	first := !t.enabled
	if first {
		t.send(tiEnable)
		t.enabled = true
	}
	changed := false
	if first || s.Surrounding != t.sent.Surrounding || s.Selection != t.sent.Selection {
		text, cursor, anchor := trimSurrounding(s.Surrounding, s.Selection.Start, s.Selection.End, surroundingLimit)
		t.send(tiSetSurroundingText, text, cursor, anchor)
		cause := uint32(causeOther)
		if t.edited {
			cause = causeInputMethod
		}
		t.send(tiSetTextChangeCause, cause)
		t.edited = false
		changed = true
	}
	if first || s.Kind != t.sent.Kind {
		hint, purpose := contentType(s.Kind)
		t.send(tiSetContentType, hint, purpose)
		changed = true
	}
	r := logicalRect(s.Caret, w.scale())
	rect := [4]int{r.Min.X, r.Min.Y, r.Dx(), r.Dy()}
	if first || rect != t.rect {
		t.send(tiSetCursorRectangle, rect[0], rect[1], rect[2], rect[3])
		t.rect = rect
		changed = true
	}
	t.sent = *s
	if changed {
		t.commit()
	}
}

func (t *textInput) windowClosed(w *Window) {
	if t.focus == w {
		if t.enabled {
			t.send(tiDisable)
			t.commit()
		}
		t.focus, t.enabled, t.preedit = nil, false, ""
	}
}
