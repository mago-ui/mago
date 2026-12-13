package soft

import (
	"image"
	"image/color"
	"math"

	"github.com/mago-ui/mago/paint"
)

// Scenes shared by snapshot, damage and benchmark tests. Each draws into a
// size×size target and starts with an opaque background.

type scene struct {
	name string
	w, h int
	draw func(l *paint.List)
}

var scenes = []scene{
	{"rects", 256, 256, sceneRects},
	{"paths", 256, 256, scenePaths},
	{"strokes", 256, 256, sceneStrokes},
	{"gradients", 256, 256, sceneGradients},
	{"shadows", 256, 256, sceneShadows},
	{"clips", 256, 256, sceneClips},
	{"layers", 256, 256, sceneLayers},
	{"transforms", 256, 256, sceneTransforms},
	{"images", 256, 256, sceneImages},
	{"m3", 360, 640, sceneM3},
}

// Material 3 baseline light scheme colors used by the scenes.
var (
	m3Primary          = paint.Hex(0x6750A4)
	m3OnPrimary        = paint.Hex(0xFFFFFF)
	m3PrimaryContainer = paint.Hex(0xEADDFF)
	m3Secondary        = paint.Hex(0x625B71)
	m3SecondaryCont    = paint.Hex(0xE8DEF8)
	m3Tertiary         = paint.Hex(0x7D5260)
	m3Surface          = paint.Hex(0xFEF7FF)
	m3SurfaceCont      = paint.Hex(0xF3EDF7)
	m3SurfaceContLow   = paint.Hex(0xF7F2FA)
	m3OnSurface        = paint.Hex(0x1D1B20)
	m3OnSurfaceVar     = paint.Hex(0x49454F)
	m3Outline          = paint.Hex(0x79747E)
	m3OutlineVar       = paint.Hex(0xCAC4D0)
	m3Shadow           = paint.Hex(0x000000)
)

func background(l *paint.List, w, h int, c paint.Color) {
	l.FillRect(paint.XYWH(0, 0, float32(w), float32(h)), paint.Solid(c))
}

func sceneRects(l *paint.List) {
	background(l, 256, 256, m3Surface)
	// Fractional edges and positions.
	l.FillRect(paint.Rect{X0: 10.25, Y0: 10.5, X1: 60.75, Y1: 40.1}, paint.Solid(m3Primary))
	l.FillRect(paint.XYWH(70.5, 10.5, 0.5, 30), paint.Solid(m3OnSurface))
	l.FillRect(paint.XYWH(80, 10, 30, 30), paint.Solid(m3Tertiary.WithAlpha(0.5)))
	l.FillRect(paint.XYWH(95, 25, 30, 30), paint.Solid(m3Primary.WithAlpha(0.5)))
	// Uniform and per-corner radii, a pill, radii too large to fit.
	l.FillRRect(paint.RoundRect(paint.XYWH(140, 10, 100, 40), 12), paint.Solid(m3PrimaryContainer))
	l.FillRRect(paint.RRect{Rect: paint.XYWH(10, 60, 100, 60), Radii: paint.Radii{TL: 28, TR: 4, BR: 16, BL: 0}}, paint.Solid(m3Secondary))
	l.FillRRect(paint.RoundRect(paint.XYWH(120.3, 70.6, 120, 40), 20), paint.Solid(m3Primary))
	l.FillRRect(paint.RRect{Rect: paint.XYWH(10, 130, 60, 60), Radii: paint.Radii{TL: 50, TR: 50, BR: 50, BL: 50}}, paint.Solid(m3Tertiary))
	// Tiny radii and tiny shapes.
	l.FillRRect(paint.RoundRect(paint.XYWH(80, 130, 40, 20), 0.5), paint.Solid(m3OnSurface))
	for i := range 8 {
		f := float32(i)
		l.FillRRect(paint.RoundRect(paint.XYWH(130+f*14, 130+f*0.37, 3+f, 3+f), (3+f)/2), paint.Solid(m3Primary))
	}
	// A rounded rectangle at 2x through a transform.
	l.PushTransform(paint.Translate(80, 160).Mul(paint.Scale(2, 2)))
	l.FillRRect(paint.RoundRect(paint.XYWH(0, 0, 40, 20), 6), paint.Solid(m3Secondary.WithAlpha(0.8)))
	l.Pop()
}

func star(p *paint.Path, cx, cy, r float32) {
	for i := range 5 {
		a := float64(i)*4*math.Pi/5 - math.Pi/2
		x, y := cx+r*float32(math.Cos(a)), cy+r*float32(math.Sin(a))
		if i == 0 {
			p.MoveTo(x, y)
		} else {
			p.LineTo(x, y)
		}
	}
	p.Close()
}

func scenePaths(l *paint.List) {
	background(l, 256, 256, m3Surface)
	var p paint.Path
	star(&p, 60, 60, 50)
	l.Fill(&p, paint.NonZero, paint.Solid(m3Primary))
	p.Reset()
	star(&p, 180, 60, 50)
	l.Fill(&p, paint.EvenOdd, paint.Solid(m3Primary))
	// Heart from cubics, translucent over a quad curve.
	p.Reset()
	p.MoveTo(60, 200).CubeTo(0, 160, 30, 110, 60, 140).CubeTo(90, 110, 120, 160, 60, 200).Close()
	l.Fill(&p, paint.NonZero, paint.Solid(m3Tertiary))
	p.Reset()
	p.MoveTo(20, 230).QuadTo(60, 150, 110, 230).Close()
	l.Fill(&p, paint.NonZero, paint.Solid(m3Secondary.WithAlpha(0.5)))
	// Ring: a circle with an evenodd hole; ellipse; pie.
	p.Reset()
	p.Circle(180, 170, 40).Circle(180, 170, 22)
	l.Fill(&p, paint.EvenOdd, paint.Solid(m3Secondary))
	p.Reset()
	p.Ellipse(paint.XYWH(130, 215, 100, 30))
	l.Fill(&p, paint.NonZero, paint.Solid(m3PrimaryContainer))
	p.Reset()
	p.MoveTo(180, 170).Arc(180, 170, 18, -math.Pi/2, 1.3*math.Pi).Close()
	l.Fill(&p, paint.NonZero, paint.Solid(m3Tertiary))
	// A shape partly off the left and top edges.
	p.Reset()
	p.Circle(0, 0, 20)
	l.Fill(&p, paint.NonZero, paint.Solid(m3OnSurface))
}

func sceneStrokes(l *paint.List) {
	background(l, 256, 256, m3Surface)
	caps := []paint.Cap{paint.ButtCap, paint.RoundCap, paint.SquareCap}
	joins := []paint.Join{paint.MiterJoin, paint.RoundJoin, paint.BevelJoin}
	var p paint.Path
	for i, c := range caps {
		for j, jn := range joins {
			x, y := 20+float32(j)*80, 20+float32(i)*60
			p.Reset()
			p.MoveTo(x, y+30).LineTo(x+25, y).LineTo(x+50, y+30)
			l.Stroke(&p, paint.Stroke{Width: 12, Cap: c, Join: jn}, paint.Solid(m3Primary))
			l.Stroke(&p, paint.Stroke{Width: 1}, paint.Solid(m3OnPrimary))
		}
	}
	// Hairlines: 1 px on the pixel grid, 1 px between pixels, 0.5 px.
	p.Reset()
	p.MoveTo(10, 200.5).LineTo(80, 200.5)
	l.Stroke(&p, paint.Stroke{Width: 1}, paint.Solid(m3OnSurface))
	p.Reset()
	p.MoveTo(10, 206).LineTo(80, 206)
	l.Stroke(&p, paint.Stroke{Width: 1}, paint.Solid(m3OnSurface))
	p.Reset()
	p.MoveTo(10, 212).LineTo(80, 222)
	l.Stroke(&p, paint.Stroke{Width: 0.5}, paint.Solid(m3OnSurface))
	// Dashed circle and a translucent self-crossing stroke.
	p.Reset()
	p.Circle(130, 215, 30)
	l.Stroke(&p, paint.Stroke{Width: 4, Cap: paint.RoundCap, Dash: []float32{10, 6}}, paint.Solid(m3Tertiary))
	p.Reset()
	p.MoveTo(180, 190).LineTo(240, 240).LineTo(240, 190).LineTo(180, 240)
	l.Stroke(&p, paint.Stroke{Width: 10, Join: paint.RoundJoin}, paint.Solid(m3Secondary.WithAlpha(0.5)))
	// Closed square with a miter join on every corner.
	p.Reset()
	p.Rect(paint.XYWH(100.5, 175.5, 16, 10))
	l.Stroke(&p, paint.Stroke{Width: 3}, paint.Solid(m3Primary))
}

func sceneGradients(l *paint.List) {
	background(l, 256, 256, m3Surface)
	stops := []paint.Stop{{Offset: 0, Color: m3Primary}, {Offset: 0.5, Color: paint.Hex(0xFFD8E4)}, {Offset: 1, Color: m3Secondary}}
	for i, e := range []paint.Extend{paint.Pad, paint.Repeat, paint.Reflect} {
		y := 10 + float32(i)*40
		l.FillRect(paint.XYWH(10, y, 236, 30), paint.Linear(paint.Pt(90, 0), paint.Pt(150, 0), e, stops...))
	}
	l.FillRRect(paint.RoundRect(paint.XYWH(10, 130, 110, 110), 24),
		paint.Radial(paint.Pt(50, 170), 70, paint.Pad, paint.Stop{Offset: 0, Color: paint.Hex(0xFFFFFF)}, paint.Stop{Offset: 1, Color: m3Primary}))
	// Fading to transparent over a pattern.
	for i := range 6 {
		l.FillRect(paint.XYWH(130+float32(i)*20, 130, 10, 110), paint.Solid(m3OnSurface))
	}
	l.FillRect(paint.XYWH(130, 130, 116, 50), paint.Linear(paint.Pt(0, 130), paint.Pt(0, 180), paint.Pad,
		paint.Stop{Offset: 0, Color: m3Tertiary}, paint.Stop{Offset: 1, Color: m3Tertiary.WithAlpha(0)}))
	// A gradient in a rotated user space.
	l.PushTransform(paint.Translate(188, 210).Mul(paint.Rotate(math.Pi / 4)))
	l.FillRect(paint.XYWH(-20, -20, 40, 40), paint.Linear(paint.Pt(-20, 0), paint.Pt(20, 0), paint.Pad,
		paint.Stop{Offset: 0, Color: m3PrimaryContainer}, paint.Stop{Offset: 1, Color: m3Primary}))
	l.Pop()
}

// elevation draws Material 3 elevation shadows (levels 1–5) under rr, as
// in the M3 web tokens: a key shadow and an ambient shadow with spread.
func elevation(l *paint.List, rr paint.RRect, level int) {
	type sh struct{ y, blur, spread, a float32 }
	key := [...]sh{{}, {1, 2, 0, 0.3}, {1, 2, 0, 0.3}, {1, 3, 0, 0.3}, {2, 3, 0, 0.3}, {4, 4, 0, 0.3}}
	amb := [...]sh{{}, {1, 3, 1, 0.15}, {2, 6, 2, 0.15}, {4, 8, 3, 0.15}, {6, 10, 4, 0.15}, {8, 12, 6, 0.15}}
	if level <= 0 {
		return
	}
	for _, s := range []sh{amb[level], key[level]} {
		r := rr
		r.Rect = r.Rect.Offset(0, s.y).Inset(-s.spread)
		if !r.Radii.IsZero() {
			r.Radii = paint.Radii{TL: r.Radii.TL + s.spread, TR: r.Radii.TR + s.spread, BR: r.Radii.BR + s.spread, BL: r.Radii.BL + s.spread}
		}
		l.Shadow(r, s.blur, m3Shadow.WithAlpha(s.a))
	}
}

func sceneShadows(l *paint.List) {
	background(l, 256, 256, m3Surface)
	for i := range 5 {
		x := 12 + float32(i%3)*82
		y := 16 + float32(i/3)*90
		rr := paint.RoundRect(paint.XYWH(x, y, 66, 66), 12)
		elevation(l, rr, i+1)
		l.FillRRect(rr, paint.Solid(m3SurfaceContLow))
	}
	// A FAB and a large blurred shadow without a shape on top.
	fab := paint.RoundRect(paint.XYWH(184, 120, 56, 56), 16)
	elevation(l, fab, 3)
	l.FillRRect(fab, paint.Solid(m3PrimaryContainer))
	l.Shadow(paint.RoundRect(paint.XYWH(40, 200, 176, 30), 15), 24, m3Primary.WithAlpha(0.6))
}

func sceneClips(l *paint.List) {
	background(l, 256, 256, m3Surface)
	// Ripple: a circle clipped to a button.
	btn := paint.RoundRect(paint.XYWH(10, 10, 140, 40), 20)
	l.FillRRect(btn, paint.Solid(m3Primary))
	l.PushClipRRect(btn)
	var p paint.Path
	p.Circle(40, 40, 50)
	l.Fill(&p, paint.NonZero, paint.Solid(m3OnPrimary.WithAlpha(0.3)))
	l.Pop()
	// Pixel-aligned rectangle clip and a path clip with a gradient.
	l.PushClipRect(paint.XYWH(170, 10, 40, 40))
	l.FillRRect(paint.RoundRect(paint.XYWH(160, 0, 70, 70), 30), paint.Solid(m3Tertiary))
	l.Pop()
	p.Reset()
	star(&p, 70, 130, 60)
	l.PushClipPath(&p, paint.NonZero)
	l.FillRect(paint.XYWH(0, 60, 140, 140), paint.Linear(paint.Pt(10, 70), paint.Pt(130, 190), paint.Pad,
		paint.Stop{Offset: 0, Color: m3Primary}, paint.Stop{Offset: 1, Color: m3Tertiary}))
	// Nested: a rounded clip inside the star.
	l.PushClipRRect(paint.RoundRect(paint.XYWH(40, 100, 60, 60), 30))
	l.FillRect(paint.XYWH(0, 60, 140, 140), paint.Solid(m3PrimaryContainer.WithAlpha(0.8)))
	l.Pop()
	l.Pop()
	// A rotated clip.
	l.PushTransform(paint.Translate(190, 150).Mul(paint.Rotate(0.4)))
	l.PushClipRRect(paint.RoundRect(paint.XYWH(-40, -30, 80, 60), 10))
	for i := range 8 {
		c := m3Secondary
		if i%2 == 1 {
			c = m3SecondaryCont
		}
		l.FillRect(paint.XYWH(-60+float32(i)*15, -60, 15, 120), paint.Solid(c))
	}
	l.Pop()
	l.Pop()
	// Content entirely outside its clip draws nothing.
	l.PushClipRect(paint.XYWH(0, 240, 10, 10))
	l.FillRect(paint.XYWH(100, 100, 50, 50), paint.Solid(m3OnSurface))
	l.Pop()
}

func sceneLayers(l *paint.List) {
	background(l, 256, 256, m3Surface)
	circles := func(dx float32) {
		var p paint.Path
		p.Circle(dx+50, 60, 35)
		l.Fill(&p, paint.NonZero, paint.Solid(m3Primary))
		p.Reset()
		p.Circle(dx+80, 60, 35)
		l.Fill(&p, paint.NonZero, paint.Solid(m3Tertiary))
	}
	// Without a layer the overlap shows through; with one it does not.
	l.PushTransform(paint.Translate(0, 0))
	l.PushClipRect(paint.XYWH(0, 0, 128, 128))
	l.PushLayer(1)
	circles(0)
	l.Pop()
	l.Pop()
	l.Pop()
	l.PushLayer(0.5)
	circles(120)
	l.Pop()
	// Nested layers with a clip around them.
	l.PushClipRRect(paint.RoundRect(paint.XYWH(20, 120, 216, 120), 24))
	l.FillRect(paint.XYWH(0, 0, 256, 256), paint.Solid(m3SurfaceCont))
	l.PushLayer(0.6)
	l.FillRect(paint.XYWH(40, 140, 100, 80), paint.Solid(m3Secondary))
	l.PushLayer(0.5)
	l.FillRect(paint.XYWH(100, 160, 120, 90), paint.Solid(m3Primary))
	l.Pop()
	l.Pop()
	l.Pop()
}

func sceneTransforms(l *paint.List) {
	background(l, 256, 256, m3Surface)
	for i := range 6 {
		l.PushTransform(paint.Translate(64, 64).Mul(paint.Rotate(float32(i) * math.Pi / 12)))
		l.FillRRect(paint.RoundRect(paint.XYWH(-40, -10, 80, 20), 10), paint.Solid(m3Primary.WithAlpha(0.35)))
		l.Pop()
	}
	// Skew.
	l.PushTransform(paint.Affine{A: 1, B: 0, C: 0.5, D: 1, E: 140, F: 30})
	l.FillRRect(paint.RoundRect(paint.XYWH(0, 0, 60, 60), 12), paint.Solid(m3Tertiary))
	l.Pop()
	// Non-uniform scale stretches strokes.
	l.PushTransform(paint.Translate(70, 190).Mul(paint.Scale(3, 1)))
	var p paint.Path
	p.Circle(0, 0, 20)
	l.Stroke(&p, paint.Stroke{Width: 4}, paint.Solid(m3Secondary))
	l.Pop()
	// A rotated shadow under a rotated card.
	l.PushTransform(paint.Translate(190, 180).Mul(paint.Rotate(-0.3)))
	rr := paint.RoundRect(paint.XYWH(-35, -25, 70, 50), 10)
	elevation(l, rr, 3)
	l.FillRRect(rr, paint.Solid(m3SurfaceContLow))
	l.Pop()
}

// testImage is a 4×4 checkerboard with a translucent column.
func testImage() *paint.Image {
	img := image.NewNRGBA(image.Rect(0, 0, 4, 4))
	for y := range 4 {
		for x := range 4 {
			c := color.NRGBA{0x67, 0x50, 0xA4, 255}
			if (x+y)%2 == 1 {
				c = color.NRGBA{0xFF, 0xD8, 0xE4, 255}
			}
			if x == 3 {
				c.A = 128
			}
			img.Set(x, y, c)
		}
	}
	return paint.NewImage(img)
}

func sceneImages(l *paint.List) {
	background(l, 256, 256, m3Surface)
	img := testImage()
	l.DrawImage(img, paint.XYWH(10, 10, 110, 110), paint.Nearest)
	l.DrawImage(img, paint.XYWH(136, 10, 110, 110), paint.Bilinear)
	// Rounded avatar: an image through a circle clip; a rotated image.
	var p paint.Path
	p.Circle(65, 190, 50)
	l.PushClipPath(&p, paint.NonZero)
	l.DrawImage(img, paint.XYWH(15, 140, 100, 100), paint.Bilinear)
	l.Pop()
	l.PushTransform(paint.Translate(190, 190).Mul(paint.Rotate(0.5)))
	l.FillRRect(paint.RoundRect(paint.XYWH(-40, -40, 80, 80), 16), paint.ImageBrush(img, paint.XYWH(-40, -40, 80, 80), paint.Nearest))
	l.Pop()
}

// sceneM3 is a phone-sized screen: top app bar, cards, chips, a switch, a
// slider, a progress ring, a FAB and a navigation bar — without text.
func sceneM3(l *paint.List) {
	const w, h = 360, 640
	background(l, w, h, m3Surface)
	// Top app bar with a menu icon and an avatar.
	l.FillRect(paint.XYWH(0, 0, w, 64), paint.Solid(m3SurfaceCont))
	for i := range 3 {
		l.FillRRect(paint.RoundRect(paint.XYWH(16, 22+float32(i)*7, 18, 2), 1), paint.Solid(m3OnSurfaceVar))
	}
	var p paint.Path
	p.Circle(w-36, 32, 16)
	l.Fill(&p, paint.NonZero, paint.Solid(m3Tertiary))
	l.FillRRect(paint.RoundRect(paint.XYWH(56, 24, 120, 16), 4), paint.Solid(m3OnSurface.WithAlpha(0.12)))
	// Chips.
	x := float32(16)
	for i, cw := range []float32{72, 96, 64} {
		rr := paint.RoundRect(paint.XYWH(x, 80, cw, 32), 8)
		if i == 0 {
			l.FillRRect(rr, paint.Solid(m3SecondaryCont))
		} else {
			l.StrokeRRect(paint.RoundRect(rr.Rect.Inset(0.5), 7.5), paint.Stroke{Width: 1}, paint.Solid(m3Outline))
		}
		x += cw + 8
	}
	// Elevated cards with a media area and buttons.
	for i := range 2 {
		y := 128 + float32(i)*196
		card := paint.RoundRect(paint.XYWH(16, y, w-32, 180), 12)
		elevation(l, card, 1)
		l.FillRRect(card, paint.Solid(m3SurfaceContLow))
		l.PushClipRRect(card)
		l.FillRect(paint.XYWH(16, y, w-32, 96), paint.Linear(paint.Pt(16, y), paint.Pt(w-16, y+96), paint.Pad,
			paint.Stop{Offset: 0, Color: m3PrimaryContainer}, paint.Stop{Offset: 1, Color: paint.Hex(0xFFD8E4)}))
		l.Pop()
		l.FillRRect(paint.RoundRect(paint.XYWH(32, y+108, 160, 14), 4), paint.Solid(m3OnSurface.WithAlpha(0.2)))
		l.FillRRect(paint.RoundRect(paint.XYWH(32, y+128, 220, 10), 4), paint.Solid(m3OnSurfaceVar.WithAlpha(0.2)))
		btn := paint.RoundRect(paint.XYWH(w-124, y+136, 92, 32), 16)
		l.FillRRect(btn, paint.Solid(m3Primary))
		if i == 1 {
			// Pressed: state layer and a ripple.
			l.PushClipRRect(btn)
			l.FillRRect(btn, paint.Solid(m3OnPrimary.WithAlpha(0.1)))
			p.Reset()
			p.Circle(w-90, y+150, 30)
			l.Fill(&p, paint.NonZero, paint.Solid(m3OnPrimary.WithAlpha(0.12)))
			l.Pop()
		}
	}
	// Switch, slider and a progress ring.
	y := float32(528)
	l.FillRRect(paint.RoundRect(paint.XYWH(16, y, 52, 32), 16), paint.Solid(m3Primary))
	p.Reset()
	p.Circle(52, y+16, 12)
	l.Fill(&p, paint.NonZero, paint.Solid(m3OnPrimary))
	l.FillRRect(paint.RoundRect(paint.XYWH(84, y+14, 100, 4), 2), paint.Solid(m3Primary))
	l.FillRRect(paint.RoundRect(paint.XYWH(188, y+14, 40, 4), 2), paint.Solid(m3SecondaryCont))
	l.FillRRect(paint.RoundRect(paint.XYWH(184, y, 4, 32), 2), paint.Solid(m3Primary))
	p.Reset()
	p.Arc(256, y+16, 14, -math.Pi/2, 1.4*math.Pi)
	l.Stroke(&p, paint.Stroke{Width: 4, Cap: paint.RoundCap}, paint.Solid(m3Primary))
	// FAB over the content and a navigation bar.
	fab := paint.RoundRect(paint.XYWH(w-72, h-152, 56, 56), 16)
	elevation(l, fab, 3)
	l.FillRRect(fab, paint.Solid(m3PrimaryContainer))
	l.FillRRect(paint.RoundRect(paint.XYWH(w-51, h-133, 14, 18), 2), paint.Solid(paint.Hex(0x21005D)))
	l.FillRect(paint.XYWH(0, h-80, w, 80), paint.Solid(m3SurfaceCont))
	for i := range 4 {
		cx := 45 + float32(i)*90
		if i == 0 {
			l.FillRRect(paint.RoundRect(paint.XYWH(cx-32, h-68, 64, 32), 16), paint.Solid(m3SecondaryCont))
		}
		p.Reset()
		p.Circle(cx, h-52, 9)
		l.Stroke(&p, paint.Stroke{Width: 2}, paint.Solid(m3OnSurfaceVar))
		l.FillRRect(paint.RoundRect(paint.XYWH(cx-16, h-28, 32, 8), 4), paint.Solid(m3OnSurfaceVar.WithAlpha(0.3)))
	}
	l.StrokeRRect(paint.RoundRect(paint.XYWH(0.5, 64.5, w-1, 0), 0), paint.Stroke{Width: 1}, paint.Solid(m3OutlineVar))
}
