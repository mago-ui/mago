//go:build linux

package main

import (
	"testing"

	"github.com/ebitengine/purego"
)

// BenchmarkPuregoCall measures the fixed cost of one C call through purego
// (labs from libc does almost nothing), to tell it apart from wgpu's own work.
func BenchmarkPuregoCall(b *testing.B) {
	libc, err := purego.Dlopen("libc.so.6", purego.RTLD_NOW)
	if err != nil {
		b.Skip(err)
	}
	var labs func(int64) int64
	purego.RegisterLibFunc(&labs, libc, "labs")
	b.Run("RegisterLibFunc", func(b *testing.B) {
		for i := 0; b.Loop(); i++ {
			labs(int64(-i))
		}
	})
	fn, _ := purego.Dlsym(libc, "labs")
	b.Run("SyscallN", func(b *testing.B) {
		for i := 0; b.Loop(); i++ {
			purego.SyscallN(fn, uintptr(i))
		}
	})
}
