package cocoa

import (
	"path/filepath"
	"strings"
	"unicode"
	"unicode/utf16"
	"unicode/utf8"

	"github.com/mago-ui/mago/internal/platform"
)

// keyCodes maps macOS virtual key codes (kVK_*, NSEvent.keyCode) to keys,
// after the W3C KeyboardEvent.code table for macOS.
var keyCodes = map[uint16]platform.Key{
	0x00: platform.KeyA, 0x01: platform.KeyS, 0x02: platform.KeyD, 0x03: platform.KeyF,
	0x04: platform.KeyH, 0x05: platform.KeyG, 0x06: platform.KeyZ, 0x07: platform.KeyX,
	0x08: platform.KeyC, 0x09: platform.KeyV, 0x0a: platform.KeyIntlBackslash, 0x0b: platform.KeyB,
	0x0c: platform.KeyQ, 0x0d: platform.KeyW, 0x0e: platform.KeyE, 0x0f: platform.KeyR,
	0x10: platform.KeyY, 0x11: platform.KeyT,
	0x12: platform.Key1, 0x13: platform.Key2, 0x14: platform.Key3, 0x15: platform.Key4,
	0x16: platform.Key6, 0x17: platform.Key5, 0x18: platform.KeyEqual, 0x19: platform.Key9,
	0x1a: platform.Key7, 0x1b: platform.KeyMinus, 0x1c: platform.Key8, 0x1d: platform.Key0,
	0x1e: platform.KeyBracketRight, 0x1f: platform.KeyO, 0x20: platform.KeyU, 0x21: platform.KeyBracketLeft,
	0x22: platform.KeyI, 0x23: platform.KeyP, 0x24: platform.KeyEnter, 0x25: platform.KeyL,
	0x26: platform.KeyJ, 0x27: platform.KeyQuote, 0x28: platform.KeyK, 0x29: platform.KeySemicolon,
	0x2a: platform.KeyBackslash, 0x2b: platform.KeyComma, 0x2c: platform.KeySlash, 0x2d: platform.KeyN,
	0x2e: platform.KeyM, 0x2f: platform.KeyPeriod, 0x30: platform.KeyTab, 0x31: platform.KeySpace,
	0x32: platform.KeyBackquote, 0x33: platform.KeyBackspace, 0x35: platform.KeyEscape,
	0x36: platform.KeyMetaRight, 0x37: platform.KeyMetaLeft, 0x38: platform.KeyShiftLeft,
	0x39: platform.KeyCapsLock, 0x3a: platform.KeyAltLeft, 0x3b: platform.KeyControlLeft,
	0x3c: platform.KeyShiftRight, 0x3d: platform.KeyAltRight, 0x3e: platform.KeyControlRight,
	0x40: platform.KeyF17, 0x41: platform.KeyNumpadDecimal, 0x43: platform.KeyNumpadMultiply,
	0x45: platform.KeyNumpadAdd, 0x47: platform.KeyNumLock, // Clear
	0x4b: platform.KeyNumpadDivide, 0x4c: platform.KeyNumpadEnter, 0x4e: platform.KeyNumpadSubtract,
	0x4f: platform.KeyF18, 0x50: platform.KeyF19, 0x51: platform.KeyNumpadEqual,
	0x52: platform.KeyNumpad0, 0x53: platform.KeyNumpad1, 0x54: platform.KeyNumpad2, 0x55: platform.KeyNumpad3,
	0x56: platform.KeyNumpad4, 0x57: platform.KeyNumpad5, 0x58: platform.KeyNumpad6, 0x59: platform.KeyNumpad7,
	0x5a: platform.KeyF20, 0x5b: platform.KeyNumpad8, 0x5c: platform.KeyNumpad9,
	0x5d: platform.KeyIntlYen, 0x5e: platform.KeyIntlRo, 0x5f: platform.KeyNumpadComma,
	0x60: platform.KeyF5, 0x61: platform.KeyF6, 0x62: platform.KeyF7, 0x63: platform.KeyF3,
	0x64: platform.KeyF8, 0x65: platform.KeyF9, 0x66: platform.KeyLang2, // 英数
	0x67: platform.KeyF11, 0x68: platform.KeyLang1, // かな
	0x69: platform.KeyF13, 0x6a: platform.KeyF16, 0x6b: platform.KeyF14, 0x6d: platform.KeyF10,
	0x6e: platform.KeyContextMenu, 0x6f: platform.KeyF12, 0x71: platform.KeyF15,
	0x72: platform.KeyInsert, // Help
	0x73: platform.KeyHome, 0x74: platform.KeyPageUp, 0x75: platform.KeyDelete, 0x76: platform.KeyF4,
	0x77: platform.KeyEnd, 0x78: platform.KeyF2, 0x79: platform.KeyPageDown, 0x7a: platform.KeyF1,
	0x7b: platform.KeyLeft, 0x7c: platform.KeyRight, 0x7d: platform.KeyDown, 0x7e: platform.KeyUp,
}

// NSEvent modifier flags (NSEventModifierFlag*).
const (
	flagCapsLock = 1 << 16
	flagShift    = 1 << 17
	flagControl  = 1 << 18
	flagOption   = 1 << 19
	flagCommand  = 1 << 20
)

// The device-dependent bits of the modifier flags (NX_DEVICE*KEYMASK):
// which of the left and right keys is down.
var modifierBits = map[platform.Key]uint{
	platform.KeyControlLeft: 0x0001, platform.KeyShiftLeft: 0x0002, platform.KeyShiftRight: 0x0004,
	platform.KeyMetaLeft: 0x0008, platform.KeyMetaRight: 0x0010, platform.KeyAltLeft: 0x0020,
	platform.KeyAltRight: 0x0040, platform.KeyControlRight: 0x2000,
}

// mods converts NSEvent modifier flags. Command is ModSuper, Option is
// ModAlt.
func mods(flags uint) platform.Modifiers {
	var m platform.Modifiers
	if flags&flagShift != 0 {
		m |= platform.ModShift
	}
	if flags&flagControl != 0 {
		m |= platform.ModCtrl
	}
	if flags&flagOption != 0 {
		m |= platform.ModAlt
	}
	if flags&flagCommand != 0 {
		m |= platform.ModSuper
	}
	if flags&flagCapsLock != 0 {
		m |= platform.ModCapsLock
	}
	return m
}

// modifierDown tells, from the flags of a flagsChanged event, whether the
// modifier key k is down now; ok is false if k is no modifier. Caps Lock
// reports its lock.
func modifierDown(k platform.Key, flags uint) (down, ok bool) {
	if k == platform.KeyCapsLock {
		return flags&flagCapsLock != 0, true
	}
	bit, ok := modifierBits[k]
	if !ok {
		return false, false
	}
	if flags&bit != 0 {
		return true, true
	}
	// Some keyboards and remote sessions do not set the device bits:
	// then the key's own flag says it.
	if flags&0x207f == 0 {
		return mods(flags)&platform.ModifierOf(k) != 0, true
	}
	return false, true
}

// isText reports whether r is text: no control character and none of
// the private-use characters AppKit gives function keys (0xF700–0xF8FF).
func isText(r rune) bool {
	return r >= 0x20 && r != 0x7f && (r < 0xf700 || r > 0xf8ff) && r != utf8.RuneError
}

// textOnly drops what is not text from s.
func textOnly(s string) string {
	return strings.Map(func(r rune) rune {
		if isText(r) {
			return r
		}
		return -1
	}, s)
}

// logical returns the character a key gives without modifiers, in lower
// case, from the characters AppKit reports for it, or 0.
func logical(chars string) rune {
	r, n := utf8.DecodeRuneInString(chars)
	if n == 0 || n != len(chars) || !isText(r) {
		return 0
	}
	return unicode.ToLower(r)
}

// utf16Len returns the length of s in UTF-16 code units, AppKit's string
// unit.
func utf16Len(s string) int {
	n := 0
	for _, r := range s {
		n += utf16.RuneLen(r)
	}
	return n
}

// utf16Offset converts a byte offset in s to UTF-16 code units.
func utf16Offset(s string, b int) int {
	return utf16Len(s[:min(max(b, 0), len(s))])
}

// byteOffset converts an offset in UTF-16 code units in s to bytes; an
// offset inside a surrogate pair goes to the start of its character.
func byteOffset(s string, u int) int {
	n := 0
	for i, r := range s {
		n += utf16.RuneLen(r)
		if n > u {
			return i
		}
	}
	return len(s)
}

// Phases of NSEvent.phase and momentumPhase (NSEventPhase*).
const (
	phaseBegan      = 1
	phaseStationary = 2
	phaseChanged    = 4
	phaseEnded      = 8
	phaseCancelled  = 16
	phaseMayBegin   = 32
)

// gesturePhase converts the phase and momentum phase of a scroll or
// gesture event.
func gesturePhase(phase, momentum uint) platform.Phase {
	if momentum != 0 {
		if momentum&(phaseEnded|phaseCancelled) != 0 {
			return platform.PhaseEnd
		}
		return platform.PhaseMomentum
	}
	switch {
	case phase&(phaseBegan|phaseMayBegin) != 0:
		return platform.PhaseBegin
	case phase&(phaseChanged|phaseStationary) != 0:
		return platform.PhaseUpdate
	case phase&phaseEnded != 0:
		return platform.PhaseEnd
	case phase&phaseCancelled != 0:
		return platform.PhaseCancel
	}
	return platform.PhaseNone
}

// Drag operations (NSDragOperation*).
const (
	dragOpNone    = 0
	dragOpCopy    = 1
	dragOpLink    = 2
	dragOpGeneric = 4
	dragOpMove    = 16
)

// dropActions converts the operations a drag source allows.
func dropActions(ops uint) platform.DropAction {
	var a platform.DropAction
	if ops&dragOpCopy != 0 {
		a |= platform.DropCopy
	}
	if ops&(dragOpMove|dragOpGeneric) != 0 { // Finder offers a move as generic
		a |= platform.DropMove
	}
	return a
}

// dragOps converts drop actions to drag operations.
func dragOps(a platform.DropAction) uint {
	var ops uint
	if a&platform.DropCopy != 0 {
		ops |= dragOpCopy
	}
	if a&platform.DropMove != 0 {
		ops |= dragOpMove | dragOpGeneric
	}
	return ops
}

// dragOp is the one operation a drop does: the application's answer
// narrowed to what the source allows, copy before move.
func dragOp(accept platform.DropAction, allowed uint) uint {
	switch {
	case accept&platform.DropCopy != 0 && allowed&dragOpCopy != 0:
		return dragOpCopy
	case accept&platform.DropMove != 0 && allowed&dragOpMove != 0:
		return dragOpMove
	case accept&platform.DropMove != 0 && allowed&dragOpGeneric != 0:
		return dragOpGeneric
	}
	return dragOpNone
}

// dropAction converts the operation a drop did.
func dropAction(op uint) platform.DropAction {
	switch {
	case op&dragOpCopy != 0:
		return platform.DropCopy
	case op&(dragOpMove|dragOpGeneric) != 0:
		return platform.DropMove
	}
	return platform.DropNone
}

// extensions returns the file name extensions of dialog filters for
// NSOpenPanel.allowedFileTypes, or nil if any file goes ("*", "*.*").
func extensions(filters []platform.FileFilter) []string {
	var exts []string
	for _, f := range filters {
		for _, p := range f.Patterns {
			p = strings.TrimPrefix(filepath.Base(p), "*")
			p = strings.TrimPrefix(p, ".")
			if p == "" || p == "*" || strings.ContainsAny(p, "*?[") {
				return nil
			}
			exts = append(exts, p)
		}
	}
	return exts
}

// keyEquivalent returns the key equivalent of a menu item: its character,
// or the character AppKit gives a key without one (NSF1FunctionKey,
// NSUpArrowFunctionKey…); "" if there is none.
func keyEquivalent(r rune, k platform.Key) string {
	if r != 0 {
		return string(r)
	}
	switch {
	case k >= platform.KeyF1 && k <= platform.KeyF12:
		return string(rune(0xf704 + int(k-platform.KeyF1)))
	case k >= platform.KeyF13 && k <= platform.KeyF24:
		return string(rune(0xf710 + int(k-platform.KeyF13)))
	}
	c, ok := map[platform.Key]rune{
		platform.KeyUp: 0xf700, platform.KeyDown: 0xf701, platform.KeyLeft: 0xf702, platform.KeyRight: 0xf703,
		platform.KeyInsert: 0xf727, platform.KeyDelete: 0xf728, platform.KeyHome: 0xf729, platform.KeyEnd: 0xf72b,
		platform.KeyPageUp: 0xf72c, platform.KeyPageDown: 0xf72d,
		platform.KeyEnter: '\r', platform.KeyNumpadEnter: 0x03, platform.KeyEscape: 0x1b, platform.KeyTab: '\t',
		platform.KeyBackspace: 0x08, platform.KeySpace: ' ',
	}[k]
	if !ok {
		return ""
	}
	return string(c)
}

// modifierMask converts modifiers to NSEvent modifier flags.
func modifierMask(m platform.Modifiers) uint {
	var f uint
	if m&platform.ModShift != 0 {
		f |= flagShift
	}
	if m&platform.ModCtrl != 0 {
		f |= flagControl
	}
	if m&platform.ModAlt != 0 {
		f |= flagOption
	}
	if m&platform.ModSuper != 0 {
		f |= flagCommand
	}
	return f
}

// appMenus splits the application's menus for macOS: the items with the
// About, Settings and Quit roles go to the application menu, and the
// dividers left at the edges of a menu go away.
func appMenus(menus []platform.Menu) (about, settings, quit *platform.MenuItem, rest []platform.Menu) {
	for _, m := range menus {
		var items []platform.MenuItem
		for _, it := range m.Items {
			switch it.Role {
			case platform.RoleAbout:
				about = &it
				continue
			case platform.RoleSettings:
				settings = &it
				continue
			case platform.RoleQuit:
				quit = &it
				continue
			}
			if len(items) == 0 {
				it.Divider = false
			}
			items = append(items, it)
		}
		if len(items) > 0 {
			rest = append(rest, platform.Menu{Title: m.Title, Items: items})
		}
	}
	return about, settings, quit, rest
}
