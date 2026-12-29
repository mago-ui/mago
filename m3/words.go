package m3

import (
	"slices"

	"github.com/mago-ui/mago/ui"
)

// word is a component's own label: the one the application gave, or
// the default in the language of the interface, as ui.Word gives it.
// Each en is in labels.
func word(cx *ui.Ctx, own, en, ru string) string {
	if own != "" {
		return own
	}
	return ui.Word(cx, en, ru)
}

// labels are the English labels m3's components show on their own.
var labels = []string{
	"All tabs", "Back", "Cancel", "Choose", "Clear", "Close", "Close tab", "Delete", "Done",
	"Find a setting", "Hide password", "Maximize", "Menu", "Minimize",
	"Nothing found", "Restore", "Show password",
}

// Words returns every label a ui.Translator may be asked for by m3's
// components and ui's standard commands, sorted: a test of the
// application checks that it translates them all.
func Words() []string {
	out := append(ui.Words(), labels...)
	slices.Sort(out)
	return slices.Compact(out)
}
