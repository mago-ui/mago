//go:build !windows

package main

// WGPU*CallbackInfo (40 bytes) is passed by value; purego lays it out per
// ABI (stack copy on SysV amd64, hidden reference on arm64).
var (
	wgpuInstanceRequestAdapter func(inst uintptr, opts *requestAdapterOptions, cb callbackInfo) uint64
	wgpuAdapterRequestDevice   func(adapter uintptr, desc uintptr, cb callbackInfo) uint64
)

func bindRequests(r func(fptr any, name string)) {
	r(&wgpuInstanceRequestAdapter, "wgpuInstanceRequestAdapter")
	r(&wgpuAdapterRequestDevice, "wgpuAdapterRequestDevice")
}

func requestAdapter(inst uintptr, opts *requestAdapterOptions, cb callbackInfo) {
	wgpuInstanceRequestAdapter(inst, opts, cb)
}

func requestDevice(adapter uintptr, cb callbackInfo) { wgpuAdapterRequestDevice(adapter, 0, cb) }
