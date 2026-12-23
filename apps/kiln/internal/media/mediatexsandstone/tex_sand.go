package mediatexsandstone

import (
	"fmt"
	"image"
	"math"
	"os"
	"path/filepath"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediaexr"
)

// TexSandMode names a procedural terrain sand, mudflat, or gravel synthesis mode.
type TexSandMode string

const (
	TexSandRipples    TexSandMode = "ripples"
	TexSandBeach      TexSandMode = "beach"
	TexSandCrackedMud TexSandMode = "cracked-mud"
	TexSandGravel     TexSandMode = "gravel"
)

// TexSandPreset names a curated mineral color palette for sand, clay, and river gravel.
type TexSandPreset string

const (
	TexSandPresetSahara        TexSandPreset = "sahara"
	TexSandPresetRedMars       TexSandPreset = "red-mars"
	TexSandPresetWhiteCoral    TexSandPreset = "white-coral"
	TexSandPresetBlackVolcanic TexSandPreset = "black-volcanic"
	TexSandPresetDryClay       TexSandPreset = "dry-clay"
	TexSandPresetRiverPebble   TexSandPreset = "river-pebble"
)

const (
	DefaultTexSandMode   = TexSandRipples
	DefaultTexSandPreset = TexSandPresetSahara
	DefaultTexSandWidth  = 512
	DefaultTexSandHeight = 512
	MinTexSandDim        = 16
	MaxTexSandDim        = 4096
	DefaultTexSandScale  = 8
	MinTexSandScale      = 2
	MaxTexSandScale      = 64
	DefaultTexSandGrain  = 0.25
	MinTexSandGrain      = 0.0
	MaxTexSandGrain      = 1.0
	DefaultTexSandWarp   = 0.6
	MinTexSandWarp       = 0.0
	MaxTexSandWarp       = 4.0
	DefaultTexSandSeed   = int64(1)
)

const tsndTwoPi = 2.0 * math.Pi

// ListTexSandModes returns all supported texsand mode names in canonical order.
func ListTexSandModes() []string {
	return []string{
		string(TexSandRipples),
		string(TexSandBeach),
		string(TexSandCrackedMud),
		string(TexSandGravel),
	}
}

// ParseTexSandMode validates and normalizes a texsand mode name.
func ParseTexSandMode(raw string) (TexSandMode, error) {
	m := TexSandMode(strings.ToLower(strings.TrimSpace(raw)))
	switch m {
	case TexSandRipples, TexSandBeach, TexSandCrackedMud, TexSandGravel:
		return m, nil
	default:
		return "", fmt.Errorf("unknown gen tex sand mode %q (want %s)", raw, strings.Join(ListTexSandModes(), ", "))
	}
}

// ListTexSandPresets returns all supported texsand preset names in canonical order.
func ListTexSandPresets() []string {
	return []string{
		string(TexSandPresetSahara),
		string(TexSandPresetRedMars),
		string(TexSandPresetWhiteCoral),
		string(TexSandPresetBlackVolcanic),
		string(TexSandPresetDryClay),
		string(TexSandPresetRiverPebble),
	}
}

// ParseTexSandPreset validates and normalizes a texsand preset name.
func ParseTexSandPreset(raw string) (TexSandPreset, error) {
	p := TexSandPreset(strings.ToLower(strings.TrimSpace(raw)))
	switch p {
	case TexSandPresetSahara,
		TexSandPresetRedMars,
		TexSandPresetWhiteCoral,
		TexSandPresetBlackVolcanic,
		TexSandPresetDryClay,
		TexSandPresetRiverPebble:
		return p, nil
	default:
		return "", fmt.Errorf("unknown gen tex sand preset %q (want %s)", raw, strings.Join(ListTexSandPresets(), ", "))
	}
}

// TexSandOptions configures GenerateTexSand and GenerateTexSandFile.
// Zero-value fields use defaults; set GrainSet or WarpSet to explicitly pass 0.
type TexSandOptions struct {
	Width     int
	Height    int
	Mode      TexSandMode
	Preset    TexSandPreset
	Scale     int
	Grain     float64
	GrainSet  bool
	Warp      float64
	WarpSet   bool
	HeightMap bool
	Seed      int64
}

// DefaultTexSandOptions returns TexSandOptions populated with defaults.
func DefaultTexSandOptions() TexSandOptions {
	return TexSandOptions{
		Width:    DefaultTexSandWidth,
		Height:   DefaultTexSandHeight,
		Mode:     DefaultTexSandMode,
		Preset:   DefaultTexSandPreset,
		Scale:    DefaultTexSandScale,
		Grain:    DefaultTexSandGrain,
		GrainSet: true,
		Warp:     DefaultTexSandWarp,
		WarpSet:  true,
		Seed:     DefaultTexSandSeed,
	}
}

// TexSandReport summarizes a generated seamless tileable sand, mudflat, or gravel texture.
type TexSandReport struct {
	Output           string  `json:"output,omitempty"`
	Width            int     `json:"width"`
	Height           int     `json:"height"`
	Mode             string  `json:"mode"`
	Preset           string  `json:"preset"`
	Scale            int     `json:"scale"`
	HeightMap        bool    `json:"heightMap"`
	MeanLuminance    float64 `json:"meanLuminance"`
	SeamlessEdgeDiff float64 `json:"seamlessEdgeDiff"`
}

type tsndPalette struct {
	dark   [3]float64
	mid    [3]float64
	light  [3]float64
	accent [3]float64
	speck  [3]float64
}

type tsndParams struct {
	width     int
	height    int
	mode      TexSandMode
	preset    TexSandPreset
	palette   tsndPalette
	scale     int
	grain     float64
	warp      float64
	heightMap bool
	seed      int64
}

type tsndVoronoiSample struct {
	f1     float64
	f2     float64
	edge   float64
	cellID float64
}

// GenerateTexSand synthesizes a strictly 2D-periodic seamless tileable desert ripple,
// coastal beach sand, cracked dry mudflat, or riverbed gravel texture.
func GenerateTexSand(opts TexSandOptions) (*image.NRGBA, TexSandReport, error) {
	p, err := tsndResolve(opts)
	if err != nil {
		return nil, TexSandReport{}, err
	}

	img := image.NewNRGBA(image.Rect(0, 0, p.width, p.height))
	invW := 1.0 / float64(p.width)
	invH := 1.0 / float64(p.height)

	lumSum := 0.0

	for y := range p.height {
		v := (float64(y) + 0.5) * invH
		rowOff := y * img.Stride
		for x := range p.width {
			u := (float64(x) + 0.5) * invW

			var rgb [3]float64
			var hVal float64

			switch p.mode {
			case TexSandBeach:
				rgb, hVal = tsndEvalBeach(u, v, p)
			case TexSandCrackedMud:
				rgb, hVal = tsndEvalCrackedMud(u, v, p)
			case TexSandGravel:
				rgb, hVal = tsndEvalGravel(u, v, p)
			default: // TexSandRipples
				rgb, hVal = tsndEvalRipples(u, v, p)
			}

			hVal = tsndClamp01(hVal)
			o := rowOff + x*4
			if p.heightMap {
				g := tsndQuantizeU8(hVal)
				img.Pix[o+0] = g
				img.Pix[o+1] = g
				img.Pix[o+2] = g
				img.Pix[o+3] = 255
				lumSum += float64(g) / 255.0
			} else {
				r := tsndQuantizeU8(rgb[0])
				g := tsndQuantizeU8(rgb[1])
				b := tsndQuantizeU8(rgb[2])
				img.Pix[o+0] = r
				img.Pix[o+1] = g
				img.Pix[o+2] = b
				img.Pix[o+3] = 255
				lumSum += (0.2126*float64(r) + 0.7152*float64(g) + 0.0722*float64(b)) / 255.0
			}
		}
	}

	hDiff, vDiff := tsndSeamMAE(img)
	report := TexSandReport{
		Width:            p.width,
		Height:           p.height,
		Mode:             string(p.mode),
		Preset:           string(p.preset),
		Scale:            p.scale,
		HeightMap:        p.heightMap,
		MeanLuminance:    tsndRound6(lumSum / float64(p.width*p.height)),
		SeamlessEdgeDiff: tsndRound6(0.5 * (hDiff + vDiff)),
	}
	return img, report, nil
}

// GenerateTexSandFile generates a seamless sand/mud/gravel texture and writes it atomically as PNG.
func GenerateTexSandFile(outPath string, opts TexSandOptions) (TexSandReport, error) {
	if strings.TrimSpace(outPath) == "" {
		return TexSandReport{}, fmt.Errorf("media: output path is required")
	}
	img, report, err := GenerateTexSand(opts)
	if err != nil {
		return TexSandReport{}, err
	}
	dir := filepath.Dir(outPath)
	if dir != "" && dir != "." {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return TexSandReport{}, fmt.Errorf("media: create output directory %s: %w", dir, err)
		}
	}
	if err := mediaexr.WritePNG(outPath, img); err != nil {
		return TexSandReport{}, err
	}
	report.Output = outPath
	return report, nil
}

func tsndPresetPalette(preset TexSandPreset) tsndPalette {
	switch preset {
	case TexSandPresetRedMars:
		return tsndPalette{
			dark:   [3]float64{0.34, 0.14, 0.09},
			mid:    [3]float64{0.65, 0.28, 0.16},
			light:  [3]float64{0.82, 0.46, 0.30},
			accent: [3]float64{0.48, 0.20, 0.14},
			speck:  [3]float64{0.90, 0.68, 0.52},
		}
	case TexSandPresetWhiteCoral:
		return tsndPalette{
			dark:   [3]float64{0.68, 0.64, 0.56},
			mid:    [3]float64{0.88, 0.85, 0.78},
			light:  [3]float64{0.97, 0.95, 0.90},
			accent: [3]float64{0.84, 0.77, 0.72},
			speck:  [3]float64{1.00, 0.99, 0.96},
		}
	case TexSandPresetBlackVolcanic:
		return tsndPalette{
			dark:   [3]float64{0.08, 0.08, 0.09},
			mid:    [3]float64{0.17, 0.17, 0.19},
			light:  [3]float64{0.30, 0.31, 0.33},
			accent: [3]float64{0.22, 0.20, 0.19},
			speck:  [3]float64{0.58, 0.60, 0.64},
		}
	case TexSandPresetDryClay:
		return tsndPalette{
			dark:   [3]float64{0.34, 0.28, 0.22},
			mid:    [3]float64{0.72, 0.64, 0.52},
			light:  [3]float64{0.86, 0.80, 0.69},
			accent: [3]float64{0.62, 0.53, 0.42},
			speck:  [3]float64{0.93, 0.90, 0.84},
		}
	case TexSandPresetRiverPebble:
		return tsndPalette{
			dark:   [3]float64{0.26, 0.25, 0.23},
			mid:    [3]float64{0.50, 0.48, 0.44},
			light:  [3]float64{0.72, 0.67, 0.59},
			accent: [3]float64{0.42, 0.46, 0.49},
			speck:  [3]float64{0.84, 0.80, 0.72},
		}
	default: // TexSandPresetSahara
		return tsndPalette{
			dark:   [3]float64{0.58, 0.39, 0.20},
			mid:    [3]float64{0.82, 0.64, 0.38},
			light:  [3]float64{0.94, 0.81, 0.57},
			accent: [3]float64{0.73, 0.50, 0.28},
			speck:  [3]float64{0.98, 0.93, 0.82},
		}
	}
}

func tsndResolve(opts TexSandOptions) (tsndParams, error) {
	mode := opts.Mode
	if strings.TrimSpace(string(mode)) == "" {
		mode = DefaultTexSandMode
	}
	mode, err := ParseTexSandMode(string(mode))
	if err != nil {
		return tsndParams{}, fmt.Errorf("media: %w", err)
	}

	preset := opts.Preset
	if strings.TrimSpace(string(preset)) == "" {
		preset = DefaultTexSandPreset
	}
	preset, err = ParseTexSandPreset(string(preset))
	if err != nil {
		return tsndParams{}, fmt.Errorf("media: %w", err)
	}

	w := opts.Width
	if w == 0 {
		w = DefaultTexSandWidth
	}
	if w < MinTexSandDim || w > MaxTexSandDim {
		return tsndParams{}, fmt.Errorf("media: width must be between %d and %d, got %d", MinTexSandDim, MaxTexSandDim, w)
	}

	h := opts.Height
	if h == 0 {
		h = DefaultTexSandHeight
	}
	if h < MinTexSandDim || h > MaxTexSandDim {
		return tsndParams{}, fmt.Errorf("media: height must be between %d and %d, got %d", MinTexSandDim, MaxTexSandDim, h)
	}

	scale := opts.Scale
	if scale == 0 {
		scale = DefaultTexSandScale
	}
	if scale < MinTexSandScale || scale > MaxTexSandScale {
		return tsndParams{}, fmt.Errorf("media: scale must be between %d and %d, got %d", MinTexSandScale, MaxTexSandScale, scale)
	}

	grain := opts.Grain
	if !opts.GrainSet && grain == 0 {
		grain = DefaultTexSandGrain
	}
	if math.IsNaN(grain) || math.IsInf(grain, 0) || grain < MinTexSandGrain || grain > MaxTexSandGrain {
		return tsndParams{}, fmt.Errorf("media: grain must be between %g and %g, got %v", MinTexSandGrain, MaxTexSandGrain, grain)
	}

	warp := opts.Warp
	if !opts.WarpSet && warp == 0 {
		warp = DefaultTexSandWarp
	}
	if math.IsNaN(warp) || math.IsInf(warp, 0) || warp < MinTexSandWarp || warp > MaxTexSandWarp {
		return tsndParams{}, fmt.Errorf("media: warp must be between %g and %g, got %v", MinTexSandWarp, MaxTexSandWarp, warp)
	}

	seed := opts.Seed
	if seed == 0 {
		seed = DefaultTexSandSeed
	}

	return tsndParams{
		width:     w,
		height:    h,
		mode:      mode,
		preset:    preset,
		palette:   tsndPresetPalette(preset),
		scale:     scale,
		grain:     grain,
		warp:      warp,
		heightMap: opts.HeightMap,
		seed:      seed,
	}, nil
}

// tsndEvalRipples synthesizes wind-sculpted asymmetric desert sand ripples with
// domain-warped periodic wave ridges and fine quartz grain sparkle.
func tsndEvalRipples(u, v float64, p tsndParams) ([3]float64, float64) {
	warpFreqX := max(1, p.scale/4)
	warpFreqY := max(2, p.scale/2)

	// Periodic wind-drift domain warp creates meandering crests and natural bifurcations.
	w1 := (tsndFBM(u, v, warpFreqX, warpFreqY, 3, p.seed+101) - 0.5) * 2.0
	w2 := (tsndFBM(u+0.31, v+0.17, warpFreqY, warpFreqY, 3, p.seed+211) - 0.5) * 2.0
	phaseShift := p.warp * (1.85*w1 + 0.65*w2)

	// Primary asymmetric sand ripple wave (gentle windward slope, steeper leeward slip-face).
	phase := v*float64(p.scale)*tsndTwoPi + phaseShift
	asym := phase + 0.42*math.Sin(phase)
	primaryWave := 0.5 + 0.5*math.Sin(asym)
	primaryRidge := math.Pow(primaryWave, 1.30)

	// Subtle secondary harmonic ripple that forks between primary crests.
	phase2 := (v*float64(p.scale) + u*float64(max(1, p.scale/4))) * tsndTwoPi
	secWave := 0.5 + 0.5*math.Sin(phase2+phaseShift*1.15)
	forkMask := tsndSmoothstep(0.35, 0.80, tsndFBM(u+0.47, v+0.23, warpFreqX, warpFreqX, 2, p.seed+307))
	ripple := tsndLerp(primaryRidge, 0.65*primaryRidge+0.35*secWave, forkMask*0.45)

	// Broad dune undulation across the tile.
	macro := tsndFBM(u, v, max(1, p.scale/4), max(1, p.scale/4), 3, p.seed+401)

	// Fine periodic mineral grain and sunlit quartz sparkle.
	grainFreq := min(p.scale*16, 256)
	micro := tsndValueNoise(u+0.137, v+0.271, grainFreq, grainFreq, p.seed+503)
	sparkFreq := min(p.scale*24, 320)
	sparkRaw := tsndValueNoise(u+0.193, v+0.431, sparkFreq, sparkFreq, p.seed+617)
	sparkle := tsndSmoothstep(0.82, 0.96, sparkRaw) * tsndSmoothstep(0.45, 0.85, ripple)

	height := tsndClamp01(0.76*ripple + 0.16*macro + 0.08*(micro-0.5)*2.0*p.grain + 0.04*sparkle*p.grain)

	// Directional slope shading distinguishes sunlit windward faces from shaded leeward troughs.
	slope := 0.5 + 0.5*math.Cos(asym)
	shade := tsndClamp01(0.62*ripple + 0.26*slope + 0.12*macro)

	rgb := tsndLerpRGB(p.palette.dark, p.palette.mid, tsndSmoothstep(0.08, 0.56, shade))
	rgb = tsndLerpRGB(rgb, p.palette.light, tsndSmoothstep(0.52, 0.94, shade))

	// Subtle iron/mineral banding along wind troughs.
	mottle := tsndFBM(u+0.29, v+0.61, max(2, p.scale/2), max(2, p.scale/2), 3, p.seed+733)
	rgb = tsndLerpRGB(rgb, p.palette.accent, mottle*0.24*(1.0-0.5*ripple))

	// Apply fine mineral grain and quartz glint.
	grainDelta := (micro - 0.5) * 0.26 * p.grain
	rgb = tsndAddRGB(rgb, grainDelta)
	rgb = tsndLerpRGB(rgb, p.palette.speck, sparkle*(0.35+0.45*p.grain))

	return rgb, height
}

// tsndEvalBeach synthesizes smooth damp coastal beach sand with fine shell/mineral
// speckles and gentle tidal undulations.
func tsndEvalBeach(u, v float64, p tsndParams) ([3]float64, float64) {
	freqU := max(1, p.scale/4)
	freqV := max(2, p.scale/2)

	// Gentle curved swash-line domain warp.
	wu, wv := tsndDomainWarp(u, v, freqU, freqV, 0.14*p.warp, p.seed+1009)

	// Smooth tidal undulations and dampness bands running along the shoreline.
	tidalWave := 0.5 + 0.5*math.Sin(wv*float64(freqV)*tsndTwoPi+0.3*math.Sin(wu*float64(freqU)*tsndTwoPi))
	broad := tsndFBM(wu, wv, freqU, freqV, 4, p.seed+1103)
	swash := tsndClamp01(0.52*broad + 0.48*tidalWave)

	// Subtle dampness gradient: lower swash troughs hold more moisture and appear darker.
	damp := 1.0 - tsndSmoothstep(0.22, 0.78, swash)

	// Fine sand grain and scattered crushed shell / dark mineral speckles.
	grainFreq := min(p.scale*20, 280)
	micro := tsndValueNoise(u+0.137, v+0.271, grainFreq, grainFreq, p.seed+1201)
	speckFreq := min(p.scale*16, 224)
	shellNoise := tsndValueNoise(u+0.371, v+0.139, speckFreq, speckFreq, p.seed+1307)
	darkNoise := tsndValueNoise(u+0.613, v+0.479, speckFreq, speckFreq, p.seed+1409)

	shellSpeck := tsndSmoothstep(0.80, 0.94, shellNoise)
	darkSpeck := tsndSmoothstep(0.83, 0.95, darkNoise)

	height := tsndClamp01(0.24 + 0.56*swash + 0.10*(micro-0.5)*2.0*(0.3+0.7*p.grain) + 0.08*shellSpeck*(0.25+0.75*p.grain))

	rgb := tsndLerpRGB(p.palette.mid, p.palette.light, tsndSmoothstep(0.35, 0.88, swash))
	rgb = tsndLerpRGB(rgb, p.palette.dark, damp*0.58)

	// Subtle wet mineral tint variation.
	tintVar := tsndFBM(u+0.17, v+0.53, freqV, freqV, 3, p.seed+1511)
	rgb = tsndLerpRGB(rgb, p.palette.accent, tintVar*0.18)

	// Fine grain and crushed shell / basalt mineral flecks.
	grainAmp := 0.12 + 0.24*p.grain
	rgb = tsndAddRGB(rgb, (micro-0.5)*grainAmp)
	rgb = tsndLerpRGB(rgb, p.palette.speck, shellSpeck*(0.30+0.50*p.grain))
	rgb = tsndLerpRGB(rgb, tsndScaleRGB(p.palette.dark, 0.62), darkSpeck*(0.28+0.42*p.grain))

	return rgb, height
}

// tsndEvalCrackedMud synthesizes sun-baked polygonal desiccated mud plates separated
// by deep jagged drying cracks via periodic F2-F1 Voronoi.
func tsndEvalCrackedMud(u, v float64, p tsndParams) ([3]float64, float64) {
	// Organic domain warp turns straight Voronoi bisectors into jagged desiccation fractures.
	wu, wv := tsndDomainWarp(u, v, p.scale, p.scale, 0.18*p.warp, p.seed+2003)
	// Secondary fine jitter along crack edges.
	jFreq := min(p.scale*4, 160)
	ju := (tsndPerlin(u, v, jFreq, jFreq, p.seed+2111) - 0.5) * (0.045 * (0.3 + 0.7*p.warp) / float64(p.scale))
	jv := (tsndPerlin(u+0.41, v+0.23, jFreq, jFreq, p.seed+2207) - 0.5) * (0.045 * (0.3 + 0.7*p.warp) / float64(p.scale))

	vor1 := tsndVoronoi(wu+ju, wv+jv, p.scale, p.scale, p.seed+2309)
	vor2 := tsndVoronoi(wu+0.19, wv+0.37, p.scale*2, p.scale*2, p.seed+2411)

	// Primary deep drying cracks (F2 - F1 near 0).
	primaryPlate := tsndSmoothstep(0.02, 0.20, vor1.edge)
	// Shallower secondary crazing cracks inside larger plates.
	secCrack := (1.0 - tsndSmoothstep(0.02, 0.10, vor2.edge)) * tsndSmoothstep(0.25, 0.75, vor1.cellID)
	plateMask := tsndClamp01(primaryPlate * (1.0 - 0.35*secCrack))

	// Desiccated clay plates cup slightly upward near the fracture rim and dip toward the center.
	rimCurl := tsndSmoothstep(0.08, 0.20, vor1.edge) * (1.0 - tsndSmoothstep(0.20, 0.46, vor1.edge))
	plateSurf := tsndFBM(u, v, p.scale*2, p.scale*2, 4, p.seed+2503)
	grainFreq := min(p.scale*16, 256)
	micro := tsndValueNoise(u+0.137, v+0.271, grainFreq, grainFreq, p.seed+2609)

	// Height: deep cracks dark, raised cupped plates bright.
	plateHeight := 0.68 + 0.16*rimCurl + 0.10*(plateSurf-0.5) + 0.08*(micro-0.5)*2.0*p.grain
	crackFloor := 0.08 + 0.06*plateSurf
	height := tsndClamp01(tsndLerp(crackFloor, plateHeight, plateMask))

	// Per-plate tone variation + dried alkali rim highlight.
	plateRGB := tsndLerpRGB(p.palette.mid, p.palette.light, 0.30+0.45*vor1.cellID)
	plateRGB = tsndLerpRGB(plateRGB, p.palette.accent, plateSurf*0.32)
	plateRGB = tsndLerpRGB(plateRGB, p.palette.speck, rimCurl*0.30*primaryPlate)
	plateRGB = tsndAddRGB(plateRGB, (micro-0.5)*0.22*p.grain)

	// Deep shadowed crack floor transitioning smoothly through shaded crack walls to the plate surface.
	crackRGB := tsndScaleRGB(p.palette.dark, 0.48)
	bevelRGB := tsndScaleRGB(p.palette.dark, 0.82)
	outRGB := tsndLerpRGB(crackRGB, bevelRGB, tsndClamp01(plateMask*2.0))
	outRGB = tsndLerpRGB(outRGB, plateRGB, tsndClamp01((plateMask-0.25)/0.75))

	return outRGB, height
}

// tsndEvalGravel synthesizes packed multi-size rounded river pebbles over coarse sand grit
// using layered strictly periodic Voronoi stones.
func tsndEvalGravel(u, v float64, p tsndParams) ([3]float64, float64) {
	// Mild domain warp rounds pebble silhouettes without breaking periodicity.
	wu, wv := tsndDomainWarp(u, v, p.scale, p.scale, 0.08*p.warp, p.seed+3001)

	// Layer 1: primary larger rounded river stones.
	vor1 := tsndVoronoi(wu, wv, p.scale, p.scale, p.seed+3109)
	// Layer 2: secondary smaller stones filling gaps between primary pebbles.
	vor2 := tsndVoronoi(wu+0.23, wv+0.41, p.scale*2, p.scale*2, p.seed+3203)

	// Smooth dome height profile for each Voronoi stone.
	stoneMask1 := tsndSmoothstep(0.03, 0.17, vor1.edge)
	dome1 := stoneMask1 * tsndClamp01(1.0-0.55*vor1.f1*vor1.f1)
	// Keep ~70% of primary cells as prominent stones so smaller pebbles and grit peek through.
	stoneHeight1 := dome1 * (0.68 + 0.32*vor1.cellID)
	if vor1.cellID < 0.24 {
		stoneHeight1 *= 0.35
	}

	stoneMask2 := tsndSmoothstep(0.03, 0.16, vor2.edge)
	dome2 := stoneMask2 * tsndClamp01(1.0-0.52*vor2.f1*vor2.f1)
	stoneHeight2 := dome2 * (0.50 + 0.28*vor2.cellID)

	// Coarse sand grit bed beneath and between stones.
	gritFreq := min(p.scale*16, 256)
	grit := tsndValueNoise(u+0.137, v+0.271, gritFreq, gritFreq, p.seed+3301)
	gritBed := 0.14 + 0.14*grit

	// Determine winning top layer by height.
	height := gritBed
	winLayer := 0 // 0=grit, 1=large stone, 2=small stone
	if stoneHeight2 > height {
		height = stoneHeight2
		winLayer = 2
	}
	if stoneHeight1 > height {
		height = stoneHeight1
		winLayer = 1
	}

	// Micro surface roughness on stones and grit.
	micro := tsndValueNoise(u+0.313, v+0.179, gritFreq, gritFreq, p.seed+3407)
	height = tsndClamp01(height + (micro-0.5)*0.10*p.grain)

	var rgb [3]float64
	switch winLayer {
	case 1:
		rgb = tsndPebbleColor(vor1.cellID, p.palette)
		// Rounded stone shading: bright crown, darkened base/crevice.
		shade := 0.62 + 0.48*tsndSmoothstep(0.20, 0.92, stoneHeight1)
		rgb = tsndScaleRGB(rgb, shade)
		// Subtle mineral mottling inside the stone.
		vein := tsndFBM(u+0.11, v+0.29, p.scale*3, p.scale*3, 2, p.seed+3511)
		rgb = tsndLerpRGB(rgb, p.palette.speck, tsndSmoothstep(0.68, 0.92, vein)*0.22)
	case 2:
		rgb = tsndPebbleColor(math.Mod(vor2.cellID+0.37, 1.0), p.palette)
		shade := 0.56 + 0.46*tsndSmoothstep(0.15, 0.78, stoneHeight2)
		rgb = tsndScaleRGB(rgb, shade)
	default:
		// Coarse damp sand grit in crevices between pebbles.
		rgb = tsndLerpRGB(tsndScaleRGB(p.palette.dark, 0.72), p.palette.mid, grit*0.55)
	}

	rgb = tsndAddRGB(rgb, (micro-0.5)*0.20*p.grain)
	return rgb, height
}

func tsndPebbleColor(cellID float64, pal tsndPalette) [3]float64 {
	switch {
	case cellID < 0.25:
		return tsndLerpRGB(pal.dark, pal.accent, cellID/0.25)
	case cellID < 0.55:
		return tsndLerpRGB(pal.accent, pal.mid, (cellID-0.25)/0.30)
	case cellID < 0.85:
		return tsndLerpRGB(pal.mid, pal.light, (cellID-0.55)/0.30)
	default:
		return tsndLerpRGB(pal.light, pal.speck, (cellID-0.85)/0.15)
	}
}

// tsndDomainWarp shifts (u, v) by a strictly periodic fBm displacement vector.
func tsndDomainWarp(u, v float64, px, py int, strength float64, seed int64) (float64, float64) {
	if strength == 0 {
		return u, v
	}
	ampX := strength / float64(px)
	ampY := strength / float64(py)
	wx := (tsndFBM(u, v, px, py, 3, seed+31) - 0.5) * 2.0 * ampX
	wy := (tsndFBM(u+0.37, v+0.19, px, py, 3, seed+97) - 0.5) * 2.0 * ampY
	return u + wx, v + wy
}

// tsndFBM evaluates multi-octave strictly periodic 2D gradient noise normalized to [0, 1].
func tsndFBM(u, v float64, px, py, octaves int, seed int64) float64 {
	sum := 0.0
	amp := 0.5
	ampSum := 0.0
	fx := px
	fy := py
	for i := range octaves {
		n := tsndPerlin(u, v, fx, fy, seed+int64(i)*104729)
		sum += n * amp
		ampSum += amp
		amp *= 0.5
		fx *= 2
		fy *= 2
	}
	if ampSum == 0 {
		return 0.5
	}
	return tsndClamp01(sum / ampSum)
}

// tsndPerlin evaluates strictly periodic 2D gradient noise with integer periods (px, py), mapped to [0, 1].
func tsndPerlin(u, v float64, px, py int, seed int64) float64 {
	fx := u * float64(px)
	fy := v * float64(py)
	x0 := int(math.Floor(fx))
	y0 := int(math.Floor(fy))
	tx := fx - float64(x0)
	ty := fy - float64(y0)

	ix0 := tsndMod(x0, px)
	iy0 := tsndMod(y0, py)
	ix1 := tsndMod(x0+1, px)
	iy1 := tsndMod(y0+1, py)

	n00 := tsndGradDot(ix0, iy0, tx, ty, seed)
	n10 := tsndGradDot(ix1, iy0, tx-1.0, ty, seed)
	n01 := tsndGradDot(ix0, iy1, tx, ty-1.0, seed)
	n11 := tsndGradDot(ix1, iy1, tx-1.0, ty-1.0, seed)

	sx := tsndFade(tx)
	sy := tsndFade(ty)

	nx0 := tsndLerp(n00, n10, sx)
	nx1 := tsndLerp(n01, n11, sx)
	n := tsndLerp(nx0, nx1, sy)

	return tsndClamp01(0.5 + 0.5*n*1.35)
}

// tsndValueNoise evaluates strictly periodic 2D smooth value noise with integer periods (px, py), in [0, 1].
func tsndValueNoise(u, v float64, px, py int, seed int64) float64 {
	fx := u * float64(px)
	fy := v * float64(py)
	x0 := int(math.Floor(fx))
	y0 := int(math.Floor(fy))
	tx := fx - float64(x0)
	ty := fy - float64(y0)

	ix0 := tsndMod(x0, px)
	iy0 := tsndMod(y0, py)
	ix1 := tsndMod(x0+1, px)
	iy1 := tsndMod(y0+1, py)

	v00 := tsndHash2F(ix0, iy0, seed)
	v10 := tsndHash2F(ix1, iy0, seed)
	v01 := tsndHash2F(ix0, iy1, seed)
	v11 := tsndHash2F(ix1, iy1, seed)

	sx := tsndFade(tx)
	sy := tsndFade(ty)

	nx0 := tsndLerp(v00, v10, sx)
	nx1 := tsndLerp(v01, v11, sx)
	return tsndClamp01(tsndLerp(nx0, nx1, sy))
}

func tsndGradDot(ix, iy int, dx, dy float64, seed int64) float64 {
	angle := tsndHash2F(ix, iy, seed) * tsndTwoPi
	return math.Cos(angle)*dx + math.Sin(angle)*dy
}

// tsndVoronoi evaluates strictly periodic 2D Voronoi F1, F2, edge distance (F2-F1), and winning cell ID.
func tsndVoronoi(u, v float64, px, py int, seed int64) tsndVoronoiSample {
	fx := u * float64(px)
	fy := v * float64(py)
	ix := int(math.Floor(fx))
	iy := int(math.Floor(fy))
	lx := fx - float64(ix)
	ly := fy - float64(iy)

	d1 := math.Inf(1)
	d2 := math.Inf(1)
	cellID := 0.0

	for dy := -1; dy <= 1; dy++ {
		cy := tsndMod(iy+dy, py)
		for dx := -1; dx <= 1; dx++ {
			cx := tsndMod(ix+dx, px)
			ox := 0.12 + 0.76*tsndHash2F(cx, cy, seed+13)
			oy := 0.12 + 0.76*tsndHash2F(cx, cy, seed+41)
			rx := float64(dx) + ox - lx
			ry := float64(dy) + oy - ly
			dist := math.Hypot(rx, ry)
			if dist < d1 {
				d2 = d1
				d1 = dist
				cellID = tsndHash2F(cx, cy, seed+89)
			} else if dist < d2 {
				d2 = dist
			}
		}
	}
	return tsndVoronoiSample{
		f1:     d1,
		f2:     d2,
		edge:   d2 - d1,
		cellID: cellID,
	}
}

// tsndSeamMAE measures normalized RGB channel mean absolute error across horizontal (x=0 vs x=W-1)
// and vertical (y=0 vs y=H-1) tile wrap borders.
func tsndSeamMAE(img *image.NRGBA) (horizMAE, vertMAE float64) {
	b := img.Bounds()
	w, h := b.Dx(), b.Dy()
	if w < 2 || h < 2 {
		return 0, 0
	}

	hSum := 0.0
	for y := range h {
		oL := y * img.Stride
		oR := y*img.Stride + (w-1)*4
		hSum += math.Abs(float64(img.Pix[oL+0]) - float64(img.Pix[oR+0]))
		hSum += math.Abs(float64(img.Pix[oL+1]) - float64(img.Pix[oR+1]))
		hSum += math.Abs(float64(img.Pix[oL+2]) - float64(img.Pix[oR+2]))
	}
	horizMAE = hSum / (3.0 * 255.0 * float64(h))

	vSum := 0.0
	botRow := (h - 1) * img.Stride
	for x := range w {
		oT := x * 4
		oB := botRow + x*4
		vSum += math.Abs(float64(img.Pix[oT+0]) - float64(img.Pix[oB+0]))
		vSum += math.Abs(float64(img.Pix[oT+1]) - float64(img.Pix[oB+1]))
		vSum += math.Abs(float64(img.Pix[oT+2]) - float64(img.Pix[oB+2]))
	}
	vertMAE = vSum / (3.0 * 255.0 * float64(w))
	return horizMAE, vertMAE
}

// tsndHash2F returns a deterministic pseudo-random float64 in [0, 1) from (x, y, seed).
func tsndHash2F(x, y int, seed int64) float64 {
	h := uint64(0x6a09e667f3bcc908) ^ uint64(seed)*0x9e3779b97f4a7c15 ^ uint64(int64(x))*0xbf58476d1ce4e5b9 ^ uint64(int64(y))*0x94d049bb133111eb
	h ^= h >> 30
	h *= 0xbf58476d1ce4e5b9
	h ^= h >> 27
	h *= 0x94d049bb133111eb
	h ^= h >> 31
	return float64(h>>11) * (1.0 / (1 << 53))
}

func tsndFade(t float64) float64 {
	return t * t * t * (t*(t*6.0-15.0) + 10.0)
}

func tsndSmoothstep(edge0, edge1, x float64) float64 {
	if edge1 <= edge0 {
		if x < edge0 {
			return 0
		}
		return 1
	}
	t := tsndClamp01((x - edge0) / (edge1 - edge0))
	return t * t * (3.0 - 2.0*t)
}

func tsndMod(a, m int) int {
	r := a % m
	if r < 0 {
		r += m
	}
	return r
}

func tsndClamp01(v float64) float64 {
	if v < 0 {
		return 0
	}
	if v > 1 {
		return 1
	}
	return v
}

func tsndLerp(a, b, t float64) float64 {
	return a + (b-a)*t
}

func tsndLerpRGB(a, b [3]float64, t float64) [3]float64 {
	return [3]float64{
		a[0] + (b[0]-a[0])*t,
		a[1] + (b[1]-a[1])*t,
		a[2] + (b[2]-a[2])*t,
	}
}

func tsndScaleRGB(c [3]float64, s float64) [3]float64 {
	return [3]float64{
		tsndClamp01(c[0] * s),
		tsndClamp01(c[1] * s),
		tsndClamp01(c[2] * s),
	}
}

func tsndAddRGB(c [3]float64, d float64) [3]float64 {
	return [3]float64{
		tsndClamp01(c[0] + d),
		tsndClamp01(c[1] + d),
		tsndClamp01(c[2] + d),
	}
}

func tsndQuantizeU8(v float64) uint8 {
	return uint8(math.Round(tsndClamp01(v) * 255.0))
}

func tsndRound6(v float64) float64 {
	return math.Round(v*1e6) / 1e6
}
