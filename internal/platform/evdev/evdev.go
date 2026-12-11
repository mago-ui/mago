// Package evdev maps Linux input key codes (linux/input-event-codes.h), which
// Wayland sends as is and X11 sends plus 8, to platform keys.
package evdev

import "github.com/mago-ui/mago/internal/platform"

var keys = map[uint32]platform.Key{
	1: platform.KeyEscape,
	2: platform.Key1, 3: platform.Key2, 4: platform.Key3, 5: platform.Key4, 6: platform.Key5,
	7: platform.Key6, 8: platform.Key7, 9: platform.Key8, 10: platform.Key9, 11: platform.Key0,
	12: platform.KeyMinus, 13: platform.KeyEqual, 14: platform.KeyBackspace, 15: platform.KeyTab,
	16: platform.KeyQ, 17: platform.KeyW, 18: platform.KeyE, 19: platform.KeyR, 20: platform.KeyT,
	21: platform.KeyY, 22: platform.KeyU, 23: platform.KeyI, 24: platform.KeyO, 25: platform.KeyP,
	26: platform.KeyBracketLeft, 27: platform.KeyBracketRight, 28: platform.KeyEnter, 29: platform.KeyControlLeft,
	30: platform.KeyA, 31: platform.KeyS, 32: platform.KeyD, 33: platform.KeyF, 34: platform.KeyG,
	35: platform.KeyH, 36: platform.KeyJ, 37: platform.KeyK, 38: platform.KeyL,
	39: platform.KeySemicolon, 40: platform.KeyQuote, 41: platform.KeyBackquote,
	42: platform.KeyShiftLeft, 43: platform.KeyBackslash,
	44: platform.KeyZ, 45: platform.KeyX, 46: platform.KeyC, 47: platform.KeyV, 48: platform.KeyB,
	49: platform.KeyN, 50: platform.KeyM,
	51: platform.KeyComma, 52: platform.KeyPeriod, 53: platform.KeySlash, 54: platform.KeyShiftRight,
	55: platform.KeyNumpadMultiply, 56: platform.KeyAltLeft, 57: platform.KeySpace, 58: platform.KeyCapsLock,
	59: platform.KeyF1, 60: platform.KeyF2, 61: platform.KeyF3, 62: platform.KeyF4, 63: platform.KeyF5,
	64: platform.KeyF6, 65: platform.KeyF7, 66: platform.KeyF8, 67: platform.KeyF9, 68: platform.KeyF10,
	69: platform.KeyNumLock, 70: platform.KeyScrollLock,
	71: platform.KeyNumpad7, 72: platform.KeyNumpad8, 73: platform.KeyNumpad9, 74: platform.KeyNumpadSubtract,
	75: platform.KeyNumpad4, 76: platform.KeyNumpad5, 77: platform.KeyNumpad6, 78: platform.KeyNumpadAdd,
	79: platform.KeyNumpad1, 80: platform.KeyNumpad2, 81: platform.KeyNumpad3, 82: platform.KeyNumpad0,
	83: platform.KeyNumpadDecimal,
	86: platform.KeyIntlBackslash, 87: platform.KeyF11, 88: platform.KeyF12, 89: platform.KeyIntlRo,
	92: platform.KeyConvert, 93: platform.KeyKanaMode, 94: platform.KeyNonConvert, 95: platform.KeyNumpadComma,
	96: platform.KeyNumpadEnter, 97: platform.KeyControlRight, 98: platform.KeyNumpadDivide,
	99: platform.KeyPrintScreen, 100: platform.KeyAltRight,
	102: platform.KeyHome, 103: platform.KeyUp, 104: platform.KeyPageUp, 105: platform.KeyLeft,
	106: platform.KeyRight, 107: platform.KeyEnd, 108: platform.KeyDown, 109: platform.KeyPageDown,
	110: platform.KeyInsert, 111: platform.KeyDelete, 116: platform.KeyPower, 117: platform.KeyNumpadEqual,
	119: platform.KeyPause, 121: platform.KeyNumpadComma, 122: platform.KeyLang1, 123: platform.KeyLang2,
	124: platform.KeyIntlYen, 125: platform.KeyMetaLeft, 126: platform.KeyMetaRight, 127: platform.KeyContextMenu,
	183: platform.KeyF13, 184: platform.KeyF14, 185: platform.KeyF15, 186: platform.KeyF16,
	187: platform.KeyF17, 188: platform.KeyF18, 189: platform.KeyF19, 190: platform.KeyF20,
	191: platform.KeyF21, 192: platform.KeyF22, 193: platform.KeyF23, 194: platform.KeyF24,
}

// Key returns the key for an evdev code, or KeyNone.
func Key(code uint32) platform.Key { return keys[code] }
