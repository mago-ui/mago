//go:build !windows

package platform

import (
	"os"
	"strings"
)

// Locale returns the language of the user interface as a BCP 47 or POSIX
// tag ("ru_RU.UTF-8"), or "" if the system does not say. On Unix it is
// the first of LC_ALL, LC_MESSAGES and LANG that is set; LANGUAGE, a
// GNU priority list, comes first when the locale is not C.
func Locale() string {
	for _, v := range []string{"LC_ALL", "LC_MESSAGES", "LANG"} {
		if l := os.Getenv(v); l != "" {
			if l == "C" || l == "POSIX" || l == "C.UTF-8" {
				return ""
			}
			if p, _, _ := strings.Cut(os.Getenv("LANGUAGE"), ":"); p != "" {
				return p
			}
			return l
		}
	}
	return ""
}
