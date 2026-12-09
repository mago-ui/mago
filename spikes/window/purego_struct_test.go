//go:build (linux || darwin) && (amd64 || arm64)

package main

import (
	"testing"

	"github.com/ebitengine/purego"
)

type tRange struct{ Location, Length uint }
type tPoint struct{ X, Y float64 }
type tSize struct{ W, H float64 }
type tRect struct {
	Origin tPoint
	Size   tSize
}

// TestCallbackStructs checks the purego feature NSTextInputClient relies on:
// Go callbacks that take and return NSRange (16 bytes, in registers) and
// NSRect (32 bytes, via hidden pointer). The amd64 ABI is the same on Linux
// and macOS, so this runs here; arm64 macOS is covered by purego's own tests.
func TestCallbackStructs(t *testing.T) {
	cbRange := purego.NewCallback(func(r tRange, k uint) tRange { return tRange{r.Location + k, r.Length * 2} })
	var callRange func(tRange, uint) tRange
	purego.RegisterFunc(&callRange, cbRange)
	if got := callRange(tRange{10, 3}, 5); got != (tRange{15, 6}) {
		t.Fatalf("NSRange round trip: %+v", got)
	}

	cbRect := purego.NewCallback(func(self, cmd uintptr, r tRange, p uintptr) tRect {
		return tRect{tPoint{float64(r.Location), float64(self)}, tSize{float64(cmd), float64(p)}}
	})
	var callRect func(uintptr, uintptr, tRange, uintptr) tRect
	purego.RegisterFunc(&callRect, cbRect)
	want := tRect{tPoint{7, 1}, tSize{2, 9}}
	if got := callRect(1, 2, tRange{7, 0}, 9); got != want {
		t.Fatalf("NSRect return: %+v, want %+v", got, want)
	}

	cbPoint := purego.NewCallback(func(self, cmd uintptr, p tPoint) uint { return uint(p.X*10 + p.Y) })
	var callPoint func(uintptr, uintptr, tPoint) uint
	purego.RegisterFunc(&callPoint, cbPoint)
	if got := callPoint(0, 0, tPoint{4, 2}); got != 42 {
		t.Fatalf("NSPoint argument: %d", got)
	}
}
