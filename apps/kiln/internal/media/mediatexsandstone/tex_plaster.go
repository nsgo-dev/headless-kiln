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

// TexPlasterMode names a procedural architectural plaster or wall-finish synthesis mode.
type TexPlasterMode string

const (
	TexPlasterStucco  TexPlasterMode = "stucco"
	TexPlasterAdobe   TexPlasterMode = "adobe"
	TexPlasterDrywall TexPlasterMode = "drywall"
	TexPlasterPeeling TexPlasterMode = "peeling"
)

// TexPlasterPreset names a curated architectural plaster color palette.
type TexPlasterPreset string

const (
	TexPlasterWarmCream       TexPlasterPreset = "warm-cream"
	TexPlasterTerracottaAdobe TexPlasterPreset = "terracotta-adobe"
	TexPlasterSageStucco      TexPlasterPreset = "sage-stucco"
	TexPlasterAgedOchre       TexPlasterPreset = "aged-ochre"
	TexPlasterHauntedTeal     TexPlasterPreset = "haunted-teal"
	TexPlasterGalleryWhite    TexPlasterPreset = "gallery-white"
)

const (
	DefaultTexPlasterWidth     = 512
	DefaultTexPlasterHeight    = 512
	MinTexPlasterDim           = 16
	MaxTexPlasterDim           = 4096
	DefaultTexPlasterMode      = TexPlasterStucco
	DefaultTexPlasterPreset    = TexPlasterWarmCream
	DefaultTexPlasterScale     = 4
	MinTexPlasterScale         = 1
	MaxTexPlasterScale         = 32
	DefaultTexPlasterRoughness = 0.4
	MinTexPlasterRoughness     = 0.0
	MaxTexPlasterRoughness     = 1.0
	DefaultTexPlasterDamage    = 0.2
	MinTexPlasterDamage        = 0.0
	MaxTexPlasterDamage        = 1.0
	DefaultTexPlasterSeed      = int64(1)
)

const tplsTwoPi = 2.0 * math.Pi

// ListTexPlasterModes returns all supported texplaster mode names in canonical order.
func ListTexPlasterModes() []string {
	return []string{
		string(TexPlasterStucco),
		string(TexPlasterAdobe),
		string(TexPlasterDrywall),
		string(TexPlasterPeeling),
	}
}

// ParseTexPlasterMode validates and normalizes a texplaster mode name.
func ParseTexPlasterMode(raw string) (TexPlasterMode, error) {
	m := TexPlasterMode(strings.ToLower(strings.TrimSpace(raw)))
	switch m {
	case TexPlasterStucco, TexPlasterAdobe, TexPlasterDrywall, TexPlasterPeeling:
		return m, nil
	default:
		return "", fmt.Errorf("unknown gen tex plaster mode %q (want %s)", raw, strings.Join(ListTexPlasterModes(), ", "))
	}
}

// ListTexPlasterPresets returns all supported texplaster preset names in canonical order.
func ListTexPlasterPresets() []string {
	return []string{
		string(TexPlasterWarmCream),
		string(TexPlasterTerracottaAdobe),
		string(TexPlasterSageStucco),
		string(TexPlasterAgedOchre),
		string(TexPlasterHauntedTeal),
		string(TexPlasterGalleryWhite),
	}
}

// ParseTexPlasterPreset validates and normalizes a texplaster preset name.
func ParseTexPlasterPreset(raw string) (TexPlasterPreset, error) {
	p := TexPlasterPreset(strings.ToLower(strings.TrimSpace(raw)))
	switch p {
	case TexPlasterWarmCream,
		TexPlasterTerracottaAdobe,
		TexPlasterSageStucco,
		TexPlasterAgedOchre,
		TexPlasterHauntedTeal,
		TexPlasterGalleryWhite:
		return p, nil
	default:
		return "", fmt.Errorf("unknown gen tex plaster preset %q (want %s)", raw, strings.Join(ListTexPlasterPresets(), ", "))
	}
}

// TexPlasterOptions configures GenerateTexPlaster and GenerateTexPlasterFile.
// Zero-value fields use defaults; set RoughnessSet or DamageSet to explicitly pass 0.
type TexPlasterOptions struct {
	Width        int
	Height       int
	Mode         TexPlasterMode
	Preset       TexPlasterPreset
	Scale        int
	Roughness    float64
	RoughnessSet bool
	Damage       float64
	DamageSet    bool
	HeightMap    bool
	Seed         int64
}

// DefaultTexPlasterOptions returns TexPlasterOptions populated with defaults.
func DefaultTexPlasterOptions() TexPlasterOptions {
	return TexPlasterOptions{
		Width:        DefaultTexPlasterWidth,
		Height:       DefaultTexPlasterHeight,
		Mode:         DefaultTexPlasterMode,
		Preset:       DefaultTexPlasterPreset,
		Scale:        DefaultTexPlasterScale,
		Roughness:    DefaultTexPlasterRoughness,
		RoughnessSet: true,
		Damage:       DefaultTexPlasterDamage,
		DamageSet:    true,
		HeightMap:    false,
		Seed:         DefaultTexPlasterSeed,
	}
}

// TexPlasterReport summarizes a generated seamless architectural plaster texture.
type TexPlasterReport struct {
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

type tplsPalette struct {
	base      [3]float64
	highlight [3]float64
	shadow    [3]float64
	undercoat [3]float64
	stripe    [3]float64
	accent    [3]float64
}

type tplsParams struct {
	width     int
	height    int
	mode      TexPlasterMode
	preset    TexPlasterPreset
	scale     int
	roughness float64
	damage    float64
	heightMap bool
	seed      int64
	palette   tplsPalette
}

type tplsVoronoiSample struct {
	f1     float64
	f2     float64
	edge   float64
	cellID float64
	rx     float64
	ry     float64
	angle  float64
}

// GenerateTexPlaster synthesizes a strictly 2D-periodic seamless architectural plaster,
// stucco, adobe, drywall, or peeling wallpaper PBR albedo or height/bump map.
func GenerateTexPlaster(opts TexPlasterOptions) (*image.NRGBA, TexPlasterReport, error) {
	p, err := tplsResolve(opts)
	if err != nil {
		return nil, TexPlasterReport{}, err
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
			var height float64

			switch p.mode {
			case TexPlasterAdobe:
				rgb, height = tplsEvalAdobe(u, v, p)
			case TexPlasterDrywall:
				rgb, height = tplsEvalDrywall(u, v, p)
			case TexPlasterPeeling:
				rgb, height = tplsEvalPeeling(u, v, p)
			default: // TexPlasterStucco
				rgb, height = tplsEvalStucco(u, v, p)
			}

			height = tplsClamp01(height)
			o := rowOff + x*4
			if p.heightMap {
				g := tplsQuantizeU8(height)
				img.Pix[o+0] = g
				img.Pix[o+1] = g
				img.Pix[o+2] = g
				img.Pix[o+3] = 255
				lumSum += float64(g) / 255.0
			} else {
				r := tplsQuantizeU8(rgb[0])
				g := tplsQuantizeU8(rgb[1])
				b := tplsQuantizeU8(rgb[2])
				img.Pix[o+0] = r
				img.Pix[o+1] = g
				img.Pix[o+2] = b
				img.Pix[o+3] = 255
				lumSum += (0.2126*float64(r) + 0.7152*float64(g) + 0.0722*float64(b)) / 255.0
			}
		}
	}

	hDiff, vDiff := tplsSeamMAE(img)
	report := TexPlasterReport{
		Width:            p.width,
		Height:           p.height,
		Mode:             string(p.mode),
		Preset:           string(p.preset),
		Scale:            p.scale,
		HeightMap:        p.heightMap,
		MeanLuminance:    tplsRound6(lumSum / float64(p.width*p.height)),
		SeamlessEdgeDiff: tplsRound6(0.5 * (hDiff + vDiff)),
	}
	return img, report, nil
}

// GenerateTexPlasterFile generates a seamless plaster texture and writes it atomically as PNG.
func GenerateTexPlasterFile(outPath string, opts TexPlasterOptions) (TexPlasterReport, error) {
	if strings.TrimSpace(outPath) == "" {
		return TexPlasterReport{}, fmt.Errorf("media: output path is required")
	}
	img, report, err := GenerateTexPlaster(opts)
	if err != nil {
		return TexPlasterReport{}, err
	}
	dir := filepath.Dir(outPath)
	if dir != "" && dir != "." {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return TexPlasterReport{}, fmt.Errorf("media: create output directory %s: %w", dir, err)
		}
	}
	if err := mediaexr.WritePNG(outPath, img); err != nil {
		return TexPlasterReport{}, err
	}
	report.Output = outPath
	return report, nil
}

func tplsResolve(opts TexPlasterOptions) (tplsParams, error) {
	mode := opts.Mode
	if strings.TrimSpace(string(mode)) == "" {
		mode = DefaultTexPlasterMode
	}
	mode, err := ParseTexPlasterMode(string(mode))
	if err != nil {
		return tplsParams{}, fmt.Errorf("media: %w", err)
	}

	preset := opts.Preset
	if strings.TrimSpace(string(preset)) == "" {
		preset = DefaultTexPlasterPreset
	}
	preset, err = ParseTexPlasterPreset(string(preset))
	if err != nil {
		return tplsParams{}, fmt.Errorf("media: %w", err)
	}

	w := opts.Width
	if w == 0 {
		w = DefaultTexPlasterWidth
	}
	if w < MinTexPlasterDim || w > MaxTexPlasterDim {
		return tplsParams{}, fmt.Errorf("media: width must be between %d and %d, got %d", MinTexPlasterDim, MaxTexPlasterDim, w)
	}

	h := opts.Height
	if h == 0 {
		h = DefaultTexPlasterHeight
	}
	if h < MinTexPlasterDim || h > MaxTexPlasterDim {
		return tplsParams{}, fmt.Errorf("media: height must be between %d and %d, got %d", MinTexPlasterDim, MaxTexPlasterDim, h)
	}

	scale := opts.Scale
	if scale == 0 {
		scale = DefaultTexPlasterScale
	}
	if scale < MinTexPlasterScale || scale > MaxTexPlasterScale {
		return tplsParams{}, fmt.Errorf("media: scale must be between %d and %d, got %d", MinTexPlasterScale, MaxTexPlasterScale, scale)
	}

	roughness := opts.Roughness
	if !opts.RoughnessSet && roughness == 0 {
		roughness = DefaultTexPlasterRoughness
	}
	if math.IsNaN(roughness) || math.IsInf(roughness, 0) || roughness < MinTexPlasterRoughness || roughness > MaxTexPlasterRoughness {
		return tplsParams{}, fmt.Errorf("media: roughness must be between %g and %g, got %v", MinTexPlasterRoughness, MaxTexPlasterRoughness, roughness)
	}

	damage := opts.Damage
	if !opts.DamageSet && damage == 0 {
		damage = DefaultTexPlasterDamage
	}
	if math.IsNaN(damage) || math.IsInf(damage, 0) || damage < MinTexPlasterDamage || damage > MaxTexPlasterDamage {
		return tplsParams{}, fmt.Errorf("media: damage must be between %g and %g, got %v", MinTexPlasterDamage, MaxTexPlasterDamage, damage)
	}

	seed := opts.Seed
	if seed == 0 {
		seed = DefaultTexPlasterSeed
	}

	return tplsParams{
		width:     w,
		height:    h,
		mode:      mode,
		preset:    preset,
		scale:     scale,
		roughness: roughness,
		damage:    damage,
		heightMap: opts.HeightMap,
		seed:      seed,
		palette:   tplsPresetPalette(preset),
	}, nil
}

func tplsPresetPalette(preset TexPlasterPreset) tplsPalette {
	switch preset {
	case TexPlasterTerracottaAdobe:
		return tplsPalette{
			base:      [3]float64{0.76, 0.44, 0.31},
			highlight: [3]float64{0.86, 0.57, 0.42},
			shadow:    [3]float64{0.54, 0.29, 0.20},
			undercoat: [3]float64{0.55, 0.50, 0.45},
			stripe:    [3]float64{0.66, 0.36, 0.25},
			accent:    [3]float64{0.84, 0.74, 0.52},
		}
	case TexPlasterSageStucco:
		return tplsPalette{
			base:      [3]float64{0.63, 0.69, 0.59},
			highlight: [3]float64{0.76, 0.81, 0.72},
			shadow:    [3]float64{0.46, 0.52, 0.43},
			undercoat: [3]float64{0.55, 0.56, 0.53},
			stripe:    [3]float64{0.54, 0.61, 0.51},
			accent:    [3]float64{0.44, 0.48, 0.40},
		}
	case TexPlasterAgedOchre:
		return tplsPalette{
			base:      [3]float64{0.81, 0.64, 0.36},
			highlight: [3]float64{0.91, 0.76, 0.49},
			shadow:    [3]float64{0.60, 0.44, 0.22},
			undercoat: [3]float64{0.57, 0.55, 0.50},
			stripe:    [3]float64{0.72, 0.54, 0.29},
			accent:    [3]float64{0.50, 0.37, 0.20},
		}
	case TexPlasterHauntedTeal:
		return tplsPalette{
			base:      [3]float64{0.30, 0.44, 0.45},
			highlight: [3]float64{0.42, 0.56, 0.56},
			shadow:    [3]float64{0.18, 0.28, 0.30},
			undercoat: [3]float64{0.52, 0.53, 0.51},
			stripe:    [3]float64{0.23, 0.35, 0.37},
			accent:    [3]float64{0.45, 0.40, 0.32},
		}
	case TexPlasterGalleryWhite:
		return tplsPalette{
			base:      [3]float64{0.93, 0.92, 0.90},
			highlight: [3]float64{0.98, 0.98, 0.96},
			shadow:    [3]float64{0.80, 0.79, 0.76},
			undercoat: [3]float64{0.58, 0.58, 0.56},
			stripe:    [3]float64{0.86, 0.85, 0.82},
			accent:    [3]float64{0.72, 0.71, 0.68},
		}
	default: // TexPlasterWarmCream
		return tplsPalette{
			base:      [3]float64{0.88, 0.83, 0.74},
			highlight: [3]float64{0.95, 0.91, 0.84},
			shadow:    [3]float64{0.72, 0.65, 0.55},
			undercoat: [3]float64{0.56, 0.55, 0.52},
			stripe:    [3]float64{0.80, 0.74, 0.63},
			accent:    [3]float64{0.62, 0.54, 0.42},
		}
	}
}

// tplsEvalStucco synthesizes troweled Venetian / Mediterranean lime stucco with sweeping
// trowel arcs, fine sand pits, soft lime-wash mottling, and optional hairline cracks.
func tplsEvalStucco(u, v float64, p tplsParams) ([3]float64, float64) {
	// Sweeping trowel arcs via domain-warped Voronoi passes and curved stroke bands.
	wu, wv := tplsDomainWarp(u, v, p.scale, p.scale, 0.28, p.seed+101)
	vor := tplsVoronoi(wu, wv, p.scale*2, p.scale*2, p.seed+211)

	// Directional arc bands inside each trowel pass simulate broad steel-trowel sweeps.
	arcPhase := vor.f1*3.2 + 0.35*(vor.rx*math.Cos(vor.angle)+vor.ry*math.Sin(vor.angle))
	arcWave := 0.5 + 0.5*math.Sin(arcPhase*tplsTwoPi)
	trowelRidge := (1.0 - tplsSmoothstep(0.02, 0.22, vor.edge)) * (0.55 + 0.45*arcWave)
	trowelSweep := 0.55*arcWave + 0.45*vor.cellID

	// Soft lime-wash tonal mottling across the wall.
	wash := tplsFBM(wu+0.17, wv+0.31, p.scale, p.scale, 4, p.seed+307)
	fineGrain := tplsFBM(u+0.41, v+0.13, p.scale*6, p.scale*6, 3, p.seed+409)
	pitNoise := tplsFBM(u+0.73, v+0.59, p.scale*12, p.scale*12, 2, p.seed+521)
	sandPits := 1.0 - tplsSmoothstep(0.18, 0.38, pitNoise)

	// Hairline cracks and subtle damp mottling controlled by damage.
	crack := 0.0
	stain := 0.0
	if p.damage > 0 {
		cu, cv := tplsDomainWarp(u, v, p.scale*2, p.scale*2, 0.24, p.seed+613)
		cVor := tplsVoronoi(cu, cv, p.scale*2, p.scale*2, p.seed+701)
		crackZone := tplsSmoothstep(0.72-0.48*p.damage, 0.88-0.32*p.damage, tplsFBM(u+0.23, v+0.67, p.scale, p.scale, 3, p.seed+809))
		crackWidth := 0.018 + 0.032*p.damage
		crack = (1.0 - tplsSmoothstep(0.0, crackWidth, cVor.edge)) * crackZone * (0.45 + 0.55*p.damage)

		stainField := tplsFBM(u+0.53, v+0.19, p.scale, p.scale, 4, p.seed+907)
		stain = tplsSmoothstep(0.68-0.32*p.damage, 0.92-0.15*p.damage, stainField) * p.damage * 0.65
	}

	// Compose stucco albedo: lime-wash base -> burnished trowel highlights -> sand pits & cracks.
	rgb := tplsLerpRGB(p.palette.shadow, p.palette.base, tplsSmoothstep(0.18, 0.72, wash))
	rgb = tplsLerpRGB(rgb, p.palette.highlight, tplsSmoothstep(0.48, 0.92, 0.55*wash+0.45*trowelSweep)*0.65)
	rgb = tplsLerpRGB(rgb, p.palette.highlight, trowelRidge*(0.16+0.22*p.roughness))
	rgb = tplsLerpRGB(rgb, p.palette.shadow, sandPits*(0.18+0.34*p.roughness))
	rgb = tplsLerpRGB(rgb, p.palette.accent, (1.0-fineGrain)*0.12*p.roughness)

	if stain > 0 {
		stainColor := tplsTintRGB(p.palette.shadow, [3]float64{0.82, 0.80, 0.76})
		rgb = tplsLerpRGB(rgb, stainColor, stain)
	}
	if crack > 0 {
		crackColor := tplsScaleRGB(p.palette.shadow, 0.48)
		rgb = tplsLerpRGB(rgb, crackColor, tplsClamp01(crack*0.92))
	}

	// Height: trowel ridges bright, sand pits and hairline cracks dark.
	roughAmp := 0.25 + 0.75*p.roughness
	height := 0.56 +
		(trowelSweep-0.5)*0.16*roughAmp +
		trowelRidge*0.28*roughAmp +
		(fineGrain-0.5)*0.12*roughAmp -
		sandPits*0.26*roughAmp -
		crack*0.52

	return rgb, tplsClamp01(height)
}

// tplsEvalAdobe synthesizes thick hand-daubed mud plaster with broad organic undulations,
// tiny dry straw/grit inclusions, and warm sun-baked shrinkage cracks.
func tplsEvalAdobe(u, v float64, p tplsParams) ([3]float64, float64) {
	wu, wv := tplsDomainWarp(u, v, p.scale, p.scale, 0.30, p.seed+1009)

	// Broad hand-daub swells and soft rounded mud undulations.
	daubMacro := tplsFBM(wu, wv, p.scale, p.scale, 4, p.seed+1103)
	daubVor := tplsVoronoi(wu, wv, p.scale*2, p.scale*2, p.seed+1201)
	mound := 1.0 - tplsSmoothstep(0.0, 0.82, daubVor.f1)
	undulation := 0.62*daubMacro + 0.38*mound

	// Coarse earthen grit and sand texture.
	grit := tplsFBM(u+0.31, v+0.47, p.scale*5, p.scale*5, 4, p.seed+1307)
	fineSand := tplsFBM(u+0.61, v+0.23, p.scale*10, p.scale*10, 2, p.seed+1409)

	// Tiny straw/chaff inclusions scattered periodically in Voronoi micro-cells.
	strawVor := tplsVoronoi(u+0.11, v+0.29, p.scale*6, p.scale*6, p.seed+1511)
	ca, sa := math.Cos(strawVor.angle), math.Sin(strawVor.angle)
	along := math.Abs(strawVor.rx*ca + strawVor.ry*sa)
	across := math.Abs(-strawVor.rx*sa + strawVor.ry*ca)
	strawMask := 0.0
	if strawVor.cellID > 0.58 {
		strawMask = (1.0 - tplsSmoothstep(0.02, 0.06, across)) * (1.0 - tplsSmoothstep(0.18, 0.34, along))
	}

	// Sun-baked mud shrinkage cracks driven by damage.
	crack := 0.0
	if p.damage > 0 {
		cu, cv := tplsDomainWarp(u, v, p.scale*2, p.scale*2, 0.22, p.seed+1607)
		cVor1 := tplsVoronoi(cu, cv, p.scale*2, p.scale*2, p.seed+1709)
		cVor2 := tplsVoronoi(cu+0.37, cv+0.19, p.scale*4, p.scale*4, p.seed+1801)
		zone := tplsSmoothstep(0.65-0.50*p.damage, 0.84-0.30*p.damage, tplsFBM(u+0.17, v+0.43, p.scale, p.scale, 3, p.seed+1907))
		w1 := 0.022 + 0.045*p.damage
		w2 := 0.014 + 0.028*p.damage
		c1 := 1.0 - tplsSmoothstep(0.0, w1, cVor1.edge)
		c2 := (1.0 - tplsSmoothstep(0.0, w2, cVor2.edge)) * 0.65
		crack = max(c1, c2) * zone * (0.50 + 0.50*p.damage)
	}

	// Compose earthy adobe albedo.
	rgb := tplsLerpRGB(p.palette.shadow, p.palette.base, tplsSmoothstep(0.18, 0.68, undulation))
	rgb = tplsLerpRGB(rgb, p.palette.highlight, tplsSmoothstep(0.62, 0.94, undulation)*0.55)
	rgb = tplsLerpRGB(rgb, p.palette.shadow, (1.0-grit)*(0.18+0.26*p.roughness))
	rgb = tplsLerpRGB(rgb, p.palette.highlight, tplsSmoothstep(0.68, 0.92, fineSand)*0.14*p.roughness)
	if strawMask > 0.01 {
		strawCol := tplsBlendHighlight(p.palette.accent, [3]float64{0.92, 0.84, 0.62}, 0.45)
		rgb = tplsLerpRGB(rgb, strawCol, strawMask*0.78)
	}
	if crack > 0 {
		crackCol := tplsScaleRGB(p.palette.shadow, 0.42)
		rgb = tplsLerpRGB(rgb, crackCol, tplsClamp01(crack*0.95))
	}

	roughAmp := 0.30 + 0.70*p.roughness
	height := 0.48 +
		(undulation-0.5)*0.42*roughAmp +
		(grit-0.5)*0.22*roughAmp +
		(fineSand-0.5)*0.10*roughAmp -
		strawMask*0.08 -
		crack*0.56

	return rgb, tplsClamp01(height)
}

// tplsEvalDrywall synthesizes painted interior drywall / eggshell latex with subtle
// orange-peel roller stipple and optional settlement hairline cracks or scuffing.
func tplsEvalDrywall(u, v float64, p tplsParams) ([3]float64, float64) {
	// Fine orange-peel dimples and paint roller stipple.
	peelVor := tplsVoronoi(u, v, p.scale*8, p.scale*8, p.seed+2003)
	orangePeel := 1.0 - tplsSmoothstep(0.12, 0.62, peelVor.f1)
	rollerMicro := tplsFBM(u+0.29, v+0.41, p.scale*12, p.scale*12, 3, p.seed+2111)

	// Very subtle vertical paint-roller pass variation and broad wall-float softness.
	rollerPass := tplsFBM(u+0.13, v+0.07, p.scale*2, p.scale, 3, p.seed+2207)
	wallFloat := tplsFBM(u, v, p.scale, p.scale, 3, p.seed+2309)

	// Settlement hairline cracks and subtle scuff/water mottling from damage.
	crack := 0.0
	scuff := 0.0
	if p.damage > 0 {
		cu, cv := tplsDomainWarp(u, v, p.scale*2, p.scale*2, 0.16, p.seed+2411)
		cVor := tplsVoronoi(cu, cv, p.scale*2, p.scale*2, p.seed+2503)
		cZone := tplsSmoothstep(0.76-0.42*p.damage, 0.90-0.28*p.damage, tplsFBM(u+0.47, v+0.19, p.scale, p.scale, 3, p.seed+2609))
		cWidth := 0.012 + 0.022*p.damage
		crack = (1.0 - tplsSmoothstep(0.0, cWidth, cVor.edge)) * cZone * (0.45 + 0.55*p.damage)

		scuffField := tplsFBM(u+0.67, v+0.37, p.scale*2, p.scale*2, 4, p.seed+2707)
		scuff = tplsSmoothstep(0.70-0.30*p.damage, 0.92-0.14*p.damage, scuffField) * p.damage * 0.55
	}

	// Subtle tonal range characteristic of painted eggshell drywall.
	stipple := 0.55*orangePeel + 0.45*rollerMicro
	rgb := tplsLerpRGB(p.palette.shadow, p.palette.base, 0.55+0.45*tplsSmoothstep(0.15, 0.85, wallFloat))
	rgb = tplsLerpRGB(rgb, p.palette.highlight, tplsSmoothstep(0.45, 0.88, 0.5*rollerPass+0.5*stipple)*(0.18+0.20*p.roughness))
	rgb = tplsLerpRGB(rgb, p.palette.shadow, (1.0-stipple)*(0.06+0.16*p.roughness))

	if scuff > 0 {
		rgb = tplsLerpRGB(rgb, p.palette.shadow, scuff*0.65)
	}
	if crack > 0 {
		crackCol := tplsScaleRGB(p.palette.shadow, 0.52)
		rgb = tplsLerpRGB(rgb, crackCol, tplsClamp01(crack*0.88))
	}

	roughAmp := 0.18 + 0.82*p.roughness
	height := 0.64 +
		(wallFloat-0.5)*0.08 +
		(orangePeel-0.5)*0.24*roughAmp +
		(rollerMicro-0.5)*0.16*roughAmp -
		scuff*0.08 -
		crack*0.46

	return rgb, tplsClamp01(height)
}

// tplsEvalPeeling synthesizes aged painted plaster or antique striped wallpaper flaking away
// in irregular Voronoi patches to expose a recessed raw gray lime undercoat.
func tplsEvalPeeling(u, v float64, p tplsParams) ([3]float64, float64) {
	// Organic domain warp makes flaking edges jagged and irregular.
	wu, wv := tplsDomainWarp(u, v, p.scale*2, p.scale*2, 0.24, p.seed+3001)
	vor := tplsVoronoi(wu, wv, p.scale*2, p.scale*2, p.seed+3109)

	// Per-patch decay score blends macro dampness with Voronoi patch propensity.
	macroDecay := tplsFBM(u+0.19, v+0.43, p.scale, p.scale, 4, p.seed+3203)
	patchScore := tplsClamp01(0.58*macroDecay + 0.42*vor.cellID)

	// Even at low damage, peeling mode shows characteristic flaked patches; higher damage widens them.
	peelCoverage := 0.24 + 0.58*p.damage
	threshold := 1.0 - peelCoverage

	peeledCore := tplsSmoothstep(threshold-0.045, threshold+0.045, patchScore)
	// Cracks along Voronoi borders start peeling before the patch interior detaches.
	borderCrack := (1.0 - tplsSmoothstep(0.015, 0.11, vor.edge)) * tplsSmoothstep(threshold-0.16, threshold+0.06, patchScore)
	peelMask := tplsClamp01(max(peeledCore, borderCrack*0.85))

	// Top coat: aged antique striped wallpaper / painted plaster with water stains.
	stripeFreq := float64(p.scale * 4)
	stripeWave := 0.5 + 0.5*math.Cos(u*stripeFreq*tplsTwoPi)
	stripeMask := tplsSmoothstep(0.32, 0.68, stripeWave)
	paperGrain := tplsFBM(u+0.37, v+0.17, p.scale*8, p.scale*8, 3, p.seed+3301)
	ageStain := tplsFBM(u+0.53, v+0.67, p.scale*2, p.scale*2, 4, p.seed+3407)

	topRGB := tplsLerpRGB(p.palette.base, p.palette.stripe, stripeMask*0.68)
	topRGB = tplsLerpRGB(topRGB, p.palette.highlight, tplsSmoothstep(0.55, 0.90, paperGrain)*0.16)
	topRGB = tplsLerpRGB(topRGB, p.palette.shadow, tplsSmoothstep(0.45, 0.88, ageStain)*(0.25+0.35*p.damage))

	// Curled bright lip along the intact paint/wallpaper edge just before the flake drops off.
	curlLip := tplsSmoothstep(0.04, 0.22, peelMask) * (1.0 - tplsSmoothstep(0.24, 0.48, peelMask))
	topRGB = tplsBlendHighlight(topRGB, p.palette.highlight, curlLip*0.42)

	// Exposed raw gray lime undercoat inside peeled patches with sandy grit and micro-cracks.
	underGrit := tplsFBM(wu+0.23, wv+0.61, p.scale*6, p.scale*6, 4, p.seed+3511)
	underSand := tplsFBM(u+0.71, v+0.13, p.scale*12, p.scale*12, 2, p.seed+3607)
	underDark := tplsScaleRGB(p.palette.undercoat, 0.72)
	underLight := tplsScaleRGB(p.palette.undercoat, 1.14)
	underRGB := tplsLerpRGB(underDark, underLight, tplsSmoothstep(0.20, 0.82, 0.65*underGrit+0.35*underSand))

	// Narrow cast shadow right inside the peeling rim where the lifted edge overhangs the undercoat.
	rimShadow := tplsSmoothstep(0.38, 0.56, peelMask) * (1.0 - tplsSmoothstep(0.58, 0.82, peelMask))
	underRGB = tplsScaleRGB(underRGB, 1.0-rimShadow*0.36)

	outRGB := tplsLerpRGB(topRGB, underRGB, tplsSmoothstep(0.34, 0.66, peelMask))

	// Height: intact top coat sits high, curled lip peaks, exposed lime undercoat sits recessed.
	roughAmp := 0.25 + 0.75*p.roughness
	topHeight := 0.74 + (paperGrain-0.5)*0.09*roughAmp + curlLip*0.20
	underHeight := 0.28 + (underGrit-0.5)*0.20*roughAmp + (underSand-0.5)*0.10*roughAmp - rimShadow*0.08
	height := tplsLerp(topHeight, underHeight, tplsSmoothstep(0.30, 0.65, peelMask))

	return outRGB, tplsClamp01(height)
}

// tplsDomainWarp shifts (u, v) by a strictly periodic fBm displacement vector.
func tplsDomainWarp(u, v float64, px, py int, strength float64, seed int64) (float64, float64) {
	if strength == 0 {
		return u, v
	}
	ampX := strength / float64(px)
	ampY := strength / float64(py)
	wx := (tplsFBM(u, v, px, py, 3, seed+31) - 0.5) * 2.0 * ampX
	wy := (tplsFBM(u+0.37, v+0.19, px, py, 3, seed+97) - 0.5) * 2.0 * ampY
	return u + wx, v + wy
}

// tplsFBM evaluates multi-octave strictly periodic 2D gradient noise normalized to [0, 1].
func tplsFBM(u, v float64, px, py, octaves int, seed int64) float64 {
	sum := 0.0
	amp := 0.5
	ampSum := 0.0
	fx := px
	fy := py
	for i := range octaves {
		n := tplsPerlin(u, v, fx, fy, seed+int64(i)*104729)
		sum += n * amp
		ampSum += amp
		amp *= 0.5
		fx *= 2
		fy *= 2
	}
	if ampSum == 0 {
		return 0.5
	}
	return tplsClamp01(sum / ampSum)
}

// tplsPerlin evaluates strictly periodic 2D gradient noise with integer periods (px, py), mapped to [0, 1].
func tplsPerlin(u, v float64, px, py int, seed int64) float64 {
	fx := u * float64(px)
	fy := v * float64(py)
	x0 := int(math.Floor(fx))
	y0 := int(math.Floor(fy))
	tx := fx - float64(x0)
	ty := fy - float64(y0)

	ix0 := tplsMod(x0, px)
	iy0 := tplsMod(y0, py)
	ix1 := tplsMod(x0+1, px)
	iy1 := tplsMod(y0+1, py)

	n00 := tplsGradDot(ix0, iy0, tx, ty, seed)
	n10 := tplsGradDot(ix1, iy0, tx-1.0, ty, seed)
	n01 := tplsGradDot(ix0, iy1, tx, ty-1.0, seed)
	n11 := tplsGradDot(ix1, iy1, tx-1.0, ty-1.0, seed)

	sx := tplsFade(tx)
	sy := tplsFade(ty)

	nx0 := tplsLerp(n00, n10, sx)
	nx1 := tplsLerp(n01, n11, sx)
	n := tplsLerp(nx0, nx1, sy)

	return tplsClamp01(0.5 + 0.5*n*1.35)
}

func tplsGradDot(ix, iy int, dx, dy float64, seed int64) float64 {
	angle := tplsHash2F(ix, iy, seed) * tplsTwoPi
	return math.Cos(angle)*dx + math.Sin(angle)*dy
}

// tplsVoronoi evaluates strictly periodic 2D Voronoi F1, F2, edge distance (F2-F1),
// winning cell ID, relative vector to cell site, and per-cell random orientation.
func tplsVoronoi(u, v float64, px, py int, seed int64) tplsVoronoiSample {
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
	bestAngle := 0.0

	for dy := -1; dy <= 1; dy++ {
		cy := tplsMod(iy+dy, py)
		for dx := -1; dx <= 1; dx++ {
			cx := tplsMod(ix+dx, px)
			ox := 0.12 + 0.76*tplsHash2F(cx, cy, seed+13)
			oy := 0.12 + 0.76*tplsHash2F(cx, cy, seed+41)
			rx := float64(dx) + ox - lx
			ry := float64(dy) + oy - ly
			dist := math.Hypot(rx, ry)
			if dist < d1 {
				d2 = d1
				d1 = dist
				cellID = tplsHash2F(cx, cy, seed+89)
				bestRX = rx
				bestRY = ry
				bestAngle = tplsHash2F(cx, cy, seed+157) * tplsTwoPi
			} else if dist < d2 {
				d2 = dist
			}
		}
	}
	return tplsVoronoiSample{
		f1:     d1,
		f2:     d2,
		edge:   d2 - d1,
		cellID: cellID,
		rx:     bestRX,
		ry:     bestRY,
		angle:  bestAngle,
	}
}

// tplsSeamMAE measures normalized RGB channel mean absolute error across horizontal (x=0 vs x=W-1)
// and vertical (y=0 vs y=H-1) tile wrap borders.
func tplsSeamMAE(img *image.NRGBA) (horizMAE, vertMAE float64) {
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

// tplsHash2F returns a deterministic pseudo-random float64 in [0, 1) from (x, y, seed).
func tplsHash2F(x, y int, seed int64) float64 {
	h := uint64(0x6a09e667f3bcc908) ^ uint64(seed)*0x9e3779b97f4a7c15 ^ uint64(int64(x))*0xbf58476d1ce4e5b9 ^ uint64(int64(y))*0x94d049bb133111eb
	h ^= h >> 30
	h *= 0xbf58476d1ce4e5b9
	h ^= h >> 27
	h *= 0x94d049bb133111eb
	h ^= h >> 31
	return float64(h>>11) * (1.0 / (1 << 53))
}

func tplsFade(t float64) float64 {
	return t * t * t * (t*(t*6.0-15.0) + 10.0)
}

func tplsSmoothstep(edge0, edge1, x float64) float64 {
	if edge1 <= edge0 {
		if x < edge0 {
			return 0
		}
		return 1
	}
	t := tplsClamp01((x - edge0) / (edge1 - edge0))
	return t * t * (3.0 - 2.0*t)
}

func tplsMod(a, m int) int {
	r := a % m
	if r < 0 {
		r += m
	}
	return r
}

func tplsClamp01(v float64) float64 {
	if v < 0 {
		return 0
	}
	if v > 1 {
		return 1
	}
	return v
}

func tplsLerp(a, b, t float64) float64 {
	return a + (b-a)*t
}

func tplsLerpRGB(a, b [3]float64, t float64) [3]float64 {
	return [3]float64{
		a[0] + (b[0]-a[0])*t,
		a[1] + (b[1]-a[1])*t,
		a[2] + (b[2]-a[2])*t,
	}
}

func tplsScaleRGB(c [3]float64, s float64) [3]float64 {
	return [3]float64{
		tplsClamp01(c[0] * s),
		tplsClamp01(c[1] * s),
		tplsClamp01(c[2] * s),
	}
}

func tplsTintRGB(c, mul [3]float64) [3]float64 {
	return [3]float64{
		tplsClamp01(c[0] * mul[0]),
		tplsClamp01(c[1] * mul[1]),
		tplsClamp01(c[2] * mul[2]),
	}
}

func tplsBlendHighlight(c, hi [3]float64, t float64) [3]float64 {
	return [3]float64{
		tplsClamp01(c[0] + (hi[0]-c[0])*t),
		tplsClamp01(c[1] + (hi[1]-c[1])*t),
		tplsClamp01(c[2] + (hi[2]-c[2])*t),
	}
}

func tplsQuantizeU8(v float64) uint8 {
	return uint8(math.Round(tplsClamp01(v) * 255.0))
}

func tplsRound6(v float64) float64 {
	return math.Round(v*1e6) / 1e6
}
