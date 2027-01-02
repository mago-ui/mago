package ui

import (
	"image"
	"image/color"
	"slices"
	"sync"

	"github.com/mago-ui/mago/paint"
	"github.com/mago-ui/mago/ui/key"
)

// Framebuffer is a picture that changes in parts: the screen of a remote
// desktop, a video. A session updates rectangles of it from any
// goroutine; a Surface shows it and redraws only what changed.
//
// It is kept in tiles of 256×256 pixels. A tile the screen has shown is
// never changed, since the renderer may keep it: the first update after
// that copies it, and the updates until the next frame change the copy
// in place. So many small rectangles in a frame copy each tile once.
type Framebuffer struct {
	mu    sync.Mutex
	w, h  int
	cols  int
	tiles []*paint.Image
	// shown marks the tiles handed out to be drawn, which must be
	// copied before they change.
	shown   []bool
	scratch []uint32 // for CopyRect
}

// tileSize is the side of a framebuffer tile.
const tileSize = 256

// opaque is the alpha of a pixel that covers what is under it.
const opaque = 0xFF000000

// NewFramebuffer makes a framebuffer of w×h pixels, black.
func NewFramebuffer(w, h int) *Framebuffer {
	f := &Framebuffer{}
	f.Resize(w, h)
	return f
}

// Resize makes the framebuffer w×h pixels and black, as a remote screen
// is after a change of resolution.
func (f *Framebuffer) Resize(w, h int) {
	f.mu.Lock()
	f.w, f.h = max(w, 0), max(h, 0)
	f.cols = (f.w + tileSize - 1) / tileSize
	rows := (f.h + tileSize - 1) / tileSize
	f.tiles = make([]*paint.Image, f.cols*rows)
	f.shown = make([]bool, len(f.tiles))
	for i := range f.tiles {
		tw, th := f.tileDims(i)
		img := &paint.Image{Pix: make([]uint32, tw*th), Width: tw, Height: th}
		for j := range img.Pix {
			img.Pix[j] = opaque
		}
		f.tiles[i] = img
	}
	f.mu.Unlock()
	Update(nil) // the surfaces build their tiles again
}

// Size returns the framebuffer's size in pixels.
func (f *Framebuffer) Size() (w, h int) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.w, f.h
}

// tileDims returns the size of tile i. Callers hold mu.
func (f *Framebuffer) tileDims(i int) (int, int) {
	x, y := i%f.cols*tileSize, i/f.cols*tileSize
	return min(tileSize, f.w-x), min(tileSize, f.h-y)
}

// UpdateBGRA copies pixels in BGRA order, 4 bytes each, to r of the
// framebuffer, clipped to it: what remote desktop protocols send. Row y
// of r starts at pix[(y-r.Min.Y)*stride]. The fourth byte is ignored and
// the pixels are opaque, as a screen is, so they are copied as they are.
// It asks for a frame.
func (f *Framebuffer) UpdateBGRA(r image.Rectangle, pix []byte, stride int) {
	if r.Empty() || stride < 4*r.Dx() || len(pix) < (r.Dy()-1)*stride+4*r.Dx() {
		return
	}
	f.mu.Lock()
	f.spans(r, func(dst []uint32, x, y int) {
		off := (y-r.Min.Y)*stride + (x-r.Min.X)*4
		bgraRow(dst, pix[off:off+4*len(dst)])
	})
	f.mu.Unlock()
	Redraw()
}

// UpdateBGRAAlpha is UpdateBGRA for pixels with alpha, not
// premultiplied: a cursor, an overlay. They replace what was there.
func (f *Framebuffer) UpdateBGRAAlpha(r image.Rectangle, pix []byte, stride int) {
	if r.Empty() || stride < 4*r.Dx() || len(pix) < (r.Dy()-1)*stride+4*r.Dx() {
		return
	}
	f.mu.Lock()
	f.spans(r, func(dst []uint32, x, y int) {
		p := pix[(y-r.Min.Y)*stride+(x-r.Min.X)*4:]
		for i := range dst {
			q := p[4*i : 4*i+4 : 4*i+4]
			dst[i] = premul(q[2], q[1], q[0], q[3])
		}
	})
	f.mu.Unlock()
	Redraw()
}

// Update copies src to the framebuffer at (x, y), clipped to it, and
// asks for a frame.
func (f *Framebuffer) Update(x, y int, src image.Image) {
	b := src.Bounds()
	r := image.Rect(x, y, x+b.Dx(), y+b.Dy())
	f.mu.Lock()
	switch s := src.(type) {
	case *image.RGBA:
		f.spans(r, func(dst []uint32, px, py int) {
			p := s.Pix[s.PixOffset(b.Min.X+px-x, b.Min.Y+py-y):]
			for i := range dst {
				q := p[4*i : 4*i+4 : 4*i+4]
				if q[3] == 0xFF {
					dst[i] = opaque | uint32(q[0])<<16 | uint32(q[1])<<8 | uint32(q[2])
				} else {
					dst[i] = premul(q[0], q[1], q[2], q[3])
				}
			}
		})
	default:
		f.spans(r, func(dst []uint32, px, py int) {
			for i := range dst {
				cr, cg, cb, ca := src.At(b.Min.X+px-x+i, b.Min.Y+py-y).RGBA()
				dst[i] = ca>>8<<24 | cr>>8<<16 | cg>>8<<8 | cb>>8
			}
		})
	}
	f.mu.Unlock()
	Redraw()
}

// Fill paints r with c, as remote protocols send solid rectangles.
func (f *Framebuffer) Fill(r image.Rectangle, c color.Color) {
	cr, cg, cb, ca := c.RGBA()
	p := ca>>8<<24 | cr>>8<<16 | cg>>8<<8 | cb>>8
	f.mu.Lock()
	f.spans(r, func(dst []uint32, _, _ int) {
		for i := range dst {
			dst[i] = p
		}
	})
	f.mu.Unlock()
	Redraw()
}

// CopyRect copies the pixels of r to have their top left at dst: a
// window moved on the remote screen, a scroll. Source and destination
// may overlap.
func (f *Framebuffer) CopyRect(r image.Rectangle, dst image.Point) {
	f.mu.Lock()
	r = r.Intersect(image.Rect(0, 0, f.w, f.h))
	if r.Empty() {
		f.mu.Unlock()
		return
	}
	// Through a buffer: the rows of the source are read before any
	// changes.
	w := r.Dx()
	n := w * r.Dy()
	if cap(f.scratch) < n {
		f.scratch = make([]uint32, n)
	}
	buf := f.scratch[:n]
	f.read(r, func(src []uint32, x, y int) {
		copy(buf[(y-r.Min.Y)*w+x-r.Min.X:], src)
	})
	d := r.Sub(r.Min).Add(dst)
	f.spans(d, func(out []uint32, x, y int) {
		off := (y-d.Min.Y)*w + x - d.Min.X
		copy(out, buf[off:off+len(out)])
	})
	if n > 1<<22 {
		f.scratch = nil // do not keep more than 16 MB
	}
	f.mu.Unlock()
	Redraw()
}

// at returns pixel (x, y). Callers hold mu.
func (f *Framebuffer) at(x, y int) uint32 {
	t := f.tiles[y/tileSize*f.cols+x/tileSize]
	return t.Pix[y%tileSize*t.Width+x%tileSize]
}

// spans calls fn with each row of r, clipped to the framebuffer, within
// each tile: dst are the pixels from (x, y) on, to be written. It copies
// the tiles shown first. Callers hold mu.
func (f *Framebuffer) spans(r image.Rectangle, fn func(dst []uint32, x, y int)) {
	r = r.Intersect(image.Rect(0, 0, f.w, f.h))
	if r.Empty() {
		return
	}
	for ty := r.Min.Y / tileSize; ty <= (r.Max.Y-1)/tileSize; ty++ {
		for tx := r.Min.X / tileSize; tx <= (r.Max.X-1)/tileSize; tx++ {
			i := ty*f.cols + tx
			t := f.tiles[i]
			if f.shown[i] {
				ox, oy := tx*tileSize, ty*tileSize
				var pix []uint32
				if image.Rect(ox, oy, ox+t.Width, oy+t.Height).In(r) {
					pix = make([]uint32, len(t.Pix)) // all of it changes
				} else {
					pix = slices.Clone(t.Pix)
				}
				t = &paint.Image{Pix: pix, Width: t.Width, Height: t.Height}
				f.tiles[i], f.shown[i] = t, false
			}
			f.rows(t, tx, ty, r, fn)
		}
	}
}

// read calls fn with each row of r within each tile, to be read.
// Callers hold mu.
func (f *Framebuffer) read(r image.Rectangle, fn func(src []uint32, x, y int)) {
	for ty := r.Min.Y / tileSize; ty <= (r.Max.Y-1)/tileSize; ty++ {
		for tx := r.Min.X / tileSize; tx <= (r.Max.X-1)/tileSize; tx++ {
			f.rows(f.tiles[ty*f.cols+tx], tx, ty, r, fn)
		}
	}
}

func (f *Framebuffer) rows(t *paint.Image, tx, ty int, r image.Rectangle, fn func([]uint32, int, int)) {
	ox, oy := tx*tileSize, ty*tileSize
	part := r.Intersect(image.Rect(ox, oy, ox+t.Width, oy+t.Height))
	for y := part.Min.Y; y < part.Max.Y; y++ {
		o := (y-oy)*t.Width + part.Min.X - ox
		fn(t.Pix[o:o+part.Dx():o+part.Dx()], part.Min.X, y)
	}
}

// dims returns the framebuffer's size and tiles, without handing them
// out.
func (f *Framebuffer) dims() (w, h, cols, n int) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.w, f.h, f.cols, len(f.tiles)
}

// snapshot returns the tiles as they are now, to be drawn.
func (f *Framebuffer) snapshot() (w, h, cols int, tiles []*paint.Image) {
	f.mu.Lock()
	defer f.mu.Unlock()
	for i := range f.shown {
		f.shown[i] = true
	}
	return f.w, f.h, f.cols, slices.Clone(f.tiles)
}

// tile returns tile i to be drawn, or nil after a resize took it away.
func (f *Framebuffer) tile(i int) *paint.Image {
	f.mu.Lock()
	defer f.mu.Unlock()
	if i < len(f.tiles) {
		f.shown[i] = true
		return f.tiles[i]
	}
	return nil
}

func premul(r, g, b, a uint8) uint32 {
	m := uint32(a)
	return m<<24 | uint32(r)*m/255<<16 | uint32(g)*m/255<<8 | uint32(b)*m/255
}

// Fit is how a Surface fits its framebuffer into its box.
type Fit uint8

// Fit modes. The zero value is FitContain.
const (
	// FitContain scales the picture to fit, keeping its proportions, and
	// centers it.
	FitContain Fit = iota
	// FitActual shows it pixel for pixel at the top left (device pixels,
	// as a remote screen of the same resolution needs).
	FitActual
)

// SurfacePointer is a pointer event on a Surface, in the framebuffer's
// pixels.
type SurfacePointer struct {
	Kind             PointerKind
	X, Y             int
	Button           Buttons
	Buttons          Buttons
	Mods             key.Modifiers
	ScrollX, ScrollY float32 // for PointerKind 0 with a scroll, in lines
	Scroll           bool
}

// Surface shows a Framebuffer and gives its input straight to the
// owner, as the view of a remote desktop does: pointer events in the
// framebuffer's pixels (also outside the picture's edges, clamped), and
// every key, Tab and Escape too, while it has the focus. A click gives
// it the focus. It fills the space given.
type Surface struct {
	Buffer    *Framebuffer
	Fit       Fit
	OnPointer func(SurfacePointer)
	// OnKey gets every key press and release; OnText the text typed,
	// for remote ends that take characters.
	OnKey  func(KeyEvent)
	OnText func(string)
	Label  string
	// Background fills the space around the picture.
	Background paint.Color

	// Capture is the input the surface takes from the system while it
	// has the focus: the system's shortcuts, the pointer kept inside or
	// locked. Env.Captured says what the system granted; with the
	// pointer locked, OnRelative gets its motion, Delta in the
	// framebuffer's pixels.
	Capture    InputCapture
	OnRelative func(RelativeMotionEvent)
	// Cursor is shown as the pointer over the surface: the remote
	// machine's cursor. nil leaves the system's.
	Cursor *CursorImage
}

// NewElement implements Node.
func (Surface) NewElement() Element { return &surfaceElem{} }

type surfaceElem struct {
	n Surface
	// From the last paint: the picture's box in the element and its
	// scale, framebuffer pixels to logical ones.
	at    paint.Point
	scale float32
}

func (e *surfaceElem) Update(cx *Ctx, n Node) {
	e.n = n.(Surface)
	cx.SetFocusable(true)
	cx.SetInputCapture(e.n.Capture)
	cx.SetCursorImage(e.n.Cursor)
	// A child per tile: the window compares what elements draw, so an
	// update redraws only the tiles it replaced.
	var kids []Node
	if e.n.Buffer != nil {
		_, _, _, n := e.n.Buffer.dims()
		kids = make([]Node, n)
		for i := range kids {
			kids[i] = surfaceTile{e.n.Buffer, i}
		}
	}
	cx.SetChildren(kids...)
}

func (e *surfaceElem) Layout(cx *Ctx, c Constraints) Size {
	var w, h, cols, n int
	if e.n.Buffer != nil {
		w, h, cols, n = e.n.Buffer.dims()
	}
	sz := c.Max
	if sz.W >= Inf || sz.H >= Inf {
		sz = Size{float32(w) / cx.w.scale, float32(h) / cx.w.scale}
	}
	sz = c.Constrain(sz)
	scale := 1 / cx.w.scale // device pixels
	var at paint.Point
	if e.n.Fit == FitContain && w > 0 && h > 0 {
		scale = min(sz.W/float32(w), sz.H/float32(h))
		at = paint.Pt((sz.W-float32(w)*scale)/2, (sz.H-float32(h)*scale)/2)
	}
	e.at, e.scale = at, scale
	for i, k := range cx.kids {
		if i >= n {
			k.Layout(Tight(Size{}))
			continue
		}
		x, y := i%cols*tileSize, i/cols*tileSize
		tw, th := min(tileSize, w-x), min(tileSize, h-y)
		k.Layout(Tight(Size{float32(tw) * scale, float32(th) * scale}))
		k.Place(paint.Pt(at.X+float32(x)*scale, at.Y+float32(y)*scale))
	}
	return sz
}

// Semantics implements Semanticer: a remote screen is a picture to
// assistive technology.
func (e *surfaceElem) Semantics(*Ctx) Semantics {
	return Semantics{Role: RoleImage, Label: e.n.Label}
}

func (e *surfaceElem) Paint(cx *Ctx, l *paint.List) {
	sz := cx.Size()
	if e.n.Background != 0 {
		l.FillRect(paint.XYWH(0, 0, sz.W, sz.H), paint.Solid(e.n.Background))
	}
	l.PushClipRect(paint.XYWH(0, 0, sz.W, sz.H))
	cx.PaintChildren(l)
	l.Pop()
}

// surfaceTile draws a tile of a framebuffer as it is at paint time.
type surfaceTile struct {
	fb *Framebuffer
	i  int
}

func (surfaceTile) NewElement() Element { return &surfaceTileElem{} }

type surfaceTileElem struct{ n surfaceTile }

func (e *surfaceTileElem) Update(_ *Ctx, n Node) { e.n = n.(surfaceTile) }

func (*surfaceTileElem) preciseLayout() {}

func (e *surfaceTileElem) Layout(_ *Ctx, c Constraints) Size { return c.Min }

func (e *surfaceTileElem) Paint(cx *Ctx, l *paint.List) {
	t := e.n.fb.tile(e.n.i)
	if t == nil {
		return
	}
	sz := cx.Size()
	filter := paint.Bilinear
	if sz.W*cx.w.scale == float32(t.Width) && sz.H*cx.w.scale == float32(t.Height) {
		filter = paint.Nearest // pixel for pixel
	}
	l.DrawImage(t, paint.XYWH(0, 0, sz.W, sz.H), filter)
}

// toBuffer converts a point in the element to framebuffer pixels,
// clamped to the picture.
func (e *surfaceElem) toBuffer(p paint.Point) (int, int) {
	if e.n.Buffer == nil || e.scale == 0 {
		return 0, 0
	}
	w, h := e.n.Buffer.Size()
	x := int((p.X - e.at.X) / e.scale)
	y := int((p.Y - e.at.Y) / e.scale)
	return min(max(x, 0), max(w-1, 0)), min(max(y, 0), max(h-1, 0))
}

func (e *surfaceElem) Event(cx *Ctx, ev Event) bool {
	switch ev := ev.(type) {
	case PointerEvent:
		if ev.Kind == PointerPress {
			cx.Focus()
		}
		if e.n.OnPointer == nil {
			return ev.Kind == PointerPress
		}
		x, y := e.toBuffer(ev.Pos)
		e.n.OnPointer(SurfacePointer{Kind: ev.Kind, X: x, Y: y, Button: ev.Button, Buttons: ev.Buttons, Mods: ev.Mods})
		return ev.Kind != PointerEnter && ev.Kind != PointerLeave
	case ScrollEvent:
		if e.n.OnPointer == nil {
			return false
		}
		x, y := e.toBuffer(ev.Pos)
		line := cx.Env().Behavior.WheelLine
		e.n.OnPointer(SurfacePointer{X: x, Y: y, Mods: ev.Mods, Scroll: true,
			ScrollX: ev.Delta.X / line, ScrollY: ev.Delta.Y / line})
		return true
	case KeyEvent:
		if e.n.OnKey == nil {
			return false
		}
		e.n.OnKey(ev)
		return true // Tab and Escape too: they are the remote end's
	case TextEvent:
		if e.n.OnText != nil {
			e.n.OnText(ev.Text)
			return true
		}
	case RelativeMotionEvent:
		if e.n.OnRelative == nil {
			return false
		}
		if e.scale > 0 {
			ev.Delta = paint.Pt(ev.Delta.X/e.scale, ev.Delta.Y/e.scale)
		}
		e.n.OnRelative(ev)
		return true
	case FocusEvent:
		cx.Redraw()
	}
	return false
}
