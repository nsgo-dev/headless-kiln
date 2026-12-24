package colora11y

import (
	"math"

	"github.com/nsgo-dev/nsgo/core"
)

// Lab is a CIE 1976 L*a*b* colour relative to the D65 white of sRGB: L from 0 (black) to 100 (white), a green to red, b blue to yellow.
type Lab struct {
	L, A, B float64
}

// D65 white in XYZ, Y = 1, and the sRGB to XYZ matrix of IEC 61966-2-1.
var (
	whiteX, whiteZ = 0.95047, 1.08883
	toXYZ          = [3][3]float64{
		{0.4124564, 0.3575761, 0.1804375},
		{0.2126729, 0.7151522, 0.0721750},
		{0.0193339, 0.1191920, 0.9503041},
	}
	fromXYZ = [3][3]float64{
		{3.2404542, -1.5371385, -0.4985314},
		{-0.9692660, 1.8760108, 0.0415560},
		{0.0556434, -0.2040259, 1.0572252},
	}
)

// CIE's constants of the L*a*b* cube root's linear segment.
const (
	labEpsilon = 216.0 / 24389
	labKappa   = 24389.0 / 27
)

// ToLab converts c, ignoring alpha, to L*a*b*.
func ToLab(c core.Color) Lab {
	r, g, b, _ := c.Components()
	lr, lg, lb := linear(r), linear(g), linear(b)
	m := toXYZ
	x := (m[0][0]*lr + m[0][1]*lg + m[0][2]*lb) / whiteX
	y := m[1][0]*lr + m[1][1]*lg + m[1][2]*lb
	z := (m[2][0]*lr + m[2][1]*lg + m[2][2]*lb) / whiteZ
	f := func(t float64) float64 {
		if t > labEpsilon {
			return math.Cbrt(t)
		}
		return (labKappa*t + 16) / 116
	}
	fx, fy, fz := f(x), f(y), f(z)
	return Lab{L: 116*fy - 16, A: 500 * (fx - fy), B: 200 * (fy - fz)}
}

// FromLab converts l to an opaque sRGB colour, and reports whether it lies inside the sRGB gamut, within half an 8-bit step; out of gamut colours are clipped.
func FromLab(l Lab) (core.Color, bool) {
	fy := (l.L + 16) / 116
	fx, fz := fy+l.A/500, fy-l.B/200
	inv := func(f float64) float64 {
		if t := f * f * f; t > labEpsilon {
			return t
		}
		return (116*f - 16) / labKappa
	}
	x, y, z := inv(fx)*whiteX, inv(fy), inv(fz)*whiteZ
	m := fromXYZ
	rgb := [3]float64{m[0][0]*x + m[0][1]*y + m[0][2]*z, m[1][0]*x + m[1][1]*y + m[1][2]*z, m[2][0]*x + m[2][1]*y + m[2][2]*z}
	in := true
	for i, v := range rgb {
		// sRGB's transfer curve, extended oddly past 0 and beyond 1, so the gamut test sees how far out a channel is.
		e := 12.92 * v
		if a := math.Abs(v); a > 0.0031308 {
			e = math.Copysign(1.055*math.Pow(a, 1/2.4)-0.055, v)
		}
		if e < -0.5/255 || e > 1+0.5/255 {
			in = false
		}
		rgb[i] = e
	}
	return pack(rgb[0], rgb[1], rgb[2], 0xff), in
}

// DeltaE2000 is the CIEDE2000 colour difference of a and b with the parametric factors kL = kC = kH = 1, as G. Sharma, W. Wu and E. N. Dalal give it in "The CIEDE2000 color-difference formula: implementation notes, supplementary test data, and mathematical observations", Color Research & Application 30(1), 2005. A difference of about 1 is the smallest people notice side by side. NSGo Game's a11y.DeltaE2000 takes two sRGB colours and keeps its L*a*b* conversion unexported, while palettecheck searches for fixes in L*a*b* through FromLab, so Kiln keeps one L*a*b* of its own for both.
func DeltaE2000(a, b Lab) float64 {
	const pow25_7 = 6103515625 // 25^7
	c1, c2 := math.Hypot(a.A, a.B), math.Hypot(b.A, b.B)
	cm7 := math.Pow((c1+c2)/2, 7)
	g := 0.5 * (1 - math.Sqrt(cm7/(cm7+pow25_7)))
	a1, a2 := (1+g)*a.A, (1+g)*b.A
	c1p, c2p := math.Hypot(a1, a.B), math.Hypot(a2, b.B)
	h1, h2 := hueDeg(a.B, a1), hueDeg(b.B, a2)

	dL := b.L - a.L
	dC := c2p - c1p
	dh := 0.0
	if c1p*c2p != 0 {
		dh = h2 - h1
		if dh > 180 {
			dh -= 360
		} else if dh < -180 {
			dh += 360
		}
	}
	dH := 2 * math.Sqrt(c1p*c2p) * math.Sin(rad(dh/2))

	lm := (a.L + b.L) / 2
	cm := (c1p + c2p) / 2
	var hm float64
	switch {
	case c1p*c2p == 0:
		hm = h1 + h2
	case math.Abs(h1-h2) <= 180:
		hm = (h1 + h2) / 2
	case h1+h2 < 360:
		hm = (h1 + h2 + 360) / 2
	default:
		hm = (h1 + h2 - 360) / 2
	}
	t := 1 - 0.17*math.Cos(rad(hm-30)) + 0.24*math.Cos(rad(2*hm)) + 0.32*math.Cos(rad(3*hm+6)) - 0.20*math.Cos(rad(4*hm-63))
	dTheta := 30 * math.Exp(-math.Pow((hm-275)/25, 2))
	cm7p := math.Pow(cm, 7)
	rc := 2 * math.Sqrt(cm7p/(cm7p+pow25_7))
	l50 := (lm - 50) * (lm - 50)
	sl := 1 + 0.015*l50/math.Sqrt(20+l50)
	sc := 1 + 0.045*cm
	sh := 1 + 0.015*cm*t
	rt := -math.Sin(rad(2*dTheta)) * rc
	return math.Sqrt(sq(dL/sl) + sq(dC/sc) + sq(dH/sh) + rt*(dC/sc)*(dH/sh))
}

// DeltaE is DeltaE2000 of two colours as v sees them at severity.
func DeltaE(a, b core.Color, v Vision, severity float64) float64 {
	return DeltaE2000(ToLab(Simulate(a, v, severity)), ToLab(Simulate(b, v, severity)))
}

func hueDeg(b, a float64) float64 {
	if a == 0 && b == 0 {
		return 0
	}
	h := math.Atan2(b, a) * 180 / math.Pi
	if h < 0 {
		h += 360
	}
	return h
}

func rad(d float64) float64 { return d * math.Pi / 180 }

func sq(v float64) float64 { return v * v }
