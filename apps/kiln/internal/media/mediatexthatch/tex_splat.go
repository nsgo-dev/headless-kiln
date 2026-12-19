package mediatexthatch

import (
	"fmt"
	"image"
	_ "image/jpeg"
	_ "image/png"
	"math"
	"os"
	"path/filepath"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediaexr"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediatexpack"
)

// Supported biome presets for SynthesizeTexSplat and SynthesizeTexSplatFile.
const (
	TexSplatPresetAlpine   = "alpine"
	TexSplatPresetDesert   = "desert"
	TexSplatPresetVolcanic = "volcanic"
	TexSplatPresetCoastal  = "coastal"
	TexSplatPresetTundra   = "tundra"
)

const (
	tsplMinBlend    = 0.01
	tsplMaxBlend    = 0.5
	tsplMinStrength = 0.1
	tsplMaxStrength = 20.0
	tsplMaxNoise    = 0.5
	tsplDefaultSeed = int64(1)
)

type tsplPresetSpec struct {
	sandHeight float64
	snowHeight float64
	rockSlope  float64
	blend      float64
	strength   float64
	noise      float64
}

var tsplPresets = map[string]tsplPresetSpec{
	TexSplatPresetAlpine: {
		sandHeight: 0.25,
		snowHeight: 0.72,
		rockSlope:  0.35,
		blend:      0.12,
		strength:   4.0,
		noise:      0.06,
	},
	TexSplatPresetDesert: {
		sandHeight: 0.68,
		snowHeight: 0.96,
		rockSlope:  0.30,
		blend:      0.14,
		strength:   4.5,
		noise:      0.08,
	},
	TexSplatPresetVolcanic: {
		sandHeight: 0.22,
		snowHeight: 0.86,
		rockSlope:  0.22,
		blend:      0.10,
		strength:   5.5,
		noise:      0.07,
	},
	TexSplatPresetCoastal: {
		sandHeight: 0.38,
		snowHeight: 0.92,
		rockSlope:  0.42,
		blend:      0.14,
		strength:   3.5,
		noise:      0.05,
	},
	TexSplatPresetTundra: {
		sandHeight: 0.14,
		snowHeight: 0.48,
		rockSlope:  0.38,
		blend:      0.12,
		strength:   4.0,
		noise:      0.06,
	},
}

// TexSplatOptions configures SynthesizeTexSplat and SynthesizeTexSplatFile.
// Unset numeric fields inherit the chosen Preset defaults (alpine when Preset is
// empty). Use the *Set booleans (or DefaultTexSplatOptions) when explicitly
// overriding a non-zero preset default to zero (such as SandHeight=0, Noise=0,
// or Seed=0).
type TexSplatOptions struct {
	Preset        string
	SandHeight    float64
	SandHeightSet bool
	SnowHeight    float64
	SnowHeightSet bool
	RockSlope     float64
	RockSlopeSet  bool
	Blend         float64
	BlendSet      bool
	Strength      float64
	StrengthSet   bool
	Noise         float64
	NoiseSet      bool
	Seed          int64
	SeedSet       bool
	Wrap          bool
}

// DefaultTexSplatOptions returns terrain splat options for the default alpine
// preset with all default fields explicitly set.
func DefaultTexSplatOptions() TexSplatOptions {
	p := tsplPresets[TexSplatPresetAlpine]
	return TexSplatOptions{
		Preset:        TexSplatPresetAlpine,
		SandHeight:    p.sandHeight,
		SandHeightSet: true,
		SnowHeight:    p.snowHeight,
		SnowHeightSet: true,
		RockSlope:     p.rockSlope,
		RockSlopeSet:  true,
		Blend:         p.blend,
		BlendSet:      true,
		Strength:      p.strength,
		StrengthSet:   true,
		Noise:         p.noise,
		NoiseSet:      true,
		Seed:          tsplDefaultSeed,
		SeedSet:       true,
		Wrap:          false,
	}
}

// TexSplatReport summarizes a synthesized 4-layer RGBA terrain splat weight map.
type TexSplatReport struct {
	Input         string  `json:"input,omitempty"`
	Output        string  `json:"output,omitempty"`
	Width         int     `json:"width"`
	Height        int     `json:"height"`
	Preset        string  `json:"preset"`
	SandHeight    float64 `json:"sandHeight"`
	SnowHeight    float64 `json:"snowHeight"`
	RockSlope     float64 `json:"rockSlope"`
	Blend         float64 `json:"blend"`
	Strength      float64 `json:"strength"`
	Noise         float64 `json:"noise"`
	Seed          int64   `json:"seed"`
	Wrap          bool    `json:"wrap"`
	RockCoverage  float64 `json:"rockCoverage"`
	GrassCoverage float64 `json:"grassCoverage"`
	SandCoverage  float64 `json:"sandCoverage"`
	SnowCoverage  float64 `json:"snowCoverage"`
	MeanSlope     float64 `json:"meanSlope"`
}

type tsplResolved struct {
	preset     string
	sandHeight float64
	snowHeight float64
	rockSlope  float64
	blend      float64
	strength   float64
	noise      float64
	seed       int64
	wrap       bool
}

// ParseTexSplatPreset validates and normalizes a biome preset name.
func ParseTexSplatPreset(raw string) (string, error) {
	p := strings.ToLower(strings.TrimSpace(raw))
	if p == "" {
		return TexSplatPresetAlpine, nil
	}
	if _, ok := tsplPresets[p]; !ok {
		return "", fmt.Errorf("media: preset must be one of %q, %q, %q, %q, %q, got %q",
			TexSplatPresetAlpine, TexSplatPresetDesert, TexSplatPresetVolcanic,
			TexSplatPresetCoastal, TexSplatPresetTundra, raw)
	}
	return p, nil
}

// SynthesizeTexSplat derives a normalized 4-layer RGBA terrain splat weight map
// from src's luminance heightmap. Every output pixel satisfies R+G+B+A == 255
// with R=rock/cliff, G=grass/moss, B=sand/shore/dirt, and A=snow/peak.
func SynthesizeTexSplat(src image.Image, opts TexSplatOptions) (*image.NRGBA, TexSplatReport, error) {
	if src == nil {
		return nil, TexSplatReport{}, fmt.Errorf("media: input image is nil")
	}
	in := mediatexpack.InternalToNRGBA(src)
	w, h := in.Bounds().Dx(), in.Bounds().Dy()
	if w <= 0 || h <= 0 {
		return nil, TexSplatReport{}, fmt.Errorf("media: input image is empty")
	}

	cfg, err := tsplResolveOptions(opts)
	if err != nil {
		return nil, TexSplatReport{}, err
	}

	heights := make([]float64, w*h)
	for y := range h {
		sRow := y * in.Stride
		row := y * w
		for x := range w {
			po := sRow + x*4
			r := float64(in.Pix[po+0]) / 255.0
			g := float64(in.Pix[po+1]) / 255.0
			b := float64(in.Pix[po+2]) / 255.0
			heights[row+x] = 0.2126*r + 0.7152*g + 0.0722*b
		}
	}

	out := image.NewNRGBA(image.Rect(0, 0, w, h))
	hb := cfg.blend * 0.5
	invW := 1.0 / float64(w)
	invH := 1.0 / float64(h)

	var (
		sumRock  uint64
		sumGrass uint64
		sumSand  uint64
		sumSnow  uint64
		sumSlope float64
	)

	for y := range h {
		v := float64(y) * invH
		dRow := y * out.Stride
		for x := range w {
			u := float64(x) * invW
			hVal := heights[y*w+x]

			tl := tsplSampleHeight(heights, w, h, x-1, y-1, cfg.wrap)
			t := tsplSampleHeight(heights, w, h, x, y-1, cfg.wrap)
			tr := tsplSampleHeight(heights, w, h, x+1, y-1, cfg.wrap)
			l := tsplSampleHeight(heights, w, h, x-1, y, cfg.wrap)
			r := tsplSampleHeight(heights, w, h, x+1, y, cfg.wrap)
			bl := tsplSampleHeight(heights, w, h, x-1, y+1, cfg.wrap)
			b := tsplSampleHeight(heights, w, h, x, y+1, cfg.wrap)
			br := tsplSampleHeight(heights, w, h, x+1, y+1, cfg.wrap)

			gx := (-tl + tr - 2.0*l + 2.0*r - bl + br) * 0.125
			gy := (-tl - 2.0*t - tr + bl + 2.0*b + br) * 0.125
			slope := mediatexpack.Clamp01(math.Hypot(gx, gy) * cfg.strength)
			sumSlope += slope

			nDelta := 0.0
			if cfg.noise > 0 {
				nDelta = tsplNoise2D(u, v, cfg.seed) * cfg.noise
			}

			hEff := mediatexpack.Clamp01(hVal + nDelta)
			sEff := mediatexpack.Clamp01(slope + nDelta*0.5)

			wRock := tsplSmoothstep(cfg.rockSlope-hb, cfg.rockSlope+hb, sEff)
			nonRock := 1.0 - wRock

			sandMask := 1.0 - tsplSmoothstep(cfg.sandHeight-hb, cfg.sandHeight+hb, hEff)
			snowMask := tsplSmoothstep(cfg.snowHeight-hb, cfg.snowHeight+hb, hEff)
			grassMask := mediatexpack.Clamp01(1.0 - sandMask - snowMask)

			elevSum := sandMask + grassMask + snowMask
			var wSand, wGrass, wSnow float64
			if elevSum > 0 {
				invElev := nonRock / elevSum
				wSand = sandMask * invElev
				wGrass = grassMask * invElev
				wSnow = snowMask * invElev
			}

			qR, qG, qB, qA := tsplQuantizeSplat(wRock, wGrass, wSand, wSnow)
			dOff := dRow + x*4
			out.Pix[dOff+0] = qR
			out.Pix[dOff+1] = qG
			out.Pix[dOff+2] = qB
			out.Pix[dOff+3] = qA

			sumRock += uint64(qR)
			sumGrass += uint64(qG)
			sumSand += uint64(qB)
			sumSnow += uint64(qA)
		}
	}

	pixels := float64(w * h)
	invTotal := 1.0 / (255.0 * pixels)
	report := TexSplatReport{
		Width:         w,
		Height:        h,
		Preset:        cfg.preset,
		SandHeight:    cfg.sandHeight,
		SnowHeight:    cfg.snowHeight,
		RockSlope:     cfg.rockSlope,
		Blend:         cfg.blend,
		Strength:      cfg.strength,
		Noise:         cfg.noise,
		Seed:          cfg.seed,
		Wrap:          cfg.wrap,
		RockCoverage:  tsplRound6(float64(sumRock) * invTotal),
		GrassCoverage: tsplRound6(float64(sumGrass) * invTotal),
		SandCoverage:  tsplRound6(float64(sumSand) * invTotal),
		SnowCoverage:  tsplRound6(float64(sumSnow) * invTotal),
		MeanSlope:     tsplRound6(sumSlope / pixels),
	}
	return out, report, nil
}

// SynthesizeTexSplatFile reads a heightmap image from inPath, applies
// SynthesizeTexSplat, and atomically writes the 8-bit RGBA PNG splat map to outPath.
func SynthesizeTexSplatFile(inPath, outPath string, opts TexSplatOptions) (TexSplatReport, error) {
	if strings.TrimSpace(inPath) == "" {
		return TexSplatReport{}, fmt.Errorf("media: input path is empty")
	}
	if strings.TrimSpace(outPath) == "" {
		return TexSplatReport{}, fmt.Errorf("media: output path is empty")
	}
	if _, err := tsplResolveOptions(opts); err != nil {
		return TexSplatReport{}, err
	}
	if ext := strings.ToLower(filepath.Ext(outPath)); ext != ".png" {
		return TexSplatReport{}, fmt.Errorf("media: unsupported output extension %q (want .png)", ext)
	}

	f, err := os.Open(inPath)
	if err != nil {
		return TexSplatReport{}, fmt.Errorf("media: open %s: %w", inPath, err)
	}
	defer f.Close()

	src, _, err := image.Decode(f)
	if err != nil {
		return TexSplatReport{}, fmt.Errorf("media: decode %s: %w", inPath, err)
	}

	outImg, report, err := SynthesizeTexSplat(src, opts)
	if err != nil {
		return TexSplatReport{}, err
	}

	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return TexSplatReport{}, fmt.Errorf("media: mkdir %s: %w", filepath.Dir(outPath), err)
	}
	if err := mediaexr.WritePNG(outPath, outImg); err != nil {
		return TexSplatReport{}, err
	}

	report.Input = inPath
	report.Output = outPath
	return report, nil
}

func tsplResolveOptions(opts TexSplatOptions) (tsplResolved, error) {
	preset, err := ParseTexSplatPreset(opts.Preset)
	if err != nil {
		return tsplResolved{}, err
	}
	spec := tsplPresets[preset]

	sandHeight := opts.SandHeight
	if !opts.SandHeightSet && sandHeight == 0 {
		sandHeight = spec.sandHeight
	}
	if math.IsNaN(sandHeight) || math.IsInf(sandHeight, 0) || sandHeight < 0 || sandHeight > 1 {
		return tsplResolved{}, fmt.Errorf("media: sandHeight must be in [0, 1], got %v", sandHeight)
	}

	snowHeight := opts.SnowHeight
	if !opts.SnowHeightSet && snowHeight == 0 {
		snowHeight = spec.snowHeight
	}
	if math.IsNaN(snowHeight) || math.IsInf(snowHeight, 0) || snowHeight < 0 || snowHeight > 1 {
		return tsplResolved{}, fmt.Errorf("media: snowHeight must be in [0, 1], got %v", snowHeight)
	}
	if sandHeight > snowHeight {
		return tsplResolved{}, fmt.Errorf("media: sandHeight (%v) must be <= snowHeight (%v)", sandHeight, snowHeight)
	}

	rockSlope := opts.RockSlope
	if !opts.RockSlopeSet && rockSlope == 0 {
		rockSlope = spec.rockSlope
	}
	if math.IsNaN(rockSlope) || math.IsInf(rockSlope, 0) || rockSlope < 0 || rockSlope > 1 {
		return tsplResolved{}, fmt.Errorf("media: rockSlope must be in [0, 1], got %v", rockSlope)
	}

	blend := opts.Blend
	if !opts.BlendSet && blend == 0 {
		blend = spec.blend
	}
	if math.IsNaN(blend) || math.IsInf(blend, 0) || blend < tsplMinBlend || blend > tsplMaxBlend {
		return tsplResolved{}, fmt.Errorf("media: blend must be in [%v, %v], got %v", tsplMinBlend, tsplMaxBlend, blend)
	}

	strength := opts.Strength
	if !opts.StrengthSet && strength == 0 {
		strength = spec.strength
	}
	if math.IsNaN(strength) || math.IsInf(strength, 0) || strength < tsplMinStrength || strength > tsplMaxStrength {
		return tsplResolved{}, fmt.Errorf("media: strength must be in [%v, %v], got %v", tsplMinStrength, tsplMaxStrength, strength)
	}

	noise := opts.Noise
	if !opts.NoiseSet && noise == 0 {
		noise = spec.noise
	}
	if math.IsNaN(noise) || math.IsInf(noise, 0) || noise < 0 || noise > tsplMaxNoise {
		return tsplResolved{}, fmt.Errorf("media: noise must be in [0, %v], got %v", tsplMaxNoise, noise)
	}

	seed := opts.Seed
	if !opts.SeedSet && seed == 0 {
		seed = tsplDefaultSeed
	}

	return tsplResolved{
		preset:     preset,
		sandHeight: sandHeight,
		snowHeight: snowHeight,
		rockSlope:  rockSlope,
		blend:      blend,
		strength:   strength,
		noise:      noise,
		seed:       seed,
		wrap:       opts.Wrap,
	}, nil
}

func tsplSampleHeight(heights []float64, w, h, x, y int, wrap bool) float64 {
	if wrap {
		x %= w
		if x < 0 {
			x += w
		}
		y %= h
		if y < 0 {
			y += h
		}
	} else {
		if x < 0 {
			x = 0
		} else if x >= w {
			x = w - 1
		}
		if y < 0 {
			y = 0
		} else if y >= h {
			y = h - 1
		}
	}
	return heights[y*w+x]
}

func tsplSmoothstep(edge0, edge1, x float64) float64 {
	if edge1 <= edge0 {
		if x < edge0 {
			return 0
		}
		return 1
	}
	t := mediatexpack.Clamp01((x - edge0) / (edge1 - edge0))
	return t * t * (3.0 - 2.0*t)
}

// tsplNoise2D evaluates a deterministic, tileable 2-octave value noise in [-1, 1].
func tsplNoise2D(u, v float64, seed int64) float64 {
	n1 := tsplValueNoiseTile(u, v, 8, uint64(seed)^0x9e3779b97f4a7c15)
	n2 := tsplValueNoiseTile(u, v, 16, uint64(seed)^0xbf58476d1ce4e5b9)
	return 0.65*n1 + 0.35*n2
}

func tsplValueNoiseTile(u, v float64, period int, seed uint64) float64 {
	px := u * float64(period)
	py := v * float64(period)
	ix := int(math.Floor(px))
	iy := int(math.Floor(py))
	fx := px - float64(ix)
	fy := py - float64(iy)

	// Quintic fade curve for C2-continuous interpolation.
	sx := fx * fx * fx * (fx*(fx*6.0-15.0) + 10.0)
	sy := fy * fy * fy * (fy*(fy*6.0-15.0) + 10.0)

	x0 := ((ix % period) + period) % period
	y0 := ((iy % period) + period) % period
	x1 := (x0 + 1) % period
	y1 := (y0 + 1) % period

	v00 := tsplHashUnit(x0, y0, seed)
	v10 := tsplHashUnit(x1, y0, seed)
	v01 := tsplHashUnit(x0, y1, seed)
	v11 := tsplHashUnit(x1, y1, seed)

	nx0 := v00 + (v10-v00)*sx
	nx1 := v01 + (v11-v01)*sx
	return nx0 + (nx1-nx0)*sy
}

func tsplHashUnit(x, y int, seed uint64) float64 {
	h := seed
	h ^= uint64(uint32(x))*0x9e3779b185ebca87 + 0x517cc1b727220a95
	h ^= uint64(uint32(y))*0xc2b2ae3d27d4eb4f + 0x165667b19e3779f9
	h ^= h >> 30
	h *= 0xbf58476d1ce4e5b9
	h ^= h >> 27
	h *= 0x94d049bb133111eb
	h ^= h >> 31
	// Map top 53 bits to [-1, 1].
	unit := float64(h>>11) / float64(uint64(1)<<53)
	return unit*2.0 - 1.0
}

// tsplQuantizeSplat normalizes four non-negative channel weights and converts
// them to 8-bit integers summing to exactly 255 via deterministic largest-remainder
// rounding (tie-breaking R < G < B < A).
func tsplQuantizeSplat(wR, wG, wB, wA float64) (uint8, uint8, uint8, uint8) {
	weights := [4]float64{
		math.Max(0, wR),
		math.Max(0, wG),
		math.Max(0, wB),
		math.Max(0, wA),
	}
	sum := weights[0] + weights[1] + weights[2] + weights[3]
	if sum <= 0 {
		return 0, 255, 0, 0
	}

	var base [4]int
	var rem [4]float64
	total := 0
	scale := 255.0 / sum
	for i := range 4 {
		scaled := weights[i] * scale
		b := int(math.Floor(scaled))
		if b > 255 {
			b = 255
		}
		base[i] = b
		rem[i] = scaled - float64(b)
		total += b
	}

	for deficit := 255 - total; deficit > 0; deficit-- {
		best := -1
		bestRem := -1.0
		for i := range 4 {
			if base[i] >= 255 {
				continue
			}
			if rem[i] > bestRem {
				bestRem = rem[i]
				best = i
			}
		}
		if best < 0 {
			break
		}
		base[best]++
		rem[best] = -1.0
	}

	return uint8(base[0]), uint8(base[1]), uint8(base[2]), uint8(base[3])
}

func tsplRound6(v float64) float64 {
	return math.Round(v*1e6) / 1e6
}
