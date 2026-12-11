package xkb

import (
	"os"
	"regexp"
	"strconv"
	"testing"
)

// testdata/us_ru.xkb is what libxkbcommon 1.13 (and so KWin) sends for the
// layouts "us,ru". These tests need no libxkbcommon.

func loadFixture(t *testing.T) string {
	b, err := os.ReadFile("testdata/us_ru.xkb")
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func TestUSRussian(t *testing.T) {
	km, err := Parse(loadFixture(t))
	if err != nil {
		t.Fatal(err)
	}
	const (
		shift, caps, mod5 = 1, 2, 0x80
		keyN              = 49 + 8 // evdev KEY_N
		keyQ              = 16 + 8
		key3              = 4 + 8
		keyKP1            = 79 + 8
		numLock           = 0x10
	)
	cases := []struct {
		code  uint32
		st    State
		want  string
		label string
	}{
		{keyN, State{}, "n", "us n"},
		{keyN, State{Depressed: shift}, "N", "us Shift+n"},
		{keyN, State{Locked: caps}, "N", "us Caps n"},
		{keyN, State{Depressed: shift, Locked: caps}, "n", "us Shift+Caps n"},
		{keyN, State{Group: 1}, "т", "ru n"},
		{keyN, State{Group: 1, Depressed: shift}, "Т", "ru Shift+n"},
		{keyN, State{Group: 1, Locked: caps}, "Т", "ru Caps n"},
		{keyQ, State{Group: 1}, "й", "ru q"},
		{key3, State{Group: 1, Depressed: shift}, "№", "ru Shift+3"},
		{keyKP1, State{}, "", "KP_End without NumLock (no character)"},
		{keyKP1, State{Locked: numLock}, "1", "KP_1 with NumLock"},
		{keyN, State{Group: 2}, "n", "group past the last wraps"},
	}
	for _, c := range cases {
		got := ""
		if r := Rune(km.Keysym(c.code, c.st)); r != 0 {
			got = string(r)
		}
		if got != c.want {
			t.Errorf("%s: got %q, want %q", c.label, got, c.want)
		}
	}
	if len(km.Layouts) != 2 || km.Layouts[1] != "Russian" {
		t.Errorf("layouts %q", km.Layouts)
	}
}

// TestKeysymNamesInKeymap rewrites the fixture with keysym names instead
// of numbers, as older libxkbcommon and other compilers write it, and
// checks that every lookup stays the same.
func TestKeysymNamesInKeymap(t *testing.T) {
	src := loadFixture(t)
	names := map[uint32]string{}
	for n, v := range keysymNames {
		if old, ok := names[v]; !ok || n < old {
			names[v] = n
		}
	}
	hex := regexp.MustCompile(`\b0x[0-9a-f]+\b`)
	// Only inside symbol lists: "[ 0x31, 0x21 ]".
	list := regexp.MustCompile(`\[[^\]=]*\]`)
	named := list.ReplaceAllStringFunc(src, func(l string) string {
		return hex.ReplaceAllStringFunc(l, func(h string) string {
			v, _ := strconv.ParseUint(h, 0, 32)
			if n, ok := names[uint32(v)]; ok {
				return n
			}
			return h
		})
	})
	if named == src {
		t.Fatal("nothing rewritten")
	}
	a, err := Parse(src)
	if err != nil {
		t.Fatal(err)
	}
	b, err := Parse(named)
	if err != nil {
		t.Fatal(err)
	}
	for code := uint32(8); code < 710; code++ {
		for g := uint32(0); g < 2; g++ {
			for m := uint32(0); m < 256; m++ {
				st := State{Depressed: m, Group: g}
				if x, y := a.Keysym(code, st), b.Keysym(code, st); x != y {
					t.Fatalf("key %d group %d mods %#x: numbers %#x, names %#x", code, g, m, x, y)
				}
			}
		}
	}
}

func BenchmarkParse(b *testing.B) {
	src, err := os.ReadFile("testdata/us_ru.xkb")
	if err != nil {
		b.Fatal(err)
	}
	for b.Loop() {
		if _, err := Parse(string(src)); err != nil {
			b.Fatal(err)
		}
	}
}
