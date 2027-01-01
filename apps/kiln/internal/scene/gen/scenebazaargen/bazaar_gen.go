package scenebazaargen

import (
	"fmt"
	"math"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authorwinding"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/meshgen/propkit"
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

// Supported procedural desert oasis bazaar, souk and caravan market presets for BuildBazaar.
const (
	BazaarTypeSpiceStall     = "spice-stall"
	BazaarTypeCarpetLoom     = "carpet-loom"
	BazaarTypeBrassLampStand = "brass-lamp-stand"
	BazaarTypeCaravanTent    = "caravan-tent"
	BazaarTypeOasisFountain  = "oasis-fountain"
	BazaarTypeAmphoraCluster = "amphora-cluster"
	BazaarTypeTeaLounge      = "tea-lounge"
	BazaarTypeGrandBazaar    = "grand-bazaar"
)

// Supported architectural and atmospheric material styles for BuildBazaar.
const (
	BazaarStyleMarrakechSpice = "marrakech-spice"
	BazaarStylePersianCobalt  = "persian-cobalt"
	BazaarStyleSilkGold       = "silk-gold"
	BazaarStyleTwilightSouk   = "twilight-souk"
)

// Default parameters for procedural desert oasis bazaar and caravan market prop generation.
const (
	DefaultBazaarType  = BazaarTypeSpiceStall
	DefaultBazaarStyle = BazaarStyleMarrakechSpice
	DefaultBazaarSeed  = int64(1)
)

// BazaarTypes returns all 8 supported desert bazaar preset names in canonical order.
func BazaarTypes() []string {
	return []string{
		BazaarTypeSpiceStall,
		BazaarTypeCarpetLoom,
		BazaarTypeBrassLampStand,
		BazaarTypeCaravanTent,
		BazaarTypeOasisFountain,
		BazaarTypeAmphoraCluster,
		BazaarTypeTeaLounge,
		BazaarTypeGrandBazaar,
	}
}

// BazaarStyles returns all 4 supported desert bazaar material style names in canonical order.
func BazaarStyles() []string {
	return []string{
		BazaarStyleMarrakechSpice,
		BazaarStylePersianCobalt,
		BazaarStyleSilkGold,
		BazaarStyleTwilightSouk,
	}
}

// BazaarOptions configures procedural desert oasis bazaar, souk, and caravan market prop generation.
// Generated assets rest flush on Y = 0 with front facing +Z, deterministic geometry, UVs,
// outward unit normals, tangents, and distinct PBR materials.
type BazaarOptions struct {
	Type   string  `json:"type,omitempty"`
	Style  string  `json:"style,omitempty"`
	Width  float64 `json:"width,omitempty"`
	Depth  float64 `json:"depth,omitempty"`
	Height float64 `json:"height,omitempty"`
	Seed   int64   `json:"seed,omitempty"`
}

// BazaarReport summarizes a generated procedural desert bazaar or souk market asset.
type BazaarReport struct {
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

type bzrkMatDef struct {
	color        math3d.Vec4
	roughness    float32
	metallic     float32
	emissive     math3d.Vec3
	transmission float32
	ior          float32
	alphaMode    render3d.AlphaMode
	doubleSided  bool
}

type bzrkPalette struct {
	sandstone     bzrkMatDef
	glazedTile    bzrkMatDef
	cedarTimber   bzrkMatDef
	linenPrimary  bzrkMatDef
	linenAccent   bzrkMatDef
	hammeredBrass bzrkMatDef
	wroughtIron   bzrkMatDef
	terracotta    bzrkMatDef
	burlapWeave   bzrkMatDef
	spiceSaffron  bzrkMatDef
	spiceTurmeric bzrkMatDef
	oasisWater    bzrkMatDef
	lanternGlow   bzrkMatDef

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

type bzrkDims struct {
	Width  float64 `json:"-" yaml:"-" xml:"-"`
	Depth  float64 `json:"-" yaml:"-" xml:"-"`
	Height float64 `json:"-" yaml:"-" xml:"-"`
}

type bzrkResolvedOptions struct {
	preset  string
	style   string
	defDims bzrkDims
	width   float64
	depth   float64
	height  float64
	seed    int64
	palette bzrkPalette
}

func bzrkDefaultDims(preset string) (bzrkDims, bool) {
	switch preset {
	case BazaarTypeSpiceStall:
		return bzrkDims{Width: 2.60, Depth: 1.75, Height: 2.45}, true
	case BazaarTypeCarpetLoom:
		return bzrkDims{Width: 2.15, Depth: 1.25, Height: 2.35}, true
	case BazaarTypeBrassLampStand:
		return bzrkDims{Width: 1.35, Depth: 1.35, Height: 2.30}, true
	case BazaarTypeCaravanTent:
		return bzrkDims{Width: 4.20, Depth: 4.20, Height: 3.25}, true
	case BazaarTypeOasisFountain:
		return bzrkDims{Width: 2.90, Depth: 2.90, Height: 1.65}, true
	case BazaarTypeAmphoraCluster:
		return bzrkDims{Width: 1.95, Depth: 1.65, Height: 1.35}, true
	case BazaarTypeTeaLounge:
		return bzrkDims{Width: 2.65, Depth: 2.65, Height: 1.05}, true
	case BazaarTypeGrandBazaar:
		return bzrkDims{Width: 10.40, Depth: 9.20, Height: 3.40}, true
	default:
		return bzrkDims{}, false
	}
}

func bzrkResolvePalette(style string) (bzrkPalette, bool) {
	switch style {
	case BazaarStyleMarrakechSpice:
		return bzrkPalette{
			sandstone:     bzrkMatDef{color: math3d.Vec4{X: 0.78, Y: 0.54, Z: 0.38, W: 1.0}, roughness: 0.84, metallic: 0.0},
			glazedTile:    bzrkMatDef{color: math3d.Vec4{X: 0.12, Y: 0.48, Z: 0.56, W: 1.0}, roughness: 0.16, metallic: 0.06},
			cedarTimber:   bzrkMatDef{color: math3d.Vec4{X: 0.36, Y: 0.21, Z: 0.12, W: 1.0}, roughness: 0.66, metallic: 0.0},
			linenPrimary:  bzrkMatDef{color: math3d.Vec4{X: 0.76, Y: 0.22, Z: 0.16, W: 1.0}, roughness: 0.86, metallic: 0.0, doubleSided: true},
			linenAccent:   bzrkMatDef{color: math3d.Vec4{X: 0.94, Y: 0.86, Z: 0.68, W: 1.0}, roughness: 0.84, metallic: 0.0, doubleSided: true},
			hammeredBrass: bzrkMatDef{color: math3d.Vec4{X: 0.88, Y: 0.66, Z: 0.26, W: 1.0}, roughness: 0.26, metallic: 0.90},
			wroughtIron:   bzrkMatDef{color: math3d.Vec4{X: 0.16, Y: 0.15, Z: 0.16, W: 1.0}, roughness: 0.54, metallic: 0.82},
			terracotta:    bzrkMatDef{color: math3d.Vec4{X: 0.72, Y: 0.35, Z: 0.22, W: 1.0}, roughness: 0.76, metallic: 0.0},
			burlapWeave:   bzrkMatDef{color: math3d.Vec4{X: 0.66, Y: 0.55, Z: 0.38, W: 1.0}, roughness: 0.92, metallic: 0.0},
			spiceSaffron:  bzrkMatDef{color: math3d.Vec4{X: 0.84, Y: 0.18, Z: 0.10, W: 1.0}, roughness: 0.94, metallic: 0.0},
			spiceTurmeric: bzrkMatDef{color: math3d.Vec4{X: 0.94, Y: 0.68, Z: 0.10, W: 1.0}, roughness: 0.94, metallic: 0.0},
			oasisWater: bzrkMatDef{
				color:        math3d.Vec4{X: 0.14, Y: 0.72, Z: 0.70, W: 0.74},
				roughness:    0.06,
				metallic:     0.02,
				transmission: 0.64,
				ior:          1.333,
				alphaMode:    render3d.AlphaBlend,
				doubleSided:  true,
			},
			lanternGlow: bzrkMatDef{
				color:     math3d.Vec4{X: 1.00, Y: 0.88, Z: 0.60, W: 1.0},
				roughness: 0.32,
				metallic:  0.0,
				emissive:  math3d.Vec3{X: 2.15, Y: 1.28, Z: 0.42},
			},

			skyZenith:  "#2b6cb0",
			skyHorizon: "#f2cba0",
			skyGround:  "#7d5338",
			ambientHex: "#d9b998",
			fogHex:     "#ebd0b2",
			keyHex:     "#ffebd0",
			rimHex:     "#79c4d6",
			pointHex:   "#ffad48",
			ambInt:     0.48,
			iblInt:     0.58,
			keyInt:     2.65,
			rimInt:     0.60,
			pointInt:   1.55,
			exposure:   1.02,
			fogDensity: 0.011,
		}, true

	case BazaarStylePersianCobalt:
		return bzrkPalette{
			sandstone:     bzrkMatDef{color: math3d.Vec4{X: 0.86, Y: 0.81, Z: 0.71, W: 1.0}, roughness: 0.78, metallic: 0.0},
			glazedTile:    bzrkMatDef{color: math3d.Vec4{X: 0.10, Y: 0.28, Z: 0.72, W: 1.0}, roughness: 0.14, metallic: 0.08},
			cedarTimber:   bzrkMatDef{color: math3d.Vec4{X: 0.30, Y: 0.22, Z: 0.16, W: 1.0}, roughness: 0.64, metallic: 0.0},
			linenPrimary:  bzrkMatDef{color: math3d.Vec4{X: 0.14, Y: 0.30, Z: 0.62, W: 1.0}, roughness: 0.84, metallic: 0.0, doubleSided: true},
			linenAccent:   bzrkMatDef{color: math3d.Vec4{X: 0.92, Y: 0.84, Z: 0.62, W: 1.0}, roughness: 0.82, metallic: 0.0, doubleSided: true},
			hammeredBrass: bzrkMatDef{color: math3d.Vec4{X: 0.86, Y: 0.76, Z: 0.48, W: 1.0}, roughness: 0.22, metallic: 0.92},
			wroughtIron:   bzrkMatDef{color: math3d.Vec4{X: 0.18, Y: 0.20, Z: 0.24, W: 1.0}, roughness: 0.48, metallic: 0.84},
			terracotta:    bzrkMatDef{color: math3d.Vec4{X: 0.70, Y: 0.44, Z: 0.30, W: 1.0}, roughness: 0.74, metallic: 0.0},
			burlapWeave:   bzrkMatDef{color: math3d.Vec4{X: 0.70, Y: 0.63, Z: 0.49, W: 1.0}, roughness: 0.90, metallic: 0.0},
			spiceSaffron:  bzrkMatDef{color: math3d.Vec4{X: 0.80, Y: 0.20, Z: 0.24, W: 1.0}, roughness: 0.92, metallic: 0.0},
			spiceTurmeric: bzrkMatDef{color: math3d.Vec4{X: 0.92, Y: 0.72, Z: 0.18, W: 1.0}, roughness: 0.92, metallic: 0.0},
			oasisWater: bzrkMatDef{
				color:        math3d.Vec4{X: 0.12, Y: 0.64, Z: 0.84, W: 0.72},
				roughness:    0.05,
				metallic:     0.02,
				transmission: 0.68,
				ior:          1.333,
				alphaMode:    render3d.AlphaBlend,
				doubleSided:  true,
			},
			lanternGlow: bzrkMatDef{
				color:     math3d.Vec4{X: 1.00, Y: 0.93, Z: 0.74, W: 1.0},
				roughness: 0.30,
				metallic:  0.0,
				emissive:  math3d.Vec3{X: 1.95, Y: 1.42, Z: 0.68},
			},

			skyZenith:  "#1d4e9e",
			skyHorizon: "#cfe2f5",
			skyGround:  "#8a7e6d",
			ambientHex: "#b8cde3",
			fogHex:     "#dce6f0",
			keyHex:     "#fff8ea",
			rimHex:     "#82b8f0",
			pointHex:   "#ffcb75",
			ambInt:     0.50,
			iblInt:     0.62,
			keyInt:     2.55,
			rimInt:     0.68,
			pointInt:   1.35,
			exposure:   1.00,
			fogDensity: 0.009,
		}, true

	case BazaarStyleSilkGold:
		return bzrkPalette{
			sandstone:     bzrkMatDef{color: math3d.Vec4{X: 0.84, Y: 0.68, Z: 0.44, W: 1.0}, roughness: 0.80, metallic: 0.0},
			glazedTile:    bzrkMatDef{color: math3d.Vec4{X: 0.14, Y: 0.58, Z: 0.46, W: 1.0}, roughness: 0.15, metallic: 0.08},
			cedarTimber:   bzrkMatDef{color: math3d.Vec4{X: 0.28, Y: 0.16, Z: 0.10, W: 1.0}, roughness: 0.58, metallic: 0.0},
			linenPrimary:  bzrkMatDef{color: math3d.Vec4{X: 0.66, Y: 0.14, Z: 0.22, W: 1.0}, roughness: 0.74, metallic: 0.04, doubleSided: true},
			linenAccent:   bzrkMatDef{color: math3d.Vec4{X: 0.92, Y: 0.76, Z: 0.36, W: 1.0}, roughness: 0.66, metallic: 0.12, doubleSided: true},
			hammeredBrass: bzrkMatDef{color: math3d.Vec4{X: 0.95, Y: 0.74, Z: 0.24, W: 1.0}, roughness: 0.20, metallic: 0.94},
			wroughtIron:   bzrkMatDef{color: math3d.Vec4{X: 0.20, Y: 0.17, Z: 0.14, W: 1.0}, roughness: 0.50, metallic: 0.84},
			terracotta:    bzrkMatDef{color: math3d.Vec4{X: 0.76, Y: 0.42, Z: 0.24, W: 1.0}, roughness: 0.72, metallic: 0.0},
			burlapWeave:   bzrkMatDef{color: math3d.Vec4{X: 0.72, Y: 0.60, Z: 0.40, W: 1.0}, roughness: 0.90, metallic: 0.0},
			spiceSaffron:  bzrkMatDef{color: math3d.Vec4{X: 0.88, Y: 0.22, Z: 0.12, W: 1.0}, roughness: 0.93, metallic: 0.0},
			spiceTurmeric: bzrkMatDef{color: math3d.Vec4{X: 0.96, Y: 0.74, Z: 0.12, W: 1.0}, roughness: 0.93, metallic: 0.0},
			oasisWater: bzrkMatDef{
				color:        math3d.Vec4{X: 0.18, Y: 0.74, Z: 0.62, W: 0.74},
				roughness:    0.05,
				metallic:     0.03,
				transmission: 0.64,
				ior:          1.333,
				alphaMode:    render3d.AlphaBlend,
				doubleSided:  true,
			},
			lanternGlow: bzrkMatDef{
				color:     math3d.Vec4{X: 1.00, Y: 0.86, Z: 0.52, W: 1.0},
				roughness: 0.28,
				metallic:  0.0,
				emissive:  math3d.Vec3{X: 2.30, Y: 1.46, Z: 0.44},
			},

			skyZenith:  "#3c5a8a",
			skyHorizon: "#f5c47c",
			skyGround:  "#785630",
			ambientHex: "#e0c294",
			fogHex:     "#edd0a2",
			keyHex:     "#ffdf9e",
			rimHex:     "#f0a868",
			pointHex:   "#ffb84a",
			ambInt:     0.46,
			iblInt:     0.58,
			keyInt:     2.75,
			rimInt:     0.72,
			pointInt:   1.65,
			exposure:   1.04,
			fogDensity: 0.012,
		}, true

	case BazaarStyleTwilightSouk:
		return bzrkPalette{
			sandstone:     bzrkMatDef{color: math3d.Vec4{X: 0.48, Y: 0.36, Z: 0.34, W: 1.0}, roughness: 0.86, metallic: 0.0},
			glazedTile:    bzrkMatDef{color: math3d.Vec4{X: 0.10, Y: 0.40, Z: 0.54, W: 1.0}, roughness: 0.16, metallic: 0.08},
			cedarTimber:   bzrkMatDef{color: math3d.Vec4{X: 0.22, Y: 0.14, Z: 0.11, W: 1.0}, roughness: 0.68, metallic: 0.0},
			linenPrimary:  bzrkMatDef{color: math3d.Vec4{X: 0.42, Y: 0.14, Z: 0.34, W: 1.0}, roughness: 0.84, metallic: 0.0, doubleSided: true},
			linenAccent:   bzrkMatDef{color: math3d.Vec4{X: 0.84, Y: 0.56, Z: 0.24, W: 1.0}, roughness: 0.80, metallic: 0.04, doubleSided: true},
			hammeredBrass: bzrkMatDef{color: math3d.Vec4{X: 0.84, Y: 0.60, Z: 0.24, W: 1.0}, roughness: 0.24, metallic: 0.92},
			wroughtIron:   bzrkMatDef{color: math3d.Vec4{X: 0.12, Y: 0.12, Z: 0.15, W: 1.0}, roughness: 0.52, metallic: 0.86},
			terracotta:    bzrkMatDef{color: math3d.Vec4{X: 0.56, Y: 0.28, Z: 0.20, W: 1.0}, roughness: 0.78, metallic: 0.0},
			burlapWeave:   bzrkMatDef{color: math3d.Vec4{X: 0.48, Y: 0.40, Z: 0.30, W: 1.0}, roughness: 0.92, metallic: 0.0},
			spiceSaffron:  bzrkMatDef{color: math3d.Vec4{X: 0.74, Y: 0.16, Z: 0.12, W: 1.0}, roughness: 0.94, metallic: 0.0},
			spiceTurmeric: bzrkMatDef{color: math3d.Vec4{X: 0.86, Y: 0.58, Z: 0.10, W: 1.0}, roughness: 0.94, metallic: 0.0},
			oasisWater: bzrkMatDef{
				color:        math3d.Vec4{X: 0.10, Y: 0.48, Z: 0.58, W: 0.78},
				roughness:    0.05,
				metallic:     0.03,
				emissive:     math3d.Vec3{X: 0.03, Y: 0.12, Z: 0.15},
				transmission: 0.58,
				ior:          1.333,
				alphaMode:    render3d.AlphaBlend,
				doubleSided:  true,
			},
			lanternGlow: bzrkMatDef{
				color:     math3d.Vec4{X: 1.00, Y: 0.84, Z: 0.50, W: 1.0},
				roughness: 0.24,
				metallic:  0.0,
				emissive:  math3d.Vec3{X: 3.10, Y: 1.72, Z: 0.48},
			},

			skyZenith:  "#121836",
			skyHorizon: "#5c3456",
			skyGround:  "#1e1824",
			ambientHex: "#5d5a82",
			fogHex:     "#3b2e4c",
			keyHex:     "#8ea6e6",
			rimHex:     "#ff9f58",
			pointHex:   "#ff9638",
			ambInt:     0.28,
			iblInt:     0.34,
			keyInt:     1.05,
			rimInt:     0.90,
			pointInt:   2.65,
			exposure:   1.08,
			fogDensity: 0.018,
		}, true

	default:
		return bzrkPalette{}, false
	}
}

func bzrkIsPositiveFinite(v float64) bool {
	return !math.IsNaN(v) && !math.IsInf(v, 0) && v > 0
}

func bzrkResolveOptions(opts BazaarOptions) (bzrkResolvedOptions, error) {
	preset := strings.ToLower(strings.TrimSpace(opts.Type))
	if preset == "" {
		preset = DefaultBazaarType
	}
	defDims, ok := bzrkDefaultDims(preset)
	if !ok {
		return bzrkResolvedOptions{}, fmt.Errorf("scene: unknown bazaar type %q (supported: %s)", opts.Type, strings.Join(BazaarTypes(), ", "))
	}

	style := strings.ToLower(strings.TrimSpace(opts.Style))
	if style == "" {
		style = DefaultBazaarStyle
	}
	pal, ok := bzrkResolvePalette(style)
	if !ok {
		return bzrkResolvedOptions{}, fmt.Errorf("scene: unknown bazaar style %q (supported: %s)", opts.Style, strings.Join(BazaarStyles(), ", "))
	}

	w := opts.Width
	if w == 0 {
		w = defDims.Width
	} else if !bzrkIsPositiveFinite(w) {
		return bzrkResolvedOptions{}, fmt.Errorf("scene: bazaar width must be positive, got %v", opts.Width)
	}
	d := opts.Depth
	if d == 0 {
		d = defDims.Depth
	} else if !bzrkIsPositiveFinite(d) {
		return bzrkResolvedOptions{}, fmt.Errorf("scene: bazaar depth must be positive, got %v", opts.Depth)
	}
	h := opts.Height
	if h == 0 {
		h = defDims.Height
	} else if !bzrkIsPositiveFinite(h) {
		return bzrkResolvedOptions{}, fmt.Errorf("scene: bazaar height must be positive, got %v", opts.Height)
	}

	seed := opts.Seed
	if seed == 0 {
		seed = DefaultBazaarSeed
	}

	return bzrkResolvedOptions{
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

// bzrkRNG is a deterministic xorshift64* PRNG for bazaar prop variations.
type bzrkRNG struct {
	state uint64
}

func bzrkNewRNG(seed int64) *bzrkRNG {
	s := uint64(seed) ^ 0x9e3779b97f4a7c15
	if s == 0 {
		s = 0x5b4a3c2d1e0f9a8b
	}
	return &bzrkRNG{state: s}
}

func (r *bzrkRNG) NextU64() uint64 {
	x := r.state
	x ^= x >> 12
	x ^= x << 25
	x ^= x >> 27
	r.state = x
	return x * 0x2545f4914f6cdd1d
}

func (r *bzrkRNG) NextF() float64 {
	return float64(r.NextU64()>>11) / float64(uint64(1)<<53)
}

func (r *bzrkRNG) RangeF(lo, hi float64) float64 {
	return lo + (hi-lo)*r.NextF()
}

// bzrkMeshBuilder accumulates indexed triangle geometry with clean UVs and outward unit normals.
type bzrkMeshBuilder struct {
	Pos []math3d.Vec3 `json:"-" yaml:"-" xml:"-"`
	Nrm []math3d.Vec3 `json:"-" yaml:"-" xml:"-"`
	Uv  []math3d.Vec2 `json:"-" yaml:"-" xml:"-"`
	Idx []uint32      `json:"-" yaml:"-" xml:"-"`
}

func bzrkNormalize3(v [3]float64) [3]float64 {
	l := math.Sqrt(v[0]*v[0] + v[1]*v[1] + v[2]*v[2])
	if l < 1e-12 {
		return [3]float64{0, 1, 0}
	}
	return [3]float64{v[0] / l, v[1] / l, v[2] / l}
}

func bzrkCross3(a, b [3]float64) [3]float64 {
	return [3]float64{
		a[1]*b[2] - a[2]*b[1],
		a[2]*b[0] - a[0]*b[2],
		a[0]*b[1] - a[1]*b[0],
	}
}

func bzrkSub3(a, b [3]float64) [3]float64 {
	return [3]float64{a[0] - b[0], a[1] - b[1], a[2] - b[2]}
}

func bzrkClamp(v, lo, hi float64) float64 {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

func bzrkTriplanarUV(p, n [3]float64) math3d.Vec2 {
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

func (b *bzrkMeshBuilder) AddVertex(p, n [3]float64, uv math3d.Vec2) uint32 {
	id := uint32(len(b.Pos))
	b.Pos = append(b.Pos, math3d.Vec3{X: float32(p[0]), Y: float32(p[1]), Z: float32(p[2])})
	b.Nrm = append(b.Nrm, math3d.Vec3{X: float32(n[0]), Y: float32(n[1]), Z: float32(n[2])})
	b.Uv = append(b.Uv, uv)
	return id
}

func (b *bzrkMeshBuilder) AddTri(p0, p1, p2, n [3]float64) {
	nn := bzrkNormalize3(n)
	i0 := b.AddVertex(p0, nn, bzrkTriplanarUV(p0, nn))
	i1 := b.AddVertex(p1, nn, bzrkTriplanarUV(p1, nn))
	i2 := b.AddVertex(p2, nn, bzrkTriplanarUV(p2, nn))
	b.Idx = append(b.Idx, i0, i1, i2)
}

func (b *bzrkMeshBuilder) AddQuad(p0, p1, p2, p3, n [3]float64) {
	nn := bzrkNormalize3(n)
	i0 := b.AddVertex(p0, nn, bzrkTriplanarUV(p0, nn))
	i1 := b.AddVertex(p1, nn, bzrkTriplanarUV(p1, nn))
	i2 := b.AddVertex(p2, nn, bzrkTriplanarUV(p2, nn))
	i3 := b.AddVertex(p3, nn, bzrkTriplanarUV(p3, nn))
	b.Idx = append(b.Idx, i0, i1, i2, i0, i2, i3)
}

func (b *bzrkMeshBuilder) AddBox(x0, x1, y0, y1, z0, z1 float64) {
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

func (b *bzrkMeshBuilder) AddRotatedBoxY(cx, cz, sx, sz, y0, y1, yawRad float64) {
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

func (b *bzrkMeshBuilder) AddCylinderY(cx, cz, y0, y1, rBot, rTop float64, segs int) {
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

		n0 := bzrkNormalize3([3]float64{c0 * dy, dr, s0 * dy})
		n1 := bzrkNormalize3([3]float64{c1 * dy, dr, s1 * dy})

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

func (b *bzrkMeshBuilder) AddHollowRingY(cx, cz, y0, y1, rOut, rIn float64, segs int) {
	if y1 <= y0+1e-7 || rOut <= rIn+1e-6 || rIn <= 1e-6 || segs < 3 {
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

		nOut := bzrkNormalize3([3]float64{c0 + c1, 0, s0 + s1})
		b.AddQuad(oB0, oT0, oT1, oB1, nOut)
		nIn := bzrkNormalize3([3]float64{-(c0 + c1), 0, -(s0 + s1)})
		b.AddQuad(iB1, iT1, iT0, iB0, nIn)
		b.AddQuad(oT0, iT0, iT1, oT1, [3]float64{0, 1, 0})
		b.AddQuad(oB1, iB1, iB0, oB0, [3]float64{0, -1, 0})
	}
}

func (b *bzrkMeshBuilder) AddTubeBetween(p0, p1 [3]float64, r0, r1 float64, segs int) {
	dir := bzrkSub3(p1, p0)
	length := math.Sqrt(dir[0]*dir[0] + dir[1]*dir[1] + dir[2]*dir[2])
	if length < 1e-6 || (r0 <= 1e-7 && r1 <= 1e-7) || segs < 3 {
		return
	}
	w := [3]float64{dir[0] / length, dir[1] / length, dir[2] / length}
	ref := [3]float64{0, 1, 0}
	if math.Abs(w[1]) > 0.92 {
		ref = [3]float64{1, 0, 0}
	}
	u := bzrkNormalize3(bzrkCross3(ref, w))
	v := bzrkNormalize3(bzrkCross3(w, u))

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
		return bzrkNormalize3([3]float64{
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

		nMid := bzrkNormalize3([3]float64{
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

// addLatheY revolves a 2D profile of {radius, y} pairs around the vertical axis at (cx, cz).
func (b *bzrkMeshBuilder) AddLatheY(cx, cz float64, profile [][2]float64, segs int, capBot, capTop bool) {
	if len(profile) < 2 || segs < 3 {
		return
	}
	for k := 0; k < len(profile)-1; k++ {
		r0, y0 := profile[k][0], profile[k][1]
		r1, y1 := profile[k+1][0], profile[k+1][1]
		dy := y1 - y0
		dr := r0 - r1
		if math.Abs(dy) < 1e-7 && math.Abs(dr) < 1e-7 {
			continue
		}
		v0 := float32(float64(k) / float64(len(profile)-1))
		v1 := float32(float64(k+1) / float64(len(profile)-1))
		for i := 0; i < segs; i++ {
			a0 := 2 * math.Pi * float64(i) / float64(segs)
			a1 := 2 * math.Pi * float64(i+1) / float64(segs)
			c0, s0 := math.Cos(a0), math.Sin(a0)
			c1, s1 := math.Cos(a1), math.Sin(a1)
			u0 := float32(float64(i) / float64(segs))
			u1 := float32(float64(i+1) / float64(segs))

			pB0 := [3]float64{cx + r0*c0, y0, cz + r0*s0}
			pB1 := [3]float64{cx + r0*c1, y0, cz + r0*s1}
			pT0 := [3]float64{cx + r1*c0, y1, cz + r1*s0}
			pT1 := [3]float64{cx + r1*c1, y1, cz + r1*s1}

			n0 := bzrkNormalize3([3]float64{c0 * dy, dr, s0 * dy})
			n1 := bzrkNormalize3([3]float64{c1 * dy, dr, s1 * dy})

			if r0 <= 1e-6 && r1 > 1e-6 {
				iB := b.AddVertex(pB0, [3]float64{0, -1, 0}, math3d.Vec2{X: 0.5 * (u0 + u1), Y: v0})
				iT0 := b.AddVertex(pT0, n0, math3d.Vec2{X: u0, Y: v1})
				iT1 := b.AddVertex(pT1, n1, math3d.Vec2{X: u1, Y: v1})
				b.Idx = append(b.Idx, iB, iT0, iT1)
			} else if r1 <= 1e-6 && r0 > 1e-6 {
				iB0 := b.AddVertex(pB0, n0, math3d.Vec2{X: u0, Y: v0})
				iB1 := b.AddVertex(pB1, n1, math3d.Vec2{X: u1, Y: v0})
				iT := b.AddVertex(pT0, [3]float64{0, 1, 0}, math3d.Vec2{X: 0.5 * (u0 + u1), Y: v1})
				b.Idx = append(b.Idx, iB0, iT, iB1)
			} else {
				i0 := b.AddVertex(pB0, n0, math3d.Vec2{X: u0, Y: v0})
				i1 := b.AddVertex(pB1, n1, math3d.Vec2{X: u1, Y: v0})
				i2 := b.AddVertex(pT1, n1, math3d.Vec2{X: u1, Y: v1})
				i3 := b.AddVertex(pT0, n0, math3d.Vec2{X: u0, Y: v1})
				b.Idx = append(b.Idx, i0, i2, i1, i0, i3, i2)
			}
		}
	}
	if capBot && profile[0][0] > 1e-6 {
		r, y := profile[0][0], profile[0][1]
		for i := 0; i < segs; i++ {
			a0 := 2 * math.Pi * float64(i) / float64(segs)
			a1 := 2 * math.Pi * float64(i+1) / float64(segs)
			p0 := [3]float64{cx + r*math.Cos(a0), y, cz + r*math.Sin(a0)}
			p1 := [3]float64{cx + r*math.Cos(a1), y, cz + r*math.Sin(a1)}
			b.AddTri([3]float64{cx, y, cz}, p0, p1, [3]float64{0, -1, 0})
		}
	}
	if capTop && profile[len(profile)-1][0] > 1e-6 {
		r, y := profile[len(profile)-1][0], profile[len(profile)-1][1]
		for i := 0; i < segs; i++ {
			a0 := 2 * math.Pi * float64(i) / float64(segs)
			a1 := 2 * math.Pi * float64(i+1) / float64(segs)
			p0 := [3]float64{cx + r*math.Cos(a0), y, cz + r*math.Sin(a0)}
			p1 := [3]float64{cx + r*math.Cos(a1), y, cz + r*math.Sin(a1)}
			b.AddTri([3]float64{cx, y, cz}, p1, p0, [3]float64{0, 1, 0})
		}
	}
}

// addCushion emits a plump tufted desert floor cushion with a gentle central dimple.
func (b *bzrkMeshBuilder) addCushion(cx, yBot, cz, rx, ry, rz float64, rings, segs int) {
	if rx <= 1e-6 || ry <= 1e-6 || rz <= 1e-6 || rings < 3 || segs < 6 {
		return
	}
	cy := yBot + ry*0.5
	pt := func(r, s int) [3]float64 {
		theta := math.Pi * float64(r) / float64(rings)
		phi := 2 * math.Pi * float64(s) / float64(segs)
		st, ct := math.Sin(theta), math.Cos(theta)
		cp, sp := math.Cos(phi), math.Sin(phi)
		// Slightly squared pillow silhouette + soft center tuft dimple on top.
		squircle := 1.0 + 0.08*math.Cos(4.0*phi)*st
		y := cy + ry*0.5*ct
		if ct > 0.3 {
			dimple := math.Exp(-((st * st) / 0.16))
			y -= ry * 0.14 * dimple
		}
		if y < yBot {
			y = yBot
		}
		return [3]float64{cx + rx*st*cp*squircle, y, cz + rz*st*sp*squircle}
	}
	for r := 0; r < rings; r++ {
		for s := 0; s < segs; s++ {
			p00 := pt(r, s)
			p01 := pt(r, s+1)
			p10 := pt(r+1, s)
			p11 := pt(r+1, s+1)
			if r > 0 {
				n := bzrkCross3(bzrkSub3(p10, p00), bzrkSub3(p01, p00))
				b.AddTri(p00, p10, p01, n)
			}
			if r < rings-1 {
				n := bzrkCross3(bzrkSub3(p10, p01), bzrkSub3(p11, p01))
				b.AddTri(p01, p10, p11, n)
			}
		}
	}
}

// addPolygonWater emits a polygonal rippled water surface (e.g. octagonal oasis fountain pool).
func (b *bzrkMeshBuilder) addPolygonWater(cx, y, cz, radius, rippleAmp, phase float64, rings, segs int) {
	if radius <= 1e-6 || rings < 2 || segs < 4 {
		return
	}
	pt := func(r, s int) [3]float64 {
		frac := float64(r) / float64(rings)
		a := 2 * math.Pi * float64(s) / float64(segs)
		x := cx + radius*frac*math.Cos(a)
		z := cz + radius*frac*math.Sin(a)
		rip := rippleAmp * math.Sin(frac*12.0+phase) * (1.0 - frac*0.45)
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
				n1 := bzrkCross3(bzrkSub3(p01, p00), bzrkSub3(p10, p00))
				n2 := bzrkCross3(bzrkSub3(p11, p01), bzrkSub3(p10, p01))
				b.AddTri(p00, p01, p10, n1)
				b.AddTri(p01, p11, p10, n2)
			}
		}
	}
}

func (b *bzrkMeshBuilder) InternalAppendTransformed(src *bzrkMeshBuilder, dx, dy, dz, yawRad float64) {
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
		nn := bzrkNormalize3([3]float64{nx, ny, nz})
		b.Nrm = append(b.Nrm, math3d.Vec3{X: float32(nn[0]), Y: float32(nn[1]), Z: float32(nn[2])})
		b.Uv = append(b.Uv, src.Uv[i])
	}
	for _, idx := range src.Idx {
		b.Idx = append(b.Idx, base+idx)
	}
}

func (b *bzrkMeshBuilder) ScaleShift(sx, sy, sz, dy float64) {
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
		nn := bzrkNormalize3([3]float64{
			float64(n.X) * invSx,
			float64(n.Y) * invSy,
			float64(n.Z) * invSz,
		})
		b.Nrm[i] = math3d.Vec3{X: float32(nn[0]), Y: float32(nn[1]), Z: float32(nn[2])}
	}
}

type bzrkBuilderSet struct {
	sandstone     bzrkMeshBuilder
	glazedTile    bzrkMeshBuilder
	cedarTimber   bzrkMeshBuilder
	linenPrimary  bzrkMeshBuilder
	linenAccent   bzrkMeshBuilder
	hammeredBrass bzrkMeshBuilder
	wroughtIron   bzrkMeshBuilder
	terracotta    bzrkMeshBuilder
	burlapWeave   bzrkMeshBuilder
	spiceSaffron  bzrkMeshBuilder
	spiceTurmeric bzrkMeshBuilder
	oasisWater    bzrkMeshBuilder
	lanternGlow   bzrkMeshBuilder
}

func bzrkAllBuilders(bs *bzrkBuilderSet) []*bzrkMeshBuilder {
	return []*bzrkMeshBuilder{
		&bs.sandstone,
		&bs.glazedTile,
		&bs.cedarTimber,
		&bs.linenPrimary,
		&bs.linenAccent,
		&bs.hammeredBrass,
		&bs.wroughtIron,
		&bs.terracotta,
		&bs.burlapWeave,
		&bs.spiceSaffron,
		&bs.spiceTurmeric,
		&bs.oasisWater,
		&bs.lanternGlow,
	}
}

func bzrkAppendSet(dst, src *bzrkBuilderSet, dx, dy, dz, yawRad float64) {
	dList := bzrkAllBuilders(dst)
	sList := bzrkAllBuilders(src)
	for i := range dList {
		dList[i].InternalAppendTransformed(sList[i], dx, dy, dz, yawRad)
	}
}

func bzrkBoundsY(bs *bzrkBuilderSet) (float64, float64) {
	minY, maxY := math.Inf(1), math.Inf(-1)
	for _, b := range bzrkAllBuilders(bs) {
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

// bzrkAddMoroccanLantern builds a pierced glowing brass Moroccan lantern suspended from topY down.
func bzrkAddMoroccanLantern(bs *bzrkBuilderSet, cx, topY, cz, chainLen, scale float64) {
	if chainLen > 0.01 {
		bs.wroughtIron.AddCylinderY(cx, cz, topY-chainLen, topY, 0.008*scale, 0.008*scale, 6)
	}
	yHook := topY - chainLen
	// Top suspension ring & onion dome cap
	capProf := [][2]float64{
		{0.105 * scale, yHook - 0.13*scale},
		{0.088 * scale, yHook - 0.11*scale},
		{0.055 * scale, yHook - 0.07*scale},
		{0.024 * scale, yHook - 0.03*scale},
		{0.005 * scale, yHook},
	}
	bs.hammeredBrass.AddLatheY(cx, cz, capProf, 8, true, true)

	// Glowing lantern glass core
	coreTop := yHook - 0.13*scale
	coreBot := yHook - 0.34*scale
	coreProf := [][2]float64{
		{0.056 * scale, coreBot},
		{0.078 * scale, coreBot + 0.05*scale},
		{0.084 * scale, 0.5 * (coreBot + coreTop)},
		{0.074 * scale, coreTop - 0.03*scale},
		{0.052 * scale, coreTop},
	}
	bs.lanternGlow.AddLatheY(cx, cz, coreProf, 8, true, true)

	// Pierced brass cage ribs & top/bottom filigree bands
	bs.hammeredBrass.AddHollowRingY(cx, cz, coreTop-0.018*scale, coreTop+0.005*scale, 0.102*scale, 0.072*scale, 8)
	bs.hammeredBrass.AddHollowRingY(cx, cz, coreBot-0.015*scale, coreBot+0.012*scale, 0.092*scale, 0.062*scale, 8)
	for i := 0; i < 6; i++ {
		a := 2 * math.Pi * float64(i) / 6.0
		pTop := [3]float64{cx + 0.092*scale*math.Cos(a), coreTop, cz + 0.092*scale*math.Sin(a)}
		pMid := [3]float64{cx + 0.098*scale*math.Cos(a), 0.5 * (coreTop + coreBot), cz + 0.098*scale*math.Sin(a)}
		pBot := [3]float64{cx + 0.082*scale*math.Cos(a), coreBot, cz + 0.082*scale*math.Sin(a)}
		bs.hammeredBrass.AddTubeBetween(pTop, pMid, 0.007*scale, 0.008*scale, 5)
		bs.hammeredBrass.AddTubeBetween(pMid, pBot, 0.008*scale, 0.007*scale, 5)
	}

	// Lower tapered brass finial drop
	botProf := [][2]float64{
		{0.003 * scale, coreBot - 0.09*scale},
		{0.028 * scale, coreBot - 0.05*scale},
		{0.072 * scale, coreBot - 0.015*scale},
	}
	bs.hammeredBrass.AddLatheY(cx, cz, botProf, 8, true, true)
}

// bzrkAddSpiceSack builds an open rolled-rim burlap sack overflowing with a conical spice mound.
func bzrkAddSpiceSack(bs *bzrkBuilderSet, cx, y0, cz, r, sackH, moundH float64, saffron bool) {
	prof := [][2]float64{
		{r * 0.86, y0},
		{r * 1.04, y0 + sackH*0.32},
		{r * 1.00, y0 + sackH*0.72},
		{r * 1.08, y0 + sackH*0.92},
		{r * 0.98, y0 + sackH},
	}
	bs.burlapWeave.AddLatheY(cx, cz, prof, 10, true, false)
	bs.burlapWeave.AddHollowRingY(cx, cz, y0+sackH*0.86, y0+sackH*1.02, r*1.08, r*0.86, 10)
	if saffron {
		bs.spiceSaffron.AddCylinderY(cx, cz, y0+sackH*0.90, y0+sackH+moundH, r*0.92, 0.01, 10)
	} else {
		bs.spiceTurmeric.AddCylinderY(cx, cz, y0+sackH*0.90, y0+sackH+moundH, r*0.92, 0.01, 10)
	}
}

// bzrkAddCopperSpiceBowl builds a hammered brass/copper bowl heaped with a vibrant conical spice mound.
func bzrkAddCopperSpiceBowl(bs *bzrkBuilderSet, cx, y0, cz, r, bowlH, moundH float64, saffron bool) {
	prof := [][2]float64{
		{r * 0.56, y0},
		{r * 0.92, y0 + bowlH*0.42},
		{r * 1.02, y0 + bowlH*0.88},
		{r * 1.08, y0 + bowlH},
	}
	bs.hammeredBrass.AddLatheY(cx, cz, prof, 12, true, false)
	bs.hammeredBrass.AddHollowRingY(cx, cz, y0+bowlH*0.84, y0+bowlH*1.02, r*1.08, r*0.90, 12)
	if saffron {
		bs.spiceSaffron.AddCylinderY(cx, cz, y0+bowlH*0.84, y0+bowlH+moundH, r*0.94, 0.008, 12)
	} else {
		bs.spiceTurmeric.AddCylinderY(cx, cz, y0+bowlH*0.84, y0+bowlH+moundH, r*0.94, 0.008, 12)
	}
}

// 1. spice-stall: striped linen awning over cedar stall packed with conical spice mounds in sacks & copper bowls.
func bzrkBuildSpiceStall(bs *bzrkBuilderSet, w, d, h float64, rng *bzrkRNG) {
	hw, hd := w*0.5, d*0.5
	plinthH := 0.08
	bs.sandstone.AddBox(-hw-0.06, hw+0.06, 0, plinthH, -hd-0.06, hd+0.06)

	// Carved cedar corner posts & counter frame.
	postR := 0.048
	frontPostH := h * 0.78
	backPostH := h * 0.96
	for _, sx := range []float64{-hw + 0.10, hw - 0.10} {
		bs.cedarTimber.AddBox(sx-postR, sx+postR, plinthH, frontPostH, hd-0.18-postR, hd-0.18+postR)
		bs.cedarTimber.AddBox(sx-postR, sx+postR, plinthH, backPostH, -hd+0.12-postR, -hd+0.12+postR)
		// Decorative brass collar rings on front posts
		bs.hammeredBrass.AddBox(sx-postR-0.008, sx+postR+0.008, frontPostH-0.12, frontPostH-0.06, hd-0.18-postR-0.008, hd-0.18+postR+0.008)
		// Diagonal roof rafters
		bs.cedarTimber.AddTubeBetween(
			[3]float64{sx, backPostH - 0.04, -hd + 0.12},
			[3]float64{sx, frontPostH - 0.04, hd + 0.08},
			0.036, 0.036, 6,
		)
	}

	// Horizontal roof purlins
	bs.cedarTimber.AddBox(-hw+0.02, hw-0.02, backPostH-0.08, backPostH, -hd+0.08, -hd+0.16)
	bs.cedarTimber.AddBox(-hw+0.02, hw-0.02, frontPostH-0.08, frontPostH, hd-0.22, hd-0.14)

	// Counter cabinet body with glazed-tile decorative front inset panels
	counterH := 0.78
	bs.cedarTimber.AddBox(-hw+0.08, hw-0.08, plinthH, counterH, -hd+0.12, hd-0.26)
	// Front decorative glazed-tile panel insets
	panelCount := 4
	panelSpan := (w - 0.36) / float64(panelCount)
	for i := 0; i < panelCount; i++ {
		px0 := -hw + 0.20 + float64(i)*panelSpan
		px1 := px0 + panelSpan - 0.08
		bs.glazedTile.AddBox(px0, px1, plinthH+0.12, counterH-0.12, hd-0.26, hd-0.23)
	}
	// Stepped display shelves on the counter
	bs.cedarTimber.AddBox(-hw+0.04, hw-0.04, counterH, counterH+0.05, -hd+0.10, hd-0.20)
	bs.cedarTimber.AddBox(-hw+0.12, hw-0.12, counterH+0.05, counterH+0.24, -hd+0.14, -hd+0.68)
	// Back slatted display rack
	for row := 0; row < 2; row++ {
		sy := counterH + 0.52 + float64(row)*0.34
		bs.cedarTimber.AddBox(-hw+0.14, hw-0.14, sy, sy+0.04, -hd+0.14, -hd+0.36)
	}

	// Striped linen awning roof with scalloped hanging valance
	stripes := 8
	stripeW := (w + 0.16) / float64(stripes)
	zBack, yBack := -hd-0.04, backPostH+0.05
	zFront, yFront := hd+0.16, frontPostH-0.08
	roofN := bzrkNormalize3(bzrkCross3(
		[3]float64{1, 0, 0},
		[3]float64{0, yBack - yFront, zBack - zFront},
	))
	for i := 0; i < stripes; i++ {
		x0 := -hw - 0.08 + float64(i)*stripeW
		x1 := x0 + stripeW
		target := &bs.linenPrimary
		if i%2 == 1 {
			target = &bs.linenAccent
		}
		// Sloped awning strip (top + underside thickness)
		target.AddQuad(
			[3]float64{x0, yFront, zFront},
			[3]float64{x1, yFront, zFront},
			[3]float64{x1, yBack, zBack},
			[3]float64{x0, yBack, zBack},
			roofN,
		)
		// Hanging scalloped front valance flap
		valDrop := 0.22 + 0.04*float64(i%2)
		target.AddQuad(
			[3]float64{x0, yFront - valDrop, zFront},
			[3]float64{x1, yFront - valDrop, zFront},
			[3]float64{x1, yFront, zFront},
			[3]float64{x0, yFront, zFront},
			[3]float64{0, 0, 1},
		)
	}

	// Front row of 5 burlap spice sacks resting on the sandstone plinth
	sackCount := 5
	for i := 0; i < sackCount; i++ {
		t := (float64(i)+0.5)/float64(sackCount) - 0.5
		sx := t * (w - 0.52)
		sz := hd - 0.08 + rng.RangeF(-0.03, 0.03)
		sr := 0.15 + rng.RangeF(-0.015, 0.015)
		sh := 0.36 + rng.RangeF(-0.03, 0.04)
		mh := 0.16 + rng.RangeF(-0.02, 0.03)
		bzrkAddSpiceSack(bs, sx, plinthH, sz, sr, sh, mh, i%2 == 0)
	}

	// Upper counter row of 5 hammered copper bowls overflowing with conical spices
	bowlCount := 5
	for i := 0; i < bowlCount; i++ {
		t := (float64(i)+0.5)/float64(bowlCount) - 0.5
		bx := t * (w - 0.54)
		bz := -hd + 0.42 + rng.RangeF(-0.02, 0.02)
		br := 0.145 + rng.RangeF(-0.01, 0.01)
		bzrkAddCopperSpiceBowl(bs, bx, counterH+0.24, bz, br, 0.11, 0.17+rng.RangeF(-0.02, 0.02), i%2 == 1)
	}

	// Lower counter row of 4 smaller brass bowls
	for i := 0; i < 4; i++ {
		t := (float64(i)+0.5)/4.0 - 0.5
		bx := t * (w - 0.62)
		bz := 0.12 + rng.RangeF(-0.02, 0.02)
		bzrkAddCopperSpiceBowl(bs, bx, counterH+0.05, bz, 0.13, 0.095, 0.14, i%2 == 0)
	}

	// Small clay spice jars on the rear rack
	for i := 0; i < 4; i++ {
		t := (float64(i)+0.5)/4.0 - 0.5
		jx := t * (w - 0.70)
		jy := counterH + 0.56
		jz := -hd + 0.25
		bs.terracotta.AddCylinderY(jx, jz, jy, jy+0.20, 0.06, 0.045, 8)
		bs.hammeredBrass.AddCylinderY(jx, jz, jy+0.20, jy+0.23, 0.048, 0.048, 8)
	}

	// Hanging Moroccan lantern from front-right awning beam
	bzrkAddMoroccanLantern(bs, hw-0.24, frontPostH-0.06, hd-0.14, 0.16, 0.82)
}

// 2. carpet-loom: upright timber weaving frame with patterned Persian rug drape and rolled carpet stacks.
func bzrkBuildCarpetLoom(bs *bzrkBuilderSet, w, d, h float64, rng *bzrkRNG) {
	hw := w * 0.5
	postX := hw - 0.16
	footH := 0.09

	// Wide stabilizing timber foot skids & cross-braces
	for _, sx := range []float64{-postX, postX} {
		bs.cedarTimber.AddBox(sx-0.07, sx+0.07, 0, footH, -d*0.42, d*0.42)
		// Upright main loom post
		bs.cedarTimber.AddBox(sx-0.055, sx+0.055, footH, h-0.08, -0.055, 0.055)
		// Angled rear stabilizing strut
		bs.cedarTimber.AddTubeBetween(
			[3]float64{sx, footH + 0.02, -d * 0.36},
			[3]float64{sx, h * 0.42, -0.04},
			0.032, 0.032, 6,
		)
		// Brass finial cap on top of post
		bs.hammeredBrass.AddCylinderY(sx, 0, h-0.08, h, 0.062, 0.028, 8)
	}

	// Top header beam, upper warp roller, heddle bar, and lower cloth beam
	bs.cedarTimber.AddBox(-postX-0.08, postX+0.08, h-0.22, h-0.11, -0.065, 0.065)
	bs.cedarTimber.AddTubeBetween([3]float64{-postX, h - 0.34, 0}, [3]float64{postX, h - 0.34, 0}, 0.052, 0.052, 10)
	bs.cedarTimber.AddTubeBetween([3]float64{-postX, h * 0.56, 0.04}, [3]float64{postX, h * 0.56, 0.04}, 0.028, 0.028, 8)
	bs.cedarTimber.AddTubeBetween([3]float64{-postX, 0.38, 0}, [3]float64{postX, 0.38, 0}, 0.052, 0.052, 10)

	// Wrought-iron tension crank & ratchet wheel on right upright
	bs.wroughtIron.AddCylinderY(postX+0.07, 0, 0.32, 0.44, 0.085, 0.085, 10)
	bs.wroughtIron.AddTubeBetween([3]float64{postX + 0.08, 0.38, 0}, [3]float64{postX + 0.22, 0.38, 0.06}, 0.016, 0.016, 6)
	bs.wroughtIron.AddTubeBetween([3]float64{postX + 0.22, 0.38, 0.06}, [3]float64{postX + 0.22, 0.52, 0.06}, 0.016, 0.016, 6)

	// Vertical burlap warp threads in the unwoven upper section
	rugW := (postX - 0.14) * 2.0
	weaveLineY := h * 0.66
	for i := 0; i < 11; i++ {
		tx := -rugW*0.48 + rugW*0.96*float64(i)/10.0
		bs.burlapWeave.AddCylinderY(tx, 0.005, weaveLineY, h-0.34, 0.006, 0.006, 5)
	}

	// Woven Persian rug hanging from weaveLineY down to lower beam and draping forward onto the ground
	rugHalfW := rugW * 0.5
	bs.linenPrimary.AddBox(-rugHalfW, rugHalfW, 0.38, weaveLineY, -0.012, 0.014)
	// Decorative border strips (accent) & central cobalt/turquoise medallion
	border := 0.14
	bs.linenAccent.AddBox(-rugHalfW+0.02, -rugHalfW+border, 0.40, weaveLineY-0.02, -0.016, 0.018)
	bs.linenAccent.AddBox(rugHalfW-border, rugHalfW-0.02, 0.40, weaveLineY-0.02, -0.016, 0.018)
	bs.linenAccent.AddBox(-rugHalfW+0.02, rugHalfW-0.02, 0.40, 0.40+border, -0.016, 0.018)
	bs.linenAccent.AddBox(-rugHalfW+0.02, rugHalfW-0.02, weaveLineY-border, weaveLineY-0.02, -0.016, 0.018)
	// Central geometric medallion in glazed-tile indigo/turquoise + gold accent core
	medY := 0.5 * (0.40 + weaveLineY)
	bs.glazedTile.AddBox(-0.26, 0.26, medY-0.28, medY+0.28, -0.019, 0.021)
	bs.linenAccent.AddBox(-0.13, 0.13, medY-0.14, medY+0.14, -0.022, 0.024)

	// Draped lower apron of the rug extending forward over the floor
	bs.linenPrimary.AddBox(-rugHalfW, rugHalfW, 0.004, 0.028, 0.04, d*0.46)
	bs.linenAccent.AddBox(-rugHalfW+0.04, rugHalfW-0.04, 0.006, 0.032, d*0.36, d*0.44)

	// Stack of 4 rolled carpets resting on the left-front base
	rolls := [][5]float64{
		{-hw + 0.44, 0.10, d * 0.26, 0.10, 0.88},
		{-hw + 0.48, 0.10, d * 0.04, 0.095, 0.84},
		{-hw + 0.46, 0.27, d * 0.15, 0.092, 0.82},
		{hw - 0.44, 0.10, d * 0.22, 0.105, 0.78},
	}
	for i, rl := range rolls {
		rx, ry, rz, rad, length := rl[0], rl[1], rl[2], rl[3], rl[4]
		yaw := rng.RangeF(-0.12, 0.12)
		dx := 0.5 * length * math.Cos(yaw)
		dz := 0.5 * length * math.Sin(yaw)
		p0 := [3]float64{rx - dx, ry, rz - dz}
		p1 := [3]float64{rx + dx, ry, rz + dz}
		if i%2 == 0 {
			bs.linenPrimary.AddTubeBetween(p0, p1, rad, rad, 10)
			bs.linenAccent.AddTubeBetween(
				[3]float64{rx - dx*0.92, ry, rz - dz*0.92},
				[3]float64{rx - dx*0.76, ry, rz - dz*0.76},
				rad*1.04, rad*1.04, 10,
			)
		} else {
			bs.linenAccent.AddTubeBetween(p0, p1, rad, rad, 10)
			bs.glazedTile.AddTubeBetween(
				[3]float64{rx + dx*0.72, ry, rz + dz*0.72},
				[3]float64{rx + dx*0.90, ry, rz + dz*0.90},
				rad*1.04, rad*1.04, 10,
			)
		}
	}

	// Woven reed yarn basket on right side with dyed wool cones
	bx, bz := hw-0.36, -d*0.18
	bzrkAddSpiceSack(bs, bx, 0, bz, 0.17, 0.28, 0.10, true)
	bzrkAddSpiceSack(bs, bx-0.28, 0, bz+0.12, 0.13, 0.22, 0.09, false)
}

// 3. brass-lamp-stand: arched wrought-iron souk display tree hung with pierced glowing brass Moroccan lanterns.
func bzrkBuildBrassLampStand(bs *bzrkBuilderSet, w, d, h float64, rng *bzrkRNG) {
	baseR := min(w, d) * 0.34
	// Stepped octagonal sandstone & glazed-tile plinth base
	bs.sandstone.AddCylinderY(0, 0, 0, 0.12, baseR, baseR*0.92, 8)
	bs.glazedTile.AddCylinderY(0, 0, 0.12, 0.20, baseR*0.80, baseR*0.74, 8)
	bs.hammeredBrass.AddCylinderY(0, 0, 0.20, 0.25, baseR*0.58, baseR*0.44, 8)

	// Central wrought-iron tree trunk with decorative brass collars
	trunkTop := h - 0.14
	bs.wroughtIron.AddCylinderY(0, 0, 0.22, trunkTop, 0.044, 0.026, 10)
	for _, fy := range []float64{0.68, 1.24, 1.72} {
		bs.hammeredBrass.AddCylinderY(0, 0, fy-0.025, fy+0.025, 0.056, 0.056, 10)
	}
	// Top brass spire finial
	bs.hammeredBrass.AddCylinderY(0, 0, trunkTop, h, 0.038, 0.004, 8)

	// 4 upper sweeping arched iron arms + 4 staggered lower arms
	upperReach := min(w, d) * 0.44
	lowerReach := min(w, d) * 0.34
	for i := 0; i < 4; i++ {
		a := float64(i)*math.Pi*0.5 + 0.35 + rng.RangeF(-0.06, 0.06)
		ca, sa := math.Cos(a), math.Sin(a)
		// Upper arched arm in 3 tube segments
		p0 := [3]float64{0, h * 0.72, 0}
		p1 := [3]float64{upperReach * 0.48 * ca, h * 0.90, upperReach * 0.48 * sa}
		p2 := [3]float64{upperReach * 0.86 * ca, h * 0.93, upperReach * 0.86 * sa}
		p3 := [3]float64{upperReach * ca, h * 0.84, upperReach * sa}
		bs.wroughtIron.AddTubeBetween(p0, p1, 0.020, 0.017, 6)
		bs.wroughtIron.AddTubeBetween(p1, p2, 0.017, 0.015, 6)
		bs.wroughtIron.AddTubeBetween(p2, p3, 0.015, 0.012, 6)
		// Hang Moroccan lantern from outer tip
		chain := 0.14 + 0.07*float64(i%2)
		bzrkAddMoroccanLantern(bs, p3[0], p3[1], p3[2], chain, 0.92)

		// Staggered lower scrolled arm
		aLow := a + math.Pi*0.25
		cl, sl := math.Cos(aLow), math.Sin(aLow)
		q0 := [3]float64{0, h * 0.48, 0}
		q1 := [3]float64{lowerReach * 0.56 * cl, h * 0.63, lowerReach * 0.56 * sl}
		q2 := [3]float64{lowerReach * cl, h * 0.58, lowerReach * sl}
		bs.wroughtIron.AddTubeBetween(q0, q1, 0.018, 0.015, 6)
		bs.wroughtIron.AddTubeBetween(q1, q2, 0.015, 0.012, 6)
		bzrkAddMoroccanLantern(bs, q2[0], q2[1], q2[2], 0.10+0.05*float64((i+1)%2), 0.78)
	}
}

// 4. caravan-tent: ornate octagonal desert pavilion tent with central finial pole, braided guy ropes, layered rugs & cushions.
func bzrkBuildCaravanTent(bs *bzrkBuilderSet, w, d, h float64, rng *bzrkRNG) {
	radius := min(w, d) * 0.42
	eaveH := h * 0.58
	peakH := h * 0.88
	segs := 8

	// Layered octagonal desert rugs on the floor
	bs.linenPrimary.AddCylinderY(0, 0, 0, 0.022, radius*0.92, radius*0.92, 8)
	bs.linenAccent.AddCylinderY(0, 0, 0.022, 0.036, radius*0.74, radius*0.74, 8)
	bs.glazedTile.AddCylinderY(0, 0, 0.036, 0.044, radius*0.44, radius*0.44, 8)

	// Central carved cedar finial pole with hammered-brass top ornament
	bs.cedarTimber.AddCylinderY(0, 0, 0.04, peakH, 0.068, 0.054, 10)
	finialProf := [][2]float64{
		{0.056, peakH},
		{0.092, peakH + 0.07},
		{0.044, peakH + 0.14},
		{0.068, peakH + 0.22},
		{0.005, h},
	}
	bs.hammeredBrass.AddLatheY(0, 0, finialProf, 10, true, false)

	// 8 perimeter cedar tent posts, brass eave rings, guy ropes, stakes, and canopy gores
	peakPt := [3]float64{0, peakH, 0}
	for i := 0; i < segs; i++ {
		a0 := 2*math.Pi*float64(i)/float64(segs) + math.Pi/8.0
		a1 := 2*math.Pi*float64(i+1)/float64(segs) + math.Pi/8.0
		c0, s0 := math.Cos(a0), math.Sin(a0)
		c1, s1 := math.Cos(a1), math.Sin(a1)

		// Perimeter cedar post
		px, pz := radius*c0, radius*s0
		bs.cedarTimber.AddCylinderY(px, pz, 0, eaveH, 0.036, 0.032, 8)
		bs.hammeredBrass.AddCylinderY(px, pz, eaveH-0.06, eaveH+0.03, 0.044, 0.044, 8)

		// Braided guy rope from eave ring to ground stake
		stakeR := radius + 0.42 + rng.RangeF(-0.04, 0.04)
		sx, sz := stakeR*c0, stakeR*s0
		bs.burlapWeave.AddTubeBetween([3]float64{px, eaveH, pz}, [3]float64{sx, 0.08, sz}, 0.011, 0.011, 5)
		bs.cedarTimber.AddTubeBetween([3]float64{sx, 0, sz}, [3]float64{sx + 0.04*c0, 0.20, sz + 0.04*s0}, 0.018, 0.014, 5)

		// Octagonal roof gore with gentle sag at mid-span
		pE0 := [3]float64{radius * 1.04 * c0, eaveH, radius * 1.04 * s0}
		pE1 := [3]float64{radius * 1.04 * c1, eaveH, radius * 1.04 * s1}
		pM0 := [3]float64{radius * 0.52 * c0, 0.5*(eaveH+peakH) - 0.08, radius * 0.52 * s0}
		pM1 := [3]float64{radius * 0.52 * c1, 0.5*(eaveH+peakH) - 0.08, radius * 0.52 * s1}

		canopy := &bs.linenPrimary
		if i%2 == 1 {
			canopy = &bs.linenAccent
		}
		nTop := bzrkCross3(bzrkSub3(pM0, peakPt), bzrkSub3(pM1, peakPt))
		canopy.AddTri(peakPt, pM0, pM1, nTop)
		nLow := bzrkCross3(bzrkSub3(pE0, pM0), bzrkSub3(pE1, pM0))
		canopy.AddQuad(pM0, pE0, pE1, pM1, nLow)

		// Hanging scalloped eave valance
		valDrop := 0.24
		v0 := [3]float64{pE0[0], eaveH - valDrop, pE0[2]}
		v1 := [3]float64{pE1[0], eaveH - valDrop, pE1[2]}
		nVal := bzrkNormalize3([3]float64{c0 + c1, 0, s0 + s1})
		canopy.AddQuad(v0, v1, pE1, pE0, nVal)

		// Back & side draped curtains (leave front +Z entrance open)
		midSin := 0.5 * (s0 + s1)
		if midSin < 0.45 {
			cBot0 := [3]float64{radius * 0.96 * c0, 0.02, radius * 0.96 * s0}
			cBot1 := [3]float64{radius * 0.96 * c1, 0.02, radius * 0.96 * s1}
			canopy.AddQuad(cBot0, cBot1, pE1, pE0, nVal)
		}
	}

	// Interior floor cushions arranged around the central pole
	for i := 0; i < 4; i++ {
		a := float64(i)*math.Pi*0.5 + 0.65
		cx, cz := radius*0.48*math.Cos(a), radius*0.48*math.Sin(a)
		if i%2 == 0 {
			bs.linenAccent.addCushion(cx, 0.04, cz, 0.34, 0.16, 0.28, 5, 10)
		} else {
			bs.linenPrimary.addCushion(cx, 0.04, cz, 0.32, 0.16, 0.28, 5, 10)
		}
	}
	// Hanging interior brass lantern near entrance
	bzrkAddMoroccanLantern(bs, 0.36, eaveH+0.12, radius*0.46, 0.20, 0.85)
}

// 5. oasis-fountain: octagonal glazed-tile courtyard fountain with scalloped center spire and translucent turquoise pool.
func bzrkBuildOasisFountain(bs *bzrkBuilderSet, w, d, h float64, rng *bzrkRNG) {
	outerR := min(w, d) * 0.46
	stepH := 0.12
	wallH := 0.56

	// Wide octagonal stepped sandstone base plinth
	bs.sandstone.AddCylinderY(0, 0, 0, stepH, outerR, outerR*0.97, 8)

	// Octagonal glazed-tile fountain basin wall with sandstone coping rim & recessed floor
	basinR := outerR * 0.84
	innerR := basinR - 0.18
	bs.glazedTile.AddHollowRingY(0, 0, stepH, wallH-0.06, basinR, innerR, 8)
	bs.sandstone.AddHollowRingY(0, 0, wallH-0.06, wallH, basinR+0.04, innerR-0.02, 8)
	// Inner tiled basin floor
	bs.glazedTile.AddCylinderY(0, 0, stepH, stepH+0.08, innerR+0.01, innerR+0.01, 8)

	// Translucent turquoise oasis water surface with concentric ripples
	waterY := wallH - 0.10
	bs.oasisWater.addPolygonWater(0, waterY, 0, innerR-0.01, 0.012, rng.RangeF(0, 6.28), 5, 8)

	// Central scalloped sandstone & glazed-tile spire with twin catch basins & brass finial
	spireProf := [][2]float64{
		{0.34, stepH + 0.06},
		{0.28, waterY + 0.04},
		{0.20, waterY + 0.26},
		{0.38, waterY + 0.34},
		{0.42, waterY + 0.40},
		{0.18, waterY + 0.46},
		{0.14, waterY + 0.72},
		{0.24, waterY + 0.78},
		{0.26, waterY + 0.83},
		{0.10, waterY + 0.88},
	}
	bs.sandstone.AddLatheY(0, 0, spireProf, 8, true, true)
	// Glazed-tile mosaic bands on the spire
	bs.glazedTile.AddCylinderY(0, 0, waterY+0.08, waterY+0.24, 0.23, 0.21, 8)
	bs.glazedTile.AddCylinderY(0, 0, waterY+0.48, waterY+0.68, 0.165, 0.155, 8)
	// Upper hammered-brass finial spout
	spoutBase := waterY + 0.88
	spoutProf := [][2]float64{
		{0.10, spoutBase},
		{0.13, spoutBase + 0.06},
		{0.05, spoutBase + 0.14},
		{0.08, spoutBase + 0.20},
		{0.015, max(h, spoutBase+0.28)},
	}
	bs.hammeredBrass.AddLatheY(0, 0, spoutProf, 10, true, false)

	// 4 translucent arching water jets falling from the upper catch basin into the pool
	jetTopY := waterY + 0.80
	for i := 0; i < 4; i++ {
		a := float64(i)*math.Pi*0.5 + math.Pi*0.25
		ca, sa := math.Cos(a), math.Sin(a)
		p0 := [3]float64{0.22 * ca, jetTopY, 0.22 * sa}
		p1 := [3]float64{0.44 * ca, jetTopY - 0.12, 0.44 * sa}
		p2 := [3]float64{0.62 * ca, waterY + 0.22, 0.62 * sa}
		p3 := [3]float64{0.72 * ca, waterY - 0.01, 0.72 * sa}
		bs.oasisWater.AddTubeBetween(p0, p1, 0.016, 0.018, 6)
		bs.oasisWater.AddTubeBetween(p1, p2, 0.018, 0.020, 6)
		bs.oasisWater.AddTubeBetween(p2, p3, 0.020, 0.024, 6)
	}

	// 4 corner ornamental glazed-tile corner accents with brass finials on the coping rim
	for i := 0; i < 4; i++ {
		a := float64(i) * math.Pi * 0.5
		cx, cz := (basinR-0.06)*math.Cos(a), (basinR-0.06)*math.Sin(a)
		bs.hammeredBrass.AddCylinderY(cx, cz, wallH, wallH+0.09, 0.048, 0.014, 8)
	}
}

// 6. amphora-cluster: terracotta amphorae, glazed water jars, and woven baskets on a slatted timber pallet.
func bzrkBuildAmphoraCluster(bs *bzrkBuilderSet, w, d, h float64, rng *bzrkRNG) {
	hw, hd := w*0.5, d*0.5
	palletH := 0.11

	// Slatted cedar cargo pallet with runners & iron corner straps
	for _, rz := range []float64{-hd + 0.16, 0, hd - 0.16} {
		bs.cedarTimber.AddBox(-hw+0.04, hw-0.04, 0, 0.065, rz-0.05, rz+0.05)
	}
	slats := 7
	slatSpan := (d - 0.10) / float64(slats)
	for i := 0; i < slats; i++ {
		z0 := -hd + 0.05 + float64(i)*slatSpan
		z1 := z0 + slatSpan - 0.025
		bs.cedarTimber.AddBox(-hw, hw, 0.065, palletH, z0, z1)
	}
	// Wrought-iron corner straps
	for _, sx := range []float64{-hw + 0.04, hw - 0.04} {
		for _, sz := range []float64{-hd + 0.04, hd - 0.04} {
			bs.wroughtIron.AddBox(sx-0.045, sx+0.045, 0.055, palletH+0.008, sz-0.045, sz+0.045)
		}
	}

	addAmphora := func(cx, cz, scale, height float64, glazed bool) {
		y0 := palletH
		prof := [][2]float64{
			{0.10 * scale, y0},
			{0.17 * scale, y0 + height*0.18},
			{0.24 * scale, y0 + height*0.46},
			{0.21 * scale, y0 + height*0.68},
			{0.10 * scale, y0 + height*0.82},
			{0.095 * scale, y0 + height*0.92},
			{0.135 * scale, y0 + height},
		}
		target := &bs.terracotta
		if glazed {
			target = &bs.glazedTile
		}
		target.AddLatheY(cx, cz, prof, 12, true, false)
		target.AddHollowRingY(cx, cz, y0+height*0.92, y0+height*1.02, 0.138*scale, 0.088*scale, 12)
		if glazed {
			bs.hammeredBrass.AddHollowRingY(cx, cz, y0+height*0.80, y0+height*0.86, 0.118*scale, 0.092*scale, 12)
		}
		// Twin arched handles
		for _, side := range []float64{-1, 1} {
			p0 := [3]float64{cx + side*0.10*scale, y0 + height*0.88, cz}
			p1 := [3]float64{cx + side*0.24*scale, y0 + height*0.80, cz}
			p2 := [3]float64{cx + side*0.22*scale, y0 + height*0.60, cz}
			target.AddTubeBetween(p0, p1, 0.018*scale, 0.018*scale, 6)
			target.AddTubeBetween(p1, p2, 0.018*scale, 0.018*scale, 6)
		}
	}

	// 3 terracotta amphorae of varying heights
	addAmphora(-w*0.22, -d*0.16, 1.05, h*0.88, false)
	addAmphora(w*0.02, -d*0.24, 0.90, h*0.76, false)
	addAmphora(-w*0.30, d*0.20, 0.82, h*0.64, false)

	// 2 glazed ceramic water jars with brass neck collars
	addAmphora(w*0.26, -d*0.10, 0.96, h*0.82, true)
	addAmphora(w*0.04, d*0.14, 0.78, h*0.60, true)

	// 2 woven reed baskets overflowing with saffron & turmeric spices
	bzrkAddSpiceSack(bs, w*0.28, palletH, d*0.22+rng.RangeF(-0.02, 0.02), 0.19, 0.28, 0.12, true)
	bzrkAddSpiceSack(bs, -w*0.06, palletH, d*0.32+rng.RangeF(-0.02, 0.02), 0.15, 0.22, 0.10, false)
}

// 7. tea-lounge: low inlaid octagonal brass tea tray surrounded by tufted floor cushions, teapot & glowing lantern.
func bzrkBuildTeaLounge(bs *bzrkBuilderSet, w, d, h float64, rng *bzrkRNG) {
	radius := min(w, d) * 0.46

	// Layered woven Persian lounge carpet
	bs.linenPrimary.AddBox(-radius, radius, 0, 0.020, -radius*0.86, radius*0.86)
	bs.linenAccent.AddBox(-radius+0.12, radius-0.12, 0.020, 0.030, -radius*0.86+0.12, radius*0.86-0.12)
	bs.glazedTile.AddBox(-radius*0.58, radius*0.58, 0.030, 0.038, -radius*0.48, radius*0.48)

	// Low carved cedar folding table base
	tableH := 0.34
	trayR := 0.48
	for i := 0; i < 6; i++ {
		a := float64(i) * math.Pi / 3.0
		lx, lz := 0.34*math.Cos(a), 0.34*math.Sin(a)
		bs.cedarTimber.AddCylinderY(lx, lz, 0.035, tableH, 0.028, 0.024, 6)
		bs.cedarTimber.AddTubeBetween([3]float64{lx, 0.14, lz}, [3]float64{0, 0.18, 0}, 0.018, 0.018, 6)
	}

	// Wide inlaid octagonal hammered-brass tea tray
	bs.hammeredBrass.AddCylinderY(0, 0, tableH, tableH+0.032, trayR, trayR*1.04, 8)
	bs.hammeredBrass.AddHollowRingY(0, 0, tableH+0.032, tableH+0.068, trayR*1.04, trayR*0.95, 8)
	bs.glazedTile.AddCylinderY(0, 0, tableH+0.032, tableH+0.040, trayR*0.56, trayR*0.56, 8)

	// Traditional Moroccan brass teapot on tray
	potY := tableH + 0.04
	potProf := [][2]float64{
		{0.075, potY},
		{0.115, potY + 0.07},
		{0.110, potY + 0.14},
		{0.056, potY + 0.20},
		{0.078, potY + 0.23},
		{0.052, potY + 0.28},
		{0.010, potY + 0.34},
	}
	bs.hammeredBrass.AddLatheY(-0.04, -0.02, potProf, 10, true, true)
	// Curved teapot spout & handle
	bs.hammeredBrass.AddTubeBetween([3]float64{0.06, potY + 0.09, -0.02}, [3]float64{0.17, potY + 0.21, -0.02}, 0.016, 0.009, 6)
	propkit.Handle([]propkit.Vec{{-0.095, potY + 0.18, -0.02}, {-0.20, potY + 0.13, -0.02}, {-0.14, potY + 0.06, -0.02}}, 6, 8, 0.012, 0.012, 0.4).AppendTo(&bs.hammeredBrass.Pos, &bs.hammeredBrass.Nrm, &bs.hammeredBrass.Uv, &bs.hammeredBrass.Idx)

	// 4 small tea glasses with turquoise tint & gilded brass rims
	for i := 0; i < 4; i++ {
		a := float64(i)*math.Pi*0.42 - 0.55
		gx, gz := 0.25*math.Cos(a), 0.25*math.Sin(a)
		bs.oasisWater.AddCylinderY(gx, gz, potY, potY+0.085, 0.026, 0.032, 8)
		bs.hammeredBrass.AddHollowRingY(gx, gz, potY+0.075, potY+0.090, 0.034, 0.027, 8)
	}
	// Small saffron/date treat bowl
	bzrkAddCopperSpiceBowl(bs, 0.06, potY, 0.24, 0.085, 0.045, 0.04, true)

	// 5 tufted floor cushions arranged radially around the tea tray
	for i := 0; i < 5; i++ {
		a := 2*math.Pi*float64(i)/5.0 + 0.25 + rng.RangeF(-0.05, 0.05)
		cx, cz := radius*0.68*math.Cos(a), radius*0.68*math.Sin(a)
		switch i % 3 {
		case 0:
			bs.linenPrimary.addCushion(cx, 0.03, cz, 0.34, 0.17, 0.29, 5, 10)
		case 1:
			bs.linenAccent.addCushion(cx, 0.03, cz, 0.33, 0.17, 0.28, 5, 10)
		default:
			bs.glazedTile.addCushion(cx, 0.03, cz, 0.32, 0.16, 0.28, 5, 10)
		}
	}

	// Standing wrought-iron shepherd's hook holding a glowing Moroccan brass lantern beside the lounge
	lx, lz := radius*0.76, -radius*0.52
	bs.wroughtIron.AddCylinderY(lx, lz, 0.02, h*0.92, 0.022, 0.018, 6)
	bs.wroughtIron.AddTubeBetween([3]float64{lx, h * 0.92, lz}, [3]float64{lx - 0.22, h * 0.98, lz + 0.12}, 0.016, 0.014, 6)
	bzrkAddMoroccanLantern(bs, lx-0.22, h*0.98, lz+0.12, 0.10, 0.88)
}

// 8. grand-bazaar: curated desert souk plaza vignette combining spice stall, carpet loom, brass lamp stand, oasis fountain, and amphora cluster.
func bzrkBuildGrandBazaar(bs *bzrkBuilderSet, w, d, h float64, rng *bzrkRNG) {
	hw, hd := w*0.5, d*0.5
	plazaH := 0.14

	// Paved desert sandstone plaza terrace with inlaid glazed-tile border mosaic
	bs.sandstone.AddBox(-hw, hw, 0, plazaH, -hd, hd)
	bs.glazedTile.AddBox(-hw+0.36, hw-0.36, plazaH-0.01, plazaH+0.012, -hd+0.36, -hd+0.56)
	bs.glazedTile.AddBox(-hw+0.36, hw-0.36, plazaH-0.01, plazaH+0.012, hd-0.56, hd-0.36)
	bs.glazedTile.AddBox(-hw+0.36, -hw+0.56, plazaH-0.01, plazaH+0.012, -hd+0.56, hd-0.56)
	bs.glazedTile.AddBox(hw-0.56, hw-0.36, plazaH-0.01, plazaH+0.012, -hd+0.56, hd-0.56)

	// Rear desert sandstone souk archway backdrop wall
	wallH := h * 0.88
	bs.sandstone.AddBox(-hw+0.20, -1.65, plazaH, wallH, -hd+0.15, -hd+0.55)
	bs.sandstone.AddBox(1.65, hw-0.20, plazaH, wallH, -hd+0.15, -hd+0.55)
	bs.sandstone.AddBox(-1.80, 1.80, wallH-0.55, wallH+0.18, -hd+0.12, -hd+0.58)
	bs.glazedTile.AddBox(-1.60, 1.60, wallH-0.42, wallH-0.12, -hd+0.56, -hd+0.60)
	// Decorative crenellations along top of souk wall
	for i := -4; i <= 4; i++ {
		cx := float64(i) * (w * 0.105)
		bs.sandstone.AddBox(cx-0.22, cx+0.22, wallH, wallH+0.26, -hd+0.16, -hd+0.54)
	}

	placeSub := func(dx, dy, dz, yaw float64, fn func(sub *bzrkBuilderSet)) {
		var sub bzrkBuilderSet
		fn(&sub)
		bzrkAppendSet(bs, &sub, dx, dy, dz, yaw)
	}

	// 1. Central octagonal oasis fountain anchoring the plaza
	placeSub(0, plazaH, 0.15, 0, func(sub *bzrkBuilderSet) {
		bzrkBuildOasisFountain(sub, 2.75, 2.75, 1.60, rng)
	})

	// 2. Spice stall along the left side facing into the souk plaza
	placeSub(-hw+1.55, plazaH, -0.55, math.Pi*0.48, func(sub *bzrkBuilderSet) {
		bzrkBuildSpiceStall(sub, 2.65, 1.70, 2.45, rng)
	})

	// 3. Carpet loom angled on the rear-right side
	placeSub(hw-1.75, plazaH, -hd+2.15, -0.45, func(sub *bzrkBuilderSet) {
		bzrkBuildCarpetLoom(sub, 2.10, 1.20, 2.35, rng)
	})

	// 4. Brass Moroccan lamp stands illuminating the plaza entrance & rear archway
	placeSub(hw-1.35, plazaH, hd-1.65, 0.25, func(sub *bzrkBuilderSet) {
		bzrkBuildBrassLampStand(sub, 1.30, 1.30, 2.30, rng)
	})
	placeSub(-1.95, plazaH, -hd+1.35, -0.30, func(sub *bzrkBuilderSet) {
		bzrkBuildBrassLampStand(sub, 1.25, 1.25, 2.25, rng)
	})

	// 5. Amphora cluster beside the front-left corner of the spice stall
	placeSub(-hw+1.65, plazaH, hd-1.60, 0.35, func(sub *bzrkBuilderSet) {
		bzrkBuildAmphoraCluster(sub, 1.90, 1.55, 1.35, rng)
	})

	// 6. Inviting tea lounge set near the right-center courtyard
	placeSub(hw-1.95, plazaH, 0.75, -0.35, func(sub *bzrkBuilderSet) {
		bzrkBuildTeaLounge(sub, 2.20, 2.20, 1.00, rng)
	})
}

// BuildBazaar generates a procedural desert oasis bazaar, souk, or caravan market prop
// or plaza vignette aligned flush to Y = 0 with deterministic geometry, UVs, outward
// unit normals, tangents, and rich multi-material PBR slots.
func BuildBazaar(opts BazaarOptions) (*scenemodel.Built, BazaarReport, error) {
	norm, err := bzrkResolveOptions(opts)
	if err != nil {
		return nil, BazaarReport{}, err
	}

	rng := bzrkNewRNG(norm.seed)
	var bs bzrkBuilderSet

	switch norm.preset {
	case BazaarTypeSpiceStall:
		bzrkBuildSpiceStall(&bs, norm.defDims.Width, norm.defDims.Depth, norm.defDims.Height, rng)
	case BazaarTypeCarpetLoom:
		bzrkBuildCarpetLoom(&bs, norm.defDims.Width, norm.defDims.Depth, norm.defDims.Height, rng)
	case BazaarTypeBrassLampStand:
		bzrkBuildBrassLampStand(&bs, norm.defDims.Width, norm.defDims.Depth, norm.defDims.Height, rng)
	case BazaarTypeCaravanTent:
		bzrkBuildCaravanTent(&bs, norm.defDims.Width, norm.defDims.Depth, norm.defDims.Height, rng)
	case BazaarTypeOasisFountain:
		bzrkBuildOasisFountain(&bs, norm.defDims.Width, norm.defDims.Depth, norm.defDims.Height, rng)
	case BazaarTypeAmphoraCluster:
		bzrkBuildAmphoraCluster(&bs, norm.defDims.Width, norm.defDims.Depth, norm.defDims.Height, rng)
	case BazaarTypeTeaLounge:
		bzrkBuildTeaLounge(&bs, norm.defDims.Width, norm.defDims.Depth, norm.defDims.Height, rng)
	case BazaarTypeGrandBazaar:
		bzrkBuildGrandBazaar(&bs, norm.defDims.Width, norm.defDims.Depth, norm.defDims.Height, rng)
	}

	sx := norm.width / norm.defDims.Width
	sy := norm.height / norm.defDims.Height
	sz := norm.depth / norm.defDims.Depth

	minY, _ := bzrkBoundsY(&bs)
	dy := 0.0
	if !math.IsInf(minY, 0) {
		dy = -minY * sy
	}
	for _, b := range bzrkAllBuilders(&bs) {
		b.ScaleShift(sx, sy, sz, dy)
	}

	pal := norm.palette
	type bzrkSlot struct {
		name    string
		builder *bzrkMeshBuilder
		mat     bzrkMatDef
	}
	slots := []bzrkSlot{
		{name: "sandstone", builder: &bs.sandstone, mat: pal.sandstone},
		{name: "glazed_tile", builder: &bs.glazedTile, mat: pal.glazedTile},
		{name: "cedar_timber", builder: &bs.cedarTimber, mat: pal.cedarTimber},
		{name: "linen_primary", builder: &bs.linenPrimary, mat: pal.linenPrimary},
		{name: "linen_accent", builder: &bs.linenAccent, mat: pal.linenAccent},
		{name: "hammered_brass", builder: &bs.hammeredBrass, mat: pal.hammeredBrass},
		{name: "wrought_iron", builder: &bs.wroughtIron, mat: pal.wroughtIron},
		{name: "terracotta", builder: &bs.terracotta, mat: pal.terracotta},
		{name: "burlap_weave", builder: &bs.burlapWeave, mat: pal.burlapWeave},
		{name: "spice_saffron", builder: &bs.spiceSaffron, mat: pal.spiceSaffron},
		{name: "spice_turmeric", builder: &bs.spiceTurmeric, mat: pal.spiceTurmeric},
		{name: "oasis_water", builder: &bs.oasisWater, mat: pal.oasisWater},
		{name: "lantern_glow", builder: &bs.lanternGlow, mat: pal.lanternGlow},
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
			return nil, BazaarReport{}, fmt.Errorf("scene: bazaar %s %s tangents: %w", norm.preset, sl.name, err)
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
		return nil, BazaarReport{}, fmt.Errorf("scene: bazaar %q produced no geometry", norm.preset)
	}

	nodeName := "bazaar_" + strings.ReplaceAll(norm.preset, "-", "_")
	layerRoot := scene3d.NewNode("main")
	meshNode := scene3d.NewNode(nodeName)
	if err := layerRoot.AddChild(meshNode); err != nil {
		return nil, BazaarReport{}, err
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

	report := BazaarReport{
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

// BuildBazaarSceneDoc builds an NSGo Game v4 SceneDoc showcasing the generated
// desert oasis bazaar GLB asset under warm souk lighting with hero camera framing.
func BuildBazaarSceneDoc(glbRelPath string, report BazaarReport) *sceneformat.SceneDoc {
	pal, ok := bzrkResolvePalette(report.Style)
	if !ok {
		pal, _ = bzrkResolvePalette(DefaultBazaarStyle)
	}

	cx := 0.5 * (report.Bounds.Min[0] + report.Bounds.Max[0])
	cy := 0.5 * (report.Bounds.Min[1] + report.Bounds.Max[1])
	cz := 0.5 * (report.Bounds.Min[2] + report.Bounds.Max[2])

	spanX := max(0.5, report.Bounds.Max[0]-report.Bounds.Min[0])
	spanY := max(0.5, report.Bounds.Max[1]-report.Bounds.Min[1])
	spanZ := max(0.5, report.Bounds.Max[2]-report.Bounds.Min[2])
	radius := 0.5 * math.Sqrt(spanX*spanX+spanY*spanY+spanZ*spanZ)
	dist := max(1.9, radius*2.55)

	az := 0.46
	el := 0.27
	camX := cx + dist*math.Sin(az)*math.Cos(el)
	camY := max(0.55, cy+dist*math.Sin(el))
	camZ := cz + dist*math.Cos(az)*math.Cos(el)
	camPitch, camYaw := bzrkLookAtEuler(camX, camY, camZ, cx, cy, cz)

	fov := float32(45)
	near := float32(0.05)
	far := float32(max(100.0, dist*12.0))

	ambInt := pal.ambInt
	iblInt := pal.iblInt
	expVal := pal.exposure
	fogDensity := pal.fogDensity
	fogMaxOp := float32(0.80)

	keyInt := pal.keyInt
	rimInt := pal.rimInt
	pointInt := pal.pointInt

	modelID := "bazaar_" + strings.ReplaceAll(report.Type, "-", "_")

	objects := []sceneformat.ObjectDoc{
		{
			ID:   "hero_cam",
			Name: "Hero Camera",
			X:    bzrkRoundF32(camX),
			Y:    bzrkRoundF32(camY),
			PosZ: bzrkRoundF32(camZ),
			RotX: bzrkRoundF32(camPitch),
			RotY: bzrkRoundF32(camYaw),
			Camera: &sceneformat.Camera3DDoc{
				FOV:     &fov,
				Near:    &near,
				Far:     &far,
				Current: true,
			},
		},
		{
			ID:   "bazaar_sun",
			Name: "Desert Sun Key",
			X:    bzrkRoundF32(cx - dist*0.72),
			Y:    bzrkRoundF32(cy + dist*1.15),
			PosZ: bzrkRoundF32(cz + dist*0.58),
			RotX: -0.76,
			RotY: -0.62,
			Light: &sceneformat.LightDoc{
				Kind:      sceneformat.LightDirectional,
				Color:     pal.keyHex,
				Intensity: &keyInt,
				Shadows:   true,
			},
		},
		{
			ID:   "bazaar_rim",
			Name: "Oasis Sky Rim",
			X:    bzrkRoundF32(cx + dist*0.78),
			Y:    bzrkRoundF32(cy + dist*0.52),
			PosZ: bzrkRoundF32(cz - dist*0.80),
			RotX: -0.34,
			RotY: 2.34,
			Light: &sceneformat.LightDoc{
				Kind:      sceneformat.LightDirectional,
				Color:     pal.rimHex,
				Intensity: &rimInt,
			},
		},
		{
			ID:   "souk_lantern",
			Name: "Moroccan Lantern Accent",
			X:    bzrkRoundF32(cx + spanX*0.24),
			Y:    bzrkRoundF32(max(0.75, spanY*0.52)),
			PosZ: bzrkRoundF32(cz + spanZ*0.28),
			Light: &sceneformat.LightDoc{
				Kind:      sceneformat.LightPoint,
				Color:     pal.pointHex,
				Intensity: &pointInt,
				Range:     bzrkRoundF32(max(5.0, radius*3.1)),
			},
		},
		{
			ID:    modelID,
			Name:  "Bazaar " + report.Type,
			Model: glbRelPath,
		},
	}

	return &sceneformat.SceneDoc{
		Version: sceneformat.CurrentVersion,
		Name:    "Desert Oasis Bazaar - " + report.Type,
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

// BuildBazaarSceneYAML builds, validates, and encodes the companion NSGo Game v4
// `.scene.yaml` for a generated desert oasis bazaar or souk market asset.
func BuildBazaarSceneYAML(glbRelPath string, report BazaarReport) ([]byte, error) {
	doc := BuildBazaarSceneDoc(glbRelPath, report)
	if err := sceneformat.Validate(doc); err != nil {
		return nil, fmt.Errorf("scene: validate bazaar scene: %w", err)
	}
	raw, err := sceneformat.Encode(doc)
	if err != nil {
		return nil, fmt.Errorf("scene: encode bazaar scene: %w", err)
	}
	return raw, nil
}

func bzrkLookAtEuler(cx, cy, cz, tx, ty, tz float64) (pitch, yaw float64) {
	dx, dy, dz := tx-cx, ty-cy, tz-cz
	dist := math.Sqrt(dx*dx + dy*dy + dz*dz)
	if dist < 1e-9 {
		return 0, 0
	}
	ux, uy, uz := dx/dist, dy/dist, dz/dist
	pitch = math.Asin(bzrkClamp(uy, -1, 1))
	yaw = math.Atan2(-ux, -uz)
	return pitch, yaw
}

func bzrkRoundF32(v float64) float32 {
	r := math.Round(v*10000) / 10000
	if r == 0 {
		return 0
	}
	return float32(r)
}
