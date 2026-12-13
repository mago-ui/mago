package paint

// Color is a non-premultiplied sRGB color packed as 0xAARRGGBB.
type Color uint32

// RGB returns an opaque color.
func RGB(r, g, b uint8) Color { return RGBA(r, g, b, 255) }

// RGBA returns a color with straight (non-premultiplied) alpha.
func RGBA(r, g, b, a uint8) Color {
	return Color(uint32(a)<<24 | uint32(r)<<16 | uint32(g)<<8 | uint32(b))
}

// Hex returns an opaque color from 0xRRGGBB.
func Hex(rgb uint32) Color { return Color(0xFF000000 | rgb&0xFFFFFF) }

// A returns the alpha channel.
func (c Color) A() uint8 { return uint8(c >> 24) }

// R returns the red channel.
func (c Color) R() uint8 { return uint8(c >> 16) }

// G returns the green channel.
func (c Color) G() uint8 { return uint8(c >> 8) }

// B returns the blue channel.
func (c Color) B() uint8 { return uint8(c) }

// WithAlpha returns c with its alpha multiplied by a in [0, 1]. Material
// state layers are written this way: OnSurface.WithAlpha(0.08).
func (c Color) WithAlpha(a float32) Color {
	a = min(max(a, 0), 1)
	na := uint32(float32(c.A())*a + 0.5)
	return Color(na<<24 | uint32(c)&0xFFFFFF)
}

// Premul returns c premultiplied by its alpha, packed 0xAARRGGBB.
func (c Color) Premul() uint32 {
	a := uint32(c.A())
	switch a {
	case 255:
		return uint32(c)
	case 0:
		return 0
	}
	return a<<24 | mul255(uint32(c.R()), a)<<16 | mul255(uint32(c.G()), a)<<8 | mul255(uint32(c.B()), a)
}

// mul255 returns round(x*y/255) for x, y in 0..255.
func mul255(x, y uint32) uint32 {
	t := x*y + 128
	return (t + t>>8) >> 8
}
