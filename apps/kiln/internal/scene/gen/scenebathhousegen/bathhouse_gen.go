package scenebathhousegen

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

// Supported procedural hot-spring onsen and traditional bathhouse presets for BuildBathhouse.
const (
	BathhouseTypeSteamingPool   = "steaming-pool"
	BathhouseTypeBambooFence    = "bamboo-fence"
	BathhouseTypeHinokiTub      = "hinoki-tub"
	BathhouseTypeWashStation    = "wash-station"
	BathhouseTypeLanternPost    = "lantern-post"
	BathhouseTypeStoneBasin     = "stone-basin"
	BathhouseTypeWaterfallRock  = "waterfall-rock"
	BathhouseTypeOnsenCourtyard = "onsen-courtyard"
)

// Supported architectural and atmospheric material styles for BuildBathhouse.
const (
	BathhouseStyleHinokiNatural   = "hinoki-natural"
	BathhouseStyleSnowOnsen       = "snow-onsen"
	BathhouseStyleRomanMarble     = "roman-marble"
	BathhouseStyleTwilightLantern = "twilight-lantern"
)

// Default parameters for procedural hot-spring onsen and bathhouse generation.
const (
	DefaultBathhouseType  = BathhouseTypeSteamingPool
	DefaultBathhouseStyle = BathhouseStyleHinokiNatural
	DefaultBathhouseSeed  = int64(1)
)

// BathhouseTypes returns all 8 supported hot-spring bathhouse preset names in canonical order.
func BathhouseTypes() []string {
	return []string{
		BathhouseTypeSteamingPool,
		BathhouseTypeBambooFence,
		BathhouseTypeHinokiTub,
		BathhouseTypeWashStation,
		BathhouseTypeLanternPost,
		BathhouseTypeStoneBasin,
		BathhouseTypeWaterfallRock,
		BathhouseTypeOnsenCourtyard,
	}
}

// BathhouseStyles returns all 4 supported hot-spring bathhouse style names in canonical order.
func BathhouseStyles() []string {
	return []string{
		BathhouseStyleHinokiNatural,
		BathhouseStyleSnowOnsen,
		BathhouseStyleRomanMarble,
		BathhouseStyleTwilightLantern,
	}
}

// BathhouseOptions configures procedural hot-spring onsen and traditional bathhouse prop generation.
// Generated assets rest flush on Y = 0 with front facing +Z, deterministic geometry, UVs,
// outward unit normals, tangents, and distinct PBR materials.
type BathhouseOptions struct {
	Type   string  `json:"type,omitempty"`
	Style  string  `json:"style,omitempty"`
	Width  float64 `json:"width,omitempty"`
	Depth  float64 `json:"depth,omitempty"`
	Height float64 `json:"height,omitempty"`
	Seed   int64   `json:"seed,omitempty"`
}

// BathhouseReport summarizes a generated procedural hot-spring onsen or bathhouse asset.
type BathhouseReport struct {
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

type bthsMatDef struct {
	color        math3d.Vec4
	roughness    float32
	metallic     float32
	emissive     math3d.Vec3
	transmission float32
	ior          float32
	alphaMode    render3d.AlphaMode
	doubleSided  bool
}

type bthsPalette struct {
	hinokiCypress  bthsMatDef
	cedarTimber    bthsMatDef
	volcanicBasalt bthsMatDef
	mossyStone     bthsMatDef
	mossCushion    bthsMatDef
	bambooCulm     bthsMatDef
	hempLashing    bthsMatDef
	copperBrass    bthsMatDef
	mineralWater   bthsMatDef
	waterFoam      bthsMatDef
	washiLantern   bthsMatDef
	riverPebble    bthsMatDef
	snowDrift      bthsMatDef
	hasSnow        bool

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
	exposure   float32
	fogDensity float32
}

type bthsDims struct {
	Width  float64 `json:"-" yaml:"-" xml:"-"`
	Depth  float64 `json:"-" yaml:"-" xml:"-"`
	Height float64 `json:"-" yaml:"-" xml:"-"`
}

type bthsResolvedOptions struct {
	preset  string
	style   string
	defDims bthsDims
	width   float64
	depth   float64
	height  float64
	seed    int64
	palette bthsPalette
}

func bthsDefaultDims(preset string) (bthsDims, bool) {
	switch preset {
	case BathhouseTypeSteamingPool:
		return bthsDims{Width: 4.20, Depth: 3.40, Height: 1.25}, true
	case BathhouseTypeBambooFence:
		return bthsDims{Width: 3.20, Depth: 0.36, Height: 1.95}, true
	case BathhouseTypeHinokiTub:
		return bthsDims{Width: 1.65, Depth: 1.10, Height: 0.85}, true
	case BathhouseTypeWashStation:
		return bthsDims{Width: 1.50, Depth: 1.25, Height: 1.35}, true
	case BathhouseTypeLanternPost:
		return bthsDims{Width: 0.68, Depth: 0.68, Height: 2.15}, true
	case BathhouseTypeStoneBasin:
		return bthsDims{Width: 1.35, Depth: 1.35, Height: 1.05}, true
	case BathhouseTypeWaterfallRock:
		return bthsDims{Width: 2.80, Depth: 2.20, Height: 2.55}, true
	case BathhouseTypeOnsenCourtyard:
		return bthsDims{Width: 9.60, Depth: 8.20, Height: 3.10}, true
	default:
		return bthsDims{}, false
	}
}

func bthsResolvePalette(style string) (bthsPalette, bool) {
	switch style {
	case BathhouseStyleHinokiNatural:
		return bthsPalette{
			hinokiCypress:  bthsMatDef{color: math3d.Vec4{X: 0.82, Y: 0.68, Z: 0.46, W: 1.0}, roughness: 0.56, metallic: 0.0},
			cedarTimber:    bthsMatDef{color: math3d.Vec4{X: 0.34, Y: 0.22, Z: 0.14, W: 1.0}, roughness: 0.66, metallic: 0.0},
			volcanicBasalt: bthsMatDef{color: math3d.Vec4{X: 0.20, Y: 0.21, Z: 0.22, W: 1.0}, roughness: 0.86, metallic: 0.03},
			mossyStone:     bthsMatDef{color: math3d.Vec4{X: 0.40, Y: 0.43, Z: 0.39, W: 1.0}, roughness: 0.82, metallic: 0.02},
			mossCushion:    bthsMatDef{color: math3d.Vec4{X: 0.21, Y: 0.39, Z: 0.18, W: 1.0}, roughness: 0.94, metallic: 0.0},
			bambooCulm:     bthsMatDef{color: math3d.Vec4{X: 0.46, Y: 0.56, Z: 0.27, W: 1.0}, roughness: 0.44, metallic: 0.0},
			hempLashing:    bthsMatDef{color: math3d.Vec4{X: 0.14, Y: 0.12, Z: 0.10, W: 1.0}, roughness: 0.92, metallic: 0.0},
			copperBrass:    bthsMatDef{color: math3d.Vec4{X: 0.82, Y: 0.54, Z: 0.26, W: 1.0}, roughness: 0.28, metallic: 0.88},
			mineralWater: bthsMatDef{
				color:        math3d.Vec4{X: 0.24, Y: 0.72, Z: 0.70, W: 0.72},
				roughness:    0.07,
				metallic:     0.02,
				transmission: 0.65,
				ior:          1.333,
				alphaMode:    render3d.AlphaBlend,
				doubleSided:  true,
			},
			waterFoam: bthsMatDef{
				color:       math3d.Vec4{X: 0.88, Y: 0.96, Z: 0.97, W: 0.76},
				roughness:   0.26,
				metallic:    0.0,
				alphaMode:   render3d.AlphaBlend,
				doubleSided: true,
			},
			washiLantern: bthsMatDef{
				color:     math3d.Vec4{X: 0.98, Y: 0.91, Z: 0.76, W: 1.0},
				roughness: 0.52,
				metallic:  0.0,
				emissive:  math3d.Vec3{X: 1.65, Y: 1.08, Z: 0.44},
			},
			riverPebble: bthsMatDef{color: math3d.Vec4{X: 0.25, Y: 0.27, Z: 0.28, W: 1.0}, roughness: 0.36, metallic: 0.04},
			snowDrift:   bthsMatDef{color: math3d.Vec4{X: 0.94, Y: 0.96, Z: 0.99, W: 1.0}, roughness: 0.72, metallic: 0.0},
			hasSnow:     false,

			skyZenith:  "#4c7ca8",
			skyHorizon: "#dce4de",
			skyGround:  "#485346",
			ambientHex: "#b6c8c6",
			fogHex:     "#d8e2df",
			keyHex:     "#fff1d8",
			rimHex:     "#b8e4e0",
			pointHex:   "#ffba66",
			ambInt:     0.46,
			iblInt:     0.54,
			keyInt:     2.20,
			rimInt:     0.65,
			pointInt:   1.45,
			exposure:   1.02,
			fogDensity: 0.016,
		}, true

	case BathhouseStyleSnowOnsen:
		return bthsPalette{
			hinokiCypress:  bthsMatDef{color: math3d.Vec4{X: 0.68, Y: 0.58, Z: 0.45, W: 1.0}, roughness: 0.62, metallic: 0.0},
			cedarTimber:    bthsMatDef{color: math3d.Vec4{X: 0.25, Y: 0.19, Z: 0.16, W: 1.0}, roughness: 0.70, metallic: 0.0},
			volcanicBasalt: bthsMatDef{color: math3d.Vec4{X: 0.14, Y: 0.16, Z: 0.19, W: 1.0}, roughness: 0.76, metallic: 0.05},
			mossyStone:     bthsMatDef{color: math3d.Vec4{X: 0.36, Y: 0.40, Z: 0.43, W: 1.0}, roughness: 0.78, metallic: 0.03},
			mossCushion:    bthsMatDef{color: math3d.Vec4{X: 0.26, Y: 0.38, Z: 0.30, W: 1.0}, roughness: 0.92, metallic: 0.0},
			bambooCulm:     bthsMatDef{color: math3d.Vec4{X: 0.40, Y: 0.49, Z: 0.34, W: 1.0}, roughness: 0.48, metallic: 0.0},
			hempLashing:    bthsMatDef{color: math3d.Vec4{X: 0.12, Y: 0.11, Z: 0.11, W: 1.0}, roughness: 0.90, metallic: 0.0},
			copperBrass:    bthsMatDef{color: math3d.Vec4{X: 0.76, Y: 0.48, Z: 0.24, W: 1.0}, roughness: 0.32, metallic: 0.85},
			mineralWater: bthsMatDef{
				color:        math3d.Vec4{X: 0.38, Y: 0.80, Z: 0.84, W: 0.76},
				roughness:    0.06,
				metallic:     0.02,
				transmission: 0.62,
				ior:          1.333,
				alphaMode:    render3d.AlphaBlend,
				doubleSided:  true,
			},
			waterFoam: bthsMatDef{
				color:       math3d.Vec4{X: 0.92, Y: 0.97, Z: 0.99, W: 0.80},
				roughness:   0.24,
				metallic:    0.0,
				alphaMode:   render3d.AlphaBlend,
				doubleSided: true,
			},
			washiLantern: bthsMatDef{
				color:     math3d.Vec4{X: 0.99, Y: 0.89, Z: 0.70, W: 1.0},
				roughness: 0.48,
				metallic:  0.0,
				emissive:  math3d.Vec3{X: 2.15, Y: 1.28, Z: 0.46},
			},
			riverPebble: bthsMatDef{color: math3d.Vec4{X: 0.20, Y: 0.23, Z: 0.27, W: 1.0}, roughness: 0.32, metallic: 0.05},
			snowDrift:   bthsMatDef{color: math3d.Vec4{X: 0.94, Y: 0.97, Z: 1.00, W: 1.0}, roughness: 0.74, metallic: 0.0},
			hasSnow:     true,

			skyZenith:  "#345074",
			skyHorizon: "#cedce8",
			skyGround:  "#748494",
			ambientHex: "#b8cde0",
			fogHex:     "#d8e5f0",
			keyHex:     "#e8f2ff",
			rimHex:     "#ffd8a8",
			pointHex:   "#ffae52",
			ambInt:     0.50,
			iblInt:     0.58,
			keyInt:     1.95,
			rimInt:     0.72,
			pointInt:   1.90,
			exposure:   1.04,
			fogDensity: 0.024,
		}, true

	case BathhouseStyleRomanMarble:
		return bthsPalette{
			hinokiCypress:  bthsMatDef{color: math3d.Vec4{X: 0.89, Y: 0.84, Z: 0.76, W: 1.0}, roughness: 0.36, metallic: 0.02},
			cedarTimber:    bthsMatDef{color: math3d.Vec4{X: 0.72, Y: 0.64, Z: 0.54, W: 1.0}, roughness: 0.48, metallic: 0.02},
			volcanicBasalt: bthsMatDef{color: math3d.Vec4{X: 0.78, Y: 0.75, Z: 0.70, W: 1.0}, roughness: 0.44, metallic: 0.02},
			mossyStone:     bthsMatDef{color: math3d.Vec4{X: 0.66, Y: 0.62, Z: 0.56, W: 1.0}, roughness: 0.58, metallic: 0.02},
			mossCushion:    bthsMatDef{color: math3d.Vec4{X: 0.30, Y: 0.45, Z: 0.25, W: 1.0}, roughness: 0.88, metallic: 0.0},
			bambooCulm:     bthsMatDef{color: math3d.Vec4{X: 0.80, Y: 0.72, Z: 0.58, W: 1.0}, roughness: 0.42, metallic: 0.0},
			hempLashing:    bthsMatDef{color: math3d.Vec4{X: 0.46, Y: 0.36, Z: 0.24, W: 1.0}, roughness: 0.82, metallic: 0.0},
			copperBrass:    bthsMatDef{color: math3d.Vec4{X: 0.86, Y: 0.68, Z: 0.30, W: 1.0}, roughness: 0.24, metallic: 0.92},
			mineralWater: bthsMatDef{
				color:        math3d.Vec4{X: 0.18, Y: 0.66, Z: 0.76, W: 0.68},
				roughness:    0.05,
				metallic:     0.02,
				transmission: 0.72,
				ior:          1.333,
				alphaMode:    render3d.AlphaBlend,
				doubleSided:  true,
			},
			waterFoam: bthsMatDef{
				color:       math3d.Vec4{X: 0.92, Y: 0.98, Z: 0.99, W: 0.74},
				roughness:   0.22,
				metallic:    0.0,
				alphaMode:   render3d.AlphaBlend,
				doubleSided: true,
			},
			washiLantern: bthsMatDef{
				color:     math3d.Vec4{X: 0.98, Y: 0.94, Z: 0.84, W: 1.0},
				roughness: 0.40,
				metallic:  0.0,
				emissive:  math3d.Vec3{X: 1.40, Y: 1.06, Z: 0.56},
			},
			riverPebble: bthsMatDef{color: math3d.Vec4{X: 0.54, Y: 0.51, Z: 0.46, W: 1.0}, roughness: 0.38, metallic: 0.02},
			snowDrift:   bthsMatDef{color: math3d.Vec4{X: 0.94, Y: 0.95, Z: 0.96, W: 1.0}, roughness: 0.68, metallic: 0.0},
			hasSnow:     false,

			skyZenith:  "#2f6eb5",
			skyHorizon: "#ebd9be",
			skyGround:  "#786c58",
			ambientHex: "#e0d6c4",
			fogHex:     "#e6decb",
			keyHex:     "#fff4dc",
			rimHex:     "#a6d4f2",
			pointHex:   "#ffd080",
			ambInt:     0.52,
			iblInt:     0.60,
			keyInt:     2.45,
			rimInt:     0.68,
			pointInt:   1.25,
			exposure:   1.00,
			fogDensity: 0.010,
		}, true

	case BathhouseStyleTwilightLantern:
		return bthsPalette{
			hinokiCypress:  bthsMatDef{color: math3d.Vec4{X: 0.56, Y: 0.40, Z: 0.25, W: 1.0}, roughness: 0.54, metallic: 0.0},
			cedarTimber:    bthsMatDef{color: math3d.Vec4{X: 0.20, Y: 0.13, Z: 0.10, W: 1.0}, roughness: 0.64, metallic: 0.0},
			volcanicBasalt: bthsMatDef{color: math3d.Vec4{X: 0.13, Y: 0.14, Z: 0.18, W: 1.0}, roughness: 0.80, metallic: 0.04},
			mossyStone:     bthsMatDef{color: math3d.Vec4{X: 0.26, Y: 0.30, Z: 0.32, W: 1.0}, roughness: 0.78, metallic: 0.02},
			mossCushion:    bthsMatDef{color: math3d.Vec4{X: 0.14, Y: 0.31, Z: 0.18, W: 1.0}, roughness: 0.94, metallic: 0.0},
			bambooCulm:     bthsMatDef{color: math3d.Vec4{X: 0.30, Y: 0.42, Z: 0.22, W: 1.0}, roughness: 0.46, metallic: 0.0},
			hempLashing:    bthsMatDef{color: math3d.Vec4{X: 0.10, Y: 0.09, Z: 0.08, W: 1.0}, roughness: 0.92, metallic: 0.0},
			copperBrass:    bthsMatDef{color: math3d.Vec4{X: 0.80, Y: 0.50, Z: 0.22, W: 1.0}, roughness: 0.26, metallic: 0.90},
			mineralWater: bthsMatDef{
				color:        math3d.Vec4{X: 0.16, Y: 0.56, Z: 0.62, W: 0.78},
				roughness:    0.06,
				metallic:     0.03,
				emissive:     math3d.Vec3{X: 0.04, Y: 0.14, Z: 0.16},
				transmission: 0.58,
				ior:          1.333,
				alphaMode:    render3d.AlphaBlend,
				doubleSided:  true,
			},
			waterFoam: bthsMatDef{
				color:       math3d.Vec4{X: 0.74, Y: 0.88, Z: 0.92, W: 0.72},
				roughness:   0.28,
				metallic:    0.0,
				alphaMode:   render3d.AlphaBlend,
				doubleSided: true,
			},
			washiLantern: bthsMatDef{
				color:     math3d.Vec4{X: 1.00, Y: 0.86, Z: 0.62, W: 1.0},
				roughness: 0.44,
				metallic:  0.0,
				emissive:  math3d.Vec3{X: 2.65, Y: 1.48, Z: 0.46},
			},
			riverPebble: bthsMatDef{color: math3d.Vec4{X: 0.16, Y: 0.18, Z: 0.22, W: 1.0}, roughness: 0.30, metallic: 0.05},
			snowDrift:   bthsMatDef{color: math3d.Vec4{X: 0.84, Y: 0.88, Z: 0.94, W: 1.0}, roughness: 0.72, metallic: 0.0},
			hasSnow:     false,

			skyZenith:  "#131c36",
			skyHorizon: "#43365a",
			skyGround:  "#1b1d28",
			ambientHex: "#5a6486",
			fogHex:     "#3a3650",
			keyHex:     "#9bb6eb",
			rimHex:     "#ffae66",
			pointHex:   "#ff9e42",
			ambInt:     0.28,
			iblInt:     0.34,
			keyInt:     1.05,
			rimInt:     0.85,
			pointInt:   2.45,
			exposure:   1.08,
			fogDensity: 0.022,
		}, true

	default:
		return bthsPalette{}, false
	}
}

func bthsIsPositiveFinite(v float64) bool {
	return !math.IsNaN(v) && !math.IsInf(v, 0) && v > 0
}

func bthsResolveOptions(opts BathhouseOptions) (bthsResolvedOptions, error) {
	preset := strings.ToLower(strings.TrimSpace(opts.Type))
	if preset == "" {
		preset = DefaultBathhouseType
	}
	defDims, ok := bthsDefaultDims(preset)
	if !ok {
		return bthsResolvedOptions{}, fmt.Errorf("scene: unknown bathhouse type %q (supported: %s)", opts.Type, strings.Join(BathhouseTypes(), ", "))
	}

	style := strings.ToLower(strings.TrimSpace(opts.Style))
	if style == "" {
		style = DefaultBathhouseStyle
	}
	pal, ok := bthsResolvePalette(style)
	if !ok {
		return bthsResolvedOptions{}, fmt.Errorf("scene: unknown bathhouse style %q (supported: %s)", opts.Style, strings.Join(BathhouseStyles(), ", "))
	}

	w := opts.Width
	if w == 0 {
		w = defDims.Width
	} else if !bthsIsPositiveFinite(w) {
		return bthsResolvedOptions{}, fmt.Errorf("scene: bathhouse width must be positive, got %v", opts.Width)
	}
	d := opts.Depth
	if d == 0 {
		d = defDims.Depth
	} else if !bthsIsPositiveFinite(d) {
		return bthsResolvedOptions{}, fmt.Errorf("scene: bathhouse depth must be positive, got %v", opts.Depth)
	}
	h := opts.Height
	if h == 0 {
		h = defDims.Height
	} else if !bthsIsPositiveFinite(h) {
		return bthsResolvedOptions{}, fmt.Errorf("scene: bathhouse height must be positive, got %v", opts.Height)
	}

	seed := opts.Seed
	if seed == 0 {
		seed = DefaultBathhouseSeed
	}

	return bthsResolvedOptions{
		preset:  preset,
		style:   style,
		defDims: defDims,
		width:   w,
		depth:   d,
		height:  h,
		seed:    seed,
		palette: pal,
	}, nil
}

// bthsRNG is a deterministic xorshift64* PRNG for bathhouse stone and prop variation.
type bthsRNG struct {
	state uint64
}

func bthsNewRNG(seed int64) *bthsRNG {
	s := uint64(seed) ^ 0x9e3779b97f4a7c15
	if s == 0 {
		s = 0x0a5e0b1a2c3d4e5f
	}
	return &bthsRNG{state: s}
}

func (r *bthsRNG) NextU64() uint64 {
	x := r.state
	x ^= x >> 12
	x ^= x << 25
	x ^= x >> 27
	r.state = x
	return x * 0x2545f4914f6cdd1d
}

func (r *bthsRNG) NextF() float64 {
	return float64(r.NextU64()>>11) / float64(uint64(1)<<53)
}

func (r *bthsRNG) RangeF(lo, hi float64) float64 {
	return lo + (hi-lo)*r.NextF()
}

// bthsMeshBuilder accumulates indexed triangle geometry with clean world-scale UVs and outward unit normals.
type bthsMeshBuilder struct {
	Pos []math3d.Vec3 `json:"-" yaml:"-" xml:"-"`
	Nrm []math3d.Vec3 `json:"-" yaml:"-" xml:"-"`
	Uv  []math3d.Vec2 `json:"-" yaml:"-" xml:"-"`
	Idx []uint32      `json:"-" yaml:"-" xml:"-"`
}

func bthsNormalize3(v [3]float64) [3]float64 {
	l := math.Sqrt(v[0]*v[0] + v[1]*v[1] + v[2]*v[2])
	if l < 1e-12 {
		return [3]float64{0, 1, 0}
	}
	return [3]float64{v[0] / l, v[1] / l, v[2] / l}
}

func bthsCross3(a, b [3]float64) [3]float64 {
	return [3]float64{
		a[1]*b[2] - a[2]*b[1],
		a[2]*b[0] - a[0]*b[2],
		a[0]*b[1] - a[1]*b[0],
	}
}

func bthsSub3(a, b [3]float64) [3]float64 {
	return [3]float64{a[0] - b[0], a[1] - b[1], a[2] - b[2]}
}

func bthsClamp(v, lo, hi float64) float64 {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

func bthsTriplanarUV(p, n [3]float64) math3d.Vec2 {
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

func (b *bthsMeshBuilder) AddVertex(p, n [3]float64, uv math3d.Vec2) uint32 {
	id := uint32(len(b.Pos))
	b.Pos = append(b.Pos, math3d.Vec3{X: float32(p[0]), Y: float32(p[1]), Z: float32(p[2])})
	b.Nrm = append(b.Nrm, math3d.Vec3{X: float32(n[0]), Y: float32(n[1]), Z: float32(n[2])})
	b.Uv = append(b.Uv, uv)
	return id
}

func (b *bthsMeshBuilder) AddTri(p0, p1, p2, n [3]float64) {
	nn := bthsNormalize3(n)
	i0 := b.AddVertex(p0, nn, bthsTriplanarUV(p0, nn))
	i1 := b.AddVertex(p1, nn, bthsTriplanarUV(p1, nn))
	i2 := b.AddVertex(p2, nn, bthsTriplanarUV(p2, nn))
	b.Idx = append(b.Idx, i0, i1, i2)
}

func (b *bthsMeshBuilder) AddQuad(p0, p1, p2, p3, n [3]float64) {
	nn := bthsNormalize3(n)
	i0 := b.AddVertex(p0, nn, bthsTriplanarUV(p0, nn))
	i1 := b.AddVertex(p1, nn, bthsTriplanarUV(p1, nn))
	i2 := b.AddVertex(p2, nn, bthsTriplanarUV(p2, nn))
	i3 := b.AddVertex(p3, nn, bthsTriplanarUV(p3, nn))
	b.Idx = append(b.Idx, i0, i1, i2, i0, i2, i3)
}

func (b *bthsMeshBuilder) AddBox(x0, x1, y0, y1, z0, z1 float64) {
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

func (b *bthsMeshBuilder) AddRotatedBoxY(cx, cz, sx, sz, y0, y1, yawRad float64) {
	if sx <= 1e-7 || sz <= 1e-7 || y1 <= y0+1e-7 {
		return
	}
	hx, hz := sx*0.5, sz*0.5
	c, s := math.Cos(yawRad), math.Sin(yawRad)
	xf := func(lx, ly, lz float64) [3]float64 {
		return [3]float64{cx + lx*c + lz*s, ly, cz - lx*s + lz*c}
	}
	nxf := func(nx, ny, nz float64) [3]float64 {
		return [3]float64{nx*c + nz*s, ny, -nx*s + nz*c}
	}
	b.AddQuad(xf(-hx, y1, hz), xf(hx, y1, hz), xf(hx, y1, -hz), xf(-hx, y1, -hz), [3]float64{0, 1, 0})
	b.AddQuad(xf(-hx, y0, -hz), xf(hx, y0, -hz), xf(hx, y0, hz), xf(-hx, y0, hz), [3]float64{0, -1, 0})
	b.AddQuad(xf(-hx, y0, hz), xf(hx, y0, hz), xf(hx, y1, hz), xf(-hx, y1, hz), nxf(0, 0, 1))
	b.AddQuad(xf(hx, y0, -hz), xf(-hx, y0, -hz), xf(-hx, y1, -hz), xf(hx, y1, -hz), nxf(0, 0, -1))
	b.AddQuad(xf(hx, y0, hz), xf(hx, y0, -hz), xf(hx, y1, -hz), xf(hx, y1, hz), nxf(1, 0, 0))
	b.AddQuad(xf(-hx, y0, -hz), xf(-hx, y0, hz), xf(-hx, y1, hz), xf(-hx, y1, -hz), nxf(-1, 0, 0))
}

func (b *bthsMeshBuilder) AddTaperedBox(cx, cz, y0, y1, sx0, sz0, sx1, sz1 float64) {
	if y1 <= y0+1e-7 || (sx0 <= 1e-7 && sx1 <= 1e-7) || (sz0 <= 1e-7 && sz1 <= 1e-7) {
		return
	}
	hx0, hz0 := sx0*0.5, sz0*0.5
	hx1, hz1 := sx1*0.5, sz1*0.5

	b00 := [3]float64{cx - hx0, y0, cz - hz0}
	b10 := [3]float64{cx + hx0, y0, cz - hz0}
	b11 := [3]float64{cx + hx0, y0, cz + hz0}
	b01 := [3]float64{cx - hx0, y0, cz + hz0}

	t00 := [3]float64{cx - hx1, y1, cz - hz1}
	t10 := [3]float64{cx + hx1, y1, cz - hz1}
	t11 := [3]float64{cx + hx1, y1, cz + hz1}
	t01 := [3]float64{cx - hx1, y1, cz + hz1}

	b.AddQuad(t01, t11, t10, t00, [3]float64{0, 1, 0})
	b.AddQuad(b00, b10, b11, b01, [3]float64{0, -1, 0})
	b.AddQuad(b01, b11, t11, t01, bthsCross3(bthsSub3(b11, b01), bthsSub3(t01, b01)))
	b.AddQuad(b10, b00, t00, t10, bthsCross3(bthsSub3(b00, b10), bthsSub3(t10, b10)))
	b.AddQuad(b11, b10, t10, t11, bthsCross3(bthsSub3(b10, b11), bthsSub3(t11, b11)))
	b.AddQuad(b00, b01, t01, t00, bthsCross3(bthsSub3(b01, b00), bthsSub3(t00, b00)))
}

func (b *bthsMeshBuilder) AddCylinderY(cx, cz, y0, y1, rBot, rTop float64, segs int) {
	if y1 <= y0+1e-7 || (rBot <= 1e-7 && rTop <= 1e-7) || segs < 3 {
		return
	}
	dy := y1 - y0
	dr := rBot - rTop
	for i := 0; i < segs; i++ {
		a0 := 2 * math.Pi * float64(i) / float64(segs)
		a1 := 2 * math.Pi * float64(i+1) / float64(segs)
		c0, s0 := math.Cos(a0), math.Sin(a0)
		c1, s1 := math.Cos(a1), math.Sin(a1)
		u0 := float32(float64(i) / float64(segs))
		u1 := float32(float64(i+1) / float64(segs))

		pB0 := [3]float64{cx + rBot*c0, y0, cz + rBot*s0}
		pB1 := [3]float64{cx + rBot*c1, y0, cz + rBot*s1}
		pT0 := [3]float64{cx + rTop*c0, y1, cz + rTop*s0}
		pT1 := [3]float64{cx + rTop*c1, y1, cz + rTop*s1}

		n0 := bthsNormalize3([3]float64{c0 * dy, dr, s0 * dy})
		n1 := bthsNormalize3([3]float64{c1 * dy, dr, s1 * dy})

		i0 := b.AddVertex(pB0, n0, math3d.Vec2{X: u0, Y: 0})
		i1 := b.AddVertex(pB1, n1, math3d.Vec2{X: u1, Y: 0})
		i2 := b.AddVertex(pT1, n1, math3d.Vec2{X: u1, Y: float32(dy)})
		i3 := b.AddVertex(pT0, n0, math3d.Vec2{X: u0, Y: float32(dy)})
		b.Idx = append(b.Idx, i0, i2, i1, i0, i3, i2)

		if rTop > 1e-7 {
			b.AddTri([3]float64{cx, y1, cz}, pT1, pT0, [3]float64{0, 1, 0})
		}
		if rBot > 1e-7 {
			b.AddTri([3]float64{cx, y0, cz}, pB0, pB1, [3]float64{0, -1, 0})
		}
	}
}

func (b *bthsMeshBuilder) AddHollowRingY(cx, cz, y0, y1, rOut, rIn float64, segs int) {
	if y1 <= y0+1e-7 || rOut <= rIn+1e-6 || rIn <= 1e-6 || segs < 6 {
		return
	}
	for i := 0; i < segs; i++ {
		a0 := 2 * math.Pi * float64(i) / float64(segs)
		a1 := 2 * math.Pi * float64(i+1) / float64(segs)
		c0, s0 := math.Cos(a0), math.Sin(a0)
		c1, s1 := math.Cos(a1), math.Sin(a1)

		oB0 := [3]float64{cx + rOut*c0, y0, cz + rOut*s0}
		oB1 := [3]float64{cx + rOut*c1, y0, cz + rOut*s1}
		oT0 := [3]float64{cx + rOut*c0, y1, cz + rOut*s0}
		oT1 := [3]float64{cx + rOut*c1, y1, cz + rOut*s1}

		iB0 := [3]float64{cx + rIn*c0, y0, cz + rIn*s0}
		iB1 := [3]float64{cx + rIn*c1, y0, cz + rIn*s1}
		iT0 := [3]float64{cx + rIn*c0, y1, cz + rIn*s0}
		iT1 := [3]float64{cx + rIn*c1, y1, cz + rIn*s1}

		// Outer wall (outward)
		nOut := bthsNormalize3([3]float64{c0 + c1, 0, s0 + s1})
		b.AddQuad(oB0, oT0, oT1, oB1, nOut)
		// Inner wall (inward toward axis)
		nIn := bthsNormalize3([3]float64{-(c0 + c1), 0, -(s0 + s1)})
		b.AddQuad(iB1, iT1, iT0, iB0, nIn)
		// Top rim
		b.AddQuad(oT0, iT0, iT1, oT1, [3]float64{0, 1, 0})
		// Bottom rim
		b.AddQuad(oB1, iB1, iB0, oB0, [3]float64{0, -1, 0})
	}
}

func (b *bthsMeshBuilder) AddTubeBetween(p0, p1 [3]float64, r0, r1 float64, segs int) {
	dir := bthsSub3(p1, p0)
	length := math.Sqrt(dir[0]*dir[0] + dir[1]*dir[1] + dir[2]*dir[2])
	if length < 1e-6 || (r0 <= 1e-7 && r1 <= 1e-7) || segs < 3 {
		return
	}
	w := [3]float64{dir[0] / length, dir[1] / length, dir[2] / length}
	ref := [3]float64{0, 1, 0}
	if math.Abs(w[1]) > 0.92 {
		ref = [3]float64{1, 0, 0}
	}
	u := bthsNormalize3(bthsCross3(ref, w))
	v := bthsNormalize3(bthsCross3(w, u))

	ringPt := func(c [3]float64, r, a float64) [3]float64 {
		ca, sa := math.Cos(a), math.Sin(a)
		return [3]float64{
			c[0] + r*(u[0]*ca+v[0]*sa),
			c[1] + r*(u[1]*ca+v[1]*sa),
			c[2] + r*(u[2]*ca+v[2]*sa),
		}
	}
	ringNrm := func(a float64) [3]float64 {
		ca, sa := math.Cos(a), math.Sin(a)
		return bthsNormalize3([3]float64{
			u[0]*ca + v[0]*sa,
			u[1]*ca + v[1]*sa,
			u[2]*ca + v[2]*sa,
		})
	}

	for i := 0; i < segs; i++ {
		a0 := 2 * math.Pi * float64(i) / float64(segs)
		a1 := 2 * math.Pi * float64(i+1) / float64(segs)
		q00 := ringPt(p0, r0, a0)
		q01 := ringPt(p0, r0, a1)
		q10 := ringPt(p1, r1, a0)
		q11 := ringPt(p1, r1, a1)

		nMid := bthsNormalize3([3]float64{
			ringNrm(a0)[0] + ringNrm(a1)[0],
			ringNrm(a0)[1] + ringNrm(a1)[1],
			ringNrm(a0)[2] + ringNrm(a1)[2],
		})
		b.AddQuad(q00, q01, q11, q10, nMid)
		if r0 > 1e-7 {
			b.AddTri(p0, q01, q00, [3]float64{-w[0], -w[1], -w[2]})
		}
		if r1 > 1e-7 {
			b.AddTri(p1, q10, q11, w)
		}
	}
}

// addBoulder emits a sculpted organic rock/boulder ellipsoid deformed by deterministic harmonic lobes.
func (b *bthsMeshBuilder) AddBoulder(cx, cy, cz, rx, ry, rz float64, rings, segs int, phase float64, flatBottom bool) {
	if rx <= 1e-6 || ry <= 1e-6 || rz <= 1e-6 || rings < 3 || segs < 5 {
		return
	}
	pt := func(r, s int) [3]float64 {
		theta := math.Pi * float64(r) / float64(rings)
		phi := 2 * math.Pi * float64(s) / float64(segs)
		st, ct := math.Sin(theta), math.Cos(theta)
		cp, sp := math.Cos(phi), math.Sin(phi)
		dx, dy, dz := st*cp, ct, st*sp
		// Deterministic multi-frequency rock lumpiness
		n := 1.0 +
			0.14*math.Sin(3.0*phi+phase)*st +
			0.10*math.Cos(2.0*theta-2.0*phi+phase*1.7)*st +
			0.07*math.Sin(5.0*phi+3.0*theta+phase*0.6)*st
		px := cx + rx*dx*n
		py := cy + ry*dy*n
		pz := cz + rz*dz*n
		if flatBottom && py < cy-ry*0.72 {
			py = cy - ry*0.72
		}
		return [3]float64{px, py, pz}
	}

	for r := 0; r < rings; r++ {
		for s := 0; s < segs; s++ {
			p00 := pt(r, s)
			p01 := pt(r, s+1)
			p10 := pt(r+1, s)
			p11 := pt(r+1, s+1)
			if r > 0 {
				n := bthsCross3(bthsSub3(p10, p00), bthsSub3(p01, p00))
				b.AddTri(p00, p10, p01, n)
			}
			if r < rings-1 {
				n := bthsCross3(bthsSub3(p10, p01), bthsSub3(p11, p01))
				b.AddTri(p01, p10, p11, n)
			}
		}
	}
}

// addEllipsoidDisk emits a smooth flattened disc/pebble/water-surface mesh.
func (b *bthsMeshBuilder) addEllipsoidWater(cx, y, cz, rx, rz float64, rings, segs int, rippleAmp, phase float64) {
	if rx <= 1e-6 || rz <= 1e-6 || rings < 2 || segs < 8 {
		return
	}
	pt := func(r, s int) [3]float64 {
		frac := float64(r) / float64(rings)
		phi := 2 * math.Pi * float64(s) / float64(segs)
		x := cx + rx*frac*math.Cos(phi)
		z := cz + rz*frac*math.Sin(phi)
		rip := rippleAmp * math.Sin(frac*10.0+phase) * (1.0 - frac*0.5)
		return [3]float64{x, y + rip, z}
	}
	for r := 0; r < rings; r++ {
		for s := 0; s < segs; s++ {
			p00 := pt(r, s)
			p01 := pt(r, s+1)
			p10 := pt(r+1, s)
			p11 := pt(r+1, s+1)
			if r == 0 {
				b.AddTri(p00, p11, p10, [3]float64{0, 1, 0})
			} else {
				n1 := bthsCross3(bthsSub3(p01, p00), bthsSub3(p10, p00))
				n2 := bthsCross3(bthsSub3(p11, p01), bthsSub3(p10, p01))
				b.AddTri(p00, p01, p10, n1)
				b.AddTri(p01, p11, p10, n2)
			}
		}
	}
}

// addWaterfallRibbon emits a curved falling water sheet from top (yTop, zTop) arching outward to bottom (yBot, zBot).
func (b *bthsMeshBuilder) addWaterfallRibbon(cx, width, yTop, zTop, yBot, zBot, archOut float64, rows, cols int, phase float64) {
	if width <= 1e-6 || yTop <= yBot+1e-6 || rows < 2 || cols < 2 {
		return
	}
	pt := func(r, c int) [3]float64 {
		t := float64(r) / float64(rows) // 0 = top, 1 = bottom
		u := float64(c)/float64(cols) - 0.5
		// Parabolic waterfall arc
		y := yTop + (yBot-yTop)*t*t*0.65 + (yBot-yTop)*t*0.35
		z := zTop + (zBot-zTop)*math.Sqrt(t) + archOut*math.Sin(t*math.Pi)*0.35
		// Slight spreading at bottom + wave undulation
		spread := 1.0 + 0.18*t
		x := cx + u*width*spread
		wave := 0.015 * math.Sin(u*14.0+t*9.0+phase)
		return [3]float64{x, y, z + wave}
	}
	for r := 0; r < rows; r++ {
		for c := 0; c < cols; c++ {
			p00 := pt(r, c)
			p01 := pt(r, c+1)
			p10 := pt(r+1, c)
			p11 := pt(r+1, c+1)
			n1 := bthsCross3(bthsSub3(p10, p00), bthsSub3(p01, p00))
			n2 := bthsCross3(bthsSub3(p10, p01), bthsSub3(p11, p01))
			b.AddTri(p00, p10, p01, n1)
			b.AddTri(p01, p10, p11, n2)
		}
	}
}

func (b *bthsMeshBuilder) InternalAppendTransformed(src *bthsMeshBuilder, dx, dy, dz, yawRad float64) {
	if len(src.Pos) == 0 {
		return
	}
	c, s := float32(math.Cos(yawRad)), float32(math.Sin(yawRad))
	base := uint32(len(b.Pos))
	for i := range src.Pos {
		p := src.Pos[i]
		rx := p.X*c + p.Z*s + float32(dx)
		ry := p.Y + float32(dy)
		rz := -p.X*s + p.Z*c + float32(dz)
		b.Pos = append(b.Pos, math3d.Vec3{X: rx, Y: ry, Z: rz})

		n := src.Nrm[i]
		nx := float64(n.X*c + n.Z*s)
		ny := float64(n.Y)
		nz := float64(-n.X*s + n.Z*c)
		nn := bthsNormalize3([3]float64{nx, ny, nz})
		b.Nrm = append(b.Nrm, math3d.Vec3{X: float32(nn[0]), Y: float32(nn[1]), Z: float32(nn[2])})
		b.Uv = append(b.Uv, src.Uv[i])
	}
	for _, idx := range src.Idx {
		b.Idx = append(b.Idx, base+idx)
	}
}

func (b *bthsMeshBuilder) ScaleShift(sx, sy, sz, dy float64) {
	if len(b.Pos) == 0 {
		return
	}
	invSx, invSy, invSz := 1.0/sx, 1.0/sy, 1.0/sz
	for i := range b.Pos {
		p := b.Pos[i]
		b.Pos[i] = math3d.Vec3{
			X: float32(float64(p.X) * sx),
			Y: float32(float64(p.Y)*sy + dy),
			Z: float32(float64(p.Z) * sz),
		}
		n := b.Nrm[i]
		nn := bthsNormalize3([3]float64{
			float64(n.X) * invSx,
			float64(n.Y) * invSy,
			float64(n.Z) * invSz,
		})
		b.Nrm[i] = math3d.Vec3{X: float32(nn[0]), Y: float32(nn[1]), Z: float32(nn[2])}
	}
}

type bthsBuilderSet struct {
	hinokiCypress  bthsMeshBuilder
	cedarTimber    bthsMeshBuilder
	volcanicBasalt bthsMeshBuilder
	mossyStone     bthsMeshBuilder
	mossCushion    bthsMeshBuilder
	bambooCulm     bthsMeshBuilder
	hempLashing    bthsMeshBuilder
	copperBrass    bthsMeshBuilder
	mineralWater   bthsMeshBuilder
	waterFoam      bthsMeshBuilder
	washiLantern   bthsMeshBuilder
	riverPebble    bthsMeshBuilder
	snowDrift      bthsMeshBuilder
}

func bthsAllBuilders(bs *bthsBuilderSet) []*bthsMeshBuilder {
	return []*bthsMeshBuilder{
		&bs.hinokiCypress,
		&bs.cedarTimber,
		&bs.volcanicBasalt,
		&bs.mossyStone,
		&bs.mossCushion,
		&bs.bambooCulm,
		&bs.hempLashing,
		&bs.copperBrass,
		&bs.mineralWater,
		&bs.waterFoam,
		&bs.washiLantern,
		&bs.riverPebble,
		&bs.snowDrift,
	}
}

func bthsMergeSub(dst, src *bthsBuilderSet, dx, dy, dz, yawRad float64) {
	da := bthsAllBuilders(dst)
	sa := bthsAllBuilders(src)
	for i := range da {
		da[i].InternalAppendTransformed(sa[i], dx, dy, dz, yawRad)
	}
}

func bthsBoundsY(bs *bthsBuilderSet) (minY, maxY float64) {
	minY, maxY = math.Inf(1), math.Inf(-1)
	for _, b := range bthsAllBuilders(bs) {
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

// ---------------------------------------------------------------------------
// Preset 1: steaming-pool
// Natural boulder-rimmed volcanic hot-spring pool with translucent turquoise
// mineral water, timber duckboard edge, stone entry steps, and bamboo inflow.
// ---------------------------------------------------------------------------
func bthsBuildSteamingPool(bs *bthsBuilderSet, w, d, h float64, hasSnow bool, rng *bthsRNG) {
	poolRx := w * 0.42
	poolRz := d * 0.36
	basinH := h * 0.44
	waterY := basinH * 0.84
	poolCZ := -d * 0.06

	// Recessed volcanic basalt pool floor slab & submerged rim wall.
	bs.volcanicBasalt.AddCylinderY(0, poolCZ, 0, basinH*0.18, poolRx*1.04, poolRx*1.02, 24)
	bs.mossyStone.AddHollowRingY(0, poolCZ, basinH*0.14, basinH*0.92, poolRx*1.02, poolRx*0.86, 24)

	// Sculpted volcanic boulder ring around the perimeter (leaving front entry gap for steps).
	const boulderCount = 18
	for i := 0; i < boulderCount; i++ {
		ang := 2 * math.Pi * float64(i) / float64(boulderCount)
		// Leave a clear entry gap at front (+Z, ang near pi/2)
		if math.Abs(ang-math.Pi*0.5) < 0.34 {
			continue
		}
		bx := poolRx * 0.96 * math.Cos(ang)
		bz := poolCZ + poolRz*0.98*math.Sin(ang)
		// Larger boulders toward the back (-Z)
		backBoost := 1.0 + 0.48*math.Max(0, -math.Sin(ang))
		rx := rng.RangeF(0.32, 0.50) * (w / 4.20) * backBoost
		ry := rng.RangeF(0.28, 0.46) * (h / 1.25) * backBoost
		rz := rng.RangeF(0.28, 0.46) * (d / 3.40) * backBoost
		cy := ry * 0.68
		phase := rng.RangeF(0, 6.28)
		if i%3 == 0 {
			bs.mossyStone.AddBoulder(bx, cy, bz, rx, ry, rz, 5, 8, phase, true)
		} else {
			bs.volcanicBasalt.AddBoulder(bx, cy, bz, rx, ry, rz, 5, 8, phase, true)
		}
		// Moss cushion on top of alternating boulders
		if i%2 == 0 {
			bs.mossCushion.AddBoulder(bx, cy+ry*0.74, bz, rx*0.58, ry*0.20, rz*0.56, 4, 7, phase+1.1, false)
		}
		if hasSnow && i%2 == 1 {
			bs.snowDrift.AddBoulder(bx, cy+ry*0.78, bz, rx*0.64, ry*0.22, rz*0.60, 4, 7, phase+2.2, false)
		}
	}

	// Translucent turquoise mineral water surface with subtle ripples.
	bs.mineralWater.addEllipsoidWater(0, waterY, poolCZ, poolRx*0.92, poolRz*0.92, 6, 24, 0.012, rng.RangeF(0, 6.28))

	// Submerged river pebbles visible under the translucent water.
	for i := 0; i < 16; i++ {
		ang := rng.RangeF(0, 2*math.Pi)
		rad := rng.RangeF(0.10, 0.72)
		px := poolRx * rad * math.Cos(ang)
		pz := poolCZ + poolRz*rad*math.Sin(ang)
		pr := rng.RangeF(0.07, 0.14)
		bs.riverPebble.AddBoulder(px, basinH*0.20, pz, pr*1.2, pr*0.45, pr, 3, 6, rng.RangeF(0, 6.28), true)
	}

	// Two carved stone entry steps descending into the front (+Z) of the pool.
	stepW := w * 0.24
	stepZ0 := poolCZ + poolRz*0.56
	bs.mossyStone.AddBox(-stepW*0.5, stepW*0.5, 0, basinH*0.52, stepZ0, stepZ0+0.34)
	bs.mossyStone.AddBox(-stepW*0.55, stepW*0.55, 0, basinH*0.86, stepZ0+0.32, stepZ0+0.68)

	// Hinoki timber duckboard walkway along the front edge (+Z).
	deckZ0 := poolCZ + poolRz*1.04
	deckZ1 := d * 0.49
	deckW := w * 0.86
	railH := 0.055
	slatH := 0.036
	// Cedar sleeper rails underneath
	for _, rx := range []float64{-deckW * 0.42, 0, deckW * 0.42} {
		bs.cedarTimber.AddBox(rx-0.045, rx+0.045, 0, railH, deckZ0+0.04, deckZ1-0.04)
	}
	// Hinoki duckboard slats
	slatCount := 7
	deckSpan := deckZ1 - deckZ0
	slatD := (deckSpan / float64(slatCount)) * 0.78
	for i := 0; i < slatCount; i++ {
		z0 := deckZ0 + (float64(i)+0.11)*(deckSpan/float64(slatCount))
		bs.hinokiCypress.AddBox(-deckW*0.5, deckW*0.5, railH, railH+slatH, z0, z0+slatD)
	}

	// Bamboo thermal water-inflow pipe (kakehi) at the rear boulder ledge pouring into pool.
	pipeX := w * 0.14
	pipeBackZ := poolCZ - poolRz*1.05
	pipeTipZ := poolCZ - poolRz*0.58
	pipeTopY := h * 0.72
	pipeTipY := waterY + 0.26
	// Vertical bamboo support stand
	bs.bambooCulm.AddCylinderY(pipeX, pipeBackZ+0.12, 0, pipeTopY+0.06, 0.055, 0.052, 10)
	// Angled bamboo spout
	bs.bambooCulm.AddTubeBetween([3]float64{pipeX, pipeTopY, pipeBackZ}, [3]float64{pipeX, pipeTipY, pipeTipZ}, 0.048, 0.044, 10)
	// Hemp lashing collar
	bs.hempLashing.AddCylinderY(pipeX, pipeBackZ+0.12, pipeTopY-0.07, pipeTopY+0.05, 0.068, 0.068, 10)
	// Pouring water stream + splash foam ring
	bs.mineralWater.AddTubeBetween([3]float64{pipeX, pipeTipY - 0.01, pipeTipZ}, [3]float64{pipeX, waterY, pipeTipZ + 0.14}, 0.024, 0.036, 8)
	bs.waterFoam.addEllipsoidWater(pipeX, waterY+0.012, pipeTipZ+0.14, 0.18, 0.16, 3, 12, 0.006, 0.4)
}

// ---------------------------------------------------------------------------
// Preset 2: bamboo-fence
// Woven bamboo privacy screen wall with horizontal lashed rails, hemp knots,
// cedar posts on stone footings, and a rain-cap coping beam.
// ---------------------------------------------------------------------------
func bthsBuildBambooFence(bs *bthsBuilderSet, w, d, h float64, hasSnow bool, rng *bthsRNG) {
	hw := w * 0.5
	postR := 0.058
	footH := 0.10
	capH := 0.085
	postTopY := h - capH

	// Three cedar posts (left, center, right) resting on stone footing blocks.
	postXs := []float64{-hw + postR + 0.04, 0, hw - postR - 0.04}
	for _, px := range postXs {
		bs.mossyStone.AddBox(px-0.11, px+0.11, 0, footH, -0.11, 0.11)
		bs.cedarTimber.AddBox(px-postR, px+postR, footH, postTopY, -postR, postR)
	}

	// Vertical bamboo culms filling the fence span with raised internode rings.
	culmSpan := (hw - postR - 0.06) * 2
	culmCount := max(24, int(math.Round(culmSpan/0.068)))
	culmStep := culmSpan / float64(culmCount)
	culmR := culmStep * 0.47
	for i := 0; i < culmCount; i++ {
		cx := -culmSpan*0.5 + (float64(i)+0.5)*culmStep
		// Skip where center post sits
		if math.Abs(cx) < postR*1.05 {
			continue
		}
		jitterZ := rng.RangeF(-0.005, 0.005)
		bs.bambooCulm.AddCylinderY(cx, jitterZ, footH*0.65, postTopY, culmR, culmR*0.97, 8)
		// Subtle internode bamboo joint rings
		for n := 1; n <= 4; n++ {
			ny := footH + float64(n)*(postTopY-footH)/5.0 + rng.RangeF(-0.03, 0.03)
			bs.bambooCulm.AddCylinderY(cx, jitterZ, ny-0.010, ny+0.010, culmR*1.12, culmR*1.12, 8)
		}
	}

	// Horizontal split-bamboo rails front & back (3 tiers).
	railYs := []float64{h * 0.22, h * 0.52, h * 0.82}
	railZ := culmR + 0.026
	for _, ry := range railYs {
		bs.bambooCulm.AddTubeBetween([3]float64{-hw + 0.02, ry, railZ}, [3]float64{hw - 0.02, ry, railZ}, 0.030, 0.030, 8)
		bs.bambooCulm.AddTubeBetween([3]float64{-hw + 0.02, ry, -railZ}, [3]float64{hw - 0.02, ry, -railZ}, 0.030, 0.030, 8)

		// Dark hemp cross-lashing knots (shuro-nawa) at posts and mid-panels.
		knotXs := []float64{-hw + postR + 0.04, -hw * 0.50, 0, hw * 0.50, hw - postR - 0.04}
		for _, kx := range knotXs {
			bs.hempLashing.AddBox(kx-0.038, kx+0.038, ry-0.042, ry+0.042, -railZ-0.022, railZ+0.022)
		}
	}

	// Cedar rain-cap coping beam on top with subtle overhanging eaves.
	capD := max(d*0.88, 0.24)
	bs.cedarTimber.AddTaperedBox(0, 0, postTopY, h, w+0.08, capD, w+0.04, capD*0.55)
	// Decorative copper end caps on the coping beam
	bs.copperBrass.AddBox(-hw-0.045, -hw-0.015, postTopY, h-0.01, -capD*0.44, capD*0.44)
	bs.copperBrass.AddBox(hw+0.015, hw+0.045, postTopY, h-0.01, -capD*0.44, capD*0.44)

	if hasSnow {
		bs.snowDrift.AddBox(-hw-0.01, hw+0.01, h-0.005, h+0.055, -capD*0.26, capD*0.26)
	}
}

// ---------------------------------------------------------------------------
// Preset 3: hinoki-tub
// Traditional rectangular Japanese cypress soaking tub with mortised plank walls,
// copper reinforcement bands, submerged bench, slatted headrest, and brass spout.
// ---------------------------------------------------------------------------
func bthsBuildHinokiTub(bs *bthsBuilderSet, w, d, h float64, _ bool, _ *bthsRNG) {
	hw, hd := w*0.5, d*0.5
	footH := 0.06
	wallT := 0.075
	tubH := h * 0.86
	rimH := 0.055
	floorTop := footH + 0.065

	// Twin cedar runner feet raising tub slightly off floor for drainage.
	for _, zf := range []float64{-hd * 0.62, hd * 0.62} {
		bs.cedarTimber.AddBox(-hw*0.92, hw*0.92, 0, footH, zf-0.055, zf+0.055)
	}

	// Solid hinoki floor slab.
	bs.hinokiCypress.AddBox(-hw+0.02, hw-0.02, footH, floorTop, -hd+0.02, hd-0.02)

	// Four mortised hinoki plank walls with projecting corner dado joints.
	over := 0.035
	bs.hinokiCypress.AddBox(-hw-over, hw+over, floorTop, tubH, -hd, -hd+wallT) // back wall
	bs.hinokiCypress.AddBox(-hw-over, hw+over, floorTop, tubH, hd-wallT, hd)   // front wall
	bs.hinokiCypress.AddBox(-hw, -hw+wallT, floorTop, tubH, -hd-over, hd+over) // left wall
	bs.hinokiCypress.AddBox(hw-wallT, hw, floorTop, tubH, -hd-over, hd+over)   // right wall

	// Thick beveled hinoki coping rim around top of tub.
	rimOver := 0.025
	bs.hinokiCypress.AddBox(-hw-rimOver, hw+rimOver, tubH, tubH+rimH, -hd-rimOver, -hd+wallT+0.02)
	bs.hinokiCypress.AddBox(-hw-rimOver, hw+rimOver, tubH, tubH+rimH, hd-wallT-0.02, hd+rimOver)
	bs.hinokiCypress.AddBox(-hw-rimOver, -hw+wallT+0.02, tubH, tubH+rimH, -hd+wallT, hd-wallT)
	bs.hinokiCypress.AddBox(hw-wallT-0.02, hw+rimOver, tubH, tubH+rimH, -hd+wallT, hd-wallT)

	// Twin horizontal copper/brass tension hoops & corner brackets wrapping the exterior.
	for _, by := range []float64{floorTop + (tubH-floorTop)*0.24, floorTop + (tubH-floorTop)*0.72} {
		bh := 0.028
		bt := 0.010
		bs.copperBrass.AddBox(-hw-bt, hw+bt, by, by+bh, hd, hd+bt)
		bs.copperBrass.AddBox(-hw-bt, hw+bt, by, by+bh, -hd-bt, -hd)
		bs.copperBrass.AddBox(-hw-bt, -hw, by, by+bh, -hd-bt, hd+bt)
		bs.copperBrass.AddBox(hw, hw+bt, by, by+bh, -hd-bt, hd+bt)
	}

	// Interior submerged hinoki bench seat along the left (-X) side.
	benchW := w * 0.24
	benchY := floorTop + (tubH-floorTop)*0.34
	bs.hinokiCypress.AddBox(-hw+wallT, -hw+wallT+benchW, benchY-0.04, benchY, -hd+wallT+0.02, hd-wallT-0.02)
	bs.cedarTimber.AddBox(-hw+wallT+benchW-0.05, -hw+wallT+benchW, floorTop, benchY-0.04, -hd+wallT+0.06, -hd+wallT+0.12)
	bs.cedarTimber.AddBox(-hw+wallT+benchW-0.05, -hw+wallT+benchW, floorTop, benchY-0.04, hd-wallT-0.12, hd-wallT-0.06)

	// Slatted wooden headrest / bath tray resting across the right (+X) rim.
	trayX0 := hw - 0.34
	trayX1 := hw - 0.04
	trayY := tubH + rimH
	for _, sz := range []float64{-hd * 0.72, hd * 0.72} {
		bs.cedarTimber.AddBox(trayX0, trayX1, trayY, trayY+0.022, sz-0.03, sz+0.03)
	}
	for i := 0; i < 4; i++ {
		sx := trayX0 + 0.02 + float64(i)*0.072
		bs.hinokiCypress.AddBox(sx, sx+0.052, trayY+0.022, trayY+0.044, -hd-0.03, hd+0.03)
	}

	// Brass overflow spout & valve handle mounted on the back-left rim, plus brass drain plug.
	spoutX := -hw * 0.35
	spoutZ := -hd + wallT*0.5
	bs.copperBrass.AddCylinderY(spoutX, spoutZ, tubH+rimH, tubH+rimH+0.14, 0.028, 0.024, 10)
	bs.copperBrass.AddTubeBetween([3]float64{spoutX, tubH + rimH + 0.12, spoutZ}, [3]float64{spoutX, tubH + rimH + 0.07, spoutZ + 0.16}, 0.022, 0.018, 10)
	bs.copperBrass.AddCylinderY(spoutX+0.08, spoutZ, tubH+rimH, tubH+rimH+0.05, 0.032, 0.032, 8)
	// Brass bottom drain ring
	bs.copperBrass.AddCylinderY(hw*0.20, 0, floorTop, floorTop+0.012, 0.048, 0.048, 12)

	// Warm translucent mineral water fill inside the tub.
	waterY := tubH - 0.09
	bs.mineralWater.AddQuad(
		[3]float64{-hw + wallT, waterY, hd - wallT},
		[3]float64{hw - wallT, waterY, hd - wallT},
		[3]float64{hw - wallT, waterY, -hd + wallT},
		[3]float64{-hw + wallT, waterY, -hd + wallT},
		[3]float64{0, 1, 0},
	)
	// Thin water trickle from brass spout
	bs.mineralWater.AddTubeBetween([3]float64{spoutX, tubH + rimH + 0.06, spoutZ + 0.15}, [3]float64{spoutX, waterY, spoutZ + 0.17}, 0.010, 0.014, 8)
}

// ---------------------------------------------------------------------------
// Preset 4: wash-station
// Traditional bathhouse washing bay: low hinoki bathing stool, coopered wooden
// bucket with copper hoops, recessed stone drain grate, and wall faucet.
// ---------------------------------------------------------------------------
func bthsBuildWashStation(bs *bthsBuilderSet, w, d, h float64, _ bool, _ *bthsRNG) {
	hw, hd := w*0.5, d*0.5
	plinthH := 0.08
	wallD := 0.16

	// Stone floor plinth with recessed drainage channel along the back.
	bs.mossyStone.AddBox(-hw, hw, 0, plinthH, -hd+0.26, hd)
	bs.volcanicBasalt.AddBox(-hw, hw, 0, plinthH*0.55, -hd, -hd+0.26)

	// Slotted stone/basalt drain grate set flush into the drainage channel.
	grateX0, grateX1 := -hw*0.62, hw*0.62
	grateZ0, grateZ1 := -hd+wallD+0.02, -hd+0.25
	bs.volcanicBasalt.AddBox(grateX0, grateX1, plinthH*0.55, plinthH, grateZ0, grateZ0+0.02)
	bs.volcanicBasalt.AddBox(grateX0, grateX1, plinthH*0.55, plinthH, grateZ1-0.02, grateZ1)
	barCount := 9
	for i := 0; i < barCount; i++ {
		bx := grateX0 + (float64(i)+0.5)*(grateX1-grateX0)/float64(barCount)
		bs.volcanicBasalt.AddBox(bx-0.018, bx+0.018, plinthH*0.60, plinthH-0.004, grateZ0+0.02, grateZ1-0.02)
	}

	// Low stone & cedar wainscot backing wall at -Z.
	bs.mossyStone.AddBox(-hw, hw, 0, h*0.44, -hd, -hd+wallD)
	bs.cedarTimber.AddBox(-hw, hw, h*0.44, h, -hd, -hd+wallD*0.92)
	bs.hinokiCypress.AddBox(-hw-0.02, hw+0.02, h-0.05, h+0.01, -hd-0.02, -hd+wallD+0.02)

	// Hinoki soap/amenity shelf mounted on the wall.
	shelfY := h * 0.66
	bs.hinokiCypress.AddBox(-hw*0.52, hw*0.52, shelfY, shelfY+0.036, -hd+wallD*0.90, -hd+wallD+0.18)
	// Soap bar & small ceramic bottle on shelf
	bs.washiLantern.AddBox(-hw*0.30, -hw*0.18, shelfY+0.036, shelfY+0.072, -hd+wallD+0.03, -hd+wallD+0.12)
	bs.mossyStone.AddCylinderY(hw*0.22, -hd+wallD+0.08, shelfY+0.036, shelfY+0.19, 0.036, 0.024, 10)

	// Wall-mounted copper/brass faucet + twin hot/cold mixer knobs.
	faucetY := h * 0.42
	faucetZ := -hd + wallD
	bs.copperBrass.AddBox(-0.14, 0.14, faucetY-0.04, faucetY+0.04, faucetZ-0.01, faucetZ+0.03)
	bs.copperBrass.AddTubeBetween([3]float64{0, faucetY, faucetZ + 0.02}, [3]float64{0, faucetY - 0.02, faucetZ + 0.22}, 0.020, 0.018, 10)
	bs.copperBrass.AddTubeBetween([3]float64{0, faucetY - 0.02, faucetZ + 0.22}, [3]float64{0, faucetY - 0.08, faucetZ + 0.22}, 0.018, 0.016, 10)
	// Hot & cold mixer knobs
	for _, kx := range []float64{-0.10, 0.10} {
		bs.copperBrass.AddTubeBetween([3]float64{kx, faucetY, faucetZ + 0.02}, [3]float64{kx, faucetY, faucetZ + 0.09}, 0.016, 0.026, 8)
	}

	// Low hinoki bathing stool (furo-isu) positioned front-left.
	stoolX := -w * 0.16
	stoolZ := d * 0.16
	stoolW := 0.38
	stoolD := 0.26
	stoolH := 0.28
	// Twin flared plank legs
	bs.hinokiCypress.AddBox(stoolX-stoolW*0.44, stoolX-stoolW*0.34, plinthH, plinthH+stoolH-0.036, stoolZ-stoolD*0.46, stoolZ+stoolD*0.46)
	bs.hinokiCypress.AddBox(stoolX+stoolW*0.34, stoolX+stoolW*0.44, plinthH, plinthH+stoolH-0.036, stoolZ-stoolD*0.46, stoolZ+stoolD*0.46)
	// Cross brace stretcher
	bs.cedarTimber.AddBox(stoolX-stoolW*0.34, stoolX+stoolW*0.34, plinthH+stoolH*0.36, plinthH+stoolH*0.48, stoolZ-0.03, stoolZ+0.03)
	// Slatted contoured seat top (3 slats)
	for i := 0; i < 3; i++ {
		sz0 := stoolZ - stoolD*0.5 + float64(i)*(stoolD/3.0) + 0.006
		sz1 := sz0 + (stoolD / 3.0) - 0.012
		bs.hinokiCypress.AddBox(stoolX-stoolW*0.5, stoolX+stoolW*0.5, plinthH+stoolH-0.036, plinthH+stoolH, sz0, sz1)
	}

	// Coopered hinoki bucket (oke) with twin hammered copper hoops positioned front-right.
	buckX := w * 0.22
	buckZ := d * 0.10
	buckR := 0.145
	buckH := 0.165
	bs.hinokiCypress.AddCylinderY(buckX, buckZ, plinthH, plinthH+0.024, buckR*0.88, buckR*0.90, 16)
	bs.hinokiCypress.AddHollowRingY(buckX, buckZ, plinthH+0.018, plinthH+buckH, buckR, buckR-0.018, 16)
	// Twin copper hoops
	bs.copperBrass.AddHollowRingY(buckX, buckZ, plinthH+0.034, plinthH+0.052, buckR+0.006, buckR-0.002, 16)
	bs.copperBrass.AddHollowRingY(buckX, buckZ, plinthH+buckH-0.044, plinthH+buckH-0.026, buckR+0.006, buckR-0.002, 16)
	// Translucent water inside the bucket
	bs.mineralWater.addEllipsoidWater(buckX, plinthH+buckH-0.032, buckZ, buckR-0.019, buckR-0.019, 3, 14, 0.003, 0.8)
}

// ---------------------------------------------------------------------------
// Preset 5: lantern-post
// Carved cedar garden post with warm glowing washi-paper box lantern,
// timber lattice bars, stone plinth, and flared shingled cap roof.
// ---------------------------------------------------------------------------
func bthsBuildLanternPost(bs *bthsBuilderSet, w, d, h float64, hasSnow bool, _ *bthsRNG) {
	baseW := min(w, d) * 0.62
	plinthH := h * 0.11
	postW := baseW * 0.34
	postTop := h * 0.62
	boxH := h * 0.23
	boxW := min(w, d) * 0.56
	roofY0 := postTop + boxH
	roofH := h - roofY0

	// Stepped granite/mossy stone plinth base.
	bs.mossyStone.AddTaperedBox(0, 0, 0, plinthH*0.65, baseW*1.12, baseW*1.12, baseW*0.96, baseW*0.96)
	bs.volcanicBasalt.AddTaperedBox(0, 0, plinthH*0.65, plinthH, baseW*0.86, baseW*0.86, baseW*0.72, baseW*0.72)

	// Carved chamfered cedar post with decorative base & capital collars.
	bs.cedarTimber.AddBox(-postW*0.5, postW*0.5, plinthH, postTop, -postW*0.5, postW*0.5)
	bs.copperBrass.AddBox(-postW*0.56, postW*0.56, plinthH, plinthH+0.045, -postW*0.56, postW*0.56)

	// Flared bracket arms supporting the lantern platform.
	platY := postTop - 0.03
	bs.cedarTimber.AddTaperedBox(0, 0, platY-0.09, platY, postW*1.15, postW*1.15, boxW*1.16, boxW*1.16)
	bs.hinokiCypress.AddBox(-boxW*0.60, boxW*0.60, platY, postTop, -boxW*0.60, boxW*0.60)

	// Glowing washi-paper lantern core (emissive).
	coreW := boxW * 0.78
	bs.washiLantern.AddBox(-coreW*0.5, coreW*0.5, postTop+0.015, roofY0-0.015, -coreW*0.5, coreW*0.5)

	// Cedar corner mullions and horizontal shoji lattice muntins around the washi core.
	mull := 0.026
	hb := boxW * 0.46
	for _, sx := range []float64{-hb, hb} {
		for _, sz := range []float64{-hb, hb} {
			bs.cedarTimber.AddBox(sx-mull, sx+mull, postTop, roofY0, sz-mull, sz+mull)
		}
	}
	// Horizontal and vertical kumiko lattice bars on all 4 faces
	midY := postTop + boxH*0.5
	bs.cedarTimber.AddBox(-hb, hb, midY-0.012, midY+0.012, hb-0.014, hb+0.014)
	bs.cedarTimber.AddBox(-hb, hb, midY-0.012, midY+0.012, -hb-0.014, -hb+0.014)
	bs.cedarTimber.AddBox(hb-0.014, hb+0.014, midY-0.012, midY+0.012, -hb, hb)
	bs.cedarTimber.AddBox(-hb-0.014, -hb+0.014, midY-0.012, midY+0.012, -hb, hb)
	// Vertical center muntins
	bs.cedarTimber.AddBox(-0.011, 0.011, postTop, roofY0, hb-0.012, hb+0.012)
	bs.cedarTimber.AddBox(-0.011, 0.011, postTop, roofY0, -hb-0.012, -hb+0.012)
	bs.cedarTimber.AddBox(hb-0.012, hb+0.012, postTop, roofY0, -0.011, 0.011)
	bs.cedarTimber.AddBox(-hb-0.012, -hb+0.012, postTop, roofY0, -0.011, 0.011)

	// Flared multi-tiered shingled hipped cap roof + copper finial.
	roofW := min(w, d) * 0.98
	bs.cedarTimber.AddTaperedBox(0, 0, roofY0, roofY0+roofH*0.26, roofW, roofW, roofW*0.74, roofW*0.74)
	bs.hinokiCypress.AddTaperedBox(0, 0, roofY0+roofH*0.26, roofY0+roofH*0.58, roofW*0.76, roofW*0.76, roofW*0.42, roofW*0.42)
	bs.cedarTimber.AddTaperedBox(0, 0, roofY0+roofH*0.58, roofY0+roofH*0.82, roofW*0.44, roofW*0.44, roofW*0.14, roofW*0.14)
	// Copper lotus finial (hoshu)
	bs.copperBrass.AddCylinderY(0, 0, roofY0+roofH*0.80, h, 0.048, 0.012, 10)

	if hasSnow {
		bs.snowDrift.AddTaperedBox(0, 0, roofY0+roofH*0.24, roofY0+roofH*0.64, roofW*0.84, roofW*0.84, roofW*0.36, roofW*0.36)
	}
}

// ---------------------------------------------------------------------------
// Preset 6: stone-basin
// Carved mossy granite Tsukubai water basin with bamboo water spout, bamboo
// ladle resting across support poles, stepping stones, and river pebble bed.
// ---------------------------------------------------------------------------
func bthsBuildStoneBasin(bs *bthsBuilderSet, w, d, h float64, hasSnow bool, rng *bthsRNG) {
	bedR := min(w, d) * 0.46
	bedH := 0.075

	// Shallow river-pebble drainage bed (umi) with basalt stone rim.
	bs.volcanicBasalt.AddCylinderY(0, 0, 0, bedH*0.75, bedR, bedR*0.98, 20)
	for i := 0; i < 24; i++ {
		ang := rng.RangeF(0, 2*math.Pi)
		rad := rng.RangeF(0.18, 0.88) * bedR
		pr := rng.RangeF(0.045, 0.085)
		bs.riverPebble.AddBoulder(rad*math.Cos(ang), bedH*0.72, rad*math.Sin(ang), pr*1.2, pr*0.45, pr, 3, 6, rng.RangeF(0, 6.28), true)
	}

	// Three traditional surrounding stones (mae-ishi front step, teoke-ishi bucket stone, teshoku-ishi lantern stone).
	bs.volcanicBasalt.AddBoulder(0, 0.09, bedR*0.82, 0.24, 0.10, 0.18, 4, 8, 0.5, true)
	bs.mossyStone.AddBoulder(-bedR*0.72, 0.14, bedR*0.25, 0.20, 0.16, 0.18, 4, 8, 1.8, true)
	bs.mossyStone.AddBoulder(bedR*0.72, 0.16, -bedR*0.18, 0.22, 0.19, 0.19, 4, 8, 3.1, true)

	// Carved mossy granite Tsukubai basin at center.
	basinR := min(w, d) * 0.22
	basinH := h * 0.48
	// Solid lower granite body
	bs.mossyStone.AddCylinderY(0, 0, bedH*0.5, basinH*0.62, basinR*0.86, basinR*1.04, 16)
	// Hollowed upper basin rim
	bs.mossyStone.AddHollowRingY(0, 0, basinH*0.56, basinH, basinR*1.04, basinR*0.68, 16)
	// Moss patches hugging the granite shoulders
	bs.mossCushion.AddBoulder(-basinR*0.82, basinH*0.72, -basinR*0.35, 0.11, 0.05, 0.10, 3, 6, 0.9, false)
	bs.mossCushion.AddBoulder(basinR*0.76, basinH*0.68, -basinR*0.45, 0.10, 0.045, 0.09, 3, 6, 2.3, false)

	// Translucent water filling the stone basin.
	waterY := basinH - 0.045
	bs.mineralWater.addEllipsoidWater(0, waterY, 0, basinR*0.69, basinR*0.69, 4, 16, 0.005, 0.2)

	// Vertical bamboo water pipe (kakehi) at the rear (-Z) pouring into the basin.
	pipeZ := -basinR*1.35 - 0.06
	pipeH := h * 0.96
	bs.bambooCulm.AddCylinderY(0, pipeZ, bedH*0.5, pipeH, 0.042, 0.038, 10)
	bs.bambooCulm.AddTubeBetween([3]float64{0, pipeH * 0.84, pipeZ}, [3]float64{0, pipeH * 0.72, -basinR * 0.15}, 0.028, 0.024, 10)
	bs.hempLashing.AddCylinderY(0, pipeZ, pipeH*0.79, pipeH*0.88, 0.052, 0.052, 10)
	// Falling water stream into basin
	bs.mineralWater.AddTubeBetween([3]float64{0, pipeH * 0.71, -basinR * 0.14}, [3]float64{0, waterY, -basinR * 0.10}, 0.011, 0.015, 8)
	bs.waterFoam.addEllipsoidWater(0, waterY+0.008, -basinR*0.10, 0.065, 0.065, 3, 10, 0.003, 0.6)

	// Pair of parallel bamboo rest poles across the basin rim + bamboo ladle (hishaku).
	restY := basinH + 0.016
	bs.bambooCulm.AddTubeBetween([3]float64{-basinR * 1.15, restY, basinR * 0.18}, [3]float64{basinR * 1.15, restY, basinR * 0.18}, 0.014, 0.014, 8)
	bs.bambooCulm.AddTubeBetween([3]float64{-basinR * 1.15, restY, basinR * 0.36}, [3]float64{basinR * 1.15, restY, basinR * 0.36}, 0.014, 0.014, 8)
	// Bamboo ladle cup + long slender handle resting on the poles
	cupX := -basinR * 0.28
	cupZ := basinR * 0.27
	bs.bambooCulm.AddHollowRingY(cupX, cupZ, restY+0.010, restY+0.088, 0.044, 0.036, 12)
	bs.bambooCulm.AddCylinderY(cupX, cupZ, restY+0.010, restY+0.022, 0.043, 0.043, 12)
	bs.bambooCulm.AddTubeBetween([3]float64{cupX + 0.038, restY + 0.048, cupZ}, [3]float64{basinR * 1.32, restY + 0.042, cupZ + 0.02}, 0.009, 0.008, 8)

	if hasSnow {
		bs.snowDrift.AddBoulder(bedR*0.72, 0.31, -bedR*0.18, 0.15, 0.055, 0.13, 3, 6, 1.5, false)
	}
}

// ---------------------------------------------------------------------------
// Preset 7: waterfall-rock
// Tiered mossy volcanic cliff rockery with cascading translucent water ribbons
// and foam crests spilling into a boulder-rimmed catch pool.
// ---------------------------------------------------------------------------
func bthsBuildWaterfallRock(bs *bthsBuilderSet, w, d, h float64, hasSnow bool, rng *bthsRNG) {
	hw, hd := w*0.5, d*0.5
	poolY := 0.22
	midLedgeY := h * 0.50
	topLedgeY := h * 0.86

	// Shallow catch pool base in front (+Z).
	poolRx := w * 0.42
	poolRz := d * 0.30
	poolCZ := hd * 0.34
	bs.volcanicBasalt.AddCylinderY(0, poolCZ, 0, poolY*0.42, poolRx*1.06, poolRx*1.02, 20)
	bs.mineralWater.addEllipsoidWater(0, poolY, poolCZ, poolRx*0.92, poolRz*0.90, 5, 20, 0.012, rng.RangeF(0, 6.28))

	// Front & side catch-pool rim boulders.
	for i := 0; i < 10; i++ {
		ang := -0.15 + math.Pi*1.15*float64(i)/9.0 // front semicircle
		bx := poolRx * 0.96 * math.Cos(ang)
		bz := poolCZ + poolRz*0.94*math.Sin(ang)
		rx := rng.RangeF(0.20, 0.34)
		ry := rng.RangeF(0.16, 0.28)
		rz := rng.RangeF(0.18, 0.30)
		bs.volcanicBasalt.AddBoulder(bx, ry*0.68, bz, rx, ry, rz, 4, 8, rng.RangeF(0, 6.28), true)
		if hasSnow && i%2 == 0 {
			bs.snowDrift.AddBoulder(bx, ry*1.38, bz, rx*0.62, ry*0.24, rz*0.58, 3, 6, rng.RangeF(0, 6.28), false)
		}
	}

	// Tier 1 (lower cliff mass & flanking buttresses at rear).
	cliffZ := -hd * 0.28
	bs.volcanicBasalt.AddBoulder(0, h*0.30, cliffZ, hw*0.72, h*0.36, hd*0.48, 6, 10, 0.4, true)
	bs.mossyStone.AddBoulder(-hw*0.56, h*0.28, cliffZ+0.18, hw*0.38, h*0.32, hd*0.38, 5, 8, 1.7, true)
	bs.mossyStone.AddBoulder(hw*0.54, h*0.26, cliffZ+0.20, hw*0.36, h*0.30, hd*0.36, 5, 8, 2.9, true)

	// Tier 2 (middle overhanging ledge & mossy boulders).
	bs.mossyStone.AddBoulder(0, midLedgeY-0.10, cliffZ+0.08, hw*0.54, h*0.18, hd*0.34, 5, 9, 1.1, false)
	bs.volcanicBasalt.AddBoulder(-hw*0.48, midLedgeY+0.04, cliffZ-0.02, hw*0.32, h*0.24, hd*0.30, 5, 8, 2.2, false)
	bs.volcanicBasalt.AddBoulder(hw*0.46, midLedgeY+0.02, cliffZ-0.04, hw*0.30, h*0.22, hd*0.28, 5, 8, 3.6, false)

	// Tier 3 (upper peak boulders & spillway channel).
	bs.volcanicBasalt.AddBoulder(-hw*0.28, topLedgeY-0.14, cliffZ-0.12, hw*0.36, h*0.22, hd*0.28, 5, 9, 0.8, false)
	bs.volcanicBasalt.AddBoulder(hw*0.26, topLedgeY-0.16, cliffZ-0.14, hw*0.34, h*0.20, hd*0.26, 5, 9, 4.1, false)
	bs.mossyStone.AddBoulder(0, topLedgeY-0.24, cliffZ-0.08, hw*0.30, h*0.12, hd*0.24, 4, 8, 2.6, false)

	// Moss cushions on rock ledges.
	mossSpots := [][4]float64{
		{-hw * 0.50, midLedgeY + 0.24, cliffZ + 0.04, 0.26},
		{hw * 0.46, midLedgeY + 0.21, cliffZ + 0.02, 0.24},
		{-hw * 0.28, topLedgeY + 0.05, cliffZ - 0.10, 0.24},
		{hw * 0.26, topLedgeY + 0.01, cliffZ - 0.12, 0.22},
		{-hw * 0.56, h*0.28 + h*0.26, cliffZ + 0.22, 0.22},
	}
	for i, ms := range mossSpots {
		bs.mossCushion.AddBoulder(ms[0], ms[1], ms[2], ms[3], ms[3]*0.32, ms[3]*0.85, 4, 7, float64(i)*1.3, false)
		if hasSnow {
			bs.snowDrift.AddBoulder(ms[0], ms[1]+ms[3]*0.26, ms[2], ms[3]*0.92, ms[3]*0.26, ms[3]*0.78, 3, 6, float64(i)*1.7, false)
		}
	}

	// Cascading translucent water ribbons (upper fall -> mid ledge -> catch pool).
	ribbonW1 := w * 0.22
	ribbonW2 := w * 0.30
	bs.mineralWater.addWaterfallRibbon(-0.04, ribbonW1, topLedgeY-0.14, cliffZ+0.08, midLedgeY+0.04, cliffZ+0.34, 0.16, 10, 8, 0.5)
	bs.mineralWater.addWaterfallRibbon(0.02, ribbonW2, midLedgeY+0.06, cliffZ+0.32, poolY-0.01, poolCZ-poolRz*0.32, 0.24, 12, 10, 1.8)
	// Secondary side trickle ribbon
	bs.mineralWater.addWaterfallRibbon(hw*0.24, ribbonW1*0.52, midLedgeY-0.02, cliffZ+0.26, poolY-0.01, poolCZ-poolRz*0.20, 0.18, 10, 6, 3.1)

	// Foam & mist cushions at waterfall impact zones.
	bs.waterFoam.addEllipsoidWater(-0.04, midLedgeY+0.05, cliffZ+0.34, ribbonW1*0.68, 0.18, 3, 12, 0.012, 0.3)
	bs.waterFoam.addEllipsoidWater(0.02, poolY+0.016, poolCZ-poolRz*0.28, ribbonW2*0.78, 0.28, 4, 16, 0.016, 1.4)
	bs.waterFoam.addEllipsoidWater(hw*0.24, poolY+0.014, poolCZ-poolRz*0.18, ribbonW1*0.42, 0.16, 3, 10, 0.010, 2.5)
}

// ---------------------------------------------------------------------------
// Preset 8: onsen-courtyard
// Complete curated outdoor hot-spring courtyard vignette combining steaming pool,
// waterfall rockery, L-shaped bamboo fence, hinoki soaking tub, wash station,
// stone basin, and glowing lantern posts on a flagstone & pebble ground deck.
// ---------------------------------------------------------------------------
func bthsBuildOnsenCourtyard(bs *bthsBuilderSet, w, d, h float64, hasSnow bool, rng *bthsRNG) {
	hw, hd := w*0.5, d*0.5
	deckH := 0.10

	// Ground flagstone & river-pebble courtyard terrace.
	bs.volcanicBasalt.AddBox(-hw, hw, 0, deckH*0.55, -hd, hd)
	// Hinoki wooden veranda deck on the right (+X) side for the hinoki tub & wash station.
	verandaX0 := w * 0.12
	bs.cedarTimber.AddBox(verandaX0, hw-0.14, deckH*0.55, deckH*1.35, -hd*0.62, hd*0.68)
	plankCount := 14
	vSpan := hd * 1.28
	for i := 0; i < plankCount; i++ {
		pz0 := -hd*0.60 + float64(i)*(vSpan/float64(plankCount))
		pz1 := pz0 + (vSpan/float64(plankCount))*0.84
		bs.hinokiCypress.AddBox(verandaX0+0.04, hw-0.18, deckH*1.35, deckH*1.75, pz0, pz1)
	}

	// Flagstone stepping path from front entrance (+Z) to pool & veranda.
	stepCoords := [][2]float64{
		{0.0, hd * 0.84},
		{-0.20, hd * 0.64},
		{0.22, hd * 0.48},
		{0.62, hd * 0.34},
		{0.92, hd * 0.16},
	}
	for i, sc := range stepCoords {
		bs.mossyStone.AddBoulder(sc[0], deckH*0.62, sc[1], 0.34, 0.06, 0.26, 3, 8, float64(i)*1.4, true)
	}

	placeSub := func(dx, dy, dz, yaw float64, fn func(sub *bthsBuilderSet)) {
		var sub bthsBuilderSet
		fn(&sub)
		bthsMergeSub(bs, &sub, dx, dy, dz, yaw)
	}

	// 1. Steaming volcanic hot-spring pool (center-left).
	placeSub(-w*0.16, deckH*0.50, d*0.04, 0, func(sub *bthsBuilderSet) {
		bthsBuildSteamingPool(sub, 4.10, 3.30, 1.20, hasSnow, rng)
	})

	// 2. Tiered waterfall rockery feeding the back of the steaming pool.
	placeSub(-w*0.18, deckH*0.50, -d*0.27, 0, func(sub *bthsBuilderSet) {
		bthsBuildWaterfallRock(sub, 2.75, 2.05, min(2.65, h*0.86), hasSnow, rng)
	})

	// 3. L-shaped woven bamboo privacy fence framing the rear (-Z) and left (-X) perimeter.
	fenceH := min(1.98, h*0.65)
	placeSub(-w*0.26, deckH*0.55, -hd+0.24, 0, func(sub *bthsBuilderSet) {
		bthsBuildBambooFence(sub, 3.40, 0.34, fenceH, hasSnow, rng)
	})
	placeSub(w*0.24, deckH*0.55, -hd+0.24, 0, func(sub *bthsBuilderSet) {
		bthsBuildBambooFence(sub, 3.40, 0.34, fenceH, hasSnow, rng)
	})
	placeSub(-hw+0.24, deckH*0.55, -d*0.18, math.Pi*0.5, func(sub *bthsBuilderSet) {
		bthsBuildBambooFence(sub, 3.40, 0.34, fenceH, hasSnow, rng)
	})
	placeSub(-hw+0.24, deckH*0.55, d*0.24, math.Pi*0.5, func(sub *bthsBuilderSet) {
		bthsBuildBambooFence(sub, 3.20, 0.34, fenceH, hasSnow, rng)
	})

	// 4. Traditional hinoki soaking tub on the right veranda deck.
	placeSub(w*0.31, deckH*1.75, d*0.16, -math.Pi*0.5, func(sub *bthsBuilderSet) {
		bthsBuildHinokiTub(sub, 1.65, 1.08, 0.85, hasSnow, rng)
	})

	// 5. Traditional wash station on the rear-right veranda.
	placeSub(w*0.30, deckH*1.75, -d*0.22, 0, func(sub *bthsBuilderSet) {
		bthsBuildWashStation(sub, 1.50, 1.20, 1.32, hasSnow, rng)
	})

	// 6. Carved stone Tsukubai water basin near front-left entrance.
	placeSub(-w*0.32, deckH*0.55, hd*0.68, 0.25, func(sub *bthsBuilderSet) {
		bthsBuildStoneBasin(sub, 1.25, 1.25, 0.98, hasSnow, rng)
	})

	// 7. Pair of glowing cedar garden lantern posts illuminating the pool & veranda entry.
	placeSub(w*0.04, deckH*0.55, -d*0.26, 0, func(sub *bthsBuilderSet) {
		bthsBuildLanternPost(sub, 0.64, 0.64, 2.05, hasSnow, rng)
	})
	placeSub(w*0.38, deckH*0.55, hd*0.72, -0.35, func(sub *bthsBuilderSet) {
		bthsBuildLanternPost(sub, 0.64, 0.64, 2.05, hasSnow, rng)
	})
}

// BuildBathhouse generates a procedural hot-spring onsen or traditional bathhouse prop
// or courtyard vignette aligned flush to Y = 0 with deterministic geometry, UVs, outward
// unit normals, tangents, and rich multi-material PBR slots.
func BuildBathhouse(opts BathhouseOptions) (*scenemodel.Built, BathhouseReport, error) {
	norm, err := bthsResolveOptions(opts)
	if err != nil {
		return nil, BathhouseReport{}, err
	}

	rng := bthsNewRNG(norm.seed)
	var bs bthsBuilderSet
	hasSnow := norm.palette.hasSnow

	switch norm.preset {
	case BathhouseTypeSteamingPool:
		bthsBuildSteamingPool(&bs, norm.defDims.Width, norm.defDims.Depth, norm.defDims.Height, hasSnow, rng)
	case BathhouseTypeBambooFence:
		bthsBuildBambooFence(&bs, norm.defDims.Width, norm.defDims.Depth, norm.defDims.Height, hasSnow, rng)
	case BathhouseTypeHinokiTub:
		bthsBuildHinokiTub(&bs, norm.defDims.Width, norm.defDims.Depth, norm.defDims.Height, hasSnow, rng)
	case BathhouseTypeWashStation:
		bthsBuildWashStation(&bs, norm.defDims.Width, norm.defDims.Depth, norm.defDims.Height, hasSnow, rng)
	case BathhouseTypeLanternPost:
		bthsBuildLanternPost(&bs, norm.defDims.Width, norm.defDims.Depth, norm.defDims.Height, hasSnow, rng)
	case BathhouseTypeStoneBasin:
		bthsBuildStoneBasin(&bs, norm.defDims.Width, norm.defDims.Depth, norm.defDims.Height, hasSnow, rng)
	case BathhouseTypeWaterfallRock:
		bthsBuildWaterfallRock(&bs, norm.defDims.Width, norm.defDims.Depth, norm.defDims.Height, hasSnow, rng)
	case BathhouseTypeOnsenCourtyard:
		bthsBuildOnsenCourtyard(&bs, norm.defDims.Width, norm.defDims.Depth, norm.defDims.Height, hasSnow, rng)
	}

	sx := norm.width / norm.defDims.Width
	sy := norm.height / norm.defDims.Height
	sz := norm.depth / norm.defDims.Depth

	minY, _ := bthsBoundsY(&bs)
	dy := 0.0
	if !math.IsInf(minY, 0) {
		dy = -minY * sy
	}
	for _, b := range bthsAllBuilders(&bs) {
		b.ScaleShift(sx, sy, sz, dy)
	}

	pal := norm.palette
	type bthsSlot struct {
		name    string
		builder *bthsMeshBuilder
		mat     bthsMatDef
	}
	slots := []bthsSlot{
		{name: "hinoki_cypress", builder: &bs.hinokiCypress, mat: pal.hinokiCypress},
		{name: "cedar_timber", builder: &bs.cedarTimber, mat: pal.cedarTimber},
		{name: "volcanic_basalt", builder: &bs.volcanicBasalt, mat: pal.volcanicBasalt},
		{name: "mossy_stone", builder: &bs.mossyStone, mat: pal.mossyStone},
		{name: "moss_cushion", builder: &bs.mossCushion, mat: pal.mossCushion},
		{name: "bamboo_culm", builder: &bs.bambooCulm, mat: pal.bambooCulm},
		{name: "hemp_lashing", builder: &bs.hempLashing, mat: pal.hempLashing},
		{name: "copper_brass", builder: &bs.copperBrass, mat: pal.copperBrass},
		{name: "mineral_water", builder: &bs.mineralWater, mat: pal.mineralWater},
		{name: "water_foam", builder: &bs.waterFoam, mat: pal.waterFoam},
		{name: "washi_lantern", builder: &bs.washiLantern, mat: pal.washiLantern},
		{name: "river_pebble", builder: &bs.riverPebble, mat: pal.riverPebble},
		{name: "snow_drift", builder: &bs.snowDrift, mat: pal.snowDrift},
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
			return nil, BathhouseReport{}, fmt.Errorf("scene: bathhouse %s %s tangents: %w", norm.preset, sl.name, err)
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
			Name:         sl.name,
			BaseColor:    sl.mat.color,
			Roughness:    sl.mat.roughness,
			Metallic:     sl.mat.metallic,
			Emissive:     sl.mat.emissive,
			Transmission: sl.mat.transmission,
			IOR:          sl.mat.ior,
			AlphaMode:    sl.mat.alphaMode,
			DoubleSided:  sl.mat.doubleSided,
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
		return nil, BathhouseReport{}, fmt.Errorf("scene: bathhouse %q produced no geometry", norm.preset)
	}

	nodeName := "bathhouse_" + strings.ReplaceAll(norm.preset, "-", "_")
	layerRoot := scene3d.NewNode("main")
	meshNode := scene3d.NewNode(nodeName)
	if err := layerRoot.AddChild(meshNode); err != nil {
		return nil, BathhouseReport{}, err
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

	report := BathhouseReport{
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

// BuildBathhouseSceneDoc builds an NSGo Game v4 SceneDoc showcasing the generated
// hot-spring onsen or bathhouse GLB asset under misty thermal lighting with hero camera framing.
func BuildBathhouseSceneDoc(glbRelPath string, report BathhouseReport) *sceneformat.SceneDoc {
	pal, ok := bthsResolvePalette(report.Style)
	if !ok {
		pal, _ = bthsResolvePalette(DefaultBathhouseStyle)
	}

	cx := 0.5 * (report.Bounds.Min[0] + report.Bounds.Max[0])
	cy := 0.5 * (report.Bounds.Min[1] + report.Bounds.Max[1])
	cz := 0.5 * (report.Bounds.Min[2] + report.Bounds.Max[2])

	spanX := max(0.5, report.Bounds.Max[0]-report.Bounds.Min[0])
	spanY := max(0.5, report.Bounds.Max[1]-report.Bounds.Min[1])
	spanZ := max(0.5, report.Bounds.Max[2]-report.Bounds.Min[2])
	radius := 0.5 * math.Sqrt(spanX*spanX+spanY*spanY+spanZ*spanZ)
	dist := max(1.9, radius*2.55)

	az := 0.48
	el := 0.28
	camX := cx + dist*math.Sin(az)*math.Cos(el)
	camY := max(0.55, cy+dist*math.Sin(el))
	camZ := cz + dist*math.Cos(az)*math.Cos(el)
	camPitch, camYaw := bthsLookAtEuler(camX, camY, camZ, cx, cy, cz)

	fov := float32(45)
	near := float32(0.05)
	far := float32(max(100.0, dist*12.0))

	ambInt := pal.ambInt
	iblInt := pal.iblInt
	expVal := pal.exposure
	fogDensity := pal.fogDensity
	fogMaxOp := float32(0.84)

	keyInt := pal.keyInt
	rimInt := pal.rimInt
	pointInt := pal.pointInt

	modelID := "bathhouse_" + strings.ReplaceAll(report.Type, "-", "_")

	objects := []sceneformat.ObjectDoc{
		{
			ID:   "hero_cam",
			Name: "Hero Camera",
			X:    bthsRoundF32(camX),
			Y:    bthsRoundF32(camY),
			PosZ: bthsRoundF32(camZ),
			RotX: bthsRoundF32(camPitch),
			RotY: bthsRoundF32(camYaw),
			Camera: &sceneformat.Camera3DDoc{
				FOV:     &fov,
				Near:    &near,
				Far:     &far,
				Current: true,
			},
		},
		{
			ID:   "onsen_key",
			Name: "Onsen Key Light",
			X:    bthsRoundF32(cx - dist*0.70),
			Y:    bthsRoundF32(cy + dist*1.12),
			PosZ: bthsRoundF32(cz + dist*0.62),
			RotX: -0.74,
			RotY: -0.60,
			Light: &sceneformat.LightDoc{
				Kind:      sceneformat.LightDirectional,
				Color:     pal.keyHex,
				Intensity: &keyInt,
				Shadows:   true,
			},
		},
		{
			ID:   "onsen_rim",
			Name: "Thermal Mist Rim",
			X:    bthsRoundF32(cx + dist*0.80),
			Y:    bthsRoundF32(cy + dist*0.54),
			PosZ: bthsRoundF32(cz - dist*0.80),
			RotX: -0.34,
			RotY: 2.34,
			Light: &sceneformat.LightDoc{
				Kind:      sceneformat.LightDirectional,
				Color:     pal.rimHex,
				Intensity: &rimInt,
			},
		},
		{
			ID:   "lantern_accent",
			Name: "Washi Lantern Glow",
			X:    bthsRoundF32(cx + spanX*0.26),
			Y:    bthsRoundF32(max(0.75, spanY*0.48)),
			PosZ: bthsRoundF32(cz + spanZ*0.30),
			Light: &sceneformat.LightDoc{
				Kind:      sceneformat.LightPoint,
				Color:     pal.pointHex,
				Intensity: &pointInt,
				Range:     bthsRoundF32(max(5.0, radius*3.1)),
			},
		},
		{
			ID:    modelID,
			Name:  "Bathhouse " + report.Type,
			Model: glbRelPath,
		},
	}

	return &sceneformat.SceneDoc{
		Version: sceneformat.CurrentVersion,
		Name:    "Hot-Spring Bathhouse - " + report.Type,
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
				HeightFalloff: 0.28,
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

// BuildBathhouseSceneYAML builds, validates, and encodes the companion NSGo Game v4
// `.scene.yaml` for a generated hot-spring onsen or bathhouse asset.
func BuildBathhouseSceneYAML(glbRelPath string, report BathhouseReport) ([]byte, error) {
	doc := BuildBathhouseSceneDoc(glbRelPath, report)
	if err := sceneformat.Validate(doc); err != nil {
		return nil, fmt.Errorf("scene: validate bathhouse scene: %w", err)
	}
	raw, err := sceneformat.Encode(doc)
	if err != nil {
		return nil, fmt.Errorf("scene: encode bathhouse scene: %w", err)
	}
	return raw, nil
}

func bthsLookAtEuler(cx, cy, cz, tx, ty, tz float64) (pitch, yaw float64) {
	dx, dy, dz := tx-cx, ty-cy, tz-cz
	dist := math.Sqrt(dx*dx + dy*dy + dz*dz)
	if dist < 1e-9 {
		return 0, 0
	}
	ux, uy, uz := dx/dist, dy/dist, dz/dist
	pitch = math.Asin(bthsClamp(uy, -1, 1))
	yaw = math.Atan2(-ux, -uz)
	return pitch, yaw
}

func bthsRoundF32(v float64) float32 {
	r := math.Round(v*10000) / 10000
	if r == 0 {
		return 0
	}
	return float32(r)
}
