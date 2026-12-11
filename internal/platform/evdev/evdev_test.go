package evdev

import (
	"testing"

	"github.com/mago-ui/mago/internal/platform"
)

func TestKeys(t *testing.T) {
	for code, want := range map[uint32]platform.Key{
		1: platform.KeyEscape, 16: platform.KeyQ, 30: platform.KeyA, 44: platform.KeyZ, 11: platform.Key0,
		28: platform.KeyEnter, 96: platform.KeyNumpadEnter, 100: platform.KeyAltRight, 103: platform.KeyUp,
		125: platform.KeyMetaLeft, 86: platform.KeyIntlBackslash, 194: platform.KeyF24, 300: platform.KeyNone,
	} {
		if got := Key(code); got != want {
			t.Errorf("%d: %v, want %v", code, got, want)
		}
	}
	seen := map[platform.Key]uint32{}
	for code, k := range keys {
		if prev, ok := seen[k]; ok && k != platform.KeyNumpadComma {
			t.Errorf("%v from %d and %d", k, prev, code)
		}
		seen[k] = code
	}
}
