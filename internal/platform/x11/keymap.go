package x11

import (
	"unicode"

	"github.com/mago-ui/mago/internal/platform"
	"github.com/mago-ui/mago/internal/platform/xkb"
)

// Core modifier masks of the X11 state field.
const (
	maskShift   = 1 << 0
	maskLock    = 1 << 1
	maskControl = 1 << 2
	maskMod1    = 1 << 3
	maskMod2    = 1 << 4
	maskMod3    = 1 << 5
	maskMod4    = 1 << 6
	maskMod5    = 1 << 7
)

// Keysyms the keymap looks for.
const (
	symNumLock     = 0xff7f
	symModeSwitch  = 0xff7e
	symLevel3Shift = 0xfe03
	symAltL        = 0xffe9
	symAltR        = 0xffea
	symMetaL       = 0xffe7
	symMetaR       = 0xffe8
	symSuperL      = 0xffeb
	symSuperR      = 0xffec
)

// keymap is the server's core keyboard mapping: per keycode the keysyms
// of group 1 levels 1 and 2, group 2 levels 1 and 2, then group 1 levels
// 3 and 4 and group 2 levels 3 and 4 (the order an XKB server makes the
// core map in), and which modifier masks hold Alt, Super, Num Lock and
// the third level.
type keymap struct {
	first byte // the first keycode
	per   int  // keysyms per keycode
	syms  []uint32

	alt, super, numLock, level3 uint16
}

// syms returns the keysyms of a keycode, nil if it has none.
func (k *keymap) row(code byte) []uint32 {
	if k == nil || k.per == 0 || code < k.first {
		return nil
	}
	i := int(code-k.first) * k.per
	if i+k.per > len(k.syms) {
		return nil
	}
	return k.syms[i : i+k.per]
}

// setModifiers finds the masks of Alt, Super, Num Lock and the third
// level from the server's modifier mapping: keycodes per modifier, the
// eight modifiers in order.
func (k *keymap) setModifiers(keycodes []byte, perMod int) {
	k.alt, k.super, k.numLock, k.level3 = maskMod1, maskMod4, maskMod2, maskMod5
	found := map[*uint16]bool{}
	for mod := range 8 {
		mask := uint16(1) << mod
		if mod < 3 || (mod+1)*perMod > len(keycodes) {
			continue // Shift, Lock and Control are themselves
		}
		for _, code := range keycodes[mod*perMod : (mod+1)*perMod] {
			for _, s := range k.row(code) {
				var m *uint16
				switch s {
				case symAltL, symAltR, symMetaL, symMetaR:
					m = &k.alt
				case symSuperL, symSuperR:
					m = &k.super
				case symNumLock:
					m = &k.numLock
				case symLevel3Shift, symModeSwitch:
					m = &k.level3
				}
				if m != nil && !found[m] {
					*m, found[m] = mask, true
				}
			}
		}
	}
}

// codeOf returns a keycode that gives keysym s without modifiers or with
// Shift, or 0.
func (k *keymap) codeOf(s uint32) byte {
	if k == nil || k.per == 0 {
		return 0
	}
	for i, x := range k.syms {
		if x == s && i%k.per < 2 {
			return k.first + byte(i/k.per)
		}
	}
	return 0
}

// keysym returns the keysym a keycode gives in a state: the core
// modifiers in its low byte and the XKB group in bits 13 and 14.
func (k *keymap) keysym(code byte, state uint16) uint32 {
	row := k.row(code)
	if len(row) == 0 {
		return 0
	}
	at := func(i int) uint32 {
		if i < len(row) {
			return row[i]
		}
		return 0
	}
	group := int(state>>13) & 3
	base := 0 // columns of the group's levels 1 and 2
	if group > 0 && (at(2) != 0 || at(3) != 0) {
		base = 2
	}
	if state&k.level3 != 0 {
		if s := at(4 + base); s != 0 {
			if state&maskShift != 0 && at(5+base) != 0 {
				return at(5 + base)
			}
			return s
		}
	}
	lower, upper := at(base), at(base+1)
	if upper == 0 {
		if u := xkb.ToUpper(lower); u != lower {
			upper = u
		} else {
			upper = lower
		}
	}
	shift := state&maskShift != 0
	if state&k.numLock != 0 && isKeypad(upper) {
		if shift {
			return lower
		}
		return upper
	}
	letter := xkb.ToUpper(lower) == upper && upper != lower
	switch {
	case letter && (shift != (state&maskLock != 0)):
		return upper
	case letter:
		return lower
	case shift:
		return upper
	}
	return lower
}

func isKeypad(s uint32) bool { return s >= 0xff80 && s <= 0xffbd || s >= 0x11000000 && s <= 0x1100ffff }

// logical returns the character a key gives without modifiers in the
// current group, in lower case, or 0.
func (k *keymap) logical(code byte, state uint16) rune {
	r := unicode.ToLower(xkb.Rune(k.keysym(code, state&(3<<13))))
	if r < 0x20 || r == 0x7f {
		return 0
	}
	return r
}

// mods converts a state to modifiers.
func (k *keymap) mods(state uint16) platform.Modifiers {
	var m platform.Modifiers
	for _, c := range []struct {
		mask uint16
		mod  platform.Modifiers
	}{{maskShift, platform.ModShift}, {maskControl, platform.ModCtrl}, {k.alt, platform.ModAlt},
		{k.super, platform.ModSuper}, {maskLock, platform.ModCapsLock}, {k.numLock, platform.ModNumLock}} {
		if state&c.mask != 0 {
			m |= c.mod
		}
	}
	return m
}

// shortcut reports whether keys pressed in a state are a shortcut rather
// than text: Control, Alt or Super held.
func (k *keymap) shortcut(state uint16) bool {
	return state&(maskControl|k.alt|k.super) != 0
}

// keyText turns a keysym into the events of the text it types, through
// Compose: a sequence being composed shows as a preedit, a finished one
// commits its result, a broken one is dropped.
func keyText(c *xkb.ComposeState, w platform.Window, sym uint32) []platform.Event {
	if c != nil && c.Feed(sym) {
		switch c.Status() {
		case xkb.ComposeComposing:
			var pre []rune
			for _, s := range c.Sequence() {
				if r := xkb.DeadRune(s); r != 0 {
					pre = append(pre, r)
				}
			}
			s := string(pre)
			return []platform.Event{platform.PreeditEvent{Window: w, Text: s, CaretStart: len(s), CaretEnd: len(s)}}
		case xkb.ComposeComposed:
			if s, _ := c.Result(); s != "" {
				return []platform.Event{platform.TextEvent{Window: w, Text: s}}
			}
			return []platform.Event{platform.PreeditEvent{Window: w}}
		case xkb.ComposeCanceled:
			return []platform.Event{platform.PreeditEvent{Window: w}}
		}
	}
	if r := xkb.Rune(sym); r >= 0x20 && r != 0x7f {
		return []platform.Event{platform.TextEvent{Window: w, Text: string(r)}}
	}
	return nil
}
