package mediatexspecaa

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

// TexSkinMode names a procedural organic skin or creature-hide synthesis mode for GenerateTexSkin.
type TexSkinMode string

const (
	TexSkinPores   TexSkinMode = "pores"
	TexSkinReptile TexSkinMode = "reptile"
	TexSkinUndead  TexSkinMode = "undead"
	TexSkinChitin  TexSkinMode = "chitin"
)

// TexSkinPreset names a built-in skin or creature-hide color palette preset.
type TexSkinPreset string

const (
	TexSkinPresetWarmFair     TexSkinPreset = "warm-fair"
	TexSkinPresetOliveTan     TexSkinPreset = "olive-tan"
	TexSkinPresetDeepUmber    TexSkinPreset = "deep-umber"
	TexSkinPresetOrcGreen     TexSkinPreset = "orc-green"
	TexSkinPresetUndeadAsh    TexSkinPreset = "undead-ash"
	TexSkinPresetAlienCrimson TexSkinPreset = "alien-crimson"
)

const (
	DefaultTexSkinWidth     = 512
	DefaultTexSkinHeight    = 512
	MinTexSkinDim           = 32
	MaxTexSkinDim           = 4096
	DefaultTexSkinMode      = TexSkinPores
	DefaultTexSkinPreset    = TexSkinPresetWarmFair
	DefaultTexSkinScale     = 16
	MinTexSkinScale         = 4
	MaxTexSkinScale         = 64
	DefaultTexSkinBlemishes = 0.25
	MinTexSkinBlemishes     = 0.0
	MaxTexSkinBlemishes     = 1.0
	DefaultTexSkinDepth     = 0.5
	MinTexSkinDepth         = 0.05
	MaxTexSkinDepth         = 1.0
	DefaultTexSkinSeed      = int64(1)
)

// ListTexSkinModes returns all supported skin synthesis modes in canonical order.
func ListTexSkinModes() []string {
	return []string{
		string(TexSkinPores),
		string(TexSkinReptile),
		string(TexSkinUndead),
		string(TexSkinChitin),
	}
}

// ParseTexSkinMode validates and normalizes a skin synthesis mode name.
func ParseTexSkinMode(raw string) (TexSkinMode, error) {
	m := TexSkinMode(strings.ToLower(strings.TrimSpace(raw)))
	switch m {
	case TexSkinPores, TexSkinReptile, TexSkinUndead, TexSkinChitin:
		return m, nil
	default:
		return "", fmt.Errorf("unknown gen tex skin mode %q (want %s)", raw, strings.Join(ListTexSkinModes(), ", "))
	}
}

// ListTexSkinPresets returns all supported skin color presets in canonical order.
func ListTexSkinPresets() []string {
	return []string{
		string(TexSkinPresetWarmFair),
		string(TexSkinPresetOliveTan),
		string(TexSkinPresetDeepUmber),
		string(TexSkinPresetOrcGreen),
		string(TexSkinPresetUndeadAsh),
		string(TexSkinPresetAlienCrimson),
	}
}

// ParseTexSkinPreset validates and normalizes a skin preset name.
func ParseTexSkinPreset(raw string) (TexSkinPreset, error) {
	p := TexSkinPreset(strings.ToLower(strings.TrimSpace(raw)))
	switch p {
	case TexSkinPresetWarmFair, TexSkinPresetOliveTan, TexSkinPresetDeepUmber,
		TexSkinPresetOrcGreen, TexSkinPresetUndeadAsh, TexSkinPresetAlienCrimson:
		return p, nil
	default:
		return "", fmt.Errorf("unknown gen tex skin preset %q (want %s)", raw, strings.Join(ListTexSkinPresets(), ", "))
	}
}

// TexSkinOptions configures GenerateTexSkin and GenerateTexSkinFile.
type TexSkinOptions struct {
	Width     int
	Height    int
	Mode      TexSkinMode
	Preset    TexSkinPreset
	Scale     int
	Blemishes float64
	Depth     float64
	HeightMap bool
	Seed      int64
}

// DefaultTexSkinOptions returns TexSkinOptions populated with defaults.
func DefaultTexSkinOptions() TexSkinOptions {
	return TexSkinOptions{
		Width:     DefaultTexSkinWidth,
		Height:    DefaultTexSkinHeight,
		Mode:      DefaultTexSkinMode,
		Preset:    DefaultTexSkinPreset,
		Scale:     DefaultTexSkinScale,
		Blemishes: DefaultTexSkinBlemishes,
		Depth:     DefaultTexSkinDepth,
		Seed:      DefaultTexSkinSeed,
	}
}

// TexSkinReport summarizes a generated seamless procedural skin texture.
type TexSkinReport struct {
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

type tsknPalette struct {
	base       [3]float64
	shadow     [3]float64
	highlight  [3]float64
	subsurface [3]float64
	blemish    [3]float64
}

type tsknParams struct {
	width     int
	height    int
	mode      TexSkinMode
	preset    TexSkinPreset
	scale     int
	blemishes float64
	depth     float64
	palette   tsknPalette
	heightMap bool
	seed      int64
}

type tsknSample struct {
	rgb    [3]float64
	height float64
}

type tsknVoronoi struct {
	f1     float64
	f2     float64
	edge   float64
	cellID float64
}

// GenerateTexSkin synthesizes a strictly 2D-periodic seamless character skin, reptilian hide,
// undead decay, or alien chitin PBR albedo or grayscale micro-pore/bump heightmap.
func GenerateTexSkin(opts TexSkinOptions) (*image.NRGBA, TexSkinReport, error) {
	p, err := tsknResolve(opts)
	if err != nil {
		return nil, TexSkinReport{}, err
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
			s := tsknEval(p, u, v)

			var r8, g8, b8 uint8
			if p.heightMap {
				v8 := tsknQuantizeU8(s.height)
				r8, g8, b8 = v8, v8, v8
			} else {
				r8 = tsknQuantizeU8(s.rgb[0])
				g8 = tsknQuantizeU8(s.rgb[1])
				b8 = tsknQuantizeU8(s.rgb[2])
			}

			o := rowOff + x*4
			img.Pix[o+0] = r8
			img.Pix[o+1] = g8
			img.Pix[o+2] = b8
			img.Pix[o+3] = 255

			lumaSum += (0.2126*float64(r8) + 0.7152*float64(g8) + 0.0722*float64(b8)) / 255.0
		}
	}

	hDiff, vDiff := tsknSeamMAE(img)
	report := TexSkinReport{
		Width:            p.width,
		Height:           p.height,
		Mode:             string(p.mode),
		Preset:           string(p.preset),
		Scale:            p.scale,
		HeightMap:        p.heightMap,
		MeanLuminance:    tsknRound6(lumaSum / float64(p.width*p.height)),
		SeamlessEdgeDiff: tsknRound6(0.5 * (hDiff + vDiff)),
	}
	return img, report, nil
}

// GenerateTexSkinFile synthesizes a seamless skin texture and writes it atomically as PNG.
func GenerateTexSkinFile(outPath string, opts TexSkinOptions) (TexSkinReport, error) {
	if strings.TrimSpace(outPath) == "" {
		return TexSkinReport{}, fmt.Errorf("media: output path is required")
	}
	img, report, err := GenerateTexSkin(opts)
	if err != nil {
		return TexSkinReport{}, err
	}
	dir := filepath.Dir(outPath)
	if dir != "" && dir != "." {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return TexSkinReport{}, fmt.Errorf("media: create output directory %s: %w", dir, err)
		}
	}
	if err := mediaexr.WritePNG(outPath, img); err != nil {
		return TexSkinReport{}, err
	}
	report.Output = outPath
	return report, nil
}

func tsknResolve(opts TexSkinOptions) (tsknParams, error) {
	w := opts.Width
	if w == 0 {
		w = DefaultTexSkinWidth
	}
	if w < MinTexSkinDim || w > MaxTexSkinDim {
		return tsknParams{}, fmt.Errorf("media: width must be between %d and %d, got %d", MinTexSkinDim, MaxTexSkinDim, w)
	}

	h := opts.Height
	if h == 0 {
		h = DefaultTexSkinHeight
	}
	if h < MinTexSkinDim || h > MaxTexSkinDim {
		return tsknParams{}, fmt.Errorf("media: height must be between %d and %d, got %d", MinTexSkinDim, MaxTexSkinDim, h)
	}

	mode := opts.Mode
	if strings.TrimSpace(string(mode)) == "" {
		mode = DefaultTexSkinMode
	}
	mode, err := ParseTexSkinMode(string(mode))
	if err != nil {
		return tsknParams{}, fmt.Errorf("media: %w", err)
	}

	preset := opts.Preset
	if strings.TrimSpace(string(preset)) == "" {
		preset = DefaultTexSkinPreset
	}
	preset, err = ParseTexSkinPreset(string(preset))
	if err != nil {
		return tsknParams{}, fmt.Errorf("media: %w", err)
	}

	scale := opts.Scale
	if scale == 0 {
		scale = DefaultTexSkinScale
	}
	if scale < MinTexSkinScale || scale > MaxTexSkinScale {
		return tsknParams{}, fmt.Errorf("media: scale must be between %d and %d, got %d", MinTexSkinScale, MaxTexSkinScale, scale)
	}

	blemishes := opts.Blemishes
	if math.IsNaN(blemishes) || math.IsInf(blemishes, 0) || blemishes < MinTexSkinBlemishes || blemishes > MaxTexSkinBlemishes {
		return tsknParams{}, fmt.Errorf("media: blemishes must be between %g and %g, got %v", MinTexSkinBlemishes, MaxTexSkinBlemishes, blemishes)
	}

	depth := opts.Depth
	if depth == 0 {
		depth = DefaultTexSkinDepth
	}
	if math.IsNaN(depth) || math.IsInf(depth, 0) || depth < MinTexSkinDepth || depth > MaxTexSkinDepth {
		return tsknParams{}, fmt.Errorf("media: depth must be between %g and %g, got %v", MinTexSkinDepth, MaxTexSkinDepth, depth)
	}

	return tsknParams{
		width:     w,
		height:    h,
		mode:      mode,
		preset:    preset,
		scale:     scale,
		blemishes: blemishes,
		depth:     depth,
		palette:   tsknPresetPalette(preset),
		heightMap: opts.HeightMap,
		seed:      opts.Seed,
	}, nil
}

func tsknPresetPalette(preset TexSkinPreset) tsknPalette {
	switch preset {
	case TexSkinPresetOliveTan:
		return tsknPalette{
			base:       tsknMustHex("#b88a63"),
			shadow:     tsknMustHex("#755034"),
			highlight:  tsknMustHex("#d9b18a"),
			subsurface: tsknMustHex("#a86a4c"),
			blemish:    tsknMustHex("#664026"),
		}
	case TexSkinPresetDeepUmber:
		return tsknPalette{
			base:       tsknMustHex("#5e3c28"),
			shadow:     tsknMustHex("#2c180e"),
			highlight:  tsknMustHex("#8a5f44"),
			subsurface: tsknMustHex("#6e3b27"),
			blemish:    tsknMustHex("#361f14"),
		}
	case TexSkinPresetOrcGreen:
		return tsknPalette{
			base:       tsknMustHex("#5e7644"),
			shadow:     tsknMustHex("#2b3a1d"),
			highlight:  tsknMustHex("#8ba565"),
			subsurface: tsknMustHex("#6d6e36"),
			blemish:    tsknMustHex("#394624"),
		}
	case TexSkinPresetUndeadAsh:
		return tsknPalette{
			base:       tsknMustHex("#8a9185"),
			shadow:     tsknMustHex("#424841"),
			highlight:  tsknMustHex("#b5bab0"),
			subsurface: tsknMustHex("#6d5e72"),
			blemish:    tsknMustHex("#4b3d54"),
		}
	case TexSkinPresetAlienCrimson:
		return tsknPalette{
			base:       tsknMustHex("#8e2735"),
			shadow:     tsknMustHex("#3c0b15"),
			highlight:  tsknMustHex("#d15866"),
			subsurface: tsknMustHex("#aa3d2c"),
			blemish:    tsknMustHex("#310f23"),
		}
	default: // TexSkinPresetWarmFair
		return tsknPalette{
			base:       tsknMustHex("#dfb69c"),
			shadow:     tsknMustHex("#a5735a"),
			highlight:  tsknMustHex("#f4d9c5"),
			subsurface: tsknMustHex("#d98878"),
			blemish:    tsknMustHex("#966146"),
		}
	}
}

func tsknEval(p tsknParams, u, v float64) tsknSample {
	u = u - math.Floor(u)
	v = v - math.Floor(v)

	switch p.mode {
	case TexSkinReptile:
		return tsknEvalReptile(p, u, v)
	case TexSkinUndead:
		return tsknEvalUndead(p, u, v)
	case TexSkinChitin:
		return tsknEvalChitin(p, u, v)
	default:
		return tsknEvalPores(p, u, v)
	}
}

// tsknEvalPores synthesizes realistic human/humanoid micro-skin pores, fine cross-hatched
// epidermis micro-creases, and subtle capillary/melanin tonal mottling.
func tsknEvalPores(p tsknParams, u, v float64) tsknSample {
	warpFreq := tsknClampInt(p.scale/2, 2, 16)
	warpAmp := 0.14 / float64(p.scale)
	wx := (tsknPeriodicFBM(u, v, warpFreq, warpFreq, 2, p.seed+101) - 0.5) * 2.0 * warpAmp
	wy := (tsknPeriodicFBM(u, v, warpFreq, warpFreq, 2, p.seed+211) - 0.5) * 2.0 * warpAmp
	wu := u + wx
	wv := v + wy

	// Cross-hatched epidermal micro-creases using two periodic Voronoi meshes:
	// axis-aligned and 45-degree sheared (u+v, u-v), which preserves exact unit periodicity.
	creaseA := tsknPeriodicVoronoi(wu, wv, p.scale, p.scale, p.seed+307)
	creaseB := tsknPeriodicVoronoi(wu+wv, wu-wv, p.scale, p.scale, p.seed+409)
	grooveA := 1.0 - tsknSmoothstep(0.015, 0.11, creaseA.edge)
	grooveB := 1.0 - tsknSmoothstep(0.015, 0.11, creaseB.edge)
	microCrease := tsknClamp01(0.62*grooveA + 0.48*grooveB)

	// Fine circular micro-skin pores with organic size and depth variation.
	poreFreq := tsknClampInt(p.scale*2, 8, 128)
	poreVor := tsknPeriodicVoronoi(wu, wv, poreFreq, poreFreq, p.seed+521)
	poreRadius := 0.11 + 0.13*poreVor.cellID
	porePit := 1.0 - tsknSmoothstep(0.0, poreRadius, poreVor.f1)
	poreWeight := tsknSmoothstep(0.22, 0.85, poreVor.cellID)
	poreDimple := porePit * poreWeight

	// Raised polygonal micro-islands between creases and pores.
	islandCrown := tsknSmoothstep(0.04, 0.24, creaseA.edge) * tsknSmoothstep(0.04, 0.24, creaseB.edge)

	// Subtle subcutaneous capillary flush and melanin tonal mottling.
	macroFreq := tsknClampInt(p.scale/4, 2, 16)
	capillary := tsknPeriodicFBM(u, v, macroFreq, macroFreq, 3, p.seed+631)
	melanin := tsknPeriodicFBM(u, v, tsknClampInt(p.scale/2, 2, 32), tsknClampInt(p.scale/2, 2, 32), 3, p.seed+743)
	microGrain := tsknPeriodicNoise(u, v, tsknClampInt(p.scale*4, 16, 192), tsknClampInt(p.scale*4, 16, 192), p.seed+853)

	// Height relief controlled by Depth: raised epidermis islands, depressed pores and creases.
	relief := 0.22*islandCrown - 0.32*microCrease - 0.42*poreDimple + 0.06*(microGrain-0.5)
	height := tsknClamp01(0.56 + relief*(0.45+0.95*p.depth))

	// Base epidermis tone with subtle warm capillary mottling.
	col := tsknLerpRGB(p.palette.base, p.palette.subsurface, tsknSmoothstep(0.32, 0.76, capillary)*0.34)
	col = tsknLerpRGB(col, p.palette.highlight, islandCrown*0.20*(0.55+0.45*melanin))
	col = tsknLerpRGB(col, p.palette.shadow, (0.52*microCrease+0.68*poreDimple)*(0.35+0.65*p.depth))
	col = tsknAddRGB(col, (melanin-0.5)*0.06+(microGrain-0.5)*0.025)

	// Freckles and pigment mottling driven by Blemishes.
	if p.blemishes > 0 {
		freckleFreq := tsknClampInt(p.scale*2, 8, 96)
		freckleVor := tsknPeriodicVoronoi(u, v, freckleFreq, freckleFreq, p.seed+967)
		cluster := tsknSmoothstep(0.38, 0.74, tsknPeriodicFBM(u, v, macroFreq, macroFreq, 3, p.seed+1061))
		dotR := 0.14 + 0.16*freckleVor.cellID
		freckleDot := (1.0 - tsknSmoothstep(0.05, dotR, freckleVor.f1)) * tsknSmoothstep(0.50, 0.92, freckleVor.cellID)
		freckleMask := tsknClamp01(freckleDot*(0.45+0.55*cluster)+cluster*0.24) * p.blemishes
		col = tsknLerpRGB(col, p.palette.blemish, freckleMask*0.72)
	}

	return tsknSample{rgb: col, height: height}
}

// tsknEvalReptile synthesizes bumpy pebbled lizard/dinosaur skin with larger polygonal
// tubercles surrounded by smaller granular bead scales.
func tsknEvalReptile(p tsknParams, u, v float64) tsknSample {
	warpFreq := tsknClampInt(p.scale/2, 2, 16)
	warpAmp := 0.16 / float64(p.scale)
	wx := (tsknPeriodicFBM(u, v, warpFreq, warpFreq, 2, p.seed+1201) - 0.5) * 2.0 * warpAmp
	wy := (tsknPeriodicFBM(u, v, warpFreq, warpFreq, 2, p.seed+1301) - 0.5) * 2.0 * warpAmp
	wu := u + wx
	wv := v + wy

	// Larger polygonal tubercles.
	tubFreq := tsknClampInt(p.scale/2, 2, 32)
	tubVor := tsknPeriodicVoronoi(wu, wv, tubFreq, tubFreq, p.seed+1409)
	// Tubercles occupy interior of selected cells, leaving wide interstitial channels for bead scales.
	tubSize := 0.24 + 0.16*tubVor.cellID
	tubInterior := tsknSmoothstep(0.06, 0.24, tubVor.edge)
	tubProfile := 1.0 - tsknSmoothstep(0.0, tubSize, tubVor.f1)
	tubDome := math.Pow(tsknClamp01(tubProfile*tubInterior), 0.72)
	tubMask := tsknSmoothstep(0.08, 0.42, tubDome)

	// Smaller granular bead scales filling the surrounding hide.
	beadFreq := tsknClampInt(p.scale*2, 8, 128)
	beadVor := tsknPeriodicVoronoi(wu, wv, beadFreq, beadFreq, p.seed+1511)
	beadEdge := tsknSmoothstep(0.02, 0.20, beadVor.edge)
	beadDome := math.Pow(beadEdge, 0.68) * (1.0 - 0.30*tsknClamp01(beadVor.f1))

	// Micro-keratin texture over tubercle crowns.
	keratinFreq := tsknClampInt(p.scale*4, 16, 192)
	keratin := tsknPeriodicNoise(u, v, keratinFreq, keratinFreq, p.seed+1601)
	macroFreq := tsknClampInt(p.scale/4, 2, 16)
	mottle := tsknPeriodicFBM(u, v, macroFreq, macroFreq, 3, p.seed+1709)

	// Combine granular bead scales with raised polygonal tubercles.
	beadH := 0.14 + 0.38*beadDome
	tubH := 0.36 + 0.58*tubDome + 0.05*(keratin-0.5)
	rawH := tsknLerp(beadH, tubH, tubMask)
	height := tsknClamp01(0.50 + (rawH-0.50)*(0.35+0.95*p.depth))

	// Shade interstitial grooves dark, granular beads mid-tone, tubercle crowns highlighted.
	beadCol := tsknLerpRGB(p.palette.shadow, p.palette.base, 0.28+0.72*beadDome)
	beadCol = tsknAddRGB(beadCol, (beadVor.cellID-0.5)*0.08)

	tubCol := tsknLerpRGB(p.palette.base, p.palette.highlight, tsknSmoothstep(0.25, 0.90, tubDome)*0.55)
	tubCol = tsknLerpRGB(tubCol, p.palette.subsurface, (1.0-tubDome)*0.22)
	tubCol = tsknAddRGB(tubCol, (tubVor.cellID-0.5)*0.11+(keratin-0.5)*0.04)

	col := tsknLerpRGB(beadCol, tubCol, tubMask)
	col = tsknAddRGB(col, (mottle-0.5)*0.07)

	// Speckled reptilian pigment bands and blotches.
	if p.blemishes > 0 {
		band := tsknSmoothstep(0.45, 0.78, tsknPeriodicFBM(u, v, macroFreq, tsknClampInt(macroFreq*2, 2, 32), 3, p.seed+1801))
		speckle := tsknSmoothstep(0.62, 0.92, tubVor.cellID*0.6+beadVor.cellID*0.4)
		spotMask := tsknClamp01(0.65*band+0.45*speckle) * p.blemishes
		col = tsknLerpRGB(col, p.palette.blemish, spotMask*0.76)
	}

	return tsknSample{rgb: col, height: height}
}

// tsknEvalUndead synthesizes necrotic mottled zombie/ghoul flesh with bruised purple-green
// veins, sunken cracks, and dry papery skin creases.
func tsknEvalUndead(p tsknParams, u, v float64) tsknSample {
	macroFreq := tsknClampInt(p.scale/4, 2, 16)
	midFreq := tsknClampInt(p.scale/2, 2, 32)
	warpAmp := 0.22 / float64(midFreq)

	wx := (tsknPeriodicFBM(u, v, macroFreq, macroFreq, 2, p.seed+2003) - 0.5) * 2.0 * warpAmp
	wy := (tsknPeriodicFBM(u, v, macroFreq, macroFreq, 2, p.seed+2111) - 0.5) * 2.0 * warpAmp
	wu := u + wx
	wv := v + wy

	// Sunken desiccation cracks via warped Voronoi borders.
	crackVor := tsknPeriodicVoronoi(wu, wv, midFreq, midFreq, p.seed+2207)
	sunkenCrack := 1.0 - tsknSmoothstep(0.01, 0.095, crackVor.edge)
	flapEdge := tsknSmoothstep(0.04, 0.22, crackVor.edge)

	// Dry papery skin creases (directional ridged wrinkles).
	wrinkleA := tsknPeriodicFBM(wu, wv, p.scale, midFreq, 2, p.seed+2311)
	wrinkleB := tsknPeriodicFBM(wu+wv, wu-wv, midFreq, p.scale, 2, p.seed+2417)
	ridgeA := math.Pow(1.0-math.Abs(wrinkleA*2.0-1.0), 3.0)
	ridgeB := math.Pow(1.0-math.Abs(wrinkleB*2.0-1.0), 3.0)
	paperyCrease := tsknClamp01(0.58*ridgeA + 0.42*ridgeB)

	// Branching bruised subcutaneous veins via sharpened ridged fBm.
	veinN1 := tsknPeriodicFBM(wu, wv, macroFreq, macroFreq, 3, p.seed+2503)
	veinN2 := tsknPeriodicFBM(wu, wv, midFreq, midFreq, 2, p.seed+2609)
	veinR1 := 1.0 - math.Abs(veinN1*2.0-1.0)
	veinR2 := 1.0 - math.Abs(veinN2*2.0-1.0)
	veins := math.Pow(tsknClamp01(0.65*veinR1+0.35*veinR2), 5.0)

	// Necrotic blotchy mottling.
	mottle := tsknPeriodicFBM(u, v, macroFreq, macroFreq, 3, p.seed+2707)
	bruise := tsknSmoothstep(0.38, 0.78, tsknPeriodicFBM(u, v, midFreq, midFreq, 3, p.seed+2801))
	grit := tsknPeriodicNoise(u, v, tsknClampInt(p.scale*3, 12, 160), tsknClampInt(p.scale*3, 12, 160), p.seed+2903)

	// Sunken cracks dip sharply; veins bulge slightly; papery creases etch fine lines.
	rawH := 0.56 + 0.16*flapEdge + 0.14*veins*(0.4+0.6*p.blemishes) - 0.46*sunkenCrack - 0.22*paperyCrease + 0.06*(grit-0.5)
	height := tsknClamp01(0.50 + (rawH-0.50)*(0.35+0.95*p.depth))

	// Desaturated papery flesh base with bruised purple-green undertones.
	veinPurple := [3]float64{
		tsknClamp01(0.55*p.palette.subsurface[0] + 0.35*p.palette.blemish[0] + 0.08),
		tsknClamp01(0.45*p.palette.subsurface[1] + 0.40*p.palette.blemish[1] + 0.12),
		tsknClamp01(0.60*p.palette.subsurface[2] + 0.35*p.palette.blemish[2] + 0.14),
	}
	col := tsknLerpRGB(p.palette.base, p.palette.highlight, flapEdge*0.24*(0.5+0.5*mottle))
	col = tsknLerpRGB(col, p.palette.subsurface, bruise*(0.30+0.42*p.blemishes))
	col = tsknLerpRGB(col, veinPurple, veins*(0.48+0.48*p.blemishes))
	col = tsknLerpRGB(col, p.palette.shadow, paperyCrease*0.42*(0.4+0.6*p.depth))
	col = tsknLerpRGB(col, p.palette.shadow, sunkenCrack*0.86)
	col = tsknAddRGB(col, (mottle-0.5)*0.08+(grit-0.5)*0.03)

	if p.blemishes > 0 {
		necroticSpot := tsknSmoothstep(0.52, 0.84, bruise*0.65+mottle*0.35) * p.blemishes
		col = tsknLerpRGB(col, p.palette.blemish, necroticSpot*0.68)
	}

	return tsknSample{rgb: col, height: height}
}

// tsknEvalChitin synthesizes glossy segmented insectoid/alien carapace shell with fine
// parallel micro-striations and speckled pigment bands.
func tsknEvalChitin(p tsknParams, u, v float64) tsknSample {
	// Integer segment count guarantees exact 2D periodicity.
	segCount := tsknClampInt(p.scale/4, 2, 16)
	archFreq := tsknClampInt(segCount/2, 1, 8)

	// Periodic arched segment wave along u gives organic overlapping carapace plates.
	wave := 0.16*math.Sin(2.0*math.Pi*float64(archFreq)*u) +
		0.08*(tsknPeriodicFBM(u, v, tsknClampInt(segCount, 2, 16), segCount, 2, p.seed+3109)-0.5)
	sv := v*float64(segCount) + wave
	segIdx := tsknMod(int(math.Floor(sv)), segCount)
	lv := sv - math.Floor(sv) // [0, 1) within segment

	// Overlapping plate profile: sharp recessed suture at lv~0, beveled leading lip, glossy convex crown.
	suture := 1.0 - tsknSmoothstep(0.0, 0.09, lv)
	trailingLip := tsknSmoothstep(1.0, 0.88, lv)
	crown := math.Sin(math.Pi*tsknClamp01((lv-0.06)/0.88)) * trailingLip
	plateDome := math.Pow(tsknClamp01(crown), 0.62)

	// Fine parallel micro-striations running across the carapace shell.
	striateLong := tsknClampInt(p.scale*4, 16, 192)
	striateWide := tsknClampInt(p.scale/2, 2, 32)
	striations := tsknPeriodicNoise(u, v, striateWide, striateLong, p.seed+3203)
	microPit := tsknPeriodicVoronoi(u, v, tsknClampInt(p.scale*2, 8, 128), tsknClampInt(p.scale*2, 8, 128), p.seed+3307)
	shellPits := (1.0 - tsknSmoothstep(0.0, 0.14, microPit.f1)) * tsknSmoothstep(0.60, 0.95, microPit.cellID)

	// Glossy specular ridge highlight along the convex crown of each segment.
	specBand := math.Exp(-math.Pow((lv-0.46)/0.16, 2.0)) * (1.0 - suture)

	// Per-segment tonal shift and macro iridescence/mottling.
	segTone := (tsknHash2F(segIdx, 0, p.seed+3407) - 0.5) * 0.10
	macro := tsknPeriodicFBM(u, v, tsknClampInt(p.scale/4, 2, 16), tsknClampInt(p.scale/4, 2, 16), 3, p.seed+3511)

	rawH := 0.24 + 0.64*plateDome + 0.08*(striations-0.5) - 0.30*suture - 0.14*shellPits
	height := tsknClamp01(0.50 + (rawH-0.50)*(0.35+0.95*p.depth))

	col := tsknLerpRGB(p.palette.shadow, p.palette.base, 0.22+0.78*plateDome)
	col = tsknLerpRGB(col, p.palette.subsurface, tsknSmoothstep(0.35, 0.80, macro)*0.26*(1.0-suture))
	col = tsknLerpRGB(col, p.palette.highlight, specBand*(0.46+0.18*striations))
	col = tsknLerpRGB(col, p.palette.shadow, suture*0.84)
	col = tsknAddRGB(col, segTone+(striations-0.5)*0.045)

	// Speckled pigment bands along segment margins driven by Blemishes.
	if p.blemishes > 0 {
		marginBand := tsknSmoothstep(0.58, 0.90, lv) * (1.0 - suture)
		speckVor := tsknPeriodicVoronoi(u, v, tsknClampInt(p.scale*2, 8, 96), tsknClampInt(p.scale*2, 8, 96), p.seed+3613)
		speck := (1.0 - tsknSmoothstep(0.05, 0.24, speckVor.f1)) * tsknSmoothstep(0.42, 0.90, speckVor.cellID)
		pigmentMask := tsknClamp01(marginBand*0.58+speck*(0.45+0.55*marginBand)) * p.blemishes
		col = tsknLerpRGB(col, p.palette.blemish, pigmentMask*0.80)
	}

	return tsknSample{rgb: col, height: height}
}

// tsknPeriodicVoronoi computes strictly periodic 2D Voronoi distances (F1, F2, F2-F1) and cell hash.
func tsknPeriodicVoronoi(u, v float64, freqX, freqY int, seed int64) tsknVoronoi {
	x := u * float64(freqX)
	y := v * float64(freqY)
	ix := int(math.Floor(x))
	iy := int(math.Floor(y))

	f1Sq := 1e9
	f2Sq := 1e9
	bestID := 0.5

	for dy := -1; dy <= 1; dy++ {
		cy := iy + dy
		wy := tsknMod(cy, freqY)
		for dx := -1; dx <= 1; dx++ {
			cx := ix + dx
			wx := tsknMod(cx, freqX)

			px := float64(cx) + 0.12 + 0.76*tsknHash2F(wx, wy, seed+11)
			py := float64(cy) + 0.12 + 0.76*tsknHash2F(wx, wy, seed+29)
			ddx := px - x
			ddy := py - y
			dSq := ddx*ddx + ddy*ddy

			if dSq < f1Sq {
				f2Sq = f1Sq
				f1Sq = dSq
				bestID = tsknHash2F(wx, wy, seed+71)
			} else if dSq < f2Sq {
				f2Sq = dSq
			}
		}
	}

	f1 := math.Sqrt(f1Sq)
	f2 := math.Sqrt(f2Sq)
	return tsknVoronoi{
		f1:     f1,
		f2:     f2,
		edge:   f2 - f1,
		cellID: bestID,
	}
}

func tsknPeriodicFBM(u, v float64, freqX, freqY, octaves int, seed int64) float64 {
	sum := 0.0
	amp := 0.5
	norm := 0.0
	fx, fy := freqX, freqY
	for i := range octaves {
		sum += amp * tsknPeriodicNoise(u, v, fx, fy, seed+int64(i)*131)
		norm += amp
		amp *= 0.5
		fx *= 2
		fy *= 2
	}
	if norm <= 0 {
		return 0.5
	}
	return sum / norm
}

func tsknPeriodicNoise(u, v float64, freqX, freqY int, seed int64) float64 {
	if freqX < 1 {
		freqX = 1
	}
	if freqY < 1 {
		freqY = 1
	}
	x := u * float64(freqX)
	y := v * float64(freqY)
	ix0 := int(math.Floor(x))
	iy0 := int(math.Floor(y))
	tx := x - float64(ix0)
	ty := y - float64(iy0)

	sx := tsknFade(tx)
	sy := tsknFade(ty)

	x0 := tsknMod(ix0, freqX)
	x1 := tsknMod(ix0+1, freqX)
	y0 := tsknMod(iy0, freqY)
	y1 := tsknMod(iy0+1, freqY)

	v00 := tsknHash2F(x0, y0, seed)
	v10 := tsknHash2F(x1, y0, seed)
	v01 := tsknHash2F(x0, y1, seed)
	v11 := tsknHash2F(x1, y1, seed)

	nx0 := tsknLerp(v00, v10, sx)
	nx1 := tsknLerp(v01, v11, sx)
	return tsknLerp(nx0, nx1, sy)
}

func tsknSeamMAE(img *image.NRGBA) (hDiff, vDiff float64) {
	w := img.Bounds().Dx()
	h := img.Bounds().Dy()
	if w <= 1 || h <= 1 {
		return 0, 0
	}
	sumH := 0.0
	for y := range h {
		o0 := y * img.Stride
		oLast := o0 + (w-1)*4
		for c := range 3 {
			sumH += math.Abs(float64(img.Pix[o0+c]) - float64(img.Pix[oLast+c]))
		}
	}
	sumV := 0.0
	for x := range w {
		o0 := x * 4
		oLast := (h-1)*img.Stride + x*4
		for c := range 3 {
			sumV += math.Abs(float64(img.Pix[o0+c]) - float64(img.Pix[oLast+c]))
		}
	}
	return sumH / (3.0 * 255.0 * float64(h)), sumV / (3.0 * 255.0 * float64(w))
}

func tsknHash2F(x, y int, seed int64) float64 {
	h := uint64(0x243f6a8885a308d3) ^ uint64(seed)*0x9e3779b97f4a7c15 ^ uint64(int64(x))*0xbf58476d1ce4e5b9 ^ uint64(int64(y))*0x94d049bb133111eb
	h ^= h >> 30
	h *= 0xbf58476d1ce4e5b9
	h ^= h >> 27
	h *= 0x94d049bb133111eb
	h ^= h >> 31
	return float64(h>>11) * (1.0 / (1 << 53))
}

func tsknMustHex(s string) [3]float64 {
	raw := strings.TrimPrefix(strings.TrimSpace(s), "#")
	v, err := strconv.ParseUint(raw, 16, 32)
	if err != nil {
		panic(err)
	}
	return [3]float64{
		float64((v>>16)&0xff) / 255.0,
		float64((v>>8)&0xff) / 255.0,
		float64(v&0xff) / 255.0,
	}
}

func tsknFade(t float64) float64 {
	return t * t * t * (t*(t*6.0-15.0) + 10.0)
}

func tsknSmoothstep(edge0, edge1, x float64) float64 {
	if edge1 <= edge0 {
		if x < edge0 {
			return 0
		}
		return 1
	}
	t := tsknClamp01((x - edge0) / (edge1 - edge0))
	return t * t * (3.0 - 2.0*t)
}

func tsknMod(a, m int) int {
	r := a % m
	if r < 0 {
		r += m
	}
	return r
}

func tsknClampInt(v, lo, hi int) int {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

func tsknClamp01(v float64) float64 {
	if v < 0 {
		return 0
	}
	if v > 1 {
		return 1
	}
	return v
}

func tsknLerp(a, b, t float64) float64 {
	return a + (b-a)*t
}

func tsknLerpRGB(a, b [3]float64, t float64) [3]float64 {
	return [3]float64{
		tsknClamp01(a[0] + (b[0]-a[0])*t),
		tsknClamp01(a[1] + (b[1]-a[1])*t),
		tsknClamp01(a[2] + (b[2]-a[2])*t),
	}
}

func tsknAddRGB(c [3]float64, delta float64) [3]float64 {
	return [3]float64{
		tsknClamp01(c[0] + delta),
		tsknClamp01(c[1] + delta),
		tsknClamp01(c[2] + delta),
	}
}

func tsknQuantizeU8(v float64) uint8 {
	return uint8(math.Round(tsknClamp01(v) * 255.0))
}

func tsknRound6(v float64) float64 {
	return math.Round(v*1e6) / 1e6
}
