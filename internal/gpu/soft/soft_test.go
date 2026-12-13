package soft

import (
	"bytes"
	"flag"
	"fmt"
	"image"
	"image/png"
	"math"
	"math/rand/v2"
	"os"
	"path/filepath"
	"testing"

	"github.com/mago-ui/mago/paint"
)

var update = flag.Bool("update", false, "rewrite snapshot PNGs in testdata")

func record(s scene) *paint.List {
	var l paint.List
	s.draw(&l)
	return l.Finish()
}

func render(s scene, l *paint.List, threads int, regions ...image.Rectangle) Target {
	t := NewTarget(s.w, s.h)
	r := Renderer{Threads: threads}
	if len(regions) == 0 {
		regions = []image.Rectangle{image.Rect(0, 0, s.w, s.h)}
	}
	r.Render(t, l, regions)
	return t
}

// toRGBA converts a target to an image with premultiplied RGBA.
func toRGBA(t Target) *image.RGBA {
	img := image.NewRGBA(image.Rect(0, 0, t.Width, t.Height))
	for y := range t.Height {
		src := t.Pix[y*t.Stride:]
		dst := img.Pix[y*img.Stride:]
		for x := range t.Width {
			b, g, r, a := src[x*4], src[x*4+1], src[x*4+2], src[x*4+3]
			dst[x*4], dst[x*4+1], dst[x*4+2], dst[x*4+3] = r, g, b, a
		}
	}
	return img
}

// TestSnapshots compares every scene with its PNG in testdata. Small
// differences are allowed so that compilers fusing multiply-adds on other
// CPUs do not fail the test; run with -update to rewrite the files after
// an intended change, and look at them.
func TestSnapshots(t *testing.T) {
	for _, s := range scenes {
		t.Run(s.name, func(t *testing.T) {
			got := toRGBA(render(s, record(s), 0))
			file := filepath.Join("testdata", s.name+".png")
			if *update {
				var buf bytes.Buffer
				if err := png.Encode(&buf, got); err != nil {
					t.Fatal(err)
				}
				if err := os.WriteFile(file, buf.Bytes(), 0o644); err != nil {
					t.Fatal(err)
				}
				return
			}
			data, err := os.ReadFile(file)
			if err != nil {
				t.Fatalf("%v (run with -update to create it)", err)
			}
			want, err := png.Decode(bytes.NewReader(data))
			if err != nil {
				t.Fatal(err)
			}
			if bad, worst := diff(got, want); bad > len(got.Pix)/4/1000 || worst > 16 {
				out := filepath.Join(t.TempDir(), s.name+".png")
				var buf bytes.Buffer
				_ = png.Encode(&buf, got)
				_ = os.WriteFile(out, buf.Bytes(), 0o644)
				t.Errorf("%d pixels differ by more than 2, worst by %d; got %s", bad, worst, out)
			}
		})
	}
}

// diff counts pixels whose channels differ by more than 2 and returns the
// largest channel difference.
func diff(got *image.RGBA, want image.Image) (bad, worst int) {
	b := got.Rect
	if want.Bounds() != b {
		return b.Dx() * b.Dy(), 255
	}
	for y := b.Min.Y; y < b.Max.Y; y++ {
		for x := b.Min.X; x < b.Max.X; x++ {
			r1, g1, b1, a1 := got.At(x, y).RGBA()
			r2, g2, b2, a2 := want.At(x, y).RGBA()
			d := 0
			for _, p := range [4][2]uint32{{r1, r2}, {g1, g2}, {b1, b2}, {a1, a2}} {
				d = max(d, absInt(int(p[0]>>8)-int(p[1]>>8)))
			}
			if d > 2 {
				bad++
			}
			worst = max(worst, d)
		}
	}
	return bad, worst
}

func absInt(v int) int {
	if v < 0 {
		return -v
	}
	return v
}

// TestDamageMatchesFull redraws random regions over a stale frame and
// checks the result is exactly the full frame (ADR 0004): pixels must not
// depend on the regions or bands they were drawn in.
func TestDamageMatchesFull(t *testing.T) {
	rng := rand.New(rand.NewPCG(1, 2))
	for _, s := range scenes {
		l := record(s)
		full := render(s, l, 1)
		for i := range 20 {
			t2 := NewTarget(s.w, s.h)
			for j := range t2.Pix {
				t2.Pix[j] = 0x5A // garbage from an older frame
			}
			var regions []image.Rectangle
			for range 1 + rng.IntN(4) {
				x, y := rng.IntN(s.w), rng.IntN(s.h)
				regions = append(regions, image.Rect(x, y, x+1+rng.IntN(s.w/2), y+1+rng.IntN(s.h/2)))
			}
			r := Renderer{Threads: 1 + i%4}
			// Draw the regions, then the rest of the frame, as separate
			// calls: every pixel is drawn once in some region.
			r.Render(t2, l, regions)
			rest := Normalize(regions, image.Rect(0, 0, s.w, s.h))
			for _, g := range complement(image.Rect(0, 0, s.w, s.h), rest) {
				r.Render(t2, l, []image.Rectangle{g})
			}
			if !bytes.Equal(t2.Pix, full.Pix) {
				x, y := firstDiff(full, t2)
				t.Fatalf("%s: regions %v: pixel (%d, %d) differs from a full redraw", s.name, regions, x, y)
			}
		}
	}
}

// complement returns rectangles covering b minus the given disjoint
// rectangles, row band by row band.
func complement(b image.Rectangle, rs []image.Rectangle) []image.Rectangle {
	var out []image.Rectangle
	for y := b.Min.Y; y < b.Max.Y; y++ {
		x := b.Min.X
		for x < b.Max.X {
			inside := false
			for _, r := range rs {
				if image.Pt(x, y).In(r) {
					x, inside = r.Max.X, true
					break
				}
			}
			if inside {
				continue
			}
			x0 := x
			for x < b.Max.X {
				hit := false
				for _, r := range rs {
					if image.Pt(x, y).In(r) {
						hit = true
					}
				}
				if hit {
					break
				}
				x++
			}
			out = append(out, image.Rect(x0, y, x, y+1))
		}
	}
	return out
}

func firstDiff(a, b Target) (x, y int) {
	for i := range a.Pix {
		if a.Pix[i] != b.Pix[i] {
			return (i % a.Stride) / 4, i / a.Stride
		}
	}
	return -1, -1
}

func TestThreadsMatch(t *testing.T) {
	s := scene{"big", 1200, 900, func(l *paint.List) {
		l.PushTransform(paint.Scale(3, 3))
		sceneM3(l)
		l.Pop()
	}}
	l := record(s)
	one := render(s, l, 1)
	for _, n := range []int{2, 3, 8} {
		if got := render(s, l, n); !bytes.Equal(got.Pix, one.Pix) {
			x, y := firstDiff(one, got)
			t.Errorf("threads=%d: pixel (%d, %d) differs from one thread", n, x, y)
		}
	}
}

// coverage renders an opaque white shape on transparent black and returns
// the total coverage in pixels.
func coverage(w, h int, draw func(l *paint.List)) float64 {
	var l paint.List
	draw(&l)
	t := NewTarget(w, h)
	var r Renderer
	r.Render(t, &l, []image.Rectangle{image.Rect(0, 0, w, h)})
	sum := 0
	for i := 3; i < len(t.Pix); i += 4 {
		sum += int(t.Pix[i])
	}
	return float64(sum) / 255
}

func TestCoverageArea(t *testing.T) {
	white := paint.Solid(paint.Hex(0xFFFFFF))
	cases := []struct {
		name string
		want float64
		tol  float64
		draw func(l *paint.List)
	}{
		{"rect", 30.5 * 20.25, 0.5, func(l *paint.List) { l.FillRect(paint.XYWH(10.25, 5.5, 30.5, 20.25), white) }},
		{"rrect", 60*40 - (4-math.Pi)*10*10, 2, func(l *paint.List) {
			l.FillRRect(paint.RoundRect(paint.XYWH(5.3, 5.7, 60, 40), 10), white)
		}},
		{"circle", math.Pi * 25 * 25, 3, func(l *paint.List) {
			var p paint.Path
			p.Circle(32.3, 32.6, 25)
			l.Fill(&p, paint.NonZero, white)
		}},
		{"stroke", 2 * math.Pi * 20 * 3, 3, func(l *paint.List) {
			var p paint.Path
			p.Circle(32, 32, 20)
			l.Stroke(&p, paint.Stroke{Width: 3}, white)
		}},
		{"rotated rect", 30 * 20, 1, func(l *paint.List) {
			l.PushTransform(paint.Translate(32, 32).Mul(paint.Rotate(0.7)))
			l.FillRect(paint.XYWH(-15, -10, 30, 20), white)
			l.Pop()
		}},
		{"evenodd ring", math.Pi * (25*25 - 15*15), 3, func(l *paint.List) {
			var p paint.Path
			p.Circle(32, 32, 25).Circle(32, 32, 15)
			l.Fill(&p, paint.EvenOdd, white)
		}},
	}
	for _, c := range cases {
		got := coverage(72, 72, c.draw)
		// Curves are flattened into inscribed polygons with 0.1 px
		// tolerance, which loses up to ~0.07 px along the outline.
		if math.Abs(got-c.want) > c.tol+c.want*0.005 {
			t.Errorf("%s: coverage %.2f, want %.2f±%.1f", c.name, got, c.want, c.tol)
		}
	}
}

// TestShadowProfile checks that a wide shadow edge follows the Gaussian
// integral of a Gaussian with sigma = blur/2 across the edge.
func TestShadowProfile(t *testing.T) {
	var l paint.List
	l.Shadow(paint.RoundRect(paint.XYWH(40, 40, 200, 200), 0), 20, paint.Hex(0xFFFFFF))
	tg := NewTarget(280, 280)
	var r Renderer
	r.Render(tg, &l, []image.Rectangle{image.Rect(0, 0, 280, 280)})
	at := func(x int) float64 { return float64(tg.Pix[140*tg.Stride+x*4+3]) / 255 }
	sigma := 10.0
	for _, d := range []float64{-20, -10, 0, 10, 20} {
		x := 240 + int(d) // pixel center 240.5+d against the edge at 240
		want := 0.5 * math.Erfc((float64(x)+0.5-240)/(sigma*math.Sqrt2))
		if got := at(x); math.Abs(got-want) > 0.02 {
			t.Errorf("offset %v: %.3f, want %.3f", d, got, want)
		}
	}
	if v := at(140); v < 0.99 {
		t.Errorf("center %.3f, want 1", v)
	}
}

func TestEmptyAndDegenerate(t *testing.T) {
	var l paint.List
	l.FillRect(paint.XYWH(10, 10, 0, 10), paint.Solid(paint.Hex(0xFF0000)))
	l.FillRect(paint.XYWH(float32(math.NaN()), 0, 10, 10), paint.Solid(paint.Hex(0xFF0000)))
	l.PushTransform(paint.Scale(0, 0))
	l.FillRect(paint.XYWH(0, 0, 10, 10), paint.Linear(paint.Pt(0, 0), paint.Pt(1, 0), paint.Pad, paint.Stop{Color: paint.Hex(0xFF0000)}))
	l.Pop()
	l.PushLayer(0.5) // never popped
	l.FillRect(paint.XYWH(-5, -5, 1e9, 1e9), paint.Solid(paint.Hex(0x00FF00)))
	tg := NewTarget(20, 20)
	var r Renderer
	r.Render(tg, &l, []image.Rectangle{image.Rect(-10, -10, 100, 100)})
	if g := tg.Pix[10*tg.Stride+10*4+1]; g < 127 || g > 128 {
		t.Errorf("green %d, want 128", g)
	}
	r.Render(Target{}, &l, nil)
}

func BenchmarkM3(b *testing.B) {
	for _, c := range []struct {
		w, h  int
		scale float32
	}{{1920, 1080, 3}, {360, 640, 1}} {
		s := scene{"", c.w, c.h, func(l *paint.List) {
			l.PushTransform(paint.Scale(c.scale, c.scale))
			sceneM3(l)
			l.Pop()
		}}
		var l paint.List
		for _, threads := range []int{1, 0} {
			b.Run(fmt.Sprintf("%dx%d/threads=%d", c.w, c.h, threads), func(b *testing.B) {
				t := NewTarget(c.w, c.h)
				r := Renderer{Threads: threads}
				full := []image.Rectangle{image.Rect(0, 0, c.w, c.h)}
				for b.Loop() {
					l.Reset()
					s.draw(&l)
					r.Render(t, &l, full)
				}
			})
		}
	}
}

func BenchmarkRecord(b *testing.B) {
	var l paint.List
	for b.Loop() {
		l.Reset()
		sceneM3(&l)
	}
}

// BenchmarkDamage redraws only a pressed button and the FAB of the M3
// screen at 3x, the usual frame of an animation.
func BenchmarkDamage(b *testing.B) {
	const w, h = 1080, 1920
	var l paint.List
	t := NewTarget(w, h)
	var r Renderer
	damage := []image.Rectangle{image.Rect(3*236, 3*460, 3*330, 3*494), image.Rect(3*270, 3*474, 3*352, 3*566)}
	for b.Loop() {
		l.Reset()
		l.PushTransform(paint.Scale(3, 3))
		sceneM3(&l)
		l.Pop()
		r.Render(t, &l, damage)
	}
}
