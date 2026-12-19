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

const (
	tsplmDefaultSandMax     = 0.25
	tsplmDefaultSnowMin     = 0.78
	tsplmDefaultRockSlope   = 0.38
	tsplmDefaultHeightScale = 16.0
	tsplmDefaultBlend       = 0.08
	tsplmMaxBlend           = 0.5
	tsplmDefaultNoise       = 0.05
	tsplmMaxNoise           = 0.5
	tsplmDefaultSeed        = int64(1)
)

// TexSplatmapOptions configures TexSplatmap and TexSplatmapFile.
// Use DefaultTexSplatmapOptions when overriding non-zero defaults to zero
// (such as SandMax=0, NoiseAmount=0, or Seed=0); a bare zero-value
// TexSplatmapOptions{} applies all defaults.
type TexSplatmapOptions struct {
	SandMax        float64
	SandMaxSet     bool
	SnowMin        float64
	SnowMinSet     bool
	RockSlope      float64
	RockSlopeSet   bool
	HeightScale    float64
	HeightScaleSet bool
	Blend          float64
	BlendSet       bool
	NoiseAmount    float64
	NoiseAmountSet bool
	Seed           int64
	SeedSet        bool
	Wrap           bool
}

// DefaultTexSplatmapOptions returns terrain splatmap options with all defaults explicitly set.
func DefaultTexSplatmapOptions() TexSplatmapOptions {
	return TexSplatmapOptions{
		SandMax:        tsplmDefaultSandMax,
		SandMaxSet:     true,
		SnowMin:        tsplmDefaultSnowMin,
		SnowMinSet:     true,
		RockSlope:      tsplmDefaultRockSlope,
		RockSlopeSet:   true,
		HeightScale:    tsplmDefaultHeightScale,
		HeightScaleSet: true,
		Blend:          tsplmDefaultBlend,
		BlendSet:       true,
		NoiseAmount:    tsplmDefaultNoise,
		NoiseAmountSet: true,
		Seed:           tsplmDefaultSeed,
		SeedSet:        true,
		Wrap:           false,
	}
}

// TexSplatmapReport summarizes a generated 4-layer RGBA terrain splatmap.
// MeanWeights reports the average R (sand), G (grass), B (rock), and A (snow)
// layer coverage fractions across all pixels.
type TexSplatmapReport struct {
	Input       string     `json:"input,omitempty"`
	Output      string     `json:"output,omitempty"`
	Width       int        `json:"width"`
	Height      int        `json:"height"`
	SandMax     float64    `json:"sandMax"`
	SnowMin     float64    `json:"snowMin"`
	RockSlope   float64    `json:"rockSlope"`
	HeightScale float64    `json:"heightScale"`
	Blend       float64    `json:"blend"`
	NoiseAmount float64    `json:"noiseAmount"`
	Seed        int64      `json:"seed"`
	Wrap        bool       `json:"wrap"`
	MeanWeights [4]float64 `json:"meanWeights"`
}

type tsplmResolved struct {
	sandMax     float64
	snowMin     float64
	rockSlope   float64
	heightScale float64
	blend       float64
	noiseAmount float64
	seed        int64
	wrap        bool
}

// TexSplatmap converts a grayscale terrain heightmap into a normalized 4-layer
// RGBA weight map suitable for Unity/Unreal/Godot terrain shaders:
// R = lowland/sand, G = midland/grass, B = steep cliff/rock, A = highland/snow.
// Every output pixel is quantized with largest-remainder rounding so R+G+B+A == 255.
func TexSplatmap(heightImg image.Image, opts TexSplatmapOptions) (*image.NRGBA, TexSplatmapReport, error) {
	if heightImg == nil {
		return nil, TexSplatmapReport{}, fmt.Errorf("media: input heightmap image is nil")
	}
	bounds := heightImg.Bounds()
	w, h := bounds.Dx(), bounds.Dy()
	if w <= 0 || h <= 0 {
		return nil, TexSplatmapReport{}, fmt.Errorf("media: input heightmap image is empty")
	}

	cfg, err := tsplmResolveOptions(opts)
	if err != nil {
		return nil, TexSplatmapReport{}, err
	}

	heights := tsplmExtractHeights(heightImg)
	out := image.NewNRGBA(image.Rect(0, 0, w, h))
	hb := cfg.blend * 0.5
	invW := 1.0 / float64(w)
	invH := 1.0 / float64(h)
	invHalfPi := 1.0 / (math.Pi * 0.5)

	var sumWeights [4]uint64

	for y := range h {
		v := float64(y) * invH
		dRow := y * out.Stride
		for x := range w {
			u := float64(x) * invW
			hVal := heights[y*w+x]

			tl := tsplmSampleHeight(heights, w, h, x-1, y-1, cfg.wrap)
			t := tsplmSampleHeight(heights, w, h, x, y-1, cfg.wrap)
			tr := tsplmSampleHeight(heights, w, h, x+1, y-1, cfg.wrap)
			l := tsplmSampleHeight(heights, w, h, x-1, y, cfg.wrap)
			r := tsplmSampleHeight(heights, w, h, x+1, y, cfg.wrap)
			bl := tsplmSampleHeight(heights, w, h, x-1, y+1, cfg.wrap)
			b := tsplmSampleHeight(heights, w, h, x, y+1, cfg.wrap)
			br := tsplmSampleHeight(heights, w, h, x+1, y+1, cfg.wrap)

			gx := (-tl + tr - 2.0*l + 2.0*r - bl + br) * 0.125
			gy := (-tl - 2.0*t - tr + bl + 2.0*b + br) * 0.125
			grad := math.Hypot(gx, gy)
			slope := math.Atan(grad*cfg.heightScale) * invHalfPi

			nDelta := 0.0
			if cfg.noiseAmount > 0 {
				nDelta = tsplmNoise2D(u, v, cfg.seed) * cfg.noiseAmount
			}

			hEff := mediatexpack.Clamp01(hVal + nDelta)
			sEff := mediatexpack.Clamp01(slope + nDelta*0.5)

			// Rock/cliff (B) smoothly overrides elevation layers on steep slopes.
			wRock := tsplmSmoothstep(cfg.rockSlope-hb, cfg.rockSlope+hb, sEff)
			nonRock := 1.0 - wRock

			// Sand (R) at low elevation, snow (A) at high elevation, grass (G) between.
			sandMask := 1.0 - tsplmSmoothstep(cfg.sandMax-hb, cfg.sandMax+hb, hEff)
			snowMask := tsplmSmoothstep(cfg.snowMin-hb, cfg.snowMin+hb, hEff)
			grassMask := mediatexpack.Clamp01(1.0 - sandMask - snowMask)

			elevSum := sandMask + grassMask + snowMask
			var wSand, wGrass, wSnow float64
			if elevSum > 0 {
				invElev := nonRock / elevSum
				wSand = sandMask * invElev
				wGrass = grassMask * invElev
				wSnow = snowMask * invElev
			}

			qR, qG, qB, qA := tsplmQuantizeRGBA(wSand, wGrass, wRock, wSnow)
			dOff := dRow + x*4
			out.Pix[dOff+0] = qR
			out.Pix[dOff+1] = qG
			out.Pix[dOff+2] = qB
			out.Pix[dOff+3] = qA

			sumWeights[0] += uint64(qR)
			sumWeights[1] += uint64(qG)
			sumWeights[2] += uint64(qB)
			sumWeights[3] += uint64(qA)
		}
	}

	invTotal := 1.0 / (255.0 * float64(w*h))
	report := TexSplatmapReport{
		Width:       w,
		Height:      h,
		SandMax:     cfg.sandMax,
		SnowMin:     cfg.snowMin,
		RockSlope:   cfg.rockSlope,
		HeightScale: cfg.heightScale,
		Blend:       cfg.blend,
		NoiseAmount: cfg.noiseAmount,
		Seed:        cfg.seed,
		Wrap:        cfg.wrap,
		MeanWeights: [4]float64{
			tsplmRound6(float64(sumWeights[0]) * invTotal),
			tsplmRound6(float64(sumWeights[1]) * invTotal),
			tsplmRound6(float64(sumWeights[2]) * invTotal),
			tsplmRound6(float64(sumWeights[3]) * invTotal),
		},
	}
	return out, report, nil
}

// TexSplatmapFile reads a heightmap image from inPath, generates a normalized
// 4-layer RGBA splatmap with TexSplatmap, and writes an 8-bit RGBA PNG to outPath.
func TexSplatmapFile(inPath, outPath string, opts TexSplatmapOptions) (TexSplatmapReport, error) {
	if strings.TrimSpace(inPath) == "" {
		return TexSplatmapReport{}, fmt.Errorf("media: input path is empty")
	}
	if strings.TrimSpace(outPath) == "" {
		return TexSplatmapReport{}, fmt.Errorf("media: output path is empty")
	}
	if _, err := tsplmResolveOptions(opts); err != nil {
		return TexSplatmapReport{}, err
	}
	if ext := strings.ToLower(filepath.Ext(outPath)); ext != ".png" {
		return TexSplatmapReport{}, fmt.Errorf("media: unsupported output extension %q (want .png)", ext)
	}

	f, err := os.Open(inPath)
	if err != nil {
		return TexSplatmapReport{}, fmt.Errorf("media: open %s: %w", inPath, err)
	}
	defer f.Close()

	src, _, err := image.Decode(f)
	if err != nil {
		return TexSplatmapReport{}, fmt.Errorf("media: decode %s: %w", inPath, err)
	}

	outImg, report, err := TexSplatmap(src, opts)
	if err != nil {
		return TexSplatmapReport{}, err
	}

	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return TexSplatmapReport{}, fmt.Errorf("media: mkdir %s: %w", filepath.Dir(outPath), err)
	}
	if err := mediaexr.WritePNG(outPath, outImg); err != nil {
		return TexSplatmapReport{}, err
	}

	report.Input = inPath
	report.Output = outPath
	return report, nil
}

func tsplmResolveOptions(opts TexSplatmapOptions) (tsplmResolved, error) {
	sandMax := opts.SandMax
	if !opts.SandMaxSet && sandMax == 0 {
		sandMax = tsplmDefaultSandMax
	}
	if math.IsNaN(sandMax) || math.IsInf(sandMax, 0) || sandMax < 0 || sandMax > 1 {
		return tsplmResolved{}, fmt.Errorf("media: sandMax must be in [0, 1], got %v", sandMax)
	}

	snowMin := opts.SnowMin
	if !opts.SnowMinSet && snowMin == 0 {
		snowMin = tsplmDefaultSnowMin
	}
	if math.IsNaN(snowMin) || math.IsInf(snowMin, 0) || snowMin < 0 || snowMin > 1 {
		return tsplmResolved{}, fmt.Errorf("media: snowMin must be in [0, 1], got %v", snowMin)
	}
	if sandMax > snowMin {
		return tsplmResolved{}, fmt.Errorf("media: sandMax (%v) must be <= snowMin (%v)", sandMax, snowMin)
	}

	rockSlope := opts.RockSlope
	if !opts.RockSlopeSet && rockSlope == 0 {
		rockSlope = tsplmDefaultRockSlope
	}
	if math.IsNaN(rockSlope) || math.IsInf(rockSlope, 0) || rockSlope < 0 || rockSlope > 1 {
		return tsplmResolved{}, fmt.Errorf("media: rockSlope must be in [0, 1], got %v", rockSlope)
	}

	heightScale := opts.HeightScale
	if !opts.HeightScaleSet && heightScale == 0 {
		heightScale = tsplmDefaultHeightScale
	}
	if math.IsNaN(heightScale) || math.IsInf(heightScale, 0) || heightScale <= 0 {
		return tsplmResolved{}, fmt.Errorf("media: heightScale must be > 0, got %v", heightScale)
	}

	blend := opts.Blend
	if !opts.BlendSet && blend == 0 {
		blend = tsplmDefaultBlend
	}
	if math.IsNaN(blend) || math.IsInf(blend, 0) || blend <= 0 || blend > tsplmMaxBlend {
		return tsplmResolved{}, fmt.Errorf("media: blend must be in (0, %v], got %v", tsplmMaxBlend, blend)
	}

	noiseAmount := opts.NoiseAmount
	if !opts.NoiseAmountSet && noiseAmount == 0 {
		noiseAmount = tsplmDefaultNoise
	}
	if math.IsNaN(noiseAmount) || math.IsInf(noiseAmount, 0) || noiseAmount < 0 || noiseAmount > tsplmMaxNoise {
		return tsplmResolved{}, fmt.Errorf("media: noiseAmount must be in [0, %v], got %v", tsplmMaxNoise, noiseAmount)
	}

	seed := opts.Seed
	if !opts.SeedSet && seed == 0 {
		seed = tsplmDefaultSeed
	}

	return tsplmResolved{
		sandMax:     sandMax,
		snowMin:     snowMin,
		rockSlope:   rockSlope,
		heightScale: heightScale,
		blend:       blend,
		noiseAmount: noiseAmount,
		seed:        seed,
		wrap:        opts.Wrap,
	}, nil
}

// tsplmExtractHeights reads normalized height values in [0, 1], preserving full
// 16-bit precision for Gray16/NRGBA64/RGBA64 inputs and Rec.709 luma for RGB.
func tsplmExtractHeights(src image.Image) []float64 {
	b := src.Bounds()
	w, h := b.Dx(), b.Dy()
	heights := make([]float64, w*h)

	switch img := src.(type) {
	case *image.Gray16:
		for y := range h {
			row := y * w
			sy := b.Min.Y + y
			for x := range w {
				heights[row+x] = float64(img.Gray16At(b.Min.X+x, sy).Y) / 65535.0
			}
		}
	case *image.Gray:
		for y := range h {
			row := y * w
			sy := b.Min.Y + y
			for x := range w {
				heights[row+x] = float64(img.GrayAt(b.Min.X+x, sy).Y) / 255.0
			}
		}
	case *image.NRGBA:
		for y := range h {
			row := y * w
			sRow := (b.Min.Y + y - img.Rect.Min.Y) * img.Stride
			for x := range w {
				po := sRow + (b.Min.X+x-img.Rect.Min.X)*4
				r := float64(img.Pix[po+0]) / 255.0
				g := float64(img.Pix[po+1]) / 255.0
				bl := float64(img.Pix[po+2]) / 255.0
				heights[row+x] = 0.2126*r + 0.7152*g + 0.0722*bl
			}
		}
	case *image.NRGBA64:
		for y := range h {
			row := y * w
			sy := b.Min.Y + y
			for x := range w {
				c := img.NRGBA64At(b.Min.X+x, sy)
				r := float64(c.R) / 65535.0
				g := float64(c.G) / 65535.0
				bl := float64(c.B) / 65535.0
				heights[row+x] = 0.2126*r + 0.7152*g + 0.0722*bl
			}
		}
	default:
		for y := range h {
			row := y * w
			sy := b.Min.Y + y
			for x := range w {
				r16, g16, b16, a16 := src.At(b.Min.X+x, sy).RGBA()
				var r, g, bl float64
				if a16 > 0 && a16 < 65535 {
					invA := 1.0 / float64(a16)
					r = math.Min(1.0, float64(r16)*invA)
					g = math.Min(1.0, float64(g16)*invA)
					bl = math.Min(1.0, float64(b16)*invA)
				} else {
					r = float64(r16) / 65535.0
					g = float64(g16) / 65535.0
					bl = float64(b16) / 65535.0
				}
				heights[row+x] = 0.2126*r + 0.7152*g + 0.0722*bl
			}
		}
	}
	return heights
}

func tsplmSampleHeight(heights []float64, w, h, x, y int, wrap bool) float64 {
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

func tsplmSmoothstep(edge0, edge1, x float64) float64 {
	if edge1 <= edge0 {
		if x < edge0 {
			return 0
		}
		return 1
	}
	t := mediatexpack.Clamp01((x - edge0) / (edge1 - edge0))
	return t * t * (3.0 - 2.0*t)
}

// tsplmNoise2D evaluates deterministic tileable 2-octave value noise in [-1, 1].
func tsplmNoise2D(u, v float64, seed int64) float64 {
	n1 := tsplmValueNoiseTile(u, v, 8, uint64(seed)^0x9e3779b97f4a7c15)
	n2 := tsplmValueNoiseTile(u, v, 16, uint64(seed)^0xbf58476d1ce4e5b9)
	return 0.65*n1 + 0.35*n2
}

func tsplmValueNoiseTile(u, v float64, period int, seed uint64) float64 {
	px := u * float64(period)
	py := v * float64(period)
	ix := int(math.Floor(px))
	iy := int(math.Floor(py))
	fx := px - float64(ix)
	fy := py - float64(iy)

	sx := fx * fx * fx * (fx*(fx*6.0-15.0) + 10.0)
	sy := fy * fy * fy * (fy*(fy*6.0-15.0) + 10.0)

	x0 := ((ix % period) + period) % period
	y0 := ((iy % period) + period) % period
	x1 := (x0 + 1) % period
	y1 := (y0 + 1) % period

	v00 := tsplmHashUnit(x0, y0, seed)
	v10 := tsplmHashUnit(x1, y0, seed)
	v01 := tsplmHashUnit(x0, y1, seed)
	v11 := tsplmHashUnit(x1, y1, seed)

	nx0 := v00 + (v10-v00)*sx
	nx1 := v01 + (v11-v01)*sx
	return nx0 + (nx1-nx0)*sy
}

func tsplmHashUnit(x, y int, seed uint64) float64 {
	h := seed
	h ^= uint64(uint32(x))*0x9e3779b185ebca87 + 0x517cc1b727220a95
	h ^= uint64(uint32(y))*0xc2b2ae3d27d4eb4f + 0x165667b19e3779f9
	h ^= h >> 30
	h *= 0xbf58476d1ce4e5b9
	h ^= h >> 27
	h *= 0x94d049bb133111eb
	h ^= h >> 31
	unit := float64(h>>11) / float64(uint64(1)<<53)
	return unit*2.0 - 1.0
}

// tsplmQuantizeRGBA normalizes four non-negative weights and converts them to
// 8-bit integers summing to exactly 255 using largest-remainder rounding.
func tsplmQuantizeRGBA(wR, wG, wB, wA float64) (uint8, uint8, uint8, uint8) {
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

func tsplmRound6(v float64) float64 {
	return math.Round(v*1e6) / 1e6
}
