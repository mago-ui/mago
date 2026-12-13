// Package soft executes paint display lists on the CPU (ADR 0004).
//
// Pixels are premultiplied 0xAARRGGBB uint32: B, G, R, A bytes in memory on
// little-endian CPUs, the frame buffer format of every platform driver.
// The renderer draws straight into the driver's buffer, only inside the
// regions it is given, and splits large regions into horizontal bands drawn
// in parallel.
//
// A pixel's value depends only on the list and the target size, never on
// which regions or bands it was drawn in, so redrawing just the damaged
// regions gives exactly the frame a full redraw gives.
//
// Shapes become per-row coverage: rounded rectangles analytically (exact
// box coverage on straight edges, distance-based on corners), paths and
// strokes through a signed-area accumulation rasterizer, shadows through a
// closed-form Gaussian blur of a rounded rectangle. Coverage is multiplied
// by the clip mask and blends the brush source-over.
package soft

import (
	"image"
	"runtime"
	"sync"
	"unsafe"

	"github.com/mago-ui/mago/paint"
)

// Target is a frame buffer: 4-byte pixels B, G, R, A in memory,
// premultiplied. Stride is in bytes and must be a multiple of 4.
type Target struct {
	Pix           []byte
	Stride        int
	Width, Height int
}

// NewTarget allocates a w×h target.
func NewTarget(w, h int) Target {
	return Target{Pix: make([]byte, w*h*4), Stride: w * 4, Width: w, Height: h}
}

func (t Target) surface() *surface {
	if t.Width <= 0 || t.Height <= 0 || len(t.Pix) < 4 {
		return nil
	}
	if uintptr(unsafe.Pointer(&t.Pix[0]))%4 != 0 || t.Stride%4 != 0 {
		panic("soft: target pixels are not 4-byte aligned")
	}
	pix := unsafe.Slice((*uint32)(unsafe.Pointer(&t.Pix[0])), len(t.Pix)/4)
	return &surface{pix: pix, stride: t.Stride / 4, rect: image.Rect(0, 0, t.Width, t.Height)}
}

// Renderer draws display lists. The zero value is ready to use; a
// Renderer may be used from one goroutine at a time. It caches rasterized
// glyphs between frames, so keep one Renderer per window.
type Renderer struct {
	// Threads limits parallel bands; 0 means GOMAXPROCS.
	Threads int
	// Clear is the premultiplied color each region is cleared to before
	// drawing. The default is transparent black.
	Clear uint32

	workers sync.Pool
	glyphs  glyphCache
}

// minBand is the smallest band, in pixels, worth a goroutine.
const minBand = 32 * 1024

// Render clears the regions of t and draws l into them. Regions outside t
// are ignored; overlapping regions are drawn correctly but cost twice.
func (r *Renderer) Render(t Target, l *paint.List, regions []image.Rectangle) {
	s := t.surface()
	if s == nil {
		return
	}
	regions = Normalize(regions, s.rect)
	r.glyphs.prepare(l, regions)
	threads := r.Threads
	if threads <= 0 {
		threads = runtime.GOMAXPROCS(0)
	}
	var bands []image.Rectangle
	for _, g := range regions {
		n := min(threads, g.Dx()*g.Dy()/minBand, g.Dy())
		n = max(n, 1)
		for i := range n {
			bands = append(bands, image.Rect(g.Min.X, g.Min.Y+g.Dy()*i/n, g.Max.X, g.Min.Y+g.Dy()*(i+1)/n))
		}
	}
	if threads == 1 || len(bands) == 1 {
		w := r.worker()
		for _, b := range bands {
			w.render(s, l, b, r.Clear)
		}
		r.workers.Put(w)
		return
	}
	next := make(chan image.Rectangle, len(bands))
	for _, b := range bands {
		next <- b
	}
	close(next)
	var wg sync.WaitGroup
	for range min(threads, len(bands)) {
		wg.Go(func() {
			w := r.worker()
			for b := range next {
				w.render(s, l, b, r.Clear)
			}
			r.workers.Put(w)
		})
	}
	wg.Wait()
}

func (r *Renderer) worker() *worker {
	if w, ok := r.workers.Get().(*worker); ok {
		return w
	}
	return &worker{cache: &r.glyphs}
}

// Normalize clips regions to bounds, drops empty ones and merges regions
// that overlap or whose union wastes little area.
func Normalize(regions []image.Rectangle, bounds image.Rectangle) []image.Rectangle {
	out := make([]image.Rectangle, 0, len(regions))
	for _, g := range regions {
		if g = g.Intersect(bounds); !g.Empty() {
			out = append(out, g)
		}
	}
	area := func(g image.Rectangle) int { return g.Dx() * g.Dy() }
	for merged := true; merged; {
		merged = false
		for i := 0; i < len(out); i++ {
			for j := i + 1; j < len(out); j++ {
				u := out[i].Union(out[j])
				if out[i].Overlaps(out[j]) || area(u)*4 <= (area(out[i])+area(out[j]))*5 {
					out[i] = u
					out = append(out[:j], out[j+1:]...)
					merged = true
					j = i
				}
			}
		}
	}
	return out
}
