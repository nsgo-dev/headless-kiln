package mediatexnormal2height

import (
	"fmt"
	"image"
	"math"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediaexr"
)

// TexMarblePattern names the architectural stone pattern synthesized by GenerateTexMarble.
type TexMarblePattern string

const (
	TexMarblePatternVeined     TexMarblePattern = "veined"
	TexMarblePatternGranite    TexMarblePattern = "granite"
	TexMarblePatternTravertine TexMarblePattern = "travertine"
	TexMarblePatternTerrazzo   TexMarblePattern = "terrazzo"
)

// TexMarblePreset names a curated architectural stone color palette.
type TexMarblePreset string

const (
	TexMarblePresetCarrara       TexMarblePreset = "carrara"
	TexMarblePresetNeroGold      TexMarblePreset = "nero-gold"
	TexMarblePresetEmerald       TexMarblePreset = "emerald"
	TexMarblePresetRose          TexMarblePreset = "rose"
	TexMarblePresetGraniteGray   TexMarblePreset = "granite-gray"
	TexMarblePresetTerrazzoCream TexMarblePreset = "terrazzo-cream"
)

const (
	DefaultTexMarbleWidth         = 512
	DefaultTexMarbleHeight        = 512
	MinTexMarbleDim               = 16
	MaxTexMarbleDim               = 4096
	DefaultTexMarblePattern       = TexMarblePatternVeined
	DefaultTexMarblePreset        = TexMarblePresetCarrara
	DefaultTexMarbleScale         = 4.0
	MinTexMarbleScale             = 1.0
	MaxTexMarbleScale             = 32.0
	DefaultTexMarbleTurbulence    = 3.5
	MinTexMarbleTurbulence        = 0.0
	MaxTexMarbleTurbulence        = 16.0
	DefaultTexMarbleVeinSharpness = 2.5
	MinTexMarbleVeinSharpness     = 0.5
	MaxTexMarbleVeinSharpness     = 12.0
	DefaultTexMarbleSeed          = int64(1)
)

// ListTexMarblePatterns returns all supported stone patterns in canonical order.
func ListTexMarblePatterns() []string {
	return []string{
		string(TexMarblePatternVeined),
		string(TexMarblePatternGranite),
		string(TexMarblePatternTravertine),
		string(TexMarblePatternTerrazzo),
	}
}

// ParseTexMarblePattern validates and normalizes a stone pattern name.
func ParseTexMarblePattern(raw string) (TexMarblePattern, error) {
	p := TexMarblePattern(strings.ToLower(strings.TrimSpace(raw)))
	switch p {
	case TexMarblePatternVeined, TexMarblePatternGranite, TexMarblePatternTravertine, TexMarblePatternTerrazzo:
		return p, nil
	default:
		return "", fmt.Errorf("unknown gen tex marble pattern %q (want %s)", raw, strings.Join(ListTexMarblePatterns(), ", "))
	}
}

// ListTexMarblePresets returns all supported stone color presets in canonical order.
func ListTexMarblePresets() []string {
	return []string{
		string(TexMarblePresetCarrara),
		string(TexMarblePresetNeroGold),
		string(TexMarblePresetEmerald),
		string(TexMarblePresetRose),
		string(TexMarblePresetGraniteGray),
		string(TexMarblePresetTerrazzoCream),
	}
}

// ParseTexMarblePreset validates and normalizes a stone preset name.
func ParseTexMarblePreset(raw string) (TexMarblePreset, error) {
	p := TexMarblePreset(strings.ToLower(strings.TrimSpace(raw)))
	switch p {
	case TexMarblePresetCarrara,
		TexMarblePresetNeroGold,
		TexMarblePresetEmerald,
		TexMarblePresetRose,
		TexMarblePresetGraniteGray,
		TexMarblePresetTerrazzoCream:
		return p, nil
	default:
		return "", fmt.Errorf("unknown gen tex marble preset %q (want %s)", raw, strings.Join(ListTexMarblePresets(), ", "))
	}
}

// TexMarbleOptions configures GenerateTexMarble and GenerateTexMarbleFile.
// Zero-value fields use defaults; set TurbulenceSet to explicitly pass Turbulence=0.
type TexMarbleOptions struct {
	Width         int
	Height        int
	Pattern       TexMarblePattern
	Preset        TexMarblePreset
	Scale         float64
	Turbulence    float64
	TurbulenceSet bool
	VeinSharpness float64
	BaseColor     string
	VeinColor     string
	HeightMap     bool
	Seed          int64
}

// DefaultTexMarbleOptions returns TexMarbleOptions populated with defaults.
func DefaultTexMarbleOptions() TexMarbleOptions {
	return TexMarbleOptions{
		Width:         DefaultTexMarbleWidth,
		Height:        DefaultTexMarbleHeight,
		Pattern:       DefaultTexMarblePattern,
		Preset:        DefaultTexMarblePreset,
		Scale:         DefaultTexMarbleScale,
		Turbulence:    DefaultTexMarbleTurbulence,
		TurbulenceSet: true,
		VeinSharpness: DefaultTexMarbleVeinSharpness,
		HeightMap:     false,
		Seed:          DefaultTexMarbleSeed,
	}
}

// TexMarbleReport summarizes a generated procedural stone or marble texture.
type TexMarbleReport struct {
	Output         string  `json:"output,omitempty"`
	Width          int     `json:"width"`
	Height         int     `json:"height"`
	Pattern        string  `json:"pattern"`
	Preset         string  `json:"preset"`
	HeightMap      bool    `json:"heightMap"`
	MeanLuminance  float64 `json:"meanLuminance"`
	ContrastStdDev float64 `json:"contrastStdDev"`
}

type tmrbRGB [3]float64

type tmrbPalette struct {
	base      tmrbRGB
	secondary tmrbRGB
	vein      tmrbRGB
	accent    tmrbRGB
	chip3     tmrbRGB
}

type tmrbParams struct {
	width      int
	height     int
	pattern    TexMarblePattern
	preset     TexMarblePreset
	period     int
	turbulence float64
	sharpness  float64
	palette    tmrbPalette
	heightMap  bool
	seed       int64
}

// GenerateTexMarble synthesizes a strictly seamless 2D-periodic procedural marble,
// granite, travertine, or terrazzo texture (or matching grayscale height/roughness map).
func GenerateTexMarble(opts TexMarbleOptions) (*image.NRGBA, TexMarbleReport, error) {
	p, err := tmrbResolve(opts)
	if err != nil {
		return nil, TexMarbleReport{}, err
	}

	img := image.NewNRGBA(image.Rect(0, 0, p.width, p.height))
	invW := 1.0 / float64(p.width)
	invH := 1.0 / float64(p.height)

	var lumaSum, lumaSqSum float64
	for y := range p.height {
		v := (float64(y) + 0.5) * invH
		rowOff := y * img.Stride
		for x := range p.width {
			u := (float64(x) + 0.5) * invW
			col, hVal := tmrbEval(p, u, v)

			var r, g, b uint8
			if p.heightMap {
				q := tmrbQuantizeU8(hVal)
				r, g, b = q, q, q
			} else {
				r = tmrbQuantizeU8(col[0])
				g = tmrbQuantizeU8(col[1])
				b = tmrbQuantizeU8(col[2])
			}

			off := rowOff + x*4
			img.Pix[off+0] = r
			img.Pix[off+1] = g
			img.Pix[off+2] = b
			img.Pix[off+3] = 255

			luma := (0.2126*float64(r) + 0.7152*float64(g) + 0.0722*float64(b)) / 255.0
			lumaSum += luma
			lumaSqSum += luma * luma
		}
	}

	total := float64(p.width * p.height)
	mean := lumaSum / total
	variance := lumaSqSum/total - mean*mean
	if variance < 0 {
		variance = 0
	}
	stdDev := math.Sqrt(variance)

	report := TexMarbleReport{
		Width:          p.width,
		Height:         p.height,
		Pattern:        string(p.pattern),
		Preset:         string(p.preset),
		HeightMap:      p.heightMap,
		MeanLuminance:  math.Round(mean*10000) / 10000,
		ContrastStdDev: math.Round(stdDev*10000) / 10000,
	}
	return img, report, nil
}

// GenerateTexMarbleFile synthesizes a seamless procedural stone texture and writes it atomically to outPath.
func GenerateTexMarbleFile(outPath string, opts TexMarbleOptions) (TexMarbleReport, error) {
	if strings.TrimSpace(outPath) == "" {
		return TexMarbleReport{}, fmt.Errorf("media: output path is required")
	}
	img, report, err := GenerateTexMarble(opts)
	if err != nil {
		return TexMarbleReport{}, err
	}
	dir := filepath.Dir(outPath)
	if dir != "" && dir != "." {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return TexMarbleReport{}, fmt.Errorf("media: create output directory %s: %w", dir, err)
		}
	}
	if err := mediaexr.WritePNG(outPath, img); err != nil {
		return TexMarbleReport{}, err
	}
	report.Output = outPath
	return report, nil
}

func tmrbResolve(opts TexMarbleOptions) (tmrbParams, error) {
	w := opts.Width
	if w == 0 {
		w = DefaultTexMarbleWidth
	}
	if w < MinTexMarbleDim || w > MaxTexMarbleDim {
		return tmrbParams{}, fmt.Errorf("media: width must be between %d and %d, got %d", MinTexMarbleDim, MaxTexMarbleDim, w)
	}

	h := opts.Height
	if h == 0 {
		h = DefaultTexMarbleHeight
	}
	if h < MinTexMarbleDim || h > MaxTexMarbleDim {
		return tmrbParams{}, fmt.Errorf("media: height must be between %d and %d, got %d", MinTexMarbleDim, MaxTexMarbleDim, h)
	}

	pattern := opts.Pattern
	if strings.TrimSpace(string(pattern)) == "" {
		pattern = DefaultTexMarblePattern
	}
	pattern, err := ParseTexMarblePattern(string(pattern))
	if err != nil {
		return tmrbParams{}, fmt.Errorf("media: %w", err)
	}

	preset := opts.Preset
	if strings.TrimSpace(string(preset)) == "" {
		preset = DefaultTexMarblePreset
	}
	preset, err = ParseTexMarblePreset(string(preset))
	if err != nil {
		return tmrbParams{}, fmt.Errorf("media: %w", err)
	}

	scale := opts.Scale
	if scale == 0 {
		scale = DefaultTexMarbleScale
	}
	if math.IsNaN(scale) || math.IsInf(scale, 0) || scale < MinTexMarbleScale || scale > MaxTexMarbleScale {
		return tmrbParams{}, fmt.Errorf("media: scale must be between %g and %g, got %v", MinTexMarbleScale, MaxTexMarbleScale, scale)
	}
	period := int(math.Round(scale))
	if period < 1 {
		period = 1
	}

	turbulence := opts.Turbulence
	if !opts.TurbulenceSet && turbulence == 0 {
		turbulence = DefaultTexMarbleTurbulence
	}
	if math.IsNaN(turbulence) || math.IsInf(turbulence, 0) || turbulence < MinTexMarbleTurbulence || turbulence > MaxTexMarbleTurbulence {
		return tmrbParams{}, fmt.Errorf("media: turbulence must be between %g and %g, got %v", MinTexMarbleTurbulence, MaxTexMarbleTurbulence, turbulence)
	}

	sharpness := opts.VeinSharpness
	if sharpness == 0 {
		sharpness = DefaultTexMarbleVeinSharpness
	}
	if math.IsNaN(sharpness) || math.IsInf(sharpness, 0) || sharpness < MinTexMarbleVeinSharpness || sharpness > MaxTexMarbleVeinSharpness {
		return tmrbParams{}, fmt.Errorf("media: sharpness must be between %g and %g, got %v", MinTexMarbleVeinSharpness, MaxTexMarbleVeinSharpness, sharpness)
	}

	seed := opts.Seed
	if seed == 0 {
		seed = DefaultTexMarbleSeed
	}

	pal := tmrbPresetPalette(preset)
	if strings.TrimSpace(opts.BaseColor) != "" {
		c, err := tmrbParseHexRGB(opts.BaseColor)
		if err != nil {
			return tmrbParams{}, diag.Usagef("-base: %v", err)
		}
		pal.base = c
		pal.secondary = tmrbMixRGB(c, pal.vein, 0.14)
	}
	if strings.TrimSpace(opts.VeinColor) != "" {
		c, err := tmrbParseHexRGB(opts.VeinColor)
		if err != nil {
			return tmrbParams{}, diag.Usagef("-vein: %v", err)
		}
		pal.vein = c
		pal.accent = tmrbMixRGB(c, pal.base, 0.35)
	}

	return tmrbParams{
		width:      w,
		height:     h,
		pattern:    pattern,
		preset:     preset,
		period:     period,
		turbulence: turbulence,
		sharpness:  sharpness,
		palette:    pal,
		heightMap:  opts.HeightMap,
		seed:       seed,
	}, nil
}

func tmrbPresetPalette(preset TexMarblePreset) tmrbPalette {
	switch preset {
	case TexMarblePresetNeroGold:
		return tmrbPalette{
			base:      tmrbHexConst(0x17, 0x18, 0x1C),
			secondary: tmrbHexConst(0x27, 0x29, 0x30),
			vein:      tmrbHexConst(0xD4, 0xA6, 0x4A),
			accent:    tmrbHexConst(0xF0, 0xD5, 0x8C),
			chip3:     tmrbHexConst(0x8C, 0x6B, 0x2D),
		}
	case TexMarblePresetEmerald:
		return tmrbPalette{
			base:      tmrbHexConst(0x1A, 0x3B, 0x2E),
			secondary: tmrbHexConst(0x28, 0x54, 0x42),
			vein:      tmrbHexConst(0xC7, 0xDD, 0xD1),
			accent:    tmrbHexConst(0x0E, 0x24, 0x1B),
			chip3:     tmrbHexConst(0x4B, 0x82, 0x69),
		}
	case TexMarblePresetRose:
		return tmrbPalette{
			base:      tmrbHexConst(0xF0, 0xDC, 0xD8),
			secondary: tmrbHexConst(0xDF, 0xB8, 0xB0),
			vein:      tmrbHexConst(0x9E, 0x5B, 0x56),
			accent:    tmrbHexConst(0xFA, 0xF0, 0xED),
			chip3:     tmrbHexConst(0xC9, 0x8C, 0x84),
		}
	case TexMarblePresetGraniteGray:
		return tmrbPalette{
			base:      tmrbHexConst(0xB8, 0xBA, 0xBE),
			secondary: tmrbHexConst(0x8C, 0x90, 0x96),
			vein:      tmrbHexConst(0x2B, 0x2E, 0x33),
			accent:    tmrbHexConst(0xE6, 0xE8, 0xEC),
			chip3:     tmrbHexConst(0x63, 0x68, 0x70),
		}
	case TexMarblePresetTerrazzoCream:
		return tmrbPalette{
			base:      tmrbHexConst(0xEA, 0xE3, 0xD5),
			secondary: tmrbHexConst(0xD9, 0xD0, 0xBE),
			vein:      tmrbHexConst(0x3A, 0x3D, 0x42),
			accent:    tmrbHexConst(0xB8, 0x62, 0x45),
			chip3:     tmrbHexConst(0x5D, 0x7A, 0x68),
		}
	default: // TexMarblePresetCarrara
		return tmrbPalette{
			base:      tmrbHexConst(0xF2, 0xEF, 0xE9),
			secondary: tmrbHexConst(0xDF, 0xDC, 0xD5),
			vein:      tmrbHexConst(0x6E, 0x73, 0x7B),
			accent:    tmrbHexConst(0xA6, 0xAA, 0xB0),
			chip3:     tmrbHexConst(0xC8, 0xC4, 0xBC),
		}
	}
}

func tmrbEval(p tmrbParams, u, v float64) (tmrbRGB, float64) {
	switch p.pattern {
	case TexMarblePatternGranite:
		return tmrbEvalGranite(p, u, v)
	case TexMarblePatternTravertine:
		return tmrbEvalTravertine(p, u, v)
	case TexMarblePatternTerrazzo:
		return tmrbEvalTerrazzo(p, u, v)
	default:
		return tmrbEvalVeined(p, u, v)
	}
}

// tmrbEvalVeined evaluates domain-warped periodic fBm marble veining.
func tmrbEvalVeined(p tmrbParams, u, v float64) (tmrbRGB, float64) {
	// Periodic domain warp offsets keep torus continuity exact.
	warpX := tmrbFBM2D(u, v, p.period, 4, 0.52, p.seed+101)
	warpY := tmrbFBM2D(u, v, p.period, 4, 0.52, p.seed+211)
	warpAmt := p.turbulence * 0.06
	wu := tmrbWrap01(u + (warpX*2.0-1.0)*warpAmt)
	wv := tmrbWrap01(v + (warpY*2.0-1.0)*warpAmt)

	// Primary turbulent diagonal marble strata.
	turb := tmrbFBM2D(wu, wv, p.period, 5, 0.55, p.seed+307)
	phase := (u+v)*float64(p.period)*2.0*math.Pi + p.turbulence*(turb*2.0-1.0)*2.2
	wave := math.Abs(math.Sin(phase * 0.5))
	veinPrimary := math.Pow(tmrbClamp01(1.0-wave), p.sharpness)

	// Secondary fine hairline veins via ridged periodic fBm.
	ridge := tmrbRidgedFBM2D(wu, wv, p.period*2, 4, 0.5, p.seed+419)
	veinSecondary := math.Pow(tmrbClamp01(ridge), p.sharpness*1.35+0.5)

	// Cloudy mineral mottling in the stone body.
	mottle := tmrbFBM2D(wu, wv, p.period, 4, 0.5, p.seed+523)
	body := tmrbMixRGB(p.palette.base, p.palette.secondary, tmrbSmoothstep(0.25, 0.80, mottle))

	// Soft halo around primary veins plus crisp vein core.
	halo := math.Pow(tmrbClamp01(1.0-wave), math.Max(0.5, p.sharpness*0.45)) * 0.35
	col := tmrbMixRGB(body, p.palette.accent, halo)
	veinMix := tmrbClamp01(veinPrimary*0.88 + veinSecondary*0.45)
	col = tmrbMixRGB(col, p.palette.vein, veinMix)

	// Polished marble surface with slightly recessed veins.
	height := tmrbClamp01(0.86 - 0.58*veinMix + 0.08*(mottle-0.5))
	return col, height
}

// tmrbEvalGranite evaluates multi-scale speckled mineral crystals (quartz, feldspar, mica).
func tmrbEvalGranite(p tmrbParams, u, v float64) (tmrbRGB, float64) {
	warpX := tmrbFBM2D(u, v, p.period, 3, 0.5, p.seed+601)
	warpY := tmrbFBM2D(u, v, p.period, 3, 0.5, p.seed+701)
	warpAmt := p.turbulence * 0.012
	wu := tmrbWrap01(u + (warpX*2.0-1.0)*warpAmt)
	wv := tmrbWrap01(v + (warpY*2.0-1.0)*warpAmt)

	coarsePeriod := p.period * 4
	medPeriod := p.period * 8
	finePeriod := p.period * 16

	d1C, d2C, idC := tmrbVoronoi2D(wu, wv, coarsePeriod, p.seed+809)
	d1M, _, idM := tmrbVoronoi2D(wu, wv, medPeriod, p.seed+911)
	fineGrain := tmrbValueNoise2D(wu, wv, finePeriod, p.seed+1013)

	// Select mineral crystal type from cell hash: feldspar, dark mica, or bright quartz.
	var col tmrbRGB
	var hVal float64
	switch {
	case idC < 0.28:
		col = p.palette.vein
		hVal = 0.42
	case idC < 0.54:
		col = p.palette.accent
		hVal = 0.84
	case idC < 0.78:
		col = p.palette.base
		hVal = 0.68
	default:
		col = p.palette.secondary
		hVal = 0.60
	}

	// Medium-scale mineral flecks overlaid to break up crystal patches.
	fleckThreshold := tmrbClamp01(0.22 + 0.04*(p.sharpness-2.5))
	if idM < fleckThreshold {
		fleckStrength := tmrbSmoothstep(0.42, 0.08, d1M)
		col = tmrbMixRGB(col, p.palette.vein, fleckStrength*0.75)
		hVal -= fleckStrength * 0.22
	} else if idM > 1.0-fleckThreshold*0.8 {
		glintStrength := tmrbSmoothstep(0.38, 0.06, d1M)
		col = tmrbMixRGB(col, p.palette.accent, glintStrength*0.65)
		hVal += glintStrength * 0.14
	}

	// Subtle grain boundary bevel and fine micro-speckle.
	edge := tmrbSmoothstep(0.0, 0.14, d2C-d1C)
	col = tmrbMixRGB(p.palette.chip3, col, 0.25+0.75*edge)
	grainShift := (fineGrain - 0.5) * 0.14 * math.Min(2.0, p.sharpness*0.4)
	col = tmrbRGB{
		tmrbClamp01(col[0] + grainShift),
		tmrbClamp01(col[1] + grainShift),
		tmrbClamp01(col[2] + grainShift),
	}
	hVal = tmrbClamp01(hVal*edge + 0.15*(1.0-edge) + (fineGrain-0.5)*0.16)
	return col, hVal
}

// tmrbEvalTravertine evaluates banded sedimentary limestone strata with elongated pitted pores.
func tmrbEvalTravertine(p tmrbParams, u, v float64) (tmrbRGB, float64) {
	// Gentle horizontal bedding undulation.
	undul := tmrbFBM2D(u, v, p.period, 4, 0.5, p.seed+1103)
	warpV := tmrbWrap01(v + (undul*2.0-1.0)*p.turbulence*0.03)

	// Layered sedimentary strata along the vertical axis.
	strata1 := 0.5 + 0.5*math.Sin(warpV*float64(p.period)*2.0*math.Pi)
	strata2 := 0.5 + 0.5*math.Sin(warpV*float64(p.period*2)*2.0*math.Pi+1.3)
	strataNoise := tmrbFBM2D(u, warpV, p.period*2, 4, 0.55, p.seed+1213)
	band := tmrbClamp01(0.50*strata1 + 0.25*strata2 + 0.25*strataNoise)

	col := tmrbMixRGB(p.palette.base, p.palette.secondary, band)
	darkSeam := math.Pow(tmrbClamp01(1.0-math.Abs(2.0*strata1-1.0)), p.sharpness*0.9)
	col = tmrbMixRGB(col, p.palette.vein, darkSeam*0.42)

	// Horizontally elongated limestone pores.
	poreRaw := tmrbAnisoNoise2D(u, warpV, p.period*2, p.period*8, p.seed+1307)
	poreDetail := tmrbAnisoNoise2D(u, warpV, p.period*4, p.period*16, p.seed+1423)
	poreField := 0.65*poreRaw + 0.35*poreDetail
	poreCutoff := tmrbClamp01(0.70 - 0.015*(p.sharpness-2.5))
	poreMask := tmrbSmoothstep(poreCutoff, math.Min(0.98, poreCutoff+0.12), poreField)

	col = tmrbMixRGB(col, p.palette.vein, poreMask*0.72)
	height := tmrbClamp01(0.82 - 0.14*darkSeam - 0.58*poreMask + 0.06*(strataNoise-0.5))
	return col, height
}

// tmrbEvalTerrazzo evaluates polygonal/Voronoi colored aggregate stone chips in cement binder.
func tmrbEvalTerrazzo(p tmrbParams, u, v float64) (tmrbRGB, float64) {
	warpX := tmrbFBM2D(u, v, p.period*2, 3, 0.5, p.seed+1511)
	warpY := tmrbFBM2D(u, v, p.period*2, 3, 0.5, p.seed+1609)
	warpAmt := p.turbulence * 0.008
	wu := tmrbWrap01(u + (warpX*2.0-1.0)*warpAmt)
	wv := tmrbWrap01(v + (warpY*2.0-1.0)*warpAmt)

	// Fine sand-speckled cement binder.
	binderNoise := tmrbFBM2D(u, v, p.period*6, 3, 0.55, p.seed+1709)
	binderSpeck := tmrbValueNoise2D(u, v, p.period*16, p.seed+1811)
	col := tmrbMixRGB(p.palette.base, p.palette.secondary, binderNoise*0.65+binderSpeck*0.20)
	hVal := 0.56 + (binderSpeck-0.5)*0.10

	edgeFeather := tmrbClamp01(0.06 / math.Max(0.5, p.sharpness*0.5))

	// Layer 1: smaller background aggregate chips.
	d1S, d2S, idS := tmrbVoronoi2D(wu, wv, p.period*5, p.seed+1907)
	if idS < 0.62 {
		edgeS := d2S - d1S
		maskS := tmrbSmoothstep(0.14, 0.14+edgeFeather, edgeS)
		if maskS > 0 {
			chipCol := tmrbTerrazzoChipColor(p.palette, idS/0.62, binderNoise)
			col = tmrbMixRGB(col, chipCol, maskS)
			hVal = tmrbLerp(hVal, 0.76+0.04*binderNoise, maskS)
		}
	}

	// Layer 2: larger primary polygonal aggregate chips.
	d1L, d2L, idL := tmrbVoronoi2D(wu, wv, p.period*3, p.seed+2011)
	if idL < 0.58 {
		edgeL := d2L - d1L
		maskL := tmrbSmoothstep(0.16, 0.16+edgeFeather, edgeL)
		if maskL > 0 {
			chipCol := tmrbTerrazzoChipColor(p.palette, idL/0.58, binderNoise)
			col = tmrbMixRGB(col, chipCol, maskL)
			hVal = tmrbLerp(hVal, 0.86+0.04*binderNoise, maskL)
		}
	}

	return col, tmrbClamp01(hVal)
}

func tmrbTerrazzoChipColor(pal tmrbPalette, selector, mottle float64) tmrbRGB {
	var base tmrbRGB
	switch {
	case selector < 0.34:
		base = pal.vein
	case selector < 0.64:
		base = pal.accent
	case selector < 0.88:
		base = pal.chip3
	default:
		base = pal.secondary
	}
	return tmrbMixRGB(base, pal.base, (mottle-0.5)*0.16+0.08)
}

// tmrbFBM2D evaluates strictly 2D-periodic fractional Brownian motion in [0, 1].
func tmrbFBM2D(u, v float64, basePeriod, octaves int, persistence float64, seed int64) float64 {
	sum := 0.0
	amp := 1.0
	norm := 0.0
	period := basePeriod
	if period < 1 {
		period = 1
	}
	for oct := range octaves {
		n := tmrbValueNoise2D(u, v, period, seed+int64(oct)*7919)
		sum += amp * n
		norm += amp
		amp *= persistence
		period *= 2
	}
	if norm == 0 {
		return 0.5
	}
	return sum / norm
}

// tmrbRidgedFBM2D evaluates strictly 2D-periodic ridged multifractal noise in [0, 1].
func tmrbRidgedFBM2D(u, v float64, basePeriod, octaves int, persistence float64, seed int64) float64 {
	sum := 0.0
	amp := 1.0
	norm := 0.0
	period := basePeriod
	if period < 1 {
		period = 1
	}
	for oct := range octaves {
		n := tmrbValueNoise2D(u, v, period, seed+int64(oct)*6271)
		r := 1.0 - math.Abs(2.0*n-1.0)
		sum += amp * r * r
		norm += amp
		amp *= persistence
		period *= 2
	}
	if norm == 0 {
		return 0.0
	}
	return sum / norm
}

// tmrbValueNoise2D evaluates strictly 2D-periodic quintic-interpolated value noise in [0, 1].
func tmrbValueNoise2D(u, v float64, period int, seed int64) float64 {
	return tmrbAnisoNoise2D(u, v, period, period, seed)
}

// tmrbAnisoNoise2D evaluates strictly 2D-periodic anisotropic value noise with independent X/Y integer periods.
func tmrbAnisoNoise2D(u, v float64, periodX, periodY int, seed int64) float64 {
	if periodX < 1 {
		periodX = 1
	}
	if periodY < 1 {
		periodY = 1
	}
	x := u * float64(periodX)
	y := v * float64(periodY)
	ix := int(math.Floor(x))
	iy := int(math.Floor(y))
	fx := x - float64(ix)
	fy := y - float64(iy)

	sx := tmrbFade(fx)
	sy := tmrbFade(fy)

	x0 := tmrbMod(ix, periodX)
	x1 := tmrbMod(ix+1, periodX)
	y0 := tmrbMod(iy, periodY)
	y1 := tmrbMod(iy+1, periodY)

	n00 := tmrbHash2F(x0, y0, seed)
	n10 := tmrbHash2F(x1, y0, seed)
	n01 := tmrbHash2F(x0, y1, seed)
	n11 := tmrbHash2F(x1, y1, seed)

	nx0 := tmrbLerp(n00, n10, sx)
	nx1 := tmrbLerp(n01, n11, sx)
	return tmrbLerp(nx0, nx1, sy)
}

// tmrbVoronoi2D evaluates strictly 2D-periodic Voronoi F1, F2 distances and nearest cell hash in [0, 1).
func tmrbVoronoi2D(u, v float64, period int, seed int64) (d1, d2, cellID float64) {
	if period < 1 {
		period = 1
	}
	x := u * float64(period)
	y := v * float64(period)
	ix := int(math.Floor(x))
	iy := int(math.Floor(y))
	fx := x - float64(ix)
	fy := y - float64(iy)

	d1 = 1e9
	d2 = 1e9
	for dy := -1; dy <= 1; dy++ {
		cy := tmrbMod(iy+dy, period)
		for dx := -1; dx <= 1; dx++ {
			cx := tmrbMod(ix+dx, period)
			ox := tmrbHash2F(cx, cy, seed+17)
			oy := tmrbHash2F(cx, cy, seed+53)
			px := float64(dx) + ox - fx
			py := float64(dy) + oy - fy
			dist := math.Hypot(px, py)
			if dist < d1 {
				d2 = d1
				d1 = dist
				cellID = tmrbHash2F(cx, cy, seed+97)
			} else if dist < d2 {
				d2 = dist
			}
		}
	}
	return d1, d2, cellID
}

func tmrbParseHexRGB(s string) (tmrbRGB, error) {
	raw := strings.TrimSpace(s)
	raw = strings.TrimPrefix(raw, "#")
	if len(raw) == 3 {
		raw = string([]byte{raw[0], raw[0], raw[1], raw[1], raw[2], raw[2]})
	}
	if len(raw) != 6 {
		return tmrbRGB{}, fmt.Errorf("invalid hex color %q (want #RRGGBB)", s)
	}
	v, err := strconv.ParseUint(raw, 16, 32)
	if err != nil {
		return tmrbRGB{}, fmt.Errorf("invalid hex color %q: %w", s, err)
	}
	return tmrbRGB{
		float64((v>>16)&0xff) / 255.0,
		float64((v>>8)&0xff) / 255.0,
		float64(v&0xff) / 255.0,
	}, nil
}

func tmrbHexConst(r, g, b uint8) tmrbRGB {
	return tmrbRGB{float64(r) / 255.0, float64(g) / 255.0, float64(b) / 255.0}
}

func tmrbMixRGB(a, b tmrbRGB, t float64) tmrbRGB {
	t = tmrbClamp01(t)
	return tmrbRGB{
		tmrbLerp(a[0], b[0], t),
		tmrbLerp(a[1], b[1], t),
		tmrbLerp(a[2], b[2], t),
	}
}

func tmrbHash2F(x, y int, seed int64) float64 {
	h := uint64(seed)*0x9e3779b97f4a7c15 ^ uint64(int64(x))*0xbf58476d1ce4e5b9 ^ uint64(int64(y))*0x94d049bb133111eb
	h ^= h >> 30
	h *= 0xbf58476d1ce4e5b9
	h ^= h >> 27
	h *= 0x94d049bb133111eb
	h ^= h >> 31
	return float64(h>>11) * (1.0 / (1 << 53))
}

func tmrbFade(t float64) float64 {
	return t * t * t * (t*(t*6.0-15.0) + 10.0)
}

func tmrbSmoothstep(edge0, edge1, x float64) float64 {
	if edge0 == edge1 {
		if x < edge0 {
			return 0
		}
		return 1
	}
	t := tmrbClamp01((x - edge0) / (edge1 - edge0))
	return t * t * (3.0 - 2.0*t)
}

func tmrbMod(a, m int) int {
	r := a % m
	if r < 0 {
		r += m
	}
	return r
}

func tmrbWrap01(v float64) float64 {
	v -= math.Floor(v)
	if v < 0 {
		v += 1.0
	}
	return v
}

func tmrbClamp01(v float64) float64 {
	if v < 0 {
		return 0
	}
	if v > 1 {
		return 1
	}
	return v
}

func tmrbLerp(a, b, t float64) float64 {
	return a + (b-a)*t
}

func tmrbQuantizeU8(v float64) uint8 {
	return uint8(math.Round(tmrbClamp01(v) * 255.0))
}
