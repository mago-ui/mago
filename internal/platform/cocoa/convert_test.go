package cocoa

import (
	"slices"
	"testing"

	"github.com/mago-ui/mago/internal/platform"
)

func TestKeyCodes(t *testing.T) {
	seen := map[platform.Key]uint16{}
	for code, k := range keyCodes {
		if prev, ok := seen[k]; ok {
			t.Errorf("%v from both %#x and %#x", k, prev, code)
		}
		seen[k] = code
	}
	for _, c := range []struct {
		code uint16
		want platform.Key
	}{{0x00, platform.KeyA}, {0x0c, platform.KeyQ}, {0x24, platform.KeyEnter}, {0x33, platform.KeyBackspace},
		{0x75, platform.KeyDelete}, {0x37, platform.KeyMetaLeft}, {0x3d, platform.KeyAltRight},
		{0x7e, platform.KeyUp}, {0x0a, platform.KeyIntlBackslash}, {0x32, platform.KeyBackquote}} {
		if got := keyCodes[c.code]; got != c.want {
			t.Errorf("key %#x = %v, want %v", c.code, got, c.want)
		}
	}
}

func TestModifiers(t *testing.T) {
	if m := mods(flagCommand | flagShift | flagCapsLock); m != platform.ModSuper|platform.ModShift|platform.ModCapsLock {
		t.Errorf("mods = %v", m)
	}
	for _, c := range []struct {
		k          platform.Key
		flags      uint
		down, isOK bool
	}{
		{platform.KeyShiftLeft, flagShift | 0x2, true, true},
		{platform.KeyShiftRight, flagShift | 0x2, false, true}, // the left one is down
		{platform.KeyShiftRight, flagShift | 0x4, true, true},
		{platform.KeyMetaLeft, 0, false, true},
		{platform.KeyControlRight, flagControl | 0x2000, true, true},
		{platform.KeyAltLeft, flagOption, true, true}, // no device bits: the flag says it
		{platform.KeyCapsLock, flagCapsLock, true, true},
		{platform.KeyA, flagShift, false, false},
	} {
		down, ok := modifierDown(c.k, c.flags)
		if down != c.down || ok != c.isOK {
			t.Errorf("modifierDown(%v, %#x) = %v, %v", c.k, c.flags, down, ok)
		}
	}
}

func TestText(t *testing.T) {
	if s := textOnly("a\rб\x7fc\t"); s != "aбc" {
		t.Errorf("textOnly = %q", s)
	}
	for in, want := range map[string]rune{"A": 'a', "Ф": 'ф', "": 0, "\r": 0, "ab": 0, "": 0} {
		if got := logical(in); got != want {
			t.Errorf("logical(%q) = %q, want %q", in, got, want)
		}
	}
	s := "aж😀b"
	if n := utf16Len(s); n != 5 {
		t.Errorf("utf16Len = %d", n)
	}
	for b, u := range map[int]int{0: 0, 1: 1, 3: 2, 7: 4, 8: 5, 99: 5} {
		if got := utf16Offset(s, b); got != u {
			t.Errorf("utf16Offset(%d) = %d, want %d", b, got, u)
		}
	}
	for u, b := range map[int]int{0: 0, 1: 1, 2: 3, 3: 3, 4: 7, 5: 8, 9: 8} {
		if got := byteOffset(s, u); got != b {
			t.Errorf("byteOffset(%d) = %d, want %d", u, got, b)
		}
	}
}

func TestGesturePhase(t *testing.T) {
	for _, c := range []struct {
		phase, momentum uint
		want            platform.Phase
	}{
		{0, 0, platform.PhaseNone}, {phaseMayBegin, 0, platform.PhaseBegin}, {phaseBegan, 0, platform.PhaseBegin},
		{phaseChanged, 0, platform.PhaseUpdate}, {phaseEnded, 0, platform.PhaseEnd},
		{phaseCancelled, 0, platform.PhaseCancel}, {0, phaseBegan, platform.PhaseMomentum},
		{0, phaseChanged, platform.PhaseMomentum}, {0, phaseEnded, platform.PhaseEnd},
	} {
		if got := gesturePhase(c.phase, c.momentum); got != c.want {
			t.Errorf("gesturePhase(%d, %d) = %v, want %v", c.phase, c.momentum, got, c.want)
		}
	}
}

func TestDragOperations(t *testing.T) {
	if a := dropActions(dragOpCopy | dragOpGeneric); a != platform.DropCopy|platform.DropMove {
		t.Errorf("dropActions = %v", a)
	}
	if ops := dragOps(platform.DropMove); ops != dragOpMove|dragOpGeneric {
		t.Errorf("dragOps = %d", ops)
	}
	for _, c := range []struct {
		accept  platform.DropAction
		allowed uint
		want    uint
	}{
		{platform.DropCopy | platform.DropMove, dragOpCopy | dragOpMove, dragOpCopy},
		{platform.DropMove, dragOpCopy | dragOpMove, dragOpMove},
		{platform.DropMove, dragOpGeneric, dragOpGeneric},
		{platform.DropMove, dragOpCopy, dragOpNone},
		{platform.DropNone, dragOpCopy, dragOpNone},
	} {
		if got := dragOp(c.accept, c.allowed); got != c.want {
			t.Errorf("dragOp(%v, %d) = %d, want %d", c.accept, c.allowed, got, c.want)
		}
	}
	if dropAction(dragOpGeneric) != platform.DropMove || dropAction(0) != platform.DropNone {
		t.Error("dropAction")
	}
}

func TestExtensions(t *testing.T) {
	f := []platform.FileFilter{{Name: "Images", Patterns: []string{"*.png", "*.JPG"}}, {Patterns: []string{"*.tar.gz"}}}
	if e := extensions(f); !slices.Equal(e, []string{"png", "JPG", "tar.gz"}) {
		t.Errorf("extensions = %q", e)
	}
	if e := extensions(append(f, platform.FileFilter{Patterns: []string{"*"}})); e != nil {
		t.Errorf("with *: %q", e)
	}
}

func TestMenuConversions(t *testing.T) {
	for _, c := range []struct {
		r    rune
		k    platform.Key
		want string
	}{{'s', platform.KeyS, "s"}, {0, platform.KeyF5, ""}, {0, platform.KeyUp, ""},
		{0, platform.KeyF13, ""}, {0, platform.KeyDelete, ""}, {0, platform.KeyA, ""}} {
		if got := keyEquivalent(c.r, c.k); got != c.want {
			t.Errorf("keyEquivalent(%q, %v) = %q, want %q", c.r, c.k, got, c.want)
		}
	}
	if m := modifierMask(platform.ModSuper | platform.ModShift); m != flagCommand|flagShift {
		t.Errorf("modifierMask = %#x", m)
	}
	about, settings, quit, rest := appMenus([]platform.Menu{
		{Title: "Файл", Items: []platform.MenuItem{{ID: 0, Title: "Создать"}, {ID: 1, Title: "Выйти", Divider: true, Role: platform.RoleQuit}}},
		{Title: "Правка", Items: []platform.MenuItem{{ID: 2, Title: "Настройки", Role: platform.RoleSettings}, {ID: 3, Title: "Копировать", Divider: true}}},
		{Title: "Справка", Items: []platform.MenuItem{{ID: 4, Title: "О программе", Role: platform.RoleAbout}}},
	})
	if about == nil || about.ID != 4 || settings == nil || settings.ID != 2 || quit == nil || quit.ID != 1 {
		t.Errorf("roles: %v %v %v", about, settings, quit)
	}
	if len(rest) != 2 || len(rest[0].Items) != 1 || rest[1].Items[0].ID != 3 || rest[1].Items[0].Divider {
		t.Errorf("menus left: %+v", rest)
	}
}
