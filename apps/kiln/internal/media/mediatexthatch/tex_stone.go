package mediatexthatch

import (
	"fmt"
	"image"
	"math"
	"os"
	"path/filepath"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediaexr"
)

// TexStoneMode names the geological rock formation synthesized by GenerateTexStone.
type TexStoneMode string

const (
	TexStoneModeCliff  TexStoneMode = "cliff"
	TexStoneModeCanyon TexStoneMode = "canyon"
	TexStoneModeBasalt TexStoneMode = "basalt"
	TexStoneModeCave   TexStoneMode = "cave"
)

// TexStonePreset names a curated natural rock and cliff color palette.
type TexStonePreset string

const (
	TexStonePresetAlpineGranite  TexStonePreset = "alpine-granite"
	TexStonePresetRedCanyon      TexStonePreset = "red-canyon"
	TexStonePresetObsidianBasalt TexStonePreset = "obsidian-basalt"
	TexStonePresetMossyCliff     TexStonePreset = "mossy-cliff"
	TexStonePresetLimestoneCave  TexStonePreset = "limestone-cave"
	TexStonePresetDesertOchre    TexStonePreset = "desert-ochre"
)

const (
	DefaultTexStoneWidth          = 512
	DefaultTexStoneHeight         = 512
	MinTexStoneDim                = 16
	MaxTexStoneDim                = 4096
	DefaultTexStoneMode           = TexStoneModeCliff
	DefaultTexStonePreset         = TexStonePresetAlpineGranite
	DefaultTexStoneScale          = 6
	MinTexStoneScale              = 2
	MaxTexStoneScale              = 32
	DefaultTexStoneSharpness      = 0.65
	MinTexStoneSharpness          = 0.0
	MaxTexStoneSharpness          = 1.0
	DefaultTexStoneMoss           = 0.0
	DefaultTexStoneMossyCliffMoss = 0.45
	MinTexStoneMoss               = 0.0
	MaxTexStoneMoss               = 1.0
	DefaultTexStoneSeed           = int64(1)
)

// ListTexStoneModes returns all supported rock formation modes in canonical order.
func ListTexStoneModes() []string {
	return []string{
		string(TexStoneModeCliff),
		string(TexStoneModeCanyon),
		string(TexStoneModeBasalt),
		string(TexStoneModeCave),
	}
}

// ParseTexStoneMode validates and normalizes a rock formation mode name.
func ParseTexStoneMode(raw string) (TexStoneMode, error) {
	m := TexStoneMode(strings.ToLower(strings.TrimSpace(raw)))
	switch m {
	case TexStoneModeCliff, TexStoneModeCanyon, TexStoneModeBasalt, TexStoneModeCave:
		return m, nil
	default:
		return "", fmt.Errorf("unknown gen tex stone mode %q (want %s)", raw, strings.Join(ListTexStoneModes(), ", "))
	}
}

// ListTexStonePresets returns all supported natural stone presets in canonical order.
func ListTexStonePresets() []string {
	return []string{
		string(TexStonePresetAlpineGranite),
		string(TexStonePresetRedCanyon),
		string(TexStonePresetObsidianBasalt),
		string(TexStonePresetMossyCliff),
		string(TexStonePresetLimestoneCave),
		string(TexStonePresetDesertOchre),
	}
}

// ParseTexStonePreset validates and normalizes a natural stone preset name.
func ParseTexStonePreset(raw string) (TexStonePreset, error) {
	p := TexStonePreset(strings.ToLower(strings.TrimSpace(raw)))
	switch p {
	case TexStonePresetAlpineGranite,
		TexStonePresetRedCanyon,
		TexStonePresetObsidianBasalt,
		TexStonePresetMossyCliff,
		TexStonePresetLimestoneCave,
		TexStonePresetDesertOchre:
		return p, nil
	default:
		return "", fmt.Errorf("unknown gen tex stone preset %q (want %s)", raw, strings.Join(ListTexStonePresets(), ", "))
	}
}

// TexStoneOptions configures GenerateTexStone and GenerateTexStoneFile.
// Zero-value fields use defaults; set SharpnessSet or MossSet to explicitly pass 0.
type TexStoneOptions struct {
	Width        int
	Height       int
	Mode         TexStoneMode
	Preset       TexStonePreset
	Scale        int
	Sharpness    float64
	SharpnessSet bool
	Moss         float64
	MossSet      bool
	HeightMap    bool
	Seed         int64
}

// DefaultTexStoneOptions returns TexStoneOptions populated with defaults.
func DefaultTexStoneOptions() TexStoneOptions {
	return TexStoneOptions{
		Width:        DefaultTexStoneWidth,
		Height:       DefaultTexStoneHeight,
		Mode:         DefaultTexStoneMode,
		Preset:       DefaultTexStonePreset,
		Scale:        DefaultTexStoneScale,
		Sharpness:    DefaultTexStoneSharpness,
		SharpnessSet: true,
		Moss:         DefaultTexStoneMoss,
		MossSet:      false,
		HeightMap:    false,
		Seed:         DefaultTexStoneSeed,
	}
}

// TexStoneReport summarizes a generated procedural natural rock/cliff texture.
type TexStoneReport struct {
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

type tstnRGB [3]float64

type tstnPalette struct {
	base      tstnRGB
	secondary tstnRGB
	highlight tstnRGB
	crevice   tstnRGB
	accent    tstnRGB
}

type tstnParams struct {
	width     int
	height    int
	mode      TexStoneMode
	preset    TexStonePreset
	scale     int
	sharpness float64
	moss      float64
	heightMap bool
	seed      int64
	palette   tstnPalette
}

// GenerateTexStone synthesizes a strictly seamless 2D-periodic procedural cliff rock,
// sedimentary canyon wall, columnar basalt, or karst limestone cave texture (or a
// grayscale height/bump map when HeightMap is true).
func GenerateTexStone(opts TexStoneOptions) (*image.NRGBA, TexStoneReport, error) {
	p, err := tstnResolveParams(opts)
	if err != nil {
		return nil, TexStoneReport{}, err
	}

	img := image.NewNRGBA(image.Rect(0, 0, p.width, p.height))
	invW := 1.0 / float64(p.width)
	invH := 1.0 / float64(p.height)
	lumaSum := 0.0

	for y := range p.height {
		v := (float64(y) + 0.5) * invH
		rowOff := y * img.Stride
		for x := range p.width {
			u := (float64(x) + 0.5) * invW
			col, hVal := tstnEval(p, u, v)

			var r8, g8, b8 uint8
			if p.heightMap {
				q := tstnQuantizeU8(hVal)
				r8, g8, b8 = q, q, q
			} else {
				r8 = tstnQuantizeU8(col[0])
				g8 = tstnQuantizeU8(col[1])
				b8 = tstnQuantizeU8(col[2])
			}

			o := rowOff + x*4
			img.Pix[o+0] = r8
			img.Pix[o+1] = g8
			img.Pix[o+2] = b8
			img.Pix[o+3] = 255

			lumaSum += (0.2126*float64(r8) + 0.7152*float64(g8) + 0.0722*float64(b8)) / 255.0
		}
	}

	totalPx := float64(p.width * p.height)
	hDiff, vDiff := tstnSeamMAE(img)

	report := TexStoneReport{
		Width:            p.width,
		Height:           p.height,
		Mode:             string(p.mode),
		Preset:           string(p.preset),
		Scale:            p.scale,
		HeightMap:        p.heightMap,
		MeanLuminance:    tstnRound6(lumaSum / totalPx),
		SeamlessEdgeDiff: tstnRound6(0.5 * (hDiff + vDiff)),
	}
	return img, report, nil
}

// GenerateTexStoneFile synthesizes a seamless procedural stone texture and writes it atomically as PNG.
func GenerateTexStoneFile(outPath string, opts TexStoneOptions) (TexStoneReport, error) {
	if strings.TrimSpace(outPath) == "" {
		return TexStoneReport{}, fmt.Errorf("media: output path is required")
	}
	img, report, err := GenerateTexStone(opts)
	if err != nil {
		return TexStoneReport{}, err
	}
	dir := filepath.Dir(outPath)
	if dir != "" && dir != "." {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return TexStoneReport{}, fmt.Errorf("media: create output directory %s: %w", dir, err)
		}
	}
	if err := mediaexr.WritePNG(outPath, img); err != nil {
		return TexStoneReport{}, err
	}
	report.Output = outPath
	return report, nil
}

func tstnResolveParams(opts TexStoneOptions) (tstnParams, error) {
	w := opts.Width
	if w == 0 {
		w = DefaultTexStoneWidth
	}
	if w < MinTexStoneDim || w > MaxTexStoneDim {
		return tstnParams{}, fmt.Errorf("media: width must be between %d and %d, got %d", MinTexStoneDim, MaxTexStoneDim, w)
	}

	h := opts.Height
	if h == 0 {
		h = DefaultTexStoneHeight
	}
	if h < MinTexStoneDim || h > MaxTexStoneDim {
		return tstnParams{}, fmt.Errorf("media: height must be between %d and %d, got %d", MinTexStoneDim, MaxTexStoneDim, h)
	}

	mode := opts.Mode
	if strings.TrimSpace(string(mode)) == "" {
		mode = DefaultTexStoneMode
	}
	mode, err := ParseTexStoneMode(string(mode))
	if err != nil {
		return tstnParams{}, fmt.Errorf("media: %w", err)
	}

	preset := opts.Preset
	if strings.TrimSpace(string(preset)) == "" {
		preset = DefaultTexStonePreset
	}
	preset, err = ParseTexStonePreset(string(preset))
	if err != nil {
		return tstnParams{}, fmt.Errorf("media: %w", err)
	}

	scale := opts.Scale
	if scale == 0 {
		scale = DefaultTexStoneScale
	}
	if scale < MinTexStoneScale || scale > MaxTexStoneScale {
		return tstnParams{}, fmt.Errorf("media: scale must be between %d and %d, got %d", MinTexStoneScale, MaxTexStoneScale, scale)
	}

	sharpness := opts.Sharpness
	if !opts.SharpnessSet && sharpness == 0 {
		sharpness = DefaultTexStoneSharpness
	}
	if math.IsNaN(sharpness) || math.IsInf(sharpness, 0) || sharpness < MinTexStoneSharpness || sharpness > MaxTexStoneSharpness {
		return tstnParams{}, fmt.Errorf("media: sharpness must be between %g and %g, got %v", MinTexStoneSharpness, MaxTexStoneSharpness, sharpness)
	}

	moss := opts.Moss
	if !opts.MossSet && moss == 0 {
		if preset == TexStonePresetMossyCliff {
			moss = DefaultTexStoneMossyCliffMoss
		} else {
			moss = DefaultTexStoneMoss
		}
	}
	if math.IsNaN(moss) || math.IsInf(moss, 0) || moss < MinTexStoneMoss || moss > MaxTexStoneMoss {
		return tstnParams{}, fmt.Errorf("media: moss must be between %g and %g, got %v", MinTexStoneMoss, MaxTexStoneMoss, moss)
	}

	seed := opts.Seed
	if seed == 0 {
		seed = DefaultTexStoneSeed
	}

	return tstnParams{
		width:     w,
		height:    h,
		mode:      mode,
		preset:    preset,
		scale:     scale,
		sharpness: sharpness,
		moss:      moss,
		heightMap: opts.HeightMap,
		seed:      seed,
		palette:   tstnPresetPalette(preset),
	}, nil
}

func tstnPresetPalette(preset TexStonePreset) tstnPalette {
	switch preset {
	case TexStonePresetRedCanyon:
		return tstnPalette{
			base:      tstnHexRGB(0xB5, 0x53, 0x36),
			secondary: tstnHexRGB(0x8C, 0x36, 0x20),
			highlight: tstnHexRGB(0xD8, 0x8B, 0x56),
			crevice:   tstnHexRGB(0x3B, 0x1B, 0x13),
			accent:    tstnHexRGB(0xE8, 0xBA, 0x8A),
		}
	case TexStonePresetObsidianBasalt:
		return tstnPalette{
			base:      tstnHexRGB(0x36, 0x3A, 0x42),
			secondary: tstnHexRGB(0x23, 0x26, 0x2D),
			highlight: tstnHexRGB(0x54, 0x5B, 0x68),
			crevice:   tstnHexRGB(0x10, 0x12, 0x17),
			accent:    tstnHexRGB(0x74, 0x7E, 0x8E),
		}
	case TexStonePresetMossyCliff:
		return tstnPalette{
			base:      tstnHexRGB(0x69, 0x6D, 0x66),
			secondary: tstnHexRGB(0x4B, 0x4F, 0x49),
			highlight: tstnHexRGB(0x8F, 0x92, 0x88),
			crevice:   tstnHexRGB(0x22, 0x26, 0x21),
			accent:    tstnHexRGB(0xAC, 0xAF, 0xA2),
		}
	case TexStonePresetLimestoneCave:
		return tstnPalette{
			base:      tstnHexRGB(0x8F, 0x8B, 0x80),
			secondary: tstnHexRGB(0x6C, 0x69, 0x5F),
			highlight: tstnHexRGB(0xB8, 0xB4, 0xA6),
			crevice:   tstnHexRGB(0x2C, 0x2E, 0x2A),
			accent:    tstnHexRGB(0xDC, 0xDA, 0xD0),
		}
	case TexStonePresetDesertOchre:
		return tstnPalette{
			base:      tstnHexRGB(0xC5, 0x9B, 0x5B),
			secondary: tstnHexRGB(0x9A, 0x72, 0x3B),
			highlight: tstnHexRGB(0xDF, 0xC1, 0x85),
			crevice:   tstnHexRGB(0x4B, 0x34, 0x1A),
			accent:    tstnHexRGB(0xF0, 0xE1, 0xB9),
		}
	default: // TexStonePresetAlpineGranite
		return tstnPalette{
			base:      tstnHexRGB(0x7B, 0x81, 0x89),
			secondary: tstnHexRGB(0x59, 0x5F, 0x68),
			highlight: tstnHexRGB(0xA6, 0xAC, 0xB4),
			crevice:   tstnHexRGB(0x25, 0x29, 0x2F),
			accent:    tstnHexRGB(0xCA, 0xCF, 0xD6),
		}
	}
}

func tstnEval(p tstnParams, u, v float64) (tstnRGB, float64) {
	var col tstnRGB
	var hVal float64
	var ledgeAffinity float64

	switch p.mode {
	case TexStoneModeCanyon:
		col, hVal, ledgeAffinity = tstnEvalCanyon(p, u, v)
	case TexStoneModeBasalt:
		col, hVal, ledgeAffinity = tstnEvalBasalt(p, u, v)
	case TexStoneModeCave:
		col, hVal, ledgeAffinity = tstnEvalCave(p, u, v)
	default:
		col, hVal, ledgeAffinity = tstnEvalCliff(p, u, v)
	}

	if p.moss > 0 {
		col, hVal = tstnApplyMoss(p, u, v, col, hVal, ledgeAffinity)
	}
	return col, tstnClamp01(hVal)
}

// tstnEvalCliff synthesizes craggy fractured mountain cliff rock combining ridged
// periodic fBm ledges, angular Voronoi facets, and dark fracture seams.
func tstnEvalCliff(p tstnParams, u, v float64) (tstnRGB, float64, float64) {
	warpX := tstnFBM2D(u, v, p.scale, 3, 0.52, p.seed+101)
	warpY := tstnFBM2D(u, v, p.scale, 3, 0.52, p.seed+211)
	warpAmt := 0.045 * (0.6 + 0.6*p.sharpness)
	wu := tstnWrap01(u + (warpX*2.0-1.0)*warpAmt)
	wv := tstnWrap01(v + (warpY*2.0-1.0)*warpAmt)

	// Angular Voronoi rock blocks and fracture joints.
	d1, d2, cellID := tstnVoronoi2D(wu, wv, p.scale, p.seed+307)
	edgeDist := d2 - d1
	crackWidth := tstnLerp(0.14, 0.05, p.sharpness)
	crackMask := 1.0 - tstnSmoothstep(0.0, crackWidth, edgeDist)

	// Secondary smaller sub-facets.
	d1S, d2S, cellIDS := tstnVoronoi2D(wu, wv, p.scale*2, p.seed+419)
	subCrack := 1.0 - tstnSmoothstep(0.0, crackWidth*0.85, d2S-d1S)

	// Ridged periodic fBm for layered craggy cliff ledges.
	ridgeCoarse := tstnRidgedFBM2D(wu, wv, p.scale, 4, 0.54, p.seed+523)
	ledgeAniso := tstnRidgedAnisoFBM2D(wu, wv, p.scale, p.scale*2, 4, 0.50, p.seed+613)
	fineGrain := tstnFBM2D(u, v, p.scale*4, 3, 0.55, p.seed+709)

	// Faceted block elevation plus ridged ledges.
	facetBase := 0.35 + 0.45*cellID + 0.12*(cellIDS-0.5)
	ridgePow := tstnLerp(0.85, 1.75, p.sharpness)
	ridgeShape := math.Pow(tstnClamp01(0.55*ridgeCoarse+0.45*ledgeAniso), ridgePow)

	height := 0.46*facetBase + 0.44*ridgeShape + 0.10*fineGrain
	height -= 0.42*crackMask + 0.18*subCrack
	height = tstnClamp01(height)

	// Periodic vertical derivative estimate for upper-ledge lighting and moss affinity.
	dv := 0.006
	ledgeUp := tstnRidgedAnisoFBM2D(wu, tstnWrap01(wv-dv), p.scale, p.scale*2, 3, 0.50, p.seed+613)
	ledgeDown := tstnRidgedAnisoFBM2D(wu, tstnWrap01(wv+dv), p.scale, p.scale*2, 3, 0.50, p.seed+613)
	topLight := tstnClamp01(0.5 + (ledgeDown-ledgeUp)*5.5)

	// Rock body color with mineral tone variation across facets.
	col := tstnMixRGB(p.palette.secondary, p.palette.base, tstnSmoothstep(0.20, 0.78, height))
	col = tstnMixRGB(col, p.palette.highlight, tstnSmoothstep(0.55, 0.92, ridgeShape)*0.55*topLight)
	col = tstnMixRGB(col, p.palette.accent, tstnSmoothstep(0.74, 0.95, fineGrain)*0.24)

	// Darken fracture crevices and under-ledges.
	creviceAmt := tstnClamp01(crackMask*0.88 + subCrack*0.38)
	col = tstnMixRGB(col, p.palette.crevice, creviceAmt)
	col = tstnScaleRGB(col, 0.84+0.26*topLight)

	ledgeAffinity := tstnClamp01(0.65*topLight + 0.35*(1.0-crackMask)*tstnSmoothstep(0.30, 0.78, height))
	return col, height, ledgeAffinity
}

// tstnEvalCanyon synthesizes horizontally stratified sedimentary sandstone bands
// warped by gentle geological folds with vertical erosion fractures.
func tstnEvalCanyon(p tstnParams, u, v float64) (tstnRGB, float64, float64) {
	// Gentle geological folds warping the vertical stratum coordinate.
	foldCoarse := tstnAnisoNoise2D(u, v, p.scale, max(2, p.scale/2), p.seed+1103)
	foldDetail := tstnFBM2D(u, v, p.scale, 3, 0.50, p.seed+1213)
	foldAmp := 0.055 * (1.15 - 0.35*p.sharpness)
	wv := tstnWrap01(v + ((foldCoarse*0.65+foldDetail*0.35)*2.0-1.0)*foldAmp)

	// Multi-harmonic horizontal sedimentary strata with integer vertical periods.
	sPeriod := float64(p.scale)
	w1 := 0.5 + 0.5*math.Sin(wv*sPeriod*2.0*math.Pi)
	w2 := 0.5 + 0.5*math.Sin(wv*sPeriod*4.0*math.Pi+1.1)
	w3 := 0.5 + 0.5*math.Sin(wv*sPeriod*6.0*math.Pi+2.4)

	// Discrete geological bed variation via periodic 1D band interpolation.
	bandCount := p.scale * 3
	bandPos := wv * float64(bandCount)
	bIdx := int(math.Floor(bandPos))
	bFrac := bandPos - float64(bIdx)
	b0 := tstnHash1F(tstnMod(bIdx, bandCount), p.seed+1307)
	b1 := tstnHash1F(tstnMod(bIdx+1, bandCount), p.seed+1307)
	bedSharp := tstnLerp(0.18, 0.04, p.sharpness)
	bedBlend := tstnSmoothstep(0.5-bedSharp, 0.5+bedSharp, bFrac)
	bedVal := tstnLerp(b0, b1, bedBlend)

	// Bedding seams between harder and softer rock layers.
	seamDist := math.Abs(bFrac - 0.5)
	seamMask := 1.0 - tstnSmoothstep(0.0, tstnLerp(0.16, 0.05, p.sharpness), seamDist)
	seamMask *= 0.45 + 0.55*tstnHash1F(tstnMod(bIdx, bandCount), p.seed+1423)

	// Fine horizontal sandstone grain and occasional vertical erosion cracks.
	grain := tstnAnisoNoise2D(u, wv, p.scale*2, p.scale*8, p.seed+1511)
	vertCrackRaw := tstnRidgedAnisoFBM2D(u, v, p.scale*2, max(2, p.scale/2), 3, 0.52, p.seed+1609)
	vertCrack := math.Pow(tstnClamp01(vertCrackRaw), tstnLerp(4.2, 2.2, p.sharpness))

	stratum := tstnClamp01(0.42*bedVal + 0.28*w1 + 0.16*w2 + 0.14*w3)
	height := tstnClamp01(0.28 + 0.56*stratum + 0.10*(grain-0.5) - 0.34*seamMask - 0.28*vertCrack)

	// Color bands alternating between iron-rich secondary, warm base, and sunlit highlight/accent.
	var col tstnRGB
	if stratum < 0.35 {
		col = tstnMixRGB(p.palette.secondary, p.palette.base, stratum/0.35)
	} else if stratum < 0.72 {
		col = tstnMixRGB(p.palette.base, p.palette.highlight, (stratum-0.35)/0.37)
	} else {
		col = tstnMixRGB(p.palette.highlight, p.palette.accent, (stratum-0.72)/0.28)
	}
	col = tstnMixRGB(col, p.palette.secondary, (1.0-grain)*0.18)
	col = tstnMixRGB(col, p.palette.crevice, tstnClamp01(seamMask*0.72+vertCrack*0.68))

	// Ledges form along the upper edges of protruding horizontal strata.
	ledgeAffinity := tstnClamp01(tstnSmoothstep(0.45, 0.85, stratum)*(1.0-vertCrack) + 0.35*seamMask)
	return col, height, ledgeAffinity
}

// tstnEvalBasalt synthesizes volcanic hexagonal/polygonal columnar basalt rock
// with crisp stepped column tops and dark vertical joints.
func tstnEvalBasalt(p tstnParams, u, v float64) (tstnRGB, float64, float64) {
	// Subtle organic warp so columns feel volcanic rather than synthetic CAD hexes.
	warpX := tstnFBM2D(u, v, p.scale, 2, 0.5, p.seed+2111)
	warpY := tstnFBM2D(u, v, p.scale, 2, 0.5, p.seed+2207)
	warpAmt := 0.014 * (1.2 - 0.5*p.sharpness)
	wu := tstnWrap01(u + (warpX*2.0-1.0)*warpAmt)
	wv := tstnWrap01(v + (warpY*2.0-1.0)*warpAmt)

	// Staggered hexagonal Voronoi lattice with even vertical period for exact wrap-around.
	nx := p.scale
	ny := p.scale
	if ny%2 != 0 {
		ny++
	}
	jitter := tstnLerp(0.24, 0.11, p.sharpness)
	d1, d2, cellID, relX, relY := tstnHexVoronoi2D(wu, wv, nx, ny, jitter, p.seed+2309)

	// Crisp column bevels and deep dark joints between basalt columns.
	edgeDist := d2 - d1
	jointW := tstnLerp(0.11, 0.045, p.sharpness)
	bevelW := tstnLerp(0.26, 0.12, p.sharpness)
	jointMask := 1.0 - tstnSmoothstep(0.0, jointW, edgeDist)
	bevel := tstnSmoothstep(jointW, bevelW, edgeDist)

	// Stepped column heights with slight per-column surface tilt and fine volcanic pitting.
	colStep := 0.34 + 0.56*cellID
	tiltX := (tstnHash1F(int(cellID*9973), p.seed+2411)*2.0 - 1.0) * 0.10
	tiltY := (tstnHash1F(int(cellID*7919), p.seed+2503)*2.0 - 1.0) * 0.10
	surfaceMicro := tstnFBM2D(u, v, p.scale*4, 3, 0.55, p.seed+2609)

	topHeight := tstnClamp01(colStep + relX*tiltX + relY*tiltY + (surfaceMicro-0.5)*0.08)
	height := tstnClamp01(topHeight * (0.22 + 0.78*bevel) * (1.0 - 0.88*jointMask))

	// Directional rim light on beveled column edges and subtle sheen on raised tops.
	rimLight := tstnClamp01(0.5 - relY*0.9 - relX*0.35)
	col := tstnMixRGB(p.palette.secondary, p.palette.base, 0.25+0.75*cellID)
	col = tstnMixRGB(col, p.palette.highlight, (1.0-bevel)*0.45*rimLight+tstnSmoothstep(0.68, 0.94, topHeight)*0.28)
	col = tstnMixRGB(col, p.palette.accent, tstnSmoothstep(0.75, 0.96, surfaceMicro)*0.18)
	col = tstnMixRGB(col, p.palette.crevice, tstnClamp01(jointMask*0.92+(1.0-bevel)*0.25))

	// Moss settles in the joints and on flat column tops.
	ledgeAffinity := tstnClamp01(0.55*jointMask + 0.45*bevel*tstnSmoothstep(0.30, 0.85, topHeight))
	return col, height, ledgeAffinity
}

// tstnEvalCave synthesizes damp pitted karst limestone cave walls with vertical
// mineral drip streaks and subtle calcite sheen.
func tstnEvalCave(p tstnParams, u, v float64) (tstnRGB, float64, float64) {
	warpX := tstnFBM2D(u, v, p.scale, 3, 0.52, p.seed+3109)
	warpY := tstnFBM2D(u, v, p.scale, 3, 0.52, p.seed+3203)
	wu := tstnWrap01(u + (warpX*2.0-1.0)*0.04)
	wv := tstnWrap01(v + (warpY*2.0-1.0)*0.04)

	// Karst dissolution pits via inverted Voronoi cells at two scales.
	d1L, d2L, idL := tstnVoronoi2D(wu, wv, p.scale, p.seed+3307)
	d1S, _, idS := tstnVoronoi2D(wu, wv, p.scale*2, p.seed+3413)
	pitLarge := tstnSmoothstep(0.48, 0.08, d1L) * (0.45 + 0.55*idL)
	pitSmall := tstnSmoothstep(0.42, 0.06, d1S) * (0.40 + 0.60*idS)
	pitMask := tstnClamp01(0.68*pitLarge + 0.42*pitSmall)

	// Vertical mineral drip / flowstone streaks stretched along Y.
	dripCoarse := tstnAnisoNoise2D(wu, v, p.scale*3, max(2, p.scale/2), p.seed+3511)
	dripFine := tstnAnisoNoise2D(wu, v, p.scale*6, p.scale, p.seed+3607)
	dripStreak := tstnClamp01(0.62*dripCoarse + 0.38*dripFine)
	dripRidge := math.Pow(tstnClamp01(1.0-math.Abs(2.0*dripStreak-1.0)), tstnLerp(1.2, 2.6, p.sharpness))

	// Base damp limestone relief and subtle calcite rim sheen.
	wallNoise := tstnFBM2D(wu, wv, p.scale*2, 4, 0.54, p.seed+3709)
	rimFactor := tstnSmoothstep(0.05, 0.25, d2L-d1L)

	height := 0.58 + 0.24*wallNoise + 0.22*dripRidge - 0.52*pitMask
	height = tstnClamp01(height)

	col := tstnMixRGB(p.palette.secondary, p.palette.base, tstnSmoothstep(0.22, 0.78, height))
	// Flowstone mineral deposits and damp calcite sheen on raised drip ribs.
	calcite := tstnClamp01(dripRidge*0.72 + (1.0-rimFactor)*0.22)
	col = tstnMixRGB(col, p.palette.highlight, calcite*0.52)
	col = tstnMixRGB(col, p.palette.accent, math.Pow(calcite, 2.2)*0.48)
	// Dark wet dissolution pits.
	col = tstnMixRGB(col, p.palette.crevice, tstnClamp01(pitMask*0.82))

	ledgeAffinity := tstnClamp01(0.55*(1.0-pitMask) + 0.45*dripRidge)
	return col, height, ledgeAffinity
}

// tstnApplyMoss blends organic green moss and lichen onto upper horizontal ledges.
func tstnApplyMoss(p tstnParams, u, v float64, rockCol tstnRGB, rockH, ledgeAffinity float64) (tstnRGB, float64) {
	patchCoarse := tstnFBM2D(u, v, p.scale, 4, 0.55, p.seed+9001)
	patchFine := tstnFBM2D(u, v, p.scale*3, 3, 0.58, p.seed+9109)
	patch := 0.68*patchCoarse + 0.32*patchFine

	// Higher moss coverage lowers the patch threshold so moss spreads naturally from ledges.
	thresh := tstnLerp(0.74, 0.22, p.moss)
	coverage := tstnSmoothstep(thresh, math.Min(0.99, thresh+0.26), patch*0.65+ledgeAffinity*0.48)
	mask := tstnClamp01(coverage * math.Pow(p.moss, 0.65))

	mossDeep := tstnHexRGB(0x28, 0x4A, 0x1D)
	mossLush := tstnHexRGB(0x44, 0x6D, 0x2B)
	lichen := tstnHexRGB(0x6D, 0x82, 0x3D)

	mossCol := tstnMixRGB(mossDeep, mossLush, tstnSmoothstep(0.25, 0.78, patchFine))
	mossCol = tstnMixRGB(mossCol, lichen, tstnSmoothstep(0.68, 0.94, patchCoarse)*0.38)

	outCol := tstnMixRGB(rockCol, mossCol, mask*0.88)
	outH := tstnClamp01(rockH + mask*0.06*(0.5+patchFine))
	return outCol, outH
}

// tstnFBM2D evaluates strictly 2D-periodic fractional Brownian motion in [0, 1].
func tstnFBM2D(u, v float64, basePeriod, octaves int, persistence float64, seed int64) float64 {
	sum := 0.0
	amp := 1.0
	norm := 0.0
	period := basePeriod
	if period < 1 {
		period = 1
	}
	for oct := range octaves {
		n := tstnAnisoNoise2D(u, v, period, period, seed+int64(oct)*7919)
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

// tstnRidgedFBM2D evaluates strictly 2D-periodic ridged multifractal noise in [0, 1].
func tstnRidgedFBM2D(u, v float64, basePeriod, octaves int, persistence float64, seed int64) float64 {
	return tstnRidgedAnisoFBM2D(u, v, basePeriod, basePeriod, octaves, persistence, seed)
}

// tstnRidgedAnisoFBM2D evaluates strictly 2D-periodic anisotropic ridged multifractal noise in [0, 1].
func tstnRidgedAnisoFBM2D(u, v float64, periodX, periodY, octaves int, persistence float64, seed int64) float64 {
	sum := 0.0
	amp := 1.0
	norm := 0.0
	px := periodX
	py := periodY
	if px < 1 {
		px = 1
	}
	if py < 1 {
		py = 1
	}
	for oct := range octaves {
		n := tstnAnisoNoise2D(u, v, px, py, seed+int64(oct)*6271)
		r := 1.0 - math.Abs(2.0*n-1.0)
		sum += amp * r * r
		norm += amp
		amp *= persistence
		px *= 2
		py *= 2
	}
	if norm == 0 {
		return 0.0
	}
	return sum / norm
}

// tstnAnisoNoise2D evaluates strictly 2D-periodic quintic-interpolated value noise in [0, 1].
func tstnAnisoNoise2D(u, v float64, periodX, periodY int, seed int64) float64 {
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

	sx := tstnFade(fx)
	sy := tstnFade(fy)

	x0 := tstnMod(ix, periodX)
	x1 := tstnMod(ix+1, periodX)
	y0 := tstnMod(iy, periodY)
	y1 := tstnMod(iy+1, periodY)

	n00 := tstnHash2F(x0, y0, seed)
	n10 := tstnHash2F(x1, y0, seed)
	n01 := tstnHash2F(x0, y1, seed)
	n11 := tstnHash2F(x1, y1, seed)

	nx0 := tstnLerp(n00, n10, sx)
	nx1 := tstnLerp(n01, n11, sx)
	return tstnLerp(nx0, nx1, sy)
}

// tstnVoronoi2D evaluates strictly 2D-periodic Voronoi F1, F2 distances and nearest cell hash.
func tstnVoronoi2D(u, v float64, period int, seed int64) (d1, d2, cellID float64) {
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
		cy := tstnMod(iy+dy, period)
		for dx := -1; dx <= 1; dx++ {
			cx := tstnMod(ix+dx, period)
			ox := tstnHash2F(cx, cy, seed+17)
			oy := tstnHash2F(cx, cy, seed+53)
			px := float64(dx) + ox - fx
			py := float64(dy) + oy - fy
			dist := math.Hypot(px, py)
			if dist < d1 {
				d2 = d1
				d1 = dist
				cellID = tstnHash2F(cx, cy, seed+97)
			} else if dist < d2 {
				d2 = dist
			}
		}
	}
	return d1, d2, cellID
}

// tstnHexVoronoi2D evaluates a strictly 2D-periodic staggered hexagonal Voronoi lattice.
// ny must be even so the half-cell row stagger wraps seamlessly across v=0 and v=1.
func tstnHexVoronoi2D(u, v float64, nx, ny int, jitter float64, seed int64) (d1, d2, cellID, relX, relY float64) {
	if nx < 1 {
		nx = 1
	}
	if ny < 2 {
		ny = 2
	}
	if ny%2 != 0 {
		ny++
	}
	x := u*float64(nx) + 0.5
	y := v*float64(ny) + 0.5
	ix := int(math.Floor(x))
	iy := int(math.Floor(y))
	fx := x - float64(ix)
	fy := y - float64(iy)

	d1 = 1e9
	d2 = 1e9
	for dy := -1; dy <= 1; dy++ {
		row := iy + dy
		cy := tstnMod(row, ny)
		rowShift := 0.0
		if cy%2 == 1 {
			rowShift = 0.5
		}
		for dx := -2; dx <= 2; dx++ {
			cx := tstnMod(ix+dx, nx)
			ox := 0.5 + (tstnHash2F(cx, cy, seed+29)*2.0-1.0)*jitter
			oy := 0.5 + (tstnHash2F(cx, cy, seed+67)*2.0-1.0)*jitter
			px := float64(dx) + rowShift + ox - fx
			py := float64(dy) + oy - fy
			dist := math.Hypot(px, py)
			if dist < d1 {
				d2 = d1
				d1 = dist
				cellID = tstnHash2F(cx, cy, seed+113)
				relX = -px
				relY = -py
			} else if dist < d2 {
				d2 = dist
			}
		}
	}
	return d1, d2, cellID, relX, relY
}

func tstnSeamMAE(img *image.NRGBA) (horiz, vert float64) {
	w := img.Bounds().Dx()
	h := img.Bounds().Dy()
	var hSum, vSum float64
	for y := range h {
		oL := y * img.Stride
		oR := y*img.Stride + (w-1)*4
		hSum += math.Abs(float64(img.Pix[oL+0]) - float64(img.Pix[oR+0]))
		hSum += math.Abs(float64(img.Pix[oL+1]) - float64(img.Pix[oR+1]))
		hSum += math.Abs(float64(img.Pix[oL+2]) - float64(img.Pix[oR+2]))
	}
	bot := (h - 1) * img.Stride
	for x := range w {
		oT := x * 4
		oB := bot + x*4
		vSum += math.Abs(float64(img.Pix[oT+0]) - float64(img.Pix[oB+0]))
		vSum += math.Abs(float64(img.Pix[oT+1]) - float64(img.Pix[oB+1]))
		vSum += math.Abs(float64(img.Pix[oT+2]) - float64(img.Pix[oB+2]))
	}
	return hSum / (3.0 * 255.0 * float64(h)), vSum / (3.0 * 255.0 * float64(w))
}

func tstnHexRGB(r, g, b uint8) tstnRGB {
	return tstnRGB{float64(r) / 255.0, float64(g) / 255.0, float64(b) / 255.0}
}

func tstnMixRGB(a, b tstnRGB, t float64) tstnRGB {
	t = tstnClamp01(t)
	return tstnRGB{
		tstnLerp(a[0], b[0], t),
		tstnLerp(a[1], b[1], t),
		tstnLerp(a[2], b[2], t),
	}
}

func tstnScaleRGB(c tstnRGB, s float64) tstnRGB {
	return tstnRGB{
		tstnClamp01(c[0] * s),
		tstnClamp01(c[1] * s),
		tstnClamp01(c[2] * s),
	}
}

func tstnHash1F(x int, seed int64) float64 {
	return tstnHash2F(x, 0, seed)
}

func tstnHash2F(x, y int, seed int64) float64 {
	h := uint64(seed)*0x9e3779b97f4a7c15 ^ uint64(int64(x))*0xbf58476d1ce4e5b9 ^ uint64(int64(y))*0x94d049bb133111eb
	h ^= h >> 30
	h *= 0xbf58476d1ce4e5b9
	h ^= h >> 27
	h *= 0x94d049bb133111eb
	h ^= h >> 31
	return float64(h>>11) * (1.0 / (1 << 53))
}

func tstnFade(t float64) float64 {
	return t * t * t * (t*(t*6.0-15.0) + 10.0)
}

func tstnSmoothstep(edge0, edge1, x float64) float64 {
	if edge0 == edge1 {
		if x < edge0 {
			return 0
		}
		return 1
	}
	t := tstnClamp01((x - edge0) / (edge1 - edge0))
	return t * t * (3.0 - 2.0*t)
}

func tstnLerp(a, b, t float64) float64 {
	return a + (b-a)*t
}

func tstnMod(a, m int) int {
	r := a % m
	if r < 0 {
		r += m
	}
	return r
}

func tstnWrap01(v float64) float64 {
	v -= math.Floor(v)
	if v < 0 {
		v += 1.0
	}
	return v
}

func tstnClamp01(v float64) float64 {
	if v < 0 {
		return 0
	}
	if v > 1 {
		return 1
	}
	return v
}

func tstnQuantizeU8(v float64) uint8 {
	q := int(math.Round(tstnClamp01(v) * 255.0))
	if q < 0 {
		return 0
	}
	if q > 255 {
		return 255
	}
	return uint8(q)
}

func tstnRound6(v float64) float64 {
	return math.Round(v*1e6) / 1e6
}
