//go:build wgpuembed

package main

import _ "embed"

// Built with -tags wgpuembed after gpu/fetch.sh darwin/arm64.
//
//go:embed lib/darwin_arm64/libwgpu_native.dylib
var embeddedLib []byte
