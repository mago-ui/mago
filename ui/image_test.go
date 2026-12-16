package ui

import (
	"bytes"
	"image"
	"image/color"
	"image/png"
	"testing"

	"github.com/mago-ui/mago/internal/gpu/soft"
	"github.com/mago-ui/mago/paint"
	"github.com/mago-ui/mago/paint/svg"
)

func pngOf(t *testing.T, w, h int, c color.RGBA) []byte {
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	for i := 0; i < len(img.Pix); i += 4 {
		img.Pix[i], img.Pix[i+1], img.Pix[i+2], img.Pix[i+3] = c.R, c.G, c.B, c.A
	}
	var b bytes.Buffer
	if err := png.Encode(&b, img); err != nil {
		t.Fatal(err)
	}
	return b.Bytes()
}

func TestImage(t *testing.T) {
	red, err := paint.LoadImage(pngOf(t, 40, 20, color.RGBA{255, 0, 0, 255}))
	if err != nil {
		t.Fatal(err)
	}
	doc, err := svg.Parse([]byte(`<svg viewBox="10 10 20 20"><rect x="10" y="10" width="20" height="20" fill="currentColor"/></svg>`))
	if err != nil {
		t.Fatal(err)
	}
	h := newHarness(t, fn(func() Node {
		return Column(
			Image{Src: red, Label: "Экран web-01"},
			Image{Src: red, Width: 80},
			Image{Src: red, Width: 50, Height: 50, Fit: ImageCover, Radius: 10},
			Image{Vector: doc, Width: 30, Height: 30, Color: paint.Hex(0x0000ff)},
		)
	}), 200, 300)
	imgs := h.find(func(n Node) bool { _, ok := n.(Image); return ok })
	sizes := []Size{{40, 20}, {80, 40}, {50, 50}, {30, 30}}
	for i, c := range imgs {
		if c.Size() != sizes[i] {
			t.Errorf("image %d is %v, want %v", i, c.Size(), sizes[i])
		}
	}
	s := h.w.Semantics()
	if s.Find(RoleImage, "Экран web-01") == nil || len(s.Children) != 1 {
		t.Errorf("semantics:\n%s", s)
	}
	// Pixels: the covered image is cut to its rounded box; the vector
	// takes its color and its viewBox's offset is undone.
	l, _ := h.w.Frame(h.now + 16e6)
	tg := soft.NewTarget(200, 300)
	var r soft.Renderer
	r.Render(tg, l, []image.Rectangle{image.Rect(0, 0, 200, 300)})
	px := func(x, y int) [3]uint8 {
		i := (y*200 + x) * 4
		return [3]uint8{tg.Pix[i+2], tg.Pix[i+1], tg.Pix[i]}
	}
	cover := rect(imgs[2])
	if c := px(int(cover.X0)+25, int(cover.Y0)+25); c[0] < 250 || c[1] > 5 || c[2] > 5 { // filtering rounds
		t.Errorf("covered image middle %v", c)
	}
	if c := px(int(cover.X0)+1, int(cover.Y0)+1); c[0] > 250 && c[1] < 5 {
		t.Errorf("the rounded corner is not cut")
	}
	vec := rect(imgs[3])
	if c := px(int(vec.X0)+2, int(vec.Y0)+2); c != [3]uint8{0, 0, 255} {
		t.Errorf("vector top left %v, want its color filling from the corner", c)
	}
}
