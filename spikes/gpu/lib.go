package main

import (
	"fmt"
	"hash/crc32"
	"os"
	"path/filepath"
	"runtime"
	"unsafe"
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
// its CRC32 and size, then loaded from there. Otherwise it is looked up at
// -lib, next to the executable, then in gpu/lib/<goos>_<goarch>/.
func loadWGPU(path string) (lib uintptr, from string, err error) {
	switch {
	case len(embeddedLib) > 0:
		if path, err = extract(embeddedLib); err != nil {
			return 0, "", err
		}
	case path == "":
		path = filepath.Join("gpu", "lib", runtime.GOOS+"_"+runtime.GOARCH, libName())
		if exe, err := os.Executable(); err == nil {
			if p := filepath.Join(filepath.Dir(exe), libName()); fileExists(p) {
				path = p
			}
		}
	}
	abs, _ := filepath.Abs(path)
	lib, err = openLibrary(abs)
	return lib, abs, err
}

func fileExists(p string) bool { _, err := os.Stat(p); return err == nil }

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
	// Atomic, so concurrent first starts are safe. On Windows the target can
	// be locked by a running copy; then that copy's file is already complete.
	if err := os.Rename(tmp.Name(), path); err != nil {
		os.Remove(tmp.Name())
		if fileExists(path) {
			return path, nil
		}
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
