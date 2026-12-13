package text

import (
	"slices"
	"sort"
	"unicode/utf8"

	"github.com/mago-ui/mago/paint"
)

// Offsets are byte offsets into the text. Between two lines of a wrapped
// paragraph one offset is both the end of a line and the start of the next;
// it belongs to the next line (downstream affinity), as in browsers.

// LineOf returns the index of the line holding offset i.
func (l *Layout) LineOf(i int) int {
	n := len(l.lines)
	k := sort.Search(n, func(k int) bool { return l.lines[k].Start > i }) - 1
	return min(max(k, 0), n-1)
}

// Caret returns where the caret at offset i is drawn: x and the line's
// top and bottom.
func (l *Layout) Caret(i int) (x, top, bottom float32) {
	if len(l.lines) == 0 {
		return 0, 0, 0
	}
	i = l.Clamp(i)
	ln := &l.lines[l.LineOf(i)]
	return l.caretX(ln, i), ln.Top, ln.Bottom
}

// caretX returns the caret x of offset i on line ln.
func (l *Layout) caretX(ln *Line, i int) float32 {
	if len(ln.runs) == 0 {
		return ln.X
	}
	// The grapheme starting at i, if the line has it.
	for k := range ln.runs {
		r := &ln.runs[k]
		if r.ellipsis || i < r.start || i >= r.end {
			continue
		}
		for _, c := range r.clusters {
			if i >= c.start && i < c.end {
				return l.edge(r, c, i)
			}
		}
	}
	// The end of the line: after the logically last run.
	var last *run
	for k := range ln.runs {
		r := &ln.runs[k]
		if !r.ellipsis && r.end <= i && (last == nil || r.end > last.end) {
			last = r
		}
	}
	if last == nil {
		return ln.X
	}
	if last.rtl() {
		return last.x0
	}
	return last.x1
}

// edge returns the x of offset i, a grapheme boundary inside cluster c of
// run r. A cluster holding several graphemes (a ligature like "ffi") is
// divided evenly between them.
func (l *Layout) edge(r *run, c cluster, i int) float32 {
	n, k := l.graphemesIn(c.start, c.end, i)
	f := float32(k) / float32(n)
	if r.rtl() {
		return c.x1 - f*(c.x1-c.x0)
	}
	return c.x0 + f*(c.x1-c.x0)
}

// graphemesIn returns how many graphemes [a, b) holds and how many of
// them come before offset i.
func (l *Layout) graphemesIn(a, b, i int) (n, k int) {
	lo, _ := slices.BinarySearch(l.graphemes, a)
	for j := lo; j < len(l.graphemes) && l.graphemes[j] < b; j++ {
		n++
		if l.graphemes[j] < i {
			k++
		}
	}
	return max(n, 1), k
}

// Clamp moves i into the text and back to a grapheme boundary.
func (l *Layout) Clamp(i int) int {
	i = min(max(i, 0), len(l.text))
	if len(l.graphemes) == 0 {
		return i
	}
	k, found := slices.BinarySearch(l.graphemes, i)
	if found {
		return i
	}
	if k == 0 {
		return l.graphemes[0]
	}
	// Inside a grapheme or a paragraph break ("\r\n"): go back.
	return l.graphemes[k-1]
}

// IndexAt returns the offset whose caret is closest to point (x, y).
func (l *Layout) IndexAt(x, y float32) int {
	if len(l.lines) == 0 {
		return 0
	}
	k := sort.Search(len(l.lines), func(k int) bool { return l.lines[k].Bottom > y })
	k = min(k, len(l.lines)-1)
	return l.indexInLine(k, x)
}

func (l *Layout) indexInLine(k int, x float32) int {
	ln := &l.lines[k]
	best, bestD := l.lineEnd(k), float32(-1)
	try := func(off int, cx float32) {
		d := abs32(cx - x)
		if bestD < 0 || d < bestD {
			best, bestD = off, d
		}
	}
	if len(ln.runs) == 0 {
		return ln.Start
	}
	for ri := range ln.runs {
		r := &ln.runs[ri]
		if r.ellipsis {
			try(ln.End, r.x0)
			try(ln.End, r.x1)
			continue
		}
		for _, c := range r.clusters {
			if x < c.x0-1 && bestD >= 0 && c.x0-x > bestD || x > c.x1+1 && bestD >= 0 && x-c.x1 > bestD {
				continue
			}
			for _, off := range l.boundaries(c.start, c.end) {
				try(off, l.boundaryX(r, c, off))
			}
		}
	}
	if best == ln.End {
		best = l.lineEnd(k)
	}
	return best
}

// boundaries returns the grapheme boundaries in [a, b], ends included.
func (l *Layout) boundaries(a, b int) []int {
	out := []int{a}
	lo, _ := slices.BinarySearch(l.graphemes, a+1)
	for j := lo; j < len(l.graphemes) && l.graphemes[j] < b; j++ {
		out = append(out, l.graphemes[j])
	}
	return append(out, b)
}

// boundaryX is edge for any boundary of c, its end included.
func (l *Layout) boundaryX(r *run, c cluster, off int) float32 {
	if off >= c.end {
		if r.rtl() {
			return c.x0
		}
		return c.x1
	}
	return l.edge(r, c, off)
}

// lineEnd returns the offset End puts the caret at on line k: the line end,
// or, where the paragraph wraps, before the trailing spaces, since the
// line end is the next line's start.
func (l *Layout) lineEnd(k int) int {
	ln := &l.lines[k]
	if k+1 < len(l.lines) && l.lines[k+1].Start == ln.End {
		e := ln.End
		for e > ln.Start {
			r, n := utf8.DecodeLastRuneInString(l.text[:e])
			if !isSpace(r) {
				break
			}
			e -= n
		}
		if e == ln.End { // wrapped inside a word
			e = l.PrevGrapheme(e)
		}
		return max(e, ln.Start)
	}
	return ln.End
}

func abs32(v float32) float32 {
	if v < 0 {
		return -v
	}
	return v
}

// Selection returns the rectangles that highlight [a, b): one per
// visual piece per line. A selected line break shows as a space-wide box
// at the line's end.
func (l *Layout) Selection(a, b int) []paint.Rect {
	if a > b {
		a, b = b, a
	}
	var out []paint.Rect
	for k := range l.lines {
		ln := &l.lines[k]
		if ln.End < a || ln.Start > b || ln.Start == b && b > a {
			continue
		}
		var xs [][2]float32
		for ri := range ln.runs {
			r := &ln.runs[ri]
			if r.ellipsis {
				continue
			}
			for _, c := range r.clusters {
				s, e := max(a, c.start), min(b, c.end)
				if s >= e {
					continue
				}
				x0, x1 := l.boundaryX(r, c, s), l.boundaryX(r, c, e)
				xs = append(xs, [2]float32{min(x0, x1), max(x0, x1)})
			}
		}
		// The paragraph break after the line.
		if b > ln.End && (k+1 == len(l.lines) || l.lines[k+1].Start > ln.End) {
			w := l.params.Size / 3
			if ln.RTL {
				x := l.caretX(ln, ln.End)
				xs = append(xs, [2]float32{x - w, x})
			} else {
				x := l.caretX(ln, ln.End)
				xs = append(xs, [2]float32{x, x + w})
			}
		}
		slices.SortFunc(xs, func(p, q [2]float32) int {
			switch {
			case p[0] < q[0]:
				return -1
			case p[0] > q[0]:
				return 1
			}
			return 0
		})
		for i := 0; i < len(xs); i++ {
			x0, x1 := xs[i][0], xs[i][1]
			for i+1 < len(xs) && xs[i+1][0] <= x1+0.5 {
				x1 = max(x1, xs[i+1][1])
				i++
			}
			out = append(out, paint.Rect{X0: x0, Y0: ln.Top, X1: x1, Y1: ln.Bottom})
		}
	}
	return out
}

// NextGrapheme returns the next grapheme boundary after i.
func (l *Layout) NextGrapheme(i int) int {
	k, found := slices.BinarySearch(l.graphemes, i)
	if found {
		k++
	}
	if k < len(l.graphemes) {
		return l.graphemes[k]
	}
	return len(l.text)
}

// PrevGrapheme returns the grapheme boundary before i.
func (l *Layout) PrevGrapheme(i int) int {
	k, _ := slices.BinarySearch(l.graphemes, i)
	if k > 0 {
		return l.graphemes[k-1]
	}
	return 0
}

// WordAt returns the word holding offset i, or the grapheme there when i
// is not in a word: what a double click selects.
func (l *Layout) WordAt(i int) (start, end int) {
	for _, w := range l.words {
		if w[0] <= i && i < w[1] {
			return w[0], w[1]
		}
	}
	// At the end of a word, before a non-word grapheme.
	for _, w := range l.words {
		if w[1] == i && (i == len(l.text) || !l.inWord(i)) {
			return w[0], w[1]
		}
	}
	return i, l.NextGrapheme(i)
}

func (l *Layout) inWord(i int) bool {
	for _, w := range l.words {
		if w[0] <= i && i < w[1] {
			return true
		}
	}
	return false
}

// NextWordEnd returns the end of the word after i, or the text end:
// Option+Right on macOS, Ctrl+Right on Linux.
func (l *Layout) NextWordEnd(i int) int {
	for _, w := range l.words {
		if w[1] > i {
			return w[1]
		}
	}
	return len(l.text)
}

// NextWordStart returns the start of the next word after i, or the text
// end: Ctrl+Right on Windows.
func (l *Layout) NextWordStart(i int) int {
	for _, w := range l.words {
		if w[0] > i {
			return w[0]
		}
	}
	return len(l.text)
}

// PrevWordStart returns the start of the word before i, or 0.
func (l *Layout) PrevWordStart(i int) int {
	for k := len(l.words) - 1; k >= 0; k-- {
		if l.words[k][0] < i {
			return l.words[k][0]
		}
	}
	return 0
}

// LineStart returns the start of the line holding i: Home.
func (l *Layout) LineStart(i int) int {
	if len(l.lines) == 0 {
		return 0
	}
	return l.lines[l.LineOf(i)].Start
}

// LineEnd returns where End puts the caret on the line holding i.
func (l *Layout) LineEnd(i int) int {
	if len(l.lines) == 0 {
		return 0
	}
	return l.lineEnd(l.LineOf(i))
}

// Vertical moves from offset i by dl lines (negative up), keeping the
// horizontal position x (the caret x where vertical movement began).
// Past the first or last line it goes to the text start or end.
func (l *Layout) Vertical(i, dl int, x float32) int {
	if len(l.lines) == 0 {
		return 0
	}
	k := l.LineOf(l.Clamp(i)) + dl
	switch {
	case k < 0:
		return 0
	case k >= len(l.lines):
		return len(l.text)
	}
	return l.indexInLine(k, x)
}

// Move moves from offset i one grapheme to the right (dir > 0) or left
// on screen, which in bidirectional text is not the logical neighbor.
// At the end of a line it continues on the line before or after,
// depending on the paragraph direction.
func (l *Layout) Move(i, dir int) int {
	if len(l.lines) == 0 {
		return 0
	}
	i = l.Clamp(i)
	k := l.LineOf(i)
	ln := &l.lines[k]
	cur := l.caretX(ln, i)
	best, bestX := -1, float32(0)
	for ri := range ln.runs {
		r := &ln.runs[ri]
		if r.ellipsis {
			continue
		}
		for _, c := range r.clusters {
			for _, off := range l.boundaries(c.start, c.end) {
				if off == i || l.LineOf(off) != k && off != ln.End {
					continue
				}
				x := l.caretXOn(k, off)
				if dir > 0 && x > cur+0.01 && (best < 0 || x < bestX) ||
					dir < 0 && x < cur-0.01 && (best < 0 || x > bestX) {
					best, bestX = off, x
				}
			}
		}
	}
	if best >= 0 {
		return best
	}
	// Off the line's visual end.
	forward := (dir > 0) != ln.RTL
	if forward {
		if k+1 < len(l.lines) {
			return l.lines[k+1].Start
		}
		return len(l.text)
	}
	if k > 0 {
		return l.lineEnd(k - 1)
	}
	return 0
}

// caretXOn is the caret x of offset off drawn on line k, which for the
// line end of a wrapped line differs from Caret.
func (l *Layout) caretXOn(k, off int) float32 { return l.caretX(&l.lines[k], off) }
