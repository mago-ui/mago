package ui

import (
	"image"
	"math/rand/v2"
	"testing"
	"time"

	"github.com/mago-ui/mago/internal/gpu/soft"
)

// pixels reads the whole framebuffer.
func (f *Framebuffer) pixels() []uint32 {
	f.mu.Lock()
	defer f.mu.Unlock()
	out := make([]uint32, f.w*f.h)
	for y := range f.h {
		for x := range f.w {
			out[y*f.w+x] = f.at(x, y)
		}
	}
	return out
}

func noise(n int, seed uint64) []byte {
	r := rand.New(rand.NewPCG(seed, 1))
	b := make([]byte, n)
	for i := range b {
		b[i] = byte(r.Uint32())
	}
	return b
}

func TestUpdateBGRA(t *testing.T) {
	f := NewFramebuffer(600, 300)
	r := image.Rect(250, 240, 270, 262) // across four tiles
	stride := 20*4 + 12
	pix := noise(stride*r.Dy(), 1)
	f.UpdateBGRA(r, pix, stride)
	got := f.pixels()
	for y := range 300 {
		for x := range 600 {
			want := uint32(0xFF000000)
			if (image.Point{x, y}).In(r) {
				q := pix[(y-r.Min.Y)*stride+(x-r.Min.X)*4:]
				want = 0xFF000000 | uint32(q[2])<<16 | uint32(q[1])<<8 | uint32(q[0])
			}
			if got[y*600+x] != want {
				t.Fatalf("(%d, %d) = %08x, want %08x", x, y, got[y*600+x], want)
			}
		}
	}
	// Clipped at the edges; too little data is ignored.
	f.UpdateBGRA(image.Rect(590, 290, 610, 310), noise(80*20, 2), 80)
	f.UpdateBGRA(image.Rect(0, 0, 10, 10), make([]byte, 10), 40)
	if p := f.pixels()[0]; p != 0xFF000000 {
		t.Errorf("short data wrote %08x", p)
	}
	// With alpha: premultiplied.
	f.UpdateBGRAAlpha(image.Rect(0, 0, 1, 1), []byte{200, 100, 50, 128}, 4)
	if p, want := f.pixels()[0], premul(50, 100, 200, 128); p != want {
		t.Errorf("alpha pixel %08x, want %08x", p, want)
	}
	// An unaligned row still converts.
	buf := append([]byte{0}, 1, 2, 3, 4)
	f.UpdateBGRA(image.Rect(5, 5, 6, 6), buf[1:], 4)
	if p := f.pixels()[5*600+5]; p != 0xFF030201 {
		t.Errorf("unaligned pixel %08x", p)
	}
}

// TestCopyRectOverlap moves rectangles over themselves in every
// direction and compares with a copy made pixel by pixel.
func TestCopyRectOverlap(t *testing.T) {
	for _, d := range []image.Point{{7, 0}, {-7, 0}, {0, 300}, {0, -300}, {260, 257}, {-3, -260}} {
		f := NewFramebuffer(700, 700)
		f.UpdateBGRA(image.Rect(0, 0, 700, 700), noise(700*700*4, 3), 700*4)
		before := f.pixels()
		src := image.Rect(100, 310, 500, 650)
		f.CopyRect(src, src.Min.Add(d))
		want := append([]uint32(nil), before...)
		for y := src.Min.Y; y < src.Max.Y; y++ {
			for x := src.Min.X; x < src.Max.X; x++ {
				tx, ty := x+d.X, y+d.Y
				if tx >= 0 && ty >= 0 && tx < 700 && ty < 700 {
					want[ty*700+tx] = before[y*700+x]
				}
			}
		}
		got := f.pixels()
		for i := range got {
			if got[i] != want[i] {
				t.Fatalf("move by %v: (%d, %d) = %08x, want %08x", d, i%700, i/700, got[i], want[i])
			}
		}
	}
}

// TestFramebufferCopiesOnce: updates between frames change a tile in
// place; only the first after the tile was drawn copies it, and the
// tile drawn stays as it was.
func TestFramebufferCopiesOnce(t *testing.T) {
	f := NewFramebuffer(256, 256)
	shown := f.tile(0)
	first := shown.Pix[0]
	px := []byte{1, 2, 3, 0}
	f.UpdateBGRA(image.Rect(0, 0, 1, 1), px, 4)
	copied := f.tiles[0]
	if copied == shown || shown.Pix[0] != first {
		t.Fatal("a tile drawn changed in place")
	}
	for i := range 500 {
		f.UpdateBGRA(image.Rect(i%256, i/256, i%256+1, i/256+1), px, 4)
	}
	if f.tiles[0] != copied {
		t.Error("updates before the next frame copied the tile again")
	}
	if f.tile(0) != copied {
		t.Error("the frame does not get the tile changed")
	}
	f.Fill(image.Rect(0, 0, 2, 2), image.Black)
	if f.tiles[0] == copied {
		t.Error("the tile drawn was changed in place")
	}
}

func benchBGRA(b *testing.B, w, h int) {
	f := NewFramebuffer(w, h)
	pix := noise(w*h*4, 4)
	b.SetBytes(int64(len(pix)))
	for b.Loop() {
		f.snapshot() // as a frame draws them
		f.UpdateBGRA(image.Rect(0, 0, w, h), pix, w*4)
	}
}

func BenchmarkUpdateBGRA1080p(b *testing.B) { benchBGRA(b, 1920, 1080) }
func BenchmarkUpdateBGRA4K(b *testing.B)    { benchBGRA(b, 3840, 2160) }

// BenchmarkUpdateSmall: a frame of 500 rectangles of 64×64, as a remote
// desktop sends them.
func BenchmarkUpdateSmall(b *testing.B) {
	f := NewFramebuffer(1920, 1080)
	pix := noise(64*64*4, 5)
	r := rand.New(rand.NewPCG(6, 1))
	at := make([]image.Point, 500)
	for i := range at {
		at[i] = image.Pt(r.IntN(1920-64), r.IntN(1080-64))
	}
	for b.Loop() {
		f.snapshot()
		for _, p := range at {
			f.UpdateBGRA(image.Rectangle{p, p.Add(image.Pt(64, 64))}, pix, 64*4)
		}
	}
}

// BenchmarkScroll moves a 1080p screen up by 40 rows and draws the rows
// that come in.
func BenchmarkScroll(b *testing.B) {
	f := NewFramebuffer(1920, 1080)
	pix := noise(1920*40*4, 7)
	for b.Loop() {
		f.snapshot()
		f.CopyRect(image.Rect(0, 40, 1920, 1080), image.Pt(0, 0))
		f.UpdateBGRA(image.Rect(0, 1040, 1920, 1080), pix, 1920*4)
	}
}

// benchSurface updates the whole framebuffer, when update is set, and
// draws a frame of a Surface showing it with the software renderer.
func benchSurface(b *testing.B, w, h int, fit Fit, winW, winH float32, update bool) {
	f := NewFramebuffer(w, h)
	pix := noise(w*h*4, 8)
	hs := newHarness(b, fn(func() Node { return Surface{Buffer: f, Fit: fit} }), winW, winH)
	tg := soft.NewTarget(int(winW), int(winH))
	var r soft.Renderer
	full := []image.Rectangle{image.Rect(0, 0, int(winW), int(winH))}
	for b.Loop() {
		if update {
			f.UpdateBGRA(image.Rect(0, 0, w, h), pix, w*4)
		}
		hs.now += 16 * time.Millisecond
		l, _ := hs.w.Frame(hs.now)
		r.Render(tg, l, full)
	}
}

func BenchmarkSurface1080p(b *testing.B) { benchSurface(b, 1920, 1080, FitActual, 1920, 1080, true) }
func BenchmarkSurface1080pScaled(b *testing.B) {
	benchSurface(b, 1920, 1080, FitContain, 1600, 900, true)
}
func BenchmarkSurfacePaint1080p(b *testing.B) {
	benchSurface(b, 1920, 1080, FitActual, 1920, 1080, false)
}
func BenchmarkSurfacePaint1080pScaled(b *testing.B) {
	benchSurface(b, 1920, 1080, FitContain, 1600, 900, false)
}
