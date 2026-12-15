package terminal

import (
	"fmt"
	"unicode"

	"github.com/mago-ui/mago/ui"
	"github.com/mago-ui/mago/ui/key"
)

// EncodeKey returns the bytes xterm sends for a key press in the modes
// of s, or nil when the key sends nothing of its own: text, which comes
// as ui.TextEvent, and shortcuts with Super (Command), which belong to
// the application. altIsMeta makes Alt+key send ESC and the key, as on
// Linux and Windows; on macOS Option types characters instead.
func EncodeKey(e ui.KeyEvent, s Snapshot, altIsMeta bool) []byte {
	mods := e.Mods &^ (key.ModCapsLock | key.ModNumLock)
	if mods&key.ModSuper != 0 {
		return nil
	}
	shift, alt, ctrl := mods&key.ModShift != 0, mods&key.ModAlt != 0, mods&key.ModCtrl != 0
	m := 1
	if shift {
		m++
	}
	if alt {
		m += 2
	}
	if ctrl {
		m += 4
	}
	meta := func(b string) []byte {
		if alt && altIsMeta {
			return []byte("\x1b" + b)
		}
		return []byte(b)
	}
	// Cursor keys: ESC [ A, or ESC O A in application mode, or with
	// modifiers ESC [ 1 ; m A.
	letter := map[key.Code]string{key.Up: "A", key.Down: "B", key.Right: "C", key.Left: "D", key.Home: "H", key.End: "F",
		key.F1: "P", key.F2: "Q", key.F3: "R", key.F4: "S"}
	if l, ok := letter[e.Key]; ok {
		f := e.Key >= key.F1 && e.Key <= key.F4
		switch {
		case m > 1:
			return fmt.Appendf(nil, "\x1b[1;%d%s", m, l)
		case f || s.AppCursor:
			return []byte("\x1bO" + l)
		}
		return []byte("\x1b[" + l)
	}
	tilde := map[key.Code]int{key.Insert: 2, key.Delete: 3, key.PageUp: 5, key.PageDown: 6,
		key.F5: 15, key.F6: 17, key.F7: 18, key.F8: 19, key.F9: 20, key.F10: 21, key.F11: 23, key.F12: 24}
	if n, ok := tilde[e.Key]; ok {
		if m > 1 {
			return fmt.Appendf(nil, "\x1b[%d;%d~", n, m)
		}
		return fmt.Appendf(nil, "\x1b[%d~", n)
	}
	switch e.Key {
	case key.Enter, key.NumpadEnter:
		return meta("\r")
	case key.Tab:
		if shift {
			return []byte("\x1b[Z")
		}
		return []byte("\t")
	case key.Backspace:
		if ctrl {
			return meta("\x08")
		}
		return meta("\x7f")
	case key.Escape:
		return []byte("\x1b")
	}
	// The letter the key gives, or its physical letter on other layouts.
	r := e.Rune
	if (r == 0 || r >= 0x80) && e.Key >= key.A && e.Key <= key.Z {
		r = rune('a' + (e.Key - key.A))
	}
	if ctrl && !alt || ctrl && alt && altIsMeta {
		var c byte
		switch {
		case r >= 'a' && r <= 'z':
			c = byte(r-'a') + 1
		case e.Key == key.Space || r == '@' || e.Key == key.Digit2:
			c = 0
		case r == '[' || e.Key == key.Digit3:
			c = 0x1b
		case r == '\\' || e.Key == key.Digit4:
			c = 0x1c
		case r == ']' || e.Key == key.Digit5:
			c = 0x1d
		case r == '^' || e.Key == key.Digit6:
			c = 0x1e
		case r == '_' || r == '-' || r == '/' || e.Key == key.Digit7:
			c = 0x1f
		case e.Key == key.Digit8:
			c = 0x7f
		default:
			return nil
		}
		return meta(string(rune(c)))
	}
	if alt && altIsMeta && r >= 0x20 && r < 0x7f {
		if shift {
			r = unicode.ToUpper(r)
		}
		return []byte("\x1b" + string(r))
	}
	return nil
}

// mouseReport encodes a mouse event for a program that asked for them:
// button b (0 left, 1 middle, 2 right, 3 release in the old encoding,
// 64/65 the wheel, +32 for motion) at cell (x, y), in SGR form when sgr.
func mouseReport(b, x, y int, release, sgr bool, mods ui.KeyEvent) []byte {
	if mods.Mods&key.ModShift != 0 {
		b |= 4
	}
	if mods.Mods&key.ModAlt != 0 {
		b |= 8
	}
	if mods.Mods&key.ModCtrl != 0 {
		b |= 16
	}
	if sgr {
		end := byte('M')
		if release {
			end = 'm'
		}
		return fmt.Appendf(nil, "\x1b[<%d;%d;%d%c", b, x+1, y+1, end)
	}
	if release {
		b = 3 | b&^3
	}
	if x > 222 || y > 222 {
		return nil // past what the old encoding can say
	}
	return []byte{0x1b, '[', 'M', byte(32 + b), byte(33 + x), byte(33 + y)}
}
