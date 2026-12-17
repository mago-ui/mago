package x11

import (
	"testing"

	"github.com/mago-ui/mago/internal/platform"
)

// testKeymap is a US + Russian keymap as an XKB server makes the core
// map: four keysyms per key for the two groups, then levels 3 and 4.
func testKeymap() *keymap {
	const per = 6
	k := &keymap{first: 8, per: per, syms: make([]uint32, per*250)}
	set := func(code byte, syms ...uint32) { copy(k.syms[int(code-8)*per:], syms) }
	set(38, 'a', 'A', 0x6c6, 0x6e6, 0xe6, 0xc6) // a A ф Ф, AltGr: æ Æ
	set(10, '1', '!', '1', '!')
	set(24, 'q', 'Q', 0x6ca, 0x6ea) // q й
	set(87, 0xff9c, 0xffb1)         // KP_End, KP_1
	set(77, symNumLock)
	set(64, symAltL, symMetaL)
	set(133, symSuperL)
	set(92, symLevel3Shift)
	set(52, 'z') // no second level: upper case is derived
	keycodes := make([]byte, 8*2)
	keycodes[3*2] = 64  // Mod1: Alt
	keycodes[4*2] = 77  // Mod2: Num Lock
	keycodes[6*2] = 133 // Mod4: Super
	keycodes[7*2] = 92  // Mod5: ISO_Level3_Shift
	k.setModifiers(keycodes, 2)
	return k
}

func TestKeysym(t *testing.T) {
	k := testKeymap()
	const g2 = 1 << 13
	for _, c := range []struct {
		code  byte
		state uint16
		want  uint32
	}{
		{38, 0, 'a'}, {38, maskShift, 'A'}, {38, maskLock, 'A'}, {38, maskLock | maskShift, 'a'},
		{38, g2, 0x6c6}, {38, g2 | maskShift, 0x6e6}, {38, g2 | maskLock, 0x6e6},
		{10, maskLock, '1'}, {10, maskShift, '!'}, {10, g2 | maskShift, '!'},
		{38, maskMod5, 0xe6}, {38, maskMod5 | maskShift, 0xc6},
		{87, 0, 0xff9c}, {87, maskMod2, 0xffb1}, {87, maskMod2 | maskShift, 0xff9c},
		{52, maskShift, 'Z'}, {52, g2, 'z'}, // no second group: the first one
		{200, 0, 0}, {3, 0, 0},
	} {
		if got := k.keysym(c.code, c.state); got != c.want {
			t.Errorf("keysym(%d, %#x) = %#x, want %#x", c.code, c.state, got, c.want)
		}
	}
	if r := k.logical(24, g2|maskShift|maskControl); r != 'й' {
		t.Errorf("logical = %q", r)
	}
	if m := k.mods(maskShift | maskMod1 | maskMod4 | maskMod2); m != platform.ModShift|platform.ModAlt|platform.ModSuper|platform.ModNumLock {
		t.Errorf("mods = %v", m)
	}
	if !k.shortcut(maskMod1) || k.shortcut(maskMod5|maskShift) {
		t.Error("shortcut: Alt is one, AltGr is not")
	}
}

func TestKeyText(t *testing.T) {
	es := keyText(nil, nil, 0x6c6)
	if len(es) != 1 || es[0].(platform.TextEvent).Text != "ф" {
		t.Errorf("text %v", es)
	}
	if es := keyText(nil, nil, 0xff0d); es != nil { // Return
		t.Errorf("Return types %v", es)
	}
}
