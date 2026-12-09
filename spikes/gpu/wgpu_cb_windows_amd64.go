package main

import "github.com/ebitengine/purego"

// On Windows x64 a struct larger than 8 bytes is passed by reference: the
// callback gets a pointer to the WGPUStringView. Windows callbacks
// (syscall.NewCallback) also need every argument to be uintptr-sized and one
// uintptr result.
var (
	adapterCB = purego.NewCallback(func(status, adapter uintptr, msg *stringView, _, _ uintptr) uintptr {
		onAdapter(uint32(status), adapter, msg.String())
		return 0
	})
	deviceCB = purego.NewCallback(func(status, device uintptr, msg *stringView, _, _ uintptr) uintptr {
		onDevice(uint32(status), device, msg.String())
		return 0
	})
)
