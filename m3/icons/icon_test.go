package icons

import "testing"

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
