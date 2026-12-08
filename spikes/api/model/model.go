// Package model holds the domain logic of the spike 1.6 demo app. It is shared
// by all variants, so the comparison covers only UI and state code.
package model

import (
	"strings"
	"unicode/utf8"
)

// Tab is a top-level screen.
type Tab int

const (
	TabTodo Tab = iota
	TabSettings
)

// Todo is one task.
type Todo struct {
	ID    int
	Title string
	Done  bool
}

// Filter selects which tasks are shown.
type Filter int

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

// Visible returns the tasks that pass the filter.
func Visible(items []Todo, f Filter) []Todo {
	var out []Todo
	for _, t := range items {
		if f.Match(t) {
			out = append(out, t)
		}
	}
	return out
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

const (
	ThemeSystem Theme = iota
	ThemeLight
	ThemeDark
)

// Settings is the user profile edited by the settings form.
type Settings struct {
	Name     string
	Email    string
	Theme    Theme
	Notify   bool
	FontSize float64
}

// DefaultSettings are the saved settings at startup.
func DefaultSettings() Settings { return Settings{Name: "Гофер", FontSize: 14} }

// ValidateName returns an error message or "".
func ValidateName(s string) string {
	s = strings.TrimSpace(s)
	switch {
	case s == "":
		return "Введите имя"
	case utf8.RuneCountInString(s) > 40:
		return "Не длиннее 40 символов"
	}
	return ""
}

// ValidateEmail returns an error message or "".
func ValidateEmail(s string) string {
	at := strings.IndexByte(s, '@')
	if at < 1 || !strings.Contains(s[at+1:], ".") {
		return "Нужен адрес вида name@example.com"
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
		return "Есть несохранённые изменения"
	}
	return "Все изменения сохранены"
}
