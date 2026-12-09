package main

import "golang.org/x/sys/windows"

func openLibrary(path string) (uintptr, error) {
	// LOAD_WITH_ALTERED_SEARCH_PATH: the DLL's own dependencies are searched
	// next to it first.
	h, err := windows.LoadLibraryEx(path, 0, windows.LOAD_WITH_ALTERED_SEARCH_PATH)
	return uintptr(h), err
}

func symbol(lib uintptr, name string) uintptr {
	p, _ := windows.GetProcAddress(windows.Handle(lib), name)
	return p
}
