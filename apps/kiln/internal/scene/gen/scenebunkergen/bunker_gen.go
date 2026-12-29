package scenebunkergen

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

// Supported procedural underground fallout bunker and military command vault prop presets for BuildBunker.
const (
	BunkerTypeBlastDoor     = "blast-door"
	BunkerTypeAirlockHatch  = "airlock-hatch"
	BunkerTypeCommsConsole  = "comms-console"
	BunkerTypeSupplyRack    = "supply-rack"
	BunkerTypeGeneratorUnit = "generator-unit"
	BunkerTypeBunkAlcove    = "bunk-alcove"
	BunkerTypeVentDuct      = "vent-duct"
	BunkerTypeCommandBunker = "command-bunker"
)

// Supported material and lighting styles for BuildBunker.
const (
	BunkerStyleColdwarOlive = "coldwar-olive"
	BunkerStyleVaultCobalt  = "vault-cobalt"
	BunkerStyleConcreteRust = "concrete-rust"
	BunkerStyleRedAlert     = "red-alert"
)

// Default parameters for procedural underground bunker and command vault prop generation.
const (
	DefaultBunkerType  = BunkerTypeBlastDoor
	DefaultBunkerStyle = BunkerStyleColdwarOlive
	DefaultBunkerSeed  = int64(1)
)

// BunkerTypes returns all 8 supported bunker preset names in canonical order.
func BunkerTypes() []string {
	return []string{
		BunkerTypeBlastDoor,
		BunkerTypeAirlockHatch,
		BunkerTypeCommsConsole,
		BunkerTypeSupplyRack,
		BunkerTypeGeneratorUnit,
		BunkerTypeBunkAlcove,
		BunkerTypeVentDuct,
		BunkerTypeCommandBunker,
	}
}

// BunkerStyles returns all 4 supported bunker material style names in canonical order.
func BunkerStyles() []string {
	return []string{
		BunkerStyleColdwarOlive,
		BunkerStyleVaultCobalt,
		BunkerStyleConcreteRust,
		BunkerStyleRedAlert,
	}
}

// BunkerOptions configures procedural underground fallout bunker and military command vault prop generation.
// Generated assets rest flush on Y = 0 with deterministic geometry, UVs, outward unit normals,
// tangents, and multi-material PBR slots.
type BunkerOptions struct {
	Type   string  `json:"type,omitempty"`
	Style  string  `json:"style,omitempty"`
	Width  float64 `json:"width,omitempty"`
	Depth  float64 `json:"depth,omitempty"`
	Height float64 `json:"height,omitempty"`
	Seed   int64   `json:"seed,omitempty"`
}

// BunkerReport summarizes a generated procedural bunker or military command vault asset.
type BunkerReport struct {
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

type bnkrMatDef struct {
	Color     math3d.Vec4 `json:"-" yaml:"-" xml:"-"`
	Roughness float32     `json:"-" yaml:"-" xml:"-"`
	Metallic  float32     `json:"-" yaml:"-" xml:"-"`
	Emissive  math3d.Vec3 `json:"-" yaml:"-" xml:"-"`
}

type bnkrPalette struct {
	concrete     bnkrMatDef
	armorSteel   bnkrMatDef
	olivePaint   bnkrMatDef
	hazardYellow bnkrMatDef
	galvanized   bnkrMatDef
	darkIron     bnkrMatDef
	chromeSteel  bnkrMatDef
	canvasCloth  bnkrMatDef
	medWhite     bnkrMatDef
	armoredGlass bnkrMatDef
	crtGreen     bnkrMatDef
	alarmBeacon  bnkrMatDef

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

type bnkrDefaults struct {
	Width  float64 `json:"-" yaml:"-" xml:"-"`
	Depth  float64 `json:"-" yaml:"-" xml:"-"`
	Height float64 `json:"-" yaml:"-" xml:"-"`
}

func bnkrDefaultDims(preset string) (bnkrDefaults, bool) {
	switch preset {
	case BunkerTypeBlastDoor:
		return bnkrDefaults{Width: 4.40, Depth: 1.60, Height: 3.60}, true
	case BunkerTypeAirlockHatch:
		return bnkrDefaults{Width: 2.20, Depth: 1.10, Height: 2.65}, true
	case BunkerTypeCommsConsole:
		return bnkrDefaults{Width: 2.60, Depth: 1.25, Height: 1.85}, true
	case BunkerTypeSupplyRack:
		return bnkrDefaults{Width: 2.60, Depth: 0.95, Height: 2.25}, true
	case BunkerTypeGeneratorUnit:
		return bnkrDefaults{Width: 2.80, Depth: 1.45, Height: 1.95}, true
	case BunkerTypeBunkAlcove:
		return bnkrDefaults{Width: 2.75, Depth: 1.55, Height: 2.45}, true
	case BunkerTypeVentDuct:
		return bnkrDefaults{Width: 2.90, Depth: 1.50, Height: 2.35}, true
	case BunkerTypeCommandBunker:
		return bnkrDefaults{Width: 11.60, Depth: 9.80, Height: 4.10}, true
	default:
		return bnkrDefaults{}, false
	}
}

func bnkrResolvePalette(style string) (bnkrPalette, bool) {
	switch style {
	case BunkerStyleColdwarOlive:
		return bnkrPalette{
			concrete:     bnkrMatDef{Color: math3d.Vec4{X: 0.44, Y: 0.45, Z: 0.43, W: 1}, Roughness: 0.90, Metallic: 0.02},
			armorSteel:   bnkrMatDef{Color: math3d.Vec4{X: 0.23, Y: 0.26, Z: 0.28, W: 1}, Roughness: 0.48, Metallic: 0.82},
			olivePaint:   bnkrMatDef{Color: math3d.Vec4{X: 0.26, Y: 0.31, Z: 0.21, W: 1}, Roughness: 0.62, Metallic: 0.18},
			hazardYellow: bnkrMatDef{Color: math3d.Vec4{X: 0.86, Y: 0.66, Z: 0.10, W: 1}, Roughness: 0.54, Metallic: 0.08},
			galvanized:   bnkrMatDef{Color: math3d.Vec4{X: 0.58, Y: 0.61, Z: 0.63, W: 1}, Roughness: 0.42, Metallic: 0.78},
			darkIron:     bnkrMatDef{Color: math3d.Vec4{X: 0.13, Y: 0.14, Z: 0.15, W: 1}, Roughness: 0.72, Metallic: 0.46},
			chromeSteel:  bnkrMatDef{Color: math3d.Vec4{X: 0.78, Y: 0.80, Z: 0.82, W: 1}, Roughness: 0.22, Metallic: 0.92},
			canvasCloth:  bnkrMatDef{Color: math3d.Vec4{X: 0.42, Y: 0.40, Z: 0.31, W: 1}, Roughness: 0.92, Metallic: 0.0},
			medWhite:     bnkrMatDef{Color: math3d.Vec4{X: 0.84, Y: 0.83, Z: 0.78, W: 1}, Roughness: 0.56, Metallic: 0.04},
			armoredGlass: bnkrMatDef{Color: math3d.Vec4{X: 0.22, Y: 0.34, Z: 0.32, W: 0.82}, Roughness: 0.14, Metallic: 0.08},
			crtGreen:     bnkrMatDef{Color: math3d.Vec4{X: 0.16, Y: 0.88, Z: 0.38, W: 1}, Roughness: 0.18, Metallic: 0.0, Emissive: math3d.Vec3{X: 0.24, Y: 1.65, Z: 0.55}},
			alarmBeacon:  bnkrMatDef{Color: math3d.Vec4{X: 0.98, Y: 0.62, Z: 0.16, W: 1}, Roughness: 0.20, Metallic: 0.0, Emissive: math3d.Vec3{X: 1.90, Y: 0.92, Z: 0.18}},
			skyZenith:    "#1b2024",
			skyHorizon:   "#2e3538",
			skyGround:    "#171a1c",
			ambientHex:   "#8a968c",
			fogHex:       "#2b3230",
			keyHex:       "#e8efd8",
			rimHex:       "#7da094",
			pointHex:     "#ffae42",
			ambInt:       0.42,
			iblInt:       0.45,
			keyInt:       1.85,
			rimInt:       0.65,
			pointInt:     1.95,
			fogDensity:   0.018,
			exposure:     1.02,
		}, true
	case BunkerStyleVaultCobalt:
		return bnkrPalette{
			concrete:     bnkrMatDef{Color: math3d.Vec4{X: 0.54, Y: 0.56, Z: 0.58, W: 1}, Roughness: 0.84, Metallic: 0.02},
			armorSteel:   bnkrMatDef{Color: math3d.Vec4{X: 0.26, Y: 0.32, Z: 0.40, W: 1}, Roughness: 0.40, Metallic: 0.86},
			olivePaint:   bnkrMatDef{Color: math3d.Vec4{X: 0.14, Y: 0.29, Z: 0.56, W: 1}, Roughness: 0.48, Metallic: 0.22},
			hazardYellow: bnkrMatDef{Color: math3d.Vec4{X: 0.94, Y: 0.76, Z: 0.12, W: 1}, Roughness: 0.46, Metallic: 0.10},
			galvanized:   bnkrMatDef{Color: math3d.Vec4{X: 0.66, Y: 0.70, Z: 0.74, W: 1}, Roughness: 0.36, Metallic: 0.82},
			darkIron:     bnkrMatDef{Color: math3d.Vec4{X: 0.15, Y: 0.17, Z: 0.21, W: 1}, Roughness: 0.64, Metallic: 0.52},
			chromeSteel:  bnkrMatDef{Color: math3d.Vec4{X: 0.84, Y: 0.87, Z: 0.90, W: 1}, Roughness: 0.18, Metallic: 0.94},
			canvasCloth:  bnkrMatDef{Color: math3d.Vec4{X: 0.32, Y: 0.38, Z: 0.48, W: 1}, Roughness: 0.88, Metallic: 0.0},
			medWhite:     bnkrMatDef{Color: math3d.Vec4{X: 0.90, Y: 0.91, Z: 0.92, W: 1}, Roughness: 0.48, Metallic: 0.05},
			armoredGlass: bnkrMatDef{Color: math3d.Vec4{X: 0.24, Y: 0.44, Z: 0.54, W: 0.78}, Roughness: 0.12, Metallic: 0.08},
			crtGreen:     bnkrMatDef{Color: math3d.Vec4{X: 0.18, Y: 0.92, Z: 0.68, W: 1}, Roughness: 0.16, Metallic: 0.0, Emissive: math3d.Vec3{X: 0.22, Y: 1.75, Z: 1.15}},
			alarmBeacon:  bnkrMatDef{Color: math3d.Vec4{X: 1.00, Y: 0.78, Z: 0.22, W: 1}, Roughness: 0.18, Metallic: 0.0, Emissive: math3d.Vec3{X: 2.05, Y: 1.38, Z: 0.28}},
			skyZenith:    "#182230",
			skyHorizon:   "#2d3e52",
			skyGround:    "#151c24",
			ambientHex:   "#98b0c8",
			fogHex:       "#263342",
			keyHex:       "#e6f2ff",
			rimHex:       "#78b4e6",
			pointHex:     "#ffca4a",
			ambInt:       0.48,
			iblInt:       0.52,
			keyInt:       2.05,
			rimInt:       0.72,
			pointInt:     1.85,
			fogDensity:   0.014,
			exposure:     1.04,
		}, true
	case BunkerStyleConcreteRust:
		return bnkrPalette{
			concrete:     bnkrMatDef{Color: math3d.Vec4{X: 0.38, Y: 0.36, Z: 0.33, W: 1}, Roughness: 0.94, Metallic: 0.02},
			armorSteel:   bnkrMatDef{Color: math3d.Vec4{X: 0.34, Y: 0.23, Z: 0.18, W: 1}, Roughness: 0.72, Metallic: 0.62},
			olivePaint:   bnkrMatDef{Color: math3d.Vec4{X: 0.36, Y: 0.33, Z: 0.24, W: 1}, Roughness: 0.78, Metallic: 0.12},
			hazardYellow: bnkrMatDef{Color: math3d.Vec4{X: 0.68, Y: 0.48, Z: 0.14, W: 1}, Roughness: 0.74, Metallic: 0.06},
			galvanized:   bnkrMatDef{Color: math3d.Vec4{X: 0.48, Y: 0.46, Z: 0.42, W: 1}, Roughness: 0.62, Metallic: 0.64},
			darkIron:     bnkrMatDef{Color: math3d.Vec4{X: 0.18, Y: 0.14, Z: 0.12, W: 1}, Roughness: 0.82, Metallic: 0.42},
			chromeSteel:  bnkrMatDef{Color: math3d.Vec4{X: 0.62, Y: 0.59, Z: 0.54, W: 1}, Roughness: 0.38, Metallic: 0.80},
			canvasCloth:  bnkrMatDef{Color: math3d.Vec4{X: 0.48, Y: 0.42, Z: 0.32, W: 1}, Roughness: 0.94, Metallic: 0.0},
			medWhite:     bnkrMatDef{Color: math3d.Vec4{X: 0.74, Y: 0.70, Z: 0.62, W: 1}, Roughness: 0.72, Metallic: 0.02},
			armoredGlass: bnkrMatDef{Color: math3d.Vec4{X: 0.28, Y: 0.32, Z: 0.26, W: 0.85}, Roughness: 0.24, Metallic: 0.06},
			crtGreen:     bnkrMatDef{Color: math3d.Vec4{X: 0.28, Y: 0.76, Z: 0.32, W: 1}, Roughness: 0.22, Metallic: 0.0, Emissive: math3d.Vec3{X: 0.34, Y: 1.32, Z: 0.38}},
			alarmBeacon:  bnkrMatDef{Color: math3d.Vec4{X: 0.90, Y: 0.44, Z: 0.12, W: 1}, Roughness: 0.26, Metallic: 0.0, Emissive: math3d.Vec3{X: 1.65, Y: 0.62, Z: 0.14}},
			skyZenith:    "#1f1c19",
			skyHorizon:   "#36302a",
			skyGround:    "#191614",
			ambientHex:   "#9c8e7c",
			fogHex:       "#342e28",
			keyHex:       "#f0dfc4",
			rimHex:       "#a88b6e",
			pointHex:     "#e88a38",
			ambInt:       0.38,
			iblInt:       0.40,
			keyInt:       1.70,
			rimInt:       0.58,
			pointInt:     2.05,
			fogDensity:   0.024,
			exposure:     0.98,
		}, true
	case BunkerStyleRedAlert:
		return bnkrPalette{
			concrete:     bnkrMatDef{Color: math3d.Vec4{X: 0.28, Y: 0.29, Z: 0.31, W: 1}, Roughness: 0.88, Metallic: 0.04},
			armorSteel:   bnkrMatDef{Color: math3d.Vec4{X: 0.16, Y: 0.18, Z: 0.20, W: 1}, Roughness: 0.44, Metallic: 0.86},
			olivePaint:   bnkrMatDef{Color: math3d.Vec4{X: 0.22, Y: 0.24, Z: 0.24, W: 1}, Roughness: 0.56, Metallic: 0.24},
			hazardYellow: bnkrMatDef{Color: math3d.Vec4{X: 0.78, Y: 0.16, Z: 0.12, W: 1}, Roughness: 0.50, Metallic: 0.12},
			galvanized:   bnkrMatDef{Color: math3d.Vec4{X: 0.46, Y: 0.49, Z: 0.52, W: 1}, Roughness: 0.42, Metallic: 0.80},
			darkIron:     bnkrMatDef{Color: math3d.Vec4{X: 0.10, Y: 0.11, Z: 0.12, W: 1}, Roughness: 0.68, Metallic: 0.52},
			chromeSteel:  bnkrMatDef{Color: math3d.Vec4{X: 0.74, Y: 0.76, Z: 0.79, W: 1}, Roughness: 0.20, Metallic: 0.92},
			canvasCloth:  bnkrMatDef{Color: math3d.Vec4{X: 0.28, Y: 0.28, Z: 0.29, W: 1}, Roughness: 0.90, Metallic: 0.0},
			medWhite:     bnkrMatDef{Color: math3d.Vec4{X: 0.80, Y: 0.78, Z: 0.76, W: 1}, Roughness: 0.54, Metallic: 0.05},
			armoredGlass: bnkrMatDef{Color: math3d.Vec4{X: 0.30, Y: 0.18, Z: 0.18, W: 0.80}, Roughness: 0.14, Metallic: 0.08},
			crtGreen:     bnkrMatDef{Color: math3d.Vec4{X: 0.22, Y: 0.96, Z: 0.44, W: 1}, Roughness: 0.16, Metallic: 0.0, Emissive: math3d.Vec3{X: 0.28, Y: 1.95, Z: 0.62}},
			alarmBeacon:  bnkrMatDef{Color: math3d.Vec4{X: 0.98, Y: 0.14, Z: 0.10, W: 1}, Roughness: 0.18, Metallic: 0.0, Emissive: math3d.Vec3{X: 2.55, Y: 0.24, Z: 0.14}},
			skyZenith:    "#180d0e",
			skyHorizon:   "#2e181a",
			skyGround:    "#140b0c",
			ambientHex:   "#8c5a5c",
			fogHex:       "#2a1719",
			keyHex:       "#ffd4cc",
			rimHex:       "#d44848",
			pointHex:     "#ff2e24",
			ambInt:       0.32,
			iblInt:       0.36,
			keyInt:       1.45,
			rimInt:       0.85,
			pointInt:     2.65,
			fogDensity:   0.022,
			exposure:     1.00,
		}, true
	default:
		return bnkrPalette{}, false
	}
}

type bnkrResolvedOpts struct {
	preset  string
	style   string
	palette bnkrPalette
	defDims bnkrDefaults
	width   float64
	depth   float64
	height  float64
	seed    int64
}

func bnkrResolveOptions(opts BunkerOptions) (bnkrResolvedOpts, error) {
	preset := strings.ToLower(strings.TrimSpace(opts.Type))
	if preset == "" {
		preset = DefaultBunkerType
	}
	defDims, ok := bnkrDefaultDims(preset)
	if !ok {
		return bnkrResolvedOpts{}, fmt.Errorf("scene: unsupported bunker type %q (want one of: %s)", opts.Type, strings.Join(BunkerTypes(), ", "))
	}

	style := strings.ToLower(strings.TrimSpace(opts.Style))
	if style == "" {
		style = DefaultBunkerStyle
	}
	pal, ok := bnkrResolvePalette(style)
	if !ok {
		return bnkrResolvedOpts{}, fmt.Errorf("scene: unsupported bunker style %q (want one of: %s)", opts.Style, strings.Join(BunkerStyles(), ", "))
	}

	if opts.Width < 0 || math.IsNaN(opts.Width) || math.IsInf(opts.Width, 0) {
		return bnkrResolvedOpts{}, fmt.Errorf("scene: bunker width must be non-negative, got %v", opts.Width)
	}
	if opts.Depth < 0 || math.IsNaN(opts.Depth) || math.IsInf(opts.Depth, 0) {
		return bnkrResolvedOpts{}, fmt.Errorf("scene: bunker depth must be non-negative, got %v", opts.Depth)
	}
	if opts.Height < 0 || math.IsNaN(opts.Height) || math.IsInf(opts.Height, 0) {
		return bnkrResolvedOpts{}, fmt.Errorf("scene: bunker height must be non-negative, got %v", opts.Height)
	}

	w := opts.Width
	if w == 0 {
		w = defDims.Width
	}
	d := opts.Depth
	if d == 0 {
		d = defDims.Depth
	}
	h := opts.Height
	if h == 0 {
		h = defDims.Height
	}

	seed := opts.Seed
	if seed == 0 {
		seed = DefaultBunkerSeed
	}

	return bnkrResolvedOpts{
		preset:  preset,
		style:   style,
		palette: pal,
		defDims: defDims,
		width:   w,
		depth:   d,
		height:  h,
		seed:    seed,
	}, nil
}

// Deterministic xorshift64* PRNG for bunker procedural variations.
type bnkrRNG struct {
	state uint64
}

func bnkrNewRNG(seed int64) *bnkrRNG {
	s := uint64(seed) ^ 0x6a09e667f3bcc909
	if s == 0 {
		s = 0x9e3779b97f4a7c15
	}
	return &bnkrRNG{state: s}
}

func (r *bnkrRNG) NextU64() uint64 {
	x := r.state
	x ^= x >> 12
	x ^= x << 25
	x ^= x >> 27
	r.state = x
	return x * 0x2545f4914f6cdd1d
}

func (r *bnkrRNG) NextF() float64 {
	return float64(r.NextU64()>>11) / float64(uint64(1)<<53)
}

func (r *bnkrRNG) RangeF(lo, hi float64) float64 {
	return lo + (hi-lo)*r.NextF()
}

// bnkrMeshBuilder accumulates indexed triangle geometry with world-scale UVs and outward unit normals.
type bnkrMeshBuilder struct {
	Pos []math3d.Vec3 `json:"-" yaml:"-" xml:"-"`
	Nrm []math3d.Vec3 `json:"-" yaml:"-" xml:"-"`
	Uv  []math3d.Vec2 `json:"-" yaml:"-" xml:"-"`
	Idx []uint32      `json:"-" yaml:"-" xml:"-"`
}

func bnkrNormalize3(v [3]float64) [3]float64 {
	l := math.Sqrt(v[0]*v[0] + v[1]*v[1] + v[2]*v[2])
	if l < 1e-12 {
		return [3]float64{0, 1, 0}
	}
	return [3]float64{v[0] / l, v[1] / l, v[2] / l}
}

func bnkrCross3(a, b [3]float64) [3]float64 {
	return [3]float64{
		a[1]*b[2] - a[2]*b[1],
		a[2]*b[0] - a[0]*b[2],
		a[0]*b[1] - a[1]*b[0],
	}
}

func bnkrSub3(a, b [3]float64) [3]float64 {
	return [3]float64{a[0] - b[0], a[1] - b[1], a[2] - b[2]}
}

func bnkrClamp(v, lo, hi float64) float64 {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

func bnkrTriplanarUV(p, n [3]float64) math3d.Vec2 {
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

func (b *bnkrMeshBuilder) AddVertex(p, n [3]float64, uv math3d.Vec2) uint32 {
	id := uint32(len(b.Pos))
	b.Pos = append(b.Pos, math3d.Vec3{X: float32(p[0]), Y: float32(p[1]), Z: float32(p[2])})
	b.Nrm = append(b.Nrm, math3d.Vec3{X: float32(n[0]), Y: float32(n[1]), Z: float32(n[2])})
	b.Uv = append(b.Uv, uv)
	return id
}

func (b *bnkrMeshBuilder) AddTri(p0, p1, p2, n [3]float64) {
	nn := bnkrNormalize3(n)
	i0 := b.AddVertex(p0, nn, bnkrTriplanarUV(p0, nn))
	i1 := b.AddVertex(p1, nn, bnkrTriplanarUV(p1, nn))
	i2 := b.AddVertex(p2, nn, bnkrTriplanarUV(p2, nn))
	b.Idx = append(b.Idx, i0, i1, i2)
}

func (b *bnkrMeshBuilder) AddQuad(p0, p1, p2, p3, n [3]float64) {
	nn := bnkrNormalize3(n)
	i0 := b.AddVertex(p0, nn, bnkrTriplanarUV(p0, nn))
	i1 := b.AddVertex(p1, nn, bnkrTriplanarUV(p1, nn))
	i2 := b.AddVertex(p2, nn, bnkrTriplanarUV(p2, nn))
	i3 := b.AddVertex(p3, nn, bnkrTriplanarUV(p3, nn))
	b.Idx = append(b.Idx, i0, i1, i2, i0, i2, i3)
}

func (b *bnkrMeshBuilder) AddBox(x0, x1, y0, y1, z0, z1 float64) {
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

func (b *bnkrMeshBuilder) AddOrientedBox(center, size [3]float64, pitch, yaw, roll float64) {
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

func (b *bnkrMeshBuilder) AddCylinderY(cx, cz, y0, y1, rBot, rTop float64, segs int) {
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

		n0 := bnkrNormalize3([3]float64{c0, slope, s0})
		n1 := bnkrNormalize3([3]float64{c1, slope, s1})

		if rBot > 1e-7 && rTop > 1e-7 {
			i0 := b.AddVertex(pb0, n0, bnkrTriplanarUV(pb0, n0))
			i1 := b.AddVertex(pt0, n0, bnkrTriplanarUV(pt0, n0))
			i2 := b.AddVertex(pt1, n1, bnkrTriplanarUV(pt1, n1))
			i3 := b.AddVertex(pb1, n1, bnkrTriplanarUV(pb1, n1))
			b.Idx = append(b.Idx, i0, i1, i2, i0, i2, i3)
		} else if rBot > 1e-7 {
			nm := bnkrNormalize3([3]float64{0.5 * (c0 + c1), slope, 0.5 * (s0 + s1)})
			b.AddTri(pb0, pt0, pb1, nm)
		} else {
			nm := bnkrNormalize3([3]float64{0.5 * (c0 + c1), slope, 0.5 * (s0 + s1)})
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

func (b *bnkrMeshBuilder) AddCylinderSegment(p0, p1 [3]float64, r0, r1 float64, segs int) {
	axis := bnkrSub3(p1, p0)
	length := math.Sqrt(axis[0]*axis[0] + axis[1]*axis[1] + axis[2]*axis[2])
	if length < 1e-7 || (r0 <= 1e-7 && r1 <= 1e-7) || segs < 3 {
		return
	}
	dir := [3]float64{axis[0] / length, axis[1] / length, axis[2] / length}
	up := [3]float64{0, 1, 0}
	if math.Abs(dir[1]) > 0.92 {
		up = [3]float64{1, 0, 0}
	}
	uAxis := bnkrNormalize3(bnkrCross3(up, dir))
	vAxis := bnkrNormalize3(bnkrCross3(dir, uAxis))
	slope := (r0 - r1) / length

	ringPt := func(base [3]float64, r, ang float64) ([3]float64, [3]float64) {
		ca, sa := math.Cos(ang), math.Sin(ang)
		rad := [3]float64{
			ca*uAxis[0] + sa*vAxis[0],
			ca*uAxis[1] + sa*vAxis[1],
			ca*uAxis[2] + sa*vAxis[2],
		}
		p := [3]float64{base[0] + r*rad[0], base[1] + r*rad[1], base[2] + r*rad[2]}
		n := bnkrNormalize3([3]float64{rad[0] + slope*dir[0], rad[1] + slope*dir[1], rad[2] + slope*dir[2]})
		return p, n
	}

	negDir := [3]float64{-dir[0], -dir[1], -dir[2]}
	for i := range segs {
		a0 := 2.0 * math.Pi * float64(i) / float64(segs)
		a1 := 2.0 * math.Pi * float64(i+1) / float64(segs)
		b0, nb0 := ringPt(p0, r0, a0)
		b1, nb1 := ringPt(p0, r0, a1)
		t0, nt0 := ringPt(p1, r1, a0)
		t1, nt1 := ringPt(p1, r1, a1)

		if r0 > 1e-7 && r1 > 1e-7 {
			i0 := b.AddVertex(b0, nb0, bnkrTriplanarUV(b0, nb0))
			i1 := b.AddVertex(b1, nb1, bnkrTriplanarUV(b1, nb1))
			i2 := b.AddVertex(t1, nt1, bnkrTriplanarUV(t1, nt1))
			i3 := b.AddVertex(t0, nt0, bnkrTriplanarUV(t0, nt0))
			b.Idx = append(b.Idx, i0, i1, i2, i0, i2, i3)
		} else if r0 > 1e-7 {
			b.AddTri(b0, b1, t0, bnkrCross3(bnkrSub3(b1, b0), bnkrSub3(t0, b0)))
		} else {
			b.AddTri(t0, b0, t1, bnkrCross3(bnkrSub3(b0, t0), bnkrSub3(t1, t0)))
		}

		if r0 > 1e-7 {
			b.AddTri(p0, b1, b0, negDir)
		}
		if r1 > 1e-7 {
			b.AddTri(p1, t0, t1, dir)
		}
	}
}

func (b *bnkrMeshBuilder) AddRingZ(cx, cy, z0, z1, innerR, outerR float64, segs int) {
	if z1 <= z0+1e-7 || outerR <= innerR+1e-7 || segs < 3 {
		return
	}
	for i := range segs {
		a0 := 2.0 * math.Pi * float64(i) / float64(segs)
		a1 := 2.0 * math.Pi * float64(i+1) / float64(segs)
		am := 0.5 * (a0 + a1)
		c0, s0 := math.Cos(a0), math.Sin(a0)
		c1, s1 := math.Cos(a1), math.Sin(a1)
		cm, sm := math.Cos(am), math.Sin(am)

		in0F := [3]float64{cx + innerR*c0, cy + innerR*s0, z1}
		in1F := [3]float64{cx + innerR*c1, cy + innerR*s1, z1}
		out0F := [3]float64{cx + outerR*c0, cy + outerR*s0, z1}
		out1F := [3]float64{cx + outerR*c1, cy + outerR*s1, z1}

		in0B := [3]float64{cx + innerR*c0, cy + innerR*s0, z0}
		in1B := [3]float64{cx + innerR*c1, cy + innerR*s1, z0}
		out0B := [3]float64{cx + outerR*c0, cy + outerR*s0, z0}
		out1B := [3]float64{cx + outerR*c1, cy + outerR*s1, z0}

		b.AddQuad(in0F, out0F, out1F, in1F, [3]float64{0, 0, 1})
		b.AddQuad(out0B, in0B, in1B, out1B, [3]float64{0, 0, -1})
		b.AddQuad(out0F, out0B, out1B, out1F, [3]float64{cm, sm, 0})
		b.AddQuad(in0B, in0F, in1F, in1B, [3]float64{-cm, -sm, 0})
	}
}

func (b *bnkrMeshBuilder) AddTorus(cx, cy, cz, majorR, minorR float64, axis int, majorSegs, minorSegs int) {
	if majorR <= 1e-7 || minorR <= 1e-7 || majorSegs < 4 || minorSegs < 4 {
		return
	}
	pt := func(u, v float64) ([3]float64, [3]float64) {
		cu, su := math.Cos(u), math.Sin(u)
		cv, sv := math.Cos(v), math.Sin(v)
		r := majorR + minorR*cv
		var lx, ly, lz, nx, ny, nz float64
		switch axis {
		case 0: // X-axis
			lx, ly, lz = minorR*sv, r*cu, r*su
			nx, ny, nz = sv, cv*cu, cv*su
		case 1: // Y-axis
			lx, ly, lz = r*cu, minorR*sv, r*su
			nx, ny, nz = cv*cu, sv, cv*su
		default: // Z-axis
			lx, ly, lz = r*cu, r*su, minorR*sv
			nx, ny, nz = cv*cu, cv*su, sv
		}
		p := [3]float64{cx + lx, cy + ly, cz + lz}
		n := bnkrNormalize3([3]float64{nx, ny, nz})
		return p, n
	}
	for i := range majorSegs {
		u0 := 2.0 * math.Pi * float64(i) / float64(majorSegs)
		u1 := 2.0 * math.Pi * float64(i+1) / float64(majorSegs)
		for j := range minorSegs {
			v0 := 2.0 * math.Pi * float64(j) / float64(minorSegs)
			v1 := 2.0 * math.Pi * float64(j+1) / float64(minorSegs)
			p00, n00 := pt(u0, v0)
			p10, n10 := pt(u1, v0)
			p11, n11 := pt(u1, v1)
			p01, n01 := pt(u0, v1)
			i0 := b.AddVertex(p00, n00, bnkrTriplanarUV(p00, n00))
			i1 := b.AddVertex(p01, n01, bnkrTriplanarUV(p01, n01))
			i2 := b.AddVertex(p11, n11, bnkrTriplanarUV(p11, n11))
			i3 := b.AddVertex(p10, n10, bnkrTriplanarUV(p10, n10))
			b.Idx = append(b.Idx, i0, i1, i2, i0, i2, i3)
		}
	}
}

func (b *bnkrMeshBuilder) AddEllipsoid(cx, cy, cz, rx, ry, rz float64, rings, segs int) {
	if rx <= 1e-7 || ry <= 1e-7 || rz <= 1e-7 || rings < 2 || segs < 3 {
		return
	}
	pt := func(phi, theta float64) ([3]float64, [3]float64) {
		sp, cp := math.Sin(phi), math.Cos(phi)
		st, ct := math.Sin(theta), math.Cos(theta)
		p := [3]float64{cx + rx*sp*ct, cy + ry*cp, cz + rz*sp*st}
		n := bnkrNormalize3([3]float64{(sp * ct) / rx, cp / ry, (sp * st) / rz})
		return p, n
	}
	for r := range rings {
		p0 := math.Pi * float64(r) / float64(rings)
		p1 := math.Pi * float64(r+1) / float64(rings)
		for s := range segs {
			t0 := 2.0 * math.Pi * float64(s) / float64(segs)
			t1 := 2.0 * math.Pi * float64(s+1) / float64(segs)
			v00, n00 := pt(p0, t0)
			v01, n01 := pt(p0, t1)
			v10, n10 := pt(p1, t0)
			v11, n11 := pt(p1, t1)
			if r == 0 {
				i0 := b.AddVertex(v00, n00, bnkrTriplanarUV(v00, n00))
				i1 := b.AddVertex(v11, n11, bnkrTriplanarUV(v11, n11))
				i2 := b.AddVertex(v10, n10, bnkrTriplanarUV(v10, n10))
				b.Idx = append(b.Idx, i0, i1, i2)
			} else if r == rings-1 {
				i0 := b.AddVertex(v00, n00, bnkrTriplanarUV(v00, n00))
				i1 := b.AddVertex(v01, n01, bnkrTriplanarUV(v01, n01))
				i2 := b.AddVertex(v10, n10, bnkrTriplanarUV(v10, n10))
				b.Idx = append(b.Idx, i0, i1, i2)
			} else {
				i0 := b.AddVertex(v00, n00, bnkrTriplanarUV(v00, n00))
				i1 := b.AddVertex(v01, n01, bnkrTriplanarUV(v01, n01))
				i2 := b.AddVertex(v11, n11, bnkrTriplanarUV(v11, n11))
				i3 := b.AddVertex(v10, n10, bnkrTriplanarUV(v10, n10))
				b.Idx = append(b.Idx, i0, i1, i2, i0, i2, i3)
			}
		}
	}
}

func (b *bnkrMeshBuilder) Translate(dx, dy, dz float64) {
	fdx, fdy, fdz := float32(dx), float32(dy), float32(dz)
	for i := range b.Pos {
		b.Pos[i].X += fdx
		b.Pos[i].Y += fdy
		b.Pos[i].Z += fdz
	}
}

func (b *bnkrMeshBuilder) RotateY(yaw float64) {
	if math.Abs(yaw) < 1e-9 {
		return
	}
	c, s := math.Cos(yaw), math.Sin(yaw)
	for i := range b.Pos {
		x, z := float64(b.Pos[i].X), float64(b.Pos[i].Z)
		b.Pos[i].X = float32(x*c + z*s)
		b.Pos[i].Z = float32(-x*s + z*c)
		nx, nz := float64(b.Nrm[i].X), float64(b.Nrm[i].Z)
		b.Nrm[i].X = float32(nx*c + nz*s)
		b.Nrm[i].Z = float32(-nx*s + nz*c)
	}
}

func (b *bnkrMeshBuilder) InternalAppendFrom(src *bnkrMeshBuilder) {
	if len(src.Pos) == 0 {
		return
	}
	base := uint32(len(b.Pos))
	b.Pos = append(b.Pos, src.Pos...)
	b.Nrm = append(b.Nrm, src.Nrm...)
	b.Uv = append(b.Uv, src.Uv...)
	for _, id := range src.Idx {
		b.Idx = append(b.Idx, base+id)
	}
}

func (b *bnkrMeshBuilder) ScaleShift(sx, sy, sz, dy float64) {
	invX, invY, invZ := 1.0/sx, 1.0/sy, 1.0/sz
	for i := range b.Pos {
		b.Pos[i].X = float32(float64(b.Pos[i].X) * sx)
		b.Pos[i].Y = float32(float64(b.Pos[i].Y)*sy + dy)
		b.Pos[i].Z = float32(float64(b.Pos[i].Z) * sz)

		n := bnkrNormalize3([3]float64{
			float64(b.Nrm[i].X) * invX,
			float64(b.Nrm[i].Y) * invY,
			float64(b.Nrm[i].Z) * invZ,
		})
		b.Nrm[i] = math3d.Vec3{X: float32(n[0]), Y: float32(n[1]), Z: float32(n[2])}
	}
}

type bnkrBuilderSet struct {
	concrete     bnkrMeshBuilder
	armorSteel   bnkrMeshBuilder
	olivePaint   bnkrMeshBuilder
	hazardYellow bnkrMeshBuilder
	galvanized   bnkrMeshBuilder
	darkIron     bnkrMeshBuilder
	chromeSteel  bnkrMeshBuilder
	canvasCloth  bnkrMeshBuilder
	medWhite     bnkrMeshBuilder
	armoredGlass bnkrMeshBuilder
	crtGreen     bnkrMeshBuilder
	alarmBeacon  bnkrMeshBuilder
}

func bnkrAllBuilders(bs *bnkrBuilderSet) []*bnkrMeshBuilder {
	return []*bnkrMeshBuilder{
		&bs.concrete,
		&bs.armorSteel,
		&bs.olivePaint,
		&bs.hazardYellow,
		&bs.galvanized,
		&bs.darkIron,
		&bs.chromeSteel,
		&bs.canvasCloth,
		&bs.medWhite,
		&bs.armoredGlass,
		&bs.crtGreen,
		&bs.alarmBeacon,
	}
}

func bnkrMergeSet(dst, src *bnkrBuilderSet, dx, dy, dz, yaw float64) {
	dstList := bnkrAllBuilders(dst)
	srcList := bnkrAllBuilders(src)
	for i := range srcList {
		if len(srcList[i].Pos) == 0 {
			continue
		}
		if math.Abs(yaw) > 1e-9 {
			srcList[i].RotateY(yaw)
		}
		if dx != 0 || dy != 0 || dz != 0 {
			srcList[i].Translate(dx, dy, dz)
		}
		dstList[i].InternalAppendFrom(srcList[i])
	}
}

func bnkrBoundsY(bs *bnkrBuilderSet) (float64, float64) {
	minY := math.Inf(1)
	maxY := math.Inf(-1)
	for _, b := range bnkrAllBuilders(bs) {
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

// bnkrAddCagedBeacon adds a wall- or ceiling-mounted industrial caged warning beacon facing +Z.
func bnkrAddCagedBeacon(bs *bnkrBuilderSet, cx, cy, zBase, scale float64) {
	rBase := 0.085 * scale
	bs.darkIron.AddCylinderSegment([3]float64{cx, cy, zBase}, [3]float64{cx, cy, zBase + 0.045*scale}, rBase, rBase*0.88, 12)
	// Glowing dome lens.
	bs.alarmBeacon.AddEllipsoid(cx, cy, zBase+0.095*scale, 0.058*scale, 0.058*scale, 0.072*scale, 8, 12)
	// Protective wire cage rings and ribs.
	bs.darkIron.AddTorus(cx, cy, zBase+0.095*scale, 0.074*scale, 0.008*scale, 2, 12, 6)
	for i := range 4 {
		a := float64(i) * math.Pi * 0.5
		ca, sa := math.Cos(a), math.Sin(a)
		p0 := [3]float64{cx + 0.076*scale*ca, cy + 0.076*scale*sa, zBase + 0.04*scale}
		p1 := [3]float64{cx + 0.064*scale*ca, cy + 0.064*scale*sa, zBase + 0.155*scale}
		bs.darkIron.AddCylinderSegment(p0, p1, 0.007*scale, 0.007*scale, 6)
	}
	bs.darkIron.AddCylinderSegment([3]float64{cx, cy, zBase + 0.155*scale}, [3]float64{cx, cy, zBase + 0.172*scale}, 0.022*scale, 0.016*scale, 8)
}

// bnkrAddHazardChevronBar adds alternating yellow and dark-iron angled stripes along a horizontal bar.
func bnkrAddHazardChevronBar(bs *bnkrBuilderSet, x0, x1, y0, y1, z0, z1 float64, stripes int) {
	if stripes < 2 {
		stripes = 2
	}
	// Base backing bar in dark iron.
	bs.darkIron.AddBox(x0, x1, y0, y1, z0, z1)
	span := x1 - x0
	step := span / float64(stripes)
	for i := range stripes {
		if i%2 == 1 {
			continue
		}
		sx0 := x0 + float64(i)*step + step*0.08
		sx1 := x0 + float64(i+1)*step - step*0.08
		bs.hazardYellow.AddBox(sx0, sx1, y0+0.006, y1-0.006, z1, z1+0.012)
	}
}

// -----------------------------------------------------------------------------
// 1. blast-door: Monumental circular gear-toothed steel vault door in concrete bulkhead
// -----------------------------------------------------------------------------
func bnkrBuildBlastDoor(bs *bnkrBuilderSet, w, d, h float64, rng *bnkrRNG) {
	hw := w * 0.5
	hd := d * 0.5

	// Reinforced concrete floor threshold apron.
	bs.concrete.AddBox(-hw, hw, 0, 0.14, -hd, hd)
	// Hazard yellow threshold strip across front.
	bnkrAddHazardChevronBar(bs, -hw*0.86, hw*0.86, 0.14, 0.165, hd*0.42, hd*0.74, 14)

	// Heavy concrete bulkhead surround (left, right, and massive lintel).
	wallZ0 := -hd * 0.62
	wallZ1 := hd * 0.30
	doorR := min(w*0.33, (h-0.55)*0.48)
	doorCY := 0.14 + doorR + 0.14

	// Left and right concrete bulkhead piers.
	pierW := hw - doorR*0.92
	if pierW < 0.45 {
		pierW = 0.45
	}
	bs.concrete.AddBox(-hw, -hw+pierW, 0.14, h, wallZ0, wallZ1)
	bs.concrete.AddBox(hw-pierW, hw, 0.14, h, wallZ0, wallZ1)
	// Top lintel & rear concrete blast backing.
	bs.concrete.AddBox(-hw, hw, doorCY+doorR*0.86, h, wallZ0, wallZ1)
	bs.concrete.AddBox(-hw*0.96, hw*0.96, 0.14, h*0.97, wallZ0-0.18, wallZ0)
	// Chamfered concrete buttress ribs on outer edges.
	bs.concrete.AddBox(-hw, -hw+0.26, 0.14, h, wallZ1, wallZ1+0.24)
	bs.concrete.AddBox(hw-0.26, hw, 0.14, h, wallZ1, wallZ1+0.24)
	bs.concrete.AddBox(-hw, hw, h-0.24, h, wallZ1, wallZ1+0.26)

	// Yellow hazard chevron frame around the portal lintel and side jambs.
	bnkrAddHazardChevronBar(bs, -hw+0.28, hw-0.28, h-0.44, h-0.26, wallZ1, wallZ1+0.05, 16)
	for _, side := range []float64{-1, 1} {
		px := side * (hw - 0.34)
		for i := range 9 {
			sy := 0.24 + float64(i)*((h-0.78)/9.0)
			if i%2 == 0 {
				bs.hazardYellow.AddBox(px-0.06, px+0.06, sy, sy+0.16, wallZ1, wallZ1+0.045)
			} else {
				bs.darkIron.AddBox(px-0.06, px+0.06, sy, sy+0.16, wallZ1, wallZ1+0.045)
			}
		}
	}

	// Circular recessed steel portal ring set into bulkhead.
	ringOuter := doorR + 0.22
	bs.armorSteel.AddRingZ(0, doorCY, wallZ0+0.08, wallZ1+0.10, doorR+0.04, ringOuter, 24)
	bs.darkIron.AddRingZ(0, doorCY, wallZ1+0.08, wallZ1+0.14, doorR+0.02, doorR+0.10, 24)

	// Monumental circular gear-toothed steel vault door leaf.
	doorZ0 := wallZ0 + 0.16
	doorZ1 := wallZ1 + 0.24
	bs.armorSteel.AddCylinderSegment([3]float64{0, doorCY, doorZ0}, [3]float64{0, doorCY, doorZ1}, doorR*0.92, doorR*0.92, 24)
	// Outer beveled armor rim ring.
	bs.armorSteel.AddRingZ(0, doorCY, doorZ1-0.04, doorZ1+0.08, doorR*0.70, doorR*0.94, 24)
	// Inner olive-painted blast shield plate.
	bs.olivePaint.AddCylinderSegment([3]float64{0, doorCY, doorZ1}, [3]float64{0, doorCY, doorZ1 + 0.045}, doorR*0.69, doorR*0.67, 24)

	// 12 monumental gear teeth around the perimeter of the vault door.
	const numTeeth = 12
	toothPhase := rng.RangeF(0, math.Pi/float64(numTeeth))
	for i := range numTeeth {
		ang := toothPhase + 2.0*math.Pi*float64(i)/float64(numTeeth)
		tx := math.Cos(ang) * (doorR * 0.96)
		ty := doorCY + math.Sin(ang)*(doorR*0.96)
		bs.armorSteel.AddOrientedBox(
			[3]float64{tx, ty, 0.5 * (doorZ0 + doorZ1 + 0.04)},
			[3]float64{0.22, 0.24, (doorZ1 - doorZ0) * 0.86},
			0, 0, ang,
		)
	}

	// Radial armor reinforcement spokes and central locking hub.
	for i := range 6 {
		ang := float64(i) * math.Pi / 3.0
		sx := math.Cos(ang) * (doorR * 0.42)
		sy := doorCY + math.Sin(ang)*(doorR*0.42)
		bs.armorSteel.AddOrientedBox(
			[3]float64{sx, sy, doorZ1 + 0.075},
			[3]float64{doorR * 0.56, 0.11, 0.07},
			0, 0, ang,
		)
		// Chrome lock bolts along spoke tips.
		bx := math.Cos(ang) * (doorR * 0.78)
		by := doorCY + math.Sin(ang)*(doorR*0.78)
		bs.chromeSteel.AddCylinderSegment([3]float64{bx, by, doorZ1 + 0.04}, [3]float64{bx, by, doorZ1 + 0.11}, 0.038, 0.038, 8)
	}

	// Central vault gear hub and manual handwheel.
	bs.darkIron.AddCylinderSegment([3]float64{0, doorCY, doorZ1 + 0.03}, [3]float64{0, doorCY, doorZ1 + 0.18}, doorR*0.24, doorR*0.20, 18)
	bs.chromeSteel.AddCylinderSegment([3]float64{0, doorCY, doorZ1 + 0.16}, [3]float64{0, doorCY, doorZ1 + 0.28}, 0.07, 0.06, 12)
	bs.hazardYellow.AddTorus(0, doorCY, doorZ1+0.25, 0.28, 0.028, 2, 18, 8)
	for i := range 4 {
		ang := float64(i) * math.Pi * 0.5
		p1 := [3]float64{math.Cos(ang) * 0.27, doorCY + math.Sin(ang)*0.27, doorZ1 + 0.25}
		bs.chromeSteel.AddCylinderSegment([3]float64{0, doorCY, doorZ1 + 0.25}, p1, 0.022, 0.020, 8)
	}

	// 4 heavy hydraulic locking pistons mounted diagonally on the bulkhead frame.
	for _, ang := range []float64{0.62, math.Pi - 0.62, math.Pi + 0.62, 2.0*math.Pi - 0.62} {
		ca, sa := math.Cos(ang), math.Sin(ang)
		pOuter := [3]float64{ca * (doorR + 0.58), doorCY + sa*(doorR+0.58), wallZ1 + 0.16}
		pMid := [3]float64{ca * (doorR + 0.14), doorCY + sa*(doorR+0.14), wallZ1 + 0.16}
		pInner := [3]float64{ca * (doorR - 0.16), doorCY + sa*(doorR-0.16), wallZ1 + 0.16}
		// Hydraulic cylinder barrel.
		bs.olivePaint.AddCylinderSegment(pOuter, pMid, 0.095, 0.095, 12)
		// Chrome piston rod engaging the vault door.
		bs.chromeSteel.AddCylinderSegment(pMid, pInner, 0.048, 0.048, 10)
		// Mounting bracket collar.
		bs.darkIron.AddCylinderSegment(pOuter, [3]float64{pOuter[0] - ca*0.09, pOuter[1] - sa*0.09, pOuter[2]}, 0.125, 0.125, 10)
	}

	// Overhead heavy sliding track rail and warning beacons.
	bs.darkIron.AddBox(-hw*0.92, hw*0.92, h-0.18, h-0.06, wallZ1+0.04, wallZ1+0.26)
	bnkrAddCagedBeacon(bs, -hw*0.58, h-0.35, wallZ1+0.04, 1.15)
	bnkrAddCagedBeacon(bs, hw*0.58, h-0.35, wallZ1+0.04, 1.15)

	// Side keypad / biometric access box with glowing green status screen.
	kx := hw - 0.38
	ky := 1.32
	bs.darkIron.AddBox(kx-0.12, kx+0.12, ky-0.20, ky+0.20, wallZ1+0.04, wallZ1+0.14)
	bs.crtGreen.AddBox(kx-0.08, kx+0.08, ky+0.04, ky+0.14, wallZ1+0.135, wallZ1+0.15)
	bs.chromeSteel.AddBox(kx-0.07, kx+0.07, ky-0.14, ky-0.01, wallZ1+0.135, wallZ1+0.155)
}

// -----------------------------------------------------------------------------
// 2. airlock-hatch: Heavy ribbed steel pressure door with wheel-dog handle & porthole
// -----------------------------------------------------------------------------
func bnkrBuildAirlockHatch(bs *bnkrBuilderSet, w, d, h float64, rng *bnkrRNG) {
	hw := w * 0.5
	hd := d * 0.5

	// Concrete base plinth and raised steel watertight threshold coaming.
	bs.concrete.AddBox(-hw, hw, 0, 0.12, -hd, hd)
	bs.armorSteel.AddBox(-hw*0.78, hw*0.78, 0.12, 0.24, -hd*0.45, hd*0.45)
	bnkrAddHazardChevronBar(bs, -hw*0.74, hw*0.74, 0.12, 0.23, hd*0.45, hd*0.50, 10)

	// Reinforced bulkhead jamb walls.
	wallZ0 := -hd * 0.45
	wallZ1 := hd * 0.25
	doorW := w * 0.58
	doorH := h * 0.78
	doorY0 := 0.22
	doorY1 := doorY0 + doorH

	bs.concrete.AddBox(-hw, -doorW*0.5-0.12, 0.12, h, wallZ0, wallZ1)
	bs.concrete.AddBox(doorW*0.5+0.12, hw, 0.12, h, wallZ0, wallZ1)
	bs.concrete.AddBox(-hw, hw, doorY1+0.12, h, wallZ0, wallZ1)
	// Steel pressure frame surround.
	bs.armorSteel.AddBox(-doorW*0.5-0.12, -doorW*0.5, 0.12, doorY1+0.12, wallZ0-0.04, wallZ1+0.08)
	bs.armorSteel.AddBox(doorW*0.5, doorW*0.5+0.12, 0.12, doorY1+0.12, wallZ0-0.04, wallZ1+0.08)
	bs.armorSteel.AddBox(-doorW*0.5-0.12, doorW*0.5+0.12, doorY1, doorY1+0.12, wallZ0-0.04, wallZ1+0.08)

	// Rubber perimeter pressure gasket.
	bs.darkIron.AddBox(-doorW*0.5, doorW*0.5, doorY0, doorY1, wallZ1+0.02, wallZ1+0.06)

	// Heavy ribbed steel pressure door leaf.
	leafZ0 := wallZ0 + 0.06
	leafZ1 := wallZ1 + 0.14
	bs.armorSteel.AddBox(-doorW*0.48, doorW*0.48, doorY0+0.02, doorY1-0.02, leafZ0, leafZ1)
	// Painted olive center panel inset.
	bs.olivePaint.AddBox(-doorW*0.40, doorW*0.40, doorY0+0.12, doorY1-0.12, leafZ1, leafZ1+0.025)

	// Horizontal and vertical reinforcement ribs.
	for _, frac := range []float64{0.16, 0.38, 0.62, 0.84} {
		ry := doorY0 + doorH*frac
		bs.armorSteel.AddBox(-doorW*0.46, doorW*0.46, ry-0.032, ry+0.032, leafZ1, leafZ1+0.055)
	}
	for _, side := range []float64{-1, 1} {
		rx := side * doorW * 0.38
		bs.armorSteel.AddBox(rx-0.032, rx+0.032, doorY0+0.06, doorY1-0.06, leafZ1, leafZ1+0.05)
	}

	// Reinforced circular porthole in upper half of door.
	portY := doorY0 + doorH*0.74
	portR := min(doorW*0.22, 0.24)
	bs.armorSteel.AddRingZ(0, portY, leafZ1+0.01, leafZ1+0.09, portR*0.76, portR, 20)
	bs.armoredGlass.AddCylinderSegment([3]float64{0, portY, leafZ1 + 0.02}, [3]float64{0, portY, leafZ1 + 0.06}, portR*0.75, portR*0.75, 18)
	// Porthole bezel bolts.
	for i := range 8 {
		a := float64(i) * math.Pi * 0.25
		bx := math.Cos(a) * portR * 0.88
		by := portY + math.Sin(a)*portR*0.88
		bs.chromeSteel.AddCylinderSegment([3]float64{bx, by, leafZ1 + 0.08}, [3]float64{bx, by, leafZ1 + 0.11}, 0.014, 0.014, 6)
	}

	// Central wheel-dog locking handle on raised gearbox boss.
	wheelY := doorY0 + doorH*0.44
	wheelZ := leafZ1 + 0.18
	bs.darkIron.AddCylinderSegment([3]float64{0, wheelY, leafZ1 + 0.02}, [3]float64{0, wheelY, leafZ1 + 0.14}, 0.11, 0.095, 14)
	bs.chromeSteel.AddCylinderSegment([3]float64{0, wheelY, leafZ1 + 0.12}, [3]float64{0, wheelY, wheelZ + 0.04}, 0.036, 0.032, 10)
	bs.hazardYellow.AddTorus(0, wheelY, wheelZ, 0.21, 0.022, 2, 18, 8)
	spokeRot := rng.RangeF(0, math.Pi/3.0)
	for i := range 6 {
		a := spokeRot + float64(i)*math.Pi/3.0
		p1 := [3]float64{math.Cos(a) * 0.20, wheelY + math.Sin(a)*0.20, wheelZ}
		bs.chromeSteel.AddCylinderSegment([3]float64{0, wheelY, wheelZ}, p1, 0.016, 0.014, 8)
	}
	// Locking dog bars extending from wheel hub to jamb edges.
	bs.chromeSteel.AddCylinderSegment([3]float64{-doorW * 0.45, wheelY, leafZ1 + 0.08}, [3]float64{doorW * 0.45, wheelY, leafZ1 + 0.08}, 0.018, 0.018, 8)

	// Heavy barrel hinges on the left side.
	for _, frac := range []float64{0.22, 0.50, 0.78} {
		hy := doorY0 + doorH*frac
		bs.darkIron.AddCylinderY(-doorW*0.51, leafZ1+0.03, hy-0.08, hy+0.08, 0.036, 0.036, 10)
		bs.armorSteel.AddBox(-doorW*0.54, -doorW*0.42, hy-0.04, hy+0.04, leafZ1-0.01, leafZ1+0.05)
	}

	// Pressure equalization pipe and valve on right bulkhead pier.
	pipeX := doorW*0.5 + 0.24
	bs.galvanized.AddCylinderY(pipeX, wallZ1+0.07, 0.35, h-0.32, 0.032, 0.032, 10)
	bs.hazardYellow.AddTorus(pipeX, 1.32, wallZ1+0.13, 0.075, 0.014, 2, 12, 6)
	bs.chromeSteel.AddCylinderSegment([3]float64{pipeX, 1.32, wallZ1 + 0.07}, [3]float64{pipeX, 1.32, wallZ1 + 0.14}, 0.018, 0.018, 8)

	// Overhead caged status beacon and green pressure-OK indicator.
	bnkrAddCagedBeacon(bs, 0, doorY1+0.26, wallZ1+0.01, 1.0)
	bs.darkIron.AddBox(-0.34, -0.18, doorY1+0.18, doorY1+0.32, wallZ1, wallZ1+0.07)
	bs.crtGreen.AddBox(-0.31, -0.21, doorY1+0.21, doorY1+0.29, wallZ1+0.068, wallZ1+0.082)
}

// -----------------------------------------------------------------------------
// 3. comms-console: Cold-War military radio & radar command terminal
// -----------------------------------------------------------------------------
func bnkrBuildCommsConsole(bs *bnkrBuilderSet, w, d, h float64, rng *bnkrRNG) {
	hw := w * 0.5
	hd := d * 0.5

	// Heavy shock-mounted steel base plinth and rubber feet.
	for _, sx := range []float64{-hw + 0.16, 0, hw - 0.16} {
		for _, sz := range []float64{-hd + 0.16, hd - 0.16} {
			bs.darkIron.AddCylinderY(sx, sz, 0, 0.08, 0.065, 0.055, 10)
		}
	}
	bs.darkIron.AddBox(-hw+0.06, hw-0.06, 0.08, 0.16, -hd+0.06, hd-0.06)

	// Lower military olive equipment pedestals (left, center knee well, right).
	deskY := 0.78
	bs.olivePaint.AddBox(-hw, -hw+0.78, 0.16, deskY, -hd+0.08, hd-0.14)
	bs.olivePaint.AddBox(hw-0.78, hw, 0.16, deskY, -hd+0.08, hd-0.14)
	bs.olivePaint.AddBox(-hw+0.78, hw-0.78, 0.16, deskY, -hd+0.08, -hd+0.42)

	// Louvered cooling vents and rack handles on lower bays.
	for _, side := range []float64{-1, 1} {
		bx := side * (hw - 0.39)
		for i := range 5 {
			vy := 0.26 + float64(i)*0.085
			bs.darkIron.AddBox(bx-0.28, bx+0.28, vy, vy+0.032, hd-0.14, hd-0.11)
		}
		bs.chromeSteel.AddBox(bx-0.16, bx+0.16, 0.68, 0.71, hd-0.13, hd-0.08)
	}

	// Sloped tactical desktop surface.
	bs.armorSteel.AddBox(-hw-0.03, hw+0.03, deskY, deskY+0.06, -hd+0.04, hd)
	// Angled switchbank keyboard wedge along front of desk.
	bs.darkIron.AddOrientedBox([3]float64{0, deskY + 0.11, hd * 0.34}, [3]float64{w * 0.88, 0.09, 0.34}, 0.22, 0, 0)

	// Rows of metallic toggle switches, rotary Bakelite dials, and indicator buttons.
	numSwitches := 14
	for i := range numSwitches {
		sx := -hw*0.76 + float64(i)*(w*0.76/float64(numSwitches-1))
		sz := hd * 0.38
		sy := deskY + 0.155
		bs.chromeSteel.AddCylinderY(sx, sz, sy, sy+0.042, 0.011, 0.009, 6)
		// Second row of rotary dials.
		if i%2 == 0 {
			bs.darkIron.AddCylinderY(sx, sz-0.12, sy+0.02, sy+0.055, 0.024, 0.020, 10)
			bs.medWhite.AddBox(sx-0.004, sx+0.004, sy+0.054, sy+0.060, sz-0.12, sz-0.105)
		}
	}

	// Radio handset cradle on left side of desk.
	bs.darkIron.AddBox(-hw+0.14, -hw+0.34, deskY+0.06, deskY+0.12, hd*0.18, hd*0.58)
	bs.darkIron.AddCylinderSegment([3]float64{-hw + 0.24, deskY + 0.15, hd * 0.22}, [3]float64{-hw + 0.24, deskY + 0.15, hd * 0.54}, 0.024, 0.024, 8)
	bs.darkIron.AddCylinderY(-hw+0.24, hd*0.22, deskY+0.12, deskY+0.17, 0.042, 0.042, 10)
	bs.darkIron.AddCylinderY(-hw+0.24, hd*0.54, deskY+0.12, deskY+0.17, 0.042, 0.042, 10)

	// Upper instrument cabinet hood (radar, oscilloscope, reel-to-reel tape deck).
	cabY0 := deskY + 0.06
	cabY1 := h - 0.22
	cabZ0 := -hd + 0.06
	cabZ1 := hd * 0.08
	bs.olivePaint.AddBox(-hw, hw, cabY0, cabY1, cabZ0, cabZ1)
	// Angled protective visor hood across top.
	bs.armorSteel.AddBox(-hw-0.02, hw+0.02, cabY1, cabY1+0.06, cabZ0, cabZ1+0.16)
	bs.armorSteel.AddBox(-hw-0.02, -hw+0.05, cabY0, cabY1+0.06, cabZ1, cabZ1+0.12)
	bs.armorSteel.AddBox(hw-0.05, hw+0.02, cabY0, cabY1+0.06, cabZ1, cabZ1+0.12)

	// Center-left: Large circular green radar CRT with recessed dark bezel.
	radarX := -hw * 0.36
	radarY := cabY0 + (cabY1-cabY0)*0.52
	radarR := min(w*0.14, (cabY1-cabY0)*0.36)
	bs.darkIron.AddRingZ(radarX, radarY, cabZ1-0.01, cabZ1+0.07, radarR*0.86, radarR*1.04, 20)
	bs.crtGreen.AddCylinderSegment([3]float64{radarX, radarY, cabZ1 - 0.01}, [3]float64{radarX, radarY, cabZ1 + 0.03}, radarR*0.85, radarR*0.85, 20)
	// Radar crosshair reticle ring in dark iron.
	bs.darkIron.AddBox(radarX-radarR*0.82, radarX+radarR*0.82, radarY-0.006, radarY+0.006, cabZ1+0.032, cabZ1+0.038)
	bs.darkIron.AddBox(radarX-0.006, radarX+0.006, radarY-radarR*0.82, radarY+radarR*0.82, cabZ1+0.032, cabZ1+0.038)

	// Center: Rectangular green oscilloscope CRT & analog VU meters.
	oscX := hw * 0.14
	oscY := cabY0 + (cabY1-cabY0)*0.62
	bs.darkIron.AddBox(oscX-0.22, oscX+0.22, oscY-0.14, oscY+0.14, cabZ1, cabZ1+0.045)
	bs.crtGreen.AddBox(oscX-0.18, oscX+0.18, oscY-0.10, oscY+0.10, cabZ1+0.038, cabZ1+0.05)
	// Pair of analog VU meters below oscilloscope.
	for _, dx := range []float64{-0.11, 0.11} {
		mx := oscX + dx
		my := cabY0 + (cabY1-cabY0)*0.24
		bs.darkIron.AddBox(mx-0.085, mx+0.085, my-0.06, my+0.06, cabZ1, cabZ1+0.035)
		bs.medWhite.AddBox(mx-0.068, mx+0.068, my-0.042, my+0.042, cabZ1+0.03, cabZ1+0.042)
	}

	// Right bay: Dual-spool reel-to-reel magnetic tape deck.
	deckX := hw * 0.66
	deckY := cabY0 + (cabY1-cabY0)*0.54
	bs.armorSteel.AddBox(deckX-0.30, deckX+0.30, cabY0+0.08, cabY1-0.08, cabZ1, cabZ1+0.03)
	reelR := 0.115
	for _, rx := range []float64{deckX - 0.14, deckX + 0.14} {
		bs.chromeSteel.AddCylinderSegment([3]float64{rx, deckY + 0.06, cabZ1 + 0.03}, [3]float64{rx, deckY + 0.06, cabZ1 + 0.065}, reelR, reelR, 16)
		bs.darkIron.AddCylinderSegment([3]float64{rx, deckY + 0.06, cabZ1 + 0.062}, [3]float64{rx, deckY + 0.06, cabZ1 + 0.082}, reelR*0.58, reelR*0.58, 14)
		bs.chromeSteel.AddCylinderSegment([3]float64{rx, deckY + 0.06, cabZ1 + 0.08}, [3]float64{rx, deckY + 0.06, cabZ1 + 0.095}, 0.024, 0.024, 8)
	}
	// Magnetic tape head block & guide rollers.
	bs.darkIron.AddBox(deckX-0.16, deckX+0.16, deckY-0.18, deckY-0.09, cabZ1+0.03, cabZ1+0.075)
	bs.hazardYellow.AddBox(deckX-0.22, deckX-0.14, deckY-0.26, deckY-0.21, cabZ1+0.03, cabZ1+0.06)

	// Top-mounted status warning beacon and tactical whip antenna.
	bnkrAddCagedBeacon(bs, -hw*0.72, cabY1+0.14, cabZ1-0.04, 0.80)
	antX := hw*0.78 + rng.RangeF(-0.04, 0.04)
	bs.darkIron.AddCylinderY(antX, cabZ0+0.14, cabY1+0.06, cabY1+0.14, 0.045, 0.035, 10)
	bs.chromeSteel.AddCylinderY(antX, cabZ0+0.14, cabY1+0.14, h+0.12, 0.014, 0.005, 8)
}

// -----------------------------------------------------------------------------
// 4. supply-rack: Slotted-angle steel shelving with ammo crates, rations, jerrycans, med kit
// -----------------------------------------------------------------------------
func bnkrBuildSupplyRack(bs *bnkrBuilderSet, w, d, h float64, rng *bnkrRNG) {
	hw := w * 0.5
	hd := d * 0.5

	// 4 vertical slotted-angle steel corner uprights + footplates.
	postW := 0.055
	for _, sx := range []float64{-hw + postW*0.5, hw - postW*0.5} {
		for _, sz := range []float64{-hd + postW*0.5, hd - postW*0.5} {
			bs.darkIron.AddBox(sx-0.05, sx+0.05, 0, 0.025, sz-0.05, sz+0.05)
			bs.galvanized.AddBox(sx-postW*0.5, sx+postW*0.5, 0.025, h, sz-postW*0.5, sz+postW*0.5)
		}
	}

	// Rear X-bracing straps for industrial rigidity.
	bs.armorSteel.AddCylinderSegment([3]float64{-hw + 0.05, 0.14, -hd + 0.04}, [3]float64{hw - 0.05, h - 0.12, -hd + 0.04}, 0.014, 0.014, 6)
	bs.armorSteel.AddCylinderSegment([3]float64{hw - 0.05, 0.14, -hd + 0.04}, [3]float64{-hw + 0.05, h - 0.12, -hd + 0.04}, 0.014, 0.014, 6)

	// 4 steel shelf tiers.
	tierYs := []float64{0.14, 0.78, 1.42, 2.04}
	for idx, ty := range tierYs {
		bs.armorSteel.AddBox(-hw+0.02, hw-0.02, ty, ty+0.045, -hd+0.02, hd-0.02)
		if idx == 0 {
			bnkrAddHazardChevronBar(bs, -hw+0.06, hw-0.06, ty, ty+0.045, hd-0.02, hd-0.005, 10)
		}
	}

	// Tier 0 (bottom): Olive steel ammo crates + military water jerrycans.
	t0 := tierYs[0] + 0.045
	// Two stacked olive ammo crates on the left.
	for stack := range 2 {
		cy := t0 + float64(stack)*0.27
		bs.olivePaint.AddBox(-hw+0.12, -hw+0.88, cy, cy+0.25, -hd+0.10, hd-0.12)
		bs.darkIron.AddBox(-hw+0.10, -hw+0.90, cy+0.22, cy+0.265, -hd+0.08, hd-0.10)
		bs.chromeSteel.AddBox(-hw+0.28, -hw+0.34, cy+0.16, cy+0.24, hd-0.11, hd-0.08)
		bs.chromeSteel.AddBox(-hw+0.66, -hw+0.72, cy+0.16, cy+0.24, hd-0.11, hd-0.08)
		bs.hazardYellow.AddBox(-hw+0.40, -hw+0.60, cy+0.09, cy+0.14, hd-0.12, hd-0.105)
	}
	// Three ribbed military water jerrycans on the right.
	for j := range 3 {
		jx := 0.14 + float64(j)*0.34 + rng.RangeF(-0.02, 0.02)
		bs.olivePaint.AddBox(jx-0.11, jx+0.11, t0, t0+0.44, -hd+0.16, hd-0.16)
		// Jerrycan triple-bar top handle and pour cap.
		bs.olivePaint.AddBox(jx-0.10, jx+0.10, t0+0.48, t0+0.52, -hd+0.20, hd-0.20)
		bs.olivePaint.AddBox(jx-0.10, jx-0.06, t0+0.44, t0+0.52, -hd+0.20, hd-0.20)
		bs.olivePaint.AddBox(jx+0.06, jx+0.10, t0+0.44, t0+0.52, -hd+0.20, hd-0.20)
		bs.chromeSteel.AddCylinderY(jx+0.05, hd-0.24, t0+0.44, t0+0.51, 0.026, 0.026, 8)
	}

	// Tier 1 (middle): Stacked ration tins and canvas supply packs.
	t1 := tierYs[1] + 0.045
	// 2x4 grid of cylindrical ration tins on left.
	for row := range 2 {
		for col := range 4 {
			tx := -hw + 0.24 + float64(col)*0.22
			tz := -0.16 + float64(row)*0.28
			bs.galvanized.AddCylinderY(tx, tz, t1, t1+0.19, 0.082, 0.082, 12)
			bs.olivePaint.AddCylinderY(tx, tz, t1+0.03, t1+0.16, 0.084, 0.084, 12)
			if (row+col)%2 == 0 {
				// Second stacked tin.
				bs.galvanized.AddCylinderY(tx, tz, t1+0.19, t1+0.36, 0.080, 0.080, 12)
				bs.olivePaint.AddCylinderY(tx, tz, t1+0.22, t1+0.33, 0.082, 0.082, 12)
			}
		}
	}
	// Strapped canvas ration packs on right half.
	for k := range 2 {
		px := 0.22 + float64(k)*0.48
		bs.canvasCloth.AddBox(px-0.20, px+0.20, t1, t1+0.30, -hd+0.14, hd-0.14)
		bs.darkIron.AddBox(px-0.12, px-0.08, t1, t1+0.31, -hd+0.12, hd-0.12)
		bs.darkIron.AddBox(px+0.08, px+0.12, t1, t1+0.31, -hd+0.12, hd-0.12)
	}

	// Tier 2 (upper): Enameled medical kit with cross emblem, rolled canvas bedrolls, filter canisters.
	t2 := tierYs[2] + 0.045
	// Medical kit box.
	bs.medWhite.AddBox(-hw+0.16, -hw+0.78, t2, t2+0.34, -hd+0.14, hd-0.14)
	bs.chromeSteel.AddBox(-hw+0.38, -hw+0.56, t2+0.34, t2+0.38, -0.04, 0.04)
	// High-visibility cross emblem on front of med kit.
	bs.hazardYellow.AddBox(-hw+0.43, -hw+0.51, t2+0.09, t2+0.25, hd-0.14, hd-0.125)
	bs.hazardYellow.AddBox(-hw+0.39, -hw+0.55, t2+0.13, t2+0.21, hd-0.14, hd-0.125)

	// Rolled military canvas bedrolls stacked in center.
	for r := range 3 {
		ry := t2 + 0.11 + float64(r)*0.02
		rx := -0.08 + float64(r)*0.22
		if r == 2 {
			rx = 0.03
			ry = t2 + 0.29
		}
		bs.canvasCloth.AddCylinderSegment([3]float64{rx, ry, -hd + 0.12}, [3]float64{rx, ry, hd - 0.12}, 0.105, 0.105, 12)
		bs.darkIron.AddCylinderSegment([3]float64{rx, ry, -0.12}, [3]float64{rx, ry, -0.08}, 0.109, 0.109, 12)
		bs.darkIron.AddCylinderSegment([3]float64{rx, ry, 0.08}, [3]float64{rx, ry, 0.12}, 0.109, 0.109, 12)
	}

	// Spare gas-mask / filter canisters on right.
	for c := range 3 {
		cx := 0.56 + float64(c)*0.22
		bs.armorSteel.AddCylinderY(cx, 0, t2, t2+0.28, 0.075, 0.075, 12)
		bs.hazardYellow.AddCylinderY(cx, 0, t2+0.18, t2+0.22, 0.078, 0.078, 12)
	}

	// Tier 3 (top): Low reserve battery crate and small clip-on work beacon.
	t3 := tierYs[3] + 0.045
	bs.darkIron.AddBox(-hw+0.24, -hw+0.74, t3, t3+0.16, -hd+0.16, hd-0.16)
	bs.chromeSteel.AddCylinderY(-hw+0.36, 0, t3+0.16, t3+0.20, 0.02, 0.02, 8)
	bs.chromeSteel.AddCylinderY(-hw+0.62, 0, t3+0.16, t3+0.20, 0.02, 0.02, 8)
	bnkrAddCagedBeacon(bs, hw-0.18, t3+0.06, hd-0.08, 0.65)
}

// -----------------------------------------------------------------------------
// 5. generator-unit: Skid-mounted diesel backup generator
// -----------------------------------------------------------------------------
func bnkrBuildGeneratorUnit(bs *bnkrBuilderSet, w, d, h float64, rng *bnkrRNG) {
	hw := w * 0.5
	hd := d * 0.5

	// Heavy welded I-beam steel skid base with hazard yellow end bumpers.
	skidH := 0.18
	bs.darkIron.AddBox(-hw, hw, 0, 0.04, -hd, hd)
	bs.armorSteel.AddBox(-hw+0.04, hw-0.04, 0.04, skidH, -hd+0.04, -hd+0.20)
	bs.armorSteel.AddBox(-hw+0.04, hw-0.04, 0.04, skidH, hd-0.20, hd-0.04)
	bs.armorSteel.AddBox(-hw+0.04, hw-0.04, 0.12, skidH, -hd+0.20, hd-0.20)
	bnkrAddHazardChevronBar(bs, -hw+0.06, hw-0.06, 0.04, skidH-0.01, hd-0.04, hd, 12)

	// Sub-base diesel fuel tank nestled inside skid frame.
	bs.olivePaint.AddBox(-hw*0.62, hw*0.58, 0.06, skidH+0.22, -hd*0.66, hd*0.66)
	// Fuel filler cap and level gauge.
	bs.chromeSteel.AddCylinderY(-hw*0.48, hd*0.52, skidH+0.22, skidH+0.31, 0.042, 0.042, 10)

	// Engine block (center-left) with cylinder heads and side inspection plates.
	engY0 := skidH + 0.22
	engY1 := h * 0.68
	bs.olivePaint.AddBox(-hw*0.38, hw*0.32, engY0, engY1, -hd*0.46, hd*0.46)
	// Twin overhead valve covers.
	for _, vx := range []float64{-hw * 0.20, hw * 0.10} {
		bs.armorSteel.AddBox(vx-0.22, vx+0.22, engY1, engY1+0.14, -hd*0.34, hd*0.34)
	}
	// Side bolted inspection covers.
	for i := range 3 {
		ix := -hw*0.26 + float64(i)*0.30
		bs.darkIron.AddBox(ix-0.10, ix+0.10, engY0+0.12, engY1-0.14, hd*0.46, hd*0.50)
	}

	// Front ribbed cooling radiator core (left end, -X).
	radX0 := -hw + 0.14
	radX1 := -hw * 0.44
	bs.armorSteel.AddBox(radX0, radX1, engY0-0.02, engY1+0.24, -hd*0.58, hd*0.58)
	// Ribbed horizontal radiator louvers on outer -X face.
	for i := range 10 {
		ly := engY0 + 0.06 + float64(i)*((engY1+0.12-engY0)/10.0)
		bs.galvanized.AddBox(radX0-0.03, radX0, ly, ly+0.035, -hd*0.50, hd*0.50)
	}
	// Radiator filler cap on top.
	bs.chromeSteel.AddCylinderY(0.5*(radX0+radX1), 0, engY1+0.24, engY1+0.31, 0.045, 0.045, 10)

	// Rear cylindrical alternator drum (right end, +X).
	altX0 := hw * 0.32
	altX1 := hw - 0.18
	altCY := 0.5 * (engY0 + engY1)
	altR := (engY1 - engY0) * 0.44
	bs.armorSteel.AddCylinderSegment([3]float64{altX0, altCY, 0}, [3]float64{altX1, altCY, 0}, altR, altR*0.92, 18)
	bs.darkIron.AddCylinderSegment([3]float64{altX1, altCY, 0}, [3]float64{altX1 + 0.08, altCY, 0}, altR*0.86, altR*0.64, 16)
	// Top electrical junction box on alternator.
	bs.olivePaint.AddBox(altX0+0.08, altX1-0.06, altCY+altR*0.82, altCY+altR*1.25, -0.22, 0.22)

	// Heavy overhead exhaust muffler cylinder and vertical rain-cap stack.
	mufY := engY1 + 0.34
	bs.darkIron.AddCylinderSegment([3]float64{-hw * 0.24, mufY, -hd * 0.24}, [3]float64{hw * 0.26, mufY, -hd * 0.24}, 0.14, 0.14, 14)
	// Perforated galvanized heat shield wrap.
	bs.galvanized.AddCylinderSegment([3]float64{-hw * 0.18, mufY, -hd * 0.24}, [3]float64{hw * 0.20, mufY, -hd * 0.24}, 0.155, 0.155, 14)
	// Exhaust manifold risers from engine block to muffler.
	for _, ex := range []float64{-hw * 0.14, hw * 0.12} {
		bs.darkIron.AddCylinderY(ex, -hd*0.24, engY1+0.12, mufY, 0.048, 0.048, 10)
	}
	// Tall exhaust tailpipe with angled rain cap.
	stackX := hw*0.24 + rng.RangeF(-0.02, 0.02)
	bs.darkIron.AddCylinderY(stackX, -hd*0.24, mufY, h-0.05, 0.055, 0.052, 10)
	bs.chromeSteel.AddOrientedBox([3]float64{stackX + 0.02, h - 0.02, -hd * 0.24}, [3]float64{0.14, 0.018, 0.12}, 0, 0, -0.32)

	// Side-mounted electrical gauge and breaker control panel (+Z side).
	panX := hw * 0.44
	panZ := hd * 0.62
	bs.armorSteel.AddBox(panX-0.30, panX+0.30, engY0+0.08, engY1+0.26, panZ-0.14, panZ+0.06)
	// 3 circular analog pressure/voltage gauges.
	for i := range 3 {
		gx := panX - 0.18 + float64(i)*0.18
		gy := engY1 + 0.12
		bs.darkIron.AddCylinderSegment([3]float64{gx, gy, panZ + 0.055}, [3]float64{gx, gy, panZ + 0.085}, 0.062, 0.062, 12)
		bs.medWhite.AddCylinderSegment([3]float64{gx, gy, panZ + 0.078}, [3]float64{gx, gy, panZ + 0.092}, 0.052, 0.052, 12)
	}
	// Breaker switches and glowing green/amber status indicators.
	bs.crtGreen.AddBox(panX-0.22, panX-0.12, engY0+0.26, engY0+0.36, panZ+0.058, panZ+0.075)
	bs.alarmBeacon.AddBox(panX-0.06, panX+0.04, engY0+0.26, engY0+0.36, panZ+0.058, panZ+0.075)
	bs.chromeSteel.AddBox(panX+0.10, panX+0.24, engY0+0.22, engY0+0.38, panZ+0.058, panZ+0.095)
}

// -----------------------------------------------------------------------------
// 6. bunk-alcove: Recessed concrete-and-steel shelter sleeping bay
// -----------------------------------------------------------------------------
func bnkrBuildBunkAlcove(bs *bnkrBuilderSet, w, d, h float64, rng *bnkrRNG) {
	hw := w * 0.5
	hd := d * 0.5
	wallT := 0.22

	// Poured-concrete floor slab, back wall, side partition walls, and thick ceiling slab.
	bs.concrete.AddBox(-hw, hw, 0, 0.12, -hd, hd)
	bs.concrete.AddBox(-hw, hw, 0.12, h, -hd, -hd+wallT)
	bs.concrete.AddBox(-hw, -hw+wallT, 0.12, h, -hd+wallT, hd)
	bs.concrete.AddBox(hw-wallT, hw, 0.12, h, -hd+wallT, hd)
	bs.concrete.AddBox(-hw, hw, h-0.20, h, -hd, hd)

	// Bolted steel portal trim frame along open front face (+Z).
	bs.armorSteel.AddBox(-hw+wallT-0.04, -hw+wallT+0.05, 0.12, h-0.20, hd-0.06, hd+0.02)
	bs.armorSteel.AddBox(hw-wallT-0.05, hw-wallT+0.04, 0.12, h-0.20, hd-0.06, hd+0.02)
	bs.armorSteel.AddBox(-hw+wallT-0.04, hw-wallT+0.04, h-0.26, h-0.18, hd-0.06, hd+0.02)

	// Double-tier tubular steel military bunk frame inside alcove.
	bunkX0 := -hw + wallT + 0.10
	bunkX1 := hw - wallT - 0.10
	bunkZ0 := -hd + wallT + 0.08
	bunkZ1 := hd - 0.26
	postR := 0.028

	// 4 vertical bunk posts.
	for _, px := range []float64{bunkX0, bunkX1} {
		for _, pz := range []float64{bunkZ0, bunkZ1} {
			bs.olivePaint.AddCylinderY(px, pz, 0.12, h-0.44, postR, postR, 10)
		}
	}

	// Lower and upper steel cot frames, canvas mattresses, pillows, and folded wool blankets.
	for idx, cotY := range []float64{0.48, 1.38} {
		// Steel angle frame rails.
		bs.olivePaint.AddBox(bunkX0, bunkX1, cotY, cotY+0.06, bunkZ0, bunkZ1)
		// Canvas mattress pad.
		bs.canvasCloth.AddBox(bunkX0+0.04, bunkX1-0.04, cotY+0.06, cotY+0.20, bunkZ0+0.04, bunkZ1-0.04)
		// Pillow on left end (-X).
		bs.medWhite.AddBox(bunkX0+0.08, bunkX0+0.44, cotY+0.20, cotY+0.31, bunkZ0+0.12, bunkZ1-0.12)
		// Folded military blanket at foot (+X).
		bs.olivePaint.AddBox(bunkX1-0.58, bunkX1-0.08, cotY+0.20, cotY+0.28, bunkZ0+0.07, bunkZ1-0.07)
		if idx == 1 {
			// Upper bunk safety guardrail.
			bs.olivePaint.AddCylinderSegment([3]float64{bunkX0 + 0.12, cotY + 0.34, bunkZ1}, [3]float64{bunkX1 - 0.56, cotY + 0.34, bunkZ1}, 0.018, 0.018, 8)
			for _, gx := range []float64{bunkX0 + 0.22, 0, bunkX1 - 0.64} {
				bs.olivePaint.AddCylinderY(gx, bunkZ1, cotY+0.06, cotY+0.34, 0.014, 0.014, 8)
			}
		}
	}

	// Access ladder on right front side.
	ladX0 := bunkX1 - 0.46
	ladX1 := bunkX1 - 0.12
	ladZ := bunkZ1 + 0.04
	bs.chromeSteel.AddCylinderY(ladX0, ladZ, 0.12, 1.62, 0.018, 0.018, 8)
	bs.chromeSteel.AddCylinderY(ladX1, ladZ, 0.12, 1.62, 0.018, 0.018, 8)
	for r := range 4 {
		ry := 0.36 + float64(r)*0.34
		bs.chromeSteel.AddCylinderSegment([3]float64{ladX0, ry, ladZ}, [3]float64{ladX1, ry, ladZ}, 0.014, 0.014, 8)
	}

	// Military steel footlocker tucked beneath lower cot.
	flX := -0.32 + rng.RangeF(-0.08, 0.08)
	bs.olivePaint.AddBox(flX-0.42, flX+0.42, 0.12, 0.44, bunkZ0+0.12, bunkZ1+0.08)
	bs.darkIron.AddBox(flX-0.44, flX+0.44, 0.36, 0.41, bunkZ0+0.10, bunkZ1+0.10)
	bs.chromeSteel.AddBox(flX-0.06, flX+0.06, 0.32, 0.42, bunkZ1+0.09, bunkZ1+0.12)
	bs.hazardYellow.AddBox(flX-0.28, flX-0.14, 0.22, 0.27, bunkZ1+0.08, bunkZ1+0.095)

	// Recessed wall utility shelf + caged bulkhead lamp on back wall.
	bs.armorSteel.AddBox(bunkX0+0.10, bunkX0+0.68, 0.92, 0.95, -hd+wallT, -hd+wallT+0.20)
	bs.galvanized.AddCylinderY(bunkX0+0.26, -hd+wallT+0.10, 0.95, 1.13, 0.045, 0.042, 10)
	bnkrAddCagedBeacon(bs, 0.25, h-0.46, -hd+wallT, 0.95)
}

// -----------------------------------------------------------------------------
// 7. vent-duct: Industrial galvanized air-filtration scrubber unit
// -----------------------------------------------------------------------------
func bnkrBuildVentDuct(bs *bnkrBuilderSet, w, d, h float64, rng *bnkrRNG) {
	hw := w * 0.5
	hd := d * 0.5

	// Heavy bolted steel floor skid frame.
	skidH := 0.14
	bs.darkIron.AddBox(-hw, hw, 0, skidH, -hd+0.06, hd-0.06)
	bnkrAddHazardChevronBar(bs, -hw+0.08, hw-0.08, 0.02, skidH-0.02, hd-0.06, hd-0.02, 12)

	// Main galvanized sheet-metal air-handling plenum housing (center-left).
	plenX0 := -hw + 0.16
	plenX1 := hw * 0.14
	plenY0 := skidH
	plenY1 := h * 0.72
	bs.galvanized.AddBox(plenX0, plenX1, plenY0, plenY1, -hd*0.58, hd*0.58)
	// Standing-seam structural flange ribs around plenum.
	for _, fx := range []float64{plenX0 + 0.04, 0.5 * (plenX0 + plenX1), plenX1 - 0.04} {
		bs.armorSteel.AddBox(fx-0.03, fx+0.03, plenY0, plenY1+0.03, -hd*0.62, hd*0.62)
	}
	// Inspection hatch door on front (+Z) of plenum with chrome latches.
	bs.armorSteel.AddBox(plenX0+0.24, plenX1-0.24, plenY0+0.22, plenY1-0.22, hd*0.58, hd*0.63)
	bs.chromeSteel.AddBox(plenX1-0.34, plenX1-0.28, 0.5*(plenY0+plenY1)-0.08, 0.5*(plenY0+plenY1)+0.08, hd*0.63, hd*0.67)

	// Large circular louvered intake fan housing on left side (-X).
	fanY := 0.5 * (plenY0 + plenY1)
	fanR := min((plenY1-plenY0)*0.38, hd*0.48)
	bs.armorSteel.AddCylinderSegment([3]float64{plenX0 - 0.14, fanY, 0}, [3]float64{plenX0 + 0.02, fanY, 0}, fanR*1.04, fanR*1.04, 20)
	bs.hazardYellow.AddTorus(plenX0-0.14, fanY, 0, fanR*1.02, 0.026, 0, 20, 8)
	// Fan hub and radial blades inside intake cowl.
	bs.darkIron.AddCylinderSegment([3]float64{plenX0 - 0.12, fanY, 0}, [3]float64{plenX0 - 0.02, fanY, 0}, fanR*0.24, fanR*0.24, 12)
	bladeRot := rng.RangeF(0, math.Pi/3.0)
	for i := range 6 {
		a := bladeRot + float64(i)*math.Pi/3.0
		by := fanY + math.Cos(a)*fanR*0.54
		bz := math.Sin(a) * fanR * 0.54
		bs.galvanized.AddOrientedBox([3]float64{plenX0 - 0.08, by, bz}, [3]float64{0.03, fanR * 0.72, 0.11}, a, 0.28, 0)
	}
	// Horizontal protective louver slats across intake face.
	for i := range 7 {
		ly := fanY - fanR*0.78 + float64(i)*(fanR*1.56/6.0)
		bs.darkIron.AddBox(plenX0-0.16, plenX0-0.12, ly-0.012, ly+0.012, -fanR*0.86, fanR*0.86)
	}

	// Bank of 3 vertical cylindrical HEPA / charcoal filtration canisters on the right (+X).
	canR := 0.21
	canY0 := skidH + 0.06
	canY1 := h * 0.74
	for i := range 3 {
		cx := hw*0.36 + float64(i)*0.34
		if cx+canR > hw-0.06 {
			cx = hw - 0.06 - canR
		}
		cz := -hd*0.24 + float64(i%2)*hd*0.48
		bs.olivePaint.AddCylinderY(cx, cz, canY0, canY1, canR, canR, 16)
		bs.galvanized.AddCylinderY(cx, cz, canY1, canY1+0.08, canR*0.92, canR*0.76, 16)
		// Clamp bands around each canister.
		for _, frac := range []float64{0.25, 0.75} {
			by := canY0 + (canY1-canY0)*frac
			bs.darkIron.AddCylinderY(cx, cz, by-0.022, by+0.022, canR+0.012, canR+0.012, 16)
		}
		// Top manifold connector elbow to plenum.
		bs.galvanized.AddCylinderY(cx, cz, canY1+0.08, canY1+0.26, 0.065, 0.065, 10)
		bs.galvanized.AddCylinderSegment([3]float64{cx, canY1 + 0.26, cz}, [3]float64{plenX1 - 0.14, canY1 + 0.26, cz}, 0.065, 0.065, 10)
		bs.galvanized.AddCylinderY(plenX1-0.14, cz, plenY1, canY1+0.26, 0.065, 0.065, 10)
	}

	// Overhead flanged rectangular pressure exhaust duct spanning the top.
	ductY0 := plenY1 + 0.08
	ductY1 := h
	bs.galvanized.AddBox(-hw*0.62, hw*0.64, ductY0, ductY1, -0.28, 0.28)
	// Duct support risers and bolted flange collars.
	bs.galvanized.AddBox(plenX0+0.24, plenX0+0.68, plenY1, ductY0, -0.22, 0.22)
	for _, fx := range []float64{-hw * 0.60, -hw * 0.12, hw * 0.34, hw * 0.62} {
		bs.armorSteel.AddBox(fx-0.025, fx+0.025, ductY0-0.03, ductY1+0.03, -0.32, 0.32)
	}

	// Differential pressure gauge and glowing airflow status indicator on front plenum.
	bs.darkIron.AddBox(plenX0+0.06, plenX0+0.20, plenY1-0.36, plenY1-0.10, hd*0.58, hd*0.64)
	bs.medWhite.AddCylinderSegment([3]float64{plenX0 + 0.13, plenY1 - 0.18, hd * 0.635}, [3]float64{plenX0 + 0.13, plenY1 - 0.18, hd * 0.66}, 0.045, 0.045, 12)
	bs.crtGreen.AddBox(plenX0+0.09, plenX0+0.17, plenY1-0.32, plenY1-0.26, hd*0.635, hd*0.655)
}

// -----------------------------------------------------------------------------
// 8. command-bunker: Curated underground vault vignette combining signature props
// -----------------------------------------------------------------------------
func bnkrBuildCommandBunker(bs *bnkrBuilderSet, w, d, h float64, rng *bnkrRNG) {
	hw := w * 0.5
	hd := d * 0.5
	wallT := 0.42

	// Poured-concrete bunker floor slab with recessed cable trench and hazard walkway strips.
	bs.concrete.AddBox(-hw, hw, 0, 0.16, -hd, hd)
	// Recessed steel floor grate trench running from blast door to comms console.
	bs.darkIron.AddBox(-0.36, 0.36, 0.16, 0.185, -hd+wallT+0.4, hd*0.62)
	for i := range 16 {
		gz := -hd + wallT + 0.6 + float64(i)*0.44
		bs.galvanized.AddBox(-0.34, 0.34, 0.18, 0.195, gz, gz+0.06)
	}
	bnkrAddHazardChevronBar(bs, -hw*0.86, hw*0.86, 0.16, 0.178, hd-0.46, hd-0.22, 24)

	// Rear and side reinforced concrete vault walls (open front/top cutaway for hero readability).
	bs.concrete.AddBox(-hw, hw, 0.16, h, -hd, -hd+wallT)
	bs.concrete.AddBox(-hw, -hw+wallT, 0.16, h, -hd+wallT, hd)
	bs.concrete.AddBox(hw-wallT, hw, 0.16, h, -hd+wallT, hd)

	// Structural reinforced concrete pilasters and overhead steel I-beam ribs.
	for _, zPos := range []float64{-hd + 1.8, 0, hd - 1.8} {
		bs.concrete.AddBox(-hw+wallT, -hw+wallT+0.36, 0.16, h, zPos-0.24, zPos+0.24)
		bs.concrete.AddBox(hw-wallT-0.36, hw-wallT, 0.16, h, zPos-0.24, zPos+0.24)
		// Overhead steel I-beam spanning across the vault.
		bs.armorSteel.AddBox(-hw+wallT, hw-wallT, h-0.32, h-0.06, zPos-0.14, zPos+0.14)
		bs.darkIron.AddBox(-hw+wallT, hw-wallT, h-0.34, h-0.30, zPos-0.22, zPos+0.22)
		// Caged warning lights mounted on the pilasters.
		bnkrAddCagedBeacon(bs, -hw+wallT+0.36, h-0.95, zPos, 0.95)
		bnkrAddCagedBeacon(bs, hw-wallT-0.36, h-0.95, zPos, 0.95)
	}

	// 1. Monumental blast door centered on rear bulkhead wall.
	var doorSet bnkrBuilderSet
	bnkrBuildBlastDoor(&doorSet, 4.20, 1.40, 3.45, rng)
	bnkrMergeSet(bs, &doorSet, 0, 0.16, -hd+wallT+0.52, 0)

	// 2. Cold-War comms console positioned in left-center tactical bay.
	var commsSet bnkrBuilderSet
	bnkrBuildCommsConsole(&commsSet, 2.55, 1.20, 1.82, rng)
	bnkrMergeSet(bs, &commsSet, -hw*0.44, 0.16, 0.65, 0.34)

	// 3. Stocked supply rack along right bulkhead wall.
	var rackSet bnkrBuilderSet
	bnkrBuildSupplyRack(&rackSet, 2.55, 0.92, 2.22, rng)
	bnkrMergeSet(bs, &rackSet, hw-wallT-0.74, 0.16, 1.55, -math.Pi*0.5)

	// 4. Diesel backup generator in rear-right utility bay.
	var genSet bnkrBuilderSet
	bnkrBuildGeneratorUnit(&genSet, 2.65, 1.38, 1.90, rng)
	bnkrMergeSet(bs, &genSet, hw-wallT-1.55, 0.16, -hd+wallT+1.65, 0)

	// 5. Industrial vent-duct scrubber in rear-left utility bay.
	var ventSet bnkrBuilderSet
	bnkrBuildVentDuct(&ventSet, 2.70, 1.38, 2.25, rng)
	bnkrMergeSet(bs, &ventSet, -hw+wallT+1.55, 0.16, -hd+wallT+1.65, 0)

	// 6. Tactical floor briefing table in right-center foreground.
	tblX, tblZ := 1.15, 1.95
	bs.darkIron.AddBox(tblX-0.90, tblX-0.78, 0.16, 0.92, tblZ-0.54, tblZ-0.42)
	bs.darkIron.AddBox(tblX+0.78, tblX+0.90, 0.16, 0.92, tblZ-0.54, tblZ-0.42)
	bs.darkIron.AddBox(tblX-0.90, tblX-0.78, 0.16, 0.92, tblZ+0.42, tblZ+0.54)
	bs.darkIron.AddBox(tblX+0.78, tblX+0.90, 0.16, 0.92, tblZ+0.42, tblZ+0.54)
	bs.olivePaint.AddBox(tblX-0.98, tblX+0.98, 0.92, 1.00, tblZ-0.62, tblZ+0.62)
	// Illuminated tactical map screen inset on briefing table.
	bs.darkIron.AddBox(tblX-0.76, tblX+0.76, 0.99, 1.03, tblZ-0.44, tblZ+0.44)
	bs.crtGreen.AddBox(tblX-0.68, tblX+0.68, 1.02, 1.04, tblZ-0.36, tblZ+0.36)

	// Safety bollards flanking the blast door approach.
	for _, bx := range []float64{-2.35, 2.35} {
		bs.hazardYellow.AddCylinderY(bx, -hd+wallT+1.55, 0.16, 1.04, 0.085, 0.085, 12)
		bs.darkIron.AddCylinderY(bx, -hd+wallT+1.55, 0.16, 0.24, 0.12, 0.11, 12)
		bs.darkIron.AddCylinderY(bx, -hd+wallT+1.55, 0.72, 0.84, 0.088, 0.088, 12)
	}
}

// BuildBunker generates a procedural underground fallout bunker or military command vault prop
// asset with deterministic geometry, outward unit normals, UVs, tangents, Y = 0 grounding,
// and multi-material PBR slots.
func BuildBunker(opts BunkerOptions) (*scenemodel.Built, BunkerReport, error) {
	norm, err := bnkrResolveOptions(opts)
	if err != nil {
		return nil, BunkerReport{}, err
	}

	rng := bnkrNewRNG(norm.seed)
	var bs bnkrBuilderSet

	switch norm.preset {
	case BunkerTypeBlastDoor:
		bnkrBuildBlastDoor(&bs, norm.defDims.Width, norm.defDims.Depth, norm.defDims.Height, rng)
	case BunkerTypeAirlockHatch:
		bnkrBuildAirlockHatch(&bs, norm.defDims.Width, norm.defDims.Depth, norm.defDims.Height, rng)
	case BunkerTypeCommsConsole:
		bnkrBuildCommsConsole(&bs, norm.defDims.Width, norm.defDims.Depth, norm.defDims.Height, rng)
	case BunkerTypeSupplyRack:
		bnkrBuildSupplyRack(&bs, norm.defDims.Width, norm.defDims.Depth, norm.defDims.Height, rng)
	case BunkerTypeGeneratorUnit:
		bnkrBuildGeneratorUnit(&bs, norm.defDims.Width, norm.defDims.Depth, norm.defDims.Height, rng)
	case BunkerTypeBunkAlcove:
		bnkrBuildBunkAlcove(&bs, norm.defDims.Width, norm.defDims.Depth, norm.defDims.Height, rng)
	case BunkerTypeVentDuct:
		bnkrBuildVentDuct(&bs, norm.defDims.Width, norm.defDims.Depth, norm.defDims.Height, rng)
	case BunkerTypeCommandBunker:
		bnkrBuildCommandBunker(&bs, norm.defDims.Width, norm.defDims.Depth, norm.defDims.Height, rng)
	}

	sx := norm.width / norm.defDims.Width
	sy := norm.height / norm.defDims.Height
	sz := norm.depth / norm.defDims.Depth

	minY, _ := bnkrBoundsY(&bs)
	dy := 0.0
	if !math.IsInf(minY, 0) {
		dy = -minY * sy
	}
	for _, b := range bnkrAllBuilders(&bs) {
		b.ScaleShift(sx, sy, sz, dy)
	}

	pal := norm.palette
	type bnkrSlot struct {
		name    string
		builder *bnkrMeshBuilder
		mat     bnkrMatDef
	}
	slots := []bnkrSlot{
		{name: "concrete", builder: &bs.concrete, mat: pal.concrete},
		{name: "armor_steel", builder: &bs.armorSteel, mat: pal.armorSteel},
		{name: "olive_paint", builder: &bs.olivePaint, mat: pal.olivePaint},
		{name: "hazard_yellow", builder: &bs.hazardYellow, mat: pal.hazardYellow},
		{name: "galvanized", builder: &bs.galvanized, mat: pal.galvanized},
		{name: "dark_iron", builder: &bs.darkIron, mat: pal.darkIron},
		{name: "chrome_steel", builder: &bs.chromeSteel, mat: pal.chromeSteel},
		{name: "canvas_cloth", builder: &bs.canvasCloth, mat: pal.canvasCloth},
		{name: "med_white", builder: &bs.medWhite, mat: pal.medWhite},
		{name: "armored_glass", builder: &bs.armoredGlass, mat: pal.armoredGlass},
		{name: "crt_green", builder: &bs.crtGreen, mat: pal.crtGreen},
		{name: "alarm_beacon", builder: &bs.alarmBeacon, mat: pal.alarmBeacon},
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
			return nil, BunkerReport{}, fmt.Errorf("scene: bunker %s %s tangents: %w", norm.preset, sl.name, err)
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
		if sl.mat.Emissive.X > 0 || sl.mat.Emissive.Y > 0 || sl.mat.Emissive.Z > 0 {
			hasEmissive = true
		}

		mat := scenemodel.Material{
			Name:      sl.name,
			BaseColor: sl.mat.Color,
			Roughness: sl.mat.Roughness,
			Metallic:  sl.mat.Metallic,
			Emissive:  sl.mat.Emissive,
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
		return nil, BunkerReport{}, fmt.Errorf("scene: bunker %q produced no geometry", norm.preset)
	}

	nodeName := "bunker_" + strings.ReplaceAll(norm.preset, "-", "_")
	layerRoot := scene3d.NewNode("main")
	meshNode := scene3d.NewNode(nodeName)
	if err := layerRoot.AddChild(meshNode); err != nil {
		return nil, BunkerReport{}, err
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

	report := BunkerReport{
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

// BuildBunkerSceneDoc builds an NSGo Game v4 SceneDoc showcasing the generated underground
// bunker GLB asset under subterranean industrial vault lighting with hero camera framing.
func BuildBunkerSceneDoc(glbRelPath string, report BunkerReport) *sceneformat.SceneDoc {
	pal, ok := bnkrResolvePalette(report.Style)
	if !ok {
		pal, _ = bnkrResolvePalette(DefaultBunkerStyle)
	}

	cx := 0.5 * (report.Bounds.Min[0] + report.Bounds.Max[0])
	cy := 0.5 * (report.Bounds.Min[1] + report.Bounds.Max[1])
	cz := 0.5 * (report.Bounds.Min[2] + report.Bounds.Max[2])

	spanX := max(0.5, report.Bounds.Max[0]-report.Bounds.Min[0])
	spanY := max(0.5, report.Bounds.Max[1]-report.Bounds.Min[1])
	spanZ := max(0.5, report.Bounds.Max[2]-report.Bounds.Min[2])
	radius := 0.5 * math.Sqrt(spanX*spanX+spanY*spanY+spanZ*spanZ)
	dist := max(2.2, radius*2.55)

	az := 0.48
	el := 0.28
	camX := cx + dist*math.Sin(az)*math.Cos(el)
	camY := max(0.65, cy+dist*math.Sin(el))
	camZ := cz + dist*math.Cos(az)*math.Cos(el)
	camPitch, camYaw := bnkrLookAtEuler(camX, camY, camZ, cx, cy, cz)

	fov := float32(45)
	near := float32(0.05)
	far := float32(max(120.0, dist*12.0))

	ambInt := pal.ambInt
	iblInt := pal.iblInt
	expVal := pal.exposure
	fogDensity := pal.fogDensity
	fogMaxOp := float32(0.84)

	keyInt := pal.keyInt
	rimInt := pal.rimInt
	pointInt := pal.pointInt

	modelID := "bunker_" + strings.ReplaceAll(report.Type, "-", "_")

	objects := []sceneformat.ObjectDoc{
		{
			ID:   "hero_cam",
			Name: "Hero Camera",
			X:    bnkrRoundF32(camX),
			Y:    bnkrRoundF32(camY),
			PosZ: bnkrRoundF32(camZ),
			RotX: bnkrRoundF32(camPitch),
			RotY: bnkrRoundF32(camYaw),
			Camera: &sceneformat.Camera3DDoc{
				FOV:     &fov,
				Near:    &near,
				Far:     &far,
				Current: true,
			},
		},
		{
			ID:   "vault_overhead",
			Name: "Vault Overhead Key",
			X:    bnkrRoundF32(cx - dist*0.55),
			Y:    bnkrRoundF32(cy + dist*1.15),
			PosZ: bnkrRoundF32(cz + dist*0.62),
			RotX: -0.78,
			RotY: -0.52,
			Light: &sceneformat.LightDoc{
				Kind:      sceneformat.LightDirectional,
				Color:     pal.keyHex,
				Intensity: &keyInt,
				Shadows:   true,
			},
		},
		{
			ID:   "bulkhead_rim",
			Name: "Bulkhead Rim Light",
			X:    bnkrRoundF32(cx + dist*0.78),
			Y:    bnkrRoundF32(cy + dist*0.46),
			PosZ: bnkrRoundF32(cz - dist*0.76),
			RotX: -0.32,
			RotY: 2.34,
			Light: &sceneformat.LightDoc{
				Kind:      sceneformat.LightDirectional,
				Color:     pal.rimHex,
				Intensity: &rimInt,
			},
		},
		{
			ID:   "alarm_beacon",
			Name: "Warning Beacon Light",
			X:    bnkrRoundF32(cx + spanX*0.24),
			Y:    bnkrRoundF32(max(1.1, spanY*0.68)),
			PosZ: bnkrRoundF32(cz + spanZ*0.32),
			Light: &sceneformat.LightDoc{
				Kind:      sceneformat.LightPoint,
				Color:     pal.pointHex,
				Intensity: &pointInt,
				Range:     bnkrRoundF32(max(6.0, radius*3.2)),
			},
		},
		{
			ID:    modelID,
			Name:  "Bunker " + report.Type,
			Model: glbRelPath,
		},
	}

	return &sceneformat.SceneDoc{
		Version: sceneformat.CurrentVersion,
		Name:    "Underground Bunker - " + report.Type,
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
				HeightFalloff: 0.25,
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

// BuildBunkerSceneYAML builds, validates, and encodes the companion NSGo Game v4
// `.scene.yaml` for a generated underground bunker or command vault asset.
func BuildBunkerSceneYAML(glbRelPath string, report BunkerReport) ([]byte, error) {
	doc := BuildBunkerSceneDoc(glbRelPath, report)
	if err := sceneformat.Validate(doc); err != nil {
		return nil, fmt.Errorf("scene: validate bunker scene: %w", err)
	}
	raw, err := sceneformat.Encode(doc)
	if err != nil {
		return nil, fmt.Errorf("scene: encode bunker scene: %w", err)
	}
	return raw, nil
}

func bnkrLookAtEuler(cx, cy, cz, tx, ty, tz float64) (pitch, yaw float64) {
	dx, dy, dz := tx-cx, ty-cy, tz-cz
	dist := math.Sqrt(dx*dx + dy*dy + dz*dz)
	if dist < 1e-9 {
		return 0, 0
	}
	ux, uy, uz := dx/dist, dy/dist, dz/dist
	pitch = math.Asin(bnkrClamp(uy, -1, 1))
	yaw = math.Atan2(-ux, -uz)
	return pitch, yaw
}

func bnkrRoundF32(v float64) float32 {
	r := math.Round(v*10000) / 10000
	if r == 0 {
		return 0
	}
	return float32(r)
}
