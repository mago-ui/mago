package terminal

import (
	"math"
	"net/url"
	"regexp"
	"sort"
	"strings"
	"unicode"

	"github.com/mago-ui/mago/paint"
	"github.com/mago-ui/mago/text"
	"github.com/mago-ui/mago/theme"
	"github.com/mago-ui/mago/ui"
	"github.com/mago-ui/mago/ui/key"
)

// Palette is the colors of a View.
type Palette struct {
	Foreground, Background paint.Color
	Cursor                 paint.Color
	Selection              paint.Color // drawn under the text
	// Match and CurrentMatch mark what a search found, under the text;
	// if zero, the cursor color shows through.
	Match, CurrentMatch paint.Color
	// ANSI are the 16 standard and bright colors.
	ANSI [16]paint.Color
}

// ansi is the 16 colors of GNOME's terminals, readable on light and
// dark backgrounds alike.
var ansi = [16]paint.Color{
	paint.Hex(0x171421), paint.Hex(0xC01C28), paint.Hex(0x26A269), paint.Hex(0xA2734C),
	paint.Hex(0x12488B), paint.Hex(0xA347BA), paint.Hex(0x2AA1B3), paint.Hex(0xD0CFCC),
	paint.Hex(0x5E5C64), paint.Hex(0xF66151), paint.Hex(0x33DA7A), paint.Hex(0xE9AD0C),
	paint.Hex(0x2A7BDE), paint.Hex(0xC061CB), paint.Hex(0x33C7DE), paint.Hex(0xFFFFFF),
}

// ThemePalette returns the palette that fits an M3 theme: its lowest
// surface and text color, the primary color for the cursor and the
// selection, and the standard 16 colors.
func ThemePalette(t *theme.Theme) Palette {
	c := &t.Colors
	return Palette{Foreground: c.OnSurface, Background: c.SurfaceContainerLowest, Cursor: c.Primary,
		Selection: c.Primary.WithAlpha(0.3), Match: c.Tertiary.WithAlpha(0.3),
		CurrentMatch: c.Tertiary.WithAlpha(0.7), ANSI: ansi}
}

// color resolves a cell color.
func (p *Palette) color(c Color, fg bool, a Attr) paint.Color {
	if c == DefaultColor {
		if fg {
			return p.Foreground
		}
		return p.Background
	}
	if r, g, b, ok := c.RGB(); ok {
		return paint.RGBA(r, g, b, 255)
	}
	i, _ := c.Index()
	switch {
	case i < 8 && fg && a&Bold != 0:
		return p.ANSI[i+8] // bold brightens the standard colors
	case i < 16:
		return p.ANSI[i]
	case i < 232:
		i -= 16
		level := func(v uint8) uint8 {
			if v == 0 {
				return 0
			}
			return 55 + v*40
		}
		return paint.RGBA(level(i/36), level(i/6%6), level(i%6), 255)
	}
	g := 8 + (i-232)*10
	return paint.RGBA(g, g, g, 255)
}

// colors returns the text and background colors of a cell.
func (p *Palette) colors(c Cell) (fg, bg paint.Color) {
	fg, bg = p.color(c.Fg, true, c.Attr), p.color(c.Bg, false, c.Attr)
	if c.Attr&Inverse != 0 {
		fg, bg = bg, fg
	}
	if c.Attr&Hidden != 0 {
		fg = bg
	}
	if c.Attr&Faint != 0 {
		fg = fg.WithAlpha(0.6)
	}
	return fg, bg
}

// View shows a Terminal as a grid of a monospace font and sends what the
// user types to the program through OnInput. It fills the space given,
// as many cells as fit, and resizes the terminal to them, telling the
// program through OnResize.
//
// Keys go to the program as xterm sends them, Tab and Escape too. The
// view keeps Ctrl+Shift+C and Ctrl+Shift+V (Command+C and Command+V on
// macOS) and Shift+Insert to copy and paste, Shift+Page Up and Page Down
// to scroll back; the wheel scrolls back too. A drag selects (a double
// click a word, a triple click a line), unless the program takes the
// mouse, when Shift+drag still selects. Control acts on the selection
// and searches from outside. Hyperlinks a program prints (OSC 8) are
// underlined under the pointer and open with Ctrl+click (Command+click
// on macOS) through OnLink.
type View struct {
	Term     *Terminal
	Label    string
	Family   string  // the font: "monospace" by default
	Size     float32 // the font size: 14 by default
	Palette  *Palette
	Padding  float32 // around the grid: 4 by default
	OnInput  func([]byte)
	OnResize func(cols, rows int)
	// OnPaste, if set, gets the text of every paste before it goes to
	// the program, and sends it if it returns true. An application that
	// asks before pasting several lines returns false and, if the user
	// agrees, sends it with Control.SendPaste.
	OnPaste func(string) bool
	// Control, if set, lets the application act on the view: give the
	// same one in every build.
	Control *Control
	// OnLink opens a hyperlink the user clicked. It gets only addresses
	// whose scheme is one of LinkSchemes: http, https and mailto if
	// there are none. A program decides where its links lead, so a
	// scheme that runs something on this computer should not be added.
	OnLink      func(url string)
	LinkSchemes []string
}

// NewElement implements ui.Node.
func (View) NewElement() ui.Element { return &viewElem{} }

// pos is a cell, its line numbered from the first (see
// Snapshot.Scrolled), which output does not move.
type pos struct{ x, y int }

type viewElem struct {
	n            View
	pal          Palette
	style        text.Style
	cellW, cellH float32
	pad          float32
	fonts        *text.Fonts
	snap         Snapshot // as of the last paint
	scroll       int      // lines scrolled back from the bottom
	scrollFrac   float32
	sel          struct {
		on, active bool // there is a selection; a drag is making one
		anchor     pos
		head       pos
		unit       int // 1 cells, 2 words, 3 lines
	}
	mouseDown int    // the button reported down, or -1
	skipText  string // text the key press already sent (Alt+key)
	preedit   string
	focused   bool
	layouts   map[runKey]*text.Layout
	find      struct {
		re      *regexp.Regexp // nil when not searching
		matches []Match
		cur     int    // the current match, or -1
		changed uint64 // Snapshot.Changed when they were found
	}
	scrolled int // Snapshot.Scrolled at the last paint
	control  *Control
	hover    paint.Point // where the pointer is
	link     uint16      // the link under the pointer, or 0
}

type runKey struct {
	s    string
	attr Attr
}

func (e *viewElem) Update(cx *ui.Ctx, n ui.Node) {
	e.n = n.(View)
	if e.layouts == nil {
		e.layouts, e.mouseDown, e.find.cur = map[runKey]*text.Layout{}, -1, -1
	}
	if e.n.Palette != nil {
		e.pal = *e.n.Palette
	} else {
		e.pal = ThemePalette(theme.Of(cx))
	}
	if e.pal.Match == 0 {
		e.pal.Match = e.pal.Cursor.WithAlpha(0.3)
	}
	if e.pal.CurrentMatch == 0 {
		e.pal.CurrentMatch = e.pal.Cursor.WithAlpha(0.7)
	}
	fam := e.n.Family
	if fam == "" {
		fam = "monospace"
	}
	size := e.n.Size
	if size <= 0 {
		size = 14
	}
	st := text.Style{Family: fam, Size: size}
	e.fonts = cx.Env().Fonts
	if st != e.style {
		e.style = st
		clear(e.layouts)
		m := e.fonts.Layout("M", text.Params{Style: st})
		w, h := m.Size()
		e.cellW, e.cellH = w, float32(math.Ceil(float64(h)))
		cx.Relayout()
	}
	e.pad = e.n.Padding
	if e.pad <= 0 {
		e.pad = 4
	}
	if e.control != e.n.Control {
		if e.control != nil && e.control.e == e {
			e.control.e, e.control.cx = nil, nil
		}
		e.control = e.n.Control
	}
	if e.control != nil {
		e.control.e, e.control.cx = e, cx
	}
	if e.n.Term != nil {
		e.n.Term.SetColors(e.pal.Foreground, e.pal.Background, e.pal.Cursor)
	}
	e.focused = cx.Focused()
	cx.SetFocusable(true)
	cx.SetCursor(ui.CursorText)
	if e.link != 0 {
		cx.SetCursor(ui.CursorPointer)
	}
	rows := 0
	if e.n.Term != nil {
		_, rows = e.n.Term.Size()
	}
	kids := make([]ui.Node, rows)
	for i := range kids {
		kids[i] = viewRow{e: e, i: i}
	}
	cx.SetChildren(kids...)
}

// Unmount implements ui.Unmounter: the Control lets go.
func (e *viewElem) Unmount(*ui.Ctx) {
	if e.control != nil && e.control.e == e {
		e.control.e, e.control.cx = nil, nil
	}
}

func (e *viewElem) Layout(cx *ui.Ctx, c ui.Constraints) ui.Size {
	sz := c.Max
	if sz.W >= ui.Inf {
		sz.W = 80*e.cellW + 2*e.pad
	}
	if sz.H >= ui.Inf {
		sz.H = 24*e.cellH + 2*e.pad
	}
	sz = c.Constrain(sz)
	if e.n.Term == nil || e.cellW <= 0 {
		return sz
	}
	cols := max(int((sz.W-2*e.pad)/e.cellW), 1)
	rows := max(int((sz.H-2*e.pad)/e.cellH), 1)
	if oc, or := e.n.Term.Size(); oc != cols || or != rows {
		e.n.Term.Resize(cols, rows)
		if oc != cols {
			// The lines wrapped again: what was selected and found
			// moved.
			e.sel.on, e.sel.active = false, false
			if e.find.re != nil {
				e.snap = e.n.Term.Snapshot()
				e.search()
				e.find.cur = len(e.find.matches) - 1
			}
		}
		if f := e.n.OnResize; f != nil {
			ui.Update(func() { f(cols, rows) }) // not in the middle of a frame
		}
		cx.Rebuild() // a child per row
	}
	for i := range cx.Len() {
		k := cx.Child(i)
		k.Layout(ui.Tight(ui.Size{W: sz.W - 2*e.pad, H: e.cellH}))
		k.Place(paint.Pt(e.pad, e.pad+float32(i)*e.cellH))
	}
	return sz
}

func (e *viewElem) Paint(cx *ui.Ctx, l *paint.List) {
	sz := cx.Size()
	l.FillRect(paint.XYWH(0, 0, sz.W, sz.H), paint.Solid(e.pal.Background))
	if e.n.Term == nil {
		return
	}
	e.snap = e.n.Term.Snapshot()
	if e.scroll > 0 {
		// Scrolled back, the view stays on its lines as output comes.
		e.scroll += e.snap.Scrolled - e.scrolled
	}
	e.scrolled = e.snap.Scrolled
	if e.snap.AltScreen {
		e.scroll = 0
	}
	e.scroll = min(e.scroll, e.snap.HistoryLen)
	cx.PaintChildren(l)
	// Where in the scrollback the view is.
	if e.scroll > 0 && e.snap.HistoryLen > 0 {
		total := float32(e.snap.HistoryLen + e.snap.Rows)
		h := max(sz.H*float32(e.snap.Rows)/total, 24)
		y := (sz.H - h) * float32(e.snap.HistoryLen-e.scroll) / float32(e.snap.HistoryLen)
		l.FillRRect(paint.RoundRect(paint.XYWH(sz.W-6, y, 4, h), 2), paint.Solid(e.pal.Foreground.WithAlpha(0.4)))
	}
}

// line returns the Terminal line shown on row i.
func (e *viewElem) line(i int) int { return i - e.scroll }

// abs turns a Terminal line into a position numbered from the first
// line, and back.
func (e *viewElem) abs(x, y int) pos     { return pos{x, y + e.snap.Scrolled} }
func (e *viewElem) rel(p pos) (int, int) { return p.x, p.y - e.snap.Scrolled }

// lineText returns the text of Terminal line y.
func (e *viewElem) lineText(y int) string {
	var b strings.Builder
	for _, c := range e.n.Term.Line(y).Cells {
		b.WriteString(c.Text())
	}
	return b.String()
}

// search finds the matches of the search again.
func (e *viewElem) search() {
	e.find.matches = e.n.Term.Find(e.find.re)
	e.find.changed = e.snap.Changed
	e.find.cur = min(e.find.cur, len(e.find.matches)-1)
}

// reveal scrolls the current match into view, to the middle if it is
// out of it.
func (e *viewElem) reveal() {
	if e.find.cur < 0 || e.find.cur >= len(e.find.matches) {
		return
	}
	y := e.find.matches[e.find.cur].Y0 - e.snap.Scrolled // a Terminal line
	if y >= -e.scroll && y < e.snap.Rows-e.scroll {
		return
	}
	e.scroll = min(max(e.snap.Rows/2-y, 0), e.snap.HistoryLen)
	e.scrolled = e.snap.Scrolled
}

// cellAt returns the cell under a point of the view, clamped to the grid.
func (e *viewElem) cellAt(p paint.Point) (x, y int) {
	x = int((p.X - e.pad) / e.cellW)
	y = int((p.Y - e.pad) / e.cellH)
	return min(max(x, 0), max(e.snap.Cols-1, 0)), min(max(y, 0), max(e.snap.Rows-1, 0))
}

// selected returns the selection in order, start before end.
func (e *viewElem) selected() (a, b pos, ok bool) {
	if !e.sel.on {
		return pos{}, pos{}, false
	}
	a, b = e.sel.anchor, e.sel.head
	if b.y < a.y || b.y == a.y && b.x < a.x {
		a, b = b, a
	}
	switch e.sel.unit {
	case 2: // words
		a.x = e.wordEdge(a, -1)
		b.x = e.wordEdge(b, 1)
	case 3: // lines
		a.x, b.x = 0, max(e.snap.Cols-1, 0)
	}
	return a, b, true
}

// wordEdge returns the x where the word around p ends, going dir.
func (e *viewElem) wordEdge(p pos, dir int) int {
	_, y := e.rel(p)
	cells := e.n.Term.Line(y).Cells
	isWord := func(x int) bool {
		if x < 0 || x >= len(cells) {
			return false
		}
		r := cells[x].R
		return r != 0 && !unicode.IsSpace(r) && !strings.ContainsRune("()[]{}<>'\"`|;,", r)
	}
	x := p.x
	if !isWord(x) {
		return x
	}
	for isWord(x + dir) {
		x += dir
	}
	return x
}

func (e *viewElem) send(b []byte) {
	if len(b) > 0 && e.n.OnInput != nil {
		e.n.OnInput(b)
	}
}

// selection returns the selected text.
func (e *viewElem) selection() string {
	a, b, ok := e.selected()
	if !ok {
		return ""
	}
	ax, ay := e.rel(a)
	bx, by := e.rel(b)
	return strings.TrimRight(e.n.Term.Text(ax, ay, bx, by), "\n")
}

func (e *viewElem) copySelection(cx *ui.Ctx) bool {
	s := e.selection()
	if s == "" {
		return false
	}
	_ = cx.Env().Clipboard.WriteText(s)
	return true
}

func (e *viewElem) paste(cx *ui.Ctx) {
	s, err := cx.Env().Clipboard.ReadText()
	if err != nil || s == "" {
		return
	}
	if e.n.OnPaste != nil && !e.n.OnPaste(s) {
		return
	}
	e.sendPaste(s)
}

// sendPaste sends s to the program as a paste.
func (e *viewElem) sendPaste(s string) {
	if s == "" {
		return
	}
	s = strings.ReplaceAll(strings.ReplaceAll(s, "\r\n", "\r"), "\n", "\r")
	if e.snap.BracketedPaste {
		// The paste cannot end the bracket early.
		s = "\x1b[200~" + strings.ReplaceAll(s, "\x1b", "") + "\x1b[201~"
	}
	e.scroll = 0
	e.send([]byte(s))
}

func (e *viewElem) Event(cx *ui.Ctx, ev ui.Event) bool {
	if e.n.Term == nil {
		return false
	}
	switch ev := ev.(type) {
	case ui.KeyEvent:
		if !ev.Pressed {
			return false
		}
		return e.key(cx, ev)
	case ui.TextEvent:
		if ev.Text == e.skipText {
			e.skipText = ""
			return true
		}
		e.skipText = ""
		e.scroll, e.preedit = 0, ""
		e.send([]byte(ev.Text))
		cx.Redraw()
		return true
	case ui.PreeditEvent:
		e.preedit = ev.Text
		cx.Redraw()
		return true
	case ui.PointerEvent:
		return e.pointer(cx, ev)
	case ui.ScrollEvent:
		return e.wheel(cx, ev)
	case ui.FocusEvent:
		e.focused = ev.Focused
		if e.snap.FocusEvents {
			if ev.Focused {
				e.send([]byte("\x1b[I"))
			} else {
				e.send([]byte("\x1b[O"))
			}
		}
		cx.Redraw()
	}
	return false
}

func (e *viewElem) key(cx *ui.Ctx, ev ui.KeyEvent) bool {
	mac := cx.Env().Behavior.OS == "darwin"
	mods := ev.Mods &^ (key.ModCapsLock | key.ModNumLock)
	copyKey, pasteKey := key.ModCtrl|key.ModShift, key.ModCtrl|key.ModShift
	if mac {
		copyKey, pasteKey = key.ModSuper, key.ModSuper
	}
	switch {
	case mods == copyKey && ev.Is('c', key.C):
		e.copySelection(cx)
		return true
	case mods == pasteKey && ev.Is('v', key.V), mods == key.ModShift && ev.Key == key.Insert:
		e.paste(cx)
		return true
	case mods == key.ModShift && (ev.Key == key.PageUp || ev.Key == key.PageDown):
		page := max(e.snap.Rows-1, 1)
		if ev.Key == key.PageDown {
			page = -page
		}
		e.scroll = min(max(e.scroll+page, 0), e.snap.HistoryLen)
		cx.Redraw()
		return true
	}
	b := EncodeKey(ev, e.snap, !mac)
	if b == nil {
		return false
	}
	if mods&key.ModAlt != 0 && !mac && ev.Rune >= 0x20 && ev.Rune < 0x7f {
		r := ev.Rune
		if mods&key.ModShift != 0 {
			r = unicode.ToUpper(r)
		}
		e.skipText = string(r) // the text event of the same key
	}
	e.scroll = 0
	e.send(b)
	cx.Redraw()
	return true
}

// mouseTaken reports whether the program gets the pointer events.
func (e *viewElem) mouseTaken(ev ui.PointerEvent) bool {
	return e.snap.Mouse != MouseOff && ev.Mods&key.ModShift == 0
}

// linkAt returns the hyperlink in the cell under p, or 0.
func (e *viewElem) linkAt(p paint.Point) uint16 {
	if e.n.Term == nil || e.cellW <= 0 {
		return 0
	}
	x, y := e.cellAt(p)
	cells := e.n.Term.Line(e.line(y)).Cells
	if x >= len(cells) {
		return 0
	}
	if c := cells[x]; c.Link != 0 && (c.R != 0 || c.Width == 0) {
		return c.Link
	}
	return 0
}

// openLink opens link id through OnLink if its scheme is allowed.
func (e *viewElem) openLink(id uint16) bool {
	u := e.n.Term.Link(id)
	if u == "" || e.n.OnLink == nil || !e.linkAllowed(u) {
		return false
	}
	e.n.OnLink(u)
	return true
}

func (e *viewElem) linkAllowed(u string) bool {
	p, err := url.Parse(u)
	if err != nil || p.Scheme == "" {
		return false
	}
	schemes := e.n.LinkSchemes
	if len(schemes) == 0 {
		schemes = []string{"http", "https", "mailto"}
	}
	for _, s := range schemes {
		if strings.EqualFold(s, p.Scheme) {
			return true
		}
	}
	return false
}

// linkMods are the modifiers of a click that opens a link.
func linkMods(cx *ui.Ctx, m key.Modifiers) bool {
	m &^= key.ModCapsLock | key.ModNumLock | key.ModShift
	if cx.Env().Behavior.OS == "darwin" {
		return m == key.ModSuper
	}
	return m == key.ModCtrl
}

func (e *viewElem) pointer(cx *ui.Ctx, ev ui.PointerEvent) bool {
	x, y := e.cellAt(ev.Pos)
	mods := ui.KeyEvent{Mods: ev.Mods}
	if ev.Kind == ui.PointerMove || ev.Kind == ui.PointerPress || ev.Kind == ui.PointerLeave {
		e.hover = ev.Pos
		l := uint16(0)
		if ev.Kind != ui.PointerLeave {
			l = e.linkAt(ev.Pos)
		}
		if l != e.link {
			e.link = l
			cx.SetCursor(ui.CursorText)
			if l != 0 {
				cx.SetCursor(ui.CursorPointer)
			}
			cx.Redraw()
		}
	}
	switch ev.Kind {
	case ui.PointerPress:
		cx.Focus()
		if ev.Button == ui.ButtonLeft && e.link != 0 && linkMods(cx, ev.Mods) && !e.mouseTaken(ev) &&
			e.openLink(e.link) {
			return true
		}
		if e.mouseTaken(ev) {
			b := map[ui.Buttons]int{ui.ButtonLeft: 0, ui.ButtonMiddle: 1, ui.ButtonRight: 2}[ev.Button]
			e.mouseDown = b
			e.send(mouseReport(b, x, y, false, e.snap.MouseSGR, mods))
			return true
		}
		if ev.Button != ui.ButtonLeft {
			return ev.Button == ui.ButtonMiddle && e.pasteMiddle(cx)
		}
		p := e.abs(x, e.line(y))
		e.sel.on, e.sel.active, e.sel.anchor, e.sel.head = ev.Clicks > 1, true, p, p
		e.sel.unit = min(max(ev.Clicks, 1), 3)
		cx.Redraw()
		return true
	case ui.PointerMove:
		if e.mouseDown >= 0 && e.snap.Mouse >= MouseDrag || e.snap.Mouse == MouseMotion && e.mouseTaken(ev) {
			b := 3 // no button
			if e.mouseDown >= 0 {
				b = e.mouseDown
			}
			e.send(mouseReport(b+32, x, y, false, e.snap.MouseSGR, mods))
			return true
		}
		if e.sel.active && ev.Buttons&ui.ButtonLeft != 0 {
			e.sel.head, e.sel.on = e.abs(x, e.line(y)), true
			cx.Redraw()
			return true
		}
	case ui.PointerRelease, ui.PointerCancel:
		if e.mouseDown >= 0 {
			e.send(mouseReport(e.mouseDown, x, y, true, e.snap.MouseSGR, mods))
			e.mouseDown = -1
			return true
		}
		if e.sel.active {
			e.sel.active = false
			e.offerPrimary(cx)
			return true
		}
	}
	return false
}

// offerPrimary puts what was selected on the primary selection, where
// there is one.
func (e *viewElem) offerPrimary(cx *ui.Ctx) {
	if p := cx.Env().Primary; p != nil {
		if s := e.selection(); s != "" {
			_ = p.WriteText(s)
		}
	}
}

// pasteMiddle pastes on a middle click, as X11 terminals do: the
// primary selection, or the clipboard where there is none.
func (e *viewElem) pasteMiddle(cx *ui.Ctx) bool {
	if cx.Env().Behavior.OS != "linux" {
		return false
	}
	if p := cx.Env().Primary; p != nil {
		if s, err := p.ReadText(); err == nil && s != "" {
			if e.n.OnPaste == nil || e.n.OnPaste(s) {
				e.sendPaste(s)
			}
		}
		return true
	}
	e.paste(cx)
	return true
}

func (e *viewElem) wheel(cx *ui.Ctx, ev ui.ScrollEvent) bool {
	e.scrollFrac += ev.Delta.Y / e.cellH
	lines := int(e.scrollFrac)
	if lines == 0 {
		return true
	}
	e.scrollFrac -= float32(lines)
	x, y := e.cellAt(ev.Pos)
	switch {
	case e.snap.Mouse != MouseOff && ev.Mods&key.ModShift == 0:
		b := 65
		if lines < 0 {
			b = 64
		}
		for range min(abs(lines), 10) {
			e.send(mouseReport(b, x, y, false, e.snap.MouseSGR, ui.KeyEvent{Mods: ev.Mods}))
		}
	case e.snap.AltScreen:
		// A full-screen program without the mouse: the wheel is arrows.
		k := key.Down
		if lines < 0 {
			k = key.Up
		}
		for range min(abs(lines), 10) {
			e.send(EncodeKey(ui.KeyEvent{Key: k, Pressed: true}, e.snap, true))
		}
	default:
		e.scroll = min(max(e.scroll-lines, 0), e.snap.HistoryLen)
		cx.Redraw()
	}
	return true
}

func abs(v int) int {
	if v < 0 {
		return -v
	}
	return v
}

// Semantics implements ui.Semanticer: a multiline text field whose value
// is the screen's text.
func (e *viewElem) Semantics(*ui.Ctx) ui.Semantics {
	s := ui.Semantics{Role: ui.RoleTextField, Label: e.n.Label, Multiline: true}
	if e.n.Term != nil {
		s.Value = e.n.Term.String()
	}
	return s
}

// TextInput implements ui.TextInputter: the input method's window opens
// at the cursor.
func (e *viewElem) TextInput(*ui.Ctx) ui.TextInputState {
	r := paint.XYWH(e.pad+float32(e.snap.CursorX)*e.cellW, e.pad+float32(e.snap.CursorY)*e.cellH, e.cellW, e.cellH)
	return ui.TextInputState{Kind: ui.InputText, Caret: r}
}

// layout returns the layout of a run of text in a style, cached.
func (e *viewElem) layout(s string, a Attr) *text.Layout {
	k := runKey{s, a & (Bold | Italic)}
	if l := e.layouts[k]; l != nil {
		return l
	}
	if len(e.layouts) > 4096 {
		clear(e.layouts)
	}
	st := e.style
	if a&Bold != 0 {
		st.Weight = text.Bold
	}
	st.Italic = a&Italic != 0
	l := e.fonts.Layout(s, text.Params{Style: st})
	e.layouts[k] = l
	return l
}

// viewRow is a row of the grid: each its own element, so that output
// redraws only the rows it changed.
type viewRow struct {
	e *viewElem
	i int
}

func (viewRow) NewElement() ui.Element { return &viewRowElem{} }

type viewRowElem struct{ n viewRow }

func (r *viewRowElem) Update(_ *ui.Ctx, n ui.Node) { r.n = n.(viewRow) }

func (r *viewRowElem) Layout(_ *ui.Ctx, c ui.Constraints) ui.Size { return c.Min }

func (r *viewRowElem) Paint(_ *ui.Ctx, l *paint.List) {
	e := r.n.e
	y := e.line(r.n.i)
	line := e.n.Term.Line(y)
	cw, ch := e.cellW, e.cellH
	// Backgrounds that are not the terminal's, and the selection.
	for x := 0; x < len(line.Cells); {
		_, bg := e.pal.colors(line.Cells[x])
		j := x + 1
		for j < len(line.Cells) {
			if _, b := e.pal.colors(line.Cells[j]); b != bg {
				break
			}
			j++
		}
		if bg != e.pal.Background {
			l.FillRect(paint.XYWH(float32(x)*cw, 0, float32(j-x)*cw, ch), paint.Solid(bg))
		}
		x = j
	}
	if e.find.re != nil {
		e.paintMatches(l, line, e.abs(0, y).y)
	}
	if a, b, ok := e.selected(); ok {
		p := e.abs(0, y).y
		if p >= a.y && p <= b.y {
			x0, x1 := 0, len(line.Cells)-1
			if p == a.y {
				x0 = a.x
			}
			if p == b.y {
				x1 = b.x
			}
			if x1 >= x0 {
				l.FillRect(paint.XYWH(float32(x0)*cw, 0, float32(x1-x0+1)*cw, ch), paint.Solid(e.pal.Selection))
			}
		}
	}
	cursorHere := e.scroll == 0 && y == e.snap.CursorY && e.snap.CursorVisible && e.preedit == ""
	cur := e.snap.CursorX
	if cursorHere && e.focused && e.snap.CursorShape == CursorBlock {
		w := cw
		if cur < len(line.Cells) && line.Cells[cur].Width == 2 {
			w *= 2
		}
		l.FillRect(paint.XYWH(float32(cur)*cw, 0, w, ch), paint.Solid(e.pal.Cursor))
	}
	// The text, in runs of one style; a run whose glyphs do not keep to
	// the grid (a fallback font, a wide character) is drawn cell by cell.
	for x := 0; x < len(line.Cells); {
		c := line.Cells[x]
		fg, _ := e.pal.colors(c)
		if cursorHere && e.focused && x == cur && e.snap.CursorShape == CursorBlock {
			fg = e.pal.Background
		}
		j := x + 1
		var b strings.Builder
		b.WriteString(c.Text())
		for j < len(line.Cells) {
			d := line.Cells[j]
			f, _ := e.pal.colors(d)
			if d.Attr != c.Attr || f != fg || cursorHere && e.focused && j == cur {
				break
			}
			b.WriteString(d.Text())
			j++
		}
		s := b.String()
		if strings.TrimSpace(s) != "" {
			e.drawRun(l, line.Cells[x:j], s, float32(x)*cw, c.Attr, fg)
		}
		if c.Attr&(Underline|Strike) != 0 {
			if c.Attr&Underline != 0 {
				l.FillRect(paint.XYWH(float32(x)*cw, ch-2, float32(j-x)*cw, 1), paint.Solid(fg))
			}
			if c.Attr&Strike != 0 {
				l.FillRect(paint.XYWH(float32(x)*cw, ch/2, float32(j-x)*cw, 1), paint.Solid(fg))
			}
		}
		x = j
	}
	if e.link != 0 {
		for x, c := range line.Cells {
			if c.Link == e.link {
				fg, _ := e.pal.colors(c)
				l.FillRect(paint.XYWH(float32(x)*cw, ch-2, cw, 1), paint.Solid(fg))
			}
		}
	}
	if !cursorHere && e.preedit != "" && e.scroll == 0 && y == e.snap.CursorY {
		lay := e.layout(e.preedit, Underline)
		w, _ := lay.Size()
		x := float32(cur) * cw
		l.FillRect(paint.XYWH(x, 0, w, ch), paint.Solid(e.pal.Background))
		lay.Draw(l, paint.Pt(x, 0), paint.Solid(e.pal.Foreground))
		l.FillRect(paint.XYWH(x, ch-2, w, 1), paint.Solid(e.pal.Foreground))
	}
	if cursorHere && (!e.focused || e.snap.CursorShape != CursorBlock) {
		x := float32(cur) * cw
		switch {
		case !e.focused:
			l.StrokeRRect(paint.RoundRect(paint.XYWH(x+0.5, 0.5, cw-1, ch-1), 0), paint.Stroke{Width: 1}, paint.Solid(e.pal.Cursor))
		case e.snap.CursorShape == CursorBar:
			l.FillRect(paint.XYWH(x, 0, 2, ch), paint.Solid(e.pal.Cursor))
		default:
			l.FillRect(paint.XYWH(x, ch-2, cw, 2), paint.Solid(e.pal.Cursor))
		}
	}
}

// paintMatches marks the search's matches on line n.
func (e *viewElem) paintMatches(l *paint.List, line Line, n int) {
	ms := e.find.matches
	i := sort.Search(len(ms), func(i int) bool { return ms[i].Y1 >= n })
	for ; i < len(ms) && ms[i].Y0 <= n; i++ {
		m := ms[i]
		x0, x1 := 0, len(line.Cells)-1
		if m.Y0 == n {
			x0 = m.X0
		}
		if m.Y1 == n {
			x1 = m.X1
			if x1 >= 0 && x1 < len(line.Cells) && line.Cells[x1].Width == 2 {
				x1++
			}
		}
		if x1 < x0 {
			continue
		}
		c := e.pal.Match
		if i == e.find.cur {
			c = e.pal.CurrentMatch
		}
		l.FillRect(paint.XYWH(float32(x0)*e.cellW, 0, float32(x1-x0+1)*e.cellW, e.cellH), paint.Solid(c))
	}
}

// drawRun draws a run of cells starting at x.
func (e *viewElem) drawRun(l *paint.List, cells []Cell, s string, x float32, a Attr, fg paint.Color) {
	cw, ch := e.cellW, e.cellH
	lay := e.layout(s, a)
	w, h := lay.Size()
	n := 0
	for _, c := range cells {
		n += int(c.Width)
	}
	dy := (ch - h) / 2
	box := false
	for _, c := range cells {
		box = box || isBox(c.R)
	}
	if !box && abs32(w-float32(n)*cw) <= 0.5 {
		lay.Draw(l, paint.Pt(x, dy), paint.Solid(fg))
		return
	}
	for i, c := range cells {
		if c.R == 0 {
			continue
		}
		if isBox(c.R) {
			drawBox(l, c.R, x+float32(i)*cw, cw, ch, fg)
			continue
		}
		cl := e.layout(c.Text(), a)
		gw, gh := cl.Size()
		span := float32(max(int(c.Width), 1)) * cw
		cl.Draw(l, paint.Pt(x+float32(i)*cw+(span-gw)/2, (ch-gh)/2), paint.Solid(fg))
	}
}

func abs32(v float32) float32 {
	if v < 0 {
		return -v
	}
	return v
}
