package text

import (
	"image"
	"strings"
	"testing"

	"github.com/mago-ui/mago/internal/gpu/soft"
	"github.com/mago-ui/mago/paint"
)

// samples are the paragraphs of spike 1.4.
var samples = []struct {
	name string
	dir  Direction
	lang string
	text string
}{
	{"mixed", LTR, "ru", "Привет, мир! Hello, world. Арабский внутри строки: مرحبا بالعالم 2026 — и снова кириллица. " +
		"中文：你好，世界。日本語：こんにちは、世界！ Emoji: 👍 👍🏽 👨\u200d👩\u200d👧\u200d👦 🇷🇺 ❤️ 🙂 — конец."},
	{"arabic", RTL, "ar", "مرحبا بالعالم! هذا نص عربي مع كلمات English و Русский في الوسط، وأرقام 12345."},
	{"scripts", LTR, "en", "Combining: é (e+◌́), ё (е+◌̈); Devanagari: नमस्ते दुनिया; Thai: สวัสดีชาวโลก; Hebrew: שלום עולם; ligatures: office ffi."},
	{"cjk", LTR, "zh", "中文没有空格，但仍然需要正确换行：这一段文字很长，用来检查按字符断行是否正确工作，并且标点符号“引号”。不应出现在行首。"},
}

func TestSamples(t *testing.T) {
	fs := testFonts(t)
	var items []drawItem
	y := float32(8)
	for _, s := range samples {
		for _, w := range []float32{560, 260} {
			l := fs.Layout(s.text, Params{Style: Style{Size: 16, Language: s.lang}, Width: w, Direction: s.dir})
			x := float32(8)
			if w < 500 {
				x = 590
			}
			items = append(items, at(l, x, y))
			_, h := l.Size()
			if w < 500 {
				y += max(h, 0) + 12
			}
		}
	}
	snapshot(t, "samples", draw(870, int(y)+8, items...))
}

func TestStylesAndAlignment(t *testing.T) {
	fs := testFonts(t)
	text := "Mago draws text — Мaго рисует текст"
	var items []drawItem
	y := float32(8)
	add := func(p Params) {
		l := fs.Layout(text, p)
		items = append(items, at(l, 8, y))
		_, h := l.Size()
		y += h + 8
	}
	for _, w := range []Weight{Light, Regular, Bold} {
		add(Params{Style: Style{Size: 18, Weight: w}})
	}
	add(Params{Style: Style{Size: 18, Italic: true}})
	for _, a := range []Align{Start, Center, End} {
		add(Params{Style: Style{Size: 14, LineHeight: 20}, Width: 300, Align: a})
	}
	add(Params{Style: Style{Size: 14, LineHeight: 20}, Width: 300, Align: Start, Direction: RTL})
	add(Params{Style: Style{Size: 14}, Width: 300, MaxLines: 1, Ellipsis: true})
	add(Params{Style: Style{Size: 14}, Width: 120, MaxLines: 2, Ellipsis: true})
	add(Params{Style: Style{Size: 14}, Width: 160, MaxLines: 1, Ellipsis: true, Direction: RTL})
	snapshot(t, "styles", draw(320, int(y)+8, items...))
}

func TestEmoji(t *testing.T) {
	fs := testFonts(t)
	l := fs.Layout("👍 👍🏽 👨\u200d👩\u200d👧\u200d👦 🇷🇺 🏳️\u200d🌈 ❤️ 🙂 😀 🔥", Params{Style: Style{Size: 40}})
	w, h := l.Size()
	snapshot(t, "emoji", draw(int(w)+16, int(h)+16, at(l, 8, 8)))
}

func TestLineBreaking(t *testing.T) {
	fs := testFonts(t)
	p := Params{Style: Style{Size: 16}, Width: 100}
	l := fs.Layout("aaa bbb ccc ddd", p)
	got := lineTexts(l)
	for _, ln := range got {
		if ln == "" {
			t.Fatalf("empty line in %q", got)
		}
	}
	if len(got) < 2 {
		t.Fatalf("lines %q: expected wrapping at 100 px", got)
	}
	// Trailing spaces stay on the line they end, and do not count.
	for i, ln := range l.Lines() {
		if ln.Width > p.Width+0.01 {
			t.Errorf("line %d (%q) is %.1f wide, limit %v", i, got[i], ln.Width, p.Width)
		}
	}
	// A word wider than the line breaks between graphemes.
	l = fs.Layout("abcdefghijklmnopqrstuvwxyz", Params{Style: Style{Size: 16}, Width: 50})
	if len(l.Lines()) < 3 {
		t.Errorf("long word: %q", lineTexts(l))
	}
	// Hard breaks: \n, \r\n and an empty last line.
	l = fs.Layout("one\r\ntwo\n", Params{Style: Style{Size: 16}})
	if g := lineTexts(l); len(g) != 3 || g[0] != "one" || g[1] != "two" || g[2] != "" {
		t.Errorf("hard breaks: %q", g)
	}
	// CJK breaks between ideographs, and never before "。".
	l = fs.Layout("中文没有空格但仍然需要正确换行。", Params{Style: Style{Size: 16}, Width: 70})
	for _, ln := range lineTexts(l)[1:] {
		if r := []rune(ln); len(r) > 0 && r[0] == '。' {
			t.Errorf("line starts with 。: %q", lineTexts(l))
		}
	}
}

func lineTexts(l *Layout) []string {
	var out []string
	for _, ln := range l.Lines() {
		out = append(out, l.Text()[ln.Start:ln.End])
	}
	return out
}

func TestEllipsis(t *testing.T) {
	fs := testFonts(t)
	l := fs.Layout("The quick brown fox jumps over the lazy dog", Params{Style: Style{Size: 16}, Width: 150, MaxLines: 1, Ellipsis: true})
	if len(l.Lines()) != 1 || !l.Truncated() {
		t.Fatalf("lines %q, truncated %v", lineTexts(l), l.Truncated())
	}
	ln := l.Lines()[0]
	if ln.Width > 150 {
		t.Errorf("ellipsized line is %.1f wide", ln.Width)
	}
	if !ln.ellipsis {
		t.Error("no ellipsis")
	}
	// The last line takes as much as fits, cut inside a word: not just
	// the first word of a label too narrow for two.
	l = fs.Layout("a Фиолетовый", Params{Style: Style{Size: 16}, Width: 70, MaxLines: 1, Ellipsis: true})
	if got := lineTexts(l)[0]; !strings.HasPrefix(got, "a Ф") {
		t.Errorf("narrow label cut to %q", got)
	}
	// Short text is not truncated.
	l = fs.Layout("Short", Params{Style: Style{Size: 16}, Width: 150, MaxLines: 1, Ellipsis: true})
	if l.Truncated() || l.Lines()[0].ellipsis {
		t.Error("short text truncated")
	}
}

// TestBidiOrder checks the visual order of runs in mixed text, the
// number-inside-Arabic case go-text's merged runs got wrong (ADR 0005).
func TestBidiOrder(t *testing.T) {
	fs := testFonts(t)
	// LTR paragraph: "abc ", then Arabic with a number, then " xyz".
	s := "abc مرحبا 123 بالعالم xyz"
	l := fs.Layout(s, Params{Style: Style{Size: 16}})
	runs := l.Lines()[0].runs
	var order []string
	for _, r := range runs {
		order = append(order, s[r.start:r.end])
	}
	// Visual: "abc ", then the Arabic block reversed as a whole: "بالعالم",
	// " ", "123", " ", "مرحبا" — the number stays between the words.
	pos := func(sub string) float32 {
		for _, r := range runs {
			if s[r.start:r.end] == sub || contains(s[r.start:r.end], sub) {
				return r.x0
			}
		}
		t.Fatalf("no run with %q in %q", sub, order)
		return 0
	}
	abc, marhaba, num, alam, xyz := pos("abc"), pos("مرحبا"), pos("123"), pos("بالعالم"), pos("xyz")
	if !(abc < alam && alam < num && num < marhaba && marhaba < xyz) {
		t.Errorf("visual order wrong: abc %.0f, بالعالم %.0f, 123 %.0f, مرحبا %.0f, xyz %.0f (runs %q)", abc, alam, num, marhaba, xyz, order)
	}
}

func contains(s, sub string) bool {
	for i := 0; i+len(sub) <= len(s); i++ {
		if s[i:i+len(sub)] == sub {
			return true
		}
	}
	return false
}

// TestBidiLevelsField fails if go-text stops having the unexported field
// bidiLevels reads (ADR 0005): then numbers in RTL text misplace again.
func TestBidiLevelsField(t *testing.T) {
	lv := bidiLevels([]rune("abc مرحبا 123"), false)
	want := []uint8{0, 0, 0, 0, 1, 1, 1, 1, 1, 1, 2, 2, 2}
	for i := range want {
		if lv[i] != want[i] {
			t.Fatalf("levels %v, want %v", lv, want)
		}
	}
}

func TestReorder(t *testing.T) {
	got := reorder([]uint8{0, 1, 1, 2, 2, 1, 0})
	want := []int{0, 5, 3, 4, 2, 1, 6}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("reorder %v, want %v", got, want)
		}
	}
}

func TestDirectionAuto(t *testing.T) {
	fs := testFonts(t)
	if !fs.Layout("123 שלום", Params{}).RTL() {
		t.Error("Hebrew text after digits is not RTL")
	}
	if fs.Layout("Hi שלום", Params{}).RTL() {
		t.Error("Latin-first text is RTL")
	}
}

func TestFontFallback(t *testing.T) {
	fs := testFonts(t)
	l := fs.Layout("Aب中👍", Params{Style: Style{Size: 16}})
	var fams []string
	for _, r := range l.Lines()[0].runs {
		fams = append(fams, r.face.Family())
	}
	want := map[string]bool{"Noto Sans": true, "Noto Sans Arabic": true, "Noto Sans CJK SC": true, "Noto Color Emoji": true}
	for _, f := range fams {
		delete(want, f)
	}
	if len(want) > 0 {
		t.Errorf("families %q, missing %v", fams, want)
	}
}

func TestDrawRecordsGlyphs(t *testing.T) {
	fs := testFonts(t)
	l := fs.Layout("Hi", Params{Style: Style{Size: 16}})
	var list paint.List
	l.Draw(&list, paint.Pt(10, 10), paint.Solid(paint.RGB(0, 0, 0)))
	n := 0
	for i := range list.Len() {
		if op := list.Op(i); op.Kind == paint.OpGlyphs {
			n += len(op.Glyphs)
		}
	}
	if n != 2 {
		t.Errorf("%d glyphs recorded, want 2", n)
	}
}

func BenchmarkLayoutParagraph(b *testing.B) {
	fs := testFonts(b)
	s := samples[0].text
	b.ReportAllocs()
	for b.Loop() {
		fs.Layout(s, Params{Style: Style{Size: 16}, Width: 300})
	}
}

func BenchmarkLayoutLabel(b *testing.B) {
	fs := testFonts(b)
	b.ReportAllocs()
	for b.Loop() {
		fs.Layout("Save changes", Params{Style: Style{Size: 14}})
	}
}

func BenchmarkDrawParagraph(b *testing.B) {
	fs := testFonts(b)
	l := fs.Layout(samples[0].text, Params{Style: Style{Size: 16}, Width: 300})
	w, h := l.Size()
	var list paint.List
	l.Draw(&list, paint.Pt(0, 0), paint.Solid(0xFF000000))
	tg := soft.NewTarget(int(w)+1, int(h)+1)
	var r soft.Renderer
	all := []image.Rectangle{image.Rect(0, 0, tg.Width, tg.Height)}
	r.Render(tg, &list, all) // fills the glyph cache
	b.ResetTimer()
	for b.Loop() {
		r.Render(tg, &list, all)
	}
}

func BenchmarkEllipsisLong(b *testing.B) {
	fs := testFonts(b)
	s := strings.Repeat("Длинный абзац текста, ", 500)
	for range b.N {
		fs.Layout(s, Params{Style: Style{Size: 14}, Width: 200, MaxLines: 1, Ellipsis: true})
	}
}
