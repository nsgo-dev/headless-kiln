package blendfunc

// Fractal sums of signed Perlin noise, ported from Cycles' svm/fractal_noise.h. Detail counts octaves past the first; its fraction blends in one more.

// NoiseType is the Noise Texture node's fractal type.
type NoiseType int

// The fractal types, in Blender's NODE_NOISE_* order.
const (
	NoiseMultifractal NoiseType = iota
	NoiseFBM
	NoiseHybridMultifractal
	NoiseRidgedMultifractal
	NoiseHeteroTerrain
)

func fbm(p pt, detail, roughness, lacunarity float32, normalize bool) float32 {
	fscale, amp, maxamp, sum := float32(1), float32(1), float32(0), float32(0)
	for i := 0; i <= int(int32(detail)); i++ {
		t := snoise(p.scale(fscale))
		sum += float32(t * amp)
		maxamp += amp
		amp *= roughness
		fscale *= lacunarity
	}
	rmd := detail - floorf(detail)
	if rmd != 0 {
		t := snoise(p.scale(fscale))
		sum2 := sum + float32(t*amp)
		if normalize {
			return mixf(0.5*sum/maxamp+0.5, 0.5*sum2/(maxamp+amp)+0.5, rmd)
		}
		return mixf(sum, sum2, rmd)
	}
	if normalize {
		return 0.5*sum/maxamp + 0.5
	}
	return sum
}

func multiFractal(p pt, detail, roughness, lacunarity float32) float32 {
	value, pwr := float32(1), float32(1)
	for i := 0; i <= int(int32(detail)); i++ {
		value *= float32(pwr*snoise(p)) + 1
		pwr *= roughness
		p = p.scale(lacunarity)
	}
	if rmd := detail - floorf(detail); rmd != 0 {
		value *= float32(rmd*pwr*snoise(p)) + 1
	}
	return value
}

func heteroTerrain(p pt, detail, roughness, lacunarity, offset float32) float32 {
	pwr := roughness
	value := offset + snoise(p)
	p = p.scale(lacunarity)
	for i := 1; i <= int(int32(detail)); i++ {
		increment := float32((snoise(p) + offset) * pwr * value)
		value += increment
		pwr *= roughness
		p = p.scale(lacunarity)
	}
	if rmd := detail - floorf(detail); rmd != 0 {
		increment := float32((snoise(p) + offset) * pwr * value)
		value += float32(rmd * increment)
	}
	return value
}

func hybridMultiFractal(p pt, detail, roughness, lacunarity, offset, gain float32) float32 {
	pwr, value, weight := float32(1), float32(0), float32(1)
	for i := 0; weight > 0.001 && i <= int(int32(detail)); i++ {
		weight = fminf(weight, 1)
		signal := float32((snoise(p) + offset) * pwr)
		pwr *= roughness
		value += float32(weight * signal)
		weight *= gain * signal
		p = p.scale(lacunarity)
	}
	if rmd := detail - floorf(detail); rmd != 0 && weight > 0.001 {
		weight = fminf(weight, 1)
		signal := float32((snoise(p) + offset) * pwr)
		value += float32(rmd * weight * signal)
	}
	return value
}

func ridgedMultiFractal(p pt, detail, roughness, lacunarity, offset, gain float32) float32 {
	pwr := roughness
	signal := offset - fabsf(snoise(p))
	signal *= signal
	value := signal
	for i := 1; i <= int(int32(detail)); i++ {
		p = p.scale(lacunarity)
		weight := saturatef(signal * gain)
		signal = offset - fabsf(snoise(p))
		signal *= signal
		signal *= weight
		value += float32(signal * pwr)
		pwr *= roughness
	}
	return value
}

// FractalParams are the fractal inputs shared by the Noise Texture node and the Wave texture's detail noise.
type FractalParams struct {
	Type       NoiseType
	Normalize  bool // only fBM normalizes
	Detail     float32
	Roughness  float32
	Lacunarity float32
	Offset     float32
	Gain       float32
}

func (f FractalParams) eval(p pt) float32 {
	switch f.Type {
	case NoiseMultifractal:
		return multiFractal(p, f.Detail, f.Roughness, f.Lacunarity)
	case NoiseHybridMultifractal:
		return hybridMultiFractal(p, f.Detail, f.Roughness, f.Lacunarity, f.Offset, f.Gain)
	case NoiseRidgedMultifractal:
		return ridgedMultiFractal(p, f.Detail, f.Roughness, f.Lacunarity, f.Offset, f.Gain)
	case NoiseHeteroTerrain:
		return heteroTerrain(p, f.Detail, f.Roughness, f.Lacunarity, f.Offset)
	default:
		return fbm(p, f.Detail, f.Roughness, f.Lacunarity, f.Normalize)
	}
}

// Fractal1 to Fractal4 evaluate the fractal at a point without the Noise Texture node's scale, clamping or distortion.
func (f FractalParams) Fractal1(x float32) float32         { return f.eval(pt1(x)) }
func (f FractalParams) Fractal2(p Vec2) float32            { return f.eval(pt2(p.X, p.Y)) }
func (f FractalParams) Fractal3(p Vec3) float32            { return f.eval(pt3(p)) }
func (f FractalParams) Fractal4(p Vec3, w float32) float32 { return f.eval(pt4(p, w)) }
