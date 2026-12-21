package m3

import (
	"strings"

	"github.com/mago-ui/mago/ui"
)

// word is a component's own label: the one the application gave, or the
// default in the language of the interface (ui.Locale), English unless
// it is Russian, as the labels of ui's standard commands.
func word(cx *ui.Ctx, own, en, ru string) string {
	switch {
	case own != "":
		return own
	case strings.HasPrefix(ui.LocaleOf(cx).Language, "ru"):
		return ru
	}
	return en
}
