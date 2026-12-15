package text

import "testing"

func TestTracking(t *testing.T) {
	fs := testFonts(t)
	width := func(s string, tracking float32) float32 {
		w, _ := fs.Layout(s, Params{Style: Style{Size: 16, Tracking: tracking}}).Size()
		return w
	}
	plain, spaced := width("Ромашка", 0), width("Ромашка", 0.5)
	if d := spaced - plain; d < 3.49 || d > 3.51 {
		t.Errorf("7 letters with 0.5 tracking grew by %g, want 3.5", d)
	}
	// A combining mark stays with its letter: one cluster, one space.
	if d := width("é", 1) - width("é", 0); d < 0.99 || d > 1.01 {
		t.Errorf("e with a mark grew by %g, want 1", d)
	}
	// Arabic stays joined.
	if a, b := width("سلام", 0), width("سلام", 2); a != b {
		t.Errorf("Arabic took tracking: %g, then %g", a, b)
	}
}
