package headless

import (
	"slices"
	"unicode"

	"github.com/mago-ui/mago/internal/platform"
)

// The headless keyboard has a US layout.
var usLayout = map[platform.Key][2]rune{
	platform.Key1: {'1', '!'}, platform.Key2: {'2', '@'}, platform.Key3: {'3', '#'},
	platform.Key4: {'4', '$'}, platform.Key5: {'5', '%'}, platform.Key6: {'6', '^'},
	platform.Key7: {'7', '&'}, platform.Key8: {'8', '*'}, platform.Key9: {'9', '('},
	platform.Key0: {'0', ')'}, platform.KeySpace: {' ', ' '},
	platform.KeyMinus: {'-', '_'}, platform.KeyEqual: {'=', '+'},
	platform.KeyBracketLeft: {'[', '{'}, platform.KeyBracketRight: {']', '}'},
	platform.KeyBackslash: {'\\', '|'}, platform.KeySemicolon: {';', ':'},
	platform.KeyQuote: {'\'', '"'}, platform.KeyBackquote: {'`', '~'},
	platform.KeyComma: {',', '<'}, platform.KeyPeriod: {'.', '>'}, platform.KeySlash: {'/', '?'},
}

// numpad gives digits with Num Lock on.
var numpad = map[platform.Key]rune{
	platform.KeyNumpad0: '0', platform.KeyNumpad1: '1', platform.KeyNumpad2: '2',
	platform.KeyNumpad3: '3', platform.KeyNumpad4: '4', platform.KeyNumpad5: '5',
	platform.KeyNumpad6: '6', platform.KeyNumpad7: '7', platform.KeyNumpad8: '8',
	platform.KeyNumpad9: '9', platform.KeyNumpadDecimal: '.',
	platform.KeyNumpadDivide: '/', platform.KeyNumpadMultiply: '*',
	platform.KeyNumpadSubtract: '-', platform.KeyNumpadAdd: '+',
}

// usKeys maps a character back to its key and whether it needs Shift.
var usKeys = map[rune]struct {
	key   platform.Key
	shift bool
}{}

func init() {
	for k := platform.KeyA; k <= platform.KeyZ; k++ {
		r := rune('a' + k - platform.KeyA)
		usLayout[k] = [2]rune{r, unicode.ToUpper(r)}
	}
	for k, rs := range usLayout {
		usKeys[rs[0]] = struct {
			key   platform.Key
			shift bool
		}{k, false}
		if rs[1] != rs[0] {
			usKeys[rs[1]] = struct {
				key   platform.Key
				shift bool
			}{k, true}
		}
	}
}

// keyText is the text a key types under mods, or "".
func keyText(k platform.Key, mods platform.Modifiers) string {
	if mods&(platform.ModCtrl|platform.ModAlt|platform.ModSuper) != 0 {
		return "" // a shortcut
	}
	if rs, ok := usLayout[k]; ok {
		shift := mods&platform.ModShift != 0
		if k >= platform.KeyA && k <= platform.KeyZ && mods&platform.ModCapsLock != 0 {
			shift = !shift
		}
		if shift {
			return string(rs[1])
		}
		return string(rs[0])
	}
	if r, ok := numpad[k]; ok {
		digit := r >= '0' && r <= '9' || r == '.'
		if !digit || mods&platform.ModNumLock != 0 {
			return string(r)
		}
	}
	return ""
}

// KeyDown presses a key. Pressing a held key again is an auto-repeat.
// Printable keys also send the TextEvent the US layout gives.
func (w *Window) KeyDown(k platform.Key) {
	defer w.lock()()
	repeat := w.held[k]
	if w.held == nil {
		w.held = map[platform.Key]bool{}
	}
	w.held[k] = true
	if !repeat {
		w.mods |= platform.ModifierOf(k)
		switch k {
		case platform.KeyCapsLock:
			w.mods ^= platform.ModCapsLock
		case platform.KeyNumLock:
			w.mods ^= platform.ModNumLock
		}
	}
	var logical rune
	if rs, ok := usLayout[k]; ok {
		logical = rs[0]
	}
	w.push(platform.KeyEvent{Window: w, Key: k, Pressed: true, Repeat: repeat, Logical: logical, Mods: w.mods, Time: w.d.clock})
	if s := keyText(k, w.mods); s != "" {
		w.push(platform.TextEvent{Window: w, Text: s})
	}
}

// KeyUp releases a key.
func (w *Window) KeyUp(k platform.Key) {
	defer w.lock()()
	delete(w.held, k)
	if m := platform.ModifierOf(k); m != 0 {
		still := false // the same modifier on the other side
		for h := range w.held {
			still = still || platform.ModifierOf(h) == m
		}
		if !still {
			w.mods &^= m
		}
	}
	var logical rune
	if rs, ok := usLayout[k]; ok {
		logical = rs[0]
	}
	w.push(platform.KeyEvent{Window: w, Key: k, Logical: logical, Mods: w.mods, Time: w.d.clock})
}

// Press presses and releases a key.
func (w *Window) Press(k platform.Key) {
	w.KeyDown(k)
	w.KeyUp(k)
}

// Shortcut presses the modifiers (their left keys), then the key, and
// releases them in reverse order.
func (w *Window) Shortcut(mods platform.Modifiers, k platform.Key) {
	keys := modKeys(mods)
	for _, m := range keys {
		w.KeyDown(m)
	}
	w.Press(k)
	slices.Reverse(keys)
	for _, m := range keys {
		w.KeyUp(m)
	}
}

func modKeys(mods platform.Modifiers) []platform.Key {
	var keys []platform.Key
	for _, m := range []struct {
		mod platform.Modifiers
		key platform.Key
	}{
		{platform.ModCtrl, platform.KeyControlLeft},
		{platform.ModAlt, platform.KeyAltLeft},
		{platform.ModSuper, platform.KeyMetaLeft},
		{platform.ModShift, platform.KeyShiftLeft},
	} {
		if mods&m.mod != 0 {
			keys = append(keys, m.key)
		}
	}
	return keys
}

// Type types s on the US keyboard, with Shift where needed. Characters the
// layout does not have arrive as TextEvents, as from an input method.
func (w *Window) Type(s string) {
	for _, r := range s {
		k, ok := usKeys[r]
		if !ok {
			w.Commit(string(r))
			continue
		}
		if k.shift {
			w.KeyDown(platform.KeyShiftLeft)
		}
		w.Press(k.key)
		if k.shift {
			w.KeyUp(platform.KeyShiftLeft)
		}
	}
}

// Input method.

// Preedit sends a preedit; caretStart and caretEnd are byte offsets in s.
func (w *Window) Preedit(s string, caretStart, caretEnd int) {
	defer w.lock()()
	w.push(platform.PreeditEvent{Window: w, Text: s, CaretStart: caretStart, CaretEnd: caretEnd})
}

// Commit sends committed text.
func (w *Window) Commit(s string) {
	defer w.lock()()
	w.push(platform.TextEvent{Window: w, Text: s})
}

// DeleteSurrounding asks to delete text around the caret (bytes).
func (w *Window) DeleteSurrounding(before, after int) {
	defer w.lock()()
	w.push(platform.DeleteSurroundingEvent{Window: w, Before: before, After: after})
}

// Candidates sends a candidate list for the application to draw.
func (w *Window) Candidates(items, labels []string, selected int) {
	defer w.lock()()
	w.push(platform.CandidatesEvent{Window: w, Items: items, Labels: labels, Selected: selected})
}

// Pointer.

func (w *Window) pointer(kind platform.PointerKind, b platform.Buttons) {
	w.push(platform.PointerEvent{Window: w, Kind: kind, X: w.px, Y: w.py, Button: b, Buttons: w.buttons, Mods: w.mods, Time: w.d.clock})
}

// MoveTo moves the mouse to x, y; the first move after Leave enters.
func (w *Window) MoveTo(x, y float32) {
	defer w.lock()()
	w.px, w.py = x, y
	if !w.inside {
		w.inside = true
		w.pointer(platform.PointerEnter, 0)
		return
	}
	w.pointer(platform.PointerMove, 0)
}

// Leave moves the mouse out of the window.
func (w *Window) Leave() {
	defer w.lock()()
	if w.inside {
		w.inside = false
		w.pointer(platform.PointerLeave, 0)
	}
}

// ButtonDown presses a mouse button where the mouse is.
func (w *Window) ButtonDown(b platform.Buttons) {
	defer w.lock()()
	w.buttons |= b
	w.pointer(platform.PointerPress, b)
}

// ButtonUp releases a mouse button.
func (w *Window) ButtonUp(b platform.Buttons) {
	defer w.lock()()
	w.buttons &^= b
	w.pointer(platform.PointerRelease, b)
}

// Click moves to x, y and clicks the left button.
func (w *Window) Click(x, y float32) {
	w.MoveTo(x, y)
	w.ButtonDown(platform.ButtonLeft)
	w.ButtonUp(platform.ButtonLeft)
}

// Touch sends touch point id at x, y.
func (w *Window) Touch(kind platform.PointerKind, id int, x, y float32) {
	defer w.lock()()
	w.push(platform.PointerEvent{Window: w, Kind: kind, Device: platform.DeviceTouch, ID: id, X: x, Y: y, Mods: w.mods, Time: w.d.clock})
}

// Scroll scrolls where the mouse is.
func (w *Window) Scroll(dx, dy float32, unit platform.ScrollUnit, phase platform.Phase) {
	defer w.lock()()
	w.push(platform.ScrollEvent{Window: w, X: w.px, Y: w.py, DX: dx, DY: dy, Unit: unit, Phase: phase, Mods: w.mods, Time: w.d.clock})
}

// Gesture sends a touchpad pinch or rotation where the mouse is.
func (w *Window) Gesture(scale, rotation float32, phase platform.Phase) {
	defer w.lock()()
	w.push(platform.GestureEvent{Window: w, X: w.px, Y: w.py, Scale: scale, Rotation: rotation, Phase: phase, Time: w.d.clock})
}
