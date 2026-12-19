package aseprite

import "math"

// The blenders below port Aseprite's RGBA blend functions (src/doc/blend_funcs.cpp, Copyright (c) 2019-2025 Igara Studio S.A. and 2001-2017 David Capello, under the MIT license in this package's LICENSE) in their "new blend" form, the default since Aseprite 1.3, so a composite matches what Aseprite shows and exports. Colours are non-premultiplied [r, g, b, a].

type rgba [4]int

// mulUN8 is Aseprite's MUL_UN8: a*b/255 rounded, with a possibly negative.
func mulUN8(a, b int) int {
	t := a*b + 0x80
	return ((t >> 8) + t) >> 8
}

// divUN8 is Aseprite's DIV_UN8: a*255/b rounded.
func divUN8(a, b int) int { return (a*0xff + b/2) / b }

func blendNormal(b, s rgba, opacity int) rgba {
	if b[3] == 0 {
		return rgba{s[0], s[1], s[2], mulUN8(s[3], opacity)}
	}
	if s[3] == 0 {
		return b
	}
	sa := mulUN8(s[3], opacity)
	ra := sa + b[3] - mulUN8(b[3], sa)
	return rgba{b[0] + (s[0]-b[0])*sa/ra, b[1] + (s[1]-b[1])*sa/ra, b[2] + (s[2]-b[2])*sa/ra, ra}
}

func blendMerge(b, s rgba, opacity int) rgba {
	var r rgba
	switch {
	case b[3] == 0:
		r = rgba{s[0], s[1], s[2]}
	case s[3] == 0:
		r = rgba{b[0], b[1], b[2]}
	default:
		for i := range 3 {
			r[i] = b[i] + mulUN8(s[i]-b[i], opacity)
		}
	}
	r[3] = b[3] + mulUN8(s[3]-b[3], opacity)
	if r[3] == 0 {
		r = rgba{}
	}
	return r
}

// channelBlend is a separable blend mode's function of one backdrop and one source channel.
type channelBlend func(b, s int) int

func hardLight(b, s int) int {
	if s < 128 {
		return mulUN8(b, s<<1)
	}
	return screenCh(b, (s<<1)-255)
}

func screenCh(b, s int) int { return b + s - mulUN8(b, s) }

var channelBlends = map[BlendMode]channelBlend{
	BlendMultiply:   mulUN8,
	BlendScreen:     screenCh,
	BlendOverlay:    func(b, s int) int { return hardLight(s, b) },
	BlendDarken:     func(b, s int) int { return min(b, s) },
	BlendLighten:    func(b, s int) int { return max(b, s) },
	BlendColorDodge: colorDodge,
	BlendColorBurn:  colorBurn,
	BlendHardLight:  hardLight,
	BlendSoftLight:  softLight,
	BlendDifference: func(b, s int) int { return abs(b - s) },
	BlendExclusion:  func(b, s int) int { return b + s - 2*mulUN8(b, s) },
	BlendAddition:   func(b, s int) int { return min(b+s, 255) },
	BlendSubtract:   func(b, s int) int { return max(b-s, 0) },
	BlendDivide:     divide,
}

func abs(v int) int {
	if v < 0 {
		return -v
	}
	return v
}

func divide(b, s int) int {
	switch {
	case b == 0:
		return 0
	case b >= s:
		return 255
	}
	return divUN8(b, s)
}

func colorDodge(b, s int) int {
	if b == 0 {
		return 0
	}
	s = 255 - s
	if b >= s {
		return 255
	}
	return divUN8(b, s)
}

func colorBurn(b, s int) int {
	if b == 255 {
		return 255
	}
	b = 255 - b
	if b >= s {
		return 0
	}
	return 255 - divUN8(b, s)
}

func softLight(bi, si int) int {
	b, s := float64(bi)/255, float64(si)/255
	var d, r float64
	if b <= 0.25 {
		d = ((16*b-12)*b + 4) * b
	} else {
		d = math.Sqrt(b)
	}
	if s <= 0.5 {
		r = b - (1-2*s)*b*(1-b)
	} else {
		r = b + (2*s-1)*(d-b)
	}
	return int(r*255 + 0.5)
}

func lum(r, g, b float64) float64 { return 0.3*r + 0.59*g + 0.11*b }

func sat(r, g, b float64) float64 { return max(r, g, b) - min(r, g, b) }

func clipColor(c *[3]float64) {
	l := lum(c[0], c[1], c[2])
	n := min(c[0], c[1], c[2])
	x := max(c[0], c[1], c[2])
	if n < 0 {
		for i := range c {
			c[i] = l + (c[i]-l)*l/(l-n)
		}
	}
	if x > 1 {
		for i := range c {
			c[i] = l + (c[i]-l)*(1-l)/(x-l)
		}
	}
}

func setLum(c *[3]float64, l float64) {
	d := l - lum(c[0], c[1], c[2])
	for i := range c {
		c[i] += d
	}
	clipColor(c)
}

func setSat(c *[3]float64, s float64) {
	lo, hi := min(c[0], c[1], c[2]), max(c[0], c[1], c[2])
	if rng := hi - lo; rng > 0 {
		for i := range c {
			c[i] = (c[i] - lo) * s / rng
		}
	} else {
		*c = [3]float64{}
	}
}

func unit(c rgba) [3]float64 {
	return [3]float64{float64(c[0]) / 255, float64(c[1]) / 255, float64(c[2]) / 255}
}

// hslBlend returns the colour a non-separable mode makes of backdrop b and source s.
func hslBlend(mode BlendMode, b, s rgba) [3]float64 {
	bu, su := unit(b), unit(s)
	switch mode {
	case BlendHue:
		c := su
		setSat(&c, sat(bu[0], bu[1], bu[2]))
		setLum(&c, lum(bu[0], bu[1], bu[2]))
		return c
	case BlendSaturation:
		c := bu
		setSat(&c, sat(su[0], su[1], su[2]))
		setLum(&c, lum(bu[0], bu[1], bu[2]))
		return c
	case BlendColor:
		c := su
		setLum(&c, lum(bu[0], bu[1], bu[2]))
		return c
	default: // BlendLuminosity
		c := bu
		setLum(&c, lum(su[0], su[1], su[2]))
		return c
	}
}

// blendRaw is Aseprite's old-style blender of mode: the mode's colour with the source's alpha, laid over the backdrop as normal.
func blendRaw(mode BlendMode, b, s rgba, opacity int) rgba {
	var c rgba
	if f := channelBlends[mode]; f != nil {
		for i := range 3 {
			c[i] = f(b[i], s[i])
		}
	} else {
		h := hslBlend(mode, b, s)
		for i := range 3 {
			c[i] = int(255 * h[i])
		}
	}
	c[3] = s[3]
	return blendNormal(b, c, opacity)
}

// blend lays source s over backdrop b in mode at opacity (0-255), as Aseprite's new blenders do: where the backdrop is partly transparent the result leans towards a normal blend.
func blend(mode BlendMode, b, s rgba, opacity int) rgba {
	if mode == BlendNormal || b[3] == 0 {
		return blendNormal(b, s, opacity)
	}
	normal := blendNormal(b, s, opacity)
	mixed := blendRaw(mode, b, s, opacity)
	n2b := blendMerge(normal, mixed, b[3])
	composite := mulUN8(b[3], mulUN8(s[3], opacity))
	return blendMerge(n2b, mixed, composite)
}
