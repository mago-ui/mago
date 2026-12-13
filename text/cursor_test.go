package text

import (
	"testing"

	"github.com/mago-ui/mago/paint"
)

func TestGraphemes(t *testing.T) {
	fs := testFonts(t)
	family := "👨\u200d👩\u200d👧\u200d👦"
	s := "a" + family + "é" + "é" + "🇷🇺" + "👍🏽"
	l := fs.Layout(s, Params{Style: Style{Size: 16}})
	want := []int{0, 1, 1 + len(family), 1 + len(family) + len("é"), 1 + len(family) + len("é") + len("é"),
		1 + len(family) + len("é") + len("é") + len("🇷🇺"), len(s)}
	var got []int
	for i := 0; ; i = l.NextGrapheme(i) {
		got = append(got, i)
		if i == len(s) {
			break
		}
	}
	if !equal(got, want) {
		t.Fatalf("forward %v, want %v", got, want)
	}
	got = got[:0]
	for i := len(s); ; i = l.PrevGrapheme(i) {
		got = append([]int{i}, got...)
		if i == 0 {
			break
		}
	}
	if !equal(got, want) {
		t.Fatalf("backward %v, want %v", got, want)
	}
	if c := l.Clamp(3); c != 1 {
		t.Errorf("Clamp inside the family emoji = %d, want 1", c)
	}
}

func equal(a, b []int) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

// TestCaretRoundTrip: in single-direction text, clicking where the caret
// of an offset is drawn gives that offset back, and carets go left to
// right (LTR) or right to left (RTL) in logical order.
func TestCaretRoundTrip(t *testing.T) {
	fs := testFonts(t)
	for _, c := range []struct {
		text string
		rtl  bool
		w    float32
	}{
		{"Hello, world. Office ffi — привет, мир!", false, 0},
		{"The quick brown fox jumps over the lazy dog", false, 120},
		{"שלום עולם, מה שלומך היום", true, 0},
		{"مرحبا بالعالم هذا نص عربي", true, 100},
		{"中文没有空格但仍然需要正确换行", false, 80},
	} {
		l := fs.Layout(c.text, Params{Style: Style{Size: 16}, Width: c.w})
		prevX, prevLine := float32(0), -1
		for i := 0; ; i = l.NextGrapheme(i) {
			x, top, bot := l.Caret(i)
			k := l.LineOf(i)
			if got := l.IndexAt(x, (top+bot)/2); got != i && (got != l.lineEnd(k) || i != l.Lines()[k].End) {
				// Offsets at a soft line end show at the next line's start.
				if i != l.Lines()[k].Start || k == 0 {
					t.Errorf("%q: IndexAt(Caret(%d)) = %d", c.text, i, got)
				}
			}
			if k == prevLine {
				if !c.rtl && x < prevX-0.01 || c.rtl && x > prevX+0.01 {
					t.Errorf("%q: caret %d at x=%.1f goes back from %.1f", c.text, i, x, prevX)
				}
			}
			prevX, prevLine = x, k
			if i == len(c.text) {
				break
			}
		}
	}
}

// TestLigatureCarets: the "ffi" ligature is one glyph for three letters;
// the carets inside it are spread over its width.
func TestLigatureCarets(t *testing.T) {
	fs := testFonts(t)
	l := fs.Layout("office", Params{Style: Style{Size: 32}})
	var xs []float32
	for i := 0; i <= len("office"); i++ {
		x, _, _ := l.Caret(i)
		xs = append(xs, x)
	}
	for i := 1; i < len(xs); i++ {
		if xs[i] <= xs[i-1] {
			t.Fatalf("carets not increasing: %v", xs)
		}
	}
}

// TestMoveVisual walks the caret right through mixed text: in an LTR
// paragraph it must reach every grapheme boundary exactly once and stop at
// the end.
func TestMoveVisual(t *testing.T) {
	fs := testFonts(t)
	s := "ab שלום cd"
	l := fs.Layout(s, Params{Style: Style{Size: 16}})
	seen := map[int]bool{0: true}
	i := 0
	lastX, _, _ := l.Caret(0)
	for steps := 0; i != len(s) && steps < 50; steps++ {
		i = l.Move(i, 1)
		x, _, _ := l.Caret(i)
		if x <= lastX {
			t.Fatalf("Move right to %d: x %.1f not right of %.1f", i, x, lastX)
		}
		lastX = x
		seen[i] = true
	}
	if i != len(s) {
		t.Fatalf("did not reach the end, stuck at %d", i)
	}
	for b := 0; b <= len(s); b = l.NextGrapheme(b) {
		if !seen[b] && b != 3+len("שלום") && b != 3 { // two offsets share the run boundaries
			t.Errorf("offset %d never visited", b)
		}
		if b == len(s) {
			break
		}
	}
	// In an RTL paragraph, Left moves forward in logical order.
	r := fs.Layout("שלום עולם", Params{Style: Style{Size: 16}})
	if got := r.Move(0, -1); got != r.NextGrapheme(0) {
		t.Errorf("RTL Move left from 0 = %d, want %d", got, r.NextGrapheme(0))
	}
}

func TestWordsAndLines(t *testing.T) {
	fs := testFonts(t)
	s := "Hello, wide world. Привет мир"
	l := fs.Layout(s, Params{Style: Style{Size: 16}, Width: 110})
	if a, b := l.WordAt(9); s[a:b] != "wide" {
		t.Errorf("WordAt(9) = %q", s[a:b])
	}
	if a, b := l.WordAt(5); s[a:b] != "Hello" {
		t.Errorf("WordAt(5) (after the word) = %q", s[a:b])
	}
	if e := l.NextWordEnd(0); s[:e] != "Hello" {
		t.Errorf("NextWordEnd(0) = %d", e)
	}
	if e := l.NextWordStart(0); s[e:e+4] != "wide" {
		t.Errorf("NextWordStart(0) = %d", e)
	}
	if b := l.PrevWordStart(len(s)); s[b:] != "мир" {
		t.Errorf("PrevWordStart(end) = %q", s[b:])
	}
	if len(l.Lines()) < 3 {
		t.Fatalf("lines %q", lineTexts(l))
	}
	// End on a wrapped line stops before the trailing space; Home goes
	// to the line start.
	e := l.LineEnd(0)
	if e != l.Lines()[0].End-1 || s[e-1] == ' ' {
		t.Errorf("LineEnd(0) = %d, line %q", e, lineTexts(l)[0])
	}
	if l.LineOf(e) != 0 {
		t.Errorf("LineEnd(0) is on line %d", l.LineOf(e))
	}
	if st := l.LineStart(l.Lines()[1].Start + 2); st != l.Lines()[1].Start {
		t.Errorf("LineStart = %d", st)
	}
	// Down and back up keeps the column.
	x, _, _ := l.Caret(3)
	d := l.Vertical(3, 1, x)
	if l.LineOf(d) != 1 {
		t.Errorf("Vertical down landed on line %d", l.LineOf(d))
	}
	if u := l.Vertical(d, -1, x); u != 3 {
		t.Errorf("Vertical down then up = %d, want 3", u)
	}
	if u := l.Vertical(3, -1, x); u != 0 {
		t.Errorf("up from the first line = %d", u)
	}
}

func TestSelection(t *testing.T) {
	fs := testFonts(t)
	s := "abc שלום def"
	l := fs.Layout(s, Params{Style: Style{Size: 16}})
	// The whole text is one rectangle as wide as the line.
	rs := l.Selection(0, len(s))
	if len(rs) != 1 || rs[0].W() < l.Lines()[0].Width-0.5 {
		t.Errorf("whole selection %v, line width %.1f", rs, l.Lines()[0].Width)
	}
	// From inside "abc" into the Hebrew word: two separate pieces.
	rs = l.Selection(2, 4+len("של"))
	if len(rs) != 2 {
		t.Errorf("selection across a direction change: %v", rs)
	}
	// Selecting a paragraph break shows a box at the line end.
	m := fs.Layout("ab\ncd", Params{Style: Style{Size: 16}})
	rs = m.Selection(1, 4)
	if len(rs) != 2 || rs[0].X1 <= m.Lines()[0].Width {
		t.Errorf("selection over a break: %v", rs)
	}
}

func TestSelectionSnapshot(t *testing.T) {
	fs := testFonts(t)
	var items []drawItem
	y := float32(8)
	for _, c := range []struct {
		s    string
		a, b int
		dir  Direction
	}{
		{"Select across شلوم lines of wrapped text", 4, 30, LTR},
		{"مرحبا بالعالم English هذا نص", 3, 24, RTL},
	} {
		l := fs.Layout(c.s, Params{Style: Style{Size: 16}, Width: 180, Direction: c.dir})
		it := at(l, 8, y)
		it.sel = l.Selection(c.a, c.b)
		it.caret = c.b
		items = append(items, it)
		_, h := l.Size()
		y += h + 12
	}
	snapshot(t, "selection", draw(200, int(y), items...))
}

func TestEmptyText(t *testing.T) {
	fs := testFonts(t)
	l := fs.Layout("", Params{Style: Style{Size: 16, LineHeight: 24}})
	if len(l.Lines()) != 1 {
		t.Fatalf("%d lines", len(l.Lines()))
	}
	if _, h := l.Size(); h != 24 {
		t.Errorf("height %v", h)
	}
	x, top, bot := l.Caret(0)
	if x != 0 || top != 0 || bot != 24 {
		t.Errorf("caret %v %v %v", x, top, bot)
	}
	if l.IndexAt(50, 50) != 0 || l.NextGrapheme(0) != 0 || l.PrevGrapheme(0) != 0 || l.Move(0, 1) != 0 {
		t.Error("navigation in empty text moved")
	}
	if len(l.Selection(0, 0)) != 0 {
		t.Error("empty selection has rectangles")
	}
	var list paint.List
	l.Draw(&list, paint.Pt(0, 0), paint.Solid(0xFF000000))
	// RTL empty text puts the caret at the right of the box.
	r := fs.Layout("", Params{Style: Style{Size: 16}, Width: 100, Direction: RTL})
	if x, _, _ := r.Caret(0); x != 100 {
		t.Errorf("RTL empty caret x = %v", x)
	}
}
