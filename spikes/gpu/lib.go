//go:build linux

package main

import (
	"fmt"
	"hash/crc32"
	"os"
	"path/filepath"
	"runtime"
	"unsafe"

	"github.com/ebitengine/purego"
)

func libName() string {
	switch runtime.GOOS {
	case "darwin":
		return "libwgpu_native.dylib"
	case "windows":
		return "wgpu_native.dll"
	}
	return "libwgpu_native.so"
}

// loadWGPU opens wgpu-native. With the wgpuembed build tag the library is
// inside the binary and is written once to the user cache directory, keyed by
// its hash, then loaded from there. Otherwise it comes from -lib or gpu/lib.
func loadWGPU(path string) (lib uintptr, from string, err error) {
	if len(embeddedLib) > 0 {
		if path, err = extract(embeddedLib); err != nil {
			return 0, "", err
		}
	} else if path == "" {
		path = filepath.Join("gpu", "lib", libName())
	}
	abs, _ := filepath.Abs(path)
	lib, err = purego.Dlopen(abs, purego.RTLD_NOW|purego.RTLD_LOCAL)
	return lib, abs, err
}

func extract(data []byte) (string, error) {
	// The key only has to tell library versions apart: CRC32-C is hardware
	// accelerated (~1 ms for 9 MB) where SHA-256 cost ~50 ms on every start.
	sum := crc32.Checksum(data, crc32.MakeTable(crc32.Castagnoli))
	cache, err := os.UserCacheDir()
	if err != nil {
		return "", err
	}
	dir := filepath.Join(cache, "mago", fmt.Sprintf("wgpu-%08x-%d", sum, len(data)))
	path := filepath.Join(dir, libName())
	if st, err := os.Stat(path); err == nil && st.Size() == int64(len(data)) {
		return path, nil
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return "", err
	}
	tmp, err := os.CreateTemp(dir, "lib-*")
	if err != nil {
		return "", err
	}
	if _, err := tmp.Write(data); err != nil {
		tmp.Close()
		os.Remove(tmp.Name())
		return "", err
	}
	if err := tmp.Close(); err != nil {
		return "", err
	}
	if err := os.Rename(tmp.Name(), path); err != nil { // atomic: safe with concurrent starts
		return "", fmt.Errorf("install %s: %w", path, err)
	}
	return path, nil
}

func goString(p *byte) string {
	if p == nil {
		return ""
	}
	n := 0
	for *(*byte)(unsafe.Add(unsafe.Pointer(p), n)) != 0 {
		n++
	}
	return string(unsafe.Slice(p, n))
}
