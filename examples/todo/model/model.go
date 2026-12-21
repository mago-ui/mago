// Package model is the data of the todo example and the rules for it,
// without any user interface.
package model

import (
	"strings"
	"unicode/utf8"
)

// Todo is one task.
type Todo struct {
	ID    int
	Title string
	Done  bool
}

// Filter selects which tasks are shown.
type Filter int

// Filters.
const (
	All Filter = iota
	Active
	Done
)

// Match reports whether t passes the filter.
func (f Filter) Match(t Todo) bool {
	switch f {
	case Active:
		return !t.Done
	case Done:
		return t.Done
	}
	return true
}

// Left counts unfinished tasks.
func Left(items []Todo) int {
	n := 0
	for _, t := range items {
		if !t.Done {
			n++
		}
	}
	return n
}

// AnyDone reports whether any task is finished.
func AnyDone(items []Todo) bool { return Left(items) < len(items) }

// Theme is the color scheme preference.
type Theme int

// Themes.
const (
	ThemeSystem Theme = iota
	ThemeLight
	ThemeDark
)

// Seed is the color the theme is made from.
type Seed int

// Seeds.
const (
	SeedSystem Seed = iota // the system accent color, purple without one
	SeedPurple
	SeedBlue
	SeedGreen
	SeedPink
)

// Settings is the user profile edited by the settings form.
type Settings struct {
	Name      string
	Email     string
	Theme     Theme
	Seed      Seed
	Notify    bool
	TextScale float64 // 1 is the system's size
}

// DefaultSettings are the saved settings at startup.
func DefaultSettings() Settings { return Settings{Name: "Gopher", TextScale: 1} }

// ValidateName returns an error message or "".
func ValidateName(s string) string {
	s = strings.TrimSpace(s)
	switch {
	case s == "":
		return "Enter a name"
	case utf8.RuneCountInString(s) > 40:
		return "At most 40 characters"
	}
	return ""
}

// ValidateEmail returns an error message or "".
func ValidateEmail(s string) string {
	at := strings.IndexByte(s, '@')
	if at < 1 || !strings.Contains(s[at+1:], ".") {
		return "An address such as name@example.com"
	}
	return ""
}

// Valid reports whether the settings can be saved.
func (s Settings) Valid() bool {
	return ValidateName(s.Name) == "" && (!s.Notify || ValidateEmail(s.Email) == "")
}

// Status is the line under the settings form.
func Status(dirty bool) string {
	if dirty {
		return "There are unsaved changes"
	}
	return "All changes are saved"
}
