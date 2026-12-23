package legacytex

// Scaled, hardened and summed legacy noise: the generic noise and turbulence the procedural textures sample, and the Musgrave fractals.

// genericNoise samples an unsigned basis at p/size; hard folds it to |2n-1|.
func genericNoise(size, x, y, z float32, hard bool, b Basis) float32 {
	if b != OriginalPerlin && b != ImprovedPerlin && b != CellNoise && (b < VoronoiF1 || b > VoronoiCrackle) {
		b = BlenderOriginal
		x, y, z = x+1, y+1, z+1
	}
	if size != 0 {
		size = 1 / size
		x, y, z = x*size, y*size, z*size
	}
	n := Unsigned(b, x, y, z)
	if hard {
		return fabsf(float32(2*n) - 1)
	}
	return n
}

// genericTurbulence sums depth+1 octaves of genericNoise at doubling frequency and halving amplitude, normalized to the noise's range.
func genericTurbulence(size, x, y, z float32, depth int, hard bool, b Basis) float32 {
	if b != OriginalPerlin && b != ImprovedPerlin && b != CellNoise && (b < VoronoiF1 || b > VoronoiCrackle) {
		b = BlenderOriginal
		x, y, z = x+1, y+1, z+1
	}
	if size != 0 {
		size = 1 / size
		x, y, z = x*size, y*size, z*size
	}
	sum, amp, fscale := float32(0), float32(1), float32(1)
	for i := 0; i <= depth; i++ {
		t := Unsigned(b, fscale*x, fscale*y, fscale*z)
		if hard {
			t = fabsf(float32(2*t) - 1)
		}
		sum += float32(t * amp)
		amp *= 0.5
		fscale *= 2
	}
	return sum * (float32(int32(1)<<depth) / float32((int32(1)<<(depth+1))-1))
}

// Turbulence is the turbulence the legacy textures sample: depth+1 octaves of basis b at p/size, each at twice the frequency and half the amplitude of the last, normalized to [0, 1], and folded to |2n-1| per octave when hard. The Noise F-curve modifier's legacy noise is this over Blender Original.
func Turbulence(size, x, y, z float32, depth int, hard bool, b Basis) float32 {
	return genericTurbulence(size, x, y, z, depth, hard, b)
}

// MusgraveType is the Musgrave texture's fractal, numbered as Blender stores it (Tex.stype).
type MusgraveType int

// The Musgrave fractals.
const (
	Multifractal MusgraveType = iota
	RidgedMultifractal
	HybridMultifractal
	FBM
	HeteroTerrain
)

// fBM sums octaves of a signed basis with amplitude lacunarity^-H per octave; a fractional octave count blends in the last one.
func fBM(x, y, z, h, lacunarity, octaves float32, b Basis) float32 {
	value, pwr := float32(0), float32(1)
	pwHL := powf(lacunarity, -h)
	for i := 0; i < int(int32(octaves)); i++ {
		value += float32(Signed(b, x, y, z) * pwr)
		pwr *= pwHL
		x, y, z = x*lacunarity, y*lacunarity, z*lacunarity
	}
	if rmd := octaves - floorf(octaves); rmd != 0 {
		value += float32(rmd * Signed(b, x, y, z) * pwr)
	}
	return value
}

func multiFractal(x, y, z, h, lacunarity, octaves float32, b Basis) float32 {
	value, pwr := float32(1), float32(1)
	pwHL := powf(lacunarity, -h)
	for i := 0; i < int(int32(octaves)); i++ {
		value *= float32(pwr*Signed(b, x, y, z)) + 1
		pwr *= pwHL
		x, y, z = x*lacunarity, y*lacunarity, z*lacunarity
	}
	if rmd := octaves - floorf(octaves); rmd != 0 {
		value *= float32(rmd*Signed(b, x, y, z)*pwr) + 1
	}
	return value
}

func heteroTerrain(x, y, z, h, lacunarity, octaves, offset float32, b Basis) float32 {
	pwHL := powf(lacunarity, -h)
	pwr := pwHL
	value := offset + Signed(b, x, y, z)
	x, y, z = x*lacunarity, y*lacunarity, z*lacunarity
	for i := 1; i < int(int32(octaves)); i++ {
		increment := float32((Signed(b, x, y, z) + offset) * pwr * value)
		value += increment
		pwr *= pwHL
		x, y, z = x*lacunarity, y*lacunarity, z*lacunarity
	}
	if rmd := octaves - floorf(octaves); rmd != 0 {
		increment := float32((Signed(b, x, y, z) + offset) * pwr * value)
		value += float32(rmd * increment)
	}
	return value
}

func hybridMultiFractal(x, y, z, h, lacunarity, octaves, offset, gain float32, b Basis) float32 {
	pwHL := powf(lacunarity, -h)
	pwr := pwHL
	result := Signed(b, x, y, z) + offset
	weight := gain * result
	x, y, z = x*lacunarity, y*lacunarity, z*lacunarity
	for i := 1; weight > 0.001 && i < int(int32(octaves)); i++ {
		if weight > 1 {
			weight = 1
		}
		signal := float32((Signed(b, x, y, z) + offset) * pwr)
		pwr *= pwHL
		result += float32(weight * signal)
		weight *= gain * signal
		x, y, z = x*lacunarity, y*lacunarity, z*lacunarity
	}
	if rmd := octaves - floorf(octaves); rmd != 0 {
		result += float32(rmd * float32((Signed(b, x, y, z)+offset)*pwr))
	}
	return result
}

func ridgedMultiFractal(x, y, z, h, lacunarity, octaves, offset, gain float32, b Basis) float32 {
	pwHL := powf(lacunarity, -h)
	pwr := pwHL
	signal := offset - fabsf(Signed(b, x, y, z))
	signal *= signal
	result := signal
	for i := 1; i < int(int32(octaves)); i++ {
		x, y, z = x*lacunarity, y*lacunarity, z*lacunarity
		weight := signal * gain
		if weight > 1 {
			weight = 1
		} else if weight < 0 {
			weight = 0
		}
		signal = offset - fabsf(Signed(b, x, y, z))
		signal *= signal
		signal *= weight
		result += float32(signal * pwr)
		pwr *= pwHL
	}
	return result
}

// variableLacunarity samples basis b2 at a point displaced by basis b1, scaled by distortion: the Distorted Noise texture.
func variableLacunarity(x, y, z, distortion float32, b1, b2 Basis) float32 {
	rx := float32(Signed(b1, x+13.5, y+13.5, z+13.5) * distortion)
	ry := float32(Signed(b1, x, y, z) * distortion)
	rz := float32(Signed(b1, x-13.5, y-13.5, z-13.5) * distortion)
	return Signed(b2, x+rx, y+ry, z+rz)
}
