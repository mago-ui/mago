//go:build wgpuembed

package main

import _ "embed"

// Built with -tags wgpuembed after gpu/fetch.sh linux/arm64.
//
//go:embed lib/linux_arm64/libwgpu_native.so
var embeddedLib []byte
