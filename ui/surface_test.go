package ui

import (
	"image"
	"image/color"
	"testing"

	"github.com/mago-ui/mago/ui/key"
)

func TestFramebuffer(t *testing.T) {
	f := NewFramebuffer(600, 300)
	src := image.NewRGBA(image.Rect(0, 0, 10, 10))
	for i := range src.Pix {
		src.Pix[i] = 0xFF // white
	}
	f.Update(250, 250, src) // across four tiles
	_, _, _, tiles := f.snapshot()
	if p := tiles[0].Pix[255*tiles[0].Width+255]; p != 0xFFFFFFFF {
		t.Errorf("tile 0 corner %08x", p)
	}
	if p := tiles[4].Pix[(259-256)*tiles[4].Width+259-256]; p != 0xFFFFFFFF {
		t.Errorf("tile 4 %08x", p)
	}
	if p := tiles[0].Pix[0]; p != 0xFF000000 {
		t.Errorf("untouched pixel %08x", p)
	}
	f.Fill(image.Rect(0, 0, 4, 4), color.RGBA{255, 0, 0, 255})
	f.CopyRect(image.Rect(0, 0, 4, 4), image.Pt(100, 100))
	f.mu.Lock()
	got := f.at(102, 102)
	f.mu.Unlock()
	if got != 0xFFFF0000 {
		t.Errorf("copied pixel %08x", got)
	}
}

func TestSurface(t *testing.T) {
	f := NewFramebuffer(800, 600)
	var ptr []SurfacePointer
	var keys []key.Code
	var typed string
	builds := 0
	h := newHarness(t, fn(func() Node {
		builds++
		return Column(Box{Width: 400, Height: 300, Child: Surface{Buffer: f, Label: "Удалённый экран",
			OnPointer: func(p SurfacePointer) { ptr = append(ptr, p) },
			OnKey: func(e KeyEvent) {
				if e.Pressed {
					keys = append(keys, e.Key)
				}
			},
			OnText: func(s string) { typed += s }}}, button("Другая", func() {}))
	}), 500, 400)
	runUpdates()
	h.frame()
	// A small update redraws only its tile, without a build.
	b0 := builds
	src := image.NewRGBA(image.Rect(0, 0, 4, 4))
	f.Update(10, 10, src)
	if !h.w.NeedsFrame() {
		t.Fatal("an update asks for no frame")
	}
	damage := h.frame()
	if builds != b0 {
		t.Errorf("an update built the window")
	}
	// The picture is scaled by 1/2: tile 0 is 128×128 logical pixels.
	for _, d := range damage {
		if d.Max.X > 130 || d.Max.Y > 130 {
			t.Errorf("damage %v beyond the changed tile", damage)
			break
		}
	}
	// Pointer positions are in framebuffer pixels; a click focuses.
	h.click(100, 50)
	if len(ptr) == 0 || ptr[len(ptr)-1].X != 200 || ptr[len(ptr)-1].Y != 100 {
		t.Errorf("pointer %+v", ptr)
	}
	h.key(key.Tab, 0, 0)
	h.key(key.Escape, 0, 0)
	h.typeText("ls")
	if len(keys) != 2 || keys[0] != key.Tab || typed != "ls" {
		t.Errorf("keys %v, text %q", keys, typed)
	}
	s := h.w.Semantics().Find(RoleImage, "Удалённый экран")
	if s == nil || !s.Focused {
		t.Errorf("semantics %v", s)
	}
}
