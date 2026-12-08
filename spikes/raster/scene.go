package raster

import (
	"fmt"
	"image"
	"math"
	"sync"

	"golang.org/x/image/font/gofont/gomedium"
	"golang.org/x/image/font/gofont/goregular"
)

// M3 baseline light scheme.
var (
	cPrimary       = Hex(0x6750A4)
	cOnPrimary     = Hex(0xFFFFFF)
	cPrimaryC      = Hex(0xEADDFF)
	cOnPrimaryC    = Hex(0x21005D)
	cSecondaryC    = Hex(0xE8DEF8)
	cSurface       = Hex(0xFEF7FF)
	cSurfaceLow    = Hex(0xF7F2FA)
	cSurfaceC      = Hex(0xF3EDF7)
	cOnSurface     = Hex(0x1D1B20)
	cOnSurfaceV    = Hex(0x49454F)
	cOutlineV      = Hex(0xCAC4D0)
	cShadowKey     = Color(0xFF000000).Alpha(0.22)
	cShadowAmbient = Color(0xFF000000).Alpha(0.10)
)

// item is one retained draw call with fixed pixel bounds.
type item struct {
	bounds image.Rectangle
	anim   bool
	draw   func(c *Canvas, t float64)
}

// Scene is a retained M3-style screen: top app bar, navigation rail, a grid
// of cards, and three animations (extended FAB press, circular and linear
// progress). Times are in seconds.
type Scene struct {
	W, H  int
	Scale float64
	Cards int
	items []item
}

// NewScene lays out a w×h pixel screen at the given device scale.
func NewScene(w, h int, scale float64) (*Scene, error) {
	s := &Scene{W: w, H: h, Scale: scale}
	dp := func(v float64) float64 { return v * scale }
	font := func(data []byte, sp float64) (*Font, error) { return NewFont(data, dp(sp)) }
	title, err := font(goregular.TTF, 22)
	if err != nil {
		return nil, err
	}
	medium, _ := font(gomedium.TTF, 16)
	body, _ := font(goregular.TTF, 14)
	label, _ := font(gomedium.TTF, 14)
	small, _ := font(gomedium.TTF, 12)

	full := image.Rect(0, 0, w, h)
	s.add(full, false, func(c *Canvas, _ float64) { c.FillRect(full, cSurface) })

	// Navigation rail.
	rail := R(0, 0, dp(80), float64(h))
	s.add(rail.Pixels(), false, func(c *Canvas, _ float64) { c.FillRect(rail.Pixels(), cSurfaceLow) })
	icons := []func(cx, cy, r float64) *Path{homeIcon, starIcon, heartIcon, gearIcon}
	names := []string{"Главная", "Избранное", "Любимое", "Настройки"}
	for i, mk := range icons {
		cx, cy := dp(40), dp(100+float64(i)*76)
		pill := R(cx-dp(28), cy-dp(16), dp(56), dp(32))
		icon := mk(cx, cy, dp(11))
		name := names[i]
		selected := i == 0
		s.add(R(0, cy-dp(20), dp(80), dp(62)).Pixels(), false, func(c *Canvas, _ float64) {
			if selected {
				c.RoundRect(pill, dp(16), cSecondaryC)
			}
			c.FillPath(icon, cOnSurfaceV)
			lw := small.Width(name)
			small.Draw(c, int(cx)-lw/2, int(cy+dp(34)), name, cOnSurface)
		})
	}

	// Top app bar with a circular progress indicator.
	bar := R(dp(80), 0, float64(w)-dp(80), dp(64))
	s.add(bar.Pixels(), false, func(c *Canvas, _ float64) {
		c.FillRect(bar.Pixels(), cSurfaceC)
		title.Draw(c, int(bar.X0+dp(16)), int(dp(40)), "Mago — программный рендер на чистом Go", cOnSurface)
	})
	spin := R(float64(w)-dp(64), dp(8), dp(48), dp(48))
	s.add(spin.Pixels(), true, func(c *Canvas, t float64) {
		c.FillRect(spin.Pixels(), cSurfaceC)
		cx, cy, r := (spin.X0+spin.X1)/2, (spin.Y0+spin.Y1)/2, dp(16)
		rot := t * 2 * math.Pi / 1.4
		sweep := 2 * math.Pi * (0.08 + 0.62*(0.5-0.5*math.Cos(2*math.Pi*t/1.6)))
		c.FillPath(arc(cx, cy, r, dp(4), rot, rot+sweep), cPrimary)
	})

	// Linear progress under the bar.
	track := R(bar.X0, bar.Y1, bar.X1-bar.X0, dp(4))
	s.add(track.Pixels(), true, func(c *Canvas, t float64) {
		c.FillRect(track.Pixels(), cSecondaryC)
		tw := track.X1 - track.X0
		seg := tw * 0.3
		x := track.X0 - seg + math.Mod(t/2, 1)*(tw+seg)
		ind := Rect{max(x, track.X0), track.Y0, min(x+seg, track.X1), track.Y1}
		if ind.X1 > ind.X0 {
			c.RoundRect(ind, dp(2), cPrimary)
		}
	})

	// Card grid.
	left, top := dp(80+24), dp(64+28)
	cw, ch, gap := dp(280), dp(176), dp(16)
	cols := max(1, int((float64(w)-left-dp(24)+gap)/(cw+gap)))
	rows := max(1, int((float64(h)-top-dp(24)+gap)/(ch+gap)))
	for r := range rows {
		for col := range cols {
			n := r*cols + col + 1
			card := R(left+float64(col)*(cw+gap), top+float64(r)*(ch+gap), cw, ch)
			s.addCard(card, n, dp, medium, body, label)
			s.Cards++
		}
	}

	// Extended FAB that is pressed every 1.6 s.
	fabLabel := "Новая задача"
	fw := dp(16+24+12+16) + float64(label.Width(fabLabel))
	fab := R(float64(w)-dp(24)-fw, float64(h)-dp(24)-dp(56), fw, dp(56))
	plus := plusIcon(fab.X0+dp(16+12), (fab.Y0+fab.Y1)/2, dp(9), dp(2))
	s.add(fab.Inset(-dp(20)).Pixels(), true, func(c *Canvas, t float64) {
		p := math.Mod(t, 1.6)
		elev := 6.0
		switch {
		case p < 0.15:
			elev += 4 * p / 0.15
		case p < 0.6:
			elev += 4
		case p < 0.8:
			elev += 4 * (0.8 - p) / 0.2
		}
		c.ShadowUnder(fab.Offset(0, dp(elev*0.5)), dp(16), dp(elev), cShadowKey, fab, dp(16))
		c.ShadowUnder(fab, dp(16), dp(2), cShadowAmbient, fab, dp(16))
		c.RoundRect(fab, dp(16), cPrimaryC)
		if p < 0.9 {
			grow := 1 - math.Pow(1-min(p/0.45, 1), 3)
			alpha := 0.16
			if p > 0.6 {
				alpha *= (0.9 - p) / 0.3
			}
			cx, cy := fab.X0+fw*0.35, (fab.Y0+fab.Y1)/2
			c.Ripple(fab, dp(16), cx, cy, grow*fw, cOnPrimaryC.Alpha(alpha))
		}
		c.FillPath(plus, cOnPrimaryC)
		label.Draw(c, int(fab.X0+dp(16+24+12)), int((fab.Y0+fab.Y1)/2+dp(5)), fabLabel, cOnPrimaryC)
	})
	return s, nil
}

func (s *Scene) add(b image.Rectangle, anim bool, f func(c *Canvas, t float64)) {
	s.items = append(s.items, item{bounds: b, anim: anim, draw: f})
}

func (s *Scene) addCard(card Rect, n int, dp func(float64) float64, medium, body, label *Font) {
	title := fmt.Sprintf("Карточка %d", n)
	lines := []string{"Скругления, тени, текст и иконки", "без GPU и без cgo, только Go."}
	chips := []string{"Растр", "Тени"}
	s.add(card.Inset(-dp(8)).Pixels(), false, func(c *Canvas, _ float64) {
		c.ShadowUnder(card.Offset(0, dp(1)), dp(12), dp(3), cShadowKey, card, dp(12))
		c.ShadowUnder(card, dp(12), dp(1), cShadowAmbient, card, dp(12))
		c.RoundRect(card, dp(12), cSurfaceLow)
		x := int(card.X0 + dp(16))
		medium.Draw(c, x, int(card.Y0+dp(32)), title, cOnSurface)
		for i, l := range lines {
			body.Draw(c, x, int(card.Y0+dp(58+float64(i)*20)), l, cOnSurfaceV)
		}
		cx := card.X0 + dp(16)
		for _, ch := range chips {
			w := dp(24) + float64(body.Width(ch))
			chip := R(cx, card.Y0+dp(104), w, dp(32))
			c.RoundRect(chip, dp(8), cOutlineV)
			c.RoundRect(chip.Inset(max(1, dp(1))), dp(7), cSurfaceLow)
			body.Draw(c, int(cx+dp(12)), int(chip.Y0+dp(21)), ch, cOnSurfaceV)
			cx += w + dp(8)
		}
		bw := float64(label.Width("Открыть"))
		btn := R(card.X1-dp(16)-bw-dp(24), card.Y1-dp(48), bw+dp(24), dp(36))
		c.RoundRect(btn, dp(18), cPrimary)
		label.Draw(c, int(btn.X0+dp(12)), int(btn.Y0+dp(23)), "Открыть", cOnPrimary)
	})
}

// Damage returns the rectangles that change between frames.
func (s *Scene) Damage() []image.Rectangle {
	var d []image.Rectangle
	for _, it := range s.items {
		if it.anim {
			d = append(d, it.bounds.Intersect(image.Rect(0, 0, s.W, s.H)))
		}
	}
	return d
}

// Draw paints every item that intersects c.Clip.
func (s *Scene) Draw(c *Canvas, t float64) {
	for _, it := range s.items {
		if it.bounds.Overlaps(c.Clip) {
			// Clipping to the item's own bounds keeps damage redraws exact
			// even if an item paints a pixel outside what it declared.
			it.draw(c.WithClip(it.bounds), t)
		}
	}
}

// RenderFull redraws the whole frame using workers goroutines on horizontal
// bands.
func (s *Scene) RenderFull(c *Canvas, t float64, workers int) {
	if workers <= 1 {
		s.Draw(c.WithClip(image.Rect(0, 0, s.W, s.H)), t)
		return
	}
	bands := workers * 4 // more bands than workers evens out uneven rows
	var wg sync.WaitGroup
	next := make(chan int, bands)
	for i := range bands {
		next <- i
	}
	close(next)
	for range workers {
		wg.Go(func() {
			for i := range next {
				y0, y1 := s.H*i/bands, s.H*(i+1)/bands
				s.Draw(c.WithClip(image.Rect(0, y0, s.W, y1)), t)
			}
		})
	}
	wg.Wait()
}

// RenderDamage redraws only the animated regions and returns them.
func (s *Scene) RenderDamage(c *Canvas, t float64) []image.Rectangle {
	d := s.Damage()
	for _, r := range d {
		s.Draw(c.WithClip(r), t)
	}
	return d
}

// Icons, drawn as paths centered at (cx, cy) with radius r.

func homeIcon(cx, cy, r float64) *Path {
	p := NewPath().MoveTo(cx, cy-r).LineTo(cx+r, cy-r*0.1).LineTo(cx+r*0.75, cy-r*0.1).
		LineTo(cx+r*0.75, cy+r).LineTo(cx+r*0.2, cy+r).LineTo(cx+r*0.2, cy+r*0.35).
		LineTo(cx-r*0.2, cy+r*0.35).LineTo(cx-r*0.2, cy+r).LineTo(cx-r*0.75, cy+r).
		LineTo(cx-r*0.75, cy-r*0.1).LineTo(cx-r, cy-r*0.1).Close()
	return p
}

func starIcon(cx, cy, r float64) *Path {
	p := NewPath()
	for i := range 10 {
		a := -math.Pi/2 + float64(i)*math.Pi/5
		rr := r
		if i%2 == 1 {
			rr = r * 0.45
		}
		x, y := cx+rr*math.Cos(a), cy+rr*math.Sin(a)
		if i == 0 {
			p.MoveTo(x, y)
		} else {
			p.LineTo(x, y)
		}
	}
	return p.Close()
}

func heartIcon(cx, cy, r float64) *Path {
	return NewPath().MoveTo(cx, cy+r*0.9).
		CubeTo(cx-r*1.4, cy-r*0.1, cx-r*0.7, cy-r*1.2, cx, cy-r*0.45).
		CubeTo(cx+r*0.7, cy-r*1.2, cx+r*1.4, cy-r*0.1, cx, cy+r*0.9).Close()
}

func gearIcon(cx, cy, r float64) *Path {
	p := NewPath()
	const teeth = 8
	for i := range teeth * 4 {
		a := float64(i) * 2 * math.Pi / (teeth * 4)
		rr := r * 0.78
		if i%4 == 1 || i%4 == 2 {
			rr = r
		}
		x, y := cx+rr*math.Cos(a), cy+rr*math.Sin(a)
		if i == 0 {
			p.MoveTo(x, y)
		} else {
			p.LineTo(x, y)
		}
	}
	p.Close()
	return p.Circle(cx, cy, r*0.35, true).Close()
}

func plusIcon(cx, cy, r, w float64) *Path {
	h := w / 2
	return NewPath().MoveTo(cx-h, cy-r).LineTo(cx+h, cy-r).LineTo(cx+h, cy-h).LineTo(cx+r, cy-h).
		LineTo(cx+r, cy+h).LineTo(cx+h, cy+h).LineTo(cx+h, cy+r).LineTo(cx-h, cy+r).
		LineTo(cx-h, cy+h).LineTo(cx-r, cy+h).LineTo(cx-r, cy-h).LineTo(cx-h, cy-h).Close()
}

// arc is a stroked arc of width w from angle a0 to a1.
func arc(cx, cy, r, w, a0, a1 float64) *Path {
	p := NewPath()
	p.Arc(cx, cy, r+w/2, a0, a1, false, true)
	p.Arc(cx, cy, r-w/2, a0, a1, true, false)
	return p.Close()
}

// RenderRects redraws the given regions at time t: whole-frame regions use
// workers goroutines, small ones are drawn in turn.
func (s *Scene) RenderRects(c *Canvas, t float64, rects []image.Rectangle, workers int) {
	frame := image.Rect(0, 0, s.W, s.H)
	for _, r := range rects {
		if r.Intersect(frame) == frame {
			s.RenderFull(c, t, workers)
			return
		}
	}
	for _, r := range rects {
		s.Draw(c.WithClip(r), t)
	}
}
