// Spike 1.4: can pure Go shape, wrap and render mixed-script text?
//
// Pipeline: system font scan (fontscan) → bidi/script/font segmentation
// (shaping.Segmenter) → HarfBuzz port (shaping.HarfbuzzShaper) → line
// wrapping (shaping.LineWrapper) → our own rasterization: outlines through
// golang.org/x/image/vector, color emoji through a small COLRv1 renderer
// (colr.go), bitmap emoji (CBDT/sbix PNG) through image/png.
//
// Usage: go run ./text [-out dir] [-size px]
package main

import (
	"bytes"
	"flag"
	"fmt"
	"image"
	"image/color"
	"image/draw"
	"image/png"
	"io"
	"log"
	"os"
	"path/filepath"
	"reflect"
	"runtime"
	"slices"
	"strings"
	"time"
	"unicode"

	"github.com/go-text/typesetting/bidi"
	"github.com/go-text/typesetting/di"
	"github.com/go-text/typesetting/font"
	ot "github.com/go-text/typesetting/font/opentype"
	"github.com/go-text/typesetting/fontscan"
	"github.com/go-text/typesetting/language"
	"github.com/go-text/typesetting/shaping"
	xdraw "golang.org/x/image/draw"
	"golang.org/x/image/math/fixed"
	"golang.org/x/image/vector"
)

// sample is one test paragraph rendered at several widths.
type sample struct {
	name string
	dir  di.Direction // paragraph base direction
	lang language.Language
	text string
}

var samples = []sample{
	{"mixed-ltr", di.DirectionLTR, "ru", "Привет, мир! Hello, world. " +
		"Арабский внутри строки: مرحبا بالعالم 2026 — и снова кириллица. " +
		"中文：你好，世界。日本語：こんにちは、世界！한국어: 안녕하세요. " +
		"Emoji: 👍 👍🏽 👨‍👩‍👧‍👦 🇷🇺 🏳️‍🌈 ❤️ 🙂 — конец."},
	{"arabic-rtl", di.DirectionRTL, "ar", "مرحبا بالعالم! هذا نص عربي مع كلمات English و Русский في الوسط، وأرقام 12345. 👋"},
	{"combining", di.DirectionLTR, "en", "Combining: é (e+◌́), ñ, ё (е+◌̈); Devanagari: नमस्ते दुनिया; Thai: สวัสดีชาวโลก; ligatures: office ffi."},
	{"emoji-big", di.DirectionLTR, "en", "😀🥰🔥🌈🍑🫠🎨🧪🌍🐙"},
	{"cjk-wrap", di.DirectionLTR, "zh", "中文没有空格，但仍然需要正确换行：这一段文字很长，用来检查按字符断行是否正确工作，并且标点符号“引号”。不应出现在行首。"},
}

func main() {
	outDir := flag.String("out", "out", "output directory for PNG files")
	size := flag.Float64("size", 22, "font size in pixels")
	only := flag.String("only", "", "render only samples whose name contains this")
	flag.Parse()
	if *only != "" {
		samples = slices.DeleteFunc(samples, func(s sample) bool { return !strings.Contains(s.name, *only) })
	}
	log.SetFlags(0)

	if err := os.MkdirAll(*outDir, 0o755); err != nil {
		log.Fatal(err)
	}

	t0 := time.Now()
	fm := fontscan.NewFontMap(log.New(io.Discard, "", 0))
	cache, err := os.UserCacheDir()
	if err != nil {
		cache = os.TempDir()
	}
	if err := fm.UseSystemFonts(filepath.Join(cache, "mago-spikes")); err != nil {
		log.Fatal(err)
	}
	// An explicit fallback chain: fontscan's automatic fallback picks the first
	// font covering a rune (Droid, Symbola, monospace CJK), which looks wrong.
	fm.SetQuery(fontscan.Query{Families: fallbackChain[runtime.GOOS]})
	log.Printf("font index: %v", time.Since(t0).Round(time.Millisecond))

	for _, s := range samples {
		for _, width := range []int{900, 420} {
			t := time.Now()
			img, stats := renderParagraph(fm, s, width, float32(*size))
			name := filepath.Join(*outDir, fmt.Sprintf("%s-%d.png", s.name, width))
			if err := writePNG(name, img); err != nil {
				log.Fatal(err)
			}
			log.Printf("%-22s %4d lines, %3d runs, fonts: %s (%v)", filepath.Base(name), stats.lines, stats.runs,
				strings.Join(stats.fonts, ", "), time.Since(t).Round(time.Millisecond))
		}
	}
}

// fallbackChain lists, per OS, the UI font first and then one font per
// script, in the order fontscan should try them. Without it fontscan falls
// back to whatever covers a rune first: Verdana for Latin and MS Gothic for
// Chinese on Windows 10. Han is Simplified Chinese first, as on Linux; picking
// by the text's language is a separate step (ADR 0005).
var fallbackChain = map[string][]string{
	"linux": {
		"Roboto", "Noto Sans", "Noto Sans Arabic", "Noto Sans Devanagari", "Noto Sans Thai",
		"Noto Sans CJK SC", "Noto Color Emoji", "sans-serif",
	},
	"windows": {
		"Segoe UI", "Nirmala UI", "Leelawadee UI", "Microsoft YaHei UI", "Microsoft YaHei",
		"Yu Gothic UI", "Malgun Gothic", "Segoe UI Emoji", "Segoe UI Symbol", "sans-serif",
	},
	"darwin": {
		"Helvetica Neue", "Geeza Pro", "Kohinoor Devanagari", "Thonburi", "PingFang SC",
		"Hiragino Sans", "Apple SD Gothic Neo", "Apple Color Emoji", "sans-serif",
	},
}

type stats struct {
	lines, runs int
	fonts       []string
}

func renderParagraph(fm *fontscan.FontMap, s sample, width int, size float32) (*image.RGBA, stats) {
	text := []rune(s.text)
	input := shaping.Input{
		Text:      text,
		RunStart:  0,
		RunEnd:    len(text),
		Direction: s.dir,
		Size:      fixed.Int26_6(size * 64),
		Language:  s.lang,
	}
	// Split by exact bidi level first (see bidiLevels), then let the Segmenter
	// split each level run by script and font.
	levels := bidiLevels(text, s.dir)
	var seg shaping.Segmenter
	var runs []shaping.Input
	for start := 0; start < len(text); {
		end := start + 1
		for end < len(text) && levels[end] == levels[start] {
			end++
		}
		sub := input
		sub.RunStart, sub.RunEnd = start, end
		sub.Direction = di.DirectionLTR
		if levels[start]%2 == 1 {
			sub.Direction = di.DirectionRTL
		}
		runs = append(runs, seg.Split(sub, fm)...)
		start = end
	}
	runs = moveSpacesToPrimary(runs, fm.ResolveFace(' '))

	var shaper shaping.HarfbuzzShaper
	outs := make([]shaping.Output, len(runs))
	var st stats
	for i, r := range runs {
		outs[i] = shaper.Shape(r)
		family, _ := fm.FontMetadata(r.Face.Font)
		if !slices.Contains(st.fonts, family) {
			st.fonts = append(st.fonts, family)
		}
	}
	st.runs = len(outs)

	const margin = 16
	var wrapper shaping.LineWrapper
	// The wrapper's own trailing-space trim detects whitespace by zero ink
	// width, which also matches COLRv1 emoji (empty base outline) and zeroes
	// their advance. Trim by rune class instead.
	lines, _ := wrapper.WrapParagraph(shaping.WrapConfig{Direction: s.dir, DisableTrailingWhitespaceTrim: true},
		width-2*margin, text, shaping.NewSliceIterator(outs))
	for _, line := range lines {
		trimTrailingSpaces(line, text)
	}
	st.lines = len(lines)

	// Line height = max ascent + descent + gap among runs of the line.
	type lineMetrics struct{ ascent, height float32 }
	metrics := make([]lineMetrics, len(lines))
	total := float32(2 * margin)
	for i, line := range lines {
		var asc, desc, gap fixed.Int26_6
		for _, run := range line {
			asc = max(asc, run.LineBounds.Ascent)
			desc = min(desc, run.LineBounds.Descent)
			gap = max(gap, run.LineBounds.Gap)
		}
		metrics[i] = lineMetrics{f(asc), f(asc - desc + gap)}
		total += metrics[i].height
	}

	img := image.NewRGBA(image.Rect(0, 0, width, int(total)+1))
	draw.Draw(img, img.Bounds(), image.White, image.Point{}, draw.Src)
	// Debug guides: margins.
	guide := color.RGBA{0xE0, 0xE0, 0xF0, 0xFF}
	for y := range img.Bounds().Dy() {
		img.Set(margin, y, guide)
		img.Set(width-margin, y, guide)
	}

	r := &glyphRenderer{dst: img, fg: color.RGBA{0x1D, 0x1B, 0x20, 0xFF}}
	y := float32(margin)
	for i, line := range lines {
		baseline := y + metrics[i].ascent
		// Runs are drawn in visual order; for RTL paragraphs align right.
		// LineWrapper's VisualIndex only knows run directions, not bidi levels,
		// so numbers inside RTL text in an LTR paragraph land on the wrong side.
		// Reorder by UBA rule L2 using the real embedding levels instead.
		line = reorderL2(line, levels)
		var lineWidth fixed.Int26_6
		for _, run := range line {
			lineWidth += run.Advance
		}
		x := float32(margin)
		if s.dir == di.DirectionRTL {
			x = float32(width-margin) - f(lineWidth)
		}
		for _, run := range line {
			if os.Getenv("SPIKE_DEBUG") != "" {
				log.Printf("  x=%6.1f adv=%6.1f dir=%v %q", x, f(run.Advance), run.Direction, string(text[run.Runes.Offset:run.Runes.Offset+run.Runes.Count]))
			}
			x = r.drawRun(run, x, baseline)
		}
		y += metrics[i].height
	}
	return img, st
}

// glyphRenderer draws shaped runs into an RGBA image.
type glyphRenderer struct {
	dst     *image.RGBA
	fg      color.RGBA
	rast    vector.Rasterizer
	maskBuf []uint8
}

func (r *glyphRenderer) drawRun(run shaping.Output, x, baseline float32) float32 {
	face := run.Face
	scale := f(run.Size) / float32(face.Upem())
	for _, g := range run.Glyphs {
		gx := x + f(g.XOffset)
		gy := baseline - f(g.YOffset)
		switch data := face.GlyphData(g.GlyphID).(type) {
		case font.GlyphOutline:
			r.fillOutline(data, gx, gy, scale)
		case font.GlyphColor:
			drawColorGlyph(r.dst, face, data, g, gx, gy, scale, r.fg)
		case font.GlyphBitmap:
			r.drawBitmap(data, g, gx, gy)
		case font.GlyphSVG:
			r.fillOutline(data.Outline, gx, gy, scale) // SVG glyphs: fallback outline only
		}
		x += f(g.Advance)
	}
	return x
}

// fillOutline rasterizes a glyph outline at (x, baseline) with the foreground color.
func (r *glyphRenderer) fillOutline(o font.GlyphOutline, x, baseline, scale float32) {
	if len(o.Segments) == 0 {
		return
	}
	minX, minY, maxX, maxY := outlineBounds(o, x, baseline, scale)
	b := image.Rect(int(minX)-1, int(minY)-1, int(maxX)+2, int(maxY)+2).Intersect(r.dst.Bounds())
	if b.Empty() {
		return
	}
	r.rast.Reset(b.Dx(), b.Dy())
	ox, oy := float32(b.Min.X), float32(b.Min.Y)
	pathOutline(&r.rast, o, func(p ot.SegmentPoint) (float32, float32) {
		return x + p.X*scale - ox, baseline - p.Y*scale - oy
	})
	// The rasterizer's fast path assumes Stride == width, so the mask is a
	// tightly packed view over a reusable buffer, not a SubImage.
	n := b.Dx() * b.Dy()
	if cap(r.maskBuf) < n {
		r.maskBuf = make([]uint8, n)
	}
	m := &image.Alpha{Pix: r.maskBuf[:n], Stride: b.Dx(), Rect: image.Rect(0, 0, b.Dx(), b.Dy())}
	clear(m.Pix)
	r.rast.Draw(m, m.Rect, image.Opaque, image.Point{})
	draw.DrawMask(r.dst, b, image.NewUniform(r.fg), image.Point{}, m, image.Point{}, draw.Over)
}

// drawBitmap draws a PNG bitmap glyph (CBDT/sbix) scaled to the glyph box.
func (r *glyphRenderer) drawBitmap(bm font.GlyphBitmap, g shaping.Glyph, x, baseline float32) {
	if bm.Format != font.PNG {
		return
	}
	src, err := png.Decode(bytes.NewReader(bm.Data))
	if err != nil {
		return
	}
	dstRect := image.Rect(int(x+f(g.XBearing)), int(baseline-f(g.YBearing)),
		int(x+f(g.XBearing+g.Width)), int(baseline-f(g.YBearing+g.Height)))
	xdraw.CatmullRom.Scale(r.dst, dstRect, src, src.Bounds(), draw.Over, nil)
}

func pathOutline(z *vector.Rasterizer, o font.GlyphOutline, tr func(ot.SegmentPoint) (float32, float32)) {
	open := false
	for _, s := range o.Segments {
		switch s.Op {
		case ot.SegmentOpMoveTo:
			if open {
				z.ClosePath()
			}
			z.MoveTo(tr(s.Args[0]))
			open = true
		case ot.SegmentOpLineTo:
			z.LineTo(tr(s.Args[0]))
		case ot.SegmentOpQuadTo:
			x1, y1 := tr(s.Args[0])
			x2, y2 := tr(s.Args[1])
			z.QuadTo(x1, y1, x2, y2)
		case ot.SegmentOpCubeTo:
			x1, y1 := tr(s.Args[0])
			x2, y2 := tr(s.Args[1])
			x3, y3 := tr(s.Args[2])
			z.CubeTo(x1, y1, x2, y2, x3, y3)
		}
	}
	if open {
		z.ClosePath()
	}
}

func outlineBounds(o font.GlyphOutline, x, baseline, scale float32) (minX, minY, maxX, maxY float32) {
	minX, minY, maxX, maxY = 1e9, 1e9, -1e9, -1e9
	for _, s := range o.Segments {
		for _, p := range s.ArgsSlice() {
			px, py := x+p.X*scale, baseline-p.Y*scale
			minX, maxX = min(minX, px), max(maxX, px)
			minY, maxY = min(minY, py), max(maxY, py)
		}
	}
	return
}

func f(v fixed.Int26_6) float32 { return float32(v) / 64 }

func writePNG(name string, img image.Image) error {
	file, err := os.Create(name)
	if err != nil {
		return err
	}
	if err := png.Encode(file, img); err != nil {
		file.Close()
		return err
	}
	return file.Close()
}

// bidiLevels returns the UBA embedding level of every rune.
//
// go-text's bidi.Runs merges adjacent runs of the same direction (levels 0
// and 2 become one LTR run reporting level 2), which breaks reordering of
// numbers inside RTL text. The exact levels are in the unexported field
// Runs.levels; the spike reads it with reflect. Product code needs an
// upstream accessor (or a fork of the bidi package).
func bidiLevels(text []rune, dir di.Direction) []bidi.Level {
	def := bidi.LeftToRight
	if dir == di.DirectionRTL {
		def = bidi.RightToLeft
	}
	var p bidi.Paragraph
	runs := p.Segment(text, def)
	levels := make([]bidi.Level, len(text))
	raw := reflect.ValueOf(runs).FieldByName("levels")
	if raw.IsValid() && raw.Len() == len(text) {
		for i := range levels {
			levels[i] = bidi.Level(raw.Index(i).Int())
		}
		return levels
	}
	for i := range runs.NumRuns() { // fallback: merged runs
		r := runs.Run(i)
		for j := r.Start; j < r.End; j++ {
			levels[j] = r.Level
		}
	}
	return levels
}

// reorderL2 returns the runs of a line (in logical order) in visual order:
// from the highest level down to the lowest odd level, reverse every
// maximal sequence of runs at that level or higher.
func reorderL2(line shaping.Line, levels []bidi.Level) shaping.Line {
	out := slices.Clone(line)
	slices.SortFunc(out, func(a, b shaping.Output) int { return a.Runes.Offset - b.Runes.Offset })
	lv := make([]bidi.Level, len(out))
	var highest, lowestOdd bidi.Level = 0, 127
	for i, r := range out {
		lv[i] = levels[r.Runes.Offset]
		highest = max(highest, lv[i])
		if lv[i]%2 == 1 {
			lowestOdd = min(lowestOdd, lv[i])
		}
	}
	for level := highest; level >= lowestOdd && level > 0; level-- {
		for i := 0; i < len(out); {
			if lv[i] < level {
				i++
				continue
			}
			j := i
			for j < len(out) && lv[j] >= level {
				j++
			}
			slices.Reverse(out[i:j])
			slices.Reverse(lv[i:j])
			i = j
		}
	}
	return out
}

// moveSpacesToPrimary re-assigns whitespace inside color-font runs to the
// primary face. The Segmenter keeps spaces in the current face to avoid
// needless run breaks, but the emoji font's space is a full em wide.
func moveSpacesToPrimary(runs []shaping.Input, primary *font.Face) []shaping.Input {
	if primary == nil {
		return runs
	}
	out := make([]shaping.Input, 0, len(runs))
	for _, r := range runs {
		if r.Face == primary || r.Face.COLR == nil && r.Face.CPAL == nil {
			out = append(out, r)
			continue
		}
		for start := r.RunStart; start < r.RunEnd; {
			space := unicode.IsSpace(r.Text[start])
			end := start + 1
			for end < r.RunEnd && unicode.IsSpace(r.Text[end]) == space {
				end++
			}
			sub := r
			sub.RunStart, sub.RunEnd = start, end
			if space {
				sub.Face = primary
			}
			out = append(out, sub)
			start = end
		}
	}
	return out
}

// trimTrailingSpaces zeroes the advance of glyphs for whitespace at the
// logical end of the line.
func trimTrailingSpaces(line shaping.Line, text []rune) {
	end := 0
	for _, r := range line {
		end = max(end, r.Runes.Offset+r.Runes.Count)
	}
	start := end
	for start > 0 && unicode.IsSpace(text[start-1]) {
		start--
	}
	if start == end {
		return
	}
	for i := range line {
		run := &line[i]
		changed := false
		for j := range run.Glyphs {
			if run.Glyphs[j].TextIndex() >= start {
				run.Glyphs[j].Advance, run.Glyphs[j].XAdvance = 0, 0
				changed = true
			}
		}
		if changed {
			run.RecomputeAdvance()
		}
	}
}
