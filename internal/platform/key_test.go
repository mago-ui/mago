package platform

import "testing"

// HID usage IDs from the USB HID Usage Tables, keyboard page 0x07.
func TestKeyValues(t *testing.T) {
	for k, want := range map[Key]uint16{
		KeyA: 0x04, KeyZ: 0x1d, Key1: 0x1e, Key0: 0x27, KeyEnter: 0x28, KeySpace: 0x2c,
		KeyIntlHash: 0x32, KeySlash: 0x38, KeyCapsLock: 0x39, KeyF1: 0x3a, KeyF12: 0x45,
		KeyPrintScreen: 0x46, KeyDelete: 0x4c, KeyUp: 0x52, KeyNumLock: 0x53,
		KeyNumpadEnter: 0x58, KeyNumpad1: 0x59, KeyNumpad0: 0x62, KeyNumpadDecimal: 0x63,
		KeyIntlBackslash: 0x64, KeyContextMenu: 0x65, KeyNumpadEqual: 0x67, KeyF13: 0x68, KeyF24: 0x73,
	} {
		if uint16(k) != want {
			t.Errorf("%v = %#x, want %#x", k, uint16(k), want)
		}
	}
}

func TestKeyNames(t *testing.T) {
	for k, want := range map[Key]string{
		KeyA: "KeyA", Key0: "Digit0", Key5: "Digit5", KeyF24: "F24", KeyNumpad7: "Numpad7",
		KeyLeft: "ArrowLeft", KeyMetaRight: "MetaRight", Key(0x99): "Key(0x99)",
	} {
		if k.String() != want {
			t.Errorf("%#x: %q, want %q", uint16(k), k.String(), want)
		}
	}
	if s := (ModCtrl | ModShift).String(); s != "Shift+Ctrl" {
		t.Errorf("mods: %q", s)
	}
}
