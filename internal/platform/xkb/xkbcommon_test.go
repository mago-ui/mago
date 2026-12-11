package xkb

// The reference: libxkbcommon loaded through purego, used by tests only.

import (
	"fmt"
	"os"
	"testing"
	"unsafe"
)

type libxkb struct {
	contextNew          func(flags int32) uintptr
	keymapNewFromNames  func(ctx uintptr, names *ruleNames, flags int32) uintptr
	keymapNewFromString func(ctx uintptr, s string, format, flags int32) uintptr
	keymapGetAsString   func(km uintptr, format int32) *byte
	stateNew            func(km uintptr) uintptr
	stateUnref          func(st uintptr)
	stateUpdateMask     func(st uintptr, dep, lat, lock, depLayout, latLayout, lockLayout uint32) int32
	stateKeyGetOneSym   func(st uintptr, key uint32) uint32
	stateKeyGetUTF32    func(st uintptr, key uint32) uint32
	keysymToUTF32       func(sym uint32) uint32
	keysymFromName      func(name string, flags int32) uint32
	modIndex            func(km uintptr, name string) uint32
	free                func(p *byte)
}

type ruleNames struct {
	rules, _, layout, variant, options *byte // the second is the model
}

func cstr(s string) *byte {
	if s == "" {
		return nil
	}
	b := append([]byte(s), 0)
	return &b[0]
}

func gostr(p *byte) string {
	if p == nil {
		return ""
	}
	n := 0
	for *(*byte)(unsafe.Add(unsafe.Pointer(p), n)) != 0 {
		n++
	}
	return string(unsafe.Slice(p, n))
}

func loadLibxkb(t testing.TB) *libxkb {
	h, err := dlopen("libxkbcommon.so.0")
	if err != nil {
		t.Skip("libxkbcommon not found: ", err)
	}
	var l libxkb
	reg := func(fn any, name string) { registerFunc(fn, h, name) }
	reg(&l.contextNew, "xkb_context_new")
	reg(&l.keymapNewFromNames, "xkb_keymap_new_from_names")
	reg(&l.keymapNewFromString, "xkb_keymap_new_from_string")
	reg(&l.keymapGetAsString, "xkb_keymap_get_as_string")
	reg(&l.stateNew, "xkb_state_new")
	reg(&l.stateUnref, "xkb_state_unref")
	reg(&l.stateUpdateMask, "xkb_state_update_mask")
	reg(&l.stateKeyGetOneSym, "xkb_state_key_get_one_sym")
	reg(&l.stateKeyGetUTF32, "xkb_state_key_get_utf32")
	reg(&l.keysymToUTF32, "xkb_keysym_to_utf32")
	reg(&l.keysymFromName, "xkb_keysym_from_name")
	reg(&l.modIndex, "xkb_keymap_mod_get_index")
	libc, err := dlopen("libc.so.6")
	if err != nil {
		t.Skip(err)
	}
	registerFunc(&l.free, libc, "free")
	return &l
}

// compile returns the keymap text libxkbcommon produces for RMLVO names,
// the same text a compositor sends in wl_keyboard.keymap.
func (l *libxkb) compile(t testing.TB, layout, variant, options string) (string, uintptr) {
	ctx := l.contextNew(0)
	names := ruleNames{rules: cstr("evdev"), layout: cstr(layout), variant: cstr(variant), options: cstr(options)}
	km := l.keymapNewFromNames(ctx, &names, 0)
	if km == 0 {
		t.Fatalf("xkbcommon cannot compile %s(%s) %s", layout, variant, options)
	}
	p := l.keymapGetAsString(km, 1)
	s := gostr(p)
	l.free(p)
	return s, km
}

func TestDumpKeymap(t *testing.T) {
	if os.Getenv("XKB_DUMP") == "" {
		t.Skip("set XKB_DUMP=layout")
	}
	l := loadLibxkb(t)
	s, _ := l.compile(t, os.Getenv("XKB_DUMP"), "", "")
	fmt.Print(s)
}

// layouts covers Latin, Cyrillic, Greek, Hebrew, Arabic, CJK keyboards,
// dead keys, AltGr levels, Neo's six levels, Caps Lock variants and
// multi-group keymaps with options.
var layouts = []struct{ layout, variant, options string }{
	{"us", "", ""},
	{"ru", "", ""},
	{"us,ru", "", "grp:alt_shift_toggle"},
	{"ru,us", "", ""},
	{"ua", "", ""},
	{"by", "", ""},
	{"de", "", ""},
	{"de", "neo", ""},
	{"fr", "", ""},
	{"fr", "bepo", ""},
	{"gb", "", ""},
	{"us", "intl", ""},
	{"us", "dvorak", ""},
	{"us", "colemak", ""},
	{"ch", "fr", ""},
	{"cz", "", ""},
	{"pl", "", ""},
	{"tr", "", ""},
	{"tr", "f", ""},
	{"gr", "", ""},
	{"il", "", ""},
	{"ara", "", ""},
	{"jp", "", ""},
	{"kr", "", ""},
	{"cn", "", ""},
	{"in", "", ""},
	{"th", "", ""},
	{"lt", "", ""},
	{"us,de,fr,ru", "", ""},
	{"us", "", "caps:shiftlock"},
	{"us", "", "caps:capslock"},
	{"us", "", "ctrl:nocaps,lv3:ralt_switch"},
	{"de", "", "lv3:caps_switch,compose:rctrl"},
	{"us", "altgr-intl", "lv3:ralt_switch,eurosign:e"},
}

// fullCompare runs the long comparisons in full.
var fullCompare = os.Getenv("MAGO_XKB_FULL") != ""

// TestAgainstXkbcommon compares Keysym with xkb_state_key_get_one_sym for
// every key, every combination of the 8 real modifiers, every group and
// one group past the last (wrap).
//
// By default a sample of layouts is compared (a few seconds);
// MAGO_XKB_FULL=1 compares all of them (about a minute, several with -race).
func TestAgainstXkbcommon(t *testing.T) {
	if testing.Short() {
		t.Skip("-short")
	}
	l := loadLibxkb(t)
	total := 0
	set := layouts
	if !fullCompare {
		set = nil
		for _, i := range []int{0, 1, 2, 7, 9, 22, 28, 32} { // us, ru, us+ru, neo, bépo, jp, four groups, lv3 on Caps
			set = append(set, layouts[i])
		}
	}
	for _, lo := range set {
		name := lo.layout + "(" + lo.variant + ")" + lo.options
		text, ref := l.compile(t, lo.layout, lo.variant, lo.options)
		km, err := Parse(text)
		if err != nil {
			t.Errorf("%s: %v", name, err)
			continue
		}
		st := l.stateNew(ref)
		groups := uint32(len(km.Layouts)) + 1
		bad := 0
		for code := uint32(8); code < 800; code++ {
			for g := uint32(0); g < groups; g++ {
				for m := uint32(0); m < 256; m++ {
					l.stateUpdateMask(st, m, 0, 0, 0, 0, g)
					want := l.stateKeyGetOneSym(st, code)
					got := km.Keysym(code, State{Depressed: m, Group: g})
					total++
					if got != want {
						if bad < 5 {
							t.Errorf("%s: key %d group %d mods %#x: got %#x, want %#x", name, code, g, m, got, want)
						}
						bad++
					}
				}
			}
		}
		if bad > 0 {
			t.Errorf("%s: %d mismatches", name, bad)
		}
		l.stateUnref(st)
	}
	t.Logf("%d layouts, %d lookups compared", len(set), total)
}

// TestRune compares Rune with xkb_keysym_to_utf32 for all named keysyms,
// all legacy keysyms and a sample of Unicode keysyms.
func TestRune(t *testing.T) {
	l := loadLibxkb(t)
	check := func(s uint32) {
		if got, want := Rune(s), rune(l.keysymToUTF32(s)); got != want {
			t.Errorf("Rune(%#x) = %U, want %U", s, got, want)
		}
	}
	for _, s := range keysymNames {
		check(s)
	}
	for s := uint32(0); s < 0x10000; s++ {
		check(s)
	}
	for r := uint32(0); r <= 0x10ffff; r += 97 {
		check(0x1000000 + r)
	}
}

// TestKeysymNames checks the generated name table against xkbcommon.
func TestKeysymNames(t *testing.T) {
	l := loadLibxkb(t)
	for name, v := range keysymNames {
		if got := l.keysymFromName(name, 0); got != v {
			t.Errorf("%s: table %#x, xkbcommon %#x", name, v, got)
		}
	}
}
