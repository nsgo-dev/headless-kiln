package mediatrimsheet

import (
	"fmt"
	"image"
	"image/color"
	"math"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediatexpack"
)

// NoiseType names a seamless tileable procedural noise or shader mask pattern.
type NoiseType string

const (
	NoisePerlin         NoiseType = "perlin"
	NoiseFBM            NoiseType = "fbm"
	NoiseRidged         NoiseType = "ridged"
	NoiseVoronoi        NoiseType = "voronoi"
	NoiseVoronoiEdge    NoiseType = "voronoi-edge"
	NoiseWorleyFBM      NoiseType = "worley-fbm"
	NoiseCurl           NoiseType = "curl"
	NoiseBlueNoise      NoiseType = "blue-noise"
	NoiseChecker        NoiseType = "checker"
	NoiseRadialGradient NoiseType = "radial-gradient"
	NoiseVignette       NoiseType = "vignette"
	NoiseCaustics       NoiseType = "caustics"
	NoiseMarble         NoiseType = "marble"
	NoiseWoodRings      NoiseType = "wood-rings"
)

const (
	DefaultNoiseType     = NoiseFBM
	DefaultNoiseSize     = 512
	DefaultNoiseScale    = 8
	DefaultNoiseOctaves  = 4
	DefaultNoiseSeed     = int64(1)
	DefaultNoiseContrast = 1.0
	DefaultNoiseBitDepth = 8
	MinNoiseSize         = 8
	MaxNoiseSize         = 4096
	MinNoiseScale        = 1
	MaxNoiseScale        = 256
	MinNoiseOctaves      = 1
	MaxNoiseOctaves      = 8
)

// NoiseTypes returns all 14 supported seamless procedural noise pattern names in stable order.
func NoiseTypes() []string {
	return []string{
		string(NoisePerlin),
		string(NoiseFBM),
		string(NoiseRidged),
		string(NoiseVoronoi),
		string(NoiseVoronoiEdge),
		string(NoiseWorleyFBM),
		string(NoiseCurl),
		string(NoiseBlueNoise),
		string(NoiseChecker),
		string(NoiseRadialGradient),
		string(NoiseVignette),
		string(NoiseCaustics),
		string(NoiseMarble),
		string(NoiseWoodRings),
	}
}

// ParseNoiseType validates and normalizes a procedural noise pattern name.
func ParseNoiseType(raw string) (NoiseType, error) {
	t := NoiseType(strings.ToLower(strings.TrimSpace(raw)))
	switch t {
	case NoisePerlin, NoiseFBM, NoiseRidged, NoiseVoronoi, NoiseVoronoiEdge,
		NoiseWorleyFBM, NoiseCurl, NoiseBlueNoise, NoiseChecker,
		NoiseRadialGradient, NoiseVignette, NoiseCaustics, NoiseMarble, NoiseWoodRings:
		return t, nil
	default:
		return "", fmt.Errorf("unknown noise type %q (want %s)", raw, strings.Join(NoiseTypes(), ", "))
	}
}

// ParsePackRGBA parses a comma-separated 4-channel shader noise pack specification "r,g,b,a".
func ParsePackRGBA(raw string) ([]NoiseType, error) {
	parts := strings.Split(raw, ",")
	if len(parts) != 4 {
		return nil, fmt.Errorf("want 4 comma-separated noise types for R,G,B,A (e.g. fbm,voronoi,ridged,curl), got %d", len(parts))
	}
	out := make([]NoiseType, 4)
	for i, p := range parts {
		nt, err := ParseNoiseType(p)
		if err != nil {
			return nil, fmt.Errorf("channel %d: %w", i, err)
		}
		out[i] = nt
	}
	return out, nil
}

// NoiseOptions configures seamless tileable procedural noise or 4-channel RGBA mask synthesis.
type NoiseOptions struct {
	Type     NoiseType   // pattern type when PackRGBA is empty (empty defaults to DefaultNoiseType)
	PackRGBA []NoiseType // optional 4 patterns packed into R, G, B, A of one RGBA texture
	Size     int         // square output resolution in pixels (0 defaults to DefaultNoiseSize)
	Scale    int         // integer tiling frequency on [0,1)^2 (0 defaults to DefaultNoiseScale)
	Octaves  int         // octave count 1..8 (0 defaults to DefaultNoiseOctaves)
	Seed     int64       // deterministic integer seed
	Invert   bool        // invert output values (1 - v)
	Contrast float64     // contrast multiplier around 0.5 (0 defaults to DefaultNoiseContrast)
	BitDepth int         // output PNG bit depth: 8 or 16 (0 defaults to DefaultNoiseBitDepth)
}

// NoiseResult holds the generated seamless noise image and resolved metadata.
type NoiseResult struct {
	Type     NoiseType
	PackRGBA []NoiseType
	Size     int
	Scale    int
	Octaves  int
	Seed     int64
	Invert   bool
	Contrast float64
	BitDepth int
	Channels int         // 1 (grayscale) or 4 (RGBA for standalone curl or pack-rgba)
	Image    image.Image // *image.Gray, *image.Gray16, *image.NRGBA, or *image.NRGBA64
}

// GenerateNoise synthesizes a deterministic, seamless tileable procedural noise texture
// or 4-channel RGBA shader mask atlas on [0,1)^2.
func GenerateNoise(opts NoiseOptions) (*NoiseResult, error) {
	size := opts.Size
	if size == 0 {
		size = DefaultNoiseSize
	}
	if size < MinNoiseSize || size > MaxNoiseSize {
		return nil, fmt.Errorf("size must be between %d and %d, got %d", MinNoiseSize, MaxNoiseSize, size)
	}

	scale := opts.Scale
	if scale == 0 {
		scale = DefaultNoiseScale
	}
	if scale < MinNoiseScale || scale > MaxNoiseScale {
		return nil, fmt.Errorf("scale must be between %d and %d, got %d", MinNoiseScale, MaxNoiseScale, scale)
	}

	octaves := opts.Octaves
	if octaves == 0 {
		octaves = DefaultNoiseOctaves
	}
	if octaves < MinNoiseOctaves || octaves > MaxNoiseOctaves {
		return nil, fmt.Errorf("octaves must be between %d and %d, got %d", MinNoiseOctaves, MaxNoiseOctaves, octaves)
	}

	contrast := opts.Contrast
	if contrast == 0 {
		contrast = DefaultNoiseContrast
	}
	if math.IsNaN(contrast) || math.IsInf(contrast, 0) || contrast < 0 {
		return nil, fmt.Errorf("contrast must be finite and > 0, got %v", opts.Contrast)
	}

	bitDepth := opts.BitDepth
	if bitDepth == 0 {
		bitDepth = DefaultNoiseBitDepth
	}
	if bitDepth != 8 && bitDepth != 16 {
		return nil, fmt.Errorf("bit-depth must be 8 or 16, got %d", bitDepth)
	}

	baseSeed := uint64(opts.Seed) ^ 0x9e3779b97f4a7c15

	if len(opts.PackRGBA) > 0 {
		if len(opts.PackRGBA) != 4 {
			return nil, fmt.Errorf("pack-rgba requires exactly 4 noise types, got %d", len(opts.PackRGBA))
		}
		pack := make([]NoiseType, 4)
		var fields [4][]float64
		for ch := range 4 {
			nt, err := ParseNoiseType(string(opts.PackRGBA[ch]))
			if err != nil {
				return nil, fmt.Errorf("pack-rgba channel %d: %w", ch, err)
			}
			pack[ch] = nt
			// Decorrelate per-channel seeds so identical patterns across channels remain independent.
			chSeed := HashUint64(baseSeed, uint64(ch+1), 0x517cc1b727220a95)
			fields[ch] = evalScalarField(nt, size, scale, octaves, chSeed, contrast, opts.Invert)
		}

		img := encodeRGBAImage(size, bitDepth, fields[0], fields[1], fields[2], fields[3])
		return &NoiseResult{
			PackRGBA: pack,
			Size:     size,
			Scale:    scale,
			Octaves:  octaves,
			Seed:     opts.Seed,
			Invert:   opts.Invert,
			Contrast: contrast,
			BitDepth: bitDepth,
			Channels: 4,
			Image:    img,
		}, nil
	}

	nt := opts.Type
	if strings.TrimSpace(string(nt)) == "" {
		nt = DefaultNoiseType
	} else {
		var err error
		nt, err = ParseNoiseType(string(nt))
		if err != nil {
			return nil, err
		}
	}

	if nt == NoiseCurl {
		rField, gField, bField := evalCurlRGField(size, scale, octaves, baseSeed, contrast, opts.Invert)
		aField := make([]float64, size*size)
		for i := range aField {
			aField[i] = 1.0
		}
		img := encodeRGBAImage(size, bitDepth, rField, gField, bField, aField)
		return &NoiseResult{
			Type:     nt,
			Size:     size,
			Scale:    scale,
			Octaves:  octaves,
			Seed:     opts.Seed,
			Invert:   opts.Invert,
			Contrast: contrast,
			BitDepth: bitDepth,
			Channels: 4,
			Image:    img,
		}, nil
	}

	field := evalScalarField(nt, size, scale, octaves, baseSeed, contrast, opts.Invert)
	img := encodeGrayImage(size, bitDepth, field)
	return &NoiseResult{
		Type:     nt,
		Size:     size,
		Scale:    scale,
		Octaves:  octaves,
		Seed:     opts.Seed,
		Invert:   opts.Invert,
		Contrast: contrast,
		BitDepth: bitDepth,
		Channels: 1,
		Image:    img,
	}, nil
}

func encodeGrayImage(size, bitDepth int, field []float64) image.Image {
	if bitDepth == 16 {
		img := image.NewGray16(image.Rect(0, 0, size, size))
		for y := range size {
			row := y * size
			for x := range size {
				img.SetGray16(x, y, color.Gray16{Y: quantizeU16(field[row+x])})
			}
		}
		return img
	}
	img := image.NewGray(image.Rect(0, 0, size, size))
	for y := range size {
		row := y * size
		dstRow := y * img.Stride
		for x := range size {
			img.Pix[dstRow+x] = mediatexpack.QuantizeU8(field[row+x])
		}
	}
	return img
}

func encodeRGBAImage(size, bitDepth int, rf, gf, bf, af []float64) image.Image {
	if bitDepth == 16 {
		img := image.NewNRGBA64(image.Rect(0, 0, size, size))
		for y := range size {
			row := y * size
			for x := range size {
				idx := row + x
				img.SetNRGBA64(x, y, color.NRGBA64{
					R: quantizeU16(rf[idx]),
					G: quantizeU16(gf[idx]),
					B: quantizeU16(bf[idx]),
					A: quantizeU16(af[idx]),
				})
			}
		}
		return img
	}
	img := image.NewNRGBA(image.Rect(0, 0, size, size))
	for y := range size {
		row := y * size
		dstRow := y * img.Stride
		for x := range size {
			idx := row + x
			off := dstRow + x*4
			img.Pix[off+0] = mediatexpack.QuantizeU8(rf[idx])
			img.Pix[off+1] = mediatexpack.QuantizeU8(gf[idx])
			img.Pix[off+2] = mediatexpack.QuantizeU8(bf[idx])
			img.Pix[off+3] = mediatexpack.QuantizeU8(af[idx])
		}
	}
	return img
}

func quantizeU16(v float64) uint16 {
	return uint16(math.Round(mediatexpack.Clamp01(v) * 65535.0))
}

func postProcessNoise(v, contrast float64, invert bool) float64 {
	v = mediatexpack.Clamp01((v-0.5)*contrast + 0.5)
	if invert {
		v = 1.0 - v
	}
	return v
}

func evalScalarField(nt NoiseType, size, scale, octaves int, seed uint64, contrast float64, invert bool) []float64 {
	out := make([]float64, size*size)

	if nt == NoiseBlueNoise {
		tile, tileSize := generateBlueNoiseTile(size, seed)
		for y := range size {
			ty := y % tileSize
			row := y * size
			tRow := ty * tileSize
			for x := range size {
				v := tile[tRow+(x%tileSize)]
				out[row+x] = postProcessNoise(v, contrast, invert)
			}
		}
		return out
	}

	if nt == NoiseCurl {
		_, _, mag := evalCurlRGField(size, scale, octaves, seed, contrast, invert)
		return mag
	}

	invSize := 1.0 / float64(size)
	for y := range size {
		vCoord := (float64(y) + 0.5) * invSize
		row := y * size
		for x := range size {
			uCoord := (float64(x) + 0.5) * invSize
			val := evalNoiseSample(nt, uCoord, vCoord, scale, octaves, seed)
			out[row+x] = postProcessNoise(val, contrast, invert)
		}
	}
	return out
}

// evalCurlRGField computes a 2D divergence-free curl vector field (R=vx, G=vy, B=magnitude)
// from a seamless periodic FBM scalar potential on [0,1)^2.
func evalCurlRGField(size, scale, octaves int, seed uint64, contrast float64, invert bool) (rField, gField, bField []float64) {
	n := size * size
	psi := make([]float64, n)
	invSize := 1.0 / float64(size)
	for y := range size {
		vc := (float64(y) + 0.5) * invSize
		row := y * size
		for x := range size {
			uc := (float64(x) + 0.5) * invSize
			psi[row+x] = EvalFBM2D(uc, vc, scale, octaves, seed)
		}
	}

	rField = make([]float64, n)
	gField = make([]float64, n)
	bField = make([]float64, n)

	// Normalize finite-difference derivatives by resolution and frequency so curl fills [-1,1].
	gain := float64(size) / (float64(scale) * 3.2)
	for y := range size {
		ym := (y - 1 + size) % size
		yp := (y + 1) % size
		row := y * size
		for x := range size {
			xm := (x - 1 + size) % size
			xp := (x + 1) % size
			dPsiDx := (psi[row+xp] - psi[row+xm]) * 0.5 * gain
			dPsiDy := (psi[yp*size+x] - psi[ym*size+x]) * 0.5 * gain

			// 2D curl of scalar potential: (dPsi/dy, -dPsi/dx)
			vx := dPsiDy
			vy := -dPsiDx
			mag := mediatexpack.Clamp01(math.Hypot(vx, vy))

			idx := row + x
			rField[idx] = postProcessNoise(mediatexpack.Clamp01(vx*0.5+0.5), contrast, invert)
			gField[idx] = postProcessNoise(mediatexpack.Clamp01(vy*0.5+0.5), contrast, invert)
			bField[idx] = postProcessNoise(mag, contrast, invert)
		}
	}
	return rField, gField, bField
}

// evalNoiseSample evaluates a single seamless scalar pattern at (u, v) in [0, 1)^2.
func evalNoiseSample(nt NoiseType, u, v float64, scale, octaves int, seed uint64) float64 {
	switch nt {
	case NoisePerlin:
		return mediatexpack.Clamp01(periodicPerlin2D(u, v, scale, seed)*0.5 + 0.5)
	case NoiseFBM:
		return EvalFBM2D(u, v, scale, octaves, seed)
	case NoiseRidged:
		return EvalRidged2D(u, v, scale, octaves, seed)
	case NoiseVoronoi:
		return EvalVoronoi2D(u, v, scale, seed)
	case NoiseVoronoiEdge:
		return EvalVoronoiEdge2D(u, v, scale, seed)
	case NoiseWorleyFBM:
		return evalWorleyFBM2D(u, v, scale, octaves, seed)
	case NoiseChecker:
		return evalChecker2D(u, v, scale)
	case NoiseRadialGradient:
		return evalRadialGradient2D(u, v)
	case NoiseVignette:
		return evalVignette2D(u, v)
	case NoiseCaustics:
		return evalCaustics2D(u, v, scale, seed)
	case NoiseMarble:
		return evalMarble2D(u, v, scale, octaves, seed)
	case NoiseWoodRings:
		return evalWoodRings2D(u, v, scale, octaves, seed)
	default:
		return 0
	}
}

// 16 isotropic unit gradient directions for fast, artifact-free 2D periodic Perlin noise.
var perlinGrad2D = [16][2]float64{
	{1.0, 0.0},
	{0.9238795325112867, 0.3826834323650898},
	{0.7071067811865476, 0.7071067811865475},
	{0.38268343236508984, 0.9238795325112867},
	{0.0, 1.0},
	{-0.3826834323650897, 0.9238795325112867},
	{-0.7071067811865475, 0.7071067811865476},
	{-0.9238795325112867, 0.3826834323650899},
	{-1.0, 0.0},
	{-0.9238795325112868, -0.38268343236508967},
	{-0.7071067811865477, -0.7071067811865475},
	{-0.3826834323650899, -0.9238795325112867},
	{0.0, -1.0},
	{0.38268343236508967, -0.9238795325112868},
	{0.7071067811865474, -0.7071067811865477},
	{0.9238795325112866, -0.3826834323650899},
}

// periodicPerlin2D evaluates 2D gradient Perlin noise in [-1, 1] with exact integer period on [0,1)^2.
func periodicPerlin2D(u, v float64, period int, seed uint64) float64 {
	x := u * float64(period)
	y := v * float64(period)
	ix := int(math.Floor(x))
	iy := int(math.Floor(y))
	fx := x - float64(ix)
	fy := y - float64(iy)

	x0 := ModPos(ix, period)
	x1 := ModPos(ix+1, period)
	y0 := ModPos(iy, period)
	y1 := ModPos(iy+1, period)

	g00 := perlinGrad2D[HashUint64(uint64(x0), uint64(y0), seed)&15]
	g10 := perlinGrad2D[HashUint64(uint64(x1), uint64(y0), seed)&15]
	g01 := perlinGrad2D[HashUint64(uint64(x0), uint64(y1), seed)&15]
	g11 := perlinGrad2D[HashUint64(uint64(x1), uint64(y1), seed)&15]

	d00 := g00[0]*fx + g00[1]*fy
	d10 := g10[0]*(fx-1.0) + g10[1]*fy
	d01 := g01[0]*fx + g01[1]*(fy-1.0)
	d11 := g11[0]*(fx-1.0) + g11[1]*(fy-1.0)

	tx := fade5(fx)
	ty := fade5(fy)
	nx0 := Lerp(d00, d10, tx)
	nx1 := Lerp(d01, d11, tx)
	val := Lerp(nx0, nx1, ty) * math.Sqrt2
	if val < -1.0 {
		return -1.0
	}
	if val > 1.0 {
		return 1.0
	}
	return val
}

func EvalFBM2D(u, v float64, scale, octaves int, seed uint64) float64 {
	sum := 0.0
	amp := 0.5
	norm := 0.0
	p := scale
	for i := range octaves {
		n := periodicPerlin2D(u, v, p, seed+uint64(i)*0x9e3779b97f4a7c15)
		sum += amp * (n*0.5 + 0.5)
		norm += amp
		amp *= 0.5
		p *= 2
	}
	if norm == 0 {
		return 0
	}
	return mediatexpack.Clamp01(sum / norm)
}

func EvalRidged2D(u, v float64, scale, octaves int, seed uint64) float64 {
	sum := 0.0
	amp := 0.5
	norm := 0.0
	weight := 1.0
	p := scale
	for i := range octaves {
		n := 1.0 - math.Abs(periodicPerlin2D(u, v, p, seed+uint64(i)*0xbf58476d1ce4e5b9))
		n = n * n * weight
		weight = mediatexpack.Clamp01(n * 2.0)
		sum += n * amp
		norm += amp
		amp *= 0.5
		p *= 2
	}
	if norm == 0 {
		return 0
	}
	return mediatexpack.Clamp01(sum / norm)
}

func EvalVoronoi2D(u, v float64, period int, seed uint64) float64 {
	fx := u * float64(period)
	fy := v * float64(period)
	ix := int(math.Floor(fx))
	iy := int(math.Floor(fy))

	minDistSq := math.MaxFloat64
	for dy := -1; dy <= 1; dy++ {
		for dx := -1; dx <= 1; dx++ {
			cx := ix + dx
			cy := iy + dy
			wx := ModPos(cx, period)
			wy := ModPos(cy, period)
			px := float64(cx) + 0.08 + 0.84*HashFloat(uint64(wx), uint64(wy)*31+1, seed)
			py := float64(cy) + 0.08 + 0.84*HashFloat(uint64(wx), uint64(wy)*31+2, seed)
			ddx := px - fx
			ddy := py - fy
			dSq := ddx*ddx + ddy*ddy
			if dSq < minDistSq {
				minDistSq = dSq
			}
		}
	}
	return mediatexpack.Clamp01(math.Sqrt(minDistSq))
}

// evalVoronoiEdge2D computes exact Euclidean distance to the nearest Voronoi cell boundary
// on a periodic [0,1)^2 grid (zero triple-junction artifacts).
func EvalVoronoiEdge2D(u, v float64, period int, seed uint64) float64 {
	fx := u * float64(period)
	fy := v * float64(period)
	ix := int(math.Floor(fx))
	iy := int(math.Floor(fy))

	var pts [9][2]float64
	bestIdx := 0
	minDistSq := math.MaxFloat64
	k := 0
	for dy := -1; dy <= 1; dy++ {
		for dx := -1; dx <= 1; dx++ {
			cx := ix + dx
			cy := iy + dy
			wx := ModPos(cx, period)
			wy := ModPos(cy, period)
			px := float64(cx) + 0.08 + 0.84*HashFloat(uint64(wx), uint64(wy)*31+1, seed) - fx
			py := float64(cy) + 0.08 + 0.84*HashFloat(uint64(wx), uint64(wy)*31+2, seed) - fy
			pts[k] = [2]float64{px, py}
			dSq := px*px + py*py
			if dSq < minDistSq {
				minDistSq = dSq
				bestIdx = k
			}
			k++
		}
	}

	v1 := pts[bestIdx]
	minEdge := math.MaxFloat64
	for i := range 9 {
		if i == bestIdx {
			continue
		}
		vj := pts[i]
		diffX := vj[0] - v1[0]
		diffY := vj[1] - v1[1]
		lenDiff := math.Hypot(diffX, diffY)
		if lenDiff <= 1e-12 {
			continue
		}
		midX := 0.5 * (v1[0] + vj[0])
		midY := 0.5 * (v1[1] + vj[1])
		d := (midX*diffX + midY*diffY) / lenDiff
		if d < minEdge {
			minEdge = d
		}
	}
	if minEdge < 0 {
		minEdge = 0
	}
	return mediatexpack.Clamp01(minEdge * 2.0)
}

func evalWorleyFBM2D(u, v float64, scale, octaves int, seed uint64) float64 {
	sum := 0.0
	amp := 0.5
	norm := 0.0
	p := scale
	for i := range octaves {
		cell := 1.0 - EvalVoronoi2D(u, v, p, seed+uint64(i)*0x94d049bb133111eb)
		sum += amp * cell
		norm += amp
		amp *= 0.5
		p *= 2
	}
	if norm == 0 {
		return 0
	}
	return mediatexpack.Clamp01(sum / norm)
}

func evalChecker2D(u, v float64, scale int) float64 {
	// 2*scale squares per axis ensures an even parity count and exact seamless tiling for all integer scales.
	n := scale * 2
	ix := int(math.Floor(u * float64(n)))
	iy := int(math.Floor(v * float64(n)))
	if (ix+iy)&1 == 0 {
		return 1.0
	}
	return 0.0
}

func evalRadialGradient2D(u, v float64) float64 {
	dx := (u - 0.5) * 2.0
	dy := (v - 0.5) * 2.0
	return mediatexpack.Clamp01(1.0 - math.Hypot(dx, dy))
}

func evalVignette2D(u, v float64) float64 {
	dx := (u - 0.5) * 2.0
	dy := (v - 0.5) * 2.0
	return 1.0 - Smoothstep(0.35, 1.0, math.Hypot(dx, dy))
}

func evalCaustics2D(u, v float64, scale int, seed uint64) float64 {
	c1 := periodicVoronoiRidge(u, v, 0.0, scale, seed)
	scale2 := scale + max(1, scale/2)
	c2 := periodicVoronoiRidge(u+0.37, v+0.21, 0.0, scale2, seed^0x5555555555555555)
	return mediatexpack.Clamp01(c1*0.72 + c2*0.48)
}

func evalMarble2D(u, v float64, scale, octaves int, seed uint64) float64 {
	warp := EvalFBM2D(u, v, scale, octaves, seed)
	phase := 2.0*math.Pi*(u*float64(scale)+v*float64(scale)) + (warp-0.5)*7.5
	return mediatexpack.Clamp01(math.Pow(0.5+0.5*math.Sin(phase), 0.75))
}

func evalWoodRings2D(u, v float64, scale, octaves int, seed uint64) float64 {
	r := math.Hypot(u-0.5, v-0.5)
	warpScale := max(1, scale/2)
	warp := EvalFBM2D(u, v, warpScale, octaves, seed)
	grainOcts := min(octaves, 3)
	grain := EvalFBM2D(u, v, scale*2, grainOcts, seed^0x7777777777777777)
	ring := 0.5 + 0.5*math.Sin(2.0*math.Pi*(r*float64(scale)+(warp-0.5)*1.2))
	return mediatexpack.Clamp01(math.Pow(ring, 0.65)*0.85 + grain*0.15)
}

// --- Deterministic Tileable Void-and-Cluster Blue Noise ---

// chooseBlueNoiseTileSize selects a toroidal tile size T <= 64 that divides size
// whenever possible so the resulting blue noise tiles seamlessly across the full output.
func chooseBlueNoiseTileSize(size int) int {
	if size <= 64 {
		return size
	}
	for d := 64; d >= 16; d-- {
		if size%d == 0 {
			return d
		}
	}
	if size <= 96 {
		return size
	}
	return 64
}

// generateBlueNoiseTile synthesizes a deterministic tileable blue-noise dither matrix
// using Ulichney's void-and-cluster algorithm with incremental toroidal Gaussian energy updates.
func generateBlueNoiseTile(size int, seed uint64) ([]float64, int) {
	T := chooseBlueNoiseTileSize(size)
	N := T * T

	// Precompute truncated Gaussian kernel (sigma = 1.9, radius <= 6).
	const sigma = 1.9
	rad := min(6, T/2)
	kWidth := 2*rad + 1
	kernel := make([]float64, kWidth*kWidth)
	inv2Sig2 := 1.0 / (2.0 * sigma * sigma)
	for dy := -rad; dy <= rad; dy++ {
		for dx := -rad; dx <= rad; dx++ {
			kernel[(dy+rad)*kWidth+(dx+rad)] = math.Exp(-float64(dx*dx+dy*dy) * inv2Sig2)
		}
	}

	updateEnergy := func(energy []float64, idx int, delta float64) {
		cx := idx % T
		cy := idx / T
		for dy := -rad; dy <= rad; dy++ {
			ny := cy + dy
			if ny < 0 {
				ny += T
			} else if ny >= T {
				ny -= T
			}
			row := ny * T
			kRow := (dy + rad) * kWidth
			for dx := -rad; dx <= rad; dx++ {
				nx := cx + dx
				if nx < 0 {
					nx += T
				} else if nx >= T {
					nx -= T
				}
				energy[row+nx] += delta * kernel[kRow+(dx+rad)]
			}
		}
	}

	// Deterministic initial binary pattern (~10% ones via seeded Fisher-Yates shuffle).
	perm := make([]int, N)
	for i := range N {
		perm[i] = i
	}
	rng := seed ^ 0xd1b54a32d192ed03
	nextU64 := func() uint64 {
		rng += 0x9e3779b97f4a7c15
		z := rng
		z = (z ^ (z >> 30)) * 0xbf58476d1ce4e5b9
		z = (z ^ (z >> 27)) * 0x94d049bb133111eb
		return z ^ (z >> 31)
	}
	for i := N - 1; i > 0; i-- {
		j := int(nextU64() % uint64(i+1))
		perm[i], perm[j] = perm[j], perm[i]
	}

	nInit := max(1, N/10)
	if nInit >= N/2 {
		nInit = max(1, N/4)
	}

	initPattern := make([]bool, N)
	initEnergy := make([]float64, N)
	for i := range nInit {
		idx := perm[i]
		initPattern[idx] = true
		updateEnergy(initEnergy, idx, 1.0)
	}

	// Phase 0: relax initial binary pattern by swapping tightest cluster with largest void.
	maxSwaps := N
	for range maxSwaps {
		bestCluster := -1
		maxE := -1.0
		for i := range N {
			if initPattern[i] && initEnergy[i] > maxE {
				maxE = initEnergy[i]
				bestCluster = i
			}
		}
		initPattern[bestCluster] = false
		updateEnergy(initEnergy, bestCluster, -1.0)

		bestVoid := -1
		minE := math.MaxFloat64
		for i := range N {
			if !initPattern[i] && initEnergy[i] < minE {
				minE = initEnergy[i]
				bestVoid = i
			}
		}
		initPattern[bestVoid] = true
		updateEnergy(initEnergy, bestVoid, 1.0)

		if bestVoid == bestCluster {
			break
		}
	}

	rank := make([]int, N)

	// Phase 1: remove initial ones from tightest cluster -> ranks [nInit-1 .. 0].
	pat := make([]bool, N)
	copy(pat, initPattern)
	eng := make([]float64, N)
	copy(eng, initEnergy)
	for r := nInit - 1; r >= 0; r-- {
		bestCluster := -1
		maxE := -1.0
		for i := range N {
			if pat[i] && eng[i] > maxE {
				maxE = eng[i]
				bestCluster = i
			}
		}
		pat[bestCluster] = false
		updateEnergy(eng, bestCluster, -1.0)
		rank[bestCluster] = r
	}

	// Phase 2: insert ones into largest void -> ranks [nInit .. N/2-1].
	copy(pat, initPattern)
	copy(eng, initEnergy)
	half := N / 2
	for r := nInit; r < half; r++ {
		bestVoid := -1
		minE := math.MaxFloat64
		for i := range N {
			if !pat[i] && eng[i] < minE {
				minE = eng[i]
				bestVoid = i
			}
		}
		pat[bestVoid] = true
		updateEnergy(eng, bestVoid, 1.0)
		rank[bestVoid] = r
	}

	// Phase 3: invert binary pattern (track remaining zeros) and peel tightest zero clusters -> ranks [N/2 .. N-1].
	invEng := make([]float64, N)
	for i := range N {
		if !pat[i] {
			updateEnergy(invEng, i, 1.0)
		}
	}
	for r := half; r < N; r++ {
		bestCluster := -1
		maxE := -1.0
		for i := range N {
			if !pat[i] && invEng[i] > maxE {
				maxE = invEng[i]
				bestCluster = i
			}
		}
		pat[bestCluster] = true
		updateEnergy(invEng, bestCluster, -1.0)
		rank[bestCluster] = r
	}

	out := make([]float64, N)
	invN := 1.0 / float64(N)
	for i := range N {
		out[i] = (float64(rank[i]) + 0.5) * invN
	}
	return out, T
}
