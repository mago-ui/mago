//go:build !(windows && amd64)

package main

import "github.com/ebitengine/purego"

// WGPUStringView (16 bytes) arrives by value. On SysV amd64 (Linux, macOS)
// and AAPCS64 (all arm64, Windows included) a 16-byte struct of two integers
// travels in two registers, exactly like two uintptr arguments.
var (
	adapterCB = purego.NewCallback(func(status uint32, adapter uintptr, msg *byte, msgLen, _, _ uintptr) uintptr {
		onAdapter(status, adapter, stringView{msg, msgLen}.String())
		return 0
	})
	deviceCB = purego.NewCallback(func(status uint32, device uintptr, msg *byte, msgLen, _, _ uintptr) uintptr {
		onDevice(status, device, stringView{msg, msgLen}.String())
		return 0
	})
)
