package mediatexthatch

import (
	"fmt"
	"image"
	"math"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediaexr"
)

// TexTerrazzoStyle names a built-in procedural architectural terrazzo material style.
type TexTerrazzoStyle string

const (
	TexTerrazzoVenetian TexTerrazzoStyle = "venetian"
	TexTerrazzoModern   TexTerrazzoStyle = "modern"
	TexTerrazzoDark     TexTerrazzoStyle = "dark"
	TexTerrazzoPastel   TexTerrazzoStyle = "pastel"
	TexTerrazzoBrass    TexTerrazzoStyle = "brass"
)

// TexTerrazzoMode names the primary output channel for the terrazzo PBR synthesizer.
type TexTerrazzoMode string

const (
	TexTerrazzoAlbedo    TexTerrazzoMode = "albedo"
	TexTerrazzoHeight    TexTerrazzoMode = "height"
	TexTerrazzoRoughness TexTerrazzoMode = "roughness"
	TexTerrazzoMask      TexTerrazzoMode = "mask"
)

const (
	DefaultTexTerrazzoWidth     = 512
	DefaultTexTerrazzoHeight    = 512
	MinTexTerrazzoDim           = 1
	MaxTexTerrazzoDim           = 4096
	DefaultTexTerrazzoStyle     = TexTerrazzoVenetian
	DefaultTexTerrazzoMode      = TexTerrazzoAlbedo
	DefaultTexTerrazzoDensity   = 1.0
	MinTexTerrazzoDensity       = 0.2
	MaxTexTerrazzoDensity       = 2.0
	DefaultTexTerrazzoChipScale = 1.0
	MinTexTerrazzoChipScale     = 0.4
	MaxTexTerrazzoChipScale     = 2.5
	DefaultTexTerrazzoGrid      = 2
	MinTexTerrazzoGrid          = 1
	MaxTexTerrazzoGrid          = 16
	DefaultTexTerrazzoSeed      = int64(1)
)

// ListTexTerrazzoStyles returns all supported terrazzo styles in canonical order.
func ListTexTerrazzoStyles() []string {
	return []string{
		string(TexTerrazzoVenetian),
		string(TexTerrazzoModern),
		string(TexTerrazzoDark),
		string(TexTerrazzoPastel),
		string(TexTerrazzoBrass),
	}
}

// ParseTexTerrazzoStyle validates and normalizes a terrazzo style name.
func ParseTexTerrazzoStyle(raw string) (TexTerrazzoStyle, error) {
	s := TexTerrazzoStyle(strings.ToLower(strings.TrimSpace(raw)))
	switch s {
	case TexTerrazzoVenetian, TexTerrazzoModern, TexTerrazzoDark, TexTerrazzoPastel, TexTerrazzoBrass:
		return s, nil
	default:
		return "", fmt.Errorf("unknown gen tex terrazzo style %q (want %s)", raw, strings.Join(ListTexTerrazzoStyles(), ", "))
	}
}

// ListTexTerrazzoModes returns all supported output channel modes in canonical order.
func ListTexTerrazzoModes() []string {
	return []string{
		string(TexTerrazzoAlbedo),
		string(TexTerrazzoHeight),
		string(TexTerrazzoRoughness),
		string(TexTerrazzoMask),
	}
}

// ParseTexTerrazzoMode validates and normalizes an output channel mode name.
func ParseTexTerrazzoMode(raw string) (TexTerrazzoMode, error) {
	m := TexTerrazzoMode(strings.ToLower(strings.TrimSpace(raw)))
	switch m {
	case TexTerrazzoAlbedo, TexTerrazzoHeight, TexTerrazzoRoughness, TexTerrazzoMask:
		return m, nil
	default:
		return "", fmt.Errorf("unknown gen tex terrazzo mode %q (want %s)", raw, strings.Join(ListTexTerrazzoModes(), ", "))
	}
}

// TexTerrazzoOptions configures GenerateTexTerrazzo, GenerateTexTerrazzoMaps, and GenerateTexTerrazzoFile.
type TexTerrazzoOptions struct {
	Width        int
	Height       int
	Style        TexTerrazzoStyle
	Mode         TexTerrazzoMode
	Density      float64
	ChipScale    float64
	Grid         int
	BaseColor    string
	Seed         int64
	OutHeight    string
	OutRoughness string
	OutMask      string
}

// DefaultTexTerrazzoOptions returns TexTerrazzoOptions populated with defaults.
func DefaultTexTerrazzoOptions() TexTerrazzoOptions {
	return TexTerrazzoOptions{
		Width:     DefaultTexTerrazzoWidth,
		Height:    DefaultTexTerrazzoHeight,
		Style:     DefaultTexTerrazzoStyle,
		Mode:      DefaultTexTerrazzoMode,
		Density:   DefaultTexTerrazzoDensity,
		ChipScale: DefaultTexTerrazzoChipScale,
		Grid:      DefaultTexTerrazzoGrid,
		Seed:      DefaultTexTerrazzoSeed,
	}
}

// TexTerrazzoMaps holds all four PBR channels synthesized in a single pass.
type TexTerrazzoMaps struct {
	Albedo    *image.NRGBA
	Height    *image.NRGBA
	Roughness *image.NRGBA
	Mask      *image.NRGBA
}

// TexTerrazzoReport summarizes a generated procedural terrazzo PBR texture set.
type TexTerrazzoReport struct {
	Output        string  `json:"output,omitempty"`
	OutHeight     string  `json:"outHeight,omitempty"`
	OutRoughness  string  `json:"outRoughness,omitempty"`
	OutMask       string  `json:"outMask,omitempty"`
	Width         int     `json:"width"`
	Height        int     `json:"height"`
	Style         string  `json:"style"`
	Mode          string  `json:"mode"`
	Density       float64 `json:"density"`
	ChipScale     float64 `json:"chipScale"`
	Grid          int     `json:"grid"`
	Seed          int64   `json:"seed"`
	ChipCount     int     `json:"chipCount"`
	ChipFraction  float64 `json:"chipFraction"`
	MeanLuminance float64 `json:"meanLuminance"`
	HorizSeamMAE  float64 `json:"horizSeamMAE"`
	VertSeamMAE   float64 `json:"vertSeamMAE"`
	SeamMAE       float64 `json:"seamMAE"`
}

type ttrzRGB [3]float64

type ttrzSwatch struct {
	color     ttrzRGB
	veinColor ttrzRGB
	weight    float64
	roughness float64
	veinAmt   float64
	metallic  bool
}

type ttrzTierSpec struct {
	baseCount  int
	minRadius  float64
	maxRadius  float64
	minSides   int
	maxSides   int
	minAspect  float64
	maxAspect  float64
	clearance  float64
	maxRetries int
}

type ttrzStylePreset struct {
	binderColor     ttrzRGB
	binderRoughness float64
	binderSpeckle   float64
	binderPitting   float64
	brassColor      ttrzRGB
	hasBrassGrid    bool
	swatches        []ttrzSwatch
	tiers           []ttrzTierSpec
}

const ttrzMaxPolySides = 7

const ttrzGridRes = 16

type ttrzChip struct {
	cx        float64
	cy        float64
	maxR      float64
	maxR2     float64
	sides     int
	nx        [ttrzMaxPolySides]float64
	ny        [ttrzMaxPolySides]float64
	edgeD     [ttrzMaxPolySides]float64
	color     ttrzRGB
	veinColor ttrzRGB
	veinAmt   float64
	veinFreq  float64
	veinCos   float64
	veinSin   float64
	veinPhase float64
	roughness float64
	heightOff float64
	metallic  bool
	tier      int
}

type ttrzParams struct {
	width       int
	height      int
	style       TexTerrazzoStyle
	mode        TexTerrazzoMode
	density     float64
	chipScale   float64
	grid        int
	seed        int64
	preset      ttrzStylePreset
	binderColor ttrzRGB
	aaWidth     float64
	stripHalfUV float64
	chips       []ttrzChip
	buckets     [ttrzGridRes * ttrzGridRes][]int
}

type ttrzSample struct {
	albedo    ttrzRGB
	height    float64
	roughness float64
	mask      float64
}

// GenerateTexTerrazzo synthesizes a strictly 2D-periodic procedural terrazzo PBR texture
// for the primary channel specified by opts.Mode.
func GenerateTexTerrazzo(opts TexTerrazzoOptions) (*image.NRGBA, TexTerrazzoReport, error) {
	p, err := ttrzResolve(opts)
	if err != nil {
		return nil, TexTerrazzoReport{}, err
	}
	wantA := p.mode == TexTerrazzoAlbedo
	wantH := p.mode == TexTerrazzoHeight
	wantR := p.mode == TexTerrazzoRoughness
	wantM := p.mode == TexTerrazzoMask

	maps, report := ttrzRender(p, wantA, wantH, wantR, wantM)
	return ttrzPickMode(maps, p.mode), report, nil
}

// GenerateTexTerrazzoMaps synthesizes all four PBR channels (albedo, height, roughness, mask)
// in a single strictly 2D-periodic pass.
func GenerateTexTerrazzoMaps(opts TexTerrazzoOptions) (TexTerrazzoMaps, TexTerrazzoReport, error) {
	p, err := ttrzResolve(opts)
	if err != nil {
		return TexTerrazzoMaps{}, TexTerrazzoReport{}, err
	}
	maps, report := ttrzRender(p, true, true, true, true)
	return maps, report, nil
}

// GenerateTexTerrazzoFile synthesizes a terrazzo texture and writes the primary -o PNG
// plus any requested companion maps (OutHeight, OutRoughness, OutMask) in a single pass.
func GenerateTexTerrazzoFile(outPath string, opts TexTerrazzoOptions) (TexTerrazzoReport, error) {
	if strings.TrimSpace(outPath) == "" {
		return TexTerrazzoReport{}, fmt.Errorf("media: output path is required")
	}
	p, err := ttrzResolve(opts)
	if err != nil {
		return TexTerrazzoReport{}, err
	}

	outH := strings.TrimSpace(opts.OutHeight)
	outR := strings.TrimSpace(opts.OutRoughness)
	outM := strings.TrimSpace(opts.OutMask)

	wantA := p.mode == TexTerrazzoAlbedo
	wantH := p.mode == TexTerrazzoHeight || outH != ""
	wantR := p.mode == TexTerrazzoRoughness || outR != ""
	wantM := p.mode == TexTerrazzoMask || outM != ""

	maps, report := ttrzRender(p, wantA, wantH, wantR, wantM)

	if err := ttrzWritePNG(outPath, ttrzPickMode(maps, p.mode)); err != nil {
		return TexTerrazzoReport{}, err
	}
	report.Output = outPath

	if outH != "" {
		if err := ttrzWritePNG(outH, maps.Height); err != nil {
			return TexTerrazzoReport{}, err
		}
		report.OutHeight = outH
	}
	if outR != "" {
		if err := ttrzWritePNG(outR, maps.Roughness); err != nil {
			return TexTerrazzoReport{}, err
		}
		report.OutRoughness = outR
	}
	if outM != "" {
		if err := ttrzWritePNG(outM, maps.Mask); err != nil {
			return TexTerrazzoReport{}, err
		}
		report.OutMask = outM
	}
	return report, nil
}

func ttrzPickMode(maps TexTerrazzoMaps, mode TexTerrazzoMode) *image.NRGBA {
	switch mode {
	case TexTerrazzoHeight:
		return maps.Height
	case TexTerrazzoRoughness:
		return maps.Roughness
	case TexTerrazzoMask:
		return maps.Mask
	default:
		return maps.Albedo
	}
}

func ttrzWritePNG(outPath string, img *image.NRGBA) error {
	dir := filepath.Dir(outPath)
	if dir != "" && dir != "." {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return fmt.Errorf("media: create output directory %s: %w", dir, err)
		}
	}
	return mediaexr.WritePNG(outPath, img)
}

func ttrzResolve(opts TexTerrazzoOptions) (*ttrzParams, error) {
	style := opts.Style
	if strings.TrimSpace(string(style)) == "" {
		style = DefaultTexTerrazzoStyle
	}
	style, err := ParseTexTerrazzoStyle(string(style))
	if err != nil {
		return nil, fmt.Errorf("media: %w", err)
	}

	mode := opts.Mode
	if strings.TrimSpace(string(mode)) == "" {
		mode = DefaultTexTerrazzoMode
	}
	mode, err = ParseTexTerrazzoMode(string(mode))
	if err != nil {
		return nil, fmt.Errorf("media: %w", err)
	}

	if opts.Width < MinTexTerrazzoDim || opts.Width > MaxTexTerrazzoDim {
		return nil, fmt.Errorf("media: width must be between %d and %d, got %d", MinTexTerrazzoDim, MaxTexTerrazzoDim, opts.Width)
	}
	if opts.Height < MinTexTerrazzoDim || opts.Height > MaxTexTerrazzoDim {
		return nil, fmt.Errorf("media: height must be between %d and %d, got %d", MinTexTerrazzoDim, MaxTexTerrazzoDim, opts.Height)
	}
	if err := ttrzCheckFloat("density", opts.Density, MinTexTerrazzoDensity, MaxTexTerrazzoDensity); err != nil {
		return nil, err
	}
	if err := ttrzCheckFloat("chip-scale", opts.ChipScale, MinTexTerrazzoChipScale, MaxTexTerrazzoChipScale); err != nil {
		return nil, err
	}
	if opts.Grid < MinTexTerrazzoGrid || opts.Grid > MaxTexTerrazzoGrid {
		return nil, fmt.Errorf("media: grid must be between %d and %d, got %d", MinTexTerrazzoGrid, MaxTexTerrazzoGrid, opts.Grid)
	}

	preset := ttrzStylePresets(style)
	binderColor := preset.binderColor
	if strings.TrimSpace(opts.BaseColor) != "" {
		bc, err := ttrzParseHexColor(opts.BaseColor)
		if err != nil {
			return nil, diag.Usagef("-base-color: %v", err)
		}
		binderColor = bc
	}

	maxDim := opts.Width
	if opts.Height > maxDim {
		maxDim = opts.Height
	}
	aaWidth := 0.85 / float64(maxDim)
	stripHalfUV := 0.0042
	minStripHalf := 0.9 / float64(maxDim)
	if stripHalfUV < minStripHalf {
		stripHalfUV = minStripHalf
	}
	maxStripHalf := 0.12 / float64(opts.Grid)
	if stripHalfUV > maxStripHalf {
		stripHalfUV = maxStripHalf
	}

	p := &ttrzParams{
		width:       opts.Width,
		height:      opts.Height,
		style:       style,
		mode:        mode,
		density:     opts.Density,
		chipScale:   opts.ChipScale,
		grid:        opts.Grid,
		seed:        opts.Seed,
		preset:      preset,
		binderColor: binderColor,
		aaWidth:     aaWidth,
		stripHalfUV: stripHalfUV,
	}
	ttrzGenerateChips(p)
	return p, nil
}

func ttrzStylePresets(style TexTerrazzoStyle) ttrzStylePreset {
	switch style {
	case TexTerrazzoModern:
		return ttrzStylePreset{
			binderColor:     ttrzRGB{0.843, 0.851, 0.863}, // #d7d9dc sleek light gray
			binderRoughness: 0.44,
			binderSpeckle:   0.045,
			binderPitting:   0.055,
			swatches: []ttrzSwatch{
				{color: ttrzRGB{0.290, 0.325, 0.369}, veinColor: ttrzRGB{0.420, 0.455, 0.502}, weight: 0.30, roughness: 0.21, veinAmt: 0.35}, // slate
				{color: ttrzRGB{0.847, 0.604, 0.580}, veinColor: ttrzRGB{0.925, 0.765, 0.745}, weight: 0.24, roughness: 0.20, veinAmt: 0.25}, // blush
				{color: ttrzRGB{0.494, 0.600, 0.522}, veinColor: ttrzRGB{0.640, 0.725, 0.665}, weight: 0.24, roughness: 0.22, veinAmt: 0.28}, // sage
				{color: ttrzRGB{0.937, 0.945, 0.953}, veinColor: ttrzRGB{0.820, 0.835, 0.855}, weight: 0.14, roughness: 0.18, veinAmt: 0.30}, // crisp white
				{color: ttrzRGB{0.560, 0.576, 0.600}, veinColor: ttrzRGB{0.680, 0.695, 0.715}, weight: 0.08, roughness: 0.23, veinAmt: 0.20}, // cool pewter
			},
			tiers: []ttrzTierSpec{
				{baseCount: 42, minRadius: 0.042, maxRadius: 0.072, minSides: 4, maxSides: 6, minAspect: 0.62, maxAspect: 0.94, clearance: 0.96, maxRetries: 24},
				{baseCount: 75, minRadius: 0.020, maxRadius: 0.038, minSides: 3, maxSides: 6, minAspect: 0.58, maxAspect: 0.92, clearance: 0.90, maxRetries: 18},
				{baseCount: 130, minRadius: 0.008, maxRadius: 0.017, minSides: 3, maxSides: 5, minAspect: 0.55, maxAspect: 0.95, clearance: 0.82, maxRetries: 12},
			},
		}
	case TexTerrazzoDark:
		return ttrzStylePreset{
			binderColor:     ttrzRGB{0.145, 0.153, 0.169}, // #25272b charcoal obsidian
			binderRoughness: 0.42,
			binderSpeckle:   0.040,
			binderPitting:   0.050,
			swatches: []ttrzSwatch{
				{color: ttrzRGB{0.933, 0.941, 0.949}, veinColor: ttrzRGB{0.745, 0.765, 0.790}, weight: 0.34, roughness: 0.17, veinAmt: 0.42},                 // white Carrara
				{color: ttrzRGB{0.788, 0.635, 0.294}, veinColor: ttrzRGB{0.945, 0.825, 0.490}, weight: 0.18, roughness: 0.15, veinAmt: 0.22, metallic: true}, // gold shard
				{color: ttrzRGB{0.655, 0.678, 0.714}, veinColor: ttrzRGB{0.835, 0.855, 0.885}, weight: 0.24, roughness: 0.16, veinAmt: 0.25, metallic: true}, // silver shard
				{color: ttrzRGB{0.275, 0.290, 0.318}, veinColor: ttrzRGB{0.415, 0.435, 0.468}, weight: 0.24, roughness: 0.22, veinAmt: 0.30},                 // basalt gray
			},
			tiers: []ttrzTierSpec{
				{baseCount: 44, minRadius: 0.032, maxRadius: 0.056, minSides: 3, maxSides: 6, minAspect: 0.45, maxAspect: 0.84, clearance: 0.94, maxRetries: 24},
				{baseCount: 105, minRadius: 0.015, maxRadius: 0.030, minSides: 3, maxSides: 5, minAspect: 0.42, maxAspect: 0.82, clearance: 0.88, maxRetries: 18},
				{baseCount: 200, minRadius: 0.006, maxRadius: 0.013, minSides: 3, maxSides: 5, minAspect: 0.45, maxAspect: 0.88, clearance: 0.80, maxRetries: 12},
			},
		}
	case TexTerrazzoPastel:
		return ttrzStylePreset{
			binderColor:     ttrzRGB{0.961, 0.937, 0.894}, // #f5efe4 warm cream
			binderRoughness: 0.46,
			binderSpeckle:   0.038,
			binderPitting:   0.048,
			swatches: []ttrzSwatch{
				{color: ttrzRGB{0.922, 0.525, 0.471}, veinColor: ttrzRGB{0.975, 0.680, 0.635}, weight: 0.27, roughness: 0.22, veinAmt: 0.16}, // coral
				{color: ttrzRGB{0.494, 0.784, 0.698}, veinColor: ttrzRGB{0.685, 0.885, 0.820}, weight: 0.26, roughness: 0.22, veinAmt: 0.16}, // mint
				{color: ttrzRGB{0.886, 0.722, 0.310}, veinColor: ttrzRGB{0.955, 0.840, 0.510}, weight: 0.24, roughness: 0.21, veinAmt: 0.18}, // mustard
				{color: ttrzRGB{0.192, 0.282, 0.420}, veinColor: ttrzRGB{0.320, 0.425, 0.580}, weight: 0.23, roughness: 0.20, veinAmt: 0.20}, // navy
			},
			tiers: []ttrzTierSpec{
				{baseCount: 48, minRadius: 0.034, maxRadius: 0.058, minSides: 4, maxSides: 7, minAspect: 0.58, maxAspect: 0.92, clearance: 0.95, maxRetries: 24},
				{baseCount: 95, minRadius: 0.017, maxRadius: 0.031, minSides: 3, maxSides: 6, minAspect: 0.55, maxAspect: 0.90, clearance: 0.88, maxRetries: 18},
				{baseCount: 155, minRadius: 0.007, maxRadius: 0.015, minSides: 3, maxSides: 5, minAspect: 0.55, maxAspect: 0.94, clearance: 0.82, maxRetries: 12},
			},
		}
	case TexTerrazzoBrass:
		return ttrzStylePreset{
			binderColor:     ttrzRGB{0.910, 0.886, 0.835}, // #e8e2d5 museum limestone ivory
			binderRoughness: 0.43,
			binderSpeckle:   0.045,
			binderPitting:   0.050,
			brassColor:      ttrzRGB{0.784, 0.643, 0.329}, // #c8a454 architectural brass inlay
			hasBrassGrid:    true,
			swatches: []ttrzSwatch{
				{color: ttrzRGB{0.235, 0.318, 0.290}, veinColor: ttrzRGB{0.370, 0.465, 0.430}, weight: 0.24, roughness: 0.19, veinAmt: 0.38}, // verde marble
				{color: ttrzRGB{0.753, 0.588, 0.345}, veinColor: ttrzRGB{0.880, 0.745, 0.525}, weight: 0.24, roughness: 0.20, veinAmt: 0.30}, // sienna ochre
				{color: ttrzRGB{0.255, 0.255, 0.268}, veinColor: ttrzRGB{0.420, 0.420, 0.435}, weight: 0.22, roughness: 0.18, veinAmt: 0.35}, // nero marble
				{color: ttrzRGB{0.953, 0.937, 0.902}, veinColor: ttrzRGB{0.840, 0.815, 0.765}, weight: 0.20, roughness: 0.18, veinAmt: 0.28}, // ivory marble
				{color: ttrzRGB{0.665, 0.412, 0.345}, veinColor: ttrzRGB{0.795, 0.565, 0.495}, weight: 0.10, roughness: 0.21, veinAmt: 0.26}, // rose rosso
			},
			tiers: []ttrzTierSpec{
				{baseCount: 44, minRadius: 0.030, maxRadius: 0.052, minSides: 4, maxSides: 7, minAspect: 0.58, maxAspect: 0.92, clearance: 0.94, maxRetries: 24},
				{baseCount: 105, minRadius: 0.015, maxRadius: 0.028, minSides: 3, maxSides: 6, minAspect: 0.54, maxAspect: 0.90, clearance: 0.88, maxRetries: 18},
				{baseCount: 195, minRadius: 0.006, maxRadius: 0.013, minSides: 3, maxSides: 5, minAspect: 0.55, maxAspect: 0.92, clearance: 0.80, maxRetries: 12},
			},
		}
	default: // TexTerrazzoVenetian
		return ttrzStylePreset{
			binderColor:     ttrzRGB{0.922, 0.898, 0.847}, // #ebe5d8 classic warm ivory cement
			binderRoughness: 0.45,
			binderSpeckle:   0.050,
			binderPitting:   0.055,
			swatches: []ttrzSwatch{
				{color: ttrzRGB{0.784, 0.588, 0.294}, veinColor: ttrzRGB{0.895, 0.745, 0.490}, weight: 0.24, roughness: 0.20, veinAmt: 0.32}, // warm ochre
				{color: ttrzRGB{0.710, 0.365, 0.259}, veinColor: ttrzRGB{0.835, 0.535, 0.425}, weight: 0.23, roughness: 0.21, veinAmt: 0.30}, // terracotta
				{color: ttrzRGB{0.212, 0.220, 0.231}, veinColor: ttrzRGB{0.375, 0.388, 0.405}, weight: 0.21, roughness: 0.19, veinAmt: 0.36}, // charcoal marble
				{color: ttrzRGB{0.957, 0.937, 0.902}, veinColor: ttrzRGB{0.845, 0.818, 0.768}, weight: 0.18, roughness: 0.18, veinAmt: 0.28}, // white marble
				{color: ttrzRGB{0.639, 0.576, 0.494}, veinColor: ttrzRGB{0.765, 0.708, 0.630}, weight: 0.14, roughness: 0.22, veinAmt: 0.25}, // warm taupe
			},
			tiers: []ttrzTierSpec{
				{baseCount: 52, minRadius: 0.032, maxRadius: 0.056, minSides: 4, maxSides: 7, minAspect: 0.56, maxAspect: 0.92, clearance: 0.94, maxRetries: 26},
				{baseCount: 120, minRadius: 0.015, maxRadius: 0.029, minSides: 3, maxSides: 6, minAspect: 0.52, maxAspect: 0.90, clearance: 0.88, maxRetries: 18},
				{baseCount: 225, minRadius: 0.006, maxRadius: 0.013, minSides: 3, maxSides: 5, minAspect: 0.52, maxAspect: 0.94, clearance: 0.80, maxRetries: 12},
			},
		}
	}
}

type ttrzRNG struct {
	state uint64
}

func ttrzNewRNG(seed int64) *ttrzRNG {
	s := uint64(seed) ^ 0x9e3779b97f4a7c15
	if s == 0 {
		s = 0x517cc1b727220a95
	}
	return &ttrzRNG{state: s}
}

func (r *ttrzRNG) NextU64() uint64 {
	r.state += 0x9e3779b97f4a7c15
	z := r.state
	z = (z ^ (z >> 30)) * 0xbf58476d1ce4e5b9
	z = (z ^ (z >> 27)) * 0x94d049bb133111eb
	return z ^ (z >> 31)
}

func (r *ttrzRNG) Float64() float64 {
	return float64(r.NextU64()>>11) * (1.0 / (1 << 53))
}

func (r *ttrzRNG) RangeF(lo, hi float64) float64 {
	return lo + (hi-lo)*r.Float64()
}

func (r *ttrzRNG) intRange(lo, hi int) int {
	if hi <= lo {
		return lo
	}
	return lo + int(r.NextU64()%uint64(hi-lo+1))
}

func ttrzGenerateChips(p *ttrzParams) {
	rng := ttrzNewRNG(p.seed*1315423911 + int64(len(p.style))*2654435761 + int64(p.grid)*97)

	// Scale chip radius inversely with sqrt(density) slightly at high density only?
	// No: keep chipScale strictly controlling chip size and density strictly controlling count.
	for tierIdx, spec := range p.preset.tiers {
		targetCount := int(math.Round(float64(spec.baseCount) * p.density))
		if targetCount < 1 {
			targetCount = 1
		}
		for i := 0; i < targetCount; i++ {
			rBase := rng.RangeF(spec.minRadius, spec.maxRadius) * p.chipScale
			// Clamp radius to stay safely under half the torus period for exact wraparound.
			if rBase > 0.22 {
				rBase = 0.22
			}
			placed := false
			for attempt := 0; attempt < spec.maxRetries; attempt++ {
				cx := rng.Float64()
				cy := rng.Float64()

				// Keep chip centers away from brass divider strips in brass style.
				if p.preset.hasBrassGrid {
					if ttrzBrassStripDist(cx, cy, p.grid) < p.stripHalfUV+rBase*0.35 {
						continue
					}
				}

				if !ttrzCheckClearance(p, cx, cy, rBase, spec.clearance) {
					continue
				}

				chip := ttrzBuildChip(rng, p.preset.swatches, cx, cy, rBase, spec, tierIdx)
				idx := len(p.chips)
				p.chips = append(p.chips, chip)
				ttrzInsertChipBuckets(p, idx, chip)
				placed = true
				break
			}
			_ = placed
		}
	}
}

func ttrzCheckClearance(p *ttrzParams, cx, cy, r, clearance float64) bool {
	// Check neighboring buckets covering the candidate's search radius.
	searchR := r*clearance + 0.10
	bx0 := int(math.Floor((cx - searchR) * float64(ttrzGridRes)))
	bx1 := int(math.Floor((cx + searchR) * float64(ttrzGridRes)))
	by0 := int(math.Floor((cy - searchR) * float64(ttrzGridRes)))
	by1 := int(math.Floor((cy + searchR) * float64(ttrzGridRes)))

	if bx1-bx0 >= ttrzGridRes {
		bx0, bx1 = 0, ttrzGridRes-1
	}
	if by1-by0 >= ttrzGridRes {
		by0, by1 = 0, ttrzGridRes-1
	}

	for by := by0; by <= by1; by++ {
		wy := ttrzMod(by, ttrzGridRes)
		for bx := bx0; bx <= bx1; bx++ {
			wx := ttrzMod(bx, ttrzGridRes)
			for _, idx := range p.buckets[wy*ttrzGridRes+wx] {
				other := p.chips[idx]
				dx := ttrzWrapSigned(cx - other.cx)
				dy := ttrzWrapSigned(cy - other.cy)
				minDist := (r + other.maxR) * clearance
				if dx*dx+dy*dy < minDist*minDist {
					return false
				}
			}
		}
	}
	return true
}

func ttrzInsertChipBuckets(p *ttrzParams, idx int, chip ttrzChip) {
	pad := chip.maxR + p.aaWidth*2.0
	bx0 := int(math.Floor((chip.cx - pad) * float64(ttrzGridRes)))
	bx1 := int(math.Floor((chip.cx + pad) * float64(ttrzGridRes)))
	by0 := int(math.Floor((chip.cy - pad) * float64(ttrzGridRes)))
	by1 := int(math.Floor((chip.cy + pad) * float64(ttrzGridRes)))

	if bx1-bx0 >= ttrzGridRes {
		bx0, bx1 = 0, ttrzGridRes-1
	}
	if by1-by0 >= ttrzGridRes {
		by0, by1 = 0, ttrzGridRes-1
	}

	for by := by0; by <= by1; by++ {
		wy := ttrzMod(by, ttrzGridRes)
		for bx := bx0; bx <= bx1; bx++ {
			wx := ttrzMod(bx, ttrzGridRes)
			bIdx := wy*ttrzGridRes + wx
			p.buckets[bIdx] = append(p.buckets[bIdx], idx)
		}
	}
}

func ttrzBuildChip(rng *ttrzRNG, swatches []ttrzSwatch, cx, cy, rBase float64, spec ttrzTierSpec, tier int) ttrzChip {
	sides := rng.intRange(spec.minSides, spec.maxSides)
	if sides < 3 {
		sides = 3
	}
	if sides > ttrzMaxPolySides {
		sides = ttrzMaxPolySides
	}

	rot := rng.Float64() * 2.0 * math.Pi
	aspect := rng.RangeF(spec.minAspect, spec.maxAspect)
	cosR, sinR := math.Cos(rot), math.Sin(rot)

	// Build a strictly convex angular polygon with irregular edge lengths.
	var vx, vy [ttrzMaxPolySides]float64
	step := (2.0 * math.Pi) / float64(sides)
	var angles [ttrzMaxPolySides]float64
	for i := 0; i < sides; i++ {
		jitter := (rng.Float64() - 0.5) * step * 0.42
		angles[i] = float64(i)*step + jitter
	}
	// Radii stay in [0.76, 1.0] so the polygon stays convex and crisp-edged.
	maxR := 0.0
	for i := 0; i < sides; i++ {
		rad := rBase * rng.RangeF(0.76, 1.0)
		lx := math.Cos(angles[i]) * rad
		ly := math.Sin(angles[i]) * rad * aspect
		rx := lx*cosR - ly*sinR
		ry := lx*sinR + ly*cosR
		vx[i] = rx
		vy[i] = ry
		d := math.Hypot(rx, ry)
		if d > maxR {
			maxR = d
		}
	}

	// Ensure every vertex preserves CCW convexity; nudge inward/outward if needed.
	for pass := 0; pass < 2; pass++ {
		for i := 0; i < sides; i++ {
			prev := (i + sides - 1) % sides
			next := (i + 1) % sides
			e1x, e1y := vx[i]-vx[prev], vy[i]-vy[prev]
			e2x, e2y := vx[next]-vx[i], vy[next]-vy[i]
			if e1x*e2y-e1y*e2x <= 1e-10 {
				// Push vertex outward slightly past the chord midpoint to restore convexity.
				mx := 0.5 * (vx[prev] + vx[next])
				my := 0.5 * (vy[prev] + vy[next])
				vx[i] = mx * 1.18
				vy[i] = my * 1.18
				if d := math.Hypot(vx[i], vy[i]); d > maxR {
					maxR = d
				}
			}
		}
	}

	var chip ttrzChip
	chip.cx = cx
	chip.cy = cy
	chip.maxR = maxR
	chip.maxR2 = maxR * maxR
	chip.sides = sides
	chip.tier = tier

	for i := 0; i < sides; i++ {
		j := (i + 1) % sides
		ex := vx[j] - vx[i]
		ey := vy[j] - vy[i]
		elen := math.Hypot(ex, ey)
		if elen < 1e-9 {
			elen = 1e-9
		}
		// Outward unit normal for CCW edge (ex, ey) is (ey, -ex) / elen.
		nx := ey / elen
		ny := -ex / elen
		chip.nx[i] = nx
		chip.ny[i] = ny
		chip.edgeD[i] = nx*vx[i] + ny*vy[i]
	}

	sw := ttrzPickSwatch(rng, swatches)
	// Per-chip natural mineral tone variation.
	tone := rng.RangeF(0.90, 1.10)
	warmShift := rng.RangeF(-0.025, 0.025)
	chip.color = ttrzClampRGB(ttrzRGB{
		sw.color[0]*tone + warmShift,
		sw.color[1] * tone,
		sw.color[2]*tone - warmShift*0.7,
	})
	chip.veinColor = ttrzClampRGB(ttrzScaleRGB(sw.veinColor, rng.RangeF(0.93, 1.07)))
	chip.veinAmt = sw.veinAmt * rng.RangeF(0.65, 1.25)
	chip.veinFreq = rng.RangeF(65.0, 140.0) / math.Max(ttrzScaleForVein(rBase), 0.02) * 0.035
	vAng := rng.Float64() * 2.0 * math.Pi
	chip.veinCos = math.Cos(vAng)
	chip.veinSin = math.Sin(vAng)
	chip.veinPhase = rng.Float64() * 2.0 * math.Pi
	chip.roughness = ttrzClamp01(sw.roughness + rng.RangeF(-0.03, 0.03))
	chip.heightOff = rng.RangeF(-0.02, 0.02)
	chip.metallic = sw.metallic

	return chip
}

func ttrzScaleForVein(rBase float64) float64 {
	if rBase < 0.015 {
		return 0.015
	}
	return rBase
}

func ttrzPickSwatch(rng *ttrzRNG, swatches []ttrzSwatch) ttrzSwatch {
	total := 0.0
	for _, sw := range swatches {
		total += sw.weight
	}
	pick := rng.Float64() * total
	acc := 0.0
	for _, sw := range swatches {
		acc += sw.weight
		if pick <= acc {
			return sw
		}
	}
	return swatches[len(swatches)-1]
}

func ttrzRender(p *ttrzParams, wantA, wantH, wantR, wantM bool) (TexTerrazzoMaps, TexTerrazzoReport) {
	rect := image.Rect(0, 0, p.width, p.height)
	var maps TexTerrazzoMaps
	if wantA {
		maps.Albedo = image.NewNRGBA(rect)
	}
	if wantH {
		maps.Height = image.NewNRGBA(rect)
	}
	if wantR {
		maps.Roughness = image.NewNRGBA(rect)
	}
	if wantM {
		maps.Mask = image.NewNRGBA(rect)
	}

	invW := 1.0 / float64(p.width)
	invH := 1.0 / float64(p.height)

	var chipSum, lumaSum float64
	for y := 0; y < p.height; y++ {
		v := float64(y) * invH
		rowOff := y * p.width * 4
		for x := 0; x < p.width; x++ {
			u := float64(x) * invW
			s := ttrzEval(p, u, v)
			o := rowOff + x*4

			if wantA {
				maps.Albedo.Pix[o+0] = ttrzQuantizeU8(s.albedo[0])
				maps.Albedo.Pix[o+1] = ttrzQuantizeU8(s.albedo[1])
				maps.Albedo.Pix[o+2] = ttrzQuantizeU8(s.albedo[2])
				maps.Albedo.Pix[o+3] = 255
			}
			if wantH {
				hv := ttrzQuantizeU8(s.height)
				maps.Height.Pix[o+0] = hv
				maps.Height.Pix[o+1] = hv
				maps.Height.Pix[o+2] = hv
				maps.Height.Pix[o+3] = 255
			}
			if wantR {
				rv := ttrzQuantizeU8(s.roughness)
				maps.Roughness.Pix[o+0] = rv
				maps.Roughness.Pix[o+1] = rv
				maps.Roughness.Pix[o+2] = rv
				maps.Roughness.Pix[o+3] = 255
			}
			if wantM {
				mv := ttrzQuantizeU8(s.mask)
				maps.Mask.Pix[o+0] = mv
				maps.Mask.Pix[o+1] = mv
				maps.Mask.Pix[o+2] = mv
				maps.Mask.Pix[o+3] = 255
			}

			chipSum += s.mask

			var pr, pg, pb float64
			switch p.mode {
			case TexTerrazzoHeight:
				pr, pg, pb = s.height, s.height, s.height
			case TexTerrazzoRoughness:
				pr, pg, pb = s.roughness, s.roughness, s.roughness
			case TexTerrazzoMask:
				pr, pg, pb = s.mask, s.mask, s.mask
			default:
				pr, pg, pb = s.albedo[0], s.albedo[1], s.albedo[2]
			}
			lumaSum += 0.2126*ttrzClamp01(pr) + 0.7152*ttrzClamp01(pg) + 0.0722*ttrzClamp01(pb)
		}
	}

	primary := ttrzPickMode(maps, p.mode)
	hSeam, vSeam := ttrzSeamMAE(primary)
	totalPx := float64(p.width * p.height)

	report := TexTerrazzoReport{
		Width:         p.width,
		Height:        p.height,
		Style:         string(p.style),
		Mode:          string(p.mode),
		Density:       p.density,
		ChipScale:     p.chipScale,
		Grid:          p.grid,
		Seed:          p.seed,
		ChipCount:     len(p.chips),
		ChipFraction:  chipSum / totalPx,
		MeanLuminance: lumaSum / totalPx,
		HorizSeamMAE:  hSeam,
		VertSeamMAE:   vSeam,
		SeamMAE:       0.5 * (hSeam + vSeam),
	}
	return maps, report
}

func ttrzEval(p *ttrzParams, u, v float64) ttrzSample {
	u = ttrzWrap01(u)
	v = ttrzWrap01(v)

	// 1. Cement binder substrate: smooth polished mineral base with subtle micro-speckles and pores.
	trowel := ttrzFBMPeriodic(u, v, 4, 3, p.seed+101)
	sand := ttrzFBMPeriodic(u, v, 24, 2, p.seed+211)
	fineGrain := ttrzValueNoisePeriodic(u, v, 64, p.seed+317)
	poreNoise := ttrzValueNoisePeriodic(u, v, 48, p.seed+431)
	pore := ttrzSmoothstep(0.84, 0.96, poreNoise)

	binderTone := 1.0 + (trowel-0.5)*0.055 + (sand-0.5)*p.preset.binderSpeckle*1.4 + (fineGrain-0.5)*p.preset.binderSpeckle
	binderAlbedo := ttrzClampRGB(ttrzScaleRGB(p.binderColor, binderTone*(1.0-pore*0.09)))
	binderHeight := ttrzClamp01(0.50 + (trowel-0.5)*0.04 + (sand-0.5)*0.03 - pore*p.preset.binderPitting)
	binderRough := ttrzClamp01(p.preset.binderRoughness + (sand-0.5)*0.07 + (fineGrain-0.5)*0.04 + pore*0.18)

	albedo := binderAlbedo
	height := binderHeight
	roughness := binderRough
	mask := 0.0

	// 2. Evaluate angular stone chips in the local toroidal spatial bucket.
	bx := int(math.Floor(u * float64(ttrzGridRes)))
	by := int(math.Floor(v * float64(ttrzGridRes)))
	if bx >= ttrzGridRes {
		bx = ttrzGridRes - 1
	}
	if by >= ttrzGridRes {
		by = ttrzGridRes - 1
	}
	bucket := p.buckets[by*ttrzGridRes+bx]

	bestCov := 0.0
	bestIdx := -1
	bestSDF := 1e9
	bestDX, bestDY := 0.0, 0.0
	aa := p.aaWidth

	for _, idx := range bucket {
		c := &p.chips[idx]
		dx := ttrzWrapSigned(u - c.cx)
		dy := ttrzWrapSigned(v - c.cy)
		rPad := c.maxR + aa*1.5
		if dx*dx+dy*dy > rPad*rPad {
			continue
		}
		sdf := ttrzPolySDF(dx, dy, c)
		if sdf > aa {
			continue
		}
		cov := 1.0 - ttrzSmoothstep(-aa, aa, sdf)
		if cov > bestCov {
			bestCov = cov
			bestIdx = idx
			bestSDF = sdf
			bestDX = dx
			bestDY = dy
			if cov >= 0.9999 {
				break
			}
		}
	}

	if bestIdx >= 0 && bestCov > 0 {
		c := &p.chips[bestIdx]
		// Subtle marble veining and mineral texture inside the stone chip.
		rx := bestDX*c.veinCos - bestDY*c.veinSin
		ry := bestDX*c.veinSin + bestDY*c.veinCos
		warp := (ttrzFBMPeriodic(u, v, 12, 2, p.seed+613) - 0.5) * 0.04
		veinWave := math.Sin((rx+warp)*c.veinFreq+c.veinPhase+ry*14.0)*0.5 + 0.5
		veinLine := math.Pow(1.0-math.Abs(veinWave*2.0-1.0), 3.0) * c.veinAmt
		chipGrain := (fineGrain - 0.5) * 0.04

		chipAlbedo := ttrzLerpRGB(c.color, c.veinColor, ttrzClamp01(veinLine))
		if c.metallic {
			// Subtle directional mineral glint on gold/silver shards.
			glint := 0.92 + 0.16*math.Sin((rx+ry)*42.0+c.veinPhase)
			chipAlbedo = ttrzScaleRGB(chipAlbedo, glint)
		} else {
			chipAlbedo = ttrzScaleRGB(chipAlbedo, 1.0+chipGrain)
		}

		// Slight contact darkening right at the chip-cement seam.
		edgeInset := ttrzClamp01(-bestSDF / (aa*4.0 + 0.0025))
		seamAO := 0.93 + 0.07*edgeInset
		chipAlbedo = ttrzClampRGB(ttrzScaleRGB(chipAlbedo, seamAO))

		// Polished stone chips sit flat and slightly proud of micro-pitted cement binder.
		chipHeight := ttrzClamp01(0.56 + c.heightOff + 0.025*edgeInset + (sand-0.5)*0.01)
		chipRough := ttrzClamp01(c.roughness + (1.0-edgeInset)*0.04 + (fineGrain-0.5)*0.02)

		albedo = ttrzLerpRGB(albedo, chipAlbedo, bestCov)
		height = ttrzLerp(height, chipHeight, bestCov)
		roughness = ttrzLerp(roughness, chipRough, bestCov)
		mask = bestCov
	}

	// 3. Art-deco / museum metallic brass divider strips for the brass style.
	if p.preset.hasBrassGrid {
		dU, dV := ttrzBrassAxisDist(u, v, p.grid)
		dist := math.Min(dU, dV)
		stripMask := 1.0 - ttrzSmoothstep(p.stripHalfUV-aa, p.stripHalfUV+aa, dist)
		// Subtle micro-groove right beside the brass strip.
		groove := (1.0 - ttrzSmoothstep(p.stripHalfUV, p.stripHalfUV+aa*3.5+0.002, dist)) * (1.0 - stripMask)
		if groove > 0 {
			albedo = ttrzScaleRGB(albedo, 1.0-groove*0.14)
			height = ttrzClamp01(height - groove*0.10)
			roughness = ttrzClamp01(roughness + groove*0.12)
		}
		if stripMask > 0 {
			// Directional brushed sheen along whichever strip axis is closer.
			along := u
			if dU < dV {
				along = v
			}
			brush := ttrzValueNoisePeriodic(along, 0.5, 48, p.seed+821)
			centerProfile := 1.0 - ttrzClamp01(dist/math.Max(p.stripHalfUV, 1e-6))
			brassTone := 0.88 + 0.22*centerProfile + (brush-0.5)*0.12
			brassCol := ttrzClampRGB(ttrzScaleRGB(p.preset.brassColor, brassTone))
			brassH := ttrzClamp01(0.68 + 0.07*centerProfile + (brush-0.5)*0.02)
			brassR := ttrzClamp01(0.18 + (1.0-centerProfile)*0.06 + (brush-0.5)*0.04)

			albedo = ttrzLerpRGB(albedo, brassCol, stripMask)
			height = ttrzLerp(height, brassH, stripMask)
			roughness = ttrzLerp(roughness, brassR, stripMask)
			// Mask represents stone chips vs binder/frame; brass dividers are excluded from chip mask.
			mask *= 1.0 - stripMask
		}
	}

	return ttrzSample{
		albedo:    albedo,
		height:    height,
		roughness: roughness,
		mask:      mask,
	}
}

func ttrzPolySDF(dx, dy float64, c *ttrzChip) float64 {
	maxD := -1e9
	for i := 0; i < c.sides; i++ {
		d := c.nx[i]*dx + c.ny[i]*dy - c.edgeD[i]
		if d > maxD {
			maxD = d
		}
	}
	return maxD
}

func ttrzBrassAxisDist(u, v float64, grid int) (float64, float64) {
	gf := float64(grid)
	fu := ttrzWrap01(u*gf) - 0.5
	fv := ttrzWrap01(v*gf) - 0.5
	return math.Abs(fu) / gf, math.Abs(fv) / gf
}

func ttrzBrassStripDist(u, v float64, grid int) float64 {
	du, dv := ttrzBrassAxisDist(u, v, grid)
	if du < dv {
		return du
	}
	return dv
}

// Strictly periodic 2D value noise and FBM on the unit torus [0, 1)^2.

func ttrzHash01(ix, iy int, seed int64) float64 {
	h := uint64(ix)*0x9e3779b185ebca87 ^ uint64(iy)*0xc2b2ae3d27d4eb4f ^ uint64(seed)*0x165667b19e3779f9
	h ^= h >> 33
	h *= 0xff51afd7ed558ccd
	h ^= h >> 33
	h *= 0xc4ceb9fe1a85ec53
	h ^= h >> 33
	return float64(h>>11) * (1.0 / (1 << 53))
}

func ttrzValueNoisePeriodic(u, v float64, period int, seed int64) float64 {
	if period < 1 {
		period = 1
	}
	pf := float64(period)
	x := ttrzWrap01(u) * pf
	y := ttrzWrap01(v) * pf
	x0 := int(math.Floor(x))
	y0 := int(math.Floor(y))
	fx := x - float64(x0)
	fy := y - float64(y0)

	sx := fx * fx * (3.0 - 2.0*fx)
	sy := fy * fy * (3.0 - 2.0*fy)

	ix0 := ttrzMod(x0, period)
	ix1 := ttrzMod(x0+1, period)
	iy0 := ttrzMod(y0, period)
	iy1 := ttrzMod(y0+1, period)

	v00 := ttrzHash01(ix0, iy0, seed)
	v10 := ttrzHash01(ix1, iy0, seed)
	v01 := ttrzHash01(ix0, iy1, seed)
	v11 := ttrzHash01(ix1, iy1, seed)

	return ttrzLerp(ttrzLerp(v00, v10, sx), ttrzLerp(v01, v11, sx), sy)
}

func ttrzFBMPeriodic(u, v float64, basePeriod, octaves int, seed int64) float64 {
	if basePeriod < 1 {
		basePeriod = 1
	}
	var sum, norm float64
	amp := 0.5
	period := basePeriod
	for i := 0; i < octaves; i++ {
		sum += amp * ttrzValueNoisePeriodic(u, v, period, seed+int64(i)*7919)
		norm += amp
		amp *= 0.5
		period *= 2
	}
	if norm == 0 {
		return 0.5
	}
	return sum / norm
}

func ttrzParseHexColor(s string) (ttrzRGB, error) {
	raw := strings.TrimPrefix(strings.TrimSpace(s), "#")
	if len(raw) == 3 {
		raw = string([]byte{raw[0], raw[0], raw[1], raw[1], raw[2], raw[2]})
	}
	if len(raw) != 6 {
		return ttrzRGB{}, fmt.Errorf("invalid hex color %q (want #RRGGBB)", s)
	}
	v, err := strconv.ParseUint(raw, 16, 32)
	if err != nil {
		return ttrzRGB{}, fmt.Errorf("invalid hex color %q: %w", s, err)
	}
	return ttrzRGB{
		float64((v>>16)&0xff) / 255.0,
		float64((v>>8)&0xff) / 255.0,
		float64(v&0xff) / 255.0,
	}, nil
}

func ttrzSeamMAE(img *image.NRGBA) (float64, float64) {
	w := img.Bounds().Dx()
	h := img.Bounds().Dy()
	if w < 2 || h < 2 {
		return 0, 0
	}
	var hSum float64
	for y := 0; y < h; y++ {
		lOff := y * img.Stride
		rOff := lOff + (w-1)*4
		for c := 0; c < 3; c++ {
			hSum += math.Abs(float64(img.Pix[lOff+c]) - float64(img.Pix[rOff+c]))
		}
	}
	hMAE := hSum / (float64(h) * 3.0 * 255.0)

	var vSum float64
	botRow := (h - 1) * img.Stride
	for x := 0; x < w; x++ {
		tOff := x * 4
		bOff := botRow + x*4
		for c := 0; c < 3; c++ {
			vSum += math.Abs(float64(img.Pix[tOff+c]) - float64(img.Pix[bOff+c]))
		}
	}
	vMAE := vSum / (float64(w) * 3.0 * 255.0)
	return hMAE, vMAE
}

func ttrzCheckFloat(name string, v, lo, hi float64) error {
	if math.IsNaN(v) || math.IsInf(v, 0) || v < lo || v > hi {
		return fmt.Errorf("media: %s must be between %g and %g, got %v", name, lo, hi, v)
	}
	return nil
}

func ttrzMod(a, m int) int {
	r := a % m
	if r < 0 {
		r += m
	}
	return r
}

func ttrzWrap01(v float64) float64 {
	v = v - math.Floor(v)
	if v < 0 {
		v += 1.0
	}
	return v
}

func ttrzWrapSigned(v float64) float64 {
	return v - math.Floor(v+0.5)
}

func ttrzClamp01(v float64) float64 {
	if v < 0 {
		return 0
	}
	if v > 1 {
		return 1
	}
	return v
}

func ttrzClampRGB(c ttrzRGB) ttrzRGB {
	return ttrzRGB{ttrzClamp01(c[0]), ttrzClamp01(c[1]), ttrzClamp01(c[2])}
}

func ttrzLerp(a, b, t float64) float64 {
	return a + (b-a)*t
}

func ttrzLerpRGB(a, b ttrzRGB, t float64) ttrzRGB {
	return ttrzRGB{
		a[0] + (b[0]-a[0])*t,
		a[1] + (b[1]-a[1])*t,
		a[2] + (b[2]-a[2])*t,
	}
}

func ttrzScaleRGB(c ttrzRGB, s float64) ttrzRGB {
	return ttrzRGB{c[0] * s, c[1] * s, c[2] * s}
}

func ttrzSmoothstep(edge0, edge1, x float64) float64 {
	if edge1 <= edge0 {
		if x < edge0 {
			return 0
		}
		return 1
	}
	t := ttrzClamp01((x - edge0) / (edge1 - edge0))
	return t * t * (3.0 - 2.0*t)
}

func ttrzQuantizeU8(v float64) uint8 {
	return uint8(math.Round(ttrzClamp01(v) * 255.0))
}
