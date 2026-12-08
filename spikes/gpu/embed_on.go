//go:build linux && wgpuembed

package main

import _ "embed"

// Built with -tags wgpuembed after gpu/fetch.sh: the library ships inside the binary.
//
//go:embed lib/libwgpu_native.so
var embeddedLib []byte
