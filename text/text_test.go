package text

import (
	"bytes"
	"flag"
	"image"
	"image/png"
	"os"
	"path/filepath"
	"sync"
	"testing"

	"github.com/mago-ui/mago/internal/gpu/soft"
	"github.com/mago-ui/mago/paint"
)

var update = flag.Bool("update", false, "rewrite snapshot PNGs in testdata")

var (
	fontsOnce sync.Once
	shared    *Fonts
)

// testFonts returns a collection of the Noto subsets in testdata/fonts,
// with no system fonts, so layouts are the same on every machine.
func testFonts(t testing.TB) *Fonts {
	fontsOnce.Do(func() {
		fs := NewFonts()
		files, err := filepath.Glob("testdata/fonts/*.[ot]tf")
		if err != nil || len(files) == 0 {
			t.Fatalf("no test fonts: %v", err)
		}
		for _, f := range files {
			data, err := os.ReadFile(f)
			if err != nil {
				t.Fatal(err)
			}
			if err := fs.Add(data); err != nil {
				t.Fatalf("%s: %v", f, err)
			}
		}
		fs.SetFallback("Noto Sans", "Noto Sans Arabic", "Noto Sans Hebrew", "Noto Sans Devanagari",
			"Noto Sans Thai", "Noto Sans CJK SC", "Noto Color Emoji")
		shared = fs
	})
	return shared
}

// draw renders layouts onto a white w×h image, each at its point, with
// the layout boxes outlined.
func draw(w, h int, items ...drawItem) *image.RGBA {
	var l paint.List
	l.FillRect(paint.XYWH(0, 0, float32(w), float32(h)), paint.Solid(paint.RGB(255, 255, 255)))
	for _, it := range items {
		bw, bh := it.l.Size()
		if it.l.params.Width > 0 {
			bw = it.l.params.Width
		}
		l.StrokeRRect(paint.RRect{Rect: paint.XYWH(it.at.X-0.5, it.at.Y-0.5, bw+1, bh+1)},
			paint.Stroke{Width: 1}, paint.Solid(paint.Hex(0xFFD8D8F0)))
		for _, r := range it.sel {
			l.FillRect(r.Offset(it.at.X, it.at.Y), paint.Solid(paint.Hex(0xFFB3D4FF)))
		}
		it.l.Draw(&l, it.at, paint.Solid(paint.Hex(0xFF1D1B20)))
		if it.caret >= 0 {
			x, t, b := it.l.Caret(it.caret)
			l.FillRect(paint.Rect{X0: it.at.X + x - 0.5, Y0: it.at.Y + t, X1: it.at.X + x + 0.5, Y1: it.at.Y + b},
				paint.Solid(paint.Hex(0xFFE53935)))
		}
	}
	return render(&l, w, h)
}

// render draws a list with the software renderer.
func render(l *paint.List, w, h int) *image.RGBA {
	tg := soft.NewTarget(w, h)
	var r soft.Renderer
	r.Render(tg, l, []image.Rectangle{image.Rect(0, 0, w, h)})
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	for i := 0; i < len(tg.Pix); i += 4 {
		img.Pix[i], img.Pix[i+1], img.Pix[i+2], img.Pix[i+3] = tg.Pix[i+2], tg.Pix[i+1], tg.Pix[i], tg.Pix[i+3]
	}
	return img
}

type drawItem struct {
	l     *Layout
	at    paint.Point
	sel   []paint.Rect
	caret int
}

func at(l *Layout, x, y float32) drawItem { return drawItem{l: l, at: paint.Pt(x, y), caret: -1} }

// snapshot compares img with testdata/name.png; -update rewrites it.
func snapshot(t *testing.T, name string, img *image.RGBA) {
	t.Helper()
	file := filepath.Join("testdata", name+".png")
	if *update {
		var buf bytes.Buffer
		if err := png.Encode(&buf, img); err != nil {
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
	if want.Bounds() != img.Bounds() {
		t.Fatalf("size %v, want %v", img.Bounds(), want.Bounds())
	}
	bad, worst := 0, 0
	for y := range img.Rect.Dy() {
		for x := range img.Rect.Dx() {
			r0, g0, b0, a0 := want.At(x, y).RGBA()
			p := img.Pix[y*img.Stride+x*4:]
			d := max(absInt(int(r0>>8)-int(p[0])), absInt(int(g0>>8)-int(p[1])), absInt(int(b0>>8)-int(p[2])), absInt(int(a0>>8)-int(p[3])))
			worst = max(worst, d)
			if d > 2 {
				bad++
			}
		}
	}
	if bad*1000 > img.Rect.Dx()*img.Rect.Dy() || worst > 32 {
		t.Errorf("%d pixels differ by more than 2, worst %d; run with -update after an intended change", bad, worst)
	}
}

func absInt(v int) int {
	if v < 0 {
		return -v
	}
	return v
}
