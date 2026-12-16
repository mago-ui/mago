package icons

import (
	"testing"

	"github.com/mago-ui/mago/paint"
)

// TestAll parses every symbol, plain and filled, and checks it lies in
// the 24 px box.
func TestAll(t *testing.T) {
	for _, i := range All {
		for _, filled := range []bool{false, true} {
			b := i.Path(filled).Bounds()
			if b.Empty() || b.X0 < -0.01 || b.Y0 < -0.01 || b.X1 > 24.01 || b.Y1 > 24.01 {
				t.Errorf("%s (filled %v): bounds %v", i.Name, filled, b)
			}
		}
	}
	if Star.Path(true) == Star.Path(false) {
		t.Error("filled star is the outlined one")
	}
}

func TestFromSVG(t *testing.T) {
	ic, err := FromSVG("atlas-logo", []byte(`<svg viewBox="0 0 12 12"><circle cx="6" cy="6" r="6" fill="currentColor"/></svg>`), nil)
	if err != nil {
		t.Fatal(err)
	}
	if ic.IsZero() {
		t.Fatal("an SVG icon is zero")
	}
	var l paint.List
	ic.Draw(&l, true, paint.Hex(0x0000ff)) // no filled form: the outline one
	if l.Len() == 0 {
		t.Error("an SVG icon draws nothing")
	}
	if _, err := FromSVG("bad", []byte("<p/>"), nil); err == nil {
		t.Error("a document without svg made an icon")
	}
}
