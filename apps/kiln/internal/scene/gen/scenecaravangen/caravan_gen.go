package scenecaravangen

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

// Supported procedural Silk-Road desert caravan camp & oasis bazaar prop presets for BuildCaravan.
const (
	CaravanTypeSilkPavilion    = "silk-pavilion"
	CaravanTypeSpiceCart       = "spice-cart"
	CaravanTypeRugLoom         = "rug-loom"
	CaravanTypeOasisWell       = "oasis-well"
	CaravanTypeBrassBrazier    = "brass-brazier"
	CaravanTypeCamelSaddleRack = "camel-saddle-rack"
	CaravanTypeCarpetDivan     = "carpet-divan"
	CaravanTypeCaravanCamp     = "caravan-camp"
)

// Supported material and lighting styles for BuildCaravan.
const (
	CaravanStyleSamarkandCrimson = "samarkand-crimson"
	CaravanStyleSaharaIndigo     = "sahara-indigo"
	CaravanStyleSaffronGold      = "saffron-gold"
	CaravanStyleObsidianNight    = "obsidian-night"
)

// Defaults for procedural Silk-Road caravan asset generation.
const (
	DefaultCaravanType  = CaravanTypeSilkPavilion
	DefaultCaravanStyle = CaravanStyleSamarkandCrimson
	DefaultCaravanSeed  = int64(1)
)

// CaravanTypes returns all 8 supported caravan prop presets in canonical order.
func CaravanTypes() []string {
	return []string{
		CaravanTypeSilkPavilion,
		CaravanTypeSpiceCart,
		CaravanTypeRugLoom,
		CaravanTypeOasisWell,
		CaravanTypeBrassBrazier,
		CaravanTypeCamelSaddleRack,
		CaravanTypeCarpetDivan,
		CaravanTypeCaravanCamp,
	}
}

// CaravanStyles returns all 4 supported caravan styles in canonical order.
func CaravanStyles() []string {
	return []string{
		CaravanStyleSamarkandCrimson,
		CaravanStyleSaharaIndigo,
		CaravanStyleSaffronGold,
		CaravanStyleObsidianNight,
	}
}

// CaravanOptions configures procedural Silk-Road desert caravan prop generation.
// Generated assets rest flush on y = 0 with deterministic geometry, clean UVs,
// outward unit normals, tangents, and multi-material PBR slots.
type CaravanOptions struct {
	Type   string  `json:"type,omitempty"`
	Style  string  `json:"style,omitempty"`
	Width  float64 `json:"width,omitempty"`
	Depth  float64 `json:"depth,omitempty"`
	Height float64 `json:"height,omitempty"`
	Seed   int64   `json:"seed,omitempty"`
}

// CaravanReport summarizes a generated procedural caravan prop asset.
type CaravanReport struct {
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

type crvnDefaults struct {
	Width  float64 `json:"-" yaml:"-" xml:"-"`
	Depth  float64 `json:"-" yaml:"-" xml:"-"`
	Height float64 `json:"-" yaml:"-" xml:"-"`
}

func crvnDefaultDims(preset string) (crvnDefaults, bool) {
	switch preset {
	case CaravanTypeSilkPavilion:
		return crvnDefaults{Width: 4.20, Depth: 3.80, Height: 3.25}, true
	case CaravanTypeSpiceCart:
		return crvnDefaults{Width: 2.45, Depth: 1.55, Height: 2.15}, true
	case CaravanTypeRugLoom:
		return crvnDefaults{Width: 1.90, Depth: 1.15, Height: 2.10}, true
	case CaravanTypeOasisWell:
		return crvnDefaults{Width: 2.10, Depth: 2.10, Height: 2.55}, true
	case CaravanTypeBrassBrazier:
		return crvnDefaults{Width: 1.35, Depth: 1.25, Height: 2.15}, true
	case CaravanTypeCamelSaddleRack:
		return crvnDefaults{Width: 1.45, Depth: 0.92, Height: 1.42}, true
	case CaravanTypeCarpetDivan:
		return crvnDefaults{Width: 2.65, Depth: 2.05, Height: 0.92}, true
	case CaravanTypeCaravanCamp:
		return crvnDefaults{Width: 10.40, Depth: 8.80, Height: 3.45}, true
	default:
		return crvnDefaults{}, false
	}
}

type crvnStyleSpec struct {
	silkRGB       [3]float32
	silkRough     float32
	kilimRGB      [3]float32
	kilimRough    float32
	cedarRGB      [3]float32
	cedarRough    float32
	brassRGB      [3]float32
	brassRough    float32
	burlapRGB     [3]float32
	saffronRGB    [3]float32
	paprikaRGB    [3]float32
	sandstoneRGB  [3]float32
	ironRGB       [3]float32
	waterRGB      [3]float32
	lanternRGB    [3]float32
	lanternGain   float32
	emberRGB      [3]float32
	emberGain     float32
	skyZenith     string
	skyHorizon    string
	skyGround     string
	fogColor      string
	keyHex        string
	fillHex       string
	ambientHex    string
	keyIntensity  float32
	fillIntensity float32
	ambientInt    float32
	iblInt        float32
	fogDensity    float32
}

func crvnResolveStyle(name string) (string, crvnStyleSpec, error) {
	s := strings.ToLower(strings.TrimSpace(name))
	if s == "" {
		s = DefaultCaravanStyle
	}
	switch s {
	case CaravanStyleSamarkandCrimson:
		return s, crvnStyleSpec{
			silkRGB:       [3]float32{0.62, 0.11, 0.15},
			silkRough:     0.68,
			kilimRGB:      [3]float32{0.46, 0.16, 0.12},
			kilimRough:    0.88,
			cedarRGB:      [3]float32{0.58, 0.42, 0.28},
			cedarRough:    0.76,
			brassRGB:      [3]float32{0.89, 0.68, 0.27},
			brassRough:    0.24,
			burlapRGB:     [3]float32{0.64, 0.54, 0.39},
			saffronRGB:    [3]float32{0.92, 0.62, 0.08},
			paprikaRGB:    [3]float32{0.68, 0.17, 0.08},
			sandstoneRGB:  [3]float32{0.77, 0.64, 0.47},
			ironRGB:       [3]float32{0.21, 0.19, 0.18},
			waterRGB:      [3]float32{0.16, 0.58, 0.62},
			lanternRGB:    [3]float32{1.00, 0.78, 0.36},
			lanternGain:   4.8,
			emberRGB:      [3]float32{1.00, 0.34, 0.07},
			emberGain:     5.4,
			skyZenith:     "#2b1d3d",
			skyHorizon:    "#d97f4a",
			skyGround:     "#4a3120",
			fogColor:      "#8a5338",
			keyHex:        "#ffcf8e",
			fillHex:       "#ff8a42",
			ambientHex:    "#6e4633",
			keyIntensity:  2.75,
			fillIntensity: 1.45,
			ambientInt:    0.42,
			iblInt:        0.62,
			fogDensity:    0.0018,
		}, nil
	case CaravanStyleSaharaIndigo:
		return s, crvnStyleSpec{
			silkRGB:       [3]float32{0.12, 0.20, 0.46},
			silkRough:     0.72,
			kilimRGB:      [3]float32{0.18, 0.28, 0.44},
			kilimRough:    0.87,
			cedarRGB:      [3]float32{0.65, 0.52, 0.38},
			cedarRough:    0.80,
			brassRGB:      [3]float32{0.83, 0.66, 0.34},
			brassRough:    0.27,
			burlapRGB:     [3]float32{0.68, 0.59, 0.44},
			saffronRGB:    [3]float32{0.90, 0.66, 0.14},
			paprikaRGB:    [3]float32{0.72, 0.26, 0.12},
			sandstoneRGB:  [3]float32{0.82, 0.71, 0.54},
			ironRGB:       [3]float32{0.19, 0.20, 0.24},
			waterRGB:      [3]float32{0.12, 0.54, 0.68},
			lanternRGB:    [3]float32{1.00, 0.82, 0.48},
			lanternGain:   4.6,
			emberRGB:      [3]float32{1.00, 0.40, 0.10},
			emberGain:     5.1,
			skyZenith:     "#101e42",
			skyHorizon:    "#4a6396",
			skyGround:     "#2b251c",
			fogColor:      "#394c73",
			keyHex:        "#ffe0b2",
			fillHex:       "#6c9eff",
			ambientHex:    "#394d78",
			keyIntensity:  2.45,
			fillIntensity: 1.50,
			ambientInt:    0.38,
			iblInt:        0.58,
			fogDensity:    0.0020,
		}, nil
	case CaravanStyleSaffronGold:
		return s, crvnStyleSpec{
			silkRGB:       [3]float32{0.84, 0.56, 0.12},
			silkRough:     0.66,
			kilimRGB:      [3]float32{0.64, 0.36, 0.11},
			kilimRough:    0.86,
			cedarRGB:      [3]float32{0.52, 0.35, 0.20},
			cedarRough:    0.74,
			brassRGB:      [3]float32{0.94, 0.76, 0.28},
			brassRough:    0.20,
			burlapRGB:     [3]float32{0.62, 0.50, 0.34},
			saffronRGB:    [3]float32{0.96, 0.68, 0.06},
			paprikaRGB:    [3]float32{0.76, 0.22, 0.08},
			sandstoneRGB:  [3]float32{0.84, 0.70, 0.48},
			ironRGB:       [3]float32{0.24, 0.20, 0.17},
			waterRGB:      [3]float32{0.18, 0.64, 0.60},
			lanternRGB:    [3]float32{1.00, 0.86, 0.42},
			lanternGain:   4.4,
			emberRGB:      [3]float32{1.00, 0.44, 0.08},
			emberGain:     4.9,
			skyZenith:     "#2d4b7a",
			skyHorizon:    "#f2b768",
			skyGround:     "#63492c",
			fogColor:      "#bd8b52",
			keyHex:        "#ffe4a8",
			fillHex:       "#ffaf52",
			ambientHex:    "#80623c",
			keyIntensity:  3.05,
			fillIntensity: 1.35,
			ambientInt:    0.48,
			iblInt:        0.68,
			fogDensity:    0.0015,
		}, nil
	case CaravanStyleObsidianNight:
		return s, crvnStyleSpec{
			silkRGB:       [3]float32{0.18, 0.10, 0.22},
			silkRough:     0.74,
			kilimRGB:      [3]float32{0.28, 0.13, 0.24},
			kilimRough:    0.89,
			cedarRGB:      [3]float32{0.34, 0.24, 0.18},
			cedarRough:    0.82,
			brassRGB:      [3]float32{0.86, 0.58, 0.24},
			brassRough:    0.22,
			burlapRGB:     [3]float32{0.46, 0.39, 0.30},
			saffronRGB:    [3]float32{0.88, 0.56, 0.09},
			paprikaRGB:    [3]float32{0.62, 0.14, 0.12},
			sandstoneRGB:  [3]float32{0.52, 0.46, 0.40},
			ironRGB:       [3]float32{0.14, 0.14, 0.16},
			waterRGB:      [3]float32{0.09, 0.36, 0.48},
			lanternRGB:    [3]float32{1.00, 0.68, 0.24},
			lanternGain:   5.6,
			emberRGB:      [3]float32{1.00, 0.28, 0.05},
			emberGain:     6.2,
			skyZenith:     "#060914",
			skyHorizon:    "#182038",
			skyGround:     "#0b0a10",
			fogColor:      "#121626",
			keyHex:        "#9cb8ff",
			fillHex:       "#ff8533",
			ambientHex:    "#222942",
			keyIntensity:  1.85,
			fillIntensity: 1.85,
			ambientInt:    0.28,
			iblInt:        0.42,
			fogDensity:    0.0024,
		}, nil
	default:
		return "", crvnStyleSpec{}, fmt.Errorf("scene: unsupported caravan style %q (want one of: %s)", name, strings.Join(CaravanStyles(), ", "))
	}
}

type crvnResolvedOpts struct {
	preset  string
	style   string
	palette crvnStyleSpec
	width   float64
	depth   float64
	height  float64
	defDims crvnDefaults
	seed    int64
}

func crvnIsPosFinite(v float64) bool {
	return !math.IsNaN(v) && !math.IsInf(v, 0) && v > 0
}

func crvnResolveOptions(opts CaravanOptions) (crvnResolvedOpts, error) {
	preset := strings.ToLower(strings.TrimSpace(opts.Type))
	if preset == "" {
		preset = DefaultCaravanType
	}
	defs, ok := crvnDefaultDims(preset)
	if !ok {
		return crvnResolvedOpts{}, fmt.Errorf("scene: unsupported caravan type %q (want one of: %s)", opts.Type, strings.Join(CaravanTypes(), ", "))
	}

	styleName, pal, err := crvnResolveStyle(opts.Style)
	if err != nil {
		return crvnResolvedOpts{}, err
	}

	w := opts.Width
	if w == 0 {
		w = defs.Width
	} else if !crvnIsPosFinite(w) {
		return crvnResolvedOpts{}, fmt.Errorf("scene: caravan width must be positive, got %v", opts.Width)
	}

	d := opts.Depth
	if d == 0 {
		d = defs.Depth
	} else if !crvnIsPosFinite(d) {
		return crvnResolvedOpts{}, fmt.Errorf("scene: caravan depth must be positive, got %v", opts.Depth)
	}

	h := opts.Height
	if h == 0 {
		h = defs.Height
	} else if !crvnIsPosFinite(h) {
		return crvnResolvedOpts{}, fmt.Errorf("scene: caravan height must be positive, got %v", opts.Height)
	}

	seed := opts.Seed
	if seed == 0 {
		seed = DefaultCaravanSeed
	}

	return crvnResolvedOpts{
		preset:  preset,
		style:   styleName,
		palette: pal,
		width:   w,
		depth:   d,
		height:  h,
		defDims: defs,
		seed:    seed,
	}, nil
}

// crvnRNG is a deterministic xorshift64* PRNG for caravan prop generation.
type crvnRNG struct {
	state uint64
}

func crvnNewRNG(seed int64) *crvnRNG {
	s := uint64(seed) ^ 0x4352564e53494c4b
	if s == 0 {
		s = 0x9e3779b97f4a7c15
	}
	r := &crvnRNG{state: s}
	r.NextU64()
	r.NextU64()
	return r
}

func (r *crvnRNG) NextU64() uint64 {
	x := r.state
	x ^= x >> 12
	x ^= x << 25
	x ^= x >> 27
	r.state = x
	return x * 0x2545f4914f6cdd1d
}

func (r *crvnRNG) Unit() float64 {
	return float64(r.NextU64()>>11) / float64(uint64(1)<<53)
}

func (r *crvnRNG) RangeF(lo, hi float64) float64 {
	return lo + r.Unit()*(hi-lo)
}

// crvnMeshBuilder accumulates geometry for one PBR material slot.
type crvnMeshBuilder struct {
	Pos []math3d.Vec3 `json:"-" yaml:"-" xml:"-"`
	Nrm []math3d.Vec3 `json:"-" yaml:"-" xml:"-"`
	Uv  []math3d.Vec2 `json:"-" yaml:"-" xml:"-"`
	Idx []uint32      `json:"-" yaml:"-" xml:"-"`
}

type crvnBuilderSet struct {
	silk      crvnMeshBuilder
	kilim     crvnMeshBuilder
	cedar     crvnMeshBuilder
	brass     crvnMeshBuilder
	burlap    crvnMeshBuilder
	saffron   crvnMeshBuilder
	paprika   crvnMeshBuilder
	sandstone crvnMeshBuilder
	iron      crvnMeshBuilder
	water     crvnMeshBuilder
	lantern   crvnMeshBuilder
	ember     crvnMeshBuilder
}

func (bs *crvnBuilderSet) AllBuilders() []*crvnMeshBuilder {
	return []*crvnMeshBuilder{
		&bs.silk,
		&bs.kilim,
		&bs.cedar,
		&bs.brass,
		&bs.burlap,
		&bs.saffron,
		&bs.paprika,
		&bs.sandstone,
		&bs.iron,
		&bs.water,
		&bs.lantern,
		&bs.ember,
	}
}

func crvnClamp(v, lo, hi float64) float64 {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

func crvnVecAdd(a, b [3]float64) [3]float64 {
	return [3]float64{a[0] + b[0], a[1] + b[1], a[2] + b[2]}
}

func crvnVecSub(a, b [3]float64) [3]float64 {
	return [3]float64{a[0] - b[0], a[1] - b[1], a[2] - b[2]}
}

func crvnVecScale(a [3]float64, s float64) [3]float64 {
	return [3]float64{a[0] * s, a[1] * s, a[2] * s}
}

func crvnVecDot(a, b [3]float64) float64 {
	return a[0]*b[0] + a[1]*b[1] + a[2]*b[2]
}

func crvnVecCross(a, b [3]float64) [3]float64 {
	return [3]float64{
		a[1]*b[2] - a[2]*b[1],
		a[2]*b[0] - a[0]*b[2],
		a[0]*b[1] - a[1]*b[0],
	}
}

func crvnVecLen(a [3]float64) float64 {
	return math.Sqrt(a[0]*a[0] + a[1]*a[1] + a[2]*a[2])
}

func crvnVecNorm(a [3]float64) [3]float64 {
	l := crvnVecLen(a)
	if l < 1e-12 {
		return [3]float64{0, 1, 0}
	}
	return [3]float64{a[0] / l, a[1] / l, a[2] / l}
}

func crvnToVec3(v [3]float64) math3d.Vec3 {
	return math3d.Vec3{X: float32(v[0]), Y: float32(v[1]), Z: float32(v[2])}
}

func crvnRotEuler(p [3]float64, rx, ry, rz float64) [3]float64 {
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

func crvnPlanarUV(p, n [3]float64, scale float64) math3d.Vec2 {
	ax, ay, az := math.Abs(n[0]), math.Abs(n[1]), math.Abs(n[2])
	if ay >= ax && ay >= az {
		return math3d.Vec2{X: float32(p[0] * scale), Y: float32(p[2] * scale)}
	}
	if ax >= az {
		return math3d.Vec2{X: float32(p[2] * scale), Y: float32(p[1] * scale)}
	}
	return math3d.Vec2{X: float32(p[0] * scale), Y: float32(p[1] * scale)}
}

func (b *crvnMeshBuilder) AddTri(a, c, d [3]float64, uvScale float64) {
	ab := crvnVecSub(c, a)
	ac := crvnVecSub(d, a)
	cr := crvnVecCross(ab, ac)
	if crvnVecLen(cr) < 1e-12 {
		return
	}
	n := crvnVecNorm(cr)
	base := uint32(len(b.Pos))
	nv := crvnToVec3(n)
	b.Pos = append(b.Pos, crvnToVec3(a), crvnToVec3(c), crvnToVec3(d))
	b.Nrm = append(b.Nrm, nv, nv, nv)
	b.Uv = append(b.Uv,
		crvnPlanarUV(a, n, uvScale),
		crvnPlanarUV(c, n, uvScale),
		crvnPlanarUV(d, n, uvScale),
	)
	b.Idx = append(b.Idx, base, base+1, base+2)
}

func (b *crvnMeshBuilder) AddQuad(a, c, d, e [3]float64, uvScale float64) {
	ab := crvnVecSub(c, a)
	ad := crvnVecSub(e, a)
	cr := crvnVecCross(ab, ad)
	if crvnVecLen(cr) < 1e-12 {
		cr = crvnVecCross(crvnVecSub(d, c), crvnVecSub(e, c))
		if crvnVecLen(cr) < 1e-12 {
			return
		}
	}
	n := crvnVecNorm(cr)
	base := uint32(len(b.Pos))
	nv := crvnToVec3(n)
	b.Pos = append(b.Pos, crvnToVec3(a), crvnToVec3(c), crvnToVec3(d), crvnToVec3(e))
	b.Nrm = append(b.Nrm, nv, nv, nv, nv)
	b.Uv = append(b.Uv,
		crvnPlanarUV(a, n, uvScale),
		crvnPlanarUV(c, n, uvScale),
		crvnPlanarUV(d, n, uvScale),
		crvnPlanarUV(e, n, uvScale),
	)
	b.Idx = append(b.Idx, base, base+1, base+2, base, base+2, base+3)
}

// addSheetTri adds a triangle of cloth that is seen from both sides.
func (b *crvnMeshBuilder) addSheetTri(a, c, d [3]float64, uvScale float64) {
	b.AddTri(a, c, d, uvScale)
	b.AddTri(d, c, a, uvScale)
}

// addSheetQuad adds a quad of cloth that is seen from both sides.
func (b *crvnMeshBuilder) addSheetQuad(a, c, d, e [3]float64, uvScale float64) {
	b.AddQuad(a, c, d, e, uvScale)
	b.AddQuad(a, e, d, c, uvScale)
}

func (b *crvnMeshBuilder) AddBox(x0, y0, z0, x1, y1, z1 float64) {
	if x1 < x0 {
		x0, x1 = x1, x0
	}
	if y1 < y0 {
		y0, y1 = y1, y0
	}
	if z1 < z0 {
		z0, z1 = z1, z0
	}
	if x1-x0 < 1e-6 || y1-y0 < 1e-6 || z1-z0 < 1e-6 {
		return
	}
	p000 := [3]float64{x0, y0, z0}
	p100 := [3]float64{x1, y0, z0}
	p110 := [3]float64{x1, y1, z0}
	p010 := [3]float64{x0, y1, z0}
	p001 := [3]float64{x0, y0, z1}
	p101 := [3]float64{x1, y0, z1}
	p111 := [3]float64{x1, y1, z1}
	p011 := [3]float64{x0, y1, z1}

	b.AddQuad(p001, p101, p111, p011, 1.0)
	b.AddQuad(p100, p000, p010, p110, 1.0)
	b.AddQuad(p101, p100, p110, p111, 1.0)
	b.AddQuad(p000, p001, p011, p010, 1.0)
	b.AddQuad(p011, p111, p110, p010, 1.0)
	b.AddQuad(p000, p100, p101, p001, 1.0)
}

func (b *crvnMeshBuilder) AddOrientedBox(center, size [3]float64, rx, ry, rz float64) {
	hx, hy, hz := size[0]*0.5, size[1]*0.5, size[2]*0.5
	if hx < 1e-6 || hy < 1e-6 || hz < 1e-6 {
		return
	}
	pt := func(lx, ly, lz float64) [3]float64 {
		return crvnVecAdd(center, crvnRotEuler([3]float64{lx, ly, lz}, rx, ry, rz))
	}
	p000 := pt(-hx, -hy, -hz)
	p100 := pt(hx, -hy, -hz)
	p110 := pt(hx, hy, -hz)
	p010 := pt(-hx, hy, -hz)
	p001 := pt(-hx, -hy, hz)
	p101 := pt(hx, -hy, hz)
	p111 := pt(hx, hy, hz)
	p011 := pt(-hx, hy, hz)

	b.AddQuad(p001, p101, p111, p011, 1.0)
	b.AddQuad(p100, p000, p010, p110, 1.0)
	b.AddQuad(p101, p100, p110, p111, 1.0)
	b.AddQuad(p000, p001, p011, p010, 1.0)
	b.AddQuad(p011, p111, p110, p010, 1.0)
	b.AddQuad(p000, p100, p101, p001, 1.0)
}

func (b *crvnMeshBuilder) AddCylinder(cx, y0, cz, rBot, rTop, h float64, segs int, capBot, capTop bool) {
	if segs < 4 || h < 1e-6 || (rBot < 1e-6 && rTop < 1e-6) {
		return
	}
	y1 := y0 + h
	dr := rBot - rTop
	slopeLen := math.Sqrt(h*h + dr*dr)
	ny := dr / slopeLen
	nr := h / slopeLen

	for i := range segs {
		a0 := 2.0 * math.Pi * float64(i) / float64(segs)
		a1 := 2.0 * math.Pi * float64(i+1) / float64(segs)
		c0, s0 := math.Cos(a0), math.Sin(a0)
		c1, s1 := math.Cos(a1), math.Sin(a1)

		p00 := [3]float64{cx + rBot*c0, y0, cz + rBot*s0}
		p10 := [3]float64{cx + rBot*c1, y0, cz + rBot*s1}
		p11 := [3]float64{cx + rTop*c1, y1, cz + rTop*s1}
		p01 := [3]float64{cx + rTop*c0, y1, cz + rTop*s0}

		n0 := crvnVecNorm([3]float64{c0 * nr, ny, s0 * nr})
		n1 := crvnVecNorm([3]float64{c1 * nr, ny, s1 * nr})
		u0 := float32(float64(i) / float64(segs))
		u1 := float32(float64(i+1) / float64(segs))

		if rBot > 1e-6 && rTop > 1e-6 {
			base := uint32(len(b.Pos))
			b.Pos = append(b.Pos, crvnToVec3(p00), crvnToVec3(p01), crvnToVec3(p11), crvnToVec3(p10))
			b.Nrm = append(b.Nrm, crvnToVec3(n0), crvnToVec3(n0), crvnToVec3(n1), crvnToVec3(n1))
			b.Uv = append(b.Uv,
				math3d.Vec2{X: u0, Y: 0},
				math3d.Vec2{X: u0, Y: float32(h)},
				math3d.Vec2{X: u1, Y: float32(h)},
				math3d.Vec2{X: u1, Y: 0},
			)
			b.Idx = append(b.Idx, base, base+1, base+2, base, base+2, base+3)
		} else if rBot > 1e-6 {
			b.AddTri(p00, p01, p10, 1.0)
		} else if rTop > 1e-6 {
			b.AddTri(p00, p01, p11, 1.0)
		}
	}

	if capBot && rBot > 1e-6 {
		center := [3]float64{cx, y0, cz}
		for i := range segs {
			a0 := 2.0 * math.Pi * float64(i) / float64(segs)
			a1 := 2.0 * math.Pi * float64(i+1) / float64(segs)
			p0 := [3]float64{cx + rBot*math.Cos(a0), y0, cz + rBot*math.Sin(a0)}
			p1 := [3]float64{cx + rBot*math.Cos(a1), y0, cz + rBot*math.Sin(a1)}
			b.AddTri(center, p0, p1, 1.0)
		}
	}
	if capTop && rTop > 1e-6 {
		center := [3]float64{cx, y1, cz}
		for i := range segs {
			a0 := 2.0 * math.Pi * float64(i) / float64(segs)
			a1 := 2.0 * math.Pi * float64(i+1) / float64(segs)
			p0 := [3]float64{cx + rTop*math.Cos(a0), y1, cz + rTop*math.Sin(a0)}
			p1 := [3]float64{cx + rTop*math.Cos(a1), y1, cz + rTop*math.Sin(a1)}
			b.AddTri(center, p1, p0, 1.0)
		}
	}
}

func (b *crvnMeshBuilder) AddCylinderBetween(a, c [3]float64, rA, rC float64, segs int, capA, capC bool) {
	dir := crvnVecSub(c, a)
	length := crvnVecLen(dir)
	if segs < 4 || length < 1e-6 || (rA < 1e-6 && rC < 1e-6) {
		return
	}
	axis := crvnVecScale(dir, 1.0/length)
	ref := [3]float64{0, 1, 0}
	if math.Abs(crvnVecDot(axis, ref)) > 0.96 {
		ref = [3]float64{1, 0, 0}
	}
	uAxis := crvnVecNorm(crvnVecCross(ref, axis))
	vAxis := crvnVecNorm(crvnVecCross(axis, uAxis))

	dr := rA - rC
	slopeLen := math.Sqrt(length*length + dr*dr)
	na := dr / slopeLen
	nr := length / slopeLen

	ringPt := func(center [3]float64, r, ang float64) [3]float64 {
		ca, sa := math.Cos(ang), math.Sin(ang)
		return crvnVecAdd(center, crvnVecAdd(crvnVecScale(uAxis, r*ca), crvnVecScale(vAxis, r*sa)))
	}
	ringNrm := func(ang float64) [3]float64 {
		ca, sa := math.Cos(ang), math.Sin(ang)
		radial := crvnVecAdd(crvnVecScale(uAxis, ca), crvnVecScale(vAxis, sa))
		return crvnVecNorm(crvnVecAdd(crvnVecScale(radial, nr), crvnVecScale(axis, na)))
	}

	for i := range segs {
		a0 := 2.0 * math.Pi * float64(i) / float64(segs)
		a1 := 2.0 * math.Pi * float64(i+1) / float64(segs)
		p00 := ringPt(a, rA, a0)
		p10 := ringPt(a, rA, a1)
		p11 := ringPt(c, rC, a1)
		p01 := ringPt(c, rC, a0)
		n0 := ringNrm(a0)
		n1 := ringNrm(a1)
		u0 := float32(float64(i) / float64(segs))
		u1 := float32(float64(i+1) / float64(segs))

		if rA > 1e-6 && rC > 1e-6 {
			base := uint32(len(b.Pos))
			b.Pos = append(b.Pos, crvnToVec3(p00), crvnToVec3(p10), crvnToVec3(p11), crvnToVec3(p01))
			b.Nrm = append(b.Nrm, crvnToVec3(n0), crvnToVec3(n1), crvnToVec3(n1), crvnToVec3(n0))
			b.Uv = append(b.Uv,
				math3d.Vec2{X: u0, Y: 0},
				math3d.Vec2{X: u1, Y: 0},
				math3d.Vec2{X: u1, Y: float32(length)},
				math3d.Vec2{X: u0, Y: float32(length)},
			)
			b.Idx = append(b.Idx, base, base+1, base+2, base, base+2, base+3)
		} else if rA > 1e-6 {
			b.AddTri(p00, p10, p01, 1.0)
		} else if rC > 1e-6 {
			b.AddTri(p00, p11, p01, 1.0)
		}
	}

	if capA && rA > 1e-6 {
		for i := range segs {
			a0 := 2.0 * math.Pi * float64(i) / float64(segs)
			a1 := 2.0 * math.Pi * float64(i+1) / float64(segs)
			b.AddTri(a, ringPt(a, rA, a1), ringPt(a, rA, a0), 1.0)
		}
	}
	if capC && rC > 1e-6 {
		for i := range segs {
			a0 := 2.0 * math.Pi * float64(i) / float64(segs)
			a1 := 2.0 * math.Pi * float64(i+1) / float64(segs)
			b.AddTri(c, ringPt(c, rC, a0), ringPt(c, rC, a1), 1.0)
		}
	}
}

func (b *crvnMeshBuilder) AddSphere(center [3]float64, rx, ry, rz float64, stacks, slices int) {
	if stacks < 3 || slices < 4 || rx < 1e-6 || ry < 1e-6 || rz < 1e-6 {
		return
	}
	for i := range stacks {
		phi0 := -math.Pi*0.5 + math.Pi*float64(i)/float64(stacks)
		phi1 := -math.Pi*0.5 + math.Pi*float64(i+1)/float64(stacks)
		cp0, sp0 := math.Cos(phi0), math.Sin(phi0)
		cp1, sp1 := math.Cos(phi1), math.Sin(phi1)
		for j := range slices {
			th0 := 2.0 * math.Pi * float64(j) / float64(slices)
			th1 := 2.0 * math.Pi * float64(j+1) / float64(slices)
			ct0, st0 := math.Cos(th0), math.Sin(th0)
			ct1, st1 := math.Cos(th1), math.Sin(th1)

			pt := func(cp, sp, ct, st float64) ([3]float64, [3]float64) {
				p := [3]float64{center[0] + rx*cp*ct, center[1] + ry*sp, center[2] + rz*cp*st}
				n := crvnVecNorm([3]float64{cp * ct / rx, sp / ry, cp * st / rz})
				return p, n
			}
			p00, n00 := pt(cp0, sp0, ct0, st0)
			p10, n10 := pt(cp0, sp0, ct1, st1)
			p11, n11 := pt(cp1, sp1, ct1, st1)
			p01, n01 := pt(cp1, sp1, ct0, st0)

			u0 := float32(float64(j) / float64(slices))
			u1 := float32(float64(j+1) / float64(slices))
			v0 := float32(float64(i) / float64(stacks))
			v1 := float32(float64(i+1) / float64(stacks))

			base := uint32(len(b.Pos))
			b.Pos = append(b.Pos, crvnToVec3(p00), crvnToVec3(p01), crvnToVec3(p11), crvnToVec3(p10))
			b.Nrm = append(b.Nrm, crvnToVec3(n00), crvnToVec3(n01), crvnToVec3(n11), crvnToVec3(n10))
			b.Uv = append(b.Uv,
				math3d.Vec2{X: u0, Y: v0},
				math3d.Vec2{X: u0, Y: v1},
				math3d.Vec2{X: u1, Y: v1},
				math3d.Vec2{X: u1, Y: v0},
			)
			b.Idx = append(b.Idx, base, base+1, base+2, base, base+2, base+3)
		}
	}
}

func (b *crvnMeshBuilder) AddTorus(center [3]float64, majorR, minorR float64, majSegs, minSegs int, rx, ry, rz float64) {
	if majSegs < 6 || minSegs < 4 || majorR < 1e-6 || minorR < 1e-6 {
		return
	}
	pt := func(u, v float64) ([3]float64, [3]float64) {
		cu, su := math.Cos(u), math.Sin(u)
		cv, sv := math.Cos(v), math.Sin(v)
		r := majorR + minorR*cv
		lp := [3]float64{r * cu, minorR * sv, r * su}
		ln := [3]float64{cv * cu, sv, cv * su}
		wp := crvnVecAdd(center, crvnRotEuler(lp, rx, ry, rz))
		wn := crvnVecNorm(crvnRotEuler(ln, rx, ry, rz))
		return wp, wn
	}
	for i := range majSegs {
		u0 := 2.0 * math.Pi * float64(i) / float64(majSegs)
		u1 := 2.0 * math.Pi * float64(i+1) / float64(majSegs)
		for j := range minSegs {
			v0 := 2.0 * math.Pi * float64(j) / float64(minSegs)
			v1 := 2.0 * math.Pi * float64(j+1) / float64(minSegs)
			p00, n00 := pt(u0, v0)
			p10, n10 := pt(u1, v0)
			p11, n11 := pt(u1, v1)
			p01, n01 := pt(u0, v1)

			base := uint32(len(b.Pos))
			b.Pos = append(b.Pos, crvnToVec3(p00), crvnToVec3(p01), crvnToVec3(p11), crvnToVec3(p10))
			b.Nrm = append(b.Nrm, crvnToVec3(n00), crvnToVec3(n01), crvnToVec3(n11), crvnToVec3(n10))
			b.Uv = append(b.Uv,
				math3d.Vec2{X: float32(i) / float32(majSegs), Y: float32(j) / float32(minSegs)},
				math3d.Vec2{X: float32(i) / float32(majSegs), Y: float32(j+1) / float32(minSegs)},
				math3d.Vec2{X: float32(i+1) / float32(majSegs), Y: float32(j+1) / float32(minSegs)},
				math3d.Vec2{X: float32(i+1) / float32(majSegs), Y: float32(j) / float32(minSegs)},
			)
			b.Idx = append(b.Idx, base, base+1, base+2, base, base+2, base+3)
		}
	}
}

func (b *crvnMeshBuilder) AddLathe(cx, y0, cz float64, profile [][2]float64, segs int, capBot, capTop bool) {
	if len(profile) < 2 || segs < 4 {
		return
	}
	for k := 0; k < len(profile)-1; k++ {
		r0, h0 := profile[k][0], profile[k][1]
		r1, h1 := profile[k+1][0], profile[k+1][1]
		dh := h1 - h0
		dr := r0 - r1
		slopeLen := math.Sqrt(dh*dh + dr*dr)
		if slopeLen < 1e-7 {
			continue
		}
		ny := dr / slopeLen
		nr := dh / slopeLen
		for i := range segs {
			a0 := 2.0 * math.Pi * float64(i) / float64(segs)
			a1 := 2.0 * math.Pi * float64(i+1) / float64(segs)
			c0, s0 := math.Cos(a0), math.Sin(a0)
			c1, s1 := math.Cos(a1), math.Sin(a1)

			p00 := [3]float64{cx + r0*c0, y0 + h0, cz + r0*s0}
			p10 := [3]float64{cx + r0*c1, y0 + h0, cz + r0*s1}
			p11 := [3]float64{cx + r1*c1, y0 + h1, cz + r1*s1}
			p01 := [3]float64{cx + r1*c0, y0 + h1, cz + r1*s0}

			n0 := crvnVecNorm([3]float64{c0 * nr, ny, s0 * nr})
			n1 := crvnVecNorm([3]float64{c1 * nr, ny, s1 * nr})
			u0 := float32(float64(i) / float64(segs))
			u1 := float32(float64(i+1) / float64(segs))
			v0 := float32(h0)
			v1 := float32(h1)

			if r0 > 1e-6 && r1 > 1e-6 {
				base := uint32(len(b.Pos))
				b.Pos = append(b.Pos, crvnToVec3(p00), crvnToVec3(p01), crvnToVec3(p11), crvnToVec3(p10))
				b.Nrm = append(b.Nrm, crvnToVec3(n0), crvnToVec3(n0), crvnToVec3(n1), crvnToVec3(n1))
				b.Uv = append(b.Uv,
					math3d.Vec2{X: u0, Y: v0},
					math3d.Vec2{X: u0, Y: v1},
					math3d.Vec2{X: u1, Y: v1},
					math3d.Vec2{X: u1, Y: v0},
				)
				b.Idx = append(b.Idx, base, base+1, base+2, base, base+2, base+3)
			} else if r0 > 1e-6 {
				b.AddTri(p00, p01, p10, 1.0)
			} else if r1 > 1e-6 {
				b.AddTri(p00, p01, p11, 1.0)
			}
		}
	}
	first := profile[0]
	if capBot && first[0] > 1e-6 {
		r0, h0 := first[0], first[1]
		center := [3]float64{cx, y0 + h0, cz}
		for i := range segs {
			a0 := 2.0 * math.Pi * float64(i) / float64(segs)
			a1 := 2.0 * math.Pi * float64(i+1) / float64(segs)
			p0 := [3]float64{cx + r0*math.Cos(a0), y0 + h0, cz + r0*math.Sin(a0)}
			p1 := [3]float64{cx + r0*math.Cos(a1), y0 + h0, cz + r0*math.Sin(a1)}
			b.AddTri(center, p0, p1, 1.0)
		}
	}
	last := profile[len(profile)-1]
	if capTop && last[0] > 1e-6 {
		r1, h1 := last[0], last[1]
		center := [3]float64{cx, y0 + h1, cz}
		for i := range segs {
			a0 := 2.0 * math.Pi * float64(i) / float64(segs)
			a1 := 2.0 * math.Pi * float64(i+1) / float64(segs)
			p0 := [3]float64{cx + r1*math.Cos(a0), y0 + h1, cz + r1*math.Sin(a0)}
			p1 := [3]float64{cx + r1*math.Cos(a1), y0 + h1, cz + r1*math.Sin(a1)}
			b.AddTri(center, p1, p0, 1.0)
		}
	}
}

func (b *crvnMeshBuilder) ScaleShift(sx, sy, sz, dy float64) {
	invSX := 1.0 / max(1e-9, sx)
	invSY := 1.0 / max(1e-9, sy)
	invSZ := 1.0 / max(1e-9, sz)
	for i := range b.Pos {
		p := b.Pos[i]
		b.Pos[i] = math3d.Vec3{
			X: float32(float64(p.X) * sx),
			Y: float32(float64(p.Y)*sy + dy),
			Z: float32(float64(p.Z) * sz),
		}
		n := b.Nrm[i]
		nn := crvnVecNorm([3]float64{
			float64(n.X) * invSX,
			float64(n.Y) * invSY,
			float64(n.Z) * invSZ,
		})
		b.Nrm[i] = crvnToVec3(nn)
	}
}

func crvnSetBoundsY(bs *crvnBuilderSet) (float64, float64) {
	minY := math.Inf(1)
	maxY := math.Inf(-1)
	for _, b := range bs.AllBuilders() {
		for _, p := range b.Pos {
			if float64(p.Y) < minY {
				minY = float64(p.Y)
			}
			if float64(p.Y) > maxY {
				maxY = float64(p.Y)
			}
		}
	}
	return minY, maxY
}

func crvnAppendBuilder(dst, src *crvnMeshBuilder, offset [3]float64, rx, ry, rz, scale float64) {
	if len(src.Pos) == 0 || len(src.Idx) == 0 {
		return
	}
	base := uint32(len(dst.Pos))
	for i := range src.Pos {
		p := [3]float64{float64(src.Pos[i].X) * scale, float64(src.Pos[i].Y) * scale, float64(src.Pos[i].Z) * scale}
		rp := crvnVecAdd(offset, crvnRotEuler(p, rx, ry, rz))
		n := [3]float64{float64(src.Nrm[i].X), float64(src.Nrm[i].Y), float64(src.Nrm[i].Z)}
		rn := crvnVecNorm(crvnRotEuler(n, rx, ry, rz))
		dst.Pos = append(dst.Pos, crvnToVec3(rp))
		dst.Nrm = append(dst.Nrm, crvnToVec3(rn))
		dst.Uv = append(dst.Uv, src.Uv[i])
	}
	for _, ix := range src.Idx {
		dst.Idx = append(dst.Idx, base+ix)
	}
}

func crvnAppendSet(dst, src *crvnBuilderSet, offset [3]float64, rx, ry, rz, scale float64) {
	dAll := dst.AllBuilders()
	sAll := src.AllBuilders()
	for i := range dAll {
		crvnAppendBuilder(dAll[i], sAll[i], offset, rx, ry, rz, scale)
	}
}

// -----------------------------------------------------------------------------
// Reusable Silk-Road sub-props (brass lantern, spice sack, teapot, amphora,
// kilim rug, floor cushion, brass finial)
// -----------------------------------------------------------------------------

func crvnAddBrassFinial(bs *crvnBuilderSet, cx, y0, cz, scale float64) {
	bs.brass.AddLathe(cx, y0, cz, [][2]float64{
		{0.036 * scale, 0.00},
		{0.044 * scale, 0.025 * scale},
		{0.022 * scale, 0.055 * scale},
		{0.056 * scale, 0.110 * scale},
		{0.052 * scale, 0.145 * scale},
		{0.018 * scale, 0.195 * scale},
		{0.028 * scale, 0.225 * scale},
		{0.004 * scale, 0.290 * scale},
	}, 12, true, true)
}

func crvnAddBrassLantern(bs *crvnBuilderSet, cx, yBot, cz, scale float64, hanging bool) {
	// Pierced hexagonal Moroccan/Silk-Road brass lantern with glowing warm core.
	rBase := 0.078 * scale
	hBody := 0.20 * scale
	// Base foot & dish.
	bs.brass.AddLathe(cx, yBot, cz, [][2]float64{
		{rBase * 0.78, 0.00},
		{rBase * 1.05, 0.022 * scale},
		{rBase * 0.96, 0.042 * scale},
	}, 8, true, true)
	// Warm glowing glass/oil core.
	bs.lantern.AddCylinder(cx, yBot+0.040*scale, cz, rBase*0.66, rBase*0.72, hBody, 8, true, true)
	// Six corner brass ribs framing the glowing core.
	for i := range 6 {
		ang := 2.0 * math.Pi * float64(i) / 6.0
		rx := cx + rBase*0.84*math.Cos(ang)
		rz := cz + rBase*0.84*math.Sin(ang)
		bs.brass.AddCylinderBetween(
			[3]float64{rx, yBot + 0.038*scale, rz},
			[3]float64{cx + rBase*0.90*math.Cos(ang), yBot + 0.040*scale + hBody, cz + rBase*0.90*math.Sin(ang)},
			0.008*scale, 0.008*scale, 5, true, true,
		)
	}
	// Dome cap + spire.
	capY := yBot + 0.040*scale + hBody
	bs.brass.AddLathe(cx, capY, cz, [][2]float64{
		{rBase * 1.08, 0.00},
		{rBase * 0.94, 0.035 * scale},
		{rBase * 0.56, 0.088 * scale},
		{rBase * 0.24, 0.125 * scale},
		{rBase * 0.08, 0.160 * scale},
	}, 8, true, true)
	if hanging {
		bs.brass.AddTorus([3]float64{cx, capY + 0.175*scale, cz}, 0.026*scale, 0.006*scale, 10, 5, math.Pi*0.5, 0, 0)
	}
}

func crvnAddSpiceSack(bs *crvnBuilderSet, cx, y0, cz, scale float64, saffron bool, rng *crvnRNG) {
	r := rng.RangeF(0.16, 0.20) * scale
	h := rng.RangeF(0.32, 0.42) * scale
	// Plump burlap sack with rolled-down collar.
	bs.burlap.AddLathe(cx, y0, cz, [][2]float64{
		{r * 0.84, 0.00},
		{r * 1.06, h * 0.28},
		{r * 1.02, h * 0.64},
		{r * 0.88, h * 0.88},
		{r * 0.98, h * 0.95},
		{r * 0.86, h},
		// Inside of the collar, down to below the foot of the spice mound.
		{r * 0.83, h * 0.84},
		{0, h * 0.84},
	}, 12, true, false)
	// Twine tie belt.
	bs.cedar.AddTorus([3]float64{cx, y0 + h*0.80, cz}, r*0.92, 0.012*scale, 12, 5, 0, 0, 0)
	// Conical overflowing spice mound.
	spiceBuilder := &bs.paprika
	if saffron {
		spiceBuilder = &bs.saffron
	}
	spiceBuilder.AddLathe(cx, y0+h*0.86, cz, [][2]float64{
		{r * 0.82, 0.00},
		{r * 0.64, 0.06 * scale},
		{r * 0.34, 0.115 * scale},
		{0.01 * scale, 0.145 * scale},
	}, 10, false, true)
}

func crvnAddBrassTeapot(bs *crvnBuilderSet, cx, y0, cz, scale, yaw float64) {
	var tmp crvnBuilderSet
	// Ornate long-spouted Silk-Road brass teapot.
	tmp.brass.AddLathe(0, 0, 0, [][2]float64{
		{0.055 * scale, 0.00},
		{0.044 * scale, 0.018 * scale},
		{0.095 * scale, 0.088 * scale},
		{0.092 * scale, 0.142 * scale},
		{0.046 * scale, 0.188 * scale},
		{0.054 * scale, 0.205 * scale},
		{0.036 * scale, 0.236 * scale},
		{0.008 * scale, 0.268 * scale},
	}, 12, true, true)
	// Curved spout (+X).
	tmp.brass.AddCylinderBetween(
		[3]float64{0.075 * scale, 0.095 * scale, 0},
		[3]float64{0.155 * scale, 0.175 * scale, 0},
		0.018*scale, 0.011*scale, 8, true, true,
	)
	tmp.brass.AddCylinderBetween(
		[3]float64{0.155 * scale, 0.175 * scale, 0},
		[3]float64{0.182 * scale, 0.228 * scale, 0},
		0.011*scale, 0.008*scale, 8, true, true,
	)
	// Arched handle (-X).
	tmp.brass.AddCylinderBetween(
		[3]float64{-0.072 * scale, 0.168 * scale, 0},
		[3]float64{-0.140 * scale, 0.150 * scale, 0},
		0.010*scale, 0.010*scale, 6, true, true,
	)
	tmp.brass.AddCylinderBetween(
		[3]float64{-0.140 * scale, 0.150 * scale, 0},
		[3]float64{-0.132 * scale, 0.082 * scale, 0},
		0.010*scale, 0.010*scale, 6, true, true,
	)
	tmp.brass.AddCylinderBetween(
		[3]float64{-0.132 * scale, 0.082 * scale, 0},
		[3]float64{-0.078 * scale, 0.072 * scale, 0},
		0.010*scale, 0.010*scale, 6, true, true,
	)
	crvnAppendSet(bs, &tmp, [3]float64{cx, y0, cz}, 0, yaw, 0, 1.0)
}

func crvnAddAmphora(bs *crvnBuilderSet, cx, y0, cz, scale float64) {
	bs.sandstone.AddLathe(cx, y0, cz, [][2]float64{
		{0.068 * scale, 0.00},
		{0.138 * scale, 0.13 * scale},
		{0.148 * scale, 0.25 * scale},
		{0.095 * scale, 0.36 * scale},
		{0.056 * scale, 0.44 * scale},
		{0.072 * scale, 0.49 * scale},
		{0.060 * scale, 0.50 * scale},
	}, 12, true, true)
	// Twin curved ear handles.
	for _, s := range []float64{-1, 1} {
		bs.sandstone.AddCylinderBetween(
			[3]float64{cx + s*0.062*scale, y0 + 0.45*scale, cz},
			[3]float64{cx + s*0.132*scale, y0 + 0.38*scale, cz},
			0.012*scale, 0.012*scale, 6, true, true,
		)
		bs.sandstone.AddCylinderBetween(
			[3]float64{cx + s*0.132*scale, y0 + 0.38*scale, cz},
			[3]float64{cx + s*0.125*scale, y0 + 0.27*scale, cz},
			0.012*scale, 0.012*scale, 6, true, true,
		)
	}
	// Decorative brass neck collar.
	bs.brass.AddTorus([3]float64{cx, y0 + 0.41*scale, cz}, 0.066*scale, 0.009*scale, 12, 5, 0, 0, 0)
}

func crvnAddKilimRug(bs *crvnBuilderSet, cx, y0, cz, w, d, yaw float64) {
	var tmp crvnBuilderSet
	hw, hd := w*0.5, d*0.5
	// Base woven rug slab.
	tmp.kilim.AddBox(-hw, 0, -hd, hw, 0.018, hd)
	// Contrasting geometric border bands.
	bw := min(0.14, w*0.12)
	tmp.saffron.AddBox(-hw+bw, 0.018, -hd+bw, hw-bw, 0.023, -hd+bw*1.65)
	tmp.saffron.AddBox(-hw+bw, 0.018, hd-bw*1.65, hw-bw, 0.023, hd-bw)
	tmp.paprika.AddBox(-hw+bw*1.8, 0.018, -hd+bw*1.9, hw-bw*1.8, 0.022, hd-bw*1.9)
	// Central diamond medallion.
	med := min(hw, hd) * 0.36
	tmp.saffron.AddOrientedBox([3]float64{0, 0.023, 0}, [3]float64{med, 0.006, med}, 0, math.Pi*0.25, 0)
	// Fringe tassels along both short ends.
	fringes := max(5, int(d/0.14))
	for i := range fringes {
		fz := -hd + (float64(i)+0.5)*d/float64(fringes)
		tmp.burlap.AddBox(-hw-0.06, 0.002, fz-0.012, -hw, 0.010, fz+0.012)
		tmp.burlap.AddBox(hw, 0.002, fz-0.012, hw+0.06, 0.010, fz+0.012)
	}
	crvnAppendSet(bs, &tmp, [3]float64{cx, y0, cz}, 0, yaw, 0, 1.0)
}

func crvnAddFloorCushion(bs *crvnBuilderSet, cx, y0, cz, rx, ry, rz, yaw float64, silkMat bool) {
	var tmp crvnBuilderSet
	target := &tmp.kilim
	if silkMat {
		target = &tmp.silk
	}
	target.AddSphere([3]float64{0, ry * 0.85, 0}, rx, ry, rz, 6, 10)
	// Brass piping tassel button on top.
	tmp.brass.AddSphere([3]float64{0, ry * 1.72, 0}, 0.024, 0.016, 0.024, 4, 8)
	crvnAppendSet(bs, &tmp, [3]float64{cx, y0, cz}, 0, yaw, 0, 1.0)
}

// -----------------------------------------------------------------------------
// BuildCaravan entry point
// -----------------------------------------------------------------------------

// BuildCaravan generates a deterministic procedural Silk-Road desert caravan
// prop asset aligned flush to y = 0 with clean UVs, outward unit normals,
// tangents, and multi-material PBR slots.
func BuildCaravan(opts CaravanOptions) (*scenemodel.Built, CaravanReport, error) {
	norm, err := crvnResolveOptions(opts)
	if err != nil {
		return nil, CaravanReport{}, err
	}

	rng := crvnNewRNG(norm.seed)
	var bs crvnBuilderSet

	switch norm.preset {
	case CaravanTypeSilkPavilion:
		crvnBuildSilkPavilion(&bs, norm.defDims.Width, norm.defDims.Depth, norm.defDims.Height, rng)
	case CaravanTypeSpiceCart:
		crvnBuildSpiceCart(&bs, norm.defDims.Width, norm.defDims.Depth, norm.defDims.Height, rng)
	case CaravanTypeRugLoom:
		crvnBuildRugLoom(&bs, norm.defDims.Width, norm.defDims.Depth, norm.defDims.Height, rng)
	case CaravanTypeOasisWell:
		crvnBuildOasisWell(&bs, norm.defDims.Width, norm.defDims.Depth, norm.defDims.Height, rng)
	case CaravanTypeBrassBrazier:
		crvnBuildBrassBrazier(&bs, norm.defDims.Width, norm.defDims.Depth, norm.defDims.Height, rng)
	case CaravanTypeCamelSaddleRack:
		crvnBuildCamelSaddleRack(&bs, norm.defDims.Width, norm.defDims.Depth, norm.defDims.Height, rng)
	case CaravanTypeCarpetDivan:
		crvnBuildCarpetDivan(&bs, norm.defDims.Width, norm.defDims.Depth, norm.defDims.Height, rng)
	case CaravanTypeCaravanCamp:
		crvnBuildCaravanCamp(&bs, norm.defDims.Width, norm.defDims.Depth, norm.defDims.Height, rng)
	}

	sx := norm.width / norm.defDims.Width
	sy := norm.height / norm.defDims.Height
	sz := norm.depth / norm.defDims.Depth

	minY, _ := crvnSetBoundsY(&bs)
	dy := 0.0
	if !math.IsInf(minY, 0) {
		dy = -minY * sy
	}
	for _, b := range bs.AllBuilders() {
		b.ScaleShift(sx, sy, sz, dy)
	}

	pal := norm.palette
	type crvnSlot struct {
		name         string
		builder      *crvnMeshBuilder
		color        math3d.Vec4
		roughness    float32
		metallic     float32
		emissive     math3d.Vec3
		transmission float32
		ior          float32
		alphaMode    render3d.AlphaMode
		doubleSided  bool
	}

	slots := []crvnSlot{
		{
			name:        "silk_canopy",
			builder:     &bs.silk,
			color:       math3d.Vec4{X: pal.silkRGB[0], Y: pal.silkRGB[1], Z: pal.silkRGB[2], W: 1.0},
			roughness:   pal.silkRough,
			metallic:    0.04,
			doubleSided: true,
		},
		{
			name:      "kilim_rug",
			builder:   &bs.kilim,
			color:     math3d.Vec4{X: pal.kilimRGB[0], Y: pal.kilimRGB[1], Z: pal.kilimRGB[2], W: 1.0},
			roughness: pal.kilimRough,
			metallic:  0.01,
		},
		{
			name:      "bleached_cedar",
			builder:   &bs.cedar,
			color:     math3d.Vec4{X: pal.cedarRGB[0], Y: pal.cedarRGB[1], Z: pal.cedarRGB[2], W: 1.0},
			roughness: pal.cedarRough,
			metallic:  0.02,
		},
		{
			name:      "hammered_brass",
			builder:   &bs.brass,
			color:     math3d.Vec4{X: pal.brassRGB[0], Y: pal.brassRGB[1], Z: pal.brassRGB[2], W: 1.0},
			roughness: pal.brassRough,
			metallic:  0.92,
		},
		{
			name:      "burlap_sack",
			builder:   &bs.burlap,
			color:     math3d.Vec4{X: pal.burlapRGB[0], Y: pal.burlapRGB[1], Z: pal.burlapRGB[2], W: 1.0},
			roughness: 0.92,
			metallic:  0.01,
		},
		{
			name:      "spice_saffron",
			builder:   &bs.saffron,
			color:     math3d.Vec4{X: pal.saffronRGB[0], Y: pal.saffronRGB[1], Z: pal.saffronRGB[2], W: 1.0},
			roughness: 0.89,
			metallic:  0.01,
		},
		{
			name:      "spice_paprika",
			builder:   &bs.paprika,
			color:     math3d.Vec4{X: pal.paprikaRGB[0], Y: pal.paprikaRGB[1], Z: pal.paprikaRGB[2], W: 1.0},
			roughness: 0.90,
			metallic:  0.01,
		},
		{
			name:      "desert_sandstone",
			builder:   &bs.sandstone,
			color:     math3d.Vec4{X: pal.sandstoneRGB[0], Y: pal.sandstoneRGB[1], Z: pal.sandstoneRGB[2], W: 1.0},
			roughness: 0.86,
			metallic:  0.02,
		},
		{
			name:      "dark_iron",
			builder:   &bs.iron,
			color:     math3d.Vec4{X: pal.ironRGB[0], Y: pal.ironRGB[1], Z: pal.ironRGB[2], W: 1.0},
			roughness: 0.46,
			metallic:  0.86,
		},
		{
			name:         "oasis_water",
			builder:      &bs.water,
			color:        math3d.Vec4{X: pal.waterRGB[0], Y: pal.waterRGB[1], Z: pal.waterRGB[2], W: 0.62},
			roughness:    0.06,
			metallic:     0.03,
			transmission: 0.78,
			ior:          1.33,
			alphaMode:    render3d.AlphaBlend,
			doubleSided:  true,
		},
		{
			name:      "lantern_glow",
			builder:   &bs.lantern,
			color:     math3d.Vec4{X: pal.lanternRGB[0], Y: pal.lanternRGB[1], Z: pal.lanternRGB[2], W: 1.0},
			roughness: 0.14,
			metallic:  0.02,
			emissive: math3d.Vec3{
				X: pal.lanternRGB[0] * pal.lanternGain,
				Y: pal.lanternRGB[1] * pal.lanternGain,
				Z: pal.lanternRGB[2] * pal.lanternGain,
			},
		},
		{
			name:      "ember_glow",
			builder:   &bs.ember,
			color:     math3d.Vec4{X: pal.emberRGB[0], Y: pal.emberRGB[1], Z: pal.emberRGB[2], W: 1.0},
			roughness: 0.25,
			metallic:  0.02,
			emissive: math3d.Vec3{
				X: pal.emberRGB[0] * pal.emberGain,
				Y: pal.emberRGB[1] * pal.emberGain,
				Z: pal.emberRGB[2] * pal.emberGain,
			},
		},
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
			return nil, CaravanReport{}, fmt.Errorf("scene: caravan %s %s tangents: %w", norm.preset, sl.name, err)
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
			Name:         sl.name,
			BaseColor:    sl.color,
			Roughness:    sl.roughness,
			Metallic:     sl.metallic,
			Emissive:     sl.emissive,
			Transmission: sl.transmission,
			IOR:          sl.ior,
			AlphaMode:    sl.alphaMode,
			DoubleSided:  sl.doubleSided,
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
		return nil, CaravanReport{}, fmt.Errorf("scene: caravan %q produced no geometry", norm.preset)
	}

	nodeName := "caravan_" + strings.ReplaceAll(norm.preset, "-", "_")
	layerRoot := scene3d.NewNode("main")
	meshNode := scene3d.NewNode(nodeName)
	if err := layerRoot.AddChild(meshNode); err != nil {
		return nil, CaravanReport{}, err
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

	report := CaravanReport{
		Type:        norm.preset,
		Style:       norm.style,
		Width:       bounds.Max[0] - bounds.Min[0],
		Depth:       bounds.Max[2] - bounds.Min[2],
		Height:      bounds.Max[1] - bounds.Min[1],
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

// -----------------------------------------------------------------------------
// Preset 1: silk-pavilion (Silk-Road Royal Pavilion Tent with Scalloped Canopy,
// Cedar Poles, Brass Finials, Guy Ropes, Kilim Rugs & Hanging Lantern)
// -----------------------------------------------------------------------------

func crvnBuildSilkPavilion(bs *crvnBuilderSet, w, d, h float64, rng *crvnRNG) {
	hw := w * 0.42
	hd := d * 0.42
	eaveH := h * 0.64
	peakH := h * 0.92
	sag := rng.RangeF(0.14, 0.22)

	// Layered kilim rugs on the desert floor.
	crvnAddKilimRug(bs, 0, 0, 0, w*0.76, d*0.72, rng.RangeF(-0.04, 0.04))
	crvnAddKilimRug(bs, 0.12, 0.024, 0.08, w*0.48, d*0.44, rng.RangeF(-0.08, 0.08))

	// Central cedar king pole + brass collar & finial spire.
	bs.cedar.AddCylinder(0, 0, -0.05, 0.052, 0.044, peakH, 12, true, true)
	bs.brass.AddCylinder(0, 0.02, -0.05, 0.058, 0.058, 0.14, 12, true, true)
	bs.brass.AddCylinder(0, eaveH-0.06, -0.05, 0.056, 0.056, 0.09, 12, true, true)
	crvnAddBrassFinial(bs, 0, peakH, -0.05, 1.10)

	// Four corner cedar poles, brass finials, guy ropes, and angled wooden stakes.
	corners := [4][2]float64{
		{-hw, -hd},
		{hw, -hd},
		{hw, hd},
		{-hw, hd},
	}
	for _, c := range corners {
		px, pz := c[0], c[1]
		bs.cedar.AddCylinder(px, 0, pz, 0.042, 0.036, eaveH+0.06, 10, true, true)
		bs.brass.AddCylinder(px, eaveH-0.08, pz, 0.046, 0.046, 0.06, 10, true, true)
		crvnAddBrassFinial(bs, px, eaveH+0.06, pz, 0.68)

		// Guy rope outward to anchored cedar stake.
		sx := px * 1.24
		sz := pz * 1.24
		bs.burlap.AddCylinderBetween(
			[3]float64{px, eaveH - 0.02, pz},
			[3]float64{sx, 0.14, sz},
			0.008, 0.008, 6, true, true,
		)
		bs.cedar.AddCylinderBetween(
			[3]float64{sx - px*0.04, 0.0, sz - pz*0.04},
			[3]float64{sx + px*0.03, 0.24, sz + pz*0.03},
			0.020, 0.015, 6, true, true,
		)
	}

	// Perimeter eaves cedar crossbeams.
	for i := range 4 {
		a := corners[i]
		c := corners[(i+1)%4]
		bs.cedar.AddCylinderBetween(
			[3]float64{a[0], eaveH - 0.05, a[1]},
			[3]float64{c[0], eaveH - 0.05, c[1]},
			0.024, 0.024, 8, true, true,
		)
	}

	// Drooping catenary silk canopy roof (4 quadrants subdivided into smooth panels).
	peak := [3]float64{0, peakH, -0.05}
	segsU, segsV := 6, 5
	for side := range 4 {
		c0 := corners[side]
		c1 := corners[(side+1)%4]
		for u := range segsU {
			tu0 := float64(u) / float64(segsU)
			tu1 := float64(u+1) / float64(segsU)
			e0 := [3]float64{c0[0] + (c1[0]-c0[0])*tu0, eaveH, c0[1] + (c1[1]-c0[1])*tu0}
			e1 := [3]float64{c0[0] + (c1[0]-c0[0])*tu1, eaveH, c0[1] + (c1[1]-c0[1])*tu1}
			for v := range segsV {
				tv0 := float64(v) / float64(segsV)
				tv1 := float64(v+1) / float64(segsV)
				eval := func(edge [3]float64, tv, tu float64) [3]float64 {
					p := crvnVecAdd(crvnVecScale(peak, 1-tv), crvnVecScale(edge, tv))
					// Parabolic droop along radial slope + gentle scalloping along eave.
					p[1] -= sag * 4.0 * tv * (1.0 - tv)
					p[1] += 0.04 * math.Sin(tu*math.Pi) * tv
					return p
				}
				p00 := eval(e0, tv0, tu0)
				p10 := eval(e1, tv0, tu1)
				p11 := eval(e1, tv1, tu1)
				p01 := eval(e0, tv1, tu0)
				if v == 0 {
					bs.silk.AddTri(peak, p01, p11, 1.0)
				} else {
					bs.silk.AddQuad(p00, p01, p11, p10, 1.0)
				}
			}
		}
		// Scalloped decorative valance skirt hanging from each eave with saffron trim.
		valDrops := 8
		for k := range valDrops {
			t0 := float64(k) / float64(valDrops)
			t1 := float64(k+1) / float64(valDrops)
			tm := 0.5 * (t0 + t1)
			x0 := c0[0] + (c1[0]-c0[0])*t0
			z0 := c0[1] + (c1[1]-c0[1])*t0
			x1 := c0[0] + (c1[0]-c0[0])*t1
			z1 := c0[1] + (c1[1]-c0[1])*t1
			xm := c0[0] + (c1[0]-c0[0])*tm
			zm := c0[1] + (c1[1]-c0[1])*tm
			drop := 0.24
			bs.silk.AddQuad(
				[3]float64{x0, eaveH, z0},
				[3]float64{x0, eaveH - drop*0.72, z0},
				[3]float64{x1, eaveH - drop*0.72, z1},
				[3]float64{x1, eaveH, z1},
				1.0,
			)
			bs.saffron.addSheetTri(
				[3]float64{x0, eaveH - drop*0.72, z0},
				[3]float64{xm, eaveH - drop, zm},
				[3]float64{x1, eaveH - drop*0.72, z1},
				1.0,
			)
		}
	}

	// Rear and side draped silk curtains (front +Z remains open with tied-back curtains).
	bs.silk.AddBox(-hw+0.04, 0.02, -hd-0.02, hw-0.04, eaveH-0.04, -hd+0.03)
	// Tied-back front corner curtains.
	for _, s := range []float64{-1, 1} {
		cx := s * (hw - 0.14)
		bs.silk.AddCylinderBetween(
			[3]float64{cx - s*0.18, eaveH - 0.04, hd - 0.02},
			[3]float64{s * (hw - 0.04), eaveH * 0.48, hd - 0.02},
			0.11, 0.065, 8, true, true,
		)
		bs.silk.AddCylinderBetween(
			[3]float64{s * (hw - 0.04), eaveH * 0.48, hd - 0.02},
			[3]float64{cx - s*0.06, 0.02, hd - 0.02},
			0.065, 0.14, 8, true, true,
		)
		bs.saffron.AddTorus([3]float64{s * (hw - 0.04), eaveH * 0.48, hd - 0.02}, 0.075, 0.016, 10, 5, 0, 0, 0)
	}

	// Hanging brass lantern suspended from front eave center + interior cushions & teapot.
	bs.iron.AddCylinderBetween([3]float64{0, eaveH - 0.05, hd - 0.05}, [3]float64{0, eaveH - 0.42, hd - 0.05}, 0.008, 0.008, 6, true, true)
	crvnAddBrassLantern(bs, 0, eaveH-0.82, hd-0.05, 1.05, true)

	// Interior floor cushions and low brass tea tray.
	crvnAddFloorCushion(bs, -0.78, 0.022, -0.45, 0.34, 0.12, 0.30, 0.25, true)
	crvnAddFloorCushion(bs, 0.76, 0.022, -0.40, 0.32, 0.12, 0.30, -0.35, false)
	crvnAddFloorCushion(bs, -0.58, 0.022, 0.36, 0.28, 0.11, 0.28, 0.60, false)
	bs.brass.AddCylinder(0.18, 0.024, 0.22, 0.28, 0.30, 0.022, 14, true, true)
	crvnAddBrassTeapot(bs, 0.14, 0.046, 0.20, 0.85, rng.RangeF(-0.5, 0.5))
}

// -----------------------------------------------------------------------------
// Preset 2: spice-cart (Merchant Wooden Spice Cart with Spoked Cedar Wheels,
// Awning, Burlap Spice Sacks, Saffron/Paprika Mounds & Brass Scale)
// -----------------------------------------------------------------------------

func crvnBuildSpiceCart(bs *crvnBuilderSet, w, d, h float64, rng *crvnRNG) {
	wheelR := 0.44
	bedY := wheelR + 0.08
	bedLen := w * 0.62
	bedWid := d * 0.72
	hbL := bedLen * 0.5
	hbW := bedWid * 0.5

	// Heavy cedar axle + twin spoked wheels with forged iron tire bands.
	axleZ := hbW + 0.09
	bs.cedar.AddCylinderBetween([3]float64{0, wheelR, -axleZ - 0.05}, [3]float64{0, wheelR, axleZ + 0.05}, 0.044, 0.044, 10, true, true)

	for _, side := range []float64{-1, 1} {
		wz := side * axleZ
		// Iron outer tire band + wooden felloe rim.
		bs.iron.AddTorus([3]float64{0, wheelR, wz}, wheelR, 0.022, 20, 6, math.Pi*0.5, 0, 0)
		bs.cedar.AddTorus([3]float64{0, wheelR, wz}, wheelR-0.026, 0.026, 20, 6, math.Pi*0.5, 0, 0)
		// Central hub with brass endcap.
		bs.cedar.AddCylinderBetween([3]float64{0, wheelR, wz - 0.06}, [3]float64{0, wheelR, wz + 0.06}, 0.075, 0.075, 12, true, true)
		bs.brass.AddCylinderBetween([3]float64{0, wheelR, wz + side*0.055}, [3]float64{0, wheelR, wz + side*0.085}, 0.048, 0.036, 10, true, true)
		// 10 radial spokes.
		for k := range 10 {
			ang := 2.0 * math.Pi * float64(k) / 10.0
			bs.cedar.AddCylinderBetween(
				[3]float64{0, wheelR, wz},
				[3]float64{(wheelR - 0.03) * math.Cos(ang), wheelR + (wheelR-0.03)*math.Sin(ang), wz},
				0.017, 0.014, 6, true, true,
			)
		}
	}

	// Front resting prop legs (so cart stands level at y=0).
	for _, side := range []float64{-1, 1} {
		bs.cedar.AddBox(hbL-0.14, 0, side*(hbW-0.10)-0.035, hbL-0.07, bedY, side*(hbW-0.10)+0.035)
		// Long pull shafts extending forward (+X).
		bs.cedar.AddCylinderBetween(
			[3]float64{hbL - 0.05, bedY + 0.04, side * (hbW - 0.14)},
			[3]float64{hbL + w*0.30, bedY - 0.06, side * (hbW - 0.22)},
			0.030, 0.024, 8, true, true,
		)
	}
	// Cross yoke bar between pull shafts.
	bs.cedar.AddCylinderBetween(
		[3]float64{hbL + w*0.24, bedY - 0.04, -(hbW - 0.20)},
		[3]float64{hbL + w*0.24, bedY - 0.04, hbW - 0.20},
		0.022, 0.022, 8, true, true,
	)

	// Slatted cedar cargo bed & side rails.
	bs.cedar.AddBox(-hbL, bedY, -hbW, hbL, bedY+0.07, hbW)
	railH := 0.34
	// Corner uprights & slatted side boards.
	for _, sx := range []float64{-hbL + 0.04, hbL - 0.04} {
		for _, sz := range []float64{-hbW + 0.04, hbW - 0.04} {
			bs.cedar.AddBox(sx-0.035, bedY+0.07, sz-0.035, sx+0.035, h-0.36, sz+0.035)
		}
	}
	for _, yOff := range []float64{0.11, 0.24} {
		bs.cedar.AddBox(-hbL, bedY+yOff, -hbW, hbL, bedY+yOff+0.08, -hbW+0.04)
		bs.cedar.AddBox(-hbL, bedY+yOff, hbW-0.04, hbL, bedY+yOff+0.08, hbW)
		bs.cedar.AddBox(-hbL, bedY+yOff, -hbW, -hbL+0.04, bedY+yOff+0.08, hbW)
		bs.cedar.AddBox(hbL-0.04, bedY+yOff, -hbW, hbL, bedY+yOff+0.08, hbW)
	}
	_ = railH

	// Arched silk sun awning over the spice cart.
	awningY := h - 0.36
	archR := hbW + 0.08
	archSegs := 10
	for i := range archSegs {
		a0 := math.Pi * float64(i) / float64(archSegs)
		a1 := math.Pi * float64(i+1) / float64(archSegs)
		z0, y0 := archR*math.Cos(a0), awningY+0.34*math.Sin(a0)
		z1, y1 := archR*math.Cos(a1), awningY+0.34*math.Sin(a1)
		p00 := [3]float64{-hbL - 0.08, y0, z0}
		p01 := [3]float64{-hbL - 0.08, y1, z1}
		p11 := [3]float64{hbL + 0.08, y1, z1}
		p10 := [3]float64{hbL + 0.08, y0, z0}
		if i%2 == 0 {
			bs.silk.AddQuad(p00, p01, p11, p10, 1.0)
		} else {
			bs.saffron.addSheetQuad(p00, p01, p11, p10, 1.0)
		}
	}
	// Brass finials atop the 4 awning posts.
	for _, sx := range []float64{-hbL + 0.04, hbL - 0.04} {
		for _, sz := range []float64{-hbW + 0.04, hbW - 0.04} {
			crvnAddBrassFinial(bs, sx, awningY, sz, 0.42)
		}
	}

	// Open spice sacks & display bowls inside the cart bed.
	crvnAddSpiceSack(bs, -0.44, bedY+0.07, -0.22, 0.92, true, rng)
	crvnAddSpiceSack(bs, -0.40, bedY+0.07, 0.22, 0.95, false, rng)
	crvnAddSpiceSack(bs, 0.02, bedY+0.07, -0.24, 0.88, false, rng)
	crvnAddSpiceSack(bs, 0.06, bedY+0.07, 0.22, 0.90, true, rng)
	crvnAddSpiceSack(bs, 0.45, bedY+0.07, -0.18, 0.85, true, rng)

	// Brass merchant balance scale on front corner of cart.
	scX, scY, scZ := 0.46, bedY+0.34, 0.24
	bs.cedar.AddBox(scX-0.14, bedY+0.07, scZ-0.14, scX+0.14, scY, scZ+0.14)
	bs.brass.AddCylinder(scX, scY, scZ, 0.06, 0.04, 0.025, 10, true, true)
	bs.brass.AddCylinder(scX, scY+0.02, scZ, 0.012, 0.010, 0.34, 8, true, true)
	bs.brass.AddCylinderBetween([3]float64{scX - 0.14, scY + 0.34, scZ}, [3]float64{scX + 0.14, scY + 0.34, scZ}, 0.008, 0.008, 6, true, true)
	for _, side := range []float64{-1, 1} {
		px := scX + side*0.13
		bs.iron.AddCylinderBetween([3]float64{px, scY + 0.34, scZ}, [3]float64{px, scY + 0.20, scZ}, 0.003, 0.003, 4, true, true)
		bs.brass.AddCylinder(px, scY+0.18, scZ, 0.045, 0.056, 0.018, 10, true, true)
	}

	// Hanging brass oil lantern on front-right awning pole.
	bs.iron.AddCylinderBetween([3]float64{hbL - 0.04, awningY - 0.08, hbW - 0.04}, [3]float64{hbL + 0.18, awningY - 0.08, hbW + 0.10}, 0.010, 0.010, 6, true, true)
	crvnAddBrassLantern(bs, hbL+0.16, awningY-0.46, hbW+0.09, 0.88, true)
}

// -----------------------------------------------------------------------------
// Preset 3: rug-loom (Traditional Upright Silk-Road Carpet Weaving Loom with
// Warp Threads, Half-Woven Kilim Tapestry, Yarn Spools, Stool & Lantern)
// -----------------------------------------------------------------------------

func crvnBuildRugLoom(bs *crvnBuilderSet, w, d, h float64, rng *crvnRNG) {
	frameW := w * 0.78
	hfW := frameW * 0.5
	postT := 0.085

	// Heavy cedar floor skids and angled A-frame side supports.
	for _, side := range []float64{-1, 1} {
		px := side * hfW
		bs.cedar.AddBox(px-0.06, 0, -d*0.42, px+0.06, 0.08, d*0.42)
		// Main upright timber.
		bs.cedar.AddBox(px-postT*0.5, 0.08, -0.05, px+postT*0.5, h-0.08, 0.05)
		// Rear diagonal brace.
		bs.cedar.AddCylinderBetween(
			[3]float64{px, 0.08, -d * 0.36},
			[3]float64{px, h * 0.74, -0.02},
			0.036, 0.032, 8, true, true,
		)
		// Front short brace.
		bs.cedar.AddCylinderBetween(
			[3]float64{px, 0.08, d * 0.34},
			[3]float64{px, h * 0.32, 0.02},
			0.032, 0.028, 8, true, true,
		)
		// Brass top cap finial.
		crvnAddBrassFinial(bs, px, h-0.08, 0, 0.45)
	}

	// Top crown beam & bottom stretcher.
	bs.cedar.AddBox(-hfW-0.12, h-0.16, -0.06, hfW+0.12, h-0.06, 0.06)
	bs.cedar.AddBox(-hfW, 0.14, -0.05, hfW, 0.22, 0.05)

	// Upper & lower cylindrical cloth rollers with brass ratchet gears.
	upperY := h * 0.80
	lowerY := 0.42
	for _, ry := range []float64{lowerY, upperY} {
		bs.cedar.AddCylinderBetween([3]float64{-hfW + 0.04, ry, 0}, [3]float64{hfW - 0.04, ry, 0}, 0.052, 0.052, 12, true, true)
		bs.brass.AddCylinderBetween([3]float64{hfW + 0.04, ry, 0}, [3]float64{hfW + 0.10, ry, 0}, 0.072, 0.072, 10, true, true)
	}

	// Taut vertical warp threads spanning between lower and upper rollers.
	rugHW := hfW - 0.14
	wovenTopY := lowerY + (upperY-lowerY)*rng.RangeF(0.52, 0.66)
	numThreads := 18
	for i := range numThreads {
		tx := -rugHW + (float64(i)+0.5)*(2.0*rugHW)/float64(numThreads)
		bs.burlap.AddCylinderBetween([3]float64{tx, wovenTopY, 0}, [3]float64{tx, upperY, 0}, 0.004, 0.004, 4, true, true)
	}

	// Half-woven geometric kilim tapestry with colorful horizontal bands.
	bs.kilim.AddBox(-rugHW, lowerY, -0.016, rugHW, wovenTopY, 0.016)
	bandH := (wovenTopY - lowerY) * 0.14
	bs.saffron.AddBox(-rugHW+0.04, lowerY+bandH*0.8, -0.020, rugHW-0.04, lowerY+bandH*1.6, 0.020)
	bs.paprika.AddBox(-rugHW+0.04, lowerY+bandH*2.2, -0.020, rugHW-0.04, lowerY+bandH*3.2, 0.020)
	bs.silk.AddBox(-rugHW+0.06, lowerY+bandH*3.8, -0.021, rugHW-0.06, lowerY+bandH*4.8, 0.021)
	bs.saffron.AddOrientedBox([3]float64{0, lowerY + bandH*2.7, 0}, [3]float64{0.22, 0.22, 0.046}, 0, 0, math.Pi*0.25)

	// Wooden heddle bar & shuttle comb resting across the warp.
	bs.cedar.AddCylinderBetween([3]float64{-hfW - 0.05, wovenTopY + 0.18, 0.04}, [3]float64{hfW + 0.05, wovenTopY + 0.18, 0.04}, 0.018, 0.018, 8, true, true)
	bs.cedar.AddOrientedBox([3]float64{0.18, wovenTopY + 0.04, 0.04}, [3]float64{0.28, 0.045, 0.028}, 0, 0.08, -0.06)

	// Woven weaver's bench in front (+Z) of the loom.
	benchZ := d * 0.34
	bs.cedar.AddBox(-0.46, 0.38, benchZ-0.14, 0.46, 0.44, benchZ+0.14)
	bs.kilim.AddBox(-0.42, 0.44, benchZ-0.12, 0.42, 0.48, benchZ+0.12)
	for _, lx := range []float64{-0.38, 0.38} {
		for _, lz := range []float64{benchZ - 0.10, benchZ + 0.10} {
			bs.cedar.AddCylinder(lx, 0, lz, 0.026, 0.022, 0.38, 8, true, true)
		}
	}

	// Woven basket of dyed wool yarn skeins next to the loom.
	bx, bz := -hfW-0.22, 0.22
	bs.burlap.AddLathe(bx, 0, bz, [][2]float64{
		{0.14, 0.00},
		{0.19, 0.12},
		{0.21, 0.24},
		{0.19, 0.26},
		// Inner wall and floor of the basket.
		{0.176, 0.258},
		{0.194, 0.235},
		{0.174, 0.12},
		{0.126, 0.018},
		{0, 0.018},
	}, 12, true, false)
	bs.saffron.AddSphere([3]float64{bx - 0.05, 0.26, bz - 0.03}, 0.075, 0.065, 0.075, 5, 8)
	bs.paprika.AddSphere([3]float64{bx + 0.06, 0.27, bz + 0.02}, 0.078, 0.068, 0.078, 5, 8)
	bs.silk.AddSphere([3]float64{bx, 0.28, bz + 0.06}, 0.072, 0.064, 0.072, 5, 8)

	// Hanging brass work lantern on right upright peg.
	bs.iron.AddCylinderBetween([3]float64{hfW, h * 0.72, 0.02}, [3]float64{hfW + 0.24, h * 0.76, 0.18}, 0.010, 0.010, 6, true, true)
	crvnAddBrassLantern(bs, hfW+0.23, h*0.76-0.38, 0.18, 0.85, true)
}

// -----------------------------------------------------------------------------
// Preset 4: oasis-well (Carved Desert Sandstone Oasis Well with Windlass,
// Bucket, Shimmering Water, Silk Shade Canopy, Amphorae & Mounted Lantern)
// -----------------------------------------------------------------------------

func crvnBuildOasisWell(bs *crvnBuilderSet, w, d, h float64, rng *crvnRNG) {
	outerR := min(w, d) * 0.36
	innerR := outerR * 0.72
	curbH := 0.84

	// Stepped sandstone octagonal base plinth.
	bs.sandstone.AddCylinder(0, 0, 0, outerR*1.32, outerR*1.28, 0.12, 8, true, true)

	// Carved ashlar sandstone masonry rings forming the circular well wall.
	courses := 4
	courseH := (curbH - 0.12) / float64(courses)
	for c := range courses {
		y0 := 0.12 + float64(c)*courseH
		stones := 10
		angleOff := float64(c%2) * (math.Pi / float64(stones))
		for s := range stones {
			ang := angleOff + 2.0*math.Pi*float64(s)/float64(stones)
			rMid := 0.5 * (outerR + innerR)
			cx := rMid * math.Cos(ang)
			cz := rMid * math.Sin(ang)
			arcW := 2.0 * math.Pi * rMid / float64(stones) * 0.94
			thick := (outerR - innerR) * rng.RangeF(0.96, 1.04)
			bs.sandstone.AddOrientedBox(
				[3]float64{cx, y0 + courseH*0.5, cz},
				[3]float64{thick, courseH * 0.95, arcW},
				0, -ang, 0,
			)
		}
	}
	// Carved stone coping rim.
	bs.sandstone.AddTorus([3]float64{0, curbH + 0.03, 0}, 0.5*(outerR+innerR), (outerR-innerR)*0.62, 16, 6, 0, 0, 0)

	// Shimmering turquoise oasis water inside the well shaft.
	bs.water.AddCylinder(0, curbH*0.58, 0, innerR*0.98, innerR*0.98, 0.04, 16, false, true)

	// Twin cedar timber posts rising from opposite sides of the well curb.
	postX := outerR + 0.04
	roofY := h * 0.74
	for _, side := range []float64{-1, 1} {
		px := side * postX
		bs.cedar.AddBox(px-0.055, 0.12, -0.055, px+0.055, roofY, 0.055)
		bs.iron.AddBox(px-0.062, curbH-0.06, -0.062, px+0.062, curbH+0.02, 0.062)
	}

	// Windlass drum, coiled hemp rope, forged iron crank, and suspended bucket.
	drumY := curbH + 0.62
	bs.cedar.AddCylinderBetween([3]float64{-postX, drumY, 0}, [3]float64{postX, drumY, 0}, 0.068, 0.068, 12, true, true)
	// Coiled rope wrap on drum.
	for k := -3; k <= 3; k++ {
		bs.burlap.AddTorus([3]float64{float64(k) * 0.038, drumY, 0}, 0.074, 0.015, 10, 5, 0, 0, math.Pi*0.5)
	}
	// Iron crank handle on right post.
	bs.iron.AddCylinderBetween([3]float64{postX, drumY, 0}, [3]float64{postX + 0.16, drumY, 0}, 0.016, 0.016, 8, true, true)
	bs.iron.AddCylinderBetween([3]float64{postX + 0.16, drumY, 0}, [3]float64{postX + 0.16, drumY - 0.18, 0}, 0.014, 0.014, 8, true, true)
	bs.cedar.AddCylinderBetween([3]float64{postX + 0.16, drumY - 0.18, 0}, [3]float64{postX + 0.30, drumY - 0.18, 0}, 0.020, 0.020, 8, true, true)

	// Hanging rope + cedar & brass-banded water bucket above the curb.
	bktY := curbH + 0.08
	bs.burlap.AddCylinderBetween([3]float64{0, drumY - 0.05, 0}, [3]float64{0, bktY + 0.24, 0}, 0.012, 0.012, 6, true, true)
	bs.cedar.AddCylinder(0, bktY, 0, 0.11, 0.14, 0.22, 12, true, false)
	bs.brass.AddTorus([3]float64{0, bktY + 0.06, 0}, 0.122, 0.010, 12, 5, 0, 0, 0)
	bs.brass.AddTorus([3]float64{0, bktY + 0.18, 0}, 0.136, 0.010, 12, 5, 0, 0, 0)
	bs.water.AddCylinder(0, bktY+0.14, 0, 0.125, 0.125, 0.02, 10, false, true)

	// Pitched cedar & draped silk sun-shade canopy roof with brass finial.
	ridgeY := h - 0.24
	rSpanX := postX + 0.26
	rSpanZ := outerR + 0.26
	bs.cedar.AddBox(-rSpanX, ridgeY-0.04, -0.04, rSpanX, ridgeY+0.04, 0.04)
	bs.silk.AddQuad(
		[3]float64{-rSpanX, roofY, rSpanZ},
		[3]float64{rSpanX, roofY, rSpanZ},
		[3]float64{rSpanX, ridgeY + 0.04, 0},
		[3]float64{-rSpanX, ridgeY + 0.04, 0},
		1.0,
	)
	bs.silk.AddQuad(
		[3]float64{rSpanX, roofY, -rSpanZ},
		[3]float64{-rSpanX, roofY, -rSpanZ},
		[3]float64{-rSpanX, ridgeY + 0.04, 0},
		[3]float64{rSpanX, ridgeY + 0.04, 0},
		1.0,
	)
	bs.saffron.AddBox(-rSpanX, roofY-0.09, rSpanZ-0.02, rSpanX, roofY, rSpanZ+0.02)
	bs.saffron.AddBox(-rSpanX, roofY-0.09, -rSpanZ-0.02, rSpanX, roofY, -rSpanZ+0.02)
	crvnAddBrassFinial(bs, 0, ridgeY+0.04, 0, 0.72)

	// Terracotta water amphorae beside the well + mounted brass lantern.
	crvnAddAmphora(bs, -outerR*0.92, 0.12, outerR*0.62, 0.92)
	crvnAddAmphora(bs, outerR*0.86, 0.12, outerR*0.66, 0.76)

	bs.iron.AddCylinderBetween([3]float64{-postX, roofY - 0.16, 0.04}, [3]float64{-postX - 0.18, roofY - 0.16, 0.26}, 0.010, 0.010, 6, true, true)
	crvnAddBrassLantern(bs, -postX-0.17, roofY-0.54, 0.25, 0.88, true)
}

// -----------------------------------------------------------------------------
// Preset 5: brass-brazier (Ornate Hammered Brass Fire Brazier with Glowing
// Embers, Crescent Lantern Post, Sandstone Plinth & Brass Teapot Service)
// -----------------------------------------------------------------------------

func crvnBuildBrassBrazier(bs *crvnBuilderSet, w, d, h float64, rng *crvnRNG) {
	// Carved octagonal desert sandstone hearth plinth.
	plinthR := min(w, d) * 0.44
	bs.sandstone.AddCylinder(0, 0, 0, plinthR, plinthR*0.96, 0.10, 8, true, true)

	// Hammered brass tripod/quad-legged brazier bowl.
	bowlR := 0.36
	bowlBaseY := 0.34
	for i := range 4 {
		ang := math.Pi*0.25 + 2.0*math.Pi*float64(i)/4.0
		fx, fz := (bowlR+0.06)*math.Cos(ang), (bowlR+0.06)*math.Sin(ang)
		tx, tz := (bowlR*0.76)*math.Cos(ang), (bowlR*0.76)*math.Sin(ang)
		bs.iron.AddCylinderBetween([3]float64{fx, 0.10, fz}, [3]float64{tx, bowlBaseY + 0.08, tz}, 0.026, 0.020, 8, true, true)
		bs.brass.AddSphere([3]float64{fx, 0.12, fz}, 0.036, 0.026, 0.036, 5, 8)
	}
	// Decorative iron cross ring connecting legs.
	bs.iron.AddTorus([3]float64{0, 0.24, 0}, bowlR*0.92, 0.014, 16, 5, 0, 0, 0)

	// Wide hammered brass fire basin with flared scalloped lip.
	bs.brass.AddLathe(0, bowlBaseY, 0, [][2]float64{
		{bowlR * 0.45, 0.00},
		{bowlR * 0.88, 0.09},
		{bowlR * 1.02, 0.20},
		{bowlR * 1.18, 0.25},
		{bowlR * 1.12, 0.28},
		{bowlR * 0.94, 0.24},
		// Inner wall and floor of the basin, which holds the grate.
		{bowlR * 0.86, 0.15},
		{0, 0.15},
	}, 18, true, false)

	// Brass ring handles on left & right of brazier.
	for _, s := range []float64{-1, 1} {
		bs.brass.AddTorus([3]float64{s * (bowlR * 1.08), bowlBaseY + 0.16, 0}, 0.055, 0.011, 12, 5, 0, math.Pi*0.5, 0)
	}

	// Forged iron fire grate + glowing mound of hot campfire embers & charred wood.
	bs.iron.AddCylinder(0, bowlBaseY+0.14, 0, bowlR*0.84, bowlR*0.84, 0.025, 14, true, true)
	bs.ember.AddLathe(0, bowlBaseY+0.16, 0, [][2]float64{
		{bowlR * 0.78, 0.00},
		{bowlR * 0.62, 0.09},
		{bowlR * 0.34, 0.16},
		{0.02, 0.20},
	}, 14, false, true)
	// Individual glowing coal chunks & crossed firewood billets.
	for k := range 7 {
		ang := 2.0*math.Pi*float64(k)/7.0 + rng.RangeF(-0.2, 0.2)
		rad := rng.RangeF(0.08, bowlR*0.58)
		bs.ember.AddSphere(
			[3]float64{rad * math.Cos(ang), bowlBaseY + 0.21 + rng.RangeF(0, 0.07), rad * math.Sin(ang)},
			0.052, 0.036, 0.048, 5, 7,
		)
	}
	for k := range 3 {
		ang := float64(k)*math.Pi/3.0 + rng.RangeF(-0.15, 0.15)
		bs.cedar.AddOrientedBox([3]float64{0, bowlBaseY + 0.26, 0}, [3]float64{0.34, 0.044, 0.048}, 0.18, ang, 0.14)
	}

	// Tall ornate brass & cedar lantern post rising beside the brazier.
	postX, postZ := -plinthR*0.64, -plinthR*0.42
	bs.brass.AddCylinder(postX, 0.10, postZ, 0.085, 0.058, 0.14, 12, true, true)
	bs.cedar.AddCylinder(postX, 0.24, postZ, 0.042, 0.032, h-0.54, 10, true, true)
	bs.brass.AddTorus([3]float64{postX, h * 0.52, postZ}, 0.046, 0.012, 10, 5, 0, 0, 0)
	crvnAddBrassFinial(bs, postX, h-0.30, postZ, 0.82)

	// Curved forged iron & brass lantern hanger arm extending toward center.
	armY := h - 0.42
	bs.iron.AddCylinderBetween([3]float64{postX, armY, postZ}, [3]float64{postX + 0.36, armY + 0.08, postZ + 0.18}, 0.014, 0.012, 6, true, true)
	bs.iron.AddCylinderBetween([3]float64{postX, armY - 0.18, postZ}, [3]float64{postX + 0.22, armY + 0.04, postZ + 0.11}, 0.010, 0.010, 6, true, true)
	crvnAddBrassLantern(bs, postX+0.35, armY-0.32, postZ+0.17, 1.02, true)

	// Brass teapot warming on a small sandstone block beside the brazier.
	crvnAddBrassTeapot(bs, plinthR*0.58, 0.10, plinthR*0.36, 0.92, rng.RangeF(-0.6, 0.6))
}

// -----------------------------------------------------------------------------
// Preset 6: camel-saddle-rack (Cedar Timber Camel Saddle Trestle Rack with
// Double-Pommel Saddle, Draped Kilim Blanket, Saddlebags & Camp Lantern)
// -----------------------------------------------------------------------------

func crvnBuildCamelSaddleRack(bs *crvnBuilderSet, w, d, h float64, rng *crvnRNG) {
	hw := w * 0.42
	hd := d * 0.42
	ridgeY := h * 0.64

	// Cedar timber A-frame trestle stand with bottom storage shelf.
	for _, side := range []float64{-1, 1} {
		px := side * hw
		bs.cedar.AddCylinderBetween([3]float64{px, 0, -hd}, [3]float64{px, ridgeY, 0}, 0.036, 0.032, 8, true, true)
		bs.cedar.AddCylinderBetween([3]float64{px, 0, hd}, [3]float64{px, ridgeY, 0}, 0.036, 0.032, 8, true, true)
		bs.cedar.AddBox(px-0.03, 0.22, -hd*0.72, px+0.03, 0.28, hd*0.72)
	}
	// Top saddle ridge beam & lower shelf slats.
	bs.cedar.AddCylinderBetween([3]float64{-hw - 0.12, ridgeY, 0}, [3]float64{hw + 0.12, ridgeY, 0}, 0.042, 0.042, 10, true, true)
	for _, sz := range []float64{-0.18, 0, 0.18} {
		bs.cedar.AddBox(-hw, 0.25, sz-0.055, hw, 0.29, sz+0.055)
	}

	// Draped woven kilim saddle blanket hanging over the ridge beam.
	blW := hw * 1.48
	// It lies flat over the beam and then hangs down on either side, clear of the beam and the legs; its underside lies blanketT below.
	const blanketT = 0.012
	drape := [][2]float64{{0, 0.05}, {0.03, 0.05}, {hd * 0.72, -0.34}} // distance from the ridge, height above it
	for _, side := range []float64{-1, 1} {
		at := func(x float64, k int, below float64) [3]float64 {
			return [3]float64{x * side * blW, ridgeY + drape[k][1] - below, side * drape[k][0]}
		}
		for k := range len(drape) - 1 {
			bs.kilim.AddQuad(at(-1, k, 0), at(-1, k+1, 0), at(1, k+1, 0), at(1, k, 0), 1.0)
			bs.kilim.AddQuad(at(1, k, blanketT), at(1, k+1, blanketT), at(-1, k+1, blanketT), at(-1, k, blanketT), 1.0)
			bs.kilim.AddQuad(at(1, k, 0), at(1, k+1, 0), at(1, k+1, blanketT), at(1, k, blanketT), 1.0)
			bs.kilim.AddQuad(at(-1, k+1, 0), at(-1, k, 0), at(-1, k, blanketT), at(-1, k+1, blanketT), 1.0)
		}
		hem := len(drape) - 1
		bs.kilim.AddQuad(at(-1, hem, 0), at(-1, hem, blanketT), at(1, hem, blanketT), at(1, hem, 0), 1.0)
	}
	// Saffron fringe edge strips.
	bs.saffron.AddBox(-blW, ridgeY-0.37, hd*0.68, blW, ridgeY-0.32, hd*0.75)
	bs.saffron.AddBox(-blW, ridgeY-0.37, -hd*0.75, blW, ridgeY-0.32, -hd*0.68)

	// Sculpted wooden & silk-upholstered double-pommel desert camel saddle.
	bs.cedar.AddOrientedBox([3]float64{0, ridgeY + 0.08, 0}, [3]float64{0.58, 0.08, 0.36}, 0, 0, 0)
	bs.silk.AddSphere([3]float64{0, ridgeY + 0.13, 0}, 0.26, 0.09, 0.19, 6, 10)
	// Tall front & rear curved cedar pommels with brass finials.
	for _, side := range []float64{-1, 1} {
		tilt := side * 0.24
		bs.cedar.AddCylinderBetween(
			[3]float64{side * 0.22, ridgeY + 0.10, 0},
			[3]float64{side * 0.30, ridgeY + 0.44, 0},
			0.036, 0.026, 8, true, true,
		)
		bs.brass.AddCylinder(side*0.30, ridgeY+0.42, 0, 0.032, 0.028, 0.05, 10, true, true)
		bs.brass.AddSphere([3]float64{side * 0.30, ridgeY + 0.50, 0}, 0.042, 0.048, 0.042, 6, 10)
		// Cross pommel horn bar.
		bs.cedar.AddOrientedBox([3]float64{side * 0.28, ridgeY + 0.36, 0}, [3]float64{0.05, 0.05, 0.24}, 0, 0, tilt)
	}

	// Twin stuffed burlap & paprika-trimmed saddlebags slung on both sides.
	for _, side := range []float64{-1, 1} {
		sz := side * (hd * 0.58)
		bs.burlap.AddOrientedBox([3]float64{-0.18, ridgeY - 0.16, sz}, [3]float64{0.30, 0.26, 0.13}, side*0.18, 0, 0)
		bs.paprika.AddOrientedBox([3]float64{-0.18, ridgeY - 0.08, sz + side*0.05}, [3]float64{0.28, 0.09, 0.04}, side*0.18, 0, 0)
		bs.brass.AddSphere([3]float64{-0.18, ridgeY - 0.11, sz + side*0.08}, 0.018, 0.018, 0.018, 4, 6)
	}

	// Coiled hemp bridle rope + brass camel bells hanging on right beam end.
	bs.burlap.AddTorus([3]float64{hw + 0.06, ridgeY - 0.10, 0}, 0.10, 0.022, 12, 5, 0, math.Pi*0.5, 0)
	for k := range 2 {
		by := ridgeY - 0.18 - float64(k)*0.07
		bs.brass.AddCylinder(hw+0.06, by, 0.05+float64(k)*0.03, 0.034, 0.018, 0.058, 8, true, true)
	}

	// Lower shelf props: small spice sack, terracotta water flask, and glowing brass camp lantern.
	crvnAddSpiceSack(bs, -0.26, 0.29, 0.02, 0.62, true, rng)
	crvnAddBrassLantern(bs, 0.28, 0.29, 0.04, 0.85, false)
}

// -----------------------------------------------------------------------------
// Preset 7: carpet-divan (Low Nomadic Majlis Lounge Divan with Kilim Rugs,
// Silk Mattresses, Bolsters, Octagonal Brass Tea Table & Glowing Lantern)
// -----------------------------------------------------------------------------

func crvnBuildCarpetDivan(bs *crvnBuilderSet, w, d, h float64, rng *crvnRNG) {
	// Large richly patterned base kilim carpet.
	crvnAddKilimRug(bs, 0, 0, 0, w, d, 0)

	// U-shaped low carved cedar majlis platform + plush silk seat mattresses.
	platH := 0.16
	seatH := 0.14
	backH := h - platH - seatH
	hw := w * 0.44
	hd := d * 0.42
	wingD := 0.62

	// Rear main divan bench (-Z).
	bs.cedar.AddBox(-hw, 0.02, -hd, hw, platH, -hd+wingD)
	bs.silk.AddBox(-hw+0.03, platH, -hd+0.03, hw-0.03, platH+seatH, -hd+wingD-0.02)
	// Rear backrest rail + plush bolster pillows.
	bs.cedar.AddBox(-hw, platH, -hd, hw, platH+backH*0.68, -hd+0.07)
	for i := range 3 {
		bx := -hw*0.64 + float64(i)*hw*0.64
		bs.kilim.AddOrientedBox([3]float64{bx, platH + seatH + backH*0.36, -hd + 0.17}, [3]float64{hw * 0.56, backH * 0.68, 0.16}, -0.14, 0, 0)
		bs.saffron.AddSphere([3]float64{bx, platH + seatH + backH*0.36, -hd + 0.25}, 0.04, 0.04, 0.025, 4, 8)
	}

	// Left and right lounge wing benches.
	for _, side := range []float64{-1, 1} {
		x0, x1 := side*(hw-wingD), side*hw
		if x0 > x1 {
			x0, x1 = x1, x0
		}
		bs.cedar.AddBox(x0, 0.02, -hd+wingD, x1, platH, hd*0.58)
		bs.silk.AddBox(x0+0.03, platH, -hd+wingD, x1-0.03, platH+seatH, hd*0.58-0.03)
		// Cylindrical silk bolster pillow along outer armrest.
		armX := side * (hw - 0.14)
		bs.paprika.AddCylinderBetween(
			[3]float64{armX, platH + seatH + 0.09, -hd + wingD + 0.08},
			[3]float64{armX, platH + seatH + 0.09, hd*0.58 - 0.10},
			0.10, 0.10, 12, true, true,
		)
		bs.brass.AddSphere([3]float64{armX, platH + seatH + 0.09, hd*0.58 - 0.09}, 0.036, 0.036, 0.024, 5, 8)
	}

	// Extra scatter cushions on the rug corners.
	crvnAddFloorCushion(bs, -0.58, 0.022, hd*0.52, 0.26, 0.10, 0.24, rng.RangeF(-0.4, 0.4), true)
	crvnAddFloorCushion(bs, 0.62, 0.022, hd*0.48, 0.25, 0.10, 0.25, rng.RangeF(-0.4, 0.4), false)

	// Low octagonal hammered brass tea tray table in the center.
	tblZ := 0.22
	tblH := 0.34
	tblR := 0.42
	// Folding cedar X-legs under tray.
	for i := range 4 {
		ang := math.Pi*0.25 + 2.0*math.Pi*float64(i)/4.0
		bs.cedar.AddCylinderBetween(
			[3]float64{tblR * 0.72 * math.Cos(ang), 0.02, tblZ + tblR*0.72*math.Sin(ang)},
			[3]float64{-tblR * 0.56 * math.Cos(ang), tblH, tblZ - tblR*0.56*math.Sin(ang)},
			0.020, 0.018, 6, true, true,
		)
	}
	// Hammered brass octagonal tray top with raised rim.
	bs.brass.AddCylinder(0, tblH, tblZ, tblR, tblR*1.04, 0.028, 8, true, true)
	bs.brass.AddTorus([3]float64{0, tblH + 0.032, tblZ}, tblR*1.02, 0.014, 16, 5, 0, 0, 0)

	// Tea service on tray: brass teapot, two oasis-glass tea cups, saffron sweet bowl, and glowing lantern.
	crvnAddBrassTeapot(bs, -0.14, tblH+0.028, tblZ-0.06, 0.88, rng.RangeF(-0.4, 0.5))
	for _, offset := range [][2]float64{{0.08, 0.14}, {0.20, 0.06}} {
		gx, gz := offset[0], tblZ+offset[1]
		bs.brass.AddCylinder(gx, tblH+0.028, gz, 0.038, 0.038, 0.008, 10, true, true)
		bs.water.AddCylinder(gx, tblH+0.036, gz, 0.026, 0.030, 0.078, 10, true, false)
	}
	// Saffron & paprika sweetmeats dish.
	bs.brass.AddCylinder(-0.12, tblH+0.028, tblZ+0.16, 0.065, 0.085, 0.026, 10, true, true)
	bs.saffron.AddSphere([3]float64{-0.12, tblH + 0.056, tblZ + 0.16}, 0.062, 0.034, 0.062, 5, 8)

	// Warm brass table lantern illuminating the divan.
	crvnAddBrassLantern(bs, 0.16, tblH+0.028, tblZ-0.14, 0.72, false)
}

// -----------------------------------------------------------------------------
// Preset 8: caravan-camp (Assembled Silk-Road Desert Caravan Camp & Oasis Bazaar)
// -----------------------------------------------------------------------------

func crvnBuildCaravanCamp(bs *crvnBuilderSet, w, d, h float64, rng *crvnRNG) {
	_ = h
	// Compacted desert sandstone & sand camp plaza pad resting flush at y = 0.
	padH := 0.08
	bs.sandstone.AddBox(-w*0.5, 0, -d*0.5, w*0.5, padH, d*0.5)
	// Decorative sandstone border curbing stones along front edge.
	for i := -4; i <= 4; i++ {
		bs.sandstone.AddBox(float64(i)*1.05-0.42, padH, d*0.5-0.22, float64(i)*1.05+0.42, padH+0.07, d*0.5)
	}

	// 1. Royal silk pavilion tent at back-center.
	var pav crvnBuilderSet
	crvnBuildSilkPavilion(&pav, 4.20, 3.80, 3.25, rng)
	crvnAppendSet(bs, &pav, [3]float64{-0.20, padH, -2.05}, 0, 0.04, 0, 0.98)

	// 2. Carpet divan lounge tucked beneath/in front of the pavilion opening.
	var divan crvnBuilderSet
	crvnBuildCarpetDivan(&divan, 2.65, 2.05, 0.92, rng)
	crvnAppendSet(bs, &divan, [3]float64{-0.20, padH, -1.60}, 0, 0.02, 0, 0.86)

	// 3. Central hammered brass fire brazier & lantern post in the courtyard.
	var brazier crvnBuilderSet
	crvnBuildBrassBrazier(&brazier, 1.35, 1.25, 2.15, rng)
	crvnAppendSet(bs, &brazier, [3]float64{0.15, padH, 1.55}, 0, 0.35, 0, 1.00)

	// 4. Merchant spice cart parked on the right flank.
	var cart crvnBuilderSet
	crvnBuildSpiceCart(&cart, 2.45, 1.55, 2.15, rng)
	crvnAppendSet(bs, &cart, [3]float64{3.25, padH, 0.85}, 0, -0.52, 0, 0.96)

	// 5. Desert oasis well on the left flank.
	var well crvnBuilderSet
	crvnBuildOasisWell(&well, 2.10, 2.10, 2.55, rng)
	crvnAppendSet(bs, &well, [3]float64{-3.55, padH, 1.25}, 0, 0.42, 0, 0.95)

	// 6. Upright carpet weaving loom on the far back-right.
	var loom crvnBuilderSet
	crvnBuildRugLoom(&loom, 1.90, 1.15, 2.10, rng)
	crvnAppendSet(bs, &loom, [3]float64{3.40, padH, -2.35}, 0, -0.45, 0, 0.94)

	// 7. Camel saddle rack on the back-left.
	var rack crvnBuilderSet
	crvnBuildCamelSaddleRack(&rack, 1.45, 0.92, 1.42, rng)
	crvnAppendSet(bs, &rack, [3]float64{-3.55, padH, -1.85}, 0, 0.65, 0, 0.96)

	// Extra bazaar cluster: spice sacks and terracotta water amphorae near the cart & well.
	crvnAddSpiceSack(bs, 2.05, padH, 2.25, 0.95, true, rng)
	crvnAddSpiceSack(bs, 2.48, padH, 2.42, 0.88, false, rng)
	crvnAddAmphora(bs, -2.15, padH, 2.45, 0.95)
	crvnAddKilimRug(bs, 0.15, padH, 2.95, 2.20, 1.35, rng.RangeF(-0.08, 0.08))
}

// -----------------------------------------------------------------------------
// Companion NSGo Game v4 .scene.yaml builder with Silk-Road desert lighting
// -----------------------------------------------------------------------------

// BuildCaravanSceneDoc builds an NSGo Game v4 SceneDoc showcasing the
// generated Silk-Road caravan prop GLB asset under style-matched desert lighting.
func BuildCaravanSceneDoc(glbRelPath string, report CaravanReport) *sceneformat.SceneDoc {
	cx := 0.5 * (report.Bounds.Min[0] + report.Bounds.Max[0])
	cy := 0.5 * (report.Bounds.Min[1] + report.Bounds.Max[1])
	cz := 0.5 * (report.Bounds.Min[2] + report.Bounds.Max[2])

	spanX := max(1.0, report.Bounds.Max[0]-report.Bounds.Min[0])
	spanY := max(1.0, report.Bounds.Max[1]-report.Bounds.Min[1])
	spanZ := max(1.0, report.Bounds.Max[2]-report.Bounds.Min[2])
	radius := 0.5 * math.Sqrt(spanX*spanX+spanY*spanY+spanZ*spanZ)
	dist := max(2.4, radius*2.45)

	az := 0.44
	el := 0.22
	camX := cx + dist*math.Sin(az)*math.Cos(el)
	camY := max(0.90, cy+dist*math.Sin(el))
	camZ := cz + dist*math.Cos(az)*math.Cos(el)
	camPitch, camYaw := crvnLookAtEuler(camX, camY, camZ, cx, cy, cz)

	_, pal, err := crvnResolveStyle(report.Style)
	if err != nil {
		_, pal, _ = crvnResolveStyle(DefaultCaravanStyle)
	}

	fov := float32(45)
	near := float32(0.05)
	far := float32(max(220.0, dist*14.0))

	ambInt := pal.ambientInt
	iblInt := pal.iblInt
	keyInt := pal.keyIntensity
	fillInt := pal.fillIntensity
	expVal := float32(1.06)
	fogMaxOp := float32(0.28)

	modelID := "caravan_" + strings.ReplaceAll(report.Type, "-", "_")

	objects := []sceneformat.ObjectDoc{
		{
			ID:   "hero_cam",
			Name: "Hero Camera",
			X:    crvnRoundF32(camX),
			Y:    crvnRoundF32(camY),
			PosZ: crvnRoundF32(camZ),
			RotX: crvnRoundF32(camPitch),
			RotY: crvnRoundF32(camYaw),
			Camera: &sceneformat.Camera3DDoc{
				FOV:     &fov,
				Near:    &near,
				Far:     &far,
				Current: true,
			},
		},
		{
			ID:   "caravan_desert_sun",
			Name: "Silk-Road Desert Key Light",
			X:    crvnRoundF32(cx - dist*0.52),
			Y:    crvnRoundF32(cy + dist*1.12),
			PosZ: crvnRoundF32(cz + dist*0.54),
			RotX: -0.62,
			RotY: -0.52,
			Light: &sceneformat.LightDoc{
				Kind:      sceneformat.LightDirectional,
				Color:     pal.keyHex,
				Intensity: &keyInt,
				Shadows:   true,
			},
		},
		{
			ID:   "caravan_lantern_fill",
			Name: "Caravan Warm Lantern Fill",
			X:    crvnRoundF32(cx + spanX*0.55),
			Y:    crvnRoundF32(max(1.2, spanY*0.78)),
			PosZ: crvnRoundF32(cz + spanZ*0.48),
			Light: &sceneformat.LightDoc{
				Kind:      sceneformat.LightPoint,
				Color:     pal.fillHex,
				Intensity: &fillInt,
				Range:     crvnRoundF32(max(12.0, radius*4.8)),
			},
		},
		{
			ID:    modelID,
			Name:  "Caravan " + report.Type,
			Model: glbRelPath,
		},
	}

	return &sceneformat.SceneDoc{
		Version: sceneformat.CurrentVersion,
		Name:    "Caravan - " + report.Type,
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
				Color:         pal.fogColor,
				Density:       pal.fogDensity,
				MaxOpacity:    &fogMaxOp,
				HeightEnabled: true,
				HeightBase:    0,
				HeightFalloff: 0.12,
				HeightDensity: pal.fogDensity,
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

// BuildCaravanSceneYAML builds, validates, and encodes the companion NSGo Game
// v4 `.scene.yaml` for a generated Silk-Road caravan asset.
func BuildCaravanSceneYAML(glbRelPath string, report CaravanReport) ([]byte, error) {
	doc := BuildCaravanSceneDoc(glbRelPath, report)
	if err := sceneformat.Validate(doc); err != nil {
		return nil, fmt.Errorf("scene: validate caravan scene: %w", err)
	}
	raw, err := sceneformat.Encode(doc)
	if err != nil {
		return nil, fmt.Errorf("scene: encode caravan scene: %w", err)
	}
	return raw, nil
}

func crvnLookAtEuler(cx, cy, cz, tx, ty, tz float64) (pitch, yaw float64) {
	dx, dy, dz := tx-cx, ty-cy, tz-cz
	dist := math.Sqrt(dx*dx + dy*dy + dz*dz)
	if dist < 1e-9 {
		return 0, 0
	}
	ux, uy, uz := dx/dist, dy/dist, dz/dist
	pitch = math.Asin(crvnClamp(uy, -1, 1))
	yaw = math.Atan2(-ux, -uz)
	return pitch, yaw
}

func crvnRoundF32(v float64) float32 {
	r := math.Round(v*10000) / 10000
	if r == 0 {
		return 0
	}
	return float32(r)
}
