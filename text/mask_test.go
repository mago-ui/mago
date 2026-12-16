package text

import "testing"

func TestMask(t *testing.T) {
	e := &Editor{Fonts: testFonts(t), Params: Params{Style: Style{Size: 16}}, SingleLine: true, Mask: '•'}
	e.Insert("пароль 1")
	if e.Text() != "пароль 1" {
		t.Fatalf("text %q", e.Text())
	}
	l := e.Layout()
	if got := l.Text(); got != "••••••••" {
		t.Errorf("shown %q", got)
	}
	// The caret is after the 8th mark; a step left puts it before the
	// last character of the text, a byte offset into the real text.
	if x, _, _ := l.Caret(e.toShown(len(e.Text()))); x <= 0 {
		t.Errorf("caret at %g", x)
	}
	e.Move(MoveLeft, false)
	if _, c := e.Selection(); c != len("пароль ") {
		t.Errorf("after Left the caret is at %d", c)
	}
	// Word moves go to the ends: they would tell where the words are.
	e.Move(MoveWordLeft, false)
	if _, c := e.Selection(); c != 0 {
		t.Errorf("word left went to %d", c)
	}
	// Deleting works on characters of the text.
	e.Move(MoveTextEnd, false)
	e.Delete(MoveBackward)
	if e.Text() != "пароль " {
		t.Errorf("after Backspace %q", e.Text())
	}
	// A click lands on character offsets; a double click takes it all.
	w, _ := e.Layout().Size()
	e.Click(w*2/7, 5, 1, false)
	if _, c := e.Selection(); c != len("па") {
		t.Errorf("click at the 2nd mark put the caret at %d", c)
	}
	e.Click(10, 5, 2, false)
	if a, c := e.Selection(); a != 0 || c != len(e.Text()) {
		t.Errorf("double click selected %d..%d", a, c)
	}
	// No composition shows in a password.
	e.SetPreedit("ж", 1)
	if e.Layout().Text() != "•••••••" {
		t.Errorf("preedit shown: %q", e.Layout().Text())
	}
}
