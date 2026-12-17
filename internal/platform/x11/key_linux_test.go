package x11

import (
	"testing"

	"github.com/mago-ui/mago/internal/platform"
)

// TestHeldModifiers: with grp:ctrl_shift_toggle the server leaves Shift
// out of the state of a key pressed under Ctrl+Shift (Shift switched the
// group); the key still comes with Shift, which the driver saw pressed.
func TestHeldModifiers(t *testing.T) {
	d := New()
	d.km = testKeymap()
	w := &Window{d: d}
	w.key(37, 0, true)           // Control_L (evdev 29)
	w.key(50, maskControl, true) // Shift_L (evdev 42)
	w.key(45, maskControl, true) // K, the state without Shift
	w.key(50, maskControl|maskShift, false)
	var got []platform.Modifiers
	for _, e := range d.q.Drain() {
		if k, ok := e.(platform.KeyEvent); ok {
			got = append(got, k.Mods)
		}
	}
	want := []platform.Modifiers{platform.ModCtrl, platform.ModCtrl | platform.ModShift,
		platform.ModCtrl | platform.ModShift, platform.ModCtrl}
	if len(got) != len(want) {
		t.Fatalf("mods %v", got)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Errorf("event %d: %v, want %v", i, got[i], want[i])
		}
	}
}
