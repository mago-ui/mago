package mcu

import "math"

// Colors are ARGB uint32 values, as in the original.

// math_utils.ts

func signum(x float64) float64 {
	switch {
	case x < 0:
		return -1
	case x == 0:
		return 0
	}
	return 1
}

func lerp(start, stop, amount float64) float64 { return (1-amount)*start + amount*stop }

func clampInt(lo, hi, x int) int { return min(max(x, lo), hi) }

func clampDouble(lo, hi, x float64) float64 { return min(max(x, lo), hi) }

func sanitizeDegreesInt(d int) int {
	d %= 360
	if d < 0 {
		d += 360
	}
	return d
}

func sanitizeDegreesDouble(d float64) float64 {
	d = math.Mod(d, 360)
	if d < 0 {
		d += 360
	}
	return d
}

func matrixMultiply(row [3]float64, m [3][3]float64) [3]float64 {
	return [3]float64{
		row[0]*m[0][0] + row[1]*m[0][1] + row[2]*m[0][2],
		row[0]*m[1][0] + row[1]*m[1][1] + row[2]*m[1][2],
		row[0]*m[2][0] + row[1]*m[2][1] + row[2]*m[2][2],
	}
}

// jsRound rounds as JavaScript's Math.round: halves toward +Inf.
func jsRound(x float64) float64 { return math.Floor(x + 0.5) }

// color_utils.ts

var srgbToXyz = [3][3]float64{
	{0.41233895, 0.35762064, 0.18051042},
	{0.2126, 0.7152, 0.0722},
	{0.01932141, 0.11916382, 0.95034478},
}

var xyzToSrgb = [3][3]float64{
	{3.2413774792388685, -1.5376652402851851, -0.49885366846268053},
	{-0.9691452513005321, 1.8758853451067872, 0.04156585616912061},
	{0.05562093689691305, -0.20395524564742123, 1.0571799111220335},
}

var whitePointD65 = [3]float64{95.047, 100.0, 108.883}

// ArgbFromRgb packs an opaque color.
func ArgbFromRgb(r, g, b int) uint32 {
	return 0xFF000000 | uint32(r&255)<<16 | uint32(g&255)<<8 | uint32(b&255)
}

func argbFromLinrgb(lin [3]float64) uint32 {
	return ArgbFromRgb(delinearized(lin[0]), delinearized(lin[1]), delinearized(lin[2]))
}

func redFromArgb(argb uint32) int   { return int(argb >> 16 & 255) }
func greenFromArgb(argb uint32) int { return int(argb >> 8 & 255) }
func blueFromArgb(argb uint32) int  { return int(argb & 255) }

func argbFromXyz(x, y, z float64) uint32 {
	m := xyzToSrgb
	lr := m[0][0]*x + m[0][1]*y + m[0][2]*z
	lg := m[1][0]*x + m[1][1]*y + m[1][2]*z
	lb := m[2][0]*x + m[2][1]*y + m[2][2]*z
	return ArgbFromRgb(delinearized(lr), delinearized(lg), delinearized(lb))
}

func xyzFromArgb(argb uint32) [3]float64 {
	return matrixMultiply([3]float64{
		linearized(redFromArgb(argb)), linearized(greenFromArgb(argb)), linearized(blueFromArgb(argb)),
	}, srgbToXyz)
}

func labFromArgb(argb uint32) [3]float64 {
	xyz := xyzFromArgb(argb)
	fx := labF(xyz[0] / whitePointD65[0])
	fy := labF(xyz[1] / whitePointD65[1])
	fz := labF(xyz[2] / whitePointD65[2])
	return [3]float64{116*fy - 16, 500 * (fx - fy), 200 * (fy - fz)}
}

func argbFromLstar(lstar float64) uint32 {
	c := delinearized(yFromLstar(lstar))
	return ArgbFromRgb(c, c, c)
}

// LstarFromArgb returns the L* (perceived lightness) of a color.
func LstarFromArgb(argb uint32) float64 { return 116*labF(xyzFromArgb(argb)[1]/100) - 16 }

func yFromLstar(lstar float64) float64 { return 100 * labInvf((lstar+16)/116) }

func lstarFromY(y float64) float64 { return labF(y/100)*116 - 16 }

func linearized(c int) float64 {
	n := float64(c) / 255
	if n <= 0.040449936 {
		return n / 12.92 * 100
	}
	return math.Pow((n+0.055)/1.055, 2.4) * 100
}

func delinearized(c float64) int {
	n := c / 100
	var d float64
	if n <= 0.0031308 {
		d = n * 12.92
	} else {
		d = 1.055*math.Pow(n, 1/2.4) - 0.055
	}
	return clampInt(0, 255, int(jsRound(d*255)))
}

func labF(t float64) float64 {
	const e, kappa = 216.0 / 24389.0, 24389.0 / 27.0
	if t > e {
		return math.Pow(t, 1.0/3.0)
	}
	return (kappa*t + 16) / 116
}

func labInvf(ft float64) float64 {
	const e, kappa = 216.0 / 24389.0, 24389.0 / 27.0
	if ft3 := ft * ft * ft; ft3 > e {
		return ft3
	}
	return (116*ft - 16) / kappa
}

// viewing_conditions.ts

type viewingConditions struct {
	n, aw, nbb, ncb, c, nc float64
	rgbD                   [3]float64
	fl, fLRoot, z          float64
}

var defaultViewingConditions = makeViewingConditions(whitePointD65, 200/math.Pi*yFromLstar(50)/100, 50, 2, false)

func makeViewingConditions(white [3]float64, adaptingLuminance, backgroundLstar, surround float64, discounting bool) viewingConditions {
	xyz := white
	rW := xyz[0]*0.401288 + xyz[1]*0.650173 + xyz[2]*-0.051461
	gW := xyz[0]*-0.250268 + xyz[1]*1.204414 + xyz[2]*0.045854
	bW := xyz[0]*-0.002079 + xyz[1]*0.048952 + xyz[2]*0.953127
	f := 0.8 + surround/10
	var c float64
	if f >= 0.9 {
		c = lerp(0.59, 0.69, (f-0.9)*10)
	} else {
		c = lerp(0.525, 0.59, (f-0.8)*10)
	}
	d := 1.0
	if !discounting {
		d = f * (1 - (1/3.6)*math.Exp((-adaptingLuminance-42)/92))
	}
	d = clampDouble(0, 1, d)
	nc := f
	rgbD := [3]float64{d*(100/rW) + 1 - d, d*(100/gW) + 1 - d, d*(100/bW) + 1 - d}
	k := 1 / (5*adaptingLuminance + 1)
	k4 := k * k * k * k
	k4F := 1 - k4
	fl := k4*adaptingLuminance + 0.1*k4F*k4F*math.Cbrt(5*adaptingLuminance)
	n := yFromLstar(backgroundLstar) / white[1]
	z := 1.48 + math.Sqrt(n)
	nbb := 0.725 / math.Pow(n, 0.2)
	ncb := nbb
	var rgbA [3]float64
	for i, w := range [3]float64{rW, gW, bW} {
		af := math.Pow(fl*rgbD[i]*w/100, 0.42)
		rgbA[i] = 400 * af / (af + 27.13)
	}
	aw := (2*rgbA[0] + rgbA[1] + 0.05*rgbA[2]) * nbb
	return viewingConditions{n: n, aw: aw, nbb: nbb, ncb: ncb, c: c, nc: nc, rgbD: rgbD,
		fl: fl, fLRoot: math.Pow(fl, 0.25), z: z}
}

// cam16.ts

type cam16 struct {
	hue, chroma, j, q, m, s float64
	jstar, astar, bstar     float64
}

func cam16FromInt(argb uint32) cam16 {
	return cam16FromIntInViewingConditions(argb, &defaultViewingConditions)
}

func cam16FromIntInViewingConditions(argb uint32, vc *viewingConditions) cam16 {
	r, g, b := linearized(redFromArgb(argb)), linearized(greenFromArgb(argb)), linearized(blueFromArgb(argb))
	x := 0.41233895*r + 0.35762064*g + 0.18051042*b
	y := 0.2126*r + 0.7152*g + 0.0722*b
	z := 0.01932141*r + 0.11916382*g + 0.95034478*b
	return cam16FromXyzInViewingConditions(x, y, z, vc)
}

func cam16FromXyzInViewingConditions(x, y, z float64, vc *viewingConditions) cam16 {
	rC := 0.401288*x + 0.650173*y - 0.051461*z
	gC := -0.250268*x + 1.204414*y + 0.045854*z
	bC := -0.002079*x + 0.048952*y + 0.953127*z
	rD, gD, bD := vc.rgbD[0]*rC, vc.rgbD[1]*gC, vc.rgbD[2]*bC
	rAF := math.Pow(vc.fl*math.Abs(rD)/100, 0.42)
	gAF := math.Pow(vc.fl*math.Abs(gD)/100, 0.42)
	bAF := math.Pow(vc.fl*math.Abs(bD)/100, 0.42)
	rA := signum(rD) * 400 * rAF / (rAF + 27.13)
	gA := signum(gD) * 400 * gAF / (gAF + 27.13)
	bA := signum(bD) * 400 * bAF / (bAF + 27.13)
	a := (11*rA + -12*gA + bA) / 11
	b := (rA + gA - 2*bA) / 9
	u := (20*rA + 20*gA + 21*bA) / 20
	p2 := (40*rA + 20*gA + bA) / 20
	hue := sanitizeDegreesDouble(math.Atan2(b, a) * 180 / math.Pi)
	hueRadians := hue * math.Pi / 180
	ac := p2 * vc.nbb
	j := 100 * math.Pow(ac/vc.aw, vc.c*vc.z)
	q := (4 / vc.c) * math.Sqrt(j/100) * (vc.aw + 4) * vc.fLRoot
	huePrime := hue
	if hue < 20.14 {
		huePrime = hue + 360
	}
	eHue := 0.25 * (math.Cos(huePrime*math.Pi/180+2) + 3.8)
	p1 := 50000.0 / 13.0 * eHue * vc.nc * vc.ncb
	t := p1 * math.Sqrt(a*a+b*b) / (u + 0.305)
	alpha := math.Pow(t, 0.9) * math.Pow(1.64-math.Pow(0.29, vc.n), 0.73)
	c := alpha * math.Sqrt(j/100)
	m := c * vc.fLRoot
	s := 50 * math.Sqrt(alpha*vc.c/(vc.aw+4))
	jstar := (1 + 100*0.007) * j / (1 + 0.007*j)
	mstar := 1 / 0.0228 * math.Log(1+0.0228*m)
	return cam16{hue, c, j, q, m, s, jstar, mstar * math.Cos(hueRadians), mstar * math.Sin(hueRadians)}
}

func (c cam16) toInt() uint32 { return c.viewed(&defaultViewingConditions) }

func (c cam16) viewed(vc *viewingConditions) uint32 {
	xyz := c.xyzInViewingConditions(vc)
	return argbFromXyz(xyz[0], xyz[1], xyz[2])
}

func (c cam16) xyzInViewingConditions(vc *viewingConditions) [3]float64 {
	alpha := 0.0
	if c.chroma != 0 && c.j != 0 {
		alpha = c.chroma / math.Sqrt(c.j/100)
	}
	t := math.Pow(alpha/math.Pow(1.64-math.Pow(0.29, vc.n), 0.73), 1/0.9)
	hRad := c.hue * math.Pi / 180
	eHue := 0.25 * (math.Cos(hRad+2) + 3.8)
	ac := vc.aw * math.Pow(c.j/100, 1/vc.c/vc.z)
	p1 := eHue * (50000.0 / 13.0) * vc.nc * vc.ncb
	p2 := ac / vc.nbb
	hSin, hCos := math.Sin(hRad), math.Cos(hRad)
	gamma := 23 * (p2 + 0.305) * t / (23*p1 + 11*t*hCos + 108*t*hSin)
	a, b := gamma*hCos, gamma*hSin
	rA := (460*p2 + 451*a + 288*b) / 1403
	gA := (460*p2 - 891*a - 261*b) / 1403
	bA := (460*p2 - 220*a - 6300*b) / 1403
	cone := func(x float64) float64 {
		base := max(0, 27.13*math.Abs(x)/(400-math.Abs(x)))
		return signum(x) * (100 / vc.fl) * math.Pow(base, 1/0.42)
	}
	rF, gF, bF := cone(rA)/vc.rgbD[0], cone(gA)/vc.rgbD[1], cone(bA)/vc.rgbD[2]
	return [3]float64{
		1.86206786*rF - 1.01125463*gF + 0.14918677*bF,
		0.38752654*rF + 0.62144744*gF - 0.00897398*bF,
		-0.01584150*rF - 0.03412294*gF + 1.04996444*bF,
	}
}
