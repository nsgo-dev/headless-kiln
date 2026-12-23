package legacytex

import (
	"math"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/blendfunc"
)

// Type is a Texture data-block's type, numbered as Blender stores it (Tex.type).
type Type int

// The texture types.
const (
	None           Type = 0
	Clouds         Type = 1
	Wood           Type = 2
	Marble         Type = 3
	Magic          Type = 4
	Blend          Type = 5
	Stucci         Type = 6
	Noise          Type = 7
	Image          Type = 8
	Musgrave       Type = 11
	VoronoiTex     Type = 12
	DistortedNoise Type = 13
)

// Wave is the Wood and Marble textures' wave shape (Tex.noisebasis2).
type Wave int

// The wave shapes.
const (
	Sine Wave = iota
	Saw
	Triangle
)

// Sub-types (Tex.stype) per texture type.
const (
	CloudsGrayscale, CloudsColor = 0, 1

	WoodBands, WoodRings, WoodBandNoise, WoodRingNoise = 0, 1, 2, 3

	MarbleSoft, MarbleSharp, MarbleSharper = 0, 1, 2

	BlendLinear, BlendQuadratic, BlendEasing, BlendDiagonal, BlendSpherical, BlendQuadraticSphere, BlendRadial = 0, 1, 2, 3, 4, 5, 6

	StucciPlastic, StucciWallIn, StucciWallOut = 0, 1, 2

	VoronoiIntensity, VoronoiPosition, VoronoiPositionOutline, VoronoiPositionOutlineIntensity = 0, 1, 2, 3
)

// Texture is a legacy Texture data-block: the fields of Blender's Tex that the procedural types read. Zero values are not Blender's defaults; see Default.
type Texture struct {
	Type    Type
	SubType int // Tex.stype: the Clouds colour mode, Wood, Marble, Blend, Stucci and Musgrave types, or the Voronoi colour mode

	NoiseSize  float32 // noise_scale
	NoiseDepth int     // noise_depth, also the Magic texture's depth
	NoiseBasis Basis
	Wave       Wave // Wood and Marble wave shape; the second basis of Distorted Noise is DistortBasis
	HardNoise  bool // noise_type HARD_NOISE
	Turbulence float32

	FlipAxis bool // Blend and Image: swap x and y

	// NoiseSeed seeds the Noise texture. Blender draws it from a per-thread random generator on every call, so its values cannot be reproduced; this package hashes the point and seed instead, keeping Blender's value set and distribution and making the result deterministic.
	NoiseSeed uint32

	// Musgrave
	H, Lacunarity, Octaves, Offset, Gain float32
	// Musgrave and Voronoi output scale (noise_intensity).
	OutScale float32

	// Distorted Noise
	Distortion   float32
	DistortBasis Basis

	// Voronoi
	Weights  [4]float32
	Metric   Metric
	Exponent float32

	// Image
	Image         *ImageBuffer
	ImageSampling // the Image texture's settings

	// Colour adjustments shared by every type.
	Intensity, Contrast, Saturation float32 // intensity is Tex.bright
	RGBFactor                       [3]float32
	NoClamp                         bool // use_clamp off, the default

	// Ramp, when set, is the colour ramp (use_color_ramp) the intensity is mapped through, returning RGBA; pass blendfunc's colour ramp evaluator.
	Ramp func(t float32) [4]float32
}

// Default returns a texture of the given type with Blender's defaults for a new data-block.
func Default(t Type) Texture {
	return Texture{
		Type: t, NoiseSize: 0.25, NoiseDepth: 2, Turbulence: 5,
		H: 1, Lacunarity: 2, Octaves: 2, Offset: 1, Gain: 1, OutScale: 1,
		Distortion: 1, Weights: [4]float32{1, 0, 0, 0}, Exponent: 2.5,
		Intensity: 1, Contrast: 1, Saturation: 1, RGBFactor: [3]float32{1, 1, 1}, NoClamp: true,
		ImageSampling: ImageSampling{
			Interpolation: true, FilterSize: 1, Extension: Repeat, Repeat: [2]int{1, 1}, CheckerOdd: true,
			Crop: [4]float32{0, 0, 1, 1}, UseAlpha: true,
		},
	}
}

// Result is what a texture evaluates to: an intensity, and an RGBA colour when HasColor (colour types, Magic, and any texture with a ramp).
type Result struct {
	Intensity float32
	RGBA      [4]float32
	HasColor  bool
}

// Evaluate samples the texture at p, as Blender's Texture.evaluate does (its alpha is Intensity); ForModifier turns the result into what the Displace, Wave and Warp modifiers read. Image textures map p's x and y from [-1, 1] onto the image.
func (t *Texture) Evaluate(p [3]float32) Result {
	var r Result
	x, y, z := p[0], p[1], p[2]
	switch t.Type {
	case Clouds:
		r.Intensity = genericTurbulence(t.NoiseSize, x, y, z, t.NoiseDepth, t.HardNoise, t.NoiseBasis)
		if t.SubType == CloudsColor {
			r.RGBA = [4]float32{r.Intensity,
				genericTurbulence(t.NoiseSize, y, x, z, t.NoiseDepth, t.HardNoise, t.NoiseBasis),
				genericTurbulence(t.NoiseSize, y, z, x, t.NoiseDepth, t.HardNoise, t.NoiseBasis), 1}
			r.HasColor = true
			t.briContRGB(&r)
		} else {
			t.briCont(&r)
		}
	case Wood:
		r.Intensity = t.wood(x, y, z)
		t.briCont(&r)
	case Marble:
		r.Intensity = t.marble(x, y, z)
		t.briCont(&r)
	case Magic:
		t.magic(x, y, z, &r)
	case Blend:
		t.blend(x, y, z, &r)
	case Stucci:
		r.Intensity = t.stucci(x, y, z)
	case Noise:
		r.Intensity = t.noise(x, y, z)
		t.briCont(&r)
	case Image:
		t.image(x, y, z, &r)
	case Musgrave, VoronoiTex, DistortedNoise:
		s := 1 / t.NoiseSize
		x, y, z = x*s, y*s, z*s
		switch t.Type {
		case Musgrave:
			r.Intensity = float32(t.OutScale * t.musgrave(x, y, z))
			t.briCont(&r)
		case DistortedNoise:
			r.Intensity = variableLacunarity(x, y, z, t.Distortion, t.DistortBasis, t.NoiseBasis)
			t.briCont(&r)
		default:
			t.voronoi(x, y, z, &r)
		}
	}
	if t.Ramp != nil {
		r.RGBA = t.Ramp(r.Intensity)
		r.HasColor = true
	}
	return r
}

// ForModifier returns the result as Blender's texture-driven modifiers use it, as observed through the Displace modifier: a colour result's intensity becomes the average of its RGB, and an intensity result's RGB becomes its intensity.
func (r Result) ForModifier() Result {
	if r.HasColor {
		r.Intensity = float32(float32(1.0/3.0) * (r.RGBA[0] + r.RGBA[1] + r.RGBA[2]))
	} else {
		r.RGBA[0], r.RGBA[1], r.RGBA[2] = r.Intensity, r.Intensity, r.Intensity
	}
	return r
}

// briCont applies intensity and contrast to the intensity, clamping it to [0, 1] unless NoClamp.
func (t *Texture) briCont(r *Result) {
	r.Intensity = float32(float32(r.Intensity-0.5)*t.Contrast) + t.Intensity - 0.5
	if !t.NoClamp {
		r.Intensity = clamp01(r.Intensity)
	}
}

// briContRGB applies the RGB factors, intensity, contrast and saturation to the colour, clamping negatives unless NoClamp.
func (t *Texture) briContRGB(r *Result) {
	for i := 0; i < 3; i++ {
		v := t.RGBFactor[i] * (float32(float32(r.RGBA[i]-0.5)*t.Contrast) + t.Intensity - 0.5)
		if !t.NoClamp && v < 0 {
			v = 0
		}
		r.RGBA[i] = v
	}
	if t.Saturation != 1 {
		h, s, v := rgbToHSV(r.RGBA[0], r.RGBA[1], r.RGBA[2])
		s *= t.Saturation
		r.RGBA[0], r.RGBA[1], r.RGBA[2] = hsvToRGB(h, s, v)
		if !t.NoClamp {
			for i := 0; i < 3; i++ {
				if r.RGBA[i] < 0 {
					r.RGBA[i] = 0
				}
			}
		}
	}
}

func waveform(w Wave, a float32) float32 {
	switch w {
	case Saw:
		const b = float32(2 * math.Pi)
		n := int32(a / b)
		a -= float32(float32(n) * b)
		if a < 0 {
			a += b
		}
		return a / b
	case Triangle:
		const b = float32(2 * math.Pi)
		ab := float32(a * (1 / b))
		return 1 - float32(2*fabsf(floorf(ab+0.5)-ab))
	default:
		return 0.5 + float32(0.5*sinf(a))
	}
}

func (t *Texture) wood(x, y, z float32) float32 {
	w := t.Wave
	if w < Sine || w > Triangle {
		w = Sine
	}
	bands := float32(float32(x+y+z) * 10)
	rings := float32(sqrtf(float32(x*x)+float32(y*y)+float32(z*z)) * 20)
	switch t.SubType {
	case WoodRings:
		return waveform(w, rings)
	case WoodBandNoise:
		return waveform(w, bands+float32(t.Turbulence*genericNoise(t.NoiseSize, x, y, z, t.HardNoise, t.NoiseBasis)))
	case WoodRingNoise:
		return waveform(w, rings+float32(t.Turbulence*genericNoise(t.NoiseSize, x, y, z, t.HardNoise, t.NoiseBasis)))
	default:
		return waveform(w, bands)
	}
}

func (t *Texture) marble(x, y, z float32) float32 {
	w := t.Wave
	if w < Sine || w > Triangle {
		w = Sine
	}
	n := float32(5 * (x + y + z))
	mi := waveform(w, n+float32(t.Turbulence*genericTurbulence(t.NoiseSize, x, y, z, t.NoiseDepth, t.HardNoise, t.NoiseBasis)))
	switch t.SubType {
	case MarbleSharp:
		mi = sqrtf(mi)
	case MarbleSharper:
		mi = sqrtf(sqrtf(mi))
	}
	return mi
}

func (t *Texture) magic(x0, y0, z0 float32, r *Result) {
	n := t.NoiseDepth
	turb := t.Turbulence / 5
	x := sinf(float32(x0+y0+z0) * 5)
	y := cosf(float32(-x0+y0-z0) * 5)
	z := -cosf(float32(-x0-y0+z0) * 5)
	if n > 0 {
		x = float32(x * turb)
		y = float32(y * turb)
		z = float32(z * turb)
		y = float32(-cosf(x-y+z) * turb)
		steps := []func(){
			func() { x = float32(cosf(x-y-z) * turb) },
			func() { z = float32(sinf(-x-y-z) * turb) },
			func() { x = float32(-cosf(-x+y-z) * turb) },
			func() { y = float32(-sinf(-x+y+z) * turb) },
			func() { y = float32(-cosf(-x+y+z) * turb) },
			func() { x = float32(cosf(x+y+z) * turb) },
			func() { z = float32(sinf(x+y-z) * turb) },
			func() { x = float32(-cosf(-x-y+z) * turb) },
			func() { y = float32(-sinf(x-y+z) * turb) },
		}
		for i := 0; i < len(steps) && n > i+1; i++ {
			steps[i]()
		}
	}
	if turb != 0 {
		turb *= 2
		x /= turb
		y /= turb
		z /= turb
	}
	r.RGBA = [4]float32{0.5 - x, 0.5 - y, 0.5 - z, 1}
	r.Intensity = float32(float32(1.0/3.0) * (r.RGBA[0] + r.RGBA[1] + r.RGBA[2]))
	r.HasColor = true
	t.briContRGB(r)
}

func (t *Texture) blend(x, y, z float32, r *Result) {
	if t.FlipAxis {
		x, y = y, x
	}
	var v float32
	switch t.SubType {
	case BlendLinear:
		v = (1 + x) / 2
	case BlendQuadratic:
		v = (1 + x) / 2
		if v < 0 {
			v = 0
		} else {
			v *= v
		}
	case BlendEasing:
		v = (1 + x) / 2
		if v <= 0 {
			v = 0
		} else if v >= 1 {
			v = 1
		} else {
			s := float32(v * v)
			v = float32(3*s) - float32(float32(2*s)*v)
		}
	case BlendDiagonal:
		v = (2 + x + y) / 4
	case BlendRadial:
		v = atan2f(y, x)/float32(2*math.Pi) + 0.5
	default:
		v = 1 - sqrtf(float32(x*x)+float32(y*y)+float32(z*z))
		if v < 0 {
			v = 0
		}
		if t.SubType == BlendQuadraticSphere {
			v *= v
		}
	}
	r.Intensity = v
	t.briCont(r)
}

func (t *Texture) stucci(x, y, z float32) float32 {
	b2 := genericNoise(t.NoiseSize, x, y, z, t.HardNoise, t.NoiseBasis)
	ofs := t.Turbulence / 200
	if t.SubType != StucciPlastic {
		ofs *= b2 * b2
	}
	v := genericNoise(t.NoiseSize, x, y, z+ofs, t.HardNoise, t.NoiseBasis)
	if t.SubType == StucciWallOut {
		v = 1 - v
	}
	if v < 0 {
		v = 0
	}
	return v
}

func (t *Texture) musgrave(x, y, z float32) float32 {
	switch MusgraveType(t.SubType) {
	case RidgedMultifractal:
		return ridgedMultiFractal(x, y, z, t.H, t.Lacunarity, t.Octaves, t.Offset, t.Gain, t.NoiseBasis)
	case HybridMultifractal:
		return hybridMultiFractal(x, y, z, t.H, t.Lacunarity, t.Octaves, t.Offset, t.Gain, t.NoiseBasis)
	case FBM:
		return fBM(x, y, z, t.H, t.Lacunarity, t.Octaves, t.NoiseBasis)
	case HeteroTerrain:
		return heteroTerrain(x, y, z, t.H, t.Lacunarity, t.Octaves, t.Offset, t.NoiseBasis)
	default:
		return multiFractal(x, y, z, t.H, t.Lacunarity, t.Octaves, t.NoiseBasis)
	}
}

func (t *Texture) voronoi(x, y, z float32, r *Result) {
	var aw [4]float32
	for i, w := range t.Weights {
		aw[i] = fabsf(w)
	}
	sc := aw[0] + aw[1] + aw[2] + aw[3]
	if sc != 0 {
		sc = t.OutScale / sc
	}
	da, pa := Voronoi(x, y, z, t.Metric, t.Exponent)
	r.Intensity = float32(sc * fabsf(float32(t.Weights[0]*da[0])+float32(t.Weights[1]*da[1])+float32(t.Weights[2]*da[2])+float32(t.Weights[3]*da[3])))
	if t.SubType == VoronoiIntensity {
		t.briCont(r)
		return
	}
	for k := 0; k < 4; k++ {
		ca := CellVector(pa[k][0], pa[k][1], pa[k][2])
		for i := 0; i < 3; i++ {
			r.RGBA[i] += float32(aw[k] * ca[i])
		}
	}
	f := sc
	if t.SubType >= VoronoiPositionOutline {
		f = (da[1] - da[0]) * 10
		if f > 1 {
			f = 1
		}
		if t.SubType == VoronoiPositionOutlineIntensity {
			f *= r.Intensity
		} else {
			f *= sc
		}
	}
	for i := 0; i < 3; i++ {
		r.RGBA[i] *= f
	}
	r.RGBA[3] = 1
	r.HasColor = true
	t.briContRGB(r)
}

// noise is the Noise texture: depth+1 random two-bit values multiplied together, over 3^(depth+1).
func (t *Texture) noise(x, y, z float32) float32 {
	ran := blendfunc.HashUint4(math.Float32bits(x), math.Float32bits(y), math.Float32bits(z), t.NoiseSeed) >> 1
	shift := 29
	val := int32(ran>>shift) & 3
	div := float32(3)
	for loop := t.NoiseDepth; loop > 0 && shift >= 2; loop-- {
		shift -= 2
		val *= int32(ran>>shift) & 3
		div *= 3
	}
	return float32(val) / div
}
