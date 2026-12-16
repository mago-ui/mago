package text

import (
	"testing"

	"github.com/mago-ui/mago/paint"
)

func TestSpans(t *testing.T) {
	fs := testFonts(t)
	base := Params{Style: Style{Size: 14}}
	s := "хост web-01 найден"
	// "web-01" bold and larger.
	spans := []Span{{End: len("хост ")}, {End: len("хост web-01"), Style: Style{Size: 28, Weight: Bold}}}
	plain := fs.Layout(s, base)
	rich := fs.LayoutSpans(s, spans, base)
	pw, ph := plain.Size()
	rw, rh := rich.Size()
	if rw <= pw || rh <= ph {
		t.Errorf("a larger bold span did not grow the line: %gx%g, plain %gx%g", rw, rh, pw, ph)
	}
	if got := rich.SpanAt(len("хост w")); got != 1 {
		t.Errorf("SpanAt inside web-01 = %d", got)
	}
	if got := rich.SpanAt(len(s) - 1); got != -1 {
		t.Errorf("SpanAt after the spans = %d", got)
	}
	// Spans wrap as one paragraph.
	narrow := base
	narrow.Width = rw * 0.6
	if n := len(fs.LayoutSpans(s, spans, narrow).Lines()); n < 2 {
		t.Errorf("%d lines in a narrow box", n)
	}
	// DrawSpans gives each span its brush.
	var l paint.List
	colors := []paint.Color{paint.Hex(0x111111), paint.Hex(0x222222)}
	rich.DrawSpans(&l, paint.Point{}, func(i int) paint.Brush {
		if i < 0 {
			return paint.Solid(paint.Hex(0x333333))
		}
		return paint.Solid(colors[i])
	})
	seen := map[paint.Color]bool{}
	for i := range l.Len() {
		if op := l.Op(i); op.Kind == paint.OpGlyphs {
			seen[op.Brush.Color] = true
		}
	}
	if len(seen) != 3 {
		t.Errorf("colors drawn %v, want the two spans' and the rest's", seen)
	}
}
