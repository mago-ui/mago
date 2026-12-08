package raster

import (
	"image"
	"sync"

	"golang.org/x/image/font"
	"golang.org/x/image/font/opentype"
	"golang.org/x/image/math/fixed"
)

// Font draws text from a glyph mask cache. Shaping is spike 1.4's job; here
// only the cost of putting cached glyphs on screen matters.
type Font struct {
	face   font.Face
	mu     sync.RWMutex
	glyphs map[rune]*glyph
	Ascent int
}

type glyph struct {
	mask    *image.Alpha
	off     image.Point // mask origin relative to the pen on the baseline
	advance int
}

// NewFont makes a face of sizePx pixels from TrueType/OpenType data.
func NewFont(data []byte, sizePx float64) (*Font, error) {
	f, err := opentype.Parse(data)
	if err != nil {
		return nil, err
	}
	face, err := opentype.NewFace(f, &opentype.FaceOptions{Size: sizePx, DPI: 72, Hinting: font.HintingNone})
	if err != nil {
		return nil, err
	}
	return &Font{face: face, glyphs: map[rune]*glyph{}, Ascent: face.Metrics().Ascent.Round()}, nil
}

func (f *Font) glyph(r rune) *glyph {
	f.mu.RLock()
	g := f.glyphs[r]
	f.mu.RUnlock()
	if g != nil {
		return g
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	if g = f.glyphs[r]; g != nil {
		return g
	}
	dr, mask, mp, adv, ok := f.face.Glyph(fixed.Point26_6{}, r)
	g = &glyph{advance: adv.Round()}
	if ok && !dr.Empty() {
		// The face reuses its mask buffer: copy it.
		a := image.NewAlpha(image.Rect(0, 0, dr.Dx(), dr.Dy()))
		for y := range dr.Dy() {
			for x := range dr.Dx() {
				_, _, _, al := mask.At(mp.X+x, mp.Y+y).RGBA()
				a.Pix[y*a.Stride+x] = uint8(al >> 8)
			}
		}
		g.mask, g.off = a, dr.Min
	}
	f.glyphs[r] = g
	return g
}

// Width returns the advance of s in pixels.
func (f *Font) Width(s string) int {
	w := 0
	for _, r := range s {
		w += f.glyph(r).advance
	}
	return w
}

// Draw paints s with its baseline at y.
func (f *Font) Draw(c *Canvas, x, y int, s string, col Color) {
	for _, r := range s {
		g := f.glyph(r)
		if g.mask != nil {
			c.Mask(g.mask, x+g.off.X, y+g.off.Y, col)
		}
		x += g.advance
	}
}
