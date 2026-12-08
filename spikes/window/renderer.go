package main

import (
	"image"
	"runtime"
	"slices"
	"time"

	"github.com/mago-ui/mago/spikes/raster"
)

// renderer draws frames in BGRX byte order (XRGB8888 little-endian), which
// Wayland shm and X11 ZPixmap take as is.
type renderer interface {
	// Render draws the frame for t straight into dst, a w×h buffer with the
	// given stride in bytes. stale lists regions of dst left over from older
	// frames (dst is one of several swap buffers); the renderer must bring
	// them up to date too. It returns the regions that changed since the
	// previous frame (the whole frame after a resize or Invalidate).
	Render(dst []byte, stride, w, h int, scale float64, t time.Duration, stale []image.Rectangle) []image.Rectangle
	// Invalidate forces the next frame to be redrawn in full.
	Invalidate()
}

// extraScenes are platform-specific scenes registered by init functions.
var extraScenes = map[string]func(options) (renderer, error){}

// cleanups run before the process exits.
var cleanups []func()

func newRenderer(o options) (renderer, error) {
	if mk := extraScenes[o.scene]; mk != nil {
		r, err := mk(o)
		if c, ok := r.(interface{ Close() }); ok && err == nil {
			cleanups = append(cleanups, c.Close)
		}
		return r, err
	}
	if o.scene == "m3" {
		return &rasterRenderer{fullEveryFrame: o.full, workers: runtime.GOMAXPROCS(0)}, nil
	}
	return &gridRenderer{}, nil
}

// gridRenderer is spike 1.1's test pattern: full redraw every frame.
type gridRenderer struct{ img *image.RGBA }

func (g *gridRenderer) Invalidate() {}

func (g *gridRenderer) Render(dst []byte, stride, w, h int, scale float64, t time.Duration, _ []image.Rectangle) []image.Rectangle {
	if g.img == nil || g.img.Rect.Dx() != w || g.img.Rect.Dy() != h {
		g.img = image.NewRGBA(image.Rect(0, 0, w, h))
	}
	paint(g.img, scale, t)
	for y := range h {
		src, row := g.img.Pix[y*g.img.Stride:], dst[y*stride:]
		for i := 0; i < w*4; i += 4 {
			row[i], row[i+1], row[i+2], row[i+3] = src[i+2], src[i+1], src[i], 0xFF
		}
	}
	return []image.Rectangle{g.img.Rect}
}

// rasterRenderer draws the spike 1.3 M3 scene: a full parallel redraw after
// a resize, then only the animated regions (plus whatever the target buffer
// missed while the compositor held it).
type rasterRenderer struct {
	scene          *raster.Scene
	scale          float64
	full           bool
	fullEveryFrame bool
	workers        int
}

func (r *rasterRenderer) Invalidate() { r.full = true }

func (r *rasterRenderer) Render(dst []byte, stride, w, h int, scale float64, t time.Duration, stale []image.Rectangle) []image.Rectangle {
	if r.scene == nil || r.scene.W != w || r.scene.H != h || r.scale != scale {
		s, err := raster.NewScene(w, h, scale)
		if err != nil {
			panic(err) // embedded Go fonts cannot fail to parse
		}
		r.scene, r.scale, r.full = s, scale, true
		eventf("m3 scene: %dx%d px, %d cards", w, h, s.Cards)
	}
	c := raster.CanvasOver(dst, w, h, stride)
	sec := t.Seconds()
	if r.full || r.fullEveryFrame {
		r.full = false
		r.scene.RenderFull(c, sec, r.workers)
		return []image.Rectangle{image.Rect(0, 0, w, h)}
	}
	damage := r.scene.Damage()
	r.scene.RenderRects(c, sec, append(slices.Clip(damage), stale...), r.workers)
	return damage
}

// mergeDamage keeps a damage list short: past n rectangles it collapses
// into their bounding box.
func mergeDamage(d []image.Rectangle, add []image.Rectangle, n int) []image.Rectangle {
next:
	for _, a := range add {
		for _, r := range d {
			if a.In(r) { // animations repeat the same rectangles every frame
				continue next
			}
		}
		d = append(d, a)
	}
	if len(d) <= n {
		return d
	}
	u := d[0]
	for _, r := range d[1:] {
		u = u.Union(r)
	}
	return append(d[:0], u)
}

func area(rects []image.Rectangle) int {
	a := 0
	for _, r := range rects {
		a += r.Dx() * r.Dy()
	}
	return a
}
