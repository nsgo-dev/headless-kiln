package mediaexr

import (
	"fmt"
	"image"
	"math"
	"os"
	"path/filepath"
	"strings"
)

// TexCobblePattern names the stone paving or masonry layout synthesized by GenerateTexCobble.
type TexCobblePattern string

const (
	TexCobblePatternCobble    TexCobblePattern = "cobble"
	TexCobblePatternFlagstone TexCobblePattern = "flagstone"
	TexCobblePatternSett      TexCobblePattern = "sett"
	TexCobblePatternAshlar    TexCobblePattern = "ashlar"
)

// TexCobblePreset names a curated paving and masonry stone color palette.
type TexCobblePreset string

const (
	TexCobblePresetGranite         TexCobblePreset = "granite"
	TexCobblePresetSandstone       TexCobblePreset = "sandstone"
	TexCobblePresetMossyRuin       TexCobblePreset = "mossy-ruin"
	TexCobblePresetBasaltWet       TexCobblePreset = "basalt-wet"
	TexCobblePresetDungeonSlate    TexCobblePreset = "dungeon-slate"
	TexCobblePresetRomanTravertine TexCobblePreset = "roman-travertine"
)

const (
	DefaultTexCobbleWidth     = 512
	DefaultTexCobbleHeight    = 512
	MinTexCobbleDim           = 16
	MaxTexCobbleDim           = 4096
	DefaultTexCobblePattern   = TexCobblePatternCobble
	DefaultTexCobblePreset    = TexCobblePresetGranite
	DefaultTexCobbleScale     = 6
	MinTexCobbleScale         = 2
	MaxTexCobbleScale         = 32
	DefaultTexCobbleMortar    = 0.12
	MinTexCobbleMortar        = 0.02
	MaxTexCobbleMortar        = 0.40
	DefaultTexCobbleMoss      = 0.0
	DefaultTexCobbleMossyRuin = 0.55
	MinTexCobbleMoss          = 0.0
	MaxTexCobbleMoss          = 1.0
	DefaultTexCobbleSeed      = int64(1)
)

// ListTexCobblePatterns returns all supported cobblestone and masonry patterns in canonical order.
func ListTexCobblePatterns() []string {
	return []string{
		string(TexCobblePatternCobble),
		string(TexCobblePatternFlagstone),
		string(TexCobblePatternSett),
		string(TexCobblePatternAshlar),
	}
}

// ParseTexCobblePattern validates and normalizes a cobblestone pattern name.
func ParseTexCobblePattern(raw string) (TexCobblePattern, error) {
	p := TexCobblePattern(strings.ToLower(strings.TrimSpace(raw)))
	switch p {
	case TexCobblePatternCobble, TexCobblePatternFlagstone, TexCobblePatternSett, TexCobblePatternAshlar:
		return p, nil
	default:
		return "", fmt.Errorf("unknown gen tex cobble pattern %q (want %s)", raw, strings.Join(ListTexCobblePatterns(), ", "))
	}
}

// ListTexCobblePresets returns all supported cobblestone color presets in canonical order.
func ListTexCobblePresets() []string {
	return []string{
		string(TexCobblePresetGranite),
		string(TexCobblePresetSandstone),
		string(TexCobblePresetMossyRuin),
		string(TexCobblePresetBasaltWet),
		string(TexCobblePresetDungeonSlate),
		string(TexCobblePresetRomanTravertine),
	}
}

// ParseTexCobblePreset validates and normalizes a cobblestone preset name.
func ParseTexCobblePreset(raw string) (TexCobblePreset, error) {
	p := TexCobblePreset(strings.ToLower(strings.TrimSpace(raw)))
	switch p {
	case TexCobblePresetGranite,
		TexCobblePresetSandstone,
		TexCobblePresetMossyRuin,
		TexCobblePresetBasaltWet,
		TexCobblePresetDungeonSlate,
		TexCobblePresetRomanTravertine:
		return p, nil
	default:
		return "", fmt.Errorf("unknown gen tex cobble preset %q (want %s)", raw, strings.Join(ListTexCobblePresets(), ", "))
	}
}

// TexCobbleOptions configures GenerateTexCobble and GenerateTexCobbleFile.
// Zero-value fields use defaults; set MossSet to explicitly pass Moss=0 on presets like mossy-ruin.
type TexCobbleOptions struct {
	Width     int
	Height    int
	Pattern   TexCobblePattern
	Preset    TexCobblePreset
	Scale     int
	Mortar    float64
	Moss      float64
	MossSet   bool
	HeightMap bool
	Seed      int64
}

// DefaultTexCobbleOptions returns TexCobbleOptions populated with defaults.
func DefaultTexCobbleOptions() TexCobbleOptions {
	return TexCobbleOptions{
		Width:     DefaultTexCobbleWidth,
		Height:    DefaultTexCobbleHeight,
		Pattern:   DefaultTexCobblePattern,
		Preset:    DefaultTexCobblePreset,
		Scale:     DefaultTexCobbleScale,
		Mortar:    DefaultTexCobbleMortar,
		Moss:      DefaultTexCobbleMoss,
		MossSet:   false,
		HeightMap: false,
		Seed:      DefaultTexCobbleSeed,
	}
}

// TexCobbleReport summarizes a generated procedural cobblestone or masonry texture.
type TexCobbleReport struct {
	Output           string  `json:"output,omitempty"`
	Width            int     `json:"width"`
	Height           int     `json:"height"`
	Pattern          string  `json:"pattern"`
	Preset           string  `json:"preset"`
	Scale            int     `json:"scale"`
	MortarFraction   float64 `json:"mortarFraction"`
	HeightMap        bool    `json:"heightMap"`
	MeanLuminance    float64 `json:"meanLuminance"`
	SeamlessEdgeDiff float64 `json:"seamlessEdgeDiff"`
}

type tcblRGB [3]float64

type tcblPalette struct {
	stoneBase  tcblRGB
	stoneWarm  tcblRGB
	stoneCool  tcblRGB
	stoneDark  tcblRGB
	stoneLight tcblRGB
	mortarBase tcblRGB
	mortarDark tcblRGB
	mossBase   tcblRGB
	mossBright tcblRGB
	wetGloss   float64
}

type tcblParams struct {
	width     int
	height    int
	pattern   TexCobblePattern
	preset    TexCobblePreset
	scale     int
	mortar    float64
	moss      float64
	palette   tcblPalette
	heightMap bool
	seed      int64
}

type tcblSample struct {
	color      tcblRGB
	height     float64
	mortarMask float64
}

// GenerateTexCobble synthesizes a strictly seamless 2D-periodic procedural cobblestone,
// flagstone, street sett, or medieval ashlar texture (or grayscale height/bump map).
func GenerateTexCobble(opts TexCobbleOptions) (*image.NRGBA, TexCobbleReport, error) {
	p, err := tcblResolve(opts)
	if err != nil {
		return nil, TexCobbleReport{}, err
	}

	img := image.NewNRGBA(image.Rect(0, 0, p.width, p.height))
	invW := 1.0 / float64(p.width)
	invH := 1.0 / float64(p.height)

	var lumaSum float64
	var mortarPixels int

	for y := range p.height {
		v := (float64(y) + 0.5) * invH
		rowOff := y * img.Stride
		for x := range p.width {
			u := (float64(x) + 0.5) * invW
			s := tcblEval(p, u, v)
			if s.mortarMask >= 0.5 {
				mortarPixels++
			}

			var r, g, b uint8
			if p.heightMap {
				q := tcblQuantizeU8(s.height)
				r, g, b = q, q, q
			} else {
				r = tcblQuantizeU8(s.color[0])
				g = tcblQuantizeU8(s.color[1])
				b = tcblQuantizeU8(s.color[2])
			}

			off := rowOff + x*4
			img.Pix[off+0] = r
			img.Pix[off+1] = g
			img.Pix[off+2] = b
			img.Pix[off+3] = 255

			lumaSum += (0.2126*float64(r) + 0.7152*float64(g) + 0.0722*float64(b)) / 255.0
		}
	}

	total := float64(p.width * p.height)
	meanLuma := lumaSum / total
	mortarFrac := float64(mortarPixels) / total
	edgeDiff := tcblSeamlessEdgeDiff(img)

	report := TexCobbleReport{
		Width:            p.width,
		Height:           p.height,
		Pattern:          string(p.pattern),
		Preset:           string(p.preset),
		Scale:            p.scale,
		MortarFraction:   math.Round(mortarFrac*10000) / 10000,
		HeightMap:        p.heightMap,
		MeanLuminance:    math.Round(meanLuma*10000) / 10000,
		SeamlessEdgeDiff: math.Round(edgeDiff*10000) / 10000,
	}
	return img, report, nil
}

// GenerateTexCobbleFile synthesizes a seamless cobblestone texture and writes it atomically to outPath.
func GenerateTexCobbleFile(outPath string, opts TexCobbleOptions) (TexCobbleReport, error) {
	if strings.TrimSpace(outPath) == "" {
		return TexCobbleReport{}, fmt.Errorf("media: output path is required")
	}
	img, report, err := GenerateTexCobble(opts)
	if err != nil {
		return TexCobbleReport{}, err
	}
	dir := filepath.Dir(outPath)
	if dir != "" && dir != "." {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return TexCobbleReport{}, fmt.Errorf("media: create output directory %s: %w", dir, err)
		}
	}
	if err := WritePNG(outPath, img); err != nil {
		return TexCobbleReport{}, err
	}
	report.Output = outPath
	return report, nil
}

func tcblResolve(opts TexCobbleOptions) (tcblParams, error) {
	w := opts.Width
	if w == 0 {
		w = DefaultTexCobbleWidth
	}
	if w < MinTexCobbleDim || w > MaxTexCobbleDim {
		return tcblParams{}, fmt.Errorf("media: width must be between %d and %d, got %d", MinTexCobbleDim, MaxTexCobbleDim, w)
	}

	h := opts.Height
	if h == 0 {
		h = DefaultTexCobbleHeight
	}
	if h < MinTexCobbleDim || h > MaxTexCobbleDim {
		return tcblParams{}, fmt.Errorf("media: height must be between %d and %d, got %d", MinTexCobbleDim, MaxTexCobbleDim, h)
	}

	pattern := opts.Pattern
	if strings.TrimSpace(string(pattern)) == "" {
		pattern = DefaultTexCobblePattern
	}
	pattern, err := ParseTexCobblePattern(string(pattern))
	if err != nil {
		return tcblParams{}, fmt.Errorf("media: %w", err)
	}

	preset := opts.Preset
	if strings.TrimSpace(string(preset)) == "" {
		preset = DefaultTexCobblePreset
	}
	preset, err = ParseTexCobblePreset(string(preset))
	if err != nil {
		return tcblParams{}, fmt.Errorf("media: %w", err)
	}

	scale := opts.Scale
	if scale == 0 {
		scale = DefaultTexCobbleScale
	}
	if scale < MinTexCobbleScale || scale > MaxTexCobbleScale {
		return tcblParams{}, fmt.Errorf("media: scale must be between %d and %d, got %d", MinTexCobbleScale, MaxTexCobbleScale, scale)
	}

	mortar := opts.Mortar
	if mortar == 0 {
		mortar = DefaultTexCobbleMortar
	}
	if math.IsNaN(mortar) || math.IsInf(mortar, 0) || mortar < MinTexCobbleMortar || mortar > MaxTexCobbleMortar {
		return tcblParams{}, fmt.Errorf("media: mortar must be between %g and %g, got %v", MinTexCobbleMortar, MaxTexCobbleMortar, mortar)
	}

	moss := opts.Moss
	if math.IsNaN(moss) || math.IsInf(moss, 0) {
		return tcblParams{}, fmt.Errorf("media: moss must be between %g and %g, got %v", MinTexCobbleMoss, MaxTexCobbleMoss, moss)
	}
	if !opts.MossSet && moss == 0 && preset == TexCobblePresetMossyRuin {
		moss = DefaultTexCobbleMossyRuin
	}
	if moss < MinTexCobbleMoss || moss > MaxTexCobbleMoss {
		return tcblParams{}, fmt.Errorf("media: moss must be between %g and %g, got %v", MinTexCobbleMoss, MaxTexCobbleMoss, moss)
	}

	seed := opts.Seed
	if seed == 0 {
		seed = DefaultTexCobbleSeed
	}

	return tcblParams{
		width:     w,
		height:    h,
		pattern:   pattern,
		preset:    preset,
		scale:     scale,
		mortar:    mortar,
		moss:      moss,
		palette:   tcblPresetPalette(preset),
		heightMap: opts.HeightMap,
		seed:      seed,
	}, nil
}

func tcblPresetPalette(preset TexCobblePreset) tcblPalette {
	switch preset {
	case TexCobblePresetSandstone:
		return tcblPalette{
			stoneBase:  tcblRGB{0.76, 0.63, 0.45},
			stoneWarm:  tcblRGB{0.82, 0.59, 0.39},
			stoneCool:  tcblRGB{0.68, 0.60, 0.48},
			stoneDark:  tcblRGB{0.52, 0.41, 0.29},
			stoneLight: tcblRGB{0.89, 0.78, 0.61},
			mortarBase: tcblRGB{0.39, 0.33, 0.25},
			mortarDark: tcblRGB{0.25, 0.20, 0.14},
			mossBase:   tcblRGB{0.23, 0.38, 0.14},
			mossBright: tcblRGB{0.40, 0.55, 0.21},
			wetGloss:   0.0,
		}
	case TexCobblePresetMossyRuin:
		return tcblPalette{
			stoneBase:  tcblRGB{0.47, 0.49, 0.45},
			stoneWarm:  tcblRGB{0.53, 0.51, 0.43},
			stoneCool:  tcblRGB{0.40, 0.45, 0.44},
			stoneDark:  tcblRGB{0.28, 0.31, 0.27},
			stoneLight: tcblRGB{0.63, 0.64, 0.58},
			mortarBase: tcblRGB{0.21, 0.20, 0.16},
			mortarDark: tcblRGB{0.12, 0.12, 0.09},
			mossBase:   tcblRGB{0.18, 0.37, 0.13},
			mossBright: tcblRGB{0.35, 0.56, 0.20},
			wetGloss:   0.05,
		}
	case TexCobblePresetBasaltWet:
		return tcblPalette{
			stoneBase:  tcblRGB{0.20, 0.22, 0.25},
			stoneWarm:  tcblRGB{0.24, 0.23, 0.24},
			stoneCool:  tcblRGB{0.16, 0.20, 0.26},
			stoneDark:  tcblRGB{0.09, 0.10, 0.13},
			stoneLight: tcblRGB{0.39, 0.43, 0.48},
			mortarBase: tcblRGB{0.10, 0.11, 0.12},
			mortarDark: tcblRGB{0.05, 0.06, 0.07},
			mossBase:   tcblRGB{0.14, 0.32, 0.12},
			mossBright: tcblRGB{0.28, 0.48, 0.19},
			wetGloss:   0.26,
		}
	case TexCobblePresetDungeonSlate:
		return tcblPalette{
			stoneBase:  tcblRGB{0.31, 0.34, 0.38},
			stoneWarm:  tcblRGB{0.36, 0.35, 0.35},
			stoneCool:  tcblRGB{0.26, 0.31, 0.39},
			stoneDark:  tcblRGB{0.16, 0.18, 0.22},
			stoneLight: tcblRGB{0.47, 0.50, 0.54},
			mortarBase: tcblRGB{0.14, 0.15, 0.17},
			mortarDark: tcblRGB{0.08, 0.09, 0.10},
			mossBase:   tcblRGB{0.16, 0.34, 0.14},
			mossBright: tcblRGB{0.30, 0.49, 0.21},
			wetGloss:   0.08,
		}
	case TexCobblePresetRomanTravertine:
		return tcblPalette{
			stoneBase:  tcblRGB{0.83, 0.77, 0.66},
			stoneWarm:  tcblRGB{0.87, 0.77, 0.62},
			stoneCool:  tcblRGB{0.77, 0.74, 0.67},
			stoneDark:  tcblRGB{0.61, 0.54, 0.43},
			stoneLight: tcblRGB{0.93, 0.89, 0.80},
			mortarBase: tcblRGB{0.58, 0.53, 0.45},
			mortarDark: tcblRGB{0.40, 0.36, 0.29},
			mossBase:   tcblRGB{0.24, 0.40, 0.16},
			mossBright: tcblRGB{0.41, 0.57, 0.23},
			wetGloss:   0.0,
		}
	default: // TexCobblePresetGranite
		return tcblPalette{
			stoneBase:  tcblRGB{0.53, 0.53, 0.52},
			stoneWarm:  tcblRGB{0.60, 0.56, 0.51},
			stoneCool:  tcblRGB{0.46, 0.49, 0.54},
			stoneDark:  tcblRGB{0.34, 0.35, 0.36},
			stoneLight: tcblRGB{0.72, 0.72, 0.70},
			mortarBase: tcblRGB{0.27, 0.25, 0.22},
			mortarDark: tcblRGB{0.16, 0.15, 0.13},
			mossBase:   tcblRGB{0.19, 0.38, 0.13},
			mossBright: tcblRGB{0.36, 0.55, 0.20},
			wetGloss:   0.04,
		}
	}
}

func tcblEval(p tcblParams, u, v float64) tcblSample {
	switch p.pattern {
	case TexCobblePatternFlagstone:
		return tcblEvalFlagstone(p, u, v)
	case TexCobblePatternSett:
		return tcblEvalSett(p, u, v)
	case TexCobblePatternAshlar:
		return tcblEvalAshlar(p, u, v)
	default:
		return tcblEvalCobble(p, u, v)
	}
}

// tcblEvalCobble synthesizes rounded organic Voronoi river-stone cobblestones with
// domed stone heights, per-stone warm/cool tint variation, and recessed dirt/mortar joints.
func tcblEvalCobble(p tcblParams, u, v float64) tcblSample {
	n := p.scale
	warpPeriod := n * 2
	wx := (tcblFBMPeriodic(u, v, warpPeriod, 3, p.seed+101) - 0.5) * (0.18 / float64(n))
	wy := (tcblFBMPeriodic(u, v, warpPeriod, 3, p.seed+211) - 0.5) * (0.18 / float64(n))
	wu := tcblWrap01(u + wx)
	wv := tcblWrap01(v + wy)

	vor := tcblVoronoiPeriodic(wu, wv, n, 0.64, p.seed+307)

	// Round off sharp Voronoi corners by blending edge distance with radial distance.
	edgeDist := vor.edgeDist - 0.14*vor.centerDist*vor.centerDist
	if edgeDist < 0 {
		edgeDist = 0
	}

	mortarHalf := p.mortar * 0.52
	bevelWidth := math.Max(0.04, mortarHalf*0.95)
	stoneMask := tcblSmoothstep(mortarHalf*0.72, mortarHalf+bevelWidth, edgeDist)
	mortarMask := 1.0 - tcblSmoothstep(mortarHalf*0.75, mortarHalf*1.25, edgeDist)

	// Per-stone deterministic attributes.
	tintSel := tcblHash01(vor.cellX, vor.cellY, p.seed+401)
	valVar := (tcblHash01(vor.cellX, vor.cellY, p.seed+409) - 0.5) * 0.22
	heightVar := (tcblHash01(vor.cellX, vor.cellY, p.seed+419) - 0.5) * 0.14

	// Domed stone profile: bright crown in center, rolling smoothly into mortar.
	edgeDome := math.Pow(tcblClamp01((edgeDist-mortarHalf*0.65)/0.38), 0.52)
	radialDome := tcblClamp01(1.0 - 0.45*vor.centerDist*vor.centerDist)
	grain := tcblFBMPeriodic(u, v, n*4, 4, p.seed+503)
	speckle := tcblValueNoisePeriodic(u, v, n*8, p.seed+521)
	dirtNoise := tcblFBMPeriodic(u, v, n*5, 3, p.seed+541)

	stoneH := 0.58 + 0.34*edgeDome*(0.55+0.45*radialDome) + heightVar + (grain-0.5)*0.07 + (speckle-0.5)*0.04
	mortarH := 0.10 + 0.12*dirtNoise
	height := tcblClamp01(tcblLerp(mortarH, stoneH, stoneMask))

	// Stone color with warm/cool granite tinting, mineral speckle, and domed shading.
	colStone := tcblStoneTint(p.palette, tintSel, valVar)
	colStone = tcblLerpRGB(colStone, p.palette.stoneLight, tcblClamp01((speckle-0.55)*0.55))
	colStone = tcblLerpRGB(colStone, p.palette.stoneDark, tcblClamp01((0.42-grain)*0.55))
	// Ambient occlusion near joints and crown highlight.
	ao := 0.72 + 0.28*edgeDome
	colStone = tcblScaleRGB(colStone, ao)
	if p.palette.wetGloss > 0 {
		sheen := math.Pow(tcblClamp01(edgeDome*radialDome), 2.2) * p.palette.wetGloss
		colStone = tcblLerpRGB(colStone, p.palette.stoneLight, sheen)
	}

	colMortar := tcblLerpRGB(p.palette.mortarDark, p.palette.mortarBase, 0.35+0.65*dirtNoise)
	color := tcblLerpRGB(colMortar, colStone, stoneMask)

	return tcblApplyMoss(p, u, v, color, height, mortarMask, edgeDist, mortarHalf)
}

// tcblEvalFlagstone synthesizes large flat irregular polygonal garden/courtyard flagstones
// with crisp beveled edges and micro-pitted stone surfaces.
func tcblEvalFlagstone(p tcblParams, u, v float64) tcblSample {
	n := p.scale
	// Subtle organic edge roughness while keeping crisp polygonal slab silhouettes.
	warpPeriod := n * 3
	wx := (tcblFBMPeriodic(u, v, warpPeriod, 3, p.seed+601) - 0.5) * (0.09 / float64(n))
	wy := (tcblFBMPeriodic(u, v, warpPeriod, 3, p.seed+613) - 0.5) * (0.09 / float64(n))
	wu := tcblWrap01(u + wx)
	wv := tcblWrap01(v + wy)

	vor := tcblVoronoiPeriodic(wu, wv, n, 0.80, p.seed+631)

	mortarHalf := p.mortar * 0.48
	bevelWidth := math.Max(0.022, mortarHalf*0.42)
	stoneMask := tcblSmoothstep(mortarHalf*0.85, mortarHalf+bevelWidth, vor.edgeDist)
	mortarMask := 1.0 - tcblSmoothstep(mortarHalf*0.85, mortarHalf*1.18, vor.edgeDist)

	tintSel := tcblHash01(vor.cellX, vor.cellY, p.seed+701)
	valVar := (tcblHash01(vor.cellX, vor.cellY, p.seed+709) - 0.5) * 0.24
	slabHeight := 0.78 + (tcblHash01(vor.cellX, vor.cellY, p.seed+719)-0.5)*0.12
	tiltX := (tcblHash01(vor.cellX, vor.cellY, p.seed+727) - 0.5) * 0.08
	tiltY := (tcblHash01(vor.cellX, vor.cellY, p.seed+733) - 0.5) * 0.08

	// Micro-pitted stone surface: broad stratification + fine pits.
	macro := tcblFBMPeriodic(u, v, n*3, 4, p.seed+743)
	pitNoise := tcblValueNoisePeriodic(u, v, n*10, p.seed+751)
	pits := tcblSmoothstep(0.24, 0.05, pitNoise) * 0.12
	dirtNoise := tcblFBMPeriodic(u, v, n*5, 3, p.seed+761)

	bevelFactor := tcblSmoothstep(mortarHalf*0.80, mortarHalf+bevelWidth*1.4, vor.edgeDist)
	slabTop := slabHeight + tiltX*vor.relX + tiltY*vor.relY + (macro-0.5)*0.06 - pits
	stoneH := 0.24 + (slabTop-0.24)*bevelFactor
	mortarH := 0.10 + 0.10*dirtNoise
	height := tcblClamp01(tcblLerp(mortarH, stoneH, stoneMask))

	colStone := tcblStoneTint(p.palette, tintSel, valVar)
	colStone = tcblLerpRGB(colStone, p.palette.stoneLight, tcblClamp01((macro-0.52)*0.45))
	colStone = tcblLerpRGB(colStone, p.palette.stoneDark, tcblClamp01(pits*2.2+(0.42-macro)*0.35))

	// Crisp bevel highlight right inside the slab perimeter.
	bevelBand := tcblSmoothstep(mortarHalf, mortarHalf+bevelWidth, vor.edgeDist) *
		(1.0 - tcblSmoothstep(mortarHalf+bevelWidth, mortarHalf+bevelWidth*2.4, vor.edgeDist))
	colStone = tcblLerpRGB(colStone, p.palette.stoneLight, bevelBand*0.18)
	colStone = tcblScaleRGB(colStone, 0.80+0.20*bevelFactor)
	if p.palette.wetGloss > 0 {
		sheen := tcblClamp01((0.55+0.45*macro)-pits*1.5) * p.palette.wetGloss * 0.85
		colStone = tcblLerpRGB(colStone, p.palette.stoneLight, sheen)
	}

	colMortar := tcblLerpRGB(p.palette.mortarDark, p.palette.mortarBase, 0.35+0.65*dirtNoise)
	color := tcblLerpRGB(colMortar, colStone, stoneMask)

	return tcblApplyMoss(p, u, v, color, height, mortarMask, vor.edgeDist, mortarHalf)
}

// tcblEvalSett synthesizes European staggered rectangular granite street setts
// with narrower mortar joints and subtle per-block height tilt.
func tcblEvalSett(p tcblParams, u, v float64) tcblSample {
	cols := p.scale
	rows := p.scale * 2 // Always even so 0.5 running-bond stagger wraps seamlessly.

	// Subtle hand-laid joint wobble (strictly periodic).
	wx := (tcblFBMPeriodic(u, v, cols*2, 3, p.seed+809) - 0.5) * 0.045
	wy := (tcblFBMPeriodic(u, v, rows, 3, p.seed+821) - 0.5) * 0.045

	gy := v*float64(rows) + wy
	rowRaw := int(math.Floor(gy))
	rowIdx := tcblMod(rowRaw, rows)
	fy := gy - float64(rowRaw) // [0, 1)

	stagger := 0.0
	if rowIdx%2 == 1 {
		stagger = 0.5
	}
	// Small deterministic per-row shift jitter to feel hand-set.
	rowJitter := (tcblHash01(rowIdx, 17, p.seed+829) - 0.5) * 0.14

	gx := u*float64(cols) + stagger + rowJitter + wx
	colRaw := int(math.Floor(gx))
	colIdx := tcblMod(colRaw, cols)
	fx := gx - float64(colRaw) // [0, 1)

	// Narrower mortar joints for street setts, scaled proportionally to block aspect.
	mortarX := p.mortar * 0.34
	mortarY := p.mortar * 0.52

	// Rounded rectangle signed distance to block edge (normalized to block height units).
	dx := math.Min(fx, 1.0-fx) * (float64(rows) / float64(cols))
	dy := math.Min(fy, 1.0-fy)

	// Softly round corners.
	cornerR := 0.12
	cx := math.Max(0, cornerR-dx)
	cy := math.Max(0, cornerR-dy)
	edgeDist := math.Min(dx, dy) - (math.Sqrt(cx*cx+cy*cy) - cornerR)
	if cx == 0 && cy == 0 {
		edgeDist = math.Min(dx, dy)
	}
	if edgeDist < 0 {
		edgeDist = 0
	}

	jointHalf := 0.5 * (mortarX*(float64(rows)/float64(cols)) + mortarY)
	bevel := math.Max(0.04, jointHalf*0.85)
	stoneMask := tcblSmoothstep(jointHalf*0.72, jointHalf+bevel, edgeDist)
	mortarMask := 1.0 - tcblSmoothstep(jointHalf*0.75, jointHalf*1.20, edgeDist)

	tintSel := tcblHash01(colIdx, rowIdx, p.seed+853)
	valVar := (tcblHash01(colIdx, rowIdx, p.seed+857) - 0.5) * 0.24
	blockH := 0.72 + (tcblHash01(colIdx, rowIdx, p.seed+859)-0.5)*0.12
	tiltX := (tcblHash01(colIdx, rowIdx, p.seed+863) - 0.5) * 0.14
	tiltY := (tcblHash01(colIdx, rowIdx, p.seed+877) - 0.5) * 0.12

	grain := tcblFBMPeriodic(u, v, cols*6, 4, p.seed+881)
	speckle := tcblValueNoisePeriodic(u, v, cols*10, p.seed+883)
	dirtNoise := tcblFBMPeriodic(u, v, cols*5, 3, p.seed+887)

	// Subtle crown + tilt per sett block.
	crown := 1.0 - 0.18*((fx-0.5)*(fx-0.5)+(fy-0.5)*(fy-0.5))
	shoulder := math.Pow(tcblClamp01((edgeDist-jointHalf*0.6)/0.28), 0.55)
	stoneH := 0.28 + (blockH*crown+tiltX*(fx-0.5)+tiltY*(fy-0.5)-0.28)*shoulder + (grain-0.5)*0.07 + (speckle-0.5)*0.04
	mortarH := 0.10 + 0.10*dirtNoise
	height := tcblClamp01(tcblLerp(mortarH, stoneH, stoneMask))

	colStone := tcblStoneTint(p.palette, tintSel, valVar)
	colStone = tcblLerpRGB(colStone, p.palette.stoneLight, tcblClamp01((speckle-0.55)*0.5))
	colStone = tcblLerpRGB(colStone, p.palette.stoneDark, tcblClamp01((0.45-grain)*0.5))
	colStone = tcblScaleRGB(colStone, 0.76+0.24*shoulder+0.08*(tiltX*(fx-0.5)+tiltY*(fy-0.5)))
	if p.palette.wetGloss > 0 {
		sheen := math.Pow(tcblClamp01(shoulder*crown), 2.0) * p.palette.wetGloss
		colStone = tcblLerpRGB(colStone, p.palette.stoneLight, sheen)
	}

	colMortar := tcblLerpRGB(p.palette.mortarDark, p.palette.mortarBase, 0.35+0.65*dirtNoise)
	color := tcblLerpRGB(colMortar, colStone, stoneMask)

	return tcblApplyMoss(p, u, v, color, height, mortarMask, edgeDist, jointHalf)
}

// tcblEvalAshlar synthesizes dressed medieval castle/dungeon ashlar limestone masonry
// courses with chipped weathered edges and horizontal bedding grain.
func tcblEvalAshlar(p tcblParams, u, v float64) tcblSample {
	rows := p.scale
	cols := p.scale / 2
	if cols < 2 {
		cols = 2
	}

	// Course coordinates (rows courses vertically, ~2:1 ashlar blocks).
	wy := (tcblFBMPeriodic(u, v, rows*2, 3, p.seed+907) - 0.5) * 0.032
	gy := v*float64(rows) + wy
	rowRaw := int(math.Floor(gy))
	rowIdx := tcblMod(rowRaw, rows)
	fy := gy - float64(rowRaw)

	// Golden-ratio course stagger guarantees varied joints and exact vertical periodicity
	// for both even and odd Scale values.
	stagger := math.Mod(float64(rowIdx)*0.38196601125+tcblHash01(rowIdx, 31, p.seed+911)*0.25, 1.0)
	wx := (tcblFBMPeriodic(u, v, cols*3, 3, p.seed+919) - 0.5) * 0.028
	gx := u*float64(cols) + stagger + wx
	colRaw := int(math.Floor(gx))
	colIdx := tcblMod(colRaw, cols)
	fx := gx - float64(colRaw)

	// Normalized distance to vertical/horizontal joints in course-height units.
	aspect := float64(rows) / float64(cols)
	dx := math.Min(fx, 1.0-fx) * aspect
	dy := math.Min(fy, 1.0-fy)
	rawEdge := math.Min(dx, dy)

	// Chipped weathered edges: localized periodic bites along stone borders.
	chipField := tcblFBMPeriodic(u, v, rows*6, 3, p.seed+929)
	chipMask := tcblSmoothstep(0.62, 0.88, chipField)
	chipDepth := chipMask * (0.045 + 0.10*p.mortar)
	edgeDist := rawEdge - chipDepth
	if edgeDist < 0 {
		edgeDist = 0
	}

	jointHalf := p.mortar * 0.36
	bevel := math.Max(0.025, jointHalf*0.55)
	stoneMask := tcblSmoothstep(jointHalf*0.80, jointHalf+bevel, edgeDist)
	mortarMask := 1.0 - tcblSmoothstep(jointHalf*0.82, jointHalf*1.20, edgeDist)

	tintSel := tcblHash01(colIdx, rowIdx, p.seed+937)
	valVar := (tcblHash01(colIdx, rowIdx, p.seed+941) - 0.5) * 0.22
	blockH := 0.78 + (tcblHash01(colIdx, rowIdx, p.seed+947)-0.5)*0.10

	// Dressed limestone surface: subtle horizontal sedimentary striations + weathered pitting.
	sediment := tcblFBMPeriodic(u, v, rows*4, 4, p.seed+953)
	strat := 0.5 + 0.5*math.Sin((v*float64(rows)*2.0+sediment*1.6+tintSel*6.2831853)*math.Pi)
	weather := tcblValueNoisePeriodic(u, v, rows*8, p.seed+967)
	dirtNoise := tcblFBMPeriodic(u, v, rows*5, 3, p.seed+971)

	bevelFactor := tcblSmoothstep(jointHalf*0.75, jointHalf+bevel*1.5, edgeDist)
	stoneH := 0.22 + (blockH-0.22)*bevelFactor + (sediment-0.5)*0.07 + (strat-0.5)*0.03 - chipMask*0.08*(1.0-tcblSmoothstep(0.0, 0.18, rawEdge))
	mortarH := 0.08 + 0.11*dirtNoise
	height := tcblClamp01(tcblLerp(mortarH, stoneH, stoneMask))

	colStone := tcblStoneTint(p.palette, tintSel, valVar)
	colStone = tcblLerpRGB(colStone, p.palette.stoneLight, tcblClamp01((strat-0.55)*0.22+(weather-0.65)*0.25))
	colStone = tcblLerpRGB(colStone, p.palette.stoneDark, tcblClamp01((0.42-sediment)*0.45+chipMask*0.20*(1.0-tcblSmoothstep(0.0, 0.18, rawEdge))))
	colStone = tcblScaleRGB(colStone, 0.78+0.22*bevelFactor)
	if p.palette.wetGloss > 0 {
		sheen := tcblClamp01(0.45+0.55*sediment) * p.palette.wetGloss * 0.75
		colStone = tcblLerpRGB(colStone, p.palette.stoneLight, sheen)
	}

	colMortar := tcblLerpRGB(p.palette.mortarDark, p.palette.mortarBase, 0.35+0.65*dirtNoise)
	color := tcblLerpRGB(colMortar, colStone, stoneMask)

	return tcblApplyMoss(p, u, v, color, height, mortarMask, edgeDist, jointHalf)
}

// tcblApplyMoss overlays organic clumped moss creeping out of mortar crevices onto stone edges.
func tcblApplyMoss(p tcblParams, u, v float64, baseColor tcblRGB, baseHeight, mortarMask, edgeDist, jointHalf float64) tcblSample {
	if p.moss <= 0 {
		return tcblSample{color: baseColor, height: baseHeight, mortarMask: mortarMask}
	}

	patchNoise := tcblFBMPeriodic(u, v, p.scale*2, 4, p.seed+1103)
	detailNoise := tcblFBMPeriodic(u, v, p.scale*6, 3, p.seed+1117)

	// Moss thrives inside mortar joints and creeps outward along stone edges proportional to p.moss.
	creepReach := jointHalf * (1.35 + 2.6*p.moss)
	edgeProximity := 1.0 - tcblSmoothstep(jointHalf*0.5, creepReach, edgeDist)
	creviceBias := tcblClamp01(mortarMask*0.90 + edgeProximity*0.65)

	// Organic clumping modulated by p.moss strength.
	threshold := 0.78 - 0.62*p.moss
	clump := tcblSmoothstep(threshold, threshold+0.28, patchNoise*0.75+detailNoise*0.25+mortarMask*0.28*p.moss)
	mossAmount := tcblClamp01(creviceBias * clump * (0.45 + 0.55*p.moss))

	mossCol := tcblLerpRGB(p.palette.mossBase, p.palette.mossBright, tcblClamp01(0.25+0.75*detailNoise))
	// Darken moss slightly deep inside mortar crevices for natural depth.
	mossCol = tcblScaleRGB(mossCol, 0.80+0.25*(1.0-mortarMask*0.5))

	outColor := tcblLerpRGB(baseColor, mossCol, mossAmount)
	// Moss slightly fills recessed mortar crevices with a soft micro-bump.
	outHeight := tcblClamp01(baseHeight + mossAmount*mortarMask*(0.06+0.08*detailNoise))

	return tcblSample{
		color:      outColor,
		height:     outHeight,
		mortarMask: mortarMask,
	}
}

func tcblStoneTint(pal tcblPalette, sel, valVar float64) tcblRGB {
	var c tcblRGB
	if sel < 0.35 {
		c = tcblLerpRGB(pal.stoneCool, pal.stoneBase, sel/0.35)
	} else if sel < 0.70 {
		c = tcblLerpRGB(pal.stoneBase, pal.stoneWarm, (sel-0.35)/0.35)
	} else {
		c = tcblLerpRGB(pal.stoneWarm, pal.stoneLight, (sel-0.70)/0.30*0.45)
	}
	return tcblScaleRGB(c, 1.0+valVar)
}

type tcblVoronoiHit struct {
	edgeDist   float64
	centerDist float64
	relX       float64
	relY       float64
	cellX      int
	cellY      int
}

// tcblVoronoiPeriodic evaluates exact periodic Voronoi bisector distance on a torus of size n x n.
func tcblVoronoiPeriodic(u, v float64, n int, jitter float64, seed int64) tcblVoronoiHit {
	px := u * float64(n)
	py := v * float64(n)
	ix := int(math.Floor(px))
	iy := int(math.Floor(py))
	fx := px - float64(ix)
	fy := py - float64(iy)

	margin := 0.5 * (1.0 - jitter)

	bestDistSq := math.MaxFloat64
	var bestRX, bestRY float64
	var bestDX, bestDY int
	var bestCellX, bestCellY int

	// Pass 1: find nearest Voronoi site in the 3x3 periodic neighborhood.
	for dy := -1; dy <= 1; dy++ {
		for dx := -1; dx <= 1; dx++ {
			cx := tcblMod(ix+dx, n)
			cy := tcblMod(iy+dy, n)
			jx := margin + jitter*tcblHash01(cx, cy, seed)
			jy := margin + jitter*tcblHash01(cx, cy, seed+7919)
			rx := float64(dx) + jx - fx
			ry := float64(dy) + jy - fy
			d2 := rx*rx + ry*ry
			if d2 < bestDistSq {
				bestDistSq = d2
				bestRX, bestRY = rx, ry
				bestDX, bestDY = dx, dy
				bestCellX, bestCellY = cx, cy
			}
		}
	}

	// Pass 2: compute exact Euclidean distance to the nearest perpendicular bisector.
	minEdge := math.MaxFloat64
	for dy := -1; dy <= 1; dy++ {
		for dx := -1; dx <= 1; dx++ {
			if dx == bestDX && dy == bestDY {
				continue
			}
			cx := tcblMod(ix+dx, n)
			cy := tcblMod(iy+dy, n)
			jx := margin + jitter*tcblHash01(cx, cy, seed)
			jy := margin + jitter*tcblHash01(cx, cy, seed+7919)
			rx := float64(dx) + jx - fx
			ry := float64(dy) + jy - fy

			diffX := rx - bestRX
			diffY := ry - bestRY
			diffLen := math.Hypot(diffX, diffY)
			if diffLen < 1e-12 {
				continue
			}
			midX := 0.5 * (bestRX + rx)
			midY := 0.5 * (bestRY + ry)
			d := (midX*diffX + midY*diffY) / diffLen
			if d < minEdge {
				minEdge = d
			}
		}
	}
	if minEdge < 0 {
		minEdge = 0
	}

	return tcblVoronoiHit{
		edgeDist:   minEdge,
		centerDist: math.Sqrt(bestDistSq),
		relX:       -bestRX,
		relY:       -bestRY,
		cellX:      bestCellX,
		cellY:      bestCellY,
	}
}

// tcblFBMPeriodic evaluates multi-octave 2D-periodic value noise on [0, 1)^2.
func tcblFBMPeriodic(u, v float64, basePeriod, octaves int, seed int64) float64 {
	if basePeriod < 1 {
		basePeriod = 1
	}
	var sum, norm float64
	amp := 0.5
	period := basePeriod
	for o := range octaves {
		sum += amp * tcblValueNoisePeriodic(u, v, period, seed+int64(o)*104729)
		norm += amp
		amp *= 0.5
		period *= 2
	}
	if norm == 0 {
		return 0.5
	}
	return sum / norm
}

// tcblValueNoisePeriodic evaluates smooth 2D-periodic value noise with integer period.
func tcblValueNoisePeriodic(u, v float64, period int, seed int64) float64 {
	if period < 1 {
		period = 1
	}
	x := u * float64(period)
	y := v * float64(period)
	x0 := int(math.Floor(x))
	y0 := int(math.Floor(y))
	tx := x - float64(x0)
	ty := y - float64(y0)

	sx := tx * tx * (3 - 2*tx)
	sy := ty * ty * (3 - 2*ty)

	ix0 := tcblMod(x0, period)
	iy0 := tcblMod(y0, period)
	ix1 := tcblMod(x0+1, period)
	iy1 := tcblMod(y0+1, period)

	v00 := tcblHash01(ix0, iy0, seed)
	v10 := tcblHash01(ix1, iy0, seed)
	v01 := tcblHash01(ix0, iy1, seed)
	v11 := tcblHash01(ix1, iy1, seed)

	nx0 := tcblLerp(v00, v10, sx)
	nx1 := tcblLerp(v01, v11, sx)
	return tcblLerp(nx0, nx1, sy)
}

func tcblHash01(x, y int, seed int64) float64 {
	h := uint64(int64(x)*374761393 + int64(y)*668265263 + seed*1442695040888963407)
	h ^= h >> 30
	h *= 0xbf58476d1ce4e5b9
	h ^= h >> 27
	h *= 0x94d049bb133111eb
	h ^= h >> 31
	return float64(h>>11) * (1.0 / float64(uint64(1)<<53))
}

func tcblSeamlessEdgeDiff(img *image.NRGBA) float64 {
	b := img.Bounds()
	w, h := b.Dx(), b.Dy()
	if w < 2 || h < 2 {
		return 0
	}
	var sum float64
	var count int
	for y := range h {
		row := y * img.Stride
		lOff := row
		rOff := row + (w-1)*4
		for c := range 3 {
			sum += math.Abs(float64(img.Pix[lOff+c]) - float64(img.Pix[rOff+c]))
		}
		count += 3
	}
	topRow := 0
	botRow := (h - 1) * img.Stride
	for x := range w {
		tOff := topRow + x*4
		bOff := botRow + x*4
		for c := range 3 {
			sum += math.Abs(float64(img.Pix[tOff+c]) - float64(img.Pix[bOff+c]))
		}
		count += 3
	}
	return sum / (float64(count) * 255.0)
}

func tcblMod(a, m int) int {
	r := a % m
	if r < 0 {
		r += m
	}
	return r
}

func tcblWrap01(v float64) float64 {
	r := v - math.Floor(v)
	if r < 0 {
		r += 1
	}
	return r
}

func tcblClamp01(v float64) float64 {
	if v < 0 {
		return 0
	}
	if v > 1 {
		return 1
	}
	return v
}

func tcblLerp(a, b, t float64) float64 {
	return a + (b-a)*t
}

func tcblLerpRGB(a, b tcblRGB, t float64) tcblRGB {
	t = tcblClamp01(t)
	return tcblRGB{
		a[0] + (b[0]-a[0])*t,
		a[1] + (b[1]-a[1])*t,
		a[2] + (b[2]-a[2])*t,
	}
}

func tcblScaleRGB(c tcblRGB, s float64) tcblRGB {
	return tcblRGB{
		tcblClamp01(c[0] * s),
		tcblClamp01(c[1] * s),
		tcblClamp01(c[2] * s),
	}
}

func tcblSmoothstep(edge0, edge1, x float64) float64 {
	if edge1 <= edge0 {
		if x < edge0 {
			return 0
		}
		return 1
	}
	t := tcblClamp01((x - edge0) / (edge1 - edge0))
	return t * t * (3 - 2*t)
}

func tcblQuantizeU8(v float64) uint8 {
	v = tcblClamp01(v)
	return uint8(math.Round(v * 255.0))
}
