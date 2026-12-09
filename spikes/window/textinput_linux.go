package main

// Wayland text-input-v3 (zwp_text_input_v3): the compositor's input method
// (fcitx5 or IBus on KWin, IBus on GNOME Shell) talks to the app through the
// compositor instead of D-Bus. The input method draws its own candidate
// window next to the cursor rectangle we report; the app draws the preedit.
//
// Events arrive in batches closed by done(serial); state is applied only on
// done, in the order the protocol prescribes: drop the old preedit, delete
// surrounding text, insert the commit string, set the new preedit.

import (
	"image"
	"math"
	"unicode/utf8"
)

// textInputTarget is the text field the protocol edits.
type textInputTarget interface {
	Commit(s string)
	SetPreedit(s string, cursor int) // cursor in runes
	DeleteAround(before, after int)  // byte counts around the caret
	CaretRect() image.Rectangle      // physical pixels
	Text() string
	SetStatus(s string)
}

type textInputV3 struct {
	send   func(op uint16, args ...any) error
	field  textInputTarget
	active bool   // between enter and leave
	serial uint32 // number of commit requests sent
	rect   image.Rectangle
	scale  float64

	pending tiPending
}

// tiPending collects one batch of events until done.
type tiPending struct {
	preedit       string
	begin, end    int32
	commit        string
	before, after uint32
	edited        bool // commit or delete in this batch
}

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

const (
	tiCauseInputMethod = 0
	tiCauseOther       = 1
)

// handle dispatches zwp_text_input_v3 events.
func (t *textInputV3) handle(op uint16, r *wlReader) {
	p := &t.pending
	switch op {
	case 0: // enter(surface)
		t.active = true
		eventf("text-input-v3: enter, enabling")
		t.send(tiEnable)
		t.sendState(tiCauseOther)
		t.send(tiSetContentType, uint32(0), uint32(0)) // hint none, purpose normal
		t.sendCursor(true)
		t.commit()
		t.field.SetStatus("text-input-v3: метод ввода композитора; раскладку переключает он сам (fcitx5: Ctrl+Space)")
	case 1: // leave(surface)
		t.active = false
		eventf("text-input-v3: leave, disabling")
		t.send(tiDisable)
		t.commit()
		t.field.SetPreedit("", 0)
	case 2: // preedit_string(text, cursor_begin, cursor_end)
		p.preedit, p.begin, p.end = r.string(), r.int(), r.int()
	case 3: // commit_string(text)
		p.commit = r.string()
		p.edited = true
	case 4: // delete_surrounding_text(before_length, after_length)
		p.before, p.after = r.uint(), r.uint()
		p.edited = true
	case 5: // done(serial)
		serial := r.uint()
		eventf("text-input-v3: done %d: preedit %q commit %q delete %d/%d", serial, p.preedit, p.commit, p.before, p.after)
		t.apply(serial)
	default:
		eventf("text-input-v3: unknown event %d", op)
	}
}

func (t *textInputV3) apply(serial uint32) {
	p := &t.pending
	t.field.SetPreedit("", 0)
	if p.before > 0 || p.after > 0 {
		t.field.DeleteAround(int(p.before), int(p.after))
		eventf("text-input-v3: delete %d before, %d after", p.before, p.after)
	}
	if p.commit != "" {
		t.field.Commit(p.commit)
		eventf("ime: commit %q", p.commit)
	}
	if p.preedit != "" {
		t.field.SetPreedit(p.preedit, preeditCursor(p.preedit, p.begin, p.end))
		eventf("text-input-v3: preedit %q cursor %d..%d", p.preedit, p.begin, p.end)
	}
	if serial != t.serial {
		// The batch answers an older state; the protocol still asks to
		// apply it, and the next commit brings both sides back in sync.
		eventf("text-input-v3: done serial %d, sent %d", serial, t.serial)
	}
	edited := p.edited
	t.pending = tiPending{}
	if edited && t.active {
		t.sendState(tiCauseInputMethod)
		t.commit()
	}
}

// preeditCursor converts the protocol's byte offsets to the caret in runes.
// begin..end is a highlighted range: Mozc sends an empty one (3..3), fcitx5
// Pinyin the whole syllable string (0..9) while the user types at its end,
// so the caret goes to end. -1 hides the cursor; the field then shows its
// caret after the preedit.
func preeditCursor(s string, begin, end int32) int {
	if begin < 0 || end < 0 || int(end) > len(s) {
		return utf8.RuneCountInString(s)
	}
	return utf8.RuneCountInString(s[:end])
}

// sendState reports the text around the caret. The field's caret is always
// at the end of its text. Requests are capped at 4 KiB on the wire, so only
// the tail is sent, cut on a rune boundary.
func (t *textInputV3) sendState(cause uint32) {
	s := t.field.Text()
	if len(s) > 1000 {
		cut := len(s) - 1000
		for cut < len(s) && !utf8.RuneStart(s[cut]) {
			cut++
		}
		s = s[cut:]
	}
	t.send(tiSetSurroundingText, s, len(s), len(s))
	t.send(tiSetTextChangeCause, uint32(cause))
}

// sendCursor reports the caret in surface-local logical coordinates.
// It returns whether a request was sent.
func (t *textInputV3) sendCursor(force bool) bool {
	px := t.field.CaretRect()
	s := t.scale
	if s <= 0 {
		s = 1
	}
	r := image.Rect(int(math.Floor(float64(px.Min.X)/s)), int(math.Floor(float64(px.Min.Y)/s)),
		int(math.Ceil(float64(px.Max.X)/s)), int(math.Ceil(float64(px.Max.Y)/s)))
	if r.Empty() || (!force && r == t.rect) {
		return false
	}
	t.rect = r
	t.send(tiSetCursorRectangle, r.Min.X, r.Min.Y, r.Dx(), r.Dy())
	return true
}

// frameDrawn is called after every frame: the caret may have moved.
func (t *textInputV3) frameDrawn(scale float64) {
	t.scale = scale
	if t.active && t.sendCursor(false) {
		t.commit()
	}
}

func (t *textInputV3) commit() {
	t.send(tiCommit)
	t.serial++
}
