package mediatexnormal2height

import (
	"fmt"
	"image"
	"math"
	"os"
	"path/filepath"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediaexr"
)

// TexMudMode names a procedural terrain mud, rutted dirt, forest soil, or red clay synthesis mode.
type TexMudMode string

const (
	TexMudWetMud     TexMudMode = "wet-mud"
	TexMudTireRuts   TexMudMode = "tire-ruts"
	TexMudForestSoil TexMudMode = "forest-soil"
	TexMudRedClay    TexMudMode = "red-clay"
)

// TexMudPreset names a curated soil, clay, and swamp color palette.
type TexMudPreset string

const (
	TexMudPresetPeatBrown   TexMudPreset = "peat-brown"
	TexMudPresetTrenchDark  TexMudPreset = "trench-dark"
	TexMudPresetRedLaterite TexMudPreset = "red-laterite"
	TexMudPresetMarshOlive  TexMudPreset = "marsh-olive"
	TexMudPresetPaleSilt    TexMudPreset = "pale-silt"
)

const (
	DefaultTexMudMode    = TexMudWetMud
	DefaultTexMudPreset  = TexMudPresetPeatBrown
	DefaultTexMudWidth   = 512
	DefaultTexMudHeight  = 512
	MinTexMudDim         = 32
	MaxTexMudDim         = 4096
	DefaultTexMudScale   = 6
	MinTexMudScale       = 2
	MaxTexMudScale       = 32
	DefaultTexMudWetness = 0.45
	MinTexMudWetness     = 0.0
	MaxTexMudWetness     = 1.0
	DefaultTexMudPebbles = 0.25
	MinTexMudPebbles     = 0.0
	MaxTexMudPebbles     = 1.0
	DefaultTexMudSeed    = int64(1)
)

const tmudTwoPi = 2.0 * math.Pi

// ListTexMudModes returns all supported texmud mode names in canonical order.
func ListTexMudModes() []string {
	return []string{
		string(TexMudWetMud),
		string(TexMudTireRuts),
		string(TexMudForestSoil),
		string(TexMudRedClay),
	}
}

// ParseTexMudMode validates and normalizes a texmud mode name.
func ParseTexMudMode(raw string) (TexMudMode, error) {
	m := TexMudMode(strings.ToLower(strings.TrimSpace(raw)))
	switch m {
	case TexMudWetMud, TexMudTireRuts, TexMudForestSoil, TexMudRedClay:
		return m, nil
	default:
		return "", fmt.Errorf("unknown gen tex mud mode %q (want %s)", raw, strings.Join(ListTexMudModes(), ", "))
	}
}

// ListTexMudPresets returns all supported texmud preset names in canonical order.
func ListTexMudPresets() []string {
	return []string{
		string(TexMudPresetPeatBrown),
		string(TexMudPresetTrenchDark),
		string(TexMudPresetRedLaterite),
		string(TexMudPresetMarshOlive),
		string(TexMudPresetPaleSilt),
	}
}

// ParseTexMudPreset validates and normalizes a texmud preset name.
func ParseTexMudPreset(raw string) (TexMudPreset, error) {
	p := TexMudPreset(strings.ToLower(strings.TrimSpace(raw)))
	switch p {
	case TexMudPresetPeatBrown,
		TexMudPresetTrenchDark,
		TexMudPresetRedLaterite,
		TexMudPresetMarshOlive,
		TexMudPresetPaleSilt:
		return p, nil
	default:
		return "", fmt.Errorf("unknown gen tex mud preset %q (want %s)", raw, strings.Join(ListTexMudPresets(), ", "))
	}
}

// TexMudOptions configures GenerateTexMud and GenerateTexMudFile.
// Zero-value fields use defaults; set WetnessSet or PebblesSet to explicitly pass 0.
type TexMudOptions struct {
	Width        int
	Height       int
	Mode         TexMudMode
	Preset       TexMudPreset
	Scale        int
	Wetness      float64
	WetnessSet   bool
	Pebbles      float64
	PebblesSet   bool
	HeightMap    bool
	RoughnessMap bool
	Seed         int64
}

// DefaultTexMudOptions returns TexMudOptions populated with defaults.
func DefaultTexMudOptions() TexMudOptions {
	return TexMudOptions{
		Width:      DefaultTexMudWidth,
		Height:     DefaultTexMudHeight,
		Mode:       DefaultTexMudMode,
		Preset:     DefaultTexMudPreset,
		Scale:      DefaultTexMudScale,
		Wetness:    DefaultTexMudWetness,
		WetnessSet: true,
		Pebbles:    DefaultTexMudPebbles,
		PebblesSet: true,
		Seed:       DefaultTexMudSeed,
	}
}

// TexMudReport summarizes a generated seamless tileable mud, dirt, or puddled clay texture.
type TexMudReport struct {
	Output           string  `json:"output,omitempty"`
	Width            int     `json:"width"`
	Height           int     `json:"height"`
	Mode             string  `json:"mode"`
	Preset           string  `json:"preset"`
	Scale            int     `json:"scale"`
	PuddleFraction   float64 `json:"puddleFraction"`
	HeightMap        bool    `json:"heightMap"`
	RoughnessMap     bool    `json:"roughnessMap"`
	MeanLuminance    float64 `json:"meanLuminance"`
	SeamlessEdgeDiff float64 `json:"seamlessEdgeDiff"`
}

type tmudPalette struct {
	dryLight [3]float64
	dryMid   [3]float64
	wetDark  [3]float64
	accent   [3]float64
	pebble   [3]float64
	water    [3]float64
	sheen    [3]float64
}

type tmudParams struct {
	width        int
	height       int
	mode         TexMudMode
	preset       TexMudPreset
	palette      tmudPalette
	scale        int
	wetness      float64
	pebbles      float64
	heightMap    bool
	roughnessMap bool
	seed         int64
}

type tmudVoronoiSample struct {
	f1     float64
	f2     float64
	edge   float64
	cellID float64
	rx     float64
	ry     float64
}

type tmudSample struct {
	rgb       [3]float64
	height    float64
	roughness float64
	isPuddle  bool
}

// GenerateTexMud synthesizes a strictly 2D-periodic seamless tileable wet mud, tire-rut
// dirt road, forest humus soil, or rain-puddled red clay PBR albedo, height, or roughness texture.
func GenerateTexMud(opts TexMudOptions) (*image.NRGBA, TexMudReport, error) {
	p, err := tmudResolve(opts)
	if err != nil {
		return nil, TexMudReport{}, err
	}

	img := image.NewNRGBA(image.Rect(0, 0, p.width, p.height))
	invW := 1.0 / float64(p.width)
	invH := 1.0 / float64(p.height)

	lumSum := 0.0
	puddleCount := 0

	for y := range p.height {
		v := (float64(y) + 0.5) * invH
		rowOff := y * img.Stride
		for x := range p.width {
			u := (float64(x) + 0.5) * invW

			s := tmudEvalSample(u, v, p)
			if s.isPuddle {
				puddleCount++
			}

			o := rowOff + x*4
			switch {
			case p.heightMap:
				g := tmudQuantizeU8(s.height)
				img.Pix[o+0] = g
				img.Pix[o+1] = g
				img.Pix[o+2] = g
				img.Pix[o+3] = 255
				lumSum += float64(g) / 255.0
			case p.roughnessMap:
				g := tmudQuantizeU8(s.roughness)
				img.Pix[o+0] = g
				img.Pix[o+1] = g
				img.Pix[o+2] = g
				img.Pix[o+3] = 255
				lumSum += float64(g) / 255.0
			default:
				r := tmudQuantizeU8(s.rgb[0])
				g := tmudQuantizeU8(s.rgb[1])
				b := tmudQuantizeU8(s.rgb[2])
				img.Pix[o+0] = r
				img.Pix[o+1] = g
				img.Pix[o+2] = b
				img.Pix[o+3] = 255
				lumSum += (0.2126*float64(r) + 0.7152*float64(g) + 0.0722*float64(b)) / 255.0
			}
		}
	}

	totalPixels := float64(p.width * p.height)
	hDiff, vDiff := tmudSeamMAE(img)
	report := TexMudReport{
		Width:            p.width,
		Height:           p.height,
		Mode:             string(p.mode),
		Preset:           string(p.preset),
		Scale:            p.scale,
		PuddleFraction:   tmudRound6(float64(puddleCount) / totalPixels),
		HeightMap:        p.heightMap,
		RoughnessMap:     p.roughnessMap,
		MeanLuminance:    tmudRound6(lumSum / totalPixels),
		SeamlessEdgeDiff: tmudRound6(0.5 * (hDiff + vDiff)),
	}
	return img, report, nil
}

// GenerateTexMudFile generates a seamless mud/dirt/puddle texture and writes it atomically as PNG.
func GenerateTexMudFile(outPath string, opts TexMudOptions) (TexMudReport, error) {
	if strings.TrimSpace(outPath) == "" {
		return TexMudReport{}, fmt.Errorf("media: output path is required")
	}
	img, report, err := GenerateTexMud(opts)
	if err != nil {
		return TexMudReport{}, err
	}
	dir := filepath.Dir(outPath)
	if dir != "" && dir != "." {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return TexMudReport{}, fmt.Errorf("media: create output directory %s: %w", dir, err)
		}
	}
	if err := mediaexr.WritePNG(outPath, img); err != nil {
		return TexMudReport{}, err
	}
	report.Output = outPath
	return report, nil
}

func tmudPresetPalette(preset TexMudPreset) tmudPalette {
	switch preset {
	case TexMudPresetTrenchDark:
		return tmudPalette{
			dryLight: [3]float64{0.34, 0.31, 0.27},
			dryMid:   [3]float64{0.21, 0.19, 0.17},
			wetDark:  [3]float64{0.10, 0.09, 0.08},
			accent:   [3]float64{0.24, 0.23, 0.20},
			pebble:   [3]float64{0.46, 0.45, 0.43},
			water:    [3]float64{0.06, 0.06, 0.07},
			sheen:    [3]float64{0.26, 0.29, 0.33},
		}
	case TexMudPresetRedLaterite:
		return tmudPalette{
			dryLight: [3]float64{0.68, 0.34, 0.20},
			dryMid:   [3]float64{0.52, 0.22, 0.12},
			wetDark:  [3]float64{0.27, 0.10, 0.06},
			accent:   [3]float64{0.60, 0.29, 0.14},
			pebble:   [3]float64{0.72, 0.56, 0.44},
			water:    [3]float64{0.14, 0.07, 0.05},
			sheen:    [3]float64{0.42, 0.35, 0.32},
		}
	case TexMudPresetMarshOlive:
		return tmudPalette{
			dryLight: [3]float64{0.44, 0.43, 0.28},
			dryMid:   [3]float64{0.28, 0.29, 0.18},
			wetDark:  [3]float64{0.13, 0.15, 0.09},
			accent:   [3]float64{0.25, 0.34, 0.15},
			pebble:   [3]float64{0.53, 0.52, 0.44},
			water:    [3]float64{0.08, 0.11, 0.08},
			sheen:    [3]float64{0.28, 0.34, 0.29},
		}
	case TexMudPresetPaleSilt:
		return tmudPalette{
			dryLight: [3]float64{0.74, 0.69, 0.60},
			dryMid:   [3]float64{0.58, 0.53, 0.45},
			wetDark:  [3]float64{0.34, 0.31, 0.26},
			accent:   [3]float64{0.64, 0.58, 0.48},
			pebble:   [3]float64{0.80, 0.77, 0.71},
			water:    [3]float64{0.18, 0.19, 0.18},
			sheen:    [3]float64{0.48, 0.52, 0.55},
		}
	default: // TexMudPresetPeatBrown
		return tmudPalette{
			dryLight: [3]float64{0.49, 0.36, 0.24},
			dryMid:   [3]float64{0.34, 0.23, 0.15},
			wetDark:  [3]float64{0.16, 0.11, 0.07},
			accent:   [3]float64{0.29, 0.21, 0.13},
			pebble:   [3]float64{0.60, 0.56, 0.49},
			water:    [3]float64{0.09, 0.08, 0.06},
			sheen:    [3]float64{0.32, 0.35, 0.38},
		}
	}
}

func tmudResolve(opts TexMudOptions) (tmudParams, error) {
	if opts.HeightMap && opts.RoughnessMap {
		return tmudParams{}, fmt.Errorf("media: heightmap and roughness-map cannot be enabled simultaneously")
	}

	mode := opts.Mode
	if strings.TrimSpace(string(mode)) == "" {
		mode = DefaultTexMudMode
	}
	mode, err := ParseTexMudMode(string(mode))
	if err != nil {
		return tmudParams{}, fmt.Errorf("media: %w", err)
	}

	preset := opts.Preset
	if strings.TrimSpace(string(preset)) == "" {
		preset = DefaultTexMudPreset
	}
	preset, err = ParseTexMudPreset(string(preset))
	if err != nil {
		return tmudParams{}, fmt.Errorf("media: %w", err)
	}

	w := opts.Width
	if w == 0 {
		w = DefaultTexMudWidth
	}
	if w < MinTexMudDim || w > MaxTexMudDim {
		return tmudParams{}, fmt.Errorf("media: width must be between %d and %d, got %d", MinTexMudDim, MaxTexMudDim, w)
	}

	h := opts.Height
	if h == 0 {
		h = DefaultTexMudHeight
	}
	if h < MinTexMudDim || h > MaxTexMudDim {
		return tmudParams{}, fmt.Errorf("media: height must be between %d and %d, got %d", MinTexMudDim, MaxTexMudDim, h)
	}

	scale := opts.Scale
	if scale == 0 {
		scale = DefaultTexMudScale
	}
	if scale < MinTexMudScale || scale > MaxTexMudScale {
		return tmudParams{}, fmt.Errorf("media: scale must be between %d and %d, got %d", MinTexMudScale, MaxTexMudScale, scale)
	}

	wetness := opts.Wetness
	if !opts.WetnessSet && wetness == 0 {
		wetness = DefaultTexMudWetness
	}
	if math.IsNaN(wetness) || math.IsInf(wetness, 0) || wetness < MinTexMudWetness || wetness > MaxTexMudWetness {
		return tmudParams{}, fmt.Errorf("media: wetness must be between %g and %g, got %v", MinTexMudWetness, MaxTexMudWetness, wetness)
	}

	pebbles := opts.Pebbles
	if !opts.PebblesSet && pebbles == 0 {
		pebbles = DefaultTexMudPebbles
	}
	if math.IsNaN(pebbles) || math.IsInf(pebbles, 0) || pebbles < MinTexMudPebbles || pebbles > MaxTexMudPebbles {
		return tmudParams{}, fmt.Errorf("media: pebbles must be between %g and %g, got %v", MinTexMudPebbles, MaxTexMudPebbles, pebbles)
	}

	seed := opts.Seed
	if seed == 0 {
		seed = DefaultTexMudSeed
	}

	return tmudParams{
		width:        w,
		height:       h,
		mode:         mode,
		preset:       preset,
		palette:      tmudPresetPalette(preset),
		scale:        scale,
		wetness:      wetness,
		pebbles:      pebbles,
		heightMap:    opts.HeightMap,
		roughnessMap: opts.RoughnessMap,
		seed:         seed,
	}, nil
}

func tmudEvalSample(u, v float64, p tmudParams) tmudSample {
	switch p.mode {
	case TexMudTireRuts:
		return tmudEvalTireRuts(u, v, p)
	case TexMudForestSoil:
		return tmudEvalForestSoil(u, v, p)
	case TexMudRedClay:
		return tmudEvalRedClay(u, v, p)
	default: // TexMudWetMud
		return tmudEvalWetMud(u, v, p)
	}
}

// tmudEvalWetMud synthesizes thick churned organic mud lumps with pooled dark
// reflective water puddles in low basins and scattered gravel specks.
func tmudEvalWetMud(u, v float64, p tmudParams) tmudSample {
	wu, wv := tmudDomainWarp(u, v, p.scale, p.scale, 0.24, p.seed+101)

	// Broad basin topology and churned mud clods.
	basin := tmudFBM(wu, wv, p.scale, p.scale, 4, p.seed+211)
	lumpVor := tmudVoronoi(wu+0.17, wv+0.29, p.scale*2, p.scale*2, p.seed+307)
	clod := tmudSmoothstep(0.04, 0.24, lumpVor.edge) * tmudClamp01(1.0-0.55*lumpVor.f1*lumpVor.f1)
	ridge := tmudRidgedFBM(wu+0.31, wv+0.13, p.scale*2, p.scale*2, 3, p.seed+409)

	grainFreq := min(p.scale*16, 256)
	micro := tmudValueNoise(u+0.137, v+0.271, grainFreq, grainFreq, p.seed+503)

	macroH := tmudClamp01(0.60*basin + 0.25*clod + 0.15*ridge)
	rawH := tmudClamp01(macroH + 0.05*(micro-0.5)*2.0)

	// Base mud albedo shaded by elevation and organic mottle.
	rgb := tmudLerpRGB(p.palette.wetDark, p.palette.dryMid, tmudSmoothstep(0.18, 0.62, rawH))
	rgb = tmudLerpRGB(rgb, p.palette.dryLight, tmudSmoothstep(0.58, 0.92, rawH))
	mottle := tmudFBM(u+0.41, v+0.19, p.scale*2, p.scale*2, 3, p.seed+617)
	rgb = tmudLerpRGB(rgb, p.palette.accent, mottle*0.26)
	rgb = tmudAddRGB(rgb, (micro-0.5)*0.11)

	baseRough := tmudClamp01(0.84 + 0.08*(micro-0.5) - 0.06*clod)

	rgb, rawH, baseRough = tmudApplyPebbles(u, v, p, rgb, rawH, baseRough, p.seed+701)
	return tmudApplyPuddles(u, v, p, rgb, rawH, macroH, baseRough, p.seed+809)
}

// tmudEvalTireRuts synthesizes parallel muddy off-road wagon/truck tire-track
// channels with chevron tread lugs and squeezed mud ridges along the flanks.
func tmudEvalTireRuts(u, v float64, p tmudParams) tmudSample {
	// Integer number of tire track channels across U guarantees exact periodicity.
	rutCount := max(2, (p.scale/2)*2)
	if rutCount%2 != 0 {
		rutCount++
	}

	// Organic periodic meander along V so tracks weave naturally.
	meanderFreq := max(1, p.scale/3)
	meander := 0.045*math.Sin(v*float64(meanderFreq)*tmudTwoPi+float64(p.seed%17)*0.4) +
		0.035*(tmudFBM(u*0.0+0.13, v, 1, meanderFreq*2, 3, p.seed+1009)-0.5)*2.0

	// Periodic local coordinate inside each tire track slot in [-0.5, 0.5).
	trackPhase := (u + meander) * float64(rutCount)
	localX := trackPhase - math.Floor(trackPhase) - 0.5
	dist := math.Abs(localX)

	// Deep rut trough (|localX| < 0.22) and squeezed mud berms along the flanks (~0.27..0.40).
	troughMask := 1.0 - tmudSmoothstep(0.14, 0.25, dist)
	bermMask := tmudSmoothstep(0.18, 0.28, dist) * (1.0 - tmudSmoothstep(0.32, 0.44, dist))

	// Chevron tread pattern stamped inside the rut trough.
	treadFreq := float64(p.scale * 4)
	chevronPhase := (v*treadFreq + dist*3.2) * tmudTwoPi
	chevron := 0.5 + 0.5*math.Cos(chevronPhase)
	chevronLug := tmudSmoothstep(0.38, 0.72, chevron) * troughMask

	// Churning mud noise across ruts and berms.
	wu, wv := tmudDomainWarp(u, v, p.scale, p.scale, 0.16, p.seed+1103)
	soilFBM := tmudFBM(wu, wv, p.scale, p.scale, 4, p.seed+1201)
	ridge := tmudRidgedFBM(wu+0.23, wv+0.41, p.scale*2, p.scale*2, 3, p.seed+1307)
	grainFreq := min(p.scale*16, 256)
	micro := tmudValueNoise(u+0.193, v+0.311, grainFreq, grainFreq, p.seed+1409)

	// Assemble rut terrain height: low inside troughs (so puddles naturally collect there),
	// high along squeezed flank ridges.
	macroH := 0.44 + 0.24*(soilFBM-0.5)*2.0 + 0.10*ridge
	macroH -= 0.30 * troughMask
	macroH += 0.24 * bermMask * (0.65 + 0.35*ridge)
	macroH += 0.07 * chevronLug
	macroH = tmudClamp01(macroH)
	rawH := tmudClamp01(macroH + 0.04*(micro-0.5)*2.0)

	rgb := tmudLerpRGB(p.palette.wetDark, p.palette.dryMid, tmudSmoothstep(0.16, 0.58, rawH))
	rgb = tmudLerpRGB(rgb, p.palette.dryLight, tmudSmoothstep(0.56, 0.90, rawH))
	// Darken compacted tire trough slightly; highlight squeezed mud berms.
	rgb = tmudLerpRGB(rgb, p.palette.wetDark, troughMask*0.28*(1.0-0.45*chevronLug))
	rgb = tmudLerpRGB(rgb, p.palette.accent, bermMask*0.22)
	rgb = tmudAddRGB(rgb, (micro-0.5)*0.10)

	// Compacted mud inside tracks is slicker than loose flank ridges.
	baseRough := tmudClamp01(0.86 - 0.14*troughMask + 0.06*bermMask + 0.06*(micro-0.5))

	rgb, rawH, baseRough = tmudApplyPebbles(u, v, p, rgb, rawH, baseRough, p.seed+1511)
	return tmudApplyPuddles(u, v, p, rgb, rawH, macroH, baseRough, p.seed+1607)
}

// tmudEvalForestSoil synthesizes rich dark woodland loam dotted with small twigs,
// pebbles, and damp humus clumps.
func tmudEvalForestSoil(u, v float64, p tmudParams) tmudSample {
	wu, wv := tmudDomainWarp(u, v, p.scale, p.scale, 0.20, p.seed+2003)

	// Soft woodland loam undulations and rich humus clods.
	loam := tmudFBM(wu, wv, p.scale, p.scale, 4, p.seed+2111)
	humus := tmudFBM(wu+0.37, wv+0.19, p.scale*2, p.scale*2, 3, p.seed+2207)
	clumpVor := tmudVoronoi(wu+0.11, wv+0.43, p.scale*2, p.scale*2, p.seed+2309)
	clump := tmudSmoothstep(0.05, 0.25, clumpVor.edge) * tmudClamp01(1.0-0.6*clumpVor.f1*clumpVor.f1)

	grainFreq := min(p.scale*16, 256)
	micro := tmudValueNoise(u+0.137, v+0.271, grainFreq, grainFreq, p.seed+2411)

	macroH := tmudClamp01(0.60*loam + 0.24*humus + 0.16*clump)
	rawH := tmudClamp01(macroH + 0.05*(micro-0.5)*2.0)

	// Rich dark humus loam palette with mossy/leaf-litter variation.
	darkLoam := tmudScaleRGB(p.palette.wetDark, 0.88)
	rgb := tmudLerpRGB(darkLoam, p.palette.dryMid, tmudSmoothstep(0.18, 0.66, rawH))
	rgb = tmudLerpRGB(rgb, p.palette.dryLight, tmudSmoothstep(0.66, 0.95, rawH)*0.65)
	rgb = tmudLerpRGB(rgb, p.palette.accent, tmudSmoothstep(0.45, 0.82, humus)*0.34)
	rgb = tmudAddRGB(rgb, (micro-0.5)*0.12)

	baseRough := tmudClamp01(0.88 + 0.06*(micro-0.5))

	// Scatter small oriented woodland twigs via periodic Voronoi cell segments.
	twigFreq := min(p.scale*3, 64)
	twigVor := tmudVoronoi(u+0.23, v+0.31, twigFreq, twigFreq, p.seed+2503)
	if twigVor.cellID < 0.42 {
		angle := twigVor.cellID * 19.7 * tmudTwoPi
		ca, sa := math.Cos(angle), math.Sin(angle)
		// Rotate vector from Voronoi cell center into twig local frame.
		along := twigVor.rx*ca + twigVor.ry*sa
		perp := -twigVor.rx*sa + twigVor.ry*ca
		halfLen := 0.18 + 0.14*math.Mod(twigVor.cellID*7.3, 1.0)
		halfW := 0.028
		if math.Abs(along) < halfLen && math.Abs(perp) < halfW {
			endFade := 1.0 - tmudSmoothstep(halfLen*0.72, halfLen, math.Abs(along))
			sideProfile := 1.0 - tmudSmoothstep(halfW*0.35, halfW, math.Abs(perp))
			twigMask := endFade * sideProfile
			twigColor := tmudLerpRGB(p.palette.dryMid, p.palette.dryLight, 0.55)
			twigColor = tmudScaleRGB(twigColor, 0.85+0.25*sideProfile)
			rgb = tmudLerpRGB(rgb, twigColor, twigMask*0.85)
			rawH = tmudClamp01(rawH + 0.10*twigMask)
			baseRough = tmudLerp(baseRough, 0.82, twigMask)
		}
	}

	rgb, rawH, baseRough = tmudApplyPebbles(u, v, p, rgb, rawH, baseRough, p.seed+2609)
	return tmudApplyPuddles(u, v, p, rgb, rawH, macroH, baseRough, p.seed+2711)
}

// tmudEvalRedClay synthesizes iron-rich tropical terracotta mud with smooth slick
// water-filled depressions and subtle mineral banding.
func tmudEvalRedClay(u, v float64, p tmudParams) tmudSample {
	wu, wv := tmudDomainWarp(u, v, p.scale, p.scale, 0.28, p.seed+3001)

	// Broad smooth clay depressions with subtle terraced mineral contours.
	broad := tmudFBM(wu, wv, p.scale, p.scale, 4, p.seed+3109)
	fine := tmudFBM(wu+0.29, wv+0.47, p.scale*2, p.scale*2, 3, p.seed+3203)
	strata := 0.5 + 0.5*math.Sin((broad*3.5+0.25*fine)*tmudTwoPi)

	grainFreq := min(p.scale*14, 224)
	micro := tmudValueNoise(u+0.137, v+0.271, grainFreq, grainFreq, p.seed+3301)

	// Smooth, slightly flatter clay basins with rounded lips.
	macroH := tmudClamp01(0.68*broad + 0.24*fine + 0.08*strata)
	rawH := tmudClamp01(macroH + 0.05*(micro-0.5)*2.0)

	// Emphasize warm iron-oxide clay tones while still honoring the selected preset.
	ironTint := [3]float64{
		tmudClamp01(p.palette.dryMid[0]*1.14 + 0.05),
		tmudClamp01(p.palette.dryMid[1] * 0.94),
		tmudClamp01(p.palette.dryMid[2] * 0.86),
	}
	rgb := tmudLerpRGB(p.palette.wetDark, ironTint, tmudSmoothstep(0.16, 0.58, rawH))
	rgb = tmudLerpRGB(rgb, p.palette.dryLight, tmudSmoothstep(0.56, 0.92, rawH))
	rgb = tmudLerpRGB(rgb, p.palette.accent, strata*0.24)
	rgb = tmudAddRGB(rgb, (micro-0.5)*0.08)

	// Slick clay is slightly smoother than coarse loam even when dry.
	baseRough := tmudClamp01(0.78 + 0.08*(micro-0.5) - 0.05*strata)

	rgb, rawH, baseRough = tmudApplyPebbles(u, v, p, rgb, rawH, baseRough, p.seed+3407)
	return tmudApplyPuddles(u, v, p, rgb, rawH, macroH, baseRough, p.seed+3511)
}

// tmudApplyPebbles overlays strictly periodic embedded stones and mineral grit.
func tmudApplyPebbles(u, v float64, p tmudParams, rgb [3]float64, rawH, baseRough float64, seed int64) ([3]float64, float64, float64) {
	if p.pebbles <= 0 {
		return rgb, rawH, baseRough
	}

	freq1 := min(p.scale*3, 80)
	freq2 := min(p.scale*6, 160)

	vor1 := tmudVoronoi(u+0.17, v+0.23, freq1, freq1, seed+19)
	vor2 := tmudVoronoi(u+0.41, v+0.11, freq2, freq2, seed+53)

	pebMask := 0.0
	pebShade := 0.5

	// Primary small stones.
	if vor1.cellID < p.pebbles*0.62 {
		rad := 0.16 + 0.12*math.Mod(vor1.cellID*11.3, 1.0)
		dome := tmudSmoothstep(rad, rad*0.25, vor1.f1)
		if dome > pebMask {
			pebMask = dome
			pebShade = 0.70 + 0.30*dome
		}
	}

	// Secondary fine grit specks.
	if vor2.cellID < p.pebbles*0.78 {
		rad := 0.18 + 0.10*math.Mod(vor2.cellID*13.7, 1.0)
		dome := tmudSmoothstep(rad, rad*0.25, vor2.f1) * 0.85
		if dome > pebMask {
			pebMask = dome
			pebShade = 0.65 + 0.35*dome
		}
	}

	if pebMask <= 0 {
		return rgb, rawH, baseRough
	}

	stoneRGB := tmudScaleRGB(p.palette.pebble, pebShade)
	outRGB := tmudLerpRGB(rgb, stoneRGB, pebMask*0.88)
	outH := tmudClamp01(rawH + 0.12*pebMask)
	outRough := tmudLerp(baseRough, 0.68, pebMask*0.85)
	return outRGB, outH, outRough
}

// tmudApplyPuddles floods low terrain basins with smooth reflective water based on p.wetness,
// darkening the capillary damp rim and flattening puddle height & roughness.
func tmudApplyPuddles(u, v float64, p tmudParams, rgb [3]float64, rawH, basinH, baseRough float64, seed int64) tmudSample {
	if p.wetness <= 0 {
		return tmudSample{
			rgb:       rgb,
			height:    tmudClamp01(rawH),
			roughness: tmudClamp01(baseRough),
			isPuddle:  false,
		}
	}

	// Water flood threshold rises monotonically with wetness.
	waterLevel := 0.04 + 0.68*p.wetness
	isPuddle := basinH < waterLevel

	// Smooth water mask inside flooded basins and capillary damp band around the shoreline.
	puddleMask := tmudSmoothstep(waterLevel+0.030, waterLevel-0.030, basinH)
	dampMargin := 0.09 + 0.16*p.wetness
	dampMask := tmudSmoothstep(waterLevel+dampMargin, waterLevel-0.01, basinH)

	// Damp soil around puddles is darker and slicker than dry ridges.
	wetRGB := tmudLerpRGB(rgb, tmudScaleRGB(p.palette.wetDark, 0.92), dampMask*0.58)

	// Subtle sky/canopy reflection sheen across calm puddle surfaces.
	rippleFreq := max(2, p.scale)
	sheenNoise := tmudFBM(u+0.19, v+0.37, rippleFreq, rippleFreq, 2, seed+37)
	puddleDepth := tmudClamp01((waterLevel - basinH) / 0.18)
	waterRGB := tmudLerpRGB(p.palette.water, p.palette.sheen, (0.18+0.38*sheenNoise)*(0.55+0.45*puddleDepth))
	finalRGB := tmudLerpRGB(wetRGB, waterRGB, puddleMask)

	// Heightmap: puddle basins flatten to a low dark floor while mud ridges stay bright.
	puddleFloor := tmudClamp01(0.06 + 0.12*(1.0-puddleDepth) + 0.015*(sheenNoise-0.5))
	finalH := tmudClamp01(tmudLerp(rawH, puddleFloor, puddleMask))

	// Roughness: dry soil ~0.85..0.92, damp rim ~0.32..0.48, mirror-smooth puddles ~0.05..0.06.
	dampRough := tmudLerp(baseRough, 0.34, dampMask*0.85)
	waterRough := 0.05 + 0.02*sheenNoise
	finalRough := tmudClamp01(tmudLerp(dampRough, waterRough, puddleMask))

	return tmudSample{
		rgb:       finalRGB,
		height:    finalH,
		roughness: finalRough,
		isPuddle:  isPuddle,
	}
}

// tmudDomainWarp shifts (u, v) by a strictly periodic fBm displacement vector.
func tmudDomainWarp(u, v float64, px, py int, strength float64, seed int64) (float64, float64) {
	if strength == 0 {
		return u, v
	}
	ampX := strength / float64(px)
	ampY := strength / float64(py)
	wx := (tmudFBM(u, v, px, py, 3, seed+31) - 0.5) * 2.0 * ampX
	wy := (tmudFBM(u+0.37, v+0.19, px, py, 3, seed+97) - 0.5) * 2.0 * ampY
	return u + wx, v + wy
}

// tmudFBM evaluates multi-octave strictly periodic 2D gradient noise normalized to [0, 1].
func tmudFBM(u, v float64, px, py, octaves int, seed int64) float64 {
	sum := 0.0
	amp := 0.5
	ampSum := 0.0
	fx := px
	fy := py
	for i := range octaves {
		n := tmudPerlin(u, v, fx, fy, seed+int64(i)*104729)
		sum += n * amp
		ampSum += amp
		amp *= 0.5
		fx *= 2
		fy *= 2
	}
	if ampSum == 0 {
		return 0.5
	}
	return tmudClamp01(sum / ampSum)
}

// tmudRidgedFBM evaluates multi-octave strictly periodic ridged noise normalized to [0, 1].
func tmudRidgedFBM(u, v float64, px, py, octaves int, seed int64) float64 {
	sum := 0.0
	amp := 0.5
	ampSum := 0.0
	fx := px
	fy := py
	for i := range octaves {
		n := tmudPerlin(u, v, fx, fy, seed+int64(i)*130027)
		r := 1.0 - math.Abs(n*2.0-1.0)
		sum += r * r * amp
		ampSum += amp
		amp *= 0.5
		fx *= 2
		fy *= 2
	}
	if ampSum == 0 {
		return 0.5
	}
	return tmudClamp01(sum / ampSum)
}

// tmudPerlin evaluates strictly periodic 2D gradient noise with integer periods (px, py), mapped to [0, 1].
func tmudPerlin(u, v float64, px, py int, seed int64) float64 {
	fx := u * float64(px)
	fy := v * float64(py)
	x0 := int(math.Floor(fx))
	y0 := int(math.Floor(fy))
	tx := fx - float64(x0)
	ty := fy - float64(y0)

	ix0 := tmudMod(x0, px)
	iy0 := tmudMod(y0, py)
	ix1 := tmudMod(x0+1, px)
	iy1 := tmudMod(y0+1, py)

	n00 := tmudGradDot(ix0, iy0, tx, ty, seed)
	n10 := tmudGradDot(ix1, iy0, tx-1.0, ty, seed)
	n01 := tmudGradDot(ix0, iy1, tx, ty-1.0, seed)
	n11 := tmudGradDot(ix1, iy1, tx-1.0, ty-1.0, seed)

	sx := tmudFade(tx)
	sy := tmudFade(ty)

	nx0 := tmudLerp(n00, n10, sx)
	nx1 := tmudLerp(n01, n11, sx)
	n := tmudLerp(nx0, nx1, sy)

	return tmudClamp01(0.5 + 0.5*n*1.35)
}

// tmudValueNoise evaluates strictly periodic 2D smooth value noise with integer periods (px, py), in [0, 1].
func tmudValueNoise(u, v float64, px, py int, seed int64) float64 {
	fx := u * float64(px)
	fy := v * float64(py)
	x0 := int(math.Floor(fx))
	y0 := int(math.Floor(fy))
	tx := fx - float64(x0)
	ty := fy - float64(y0)

	ix0 := tmudMod(x0, px)
	iy0 := tmudMod(y0, py)
	ix1 := tmudMod(x0+1, px)
	iy1 := tmudMod(y0+1, py)

	v00 := tmudHash2F(ix0, iy0, seed)
	v10 := tmudHash2F(ix1, iy0, seed)
	v01 := tmudHash2F(ix0, iy1, seed)
	v11 := tmudHash2F(ix1, iy1, seed)

	sx := tmudFade(tx)
	sy := tmudFade(ty)

	nx0 := tmudLerp(v00, v10, sx)
	nx1 := tmudLerp(v01, v11, sx)
	return tmudClamp01(tmudLerp(nx0, nx1, sy))
}

func tmudGradDot(ix, iy int, dx, dy float64, seed int64) float64 {
	angle := tmudHash2F(ix, iy, seed) * tmudTwoPi
	return math.Cos(angle)*dx + math.Sin(angle)*dy
}

// tmudVoronoi evaluates strictly periodic 2D Voronoi F1, F2, edge distance (F2-F1),
// winning cell ID, and offset vector (rx, ry) to the nearest feature point.
func tmudVoronoi(u, v float64, px, py int, seed int64) tmudVoronoiSample {
	fx := u * float64(px)
	fy := v * float64(py)
	ix := int(math.Floor(fx))
	iy := int(math.Floor(fy))
	lx := fx - float64(ix)
	ly := fy - float64(iy)

	d1 := math.Inf(1)
	d2 := math.Inf(1)
	cellID := 0.0
	bestRX := 0.0
	bestRY := 0.0

	for dy := -1; dy <= 1; dy++ {
		cy := tmudMod(iy+dy, py)
		for dx := -1; dx <= 1; dx++ {
			cx := tmudMod(ix+dx, px)
			ox := 0.12 + 0.76*tmudHash2F(cx, cy, seed+13)
			oy := 0.12 + 0.76*tmudHash2F(cx, cy, seed+41)
			rx := float64(dx) + ox - lx
			ry := float64(dy) + oy - ly
			dist := math.Hypot(rx, ry)
			if dist < d1 {
				d2 = d1
				d1 = dist
				cellID = tmudHash2F(cx, cy, seed+89)
				bestRX = rx
				bestRY = ry
			} else if dist < d2 {
				d2 = dist
			}
		}
	}
	return tmudVoronoiSample{
		f1:     d1,
		f2:     d2,
		edge:   d2 - d1,
		cellID: cellID,
		rx:     bestRX,
		ry:     bestRY,
	}
}

// tmudSeamMAE measures normalized RGB channel mean absolute error across horizontal (x=0 vs x=W-1)
// and vertical (y=0 vs y=H-1) tile wrap borders.
func tmudSeamMAE(img *image.NRGBA) (horizMAE, vertMAE float64) {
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

// tmudHash2F returns a deterministic pseudo-random float64 in [0, 1) from (x, y, seed).
func tmudHash2F(x, y int, seed int64) float64 {
	h := uint64(0x6a09e667f3bcc908) ^ uint64(seed)*0x9e3779b97f4a7c15 ^ uint64(int64(x))*0xbf58476d1ce4e5b9 ^ uint64(int64(y))*0x94d049bb133111eb
	h ^= h >> 30
	h *= 0xbf58476d1ce4e5b9
	h ^= h >> 27
	h *= 0x94d049bb133111eb
	h ^= h >> 31
	return float64(h>>11) * (1.0 / (1 << 53))
}

func tmudMod(a, n int) int {
	if n <= 0 {
		return 0
	}
	r := a % n
	if r < 0 {
		r += n
	}
	return r
}

func tmudFade(t float64) float64 {
	return t * t * t * (t*(t*6.0-15.0) + 10.0)
}

func tmudLerp(a, b, t float64) float64 {
	return a + (b-a)*t
}

func tmudClamp01(v float64) float64 {
	if v < 0 {
		return 0
	}
	if v > 1 {
		return 1
	}
	return v
}

func tmudSmoothstep(edge0, edge1, x float64) float64 {
	if edge0 == edge1 {
		if x < edge0 {
			return 0
		}
		return 1
	}
	t := tmudClamp01((x - edge0) / (edge1 - edge0))
	return t * t * (3.0 - 2.0*t)
}

func tmudLerpRGB(a, b [3]float64, t float64) [3]float64 {
	t = tmudClamp01(t)
	return [3]float64{
		a[0] + (b[0]-a[0])*t,
		a[1] + (b[1]-a[1])*t,
		a[2] + (b[2]-a[2])*t,
	}
}

func tmudScaleRGB(c [3]float64, s float64) [3]float64 {
	return [3]float64{
		tmudClamp01(c[0] * s),
		tmudClamp01(c[1] * s),
		tmudClamp01(c[2] * s),
	}
}

func tmudAddRGB(c [3]float64, d float64) [3]float64 {
	return [3]float64{
		tmudClamp01(c[0] + d),
		tmudClamp01(c[1] + d),
		tmudClamp01(c[2] + d),
	}
}

func tmudQuantizeU8(v float64) uint8 {
	v = tmudClamp01(v)
	return uint8(math.Round(v * 255.0))
}

func tmudRound6(v float64) float64 {
	return math.Round(v*1e6) / 1e6
}
