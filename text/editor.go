package text

import (
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/mago-ui/mago/paint"
)

// Editor is the model of an editable text: the text, the selection, the
// IME's preedit text and the undo history. It knows nothing of keys or
// platforms: the UI layer turns key presses, clicks and IME events into
// its methods (which keys mean what is platform behavior, step 5).
//
// Offsets are byte offsets into Text. The zero Editor is not usable: set
// Fonts. Change Params between calls freely; the layout follows.
type Editor struct {
	Fonts  *Fonts
	Params Params
	// SingleLine turns line breaks in inserted text into spaces.
	SingleLine bool
	// WordStarts makes word moves forward stop at the start of the next
	// word (Windows) instead of the end of the current one (macOS, Linux).
	WordStarts bool
	// Mask, if set, shows every character of the text as this one: a
	// password field. Word and line moves then go to the ends, a double
	// click selects everything, and no composition text is shown.
	Mask rune

	text          string
	anchor, caret int
	// goal is the x vertical moves keep; valid while hasGoal.
	goal    float32
	hasGoal bool

	preedit      string
	preeditCaret int // byte offset in preedit

	undo, redo []edit
	// merge allows the next edit to join the last undo step.
	merge bool

	layout    *Layout
	layoutFor string
	layoutP   Params
}

// edit is one undo step: at offset pos, del was replaced with ins.
type edit struct {
	pos      int
	del, ins string
	// Selection before and after.
	a0, c0, a1, c1 int
	kind           editKind
}

type editKind uint8

const (
	editOther editKind = iota
	editTyping
	editDeleting
)

// Movement is a caret movement.
type Movement uint8

// Movements. Left and Right are visual: in right-to-left text Left moves
// forward. Word movements stop at word boundaries in the visual direction.
const (
	MoveLeft Movement = iota
	MoveRight
	MoveWordLeft
	MoveWordRight
	MoveUp
	MoveDown
	MoveLineStart
	MoveLineEnd
	MoveTextStart
	MoveTextEnd
	// Logical movements, for deleting: the previous and next grapheme or
	// word, whatever the direction.
	MoveBackward
	MoveForward
	MoveWordBackward
	MoveWordForward
)

// Text returns the text.
func (e *Editor) Text() string { return e.text }

// SetText replaces the text, puts the caret at its end and clears the
// history.
func (e *Editor) SetText(s string) {
	e.text = e.clean(s)
	e.anchor, e.caret = len(e.text), len(e.text)
	e.preedit, e.undo, e.redo, e.hasGoal, e.merge = "", nil, nil, false, false
}

// Selection returns the anchor (where selecting began) and the caret.
// They are equal when nothing is selected.
func (e *Editor) Selection() (anchor, caret int) { return e.anchor, e.caret }

// SelectionRange returns the selection as start ≤ end.
func (e *Editor) SelectionRange() (start, end int) {
	return min(e.anchor, e.caret), max(e.anchor, e.caret)
}

// Selected returns the selected text.
func (e *Editor) Selected() string {
	a, b := e.SelectionRange()
	return e.text[a:b]
}

// SetSelection selects from anchor to caret, both moved to grapheme
// boundaries.
func (e *Editor) SetSelection(anchor, caret int) {
	e.endPreedit()
	if e.Mask != 0 {
		// Character boundaries of the text: the layout's are the marks'.
		clamp := func(i int) int {
			i = min(max(i, 0), len(e.text))
			for i > 0 && i < len(e.text) && !utf8.RuneStart(e.text[i]) {
				i--
			}
			return i
		}
		e.anchor, e.caret = clamp(anchor), clamp(caret)
	} else {
		l := e.Layout()
		e.anchor, e.caret = l.Clamp(anchor), l.Clamp(caret)
	}
	e.hasGoal, e.merge = false, false
}

// SelectAll selects the whole text.
func (e *Editor) SelectAll() { e.SetSelection(0, len(e.text)) }

// Layout returns the layout of the text as shown: with the preedit text
// at the caret.
func (e *Editor) Layout() *Layout {
	shown := e.shown()
	if e.layout == nil || e.layoutFor != shown || e.layoutP != e.Params {
		e.layout = e.Fonts.Layout(shown, e.Params)
		e.layoutFor, e.layoutP = shown, e.Params
	}
	return e.layout
}

func (e *Editor) shown() string {
	if e.Mask != 0 {
		return strings.Repeat(string(e.Mask), utf8.RuneCountInString(e.text))
	}
	if e.preedit == "" {
		return e.text
	}
	return e.text[:e.caret] + e.preedit + e.text[e.caret:]
}

// toShown maps a text offset to the shown text.
func (e *Editor) toShown(i int) int {
	if e.Mask != 0 {
		return utf8.RuneCountInString(e.text[:i]) * utf8.RuneLen(e.Mask)
	}
	if e.preedit != "" && i > e.caret {
		return i + len(e.preedit)
	}
	return i
}

// fromShown maps an offset in the shown text back to the text: the
// layout's hit tests and moves give shown offsets.
func (e *Editor) fromShown(j int) int {
	if e.Mask == 0 {
		return j
	}
	n := j / utf8.RuneLen(e.Mask) // the rune index
	i := 0
	for ; n > 0 && i < len(e.text); n-- {
		_, size := utf8.DecodeRuneInString(e.text[i:])
		i += size
	}
	return i
}

// Insert replaces the selection with s and puts the caret after it.
// Typing one character at a time joins into one undo step per word.
func (e *Editor) Insert(s string) {
	e.endPreedit()
	s = e.clean(s)
	a, b := e.SelectionRange()
	if s == "" && a == b {
		return
	}
	kind := editOther
	if a == b && utf8.RuneCountInString(s) == 1 {
		kind = editTyping
	}
	e.replace(a, b, s, kind)
}

// clean drops what the text may not hold: line breaks in a single-line
// editor become spaces, and invalid UTF-8 becomes U+FFFD.
func (e *Editor) clean(s string) string {
	s = strings.ToValidUTF8(s, "�")
	if e.SingleLine {
		s = strings.NewReplacer("\r\n", " ", "\n", " ", "\r", " ", "\u2028", " ", "\u2029", " ").Replace(s)
	}
	return s
}

// replace replaces text[a:b] with s, records the undo step and puts the
// caret after s.
func (e *Editor) replace(a, b int, s string, kind editKind) {
	ed := edit{pos: a, del: e.text[a:b], ins: s, a0: e.anchor, c0: e.caret, a1: a + len(s), c1: a + len(s), kind: kind}
	e.text = e.text[:a] + s + e.text[b:]
	e.anchor, e.caret = ed.a1, ed.c1
	e.hasGoal = false
	e.redo = e.redo[:0]
	if n := len(e.undo); n > 0 && e.merge && e.joins(&e.undo[n-1], &ed) {
		last := &e.undo[n-1]
		if kind == editTyping {
			last.ins += ed.ins
		} else { // deleting
			if ed.pos < last.pos { // backspace
				last.del = ed.del + last.del
				last.pos = ed.pos
			} else { // delete forward
				last.del += ed.del
			}
		}
		last.a1, last.c1 = ed.a1, ed.c1
	} else {
		e.undo = append(e.undo, ed)
		if len(e.undo) > 1000 {
			e.undo = append(e.undo[:0], e.undo[len(e.undo)-1000:]...)
		}
	}
	e.merge = kind != editOther
}

// joins reports whether ed continues last: more typing right after it
// within a word, or more deleting next to it.
func (e *Editor) joins(last, ed *edit) bool {
	if last.kind != ed.kind {
		return false
	}
	switch ed.kind {
	case editTyping:
		if ed.pos != last.pos+len(last.ins) || last.del != "" {
			return false
		}
		// A space after a non-space starts a new step: undo goes word by word.
		r, _ := utf8.DecodeRuneInString(ed.ins)
		p, _ := utf8.DecodeLastRuneInString(last.ins)
		return !unicode.IsSpace(r) || unicode.IsSpace(p)
	case editDeleting:
		return last.ins == "" && (ed.pos+len(ed.del) == last.pos || ed.pos == last.pos)
	}
	return false
}

// Delete deletes the selection, or, with nothing selected, the text
// between the caret and where m would move it.
func (e *Editor) Delete(m Movement) {
	e.endPreedit()
	a, b := e.SelectionRange()
	if a == b {
		t := e.target(m)
		a, b = min(e.caret, t), max(e.caret, t)
		if a == b {
			return
		}
		e.replace(a, b, "", editDeleting)
		return
	}
	e.replace(a, b, "", editOther)
}

// Move moves the caret; with extend the anchor stays, growing the
// selection. Without extend a selection collapses: Left and Right go to
// its visual edge, as in every editor.
func (e *Editor) Move(m Movement, extend bool) {
	e.endPreedit()
	if !extend && e.anchor != e.caret && (m == MoveLeft || m == MoveRight) {
		l := e.Layout()
		xa, _, _ := l.Caret(e.toShown(e.anchor))
		xc, _, _ := l.Caret(e.toShown(e.caret))
		pick := e.caret
		if (m == MoveLeft) == (xa < xc) {
			pick = e.anchor
		}
		if l.LineOf(e.toShown(e.anchor)) != l.LineOf(e.toShown(e.caret)) {
			// Across lines: logical order.
			a, b := e.SelectionRange()
			pick = b
			if (m == MoveLeft) != l.RTL() {
				pick = a
			}
		}
		e.anchor, e.caret = pick, pick
		e.hasGoal, e.merge = false, false
		return
	}
	keepGoal := m == MoveUp || m == MoveDown
	e.caret = e.target(m)
	if !extend {
		e.anchor = e.caret
	}
	if !keepGoal {
		e.hasGoal = false
	}
	e.merge = false
}

// target returns where movement m takes the caret.
func (e *Editor) target(m Movement) int {
	if e.Mask != 0 {
		return e.maskedTarget(m)
	}
	l := e.Layout()
	c := e.caret
	switch m {
	case MoveLeft:
		return l.Move(c, -1)
	case MoveRight:
		return l.Move(c, 1)
	case MoveWordLeft, MoveWordRight:
		forward := (m == MoveWordRight) != l.RTL()
		if forward {
			return e.wordForward(l, c)
		}
		return l.PrevWordStart(c)
	case MoveUp, MoveDown:
		if !e.hasGoal {
			e.goal, _, _ = l.Caret(c)
			e.hasGoal = true
		}
		d := 1
		if m == MoveUp {
			d = -1
		}
		return l.Vertical(c, d, e.goal)
	case MoveLineStart:
		return l.LineStart(c)
	case MoveLineEnd:
		return l.LineEnd(c)
	case MoveTextStart:
		return 0
	case MoveTextEnd:
		return len(e.text)
	case MoveBackward:
		return l.PrevGrapheme(c)
	case MoveForward:
		return l.NextGrapheme(c)
	case MoveWordBackward:
		return l.PrevWordStart(c)
	case MoveWordForward:
		return e.wordForward(l, c)
	}
	return c
}

// maskedTarget is target in a password: characters step one at a time
// (in the layout's direction for Left and Right), anything longer goes to
// an end, which tells nothing of the text's words.
func (e *Editor) maskedTarget(m Movement) int {
	l := e.Layout()
	c := e.toShown(e.caret)
	switch m {
	case MoveLeft:
		return e.fromShown(l.Move(c, -1))
	case MoveRight:
		return e.fromShown(l.Move(c, 1))
	case MoveBackward:
		return e.fromShown(l.PrevGrapheme(c))
	case MoveForward:
		return e.fromShown(l.NextGrapheme(c))
	case MoveWordLeft, MoveLineStart, MoveTextStart, MoveWordBackward, MoveUp:
		if m == MoveWordLeft && l.RTL() {
			return len(e.text)
		}
		return 0
	}
	if m == MoveWordRight && l.RTL() {
		return 0
	}
	return len(e.text)
}

func (e *Editor) wordForward(l *Layout, c int) int {
	if e.WordStarts {
		return l.NextWordStart(c)
	}
	return l.NextWordEnd(c)
}

// Undo undoes the last step; it reports false when there is none.
func (e *Editor) Undo() bool {
	e.endPreedit()
	n := len(e.undo)
	if n == 0 {
		return false
	}
	ed := e.undo[n-1]
	e.undo = e.undo[:n-1]
	e.text = e.text[:ed.pos] + ed.del + e.text[ed.pos+len(ed.ins):]
	e.anchor, e.caret = ed.a0, ed.c0
	e.redo = append(e.redo, ed)
	e.hasGoal, e.merge = false, false
	return true
}

// Redo redoes the last undone step; it reports false when there is none.
func (e *Editor) Redo() bool {
	e.endPreedit()
	n := len(e.redo)
	if n == 0 {
		return false
	}
	ed := e.redo[n-1]
	e.redo = e.redo[:n-1]
	e.text = e.text[:ed.pos] + ed.ins + e.text[ed.pos+len(ed.del):]
	e.anchor, e.caret = ed.a1, ed.c1
	e.undo = append(e.undo, ed)
	e.hasGoal, e.merge = false, false
	return true
}

// Cut deletes the selection and returns it.
func (e *Editor) Cut() string {
	s := e.Selected()
	if s != "" {
		a, b := e.SelectionRange()
		e.endPreedit()
		e.replace(a, b, "", editOther)
	}
	return s
}

// Click puts the caret at point (x, y) of the layout, or with extend
// moves the caret there keeping the anchor (Shift+click). clicks is 2 for
// a double click, which selects the word, and 3 for a triple click, which
// selects the paragraph.
func (e *Editor) Click(x, y float32, clicks int, extend bool) {
	e.endPreedit()
	l := e.Layout()
	i := e.fromShown(l.IndexAt(x, y))
	switch {
	case clicks >= 2 && e.Mask != 0:
		e.anchor, e.caret = 0, len(e.text) // a password has no words
	case clicks == 2:
		e.anchor, e.caret = l.WordAt(i)
	case clicks >= 3:
		e.anchor, e.caret = e.paragraph(i)
	case extend:
		e.caret = i
	default:
		e.anchor, e.caret = i, i
	}
	e.hasGoal, e.merge = false, false
}

// Drag moves the caret to (x, y) keeping the anchor: a drag after Click.
func (e *Editor) Drag(x, y float32) {
	e.endPreedit()
	e.caret = e.fromShown(e.Layout().IndexAt(x, y))
	e.hasGoal, e.merge = false, false
}

// paragraph returns the paragraph holding i, without its line break.
func (e *Editor) paragraph(i int) (int, int) {
	a := 0
	if k := strings.LastIndexAny(e.text[:i], "\n\r\u2029"); k >= 0 {
		_, n := utf8.DecodeRuneInString(e.text[k:])
		a = k + n
	}
	b := strings.IndexAny(e.text[i:], "\n\r\u2029")
	if b < 0 {
		return a, len(e.text)
	}
	return a, i + b
}

// SetPreedit shows an IME composition at the caret, replacing the
// selection; caret is a byte offset in s. An empty s ends it.
func (e *Editor) SetPreedit(s string, caret int) {
	if e.Mask != 0 {
		return // a password shows no composition
	}
	if e.preedit == "" && s != "" {
		if a, b := e.SelectionRange(); a != b {
			e.replace(a, b, "", editOther)
		}
	}
	e.preedit = e.clean(s)
	e.preeditCaret = min(max(caret, 0), len(e.preedit))
	e.merge = false
}

// Preedit returns the composition text and its caret.
func (e *Editor) Preedit() (string, int) { return e.preedit, e.preeditCaret }

// Commit inserts text from the IME, ending the composition.
func (e *Editor) Commit(s string) {
	e.preedit = ""
	e.Insert(s)
}

// DeleteSurrounding deletes before bytes before the caret and after bytes
// after it (text-input-v3, IMEs that rewrite the text around the caret).
func (e *Editor) DeleteSurrounding(before, after int) {
	e.endPreedit()
	a := max(e.caret-before, 0)
	b := min(e.caret+after, len(e.text))
	for a > 0 && !utf8.RuneStart(e.text[a]) {
		a--
	}
	for b < len(e.text) && !utf8.RuneStart(e.text[b]) {
		b++
	}
	if a < b {
		e.replace(a, b, "", editOther)
	}
}

// endPreedit drops a composition the IME did not commit.
func (e *Editor) endPreedit() { e.preedit = "" }

// CaretRect returns the caret rectangle in layout coordinates, with the
// given width: where to draw it and where IMEs put their candidate list.
func (e *Editor) CaretRect(width float32) paint.Rect {
	l := e.Layout()
	x, top, bot := l.Caret(e.toShown(e.caret) + e.preeditCaret)
	return paint.Rect{X0: x - width/2, Y0: top, X1: x + width/2, Y1: bot}
}

// Colors are what Draw paints an editor with.
type Colors struct {
	Text, Selection, Caret paint.Brush
	// CaretWidth defaults to 1.
	CaretWidth float32
}

// Draw records the editor with the layout's top left corner at at:
// selection, text, an underline under the preedit text and, when
// showCaret (the UI blinks it), the caret.
func (e *Editor) Draw(list *paint.List, at paint.Point, c Colors, showCaret bool) {
	l := e.Layout()
	list.PushTransform(paint.Translate(at.X, at.Y))
	if a, b := e.SelectionRange(); a != b && e.preedit == "" {
		for _, r := range l.Selection(e.toShown(a), e.toShown(b)) {
			list.FillRect(r, c.Selection)
		}
	}
	list.Pop()
	l.Draw(list, at, c.Text)
	list.PushTransform(paint.Translate(at.X, at.Y))
	if e.preedit != "" {
		p := e.caret
		th := max(e.Params.Size/14, 1)
		for _, r := range l.Selection(p, p+len(e.preedit)) {
			_, _, bot := l.Caret(p)
			y := min(bot-th, l.Lines()[l.LineOf(p)].Baseline+2*th)
			list.FillRect(paint.Rect{X0: r.X0, Y0: y, X1: r.X1, Y1: y + th}, c.Text)
		}
	}
	if showCaret {
		w := c.CaretWidth
		if w <= 0 {
			w = 1
		}
		list.FillRect(e.CaretRect(w), c.Caret)
	}
	list.Pop()
}
