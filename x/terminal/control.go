package terminal

import (
	"regexp"
	"sort"
	"strings"

	"github.com/mago-ui/mago/ui"
)

// Control lets the application act on a View from outside it, from a
// context menu or a search bar: the selection, the clipboard and
// search. Give the same one to the View in every build; its methods do
// nothing while it has no View, and are called on the UI goroutine.
type Control struct {
	e  *viewElem
	cx *ui.Ctx
}

func (c *Control) view() *viewElem {
	if c == nil || c.e == nil || c.e.n.Term == nil {
		return nil
	}
	c.e.snap = c.e.n.Term.Snapshot()
	return c.e
}

func (c *Control) redraw() { c.cx.Redraw() }

// HasSelection reports whether some text is selected.
func (c *Control) HasSelection() bool {
	e := c.view()
	return e != nil && e.sel.on
}

// Selection returns the selected text: lines that wrap are joined,
// others end in a newline, and trailing blanks are dropped.
func (c *Control) Selection() string {
	e := c.view()
	if e == nil {
		return ""
	}
	return e.selection()
}

// SelectAll selects the scrollback and the screen.
func (c *Control) SelectAll() {
	e := c.view()
	if e == nil {
		return
	}
	s := e.snap
	first := s.Scrolled
	if !s.AltScreen {
		first -= s.HistoryLen
	}
	last := s.Rows - 1
	for last > 0 && strings.TrimSpace(e.lineText(last)) == "" {
		last--
	}
	e.sel.on, e.sel.active, e.sel.unit = true, false, 1
	e.sel.anchor, e.sel.head = pos{0, first}, pos{max(s.Cols-1, 0), s.Scrolled + last}
	e.offerPrimary(c.cx)
	c.redraw()
}

// ClearSelection removes the selection.
func (c *Control) ClearSelection() {
	if e := c.view(); e != nil && e.sel.on {
		e.sel.on, e.sel.active = false, false
		c.redraw()
	}
}

// Copy puts the selection on the clipboard and reports whether there
// was one.
func (c *Control) Copy() bool {
	e := c.view()
	return e != nil && e.copySelection(c.cx)
}

// Paste pastes the clipboard's text as the paste keys do, asking
// View.OnPaste first.
func (c *Control) Paste() {
	if e := c.view(); e != nil {
		e.paste(c.cx)
	}
}

// SendPaste sends s to the program as a paste, bracketed if the program
// asked, without asking View.OnPaste: what an application calls when
// the user agrees to a paste OnPaste held back.
func (c *Control) SendPaste(s string) {
	if e := c.view(); e != nil {
		e.sendPaste(s)
		c.redraw()
	}
}

// PointerLink returns the address of the hyperlink under the pointer,
// "" if there is none: for a context menu that copies or opens it. An
// application that opens it should check its scheme as View.OnLink
// does.
func (c *Control) PointerLink() string {
	e := c.view()
	if e == nil || e.link == 0 {
		return ""
	}
	return e.n.Term.Link(e.link)
}

// FindOptions are how Find matches.
type FindOptions struct {
	// CaseSensitive tells capitals from small letters.
	CaseSensitive bool
	// Regexp takes the text as a regular expression (Go's syntax).
	Regexp bool
}

// Find searches the scrollback and the screen for text, highlights the
// matches and scrolls to the newest one at or above the bottom of what
// the view shows. It returns how many matched, and an error for a
// regular expression that does not parse. An empty text ends the
// search.
func (c *Control) Find(text string, o FindOptions) (int, error) {
	e := c.view()
	if e == nil {
		return 0, nil
	}
	if text == "" {
		c.EndFind()
		return 0, nil
	}
	pat := text
	if !o.Regexp {
		pat = regexp.QuoteMeta(text)
	}
	if !o.CaseSensitive {
		pat = "(?i)" + pat
	}
	re, err := regexp.Compile(pat)
	if err != nil {
		return 0, err
	}
	e.find.re = re
	e.search()
	// The newest match not below the view.
	bottom := e.snap.Scrolled + e.snap.Rows - 1 - e.scroll
	ms := e.find.matches
	e.find.cur = sort.Search(len(ms), func(i int) bool { return ms[i].Y0 > bottom }) - 1
	if e.find.cur < 0 && len(ms) > 0 {
		e.find.cur = len(ms) - 1
	}
	e.reveal()
	c.redraw()
	return len(ms), nil
}

// FindNext moves to the next match, below the current one, and reports
// whether there is one; past the last it goes round to the first.
func (c *Control) FindNext() bool { return c.step(1) }

// FindPrevious moves to the match above the current one, and from the
// first round to the last.
func (c *Control) FindPrevious() bool { return c.step(-1) }

func (c *Control) step(d int) bool {
	e := c.view()
	if e == nil || e.find.re == nil {
		return false
	}
	var at Match
	had := e.find.cur >= 0 && e.find.cur < len(e.find.matches)
	if had {
		at = e.find.matches[e.find.cur]
	}
	if e.find.changed != e.snap.Changed {
		// Output came: search again, from where the current match was.
		e.search()
		ms := e.find.matches
		i := sort.Search(len(ms), func(i int) bool { return !before(ms[i], at) })
		switch {
		case !had && d > 0:
			i = -1
		case !had:
			i = len(ms)
		case i < len(ms) && ms[i] == at:
		case d > 0:
			i-- // the step lands on the first after
		}
		e.find.cur = i
	}
	n := len(e.find.matches)
	if n == 0 {
		e.find.cur = -1
		c.redraw()
		return false
	}
	e.find.cur = ((e.find.cur+d)%n + n) % n
	e.reveal()
	c.redraw()
	return true
}

func before(a, b Match) bool { return a.Y0 < b.Y0 || a.Y0 == b.Y0 && a.X0 < b.X0 }

// Matches returns the current match, counted from 0 oldest first or -1
// if there is none, and how many there are.
func (c *Control) Matches() (current, count int) {
	e := c.view()
	if e == nil || e.find.re == nil {
		return -1, 0
	}
	return e.find.cur, len(e.find.matches)
}

// Current returns the current match.
func (c *Control) Current() (Match, bool) {
	cur, n := c.Matches()
	if cur < 0 || cur >= n {
		return Match{}, false
	}
	return c.e.find.matches[cur], true
}

// EndFind ends a search: the highlights go.
func (c *Control) EndFind() {
	if e := c.view(); e != nil && e.find.re != nil {
		e.find.re, e.find.matches, e.find.cur = nil, nil, -1
		c.redraw()
	}
}
