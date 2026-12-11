package xkb

import "errors"

// There is no libxkbcommon on Windows: the comparison tests skip.
func dlopen(string) (uintptr, error) { return 0, errors.New("no libxkbcommon on Windows") }

func registerFunc(any, uintptr, string) {}
