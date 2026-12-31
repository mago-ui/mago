package terminal

import (
	"fmt"
	"testing"

	"github.com/mago-ui/mago/paint"
	"github.com/mago-ui/mago/ui"
	"github.com/mago-ui/mago/ui/key"
)

func TestControlSelection(t *testing.T) {
	a := newViewApp()
	h := newHarness(t, a, 400, 300)
	c := &a.control
	if c.HasSelection() || c.Selection() != "" || c.Copy() {
		t.Fatal("a selection before any")
	}
	a.term.WriteString("first\r\nsecond\r\n$ ")
	h.frame()
	c.SelectAll()
	h.frame()
	if !c.HasSelection() || c.Selection() != "first\nsecond\n$" {
		t.Errorf("all %q", c.Selection())
	}
	if !c.Copy() {
		t.Error("nothing copied")
	}
	if s, _ := h.Env().Clipboard.ReadText(); s != "first\nsecond\n$" {
		t.Errorf("copied %q", s)
	}
	// The selection stays on its text as output scrolls it.
	_, rows := a.term.Size()
	for i := range rows {
		fmt.Fprintf(a.term, "\r\nmore %d", i)
	}
	h.frame()
	if got := c.Selection(); got != "first\nsecond\n$" {
		t.Errorf("after scrolling %q", got)
	}
	c.ClearSelection()
	if c.HasSelection() {
		t.Error("cleared, still selected")
	}
}

func TestControlPaste(t *testing.T) {
	a := newViewApp()
	var asked []string
	a.onPaste = func(s string) bool {
		asked = append(asked, s)
		return s == "one line"
	}
	h := newHarness(t, a, 400, 300)
	h.Event(ui.KeyEvent{Key: key.Tab, Pressed: true}) // focus the view
	h.frame()
	a.take()
	_ = h.Env().Clipboard.WriteText("one line")
	h.key(key.V, 'v', key.ModCtrl|key.ModShift)
	if got := a.take(); got != "one line" {
		t.Errorf("pasted %q", got)
	}
	// OnPaste holds back several lines; the application sends them when
	// the user agrees.
	_ = h.Env().Clipboard.WriteText("rm a\nrm b")
	a.control.Paste()
	if got := a.take(); got != "" {
		t.Errorf("held back, sent %q", got)
	}
	if len(asked) != 2 || asked[1] != "rm a\nrm b" {
		t.Errorf("asked %q", asked)
	}
	a.term.WriteString("\x1b[?2004h")
	h.frame()
	a.control.SendPaste("rm a\nrm b")
	if got := a.take(); got != "\x1b[200~rm a\rrm b\x1b[201~" {
		t.Errorf("sent %q", got)
	}
}

func TestControlFind(t *testing.T) {
	a := newViewApp()
	a.term.MaxHistory = 1000
	h := newHarness(t, a, 400, 300)
	c := &a.control
	_, rows := a.term.Size()
	for i := range 100 {
		if i%30 == 5 {
			fmt.Fprintf(a.term, "Error %d\r\n", i)
		} else {
			fmt.Fprintf(a.term, "line %d\r\n", i)
		}
	}
	h.frame()
	v := h.view()
	if _, err := c.Find("(", FindOptions{Regexp: true}); err == nil {
		t.Error("a bad expression parsed")
	}
	n, err := c.Find("error", FindOptions{})
	if err != nil || n != 4 {
		t.Fatalf("found %d, %v", n, err)
	}
	// The newest match is shown: "Error 95" is on the screen.
	if cur, _ := c.Matches(); cur != 3 || v.scroll != 0 {
		t.Errorf("current %d, scrolled %d", cur, v.scroll)
	}
	if n, _ := c.Find("error", FindOptions{CaseSensitive: true}); n != 0 {
		t.Errorf("case sensitive found %d", n)
	}
	_, _ = c.Find("Error", FindOptions{CaseSensitive: true})
	// Previous scrolls back to "Error 65", into view.
	if !c.FindPrevious() {
		t.Fatal("no previous")
	}
	h.frame()
	m, _ := c.Current()
	y := m.Y0 - a.term.Snapshot().Scrolled
	if y < -v.scroll || y >= rows-v.scroll {
		t.Errorf("match line %d not in view, scrolled %d", y, v.scroll)
	}
	if got := v.lineText(y)[:8]; got != "Error 65" {
		t.Errorf("current match on %q", got)
	}
	// Next goes round from the last to the first.
	c.FindNext()
	c.FindNext()
	if cur, n := c.Matches(); cur != 0 || n != 4 {
		t.Errorf("round: %d of %d", cur, n)
	}
	// More output: the view stays on the match, and the search goes on
	// from it.
	h.frame()
	scroll := v.scroll
	a.term.WriteString("Error new\r\nline\r\n")
	h.frame()
	if v.scroll != scroll+2 {
		t.Errorf("scrolled %d, was %d, after 2 lines", v.scroll, scroll)
	}
	c.FindNext()
	if cur, n := c.Matches(); cur != 1 || n != 5 {
		t.Errorf("after output: %d of %d", cur, n)
	}
	c.EndFind()
	if cur, n := c.Matches(); cur != -1 || n != 0 {
		t.Errorf("ended: %d of %d", cur, n)
	}
}

func TestViewLinks(t *testing.T) {
	a := newViewApp()
	h := newHarness(t, a, 400, 300)
	a.term.WriteString("\x1b]8;;https://example.org/\x07web\x1b]8;;\x07 \x1b]8;;file:///bin/sh\x07file\x1b]8;;\x07")
	h.frame()
	v := h.view()
	at := func(x int) (float32, float32) { return v.pad + (float32(x)+0.5)*v.cellW, v.pad + 0.5*v.cellH }
	click := func(x int, mods key.Modifiers) {
		px, py := at(x)
		h.pointer(ui.PointerMove, px, py, 0, mods)
		h.pointer(ui.PointerPress, px, py, ui.ButtonLeft, mods)
		h.pointer(ui.PointerRelease, px, py, ui.ButtonLeft, mods)
		h.frame()
	}
	// A plain click selects; Ctrl+click opens.
	click(1, 0)
	if len(a.opened) != 0 {
		t.Errorf("a plain click opened %q", a.opened)
	}
	if got := a.control.PointerLink(); got != "https://example.org/" {
		t.Errorf("link under the pointer %q", got)
	}
	click(1, key.ModCtrl)
	// A scheme not allowed is not opened.
	click(5, key.ModCtrl)
	if len(a.opened) != 1 || a.opened[0] != "https://example.org/" {
		t.Errorf("opened %q", a.opened)
	}
	// Off the links, none.
	px, py := at(20)
	h.pointer(ui.PointerMove, px, py, 0, 0)
	if got := a.control.PointerLink(); got != "" {
		t.Errorf("off the links %q", got)
	}
}

func TestViewColors(t *testing.T) {
	a := newViewApp()
	var got []string
	a.term.OnReply = func(b []byte) { got = append(got, string(b)) }
	newHarness(t, a, 400, 300)
	a.term.WriteString("\x1b]11;?\x07")
	// The dark theme's background: a dark color, by which editors pick
	// their dark theme.
	if len(got) != 1 || got[0][:9] != "\x1b]11;rgb:" || got[0][9] > '3' {
		t.Errorf("background %q", got)
	}
}

type memClip struct{ s string }

func (c *memClip) ReadText() (string, error) { return c.s, nil }
func (c *memClip) WriteText(s string) error  { c.s = s; return nil }

func TestViewPrimary(t *testing.T) {
	a := newViewApp()
	h := newHarness(t, a, 400, 300)
	primary := &memClip{}
	h.Env().Primary = primary
	a.term.WriteString("hello world")
	h.frame()
	v := h.view()
	at := func(x int) (float32, float32) { return v.pad + (float32(x)+0.5)*v.cellW, v.pad + 0.5*v.cellH }
	// What a drag selects goes to the primary selection.
	x0, y := at(0)
	x1, _ := at(4)
	h.pointer(ui.PointerMove, x0, y, 0, 0)
	h.pointer(ui.PointerPress, x0, y, ui.ButtonLeft, 0)
	h.pointer(ui.PointerMove, x1, y, ui.ButtonLeft, 0)
	h.pointer(ui.PointerRelease, x1, y, ui.ButtonLeft, 0)
	if primary.s != "hello" {
		t.Errorf("primary %q", primary.s)
	}
	if s, _ := h.Env().Clipboard.ReadText(); s != "" {
		t.Errorf("the clipboard took %q", s)
	}
	// The middle button pastes it, not the clipboard.
	_ = h.Env().Clipboard.WriteText("clipboard")
	a.take()
	h.Event(ui.PointerEvent{Kind: ui.PointerPress, Pos: paint.Pt(x0, y), Button: ui.ButtonMiddle, Buttons: ui.ButtonMiddle})
	h.Event(ui.PointerEvent{Kind: ui.PointerRelease, Pos: paint.Pt(x0, y), Button: ui.ButtonMiddle})
	if got := a.take(); got != "hello" {
		t.Errorf("middle click pasted %q", got)
	}
}
