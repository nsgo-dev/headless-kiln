package blendfunc

import "sort"

// Colour ramps (Blender's ColorBand), implemented from Blender's documented behaviour and matched to its outputs.

// RampInterpolation is a colour ramp's interpolation, numbered as Blender stores it (COLBAND_INTERP_*).
type RampInterpolation int

// The colour ramp interpolations.
const (
	RampLinear   RampInterpolation = 0
	RampEase     RampInterpolation = 1
	RampBSpline  RampInterpolation = 2
	RampCardinal RampInterpolation = 3
	RampConstant RampInterpolation = 4
)

// RampColorMode is the colour space a ramp interpolates in (COLBAND_BLEND_*).
type RampColorMode int

// The colour ramp colour modes.
const (
	RampRGB RampColorMode = 0
	RampHSV RampColorMode = 1
	RampHSL RampColorMode = 2
)

// RampHueInterpolation is how an HSV or HSL ramp interpolates hue (COLBAND_HUE_*).
type RampHueInterpolation int

// The hue interpolations: the nearer or farther way round, clockwise or counter-clockwise.
const (
	RampHueNear RampHueInterpolation = 0
	RampHueFar  RampHueInterpolation = 1
	RampHueCW   RampHueInterpolation = 2
	RampHueCCW  RampHueInterpolation = 3
)

// RampStop is one of a ramp's colour stops.
type RampStop struct {
	Pos   float32
	Color Color
}

// ColorRamp is a colour ramp as the Color Ramp node and texture data-blocks use it. Stops must be in ascending position order, as Blender stores them; SortStops orders stops given in any order the way Blender does.
type ColorRamp struct {
	Interpolation    RampInterpolation
	ColorMode        RampColorMode
	HueInterpolation RampHueInterpolation
	Stops            []RampStop
}

// SortStops orders the stops by position, keeping the order of stops at the same position.
func (r *ColorRamp) SortStops() {
	sort.SliceStable(r.Stops, func(i, j int) bool { return r.Stops[i].Pos < r.Stops[j].Pos })
}

func rampHueMod(h float32) float32 {
	if h < 1 {
		return h
	}
	return h - 1
}

func rampHueInterp(mode RampHueInterpolation, mfac, fac, h1, h2 float32) float32 {
	h1, h2 = rampHueMod(h1), rampHueMod(h2)
	var wrap int
	switch mode {
	case RampHueNear:
		if h1 < h2 && h2-h1 > 0.5 {
			wrap = 1
		} else if h1 > h2 && h2-h1 < -0.5 {
			wrap = 2
		}
	case RampHueFar:
		if h1 < h2 && h2-h1 < 0.5 {
			wrap = 1
		} else if h1 > h2 && h2-h1 > -0.5 {
			wrap = 2
		}
	case RampHueCCW:
		if h1 > h2 {
			wrap = 2
		}
	case RampHueCW:
		if h1 < h2 {
			wrap = 1
		}
	}
	lerp := func(a, b float32) float32 { return float32(mfac*a) + float32(fac*b) }
	switch wrap {
	case 1:
		return rampHueMod(lerp(h1+1, h2))
	case 2:
		return rampHueMod(lerp(h1, h2+1))
	}
	return lerp(h1, h2)
}

// curveWeights returns the four weights of a cardinal (tension 0.71) or uniform B-spline segment at t, for the keys before, at, after and two after the segment start.
func curveWeights(t float32, cardinal bool) [4]float32 {
	t2 := float32(t * t)
	t3 := float32(t2 * t)
	if cardinal {
		const fc = float32(0.71)
		return [4]float32{
			float32(-fc*t3) + float32(2*fc*t2) - float32(fc*t),
			float32((2-fc)*t3) + float32((fc-3)*t2) + 1,
			float32((fc-2)*t3) + float32((3-2*fc)*t2) + float32(fc*t),
			float32(fc*t3) - float32(fc*t2),
		}
	}
	return [4]float32{
		float32(-0.16666666*t3) + float32(0.5*t2) - float32(0.5*t) + 0.16666666,
		float32(0.5*t3) - t2 + 0.66666666,
		float32(-0.5*t3) + float32(0.5*t2) + float32(0.5*t) + 0.16666666,
		float32(0.16666666 * t3),
	}
}

func colorScale(c Color, s float32) [4]float32 {
	return [4]float32{c.R * s, c.G * s, c.B * s, c.A * s}
}

// Evaluate returns the ramp's colour at pos; the node's Alpha output is its A.
func (r ColorRamp) Evaluate(pos float32) Color {
	stops := r.Stops
	tot := len(stops)
	if tot == 0 {
		return Color{}
	}
	ipo := r.Interpolation
	if r.ColorMode != RampRGB {
		ipo = RampLinear
	}
	simple := ipo == RampLinear || ipo == RampEase || ipo == RampConstant
	if tot == 1 || (pos <= stops[0].Pos && simple) {
		return stops[0].Color
	}
	a := 0
	for a < tot && stops[a].Pos <= pos {
		a++
	}
	// right is the first stop past pos and left the one before it; beyond either end the end stop pairs with a copy of itself at position 0 or 1. k0 and k3 are the spline's outer keys after right and before left.
	var left, right, k0, k3 RampStop
	switch {
	case a == tot:
		left = stops[tot-1]
		right = RampStop{Pos: 1, Color: left.Color}
		k0 = right
		k3 = left
		if a >= 2 {
			k3 = stops[a-2]
		}
	case a == 0:
		right = stops[0]
		left = RampStop{Pos: 0, Color: right.Color}
		k0 = right
		if tot > 1 {
			k0 = stops[1]
		}
		k3 = left
	default:
		left, right = stops[a-1], stops[a]
		k0, k3 = right, left
		if a < tot-1 {
			k0 = stops[a+1]
		}
		if a >= 2 {
			k3 = stops[a-2]
		}
	}
	if pos >= right.Pos && simple {
		return right.Color
	}
	var fac float32
	if left.Pos != right.Pos {
		fac = (pos - right.Pos) / (left.Pos - right.Pos)
	} else if a == tot {
		fac = 1
	}
	if ipo == RampConstant {
		return left.Color
	}
	if ipo == RampBSpline || ipo == RampCardinal {
		fac = clampf(fac, 0, 1)
		t := curveWeights(fac, ipo == RampCardinal)
		c3, c2, c1, c0 := colorScale(k3.Color, t[3]), colorScale(left.Color, t[2]), colorScale(right.Color, t[1]), colorScale(k0.Color, t[0])
		var o [4]float32
		for i := range o {
			o[i] = clampf(c3[i]+c2[i]+c1[i]+c0[i], 0, 1)
		}
		return Color{o[0], o[1], o[2], o[3]}
	}
	if ipo == RampEase {
		m := float32(fac * fac)
		fac = float32(3*m) - float32(2*m*fac)
	}
	mfac := 1 - fac
	c1, c2 := right.Color, left.Color
	lerp := func(x, y float32) float32 { return float32(mfac*x) + float32(fac*y) }
	alpha := lerp(c1.A, c2.A)
	switch r.ColorMode {
	case RampHSV, RampHSL:
		toModel, fromModel := RGBToHSV, HSVToRGB
		if r.ColorMode == RampHSL {
			toModel, fromModel = RGBToHSL, HSLToRGB
		}
		h1, h2 := toModel(c1.RGB()), toModel(c2.RGB())
		rgb := fromModel(Vec3{rampHueInterp(r.HueInterpolation, mfac, fac, h1.X, h2.X), lerp(h1.Y, h2.Y), lerp(h1.Z, h2.Z)})
		return Color{rgb.X, rgb.Y, rgb.Z, alpha}
	}
	return Color{lerp(c1.R, c2.R), lerp(c1.G, c2.G), lerp(c1.B, c2.B), alpha}
}
