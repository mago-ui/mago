package soft

import (
	"bytes"
	"image"
	"testing"

	"github.com/mago-ui/mago/internal/platform"
	"github.com/mago-ui/mago/internal/platform/headless"
	"github.com/mago-ui/mago/paint"
)

// animated draws the moving part of a frame: a FAB sliding down with its
// shadow and a ripple growing inside a button.
func animated(l *paint.List, f int) {
	fab := paint.RoundRect(paint.XYWH(280, 380+float32(f)*3, 56, 56), 16)
	elevation(l, fab, 3)
	l.FillRRect(fab, paint.Solid(m3PrimaryContainer))
	btn := paint.RoundRect(paint.XYWH(236, 460, 92, 32), 16)
	l.PushClipRRect(btn)
	var p paint.Path
	p.Circle(260, 476, 4+float32(f)*4)
	l.Fill(&p, paint.NonZero, paint.Solid(m3OnPrimary.WithAlpha(0.12)))
	l.Pop()
}

// TestSwapChain renders an animation into the headless driver's swap
// chain the way an app does: each frame redraws its own damage plus the
// regions stale in the acquired buffer. The screen must equal a full
// redraw with 1, 2 and 3 buffers.
func TestSwapChain(t *testing.T) {
	const w, h = 360, 640
	frame := func(f int) *paint.List {
		var l paint.List
		sceneM3(&l)
		animated(&l, f)
		return l.Finish()
	}
	bounds := func(f int) image.Rectangle {
		var l paint.List
		animated(&l, f)
		return l.Bounds()
	}
	for _, n := range []int{1, 2, 3} {
		d := headless.New(headless.Config{Buffers: n})
		pw, err := d.NewWindow(platform.Options{Size: image.Pt(w, h)})
		if err != nil {
			t.Fatal(err)
		}
		win := pw.(*headless.Window)
		var r Renderer
		for f := range 12 {
			b, err := win.Buffer()
			if err != nil {
				t.Fatal(err)
			}
			var damage []image.Rectangle
			if f > 0 {
				damage = []image.Rectangle{bounds(f - 1), bounds(f)}
			}
			l := frame(f)
			r.Render(Target{Pix: b.Pix, Stride: b.Stride, Width: b.Width, Height: b.Height}, l, append(damage, b.Stale...))
			if f == 0 {
				damage = nil
			}
			if err := win.Present(damage); err != nil {
				t.Fatal(err)
			}
			full := render(scene{"", w, h, nil}, l, 0)
			want := toRGBA(full)
			for i := 3; i < len(want.Pix); i += 4 {
				want.Pix[i] = 0xff // Screen ignores the X byte
			}
			if got := win.Screen(); !bytes.Equal(got.Pix, want.Pix) {
				t.Fatalf("%d buffers, frame %d: screen differs from a full redraw", n, f)
			}
		}
		d.Close()
	}
}
