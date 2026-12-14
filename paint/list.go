package paint

import (
	"image"
	"math"
)

// OpKind is the kind of a display list operation.
type OpKind uint8

// Operations. Push operations (clips and layers) are closed by OpPop;
// transforms are folded into each operation while recording and leave no
// operation of their own.
const (
	OpRRect     OpKind = iota // fill RRect with Brush (a plain rectangle has zero radii)
	OpPath                    // fill Path with Brush using Rule
	OpStroke                  // outline Path with Stroke, fill the outline with Brush
	OpShadow                  // blurred RRect in Brush.Color; Blur is the CSS blur radius
	OpClipRRect               // intersect the clip with RRect
	OpClipPath                // intersect the clip with Path filled with Rule
	OpLayer                   // draw until OpPop into a layer, composite with Opacity
	OpPop                     // end the innermost clip or layer
	OpGlyphs                  // draw Glyphs of Font at Size, outlines filled with Brush
)

// Op is one recorded operation, as backends read it. Fields that do not
// apply to Kind are zero. Paths, stops and dashes point into the list's
// storage and stay valid until Reset.
type Op struct {
	Kind OpKind
	// Transform maps user space to device pixels.
	Transform Affine
	// Bounds are the device pixels the operation can touch, already
	// limited by the enclosing clips. For a clip or layer they bound its
	// whole content. Empty for OpPop.
	Bounds  image.Rectangle
	RRect   RRect
	Path    Path
	Rule    FillRule
	Brush   Brush
	Stroke  Stroke
	Blur    float32
	Opacity float32
	Font    Font
	Size    float32 // pixels per em
	Glyphs  []Glyph
	// End is the index of the OpPop closing a clip or layer, or -1 if the
	// list ends first.
	End int
}

// List is a display list. The zero value is an empty list with the
// identity transform. Reuse a list with Reset to keep its storage.
type List struct {
	ops    []Op
	verbs  []Verb
	points []Point
	stops  []Stop
	dash   []float32
	grads  []Gradient
	glyphs []Glyph

	ctm    Affine
	hasCTM bool
	stack  []frame
	bounds image.Rectangle // union of top-level content
}

type frame struct {
	ctm     Affine
	clip    image.Rectangle
	op      int // index of the push operation, -1 for a transform
	content image.Rectangle
}

// unbounded stands for "no clip".
var unbounded = image.Rect(-1<<30, -1<<30, 1<<30, 1<<30)

// Reset empties the list and its state, keeping storage.
func (l *List) Reset() {
	clear(l.ops) // drop Font and Image references
	l.ops, l.verbs, l.points, l.stops, l.dash, l.grads = l.ops[:0], l.verbs[:0], l.points[:0], l.stops[:0], l.dash[:0], l.grads[:0]
	l.glyphs = l.glyphs[:0]
	l.hasCTM, l.stack, l.bounds = false, l.stack[:0], image.Rectangle{}
}

// Len returns the number of operations.
func (l *List) Len() int { return len(l.ops) }

// Op returns operation i.
func (l *List) Op(i int) *Op { return &l.ops[i] }

// Bounds returns the device pixels the list draws to.
func (l *List) Bounds() image.Rectangle { return l.bounds }

// Transform returns the current user-to-device transform.
func (l *List) Transform() Affine {
	if !l.hasCTM {
		return Identity
	}
	return l.ctm
}

// Clip returns the current clip in device pixels; without clips it is a
// very large rectangle.
func (l *List) Clip() image.Rectangle { return l.curClip() }

func (l *List) curClip() image.Rectangle {
	if len(l.stack) == 0 {
		return unbounded
	}
	return l.stack[len(l.stack)-1].clip
}

// PushTransform applies a in user space until the matching Pop: later
// coordinates are transformed by a first, then by the current transform.
func (l *List) PushTransform(a Affine) {
	cur := l.Transform()
	l.stack = append(l.stack, frame{ctm: cur, clip: l.curClip(), op: -1})
	l.ctm, l.hasCTM = cur.Mul(a), true
}

// PushClipRect intersects the clip with r until the matching Pop.
func (l *List) PushClipRect(r Rect) { l.PushClipRRect(RRect{Rect: r}) }

// PushClipRRect intersects the clip with rr until the matching Pop.
func (l *List) PushClipRRect(rr RRect) {
	rr = rr.Normalized()
	b := l.deviceBounds(rr.Rect, 0)
	l.push(Op{Kind: OpClipRRect, RRect: rr, Bounds: b}, b)
}

// PushClipPath intersects the clip with the inside of p until the matching
// Pop.
func (l *List) PushClipPath(p *Path, rule FillRule) {
	b := l.deviceBounds(p.Bounds(), 0)
	if p.Empty() {
		b = image.Rectangle{}
	}
	l.push(Op{Kind: OpClipPath, Path: l.copyPath(p), Rule: rule, Bounds: b}, b)
}

// PushLayer draws everything until the matching Pop into a separate layer
// and blends it with opacity in [0, 1]. Overlapping translucent shapes in
// a layer do not show through each other.
func (l *List) PushLayer(opacity float32) {
	// Bounds are replaced by the content at Pop; until then the clip.
	l.push(Op{Kind: OpLayer, Opacity: min(max(opacity, 0), 1), Bounds: l.curClip()}, unbounded)
}

func (l *List) push(op Op, clip image.Rectangle) {
	op.Transform, op.End = l.Transform(), -1
	l.stack = append(l.stack, frame{ctm: l.Transform(), clip: l.curClip().Intersect(clip), op: len(l.ops)})
	l.ops = append(l.ops, op)
}

// Pop ends the innermost PushTransform, PushClip* or PushLayer. It panics
// if nothing is pushed.
func (l *List) Pop() {
	n := len(l.stack) - 1
	if n < 0 {
		panic("paint: Pop without Push")
	}
	f := l.stack[n]
	l.stack = l.stack[:n]
	l.ctm, l.hasCTM = f.ctm, true
	if f.op >= 0 {
		op := &l.ops[f.op]
		op.End = len(l.ops)
		if op.Kind == OpLayer {
			op.Bounds = f.content
		} else {
			op.Bounds = op.Bounds.Intersect(f.content)
		}
		l.ops = append(l.ops, Op{Kind: OpPop})
	}
	l.addContent(f.content)
}

// Finish closes every open push and returns the list. Backends also treat
// the end of the list as closing them, so calling it is optional.
func (l *List) Finish() *List {
	for len(l.stack) > 0 {
		l.Pop()
	}
	return l
}

// FillRect fills r.
func (l *List) FillRect(r Rect, b Brush) { l.FillRRect(RRect{Rect: r}, b) }

// FillRRect fills a rounded rectangle.
func (l *List) FillRRect(rr RRect, b Brush) {
	rr = rr.Normalized()
	l.draw(Op{Kind: OpRRect, RRect: rr, Brush: b}, rr.Rect, 0)
}

// Fill fills the inside of p.
func (l *List) Fill(p *Path, rule FillRule, b Brush) {
	if p.Empty() {
		return
	}
	l.draw(Op{Kind: OpPath, Path: l.copyPath(p), Rule: rule, Brush: b}, p.Bounds(), 0)
}

// Stroke outlines p.
func (l *List) Stroke(p *Path, s Stroke, b Brush) {
	if p.Empty() || !(s.Width > 0) {
		return
	}
	if len(s.Dash) > 0 {
		n := len(l.dash)
		l.dash = append(l.dash, s.Dash...)
		s.Dash = l.dash[n:len(l.dash):len(l.dash)]
	}
	l.draw(Op{Kind: OpStroke, Path: l.copyPath(p), Stroke: s, Brush: b}, p.Bounds(), s.reach())
}

// StrokeRRect outlines a rounded rectangle.
func (l *List) StrokeRRect(rr RRect, s Stroke, b Brush) {
	var p Path
	p.RRect(rr)
	l.Stroke(&p, s, b)
}

// Shadow draws the shadow of a rounded rectangle: the shape blurred like
// a CSS box-shadow with blur radius blur (a Gaussian with sigma blur/2).
// Offset and spread are applied by moving or growing rr.
func (l *List) Shadow(rr RRect, blur float32, c Color) {
	rr = rr.Normalized()
	blur = max(blur, 0)
	l.draw(Op{Kind: OpShadow, RRect: rr, Blur: blur, Brush: Solid(c)}, rr.Rect, 1.5*blur)
}

// DrawImage draws img stretched over dst.
func (l *List) DrawImage(img *Image, dst Rect, f Filter) {
	l.FillRect(dst, ImageBrush(img, dst, f))
}

func (l *List) draw(op Op, user Rect, reach float32) {
	if !visible(op.Brush) {
		return
	}
	l.drawAlways(op, user, reach)
}

func (l *List) drawAlways(op Op, user Rect, reach float32) {
	op.Transform, op.End = l.Transform(), -1
	op.Bounds = l.deviceBounds(user, reach)
	if op.Bounds.Empty() {
		return
	}
	if g := op.Brush.Gradient; g != nil {
		n := len(l.stops)
		l.stops = append(l.stops, g.Stops...)
		l.grads = append(l.grads, *g)
		cp := &l.grads[len(l.grads)-1]
		cp.Stops = l.stops[n:len(l.stops):len(l.stops)]
		op.Brush.Gradient = cp
	}
	l.ops = append(l.ops, op)
	l.addContent(op.Bounds)
}

func visible(b Brush) bool {
	if b.Gradient != nil {
		return len(b.Gradient.Stops) > 0
	}
	if b.Image != nil {
		return b.Image.Width > 0 && b.Image.Height > 0
	}
	return b.Color.A() != 0
}

func (l *List) addContent(r image.Rectangle) {
	if n := len(l.stack); n > 0 {
		l.stack[n-1].content = l.stack[n-1].content.Union(r)
	} else {
		l.bounds = l.bounds.Union(r)
	}
}

// deviceBounds maps user rectangle r grown by reach to device pixels,
// adds a pixel for antialiasing and limits it to the clip.
func (l *List) deviceBounds(r Rect, reach float32) image.Rectangle {
	if r.X0 > r.X1 || r.Y0 > r.Y1 || isNaN(r) {
		return image.Rectangle{}
	}
	m := l.Transform()
	d := m.TransformRect(r.Inset(-reach)).Inset(-1)
	const lim = 1 << 29
	if d.X0 >= lim || d.Y0 >= lim || d.X1 <= -lim || d.Y1 <= -lim {
		return image.Rectangle{}
	}
	d = d.Intersect(Rect{-lim, -lim, lim, lim})
	return d.Pixels().Intersect(l.curClip())
}

func isNaN(r Rect) bool {
	return math.IsNaN(float64(r.X0 + r.Y0 + r.X1 + r.Y1))
}

func (l *List) copyPath(p *Path) Path {
	nv, np := len(l.verbs), len(l.points)
	l.verbs = append(l.verbs, p.Verbs...)
	l.points = append(l.points, p.Points...)
	return Path{Verbs: l.verbs[nv:len(l.verbs):len(l.verbs)], Points: l.points[np:len(l.points):len(l.points)]}
}
