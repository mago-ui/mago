package paint

// GlyphID is a glyph index in a font.
type GlyphID uint32

// Glyph is a glyph placed with its origin, on the baseline, at (X, Y) in
// user space.
type Glyph struct {
	ID   GlyphID
	X, Y float32
}

// Font supplies glyph shapes to backends; the text package implements it.
// Sizes are in pixels per em and coordinates are relative to the glyph
// origin with y pointing down.
//
// Backends rasterize a glyph once per device size and subpixel position
// and cache it by Font, so a Font must be comparable (a pointer) and must
// always return the same shapes for the same arguments. Its methods may be
// called from several goroutines at once.
type Font interface {
	// GlyphBounds returns a box containing the glyph's ink.
	GlyphBounds(id GlyphID, size float32) Rect
	// GlyphPath appends the glyph outline to p and reports true, or
	// reports false for a color glyph.
	GlyphPath(id GlyphID, size float32, p *Path) bool
	// GlyphImage renders a color glyph (emoji) and returns it with the
	// rectangle it covers; ok is false for an outline glyph.
	GlyphImage(id GlyphID, size float32) (img *Image, dst Rect, ok bool)
}

// DrawGlyphs draws glyphs of f at size pixels per em. Outline glyphs are
// filled with b; color glyphs draw their own colors, as emoji do in
// browsers. glyphs is copied.
func (l *List) DrawGlyphs(f Font, size float32, glyphs []Glyph, b Brush) {
	if f == nil || len(glyphs) == 0 || !(size > 0) {
		return
	}
	box := Rect{X0: 1, Y0: 1} // empty
	for _, g := range glyphs {
		r := f.GlyphBounds(g.ID, size)
		if r.Empty() {
			continue
		}
		box = box.Union(r.Offset(g.X, g.Y))
	}
	if box.Empty() {
		return
	}
	if !visible(b) {
		// Color glyphs still show: draw with a transparent brush.
		b = Solid(0)
	}
	n := len(l.glyphs)
	l.glyphs = append(l.glyphs, glyphs...)
	op := Op{Kind: OpGlyphs, Font: f, Size: size, Glyphs: l.glyphs[n:len(l.glyphs):len(l.glyphs)], Brush: b}
	l.drawAlways(op, box, 0)
}
