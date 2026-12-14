// Package key names keyboard keys and modifiers for the ui package.
//
// A key is a physical key: its place on the keyboard, not what the layout
// prints on it. key.A is the key that types "a" on a US layout and "ф" on a
// Russian one. Shortcuts should match on the character the layout gives
// (ui.KeyEvent.Rune) and fall back to the physical key on non-Latin
// layouts; ui.KeyEvent.Is does both. Platform rules, such as Command
// instead of Ctrl on macOS, are in ui.Behavior.
package key

import "github.com/mago-ui/mago/internal/platform"

//go:generate go run gen.go

// Code is a physical key. Values are USB HID usage IDs.
type Code = platform.Key

// Modifiers is a set of modifier keys and locks.
type Modifiers = platform.Modifiers

// Modifiers.
const (
	ModShift    = platform.ModShift
	ModCtrl     = platform.ModCtrl
	ModAlt      = platform.ModAlt // Option on macOS
	ModSuper    = platform.ModSuper
	ModCapsLock = platform.ModCapsLock
	ModNumLock  = platform.ModNumLock
)
