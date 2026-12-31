// Package terminal is a terminal emulator and its widget: the xterm
// escape sequences most programs use (cursor movement, colors in 16, 256
// and 24-bit, scroll regions, the alternate screen, mouse and paste
// modes, synchronized output, hyperlinks, color queries and copying to
// the clipboard if the application allows it), a screen with scrollback, and View, which draws it as a grid
// of a monospace font and turns keys, the mouse and pastes into the
// bytes programs expect.
//
// A Terminal is fed with the output of a program (Write, from any
// goroutine) and answers it through OnReply; a View shows it and sends
// what the user types through OnInput:
//
//	term := terminal.New(80, 24)
//	go io.Copy(term, session.Stdout)
//	terminal.View{Term: term, OnInput: func(b []byte) { session.Stdin.Write(b) },
//		OnResize: func(cols, rows int) { session.WindowChange(rows, cols) }}
//
// The package is experimental (x/): its API may change.
package terminal

import (
	"unicode"

	"golang.org/x/text/width"
)

// Color is a cell color: the default, one of the 256 indexed colors, or
// a 24-bit one.
type Color uint32

// DefaultColor is the terminal's foreground or background.
const DefaultColor Color = 0

const rgbFlag = 1 << 24

// Indexed returns indexed color i: 0–7 the standard colors, 8–15 the
// bright ones, then the 6×6×6 cube and 24 grays.
func Indexed(i uint8) Color { return Color(i) + 1 }

// RGB returns a 24-bit color.
func RGB(r, g, b uint8) Color { return rgbFlag | Color(r)<<16 | Color(g)<<8 | Color(b) }

// Index reports the index of an indexed color.
func (c Color) Index() (uint8, bool) {
	if c >= 1 && c <= 256 {
		return uint8(c - 1), true
	}
	return 0, false
}

// RGB reports the components of a 24-bit color.
func (c Color) RGB() (r, g, b uint8, ok bool) {
	if c&rgbFlag == 0 {
		return 0, 0, 0, false
	}
	return uint8(c >> 16), uint8(c >> 8), uint8(c), true
}

// Attr is a set of text attributes.
type Attr uint8

// Attributes.
const (
	Bold Attr = 1 << iota
	Faint
	Italic
	Underline
	Blink
	Inverse
	Hidden
	Strike
)

// Cell is a character cell of the screen.
type Cell struct {
	// R is the character, 0 for an empty cell. A wide character takes
	// two cells: the second has R 0 and Width 0.
	R rune
	// Comb holds up to two combining marks that follow R, 0 if none;
	// more are dropped. No pointers: the garbage collector need not
	// look at the cells of the scrollback.
	Comb  [2]rune
	Fg    Color
	Bg    Color
	Width uint8
	Attr  Attr
	// Link is the hyperlink the cell is part of (OSC 8), 0 for none:
	// Terminal.Link returns its address.
	Link uint16
}

// Text returns the cell's character with its marks, or a space.
func (c Cell) Text() string {
	if c.R == 0 {
		if c.Width == 0 {
			return ""
		}
		return " "
	}
	if c.Comb[0] == 0 {
		return string(c.R)
	}
	if c.Comb[1] == 0 {
		return string([]rune{c.R, c.Comb[0]})
	}
	return string([]rune{c.R, c.Comb[0], c.Comb[1]})
}

// Line is a row of cells.
type Line struct {
	Cells []Cell
	// Wrapped is set when the text runs on into the next line: it was
	// cut by the right margin, not by a newline.
	Wrapped bool
}

// blank returns an empty cell in the colors of pen, as erasing leaves
// them (background color erase).
func blank(pen Cell) Cell { return Cell{Width: 1, Bg: pen.Bg} }

func newLine(cols int, pen Cell) Line {
	l := Line{Cells: make([]Cell, cols)}
	b := blank(pen)
	for i := range l.Cells {
		l.Cells[i] = b
	}
	return l
}

// runeWidth returns how many cells r takes: 0 for combining marks and
// controls, 2 for East Asian wide and fullwidth characters.
func runeWidth(r rune) int {
	switch {
	case r < 0x20 || r == 0x7f:
		return 0
	case r < 0x300:
		return 1
	case unicode.Is(unicode.Mn, r) || unicode.Is(unicode.Me, r) || r == 0x200d:
		return 0
	}
	switch width.LookupRune(r).Kind() {
	case width.EastAsianWide, width.EastAsianFullwidth:
		return 2
	}
	return 1
}

// decGraphics maps the DEC special graphics set (ESC ( 0) to Unicode
// line drawing, for 0x60–0x7e.
var decGraphics = []rune("◆▒␉␌␍␊°±␤␋┘┐┌└┼⎺⎻─⎼⎽├┤┴┬│≤≥π≠£·")
