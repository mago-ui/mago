package text

import (
	"unicode/utf8"

	"github.com/go-text/typesetting/di"
	"github.com/go-text/typesetting/font"
	"github.com/go-text/typesetting/language"
	"github.com/go-text/typesetting/segmenter"
	"github.com/go-text/typesetting/shaping"
	"golang.org/x/image/math/fixed"

	"github.com/mago-ui/mago/paint"
)

// Layout is text broken into lines of positioned glyphs, with the
// queries an editor needs. Coordinates are pixels with the origin at the
// top left of the layout box and y down; text offsets are byte offsets
// into the string. A Layout is immutable and safe for concurrent use.
type Layout struct {
	text   string
	params Params
	rtl    bool // base direction
	lines  []Line
	width  float32 // widest line, without trailing spaces
	height float32
	// boxW is the width lines are aligned in.
	boxW float32
	// graphemes are the grapheme cluster boundaries, ascending, from 0 to
	// len(text) inclusive.
	graphemes []int
	// words are the ranges of words (letters, digits, ideographs).
	words [][2]int
	// truncated is true when MaxLines cut text off.
	truncated bool
	// spans style parts of the text (LayoutSpans); nil for one style.
	spans []Span
}

// Span styles the text up to End, a byte offset: from the end of the
// span before it (or the start). Zero fields of Style take the Params'
// style. Text after the last span keeps the Params' style.
type Span struct {
	End   int
	Style Style
}

// Line is a laid-out line.
type Line struct {
	// Start and End are the byte range of the line's text, trailing
	// spaces included, the line break excluded.
	Start, End int
	// Top and Bottom bound the line box; Baseline is between them.
	Top, Baseline, Bottom float32
	// X is the left edge of the line's text and Width its advance without
	// trailing spaces; spaces hang past the end, as in browsers.
	X, Width float32
	RTL      bool // paragraph direction
	runs     []run
	// ellipsis is true when the line ends in "…" in place of cut text.
	ellipsis bool
}

// run is a piece of a line in one face and direction, in visual order
// within the line.
type run struct {
	face       *Face
	size       float32
	span       int // the index of its span, or -1 outside any
	level      uint8
	start, end int     // byte range
	x0, x1     float32 // horizontal extent
	glyphs     []paint.Glyph
	clusters   []cluster // visual order
	ellipsis   bool
}

// cluster is the smallest piece of text glyphs map to: [start, end)
// bytes drawn over [x0, x1).
type cluster struct {
	start, end int
	x0, x1     float32
}

func (r *run) rtl() bool { return r.level%2 == 1 }

// Layout lays out s.
func (fs *Fonts) Layout(s string, p Params) *Layout { return fs.LayoutSpans(s, nil, p) }

// LayoutSpans lays out s with parts of it in other styles: a family, a
// size, a weight, italics, letter spacing. The lines wrap and break
// across spans as one paragraph, and are as tall as their tallest part.
// DrawSpans paints each span its own color.
func (fs *Fonts) LayoutSpans(s string, spans []Span, p Params) *Layout {
	if !(p.Size > 0) {
		p.Size = 14
	}
	fs.mu.Lock()
	defer fs.mu.Unlock()
	fs.query(&p.Style)
	l := &Layout{text: s, params: p, spans: spanStyles(spans, p.Style)}
	switch p.Direction {
	case RTL:
		l.rtl = true
	case Auto:
		l.rtl, _ = firstStrongRTL([]rune(s))
	}
	b := builder{fs: fs, l: l, p: &p, primary: fs.primary(&p.Style)}
	if b.primary == nil {
		// No fonts at all: lines without glyphs keep the editor working.
		b.primary = &Face{upem: 1000, ascent: 800, descent: 200}
	}
	b.lang = language.NewLanguage(p.Language)
	for start := 0; ; {
		end, next := paragraphEnd(s, start)
		if !b.paragraph(start, end) {
			l.truncated = true
			break
		}
		if next < 0 {
			break
		}
		start = next
	}
	l.finish()
	return l
}

// spanStyles fills the zero fields of the spans' styles from base.
func spanStyles(spans []Span, base Style) []Span {
	if len(spans) == 0 {
		return nil
	}
	out := make([]Span, len(spans))
	for i, sp := range spans {
		st := sp.Style
		if st.Family == "" {
			st.Family = base.Family
		}
		if st.Size <= 0 {
			st.Size = base.Size
		}
		if st.Weight == 0 {
			st.Weight = base.Weight
		}
		if st.Language == "" {
			st.Language = base.Language
		}
		if st.Tracking == 0 {
			st.Tracking = base.Tracking
		}
		st.Italic = st.Italic || base.Italic
		st.LineHeight = base.LineHeight
		out[i] = Span{End: sp.End, Style: st}
	}
	return out
}

// spanOf returns the index of the span that byte offset i is in, or -1
// after the last.
func (l *Layout) spanOf(i int) int {
	for k, sp := range l.spans {
		if i < sp.End {
			return k
		}
	}
	return -1
}

// paragraphEnd returns the end of the paragraph starting at start and the
// start of the next one, or -1 at the end of the text.
func paragraphEnd(s string, start int) (end, next int) {
	for i := start; i < len(s); {
		r, n := utf8.DecodeRuneInString(s[i:])
		switch r {
		case '\n', '\u2029', '\v', '\f', '\u0085':
			return i, i + n
		case '\r':
			if i+1 < len(s) && s[i+1] == '\n' {
				return i, i + 2
			}
			return i, i + n
		}
		i += n
	}
	return len(s), -1
}

// builder lays out paragraphs.
type builder struct {
	fs      *Fonts
	l       *Layout
	p       *Params
	primary *Face
	lang    language.Language
	y       float32

	// The current paragraph.
	start   int // byte offset
	runes   []rune
	offs    []int // byte offset of each rune, and of the end
	levels  []uint8
	items   []item
	adv     []fixed.Int26_6 // prefix sums of cluster advances
	breaks  []int           // line break opportunities (rune indexes)
	graphs  []int           // grapheme boundaries (rune indexes)
	ellW    float32
	ellRun  *shaping.Output
	ellFace *Face
}

// item is a shaped piece of a paragraph: one level, script and face.
type item struct {
	start, end int // rune indexes
	level      uint8
	face       *Face
	size       float32
	span       int
	out        shaping.Output
}

// paragraph lays out text[start:end]; it reports false when MaxLines
// stopped it.
func (b *builder) paragraph(start, end int) bool {
	l, p := b.l, b.p
	b.start = start
	b.runes = b.runes[:0]
	b.offs = b.offs[:0]
	for i, r := range l.text[start:end] {
		if r == '\t' || r < ' ' && r != 0 {
			r = ' ' // shaped as a space; tab stops are not supported
		}
		b.runes = append(b.runes, r)
		b.offs = append(b.offs, start+i)
	}
	b.offs = append(b.offs, end)
	n := len(b.runes)
	b.segment()
	if n == 0 {
		return b.addLine(0, 0)
	}
	b.levels = bidiLevels(b.runes, l.rtl)
	b.shape()

	maxW := fixed.Int26_6(-1)
	if p.Width > 0 {
		maxW = fixed.Int26_6(p.Width * 64)
	}
	bi := 0
	for ls := 0; ls < n; {
		var le int
		if maxW >= 0 {
			le = b.wrap(ls, &bi, maxW)
		} else {
			// Only mandatory breaks (U+2028) end lines.
			le = n
			for _, e := range b.breaks {
				if e > ls && e < n && b.runes[e-1] == '\u2028' {
					le = e
					break
				}
			}
		}
		if !b.addLine(ls, le) {
			return false
		}
		ls = le
	}
	return true
}

// segment finds line breaks and grapheme and word boundaries.
func (b *builder) segment() {
	b.breaks, b.graphs = b.breaks[:0], b.graphs[:0]
	var sg segmenter.Segmenter
	sg.Init(b.runes)
	for it := sg.LineIterator(); it.Next(); {
		ln := it.Line()
		b.breaks = append(b.breaks, ln.Offset+len(ln.Text))
	}
	b.graphs = append(b.graphs, 0)
	for it := sg.GraphemeIterator(); it.Next(); {
		g := it.Grapheme()
		b.graphs = append(b.graphs, g.Offset+len(g.Text))
	}
	for _, g := range b.graphs {
		b.l.graphemes = append(b.l.graphemes, b.offs[g])
	}
	for it := sg.WordIterator(); it.Next(); {
		w := it.Word()
		b.l.words = append(b.l.words, [2]int{b.offs[w.Offset], b.offs[w.Offset+len(w.Text)]})
	}
}

// shape splits the paragraph by level, script and face and shapes it.
func (b *builder) shape() {
	fs, p := b.fs, b.p
	n := len(b.runes)
	b.items = b.items[:0]
	// Runs of one level and one span, each shaped in its span's style.
	spanAt := func(i int) int { return b.l.spanOf(b.offs[i]) }
	for s := 0; s < n; {
		sp := spanAt(s)
		e := s + 1
		for e < n && b.levels[e] == b.levels[s] && spanAt(e) == sp {
			e++
		}
		st := &p.Style
		if sp >= 0 {
			st = &b.l.spans[sp].Style
			fs.query(st)
		}
		in := shaping.Input{Text: b.runes, Size: fixed.Int26_6(st.Size * 64), Language: b.lang}
		fm := fontmap{fs, st.weight()}
		sub := in
		sub.RunStart, sub.RunEnd = s, e
		sub.Direction = di.DirectionLTR
		if b.levels[s]%2 == 1 {
			sub.Direction = di.DirectionRTL
		}
		for _, r := range b.spacesToPrimary(fs.seg.Split(sub, fm)) {
			f := fs.byFF[r.Face]
			if f == nil {
				continue
			}
			out := fs.shaper.Shape(r)
			if st.Tracking != 0 && !cursive(r.Script) {
				track(out.Glyphs, fixed.Int26_6(st.Tracking*64))
			}
			b.items = append(b.items, item{start: r.RunStart, end: r.RunEnd, level: b.levels[r.RunStart], face: f,
				size: st.Size, span: sp, out: out})
		}
		if sp >= 0 {
			fs.query(&p.Style) // back to the base style for the rest
		}
		s = e
	}
	if cap(b.adv) < n+1 {
		b.adv = make([]fixed.Int26_6, n+1)
	}
	b.adv = b.adv[:n+1]
	clear(b.adv)
	for _, it := range b.items {
		for _, g := range it.out.Glyphs {
			if c := g.TextIndex(); c >= 0 && c < n {
				b.adv[c+1] += g.Advance
			}
		}
	}
	for i := 1; i <= n; i++ {
		b.adv[i] += b.adv[i-1]
	}
}

// track adds t to the advance of the last glyph of each cluster:
// letter spacing that keeps glyphs of one cluster together.
func track(gs []shaping.Glyph, t fixed.Int26_6) {
	for i := range gs {
		if i+1 == len(gs) || gs[i+1].TextIndex() != gs[i].TextIndex() {
			gs[i].Advance += t
		}
	}
}

// cursive reports whether a script joins its letters, which letter
// spacing would break apart.
func cursive(s language.Script) bool {
	switch s {
	case language.Arabic, language.Syriac, language.Mongolian, language.Nko:
		return true
	}
	return false
}

// spacesToPrimary moves whitespace inside color-font runs to the primary
// face. The segmenter keeps spaces in the current face to avoid needless
// run breaks, but an emoji font's space is an em wide (ADR 0005, item 3).
func (b *builder) spacesToPrimary(runs []shaping.Input) []shaping.Input {
	prim := b.primary.shape
	if prim == nil {
		return runs
	}
	out := make([]shaping.Input, 0, len(runs))
	for _, r := range runs {
		if r.Face == prim || !colorFont(r.Face) {
			out = append(out, r)
			continue
		}
		for s := r.RunStart; s < r.RunEnd; {
			sp := isSpace(r.Text[s])
			e := s + 1
			for e < r.RunEnd && isSpace(r.Text[e]) == sp {
				e++
			}
			sub := r
			sub.RunStart, sub.RunEnd = s, e
			if sp {
				sub.Face = prim
			}
			out = append(out, sub)
			s = e
		}
	}
	return out
}

func colorFont(f *font.Face) bool {
	return f.COLR != nil || len(f.BitmapSizes()) > 0
}

// isSpace reports the spaces a line may end in: they hang past the line
// end and do not count for wrapping. No-break spaces are not among them.
func isSpace(r rune) bool {
	switch r {
	case ' ', '\t', '\u1680', '\u205f', '\u3000', '\u2028':
		return true
	}
	return r >= '\u2000' && r <= '\u200a' && r != '\u2007'
}

// width returns the advance of runes [a, b).
func (b *builder) width(a, e int) fixed.Int26_6 { return b.adv[e] - b.adv[a] }

// trim returns e moved back over trailing spaces, not before s.
func (b *builder) trim(s, e int) int {
	for e > s && isSpace(b.runes[e-1]) {
		e--
	}
	return e
}

// wrap returns the end of the line starting at ls: the last break
// opportunity whose text, without trailing spaces, fits maxW; or, if the
// first word alone is too wide, the last grapheme boundary that fits
// (at least one grapheme).
func (b *builder) wrap(ls int, bi *int, maxW fixed.Int26_6) int {
	for *bi < len(b.breaks) && b.breaks[*bi] <= ls {
		*bi++
	}
	best := -1
	for j := *bi; j < len(b.breaks); j++ {
		e := b.breaks[j]
		if b.width(ls, b.trim(ls, e)) > maxW {
			break
		}
		best = e
		if e < len(b.runes) && b.runes[e-1] == '\u2028' {
			break
		}
	}
	if best > ls {
		return best
	}
	// Emergency break inside a word.
	first := len(b.runes)
	if *bi < len(b.breaks) {
		first = b.breaks[*bi]
	}
	cut := -1
	for _, g := range b.graphs {
		if g <= ls {
			continue
		}
		if g >= first {
			break
		}
		if b.width(ls, g) > maxW {
			break
		}
		cut = g
	}
	if cut < 0 {
		for _, g := range b.graphs {
			if g > ls {
				return min(g, first)
			}
		}
		return first
	}
	return cut
}

// addLine adds runes [ls, le) of the paragraph as a line. It reports
// false when MaxLines is reached with text left over, after putting an
// ellipsis on the last line.
func (b *builder) addLine(ls, le int) bool {
	l, p := b.l, b.p
	if p.MaxLines > 0 && len(l.lines) == p.MaxLines {
		// One line too many: the previous line was the last.
		if p.Ellipsis {
			b.ellipsize()
		}
		return false
	}
	ln := Line{Start: b.offs[ls], End: b.offs[le], RTL: l.rtl}
	ln.runs = b.lineRuns(ls, le, b.trim(ls, le), false)
	b.place(&ln)
	l.lines = append(l.lines, ln)
	return true
}

// lineRuns cuts runes [ls, le) out of the items and puts the pieces in
// visual order. Spaces from ws on take the paragraph level (rule L1), so
// in either direction they hang at the line end.
func (b *builder) lineRuns(ls, le, ws int, ellipsis bool) []run {
	type piece struct {
		it    *item
		a, e  int
		level uint8
	}
	var pieces []piece
	para := uint8(0)
	if b.l.rtl {
		para = 1
	}
	for i := range b.items {
		it := &b.items[i]
		a, e := max(it.start, ls), min(it.end, le)
		if a >= e {
			continue
		}
		if a < ws && e > ws {
			pieces = append(pieces, piece{it, a, ws, it.level}, piece{it, ws, e, para})
			continue
		}
		lv := it.level
		if a >= ws {
			lv = para
		}
		pieces = append(pieces, piece{it, a, e, lv})
	}
	levels := make([]uint8, len(pieces), len(pieces)+1)
	for i, pc := range pieces {
		levels[i] = pc.level
	}
	runs := make([]run, 0, len(pieces)+1)
	for _, pc := range pieces {
		r := run{face: pc.it.face, size: pc.it.size, span: pc.it.span, level: pc.level, start: b.offs[pc.a], end: b.offs[pc.e]}
		b.addGlyphs(&r, pc.it.out.Glyphs, pc.a, pc.e)
		runs = append(runs, r)
	}
	if ellipsis && b.ellRun != nil {
		r := run{face: b.ellFace, size: b.p.Size, span: -1, level: para, start: b.offs[le], end: b.offs[le], ellipsis: true}
		b.addGlyphs(&r, b.ellRun.Glyphs, 0, 1)
		r.clusters = nil
		runs = append(runs, r)
		levels = append(levels, para)
	}
	order := reorder(levels)
	out := make([]run, len(runs))
	for i, k := range order {
		out[i] = runs[k]
	}
	return out
}

// addGlyphs appends the glyphs of clusters [a, e) to r, positioned from
// x = 0 and baseline 0; place moves them.
func (b *builder) addGlyphs(r *run, gs []shaping.Glyph, a, e int) {
	var x fixed.Int26_6
	for i := 0; i < len(gs); {
		c := gs[i].TextIndex()
		j := i + 1
		for j < len(gs) && gs[j].TextIndex() == c {
			j++
		}
		if c < a || c >= e {
			i = j
			continue
		}
		x0 := x
		for _, g := range gs[i:j] {
			r.glyphs = append(r.glyphs, paint.Glyph{ID: paint.GlyphID(g.GlyphID),
				X: f26(x + g.XOffset), Y: -f26(g.YOffset)})
			x += g.Advance
		}
		if !r.ellipsis {
			ce := min(c+max(gs[i].RunesCount(), 1), len(b.offs)-1)
			r.clusters = append(r.clusters, cluster{start: b.offs[c], end: b.offs[ce], x0: f26(x0), x1: f26(x)})
		}
		i = j
	}
	r.x1 = f26(x)
}

func f26(v fixed.Int26_6) float32 { return float32(v) / 64 }

// place sets the line's vertical metrics and moves its runs to their
// positions; finish aligns them once the layout width is known.
func (b *builder) place(ln *Line) {
	p := b.p
	asc, desc, gap := b.primary.Metrics(p.Size)
	if p.LineHeight <= 0 {
		for _, r := range ln.runs {
			a, d, _ := r.face.Metrics(r.size)
			asc, desc = max(asc, a), max(desc, d)
		}
	}
	h := asc + desc + gap
	lead := gap / 2
	if p.LineHeight > 0 {
		h = p.LineHeight
		lead = (h - asc - desc) / 2
	}
	ln.Top, ln.Baseline, ln.Bottom = b.y, b.y+lead+asc, b.y+h
	b.y += h
	// Visual positions from 0; trailing spaces (at the paragraph level, at
	// the visual end) do not count in Width.
	var x float32
	for i := range ln.runs {
		r := &ln.runs[i]
		w := r.x1
		dx := x
		r.x0, r.x1 = x, x+w
		for k := range r.glyphs {
			r.glyphs[k].X += dx
			r.glyphs[k].Y += ln.Baseline
		}
		for k := range r.clusters {
			r.clusters[k].x0 += dx
			r.clusters[k].x1 += dx
		}
		x += w
	}
	ln.Width = x - b.hanging(ln)
}

// hanging returns the advance of the line's trailing spaces.
func (b *builder) hanging(ln *Line) float32 {
	var w float32
	text := b.l.text
	for i := len(ln.runs) - 1; i >= 0; i-- {
		k := i
		if ln.RTL {
			k = len(ln.runs) - 1 - i
		}
		r := &ln.runs[k]
		if r.ellipsis || !allSpace(text[r.start:r.end]) {
			break
		}
		w += r.x1 - r.x0
	}
	return w
}

func allSpace(s string) bool {
	for _, r := range s {
		if !isSpace(r) {
			return false
		}
	}
	return s != ""
}

// ellipsize ends the last line in "…": as much of the paragraph's text
// as fits with it, cut between graphemes rather than at a line break
// (as Android and CSS do), trailing spaces dropped.
func (b *builder) ellipsize() {
	l, p := b.l, b.p
	ln := &l.lines[len(l.lines)-1]
	if ln.Start < b.start {
		// The last line belongs to an earlier paragraph: lay it out again
		// below. Its runes are gone, so only append the ellipsis.
		b.appendEllipsis(ln)
		return
	}
	ls := b.runeAt(ln.Start)
	var le int
	if b.ellRun == nil {
		b.shapeEllipsis()
	}
	if p.Width > 0 {
		maxW := fixed.Int26_6(p.Width*64) - fixed.Int26_6(b.ellW*64)
		le = len(b.runes) // the words that went to the next line too
		k := len(b.graphs) - 1
		for le > ls && b.width(ls, b.trim(ls, le)) > maxW {
			for k > 0 && b.graphs[k] >= le {
				k--
			}
			le = b.graphs[k]
		}
	} else {
		le = b.runeAt(ln.End)
	}
	le = b.trim(ls, le)
	top := ln.Top
	b.y = top
	nl := Line{Start: b.offs[ls], End: b.offs[le], RTL: l.rtl, ellipsis: true}
	nl.runs = b.lineRuns(ls, le, le, true)
	b.place(&nl)
	*ln = nl
}

// appendEllipsis adds "…" at the end of a finished line from an earlier
// paragraph (the paragraph after it was cut entirely).
func (b *builder) appendEllipsis(ln *Line) {
	if b.ellRun == nil {
		b.shapeEllipsis()
	}
	if b.ellRun == nil {
		return
	}
	para := uint8(0)
	if b.l.rtl {
		para = 1
	}
	r := run{face: b.ellFace, size: b.p.Size, span: -1, level: para, start: ln.End, end: ln.End, ellipsis: true}
	b.addGlyphs(&r, b.ellRun.Glyphs, 0, 1)
	r.clusters = nil
	for k := range r.glyphs {
		r.glyphs[k].Y += ln.Baseline
	}
	w := r.x1
	// Visual end: right for LTR, left for RTL.
	if b.l.rtl {
		for i := range ln.runs {
			shiftRun(&ln.runs[i], w)
		}
		ln.runs = append([]run{r}, ln.runs...)
	} else {
		shiftRun(&r, ln.Width)
		ln.runs = append(ln.runs, r)
	}
	ln.Width += w
	ln.ellipsis = true
}

func shiftRun(r *run, dx float32) {
	r.x0 += dx
	r.x1 += dx
	for k := range r.glyphs {
		r.glyphs[k].X += dx
	}
	for k := range r.clusters {
		r.clusters[k].x0 += dx
		r.clusters[k].x1 += dx
	}
}

func (b *builder) shapeEllipsis() {
	fs, p := b.fs, b.p
	text := []rune{'…'}
	ff := fs.fm.ResolveFace('…')
	if ff == nil {
		return
	}
	f := fs.face(ff, p.weight())
	dir := di.DirectionLTR
	if b.l.rtl {
		dir = di.DirectionRTL
	}
	out := fs.shaper.Shape(shaping.Input{Text: text, RunEnd: 1, Direction: dir, Face: f.shape,
		Size: fixed.Int26_6(p.Size * 64), Language: b.lang})
	b.ellRun, b.ellFace, b.ellW = &out, f, f26(out.Advance)
}

// runeAt returns the rune index of byte offset off in the paragraph.
func (b *builder) runeAt(off int) int {
	for i, o := range b.offs {
		if o >= off {
			return i
		}
	}
	return len(b.runes)
}

// finish aligns the lines.
func (l *Layout) finish() {
	for _, ln := range l.lines {
		l.width = max(l.width, ln.Width)
	}
	if len(l.lines) > 0 {
		l.height = l.lines[len(l.lines)-1].Bottom
	}
	l.boxW = l.width
	if l.params.Width > 0 {
		l.boxW = l.params.Width
	}
	for i := range l.lines {
		ln := &l.lines[i]
		// Text without hanging spaces spans [lead, lead+Width) of the run
		// positions: spaces hang right in LTR and left in RTL.
		lead := float32(0)
		if ln.RTL && len(ln.runs) > 0 {
			lead = ln.runs[len(ln.runs)-1].x1 - ln.Width
		}
		var x float32
		switch a := l.params.Align; {
		case a == Center:
			x = (l.boxW - ln.Width) / 2
		case a == Right, a == End && !ln.RTL, a == Start && ln.RTL:
			x = l.boxW - ln.Width
		}
		dx := x - lead
		for k := range ln.runs {
			shiftRun(&ln.runs[k], dx)
		}
		ln.X = x
	}
}

// Text returns the laid-out text.
func (l *Layout) Text() string { return l.text }

// Size returns the width of the widest line, without trailing spaces, and
// the height of all lines.
func (l *Layout) Size() (w, h float32) { return l.width, l.height }

// Lines returns the lines. The slice must not be changed.
func (l *Layout) Lines() []Line { return l.lines }

// Truncated reports whether MaxLines cut text off.
func (l *Layout) Truncated() bool { return l.truncated }

// RTL reports whether the base direction is right-to-left.
func (l *Layout) RTL() bool { return l.rtl }

// DrawSpans records the text like Draw, filling each span's glyphs with
// brush(i) for span i, and text outside the spans with brush(-1).
func (l *Layout) DrawSpans(list *paint.List, at paint.Point, brush func(span int) paint.Brush) {
	list.PushTransform(paint.Translate(at.X, at.Y))
	for i := range l.lines {
		for k := range l.lines[i].runs {
			r := &l.lines[i].runs[k]
			list.DrawGlyphs(r.face, r.size, r.glyphs, brush(r.span))
		}
	}
	list.Pop()
}

// SpanAt returns the index of the span at byte offset i, or -1 outside
// the spans.
func (l *Layout) SpanAt(i int) int { return l.spanOf(i) }

// Draw records the text into list with the layout's top left corner at
// at. Outline glyphs are filled with b.
func (l *Layout) Draw(list *paint.List, at paint.Point, b paint.Brush) {
	list.PushTransform(paint.Translate(at.X, at.Y))
	for i := range l.lines {
		for k := range l.lines[i].runs {
			r := &l.lines[i].runs[k]
			list.DrawGlyphs(r.face, r.size, r.glyphs, b)
		}
	}
	list.Pop()
}
