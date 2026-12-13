package text

import (
	"testing"

	"github.com/mago-ui/mago/paint"
)

func newEditor(t *testing.T, s string) *Editor {
	e := &Editor{Fonts: testFonts(t), Params: Params{Style: Style{Size: 16}}}
	e.SetText(s)
	return e
}

func typeText(e *Editor, s string) {
	for _, r := range s {
		e.Insert(string(r))
	}
}

func TestEditorTypingAndUndo(t *testing.T) {
	e := newEditor(t, "")
	typeText(e, "hello world")
	if e.Text() != "hello world" {
		t.Fatalf("text %q", e.Text())
	}
	// Undo goes word by word: " world", then "hello".
	e.Undo()
	if e.Text() != "hello" {
		t.Fatalf("after one undo %q", e.Text())
	}
	e.Undo()
	if e.Text() != "" || e.Undo() {
		t.Fatalf("after two undos %q", e.Text())
	}
	e.Redo()
	e.Redo()
	if e.Text() != "hello world" || e.Redo() {
		t.Fatalf("after redo %q", e.Text())
	}
	if _, c := e.Selection(); c != len("hello world") {
		t.Errorf("caret %d after redo", c)
	}
	// Typing after an undo drops the redo history.
	e.Undo()
	typeText(e, "!")
	if e.Redo() {
		t.Error("redo after new typing")
	}
}

func TestEditorDeleteByGrapheme(t *testing.T) {
	family := "👨‍👩‍👧‍👦"
	e := newEditor(t, "a"+family+"éb")
	e.Delete(MoveBackward) // b
	e.Delete(MoveBackward) // e + combining acute, one grapheme
	if e.Text() != "a"+family {
		t.Fatalf("text %q", e.Text())
	}
	e.Delete(MoveBackward) // the whole family
	if e.Text() != "a" {
		t.Fatalf("text %q", e.Text())
	}
	// Backspaces join into one undo step.
	e.Undo()
	if e.Text() != "a"+family+"éb" {
		t.Fatalf("undo %q", e.Text())
	}
	// Delete forward from the start.
	e.SetSelection(0, 0)
	e.Delete(MoveForward)
	if e.Text() != family+"éb" {
		t.Errorf("delete forward %q", e.Text())
	}
}

func TestEditorWords(t *testing.T) {
	e := newEditor(t, "one two three")
	e.Delete(MoveWordBackward)
	if e.Text() != "one two " {
		t.Fatalf("%q", e.Text())
	}
	e.Move(MoveTextStart, false)
	e.Move(MoveWordRight, false)
	if _, c := e.Selection(); c != 3 {
		t.Errorf("word right (end) = %d", c)
	}
	e.WordStarts = true
	e.Move(MoveWordRight, false)
	if _, c := e.Selection(); c != 4 {
		t.Errorf("word right (Windows, start) = %d", c)
	}
	e.Move(MoveWordLeft, true)
	if a, c := e.Selection(); a != 4 || c != 0 {
		t.Errorf("extend word left: %d..%d", a, c)
	}
}

func TestEditorSelectionCollapse(t *testing.T) {
	e := newEditor(t, "abcdef")
	e.SetSelection(1, 4)
	e.Move(MoveLeft, false)
	if a, c := e.Selection(); a != 1 || c != 1 {
		t.Errorf("Left collapses to the left edge: %d %d", a, c)
	}
	e.SetSelection(4, 1)
	e.Move(MoveRight, false)
	if a, c := e.Selection(); a != 4 || c != 4 {
		t.Errorf("Right collapses to the right edge: %d %d", a, c)
	}
	// Typing replaces a selection, as one undo step.
	e.SetSelection(1, 4)
	e.Insert("X")
	if e.Text() != "aXef" {
		t.Fatalf("%q", e.Text())
	}
	e.Undo()
	if e.Text() != "abcdef" {
		t.Fatalf("%q", e.Text())
	}
	if a, c := e.Selection(); a != 1 || c != 4 {
		t.Errorf("undo restores the selection: %d %d", a, c)
	}
	if s := e.Cut(); s != "bcd" || e.Text() != "aef" {
		t.Errorf("cut %q, left %q", s, e.Text())
	}
}

func TestEditorVerticalKeepsColumn(t *testing.T) {
	e := newEditor(t, "long line here\nab\nanother long line")
	e.SetSelection(10, 10)
	e.Move(MoveDown, false)
	_, c := e.Selection()
	if c != len("long line here\nab") {
		t.Fatalf("down onto a short line: %d", c)
	}
	e.Move(MoveDown, false)
	_, c = e.Selection()
	if c < len("long line here\nab\n")+8 {
		t.Errorf("down again lost the column: %d", c)
	}
	e.Move(MoveUp, false)
	e.Move(MoveUp, false)
	if _, c = e.Selection(); c != 10 {
		t.Errorf("back up: %d", c)
	}
}

func TestEditorClicks(t *testing.T) {
	e := newEditor(t, "first word\nsecond line")
	l := e.Layout()
	x, top, bot := l.Caret(8) // inside "word"
	e.Click(x, (top+bot)/2, 2, false)
	if e.Selected() != "word" {
		t.Errorf("double click selected %q", e.Selected())
	}
	e.Click(x, (top+bot)/2, 3, false)
	if e.Selected() != "first word" {
		t.Errorf("triple click selected %q", e.Selected())
	}
	e.Click(0, (top+bot)/2, 1, false)
	_, t2, b2 := l.Caret(len("first word\nsec"))
	x2, _, _ := l.Caret(len("first word\nsec"))
	e.Drag(x2, (t2+b2)/2)
	if e.Selected() != "first word\nsec" {
		t.Errorf("drag selected %q", e.Selected())
	}
}

func TestEditorSingleLine(t *testing.T) {
	e := newEditor(t, "")
	e.SingleLine = true
	e.Insert("a\nb\r\nc")
	if e.Text() != "a b c" {
		t.Errorf("%q", e.Text())
	}
}

func TestEditorPreedit(t *testing.T) {
	e := newEditor(t, "ab")
	e.SetSelection(1, 1)
	e.SetPreedit("にほ", len("に"))
	if e.Text() != "ab" || e.Layout().Text() != "aにほb" {
		t.Fatalf("text %q, shown %q", e.Text(), e.Layout().Text())
	}
	// The caret rectangle is inside the preedit, after "に".
	r := e.CaretRect(1)
	x, _, _ := e.Layout().Caret(1 + len("に"))
	if r.X0+0.5 != x {
		t.Errorf("caret rect %v, want x %v", r, x)
	}
	e.Commit("日本")
	if e.Text() != "a日本b" {
		t.Fatalf("after commit %q", e.Text())
	}
	if p, _ := e.Preedit(); p != "" {
		t.Error("preedit left after commit")
	}
	// A composition replaces the selection.
	e.SetSelection(0, 1)
	e.SetPreedit("x", 1)
	if e.Text() != "日本b" {
		t.Errorf("selection not replaced: %q", e.Text())
	}
	e.Commit("x")
	e.DeleteSurrounding(len("x"), 0)
	if e.Text() != "日本b" {
		t.Errorf("delete surrounding: %q", e.Text())
	}
}

func TestEditorSnapshot(t *testing.T) {
	e := newEditor(t, "Mago редактор: שלום עולם 123")
	e.Params.Width = 220
	e.SetSelection(5, 20)
	var l paint.List
	l.FillRect(paint.XYWH(0, 0, 240, 84), paint.Solid(paint.RGB(255, 255, 255)))
	colors := Colors{Text: paint.Solid(paint.Hex(0xFF1D1B20)), Selection: paint.Solid(paint.Hex(0xFFB3D4FF)),
		Caret: paint.Solid(paint.Hex(0xFF6750A4)), CaretWidth: 2}
	e.Draw(&l, paint.Pt(10, 8), colors, true)
	// A second editor with a preedit underline.
	f := newEditor(t, "IME: ")
	f.SetPreedit("こんにちは", len("こんにちは"))
	f.Draw(&l, paint.Pt(10, 56), colors, true)
	snapshot(t, "editor", render(&l, 240, 84))
}
