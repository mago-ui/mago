package terminal

import (
	"regexp"
	"testing"
)

func TestFind(t *testing.T) {
	term := New(10, 3)
	// The last "needle" is on a line of its own after a wide character
	// that wrapped.
	term.WriteString("abcdneedle\r\n\r\nx needle 中needle")
	ms := term.Find(regexp.MustCompile("needle"))
	s := term.Snapshot()
	if len(ms) != 3 {
		t.Fatalf("%d matches: %v", len(ms), ms)
	}
	// Line numbers count from the first line: the scrolled-away ones
	// keep theirs.
	if got := (Match{4, 0, 9, 0}); ms[0] != got {
		t.Errorf("first %v, want %v", ms[0], got)
	}
	if got := (Match{2, 2, 7, 2}); ms[1] != got {
		t.Errorf("second %v, want %v", ms[1], got)
	}
	if got := (Match{2, 3, 7, 3}); ms[2] != got {
		t.Errorf("after 中 %v, want %v (scrolled %d)", ms[2], got, s.Scrolled)
	}
	if l := term.Line(ms[0].Y0 - s.Scrolled); l.Cells[4].R != 'n' {
		t.Errorf("match line %q", l.Cells[4].Text())
	}
	// Empty matches are left out; the alternate screen is searched alone.
	if ms := term.Find(regexp.MustCompile("z*")); len(ms) != 0 {
		t.Errorf("empty matches %v", ms)
	}
	// A match across a wrapped line.
	term.WriteString("\r\n1234567ne")
	term.WriteString("edle")
	ms = term.Find(regexp.MustCompile("needle"))
	s = term.Snapshot()
	if m := ms[len(ms)-1]; m != (Match{7, s.Scrolled + 1, 2, s.Scrolled + 2}) {
		t.Errorf("across the wrap %v, scrolled %d", m, s.Scrolled)
	}
	term.WriteString("\x1b[?1049h\x1b[Hneedle")
	if ms := term.Find(regexp.MustCompile("needle")); len(ms) != 1 || ms[0].Y0 != s.Scrolled {
		t.Errorf("alternate screen %v", ms)
	}
}

func BenchmarkWrite(b *testing.B) {
	term := New(120, 40)
	line := []byte("\x1b[32mINFO\x1b[0m 2026-12-30 12:00:00 request handled in 12ms path=/api/v1/items status=200\r\n")
	b.SetBytes(int64(len(line)))
	for b.Loop() {
		term.Write(line)
	}
}
