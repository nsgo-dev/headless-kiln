package scenemarina

import (
	"fmt"
	"math"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore4"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/sceneformat"
)

// Supported procedural coastal marina, yacht pier, and fishing village prop presets for BuildMarina.
const (
	MarinaTypeFishingTrawler = "fishing-trawler"
	MarinaTypeWoodenPier     = "wooden-pier"
	MarinaTypeFishStall      = "fish-stall"
	MarinaTypeLobsterTraps   = "lobster-traps"
	MarinaTypeNetRack        = "net-rack"
	MarinaTypeFuelDock       = "fuel-dock"
	MarinaTypeBoathouse      = "boathouse"
	MarinaTypeMarinaCove     = "marina-cove"
)

// Supported coastal regional and atmospheric material styles for BuildMarina.
const (
	MarinaStyleNewEnglandCedar    = "new-england-cedar"
	MarinaStyleMediterraneanWhite = "mediterranean-white"
	MarinaStyleNordicRed          = "nordic-red"
	MarinaStyleFoggyHarbor        = "foggy-harbor"
)

// Default parameters for procedural coastal marina and fishing village prop generation.
const (
	DefaultMarinaType  = MarinaTypeFishingTrawler
	DefaultMarinaStyle = MarinaStyleNewEnglandCedar
	DefaultMarinaSeed  = int64(1)
)

// MarinaTypes returns all 8 supported coastal marina preset names in canonical order.
func MarinaTypes() []string {
	return []string{
		MarinaTypeFishingTrawler,
		MarinaTypeWoodenPier,
		MarinaTypeFishStall,
		MarinaTypeLobsterTraps,
		MarinaTypeNetRack,
		MarinaTypeFuelDock,
		MarinaTypeBoathouse,
		MarinaTypeMarinaCove,
	}
}

// MarinaStyles returns all 4 supported coastal marina style names in canonical order.
func MarinaStyles() []string {
	return []string{
		MarinaStyleNewEnglandCedar,
		MarinaStyleMediterraneanWhite,
		MarinaStyleNordicRed,
		MarinaStyleFoggyHarbor,
	}
}

// MarinaOptions configures procedural coastal marina, yacht pier, and fishing village prop generation.
// Generated assets rest flush on Y = 0 with deterministic geometry, UVs, outward unit normals,
// tangents, and multi-material PBR slots.
type MarinaOptions struct {
	Type   string  `json:"type,omitempty"`
	Style  string  `json:"style,omitempty"`
	Width  float64 `json:"width,omitempty"`
	Depth  float64 `json:"depth,omitempty"`
	Height float64 `json:"height,omitempty"`
	Seed   int64   `json:"seed,omitempty"`
}

// MarinaReport summarizes a generated procedural coastal marina or fishing village asset.
type MarinaReport struct {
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

type MrnaMatDef struct {
	Color     math3d.Vec4 `json:"-" yaml:"-" xml:"-"`
	Roughness float32     `json:"-" yaml:"-" xml:"-"`
	Metallic  float32     `json:"-" yaml:"-" xml:"-"`
	Emissive  math3d.Vec3 `json:"-" yaml:"-" xml:"-"`
}

type mrnaPalette struct {
	PierTimber    MrnaMatDef `json:"-" yaml:"-" xml:"-"`
	DarkPiling    MrnaMatDef
	HullPaint     MrnaMatDef `json:"-" yaml:"-" xml:"-"`
	TrimWhite     MrnaMatDef `json:"-" yaml:"-" xml:"-"`
	RoofShingle   MrnaMatDef `json:"-" yaml:"-" xml:"-"`
	AwningStripe  MrnaMatDef
	RopeFiber     MrnaMatDef `json:"-" yaml:"-" xml:"-"`
	BrassHardware MrnaMatDef
	IronSteel     MrnaMatDef `json:"-" yaml:"-" xml:"-"`
	RubberFender  MrnaMatDef
	GlassFloat    MrnaMatDef `json:"-" yaml:"-" xml:"-"`
	IceShimmer    MrnaMatDef `json:"-" yaml:"-" xml:"-"`
	FishCatch     MrnaMatDef
	LanternGlow   MrnaMatDef `json:"-" yaml:"-" xml:"-"`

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

type mrnaDefaults struct {
	Width  float64 `json:"-" yaml:"-" xml:"-"`
	Depth  float64 `json:"-" yaml:"-" xml:"-"`
	Height float64 `json:"-" yaml:"-" xml:"-"`
}

func mrnaDefaultDims(preset string) (mrnaDefaults, bool) {
	switch preset {
	case MarinaTypeFishingTrawler:
		return mrnaDefaults{Width: 3.20, Depth: 8.40, Height: 4.40}, true
	case MarinaTypeWoodenPier:
		return mrnaDefaults{Width: 3.40, Depth: 6.20, Height: 2.35}, true
	case MarinaTypeFishStall:
		return mrnaDefaults{Width: 3.40, Depth: 2.20, Height: 2.65}, true
	case MarinaTypeLobsterTraps:
		return mrnaDefaults{Width: 2.40, Depth: 2.00, Height: 1.55}, true
	case MarinaTypeNetRack:
		return mrnaDefaults{Width: 3.60, Depth: 1.50, Height: 2.40}, true
	case MarinaTypeFuelDock:
		return mrnaDefaults{Width: 2.80, Depth: 2.20, Height: 2.50}, true
	case MarinaTypeBoathouse:
		return mrnaDefaults{Width: 6.40, Depth: 7.40, Height: 5.20}, true
	case MarinaTypeMarinaCove:
		return mrnaDefaults{Width: 14.40, Depth: 12.20, Height: 5.40}, true
	default:
		return mrnaDefaults{}, false
	}
}

func mrnaResolvePalette(style string) (mrnaPalette, bool) {
	switch style {
	case MarinaStyleNewEnglandCedar:
		return mrnaPalette{
			PierTimber:    MrnaMatDef{Color: math3d.Vec4{X: 0.46, Y: 0.39, Z: 0.31, W: 1}, Roughness: 0.86, Metallic: 0.0},
			DarkPiling:    MrnaMatDef{Color: math3d.Vec4{X: 0.24, Y: 0.19, Z: 0.14, W: 1}, Roughness: 0.90, Metallic: 0.0},
			HullPaint:     MrnaMatDef{Color: math3d.Vec4{X: 0.16, Y: 0.28, Z: 0.42, W: 1}, Roughness: 0.52, Metallic: 0.06},
			TrimWhite:     MrnaMatDef{Color: math3d.Vec4{X: 0.90, Y: 0.89, Z: 0.84, W: 1}, Roughness: 0.62, Metallic: 0.0},
			RoofShingle:   MrnaMatDef{Color: math3d.Vec4{X: 0.32, Y: 0.34, Z: 0.36, W: 1}, Roughness: 0.84, Metallic: 0.02},
			AwningStripe:  MrnaMatDef{Color: math3d.Vec4{X: 0.72, Y: 0.18, Z: 0.15, W: 1}, Roughness: 0.76, Metallic: 0.0},
			RopeFiber:     MrnaMatDef{Color: math3d.Vec4{X: 0.68, Y: 0.58, Z: 0.40, W: 1}, Roughness: 0.92, Metallic: 0.0},
			BrassHardware: MrnaMatDef{Color: math3d.Vec4{X: 0.82, Y: 0.65, Z: 0.28, W: 1}, Roughness: 0.32, Metallic: 0.88},
			IronSteel:     MrnaMatDef{Color: math3d.Vec4{X: 0.28, Y: 0.31, Z: 0.34, W: 1}, Roughness: 0.46, Metallic: 0.82},
			RubberFender:  MrnaMatDef{Color: math3d.Vec4{X: 0.12, Y: 0.13, Z: 0.14, W: 1}, Roughness: 0.84, Metallic: 0.02},
			GlassFloat:    MrnaMatDef{Color: math3d.Vec4{X: 0.24, Y: 0.68, Z: 0.60, W: 0.76}, Roughness: 0.12, Metallic: 0.06},
			IceShimmer:    MrnaMatDef{Color: math3d.Vec4{X: 0.74, Y: 0.88, Z: 0.94, W: 1}, Roughness: 0.16, Metallic: 0.08},
			FishCatch:     MrnaMatDef{Color: math3d.Vec4{X: 0.48, Y: 0.60, Z: 0.68, W: 1}, Roughness: 0.28, Metallic: 0.42},
			LanternGlow:   MrnaMatDef{Color: math3d.Vec4{X: 0.98, Y: 0.86, Z: 0.58, W: 1}, Roughness: 0.24, Metallic: 0.0, Emissive: math3d.Vec3{X: 1.55, Y: 1.05, Z: 0.42}},
			skyZenith:     "#3b6ea5",
			skyHorizon:    "#d8e4ec",
			skyGround:     "#2e4a5b",
			ambientHex:    "#b7cad8",
			fogHex:        "#cfdbe3",
			keyHex:        "#fff3dc",
			rimHex:        "#9ec4df",
			pointHex:      "#ffbe66",
			ambInt:        0.48,
			iblInt:        0.55,
			keyInt:        2.30,
			rimInt:        0.70,
			pointInt:      1.65,
			fogDensity:    0.011,
			exposure:      1.02,
		}, true
	case MarinaStyleMediterraneanWhite:
		return mrnaPalette{
			PierTimber:    MrnaMatDef{Color: math3d.Vec4{X: 0.64, Y: 0.54, Z: 0.40, W: 1}, Roughness: 0.80, Metallic: 0.0},
			DarkPiling:    MrnaMatDef{Color: math3d.Vec4{X: 0.38, Y: 0.30, Z: 0.22, W: 1}, Roughness: 0.86, Metallic: 0.0},
			HullPaint:     MrnaMatDef{Color: math3d.Vec4{X: 0.14, Y: 0.42, Z: 0.72, W: 1}, Roughness: 0.46, Metallic: 0.05},
			TrimWhite:     MrnaMatDef{Color: math3d.Vec4{X: 0.95, Y: 0.94, Z: 0.90, W: 1}, Roughness: 0.58, Metallic: 0.0},
			RoofShingle:   MrnaMatDef{Color: math3d.Vec4{X: 0.72, Y: 0.36, Z: 0.22, W: 1}, Roughness: 0.78, Metallic: 0.0},
			AwningStripe:  MrnaMatDef{Color: math3d.Vec4{X: 0.16, Y: 0.48, Z: 0.76, W: 1}, Roughness: 0.72, Metallic: 0.0},
			RopeFiber:     MrnaMatDef{Color: math3d.Vec4{X: 0.76, Y: 0.68, Z: 0.50, W: 1}, Roughness: 0.90, Metallic: 0.0},
			BrassHardware: MrnaMatDef{Color: math3d.Vec4{X: 0.86, Y: 0.70, Z: 0.30, W: 1}, Roughness: 0.28, Metallic: 0.90},
			IronSteel:     MrnaMatDef{Color: math3d.Vec4{X: 0.34, Y: 0.38, Z: 0.42, W: 1}, Roughness: 0.44, Metallic: 0.80},
			RubberFender:  MrnaMatDef{Color: math3d.Vec4{X: 0.16, Y: 0.17, Z: 0.19, W: 1}, Roughness: 0.82, Metallic: 0.02},
			GlassFloat:    MrnaMatDef{Color: math3d.Vec4{X: 0.22, Y: 0.74, Z: 0.80, W: 0.74}, Roughness: 0.10, Metallic: 0.06},
			IceShimmer:    MrnaMatDef{Color: math3d.Vec4{X: 0.66, Y: 0.90, Z: 0.96, W: 1}, Roughness: 0.14, Metallic: 0.10},
			FishCatch:     MrnaMatDef{Color: math3d.Vec4{X: 0.52, Y: 0.66, Z: 0.76, W: 1}, Roughness: 0.26, Metallic: 0.44},
			LanternGlow:   MrnaMatDef{Color: math3d.Vec4{X: 1.00, Y: 0.90, Z: 0.66, W: 1}, Roughness: 0.22, Metallic: 0.0, Emissive: math3d.Vec3{X: 1.35, Y: 0.96, Z: 0.45}},
			skyZenith:     "#1e6ec7",
			skyHorizon:    "#d8eef8",
			skyGround:     "#1d667e",
			ambientHex:    "#cde4f2",
			fogHex:        "#d8ecf5",
			keyHex:        "#fff7e2",
			rimHex:        "#8cd0f2",
			pointHex:      "#ffd080",
			ambInt:        0.54,
			iblInt:        0.62,
			keyInt:        2.55,
			rimInt:        0.74,
			pointInt:      1.35,
			fogDensity:    0.007,
			exposure:      1.05,
		}, true
	case MarinaStyleNordicRed:
		return mrnaPalette{
			PierTimber:    MrnaMatDef{Color: math3d.Vec4{X: 0.52, Y: 0.44, Z: 0.34, W: 1}, Roughness: 0.84, Metallic: 0.0},
			DarkPiling:    MrnaMatDef{Color: math3d.Vec4{X: 0.22, Y: 0.19, Z: 0.17, W: 1}, Roughness: 0.90, Metallic: 0.0},
			HullPaint:     MrnaMatDef{Color: math3d.Vec4{X: 0.58, Y: 0.14, Z: 0.12, W: 1}, Roughness: 0.58, Metallic: 0.04},
			TrimWhite:     MrnaMatDef{Color: math3d.Vec4{X: 0.92, Y: 0.92, Z: 0.90, W: 1}, Roughness: 0.58, Metallic: 0.0},
			RoofShingle:   MrnaMatDef{Color: math3d.Vec4{X: 0.18, Y: 0.20, Z: 0.23, W: 1}, Roughness: 0.82, Metallic: 0.04},
			AwningStripe:  MrnaMatDef{Color: math3d.Vec4{X: 0.66, Y: 0.16, Z: 0.14, W: 1}, Roughness: 0.76, Metallic: 0.0},
			RopeFiber:     MrnaMatDef{Color: math3d.Vec4{X: 0.64, Y: 0.56, Z: 0.42, W: 1}, Roughness: 0.92, Metallic: 0.0},
			BrassHardware: MrnaMatDef{Color: math3d.Vec4{X: 0.80, Y: 0.62, Z: 0.26, W: 1}, Roughness: 0.34, Metallic: 0.86},
			IronSteel:     MrnaMatDef{Color: math3d.Vec4{X: 0.24, Y: 0.27, Z: 0.31, W: 1}, Roughness: 0.44, Metallic: 0.84},
			RubberFender:  MrnaMatDef{Color: math3d.Vec4{X: 0.11, Y: 0.12, Z: 0.14, W: 1}, Roughness: 0.86, Metallic: 0.02},
			GlassFloat:    MrnaMatDef{Color: math3d.Vec4{X: 0.30, Y: 0.62, Z: 0.54, W: 0.78}, Roughness: 0.14, Metallic: 0.05},
			IceShimmer:    MrnaMatDef{Color: math3d.Vec4{X: 0.78, Y: 0.88, Z: 0.94, W: 1}, Roughness: 0.16, Metallic: 0.08},
			FishCatch:     MrnaMatDef{Color: math3d.Vec4{X: 0.46, Y: 0.58, Z: 0.66, W: 1}, Roughness: 0.28, Metallic: 0.45},
			LanternGlow:   MrnaMatDef{Color: math3d.Vec4{X: 0.99, Y: 0.84, Z: 0.52, W: 1}, Roughness: 0.22, Metallic: 0.0, Emissive: math3d.Vec3{X: 1.75, Y: 1.12, Z: 0.40}},
			skyZenith:     "#355273",
			skyHorizon:    "#c9d8e4",
			skyGround:     "#283d4f",
			ambientHex:    "#adc2d4",
			fogHex:        "#c8d5e0",
			keyHex:        "#ffedd0",
			rimHex:        "#95b8d6",
			pointHex:      "#ffae48",
			ambInt:        0.44,
			iblInt:        0.50,
			keyInt:        2.15,
			rimInt:        0.72,
			pointInt:      1.85,
			fogDensity:    0.014,
			exposure:      1.00,
		}, true
	case MarinaStyleFoggyHarbor:
		return mrnaPalette{
			PierTimber:    MrnaMatDef{Color: math3d.Vec4{X: 0.34, Y: 0.31, Z: 0.27, W: 1}, Roughness: 0.78, Metallic: 0.02},
			DarkPiling:    MrnaMatDef{Color: math3d.Vec4{X: 0.16, Y: 0.15, Z: 0.14, W: 1}, Roughness: 0.82, Metallic: 0.04},
			HullPaint:     MrnaMatDef{Color: math3d.Vec4{X: 0.24, Y: 0.34, Z: 0.33, W: 1}, Roughness: 0.56, Metallic: 0.08},
			TrimWhite:     MrnaMatDef{Color: math3d.Vec4{X: 0.76, Y: 0.78, Z: 0.76, W: 1}, Roughness: 0.66, Metallic: 0.0},
			RoofShingle:   MrnaMatDef{Color: math3d.Vec4{X: 0.22, Y: 0.25, Z: 0.27, W: 1}, Roughness: 0.80, Metallic: 0.05},
			AwningStripe:  MrnaMatDef{Color: math3d.Vec4{X: 0.62, Y: 0.32, Z: 0.18, W: 1}, Roughness: 0.78, Metallic: 0.0},
			RopeFiber:     MrnaMatDef{Color: math3d.Vec4{X: 0.52, Y: 0.46, Z: 0.35, W: 1}, Roughness: 0.90, Metallic: 0.0},
			BrassHardware: MrnaMatDef{Color: math3d.Vec4{X: 0.68, Y: 0.56, Z: 0.28, W: 1}, Roughness: 0.42, Metallic: 0.80},
			IronSteel:     MrnaMatDef{Color: math3d.Vec4{X: 0.22, Y: 0.24, Z: 0.26, W: 1}, Roughness: 0.52, Metallic: 0.82},
			RubberFender:  MrnaMatDef{Color: math3d.Vec4{X: 0.10, Y: 0.11, Z: 0.12, W: 1}, Roughness: 0.80, Metallic: 0.03},
			GlassFloat:    MrnaMatDef{Color: math3d.Vec4{X: 0.26, Y: 0.58, Z: 0.54, W: 0.78}, Roughness: 0.14, Metallic: 0.06},
			IceShimmer:    MrnaMatDef{Color: math3d.Vec4{X: 0.64, Y: 0.76, Z: 0.82, W: 1}, Roughness: 0.18, Metallic: 0.08},
			FishCatch:     MrnaMatDef{Color: math3d.Vec4{X: 0.42, Y: 0.52, Z: 0.58, W: 1}, Roughness: 0.30, Metallic: 0.40},
			LanternGlow:   MrnaMatDef{Color: math3d.Vec4{X: 1.00, Y: 0.80, Z: 0.42, W: 1}, Roughness: 0.20, Metallic: 0.0, Emissive: math3d.Vec3{X: 2.35, Y: 1.48, Z: 0.50}},
			skyZenith:     "#4c5c68",
			skyHorizon:    "#9aa8b0",
			skyGround:     "#29343a",
			ambientHex:    "#95a4ad",
			fogHex:        "#9eaab2",
			keyHex:        "#dce4e8",
			rimHex:        "#7e96a3",
			pointHex:      "#ffa638",
			ambInt:        0.38,
			iblInt:        0.44,
			keyInt:        1.55,
			rimInt:        0.62,
			pointInt:      2.35,
			fogDensity:    0.032,
			exposure:      0.98,
		}, true
	default:
		return mrnaPalette{}, false
	}
}

type mrnaResolvedOpts struct {
	Preset  string      `json:"-" yaml:"-" xml:"-"`
	Style   string      `json:"-" yaml:"-" xml:"-"`
	Palette mrnaPalette `json:"-" yaml:"-" xml:"-"`
	DefDims mrnaDefaults
	Width   float64
	Depth   float64 `json:"-" yaml:"-" xml:"-"`
	Height  float64
	Seed    int64 `json:"-" yaml:"-" xml:"-"`
}

func MrnaResolveOptions(opts MarinaOptions) (mrnaResolvedOpts, error) {
	preset := strings.ToLower(strings.TrimSpace(opts.Type))
	if preset == "" {
		preset = DefaultMarinaType
	}
	defDims, ok := mrnaDefaultDims(preset)
	if !ok {
		return mrnaResolvedOpts{}, fmt.Errorf("scene: unsupported marina type %q (want one of: %s)", opts.Type, strings.Join(MarinaTypes(), ", "))
	}

	style := strings.ToLower(strings.TrimSpace(opts.Style))
	if style == "" {
		style = DefaultMarinaStyle
	}
	pal, ok := mrnaResolvePalette(style)
	if !ok {
		return mrnaResolvedOpts{}, fmt.Errorf("scene: unsupported marina style %q (want one of: %s)", opts.Style, strings.Join(MarinaStyles(), ", "))
	}

	if opts.Width < 0 || math.IsNaN(opts.Width) || math.IsInf(opts.Width, 0) {
		return mrnaResolvedOpts{}, fmt.Errorf("scene: marina width must be non-negative, got %v", opts.Width)
	}
	if opts.Depth < 0 || math.IsNaN(opts.Depth) || math.IsInf(opts.Depth, 0) {
		return mrnaResolvedOpts{}, fmt.Errorf("scene: marina depth must be non-negative, got %v", opts.Depth)
	}
	if opts.Height < 0 || math.IsNaN(opts.Height) || math.IsInf(opts.Height, 0) {
		return mrnaResolvedOpts{}, fmt.Errorf("scene: marina height must be non-negative, got %v", opts.Height)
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
		seed = DefaultMarinaSeed
	}

	return mrnaResolvedOpts{
		Preset:  preset,
		Style:   style,
		Palette: pal,
		DefDims: defDims,
		Width:   w,
		Depth:   d,
		Height:  h,
		Seed:    seed,
	}, nil
}

// Deterministic xorshift64* PRNG for marina variations.
type mrnaRNG struct {
	state uint64
}

func MrnaNewRNG(seed int64) *mrnaRNG {
	s := uint64(seed) ^ 0x517cc1b727220a95
	if s == 0 {
		s = 0x9e3779b97f4a7c15
	}
	return &mrnaRNG{state: s}
}

func (r *mrnaRNG) NextU64() uint64 {
	x := r.state
	x ^= x >> 12
	x ^= x << 25
	x ^= x >> 27
	r.state = x
	return x * 0x2545f4914f6cdd1d
}

func (r *mrnaRNG) NextF() float64 {
	return float64(r.NextU64()>>11) / float64(uint64(1)<<53)
}

func (r *mrnaRNG) RangeF(lo, hi float64) float64 {
	return lo + (hi-lo)*r.NextF()
}

// mrnaMeshBuilder accumulates indexed triangle geometry with world-scale UVs and outward unit normals.
type MrnaMeshBuilder struct {
	Pos []math3d.Vec3 `json:"-" yaml:"-" xml:"-"`
	Nrm []math3d.Vec3 `json:"-" yaml:"-" xml:"-"`
	Uv  []math3d.Vec2 `json:"-" yaml:"-" xml:"-"`
	Idx []uint32      `json:"-" yaml:"-" xml:"-"`
}

func mrnaNormalize3(v [3]float64) [3]float64 {
	l := math.Sqrt(v[0]*v[0] + v[1]*v[1] + v[2]*v[2])
	if l < 1e-12 {
		return [3]float64{0, 1, 0}
	}
	return [3]float64{v[0] / l, v[1] / l, v[2] / l}
}

func mrnaCross3(a, b [3]float64) [3]float64 {
	return [3]float64{
		a[1]*b[2] - a[2]*b[1],
		a[2]*b[0] - a[0]*b[2],
		a[0]*b[1] - a[1]*b[0],
	}
}

func mrnaSub3(a, b [3]float64) [3]float64 {
	return [3]float64{a[0] - b[0], a[1] - b[1], a[2] - b[2]}
}

func mrnaClamp(v, lo, hi float64) float64 {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

func mrnaTriplanarUV(p, n [3]float64) math3d.Vec2 {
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

func (b *MrnaMeshBuilder) AddVertex(p, n [3]float64, uv math3d.Vec2) uint32 {
	id := uint32(len(b.Pos))
	b.Pos = append(b.Pos, math3d.Vec3{X: float32(p[0]), Y: float32(p[1]), Z: float32(p[2])})
	b.Nrm = append(b.Nrm, math3d.Vec3{X: float32(n[0]), Y: float32(n[1]), Z: float32(n[2])})
	b.Uv = append(b.Uv, uv)
	return id
}

func (b *MrnaMeshBuilder) AddTri(p0, p1, p2, n [3]float64) {
	nn := mrnaNormalize3(n)
	i0 := b.AddVertex(p0, nn, mrnaTriplanarUV(p0, nn))
	i1 := b.AddVertex(p1, nn, mrnaTriplanarUV(p1, nn))
	i2 := b.AddVertex(p2, nn, mrnaTriplanarUV(p2, nn))
	b.Idx = append(b.Idx, i0, i1, i2)
}

func (b *MrnaMeshBuilder) AddQuad(p0, p1, p2, p3, n [3]float64) {
	nn := mrnaNormalize3(n)
	i0 := b.AddVertex(p0, nn, mrnaTriplanarUV(p0, nn))
	i1 := b.AddVertex(p1, nn, mrnaTriplanarUV(p1, nn))
	i2 := b.AddVertex(p2, nn, mrnaTriplanarUV(p2, nn))
	i3 := b.AddVertex(p3, nn, mrnaTriplanarUV(p3, nn))
	b.Idx = append(b.Idx, i0, i1, i2, i0, i2, i3)
}

func (b *MrnaMeshBuilder) AddBox(x0, x1, y0, y1, z0, z1 float64) {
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

func (b *MrnaMeshBuilder) AddOrientedBox(center, size [3]float64, pitch, yaw, roll float64) {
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

func (b *MrnaMeshBuilder) AddCylinderY(cx, cz, y0, y1, rBot, rTop float64, segs int) {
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

		n0 := mrnaNormalize3([3]float64{c0, slope, s0})
		n1 := mrnaNormalize3([3]float64{c1, slope, s1})

		if rBot > 1e-7 && rTop > 1e-7 {
			i0 := b.AddVertex(pb0, n0, mrnaTriplanarUV(pb0, n0))
			i1 := b.AddVertex(pt0, n0, mrnaTriplanarUV(pt0, n0))
			i2 := b.AddVertex(pt1, n1, mrnaTriplanarUV(pt1, n1))
			i3 := b.AddVertex(pb1, n1, mrnaTriplanarUV(pb1, n1))
			b.Idx = append(b.Idx, i0, i1, i2, i0, i2, i3)
		} else if rBot > 1e-7 {
			nm := mrnaNormalize3([3]float64{0.5 * (c0 + c1), slope, 0.5 * (s0 + s1)})
			b.AddTri(pb0, pt0, pb1, nm)
		} else {
			nm := mrnaNormalize3([3]float64{0.5 * (c0 + c1), slope, 0.5 * (s0 + s1)})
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

func (b *MrnaMeshBuilder) AddCylinderSegment(p0, p1 [3]float64, r0, r1 float64, segs int) {
	axis := mrnaSub3(p1, p0)
	length := math.Sqrt(axis[0]*axis[0] + axis[1]*axis[1] + axis[2]*axis[2])
	if length < 1e-7 || (r0 <= 1e-7 && r1 <= 1e-7) || segs < 3 {
		return
	}
	dir := [3]float64{axis[0] / length, axis[1] / length, axis[2] / length}
	up := [3]float64{0, 1, 0}
	if math.Abs(dir[1]) > 0.92 {
		up = [3]float64{1, 0, 0}
	}
	uAxis := mrnaNormalize3(mrnaCross3(up, dir))
	vAxis := mrnaNormalize3(mrnaCross3(dir, uAxis))
	slope := (r0 - r1) / length

	ringPt := func(base [3]float64, r, ang float64) ([3]float64, [3]float64) {
		ca, sa := math.Cos(ang), math.Sin(ang)
		rad := [3]float64{
			ca*uAxis[0] + sa*vAxis[0],
			ca*uAxis[1] + sa*vAxis[1],
			ca*uAxis[2] + sa*vAxis[2],
		}
		p := [3]float64{base[0] + r*rad[0], base[1] + r*rad[1], base[2] + r*rad[2]}
		n := mrnaNormalize3([3]float64{rad[0] + slope*dir[0], rad[1] + slope*dir[1], rad[2] + slope*dir[2]})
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
			i0 := b.AddVertex(b0, nb0, mrnaTriplanarUV(b0, nb0))
			i1 := b.AddVertex(b1, nb1, mrnaTriplanarUV(b1, nb1))
			i2 := b.AddVertex(t1, nt1, mrnaTriplanarUV(t1, nt1))
			i3 := b.AddVertex(t0, nt0, mrnaTriplanarUV(t0, nt0))
			b.Idx = append(b.Idx, i0, i1, i2, i0, i2, i3)
		} else if r0 > 1e-7 {
			b.AddTri(b0, b1, t0, mrnaCross3(mrnaSub3(b1, b0), mrnaSub3(t0, b0)))
		} else {
			b.AddTri(t0, b0, t1, mrnaCross3(mrnaSub3(b0, t0), mrnaSub3(t1, t0)))
		}

		if r0 > 1e-7 {
			b.AddTri(p0, b1, b0, negDir)
		}
		if r1 > 1e-7 {
			b.AddTri(p1, t0, t1, dir)
		}
	}
}

func (b *MrnaMeshBuilder) AddEllipsoid(cx, cy, cz, rx, ry, rz float64, rings, segs int) {
	if rx <= 1e-7 || ry <= 1e-7 || rz <= 1e-7 || rings < 2 || segs < 3 {
		return
	}
	pt := func(phi, theta float64) ([3]float64, [3]float64) {
		sp, cp := math.Sin(phi), math.Cos(phi)
		st, ct := math.Sin(theta), math.Cos(theta)
		p := [3]float64{cx + rx*sp*ct, cy + ry*cp, cz + rz*sp*st}
		n := mrnaNormalize3([3]float64{(sp * ct) / rx, cp / ry, (sp * st) / rz})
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
				i0 := b.AddVertex(v00, n00, mrnaTriplanarUV(v00, n00))
				i1 := b.AddVertex(v11, n11, mrnaTriplanarUV(v11, n11))
				i2 := b.AddVertex(v10, n10, mrnaTriplanarUV(v10, n10))
				b.Idx = append(b.Idx, i0, i1, i2)
			} else if r == rings-1 {
				i0 := b.AddVertex(v00, n00, mrnaTriplanarUV(v00, n00))
				i1 := b.AddVertex(v01, n01, mrnaTriplanarUV(v01, n01))
				i2 := b.AddVertex(v10, n10, mrnaTriplanarUV(v10, n10))
				b.Idx = append(b.Idx, i0, i1, i2)
			} else {
				i0 := b.AddVertex(v00, n00, mrnaTriplanarUV(v00, n00))
				i1 := b.AddVertex(v01, n01, mrnaTriplanarUV(v01, n01))
				i2 := b.AddVertex(v11, n11, mrnaTriplanarUV(v11, n11))
				i3 := b.AddVertex(v10, n10, mrnaTriplanarUV(v10, n10))
				b.Idx = append(b.Idx, i0, i1, i2, i0, i2, i3)
			}
		}
	}
}

// addTorus emits a closed torus with its hole axis along axis ('x', 'y', or 'z').
func (b *MrnaMeshBuilder) AddTorus(cx, cy, cz, majorR, minorR float64, majorSegs, minorSegs int, axis byte) {
	if majorR <= 1e-7 || minorR <= 1e-7 || majorSegs < 4 || minorSegs < 3 {
		return
	}
	pt := func(u, v float64) ([3]float64, [3]float64) {
		cu, su := math.Cos(u), math.Sin(u)
		cv, sv := math.Cos(v), math.Sin(v)
		r := majorR + minorR*cv
		var lx, ly, lz, nx, ny, nz float64
		switch axis {
		case 'x':
			lx, ly, lz = minorR*sv, r*cu, r*su
			nx, ny, nz = sv, cv*cu, cv*su
		case 'z':
			lx, ly, lz = r*cu, r*su, minorR*sv
			nx, ny, nz = cv*cu, cv*su, sv
		default: // 'y'
			lx, ly, lz = r*cu, minorR*sv, r*su
			nx, ny, nz = cv*cu, sv, cv*su
		}
		p := [3]float64{cx + lx, cy + ly, cz + lz}
		n := mrnaNormalize3([3]float64{nx, ny, nz})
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
			i0 := b.AddVertex(p00, n00, mrnaTriplanarUV(p00, n00))
			i1 := b.AddVertex(p01, n01, mrnaTriplanarUV(p01, n01))
			i2 := b.AddVertex(p11, n11, mrnaTriplanarUV(p11, n11))
			i3 := b.AddVertex(p10, n10, mrnaTriplanarUV(p10, n10))
			b.Idx = append(b.Idx, i0, i1, i2, i0, i2, i3)
		}
	}
}

func (b *MrnaMeshBuilder) AddArchRing(cx, cy, z0, z1, innerR, outerR float64, segs int) {
	if z1 <= z0+1e-7 || outerR <= innerR+1e-7 || segs < 3 {
		return
	}
	for i := range segs {
		a0 := math.Pi * float64(i) / float64(segs)
		a1 := math.Pi * float64(i+1) / float64(segs)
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

func (b *MrnaMeshBuilder) Translate(dx, dy, dz float64) {
	fdx, fdy, fdz := float32(dx), float32(dy), float32(dz)
	for i := range b.Pos {
		b.Pos[i].X += fdx
		b.Pos[i].Y += fdy
		b.Pos[i].Z += fdz
	}
}

func (b *MrnaMeshBuilder) RotateY(yaw float64) {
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

func (b *MrnaMeshBuilder) InternalAppendFrom(src *MrnaMeshBuilder) {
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

func (b *MrnaMeshBuilder) ScaleShift(sx, sy, sz, dy float64) {
	invX, invY, invZ := 1.0/sx, 1.0/sy, 1.0/sz
	for i := range b.Pos {
		b.Pos[i].X = float32(float64(b.Pos[i].X) * sx)
		b.Pos[i].Y = float32(float64(b.Pos[i].Y)*sy + dy)
		b.Pos[i].Z = float32(float64(b.Pos[i].Z) * sz)

		n := mrnaNormalize3([3]float64{
			float64(b.Nrm[i].X) * invX,
			float64(b.Nrm[i].Y) * invY,
			float64(b.Nrm[i].Z) * invZ,
		})
		b.Nrm[i] = math3d.Vec3{X: float32(n[0]), Y: float32(n[1]), Z: float32(n[2])}
	}
}

type MrnaBuilderSet struct {
	PierTimber    MrnaMeshBuilder `json:"-" yaml:"-" xml:"-"`
	DarkPiling    MrnaMeshBuilder `json:"-" yaml:"-" xml:"-"`
	HullPaint     MrnaMeshBuilder `json:"-" yaml:"-" xml:"-"`
	TrimWhite     MrnaMeshBuilder
	RoofShingle   MrnaMeshBuilder `json:"-" yaml:"-" xml:"-"`
	AwningStripe  MrnaMeshBuilder `json:"-" yaml:"-" xml:"-"`
	RopeFiber     MrnaMeshBuilder
	BrassHardware MrnaMeshBuilder `json:"-" yaml:"-" xml:"-"`
	IronSteel     MrnaMeshBuilder `json:"-" yaml:"-" xml:"-"`
	RubberFender  MrnaMeshBuilder `json:"-" yaml:"-" xml:"-"`
	GlassFloat    MrnaMeshBuilder
	IceShimmer    MrnaMeshBuilder `json:"-" yaml:"-" xml:"-"`
	FishCatch     MrnaMeshBuilder
	LanternGlow   MrnaMeshBuilder `json:"-" yaml:"-" xml:"-"`
}

func MrnaAllBuilders(bs *MrnaBuilderSet) []*MrnaMeshBuilder {
	return []*MrnaMeshBuilder{
		&bs.PierTimber,
		&bs.DarkPiling,
		&bs.HullPaint,
		&bs.TrimWhite,
		&bs.RoofShingle,
		&bs.AwningStripe,
		&bs.RopeFiber,
		&bs.BrassHardware,
		&bs.IronSteel,
		&bs.RubberFender,
		&bs.GlassFloat,
		&bs.IceShimmer,
		&bs.FishCatch,
		&bs.LanternGlow,
	}
}

func MrnaBoundsY(bs *MrnaBuilderSet) (float64, float64) {
	minY, maxY := math.Inf(1), math.Inf(-1)
	for _, b := range MrnaAllBuilders(bs) {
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

func mrnaMergePlaced(dst, src *MrnaBuilderSet, yaw, tx, ty, tz float64) {
	srcList := MrnaAllBuilders(src)
	dstList := MrnaAllBuilders(dst)
	for i := range srcList {
		srcList[i].RotateY(yaw)
		srcList[i].Translate(tx, ty, tz)
		dstList[i].InternalAppendFrom(srcList[i])
	}
}

// mrnaAddLantern adds a hanging brass pier lantern centered at (cx, topY, cz) hanging downward.
func mrnaAddLantern(bs *MrnaBuilderSet, cx, topY, cz, scale float64) {
	s := scale
	// Suspension chain/rod
	bs.IronSteel.AddCylinderY(cx, cz, topY-0.16*s, topY, 0.015*s, 0.015*s, 6)
	// Brass cap & finial
	bs.BrassHardware.AddCylinderY(cx, cz, topY-0.22*s, topY-0.15*s, 0.14*s, 0.04*s, 10)
	// Glowing glass core
	bs.LanternGlow.AddCylinderY(cx, cz, topY-0.44*s, topY-0.22*s, 0.085*s, 0.10*s, 10)
	// Corner brass cage struts
	for i := range 4 {
		a := math.Pi*0.25 + 0.5*math.Pi*float64(i)
		px, pz := cx+0.105*s*math.Cos(a), cz+0.105*s*math.Sin(a)
		bs.BrassHardware.AddCylinderY(px, pz, topY-0.46*s, topY-0.21*s, 0.012*s, 0.012*s, 6)
	}
	// Brass base bowl
	bs.BrassHardware.AddCylinderY(cx, cz, topY-0.51*s, topY-0.44*s, 0.045*s, 0.11*s, 10)
}

// mrnaAddCrate adds a slatted wooden fish crate resting at y0.
func mrnaAddCrate(bs *MrnaBuilderSet, cx, y0, cz, w, h, d, yaw float64, withIceAndFish bool, rng *mrnaRNG) {
	var local MrnaBuilderSet
	hw, hd := w*0.5, d*0.5
	post := 0.045
	// Corner posts
	for _, sx := range []float64{-hw + post*0.5, hw - post*0.5} {
		for _, sz := range []float64{-hd + post*0.5, hd - post*0.5} {
			local.DarkPiling.AddBox(sx-post*0.5, sx+post*0.5, 0, h, sz-post*0.5, sz+post*0.5)
		}
	}
	// Bottom floor
	local.PierTimber.AddBox(-hw+0.01, hw-0.01, 0, 0.03, -hd+0.01, hd-0.01)
	// Horizontal slats on all 4 sides
	slats := 3
	for i := range slats {
		sy0 := 0.04 + float64(i)*(h-0.06)/float64(slats)
		sy1 := sy0 + (h-0.08)/float64(slats)*0.72
		local.PierTimber.AddBox(-hw, hw, sy0, sy1, hd-0.022, hd)
		local.PierTimber.AddBox(-hw, hw, sy0, sy1, -hd, -hd+0.022)
		local.PierTimber.AddBox(hw-0.022, hw, sy0, sy1, -hd+0.02, hd-0.02)
		local.PierTimber.AddBox(-hw, -hw+0.022, sy0, sy1, -hd+0.02, hd-0.02)
	}
	if withIceAndFish {
		iceY := h * 0.72
		local.IceShimmer.AddBox(-hw+0.03, hw-0.03, 0.03, iceY, -hd+0.03, hd-0.03)
		for f := range 3 {
			fx := -hw*0.45 + float64(f)*hw*0.45 + rng.RangeF(-0.03, 0.03)
			fz := rng.RangeF(-hd*0.25, hd*0.25)
			local.FishCatch.AddEllipsoid(fx, iceY+0.03, fz, 0.055, 0.032, 0.16, 6, 8)
		}
	}
	mrnaMergePlaced(bs, &local, yaw, cx, y0, cz)
}

// mrnaAddRopeCoil adds a spiral-stacked coil of mooring rope resting on y0.
func mrnaAddRopeCoil(bs *MrnaBuilderSet, cx, y0, cz, outerR, ropeR float64, layers int) {
	for l := range layers {
		ly := y0 + ropeR + float64(l)*ropeR*1.65
		rings := 3
		for r := range rings {
			rad := outerR - float64(r)*ropeR*1.85
			if rad < ropeR*1.4 {
				continue
			}
			bs.RopeFiber.AddTorus(cx, ly, cz, rad, ropeR, 14, 6, 'y')
		}
	}
}

// mrnaAddBollard adds a weathered mooring bollard with wrapped rope resting on y0.
func mrnaAddBollard(bs *MrnaBuilderSet, cx, y0, cz, height float64) {
	// Iron base plate
	bs.IronSteel.AddCylinderY(cx, cz, y0, y0+0.04, 0.17, 0.16, 12)
	// Timber or iron core post
	bs.DarkPiling.AddCylinderY(cx, cz, y0+0.04, y0+height*0.86, 0.11, 0.10, 12)
	// Flared cap
	bs.IronSteel.AddCylinderY(cx, cz, y0+height*0.84, y0+height, 0.12, 0.145, 12)
	// Cross horn bar
	bs.IronSteel.AddCylinderSegment(
		[3]float64{cx - 0.19, y0 + height*0.72, cz},
		[3]float64{cx + 0.19, y0 + height*0.72, cz},
		0.032, 0.032, 8,
	)
	// Wrapped rope turns
	for i := range 3 {
		ry := y0 + 0.12 + float64(i)*0.068
		bs.RopeFiber.AddTorus(cx, ry, cz, 0.125, 0.032, 14, 6, 'y')
	}
}

// Preset 1: fishing-trawler
func MrnaBuildFishingTrawler(bs *MrnaBuilderSet, w, d, h float64, rng *mrnaRNG) {
	// Timber keel cradle blocks resting flush on y = 0 so the trawler stands cleanly on ground/drydock.
	cradleH := 0.24
	for _, zOff := range []float64{-d * 0.26, d * 0.18} {
		bs.DarkPiling.AddBox(-w*0.26, w*0.26, 0, cradleH*0.55, zOff-0.14, zOff+0.14)
		bs.DarkPiling.AddBox(-w*0.30, -w*0.18, cradleH*0.50, cradleH*1.35, zOff-0.11, zOff+0.11)
		bs.DarkPiling.AddBox(w*0.18, w*0.30, cradleH*0.50, cradleH*1.35, zOff-0.11, zOff+0.11)
	}

	// Longitudinal hull stations from stern (-d/2) to bow (+d/2).
	hullStations := 12
	keelY := cradleH * 0.55
	deckY := 1.28
	halfD := d * 0.5
	halfW := w * 0.5

	type station struct {
		z      float64
		wKeel  float64
		wChine float64
		wGunw  float64
		yKeel  float64
		yChine float64
		yGunw  float64
	}
	st := make([]station, hullStations+1)
	for i := range hullStations + 1 {
		t := float64(i) / float64(hullStations) // 0=stern, 1=bow
		z := -halfD + t*d
		// Beam profile: full stern, widest midship, sharp pointed bow.
		var beam float64
		if t < 0.55 {
			beam = 0.78 + 0.22*math.Sin((t/0.55)*math.Pi*0.5)
		} else {
			u := (t - 0.55) / 0.45
			beam = math.Cos(u * math.Pi * 0.5)
		}
		if beam < 0.04 {
			beam = 0.04
		}
		sheer := 0.24 * math.Pow(t, 2.0) // bow rises gracefully
		rocker := 0.14 * math.Pow(math.Max(0, t-0.65)/0.35, 1.8)
		st[i] = station{
			z:      z,
			wKeel:  halfW * beam * 0.28,
			wChine: halfW * beam * 0.86,
			wGunw:  halfW * beam * 1.00,
			yKeel:  keelY + rocker,
			yChine: keelY + 0.52 + rocker*0.5,
			yGunw:  deckY + sheer,
		}
	}

	const (
		bulwarkH = 0.28
		railW    = 0.08 // from the gunwale in to the inner face of the bulwark
	)
	// The inner face of the bulwark runs from the rail down to the deck, or past its edge where the deck is wider. At the bow the two sides meet.
	bulwarkTop := func(s station) float64 { return math.Max(0, s.wGunw-railW) }
	bulwarkFoot := func(s station) float64 { return math.Min(bulwarkTop(s), s.wGunw*0.94) }

	// Loft outer hull strips (keel->chine in darkPiling anti-fouling, chine->gunwale in hullPaint).
	for i := range hullStations {
		a, b := st[i], st[i+1]
		// Bottom flat keel plate
		p0 := [3]float64{-a.wKeel, a.yKeel, a.z}
		p1 := [3]float64{a.wKeel, a.yKeel, a.z}
		p2 := [3]float64{b.wKeel, b.yKeel, b.z}
		p3 := [3]float64{-b.wKeel, b.yKeel, b.z}
		bs.DarkPiling.AddQuad(p0, p1, p2, p3, [3]float64{0, -1, 0})

		// Starboard (+X) & Port (-X) lower bilge (keel to chine)
		for _, side := range []float64{1, -1} {
			kA := [3]float64{side * a.wKeel, a.yKeel, a.z}
			cA := [3]float64{side * a.wChine, a.yChine, a.z}
			cB := [3]float64{side * b.wChine, b.yChine, b.z}
			kB := [3]float64{side * b.wKeel, b.yKeel, b.z}
			if side > 0 {
				n := mrnaCross3(mrnaSub3(cA, kA), mrnaSub3(kB, kA))
				bs.DarkPiling.AddQuad(kA, cA, cB, kB, n)
			} else {
				n := mrnaCross3(mrnaSub3(kB, kA), mrnaSub3(cA, kA))
				bs.DarkPiling.AddQuad(kA, kB, cB, cA, n)
			}

			// Upper freeboard (chine to gunwale) in hullPaint
			gA := [3]float64{side * a.wGunw, a.yGunw, a.z}
			gB := [3]float64{side * b.wGunw, b.yGunw, b.z}
			if side > 0 {
				n := mrnaCross3(mrnaSub3(gA, cA), mrnaSub3(cB, cA))
				bs.HullPaint.AddQuad(cA, gA, gB, cB, n)
			} else {
				n := mrnaCross3(mrnaSub3(cB, cA), mrnaSub3(gA, cA))
				bs.HullPaint.AddQuad(cA, cB, gB, gA, n)
			}

			// White rub rail & raised bulwark cap
			rA := [3]float64{side * (a.wGunw + 0.03), a.yGunw + bulwarkH, a.z}
			rB := [3]float64{side * (b.wGunw + 0.03), b.yGunw + bulwarkH, b.z}
			if side > 0 {
				n := mrnaCross3(mrnaSub3(rA, gA), mrnaSub3(gB, gA))
				bs.TrimWhite.AddQuad(gA, rA, rB, gB, n)
			} else {
				n := mrnaCross3(mrnaSub3(gB, gA), mrnaSub3(rA, gA))
				bs.TrimWhite.AddQuad(gA, gB, rB, rA, n)
			}
			// Top rail cap
			riA := [3]float64{side * bulwarkTop(a), a.yGunw + bulwarkH, a.z}
			riB := [3]float64{side * bulwarkTop(b), b.yGunw + bulwarkH, b.z}
			if side > 0 {
				bs.PierTimber.AddQuad(riA, rA, rB, riB, [3]float64{0, 1, 0})
			} else {
				bs.PierTimber.AddQuad(rA, riA, riB, rB, [3]float64{0, 1, 0})
			}
			// Inner face of the bulwark
			fA := [3]float64{side * bulwarkFoot(a), a.yGunw - 0.04, a.z}
			fB := [3]float64{side * bulwarkFoot(b), b.yGunw - 0.04, b.z}
			bs.TrimWhite.AddQuad(riA, riB, fB, fA, [3]float64{-side, 0, 0})
		}

		// Deck planking strip between port and starboard gunwales
		dA0 := [3]float64{-a.wGunw * 0.94, a.yGunw - 0.04, a.z}
		dA1 := [3]float64{a.wGunw * 0.94, a.yGunw - 0.04, a.z}
		dB1 := [3]float64{b.wGunw * 0.94, b.yGunw - 0.04, b.z}
		dB0 := [3]float64{-b.wGunw * 0.94, b.yGunw - 0.04, b.z}
		bs.PierTimber.AddQuad(dA0, dA1, dB1, dB0, [3]float64{0, 1, 0})
	}

	// Stern transom closure
	s0 := st[0]
	bs.HullPaint.AddQuad(
		[3]float64{-s0.wChine, s0.yChine, s0.z},
		[3]float64{-s0.wGunw, s0.yGunw, s0.z},
		[3]float64{s0.wGunw, s0.yGunw, s0.z},
		[3]float64{s0.wChine, s0.yChine, s0.z},
		[3]float64{0, 0, -1},
	)
	bs.HullPaint.AddQuad(
		[3]float64{-s0.wGunw, s0.yGunw, s0.z},
		[3]float64{-s0.wGunw - 0.03, s0.yGunw + bulwarkH, s0.z},
		[3]float64{s0.wGunw + 0.03, s0.yGunw + bulwarkH, s0.z},
		[3]float64{s0.wGunw, s0.yGunw, s0.z},
		[3]float64{0, 0, -1},
	)
	bs.DarkPiling.AddQuad(
		[3]float64{-s0.wKeel, s0.yKeel, s0.z},
		[3]float64{-s0.wChine, s0.yChine, s0.z},
		[3]float64{s0.wChine, s0.yChine, s0.z},
		[3]float64{s0.wKeel, s0.yKeel, s0.z},
		[3]float64{0, 0, -1},
	)
	// Rail and inner face of the transom
	topIn, footIn := bulwarkTop(s0), bulwarkFoot(s0)
	bs.PierTimber.AddQuad(
		[3]float64{-topIn, s0.yGunw + bulwarkH, s0.z + railW},
		[3]float64{topIn, s0.yGunw + bulwarkH, s0.z + railW},
		[3]float64{topIn, s0.yGunw + bulwarkH, s0.z},
		[3]float64{-topIn, s0.yGunw + bulwarkH, s0.z},
		[3]float64{0, 1, 0},
	)
	bs.TrimWhite.AddQuad(
		[3]float64{-footIn, s0.yGunw - 0.04, s0.z + railW},
		[3]float64{footIn, s0.yGunw - 0.04, s0.z + railW},
		[3]float64{topIn, s0.yGunw + bulwarkH, s0.z + railW},
		[3]float64{-topIn, s0.yGunw + bulwarkH, s0.z + railW},
		[3]float64{0, 0, 1},
	)

	// Stem, which closes the narrow front of the hull
	bow := st[hullStations]
	stem := func(b *MrnaMeshBuilder, w0, y0, w1, y1 float64) {
		b.AddQuad([3]float64{-w0, y0, bow.z}, [3]float64{w0, y0, bow.z}, [3]float64{w1, y1, bow.z}, [3]float64{-w1, y1, bow.z}, [3]float64{0, 0, 1})
	}
	stem(&bs.DarkPiling, bow.wKeel, bow.yKeel, bow.wChine, bow.yChine)
	stem(&bs.HullPaint, bow.wChine, bow.yChine, bow.wGunw, bow.yGunw)
	stem(&bs.TrimWhite, bow.wGunw, bow.yGunw, bow.wGunw+0.03, bow.yGunw+bulwarkH)

	// Wheelhouse cabin (slightly forward of midship)
	cabW := w * 0.54
	cabZ0 := -0.40
	cabZ1 := 1.75
	cabY0 := deckY
	cabY1 := deckY + 1.55
	bs.TrimWhite.AddBox(-cabW*0.5, cabW*0.5, cabY0, cabY1, cabZ0, cabZ1)
	// Overhanging cabin roof + dark trim
	bs.RoofShingle.AddBox(-cabW*0.5-0.12, cabW*0.5+0.12, cabY1, cabY1+0.10, cabZ0-0.14, cabZ1+0.18)
	// Warm glowing cabin windows (front + sides)
	bs.LanternGlow.AddBox(-cabW*0.38, cabW*0.38, cabY0+0.68, cabY1-0.24, cabZ1-0.02, cabZ1+0.03)
	bs.IronSteel.AddBox(-0.04, 0.04, cabY0+0.66, cabY1-0.22, cabZ1+0.01, cabZ1+0.05) // center mullion
	for _, side := range []float64{-1, 1} {
		wx0 := side * (cabW*0.5 - 0.02)
		wx1 := side * (cabW*0.5 + 0.03)
		if wx0 > wx1 {
			wx0, wx1 = wx1, wx0
		}
		bs.LanternGlow.AddBox(wx0, wx1, cabY0+0.72, cabY1-0.28, cabZ0+0.35, cabZ1-0.30)
	}
	// Exhaust funnel & roof radar dome
	bs.IronSteel.AddCylinderY(cabW*0.26, cabZ0+0.25, cabY1+0.08, cabY1+0.92, 0.11, 0.09, 10)
	bs.AwningStripe.AddCylinderY(cabW*0.26, cabZ0+0.25, cabY1+0.68, cabY1+0.84, 0.105, 0.098, 10)
	bs.BrassHardware.AddCylinderY(-cabW*0.18, cabZ1-0.35, cabY1+0.08, cabY1+0.36, 0.05, 0.04, 8)
	bs.TrimWhite.AddBox(-cabW*0.18-0.26, -cabW*0.18+0.26, cabY1+0.34, cabY1+0.44, cabZ1-0.42, cabZ1-0.28)

	// Main mast and angled cargo/net boom derrick
	mastZ := cabZ0 - 0.35
	mastTopY := h
	bs.DarkPiling.AddCylinderY(0, mastZ, deckY, mastTopY, 0.095, 0.055, 10)
	// Cross yardarm
	bs.DarkPiling.AddCylinderSegment(
		[3]float64{-0.95, mastTopY - 0.55, mastZ},
		[3]float64{0.95, mastTopY - 0.55, mastZ},
		0.038, 0.038, 8,
	)
	// Angled boom extending aft over the working deck
	boomTip := [3]float64{0, mastTopY - 0.65, -halfD + 0.85}
	bs.DarkPiling.AddCylinderSegment([3]float64{0, deckY + 0.85, mastZ - 0.06}, boomTip, 0.062, 0.042, 8)
	// Rigging lines (mast top to bow, boom tip, and port/starboard shrouds)
	bs.RopeFiber.AddCylinderSegment([3]float64{0, mastTopY - 0.10, mastZ}, boomTip, 0.018, 0.018, 6)
	bs.RopeFiber.AddCylinderSegment([3]float64{0, mastTopY - 0.15, mastZ}, [3]float64{0, deckY + 0.45, halfD - 0.35}, 0.016, 0.016, 6)
	bs.RopeFiber.AddCylinderSegment([3]float64{0, mastTopY - 0.25, mastZ}, [3]float64{-halfW * 0.86, deckY + 0.22, mastZ - 0.2}, 0.016, 0.016, 6)
	bs.RopeFiber.AddCylinderSegment([3]float64{0, mastTopY - 0.25, mastZ}, [3]float64{halfW * 0.86, deckY + 0.22, mastZ - 0.2}, 0.016, 0.016, 6)
	// Masthead lantern
	bs.LanternGlow.AddEllipsoid(0, mastTopY+0.06, mastZ, 0.08, 0.10, 0.08, 6, 8)

	// Aft net winch drum on working deck
	winchZ := -halfD * 0.46
	bs.IronSteel.AddBox(-0.62, -0.50, deckY-0.02, deckY+0.68, winchZ-0.22, winchZ+0.22)
	bs.IronSteel.AddBox(0.50, 0.62, deckY-0.02, deckY+0.68, winchZ-0.22, winchZ+0.22)
	bs.IronSteel.AddCylinderSegment([3]float64{-0.54, deckY + 0.44, winchZ}, [3]float64{0.54, deckY + 0.44, winchZ}, 0.24, 0.24, 12)
	bs.RopeFiber.AddCylinderSegment([3]float64{-0.42, deckY + 0.44, winchZ}, [3]float64{0.42, deckY + 0.44, winchZ}, 0.28, 0.28, 12)

	// Rubber tire fenders hung along both sides of the hull
	for _, side := range []float64{-1, 1} {
		for _, zOff := range []float64{-2.1, -0.4, 1.3} {
			fenderX := side * (halfW*0.92 + 0.08)
			fenderY := deckY - 0.18 + rng.RangeF(-0.04, 0.04)
			bs.RubberFender.AddTorus(fenderX, fenderY, zOff, 0.22, 0.085, 12, 6, 'x')
			bs.RopeFiber.AddCylinderSegment([3]float64{fenderX - side*0.06, fenderY + 0.20, zOff}, [3]float64{side * (halfW * 0.86), deckY + 0.25, zOff}, 0.018, 0.018, 6)
		}
	}

	// Deck crates & rope coil on aft deck
	mrnaAddCrate(bs, -0.58, deckY-0.03, -halfD+1.05, 0.72, 0.42, 0.54, 0.12, true, rng)
	mrnaAddRopeCoil(bs, 0.55, deckY-0.03, -halfD+1.15, 0.30, 0.035, 3)
}

// Preset 2: wooden-pier
func MrnaBuildWoodenPier(bs *MrnaBuilderSet, w, d, h float64, rng *mrnaRNG) {
	deckY := 1.12
	pilingR := 0.145
	halfW, halfD := w*0.5, d*0.5

	// Vertical timber pilings in pairs along Z, with front/back bollard pilings rising above deck.
	rows := 4
	for r := range rows {
		z := -halfD + 0.55 + float64(r)*(d-1.10)/float64(rows-1)
		for _, sx := range []float64{-halfW + 0.28, halfW - 0.28} {
			topY := deckY - 0.04
			if r == 0 || r == rows-1 {
				topY = deckY + 0.72 // mooring piling extending above deck
			}
			bs.DarkPiling.AddCylinderY(sx, z, 0, topY, pilingR*1.06, pilingR*0.96, 10)
			if topY > deckY {
				// Rope wrap around tall mooring pilings
				for k := range 4 {
					bs.RopeFiber.AddTorus(sx, deckY+0.24+float64(k)*0.065, z, pilingR+0.025, 0.028, 12, 6, 'y')
				}
				// Brass/iron cap ring
				bs.IronSteel.AddCylinderY(sx, z, topY-0.04, topY+0.02, pilingR*1.02, pilingR*1.00, 10)
			}
		}
		// Cross cap beam under deck
		bs.DarkPiling.AddBox(-halfW+0.12, halfW-0.12, deckY-0.22, deckY-0.06, z-0.11, z+0.11)
		// Diagonal X-bracing between pilings
		bs.DarkPiling.AddCylinderSegment(
			[3]float64{-halfW + 0.28, 0.20, z},
			[3]float64{halfW - 0.28, deckY - 0.18, z},
			0.055, 0.055, 6,
		)
		bs.DarkPiling.AddCylinderSegment(
			[3]float64{halfW - 0.28, 0.20, z},
			[3]float64{-halfW + 0.28, deckY - 0.18, z},
			0.055, 0.055, 6,
		)
	}

	// Longitudinal stringers
	for _, sx := range []float64{-halfW + 0.42, 0, halfW - 0.42} {
		bs.DarkPiling.AddBox(sx-0.08, sx+0.08, deckY-0.14, deckY-0.02, -halfD+0.12, halfD-0.12)
	}

	// Individual deck planks with subtle deterministic variation
	planks := 22
	plankStep := d / float64(planks)
	for i := range planks {
		z0 := -halfD + float64(i)*plankStep + 0.015
		z1 := z0 + plankStep - 0.032
		yJitter := rng.RangeF(-0.006, 0.008)
		xJitter := rng.RangeF(-0.025, 0.025)
		bs.PierTimber.AddBox(-halfW+xJitter, halfW+xJitter, deckY-0.02, deckY+0.055+yJitter, z0, z1)
	}

	// Edge curb rails
	for _, sx := range []float64{-halfW + 0.06, halfW - 0.06} {
		bs.PierTimber.AddBox(sx-0.05, sx+0.05, deckY+0.05, deckY+0.14, -halfD+0.80, halfD-0.80)
	}

	// Rope-wrapped mooring bollards mid-pier
	mrnaAddBollard(bs, -halfW+0.34, deckY+0.05, 0.0, 0.48)
	mrnaAddBollard(bs, halfW-0.34, deckY+0.05, 0.0, 0.48)

	// Life-ring post with painted life preserver and hanging lantern
	postX := halfW - 0.34
	postZ := -halfD + 1.55
	postTop := h
	bs.PierTimber.AddBox(postX-0.065, postX+0.065, deckY+0.04, postTop, postZ-0.065, postZ+0.065)
	// Cross arm for lantern
	bs.PierTimber.AddBox(postX-0.55, postX+0.06, postTop-0.18, postTop-0.09, postZ-0.05, postZ+0.05)
	mrnaAddLantern(bs, postX-0.44, postTop-0.18, postZ, 0.85)

	// Life ring mounted on post
	ringY := deckY + 0.88
	bs.TrimWhite.AddTorus(postX-0.12, ringY, postZ, 0.28, 0.075, 16, 8, 'x')
	// Red quadrant bands around the life ring
	for i := range 4 {
		a := float64(i) * math.Pi * 0.5
		by := ringY + 0.28*math.Cos(a)
		bz := postZ + 0.28*math.Sin(a)
		bs.AwningStripe.AddOrientedBox([3]float64{postX - 0.12, by, bz}, [3]float64{0.165, 0.11, 0.165}, a, 0, 0)
	}
	// Coiled mooring rope beside the post
	mrnaAddRopeCoil(bs, -halfW+0.68, deckY+0.05, halfD-1.15, 0.34, 0.036, 3)
}

// Preset 3: fish-stall
func MrnaBuildFishStall(bs *MrnaBuilderSet, w, d, h float64, rng *mrnaRNG) {
	halfW, halfD := w*0.5, d*0.5
	counterH := 0.94
	postHFront := h - 0.22
	postHBack := h

	// Base plank platform flush on y = 0
	bs.DarkPiling.AddBox(-halfW, halfW, 0, 0.08, -halfD, halfD)

	// Four timber corner posts
	postT := 0.11
	for _, sx := range []float64{-halfW + 0.12, halfW - 0.12} {
		bs.PierTimber.AddBox(sx-postT*0.5, sx+postT*0.5, 0.08, postHBack, -halfD+0.12-postT*0.5, -halfD+0.12+postT*0.5)
		bs.PierTimber.AddBox(sx-postT*0.5, sx+postT*0.5, 0.08, postHFront, halfD-0.12-postT*0.5, halfD-0.12+postT*0.5)
	}
	// Cross header beams
	bs.PierTimber.AddBox(-halfW+0.06, halfW-0.06, postHFront-0.12, postHFront, halfD-0.18, halfD-0.06)
	bs.PierTimber.AddBox(-halfW+0.06, halfW-0.06, postHBack-0.12, postHBack, -halfD+0.06, -halfD+0.18)

	// Counter cabinet body with planked front apron
	bs.PierTimber.AddBox(-halfW+0.14, halfW-0.14, 0.08, counterH, -halfD+0.20, halfD-0.22)
	// Front apron vertical slats
	for i := range 9 {
		sx := -halfW + 0.24 + float64(i)*(w-0.48)/8.0
		bs.TrimWhite.AddBox(sx-0.04, sx+0.04, 0.14, counterH-0.06, halfD-0.22, halfD-0.19)
	}

	// Dual iced catch troughs tilted slightly toward the front (+Z)
	troughW := (w - 0.64) * 0.5
	for _, side := range []float64{-1, 1} {
		tx := side * (troughW*0.5 + 0.09)
		// Trough wooden rim
		bs.DarkPiling.AddBox(tx-troughW*0.5, tx+troughW*0.5, counterH, counterH+0.14, -halfD+0.30, halfD-0.28)
		// Shimmering ice bed inside trough
		bs.IceShimmer.AddBox(tx-troughW*0.44, tx+troughW*0.44, counterH+0.06, counterH+0.19, -halfD+0.36, halfD-0.34)
		// Sculpted fish lined up on the ice
		for f := range 4 {
			fx := tx - troughW*0.32 + float64(f)*(troughW*0.64)/3.0 + rng.RangeF(-0.02, 0.02)
			fz := rng.RangeF(-0.12, 0.12)
			bs.FishCatch.AddEllipsoid(fx, counterH+0.22, fz, 0.06, 0.036, 0.24, 6, 8)
			// Tail fin
			bs.FishCatch.AddOrientedBox([3]float64{fx, counterH + 0.22, fz - 0.26}, [3]float64{0.02, 0.08, 0.09}, 0, 0, 0)
		}
	}

	// Striped sloped canvas awning (alternating awningStripe and trimWhite)
	stripes := 8
	awW := w + 0.36
	stripeW := awW / float64(stripes)
	awDepth := d + 0.52
	slopeAng := math.Atan2(postHBack-postHFront, d)
	awCenterY := 0.5*(postHBack+postHFront) + 0.06
	for i := range stripes {
		sx := -awW*0.5 + (float64(i)+0.5)*stripeW
		target := &bs.AwningStripe
		if i%2 == 1 {
			target = &bs.TrimWhite
		}
		target.AddOrientedBox([3]float64{sx, awCenterY, 0.06}, [3]float64{stripeW - 0.004, 0.055, awDepth}, slopeAng, 0, 0)
		// Front scalloped valance flap
		target.AddBox(sx-stripeW*0.49, sx+stripeW*0.49, postHFront-0.26, postHFront-0.02, halfD+0.26, halfD+0.30)
	}

	// Hanging brass balance scale suspended from the front header beam
	scaleX := 0.0
	scaleZ := halfD - 0.12
	scaleTopY := postHFront - 0.12
	bs.BrassHardware.AddCylinderY(scaleX, scaleZ, scaleTopY-0.38, scaleTopY, 0.014, 0.014, 6)
	bs.BrassHardware.AddCylinderY(scaleX, scaleZ, scaleTopY-0.52, scaleTopY-0.38, 0.11, 0.11, 12) // dial housing
	bs.TrimWhite.AddCylinderY(scaleX, scaleZ+0.02, scaleTopY-0.50, scaleTopY-0.40, 0.08, 0.08, 12)
	// Brass pan hanging by 3 chains
	panY := scaleTopY - 0.90
	bs.BrassHardware.AddCylinderY(scaleX, scaleZ, panY, panY+0.05, 0.18, 0.24, 14)
	for i := range 3 {
		a := 2.0 * math.Pi * float64(i) / 3.0
		bs.BrassHardware.AddCylinderSegment(
			[3]float64{scaleX, scaleTopY - 0.52, scaleZ},
			[3]float64{scaleX + 0.21*math.Cos(a), panY + 0.04, scaleZ + 0.21*math.Sin(a)},
			0.008, 0.008, 5,
		)
	}

	// Hanging dock lantern on left post
	mrnaAddLantern(bs, -halfW+0.26, postHFront-0.10, halfD-0.08, 0.72)

	// Side wooden crates resting on ground beside the stall
	mrnaAddCrate(bs, -halfW+0.44, 0.08, halfD-0.38, 0.64, 0.36, 0.48, 0.18, true, rng)
	mrnaAddCrate(bs, halfW-0.46, 0.08, halfD-0.36, 0.60, 0.34, 0.46, -0.22, false, rng)
}

// mrnaAddLobsterPot adds a single slatted wooden lobster trap with netting and bait funnel.
func mrnaAddLobsterPot(bs *MrnaBuilderSet, cx, y0, cz, w, h, d, yaw float64) {
	var local MrnaBuilderSet
	hw, hd := w*0.5, d*0.5
	// Bottom timber runners & base slats
	local.DarkPiling.AddBox(-hw, hw, 0, 0.045, -hd, -hd+0.06)
	local.DarkPiling.AddBox(-hw, hw, 0, 0.045, hd-0.06, hd)
	for i := range 4 {
		sz := -hd + 0.09 + float64(i)*(d-0.18)/3.0
		local.PierTimber.AddBox(-hw+0.02, hw-0.02, 0.04, 0.068, sz-0.025, sz+0.025)
	}
	// Three arched wooden ribs along X
	for _, rx := range []float64{-hw + 0.04, 0, hw - 0.04} {
		local.PierTimber.AddBox(rx-0.022, rx+0.022, 0.04, h*0.52, -hd, -hd+0.04)
		local.PierTimber.AddBox(rx-0.022, rx+0.022, 0.04, h*0.52, hd-0.04, hd)
		local.PierTimber.AddOrientedBox([3]float64{rx, h * 0.76, -hd * 0.52}, [3]float64{0.04, h * 0.56, 0.04}, 0.58, 0, 0)
		local.PierTimber.AddOrientedBox([3]float64{rx, h * 0.76, hd * 0.52}, [3]float64{0.04, h * 0.56, 0.04}, -0.58, 0, 0)
	}
	// Longitudinal wood lath slats over sides and top arch
	lathAngles := []float64{-1.1, -0.75, -0.38, 0.0, 0.38, 0.75, 1.1}
	for _, a := range lathAngles {
		lz := math.Sin(a) * hd * 0.94
		ly := h*0.44 + math.Cos(a)*h*0.52
		local.PierTimber.AddOrientedBox([3]float64{0, ly, lz}, [3]float64{w, 0.026, 0.055}, -a*0.8, 0, 0)
	}
	// Rope mesh end funnels
	for _, side := range []float64{-1, 1} {
		local.RopeFiber.AddTorus(side*(hw-0.06), h*0.48, 0, h*0.24, 0.018, 10, 5, 'x')
		local.RopeFiber.AddCylinderSegment(
			[3]float64{side * (hw - 0.02), h * 0.48, -hd * 0.45},
			[3]float64{side * (hw - 0.02), h * 0.48, hd * 0.45},
			0.012, 0.012, 5,
		)
	}
	// Brick ballast weight inside bottom
	local.IronSteel.AddBox(-0.14, 0.14, 0.068, 0.14, -0.08, 0.08)
	mrnaMergePlaced(bs, &local, yaw, cx, y0, cz)
}

// Preset 4: lobster-traps
func MrnaBuildLobsterTraps(bs *MrnaBuilderSet, w, d, h float64, rng *mrnaRNG) {
	potW, potH, potD := 1.05, 0.52, 0.68
	// Bottom tier: 2 traps side by side
	mrnaAddLobsterPot(bs, -0.38, 0, -0.18, potW, potH, potD, 0.14+rng.RangeF(-0.08, 0.08))
	mrnaAddLobsterPot(bs, 0.42, 0, 0.24, potW, potH, potD, -0.26+rng.RangeF(-0.08, 0.08))
	// Second tier: stacked angled trap
	mrnaAddLobsterPot(bs, -0.10, potH-0.01, -0.02, potW*0.96, potH, potD*0.96, 0.48+rng.RangeF(-0.08, 0.08))
	// Third tier: top trap tilted slightly
	mrnaAddLobsterPot(bs, -0.16, potH*2-0.02, -0.06, potW*0.90, potH*0.94, potD*0.92, -0.18)

	// Coiled mooring rope beside the stack
	mrnaAddRopeCoil(bs, -0.78, 0, 0.58, 0.34, 0.036, 4)

	// Painted cork/wooden float buoys with vertical spindle sticks and rope tethers
	buoySpecs := [][3]float64{
		{0.78, 0.0, -0.45},
		{0.96, 0.0, -0.12},
		{0.58, 0.0, -0.68},
	}
	for i, bp := range buoySpecs {
		bx, bz := bp[0], bp[2]
		// Lower painted cone/ellipsoid
		bs.TrimWhite.AddCylinderY(bx, bz, 0, 0.24, 0.07, 0.13, 10)
		if i%2 == 0 {
			bs.AwningStripe.AddCylinderY(bx, bz, 0.24, 0.42, 0.13, 0.05, 10)
		} else {
			bs.HullPaint.AddCylinderY(bx, bz, 0.24, 0.42, 0.13, 0.05, 10)
		}
		// Wooden spindle stick
		bs.PierTimber.AddCylinderY(bx, bz, 0.42, 0.68, 0.018, 0.015, 6)
		// Rope tether to trap stack
		bs.RopeFiber.AddCylinderSegment([3]float64{bx, 0.05, bz}, [3]float64{0.35, 0.18, 0.05}, 0.016, 0.016, 6)
	}
	// Translucent glass float nestled by the rope coil
	bs.GlassFloat.AddEllipsoid(-0.56, 0.14, 0.72, 0.14, 0.14, 0.14, 8, 12)
	bs.RopeFiber.AddTorus(-0.56, 0.14, 0.72, 0.142, 0.014, 12, 5, 'y')
	bs.RopeFiber.AddTorus(-0.56, 0.14, 0.72, 0.142, 0.014, 12, 5, 'x')
	_ = w
	_ = d
	_ = h
}

// Preset 5: net-rack
func MrnaBuildNetRack(bs *MrnaBuilderSet, w, d, h float64, rng *mrnaRNG) {
	halfW, halfD := w*0.5, d*0.5
	legR := 0.068
	ridgeY := h - 0.12

	// Left and right A-frame timber supports
	for _, sx := range []float64{-halfW + 0.28, halfW - 0.28} {
		// Front and back angled legs
		bs.DarkPiling.AddCylinderSegment([3]float64{sx, 0, halfD - 0.08}, [3]float64{sx, h, 0}, legR, legR*0.86, 8)
		bs.DarkPiling.AddCylinderSegment([3]float64{sx, 0, -halfD + 0.08}, [3]float64{sx, h, 0}, legR, legR*0.86, 8)
		// Horizontal A-frame tie beam
		bs.PierTimber.AddBox(sx-0.05, sx+0.05, h*0.36, h*0.42, -halfD*0.64, halfD*0.64)
		// Ground foot skids
		bs.DarkPiling.AddBox(sx-0.08, sx+0.08, 0, 0.07, -halfD+0.02, halfD-0.02)
	}
	// Top ridge pole and lower drying crossbars
	bs.PierTimber.AddCylinderSegment([3]float64{-halfW, ridgeY, 0}, [3]float64{halfW, ridgeY, 0}, 0.062, 0.062, 10)
	bs.PierTimber.AddCylinderSegment([3]float64{-halfW + 0.24, h * 0.56, halfD * 0.36}, [3]float64{halfW - 0.24, h * 0.56, halfD * 0.36}, 0.038, 0.038, 8)
	bs.PierTimber.AddCylinderSegment([3]float64{-halfW + 0.24, h * 0.56, -halfD * 0.36}, [3]float64{halfW - 0.24, h * 0.56, -halfD * 0.36}, 0.038, 0.038, 8)

	// Draped fishing net panels (crisscrossing rope mesh draped over ridge on both sides)
	netX0, netX1 := -halfW+0.44, halfW-0.44
	cols := 14
	rows := 7
	for _, side := range []float64{-1, 1} {
		// Vertical draped cords with catenary curve
		for c := range cols {
			u := float64(c) / float64(cols-1)
			x := netX0 + u*(netX1-netX0)
			sag := 0.14 * math.Sin(u*math.Pi)
			for r := range rows - 1 {
				v0 := float64(r) / float64(rows-1)
				v1 := float64(r+1) / float64(rows-1)
				y0 := ridgeY - v0*(ridgeY-0.36-sag)
				y1 := ridgeY - v1*(ridgeY-0.36-sag)
				z0 := side * (0.06 + v0*halfD*0.58)
				z1 := side * (0.06 + v1*halfD*0.58)
				bs.RopeFiber.AddCylinderSegment([3]float64{x, y0, z0}, [3]float64{x, y1, z1}, 0.013, 0.013, 5)
			}
		}
		// Horizontal net cross-strands
		for r := 1; r < rows; r++ {
			v := float64(r) / float64(rows-1)
			z := side * (0.06 + v*halfD*0.58)
			for c := range cols - 1 {
				u0 := float64(c) / float64(cols-1)
				u1 := float64(c+1) / float64(cols-1)
				x0 := netX0 + u0*(netX1-netX0)
				x1 := netX0 + u1*(netX1-netX0)
				y0 := ridgeY - v*(ridgeY-0.36-0.14*math.Sin(u0*math.Pi))
				y1 := ridgeY - v*(ridgeY-0.36-0.14*math.Sin(u1*math.Pi))
				bs.RopeFiber.AddCylinderSegment([3]float64{x0, y0, z}, [3]float64{x1, y1, z}, 0.011, 0.011, 5)
			}
		}
	}

	// Hanging translucent glass fishing floats in rope harnesses along the front eaves
	for i := range 5 {
		u := float64(i) / 4.0
		fx := -halfW*0.64 + u*(w*0.64)
		fy := ridgeY - 0.42 - rng.RangeF(0.05, 0.35)
		fz := halfD*0.30 + rng.RangeF(0.02, 0.08)
		fr := 0.11 + rng.RangeF(-0.015, 0.02)
		bs.RopeFiber.AddCylinderSegment([3]float64{fx, ridgeY - 0.02, 0.05}, [3]float64{fx, fy + fr, fz}, 0.012, 0.012, 5)
		bs.GlassFloat.AddEllipsoid(fx, fy, fz, fr, fr, fr, 8, 12)
		bs.RopeFiber.AddTorus(fx, fy, fz, fr+0.006, 0.012, 10, 5, 'y')
		bs.RopeFiber.AddTorus(fx, fy, fz, fr+0.006, 0.012, 10, 5, 'z')
	}

	// Base rope coil and wooden crate under the rack
	mrnaAddRopeCoil(bs, -halfW*0.32, 0, 0.08, 0.32, 0.032, 3)
	mrnaAddCrate(bs, halfW*0.32, 0, -0.04, 0.72, 0.38, 0.50, -0.15, false, rng)
}

// Preset 6: fuel-dock
func MrnaBuildFuelDock(bs *MrnaBuilderSet, w, d, h float64, rng *mrnaRNG) {
	halfW, halfD := w*0.5, d*0.5
	plinthY := 0.34

	// Timber pier plinth resting flush on y = 0
	for _, sx := range []float64{-halfW + 0.18, halfW - 0.18} {
		for _, sz := range []float64{-halfD + 0.18, halfD - 0.18} {
			bs.DarkPiling.AddCylinderY(sx, sz, 0, plinthY-0.04, 0.12, 0.11, 10)
		}
	}
	// Plinth cross beams and deck planks
	bs.DarkPiling.AddBox(-halfW+0.06, halfW-0.06, plinthY-0.14, plinthY-0.04, -halfD+0.08, halfD-0.08)
	planks := 10
	for i := range planks {
		z0 := -halfD + float64(i)*d/float64(planks) + 0.01
		z1 := z0 + d/float64(planks) - 0.025
		bs.PierTimber.AddBox(-halfW, halfW, plinthY-0.04, plinthY+rng.RangeF(-0.004, 0.005), z0, z1)
	}

	// Marine fuel pump dispenser cabinet
	cabW, cabD, cabH := 0.86, 0.62, 1.52
	bs.IronSteel.AddBox(-cabW*0.5-0.05, cabW*0.5+0.05, plinthY, plinthY+0.10, -cabD*0.5-0.05, cabD*0.5+0.05)
	bs.HullPaint.AddBox(-cabW*0.5, cabW*0.5, plinthY+0.10, plinthY+cabH, -cabD*0.5, cabD*0.5)
	bs.TrimWhite.AddBox(-cabW*0.52, cabW*0.52, plinthY+cabH, plinthY+cabH+0.12, -cabD*0.52, cabD*0.52)
	// Recessed illuminated fuel meter window on front (+Z) and back (-Z)
	for _, side := range []float64{-1, 1} {
		z0 := side * (cabD*0.5 - 0.02)
		z1 := side * (cabD*0.5 + 0.03)
		if z0 > z1 {
			z0, z1 = z1, z0
		}
		bs.IronSteel.AddBox(-cabW*0.38, cabW*0.38, plinthY+0.88, plinthY+1.36, z0, z1)
		bs.LanternGlow.AddBox(-cabW*0.32, cabW*0.32, plinthY+0.94, plinthY+1.30, z0-0.01*side, z1+0.01*side)
	}

	// Side-mounted coiled rubber hose reel and brass fuel nozzle
	reelX := cabW*0.5 + 0.24
	reelY := plinthY + 0.86
	bs.IronSteel.AddCylinderSegment([3]float64{cabW * 0.5, reelY, 0}, [3]float64{reelX + 0.06, reelY, 0}, 0.05, 0.05, 8)
	bs.IronSteel.AddCylinderSegment([3]float64{reelX - 0.08, reelY, 0}, [3]float64{reelX - 0.05, reelY, 0}, 0.28, 0.28, 14)
	bs.IronSteel.AddCylinderSegment([3]float64{reelX + 0.05, reelY, 0}, [3]float64{reelX + 0.08, reelY, 0}, 0.28, 0.28, 14)
	for i := range 3 {
		bs.RubberFender.AddTorus(reelX-0.04+float64(i)*0.04, reelY, 0, 0.20, 0.028, 14, 6, 'x')
	}
	// Hanging hose loop to brass nozzle holster
	bs.RubberFender.AddCylinderSegment([3]float64{reelX, reelY - 0.20, 0.08}, [3]float64{cabW*0.5 + 0.08, plinthY + 0.36, 0.16}, 0.024, 0.024, 6)
	bs.RubberFender.AddCylinderSegment([3]float64{cabW*0.5 + 0.08, plinthY + 0.36, 0.16}, [3]float64{cabW*0.5 + 0.06, plinthY + 0.92, 0.22}, 0.024, 0.024, 6)
	bs.BrassHardware.AddCylinderY(cabW*0.5+0.06, 0.22, plinthY+0.90, plinthY+1.16, 0.028, 0.018, 8)

	// Red fire extinguisher mounted on left corner post
	extX := -halfW + 0.34
	extZ := halfD - 0.34
	bs.PierTimber.AddBox(extX-0.06, extX+0.06, plinthY, plinthY+1.25, extZ-0.06, extZ+0.06)
	bs.AwningStripe.AddCylinderY(extX+0.12, extZ, plinthY+0.38, plinthY+0.90, 0.095, 0.095, 10)
	bs.AwningStripe.AddEllipsoid(extX+0.12, plinthY+0.90, extZ, 0.095, 0.06, 0.095, 6, 10)
	bs.BrassHardware.AddCylinderY(extX+0.12, extZ, plinthY+0.95, plinthY+1.06, 0.028, 0.028, 8)
	bs.RubberFender.AddCylinderSegment([3]float64{extX + 0.16, plinthY + 0.98, extZ}, [3]float64{extX + 0.24, plinthY + 0.62, extZ + 0.04}, 0.016, 0.016, 6)

	// Protective yellow/red-capped steel corner guard bollards
	for _, sx := range []float64{-halfW + 0.24, halfW - 0.24} {
		bs.IronSteel.AddCylinderY(sx, -halfD+0.26, plinthY, plinthY+0.78, 0.065, 0.065, 10)
		bs.AwningStripe.AddCylinderY(sx, -halfD+0.26, plinthY+0.64, plinthY+0.78, 0.068, 0.068, 10)
	}

	// Overhead glowing marine fuel price sign supported by two steel posts
	signTop := h
	signBot := h - 0.56
	for _, sx := range []float64{-0.52, 0.52} {
		bs.IronSteel.AddCylinderY(sx, -0.18, plinthY+cabH, signBot+0.04, 0.036, 0.036, 8)
	}
	bs.IronSteel.AddBox(-0.78, 0.78, signBot, signTop, -0.26, -0.10)
	bs.LanternGlow.AddBox(-0.70, 0.70, signBot+0.07, signTop-0.07, -0.28, -0.08)
}

// Preset 7: boathouse
func MrnaBuildBoathouse(bs *MrnaBuilderSet, w, d, h float64, rng *mrnaRNG) {
	halfW, halfD := w*0.5, d*0.5
	deckY := 0.72
	eaveY := deckY + 2.55
	ridgeY := h

	// Foundation pilings resting flush on y = 0
	for _, sx := range []float64{-halfW + 0.25, -halfW * 0.42, halfW * 0.42, halfW - 0.25} {
		for _, sz := range []float64{-halfD + 0.25, -halfD * 0.34, halfD * 0.34, halfD - 0.25} {
			// Leave center front slipway open for boats
			if math.Abs(sx) < halfW*0.55 && sz > -halfD*0.5 {
				continue
			}
			bs.DarkPiling.AddCylinderY(sx, sz, 0, deckY, 0.14, 0.13, 10)
		}
	}

	// Water/slipway channel floor inside the boathouse at y = 0.04
	slipHalfW := w * 0.26
	bs.IceShimmer.AddBox(-slipHalfW, slipHalfW, 0, 0.08, -halfD+0.35, halfD)

	// Perimeter timber walkways around the slipway
	bs.PierTimber.AddBox(-halfW, -slipHalfW, deckY-0.08, deckY, -halfD, halfD)
	bs.PierTimber.AddBox(slipHalfW, halfW, deckY-0.08, deckY, -halfD, halfD)
	bs.PierTimber.AddBox(-slipHalfW, slipHalfW, deckY-0.08, deckY, -halfD, -halfD+1.15)

	// Building footprint inset slightly from deck edge so front apron pier shows
	bHalfW := halfW - 0.32
	bZ0 := -halfD + 0.25
	bZ1 := halfD - 0.95
	wallT := 0.22

	// Side walls & back wall with layered clapboard siding
	bs.HullPaint.AddBox(-bHalfW, -bHalfW+wallT, deckY, eaveY, bZ0, bZ1)
	bs.HullPaint.AddBox(bHalfW-wallT, bHalfW, deckY, eaveY, bZ0, bZ1)
	bs.HullPaint.AddBox(-bHalfW, bHalfW, deckY, eaveY, bZ0, bZ0+wallT)

	// Clapboard horizontal siding bands on side walls
	courses := 10
	for i := range courses {
		cy0 := deckY + float64(i)*(eaveY-deckY)/float64(courses)
		cy1 := cy0 + 0.16
		bs.HullPaint.AddBox(-bHalfW-0.03, -bHalfW, cy0, cy1, bZ0-0.02, bZ1+0.02)
		bs.HullPaint.AddBox(bHalfW, bHalfW+0.03, cy0, cy1, bZ0-0.02, bZ1+0.02)
	}

	// Corner trim pilasters
	for _, sx := range []float64{-bHalfW, bHalfW} {
		for _, sz := range []float64{bZ0, bZ1} {
			bs.TrimWhite.AddBox(sx-0.09, sx+0.09, deckY, eaveY, sz-0.09, sz+0.09)
		}
	}

	// Front wall with open semicircular slipway arch
	archR := slipHalfW * 0.92
	archSpringY := deckY + 1.15
	// Left and right front wall piers beside slipway
	bs.HullPaint.AddBox(-bHalfW, -archR, deckY, eaveY, bZ1-wallT, bZ1)
	bs.HullPaint.AddBox(archR, bHalfW, deckY, eaveY, bZ1-wallT, bZ1)
	// Semicircular white trim arch ring & spandrel header above arch
	bs.TrimWhite.AddArchRing(0, archSpringY, bZ1-wallT-0.03, bZ1+0.04, archR, archR+0.20, 14)
	bs.HullPaint.AddBox(-archR-0.12, archR+0.12, archSpringY+archR*0.82, eaveY, bZ1-wallT, bZ1)

	// Gable end triangles (front & back)
	for _, gz := range []float64{bZ0, bZ1} {
		n := [3]float64{0, 0, 1}
		if gz == bZ0 {
			n = [3]float64{0, 0, -1}
		}
		pL := [3]float64{-bHalfW, eaveY, gz}
		pR := [3]float64{bHalfW, eaveY, gz}
		pT := [3]float64{0, ridgeY, gz}
		if gz == bZ1 {
			bs.HullPaint.AddTri(pL, pR, pT, n)
		} else {
			bs.HullPaint.AddTri(pR, pL, pT, n)
		}
	}

	// Pitched shingle roof slopes with overhanging eaves
	roofOverX := 0.42
	roofOverZ := 0.46
	roofSpanX := bHalfW + roofOverX
	roofRise := ridgeY - eaveY
	slopeLen := math.Sqrt(roofSpanX*roofSpanX + roofRise*roofRise)
	roofAng := math.Atan2(roofRise, roofSpanX)
	roofLenZ := (bZ1 - bZ0) + 2.0*roofOverZ
	roofMidZ := 0.5 * (bZ0 + bZ1)
	for _, side := range []float64{-1, 1} {
		cx := side * roofSpanX * 0.5
		cy := eaveY + roofRise*0.5 + 0.06
		bs.RoofShingle.AddOrientedBox([3]float64{cx, cy, roofMidZ}, [3]float64{slopeLen, 0.14, roofLenZ}, 0, 0, -side*roofAng)
		// Layered shingle trim battens
		for k := range 4 {
			u := 0.18 + float64(k)*0.22
			bx := side * roofSpanX * u
			by := ridgeY - roofRise*u + 0.13
			bs.RoofShingle.AddOrientedBox([3]float64{bx, by, roofMidZ}, [3]float64{0.18, 0.04, roofLenZ - 0.04}, 0, 0, -side*roofAng)
		}
	}
	// White fascia & ridge beam
	bs.TrimWhite.AddBox(-0.10, 0.10, ridgeY+0.02, ridgeY+0.18, bZ0-roofOverZ, bZ1+roofOverZ)

	// Side glowing windows with white frames
	for _, side := range []float64{-1, 1} {
		wx := side * bHalfW
		for _, wz := range []float64{-1.4, 0.8} {
			bs.TrimWhite.AddBox(wx-0.06, wx+0.06, deckY+0.95, deckY+1.85, wz-0.52, wz+0.52)
			bs.LanternGlow.AddBox(wx-0.08, wx+0.08, deckY+1.05, deckY+1.75, wz-0.42, wz+0.42)
		}
	}

	// Front pier bollards & hanging brass lantern beside the slipway arch
	mrnaAddBollard(bs, -halfW+0.32, deckY, halfD-0.32, 0.44)
	mrnaAddBollard(bs, halfW-0.32, deckY, halfD-0.32, 0.44)
	// Lantern bracket & glowing pier lantern on right side of arch
	bs.IronSteel.AddBox(archR+0.22, archR+0.56, eaveY-0.38, eaveY-0.32, bZ1, bZ1+0.34)
	mrnaAddLantern(bs, archR+0.44, eaveY-0.38, bZ1+0.28, 0.90)
	// Rope coil on front left apron
	mrnaAddRopeCoil(bs, -halfW+0.88, deckY, halfD-0.52, 0.28, 0.032, 3)
	_ = rng
}

// Preset 8: marina-cove (curated complete fishing marina vignette)
func MrnaBuildMarinaCove(bs *MrnaBuilderSet, w, d, h float64, rng *mrnaRNG) {
	halfW, halfD := w*0.5, d*0.5

	// Calm harbor water base slab resting flush on y = 0
	bs.IceShimmer.AddBox(-halfW, halfW, 0, 0.10, -halfD, halfD)

	// Stone/timber seawall quay along the back (-Z) edge
	quayD := 3.20
	quayY := 1.12
	bs.DarkPiling.AddBox(-halfW, halfW, 0, quayY-0.06, -halfD, -halfD+quayD)
	bs.PierTimber.AddBox(-halfW, halfW, quayY-0.06, quayY, -halfD, -halfD+quayD)

	// 1. Boathouse on the back-left corner of the cove
	var bh MrnaBuilderSet
	MrnaBuildBoathouse(&bh, 5.40, 6.00, 4.65, rng)
	mrnaMergePlaced(bs, &bh, 0, -halfW+3.05, 0.10, -halfD+3.25)

	// 2. Wooden pier extending forward from center-right of the quay
	var pier MrnaBuilderSet
	MrnaBuildWoodenPier(&pier, 3.20, 7.60, 2.30, rng)
	mrnaMergePlaced(bs, &pier, 0, 1.05, 0.0, 0.60)

	// 3. Fishing trawler moored alongside the right side of the wooden pier
	var boat MrnaBuilderSet
	MrnaBuildFishingTrawler(&boat, 2.90, 7.40, 4.10, rng)
	mrnaMergePlaced(bs, &boat, 0.06, 4.45, 0.08, 1.35)

	// 4. Fish stall set up on the quay deck
	var stall MrnaBuilderSet
	MrnaBuildFishStall(&stall, 3.00, 1.95, 2.45, rng)
	mrnaMergePlaced(bs, &stall, 0.0, 2.30, quayY, -halfD+1.55)

	// 5. Lobster traps stacked on the wooden pier deck
	var traps MrnaBuilderSet
	MrnaBuildLobsterTraps(&traps, 2.10, 1.80, 1.40, rng)
	mrnaMergePlaced(bs, &traps, 0.35, 0.85, 1.17, 2.15)

	// 6. Net drying rack on the right quay apron
	var rack MrnaBuilderSet
	MrnaBuildNetRack(&rack, 3.10, 1.30, 2.15, rng)
	mrnaMergePlaced(bs, &rack, -0.22, halfW-2.10, quayY, -halfD+1.60)
	_ = h
}

// BuildMarinaSceneDoc builds an NSGo Game v4 SceneDoc showcasing the generated coastal marina
// GLB asset under maritime sky and harbor lantern lighting with hero camera framing.
func BuildMarinaSceneDoc(glbRelPath string, report MarinaReport) *sceneformat.SceneDoc {
	pal, ok := mrnaResolvePalette(report.Style)
	if !ok {
		pal, _ = mrnaResolvePalette(DefaultMarinaStyle)
	}

	cx := 0.5 * (report.Bounds.Min[0] + report.Bounds.Max[0])
	cy := 0.5 * (report.Bounds.Min[1] + report.Bounds.Max[1])
	cz := 0.5 * (report.Bounds.Min[2] + report.Bounds.Max[2])

	spanX := max(0.5, report.Bounds.Max[0]-report.Bounds.Min[0])
	spanY := max(0.5, report.Bounds.Max[1]-report.Bounds.Min[1])
	spanZ := max(0.5, report.Bounds.Max[2]-report.Bounds.Min[2])
	radius := 0.5 * math.Sqrt(spanX*spanX+spanY*spanY+spanZ*spanZ)
	dist := max(2.2, radius*2.55)

	az := 0.54
	el := 0.30
	camX := cx + dist*math.Sin(az)*math.Cos(el)
	camY := max(0.65, cy+dist*math.Sin(el))
	camZ := cz + dist*math.Cos(az)*math.Cos(el)
	camPitch, camYaw := mrnaLookAtEuler(camX, camY, camZ, cx, cy, cz)

	fov := float32(45)
	near := float32(0.05)
	far := float32(max(120.0, dist*12.0))

	ambInt := pal.ambInt
	iblInt := pal.iblInt
	expVal := pal.exposure
	fogDensity := pal.fogDensity
	fogMaxOp := float32(0.82)

	keyInt := pal.keyInt
	rimInt := pal.rimInt
	pointInt := pal.pointInt

	modelID := "marina_" + strings.ReplaceAll(report.Type, "-", "_")

	objects := []sceneformat.ObjectDoc{
		{
			ID:   "hero_cam",
			Name: "Hero Camera",
			X:    mrnaRoundF32(camX),
			Y:    mrnaRoundF32(camY),
			PosZ: mrnaRoundF32(camZ),
			RotX: mrnaRoundF32(camPitch),
			RotY: mrnaRoundF32(camYaw),
			Camera: &sceneformat.Camera3DDoc{
				FOV:     &fov,
				Near:    &near,
				Far:     &far,
				Current: true,
			},
		},
		{
			ID:   "harbor_sun",
			Name: "Coastal Sun Key",
			X:    mrnaRoundF32(cx - dist*0.68),
			Y:    mrnaRoundF32(cy + dist*1.12),
			PosZ: mrnaRoundF32(cz + dist*0.58),
			RotX: -0.74,
			RotY: -0.58,
			Light: &sceneformat.LightDoc{
				Kind:      sceneformat.LightDirectional,
				Color:     pal.keyHex,
				Intensity: &keyInt,
				Shadows:   true,
			},
		},
		{
			ID:   "sea_rim",
			Name: "Sea Horizon Rim",
			X:    mrnaRoundF32(cx + dist*0.80),
			Y:    mrnaRoundF32(cy + dist*0.48),
			PosZ: mrnaRoundF32(cz - dist*0.80),
			RotX: -0.34,
			RotY: 2.32,
			Light: &sceneformat.LightDoc{
				Kind:      sceneformat.LightDirectional,
				Color:     pal.rimHex,
				Intensity: &rimInt,
			},
		},
		{
			ID:   "pier_lantern",
			Name: "Pier Lantern Accent",
			X:    mrnaRoundF32(cx + spanX*0.26),
			Y:    mrnaRoundF32(max(1.0, spanY*0.46)),
			PosZ: mrnaRoundF32(cz + spanZ*0.30),
			Light: &sceneformat.LightDoc{
				Kind:      sceneformat.LightPoint,
				Color:     pal.pointHex,
				Intensity: &pointInt,
				Range:     mrnaRoundF32(max(6.0, radius*3.0)),
			},
		},
		{
			ID:    modelID,
			Name:  "Marina " + report.Type,
			Model: glbRelPath,
		},
	}

	return &sceneformat.SceneDoc{
		Version: sceneformat.CurrentVersion,
		Name:    "Coastal Marina - " + report.Type,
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

// BuildMarinaSceneYAML builds, validates, and encodes the companion NSGo Game v4
// `.scene.yaml` for a generated coastal marina or fishing village asset.
func BuildMarinaSceneYAML(glbRelPath string, report MarinaReport) ([]byte, error) {
	doc := BuildMarinaSceneDoc(glbRelPath, report)
	if err := sceneformat.Validate(doc); err != nil {
		return nil, fmt.Errorf("scene: validate marina scene: %w", err)
	}
	raw, err := sceneformat.Encode(doc)
	if err != nil {
		return nil, fmt.Errorf("scene: encode marina scene: %w", err)
	}
	return raw, nil
}

func mrnaLookAtEuler(cx, cy, cz, tx, ty, tz float64) (pitch, yaw float64) {
	dx, dy, dz := tx-cx, ty-cy, tz-cz
	dist := math.Sqrt(dx*dx + dy*dy + dz*dz)
	if dist < 1e-9 {
		return 0, 0
	}
	ux, uy, uz := dx/dist, dy/dist, dz/dist
	pitch = math.Asin(mrnaClamp(uy, -1, 1))
	yaw = math.Atan2(-ux, -uz)
	return pitch, yaw
}

func mrnaRoundF32(v float64) float32 {
	r := math.Round(v*10000) / 10000
	if r == 0 {
		return 0
	}
	return float32(r)
}
