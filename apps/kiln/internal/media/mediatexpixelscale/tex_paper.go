package mediatexpixelscale

import (
	"fmt"
	"image"
	"math"
	"os"
	"path/filepath"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediaexr"
)

// TexPaperMode names a procedural seamless paper and parchment synthesis mode.
type TexPaperMode string

const (
	TexPaperParchment TexPaperMode = "parchment"
	TexPaperCardboard TexPaperMode = "cardboard"
	TexPaperCrumpled  TexPaperMode = "crumpled"
	TexPaperWashi     TexPaperMode = "washi"
	TexPaperLedger    TexPaperMode = "ledger"
)

// TexPaperPreset names a curated paper and parchment color palette preset.
type TexPaperPreset string

const (
	TexPaperPresetAntique        TexPaperPreset = "antique"
	TexPaperPresetKraftBrown     TexPaperPreset = "kraft-brown"
	TexPaperPresetIvoryVellum    TexPaperPreset = "ivory-vellum"
	TexPaperPresetCharredScroll  TexPaperPreset = "charred-scroll"
	TexPaperPresetBlueprintPaper TexPaperPreset = "blueprint-paper"
	TexPaperPresetRiceWhite      TexPaperPreset = "rice-white"
)

const (
	DefaultTexPaperMode   = TexPaperParchment
	DefaultTexPaperPreset = TexPaperPresetAntique
	DefaultTexPaperWidth  = 512
	DefaultTexPaperHeight = 512
	MinTexPaperDim        = 32
	MaxTexPaperDim        = 4096
	DefaultTexPaperScale  = 6
	MinTexPaperScale      = 2
	MaxTexPaperScale      = 32
	DefaultTexPaperAging  = 0.35
	MinTexPaperAging      = 0.0
	MaxTexPaperAging      = 1.0
	DefaultTexPaperFibers = 0.3
	MinTexPaperFibers     = 0.0
	MaxTexPaperFibers     = 1.0
	DefaultTexPaperSeed   = int64(1)
)

const tpprTwoPi = 2.0 * math.Pi

// ListTexPaperModes returns all supported texpaper mode names in canonical order.
func ListTexPaperModes() []string {
	return []string{
		string(TexPaperParchment),
		string(TexPaperCardboard),
		string(TexPaperCrumpled),
		string(TexPaperWashi),
		string(TexPaperLedger),
	}
}

// ParseTexPaperMode validates and normalizes a texpaper mode name.
func ParseTexPaperMode(raw string) (TexPaperMode, error) {
	m := TexPaperMode(strings.ToLower(strings.TrimSpace(raw)))
	switch m {
	case TexPaperParchment, TexPaperCardboard, TexPaperCrumpled, TexPaperWashi, TexPaperLedger:
		return m, nil
	default:
		return "", fmt.Errorf("unknown gen tex paper mode %q (want %s)", raw, strings.Join(ListTexPaperModes(), ", "))
	}
}

// ListTexPaperPresets returns all supported texpaper preset names in canonical order.
func ListTexPaperPresets() []string {
	return []string{
		string(TexPaperPresetAntique),
		string(TexPaperPresetKraftBrown),
		string(TexPaperPresetIvoryVellum),
		string(TexPaperPresetCharredScroll),
		string(TexPaperPresetBlueprintPaper),
		string(TexPaperPresetRiceWhite),
	}
}

// ParseTexPaperPreset validates and normalizes a texpaper preset name.
func ParseTexPaperPreset(raw string) (TexPaperPreset, error) {
	p := TexPaperPreset(strings.ToLower(strings.TrimSpace(raw)))
	switch p {
	case TexPaperPresetAntique,
		TexPaperPresetKraftBrown,
		TexPaperPresetIvoryVellum,
		TexPaperPresetCharredScroll,
		TexPaperPresetBlueprintPaper,
		TexPaperPresetRiceWhite:
		return p, nil
	default:
		return "", fmt.Errorf("unknown gen tex paper preset %q (want %s)", raw, strings.Join(ListTexPaperPresets(), ", "))
	}
}

// TexPaperOptions configures GenerateTexPaper and GenerateTexPaperFile.
// Zero-value fields use defaults; set AgingSet or FibersSet to explicitly pass 0.
type TexPaperOptions struct {
	Width     int
	Height    int
	Mode      TexPaperMode
	Preset    TexPaperPreset
	Scale     int
	Aging     float64
	AgingSet  bool
	Fibers    float64
	FibersSet bool
	HeightMap bool
	Seed      int64
}

// DefaultTexPaperOptions returns TexPaperOptions populated with defaults.
func DefaultTexPaperOptions() TexPaperOptions {
	return TexPaperOptions{
		Width:     DefaultTexPaperWidth,
		Height:    DefaultTexPaperHeight,
		Mode:      DefaultTexPaperMode,
		Preset:    DefaultTexPaperPreset,
		Scale:     DefaultTexPaperScale,
		Aging:     DefaultTexPaperAging,
		AgingSet:  true,
		Fibers:    DefaultTexPaperFibers,
		FibersSet: true,
		Seed:      DefaultTexPaperSeed,
	}
}

// TexPaperReport summarizes a generated seamless procedural paper or parchment texture.
type TexPaperReport struct {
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

type tpprPalette struct {
	base  [3]float64
	light [3]float64
	dark  [3]float64
	stain [3]float64
	fiber [3]float64
	ink   [3]float64
}

type tpprParams struct {
	width     int
	height    int
	mode      TexPaperMode
	preset    TexPaperPreset
	palette   tpprPalette
	scale     int
	aging     float64
	fibers    float64
	heightMap bool
	seed      int64
}

type tpprVoronoiSample struct {
	f1     float64
	f2     float64
	edge   float64
	cellID float64
	dx     float64
	dy     float64
}

// GenerateTexPaper synthesizes a strictly 2D-periodic seamless tileable paper or parchment
// PBR albedo or grayscale height/bump texture.
func GenerateTexPaper(opts TexPaperOptions) (*image.NRGBA, TexPaperReport, error) {
	p, err := tpprResolve(opts)
	if err != nil {
		return nil, TexPaperReport{}, err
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
			case TexPaperCardboard:
				rgb, hVal = tpprEvalCardboard(u, v, p)
			case TexPaperCrumpled:
				rgb, hVal = tpprEvalCrumpled(u, v, p)
			case TexPaperWashi:
				rgb, hVal = tpprEvalWashi(u, v, p)
			case TexPaperLedger:
				rgb, hVal = tpprEvalLedger(u, v, p)
			default: // TexPaperParchment
				rgb, hVal = tpprEvalParchment(u, v, p)
			}

			hVal = tpprClamp01(hVal)
			o := rowOff + x*4
			if p.heightMap {
				g := tpprQuantizeU8(hVal)
				img.Pix[o+0] = g
				img.Pix[o+1] = g
				img.Pix[o+2] = g
				img.Pix[o+3] = 255
				lumSum += float64(g) / 255.0
			} else {
				r := tpprQuantizeU8(rgb[0])
				g := tpprQuantizeU8(rgb[1])
				b := tpprQuantizeU8(rgb[2])
				img.Pix[o+0] = r
				img.Pix[o+1] = g
				img.Pix[o+2] = b
				img.Pix[o+3] = 255
				lumSum += (0.2126*float64(r) + 0.7152*float64(g) + 0.0722*float64(b)) / 255.0
			}
		}
	}

	hDiff, vDiff := tpprSeamMAE(img)
	report := TexPaperReport{
		Width:            p.width,
		Height:           p.height,
		Mode:             string(p.mode),
		Preset:           string(p.preset),
		Scale:            p.scale,
		HeightMap:        p.heightMap,
		MeanLuminance:    tpprRound6(lumSum / float64(p.width*p.height)),
		SeamlessEdgeDiff: tpprRound6(0.5 * (hDiff + vDiff)),
	}
	return img, report, nil
}

// GenerateTexPaperFile generates a seamless paper or parchment texture and writes it atomically as PNG.
func GenerateTexPaperFile(outPath string, opts TexPaperOptions) (TexPaperReport, error) {
	if strings.TrimSpace(outPath) == "" {
		return TexPaperReport{}, fmt.Errorf("media: output path is required")
	}
	img, report, err := GenerateTexPaper(opts)
	if err != nil {
		return TexPaperReport{}, err
	}
	dir := filepath.Dir(outPath)
	if dir != "" && dir != "." {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return TexPaperReport{}, fmt.Errorf("media: create output directory %s: %w", dir, err)
		}
	}
	if err := mediaexr.WritePNG(outPath, img); err != nil {
		return TexPaperReport{}, err
	}
	report.Output = outPath
	return report, nil
}

func tpprResolve(opts TexPaperOptions) (tpprParams, error) {
	w := opts.Width
	if w == 0 {
		w = DefaultTexPaperWidth
	}
	if w < MinTexPaperDim || w > MaxTexPaperDim {
		return tpprParams{}, fmt.Errorf("media: width must be between %d and %d, got %d", MinTexPaperDim, MaxTexPaperDim, w)
	}

	h := opts.Height
	if h == 0 {
		h = DefaultTexPaperHeight
	}
	if h < MinTexPaperDim || h > MaxTexPaperDim {
		return tpprParams{}, fmt.Errorf("media: height must be between %d and %d, got %d", MinTexPaperDim, MaxTexPaperDim, h)
	}

	mode := opts.Mode
	if strings.TrimSpace(string(mode)) == "" {
		mode = DefaultTexPaperMode
	}
	mode, err := ParseTexPaperMode(string(mode))
	if err != nil {
		return tpprParams{}, fmt.Errorf("media: %w", err)
	}

	preset := opts.Preset
	if strings.TrimSpace(string(preset)) == "" {
		preset = DefaultTexPaperPreset
	}
	preset, err = ParseTexPaperPreset(string(preset))
	if err != nil {
		return tpprParams{}, fmt.Errorf("media: %w", err)
	}

	scale := opts.Scale
	if scale == 0 {
		scale = DefaultTexPaperScale
	}
	if scale < MinTexPaperScale || scale > MaxTexPaperScale {
		return tpprParams{}, fmt.Errorf("media: scale must be between %d and %d, got %d", MinTexPaperScale, MaxTexPaperScale, scale)
	}

	aging := opts.Aging
	if !opts.AgingSet && aging == 0 {
		aging = DefaultTexPaperAging
	}
	if math.IsNaN(aging) || math.IsInf(aging, 0) || aging < MinTexPaperAging || aging > MaxTexPaperAging {
		return tpprParams{}, fmt.Errorf("media: aging must be between %g and %g, got %v", MinTexPaperAging, MaxTexPaperAging, aging)
	}

	fibers := opts.Fibers
	if !opts.FibersSet && fibers == 0 {
		fibers = DefaultTexPaperFibers
	}
	if math.IsNaN(fibers) || math.IsInf(fibers, 0) || fibers < MinTexPaperFibers || fibers > MaxTexPaperFibers {
		return tpprParams{}, fmt.Errorf("media: fibers must be between %g and %g, got %v", MinTexPaperFibers, MaxTexPaperFibers, fibers)
	}

	seed := opts.Seed
	if seed == 0 {
		seed = DefaultTexPaperSeed
	}

	return tpprParams{
		width:     w,
		height:    h,
		mode:      mode,
		preset:    preset,
		palette:   tpprPresetPalette(preset),
		scale:     scale,
		aging:     aging,
		fibers:    fibers,
		heightMap: opts.HeightMap,
		seed:      seed,
	}, nil
}

func tpprPresetPalette(preset TexPaperPreset) tpprPalette {
	switch preset {
	case TexPaperPresetKraftBrown:
		return tpprPalette{
			base:  [3]float64{0.66, 0.51, 0.34},
			light: [3]float64{0.76, 0.62, 0.45},
			dark:  [3]float64{0.46, 0.33, 0.20},
			stain: [3]float64{0.36, 0.24, 0.13},
			fiber: [3]float64{0.83, 0.72, 0.56},
			ink:   [3]float64{0.28, 0.19, 0.11},
		}
	case TexPaperPresetIvoryVellum:
		return tpprPalette{
			base:  [3]float64{0.92, 0.89, 0.82},
			light: [3]float64{0.97, 0.95, 0.90},
			dark:  [3]float64{0.78, 0.73, 0.63},
			stain: [3]float64{0.71, 0.58, 0.41},
			fiber: [3]float64{0.98, 0.96, 0.91},
			ink:   [3]float64{0.40, 0.36, 0.32},
		}
	case TexPaperPresetCharredScroll:
		return tpprPalette{
			base:  [3]float64{0.48, 0.36, 0.25},
			light: [3]float64{0.62, 0.48, 0.34},
			dark:  [3]float64{0.22, 0.15, 0.10},
			stain: [3]float64{0.14, 0.08, 0.05},
			fiber: [3]float64{0.70, 0.57, 0.42},
			ink:   [3]float64{0.16, 0.11, 0.07},
		}
	case TexPaperPresetBlueprintPaper:
		return tpprPalette{
			base:  [3]float64{0.14, 0.30, 0.49},
			light: [3]float64{0.23, 0.43, 0.66},
			dark:  [3]float64{0.08, 0.18, 0.32},
			stain: [3]float64{0.10, 0.22, 0.36},
			fiber: [3]float64{0.48, 0.67, 0.84},
			ink:   [3]float64{0.80, 0.90, 0.98},
		}
	case TexPaperPresetRiceWhite:
		return tpprPalette{
			base:  [3]float64{0.94, 0.93, 0.89},
			light: [3]float64{0.98, 0.97, 0.95},
			dark:  [3]float64{0.82, 0.79, 0.74},
			stain: [3]float64{0.76, 0.69, 0.58},
			fiber: [3]float64{1.00, 0.99, 0.97},
			ink:   [3]float64{0.42, 0.40, 0.38},
		}
	default: // TexPaperPresetAntique
		return tpprPalette{
			base:  [3]float64{0.86, 0.79, 0.65},
			light: [3]float64{0.93, 0.88, 0.76},
			dark:  [3]float64{0.68, 0.57, 0.41},
			stain: [3]float64{0.55, 0.36, 0.19},
			fiber: [3]float64{0.79, 0.69, 0.53},
			ink:   [3]float64{0.37, 0.27, 0.18},
		}
	}
}

// tpprEvalParchment synthesizes antique medieval vellum/parchment with organic warm foxing
// spots, water-stain blotches with tide lines, fine linen fiber grain, and soft tea-staining.
func tpprEvalParchment(u, v float64, p tpprParams) ([3]float64, float64) {
	// Broad organic vellum undulation and tea-staining.
	broadFreq := tpprMaxInt(2, p.scale/2)
	undul := tpprFBM(u, v, broadFreq, broadFreq, 3, p.seed+101)

	// Fine laid-paper / linen-pulp micro-grain.
	grainFreq := tpprClampInt(p.scale*6, 12, 128)
	grain := tpprFBM(u, v, grainFreq, grainFreq, 2, p.seed+211)
	laidLine := 0.5 + 0.5*math.Sin(tpprTwoPi*float64(tpprClampInt(p.scale*8, 16, 128))*v)

	// Visible linen paper fibers.
	fiberMask := 0.0
	if p.fibers > 0 {
		fiberCells := tpprClampInt(p.scale*2, 4, 36)
		fiberMask = tpprFiberField(u, v, fiberCells, 0.30+0.65*p.fibers, 0.08, p.seed+307) * p.fibers
	}

	// Aging: soft tea blotches, water-stain rings, and foxing spots.
	teaStain, waterRing, foxing := tpprAgingLayers(u, v, p.scale, p.aging, p.seed+409)

	col := tpprLerpRGB(p.palette.dark, p.palette.light, 0.35+0.45*undul)
	col = tpprLerpRGB(col, p.palette.base, 0.35)
	col = tpprAddRGB(col, (grain-0.5)*0.07+(laidLine-0.5)*0.018)

	// Blend aging effects.
	if p.aging > 0 {
		col = tpprLerpRGB(col, p.palette.stain, teaStain*0.42*p.aging)
		col = tpprLerpRGB(col, p.palette.stain, waterRing*0.58*p.aging)
		col = tpprLerpRGB(col, p.palette.stain, foxing*0.65*p.aging)
	}

	// Blend fine paper fibers.
	col = tpprLerpRGB(col, p.palette.fiber, tpprClamp01(fiberMask*0.45))

	// Heightmap: broad sheet relief + fine pulp tooth + fibers + subtle water-ring buckling.
	h := 0.42 + 0.26*undul + 0.14*(grain-0.5) + 0.03*(laidLine-0.5)
	h += 0.22 * fiberMask
	h += 0.12 * waterRing * p.aging
	h -= 0.08 * foxing * p.aging
	return col, tpprClamp01(h)
}

// tpprEvalCardboard synthesizes brown kraft shipping-box cardboard with parallel corrugation
// flutes, recycled wood-pulp flecks, and directional fiber streaks.
func tpprEvalCardboard(u, v float64, p tpprParams) ([3]float64, float64) {
	// Subtle periodic warp keeps parallel flutes organic without breaking seamless wrap.
	warpFreq := tpprMaxInt(2, p.scale/2)
	warp := (tpprFBM(u, v, warpFreq, warpFreq, 2, p.seed+503) - 0.5) * 0.18

	// Parallel corrugation flutes along U (integer flute count guarantees exact periodicity).
	fluteCount := tpprClampInt(p.scale*3, 6, 96)
	flutePhase := tpprTwoPi*float64(fluteCount)*u + warp
	flute := 0.5 + 0.5*math.Sin(flutePhase)
	fluteArch := math.Pow(flute, 0.75)

	// Directional kraft paper pulp streaks aligned with machine direction (V).
	streakU := tpprClampInt(p.scale*8, 16, 128)
	streakV := tpprClampInt(p.scale*2, 4, 32)
	streaks := tpprFBM(u, v, streakU, streakV, 3, p.seed+613)

	// Fine kraft surface roughness.
	pulpFreq := tpprClampInt(p.scale*10, 20, 128)
	pulp := tpprPeriodicValueNoise(u, v, pulpFreq, pulpFreq, p.seed+701)

	// Recycled wood-pulp flecks (small dark & pale inclusions).
	fleckFreq := tpprClampInt(p.scale*6, 12, 96)
	fv := tpprVoronoi(u, v, fleckFreq, fleckFreq, p.seed+809)
	darkFleck := 0.0
	lightFleck := 0.0
	if fv.cellID < 0.22 {
		darkFleck = 1.0 - tpprSmoothstep(0.08, 0.24, fv.f1)
	} else if fv.cellID > 0.84 {
		lightFleck = 1.0 - tpprSmoothstep(0.08, 0.22, fv.f1)
	}

	// Visible coarse kraft fibers.
	fiberMask := 0.0
	if p.fibers > 0 {
		fiberCells := tpprClampInt(p.scale*3, 6, 42)
		fiberMask = tpprFiberField(u, v, fiberCells, 0.35+0.60*p.fibers, 0.10, p.seed+919) * p.fibers
	}

	// Aging scuff / moisture darkening.
	teaStain, waterRing, foxing := tpprAgingLayers(u, v, p.scale, p.aging, p.seed+1013)

	// Base kraft tone shaded by corrugation flutes.
	col := tpprLerpRGB(p.palette.dark, p.palette.light, 0.22+0.56*fluteArch)
	col = tpprLerpRGB(col, p.palette.base, 0.30)
	col = tpprAddRGB(col, (streaks-0.5)*0.11+(pulp-0.5)*0.06)

	// Recycled pulp flecks and kraft fibers.
	col = tpprLerpRGB(col, p.palette.dark, darkFleck*0.55)
	col = tpprLerpRGB(col, p.palette.fiber, lightFleck*0.42)
	col = tpprLerpRGB(col, p.palette.fiber, tpprClamp01(fiberMask*0.38))

	if p.aging > 0 {
		col = tpprLerpRGB(col, p.palette.stain, (teaStain*0.35+waterRing*0.45+foxing*0.30)*p.aging)
	}

	// Crisp corrugation flute height + fiber & pulp relief.
	h := 0.20 + 0.56*fluteArch + 0.12*(streaks-0.5) + 0.06*(pulp-0.5)
	h += 0.18 * fiberMask
	h += 0.07 * lightFleck
	h -= 0.06 * darkFleck
	return col, tpprClamp01(h)
}

// tpprEvalCrumpled synthesizes sharp polygonal Voronoi paper-fold creases and wrinkled ridges.
func tpprEvalCrumpled(u, v float64, p tpprParams) ([3]float64, float64) {
	// Primary large paper-fold facets.
	v1 := tpprVoronoi(u, v, p.scale, p.scale, p.seed+1103)
	// Secondary medium wrinkle creases.
	v2 := tpprVoronoi(u, v, tpprClampInt(p.scale*2, 4, 64), tpprClampInt(p.scale*2, 4, 64), p.seed+1217)
	// Tertiary micro-crinkles.
	v3 := tpprVoronoi(u, v, tpprClampInt(p.scale*4, 8, 96), tpprClampInt(p.scale*4, 8, 96), p.seed+1301)

	// Sharp crease ridges along Voronoi cell edges (where f2 - f1 approaches 0).
	ridge1 := 1.0 - tpprSmoothstep(0.0, 0.16, v1.edge)
	ridge2 := 1.0 - tpprSmoothstep(0.0, 0.18, v2.edge)
	ridge3 := 1.0 - tpprSmoothstep(0.0, 0.22, v3.edge)

	// Tent-like elevation per facet: peaks along ridges or centers based on cell parity.
	facetTiltAngle := v1.cellID * tpprTwoPi
	tilt := math.Cos(facetTiltAngle)*v1.dx + math.Sin(facetTiltAngle)*v1.dy
	facetShade := tpprClamp01(0.5 + 0.45*tilt + 0.22*(v1.cellID-0.5))

	// Height rises sharply into folded creases with faceted slopes between them.
	h1 := tpprClamp01(0.28 + 0.46*(1.0-tpprClamp01(v1.f1*1.15)) + 0.26*ridge1)
	h2 := tpprClamp01(0.35 + 0.45*ridge2)
	h := 0.62*h1 + 0.26*h2 + 0.12*ridge3 + 0.08*tilt

	// Fine paper tooth and fiber texture.
	toothFreq := tpprClampInt(p.scale*6, 12, 128)
	tooth := tpprPeriodicValueNoise(u, v, toothFreq, toothFreq, p.seed+1423)
	fiberMask := 0.0
	if p.fibers > 0 {
		fiberCells := tpprClampInt(p.scale*2, 4, 36)
		fiberMask = tpprFiberField(u, v, fiberCells, 0.28+0.62*p.fibers, 0.08, p.seed+1511) * p.fibers
	}

	// Faceted directional lighting + bright/dark fold crease contrast.
	col := tpprLerpRGB(p.palette.dark, p.palette.light, 0.20+0.68*facetShade)
	col = tpprLerpRGB(col, p.palette.light, ridge1*0.32+ridge2*0.18)
	// Crisp dark valley shadow right beside major creases.
	valley := tpprSmoothstep(0.04, 0.16, v1.edge) * (1.0 - tpprSmoothstep(0.16, 0.34, v1.edge))
	col = tpprLerpRGB(col, p.palette.dark, valley*0.30)
	col = tpprAddRGB(col, (tooth-0.5)*0.05)
	col = tpprLerpRGB(col, p.palette.fiber, tpprClamp01(fiberMask*0.35))

	// Aging concentrates wear and dust along sharp folds plus organic foxing.
	if p.aging > 0 {
		teaStain, _, foxing := tpprAgingLayers(u, v, p.scale, p.aging, p.seed+1607)
		creaseWear := tpprClamp01(ridge1*0.65 + ridge2*0.35)
		col = tpprLerpRGB(col, p.palette.stain, (creaseWear*0.38+teaStain*0.28+foxing*0.42)*p.aging)
	}

	h = tpprClamp01(h + 0.05*(tooth-0.5) + 0.14*fiberMask)
	return col, h
}

// tpprEvalWashi synthesizes traditional handmade Japanese mulberry paper studded with pale
// interlocking organic long fibers and soft cloud-like pulp density variations.
func tpprEvalWashi(u, v float64, p tpprParams) ([3]float64, float64) {
	// Soft handmade deckle pulp cloudiness.
	cloudFreq := tpprMaxInt(2, p.scale/2)
	cloud := tpprFBM(u, v, cloudFreq, cloudFreq, 3, p.seed+1709)

	// Fine handmade pulp grain.
	grainFreq := tpprClampInt(p.scale*5, 12, 128)
	grain := tpprFBM(u, v, grainFreq, grainFreq, 2, p.seed+1811)

	// Effective fiber density: washi always carries signature mulberry strands, scaled by p.fibers.
	fiberGain := 0.25 + 0.75*p.fibers

	// Layer 1: long organic curved mulberry strands (signature washi look).
	longCells := tpprClampInt(p.scale, 2, 24)
	longFibers := tpprCurvedMulberryFibers(u, v, longCells, 0.45+0.50*p.fibers, p.seed+1907) * fiberGain

	// Layer 2: medium interlocking pale fibers at higher frequency.
	medCells := tpprClampInt(p.scale*2, 4, 40)
	medFibers := tpprFiberField(u, v, medCells, 0.45+0.50*p.fibers, 0.075, p.seed+2011) * fiberGain

	// Layer 3: fine dense pulp threads.
	fineCells := tpprClampInt(p.scale*4, 8, 56)
	fineFibers := tpprFiberField(u, v, fineCells, 0.40+0.55*p.fibers, 0.09, p.seed+2113) * p.fibers

	totalFibers := tpprClamp01(longFibers*0.95 + medFibers*0.55 + fineFibers*0.35)

	// Base luminous mulberry sheet.
	col := tpprLerpRGB(p.palette.dark, p.palette.light, 0.42+0.42*cloud)
	col = tpprLerpRGB(col, p.palette.base, 0.35)
	col = tpprAddRGB(col, (grain-0.5)*0.05)

	// Aging adds warm tea mottling and subtle foxing.
	if p.aging > 0 {
		teaStain, waterRing, foxing := tpprAgingLayers(u, v, p.scale, p.aging, p.seed+2203)
		col = tpprLerpRGB(col, p.palette.stain, (teaStain*0.36+waterRing*0.32+foxing*0.48)*p.aging)
	}

	// Pale interlocking mulberry strands stand out brightly over the sheet.
	col = tpprLerpRGB(col, p.palette.fiber, tpprClamp01(longFibers*0.82+medFibers*0.42+fineFibers*0.25))

	// Heightmap: soft pulp thickness + crisp raised mulberry fibers.
	h := 0.34 + 0.22*cloud + 0.08*(grain-0.5) + 0.48*totalFibers
	return col, tpprClamp01(h)
}

// tpprEvalLedger synthesizes vintage ruled notebook and antique map grid paper with subtle
// faded ink lines, sheet grain, and foxed paper fibers.
func tpprEvalLedger(u, v float64, p tpprParams) ([3]float64, float64) {
	// Base paper sheet with subtle fiber grain and aging.
	broadFreq := tpprMaxInt(2, p.scale/2)
	undul := tpprFBM(u, v, broadFreq, broadFreq, 3, p.seed+2309)

	grainFreq := tpprClampInt(p.scale*6, 12, 128)
	grain := tpprFBM(u, v, grainFreq, grainFreq, 2, p.seed+2411)

	fiberMask := 0.0
	if p.fibers > 0 {
		fiberCells := tpprClampInt(p.scale*2, 4, 36)
		fiberMask = tpprFiberField(u, v, fiberCells, 0.28+0.60*p.fibers, 0.08, p.seed+2503) * p.fibers
	}

	teaStain, waterRing, foxing := tpprAgingLayers(u, v, p.scale, p.aging, p.seed+2609)

	// Integer-periodic ruled horizontal lines and vertical grid columns.
	rowFreq := tpprClampInt(p.scale*2, 4, 64)
	colFreq := tpprClampInt(p.scale, 2, 32)

	// Slight organic paper wobble on ink lines so they feel hand-printed / aged.
	wobble := (tpprPeriodicValueNoise(u, v, tpprClampInt(p.scale*4, 8, 64), tpprClampInt(p.scale*4, 8, 64), p.seed+2711) - 0.5) * 0.025

	rowPos := v*float64(rowFreq) + wobble
	rowFrac := rowPos - math.Floor(rowPos)
	rowDist := math.Min(rowFrac, 1.0-rowFrac)
	hLine := 1.0 - tpprSmoothstep(0.012, 0.042, rowDist)

	colPos := u*float64(colFreq) + wobble
	colFrac := colPos - math.Floor(colPos)
	colDist := math.Min(colFrac, 1.0-colFrac)
	vLine := 1.0 - tpprSmoothstep(0.010, 0.036, colDist)

	// Accentuate every major column/row intersection slightly like antique ledger rulings.
	inkBreak := tpprFBM(u, v, tpprClampInt(p.scale*5, 10, 96), tpprClampInt(p.scale*5, 10, 96), 2, p.seed+2801)
	inkFade := tpprClamp01(0.88 - p.aging*0.42*(1.0-inkBreak))
	inkMask := tpprClamp01(math.Max(hLine*0.85, vLine*0.58)) * inkFade

	col := tpprLerpRGB(p.palette.dark, p.palette.light, 0.40+0.42*undul)
	col = tpprLerpRGB(col, p.palette.base, 0.35)
	col = tpprAddRGB(col, (grain-0.5)*0.06)

	// Apply ruled/grid ink lines before aging stains so stains naturally overlap old ink.
	col = tpprLerpRGB(col, p.palette.ink, inkMask*0.72)

	if p.aging > 0 {
		col = tpprLerpRGB(col, p.palette.stain, teaStain*0.38*p.aging)
		col = tpprLerpRGB(col, p.palette.stain, waterRing*0.50*p.aging)
		col = tpprLerpRGB(col, p.palette.stain, foxing*0.58*p.aging)
	}

	col = tpprLerpRGB(col, p.palette.fiber, tpprClamp01(fiberMask*0.35))

	// Heightmap: paper grain + fibers + subtle pressed-ink line deboss.
	h := 0.46 + 0.20*undul + 0.14*(grain-0.5) + 0.22*fiberMask - 0.14*inkMask
	return col, tpprClamp01(h)
}

// tpprAgingLayers computes strictly periodic tea-staining, water-stain rings, and foxing spots.
func tpprAgingLayers(u, v float64, scale int, aging float64, seed int64) (teaStain, waterRing, foxing float64) {
	if aging <= 0 {
		return 0, 0, 0
	}
	lowFreq := tpprMaxInt(2, scale/2)
	teaRaw := tpprFBM(u, v, lowFreq, lowFreq, 3, seed+17)
	teaStain = tpprSmoothstep(0.42, 0.80, teaRaw)

	// Water-stain blotch with a slightly darker dried tide-line perimeter.
	stainFreq := tpprMaxInt(2, (scale+1)/2)
	wNoise := tpprFBM(u, v, stainFreq, stainFreq, 3, seed+53)
	ringBand := 1.0 - math.Abs(wNoise-0.64)/0.075
	waterRing = tpprClamp01(ringBand) * tpprSmoothstep(0.48, 0.62, wNoise)

	// Organic foxing speckles (rust-brown aged spots distributed via periodic Voronoi).
	foxFreq := tpprClampInt(scale*3, 6, 72)
	fv := tpprVoronoi(u, v, foxFreq, foxFreq, seed+97)
	spotThreshold := 0.16 + 0.34*aging
	if fv.cellID < spotThreshold {
		// Vary spot radius per cell for natural irregularity.
		rad := 0.10 + 0.22*tpprFrac(fv.cellID*13.37)
		foxing = 1.0 - tpprSmoothstep(rad*0.35, rad, fv.f1)
	}
	return teaStain, waterRing, foxing
}

// tpprFiberField evaluates strictly periodic interlocking straight paper fiber strands
// over a toroidal cell grid.
func tpprFiberField(u, v float64, cells int, density, halfThick float64, seed int64) float64 {
	fx := u * float64(cells)
	fy := v * float64(cells)
	ix := int(math.Floor(fx))
	iy := int(math.Floor(fy))
	lx := fx - float64(ix)
	ly := fy - float64(iy)

	best := 0.0
	for dy := -1; dy <= 1; dy++ {
		cy := tpprMod(iy+dy, cells)
		for dx := -1; dx <= 1; dx++ {
			cx := tpprMod(ix+dx, cells)
			if tpprHash2F(cx, cy, seed+11) > density {
				continue
			}
			ox := float64(dx) + 0.15 + 0.70*tpprHash2F(cx, cy, seed+23)
			oy := float64(dy) + 0.15 + 0.70*tpprHash2F(cx, cy, seed+41)
			angle := tpprHash2F(cx, cy, seed+67) * tpprTwoPi
			halfLen := 0.35 + 0.45*tpprHash2F(cx, cy, seed+89)

			dirX := math.Cos(angle)
			dirY := math.Sin(angle)
			px := lx - ox
			py := ly - oy

			proj := px*dirX + py*dirY
			if proj < -halfLen {
				proj = -halfLen
			} else if proj > halfLen {
				proj = halfLen
			}
			rx := px - proj*dirX
			ry := py - proj*dirY
			dist := math.Hypot(rx, ry)

			if dist < halfThick {
				// Taper smoothly toward strand tips.
				tipT := 1.0 - math.Abs(proj)/halfLen
				tipFade := tpprSmoothstep(0.0, 0.25, tipT)
				profile := (1.0 - tpprSmoothstep(0.0, halfThick, dist)) * tipFade
				if profile > best {
					best = profile
				}
			}
		}
	}
	return best
}

// tpprCurvedMulberryFibers evaluates long, gently curving periodic mulberry strands for washi paper.
func tpprCurvedMulberryFibers(u, v float64, cells int, density float64, seed int64) float64 {
	fx := u * float64(cells)
	fy := v * float64(cells)
	ix := int(math.Floor(fx))
	iy := int(math.Floor(fy))
	lx := fx - float64(ix)
	ly := fy - float64(iy)

	best := 0.0
	for dy := -1; dy <= 1; dy++ {
		cy := tpprMod(iy+dy, cells)
		for dx := -1; dx <= 1; dx++ {
			cx := tpprMod(ix+dx, cells)
			if tpprHash2F(cx, cy, seed+13) > density {
				continue
			}
			ox := float64(dx) + 0.20 + 0.60*tpprHash2F(cx, cy, seed+29)
			oy := float64(dy) + 0.20 + 0.60*tpprHash2F(cx, cy, seed+47)
			angle := tpprHash2F(cx, cy, seed+71) * tpprTwoPi
			halfLen := 0.55 + 0.35*tpprHash2F(cx, cy, seed+97)
			bend := (tpprHash2F(cx, cy, seed+131) - 0.5) * 0.42
			thick := 0.038 + 0.032*tpprHash2F(cx, cy, seed+157)

			cosA := math.Cos(angle)
			sinA := math.Sin(angle)
			px := lx - ox
			py := ly - oy

			// Transform into fiber-local coordinates (along, perp).
			along := px*cosA + py*sinA
			perp := -px*sinA + py*cosA

			if along < -halfLen || along > halfLen {
				continue
			}
			normAlong := along / halfLen
			// Quadratic arc curve along the strand.
			curveY := bend * (normAlong*normAlong - 0.35)
			dist := math.Abs(perp - curveY)
			if dist < thick {
				tipFade := tpprSmoothstep(0.0, 0.22, 1.0-math.Abs(normAlong))
				profile := (1.0 - tpprSmoothstep(0.0, thick, dist)) * tipFade
				if profile > best {
					best = profile
				}
			}
		}
	}
	return best
}

// tpprFBM evaluates strictly periodic multi-octave gradient noise in [0, 1].
func tpprFBM(u, v float64, px, py, octaves int, seed int64) float64 {
	sum := 0.0
	amp := 0.5
	norm := 0.0
	fx, fy := px, py
	for i := range octaves {
		sum += amp * tpprPeriodicGradNoise(u, v, fx, fy, seed+int64(i)*1009)
		norm += amp
		amp *= 0.5
		fx *= 2
		fy *= 2
	}
	if norm == 0 {
		return 0.5
	}
	return tpprClamp01(sum / norm)
}

// tpprPeriodicGradNoise evaluates strictly periodic 2D Perlin gradient noise normalized to [0, 1].
func tpprPeriodicGradNoise(u, v float64, px, py int, seed int64) float64 {
	x := u * float64(px)
	y := v * float64(py)
	ix := int(math.Floor(x))
	iy := int(math.Floor(y))
	tx := x - float64(ix)
	ty := y - float64(iy)

	ix0 := tpprMod(ix, px)
	ix1 := tpprMod(ix+1, px)
	iy0 := tpprMod(iy, py)
	iy1 := tpprMod(iy+1, py)

	n00 := tpprGradDot(ix0, iy0, tx, ty, seed)
	n10 := tpprGradDot(ix1, iy0, tx-1.0, ty, seed)
	n01 := tpprGradDot(ix0, iy1, tx, ty-1.0, seed)
	n11 := tpprGradDot(ix1, iy1, tx-1.0, ty-1.0, seed)

	sx := tpprFade(tx)
	sy := tpprFade(ty)

	nx0 := tpprLerp(n00, n10, sx)
	nx1 := tpprLerp(n01, n11, sx)
	return tpprClamp01(0.5 + 0.7071*tpprLerp(nx0, nx1, sy))
}

// tpprPeriodicValueNoise evaluates strictly periodic 2D value noise in [0, 1].
func tpprPeriodicValueNoise(u, v float64, px, py int, seed int64) float64 {
	x := u * float64(px)
	y := v * float64(py)
	ix := int(math.Floor(x))
	iy := int(math.Floor(y))
	tx := x - float64(ix)
	ty := y - float64(iy)

	ix0 := tpprMod(ix, px)
	ix1 := tpprMod(ix+1, px)
	iy0 := tpprMod(iy, py)
	iy1 := tpprMod(iy+1, py)

	v00 := tpprHash2F(ix0, iy0, seed)
	v10 := tpprHash2F(ix1, iy0, seed)
	v01 := tpprHash2F(ix0, iy1, seed)
	v11 := tpprHash2F(ix1, iy1, seed)

	sx := tpprFade(tx)
	sy := tpprFade(ty)

	nx0 := tpprLerp(v00, v10, sx)
	nx1 := tpprLerp(v01, v11, sx)
	return tpprClamp01(tpprLerp(nx0, nx1, sy))
}

func tpprGradDot(ix, iy int, dx, dy float64, seed int64) float64 {
	angle := tpprHash2F(ix, iy, seed) * tpprTwoPi
	return math.Cos(angle)*dx + math.Sin(angle)*dy
}

// tpprVoronoi evaluates strictly periodic 2D Voronoi F1, F2, edge distance (F2-F1),
// winning cell ID, and offset vector from the winning seed point.
func tpprVoronoi(u, v float64, px, py int, seed int64) tpprVoronoiSample {
	fx := u * float64(px)
	fy := v * float64(py)
	ix := int(math.Floor(fx))
	iy := int(math.Floor(fy))
	lx := fx - float64(ix)
	ly := fy - float64(iy)

	d1 := math.Inf(1)
	d2 := math.Inf(1)
	cellID := 0.0
	bestDX := 0.0
	bestDY := 0.0

	for dy := -1; dy <= 1; dy++ {
		cy := tpprMod(iy+dy, py)
		for dx := -1; dx <= 1; dx++ {
			cx := tpprMod(ix+dx, px)
			ox := 0.12 + 0.76*tpprHash2F(cx, cy, seed+13)
			oy := 0.12 + 0.76*tpprHash2F(cx, cy, seed+41)
			rx := float64(dx) + ox - lx
			ry := float64(dy) + oy - ly
			dist := math.Hypot(rx, ry)
			if dist < d1 {
				d2 = d1
				d1 = dist
				cellID = tpprHash2F(cx, cy, seed+89)
				bestDX = rx
				bestDY = ry
			} else if dist < d2 {
				d2 = dist
			}
		}
	}
	return tpprVoronoiSample{
		f1:     d1,
		f2:     d2,
		edge:   d2 - d1,
		cellID: cellID,
		dx:     bestDX,
		dy:     bestDY,
	}
}

// tpprSeamMAE measures normalized RGB channel mean absolute error across horizontal (x=0 vs x=W-1)
// and vertical (y=0 vs y=H-1) tile wrap borders.
func tpprSeamMAE(img *image.NRGBA) (horizMAE, vertMAE float64) {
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

// tpprHash2F returns a deterministic pseudo-random float64 in [0, 1) from (x, y, seed).
func tpprHash2F(x, y int, seed int64) float64 {
	h := uint64(0x9e3779b185ebca87) ^ uint64(seed)*0x9e3779b97f4a7c15 ^ uint64(int64(x))*0xbf58476d1ce4e5b9 ^ uint64(int64(y))*0x94d049bb133111eb
	h ^= h >> 30
	h *= 0xbf58476d1ce4e5b9
	h ^= h >> 27
	h *= 0x94d049bb133111eb
	h ^= h >> 31
	return float64(h>>11) * (1.0 / (1 << 53))
}

func tpprFade(t float64) float64 {
	return t * t * t * (t*(t*6.0-15.0) + 10.0)
}

func tpprSmoothstep(edge0, edge1, x float64) float64 {
	if edge1 <= edge0 {
		if x < edge0 {
			return 0
		}
		return 1
	}
	t := tpprClamp01((x - edge0) / (edge1 - edge0))
	return t * t * (3.0 - 2.0*t)
}

func tpprFrac(v float64) float64 {
	return v - math.Floor(v)
}

func tpprMod(a, m int) int {
	r := a % m
	if r < 0 {
		r += m
	}
	return r
}

func tpprMaxInt(a, b int) int {
	if a > b {
		return a
	}
	return b
}

func tpprClampInt(v, lo, hi int) int {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

func tpprClamp01(v float64) float64 {
	if v < 0 {
		return 0
	}
	if v > 1 {
		return 1
	}
	return v
}

func tpprLerp(a, b, t float64) float64 {
	return a + (b-a)*t
}

func tpprLerpRGB(a, b [3]float64, t float64) [3]float64 {
	return [3]float64{
		a[0] + (b[0]-a[0])*t,
		a[1] + (b[1]-a[1])*t,
		a[2] + (b[2]-a[2])*t,
	}
}

func tpprAddRGB(c [3]float64, d float64) [3]float64 {
	return [3]float64{
		tpprClamp01(c[0] + d),
		tpprClamp01(c[1] + d),
		tpprClamp01(c[2] + d),
	}
}

func tpprQuantizeU8(v float64) uint8 {
	return uint8(math.Round(tpprClamp01(v) * 255.0))
}

func tpprRound6(v float64) float64 {
	return math.Round(v*1e6) / 1e6
}
