package terminal

import (
	"encoding/base64"
	"fmt"
	"slices"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"github.com/mago-ui/mago/paint"
	"github.com/mago-ui/mago/ui"
)

// MouseMode is which mouse events a program asked to be told about.
type MouseMode uint8

// Mouse modes.
const (
	MouseOff    MouseMode = iota
	MousePress            // presses and releases (1000)
	MouseDrag             // and moves with a button held (1002)
	MouseMotion           // and every move (1003)
)

// CursorShape is the shape of the cursor a program asked for (DECSCUSR).
type CursorShape uint8

// Cursor shapes.
const (
	CursorBlock CursorShape = iota
	CursorUnderline
	CursorBar
)

// Terminal is the state of a terminal: the main and alternate screens,
// the scrollback, the cursor and the modes, changed by the output of a
// program written to it. Its methods are safe from any goroutine.
type Terminal struct {
	mu sync.Mutex

	// OnReply gets what the terminal answers the program (cursor
	// position and device reports): send it to the program's input.
	OnReply func([]byte)
	// OnTitle gets the window title a program sets (OSC 0 and 2).
	OnTitle func(string)
	// OnBell runs on the bell character.
	OnBell func()
	// OnClipboard, if set, lets the program put text on the clipboard
	// (OSC 52), as editors and multiplexers on a remote host do; it gets
	// the text. Without it the requests are dropped, and a program can
	// never read the clipboard. Like OnTitle, it runs on the goroutine
	// that called Write, after it lets go of the terminal.
	OnClipboard func(string)
	// MaxHistory is how many lines of scrollback are kept; 5000 if 0.
	MaxHistory int

	cols, rows int
	main, alt  []Line
	altActive  bool
	history    []Line
	scrolled   int      // lines that went to the scrollback, ever
	spare      [][]Cell // the cells of lines gone, for new ones
	title      string

	x, y        int
	pen         Cell
	pendingWrap bool
	saved       [2]savedCursor // for the main and the alternate screen
	top, bottom int            // the scroll region, inclusive
	tabs        []bool
	charsets    [2]byte // G0 and G1: 'B' ASCII or '0' line drawing
	shift       int     // 0 for G0, 1 for G1
	last        rune    // the last character printed, for REP

	// Hyperlinks (OSC 8): the addresses by Cell.Link, and the link of
	// an id and address, so that a link sent again keeps its number.
	links    map[uint16]link
	linkIDs  map[string]uint16
	lastLink uint16

	// The colors the program can ask for (OSC 10, 11, 12).
	fg, bg, cursorColor paint.Color

	// Synchronized output (2026): while on, readers see the screen as
	// it was when it began, for up to syncTimeout.
	sync      bool
	syncStart time.Time
	frozen    []Line
	frozenSn  Snapshot
	now       func() time.Time // time.Now; tests change it

	// Modes.
	autowrap, origin, insert bool
	appCursor, appKeypad     bool
	cursorVisible            bool
	bracketedPaste           bool
	mouse                    MouseMode
	mouseSGR, focusEvents    bool
	shape                    CursorShape

	// The parser.
	state   parseState
	params  []int
	subs    []bool // params[i] came after a ':' (a subparameter)
	colon   bool   // the next parameter is a subparameter
	param   int
	hasNum  bool
	private byte
	inter   []byte
	osc     []byte
	oscBel  bool   // the OSC ended with BEL, not ST: so does the reply
	pending []byte // an incomplete UTF-8 sequence
	changed uint64

	// Gathered during a Write, delivered after it unlocks.
	replies      *[][]byte
	titleChanged func(string)
	clips        []string
}

type link struct{ uri, key string }

// maxLinks is how many hyperlinks are kept: past it the numbers go
// round, the oldest link giving its number to the newest.
const maxLinks = 1 << 14

// syncTimeout is how long synchronized output may hold the screen back.
const syncTimeout = time.Second

type savedCursor struct {
	x, y        int
	pen         Cell
	pendingWrap bool
	origin      bool
	charsets    [2]byte
	shift       int
}

// New returns a terminal of cols×rows cells.
func New(cols, rows int) *Terminal {
	t := &Terminal{now: time.Now, fg: ansi[7], bg: ansi[0], cursorColor: ansi[7]}
	t.cols, t.rows = max(cols, 1), max(rows, 1)
	t.reset()
	return t
}

// reset is a full reset (RIS), keeping the size and the scrollback.
func (t *Terminal) reset() {
	t.main = makeScreen(t.cols, t.rows, Cell{})
	t.alt = makeScreen(t.cols, t.rows, Cell{})
	t.altActive = false
	t.x, t.y, t.pen, t.pendingWrap = 0, 0, Cell{}, false
	t.top, t.bottom = 0, t.rows-1
	t.resetTabs()
	t.charsets, t.shift = [2]byte{'B', 'B'}, 0
	t.autowrap, t.origin, t.insert = true, false, false
	t.appCursor, t.appKeypad = false, false
	t.cursorVisible, t.bracketedPaste = true, false
	t.mouse, t.mouseSGR, t.focusEvents = MouseOff, false, false
	t.shape = CursorBlock
	t.sync, t.frozen = false, nil
	t.saved = [2]savedCursor{{charsets: t.charsets}, {charsets: t.charsets}}
}

func makeScreen(cols, rows int, pen Cell) []Line {
	s := make([]Line, rows)
	for i := range s {
		s[i] = newLine(cols, pen)
	}
	return s
}

func (t *Terminal) resetTabs() {
	t.tabs = make([]bool, t.cols)
	for i := 8; i < t.cols; i += 8 {
		t.tabs[i] = true
	}
}

func (t *Terminal) screen() []Line {
	if t.altActive {
		return t.alt
	}
	return t.main
}

// Write feeds program output to the terminal and asks for a frame. It
// implements io.Writer and never fails.
func (t *Terminal) Write(p []byte) (int, error) {
	t.mu.Lock()
	var replies [][]byte
	reply := t.OnReply
	if reply != nil {
		t.replies = &replies
	}
	if len(t.pending) > 0 {
		p2 := slices.Concat(t.pending, p)
		t.pending = nil
		t.feed(p2)
	} else {
		t.feed(p)
	}
	t.replies = nil
	t.changed++
	title, onTitle := t.title, t.titleChanged
	t.titleChanged = nil
	clips, onClip := t.clips, t.OnClipboard
	t.clips = nil
	held := t.held()
	t.mu.Unlock()
	for _, r := range replies {
		reply(r)
	}
	if onTitle != nil {
		onTitle(title)
	}
	if onClip != nil {
		for _, c := range clips {
			onClip(c)
		}
	}
	if !held {
		ui.Redraw()
	}
	return len(p), nil
}

// held reports whether synchronized output holds the screen back, and
// ends it when it has gone on too long.
func (t *Terminal) held() bool {
	if t.sync && t.now().Sub(t.syncStart) >= syncTimeout {
		t.sync, t.frozen = false, nil
	}
	return t.sync
}

// setSync begins or ends synchronized output.
func (t *Terminal) setSync(on bool) {
	if on == t.sync {
		return
	}
	t.sync = on
	if !on {
		t.frozen = nil
		return
	}
	t.syncStart = t.now()
	t.frozenSn = t.snapshot()
	t.frozen = make([]Line, len(t.screen()))
	for i, l := range t.screen() {
		t.frozen[i] = Line{Cells: slices.Clone(l.Cells), Wrapped: l.Wrapped}
	}
	// If the program never ends it, the screen shows when it times out.
	time.AfterFunc(syncTimeout, ui.Redraw)
}

// SetColors sets the colors a program gets when it asks for the
// foreground, background and cursor colors (OSC 10, 11 and 12), by
// which editors pick a light or a dark theme. A View sets them from its
// palette.
func (t *Terminal) SetColors(fg, bg, cursor paint.Color) {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.fg, t.bg, t.cursorColor = fg, bg, cursor
}

// Link returns the address of hyperlink id, as Cell.Link gives it, or
// "" if there is none.
func (t *Terminal) Link(id uint16) string {
	t.mu.Lock()
	defer t.mu.Unlock()
	return t.links[id].uri
}

// WriteString is Write for a string.
func (t *Terminal) WriteString(s string) (int, error) { return t.Write([]byte(s)) }

// Size returns the size in cells.
func (t *Terminal) Size() (cols, rows int) {
	t.mu.Lock()
	defer t.mu.Unlock()
	return t.cols, t.rows
}

// Title returns the title the program set.
func (t *Terminal) Title() string {
	t.mu.Lock()
	defer t.mu.Unlock()
	return t.title
}

// Resize changes the size to cols×rows cells. On the main screen a
// new width wraps the scrollback and the screen again, lines that
// wrapped joined, so no text is lost; the cursor stays on its
// character. The alternate screen, which its program draws again, is
// cut or padded. Lines above a cursor that would fall off the bottom go
// to the scrollback.
func (t *Terminal) Resize(cols, rows int) {
	cols, rows = max(cols, 1), max(rows, 1)
	t.mu.Lock()
	defer t.mu.Unlock()
	if cols == t.cols && rows == t.rows {
		return
	}
	t.sync, t.frozen = false, nil // what it held back no longer fits
	if cols != t.cols {
		t.reflow(cols, rows)
	}
	fit := func(s []Line, keepCursor bool) []Line {
		if keepCursor && rows < len(s) {
			if drop := t.y + 1 - rows; drop > 0 {
				if !t.altActive {
					t.addHistory(s[:drop]...)
				}
				s = s[drop:]
				t.y -= drop
			}
		}
		if len(s) > rows {
			s = s[:rows]
		}
		for len(s) < rows {
			s = append(s, newLine(cols, Cell{}))
		}
		for i := range s {
			s[i] = fitLine(s[i], cols)
		}
		return s
	}
	t.main = fit(t.main, !t.altActive)
	t.alt = fit(t.alt, t.altActive)
	t.cols, t.rows = cols, rows
	t.top, t.bottom = 0, rows-1
	t.x, t.y = min(t.x, cols-1), min(max(t.y, 0), rows-1)
	t.pendingWrap = false
	t.resetTabs()
	t.changed++
}

func fitLine(l Line, cols int) Line {
	if len(l.Cells) >= cols {
		l.Cells = l.Cells[:cols:cols]
		// A wide character cut in half becomes a space.
		if cols > 0 && l.Cells[cols-1].Width == 2 {
			l.Cells[cols-1] = Cell{Width: 1, Bg: l.Cells[cols-1].Bg}
		}
		if len(l.Cells) < cols {
			l.Wrapped = false
		}
		return l
	}
	for len(l.Cells) < cols {
		l.Cells = append(l.Cells, Cell{Width: 1})
	}
	l.Wrapped = false
	return l
}

func (t *Terminal) maxHistory() int {
	if t.MaxHistory <= 0 {
		return 5000
	}
	return t.MaxHistory
}

func (t *Terminal) addHistory(lines ...Line) {
	maxH := t.maxHistory()
	t.scrolled += len(lines)
	// The lines leave the screen: the history takes them as they are.
	t.history = append(t.history, lines...)
	if over := len(t.history) - maxH; over > 0 {
		// Dropped from the front without copying the rest: append
		// copies it only when it grows the array, now and then.
		for _, l := range t.history[:over] {
			t.recycle(l)
		}
		clear(t.history[:over])
		t.history = t.history[over:]
	}
}

// Snapshot is the state the View draws.
type Snapshot struct {
	Cols, Rows     int
	HistoryLen     int
	CursorX        int
	CursorY        int
	CursorVisible  bool
	CursorShape    CursorShape
	AltScreen      bool
	AppCursor      bool
	AppKeypad      bool
	BracketedPaste bool
	Mouse          MouseMode
	MouseSGR       bool
	FocusEvents    bool
	// Scrolled counts the lines that went to the scrollback since the
	// terminal was made, the ones it has since dropped too. Adding it to
	// a Line number numbers the lines from the first: a line keeps its
	// number as output scrolls it up, as Find's matches use.
	Scrolled int
	// Changed counts the writes and resizes: a View draws again when it
	// moves.
	Changed uint64
}

// Snapshot returns the size, cursor and modes.
func (t *Terminal) Snapshot() Snapshot {
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.held() {
		sn := t.frozenSn
		sn.Changed = t.changed // a View draws again when it ends
		return sn
	}
	return t.snapshot()
}

func (t *Terminal) snapshot() Snapshot {
	return Snapshot{Cols: t.cols, Rows: t.rows, HistoryLen: len(t.history), CursorX: t.x, CursorY: t.y,
		CursorVisible: t.cursorVisible, CursorShape: t.shape, AltScreen: t.altActive,
		AppCursor: t.appCursor, AppKeypad: t.appKeypad, BracketedPaste: t.bracketedPaste,
		Mouse: t.mouse, MouseSGR: t.mouseSGR, FocusEvents: t.focusEvents, Scrolled: t.scrolled, Changed: t.changed}
}

// Line returns a copy of line y: 0 is the top of the screen, negative
// lines are the scrollback (-1 the newest). Lines out of range are
// empty. During synchronized output it returns the lines as they were
// when it began.
func (t *Terminal) Line(y int) Line {
	t.mu.Lock()
	defer t.mu.Unlock()
	s, hist, alt := t.screen(), len(t.history), t.altActive
	if t.held() {
		// The lines that went to the scrollback since are not shown.
		s, hist, alt = t.frozen, hist-(t.scrolled-t.frozenSn.Scrolled), t.frozenSn.AltScreen
	}
	var l Line
	switch {
	case y >= 0 && y < len(s):
		l = s[y]
	case y < 0 && -y <= hist && !alt:
		l = t.history[hist+y]
	default:
		return Line{}
	}
	return Line{Cells: append([]Cell(nil), l.Cells...), Wrapped: l.Wrapped}
}

// Text returns the text from (x0, y0) to (x1, y1), both included, in
// Line's coordinates: lines that wrap are joined, others end in a
// newline, and trailing blanks are dropped.
func (t *Terminal) Text(x0, y0, x1, y1 int) string {
	if y1 < y0 || y1 == y0 && x1 < x0 {
		x0, y0, x1, y1 = x1, y1, x0, y0
	}
	var b strings.Builder
	for y := y0; y <= y1; y++ {
		l := t.Line(y)
		from, to := 0, len(l.Cells)
		if y == y0 {
			from = min(max(x0, 0), to)
		}
		if y == y1 {
			to = min(max(x1+1, from), to)
		}
		var row strings.Builder
		for _, c := range l.Cells[from:to] {
			row.WriteString(c.Text())
		}
		s := row.String()
		if !l.Wrapped || y == y1 {
			s = strings.TrimRight(s, " ")
		}
		b.WriteString(s)
		if y < y1 && !l.Wrapped {
			b.WriteByte('\n')
		}
	}
	return b.String()
}

// String returns the screen's text, a line each.
func (t *Terminal) String() string {
	_, rows := t.Size()
	return t.Text(0, 0, 1<<30, rows-1)
}

// The parser: the states of the VT500 parser (vt100.net/emu/dec_ansi_parser)
// that xterm programs use.

type parseState uint8

const (
	stGround parseState = iota
	stEscape
	stEscapeInter
	stCSI
	stCSIIgnore
	stOSC
	stOSCEsc
	stString // DCS, SOS, PM, APC: skipped up to ST
	stStringEsc
)

func (t *Terminal) feed(p []byte) {
	for i := 0; i < len(p); {
		c := p[i]
		if c >= 0x80 && t.state == stGround {
			if !utf8.FullRune(p[i:]) {
				t.pending = append([]byte(nil), p[i:]...)
				return
			}
			r, n := utf8.DecodeRune(p[i:])
			t.print(r)
			i += n
			continue
		}
		t.byte(c)
		i++
	}
}

func (t *Terminal) byte(c byte) {
	// C0 controls act in any state but the strings.
	if c < 0x20 && t.state != stOSC && t.state != stString {
		if c == 0x1b {
			t.state, t.inter, t.private = stEscape, t.inter[:0], 0
			return
		}
		if c == 0x18 || c == 0x1a { // CAN, SUB abort a sequence
			t.state = stGround
			return
		}
		t.control(c)
		return
	}
	switch t.state {
	case stGround:
		if c == 0x7f {
			return
		}
		t.print(rune(c))
	case stEscape:
		switch {
		case c == '[':
			t.state, t.params, t.subs, t.colon = stCSI, t.params[:0], t.subs[:0], false
			t.param, t.hasNum, t.private = 0, false, 0
		case c == ']':
			t.state, t.osc = stOSC, t.osc[:0]
		case c == 'P' || c == 'X' || c == '^' || c == '_':
			t.state = stString
		case c >= 0x20 && c <= 0x2f:
			t.inter = append(t.inter, c)
			t.state = stEscapeInter
		default:
			t.state = stGround
			t.escape(c)
		}
	case stEscapeInter:
		if c >= 0x20 && c <= 0x2f {
			t.inter = append(t.inter, c)
			return
		}
		t.state = stGround
		t.escape(c)
	case stCSI:
		switch {
		case c >= '0' && c <= '9':
			t.param = min(t.param*10+int(c-'0'), 1<<16)
			t.hasNum = true
		case c == ';' || c == ':':
			t.pushParam()
			t.colon = c == ':'
		case c >= '<' && c <= '?':
			if len(t.params) == 0 && !t.hasNum {
				t.private = c
			} else {
				t.state = stCSIIgnore
			}
		case c >= 0x20 && c <= 0x2f:
			t.inter = append(t.inter, c)
		case c >= 0x40 && c <= 0x7e:
			t.pushParam()
			t.state = stGround
			t.csi(c)
		default:
			t.state = stCSIIgnore
		}
	case stCSIIgnore:
		if c >= 0x40 && c <= 0x7e {
			t.state = stGround
		}
	case stOSC:
		switch c {
		case 0x07:
			t.state, t.oscBel = stGround, true
			t.oscDone()
		case 0x1b:
			t.state = stOSCEsc
		default:
			if len(t.osc) < maxOSC {
				t.osc = append(t.osc, c)
			}
		}
	case stOSCEsc:
		t.state = stGround
		if c == '\\' {
			t.oscBel = false
			t.oscDone()
		}
	case stString:
		switch c {
		case 0x1b:
			t.state = stStringEsc
		case 0x07:
			t.state = stGround
		}
	case stStringEsc:
		if c == '\\' {
			t.state = stGround
		} else {
			t.state = stString
		}
	}
}

func (t *Terminal) pushParam() {
	if t.hasNum {
		t.params = append(t.params, t.param)
	} else {
		t.params = append(t.params, -1) // default
	}
	t.subs = append(t.subs, t.colon)
	t.param, t.hasNum, t.colon = 0, false, false
}

// arg returns parameter i, or def when it is missing or 0 (for counts).
func (t *Terminal) arg(i, def int) int {
	if i < len(t.params) && t.params[i] > 0 {
		return t.params[i]
	}
	return def
}

// argZ returns parameter i, or def when it is missing; 0 stays.
func (t *Terminal) argZ(i, def int) int {
	if i < len(t.params) && t.params[i] >= 0 {
		return t.params[i]
	}
	return def
}

func (t *Terminal) control(c byte) {
	switch c {
	case 0x07:
		if t.OnBell != nil {
			go t.OnBell()
		}
	case 0x08: // BS
		t.pendingWrap = false
		if t.x > 0 {
			t.x--
		}
	case 0x09: // HT
		t.tab(1)
	case 0x0a, 0x0b, 0x0c: // LF, VT, FF
		t.index()
	case 0x0d: // CR
		t.x, t.pendingWrap = 0, false
	case 0x0e: // SO
		t.shift = 1
	case 0x0f: // SI
		t.shift = 0
	}
}

func (t *Terminal) tab(n int) {
	t.pendingWrap = false
	for ; n > 0; n-- {
		x := t.x + 1
		for x < t.cols-1 && !t.tabs[x] {
			x++
		}
		t.x = min(x, t.cols-1)
	}
}

func (t *Terminal) backTab(n int) {
	t.pendingWrap = false
	for ; n > 0 && t.x > 0; n-- {
		x := t.x - 1
		for x > 0 && !t.tabs[x] {
			x--
		}
		t.x = x
	}
}

func (t *Terminal) print(r rune) {
	if r < 0x80 && t.charsets[t.shift] == '0' && r >= 0x60 && r <= 0x7e {
		r = decGraphics[r-0x60]
	}
	w := runeWidth(r)
	s := t.screen()
	if w == 0 {
		if r < 0x20 {
			return
		}
		// A combining mark joins the character before the cursor.
		x := t.x - 1
		if t.pendingWrap {
			x = t.x
		}
		if x >= 0 {
			c := &s[t.y].Cells[x]
			if c.Width == 0 && x > 0 {
				c = &s[t.y].Cells[x-1]
			}
			switch {
			case c.Comb[0] == 0:
				c.Comb[0] = r
			case c.Comb[1] == 0:
				c.Comb[1] = r
			}
		}
		return
	}
	if t.pendingWrap || t.x+w > t.cols {
		if t.autowrap {
			s[t.y].Wrapped = true
			t.x, t.pendingWrap = 0, false
			t.index()
			s = t.screen()
		} else {
			t.x = max(t.cols-w, 0)
		}
	}
	line := s[t.y].Cells
	if t.insert {
		copy(line[t.x+w:], line[t.x:])
	}
	t.clearWide(line, t.x)
	if w == 2 && t.x+1 < t.cols {
		t.clearWide(line, t.x+1)
	}
	line[t.x] = Cell{R: r, Width: uint8(w), Attr: t.pen.Attr, Fg: t.pen.Fg, Bg: t.pen.Bg, Link: t.pen.Link}
	if w == 2 && t.x+1 < t.cols {
		line[t.x+1] = Cell{Width: 0, Attr: t.pen.Attr, Fg: t.pen.Fg, Bg: t.pen.Bg, Link: t.pen.Link}
	}
	t.last = r
	t.x += w
	if t.x >= t.cols {
		t.x, t.pendingWrap = t.cols-1, true
	}
}

// clearWide blanks the other half of a wide character that x splits.
func (t *Terminal) clearWide(line []Cell, x int) {
	c := line[x]
	switch {
	case c.Width == 2 && x+1 < len(line):
		line[x+1] = Cell{Width: 1, Bg: line[x+1].Bg}
	case c.Width == 0 && c.R == 0 && x > 0 && line[x-1].Width == 2:
		line[x-1] = Cell{Width: 1, Bg: line[x-1].Bg}
	}
}

// index moves the cursor down a line, scrolling at the bottom of the
// scroll region (IND, LF).
func (t *Terminal) index() {
	t.pendingWrap = false
	switch {
	case t.y == t.bottom:
		t.scrollUp(1)
	case t.y < t.rows-1:
		t.y++
	}
}

// reverseIndex moves the cursor up a line, scrolling at the top (RI).
func (t *Terminal) reverseIndex() {
	t.pendingWrap = false
	switch {
	case t.y == t.top:
		t.scrollDown(1)
	case t.y > 0:
		t.y--
	}
}

// scrollUp scrolls the region up n lines; on the main screen with the
// region at the top, the lines go to the scrollback.
func (t *Terminal) scrollUp(n int) { t.scrollUpKeep(n, true) }

// scrollUpKeep scrolls the region up n lines, keeping them in the
// scrollback if keep and the region starts at the top of the main
// screen.
func (t *Terminal) scrollUpKeep(n int, keep bool) {
	s := t.screen()
	n = min(n, t.bottom-t.top+1)
	if keep && t.top == 0 && !t.altActive {
		t.addHistory(s[:n]...)
	} else {
		for _, l := range s[t.top : t.top+n] {
			t.recycle(l)
		}
	}
	copy(s[t.top:], s[t.top+n:t.bottom+1])
	for i := t.bottom - n + 1; i <= t.bottom; i++ {
		s[i] = t.newLine()
	}
}

// recycle keeps the cells of a line that is gone for a new line.
func (t *Terminal) recycle(l Line) {
	if len(t.spare) < 64 && cap(l.Cells) >= t.cols {
		t.spare = append(t.spare, l.Cells)
	}
}

// newLine returns a blank line in the colors of the pen, from the
// cells of one gone if there are some.
func (t *Terminal) newLine() Line {
	n := len(t.spare)
	if n == 0 {
		return newLine(t.cols, t.pen)
	}
	c := t.spare[n-1][:t.cols]
	t.spare[n-1] = nil
	t.spare = t.spare[:n-1]
	b := blank(t.pen)
	for i := range c {
		c[i] = b
	}
	return Line{Cells: c}
}

// scrollDown scrolls the region down n lines.
func (t *Terminal) scrollDown(n int) {
	s := t.screen()
	n = min(n, t.bottom-t.top+1)
	for _, l := range s[t.bottom+1-n : t.bottom+1] {
		t.recycle(l)
	}
	copy(s[t.top+n:t.bottom+1], s[t.top:t.bottom+1-n])
	for i := t.top; i < t.top+n; i++ {
		s[i] = t.newLine()
	}
}

func (t *Terminal) escape(c byte) {
	if len(t.inter) > 0 {
		switch t.inter[0] {
		case '(', ')': // designate G0, G1
			if c == '0' || c == 'B' || c == 'A' {
				g := 0
				if t.inter[0] == ')' {
					g = 1
				}
				t.charsets[g] = c
				if c == 'A' {
					t.charsets[g] = 'B'
				}
			}
		case '#':
			if c == '8' { // DECALN: fill with E
				for _, l := range t.screen() {
					for i := range l.Cells {
						l.Cells[i] = Cell{R: 'E', Width: 1}
					}
				}
			}
		}
		return
	}
	switch c {
	case '7':
		t.saveCursor()
	case '8':
		t.restoreCursor()
	case 'D':
		t.index()
	case 'E':
		t.x = 0
		t.index()
	case 'M':
		t.reverseIndex()
	case 'H':
		t.tabs[t.x] = true
	case 'c':
		t.reset()
	case '=':
		t.appKeypad = true
	case '>':
		t.appKeypad = false
	}
}

func (t *Terminal) saveCursor() {
	i := 0
	if t.altActive {
		i = 1
	}
	t.saved[i] = savedCursor{x: t.x, y: t.y, pen: t.pen, pendingWrap: t.pendingWrap, origin: t.origin,
		charsets: t.charsets, shift: t.shift}
}

func (t *Terminal) restoreCursor() {
	i := 0
	if t.altActive {
		i = 1
	}
	s := t.saved[i]
	t.x, t.y = min(s.x, t.cols-1), min(s.y, t.rows-1)
	t.pen, t.pendingWrap, t.origin = s.pen, s.pendingWrap, s.origin
	t.charsets, t.shift = s.charsets, s.shift
}

// moveTo puts the cursor at (x, y), y relative to the scroll region in
// origin mode.
func (t *Terminal) moveTo(x, y int) {
	minY, maxY := 0, t.rows-1
	if t.origin {
		y += t.top
		minY, maxY = t.top, t.bottom
	}
	t.x, t.y = min(max(x, 0), t.cols-1), min(max(y, minY), maxY)
	t.pendingWrap = false
}

func (t *Terminal) eraseLine(y, from, to int) {
	l := t.screen()[y].Cells
	from, to = max(from, 0), min(to, len(l))
	if from < to {
		t.clearWide(l, from)
		if to < len(l) {
			t.clearWide(l, to)
		}
	}
	b := blank(t.pen)
	for i := from; i < to; i++ {
		l[i] = b
	}
	if to >= len(l) {
		t.screen()[y].Wrapped = false
	}
}

func (t *Terminal) csi(c byte) {
	n := t.arg(0, 1)
	s := t.screen()
	inter := byte(0)
	if len(t.inter) > 0 {
		inter = t.inter[0]
	}
	if t.private == '?' {
		switch {
		case inter == 0 && (c == 'h' || c == 'l'):
			t.setModes(c == 'h')
		case inter == '$' && c == 'p': // DECRQM: is the mode set?
			m := t.argZ(0, 0)
			t.reply(fmt.Sprintf("\x1b[?%d;%d$y", m, t.modeState(m)))
		}
		return
	}
	if t.private == '>' {
		if c == 'c' { // secondary device attributes
			t.reply("\x1b[>0;10;1c")
		}
		return
	}
	if t.private != 0 {
		return
	}
	switch {
	case inter == ' ' && c == 'q': // DECSCUSR
		switch t.argZ(0, 0) {
		case 0, 1, 2:
			t.shape = CursorBlock
		case 3, 4:
			t.shape = CursorUnderline
		case 5, 6:
			t.shape = CursorBar
		}
		return
	case inter == '!' && c == 'p': // DECSTR
		t.pen, t.insert, t.origin, t.autowrap, t.cursorVisible = Cell{}, false, false, true, true
		t.top, t.bottom, t.appCursor, t.appKeypad = 0, t.rows-1, false, false
		t.charsets, t.shift = [2]byte{'B', 'B'}, 0
		return
	case inter != 0:
		return
	}
	switch c {
	case 'A':
		t.y = max(t.y-n, t.topLimit())
		t.pendingWrap = false
	case 'B', 'e':
		t.y = min(t.y+n, t.bottomLimit())
		t.pendingWrap = false
	case 'C', 'a':
		t.x = min(t.x+n, t.cols-1)
		t.pendingWrap = false
	case 'D':
		t.x = max(t.x-n, 0)
		t.pendingWrap = false
	case 'E':
		t.y = min(t.y+n, t.bottomLimit())
		t.x, t.pendingWrap = 0, false
	case 'F':
		t.y = max(t.y-n, t.topLimit())
		t.x, t.pendingWrap = 0, false
	case 'G', '`':
		t.x, t.pendingWrap = min(n-1, t.cols-1), false
	case 'H', 'f':
		t.moveTo(t.arg(1, 1)-1, t.arg(0, 1)-1)
	case 'd':
		t.moveTo(t.x, n-1)
	case 'I':
		t.tab(n)
	case 'Z':
		t.backTab(n)
	case 'J':
		switch t.argZ(0, 0) {
		case 0:
			t.eraseLine(t.y, t.x, t.cols)
			for y := t.y + 1; y < t.rows; y++ {
				t.eraseLine(y, 0, t.cols)
			}
		case 1:
			for y := 0; y < t.y; y++ {
				t.eraseLine(y, 0, t.cols)
			}
			t.eraseLine(t.y, 0, t.x+1)
		case 2:
			for y := range t.rows {
				t.eraseLine(y, 0, t.cols)
			}
		case 3:
			t.history = nil
		}
	case 'K':
		switch t.argZ(0, 0) {
		case 0:
			t.eraseLine(t.y, t.x, t.cols)
		case 1:
			t.eraseLine(t.y, 0, t.x+1)
		case 2:
			t.eraseLine(t.y, 0, t.cols)
		}
	case 'X':
		t.eraseLine(t.y, t.x, t.x+n)
	case '@':
		l := s[t.y].Cells
		n = min(n, t.cols-t.x)
		copy(l[t.x+n:], l[t.x:])
		t.eraseLine(t.y, t.x, t.x+n)
	case 'P':
		l := s[t.y].Cells
		n = min(n, t.cols-t.x)
		copy(l[t.x:], l[t.x+n:])
		t.eraseLine(t.y, t.cols-n, t.cols)
	case 'L', 'M':
		if t.y < t.top || t.y > t.bottom {
			return
		}
		top := t.top
		t.top = t.y
		if c == 'L' {
			t.scrollDown(n)
		} else {
			t.scrollUpKeep(n, false) // deleted lines are gone, not scrolled back
		}
		t.top = top
		t.x, t.pendingWrap = 0, false
	case 'S':
		t.scrollUp(n)
	case 'T':
		t.scrollDown(n)
	case 'b':
		if t.last != 0 {
			for range min(n, 65535) {
				t.print(t.last)
			}
		}
	case 'g':
		switch t.argZ(0, 0) {
		case 0:
			t.tabs[t.x] = false
		case 3:
			clear(t.tabs)
		}
	case 'h', 'l':
		if t.argZ(0, 0) == 4 {
			t.insert = c == 'h'
		}
	case 'm':
		t.sgr()
	case 'n':
		switch t.argZ(0, 0) {
		case 5:
			t.reply("\x1b[0n")
		case 6:
			y := t.y
			if t.origin {
				y -= t.top
			}
			t.reply(fmt.Sprintf("\x1b[%d;%dR", y+1, t.x+1))
		}
	case 'c':
		if t.argZ(0, 0) == 0 {
			t.reply("\x1b[?62;22c")
		}
	case 'r':
		top, bottom := t.arg(0, 1)-1, t.arg(1, t.rows)-1
		if top < bottom && bottom < t.rows {
			t.top, t.bottom = top, bottom
			t.moveTo(0, 0)
		}
	case 's':
		t.saveCursor()
	case 'u':
		t.restoreCursor()
	}
}

func (t *Terminal) topLimit() int {
	if t.y >= t.top {
		return t.top
	}
	return 0
}

func (t *Terminal) bottomLimit() int {
	if t.y <= t.bottom {
		return t.bottom
	}
	return t.rows - 1
}

func (t *Terminal) setModes(on bool) {
	for _, m := range t.params {
		switch m {
		case 1:
			t.appCursor = on
		case 6:
			t.origin = on
			t.moveTo(0, 0)
		case 7:
			t.autowrap = on
		case 25:
			t.cursorVisible = on
		case 47, 1047:
			t.useAlt(on, false, m == 1047 && !on)
		case 1049:
			t.useAlt(on, true, true)
		case 1000:
			t.setMouse(on, MousePress)
		case 1002:
			t.setMouse(on, MouseDrag)
		case 1003:
			t.setMouse(on, MouseMotion)
		case 1004:
			t.focusEvents = on
		case 1006:
			t.mouseSGR = on
		case 2004:
			t.bracketedPaste = on
		case 2026:
			t.setSync(on)
		}
	}
}

// modeState answers DECRQM for DEC mode m: 1 set, 2 reset, 0 unknown.
func (t *Terminal) modeState(m int) int {
	var on bool
	switch m {
	case 1:
		on = t.appCursor
	case 6:
		on = t.origin
	case 7:
		on = t.autowrap
	case 25:
		on = t.cursorVisible
	case 47, 1047, 1049:
		on = t.altActive
	case 1000:
		on = t.mouse == MousePress
	case 1002:
		on = t.mouse == MouseDrag
	case 1003:
		on = t.mouse == MouseMotion
	case 1004:
		on = t.focusEvents
	case 1006:
		on = t.mouseSGR
	case 2004:
		on = t.bracketedPaste
	case 2026:
		on = t.sync
	default:
		return 0
	}
	if on {
		return 1
	}
	return 2
}

func (t *Terminal) setMouse(on bool, m MouseMode) {
	switch {
	case on:
		t.mouse = m
	case t.mouse == m:
		t.mouse = MouseOff
	}
}

// useAlt switches to the alternate screen or back, saving and restoring
// the cursor (1049) and clearing it.
func (t *Terminal) useAlt(on, cursor, clearIt bool) {
	if on == t.altActive {
		return
	}
	if on {
		if cursor {
			t.saveCursor()
		}
		t.altActive = true
		if clearIt {
			t.alt = makeScreen(t.cols, t.rows, t.pen)
		}
		if cursor {
			t.saved[1] = t.saved[0]
		}
		return
	}
	if clearIt {
		t.alt = makeScreen(t.cols, t.rows, Cell{})
	}
	t.altActive = false
	if cursor {
		t.restoreCursor()
	}
}

func (t *Terminal) sgr() {
	p, subs := t.params, t.subs
	if len(p) == 0 {
		p, subs = []int{0}, []bool{false}
	}
	for i := 0; i < len(p); i++ {
		// The subparameters of p[i]: 4:3, 38:2::r:g:b.
		j := i + 1
		for j < len(p) && subs[j] {
			j++
		}
		sub := p[i+1 : j]
		if len(sub) > 0 {
			switch p[i] {
			case 4:
				if sub[0] == 0 {
					t.pen.Attr &^= Underline
				} else {
					t.pen.Attr |= Underline
				}
			case 38, 48, 58:
				if sub[0] == 2 && len(sub) >= 5 {
					sub = append([]int{2}, sub[2:]...) // 2:colorspace:r:g:b
				}
				c, _ := extColor(sub)
				switch p[i] {
				case 38:
					t.pen.Fg = c
				case 48:
					t.pen.Bg = c
				}
			}
			i = j - 1
			continue
		}
		switch v := max(p[i], 0); {
		case v == 0:
			t.pen.Attr, t.pen.Fg, t.pen.Bg = 0, DefaultColor, DefaultColor
		case v == 1:
			t.pen.Attr |= Bold
		case v == 2:
			t.pen.Attr |= Faint
		case v == 3:
			t.pen.Attr |= Italic
		case v == 4 || v == 21:
			t.pen.Attr |= Underline
		case v == 5 || v == 6:
			t.pen.Attr |= Blink
		case v == 7:
			t.pen.Attr |= Inverse
		case v == 8:
			t.pen.Attr |= Hidden
		case v == 9:
			t.pen.Attr |= Strike
		case v == 22:
			t.pen.Attr &^= Bold | Faint
		case v == 23:
			t.pen.Attr &^= Italic
		case v == 24:
			t.pen.Attr &^= Underline
		case v == 25:
			t.pen.Attr &^= Blink
		case v == 27:
			t.pen.Attr &^= Inverse
		case v == 28:
			t.pen.Attr &^= Hidden
		case v == 29:
			t.pen.Attr &^= Strike
		case v >= 30 && v <= 37:
			t.pen.Fg = Indexed(uint8(v - 30))
		case v == 38, v == 48:
			c, used := extColor(p[i+1:])
			i += used
			if v == 38 {
				t.pen.Fg = c
			} else {
				t.pen.Bg = c
			}
		case v == 39:
			t.pen.Fg = DefaultColor
		case v >= 40 && v <= 47:
			t.pen.Bg = Indexed(uint8(v - 40))
		case v == 49:
			t.pen.Bg = DefaultColor
		case v >= 90 && v <= 97:
			t.pen.Fg = Indexed(uint8(v - 90 + 8))
		case v >= 100 && v <= 107:
			t.pen.Bg = Indexed(uint8(v - 100 + 8))
		}
	}
}

// extColor reads the color after 38 or 48: 5;n or 2;r;g;b, and returns
// it with how many parameters it took.
func extColor(p []int) (Color, int) {
	if len(p) == 0 {
		return DefaultColor, 0
	}
	switch p[0] {
	case 5:
		if len(p) >= 2 {
			return Indexed(uint8(min(max(p[1], 0), 255))), 2
		}
		return DefaultColor, 1
	case 2:
		if len(p) >= 4 {
			c := func(v int) uint8 { return uint8(min(max(v, 0), 255)) }
			return RGB(c(p[1]), c(p[2]), c(p[3])), 4
		}
		return DefaultColor, len(p)
	}
	return DefaultColor, 1
}

// maxOSC is the longest OSC kept: room for text a program copies.
const maxOSC = 1 << 20

func (t *Terminal) oscDone() {
	s := string(t.osc)
	num, rest, ok := strings.Cut(s, ";")
	if !ok {
		return
	}
	switch num {
	case "0", "2":
		if len(rest) > 4096 {
			return
		}
		if t.title != rest {
			t.title = rest
			t.titleChanged = t.OnTitle
		}
	case "8":
		t.hyperlink(rest)
	case "10", "11", "12":
		if rest != "?" {
			return // the program cannot change them
		}
		c := map[string]paint.Color{"10": t.fg, "11": t.bg, "12": t.cursorColor}[num]
		r, g, b := c.R(), c.G(), c.B()
		end := "\x1b\\"
		if t.oscBel {
			end = "\a"
		}
		t.reply(fmt.Sprintf("\x1b]%s;rgb:%02x%02x/%02x%02x/%02x%02x%s", num, r, r, g, g, b, b, end))
	case "52":
		// Pc;Pd: which clipboards, then base64 text; "?" would read it.
		_, data, ok := strings.Cut(rest, ";")
		if !ok || data == "?" || t.OnClipboard == nil {
			return
		}
		if b, err := base64.StdEncoding.DecodeString(data); err == nil && utf8.Valid(b) {
			t.clips = append(t.clips, string(b))
		}
	}
}

// hyperlink begins a link to the address after the parameters, or ends
// it if there is none (OSC 8 ; params ; URI).
func (t *Terminal) hyperlink(s string) {
	params, uri, ok := strings.Cut(s, ";")
	if !ok || uri == "" || len(uri) > 2048 {
		t.pen.Link = 0
		return
	}
	// Cells of one link with an id are one link, however they were sent.
	key := uri
	for p := range strings.SplitSeq(params, ":") {
		if id, ok := strings.CutPrefix(p, "id="); ok {
			key = id + "\x00" + uri
		}
	}
	if id, ok := t.linkIDs[key]; ok {
		t.pen.Link = id
		return
	}
	if t.links == nil {
		t.links, t.linkIDs = map[uint16]link{}, map[string]uint16{}
	}
	t.lastLink = t.lastLink%maxLinks + 1
	id := t.lastLink
	if old, ok := t.links[id]; ok {
		delete(t.linkIDs, old.key)
	}
	t.links[id], t.linkIDs[key] = link{uri, key}, id
	t.pen.Link = id
}

func (t *Terminal) reply(s string) {
	if t.replies != nil {
		*t.replies = append(*t.replies, []byte(s))
	}
}
