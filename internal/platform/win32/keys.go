package win32

import "github.com/mago-ui/mago/internal/platform"

// scanKeys maps Windows scan codes (set 1, as in WM_KEYDOWN's lParam bits
// 16–23) to keys; extended keys (bit 24, an E0 prefix) are at 0x100 + code.
// The table follows the W3C KeyboardEvent.code mapping for Windows.
var scanKeys = map[uint16]platform.Key{
	0x01: platform.KeyEscape,
	0x02: platform.Key1, 0x03: platform.Key2, 0x04: platform.Key3, 0x05: platform.Key4,
	0x06: platform.Key5, 0x07: platform.Key6, 0x08: platform.Key7, 0x09: platform.Key8,
	0x0a: platform.Key9, 0x0b: platform.Key0,
	0x0c: platform.KeyMinus, 0x0d: platform.KeyEqual, 0x0e: platform.KeyBackspace, 0x0f: platform.KeyTab,
	0x10: platform.KeyQ, 0x11: platform.KeyW, 0x12: platform.KeyE, 0x13: platform.KeyR, 0x14: platform.KeyT,
	0x15: platform.KeyY, 0x16: platform.KeyU, 0x17: platform.KeyI, 0x18: platform.KeyO, 0x19: platform.KeyP,
	0x1a: platform.KeyBracketLeft, 0x1b: platform.KeyBracketRight, 0x1c: platform.KeyEnter,
	0x1d: platform.KeyControlLeft,
	0x1e: platform.KeyA, 0x1f: platform.KeyS, 0x20: platform.KeyD, 0x21: platform.KeyF, 0x22: platform.KeyG,
	0x23: platform.KeyH, 0x24: platform.KeyJ, 0x25: platform.KeyK, 0x26: platform.KeyL,
	0x27: platform.KeySemicolon, 0x28: platform.KeyQuote, 0x29: platform.KeyBackquote,
	0x2a: platform.KeyShiftLeft, 0x2b: platform.KeyBackslash,
	0x2c: platform.KeyZ, 0x2d: platform.KeyX, 0x2e: platform.KeyC, 0x2f: platform.KeyV, 0x30: platform.KeyB,
	0x31: platform.KeyN, 0x32: platform.KeyM,
	0x33: platform.KeyComma, 0x34: platform.KeyPeriod, 0x35: platform.KeySlash, 0x36: platform.KeyShiftRight,
	0x37: platform.KeyNumpadMultiply, 0x38: platform.KeyAltLeft, 0x39: platform.KeySpace, 0x3a: platform.KeyCapsLock,
	0x3b: platform.KeyF1, 0x3c: platform.KeyF2, 0x3d: platform.KeyF3, 0x3e: platform.KeyF4, 0x3f: platform.KeyF5,
	0x40: platform.KeyF6, 0x41: platform.KeyF7, 0x42: platform.KeyF8, 0x43: platform.KeyF9, 0x44: platform.KeyF10,
	0x45: platform.KeyPause, 0x46: platform.KeyScrollLock,
	0x47: platform.KeyNumpad7, 0x48: platform.KeyNumpad8, 0x49: platform.KeyNumpad9, 0x4a: platform.KeyNumpadSubtract,
	0x4b: platform.KeyNumpad4, 0x4c: platform.KeyNumpad5, 0x4d: platform.KeyNumpad6, 0x4e: platform.KeyNumpadAdd,
	0x4f: platform.KeyNumpad1, 0x50: platform.KeyNumpad2, 0x51: platform.KeyNumpad3,
	0x52: platform.KeyNumpad0, 0x53: platform.KeyNumpadDecimal,
	0x56: platform.KeyIntlBackslash, 0x57: platform.KeyF11, 0x58: platform.KeyF12, 0x59: platform.KeyNumpadEqual,
	0x64: platform.KeyF13, 0x65: platform.KeyF14, 0x66: platform.KeyF15, 0x67: platform.KeyF16,
	0x68: platform.KeyF17, 0x69: platform.KeyF18, 0x6a: platform.KeyF19, 0x6b: platform.KeyF20,
	0x6c: platform.KeyF21, 0x6d: platform.KeyF22, 0x6e: platform.KeyF23,
	0x70: platform.KeyKanaMode, 0x73: platform.KeyIntlRo, 0x76: platform.KeyF24,
	0x79: platform.KeyConvert, 0x7b: platform.KeyNonConvert, 0x7d: platform.KeyIntlYen, 0x7e: platform.KeyNumpadComma,
	0xf1: platform.KeyLang2, 0xf2: platform.KeyLang1,

	0x11c: platform.KeyNumpadEnter, 0x11d: platform.KeyControlRight, 0x135: platform.KeyNumpadDivide,
	0x137: platform.KeyPrintScreen, 0x138: platform.KeyAltRight, 0x145: platform.KeyNumLock,
	0x146: platform.KeyPause, // Ctrl+Pause (Break)
	0x147: platform.KeyHome, 0x148: platform.KeyUp, 0x149: platform.KeyPageUp,
	0x14b: platform.KeyLeft, 0x14d: platform.KeyRight,
	0x14f: platform.KeyEnd, 0x150: platform.KeyDown, 0x151: platform.KeyPageDown,
	0x152: platform.KeyInsert, 0x153: platform.KeyDelete,
	0x15b: platform.KeyMetaLeft, 0x15c: platform.KeyMetaRight, 0x15d: platform.KeyContextMenu, 0x15e: platform.KeyPower,
}

// keyFromLParam returns the key of a WM_KEYDOWN/WM_KEYUP message.
func keyFromLParam(lParam uintptr) platform.Key {
	code := uint16(lParam >> 16 & 0xff)
	if lParam>>24&1 != 0 {
		code |= 0x100
	}
	return scanKeys[code]
}
