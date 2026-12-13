package paint

import (
	"image"
	"math"
	"testing"
)

func TestColor(t *testing.T) {
	c := RGBA(200, 100, 50, 128)
	if c.R() != 200 || c.G() != 100 || c.B() != 50 || c.A() != 128 {
		t.Fatalf("channels of %#x", uint32(c))
	}
	if got, want := c.Premul(), uint32(128<<24|100<<16|50<<8|25); got != want {
		t.Errorf("Premul = %#x, want %#x", got, want)
	}
	if got := Hex(0x6750A4).WithAlpha(0.08); got.A() != 20 || got&0xFFFFFF != 0x6750A4 {
		t.Errorf("WithAlpha = %#x", uint32(got))
	}
	if Hex(0xFFFFFF).Premul() != 0xFFFFFFFF || RGBA(255, 255, 255, 0).Premul() != 0 {
		t.Error("Premul of opaque white or transparent")
	}
}

func TestAffine(t *testing.T) {
	m := Translate(10, 20).Mul(Rotate(math.Pi / 2)).Mul(Scale(2, 3))
	p := m.Apply(Pt(1, 1))
	// Scale to (2, 3), rotate clockwise by 90° to (-3, 2), translate.
	if !near(p.X, 7) || !near(p.Y, 22) {
		t.Errorf("Apply = %v, want (7, 22)", p)
	}
	inv, ok := m.Invert()
	if !ok {
		t.Fatal("not invertible")
	}
	if q := inv.Apply(p); !near(q.X, 1) || !near(q.Y, 1) {
		t.Errorf("Invert round trip = %v", q)
	}
	if _, ok := Scale(0, 1).Invert(); ok {
		t.Error("singular transform inverted")
	}
	if !Scale(2, 2).AxisAligned() || Rotate(0.1).AxisAligned() || Scale(-1, 1).AxisAligned() {
		t.Error("AxisAligned")
	}
}

func near(a, b float32) bool { return math.Abs(float64(a-b)) < 1e-4 }

func TestNormalized(t *testing.T) {
	rr := RRect{XYWH(0, 0, 100, 40), Radii{TL: 40, TR: 40, BR: -5, BL: 10}}.Normalized()
	// The top edge needs 80 ≤ 100, the left edge 50 > 40: scale by 0.8.
	want := Radii{TL: 32, TR: 32, BR: 0, BL: 8}
	if rr.Radii != want {
		t.Errorf("Normalized = %+v, want %+v", rr.Radii, want)
	}
}

func TestPathShapes(t *testing.T) {
	var p Path
	p.Circle(50, 50, 10)
	if b := p.Bounds(); !near(b.X0, 40) || !near(b.X1, 60) || !near(b.Y0, 40) || !near(b.Y1, 60) {
		t.Errorf("circle bounds %v", b)
	}
	if p.Verbs[0] != MoveTo || p.Verbs[len(p.Verbs)-1] != Close {
		t.Errorf("circle verbs %v", p.Verbs)
	}
	// LineTo after Close continues from the subpath start.
	p.Reset()
	p.MoveTo(1, 2).LineTo(3, 4).Close().LineTo(5, 6)
	if p.Verbs[3] != MoveTo || p.Points[2] != Pt(1, 2) {
		t.Errorf("after Close: %v %v", p.Verbs, p.Points)
	}
	n := 0
	for _, v := range p.Verbs {
		n += v.Points()
	}
	if n != len(p.Points) {
		t.Errorf("verbs use %d points, path has %d", n, len(p.Points))
	}
}

func TestListBounds(t *testing.T) {
	var l List
	l.FillRect(XYWH(10.5, 10, 20, 5), Solid(Hex(0)))
	if got, want := l.Op(0).Bounds, image.Rect(9, 9, 32, 16); got != want {
		t.Errorf("rect bounds %v, want %v (one pixel of antialiasing)", got, want)
	}
	l.PushTransform(Scale(2, 2))
	l.PushClipRect(XYWH(0, 0, 10, 10))
	l.Shadow(RoundRect(XYWH(0, 0, 40, 40), 4), 8, Hex(0))
	l.Pop()
	l.Pop()
	clip, shadow := l.Op(1), l.Op(2)
	if clip.Kind != OpClipRRect || clip.End != 3 || l.Op(3).Kind != OpPop {
		t.Fatalf("clip op %+v", clip)
	}
	if shadow.Bounds != image.Rect(-1, -1, 21, 21) {
		t.Errorf("shadow limited by the clip: %v", shadow.Bounds)
	}
	if shadow.Transform != Scale(2, 2) {
		t.Errorf("shadow transform %+v", shadow.Transform)
	}
	if l.Transform() != Identity {
		t.Errorf("transform after Pop %+v", l.Transform())
	}
	if l.Bounds() != image.Rect(-1, -1, 32, 21) {
		t.Errorf("list bounds %v", l.Bounds())
	}
}

func TestLayerBounds(t *testing.T) {
	var l List
	l.PushLayer(0.5)
	l.FillRect(XYWH(10, 10, 10, 10), Solid(Hex(0)))
	l.FillRect(XYWH(30, 0, 10, 10), Solid(Hex(0)))
	l.Pop()
	if got := l.Op(0).Bounds; got != image.Rect(9, -1, 41, 21) {
		t.Errorf("layer bounds %v", got)
	}
	// An unclosed layer is bounded by the clip until Pop.
	l.Reset()
	l.PushClipRect(XYWH(0, 0, 50, 50))
	l.PushLayer(1)
	if l.Op(1).Bounds != image.Rect(-1, -1, 51, 51) || l.Op(1).End != -1 {
		t.Errorf("open layer %+v", l.Op(1))
	}
}

func TestListCopiesInput(t *testing.T) {
	var l List
	var p Path
	p.MoveTo(0, 0).LineTo(10, 0).LineTo(0, 10).Close()
	g := Linear(Pt(0, 0), Pt(1, 0), Pad, Stop{0, Hex(0xFF0000)}, Stop{1, Hex(0x0000FF)})
	dash := []float32{4, 2}
	l.Fill(&p, NonZero, g)
	l.Stroke(&p, Stroke{Width: 1, Dash: dash}, Solid(Hex(0)))
	p.Points[1] = Pt(99, 99)
	g.Gradient.Stops[0].Color = 0
	dash[0] = 0
	if l.Op(0).Path.Points[1] != Pt(10, 0) || l.Op(0).Brush.Gradient.Stops[0].Color != Hex(0xFF0000) || l.Op(1).Stroke.Dash[0] != 4 {
		t.Error("the list shares memory with its input")
	}
}

func TestListSkipsInvisible(t *testing.T) {
	var l List
	l.FillRect(XYWH(0, 0, 10, 10), Solid(RGBA(255, 0, 0, 0)))
	l.Fill(&Path{}, NonZero, Solid(Hex(0)))
	l.Stroke(new(Path).MoveTo(0, 0).LineTo(1, 1), Stroke{}, Solid(Hex(0)))
	l.PushClipRect(XYWH(100, 100, 10, 10))
	l.FillRect(XYWH(0, 0, 10, 10), Solid(Hex(0)))
	l.Pop()
	if l.Len() != 2 {
		t.Errorf("%d operations, want only the clip and its pop", l.Len())
	}
	defer func() {
		if recover() == nil {
			t.Error("Pop without Push did not panic")
		}
	}()
	l.Pop()
}
