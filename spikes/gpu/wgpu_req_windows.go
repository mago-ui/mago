package main

// On Windows (x64 and ARM64) a 40-byte struct argument is passed as a pointer
// to a caller-owned copy, so the C prototype's by-value WGPU*CallbackInfo is
// declared as a pointer here: no reliance on struct-by-value support.
var (
	wgpuInstanceRequestAdapter func(inst uintptr, opts *requestAdapterOptions, cb *callbackInfo) uint64
	wgpuAdapterRequestDevice   func(adapter uintptr, desc uintptr, cb *callbackInfo) uint64
)

func bindRequests(r func(fptr any, name string)) {
	r(&wgpuInstanceRequestAdapter, "wgpuInstanceRequestAdapter")
	r(&wgpuAdapterRequestDevice, "wgpuAdapterRequestDevice")
}

func requestAdapter(inst uintptr, opts *requestAdapterOptions, cb callbackInfo) {
	wgpuInstanceRequestAdapter(inst, opts, &cb)
}

func requestDevice(adapter uintptr, cb callbackInfo) { wgpuAdapterRequestDevice(adapter, 0, &cb) }
