package ui

import (
	"image"
	"image/color"
	"sync"

	"github.com/mago-ui/mago/paint"
	"github.com/mago-ui/mago/ui/key"
)

// Framebuffer is a picture that changes in parts: the screen of a remote
// desktop, a video. A session updates rectangles of it from any
// goroutine; a Surface shows it and redraws only what changed. It is
// kept in tiles of immutable paint.Images, and an update replaces the
// tiles it touches.
type Framebuffer struct {
	mu    sync.Mutex
	w, h  int
	cols  int
	tiles []*paint.Image
}

// tileSize is the side of a framebuffer tile.
const tileSize = 256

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
	for i := range f.tiles {
		tw, th := f.tileDims(i)
		img := &paint.Image{Pix: make([]uint32, tw*th), Width: tw, Height: th}
		for j := range img.Pix {
			img.Pix[j] = 0xFF000000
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

// Update copies src to the framebuffer at (x, y), clipped to it, and
// asks for a frame.
func (f *Framebuffer) Update(x, y int, src image.Image) {
	b := src.Bounds()
	rgba, _ := src.(*image.RGBA)
	f.update(image.Rect(x, y, x+b.Dx(), y+b.Dy()), func(px, py int) uint32 {
		sx, sy := b.Min.X+px-x, b.Min.Y+py-y
		if rgba != nil {
			p := rgba.Pix[rgba.PixOffset(sx, sy):]
			return premul(p[0], p[1], p[2], p[3])
		}
		r, g, bl, a := src.At(sx, sy).RGBA()
		return uint32(a>>8)<<24 | uint32(r>>8)<<16 | uint32(g>>8)<<8 | uint32(bl>>8)
	})
}

// Fill paints r with c, as remote protocols send solid rectangles.
func (f *Framebuffer) Fill(r image.Rectangle, c color.Color) {
	cr, cg, cb, ca := c.RGBA()
	p := uint32(ca>>8)<<24 | uint32(cr>>8)<<16 | uint32(cg>>8)<<8 | uint32(cb>>8)
	f.update(r, func(int, int) uint32 { return p })
}

// CopyRect copies the pixels of r to have their top left at dst: a
// window moved on the remote screen.
func (f *Framebuffer) CopyRect(r image.Rectangle, dst image.Point) {
	f.mu.Lock()
	r = r.Intersect(image.Rect(0, 0, f.w, f.h))
	buf := make([]uint32, r.Dx()*r.Dy())
	for y := r.Min.Y; y < r.Max.Y; y++ {
		for x := r.Min.X; x < r.Max.X; x++ {
			buf[(y-r.Min.Y)*r.Dx()+x-r.Min.X] = f.at(x, y)
		}
	}
	f.mu.Unlock()
	d := r.Sub(r.Min).Add(dst)
	f.update(d, func(x, y int) uint32 { return buf[(y-d.Min.Y)*r.Dx()+x-d.Min.X] })
}

// at returns pixel (x, y). Callers hold mu.
func (f *Framebuffer) at(x, y int) uint32 {
	t := f.tiles[y/tileSize*f.cols+x/tileSize]
	return t.Pix[y%tileSize*t.Width+x%tileSize]
}

// update sets the pixels of r from px, replacing the tiles it touches.
func (f *Framebuffer) update(r image.Rectangle, px func(x, y int) uint32) {
	f.mu.Lock()
	r = r.Intersect(image.Rect(0, 0, f.w, f.h))
	if r.Empty() {
		f.mu.Unlock()
		return
	}
	for ty := r.Min.Y / tileSize; ty <= (r.Max.Y-1)/tileSize; ty++ {
		for tx := r.Min.X / tileSize; tx <= (r.Max.X-1)/tileSize; tx++ {
			i := ty*f.cols + tx
			old := f.tiles[i]
			t := &paint.Image{Pix: append([]uint32(nil), old.Pix...), Width: old.Width, Height: old.Height}
			ox, oy := tx*tileSize, ty*tileSize
			part := r.Intersect(image.Rect(ox, oy, ox+t.Width, oy+t.Height))
			for y := part.Min.Y; y < part.Max.Y; y++ {
				row := t.Pix[(y-oy)*t.Width:]
				for x := part.Min.X; x < part.Max.X; x++ {
					row[x-ox] = px(x, y)
				}
			}
			f.tiles[i] = t
		}
	}
	f.mu.Unlock()
	Redraw()
}

// snapshot returns the tiles as they are now.
func (f *Framebuffer) snapshot() (w, h, cols int, tiles []*paint.Image) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.w, f.h, f.cols, append([]*paint.Image(nil), f.tiles...)
}

// tile returns tile i, or nil after a resize took it away.
func (f *Framebuffer) tile(i int) *paint.Image {
	f.mu.Lock()
	defer f.mu.Unlock()
	if i < len(f.tiles) {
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
		_, _, _, tiles := e.n.Buffer.snapshot()
		kids = make([]Node, len(tiles))
		for i := range tiles {
			kids[i] = surfaceTile{e.n.Buffer, i}
		}
	}
	cx.SetChildren(kids...)
}

func (e *surfaceElem) Layout(cx *Ctx, c Constraints) Size {
	var w, h, cols int
	var tiles []*paint.Image
	if e.n.Buffer != nil {
		w, h, cols, tiles = e.n.Buffer.snapshot()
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
		if i >= len(tiles) {
			k.Layout(Tight(Size{}))
			continue
		}
		t := tiles[i]
		x, y := float32(i%cols*tileSize), float32(i/cols*tileSize)
		k.Layout(Tight(Size{float32(t.Width) * scale, float32(t.Height) * scale}))
		k.Place(paint.Pt(at.X+x*scale, at.Y+y*scale))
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
