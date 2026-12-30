package terminal

import (
	"encoding/base64"
	"fmt"
	"testing"
	"time"
	"unsafe"

	"github.com/mago-ui/mago/paint"
)

func TestCellSize(t *testing.T) {
	// The scrollback holds a few hundred thousand of them.
	if s := unsafe.Sizeof(Cell{}); s > 32 {
		t.Errorf("a cell takes %d bytes", s)
	}
}

// replies returns a terminal and what it answers.
func replies() (*Terminal, *[]string) {
	term := New(20, 5)
	var got []string
	term.OnReply = func(b []byte) { got = append(got, string(b)) }
	return term, &got
}

func TestSyncOutput(t *testing.T) {
	term, got := replies()
	now := time.Unix(0, 0)
	term.now = func() time.Time { return now }
	term.WriteString("old")
	term.WriteString("\x1b[?2026$p")
	if (*got)[0] != "\x1b[?2026;2$y" {
		t.Errorf("DECRQM before %q", (*got)[0])
	}
	term.WriteString("\x1b[?2026h\x1b[2J\x1b[Hnew\r\n")
	term.WriteString("\x1b[?2026$p")
	if (*got)[1] != "\x1b[?2026;1$y" {
		t.Errorf("DECRQM during %q", (*got)[1])
	}
	// Readers see the screen as it was until it ends.
	want(t, term, "old")
	if s := term.Snapshot(); s.CursorX != 3 || s.CursorY != 0 {
		t.Errorf("held cursor %d,%d", s.CursorX, s.CursorY)
	}
	term.WriteString("\x1b[?2026l")
	want(t, term, "new")
	// It does not hold the screen for longer than a second.
	term.WriteString("\x1b[?2026hlate")
	want(t, term, "new")
	now = now.Add(syncTimeout)
	want(t, term, "new", "late")
	if term.Snapshot().CursorX != 4 {
		t.Error("the cursor still held")
	}
	// An unknown mode.
	term.WriteString("\x1b[?9999$p")
	if g := (*got)[len(*got)-1]; g != "\x1b[?9999;0$y" {
		t.Errorf("unknown mode %q", g)
	}
}

func TestColorQueries(t *testing.T) {
	term, got := replies()
	term.SetColors(paint.Hex(0x102030), paint.Hex(0xFFFFFF), paint.Hex(0x0080FF))
	term.WriteString("\x1b]11;?\x07\x1b]10;?\x1b\\\x1b]12;?\x07\x1b]10;#000000\x07")
	wantGot := []string{"\x1b]11;rgb:ffff/ffff/ffff\a", "\x1b]10;rgb:1010/2020/3030\x1b\\", "\x1b]12;rgb:0000/8080/ffff\a"}
	if len(*got) != len(wantGot) {
		t.Fatalf("replies %q", *got)
	}
	for i, w := range wantGot {
		if (*got)[i] != w {
			t.Errorf("reply %d %q, want %q", i, (*got)[i], w)
		}
	}
}

func TestClipboardWrite(t *testing.T) {
	term := New(20, 5)
	copyText := "\x1b]52;c;" + base64.StdEncoding.EncodeToString([]byte("секрет\n")) + "\x07"
	// Off by default.
	term.WriteString(copyText)
	var clips []string
	term.OnClipboard = func(s string) { clips = append(clips, s) }
	term.WriteString(copyText)
	// Reading is never answered; bad base64 is dropped.
	term.WriteString("\x1b]52;c;?\x07\x1b]52;c;!!!\x07")
	if len(clips) != 1 || clips[0] != "секрет\n" {
		t.Errorf("clipboard %q", clips)
	}
	// A long text fits.
	long := make([]byte, 300<<10)
	for i := range long {
		long[i] = 'a' + byte(i%26)
	}
	term.WriteString("\x1b]52;c;" + base64.StdEncoding.EncodeToString(long) + "\x1b\\")
	if len(clips) != 2 || clips[1] != string(long) {
		t.Errorf("long text: %d copies", len(clips))
	}
}

func TestHyperlinks(t *testing.T) {
	term := New(30, 5)
	term.WriteString("see \x1b]8;;https://example.org/a\x1b\\here\x1b]8;;\x1b\\ and ")
	term.WriteString("\x1b]8;id=x;https://example.org/b\x07t\x1b]8;;\x07w\x1b]8;id=x;https://example.org/b\x07o\x1b]8;;\x07")
	cells := term.Line(0).Cells
	if cells[3].Link != 0 || cells[8].Link != 0 {
		t.Error("a link outside the link")
	}
	a := cells[4].Link
	if a == 0 || cells[7].Link != a || term.Link(a) != "https://example.org/a" {
		t.Errorf("link %d: %q", a, term.Link(a))
	}
	// The parts of one id are one link; the cell between is none.
	b := cells[13].Link
	if b == 0 || b == a || cells[15].Link != b || cells[14].Link != 0 {
		t.Errorf("links %d %d %d", cells[13].Link, cells[14].Link, cells[15].Link)
	}
	// The numbers go round without growing.
	for i := range maxLinks + 10 {
		fmt.Fprintf(term, "\x1b]8;;https://example.org/%d\x07x\x1b]8;;\x07", i)
	}
	if n := len(term.links); n != maxLinks || len(term.linkIDs) != maxLinks {
		t.Errorf("%d links kept, %d ids", n, len(term.linkIDs))
	}
}
