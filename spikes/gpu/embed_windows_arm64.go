//go:build wgpuembed

package main

import _ "embed"

// Built with -tags wgpuembed after gpu/fetch.sh windows/arm64.
//
//go:embed lib/windows_arm64/wgpu_native.dll
var embeddedLib []byte
