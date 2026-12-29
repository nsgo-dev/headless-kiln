package scenedistillery

import (
	"fmt"
	"math"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authorwinding"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore4"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/uv/sceneuvpack"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/uv/sceneuvupright"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/sceneformat"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

// Supported procedural Retro 1950s Diner, Cafe & Roadside Eatery presets for BuildDiner.
const (
	DinerTypeDinerBooth    = "diner-booth"
	DinerTypeChromeCounter = "chrome-counter"
	DinerTypeJukebox       = "jukebox"
	DinerTypeNeonSign      = "neon-sign"
	DinerTypeMilkshakeBar  = "milkshake-bar"
	DinerTypeMenuBoard     = "menu-board"
	DinerTypePatioTable    = "patio-table"
	DinerTypeRetroDiner    = "retro-diner"
)

// Supported visual styles for procedural 1950s diner and roadside cafe assets.
const (
	DinerStyleCherry50s     = "cherry-50s"
	DinerStyleMintPastel    = "mint-pastel"
	DinerStyleNeonMidnight  = "neon-midnight"
	DinerStyleWastelandRust = "wasteland-rust"
)

// Defaults for procedural retro diner asset generation.
const (
	DefaultDinerType  = DinerTypeDinerBooth
	DefaultDinerStyle = DinerStyleCherry50s
	DefaultDinerSeed  = int64(1)
)

// DinerTypes returns all 8 supported retro diner presets in canonical order.
func DinerTypes() []string {
	return []string{
		DinerTypeDinerBooth,
		DinerTypeChromeCounter,
		DinerTypeJukebox,
		DinerTypeNeonSign,
		DinerTypeMilkshakeBar,
		DinerTypeMenuBoard,
		DinerTypePatioTable,
		DinerTypeRetroDiner,
	}
}

// DinerStyles returns all 4 supported retro diner styles in canonical order.
func DinerStyles() []string {
	return []string{
		DinerStyleCherry50s,
		DinerStyleMintPastel,
		DinerStyleNeonMidnight,
		DinerStyleWastelandRust,
	}
}

// DinerOptions configures procedural Retro 1950s Diner, Cafe & Roadside Eatery prop generation.
// Generated assets rest flush on y = 0 with deterministic geometry, UVs, outward unit
// normals, tangents, and distinct PBR material slots.
type DinerOptions struct {
	Type   string  `json:"type,omitempty"`
	Style  string  `json:"style,omitempty"`
	Width  float64 `json:"width,omitempty"`
	Depth  float64 `json:"depth,omitempty"`
	Height float64 `json:"height,omitempty"`
	Seed   int64   `json:"seed,omitempty"`
}

// DinerReport summarizes a generated procedural retro diner asset.
type DinerReport struct {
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

type dinrDefaults struct {
	Width  float64 `json:"-" yaml:"-" xml:"-"`
	Depth  float64 `json:"-" yaml:"-" xml:"-"`
	Height float64 `json:"-" yaml:"-" xml:"-"`
}

func dinrDefaultDims(preset string) (dinrDefaults, bool) {
	switch preset {
	case DinerTypeDinerBooth:
		return dinrDefaults{Width: 1.85, Depth: 1.75, Height: 1.25}, true
	case DinerTypeChromeCounter:
		return dinrDefaults{Width: 3.20, Depth: 1.55, Height: 1.15}, true
	case DinerTypeJukebox:
		return dinrDefaults{Width: 0.96, Depth: 0.72, Height: 1.64}, true
	case DinerTypeNeonSign:
		return dinrDefaults{Width: 2.60, Depth: 0.65, Height: 3.40}, true
	case DinerTypeMilkshakeBar:
		return dinrDefaults{Width: 1.40, Depth: 0.78, Height: 1.18}, true
	case DinerTypeMenuBoard:
		return dinrDefaults{Width: 2.40, Depth: 0.55, Height: 2.10}, true
	case DinerTypePatioTable:
		return dinrDefaults{Width: 1.90, Depth: 1.90, Height: 2.35}, true
	case DinerTypeRetroDiner:
		return dinrDefaults{Width: 6.40, Depth: 5.40, Height: 3.20}, true
	default:
		return dinrDefaults{}, false
	}
}

type dinrStylePalette struct {
	chrome          math3d.Vec4
	chromeRoughness float32
	chromeMetallic  float32
	vinyl           math3d.Vec4
	vinylRoughness  float32
	vinylPiping     math3d.Vec4
	formica         math3d.Vec4
	tileDark        math3d.Vec4
	tileLight       math3d.Vec4
	paintedSteel    math3d.Vec4
	condimentRed    math3d.Vec4
	condimentYellow math3d.Vec4
	coffeeDark      math3d.Vec4
	clearGlass      math3d.Vec4
	neonPrimaryBase math3d.Vec4
	neonPrimaryEmit math3d.Vec3
	neonSecondBase  math3d.Vec4
	neonSecondEmit  math3d.Vec3
	warmGlowBase    math3d.Vec4
	warmGlowEmit    math3d.Vec3
	skyZenith       string
	skyHorizon      string
	skyGround       string
	ambientHex      string
	fogHex          string
	keyHex          string
	rimHex          string
	pointHex        string
	ambInt          float32
	iblInt          float32
	keyInt          float32
	rimInt          float32
	pointInt        float32
	fogDensity      float32
	exposure        float32
}

func dinrResolveStyle(style string) (string, dinrStylePalette, error) {
	s := strings.ToLower(strings.TrimSpace(style))
	if s == "" {
		s = DefaultDinerStyle
	}
	switch s {
	case DinerStyleCherry50s:
		return s, dinrStylePalette{
			chrome:          math3d.Vec4{X: 0.88, Y: 0.90, Z: 0.93, W: 1.0},
			chromeRoughness: 0.12,
			chromeMetallic:  0.96,
			vinyl:           math3d.Vec4{X: 0.74, Y: 0.10, Z: 0.12, W: 1.0},
			vinylRoughness:  0.26,
			vinylPiping:     math3d.Vec4{X: 0.95, Y: 0.93, Z: 0.88, W: 1.0},
			formica:         math3d.Vec4{X: 0.92, Y: 0.89, Z: 0.82, W: 1.0},
			tileDark:        math3d.Vec4{X: 0.10, Y: 0.11, Z: 0.13, W: 1.0},
			tileLight:       math3d.Vec4{X: 0.92, Y: 0.91, Z: 0.88, W: 1.0},
			paintedSteel:    math3d.Vec4{X: 0.18, Y: 0.56, Z: 0.58, W: 1.0},
			condimentRed:    math3d.Vec4{X: 0.82, Y: 0.11, Z: 0.10, W: 1.0},
			condimentYellow: math3d.Vec4{X: 0.90, Y: 0.68, Z: 0.12, W: 1.0},
			coffeeDark:      math3d.Vec4{X: 0.12, Y: 0.08, Z: 0.06, W: 1.0},
			clearGlass:      math3d.Vec4{X: 0.84, Y: 0.92, Z: 0.96, W: 0.30},
			neonPrimaryBase: math3d.Vec4{X: 1.00, Y: 0.24, Z: 0.28, W: 1.0},
			neonPrimaryEmit: math3d.Vec3{X: 2.20, Y: 0.36, Z: 0.42},
			neonSecondBase:  math3d.Vec4{X: 0.22, Y: 0.94, Z: 0.92, W: 1.0},
			neonSecondEmit:  math3d.Vec3{X: 0.30, Y: 1.85, Z: 1.80},
			warmGlowBase:    math3d.Vec4{X: 1.00, Y: 0.92, Z: 0.72, W: 1.0},
			warmGlowEmit:    math3d.Vec3{X: 1.65, Y: 1.38, Z: 0.88},
			skyZenith:       "#1c1a2e",
			skyHorizon:      "#4d2f3a",
			skyGround:       "#191418",
			ambientHex:      "#ffe6cc",
			fogHex:          "#2b1e24",
			keyHex:          "#fff0d8",
			rimHex:          "#5ce6e0",
			pointHex:        "#ff4d58",
			ambInt:          0.46,
			iblInt:          0.62,
			keyInt:          2.10,
			rimInt:          0.95,
			pointInt:        1.85,
			fogDensity:      0.012,
			exposure:        1.05,
		}, nil
	case DinerStyleMintPastel:
		return s, dinrStylePalette{
			chrome:          math3d.Vec4{X: 0.90, Y: 0.92, Z: 0.94, W: 1.0},
			chromeRoughness: 0.11,
			chromeMetallic:  0.96,
			vinyl:           math3d.Vec4{X: 0.36, Y: 0.78, Z: 0.68, W: 1.0},
			vinylRoughness:  0.24,
			vinylPiping:     math3d.Vec4{X: 0.98, Y: 0.95, Z: 0.92, W: 1.0},
			formica:         math3d.Vec4{X: 0.97, Y: 0.94, Z: 0.89, W: 1.0},
			tileDark:        math3d.Vec4{X: 0.24, Y: 0.44, Z: 0.42, W: 1.0},
			tileLight:       math3d.Vec4{X: 0.97, Y: 0.96, Z: 0.93, W: 1.0},
			paintedSteel:    math3d.Vec4{X: 0.94, Y: 0.56, Z: 0.62, W: 1.0},
			condimentRed:    math3d.Vec4{X: 0.90, Y: 0.24, Z: 0.30, W: 1.0},
			condimentYellow: math3d.Vec4{X: 0.96, Y: 0.80, Z: 0.28, W: 1.0},
			coffeeDark:      math3d.Vec4{X: 0.18, Y: 0.12, Z: 0.10, W: 1.0},
			clearGlass:      math3d.Vec4{X: 0.88, Y: 0.96, Z: 0.96, W: 0.28},
			neonPrimaryBase: math3d.Vec4{X: 1.00, Y: 0.46, Z: 0.64, W: 1.0},
			neonPrimaryEmit: math3d.Vec3{X: 2.05, Y: 0.68, Z: 1.08},
			neonSecondBase:  math3d.Vec4{X: 0.36, Y: 0.98, Z: 0.84, W: 1.0},
			neonSecondEmit:  math3d.Vec3{X: 0.46, Y: 1.90, Z: 1.50},
			warmGlowBase:    math3d.Vec4{X: 1.00, Y: 0.95, Z: 0.80, W: 1.0},
			warmGlowEmit:    math3d.Vec3{X: 1.55, Y: 1.42, Z: 1.05},
			skyZenith:       "#5da8c4",
			skyHorizon:      "#f5d6c8",
			skyGround:       "#443d3e",
			ambientHex:      "#fff4e6",
			fogHex:          "#dce8e4",
			keyHex:          "#fff7e8",
			rimHex:          "#ff9cb4",
			pointHex:        "#64f0cf",
			ambInt:          0.62,
			iblInt:          0.78,
			keyInt:          2.40,
			rimInt:          0.85,
			pointInt:        1.35,
			fogDensity:      0.008,
			exposure:        1.08,
		}, nil
	case DinerStyleNeonMidnight:
		return s, dinrStylePalette{
			chrome:          math3d.Vec4{X: 0.82, Y: 0.85, Z: 0.92, W: 1.0},
			chromeRoughness: 0.10,
			chromeMetallic:  0.98,
			vinyl:           math3d.Vec4{X: 0.44, Y: 0.08, Z: 0.26, W: 1.0},
			vinylRoughness:  0.22,
			vinylPiping:     math3d.Vec4{X: 0.82, Y: 0.84, Z: 0.92, W: 1.0},
			formica:         math3d.Vec4{X: 0.22, Y: 0.24, Z: 0.30, W: 1.0},
			tileDark:        math3d.Vec4{X: 0.07, Y: 0.08, Z: 0.12, W: 1.0},
			tileLight:       math3d.Vec4{X: 0.62, Y: 0.64, Z: 0.72, W: 1.0},
			paintedSteel:    math3d.Vec4{X: 0.12, Y: 0.16, Z: 0.32, W: 1.0},
			condimentRed:    math3d.Vec4{X: 0.72, Y: 0.10, Z: 0.18, W: 1.0},
			condimentYellow: math3d.Vec4{X: 0.86, Y: 0.62, Z: 0.14, W: 1.0},
			coffeeDark:      math3d.Vec4{X: 0.08, Y: 0.06, Z: 0.07, W: 1.0},
			clearGlass:      math3d.Vec4{X: 0.72, Y: 0.86, Z: 0.98, W: 0.28},
			neonPrimaryBase: math3d.Vec4{X: 1.00, Y: 0.14, Z: 0.72, W: 1.0},
			neonPrimaryEmit: math3d.Vec3{X: 2.60, Y: 0.28, Z: 1.75},
			neonSecondBase:  math3d.Vec4{X: 0.10, Y: 0.88, Z: 1.00, W: 1.0},
			neonSecondEmit:  math3d.Vec3{X: 0.20, Y: 2.15, Z: 2.60},
			warmGlowBase:    math3d.Vec4{X: 1.00, Y: 0.84, Z: 0.56, W: 1.0},
			warmGlowEmit:    math3d.Vec3{X: 1.85, Y: 1.28, Z: 0.65},
			skyZenith:       "#060714",
			skyHorizon:      "#1b1336",
			skyGround:       "#07060d",
			ambientHex:      "#3a3466",
			fogHex:          "#130f26",
			keyHex:          "#a6b8ff",
			rimHex:          "#ff28b8",
			pointHex:        "#18e4ff",
			ambInt:          0.32,
			iblInt:          0.48,
			keyInt:          1.45,
			rimInt:          1.35,
			pointInt:        2.45,
			fogDensity:      0.018,
			exposure:        1.12,
		}, nil
	case DinerStyleWastelandRust:
		return s, dinrStylePalette{
			chrome:          math3d.Vec4{X: 0.64, Y: 0.58, Z: 0.52, W: 1.0},
			chromeRoughness: 0.44,
			chromeMetallic:  0.78,
			vinyl:           math3d.Vec4{X: 0.58, Y: 0.24, Z: 0.16, W: 1.0},
			vinylRoughness:  0.54,
			vinylPiping:     math3d.Vec4{X: 0.76, Y: 0.70, Z: 0.56, W: 1.0},
			formica:         math3d.Vec4{X: 0.74, Y: 0.67, Z: 0.52, W: 1.0},
			tileDark:        math3d.Vec4{X: 0.18, Y: 0.16, Z: 0.14, W: 1.0},
			tileLight:       math3d.Vec4{X: 0.68, Y: 0.62, Z: 0.50, W: 1.0},
			paintedSteel:    math3d.Vec4{X: 0.34, Y: 0.42, Z: 0.38, W: 1.0},
			condimentRed:    math3d.Vec4{X: 0.56, Y: 0.18, Z: 0.12, W: 1.0},
			condimentYellow: math3d.Vec4{X: 0.72, Y: 0.52, Z: 0.18, W: 1.0},
			coffeeDark:      math3d.Vec4{X: 0.14, Y: 0.10, Z: 0.08, W: 1.0},
			clearGlass:      math3d.Vec4{X: 0.76, Y: 0.74, Z: 0.64, W: 0.36},
			neonPrimaryBase: math3d.Vec4{X: 0.96, Y: 0.52, Z: 0.14, W: 1.0},
			neonPrimaryEmit: math3d.Vec3{X: 1.85, Y: 0.82, Z: 0.18},
			neonSecondBase:  math3d.Vec4{X: 0.34, Y: 0.78, Z: 0.62, W: 1.0},
			neonSecondEmit:  math3d.Vec3{X: 0.38, Y: 1.25, Z: 0.92},
			warmGlowBase:    math3d.Vec4{X: 0.92, Y: 0.74, Z: 0.42, W: 1.0},
			warmGlowEmit:    math3d.Vec3{X: 1.25, Y: 0.88, Z: 0.38},
			skyZenith:       "#5c4636",
			skyHorizon:      "#b8885e",
			skyGround:       "#38291e",
			ambientHex:      "#d6b28c",
			fogHex:          "#8a684c",
			keyHex:          "#ffd4a3",
			rimHex:          "#d97838",
			pointHex:        "#ffa038",
			ambInt:          0.50,
			iblInt:          0.55,
			keyInt:          2.25,
			rimInt:          0.90,
			pointInt:        1.55,
			fogDensity:      0.016,
			exposure:        1.00,
		}, nil
	default:
		return "", dinrStylePalette{}, fmt.Errorf("scene: unsupported diner style %q (want one of: %s)", style, strings.Join(DinerStyles(), ", "))
	}
}

type dinrResolvedOpts struct {
	preset  string
	style   string
	palette dinrStylePalette
	width   float64
	depth   float64
	height  float64
	defDims dinrDefaults
	seed    int64
}

func dinrIsPosFinite(v float64) bool {
	return !math.IsNaN(v) && !math.IsInf(v, 0) && v > 0
}

func dinrResolveOpts(opts DinerOptions) (dinrResolvedOpts, error) {
	preset := strings.ToLower(strings.TrimSpace(opts.Type))
	if preset == "" {
		preset = DefaultDinerType
	}
	defs, ok := dinrDefaultDims(preset)
	if !ok {
		return dinrResolvedOpts{}, fmt.Errorf("scene: unsupported diner type %q (want one of: %s)", opts.Type, strings.Join(DinerTypes(), ", "))
	}

	style, pal, err := dinrResolveStyle(opts.Style)
	if err != nil {
		return dinrResolvedOpts{}, err
	}

	w := opts.Width
	if w == 0 {
		w = defs.Width
	} else if !dinrIsPosFinite(w) {
		return dinrResolvedOpts{}, fmt.Errorf("scene: diner width must be positive, got %v", opts.Width)
	}
	d := opts.Depth
	if d == 0 {
		d = defs.Depth
	} else if !dinrIsPosFinite(d) {
		return dinrResolvedOpts{}, fmt.Errorf("scene: diner depth must be positive, got %v", opts.Depth)
	}
	h := opts.Height
	if h == 0 {
		h = defs.Height
	} else if !dinrIsPosFinite(h) {
		return dinrResolvedOpts{}, fmt.Errorf("scene: diner height must be positive, got %v", opts.Height)
	}

	seed := opts.Seed
	if seed == 0 {
		seed = DefaultDinerSeed
	}

	return dinrResolvedOpts{
		preset:  preset,
		style:   style,
		palette: pal,
		width:   w,
		depth:   d,
		height:  h,
		defDims: defs,
		seed:    seed,
	}, nil
}

// dinrRNG is a deterministic xorshift64* PRNG for retro diner asset generation.
type dinrRNG struct {
	state uint64
}

func dinrNewRNG(seed int64) *dinrRNG {
	s := uint64(seed) ^ 0x44494e4552313935
	if s == 0 {
		s = 0x9e3779b97f4a7c15
	}
	r := &dinrRNG{state: s}
	r.NextU64()
	r.NextU64()
	return r
}

func (r *dinrRNG) NextU64() uint64 {
	x := r.state
	x ^= x >> 12
	x ^= x << 25
	x ^= x >> 27
	r.state = x
	return x * 0x2545f4914f6cdd1d
}

func (r *dinrRNG) Unit() float64 {
	return float64(r.NextU64()>>11) / float64(uint64(1)<<53)
}

func (r *dinrRNG) RangeF(lo, hi float64) float64 {
	return lo + (hi-lo)*r.Unit()
}

// dinrMeshBuilder accumulates vertices, normals, UVs, and triangle indices for one material slot.
type dinrMeshBuilder struct {
	Pos []math3d.Vec3 `json:"-" yaml:"-" xml:"-"`
	Nrm []math3d.Vec3 `json:"-" yaml:"-" xml:"-"`
	Uv  []math3d.Vec2 `json:"-" yaml:"-" xml:"-"`
	Idx []uint32      `json:"-" yaml:"-" xml:"-"`
}

type dinrBuilderSet struct {
	chrome          dinrMeshBuilder
	vinyl           dinrMeshBuilder
	vinylPiping     dinrMeshBuilder
	formica         dinrMeshBuilder
	tileDark        dinrMeshBuilder
	tileLight       dinrMeshBuilder
	paintedSteel    dinrMeshBuilder
	condimentRed    dinrMeshBuilder
	condimentYellow dinrMeshBuilder
	coffeeDark      dinrMeshBuilder
	clearGlass      dinrMeshBuilder
	neonPrimary     dinrMeshBuilder
	neonSecondary   dinrMeshBuilder
	warmGlow        dinrMeshBuilder
}

func dinrAllBuilders(bs *dinrBuilderSet) []*dinrMeshBuilder {
	return []*dinrMeshBuilder{
		&bs.chrome,
		&bs.vinyl,
		&bs.vinylPiping,
		&bs.formica,
		&bs.tileDark,
		&bs.tileLight,
		&bs.paintedSteel,
		&bs.condimentRed,
		&bs.condimentYellow,
		&bs.coffeeDark,
		&bs.clearGlass,
		&bs.neonPrimary,
		&bs.neonSecondary,
		&bs.warmGlow,
	}
}

func dinrVecAdd(a, b [3]float64) [3]float64 {
	return [3]float64{a[0] + b[0], a[1] + b[1], a[2] + b[2]}
}

func dinrVecSub(a, b [3]float64) [3]float64 {
	return [3]float64{a[0] - b[0], a[1] - b[1], a[2] - b[2]}
}

func dinrVecScale(a [3]float64, s float64) [3]float64 {
	return [3]float64{a[0] * s, a[1] * s, a[2] * s}
}

func dinrVecCross(a, b [3]float64) [3]float64 {
	return [3]float64{
		a[1]*b[2] - a[2]*b[1],
		a[2]*b[0] - a[0]*b[2],
		a[0]*b[1] - a[1]*b[0],
	}
}

func dinrVecNorm(a [3]float64) [3]float64 {
	l := math.Sqrt(a[0]*a[0] + a[1]*a[1] + a[2]*a[2])
	if l < 1e-12 {
		return [3]float64{0, 1, 0}
	}
	return [3]float64{a[0] / l, a[1] / l, a[2] / l}
}

func dinrRotateEuler(p [3]float64, rx, ry, rz float64) [3]float64 {
	x, y, z := p[0], p[1], p[2]
	if rx != 0 {
		c, s := math.Cos(rx), math.Sin(rx)
		y, z = y*c-z*s, y*s+z*c
	}
	if ry != 0 {
		c, s := math.Cos(ry), math.Sin(ry)
		x, z = x*c+z*s, -x*s+z*c
	}
	if rz != 0 {
		c, s := math.Cos(rz), math.Sin(rz)
		x, y = x*c-y*s, x*s+y*c
	}
	return [3]float64{x, y, z}
}

func dinrClamp(v, lo, hi float64) float64 {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

func (b *dinrMeshBuilder) AddVertex(p, n [3]float64, u, v float64) uint32 {
	nn := dinrVecNorm(n)
	id := uint32(len(b.Pos))
	b.Pos = append(b.Pos, math3d.Vec3{X: float32(p[0]), Y: float32(p[1]), Z: float32(p[2])})
	b.Nrm = append(b.Nrm, math3d.Vec3{X: float32(nn[0]), Y: float32(nn[1]), Z: float32(nn[2])})
	b.Uv = append(b.Uv, math3d.Vec2{X: float32(u), Y: float32(v)})
	return id
}

func (b *dinrMeshBuilder) AddTri(p0, p1, p2 [3]float64, uv0, uv1, uv2 [2]float64) {
	n := dinrVecNorm(dinrVecCross(dinrVecSub(p1, p0), dinrVecSub(p2, p0)))
	i0 := b.AddVertex(p0, n, uv0[0], uv0[1])
	i1 := b.AddVertex(p1, n, uv1[0], uv1[1])
	i2 := b.AddVertex(p2, n, uv2[0], uv2[1])
	b.Idx = append(b.Idx, i0, i1, i2)
}

func (b *dinrMeshBuilder) AddQuad(p0, p1, p2, p3 [3]float64, uv0, uv1, uv2, uv3 [2]float64) {
	n := dinrVecNorm(dinrVecCross(dinrVecSub(p1, p0), dinrVecSub(p2, p0)))
	i0 := b.AddVertex(p0, n, uv0[0], uv0[1])
	i1 := b.AddVertex(p1, n, uv1[0], uv1[1])
	i2 := b.AddVertex(p2, n, uv2[0], uv2[1])
	i3 := b.AddVertex(p3, n, uv3[0], uv3[1])
	b.Idx = append(b.Idx, i0, i1, i2, i0, i2, i3)
}

func (b *dinrMeshBuilder) AddBox(cx, cy, cz, sx, sy, sz float64) {
	b.AddRotatedBox([3]float64{cx, cy, cz}, [3]float64{sx, sy, sz}, 0, 0, 0)
}

func (b *dinrMeshBuilder) AddRotatedBox(center, size [3]float64, rx, ry, rz float64) {
	hx, hy, hz := size[0]*0.5, size[1]*0.5, size[2]*0.5
	if hx <= 1e-6 || hy <= 1e-6 || hz <= 1e-6 {
		return
	}
	xf := func(x, y, z float64) [3]float64 {
		return dinrVecAdd(center, dinrRotateEuler([3]float64{x, y, z}, rx, ry, rz))
	}
	// +Z front
	b.AddQuad(
		xf(-hx, -hy, hz), xf(hx, -hy, hz), xf(hx, hy, hz), xf(-hx, hy, hz),
		[2]float64{0, 0}, [2]float64{size[0], 0}, [2]float64{size[0], size[1]}, [2]float64{0, size[1]},
	)
	// -Z back
	b.AddQuad(
		xf(hx, -hy, -hz), xf(-hx, -hy, -hz), xf(-hx, hy, -hz), xf(hx, hy, -hz),
		[2]float64{0, 0}, [2]float64{size[0], 0}, [2]float64{size[0], size[1]}, [2]float64{0, size[1]},
	)
	// +X right
	b.AddQuad(
		xf(hx, -hy, hz), xf(hx, -hy, -hz), xf(hx, hy, -hz), xf(hx, hy, hz),
		[2]float64{0, 0}, [2]float64{size[2], 0}, [2]float64{size[2], size[1]}, [2]float64{0, size[1]},
	)
	// -X left
	b.AddQuad(
		xf(-hx, -hy, -hz), xf(-hx, -hy, hz), xf(-hx, hy, hz), xf(-hx, hy, -hz),
		[2]float64{0, 0}, [2]float64{size[2], 0}, [2]float64{size[2], size[1]}, [2]float64{0, size[1]},
	)
	// +Y top
	b.AddQuad(
		xf(-hx, hy, hz), xf(hx, hy, hz), xf(hx, hy, -hz), xf(-hx, hy, -hz),
		[2]float64{0, 0}, [2]float64{size[0], 0}, [2]float64{size[0], size[2]}, [2]float64{0, size[2]},
	)
	// -Y bottom
	b.AddQuad(
		xf(-hx, -hy, -hz), xf(hx, -hy, -hz), xf(hx, -hy, hz), xf(-hx, -hy, hz),
		[2]float64{0, 0}, [2]float64{size[0], 0}, [2]float64{size[0], size[2]}, [2]float64{0, size[2]},
	)
}

// addCylinder appends a tapered cylinder or frustum between p0 and p1 with smooth radial normals.
func (b *dinrMeshBuilder) AddCylinder(p0, p1 [3]float64, r0, r1 float64, segs int, cap0, cap1 bool) {
	if segs < 6 {
		segs = 6
	}
	axis := dinrVecSub(p1, p0)
	length := math.Sqrt(axis[0]*axis[0] + axis[1]*axis[1] + axis[2]*axis[2])
	if length < 1e-6 || (r0 <= 1e-6 && r1 <= 1e-6) {
		return
	}
	dir := dinrVecScale(axis, 1.0/length)
	ref := [3]float64{0, 1, 0}
	if math.Abs(dir[1]) > 0.92 {
		ref = [3]float64{1, 0, 0}
	}
	right := dinrVecNorm(dinrVecCross(ref, dir))
	fwd := dinrVecNorm(dinrVecCross(dir, right))

	slope := (r0 - r1) / length
	base := uint32(len(b.Pos))
	for i := 0; i <= segs; i++ {
		u := float64(i) / float64(segs)
		ang := u * 2.0 * math.Pi
		ca, sa := math.Cos(ang), math.Sin(ang)
		radDir := dinrVecAdd(dinrVecScale(right, ca), dinrVecScale(fwd, sa))
		nrm := dinrVecNorm(dinrVecAdd(radDir, dinrVecScale(dir, slope)))

		v0 := dinrVecAdd(p0, dinrVecScale(radDir, r0))
		v1 := dinrVecAdd(p1, dinrVecScale(radDir, r1))
		b.AddVertex(v0, nrm, u*2.0*math.Pi*max(r0, r1), 0)
		b.AddVertex(v1, nrm, u*2.0*math.Pi*max(r0, r1), length)
	}
	for i := 0; i < segs; i++ {
		k0 := base + uint32(2*i)
		k1 := k0 + 1
		k2 := k0 + 2
		k3 := k0 + 3
		b.Idx = append(b.Idx, k0, k2, k3, k0, k3, k1)
	}

	if cap0 && r0 > 1e-6 {
		n0 := dinrVecScale(dir, -1)
		cIdx := b.AddVertex(p0, n0, 0.5, 0.5)
		ringStart := uint32(len(b.Pos))
		for i := 0; i <= segs; i++ {
			ang := float64(i) / float64(segs) * 2.0 * math.Pi
			ca, sa := math.Cos(ang), math.Sin(ang)
			radDir := dinrVecAdd(dinrVecScale(right, ca), dinrVecScale(fwd, sa))
			pt := dinrVecAdd(p0, dinrVecScale(radDir, r0))
			b.AddVertex(pt, n0, 0.5+0.5*ca, 0.5+0.5*sa)
		}
		for i := 0; i < segs; i++ {
			b.Idx = append(b.Idx, cIdx, ringStart+uint32(i+1), ringStart+uint32(i))
		}
	}
	if cap1 && r1 > 1e-6 {
		cIdx := b.AddVertex(p1, dir, 0.5, 0.5)
		ringStart := uint32(len(b.Pos))
		for i := 0; i <= segs; i++ {
			ang := float64(i) / float64(segs) * 2.0 * math.Pi
			ca, sa := math.Cos(ang), math.Sin(ang)
			radDir := dinrVecAdd(dinrVecScale(right, ca), dinrVecScale(fwd, sa))
			pt := dinrVecAdd(p1, dinrVecScale(radDir, r1))
			b.AddVertex(pt, dir, 0.5+0.5*ca, 0.5+0.5*sa)
		}
		for i := 0; i < segs; i++ {
			b.Idx = append(b.Idx, cIdx, ringStart+uint32(i), ringStart+uint32(i+1))
		}
	}
}

// addLatheY revolves a 2D (radius, y) profile around the local Y axis centered at (cx, cy, cz).
func (b *dinrMeshBuilder) AddLatheY(cx, cy, cz float64, profile [][2]float64, segs int, capBottom, capTop bool) {
	if len(profile) < 2 || segs < 8 {
		return
	}
	nPts := len(profile)
	vCoord := make([]float64, nPts)
	for i := 1; i < nPts; i++ {
		dr := profile[i][0] - profile[i-1][0]
		dy := profile[i][1] - profile[i-1][1]
		vCoord[i] = vCoord[i-1] + math.Sqrt(dr*dr+dy*dy)
	}

	base := uint32(len(b.Pos))
	stride := uint32(segs + 1)
	for j := 0; j < nPts; j++ {
		r, py := profile[j][0], profile[j][1]
		var dr, dy float64
		switch {
		case j == 0:
			dr = profile[1][0] - profile[0][0]
			dy = profile[1][1] - profile[0][1]
		case j == nPts-1:
			dr = profile[j][0] - profile[j-1][0]
			dy = profile[j][1] - profile[j-1][1]
		default:
			dr = profile[j+1][0] - profile[j-1][0]
			dy = profile[j+1][1] - profile[j-1][1]
		}
		nr, ny := dy, -dr
		nl := math.Sqrt(nr*nr + ny*ny)
		if nl < 1e-9 {
			nr, ny = 1, 0
		} else {
			nr, ny = nr/nl, ny/nl
		}

		for i := 0; i <= segs; i++ {
			u := float64(i) / float64(segs)
			ang := u * 2.0 * math.Pi
			ca, sa := math.Cos(ang), math.Sin(ang)
			pt := [3]float64{cx + r*ca, cy + py, cz + r*sa}
			nrm := [3]float64{nr * ca, ny, nr * sa}
			b.AddVertex(pt, nrm, u, vCoord[j])
		}
	}

	for j := 0; j < nPts-1; j++ {
		for i := 0; i < segs; i++ {
			a := base + uint32(j)*stride + uint32(i)
			aNext := a + 1
			c := a + stride
			cNext := c + 1
			b.Idx = append(b.Idx, a, c, cNext, a, cNext, aNext)
		}
	}

	if capBottom && profile[0][0] > 1e-5 {
		r, py := profile[0][0], profile[0][1]
		n0 := [3]float64{0, -1, 0}
		cIdx := b.AddVertex([3]float64{cx, cy + py, cz}, n0, 0.5, 0.5)
		ringStart := uint32(len(b.Pos))
		for i := 0; i <= segs; i++ {
			ang := float64(i) / float64(segs) * 2.0 * math.Pi
			ca, sa := math.Cos(ang), math.Sin(ang)
			b.AddVertex([3]float64{cx + r*ca, cy + py, cz + r*sa}, n0, 0.5+0.5*ca, 0.5+0.5*sa)
		}
		for i := 0; i < segs; i++ {
			b.Idx = append(b.Idx, cIdx, ringStart+uint32(i), ringStart+uint32(i+1))
		}
	}
	if capTop && profile[nPts-1][0] > 1e-5 {
		r, py := profile[nPts-1][0], profile[nPts-1][1]
		n1 := [3]float64{0, 1, 0}
		cIdx := b.AddVertex([3]float64{cx, cy + py, cz}, n1, 0.5, 0.5)
		ringStart := uint32(len(b.Pos))
		for i := 0; i <= segs; i++ {
			ang := float64(i) / float64(segs) * 2.0 * math.Pi
			ca, sa := math.Cos(ang), math.Sin(ang)
			b.AddVertex([3]float64{cx + r*ca, cy + py, cz + r*sa}, n1, 0.5+0.5*ca, 0.5+0.5*sa)
		}
		for i := 0; i < segs; i++ {
			b.Idx = append(b.Idx, cIdx, ringStart+uint32(i+1), ringStart+uint32(i))
		}
	}
}

// addTorusY appends a horizontal torus ring in the XZ plane centered at (cx, cy, cz).
func (b *dinrMeshBuilder) AddTorusY(cx, cy, cz, majorR, minorR float64, majorSegs, minorSegs int) {
	if majorR <= 1e-5 || minorR <= 1e-5 || majorSegs < 8 || minorSegs < 6 {
		return
	}
	base := uint32(len(b.Pos))
	stride := uint32(minorSegs + 1)
	for i := 0; i <= majorSegs; i++ {
		u := float64(i) / float64(majorSegs)
		theta := u * 2.0 * math.Pi
		ct, st := math.Cos(theta), math.Sin(theta)
		for j := 0; j <= minorSegs; j++ {
			v := float64(j) / float64(minorSegs)
			phi := v * 2.0 * math.Pi
			cp, sp := math.Cos(phi), math.Sin(phi)
			rr := majorR + minorR*cp
			px := cx + rr*ct
			py := cy + minorR*sp
			pz := cz + rr*st
			nrm := [3]float64{cp * ct, sp, cp * st}
			b.AddVertex([3]float64{px, py, pz}, nrm, u, v)
		}
	}
	for i := 0; i < majorSegs; i++ {
		for j := 0; j < minorSegs; j++ {
			a := base + uint32(i)*stride + uint32(j)
			aNext := a + 1
			c := a + stride
			cNext := c + 1
			b.Idx = append(b.Idx, a, c, cNext, a, cNext, aNext)
		}
	}
}

// addTubePath sweeps a circular tube of radius r along a polyline path of 3D points.
func (b *dinrMeshBuilder) AddTubePath(pts [][3]float64, r float64, segs int, capEnds bool) {
	if len(pts) < 2 || r <= 1e-6 {
		return
	}
	for i := 0; i < len(pts)-1; i++ {
		b.AddCylinder(pts[i], pts[i+1], r, r, segs, capEnds && i == 0, capEnds && i == len(pts)-2)
		if i > 0 {
			b.AddSphere(pts[i], r*1.02, 8, 6)
		}
	}
}

// addSphere appends a UV sphere centered at center with radius r.
func (b *dinrMeshBuilder) AddSphere(center [3]float64, r float64, lonSegs, latSegs int) {
	if r <= 1e-6 || lonSegs < 6 || latSegs < 4 {
		return
	}
	base := uint32(len(b.Pos))
	stride := uint32(lonSegs + 1)
	for j := 0; j <= latSegs; j++ {
		v := float64(j) / float64(latSegs)
		phi := (v - 0.5) * math.Pi
		cp, sp := math.Cos(phi), math.Sin(phi)
		for i := 0; i <= lonSegs; i++ {
			u := float64(i) / float64(lonSegs)
			theta := u * 2.0 * math.Pi
			ct, st := math.Cos(theta), math.Sin(theta)
			nx, ny, nz := cp*ct, sp, cp*st
			pt := [3]float64{center[0] + r*nx, center[1] + r*ny, center[2] + r*nz}
			b.AddVertex(pt, [3]float64{nx, ny, nz}, u, v)
		}
	}
	for j := 0; j < latSegs; j++ {
		for i := 0; i < lonSegs; i++ {
			a := base + uint32(j)*stride + uint32(i)
			aNext := a + 1
			c := a + stride
			cNext := c + 1
			b.Idx = append(b.Idx, a, cNext, c, a, aNext, cNext)
		}
	}
}

func (b *dinrMeshBuilder) ScaleShift(sx, sy, sz, dy float64) {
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
		nn := dinrVecNorm([3]float64{
			float64(n.X) * invSx,
			float64(n.Y) * invSy,
			float64(n.Z) * invSz,
		})
		b.Nrm[i] = math3d.Vec3{X: float32(nn[0]), Y: float32(nn[1]), Z: float32(nn[2])}
	}
}

func dinrSetBoundsY(bs *dinrBuilderSet) (float64, float64) {
	minY := math.Inf(1)
	maxY := math.Inf(-1)
	for _, b := range dinrAllBuilders(bs) {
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

func dinrAppendSet(dst, src *dinrBuilderSet, offset [3]float64, rx, ry, rz, scale float64) {
	dstList := dinrAllBuilders(dst)
	srcList := dinrAllBuilders(src)
	for k := range dstList {
		d, s := dstList[k], srcList[k]
		if len(s.Pos) == 0 {
			continue
		}
		base := uint32(len(d.Pos))
		for i := range s.Pos {
			p := [3]float64{float64(s.Pos[i].X) * scale, float64(s.Pos[i].Y) * scale, float64(s.Pos[i].Z) * scale}
			pr := dinrVecAdd(offset, dinrRotateEuler(p, rx, ry, rz))
			n := [3]float64{float64(s.Nrm[i].X), float64(s.Nrm[i].Y), float64(s.Nrm[i].Z)}
			nr := dinrVecNorm(dinrRotateEuler(n, rx, ry, rz))
			d.Pos = append(d.Pos, math3d.Vec3{X: float32(pr[0]), Y: float32(pr[1]), Z: float32(pr[2])})
			d.Nrm = append(d.Nrm, math3d.Vec3{X: float32(nr[0]), Y: float32(nr[1]), Z: float32(nr[2])})
			d.Uv = append(d.Uv, s.Uv[i])
		}
		for _, idx := range s.Idx {
			d.Idx = append(d.Idx, base+idx)
		}
	}
}

// --- Shared diner sub-props ---

func dinrAddNapkinDispenser(bs *dinrBuilderSet, cx, baseY, cz, rotY float64) {
	var sub dinrBuilderSet
	// Chrome rectangular dispenser body with arched top lip
	sub.chrome.AddBox(0, 0.01, 0, 0.105, 0.02, 0.085)
	sub.chrome.AddBox(0, 0.075, 0, 0.095, 0.11, 0.075)
	sub.chrome.AddCylinder([3]float64{-0.0475, 0.13, 0}, [3]float64{0.0475, 0.13, 0}, 0.0375, 0.0375, 12, true, true)
	// White paper napkin peeking from front/back slot
	sub.tileLight.AddBox(0, 0.085, 0, 0.068, 0.068, 0.079)
	dinrAppendSet(bs, &sub, [3]float64{cx, baseY, cz}, 0, rotY, 0, 1.0)
}

func dinrAddSqueezeBottle(bs *dinrBuilderSet, cx, baseY, cz float64, isMustard bool) {
	target := &bs.condimentRed
	if isMustard {
		target = &bs.condimentYellow
	}
	profile := [][2]float64{
		{0.024, 0.000},
		{0.026, 0.008},
		{0.026, 0.115},
		{0.023, 0.132},
		{0.015, 0.142},
		{0.015, 0.152},
		{0.004, 0.188},
		{0.002, 0.194},
	}
	target.AddLatheY(cx, baseY, cz, profile, 12, true, true)
	// Paper label band
	bs.tileLight.AddCylinder([3]float64{cx, baseY + 0.042, cz}, [3]float64{cx, baseY + 0.095, cz}, 0.0268, 0.0268, 12, false, false)
}

func dinrAddSaltShaker(bs *dinrBuilderSet, cx, baseY, cz float64, isPepper bool) {
	// Fluted glass body
	bs.clearGlass.AddCylinder([3]float64{cx, baseY, cz}, [3]float64{cx, baseY + 0.068, cz}, 0.018, 0.015, 8, true, true)
	// Inner salt or pepper fill
	if isPepper {
		bs.coffeeDark.AddCylinder([3]float64{cx, baseY + 0.004, cz}, [3]float64{cx, baseY + 0.048, cz}, 0.014, 0.012, 8, true, true)
	} else {
		bs.tileLight.AddCylinder([3]float64{cx, baseY + 0.004, cz}, [3]float64{cx, baseY + 0.052, cz}, 0.014, 0.012, 8, true, true)
	}
	// Domed chrome screw cap
	capProf := [][2]float64{
		{0.016, 0.066},
		{0.016, 0.076},
		{0.012, 0.084},
		{0.003, 0.088},
	}
	bs.chrome.AddLatheY(cx, baseY, cz, capProf, 10, true, true)
}

func dinrAddPieDome(bs *dinrBuilderSet, cx, baseY, cz float64) {
	// Chrome cake pedestal stand
	standProf := [][2]float64{
		{0.085, 0.000},
		{0.072, 0.016},
		{0.022, 0.032},
		{0.020, 0.072},
		{0.165, 0.084},
		{0.172, 0.094},
		{0.162, 0.098},
	}
	bs.chrome.AddLatheY(cx, baseY, cz, standProf, 18, true, true)

	// Golden crust cherry pie resting on the platter
	pieY := baseY + 0.098
	bs.condimentYellow.AddCylinder([3]float64{cx, pieY, cz}, [3]float64{cx, pieY + 0.038, cz}, 0.118, 0.132, 18, true, true)
	bs.condimentRed.AddCylinder([3]float64{cx, pieY + 0.036, cz}, [3]float64{cx, pieY + 0.044, cz}, 0.114, 0.110, 18, false, true)
	// Crimped lattice crust strips
	for i := -2; i <= 2; i++ {
		off := float64(i) * 0.036
		span := math.Sqrt(max(0.0004, 0.112*0.112-off*off)) * 2.0
		bs.condimentYellow.AddBox(cx+off, pieY+0.046, cz, 0.012, 0.006, span)
		bs.condimentYellow.AddBox(cx, pieY+0.048, cz+off, span, 0.006, 0.012)
	}

	// Translucent glass pie dome with top knob
	domeProf := [][2]float64{
		{0.155, 0.096},
		{0.155, 0.165},
		{0.146, 0.205},
		{0.120, 0.238},
		{0.076, 0.260},
		{0.024, 0.270},
		{0.010, 0.274},
		{0.020, 0.292},
		{0.018, 0.306},
		{0.004, 0.312},
	}
	bs.clearGlass.AddLatheY(cx, baseY, cz, domeProf, 20, false, true)
}

func dinrAddCoffeeCarafe(bs *dinrBuilderSet, cx, baseY, cz, rotY float64) {
	var sub dinrBuilderSet
	// Chrome & black warming burner pad
	sub.chrome.AddCylinder([3]float64{0, 0, 0}, [3]float64{0, 0.022, 0}, 0.088, 0.084, 16, true, true)
	sub.tileDark.AddCylinder([3]float64{0, 0.022, 0}, [3]float64{0, 0.028, 0}, 0.072, 0.072, 16, false, true)

	// Glass coffee carafe body
	carafeProf := [][2]float64{
		{0.056, 0.028},
		{0.074, 0.060},
		{0.076, 0.098},
		{0.062, 0.132},
		{0.044, 0.156},
		{0.048, 0.178},
		{0.052, 0.188},
	}
	sub.clearGlass.AddLatheY(0, 0, 0, carafeProf, 16, true, false)

	// Dark brewed coffee fill inside lower half
	coffeeProf := [][2]float64{
		{0.052, 0.032},
		{0.070, 0.062},
		{0.071, 0.098},
		{0.064, 0.114},
	}
	sub.coffeeDark.AddLatheY(0, 0, 0, coffeeProf, 16, true, true)

	// Black collar, lid & curved handle
	sub.tileDark.AddCylinder([3]float64{0, 0.154, 0}, [3]float64{0, 0.194, 0}, 0.048, 0.052, 16, false, true)
	sub.chrome.AddCylinder([3]float64{0, 0.194, 0}, [3]float64{0, 0.204, 0}, 0.038, 0.032, 14, false, true)
	handlePts := [][3]float64{
		{0.048, 0.174, 0},
		{0.098, 0.168, 0},
		{0.105, 0.118, 0},
		{0.094, 0.072, 0},
		{0.068, 0.062, 0},
	}
	sub.tileDark.AddTubePath(handlePts, 0.0085, 8, true)

	dinrAppendSet(bs, &sub, [3]float64{cx, baseY, cz}, 0, rotY, 0, 1.0)
}

func dinrAddChromeBarstool(bs *dinrBuilderSet, cx, baseY, cz, seatH, rotY float64) {
	var sub dinrBuilderSet
	// Flared chrome floor base
	baseProf := [][2]float64{
		{0.205, 0.000},
		{0.205, 0.014},
		{0.175, 0.032},
		{0.065, 0.060},
		{0.036, 0.088},
	}
	sub.chrome.AddLatheY(0, 0, 0, baseProf, 18, true, true)
	// Central chrome hydraulic column
	sub.chrome.AddCylinder([3]float64{0, 0.084, 0}, [3]float64{0, seatH - 0.10, 0}, 0.032, 0.030, 14, false, true)
	// Footrest ring + 4 radial spokes
	footY := seatH * 0.34
	sub.chrome.AddTorusY(0, footY, 0, 0.175, 0.011, 20, 8)
	for i := 0; i < 4; i++ {
		ang := float64(i) * math.Pi * 0.5
		sub.chrome.AddCylinder(
			[3]float64{0, footY, 0},
			[3]float64{0.172 * math.Cos(ang), footY, 0.172 * math.Sin(ang)},
			0.009, 0.009, 8, false, false,
		)
	}
	// Swivel chrome seat pan & ribbed chrome band
	sub.chrome.AddCylinder([3]float64{0, seatH - 0.11, 0}, [3]float64{0, seatH - 0.075, 0}, 0.085, 0.175, 18, true, true)
	sub.chrome.AddTorusY(0, seatH-0.065, 0, 0.184, 0.012, 22, 8)
	// Glossy vinyl round cushion with contrasting white piping ring
	cushProf := [][2]float64{
		{0.180, seatH - 0.072},
		{0.185, seatH - 0.035},
		{0.182, seatH - 0.008},
		{0.155, seatH + 0.010},
		{0.090, seatH + 0.018},
		{0.002, seatH + 0.020},
	}
	sub.vinyl.AddLatheY(0, 0, 0, cushProf, 22, false, true)
	sub.vinylPiping.AddTorusY(0, seatH-0.006, 0, 0.178, 0.007, 22, 6)

	dinrAppendSet(bs, &sub, [3]float64{cx, baseY, cz}, 0, rotY, 0, 1.0)
}

func dinrAddTulipMilkshakeGlass(bs *dinrBuilderSet, cx, baseY, cz float64, chocolate bool, rotY float64) {
	var sub dinrBuilderSet
	// Fluted tulip milkshake glass profile
	glassProf := [][2]float64{
		{0.036, 0.000},
		{0.036, 0.010},
		{0.018, 0.026},
		{0.024, 0.078},
		{0.036, 0.145},
		{0.044, 0.195},
		{0.046, 0.205},
	}
	sub.clearGlass.AddLatheY(0, 0, 0, glassProf, 14, true, false)

	// Milkshake liquid inside (strawberry pink/red or chocolate)
	fillProf := [][2]float64{
		{0.015, 0.030},
		{0.021, 0.078},
		{0.032, 0.145},
		{0.039, 0.184},
	}
	if chocolate {
		sub.coffeeDark.AddLatheY(0, 0, 0, fillProf, 14, true, true)
	} else {
		sub.condimentRed.AddLatheY(0, 0, 0, fillProf, 14, true, true)
	}

	// Whipped cream swirl mound + red maraschino cherry
	whipProf := [][2]float64{
		{0.036, 0.184},
		{0.032, 0.202},
		{0.020, 0.218},
		{0.005, 0.228},
	}
	sub.tileLight.AddLatheY(0, 0, 0, whipProf, 12, false, true)
	sub.condimentRed.AddSphere([3]float64{0.006, 0.230, 0.004}, 0.010, 10, 6)

	// Angled striped drinking straw
	sub.vinylPiping.AddCylinder([3]float64{-0.010, 0.165, 0}, [3]float64{-0.046, 0.268, 0.008}, 0.0032, 0.0032, 8, false, true)

	dinrAppendSet(bs, &sub, [3]float64{cx, baseY, cz}, 0, rotY, 0, 1.0)
}

func dinrAddCoffeeMug(bs *dinrBuilderSet, cx, baseY, cz, rotY float64) {
	var sub dinrBuilderSet
	sub.tileLight.AddCylinder([3]float64{0, 0, 0}, [3]float64{0, 0.092, 0}, 0.038, 0.041, 14, true, true)
	sub.coffeeDark.AddCylinder([3]float64{0, 0.082, 0}, [3]float64{0, 0.093, 0}, 0.034, 0.034, 14, false, true)
	handlePts := [][3]float64{
		{0.038, 0.072, 0},
		{0.062, 0.068, 0},
		{0.062, 0.026, 0},
		{0.037, 0.022, 0},
	}
	sub.tileLight.AddTubePath(handlePts, 0.006, 8, true)
	dinrAppendSet(bs, &sub, [3]float64{cx, baseY, cz}, 0, rotY, 0, 1.0)
}

// --- Preset 1: diner-booth ---

func dinrBuildDinerBooth(bs *dinrBuilderSet, w, d, h float64, rng *dinrRNG) {
	benchW := w * 0.92
	benchD := d * 0.28
	seatH := 0.46
	backH := h

	// Twin facing ribbed vinyl bench seats at z = -zOff and z = +zOff
	zOff := d*0.5 - benchD*0.5
	for _, sign := range []float64{-1.0, 1.0} {
		bz := sign * zOff
		// Dark recessed plinth base with chrome kick strip
		bs.tileDark.AddBox(0, 0.12, bz, benchW-0.06, 0.24, benchD-0.06)
		bs.chrome.AddBox(0, 0.025, bz-sign*(benchD*0.5-0.02), benchW-0.04, 0.05, 0.018)

		// Seat cushion deck
		bs.vinyl.AddBox(0, seatH-0.08, bz, benchW, 0.16, benchD)
		// Rounded front seat bolster + white piping
		frontZ := bz - sign*(benchD*0.5-0.02)
		bs.vinyl.AddCylinder([3]float64{-benchW * 0.5, seatH - 0.04, frontZ}, [3]float64{benchW * 0.5, seatH - 0.04, frontZ}, 0.065, 0.065, 12, true, true)
		bs.vinylPiping.AddCylinder([3]float64{-benchW * 0.5, seatH + 0.01, frontZ - sign*0.02}, [3]float64{benchW * 0.5, seatH + 0.01, frontZ - sign*0.02}, 0.011, 0.011, 8, true, true)

		// Tall backrest shell & outer painted steel back panel
		backZ := bz + sign*(benchD*0.5-0.09)
		backBodyH := backH - seatH + 0.06
		bs.paintedSteel.AddBox(0, backH*0.5, bz+sign*(benchD*0.5-0.02), benchW+0.02, backH-0.04, 0.04)
		bs.vinyl.AddBox(0, seatH+backBodyH*0.5-0.06, backZ, benchW-0.02, backBodyH, 0.12)

		// Classic 1950s vertical ribbed vinyl channels across the backrest
		numRibs := 7
		ribStep := (benchW - 0.14) / float64(numRibs)
		for i := 0; i < numRibs; i++ {
			rx := -(benchW-0.14)*0.5 + (float64(i)+0.5)*ribStep
			ribZ := backZ - sign*0.055
			bs.vinyl.AddCylinder(
				[3]float64{rx, seatH + 0.02, ribZ},
				[3]float64{rx, backH - 0.07, ribZ},
				ribStep*0.42, ribStep*0.42, 10, true, true,
			)
		}
		// Contrasting white horizontal accent stripe & top bolster roll
		bs.vinylPiping.AddBox(0, backH-0.22, backZ-sign*0.075, benchW-0.04, 0.045, 0.035)
		bs.vinyl.AddCylinder([3]float64{-benchW * 0.5, backH - 0.045, backZ}, [3]float64{benchW * 0.5, backH - 0.045, backZ}, 0.065, 0.065, 12, true, true)
		bs.chrome.AddCylinder([3]float64{-benchW * 0.51, backH - 0.045, bz + sign*(benchD*0.5-0.01)}, [3]float64{benchW * 0.51, backH - 0.045, bz + sign*(benchD*0.5-0.01)}, 0.016, 0.016, 10, true, true)

		// Chrome side end-frame trim
		for _, sx := range []float64{-1.0, 1.0} {
			ex := sx * (benchW*0.5 + 0.012)
			bs.chrome.AddBox(ex, seatH*0.5, bz, 0.024, seatH, benchD)
			bs.chrome.AddBox(ex, backH*0.5, backZ, 0.024, backH-0.02, 0.16)
		}
	}

	// Center Formica dining table with grooved chrome rim & central chrome pedestal
	tableW := w * 0.80
	tableD := d * 0.42
	tableH := 0.76
	// Flared chrome floor base + twin upright support columns
	for _, px := range []float64{-tableW * 0.24, tableW * 0.24} {
		pedProf := [][2]float64{
			{0.16, 0.000},
			{0.15, 0.020},
			{0.055, 0.048},
			{0.042, 0.065},
		}
		bs.chrome.AddLatheY(px, 0, 0, pedProf, 16, true, true)
		bs.chrome.AddCylinder([3]float64{px, 0.06, 0}, [3]float64{px, tableH - 0.045, 0}, 0.036, 0.036, 14, false, true)
	}
	bs.tileDark.AddBox(0, tableH-0.055, 0, tableW*0.64, 0.035, tableD*0.55)

	// Formica tabletop slab + thick wrap-around chrome bumper rim
	bs.formica.AddBox(0, tableH-0.02, 0, tableW-0.02, 0.04, tableD-0.02)
	bs.chrome.AddBox(0, tableH-0.02, tableD*0.5, tableW+0.01, 0.046, 0.022)
	bs.chrome.AddBox(0, tableH-0.02, -tableD*0.5, tableW+0.01, 0.046, 0.022)
	bs.chrome.AddBox(tableW*0.5, tableH-0.02, 0, 0.022, 0.046, tableD+0.01)
	bs.chrome.AddBox(-tableW*0.5, tableH-0.02, 0, 0.022, 0.046, tableD+0.01)
	// Rounded chrome corner caps
	for _, sx := range []float64{-1, 1} {
		for _, sz := range []float64{-1, 1} {
			bs.chrome.AddCylinder(
				[3]float64{sx * tableW * 0.5, tableH - 0.043, sz * tableD * 0.5},
				[3]float64{sx * tableW * 0.5, tableH + 0.003, sz * tableD * 0.5},
				0.018, 0.018, 10, true, true,
			)
		}
	}

	// Tabletop props: napkin dispenser, ketchup & mustard bottles, salt & pepper shakers, coffee mugs
	jx := rng.RangeF(-0.04, 0.04)
	jz := rng.RangeF(-0.03, 0.03)
	dinrAddNapkinDispenser(bs, -tableW*0.30+jx, tableH, -0.02+jz, rng.RangeF(-0.18, 0.18))
	dinrAddSqueezeBottle(bs, -tableW*0.16+jx, tableH, -0.06+jz, false) // ketchup
	dinrAddSqueezeBottle(bs, -tableW*0.11+jx, tableH, 0.04+jz, true)   // mustard
	dinrAddSaltShaker(bs, -tableW*0.21+jx, tableH, 0.08+jz, false)     // salt
	dinrAddSaltShaker(bs, -tableW*0.25+jx, tableH, 0.06+jz, true)      // pepper
	dinrAddCoffeeMug(bs, tableW*0.22+jx, tableH, -0.14+jz, rng.RangeF(-0.4, 0.4))
	dinrAddCoffeeMug(bs, tableW*0.18-jx, tableH, 0.15-jz, rng.RangeF(2.5, 3.3))
}

// --- Preset 2: chrome-counter ---

func dinrBuildChromeCounter(bs *dinrBuilderSet, w, d, h float64, rng *dinrRNG) {
	counterH := 1.02
	counterD := 0.68
	counterZ := -d*0.5 + counterD*0.5 + 0.08
	mainW := w - 0.48

	// Recessed dark kickplate & front painted steel apron
	bs.tileDark.AddBox(-0.10, 0.06, counterZ, mainW, 0.12, counterD-0.10)
	bs.paintedSteel.AddBox(-0.10, 0.54, counterZ, mainW, counterH-0.16, counterD-0.04)

	// Curved rounded right end of the lunch counter
	curveX := -0.10 + mainW*0.5
	bs.tileDark.AddCylinder([3]float64{curveX, 0, counterZ}, [3]float64{curveX, 0.12, counterZ}, (counterD-0.10)*0.5, (counterD-0.10)*0.5, 18, true, true)
	bs.paintedSteel.AddCylinder([3]float64{curveX, 0.12, counterZ}, [3]float64{curveX, counterH - 0.04, counterZ}, (counterD-0.04)*0.5, (counterD-0.04)*0.5, 18, false, true)

	// 3 horizontal polished chrome speed-stripes wrapping front & curved end
	frontFaceZ := counterZ + (counterD-0.04)*0.5
	for _, sy := range []float64{0.34, 0.56, 0.78} {
		bs.chrome.AddBox(-0.10, sy, frontFaceZ+0.008, mainW, 0.032, 0.018)
		bs.chrome.AddTorusY(curveX, sy, counterZ, (counterD-0.03)*0.5, 0.014, 18, 8)
	}
	// Recessed glowing neon under-lip strip beneath the countertop overhang
	bs.neonSecondary.AddBox(-0.10, counterH-0.075, frontFaceZ+0.025, mainW-0.08, 0.018, 0.018)

	// Cantilevered Formica countertop slab + thick chrome edge banding
	topD := counterD + 0.16
	bs.formica.AddBox(-0.10, counterH-0.025, counterZ+0.05, mainW, 0.05, topD)
	bs.formica.AddCylinder([3]float64{curveX, counterH - 0.05, counterZ + 0.05}, [3]float64{curveX, counterH, counterZ + 0.05}, topD*0.5, topD*0.5, 20, true, true)

	// Chrome front & rear bumper trim
	bs.chrome.AddBox(-0.10, counterH-0.025, counterZ+0.05+topD*0.5, mainW, 0.054, 0.022)
	bs.chrome.AddBox(-0.10, counterH-0.025, counterZ+0.05-topD*0.5, mainW, 0.054, 0.022)
	bs.chrome.AddBox(-0.10-mainW*0.5, counterH-0.025, counterZ+0.05, 0.022, 0.054, topD)
	bs.chrome.AddTorusY(curveX, counterH-0.025, counterZ+0.05, topD*0.5+0.004, 0.024, 20, 8)

	// Raised tubular chrome footrest rail along front of counter
	railZ := frontFaceZ + 0.14
	railY := 0.22
	bs.chrome.AddCylinder([3]float64{-0.10 - mainW*0.48, railY, railZ}, [3]float64{curveX + 0.04, railY, railZ}, 0.016, 0.016, 12, true, true)
	for i := 0; i < 4; i++ {
		bx := -0.10 - mainW*0.42 + float64(i)*(mainW*0.28)
		bs.chrome.AddCylinder([3]float64{bx, 0, railZ}, [3]float64{bx, railY, railZ}, 0.014, 0.014, 10, true, true)
		bs.chrome.AddCylinder([3]float64{bx, railY, frontFaceZ}, [3]float64{bx, railY, railZ}, 0.012, 0.012, 8, false, false)
	}

	// 4 spinning chrome barstools lined up in front of the counter
	stoolZ := frontFaceZ + 0.44
	stoolStep := mainW / 4.0
	for i := 0; i < 4; i++ {
		sx := -0.10 - mainW*0.5 + (float64(i)+0.5)*stoolStep + rng.RangeF(-0.02, 0.02)
		sz := stoolZ + rng.RangeF(-0.025, 0.025)
		dinrAddChromeBarstool(bs, sx, 0, sz, 0.72, rng.RangeF(0, 2*math.Pi))
	}

	// Countertop hero props: glass pie dome, coffee carafe, napkin dispensers, mugs & condiments
	dinrAddPieDome(bs, -mainW*0.26, counterH, counterZ-0.04)
	dinrAddCoffeeCarafe(bs, mainW*0.18, counterH, counterZ-0.06, rng.RangeF(-0.4, 0.4))
	dinrAddNapkinDispenser(bs, -0.02, counterH, counterZ+0.14, rng.RangeF(-0.15, 0.15))
	dinrAddSqueezeBottle(bs, 0.34, counterH, counterZ+0.12, false)
	dinrAddSqueezeBottle(bs, 0.42, counterH, counterZ+0.15, true)
	dinrAddCoffeeMug(bs, -0.45, counterH, counterZ+0.20, rng.RangeF(0, 6.28))
	dinrAddCoffeeMug(bs, 0.72, counterH, counterZ+0.18, rng.RangeF(0, 6.28))
	_ = h
}

// --- Preset 3: jukebox ---

func dinrBuildJukebox(bs *dinrBuilderSet, w, d, h float64, rng *dinrRNG) {
	// Heavy base plinth with chrome toe-kick
	baseH := 0.12
	bs.tileDark.AddBox(0, baseH*0.5, 0, w*0.96, baseH, d*0.96)
	bs.chrome.AddBox(0, 0.035, d*0.485, w*0.94, 0.05, 0.022)

	// Main lower cabinet body up to arch springline
	archR := w * 0.48
	springY := h - archR
	if springY < 0.75 {
		springY = 0.75
		archR = h - springY
	}
	bodyH := springY - baseH
	bs.paintedSteel.AddBox(0, baseH+bodyH*0.5, -0.02, w*0.86, bodyH, d*0.86)

	// Semicircular cathedral arch top body (segmented extrusion along Z)
	archSegs := 18
	for i := 0; i < archSegs; i++ {
		a0 := float64(i) / float64(archSegs) * math.Pi
		a1 := float64(i+1) / float64(archSegs) * math.Pi
		am := 0.5 * (a0 + a1)
		segLen := archR * (a1 - a0) * 1.06
		// Outer painted cabinet shell
		cx := math.Cos(am) * (archR - 0.05)
		cy := springY + math.Sin(am)*(archR-0.05)
		bs.paintedSteel.AddRotatedBox([3]float64{cx, cy, -0.02}, [3]float64{0.10, segLen, d * 0.86}, 0, 0, am)

		// Glowing outer neon arch tube (primary)
		nx := math.Cos(am) * (archR - 0.025)
		ny := springY + math.Sin(am)*(archR-0.025)
		bs.neonPrimary.AddRotatedBox([3]float64{nx, ny, d*0.43 + 0.01}, [3]float64{0.055, segLen, 0.055}, 0, 0, am)

		// Inner warm glowing bubble-tube arch
		wx := math.Cos(am) * (archR - 0.085)
		wy := springY + math.Sin(am)*(archR-0.085)
		bs.warmGlow.AddRotatedBox([3]float64{wx, wy, d*0.42 + 0.015}, [3]float64{0.042, segLen, 0.042}, 0, 0, am)

		// Chrome arch rib banding
		if i%3 == 0 {
			bs.chrome.AddRotatedBox([3]float64{nx, ny, d*0.43 + 0.025}, [3]float64{0.13, 0.026, 0.06}, 0, 0, am)
		}
	}

	// Twin vertical side neon bubble pilasters (left & right columns)
	for _, sx := range []float64{-1.0, 1.0} {
		px := sx * (archR - 0.025)
		bs.neonPrimary.AddCylinder([3]float64{px, baseH + 0.04, d * 0.43}, [3]float64{px, springY + 0.01, d * 0.43}, 0.032, 0.032, 12, true, true)
		bs.warmGlow.AddCylinder([3]float64{sx * (archR - 0.085), baseH + 0.06, d * 0.42}, [3]float64{sx * (archR - 0.085), springY + 0.01, d * 0.42}, 0.024, 0.024, 10, true, true)
		// Chrome pilaster rings
		for k := 0; k < 4; k++ {
			ry := baseH + 0.18 + float64(k)*((springY-baseH-0.24)/3.0)
			bs.chrome.AddBox(px, ry, d*0.43, 0.09, 0.028, 0.08)
		}
	}

	// Upper arched record-display bay with clear glass window
	bayY := springY + archR*0.18
	bs.tileDark.AddBox(0, bayY, d*0.18, w*0.64, archR*0.86, 0.24)
	// Tilted vinyl LP record on chrome turntable platter inside display bay
	recY := bayY - 0.08
	bs.chrome.AddCylinder([3]float64{0, recY, d * 0.24}, [3]float64{0, recY + 0.02, d * 0.24}, 0.145, 0.145, 20, true, true)
	bs.coffeeDark.AddCylinder([3]float64{0, recY + 0.02, d * 0.24}, [3]float64{0, recY + 0.028, d * 0.24}, 0.135, 0.135, 20, false, true)
	bs.condimentRed.AddCylinder([3]float64{0, recY + 0.028, d * 0.24}, [3]float64{0, recY + 0.032, d * 0.24}, 0.048, 0.048, 14, false, true)
	// Chrome tonearm
	armAngle := rng.RangeF(-0.18, 0.18)
	bs.chrome.AddCylinder(
		[3]float64{0.15, recY + 0.045, d * 0.20},
		[3]float64{0.05 + armAngle*0.1, recY + 0.038, d * 0.26},
		0.008, 0.006, 8, true, true,
	)
	// Clear glass curved display window pane
	bs.clearGlass.AddBox(0, bayY, d*0.41, w*0.64, archR*0.84, 0.018)

	// Middle chrome song-selector panel with backlit title strips & push-buttons
	selY := springY - 0.14
	bs.chrome.AddBox(0, selY, d*0.43, w*0.72, 0.24, 0.08)
	bs.warmGlow.AddBox(0, selY+0.03, d*0.472, w*0.60, 0.10, 0.014)
	// Row of chrome selector push-buttons + neon accent bar
	for i := 0; i < 8; i++ {
		bx := -w*0.26 + float64(i)*(w*0.52/7.0)
		bs.condimentRed.AddBox(bx, selY-0.065, d*0.478, 0.026, 0.022, 0.024)
	}
	bs.neonSecondary.AddBox(0, selY-0.115, d*0.465, w*0.64, 0.020, 0.022)

	// Lower speaker grille with glowing cloth & vertical polished chrome ribs
	grilleH := selY - 0.15 - baseH - 0.06
	grilleY := baseH + 0.06 + grilleH*0.5
	bs.warmGlow.AddBox(0, grilleY, d*0.40, w*0.62, grilleH, 0.02)
	bs.neonSecondary.AddBox(0, grilleY, d*0.415, w*0.56, grilleH*0.68, 0.014)
	numBars := 9
	for i := 0; i < numBars; i++ {
		gx := -w*0.28 + float64(i)*(w*0.56/float64(numBars-1))
		bs.chrome.AddCylinder([3]float64{gx, baseH + 0.06, d * 0.44}, [3]float64{gx, baseH + 0.06 + grilleH, d * 0.44}, 0.013, 0.013, 10, true, true)
	}
	// Center chrome emblem medallion
	bs.chrome.AddCylinder([3]float64{0, grilleY, d * 0.435}, [3]float64{0, grilleY, d * 0.468}, 0.085, 0.072, 16, true, true)
	bs.condimentYellow.AddCylinder([3]float64{0, grilleY, d * 0.468}, [3]float64{0, grilleY, d * 0.476}, 0.052, 0.048, 12, false, true)
}

// --- Preset 4: neon-sign ---

func dinrBuildNeonSign(bs *dinrBuilderSet, w, d, h float64, rng *dinrRNG) {
	// Heavy concrete/dark-steel footing & twin upright support poles
	bs.tileDark.AddBox(0, 0.14, 0, w*0.46, 0.28, d*0.85)
	poleOffX := w * 0.16
	poleH := h * 0.72
	for _, sx := range []float64{-1.0, 1.0} {
		px := sx * poleOffX
		bs.paintedSteel.AddCylinder([3]float64{px, 0.26, 0}, [3]float64{px, poleH, 0}, 0.062, 0.054, 14, true, true)
		bs.chrome.AddCylinder([3]float64{px, 0.26, 0}, [3]float64{px, 0.34, 0}, 0.088, 0.078, 14, true, true)
	}
	// Diagonal cross-bracing between support poles
	bs.paintedSteel.AddCylinder([3]float64{-poleOffX, 0.55, 0}, [3]float64{poleOffX, 1.25, 0}, 0.020, 0.020, 8, false, false)
	bs.paintedSteel.AddCylinder([3]float64{poleOffX, 0.55, 0}, [3]float64{-poleOffX, 1.25, 0}, 0.020, 0.020, 8, false, false)

	// Main backlit marquee cabinet box
	boxY := h * 0.56
	boxW := w * 0.76
	boxH := h * 0.26
	boxD := d * 0.46
	bs.paintedSteel.AddBox(0, boxY, 0, boxW, boxH, boxD)
	// Chrome border frame around front and back of marquee
	for _, sz := range []float64{-1.0, 1.0} {
		fz := sz * (boxD*0.5 + 0.012)
		bs.warmGlow.AddBox(0, boxY, sz*(boxD*0.5+0.004), boxW-0.12, boxH-0.12, 0.012)
		// Dark letter-track lines across the backlit face
		for r := -1; r <= 1; r++ {
			bs.tileDark.AddBox(0, boxY+float64(r)*(boxH*0.24), fz+sz*0.005, boxW-0.18, 0.018, 0.010)
		}
		// Neon border tube framing the marquee
		bs.neonSecondary.AddBox(0, boxY+boxH*0.5-0.02, fz+sz*0.012, boxW-0.04, 0.026, 0.026)
		bs.neonSecondary.AddBox(0, boxY-boxH*0.5+0.02, fz+sz*0.012, boxW-0.04, 0.026, 0.026)
		bs.neonSecondary.AddBox(-boxW*0.5+0.02, boxY, fz+sz*0.012, 0.026, boxH-0.04, 0.026)
		bs.neonSecondary.AddBox(boxW*0.5-0.02, boxY, fz+sz*0.012, 0.026, boxH-0.04, 0.026)
	}

	// Sweeping retro roadside arrow passing through the top of the sign
	arrowY := h * 0.78
	arrowShaftW := w * 0.72
	arrowH := h * 0.13
	bs.condimentRed.AddBox(-w*0.06, arrowY, 0, arrowShaftW, arrowH, boxD*0.82)
	// Arrowhead pointing +X (built from rotated steel + neon chevrons)
	headX := -w*0.06 + arrowShaftW*0.5
	bs.condimentRed.AddRotatedBox([3]float64{headX + 0.14, arrowY + arrowH*0.36, 0}, [3]float64{0.46, 0.11, boxD * 0.84}, 0, 0, -0.58)
	bs.condimentRed.AddRotatedBox([3]float64{headX + 0.14, arrowY - arrowH*0.36, 0}, [3]float64{0.46, 0.11, boxD * 0.84}, 0, 0, 0.58)

	// Glowing primary neon tubing along both sides of the arrow + chasing bulbs
	for _, sz := range []float64{-1.0, 1.0} {
		az := sz * (boxD*0.42 + 0.022)
		bs.neonPrimary.AddBox(-w*0.06, arrowY+arrowH*0.45, az, arrowShaftW, 0.028, 0.028)
		bs.neonPrimary.AddBox(-w*0.06, arrowY-arrowH*0.45, az, arrowShaftW, 0.028, 0.028)
		// Neon arrowhead V
		bs.neonPrimary.AddCylinder(
			[3]float64{headX - 0.02, arrowY + arrowH*0.82, az},
			[3]float64{headX + 0.34, arrowY, az},
			0.020, 0.020, 10, true, true,
		)
		bs.neonPrimary.AddCylinder(
			[3]float64{headX - 0.02, arrowY - arrowH*0.82, az},
			[3]float64{headX + 0.34, arrowY, az},
			0.020, 0.020, 10, true, true,
		)
		// Glowing marquee chasing bulbs along the arrow centerline
		for i := 0; i < 6; i++ {
			bx := -w*0.36 + float64(i)*(arrowShaftW/6.2)
			bs.warmGlow.AddSphere([3]float64{bx, arrowY, az + sz*0.012}, 0.028, 8, 6)
		}
	}

	// Iconic 5-pointed atomic star burst crowning the top-left of the sign
	starX := -w * 0.18
	starY := h * 0.91
	starR := h * 0.095
	rotOff := rng.RangeF(-0.08, 0.08)
	bs.condimentYellow.AddSphere([3]float64{starX, starY, 0}, starR*0.34, 12, 8)
	for i := 0; i < 5; i++ {
		ang := math.Pi*0.5 + rotOff + float64(i)*(2.0*math.Pi/5.0)
		tip := [3]float64{starX + starR*math.Cos(ang), starY + starR*math.Sin(ang), 0}
		bs.condimentYellow.AddCylinder([3]float64{starX, starY, 0}, tip, starR*0.20, 0.012, 8, true, true)
		for _, sz := range []float64{-1.0, 1.0} {
			bs.neonSecondary.AddCylinder(
				[3]float64{starX, starY, sz * 0.055},
				[3]float64{tip[0], tip[1], sz * 0.055},
				0.016, 0.010, 8, true, true,
			)
		}
	}
}

// --- Preset 5: milkshake-bar ---

func dinrBuildMilkshakeBar(bs *dinrBuilderSet, w, d, h float64, rng *dinrRNG) {
	// Stainless & Formica back-bar prep station cabinet
	topH := 0.86
	bs.tileDark.AddBox(0, 0.05, 0, w*0.94, 0.10, d*0.86)
	bs.paintedSteel.AddBox(0, 0.46, 0, w*0.96, topH-0.14, d*0.90)
	// Front stainless drawer doors + chrome pulls
	for i := -1; i <= 1; i++ {
		dx := float64(i) * (w * 0.30)
		bs.chrome.AddBox(dx, 0.48, d*0.455, w*0.26, 0.56, 0.016)
		bs.chrome.AddBox(dx, 0.66, d*0.478, 0.12, 0.018, 0.022)
	}
	// Formica countertop + chrome trim + raised backsplash
	bs.formica.AddBox(0, topH-0.022, 0, w, 0.044, d)
	bs.chrome.AddBox(0, topH-0.022, d*0.5, w+0.01, 0.048, 0.018)
	bs.chrome.AddBox(0, topH+0.075, -d*0.47, w, 0.15, 0.04)

	// Dark ribbed rubber bar mat on the countertop
	matY := topH + 0.008
	bs.tileDark.AddBox(-w*0.02, matY, 0.06, w*0.76, 0.016, d*0.44)
	for i := 0; i < 10; i++ {
		rx := -w*0.36 + float64(i)*(w*0.72/9.0)
		bs.tileDark.AddBox(rx, matY+0.010, 0.06, 0.014, 0.008, d*0.40)
	}

	// Retro twin-spindle chrome milkshake mixer (left side)
	mixX := -w * 0.24
	mixZ := -0.08
	// Sculpted teardrop cast-metal base
	bs.paintedSteel.AddBox(mixX, topH+0.025, mixZ, 0.28, 0.05, 0.24)
	bs.chrome.AddBox(mixX, topH+0.052, mixZ, 0.26, 0.012, 0.22)
	// Twin upright columns & rounded retro motor hood
	for _, ox := range []float64{-0.065, 0.065} {
		bs.chrome.AddCylinder([3]float64{mixX + ox, topH + 0.05, mixZ - 0.05}, [3]float64{mixX + ox, topH + 0.34, mixZ - 0.03}, 0.024, 0.020, 12, true, true)
		// Rounded motor housing
		bs.paintedSteel.AddCylinder([3]float64{mixX + ox, topH + 0.30, mixZ + 0.01}, [3]float64{mixX + ox, topH + 0.44, mixZ + 0.01}, 0.052, 0.044, 14, true, true)
		bs.chrome.AddSphere([3]float64{mixX + ox, topH + 0.44, mixZ + 0.01}, 0.044, 14, 8)
		// Mixing spindle shaft & agitator disc
		bs.chrome.AddCylinder([3]float64{mixX + ox, topH + 0.14, mixZ + 0.03}, [3]float64{mixX + ox, topH + 0.31, mixZ + 0.03}, 0.005, 0.005, 8, false, false)
		// Flared stainless steel mixing cup resting on the fork
		cupProf := [][2]float64{
			{0.034, 0.07},
			{0.046, 0.22},
			{0.048, 0.23},
		}
		bs.chrome.AddLatheY(mixX+ox, topH, mixZ+0.03, cupProf, 14, true, false)
	}
	// Connecting chrome speed bridge across both motor hoods
	bs.chrome.AddBox(mixX, topH+0.36, mixZ+0.055, 0.18, 0.026, 0.018)

	// 3-tap retro chrome soda fountain tower (right side)
	fntX := w * 0.22
	fntZ := -0.06
	// Recessed stainless drip tray
	bs.chrome.AddBox(fntX, topH+0.016, fntZ+0.12, 0.34, 0.032, 0.16)
	bs.tileDark.AddBox(fntX, topH+0.034, fntZ+0.12, 0.30, 0.006, 0.12)
	// Upright chrome fountain column & arched dispenser crown
	bs.chrome.AddCylinder([3]float64{fntX, topH, fntZ}, [3]float64{fntX, topH + 0.32, fntZ}, 0.058, 0.052, 16, true, true)
	bs.chrome.AddBox(fntX, topH+0.34, fntZ+0.05, 0.32, 0.09, 0.14)
	bs.neonPrimary.AddBox(fntX, topH+0.39, fntZ+0.05, 0.26, 0.024, 0.09)
	// 3 soda spouts and draft levers with colored ball knobs
	for i := -1; i <= 1; i++ {
		tx := fntX + float64(i)*0.095
		bs.chrome.AddCylinder([3]float64{tx, topH + 0.24, fntZ + 0.10}, [3]float64{tx, topH + 0.30, fntZ + 0.10}, 0.011, 0.014, 10, true, true)
		// Draft lever handle
		bs.chrome.AddCylinder([3]float64{tx, topH + 0.35, fntZ + 0.12}, [3]float64{tx, topH + 0.44, fntZ + 0.16}, 0.007, 0.006, 8, false, true)
		if i == 0 {
			bs.condimentYellow.AddSphere([3]float64{tx, topH + 0.45, fntZ + 0.165}, 0.018, 10, 6)
		} else {
			bs.condimentRed.AddSphere([3]float64{tx, topH + 0.45, fntZ + 0.165}, 0.018, 10, 6)
		}
	}

	// Tall fluted tulip milkshake glasses on the counter mat
	dinrAddTulipMilkshakeGlass(bs, 0.02+rng.RangeF(-0.02, 0.02), topH+0.016, 0.12+rng.RangeF(-0.02, 0.02), false, rng.RangeF(0, 6.28))
	dinrAddTulipMilkshakeGlass(bs, 0.13+rng.RangeF(-0.02, 0.02), topH+0.016, 0.16+rng.RangeF(-0.02, 0.02), true, rng.RangeF(0, 6.28))
	dinrAddTulipMilkshakeGlass(bs, -0.09+rng.RangeF(-0.02, 0.02), topH+0.016, 0.18+rng.RangeF(-0.02, 0.02), false, rng.RangeF(0, 6.28))
	_ = h
}

// --- Preset 6: menu-board ---

func dinrBuildMenuBoard(bs *dinrBuilderSet, w, d, h float64, rng *dinrRNG) {
	// Grounded back wall wainscoting strip so the wall-mounted menu board stands flush on y = 0
	wallD := 0.10
	wallZ := -d*0.5 + wallD*0.5
	bs.tileLight.AddBox(0, h*0.5, wallZ, w, h, wallD)
	// Lower checkered dado accent strip + chrome chair rail
	dadoH := 0.85
	tileW := w / 8.0
	for i := 0; i < 8; i++ {
		tx := -w*0.5 + (float64(i)+0.5)*tileW
		if i%2 == 0 {
			bs.tileDark.AddBox(tx, dadoH*0.5, wallZ+wallD*0.5+0.008, tileW-0.006, dadoH-0.04, 0.016)
		} else {
			bs.tileLight.AddBox(tx, dadoH*0.5, wallZ+wallD*0.5+0.008, tileW-0.006, dadoH-0.04, 0.016)
		}
	}
	bs.chrome.AddBox(0, dadoH+0.02, wallZ+wallD*0.5+0.018, w, 0.045, 0.036)

	// Main backlit letterboard menu strip housing mounted high on the wall
	boardW := w * 0.92
	boardH := 0.78
	boardD := 0.12
	boardY := h * 0.67
	boardZ := wallZ + wallD*0.5 + boardD*0.5
	bs.paintedSteel.AddBox(0, boardY, boardZ, boardW, boardH, boardD)

	// Polished chrome outer perimeter frame
	frontZ := boardZ + boardD*0.5
	bs.chrome.AddBox(0, boardY+boardH*0.5, frontZ, boardW+0.04, 0.045, 0.045)
	bs.chrome.AddBox(0, boardY-boardH*0.5, frontZ, boardW+0.04, 0.045, 0.045)
	bs.chrome.AddBox(-boardW*0.5, boardY, frontZ, 0.045, boardH+0.04, 0.045)
	bs.chrome.AddBox(boardW*0.5, boardY, frontZ, 0.045, boardH+0.04, 0.045)

	// Glowing neon accent header & footer bars
	bs.neonPrimary.AddBox(0, boardY+boardH*0.5+0.045, frontZ+0.01, boardW*0.88, 0.026, 0.026)
	bs.neonSecondary.AddBox(0, boardY-boardH*0.5-0.042, frontZ+0.01, boardW*0.88, 0.022, 0.022)

	// 3 backlit menu columns with dark letterboard tracks & price strips
	colW := (boardW - 0.18) / 3.0
	for c := 0; c < 3; c++ {
		cx := -(boardW-0.18)*0.5 + (float64(c)+0.5)*colW
		bs.warmGlow.AddBox(cx, boardY, frontZ+0.006, colW-0.04, boardH-0.12, 0.012)
		// Chrome vertical column divider
		if c < 2 {
			divX := cx + colW*0.5
			bs.chrome.AddBox(divX, boardY, frontZ+0.015, 0.024, boardH-0.06, 0.028)
		}
		// Header ribbon (red) + horizontal letter rows
		bs.condimentRed.AddBox(cx, boardY+boardH*0.32, frontZ+0.016, colW-0.08, 0.065, 0.010)
		rows := 6
		for r := 0; r < rows; r++ {
			ry := boardY + boardH*0.18 - float64(r)*0.085
			rowLen := (colW - 0.12) * rng.RangeF(0.68, 0.96)
			bs.coffeeDark.AddBox(cx-(colW-0.12-rowLen)*0.4, ry, frontZ+0.015, rowLen, 0.022, 0.008)
		}
	}

	// 3 hanging retro saucer pendant lamps suspended from cantilevered chrome arms above the menu
	lampArmY := h - 0.08
	lampDropY := boardY + boardH*0.5 + 0.16
	lampZ := frontZ + 0.22
	for i := -1; i <= 1; i++ {
		lx := float64(i) * (boardW * 0.30)
		// Wall bracket + horizontal chrome arm + vertical drop rod
		bs.chrome.AddBox(lx, lampArmY, wallZ+wallD*0.5+0.01, 0.07, 0.07, 0.02)
		bs.chrome.AddCylinder([3]float64{lx, lampArmY, wallZ + wallD*0.5}, [3]float64{lx, lampArmY, lampZ}, 0.012, 0.012, 8, false, true)
		bs.chrome.AddCylinder([3]float64{lx, lampDropY + 0.09, lampZ}, [3]float64{lx, lampArmY, lampZ}, 0.008, 0.008, 8, false, false)
		// Retro saucer pendant shade
		shadeProf := [][2]float64{
			{0.155, 0.00},
			{0.145, 0.025},
			{0.085, 0.065},
			{0.032, 0.095},
			{0.026, 0.115},
		}
		bs.chrome.AddLatheY(lx, lampDropY, lampZ, shadeProf, 16, false, true)
		// Glowing warm bulb nestled inside shade
		bs.warmGlow.AddSphere([3]float64{lx, lampDropY + 0.012, lampZ}, 0.042, 10, 6)
	}
}

// --- Preset 7: patio-table ---

func dinrAddWireCafeChair(bs *dinrBuilderSet, cx, baseY, cz, rotY float64) {
	var sub dinrBuilderSet
	seatH := 0.45
	seatR := 0.21
	// 4 splayed tubular chrome legs
	for i := 0; i < 4; i++ {
		ang := math.Pi*0.25 + float64(i)*math.Pi*0.5
		ca, sa := math.Cos(ang), math.Sin(ang)
		sub.chrome.AddCylinder(
			[3]float64{ca * 0.22, 0.0, sa * 0.22},
			[3]float64{ca * 0.16, seatH - 0.02, sa * 0.16},
			0.011, 0.011, 8, true, true,
		)
	}
	// Cross brace ring under seat
	sub.chrome.AddTorusY(0, seatH*0.42, 0, 0.165, 0.009, 16, 6)
	// Round seat rim + glossy vinyl cushion
	sub.chrome.AddTorusY(0, seatH-0.015, 0, seatR, 0.012, 20, 8)
	sub.vinyl.AddCylinder([3]float64{0, seatH - 0.015, 0}, [3]float64{0, seatH + 0.028, 0}, seatR-0.008, seatR-0.014, 18, true, true)
	sub.vinylPiping.AddTorusY(0, seatH+0.024, 0, seatR-0.014, 0.006, 18, 6)

	// Curved wire backrest frame (back at -Z)
	backTopY := 0.86
	archPts := [][3]float64{
		{-0.18, seatH, -0.13},
		{-0.20, 0.68, -0.18},
		{-0.14, backTopY - 0.03, -0.21},
		{0.00, backTopY, -0.22},
		{0.14, backTopY - 0.03, -0.21},
		{0.20, 0.68, -0.18},
		{0.18, seatH, -0.13},
	}
	sub.chrome.AddTubePath(archPts, 0.011, 8, true)
	// Fanned wire backrest spokes
	for i := -2; i <= 2; i++ {
		fx := float64(i) * 0.068
		sub.chrome.AddCylinder(
			[3]float64{fx * 0.65, seatH + 0.02, -0.16},
			[3]float64{fx, backTopY - 0.03 - math.Abs(fx)*0.12, -0.21},
			0.006, 0.006, 6, false, false,
		)
	}
	// Horizontal backrest vinyl pad
	sub.paintedSteel.AddRotatedBox([3]float64{0, 0.72, -0.185}, [3]float64{0.34, 0.06, 0.018}, 0.12, 0, 0)

	dinrAppendSet(bs, &sub, [3]float64{cx, baseY, cz}, 0, rotY, 0, 1.0)
}

func dinrBuildPatioTable(bs *dinrBuilderSet, w, d, h float64, rng *dinrRNG) {
	tableH := 0.74
	tableR := 0.48

	// Weighted cast-steel umbrella base + central chrome pole
	baseProf := [][2]float64{
		{0.26, 0.000},
		{0.26, 0.025},
		{0.22, 0.055},
		{0.08, 0.085},
		{0.045, 0.120},
	}
	bs.tileDark.AddLatheY(0, 0, 0, baseProf, 18, true, true)
	// Central umbrella pole rising from base through tabletop to canopy finial
	bs.chrome.AddCylinder([3]float64{0, 0.10, 0}, [3]float64{0, h - 0.06, 0}, 0.024, 0.022, 14, false, true)
	// Finial ball on top of umbrella
	bs.chrome.AddSphere([3]float64{0, h - 0.04, 0}, 0.036, 12, 8)

	// Round Formica bistro tabletop with thick chrome rim
	bs.formica.AddCylinder([3]float64{0, tableH - 0.035, 0}, [3]float64{0, tableH, 0}, tableR, tableR, 28, true, true)
	bs.chrome.AddTorusY(0, tableH-0.018, 0, tableR+0.005, 0.020, 28, 8)
	// Chrome table support spider struts
	for i := 0; i < 4; i++ {
		ang := float64(i) * math.Pi * 0.5
		bs.chrome.AddCylinder([3]float64{0, tableH - 0.16, 0}, [3]float64{0.30 * math.Cos(ang), tableH - 0.035, 0.30 * math.Sin(ang)}, 0.012, 0.010, 8, false, false)
	}

	// Striped 8-panel sun umbrella canopy (alternating vinyl & white piping wedges)
	canopyR := min(w, d) * 0.48
	canopyTopY := h - 0.08
	canopyEdgeY := h - 0.44
	valanceDrop := 0.11
	panels := 8
	for i := 0; i < panels; i++ {
		a0 := float64(i) / float64(panels) * 2.0 * math.Pi
		a1 := float64(i+1) / float64(panels) * 2.0 * math.Pi
		target := &bs.vinyl
		if i%2 == 1 {
			target = &bs.vinylPiping
		}
		apex := [3]float64{0, canopyTopY, 0}
		p0 := [3]float64{canopyR * math.Cos(a0), canopyEdgeY, canopyR * math.Sin(a0)}
		p1 := [3]float64{canopyR * math.Cos(a1), canopyEdgeY, canopyR * math.Sin(a1)}
		// Outer upper face
		target.AddTri(apex, p1, p0, [2]float64{0.5, 1}, [2]float64{1, 0}, [2]float64{0, 0})
		// Underside face (slightly offset down so it renders solidly from below)
		apexIn := [3]float64{0, canopyTopY - 0.018, 0}
		p0In := [3]float64{canopyR * 0.99 * math.Cos(a0), canopyEdgeY - 0.012, canopyR * 0.99 * math.Sin(a0)}
		p1In := [3]float64{canopyR * 0.99 * math.Cos(a1), canopyEdgeY - 0.012, canopyR * 0.99 * math.Sin(a1)}
		target.AddTri(apexIn, p0In, p1In, [2]float64{0.5, 1}, [2]float64{0, 0}, [2]float64{1, 0})

		// Hanging valance flap around canopy edge
		v0 := [3]float64{p0[0], canopyEdgeY - valanceDrop, p0[2]}
		v1 := [3]float64{p1[0], canopyEdgeY - valanceDrop, p1[2]}
		v0In := [3]float64{p0In[0], canopyEdgeY - valanceDrop, p0In[2]}
		v1In := [3]float64{p1In[0], canopyEdgeY - valanceDrop, p1In[2]}
		target.AddQuad(p0, p1, v1, v0, [2]float64{0, 1}, [2]float64{1, 1}, [2]float64{1, 0}, [2]float64{0, 0})
		target.AddQuad(p1In, p0In, v0In, v1In, [2]float64{1, 1}, [2]float64{0, 1}, [2]float64{0, 0}, [2]float64{1, 0})
		target.AddQuad(v0, v1, v1In, v0In, [2]float64{0, 0.1}, [2]float64{1, 0.1}, [2]float64{1, 0}, [2]float64{0, 0})

		// Chrome rib struts under canopy
		bs.chrome.AddCylinder([3]float64{0, canopyEdgeY - 0.14, 0}, [3]float64{canopyR * 0.52 * math.Cos(a0), 0.5 * (canopyTopY + canopyEdgeY), canopyR * 0.52 * math.Sin(a0)}, 0.007, 0.006, 6, false, false)
	}

	// Twin wire cafe chairs placed on opposite sides of the patio table
	chairDist := 0.72
	dinrAddWireCafeChair(bs, -chairDist, 0, rng.RangeF(-0.06, 0.06), -math.Pi*0.5+rng.RangeF(-0.18, 0.18))
	dinrAddWireCafeChair(bs, chairDist, 0, rng.RangeF(-0.06, 0.06), math.Pi*0.5+rng.RangeF(-0.18, 0.18))

	// Tabletop coffee mugs & napkin dispenser
	dinrAddNapkinDispenser(bs, 0.0, tableH, -0.18, rng.RangeF(-0.2, 0.2))
	dinrAddCoffeeMug(bs, -0.22, tableH, 0.10, rng.RangeF(0, 6.28))
	dinrAddCoffeeMug(bs, 0.20, tableH, -0.08, rng.RangeF(0, 6.28))
}

// --- Preset 8: retro-diner (full vignette) ---

func dinrBuildRetroDiner(bs *dinrBuilderSet, w, d, h float64, rng *dinrRNG) {
	// 1. Classic black-and-white checkered tile floor slab
	floorH := 0.08
	cols := 12
	rows := 10
	tileW := w / float64(cols)
	tileD := d / float64(rows)
	for r := 0; r < rows; r++ {
		for c := 0; c < cols; c++ {
			tx := -w*0.5 + (float64(c)+0.5)*tileW
			tz := -d*0.5 + (float64(r)+0.5)*tileD
			if (r+c)%2 == 0 {
				bs.tileDark.AddBox(tx, floorH*0.5, tz, tileW-0.004, floorH, tileD-0.004)
			} else {
				bs.tileLight.AddBox(tx, floorH*0.5, tz, tileW-0.004, floorH, tileD-0.004)
			}
		}
	}
	// Chrome floor perimeter trim
	bs.chrome.AddBox(0, floorH*0.5, d*0.5, w+0.02, floorH+0.01, 0.03)
	bs.chrome.AddBox(0, floorH*0.5, -d*0.5, w+0.02, floorH+0.01, 0.03)
	bs.chrome.AddBox(-w*0.5, floorH*0.5, 0, 0.03, floorH+0.01, d+0.02)
	bs.chrome.AddBox(w*0.5, floorH*0.5, 0, 0.03, floorH+0.01, d+0.02)

	// 2. Rear & left L-shaped retro diner walls with chrome speed-stripes & neon cove
	wallH := h * 0.88
	wallT := 0.14
	backZ := -d*0.5 + wallT*0.5
	leftX := -w*0.5 + wallT*0.5
	bs.tileLight.AddBox(0, floorH+wallH*0.5, backZ, w, wallH, wallT)
	bs.tileLight.AddBox(leftX, floorH+wallH*0.5, 0, wallT, wallH, d)

	// Lower painted-steel wainscoting + chrome speed-stripes + glowing neon cove along walls
	bs.paintedSteel.AddBox(0, floorH+0.50, backZ+wallT*0.5+0.015, w-0.04, 1.00, 0.03)
	bs.paintedSteel.AddBox(leftX+wallT*0.5+0.015, floorH+0.50, 0, 0.03, 1.00, d-0.04)
	for _, sy := range []float64{floorH + 1.02, floorH + wallH - 0.18} {
		bs.chrome.AddBox(0, sy, backZ+wallT*0.5+0.025, w-0.04, 0.045, 0.04)
		bs.chrome.AddBox(leftX+wallT*0.5+0.025, sy, 0, 0.04, 0.045, d-0.04)
	}
	bs.neonPrimary.AddBox(0, floorH+wallH-0.10, backZ+wallT*0.5+0.03, w-0.20, 0.032, 0.032)
	bs.neonSecondary.AddBox(leftX+wallT*0.5+0.03, floorH+wallH-0.10, 0, 0.032, 0.032, d-0.20)

	// 3. Chrome lunch counter + 4 barstools in the left-front zone
	var counterSet dinrBuilderSet
	dinrBuildChromeCounter(&counterSet, 3.10, 1.50, 1.15, dinrNewRNG(int64(rng.state^101)))
	dinrAppendSet(bs, &counterSet, [3]float64{-w * 0.18, floorH, -d * 0.04}, 0, 0, 0, 0.96)

	// 4. Milkshake prep station behind the counter against the back wall
	var shakeSet dinrBuilderSet
	dinrBuildMilkshakeBar(&shakeSet, 1.40, 0.72, 1.18, dinrNewRNG(int64(rng.state^202)))
	dinrAppendSet(bs, &shakeSet, [3]float64{-w * 0.20, floorH, -d * 0.36}, 0, 0, 0, 0.96)

	// 5. Wall-mounted backlit menu board above the milkshake prep station
	var menuSet dinrBuilderSet
	dinrBuildMenuBoard(&menuSet, 2.20, 0.45, 2.00, dinrNewRNG(int64(rng.state^303)))
	dinrAppendSet(bs, &menuSet, [3]float64{-w * 0.16, floorH + 0.20, -d * 0.44}, 0, 0, 0, 0.94)

	// 6. Two diner booths along the right side of the diner
	var boothSet1 dinrBuilderSet
	dinrBuildDinerBooth(&boothSet1, 1.75, 1.65, 1.22, dinrNewRNG(int64(rng.state^404)))
	dinrAppendSet(bs, &boothSet1, [3]float64{w * 0.30, floorH, d * 0.24}, 0, 0, 0, 0.94)

	var boothSet2 dinrBuilderSet
	dinrBuildDinerBooth(&boothSet2, 1.75, 1.65, 1.22, dinrNewRNG(int64(rng.state^505)))
	dinrAppendSet(bs, &boothSet2, [3]float64{w * 0.30, floorH, -d * 0.14}, 0, 0, 0, 0.94)

	// 7. Classic arched Wurlitzer-style jukebox in the rear-right corner
	var jukeSet dinrBuilderSet
	dinrBuildJukebox(&jukeSet, 0.94, 0.70, 1.62, dinrNewRNG(int64(rng.state^606)))
	dinrAppendSet(bs, &jukeSet, [3]float64{w * 0.36, floorH, -d * 0.38}, 0, -0.35, 0, 0.98)

	// 8. Roadside glowing neon marquee sign crowning the rear-right roof corner
	var signSet dinrBuilderSet
	dinrBuildNeonSign(&signSet, 2.30, 0.58, 2.85, dinrNewRNG(int64(rng.state^707)))
	dinrAppendSet(bs, &signSet, [3]float64{w * 0.22, floorH + 0.35, -d * 0.42}, 0, 0, 0, 0.82)
}

// BuildDiner generates a deterministic procedural Retro 1950s Diner, Cafe, or Roadside Eatery prop
// aligned flush to y = 0 with clean UVs, outward unit normals, tangents, and distinct PBR materials.
func BuildDiner(opts DinerOptions) (*scenemodel.Built, DinerReport, error) {
	norm, err := dinrResolveOpts(opts)
	if err != nil {
		return nil, DinerReport{}, err
	}

	rng := dinrNewRNG(norm.seed)
	var bs dinrBuilderSet

	switch norm.preset {
	case DinerTypeDinerBooth:
		dinrBuildDinerBooth(&bs, norm.defDims.Width, norm.defDims.Depth, norm.defDims.Height, rng)
	case DinerTypeChromeCounter:
		dinrBuildChromeCounter(&bs, norm.defDims.Width, norm.defDims.Depth, norm.defDims.Height, rng)
	case DinerTypeJukebox:
		dinrBuildJukebox(&bs, norm.defDims.Width, norm.defDims.Depth, norm.defDims.Height, rng)
	case DinerTypeNeonSign:
		dinrBuildNeonSign(&bs, norm.defDims.Width, norm.defDims.Depth, norm.defDims.Height, rng)
	case DinerTypeMilkshakeBar:
		dinrBuildMilkshakeBar(&bs, norm.defDims.Width, norm.defDims.Depth, norm.defDims.Height, rng)
	case DinerTypeMenuBoard:
		dinrBuildMenuBoard(&bs, norm.defDims.Width, norm.defDims.Depth, norm.defDims.Height, rng)
	case DinerTypePatioTable:
		dinrBuildPatioTable(&bs, norm.defDims.Width, norm.defDims.Depth, norm.defDims.Height, rng)
	case DinerTypeRetroDiner:
		dinrBuildRetroDiner(&bs, norm.defDims.Width, norm.defDims.Depth, norm.defDims.Height, rng)
	}

	sx := norm.width / norm.defDims.Width
	sy := norm.height / norm.defDims.Height
	sz := norm.depth / norm.defDims.Depth

	minY, _ := dinrSetBoundsY(&bs)
	dy := 0.0
	if !math.IsInf(minY, 0) {
		dy = -minY * sy
	}
	for _, b := range dinrAllBuilders(&bs) {
		b.ScaleShift(sx, sy, sz, dy)
	}

	pal := norm.palette
	type dinrSlot struct {
		name      string
		builder   *dinrMeshBuilder
		color     math3d.Vec4
		roughness float32
		metallic  float32
		emissive  math3d.Vec3
	}

	slots := []dinrSlot{
		{
			name:      "polished_chrome",
			builder:   &bs.chrome,
			color:     pal.chrome,
			roughness: pal.chromeRoughness,
			metallic:  pal.chromeMetallic,
		},
		{
			name:      "glossy_vinyl",
			builder:   &bs.vinyl,
			color:     pal.vinyl,
			roughness: pal.vinylRoughness,
			metallic:  0.02,
		},
		{
			name:      "vinyl_piping",
			builder:   &bs.vinylPiping,
			color:     pal.vinylPiping,
			roughness: 0.34,
			metallic:  0.02,
		},
		{
			name:      "formica_laminate",
			builder:   &bs.formica,
			color:     pal.formica,
			roughness: 0.22,
			metallic:  0.04,
		},
		{
			name:      "checkered_tile_dark",
			builder:   &bs.tileDark,
			color:     pal.tileDark,
			roughness: 0.32,
			metallic:  0.04,
		},
		{
			name:      "checkered_tile_light",
			builder:   &bs.tileLight,
			color:     pal.tileLight,
			roughness: 0.26,
			metallic:  0.02,
		},
		{
			name:      "painted_steel",
			builder:   &bs.paintedSteel,
			color:     pal.paintedSteel,
			roughness: 0.34,
			metallic:  0.45,
		},
		{
			name:      "condiment_red",
			builder:   &bs.condimentRed,
			color:     pal.condimentRed,
			roughness: 0.28,
			metallic:  0.02,
		},
		{
			name:      "condiment_yellow",
			builder:   &bs.condimentYellow,
			color:     pal.condimentYellow,
			roughness: 0.36,
			metallic:  0.04,
		},
		{
			name:      "coffee_dark",
			builder:   &bs.coffeeDark,
			color:     pal.coffeeDark,
			roughness: 0.22,
			metallic:  0.02,
		},
		{
			name:      "clear_glass",
			builder:   &bs.clearGlass,
			color:     pal.clearGlass,
			roughness: 0.06,
			metallic:  0.05,
		},
		{
			name:      "neon_primary",
			builder:   &bs.neonPrimary,
			color:     pal.neonPrimaryBase,
			roughness: 0.14,
			metallic:  0.0,
			emissive:  pal.neonPrimaryEmit,
		},
		{
			name:      "neon_secondary",
			builder:   &bs.neonSecondary,
			color:     pal.neonSecondBase,
			roughness: 0.14,
			metallic:  0.0,
			emissive:  pal.neonSecondEmit,
		},
		{
			name:      "warm_glow",
			builder:   &bs.warmGlow,
			color:     pal.warmGlowBase,
			roughness: 0.18,
			metallic:  0.0,
			emissive:  pal.warmGlowEmit,
		},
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
			return nil, DinerReport{}, fmt.Errorf("scene: diner %s %s tangents: %w", norm.preset, sl.name, err)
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
		if sl.emissive.X > 0 || sl.emissive.Y > 0 || sl.emissive.Z > 0 {
			hasEmissive = true
		}

		mat := scenemodel.Material{
			Name:      sl.name,
			BaseColor: sl.color,
			Roughness: sl.roughness,
			Metallic:  sl.metallic,
			Emissive:  sl.emissive,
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
		return nil, DinerReport{}, fmt.Errorf("scene: diner %q produced no geometry", norm.preset)
	}

	nodeName := "diner_" + strings.ReplaceAll(norm.preset, "-", "_")
	layerRoot := scene3d.NewNode("main")
	meshNode := scene3d.NewNode(nodeName)
	if err := layerRoot.AddChild(meshNode); err != nil {
		return nil, DinerReport{}, err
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

	report := DinerReport{
		Type:        norm.preset,
		Style:       norm.style,
		Width:       dinrRound6(bounds.Max[0] - bounds.Min[0]),
		Depth:       dinrRound6(bounds.Max[2] - bounds.Min[2]),
		Height:      dinrRound6(bounds.Max[1] - bounds.Min[1]),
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

// BuildDinerSceneDoc builds an NSGo Game v4 SceneDoc showcasing the generated retro
// 1950s diner GLB asset under neon and warm cafe lighting with hero framing.
func BuildDinerSceneDoc(glbRelPath string, report DinerReport) *sceneformat.SceneDoc {
	_, pal, err := dinrResolveStyle(report.Style)
	if err != nil {
		_, pal, _ = dinrResolveStyle(DefaultDinerStyle)
	}

	cx := 0.5 * (report.Bounds.Min[0] + report.Bounds.Max[0])
	cy := 0.5 * (report.Bounds.Min[1] + report.Bounds.Max[1])
	cz := 0.5 * (report.Bounds.Min[2] + report.Bounds.Max[2])

	spanX := max(0.5, report.Bounds.Max[0]-report.Bounds.Min[0])
	spanY := max(0.5, report.Bounds.Max[1]-report.Bounds.Min[1])
	spanZ := max(0.5, report.Bounds.Max[2]-report.Bounds.Min[2])
	radius := 0.5 * math.Sqrt(spanX*spanX+spanY*spanY+spanZ*spanZ)
	dist := max(2.2, radius*2.65)

	az := 0.42
	el := 0.24
	camX := cx + dist*math.Sin(az)*math.Cos(el)
	camY := max(0.65, cy+dist*math.Sin(el))
	camZ := cz + dist*math.Cos(az)*math.Cos(el)
	camPitch, camYaw := dinrLookAtEuler(camX, camY, camZ, cx, cy, cz)

	fov := float32(45)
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

	modelID := "diner_" + strings.ReplaceAll(report.Type, "-", "_")

	objects := []sceneformat.ObjectDoc{
		{
			ID:   "hero_cam",
			Name: "Hero Camera",
			X:    dinrRoundF32(camX),
			Y:    dinrRoundF32(camY),
			PosZ: dinrRoundF32(camZ),
			RotX: dinrRoundF32(camPitch),
			RotY: dinrRoundF32(camYaw),
			Camera: &sceneformat.Camera3DDoc{
				FOV:     &fov,
				Near:    &near,
				Far:     &far,
				Current: true,
			},
		},
		{
			ID:   "diner_key",
			Name: "Diner Key Light",
			X:    dinrRoundF32(cx - dist*0.65),
			Y:    dinrRoundF32(cy + dist*1.05),
			PosZ: dinrRoundF32(cz + dist*0.65),
			RotX: -0.70,
			RotY: -0.58,
			Light: &sceneformat.LightDoc{
				Kind:      sceneformat.LightDirectional,
				Color:     pal.keyHex,
				Intensity: &keyInt,
				Shadows:   true,
			},
		},
		{
			ID:   "neon_rim",
			Name: "Neon Rim Light",
			X:    dinrRoundF32(cx + dist*0.80),
			Y:    dinrRoundF32(cy + dist*0.55),
			PosZ: dinrRoundF32(cz - dist*0.80),
			RotX: -0.34,
			RotY: 2.38,
			Light: &sceneformat.LightDoc{
				Kind:      sceneformat.LightDirectional,
				Color:     pal.rimHex,
				Intensity: &rimInt,
			},
		},
		{
			ID:   "neon_accent",
			Name: "Neon Marquee Accent",
			X:    dinrRoundF32(cx + spanX*0.22),
			Y:    dinrRoundF32(max(0.95, spanY*0.62)),
			PosZ: dinrRoundF32(cz + spanZ*0.32),
			Light: &sceneformat.LightDoc{
				Kind:      sceneformat.LightPoint,
				Color:     pal.pointHex,
				Intensity: &pointInt,
				Range:     dinrRoundF32(max(5.5, radius*3.2)),
			},
		},
		{
			ID:    modelID,
			Name:  "Diner " + report.Type,
			Model: glbRelPath,
		},
	}

	return &sceneformat.SceneDoc{
		Version: sceneformat.CurrentVersion,
		Name:    "Retro 1950s Diner - " + report.Type,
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

// BuildDinerSceneYAML builds, validates, and encodes the companion NSGo Game v4
// `.scene.yaml` for a generated retro diner asset.
func BuildDinerSceneYAML(glbRelPath string, report DinerReport) ([]byte, error) {
	doc := BuildDinerSceneDoc(glbRelPath, report)
	if err := sceneformat.Validate(doc); err != nil {
		return nil, fmt.Errorf("scene: validate diner scene: %w", err)
	}
	raw, err := sceneformat.Encode(doc)
	if err != nil {
		return nil, fmt.Errorf("scene: encode diner scene: %w", err)
	}
	return raw, nil
}

func dinrLookAtEuler(cx, cy, cz, tx, ty, tz float64) (pitch, yaw float64) {
	dx, dy, dz := tx-cx, ty-cy, tz-cz
	dist := math.Sqrt(dx*dx + dy*dy + dz*dz)
	if dist < 1e-9 {
		return 0, 0
	}
	ux, uy, uz := dx/dist, dy/dist, dz/dist
	pitch = math.Asin(dinrClamp(uy, -1, 1))
	yaw = math.Atan2(-ux, -uz)
	return pitch, yaw
}

func dinrRound6(v float64) float64 {
	return math.Round(v*1e6) / 1e6
}

func dinrRoundF32(v float64) float32 {
	r := math.Round(v*10000) / 10000
	if r == 0 {
		return 0
	}
	return float32(r)
}
