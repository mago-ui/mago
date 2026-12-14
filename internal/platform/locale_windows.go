package platform

import "golang.org/x/sys/windows"

// Locale returns the language of the user interface as a BCP 47 tag
// ("ru-RU"), or "" if the system does not say.
func Locale() string {
	langs, err := windows.GetUserPreferredUILanguages(windows.MUI_LANGUAGE_NAME)
	if err != nil || len(langs) == 0 {
		return ""
	}
	return langs[0]
}
