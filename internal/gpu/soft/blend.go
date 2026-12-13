package soft

import "encoding/binary"

// Premultiplied 0xAARRGGBB arithmetic, two channels per multiply.

// scale multiplies all four channels of s by k/256, k in 0..256.
func scale(s, k uint32) uint32 {
	if k >= 256 {
		return s
	}
	return (((s & 0x00ff00ff) * k >> 8) & 0x00ff00ff) | ((((s >> 8) & 0x00ff00ff) * k) & 0xff00ff00)
}

// over composites s over d.
func over(d, s uint32) uint32 {
	ia := 255 - s>>24
	if ia == 0 {
		return s
	}
	return s + scale(d, ia+ia>>7)
}

// k256 maps coverage 0..255 to a scale factor 0..256.
func k256(c uint8) uint32 { k := uint32(c); return k + k>>7 }

// mul8 returns round(a*b/255).
func mul8(a, b uint8) uint8 {
	t := uint32(a)*uint32(b) + 128
	return uint8((t + t>>8) >> 8)
}

// toCov quantizes coverage in [0, 1].
func toCov(v float32) uint8 {
	switch {
	case v <= 0:
		return 0
	case v >= 1:
		return 255
	}
	return uint8(v*255 + 0.5)
}

func fill32(row []uint32, v uint32) {
	if len(row) == 0 {
		return
	}
	row[0] = v
	for n := 1; n < len(row); n *= 2 {
		copy(row[n:], row[:n])
	}
}

func fill8(row []uint8, v uint8) {
	if len(row) == 0 {
		return
	}
	row[0] = v
	for n := 1; n < len(row); n *= 2 {
		copy(row[n:], row[:n])
	}
}

// applyMask multiplies cov by m and reports whether anything is left.
func applyMask(cov, m []uint8) bool {
	left := false
	for i, c := range cov {
		if c == 0 {
			continue
		}
		switch a := m[i]; a {
		case 255:
		case 0:
			cov[i] = 0
			continue
		default:
			cov[i] = mul8(c, a)
		}
		left = left || cov[i] != 0
	}
	return left
}

// blendSolid blends color s through coverage.
func blendSolid(dst []uint32, cov []uint8, s uint32) {
	dst = dst[:len(cov)]
	opaque := s>>24 == 255
	for i := 0; i < len(cov); i++ {
		c := cov[i]
		if c == 0 {
			i = skipZeros(cov, i) - 1
			continue
		}
		if c == 255 {
			if opaque {
				// Fill the whole run of full coverage at once.
				j := i + 1
				for j < len(cov) && cov[j] == 255 {
					j++
				}
				fill32(dst[i:j], s)
				i = j - 1
				continue
			}
			dst[i] = over(dst[i], s)
			continue
		}
		dst[i] = over(dst[i], scale(s, k256(c)))
	}
}

// skipZeros returns the first index from i on whose coverage is not
// zero, checking eight bytes at a time.
func skipZeros(cov []uint8, i int) int {
	for i+8 <= len(cov) && binary.LittleEndian.Uint64(cov[i:]) == 0 {
		i += 8
	}
	for i < len(cov) && cov[i] == 0 {
		i++
	}
	return i
}

// blendColors blends per-pixel colors through coverage.
func blendColors(dst []uint32, cov []uint8, src []uint32) {
	dst, src = dst[:len(cov)], src[:len(cov)]
	for i, c := range cov {
		switch c {
		case 0:
		case 255:
			dst[i] = over(dst[i], src[i])
		default:
			dst[i] = over(dst[i], scale(src[i], k256(c)))
		}
	}
}

// blendLayer blends a layer row with opacity k (0..256) through coverage.
func blendLayer(dst []uint32, cov []uint8, src []uint32, k uint32) {
	dst, src = dst[:len(cov)], src[:len(cov)]
	for i, c := range cov {
		if c == 0 || src[i] == 0 {
			continue
		}
		dst[i] = over(dst[i], scale(src[i], k*k256(c)>>8))
	}
}
