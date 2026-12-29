package scenevfx

import (
	"fmt"
	"math"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authorwinding"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore4"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scatter/scenescatter"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/uv/sceneuvpack"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/uv/sceneuvupright"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/sceneformat"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

// Supported procedural vintage train station and railway platform prop presets for BuildTrainstation.
const (
	TrainstationTypeDepartureBoard   = "departure-board"
	TrainstationTypeTicketBooth      = "ticket-booth"
	TrainstationTypeStationClock     = "station-clock"
	TrainstationTypePlatformBench    = "platform-bench"
	TrainstationTypeLuggageTrolley   = "luggage-trolley"
	TrainstationTypeCanopyBay        = "canopy-bay"
	TrainstationTypeSignalSemaphore  = "signal-semaphore"
	TrainstationTypeStationConcourse = "station-concourse"
)

// Supported vintage train station architectural and material styles for BuildTrainstation.
const (
	TrainstationStyleGrandCentral  = "grand-central"
	TrainstationStyleVictorianIron = "victorian-iron"
	TrainstationStyleNordicTimber  = "nordic-timber"
	TrainstationStyleMetroDeco     = "metro-deco"
)

// Default parameters for procedural vintage train station prop generation.
const (
	DefaultTrainstationType  = TrainstationTypeDepartureBoard
	DefaultTrainstationStyle = TrainstationStyleGrandCentral
	DefaultTrainstationSeed  = int64(1)
)

// TrainstationTypes returns all 8 supported vintage train station preset names in canonical order.
func TrainstationTypes() []string {
	return []string{
		TrainstationTypeDepartureBoard,
		TrainstationTypeTicketBooth,
		TrainstationTypeStationClock,
		TrainstationTypePlatformBench,
		TrainstationTypeLuggageTrolley,
		TrainstationTypeCanopyBay,
		TrainstationTypeSignalSemaphore,
		TrainstationTypeStationConcourse,
	}
}

// TrainstationStyles returns all 4 supported vintage train station style names in canonical order.
func TrainstationStyles() []string {
	return []string{
		TrainstationStyleGrandCentral,
		TrainstationStyleVictorianIron,
		TrainstationStyleNordicTimber,
		TrainstationStyleMetroDeco,
	}
}

// TrainstationOptions configures procedural vintage train station, departure board, ticket booth,
// and railway platform prop generation. Generated assets rest flush on Y = 0 with deterministic
// geometry, UVs, outward unit normals, tangents, and multi-material PBR slots.
type TrainstationOptions struct {
	Type   string  `json:"type,omitempty"`
	Style  string  `json:"style,omitempty"`
	Width  float64 `json:"width,omitempty"`
	Depth  float64 `json:"depth,omitempty"`
	Height float64 `json:"height,omitempty"`
	Seed   int64   `json:"seed,omitempty"`
}

// TrainstationReport summarizes a generated procedural train station or platform prop asset.
type TrainstationReport struct {
	Type        string         `json:"type"`
	Style       string         `json:"style"`
	Width       float64        `json:"width"`
	Depth       float64        `json:"depth"`
	Height      float64        `json:"height"`
	Seed        int64          `json:"seed"`
	Vertices    int            `json:"vertices"`
	Triangles   int            `json:"triangles"`
	Materials   []string       `json:"materials"`
	Bounds      scenecore4.Box `json:"bounds"`
	HasUVs      bool           `json:"hasUVs"`
	HasTangents bool           `json:"hasTangents"`
	HasEmissive bool           `json:"hasEmissive"`
}

type trnsMatDef struct {
	color       math3d.Vec4
	roughness   float32
	metallic    float32
	emissive    math3d.Vec3
	alphaMode   render3d.AlphaMode
	doubleSided bool
}

type trnsPalette struct {
	castIron         trnsMatDef
	brushedBrass     trnsMatDef
	oakWood          trnsMatDef
	trimWood         trnsMatDef
	limestoneMasonry trnsMatDef
	graniteCurb      trnsMatDef
	splitflapBlack   trnsMatDef
	amberGlow        trnsMatDef
	clockFaceGlow    trnsMatDef
	frostedGlass     trnsMatDef
	leatherBrown     trnsMatDef
	leatherCrimson   trnsMatDef
	signalRed        trnsMatDef
	signalWhite      trnsMatDef
	signalGreenGlow  trnsMatDef

	skyZenith  string
	skyHorizon string
	skyGround  string
	ambientHex string
	fogHex     string
	keyHex     string
	rimHex     string
	pointHex   string
	ambInt     float32
	iblInt     float32
	keyInt     float32
	rimInt     float32
	pointInt   float32
	fogDensity float32
	exposure   float32
}

type trnsDefaults struct {
	Width  float64 `json:"-" yaml:"-" xml:"-"`
	Depth  float64 `json:"-" yaml:"-" xml:"-"`
	Height float64 `json:"-" yaml:"-" xml:"-"`
}

func trnsDefaultDims(preset string) (trnsDefaults, bool) {
	switch preset {
	case TrainstationTypeDepartureBoard:
		return trnsDefaults{Width: 3.40, Depth: 0.72, Height: 3.25}, true
	case TrainstationTypeTicketBooth:
		return trnsDefaults{Width: 2.35, Depth: 1.75, Height: 3.15}, true
	case TrainstationTypeStationClock:
		return trnsDefaults{Width: 1.18, Depth: 0.76, Height: 3.65}, true
	case TrainstationTypePlatformBench:
		return trnsDefaults{Width: 2.25, Depth: 0.96, Height: 1.02}, true
	case TrainstationTypeLuggageTrolley:
		return trnsDefaults{Width: 1.38, Depth: 0.74, Height: 1.88}, true
	case TrainstationTypeCanopyBay:
		return trnsDefaults{Width: 5.40, Depth: 3.60, Height: 4.35}, true
	case TrainstationTypeSignalSemaphore:
		return trnsDefaults{Width: 1.65, Depth: 0.88, Height: 5.20}, true
	case TrainstationTypeStationConcourse:
		return trnsDefaults{Width: 8.80, Depth: 6.20, Height: 4.90}, true
	default:
		return trnsDefaults{}, false
	}
}

func trnsResolvePalette(style string) (trnsPalette, bool) {
	switch style {
	case TrainstationStyleGrandCentral:
		return trnsPalette{
			castIron:         trnsMatDef{color: math3d.Vec4{X: 0.16, Y: 0.15, Z: 0.14, W: 1}, roughness: 0.48, metallic: 0.86},
			brushedBrass:     trnsMatDef{color: math3d.Vec4{X: 0.86, Y: 0.69, Z: 0.30, W: 1}, roughness: 0.24, metallic: 0.93},
			oakWood:          trnsMatDef{color: math3d.Vec4{X: 0.44, Y: 0.27, Z: 0.13, W: 1}, roughness: 0.56, metallic: 0.02},
			trimWood:         trnsMatDef{color: math3d.Vec4{X: 0.26, Y: 0.15, Z: 0.08, W: 1}, roughness: 0.50, metallic: 0.02},
			limestoneMasonry: trnsMatDef{color: math3d.Vec4{X: 0.82, Y: 0.77, Z: 0.68, W: 1}, roughness: 0.76, metallic: 0.01},
			graniteCurb:      trnsMatDef{color: math3d.Vec4{X: 0.52, Y: 0.50, Z: 0.47, W: 1}, roughness: 0.72, metallic: 0.02},
			splitflapBlack:   trnsMatDef{color: math3d.Vec4{X: 0.08, Y: 0.08, Z: 0.09, W: 1}, roughness: 0.82, metallic: 0.06},
			amberGlow:        trnsMatDef{color: math3d.Vec4{X: 1.00, Y: 0.74, Z: 0.26, W: 1}, roughness: 0.18, metallic: 0.02, emissive: math3d.Vec3{X: 3.40, Y: 2.05, Z: 0.45}},
			clockFaceGlow:    trnsMatDef{color: math3d.Vec4{X: 0.98, Y: 0.92, Z: 0.76, W: 1}, roughness: 0.24, metallic: 0.01, emissive: math3d.Vec3{X: 1.85, Y: 1.55, Z: 0.98}},
			frostedGlass:     trnsMatDef{color: math3d.Vec4{X: 0.84, Y: 0.90, Z: 0.88, W: 0.36}, roughness: 0.18, metallic: 0.04, alphaMode: render3d.AlphaBlend, doubleSided: true},
			leatherBrown:     trnsMatDef{color: math3d.Vec4{X: 0.42, Y: 0.22, Z: 0.11, W: 1}, roughness: 0.52, metallic: 0.03},
			leatherCrimson:   trnsMatDef{color: math3d.Vec4{X: 0.48, Y: 0.11, Z: 0.12, W: 1}, roughness: 0.50, metallic: 0.03},
			signalRed:        trnsMatDef{color: math3d.Vec4{X: 0.74, Y: 0.13, Z: 0.11, W: 1}, roughness: 0.38, metallic: 0.08},
			signalWhite:      trnsMatDef{color: math3d.Vec4{X: 0.93, Y: 0.91, Z: 0.85, W: 1}, roughness: 0.42, metallic: 0.03},
			signalGreenGlow:  trnsMatDef{color: math3d.Vec4{X: 0.20, Y: 0.92, Z: 0.46, W: 1}, roughness: 0.16, metallic: 0.02, emissive: math3d.Vec3{X: 0.35, Y: 2.60, Z: 0.95}},

			skyZenith:  "#3b4d63",
			skyHorizon: "#c4ad8d",
			skyGround:  "#332c25",
			ambientHex: "#d6c2a5",
			fogHex:     "#8c7b67",
			keyHex:     "#ffeed4",
			rimHex:     "#9bb7d6",
			pointHex:   "#ffb85c",
			ambInt:     0.58,
			iblInt:     0.72,
			keyInt:     2.25,
			rimInt:     0.80,
			pointInt:   2.50,
			fogDensity: 0.009,
			exposure:   1.04,
		}, true

	case TrainstationStyleVictorianIron:
		return trnsPalette{
			castIron:         trnsMatDef{color: math3d.Vec4{X: 0.11, Y: 0.19, Z: 0.15, W: 1}, roughness: 0.46, metallic: 0.84},
			brushedBrass:     trnsMatDef{color: math3d.Vec4{X: 0.78, Y: 0.60, Z: 0.25, W: 1}, roughness: 0.30, metallic: 0.90},
			oakWood:          trnsMatDef{color: math3d.Vec4{X: 0.32, Y: 0.17, Z: 0.09, W: 1}, roughness: 0.54, metallic: 0.02},
			trimWood:         trnsMatDef{color: math3d.Vec4{X: 0.20, Y: 0.10, Z: 0.06, W: 1}, roughness: 0.48, metallic: 0.02},
			limestoneMasonry: trnsMatDef{color: math3d.Vec4{X: 0.62, Y: 0.60, Z: 0.57, W: 1}, roughness: 0.82, metallic: 0.01},
			graniteCurb:      trnsMatDef{color: math3d.Vec4{X: 0.38, Y: 0.38, Z: 0.39, W: 1}, roughness: 0.78, metallic: 0.02},
			splitflapBlack:   trnsMatDef{color: math3d.Vec4{X: 0.07, Y: 0.08, Z: 0.08, W: 1}, roughness: 0.84, metallic: 0.05},
			amberGlow:        trnsMatDef{color: math3d.Vec4{X: 1.00, Y: 0.66, Z: 0.20, W: 1}, roughness: 0.20, metallic: 0.02, emissive: math3d.Vec3{X: 3.80, Y: 1.90, Z: 0.32}},
			clockFaceGlow:    trnsMatDef{color: math3d.Vec4{X: 0.96, Y: 0.88, Z: 0.68, W: 1}, roughness: 0.26, metallic: 0.01, emissive: math3d.Vec3{X: 2.05, Y: 1.50, Z: 0.72}},
			frostedGlass:     trnsMatDef{color: math3d.Vec4{X: 0.76, Y: 0.84, Z: 0.80, W: 0.40}, roughness: 0.22, metallic: 0.04, alphaMode: render3d.AlphaBlend, doubleSided: true},
			leatherBrown:     trnsMatDef{color: math3d.Vec4{X: 0.34, Y: 0.16, Z: 0.08, W: 1}, roughness: 0.50, metallic: 0.03},
			leatherCrimson:   trnsMatDef{color: math3d.Vec4{X: 0.42, Y: 0.09, Z: 0.11, W: 1}, roughness: 0.48, metallic: 0.03},
			signalRed:        trnsMatDef{color: math3d.Vec4{X: 0.68, Y: 0.11, Z: 0.10, W: 1}, roughness: 0.36, metallic: 0.08},
			signalWhite:      trnsMatDef{color: math3d.Vec4{X: 0.88, Y: 0.86, Z: 0.80, W: 1}, roughness: 0.46, metallic: 0.02},
			signalGreenGlow:  trnsMatDef{color: math3d.Vec4{X: 0.16, Y: 0.88, Z: 0.42, W: 1}, roughness: 0.18, metallic: 0.02, emissive: math3d.Vec3{X: 0.25, Y: 2.45, Z: 0.80}},

			skyZenith:  "#2f3a44",
			skyHorizon: "#8e9699",
			skyGround:  "#252829",
			ambientHex: "#aeb8bd",
			fogHex:     "#778186",
			keyHex:     "#e8eef2",
			rimHex:     "#ffb970",
			pointHex:   "#ffa340",
			ambInt:     0.50,
			iblInt:     0.62,
			keyInt:     1.85,
			rimInt:     0.92,
			pointInt:   2.90,
			fogDensity: 0.015,
			exposure:   1.02,
		}, true

	case TrainstationStyleNordicTimber:
		return trnsPalette{
			castIron:         trnsMatDef{color: math3d.Vec4{X: 0.21, Y: 0.25, Z: 0.30, W: 1}, roughness: 0.52, metallic: 0.78},
			brushedBrass:     trnsMatDef{color: math3d.Vec4{X: 0.83, Y: 0.72, Z: 0.44, W: 1}, roughness: 0.32, metallic: 0.86},
			oakWood:          trnsMatDef{color: math3d.Vec4{X: 0.72, Y: 0.55, Z: 0.34, W: 1}, roughness: 0.62, metallic: 0.01},
			trimWood:         trnsMatDef{color: math3d.Vec4{X: 0.52, Y: 0.38, Z: 0.22, W: 1}, roughness: 0.58, metallic: 0.01},
			limestoneMasonry: trnsMatDef{color: math3d.Vec4{X: 0.84, Y: 0.84, Z: 0.82, W: 1}, roughness: 0.74, metallic: 0.01},
			graniteCurb:      trnsMatDef{color: math3d.Vec4{X: 0.56, Y: 0.58, Z: 0.60, W: 1}, roughness: 0.70, metallic: 0.02},
			splitflapBlack:   trnsMatDef{color: math3d.Vec4{X: 0.11, Y: 0.12, Z: 0.14, W: 1}, roughness: 0.80, metallic: 0.05},
			amberGlow:        trnsMatDef{color: math3d.Vec4{X: 1.00, Y: 0.82, Z: 0.42, W: 1}, roughness: 0.18, metallic: 0.02, emissive: math3d.Vec3{X: 3.00, Y: 2.15, Z: 0.78}},
			clockFaceGlow:    trnsMatDef{color: math3d.Vec4{X: 0.98, Y: 0.96, Z: 0.90, W: 1}, roughness: 0.22, metallic: 0.01, emissive: math3d.Vec3{X: 1.65, Y: 1.58, Z: 1.35}},
			frostedGlass:     trnsMatDef{color: math3d.Vec4{X: 0.86, Y: 0.93, Z: 0.97, W: 0.34}, roughness: 0.16, metallic: 0.04, alphaMode: render3d.AlphaBlend, doubleSided: true},
			leatherBrown:     trnsMatDef{color: math3d.Vec4{X: 0.56, Y: 0.34, Z: 0.18, W: 1}, roughness: 0.54, metallic: 0.02},
			leatherCrimson:   trnsMatDef{color: math3d.Vec4{X: 0.58, Y: 0.18, Z: 0.16, W: 1}, roughness: 0.54, metallic: 0.02},
			signalRed:        trnsMatDef{color: math3d.Vec4{X: 0.78, Y: 0.18, Z: 0.15, W: 1}, roughness: 0.40, metallic: 0.06},
			signalWhite:      trnsMatDef{color: math3d.Vec4{X: 0.95, Y: 0.95, Z: 0.93, W: 1}, roughness: 0.40, metallic: 0.02},
			signalGreenGlow:  trnsMatDef{color: math3d.Vec4{X: 0.24, Y: 0.94, Z: 0.56, W: 1}, roughness: 0.16, metallic: 0.02, emissive: math3d.Vec3{X: 0.42, Y: 2.50, Z: 1.15}},

			skyZenith:  "#5c82a8",
			skyHorizon: "#d6e2ec",
			skyGround:  "#596066",
			ambientHex: "#d5e0ea",
			fogHex:     "#c4d1dc",
			keyHex:     "#fff8ee",
			rimHex:     "#b5d1eb",
			pointHex:   "#ffd08a",
			ambInt:     0.64,
			iblInt:     0.78,
			keyInt:     2.30,
			rimInt:     0.85,
			pointInt:   2.10,
			fogDensity: 0.008,
			exposure:   1.06,
		}, true

	case TrainstationStyleMetroDeco:
		return trnsPalette{
			castIron:         trnsMatDef{color: math3d.Vec4{X: 0.12, Y: 0.18, Z: 0.22, W: 1}, roughness: 0.36, metallic: 0.88},
			brushedBrass:     trnsMatDef{color: math3d.Vec4{X: 0.92, Y: 0.78, Z: 0.42, W: 1}, roughness: 0.20, metallic: 0.95},
			oakWood:          trnsMatDef{color: math3d.Vec4{X: 0.28, Y: 0.16, Z: 0.11, W: 1}, roughness: 0.46, metallic: 0.03},
			trimWood:         trnsMatDef{color: math3d.Vec4{X: 0.18, Y: 0.11, Z: 0.09, W: 1}, roughness: 0.42, metallic: 0.03},
			limestoneMasonry: trnsMatDef{color: math3d.Vec4{X: 0.78, Y: 0.75, Z: 0.69, W: 1}, roughness: 0.58, metallic: 0.02},
			graniteCurb:      trnsMatDef{color: math3d.Vec4{X: 0.26, Y: 0.29, Z: 0.32, W: 1}, roughness: 0.56, metallic: 0.04},
			splitflapBlack:   trnsMatDef{color: math3d.Vec4{X: 0.06, Y: 0.07, Z: 0.09, W: 1}, roughness: 0.78, metallic: 0.08},
			amberGlow:        trnsMatDef{color: math3d.Vec4{X: 1.00, Y: 0.70, Z: 0.22, W: 1}, roughness: 0.14, metallic: 0.02, emissive: math3d.Vec3{X: 4.10, Y: 2.35, Z: 0.48}},
			clockFaceGlow:    trnsMatDef{color: math3d.Vec4{X: 1.00, Y: 0.90, Z: 0.66, W: 1}, roughness: 0.20, metallic: 0.01, emissive: math3d.Vec3{X: 2.40, Y: 1.85, Z: 0.92}},
			frostedGlass:     trnsMatDef{color: math3d.Vec4{X: 0.78, Y: 0.90, Z: 0.92, W: 0.34}, roughness: 0.14, metallic: 0.06, alphaMode: render3d.AlphaBlend, doubleSided: true},
			leatherBrown:     trnsMatDef{color: math3d.Vec4{X: 0.36, Y: 0.18, Z: 0.10, W: 1}, roughness: 0.46, metallic: 0.03},
			leatherCrimson:   trnsMatDef{color: math3d.Vec4{X: 0.54, Y: 0.10, Z: 0.16, W: 1}, roughness: 0.44, metallic: 0.03},
			signalRed:        trnsMatDef{color: math3d.Vec4{X: 0.80, Y: 0.14, Z: 0.16, W: 1}, roughness: 0.32, metallic: 0.10},
			signalWhite:      trnsMatDef{color: math3d.Vec4{X: 0.92, Y: 0.90, Z: 0.86, W: 1}, roughness: 0.36, metallic: 0.04},
			signalGreenGlow:  trnsMatDef{color: math3d.Vec4{X: 0.18, Y: 0.96, Z: 0.62, W: 1}, roughness: 0.14, metallic: 0.02, emissive: math3d.Vec3{X: 0.30, Y: 2.95, Z: 1.45}},

			skyZenith:  "#141c2c",
			skyHorizon: "#38475e",
			skyGround:  "#141820",
			ambientHex: "#62738c",
			fogHex:     "#232c3d",
			keyHex:     "#c2d6f0",
			rimHex:     "#ffbe6b",
			pointHex:   "#ffaa44",
			ambInt:     0.42,
			iblInt:     0.56,
			keyInt:     1.65,
			rimInt:     1.12,
			pointInt:   3.35,
			fogDensity: 0.016,
			exposure:   1.03,
		}, true

	default:
		return trnsPalette{}, false
	}
}

type trnsNormalized struct {
	preset  string
	style   string
	width   float64
	depth   float64
	height  float64
	defDims trnsDefaults
	seed    int64
	palette trnsPalette
}

func trnsNormalizeOptions(opts TrainstationOptions) (trnsNormalized, error) {
	preset := strings.ToLower(strings.TrimSpace(opts.Type))
	if preset == "" {
		preset = DefaultTrainstationType
	}
	defDims, ok := trnsDefaultDims(preset)
	if !ok {
		return trnsNormalized{}, fmt.Errorf("unknown trainstation type %q (supported: %s)", opts.Type, strings.Join(TrainstationTypes(), ", "))
	}

	style := strings.ToLower(strings.TrimSpace(opts.Style))
	if style == "" {
		style = DefaultTrainstationStyle
	}
	pal, ok := trnsResolvePalette(style)
	if !ok {
		return trnsNormalized{}, fmt.Errorf("unknown trainstation style %q (supported: %s)", opts.Style, strings.Join(TrainstationStyles(), ", "))
	}

	width := opts.Width
	if width < 0 || math.IsNaN(width) || math.IsInf(width, 0) {
		return trnsNormalized{}, fmt.Errorf("width must be > 0, got %v", opts.Width)
	}
	if width == 0 {
		width = defDims.Width
	}

	depth := opts.Depth
	if depth < 0 || math.IsNaN(depth) || math.IsInf(depth, 0) {
		return trnsNormalized{}, fmt.Errorf("depth must be > 0, got %v", opts.Depth)
	}
	if depth == 0 {
		depth = defDims.Depth
	}

	height := opts.Height
	if height < 0 || math.IsNaN(height) || math.IsInf(height, 0) {
		return trnsNormalized{}, fmt.Errorf("height must be > 0, got %v", opts.Height)
	}
	if height == 0 {
		height = defDims.Height
	}

	seed := opts.Seed
	if seed == 0 {
		seed = DefaultTrainstationSeed
	}

	return trnsNormalized{
		preset:  preset,
		style:   style,
		width:   width,
		depth:   depth,
		height:  height,
		defDims: defDims,
		seed:    seed,
		palette: pal,
	}, nil
}

// trnsRNG is a deterministic xorshift64* PRNG for repeatable procedural variation.
type trnsRNG struct {
	state uint64
}

func trnsNewRNG(seed int64) *trnsRNG {
	s := uint64(seed) ^ 0x9e3779b97f4a7c15
	if s == 0 {
		s = 0x517cc1b727220a95
	}
	return &trnsRNG{state: s}
}

func (r *trnsRNG) NextU64() uint64 {
	x := r.state
	x ^= x >> 12
	x ^= x << 25
	x ^= x >> 27
	r.state = x
	return x * 0x2545f4914f6cdd1d
}

func (r *trnsRNG) NextF() float64 {
	return float64(r.NextU64()>>11) / float64(uint64(1)<<53)
}

func (r *trnsRNG) RangeF(lo, hi float64) float64 {
	return lo + (hi-lo)*r.NextF()
}

func (r *trnsRNG) IntN(n int) int {
	if n <= 1 {
		return 0
	}
	return int(r.NextU64() % uint64(n))
}

// trnsMeshBuilder accumulates indexed triangle geometry with world-scale UVs and outward unit normals.
type trnsMeshBuilder struct {
	Pos []math3d.Vec3 `json:"-" yaml:"-" xml:"-"`
	Nrm []math3d.Vec3 `json:"-" yaml:"-" xml:"-"`
	Uv  []math3d.Vec2 `json:"-" yaml:"-" xml:"-"`
	Idx []uint32      `json:"-" yaml:"-" xml:"-"`
}

func trnsNormalize3(v [3]float64) [3]float64 {
	l := math.Sqrt(v[0]*v[0] + v[1]*v[1] + v[2]*v[2])
	if l < 1e-12 {
		return [3]float64{0, 1, 0}
	}
	return [3]float64{v[0] / l, v[1] / l, v[2] / l}
}

func trnsCross3(a, b [3]float64) [3]float64 {
	return [3]float64{
		a[1]*b[2] - a[2]*b[1],
		a[2]*b[0] - a[0]*b[2],
		a[0]*b[1] - a[1]*b[0],
	}
}

func trnsSub3(a, b [3]float64) [3]float64 {
	return [3]float64{a[0] - b[0], a[1] - b[1], a[2] - b[2]}
}

func trnsClamp(v, lo, hi float64) float64 {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

func trnsTriplanarUV(p, n [3]float64) math3d.Vec2 {
	ax, ay, az := math.Abs(n[0]), math.Abs(n[1]), math.Abs(n[2])
	switch {
	case ay >= ax && ay >= az:
		return math3d.Vec2{X: float32(p[0]), Y: float32(p[2])}
	case ax >= ay && ax >= az:
		return math3d.Vec2{X: float32(p[2]), Y: float32(p[1])}
	default:
		return math3d.Vec2{X: float32(p[0]), Y: float32(p[1])}
	}
}

func (b *trnsMeshBuilder) AddVertex(p, n [3]float64, uv math3d.Vec2) uint32 {
	id := uint32(len(b.Pos))
	b.Pos = append(b.Pos, math3d.Vec3{X: float32(p[0]), Y: float32(p[1]), Z: float32(p[2])})
	b.Nrm = append(b.Nrm, math3d.Vec3{X: float32(n[0]), Y: float32(n[1]), Z: float32(n[2])})
	b.Uv = append(b.Uv, uv)
	return id
}

func (b *trnsMeshBuilder) AddTri(p0, p1, p2, n [3]float64) {
	nn := trnsNormalize3(n)
	i0 := b.AddVertex(p0, nn, trnsTriplanarUV(p0, nn))
	i1 := b.AddVertex(p1, nn, trnsTriplanarUV(p1, nn))
	i2 := b.AddVertex(p2, nn, trnsTriplanarUV(p2, nn))
	b.Idx = append(b.Idx, i0, i1, i2)
}

func (b *trnsMeshBuilder) AddQuad(p0, p1, p2, p3, n [3]float64) {
	nn := trnsNormalize3(n)
	i0 := b.AddVertex(p0, nn, trnsTriplanarUV(p0, nn))
	i1 := b.AddVertex(p1, nn, trnsTriplanarUV(p1, nn))
	i2 := b.AddVertex(p2, nn, trnsTriplanarUV(p2, nn))
	i3 := b.AddVertex(p3, nn, trnsTriplanarUV(p3, nn))
	b.Idx = append(b.Idx, i0, i1, i2, i0, i2, i3)
}

func (b *trnsMeshBuilder) AddBox(x0, x1, y0, y1, z0, z1 float64) {
	if x1 <= x0+1e-7 || y1 <= y0+1e-7 || z1 <= z0+1e-7 {
		return
	}
	b.AddQuad([3]float64{x0, y1, z1}, [3]float64{x1, y1, z1}, [3]float64{x1, y1, z0}, [3]float64{x0, y1, z0}, [3]float64{0, 1, 0})
	b.AddQuad([3]float64{x0, y0, z0}, [3]float64{x1, y0, z0}, [3]float64{x1, y0, z1}, [3]float64{x0, y0, z1}, [3]float64{0, -1, 0})
	b.AddQuad([3]float64{x0, y0, z1}, [3]float64{x1, y0, z1}, [3]float64{x1, y1, z1}, [3]float64{x0, y1, z1}, [3]float64{0, 0, 1})
	b.AddQuad([3]float64{x1, y0, z0}, [3]float64{x0, y0, z0}, [3]float64{x0, y1, z0}, [3]float64{x1, y1, z0}, [3]float64{0, 0, -1})
	b.AddQuad([3]float64{x1, y0, z1}, [3]float64{x1, y0, z0}, [3]float64{x1, y1, z0}, [3]float64{x1, y1, z1}, [3]float64{1, 0, 0})
	b.AddQuad([3]float64{x0, y0, z0}, [3]float64{x0, y0, z1}, [3]float64{x0, y1, z1}, [3]float64{x0, y1, z0}, [3]float64{-1, 0, 0})
}

func (b *trnsMeshBuilder) AddFrustumBox(cx, cz, y0, y1, wBot, dBot, wTop, dTop float64) {
	if y1 <= y0+1e-7 || wBot <= 1e-7 || dBot <= 1e-7 || wTop <= 1e-7 || dTop <= 1e-7 {
		return
	}
	hwb, hdb := wBot*0.5, dBot*0.5
	hwt, hdt := wTop*0.5, dTop*0.5

	b00 := [3]float64{cx - hwb, y0, cz - hdb}
	b10 := [3]float64{cx + hwb, y0, cz - hdb}
	b11 := [3]float64{cx + hwb, y0, cz + hdb}
	b01 := [3]float64{cx - hwb, y0, cz + hdb}

	t00 := [3]float64{cx - hwt, y1, cz - hdt}
	t10 := [3]float64{cx + hwt, y1, cz - hdt}
	t11 := [3]float64{cx + hwt, y1, cz + hdt}
	t01 := [3]float64{cx - hwt, y1, cz + hdt}

	b.AddQuad(t01, t11, t10, t00, [3]float64{0, 1, 0})
	b.AddQuad(b00, b10, b11, b01, [3]float64{0, -1, 0})

	nF := trnsCross3(trnsSub3(b11, b01), trnsSub3(t01, b01))
	nB := trnsCross3(trnsSub3(b00, b10), trnsSub3(t10, b10))
	nR := trnsCross3(trnsSub3(b10, b11), trnsSub3(t11, b11))
	nL := trnsCross3(trnsSub3(b01, b00), trnsSub3(t00, b00))

	b.AddQuad(b01, b11, t11, t01, nF)
	b.AddQuad(b10, b00, t00, t10, nB)
	b.AddQuad(b11, b10, t10, t11, nR)
	b.AddQuad(b00, b01, t01, t00, nL)
}

func (b *trnsMeshBuilder) AddOrientedBox(center, size [3]float64, pitch, yaw, roll float64) {
	if size[0] <= 1e-7 || size[1] <= 1e-7 || size[2] <= 1e-7 {
		return
	}
	cp, sp := math.Cos(pitch), math.Sin(pitch)
	cy, sy := math.Cos(yaw), math.Sin(yaw)
	cr, sr := math.Cos(roll), math.Sin(roll)

	rot := func(x, y, z float64) [3]float64 {
		x1 := x*cr - y*sr
		y1 := x*sr + y*cr
		z1 := z
		y2 := y1*cp - z1*sp
		z2 := y1*sp + z1*cp
		x2 := x1
		x3 := x2*cy + z2*sy
		z3 := -x2*sy + z2*cy
		return [3]float64{x3, y2, z3}
	}
	xf := func(lx, ly, lz float64) [3]float64 {
		r := rot(lx, ly, lz)
		return [3]float64{center[0] + r[0], center[1] + r[1], center[2] + r[2]}
	}
	hx, hy, hz := size[0]*0.5, size[1]*0.5, size[2]*0.5
	b.AddQuad(xf(-hx, hy, hz), xf(hx, hy, hz), xf(hx, hy, -hz), xf(-hx, hy, -hz), rot(0, 1, 0))
	b.AddQuad(xf(-hx, -hy, -hz), xf(hx, -hy, -hz), xf(hx, -hy, hz), xf(-hx, -hy, hz), rot(0, -1, 0))
	b.AddQuad(xf(-hx, -hy, hz), xf(hx, -hy, hz), xf(hx, hy, hz), xf(-hx, hy, hz), rot(0, 0, 1))
	b.AddQuad(xf(hx, -hy, -hz), xf(-hx, -hy, -hz), xf(-hx, hy, -hz), xf(hx, hy, -hz), rot(0, 0, -1))
	b.AddQuad(xf(hx, -hy, hz), xf(hx, -hy, -hz), xf(hx, hy, -hz), xf(hx, hy, hz), rot(1, 0, 0))
	b.AddQuad(xf(-hx, -hy, -hz), xf(-hx, -hy, hz), xf(-hx, hy, hz), xf(-hx, hy, -hz), rot(-1, 0, 0))
}

func (b *trnsMeshBuilder) AddCylinderY(cx, cz, y0, y1, rBot, rTop float64, segs int) {
	if y1 <= y0+1e-7 || (rBot <= 1e-7 && rTop <= 1e-7) || segs < 3 {
		return
	}
	dy := y1 - y0
	slope := (rBot - rTop) / dy
	for i := range segs {
		a0 := 2.0 * math.Pi * float64(i) / float64(segs)
		a1 := 2.0 * math.Pi * float64(i+1) / float64(segs)
		c0, s0 := math.Cos(a0), math.Sin(a0)
		c1, s1 := math.Cos(a1), math.Sin(a1)

		pb0 := [3]float64{cx + rBot*c0, y0, cz + rBot*s0}
		pb1 := [3]float64{cx + rBot*c1, y0, cz + rBot*s1}
		pt0 := [3]float64{cx + rTop*c0, y1, cz + rTop*s0}
		pt1 := [3]float64{cx + rTop*c1, y1, cz + rTop*s1}

		n0 := trnsNormalize3([3]float64{c0, slope, s0})
		n1 := trnsNormalize3([3]float64{c1, slope, s1})

		if rBot > 1e-7 && rTop > 1e-7 {
			i0 := b.AddVertex(pb0, n0, trnsTriplanarUV(pb0, n0))
			i1 := b.AddVertex(pt0, n0, trnsTriplanarUV(pt0, n0))
			i2 := b.AddVertex(pt1, n1, trnsTriplanarUV(pt1, n1))
			i3 := b.AddVertex(pb1, n1, trnsTriplanarUV(pb1, n1))
			b.Idx = append(b.Idx, i0, i1, i2, i0, i2, i3)
		} else if rBot > 1e-7 {
			nm := trnsNormalize3([3]float64{0.5 * (c0 + c1), slope, 0.5 * (s0 + s1)})
			b.AddTri(pb0, pt0, pb1, nm)
		} else {
			nm := trnsNormalize3([3]float64{0.5 * (c0 + c1), slope, 0.5 * (s0 + s1)})
			b.AddTri(pt0, pt1, pb0, nm)
		}

		if rTop > 1e-7 {
			b.AddTri([3]float64{cx, y1, cz}, pt1, pt0, [3]float64{0, 1, 0})
		}
		if rBot > 1e-7 {
			b.AddTri([3]float64{cx, y0, cz}, pb0, pb1, [3]float64{0, -1, 0})
		}
	}
}

func (b *trnsMeshBuilder) AddCylinderX(x0, x1, cy, cz, r float64, segs int) {
	if x1 <= x0+1e-7 || r <= 1e-7 || segs < 3 {
		return
	}
	for i := range segs {
		a0 := 2.0 * math.Pi * float64(i) / float64(segs)
		a1 := 2.0 * math.Pi * float64(i+1) / float64(segs)
		c0, s0 := math.Cos(a0), math.Sin(a0)
		c1, s1 := math.Cos(a1), math.Sin(a1)

		pl0 := [3]float64{x0, cy + r*c0, cz + r*s0}
		pl1 := [3]float64{x0, cy + r*c1, cz + r*s1}
		pr0 := [3]float64{x1, cy + r*c0, cz + r*s0}
		pr1 := [3]float64{x1, cy + r*c1, cz + r*s1}

		n0 := trnsNormalize3([3]float64{0, c0, s0})
		n1 := trnsNormalize3([3]float64{0, c1, s1})

		i0 := b.AddVertex(pl0, n0, trnsTriplanarUV(pl0, n0))
		i1 := b.AddVertex(pl1, n1, trnsTriplanarUV(pl1, n1))
		i2 := b.AddVertex(pr1, n1, trnsTriplanarUV(pr1, n1))
		i3 := b.AddVertex(pr0, n0, trnsTriplanarUV(pr0, n0))
		b.Idx = append(b.Idx, i0, i1, i2, i0, i2, i3)

		b.AddTri([3]float64{x1, cy, cz}, pr0, pr1, [3]float64{1, 0, 0})
		b.AddTri([3]float64{x0, cy, cz}, pl1, pl0, [3]float64{-1, 0, 0})
	}
}

func (b *trnsMeshBuilder) AddCylinderZ(cx, cy, z0, z1, r float64, segs int) {
	if z1 <= z0+1e-7 || r <= 1e-7 || segs < 3 {
		return
	}
	for i := range segs {
		a0 := 2.0 * math.Pi * float64(i) / float64(segs)
		a1 := 2.0 * math.Pi * float64(i+1) / float64(segs)
		c0, s0 := math.Cos(a0), math.Sin(a0)
		c1, s1 := math.Cos(a1), math.Sin(a1)

		pb0 := [3]float64{cx + r*c0, cy + r*s0, z0}
		pb1 := [3]float64{cx + r*c1, cy + r*s1, z0}
		pf0 := [3]float64{cx + r*c0, cy + r*s0, z1}
		pf1 := [3]float64{cx + r*c1, cy + r*s1, z1}

		n0 := trnsNormalize3([3]float64{c0, s0, 0})
		n1 := trnsNormalize3([3]float64{c1, s1, 0})

		i0 := b.AddVertex(pb0, n0, trnsTriplanarUV(pb0, n0))
		i1 := b.AddVertex(pf0, n0, trnsTriplanarUV(pf0, n0))
		i2 := b.AddVertex(pf1, n1, trnsTriplanarUV(pf1, n1))
		i3 := b.AddVertex(pb1, n1, trnsTriplanarUV(pb1, n1))
		b.Idx = append(b.Idx, i0, i1, i2, i0, i2, i3)

		b.AddTri([3]float64{cx, cy, z1}, pf0, pf1, [3]float64{0, 0, 1})
		b.AddTri([3]float64{cx, cy, z0}, pb1, pb0, [3]float64{0, 0, -1})
	}
}

func (b *trnsMeshBuilder) AddRingZ(cx, cy, z0, z1, rInner, rOuter float64, segs int) {
	if z1 <= z0+1e-7 || rOuter <= rInner+1e-7 || rInner <= 1e-7 || segs < 3 {
		return
	}
	for i := range segs {
		a0 := 2.0 * math.Pi * float64(i) / float64(segs)
		a1 := 2.0 * math.Pi * float64(i+1) / float64(segs)
		c0, s0 := math.Cos(a0), math.Sin(a0)
		c1, s1 := math.Cos(a1), math.Sin(a1)

		ob0 := [3]float64{cx + rOuter*c0, cy + rOuter*s0, z0}
		ob1 := [3]float64{cx + rOuter*c1, cy + rOuter*s1, z0}
		of0 := [3]float64{cx + rOuter*c0, cy + rOuter*s0, z1}
		of1 := [3]float64{cx + rOuter*c1, cy + rOuter*s1, z1}

		ib0 := [3]float64{cx + rInner*c0, cy + rInner*s0, z0}
		ib1 := [3]float64{cx + rInner*c1, cy + rInner*s1, z0}
		if0 := [3]float64{cx + rInner*c0, cy + rInner*s0, z1}
		if1 := [3]float64{cx + rInner*c1, cy + rInner*s1, z1}

		no0 := [3]float64{c0, s0, 0}
		no1 := [3]float64{c1, s1, 0}
		ni0 := [3]float64{-c0, -s0, 0}
		ni1 := [3]float64{-c1, -s1, 0}

		i0 := b.AddVertex(ob0, no0, trnsTriplanarUV(ob0, no0))
		i1 := b.AddVertex(of0, no0, trnsTriplanarUV(of0, no0))
		i2 := b.AddVertex(of1, no1, trnsTriplanarUV(of1, no1))
		i3 := b.AddVertex(ob1, no1, trnsTriplanarUV(ob1, no1))
		b.Idx = append(b.Idx, i0, i1, i2, i0, i2, i3)

		j0 := b.AddVertex(ib0, ni0, trnsTriplanarUV(ib0, ni0))
		j1 := b.AddVertex(ib1, ni1, trnsTriplanarUV(ib1, ni1))
		j2 := b.AddVertex(if1, ni1, trnsTriplanarUV(if1, ni1))
		j3 := b.AddVertex(if0, ni0, trnsTriplanarUV(if0, ni0))
		b.Idx = append(b.Idx, j0, j1, j2, j0, j2, j3)

		b.AddQuad(if0, of0, of1, if1, [3]float64{0, 0, 1})
		b.AddQuad(ob0, ib0, ib1, ob1, [3]float64{0, 0, -1})
	}
}

func (b *trnsMeshBuilder) AddSphere(cx, cy, cz, rx, ry, rz float64, segs, rings int) {
	if rx <= 1e-7 || ry <= 1e-7 || rz <= 1e-7 || segs < 4 || rings < 3 {
		return
	}
	for r := range rings {
		v0 := math.Pi * float64(r) / float64(rings)
		v1 := math.Pi * float64(r+1) / float64(rings)
		sv0, cv0 := math.Sin(v0), math.Cos(v0)
		sv1, cv1 := math.Sin(v1), math.Cos(v1)

		for s := range segs {
			u0 := 2.0 * math.Pi * float64(s) / float64(segs)
			u1 := 2.0 * math.Pi * float64(s+1) / float64(segs)
			su0, cu0 := math.Sin(u0), math.Cos(u0)
			su1, cu1 := math.Sin(u1), math.Cos(u1)

			pt := func(sv, cv, su, cu float64) ([3]float64, [3]float64) {
				p := [3]float64{cx + rx*sv*cu, cy + ry*cv, cz + rz*sv*su}
				n := trnsNormalize3([3]float64{sv * cu / rx, cv / ry, sv * su / rz})
				return p, n
			}
			p00, n00 := pt(sv0, cv0, su0, cu0)
			p10, n10 := pt(sv0, cv0, su1, cu1)
			p01, n01 := pt(sv1, cv1, su0, cu0)
			p11, n11 := pt(sv1, cv1, su1, cu1)

			if r == 0 {
				i0 := b.AddVertex(p00, n00, trnsTriplanarUV(p00, n00))
				i1 := b.AddVertex(p11, n11, trnsTriplanarUV(p11, n11))
				i2 := b.AddVertex(p01, n01, trnsTriplanarUV(p01, n01))
				b.Idx = append(b.Idx, i0, i1, i2)
			} else if r == rings-1 {
				i0 := b.AddVertex(p00, n00, trnsTriplanarUV(p00, n00))
				i1 := b.AddVertex(p10, n10, trnsTriplanarUV(p10, n10))
				i2 := b.AddVertex(p01, n01, trnsTriplanarUV(p01, n01))
				b.Idx = append(b.Idx, i0, i1, i2)
			} else {
				i0 := b.AddVertex(p00, n00, trnsTriplanarUV(p00, n00))
				i1 := b.AddVertex(p10, n10, trnsTriplanarUV(p10, n10))
				i2 := b.AddVertex(p11, n11, trnsTriplanarUV(p11, n11))
				i3 := b.AddVertex(p01, n01, trnsTriplanarUV(p01, n01))
				b.Idx = append(b.Idx, i0, i1, i2, i0, i2, i3)
			}
		}
	}
}

func (b *trnsMeshBuilder) AddDomeY(cx, yBase, cz, radius, height float64, segs, rings int) {
	if radius <= 1e-7 || height <= 1e-7 || segs < 4 || rings < 2 {
		return
	}
	for r := range rings {
		t0 := 0.5 * math.Pi * float64(r) / float64(rings)
		t1 := 0.5 * math.Pi * float64(r+1) / float64(rings)
		r0, y0 := radius*math.Cos(t0), yBase+height*math.Sin(t0)
		r1, y1 := radius*math.Cos(t1), yBase+height*math.Sin(t1)
		s0, c0 := math.Sin(t0), math.Cos(t0)
		s1, c1 := math.Sin(t1), math.Cos(t1)

		for s := range segs {
			a0 := 2.0 * math.Pi * float64(s) / float64(segs)
			a1 := 2.0 * math.Pi * float64(s+1) / float64(segs)
			ca0, sa0 := math.Cos(a0), math.Sin(a0)
			ca1, sa1 := math.Cos(a1), math.Sin(a1)

			p00 := [3]float64{cx + r0*ca0, y0, cz + r0*sa0}
			p10 := [3]float64{cx + r0*ca1, y0, cz + r0*sa1}
			p01 := [3]float64{cx + r1*ca0, y1, cz + r1*sa0}
			p11 := [3]float64{cx + r1*ca1, y1, cz + r1*sa1}

			n00 := trnsNormalize3([3]float64{c0 * ca0 / radius, s0 / height, c0 * sa0 / radius})
			n10 := trnsNormalize3([3]float64{c0 * ca1 / radius, s0 / height, c0 * sa1 / radius})
			n01 := trnsNormalize3([3]float64{c1 * ca0 / radius, s1 / height, c1 * sa0 / radius})
			n11 := trnsNormalize3([3]float64{c1 * ca1 / radius, s1 / height, c1 * sa1 / radius})

			if r == rings-1 {
				i0 := b.AddVertex(p00, n00, trnsTriplanarUV(p00, n00))
				i1 := b.AddVertex(p01, [3]float64{0, 1, 0}, trnsTriplanarUV(p01, [3]float64{0, 1, 0}))
				i2 := b.AddVertex(p10, n10, trnsTriplanarUV(p10, n10))
				b.Idx = append(b.Idx, i0, i1, i2)
			} else {
				i0 := b.AddVertex(p00, n00, trnsTriplanarUV(p00, n00))
				i1 := b.AddVertex(p01, n01, trnsTriplanarUV(p01, n01))
				i2 := b.AddVertex(p11, n11, trnsTriplanarUV(p11, n11))
				i3 := b.AddVertex(p10, n10, trnsTriplanarUV(p10, n10))
				b.Idx = append(b.Idx, i0, i1, i2, i0, i2, i3)
			}
		}
	}
}

// addArchTubeXY adds a tubular semicircular arch in the XY plane centered at (cx, cy, cz) with radius R and tube thickness rTube.
func (b *trnsMeshBuilder) addArchTubeXY(cx, cy, cz, radius, rTube float64, aStart, aEnd float64, segs int) {
	if radius <= 1e-6 || rTube <= 1e-6 || segs < 3 {
		return
	}
	for i := range segs {
		t0 := aStart + (aEnd-aStart)*float64(i)/float64(segs)
		t1 := aStart + (aEnd-aStart)*float64(i+1)/float64(segs)
		p0 := [3]float64{cx + radius*math.Cos(t0), cy + radius*math.Sin(t0), cz}
		p1 := [3]float64{cx + radius*math.Cos(t1), cy + radius*math.Sin(t1), cz}
		mid := [3]float64{0.5 * (p0[0] + p1[0]), 0.5 * (p0[1] + p1[1]), cz}
		dx, dy := p1[0]-p0[0], p1[1]-p0[1]
		segLen := math.Sqrt(dx*dx+dy*dy) + rTube*0.35
		roll := math.Atan2(dy, dx)
		b.AddOrientedBox(mid, [3]float64{segLen, rTube * 2, rTube * 2}, 0, 0, roll)
	}
}

// addStrut connects two 3D points with a square-section bar of width thickness.
func (b *trnsMeshBuilder) AddStrut(p0, p1 [3]float64, thickness float64) {
	dx, dy, dz := p1[0]-p0[0], p1[1]-p0[1], p1[2]-p0[2]
	dist := math.Sqrt(dx*dx + dy*dy + dz*dz)
	if dist < 1e-6 || thickness <= 1e-7 {
		return
	}
	mid := [3]float64{0.5 * (p0[0] + p1[0]), 0.5 * (p0[1] + p1[1]), 0.5 * (p0[2] + p1[2])}
	horiz := math.Sqrt(dx*dx + dz*dz)
	yaw := math.Atan2(dx, dz)
	pitch := -math.Atan2(dy, horiz)
	b.AddOrientedBox(mid, [3]float64{thickness, thickness, dist}, pitch, yaw, 0)
}

func (b *trnsMeshBuilder) InternalAppendTransformed(src *trnsMeshBuilder, ox, oy, oz, yaw, scale float64) {
	if len(src.Pos) == 0 || len(src.Idx) == 0 {
		return
	}
	cy, sy := math.Cos(yaw), math.Sin(yaw)
	base := uint32(len(b.Pos))
	for i := range src.Pos {
		p := src.Pos[i]
		n := src.Nrm[i]
		px := float64(p.X) * scale
		py := float64(p.Y) * scale
		pz := float64(p.Z) * scale
		rx := px*cy + pz*sy + ox
		ry := py + oy
		rz := -px*sy + pz*cy + oz

		nx := float64(n.X)*cy + float64(n.Z)*sy
		ny := float64(n.Y)
		nz := -float64(n.X)*sy + float64(n.Z)*cy
		nn := trnsNormalize3([3]float64{nx, ny, nz})

		b.Pos = append(b.Pos, math3d.Vec3{X: float32(rx), Y: float32(ry), Z: float32(rz)})
		b.Nrm = append(b.Nrm, math3d.Vec3{X: float32(nn[0]), Y: float32(nn[1]), Z: float32(nn[2])})
		b.Uv = append(b.Uv, src.Uv[i])
	}
	for _, id := range src.Idx {
		b.Idx = append(b.Idx, base+id)
	}
}

func (b *trnsMeshBuilder) ScaleShift(sx, sy, sz, dy float64) {
	invX, invY, invZ := 1.0/sx, 1.0/sy, 1.0/sz
	for i := range b.Pos {
		p := b.Pos[i]
		b.Pos[i] = math3d.Vec3{
			X: float32(float64(p.X) * sx),
			Y: float32(float64(p.Y)*sy + dy),
			Z: float32(float64(p.Z) * sz),
		}
		n := b.Nrm[i]
		nn := trnsNormalize3([3]float64{
			float64(n.X) * invX,
			float64(n.Y) * invY,
			float64(n.Z) * invZ,
		})
		b.Nrm[i] = math3d.Vec3{X: float32(nn[0]), Y: float32(nn[1]), Z: float32(nn[2])}
	}
}

type trnsBuilderSet struct {
	castIron         trnsMeshBuilder
	brushedBrass     trnsMeshBuilder
	oakWood          trnsMeshBuilder
	trimWood         trnsMeshBuilder
	limestoneMasonry trnsMeshBuilder
	graniteCurb      trnsMeshBuilder
	splitflapBlack   trnsMeshBuilder
	amberGlow        trnsMeshBuilder
	clockFaceGlow    trnsMeshBuilder
	frostedGlass     trnsMeshBuilder
	leatherBrown     trnsMeshBuilder
	leatherCrimson   trnsMeshBuilder
	signalRed        trnsMeshBuilder
	signalWhite      trnsMeshBuilder
	signalGreenGlow  trnsMeshBuilder
}

func trnsAllBuilders(bs *trnsBuilderSet) []*trnsMeshBuilder {
	return []*trnsMeshBuilder{
		&bs.castIron,
		&bs.brushedBrass,
		&bs.oakWood,
		&bs.trimWood,
		&bs.limestoneMasonry,
		&bs.graniteCurb,
		&bs.splitflapBlack,
		&bs.amberGlow,
		&bs.clockFaceGlow,
		&bs.frostedGlass,
		&bs.leatherBrown,
		&bs.leatherCrimson,
		&bs.signalRed,
		&bs.signalWhite,
		&bs.signalGreenGlow,
	}
}

func trnsAppendSet(dst, src *trnsBuilderSet, ox, oy, oz, yaw, scale float64) {
	db := trnsAllBuilders(dst)
	sb := trnsAllBuilders(src)
	for i := range db {
		db[i].InternalAppendTransformed(sb[i], ox, oy, oz, yaw, scale)
	}
}

func trnsBoundsY(bs *trnsBuilderSet) (float64, float64) {
	minY, maxY := math.Inf(1), math.Inf(-1)
	for _, b := range trnsAllBuilders(bs) {
		for _, p := range b.Pos {
			y := float64(p.Y)
			if y < minY {
				minY = y
			}
			if y > maxY {
				maxY = y
			}
		}
	}
	return minY, maxY
}

// trnsAddRivetRow places a horizontal row of small cast-iron rivets along Z = zFace.
func trnsAddRivetRow(b *trnsMeshBuilder, x0, x1, y, zFace, radius float64, count int) {
	if count < 2 {
		return
	}
	for i := range count {
		t := float64(i) / float64(count-1)
		x := x0 + (x1-x0)*t
		b.AddSphere(x, y, zFace, radius, radius, radius*0.7, 6, 4)
	}
}

// trnsAddSuitcase adds a vintage leather suitcase with brass corners, straps, and top handle.
func trnsAddSuitcase(bs *trnsBuilderSet, cx, y0, cz, w, h, d, yaw float64, crimson bool) {
	var sub trnsBuilderSet
	body := &sub.leatherBrown
	if crimson {
		body = &sub.leatherCrimson
	}
	hw, hd := w*0.5, d*0.5
	body.AddBox(-hw, hw, 0, h, -hd, hd)

	// Lid parting trim in darker wood/trim.
	sub.trimWood.AddBox(-hw-0.004, hw+0.004, h*0.66, h*0.71, -hd-0.004, hd+0.004)

	// Two vertical leather buckle straps.
	for _, sx := range []float64{-w * 0.28, w * 0.28} {
		sub.trimWood.AddBox(sx-0.018, sx+0.018, -0.003, h+0.006, -hd-0.007, hd+0.007)
		// Brass buckle on front face.
		sub.brushedBrass.AddBox(sx-0.022, sx+0.022, h*0.46, h*0.58, hd+0.005, hd+0.015)
		// Brass latches near lid seam.
		sub.brushedBrass.AddBox(sx-0.016, sx+0.016, h*0.64, h*0.73, hd+0.005, hd+0.014)
	}

	// Eight brushed-brass corner protectors.
	cs := math.Min(0.042, math.Min(w, h)*0.22)
	for _, sx := range []float64{-1, 1} {
		for _, sz := range []float64{-1, 1} {
			for _, sy := range []float64{0, h - cs} {
				x0 := sx*hw - cs*0.5
				if sx < 0 {
					x0 = -hw - 0.006
				} else {
					x0 = hw - cs + 0.006
				}
				z0 := -hd - 0.006
				if sz > 0 {
					z0 = hd - cs + 0.006
				}
				sub.brushedBrass.AddBox(x0, x0+cs, sy-0.004, sy+cs+0.004, z0, z0+cs)
			}
		}
	}

	// Top leather handle with brass D-rings.
	for _, sx := range []float64{-0.065, 0.065} {
		sub.brushedBrass.AddBox(sx-0.014, sx+0.014, h, h+0.026, -0.014, 0.014)
	}
	body.AddBox(-0.072, 0.072, h+0.020, h+0.046, -0.014, 0.014)

	// Cream paper luggage tag hanging on front.
	sub.signalWhite.AddBox(0.04, 0.11, h*0.74, h*0.92, hd+0.008, hd+0.014)

	trnsAppendSet(bs, &sub, cx, y0, cz, yaw, 1.0)
}

// 1. departure-board: Split-flap Solari departure board on twin riveted cast-iron stanchions.
func trnsBuildDepartureBoard(bs *trnsBuilderSet, w, d, h float64, rng *trnsRNG) {
	hw := w * 0.5
	hd := d * 0.5
	postX := hw - 0.24

	// Twin stepped granite plinths under the iron stanchions.
	for _, sx := range []float64{-postX, postX} {
		bs.graniteCurb.AddBox(sx-0.24, sx+0.24, 0, 0.14, -hd, hd)
		bs.limestoneMasonry.AddBox(sx-0.19, sx+0.19, 0.14, 0.34, -hd*0.84, hd*0.84)
		bs.castIron.AddBox(sx-0.15, sx+0.15, 0.34, 0.44, -hd*0.66, hd*0.66)

		// Fluted cast-iron stanchion column.
		bs.castIron.AddCylinderY(sx, 0, 0.44, h-0.22, 0.095, 0.082, 12)
		// Decorative collar rings.
		for _, cy := range []float64{0.62, 1.48, h - 0.30} {
			bs.brushedBrass.AddCylinderY(sx, 0, cy-0.025, cy+0.025, 0.112, 0.112, 12)
		}
		// Column cap dome and brass finial.
		bs.castIron.AddDomeY(sx, h-0.22, 0, 0.11, 0.09, 12, 6)
		bs.brushedBrass.AddSphere(sx, h-0.08, 0, 0.055, 0.075, 0.055, 10, 6)
	}

	// Lower timetable notice vitrine between stanchions.
	caseW := (postX - 0.16) * 2
	caseHW := caseW * 0.5
	bs.oakWood.AddBox(-caseHW, caseHW, 0.58, 1.24, -0.14, 0.14)
	bs.brushedBrass.AddBox(-caseHW-0.02, caseHW+0.02, 1.22, 1.27, -0.16, 0.16)
	bs.brushedBrass.AddBox(-caseHW-0.02, caseHW+0.02, 0.55, 0.60, -0.16, 0.16)
	// Paper timetable sheets inside notice vitrine + frosted glass cover.
	for i := range 3 {
		tx := -caseHW*0.64 + float64(i)*caseW*0.32
		bs.signalWhite.AddBox(tx-0.28, tx+0.28, 0.68, 1.14, 0.141, 0.148)
		bs.splitflapBlack.AddBox(tx-0.22, tx+0.22, 1.04, 1.09, 0.149, 0.153)
	}
	bs.frostedGlass.AddBox(-caseHW+0.04, caseHW-0.04, 0.62, 1.20, 0.158, 0.168)

	// Main split-flap display cabinet housing.
	cabX0, cabX1 := -postX+0.08, postX-0.08
	cabY0, cabY1 := 1.44, h-0.36
	cabZ := 0.19
	bs.castIron.AddBox(cabX0, cabX1, cabY0, cabY1, -cabZ, cabZ)

	// Heavy brushed-brass surround molding around the board.
	bs.brushedBrass.AddBox(cabX0-0.04, cabX1+0.04, cabY1-0.04, cabY1+0.05, -cabZ-0.03, cabZ+0.04)
	bs.brushedBrass.AddBox(cabX0-0.04, cabX1+0.04, cabY0-0.04, cabY0+0.04, -cabZ-0.03, cabZ+0.04)
	bs.brushedBrass.AddBox(cabX0-0.04, cabX0+0.04, cabY0, cabY1, -cabZ-0.02, cabZ+0.03)
	bs.brushedBrass.AddBox(cabX1-0.04, cabX1+0.04, cabY0, cabY1, -cabZ-0.02, cabZ+0.03)

	// Rivet bands along top & bottom cabinet rails.
	trnsAddRivetRow(&bs.castIron, cabX0+0.12, cabX1-0.12, cabY1-0.09, cabZ+0.008, 0.012, 12)
	trnsAddRivetRow(&bs.castIron, cabX0+0.12, cabX1-0.12, cabY0+0.07, cabZ+0.008, 0.012, 12)

	// Crown header crest with illuminated "DEPARTURES" fascia bar and mini clock dial.
	crestY0, crestY1 := cabY1+0.05, h-0.06
	bs.castIron.AddBox(-0.88, 0.88, crestY0, crestY1, -0.14, 0.14)
	bs.brushedBrass.AddBox(-0.92, 0.92, crestY1-0.03, crestY1+0.02, -0.16, 0.16)
	bs.amberGlow.AddBox(-0.74, 0.74, crestY0+0.06, crestY1-0.06, 0.142, 0.155)
	// Decorative side scroll struts supporting the header crest.
	bs.castIron.AddStrut([3]float64{-0.88, crestY1 - 0.05, 0}, [3]float64{cabX0 + 0.12, cabY1 + 0.04, 0}, 0.045)
	bs.castIron.AddStrut([3]float64{0.88, crestY1 - 0.05, 0}, [3]float64{cabX1 - 0.12, cabY1 + 0.04, 0}, 0.045)

	// Recessed matte-black split-flap matrix (5 rows x 4 columns: TIME | DESTINATION | TRACK | STATUS).
	innerX0, innerX1 := cabX0+0.10, cabX1-0.10
	innerY0, innerY1 := cabY0+0.12, cabY1-0.16
	bs.splitflapBlack.AddBox(innerX0, innerX1, innerY0, innerY1, cabZ-0.01, cabZ+0.022)

	// Column header bar.
	hdrY0 := innerY1 - 0.12
	bs.brushedBrass.AddBox(innerX0, innerX1, hdrY0-0.012, hdrY0, cabZ+0.020, cabZ+0.036)
	colSplits := []float64{0.0, 0.18, 0.64, 0.78, 1.0}
	innerW := innerX1 - innerX0
	for i := 1; i < len(colSplits)-1; i++ {
		cx := innerX0 + innerW*colSplits[i]
		bs.brushedBrass.AddBox(cx-0.012, cx+0.012, innerY0, innerY1, cabZ+0.020, cabZ+0.034)
	}

	rows := 5
	rowH := (hdrY0 - 0.04 - innerY0) / float64(rows)
	for r := range rows {
		ry0 := innerY0 + 0.02 + float64(r)*rowH
		ry1 := ry0 + rowH - 0.035
		ryMid := 0.5 * (ry0 + ry1)

		// Split-flap horizontal hinge seam across row.
		bs.castIron.AddBox(innerX0+0.02, innerX1-0.02, ryMid-0.005, ryMid+0.005, cabZ+0.024, cabZ+0.032)

		// Individual flap tiles per column.
		for c := 0; c < len(colSplits)-1; c++ {
			cx0 := innerX0 + innerW*colSplits[c] + 0.03
			cx1 := innerX0 + innerW*colSplits[c+1] - 0.03
			bs.splitflapBlack.AddBox(cx0, cx1, ry0, ry1, cabZ+0.022, cabZ+0.030)

			// Glowing amber LED character blocks inside each flap cell.
			cellW := cx1 - cx0
			if c == 3 {
				// Status indicator: mostly green "ON TIME", occasional amber "BOARDING" or red "DELAYED".
				pick := rng.IntN(5)
				if pick == 0 {
					bs.signalRed.AddBox(cx0+0.04, cx1-0.04, ry0+0.03, ry1-0.03, cabZ+0.030, cabZ+0.038)
				} else if pick == 1 {
					bs.amberGlow.AddBox(cx0+0.04, cx1-0.04, ry0+0.03, ry1-0.03, cabZ+0.030, cabZ+0.038)
				} else {
					bs.signalGreenGlow.AddBox(cx0+0.04, cx1-0.04, ry0+0.03, ry1-0.03, cabZ+0.030, cabZ+0.038)
				}
			} else {
				// Segmented amber LED glyphs simulating time/destination/track readouts.
				nChars := 3
				if c == 1 {
					nChars = 6 + rng.IntN(3)
				} else if c == 2 {
					nChars = 2
				}
				step := (cellW - 0.06) / float64(nChars)
				for ch := range nChars {
					gx0 := cx0 + 0.03 + float64(ch)*step + 0.008
					gx1 := gx0 + step*0.62
					if gx1 > cx1-0.02 {
						break
					}
					bs.amberGlow.AddBox(gx0, gx1, ry0+0.035, ry1-0.035, cabZ+0.030, cabZ+0.037)
				}
			}
		}
	}

	// Overhead brass-hooded gooseneck display lights illuminating the board.
	for _, lx := range []float64{-0.92, 0.0, 0.92} {
		bs.brushedBrass.AddCylinderZ(lx, cabY1+0.01, cabZ, cabZ+0.26, 0.016, 8)
		bs.castIron.AddDomeY(lx, cabY1-0.04, cabZ+0.26, 0.085, 0.065, 10, 5)
		bs.amberGlow.AddSphere(lx, cabY1-0.045, cabZ+0.26, 0.042, 0.032, 0.042, 8, 5)
	}
}

// 2. ticket-booth: Vintage arched railway ticket kiosk with brass grille & warm interior lamp.
func trnsBuildTicketBooth(bs *trnsBuilderSet, w, d, h float64, rng *trnsRNG) {
	hw, hd := w*0.5, d*0.5

	// Stepped limestone & granite foundation plinth.
	bs.graniteCurb.AddBox(-hw, hw, 0, 0.14, -hd, hd)
	bs.limestoneMasonry.AddBox(-hw+0.06, hw-0.06, 0.14, 0.28, -hd+0.06, hd-0.06)

	// Lower oak wainscoting walls (up to counter height y = 1.12).
	wallW := hw - 0.12
	wallD := hd - 0.12
	counterY := 1.12
	bs.oakWood.AddBox(-wallW, wallW, 0.28, counterY, -wallD, wallD)

	// Recessed decorative trim panels on front and sides.
	for _, sx := range []float64{-wallW * 0.52, wallW * 0.52} {
		bs.trimWood.AddBox(sx-0.34, sx+0.34, 0.38, counterY-0.10, wallD, wallD+0.025)
		bs.oakWood.AddBox(sx-0.27, sx+0.27, 0.45, counterY-0.17, wallD+0.025, wallD+0.038)
	}
	for _, side := range []float64{-1, 1} {
		xFace := side * wallW
		xOut := side * (wallW + 0.025)
		if xFace > xOut {
			xFace, xOut = xOut, xFace
		}
		bs.trimWood.AddBox(xFace, xOut, 0.38, counterY-0.10, -wallD*0.68, wallD*0.68)
	}

	// Projecting granite/limestone teller counter ledge with recessed brass coin deal tray.
	bs.limestoneMasonry.AddBox(-wallW-0.06, wallW+0.06, counterY, counterY+0.08, -wallD-0.04, wallD+0.20)
	bs.brushedBrass.AddBox(-0.26, 0.26, counterY+0.075, counterY+0.095, wallD+0.02, wallD+0.17)

	// Four corner fluted iron/wood pilasters supporting the cornice.
	eaveY := h - 0.68
	for _, sx := range []float64{-wallW + 0.08, wallW - 0.08} {
		for _, sz := range []float64{-wallD + 0.08, wallD - 0.08} {
			bs.trimWood.AddBox(sx-0.10, sx+0.10, counterY+0.08, eaveY, sz-0.10, sz+0.10)
			bs.brushedBrass.AddBox(sx-0.115, sx+0.115, eaveY-0.09, eaveY, sz-0.115, sz+0.115)
		}
	}

	// Solid rear wall and upper side spandrels.
	bs.oakWood.AddBox(-wallW, wallW, counterY+0.08, eaveY, -wallD, -wallD+0.12)
	// Side frosted glass windows with oak mullions.
	for _, side := range []float64{-1, 1} {
		xMid := side * (wallW - 0.04)
		bs.frostedGlass.AddBox(xMid-0.012, xMid+0.012, counterY+0.12, eaveY-0.14, -wallD+0.20, wallD-0.20)
		bs.trimWood.AddBox(xMid-0.03, xMid+0.03, counterY+0.58, counterY+0.64, -wallD+0.18, wallD-0.18)
	}

	// Front teller window: frosted glass pane + vertical brushed-brass security grille + arched pass-through.
	winX := wallW - 0.22
	winY0 := counterY + 0.08
	winY1 := eaveY - 0.12
	bs.frostedGlass.AddBox(-winX, winX, winY0+0.26, winY1, wallD-0.06, wallD-0.04)
	// Arched brass pass-through opening frame at counter center.
	bs.brushedBrass.addArchTubeXY(0, winY0+0.06, wallD-0.02, 0.22, 0.018, 0, math.Pi, 12)
	// Brass speak-hole medallion in center of glass.
	bs.brushedBrass.AddRingZ(0, winY0+0.64, wallD-0.05, wallD-0.01, 0.075, 0.11, 14)

	// Vertical brushed-brass security bars flanking the pass-through arch.
	nBars := 9
	for i := range nBars {
		bx := -winX + 0.08 + float64(i)*(2*winX-0.16)/float64(nBars-1)
		barY0 := winY0
		if math.Abs(bx) < 0.22 {
			barY0 = winY0 + 0.28
		}
		bs.brushedBrass.AddCylinderY(bx, wallD-0.02, barY0, winY1, 0.011, 0.011, 8)
	}
	// Horizontal brass transom bars.
	bs.brushedBrass.AddCylinderX(-winX, winX, winY1-0.22, wallD-0.02, 0.013, 8)
	bs.brushedBrass.AddCylinderX(-winX, winX, winY0+0.28, wallD-0.02, 0.013, 8)

	// Interior warm teller desk, ticket rack, and glowing ceiling pendant lamp.
	bs.oakWood.AddBox(-wallW+0.18, wallW-0.18, counterY-0.06, counterY, -0.20, wallD-0.14)
	bs.signalWhite.AddBox(-0.42, -0.10, counterY, counterY+0.08, -0.05, 0.18)
	bs.castIron.AddCylinderY(0, 0, eaveY-0.46, eaveY, 0.014, 0.014, 8)
	bs.brushedBrass.AddDomeY(0, eaveY-0.44, 0, 0.18, 0.10, 12, 5)
	bs.amberGlow.AddSphere(0, eaveY-0.48, 0, 0.10, 0.10, 0.10, 10, 6)

	// Stepped cornice fascia with illuminated "TICKETS" transom header.
	bs.trimWood.AddBox(-hw-0.02, hw+0.02, eaveY, eaveY+0.18, -hd-0.02, hd+0.02)
	bs.castIron.AddBox(-hw-0.06, hw+0.06, eaveY+0.18, eaveY+0.26, -hd-0.06, hd+0.06)
	bs.splitflapBlack.AddBox(-0.68, 0.68, eaveY+0.03, eaveY+0.16, hd+0.02, hd+0.05)
	bs.amberGlow.AddBox(-0.58, 0.58, eaveY+0.06, eaveY+0.13, hd+0.05, hd+0.065)

	// Hipped cast-iron mansard roof + brass cresting + central dome finial.
	roofY0 := eaveY + 0.26
	roofY1 := h - 0.16
	bs.castIron.AddFrustumBox(0, 0, roofY0, roofY1, w+0.08, d+0.08, w*0.42, d*0.42)
	bs.brushedBrass.AddBox(-w*0.24, w*0.24, roofY1, roofY1+0.04, -d*0.24, d*0.24)
	bs.brushedBrass.AddCylinderY(0, 0, roofY1+0.04, h-0.05, 0.032, 0.012, 10)
	bs.brushedBrass.AddSphere(0, h-0.04, 0, 0.055, 0.055, 0.055, 10, 6)

	// Small procedural fare notice placard on right pilaster.
	offsetY := rng.RangeF(-0.04, 0.04)
	bs.castIron.AddBox(wallW-0.16, wallW+0.02, 1.56+offsetY, 1.98+offsetY, wallD+0.01, wallD+0.04)
	bs.signalWhite.AddBox(wallW-0.13, wallW-0.01, 1.60+offsetY, 1.94+offsetY, wallD+0.04, wallD+0.05)
}

// 3. station-clock: Double-faced grand concourse station clock on a fluted cast-iron column.
func trnsBuildStationClock(bs *trnsBuilderSet, w, d, h float64, rng *trnsRNG) {
	// Octagonal stepped limestone & granite plinth.
	bs.graniteCurb.AddCylinderY(0, 0, 0, 0.18, 0.38, 0.35, 8)
	bs.limestoneMasonry.AddCylinderY(0, 0, 0.18, 0.56, 0.31, 0.27, 8)
	bs.castIron.AddCylinderY(0, 0, 0.56, 0.72, 0.24, 0.16, 12)

	// Fluted cast-iron column shaft with decorative collars.
	clockCY := h - 0.72
	clockR := math.Min(w*0.42, 0.48)
	colTop := clockCY - clockR - 0.04
	bs.castIron.AddCylinderY(0, 0, 0.72, colTop, 0.13, 0.095, 16)
	for _, cy := range []float64{0.92, 1.65, colTop - 0.14} {
		bs.brushedBrass.AddCylinderY(0, 0, cy-0.028, cy+0.028, 0.135, 0.135, 16)
	}

	// Ornate scrolled iron yoke brackets cradling the clock drum.
	bs.castIron.AddBox(-clockR-0.06, clockR+0.06, colTop-0.04, colTop+0.04, -0.10, 0.10)
	bs.castIron.AddStrut([3]float64{-0.10, colTop - 0.34, 0}, [3]float64{-clockR * 0.88, clockCY - clockR*0.35, 0}, 0.042)
	bs.castIron.AddStrut([3]float64{0.10, colTop - 0.34, 0}, [3]float64{clockR * 0.88, clockCY - clockR*0.35, 0}, 0.042)
	bs.brushedBrass.AddSphere(-clockR-0.05, colTop, 0, 0.036, 0.036, 0.036, 8, 5)
	bs.brushedBrass.AddSphere(clockR+0.05, colTop, 0, 0.036, 0.036, 0.036, 8, 5)

	// Cast-iron clock drum housing and heavy brushed-brass bezel rings on front & back.
	drumHalfZ := math.Min(d*0.26, 0.18)
	bs.castIron.AddCylinderZ(0, clockCY, -drumHalfZ, drumHalfZ, clockR+0.04, 24)
	bs.brushedBrass.AddRingZ(0, clockCY, drumHalfZ-0.02, drumHalfZ+0.045, clockR-0.03, clockR+0.06, 24)
	bs.brushedBrass.AddRingZ(0, clockCY, -drumHalfZ-0.045, -drumHalfZ+0.02, clockR-0.03, clockR+0.06, 24)

	// Glowing illuminated clock faces on both +Z and -Z sides.
	bs.clockFaceGlow.AddCylinderZ(0, clockCY, -drumHalfZ-0.015, drumHalfZ+0.015, clockR-0.028, 24)

	// Randomize deterministic clock time (hour + minute hands).
	hourAngle := rng.RangeF(0, 2*math.Pi)
	minAngle := rng.RangeF(0, 2*math.Pi)
	secAngle := rng.RangeF(0, 2*math.Pi)

	for _, side := range []float64{-1, 1} {
		faceZ := side * (drumHalfZ + 0.022)
		// 12 raised hour tick markers.
		for hr := range 12 {
			a := float64(hr) * math.Pi / 6.0
			tickLen := 0.055
			tickW := 0.016
			if hr%3 == 0 {
				tickLen = 0.085
				tickW = 0.024
			}
			tr := clockR - 0.085
			tx := tr * math.Sin(a)
			ty := clockCY + tr*math.Cos(a)
			bs.splitflapBlack.AddOrientedBox([3]float64{tx, ty, faceZ}, [3]float64{tickW, tickLen, 0.012}, 0, 0, -a)
		}

		// Hour hand, minute hand, and red railway second hand.
		hLen := clockR * 0.50
		mLen := clockR * 0.72
		sLen := clockR * 0.76
		bs.splitflapBlack.AddOrientedBox(
			[3]float64{0.5 * hLen * math.Sin(hourAngle), clockCY + 0.5*hLen*math.Cos(hourAngle), faceZ + side*0.008},
			[3]float64{0.028, hLen, 0.010}, 0, 0, -hourAngle,
		)
		bs.splitflapBlack.AddOrientedBox(
			[3]float64{0.5 * mLen * math.Sin(minAngle), clockCY + 0.5*mLen*math.Cos(minAngle), faceZ + side*0.015},
			[3]float64{0.020, mLen, 0.010}, 0, 0, -minAngle,
		)
		bs.signalRed.AddOrientedBox(
			[3]float64{0.5 * sLen * math.Sin(secAngle), clockCY + 0.5*sLen*math.Cos(secAngle), faceZ + side*0.021},
			[3]float64{0.010, sLen, 0.008}, 0, 0, -secAngle,
		)
		// Center brass boss cap.
		bs.brushedBrass.AddSphere(0, clockCY, faceZ+side*0.022, 0.032, 0.032, 0.018, 10, 6)
		// Subtle protective frosted glass crystal over dial.
		bs.frostedGlass.AddCylinderZ(0, clockCY, faceZ+side*0.026, faceZ+side*0.032, clockR-0.02, 20)
	}

	// Crown finial spire atop the clock drum.
	crownY := clockCY + clockR + 0.04
	bs.castIron.AddDomeY(0, crownY, 0, 0.14, 0.08, 12, 5)
	bs.brushedBrass.AddCylinderY(0, 0, crownY+0.07, h-0.06, 0.024, 0.008, 10)
	bs.brushedBrass.AddSphere(0, h-0.05, 0, 0.045, 0.045, 0.045, 10, 6)
}

// 4. platform-bench: Classic double-sided railway platform oak slat bench with cast-iron scroll frames.
func trnsBuildPlatformBench(bs *trnsBuilderSet, w, d, h float64, rng *trnsRNG) {
	hw := w * 0.5
	hd := d * 0.5
	seatY := 0.45
	frameXs := []float64{-hw + 0.14, 0.0, hw - 0.14}

	// Three ornate cast-iron A-frame legs with arched feet, tie bars, and curved armrests.
	for _, fx := range frameXs {
		// Base runner feet resting flush on Y = 0.
		bs.castIron.AddBox(fx-0.032, fx+0.032, 0, 0.055, -hd, hd)
		bs.castIron.AddBox(fx-0.045, fx+0.045, 0, 0.03, -hd-0.02, -hd+0.12)
		bs.castIron.AddBox(fx-0.045, fx+0.045, 0, 0.03, hd-0.12, hd+0.02)

		// Front and rear legs rising to seat rail.
		bs.castIron.AddStrut([3]float64{fx, 0.04, hd - 0.08}, [3]float64{fx, seatY, hd - 0.06}, 0.042)
		bs.castIron.AddStrut([3]float64{fx, 0.04, -hd + 0.08}, [3]float64{fx, seatY, -hd + 0.06}, 0.042)
		// Cross-bracing X struts under the seat.
		bs.castIron.AddStrut([3]float64{fx, 0.14, -hd + 0.10}, [3]float64{fx, seatY - 0.04, hd - 0.10}, 0.026)
		bs.castIron.AddStrut([3]float64{fx, 0.14, hd - 0.10}, [3]float64{fx, seatY - 0.04, -hd + 0.10}, 0.026)
		// Horizontal seat support bar.
		bs.castIron.AddBox(fx-0.028, fx+0.028, seatY-0.04, seatY+0.01, -hd+0.02, hd-0.02)

		// Central backrest spine rising to h.
		bs.castIron.AddBox(fx-0.028, fx+0.028, seatY, h-0.04, -0.055, 0.055)
		bs.brushedBrass.AddSphere(fx, h-0.02, 0, 0.032, 0.032, 0.032, 8, 5)

		// Armrest loops on both seating faces.
		for _, side := range []float64{-1, 1} {
			bs.castIron.AddBox(fx-0.022, fx+0.022, seatY+0.18, seatY+0.22, side*0.04, side*(hd-0.09))
			bs.castIron.AddStrut([3]float64{fx, seatY, side * (hd - 0.08)}, [3]float64{fx, seatY + 0.20, side * (hd - 0.10)}, 0.028)
		}
	}

	// Longitudinal cast-iron under-seat tie rod.
	bs.castIron.AddCylinderX(-hw+0.14, hw-0.14, 0.22, 0, 0.018, 8)

	// Contoured warm oak seat slats on both +Z and -Z sides.
	slatCount := 4
	for _, side := range []float64{-1, 1} {
		for i := range slatCount {
			t := float64(i) / float64(slatCount-1)
			sz := side * (0.11 + t*(hd-0.17))
			sy := seatY + 0.022 - 0.015*math.Sin(t*math.Pi) + rng.RangeF(-0.002, 0.002)
			bs.oakWood.AddBox(-hw, hw, sy-0.016, sy+0.016, sz-0.038, sz+0.038)
			// Brass carriage bolt heads above each cast-iron frame.
			for _, fx := range frameXs {
				bs.brushedBrass.AddSphere(fx, sy+0.018, sz, 0.010, 0.007, 0.010, 6, 4)
			}
		}

		// Backrest oak slats on both sides of central spine.
		for i := range 4 {
			by := seatY + 0.14 + float64(i)*0.115
			bz := side * (0.072 + float64(i)*0.005)
			bs.oakWood.AddBox(-hw+0.02, hw-0.02, by-0.036, by+0.036, bz-0.016, bz+0.016)
			for _, fx := range frameXs {
				bs.brushedBrass.AddSphere(fx, by, bz+side*0.017, 0.009, 0.009, 0.006, 6, 4)
			}
		}
	}

	// Top oak cap rail and small central station nameplate.
	bs.trimWood.AddBox(-hw+0.01, hw-0.01, h-0.06, h-0.015, -0.068, 0.068)
	bs.brushedBrass.AddBox(-0.28, 0.28, h-0.18, h-0.08, 0.095, 0.108)
	bs.brushedBrass.AddBox(-0.28, 0.28, h-0.18, h-0.08, -0.108, -0.095)
}

// 5. luggage-trolley: Vintage brushed-brass railway porter's luggage cart loaded with leather suitcases.
func trnsBuildLuggageTrolley(bs *trnsBuilderSet, w, d, h float64, rng *trnsRNG) {
	hw, hd := w*0.5, d*0.5
	wheelR := 0.115
	deckY := wheelR*2 + 0.02

	// Four rubber-tired caster wheels with brass hubs and cast-iron forks.
	wheelXs := []float64{-hw + 0.18, hw - 0.18}
	wheelZs := []float64{-hd + 0.10, hd - 0.10}
	for _, wx := range wheelXs {
		for _, wz := range wheelZs {
			bs.splitflapBlack.AddCylinderZ(wx, wheelR, wz-0.028, wz+0.028, wheelR, 16)
			bs.brushedBrass.AddCylinderZ(wx, wheelR, wz-0.032, wz+0.032, wheelR*0.48, 12)
			bs.castIron.AddBox(wx-0.022, wx+0.022, wheelR, deckY, wz-0.042, wz+0.042)
		}
	}

	// Cast-iron chassis frame & perimeter bumper.
	bs.castIron.AddBox(-hw, hw, deckY, deckY+0.055, -hd, hd)
	bs.splitflapBlack.AddBox(-hw-0.02, hw+0.02, deckY+0.01, deckY+0.045, -hd-0.02, hd+0.02)

	// Warm oak slatted deck platform.
	nSlats := 5
	slatD := (d - 0.12) / float64(nSlats)
	for i := range nSlats {
		z0 := -hd + 0.06 + float64(i)*slatD + 0.008
		z1 := z0 + slatD - 0.016
		bs.oakWood.AddBox(-hw+0.05, hw-0.05, deckY+0.055, deckY+0.088, z0, z1)
	}

	// Iconic brushed-brass birdcage tubular arch frame rising from the four corners.
	archSpringY := h - hw*0.58
	if archSpringY < deckY+0.85 {
		archSpringY = deckY + 0.85
	}
	tubeR := 0.022
	for _, sx := range []float64{-hw + 0.08, hw - 0.08} {
		for _, sz := range []float64{-hd + 0.08, hd - 0.08} {
			bs.brushedBrass.AddCylinderY(sx, sz, deckY+0.06, archSpringY, tubeR, tubeR, 10)
			// Base brass flange collar.
			bs.brushedBrass.AddCylinderY(sx, sz, deckY+0.06, deckY+0.11, tubeR*1.6, tubeR*1.4, 10)
		}
		// Horizontal side push-bar handles.
		bs.brushedBrass.AddCylinderZ(sx, deckY+0.74, -hd+0.08, hd-0.08, tubeR*0.9, 10)
	}

	// Arched top brass rails spanning X on front & back, converging to top crossbar.
	archR := hw - 0.08
	for _, sz := range []float64{-hd + 0.08, hd - 0.08} {
		bs.brushedBrass.addArchTubeXY(0, archSpringY, sz, archR, tubeR, 0, math.Pi, 14)
	}
	// Central top crown bar, decorative brass sphere finial, and hanging garment hook.
	topY := archSpringY + archR
	bs.brushedBrass.AddCylinderZ(0, topY, -hd+0.08, hd-0.08, tubeR*1.1, 10)
	bs.brushedBrass.AddSphere(0, topY+0.055, 0, 0.052, 0.052, 0.052, 10, 6)
	bs.brushedBrass.AddCylinderY(0, 0, topY-0.14, topY, 0.012, 0.012, 8)

	// Stacked vintage leather suitcases on the oak deck.
	baseY := deckY + 0.088
	trnsAddSuitcase(bs, -0.18, baseY, 0.02, 0.66, 0.24, 0.44, rng.RangeF(-0.08, 0.08), false)
	trnsAddSuitcase(bs, -0.16, baseY+0.24, -0.01, 0.54, 0.20, 0.36, rng.RangeF(-0.14, 0.14), true)
	trnsAddSuitcase(bs, -0.17, baseY+0.44, 0.01, 0.40, 0.16, 0.28, rng.RangeF(-0.18, 0.18), false)
	// Upright steamer trunk / valise leaning at the right end.
	trnsAddSuitcase(bs, 0.36, baseY, 0.0, 0.26, 0.50, 0.40, rng.RangeF(-0.10, 0.10), true)
}

// 6. canopy-bay: Modular Victorian / Grand Central platform canopy bay with iron columns, trusses, frosted skylight glass, and glowing globe lanterns.
func trnsBuildCanopyBay(bs *trnsBuilderSet, w, d, h float64, rng *trnsRNG) {
	hw, hd := w*0.5, d*0.5
	deckH := 0.20

	// Limestone platform deck with granite trackside curb and white tactile warning strip.
	bs.limestoneMasonry.AddBox(-hw, hw, 0, deckH, -hd, hd-0.28)
	bs.graniteCurb.AddBox(-hw, hw, 0, deckH+0.015, hd-0.28, hd)
	bs.signalWhite.AddBox(-hw, hw, deckH+0.010, deckH+0.022, hd-0.46, hd-0.32)

	// Twin fluted cast-iron columns along the platform centerline.
	colXs := []float64{-hw * 0.56, hw * 0.56}
	eaveY := h - 0.85
	for _, cx := range colXs {
		// Octagonal granite/limestone column plinth.
		bs.graniteCurb.AddCylinderY(cx, 0, deckH, deckH+0.18, 0.30, 0.27, 8)
		bs.limestoneMasonry.AddCylinderY(cx, 0, deckH+0.18, deckH+0.48, 0.24, 0.21, 8)
		bs.castIron.AddCylinderY(cx, 0, deckH+0.48, deckH+0.62, 0.19, 0.14, 12)

		// Tall fluted cast-iron shaft.
		bs.castIron.AddCylinderY(cx, 0, deckH+0.62, eaveY, 0.125, 0.105, 16)
		bs.brushedBrass.AddCylinderY(cx, 0, deckH+0.90, deckH+0.95, 0.14, 0.14, 14)
		// Corinthian-inspired cast-iron capital bell.
		bs.castIron.AddCylinderY(cx, 0, eaveY-0.18, eaveY, 0.11, 0.21, 12)
		bs.castIron.AddBox(cx-0.24, cx+0.24, eaveY, eaveY+0.08, -0.24, 0.24)

		// Arched filigree spandrel brackets spanning Z out to the canopy eaves.
		for _, side := range []float64{-1, 1} {
			bs.castIron.AddStrut([3]float64{cx, eaveY - 0.68, side * 0.12}, [3]float64{cx, eaveY + 0.04, side * (hd - 0.25)}, 0.055)
			bs.castIron.AddStrut([3]float64{cx, eaveY - 0.28, side * 0.12}, [3]float64{cx, eaveY + 0.04, side * (hd * 0.55)}, 0.036)
			bs.brushedBrass.AddSphere(cx, eaveY-0.22, side*0.58, 0.045, 0.045, 0.045, 8, 5)
		}

		// Transverse pitched roof truss rafters over each column.
		ridgeY := h - 0.06
		bs.castIron.AddStrut([3]float64{cx, eaveY + 0.08, -hd}, [3]float64{cx, ridgeY, 0}, 0.075)
		bs.castIron.AddStrut([3]float64{cx, eaveY + 0.08, hd}, [3]float64{cx, ridgeY, 0}, 0.075)
		bs.castIron.AddBox(cx-0.04, cx+0.04, eaveY+0.04, eaveY+0.12, -hd+0.04, hd-0.04)
		// King post vertical inside truss.
		bs.castIron.AddBox(cx-0.035, cx+0.035, eaveY+0.10, ridgeY, -0.035, 0.035)
	}

	// Longitudinal cast-iron eaves girders, ridge beam, and purlins.
	ridgeY := h - 0.06
	bs.castIron.AddBox(-hw, hw, ridgeY-0.06, ridgeY+0.08, -0.07, 0.07)
	bs.brushedBrass.AddBox(-hw, hw, ridgeY+0.08, ridgeY+0.12, -0.03, 0.03)
	for _, side := range []float64{-1, 1} {
		bs.castIron.AddBox(-hw, hw, eaveY+0.02, eaveY+0.16, side*hd-0.06, side*hd+0.06)
		// Decorative scalloped valance teeth along the eaves.
		nTeeth := 14
		step := w / float64(nTeeth)
		for i := range nTeeth {
			tx := -hw + (float64(i)+0.5)*step
			bs.castIron.AddBox(tx-step*0.32, tx+step*0.32, eaveY-0.14, eaveY+0.02, side*hd-0.025, side*hd+0.025)
		}
	}

	// Pitched frosted skylight glass roof panels on both slopes.
	slopeLen := math.Sqrt(hd*hd + (ridgeY-(eaveY+0.08))*(ridgeY-(eaveY+0.08)))
	slopeAngle := math.Atan2(ridgeY-(eaveY+0.08), hd)
	midY := 0.5 * (eaveY + 0.08 + ridgeY)
	bs.frostedGlass.AddOrientedBox([3]float64{0, midY + 0.02, hd * 0.5}, [3]float64{w - 0.08, 0.03, slopeLen}, slopeAngle, 0, 0)
	bs.frostedGlass.AddOrientedBox([3]float64{0, midY + 0.02, -hd * 0.5}, [3]float64{w - 0.08, 0.03, slopeLen}, -slopeAngle, 0, 0)

	// Intermediate iron glazing mullions across the skylight.
	for i := range 5 {
		mx := -hw + 0.20 + float64(i)*(w-0.40)/4.0
		bs.castIron.AddStrut([3]float64{mx, eaveY + 0.10, -hd}, [3]float64{mx, ridgeY + 0.01, 0}, 0.032)
		bs.castIron.AddStrut([3]float64{mx, eaveY + 0.10, hd}, [3]float64{mx, ridgeY + 0.01, 0}, 0.032)
	}

	// Two suspended warm glowing platform globe lanterns hanging from the ridge beam.
	for _, lx := range []float64{-hw * 0.24, hw * 0.24} {
		drop := 0.62 + rng.RangeF(-0.04, 0.04)
		lampY := ridgeY - drop
		bs.castIron.AddCylinderY(lx, 0, lampY+0.16, ridgeY-0.04, 0.016, 0.016, 8)
		bs.brushedBrass.AddDomeY(lx, lampY+0.10, 0, 0.18, 0.09, 12, 5)
		bs.amberGlow.AddSphere(lx, lampY, 0, 0.145, 0.155, 0.145, 12, 8)
		bs.brushedBrass.AddSphere(lx, lampY-0.17, 0, 0.026, 0.032, 0.026, 8, 5)
	}
}

// 7. signal-semaphore: Classic railway semaphore signal mast with lattice post, ladder, counterweight levers, painted red/white blades, and glowing signal lenses.
func trnsBuildSignalSemaphore(bs *trnsBuilderSet, w, d, h float64, rng *trnsRNG) {
	// Stepped granite/limestone foundation plinth resting flush on Y = 0.
	bs.graniteCurb.AddBox(-0.42, 0.42, 0, 0.20, -0.42, 0.42)
	bs.limestoneMasonry.AddBox(-0.32, 0.32, 0.20, 0.48, -0.32, 0.32)
	bs.castIron.AddBox(-0.24, 0.24, 0.48, 0.58, -0.24, 0.24)

	// Tapered riveted cast-iron signal mast rising to h - 0.18.
	mastTop := h - 0.18
	bs.castIron.AddFrustumBox(0, 0, 0.58, mastTop, 0.22, 0.22, 0.12, 0.12)
	// Decorative white enamel visibility collar bands on lower mast.
	bs.signalWhite.AddFrustumBox(0, 0, 1.15, 1.55, 0.215, 0.215, 0.205, 0.205)
	// Crown finial cap.
	bs.castIron.AddDomeY(0, mastTop, 0, 0.10, 0.07, 10, 5)
	bs.brushedBrass.AddSphere(0, h-0.06, 0, 0.052, 0.065, 0.052, 10, 6)

	// Steel maintenance ladder running up the rear (-Z) face of the mast.
	ladZ := -0.22
	for _, lx := range []float64{-0.11, 0.11} {
		bs.castIron.AddCylinderY(lx, ladZ, 0.48, mastTop-0.28, 0.014, 0.014, 8)
	}
	nRungs := int((mastTop - 0.80) / 0.28)
	for i := range nRungs {
		ry := 0.72 + float64(i)*0.28
		bs.castIron.AddCylinderX(-0.11, 0.11, ry, ladZ, 0.010, 6)
		if i%4 == 0 {
			// Standoff brackets into mast.
			bs.castIron.AddBox(-0.12, -0.09, ry-0.012, ry+0.012, ladZ, -0.07)
			bs.castIron.AddBox(0.09, 0.12, ry-0.012, ry+0.012, ladZ, -0.07)
		}
	}

	// Base counterweight lever mechanism and vertical operating crank rods.
	bs.castIron.AddBox(-0.34, -0.12, 0.56, 0.92, -0.10, 0.10)
	bs.castIron.AddCylinderY(-0.22, 0.08, 0.88, h-0.62, 0.011, 0.011, 6)
	bs.brushedBrass.AddSphere(-0.34, 0.68, 0.08, 0.065, 0.065, 0.065, 8, 5)

	// Twin pivoted semaphore signal blades (upper Home blade + lower Distant blade).
	bladeYs := []float64{h - 0.66, h - 1.48}
	armLen := math.Min(w*0.72, 1.15)
	for idx, by := range bladeYs {
		// Deterministic aspect: either horizontal (stop, 0 rad) or raised clear (+0.52 rad).
		clearAspect := (idx == 0 && rng.IntN(2) == 0) || (idx == 1 && rng.IntN(2) == 1)
		roll := 0.0
		if clearAspect {
			roll = 0.52
		}

		// Cast-iron pivot bearing & brass hub on +Z face.
		bs.castIron.AddCylinderZ(0, by, 0.06, 0.18, 0.062, 12)
		bs.brushedBrass.AddCylinderZ(0, by, 0.18, 0.21, 0.036, 10)

		// Painted red semaphore blade extending to +X with crisp white vertical chevron band.
		cr, sr := math.Cos(roll), math.Sin(roll)
		armCX := (armLen * 0.5) * cr
		armCY := by + (armLen*0.5)*sr
		bs.signalRed.AddOrientedBox([3]float64{armCX, armCY, 0.145}, [3]float64{armLen, 0.19, 0.026}, 0, 0, roll)

		stripeDist := armLen * 0.72
		bs.signalWhite.AddOrientedBox(
			[3]float64{stripeDist * cr, by + stripeDist*sr, 0.148},
			[3]float64{0.12, 0.194, 0.030}, 0, 0, roll,
		)

		// Counterweight spectacle casting on -X side holding glowing red & green lenses.
		specX := -0.20 * cr
		specY := by - 0.20*sr
		bs.castIron.AddOrientedBox([3]float64{specX, specY, 0.14}, [3]float64{0.28, 0.24, 0.03}, 0, 0, roll)
		bs.amberGlow.AddCylinderZ(specX-0.04, specY+0.05, 0.12, 0.175, 0.055, 12)
		bs.signalGreenGlow.AddCylinderZ(specX+0.04, specY-0.05, 0.12, 0.175, 0.055, 12)

		// Signal lamp housing with weather hood mounted beside the spectacle.
		bs.castIron.AddBox(-0.28, -0.06, by-0.11, by+0.13, -0.08, 0.10)
		bs.castIron.AddCylinderZ(-0.17, by+0.01, 0.08, 0.20, 0.075, 12)
		if clearAspect {
			bs.signalGreenGlow.AddSphere(-0.17, by+0.01, 0.16, 0.052, 0.052, 0.032, 10, 6)
		} else {
			bs.amberGlow.AddSphere(-0.17, by+0.01, 0.16, 0.052, 0.052, 0.032, 10, 6)
		}
	}
}

// 8. station-concourse: Assembled vintage railway platform vignette combining canopy bay, departure board, ticket booth, station clock, platform bench, luggage trolley, and signal semaphore.
func trnsBuildStationConcourse(bs *trnsBuilderSet, w, d, h float64, rng *trnsRNG) {
	hw, hd := w*0.5, d*0.5
	deckH := 0.20

	// Grand limestone concourse & platform deck with granite coping and tactile warning band.
	bs.limestoneMasonry.AddBox(-hw, hw, 0, deckH, -hd, hd-0.34)
	bs.graniteCurb.AddBox(-hw, hw, 0, deckH+0.018, hd-0.34, hd)
	bs.signalWhite.AddBox(-hw+0.12, hw-0.12, deckH+0.012, deckH+0.024, hd-0.54, hd-0.38)
	// Decorative dark granite inlaid paving border strips.
	bs.graniteCurb.AddBox(-hw+0.25, hw-0.25, deckH-0.01, deckH+0.008, -hd+0.22, -hd+0.36)

	// Overhead canopy bay covering the central concourse.
	var canopy trnsBuilderSet
	trnsBuildCanopyBay(&canopy, 5.80, 3.80, h-0.35, rng)
	trnsAppendSet(bs, &canopy, -0.35, 0.0, -0.45, 0, 1.0)

	// Split-flap departure board centered toward the back of the platform.
	var board trnsBuilderSet
	trnsBuildDepartureBoard(&board, 3.10, 0.68, 3.05, rng)
	trnsAppendSet(bs, &board, -0.35, deckH, -1.78, 0, 1.0)

	// Vintage ticket booth on the left side angled slightly inward.
	var booth trnsBuilderSet
	trnsBuildTicketBooth(&booth, 2.20, 1.65, 3.00, rng)
	trnsAppendSet(bs, &booth, -2.85, deckH, -0.85, 0.24, 1.0)

	// Grand double-faced station clock standing prominently near the front-right concourse.
	var clock trnsBuilderSet
	trnsBuildStationClock(&clock, 1.12, 0.72, 3.45, rng)
	trnsAppendSet(bs, &clock, 2.15, deckH, 0.55, -0.22, 1.0)

	// Wooden railway platform bench in the foreground left-center.
	var bench trnsBuilderSet
	trnsBuildPlatformBench(&bench, 2.15, 0.92, 0.98, rng)
	trnsAppendSet(bs, &bench, -0.85, deckH, 1.18, 0.0, 1.0)

	// Loaded brass porter's luggage trolley parked beside the bench & clock.
	var trolley trnsBuilderSet
	trnsBuildLuggageTrolley(&trolley, 1.32, 0.72, 1.82, rng)
	trnsAppendSet(bs, &trolley, 1.05, deckH, 1.32, -0.48, 1.0)

	// Semaphore railway signal standing at the far right platform end.
	var signal trnsBuilderSet
	trnsBuildSignalSemaphore(&signal, 1.55, 0.84, h, rng)
	trnsAppendSet(bs, &signal, 3.45, deckH, -0.95, -0.18, 1.0)
}

// BuildTrainstation generates a procedural vintage train station or railway platform prop asset
// as a multi-material NSGo Game Built model resting flush on Y = 0.
func BuildTrainstation(opts TrainstationOptions) (*scenemodel.Built, TrainstationReport, error) {
	norm, err := trnsNormalizeOptions(opts)
	if err != nil {
		return nil, TrainstationReport{}, err
	}

	rng := trnsNewRNG(norm.seed)
	var bs trnsBuilderSet

	switch norm.preset {
	case TrainstationTypeDepartureBoard:
		trnsBuildDepartureBoard(&bs, norm.defDims.Width, norm.defDims.Depth, norm.defDims.Height, rng)
	case TrainstationTypeTicketBooth:
		trnsBuildTicketBooth(&bs, norm.defDims.Width, norm.defDims.Depth, norm.defDims.Height, rng)
	case TrainstationTypeStationClock:
		trnsBuildStationClock(&bs, norm.defDims.Width, norm.defDims.Depth, norm.defDims.Height, rng)
	case TrainstationTypePlatformBench:
		trnsBuildPlatformBench(&bs, norm.defDims.Width, norm.defDims.Depth, norm.defDims.Height, rng)
	case TrainstationTypeLuggageTrolley:
		trnsBuildLuggageTrolley(&bs, norm.defDims.Width, norm.defDims.Depth, norm.defDims.Height, rng)
	case TrainstationTypeCanopyBay:
		trnsBuildCanopyBay(&bs, norm.defDims.Width, norm.defDims.Depth, norm.defDims.Height, rng)
	case TrainstationTypeSignalSemaphore:
		trnsBuildSignalSemaphore(&bs, norm.defDims.Width, norm.defDims.Depth, norm.defDims.Height, rng)
	case TrainstationTypeStationConcourse:
		trnsBuildStationConcourse(&bs, norm.defDims.Width, norm.defDims.Depth, norm.defDims.Height, rng)
	}

	sx := norm.width / norm.defDims.Width
	sy := norm.height / norm.defDims.Height
	sz := norm.depth / norm.defDims.Depth

	minY, _ := trnsBoundsY(&bs)
	dy := 0.0
	if !math.IsInf(minY, 0) {
		dy = -minY * sy
	}
	for _, b := range trnsAllBuilders(&bs) {
		b.ScaleShift(sx, sy, sz, dy)
	}

	pal := norm.palette
	type trnsSlot struct {
		name    string
		builder *trnsMeshBuilder
		mat     trnsMatDef
	}
	slots := []trnsSlot{
		{name: "cast_iron", builder: &bs.castIron, mat: pal.castIron},
		{name: "brushed_brass", builder: &bs.brushedBrass, mat: pal.brushedBrass},
		{name: "oak_wood", builder: &bs.oakWood, mat: pal.oakWood},
		{name: "trim_wood", builder: &bs.trimWood, mat: pal.trimWood},
		{name: "limestone_masonry", builder: &bs.limestoneMasonry, mat: pal.limestoneMasonry},
		{name: "granite_curb", builder: &bs.graniteCurb, mat: pal.graniteCurb},
		{name: "splitflap_black", builder: &bs.splitflapBlack, mat: pal.splitflapBlack},
		{name: "amber_glow", builder: &bs.amberGlow, mat: pal.amberGlow},
		{name: "clock_face_glow", builder: &bs.clockFaceGlow, mat: pal.clockFaceGlow},
		{name: "frosted_glass", builder: &bs.frostedGlass, mat: pal.frostedGlass},
		{name: "leather_brown", builder: &bs.leatherBrown, mat: pal.leatherBrown},
		{name: "leather_crimson", builder: &bs.leatherCrimson, mat: pal.leatherCrimson},
		{name: "signal_red", builder: &bs.signalRed, mat: pal.signalRed},
		{name: "signal_white", builder: &bs.signalWhite, mat: pal.signalWhite},
		{name: "signal_green_glow", builder: &bs.signalGreenGlow, mat: pal.signalGreenGlow},
	}

	var (
		parts       []scenemodel.Part
		usedMats    []string
		totalVerts  int
		totalTris   int
		hasUVs      = true
		hasTangents = true
		hasEmissive = false
		bounds      = scenecore4.Box{
			Min: [3]float64{math.Inf(1), math.Inf(1), math.Inf(1)},
			Max: [3]float64{math.Inf(-1), math.Inf(-1), math.Inf(-1)},
		}
	)

	nextID := uint32(1)
	for _, sl := range slots {
		if len(sl.builder.Pos) == 0 || len(sl.builder.Idx) == 0 {
			continue
		}
		mesh := sceneuvupright.Mesh(render3d.Mesh{
			Positions: sl.builder.Pos,
			Normals:   sl.builder.Nrm,
			UVs:       sl.builder.Uv,
			Indices:   authorwinding.FaceOutward(sl.builder.Pos, sl.builder.Nrm, sl.builder.Idx),
		})
		if len(mesh.UVs) != len(mesh.Positions) {
			hasUVs = false
		}
		if err := sceneuvpack.RegeneratePartTangents(&mesh); err != nil {
			return nil, TrainstationReport{}, fmt.Errorf("scene: trainstation %s %s tangents: %w", norm.preset, sl.name, err)
		}
		if len(mesh.Tangents) != len(mesh.Positions) {
			hasTangents = false
		}
		for _, p := range mesh.Positions {
			bounds.Min[0] = min(bounds.Min[0], float64(p.X))
			bounds.Min[1] = min(bounds.Min[1], float64(p.Y))
			bounds.Min[2] = min(bounds.Min[2], float64(p.Z))
			bounds.Max[0] = max(bounds.Max[0], float64(p.X))
			bounds.Max[1] = max(bounds.Max[1], float64(p.Y))
			bounds.Max[2] = max(bounds.Max[2], float64(p.Z))
		}
		if sl.mat.emissive.X > 0 || sl.mat.emissive.Y > 0 || sl.mat.emissive.Z > 0 {
			hasEmissive = true
		}

		mat := scenemodel.Material{
			Name:        sl.name,
			BaseColor:   sl.mat.color,
			Roughness:   sl.mat.roughness,
			Metallic:    sl.mat.metallic,
			Emissive:    sl.mat.emissive,
			AlphaMode:   sl.mat.alphaMode,
			DoubleSided: sl.mat.doubleSided,
		}
		parts = append(parts, scenemodel.Part{
			Mesh:       mesh,
			MeshID:     nextID,
			MaterialID: nextID,
			Material:   mat,
		})
		usedMats = append(usedMats, sl.name)
		totalVerts += len(mesh.Positions)
		totalTris += len(mesh.Indices) / 3
		nextID++
	}

	if len(parts) == 0 {
		return nil, TrainstationReport{}, fmt.Errorf("scene: trainstation %q produced no geometry", norm.preset)
	}

	nodeName := "trainstation_" + strings.ReplaceAll(norm.preset, "-", "_")
	layerRoot := scene3d.NewNode("main")
	meshNode := scene3d.NewNode(nodeName)
	if err := layerRoot.AddChild(meshNode); err != nil {
		return nil, TrainstationReport{}, err
	}

	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": layerRoot},
		Objects: map[string]*scene3d.Node{nodeName: meshNode},
		Drawables: []*scenemodel.Drawable{{
			Node:   meshNode,
			Object: nodeName,
			Parts:  parts,
		}},
		Meshes:    len(parts),
		Materials: len(parts),
	}

	report := TrainstationReport{
		Type:        norm.preset,
		Style:       norm.style,
		Width:       scenescatter.Round6(bounds.Max[0] - bounds.Min[0]),
		Depth:       scenescatter.Round6(bounds.Max[2] - bounds.Min[2]),
		Height:      scenescatter.Round6(bounds.Max[1] - bounds.Min[1]),
		Seed:        norm.seed,
		Vertices:    totalVerts,
		Triangles:   totalTris,
		Materials:   usedMats,
		Bounds:      bounds,
		HasUVs:      hasUVs,
		HasTangents: hasTangents,
		HasEmissive: hasEmissive,
	}
	return built, report, nil
}

// BuildTrainstationSceneDoc builds an NSGo Game v4 SceneDoc showcasing the generated vintage train station
// GLB asset under grand concourse skylight and warm platform lantern lighting.
func BuildTrainstationSceneDoc(glbRelPath string, report TrainstationReport) *sceneformat.SceneDoc {
	pal, ok := trnsResolvePalette(report.Style)
	if !ok {
		pal, _ = trnsResolvePalette(DefaultTrainstationStyle)
	}

	cx := 0.5 * (report.Bounds.Min[0] + report.Bounds.Max[0])
	cy := 0.5 * (report.Bounds.Min[1] + report.Bounds.Max[1])
	cz := 0.5 * (report.Bounds.Min[2] + report.Bounds.Max[2])

	spanX := max(0.5, report.Bounds.Max[0]-report.Bounds.Min[0])
	spanY := max(0.5, report.Bounds.Max[1]-report.Bounds.Min[1])
	spanZ := max(0.5, report.Bounds.Max[2]-report.Bounds.Min[2])
	radius := 0.5 * math.Sqrt(spanX*spanX+spanY*spanY+spanZ*spanZ)
	dist := max(2.4, radius*2.55)

	az := 0.48
	el := 0.24
	camX := cx + dist*math.Sin(az)*math.Cos(el)
	camY := max(1.0, cy+dist*math.Sin(el))
	camZ := cz + dist*math.Cos(az)*math.Cos(el)
	camPitch, camYaw := trnsLookAtEuler(camX, camY, camZ, cx, cy, cz)

	fov := float32(44)
	near := float32(0.05)
	far := float32(max(120.0, dist*12.0))

	ambInt := pal.ambInt
	iblInt := pal.iblInt
	expVal := pal.exposure
	fogDensity := pal.fogDensity
	fogMaxOp := float32(0.75)

	keyInt := pal.keyInt
	rimInt := pal.rimInt
	pointInt := pal.pointInt

	modelID := "trainstation_" + strings.ReplaceAll(report.Type, "-", "_")

	objects := []sceneformat.ObjectDoc{
		{
			ID:   "hero_cam",
			Name: "Hero Camera",
			X:    trnsRoundF32(camX),
			Y:    trnsRoundF32(camY),
			PosZ: trnsRoundF32(camZ),
			RotX: trnsRoundF32(camPitch),
			RotY: trnsRoundF32(camYaw),
			Camera: &sceneformat.Camera3DDoc{
				FOV:     &fov,
				Near:    &near,
				Far:     &far,
				Current: true,
			},
		},
		{
			ID:   "concourse_key",
			Name: "Concourse Skylight Key",
			X:    trnsRoundF32(cx - dist*0.58),
			Y:    trnsRoundF32(cy + dist*1.08),
			PosZ: trnsRoundF32(cz + dist*0.62),
			RotX: -0.74,
			RotY: -0.48,
			Light: &sceneformat.LightDoc{
				Kind:      sceneformat.LightDirectional,
				Color:     pal.keyHex,
				Intensity: &keyInt,
				Shadows:   true,
			},
		},
		{
			ID:   "platform_rim",
			Name: "Platform Canopy Rim",
			X:    trnsRoundF32(cx + dist*0.74),
			Y:    trnsRoundF32(cy + dist*0.46),
			PosZ: trnsRoundF32(cz - dist*0.72),
			RotX: -0.32,
			RotY: 2.34,
			Light: &sceneformat.LightDoc{
				Kind:      sceneformat.LightDirectional,
				Color:     pal.rimHex,
				Intensity: &rimInt,
			},
		},
		{
			ID:   "lantern_accent",
			Name: "Platform Globe Lantern",
			X:    trnsRoundF32(cx + spanX*0.22),
			Y:    trnsRoundF32(max(1.6, spanY*0.70)),
			PosZ: trnsRoundF32(cz + spanZ*0.24),
			Light: &sceneformat.LightDoc{
				Kind:      sceneformat.LightPoint,
				Color:     pal.pointHex,
				Intensity: &pointInt,
				Range:     trnsRoundF32(max(6.5, radius*3.4)),
			},
		},
		{
			ID:    modelID,
			Name:  "Trainstation " + report.Type,
			Model: glbRelPath,
		},
	}

	return &sceneformat.SceneDoc{
		Version: sceneformat.CurrentVersion,
		Name:    "Vintage Train Station - " + report.Type,
		Environment: &sceneformat.EnvironmentDoc{
			Sky: &sceneformat.SkyDoc{
				Kind:    "gradient",
				Zenith:  pal.skyZenith,
				Horizon: pal.skyHorizon,
				Ground:  pal.skyGround,
			},
			AmbientColor:     pal.ambientHex,
			AmbientIntensity: &ambInt,
			IBLIntensity:     &iblInt,
			Fog: &sceneformat.FogDoc{
				Mode:          sceneformat.FogExp2,
				Color:         pal.fogHex,
				Density:       fogDensity,
				MaxOpacity:    &fogMaxOp,
				HeightEnabled: true,
				HeightBase:    0,
				HeightFalloff: 0.22,
				HeightDensity: fogDensity,
			},
			Tonemapping: "aces",
			Exposure:    &expVal,
		},
		Layers: []sceneformat.LayerDoc{
			{
				Name:    "main",
				Objects: objects,
			},
		},
	}
}

// BuildTrainstationSceneYAML builds, validates, and encodes the companion NSGo Game v4
// `.scene.yaml` for a generated vintage train station or railway platform prop asset.
func BuildTrainstationSceneYAML(glbRelPath string, report TrainstationReport) ([]byte, error) {
	doc := BuildTrainstationSceneDoc(glbRelPath, report)
	if err := sceneformat.Validate(doc); err != nil {
		return nil, fmt.Errorf("scene: validate trainstation scene: %w", err)
	}
	raw, err := sceneformat.Encode(doc)
	if err != nil {
		return nil, fmt.Errorf("scene: encode trainstation scene: %w", err)
	}
	return raw, nil
}

func trnsLookAtEuler(cx, cy, cz, tx, ty, tz float64) (pitch, yaw float64) {
	dx, dy, dz := tx-cx, ty-cy, tz-cz
	dist := math.Sqrt(dx*dx + dy*dy + dz*dz)
	if dist < 1e-9 {
		return 0, 0
	}
	ux, uy, uz := dx/dist, dy/dist, dz/dist
	pitch = math.Asin(trnsClamp(uy, -1, 1))
	yaw = math.Atan2(-ux, -uz)
	return pitch, yaw
}

func trnsRoundF32(v float64) float32 {
	r := math.Round(v*10000) / 10000
	if r == 0 {
		return 0
	}
	return float32(r)
}
