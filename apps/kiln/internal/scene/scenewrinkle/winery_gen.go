package scenewrinkle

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

// Supported procedural vineyard, winery, and stone cellar presets for BuildWinery.
const (
	WineryTypeCaskRack     = "cask-rack"
	WineryTypeGrapePress   = "grape-press"
	WineryTypeVineRow      = "vine-row"
	WineryTypeTastingBar   = "tasting-bar"
	WineryTypeBottleVault  = "bottle-vault"
	WineryTypeCopperStill  = "copper-still"
	WineryTypeCellarArch   = "cellar-arch"
	WineryTypeWineryCellar = "winery-cellar"
)

// Supported visual styles for procedural winery and cellar assets.
const (
	WineryStyleTuscanStone = "tuscan-stone"
	WineryStyleBordeauxOak = "bordeaux-oak"
	WineryStyleNapaModern  = "napa-modern"
	WineryStyleAgedCrypt   = "aged-crypt"
)

// Defaults for procedural winery and cellar generation.
const (
	DefaultWineryType  = WineryTypeCaskRack
	DefaultWineryStyle = WineryStyleTuscanStone
	DefaultWinerySeed  = int64(1)
)

// WineryTypes returns all 8 supported winery and cellar presets in canonical order.
func WineryTypes() []string {
	return []string{
		WineryTypeCaskRack,
		WineryTypeGrapePress,
		WineryTypeVineRow,
		WineryTypeTastingBar,
		WineryTypeBottleVault,
		WineryTypeCopperStill,
		WineryTypeCellarArch,
		WineryTypeWineryCellar,
	}
}

// WineryStyles returns all 4 supported winery styles in canonical order.
func WineryStyles() []string {
	return []string{
		WineryStyleTuscanStone,
		WineryStyleBordeauxOak,
		WineryStyleNapaModern,
		WineryStyleAgedCrypt,
	}
}

// WineryOptions configures procedural vineyard, winery, and stone cellar prop generation.
// Generated assets rest flush on y = 0 with deterministic geometry, UVs, outward unit
// normals, tangents, and distinct PBR material slots.
type WineryOptions struct {
	Type   string  `json:"type,omitempty"`
	Style  string  `json:"style,omitempty"`
	Width  float64 `json:"width,omitempty"`
	Depth  float64 `json:"depth,omitempty"`
	Height float64 `json:"height,omitempty"`
	Seed   int64   `json:"seed,omitempty"`
}

// WineryReport summarizes a generated procedural winery or cellar asset.
type WineryReport struct {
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

type wnryDefaults struct {
	Width  float64 `json:"-" yaml:"-" xml:"-"`
	Depth  float64 `json:"-" yaml:"-" xml:"-"`
	Height float64 `json:"-" yaml:"-" xml:"-"`
}

func wnryDefaultDims(preset string) (wnryDefaults, bool) {
	switch preset {
	case WineryTypeCaskRack:
		return wnryDefaults{Width: 2.60, Depth: 1.15, Height: 2.15}, true
	case WineryTypeGrapePress:
		return wnryDefaults{Width: 1.65, Depth: 1.65, Height: 2.35}, true
	case WineryTypeVineRow:
		return wnryDefaults{Width: 3.80, Depth: 0.95, Height: 1.85}, true
	case WineryTypeTastingBar:
		return wnryDefaults{Width: 2.50, Depth: 1.05, Height: 1.95}, true
	case WineryTypeBottleVault:
		return wnryDefaults{Width: 2.20, Depth: 0.68, Height: 2.25}, true
	case WineryTypeCopperStill:
		return wnryDefaults{Width: 2.35, Depth: 1.25, Height: 2.35}, true
	case WineryTypeCellarArch:
		return wnryDefaults{Width: 3.60, Depth: 3.20, Height: 3.25}, true
	case WineryTypeWineryCellar:
		return wnryDefaults{Width: 7.20, Depth: 6.20, Height: 3.80}, true
	default:
		return wnryDefaults{}, false
	}
}

type wnryStylePalette struct {
	agedOak     math3d.Vec4
	darkTimber  math3d.Vec4
	wroughtIron math3d.Vec4
	copper      math3d.Vec4
	brass       math3d.Vec4
	limestone   math3d.Vec4
	terracotta  math3d.Vec4
	bottleGlass math3d.Vec4
	corkBark    math3d.Vec4
	vineFoliage math3d.Vec4
	grapeBerry  math3d.Vec4
	chalkboard  math3d.Vec4
	lanternBase math3d.Vec4
	lanternEmit math3d.Vec3
	skyZenith   string
	skyHorizon  string
	skyGround   string
	ambientHex  string
	fogHex      string
	keyHex      string
	rimHex      string
	pointHex    string
	ambInt      float32
	iblInt      float32
	keyInt      float32
	rimInt      float32
	pointInt    float32
	fogDensity  float32
	exposure    float32
}

func wnryResolveStyle(style string) (string, wnryStylePalette, error) {
	s := strings.ToLower(strings.TrimSpace(style))
	if s == "" {
		s = DefaultWineryStyle
	}
	switch s {
	case WineryStyleTuscanStone:
		return s, wnryStylePalette{
			agedOak:     math3d.Vec4{X: 0.44, Y: 0.27, Z: 0.14, W: 1.0},
			darkTimber:  math3d.Vec4{X: 0.24, Y: 0.14, Z: 0.08, W: 1.0},
			wroughtIron: math3d.Vec4{X: 0.14, Y: 0.14, Z: 0.15, W: 1.0},
			copper:      math3d.Vec4{X: 0.84, Y: 0.46, Z: 0.28, W: 1.0},
			brass:       math3d.Vec4{X: 0.85, Y: 0.67, Z: 0.28, W: 1.0},
			limestone:   math3d.Vec4{X: 0.78, Y: 0.70, Z: 0.56, W: 1.0},
			terracotta:  math3d.Vec4{X: 0.64, Y: 0.28, Z: 0.18, W: 1.0},
			bottleGlass: math3d.Vec4{X: 0.08, Y: 0.22, Z: 0.12, W: 1.0},
			corkBark:    math3d.Vec4{X: 0.62, Y: 0.46, Z: 0.28, W: 1.0},
			vineFoliage: math3d.Vec4{X: 0.22, Y: 0.40, Z: 0.16, W: 1.0},
			grapeBerry:  math3d.Vec4{X: 0.26, Y: 0.09, Z: 0.24, W: 1.0},
			chalkboard:  math3d.Vec4{X: 0.11, Y: 0.13, Z: 0.12, W: 1.0},
			lanternBase: math3d.Vec4{X: 1.00, Y: 0.84, Z: 0.48, W: 1.0},
			lanternEmit: math3d.Vec3{X: 3.10, Y: 1.95, Z: 0.55},
			skyZenith:   "#20293d",
			skyHorizon:  "#785a40",
			skyGround:   "#2b2017",
			ambientHex:  "#8a6f54",
			fogHex:      "#36281e",
			keyHex:      "#ffd8a0",
			rimHex:      "#a8bce0",
			pointHex:    "#ffaa44",
			ambInt:      0.38,
			iblInt:      0.42,
			keyInt:      2.10,
			rimInt:      0.58,
			pointInt:    2.90,
			fogDensity:  0.012,
			exposure:    1.04,
		}, nil
	case WineryStyleBordeauxOak:
		return s, wnryStylePalette{
			agedOak:     math3d.Vec4{X: 0.30, Y: 0.15, Z: 0.09, W: 1.0},
			darkTimber:  math3d.Vec4{X: 0.16, Y: 0.08, Z: 0.05, W: 1.0},
			wroughtIron: math3d.Vec4{X: 0.11, Y: 0.11, Z: 0.13, W: 1.0},
			copper:      math3d.Vec4{X: 0.72, Y: 0.38, Z: 0.22, W: 1.0},
			brass:       math3d.Vec4{X: 0.80, Y: 0.62, Z: 0.24, W: 1.0},
			limestone:   math3d.Vec4{X: 0.84, Y: 0.80, Z: 0.72, W: 1.0},
			terracotta:  math3d.Vec4{X: 0.48, Y: 0.18, Z: 0.16, W: 1.0},
			bottleGlass: math3d.Vec4{X: 0.05, Y: 0.17, Z: 0.10, W: 1.0},
			corkBark:    math3d.Vec4{X: 0.55, Y: 0.38, Z: 0.24, W: 1.0},
			vineFoliage: math3d.Vec4{X: 0.18, Y: 0.34, Z: 0.14, W: 1.0},
			grapeBerry:  math3d.Vec4{X: 0.18, Y: 0.06, Z: 0.18, W: 1.0},
			chalkboard:  math3d.Vec4{X: 0.09, Y: 0.10, Z: 0.11, W: 1.0},
			lanternBase: math3d.Vec4{X: 1.00, Y: 0.80, Z: 0.42, W: 1.0},
			lanternEmit: math3d.Vec3{X: 2.85, Y: 1.65, Z: 0.45},
			skyZenith:   "#141a2b",
			skyHorizon:  "#3b2a24",
			skyGround:   "#1a120f",
			ambientHex:  "#6e5b4e",
			fogHex:      "#261c18",
			keyHex:      "#ffcf92",
			rimHex:      "#94a8cc",
			pointHex:    "#ff9e3d",
			ambInt:      0.34,
			iblInt:      0.36,
			keyInt:      1.90,
			rimInt:      0.60,
			pointInt:    3.10,
			fogDensity:  0.015,
			exposure:    1.06,
		}, nil
	case WineryStyleNapaModern:
		return s, wnryStylePalette{
			agedOak:     math3d.Vec4{X: 0.56, Y: 0.39, Z: 0.23, W: 1.0},
			darkTimber:  math3d.Vec4{X: 0.28, Y: 0.22, Z: 0.18, W: 1.0},
			wroughtIron: math3d.Vec4{X: 0.18, Y: 0.19, Z: 0.21, W: 1.0},
			copper:      math3d.Vec4{X: 0.90, Y: 0.56, Z: 0.40, W: 1.0},
			brass:       math3d.Vec4{X: 0.90, Y: 0.76, Z: 0.42, W: 1.0},
			limestone:   math3d.Vec4{X: 0.88, Y: 0.86, Z: 0.82, W: 1.0},
			terracotta:  math3d.Vec4{X: 0.58, Y: 0.34, Z: 0.24, W: 1.0},
			bottleGlass: math3d.Vec4{X: 0.11, Y: 0.24, Z: 0.14, W: 1.0},
			corkBark:    math3d.Vec4{X: 0.70, Y: 0.56, Z: 0.38, W: 1.0},
			vineFoliage: math3d.Vec4{X: 0.28, Y: 0.48, Z: 0.20, W: 1.0},
			grapeBerry:  math3d.Vec4{X: 0.76, Y: 0.68, Z: 0.24, W: 1.0},
			chalkboard:  math3d.Vec4{X: 0.14, Y: 0.15, Z: 0.16, W: 1.0},
			lanternBase: math3d.Vec4{X: 1.00, Y: 0.92, Z: 0.72, W: 1.0},
			lanternEmit: math3d.Vec3{X: 2.60, Y: 2.15, Z: 1.15},
			skyZenith:   "#2f496b",
			skyHorizon:  "#c8b59b",
			skyGround:   "#665d52",
			ambientHex:  "#c9c0b4",
			fogHex:      "#bfb5a8",
			keyHex:      "#fff0d6",
			rimHex:      "#bcd4f0",
			pointHex:    "#ffd48a",
			ambInt:      0.46,
			iblInt:      0.50,
			keyInt:      2.25,
			rimInt:      0.66,
			pointInt:    2.10,
			fogDensity:  0.008,
			exposure:    1.02,
		}, nil
	case WineryStyleAgedCrypt:
		return s, wnryStylePalette{
			agedOak:     math3d.Vec4{X: 0.20, Y: 0.15, Z: 0.12, W: 1.0},
			darkTimber:  math3d.Vec4{X: 0.10, Y: 0.08, Z: 0.07, W: 1.0},
			wroughtIron: math3d.Vec4{X: 0.09, Y: 0.10, Z: 0.11, W: 1.0},
			copper:      math3d.Vec4{X: 0.44, Y: 0.50, Z: 0.38, W: 1.0},
			brass:       math3d.Vec4{X: 0.62, Y: 0.54, Z: 0.30, W: 1.0},
			limestone:   math3d.Vec4{X: 0.34, Y: 0.35, Z: 0.33, W: 1.0},
			terracotta:  math3d.Vec4{X: 0.34, Y: 0.18, Z: 0.15, W: 1.0},
			bottleGlass: math3d.Vec4{X: 0.04, Y: 0.14, Z: 0.09, W: 1.0},
			corkBark:    math3d.Vec4{X: 0.40, Y: 0.31, Z: 0.22, W: 1.0},
			vineFoliage: math3d.Vec4{X: 0.14, Y: 0.26, Z: 0.14, W: 1.0},
			grapeBerry:  math3d.Vec4{X: 0.16, Y: 0.08, Z: 0.22, W: 1.0},
			chalkboard:  math3d.Vec4{X: 0.07, Y: 0.08, Z: 0.08, W: 1.0},
			lanternBase: math3d.Vec4{X: 1.00, Y: 0.68, Z: 0.28, W: 1.0},
			lanternEmit: math3d.Vec3{X: 3.35, Y: 1.45, Z: 0.32},
			skyZenith:   "#07090e",
			skyHorizon:  "#1a1d22",
			skyGround:   "#0b0c0f",
			ambientHex:  "#40464e",
			fogHex:      "#15181c",
			keyHex:      "#b8c4d4",
			rimHex:      "#68809c",
			pointHex:    "#ff8430",
			ambInt:      0.26,
			iblInt:      0.28,
			keyInt:      1.45,
			rimInt:      0.62,
			pointInt:    3.30,
			fogDensity:  0.020,
			exposure:    1.08,
		}, nil
	default:
		return "", wnryStylePalette{}, fmt.Errorf("scene: unsupported winery style %q (want one of: %s)", style, strings.Join(WineryStyles(), ", "))
	}
}

type wnryResolvedOpts struct {
	preset  string
	style   string
	palette wnryStylePalette
	width   float64
	depth   float64
	height  float64
	defDims wnryDefaults
	seed    int64
}

func wnryResolveOpts(opts WineryOptions) (wnryResolvedOpts, error) {
	preset := strings.ToLower(strings.TrimSpace(opts.Type))
	if preset == "" {
		preset = DefaultWineryType
	}
	defs, ok := wnryDefaultDims(preset)
	if !ok {
		return wnryResolvedOpts{}, fmt.Errorf("scene: unsupported winery type %q (want one of: %s)", opts.Type, strings.Join(WineryTypes(), ", "))
	}

	style, pal, err := wnryResolveStyle(opts.Style)
	if err != nil {
		return wnryResolvedOpts{}, err
	}

	w := opts.Width
	if w == 0 {
		w = defs.Width
	}
	if !wnryIsPosFinite(w) {
		return wnryResolvedOpts{}, fmt.Errorf("scene: winery width must be positive, got %v", opts.Width)
	}
	d := opts.Depth
	if d == 0 {
		d = defs.Depth
	}
	if !wnryIsPosFinite(d) {
		return wnryResolvedOpts{}, fmt.Errorf("scene: winery depth must be positive, got %v", opts.Depth)
	}
	h := opts.Height
	if h == 0 {
		h = defs.Height
	}
	if !wnryIsPosFinite(h) {
		return wnryResolvedOpts{}, fmt.Errorf("scene: winery height must be positive, got %v", opts.Height)
	}

	seed := opts.Seed
	if seed == 0 {
		seed = DefaultWinerySeed
	}

	return wnryResolvedOpts{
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

func wnryIsPosFinite(v float64) bool {
	return !math.IsNaN(v) && !math.IsInf(v, 0) && v > 0
}

// wnryRNG is a deterministic xorshift64* PRNG for winery asset generation.
type wnryRNG struct {
	state uint64
}

func wnryNewRNG(seed int64) *wnryRNG {
	s := uint64(seed) ^ 0x57494e4552593031
	if s == 0 {
		s = 0x9e3779b97f4a7c15
	}
	r := &wnryRNG{state: s}
	r.NextU64()
	r.NextU64()
	return r
}

func (r *wnryRNG) NextU64() uint64 {
	x := r.state
	x ^= x >> 12
	x ^= x << 25
	x ^= x >> 27
	r.state = x
	return x * 0x2545f4914f6cdd1d
}

func (r *wnryRNG) Unit() float64 {
	return float64(r.NextU64()>>11) / float64(uint64(1)<<53)
}

func (r *wnryRNG) RangeF(lo, hi float64) float64 {
	return lo + (hi-lo)*r.Unit()
}

// wnryMeshBuilder accumulates vertices, normals, UVs, and triangle indices for one material slot.
type wnryMeshBuilder struct {
	Pos []math3d.Vec3 `json:"-" yaml:"-" xml:"-"`
	Nrm []math3d.Vec3 `json:"-" yaml:"-" xml:"-"`
	Uv  []math3d.Vec2 `json:"-" yaml:"-" xml:"-"`
	Idx []uint32      `json:"-" yaml:"-" xml:"-"`
}

type wnryBuilderSet struct {
	agedOak     wnryMeshBuilder
	darkTimber  wnryMeshBuilder
	wroughtIron wnryMeshBuilder
	copper      wnryMeshBuilder
	brass       wnryMeshBuilder
	limestone   wnryMeshBuilder
	terracotta  wnryMeshBuilder
	bottleGlass wnryMeshBuilder
	corkBark    wnryMeshBuilder
	vineFoliage wnryMeshBuilder
	grapeBerry  wnryMeshBuilder
	chalkboard  wnryMeshBuilder
	lanternGlow wnryMeshBuilder
}

func wnryAllBuilders(bs *wnryBuilderSet) []*wnryMeshBuilder {
	return []*wnryMeshBuilder{
		&bs.agedOak,
		&bs.darkTimber,
		&bs.wroughtIron,
		&bs.copper,
		&bs.brass,
		&bs.limestone,
		&bs.terracotta,
		&bs.bottleGlass,
		&bs.corkBark,
		&bs.vineFoliage,
		&bs.grapeBerry,
		&bs.chalkboard,
		&bs.lanternGlow,
	}
}

func wnryVecAdd(a, b [3]float64) [3]float64 {
	return [3]float64{a[0] + b[0], a[1] + b[1], a[2] + b[2]}
}

func wnryVecSub(a, b [3]float64) [3]float64 {
	return [3]float64{a[0] - b[0], a[1] - b[1], a[2] - b[2]}
}

func wnryVecScale(a [3]float64, s float64) [3]float64 {
	return [3]float64{a[0] * s, a[1] * s, a[2] * s}
}

func wnryVecCross(a, b [3]float64) [3]float64 {
	return [3]float64{
		a[1]*b[2] - a[2]*b[1],
		a[2]*b[0] - a[0]*b[2],
		a[0]*b[1] - a[1]*b[0],
	}
}

func wnryVecNorm(a [3]float64) [3]float64 {
	l := math.Sqrt(a[0]*a[0] + a[1]*a[1] + a[2]*a[2])
	if l < 1e-12 {
		return [3]float64{0, 1, 0}
	}
	return [3]float64{a[0] / l, a[1] / l, a[2] / l}
}

func wnryRotateEuler(p [3]float64, rx, ry, rz float64) [3]float64 {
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

func wnryClamp(v, lo, hi float64) float64 {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

func (b *wnryMeshBuilder) AddVertex(p, n [3]float64, u, v float64) uint32 {
	nn := wnryVecNorm(n)
	id := uint32(len(b.Pos))
	b.Pos = append(b.Pos, math3d.Vec3{X: float32(p[0]), Y: float32(p[1]), Z: float32(p[2])})
	b.Nrm = append(b.Nrm, math3d.Vec3{X: float32(nn[0]), Y: float32(nn[1]), Z: float32(nn[2])})
	b.Uv = append(b.Uv, math3d.Vec2{X: float32(u), Y: float32(v)})
	return id
}

func (b *wnryMeshBuilder) AddQuad(p0, p1, p2, p3 [3]float64, uv0, uv1, uv2, uv3 [2]float64) {
	n := wnryVecNorm(wnryVecCross(wnryVecSub(p1, p0), wnryVecSub(p2, p0)))
	i0 := b.AddVertex(p0, n, uv0[0], uv0[1])
	i1 := b.AddVertex(p1, n, uv1[0], uv1[1])
	i2 := b.AddVertex(p2, n, uv2[0], uv2[1])
	i3 := b.AddVertex(p3, n, uv3[0], uv3[1])
	b.Idx = append(b.Idx, i0, i1, i2, i0, i2, i3)
}

func (b *wnryMeshBuilder) AddBox(cx, cy, cz, sx, sy, sz float64) {
	b.AddRotatedBox([3]float64{cx, cy, cz}, [3]float64{sx, sy, sz}, 0, 0, 0)
}

func (b *wnryMeshBuilder) AddRotatedBox(center, size [3]float64, rx, ry, rz float64) {
	hx, hy, hz := size[0]*0.5, size[1]*0.5, size[2]*0.5
	if hx <= 1e-6 || hy <= 1e-6 || hz <= 1e-6 {
		return
	}
	xf := func(x, y, z float64) [3]float64 {
		return wnryVecAdd(center, wnryRotateEuler([3]float64{x, y, z}, rx, ry, rz))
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
func (b *wnryMeshBuilder) AddCylinder(p0, p1 [3]float64, r0, r1 float64, segs int, cap0, cap1 bool) {
	if segs < 6 {
		segs = 6
	}
	axis := wnryVecSub(p1, p0)
	length := math.Sqrt(axis[0]*axis[0] + axis[1]*axis[1] + axis[2]*axis[2])
	if length < 1e-6 || (r0 <= 1e-6 && r1 <= 1e-6) {
		return
	}
	dir := wnryVecScale(axis, 1.0/length)
	ref := [3]float64{0, 1, 0}
	if math.Abs(dir[1]) > 0.92 {
		ref = [3]float64{1, 0, 0}
	}
	right := wnryVecNorm(wnryVecCross(ref, dir))
	fwd := wnryVecNorm(wnryVecCross(dir, right))

	slope := (r0 - r1) / length
	base := uint32(len(b.Pos))
	for i := 0; i <= segs; i++ {
		u := float64(i) / float64(segs)
		ang := u * 2.0 * math.Pi
		ca, sa := math.Cos(ang), math.Sin(ang)
		radDir := wnryVecAdd(wnryVecScale(right, ca), wnryVecScale(fwd, sa))
		nrm := wnryVecNorm(wnryVecAdd(radDir, wnryVecScale(dir, slope)))

		v0 := wnryVecAdd(p0, wnryVecScale(radDir, r0))
		v1 := wnryVecAdd(p1, wnryVecScale(radDir, r1))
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
		n0 := wnryVecScale(dir, -1)
		cIdx := b.AddVertex(p0, n0, 0.5, 0.5)
		ringStart := uint32(len(b.Pos))
		for i := 0; i <= segs; i++ {
			ang := float64(i) / float64(segs) * 2.0 * math.Pi
			ca, sa := math.Cos(ang), math.Sin(ang)
			radDir := wnryVecAdd(wnryVecScale(right, ca), wnryVecScale(fwd, sa))
			pt := wnryVecAdd(p0, wnryVecScale(radDir, r0))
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
			radDir := wnryVecAdd(wnryVecScale(right, ca), wnryVecScale(fwd, sa))
			pt := wnryVecAdd(p1, wnryVecScale(radDir, r1))
			b.AddVertex(pt, dir, 0.5+0.5*ca, 0.5+0.5*sa)
		}
		for i := 0; i < segs; i++ {
			b.Idx = append(b.Idx, cIdx, ringStart+uint32(i), ringStart+uint32(i+1))
		}
	}
}

// addLatheY revolves a 2D (radius, y) profile around the local Y axis centered at (cx, cy, cz).
func (b *wnryMeshBuilder) AddLatheY(cx, cy, cz float64, profile [][2]float64, segs int, capBottom, capTop bool) {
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
			k00 := base + uint32(j)*stride + uint32(i)
			k10 := k00 + 1
			k01 := k00 + stride
			k11 := k01 + 1
			b.Idx = append(b.Idx, k00, k01, k11, k00, k11, k10)
		}
	}

	if capBottom && profile[0][0] > 1e-6 {
		r, py := profile[0][0], profile[0][1]
		nrm := [3]float64{0, -1, 0}
		cIdx := b.AddVertex([3]float64{cx, cy + py, cz}, nrm, 0.5, 0.5)
		ringStart := uint32(len(b.Pos))
		for i := 0; i <= segs; i++ {
			ang := float64(i) / float64(segs) * 2.0 * math.Pi
			ca, sa := math.Cos(ang), math.Sin(ang)
			b.AddVertex([3]float64{cx + r*ca, cy + py, cz + r*sa}, nrm, 0.5+0.5*ca, 0.5+0.5*sa)
		}
		for i := 0; i < segs; i++ {
			b.Idx = append(b.Idx, cIdx, ringStart+uint32(i), ringStart+uint32(i+1))
		}
	}
	if capTop && profile[nPts-1][0] > 1e-6 {
		r, py := profile[nPts-1][0], profile[nPts-1][1]
		nrm := [3]float64{0, 1, 0}
		cIdx := b.AddVertex([3]float64{cx, cy + py, cz}, nrm, 0.5, 0.5)
		ringStart := uint32(len(b.Pos))
		for i := 0; i <= segs; i++ {
			ang := float64(i) / float64(segs) * 2.0 * math.Pi
			ca, sa := math.Cos(ang), math.Sin(ang)
			b.AddVertex([3]float64{cx + r*ca, cy + py, cz + r*sa}, nrm, 0.5+0.5*ca, 0.5+0.5*sa)
		}
		for i := 0; i < segs; i++ {
			b.Idx = append(b.Idx, cIdx, ringStart+uint32(i+1), ringStart+uint32(i))
		}
	}
}

// addLatheZ revolves a 2D (radius, z) profile around the local Z axis centered at (cx, cy, cz).
func (b *wnryMeshBuilder) AddLatheZ(cx, cy, cz float64, profile [][2]float64, segs int, capBack, capFront bool) {
	if len(profile) < 2 || segs < 8 {
		return
	}
	nPts := len(profile)
	vCoord := make([]float64, nPts)
	for i := 1; i < nPts; i++ {
		dr := profile[i][0] - profile[i-1][0]
		dz := profile[i][1] - profile[i-1][1]
		vCoord[i] = vCoord[i-1] + math.Sqrt(dr*dr+dz*dz)
	}

	base := uint32(len(b.Pos))
	stride := uint32(segs + 1)
	for j := 0; j < nPts; j++ {
		r, pz := profile[j][0], profile[j][1]
		var dr, dz float64
		switch {
		case j == 0:
			dr = profile[1][0] - profile[0][0]
			dz = profile[1][1] - profile[0][1]
		case j == nPts-1:
			dr = profile[j][0] - profile[j-1][0]
			dz = profile[j][1] - profile[j-1][1]
		default:
			dr = profile[j+1][0] - profile[j-1][0]
			dz = profile[j+1][1] - profile[j-1][1]
		}
		nr, nz := dz, -dr
		nl := math.Sqrt(nr*nr + nz*nz)
		if nl < 1e-9 {
			nr, nz = 1, 0
		} else {
			nr, nz = nr/nl, nz/nl
		}
		for i := 0; i <= segs; i++ {
			u := float64(i) / float64(segs)
			ang := u * 2.0 * math.Pi
			ca, sa := math.Cos(ang), math.Sin(ang)
			pt := [3]float64{cx + r*ca, cy + r*sa, cz + pz}
			nrm := [3]float64{nr * ca, nr * sa, nz}
			b.AddVertex(pt, nrm, u, vCoord[j])
		}
	}
	for j := 0; j < nPts-1; j++ {
		for i := 0; i < segs; i++ {
			k00 := base + uint32(j)*stride + uint32(i)
			k10 := k00 + 1
			k01 := k00 + stride
			k11 := k01 + 1
			b.Idx = append(b.Idx, k00, k10, k11, k00, k11, k01)
		}
	}

	if capBack && profile[0][0] > 1e-6 {
		r, pz := profile[0][0], profile[0][1]
		nrm := [3]float64{0, 0, -1}
		cIdx := b.AddVertex([3]float64{cx, cy, cz + pz}, nrm, 0.5, 0.5)
		ringStart := uint32(len(b.Pos))
		for i := 0; i <= segs; i++ {
			ang := float64(i) / float64(segs) * 2.0 * math.Pi
			ca, sa := math.Cos(ang), math.Sin(ang)
			b.AddVertex([3]float64{cx + r*ca, cy + r*sa, cz + pz}, nrm, 0.5+0.5*ca, 0.5+0.5*sa)
		}
		for i := 0; i < segs; i++ {
			b.Idx = append(b.Idx, cIdx, ringStart+uint32(i+1), ringStart+uint32(i))
		}
	}
	if capFront && profile[nPts-1][0] > 1e-6 {
		r, pz := profile[nPts-1][0], profile[nPts-1][1]
		nrm := [3]float64{0, 0, 1}
		cIdx := b.AddVertex([3]float64{cx, cy, cz + pz}, nrm, 0.5, 0.5)
		ringStart := uint32(len(b.Pos))
		for i := 0; i <= segs; i++ {
			ang := float64(i) / float64(segs) * 2.0 * math.Pi
			ca, sa := math.Cos(ang), math.Sin(ang)
			b.AddVertex([3]float64{cx + r*ca, cy + r*sa, cz + pz}, nrm, 0.5+0.5*ca, 0.5+0.5*sa)
		}
		for i := 0; i < segs; i++ {
			b.Idx = append(b.Idx, cIdx, ringStart+uint32(i), ringStart+uint32(i+1))
		}
	}
}

func (b *wnryMeshBuilder) AddEllipsoid(cx, cy, cz, rx, ry, rz float64, segs, rings int) {
	if segs < 8 {
		segs = 8
	}
	if rings < 6 {
		rings = 6
	}
	base := uint32(len(b.Pos))
	stride := uint32(segs + 1)
	for r := 0; r <= rings; r++ {
		v := float64(r) / float64(rings)
		phi := v * math.Pi
		sp, cp := math.Sin(phi), math.Cos(phi)
		for s := 0; s <= segs; s++ {
			u := float64(s) / float64(segs)
			theta := u * 2.0 * math.Pi
			ct, st := math.Cos(theta), math.Sin(theta)
			nx, ny, nz := sp*ct, cp, sp*st
			pt := [3]float64{cx + rx*nx, cy + ry*ny, cz + rz*nz}
			nrm := [3]float64{nx / max(1e-6, rx), ny / max(1e-6, ry), nz / max(1e-6, rz)}
			b.AddVertex(pt, nrm, u, v)
		}
	}
	for r := 0; r < rings; r++ {
		for s := 0; s < segs; s++ {
			k00 := base + uint32(r)*stride + uint32(s)
			k10 := k00 + 1
			k01 := k00 + stride
			k11 := k01 + 1
			b.Idx = append(b.Idx, k00, k10, k11, k00, k11, k01)
		}
	}
}

// addTubePath sweeps a circular tube of radius tubeR along a 3D polyline.
func (b *wnryMeshBuilder) AddTubePath(pts [][3]float64, tubeR float64, tubeSegs int, capEnds bool) {
	if len(pts) < 2 || tubeR <= 1e-6 {
		return
	}
	if tubeSegs < 6 {
		tubeSegs = 6
	}
	n := len(pts)
	tangents := make([][3]float64, n)
	for i := 0; i < n; i++ {
		switch {
		case i == 0:
			tangents[i] = wnryVecNorm(wnryVecSub(pts[1], pts[0]))
		case i == n-1:
			tangents[i] = wnryVecNorm(wnryVecSub(pts[n-1], pts[n-2]))
		default:
			tangents[i] = wnryVecNorm(wnryVecSub(pts[i+1], pts[i-1]))
		}
	}

	// Parallel-transport frame to avoid twist discontinuities.
	ref := [3]float64{0, 1, 0}
	if math.Abs(tangents[0][1]) > 0.92 {
		ref = [3]float64{1, 0, 0}
	}
	rights := make([][3]float64, n)
	ups := make([][3]float64, n)
	rights[0] = wnryVecNorm(wnryVecCross(ref, tangents[0]))
	ups[0] = wnryVecNorm(wnryVecCross(tangents[0], rights[0]))
	for i := 1; i < n; i++ {
		dot := rights[i-1][0]*tangents[i][0] + rights[i-1][1]*tangents[i][1] + rights[i-1][2]*tangents[i][2]
		proj := wnryVecSub(rights[i-1], wnryVecScale(tangents[i], dot))
		if math.Sqrt(proj[0]*proj[0]+proj[1]*proj[1]+proj[2]*proj[2]) < 1e-6 {
			r2 := [3]float64{0, 1, 0}
			if math.Abs(tangents[i][1]) > 0.92 {
				r2 = [3]float64{1, 0, 0}
			}
			rights[i] = wnryVecNorm(wnryVecCross(r2, tangents[i]))
		} else {
			rights[i] = wnryVecNorm(proj)
		}
		ups[i] = wnryVecNorm(wnryVecCross(tangents[i], rights[i]))
	}

	base := uint32(len(b.Pos))
	stride := uint32(tubeSegs + 1)
	arc := 0.0
	for i := 0; i < n; i++ {
		if i > 0 {
			d := wnryVecSub(pts[i], pts[i-1])
			arc += math.Sqrt(d[0]*d[0] + d[1]*d[1] + d[2]*d[2])
		}
		for s := 0; s <= tubeSegs; s++ {
			u := float64(s) / float64(tubeSegs)
			ang := u * 2.0 * math.Pi
			ca, sa := math.Cos(ang), math.Sin(ang)
			nrm := wnryVecAdd(wnryVecScale(rights[i], ca), wnryVecScale(ups[i], sa))
			pt := wnryVecAdd(pts[i], wnryVecScale(nrm, tubeR))
			b.AddVertex(pt, nrm, u, arc)
		}
	}
	for i := 0; i < n-1; i++ {
		for s := 0; s < tubeSegs; s++ {
			k00 := base + uint32(i)*stride + uint32(s)
			k10 := k00 + 1
			k01 := k00 + stride
			k11 := k01 + 1
			b.Idx = append(b.Idx, k00, k10, k11, k00, k11, k01)
		}
	}
	if capEnds {
		n0 := wnryVecScale(tangents[0], -1)
		c0 := b.AddVertex(pts[0], n0, 0.5, 0.5)
		r0 := uint32(len(b.Pos))
		for s := 0; s <= tubeSegs; s++ {
			ang := float64(s) / float64(tubeSegs) * 2.0 * math.Pi
			ca, sa := math.Cos(ang), math.Sin(ang)
			rad := wnryVecAdd(wnryVecScale(rights[0], ca), wnryVecScale(ups[0], sa))
			b.AddVertex(wnryVecAdd(pts[0], wnryVecScale(rad, tubeR)), n0, 0.5+0.5*ca, 0.5+0.5*sa)
		}
		for s := 0; s < tubeSegs; s++ {
			b.Idx = append(b.Idx, c0, r0+uint32(s+1), r0+uint32(s))
		}

		n1 := tangents[n-1]
		c1 := b.AddVertex(pts[n-1], n1, 0.5, 0.5)
		r1 := uint32(len(b.Pos))
		for s := 0; s <= tubeSegs; s++ {
			ang := float64(s) / float64(tubeSegs) * 2.0 * math.Pi
			ca, sa := math.Cos(ang), math.Sin(ang)
			rad := wnryVecAdd(wnryVecScale(rights[n-1], ca), wnryVecScale(ups[n-1], sa))
			b.AddVertex(wnryVecAdd(pts[n-1], wnryVecScale(rad, tubeR)), n1, 0.5+0.5*ca, 0.5+0.5*sa)
		}
		for s := 0; s < tubeSegs; s++ {
			b.Idx = append(b.Idx, c1, r1+uint32(s), r1+uint32(s+1))
		}
	}
}

func (b *wnryMeshBuilder) ScaleShift(sx, sy, sz, dy float64) {
	invSX := 1.0 / sx
	invSY := 1.0 / sy
	invSZ := 1.0 / sz
	for i := range b.Pos {
		p := b.Pos[i]
		b.Pos[i] = math3d.Vec3{
			X: float32(float64(p.X) * sx),
			Y: float32(float64(p.Y)*sy + dy),
			Z: float32(float64(p.Z) * sz),
		}
		n := b.Nrm[i]
		nn := wnryVecNorm([3]float64{
			float64(n.X) * invSX,
			float64(n.Y) * invSY,
			float64(n.Z) * invSZ,
		})
		b.Nrm[i] = math3d.Vec3{X: float32(nn[0]), Y: float32(nn[1]), Z: float32(nn[2])}
	}
}

func wnrySetBoundsY(bs *wnryBuilderSet) (float64, float64) {
	minY := math.Inf(1)
	maxY := math.Inf(-1)
	for _, b := range wnryAllBuilders(bs) {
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

func wnryAppendBuilder(dst, src *wnryMeshBuilder, offset [3]float64, rx, ry, rz, scale float64) {
	if len(src.Pos) == 0 || len(src.Idx) == 0 {
		return
	}
	base := uint32(len(dst.Pos))
	for i := range src.Pos {
		p := [3]float64{float64(src.Pos[i].X) * scale, float64(src.Pos[i].Y) * scale, float64(src.Pos[i].Z) * scale}
		rp := wnryVecAdd(offset, wnryRotateEuler(p, rx, ry, rz))
		n := wnryVecNorm(wnryRotateEuler([3]float64{float64(src.Nrm[i].X), float64(src.Nrm[i].Y), float64(src.Nrm[i].Z)}, rx, ry, rz))
		dst.Pos = append(dst.Pos, math3d.Vec3{X: float32(rp[0]), Y: float32(rp[1]), Z: float32(rp[2])})
		dst.Nrm = append(dst.Nrm, math3d.Vec3{X: float32(n[0]), Y: float32(n[1]), Z: float32(n[2])})
		dst.Uv = append(dst.Uv, src.Uv[i])
	}
	for _, id := range src.Idx {
		dst.Idx = append(dst.Idx, base+id)
	}
}

func wnryAppendSet(dst, src *wnryBuilderSet, offset [3]float64, rx, ry, rz, scale float64) {
	dAll := wnryAllBuilders(dst)
	sAll := wnryAllBuilders(src)
	for i := range dAll {
		wnryAppendBuilder(dAll[i], sAll[i], offset, rx, ry, rz, scale)
	}
}

// ---------------------------------------------------------------------------
// Reusable Winery Sub-Props
// ---------------------------------------------------------------------------

// wnryAddBarrelZ adds a classic curved French oak wine barrel oriented horizontally along Z,
// centered at (cx, cy, cz), with wrought-iron hoops, cork bung, and front brass spigot.
func wnryAddBarrelZ(bs *wnryBuilderSet, cx, cy, cz, length, headR, bilgeR float64, withSpigot bool) {
	halfL := length * 0.5
	steps := 8
	profile := make([][2]float64, steps+1)
	for i := 0; i <= steps; i++ {
		t := float64(i)/float64(steps)*2.0 - 1.0 // -1..1
		r := headR + (bilgeR-headR)*(1.0-t*t*0.92)
		profile[i] = [2]float64{r, t * halfL}
	}
	bs.agedOak.AddLatheZ(cx, cy, cz, profile, 22, true, true)

	// Recessed end chines (lip rings)
	for _, sign := range []float64{-1, 1} {
		zOut := cz + sign*halfL
		zIn := cz + sign*(halfL-0.032)
		bs.darkTimber.AddCylinder([3]float64{cx, cy, zIn}, [3]float64{cx, cy, zOut}, headR*0.96, headR*0.98, 22, false, false)
	}

	// 4 wrought-iron hoops conforming to the barrel bulge
	hoopFracs := []float64{-0.82, -0.34, 0.34, 0.82}
	for _, tf := range hoopFracs {
		r := headR + (bilgeR-headR)*(1.0-tf*tf*0.92) + 0.008
		z0 := cz + tf*halfL - 0.024
		z1 := cz + tf*halfL + 0.024
		bs.wroughtIron.AddCylinder([3]float64{cx, cy, z0}, [3]float64{cx, cy, z1}, r, r, 22, true, true)
	}

	// Top cork bung stopper
	bs.corkBark.AddCylinder([3]float64{cx, cy + bilgeR - 0.01, cz}, [3]float64{cx, cy + bilgeR + 0.032, cz}, 0.028, 0.032, 12, false, true)

	if withSpigot {
		spY := cy - headR*0.42
		spZ := cz + halfL
		// Brass collar & horizontal tap pipe
		bs.brass.AddCylinder([3]float64{cx, spY, spZ - 0.01}, [3]float64{cx, spY, spZ + 0.11}, 0.026, 0.018, 12, false, true)
		// Downward pour nozzle
		bs.brass.AddCylinder([3]float64{cx, spY, spZ + 0.095}, [3]float64{cx, spY - 0.065, spZ + 0.095}, 0.015, 0.012, 10, true, true)
		// T-handle valve key
		bs.brass.AddCylinder([3]float64{cx, spY + 0.01, spZ + 0.065}, [3]float64{cx, spY + 0.072, spZ + 0.065}, 0.010, 0.010, 10, false, true)
		bs.brass.AddCylinder([3]float64{cx - 0.042, spY + 0.066, spZ + 0.065}, [3]float64{cx + 0.042, spY + 0.066, spZ + 0.065}, 0.009, 0.009, 10, true, true)
	}
}

// wnryAddBarrelUpright adds a standing French oak barrel resting on y = baseY.
func wnryAddBarrelUpright(bs *wnryBuilderSet, cx, baseY, cz, height, headR, bilgeR float64) {
	steps := 8
	profile := make([][2]float64, steps+1)
	for i := 0; i <= steps; i++ {
		t := float64(i)/float64(steps)*2.0 - 1.0
		r := headR + (bilgeR-headR)*(1.0-t*t*0.92)
		profile[i] = [2]float64{r, (float64(i) / float64(steps)) * height}
	}
	bs.agedOak.AddLatheY(cx, baseY, cz, profile, 22, true, true)

	hoopFracs := []float64{0.10, 0.34, 0.66, 0.90}
	for _, hf := range hoopFracs {
		t := hf*2.0 - 1.0
		r := headR + (bilgeR-headR)*(1.0-t*t*0.92) + 0.008
		y0 := baseY + hf*height - 0.024
		y1 := baseY + hf*height + 0.024
		bs.wroughtIron.AddCylinder([3]float64{cx, y0, cz}, [3]float64{cx, y1, cz}, r, r, 22, true, true)
	}
}

// wnryAddWineBottleY adds an upright wine bottle with cork resting at y = baseY.
func wnryAddWineBottleY(bs *wnryBuilderSet, cx, baseY, cz, scale float64) {
	profile := [][2]float64{
		{0.038 * scale, 0.0},
		{0.040 * scale, 0.02 * scale},
		{0.040 * scale, 0.18 * scale},
		{0.034 * scale, 0.22 * scale},
		{0.016 * scale, 0.255 * scale},
		{0.015 * scale, 0.315 * scale},
		{0.018 * scale, 0.322 * scale},
		{0.015 * scale, 0.330 * scale},
	}
	bs.bottleGlass.AddLatheY(cx, baseY, cz, profile, 14, true, true)
	bs.corkBark.AddCylinder([3]float64{cx, baseY + 0.325*scale, cz}, [3]float64{cx, baseY + 0.348*scale, cz}, 0.012*scale, 0.012*scale, 10, false, true)
}

// wnryAddWineBottleZ adds a horizontal wine bottle lying along Z (neck pointing +Z).
func wnryAddWineBottleZ(bs *wnryBuilderSet, cx, cy, cz, scale float64) {
	profile := [][2]float64{
		{0.038 * scale, -0.16 * scale},
		{0.040 * scale, -0.14 * scale},
		{0.040 * scale, 0.02 * scale},
		{0.034 * scale, 0.06 * scale},
		{0.016 * scale, 0.095 * scale},
		{0.015 * scale, 0.155 * scale},
		{0.018 * scale, 0.162 * scale},
		{0.015 * scale, 0.170 * scale},
	}
	bs.bottleGlass.AddLatheZ(cx, cy, cz, profile, 12, true, true)
	bs.corkBark.AddCylinder([3]float64{cx, cy, cz + 0.165*scale}, [3]float64{cx, cy, cz + 0.188*scale}, 0.012*scale, 0.012*scale, 10, false, true)
}

// wnryAddWineGlass adds a stemmed wine tasting glass resting at y = baseY.
func wnryAddWineGlass(bs *wnryBuilderSet, cx, baseY, cz, scale float64) {
	profile := [][2]float64{
		{0.038 * scale, 0.0},
		{0.036 * scale, 0.008 * scale},
		{0.006 * scale, 0.016 * scale},
		{0.005 * scale, 0.105 * scale},
		{0.018 * scale, 0.118 * scale},
		{0.042 * scale, 0.155 * scale},
		{0.044 * scale, 0.190 * scale},
		{0.035 * scale, 0.228 * scale},
	}
	bs.bottleGlass.AddLatheY(cx, baseY, cz, profile, 14, true, true)
}

// wnryAddDecanter adds a broad-base wine decanter with brass neck collar resting at y = baseY.
func wnryAddDecanter(bs *wnryBuilderSet, cx, baseY, cz, scale float64) {
	profile := [][2]float64{
		{0.082 * scale, 0.0},
		{0.096 * scale, 0.045 * scale},
		{0.088 * scale, 0.095 * scale},
		{0.032 * scale, 0.165 * scale},
		{0.022 * scale, 0.230 * scale},
		{0.030 * scale, 0.258 * scale},
	}
	bs.bottleGlass.AddLatheY(cx, baseY, cz, profile, 16, true, true)
	bs.brass.AddCylinder([3]float64{cx, baseY + 0.195*scale, cz}, [3]float64{cx, baseY + 0.215*scale, cz}, 0.025*scale, 0.025*scale, 14, true, true)
}

// wnryAddGrapeCluster adds a conical hanging bunch of grape berries centered at top (cx, topY, cz).
func wnryAddGrapeCluster(bs *wnryBuilderSet, cx, topY, cz, scale float64, rng *wnryRNG) {
	// Short woody stem
	bs.corkBark.AddCylinder([3]float64{cx, topY + 0.03*scale, cz}, [3]float64{cx, topY - 0.02*scale, cz}, 0.007*scale, 0.005*scale, 6, true, true)
	tiers := []struct {
		dy    float64
		ringR float64
		count int
	}{
		{-0.025, 0.042, 6},
		{-0.060, 0.036, 5},
		{-0.095, 0.026, 4},
		{-0.128, 0.015, 3},
		{-0.155, 0.000, 1},
	}
	berryR := 0.021 * scale
	for _, tr := range tiers {
		for i := 0; i < tr.count; i++ {
			ang := float64(i)/float64(max(1, tr.count))*2.0*math.Pi + rng.RangeF(-0.25, 0.25)
			r := tr.ringR * scale * rng.RangeF(0.85, 1.12)
			bx := cx + r*math.Cos(ang)
			by := topY + tr.dy*scale + rng.RangeF(-0.006, 0.006)*scale
			bz := cz + r*math.Sin(ang)
			bs.grapeBerry.AddEllipsoid(bx, by, bz, berryR, berryR*1.12, berryR, 8, 6)
		}
	}
}

// wnryAddWallSconce adds a wrought-iron wall sconce bracket with a glowing caged lantern.
// dirX indicates wall projection direction (+1 or -1) or 0 for +Z projection.
func wnryAddWallSconce(bs *wnryBuilderSet, x, y, z, dirX, dirZ float64) {
	// Backplate
	if math.Abs(dirX) > 0.5 {
		bs.wroughtIron.AddBox(x, y, z, 0.035, 0.34, 0.14)
	} else {
		bs.wroughtIron.AddBox(x, y, z, 0.14, 0.34, 0.035)
	}
	// Bracket arm + angled brace
	armEnd := [3]float64{x + dirX*0.26, y + 0.04, z + dirZ*0.26}
	bs.wroughtIron.AddCylinder([3]float64{x, y + 0.04, z}, armEnd, 0.016, 0.014, 8, true, true)
	bs.wroughtIron.AddCylinder([3]float64{x, y - 0.12, z}, [3]float64{x + dirX*0.20, y + 0.04, z + dirZ*0.20}, 0.012, 0.012, 8, true, true)

	// Lantern cage hanging from armEnd
	lx, ly, lz := armEnd[0], armEnd[1]-0.18, armEnd[2]
	// Top hood & finial
	bs.wroughtIron.AddCylinder([3]float64{lx, ly + 0.14, lz}, [3]float64{lx, ly + 0.21, lz}, 0.11, 0.02, 8, true, true)
	bs.brass.AddEllipsoid(lx, ly+0.22, lz, 0.022, 0.028, 0.022, 8, 6)
	// Bottom base pan
	bs.wroughtIron.AddCylinder([3]float64{lx, ly - 0.12, lz}, [3]float64{lx, ly - 0.08, lz}, 0.075, 0.095, 8, true, true)
	// 4 vertical cage bars
	for i := 0; i < 4; i++ {
		ang := float64(i)*math.Pi*0.5 + math.Pi*0.25
		bx := lx + 0.088*math.Cos(ang)
		bz := lz + 0.088*math.Sin(ang)
		bs.wroughtIron.AddCylinder([3]float64{bx, ly - 0.08, bz}, [3]float64{bx, ly + 0.14, bz}, 0.009, 0.009, 6, true, true)
	}
	// Warm glowing lantern core
	bs.lanternGlow.AddEllipsoid(lx, ly+0.02, lz, 0.058, 0.082, 0.058, 12, 8)
}

// ---------------------------------------------------------------------------
// Preset Builders
// ---------------------------------------------------------------------------

// 1. cask-rack: Multi-tier timber cradle holding iron-hooped French oak wine barrels with brass spigots.
func wnryBuildCaskRack(bs *wnryBuilderSet, w, d, h float64, rng *wnryRNG) {
	halfW := w * 0.5
	halfD := d * 0.5
	postW := 0.12

	// Floor sleeper skids
	for _, zPos := range []float64{-halfD + 0.16, halfD - 0.16} {
		bs.darkTimber.AddBox(0, 0.06, zPos, w, 0.12, 0.14)
	}
	// 4 corner + 2 center vertical posts
	xPosts := []float64{-halfW + postW*0.5, 0, halfW - postW*0.5}
	for _, xp := range xPosts {
		for _, zp := range []float64{-halfD + 0.16, halfD - 0.16} {
			bs.darkTimber.AddBox(xp, h*0.44, zp, postW, h*0.88, postW)
		}
		// Cross-ties at base, mid, and top
		bs.darkTimber.AddBox(xp, 0.18, 0, 0.09, 0.10, d-0.28)
		bs.darkTimber.AddBox(xp, h*0.49, 0, 0.09, 0.11, d-0.28)
	}

	// Longitudinal cradle rails for tier 1 and tier 2
	tierYs := []float64{0.24, h * 0.54}
	for _, ty := range tierYs {
		bs.darkTimber.AddBox(0, ty, -0.26, w-0.06, 0.11, 0.10)
		bs.darkTimber.AddBox(0, ty, 0.26, w-0.06, 0.11, 0.10)
	}

	// 6 barrels (3 per tier) with angled wedge chocks
	cols := 3
	spanX := w - 0.34
	barrelLen := d * 0.86
	headR := 0.27
	bilgeR := 0.34
	for ti, ty := range tierYs {
		for c := 0; c < cols; c++ {
			bx := -spanX*0.5 + (float64(c)+0.5)*(spanX/float64(cols))
			by := ty + 0.055 + bilgeR*0.92
			// Timber chocks cradling each barrel
			bs.darkTimber.AddRotatedBox([3]float64{bx - 0.22, ty + 0.08, -0.26}, [3]float64{0.12, 0.09, 0.11}, 0, 0, -0.45)
			bs.darkTimber.AddRotatedBox([3]float64{bx + 0.22, ty + 0.08, -0.26}, [3]float64{0.12, 0.09, 0.11}, 0, 0, 0.45)
			bs.darkTimber.AddRotatedBox([3]float64{bx - 0.22, ty + 0.08, 0.26}, [3]float64{0.12, 0.09, 0.11}, 0, 0, -0.45)
			bs.darkTimber.AddRotatedBox([3]float64{bx + 0.22, ty + 0.08, 0.26}, [3]float64{0.12, 0.09, 0.11}, 0, 0, 0.45)

			// Slight deterministic length/radius variation
			lenVar := barrelLen * rng.RangeF(0.97, 1.03)
			wnryAddBarrelZ(bs, bx, by, 0.02, lenVar, headR, bilgeR, true)

			// Iron corner tie-plates on posts for tier 2
			if ti == 1 && c == 0 {
				for _, xp := range xPosts {
					bs.wroughtIron.AddBox(xp, ty, halfD-0.16, postW+0.02, 0.06, postW+0.02)
					bs.wroughtIron.AddBox(xp, ty, -halfD+0.16, postW+0.02, 0.06, postW+0.02)
				}
			}
		}
	}

	// Wooden drip bucket resting on the floor under the center-front spigot
	bucketX := 0.04
	bucketZ := halfD - 0.04
	bs.agedOak.AddCylinder([3]float64{bucketX, 0, bucketZ}, [3]float64{bucketX, 0.28, bucketZ}, 0.13, 0.16, 16, true, true)
	bs.wroughtIron.AddCylinder([3]float64{bucketX, 0.06, bucketZ}, [3]float64{bucketX, 0.085, bucketZ}, 0.142, 0.145, 16, true, true)
	bs.wroughtIron.AddCylinder([3]float64{bucketX, 0.21, bucketZ}, [3]float64{bucketX, 0.235, bucketZ}, 0.158, 0.161, 16, true, true)
}

// 2. grape-press: Traditional oak-slat basket press with heavy central iron screw, turning beam, and stone catch trough.
func wnryBuildGrapePress(bs *wnryBuilderSet, w, d, h float64, rng *wnryRNG) {
	// Stone foundation plinth & circular catch trough
	baseH := 0.42
	bs.limestone.AddBox(0, baseH*0.5, 0, w*0.86, baseH, d*0.86)
	troughR := min(w, d) * 0.40
	troughY := baseH
	bs.limestone.AddCylinder([3]float64{0, troughY, 0}, [3]float64{0, troughY + 0.16, 0}, troughR, troughR*1.02, 24, true, true)
	// Raised outer stone rim ring (segmented lip)
	rimSegs := 20
	for i := 0; i < rimSegs; i++ {
		ang := float64(i) / float64(rimSegs) * 2.0 * math.Pi
		// Leave a small channel gap at +Z for the juice spout
		if math.Abs(ang-math.Pi*0.5) < 0.18 {
			continue
		}
		rx := (troughR - 0.05) * math.Cos(ang)
		rz := (troughR - 0.05) * math.Sin(ang)
		bs.limestone.AddRotatedBox([3]float64{rx, troughY + 0.21, rz}, [3]float64{0.11, 0.10, 0.16}, 0, -ang, 0)
	}
	// Carved stone juice pour spout at +Z
	bs.limestone.AddBox(0, troughY+0.14, troughR+0.12, 0.18, 0.08, 0.28)
	bs.limestone.AddBox(-0.08, troughY+0.20, troughR+0.12, 0.035, 0.06, 0.28)
	bs.limestone.AddBox(0.08, troughY+0.20, troughR+0.12, 0.035, 0.06, 0.28)

	// Oak-slat cylindrical pressing basket
	basketY0 := troughY + 0.16
	basketH := 0.92
	basketR := troughR * 0.72
	staves := 18
	for i := 0; i < staves; i++ {
		ang := float64(i) / float64(staves) * 2.0 * math.Pi
		sx := basketR * math.Cos(ang)
		sz := basketR * math.Sin(ang)
		bs.agedOak.AddRotatedBox([3]float64{sx, basketY0 + basketH*0.5, sz}, [3]float64{0.045, basketH, 0.095}, 0, -ang, 0)
	}
	// 3 heavy wrought-iron basket hoops with side bolt clasps
	for _, hf := range []float64{0.16, 0.50, 0.84} {
		hy := basketY0 + basketH*hf
		bs.wroughtIron.AddCylinder([3]float64{0, hy - 0.025, 0}, [3]float64{0, hy + 0.025, 0}, basketR+0.035, basketR+0.035, 24, true, true)
		bs.wroughtIron.AddBox(basketR+0.055, hy, 0, 0.06, 0.07, 0.09)
		bs.wroughtIron.AddBox(-basketR-0.055, hy, 0, 0.06, 0.07, 0.09)
	}

	// Crushed grape mound peeking near top of basket
	moundY := basketY0 + basketH*0.76
	bs.grapeBerry.AddCylinder([3]float64{0, basketY0 + 0.02, 0}, [3]float64{0, moundY, 0}, basketR-0.04, basketR-0.04, 18, false, true)
	for i := 0; i < 12; i++ {
		ang := float64(i)/12.0*2.0*math.Pi + rng.RangeF(-0.2, 0.2)
		rr := rng.RangeF(0.08, basketR*0.72)
		bs.grapeBerry.AddEllipsoid(rr*math.Cos(ang), moundY+0.02, rr*math.Sin(ang), 0.065, 0.042, 0.065, 8, 6)
	}

	// Heavy oak pressing disc & timber pressure blocks
	pressDiscY := basketY0 + basketH*0.86
	bs.agedOak.AddCylinder([3]float64{0, pressDiscY, 0}, [3]float64{0, pressDiscY + 0.08, 0}, basketR-0.05, basketR-0.05, 18, true, true)
	bs.darkTimber.AddBox(0, pressDiscY+0.14, -0.14, basketR*1.45, 0.10, 0.12)
	bs.darkTimber.AddBox(0, pressDiscY+0.14, 0.14, basketR*1.45, 0.10, 0.12)

	// Side upright timber frame posts & overhead cross-head beam
	frameX := troughR + 0.06
	frameTopY := h - 0.18
	for _, sign := range []float64{-1, 1} {
		bs.darkTimber.AddBox(sign*frameX, (baseH+frameTopY)*0.5, 0, 0.14, frameTopY-baseH, 0.16)
		bs.wroughtIron.AddBox(sign*frameX, frameTopY-0.06, 0, 0.17, 0.06, 0.19)
	}
	bs.darkTimber.AddBox(0, frameTopY, 0, frameX*2+0.28, 0.18, 0.22)

	// Heavy central vertical iron screw with thread collars
	screwTop := h
	bs.wroughtIron.AddCylinder([3]float64{0, pressDiscY + 0.16, 0}, [3]float64{0, screwTop, 0}, 0.055, 0.055, 14, true, true)
	for ry := pressDiscY + 0.24; ry < screwTop-0.06; ry += 0.055 {
		bs.wroughtIron.AddCylinder([3]float64{0, ry, 0}, [3]float64{0, ry + 0.024, 0}, 0.068, 0.068, 14, true, true)
	}
	// Ratchet nut hub & turning beam lever
	hubY := pressDiscY + 0.30
	bs.wroughtIron.AddCylinder([3]float64{0, hubY - 0.07, 0}, [3]float64{0, hubY + 0.07, 0}, 0.13, 0.13, 14, true, true)
	bs.darkTimber.AddCylinder([3]float64{-w * 0.56, hubY, 0.14}, [3]float64{w * 0.56, hubY, -0.14}, 0.042, 0.042, 12, true, true)
	bs.brass.AddEllipsoid(-w*0.56, hubY, 0.14, 0.052, 0.052, 0.052, 10, 8)
	bs.brass.AddEllipsoid(w*0.56, hubY, -0.14, 0.052, 0.052, 0.052, 10, 8)

	// Oak collection tub resting on the ground under the front spout
	tubZ := troughR + 0.22
	bs.agedOak.AddCylinder([3]float64{0, 0, tubZ}, [3]float64{0, 0.34, tubZ}, 0.19, 0.23, 16, true, true)
	bs.wroughtIron.AddCylinder([3]float64{0, 0.08, tubZ}, [3]float64{0, 0.105, tubZ}, 0.205, 0.208, 16, true, true)
	bs.wroughtIron.AddCylinder([3]float64{0, 0.25, tubZ}, [3]float64{0, 0.275, tubZ}, 0.226, 0.230, 16, true, true)
}

// 3. vine-row: Wood-post vineyard trellis row draped with leafy grapevines and purple/gold grape clusters.
func wnryBuildVineRow(bs *wnryBuilderSet, w, d, h float64, rng *wnryRNG) {
	halfW := w * 0.5
	postXs := []float64{-halfW + 0.22, 0, halfW - 0.22}

	// Low stone-bordered vineyard earth strip along the row
	bs.limestone.AddBox(0, 0.06, 0, w, 0.12, d*0.42)

	// 3 weathered timber trellis posts + angled end-post brace struts
	for i, px := range postXs {
		postH := h * rng.RangeF(0.96, 1.02)
		bs.darkTimber.AddCylinder([3]float64{px, 0.04, 0}, [3]float64{px, postH, 0}, 0.068, 0.058, 10, true, true)
		// Cross-arm T-bar near top for canopy spread
		bs.darkTimber.AddBox(px, postH*0.72, 0, 0.07, 0.06, d*0.56)
		if i == 0 {
			bs.darkTimber.AddCylinder([3]float64{px - 0.18, 0.04, 0}, [3]float64{px, postH * 0.62, 0}, 0.048, 0.044, 8, true, true)
		}
		if i == len(postXs)-1 {
			bs.darkTimber.AddCylinder([3]float64{px + 0.18, 0.04, 0}, [3]float64{px, postH * 0.62, 0}, 0.048, 0.044, 8, true, true)
		}
	}

	// 3 horizontal wrought-iron trellis wires
	wireYs := []float64{h * 0.42, h * 0.68, h * 0.90}
	for wi, wy := range wireYs {
		if wi == 1 {
			for _, wz := range []float64{-d * 0.24, d * 0.24} {
				bs.wroughtIron.AddCylinder([3]float64{postXs[0], wy, wz}, [3]float64{postXs[len(postXs)-1], wy, wz}, 0.008, 0.008, 6, true, true)
			}
		} else {
			bs.wroughtIron.AddCylinder([3]float64{postXs[0], wy, 0}, [3]float64{postXs[len(postXs)-1], wy, 0}, 0.008, 0.008, 6, true, true)
		}
	}

	// Gnarled grapevine trunks & lateral cordons
	vineXs := []float64{-halfW * 0.56, halfW * 0.56}
	for _, vx := range vineXs {
		trunkPts := [][3]float64{
			{vx, 0.08, 0},
			{vx + rng.RangeF(-0.05, 0.05), h * 0.22, rng.RangeF(-0.04, 0.04)},
			{vx + rng.RangeF(-0.06, 0.06), h * 0.40, rng.RangeF(-0.05, 0.05)},
			{vx, h * 0.52, 0},
		}
		bs.corkBark.AddTubePath(trunkPts, 0.044, 8, true)

		// Left and right lateral cordon arms along the lower wire
		for _, dir := range []float64{-1, 1} {
			cordon := [][3]float64{
				{vx, h * 0.50, 0},
				{vx + dir*0.38, h*0.46 + rng.RangeF(-0.04, 0.04), rng.RangeF(-0.06, 0.06)},
				{vx + dir*0.76, h*0.48 + rng.RangeF(-0.05, 0.05), rng.RangeF(-0.06, 0.06)},
			}
			bs.corkBark.AddTubePath(cordon, 0.026, 7, true)
		}
	}

	// Lush layered grapevine foliage along canopy
	leafCols := 22
	for i := 0; i < leafCols; i++ {
		t := float64(i) / float64(leafCols-1)
		lx := -halfW + 0.24 + t*(w-0.48)
		for layer := 0; layer < 4; layer++ {
			ly := h*0.46 + float64(layer)*0.15*h + rng.RangeF(-0.06, 0.06)
			side := 1.0
			if (i+layer)%2 == 1 {
				side = -1.0
			}
			lz := side*rng.RangeF(0.06, d*0.30) + rng.RangeF(-0.04, 0.04)
			leafW := rng.RangeF(0.18, 0.28)
			leafH := rng.RangeF(0.15, 0.24)
			rx := rng.RangeF(-0.55, 0.55)
			ry := rng.RangeF(-0.65, 0.65)
			rz := rng.RangeF(-0.45, 0.45)
			bs.vineFoliage.AddRotatedBox([3]float64{lx, ly, lz}, [3]float64{leafW, leafH, 0.024}, rx, ry, rz)
		}
	}

	// Hanging plump grape clusters nestled beneath the foliage
	clusterCount := 10
	for i := 0; i < clusterCount; i++ {
		t := (float64(i) + 0.5) / float64(clusterCount)
		gx := -halfW + 0.34 + t*(w-0.68) + rng.RangeF(-0.06, 0.06)
		side := 1.0
		if i%2 == 1 {
			side = -1.0
		}
		gz := side * rng.RangeF(0.14, d*0.28)
		gy := h*0.52 + rng.RangeF(-0.05, 0.14)
		wnryAddGrapeCluster(bs, gx, gy, gz, rng.RangeF(0.88, 1.18), rng)
	}
}

// 4. tasting-bar: Barrel-base oak tasting counter with stemmed wine glasses, decanters, and chalkboard menu.
func wnryBuildTastingBar(bs *wnryBuilderSet, w, d, h float64, rng *wnryRNG) {
	counterY := 1.02
	barrelH := counterY - 0.08
	barrelX := w * 0.32

	// Two upright oak wine barrels forming the bar pedestals
	wnryAddBarrelUpright(bs, -barrelX, 0, 0, barrelH, 0.29, 0.36)
	wnryAddBarrelUpright(bs, barrelX, 0, 0, barrelH, 0.29, 0.36)

	// Under-counter connecting shelf & front footrail
	bs.darkTimber.AddBox(0, 0.36, 0, barrelX*1.75, 0.06, d*0.54)
	bs.wroughtIron.AddCylinder([3]float64{-barrelX - 0.10, 0.18, d * 0.36}, [3]float64{barrelX + 0.10, 0.18, d * 0.36}, 0.022, 0.022, 10, true, true)
	for _, bx := range []float64{-barrelX * 0.6, barrelX * 0.6} {
		bs.wroughtIron.AddCylinder([3]float64{bx, 0.18, d * 0.36}, [3]float64{bx, 0.18, d * 0.18}, 0.016, 0.016, 8, true, true)
	}

	// Thick beveled oak tasting countertop
	bs.agedOak.AddBox(0, counterY-0.04, 0, w, 0.08, d*0.86)
	bs.darkTimber.AddBox(0, counterY-0.09, 0, w-0.08, 0.04, d*0.76)

	// 4 stemmed wine glasses arranged along the counter
	for i := 0; i < 4; i++ {
		gx := -w*0.34 + float64(i)*0.22 + rng.RangeF(-0.02, 0.02)
		gz := d*0.14 + rng.RangeF(-0.04, 0.04)
		wnryAddWineGlass(bs, gx, counterY, gz, 1.05)
	}

	// 2 broad-base wine decanters + 2 standing wine bottles
	wnryAddDecanter(bs, -0.05, counterY, -0.14, 1.05)
	wnryAddDecanter(bs, 0.24, counterY, -0.10, 0.92)
	wnryAddWineBottleY(bs, -0.44, counterY, -0.18, 1.05)
	wnryAddWineBottleY(bs, -0.32, counterY, -0.22, 0.98)

	// Oak tasting board with a small cluster of grapes
	bs.agedOak.AddBox(0.56, counterY+0.015, 0.08, 0.36, 0.03, 0.24)
	wnryAddGrapeCluster(bs, 0.56, counterY+0.14, 0.08, 0.65, rng)

	// Glowing tabletop brass candle lantern on the left end of the counter
	lanX, lanZ := -w*0.40, 0.06
	bs.wroughtIron.AddCylinder([3]float64{lanX, counterY, lanZ}, [3]float64{lanX, counterY + 0.03, lanZ}, 0.095, 0.085, 10, true, true)
	bs.wroughtIron.AddCylinder([3]float64{lanX, counterY + 0.22, lanZ}, [3]float64{lanX, counterY + 0.29, lanZ}, 0.095, 0.02, 10, true, true)
	bs.brass.AddEllipsoid(lanX, counterY+0.30, lanZ, 0.02, 0.025, 0.02, 8, 6)
	for i := 0; i < 4; i++ {
		ang := float64(i)*math.Pi*0.5 + math.Pi*0.25
		bs.wroughtIron.AddCylinder(
			[3]float64{lanX + 0.075*math.Cos(ang), counterY + 0.03, lanZ + 0.075*math.Sin(ang)},
			[3]float64{lanX + 0.075*math.Cos(ang), counterY + 0.22, lanZ + 0.075*math.Sin(ang)},
			0.008, 0.008, 6, true, true,
		)
	}
	bs.lanternGlow.AddEllipsoid(lanX, counterY+0.12, lanZ, 0.048, 0.068, 0.048, 10, 8)

	// Standing chalkboard menu easel mounted at rear-right of counter
	cbX := w * 0.24
	cbZ := -d * 0.26
	cbW := 0.72
	cbH := h - counterY
	// Upright timber menu frame posts
	bs.darkTimber.AddBox(cbX-cbW*0.5, counterY+cbH*0.5, cbZ, 0.055, cbH, 0.055)
	bs.darkTimber.AddBox(cbX+cbW*0.5, counterY+cbH*0.5, cbZ, 0.055, cbH, 0.055)
	bs.darkTimber.AddBox(cbX, counterY+cbH-0.03, cbZ, cbW+0.10, 0.06, 0.07)
	bs.darkTimber.AddBox(cbX, counterY+0.14, cbZ, cbW+0.06, 0.05, 0.08)
	// Slate chalkboard panel
	bs.chalkboard.AddBox(cbX, counterY+0.14+(cbH-0.17)*0.5, cbZ, cbW-0.06, cbH-0.22, 0.024)
}

// 5. bottle-vault: Diamond-grid wooden wine cellar rack packed with dark green bottles and corks.
func wnryBuildBottleVault(bs *wnryBuilderSet, w, d, h float64, rng *wnryRNG) {
	halfW := w * 0.5
	plinthH := 0.14
	crownH := 0.12
	sideT := 0.08
	innerW := w - 2*sideT
	innerH := h - plinthH - crownH

	// Molded base plinth, side stiles, back panel, and crown cornice
	bs.darkTimber.AddBox(0, plinthH*0.5, 0, w+0.06, plinthH, d+0.04)
	bs.agedOak.AddBox(-halfW+sideT*0.5, plinthH+innerH*0.5, 0, sideT, innerH, d)
	bs.agedOak.AddBox(halfW-sideT*0.5, plinthH+innerH*0.5, 0, sideT, innerH, d)
	bs.darkTimber.AddBox(0, plinthH+innerH*0.5, -d*0.5+0.025, w-0.04, innerH, 0.05)
	bs.darkTimber.AddBox(0, h-crownH*0.5, 0.02, w+0.10, crownH, d+0.08)

	// 3 columns x 2 rows of diamond-grid X-bins
	cols := 3
	rows := 2
	bayW := innerW / float64(cols)
	bayH := innerH / float64(rows)

	// Horizontal divider shelves & vertical mullions
	for r := 1; r < rows; r++ {
		sy := plinthH + float64(r)*bayH
		bs.agedOak.AddBox(0, sy, 0, innerW, 0.05, d-0.04)
	}
	for c := 1; c < cols; c++ {
		sx := -innerW*0.5 + float64(c)*bayW
		bs.agedOak.AddBox(sx, plinthH+innerH*0.5, 0, 0.05, innerH, d-0.04)
	}

	// Diagonal X-boards inside each bay + packed dark green wine bottles
	diagLen := math.Sqrt(bayW*bayW+bayH*bayH) - 0.08
	diagAng := math.Atan2(bayH, bayW)
	for r := 0; r < rows; r++ {
		cy := plinthH + (float64(r)+0.5)*bayH
		for c := 0; c < cols; c++ {
			cx := -innerW*0.5 + (float64(c)+0.5)*bayW
			bs.darkTimber.AddRotatedBox([3]float64{cx, cy, 0}, [3]float64{diagLen, 0.035, d - 0.08}, 0, 0, diagAng)
			bs.darkTimber.AddRotatedBox([3]float64{cx, cy, 0}, [3]float64{diagLen, 0.035, d - 0.08}, 0, 0, -diagAng)

			// Pack bottles into the 4 triangular quadrants (top, bottom, left, right)
			quadOffsets := [][2]float64{
				{0, -bayH * 0.28},
				{-0.10, -bayH * 0.34},
				{0.10, -bayH * 0.34},
				{0, bayH * 0.28},
				{-0.10, bayH * 0.34},
				{0.10, bayH * 0.34},
				{-bayW * 0.30, 0},
				{bayW * 0.30, 0},
			}
			for _, qo := range quadOffsets {
				if rng.Unit() < 0.14 {
					continue // occasional empty slot for lived-in cellar realism
				}
				bx := cx + qo[0] + rng.RangeF(-0.008, 0.008)
				by := cy + qo[1] + rng.RangeF(-0.008, 0.008)
				bz := 0.08 + rng.RangeF(-0.015, 0.015)
				wnryAddWineBottleZ(bs, bx, by, bz, 1.05)
			}
		}
	}

	// Brass cellar vintage plaque & warm crown sconce accent
	bs.brass.AddBox(0, h-crownH*0.5, d*0.5+0.065, 0.42, 0.065, 0.015)
	wnryAddWallSconce(bs, 0, h-crownH-0.02, d*0.5+0.01, 0, 1)
}

// 6. copper-still: Bulbous hammered-copper alembic distillation pot with swan-neck condenser coil and brick firebox.
func wnryBuildCopperStill(bs *wnryBuilderSet, w, d, h float64, rng *wnryRNG) {
	potX := -w * 0.22
	condX := w * 0.26

	// Stone hearth slab under the firebox & condenser
	slabH := 0.10
	bs.limestone.AddBox(0, slabH*0.5, 0, w, slabH, d)

	// Cylindrical terracotta-brick firebox furnace
	fireH := 0.72
	fireR := 0.48
	bs.terracotta.AddCylinder([3]float64{potX, slabH, 0}, [3]float64{potX, slabH + fireH, 0}, fireR, fireR*0.98, 20, true, true)
	// Stone coping ring at top of firebox
	bs.limestone.AddCylinder([3]float64{potX, slabH + fireH - 0.06, 0}, [3]float64{potX, slabH + fireH + 0.04, 0}, fireR+0.04, fireR+0.04, 20, true, true)
	// Iron firebox door frame & glowing ember bed inside the stoke opening
	bs.wroughtIron.AddBox(potX, slabH+0.26, fireR-0.02, 0.34, 0.34, 0.08)
	bs.lanternGlow.AddEllipsoid(potX, slabH+0.24, fireR+0.01, 0.12, 0.10, 0.05, 10, 8)
	// Iron grate bars across firebox opening
	for i := -1; i <= 1; i++ {
		bs.wroughtIron.AddCylinder([3]float64{potX + float64(i)*0.065, slabH + 0.11, fireR + 0.04}, [3]float64{potX + float64(i)*0.065, slabH + 0.40, fireR + 0.04}, 0.010, 0.010, 6, true, true)
	}

	// Bulbous hammered-copper alembic pot & onion dome helmet
	potBaseY := slabH + fireH + 0.02
	potProfile := [][2]float64{
		{0.38, 0.00},
		{0.46, 0.14},
		{0.48, 0.30},
		{0.42, 0.46},
		{0.24, 0.60},
		{0.26, 0.64}, // riveted flange collar
		{0.22, 0.68},
		{0.34, 0.86}, // onion helmet bulge
		{0.30, 1.02},
		{0.14, 1.18},
		{0.085, 1.28},
	}
	bs.copper.AddLatheY(potX, potBaseY, 0, potProfile, 24, true, true)

	// Riveted brass collar bolts around alembic flange
	for i := 0; i < 12; i++ {
		ang := float64(i) / 12.0 * 2.0 * math.Pi
		bs.brass.AddEllipsoid(potX+0.265*math.Cos(ang), potBaseY+0.64, 0.265*math.Sin(ang), 0.016, 0.016, 0.016, 6, 6)
	}

	// Curved copper swan-neck lyne arm sweeping from alembic dome to condenser tub
	neckStartY := potBaseY + 1.24
	swanPts := [][3]float64{
		{potX, neckStartY, 0},
		{potX + 0.04, h - 0.08, 0},
		{potX + 0.22, h - 0.02, 0},
		{(potX + condX) * 0.5, h - 0.12, 0},
		{condX - 0.18, potBaseY + 0.58, 0},
		{condX - 0.04, potBaseY + 0.36, 0},
	}
	bs.copper.AddTubePath(swanPts, 0.048, 12, true)

	// Condenser cooling tub on a stone plinth
	standH := 0.36
	tubR := 0.36
	tubH := 0.78
	bs.limestone.AddCylinder([3]float64{condX, slabH, 0}, [3]float64{condX, slabH + standH, 0}, tubR+0.04, tubR+0.04, 18, true, true)
	tubY0 := slabH + standH
	// Open-topped stave tub wall (built from 16 oak staves so the copper coil is visible inside)
	for i := 0; i < 16; i++ {
		ang := float64(i) / 16.0 * 2.0 * math.Pi
		bs.agedOak.AddRotatedBox([3]float64{condX + tubR*math.Cos(ang), tubY0 + tubH*0.5, tubR * math.Sin(ang)}, [3]float64{0.045, tubH, 0.135}, 0, -ang, 0)
	}
	// Tub bottom disc + 3 iron hoops
	bs.agedOak.AddCylinder([3]float64{condX, tubY0, 0}, [3]float64{condX, tubY0 + 0.05, 0}, tubR, tubR, 18, true, true)
	for _, hf := range []float64{0.18, 0.50, 0.84} {
		hy := tubY0 + tubH*hf
		bs.wroughtIron.AddCylinder([3]float64{condX, hy - 0.02, 0}, [3]float64{condX, hy + 0.02, 0}, tubR+0.032, tubR+0.032, 20, true, true)
	}

	// Helical hammered-copper condenser coil inside the tub
	coilSteps := 48
	coilTurns := 3.5
	coilPts := make([][3]float64, coilSteps+1)
	coilR := tubR * 0.62
	for i := 0; i <= coilSteps; i++ {
		t := float64(i) / float64(coilSteps)
		ang := t * coilTurns * 2.0 * math.Pi
		cy := tubY0 + tubH*0.92 - t*(tubH*0.76)
		coilPts[i] = [3]float64{condX + coilR*math.Cos(ang), cy, coilR * math.Sin(ang)}
	}
	bs.copper.AddTubePath(coilPts, 0.026, 8, true)

	// Brass distillate outlet spout & glass collection demijohn
	spoutY := tubY0 + 0.14
	bs.brass.AddCylinder([3]float64{condX + tubR*0.8, spoutY, 0}, [3]float64{condX + tubR + 0.16, spoutY - 0.04, 0}, 0.020, 0.014, 10, true, true)
	demiX := condX + tubR + 0.16
	wnryAddDecanter(bs, demiX, slabH, rng.RangeF(-0.02, 0.02), 1.35)
}

// 7. cellar-arch: Vaulted stone cellar alcove bay with iron sconce lanterns and cobblestone floor.
func wnryBuildCellarArch(bs *wnryBuilderSet, w, d, h float64, rng *wnryRNG) {
	halfW := w * 0.5
	halfD := d * 0.5
	floorH := 0.12

	// Cobblestone floor base slab + subtly varied stone paver blocks
	bs.limestone.AddBox(0, floorH*0.5, 0, w, floorH, d)
	cobbleCols, cobbleRows := 7, 6
	cw := w / float64(cobbleCols)
	cd := d / float64(cobbleRows)
	for r := 0; r < cobbleRows; r++ {
		for c := 0; c < cobbleCols; c++ {
			px := -halfW + (float64(c)+0.5)*cw
			pz := -halfD + (float64(r)+0.5)*cd
			bh := 0.024 + rng.RangeF(0.0, 0.012)
			bs.limestone.AddBox(px, floorH+bh*0.5, pz, cw-0.03, bh, cd-0.03)
		}
	}

	// Left and right dressed-limestone pier walls with base plinths and impost capitals
	pierW := 0.44
	springY := h * 0.54
	for _, sign := range []float64{-1, 1} {
		px := sign * (halfW - pierW*0.5)
		bs.limestone.AddBox(px, floorH+0.12, 0, pierW+0.08, 0.24, d)
		bs.limestone.AddBox(px, floorH+(springY-floorH)*0.5, 0, pierW, springY-floorH, d-0.04)
		bs.limestone.AddBox(px, springY, 0, pierW+0.10, 0.14, d+0.04)
	}

	// Semicircular vaulted stone barrel arch & projecting front/back voussoir ribs
	innerSpan := w - 2*pierW
	archR := innerSpan * 0.5
	archSegs := 14
	for i := 0; i < archSegs; i++ {
		a0 := float64(i) / float64(archSegs) * math.Pi
		a1 := float64(i+1) / float64(archSegs) * math.Pi
		am := 0.5 * (a0 + a1)
		segLen := archR * (a1 - a0) * 1.12
		vx := (archR + 0.16) * math.Cos(am)
		vy := springY + (archR+0.16)*math.Sin(am)
		// Main barrel vault shell block
		bs.limestone.AddRotatedBox([3]float64{vx, vy, 0}, [3]float64{0.34, segLen, d}, 0, 0, am)
		// Front and rear projecting stone arch ribs
		for _, rz := range []float64{-halfD + 0.14, halfD - 0.14} {
			bs.limestone.AddRotatedBox([3]float64{(archR + 0.12) * math.Cos(am), springY + (archR+0.12)*math.Sin(am), rz}, [3]float64{0.40, segLen * 0.96, 0.24}, 0, 0, am)
		}
	}
	// Carved keystone at crown of front arch
	bs.limestone.AddBox(0, springY+archR+0.18, halfD-0.08, 0.28, 0.44, 0.34)

	// Recessed rear alcove wall with terracotta-brick lunette accent
	backZ := -halfD + 0.16
	bs.limestone.AddBox(0, floorH+(springY-floorH)*0.5, backZ, innerSpan+0.12, springY-floorH, 0.28)
	// Terracotta brick tympanum fill inside the rear arch lunette
	for i := 0; i < 6; i++ {
		t := (float64(i) + 0.5) / 6.0
		ly := springY + t*archR*0.92
		halfChord := math.Sqrt(max(0.01, archR*archR-(ly-springY)*(ly-springY)))
		bs.terracotta.AddBox(0, ly, backZ+0.02, halfChord*1.96, archR/5.5, 0.22)
	}

	// Low stone alcove bench along rear wall
	bs.limestone.AddBox(0, floorH+0.26, backZ+0.36, innerSpan-0.16, 0.52, 0.44)

	// Pair of warm glowing wrought-iron sconce lanterns mounted on the inner pier faces
	sconceY := springY - 0.32
	wnryAddWallSconce(bs, -halfW+pierW, sconceY, halfD*0.36, 1, 0)
	wnryAddWallSconce(bs, halfW-pierW, sconceY, halfD*0.36, -1, 0)
}

// 8. winery-cellar: Complete curated wine cellar vignette combining vaulted stone arch,
// oak cask racks, bottle vault, grape press, and tasting bar.
func wnryBuildWineryCellar(bs *wnryBuilderSet, w, d, h float64, rng *wnryRNG) {
	floorH := 0.12
	// Full cellar cobblestone floor
	bs.limestone.AddBox(0, floorH*0.5, 0, w, floorH, d)

	// 1. Grand vaulted stone cellar arch backdrop spanning the rear half
	var archSet wnryBuilderSet
	wnryBuildCellarArch(&archSet, w*0.92, d*0.52, h, wnryNewRNG(int64(rng.state^101)))
	wnryAppendSet(bs, &archSet, [3]float64{0, 0, -d * 0.22}, 0, 0, 0, 1.0)

	// 2. Diamond-grid bottle vault recessed centered inside the rear alcove
	var vaultSet wnryBuilderSet
	wnryBuildBottleVault(&vaultSet, 2.25, 0.64, 2.15, wnryNewRNG(int64(rng.state^202)))
	wnryAppendSet(bs, &vaultSet, [3]float64{0, floorH, -d*0.40 + 0.52}, 0, 0, 0, 1.0)

	// 3. Multi-tier oak cask rack angled along the left cellar wall
	var caskSet wnryBuilderSet
	wnryBuildCaskRack(&caskSet, 2.50, 1.10, 2.05, wnryNewRNG(int64(rng.state^303)))
	wnryAppendSet(bs, &caskSet, [3]float64{-w * 0.32, floorH, 0.55}, 0, math.Pi*0.42, 0, 0.96)

	// 4. Traditional oak-slat grape press in the right-rear work bay
	var pressSet wnryBuilderSet
	wnryBuildGrapePress(&pressSet, 1.55, 1.55, 2.20, wnryNewRNG(int64(rng.state^404)))
	wnryAppendSet(bs, &pressSet, [3]float64{w * 0.28, floorH, -0.35}, 0, -0.35, 0, 0.94)

	// 5. Barrel-base oak tasting bar in the right-front foreground
	var barSet wnryBuilderSet
	wnryBuildTastingBar(&barSet, 2.35, 1.00, 1.88, wnryNewRNG(int64(rng.state^505)))
	wnryAppendSet(bs, &barSet, [3]float64{w * 0.14, floorH, d * 0.28}, 0, -0.22, 0, 0.96)

	// 6. Spare upright oak barrel + copper funnel & grape clusters near the left foreground
	wnryAddBarrelUpright(bs, -w*0.34, floorH, d*0.34, 0.92, 0.28, 0.35)
	bs.copper.AddCylinder([3]float64{-w * 0.34, floorH + 0.92, d * 0.34}, [3]float64{-w * 0.34, floorH + 1.12, d * 0.34}, 0.025, 0.14, 14, true, true)
	wnryAddGrapeCluster(bs, -w*0.24, floorH+0.18, d*0.38, 1.10, rng)
}

// BuildWinery generates a deterministic procedural vineyard, winery, or stone cellar prop
// aligned flush to y = 0 with clean UVs, outward unit normals, tangents, and distinct PBR materials.
func BuildWinery(opts WineryOptions) (*scenemodel.Built, WineryReport, error) {
	norm, err := wnryResolveOpts(opts)
	if err != nil {
		return nil, WineryReport{}, err
	}

	rng := wnryNewRNG(norm.seed)
	var bs wnryBuilderSet

	switch norm.preset {
	case WineryTypeCaskRack:
		wnryBuildCaskRack(&bs, norm.defDims.Width, norm.defDims.Depth, norm.defDims.Height, rng)
	case WineryTypeGrapePress:
		wnryBuildGrapePress(&bs, norm.defDims.Width, norm.defDims.Depth, norm.defDims.Height, rng)
	case WineryTypeVineRow:
		wnryBuildVineRow(&bs, norm.defDims.Width, norm.defDims.Depth, norm.defDims.Height, rng)
	case WineryTypeTastingBar:
		wnryBuildTastingBar(&bs, norm.defDims.Width, norm.defDims.Depth, norm.defDims.Height, rng)
	case WineryTypeBottleVault:
		wnryBuildBottleVault(&bs, norm.defDims.Width, norm.defDims.Depth, norm.defDims.Height, rng)
	case WineryTypeCopperStill:
		wnryBuildCopperStill(&bs, norm.defDims.Width, norm.defDims.Depth, norm.defDims.Height, rng)
	case WineryTypeCellarArch:
		wnryBuildCellarArch(&bs, norm.defDims.Width, norm.defDims.Depth, norm.defDims.Height, rng)
	case WineryTypeWineryCellar:
		wnryBuildWineryCellar(&bs, norm.defDims.Width, norm.defDims.Depth, norm.defDims.Height, rng)
	}

	sx := norm.width / norm.defDims.Width
	sy := norm.height / norm.defDims.Height
	sz := norm.depth / norm.defDims.Depth

	minY, _ := wnrySetBoundsY(&bs)
	dy := 0.0
	if !math.IsInf(minY, 0) {
		dy = -minY * sy
	}
	for _, b := range wnryAllBuilders(&bs) {
		b.ScaleShift(sx, sy, sz, dy)
	}

	pal := norm.palette
	type wnrySlot struct {
		name      string
		builder   *wnryMeshBuilder
		color     math3d.Vec4
		roughness float32
		metallic  float32
		emissive  math3d.Vec3
	}

	slots := []wnrySlot{
		{
			name:      "aged_oak",
			builder:   &bs.agedOak,
			color:     pal.agedOak,
			roughness: 0.58,
			metallic:  0.02,
		},
		{
			name:      "dark_timber",
			builder:   &bs.darkTimber,
			color:     pal.darkTimber,
			roughness: 0.64,
			metallic:  0.02,
		},
		{
			name:      "wrought_iron",
			builder:   &bs.wroughtIron,
			color:     pal.wroughtIron,
			roughness: 0.42,
			metallic:  0.86,
		},
		{
			name:      "hammered_copper",
			builder:   &bs.copper,
			color:     pal.copper,
			roughness: 0.26,
			metallic:  0.92,
		},
		{
			name:      "brass_hardware",
			builder:   &bs.brass,
			color:     pal.brass,
			roughness: 0.24,
			metallic:  0.90,
		},
		{
			name:      "dressed_limestone",
			builder:   &bs.limestone,
			color:     pal.limestone,
			roughness: 0.82,
			metallic:  0.0,
		},
		{
			name:      "terracotta_brick",
			builder:   &bs.terracotta,
			color:     pal.terracotta,
			roughness: 0.78,
			metallic:  0.0,
		},
		{
			name:      "bottle_glass",
			builder:   &bs.bottleGlass,
			color:     pal.bottleGlass,
			roughness: 0.08,
			metallic:  0.08,
		},
		{
			name:      "cork_bark",
			builder:   &bs.corkBark,
			color:     pal.corkBark,
			roughness: 0.88,
			metallic:  0.0,
		},
		{
			name:      "vine_foliage",
			builder:   &bs.vineFoliage,
			color:     pal.vineFoliage,
			roughness: 0.62,
			metallic:  0.0,
		},
		{
			name:      "grape_cluster",
			builder:   &bs.grapeBerry,
			color:     pal.grapeBerry,
			roughness: 0.34,
			metallic:  0.02,
		},
		{
			name:      "slate_chalkboard",
			builder:   &bs.chalkboard,
			color:     pal.chalkboard,
			roughness: 0.72,
			metallic:  0.0,
		},
		{
			name:      "warm_lantern_glow",
			builder:   &bs.lanternGlow,
			color:     pal.lanternBase,
			roughness: 0.20,
			metallic:  0.0,
			emissive:  pal.lanternEmit,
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
			return nil, WineryReport{}, fmt.Errorf("scene: winery %s %s tangents: %w", norm.preset, sl.name, err)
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
		return nil, WineryReport{}, fmt.Errorf("scene: winery %q produced no geometry", norm.preset)
	}

	nodeName := "winery_" + strings.ReplaceAll(norm.preset, "-", "_")
	layerRoot := scene3d.NewNode("main")
	meshNode := scene3d.NewNode(nodeName)
	if err := layerRoot.AddChild(meshNode); err != nil {
		return nil, WineryReport{}, err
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

	report := WineryReport{
		Type:        norm.preset,
		Style:       norm.style,
		Width:       wnryRound6(bounds.Max[0] - bounds.Min[0]),
		Depth:       wnryRound6(bounds.Max[2] - bounds.Min[2]),
		Height:      wnryRound6(bounds.Max[1] - bounds.Min[1]),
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

// BuildWinerySceneDoc builds an NSGo Game v4 SceneDoc showcasing the generated winery
// or stone cellar GLB asset under warm lantern/cellar lighting with hero framing.
func BuildWinerySceneDoc(glbRelPath string, report WineryReport) *sceneformat.SceneDoc {
	_, pal, err := wnryResolveStyle(report.Style)
	if err != nil {
		_, pal, _ = wnryResolveStyle(DefaultWineryStyle)
	}

	cx := 0.5 * (report.Bounds.Min[0] + report.Bounds.Max[0])
	cy := 0.5 * (report.Bounds.Min[1] + report.Bounds.Max[1])
	cz := 0.5 * (report.Bounds.Min[2] + report.Bounds.Max[2])

	spanX := max(0.5, report.Bounds.Max[0]-report.Bounds.Min[0])
	spanY := max(0.5, report.Bounds.Max[1]-report.Bounds.Min[1])
	spanZ := max(0.5, report.Bounds.Max[2]-report.Bounds.Min[2])
	radius := 0.5 * math.Sqrt(spanX*spanX+spanY*spanY+spanZ*spanZ)
	dist := max(2.2, radius*2.65)

	az := 0.44
	el := 0.24
	camX := cx + dist*math.Sin(az)*math.Cos(el)
	camY := max(0.65, cy+dist*math.Sin(el))
	camZ := cz + dist*math.Cos(az)*math.Cos(el)
	camPitch, camYaw := wnryLookAtEuler(camX, camY, camZ, cx, cy, cz)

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

	modelID := "winery_" + strings.ReplaceAll(report.Type, "-", "_")

	objects := []sceneformat.ObjectDoc{
		{
			ID:   "hero_cam",
			Name: "Hero Camera",
			X:    wnryRoundF32(camX),
			Y:    wnryRoundF32(camY),
			PosZ: wnryRoundF32(camZ),
			RotX: wnryRoundF32(camPitch),
			RotY: wnryRoundF32(camYaw),
			Camera: &sceneformat.Camera3DDoc{
				FOV:     &fov,
				Near:    &near,
				Far:     &far,
				Current: true,
			},
		},
		{
			ID:   "cellar_key",
			Name: "Winery Key Light",
			X:    wnryRoundF32(cx - dist*0.65),
			Y:    wnryRoundF32(cy + dist*1.05),
			PosZ: wnryRoundF32(cz + dist*0.65),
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
			ID:   "cellar_rim",
			Name: "Cellar Arch Rim Light",
			X:    wnryRoundF32(cx + dist*0.80),
			Y:    wnryRoundF32(cy + dist*0.55),
			PosZ: wnryRoundF32(cz - dist*0.80),
			RotX: -0.34,
			RotY: 2.38,
			Light: &sceneformat.LightDoc{
				Kind:      sceneformat.LightDirectional,
				Color:     pal.rimHex,
				Intensity: &rimInt,
			},
		},
		{
			ID:   "lantern_accent",
			Name: "Cellar Lantern Accent",
			X:    wnryRoundF32(cx + spanX*0.20),
			Y:    wnryRoundF32(max(0.85, spanY*0.50)),
			PosZ: wnryRoundF32(cz + spanZ*0.30),
			Light: &sceneformat.LightDoc{
				Kind:      sceneformat.LightPoint,
				Color:     pal.pointHex,
				Intensity: &pointInt,
				Range:     wnryRoundF32(max(5.5, radius*3.2)),
			},
		},
		{
			ID:    modelID,
			Name:  "Winery " + report.Type,
			Model: glbRelPath,
		},
	}

	return &sceneformat.SceneDoc{
		Version: sceneformat.CurrentVersion,
		Name:    "Winery & Stone Cellar - " + report.Type,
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

// BuildWinerySceneYAML builds, validates, and encodes the companion NSGo Game v4
// `.scene.yaml` for a generated winery or stone cellar asset.
func BuildWinerySceneYAML(glbRelPath string, report WineryReport) ([]byte, error) {
	doc := BuildWinerySceneDoc(glbRelPath, report)
	if err := sceneformat.Validate(doc); err != nil {
		return nil, fmt.Errorf("scene: validate winery scene: %w", err)
	}
	raw, err := sceneformat.Encode(doc)
	if err != nil {
		return nil, fmt.Errorf("scene: encode winery scene: %w", err)
	}
	return raw, nil
}

func wnryLookAtEuler(cx, cy, cz, tx, ty, tz float64) (pitch, yaw float64) {
	dx, dy, dz := tx-cx, ty-cy, tz-cz
	dist := math.Sqrt(dx*dx + dy*dy + dz*dz)
	if dist < 1e-9 {
		return 0, 0
	}
	ux, uy, uz := dx/dist, dy/dist, dz/dist
	pitch = math.Asin(wnryClamp(uy, -1, 1))
	yaw = math.Atan2(-ux, -uz)
	return pitch, yaw
}

func wnryRound6(v float64) float64 {
	return math.Round(v*1e6) / 1e6
}

func wnryRoundF32(v float64) float32 {
	r := math.Round(v*10000) / 10000
	if r == 0 {
		return 0
	}
	return float32(r)
}
