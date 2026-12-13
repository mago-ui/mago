package text

import (
	"reflect"

	"github.com/go-text/typesetting/bidi"
	xbidi "golang.org/x/text/unicode/bidi"
)

// bidiLevels returns the embedding level of every rune of a paragraph.
//
// go-text's bidi.Runs merges neighboring runs of the same direction
// (levels 0 and 2 become one run reporting level 2), which puts a number
// inside RTL text in an LTR paragraph on the wrong side. The exact levels
// are in the unexported field Runs.levels, read here with reflect (ADR
// 0005); TestBidiLevelsField fails if a go-text update removes it. Until an
// upstream accessor lands the merged runs are the fallback.
func bidiLevels(text []rune, rtl bool) []uint8 {
	def := bidi.LeftToRight
	if rtl {
		def = bidi.RightToLeft
	}
	var p bidi.Paragraph
	runs := p.Segment(text, def)
	levels := make([]uint8, len(text))
	if raw := reflect.ValueOf(runs).FieldByName("levels"); raw.IsValid() && raw.Len() == len(text) {
		for i := range levels {
			levels[i] = uint8(raw.Index(i).Int())
		}
		return levels
	}
	for i := range runs.NumRuns() {
		r := runs.Run(i)
		for j := r.Start; j < r.End && j < len(levels); j++ {
			levels[j] = uint8(r.Level)
		}
	}
	return levels
}

// firstStrongRTL applies rules P2 and P3: whether the first strong
// character, outside isolates, is right-to-left. ok is false without one.
func firstStrongRTL(text []rune) (rtl, ok bool) {
	isolate := 0
	for _, r := range text {
		switch r {
		case '\u2066', '\u2067', '\u2068': // LRI, RLI, FSI
			isolate++
			continue
		case '\u2069': // PDI
			isolate = max(isolate-1, 0)
			continue
		}
		if isolate > 0 {
			continue
		}
		p, _ := xbidi.LookupRune(r)
		switch p.Class() {
		case xbidi.L:
			return false, true
		case xbidi.R, xbidi.AL:
			return true, true
		}
	}
	return false, false
}

// reorder returns the visual order of items with the given levels (rule
// L2): from the highest level down to the lowest odd level, reverse every
// maximal sequence at that level or higher.
func reorder(levels []uint8) []int {
	order := make([]int, len(levels))
	for i := range order {
		order[i] = i
	}
	if len(levels) == 0 {
		return order
	}
	lv := append([]uint8(nil), levels...)
	var highest, lowestOdd uint8 = 0, 255
	for _, l := range lv {
		highest = max(highest, l)
		if l%2 == 1 {
			lowestOdd = min(lowestOdd, l)
		}
	}
	for level := highest; level >= lowestOdd && level > 0; level-- {
		for i := 0; i < len(lv); {
			if lv[i] < level {
				i++
				continue
			}
			j := i
			for j < len(lv) && lv[j] >= level {
				j++
			}
			for a, b := i, j-1; a < b; a, b = a+1, b-1 {
				lv[a], lv[b] = lv[b], lv[a]
				order[a], order[b] = order[b], order[a]
			}
			i = j
		}
	}
	return order
}
