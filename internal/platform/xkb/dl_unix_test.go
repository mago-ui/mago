//go:build !windows

package xkb

import "github.com/ebitengine/purego"

// dlopen and registerFunc load libxkbcommon for the comparison tests.
func dlopen(name string) (uintptr, error) { return purego.Dlopen(name, purego.RTLD_NOW) }

func registerFunc(fn any, h uintptr, name string) { purego.RegisterLibFunc(fn, h, name) }
