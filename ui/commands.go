package ui

import (
	"strings"
	"unicode"

	"github.com/mago-ui/mago/ui/key"
)

// Command is a standard command of desktop applications. A Shortcut with
// a Command takes its keys from the platform's table: redo is
// Command+Shift+Z on macOS and Ctrl+Y on Windows, quit has no key on
// Windows, where the system closes windows with Alt+F4.
type Command uint8

// Standard commands.
const (
	CommandNone Command = iota
	CommandUndo
	CommandRedo
	CommandCut
	CommandCopy
	CommandPaste
	CommandSelectAll
	CommandFind
	CommandFindNext
	CommandNew
	CommandOpen
	CommandSave
	CommandSaveAs
	CommandPrint
	CommandClose // the document or tab
	CommandSettings
	CommandQuit
	CommandAbout // the application's About window; no keys
)

// combo is one key combination of the table. primary adds
// Behavior.Shortcut.
type combo struct {
	r       rune
	k       key.Code
	primary bool
	mods    key.Modifiers
}

func pc(r rune, k key.Code, mods key.Modifiers) combo {
	return combo{r: r, k: k, primary: true, mods: mods}
}

// CommandKeys returns the key combinations of a standard action on an
// operating system as Shortcuts without Do: the first is the one menus
// show, the others work too (Ctrl+Shift+Z redoes on Windows as well).
// It is empty for an action the platform has no keys for.
func CommandKeys(a Command, goos string) []Shortcut {
	cs := commandCombos(a, goos)
	out := make([]Shortcut, len(cs))
	for i, c := range cs {
		out[i] = Shortcut{Rune: c.r, Key: c.k, Primary: c.primary, Mods: c.mods}
	}
	return out
}

func commandCombos(a Command, goos string) []combo {
	mac, win := goos == "darwin", goos == "windows"
	switch a {
	case CommandUndo:
		return []combo{pc('z', key.Z, 0)}
	case CommandRedo:
		switch {
		case mac:
			return []combo{pc('z', key.Z, key.ModShift)}
		case win:
			return []combo{pc('y', key.Y, 0), pc('z', key.Z, key.ModShift)}
		}
		return []combo{pc('z', key.Z, key.ModShift), pc('y', key.Y, 0)}
	case CommandCut:
		if win {
			return []combo{pc('x', key.X, 0), {k: key.Delete, mods: key.ModShift}}
		}
		return []combo{pc('x', key.X, 0)}
	case CommandCopy:
		if win {
			return []combo{pc('c', key.C, 0), pc(0, key.Insert, 0)}
		}
		return []combo{pc('c', key.C, 0)}
	case CommandPaste:
		if win {
			return []combo{pc('v', key.V, 0), {k: key.Insert, mods: key.ModShift}}
		}
		return []combo{pc('v', key.V, 0)}
	case CommandSelectAll:
		return []combo{pc('a', key.A, 0)}
	case CommandFind:
		return []combo{pc('f', key.F, 0)}
	case CommandFindNext:
		if mac {
			return []combo{pc('g', key.G, 0)}
		}
		return []combo{{k: key.F3}, pc('g', key.G, 0)}
	case CommandNew:
		return []combo{pc('n', key.N, 0)}
	case CommandOpen:
		return []combo{pc('o', key.O, 0)}
	case CommandSave:
		return []combo{pc('s', key.S, 0)}
	case CommandSaveAs:
		return []combo{pc('s', key.S, key.ModShift)}
	case CommandPrint:
		return []combo{pc('p', key.P, 0)}
	case CommandClose:
		if win {
			return []combo{pc('w', key.W, 0), pc(0, key.F4, 0)}
		}
		return []combo{pc('w', key.W, 0)}
	case CommandSettings:
		return []combo{pc(',', key.Comma, 0)}
	case CommandQuit:
		if win {
			return nil
		}
		return []combo{pc('q', key.Q, 0)}
	}
	return nil
}

// combos returns what a Shortcut matches: its Command's keys, or its own.
func (s Shortcut) combos(goos string) []combo {
	if s.Command != CommandNone {
		return commandCombos(s.Command, goos)
	}
	if s.Rune == 0 && s.Key == key.None {
		return nil
	}
	return []combo{{r: s.Rune, k: s.Key, primary: s.Primary, mods: s.Mods}}
}

// Matches reports whether a key press is the shortcut on platform b.
func (s Shortcut) Matches(k KeyEvent, b Behavior) bool {
	if !k.Pressed {
		return false
	}
	for _, c := range s.combos(b.OS) {
		mods := c.mods
		if c.primary {
			mods |= b.Shortcut
		}
		hit := k.Key == c.k
		if c.r != 0 {
			hit = k.Is(c.r, c.k)
		}
		if hit && k.Has(mods) {
			return true
		}
	}
	return false
}

// Label writes the shortcut as the platform shows it in menus and
// tooltips: «⇧⌘Z» on macOS, «Ctrl+Shift+Z» elsewhere. It is "" for a
// shortcut without keys on the platform.
func (s Shortcut) Label(b Behavior) string {
	cs := s.combos(b.OS)
	if len(cs) == 0 {
		return ""
	}
	c := cs[0]
	mods := c.mods
	if c.primary {
		mods |= b.Shortcut
	}
	name := keyName(c, b.OS == "darwin")
	var sb strings.Builder
	if b.OS == "darwin" {
		// Apple's order: Control, Option, Shift, Command, no separators.
		for _, m := range []struct {
			m key.Modifiers
			s string
		}{{key.ModCtrl, "⌃"}, {key.ModAlt, "⌥"}, {key.ModShift, "⇧"}, {key.ModSuper, "⌘"}} {
			if mods&m.m != 0 {
				sb.WriteString(m.s)
			}
		}
		sb.WriteString(name)
		return sb.String()
	}
	super := "Super"
	if b.OS == "windows" {
		super = "Win"
	}
	for _, m := range []struct {
		m key.Modifiers
		s string
	}{{key.ModCtrl, "Ctrl"}, {key.ModSuper, super}, {key.ModAlt, "Alt"}, {key.ModShift, "Shift"}} {
		if mods&m.m != 0 {
			sb.WriteString(m.s)
			sb.WriteByte('+')
		}
	}
	sb.WriteString(name)
	return sb.String()
}

// ShortcutLabel is s.Label with the platform of the window cx is in.
func ShortcutLabel(cx *Ctx, s Shortcut) string { return s.Label(cx.Env().Behavior) }

// keyName is how a key is written in a shortcut label.
func keyName(c combo, mac bool) string {
	if c.r > ' ' && c.r < 0x7f {
		return string(unicode.ToUpper(c.r))
	}
	k := c.k
	switch {
	case k >= key.A && k <= key.Z:
		return string(rune('A' + k - key.A))
	case k >= key.Digit1 && k <= key.Digit9:
		return string(rune('1' + k - key.Digit1))
	case k == key.Digit0:
		return "0"
	}
	type names struct{ mac, other string }
	n, ok := map[key.Code]names{
		key.Enter: {"↩", "Enter"}, key.NumpadEnter: {"⌤", "Enter"},
		key.Escape: {"⎋", "Esc"}, key.Backspace: {"⌫", "Backspace"},
		key.Delete: {"⌦", "Del"}, key.Insert: {"Insert", "Ins"},
		key.Tab: {"⇥", "Tab"}, key.Space: {"Space", "Space"},
		key.Left: {"←", "Left"}, key.Right: {"→", "Right"},
		key.Up: {"↑", "Up"}, key.Down: {"↓", "Down"},
		key.Home: {"↖", "Home"}, key.End: {"↘", "End"},
		key.PageUp: {"⇞", "PgUp"}, key.PageDown: {"⇟", "PgDn"},
		key.Minus: {"-", "-"}, key.Equal: {"=", "="}, key.Comma: {",", ","},
		key.Period: {".", "."}, key.Slash: {"/", "/"}, key.Semicolon: {";", ";"},
		key.Quote: {"'", "'"}, key.Backquote: {"`", "`"},
		key.BracketLeft: {"[", "["}, key.BracketRight: {"]", "]"}, key.Backslash: {"\\", "\\"},
	}[k]
	if ok {
		if mac {
			return n.mac
		}
		return n.other
	}
	return strings.TrimPrefix(k.String(), "Key") // F1…F24 and the rest
}
