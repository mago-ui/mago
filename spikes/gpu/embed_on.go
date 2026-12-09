//go:build wgpuembed && linux && amd64

package main

import _ "embed"

// Built with -tags wgpuembed after gpu/fetch.sh linux/amd64.
//
//go:embed lib/linux_amd64/libwgpu_native.so
var embeddedLib []byte
