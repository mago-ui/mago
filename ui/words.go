package ui

import (
	"slices"
	"strings"
)

// Translator gives the application's words for the labels Mago's
// components show on their own: the names of the standard commands
// ("Cut", "Select All"), the buttons of windows and dialogs ("Close").
// It gets the English label and returns the one to show; "" keeps
// Mago's own, which is English, or Russian in a Russian locale. Provide
// one above the window's content:
//
//	ui.Provide(ui.Translator(func(en string) string { return catalog[en] }), page)
//
// m3.Words lists every label it may be asked, so that a test of the
// application finds those it misses. A label the application gives a
// component itself (CloseLabel and the like) shows as given.
type Translator func(en string) string

// Word returns one of Mago's own labels in the language of the
// interface: what the Translator above cx gives for en, else ru in a
// Russian locale, else en.
func Word(cx *Ctx, en, ru string) string {
	if t, ok := Lookup[Translator](cx); ok && t != nil {
		if s := t(en); s != "" {
			return s
		}
	}
	if strings.HasPrefix(LocaleOf(cx).Language, "ru") {
		return ru
	}
	return en
}

// Words returns the English labels of ui's standard commands, sorted:
// what a Translator is asked for them.
func Words() []string {
	out := make([]string, 0, len(commandNames))
	for _, n := range commandNames {
		out = append(out, n[0])
	}
	slices.Sort(out)
	return slices.Compact(out)
}
