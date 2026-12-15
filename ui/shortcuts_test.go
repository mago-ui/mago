package ui

import (
	"testing"

	"github.com/mago-ui/mago/ui/key"
)

func TestShortcuts(t *testing.T) {
	runs := 0
	var text string
	h := newHarness(t, fn(func() Node {
		return Shortcuts{Keys: []Shortcut{{Rune: 'k', Key: key.K, Primary: true, Mods: key.ModShift, Do: func() { runs++ }}},
			Child: Column(Box{Width: 200, Child: TextInput{Value: &text}}, button("Кнопка", func() {}))}
	}), 300, 200)
	press := func(r rune, mods key.Modifiers) {
		h.key(key.K, r, mods)
	}
	press('k', key.ModCtrl|key.ModShift) // nothing focused: from the root
	if runs != 1 {
		t.Fatalf("no focus: %d runs", runs)
	}
	press('k', key.ModCtrl) // other modifiers
	press('k', 0)
	if runs != 1 {
		t.Errorf("wrong modifiers ran it: %d", runs)
	}
	// From a focused field: typing is the field's, the shortcut is not.
	in := h.find(func(n Node) bool { _, ok := n.(TextInput); return ok })[0]
	h.click(center(in))
	h.typeText("л")
	press('k', key.ModCtrl|key.ModShift)
	if runs != 2 || text != "л" {
		t.Errorf("from the field: %d runs, text %q", runs, text)
	}
	// On a Russian layout the key gives 'л': the physical K counts.
	h.key(key.K, 'л', key.ModCtrl|key.ModShift)
	if runs != 3 {
		t.Errorf("Russian layout: %d runs", runs)
	}
}
