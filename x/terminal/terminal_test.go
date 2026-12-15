package terminal

import (
	"strings"
	"testing"
)

// screen returns the screen's lines as text, trailing blanks dropped.
func screen(t *Terminal) []string {
	_, rows := t.Size()
	out := make([]string, rows)
	for y := range rows {
		var b strings.Builder
		for _, c := range t.Line(y).Cells {
			b.WriteString(c.Text())
		}
		out[y] = strings.TrimRight(b.String(), " ")
	}
	return out
}

func want(t *testing.T, term *Terminal, lines ...string) {
	t.Helper()
	got := screen(term)
	for i, w := range lines {
		if got[i] != w {
			t.Errorf("line %d: %q, want %q\nscreen: %q", i, got[i], w, got)
			return
		}
	}
}

func cursor(term *Terminal) (int, int) {
	s := term.Snapshot()
	return s.CursorX, s.CursorY
}

func TestPrintAndWrap(t *testing.T) {
	term := New(10, 3)
	term.WriteString("hello\r\nworld")
	want(t, term, "hello", "world")
	if x, y := cursor(term); x != 5 || y != 1 {
		t.Errorf("cursor %d,%d", x, y)
	}
	// The tenth character leaves the cursor on the last column with a
	// wrap pending; the next one wraps.
	term.WriteString("\r\n0123456789")
	if x, y := cursor(term); x != 9 || y != 2 {
		t.Errorf("pending wrap: cursor %d,%d", x, y)
	}
	term.WriteString("X")
	want(t, term, "world", "0123456789", "X")
	if !term.Line(1).Wrapped {
		t.Error("the wrapped line is not marked")
	}
	if term.Line(-1).Cells[0].R != 'h' {
		t.Errorf("history: %q", term.Line(-1).Cells[0].Text())
	}
	if got := term.Text(0, 1, 9, 2); got != "0123456789X" {
		t.Errorf("text across the wrap %q", got)
	}
}

func TestCursorAndErase(t *testing.T) {
	term := New(10, 4)
	term.WriteString("aaaaaaaaaa\r\nbbbbbbbbbb\r\ncccccccccc\r\ndddddddddd")
	term.WriteString("\x1b[2;3H\x1b[K")  // to row 2 col 3, erase to the end
	term.WriteString("\x1b[3;5H\x1b[1K") // erase to the start
	term.WriteString("\x1b[4;2H\x1b[3X") // erase 3
	term.WriteString("\x1b[1;1H\x1b[2@") // insert 2
	term.WriteString("\x1b[1;9H\x1b[P")  // delete 1
	want(t, term, "  aaaaaaa", "bb", "     ccccc", "d   dddddd")
	term.WriteString("\x1b[2;1H\x1b[M") // delete line 2
	want(t, term, "  aaaaaaa", "     ccccc", "d   dddddd", "")
	term.WriteString("\x1b[1;1H\x1b[L") // insert a line
	want(t, term, "", "  aaaaaaa", "     ccccc", "d   dddddd")
	if term.Line(-1).Cells != nil {
		t.Error("deleted lines went to the scrollback")
	}
	term.WriteString("\x1b[2J")
	want(t, term, "", "", "", "")
	term.WriteString("\x1b[5;5Hx\x1b[A\x1b[2Dy\x1b[10Cz")
	want(t, term, "", "", "   y     z", "    x")
}

func TestSGR(t *testing.T) {
	term := New(20, 2)
	term.WriteString("\x1b[1;31ma\x1b[38;5;200;48;2;1;2;3mb\x1b[0;4;3;7mc\x1b[38:2::10:20:30;4:0md\x1b[22;39;92me\x1b[m f")
	cells := term.Line(0).Cells
	if c := cells[0]; c.Attr != Bold || c.Fg != Indexed(1) {
		t.Errorf("a: %+v", c)
	}
	if c := cells[1]; c.Fg != Indexed(200) || c.Bg != RGB(1, 2, 3) || c.Attr != Bold {
		t.Errorf("b: %+v", c)
	}
	if c := cells[2]; c.Attr != Underline|Italic|Inverse || c.Fg != DefaultColor {
		t.Errorf("c: %+v", c)
	}
	if c := cells[3]; c.Fg != RGB(10, 20, 30) || c.Attr != Italic|Inverse {
		t.Errorf("d (colon forms): %+v", c)
	}
	if c := cells[4]; c.Fg != Indexed(10) {
		t.Errorf("e: %+v", c)
	}
	if c := cells[6]; c.Attr != 0 || c.Fg != 0 {
		t.Errorf("f: %+v", c)
	}
	// Erasing takes the background color.
	term.WriteString("\x1b[44m\x1b[K")
	if c := term.Line(0).Cells[15]; c.Bg != Indexed(4) {
		t.Errorf("erased cell %+v", c)
	}
}

func TestAltScreenAndRegion(t *testing.T) {
	term := New(10, 4)
	term.WriteString("one\r\ntwo\x1b[?1049h")
	want(t, term, "", "", "", "")
	term.WriteString("\x1b[2;3r\x1b[3;1Hx\ny") // a region of rows 2–3: x scrolls up
	want(t, term, "", "x", " y", "")
	if term.Line(-1).Cells != nil {
		t.Error("the alternate screen scrolled into the scrollback")
	}
	term.WriteString("\x1b[?1049l")
	want(t, term, "one", "two")
	if x, y := cursor(term); x != 3 || y != 1 {
		t.Errorf("cursor not restored: %d,%d", x, y)
	}
	if s := term.Snapshot(); s.AltScreen {
		t.Error("still on the alternate screen")
	}
}

func TestReplies(t *testing.T) {
	var got []string
	var title string
	term := New(20, 5)
	term.OnReply = func(b []byte) { got = append(got, string(b)) }
	term.OnTitle = func(s string) { title = s }
	term.WriteString("\x1b[3;7H\x1b[6n\x1b[5n\x1b[c\x1b]2;srv-01: ~\x07\x1b]0;второй\x1b\\")
	if len(got) != 3 || got[0] != "\x1b[3;7R" || got[1] != "\x1b[0n" || !strings.HasPrefix(got[2], "\x1b[?") {
		t.Errorf("replies %q", got)
	}
	if title != "второй" || term.Title() != "второй" {
		t.Errorf("title %q", title)
	}
}

func TestUnicode(t *testing.T) {
	term := New(6, 3)
	// UTF-8 split between writes, a wide character, a combining mark.
	b := []byte("я中é")
	term.Write(b[:1])
	term.Write(b[1:4])
	term.Write(b[4:])
	l := term.Line(0)
	if l.Cells[0].R != 'я' || l.Cells[1].R != '中' || l.Cells[1].Width != 2 || l.Cells[2].Width != 0 ||
		l.Cells[3].Text() != "é" {
		t.Errorf("cells %+v", l.Cells[:4])
	}
	// A wide character that does not fit wraps whole.
	term.WriteString("\r\n12345中")
	want(t, term, "я中e\u0301", "12345", "中")
	// DEC line drawing.
	term.WriteString("\x1b(0lqk\x1b(B")
	if got := screen(term)[2]; got != "中┌─┐" {
		t.Errorf("line drawing %q", got)
	}
}

func TestTabsAndModes(t *testing.T) {
	term := New(20, 2)
	term.WriteString("a\tb\x1b[3gc")
	if x, _ := cursor(term); x != 10 {
		t.Errorf("after tab %d", x)
	}
	term.WriteString("\x1b[?1h\x1b[?2004h\x1b[?1002h\x1b[?1006h\x1b[?25l\x1b[5 q")
	s := term.Snapshot()
	if !s.AppCursor || !s.BracketedPaste || s.Mouse != MouseDrag || !s.MouseSGR || s.CursorVisible || s.CursorShape != CursorBar {
		t.Errorf("modes %+v", s)
	}
	term.WriteString("\x1bc")
	if s := term.Snapshot(); s.AppCursor || s.Mouse != MouseOff || !s.CursorVisible {
		t.Errorf("after reset %+v", s)
	}
}

func TestResize(t *testing.T) {
	term := New(10, 4)
	term.WriteString("1\r\n2\r\n3\r\n4")
	term.Resize(6, 2) // the cursor on row 4 keeps its line
	want(t, term, "3", "4")
	if x, y := cursor(term); y != 1 || x != 1 {
		t.Errorf("cursor %d,%d", x, y)
	}
	if got := term.Text(0, -2, 5, -1); got != "1\n2" {
		t.Errorf("scrollback %q", got)
	}
	term.Resize(8, 3)
	want(t, term, "3", "4", "")
}
