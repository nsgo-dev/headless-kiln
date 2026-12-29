package scenevertex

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

// Supported procedural Mesoamerican jungle temple, overgrown ziggurat, and ancient relic prop presets for BuildJungle.
const (
	JungleTypeStepZiggurat  = "step-ziggurat"
	JungleTypeJaguarStatue  = "jaguar-statue"
	JungleTypeVinePillar    = "vine-pillar"
	JungleTypeSunAltar      = "sun-altar"
	JungleTypeRopeBridge    = "rope-bridge"
	JungleTypeStoneTotem    = "stone-totem"
	JungleTypeCenotePool    = "cenote-pool"
	JungleTypeJungleSanctum = "jungle-sanctum"
)

// Supported Mesoamerican jungle atmospheric and material styles for BuildJungle.
const (
	JungleStyleMossyMayan     = "mossy-mayan"
	JungleStyleGoldenEldorado = "golden-eldorado"
	JungleStyleObsidianAztec  = "obsidian-aztec"
	JungleStyleTwilightJade   = "twilight-jade"
)

// Default parameters for procedural jungle temple and ancient relic prop generation.
const (
	DefaultJungleType  = JungleTypeStepZiggurat
	DefaultJungleStyle = JungleStyleMossyMayan
	DefaultJungleSeed  = int64(1)
)

// JungleTypes returns all 8 supported jungle temple and relic preset names in canonical order.
func JungleTypes() []string {
	return []string{
		JungleTypeStepZiggurat,
		JungleTypeJaguarStatue,
		JungleTypeVinePillar,
		JungleTypeSunAltar,
		JungleTypeRopeBridge,
		JungleTypeStoneTotem,
		JungleTypeCenotePool,
		JungleTypeJungleSanctum,
	}
}

// JungleStyles returns all 4 supported jungle temple style names in canonical order.
func JungleStyles() []string {
	return []string{
		JungleStyleMossyMayan,
		JungleStyleGoldenEldorado,
		JungleStyleObsidianAztec,
		JungleStyleTwilightJade,
	}
}

// JungleOptions configures procedural Mesoamerican jungle temple, ziggurat, and ancient relic generation.
// Generated assets rest flush on Y = 0 with deterministic geometry, UVs, outward unit normals,
// tangents, and multi-material PBR slots.
type JungleOptions struct {
	Type   string  `json:"type,omitempty"`
	Style  string  `json:"style,omitempty"`
	Width  float64 `json:"width,omitempty"`
	Depth  float64 `json:"depth,omitempty"`
	Height float64 `json:"height,omitempty"`
	Seed   int64   `json:"seed,omitempty"`
}

// JungleReport summarizes a generated procedural jungle temple or ancient relic asset.
type JungleReport struct {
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

type jnglMatDef struct {
	color       math3d.Vec4
	roughness   float32
	metallic    float32
	emissive    math3d.Vec3
	alphaMode   render3d.AlphaMode
	doubleSided bool
}

type jnglPalette struct {
	weatheredLimestone jnglMatDef
	mossyStone         jnglMatDef
	carvedBasalt       jnglMatDef
	burnishedGold      jnglMatDef
	jadeInlay          jnglMatDef
	jungleFoliage      jnglMatDef
	lianaVine          jnglMatDef
	timberPlank        jnglMatDef
	hempRope           jnglMatDef
	cenoteWater        jnglMatDef
	jadeGlow           jnglMatDef
	brazierGlow        jnglMatDef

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

type jnglDefaults struct {
	Width  float64 `json:"-" yaml:"-" xml:"-"`
	Depth  float64 `json:"-" yaml:"-" xml:"-"`
	Height float64 `json:"-" yaml:"-" xml:"-"`
}

func jnglDefaultDims(preset string) (jnglDefaults, bool) {
	switch preset {
	case JungleTypeStepZiggurat:
		return jnglDefaults{Width: 9.60, Depth: 9.60, Height: 6.80}, true
	case JungleTypeJaguarStatue:
		return jnglDefaults{Width: 2.20, Depth: 3.10, Height: 2.45}, true
	case JungleTypeVinePillar:
		return jnglDefaults{Width: 1.85, Depth: 1.85, Height: 4.60}, true
	case JungleTypeSunAltar:
		return jnglDefaults{Width: 4.40, Depth: 4.40, Height: 2.15}, true
	case JungleTypeRopeBridge:
		return jnglDefaults{Width: 3.20, Depth: 10.40, Height: 2.85}, true
	case JungleTypeStoneTotem:
		return jnglDefaults{Width: 1.90, Depth: 1.90, Height: 5.20}, true
	case JungleTypeCenotePool:
		return jnglDefaults{Width: 6.80, Depth: 6.80, Height: 1.85}, true
	case JungleTypeJungleSanctum:
		return jnglDefaults{Width: 16.40, Depth: 17.60, Height: 7.40}, true
	default:
		return jnglDefaults{}, false
	}
}

func jnglResolvePalette(style string) (jnglPalette, bool) {
	switch style {
	case JungleStyleMossyMayan:
		return jnglPalette{
			weatheredLimestone: jnglMatDef{color: math3d.Vec4{X: 0.64, Y: 0.59, Z: 0.48, W: 1}, roughness: 0.84, metallic: 0.02},
			mossyStone:         jnglMatDef{color: math3d.Vec4{X: 0.30, Y: 0.42, Z: 0.24, W: 1}, roughness: 0.90, metallic: 0.01},
			carvedBasalt:       jnglMatDef{color: math3d.Vec4{X: 0.24, Y: 0.25, Z: 0.24, W: 1}, roughness: 0.72, metallic: 0.06},
			burnishedGold:      jnglMatDef{color: math3d.Vec4{X: 0.86, Y: 0.66, Z: 0.22, W: 1}, roughness: 0.28, metallic: 0.92},
			jadeInlay:          jnglMatDef{color: math3d.Vec4{X: 0.16, Y: 0.58, Z: 0.40, W: 1}, roughness: 0.24, metallic: 0.08},
			jungleFoliage:      jnglMatDef{color: math3d.Vec4{X: 0.14, Y: 0.38, Z: 0.15, W: 1}, roughness: 0.66, metallic: 0.01, doubleSided: true},
			lianaVine:          jnglMatDef{color: math3d.Vec4{X: 0.26, Y: 0.29, Z: 0.15, W: 1}, roughness: 0.82, metallic: 0.01},
			timberPlank:        jnglMatDef{color: math3d.Vec4{X: 0.38, Y: 0.27, Z: 0.18, W: 1}, roughness: 0.84, metallic: 0.02},
			hempRope:           jnglMatDef{color: math3d.Vec4{X: 0.66, Y: 0.55, Z: 0.36, W: 1}, roughness: 0.92, metallic: 0.01},
			cenoteWater:        jnglMatDef{color: math3d.Vec4{X: 0.10, Y: 0.64, Z: 0.62, W: 0.74}, roughness: 0.08, metallic: 0.04, alphaMode: render3d.AlphaBlend},
			jadeGlow:           jnglMatDef{color: math3d.Vec4{X: 0.34, Y: 0.95, Z: 0.68, W: 1}, roughness: 0.18, metallic: 0.05, emissive: math3d.Vec3{X: 0.85, Y: 2.80, Z: 1.65}},
			brazierGlow:        jnglMatDef{color: math3d.Vec4{X: 1.00, Y: 0.68, Z: 0.22, W: 1}, roughness: 0.22, metallic: 0.02, emissive: math3d.Vec3{X: 3.40, Y: 1.65, Z: 0.38}},

			skyZenith:  "#2b6a73",
			skyHorizon: "#a8c7a3",
			skyGround:  "#283823",
			ambientHex: "#7fa07d",
			fogHex:     "#94b592",
			keyHex:     "#fff0cc",
			rimHex:     "#82cbb4",
			pointHex:   "#ff9e44",
			ambInt:     0.58,
			iblInt:     0.72,
			keyInt:     2.35,
			rimInt:     0.85,
			pointInt:   2.40,
			fogDensity: 0.018,
			exposure:   1.05,
		}, true

	case JungleStyleGoldenEldorado:
		return jnglPalette{
			weatheredLimestone: jnglMatDef{color: math3d.Vec4{X: 0.78, Y: 0.64, Z: 0.42, W: 1}, roughness: 0.74, metallic: 0.04},
			mossyStone:         jnglMatDef{color: math3d.Vec4{X: 0.42, Y: 0.48, Z: 0.22, W: 1}, roughness: 0.84, metallic: 0.02},
			carvedBasalt:       jnglMatDef{color: math3d.Vec4{X: 0.34, Y: 0.27, Z: 0.20, W: 1}, roughness: 0.62, metallic: 0.12},
			burnishedGold:      jnglMatDef{color: math3d.Vec4{X: 0.96, Y: 0.76, Z: 0.24, W: 1}, roughness: 0.18, metallic: 0.96},
			jadeInlay:          jnglMatDef{color: math3d.Vec4{X: 0.12, Y: 0.68, Z: 0.56, W: 1}, roughness: 0.20, metallic: 0.10},
			jungleFoliage:      jnglMatDef{color: math3d.Vec4{X: 0.18, Y: 0.44, Z: 0.14, W: 1}, roughness: 0.62, metallic: 0.01, doubleSided: true},
			lianaVine:          jnglMatDef{color: math3d.Vec4{X: 0.34, Y: 0.32, Z: 0.16, W: 1}, roughness: 0.78, metallic: 0.02},
			timberPlank:        jnglMatDef{color: math3d.Vec4{X: 0.48, Y: 0.31, Z: 0.17, W: 1}, roughness: 0.76, metallic: 0.02},
			hempRope:           jnglMatDef{color: math3d.Vec4{X: 0.74, Y: 0.60, Z: 0.34, W: 1}, roughness: 0.88, metallic: 0.01},
			cenoteWater:        jnglMatDef{color: math3d.Vec4{X: 0.14, Y: 0.72, Z: 0.66, W: 0.70}, roughness: 0.06, metallic: 0.06, alphaMode: render3d.AlphaBlend},
			jadeGlow:           jnglMatDef{color: math3d.Vec4{X: 0.28, Y: 0.98, Z: 0.82, W: 1}, roughness: 0.16, metallic: 0.06, emissive: math3d.Vec3{X: 0.70, Y: 3.10, Z: 2.40}},
			brazierGlow:        jnglMatDef{color: math3d.Vec4{X: 1.00, Y: 0.82, Z: 0.32, W: 1}, roughness: 0.20, metallic: 0.04, emissive: math3d.Vec3{X: 3.90, Y: 2.35, Z: 0.52}},

			skyZenith:  "#346b88",
			skyHorizon: "#e6c387",
			skyGround:  "#3f3520",
			ambientHex: "#b89f72",
			fogHex:     "#d8be8f",
			keyHex:     "#ffe2a8",
			rimHex:     "#82d6c8",
			pointHex:   "#ffb84d",
			ambInt:     0.64,
			iblInt:     0.85,
			keyInt:     2.65,
			rimInt:     0.92,
			pointInt:   2.60,
			fogDensity: 0.012,
			exposure:   1.08,
		}, true

	case JungleStyleObsidianAztec:
		return jnglPalette{
			weatheredLimestone: jnglMatDef{color: math3d.Vec4{X: 0.38, Y: 0.36, Z: 0.35, W: 1}, roughness: 0.78, metallic: 0.05},
			mossyStone:         jnglMatDef{color: math3d.Vec4{X: 0.22, Y: 0.30, Z: 0.21, W: 1}, roughness: 0.86, metallic: 0.02},
			carvedBasalt:       jnglMatDef{color: math3d.Vec4{X: 0.11, Y: 0.11, Z: 0.13, W: 1}, roughness: 0.26, metallic: 0.22},
			burnishedGold:      jnglMatDef{color: math3d.Vec4{X: 0.84, Y: 0.50, Z: 0.20, W: 1}, roughness: 0.26, metallic: 0.90},
			jadeInlay:          jnglMatDef{color: math3d.Vec4{X: 0.14, Y: 0.48, Z: 0.34, W: 1}, roughness: 0.22, metallic: 0.10},
			jungleFoliage:      jnglMatDef{color: math3d.Vec4{X: 0.12, Y: 0.28, Z: 0.13, W: 1}, roughness: 0.68, metallic: 0.01, doubleSided: true},
			lianaVine:          jnglMatDef{color: math3d.Vec4{X: 0.22, Y: 0.20, Z: 0.14, W: 1}, roughness: 0.84, metallic: 0.01},
			timberPlank:        jnglMatDef{color: math3d.Vec4{X: 0.26, Y: 0.19, Z: 0.14, W: 1}, roughness: 0.82, metallic: 0.02},
			hempRope:           jnglMatDef{color: math3d.Vec4{X: 0.52, Y: 0.43, Z: 0.30, W: 1}, roughness: 0.90, metallic: 0.01},
			cenoteWater:        jnglMatDef{color: math3d.Vec4{X: 0.08, Y: 0.42, Z: 0.44, W: 0.76}, roughness: 0.09, metallic: 0.05, alphaMode: render3d.AlphaBlend},
			jadeGlow:           jnglMatDef{color: math3d.Vec4{X: 0.96, Y: 0.38, Z: 0.24, W: 1}, roughness: 0.20, metallic: 0.04, emissive: math3d.Vec3{X: 3.10, Y: 0.85, Z: 0.35}},
			brazierGlow:        jnglMatDef{color: math3d.Vec4{X: 1.00, Y: 0.44, Z: 0.14, W: 1}, roughness: 0.22, metallic: 0.02, emissive: math3d.Vec3{X: 4.10, Y: 1.20, Z: 0.22}},

			skyZenith:  "#2b1d24",
			skyHorizon: "#b46046",
			skyGround:  "#1d1818",
			ambientHex: "#765450",
			fogHex:     "#7d4a3f",
			keyHex:     "#ffaa72",
			rimHex:     "#c8786e",
			pointHex:   "#ff682c",
			ambInt:     0.44,
			iblInt:     0.58,
			keyInt:     2.20,
			rimInt:     0.95,
			pointInt:   2.90,
			fogDensity: 0.020,
			exposure:   1.02,
		}, true

	case JungleStyleTwilightJade:
		return jnglPalette{
			weatheredLimestone: jnglMatDef{color: math3d.Vec4{X: 0.44, Y: 0.49, Z: 0.50, W: 1}, roughness: 0.80, metallic: 0.03},
			mossyStone:         jnglMatDef{color: math3d.Vec4{X: 0.18, Y: 0.36, Z: 0.32, W: 1}, roughness: 0.86, metallic: 0.02},
			carvedBasalt:       jnglMatDef{color: math3d.Vec4{X: 0.16, Y: 0.24, Z: 0.26, W: 1}, roughness: 0.64, metallic: 0.08},
			burnishedGold:      jnglMatDef{color: math3d.Vec4{X: 0.78, Y: 0.68, Z: 0.34, W: 1}, roughness: 0.30, metallic: 0.88},
			jadeInlay:          jnglMatDef{color: math3d.Vec4{X: 0.18, Y: 0.74, Z: 0.58, W: 1}, roughness: 0.18, metallic: 0.12},
			jungleFoliage:      jnglMatDef{color: math3d.Vec4{X: 0.10, Y: 0.32, Z: 0.24, W: 1}, roughness: 0.64, metallic: 0.01, doubleSided: true},
			lianaVine:          jnglMatDef{color: math3d.Vec4{X: 0.18, Y: 0.26, Z: 0.22, W: 1}, roughness: 0.80, metallic: 0.01},
			timberPlank:        jnglMatDef{color: math3d.Vec4{X: 0.28, Y: 0.25, Z: 0.24, W: 1}, roughness: 0.82, metallic: 0.02},
			hempRope:           jnglMatDef{color: math3d.Vec4{X: 0.50, Y: 0.49, Z: 0.40, W: 1}, roughness: 0.90, metallic: 0.01},
			cenoteWater:        jnglMatDef{color: math3d.Vec4{X: 0.12, Y: 0.74, Z: 0.72, W: 0.72}, roughness: 0.06, metallic: 0.06, alphaMode: render3d.AlphaBlend},
			jadeGlow:           jnglMatDef{color: math3d.Vec4{X: 0.36, Y: 1.00, Z: 0.86, W: 1}, roughness: 0.14, metallic: 0.08, emissive: math3d.Vec3{X: 0.95, Y: 3.60, Z: 2.95}},
			brazierGlow:        jnglMatDef{color: math3d.Vec4{X: 0.46, Y: 0.96, Z: 0.66, W: 1}, roughness: 0.18, metallic: 0.04, emissive: math3d.Vec3{X: 1.25, Y: 3.20, Z: 1.80}},

			skyZenith:  "#122233",
			skyHorizon: "#386b72",
			skyGround:  "#111e22",
			ambientHex: "#4d7c7e",
			fogHex:     "#2e5960",
			keyHex:     "#a8d8e8",
			rimHex:     "#5cf0c8",
			pointHex:   "#4ef2b8",
			ambInt:     0.42,
			iblInt:     0.56,
			keyInt:     1.65,
			rimInt:     1.15,
			pointInt:   3.10,
			fogDensity: 0.024,
			exposure:   1.00,
		}, true

	default:
		return jnglPalette{}, false
	}
}

type jnglNormalized struct {
	preset  string
	style   string
	width   float64
	depth   float64
	height  float64
	defDims jnglDefaults
	seed    int64
	palette jnglPalette
}

func jnglNormalizeOptions(opts JungleOptions) (jnglNormalized, error) {
	preset := strings.ToLower(strings.TrimSpace(opts.Type))
	if preset == "" {
		preset = DefaultJungleType
	}
	defDims, ok := jnglDefaultDims(preset)
	if !ok {
		return jnglNormalized{}, fmt.Errorf("unknown jungle type %q (supported: %s)", opts.Type, strings.Join(JungleTypes(), ", "))
	}

	style := strings.ToLower(strings.TrimSpace(opts.Style))
	if style == "" {
		style = DefaultJungleStyle
	}
	pal, ok := jnglResolvePalette(style)
	if !ok {
		return jnglNormalized{}, fmt.Errorf("unknown jungle style %q (supported: %s)", opts.Style, strings.Join(JungleStyles(), ", "))
	}

	width := opts.Width
	if width < 0 || math.IsNaN(width) || math.IsInf(width, 0) {
		return jnglNormalized{}, fmt.Errorf("width must be > 0, got %v", opts.Width)
	}
	if width == 0 {
		width = defDims.Width
	}

	depth := opts.Depth
	if depth < 0 || math.IsNaN(depth) || math.IsInf(depth, 0) {
		return jnglNormalized{}, fmt.Errorf("depth must be > 0, got %v", opts.Depth)
	}
	if depth == 0 {
		depth = defDims.Depth
	}

	height := opts.Height
	if height < 0 || math.IsNaN(height) || math.IsInf(height, 0) {
		return jnglNormalized{}, fmt.Errorf("height must be > 0, got %v", opts.Height)
	}
	if height == 0 {
		height = defDims.Height
	}

	seed := opts.Seed
	if seed == 0 {
		seed = DefaultJungleSeed
	}

	return jnglNormalized{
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

// jnglRNG is a deterministic xorshift64* PRNG for repeatable procedural variation.
type jnglRNG struct {
	state uint64
}

func jnglNewRNG(seed int64) *jnglRNG {
	s := uint64(seed) ^ 0x9e3779b97f4a7c15
	if s == 0 {
		s = 0x517cc1b727220a95
	}
	return &jnglRNG{state: s}
}

func (r *jnglRNG) NextU64() uint64 {
	x := r.state
	x ^= x >> 12
	x ^= x << 25
	x ^= x >> 27
	r.state = x
	return x * 0x2545f4914f6cdd1d
}

func (r *jnglRNG) NextF() float64 {
	return float64(r.NextU64()>>11) / float64(uint64(1)<<53)
}

func (r *jnglRNG) RangeF(lo, hi float64) float64 {
	return lo + (hi-lo)*r.NextF()
}

// jnglMeshBuilder accumulates indexed triangle geometry with world-scale UVs and outward unit normals.
type jnglMeshBuilder struct {
	Pos []math3d.Vec3 `json:"-" yaml:"-" xml:"-"`
	Nrm []math3d.Vec3 `json:"-" yaml:"-" xml:"-"`
	Uv  []math3d.Vec2 `json:"-" yaml:"-" xml:"-"`
	Idx []uint32      `json:"-" yaml:"-" xml:"-"`
}

func jnglNormalize3(v [3]float64) [3]float64 {
	l := math.Sqrt(v[0]*v[0] + v[1]*v[1] + v[2]*v[2])
	if l < 1e-12 {
		return [3]float64{0, 1, 0}
	}
	return [3]float64{v[0] / l, v[1] / l, v[2] / l}
}

func jnglCross3(a, b [3]float64) [3]float64 {
	return [3]float64{
		a[1]*b[2] - a[2]*b[1],
		a[2]*b[0] - a[0]*b[2],
		a[0]*b[1] - a[1]*b[0],
	}
}

func jnglSub3(a, b [3]float64) [3]float64 {
	return [3]float64{a[0] - b[0], a[1] - b[1], a[2] - b[2]}
}

func jnglClamp(v, lo, hi float64) float64 {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

func jnglTriplanarUV(p, n [3]float64) math3d.Vec2 {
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

func (b *jnglMeshBuilder) AddVertex(p, n [3]float64, uv math3d.Vec2) uint32 {
	id := uint32(len(b.Pos))
	b.Pos = append(b.Pos, math3d.Vec3{X: float32(p[0]), Y: float32(p[1]), Z: float32(p[2])})
	b.Nrm = append(b.Nrm, math3d.Vec3{X: float32(n[0]), Y: float32(n[1]), Z: float32(n[2])})
	b.Uv = append(b.Uv, uv)
	return id
}

func (b *jnglMeshBuilder) AddTri(p0, p1, p2, n [3]float64) {
	nn := jnglNormalize3(n)
	i0 := b.AddVertex(p0, nn, jnglTriplanarUV(p0, nn))
	i1 := b.AddVertex(p1, nn, jnglTriplanarUV(p1, nn))
	i2 := b.AddVertex(p2, nn, jnglTriplanarUV(p2, nn))
	b.Idx = append(b.Idx, i0, i1, i2)
}

func (b *jnglMeshBuilder) AddQuad(p0, p1, p2, p3, n [3]float64) {
	nn := jnglNormalize3(n)
	i0 := b.AddVertex(p0, nn, jnglTriplanarUV(p0, nn))
	i1 := b.AddVertex(p1, nn, jnglTriplanarUV(p1, nn))
	i2 := b.AddVertex(p2, nn, jnglTriplanarUV(p2, nn))
	i3 := b.AddVertex(p3, nn, jnglTriplanarUV(p3, nn))
	b.Idx = append(b.Idx, i0, i1, i2, i0, i2, i3)
}

func (b *jnglMeshBuilder) AddBox(x0, x1, y0, y1, z0, z1 float64) {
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

// addFrustumBox emits a tapered rectangular frustum centered at (cx, cz) from y0 to y1.
func (b *jnglMeshBuilder) AddFrustumBox(cx, cz, y0, y1, wBot, dBot, wTop, dTop float64) {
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

	nF := jnglCross3(jnglSub3(b11, b01), jnglSub3(t01, b01))
	nB := jnglCross3(jnglSub3(b00, b10), jnglSub3(t10, b10))
	nR := jnglCross3(jnglSub3(b10, b11), jnglSub3(t11, b11))
	nL := jnglCross3(jnglSub3(b01, b00), jnglSub3(t00, b00))

	b.AddQuad(b01, b11, t11, t01, nF)
	b.AddQuad(b10, b00, t00, t10, nB)
	b.AddQuad(b11, b10, t10, t11, nR)
	b.AddQuad(b00, b01, t01, t00, nL)
}

func (b *jnglMeshBuilder) AddOrientedBox(center, size [3]float64, pitch, yaw, roll float64) {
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

func (b *jnglMeshBuilder) AddCylinderY(cx, cz, y0, y1, rBot, rTop float64, segs int) {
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

		n0 := jnglNormalize3([3]float64{c0, slope, s0})
		n1 := jnglNormalize3([3]float64{c1, slope, s1})

		if rBot > 1e-7 && rTop > 1e-7 {
			i0 := b.AddVertex(pb0, n0, jnglTriplanarUV(pb0, n0))
			i1 := b.AddVertex(pt0, n0, jnglTriplanarUV(pt0, n0))
			i2 := b.AddVertex(pt1, n1, jnglTriplanarUV(pt1, n1))
			i3 := b.AddVertex(pb1, n1, jnglTriplanarUV(pb1, n1))
			b.Idx = append(b.Idx, i0, i1, i2, i0, i2, i3)
		} else if rBot > 1e-7 {
			nm := jnglNormalize3([3]float64{0.5 * (c0 + c1), slope, 0.5 * (s0 + s1)})
			b.AddTri(pb0, pt0, pb1, nm)
		} else {
			nm := jnglNormalize3([3]float64{0.5 * (c0 + c1), slope, 0.5 * (s0 + s1)})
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

// addRingY emits a hollow annular ring (outer cylinder, inner cylinder, top and bottom faces) centered at (cx, cz).
func (b *jnglMeshBuilder) AddRingY(cx, cz, y0, y1, rInner, rOuter float64, segs int) {
	if y1 <= y0+1e-7 || rOuter <= rInner+1e-7 || rInner <= 1e-7 || segs < 3 {
		return
	}
	for i := range segs {
		a0 := 2.0 * math.Pi * float64(i) / float64(segs)
		a1 := 2.0 * math.Pi * float64(i+1) / float64(segs)
		c0, s0 := math.Cos(a0), math.Sin(a0)
		c1, s1 := math.Cos(a1), math.Sin(a1)
		cm, sm := math.Cos(0.5*(a0+a1)), math.Sin(0.5*(a0+a1))

		ob0 := [3]float64{cx + rOuter*c0, y0, cz + rOuter*s0}
		ob1 := [3]float64{cx + rOuter*c1, y0, cz + rOuter*s1}
		ot0 := [3]float64{cx + rOuter*c0, y1, cz + rOuter*s0}
		ot1 := [3]float64{cx + rOuter*c1, y1, cz + rOuter*s1}

		ib0 := [3]float64{cx + rInner*c0, y0, cz + rInner*s0}
		ib1 := [3]float64{cx + rInner*c1, y0, cz + rInner*s1}
		it0 := [3]float64{cx + rInner*c0, y1, cz + rInner*s0}
		it1 := [3]float64{cx + rInner*c1, y1, cz + rInner*s1}

		// Outer wall
		b.AddQuad(ob0, ot0, ot1, ob1, [3]float64{cm, 0, sm})
		// Inner wall
		b.AddQuad(ib1, it1, it0, ib0, [3]float64{-cm, 0, -sm})
		// Top annular face
		b.AddQuad(it0, it1, ot1, ot0, [3]float64{0, 1, 0})
		// Bottom annular face
		b.AddQuad(ob0, ob1, ib1, ib0, [3]float64{0, -1, 0})
	}
}

func (b *jnglMeshBuilder) AddCylinderSegment(p0, p1 [3]float64, r0, r1 float64, segs int) {
	axis := jnglSub3(p1, p0)
	length := math.Sqrt(axis[0]*axis[0] + axis[1]*axis[1] + axis[2]*axis[2])
	if length < 1e-7 || (r0 <= 1e-7 && r1 <= 1e-7) || segs < 3 {
		return
	}
	dir := [3]float64{axis[0] / length, axis[1] / length, axis[2] / length}
	up := [3]float64{0, 1, 0}
	if math.Abs(dir[1]) > 0.92 {
		up = [3]float64{1, 0, 0}
	}
	uAxis := jnglNormalize3(jnglCross3(up, dir))
	vAxis := jnglNormalize3(jnglCross3(dir, uAxis))
	slope := (r0 - r1) / length

	ringPt := func(base [3]float64, r, ang float64) ([3]float64, [3]float64) {
		ca, sa := math.Cos(ang), math.Sin(ang)
		rad := [3]float64{
			ca*uAxis[0] + sa*vAxis[0],
			ca*uAxis[1] + sa*vAxis[1],
			ca*uAxis[2] + sa*vAxis[2],
		}
		p := [3]float64{base[0] + r*rad[0], base[1] + r*rad[1], base[2] + r*rad[2]}
		n := jnglNormalize3([3]float64{rad[0] + slope*dir[0], rad[1] + slope*dir[1], rad[2] + slope*dir[2]})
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
			i0 := b.AddVertex(b0, nb0, jnglTriplanarUV(b0, nb0))
			i1 := b.AddVertex(b1, nb1, jnglTriplanarUV(b1, nb1))
			i2 := b.AddVertex(t1, nt1, jnglTriplanarUV(t1, nt1))
			i3 := b.AddVertex(t0, nt0, jnglTriplanarUV(t0, nt0))
			b.Idx = append(b.Idx, i0, i1, i2, i0, i2, i3)
		} else if r0 > 1e-7 {
			b.AddTri(b0, b1, t0, jnglCross3(jnglSub3(b1, b0), jnglSub3(t0, b0)))
		} else {
			b.AddTri(t0, b0, t1, jnglCross3(jnglSub3(b0, t0), jnglSub3(t1, t0)))
		}

		if r0 > 1e-7 {
			b.AddTri(p0, b1, b0, negDir)
		}
		if r1 > 1e-7 {
			b.AddTri(p1, t0, t1, dir)
		}
	}
}

func (b *jnglMeshBuilder) AddEllipsoid(cx, cy, cz, rx, ry, rz float64, rings, segs int) {
	if rx <= 1e-7 || ry <= 1e-7 || rz <= 1e-7 || rings < 2 || segs < 3 {
		return
	}
	pt := func(phi, theta float64) ([3]float64, [3]float64) {
		sp, cp := math.Sin(phi), math.Cos(phi)
		st, ct := math.Sin(theta), math.Cos(theta)
		p := [3]float64{cx + rx*sp*ct, cy + ry*cp, cz + rz*sp*st}
		n := jnglNormalize3([3]float64{(sp * ct) / rx, cp / ry, (sp * st) / rz})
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
				i0 := b.AddVertex(v00, n00, jnglTriplanarUV(v00, n00))
				i1 := b.AddVertex(v11, n11, jnglTriplanarUV(v11, n11))
				i2 := b.AddVertex(v10, n10, jnglTriplanarUV(v10, n10))
				b.Idx = append(b.Idx, i0, i1, i2)
			} else if r == rings-1 {
				i0 := b.AddVertex(v00, n00, jnglTriplanarUV(v00, n00))
				i1 := b.AddVertex(v01, n01, jnglTriplanarUV(v01, n01))
				i2 := b.AddVertex(v10, n10, jnglTriplanarUV(v10, n10))
				b.Idx = append(b.Idx, i0, i1, i2)
			} else {
				i0 := b.AddVertex(v00, n00, jnglTriplanarUV(v00, n00))
				i1 := b.AddVertex(v01, n01, jnglTriplanarUV(v01, n01))
				i2 := b.AddVertex(v11, n11, jnglTriplanarUV(v11, n11))
				i3 := b.AddVertex(v10, n10, jnglTriplanarUV(v10, n10))
				b.Idx = append(b.Idx, i0, i1, i2, i0, i2, i3)
			}
		}
	}
}

func (b *jnglMeshBuilder) Translate(dx, dy, dz float64) {
	fdx, fdy, fdz := float32(dx), float32(dy), float32(dz)
	for i := range b.Pos {
		b.Pos[i].X += fdx
		b.Pos[i].Y += fdy
		b.Pos[i].Z += fdz
	}
}

func (b *jnglMeshBuilder) RotateY(yaw float64) {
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

func (b *jnglMeshBuilder) InternalAppendFrom(src *jnglMeshBuilder) {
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

func (b *jnglMeshBuilder) ScaleShift(sx, sy, sz, dy float64) {
	invX, invY, invZ := 1.0/sx, 1.0/sy, 1.0/sz
	for i := range b.Pos {
		b.Pos[i].X = float32(float64(b.Pos[i].X) * sx)
		b.Pos[i].Y = float32(float64(b.Pos[i].Y)*sy + dy)
		b.Pos[i].Z = float32(float64(b.Pos[i].Z) * sz)

		n := jnglNormalize3([3]float64{
			float64(b.Nrm[i].X) * invX,
			float64(b.Nrm[i].Y) * invY,
			float64(b.Nrm[i].Z) * invZ,
		})
		b.Nrm[i] = math3d.Vec3{X: float32(n[0]), Y: float32(n[1]), Z: float32(n[2])}
	}
}

type jnglBuilderSet struct {
	weatheredLimestone jnglMeshBuilder
	mossyStone         jnglMeshBuilder
	carvedBasalt       jnglMeshBuilder
	burnishedGold      jnglMeshBuilder
	jadeInlay          jnglMeshBuilder
	jungleFoliage      jnglMeshBuilder
	lianaVine          jnglMeshBuilder
	timberPlank        jnglMeshBuilder
	hempRope           jnglMeshBuilder
	cenoteWater        jnglMeshBuilder
	jadeGlow           jnglMeshBuilder
	brazierGlow        jnglMeshBuilder
}

func jnglAllBuilders(bs *jnglBuilderSet) []*jnglMeshBuilder {
	return []*jnglMeshBuilder{
		&bs.weatheredLimestone,
		&bs.mossyStone,
		&bs.carvedBasalt,
		&bs.burnishedGold,
		&bs.jadeInlay,
		&bs.jungleFoliage,
		&bs.lianaVine,
		&bs.timberPlank,
		&bs.hempRope,
		&bs.cenoteWater,
		&bs.jadeGlow,
		&bs.brazierGlow,
	}
}

func jnglBoundsY(bs *jnglBuilderSet) (float64, float64) {
	minY, maxY := math.Inf(1), math.Inf(-1)
	for _, b := range jnglAllBuilders(bs) {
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

func jnglMergePlaced(dst, src *jnglBuilderSet, yaw, tx, ty, tz float64) {
	srcList := jnglAllBuilders(src)
	dstList := jnglAllBuilders(dst)
	for i := range srcList {
		srcList[i].RotateY(yaw)
		srcList[i].Translate(tx, ty, tz)
		dstList[i].InternalAppendFrom(srcList[i])
	}
}

// jnglAddFernTuft adds a radial cluster of arched tropical broadleaf fern fronds rooted at (cx, y0, cz).
func jnglAddFernTuft(bs *jnglBuilderSet, cx, y0, cz, scale float64, frondCount int, rng *jnglRNG) {
	if frondCount < 3 {
		frondCount = 3
	}
	bs.mossyStone.AddEllipsoid(cx, y0+0.05*scale, cz, 0.16*scale, 0.06*scale, 0.16*scale, 4, 7)
	baseYaw := rng.RangeF(0, 2.0*math.Pi)
	for i := range frondCount {
		yaw := baseYaw + 2.0*math.Pi*float64(i)/float64(frondCount) + rng.RangeF(-0.18, 0.18)
		length := scale * rng.RangeF(0.45, 0.72)
		pitchLift := rng.RangeF(0.32, 0.68)
		segs := 4
		prev := [3]float64{cx, y0 + 0.04*scale, cz}
		ca, sa := math.Cos(yaw), math.Sin(yaw)
		for s := 1; s <= segs; s++ {
			t := float64(s) / float64(segs)
			reach := length * t
			archY := y0 + 0.04*scale + length*pitchLift*math.Sin(t*math.Pi*0.72) - 0.14*length*t*t
			cur := [3]float64{cx + reach*ca, archY, cz + reach*sa}
			mid := [3]float64{0.5 * (prev[0] + cur[0]), 0.5 * (prev[1] + cur[1]), 0.5 * (prev[2] + cur[2])}
			segLen := math.Sqrt((cur[0]-prev[0])*(cur[0]-prev[0]) + (cur[1]-prev[1])*(cur[1]-prev[1]) + (cur[2]-prev[2])*(cur[2]-prev[2]))
			pitch := -math.Atan2(cur[1]-prev[1], math.Hypot(cur[0]-prev[0], cur[2]-prev[2]))
			leafW := scale * 0.22 * math.Sin(t*math.Pi*0.85+0.15)
			bs.jungleFoliage.AddOrientedBox(mid, [3]float64{leafW, 0.018 * scale, segLen * 1.08}, pitch, yaw+math.Pi*0.5, 0)
			prev = cur
		}
	}
}

// jnglAddHangingMoss adds an organic clump of moss draped downward from (cx, topY, cz).
func jnglAddHangingMoss(bs *jnglBuilderSet, cx, topY, cz, width, drop, depth float64, rng *jnglRNG) {
	strands := 3
	for i := range strands {
		frac := (float64(i) - 1.0) * 0.34
		ox := cx + frac*width + rng.RangeF(-0.04, 0.04)
		oz := cz + rng.RangeF(-0.04, 0.04)
		d := drop * rng.RangeF(0.65, 1.08)
		rTop := math.Max(0.05, width*0.18)
		bs.mossyStone.AddCylinderSegment(
			[3]float64{ox, topY, oz},
			[3]float64{ox + rng.RangeF(-0.04, 0.04), topY - d, oz + depth*0.15},
			rTop, rTop*0.35, 6,
		)
	}
}

// jnglAddBrazier adds a carved Mesoamerican stone fire brazier resting at y0.
func jnglAddBrazier(bs *jnglBuilderSet, cx, y0, cz, scale float64) {
	s := scale
	// Stepped base
	bs.carvedBasalt.AddBox(cx-0.30*s, cx+0.30*s, y0, y0+0.14*s, cz-0.30*s, cz+0.30*s)
	bs.weatheredLimestone.AddCylinderY(cx, cz, y0+0.14*s, y0+0.52*s, 0.21*s, 0.16*s, 8)
	// Flared fire basin
	bs.carvedBasalt.AddCylinderY(cx, cz, y0+0.52*s, y0+0.78*s, 0.18*s, 0.36*s, 10)
	bs.burnishedGold.AddRingY(cx, cz, y0+0.73*s, y0+0.80*s, 0.30*s, 0.38*s, 10)
	// Glowing ember mound and flame core
	bs.brazierGlow.AddEllipsoid(cx, y0+0.78*s, cz, 0.25*s, 0.11*s, 0.25*s, 5, 10)
	bs.brazierGlow.AddCylinderY(cx, cz, y0+0.82*s, y0+1.06*s, 0.15*s, 0.02*s, 8)
}

// jnglAddSerpentHead adds a stylized Mesoamerican feathered-serpent head facing +Z, resting at y0.
func jnglAddSerpentHead(bs *jnglBuilderSet, cx, y0, cz, scale float64) {
	s := scale
	// Lower jaw & base plinth
	bs.carvedBasalt.AddBox(cx-0.42*s, cx+0.42*s, y0, y0+0.26*s, cz-0.48*s, cz+0.52*s)
	// Upper snout block
	bs.carvedBasalt.AddFrustumBox(cx, cz+0.06*s, y0+0.36*s, y0+0.84*s, 0.84*s, 0.96*s, 0.68*s, 0.78*s)
	// Feathered ruff collar behind head
	bs.weatheredLimestone.AddBox(cx-0.56*s, cx+0.56*s, y0+0.08*s, y0+0.98*s, cz-0.54*s, cz-0.28*s)
	bs.burnishedGold.AddBox(cx-0.58*s, cx+0.58*s, y0+0.78*s, y0+0.92*s, cz-0.56*s, cz-0.26*s)
	// Gold fangs inside open jaw
	for _, fx := range []float64{-0.22 * s, 0.22 * s} {
		bs.burnishedGold.AddCylinderY(cx+fx, cz+0.38*s, y0+0.18*s, y0+0.38*s, 0.02*s, 0.055*s, 6)
	}
	// Glowing jade eyes
	for _, ex := range []float64{-0.38 * s, 0.38 * s} {
		bs.jadeGlow.AddEllipsoid(cx+ex, y0+0.64*s, cz+0.18*s, 0.08*s, 0.09*s, 0.10*s, 5, 8)
		bs.jadeInlay.AddBox(cx+ex-0.06*s, cx+ex+0.06*s, y0+0.74*s, y0+0.82*s, cz+0.04*s, cz+0.32*s)
	}
}

// jnglBuildStepZiggurat constructs a moss-draped Mayan/Aztec stepped stone pyramid with steep central
// stairway, twin serpent balustrades, summit temple sanctuary, braziers, and overgrown vines.
func jnglBuildStepZiggurat(bs *jnglBuilderSet, w, d, h float64, rng *jnglRNG) {
	tiers := 5
	sanctuaryH := h * 0.28
	pyramidH := h - sanctuaryH
	tierH := pyramidH / float64(tiers)

	// Stepped talud-tablero pyramid tiers
	for i := range tiers {
		frac0 := float64(i) / float64(tiers)
		y0 := frac0 * pyramidH
		y1 := y0 + tierH
		tw := w * (1.0 - 0.125*float64(i))
		td := d * (1.0 - 0.125*float64(i))

		// Sloped talud lower body
		bs.weatheredLimestone.AddFrustumBox(0, 0, y0, y0+tierH*0.66, tw, td, tw*0.955, td*0.955)
		// Recessed carved basalt frieze band
		bs.carvedBasalt.AddBox(-tw*0.47, tw*0.47, y0+tierH*0.66, y0+tierH*0.84, -td*0.47, td*0.47)
		// Overhanging cornice tablero lip
		bs.weatheredLimestone.AddBox(-tw*0.485, tw*0.485, y0+tierH*0.84, y1, -td*0.485, td*0.485)
		// Mossy ledge trim around tier terrace
		bs.mossyStone.AddBox(-tw*0.49, tw*0.49, y1-0.06, y1+0.05, -td*0.49, td*0.49)

		// Gold & jade relief studs on the sides
		studCount := 4 - i/2
		if studCount < 2 {
			studCount = 2
		}
		for s := range studCount {
			u := -0.34 + 0.68*float64(s)/float64(max(1, studCount-1))
			bs.jadeInlay.AddBox(u*tw-0.14, u*tw+0.14, y0+tierH*0.69, y0+tierH*0.81, -td*0.478, -td*0.465)
			bs.burnishedGold.AddBox(tw*0.465, tw*0.478, y0+tierH*0.69, y0+tierH*0.81, u*td-0.14, u*td+0.14)
			bs.burnishedGold.AddBox(-tw*0.478, -tw*0.465, y0+tierH*0.69, y0+tierH*0.81, u*td-0.14, u*td+0.14)
		}

		// Corner hanging moss & fern tufts on alternating corners
		for _, sx := range []float64{-1, 1} {
			for _, sz := range []float64{-1, 1} {
				if (i+int(sx+sz+4))%2 == 0 {
					jnglAddHangingMoss(bs, sx*tw*0.46, y1, sz*td*0.46, 0.55, tierH*0.65, sz*0.25, rng)
				}
				if i < 3 && (i+int(sx+2))%2 == 0 {
					jnglAddFernTuft(bs, sx*tw*0.44, y1+0.02, sz*td*0.44, 0.58-float64(i)*0.08, 5, rng)
				}
			}
		}
	}

	// Steep central grand stairway rising on +Z face
	stairW := w * 0.26
	stairSteps := 22
	zStart := d*0.50 + 0.45
	zEnd := d * (1.0 - 0.125*float64(tiers-1)) * 0.46
	stepRise := pyramidH / float64(stairSteps)
	stepRun := (zStart - zEnd) / float64(stairSteps)

	// Solid masonry stair ramp core
	for s := range stairSteps {
		sy0 := float64(s) * stepRise
		sy1 := sy0 + stepRise
		szFront := zStart - float64(s)*stepRun
		bs.weatheredLimestone.AddBox(-stairW*0.5, stairW*0.5, sy0, sy1, zEnd-0.25, szFront)
		if s%4 == 1 {
			bs.mossyStone.AddBox(-stairW*0.49, -stairW*0.22, sy1-0.02, sy1+0.03, szFront-stepRun*0.95, szFront-0.02)
		}
	}

	// Twin sloped serpent balustrades (alfardas) flanking the stairs
	balW := 0.46
	balLen := math.Hypot(zStart-zEnd, pyramidH)
	balPitch := math.Atan2(pyramidH, zStart-zEnd)
	balMidZ := 0.5 * (zStart + zEnd)
	balMidY := 0.5 * pyramidH
	for _, side := range []float64{-1, 1} {
		bx := side * (stairW*0.5 + balW*0.5)
		bs.carvedBasalt.AddOrientedBox(
			[3]float64{bx, balMidY + 0.24, balMidZ + 0.08},
			[3]float64{balW, 0.52, balLen * 1.02},
			balPitch, 0, 0,
		)
		bs.burnishedGold.AddOrientedBox(
			[3]float64{bx, balMidY + 0.48, balMidZ + 0.06},
			[3]float64{balW * 0.34, 0.08, balLen * 0.96},
			balPitch, 0, 0,
		)
		// Carved serpent head terminating each balustrade at ground level
		jnglAddSerpentHead(bs, bx, 0, zStart+0.22, 0.68)
	}

	// Summit temple sanctuary
	topW := w * 0.34
	topD := d * 0.30
	sy := pyramidH
	// Plinth under sanctuary
	bs.carvedBasalt.AddBox(-topW*0.56, topW*0.56, sy, sy+0.24, -topD*0.56, topD*0.56)
	wallY0 := sy + 0.24
	wallY1 := sy + sanctuaryH*0.64
	doorW := topW * 0.34
	// Back wall, left/right walls, and front piers framing sanctuary doorway
	bs.weatheredLimestone.AddBox(-topW*0.5, topW*0.5, wallY0, wallY1, -topD*0.5, -topD*0.30)
	bs.weatheredLimestone.AddBox(-topW*0.5, -topW*0.32, wallY0, wallY1, -topD*0.30, topD*0.5)
	bs.weatheredLimestone.AddBox(topW*0.32, topW*0.5, wallY0, wallY1, -topD*0.30, topD*0.5)
	bs.weatheredLimestone.AddBox(-topW*0.5, -doorW*0.5, wallY0, wallY1, topD*0.28, topD*0.5)
	bs.weatheredLimestone.AddBox(doorW*0.5, topW*0.5, wallY0, wallY1, topD*0.28, topD*0.5)
	// Carved doorway lintel & glowing inner sanctum relic
	bs.carvedBasalt.AddBox(-topW*0.53, topW*0.53, wallY1-0.22, wallY1+0.12, -topD*0.53, topD*0.53)
	bs.burnishedGold.AddBox(-doorW*0.68, doorW*0.68, wallY1-0.14, wallY1+0.02, topD*0.51, topD*0.56)
	bs.jadeGlow.AddCylinderY(0, 0, wallY0, wallY0+0.68, 0.24, 0.14, 8)

	// Stepped Mayan roof comb (cresteria)
	roofY0 := wallY1 + 0.12
	roofY1 := sy + sanctuaryH
	bs.weatheredLimestone.AddFrustumBox(0, 0, roofY0, roofY0+(roofY1-roofY0)*0.55, topW*1.08, topD*1.08, topW*0.86, topD*0.86)
	bs.mossyStone.AddBox(-topW*0.44, topW*0.44, roofY0+(roofY1-roofY0)*0.52, roofY0+(roofY1-roofY0)*0.60, -topD*0.44, topD*0.44)
	bs.carvedBasalt.AddBox(-topW*0.36, topW*0.36, roofY0+(roofY1-roofY0)*0.58, roofY1, -0.18, 0.18)
	bs.burnishedGold.AddBox(-topW*0.28, topW*0.28, roofY1-0.18, roofY1+0.06, -0.22, 0.22)
	bs.jadeInlay.AddBox(-0.22, 0.22, roofY0+(roofY1-roofY0)*0.66, roofY1-0.16, -0.21, 0.21)

	// Twin summit braziers flanking sanctuary entrance
	for _, side := range []float64{-1, 1} {
		jnglAddBrazier(bs, side*(topW*0.66), sy, topD*0.48, 0.72)
	}

	// Trailing jungle liana vines cascading down left and right flanks
	for _, side := range []float64{-1, 1} {
		prev := [3]float64{side * topW * 0.45, roofY0 + 0.1, -topD * 0.2}
		for i := range tiers {
			t := float64(i+1) / float64(tiers)
			cur := [3]float64{
				side * (topW*0.45 + (w*0.48-topW*0.45)*t + rng.RangeF(-0.18, 0.18)),
				pyramidH * (1.0 - t),
				-topD*0.2 + rng.RangeF(-0.45, 0.45),
			}
			bs.lianaVine.AddCylinderSegment(prev, cur, 0.065, 0.055, 6)
			prev = cur
		}
	}
}

// jnglBuildJaguarStatue constructs a carved basalt crouching jaguar guardian on a stepped relief
// plinth with jade inlay eyes, gold fangs/collar, and jungle ferns at the base.
func jnglBuildJaguarStatue(bs *jnglBuilderSet, w, d, h float64, rng *jnglRNG) {
	plinthH := h * 0.30
	// Two-tier stepped stone relief plinth
	bs.mossyStone.AddBox(-w*0.50, w*0.50, 0, plinthH*0.42, -d*0.50, d*0.50)
	bs.weatheredLimestone.AddBox(-w*0.44, w*0.44, plinthH*0.42, plinthH*0.86, -d*0.44, d*0.44)
	bs.carvedBasalt.AddBox(-w*0.46, w*0.46, plinthH*0.86, plinthH, -d*0.46, d*0.46)
	// Gold & jade relief plaques on plinth sides
	bs.burnishedGold.AddBox(-w*0.30, w*0.30, plinthH*0.52, plinthH*0.74, d*0.43, d*0.455)
	bs.burnishedGold.AddBox(-w*0.30, w*0.30, plinthH*0.52, plinthH*0.74, -d*0.455, -d*0.43)
	for _, sx := range []float64{-1, 1} {
		bs.jadeInlay.AddBox(sx*w*0.435-0.02, sx*w*0.435+0.02, plinthH*0.52, plinthH*0.74, -d*0.24, d*0.24)
	}

	// Crouching jaguar body resting on plinthH
	by := plinthH
	bodyH := h - plinthH
	// Broad muscular torso (pitched slightly upward toward the chest)
	bs.carvedBasalt.AddEllipsoid(0, by+bodyH*0.42, -d*0.04, w*0.24, bodyH*0.25, d*0.28, 8, 12)
	// Muscular chest & shoulders
	bs.carvedBasalt.AddEllipsoid(0, by+bodyH*0.48, d*0.14, w*0.26, bodyH*0.26, d*0.17, 7, 12)
	// Crouched haunches & thighs
	for _, side := range []float64{-1, 1} {
		// Rear haunch
		bs.carvedBasalt.AddEllipsoid(side*w*0.22, by+bodyH*0.26, -d*0.20, w*0.13, bodyH*0.22, d*0.16, 6, 10)
		// Rear lower leg & paw
		bs.carvedBasalt.AddBox(side*w*0.22-w*0.09, side*w*0.22+w*0.09, by, by+bodyH*0.14, -d*0.26, -d*0.04)
		// Front muscular foreleg & planted paw
		bs.carvedBasalt.AddCylinderSegment(
			[3]float64{side * w * 0.21, by + bodyH*0.42, d * 0.16},
			[3]float64{side * w * 0.20, by + bodyH*0.08, d * 0.28},
			w*0.10, w*0.08, 8,
		)
		bs.carvedBasalt.AddEllipsoid(side*w*0.20, by+bodyH*0.07, d*0.32, w*0.10, bodyH*0.07, d*0.10, 5, 8)
		// Carved gold claws
		for c := -1; c <= 1; c++ {
			bs.burnishedGold.AddCylinderSegment(
				[3]float64{side*w*0.20 + float64(c)*0.055, by + bodyH*0.05, d * 0.39},
				[3]float64{side*w*0.20 + float64(c)*0.06, by + 0.01, d * 0.43},
				0.02, 0.006, 5,
			)
		}
	}

	// Ornate ceremonial gold & jade collar around neck
	bs.burnishedGold.AddCylinderSegment(
		[3]float64{0, by + bodyH*0.54, d * 0.18},
		[3]float64{0, by + bodyH*0.64, d * 0.25},
		w*0.22, w*0.19, 10,
	)
	bs.jadeInlay.AddEllipsoid(0, by+bodyH*0.46, d*0.30, w*0.08, bodyH*0.08, 0.06, 5, 8)

	// Sculpted jaguar head
	headY := by + bodyH*0.72
	headZ := d * 0.26
	bs.carvedBasalt.AddEllipsoid(0, headY, headZ, w*0.20, bodyH*0.19, d*0.14, 7, 12)
	// Snout & muzzle
	bs.carvedBasalt.AddBox(-w*0.12, w*0.12, headY-bodyH*0.11, headY+bodyH*0.05, headZ+d*0.06, headZ+d*0.19)
	// Lower jaw
	bs.carvedBasalt.AddBox(-w*0.10, w*0.10, headY-bodyH*0.19, headY-bodyH*0.12, headZ+d*0.04, headZ+d*0.17)
	// Bared gold fangs
	for _, side := range []float64{-1, 1} {
		bs.burnishedGold.AddCylinderY(side*w*0.07, headZ+d*0.16, headY-bodyH*0.15, headY-bodyH*0.08, 0.008, 0.024, 6)
		// Rounded jaguar ears
		bs.carvedBasalt.AddEllipsoid(side*w*0.14, headY+bodyH*0.17, headZ-d*0.03, w*0.06, bodyH*0.08, d*0.04, 5, 8)
		// Glowing jade inlay eyes
		bs.jadeGlow.AddEllipsoid(side*w*0.11, headY+bodyH*0.05, headZ+d*0.11, 0.045, 0.042, 0.045, 5, 8)
		bs.jadeInlay.AddBox(side*w*0.11-0.05, side*w*0.11+0.05, headY+bodyH*0.09, headY+bodyH*0.12, headZ+d*0.06, headZ+d*0.14)
	}
	// Carved crown crest on brow
	bs.burnishedGold.AddBox(-w*0.08, w*0.08, headY+bodyH*0.15, headY+bodyH*0.26, headZ-d*0.02, headZ+d*0.06)

	// Curled basalt tail wrapping around the rear plinth
	tailPts := [][3]float64{
		{0, by + bodyH*0.30, -d * 0.30},
		{w * 0.16, by + bodyH*0.20, -d * 0.38},
		{w * 0.30, by + bodyH*0.12, -d * 0.32},
		{w * 0.34, by + bodyH*0.10, -d * 0.16},
		{w * 0.31, by + bodyH*0.14, -d * 0.04},
	}
	for i := 0; i < len(tailPts)-1; i++ {
		bs.carvedBasalt.AddCylinderSegment(tailPts[i], tailPts[i+1], 0.068-float64(i)*0.008, 0.060-float64(i)*0.008, 7)
	}

	// Overgrown moss & fern tufts at plinth corners
	jnglAddFernTuft(bs, -w*0.45, 0.02, -d*0.42, 0.55, 5, rng)
	jnglAddFernTuft(bs, w*0.45, 0.02, d*0.38, 0.48, 5, rng)
	bs.lianaVine.AddCylinderSegment([3]float64{-w * 0.44, 0.05, -d * 0.10}, [3]float64{-w * 0.42, plinthH + 0.05, d * 0.14}, 0.04, 0.032, 6)
}

// jnglBuildVinePillar constructs a weathered carved limestone temple column spiraled with thick
// jungle liana vines and broadleaf fern tufts.
func jnglBuildVinePillar(bs *jnglBuilderSet, w, d, h float64, rng *jnglRNG) {
	baseW := math.Min(w, d)
	baseH := h * 0.14
	capH := h * 0.14
	shaftY0 := baseH
	shaftY1 := h - capH
	shaftR := baseW * 0.27

	// Stepped mossy plinth & carved base
	bs.mossyStone.AddBox(-baseW*0.48, baseW*0.48, 0, baseH*0.45, -baseW*0.48, baseW*0.48)
	bs.weatheredLimestone.AddBox(-baseW*0.40, baseW*0.40, baseH*0.45, baseH*0.85, -baseW*0.40, baseW*0.40)
	bs.carvedBasalt.AddCylinderY(0, 0, baseH*0.85, baseH, shaftR*1.28, shaftR*1.12, 12)

	// Carved limestone column shaft built from stacked weathered drums
	drums := 5
	drumH := (shaftY1 - shaftY0) / float64(drums)
	for i := range drums {
		dy0 := shaftY0 + float64(i)*drumH
		dy1 := dy0 + drumH
		t0 := float64(i) / float64(drums)
		t1 := float64(i+1) / float64(drums)
		r0 := shaftR * (1.0 - 0.10*t0)
		r1 := shaftR * (1.0 - 0.10*t1)
		// Slight deterministic offset for ancient weathered masonry feel
		ox := rng.RangeF(-0.015, 0.015)
		oz := rng.RangeF(-0.015, 0.015)
		bs.weatheredLimestone.AddCylinderY(ox, oz, dy0, dy1-0.03, r0, r1, 12)
		// Recessed carved relief band between drums
		bs.carvedBasalt.AddCylinderY(ox, oz, dy1-0.05, dy1+0.02, r1*0.95, r1*0.95, 12)
		if i == 1 || i == 3 {
			bs.jadeInlay.AddRingY(ox, oz, dy0+drumH*0.42, dy0+drumH*0.58, r0*0.92, r0*1.04, 12)
		}
	}

	// Stepped Mayan corbel capital with burnished gold inlay
	bs.carvedBasalt.AddCylinderY(0, 0, shaftY1, shaftY1+capH*0.30, shaftR*0.92, shaftR*1.26, 12)
	bs.weatheredLimestone.AddBox(-baseW*0.40, baseW*0.40, shaftY1+capH*0.30, shaftY1+capH*0.72, -baseW*0.40, baseW*0.40)
	bs.burnishedGold.AddBox(-baseW*0.42, baseW*0.42, shaftY1+capH*0.52, shaftY1+capH*0.64, -baseW*0.42, baseW*0.42)
	bs.mossyStone.AddBox(-baseW*0.46, baseW*0.46, shaftY1+capH*0.72, h, -baseW*0.46, baseW*0.46)

	// Twin thick jungle liana vines spiraling upward around the column
	for v := range 2 {
		phase := float64(v)*math.Pi + rng.RangeF(-0.2, 0.2)
		segs := 28
		turns := 2.35
		var prev [3]float64
		for s := 0; s <= segs; s++ {
			t := float64(s) / float64(segs)
			ang := phase + t*turns*2.0*math.Pi
			y := baseH*0.35 + t*(h-baseH*0.50)
			rad := shaftR*(1.08-0.08*t) + 0.055
			if y < baseH || y > shaftY1 {
				rad += 0.10
			}
			cur := [3]float64{rad * math.Cos(ang), y, rad * math.Sin(ang)}
			if s > 0 {
				rVine := (0.068 - 0.025*t) * (1.0 - 0.2*float64(v))
				bs.lianaVine.AddCylinderSegment(prev, cur, rVine, rVine*0.96, 6)
			}
			prev = cur
		}
	}

	// Broadleaf fern tufts at base, mid-column crack, and capital crown
	jnglAddFernTuft(bs, baseW*0.34, 0.02, baseW*0.28, 0.62, 6, rng)
	jnglAddFernTuft(bs, -baseW*0.36, 0.02, -baseW*0.22, 0.56, 5, rng)
	jnglAddFernTuft(bs, shaftR*0.95, shaftY0+(shaftY1-shaftY0)*0.54, 0.05, 0.42, 4, rng)
	jnglAddFernTuft(bs, -baseW*0.18, h-0.02, baseW*0.16, 0.54, 5, rng)
	jnglAddHangingMoss(bs, baseW*0.38, shaftY1+capH*0.75, 0, 0.45, 0.72, 0.15, rng)
}

// jnglBuildSunAltar constructs a circular carved calendar-disc stone altar mounted on 4 corner
// jaguar pedestals with a golden relic bowl and glowing braziers.
func jnglBuildSunAltar(bs *jnglBuilderSet, w, d, h float64, rng *jnglRNG) {
	radius := 0.5 * math.Min(w, d)
	daisH := h * 0.22
	pedH := h * 0.34
	discY0 := daisH + pedH
	discY1 := discY0 + h*0.16

	// Two-step circular stone dais
	bs.mossyStone.AddCylinderY(0, 0, 0, daisH*0.52, radius, radius*0.96, 20)
	bs.weatheredLimestone.AddCylinderY(0, 0, daisH*0.52, daisH, radius*0.86, radius*0.82, 20)

	// 4 cardinal approach steps
	for i := range 4 {
		ang := float64(i) * math.Pi * 0.5
		cx := math.Cos(ang) * radius * 0.92
		cz := math.Sin(ang) * radius * 0.92
		bs.weatheredLimestone.AddOrientedBox([3]float64{cx, daisH * 0.26, cz}, [3]float64{radius * 0.38, daisH * 0.52, radius * 0.28}, 0, ang, 0)
		bs.weatheredLimestone.AddOrientedBox([3]float64{cx * 0.88, daisH * 0.72, cz * 0.88}, [3]float64{radius * 0.32, daisH * 0.48, radius * 0.22}, 0, ang, 0)
	}

	// 4 corner carved jaguar pedestals supporting the calendar disc
	pedDist := radius * 0.44
	for i := range 4 {
		ang := math.Pi*0.25 + float64(i)*math.Pi*0.5
		px, pz := pedDist*math.Cos(ang), pedDist*math.Sin(ang)
		bs.carvedBasalt.AddOrientedBox([3]float64{px, daisH + pedH*0.50, pz}, [3]float64{0.44, pedH, 0.54}, 0, ang, 0)
		// Stylized outward-facing jaguar head relief on each pedestal
		hx, hz := (pedDist+0.24)*math.Cos(ang), (pedDist+0.24)*math.Sin(ang)
		bs.carvedBasalt.AddEllipsoid(hx, daisH+pedH*0.66, hz, 0.16, 0.16, 0.16, 5, 8)
		bs.jadeGlow.AddEllipsoid(hx+0.12*math.Cos(ang+0.35), daisH+pedH*0.70, hz+0.12*math.Sin(ang+0.35), 0.035, 0.035, 0.035, 4, 6)
		bs.jadeGlow.AddEllipsoid(hx+0.12*math.Cos(ang-0.35), daisH+pedH*0.70, hz+0.12*math.Sin(ang-0.35), 0.035, 0.035, 0.035, 4, 6)
		// Corner miniature fire brazier on the dais
		bx, bz := (radius*0.70)*math.Cos(ang), (radius*0.70)*math.Sin(ang)
		jnglAddBrazier(bs, bx, daisH, bz, 0.52)
	}
	// Central basalt support drum
	bs.carvedBasalt.AddCylinderY(0, 0, daisH, discY0, radius*0.26, radius*0.22, 12)

	// Circular carved Mesoamerican calendar-disc altar top
	discR := radius * 0.64
	bs.weatheredLimestone.AddCylinderY(0, 0, discY0, discY1, discR*0.94, discR, 24)
	bs.carvedBasalt.AddRingY(0, 0, discY1-0.02, discY1+0.04, discR*0.76, discR*0.96, 24)
	bs.burnishedGold.AddRingY(0, 0, discY1, discY1+0.055, discR*0.56, discR*0.68, 24)
	bs.jadeInlay.AddRingY(0, 0, discY1, discY1+0.045, discR*0.36, discR*0.44, 16)

	// 12 radial sun-ray gold inlays & basalt glyph teeth around calendar rim
	for i := range 12 {
		ang := 2.0 * math.Pi * float64(i) / 12.0
		rx, rz := discR*0.82*math.Cos(ang), discR*0.82*math.Sin(ang)
		bs.burnishedGold.AddOrientedBox([3]float64{rx, discY1 + 0.04, rz}, [3]float64{0.26, 0.05, 0.08}, 0, -ang, 0)
		if i%3 == 0 {
			gx, gz := discR*0.98*math.Cos(ang), discR*0.98*math.Sin(ang)
			bs.jadeInlay.AddOrientedBox([3]float64{gx, 0.5 * (discY0 + discY1), gz}, [3]float64{0.12, 0.16, 0.18}, 0, -ang, 0)
		}
	}

	// Central golden relic offering bowl with glowing sacrificial embers
	bowlY0 := discY1 + 0.03
	bowlTop := h
	bs.burnishedGold.AddCylinderY(0, 0, bowlY0, bowlY0+0.14, 0.24, 0.16, 12)
	bs.burnishedGold.AddCylinderY(0, 0, bowlY0+0.14, bowlTop-0.18, 0.18, 0.44, 14)
	bs.burnishedGold.AddRingY(0, 0, bowlTop-0.22, bowlTop-0.14, 0.36, 0.46, 14)
	bs.brazierGlow.AddEllipsoid(0, bowlTop-0.17, 0, 0.34, 0.12, 0.34, 6, 12)
	bs.brazierGlow.AddCylinderY(0, 0, bowlTop-0.14, bowlTop, 0.20, 0.03, 8)

	// Overgrown jungle ferns & creeping lianas around the dais rim
	for i := range 4 {
		ang := float64(i)*math.Pi*0.5 + 0.38
		jnglAddFernTuft(bs, math.Cos(ang)*radius*0.92, 0.02, math.Sin(ang)*radius*0.92, 0.56, 5, rng)
	}
	bs.lianaVine.AddCylinderSegment([3]float64{-radius * 0.80, 0.08, radius * 0.25}, [3]float64{-discR * 0.72, discY0 + 0.04, 0.12}, 0.045, 0.035, 6)
}

// jnglBuildRopeBridge constructs a weathered plank-and-hemp-rope suspension bridge span anchored to
// twin mossy stone-and-timber end pylons.
func jnglBuildRopeBridge(bs *jnglBuilderSet, w, d, h float64, rng *jnglRNG) {
	halfSpan := d * 0.50
	deckW := w * 0.62
	pylonZ := halfSpan - 0.65
	deckEndY := h * 0.34
	sag := h * 0.18
	postTopY := h * 0.92

	// Twin mossy stone-and-timber end pylons at -pylonZ and +pylonZ
	for _, endSign := range []float64{-1, 1} {
		ez := endSign * pylonZ
		// Stone abutment pier & approach ramp
		bs.mossyStone.AddBox(-w*0.48, w*0.48, 0, deckEndY*0.45, ez-0.65, ez+0.65)
		bs.weatheredLimestone.AddBox(-w*0.44, w*0.44, deckEndY*0.45, deckEndY, ez-0.55, ez+0.55)
		// Approach step down on outer side
		bs.weatheredLimestone.AddBox(-deckW*0.54, deckW*0.54, 0, deckEndY*0.52, ez+endSign*0.50, ez+endSign*0.92)

		// Twin vertical hardwood anchor posts & crossbar
		for _, side := range []float64{-1, 1} {
			px := side * (deckW*0.50 + 0.20)
			bs.timberPlank.AddCylinderY(px, ez, deckEndY*0.60, postTopY, 0.12, 0.10, 8)
			// Carved stone anchor cap & jade waymarker
			bs.carvedBasalt.AddBox(px-0.16, px+0.16, postTopY-0.06, postTopY+0.14, ez-0.16, ez+0.16)
			bs.jadeGlow.AddEllipsoid(px, postTopY+0.18, ez, 0.075, 0.085, 0.075, 5, 8)
			// Rope lashing wrap around post
			bs.hempRope.AddCylinderY(px, ez, postTopY-0.36, postTopY-0.16, 0.145, 0.145, 8)
			// Diagonal rear anchor cable down to stone tie-down block
			tieZ := ez + endSign*0.58
			bs.carvedBasalt.AddBox(px-0.16, px+0.16, 0, 0.28, tieZ-0.16, tieZ+0.16)
			bs.hempRope.AddCylinderSegment([3]float64{px, postTopY - 0.24, ez}, [3]float64{px, 0.24, tieZ}, 0.036, 0.036, 6)
		}
		// Overhead timber lintel beam tying the pylon posts
		bs.timberPlank.AddBox(-(deckW*0.50 + 0.34), deckW*0.50+0.34, postTopY-0.32, postTopY-0.14, ez-0.09, ez+0.09)
		bs.burnishedGold.AddBox(-0.22, 0.22, postTopY-0.34, postTopY-0.12, ez-0.11, ez+0.11)

		// Ferns & lianas around stone piers
		jnglAddFernTuft(bs, -w*0.44, 0.02, ez, 0.56, 5, rng)
		jnglAddFernTuft(bs, w*0.44, 0.02, ez, 0.52, 5, rng)
		bs.lianaVine.AddCylinderSegment([3]float64{-w * 0.42, 0.10, ez - 0.30}, [3]float64{-(deckW*0.50 + 0.20), postTopY * 0.72, ez}, 0.04, 0.03, 6)
	}

	// Helper for catenary deck height along bridge span u in [-1, 1]
	deckYAt := func(u float64) float64 {
		return deckEndY - sag*(1.0-u*u)
	}
	railYAt := func(u float64) float64 {
		return (postTopY - 0.24) - sag*1.35*(1.0-u*u)
	}

	// Weathered timber planks across the suspended span
	planks := 24
	spanLen := 2.0 * (pylonZ - 0.50)
	plankDepth := (spanLen / float64(planks)) * 0.78
	for i := range planks {
		u := -1.0 + 2.0*(float64(i)+0.5)/float64(planks)
		z := u * (pylonZ - 0.50)
		y := deckYAt(u)
		slopePitch := math.Atan2(2.0*sag*u/(pylonZ-0.50), 1.0)
		jitterRoll := rng.RangeF(-0.045, 0.045)
		jitterYaw := rng.RangeF(-0.03, 0.03)
		pw := deckW * rng.RangeF(0.96, 1.04)
		bs.timberPlank.AddOrientedBox(
			[3]float64{rng.RangeF(-0.03, 0.03), y, z},
			[3]float64{pw, 0.075, plankDepth},
			-slopePitch, jitterYaw, jitterRoll,
		)
	}

	// Twin lower load ropes, upper handrail ropes, and vertical suspender ropes
	ropeSegs := 20
	for _, side := range []float64{-1, 1} {
		rx := side * (deckW*0.50 + 0.04)
		hx := side * (deckW*0.50 + 0.20)
		for s := range ropeSegs {
			u0 := -1.0 + 2.0*float64(s)/float64(ropeSegs)
			u1 := -1.0 + 2.0*float64(s+1)/float64(ropeSegs)
			z0, z1 := u0*pylonZ, u1*pylonZ

			// Lower deck-support cable
			bs.hempRope.AddCylinderSegment(
				[3]float64{rx, deckYAt(u0) - 0.04, z0},
				[3]float64{rx, deckYAt(u1) - 0.04, z1},
				0.038, 0.038, 6,
			)
			// Upper handrail cable
			bs.hempRope.AddCylinderSegment(
				[3]float64{hx, railYAt(u0), z0},
				[3]float64{hx, railYAt(u1), z1},
				0.034, 0.034, 6,
			)
			// Vertical suspender ropes every 2 segments
			if s%2 == 1 && s < ropeSegs {
				bs.hempRope.AddCylinderSegment(
					[3]float64{rx, deckYAt(u0), z0},
					[3]float64{hx, railYAt(u0), z0},
					0.018, 0.018, 5,
				)
			}
		}
	}
}

// jnglBuildStoneTotem constructs a tall stacked carved-mask Mesoamerican stele totem draped in
// hanging moss, gold crests, and glowing jade eyes.
func jnglBuildStoneTotem(bs *jnglBuilderSet, w, d, h float64, rng *jnglRNG) {
	baseW := math.Min(w, d)
	baseH := h * 0.14
	crestH := h * 0.14
	shaftH := h - baseH - crestH

	// Heavy stepped basalt-and-moss pedestal base
	bs.mossyStone.AddBox(-baseW*0.50, baseW*0.50, 0, baseH*0.48, -baseW*0.50, baseW*0.50)
	bs.carvedBasalt.AddBox(-baseW*0.42, baseW*0.42, baseH*0.48, baseH, -baseW*0.42, baseW*0.42)

	// 3 stacked carved Mesoamerican spirit masks
	masks := 3
	maskH := shaftH / float64(masks)
	for m := range masks {
		y0 := baseH + float64(m)*maskH
		y1 := y0 + maskH
		t := float64(m) / float64(masks)
		mw := baseW * (0.64 - 0.07*t)
		md := baseW * (0.56 - 0.06*t)

		// Main mask block alternating limestone and basalt
		if m%2 == 0 {
			bs.weatheredLimestone.AddFrustumBox(0, 0, y0, y1-0.06, mw, md, mw*0.95, md*0.95)
		} else {
			bs.carvedBasalt.AddFrustumBox(0, 0, y0, y1-0.06, mw, md, mw*0.95, md*0.95)
		}
		// Divider cornice band
		bs.carvedBasalt.AddBox(-mw*0.54, mw*0.54, y1-0.08, y1+0.02, -md*0.54, md*0.54)

		// Carved facial features on both +Z and -Z faces
		for _, faceZ := range []float64{1, -1} {
			fz := faceZ * md * 0.50
			// Heavy brow ridge
			bs.carvedBasalt.AddBox(-mw*0.42, mw*0.42, y0+maskH*0.68, y0+maskH*0.82, fz-0.04, fz+faceZ*0.10)
			// T-shaped nose bridge
			bs.weatheredLimestone.AddBox(-mw*0.09, mw*0.09, y0+maskH*0.38, y0+maskH*0.72, fz-0.02, fz+faceZ*0.14)
			// Glowing jade inset eyes
			for _, ex := range []float64{-mw * 0.24, mw * 0.24} {
				bs.jadeGlow.AddEllipsoid(ex, y0+maskH*0.58, fz+faceZ*0.05, 0.065, 0.055, 0.05, 5, 8)
			}
			// Open fang mouth recess & gold fangs
			bs.carvedBasalt.AddBox(-mw*0.28, mw*0.28, y0+maskH*0.14, y0+maskH*0.32, fz-0.03, fz+faceZ*0.08)
			for _, fx := range []float64{-mw * 0.16, mw * 0.16} {
				bs.burnishedGold.AddCylinderY(fx, fz+faceZ*0.06, y0+maskH*0.18, y0+maskH*0.31, 0.015, 0.035, 6)
			}
		}

		// Ornate jade earspools & gold cheek flanges on +/-X flanks
		for _, side := range []float64{-1, 1} {
			bs.jadeInlay.AddCylinderSegment(
				[3]float64{side * mw * 0.48, y0 + maskH*0.48, 0},
				[3]float64{side * (mw*0.56 + 0.08), y0 + maskH*0.48, 0},
				0.13, 0.11, 8,
			)
			bs.burnishedGold.AddBox(side*mw*0.48-0.03, side*mw*0.48+0.03, y0+maskH*0.74, y0+maskH*0.86, -md*0.36, md*0.36)
		}

		// Hanging moss draped from mask ledges
		jnglAddHangingMoss(bs, (float64(m%2)*2-1)*mw*0.34, y1, md*0.48, 0.34, maskH*0.48, 0.14, rng)
	}

	// Crowned feathered-serpent sun crest at summit
	cy0 := baseH + shaftH
	bs.carvedBasalt.AddFrustumBox(0, 0, cy0, cy0+crestH*0.45, baseW*0.64, baseW*0.42, baseW*0.48, baseW*0.30)
	bs.burnishedGold.AddBox(-baseW*0.42, baseW*0.42, cy0+crestH*0.42, cy0+crestH*0.72, -0.09, 0.09)
	bs.jadeInlay.AddEllipsoid(0, cy0+crestH*0.56, 0, 0.16, 0.18, 0.12, 6, 10)
	// Crown spikes
	for i := -2; i <= 2; i++ {
		sx := float64(i) * baseW * 0.14
		sh := crestH * (0.28 - 0.04*math.Abs(float64(i)))
		bs.burnishedGold.AddCylinderY(sx, 0, cy0+crestH*0.72, cy0+crestH*0.72+sh, 0.045, 0.012, 6)
	}

	// Base ferns & creeping liana
	jnglAddFernTuft(bs, baseW*0.42, 0.02, baseW*0.34, 0.58, 6, rng)
	jnglAddFernTuft(bs, -baseW*0.40, 0.02, -baseW*0.32, 0.52, 5, rng)
	bs.lianaVine.AddCylinderSegment([3]float64{-baseW * 0.44, 0.06, 0.12}, [3]float64{-baseW * 0.32, baseH + shaftH*0.45, -0.18}, 0.045, 0.032, 6)
}

// jnglBuildCenotePool constructs a sunken limestone sinkhole rim with translucent turquoise water,
// stepped stone landing, submerged glowing relics, and overhanging ferns.
func jnglBuildCenotePool(bs *jnglBuilderSet, w, d, h float64, rng *jnglRNG) {
	outerR := 0.5 * math.Min(w, d)
	poolR := outerR * 0.66
	rimH := h * 0.46
	waterY := rimH * 0.72

	// Solid submerged basalt cenote floor resting flush on Y = 0
	bs.carvedBasalt.AddCylinderY(0, 0, 0, 0.16, outerR*0.92, outerR*0.88, 22)
	// Sunken limestone sinkhole rim wall
	bs.weatheredLimestone.AddRingY(0, 0, 0.02, rimH*0.78, poolR, outerR*0.92, 22)
	bs.mossyStone.AddRingY(0, 0, rimH*0.74, rimH, poolR*0.98, outerR*0.96, 22)

	// Organic stepped mossy boulders & limestone outcrops ringing the cenote rim
	boulders := 14
	for i := range boulders {
		ang := 2.0 * math.Pi * float64(i) / float64(boulders)
		// Leave opening at +Z (ang ~ pi/2) for the stepped stone landing
		if math.Abs(ang-math.Pi*0.5) < 0.42 {
			continue
		}
		rad := poolR + (outerR-poolR)*rng.RangeF(0.35, 0.75)
		bx, bz := rad*math.Cos(ang), rad*math.Sin(ang)
		bh := rimH * rng.RangeF(0.60, 1.25)
		bw := outerR * rng.RangeF(0.14, 0.24)
		if i%2 == 0 {
			bs.mossyStone.AddEllipsoid(bx, rimH*0.75+bh*0.25, bz, bw, bh*0.48, bw*0.85, 5, 8)
		} else {
			bs.weatheredLimestone.AddOrientedBox([3]float64{bx, rimH*0.65 + bh*0.30, bz}, [3]float64{bw * 1.4, bh * 0.72, bw * 1.1}, rng.RangeF(-0.1, 0.1), ang, rng.RangeF(-0.1, 0.1))
		}
		// Overhanging fern tufts on rim outcrops
		if i%2 == 0 {
			jnglAddFernTuft(bs, bx*0.92, rimH*0.95+bh*0.25, bz*0.92, 0.68+rng.RangeF(0, 0.22), 6, rng)
		}
		// Trailing liana roots dipping into the cenote water
		if i%3 == 0 {
			bs.lianaVine.AddCylinderSegment(
				[3]float64{bx * 0.90, rimH + bh*0.32, bz * 0.90},
				[3]float64{poolR * 0.92 * math.Cos(ang), waterY - 0.08, poolR * 0.92 * math.Sin(ang)},
				0.042, 0.024, 6,
			)
		}
	}

	// Translucent turquoise cenote water plane (AlphaBlend)
	bs.cenoteWater.AddCylinderY(0, 0, waterY-0.06, waterY, poolR*1.03, poolR*1.03, 24)
	// Subtle concentric surface ripple rings
	bs.cenoteWater.AddRingY(0, 0, waterY-0.01, waterY+0.015, poolR*0.26, poolR*0.32, 18)
	bs.cenoteWater.AddRingY(0, 0, waterY-0.01, waterY+0.012, poolR*0.54, poolR*0.58, 20)

	// Submerged carved stone stepping pads & glowing jade relic crystals on cenote floor
	for i := range 3 {
		ang := float64(i)*2.1 + 0.4
		rx, rz := poolR*0.42*math.Cos(ang), poolR*0.42*math.Sin(ang)
		bs.carvedBasalt.AddCylinderY(rx, rz, 0.14, 0.28, 0.34, 0.28, 7)
		bs.jadeGlow.AddCylinderY(rx, rz, 0.26, 0.56, 0.09, 0.02, 6)
	}

	// Stepped stone landing descending into the water on the +Z edge
	landW := outerR * 0.52
	bs.weatheredLimestone.AddBox(-landW*0.52, landW*0.52, 0, rimH*1.04, poolR*0.96, outerR*1.00)
	bs.mossyStone.AddBox(-landW*0.54, landW*0.54, rimH*0.96, rimH*1.08, poolR*0.94, outerR*0.98)
	// 3 descending steps into the cenote
	for s := range 3 {
		sy := rimH*0.92 - float64(s+1)*0.18
		sz0 := poolR*0.96 - float64(s+1)*0.34
		sz1 := poolR*0.96 - float64(s)*0.34
		bs.weatheredLimestone.AddBox(-landW*0.44, landW*0.44, 0.12, sy, sz0, sz1)
	}
	// Twin small fire braziers flanking the stone landing
	for _, side := range []float64{-1, 1} {
		jnglAddBrazier(bs, side*(landW*0.64), rimH*0.95, poolR*1.12, 0.56)
	}
}

// jnglBuildJungleSanctum constructs a complete curated overgrown jungle temple vignette combining
// step ziggurat, sun altar, vine pillars, jaguar statues, stone totem, and cenote pool.
func jnglBuildJungleSanctum(bs *jnglBuilderSet, w, d, h float64, rng *jnglRNG) {
	plazaH := 0.24
	// Overgrown temple plaza slab resting flush on Y = 0
	bs.mossyStone.AddBox(-w*0.50, w*0.50, 0, plazaH*0.58, -d*0.50, d*0.50)
	bs.weatheredLimestone.AddBox(-w*0.48, w*0.48, plazaH*0.58, plazaH, -d*0.48, d*0.48)

	// Carved flagstone causeway leading from front (+Z) toward the sun altar and ziggurat
	for i := range 9 {
		z0 := d*0.44 - float64(i)*1.05
		bs.carvedBasalt.AddBox(-1.15, 1.15, plazaH-0.02, plazaH+0.04, z0-0.82, z0)
	}

	// 1. Step Ziggurat anchoring the rear (-Z) of the sanctum
	var zig jnglBuilderSet
	jnglBuildStepZiggurat(&zig, 8.6, 8.2, h-plazaH, rng)
	jnglMergePlaced(bs, &zig, 0, 0, plazaH, -d*0.23)

	// 2. Sun Altar centered in the ritual forecourt
	var altar jnglBuilderSet
	jnglBuildSunAltar(&altar, 3.6, 3.6, 1.95, rng)
	jnglMergePlaced(bs, &altar, 0, 0, plazaH, d*0.18)

	// 3. Four Vine Pillars framing the ceremonial plaza
	pillarCoords := [][3]float64{
		{-w * 0.34, plazaH, d * 0.04},
		{w * 0.34, plazaH, d * 0.04},
		{-w * 0.34, plazaH, d * 0.34},
		{w * 0.34, plazaH, d * 0.34},
	}
	for i, pc := range pillarCoords {
		var pil jnglBuilderSet
		jnglBuildVinePillar(&pil, 1.45, 1.45, 4.10, rng)
		jnglMergePlaced(bs, &pil, float64(i)*1.3, pc[0], pc[1], pc[2])
	}

	// 4. Pair of Jaguar Statues guarding the ziggurat stairway approach
	for _, side := range []float64{-1, 1} {
		var jag jnglBuilderSet
		jnglBuildJaguarStatue(&jag, 1.65, 2.30, 1.90, rng)
		jnglMergePlaced(bs, &jag, side*0.24, side*2.55, plazaH, d*0.03)
	}

	// 5. Stone Totem monolith on the left flank (-X)
	var tot jnglBuilderSet
	jnglBuildStoneTotem(&tot, 1.65, 1.65, 4.70, rng)
	jnglMergePlaced(bs, &tot, 0.32, -w*0.36, plazaH, -d*0.18)

	// 6. Cenote Pool on the front-right flank (+X, +Z)
	var cen jnglBuilderSet
	jnglBuildCenotePool(&cen, 4.4, 4.4, 1.45, rng)
	jnglMergePlaced(bs, &cen, -0.45, w*0.32, plazaH, -d*0.18)

	// Perimeter overgrown fern clusters
	for i := range 8 {
		fx := -w*0.44 + float64(i)*w*0.125
		jnglAddFernTuft(bs, fx, plazaH, d*0.45, 0.72, 5, rng)
	}
}

// BuildJungle generates a procedural Mesoamerican jungle temple, overgrown ziggurat, or ancient relic
// asset as a built scene model resting flush on Y = 0 with UVs, outward unit normals, tangents, and
// multi-material PBR slots.
func BuildJungle(opts JungleOptions) (*scenemodel.Built, JungleReport, error) {
	norm, err := jnglNormalizeOptions(opts)
	if err != nil {
		return nil, JungleReport{}, err
	}

	rng := jnglNewRNG(norm.seed)
	var bs jnglBuilderSet

	switch norm.preset {
	case JungleTypeStepZiggurat:
		jnglBuildStepZiggurat(&bs, norm.defDims.Width, norm.defDims.Depth, norm.defDims.Height, rng)
	case JungleTypeJaguarStatue:
		jnglBuildJaguarStatue(&bs, norm.defDims.Width, norm.defDims.Depth, norm.defDims.Height, rng)
	case JungleTypeVinePillar:
		jnglBuildVinePillar(&bs, norm.defDims.Width, norm.defDims.Depth, norm.defDims.Height, rng)
	case JungleTypeSunAltar:
		jnglBuildSunAltar(&bs, norm.defDims.Width, norm.defDims.Depth, norm.defDims.Height, rng)
	case JungleTypeRopeBridge:
		jnglBuildRopeBridge(&bs, norm.defDims.Width, norm.defDims.Depth, norm.defDims.Height, rng)
	case JungleTypeStoneTotem:
		jnglBuildStoneTotem(&bs, norm.defDims.Width, norm.defDims.Depth, norm.defDims.Height, rng)
	case JungleTypeCenotePool:
		jnglBuildCenotePool(&bs, norm.defDims.Width, norm.defDims.Depth, norm.defDims.Height, rng)
	case JungleTypeJungleSanctum:
		jnglBuildJungleSanctum(&bs, norm.defDims.Width, norm.defDims.Depth, norm.defDims.Height, rng)
	}

	sx := norm.width / norm.defDims.Width
	sy := norm.height / norm.defDims.Height
	sz := norm.depth / norm.defDims.Depth

	minY, _ := jnglBoundsY(&bs)
	dy := 0.0
	if !math.IsInf(minY, 0) {
		dy = -minY * sy
	}
	for _, b := range jnglAllBuilders(&bs) {
		b.ScaleShift(sx, sy, sz, dy)
	}

	pal := norm.palette
	type jnglSlot struct {
		name    string
		builder *jnglMeshBuilder
		mat     jnglMatDef
	}
	slots := []jnglSlot{
		{name: "weathered_limestone", builder: &bs.weatheredLimestone, mat: pal.weatheredLimestone},
		{name: "mossy_stone", builder: &bs.mossyStone, mat: pal.mossyStone},
		{name: "carved_basalt", builder: &bs.carvedBasalt, mat: pal.carvedBasalt},
		{name: "burnished_gold", builder: &bs.burnishedGold, mat: pal.burnishedGold},
		{name: "jade_inlay", builder: &bs.jadeInlay, mat: pal.jadeInlay},
		{name: "jungle_foliage", builder: &bs.jungleFoliage, mat: pal.jungleFoliage},
		{name: "liana_vine", builder: &bs.lianaVine, mat: pal.lianaVine},
		{name: "timber_plank", builder: &bs.timberPlank, mat: pal.timberPlank},
		{name: "hemp_rope", builder: &bs.hempRope, mat: pal.hempRope},
		{name: "cenote_water", builder: &bs.cenoteWater, mat: pal.cenoteWater},
		{name: "jade_glow", builder: &bs.jadeGlow, mat: pal.jadeGlow},
		{name: "brazier_glow", builder: &bs.brazierGlow, mat: pal.brazierGlow},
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
			return nil, JungleReport{}, fmt.Errorf("scene: jungle %s %s tangents: %w", norm.preset, sl.name, err)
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
		return nil, JungleReport{}, fmt.Errorf("scene: jungle %q produced no geometry", norm.preset)
	}

	nodeName := "jungle_" + strings.ReplaceAll(norm.preset, "-", "_")
	layerRoot := scene3d.NewNode("main")
	meshNode := scene3d.NewNode(nodeName)
	if err := layerRoot.AddChild(meshNode); err != nil {
		return nil, JungleReport{}, err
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

	report := JungleReport{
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

// BuildJungleSceneDoc builds an NSGo Game v4 SceneDoc showcasing the generated Mesoamerican jungle
// temple GLB asset under rainforest canopy sky and brazier accent lighting with hero camera framing.
func BuildJungleSceneDoc(glbRelPath string, report JungleReport) *sceneformat.SceneDoc {
	pal, ok := jnglResolvePalette(report.Style)
	if !ok {
		pal, _ = jnglResolvePalette(DefaultJungleStyle)
	}

	cx := 0.5 * (report.Bounds.Min[0] + report.Bounds.Max[0])
	cy := 0.5 * (report.Bounds.Min[1] + report.Bounds.Max[1])
	cz := 0.5 * (report.Bounds.Min[2] + report.Bounds.Max[2])

	spanX := max(0.5, report.Bounds.Max[0]-report.Bounds.Min[0])
	spanY := max(0.5, report.Bounds.Max[1]-report.Bounds.Min[1])
	spanZ := max(0.5, report.Bounds.Max[2]-report.Bounds.Min[2])
	radius := 0.5 * math.Sqrt(spanX*spanX+spanY*spanY+spanZ*spanZ)
	dist := max(2.4, radius*2.55)

	az := 0.56
	el := 0.32
	camX := cx + dist*math.Sin(az)*math.Cos(el)
	camY := max(0.75, cy+dist*math.Sin(el))
	camZ := cz + dist*math.Cos(az)*math.Cos(el)
	camPitch, camYaw := jnglLookAtEuler(camX, camY, camZ, cx, cy, cz)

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

	modelID := "jungle_" + strings.ReplaceAll(report.Type, "-", "_")

	objects := []sceneformat.ObjectDoc{
		{
			ID:   "hero_cam",
			Name: "Hero Camera",
			X:    jnglRoundF32(camX),
			Y:    jnglRoundF32(camY),
			PosZ: jnglRoundF32(camZ),
			RotX: jnglRoundF32(camPitch),
			RotY: jnglRoundF32(camYaw),
			Camera: &sceneformat.Camera3DDoc{
				FOV:     &fov,
				Near:    &near,
				Far:     &far,
				Current: true,
			},
		},
		{
			ID:   "canopy_sun",
			Name: "Jungle Canopy Sun",
			X:    jnglRoundF32(cx - dist*0.65),
			Y:    jnglRoundF32(cy + dist*1.18),
			PosZ: jnglRoundF32(cz + dist*0.56),
			RotX: -0.78,
			RotY: -0.54,
			Light: &sceneformat.LightDoc{
				Kind:      sceneformat.LightDirectional,
				Color:     pal.keyHex,
				Intensity: &keyInt,
				Shadows:   true,
			},
		},
		{
			ID:   "canopy_rim",
			Name: "Rainforest Mist Rim",
			X:    jnglRoundF32(cx + dist*0.78),
			Y:    jnglRoundF32(cy + dist*0.52),
			PosZ: jnglRoundF32(cz - dist*0.78),
			RotX: -0.36,
			RotY: 2.34,
			Light: &sceneformat.LightDoc{
				Kind:      sceneformat.LightDirectional,
				Color:     pal.rimHex,
				Intensity: &rimInt,
			},
		},
		{
			ID:   "brazier_accent",
			Name: "Temple Brazier Accent",
			X:    jnglRoundF32(cx + spanX*0.24),
			Y:    jnglRoundF32(max(1.1, spanY*0.48)),
			PosZ: jnglRoundF32(cz + spanZ*0.28),
			Light: &sceneformat.LightDoc{
				Kind:      sceneformat.LightPoint,
				Color:     pal.pointHex,
				Intensity: &pointInt,
				Range:     jnglRoundF32(max(6.0, radius*3.2)),
			},
		},
		{
			ID:    modelID,
			Name:  "Jungle " + report.Type,
			Model: glbRelPath,
		},
	}

	return &sceneformat.SceneDoc{
		Version: sceneformat.CurrentVersion,
		Name:    "Jungle Temple - " + report.Type,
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
				HeightFalloff: 0.24,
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

// BuildJungleSceneYAML builds, validates, and encodes the companion NSGo Game v4
// `.scene.yaml` for a generated Mesoamerican jungle temple or ancient relic asset.
func BuildJungleSceneYAML(glbRelPath string, report JungleReport) ([]byte, error) {
	doc := BuildJungleSceneDoc(glbRelPath, report)
	if err := sceneformat.Validate(doc); err != nil {
		return nil, fmt.Errorf("scene: validate jungle scene: %w", err)
	}
	raw, err := sceneformat.Encode(doc)
	if err != nil {
		return nil, fmt.Errorf("scene: encode jungle scene: %w", err)
	}
	return raw, nil
}

func jnglLookAtEuler(cx, cy, cz, tx, ty, tz float64) (pitch, yaw float64) {
	dx, dy, dz := tx-cx, ty-cy, tz-cz
	dist := math.Sqrt(dx*dx + dy*dy + dz*dz)
	if dist < 1e-9 {
		return 0, 0
	}
	ux, uy, uz := dx/dist, dy/dist, dz/dist
	pitch = math.Asin(jnglClamp(uy, -1, 1))
	yaw = math.Atan2(-ux, -uz)
	return pitch, yaw
}

func jnglRoundF32(v float64) float32 {
	r := math.Round(v*10000) / 10000
	if r == 0 {
		return 0
	}
	return float32(r)
}
