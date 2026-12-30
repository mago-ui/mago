package terminal

import (
	"regexp"
	"sort"
	"strings"
)

// Match is a place where a search matched, from cell (X0, Y0) to cell
// (X1, Y1), both included. Lines are numbered from the first, as
// Snapshot.Scrolled explains: line Y is Line(Y - Scrolled).
type Match struct{ X0, Y0, X1, Y1 int }

// maxMatches is how many matches Find returns at most.
const maxMatches = 10000

// Find returns where re matches the text of the scrollback and the
// screen, oldest first, at most 10000 matches. Lines that wrap are
// searched as one; empty matches are left out. On the alternate screen
// only the screen is searched, as only it is shown.
func (t *Terminal) Find(re *regexp.Regexp) []Match {
	t.mu.Lock()
	defer t.mu.Unlock()
	var lines []Line
	first := t.scrolled
	if !t.altActive {
		lines = append(lines, t.history...)
		first -= len(t.history)
	}
	lines = append(lines, t.screen()...)
	var out []Match
	var b strings.Builder
	var offs []int     // the byte where each cell's text starts
	var cells [][2]int // and the cell, x and the line's index
	for i := 0; i < len(lines) && len(out) < maxMatches; {
		j := i
		for j < len(lines)-1 && lines[j].Wrapped {
			j++
		}
		b.Reset()
		offs, cells = offs[:0], cells[:0]
		for y := i; y <= j; y++ {
			for x, c := range lines[y].Cells {
				s := c.Text()
				if s == "" {
					continue // the second half of a wide character
				}
				offs = append(offs, b.Len())
				cells = append(cells, [2]int{x, y})
				b.WriteString(s)
			}
		}
		s := strings.TrimRight(b.String(), " ")
		for _, m := range re.FindAllStringIndex(s, maxMatches-len(out)) {
			if m[0] == m[1] {
				continue
			}
			// The cells holding the first and the last byte.
			a := sort.SearchInts(offs, m[0]+1) - 1
			z := sort.SearchInts(offs, m[1]) - 1
			out = append(out, Match{X0: cells[a][0], Y0: first + cells[a][1],
				X1: cells[z][0], Y1: first + cells[z][1]})
		}
		i = j + 1
	}
	return out
}
