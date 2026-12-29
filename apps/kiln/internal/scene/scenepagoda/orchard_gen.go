package scenepagoda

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

// Supported procedural Medieval Orchard, Apiary & Cider-Mill presets for BuildOrchard.
const (
	OrchardTypeFruitTree     = "fruit-tree"
	OrchardTypeBeehiveStand  = "beehive-stand"
	OrchardTypeCiderPress    = "cider-press"
	OrchardTypeHarvestCrates = "harvest-crates"
	OrchardTypeStoneWell     = "stone-well"
	OrchardTypeWickerBaskets = "wicker-baskets"
	OrchardTypeWheelbarrow   = "wheelbarrow"
	OrchardTypeOrchardGrove  = "orchard-grove"
)

// Supported visual styles for procedural orchard, apiary, and cider-mill props.
const (
	OrchardStyleAutumnApple         = "autumn-apple"
	OrchardStyleSpringBlossom       = "spring-blossom"
	OrchardStyleCitrusMediterranean = "citrus-mediterranean"
	OrchardStyleGoldenHarvest       = "golden-harvest"
)

// Defaults for procedural orchard prop generation.
const (
	DefaultOrchardType  = OrchardTypeFruitTree
	DefaultOrchardStyle = OrchardStyleAutumnApple
	DefaultOrchardSeed  = int64(1)
)

// OrchardTypes returns all 8 supported medieval orchard presets in canonical order.
func OrchardTypes() []string {
	return []string{
		OrchardTypeFruitTree,
		OrchardTypeBeehiveStand,
		OrchardTypeCiderPress,
		OrchardTypeHarvestCrates,
		OrchardTypeStoneWell,
		OrchardTypeWickerBaskets,
		OrchardTypeWheelbarrow,
		OrchardTypeOrchardGrove,
	}
}

// OrchardStyles returns all 4 supported orchard visual styles in canonical order.
func OrchardStyles() []string {
	return []string{
		OrchardStyleAutumnApple,
		OrchardStyleSpringBlossom,
		OrchardStyleCitrusMediterranean,
		OrchardStyleGoldenHarvest,
	}
}

// OrchardOptions configures procedural medieval orchard, apiary, and cider-mill prop generation.
// Generated assets rest flush on y = 0 with deterministic geometry, UVs, outward unit normals,
// tangents, and distinct PBR materials.
type OrchardOptions struct {
	Type   string  `json:"type,omitempty"`
	Style  string  `json:"style,omitempty"`
	Width  float64 `json:"width,omitempty"`
	Depth  float64 `json:"depth,omitempty"`
	Height float64 `json:"height,omitempty"`
	Seed   int64   `json:"seed,omitempty"`
}

// OrchardReport summarizes a generated procedural medieval orchard asset.
type OrchardReport struct {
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
}

type orchDefaults struct {
	Width  float64 `json:"-" yaml:"-" xml:"-"`
	Depth  float64 `json:"-" yaml:"-" xml:"-"`
	Height float64 `json:"-" yaml:"-" xml:"-"`
}

func orchDefaultDims(preset string) (orchDefaults, bool) {
	switch preset {
	case OrchardTypeFruitTree:
		return orchDefaults{Width: 3.80, Depth: 3.80, Height: 4.40}, true
	case OrchardTypeBeehiveStand:
		return orchDefaults{Width: 2.60, Depth: 1.35, Height: 2.15}, true
	case OrchardTypeCiderPress:
		return orchDefaults{Width: 1.95, Depth: 1.65, Height: 2.25}, true
	case OrchardTypeHarvestCrates:
		return orchDefaults{Width: 2.10, Depth: 1.85, Height: 1.35}, true
	case OrchardTypeStoneWell:
		return orchDefaults{Width: 2.20, Depth: 2.20, Height: 3.10}, true
	case OrchardTypeWickerBaskets:
		return orchDefaults{Width: 2.35, Depth: 1.75, Height: 1.25}, true
	case OrchardTypeWheelbarrow:
		return orchDefaults{Width: 1.95, Depth: 0.90, Height: 0.88}, true
	case OrchardTypeOrchardGrove:
		return orchDefaults{Width: 12.50, Depth: 11.50, Height: 4.80}, true
	default:
		return orchDefaults{}, false
	}
}

type orchStylePalette struct {
	roughBark      math3d.Vec4
	foliage        math3d.Vec4
	foliageAccent  math3d.Vec4
	fruitPrimary   math3d.Vec4
	fruitSecondary math3d.Vec4
	oakTimber      math3d.Vec4
	shingleWood    math3d.Vec4
	strawWicker    math3d.Vec4
	mossyStone     math3d.Vec4
	wroughtIron    math3d.Vec4
	terracotta     math3d.Vec4
	richSoil       math3d.Vec4
	honeyAmber     math3d.Vec4
	wellWater      math3d.Vec4
	skyZenith      string
	skyHorizon     string
	skyGround      string
	ambientHex     string
	fogHex         string
	keyHex         string
	rimHex         string
	pointHex       string
	ambInt         float32
	iblInt         float32
	keyInt         float32
	rimInt         float32
	pointInt       float32
	fogDensity     float32
	exposure       float32
}

func orchResolveStyle(style string) (string, orchStylePalette, error) {
	s := strings.ToLower(strings.TrimSpace(style))
	if s == "" {
		s = DefaultOrchardStyle
	}
	switch s {
	case OrchardStyleAutumnApple:
		return s, orchStylePalette{
			roughBark:      math3d.Vec4{X: 0.30, Y: 0.20, Z: 0.13, W: 1.0},
			foliage:        math3d.Vec4{X: 0.30, Y: 0.44, Z: 0.16, W: 1.0},
			foliageAccent:  math3d.Vec4{X: 0.68, Y: 0.44, Z: 0.14, W: 1.0},
			fruitPrimary:   math3d.Vec4{X: 0.78, Y: 0.12, Z: 0.11, W: 1.0},
			fruitSecondary: math3d.Vec4{X: 0.84, Y: 0.66, Z: 0.16, W: 1.0},
			oakTimber:      math3d.Vec4{X: 0.48, Y: 0.31, Z: 0.17, W: 1.0},
			shingleWood:    math3d.Vec4{X: 0.31, Y: 0.22, Z: 0.15, W: 1.0},
			strawWicker:    math3d.Vec4{X: 0.77, Y: 0.62, Z: 0.33, W: 1.0},
			mossyStone:     math3d.Vec4{X: 0.44, Y: 0.46, Z: 0.40, W: 1.0},
			wroughtIron:    math3d.Vec4{X: 0.15, Y: 0.15, Z: 0.16, W: 1.0},
			terracotta:     math3d.Vec4{X: 0.72, Y: 0.34, Z: 0.19, W: 1.0},
			richSoil:       math3d.Vec4{X: 0.25, Y: 0.17, Z: 0.11, W: 1.0},
			honeyAmber:     math3d.Vec4{X: 0.88, Y: 0.56, Z: 0.10, W: 1.0},
			wellWater:      math3d.Vec4{X: 0.12, Y: 0.28, Z: 0.34, W: 1.0},
			skyZenith:      "#3b6fa0",
			skyHorizon:     "#e9c28a",
			skyGround:      "#68583c",
			ambientHex:     "#d8c09c",
			fogHex:         "#dfc29a",
			keyHex:         "#ffe0ad",
			rimHex:         "#ffae62",
			pointHex:       "#ffbe68",
			ambInt:         0.48,
			iblInt:         0.52,
			keyInt:         2.40,
			rimInt:         0.72,
			pointInt:       1.40,
			fogDensity:     0.007,
			exposure:       1.02,
		}, nil
	case OrchardStyleSpringBlossom:
		return s, orchStylePalette{
			roughBark:      math3d.Vec4{X: 0.34, Y: 0.24, Z: 0.18, W: 1.0},
			foliage:        math3d.Vec4{X: 0.28, Y: 0.58, Z: 0.22, W: 1.0},
			foliageAccent:  math3d.Vec4{X: 0.96, Y: 0.78, Z: 0.84, W: 1.0},
			fruitPrimary:   math3d.Vec4{X: 0.95, Y: 0.62, Z: 0.72, W: 1.0},
			fruitSecondary: math3d.Vec4{X: 0.97, Y: 0.93, Z: 0.88, W: 1.0},
			oakTimber:      math3d.Vec4{X: 0.56, Y: 0.39, Z: 0.23, W: 1.0},
			shingleWood:    math3d.Vec4{X: 0.38, Y: 0.29, Z: 0.22, W: 1.0},
			strawWicker:    math3d.Vec4{X: 0.85, Y: 0.74, Z: 0.45, W: 1.0},
			mossyStone:     math3d.Vec4{X: 0.50, Y: 0.54, Z: 0.47, W: 1.0},
			wroughtIron:    math3d.Vec4{X: 0.18, Y: 0.19, Z: 0.21, W: 1.0},
			terracotta:     math3d.Vec4{X: 0.80, Y: 0.48, Z: 0.34, W: 1.0},
			richSoil:       math3d.Vec4{X: 0.29, Y: 0.21, Z: 0.14, W: 1.0},
			honeyAmber:     math3d.Vec4{X: 0.94, Y: 0.72, Z: 0.20, W: 1.0},
			wellWater:      math3d.Vec4{X: 0.16, Y: 0.38, Z: 0.46, W: 1.0},
			skyZenith:      "#5a9bd4",
			skyHorizon:     "#f0e4d8",
			skyGround:      "#7d9264",
			ambientHex:     "#dce6d8",
			fogHex:         "#e8e4dc",
			keyHex:         "#fff4dc",
			rimHex:         "#ffd6e4",
			pointHex:       "#ffe6b0",
			ambInt:         0.56,
			iblInt:         0.60,
			keyInt:         2.35,
			rimInt:         0.68,
			pointInt:       1.15,
			fogDensity:     0.005,
			exposure:       1.00,
		}, nil
	case OrchardStyleCitrusMediterranean:
		return s, orchStylePalette{
			roughBark:      math3d.Vec4{X: 0.42, Y: 0.36, Z: 0.28, W: 1.0},
			foliage:        math3d.Vec4{X: 0.14, Y: 0.40, Z: 0.18, W: 1.0},
			foliageAccent:  math3d.Vec4{X: 0.26, Y: 0.54, Z: 0.24, W: 1.0},
			fruitPrimary:   math3d.Vec4{X: 0.96, Y: 0.45, Z: 0.06, W: 1.0},
			fruitSecondary: math3d.Vec4{X: 0.96, Y: 0.84, Z: 0.12, W: 1.0},
			oakTimber:      math3d.Vec4{X: 0.60, Y: 0.40, Z: 0.22, W: 1.0},
			shingleWood:    math3d.Vec4{X: 0.64, Y: 0.31, Z: 0.18, W: 1.0},
			strawWicker:    math3d.Vec4{X: 0.86, Y: 0.77, Z: 0.52, W: 1.0},
			mossyStone:     math3d.Vec4{X: 0.72, Y: 0.67, Z: 0.56, W: 1.0},
			wroughtIron:    math3d.Vec4{X: 0.21, Y: 0.19, Z: 0.17, W: 1.0},
			terracotta:     math3d.Vec4{X: 0.79, Y: 0.36, Z: 0.18, W: 1.0},
			richSoil:       math3d.Vec4{X: 0.42, Y: 0.29, Z: 0.18, W: 1.0},
			honeyAmber:     math3d.Vec4{X: 0.95, Y: 0.64, Z: 0.12, W: 1.0},
			wellWater:      math3d.Vec4{X: 0.10, Y: 0.38, Z: 0.48, W: 1.0},
			skyZenith:      "#1d66b4",
			skyHorizon:     "#cbe2f2",
			skyGround:      "#b29a72",
			ambientHex:     "#d8e2e8",
			fogHex:         "#d8e4ec",
			keyHex:         "#fff3cc",
			rimHex:         "#9cd0ff",
			pointHex:       "#ffd27a",
			ambInt:         0.54,
			iblInt:         0.58,
			keyInt:         2.65,
			rimInt:         0.74,
			pointInt:       1.25,
			fogDensity:     0.004,
			exposure:       0.98,
		}, nil
	case OrchardStyleGoldenHarvest:
		return s, orchStylePalette{
			roughBark:      math3d.Vec4{X: 0.36, Y: 0.22, Z: 0.12, W: 1.0},
			foliage:        math3d.Vec4{X: 0.42, Y: 0.48, Z: 0.14, W: 1.0},
			foliageAccent:  math3d.Vec4{X: 0.84, Y: 0.64, Z: 0.16, W: 1.0},
			fruitPrimary:   math3d.Vec4{X: 0.90, Y: 0.68, Z: 0.14, W: 1.0},
			fruitSecondary: math3d.Vec4{X: 0.80, Y: 0.34, Z: 0.12, W: 1.0},
			oakTimber:      math3d.Vec4{X: 0.54, Y: 0.35, Z: 0.16, W: 1.0},
			shingleWood:    math3d.Vec4{X: 0.36, Y: 0.24, Z: 0.14, W: 1.0},
			strawWicker:    math3d.Vec4{X: 0.88, Y: 0.72, Z: 0.28, W: 1.0},
			mossyStone:     math3d.Vec4{X: 0.58, Y: 0.52, Z: 0.40, W: 1.0},
			wroughtIron:    math3d.Vec4{X: 0.17, Y: 0.15, Z: 0.14, W: 1.0},
			terracotta:     math3d.Vec4{X: 0.76, Y: 0.44, Z: 0.18, W: 1.0},
			richSoil:       math3d.Vec4{X: 0.30, Y: 0.20, Z: 0.12, W: 1.0},
			honeyAmber:     math3d.Vec4{X: 0.96, Y: 0.62, Z: 0.08, W: 1.0},
			wellWater:      math3d.Vec4{X: 0.16, Y: 0.30, Z: 0.30, W: 1.0},
			skyZenith:      "#35588a",
			skyHorizon:     "#f2be76",
			skyGround:      "#846838",
			ambientHex:     "#e2c48c",
			fogHex:         "#e8c284",
			keyHex:         "#ffd68c",
			rimHex:         "#ffa048",
			pointHex:       "#ffb444",
			ambInt:         0.46,
			iblInt:         0.50,
			keyInt:         2.55,
			rimInt:         0.82,
			pointInt:       1.55,
			fogDensity:     0.008,
			exposure:       1.04,
		}, nil
	default:
		return "", orchStylePalette{}, fmt.Errorf("scene: unsupported orchard style %q (want one of: %s)", style, strings.Join(OrchardStyles(), ", "))
	}
}

type orchResolvedOpts struct {
	preset  string
	style   string
	palette orchStylePalette
	width   float64
	depth   float64
	height  float64
	defDims orchDefaults
	seed    int64
}

func orchResolveOptions(opts OrchardOptions) (orchResolvedOpts, error) {
	preset := strings.ToLower(strings.TrimSpace(opts.Type))
	if preset == "" {
		preset = DefaultOrchardType
	}
	defs, ok := orchDefaultDims(preset)
	if !ok {
		return orchResolvedOpts{}, fmt.Errorf("scene: unsupported orchard type %q (want one of: %s)", opts.Type, strings.Join(OrchardTypes(), ", "))
	}

	style, pal, err := orchResolveStyle(opts.Style)
	if err != nil {
		return orchResolvedOpts{}, err
	}

	w := opts.Width
	if w == 0 {
		w = defs.Width
	}
	if !orchIsPosFinite(w) {
		return orchResolvedOpts{}, fmt.Errorf("scene: orchard width must be positive, got %v", opts.Width)
	}
	d := opts.Depth
	if d == 0 {
		d = defs.Depth
	}
	if !orchIsPosFinite(d) {
		return orchResolvedOpts{}, fmt.Errorf("scene: orchard depth must be positive, got %v", opts.Depth)
	}
	h := opts.Height
	if h == 0 {
		h = defs.Height
	}
	if !orchIsPosFinite(h) {
		return orchResolvedOpts{}, fmt.Errorf("scene: orchard height must be positive, got %v", opts.Height)
	}

	seed := opts.Seed
	if seed == 0 {
		seed = DefaultOrchardSeed
	}

	return orchResolvedOpts{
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

func orchIsPosFinite(v float64) bool {
	return !math.IsNaN(v) && !math.IsInf(v, 0) && v > 0
}

// orchRNG is a deterministic xorshift64* PRNG for orchard procedural variations.
type orchRNG struct {
	state uint64
}

func orchNewRNG(seed int64) *orchRNG {
	s := uint64(seed) ^ 0x4f52434841524438
	if s == 0 {
		s = 0x9e3779b97f4a7c15
	}
	r := &orchRNG{state: s}
	r.NextU64()
	r.NextU64()
	return r
}

func (r *orchRNG) NextU64() uint64 {
	x := r.state
	x ^= x >> 12
	x ^= x << 25
	x ^= x >> 27
	r.state = x
	return x * 0x2545f4914f6cdd1d
}

func (r *orchRNG) Unit() float64 {
	return float64(r.NextU64()>>11) / float64(uint64(1)<<53)
}

func (r *orchRNG) RangeF(lo, hi float64) float64 {
	return lo + (hi-lo)*r.Unit()
}

// orchMeshBuilder accumulates geometry for one PBR material slot.
type orchMeshBuilder struct {
	Pos []math3d.Vec3 `json:"-" yaml:"-" xml:"-"`
	Nrm []math3d.Vec3 `json:"-" yaml:"-" xml:"-"`
	Uv  []math3d.Vec2 `json:"-" yaml:"-" xml:"-"`
	Idx []uint32      `json:"-" yaml:"-" xml:"-"`
}

type orchBuilderSet struct {
	roughBark      orchMeshBuilder
	foliage        orchMeshBuilder
	foliageAccent  orchMeshBuilder
	fruitPrimary   orchMeshBuilder
	fruitSecondary orchMeshBuilder
	oakTimber      orchMeshBuilder
	shingleWood    orchMeshBuilder
	strawWicker    orchMeshBuilder
	mossyStone     orchMeshBuilder
	wroughtIron    orchMeshBuilder
	terracotta     orchMeshBuilder
	richSoil       orchMeshBuilder
	honeyAmber     orchMeshBuilder
	wellWater      orchMeshBuilder
}

func orchAllBuilders(bs *orchBuilderSet) []*orchMeshBuilder {
	return []*orchMeshBuilder{
		&bs.roughBark,
		&bs.foliage,
		&bs.foliageAccent,
		&bs.fruitPrimary,
		&bs.fruitSecondary,
		&bs.oakTimber,
		&bs.shingleWood,
		&bs.strawWicker,
		&bs.mossyStone,
		&bs.wroughtIron,
		&bs.terracotta,
		&bs.richSoil,
		&bs.honeyAmber,
		&bs.wellWater,
	}
}

func orchVecAdd(a, b [3]float64) [3]float64 {
	return [3]float64{a[0] + b[0], a[1] + b[1], a[2] + b[2]}
}

func orchVecSub(a, b [3]float64) [3]float64 {
	return [3]float64{a[0] - b[0], a[1] - b[1], a[2] - b[2]}
}

func orchVecScale(a [3]float64, s float64) [3]float64 {
	return [3]float64{a[0] * s, a[1] * s, a[2] * s}
}

func orchVecCross(a, b [3]float64) [3]float64 {
	return [3]float64{
		a[1]*b[2] - a[2]*b[1],
		a[2]*b[0] - a[0]*b[2],
		a[0]*b[1] - a[1]*b[0],
	}
}

func orchVecLen(a [3]float64) float64 {
	return math.Sqrt(a[0]*a[0] + a[1]*a[1] + a[2]*a[2])
}

func orchVecNorm(a [3]float64) [3]float64 {
	l := orchVecLen(a)
	if l < 1e-12 {
		return [3]float64{0, 1, 0}
	}
	return [3]float64{a[0] / l, a[1] / l, a[2] / l}
}

func orchRotEuler(p [3]float64, rx, ry, rz float64) [3]float64 {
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

func orchRotY(p [3]float64, yaw float64) [3]float64 {
	if yaw == 0 {
		return p
	}
	c, s := math.Cos(yaw), math.Sin(yaw)
	return [3]float64{p[0]*c + p[2]*s, p[1], -p[0]*s + p[2]*c}
}

func orchClamp(v, lo, hi float64) float64 {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

func orchToVec3(p [3]float64) math3d.Vec3 {
	return math3d.Vec3{X: float32(p[0]), Y: float32(p[1]), Z: float32(p[2])}
}

func orchPerpBasis(dir [3]float64) ([3]float64, [3]float64) {
	up := [3]float64{0, 1, 0}
	if math.Abs(dir[1]) > 0.92 {
		up = [3]float64{1, 0, 0}
	}
	u := orchVecNorm(orchVecCross(up, dir))
	v := orchVecNorm(orchVecCross(dir, u))
	return u, v
}

func orchXform(ox, oz, yaw float64, local [3]float64) [3]float64 {
	r := orchRotY(local, yaw)
	return [3]float64{ox + r[0], r[1], oz + r[2]}
}

func (b *orchMeshBuilder) AddTri(a, c, d [3]float64, uvA, uvC, uvD [2]float64) {
	cr := orchVecCross(orchVecSub(c, a), orchVecSub(d, a))
	if orchVecLen(cr) < 1e-12 {
		return
	}
	nv := orchToVec3(orchVecNorm(cr))
	base := uint32(len(b.Pos))
	b.Pos = append(b.Pos, orchToVec3(a), orchToVec3(c), orchToVec3(d))
	b.Nrm = append(b.Nrm, nv, nv, nv)
	b.Uv = append(b.Uv,
		math3d.Vec2{X: float32(uvA[0]), Y: float32(uvA[1])},
		math3d.Vec2{X: float32(uvC[0]), Y: float32(uvC[1])},
		math3d.Vec2{X: float32(uvD[0]), Y: float32(uvD[1])},
	)
	b.Idx = append(b.Idx, base, base+1, base+2)
}

func (b *orchMeshBuilder) AddQuad(a, c, d, e [3]float64, uScale, vScale float64) {
	if uScale < 1e-4 {
		uScale = 1
	}
	if vScale < 1e-4 {
		vScale = 1
	}
	uvA := [2]float64{0, 0}
	uvC := [2]float64{uScale, 0}
	uvD := [2]float64{uScale, vScale}
	uvE := [2]float64{0, vScale}
	b.AddTri(a, c, d, uvA, uvC, uvD)
	b.AddTri(a, d, e, uvA, uvD, uvE)
}

func (b *orchMeshBuilder) AddBox(center, size [3]float64, rx, ry, rz float64) {
	hx, hy, hz := size[0]*0.5, size[1]*0.5, size[2]*0.5
	corners := [8][3]float64{
		{-hx, -hy, -hz}, {hx, -hy, -hz}, {hx, hy, -hz}, {-hx, hy, -hz},
		{-hx, -hy, hz}, {hx, -hy, hz}, {hx, hy, hz}, {-hx, hy, hz},
	}
	for i := range corners {
		corners[i] = orchVecAdd(orchRotEuler(corners[i], rx, ry, rz), center)
	}
	b.AddQuad(corners[4], corners[5], corners[6], corners[7], size[0], size[1])
	b.AddQuad(corners[1], corners[0], corners[3], corners[2], size[0], size[1])
	b.AddQuad(corners[5], corners[1], corners[2], corners[6], size[2], size[1])
	b.AddQuad(corners[0], corners[4], corners[7], corners[3], size[2], size[1])
	b.AddQuad(corners[7], corners[6], corners[2], corners[3], size[0], size[2])
	b.AddQuad(corners[0], corners[1], corners[5], corners[4], size[0], size[2])
}

func (b *orchMeshBuilder) AddLocalBox(ox, oz, yaw float64, localCenter, size [3]float64, rx, ry, rz float64) {
	c := orchXform(ox, oz, yaw, localCenter)
	b.AddBox(c, size, rx, yaw+ry, rz)
}

func (b *orchMeshBuilder) AddCylinderBetween(p0, p1 [3]float64, r0, r1 float64, segs int, cap0, cap1 bool) {
	if segs < 3 {
		segs = 3
	}
	axis := orchVecSub(p1, p0)
	length := orchVecLen(axis)
	if length < 1e-6 {
		return
	}
	dir := orchVecScale(axis, 1.0/length)
	u, v := orchPerpBasis(dir)

	ring0 := make([][3]float64, segs)
	ring1 := make([][3]float64, segs)
	for i := 0; i < segs; i++ {
		ang := 2.0 * math.Pi * float64(i) / float64(segs)
		ca, sa := math.Cos(ang), math.Sin(ang)
		radial := orchVecAdd(orchVecScale(u, ca), orchVecScale(v, sa))
		ring0[i] = orchVecAdd(p0, orchVecScale(radial, r0))
		ring1[i] = orchVecAdd(p1, orchVecScale(radial, r1))
	}

	circ := max(0.05, math.Pi*(r0+r1))
	for i := 0; i < segs; i++ {
		ni := (i + 1) % segs
		u0 := float64(i) / float64(segs) * circ
		u1 := float64(i+1) / float64(segs) * circ
		b.AddTri(ring0[i], ring0[ni], ring1[ni], [2]float64{u0, 0}, [2]float64{u1, 0}, [2]float64{u1, length})
		b.AddTri(ring0[i], ring1[ni], ring1[i], [2]float64{u0, 0}, [2]float64{u1, length}, [2]float64{u0, length})
	}
	if cap0 && r0 > 1e-5 {
		for i := 0; i < segs; i++ {
			ni := (i + 1) % segs
			a0 := 2.0 * math.Pi * float64(i) / float64(segs)
			a1 := 2.0 * math.Pi * float64(ni) / float64(segs)
			b.AddTri(p0, ring0[ni], ring0[i],
				[2]float64{0.5, 0.5},
				[2]float64{0.5 + 0.5*math.Cos(a1), 0.5 + 0.5*math.Sin(a1)},
				[2]float64{0.5 + 0.5*math.Cos(a0), 0.5 + 0.5*math.Sin(a0)})
		}
	}
	if cap1 && r1 > 1e-5 {
		for i := 0; i < segs; i++ {
			ni := (i + 1) % segs
			a0 := 2.0 * math.Pi * float64(i) / float64(segs)
			a1 := 2.0 * math.Pi * float64(ni) / float64(segs)
			b.AddTri(p1, ring1[i], ring1[ni],
				[2]float64{0.5, 0.5},
				[2]float64{0.5 + 0.5*math.Cos(a0), 0.5 + 0.5*math.Sin(a0)},
				[2]float64{0.5 + 0.5*math.Cos(a1), 0.5 + 0.5*math.Sin(a1)})
		}
	}
}

func (b *orchMeshBuilder) AddEllipsoid(center, radii [3]float64, lonSegs, latSegs int, rx, ry, rz float64) {
	if radii[0] <= 1e-5 || radii[1] <= 1e-5 || radii[2] <= 1e-5 {
		return
	}
	if lonSegs < 6 {
		lonSegs = 6
	}
	if latSegs < 4 {
		latSegs = 4
	}
	grid := make([][][3]float64, latSegs+1)
	for lat := 0; lat <= latSegs; lat++ {
		theta := math.Pi * float64(lat) / float64(latSegs)
		st, ct := math.Sin(theta), math.Cos(theta)
		grid[lat] = make([][3]float64, lonSegs+1)
		for lon := 0; lon <= lonSegs; lon++ {
			phi := 2.0 * math.Pi * float64(lon) / float64(lonSegs)
			sp, cp := math.Sin(phi), math.Cos(phi)
			local := [3]float64{radii[0] * st * cp, radii[1] * ct, radii[2] * st * sp}
			grid[lat][lon] = orchVecAdd(orchRotEuler(local, rx, ry, rz), center)
		}
	}
	for lat := 0; lat < latSegs; lat++ {
		v0 := float64(lat) / float64(latSegs)
		v1 := float64(lat+1) / float64(latSegs)
		for lon := 0; lon < lonSegs; lon++ {
			u0 := float64(lon) / float64(lonSegs)
			u1 := float64(lon+1) / float64(lonSegs)
			a := grid[lat][lon]
			c := grid[lat+1][lon]
			d := grid[lat+1][lon+1]
			e := grid[lat][lon+1]
			if lat > 0 {
				b.AddTri(a, e, d, [2]float64{u0, v0}, [2]float64{u1, v0}, [2]float64{u1, v1})
			}
			if lat < latSegs-1 {
				b.AddTri(a, d, c, [2]float64{u0, v0}, [2]float64{u1, v1}, [2]float64{u0, v1})
			}
		}
	}
}

func (b *orchMeshBuilder) AddSphere(center [3]float64, radius float64, lonSegs, latSegs int) {
	b.AddEllipsoid(center, [3]float64{radius, radius, radius}, lonSegs, latSegs, 0, 0, 0)
}

func (b *orchMeshBuilder) AddTorusArc(center [3]float64, majorR, minorR float64, startAng, endAng float64, majSegs, minSegs int, rx, ry, rz float64) {
	if majSegs < 3 {
		majSegs = 3
	}
	if minSegs < 4 {
		minSegs = 4
	}
	fullLoop := math.Abs((endAng-startAng)-2.0*math.Pi) < 1e-4
	steps := majSegs
	if !fullLoop {
		steps = majSegs + 1
	}
	grid := make([][][3]float64, steps)
	for i := 0; i < steps; i++ {
		t := float64(i) / float64(majSegs)
		u := startAng + (endAng-startAng)*t
		cu, su := math.Cos(u), math.Sin(u)
		grid[i] = make([][3]float64, minSegs)
		for j := 0; j < minSegs; j++ {
			v := 2.0 * math.Pi * float64(j) / float64(minSegs)
			cv, sv := math.Cos(v), math.Sin(v)
			rr := majorR + minorR*cv
			local := [3]float64{rr * cu, minorR * sv, rr * su}
			grid[i][j] = orchVecAdd(orchRotEuler(local, rx, ry, rz), center)
		}
	}
	for i := 0; i < majSegs; i++ {
		ni := i + 1
		if fullLoop {
			ni = (i + 1) % majSegs
		}
		u0 := float64(i) / float64(majSegs)
		u1 := float64(i+1) / float64(majSegs)
		for j := 0; j < minSegs; j++ {
			nj := (j + 1) % minSegs
			v0 := float64(j) / float64(minSegs)
			v1 := float64(j+1) / float64(minSegs)
			a := grid[i][j]
			c := grid[i][nj]
			d := grid[ni][nj]
			e := grid[ni][j]
			b.AddTri(a, c, d, [2]float64{u0, v0}, [2]float64{u0, v1}, [2]float64{u1, v1})
			b.AddTri(a, d, e, [2]float64{u0, v0}, [2]float64{u1, v1}, [2]float64{u1, v0})
		}
	}
}

// addLathe revolves a 2D profile of [radius, y] pairs around the vertical Y axis at (cx, yBase, cz).
func (b *orchMeshBuilder) AddLathe(cx, yBase, cz float64, profile [][2]float64, segs int, capBottom, capTop bool) {
	if len(profile) < 2 {
		return
	}
	if segs < 6 {
		segs = 6
	}
	rings := make([][][3]float64, len(profile))
	for k, pt := range profile {
		r, y := pt[0], yBase+pt[1]
		rings[k] = make([][3]float64, segs)
		for i := 0; i < segs; i++ {
			ang := 2.0 * math.Pi * float64(i) / float64(segs)
			rings[k][i] = [3]float64{cx + r*math.Cos(ang), y, cz + r*math.Sin(ang)}
		}
	}
	for k := 0; k < len(profile)-1; k++ {
		v0 := float64(k) / float64(len(profile)-1)
		v1 := float64(k+1) / float64(len(profile)-1)
		for i := 0; i < segs; i++ {
			ni := (i + 1) % segs
			u0 := float64(i) / float64(segs)
			u1 := float64(i+1) / float64(segs)
			p00 := rings[k][i]
			p01 := rings[k][ni]
			p10 := rings[k+1][i]
			p11 := rings[k+1][ni]
			b.AddTri(p00, p10, p11, [2]float64{u0, v0}, [2]float64{u0, v1}, [2]float64{u1, v1})
			b.AddTri(p00, p11, p01, [2]float64{u0, v0}, [2]float64{u1, v1}, [2]float64{u1, v0})
		}
	}
	if capBottom && profile[0][0] > 1e-5 {
		center := [3]float64{cx, yBase + profile[0][1], cz}
		for i := 0; i < segs; i++ {
			ni := (i + 1) % segs
			a0 := 2.0 * math.Pi * float64(i) / float64(segs)
			a1 := 2.0 * math.Pi * float64(ni) / float64(segs)
			b.AddTri(center, rings[0][i], rings[0][ni],
				[2]float64{0.5, 0.5},
				[2]float64{0.5 + 0.5*math.Cos(a0), 0.5 + 0.5*math.Sin(a0)},
				[2]float64{0.5 + 0.5*math.Cos(a1), 0.5 + 0.5*math.Sin(a1)})
		}
	}
	last := len(profile) - 1
	if capTop && profile[last][0] > 1e-5 {
		center := [3]float64{cx, yBase + profile[last][1], cz}
		for i := 0; i < segs; i++ {
			ni := (i + 1) % segs
			a0 := 2.0 * math.Pi * float64(i) / float64(segs)
			a1 := 2.0 * math.Pi * float64(ni) / float64(segs)
			b.AddTri(center, rings[last][ni], rings[last][i],
				[2]float64{0.5, 0.5},
				[2]float64{0.5 + 0.5*math.Cos(a1), 0.5 + 0.5*math.Sin(a1)},
				[2]float64{0.5 + 0.5*math.Cos(a0), 0.5 + 0.5*math.Sin(a0)})
		}
	}
}

func (b *orchMeshBuilder) ScaleShift(sx, sy, sz, dy float64) {
	invX, invY, invZ := 1.0/sx, 1.0/sy, 1.0/sz
	for i := range b.Pos {
		b.Pos[i].X = float32(float64(b.Pos[i].X) * sx)
		b.Pos[i].Y = float32(float64(b.Pos[i].Y)*sy + dy)
		b.Pos[i].Z = float32(float64(b.Pos[i].Z) * sz)

		nx := float64(b.Nrm[i].X) * invX
		ny := float64(b.Nrm[i].Y) * invY
		nz := float64(b.Nrm[i].Z) * invZ
		nl := math.Sqrt(nx*nx + ny*ny + nz*nz)
		if nl > 1e-9 {
			b.Nrm[i] = math3d.Vec3{X: float32(nx / nl), Y: float32(ny / nl), Z: float32(nz / nl)}
		}
	}
}

func orchSetBoundsY(bs *orchBuilderSet) (float64, float64) {
	minY := math.Inf(1)
	maxY := math.Inf(-1)
	for _, b := range orchAllBuilders(bs) {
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

// orchAddFruit adds an apple (spherical) or pear (ovoid) with a tiny stem.
func orchAddFruit(bs *orchBuilderSet, center [3]float64, radius float64, secondary bool, rng *orchRNG) {
	if secondary {
		bs.fruitSecondary.AddEllipsoid(center, [3]float64{radius * 0.88, radius * 1.18, radius * 0.88}, 8, 6,
			rng.RangeF(-0.18, 0.18), rng.RangeF(0, math.Pi), rng.RangeF(-0.18, 0.18))
	} else {
		bs.fruitPrimary.AddEllipsoid(center, [3]float64{radius * 1.04, radius * 0.94, radius * 1.04}, 8, 6,
			rng.RangeF(-0.15, 0.15), rng.RangeF(0, math.Pi), rng.RangeF(-0.15, 0.15))
	}
	stemBot := [3]float64{center[0], center[1] + radius*0.85, center[2]}
	stemTop := [3]float64{center[0] + rng.RangeF(-0.015, 0.015), center[1] + radius*1.32, center[2] + rng.RangeF(-0.015, 0.015)}
	bs.roughBark.AddCylinderBetween(stemBot, stemTop, radius*0.10, radius*0.07, 4, false, true)
}

// orchAddHoneyPot adds a lathe-turned terracotta honey pot with lip, handles, and golden honey fill.
func orchAddHoneyPot(bs *orchBuilderSet, cx, yBase, cz, scale, yaw float64) {
	profile := [][2]float64{
		{0.11 * scale, 0.00},
		{0.16 * scale, 0.08 * scale},
		{0.18 * scale, 0.19 * scale},
		{0.15 * scale, 0.29 * scale},
		{0.11 * scale, 0.34 * scale},
		{0.13 * scale, 0.38 * scale},
		{0.12 * scale, 0.40 * scale},
	}
	bs.terracotta.AddLathe(cx, yBase, cz, profile, 12, true, false)
	bs.terracotta.AddLathe(cx, yBase, cz, [][2]float64{{0.12 * scale, 0.40 * scale}, {0.107 * scale, 0.40 * scale}, {0.106 * scale, 0.33 * scale}, {0, 0.33 * scale}}, 12, false, false)
	// Golden honey surface inside rim.
	bs.honeyAmber.AddCylinderBetween(
		[3]float64{cx, yBase + 0.34*scale, cz},
		[3]float64{cx, yBase + 0.37*scale, cz},
		0.105*scale, 0.105*scale, 10, false, true,
	)
	// Twin curved terracotta ear handles.
	for _, side := range []float64{-1, 1} {
		hLocal := [3]float64{side * 0.15 * scale, yBase + 0.27*scale, 0}
		hc := orchXform(cx, cz, yaw, hLocal)
		bs.terracotta.AddTorusArc(hc, 0.055*scale, 0.016*scale, -math.Pi*0.5, math.Pi*0.5, 7, 5, math.Pi*0.5, yaw+math.Pi*0.5*(1-side), 0)
	}
}

// orchAddBarrel adds a staved oak barrel with wrought-iron hoops and optional open amber cider top.
func orchAddBarrel(bs *orchBuilderSet, cx, yBase, cz, rMid, height float64, openCider bool) {
	rEnd := rMid * 0.84
	profile := [][2]float64{
		{rEnd, 0},
		{rMid * 0.94, height * 0.22},
		{rMid, height * 0.50},
		{rMid * 0.94, height * 0.78},
		{rEnd, height},
	}
	bs.oakTimber.AddLathe(cx, yBase, cz, profile, 14, true, !openCider)
	// Iron hoops.
	for _, frac := range []float64{0.14, 0.34, 0.66, 0.86} {
		// Interpolate radius near barrel profile.
		t := 1.0 - math.Abs(frac-0.5)*2.0
		hr := rEnd + (rMid-rEnd)*math.Pow(t, 0.65) + 0.010
		hy := yBase + height*frac
		bs.wroughtIron.AddTorusArc([3]float64{cx, hy, cz}, hr, 0.013, 0, 2*math.Pi, 16, 6, 0, 0, 0)
	}
	if openCider {
		// Inside of the staves and the bottom.
		bs.oakTimber.AddLathe(cx, yBase, cz, [][2]float64{{rEnd, height}, {rEnd * 0.93, height}, {rEnd * 0.93, height * 0.08}, {0, height * 0.08}}, 14, false, false)
		// Recessed liquid surface of pressed amber cider.
		bs.honeyAmber.AddCylinderBetween(
			[3]float64{cx, yBase + height*0.85, cz},
			[3]float64{cx, yBase + height*0.89, cz},
			rEnd*0.92, rEnd*0.92, 12, false, true,
		)
	}
}

// orchAddWoodenCrate builds one slatted orchard crate filled with apples & pears.
func orchAddWoodenCrate(bs *orchBuilderSet, ox, yBase, oz, yaw, cw, cd, ch float64, rng *orchRNG) {
	postW := 0.042
	slatT := 0.022
	hw, hd := cw*0.5, cd*0.5

	// 4 vertical corner posts.
	for _, sx := range []float64{-1, 1} {
		for _, sz := range []float64{-1, 1} {
			bs.oakTimber.AddLocalBox(ox, oz, yaw,
				[3]float64{sx * (hw - postW*0.5), yBase + ch*0.5, sz * (hd - postW*0.5)},
				[3]float64{postW, ch, postW}, 0, 0, 0)
			// Iron corner bracket near top.
			bs.wroughtIron.AddLocalBox(ox, oz, yaw,
				[3]float64{sx * (hw - postW*0.35), yBase + ch - 0.045, sz * (hd - postW*0.35)},
				[3]float64{postW + 0.012, 0.036, postW + 0.012}, 0, 0, 0)
		}
	}

	// Bottom floor planks (3 slats).
	for i := -1; i <= 1; i++ {
		fz := float64(i) * (cd * 0.30)
		bs.oakTimber.AddLocalBox(ox, oz, yaw,
			[3]float64{0, yBase + 0.018, fz},
			[3]float64{cw - 0.02, 0.024, cd * 0.26}, 0, 0, 0)
	}

	// 3 horizontal side slats on front, back, left, right.
	slatH := ch * 0.24
	for s := 0; s < 3; s++ {
		sy := yBase + 0.055 + float64(s)*(ch-0.11)/2.0
		// Front & back (+Z, -Z).
		for _, sz := range []float64{-1, 1} {
			bs.oakTimber.AddLocalBox(ox, oz, yaw,
				[3]float64{0, sy, sz * (hd - slatT*0.5)},
				[3]float64{cw, slatH, slatT}, 0, 0, 0)
		}
		// Left & right (-X, +X).
		for _, sx := range []float64{-1, 1} {
			bs.oakTimber.AddLocalBox(ox, oz, yaw,
				[3]float64{sx * (hw - slatT*0.5), sy, 0},
				[3]float64{slatT, slatH, cd}, 0, 0, 0)
		}
	}

	// Fill crate with heaped apples and pears.
	fruitR := min(cw, cd) * 0.125
	cols := 4
	rows := 3
	for layer := 0; layer < 2; layer++ {
		ly := yBase + ch*0.64 + float64(layer)*fruitR*1.45
		nCols := cols - layer
		nRows := rows - layer
		for ix := 0; ix < nCols; ix++ {
			fx := (float64(ix) - float64(nCols-1)*0.5) * (cw * 0.68 / float64(max(1, nCols-1)))
			if nCols == 1 {
				fx = 0
			}
			for iz := 0; iz < nRows; iz++ {
				fz := (float64(iz) - float64(nRows-1)*0.5) * (cd * 0.64 / float64(max(1, nRows-1)))
				if nRows == 1 {
					fz = 0
				}
				jx := rng.RangeF(-fruitR*0.22, fruitR*0.22)
				jz := rng.RangeF(-fruitR*0.22, fruitR*0.22)
				jy := rng.RangeF(-fruitR*0.14, fruitR*0.22)
				pos := orchXform(ox, oz, yaw, [3]float64{fx + jx, ly + jy, fz + jz})
				sec := rng.Unit() < 0.35
				orchAddFruit(bs, pos, fruitR*rng.RangeF(0.88, 1.12), sec, rng)
			}
		}
	}
	// A couple of fresh leaves tucked into the top fruit.
	for l := 0; l < 3; l++ {
		lp := orchXform(ox, oz, yaw, [3]float64{
			rng.RangeF(-hw*0.55, hw*0.55),
			yBase + ch*0.95 + rng.RangeF(0, 0.06),
			rng.RangeF(-hd*0.50, hd*0.50),
		})
		bs.foliage.AddEllipsoid(lp, [3]float64{0.055, 0.016, 0.032}, 6, 4, rng.RangeF(-0.3, 0.3), rng.RangeF(0, math.Pi), rng.RangeF(-0.3, 0.3))
	}
}

// orchAddWickerBasket builds a woven wicker harvest basket with braided rim, handles, and heaped fruit.
func orchAddWickerBasket(bs *orchBuilderSet, cx, yBase, cz, rBot, rTop, height, yaw float64, withHandles, withLid bool, rng *orchRNG) {
	// Ribbed woven body via multi-ring lathe with subtle horizontal weave ridges.
	steps := 7
	profile := make([][2]float64, steps+1)
	for i := 0; i <= steps; i++ {
		t := float64(i) / float64(steps)
		r := rBot + (rTop-rBot)*math.Pow(t, 0.78)
		if i > 0 && i < steps {
			if i%2 == 1 {
				r += 0.010
			} else {
				r -= 0.006
			}
		}
		profile[i] = [2]float64{r, height * t}
	}
	bs.strawWicker.AddLathe(cx, yBase, cz, profile, 14, true, false)

	// Thick braided wicker rim torus.
	bs.strawWicker.AddTorusArc([3]float64{cx, yBase + height, cz}, rTop, 0.024, 0, 2*math.Pi, 16, 6, 0, 0, 0)

	if withHandles {
		for _, side := range []float64{-1, 1} {
			hPos := orchXform(cx, cz, yaw, [3]float64{side * (rTop + 0.01), yBase + height + 0.01, 0})
			bs.strawWicker.AddTorusArc(hPos, 0.075, 0.018, 0, math.Pi, 8, 5, 0, yaw+math.Pi*0.5, 0)
		}
	}

	if withLid {
		// Slightly askew woven hamper lid.
		lidCenter := [3]float64{cx + 0.03, yBase + height + 0.032, cz - 0.02}
		bs.strawWicker.AddCylinderBetween(
			[3]float64{lidCenter[0], lidCenter[1] - 0.022, lidCenter[2]},
			[3]float64{lidCenter[0], lidCenter[1] + 0.024, lidCenter[2]},
			rTop*1.04, rTop*0.98, 14, true, true,
		)
		bs.strawWicker.AddTorusArc([3]float64{lidCenter[0], lidCenter[1] + 0.030, lidCenter[2]}, 0.055, 0.015, 0, math.Pi, 8, 5, 0, yaw, 0)
		return
	}

	// Inside of the weave and the bottom.
	bs.strawWicker.AddLathe(cx, yBase, cz, [][2]float64{{rTop, height}, {rTop - 0.016, height}, {rBot - 0.016, 0.016}, {0, 0.016}}, 14, false, false)

	// Heaped fruit inside the open basket.
	fruitR := rTop * 0.24
	for i := 0; i < 9; i++ {
		ang := 2.0*math.Pi*float64(i)/7.0 + rng.RangeF(-0.25, 0.25)
		dist := rTop * 0.50
		fy := yBase + height*0.86
		if i >= 7 {
			dist = rTop * 0.20 * float64(i-7)
			fy = yBase + height + fruitR*0.65
		}
		fp := [3]float64{cx + dist*math.Cos(ang), fy + rng.RangeF(-0.02, 0.03), cz + dist*math.Sin(ang)}
		orchAddFruit(bs, fp, fruitR*rng.RangeF(0.88, 1.12), rng.Unit() < 0.40, rng)
	}
	// Decorative leaves on top.
	for l := 0; l < 3; l++ {
		ang := rng.RangeF(0, 2*math.Pi)
		lp := [3]float64{cx + rTop*0.42*math.Cos(ang), yBase + height + 0.04, cz + rTop*0.42*math.Sin(ang)}
		bs.foliage.AddEllipsoid(lp, [3]float64{0.055, 0.015, 0.030}, 6, 4, 0.2, ang, -0.2)
	}
}

// Preset 1: fruit-tree
// Gnarled orchard apple/citrus tree with forked trunk, layered lush foliage canopy
// dotted with ripe fruit clusters, and a wooden harvest ladder leaning against a bough.
func orchBuildFruitTree(bs *orchBuilderSet, ox, oz, yaw, width, depth, height float64, withLadder bool, rng *orchRNG) {
	scaleH := height / 4.40
	scaleR := 0.5 * (width + depth) / 3.80

	// Ground soil mound around root collar.
	bs.richSoil.AddEllipsoid([3]float64{ox, 0.06 * scaleH, oz}, [3]float64{0.62 * scaleR, 0.10 * scaleH, 0.62 * scaleR}, 12, 6, 0, yaw, 0)

	// 5 gnarled surface roots radiating from trunk base to ground.
	for i := 0; i < 5; i++ {
		ang := yaw + 2.0*math.Pi*float64(i)/5.0 + rng.RangeF(-0.22, 0.22)
		p0 := [3]float64{ox + 0.14*scaleR*math.Cos(ang), 0.30 * scaleH, oz + 0.14*scaleR*math.Sin(ang)}
		p1 := [3]float64{ox + 0.44*scaleR*math.Cos(ang), 0.10 * scaleH, oz + 0.44*scaleR*math.Sin(ang)}
		p2 := [3]float64{ox + 0.68*scaleR*math.Cos(ang), 0.02 * scaleH, oz + 0.68*scaleR*math.Sin(ang)}
		bs.roughBark.AddCylinderBetween(p0, p1, 0.11*scaleR, 0.075*scaleR, 7, true, true)
		bs.roughBark.AddCylinderBetween(p1, p2, 0.075*scaleR, 0.035*scaleR, 6, false, true)
	}

	// Gnarled lower trunk built in 3 subtly curved segments up to the main fork.
	leanX := rng.RangeF(-0.10, 0.10) * scaleR
	leanZ := rng.RangeF(-0.10, 0.10) * scaleR
	t0 := [3]float64{ox, 0, oz}
	t1 := [3]float64{ox + leanX*0.45, 0.68 * scaleH, oz + leanZ*0.45}
	t2 := [3]float64{ox + leanX*0.85, 1.32 * scaleH, oz + leanZ*0.85}
	fork := [3]float64{ox + leanX, 1.85 * scaleH, oz + leanZ}

	bs.roughBark.AddCylinderBetween(t0, t1, 0.27*scaleR, 0.22*scaleR, 10, true, false)
	bs.roughBark.AddCylinderBetween(t1, t2, 0.22*scaleR, 0.19*scaleR, 10, false, false)
	bs.roughBark.AddCylinderBetween(t2, fork, 0.19*scaleR, 0.17*scaleR, 9, false, true)

	// 5 spreading primary boughs + secondary twigs + foliage crown lobes.
	type orchLobe struct {
		center [3]float64
		rx     float64
		ry     float64
		rz     float64
		accent bool
	}
	var lobes []orchLobe
	var ladderAnchor [3]float64

	numBoughs := 5
	for i := 0; i < numBoughs; i++ {
		ang := yaw + 2.0*math.Pi*float64(i)/float64(numBoughs) + rng.RangeF(-0.20, 0.20)
		spread := rng.RangeF(0.88, 1.18) * scaleR
		rise := rng.RangeF(0.95, 1.35) * scaleH
		mid := [3]float64{
			fork[0] + spread*0.52*math.Cos(ang),
			fork[1] + rise*0.54,
			fork[2] + spread*0.52*math.Sin(ang),
		}
		tip := [3]float64{
			fork[0] + spread*math.Cos(ang),
			fork[1] + rise,
			fork[2] + spread*math.Sin(ang),
		}
		bs.roughBark.AddCylinderBetween(fork, mid, 0.115*scaleR, 0.082*scaleR, 8, true, false)
		bs.roughBark.AddCylinderBetween(mid, tip, 0.082*scaleR, 0.048*scaleR, 7, false, true)

		if i == 0 {
			ladderAnchor = mid
		}

		// Two secondary forked twigs per bough.
		for _, side := range []float64{-1, 1} {
			subAng := ang + side*rng.RangeF(0.45, 0.72)
			subTip := [3]float64{
				mid[0] + rng.RangeF(0.55, 0.78)*scaleR*math.Cos(subAng),
				mid[1] + rng.RangeF(0.55, 0.88)*scaleH,
				mid[2] + rng.RangeF(0.55, 0.78)*scaleR*math.Sin(subAng),
			}
			bs.roughBark.AddCylinderBetween(mid, subTip, 0.058*scaleR, 0.030*scaleR, 6, false, true)
			lobes = append(lobes, orchLobe{
				center: [3]float64{subTip[0], subTip[1] + 0.12*scaleH, subTip[2]},
				rx:     rng.RangeF(0.62, 0.82) * scaleR,
				ry:     rng.RangeF(0.48, 0.64) * scaleH,
				rz:     rng.RangeF(0.62, 0.82) * scaleR,
				accent: side > 0 && rng.Unit() < 0.55,
			})
		}
		// Primary bough tip canopy lobe.
		lobes = append(lobes, orchLobe{
			center: [3]float64{tip[0], tip[1] + 0.15*scaleH, tip[2]},
			rx:     rng.RangeF(0.76, 0.96) * scaleR,
			ry:     rng.RangeF(0.56, 0.72) * scaleH,
			rz:     rng.RangeF(0.76, 0.96) * scaleR,
			accent: false,
		})
	}

	// Central upper crown dome lobes (sunlit accent on top).
	lobes = append(lobes,
		orchLobe{
			center: [3]float64{fork[0], fork[1] + 1.48*scaleH, fork[2]},
			rx:     1.05 * scaleR,
			ry:     0.74 * scaleH,
			rz:     1.05 * scaleR,
			accent: false,
		},
		orchLobe{
			center: [3]float64{fork[0] + 0.22*scaleR, fork[1] + 1.85*scaleH, fork[2] - 0.15*scaleR},
			rx:     0.78 * scaleR,
			ry:     0.58 * scaleH,
			rz:     0.78 * scaleR,
			accent: true,
		},
		orchLobe{
			center: [3]float64{fork[0] - 0.30*scaleR, fork[1] + 1.72*scaleH, fork[2] + 0.25*scaleR},
			rx:     0.72 * scaleR,
			ry:     0.52 * scaleH,
			rz:     0.72 * scaleR,
			accent: true,
		},
	)

	// Emit canopy lobes and dot their undersides/perimeters with ripe fruit clusters.
	fruitR := 0.068 * scaleR
	for _, lb := range lobes {
		target := &bs.foliage
		if lb.accent {
			target = &bs.foliageAccent
		}
		target.AddEllipsoid(lb.center, [3]float64{lb.rx, lb.ry, lb.rz}, 10, 7,
			rng.RangeF(-0.18, 0.18), rng.RangeF(0, math.Pi), rng.RangeF(-0.18, 0.18))

		// Hang 2-3 ripe fruit on the outer rim of each canopy cluster.
		count := 2
		if rng.Unit() < 0.45 {
			count = 3
		}
		for f := 0; f < count; f++ {
			fa := rng.RangeF(0, 2*math.Pi)
			fp := [3]float64{
				lb.center[0] + lb.rx*0.86*math.Cos(fa),
				lb.center[1] + rng.RangeF(-lb.ry*0.72, lb.ry*0.18),
				lb.center[2] + lb.rz*0.86*math.Sin(fa),
			}
			orchAddFruit(bs, fp, fruitR*rng.RangeF(0.85, 1.15), rng.Unit() < 0.30, rng)
		}
	}

	// Wooden harvest ladder leaning against the first bough.
	if withLadder {
		dirOut := orchVecNorm([3]float64{ladderAnchor[0] - ox, 0, ladderAnchor[2] - oz})
		sideDir := [3]float64{-dirOut[2], 0, dirOut[0]}
		footCenter := [3]float64{
			ladderAnchor[0] + dirOut[0]*0.92*scaleR,
			0.02,
			ladderAnchor[2] + dirOut[2]*0.92*scaleR,
		}
		topCenter := [3]float64{
			ladderAnchor[0] - dirOut[0]*0.12*scaleR,
			ladderAnchor[1] + 0.34*scaleH,
			ladderAnchor[2] - dirOut[2]*0.12*scaleR,
		}
		halfW := 0.21 * scaleR
		railR := 0.026 * scaleR
		leftBot := orchVecAdd(footCenter, orchVecScale(sideDir, -halfW))
		leftTop := orchVecAdd(topCenter, orchVecScale(sideDir, -halfW*0.86))
		rightBot := orchVecAdd(footCenter, orchVecScale(sideDir, halfW))
		rightTop := orchVecAdd(topCenter, orchVecScale(sideDir, halfW*0.86))
		bs.oakTimber.AddCylinderBetween(leftBot, leftTop, railR, railR*0.92, 6, true, true)
		bs.oakTimber.AddCylinderBetween(rightBot, rightTop, railR, railR*0.92, 6, true, true)

		const numRungs = 7
		for r := 1; r <= numRungs; r++ {
			t := float64(r) / float64(numRungs+1)
			rl := orchVecAdd(orchVecScale(leftBot, 1-t), orchVecScale(leftTop, t))
			rr := orchVecAdd(orchVecScale(rightBot, 1-t), orchVecScale(rightTop, t))
			bs.oakTimber.AddCylinderBetween(rl, rr, railR*0.72, railR*0.72, 6, true, true)
		}
	}
}

// Preset 2: beehive-stand
// Roofed timber apiary bench holding woven straw skeps, a Langstroth wooden hive box,
// and glazed clay honey pots.
func orchBuildBeehiveStand(bs *orchBuilderSet, ox, oz, yaw, width, depth, height float64, rng *orchRNG) {
	hw := width * 0.5
	hd := depth * 0.5
	benchY := height * 0.30
	frontPostH := height * 0.88
	backPostH := height * 0.76
	postW := 0.10

	// 4 corner timber posts.
	postX := hw - 0.16
	postZ := hd - 0.16
	for _, sx := range []float64{-1, 1} {
		// Front post (+Z, taller).
		bs.oakTimber.AddLocalBox(ox, oz, yaw,
			[3]float64{sx * postX, frontPostH * 0.5, postZ},
			[3]float64{postW, frontPostH, postW}, 0, 0, 0)
		// Back post (-Z, shorter for shed roof pitch).
		bs.oakTimber.AddLocalBox(ox, oz, yaw,
			[3]float64{sx * postX, backPostH * 0.5, -postZ},
			[3]float64{postW, backPostH, postW}, 0, 0, 0)
		// Side bench cross-rail.
		bs.oakTimber.AddLocalBox(ox, oz, yaw,
			[3]float64{sx * postX, benchY - 0.06, 0},
			[3]float64{0.07, 0.08, postZ * 2.0}, 0, 0, 0)
		// Lower side stretcher.
		bs.oakTimber.AddLocalBox(ox, oz, yaw,
			[3]float64{sx * postX, 0.22, 0},
			[3]float64{0.06, 0.06, postZ * 2.0}, 0, 0, 0)
		// Diagonal knee brace on front posts.
		p0 := orchXform(ox, oz, yaw, [3]float64{sx * postX, frontPostH - 0.36, postZ})
		p1 := orchXform(ox, oz, yaw, [3]float64{sx * (postX - 0.32), frontPostH - 0.05, postZ})
		bs.oakTimber.AddCylinderBetween(p0, p1, 0.032, 0.032, 6, true, true)
	}

	// Horizontal bench deck planks (4 planks) and front/back bench aprons.
	for _, sz := range []float64{-1, 1} {
		bs.oakTimber.AddLocalBox(ox, oz, yaw,
			[3]float64{0, benchY - 0.06, sz * postZ},
			[3]float64{postX * 2.0, 0.08, 0.06}, 0, 0, 0)
	}
	for i := 0; i < 4; i++ {
		pz := -postZ + 0.09 + float64(i)*(postZ*2.0-0.18)/3.0
		bs.oakTimber.AddLocalBox(ox, oz, yaw,
			[3]float64{0, benchY, pz},
			[3]float64{width - 0.14, 0.045, 0.22}, 0, 0, 0)
	}

	// Slatted timber windbreak along the back wall above the bench.
	for s := 0; s < 4; s++ {
		sy := benchY + 0.18 + float64(s)*0.22
		if sy < backPostH-0.06 {
			bs.oakTimber.AddLocalBox(ox, oz, yaw,
				[3]float64{0, sy, -postZ - 0.035},
				[3]float64{width - 0.18, 0.14, 0.028}, 0, 0, 0)
		}
	}

	// Roof purlins, rafters, and overlapping shingled shed roof.
	roofPitch := math.Atan2(frontPostH-backPostH, postZ*2.0)
	roofMidY := 0.5*(frontPostH+backPostH) + 0.06
	roofSpanZ := math.Hypot(postZ*2.0, frontPostH-backPostH) + 0.46

	// Front and back roof header beams.
	bs.oakTimber.AddLocalBox(ox, oz, yaw, [3]float64{0, frontPostH + 0.03, postZ}, [3]float64{width + 0.16, 0.09, 0.09}, 0, 0, 0)
	bs.oakTimber.AddLocalBox(ox, oz, yaw, [3]float64{0, backPostH + 0.03, -postZ}, [3]float64{width + 0.16, 0.09, 0.09}, 0, 0, 0)

	// 5 sloped rafters.
	for i := 0; i < 5; i++ {
		rxPos := -hw + 0.12 + float64(i)*(width-0.24)/4.0
		bs.oakTimber.AddLocalBox(ox, oz, yaw,
			[3]float64{rxPos, roofMidY, 0},
			[3]float64{0.06, 0.07, roofSpanZ}, -roofPitch, 0, 0)
	}

	// Overlapping courses of weathered roof shingles.
	const courses = 5
	courseD := roofSpanZ / float64(courses)
	for c := 0; c < courses; c++ {
		t := -0.5 + (float64(c)+0.5)/float64(courses)
		localZ := t * roofSpanZ
		localY := roofMidY + 0.055 + localZ*math.Sin(roofPitch) + float64(c)*0.004
		bs.shingleWood.AddLocalBox(ox, oz, yaw,
			[3]float64{0, localY, localZ * math.Cos(roofPitch)},
			[3]float64{width + 0.24, 0.034, courseD * 1.12}, -roofPitch+0.03, 0, 0)
	}

	// Left & Right woven straw skeps on the bench.
	skepBaseY := benchY + 0.025
	for _, side := range []float64{-1, 1} {
		sx := side * (width * 0.29)
		sc := orchXform(ox, oz, yaw, [3]float64{sx, skepBaseY, 0.02})
		// 9 stacked concentric straw coils tapering into a beehive dome.
		const coils = 9
		for k := 0; k < coils; k++ {
			t := float64(k) / float64(coils-1)
			r := 0.25 * math.Sin(math.Pi*(0.24+0.68*(1.0-t)))
			if k == 0 {
				r = 0.24
			}
			cy := sc[1] + 0.034 + float64(k)*0.060
			bs.strawWicker.AddTorusArc([3]float64{sc[0], cy, sc[2]}, r, 0.034, 0, 2*math.Pi, 16, 6, 0, 0, 0)
		}
		// Topknot cap.
		bs.strawWicker.AddSphere([3]float64{sc[0], sc[1] + 0.034 + float64(coils)*0.058, sc[2]}, 0.065, 8, 6)
		// Dark recessed hive entrance lip at the front base.
		bs.oakTimber.AddLocalBox(ox, oz, yaw,
			[3]float64{sx, skepBaseY + 0.032, 0.24},
			[3]float64{0.12, 0.045, 0.06}, 0, 0, 0)
	}

	// Center Langstroth wooden hive box with brood box, honey super, landing board, and pitched cap.
	bs.oakTimber.AddLocalBox(ox, oz, yaw, [3]float64{0, skepBaseY + 0.02, 0.14}, [3]float64{0.52, 0.03, 0.62}, 0, 0, 0)
	bs.oakTimber.AddLocalBox(ox, oz, yaw, [3]float64{0, skepBaseY + 0.17, 0.02}, [3]float64{0.48, 0.26, 0.48}, 0, 0, 0)
	bs.oakTimber.AddLocalBox(ox, oz, yaw, [3]float64{0, skepBaseY + 0.41, 0.02}, [3]float64{0.48, 0.20, 0.48}, 0, 0, 0)
	// Decorative trim strips & recessed hand grips on the hive boxes.
	for _, gy := range []float64{skepBaseY + 0.29, skepBaseY + 0.50} {
		bs.shingleWood.AddLocalBox(ox, oz, yaw, [3]float64{0, gy, 0.02}, [3]float64{0.51, 0.026, 0.51}, 0, 0, 0)
	}
	// Sloped Langstroth telescoping lid.
	bs.shingleWood.AddLocalBox(ox, oz, yaw, [3]float64{0, skepBaseY + 0.55, 0.02}, [3]float64{0.55, 0.06, 0.56}, 0.06, 0, 0)

	// 3 terracotta honey pots: 1 on bench corner, 2 grouped on ground beside right post.
	pot1 := orchXform(ox, oz, yaw, [3]float64{-hw + 0.24, skepBaseY, 0.28})
	orchAddHoneyPot(bs, pot1[0], pot1[1], pot1[2], 0.72, yaw+rng.RangeF(-0.4, 0.4))
	pot2 := orchXform(ox, oz, yaw, [3]float64{hw - 0.30, 0, postZ + 0.12})
	orchAddHoneyPot(bs, pot2[0], 0, pot2[2], 0.95, yaw+0.35)
	pot3 := orchXform(ox, oz, yaw, [3]float64{hw - 0.62, 0, postZ + 0.18})
	orchAddHoneyPot(bs, pot3[0], 0, pot3[2], 0.78, yaw-0.50)

	// Wrought-iron bee smoker hook & canister hanging on front-left post.
	hookP0 := orchXform(ox, oz, yaw, [3]float64{-postX, frontPostH * 0.68, postZ + 0.05})
	hookP1 := orchXform(ox, oz, yaw, [3]float64{-postX, frontPostH * 0.68, postZ + 0.16})
	bs.wroughtIron.AddCylinderBetween(hookP0, hookP1, 0.012, 0.012, 6, true, true)
	bs.wroughtIron.AddCylinderBetween(
		[3]float64{hookP1[0], hookP1[1] - 0.22, hookP1[2]},
		[3]float64{hookP1[0], hookP1[1] - 0.04, hookP1[2]},
		0.058, 0.052, 10, true, true,
	)
	bs.wroughtIron.AddCylinderBetween(
		[3]float64{hookP1[0], hookP1[1] - 0.04, hookP1[2]},
		[3]float64{hookP1[0], hookP1[1] + 0.03, hookP1[2]},
		0.052, 0.016, 8, false, true,
	)
}

// Preset 3: cider-press
// Heavy timber screw-press frame with slatted oak apple drum, iron handwheel,
// pouring spout, and catch barrel.
func orchBuildCiderPress(bs *orchBuilderSet, ox, oz, yaw, width, depth, height float64, rng *orchRNG) {
	frameW := width * 0.76
	frameH := height * 0.76
	bedY := height * 0.34
	uprightX := frameW * 0.44
	pressZ := -depth * 0.10

	// Base timber sled runners and cross-ties.
	for _, sx := range []float64{-1, 1} {
		bs.oakTimber.AddLocalBox(ox, oz, yaw,
			[3]float64{sx * uprightX, 0.065, pressZ},
			[3]float64{0.14, 0.13, depth * 0.72}, 0, 0, 0)
		// Vertical frame uprights.
		bs.oakTimber.AddLocalBox(ox, oz, yaw,
			[3]float64{sx * uprightX, frameH * 0.5, pressZ},
			[3]float64{0.14, frameH, 0.14}, 0, 0, 0)
		// Angled side buttress braces.
		for _, sz := range []float64{-1, 1} {
			p0 := orchXform(ox, oz, yaw, [3]float64{sx * uprightX, 0.12, pressZ + sz*depth*0.30})
			p1 := orchXform(ox, oz, yaw, [3]float64{sx * uprightX, bedY + 0.18, pressZ + sz*0.06})
			bs.oakTimber.AddCylinderBetween(p0, p1, 0.045, 0.042, 6, true, true)
		}
	}

	// Lower tie beam and heavy top headpiece crossbeam.
	bs.oakTimber.AddLocalBox(ox, oz, yaw, [3]float64{0, 0.18, pressZ}, [3]float64{frameW, 0.11, 0.12}, 0, 0, 0)
	bs.oakTimber.AddLocalBox(ox, oz, yaw, [3]float64{0, frameH - 0.08, pressZ}, [3]float64{frameW + 0.24, 0.18, 0.18}, 0, 0, 0)
	// Iron reinforcing collar plates at beam joints.
	for _, sx := range []float64{-1, 1} {
		bs.wroughtIron.AddLocalBox(ox, oz, yaw,
			[3]float64{sx * uprightX, frameH - 0.08, pressZ},
			[3]float64{0.16, 0.20, 0.20}, 0, 0, 0)
	}

	// Press bed deck with raised drip tray rim.
	bedW := frameW - 0.16
	bedD := depth * 0.52
	bs.oakTimber.AddLocalBox(ox, oz, yaw, [3]float64{0, bedY, pressZ}, [3]float64{bedW, 0.09, bedD}, 0, 0, 0)
	for _, sx := range []float64{-1, 1} {
		bs.oakTimber.AddLocalBox(ox, oz, yaw, [3]float64{sx * (bedW*0.5 - 0.03), bedY + 0.065, pressZ}, [3]float64{0.05, 0.06, bedD}, 0, 0, 0)
	}
	bs.oakTimber.AddLocalBox(ox, oz, yaw, [3]float64{0, bedY + 0.065, pressZ - bedD*0.5 + 0.03}, [3]float64{bedW, 0.06, 0.05}, 0, 0, 0)

	// Carved pouring spout projecting forward (+Z) over the catch barrel.
	spoutZ := pressZ + bedD*0.5 + 0.15
	bs.oakTimber.AddLocalBox(ox, oz, yaw, [3]float64{0, bedY - 0.01, spoutZ}, [3]float64{0.16, 0.045, 0.34}, 0.14, 0, 0)
	for _, sx := range []float64{-1, 1} {
		bs.oakTimber.AddLocalBox(ox, oz, yaw, [3]float64{sx * 0.07, bedY + 0.02, spoutZ}, [3]float64{0.025, 0.06, 0.34}, 0.14, 0, 0)
	}
	// Golden amber cider pouring stream into catch barrel.
	spoutTip := orchXform(ox, oz, yaw, [3]float64{0, bedY - 0.03, spoutZ + 0.15})
	barrelCenter := orchXform(ox, oz, yaw, [3]float64{0, 0, spoutZ + 0.22})
	bs.honeyAmber.AddCylinderBetween(
		spoutTip,
		[3]float64{barrelCenter[0], bedY * 0.62, barrelCenter[2]},
		0.018, 0.026, 8, true, true,
	)

	// Slatted oak apple press drum resting on the press bed.
	drumCenter := orchXform(ox, oz, yaw, [3]float64{0, bedY + 0.045, pressZ})
	drumR := min(bedW, bedD) * 0.38
	drumH := (frameH - 0.18 - bedY) * 0.62
	const numStaves = 18
	for i := 0; i < numStaves; i++ {
		ang := yaw + 2.0*math.Pi*float64(i)/float64(numStaves)
		stPos := [3]float64{
			drumCenter[0] + drumR*math.Cos(ang),
			drumCenter[1] + drumH*0.5,
			drumCenter[2] + drumR*math.Sin(ang),
		}
		bs.oakTimber.AddBox(stPos, [3]float64{0.032, drumH, 0.068}, 0, -ang, 0)
	}
	// 3 wrought-iron hoops around the slatted drum.
	for _, hf := range []float64{0.18, 0.50, 0.82} {
		bs.wroughtIron.AddTorusArc([3]float64{drumCenter[0], drumCenter[1] + drumH*hf, drumCenter[2]}, drumR+0.022, 0.015, 0, 2*math.Pi, 18, 6, 0, 0, 0)
	}
	// Wooden press follower disc & heaped apples inside top of drum.
	bs.oakTimber.AddCylinderBetween(
		[3]float64{drumCenter[0], drumCenter[1] + drumH*0.86, drumCenter[2]},
		[3]float64{drumCenter[0], drumCenter[1] + drumH*0.95, drumCenter[2]},
		drumR*0.88, drumR*0.88, 14, true, true,
	)
	for i := 0; i < 6; i++ {
		fa := 2.0*math.Pi*float64(i)/6.0 + rng.RangeF(-0.2, 0.2)
		fp := [3]float64{
			drumCenter[0] + drumR*0.58*math.Cos(fa),
			drumCenter[1] + drumH*0.98,
			drumCenter[2] + drumR*0.58*math.Sin(fa),
		}
		orchAddFruit(bs, fp, 0.055, i%3 == 0, rng)
	}

	// Central threaded wrought-iron screw & top spoked handwheel.
	screwBot := [3]float64{drumCenter[0], drumCenter[1] + drumH*0.92, drumCenter[2]}
	screwTop := [3]float64{drumCenter[0], height - 0.10, drumCenter[2]}
	bs.wroughtIron.AddCylinderBetween(screwBot, screwTop, 0.038, 0.038, 10, true, true)
	// Thread collar rings along screw shaft.
	for k := 0; k < 8; k++ {
		ty := screwBot[1] + 0.08 + float64(k)*(screwTop[1]-screwBot[1]-0.16)/7.0
		bs.wroughtIron.AddTorusArc([3]float64{drumCenter[0], ty, drumCenter[2]}, 0.042, 0.010, 0, 2*math.Pi, 12, 5, 0, 0, 0)
	}
	// Spoked iron handwheel at top of screw.
	wheelY := screwTop[1] - 0.04
	wheelR := frameW * 0.26
	bs.wroughtIron.AddTorusArc([3]float64{drumCenter[0], wheelY, drumCenter[2]}, wheelR, 0.022, 0, 2*math.Pi, 20, 6, 0, 0, 0)
	for s := 0; s < 4; s++ {
		sa := yaw + float64(s)*math.Pi*0.5
		p0 := [3]float64{drumCenter[0] - wheelR*math.Cos(sa), wheelY, drumCenter[2] - wheelR*math.Sin(sa)}
		p1 := [3]float64{drumCenter[0] + wheelR*math.Cos(sa), wheelY, drumCenter[2] + wheelR*math.Sin(sa)}
		bs.wroughtIron.AddCylinderBetween(p0, p1, 0.016, 0.016, 6, true, true)
	}
	// Vertical turning grip handle on wheel rim.
	gripBase := [3]float64{drumCenter[0] + wheelR*math.Cos(yaw), wheelY, drumCenter[2] + wheelR*math.Sin(yaw)}
	gripTop := [3]float64{gripBase[0], wheelY + 0.14, gripBase[2]}
	bs.oakTimber.AddCylinderBetween(gripBase, gripTop, 0.020, 0.024, 8, true, true)

	// Open oak catch barrel resting on y = 0 directly beneath the pouring spout.
	orchAddBarrel(bs, barrelCenter[0], 0, barrelCenter[2], 0.26, bedY*0.76, true)

	// Terracotta cider jug standing beside the catch barrel.
	jugPos := orchXform(ox, oz, yaw, [3]float64{0.44, 0, spoutZ + 0.14})
	orchAddHoneyPot(bs, jugPos[0], 0, jugPos[2], 0.90, yaw+0.5)
}

// Preset 4: harvest-crates
// Clustered stack of slatted wooden orchard crates brimming with red/golden apples and pears.
func orchBuildHarvestCrates(bs *orchBuilderSet, ox, oz, yaw, width, depth, height float64, rng *orchRNG) {
	cw := width * 0.36
	cd := depth * 0.30
	ch := height * 0.36

	// 3 base crates on y = 0 arranged in a tight rustic cluster.
	type orchCrateSpec struct {
		lx, y, lz, dyaw float64
	}
	specs := []orchCrateSpec{
		{-cw * 0.56, 0, -cd * 0.32, 0.08 + rng.RangeF(-0.06, 0.06)},
		{cw * 0.56, 0, -cd * 0.18, -0.14 + rng.RangeF(-0.06, 0.06)},
		{-cw * 0.06, 0, cd * 0.68, 0.22 + rng.RangeF(-0.06, 0.06)},
		// 2 upper stacked crates.
		{-cw * 0.44, ch, -cd * 0.26, -0.12 + rng.RangeF(-0.05, 0.05)},
		{cw * 0.46, ch, -cd * 0.12, 0.18 + rng.RangeF(-0.05, 0.05)},
		// 1 hero top crate crowning the stack.
		{0.02, ch * 2.0, -cd * 0.20, 0.05 + rng.RangeF(-0.06, 0.06)},
	}
	for _, sp := range specs {
		pos := orchXform(ox, oz, yaw, [3]float64{sp.lx, sp.y, sp.lz})
		orchAddWoodenCrate(bs, pos[0], sp.y, pos[2], yaw+sp.dyaw, cw, cd, ch, rng)
	}

	// 5 spilled apples and pears resting on the ground near the front crate.
	for i := 0; i < 5; i++ {
		ang := yaw + rng.RangeF(0.2, 2.6)
		dist := rng.RangeF(cd*0.85, cd*1.30)
		fr := rng.RangeF(0.055, 0.072)
		fp := [3]float64{ox + dist*math.Cos(ang), fr * 0.92, oz + dist*math.Sin(ang)}
		orchAddFruit(bs, fp, fr, i%2 == 1, rng)
	}
}

// Preset 5: stone-well
// Cobblestone village garden well with mossy coping, twin timber posts, gabled shingle roof,
// rope windlass, and hanging oak bucket.
func orchBuildStoneWell(bs *orchBuilderSet, ox, oz, yaw, width, depth, height float64, rng *orchRNG) {
	outerR := min(width, depth) * 0.40
	wallH := height * 0.30
	postH := height * 0.72
	peakY := height

	// 5 staggered courses of cobblestone blocks forming the circular masonry well drum.
	const courses = 5
	courseH := wallH / float64(courses)
	const stonesPerRing = 14
	for c := 0; c < courses; c++ {
		cy := courseH * (float64(c) + 0.5)
		offsetAng := float64(c%2) * (math.Pi / float64(stonesPerRing))
		for s := 0; s < stonesPerRing; s++ {
			ang := yaw + offsetAng + 2.0*math.Pi*float64(s)/float64(stonesPerRing)
			rJit := outerR + rng.RangeF(-0.015, 0.018)
			arcW := 2.0*math.Pi*outerR/float64(stonesPerRing)*0.92 + rng.RangeF(-0.01, 0.01)
			stonePos := [3]float64{ox + rJit*math.Cos(ang), cy, oz + rJit*math.Sin(ang)}
			bs.mossyStone.AddBox(stonePos, [3]float64{0.24, courseH * 0.92, arcW}, 0, -ang, 0)
		}
	}

	// Wider beveled mossy coping stone ring capping the masonry drum.
	const copingStones = 12
	for s := 0; s < copingStones; s++ {
		ang := yaw + 2.0*math.Pi*float64(s)/float64(copingStones)
		arcW := 2.0 * math.Pi * (outerR + 0.05) / float64(copingStones) * 0.96
		pos := [3]float64{ox + (outerR+0.03)*math.Cos(ang), wallH + 0.055, oz + (outerR+0.03)*math.Sin(ang)}
		bs.mossyStone.AddBox(pos, [3]float64{0.34, 0.11, arcW}, 0, -ang, 0)
	}

	// Deep well water disc visible inside the shaft.
	bs.wellWater.AddCylinderBetween(
		[3]float64{ox, wallH * 0.42, oz},
		[3]float64{ox, wallH * 0.46, oz},
		outerR-0.12, outerR-0.12, 14, false, true,
	)

	// Moss & ivy tufts tucked around the stone base and coping.
	for i := 0; i < 8; i++ {
		ang := yaw + 2.0*math.Pi*float64(i)/8.0 + rng.RangeF(-0.2, 0.2)
		ty := 0.08
		rr := outerR + 0.14
		if i%3 == 0 {
			ty = wallH + 0.09
			rr = outerR + 0.12
		}
		bs.foliage.AddEllipsoid([3]float64{ox + rr*math.Cos(ang), ty, oz + rr*math.Sin(ang)},
			[3]float64{0.12, 0.06, 0.10}, 6, 4, 0, ang, 0)
	}

	// Twin timber roof posts rising from opposite sides (-X, +X) of the stone wall.
	postX := outerR + 0.02
	for _, sx := range []float64{-1, 1} {
		bs.oakTimber.AddLocalBox(ox, oz, yaw,
			[3]float64{sx * postX, (wallH + postH) * 0.5, 0},
			[3]float64{0.13, postH - wallH + 0.14, 0.13}, 0, 0, 0)
		// Angled knee braces supporting the gable eaves.
		p0 := orchXform(ox, oz, yaw, [3]float64{sx * postX, postH - 0.44, 0})
		p1 := orchXform(ox, oz, yaw, [3]float64{sx * (postX - 0.34), postH - 0.06, 0})
		bs.oakTimber.AddCylinderBetween(p0, p1, 0.036, 0.036, 6, true, true)
	}

	// Top tie beam & gabled A-frame roof rafters.
	roofW := width * 1.04
	roofHalfD := depth * 0.56
	gableH := peakY - postH
	slopeLen := math.Hypot(roofHalfD, gableH)
	slopeAng := math.Atan2(gableH, roofHalfD)

	bs.oakTimber.AddLocalBox(ox, oz, yaw, [3]float64{0, postH, 0}, [3]float64{postX*2.0 + 0.24, 0.11, 0.12}, 0, 0, 0)
	// Ridge beam at peak.
	bs.oakTimber.AddLocalBox(ox, oz, yaw, [3]float64{0, peakY - 0.04, 0}, [3]float64{roofW + 0.10, 0.10, 0.10}, 0, 0, 0)

	// Gable triangular rafters at left & right ends.
	for _, sx := range []float64{-1, 1} {
		for _, sz := range []float64{-1, 1} {
			pEave := orchXform(ox, oz, yaw, [3]float64{sx * postX, postH - 0.04, sz * roofHalfD})
			pPeak := orchXform(ox, oz, yaw, [3]float64{sx * postX, peakY - 0.04, 0})
			bs.oakTimber.AddCylinderBetween(pEave, pPeak, 0.048, 0.048, 6, true, true)
		}
	}

	// Overlapping shingled roof courses on both gable slopes (+Z and -Z).
	const roofCourses = 5
	courseLen := slopeLen / float64(roofCourses)
	for _, sz := range []float64{-1, 1} {
		for c := 0; c < roofCourses; c++ {
			t := (float64(c) + 0.5) / float64(roofCourses)
			lz := sz * roofHalfD * (1.0 - t)
			ly := postH + gableH*t + 0.045
			bs.shingleWood.AddLocalBox(ox, oz, yaw,
				[3]float64{0, ly, lz},
				[3]float64{roofW, 0.042, courseLen * 1.14}, sz*slopeAng, 0, 0)
		}
	}

	// Horizontal timber windlass roller + coiled rope + wrought-iron hand crank.
	windlassY := wallH + (postH-wallH)*0.56
	wLeft := orchXform(ox, oz, yaw, [3]float64{-postX, windlassY, 0})
	wRight := orchXform(ox, oz, yaw, [3]float64{postX, windlassY, 0})
	bs.oakTimber.AddCylinderBetween(wLeft, wRight, 0.068, 0.068, 10, true, true)

	// Coiled straw/hemp rope wrapped around the middle of the windlass.
	for k := -4; k <= 4; k++ {
		rp := orchXform(ox, oz, yaw, [3]float64{float64(k) * 0.032, windlassY, 0})
		bs.strawWicker.AddTorusArc(rp, 0.078, 0.016, 0, 2*math.Pi, 12, 5, 0, yaw, math.Pi*0.5)
	}

	// Wrought-iron S-crank on the right post (+X).
	c0 := orchXform(ox, oz, yaw, [3]float64{postX, windlassY, 0})
	c1 := orchXform(ox, oz, yaw, [3]float64{postX + 0.16, windlassY, 0})
	c2 := orchXform(ox, oz, yaw, [3]float64{postX + 0.16, windlassY + 0.22, 0})
	c3 := orchXform(ox, oz, yaw, [3]float64{postX + 0.34, windlassY + 0.22, 0})
	bs.wroughtIron.AddCylinderBetween(c0, c1, 0.018, 0.018, 6, true, true)
	bs.wroughtIron.AddCylinderBetween(c1, c2, 0.016, 0.016, 6, true, true)
	bs.oakTimber.AddCylinderBetween(c2, c3, 0.022, 0.022, 8, true, true)

	// Hanging rope descending to an oak water bucket hovering just above the coping.
	bucketY := wallH + 0.20
	ropeTop := orchXform(ox, oz, yaw, [3]float64{0, windlassY - 0.06, 0.05})
	ropeBot := orchXform(ox, oz, yaw, [3]float64{0, bucketY + 0.34, 0.05})
	bs.strawWicker.AddCylinderBetween(ropeTop, ropeBot, 0.014, 0.014, 6, true, true)

	// Hanging oak bucket (tapered cylinder + 2 iron hoops + arched iron bail handle + water inside).
	bCenter := [3]float64{ropeBot[0], bucketY, ropeBot[2]}
	bucketH := 0.26
	bs.oakTimber.AddCylinderBetween(bCenter, [3]float64{bCenter[0], bCenter[1] + bucketH, bCenter[2]}, 0.11, 0.145, 12, true, false)
	bs.oakTimber.AddLathe(bCenter[0], bCenter[1], bCenter[2], [][2]float64{{0.145, bucketH}, {0.133, bucketH}, {0.098, 0.012}, {0, 0.012}}, 12, false, false)
	bs.wellWater.AddCylinderBetween(
		[3]float64{bCenter[0], bCenter[1] + bucketH*0.72, bCenter[2]},
		[3]float64{bCenter[0], bCenter[1] + bucketH*0.76, bCenter[2]},
		0.13, 0.13, 10, false, true,
	)
	bs.wroughtIron.AddTorusArc([3]float64{bCenter[0], bCenter[1] + bucketH*0.24, bCenter[2]}, 0.122, 0.010, 0, 2*math.Pi, 14, 5, 0, 0, 0)
	bs.wroughtIron.AddTorusArc([3]float64{bCenter[0], bCenter[1] + bucketH*0.78, bCenter[2]}, 0.142, 0.010, 0, 2*math.Pi, 14, 5, 0, 0, 0)
	bs.wroughtIron.AddTorusArc([3]float64{bCenter[0], bCenter[1] + bucketH, bCenter[2]}, 0.14, 0.010, 0, math.Pi, 10, 5, 0, yaw, 0)
}

// Preset 6: wicker-baskets
// Grouped harvest baskets and woven hampers arranged around a rustic timber sorting table.
func orchBuildWickerBaskets(bs *orchBuilderSet, ox, oz, yaw, width, depth, height float64, rng *orchRNG) {
	tableW := width * 0.72
	tableD := depth * 0.56
	tableH := height * 0.64
	legX := tableW*0.5 - 0.10
	legZ := tableD*0.5 - 0.10

	// 4 stout timber table legs & stretcher rails.
	for _, sx := range []float64{-1, 1} {
		for _, sz := range []float64{-1, 1} {
			bs.oakTimber.AddLocalBox(ox, oz, yaw,
				[3]float64{sx * legX, tableH * 0.5, sz * legZ},
				[3]float64{0.08, tableH, 0.08}, 0, 0, 0)
		}
		bs.oakTimber.AddLocalBox(ox, oz, yaw,
			[3]float64{sx * legX, 0.22, 0},
			[3]float64{0.05, 0.06, legZ * 2.0}, 0, 0, 0)
	}
	bs.oakTimber.AddLocalBox(ox, oz, yaw, [3]float64{0, 0.22, 0}, [3]float64{legX * 2.0, 0.055, 0.06}, 0, 0, 0)
	for _, sz := range []float64{-1, 1} {
		bs.oakTimber.AddLocalBox(ox, oz, yaw, [3]float64{0, tableH - 0.08, sz * legZ}, [3]float64{legX * 2.0, 0.08, 0.04}, 0, 0, 0)
	}

	// 5-plank rustic tabletop.
	const planks = 5
	plankD := (tableD - 0.04) / float64(planks)
	for i := 0; i < planks; i++ {
		pz := -tableD*0.5 + plankD*(float64(i)+0.5) + 0.02
		bs.oakTimber.AddLocalBox(ox, oz, yaw,
			[3]float64{0, tableH, pz},
			[3]float64{tableW, 0.042, plankD * 0.90}, 0, 0, 0)
	}

	// 2 open woven harvest baskets on top of the sorting table.
	topY := tableH + 0.022
	b1 := orchXform(ox, oz, yaw, [3]float64{-tableW * 0.25, topY, 0.02})
	orchAddWickerBasket(bs, b1[0], topY, b1[2], 0.18, 0.26, 0.26, yaw+0.25, true, false, rng)

	b2 := orchXform(ox, oz, yaw, [3]float64{tableW * 0.22, topY, -0.05})
	orchAddWickerBasket(bs, b2[0], topY, b2[2], 0.16, 0.24, 0.22, yaw-0.40, true, false, rng)

	// Scattered sorted apples & pears resting directly on the tabletop.
	for i := 0; i < 6; i++ {
		fp := orchXform(ox, oz, yaw, [3]float64{
			rng.RangeF(-tableW*0.08, tableW*0.10),
			topY + 0.052,
			rng.RangeF(-tableD*0.30, tableD*0.32),
		})
		orchAddFruit(bs, fp, 0.055, i%2 == 0, rng)
	}

	// 3 larger woven floor hampers & bushel baskets arranged around the sorting table on y = 0.
	f1 := orchXform(ox, oz, yaw, [3]float64{-tableW*0.5 - 0.22, 0, 0.18})
	orchAddWickerBasket(bs, f1[0], 0, f1[2], 0.22, 0.28, 0.56, yaw+0.2, false, true, rng)

	f2 := orchXform(ox, oz, yaw, [3]float64{tableW*0.48 + 0.18, 0, 0.24})
	orchAddWickerBasket(bs, f2[0], 0, f2[2], 0.20, 0.30, 0.38, yaw-0.3, true, false, rng)

	f3 := orchXform(ox, oz, yaw, [3]float64{-0.14, 0, tableD*0.5 + 0.24})
	orchAddWickerBasket(bs, f3[0], 0, f3[2], 0.19, 0.28, 0.34, yaw+0.6, true, false, rng)

	// Clay cider jug on the ground beside the right leg.
	jp := orchXform(ox, oz, yaw, [3]float64{tableW * 0.24, 0, tableD*0.5 + 0.18})
	orchAddHoneyPot(bs, jp[0], 0, jp[2], 0.85, yaw-0.3)
}

// Preset 7: wheelbarrow
// Classic wooden-tray garden wheelbarrow with spoked iron-rimmed wheel, handles,
// resting legs, and heaped fruit & orchard soil.
func orchBuildWheelbarrow(bs *orchBuilderSet, ox, oz, yaw, width, depth, height float64, rng *orchRNG) {
	// Oriented along local X: front wheel at +X, handles at -X.
	wheelR := height * 0.34
	wheelX := width * 0.34
	wheelCenter := orchXform(ox, oz, yaw, [3]float64{wheelX, wheelR, 0})

	// Front spoked wheel: wrought-iron tire rim, oak felloe ring, 8 spokes, iron hub & axle.
	bs.wroughtIron.AddTorusArc(wheelCenter, wheelR-0.018, 0.020, 0, 2*math.Pi, 22, 6, math.Pi*0.5, yaw, 0)
	bs.oakTimber.AddTorusArc(wheelCenter, wheelR-0.044, 0.022, 0, 2*math.Pi, 20, 6, math.Pi*0.5, yaw, 0)
	axleL := orchXform(ox, oz, yaw, [3]float64{wheelX, wheelR, -0.14})
	axleR := orchXform(ox, oz, yaw, [3]float64{wheelX, wheelR, 0.14})
	bs.wroughtIron.AddCylinderBetween(axleL, axleR, 0.024, 0.024, 8, true, true)
	bs.oakTimber.AddCylinderBetween(
		orchXform(ox, oz, yaw, [3]float64{wheelX, wheelR, -0.05}),
		orchXform(ox, oz, yaw, [3]float64{wheelX, wheelR, 0.05}),
		0.055, 0.055, 10, true, true,
	)
	for s := 0; s < 8; s++ {
		sa := float64(s) * math.Pi * 0.25
		sp0 := orchXform(ox, oz, yaw, [3]float64{wheelX, wheelR, 0})
		sp1 := orchXform(ox, oz, yaw, [3]float64{wheelX + (wheelR-0.04)*math.Cos(sa), wheelR + (wheelR-0.04)*math.Sin(sa), 0})
		bs.oakTimber.AddCylinderBetween(sp0, sp1, 0.015, 0.014, 6, false, true)
	}

	// Twin long timber shafts/handles from rear grips (-X) to front axle fork (+X).
	handleX := -width * 0.48
	handleY := height * 0.54
	for _, sz := range []float64{-1, 1} {
		pRear := orchXform(ox, oz, yaw, [3]float64{handleX, handleY, sz * depth * 0.30})
		pFront := orchXform(ox, oz, yaw, [3]float64{wheelX + 0.03, wheelR, sz * 0.11})
		bs.oakTimber.AddCylinderBetween(pRear, pFront, 0.028, 0.032, 8, true, true)

		// Rear resting legs touching y = 0.
		legTop := orchXform(ox, oz, yaw, [3]float64{-width * 0.18, height * 0.44, sz * depth * 0.25})
		legBot := orchXform(ox, oz, yaw, [3]float64{-width * 0.22, 0.01, sz * depth * 0.29})
		bs.oakTimber.AddCylinderBetween(legBot, legTop, 0.028, 0.032, 6, true, true)
	}
	// Cross-brace between rear legs.
	bs.oakTimber.AddLocalBox(ox, oz, yaw,
		[3]float64{-width * 0.20, 0.16, 0},
		[3]float64{0.04, 0.05, depth * 0.56}, 0, 0, 0)

	// Flared trapezoidal wooden tray/hopper.
	trayX := -width * 0.03
	trayY := height * 0.46
	trayL := width * 0.48
	trayW := depth * 0.66
	trayH := height * 0.34

	// Tray floor.
	bs.oakTimber.AddLocalBox(ox, oz, yaw, [3]float64{trayX, trayY, 0}, [3]float64{trayL, 0.04, trayW}, 0, 0, 0.05)
	// Flared left & right side walls.
	for _, sz := range []float64{-1, 1} {
		bs.oakTimber.AddLocalBox(ox, oz, yaw,
			[3]float64{trayX, trayY + trayH*0.52, sz * (trayW*0.5 + 0.04)},
			[3]float64{trayL * 1.06, trayH, 0.034}, -sz*0.26, 0, 0.05)
	}
	// Slanted front dashboard (+X) and rear backboard (-X).
	bs.oakTimber.AddLocalBox(ox, oz, yaw,
		[3]float64{trayX + trayL*0.54, trayY + trayH*0.56, 0},
		[3]float64{0.036, trayH * 1.15, trayW * 1.14}, 0, 0, -0.34)
	bs.oakTimber.AddLocalBox(ox, oz, yaw,
		[3]float64{trayX - trayL*0.50, trayY + trayH*0.44, 0},
		[3]float64{0.036, trayH * 0.92, trayW * 1.08}, 0, 0, 0.22)

	// Wrought-iron corner brackets reinforcing the tray.
	for _, sz := range []float64{-1, 1} {
		bs.wroughtIron.AddLocalBox(ox, oz, yaw,
			[3]float64{trayX + trayL*0.52, trayY + trayH*0.76, sz * trayW * 0.56},
			[3]float64{0.08, 0.04, 0.04}, 0, 0, -0.30)
	}

	// Heaped mound of rich orchard soil inside the tray.
	soilCenter := orchXform(ox, oz, yaw, [3]float64{trayX + 0.02, trayY + trayH*0.66, 0})
	bs.richSoil.AddEllipsoid(soilCenter, [3]float64{trayL * 0.44, trayH * 0.56, trayW * 0.44}, 10, 7, 0, yaw, 0)

	// Freshly harvested apples, pears, and leafy sprigs heaped atop the soil mound.
	for i := 0; i < 12; i++ {
		fx := trayX + rng.RangeF(-trayL*0.34, trayL*0.36)
		fz := rng.RangeF(-trayW*0.34, trayW*0.34)
		fy := trayY + trayH*0.92 + rng.RangeF(0.0, 0.14) - 0.18*(math.Abs(fx-trayX)/(trayL*0.5)+math.Abs(fz)/(trayW*0.5))
		fp := orchXform(ox, oz, yaw, [3]float64{fx, fy, fz})
		orchAddFruit(bs, fp, rng.RangeF(0.052, 0.068), i%3 == 0, rng)
	}
	for l := 0; l < 4; l++ {
		lp := orchXform(ox, oz, yaw, [3]float64{
			trayX + rng.RangeF(-trayL*0.30, trayL*0.30),
			trayY + trayH*1.04 + rng.RangeF(0, 0.05),
			rng.RangeF(-trayW*0.28, trayW*0.28),
		})
		bs.foliage.AddEllipsoid(lp, [3]float64{0.06, 0.016, 0.032}, 6, 4, 0.2, yaw+float64(l), -0.15)
	}
}

// Preset 8: orchard-grove
// Complete curated pastoral orchard vignette combining fruit trees, harvest crates,
// cider press, beehive stand, stone well, wicker baskets, and wheelbarrow.
func orchBuildOrchardGrove(bs *orchBuilderSet, width, depth, height float64, rng *orchRNG) {
	// Pastoral meadow plinth: rich earth base + lush grassy turf top + stepping stone path.
	plinthH := 0.14
	bs.richSoil.AddCylinderBetween([3]float64{0, 0, 0}, [3]float64{0, plinthH * 0.65, 0}, width*0.49, width*0.48, 24, true, true)
	bs.foliage.AddCylinderBetween([3]float64{0, plinthH * 0.65, 0}, [3]float64{0, plinthH, 0}, width*0.47, width*0.46, 24, false, true)

	// Cobblestone stepping stones leading from the front path toward the stone well & press.
	for i := 0; i < 6; i++ {
		t := float64(i) / 5.0
		sx := -0.35 + 1.45*t + rng.RangeF(-0.12, 0.12)
		sz := depth*0.36 - 3.60*t + rng.RangeF(-0.10, 0.10)
		bs.mossyStone.AddCylinderBetween(
			[3]float64{sx, plinthH - 0.01, sz},
			[3]float64{sx, plinthH + 0.035, sz},
			0.30+rng.RangeF(-0.04, 0.05), 0.27+rng.RangeF(-0.04, 0.05), 8, false, true,
		)
	}

	// Helper to shift a sub-assembly onto the meadow plinth surface.
	baseIdx := make([]int, len(orchAllBuilders(bs)))
	for i, b := range orchAllBuilders(bs) {
		baseIdx[i] = len(b.Pos)
	}

	// 1. Three gnarled fruit trees framing the grove (one with harvest ladder).
	orchBuildFruitTree(bs, -3.55, -2.65, 0.45, 3.65, 3.65, height*0.95, true, rng)
	orchBuildFruitTree(bs, 3.45, -2.80, -1.10, 3.45, 3.45, height*0.88, false, rng)
	orchBuildFruitTree(bs, -3.90, 1.95, 1.85, 3.20, 3.20, height*0.82, false, rng)

	// 2. Cobblestone village well anchoring the right-center clearing.
	orchBuildStoneWell(bs, 2.35, 0.25, -0.38, 2.05, 2.05, 2.95, rng)

	// 3. Heavy timber cider press in the central-left work area.
	orchBuildCiderPress(bs, -1.35, -0.45, 0.34, 1.85, 1.55, 2.15, rng)

	// 4. Roofed beehive stand along the sunlit back-center edge.
	orchBuildBeehiveStand(bs, 0.15, -3.65, 0.06, 2.45, 1.28, 2.05, rng)

	// 5. Harvest crates stacked beside the cider press.
	orchBuildHarvestCrates(bs, -2.15, 1.85, 0.52, 1.85, 1.65, 1.25, rng)

	// 6. Wicker baskets & sorting table in the right-front foreground.
	orchBuildWickerBaskets(bs, 2.85, 2.65, -0.58, 2.15, 1.60, 1.18, rng)

	// 7. Garden wheelbarrow parked along the front stepping-stone path.
	orchBuildWheelbarrow(bs, 0.25, 3.10, 2.42, 1.85, 0.86, 0.84, rng)

	// Elevate all placed grove props cleanly onto the top of the plinth (y = plinthH).
	for i, b := range orchAllBuilders(bs) {
		for k := baseIdx[i]; k < len(b.Pos); k++ {
			b.Pos[k].Y += float32(plinthH)
		}
	}
}

// BuildOrchard generates a procedural medieval orchard, apiary, or cider-mill prop aligned flush
// to y = 0 with clean UVs, outward unit normals, tangents, and distinct PBR materials.
func BuildOrchard(opts OrchardOptions) (*scenemodel.Built, OrchardReport, error) {
	norm, err := orchResolveOptions(opts)
	if err != nil {
		return nil, OrchardReport{}, err
	}

	rng := orchNewRNG(norm.seed)
	var bs orchBuilderSet

	switch norm.preset {
	case OrchardTypeFruitTree:
		orchBuildFruitTree(&bs, 0, 0, 0, norm.defDims.Width, norm.defDims.Depth, norm.defDims.Height, true, rng)
	case OrchardTypeBeehiveStand:
		orchBuildBeehiveStand(&bs, 0, 0, 0, norm.defDims.Width, norm.defDims.Depth, norm.defDims.Height, rng)
	case OrchardTypeCiderPress:
		orchBuildCiderPress(&bs, 0, 0, 0, norm.defDims.Width, norm.defDims.Depth, norm.defDims.Height, rng)
	case OrchardTypeHarvestCrates:
		orchBuildHarvestCrates(&bs, 0, 0, 0, norm.defDims.Width, norm.defDims.Depth, norm.defDims.Height, rng)
	case OrchardTypeStoneWell:
		orchBuildStoneWell(&bs, 0, 0, 0, norm.defDims.Width, norm.defDims.Depth, norm.defDims.Height, rng)
	case OrchardTypeWickerBaskets:
		orchBuildWickerBaskets(&bs, 0, 0, 0, norm.defDims.Width, norm.defDims.Depth, norm.defDims.Height, rng)
	case OrchardTypeWheelbarrow:
		orchBuildWheelbarrow(&bs, 0, 0, 0, norm.defDims.Width, norm.defDims.Depth, norm.defDims.Height, rng)
	case OrchardTypeOrchardGrove:
		orchBuildOrchardGrove(&bs, norm.defDims.Width, norm.defDims.Depth, norm.defDims.Height, rng)
	}

	sx := norm.width / norm.defDims.Width
	sy := norm.height / norm.defDims.Height
	sz := norm.depth / norm.defDims.Depth

	minY, _ := orchSetBoundsY(&bs)
	dy := 0.0
	if !math.IsInf(minY, 0) {
		dy = -minY * sy
	}
	for _, b := range orchAllBuilders(&bs) {
		b.ScaleShift(sx, sy, sz, dy)
	}

	pal := norm.palette
	type orchSlot struct {
		name      string
		builder   *orchMeshBuilder
		color     math3d.Vec4
		roughness float32
		metallic  float32
	}

	slots := []orchSlot{
		{name: "rough_bark", builder: &bs.roughBark, color: pal.roughBark, roughness: 0.90, metallic: 0.0},
		{name: "foliage", builder: &bs.foliage, color: pal.foliage, roughness: 0.72, metallic: 0.0},
		{name: "foliage_accent", builder: &bs.foliageAccent, color: pal.foliageAccent, roughness: 0.65, metallic: 0.0},
		{name: "fruit_primary", builder: &bs.fruitPrimary, color: pal.fruitPrimary, roughness: 0.22, metallic: 0.0},
		{name: "fruit_secondary", builder: &bs.fruitSecondary, color: pal.fruitSecondary, roughness: 0.26, metallic: 0.0},
		{name: "oak_timber", builder: &bs.oakTimber, color: pal.oakTimber, roughness: 0.76, metallic: 0.0},
		{name: "shingle_wood", builder: &bs.shingleWood, color: pal.shingleWood, roughness: 0.82, metallic: 0.0},
		{name: "straw_wicker", builder: &bs.strawWicker, color: pal.strawWicker, roughness: 0.88, metallic: 0.0},
		{name: "mossy_stone", builder: &bs.mossyStone, color: pal.mossyStone, roughness: 0.86, metallic: 0.0},
		{name: "wrought_iron", builder: &bs.wroughtIron, color: pal.wroughtIron, roughness: 0.36, metallic: 0.88},
		{name: "terracotta", builder: &bs.terracotta, color: pal.terracotta, roughness: 0.56, metallic: 0.02},
		{name: "rich_soil", builder: &bs.richSoil, color: pal.richSoil, roughness: 0.94, metallic: 0.0},
		{name: "honey_amber", builder: &bs.honeyAmber, color: pal.honeyAmber, roughness: 0.14, metallic: 0.0},
		{name: "well_water", builder: &bs.wellWater, color: pal.wellWater, roughness: 0.12, metallic: 0.05},
	}

	var (
		parts       []scenemodel.Part
		usedMats    []string
		totalVerts  int
		totalTris   int
		hasUVs      = true
		hasTangents = true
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
			return nil, OrchardReport{}, fmt.Errorf("scene: orchard %s %s tangents: %w", norm.preset, sl.name, err)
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

		mat := scenemodel.Material{
			Name:      sl.name,
			BaseColor: sl.color,
			Roughness: sl.roughness,
			Metallic:  sl.metallic,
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
		return nil, OrchardReport{}, fmt.Errorf("scene: orchard %q produced no geometry", norm.preset)
	}

	nodeName := "orchard_" + strings.ReplaceAll(norm.preset, "-", "_")
	layerRoot := scene3d.NewNode("main")
	meshNode := scene3d.NewNode(nodeName)
	if err := layerRoot.AddChild(meshNode); err != nil {
		return nil, OrchardReport{}, err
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

	report := OrchardReport{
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
	}
	return built, report, nil
}

// BuildOrchardSceneDoc builds an NSGo Game v4 SceneDoc showcasing the generated medieval orchard
// GLB asset under warm pastoral sunlight with hero framing.
func BuildOrchardSceneDoc(glbRelPath string, report OrchardReport) *sceneformat.SceneDoc {
	_, pal, err := orchResolveStyle(report.Style)
	if err != nil {
		_, pal, _ = orchResolveStyle(DefaultOrchardStyle)
	}

	cx := 0.5 * (report.Bounds.Min[0] + report.Bounds.Max[0])
	cy := 0.5 * (report.Bounds.Min[1] + report.Bounds.Max[1])
	cz := 0.5 * (report.Bounds.Min[2] + report.Bounds.Max[2])

	spanX := max(0.5, report.Bounds.Max[0]-report.Bounds.Min[0])
	spanY := max(0.5, report.Bounds.Max[1]-report.Bounds.Min[1])
	spanZ := max(0.5, report.Bounds.Max[2]-report.Bounds.Min[2])
	radius := 0.5 * math.Sqrt(spanX*spanX+spanY*spanY+spanZ*spanZ)
	dist := max(2.2, radius*2.65)

	az := 0.48
	el := 0.25
	camX := cx + dist*math.Sin(az)*math.Cos(el)
	camY := max(0.80, cy+dist*math.Sin(el))
	camZ := cz + dist*math.Cos(az)*math.Cos(el)
	camPitch, camYaw := orchLookAtEuler(camX, camY, camZ, cx, cy, cz)

	fov := float32(45)
	near := float32(0.05)
	far := float32(max(140.0, dist*12.0))

	ambInt := pal.ambInt
	iblInt := pal.iblInt
	expVal := pal.exposure
	fogDensity := pal.fogDensity
	fogMaxOp := float32(0.70)

	keyInt := pal.keyInt
	rimInt := pal.rimInt
	pointInt := pal.pointInt

	modelID := "orchard_" + strings.ReplaceAll(report.Type, "-", "_")

	objects := []sceneformat.ObjectDoc{
		{
			ID:   "hero_cam",
			Name: "Hero Camera",
			X:    orchRoundF32(camX),
			Y:    orchRoundF32(camY),
			PosZ: orchRoundF32(camZ),
			RotX: orchRoundF32(camPitch),
			RotY: orchRoundF32(camYaw),
			Camera: &sceneformat.Camera3DDoc{
				FOV:     &fov,
				Near:    &near,
				Far:     &far,
				Current: true,
			},
		},
		{
			ID:   "orchard_sun_key",
			Name: "Pastoral Sun Key Light",
			X:    orchRoundF32(cx - dist*0.55),
			Y:    orchRoundF32(cy + dist*1.05),
			PosZ: orchRoundF32(cz + dist*0.62),
			RotX: -0.70,
			RotY: -0.50,
			Light: &sceneformat.LightDoc{
				Kind:      sceneformat.LightDirectional,
				Color:     pal.keyHex,
				Intensity: &keyInt,
				Shadows:   true,
			},
		},
		{
			ID:   "orchard_rim",
			Name: "Orchard Rim Light",
			X:    orchRoundF32(cx + dist*0.78),
			Y:    orchRoundF32(cy + dist*0.48),
			PosZ: orchRoundF32(cz - dist*0.72),
			RotX: -0.32,
			RotY: 2.36,
			Light: &sceneformat.LightDoc{
				Kind:      sceneformat.LightDirectional,
				Color:     pal.rimHex,
				Intensity: &rimInt,
			},
		},
		{
			ID:   "orchard_fill",
			Name: "Warm Bounce Fill",
			X:    orchRoundF32(cx + spanX*0.20),
			Y:    orchRoundF32(max(1.10, spanY*0.62)),
			PosZ: orchRoundF32(cz + spanZ*0.35),
			Light: &sceneformat.LightDoc{
				Kind:      sceneformat.LightPoint,
				Color:     pal.pointHex,
				Intensity: &pointInt,
				Range:     orchRoundF32(max(6.5, radius*3.4)),
			},
		},
		{
			ID:    modelID,
			Name:  "Orchard " + report.Type,
			Model: glbRelPath,
		},
	}

	return &sceneformat.SceneDoc{
		Version: sceneformat.CurrentVersion,
		Name:    "Medieval Orchard - " + report.Type,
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

// BuildOrchardSceneYAML builds, validates, and encodes the companion NSGo Game v4
// `.scene.yaml` for a generated medieval orchard asset.
func BuildOrchardSceneYAML(glbRelPath string, report OrchardReport) ([]byte, error) {
	doc := BuildOrchardSceneDoc(glbRelPath, report)
	if err := sceneformat.Validate(doc); err != nil {
		return nil, fmt.Errorf("scene: validate orchard scene: %w", err)
	}
	raw, err := sceneformat.Encode(doc)
	if err != nil {
		return nil, fmt.Errorf("scene: encode orchard scene: %w", err)
	}
	return raw, nil
}

func orchLookAtEuler(cx, cy, cz, tx, ty, tz float64) (pitch, yaw float64) {
	dx, dy, dz := tx-cx, ty-cy, tz-cz
	dist := math.Sqrt(dx*dx + dy*dy + dz*dz)
	if dist < 1e-9 {
		return 0, 0
	}
	ux, uy, uz := dx/dist, dy/dist, dz/dist
	pitch = math.Asin(orchClamp(uy, -1, 1))
	yaw = math.Atan2(-ux, -uz)
	return pitch, yaw
}

func orchRoundF32(v float64) float32 {
	r := math.Round(v*10000) / 10000
	if r == 0 {
		return 0
	}
	return float32(r)
}
