package mcu

import (
	"math"
	"testing"
)

// Tests from hct/hct_test.ts.

func near(t *testing.T, name string, got, want float64, digits int) {
	t.Helper()
	// Jasmine's toBeCloseTo: |got-want| < 10^-digits / 2.
	if math.Abs(got-want) >= math.Pow(10, -float64(digits))/2 {
		t.Errorf("%s = %.6f, want %.6f", name, got, want)
	}
}

const (
	red   = 0xffff0000
	green = 0xff00ff00
	blue  = 0xff0000ff
	white = 0xffffffff
	black = 0xff000000
)

func TestCam16(t *testing.T) {
	for _, c := range []struct {
		argb                 uint32
		hue, chroma, j, m, s float64
		q                    float64
	}{
		{red, 27.408, 113.358, 46.445, 89.494, 91.890, 105.989},
		{green, 142.140, 108.410, 79.332, 85.588, 78.605, 138.520},
		{blue, 282.788, 87.231, 25.466, 68.867, 93.675, 78.481},
		{white, 209.492, 2.869, 100.0, 2.265, 12.068, 155.521},
		{black, 0, 0, 0, 0, 0, 0},
	} {
		cam := cam16FromInt(c.argb)
		near(t, "hue", cam.hue, c.hue, 3)
		near(t, "chroma", cam.chroma, c.chroma, 3)
		near(t, "j", cam.j, c.j, 3)
		near(t, "m", cam.m, c.m, 3)
		near(t, "s", cam.s, c.s, 3)
		near(t, "q", cam.q, c.q, 3)
		if c.argb != black && c.argb != white {
			if got := cam.toInt(); got != c.argb {
				t.Errorf("round trip of %08x: %08x", c.argb, got)
			}
		}
	}
}

func TestHct(t *testing.T) {
	h := HctFromInt(green)
	near(t, "green hue", h.Hue(), 142.139, 2)
	near(t, "green chroma", h.Chroma(), 108.410, 2)
	near(t, "green tone", h.Tone(), 87.737, 2)
	h = HctFromInt(blue)
	near(t, "blue hue", h.Hue(), 282.788, 2)
	near(t, "blue chroma", h.Chroma(), 87.230, 2)
	near(t, "blue tone", h.Tone(), 32.302, 2)
	h = HctFrom(282.788, 87.230, 90)
	near(t, "blue 90 hue", h.Hue(), 282.239, 2)
	near(t, "blue 90 chroma", h.Chroma(), 19.144, 2)
	near(t, "blue 90 tone", h.Tone(), 90.035, 2)
}

func TestViewingConditions(t *testing.T) {
	vc := defaultViewingConditions
	for _, c := range []struct {
		name      string
		got, want float64
	}{
		{"n", vc.n, 0.184}, {"aw", vc.aw, 29.981}, {"nbb", vc.nbb, 1.017}, {"ncb", vc.ncb, 1.017},
		{"c", vc.c, 0.69}, {"nc", vc.nc, 1.0}, {"rgbD0", vc.rgbD[0], 1.021}, {"rgbD1", vc.rgbD[1], 0.986},
		{"rgbD2", vc.rgbD[2], 0.934}, {"fl", vc.fl, 0.388}, {"fLRoot", vc.fLRoot, 0.789}, {"z", vc.z, 1.909},
	} {
		near(t, c.name, c.got, c.want, 3)
	}
}

func onBoundary(argb uint32) bool {
	for _, c := range []int{redFromArgb(argb), greenFromArgb(argb), blueFromArgb(argb)} {
		if c == 0 || c == 255 {
			return true
		}
	}
	return false
}

func TestSolver(t *testing.T) {
	for hue := 15.0; hue < 360; hue += 30 {
		for chroma := 0.0; chroma <= 100; chroma += 10 {
			for tone := 20.0; tone <= 80; tone += 10 {
				h := HctFrom(hue, chroma, tone)
				if chroma > 0 && math.Abs(h.Hue()-hue) > 4 {
					t.Errorf("HCT(%g, %g, %g): hue %g", hue, chroma, tone, h.Hue())
				}
				if h.Chroma() < 0 || h.Chroma() > chroma+2.5 {
					t.Errorf("HCT(%g, %g, %g): chroma %g", hue, chroma, tone, h.Chroma())
				}
				if h.Chroma() < chroma-2.5 && !onBoundary(h.ToInt()) {
					t.Errorf("HCT(%g, %g, %g): chroma %g inside the gamut", hue, chroma, tone, h.Chroma())
				}
				if math.Abs(h.Tone()-tone) > 0.5 {
					t.Errorf("HCT(%g, %g, %g): tone %g", hue, chroma, tone, h.Tone())
				}
			}
		}
	}
}
