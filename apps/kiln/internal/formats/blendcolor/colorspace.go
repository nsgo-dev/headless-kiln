// Package blendcolor reads the colour spaces of Blender images: how Cycles takes the pixels of an image in each colour space of Blender 5.2's configuration to Linear Rec.709.
package blendcolor

import (
	"math"
	"strings"
)

// Image colour spaces. Cycles keeps an 8-bit sRGB image as bytes and decodes it after filtering, reads a Non-Color one as it is and a Linear Rec.709 one as scene linear, and converts any other to scene linear through OpenColorIO on load (Cycles' util/colorspace.cpp and util/image_metadata.cpp). For the spaces of Blender 5.2's configuration that are a transfer function and a change of primaries, kiln builds the same conversion from the published primaries and white points (ITU-R BT.709 and BT.2020, SMPTE EG 432-1 for P3-D65, Adobe RGB (1998), the ACES AP0 and AP1 primaries of SMPTE ST 2065-1 and Academy S-2014-004, CIE 1931 XYZ), adapting the white point with the Bradford transform as OpenColorIO's built-in transforms do; Cycles bakes of every one of them (blendshader's testdata/images) and Displace samples of 16-bit ones (blend's testdata/deform/texture) hold it to Blender. Log encodings, camera spaces and view transforms (AgX, Filmic, ACES output) are read as sRGB and reported.

// ColorSpace is how Blender reads the pixels of an image in one colour space.
type ColorSpace struct {
	// Data is set for Non-Color: read as it is, alpha never associated.
	Data bool
	// SRGB is set for sRGB, which Cycles keeps as bytes for an 8-bit image and decodes after filtering.
	SRGB bool
	// Convert, when set, takes straight RGB to Linear Rec.709 on load.
	Convert func(rgb [3]float32) [3]float32
	// Known is false for a space kiln reads as sRGB in place of Blender's conversion.
	Known bool
}

// The CIE xy chromaticities of the primaries and white points.
type primaries struct{ r, g, b, w [2]float64 }

var (
	whiteD65  = [2]float64{0.3127, 0.3290}
	whiteACES = [2]float64{0.32168, 0.33767}
	whiteE    = [2]float64{1.0 / 3, 1.0 / 3}

	rec709  = primaries{[2]float64{0.64, 0.33}, [2]float64{0.30, 0.60}, [2]float64{0.15, 0.06}, whiteD65}
	rec2020 = primaries{[2]float64{0.708, 0.292}, [2]float64{0.170, 0.797}, [2]float64{0.131, 0.046}, whiteD65}
	p3D65   = primaries{[2]float64{0.680, 0.320}, [2]float64{0.265, 0.690}, [2]float64{0.150, 0.060}, whiteD65}
	adobe   = primaries{[2]float64{0.64, 0.33}, [2]float64{0.21, 0.71}, [2]float64{0.15, 0.06}, whiteD65}
	acesAP0 = primaries{[2]float64{0.7347, 0.2653}, [2]float64{0.0, 1.0}, [2]float64{0.0001, -0.0770}, whiteACES}
	acesAP1 = primaries{[2]float64{0.713, 0.293}, [2]float64{0.165, 0.830}, [2]float64{0.128, 0.044}, whiteACES}
)

type mat3 [9]float64

func (a mat3) mul(b mat3) mat3 {
	var out mat3
	for r := range 3 {
		for c := range 3 {
			out[r*3+c] = a[r*3]*b[c] + a[r*3+1]*b[3+c] + a[r*3+2]*b[6+c]
		}
	}
	return out
}

func (a mat3) apply(v [3]float64) [3]float64 {
	return [3]float64{a[0]*v[0] + a[1]*v[1] + a[2]*v[2], a[3]*v[0] + a[4]*v[1] + a[5]*v[2], a[6]*v[0] + a[7]*v[1] + a[8]*v[2]}
}

func (a mat3) inverse() mat3 {
	c := mat3{
		a[4]*a[8] - a[5]*a[7], a[2]*a[7] - a[1]*a[8], a[1]*a[5] - a[2]*a[4],
		a[5]*a[6] - a[3]*a[8], a[0]*a[8] - a[2]*a[6], a[2]*a[3] - a[0]*a[5],
		a[3]*a[7] - a[4]*a[6], a[1]*a[6] - a[0]*a[7], a[0]*a[4] - a[1]*a[3],
	}
	d := a[0]*c[0] + a[1]*c[3] + a[2]*c[6]
	for i := range c {
		c[i] /= d
	}
	return c
}

func xyz(xy [2]float64) [3]float64 { return [3]float64{xy[0] / xy[1], 1, (1 - xy[0] - xy[1]) / xy[1]} }

// toXYZ is the matrix from RGB in p to CIE XYZ, white mapping to Y = 1.
func (p primaries) toXYZ() mat3 {
	r, g, b := xyz(p.r), xyz(p.g), xyz(p.b)
	m := mat3{r[0], g[0], b[0], r[1], g[1], b[1], r[2], g[2], b[2]}
	s := m.inverse().apply(xyz(p.w))
	return mat3{m[0] * s[0], m[1] * s[1], m[2] * s[2], m[3] * s[0], m[4] * s[1], m[5] * s[2], m[6] * s[0], m[7] * s[1], m[8] * s[2]}
}

// bradford adapts XYZ under white from to white to.
func bradford(from, to [2]float64) mat3 {
	if from == to {
		return mat3{1, 0, 0, 0, 1, 0, 0, 0, 1}
	}
	b := mat3{0.8951, 0.2664, -0.1614, -0.7502, 1.7135, 0.0367, 0.0389, -0.0685, 1.0296}
	s, d := b.apply(xyz(from)), b.apply(xyz(to))
	return b.inverse().mul(mat3{d[0] / s[0], 0, 0, 0, d[1] / s[1], 0, 0, 0, d[2] / s[2]}).mul(b)
}

// to709 is the matrix from linear RGB in p to Linear Rec.709.
func (p primaries) to709() mat3 {
	return rec709.toXYZ().inverse().mul(bradford(p.w, whiteD65)).mul(p.toXYZ())
}

// xyzTo709 is the matrix from CIE XYZ under white w to Linear Rec.709.
func xyzTo709(w [2]float64) mat3 {
	return rec709.toXYZ().inverse().mul(bradford(w, whiteD65))
}

func srgbToLinear64(v float64) float64 {
	if v <= 0.04045 {
		return v / 12.92
	}
	return math.Pow((v+0.055)/1.055, 2.4)
}

func gamma(g float64) func(float64) float64 {
	return func(v float64) float64 {
		if v <= 0 {
			return 0
		}
		return math.Pow(v, g)
	}
}

// converter is a colour space's conversion to Linear Rec.709: its transfer function decoded, nil for linear, then its primaries changed.
func converter(decode func(float64) float64, m mat3) func([3]float32) [3]float32 {
	return func(c [3]float32) [3]float32 {
		v := [3]float64{float64(c[0]), float64(c[1]), float64(c[2])}
		if decode != nil {
			v = [3]float64{decode(v[0]), decode(v[1]), decode(v[2])}
		}
		v = m.apply(v)
		return [3]float32{float32(v[0]), float32(v[1]), float32(v[2])}
	}
}

// colorSpaces are the colour spaces kiln converts, by Blender's names, older names included.
var colorSpaces = func() map[string]ColorSpace {
	identity := mat3{1, 0, 0, 0, 1, 0, 0, 0, 1}
	conv := func(decode func(float64) float64, m mat3) ColorSpace {
		return ColorSpace{Convert: converter(decode, m), Known: true}
	}
	out := map[string]ColorSpace{
		"srgb":                  {SRGB: true, Known: true},
		"non-color":             {Data: true, Known: true},
		"raw":                   {Data: true, Known: true},
		"linear":                {Known: true},
		"linear rec.709":        {Known: true},
		"linear rec.709 (srgb)": {Known: true},
		"scene_linear":          {Known: true},

		"linear rec.2020":            conv(nil, rec2020.to709()),
		"rec.2020":                   conv(gamma(2.4), rec2020.to709()),
		"rec.1886":                   conv(gamma(2.4), identity),
		"gamma 1.8 encoded rec.709":  conv(gamma(1.8), identity),
		"gamma 2.2 encoded rec.709":  conv(gamma(2.2), identity),
		"gamma 2.4 encoded rec.709":  conv(gamma(2.4), identity),
		"acescg":                     conv(nil, acesAP1.to709()),
		"linear acescg":              conv(nil, acesAP1.to709()),
		"srgb encoded ap1":           conv(srgbToLinear64, acesAP1.to709()),
		"gamma 2.2 encoded ap1":      conv(gamma(2.2), acesAP1.to709()),
		"aces2065-1":                 conv(nil, acesAP0.to709()),
		"linear aces":                conv(nil, acesAP0.to709()),
		"linear dci-p3 d65":          conv(nil, p3D65.to709()),
		"display p3":                 conv(srgbToLinear64, p3D65.to709()),
		"srgb encoded p3-d65":        conv(srgbToLinear64, p3D65.to709()),
		"linear adobe rgb":           conv(nil, adobe.to709()),
		"gamma 2.2 encoded adobergb": conv(gamma(2.2), adobe.to709()),
		"linear cie-xyz d65":         conv(nil, xyzTo709(whiteD65)),
		"linear cie-xyz e":           conv(nil, xyzTo709(whiteE)),
	}
	return out
}()

// ImageColorSpace returns how Blender reads an image in the colour space of the name; an unknown one is read as sRGB, with Known false.
func ImageColorSpace(name string) ColorSpace {
	n := strings.ToLower(strings.TrimSpace(name))
	if cs, ok := colorSpaces[n]; ok {
		return cs
	}
	switch {
	case n == "srgb eotf" || n == "srgb 2.2":
		return ColorSpace{SRGB: true, Known: true}
	case strings.Contains(n, "non-color") || strings.Contains(n, "raw") || strings.Contains(n, "data"):
		return ColorSpace{Data: true, Known: true}
	}
	return ColorSpace{SRGB: true}
}

// ImageToLinear returns how the straight RGB of an image in the colour space of the name is taken to Linear Rec.709, as Blender reads it into a float buffer: data is set for Non-Color, read as it is and convert nil; known is false for a space read as sRGB in place of Blender's conversion.
func ImageToLinear(name string) (convert func(rgb [3]float32) [3]float32, data, known bool) {
	cs := ImageColorSpace(name)
	switch {
	case cs.Data:
		return nil, true, cs.Known
	case cs.Convert != nil:
		return cs.Convert, false, cs.Known
	case cs.SRGB:
		return func(c [3]float32) [3]float32 {
			return [3]float32{srgbChannel(c[0]), srgbChannel(c[1]), srgbChannel(c[2])}
		}, false, cs.Known
	}
	return func(c [3]float32) [3]float32 { return c }, false, cs.Known
}

// srgbChannel decodes an sRGB channel, a negative one to zero.
func srgbChannel(c float32) float32 {
	if c < 0.04045 {
		if c < 0 {
			return 0
		}
		return c * (1.0 / 12.92)
	}
	return float32(math.Pow(float64((c+0.055)*(1.0/1.055)), 2.4))
}
