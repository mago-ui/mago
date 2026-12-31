package terminal

import (
	"strings"
	"testing"
)

func TestReflow(t *testing.T) {
	term := New(10, 4)
	term.WriteString("$ echo abcdefghijklmnop\r\nabcdefghijklmnop\r\n$ ")
	want(t, term, "nop", "abcdefghij", "klmnop", "$")
	// Narrower: the long lines wrap again, the cursor keeps its row on
	// the screen, the lines above go to the scrollback, and nothing is
	// lost.
	term.Resize(6, 4)
	all := func() string {
		s := term.Snapshot()
		return term.Text(0, -s.HistoryLen, 1<<20, s.Rows-1)
	}
	if got := all(); got != "$ echo abcdefghijklmnop\nabcdefghijklmnop\n$" {
		t.Errorf("narrower %q", got)
	}
	want(t, term, "abcdef", "ghijkl", "mnop", "$")
	if x, y := cursor(term); x != 2 || y != 3 {
		t.Errorf("cursor %d,%d", x, y)
	}
	// Wider: the lines join again.
	term.Resize(30, 4)
	want(t, term, "$ echo abcdefghijklmnop", "abcdefghijklmnop", "$")
	if x, y := cursor(term); x != 2 || y != 2 {
		t.Errorf("wider: cursor %d,%d", x, y)
	}
	if term.Line(0).Wrapped || term.Snapshot().HistoryLen != 0 {
		t.Error("still wrapped")
	}
	// Typing goes on where it was.
	term.WriteString("ls")
	want(t, term, "$ echo abcdefghijklmnop", "abcdefghijklmnop", "$ ls")
}

func TestReflowCursorInLine(t *testing.T) {
	term := New(8, 3)
	// The cursor in the middle of a long line it wrapped.
	term.WriteString("0123456789AB\x1b[D\x1b[D")
	if x, y := cursor(term); x != 2 || y != 1 {
		t.Fatalf("cursor %d,%d", x, y)
	}
	term.Resize(5, 3)
	want(t, term, "56789", "AB")
	if x, y := cursor(term); x != 0 || y != 1 {
		t.Errorf("cursor %d,%d, want on A", x, y)
	}
	// A wrap pending at the end of a line stays one.
	term = New(4, 3)
	term.WriteString("abcd")
	term.Resize(6, 3)
	if x, y := cursor(term); x != 4 || y != 0 {
		t.Errorf("after the wrap pending: cursor %d,%d", x, y)
	}
	term.WriteString("e")
	want(t, term, "abcde")
}

func TestReflowWide(t *testing.T) {
	term := New(5, 3)
	// 中 does not fit after "abcd" and wraps, leaving a blank.
	term.WriteString("abcd中文\r\n")
	want(t, term, "abcd", "中文")
	term.Resize(6, 3)
	want(t, term, "abcd中", "文")
	term.Resize(3, 4)
	want(t, term, "d中", "文")
	if got := term.Text(0, -1, 1<<20, 1); got != "abcd中文" {
		t.Errorf("text %q", got)
	}
	for _, l := range []Line{term.Line(-1), term.Line(0), term.Line(1)} {
		for _, c := range l.Cells {
			if c.Width == 0 && c.R != 0 {
				t.Errorf("a broken wide character %+v", l.Cells)
			}
		}
	}
	// One column: wide characters cannot fit.
	term.Resize(1, 3)
	if s := term.Snapshot(); s.Cols != 1 {
		t.Errorf("%d columns", s.Cols)
	}
}

func TestReflowAltScreen(t *testing.T) {
	term := New(10, 3)
	term.WriteString("0123456789xyz\r\n$ ")
	term.WriteString("\x1b[?1049h\x1b[Hfull screen")
	term.Resize(5, 3)
	// The alternate screen is cut; the main screen wraps again under it.
	if got := screen(term)[0]; got != "full" {
		t.Errorf("alternate %q", got)
	}
	term.WriteString("\x1b[?1049l")
	if x, y := cursor(term); x != 2 || y != 2 {
		t.Errorf("main cursor %d,%d", x, y)
	}
	s := term.Snapshot()
	if got := term.Text(0, -s.HistoryLen, 1<<20, s.Rows-1); got != "0123456789xyz\n$" {
		t.Errorf("main %q", got)
	}
}

func TestReflowHistory(t *testing.T) {
	term := New(20, 3)
	term.MaxHistory = 10
	for range 20 {
		term.WriteString(strings.Repeat("x", 20) + "\r\n")
	}
	s := term.Snapshot()
	first := s.Scrolled - s.HistoryLen
	term.Resize(10, 3)
	s = term.Snapshot()
	if s.HistoryLen > 10 {
		t.Errorf("%d lines kept", s.HistoryLen)
	}
	if f := s.Scrolled - s.HistoryLen; f < first {
		t.Errorf("first line %d, was %d", f, first)
	}
}
