package raster

import (
	"fmt"
	"runtime"
	"slices"
	"testing"
)

func newScene(t testing.TB, w, h int, scale float64) (*Scene, *Canvas) {
	s, err := NewScene(w, h, scale)
	if err != nil {
		t.Fatal(err)
	}
	return s, NewCanvas(w, h)
}

// TestDamageMatchesFull checks dirty-rect rendering: after a full frame at
// t0, redrawing only the damage at t1 must give exactly the full frame at t1.
func TestDamageMatchesFull(t *testing.T) {
	s, inc := newScene(t, 1280, 800, 1)
	s.RenderFull(inc, 0.3, 1)
	for _, t1 := range []float64{0.35, 0.7, 1.1, 2.9} {
		s.RenderDamage(inc, t1)
		full := NewCanvas(s.W, s.H)
		s.RenderFull(full, t1, 1)
		if i := firstDiff(inc.Pix, full.Pix); i >= 0 {
			t.Fatalf("t=%v: pixel (%d,%d) differs: damage %08x, full %08x", t1, i%s.W, i/s.W, inc.Pix[i], full.Pix[i])
		}
	}
}

// TestParallelMatchesSerial checks that band rendering has no seams.
func TestParallelMatchesSerial(t *testing.T) {
	s, a := newScene(t, 1920, 1080, 1)
	s.RenderFull(a, 0.5, 1)
	b := NewCanvas(s.W, s.H)
	s.RenderFull(b, 0.5, 4)
	if i := firstDiff(a.Pix, b.Pix); i >= 0 {
		t.Fatalf("pixel (%d,%d) differs", i%s.W, i/s.W)
	}
}

func firstDiff(a, b []uint32) int {
	if slices.Equal(a, b) {
		return -1
	}
	for i := range a {
		if a[i] != b[i] {
			return i
		}
	}
	return -1
}

var sizes = []struct {
	name  string
	w, h  int
	scale float64
}{
	{"1080p", 1920, 1080, 1},
	{"1440p@1.5", 2560, 1440, 1.5},
	{"4K@2", 3840, 2160, 2},
}

// BenchmarkFull is a full redraw: first frame, resize, scroll of everything.
func BenchmarkFull(b *testing.B) {
	for _, sz := range sizes {
		for _, workers := range []int{1, runtime.GOMAXPROCS(0)} {
			b.Run(fmt.Sprintf("%s/workers=%d", sz.name, workers), func(b *testing.B) {
				s, c := newScene(b, sz.w, sz.h, sz.scale)
				s.RenderFull(c, 0, 1) // warm glyph cache
				t := 0.0
				for b.Loop() {
					t += 1.0 / 60
					s.RenderFull(c, t, workers)
				}
			})
		}
	}
}

// BenchmarkAnimation is a typical animation frame: only the FAB, the spinner
// and the progress bar change.
func BenchmarkAnimation(b *testing.B) {
	for _, sz := range sizes {
		b.Run(sz.name, func(b *testing.B) {
			s, c := newScene(b, sz.w, sz.h, sz.scale)
			s.RenderFull(c, 0, 1)
			px := 0
			for _, r := range s.Damage() {
				px += r.Dx() * r.Dy()
			}
			b.ReportMetric(100*float64(px)/float64(sz.w*sz.h), "%damaged")
			t := 0.0
			for b.Loop() {
				t += 1.0 / 60
				s.RenderDamage(c, t)
			}
		})
	}
}
