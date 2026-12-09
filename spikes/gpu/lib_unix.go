//go:build !windows

package main

import "github.com/ebitengine/purego"

func openLibrary(path string) (uintptr, error) {
	return purego.Dlopen(path, purego.RTLD_NOW|purego.RTLD_LOCAL)
}

func symbol(lib uintptr, name string) uintptr {
	p, _ := purego.Dlsym(lib, name)
	return p
}
