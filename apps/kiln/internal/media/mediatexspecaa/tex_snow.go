package mediatexspecaa

import (
	"fmt"
	"image"
	"math"
	"os"
	"path/filepath"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediaexr"
)

// TexSnowMode names a procedural winter snow surface synthesis mode.
type TexSnowMode string

const (
	TexSnowPowder TexSnowMode = "powder"
	TexSnowDrifts TexSnowMode = "drifts"
	TexSnowPacked TexSnowMode = "packed"
	TexSnowSlush  TexSnowMode = "slush"
)

// TexSnowPreset names a lighting and color palette preset for procedural snow.
type TexSnowPreset string

const (
	TexSnowPresetAlpineBlue   TexSnowPreset = "alpine-blue"
	TexSnowPresetSunsetPink   TexSnowPreset = "sunset-pink"
	TexSnowPresetOvercastGray TexSnowPreset = "overcast-gray"
	TexSnowPresetArcticTeal   TexSnowPreset = "arctic-teal"
	TexSnowPresetUrbanSlush   TexSnowPreset = "urban-slush"
)

const (
	DefaultTexSnowMode    = TexSnowPowder
	DefaultTexSnowPreset  = TexSnowPresetAlpineBlue
	DefaultTexSnowWidth   = 512
	DefaultTexSnowHeight  = 512
	MinTexSnowDim         = 16
	MaxTexSnowDim         = 4096
	DefaultTexSnowScale   = 6
	MinTexSnowScale       = 2
	MaxTexSnowScale       = 32
	DefaultTexSnowSparkle = 0.3
	MinTexSnowSparkle     = 0.0
	MaxTexSnowSparkle     = 1.0
	DefaultTexSnowDepth   = 0.5
	MinTexSnowDepth       = 0.05
	MaxTexSnowDepth       = 1.0
	DefaultTexSnowSeed    = int64(1)
)

const tsnwTwoPi = 2.0 * math.Pi

// ListTexSnowModes returns all supported texsnow mode names in canonical order.
func ListTexSnowModes() []string {
	return []string{
		string(TexSnowPowder),
		string(TexSnowDrifts),
		string(TexSnowPacked),
		string(TexSnowSlush),
	}
}

// ParseTexSnowMode validates and normalizes a texsnow mode name.
func ParseTexSnowMode(raw string) (TexSnowMode, error) {
	m := TexSnowMode(strings.ToLower(strings.TrimSpace(raw)))
	switch m {
	case TexSnowPowder, TexSnowDrifts, TexSnowPacked, TexSnowSlush:
		return m, nil
	default:
		return "", fmt.Errorf("unknown gen tex snow mode %q (want %s)", raw, strings.Join(ListTexSnowModes(), ", "))
	}
}

// ListTexSnowPresets returns all supported texsnow preset names in canonical order.
func ListTexSnowPresets() []string {
	return []string{
		string(TexSnowPresetAlpineBlue),
		string(TexSnowPresetSunsetPink),
		string(TexSnowPresetOvercastGray),
		string(TexSnowPresetArcticTeal),
		string(TexSnowPresetUrbanSlush),
	}
}

// ParseTexSnowPreset validates and normalizes a texsnow preset name.
func ParseTexSnowPreset(raw string) (TexSnowPreset, error) {
	p := TexSnowPreset(strings.ToLower(strings.TrimSpace(raw)))
	switch p {
	case TexSnowPresetAlpineBlue, TexSnowPresetSunsetPink, TexSnowPresetOvercastGray,
		TexSnowPresetArcticTeal, TexSnowPresetUrbanSlush:
		return p, nil
	default:
		return "", fmt.Errorf("unknown gen tex snow preset %q (want %s)", raw, strings.Join(ListTexSnowPresets(), ", "))
	}
}

// TexSnowOptions configures GenerateTexSnow and GenerateTexSnowFile.
// Zero-value fields use defaults; set SparkleSet to explicitly pass Sparkle=0.
type TexSnowOptions struct {
	Width      int
	Height     int
	Mode       TexSnowMode
	Preset     TexSnowPreset
	Scale      int
	Sparkle    float64
	SparkleSet bool
	Depth      float64
	HeightMap  bool
	Seed       int64
}

// DefaultTexSnowOptions returns TexSnowOptions populated with defaults.
func DefaultTexSnowOptions() TexSnowOptions {
	return TexSnowOptions{
		Width:      DefaultTexSnowWidth,
		Height:     DefaultTexSnowHeight,
		Mode:       DefaultTexSnowMode,
		Preset:     DefaultTexSnowPreset,
		Scale:      DefaultTexSnowScale,
		Sparkle:    DefaultTexSnowSparkle,
		SparkleSet: true,
		Depth:      DefaultTexSnowDepth,
		Seed:       DefaultTexSnowSeed,
	}
}

// TexSnowReport summarizes a generated seamless tileable procedural snow texture.
type TexSnowReport struct {
	Output           string  `json:"output,omitempty"`
	Width            int     `json:"width"`
	Height           int     `json:"height"`
	Mode             string  `json:"mode"`
	Preset           string  `json:"preset"`
	Scale            int     `json:"scale"`
	SparklePixels    int     `json:"sparklePixels"`
	HeightMap        bool    `json:"heightMap"`
	MeanLuminance    float64 `json:"meanLuminance"`
	SeamlessEdgeDiff float64 `json:"seamlessEdgeDiff"`
}

type tsnwPalette struct {
	crest     [3]float64
	mid       [3]float64
	trough    [3]float64
	deep      [3]float64
	glint     [3]float64
	slushDark [3]float64
	slushMid  [3]float64
}

type tsnwParams struct {
	width     int
	height    int
	mode      TexSnowMode
	preset    TexSnowPreset
	palette   tsnwPalette
	scale     int
	sparkle   float64
	depth     float64
	heightMap bool
	seed      int64
}

type tsnwSurfaceSample struct {
	height    float64
	trough    float64
	compact   float64
	slushWet  float64
	microFine float64
}

type tsnwVoronoiSample struct {
	f1     float64
	f2     float64
	edge   float64
	cellID float64
	dx     float64
	dy     float64
}

// GenerateTexSnow synthesizes a strictly 2D-periodic seamless tileable winter snow PBR texture
// (albedo with ambient shadow troughs and optional crystalline micro-sparkle glints, or grayscale height map).
func GenerateTexSnow(opts TexSnowOptions) (*image.NRGBA, TexSnowReport, error) {
	p, err := tsnwResolve(opts)
	if err != nil {
		return nil, TexSnowReport{}, err
	}

	img := image.NewNRGBA(image.Rect(0, 0, p.width, p.height))
	invW := 1.0 / float64(p.width)
	invH := 1.0 / float64(p.height)

	// Precompute height buffer so directional relief gradients use exact periodic neighbors.
	total := p.width * p.height
	heights := make([]float64, total)
	samples := make([]tsnwSurfaceSample, total)

	for y := range p.height {
		v := (float64(y) + 0.5) * invH
		rowIdx := y * p.width
		for x := range p.width {
			u := (float64(x) + 0.5) * invW
			s := tsnwEvalSurface(u, v, p)
			samples[rowIdx+x] = s
			heights[rowIdx+x] = s.height
		}
	}

	sparklePixels := 0
	lumSum := 0.0

	// Light direction from upper-left to accentuate drift crests and footprint rims.
	const lightX = -0.68
	const lightY = -0.73
	gradScale := float64(p.width+p.height) * 0.045 / float64(p.scale)
	if gradScale < 1.5 {
		gradScale = 1.5
	}
	if gradScale > 10.0 {
		gradScale = 10.0
	}

	for y := range p.height {
		ym := tsnwMod(y-1, p.height)
		yp := tsnwMod(y+1, p.height)
		rowIdx := y * p.width
		rowOff := y * img.Stride
		for x := range p.width {
			xm := tsnwMod(x-1, p.width)
			xp := tsnwMod(x+1, p.width)

			s := samples[rowIdx+x]
			o := rowOff + x*4

			if p.heightMap {
				hVal := tsnwApplyDepth(s.height, p.depth)
				g := tsnwQuantizeU8(hVal)
				img.Pix[o+0] = g
				img.Pix[o+1] = g
				img.Pix[o+2] = g
				img.Pix[o+3] = 255
				lumSum += float64(g) / 255.0
				continue
			}

			dhdx := (heights[rowIdx+xp] - heights[rowIdx+xm]) * 0.5 * gradScale
			dhdy := (heights[yp*p.width+x] - heights[ym*p.width+x]) * 0.5 * gradScale
			slopeLit := tsnwClamp(dhdx*lightX+dhdy*lightY, -1.0, 1.0)

			rgb := tsnwShadeAlbedo(s, slopeLit, p)

			// Sparse crystalline ice-crystal micro-sparkle glints on bright snow facets.
			if p.sparkle > 0 {
				glintStrength := tsnwEvalSparkle(x, y, s, slopeLit, p)
				if glintStrength > 0 {
					rgb = tsnwLerpRGB(rgb, p.palette.glint, glintStrength)
					sparklePixels++
				}
			}

			r8 := tsnwQuantizeU8(rgb[0])
			g8 := tsnwQuantizeU8(rgb[1])
			b8 := tsnwQuantizeU8(rgb[2])
			img.Pix[o+0] = r8
			img.Pix[o+1] = g8
			img.Pix[o+2] = b8
			img.Pix[o+3] = 255

			lumSum += (0.2126*float64(r8) + 0.7152*float64(g8) + 0.0722*float64(b8)) / 255.0
		}
	}

	hDiff, vDiff := tsnwSeamMAE(img)
	report := TexSnowReport{
		Width:            p.width,
		Height:           p.height,
		Mode:             string(p.mode),
		Preset:           string(p.preset),
		Scale:            p.scale,
		SparklePixels:    sparklePixels,
		HeightMap:        p.heightMap,
		MeanLuminance:    tsnwRound6(lumSum / float64(total)),
		SeamlessEdgeDiff: tsnwRound6(0.5 * (hDiff + vDiff)),
	}
	return img, report, nil
}

// GenerateTexSnowFile generates a seamless snow texture and writes it atomically as PNG.
func GenerateTexSnowFile(outPath string, opts TexSnowOptions) (TexSnowReport, error) {
	if strings.TrimSpace(outPath) == "" {
		return TexSnowReport{}, fmt.Errorf("media: output path is required")
	}
	img, report, err := GenerateTexSnow(opts)
	if err != nil {
		return TexSnowReport{}, err
	}
	dir := filepath.Dir(outPath)
	if dir != "" && dir != "." {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return TexSnowReport{}, fmt.Errorf("media: create output directory %s: %w", dir, err)
		}
	}
	if err := mediaexr.WritePNG(outPath, img); err != nil {
		return TexSnowReport{}, err
	}
	report.Output = outPath
	return report, nil
}

func tsnwResolve(opts TexSnowOptions) (tsnwParams, error) {
	mode := opts.Mode
	if strings.TrimSpace(string(mode)) == "" {
		mode = DefaultTexSnowMode
	}
	mode, err := ParseTexSnowMode(string(mode))
	if err != nil {
		return tsnwParams{}, fmt.Errorf("media: %w", err)
	}

	preset := opts.Preset
	if strings.TrimSpace(string(preset)) == "" {
		preset = DefaultTexSnowPreset
	}
	preset, err = ParseTexSnowPreset(string(preset))
	if err != nil {
		return tsnwParams{}, fmt.Errorf("media: %w", err)
	}

	w := opts.Width
	if w == 0 {
		w = DefaultTexSnowWidth
	}
	if w < MinTexSnowDim || w > MaxTexSnowDim {
		return tsnwParams{}, fmt.Errorf("media: width must be between %d and %d, got %d", MinTexSnowDim, MaxTexSnowDim, w)
	}

	h := opts.Height
	if h == 0 {
		h = DefaultTexSnowHeight
	}
	if h < MinTexSnowDim || h > MaxTexSnowDim {
		return tsnwParams{}, fmt.Errorf("media: height must be between %d and %d, got %d", MinTexSnowDim, MaxTexSnowDim, h)
	}

	scale := opts.Scale
	if scale == 0 {
		scale = DefaultTexSnowScale
	}
	if scale < MinTexSnowScale || scale > MaxTexSnowScale {
		return tsnwParams{}, fmt.Errorf("media: scale must be between %d and %d, got %d", MinTexSnowScale, MaxTexSnowScale, scale)
	}

	sparkle := opts.Sparkle
	if !opts.SparkleSet && sparkle == 0 {
		sparkle = DefaultTexSnowSparkle
	}
	if math.IsNaN(sparkle) || math.IsInf(sparkle, 0) || sparkle < MinTexSnowSparkle || sparkle > MaxTexSnowSparkle {
		return tsnwParams{}, fmt.Errorf("media: sparkle must be between %g and %g, got %v", MinTexSnowSparkle, MaxTexSnowSparkle, sparkle)
	}

	depth := opts.Depth
	if depth == 0 {
		depth = DefaultTexSnowDepth
	}
	if math.IsNaN(depth) || math.IsInf(depth, 0) || depth < MinTexSnowDepth || depth > MaxTexSnowDepth {
		return tsnwParams{}, fmt.Errorf("media: depth must be between %g and %g, got %v", MinTexSnowDepth, MaxTexSnowDepth, depth)
	}

	seed := opts.Seed
	if seed == 0 {
		seed = DefaultTexSnowSeed
	}

	return tsnwParams{
		width:     w,
		height:    h,
		mode:      mode,
		preset:    preset,
		palette:   tsnwPresetPalette(preset),
		scale:     scale,
		sparkle:   sparkle,
		depth:     depth,
		heightMap: opts.HeightMap,
		seed:      seed,
	}, nil
}

func tsnwPresetPalette(preset TexSnowPreset) tsnwPalette {
	switch preset {
	case TexSnowPresetSunsetPink:
		return tsnwPalette{
			crest:     [3]float64{1.00, 0.93, 0.91},
			mid:       [3]float64{0.94, 0.80, 0.84},
			trough:    [3]float64{0.66, 0.54, 0.76},
			deep:      [3]float64{0.42, 0.34, 0.58},
			glint:     [3]float64{1.00, 0.97, 0.94},
			slushDark: [3]float64{0.30, 0.24, 0.32},
			slushMid:  [3]float64{0.58, 0.49, 0.58},
		}
	case TexSnowPresetOvercastGray:
		return tsnwPalette{
			crest:     [3]float64{0.91, 0.92, 0.93},
			mid:       [3]float64{0.79, 0.81, 0.84},
			trough:    [3]float64{0.58, 0.62, 0.67},
			deep:      [3]float64{0.40, 0.44, 0.50},
			glint:     [3]float64{0.97, 0.98, 1.00},
			slushDark: [3]float64{0.24, 0.25, 0.27},
			slushMid:  [3]float64{0.48, 0.50, 0.53},
		}
	case TexSnowPresetArcticTeal:
		return tsnwPalette{
			crest:     [3]float64{0.94, 0.99, 0.99},
			mid:       [3]float64{0.78, 0.92, 0.93},
			trough:    [3]float64{0.44, 0.74, 0.79},
			deep:      [3]float64{0.22, 0.50, 0.58},
			glint:     [3]float64{0.95, 1.00, 1.00},
			slushDark: [3]float64{0.18, 0.30, 0.34},
			slushMid:  [3]float64{0.42, 0.58, 0.62},
		}
	case TexSnowPresetUrbanSlush:
		return tsnwPalette{
			crest:     [3]float64{0.85, 0.84, 0.82},
			mid:       [3]float64{0.67, 0.65, 0.62},
			trough:    [3]float64{0.42, 0.40, 0.38},
			deep:      [3]float64{0.24, 0.22, 0.20},
			glint:     [3]float64{0.95, 0.95, 0.96},
			slushDark: [3]float64{0.18, 0.17, 0.16},
			slushMid:  [3]float64{0.38, 0.36, 0.33},
		}
	default: // TexSnowPresetAlpineBlue
		return tsnwPalette{
			crest:     [3]float64{0.98, 0.99, 1.00},
			mid:       [3]float64{0.88, 0.93, 0.98},
			trough:    [3]float64{0.62, 0.76, 0.92},
			deep:      [3]float64{0.40, 0.56, 0.78},
			glint:     [3]float64{1.00, 1.00, 1.00},
			slushDark: [3]float64{0.26, 0.29, 0.34},
			slushMid:  [3]float64{0.54, 0.60, 0.68},
		}
	}
}

func tsnwEvalSurface(u, v float64, p tsnwParams) tsnwSurfaceSample {
	switch p.mode {
	case TexSnowDrifts:
		return tsnwEvalDrifts(u, v, p)
	case TexSnowPacked:
		return tsnwEvalPacked(u, v, p)
	case TexSnowSlush:
		return tsnwEvalSlush(u, v, p)
	default: // TexSnowPowder
		return tsnwEvalPowder(u, v, p)
	}
}

// tsnwEvalPowder synthesizes soft pillowy fresh snowfall mounds with gentle shadow troughs.
func tsnwEvalPowder(u, v float64, p tsnwParams) tsnwSurfaceSample {
	wu, wv := tsnwDomainWarp(u, v, p.scale, p.scale, 0.18, p.seed+101)
	mounds := tsnwFBM(wu, wv, p.scale, p.scale, 5, p.seed+211)

	// Smooth pillowy snow domes from inverted periodic Voronoi distance.
	vor := tsnwVoronoi(wu, wv, p.scale, p.scale, p.seed+307)
	pillow := 1.0 - tsnwSmoothstep(0.0, 0.82, vor.f1)
	pillow = pillow * (0.65 + 0.35*pillow)

	// Fine granular snowfall surface texture.
	fine := tsnwFBM(u+0.19, v+0.43, p.scale*10, p.scale*10, 4, p.seed+409)

	height := tsnwClamp01(0.58*mounds + 0.30*pillow + 0.12*fine)
	trough := 1.0 - tsnwSmoothstep(0.18, 0.72, height)

	return tsnwSurfaceSample{
		height:    height,
		trough:    trough,
		compact:   0.0,
		slushWet:  0.0,
		microFine: fine,
	}
}

// tsnwEvalDrifts synthesizes wind-carved asymmetric alpine snowdrifts and sastrugi ridges.
func tsnwEvalDrifts(u, v float64, p tsnwParams) tsnwSurfaceSample {
	px := max(1, p.scale/2)
	py := p.scale

	// Cross-wind meander warps the ridge lines organically while preserving exact integer periodicity.
	wu, wv := tsnwDomainWarp(u, v, px, py, 0.28, p.seed+1009)

	// Asymmetric wind-carved wave profile: steep windward face, gentle leeward tail.
	phase := tsnwTwoPi * (wv*float64(py) + wu*float64(px))
	asymWave := 0.5 + 0.36*math.Sin(phase) + 0.14*math.Sin(2.0*phase-0.55) + 0.05*math.Sin(3.0*phase-1.0)
	asymWave = tsnwClamp01(asymWave)

	// Sharp sastrugi windward crests from anisotropic ridged noise.
	ridges := tsnwRidgedFBM(wu, wv, px, py, 4, p.seed+1103)
	scour := tsnwFBM(wu+0.27, wv+0.13, p.scale, p.scale*2, 4, p.seed+1201)
	fine := tsnwFBM(u+0.31, v+0.17, p.scale*3, p.scale*6, 3, p.seed+1307)

	height := tsnwClamp01(0.42*asymWave + 0.34*ridges + 0.16*scour + 0.08*fine)
	// Sharpen crests slightly for wind-packed ridge edges.
	height = tsnwClamp01(math.Pow(height, 0.92))
	trough := 1.0 - tsnwSmoothstep(0.15, 0.68, height)

	return tsnwSurfaceSample{
		height:    height,
		trough:    trough,
		compact:   0.18 * (1.0 - ridges),
		slushWet:  0.0,
		microFine: fine,
	}
}

// tsnwEvalPacked synthesizes compressed winter trail snow with boot-tread and sled-runner indentations.
func tsnwEvalPacked(u, v float64, p tsnwParams) tsnwSurfaceSample {
	wu, wv := tsnwDomainWarp(u, v, p.scale, p.scale, 0.12, p.seed+2003)
	baseSnow := tsnwFBM(wu, wv, p.scale, p.scale, 4, p.seed+2111)
	fine := tsnwFBM(u+0.11, v+0.37, p.scale*4, p.scale*4, 3, p.seed+2207)

	// Periodic meandering sled-runner grooves running along v.
	meander := (tsnwFBM(u, v, max(1, p.scale/2), max(1, p.scale/2), 2, p.seed+2309) - 0.5) * (0.18 / float64(p.scale))
	runnerPhase := math.Mod((u+meander)*float64(p.scale), 1.0)
	if runnerPhase < 0 {
		runnerPhase += 1.0
	}
	// Dual parallel ski/sled tracks per scale period.
	dTrackA := math.Abs(runnerPhase - 0.28)
	dTrackB := math.Abs(runnerPhase - 0.52)
	trackDist := min(dTrackA, dTrackB)
	runnerIndent := 1.0 - tsnwSmoothstep(0.025, 0.085, trackDist)
	runnerRim := tsnwSmoothstep(0.06, 0.10, trackDist) * (1.0 - tsnwSmoothstep(0.10, 0.16, trackDist))

	// Overlapping boot-print oval depressions on a periodic Voronoi grid.
	bootGrid := p.scale * 2
	vor := tsnwVoronoi(u, v, bootGrid, bootGrid, p.seed+2411)
	// Per-cell boot orientation angle.
	angle := (vor.cellID - 0.5) * 1.15
	ca := math.Cos(angle)
	sa := math.Sin(angle)
	rx := vor.dx*ca - vor.dy*sa
	ry := vor.dx*sa + vor.dy*ca
	// Elongated boot sole shape (narrower in x, longer in y).
	bootDist := math.Hypot(rx*2.15, ry*1.15)
	bootPresent := tsnwSmoothstep(0.28, 0.52, vor.cellID)
	bootIndent := (1.0 - tsnwSmoothstep(0.24, 0.42, bootDist)) * bootPresent
	// Transverse boot-tread ribs inside the print.
	treadRib := 0.5 + 0.5*math.Sin(ry*28.0)
	bootIndent *= 0.80 + 0.20*treadRib
	bootRim := tsnwSmoothstep(0.36, 0.46, bootDist) * (1.0 - tsnwSmoothstep(0.46, 0.58, bootDist)) * bootPresent

	compaction := tsnwClamp01(max(runnerIndent*0.72, bootIndent*0.92))
	rimLift := 0.10*runnerRim + 0.12*bootRim

	height := tsnwClamp01(0.56 + 0.28*(baseSnow-0.5) + 0.10*(fine-0.5) + rimLift - 0.42*compaction)
	trough := tsnwClamp01((1.0-tsnwSmoothstep(0.25, 0.72, height))*0.65 + compaction*0.55)

	return tsnwSurfaceSample{
		height:    height,
		trough:    trough,
		compact:   compaction,
		slushWet:  0.0,
		microFine: fine,
	}
}

// tsnwEvalSlush synthesizes urban winter street slush mixing dirty meltwater puddles with chunky wet snow patches.
func tsnwEvalSlush(u, v float64, p tsnwParams) tsnwSurfaceSample {
	wu, wv := tsnwDomainWarp(u, v, p.scale, p.scale, 0.24, p.seed+3001)
	macro := tsnwFBM(wu, wv, p.scale, p.scale, 5, p.seed+3109)
	vor := tsnwVoronoi(wu, wv, p.scale*2, p.scale*2, p.seed+3203)
	chunks := (1.0 - tsnwSmoothstep(0.08, 0.78, vor.f1)) * (0.55 + 0.45*vor.cellID)
	grit := tsnwFBM(u+0.23, v+0.41, p.scale*4, p.scale*4, 4, p.seed+3301)

	// Blend macro slush distribution with chunky wet snow islands.
	snowField := tsnwClamp01(0.58*macro + 0.28*chunks + 0.14*grit)
	// Puddles occupy low regions; wet snow patches rise abruptly as chunky mounds.
	puddleMask := 1.0 - tsnwSmoothstep(0.36, 0.54, snowField)
	chunkHeight := tsnwSmoothstep(0.38, 0.78, snowField)

	// Subtle surface ripple inside meltwater puddles.
	ripple := tsnwFBM(u+0.53, v+0.19, p.scale*3, p.scale*3, 2, p.seed+3407)
	puddleH := 0.12 + 0.06*ripple
	snowH := 0.34 + 0.56*chunkHeight + 0.10*grit

	height := tsnwClamp01(tsnwLerp(snowH, puddleH, puddleMask))
	trough := tsnwClamp01(0.45*(1.0-chunkHeight) + 0.55*puddleMask)

	return tsnwSurfaceSample{
		height:    height,
		trough:    trough,
		compact:   0.30 * puddleMask,
		slushWet:  tsnwClamp01(puddleMask*0.92 + (1.0-chunkHeight)*0.32),
		microFine: grit,
	}
}

func tsnwShadeAlbedo(s tsnwSurfaceSample, slopeLit float64, p tsnwParams) [3]float64 {
	pal := p.palette
	d := p.depth
	grainAmount := 0.06
	if p.mode == TexSnowPowder {
		// Fresh snow is white all over: its hollows are barely bluer than its crests, and what shows is its grain.
		pal.trough = tsnwLerpRGB(pal.trough, pal.mid, 0.8)
		pal.mid = tsnwLerpRGB(pal.mid, pal.crest, 0.6)
		s.trough *= 0.5
		grainAmount = 0.3
	}

	// Map height + directional relief slope into snow illumination.
	h := tsnwApplyDepth(s.height, d)
	if p.mode == TexSnowPowder {
		h = tsnwLerp(0.74, h, 0.4)
	}
	lit := tsnwClamp01(h + slopeLit*0.30*d)

	// Base snow transition from ambient trough shadow -> mid snow -> sunlit crest.
	rgb := tsnwLerpRGB(pal.trough, pal.mid, tsnwSmoothstep(0.14, 0.56, lit))
	rgb = tsnwLerpRGB(rgb, pal.crest, tsnwSmoothstep(0.50, 0.92, lit))

	// Deepen ambient shadow troughs scaled by depth.
	troughFactor := tsnwClamp01(s.trough * (0.35 + 0.65*d))
	rgb = tsnwLerpRGB(rgb, pal.trough, troughFactor*0.45)

	// Compacted footprints / sled tracks pick up denser ice-blue compaction shadows.
	if s.compact > 0.001 {
		compFactor := tsnwClamp01(s.compact * (0.40 + 0.60*d))
		rgb = tsnwLerpRGB(rgb, pal.deep, compFactor*0.62)
	}

	// Subtle micro-grain luminance variation so fresh snow is never flat.
	grainDelta := (s.microFine - 0.5) * grainAmount * (0.4 + 0.6*d)
	rgb = [3]float64{
		tsnwClamp01(rgb[0] + grainDelta),
		tsnwClamp01(rgb[1] + grainDelta),
		tsnwClamp01(rgb[2] + grainDelta),
	}

	// Slushy meltwater puddles and wet granular borders.
	if s.slushWet > 0.001 {
		wetTone := tsnwLerpRGB(pal.slushMid, pal.slushDark, tsnwSmoothstep(0.32, 0.86, s.slushWet))
		// Wet puddle sheen catches slight sky reflection along gentle ripples.
		sheen := tsnwSmoothstep(0.55, 0.95, 0.5+0.5*slopeLit) * s.slushWet * 0.18
		wetTone = tsnwLerpRGB(wetTone, pal.mid, sheen)
		rgb = tsnwLerpRGB(rgb, wetTone, tsnwSmoothstep(0.12, 0.85, s.slushWet))
	}

	return rgb
}

// tsnwEvalSparkle returns crystalline ice-glint blend strength in [0, 1] for pixel (x, y).
func tsnwEvalSparkle(x, y int, s tsnwSurfaceSample, slopeLit float64, p tsnwParams) float64 {
	if p.sparkle <= 0 {
		return 0
	}
	// Suppress sparkles inside liquid meltwater puddles.
	if s.slushWet > 0.55 {
		return 0
	}
	// Higher probability on bright, sunlit snow facets.
	facetWeight := tsnwSmoothstep(0.22, 0.85, s.height+0.20*slopeLit)
	if s.slushWet > 0 {
		facetWeight *= 1.0 - s.slushWet
	}
	if facetWeight <= 0.05 {
		return 0
	}

	// Sparse density curve: ~0.6% at default sparkle=0.3, up to ~2.8% at sparkle=1.0 on bright facets.
	prob := (0.002 + 0.026*p.sparkle) * facetWeight
	h := tsnwHash2F(x, y, p.seed+9901)
	if h >= prob {
		return 0
	}
	// Vary glint intensity across sparkling crystals so glints look natural rather than uniform.
	strength := 0.55 + 0.45*tsnwHash2F(x, y, p.seed+9973)
	return tsnwClamp01(strength * (0.55 + 0.45*p.sparkle))
}

func tsnwApplyDepth(h, depth float64) float64 {
	// Stretch height contrast around 0.5 according to depth in [0.05, 1.0].
	contrast := 0.35 + 1.30*depth
	return tsnwClamp01(0.5 + (h-0.5)*contrast)
}

// tsnwDomainWarp shifts (u, v) by a strictly periodic fBm displacement vector.
func tsnwDomainWarp(u, v float64, px, py int, strength float64, seed int64) (float64, float64) {
	if strength == 0 {
		return u, v
	}
	ampX := strength / float64(px)
	ampY := strength / float64(py)
	wx := (tsnwFBM(u, v, px, py, 3, seed+31) - 0.5) * 2.0 * ampX
	wy := (tsnwFBM(u+0.37, v+0.19, px, py, 3, seed+97) - 0.5) * 2.0 * ampY
	return u + wx, v + wy
}

// tsnwFBM evaluates multi-octave strictly periodic 2D gradient noise normalized to [0, 1].
func tsnwFBM(u, v float64, px, py, octaves int, seed int64) float64 {
	sum := 0.0
	amp := 0.5
	ampSum := 0.0
	fx := px
	fy := py
	for i := range octaves {
		n := tsnwPerlin(u, v, fx, fy, seed+int64(i)*104729)
		sum += n * amp
		ampSum += amp
		amp *= 0.5
		fx *= 2
		fy *= 2
	}
	if ampSum == 0 {
		return 0.5
	}
	return tsnwClamp01(sum / ampSum)
}

// tsnwRidgedFBM evaluates multi-octave periodic ridged noise (1 - |2n - 1|)^2 normalized to [0, 1].
func tsnwRidgedFBM(u, v float64, px, py, octaves int, seed int64) float64 {
	sum := 0.0
	amp := 0.5
	ampSum := 0.0
	fx := px
	fy := py
	for i := range octaves {
		n := tsnwPerlin(u, v, fx, fy, seed+int64(i)*1299709)
		r := 1.0 - math.Abs(2.0*n-1.0)
		r = r * r
		sum += r * amp
		ampSum += amp
		amp *= 0.5
		fx *= 2
		fy *= 2
	}
	if ampSum == 0 {
		return 0.5
	}
	return tsnwClamp01(sum / ampSum)
}

// tsnwPerlin evaluates strictly periodic 2D gradient noise with integer periods (px, py), mapped to [0, 1].
func tsnwPerlin(u, v float64, px, py int, seed int64) float64 {
	fx := u * float64(px)
	fy := v * float64(py)
	x0 := int(math.Floor(fx))
	y0 := int(math.Floor(fy))
	tx := fx - float64(x0)
	ty := fy - float64(y0)

	ix0 := tsnwMod(x0, px)
	iy0 := tsnwMod(y0, py)
	ix1 := tsnwMod(x0+1, px)
	iy1 := tsnwMod(y0+1, py)

	n00 := tsnwGradDot(ix0, iy0, tx, ty, seed)
	n10 := tsnwGradDot(ix1, iy0, tx-1.0, ty, seed)
	n01 := tsnwGradDot(ix0, iy1, tx, ty-1.0, seed)
	n11 := tsnwGradDot(ix1, iy1, tx-1.0, ty-1.0, seed)

	sx := tsnwFade(tx)
	sy := tsnwFade(ty)

	nx0 := tsnwLerp(n00, n10, sx)
	nx1 := tsnwLerp(n01, n11, sx)
	n := tsnwLerp(nx0, nx1, sy)

	return tsnwClamp01(0.5 + 0.5*n*1.35)
}

func tsnwGradDot(ix, iy int, dx, dy float64, seed int64) float64 {
	angle := tsnwHash2F(ix, iy, seed) * tsnwTwoPi
	return math.Cos(angle)*dx + math.Sin(angle)*dy
}

// tsnwVoronoi evaluates strictly periodic 2D Voronoi F1, F2, edge distance, winning cell ID, and offset vector.
func tsnwVoronoi(u, v float64, px, py int, seed int64) tsnwVoronoiSample {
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
		cy := tsnwMod(iy+dy, py)
		for dx := -1; dx <= 1; dx++ {
			cx := tsnwMod(ix+dx, px)
			ox := 0.14 + 0.72*tsnwHash2F(cx, cy, seed+13)
			oy := 0.14 + 0.72*tsnwHash2F(cx, cy, seed+41)
			rx := float64(dx) + ox - lx
			ry := float64(dy) + oy - ly
			dist := math.Hypot(rx, ry)
			if dist < d1 {
				d2 = d1
				d1 = dist
				cellID = tsnwHash2F(cx, cy, seed+89)
				bestDX = rx
				bestDY = ry
			} else if dist < d2 {
				d2 = dist
			}
		}
	}
	return tsnwVoronoiSample{
		f1:     d1,
		f2:     d2,
		edge:   d2 - d1,
		cellID: cellID,
		dx:     bestDX,
		dy:     bestDY,
	}
}

// tsnwSeamMAE measures normalized RGB channel mean absolute error across horizontal (x=0 vs x=W-1)
// and vertical (y=0 vs y=H-1) tile wrap borders.
func tsnwSeamMAE(img *image.NRGBA) (horizMAE, vertMAE float64) {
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

// tsnwHash2F returns a deterministic pseudo-random float64 in [0, 1) from (x, y, seed).
func tsnwHash2F(x, y int, seed int64) float64 {
	h := uint64(0x6a09e667f3bcc908) ^ uint64(seed)*0x9e3779b97f4a7c15 ^ uint64(int64(x))*0xbf58476d1ce4e5b9 ^ uint64(int64(y))*0x94d049bb133111eb
	h ^= h >> 30
	h *= 0xbf58476d1ce4e5b9
	h ^= h >> 27
	h *= 0x94d049bb133111eb
	h ^= h >> 31
	return float64(h>>11) * (1.0 / (1 << 53))
}

func tsnwFade(t float64) float64 {
	return t * t * t * (t*(t*6.0-15.0) + 10.0)
}

func tsnwSmoothstep(edge0, edge1, x float64) float64 {
	if edge1 <= edge0 {
		if x < edge0 {
			return 0
		}
		return 1
	}
	t := tsnwClamp01((x - edge0) / (edge1 - edge0))
	return t * t * (3.0 - 2.0*t)
}

func tsnwMod(a, m int) int {
	r := a % m
	if r < 0 {
		r += m
	}
	return r
}

func tsnwClamp01(v float64) float64 {
	if v < 0 {
		return 0
	}
	if v > 1 {
		return 1
	}
	return v
}

func tsnwClamp(v, lo, hi float64) float64 {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

func tsnwLerp(a, b, t float64) float64 {
	return a + (b-a)*t
}

func tsnwLerpRGB(a, b [3]float64, t float64) [3]float64 {
	return [3]float64{
		a[0] + (b[0]-a[0])*t,
		a[1] + (b[1]-a[1])*t,
		a[2] + (b[2]-a[2])*t,
	}
}

func tsnwQuantizeU8(v float64) uint8 {
	return uint8(math.Round(tsnwClamp01(v) * 255.0))
}

func tsnwRound6(v float64) float64 {
	return math.Round(v*1e6) / 1e6
}
