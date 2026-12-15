package ui

import "github.com/mago-ui/mago/ui/key"

// Shortcut is a key combination and what it does.
type Shortcut struct {
	// Rune is the character of the key in the current layout, and Key
	// the physical key used where no key gives Rune (KeyEvent.Is); with
	// Rune 0 only Key counts.
	Rune rune
	Key  key.Code
	// Primary adds the platform's shortcut modifier: Command on macOS,
	// Ctrl elsewhere. Mods are the other modifiers held.
	Primary bool
	Mods    key.Modifiers
	Do      func()
}

// Shortcuts runs Do of a shortcut whose keys are pressed while the focus
// is in Child. With nothing focused, a key goes to the Shortcuts along
// the chain of only children at the window's root (themes, providers,
// boxes) and to no other element, so a Shortcuts there works anywhere in
// the window: the place for application-wide shortcuts. Keys an element
// inside takes (typing into a field) do not reach it.
type Shortcuts struct {
	Keys  []Shortcut
	Child Node
}

// NewElement implements Node.
func (Shortcuts) NewElement() Element { return &shortcutsElem{} }

type shortcutsElem struct {
	passThrough
	keys []Shortcut
}

func (e *shortcutsElem) Update(cx *Ctx, n Node) {
	s := n.(Shortcuts)
	e.keys = s.Keys
	cx.SetChildren(s.Child)
}

func (e *shortcutsElem) Event(cx *Ctx, ev Event) bool {
	k, ok := ev.(KeyEvent)
	if !ok || !k.Pressed {
		return false
	}
	for _, s := range e.keys {
		mods := s.Mods
		if s.Primary {
			mods |= cx.Env().Behavior.Shortcut
		}
		hit := k.Key == s.Key
		if s.Rune != 0 {
			hit = k.Is(s.Rune, s.Key)
		}
		if hit && k.Has(mods) && s.Do != nil {
			s.Do()
			cx.Changed()
			return true
		}
	}
	return false
}
