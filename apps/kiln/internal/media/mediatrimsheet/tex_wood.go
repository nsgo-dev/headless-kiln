package mediatrimsheet

import (
	"fmt"
	"image"
	"math"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediaexr"
)

// TexWoodPattern names a procedural wood grain or plank layout pattern.
type TexWoodPattern string

const (
	TexWoodPlanks      TexWoodPattern = "planks"
	TexWoodGrain       TexWoodPattern = "grain"
	TexWoodHerringbone TexWoodPattern = "herringbone"
	TexWoodEndgrain    TexWoodPattern = "endgrain"
)

// TexWoodPreset names a built-in wood species color palette.
type TexWoodPreset string

const (
	TexWoodOak       TexWoodPreset = "oak"
	TexWoodWalnut    TexWoodPreset = "walnut"
	TexWoodPine      TexWoodPreset = "pine"
	TexWoodCherry    TexWoodPreset = "cherry"
	TexWoodEbony     TexWoodPreset = "ebony"
	TexWoodWeathered TexWoodPreset = "weathered"
)

const (
	DefaultTexWoodWidth      = 512
	DefaultTexWoodHeight     = 512
	MinTexWoodDim            = 16
	MaxTexWoodDim            = 4096
	DefaultTexWoodPattern    = TexWoodPlanks
	DefaultTexWoodPreset     = TexWoodOak
	DefaultTexWoodPlanksX    = 2
	MinTexWoodPlanksX        = 1
	MaxTexWoodPlanksX        = 32
	DefaultTexWoodPlanksY    = 6
	MinTexWoodPlanksY        = 1
	MaxTexWoodPlanksY        = 64
	DefaultTexWoodRingScale  = 12.0
	MinTexWoodRingScale      = 1.0
	MaxTexWoodRingScale      = 100.0
	DefaultTexWoodDistortion = 2.5
	MinTexWoodDistortion     = 0.0
	MaxTexWoodDistortion     = 20.0
	DefaultTexWoodSeamWidth  = 0.03
	MinTexWoodSeamWidth      = 0.0
	MaxTexWoodSeamWidth      = 0.25
	DefaultTexWoodSeed       = int64(1)
)

// ListTexWoodPatterns returns all supported wood patterns in canonical order.
func ListTexWoodPatterns() []string {
	return []string{
		string(TexWoodPlanks),
		string(TexWoodGrain),
		string(TexWoodHerringbone),
		string(TexWoodEndgrain),
	}
}

// ParseTexWoodPattern validates and normalizes a wood pattern name.
func ParseTexWoodPattern(raw string) (TexWoodPattern, error) {
	p := TexWoodPattern(strings.ToLower(strings.TrimSpace(raw)))
	switch p {
	case TexWoodPlanks, TexWoodGrain, TexWoodHerringbone, TexWoodEndgrain:
		return p, nil
	default:
		return "", fmt.Errorf("unknown gen tex wood pattern %q (want %s)", raw, strings.Join(ListTexWoodPatterns(), ", "))
	}
}

// ListTexWoodPresets returns all supported wood species presets in canonical order.
func ListTexWoodPresets() []string {
	return []string{
		string(TexWoodOak),
		string(TexWoodWalnut),
		string(TexWoodPine),
		string(TexWoodCherry),
		string(TexWoodEbony),
		string(TexWoodWeathered),
	}
}

// ParseTexWoodPreset validates and normalizes a wood species preset name.
func ParseTexWoodPreset(raw string) (TexWoodPreset, error) {
	p := TexWoodPreset(strings.ToLower(strings.TrimSpace(raw)))
	switch p {
	case TexWoodOak, TexWoodWalnut, TexWoodPine, TexWoodCherry, TexWoodEbony, TexWoodWeathered:
		return p, nil
	default:
		return "", fmt.Errorf("unknown gen tex wood preset %q (want %s)", raw, strings.Join(ListTexWoodPresets(), ", "))
	}
}

// TexWoodOptions configures GenerateTexWood and GenerateTexWoodFile.
type TexWoodOptions struct {
	Width          int
	Height         int
	Pattern        TexWoodPattern
	Preset         TexWoodPreset
	PlanksX        int
	PlanksY        int
	RingScale      float64
	Distortion     float64
	SeamWidth      float64
	HeightMap      bool
	Seed           int64
	EarlywoodColor string
	LatewoodColor  string
	SeamColor      string
}

// DefaultTexWoodOptions returns TexWoodOptions populated with defaults.
func DefaultTexWoodOptions() TexWoodOptions {
	return TexWoodOptions{
		Width:      DefaultTexWoodWidth,
		Height:     DefaultTexWoodHeight,
		Pattern:    DefaultTexWoodPattern,
		Preset:     DefaultTexWoodPreset,
		PlanksX:    DefaultTexWoodPlanksX,
		PlanksY:    DefaultTexWoodPlanksY,
		RingScale:  DefaultTexWoodRingScale,
		Distortion: DefaultTexWoodDistortion,
		SeamWidth:  DefaultTexWoodSeamWidth,
		HeightMap:  false,
		Seed:       DefaultTexWoodSeed,
	}
}

// TexWoodReport summarizes a generated procedural wood texture.
type TexWoodReport struct {
	Output         string  `json:"output,omitempty"`
	Width          int     `json:"width"`
	Height         int     `json:"height"`
	Pattern        string  `json:"pattern"`
	Preset         string  `json:"preset"`
	HeightMap      bool    `json:"heightMap"`
	MeanLuminance  float64 `json:"meanLuminance"`
	ContrastStdDev float64 `json:"contrastStdDev"`
}

type twodPalette struct {
	earlywood [3]float64
	latewood  [3]float64
	seam      [3]float64
}

type twodParams struct {
	width      int
	height     int
	pattern    TexWoodPattern
	preset     TexWoodPreset
	planksX    int
	planksY    int
	ringScale  float64
	distortion float64
	seamWidth  float64
	heightMap  bool
	seed       int64
	palette    twodPalette
}

// GenerateTexWood synthesizes a procedural seamless wood grain, plank, parquet,
// or end-grain texture (or grayscale height/bump map when HeightMap is true).
func GenerateTexWood(opts TexWoodOptions) (*image.NRGBA, TexWoodReport, error) {
	p, err := twodResolveParams(opts)
	if err != nil {
		return nil, TexWoodReport{}, err
	}

	img := image.NewNRGBA(image.Rect(0, 0, p.width, p.height))
	invW := 1.0 / float64(p.width)
	invH := 1.0 / float64(p.height)

	lumaSum := 0.0
	lumaSqSum := 0.0

	for y := range p.height {
		v := (float64(y) + 0.5) * invH
		rowOff := y * img.Stride
		for x := range p.width {
			u := (float64(x) + 0.5) * invW
			rgb := twodEval(p, u, v)

			var r8, g8, b8 uint8
			if p.heightMap {
				gray := twodQuantizeU8(rgb[0])
				r8, g8, b8 = gray, gray, gray
			} else {
				r8 = twodQuantizeU8(rgb[0])
				g8 = twodQuantizeU8(rgb[1])
				b8 = twodQuantizeU8(rgb[2])
			}

			o := rowOff + x*4
			img.Pix[o+0] = r8
			img.Pix[o+1] = g8
			img.Pix[o+2] = b8
			img.Pix[o+3] = 255

			luma := (0.2126*float64(r8) + 0.7152*float64(g8) + 0.0722*float64(b8)) / 255.0
			lumaSum += luma
			lumaSqSum += luma * luma
		}
	}

	totalPx := float64(p.width * p.height)
	meanLuma := lumaSum / totalPx
	variance := lumaSqSum/totalPx - meanLuma*meanLuma
	if variance < 0 {
		variance = 0
	}

	report := TexWoodReport{
		Width:          p.width,
		Height:         p.height,
		Pattern:        string(p.pattern),
		Preset:         string(p.preset),
		HeightMap:      p.heightMap,
		MeanLuminance:  twodRound6(meanLuma),
		ContrastStdDev: twodRound6(math.Sqrt(variance)),
	}
	return img, report, nil
}

// GenerateTexWoodFile generates a procedural wood texture and writes it atomically as PNG.
func GenerateTexWoodFile(outPath string, opts TexWoodOptions) (TexWoodReport, error) {
	if strings.TrimSpace(outPath) == "" {
		return TexWoodReport{}, fmt.Errorf("media: output path is required")
	}
	img, report, err := GenerateTexWood(opts)
	if err != nil {
		return TexWoodReport{}, err
	}
	dir := filepath.Dir(outPath)
	if dir != "" && dir != "." {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return TexWoodReport{}, fmt.Errorf("media: create output directory %s: %w", dir, err)
		}
	}
	if err := mediaexr.WritePNG(outPath, img); err != nil {
		return TexWoodReport{}, err
	}
	report.Output = outPath
	return report, nil
}

func twodResolveParams(opts TexWoodOptions) (twodParams, error) {
	w := opts.Width
	if w == 0 {
		w = DefaultTexWoodWidth
	}
	if w < MinTexWoodDim || w > MaxTexWoodDim {
		return twodParams{}, fmt.Errorf("media: width must be between %d and %d, got %d", MinTexWoodDim, MaxTexWoodDim, w)
	}

	h := opts.Height
	if h == 0 {
		h = DefaultTexWoodHeight
	}
	if h < MinTexWoodDim || h > MaxTexWoodDim {
		return twodParams{}, fmt.Errorf("media: height must be between %d and %d, got %d", MinTexWoodDim, MaxTexWoodDim, h)
	}

	pattern := opts.Pattern
	if strings.TrimSpace(string(pattern)) == "" {
		pattern = DefaultTexWoodPattern
	}
	pattern, err := ParseTexWoodPattern(string(pattern))
	if err != nil {
		return twodParams{}, fmt.Errorf("media: %w", err)
	}

	preset := opts.Preset
	if strings.TrimSpace(string(preset)) == "" {
		preset = DefaultTexWoodPreset
	}
	preset, err = ParseTexWoodPreset(string(preset))
	if err != nil {
		return twodParams{}, fmt.Errorf("media: %w", err)
	}

	planksX := opts.PlanksX
	if planksX == 0 {
		planksX = DefaultTexWoodPlanksX
	}
	if planksX < MinTexWoodPlanksX || planksX > MaxTexWoodPlanksX {
		return twodParams{}, fmt.Errorf("media: planks-x must be between %d and %d, got %d", MinTexWoodPlanksX, MaxTexWoodPlanksX, planksX)
	}

	planksY := opts.PlanksY
	if planksY == 0 {
		planksY = DefaultTexWoodPlanksY
	}
	if planksY < MinTexWoodPlanksY || planksY > MaxTexWoodPlanksY {
		return twodParams{}, fmt.Errorf("media: planks-y must be between %d and %d, got %d", MinTexWoodPlanksY, MaxTexWoodPlanksY, planksY)
	}

	ringScale := opts.RingScale
	if ringScale == 0 {
		ringScale = DefaultTexWoodRingScale
	}
	if math.IsNaN(ringScale) || math.IsInf(ringScale, 0) || ringScale < MinTexWoodRingScale || ringScale > MaxTexWoodRingScale {
		return twodParams{}, fmt.Errorf("media: rings must be between %g and %g, got %v", MinTexWoodRingScale, MaxTexWoodRingScale, ringScale)
	}

	distortion := opts.Distortion
	if math.IsNaN(distortion) || math.IsInf(distortion, 0) || distortion < MinTexWoodDistortion || distortion > MaxTexWoodDistortion {
		return twodParams{}, fmt.Errorf("media: distortion must be between %g and %g, got %v", MinTexWoodDistortion, MaxTexWoodDistortion, distortion)
	}

	seamWidth := opts.SeamWidth
	if math.IsNaN(seamWidth) || math.IsInf(seamWidth, 0) || seamWidth < MinTexWoodSeamWidth || seamWidth > MaxTexWoodSeamWidth {
		return twodParams{}, fmt.Errorf("media: seam must be between %g and %g, got %v", MinTexWoodSeamWidth, MaxTexWoodSeamWidth, seamWidth)
	}

	defEarly, defLate, defSeam := twodPresetHex(preset)
	earlyHex := strings.TrimSpace(opts.EarlywoodColor)
	if earlyHex == "" {
		earlyHex = defEarly
	}
	earlyRGB, err := twodParseHexRGB(earlyHex)
	if err != nil {
		return twodParams{}, fmt.Errorf("media: earlywood color: %w", err)
	}

	lateHex := strings.TrimSpace(opts.LatewoodColor)
	if lateHex == "" {
		lateHex = defLate
	}
	lateRGB, err := twodParseHexRGB(lateHex)
	if err != nil {
		return twodParams{}, fmt.Errorf("media: latewood color: %w", err)
	}

	seamHex := strings.TrimSpace(opts.SeamColor)
	if seamHex == "" {
		seamHex = defSeam
	}
	seamRGB, err := twodParseHexRGB(seamHex)
	if err != nil {
		return twodParams{}, fmt.Errorf("media: seam color: %w", err)
	}

	return twodParams{
		width:      w,
		height:     h,
		pattern:    pattern,
		preset:     preset,
		planksX:    planksX,
		planksY:    planksY,
		ringScale:  ringScale,
		distortion: distortion,
		seamWidth:  seamWidth,
		heightMap:  opts.HeightMap,
		seed:       opts.Seed,
		palette: twodPalette{
			earlywood: earlyRGB,
			latewood:  lateRGB,
			seam:      seamRGB,
		},
	}, nil
}

func twodPresetHex(preset TexWoodPreset) (earlywood, latewood, seam string) {
	switch preset {
	case TexWoodWalnut:
		return "#7d563c", "#3e2618", "#1a0f0a"
	case TexWoodPine:
		return "#e4c48e", "#b88649", "#4a341c"
	case TexWoodCherry:
		return "#b96b45", "#732e1a", "#2b1109"
	case TexWoodEbony:
		return "#3d3531", "#181413", "#080707"
	case TexWoodWeathered:
		return "#9c9689", "#635e54", "#282622"
	default: // TexWoodOak
		return "#c89d66", "#8b5a2b", "#2c1b0e"
	}
}

func twodEval(p twodParams, u, v float64) [3]float64 {
	u = u - math.Floor(u)
	v = v - math.Floor(v)

	switch p.pattern {
	case TexWoodGrain:
		return twodEvalGrain(p, u, v)
	case TexWoodHerringbone:
		return twodEvalHerringbone(p, u, v)
	case TexWoodEndgrain:
		return twodEvalEndgrain(p, u, v)
	default: // TexWoodPlanks
		return twodEvalPlanks(p, u, v)
	}
}

// twodEvalGrain synthesizes continuous strictly 2D-periodic longitudinal timber grain.
func twodEvalGrain(p twodParams, u, v float64) [3]float64 {
	ringCount := math.Max(1.0, math.Round(p.ringScale))
	ringFac, fiber := twodLongitudinalGrain(u, v, ringCount, p.distortion, p.seed)

	if p.heightMap {
		h := twodClamp01(0.58 + 0.24*ringFac + 0.08*fiber)
		return [3]float64{h, h, h}
	}

	col := twodMixWoodColor(p.palette, ringFac, fiber, 0.0, 0.0)
	return col
}

// twodEvalPlanks synthesizes staggered horizontal floorboards with per-plank tone variation,
// beveled seam grooves, nail-head hints, and independent grain phase per board.
func twodEvalPlanks(p twodParams, u, v float64) [3]float64 {
	fy := v * float64(p.planksY)
	rowRaw := int(math.Floor(fy))
	row := twodMod(rowRaw, p.planksY)
	ly := fy - float64(rowRaw)

	// Running-bond stagger plus deterministic per-row shift, wrapped modulo planksX.
	rowStagger := 0.5*float64(row%2) + 0.28*(twodHash1F(row, p.seed+31)-0.5)
	fx := u*float64(p.planksX) + rowStagger
	colRaw := int(math.Floor(fx))
	col := twodMod(colRaw, p.planksX)
	lx := fx - float64(colRaw)

	// Per-plank deterministic traits.
	plankSeed := p.seed + int64(col*7919+row*104729)
	phaseU := twodHash2F(col, row, p.seed+101)
	phaseV := twodHash2F(col, row, p.seed+211)
	toneShift := (twodHash2F(col, row, p.seed+307) - 0.5) * 0.24
	warmShift := (twodHash2F(col, row, p.seed+401) - 0.5) * 0.08
	ringMult := 0.85 + 0.30*twodHash2F(col, row, p.seed+509)
	heightBias := (twodHash2F(col, row, p.seed+613) - 0.5) * 0.06

	// Grain coordinates strictly periodic per plank so planks crossing u=0/1 stay seamless.
	gu := lx + phaseU
	gu -= math.Floor(gu)
	gv := ly + phaseV
	gv -= math.Floor(gv)
	ringCount := math.Max(1.0, math.Round(p.ringScale*ringMult/math.Max(1.0, float64(p.planksY)*0.35)))
	ringFac, fiber := twodLongitudinalGrain(gu, gv, ringCount, p.distortion, plankSeed)

	// Beveled seam groove distance in normalized UV space for uniform joint thickness.
	pw := 1.0 / float64(p.planksX)
	ph := 1.0 / float64(p.planksY)
	cellScale := math.Min(pw, ph)
	distX := math.Min(lx, 1.0-lx) * pw
	distY := math.Min(ly, 1.0-ly) * ph
	minDist := math.Min(distX, distY)

	grooveFac, bevelFac := twodSeamProfile(minDist, p.seamWidth*cellScale)

	// Subtle recessed nail-head hints near both ends of each plank.
	nailFac := twodPlankNailFactor(lx, ly, pw, ph)

	if p.heightMap {
		faceH := 0.72 + heightBias + 0.14*ringFac + 0.05*fiber
		bevelH := faceH * (1.0 - 0.22*bevelFac)
		seamH := 0.08
		h := twodLerp(bevelH, seamH, grooveFac)
		h = twodLerp(h, 0.34, nailFac*0.75)
		h = twodClamp01(h)
		return [3]float64{h, h, h}
	}

	colRGB := twodMixWoodColor(p.palette, ringFac, fiber, toneShift, warmShift)
	// Subtle edge darkening on the bevel before the dark seam groove.
	bevelDark := 1.0 - 0.18*bevelFac
	colRGB[0] = twodLerp(colRGB[0]*bevelDark, p.palette.seam[0], grooveFac)
	colRGB[1] = twodLerp(colRGB[1]*bevelDark, p.palette.seam[1], grooveFac)
	colRGB[2] = twodLerp(colRGB[2]*bevelDark, p.palette.seam[2], grooveFac)

	// Blend nail-head hint (darkened iron-toned recess).
	if nailFac > 0 {
		nailRGB := [3]float64{
			p.palette.seam[0] * 0.75,
			p.palette.seam[1] * 0.75,
			p.palette.seam[2] * 0.78,
		}
		colRGB[0] = twodLerp(colRGB[0], nailRGB[0], nailFac*0.65)
		colRGB[1] = twodLerp(colRGB[1], nailRGB[1], nailFac*0.65)
		colRGB[2] = twodLerp(colRGB[2], nailRGB[2], nailFac*0.65)
	}
	return colRGB
}

// twodEvalHerringbone synthesizes a strictly 2D-periodic 45-degree herringbone parquet pattern.
func twodEvalHerringbone(p twodParams, u, v float64) [3]float64 {
	const blockLen = 3
	// Choose an integer repeat count so rotated coordinates tile seamlessly on [0, 1)^2.
	reps := (p.planksX + p.planksY) / 4
	if reps < 1 {
		reps = 1
	}
	gridPeriod := 2 * blockLen * reps
	scale := float64(gridPeriod)

	rx := (u + v) * scale
	ry := (u - v) * scale

	ix := int(math.Floor(rx))
	iy := int(math.Floor(ry))
	fx := rx - float64(ix)
	fy := ry - float64(iy)

	period := 2 * blockLen
	d := twodMod(ix-iy, period)

	var bx, by int
	var along, across float64
	if d < blockLen {
		// Horizontal block in rotated lattice.
		bx = twodMod(ix-d, gridPeriod)
		by = twodMod(iy, gridPeriod)
		along = (float64(d) + fx) / float64(blockLen)
		across = fy
	} else {
		// Vertical block in rotated lattice.
		seg := period - 1 - d
		bx = twodMod(ix, gridPeriod)
		by = twodMod(iy-seg, gridPeriod)
		along = (float64(seg) + fy) / float64(blockLen)
		across = fx
	}

	tileSeed := p.seed + int64(bx*13159+by*52697)
	phaseU := twodHash2F(bx, by, p.seed+701)
	phaseV := twodHash2F(bx, by, p.seed+809)
	toneShift := (twodHash2F(bx, by, p.seed+907) - 0.5) * 0.26
	warmShift := (twodHash2F(bx, by, p.seed+1009) - 0.5) * 0.08
	heightBias := (twodHash2F(bx, by, p.seed+1103) - 0.5) * 0.05

	gu := along + phaseU
	gu -= math.Floor(gu)
	gv := across + phaseV
	gv -= math.Floor(gv)
	ringCount := math.Max(1.0, math.Round(p.ringScale*0.35))
	ringFac, fiber := twodLongitudinalGrain(gu, gv, ringCount, p.distortion, tileSeed)

	// Uniform seam distance in lattice units (block is blockLen x 1).
	distAlong := math.Min(along, 1.0-along) * float64(blockLen)
	distAcross := math.Min(across, 1.0-across)
	minDist := math.Min(distAlong, distAcross)
	grooveFac, bevelFac := twodSeamProfile(minDist, p.seamWidth*1.4)

	if p.heightMap {
		faceH := 0.72 + heightBias + 0.14*ringFac + 0.05*fiber
		bevelH := faceH * (1.0 - 0.22*bevelFac)
		h := twodClamp01(twodLerp(bevelH, 0.08, grooveFac))
		return [3]float64{h, h, h}
	}

	colRGB := twodMixWoodColor(p.palette, ringFac, fiber, toneShift, warmShift)
	bevelDark := 1.0 - 0.20*bevelFac
	colRGB[0] = twodLerp(colRGB[0]*bevelDark, p.palette.seam[0], grooveFac)
	colRGB[1] = twodLerp(colRGB[1]*bevelDark, p.palette.seam[1], grooveFac)
	colRGB[2] = twodLerp(colRGB[2]*bevelDark, p.palette.seam[2], grooveFac)
	return colRGB
}

// twodEvalEndgrain synthesizes a concentric tree-ring cross-section with radial medullary rays.
func twodEvalEndgrain(p twodParams, u, v float64) [3]float64 {
	// Slight seed-driven pith offset near the center.
	cx := 0.5 + 0.04*(twodHash1F(1, p.seed+43)-0.5)
	cy := 0.5 + 0.04*(twodHash1F(2, p.seed+97)-0.5)
	dx := u - cx
	dy := v - cy
	r := math.Hypot(dx, dy)
	theta := math.Atan2(dy, dx)

	// Organic ring wobble from periodic fBm.
	warp := twodPeriodicFBM(u, v, 4, 4, 4, p.seed+1201)
	angWarp := 0.02 * math.Sin(3.0*theta+twodHash1F(3, p.seed+123)*2.0*math.Pi)
	rWarped := r + (warp*0.045+angWarp)*(p.distortion/2.5)
	if rWarped < 0 {
		rWarped = 0
	}

	phase := rWarped * p.ringScale * 2.0 * math.Pi * 2.0
	s := 0.5 + 0.5*math.Sin(phase+0.25*math.Sin(2.0*phase))
	ringFac := math.Pow(s, 2.0)

	// Radial medullary rays radiating from the pith.
	rayAngle := (theta + math.Pi) / (2.0 * math.Pi) // [0, 1)
	rayNoise := twodPeriodicFBM(rayAngle, r*1.5, 48, 4, 2, p.seed+1409)
	rayStrength := twodSmoothstep(0.03, 0.14, r) * twodClamp01(0.5+0.5*rayNoise)
	rayHighlight := math.Pow(rayStrength, 3.0) * 0.25

	// Subtle radial heartwood darkening and pith core.
	heartwood := -0.10 * (1.0 - twodSmoothstep(0.05, 0.36, r))
	pithMask := 1.0 - twodSmoothstep(0.008, 0.026, r)

	// Fine cellular end-grain pores.
	pores := twodPeriodicFBM(u, v, 32, 32, 2, p.seed+1601)

	if p.heightMap {
		h := 0.56 + 0.26*ringFac + 0.06*rayHighlight + 0.05*pores - 0.18*pithMask
		h = twodClamp01(h)
		return [3]float64{h, h, h}
	}

	colRGB := twodMixWoodColor(p.palette, ringFac, pores*0.6, heartwood+rayHighlight*0.5, 0.0)
	if pithMask > 0 {
		colRGB[0] = twodLerp(colRGB[0], p.palette.seam[0], pithMask*0.75)
		colRGB[1] = twodLerp(colRGB[1], p.palette.seam[1], pithMask*0.75)
		colRGB[2] = twodLerp(colRGB[2], p.palette.seam[2], pithMask*0.75)
	}
	return colRGB
}

// twodLongitudinalGrain computes strictly periodic annual ring factor [0, 1] and fiber streak [-1, 1].
func twodLongitudinalGrain(u, v, ringCount, distortion float64, seed int64) (ringFac, fiber float64) {
	// Anisotropic periodic fBm stretched along X (longitudinal grain direction).
	turb := twodPeriodicFBM(u, v, 2, 6, 4, seed+17)
	fineTurb := twodPeriodicFBM(u, v, 6, 18, 2, seed+59)

	// Subtle longitudinal cathedral wave, periodic in u.
	wave := 0.12 * math.Sin(2.0*math.Pi*u+twodHash1F(7, seed+83)*2.0*math.Pi)

	// Phase advances by an exact integer multiple of 2*Pi across v in [0, 1).
	phase := (v*ringCount + distortion*(0.32*turb+0.06*fineTurb) + wave) * 2.0 * math.Pi
	base := 0.5 + 0.5*math.Sin(phase+0.22*math.Sin(2.0*phase))
	ringFac = math.Pow(base, 2.2)

	// Fine high-frequency longitudinal wood fibers / vessels.
	fiber = twodPeriodicFBM(u, v, 4, 48, 2, seed+293)
	return ringFac, fiber
}

// twodSeamProfile returns (grooveFac, bevelFac) in [0, 1] from distance to a plank edge.
func twodSeamProfile(dist, seamUV float64) (grooveFac, bevelFac float64) {
	if seamUV <= 1e-9 {
		return 0, 0
	}
	grooveEdge := seamUV * 0.45
	bevelEdge := seamUV * 1.35
	if dist < grooveEdge {
		grooveFac = 1.0 - twodSmoothstep(grooveEdge*0.45, grooveEdge, dist)
	}
	if dist < bevelEdge {
		bevelFac = 1.0 - twodSmoothstep(grooveEdge*0.5, bevelEdge, dist)
	}
	return grooveFac, bevelFac
}

// twodPlankNailFactor returns a [0, 1] mask for subtle nail-head hints near plank ends.
func twodPlankNailFactor(lx, ly, pw, ph float64) float64 {
	// Place two small nails near each end of the plank (4 total per board).
	endX := 0.045
	dxL := math.Abs(lx-endX) * pw
	dxR := math.Abs(lx-(1.0-endX)) * pw
	dx := math.Min(dxL, dxR)

	dy1 := math.Abs(ly-0.24) * ph
	dy2 := math.Abs(ly-0.76) * ph
	dy := math.Min(dy1, dy2)

	dist := math.Hypot(dx, dy)
	radius := math.Min(pw, ph) * 0.022
	if radius <= 1e-6 || dist >= radius*1.6 {
		return 0
	}
	return 1.0 - twodSmoothstep(radius*0.55, radius*1.45, dist)
}

func twodMixWoodColor(pal twodPalette, ringFac, fiber, toneShift, warmShift float64) [3]float64 {
	r := twodLerp(pal.earlywood[0], pal.latewood[0], ringFac)
	g := twodLerp(pal.earlywood[1], pal.latewood[1], ringFac)
	b := twodLerp(pal.earlywood[2], pal.latewood[2], ringFac)

	fiberMod := fiber * 0.055
	scale := 1.0 + toneShift
	return [3]float64{
		twodClamp01(r*scale + fiberMod + warmShift*0.5),
		twodClamp01(g*scale + fiberMod*0.9),
		twodClamp01(b*scale + fiberMod*0.75 - warmShift*0.4),
	}
}

// twodPeriodicFBM evaluates multi-octave strictly 2D-periodic value noise in [-1, 1].
func twodPeriodicFBM(u, v float64, baseFreqX, baseFreqY, octaves int, seed int64) float64 {
	sum := 0.0
	amp := 0.5
	norm := 0.0
	fx := baseFreqX
	fy := baseFreqY
	for i := range octaves {
		n := twodPeriodicNoise(u, v, fx, fy, seed+int64(i)*997)
		sum += (n*2.0 - 1.0) * amp
		norm += amp
		amp *= 0.5
		fx *= 2
		fy *= 2
	}
	if norm == 0 {
		return 0
	}
	return sum / norm
}

// twodPeriodicNoise evaluates smooth 2D value noise strictly periodic on [0, 1)^2.
func twodPeriodicNoise(u, v float64, freqX, freqY int, seed int64) float64 {
	x := u * float64(freqX)
	y := v * float64(freqY)
	ix0 := int(math.Floor(x))
	iy0 := int(math.Floor(y))
	tx := x - float64(ix0)
	ty := y - float64(iy0)

	// Quintic fade curve for C2 continuity across lattice cells.
	sx := tx * tx * tx * (tx*(tx*6.0-15.0) + 10.0)
	sy := ty * ty * ty * (ty*(ty*6.0-15.0) + 10.0)

	x0 := twodMod(ix0, freqX)
	x1 := twodMod(ix0+1, freqX)
	y0 := twodMod(iy0, freqY)
	y1 := twodMod(iy0+1, freqY)

	v00 := twodHash2F(x0, y0, seed)
	v10 := twodHash2F(x1, y0, seed)
	v01 := twodHash2F(x0, y1, seed)
	v11 := twodHash2F(x1, y1, seed)

	nx0 := twodLerp(v00, v10, sx)
	nx1 := twodLerp(v01, v11, sx)
	return twodLerp(nx0, nx1, sy)
}

func twodHash1F(x int, seed int64) float64 {
	return twodHash2F(x, 0, seed)
}

func twodHash2F(x, y int, seed int64) float64 {
	h := uint64(0x6a09e667f3bcc909) ^ uint64(seed)*0x9e3779b97f4a7c15 ^ uint64(int64(x))*0xbf58476d1ce4e5b9 ^ uint64(int64(y))*0x94d049bb133111eb
	h ^= h >> 30
	h *= 0xbf58476d1ce4e5b9
	h ^= h >> 27
	h *= 0x94d049bb133111eb
	h ^= h >> 31
	return float64(h>>11) * (1.0 / (1 << 53))
}

func twodParseHexRGB(s string) ([3]float64, error) {
	raw := strings.TrimPrefix(strings.TrimSpace(s), "#")
	if len(raw) == 3 {
		raw = string([]byte{raw[0], raw[0], raw[1], raw[1], raw[2], raw[2]})
	}
	if len(raw) != 6 {
		return [3]float64{}, fmt.Errorf("invalid hex color %q (want #RRGGBB)", s)
	}
	v, err := strconv.ParseUint(raw, 16, 32)
	if err != nil {
		return [3]float64{}, fmt.Errorf("invalid hex color %q: %w", s, err)
	}
	return [3]float64{
		float64((v>>16)&0xff) / 255.0,
		float64((v>>8)&0xff) / 255.0,
		float64(v&0xff) / 255.0,
	}, nil
}

func twodSmoothstep(edge0, edge1, x float64) float64 {
	if edge1 <= edge0 {
		if x < edge0 {
			return 0
		}
		return 1
	}
	t := twodClamp01((x - edge0) / (edge1 - edge0))
	return t * t * (3.0 - 2.0*t)
}

func twodMod(a, m int) int {
	r := a % m
	if r < 0 {
		r += m
	}
	return r
}

func twodClamp01(v float64) float64 {
	if v < 0 {
		return 0
	}
	if v > 1 {
		return 1
	}
	return v
}

func twodLerp(a, b, t float64) float64 {
	return a + (b-a)*t
}

func twodQuantizeU8(v float64) uint8 {
	return uint8(math.Round(twodClamp01(v) * 255.0))
}

func twodRound6(v float64) float64 {
	return math.Round(v*1e6) / 1e6
}
