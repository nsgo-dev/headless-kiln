package mediatexheight2normal

import (
	"fmt"
	"image"
	"math"
	"os"
	"path/filepath"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediaexr"
)

// TexGemMode names a procedural crystal gem, geode, opal, or mana crystal synthesis mode.
type TexGemMode string

const (
	TexGemFaceted TexGemMode = "faceted"
	TexGemGeode   TexGemMode = "geode"
	TexGemOpal    TexGemMode = "opal"
	TexGemMana    TexGemMode = "mana"
)

// TexGemPreset names a gemstone color and dispersion preset.
type TexGemPreset string

const (
	TexGemAmethyst      TexGemPreset = "amethyst"
	TexGemRuby          TexGemPreset = "ruby"
	TexGemEmerald       TexGemPreset = "emerald"
	TexGemSapphire      TexGemPreset = "sapphire"
	TexGemCitrine       TexGemPreset = "citrine"
	TexGemObsidianPrism TexGemPreset = "obsidian-prism"
)

const (
	DefaultTexGemMode     = TexGemFaceted
	DefaultTexGemPreset   = TexGemAmethyst
	DefaultTexGemWidth    = 512
	DefaultTexGemHeight   = 512
	MinTexGemDim          = 16
	MaxTexGemDim          = 4096
	DefaultTexGemScale    = 8
	MinTexGemScale        = 2
	MaxTexGemScale        = 32
	DefaultTexGemSparkle  = 0.4
	MinTexGemSparkle      = 0.0
	MaxTexGemSparkle      = 1.0
	DefaultTexGemEdgeGlow = 0.35
	MinTexGemEdgeGlow     = 0.0
	MaxTexGemEdgeGlow     = 1.0
	DefaultTexGemSeed     = int64(1)
)

const tgemTwoPi = 2.0 * math.Pi

// ListTexGemModes returns all supported texgem mode names in canonical order.
func ListTexGemModes() []string {
	return []string{
		string(TexGemFaceted),
		string(TexGemGeode),
		string(TexGemOpal),
		string(TexGemMana),
	}
}

// ParseTexGemMode validates and normalizes a texgem mode name.
func ParseTexGemMode(raw string) (TexGemMode, error) {
	m := TexGemMode(strings.ToLower(strings.TrimSpace(raw)))
	switch m {
	case TexGemFaceted, TexGemGeode, TexGemOpal, TexGemMana:
		return m, nil
	default:
		return "", fmt.Errorf("unknown gen tex gem mode %q (want %s)", raw, strings.Join(ListTexGemModes(), ", "))
	}
}

// ListTexGemPresets returns all supported texgem preset names in canonical order.
func ListTexGemPresets() []string {
	return []string{
		string(TexGemAmethyst),
		string(TexGemRuby),
		string(TexGemEmerald),
		string(TexGemSapphire),
		string(TexGemCitrine),
		string(TexGemObsidianPrism),
	}
}

// ParseTexGemPreset validates and normalizes a texgem preset name.
func ParseTexGemPreset(raw string) (TexGemPreset, error) {
	p := TexGemPreset(strings.ToLower(strings.TrimSpace(raw)))
	switch p {
	case TexGemAmethyst, TexGemRuby, TexGemEmerald, TexGemSapphire, TexGemCitrine, TexGemObsidianPrism:
		return p, nil
	default:
		return "", fmt.Errorf("unknown gen tex gem preset %q (want %s)", raw, strings.Join(ListTexGemPresets(), ", "))
	}
}

// TexGemOptions configures GenerateTexGem and GenerateTexGemFile.
// Zero-value fields use defaults; set SparkleSet or EdgeGlowSet to explicitly pass 0.
type TexGemOptions struct {
	Width       int
	Height      int
	Mode        TexGemMode
	Preset      TexGemPreset
	Scale       int
	Sparkle     float64
	SparkleSet  bool
	EdgeGlow    float64
	EdgeGlowSet bool
	HeightMap   bool
	Seed        int64
}

// DefaultTexGemOptions returns TexGemOptions populated with defaults.
func DefaultTexGemOptions() TexGemOptions {
	return TexGemOptions{
		Width:       DefaultTexGemWidth,
		Height:      DefaultTexGemHeight,
		Mode:        DefaultTexGemMode,
		Preset:      DefaultTexGemPreset,
		Scale:       DefaultTexGemScale,
		Sparkle:     DefaultTexGemSparkle,
		SparkleSet:  true,
		EdgeGlow:    DefaultTexGemEdgeGlow,
		EdgeGlowSet: true,
		Seed:        DefaultTexGemSeed,
	}
}

// TexGemReport summarizes a generated seamless tileable crystal or gemstone texture.
type TexGemReport struct {
	Output           string  `json:"output,omitempty"`
	Width            int     `json:"width"`
	Height           int     `json:"height"`
	Mode             string  `json:"mode"`
	Preset           string  `json:"preset"`
	Scale            int     `json:"scale"`
	Sparkle          float64 `json:"sparkle"`
	EdgeGlow         float64 `json:"edgeGlow"`
	HeightMap        bool    `json:"heightMap"`
	MeanLuminance    float64 `json:"meanLuminance"`
	SeamlessEdgeDiff float64 `json:"seamlessEdgeDiff"`
}

type tgemPalette struct {
	deep      [3]float64
	body      [3]float64
	mid       [3]float64
	highlight [3]float64
	accent    [3]float64
	prism     bool
	opalBase  [3]float64
	opalHue   float64
}

type tgemParams struct {
	width     int
	height    int
	mode      TexGemMode
	preset    TexGemPreset
	palette   tgemPalette
	scale     int
	sparkle   float64
	edgeGlow  float64
	heightMap bool
	seed      int64
}

type tgemVoronoiSample struct {
	f1        float64
	f2        float64
	edge      float64
	edgeDist  float64
	rx        float64
	ry        float64
	cellID    float64
	cellAngle float64
	cellTilt  float64
}

// GenerateTexGem synthesizes a strictly 2D-periodic seamless tileable faceted crystal,
// geode quartz cluster, iridescent opal, or glowing mana crystal texture.
func GenerateTexGem(opts TexGemOptions) (*image.NRGBA, TexGemReport, error) {
	p, err := tgemResolve(opts)
	if err != nil {
		return nil, TexGemReport{}, err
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
			var heightVal float64

			switch p.mode {
			case TexGemGeode:
				rgb, heightVal = tgemEvalGeode(u, v, p)
			case TexGemOpal:
				rgb, heightVal = tgemEvalOpal(u, v, p)
			case TexGemMana:
				rgb, heightVal = tgemEvalMana(u, v, p)
			default: // TexGemFaceted
				rgb, heightVal = tgemEvalFaceted(u, v, p)
			}

			o := rowOff + x*4
			if p.heightMap {
				g := tgemQuantizeU8(heightVal)
				img.Pix[o+0] = g
				img.Pix[o+1] = g
				img.Pix[o+2] = g
				img.Pix[o+3] = 255
				lumSum += float64(g) / 255.0
			} else {
				r := tgemQuantizeU8(rgb[0])
				g := tgemQuantizeU8(rgb[1])
				b := tgemQuantizeU8(rgb[2])
				img.Pix[o+0] = r
				img.Pix[o+1] = g
				img.Pix[o+2] = b
				img.Pix[o+3] = 255
				lumSum += (0.2126*float64(r) + 0.7152*float64(g) + 0.0722*float64(b)) / 255.0
			}
		}
	}

	hDiff, vDiff := tgemSeamMAE(img)
	report := TexGemReport{
		Width:            p.width,
		Height:           p.height,
		Mode:             string(p.mode),
		Preset:           string(p.preset),
		Scale:            p.scale,
		Sparkle:          tgemRound6(p.sparkle),
		EdgeGlow:         tgemRound6(p.edgeGlow),
		HeightMap:        p.heightMap,
		MeanLuminance:    tgemRound6(lumSum / float64(p.width*p.height)),
		SeamlessEdgeDiff: tgemRound6(0.5 * (hDiff + vDiff)),
	}
	return img, report, nil
}

// GenerateTexGemFile generates a seamless crystal/gemstone texture and writes it atomically as PNG.
func GenerateTexGemFile(outPath string, opts TexGemOptions) (TexGemReport, error) {
	if strings.TrimSpace(outPath) == "" {
		return TexGemReport{}, fmt.Errorf("media: output path is required")
	}
	img, report, err := GenerateTexGem(opts)
	if err != nil {
		return TexGemReport{}, err
	}
	dir := filepath.Dir(outPath)
	if dir != "" && dir != "." {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return TexGemReport{}, fmt.Errorf("media: create output directory %s: %w", dir, err)
		}
	}
	if err := mediaexr.WritePNG(outPath, img); err != nil {
		return TexGemReport{}, err
	}
	report.Output = outPath
	return report, nil
}

func tgemPresetPalette(preset TexGemPreset) tgemPalette {
	switch preset {
	case TexGemRuby:
		return tgemPalette{
			deep:      tgemRGB(0x2D, 0x04, 0x0D),
			body:      tgemRGB(0xB0, 0x10, 0x30),
			mid:       tgemRGB(0xE6, 0x48, 0x6B),
			highlight: tgemRGB(0xFF, 0xE3, 0xEA),
			accent:    tgemRGB(0xFF, 0x70, 0x96),
			opalBase:  tgemRGB(0xEC, 0xD4, 0xDC),
			opalHue:   0.95,
		}
	case TexGemEmerald:
		return tgemPalette{
			deep:      tgemRGB(0x04, 0x24, 0x16),
			body:      tgemRGB(0x0D, 0x7A, 0x48),
			mid:       tgemRGB(0x3C, 0xC8, 0x8A),
			highlight: tgemRGB(0xE0, 0xFF, 0xF0),
			accent:    tgemRGB(0x6C, 0xF5, 0xB8),
			opalBase:  tgemRGB(0xD4, 0xEC, 0xE0),
			opalHue:   0.38,
		}
	case TexGemSapphire:
		return tgemPalette{
			deep:      tgemRGB(0x06, 0x13, 0x3A),
			body:      tgemRGB(0x14, 0x48, 0xB8),
			mid:       tgemRGB(0x4E, 0x92, 0xF5),
			highlight: tgemRGB(0xE4, 0xF2, 0xFF),
			accent:    tgemRGB(0x7C, 0xC8, 0xFF),
			opalBase:  tgemRGB(0xD6, 0xE6, 0xF6),
			opalHue:   0.60,
		}
	case TexGemCitrine:
		return tgemPalette{
			deep:      tgemRGB(0x33, 0x17, 0x02),
			body:      tgemRGB(0xC4, 0x6C, 0x08),
			mid:       tgemRGB(0xF2, 0xB4, 0x38),
			highlight: tgemRGB(0xFF, 0xF6, 0xD6),
			accent:    tgemRGB(0xFF, 0xD8, 0x6B),
			opalBase:  tgemRGB(0xF4, 0xE8, 0xD0),
			opalHue:   0.11,
		}
	case TexGemObsidianPrism:
		return tgemPalette{
			deep:      tgemRGB(0x0A, 0x0C, 0x14),
			body:      tgemRGB(0x1D, 0x22, 0x34),
			mid:       tgemRGB(0x38, 0x42, 0x5E),
			highlight: tgemRGB(0x7C, 0xEE, 0xFF),
			accent:    tgemRGB(0xF0, 0x58, 0xD8),
			prism:     true,
			opalBase:  tgemRGB(0x1A, 0x1F, 0x2E),
			opalHue:   0.52,
		}
	default: // TexGemAmethyst
		return tgemPalette{
			deep:      tgemRGB(0x1E, 0x07, 0x36),
			body:      tgemRGB(0x6A, 0x1F, 0xA8),
			mid:       tgemRGB(0xA9, 0x68, 0xE8),
			highlight: tgemRGB(0xF3, 0xE2, 0xFF),
			accent:    tgemRGB(0xD8, 0x8C, 0xFF),
			opalBase:  tgemRGB(0xE2, 0xD8, 0xF2),
			opalHue:   0.77,
		}
	}
}

func tgemResolve(opts TexGemOptions) (tgemParams, error) {
	mode := opts.Mode
	if strings.TrimSpace(string(mode)) == "" {
		mode = DefaultTexGemMode
	}
	mode, err := ParseTexGemMode(string(mode))
	if err != nil {
		return tgemParams{}, fmt.Errorf("media: %w", err)
	}

	preset := opts.Preset
	if strings.TrimSpace(string(preset)) == "" {
		preset = DefaultTexGemPreset
	}
	preset, err = ParseTexGemPreset(string(preset))
	if err != nil {
		return tgemParams{}, fmt.Errorf("media: %w", err)
	}

	w := opts.Width
	if w == 0 {
		w = DefaultTexGemWidth
	}
	if w < MinTexGemDim || w > MaxTexGemDim {
		return tgemParams{}, fmt.Errorf("media: width must be between %d and %d, got %d", MinTexGemDim, MaxTexGemDim, w)
	}

	h := opts.Height
	if h == 0 {
		h = DefaultTexGemHeight
	}
	if h < MinTexGemDim || h > MaxTexGemDim {
		return tgemParams{}, fmt.Errorf("media: height must be between %d and %d, got %d", MinTexGemDim, MaxTexGemDim, h)
	}

	scale := opts.Scale
	if scale == 0 {
		scale = DefaultTexGemScale
	}
	if scale < MinTexGemScale || scale > MaxTexGemScale {
		return tgemParams{}, fmt.Errorf("media: scale must be between %d and %d, got %d", MinTexGemScale, MaxTexGemScale, scale)
	}

	sparkle := opts.Sparkle
	if !opts.SparkleSet && sparkle == 0 {
		sparkle = DefaultTexGemSparkle
	}
	if math.IsNaN(sparkle) || math.IsInf(sparkle, 0) || sparkle < MinTexGemSparkle || sparkle > MaxTexGemSparkle {
		return tgemParams{}, fmt.Errorf("media: sparkle must be between %g and %g, got %v", MinTexGemSparkle, MaxTexGemSparkle, sparkle)
	}

	edgeGlow := opts.EdgeGlow
	if !opts.EdgeGlowSet && edgeGlow == 0 {
		edgeGlow = DefaultTexGemEdgeGlow
	}
	if math.IsNaN(edgeGlow) || math.IsInf(edgeGlow, 0) || edgeGlow < MinTexGemEdgeGlow || edgeGlow > MaxTexGemEdgeGlow {
		return tgemParams{}, fmt.Errorf("media: edge-glow must be between %g and %g, got %v", MinTexGemEdgeGlow, MaxTexGemEdgeGlow, edgeGlow)
	}

	seed := opts.Seed
	if seed == 0 {
		seed = DefaultTexGemSeed
	}

	return tgemParams{
		width:     w,
		height:    h,
		mode:      mode,
		preset:    preset,
		palette:   tgemPresetPalette(preset),
		scale:     scale,
		sparkle:   sparkle,
		edgeGlow:  edgeGlow,
		heightMap: opts.HeightMap,
		seed:      seed,
	}, nil
}

// tgemEvalFaceted synthesizes sharp angular Voronoi crystal facets with distinct per-facet
// specular orientations, crisp bevel edges, and deep translucent core refraction.
func tgemEvalFaceted(u, v float64, p tgemParams) ([3]float64, float64) {
	pal := p.palette

	// Primary angular crystal facets.
	vor := tgemVoronoi(u, v, p.scale, p.scale, p.seed+101)

	// Per-facet 3D normal tilted by cell orientation and radial slope toward pyramidal peak.
	nx := math.Cos(vor.cellAngle)*vor.cellTilt - vor.rx*0.42
	ny := math.Sin(vor.cellAngle)*vor.cellTilt - vor.ry*0.42
	nz := 1.0
	nLen := math.Sqrt(nx*nx + ny*ny + nz*nz)
	nx /= nLen
	ny /= nLen
	nz /= nLen

	// Key light and cool counter-fill give crisp angular contrast between adjacent facets.
	keyDot := tgemClamp01(nx*0.58 + ny*(-0.52) + nz*0.63)
	fillDot := tgemClamp01(nx*(-0.54) + ny*0.46 + nz*0.70)

	// Subsurface parallax refraction shifted along facet normal.
	refU := u + nx*0.022
	refV := v + ny*0.022
	subVor := tgemVoronoi(refU, refV, p.scale, p.scale, p.seed+211)
	internalCloud := tgemFBM(refU, refV, p.scale*2, p.scale*2, 3, p.seed+307)

	// Translucent core depth: deeper near facet centers and darker shadow facets, brighter near refracted edges.
	coreShade := tgemClamp01(0.28 + 0.50*keyDot + 0.22*fillDot)
	refractGlow := tgemClamp01((1.0-tgemSmoothstep(0.02, 0.36, subVor.edgeDist))*0.55 + internalCloud*0.35)

	rgb := tgemLerpRGB(pal.deep, pal.body, tgemSmoothstep(0.10, 0.72, coreShade))
	rgb = tgemLerpRGB(rgb, pal.mid, tgemClamp01(refractGlow*0.58+tgemSmoothstep(0.55, 0.96, keyDot)*0.45))

	// Prismatic dispersion split on obsidian-prism facets.
	if pal.prism {
		prismMix := tgemSmoothstep(0.2, 0.8, vor.cellID)
		prismTint := tgemLerpRGB(pal.highlight, pal.accent, prismMix)
		rgb = tgemLerpRGB(rgb, prismTint, tgemSmoothstep(0.52, 0.95, keyDot)*0.36)
	}

	// Crisp specular facet glints + micro-sparkle pinpoints.
	specPow := math.Pow(tgemClamp01(nx*0.48+ny*(-0.44)+nz*0.76), 10.0)
	cellFlash := tgemSmoothstep(0.58, 0.96, vor.cellID) * math.Pow(keyDot, 4.0)
	microVor := tgemVoronoi(u+0.13, v+0.27, p.scale*3, p.scale*3, p.seed+409)
	microGlint := tgemSmoothstep(0.80, 0.985, 1.0-microVor.f1) * tgemSmoothstep(0.35, 0.85, keyDot)
	sparkleAmt := tgemClamp01(p.sparkle * (0.85*specPow + 0.65*cellFlash + 0.70*microGlint))

	specColor := pal.highlight
	if pal.prism && vor.cellID > 0.5 {
		specColor = pal.accent
	}
	rgb = tgemLerpRGB(rgb, specColor, sparkleAmt)

	// Bright crystal bevel/ridge accent along Voronoi bisectors.
	bevel := 1.0 - tgemSmoothstep(0.008, 0.085+0.055*p.edgeGlow, vor.edgeDist)
	sharpRidge := 1.0 - tgemSmoothstep(0.002, 0.028+0.020*p.edgeGlow, vor.edgeDist)
	edgeColor := pal.accent
	if pal.prism {
		edgeColor = tgemLerpRGB(pal.highlight, pal.accent, tgemSmoothstep(0.25, 0.75, math.Sin(vor.cellAngle)*0.5+0.5))
	}
	rgb = tgemLerpRGB(rgb, edgeColor, tgemClamp01(bevel*p.edgeGlow*0.72))
	rgb = tgemLerpRGB(rgb, pal.highlight, tgemClamp01(sharpRidge*p.edgeGlow*0.92))

	// Heightmap: pyramidal crystal facet peaks bright, bevel ridges crisp, deep troughs dark.
	peak := tgemClamp01(1.0 - vor.f1*1.12)
	facetTilt := 0.14 * (keyDot - 0.5)
	heightVal := tgemClamp01(0.16 + 0.72*peak + facetTilt + sharpRidge*0.18*p.edgeGlow - (1.0-tgemSmoothstep(0.0, 0.04, vor.edgeDist))*0.14)

	return rgb, heightVal
}

// tgemEvalGeode synthesizes banded concentric agate/amethyst crystal growth rings surrounding
// sparkling drusy crystal pockets.
func tgemEvalGeode(u, v float64, p tgemParams) ([3]float64, float64) {
	pal := p.palette
	coarse := max(2, p.scale/2)

	// Periodic domain warp curves agate bands organically around each geode cavity.
	wu, wv := tgemDomainWarp(u, v, coarse, coarse, 0.24, p.seed+1009)
	macroVor := tgemVoronoi(wu, wv, coarse, coarse, p.seed+1103)

	// Concentric agate growth bands radiating outward from each crystal pocket center.
	bandNoise := tgemFBM(wu+0.17, wv+0.31, coarse*2, coarse*2, 4, p.seed+1201)
	bandPhase := macroVor.f1*7.5 + bandNoise*1.8
	bandWave := 0.5 + 0.5*math.Sin(bandPhase*math.Pi)
	fineBand := 0.5 + 0.5*math.Cos(bandPhase*1.8*math.Pi)

	// Pocket interior mask: small macroVor.f1 defines sparkling drusy crystal cavities.
	pocketMask := 1.0 - tgemSmoothstep(0.24, 0.44, macroVor.f1+0.08*(bandNoise-0.5))
	rimBand := tgemSmoothstep(0.20, 0.34, macroVor.f1) * (1.0 - tgemSmoothstep(0.34, 0.48, macroVor.f1))

	// Outer banded chalcedony/agate rind.
	rindDark := tgemScaleRGB(pal.deep, 0.85)
	rindPale := tgemLerpRGB(pal.body, pal.highlight, 0.62)
	agateRGB := tgemLerpRGB(rindDark, pal.body, tgemSmoothstep(0.15, 0.75, bandWave))
	agateRGB = tgemLerpRGB(agateRGB, rindPale, tgemSmoothstep(0.55, 0.95, fineBand)*0.65)
	agateRGB = tgemLerpRGB(agateRGB, pal.highlight, rimBand*(0.45+0.45*p.edgeGlow))

	// Inner drusy crystal cluster: sharp high-frequency Voronoi crystal teeth.
	drusyScale := min(MaxTexGemScale*2, p.scale*2)
	crysVor := tgemVoronoi(u, v, drusyScale, drusyScale, p.seed+1307)
	nx := math.Cos(crysVor.cellAngle)*crysVor.cellTilt - crysVor.rx*0.48
	ny := math.Sin(crysVor.cellAngle)*crysVor.cellTilt - crysVor.ry*0.48
	nLen := math.Sqrt(nx*nx + ny*ny + 1.0)
	keyDot := tgemClamp01((nx*0.55 - ny*0.50 + 0.66) / nLen)

	crysRGB := tgemLerpRGB(pal.deep, pal.body, tgemSmoothstep(0.12, 0.68, keyDot))
	crysRGB = tgemLerpRGB(crysRGB, pal.mid, tgemSmoothstep(0.52, 0.92, keyDot)*0.75)

	// Sparkling drusy crystal facets and bevel highlights inside the pocket.
	crysBevel := 1.0 - tgemSmoothstep(0.006, 0.085+0.04*p.edgeGlow, crysVor.edgeDist)
	crysSpec := math.Pow(keyDot, 7.0) * (0.45 + 0.55*crysVor.cellID)
	sparkVor := tgemVoronoi(u+0.19, v+0.07, drusyScale*2, drusyScale*2, p.seed+1409)
	drusyGlint := tgemSmoothstep(0.76, 0.98, 1.0-sparkVor.f1)

	edgeCol := pal.accent
	if pal.prism && crysVor.cellID > 0.5 {
		edgeCol = pal.highlight
	}
	crysRGB = tgemLerpRGB(crysRGB, edgeCol, tgemClamp01(crysBevel*p.edgeGlow*0.85))
	crysRGB = tgemLerpRGB(crysRGB, pal.highlight, tgemClamp01(p.sparkle*(crysSpec*0.95+drusyGlint*0.85)))

	// Blend outer banded agate with inner sparkling crystal pockets.
	rgb := tgemLerpRGB(agateRGB, crysRGB, pocketMask)
	// Subtle crystalline sparkle along quartz ring bands too.
	rgb = tgemLerpRGB(rgb, pal.highlight, tgemClamp01((1.0-pocketMask)*rimBand*drusyGlint*p.sparkle*0.75))

	// Heightmap: terraced agate bands outside, sharp pyramidal drusy peaks inside cavities.
	agateH := 0.24 + 0.34*bandWave + 0.14*fineBand + 0.16*rimBand
	drusyH := 0.22 + 0.68*tgemClamp01(1.0-crysVor.f1*1.15) + 0.14*crysBevel*p.edgeGlow
	heightVal := tgemClamp01(tgemLerp(agateH, drusyH, pocketMask))

	return rgb, heightVal
}

// tgemEvalOpal synthesizes iridescent rainbow-flecked fire opal with multi-hue spectral
// interference flashes inside milky translucent silica.
func tgemEvalOpal(u, v float64, p tgemParams) ([3]float64, float64) {
	pal := p.palette

	// Soft milky silica body with gentle pearlescent clouding.
	wu, wv := tgemDomainWarp(u, v, p.scale, p.scale, 0.26, p.seed+2003)
	silicaCloud := tgemFBM(wu, wv, p.scale, p.scale, 4, p.seed+2111)
	depthCloud := tgemFBM(u+0.41, v+0.23, max(2, p.scale/2), max(2, p.scale/2), 3, p.seed+2207)

	baseTint := tgemLerpRGB(pal.opalBase, pal.mid, 0.25*(1.0-depthCloud))
	if pal.prism {
		// Black opal base: dark smoked silica that makes neon spectral fire pop.
		baseTint = tgemLerpRGB(pal.deep, pal.body, 0.35+0.45*silicaCloud)
	} else {
		baseTint = tgemLerpRGB(tgemLerpRGB(pal.body, pal.opalBase, 0.45), pal.opalBase, 0.35*silicaCloud)
	}

	// Primary and secondary angular opal color-play flecks.
	fleck1 := tgemVoronoi(wu, wv, p.scale, p.scale, p.seed+2309)
	fleck2 := tgemVoronoi(wu+0.27, wv+0.13, p.scale*2, p.scale*2, p.seed+2411)

	// Spectral interference hue varies per silica micro-domain and warped phase.
	hueShift1 := math.Mod(pal.opalHue+fleck1.cellID*0.85+silicaCloud*0.35, 1.0)
	hueShift2 := math.Mod(pal.opalHue+0.33+fleck2.cellID*0.95+depthCloud*0.40, 1.0)
	fireCol1 := tgemLerpRGB(tgemHSVToRGB(hueShift1, 0.82, 1.0), pal.highlight, 0.22*p.sparkle)
	fireCol2 := tgemLerpRGB(tgemHSVToRGB(hueShift2, 0.86, 1.0), [3]float64{1.0, 1.0, 1.0}, 0.30*p.sparkle)

	// Directional shimmer makes some flecks blaze brightly while neighbors stay pearlescent.
	shimmer1 := tgemSmoothstep(0.28, 0.88, 0.5+0.5*math.Cos(fleck1.cellAngle+silicaCloud*3.0))
	shimmer2 := tgemSmoothstep(0.36, 0.92, 0.5+0.5*math.Sin(fleck2.cellAngle*1.5-depthCloud*4.0))

	// Fleck masks are crisp inside domains and soften slightly at boundaries.
	fleckMask1 := tgemSmoothstep(0.02, 0.22, fleck1.edgeDist) * shimmer1
	fleckMask2 := tgemSmoothstep(0.02, 0.20, fleck2.edgeDist) * shimmer2

	fireStrength := 0.38 + 0.62*p.sparkle
	rgb := tgemLerpRGB(baseTint, fireCol1, tgemClamp01(fleckMask1*fireStrength*0.78))
	rgb = tgemLerpRGB(rgb, fireCol2, tgemClamp01(fleckMask2*fireStrength*0.66))

	// Opalescent edge sheen along domain boundaries controlled by p.edgeGlow.
	opalescentRim := (1.0 - tgemSmoothstep(0.01, 0.10+0.05*p.edgeGlow, fleck1.edgeDist)) * p.edgeGlow
	rimCol := tgemLerpRGB(pal.accent, pal.highlight, 0.55)
	rgb = tgemLerpRGB(rgb, rimCol, tgemClamp01(opalescentRim*0.75))

	// Sharp iridescent pinpoint flashes and specular sheen controlled by p.sparkle.
	pinVor := tgemVoronoi(u+0.09, v+0.37, p.scale*3, p.scale*3, p.seed+2503)
	pinFlash := tgemSmoothstep(0.72, 0.985, 1.0-pinVor.f1) * p.sparkle
	fleckGlint := tgemClamp01((fleckMask1*0.35 + fleckMask2*0.45) * p.sparkle)
	rgb = tgemLerpRGB(rgb, pal.highlight, tgemClamp01(pinFlash*0.92+fleckGlint*0.55))

	// Heightmap: smooth silica domes with crystalline fleck relief and subtle domain edges.
	dome := 0.34 + 0.34*silicaCloud + 0.22*tgemClamp01(1.0-fleck1.f1) + 0.14*fleckMask2
	heightVal := tgemClamp01(dome + opalescentRim*0.18 - (1.0-tgemSmoothstep(0.0, 0.04, fleck1.edgeDist))*0.10)

	return rgb, heightVal
}

// tgemEvalMana synthesizes a glowing stylized fantasy crystal with bright luminous internal
// energy veins, vibrant core translucency, and intense facet rim highlights.
func tgemEvalMana(u, v float64, p tgemParams) ([3]float64, float64) {
	pal := p.palette

	// Angular stylized crystal facets.
	vor := tgemVoronoi(u, v, p.scale, p.scale, p.seed+3001)
	nx := math.Cos(vor.cellAngle)*vor.cellTilt - vor.rx*0.36
	ny := math.Sin(vor.cellAngle)*vor.cellTilt - vor.ry*0.36
	nLen := math.Sqrt(nx*nx + ny*ny + 1.0)
	keyDot := tgemClamp01((nx*0.50 - ny*0.48 + 0.72) / nLen)

	// Luminous internal mana veins built from domain-warped ridged fBm.
	wu, wv := tgemDomainWarp(u, v, p.scale, p.scale, 0.30, p.seed+3109)
	veinRidge1 := tgemRidgedFBM(wu, wv, p.scale, p.scale, 4, p.seed+3203)
	veinRidge2 := tgemRidgedFBM(wu+0.23, wv+0.41, p.scale*2, p.scale*2, 3, p.seed+3301)
	manaVein := tgemClamp01(math.Pow(veinRidge1, 3.2)*0.85 + math.Pow(veinRidge2, 4.0)*0.45)
	veinHalo := tgemSmoothstep(0.32, 0.84, veinRidge1)

	// Deep stylized crystal body with glowing internal energy wash.
	rgb := tgemLerpRGB(pal.deep, pal.body, tgemSmoothstep(0.10, 0.78, keyDot))
	rgb = tgemLerpRGB(rgb, pal.mid, tgemClamp01(veinHalo*0.52+vor.cellID*0.22))

	// Luminous internal veins glow in accent -> highlight core.
	veinCol := pal.accent
	if pal.prism {
		veinCol = tgemLerpRGB(pal.highlight, pal.accent, tgemSmoothstep(0.25, 0.75, veinRidge2))
	}
	rgb = tgemLerpRGB(rgb, veinCol, tgemClamp01(manaVein*0.88))
	rgb = tgemLerpRGB(rgb, pal.highlight, tgemClamp01(math.Pow(manaVein, 2.2)*0.82))

	// Bright glowing facet rim highlights controlled by p.edgeGlow.
	rimWide := 1.0 - tgemSmoothstep(0.01, 0.13+0.07*p.edgeGlow, vor.edgeDist)
	rimCore := 1.0 - tgemSmoothstep(0.002, 0.032+0.024*p.edgeGlow, vor.edgeDist)
	rgb = tgemLerpRGB(rgb, pal.accent, tgemClamp01(rimWide*(0.28+0.68*p.edgeGlow)))
	rgb = tgemLerpRGB(rgb, pal.highlight, tgemClamp01(rimCore*(0.35+0.65*p.edgeGlow)))

	// Radiant mana sparks and facet specular flashes controlled by p.sparkle.
	sparkVor := tgemVoronoi(u+0.17, v+0.31, p.scale*3, p.scale*3, p.seed+3407)
	sparkDot := tgemSmoothstep(0.76, 0.985, 1.0-sparkVor.f1)
	facetGlint := math.Pow(keyDot, 7.0) * (0.4 + 0.6*vor.cellID)
	rgb = tgemLerpRGB(rgb, [3]float64{1.0, 1.0, 1.0}, tgemClamp01(p.sparkle*(sparkDot*0.88+facetGlint*0.65)))

	// Heightmap: bold stylized crystal prism peaks + raised bevel ridges + recessed vein channels.
	peak := tgemClamp01(1.0 - vor.f1*1.08)
	heightVal := tgemClamp01(0.18 + 0.64*peak + 0.22*rimCore*p.edgeGlow - 0.22*manaVein + 0.10*sparkDot*p.sparkle)

	return rgb, heightVal
}

// tgemDomainWarp shifts (u, v) by a strictly periodic fBm displacement vector.
func tgemDomainWarp(u, v float64, px, py int, strength float64, seed int64) (float64, float64) {
	if strength == 0 {
		return u, v
	}
	ampX := strength / float64(px)
	ampY := strength / float64(py)
	wx := (tgemFBM(u, v, px, py, 3, seed+31) - 0.5) * 2.0 * ampX
	wy := (tgemFBM(u+0.37, v+0.19, px, py, 3, seed+97) - 0.5) * 2.0 * ampY
	return u + wx, v + wy
}

// tgemFBM evaluates multi-octave strictly periodic 2D gradient noise normalized to [0, 1].
func tgemFBM(u, v float64, px, py, octaves int, seed int64) float64 {
	sum := 0.0
	amp := 0.5
	ampSum := 0.0
	fx := px
	fy := py
	for i := range octaves {
		n := tgemPerlin(u, v, fx, fy, seed+int64(i)*104729)
		sum += n * amp
		ampSum += amp
		amp *= 0.5
		fx *= 2
		fy *= 2
	}
	if ampSum == 0 {
		return 0.5
	}
	return tgemClamp01(sum / ampSum)
}

// tgemRidgedFBM evaluates multi-octave periodic ridged noise (1 - |2n - 1|)^2 normalized to [0, 1].
func tgemRidgedFBM(u, v float64, px, py, octaves int, seed int64) float64 {
	sum := 0.0
	amp := 0.5
	ampSum := 0.0
	fx := px
	fy := py
	for i := range octaves {
		n := tgemPerlin(u, v, fx, fy, seed+int64(i)*1299709)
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
	return tgemClamp01(sum / ampSum)
}

// tgemPerlin evaluates strictly periodic 2D gradient noise with integer periods (px, py), mapped to [0, 1].
func tgemPerlin(u, v float64, px, py int, seed int64) float64 {
	fx := u * float64(px)
	fy := v * float64(py)
	x0 := int(math.Floor(fx))
	y0 := int(math.Floor(fy))
	tx := fx - float64(x0)
	ty := fy - float64(y0)

	ix0 := tgemMod(x0, px)
	iy0 := tgemMod(y0, py)
	ix1 := tgemMod(x0+1, px)
	iy1 := tgemMod(y0+1, py)

	n00 := tgemGradDot(ix0, iy0, tx, ty, seed)
	n10 := tgemGradDot(ix1, iy0, tx-1.0, ty, seed)
	n01 := tgemGradDot(ix0, iy1, tx, ty-1.0, seed)
	n11 := tgemGradDot(ix1, iy1, tx-1.0, ty-1.0, seed)

	sx := tgemFade(tx)
	sy := tgemFade(ty)

	nx0 := tgemLerp(n00, n10, sx)
	nx1 := tgemLerp(n01, n11, sx)
	n := tgemLerp(nx0, nx1, sy)

	return tgemClamp01(0.5 + 0.5*n*1.35)
}

func tgemGradDot(ix, iy int, dx, dy float64, seed int64) float64 {
	angle := tgemHash2F(ix, iy, seed) * tgemTwoPi
	return math.Cos(angle)*dx + math.Sin(angle)*dy
}

// tgemVoronoi evaluates strictly periodic 2D Voronoi distances, exact bisector edge distance,
// vector to winning cell center, and deterministic per-cell crystal orientation metadata.
func tgemVoronoi(u, v float64, px, py int, seed int64) tgemVoronoiSample {
	fx := u * float64(px)
	fy := v * float64(py)
	ix := int(math.Floor(fx))
	iy := int(math.Floor(fy))
	lx := fx - float64(ix)
	ly := fy - float64(iy)

	var pts [9][2]float64
	d1 := math.Inf(1)
	d2 := math.Inf(1)
	bestIdx := 0
	bestCX := 0
	bestCY := 0

	idx := 0
	for dy := -1; dy <= 1; dy++ {
		cy := tgemMod(iy+dy, py)
		for dx := -1; dx <= 1; dx++ {
			cx := tgemMod(ix+dx, px)
			ox := 0.10 + 0.80*tgemHash2F(cx, cy, seed+13)
			oy := 0.10 + 0.80*tgemHash2F(cx, cy, seed+41)
			rx := float64(dx) + ox - lx
			ry := float64(dy) + oy - ly
			pts[idx] = [2]float64{rx, ry}
			dist := math.Hypot(rx, ry)
			if dist < d1 {
				d2 = d1
				d1 = dist
				bestIdx = idx
				bestCX = cx
				bestCY = cy
			} else if dist < d2 {
				d2 = dist
			}
			idx++
		}
	}

	p1 := pts[bestIdx]
	minEdgeDist := math.Inf(1)
	for i := range 9 {
		if i == bestIdx {
			continue
		}
		p2 := pts[i]
		dx := p2[0] - p1[0]
		dy := p2[1] - p1[1]
		lenD := math.Hypot(dx, dy)
		if lenD < 1e-9 {
			continue
		}
		mx := 0.5 * (p1[0] + p2[0])
		my := 0.5 * (p1[1] + p2[1])
		eDist := (mx*dx + my*dy) / lenD
		if eDist < minEdgeDist {
			minEdgeDist = eDist
		}
	}
	if math.IsInf(minEdgeDist, 1) {
		minEdgeDist = d2 - d1
	}

	return tgemVoronoiSample{
		f1:        d1,
		f2:        d2,
		edge:      d2 - d1,
		edgeDist:  max(0.0, minEdgeDist),
		rx:        p1[0],
		ry:        p1[1],
		cellID:    tgemHash2F(bestCX, bestCY, seed+89),
		cellAngle: tgemHash2F(bestCX, bestCY, seed+157) * tgemTwoPi,
		cellTilt:  0.32 + 0.68*tgemHash2F(bestCX, bestCY, seed+223),
	}
}

// tgemSeamMAE measures normalized RGB channel mean absolute error across horizontal (x=0 vs x=W-1)
// and vertical (y=0 vs y=H-1) tile wrap borders.
func tgemSeamMAE(img *image.NRGBA) (horizMAE, vertMAE float64) {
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

// tgemHSVToRGB converts HSV in [0, 1] to normalized RGB in [0, 1].
func tgemHSVToRGB(h, s, v float64) [3]float64 {
	h = h - math.Floor(h)
	s = tgemClamp01(s)
	v = tgemClamp01(v)

	h6 := h * 6.0
	sector := int(math.Floor(h6)) % 6
	f := h6 - math.Floor(h6)
	p := v * (1.0 - s)
	q := v * (1.0 - s*f)
	t := v * (1.0 - s*(1.0-f))

	switch sector {
	case 0:
		return [3]float64{v, t, p}
	case 1:
		return [3]float64{q, v, p}
	case 2:
		return [3]float64{p, v, t}
	case 3:
		return [3]float64{p, q, v}
	case 4:
		return [3]float64{t, p, v}
	default:
		return [3]float64{v, p, q}
	}
}

func tgemRGB(r, g, b uint8) [3]float64 {
	return [3]float64{
		float64(r) / 255.0,
		float64(g) / 255.0,
		float64(b) / 255.0,
	}
}

// tgemHash2F returns a deterministic pseudo-random float64 in [0, 1) from (x, y, seed).
func tgemHash2F(x, y int, seed int64) float64 {
	h := uint64(0x6a09e667f3bcc908) ^ uint64(seed)*0x9e3779b97f4a7c15 ^ uint64(int64(x))*0xbf58476d1ce4e5b9 ^ uint64(int64(y))*0x94d049bb133111eb
	h ^= h >> 30
	h *= 0xbf58476d1ce4e5b9
	h ^= h >> 27
	h *= 0x94d049bb133111eb
	h ^= h >> 31
	return float64(h>>11) * (1.0 / (1 << 53))
}

func tgemFade(t float64) float64 {
	return t * t * t * (t*(t*6.0-15.0) + 10.0)
}

func tgemSmoothstep(edge0, edge1, x float64) float64 {
	if edge1 <= edge0 {
		if x < edge0 {
			return 0
		}
		return 1
	}
	t := tgemClamp01((x - edge0) / (edge1 - edge0))
	return t * t * (3.0 - 2.0*t)
}

func tgemMod(a, m int) int {
	r := a % m
	if r < 0 {
		r += m
	}
	return r
}

func tgemClamp01(v float64) float64 {
	if v < 0 {
		return 0
	}
	if v > 1 {
		return 1
	}
	return v
}

func tgemLerp(a, b, t float64) float64 {
	return a + (b-a)*t
}

func tgemLerpRGB(a, b [3]float64, t float64) [3]float64 {
	return [3]float64{
		tgemClamp01(a[0] + (b[0]-a[0])*t),
		tgemClamp01(a[1] + (b[1]-a[1])*t),
		tgemClamp01(a[2] + (b[2]-a[2])*t),
	}
}

func tgemScaleRGB(c [3]float64, s float64) [3]float64 {
	return [3]float64{
		tgemClamp01(c[0] * s),
		tgemClamp01(c[1] * s),
		tgemClamp01(c[2] * s),
	}
}

func tgemQuantizeU8(v float64) uint8 {
	return uint8(math.Round(tgemClamp01(v) * 255.0))
}

func tgemRound6(v float64) float64 {
	return math.Round(v*1e6) / 1e6
}
