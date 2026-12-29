package scenestable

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

// Supported procedural drydock shipyard, hull-cradle, and naval repair yard prop presets for BuildShipyard.
const (
	ShipyardTypeKeelCradle    = "keel-cradle"
	ShipyardTypeShipRibFrame  = "ship-rib-frame"
	ShipyardTypeDrydockGate   = "drydock-gate"
	ShipyardTypeGantryWinch   = "gantry-winch"
	ShipyardTypeRopeWalk      = "rope-walk"
	ShipyardTypePitchCauldron = "pitch-cauldron"
	ShipyardTypeSailLoftTable = "sail-loft-table"
	ShipyardTypeShipyardBay   = "shipyard-bay"
)

// Supported maritime era and material styles for BuildShipyard.
const (
	ShipyardStyleAgeOfSail      = "age-of-sail"
	ShipyardStyleVictorianIron  = "victorian-iron"
	ShipyardStyleNordicTar      = "nordic-tar"
	ShipyardStyleIndustrialDock = "industrial-dock"
)

// Default parameters for procedural drydock shipyard prop generation.
const (
	DefaultShipyardType  = ShipyardTypeKeelCradle
	DefaultShipyardStyle = ShipyardStyleAgeOfSail
	DefaultShipyardSeed  = int64(1)
)

// ShipyardTypes returns all 8 supported drydock shipyard preset names in canonical order.
func ShipyardTypes() []string {
	return []string{
		ShipyardTypeKeelCradle,
		ShipyardTypeShipRibFrame,
		ShipyardTypeDrydockGate,
		ShipyardTypeGantryWinch,
		ShipyardTypeRopeWalk,
		ShipyardTypePitchCauldron,
		ShipyardTypeSailLoftTable,
		ShipyardTypeShipyardBay,
	}
}

// ShipyardStyles returns all 4 supported shipyard style names in canonical order.
func ShipyardStyles() []string {
	return []string{
		ShipyardStyleAgeOfSail,
		ShipyardStyleVictorianIron,
		ShipyardStyleNordicTar,
		ShipyardStyleIndustrialDock,
	}
}

// ShipyardOptions configures procedural drydock shipyard, hull-cradle, and naval repair yard prop generation.
// Generated assets rest flush on Y = 0 with deterministic geometry, UVs, outward unit normals,
// tangents, and multi-material PBR slots.
type ShipyardOptions struct {
	Type   string  `json:"type,omitempty"`
	Style  string  `json:"style,omitempty"`
	Width  float64 `json:"width,omitempty"`
	Depth  float64 `json:"depth,omitempty"`
	Height float64 `json:"height,omitempty"`
	Seed   int64   `json:"seed,omitempty"`
}

// ShipyardReport summarizes a generated procedural drydock shipyard asset.
type ShipyardReport struct {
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

type shydMatDef struct {
	Color     math3d.Vec4 `json:"-" yaml:"-" xml:"-"`
	Roughness float32     `json:"-" yaml:"-" xml:"-"`
	Metallic  float32     `json:"-" yaml:"-" xml:"-"`
	Emissive  math3d.Vec3 `json:"-" yaml:"-" xml:"-"`
}

type shydPalette struct {
	seasonedOak     shydMatDef
	tarredTimber    shydMatDef
	plankScaffold   shydMatDef
	rivetedIron     shydMatDef
	brassFittings   shydMatDef
	copperSheathing shydMatDef
	sailCanvas      shydMatDef
	hempRope        shydMatDef
	brickMasonry    shydMatDef
	moltenPitch     shydMatDef
	fireboxEmber    shydMatDef
	yardLantern     shydMatDef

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

type shydDefaults struct {
	Width  float64 `json:"-" yaml:"-" xml:"-"`
	Depth  float64 `json:"-" yaml:"-" xml:"-"`
	Height float64 `json:"-" yaml:"-" xml:"-"`
}

func shydDefaultDims(preset string) (shydDefaults, bool) {
	switch preset {
	case ShipyardTypeKeelCradle:
		return shydDefaults{Width: 3.40, Depth: 8.60, Height: 2.35}, true
	case ShipyardTypeShipRibFrame:
		return shydDefaults{Width: 4.80, Depth: 9.60, Height: 4.60}, true
	case ShipyardTypeDrydockGate:
		return shydDefaults{Width: 8.20, Depth: 2.80, Height: 4.40}, true
	case ShipyardTypeGantryWinch:
		return shydDefaults{Width: 4.60, Depth: 4.20, Height: 6.40}, true
	case ShipyardTypeRopeWalk:
		return shydDefaults{Width: 2.20, Depth: 8.40, Height: 1.95}, true
	case ShipyardTypePitchCauldron:
		return shydDefaults{Width: 3.20, Depth: 2.60, Height: 2.40}, true
	case ShipyardTypeSailLoftTable:
		return shydDefaults{Width: 3.60, Depth: 2.10, Height: 1.45}, true
	case ShipyardTypeShipyardBay:
		return shydDefaults{Width: 15.60, Depth: 13.40, Height: 6.60}, true
	default:
		return shydDefaults{}, false
	}
}

func shydResolvePalette(style string) (shydPalette, bool) {
	switch style {
	case ShipyardStyleAgeOfSail:
		return shydPalette{
			seasonedOak:     shydMatDef{Color: math3d.Vec4{X: 0.48, Y: 0.34, Z: 0.21, W: 1}, Roughness: 0.80, Metallic: 0.0},
			tarredTimber:    shydMatDef{Color: math3d.Vec4{X: 0.17, Y: 0.13, Z: 0.10, W: 1}, Roughness: 0.76, Metallic: 0.02},
			plankScaffold:   shydMatDef{Color: math3d.Vec4{X: 0.62, Y: 0.49, Z: 0.33, W: 1}, Roughness: 0.84, Metallic: 0.0},
			rivetedIron:     shydMatDef{Color: math3d.Vec4{X: 0.22, Y: 0.24, Z: 0.26, W: 1}, Roughness: 0.46, Metallic: 0.85},
			brassFittings:   shydMatDef{Color: math3d.Vec4{X: 0.84, Y: 0.66, Z: 0.28, W: 1}, Roughness: 0.28, Metallic: 0.90},
			copperSheathing: shydMatDef{Color: math3d.Vec4{X: 0.72, Y: 0.42, Z: 0.26, W: 1}, Roughness: 0.36, Metallic: 0.84},
			sailCanvas:      shydMatDef{Color: math3d.Vec4{X: 0.91, Y: 0.87, Z: 0.77, W: 1}, Roughness: 0.86, Metallic: 0.0},
			hempRope:        shydMatDef{Color: math3d.Vec4{X: 0.68, Y: 0.57, Z: 0.38, W: 1}, Roughness: 0.92, Metallic: 0.0},
			brickMasonry:    shydMatDef{Color: math3d.Vec4{X: 0.56, Y: 0.29, Z: 0.22, W: 1}, Roughness: 0.88, Metallic: 0.0},
			moltenPitch:     shydMatDef{Color: math3d.Vec4{X: 0.07, Y: 0.06, Z: 0.06, W: 1}, Roughness: 0.14, Metallic: 0.08},
			fireboxEmber:    shydMatDef{Color: math3d.Vec4{X: 0.98, Y: 0.38, Z: 0.08, W: 1}, Roughness: 0.40, Metallic: 0.0, Emissive: math3d.Vec3{X: 2.40, Y: 0.78, Z: 0.14}},
			yardLantern:     shydMatDef{Color: math3d.Vec4{X: 1.00, Y: 0.86, Z: 0.54, W: 1}, Roughness: 0.22, Metallic: 0.0, Emissive: math3d.Vec3{X: 1.70, Y: 1.15, Z: 0.44}},
			skyZenith:       "#386494",
			skyHorizon:      "#d9d2c3",
			skyGround:       "#323d42",
			ambientHex:      "#c2beb2",
			fogHex:          "#cfc8ba",
			keyHex:          "#ffefd2",
			rimHex:          "#9cbcd6",
			pointHex:        "#ff9436",
			ambInt:          0.46,
			iblInt:          0.52,
			keyInt:          2.35,
			rimInt:          0.68,
			pointInt:        2.10,
			fogDensity:      0.012,
			exposure:        1.02,
		}, true
	case ShipyardStyleVictorianIron:
		return shydPalette{
			seasonedOak:     shydMatDef{Color: math3d.Vec4{X: 0.36, Y: 0.26, Z: 0.18, W: 1}, Roughness: 0.78, Metallic: 0.02},
			tarredTimber:    shydMatDef{Color: math3d.Vec4{X: 0.12, Y: 0.11, Z: 0.10, W: 1}, Roughness: 0.72, Metallic: 0.04},
			plankScaffold:   shydMatDef{Color: math3d.Vec4{X: 0.50, Y: 0.41, Z: 0.30, W: 1}, Roughness: 0.82, Metallic: 0.0},
			rivetedIron:     shydMatDef{Color: math3d.Vec4{X: 0.26, Y: 0.29, Z: 0.32, W: 1}, Roughness: 0.38, Metallic: 0.90},
			brassFittings:   shydMatDef{Color: math3d.Vec4{X: 0.88, Y: 0.71, Z: 0.30, W: 1}, Roughness: 0.24, Metallic: 0.92},
			copperSheathing: shydMatDef{Color: math3d.Vec4{X: 0.64, Y: 0.38, Z: 0.24, W: 1}, Roughness: 0.34, Metallic: 0.86},
			sailCanvas:      shydMatDef{Color: math3d.Vec4{X: 0.84, Y: 0.82, Z: 0.76, W: 1}, Roughness: 0.84, Metallic: 0.0},
			hempRope:        shydMatDef{Color: math3d.Vec4{X: 0.58, Y: 0.50, Z: 0.36, W: 1}, Roughness: 0.90, Metallic: 0.0},
			brickMasonry:    shydMatDef{Color: math3d.Vec4{X: 0.44, Y: 0.24, Z: 0.20, W: 1}, Roughness: 0.86, Metallic: 0.02},
			moltenPitch:     shydMatDef{Color: math3d.Vec4{X: 0.06, Y: 0.06, Z: 0.07, W: 1}, Roughness: 0.12, Metallic: 0.10},
			fireboxEmber:    shydMatDef{Color: math3d.Vec4{X: 1.00, Y: 0.46, Z: 0.10, W: 1}, Roughness: 0.36, Metallic: 0.0, Emissive: math3d.Vec3{X: 2.75, Y: 1.02, Z: 0.18}},
			yardLantern:     shydMatDef{Color: math3d.Vec4{X: 1.00, Y: 0.82, Z: 0.46, W: 1}, Roughness: 0.20, Metallic: 0.0, Emissive: math3d.Vec3{X: 2.05, Y: 1.28, Z: 0.42}},
			skyZenith:       "#3b4754",
			skyHorizon:      "#a9adb0",
			skyGround:       "#2a2e33",
			ambientHex:      "#9ca2a8",
			fogHex:          "#a5aaae",
			keyHex:          "#f2e2c8",
			rimHex:          "#8da1b2",
			pointHex:        "#ff9e38",
			ambInt:          0.42,
			iblInt:          0.48,
			keyInt:          2.05,
			rimInt:          0.74,
			pointInt:        2.40,
			fogDensity:      0.018,
			exposure:        1.00,
		}, true
	case ShipyardStyleNordicTar:
		return shydPalette{
			seasonedOak:     shydMatDef{Color: math3d.Vec4{X: 0.56, Y: 0.46, Z: 0.34, W: 1}, Roughness: 0.82, Metallic: 0.0},
			tarredTimber:    shydMatDef{Color: math3d.Vec4{X: 0.19, Y: 0.12, Z: 0.08, W: 1}, Roughness: 0.68, Metallic: 0.03},
			plankScaffold:   shydMatDef{Color: math3d.Vec4{X: 0.68, Y: 0.58, Z: 0.44, W: 1}, Roughness: 0.84, Metallic: 0.0},
			rivetedIron:     shydMatDef{Color: math3d.Vec4{X: 0.20, Y: 0.24, Z: 0.29, W: 1}, Roughness: 0.44, Metallic: 0.86},
			brassFittings:   shydMatDef{Color: math3d.Vec4{X: 0.76, Y: 0.58, Z: 0.26, W: 1}, Roughness: 0.34, Metallic: 0.86},
			copperSheathing: shydMatDef{Color: math3d.Vec4{X: 0.44, Y: 0.58, Z: 0.52, W: 1}, Roughness: 0.44, Metallic: 0.76},
			sailCanvas:      shydMatDef{Color: math3d.Vec4{X: 0.88, Y: 0.87, Z: 0.83, W: 1}, Roughness: 0.88, Metallic: 0.0},
			hempRope:        shydMatDef{Color: math3d.Vec4{X: 0.72, Y: 0.64, Z: 0.48, W: 1}, Roughness: 0.92, Metallic: 0.0},
			brickMasonry:    shydMatDef{Color: math3d.Vec4{X: 0.38, Y: 0.41, Z: 0.44, W: 1}, Roughness: 0.90, Metallic: 0.02},
			moltenPitch:     shydMatDef{Color: math3d.Vec4{X: 0.09, Y: 0.06, Z: 0.04, W: 1}, Roughness: 0.14, Metallic: 0.06},
			fireboxEmber:    shydMatDef{Color: math3d.Vec4{X: 0.96, Y: 0.42, Z: 0.12, W: 1}, Roughness: 0.38, Metallic: 0.0, Emissive: math3d.Vec3{X: 2.20, Y: 0.86, Z: 0.20}},
			yardLantern:     shydMatDef{Color: math3d.Vec4{X: 0.99, Y: 0.88, Z: 0.58, W: 1}, Roughness: 0.22, Metallic: 0.0, Emissive: math3d.Vec3{X: 1.85, Y: 1.24, Z: 0.48}},
			skyZenith:       "#2e4c6b",
			skyHorizon:      "#c2d2de",
			skyGround:       "#253645",
			ambientHex:      "#a8bccd",
			fogHex:          "#c0ceda",
			keyHex:          "#ffebd0",
			rimHex:          "#8cb4d4",
			pointHex:        "#ffa442",
			ambInt:          0.44,
			iblInt:          0.50,
			keyInt:          2.10,
			rimInt:          0.72,
			pointInt:        2.25,
			fogDensity:      0.015,
			exposure:        1.00,
		}, true
	case ShipyardStyleIndustrialDock:
		return shydPalette{
			seasonedOak:     shydMatDef{Color: math3d.Vec4{X: 0.38, Y: 0.33, Z: 0.27, W: 1}, Roughness: 0.84, Metallic: 0.02},
			tarredTimber:    shydMatDef{Color: math3d.Vec4{X: 0.14, Y: 0.14, Z: 0.13, W: 1}, Roughness: 0.78, Metallic: 0.04},
			plankScaffold:   shydMatDef{Color: math3d.Vec4{X: 0.48, Y: 0.44, Z: 0.37, W: 1}, Roughness: 0.86, Metallic: 0.0},
			rivetedIron:     shydMatDef{Color: math3d.Vec4{X: 0.31, Y: 0.33, Z: 0.35, W: 1}, Roughness: 0.50, Metallic: 0.84},
			brassFittings:   shydMatDef{Color: math3d.Vec4{X: 0.70, Y: 0.56, Z: 0.28, W: 1}, Roughness: 0.38, Metallic: 0.82},
			copperSheathing: shydMatDef{Color: math3d.Vec4{X: 0.56, Y: 0.31, Z: 0.20, W: 1}, Roughness: 0.48, Metallic: 0.78},
			sailCanvas:      shydMatDef{Color: math3d.Vec4{X: 0.78, Y: 0.77, Z: 0.72, W: 1}, Roughness: 0.86, Metallic: 0.0},
			hempRope:        shydMatDef{Color: math3d.Vec4{X: 0.50, Y: 0.44, Z: 0.33, W: 1}, Roughness: 0.92, Metallic: 0.0},
			brickMasonry:    shydMatDef{Color: math3d.Vec4{X: 0.36, Y: 0.24, Z: 0.21, W: 1}, Roughness: 0.88, Metallic: 0.02},
			moltenPitch:     shydMatDef{Color: math3d.Vec4{X: 0.05, Y: 0.05, Z: 0.06, W: 1}, Roughness: 0.16, Metallic: 0.10},
			fireboxEmber:    shydMatDef{Color: math3d.Vec4{X: 1.00, Y: 0.32, Z: 0.06, W: 1}, Roughness: 0.38, Metallic: 0.0, Emissive: math3d.Vec3{X: 2.95, Y: 0.72, Z: 0.12}},
			yardLantern:     shydMatDef{Color: math3d.Vec4{X: 1.00, Y: 0.78, Z: 0.40, W: 1}, Roughness: 0.20, Metallic: 0.0, Emissive: math3d.Vec3{X: 2.30, Y: 1.38, Z: 0.40}},
			skyZenith:       "#445059",
			skyHorizon:      "#949fa6",
			skyGround:       "#262d32",
			ambientHex:      "#909aa0",
			fogHex:          "#98a2a8",
			keyHex:          "#e4e0d6",
			rimHex:          "#7e93a1",
			pointHex:        "#ff8828",
			ambInt:          0.38,
			iblInt:          0.44,
			keyInt:          1.85,
			rimInt:          0.66,
			pointInt:        2.55,
			fogDensity:      0.024,
			exposure:        0.98,
		}, true
	default:
		return shydPalette{}, false
	}
}

type shydResolvedOpts struct {
	preset  string
	style   string
	palette shydPalette
	defDims shydDefaults
	width   float64
	depth   float64
	height  float64
	seed    int64
}

func shydResolveOptions(opts ShipyardOptions) (shydResolvedOpts, error) {
	preset := strings.ToLower(strings.TrimSpace(opts.Type))
	if preset == "" {
		preset = DefaultShipyardType
	}
	defDims, ok := shydDefaultDims(preset)
	if !ok {
		return shydResolvedOpts{}, fmt.Errorf("scene: unsupported shipyard type %q (want one of: %s)", opts.Type, strings.Join(ShipyardTypes(), ", "))
	}

	style := strings.ToLower(strings.TrimSpace(opts.Style))
	if style == "" {
		style = DefaultShipyardStyle
	}
	pal, ok := shydResolvePalette(style)
	if !ok {
		return shydResolvedOpts{}, fmt.Errorf("scene: unsupported shipyard style %q (want one of: %s)", opts.Style, strings.Join(ShipyardStyles(), ", "))
	}

	if opts.Width < 0 || math.IsNaN(opts.Width) || math.IsInf(opts.Width, 0) {
		return shydResolvedOpts{}, fmt.Errorf("scene: shipyard width must be non-negative, got %v", opts.Width)
	}
	if opts.Depth < 0 || math.IsNaN(opts.Depth) || math.IsInf(opts.Depth, 0) {
		return shydResolvedOpts{}, fmt.Errorf("scene: shipyard depth must be non-negative, got %v", opts.Depth)
	}
	if opts.Height < 0 || math.IsNaN(opts.Height) || math.IsInf(opts.Height, 0) {
		return shydResolvedOpts{}, fmt.Errorf("scene: shipyard height must be non-negative, got %v", opts.Height)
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
		seed = DefaultShipyardSeed
	}

	return shydResolvedOpts{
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

// Deterministic xorshift64* PRNG for shipyard procedural variations.
type shydRNG struct {
	state uint64
}

func shydNewRNG(seed int64) *shydRNG {
	s := uint64(seed) ^ 0x6a09e667f3bcc909
	if s == 0 {
		s = 0x9e3779b97f4a7c15
	}
	return &shydRNG{state: s}
}

func (r *shydRNG) NextU64() uint64 {
	x := r.state
	x ^= x >> 12
	x ^= x << 25
	x ^= x >> 27
	r.state = x
	return x * 0x2545f4914f6cdd1d
}

func (r *shydRNG) NextF() float64 {
	return float64(r.NextU64()>>11) / float64(uint64(1)<<53)
}

func (r *shydRNG) RangeF(lo, hi float64) float64 {
	return lo + (hi-lo)*r.NextF()
}

// shydMeshBuilder accumulates indexed triangle geometry with world-scale UVs and outward unit normals.
type shydMeshBuilder struct {
	Pos []math3d.Vec3 `json:"-" yaml:"-" xml:"-"`
	Nrm []math3d.Vec3 `json:"-" yaml:"-" xml:"-"`
	Uv  []math3d.Vec2 `json:"-" yaml:"-" xml:"-"`
	Idx []uint32      `json:"-" yaml:"-" xml:"-"`
}

func shydNormalize3(v [3]float64) [3]float64 {
	l := math.Sqrt(v[0]*v[0] + v[1]*v[1] + v[2]*v[2])
	if l < 1e-12 {
		return [3]float64{0, 1, 0}
	}
	return [3]float64{v[0] / l, v[1] / l, v[2] / l}
}

func shydCross3(a, b [3]float64) [3]float64 {
	return [3]float64{
		a[1]*b[2] - a[2]*b[1],
		a[2]*b[0] - a[0]*b[2],
		a[0]*b[1] - a[1]*b[0],
	}
}

func shydSub3(a, b [3]float64) [3]float64 {
	return [3]float64{a[0] - b[0], a[1] - b[1], a[2] - b[2]}
}

func shydClamp(v, lo, hi float64) float64 {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

func shydTriplanarUV(p, n [3]float64) math3d.Vec2 {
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

func (b *shydMeshBuilder) AddVertex(p, n [3]float64, uv math3d.Vec2) uint32 {
	id := uint32(len(b.Pos))
	b.Pos = append(b.Pos, math3d.Vec3{X: float32(p[0]), Y: float32(p[1]), Z: float32(p[2])})
	b.Nrm = append(b.Nrm, math3d.Vec3{X: float32(n[0]), Y: float32(n[1]), Z: float32(n[2])})
	b.Uv = append(b.Uv, uv)
	return id
}

func (b *shydMeshBuilder) AddTri(p0, p1, p2, n [3]float64) {
	nn := shydNormalize3(n)
	i0 := b.AddVertex(p0, nn, shydTriplanarUV(p0, nn))
	i1 := b.AddVertex(p1, nn, shydTriplanarUV(p1, nn))
	i2 := b.AddVertex(p2, nn, shydTriplanarUV(p2, nn))
	b.Idx = append(b.Idx, i0, i1, i2)
}

func (b *shydMeshBuilder) AddQuad(p0, p1, p2, p3, n [3]float64) {
	nn := shydNormalize3(n)
	i0 := b.AddVertex(p0, nn, shydTriplanarUV(p0, nn))
	i1 := b.AddVertex(p1, nn, shydTriplanarUV(p1, nn))
	i2 := b.AddVertex(p2, nn, shydTriplanarUV(p2, nn))
	i3 := b.AddVertex(p3, nn, shydTriplanarUV(p3, nn))
	b.Idx = append(b.Idx, i0, i1, i2, i0, i2, i3)
}

func (b *shydMeshBuilder) AddBox(x0, x1, y0, y1, z0, z1 float64) {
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

func (b *shydMeshBuilder) AddOrientedBox(center, size [3]float64, pitch, yaw, roll float64) {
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

// addBeam emits a rectangular-section beam connecting p0 to p1 with cross-section w x h.
func (b *shydMeshBuilder) AddBeam(p0, p1 [3]float64, w, h float64) {
	axis := shydSub3(p1, p0)
	length := math.Sqrt(axis[0]*axis[0] + axis[1]*axis[1] + axis[2]*axis[2])
	if length < 1e-7 || w <= 1e-7 || h <= 1e-7 {
		return
	}
	dir := [3]float64{axis[0] / length, axis[1] / length, axis[2] / length}
	ref := [3]float64{0, 1, 0}
	if math.Abs(dir[1]) > 0.92 {
		ref = [3]float64{1, 0, 0}
	}
	u := shydNormalize3(shydCross3(ref, dir))
	v := shydNormalize3(shydCross3(dir, u))
	hw, hh := 0.5*w, 0.5*h

	pt := func(base [3]float64, su, sv float64) [3]float64 {
		return [3]float64{
			base[0] + su*u[0] + sv*v[0],
			base[1] + su*u[1] + sv*v[1],
			base[2] + su*u[2] + sv*v[2],
		}
	}
	a0, a1, a2, a3 := pt(p0, -hw, -hh), pt(p0, hw, -hh), pt(p0, hw, hh), pt(p0, -hw, hh)
	b0, b1, b2, b3 := pt(p1, -hw, -hh), pt(p1, hw, -hh), pt(p1, hw, hh), pt(p1, -hw, hh)

	negU := [3]float64{-u[0], -u[1], -u[2]}
	negV := [3]float64{-v[0], -v[1], -v[2]}
	negD := [3]float64{-dir[0], -dir[1], -dir[2]}

	b.AddQuad(a0, a1, b1, b0, negV)
	b.AddQuad(a1, a2, b2, b1, u)
	b.AddQuad(a2, a3, b3, b2, v)
	b.AddQuad(a3, a0, b0, b3, negU)
	b.AddQuad(a3, a2, a1, a0, negD)
	b.AddQuad(b0, b1, b2, b3, dir)
}

func (b *shydMeshBuilder) AddCylinderY(cx, cz, y0, y1, rBot, rTop float64, segs int) {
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

		n0 := shydNormalize3([3]float64{c0, slope, s0})
		n1 := shydNormalize3([3]float64{c1, slope, s1})

		if rBot > 1e-7 && rTop > 1e-7 {
			i0 := b.AddVertex(pb0, n0, shydTriplanarUV(pb0, n0))
			i1 := b.AddVertex(pt0, n0, shydTriplanarUV(pt0, n0))
			i2 := b.AddVertex(pt1, n1, shydTriplanarUV(pt1, n1))
			i3 := b.AddVertex(pb1, n1, shydTriplanarUV(pb1, n1))
			b.Idx = append(b.Idx, i0, i1, i2, i0, i2, i3)
		} else if rBot > 1e-7 {
			nm := shydNormalize3([3]float64{0.5 * (c0 + c1), slope, 0.5 * (s0 + s1)})
			b.AddTri(pb0, pt0, pb1, nm)
		} else {
			nm := shydNormalize3([3]float64{0.5 * (c0 + c1), slope, 0.5 * (s0 + s1)})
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

func (b *shydMeshBuilder) AddCylinderSegment(p0, p1 [3]float64, r0, r1 float64, segs int) {
	axis := shydSub3(p1, p0)
	length := math.Sqrt(axis[0]*axis[0] + axis[1]*axis[1] + axis[2]*axis[2])
	if length < 1e-7 || (r0 <= 1e-7 && r1 <= 1e-7) || segs < 3 {
		return
	}
	dir := [3]float64{axis[0] / length, axis[1] / length, axis[2] / length}
	up := [3]float64{0, 1, 0}
	if math.Abs(dir[1]) > 0.92 {
		up = [3]float64{1, 0, 0}
	}
	uAxis := shydNormalize3(shydCross3(up, dir))
	vAxis := shydNormalize3(shydCross3(dir, uAxis))
	slope := (r0 - r1) / length

	ringPt := func(base [3]float64, r, ang float64) ([3]float64, [3]float64) {
		ca, sa := math.Cos(ang), math.Sin(ang)
		rad := [3]float64{
			ca*uAxis[0] + sa*vAxis[0],
			ca*uAxis[1] + sa*vAxis[1],
			ca*uAxis[2] + sa*vAxis[2],
		}
		p := [3]float64{base[0] + r*rad[0], base[1] + r*rad[1], base[2] + r*rad[2]}
		n := shydNormalize3([3]float64{rad[0] + slope*dir[0], rad[1] + slope*dir[1], rad[2] + slope*dir[2]})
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
			i0 := b.AddVertex(b0, nb0, shydTriplanarUV(b0, nb0))
			i1 := b.AddVertex(b1, nb1, shydTriplanarUV(b1, nb1))
			i2 := b.AddVertex(t1, nt1, shydTriplanarUV(t1, nt1))
			i3 := b.AddVertex(t0, nt0, shydTriplanarUV(t0, nt0))
			b.Idx = append(b.Idx, i0, i1, i2, i0, i2, i3)
		} else if r0 > 1e-7 {
			b.AddTri(b0, b1, t0, shydCross3(shydSub3(b1, b0), shydSub3(t0, b0)))
		} else {
			b.AddTri(t0, b0, t1, shydCross3(shydSub3(b0, t0), shydSub3(t1, t0)))
		}

		if r0 > 1e-7 {
			b.AddTri(p0, b1, b0, negDir)
		}
		if r1 > 1e-7 {
			b.AddTri(p1, t0, t1, dir)
		}
	}
}

func (b *shydMeshBuilder) AddEllipsoid(cx, cy, cz, rx, ry, rz float64, rings, segs int) {
	if rx <= 1e-7 || ry <= 1e-7 || rz <= 1e-7 || rings < 2 || segs < 3 {
		return
	}
	pt := func(phi, theta float64) ([3]float64, [3]float64) {
		sp, cp := math.Sin(phi), math.Cos(phi)
		st, ct := math.Sin(theta), math.Cos(theta)
		p := [3]float64{cx + rx*sp*ct, cy + ry*cp, cz + rz*sp*st}
		n := shydNormalize3([3]float64{(sp * ct) / rx, cp / ry, (sp * st) / rz})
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
				i0 := b.AddVertex(v00, n00, shydTriplanarUV(v00, n00))
				i1 := b.AddVertex(v11, n11, shydTriplanarUV(v11, n11))
				i2 := b.AddVertex(v10, n10, shydTriplanarUV(v10, n10))
				b.Idx = append(b.Idx, i0, i1, i2)
			} else if r == rings-1 {
				i0 := b.AddVertex(v00, n00, shydTriplanarUV(v00, n00))
				i1 := b.AddVertex(v01, n01, shydTriplanarUV(v01, n01))
				i2 := b.AddVertex(v10, n10, shydTriplanarUV(v10, n10))
				b.Idx = append(b.Idx, i0, i1, i2)
			} else {
				i0 := b.AddVertex(v00, n00, shydTriplanarUV(v00, n00))
				i1 := b.AddVertex(v01, n01, shydTriplanarUV(v01, n01))
				i2 := b.AddVertex(v11, n11, shydTriplanarUV(v11, n11))
				i3 := b.AddVertex(v10, n10, shydTriplanarUV(v10, n10))
				b.Idx = append(b.Idx, i0, i1, i2, i0, i2, i3)
			}
		}
	}
}

func (b *shydMeshBuilder) AddTorus(cx, cy, cz, majorR, minorR float64, majorSegs, minorSegs int, axis byte) {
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
		n := shydNormalize3([3]float64{nx, ny, nz})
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
			i0 := b.AddVertex(p00, n00, shydTriplanarUV(p00, n00))
			i1 := b.AddVertex(p01, n01, shydTriplanarUV(p01, n01))
			i2 := b.AddVertex(p11, n11, shydTriplanarUV(p11, n11))
			i3 := b.AddVertex(p10, n10, shydTriplanarUV(p10, n10))
			b.Idx = append(b.Idx, i0, i1, i2, i0, i2, i3)
		}
	}
}

func (b *shydMeshBuilder) Translate(dx, dy, dz float64) {
	fdx, fdy, fdz := float32(dx), float32(dy), float32(dz)
	for i := range b.Pos {
		b.Pos[i].X += fdx
		b.Pos[i].Y += fdy
		b.Pos[i].Z += fdz
	}
}

func (b *shydMeshBuilder) RotateY(yaw float64) {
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

func (b *shydMeshBuilder) InternalAppendFrom(src *shydMeshBuilder) {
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

func (b *shydMeshBuilder) ScaleShift(sx, sy, sz, dy float64) {
	invX, invY, invZ := 1.0/sx, 1.0/sy, 1.0/sz
	for i := range b.Pos {
		b.Pos[i].X = float32(float64(b.Pos[i].X) * sx)
		b.Pos[i].Y = float32(float64(b.Pos[i].Y)*sy + dy)
		b.Pos[i].Z = float32(float64(b.Pos[i].Z) * sz)

		n := shydNormalize3([3]float64{
			float64(b.Nrm[i].X) * invX,
			float64(b.Nrm[i].Y) * invY,
			float64(b.Nrm[i].Z) * invZ,
		})
		b.Nrm[i] = math3d.Vec3{X: float32(n[0]), Y: float32(n[1]), Z: float32(n[2])}
	}
}

type shydBuilderSet struct {
	seasonedOak     shydMeshBuilder
	tarredTimber    shydMeshBuilder
	plankScaffold   shydMeshBuilder
	rivetedIron     shydMeshBuilder
	brassFittings   shydMeshBuilder
	copperSheathing shydMeshBuilder
	sailCanvas      shydMeshBuilder
	hempRope        shydMeshBuilder
	brickMasonry    shydMeshBuilder
	moltenPitch     shydMeshBuilder
	fireboxEmber    shydMeshBuilder
	yardLantern     shydMeshBuilder
}

func shydAllBuilders(bs *shydBuilderSet) []*shydMeshBuilder {
	return []*shydMeshBuilder{
		&bs.seasonedOak,
		&bs.tarredTimber,
		&bs.plankScaffold,
		&bs.rivetedIron,
		&bs.brassFittings,
		&bs.copperSheathing,
		&bs.sailCanvas,
		&bs.hempRope,
		&bs.brickMasonry,
		&bs.moltenPitch,
		&bs.fireboxEmber,
		&bs.yardLantern,
	}
}

func shydBoundsY(bs *shydBuilderSet) (float64, float64) {
	minY := math.Inf(1)
	maxY := math.Inf(-1)
	for _, b := range shydAllBuilders(bs) {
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

func shydMergePlaced(dst, src *shydBuilderSet, yaw, tx, ty, tz float64) {
	srcList := shydAllBuilders(src)
	dstList := shydAllBuilders(dst)
	for i := range srcList {
		srcList[i].RotateY(yaw)
		srcList[i].Translate(tx, ty, tz)
		dstList[i].InternalAppendFrom(srcList[i])
	}
}

// shydAddBarrel emits a coopered oak pitch barrel with iron hoops resting at baseY.
func shydAddBarrel(bs *shydBuilderSet, cx, baseY, cz, r, h float64, openTop bool) {
	segs := 14
	rings := 6
	for k := range rings {
		t0 := float64(k) / float64(rings)
		t1 := float64(k+1) / float64(rings)
		y0 := baseY + t0*h
		y1 := baseY + t1*h
		bulge0 := 1.0 + 0.14*math.Sin(math.Pi*t0)
		bulge1 := 1.0 + 0.14*math.Sin(math.Pi*t1)
		bs.seasonedOak.AddCylinderY(cx, cz, y0, y1, r*bulge0, r*bulge1, segs)
	}
	for _, frac := range []float64{0.14, 0.36, 0.64, 0.86} {
		hy := baseY + frac*h
		hr := r*(1.0+0.14*math.Sin(math.Pi*frac)) + 0.012
		bs.rivetedIron.AddCylinderY(cx, cz, hy-0.022, hy+0.022, hr, hr, segs)
	}
	if openTop {
		bs.moltenPitch.AddCylinderY(cx, cz, baseY+h-0.06, baseY+h-0.01, r*0.92, r*0.92, segs)
	} else {
		bs.tarredTimber.AddCylinderY(cx, cz, baseY+h-0.02, baseY+h+0.015, r*0.95, r*0.95, segs)
	}
}

// shydAddRopeCoil emits a coiled hemp hawser resting at baseY.
func shydAddRopeCoil(bs *shydBuilderSet, cx, baseY, cz, outerR, ropeR float64, turns int) {
	for t := range turns {
		rad := outerR - float64(t)*ropeR*1.65
		if rad < ropeR*1.6 {
			break
		}
		cy := baseY + ropeR + float64(t%2)*ropeR*0.55
		bs.hempRope.AddTorus(cx, cy, cz, rad, ropeR, 18, 8, 'y')
	}
}

// shydAddLantern emits a caged brass shipyard lantern with emissive glass core hanging or post-mounted.
func shydAddLantern(bs *shydBuilderSet, cx, baseY, cz, scale float64) {
	r := 0.11 * scale
	h := 0.28 * scale
	bs.brassFittings.AddCylinderY(cx, cz, baseY, baseY+0.04*scale, r*1.15, r*1.05, 10)
	bs.yardLantern.AddCylinderY(cx, cz, baseY+0.04*scale, baseY+h-0.05*scale, r*0.86, r*0.94, 10)
	bs.brassFittings.AddCylinderY(cx, cz, baseY+h-0.05*scale, baseY+h+0.04*scale, r*1.20, r*0.32, 10)
	bs.rivetedIron.AddTorus(cx, baseY+h+0.065*scale, cz, 0.045*scale, 0.011*scale, 10, 6, 'z')
	for i := range 4 {
		ang := float64(i) * math.Pi * 0.5
		px := cx + r*1.05*math.Cos(ang)
		pz := cz + r*1.05*math.Sin(ang)
		bs.rivetedIron.AddCylinderY(px, pz, baseY+0.03*scale, baseY+h-0.04*scale, 0.010*scale, 0.010*scale, 6)
	}
}

// shydAddTimberStack emits a neat cribbed stack of seasoned oak hull planks.
func shydAddTimberStack(bs *shydBuilderSet, cx, baseY, cz, stackW, stackL float64, layers int, rng *shydRNG) {
	stickerH := 0.05
	plankH := 0.11
	plankW := 0.22
	cols := max(2, int(stackW/(plankW+0.03)))
	stepX := stackW / float64(cols)
	y := baseY
	for l := range layers {
		// Cross-stickers
		for _, zFrac := range []float64{-0.36, 0.0, 0.36} {
			sz := cz + zFrac*stackL
			bs.tarredTimber.AddBox(cx-stackW*0.52, cx+stackW*0.52, y, y+stickerH, sz-0.04, sz+0.04)
		}
		y += stickerH
		for c := range cols {
			px := cx - stackW*0.5 + (float64(c)+0.5)*stepX
			jitterZ := rng.RangeF(-0.08, 0.08)
			pLen := stackL * rng.RangeF(0.92, 1.0)
			target := &bs.seasonedOak
			if (l+c)%3 == 0 {
				target = &bs.plankScaffold
			}
			target.AddBox(px-plankW*0.46, px+plankW*0.46, y, y+plankH, cz-pLen*0.5+jitterZ, cz+pLen*0.5+jitterZ)
		}
		y += plankH
	}
}

// Preset 1: keel-cradle — heavy oak slipway keel blocks and diagonal timber shoring props supporting a laid wooden ship keel.
func shydBuildKeelCradle(bs *shydBuilderSet, w, d, h float64, rng *shydRNG) {
	halfW := w * 0.5
	halfD := d * 0.5

	// Twin longitudinal slipway groundways (tarred oak sleepers resting on y=0)
	sleeperY := 0.16
	for _, sx := range []float64{-halfW * 0.62, 0.0, halfW * 0.62} {
		bs.tarredTimber.AddBox(sx-0.16, sx+0.16, 0, sleeperY, -halfD*0.96, halfD*0.96)
	}
	// Transverse slipway tie-beams pinned with iron bolts
	tieCount := 9
	for i := range tieCount {
		tz := -halfD*0.88 + float64(i)*(d*0.88/float64(tieCount-1))
		bs.tarredTimber.AddBox(-halfW*0.86, halfW*0.86, 0, 0.13, tz-0.11, tz+0.11)
		for _, bx := range []float64{-halfW * 0.62, halfW * 0.62} {
			bs.rivetedIron.AddCylinderY(bx, tz, 0.13, 0.21, 0.028, 0.028, 8)
		}
	}

	// Stacked cribbed oak keel blocks along centerline (Z axis)
	keelBaseY := 0.78
	blockCount := 7
	for i := range blockCount {
		bz := -halfD*0.76 + float64(i)*(d*0.76/float64(blockCount-1))
		// Lower broad oak crib block
		bs.tarredTimber.AddBox(-0.56, 0.56, sleeperY, sleeperY+0.22, bz-0.22, bz+0.22)
		// Mid oak block
		bs.seasonedOak.AddBox(-0.44, 0.44, sleeperY+0.22, sleeperY+0.44, bz-0.19, bz+0.19)
		// Twin splitting wedges & cap timber
		bs.plankScaffold.AddBox(-0.34, -0.02, sleeperY+0.44, keelBaseY, bz-0.16, bz+0.16)
		bs.plankScaffold.AddBox(0.02, 0.34, sleeperY+0.44, keelBaseY, bz-0.16, bz+0.16)
		// Iron tie-straps clamping keel blocks
		bs.rivetedIron.AddBox(-0.47, -0.43, sleeperY+0.16, keelBaseY-0.04, bz-0.05, bz+0.05)
		bs.rivetedIron.AddBox(0.43, 0.47, sleeperY+0.16, keelBaseY-0.04, bz-0.05, bz+0.05)
	}

	// Main laid wooden ship keel + keelson beam
	keelH := 0.42
	keelW := 0.34
	bs.seasonedOak.AddBox(-keelW*0.5, keelW*0.5, keelBaseY, keelBaseY+keelH, -halfD*0.82, halfD*0.80)
	// False keel shoe (copper/tarred strip beneath)
	bs.copperSheathing.AddBox(-keelW*0.52, keelW*0.52, keelBaseY-0.04, keelBaseY+0.04, -halfD*0.80, halfD*0.78)
	// Keelson rider timber on top with bolted iron fish-plates
	bs.tarredTimber.AddBox(-keelW*0.40, keelW*0.40, keelBaseY+keelH, keelBaseY+keelH+0.18, -halfD*0.74, halfD*0.72)
	for i := range 6 {
		pz := -halfD*0.64 + float64(i)*(d*0.64/5.0)
		bs.rivetedIron.AddBox(-keelW*0.54, keelW*0.54, keelBaseY+0.08, keelBaseY+keelH-0.06, pz-0.07, pz+0.07)
		bs.brassFittings.AddCylinderY(0, pz, keelBaseY+keelH+0.18, keelBaseY+keelH+0.23, 0.026, 0.026, 8)
	}

	// Sweeping curved stempost at +Z bow
	stemBase := [3]float64{0, keelBaseY + keelH*0.5, halfD * 0.78}
	stemMid := [3]float64{0, keelBaseY + keelH + (h-keelBaseY-keelH)*0.48, halfD * 0.90}
	stemTop := [3]float64{0, h, halfD * 0.98}
	bs.seasonedOak.AddBeam(stemBase, stemMid, 0.28, 0.34)
	bs.seasonedOak.AddBeam(stemMid, stemTop, 0.24, 0.30)
	// Apron knee bracing the stempost
	bs.tarredTimber.AddBeam([3]float64{0, keelBaseY + keelH + 0.10, halfD * 0.58}, stemMid, 0.20, 0.24)
	bs.rivetedIron.AddBox(-0.17, 0.17, stemMid[1]-0.09, stemMid[1]+0.09, stemMid[2]-0.16, stemMid[2]+0.16)

	// Raked sternpost at -Z stern with rudder gudgeon straps
	sternBase := [3]float64{0, keelBaseY + keelH*0.5, -halfD * 0.80}
	sternTop := [3]float64{0, h * 0.92, -halfD * 0.94}
	bs.seasonedOak.AddBeam(sternBase, sternTop, 0.26, 0.32)
	bs.tarredTimber.AddBeam([3]float64{0, keelBaseY + keelH + 0.10, -halfD * 0.60}, [3]float64{0, h * 0.56, -halfD * 0.88}, 0.20, 0.22)
	for _, frac := range []float64{0.35, 0.62, 0.84} {
		gy := sternBase[1] + frac*(sternTop[1]-sternBase[1])
		gz := sternBase[2] + frac*(sternTop[2]-sternBase[2])
		bs.brassFittings.AddBox(-0.16, 0.16, gy-0.04, gy+0.04, gz-0.19, gz+0.12)
	}

	// Diagonal timber shoring props bracing both sides of the keel
	shoreCount := 5
	for i := range shoreCount {
		sz := -halfD*0.60 + float64(i)*(d*0.60/float64(shoreCount-1))
		for _, side := range []float64{-1, 1} {
			footX := side * (halfW*0.76 + rng.RangeF(-0.04, 0.04))
			headX := side * (keelW*0.5 + 0.04)
			bs.seasonedOak.AddBeam(
				[3]float64{footX, sleeperY, sz},
				[3]float64{headX, keelBaseY + keelH + 0.05, sz},
				0.13, 0.13,
			)
			// Footing sole-wedge block
			bs.plankScaffold.AddBox(footX-0.14, footX+0.14, sleeperY, sleeperY+0.11, sz-0.12, sz+0.12)
			// Iron collar at top of shore
			bs.rivetedIron.AddBox(headX-0.06, headX+0.06, keelBaseY+keelH-0.04, keelBaseY+keelH+0.12, sz-0.08, sz+0.08)
		}
	}

	// Shipwright's oak tool chest & coiled measuring line beside the cradle
	bs.plankScaffold.AddBox(halfW*0.56, halfW*0.92, 0, 0.42, halfD*0.24, halfD*0.42)
	bs.rivetedIron.AddBox(halfW*0.55, halfW*0.93, 0.38, 0.44, halfD*0.23, halfD*0.43)
	shydAddRopeCoil(bs, -halfW*0.74, 0.0, -halfD*0.25, 0.28, 0.032, 3)
}

// Preset 2: ship-rib-frame — dramatic curving skeleton of oak hull ribs rising from a central keel beam with scaffolding planks.
func shydBuildShipRibFrame(bs *shydBuilderSet, w, d, h float64, rng *shydRNG) {
	halfW := w * 0.5
	halfD := d * 0.5

	// Grounded timber keel cradle sleepers & keel blocks
	for _, sx := range []float64{-halfW * 0.32, 0, halfW * 0.32} {
		bs.tarredTimber.AddBox(sx-0.14, sx+0.14, 0, 0.14, -halfD*0.92, halfD*0.92)
	}
	keelBaseY := 0.62
	keelH := 0.38
	keelW := 0.34
	for i := range 7 {
		bz := -halfD*0.76 + float64(i)*(d*0.76/6.0)
		bs.tarredTimber.AddBox(-0.48, 0.48, 0.14, 0.38, bz-0.20, bz+0.20)
		bs.seasonedOak.AddBox(-0.36, 0.36, 0.38, keelBaseY, bz-0.17, bz+0.17)
	}

	// Main keel & keelson
	bs.seasonedOak.AddBox(-keelW*0.5, keelW*0.5, keelBaseY, keelBaseY+keelH, -halfD*0.80, halfD*0.78)
	bs.tarredTimber.AddBox(-keelW*0.38, keelW*0.38, keelBaseY+keelH, keelBaseY+keelH+0.16, -halfD*0.74, halfD*0.72)

	// Sweeping curved bow stempost & bowsprit spar knee (+Z)
	bowPts := [][3]float64{
		{0, keelBaseY + 0.18, halfD * 0.76},
		{0, keelBaseY + 1.10, halfD * 0.88},
		{0, h * 0.62, halfD * 0.94},
		{0, h * 0.94, halfD * 0.98},
	}
	for k := 0; k < len(bowPts)-1; k++ {
		bs.seasonedOak.AddBeam(bowPts[k], bowPts[k+1], 0.26, 0.30)
	}
	// Sternpost & transom wing beams (-Z)
	sternBase := [3]float64{0, keelBaseY + 0.18, -halfD * 0.78}
	sternTop := [3]float64{0, h * 0.88, -halfD * 0.90}
	bs.seasonedOak.AddBeam(sternBase, sternTop, 0.26, 0.30)
	for _, ty := range []float64{h * 0.56, h * 0.72, h * 0.86} {
		tw := halfW * 0.42 * (0.75 + 0.25*(ty/h))
		bs.seasonedOak.AddBox(-tw, tw, ty-0.10, ty+0.10, -halfD*0.92, -halfD*0.80)
	}

	// Curving oak hull ribs (paired futtock frames) along Z
	ribCount := 11
	ribSegs := 8
	hullHalfBeam := halfW * 0.66
	gunwaleY := h * 0.86
	keelTopY := keelBaseY + keelH*0.65

	// Track stringer points along the hull ribs for longitudinal clamp beams
	stringerFracs := []float64{0.35, 0.68, 0.95}
	stringerPts := make([][][3]float64, len(stringerFracs)*2)

	for i := range ribCount {
		u := float64(i)/float64(ribCount-1)*2.0 - 1.0 // -1 stern to +1 bow
		rz := u * halfD * 0.72
		// Classic tall-ship waterline beam taper: full amidships, pinched at bow & stern
		beamScale := math.Pow(math.Max(0.18, 1.0-0.80*u*u), 0.62)
		if u > 0.2 {
			beamScale *= 1.0 - 0.18*(u-0.2)
		}
		localHalfBeam := hullHalfBeam * beamScale
		// Sheer curve rises toward bow and stern
		sheerBoost := 0.38 * u * u
		localTopY := gunwaleY + sheerBoost
		deadrise := 0.26 * (1.0 - beamScale)

		for sideIdx, side := range []float64{-1, 1} {
			pts := make([][3]float64, ribSegs+1)
			for s := 0; s <= ribSegs; s++ {
				t := float64(s) / float64(ribSegs)
				// Smooth tumblehome rib profile: wide at bilge/mid, slight inward curve near gunwale
				xCurve := math.Sin(t * math.Pi * 0.58)
				tumble := 1.0 - 0.08*math.Max(0, (t-0.65)/0.35)
				px := side * localHalfBeam * xCurve * tumble
				py := keelTopY + deadrise*(1.0-t) + (localTopY-keelTopY)*math.Pow(t, 1.18)
				pts[s] = [3]float64{px, py, rz}
			}
			for s := 0; s < ribSegs; s++ {
				thick := 0.16 - 0.04*(float64(s)/float64(ribSegs))
				bs.seasonedOak.AddBeam(pts[s], pts[s+1], thick, thick*1.12)
			}
			// Iron floor-plate bolt at keel junction
			bs.rivetedIron.AddBox(-0.22, 0.22, keelTopY-0.06, keelTopY+0.12, rz-0.07, rz+0.07)

			for fIdx, frac := range stringerFracs {
				sIdx := int(math.Round(frac * float64(ribSegs)))
				if sIdx > ribSegs {
					sIdx = ribSegs
				}
				slot := sideIdx*len(stringerFracs) + fIdx
				stringerPts[slot] = append(stringerPts[slot], pts[sIdx])
			}
		}

		// Cross deck-beams on every second midship rib
		if i >= 2 && i <= ribCount-3 && i%2 == 0 {
			deckY := keelTopY + (localTopY-keelTopY)*0.68
			halfSpan := localHalfBeam * 0.90
			bs.tarredTimber.AddBox(-halfSpan, halfSpan, deckY-0.09, deckY+0.09, rz-0.09, rz+0.09)
			// Hanging iron knees under each deck beam end
			for _, side := range []float64{-1, 1} {
				bs.rivetedIron.AddBeam(
					[3]float64{side * (halfSpan - 0.30), deckY - 0.04, rz},
					[3]float64{side * (halfSpan - 0.04), deckY - 0.36, rz},
					0.06, 0.06,
				)
			}
		}
	}

	// Longitudinal hull stringers (ribbands & wales) tying all curved ribs together
	for _, track := range stringerPts {
		for k := 0; k < len(track)-1; k++ {
			bs.tarredTimber.AddBeam(track[k], track[k+1], 0.11, 0.13)
		}
	}

	// Flanking shipwright scaffolding towers & plank catwalks on port and starboard
	scaffX := halfW * 0.86
	scaffH := h * 0.76
	for _, side := range []float64{-1, 1} {
		innerX := side * (scaffX - 0.34)
		outerX := side * (scaffX + 0.34)
		midX := side * scaffX
		// Vertical scaffold poles
		for _, pz := range []float64{-halfD * 0.62, -halfD * 0.18, halfD * 0.26, halfD * 0.62} {
			bs.tarredTimber.AddCylinderY(innerX, pz, 0, scaffH, 0.065, 0.058, 8)
			bs.tarredTimber.AddCylinderY(outerX, pz, 0, scaffH, 0.065, 0.058, 8)
			// Cross ledgers at two working tiers
			for _, ly := range []float64{scaffH * 0.42, scaffH * 0.82} {
				bs.seasonedOak.AddBox(min(innerX, outerX)-0.08, max(innerX, outerX)+0.08, ly-0.06, ly+0.06, pz-0.06, pz+0.06)
			}
		}
		// Planked catwalk decks at two tiers
		for _, ly := range []float64{scaffH * 0.42, scaffH * 0.82} {
			for p := range 3 {
				px := midX + (float64(p)-1.0)*0.21
				bs.plankScaffold.AddBox(px-0.095, px+0.095, ly+0.06, ly+0.11, -halfD*0.66, halfD*0.66)
			}
			// Guardrail along outer edge
			bs.seasonedOak.AddBox(outerX-0.04, outerX+0.04, ly+0.78, ly+0.84, -halfD*0.64, halfD*0.64)
		}
		// Diagonal scaffold X-bracing
		bs.seasonedOak.AddBeam([3]float64{outerX, 0.15, -halfD * 0.62}, [3]float64{outerX, scaffH * 0.82, -halfD * 0.18}, 0.07, 0.07)
		bs.seasonedOak.AddBeam([3]float64{outerX, 0.15, halfD * 0.26}, [3]float64{outerX, scaffH * 0.82, halfD * 0.62}, 0.07, 0.07)
	}

	// Hanging brass work lanterns at bow and starboard scaffold
	shydAddLantern(bs, halfW*0.86, scaffH*0.84, halfD*0.58, 1.05)
	shydAddLantern(bs, -halfW*0.86, scaffH*0.84, -halfD*0.58, 1.05)
	_ = rng
}

// Preset 3: drydock-gate — massive riveted iron-and-timber caisson drydock floodgate with twin capstan winches and walkway.
func shydBuildDrydockGate(bs *shydBuilderSet, w, d, h float64, rng *shydRNG) {
	halfW := w * 0.5
	halfD := d * 0.5

	// Heavy stone/brick masonry dock sill & flanking abutment piers
	sillH := 0.34
	pierW := w * 0.14
	bs.brickMasonry.AddBox(-halfW, halfW, 0, sillH, -halfD*0.68, halfD*0.68)
	for _, side := range []float64{-1, 1} {
		x0 := side*(halfW-pierW) - (1-side)*0.5*0
		x1 := side * halfW
		if x0 > x1 {
			x0, x1 = x1, x0
		}
		bs.brickMasonry.AddBox(x0, x1, sillH, h*0.86, -halfD*0.84, halfD*0.84)
		// Stepped granite coping cap
		bs.brickMasonry.AddBox(x0-0.08, x1+0.08, h*0.86, h*0.92, -halfD*0.88, halfD*0.88)
	}

	// Massive caisson floodgate wall spanning between abutments
	gateHalfW := halfW - pierW + 0.08
	gateThick := d * 0.34
	gateTopY := h * 0.82

	// Vertical heavy tarred oak planking core
	plankCount := 20
	plankW := (2.0 * gateHalfW) / float64(plankCount)
	for i := range plankCount {
		px := -gateHalfW + (float64(i)+0.5)*plankW
		target := &bs.tarredTimber
		if i%2 == 0 {
			target = &bs.seasonedOak
		}
		target.AddBox(px-plankW*0.47, px+plankW*0.47, sillH, gateTopY, -gateThick*0.46, gateThick*0.46)
	}

	// Riveted iron framing girders (horizontal walings & vertical stiffener ribs)
	horizLevels := []float64{sillH + 0.25, sillH + (gateTopY-sillH)*0.34, sillH + (gateTopY-sillH)*0.67, gateTopY - 0.16}
	for _, gy := range horizLevels {
		bs.rivetedIron.AddBox(-gateHalfW, gateHalfW, gy-0.11, gy+0.11, -gateThick*0.56, gateThick*0.56)
		// Rivet heads along front and back flanges
		for r := range 16 {
			rx := -gateHalfW*0.92 + float64(r)*(2.0*gateHalfW*0.92/15.0)
			bs.rivetedIron.AddBox(rx-0.025, rx+0.025, gy-0.03, gy+0.03, gateThick*0.56, gateThick*0.60)
			bs.rivetedIron.AddBox(rx-0.025, rx+0.025, gy-0.03, gy+0.03, -gateThick*0.60, -gateThick*0.56)
		}
	}
	for v := range 7 {
		vx := -gateHalfW*0.88 + float64(v)*(2.0*gateHalfW*0.88/6.0)
		bs.rivetedIron.AddBox(vx-0.09, vx+0.09, sillH, gateTopY, -gateThick*0.58, gateThick*0.58)
	}

	// Twin sluice flood-valve ports with brass screw-stems & handwheels
	for _, sx := range []float64{-gateHalfW * 0.42, gateHalfW * 0.42} {
		// Recessed iron sluice frame
		bs.rivetedIron.AddBox(sx-0.46, sx+0.46, sillH+0.45, sillH+1.25, -gateThick*0.64, gateThick*0.64)
		bs.moltenPitch.AddBox(sx-0.34, sx+0.34, sillH+0.55, sillH+1.15, -gateThick*0.66, gateThick*0.66)
		// Vertical brass threaded lifting rod rising to walkway
		bs.brassFittings.AddCylinderY(sx, gateThick*0.32, sillH+1.25, gateTopY+0.92, 0.034, 0.034, 10)
		// Brass handwheel atop valve stem
		bs.brassFittings.AddTorus(sx, gateTopY+0.92, gateThick*0.32, 0.24, 0.026, 16, 8, 'y')
		bs.brassFittings.AddBox(sx-0.23, sx+0.23, gateTopY+0.90, gateTopY+0.94, gateThick*0.32-0.02, gateThick*0.32+0.02)
		bs.brassFittings.AddBox(sx-0.02, sx+0.02, gateTopY+0.90, gateTopY+0.94, gateThick*0.32-0.23, gateThick*0.32+0.23)
	}

	// Top timber walkway deck & iron stanchion railings
	walkW := gateThick * 1.48
	for p := range 5 {
		pz := -walkW*0.45 + float64(p)*(walkW*0.90/4.0)
		bs.plankScaffold.AddBox(-halfW*0.96, halfW*0.96, gateTopY, gateTopY+0.09, pz-0.11, pz+0.11)
	}
	railY := gateTopY + 0.96
	for _, rz := range []float64{-walkW * 0.46, walkW * 0.46} {
		bs.rivetedIron.AddBox(-gateHalfW, gateHalfW, railY-0.03, railY+0.03, rz-0.03, rz+0.03)
		bs.rivetedIron.AddBox(-gateHalfW, gateHalfW, gateTopY+0.50, gateTopY+0.54, rz-0.025, rz+0.025)
		for s := range 9 {
			sx := -gateHalfW + float64(s)*(2.0*gateHalfW/8.0)
			bs.rivetedIron.AddCylinderY(sx, rz, gateTopY+0.09, railY+0.04, 0.028, 0.028, 8)
		}
	}

	// Twin capstan winches mounted on the flanking masonry abutments
	for _, side := range []float64{-1, 1} {
		cx := side * (halfW - pierW*0.52)
		baseY := h * 0.92
		// Iron pawl base ring
		bs.rivetedIron.AddCylinderY(cx, 0, baseY, baseY+0.12, 0.36, 0.32, 14)
		// Hourglass oak capstan barrel
		bs.seasonedOak.AddCylinderY(cx, 0, baseY+0.12, baseY+0.44, 0.28, 0.20, 12)
		bs.seasonedOak.AddCylinderY(cx, 0, baseY+0.44, baseY+0.78, 0.20, 0.30, 12)
		// Brass drumhead cap with iron capstan bars
		bs.brassFittings.AddCylinderY(cx, 0, baseY+0.78, baseY+0.94, 0.34, 0.34, 14)
		for b := range 4 {
			ang := float64(b)*math.Pi*0.5 + 0.35
			dx, dz := math.Cos(ang), math.Sin(ang)
			bs.seasonedOak.AddCylinderSegment(
				[3]float64{cx + dx*0.26, baseY + 0.86, dz * 0.26},
				[3]float64{cx + dx*0.78, baseY + 0.86, dz * 0.78},
				0.034, 0.026, 8,
			)
		}
		// Coiled hawser around the capstan waist
		bs.hempRope.AddTorus(cx, baseY+0.42, 0, 0.24, 0.036, 16, 8, 'y')
		bs.hempRope.AddTorus(cx, baseY+0.50, 0, 0.24, 0.036, 16, 8, 'y')
		// Dockside warning lantern atop each abutment
		shydAddLantern(bs, cx, baseY, halfD*0.56, 1.0)
	}
	_ = rng
}

// Preset 4: gantry-winch — tall A-frame timber-and-steel shipyard sheerlegs crane with block-and-tackle hoist.
func shydBuildGantryWinch(bs *shydBuilderSet, w, d, h float64, rng *shydRNG) {
	halfW := w * 0.5
	halfD := d * 0.5

	// Heavy masonry & timber foundation pads at the three sheerlegs anchor points
	frontZ := halfD * 0.36
	backZ := -halfD * 0.76
	footY := 0.32
	for _, fx := range []float64{-halfW * 0.78, halfW * 0.78} {
		bs.brickMasonry.AddBox(fx-0.46, fx+0.46, 0, footY, frontZ-0.46, frontZ+0.46)
		bs.rivetedIron.AddBox(fx-0.30, fx+0.30, footY, footY+0.12, frontZ-0.30, frontZ+0.30)
	}
	// Rear winch bed masonry plinth
	bs.brickMasonry.AddBox(-halfW*0.52, halfW*0.52, 0, footY+0.06, backZ-0.55, backZ+0.68)
	bs.tarredTimber.AddBox(-halfW*0.48, halfW*0.48, footY+0.06, footY+0.20, backZ-0.48, backZ+0.60)

	// Tall splayed A-frame sheerlegs leaning forward over the load zone
	apex := [3]float64{0, h * 0.94, halfD * 0.62}
	legL := [3]float64{-halfW * 0.78, footY + 0.08, frontZ}
	legR := [3]float64{halfW * 0.78, footY + 0.08, frontZ}
	legBack := [3]float64{0, footY + 0.18, backZ}

	bs.seasonedOak.AddBeam(legL, apex, 0.28, 0.28)
	bs.seasonedOak.AddBeam(legR, apex, 0.28, 0.28)
	bs.tarredTimber.AddBeam(legBack, apex, 0.26, 0.26)

	// Horizontal timber cross-beams & X-bracing between the two A-frame legs
	for _, frac := range []float64{0.32, 0.64} {
		pL := [3]float64{
			legL[0] + frac*(apex[0]-legL[0]),
			legL[1] + frac*(apex[1]-legL[1]),
			legL[2] + frac*(apex[2]-legL[2]),
		}
		pR := [3]float64{
			legR[0] + frac*(apex[0]-legR[0]),
			legR[1] + frac*(apex[1]-legR[1]),
			legR[2] + frac*(apex[2]-legR[2]),
		}
		bs.tarredTimber.AddBeam(pL, pR, 0.18, 0.20)
		// Iron collar straps at joints
		bs.rivetedIron.AddBox(pL[0]-0.18, pL[0]+0.18, pL[1]-0.13, pL[1]+0.13, pL[2]-0.18, pL[2]+0.18)
		bs.rivetedIron.AddBox(pR[0]-0.18, pR[0]+0.18, pR[1]-0.13, pR[1]+0.13, pR[2]-0.18, pR[2]+0.18)
	}
	// Diagonal cross-braces inside the A-frame bay
	pL1 := [3]float64{legL[0] + 0.32*(apex[0]-legL[0]), legL[1] + 0.32*(apex[1]-legL[1]), legL[2] + 0.32*(apex[2]-legL[2])}
	pR1 := [3]float64{legR[0] + 0.32*(apex[0]-legR[0]), legR[1] + 0.32*(apex[1]-legR[1]), legR[2] + 0.32*(apex[2]-legR[2])}
	pL2 := [3]float64{legL[0] + 0.64*(apex[0]-legL[0]), legL[1] + 0.64*(apex[1]-legL[1]), legL[2] + 0.64*(apex[2]-legL[2])}
	pR2 := [3]float64{legR[0] + 0.64*(apex[0]-legR[0]), legR[1] + 0.64*(apex[1]-legR[1]), legR[2] + 0.64*(apex[2]-legR[2])}
	bs.seasonedOak.AddBeam(pL1, pR2, 0.11, 0.11)
	bs.seasonedOak.AddBeam(pR1, pL2, 0.11, 0.11)

	// Riveted iron head-crown & upper sheave block at apex
	bs.rivetedIron.AddBox(-0.34, 0.34, apex[1]-0.26, apex[1]+0.24, apex[2]-0.30, apex[2]+0.30)
	bs.brassFittings.AddCylinderSegment([3]float64{-0.38, apex[1], apex[2]}, [3]float64{0.38, apex[1], apex[2]}, 0.08, 0.08, 12)
	bs.brassFittings.AddTorus(0, apex[1]-0.34, apex[2], 0.16, 0.045, 16, 8, 'x')

	// Geared hoist winch drum mounted on the rear plinth
	winchY := footY + 0.72
	winchZ := backZ + 0.12
	for _, sx := range []float64{-0.64, 0.64} {
		// Cast-iron A-stand cheek plates
		bs.rivetedIron.AddBox(sx-0.07, sx+0.07, footY+0.20, winchY+0.34, winchZ-0.38, winchZ+0.38)
	}
	// Timber & rope-wound winch drum
	bs.seasonedOak.AddCylinderSegment([3]float64{-0.58, winchY, winchZ}, [3]float64{0.58, winchY, winchZ}, 0.24, 0.24, 14)
	for i := range 9 {
		wx := -0.46 + float64(i)*0.115
		bs.hempRope.AddTorus(wx, winchY, winchZ, 0.26, 0.036, 14, 8, 'x')
	}
	// Brass spur gear wheel & twin iron hand cranks
	bs.brassFittings.AddCylinderSegment([3]float64{0.71, winchY, winchZ}, [3]float64{0.78, winchY, winchZ}, 0.42, 0.42, 18)
	bs.rivetedIron.AddCylinderSegment([3]float64{-0.88, winchY, winchZ}, [3]float64{0.92, winchY, winchZ}, 0.045, 0.045, 10)
	for _, side := range []float64{-1, 1} {
		cx := side * 0.90
		bs.rivetedIron.AddBeam([3]float64{cx, winchY, winchZ}, [3]float64{cx, winchY + 0.42, winchZ + 0.10}, 0.05, 0.05)
		bs.seasonedOak.AddCylinderSegment([3]float64{cx, winchY + 0.42, winchZ + 0.10}, [3]float64{cx + side*0.24, winchY + 0.42, winchZ + 0.10}, 0.034, 0.034, 8)
	}

	// Hauling cable from winch drum up to apex sheave
	bs.hempRope.AddCylinderSegment([3]float64{0, winchY + 0.24, winchZ}, [3]float64{0, apex[1] - 0.10, apex[2]}, 0.028, 0.028, 8)

	// Block-and-tackle hoist hanging down from apex to a suspended heavy oak timber baulk
	hookY := h * 0.42
	for _, dx := range []float64{-0.10, 0.0, 0.10} {
		bs.hempRope.AddCylinderY(dx, apex[2], hookY+0.24, apex[1]-0.30, 0.022, 0.022, 8)
	}
	// Lower tackle block housing + brass sheave + iron cargo hook
	bs.seasonedOak.AddBox(-0.18, 0.18, hookY+0.12, hookY+0.44, apex[2]-0.12, apex[2]+0.12)
	bs.rivetedIron.AddBox(-0.20, 0.20, hookY+0.22, hookY+0.34, apex[2]-0.13, apex[2]+0.13)
	bs.brassFittings.AddCylinderSegment([3]float64{-0.21, hookY + 0.28, apex[2]}, [3]float64{0.21, hookY + 0.28, apex[2]}, 0.04, 0.04, 10)
	bs.rivetedIron.AddTorus(0, hookY, apex[2], 0.12, 0.032, 14, 8, 'z')

	// Slung heavy oak keel timber suspended just above ground
	beamY := hookY - 0.82
	bs.hempRope.AddCylinderSegment([3]float64{0, hookY - 0.10, apex[2]}, [3]float64{-0.70, beamY + 0.16, apex[2]}, 0.022, 0.022, 8)
	bs.hempRope.AddCylinderSegment([3]float64{0, hookY - 0.10, apex[2]}, [3]float64{0.70, beamY + 0.16, apex[2]}, 0.022, 0.022, 8)
	bs.seasonedOak.AddBox(-1.25, 1.25, beamY-0.16, beamY+0.16, apex[2]-0.18, apex[2]+0.18)
	bs.hempRope.AddTorus(-0.70, beamY, apex[2], 0.22, 0.028, 12, 6, 'x')
	bs.hempRope.AddTorus(0.70, beamY, apex[2], 0.22, 0.028, 12, 6, 'x')

	// Crane work lantern hung from the left leg
	shydAddLantern(bs, pL1[0]-0.24, pL1[1]-0.42, pL1[2], 1.0)
	_ = rng
}

// Preset 5: rope-walk — long wooden hawser-twisting rig with spoked twisting wheels, hemp coils, and tarred rope spools.
func shydBuildRopeWalk(bs *shydBuilderSet, w, d, h float64, rng *shydRNG) {
	halfW := w * 0.5
	halfD := d * 0.5

	// Low planked rope-walk runner deck resting on y = 0
	deckY := 0.10
	for _, rx := range []float64{-halfW * 0.48, halfW * 0.48} {
		bs.tarredTimber.AddBox(rx-0.09, rx+0.09, 0, deckY, -halfD*0.96, halfD*0.96)
	}
	plankCount := 24
	pStep := (d * 0.94) / float64(plankCount)
	for i := range plankCount {
		pz := -halfD*0.47*2.0 + (float64(i)+0.5)*pStep
		bs.plankScaffold.AddBox(-halfW*0.56, halfW*0.56, deckY, deckY+0.05, pz-pStep*0.44, pz+pStep*0.44)
	}
	floorY := deckY + 0.05

	// Head twisting-jack frame at -Z end with large spoked flywheel
	headZ := -halfD * 0.82
	wheelY := floorY + 0.92
	for _, sx := range []float64{-0.46, 0.46} {
		bs.seasonedOak.AddBox(sx-0.08, sx+0.08, floorY, wheelY+0.44, headZ-0.12, headZ+0.12)
		bs.seasonedOak.AddBeam([3]float64{sx, floorY, headZ + 0.44}, [3]float64{sx, wheelY + 0.16, headZ}, 0.09, 0.09)
	}
	bs.seasonedOak.AddBox(-0.56, 0.56, wheelY+0.34, wheelY+0.48, headZ-0.14, headZ+0.14)
	bs.seasonedOak.AddBox(-0.56, 0.56, floorY, floorY+0.16, headZ-0.28, headZ+0.48)

	// Large spoked twisting flywheel mounted on the head jack
	wheelR := min(0.68, h*0.36)
	bs.seasonedOak.AddTorus(0, wheelY, headZ-0.16, wheelR, 0.052, 22, 8, 'z')
	bs.rivetedIron.AddTorus(0, wheelY, headZ-0.16, wheelR+0.042, 0.018, 22, 6, 'z')
	bs.brassFittings.AddCylinderSegment([3]float64{0, wheelY, headZ - 0.28}, [3]float64{0, wheelY, headZ + 0.16}, 0.09, 0.09, 12)
	for s := range 8 {
		ang := float64(s) * math.Pi * 0.25
		bs.seasonedOak.AddCylinderSegment(
			[3]float64{0, wheelY, headZ - 0.16},
			[3]float64{wheelR * math.Cos(ang), wheelY + wheelR*math.Sin(ang), headZ - 0.16},
			0.028, 0.022, 8,
		)
	}
	// Three brass twisting whirl hooks on the front face of the head jack
	strandOffsets := [][2]float64{{-0.24, 0.06}, {0.0, 0.14}, {0.24, 0.06}}
	for _, off := range strandOffsets {
		bs.brassFittings.AddCylinderSegment(
			[3]float64{off[0], wheelY + off[1], headZ + 0.12},
			[3]float64{off[0], wheelY + off[1], headZ + 0.30},
			0.030, 0.024, 8,
		)
	}

	// Tail sledge & tensioning rig at +Z end weighted with iron ballast blocks
	tailZ := halfD * 0.80
	bs.tarredTimber.AddBox(-0.48, 0.48, floorY, floorY+0.14, tailZ-0.46, tailZ+0.46)
	for _, sx := range []float64{-0.36, 0.36} {
		bs.seasonedOak.AddBox(sx-0.07, sx+0.07, floorY+0.14, wheelY+0.26, tailZ-0.10, tailZ+0.10)
	}
	bs.seasonedOak.AddBox(-0.44, 0.44, wheelY+0.16, wheelY+0.28, tailZ-0.12, tailZ+0.12)
	// Iron counterweight ballast blocks on the sledge
	bs.rivetedIron.AddBox(-0.32, -0.04, floorY+0.14, floorY+0.42, tailZ+0.12, tailZ+0.40)
	bs.rivetedIron.AddBox(0.04, 0.32, floorY+0.14, floorY+0.42, tailZ+0.12, tailZ+0.40)
	// Tail swivel hook & small spoked hand-wheel
	bs.brassFittings.AddCylinderSegment([3]float64{0, wheelY + 0.08, tailZ - 0.24}, [3]float64{0, wheelY + 0.08, tailZ + 0.24}, 0.042, 0.042, 10)
	bs.seasonedOak.AddTorus(0, wheelY+0.08, tailZ+0.20, 0.32, 0.032, 16, 8, 'z')
	for s := range 6 {
		ang := float64(s) * math.Pi / 3.0
		bs.seasonedOak.AddCylinderSegment(
			[3]float64{0, wheelY + 0.08, tailZ + 0.20},
			[3]float64{0.32 * math.Cos(ang), wheelY + 0.08 + 0.32*math.Sin(ang), tailZ + 0.20},
			0.020, 0.018, 6,
		)
	}

	// Mid-span wooden top-cart (strand laying sled with grooved wooden top cone)
	cartZ := rng.RangeF(-0.35, 0.35)
	bs.plankScaffold.AddBox(-0.34, 0.34, floorY+0.12, floorY+0.22, cartZ-0.28, cartZ+0.28)
	for _, wx := range []float64{-0.36, 0.36} {
		for _, wz := range []float64{cartZ - 0.20, cartZ + 0.20} {
			bs.rivetedIron.AddCylinderSegment([3]float64{wx - 0.03, floorY + 0.12, wz}, [3]float64{wx + 0.03, floorY + 0.12, wz}, 0.12, 0.12, 12)
		}
	}
	bs.seasonedOak.AddBox(-0.08, 0.08, floorY+0.22, wheelY+0.02, cartZ-0.08, cartZ+0.08)
	// Conical hardwood laying-top where the 3 strands converge into a hawser
	bs.seasonedOak.AddCylinderSegment(
		[3]float64{0, wheelY + 0.08, cartZ - 0.22},
		[3]float64{0, wheelY + 0.08, cartZ + 0.22},
		0.15, 0.06, 12,
	)

	// Intermediate rope-support stakes along the walk
	for _, sz := range []float64{-halfD * 0.38, halfD * 0.38} {
		for _, sx := range []float64{-0.38, 0.38} {
			bs.tarredTimber.AddBox(sx-0.05, sx+0.05, floorY, wheelY+0.14, sz-0.05, sz+0.05)
		}
		bs.seasonedOak.AddBox(-0.44, 0.44, wheelY-0.04, wheelY+0.04, sz-0.05, sz+0.05)
	}

	// Three taut hemp strands from head whirls to laying-top, then single thick laid hawser to tail swivel
	for _, off := range strandOffsets {
		bs.hempRope.AddCylinderSegment(
			[3]float64{off[0], wheelY + off[1], headZ + 0.26},
			[3]float64{off[0] * 0.32, wheelY + 0.08 + off[1]*0.3, cartZ - 0.16},
			0.024, 0.024, 8,
		)
	}
	bs.hempRope.AddCylinderSegment(
		[3]float64{0, wheelY + 0.08, cartZ + 0.18},
		[3]float64{0, wheelY + 0.08, tailZ - 0.20},
		0.048, 0.048, 10,
	)

	// Tarred rope spools & stacked hemp coils flanking the walk
	for i, sz := range []float64{-halfD * 0.28, halfD * 0.24} {
		sx := halfW * 0.80
		if i%2 == 1 {
			sx = -halfW * 0.80
		}
		// Wooden spool flanges + tarred rope core
		bs.seasonedOak.AddCylinderY(sx, sz, 0, 0.06, 0.32, 0.32, 14)
		bs.tarredTimber.AddCylinderY(sx, sz, 0.06, 0.56, 0.25, 0.25, 14)
		bs.seasonedOak.AddCylinderY(sx, sz, 0.56, 0.62, 0.32, 0.32, 14)
		bs.rivetedIron.AddCylinderY(sx, sz, 0.62, 0.72, 0.04, 0.04, 8)
	}
	shydAddRopeCoil(bs, -halfW*0.78, 0, -halfD*0.52, 0.34, 0.036, 4)
	shydAddRopeCoil(bs, halfW*0.78, 0, halfD*0.52, 0.30, 0.034, 3)
}

// Preset 6: pitch-cauldron — brick-and-iron hull-caulking tar boiler with glowing firebox embers, ladle, oak pitch barrels.
func shydBuildPitchCauldron(bs *shydBuilderSet, w, d, h float64, rng *shydRNG) {
	halfW := w * 0.5
	halfD := d * 0.5

	// Brick hearth foundation apron resting flush on y = 0
	padH := 0.14
	bs.brickMasonry.AddBox(-halfW*0.64, halfW*0.42, 0, padH, -halfD*0.64, halfD*0.64)

	// Cylindrical / octagonal brick furnace base housing the firebox
	furnX := -halfW * 0.12
	furnZ := 0.0
	furnR := 0.72
	furnH := 0.86
	bs.brickMasonry.AddCylinderY(furnX, furnZ, padH, padH+furnH, furnR, furnR*0.95, 12)
	// Iron tension bands around the brick furnace
	for _, by := range []float64{padH + 0.22, padH + 0.56, padH + furnH - 0.06} {
		bs.rivetedIron.AddCylinderY(furnX, furnZ, by-0.025, by+0.025, furnR+0.02, furnR+0.02, 12)
	}

	// Recessed front firebox opening (+Z) with glowing ember bed & iron grate bars
	mouthY0 := padH + 0.08
	mouthY1 := padH + 0.52
	bs.rivetedIron.AddBox(furnX-0.34, furnX+0.34, mouthY0-0.04, mouthY1+0.06, furnZ+furnR-0.14, furnZ+furnR+0.06)
	// Glowing firebox ember core + scattered coals
	bs.fireboxEmber.AddBox(furnX-0.26, furnX+0.26, mouthY0, mouthY0+0.26, furnZ+furnR-0.24, furnZ+furnR+0.02)
	for i := range 6 {
		ex := furnX - 0.20 + float64(i)*0.08
		ez := furnZ + furnR - 0.02 + rng.RangeF(-0.04, 0.05)
		bs.fireboxEmber.AddEllipsoid(ex, mouthY0+0.06, ez, 0.055, 0.04, 0.055, 6, 8)
	}
	// Vertical iron grate bars across the firebox mouth
	for i := range 5 {
		gx := furnX - 0.22 + float64(i)*0.11
		bs.rivetedIron.AddCylinderY(gx, furnZ+furnR+0.04, mouthY0, mouthY1, 0.016, 0.016, 6)
	}

	// Rear brick-and-iron chimney flue stack (-Z)
	chimZ := furnZ - furnR - 0.16
	bs.brickMasonry.AddBox(furnX-0.26, furnX+0.26, padH, padH+furnH+0.42, chimZ-0.24, chimZ+0.24)
	bs.rivetedIron.AddCylinderY(furnX, chimZ, padH+furnH+0.42, h-0.14, 0.17, 0.14, 12)
	// Rain cap cone atop chimney
	bs.rivetedIron.AddCylinderY(furnX, chimZ, h-0.08, h, 0.26, 0.03, 12)
	for i := range 3 {
		ang := float64(i) * 2.0 * math.Pi / 3.0
		bs.rivetedIron.AddCylinderY(furnX+0.13*math.Cos(ang), chimZ+0.13*math.Sin(ang), h-0.16, h-0.07, 0.014, 0.014, 6)
	}

	// Heavy cast-iron pitch cauldron seated into the top of the brick furnace
	potY0 := padH + furnH - 0.10
	potY1 := padH + furnH + 0.56
	potR := 0.58
	bs.rivetedIron.AddCylinderY(furnX, furnZ, potY0, potY0+0.28, potR*0.86, potR, 16)
	bs.rivetedIron.AddCylinderY(furnX, furnZ, potY0+0.28, potY1, potR, potR*0.96, 16)
	// Rolled iron cauldron lip & twin lug handles
	bs.rivetedIron.AddTorus(furnX, potY1, furnZ, potR*0.97, 0.042, 18, 8, 'y')
	bs.rivetedIron.AddTorus(furnX-potR-0.05, potY1-0.12, furnZ, 0.09, 0.022, 12, 6, 'z')
	bs.rivetedIron.AddTorus(furnX+potR+0.05, potY1-0.12, furnZ, 0.09, 0.022, 12, 6, 'z')
	// Glossy molten black tar/pitch pool inside cauldron
	bs.moltenPitch.AddCylinderY(furnX, furnZ, potY1-0.08, potY1-0.02, potR*0.90, potR*0.90, 16)
	// Boiling pitch bubble domes
	bs.moltenPitch.AddEllipsoid(furnX-0.14, potY1-0.01, furnZ+0.10, 0.07, 0.045, 0.07, 6, 8)
	bs.moltenPitch.AddEllipsoid(furnX+0.18, potY1-0.01, furnZ-0.12, 0.055, 0.035, 0.055, 6, 8)

	// Long-handled iron caulking ladle resting across the cauldron rim
	ladleCup := [3]float64{furnX - 0.06, potY1 - 0.04, furnZ - 0.04}
	ladleEnd := [3]float64{furnX + 0.92, potY1 + 0.36, furnZ + 0.32}
	bs.rivetedIron.AddCylinderY(ladleCup[0], ladleCup[2], ladleCup[1]-0.06, ladleCup[1]+0.06, 0.11, 0.12, 10)
	bs.moltenPitch.AddCylinderY(ladleCup[0], ladleCup[2], ladleCup[1]+0.02, ladleCup[1]+0.065, 0.10, 0.10, 10)
	bs.rivetedIron.AddCylinderSegment(ladleCup, ladleEnd, 0.018, 0.018, 8)
	bs.seasonedOak.AddCylinderSegment(
		[3]float64{furnX + 0.66, potY1 + 0.25, furnZ + 0.22},
		ladleEnd,
		0.030, 0.028, 8,
	)

	// Flanking coopered oak pitch barrels (one open showing liquid pitch, one sealed)
	shydAddBarrel(bs, halfW*0.66, 0, -halfD*0.26, 0.32, 0.86, true)
	shydAddBarrel(bs, halfW*0.68, 0, halfD*0.36, 0.30, 0.82, false)

	// Low caulking tool bench with oakum fiber bundle & wooden caulking mallet
	benchX := -halfW * 0.78
	bs.plankScaffold.AddBox(benchX-0.26, benchX+0.26, 0.42, 0.48, -halfD*0.44, halfD*0.44)
	bs.tarredTimber.AddBox(benchX-0.22, benchX+0.22, 0, 0.42, -halfD*0.38, -halfD*0.30)
	bs.tarredTimber.AddBox(benchX-0.22, benchX+0.22, 0, 0.42, halfD*0.30, halfD*0.38)
	// Oakum hemp coil + caulking mallet on bench
	shydAddRopeCoil(bs, benchX, 0.48, -halfD*0.18, 0.18, 0.026, 3)
	bs.seasonedOak.AddCylinderSegment([3]float64{benchX - 0.12, 0.54, halfD * 0.20}, [3]float64{benchX + 0.12, 0.54, halfD * 0.20}, 0.055, 0.055, 10)
	bs.plankScaffold.AddCylinderSegment([3]float64{benchX, 0.54, halfD * 0.20}, [3]float64{benchX, 0.54, halfD * 0.42}, 0.020, 0.018, 8)
	bs.brassFittings.AddCylinderSegment([3]float64{benchX - 0.11, 0.54, halfD * 0.20}, [3]float64{benchX - 0.08, 0.54, halfD * 0.20}, 0.058, 0.058, 10)
	bs.brassFittings.AddCylinderSegment([3]float64{benchX + 0.08, 0.54, halfD * 0.20}, [3]float64{benchX + 0.11, 0.54, halfD * 0.20}, 0.058, 0.058, 10)
}

// Preset 7: sail-loft-table — broad planked sailmaker's cutting bench draped with stitched canvas sailcloth, brass grommet tools, rolled canvas bolts.
func shydBuildSailLoftTable(bs *shydBuilderSet, w, d, h float64, rng *shydRNG) {
	halfW := w * 0.5
	halfD := d * 0.5

	tableTopY := h * 0.64
	topThick := 0.08
	legInsetX := halfW * 0.84
	legInsetZ := halfD * 0.76

	// Heavy mortised oak trestle legs & lower stretcher frame
	for _, lx := range []float64{-legInsetX, 0, legInsetX} {
		for _, lz := range []float64{-legInsetZ, legInsetZ} {
			bs.seasonedOak.AddBox(lx-0.07, lx+0.07, 0, tableTopY-topThick, lz-0.07, lz+0.07)
		}
		// Cross-trestle foot & apron bar
		bs.tarredTimber.AddBox(lx-0.06, lx+0.06, 0.18, 0.28, -legInsetZ-0.06, legInsetZ+0.06)
		bs.seasonedOak.AddBox(lx-0.06, lx+0.06, tableTopY-topThick-0.14, tableTopY-topThick, -legInsetZ, legInsetZ)
	}
	// Longitudinal stretcher rails & lower storage shelf planks
	for _, lz := range []float64{-legInsetZ * 0.65, legInsetZ * 0.65} {
		bs.tarredTimber.AddBox(-legInsetX, legInsetX, 0.22, 0.30, lz-0.05, lz+0.05)
	}
	for p := range 5 {
		pz := -legInsetZ*0.72 + float64(p)*(legInsetZ*1.44/4.0)
		bs.plankScaffold.AddBox(-legInsetX+0.08, legInsetX-0.08, 0.30, 0.34, pz-0.11, pz+0.11)
	}

	// Broad planked sailmaker's tabletop
	plankCount := 7
	plankD := (d * 0.94) / float64(plankCount)
	for i := range plankCount {
		pz := -halfD*0.94 + (float64(i)+0.5)*plankD
		target := &bs.seasonedOak
		if i%2 == 1 {
			target = &bs.plankScaffold
		}
		target.AddBox(-halfW*0.96, halfW*0.96, tableTopY-topThick, tableTopY, pz-plankD*0.48, pz+plankD*0.48)
	}
	// Iron corner bracket straps on tabletop
	for _, sx := range []float64{-halfW * 0.96, halfW * 0.96} {
		for _, sz := range []float64{-halfD * 0.94, halfD * 0.94} {
			bs.rivetedIron.AddBox(sx-0.05, sx+0.05, tableTopY-topThick-0.02, tableTopY+0.005, sz-0.05, sz+0.05)
		}
	}

	// Draped stitched cream sailcloth across the bench with overhanging cascade along +Z edge
	clothX0 := -halfW * 0.78
	clothX1 := halfW * 0.56
	clothZ0 := -halfD * 0.72
	clothZ1 := halfD * 0.95
	clothY := tableTopY + 0.018
	bs.sailCanvas.AddBox(clothX0, clothX1, tableTopY, clothY, clothZ0, clothZ1)
	// Stitched panel seam ridges across the sailcloth
	for i := range 5 {
		sx := clothX0 + 0.14 + float64(i)*((clothX1-clothX0-0.28)/4.0)
		bs.sailCanvas.AddBox(sx-0.014, sx+0.014, clothY, clothY+0.009, clothZ0+0.04, clothZ1-0.02)
	}
	// Overhanging draped fold cascading down the +Z front edge in smooth wave segments
	drapeSegs := 6
	drapeLen := tableTopY * 0.58
	for s := range drapeSegs {
		t0 := float64(s) / float64(drapeSegs)
		t1 := float64(s+1) / float64(drapeSegs)
		y0 := clothY - t0*drapeLen
		y1 := clothY - t1*drapeLen
		z0 := clothZ1 + 0.02 + 0.04*math.Sin(t0*math.Pi)
		z1 := clothZ1 + 0.02 + 0.04*math.Sin(t1*math.Pi)
		bs.sailCanvas.AddBeam([3]float64{0.5 * (clothX0 + clothX1), y0, z0}, [3]float64{0.5 * (clothX0 + clothX1), y1, z1}, clothX1-clothX0, 0.022)
	}
	// Brass grommet eyelets along the sailcloth hem
	for i := range 5 {
		gx := clothX0 + 0.16 + float64(i)*((clothX1-clothX0-0.32)/4.0)
		bs.brassFittings.AddTorus(gx, clothY+0.008, clothZ0+0.10, 0.032, 0.010, 12, 6, 'y')
		bs.brassFittings.AddTorus(gx, clothY+0.008, clothZ1-0.12, 0.032, 0.010, 12, 6, 'y')
	}

	// Sailmaker's tools arranged on the clear +X end of the bench: brass grommet punch, fid, shears, waxed twine spool
	toolX := halfW * 0.74
	bs.brassFittings.AddCylinderY(toolX-0.08, -halfD*0.34, tableTopY, tableTopY+0.16, 0.028, 0.022, 10)
	bs.brassFittings.AddCylinderY(toolX+0.06, -halfD*0.26, tableTopY, tableTopY+0.12, 0.045, 0.045, 12)
	// Hardwood fid spike
	bs.seasonedOak.AddCylinderSegment([3]float64{toolX - 0.14, tableTopY + 0.025, 0.04}, [3]float64{toolX + 0.18, tableTopY + 0.025, 0.14}, 0.028, 0.006, 8)
	// Waxed twine spool + rope hank
	bs.seasonedOak.AddCylinderY(toolX+0.04, halfD*0.36, tableTopY, tableTopY+0.02, 0.085, 0.085, 12)
	bs.hempRope.AddCylinderY(toolX+0.04, halfD*0.36, tableTopY+0.02, tableTopY+0.15, 0.070, 0.070, 12)
	bs.seasonedOak.AddCylinderY(toolX+0.04, halfD*0.36, tableTopY+0.15, tableTopY+0.17, 0.085, 0.085, 12)
	// Brass shears blades
	bs.rivetedIron.AddOrientedBox([3]float64{toolX - 0.06, tableTopY + 0.015, halfD * 0.56}, [3]float64{0.26, 0.014, 0.042}, 0, 0.25, 0)
	bs.brassFittings.AddTorus(toolX-0.18, tableTopY+0.016, halfD*0.58, 0.036, 0.010, 10, 6, 'y')

	// Rolled sailcloth bolts stacked on the lower shelf and across the back-left corner
	for i := range 3 {
		bz := -legInsetZ*0.42 + float64(i)*0.34
		bs.sailCanvas.AddCylinderSegment(
			[3]float64{-legInsetX + 0.24, 0.47, bz},
			[3]float64{legInsetX - 0.24, 0.47, bz},
			0.12, 0.12, 14,
		)
		bs.hempRope.AddTorus(-legInsetX*0.45, 0.47, bz, 0.126, 0.014, 12, 6, 'x')
		bs.hempRope.AddTorus(legInsetX*0.45, 0.47, bz, 0.126, 0.014, 12, 6, 'x')
	}
	// Fresh bolt of canvas resting on the tabletop back-left
	bs.sailCanvas.AddCylinderSegment(
		[3]float64{clothX0 + 0.08, tableTopY + 0.13, -halfD * 0.72},
		[3]float64{clothX0 + 0.08, tableTopY + 0.13, halfD * 0.58},
		0.11, 0.11, 14,
	)

	// Brass workbench lamp stand at the back-right corner
	lampX := halfW * 0.80
	lampZ := -halfD * 0.68
	bs.brassFittings.AddCylinderY(lampX, lampZ, tableTopY, tableTopY+0.04, 0.10, 0.08, 12)
	bs.brassFittings.AddCylinderY(lampX, lampZ, tableTopY+0.04, h-0.36, 0.022, 0.020, 8)
	shydAddLantern(bs, lampX, h-0.36, lampZ, 0.92)
	_ = rng
}

// Preset 8: shipyard-bay — complete curated drydock shipyard vignette combining ship rib frame on keel cradle, gantry winch, pitch cauldron, rope walk, and stacked hull timber.
func shydBuildShipyardBay(bs *shydBuilderSet, w, d, h float64, rng *shydRNG) {
	halfW := w * 0.5
	halfD := d * 0.5

	// Stepped masonry drydock floor apron resting flush on y = 0
	floorH := 0.18
	bs.brickMasonry.AddBox(-halfW, halfW, 0, floorH, -halfD, halfD)
	// Raised stone quay curb along back (-Z) and right (+X) edges
	curbH := 0.56
	bs.brickMasonry.AddBox(-halfW, halfW, floorH, curbH, -halfD, -halfD+1.35)
	bs.brickMasonry.AddBox(halfW-1.45, halfW, floorH, curbH, -halfD+1.35, halfD)

	// Mooring iron bollards along the drydock quay curb
	for _, bx := range []float64{-halfW + 1.8, 0.0, halfW - 2.4} {
		bs.rivetedIron.AddCylinderY(bx, -halfD+0.68, curbH, curbH+0.42, 0.14, 0.13, 12)
		bs.rivetedIron.AddCylinderY(bx, -halfD+0.68, curbH+0.42, curbH+0.50, 0.19, 0.17, 12)
		shydAddRopeCoil(bs, bx+0.34, curbH, -halfD+0.68, 0.22, 0.026, 3)
	}

	// 1. Centerpiece: dramatic curving ship-rib-frame on its keel cradle
	var hull shydBuilderSet
	shydBuildShipRibFrame(&hull, 4.60, 8.80, 4.45, rng)
	shydMergePlaced(bs, &hull, 0.0, -0.45, floorH, 0.65)

	// 2. Towering A-frame gantry-winch crane flanking the starboard side of the hull
	var crane shydBuilderSet
	shydBuildGantryWinch(&crane, 4.20, 3.80, 6.20, rng)
	shydMergePlaced(bs, &crane, -math.Pi*0.44, 4.15, floorH, 0.85)

	// 3. Brick-and-iron pitch-cauldron & barrels on the front-left apron
	var pitch shydBuilderSet
	shydBuildPitchCauldron(&pitch, 3.00, 2.40, 2.30, rng)
	shydMergePlaced(bs, &pitch, 0.28, -5.25, floorH, 3.65)

	// 4. Rope-walk hawser twisting rig along the port (-X) edge
	var rope shydBuilderSet
	shydBuildRopeWalk(&rope, 2.05, 6.80, 1.85, rng)
	shydMergePlaced(bs, &rope, 0.0, -5.65, floorH, -1.65)

	// 5. Sail-loft-table tucked on the back-right quay apron
	var loft shydBuilderSet
	shydBuildSailLoftTable(&loft, 3.20, 1.85, 1.38, rng)
	shydMergePlaced(bs, &loft, 0.0, 3.60, floorH, -4.15)

	// 6. Cribbed stack of seasoned oak hull planking baulks on the front-right apron
	shydAddTimberStack(bs, 3.85, floorH, 4.55, 1.85, 3.20, 5, rng)

	// Extra pitch barrels & dockside lantern post
	shydAddBarrel(bs, -3.40, floorH, -4.35, 0.30, 0.82, false)
	shydAddBarrel(bs, -2.70, floorH, -4.55, 0.29, 0.80, true)
	bs.tarredTimber.AddCylinderY(halfW-0.75, halfD-1.10, curbH, curbH+2.65, 0.08, 0.065, 10)
	bs.rivetedIron.AddBox(halfW-1.35, halfW-0.72, curbH+2.50, curbH+2.58, halfD-1.14, halfD-1.06)
	shydAddLantern(bs, halfW-1.26, curbH+2.14, halfD-1.10, 1.15)
	_ = h
}

// BuildShipyard builds a procedural drydock shipyard, hull-cradle, or naval repair yard prop asset
// aligned flush to Y = 0 with deterministic geometry, UVs, outward unit normals,
// tangents, and multi-material PBR slots.
func BuildShipyard(opts ShipyardOptions) (*scenemodel.Built, ShipyardReport, error) {
	norm, err := shydResolveOptions(opts)
	if err != nil {
		return nil, ShipyardReport{}, err
	}

	rng := shydNewRNG(norm.seed)
	var bs shydBuilderSet

	switch norm.preset {
	case ShipyardTypeKeelCradle:
		shydBuildKeelCradle(&bs, norm.defDims.Width, norm.defDims.Depth, norm.defDims.Height, rng)
	case ShipyardTypeShipRibFrame:
		shydBuildShipRibFrame(&bs, norm.defDims.Width, norm.defDims.Depth, norm.defDims.Height, rng)
	case ShipyardTypeDrydockGate:
		shydBuildDrydockGate(&bs, norm.defDims.Width, norm.defDims.Depth, norm.defDims.Height, rng)
	case ShipyardTypeGantryWinch:
		shydBuildGantryWinch(&bs, norm.defDims.Width, norm.defDims.Depth, norm.defDims.Height, rng)
	case ShipyardTypeRopeWalk:
		shydBuildRopeWalk(&bs, norm.defDims.Width, norm.defDims.Depth, norm.defDims.Height, rng)
	case ShipyardTypePitchCauldron:
		shydBuildPitchCauldron(&bs, norm.defDims.Width, norm.defDims.Depth, norm.defDims.Height, rng)
	case ShipyardTypeSailLoftTable:
		shydBuildSailLoftTable(&bs, norm.defDims.Width, norm.defDims.Depth, norm.defDims.Height, rng)
	case ShipyardTypeShipyardBay:
		shydBuildShipyardBay(&bs, norm.defDims.Width, norm.defDims.Depth, norm.defDims.Height, rng)
	}

	sx := norm.width / norm.defDims.Width
	sy := norm.height / norm.defDims.Height
	sz := norm.depth / norm.defDims.Depth

	minY, _ := shydBoundsY(&bs)
	dy := 0.0
	if !math.IsInf(minY, 0) {
		dy = -minY * sy
	}
	for _, b := range shydAllBuilders(&bs) {
		b.ScaleShift(sx, sy, sz, dy)
	}

	pal := norm.palette
	type shydSlot struct {
		name    string
		builder *shydMeshBuilder
		mat     shydMatDef
	}
	slots := []shydSlot{
		{name: "seasoned_oak", builder: &bs.seasonedOak, mat: pal.seasonedOak},
		{name: "tarred_timber", builder: &bs.tarredTimber, mat: pal.tarredTimber},
		{name: "plank_scaffold", builder: &bs.plankScaffold, mat: pal.plankScaffold},
		{name: "riveted_iron", builder: &bs.rivetedIron, mat: pal.rivetedIron},
		{name: "brass_fittings", builder: &bs.brassFittings, mat: pal.brassFittings},
		{name: "copper_sheathing", builder: &bs.copperSheathing, mat: pal.copperSheathing},
		{name: "sail_canvas", builder: &bs.sailCanvas, mat: pal.sailCanvas},
		{name: "hemp_rope", builder: &bs.hempRope, mat: pal.hempRope},
		{name: "brick_masonry", builder: &bs.brickMasonry, mat: pal.brickMasonry},
		{name: "molten_pitch", builder: &bs.moltenPitch, mat: pal.moltenPitch},
		{name: "firebox_ember", builder: &bs.fireboxEmber, mat: pal.fireboxEmber},
		{name: "yard_lantern", builder: &bs.yardLantern, mat: pal.yardLantern},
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
			return nil, ShipyardReport{}, fmt.Errorf("scene: shipyard %s %s tangents: %w", norm.preset, sl.name, err)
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
		return nil, ShipyardReport{}, fmt.Errorf("scene: shipyard %q produced no geometry", norm.preset)
	}

	nodeName := "shipyard_" + strings.ReplaceAll(norm.preset, "-", "_")
	layerRoot := scene3d.NewNode("main")
	meshNode := scene3d.NewNode(nodeName)
	if err := layerRoot.AddChild(meshNode); err != nil {
		return nil, ShipyardReport{}, err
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

	report := ShipyardReport{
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

// BuildShipyardSceneDoc builds an NSGo Game v4 SceneDoc showcasing the generated drydock shipyard
// GLB asset under maritime sky and furnace/lantern lighting with hero camera framing.
func BuildShipyardSceneDoc(glbRelPath string, report ShipyardReport) *sceneformat.SceneDoc {
	pal, ok := shydResolvePalette(report.Style)
	if !ok {
		pal, _ = shydResolvePalette(DefaultShipyardStyle)
	}

	cx := 0.5 * (report.Bounds.Min[0] + report.Bounds.Max[0])
	cy := 0.5 * (report.Bounds.Min[1] + report.Bounds.Max[1])
	cz := 0.5 * (report.Bounds.Min[2] + report.Bounds.Max[2])

	spanX := max(0.5, report.Bounds.Max[0]-report.Bounds.Min[0])
	spanY := max(0.5, report.Bounds.Max[1]-report.Bounds.Min[1])
	spanZ := max(0.5, report.Bounds.Max[2]-report.Bounds.Min[2])
	radius := 0.5 * math.Sqrt(spanX*spanX+spanY*spanY+spanZ*spanZ)
	dist := max(2.2, radius*2.55)

	az := 0.58
	el := 0.30
	camX := cx + dist*math.Sin(az)*math.Cos(el)
	camY := max(0.65, cy+dist*math.Sin(el))
	camZ := cz + dist*math.Cos(az)*math.Cos(el)
	camPitch, camYaw := shydLookAtEuler(camX, camY, camZ, cx, cy, cz)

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

	modelID := "shipyard_" + strings.ReplaceAll(report.Type, "-", "_")

	objects := []sceneformat.ObjectDoc{
		{
			ID:   "hero_cam",
			Name: "Hero Camera",
			X:    shydRoundF32(camX),
			Y:    shydRoundF32(camY),
			PosZ: shydRoundF32(camZ),
			RotX: shydRoundF32(camPitch),
			RotY: shydRoundF32(camYaw),
			Camera: &sceneformat.Camera3DDoc{
				FOV:     &fov,
				Near:    &near,
				Far:     &far,
				Current: true,
			},
		},
		{
			ID:   "yard_sun",
			Name: "Drydock Sun Key",
			X:    shydRoundF32(cx - dist*0.68),
			Y:    shydRoundF32(cy + dist*1.10),
			PosZ: shydRoundF32(cz + dist*0.58),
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
			ID:   "harbor_rim",
			Name: "Harbor Mist Rim",
			X:    shydRoundF32(cx + dist*0.80),
			Y:    shydRoundF32(cy + dist*0.48),
			PosZ: shydRoundF32(cz - dist*0.80),
			RotX: -0.34,
			RotY: 2.32,
			Light: &sceneformat.LightDoc{
				Kind:      sceneformat.LightDirectional,
				Color:     pal.rimHex,
				Intensity: &rimInt,
			},
		},
		{
			ID:   "cauldron_glow",
			Name: "Pitch Furnace Accent",
			X:    shydRoundF32(cx - spanX*0.24),
			Y:    shydRoundF32(max(0.9, spanY*0.38)),
			PosZ: shydRoundF32(cz + spanZ*0.26),
			Light: &sceneformat.LightDoc{
				Kind:      sceneformat.LightPoint,
				Color:     pal.pointHex,
				Intensity: &pointInt,
				Range:     shydRoundF32(max(6.0, radius*3.0)),
			},
		},
		{
			ID:    modelID,
			Name:  "Shipyard " + report.Type,
			Model: glbRelPath,
		},
	}

	return &sceneformat.SceneDoc{
		Version: sceneformat.CurrentVersion,
		Name:    "Drydock Shipyard - " + report.Type,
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

// BuildShipyardSceneYAML builds, validates, and encodes the companion NSGo Game v4
// `.scene.yaml` for a generated drydock shipyard asset.
func BuildShipyardSceneYAML(glbRelPath string, report ShipyardReport) ([]byte, error) {
	doc := BuildShipyardSceneDoc(glbRelPath, report)
	if err := sceneformat.Validate(doc); err != nil {
		return nil, fmt.Errorf("scene: validate shipyard scene: %w", err)
	}
	raw, err := sceneformat.Encode(doc)
	if err != nil {
		return nil, fmt.Errorf("scene: encode shipyard scene: %w", err)
	}
	return raw, nil
}

func shydLookAtEuler(cx, cy, cz, tx, ty, tz float64) (pitch, yaw float64) {
	dx, dy, dz := tx-cx, ty-cy, tz-cz
	dist := math.Sqrt(dx*dx + dy*dy + dz*dz)
	if dist < 1e-9 {
		return 0, 0
	}
	ux, uy, uz := dx/dist, dy/dist, dz/dist
	pitch = math.Asin(shydClamp(uy, -1, 1))
	yaw = math.Atan2(-ux, -uz)
	return pitch, yaw
}

func shydRoundF32(v float64) float32 {
	r := math.Round(v*10000) / 10000
	if r == 0 {
		return 0
	}
	return float32(r)
}
