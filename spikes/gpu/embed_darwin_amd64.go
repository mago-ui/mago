//go:build wgpuembed

package main

import _ "embed"

// Built with -tags wgpuembed after gpu/fetch.sh darwin/amd64.
//
//go:embed lib/darwin_amd64/libwgpu_native.dylib
var embeddedLib []byte
