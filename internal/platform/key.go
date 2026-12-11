package platform

import (
	"fmt"
	"strings"
)

// Key is a physical key: its position on the keyboard, not what the layout
// prints on it. Values are USB HID usage IDs (keyboard page 0x07), the
// common ground of evdev codes, Windows scan codes and macOS virtual key
// codes. Names follow the W3C KeyboardEvent.code values (KeyA is the key
// that types "a" on a US layout and "ф" on a Russian one).
type Key uint16

// Keys in HID usage order (0x04–0x73).
const (
	KeyNone Key = 0

	KeyA Key = 0x04 + iota - 1
	KeyB
	KeyC
	KeyD
	KeyE
	KeyF
	KeyG
	KeyH
	KeyI
	KeyJ
	KeyK
	KeyL
	KeyM
	KeyN
	KeyO
	KeyP
	KeyQ
	KeyR
	KeyS
	KeyT
	KeyU
	KeyV
	KeyW
	KeyX
	KeyY
	KeyZ
	Key1
	Key2
	Key3
	Key4
	Key5
	Key6
	Key7
	Key8
	Key9
	Key0
	KeyEnter
	KeyEscape
	KeyBackspace
	KeyTab
	KeySpace
	KeyMinus
	KeyEqual
	KeyBracketLeft
	KeyBracketRight
	KeyBackslash
	KeyIntlHash // the key left of Enter on ISO keyboards
	KeySemicolon
	KeyQuote
	KeyBackquote
	KeyComma
	KeyPeriod
	KeySlash
	KeyCapsLock
	KeyF1
	KeyF2
	KeyF3
	KeyF4
	KeyF5
	KeyF6
	KeyF7
	KeyF8
	KeyF9
	KeyF10
	KeyF11
	KeyF12
	KeyPrintScreen
	KeyScrollLock
	KeyPause
	KeyInsert
	KeyHome
	KeyPageUp
	KeyDelete
	KeyEnd
	KeyPageDown
	KeyRight
	KeyLeft
	KeyDown
	KeyUp
	KeyNumLock
	KeyNumpadDivide
	KeyNumpadMultiply
	KeyNumpadSubtract
	KeyNumpadAdd
	KeyNumpadEnter
	KeyNumpad1
	KeyNumpad2
	KeyNumpad3
	KeyNumpad4
	KeyNumpad5
	KeyNumpad6
	KeyNumpad7
	KeyNumpad8
	KeyNumpad9
	KeyNumpad0
	KeyNumpadDecimal
	KeyIntlBackslash // the key right of left Shift on ISO keyboards
	KeyContextMenu
	KeyPower
	KeyNumpadEqual
	KeyF13
	KeyF14
	KeyF15
	KeyF16
	KeyF17
	KeyF18
	KeyF19
	KeyF20
	KeyF21
	KeyF22
	KeyF23
	KeyF24
)

// Keys after F24: international keys and modifiers.
const (
	KeyNumpadComma  Key = 0x85
	KeyIntlRo       Key = 0x87 // Japanese ろ
	KeyKanaMode     Key = 0x88 // Japanese かな
	KeyIntlYen      Key = 0x89 // Japanese ¥
	KeyConvert      Key = 0x8a // Japanese 変換
	KeyNonConvert   Key = 0x8b // Japanese 無変換
	KeyLang1        Key = 0x90 // Korean 한/영, Japanese かな on Macs
	KeyLang2        Key = 0x91 // Korean 한자, Japanese 英数 on Macs
	KeyControlLeft  Key = 0xe0
	KeyShiftLeft    Key = 0xe1
	KeyAltLeft      Key = 0xe2
	KeyMetaLeft     Key = 0xe3 // Windows, Command, Super
	KeyControlRight Key = 0xe4
	KeyShiftRight   Key = 0xe5
	KeyAltRight     Key = 0xe6
	KeyMetaRight    Key = 0xe7
)

var keyNames = map[Key]string{
	KeyEnter: "Enter", KeyEscape: "Escape", KeyBackspace: "Backspace", KeyTab: "Tab",
	KeySpace: "Space", KeyMinus: "Minus", KeyEqual: "Equal",
	KeyBracketLeft: "BracketLeft", KeyBracketRight: "BracketRight", KeyBackslash: "Backslash",
	KeyIntlHash: "IntlHash", KeySemicolon: "Semicolon", KeyQuote: "Quote", KeyBackquote: "Backquote",
	KeyComma: "Comma", KeyPeriod: "Period", KeySlash: "Slash", KeyCapsLock: "CapsLock",
	KeyPrintScreen: "PrintScreen", KeyScrollLock: "ScrollLock", KeyPause: "Pause",
	KeyInsert: "Insert", KeyHome: "Home", KeyPageUp: "PageUp", KeyDelete: "Delete",
	KeyEnd: "End", KeyPageDown: "PageDown",
	KeyRight: "ArrowRight", KeyLeft: "ArrowLeft", KeyDown: "ArrowDown", KeyUp: "ArrowUp",
	KeyNumLock: "NumLock", KeyNumpadDivide: "NumpadDivide", KeyNumpadMultiply: "NumpadMultiply",
	KeyNumpadSubtract: "NumpadSubtract", KeyNumpadAdd: "NumpadAdd", KeyNumpadEnter: "NumpadEnter",
	KeyNumpadDecimal: "NumpadDecimal", KeyIntlBackslash: "IntlBackslash",
	KeyContextMenu: "ContextMenu", KeyPower: "Power", KeyNumpadEqual: "NumpadEqual",
	KeyNumpadComma: "NumpadComma", KeyIntlRo: "IntlRo", KeyKanaMode: "KanaMode",
	KeyIntlYen: "IntlYen", KeyConvert: "Convert", KeyNonConvert: "NonConvert",
	KeyLang1: "Lang1", KeyLang2: "Lang2",
	KeyControlLeft: "ControlLeft", KeyShiftLeft: "ShiftLeft", KeyAltLeft: "AltLeft", KeyMetaLeft: "MetaLeft",
	KeyControlRight: "ControlRight", KeyShiftRight: "ShiftRight", KeyAltRight: "AltRight", KeyMetaRight: "MetaRight",
}

func init() {
	for k := KeyA; k <= KeyZ; k++ {
		keyNames[k] = "Key" + string(rune('A'+k-KeyA))
	}
	for k := Key1; k <= Key9; k++ {
		keyNames[k] = "Digit" + string(rune('1'+k-Key1))
	}
	keyNames[Key0] = "Digit0"
	for k := KeyNumpad1; k <= KeyNumpad9; k++ {
		keyNames[k] = "Numpad" + string(rune('1'+k-KeyNumpad1))
	}
	keyNames[KeyNumpad0] = "Numpad0"
	for k := KeyF1; k <= KeyF12; k++ {
		keyNames[k] = fmt.Sprintf("F%d", k-KeyF1+1)
	}
	for k := KeyF13; k <= KeyF24; k++ {
		keyNames[k] = fmt.Sprintf("F%d", k-KeyF13+13)
	}
}

// String returns the W3C code name, or "Key(0x..)" for keys without one.
func (k Key) String() string {
	if n, ok := keyNames[k]; ok {
		return n
	}
	return fmt.Sprintf("Key(%#x)", uint16(k))
}

// Modifiers is a set of modifier keys and locks.
type Modifiers uint8

// Modifiers.
const (
	ModShift Modifiers = 1 << iota
	ModCtrl
	ModAlt
	ModSuper // Windows, Command, Super
	ModCapsLock
	ModNumLock
)

func (m Modifiers) String() string {
	if m == 0 {
		return "0"
	}
	var b strings.Builder
	for i, n := range []string{"Shift", "Ctrl", "Alt", "Super", "CapsLock", "NumLock"} {
		if m&(1<<i) != 0 {
			if b.Len() > 0 {
				b.WriteByte('+')
			}
			b.WriteString(n)
		}
	}
	return b.String()
}

// ModifierOf returns the modifier a key holds while pressed, or 0.
func ModifierOf(k Key) Modifiers {
	switch k {
	case KeyShiftLeft, KeyShiftRight:
		return ModShift
	case KeyControlLeft, KeyControlRight:
		return ModCtrl
	case KeyAltLeft, KeyAltRight:
		return ModAlt
	case KeyMetaLeft, KeyMetaRight:
		return ModSuper
	}
	return 0
}
