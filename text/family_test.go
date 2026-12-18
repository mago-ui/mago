package text

import "testing"

func TestFamilyFor(t *testing.T) {
	fs := testFonts(t)
	if f, ok := fs.FamilyFor('A'); !ok || f == "" {
		t.Errorf("A: %q %v", f, ok)
	}
	if _, ok := fs.FamilyFor('\U000F0000'); ok { // private use: no font has it
		t.Error("a private-use character is covered")
	}
}
