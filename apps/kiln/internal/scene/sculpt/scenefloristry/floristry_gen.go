package scenefloristry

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

// Supported procedural boutique flower shop & florist atelier prop presets for BuildFloristry.
const (
	FloristryTypeBloomStand      = "bloom-stand"
	FloristryTypeFloralCooler    = "floral-cooler"
	FloristryTypeWrappingCounter = "wrapping-counter"
	FloristryTypeFlowerCart      = "flower-cart"
	FloristryTypePottingBench    = "potting-bench"
	FloristryTypeRibbonRack      = "ribbon-rack"
	FloristryTypeArchTrellis     = "arch-trellis"
	FloristryTypeFloristBoutique = "florist-boutique"
)

// Supported material and lighting styles for BuildFloristry.
const (
	FloristryStyleParisianPastel  = "parisian-pastel"
	FloristryStyleProvenceSage    = "provence-sage"
	FloristryStyleTerracottaBloom = "terracotta-bloom"
	FloristryStyleMidnightOrchid  = "midnight-orchid"
)

// Defaults for procedural floristry asset generation.
const (
	DefaultFloristryType  = FloristryTypeBloomStand
	DefaultFloristryStyle = FloristryStyleParisianPastel
	DefaultFloristrySeed  = int64(1)
)

// FloristryTypes returns all 8 supported floristry prop presets in canonical order.
func FloristryTypes() []string {
	return []string{
		FloristryTypeBloomStand,
		FloristryTypeFloralCooler,
		FloristryTypeWrappingCounter,
		FloristryTypeFlowerCart,
		FloristryTypePottingBench,
		FloristryTypeRibbonRack,
		FloristryTypeArchTrellis,
		FloristryTypeFloristBoutique,
	}
}

// FloristryStyles returns all 4 supported floristry styles in canonical order.
func FloristryStyles() []string {
	return []string{
		FloristryStyleParisianPastel,
		FloristryStyleProvenceSage,
		FloristryStyleTerracottaBloom,
		FloristryStyleMidnightOrchid,
	}
}

// FloristryOptions configures procedural boutique flower shop prop generation.
// Generated assets rest flush on y = 0 with deterministic geometry, clean UVs,
// outward unit normals, tangents, and multi-material PBR slots.
type FloristryOptions struct {
	Type   string  `json:"type,omitempty"`
	Style  string  `json:"style,omitempty"`
	Width  float64 `json:"width,omitempty"`
	Depth  float64 `json:"depth,omitempty"`
	Height float64 `json:"height,omitempty"`
	Seed   int64   `json:"seed,omitempty"`
}

// FloristryReport summarizes a generated procedural floristry prop asset.
type FloristryReport struct {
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

type flrsDefaults struct {
	Width  float64 `json:"-" yaml:"-" xml:"-"`
	Depth  float64 `json:"-" yaml:"-" xml:"-"`
	Height float64 `json:"-" yaml:"-" xml:"-"`
}

func flrsDefaultDims(preset string) (flrsDefaults, bool) {
	switch preset {
	case FloristryTypeBloomStand:
		return flrsDefaults{Width: 1.95, Depth: 1.05, Height: 1.72}, true
	case FloristryTypeFloralCooler:
		return flrsDefaults{Width: 2.20, Depth: 0.96, Height: 2.38}, true
	case FloristryTypeWrappingCounter:
		return flrsDefaults{Width: 2.15, Depth: 0.92, Height: 1.48}, true
	case FloristryTypeFlowerCart:
		return flrsDefaults{Width: 1.85, Depth: 1.02, Height: 2.18}, true
	case FloristryTypePottingBench:
		return flrsDefaults{Width: 1.78, Depth: 0.84, Height: 1.82}, true
	case FloristryTypeRibbonRack:
		return flrsDefaults{Width: 1.18, Depth: 0.56, Height: 1.86}, true
	case FloristryTypeArchTrellis:
		return flrsDefaults{Width: 2.30, Depth: 0.78, Height: 2.58}, true
	case FloristryTypeFloristBoutique:
		return flrsDefaults{Width: 7.80, Depth: 6.20, Height: 3.30}, true
	default:
		return flrsDefaults{}, false
	}
}

type flrsStyleSpec struct {
	pineRGB       [3]float32
	pineRough     float32
	zincRGB       [3]float32
	zincRough     float32
	glassRGB      [3]float32
	foliageRGB    [3]float32
	roseRGB       [3]float32
	lavenderRGB   [3]float32
	sunflowerRGB  [3]float32
	kraftRGB      [3]float32
	ceramicRGB    [3]float32
	ceramicRough  float32
	brassRGB      [3]float32
	brassRough    float32
	slateRGB      [3]float32
	warmLEDRGB    [3]float32
	warmLEDGain   float32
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

func flrsResolveStyle(name string) (string, flrsStyleSpec, error) {
	s := strings.ToLower(strings.TrimSpace(name))
	if s == "" {
		s = DefaultFloristryStyle
	}
	switch s {
	case FloristryStyleParisianPastel:
		return s, flrsStyleSpec{
			pineRGB:       [3]float32{0.89, 0.85, 0.79},
			pineRough:     0.60,
			zincRGB:       [3]float32{0.68, 0.72, 0.75},
			zincRough:     0.34,
			glassRGB:      [3]float32{0.84, 0.94, 0.92},
			foliageRGB:    [3]float32{0.25, 0.50, 0.30},
			roseRGB:       [3]float32{0.91, 0.44, 0.54},
			lavenderRGB:   [3]float32{0.60, 0.46, 0.82},
			sunflowerRGB:  [3]float32{0.96, 0.77, 0.22},
			kraftRGB:      [3]float32{0.73, 0.58, 0.41},
			ceramicRGB:    [3]float32{0.93, 0.90, 0.86},
			ceramicRough:  0.18,
			brassRGB:      [3]float32{0.85, 0.69, 0.36},
			brassRough:    0.24,
			slateRGB:      [3]float32{0.18, 0.20, 0.22},
			warmLEDRGB:    [3]float32{1.00, 0.91, 0.72},
			warmLEDGain:   3.6,
			skyZenith:     "#8eb4d6",
			skyHorizon:    "#f2e6dc",
			skyGround:     "#c7baae",
			fogColor:      "#ece2d8",
			keyHex:        "#fff5e6",
			fillHex:       "#ffd8b8",
			ambientHex:    "#cfc4b8",
			keyIntensity:  2.40,
			fillIntensity: 1.05,
			ambientInt:    0.58,
			iblInt:        0.72,
			fogDensity:    0.0014,
		}, nil
	case FloristryStyleProvenceSage:
		return s, flrsStyleSpec{
			pineRGB:       [3]float32{0.58, 0.67, 0.57},
			pineRough:     0.64,
			zincRGB:       [3]float32{0.61, 0.65, 0.66},
			zincRough:     0.38,
			glassRGB:      [3]float32{0.80, 0.92, 0.88},
			foliageRGB:    [3]float32{0.22, 0.44, 0.27},
			roseRGB:       [3]float32{0.86, 0.34, 0.40},
			lavenderRGB:   [3]float32{0.46, 0.31, 0.74},
			sunflowerRGB:  [3]float32{0.94, 0.72, 0.16},
			kraftRGB:      [3]float32{0.68, 0.54, 0.37},
			ceramicRGB:    [3]float32{0.84, 0.87, 0.82},
			ceramicRough:  0.22,
			brassRGB:      [3]float32{0.78, 0.61, 0.29},
			brassRough:    0.28,
			slateRGB:      [3]float32{0.19, 0.22, 0.20},
			warmLEDRGB:    [3]float32{1.00, 0.87, 0.60},
			warmLEDGain:   3.9,
			skyZenith:     "#6f9ec4",
			skyHorizon:    "#e8e4d0",
			skyGround:     "#a8a68e",
			fogColor:      "#dfe0cf",
			keyHex:        "#fff1d4",
			fillHex:       "#d8e6c8",
			ambientHex:    "#aeb8a2",
			keyIntensity:  2.55,
			fillIntensity: 0.98,
			ambientInt:    0.54,
			iblInt:        0.68,
			fogDensity:    0.0016,
		}, nil
	case FloristryStyleTerracottaBloom:
		return s, flrsStyleSpec{
			pineRGB:       [3]float32{0.66, 0.46, 0.31},
			pineRough:     0.62,
			zincRGB:       [3]float32{0.56, 0.58, 0.60},
			zincRough:     0.36,
			glassRGB:      [3]float32{0.88, 0.92, 0.84},
			foliageRGB:    [3]float32{0.28, 0.46, 0.20},
			roseRGB:       [3]float32{0.84, 0.24, 0.20},
			lavenderRGB:   [3]float32{0.64, 0.38, 0.68},
			sunflowerRGB:  [3]float32{0.98, 0.68, 0.14},
			kraftRGB:      [3]float32{0.76, 0.58, 0.38},
			ceramicRGB:    [3]float32{0.76, 0.39, 0.25},
			ceramicRough:  0.34,
			brassRGB:      [3]float32{0.88, 0.58, 0.28},
			brassRough:    0.22,
			slateRGB:      [3]float32{0.21, 0.18, 0.16},
			warmLEDRGB:    [3]float32{1.00, 0.80, 0.48},
			warmLEDGain:   4.2,
			skyZenith:     "#5f88b4",
			skyHorizon:    "#f0ccb0",
			skyGround:     "#a87b5e",
			fogColor:      "#e5c8b0",
			keyHex:        "#ffe5be",
			fillHex:       "#ffae74",
			ambientHex:    "#bfa088",
			keyIntensity:  2.60,
			fillIntensity: 1.15,
			ambientInt:    0.50,
			iblInt:        0.64,
			fogDensity:    0.0018,
		}, nil
	case FloristryStyleMidnightOrchid:
		return s, flrsStyleSpec{
			pineRGB:       [3]float32{0.20, 0.22, 0.28},
			pineRough:     0.46,
			zincRGB:       [3]float32{0.44, 0.47, 0.53},
			zincRough:     0.28,
			glassRGB:      [3]float32{0.72, 0.84, 0.94},
			foliageRGB:    [3]float32{0.15, 0.38, 0.28},
			roseRGB:       [3]float32{0.82, 0.16, 0.46},
			lavenderRGB:   [3]float32{0.58, 0.28, 0.92},
			sunflowerRGB:  [3]float32{0.95, 0.80, 0.34},
			kraftRGB:      [3]float32{0.56, 0.44, 0.32},
			ceramicRGB:    [3]float32{0.24, 0.26, 0.34},
			ceramicRough:  0.14,
			brassRGB:      [3]float32{0.92, 0.74, 0.32},
			brassRough:    0.18,
			slateRGB:      [3]float32{0.11, 0.12, 0.15},
			warmLEDRGB:    [3]float32{1.00, 0.88, 0.66},
			warmLEDGain:   4.8,
			skyZenith:     "#121626",
			skyHorizon:    "#2d2a44",
			skyGround:     "#101018",
			fogColor:      "#1d1c2e",
			keyHex:        "#ffe8c8",
			fillHex:       "#c296ff",
			ambientHex:    "#3d3a54",
			keyIntensity:  2.25,
			fillIntensity: 1.30,
			ambientInt:    0.38,
			iblInt:        0.54,
			fogDensity:    0.0022,
		}, nil
	default:
		return "", flrsStyleSpec{}, fmt.Errorf("scene: unsupported floristry style %q (want one of: %s)", name, strings.Join(FloristryStyles(), ", "))
	}
}

type flrsResolvedOpts struct {
	preset  string
	style   string
	palette flrsStyleSpec
	width   float64
	depth   float64
	height  float64
	defDims flrsDefaults
	seed    int64
}

func flrsIsPosFinite(v float64) bool {
	return !math.IsNaN(v) && !math.IsInf(v, 0) && v > 0
}

func flrsResolveOptions(opts FloristryOptions) (flrsResolvedOpts, error) {
	preset := strings.ToLower(strings.TrimSpace(opts.Type))
	if preset == "" {
		preset = DefaultFloristryType
	}
	defs, ok := flrsDefaultDims(preset)
	if !ok {
		return flrsResolvedOpts{}, fmt.Errorf("scene: unsupported floristry type %q (want one of: %s)", opts.Type, strings.Join(FloristryTypes(), ", "))
	}

	styleName, pal, err := flrsResolveStyle(opts.Style)
	if err != nil {
		return flrsResolvedOpts{}, err
	}

	w := opts.Width
	if w == 0 {
		w = defs.Width
	} else if !flrsIsPosFinite(w) {
		return flrsResolvedOpts{}, fmt.Errorf("scene: floristry width must be positive, got %v", opts.Width)
	}

	d := opts.Depth
	if d == 0 {
		d = defs.Depth
	} else if !flrsIsPosFinite(d) {
		return flrsResolvedOpts{}, fmt.Errorf("scene: floristry depth must be positive, got %v", opts.Depth)
	}

	h := opts.Height
	if h == 0 {
		h = defs.Height
	} else if !flrsIsPosFinite(h) {
		return flrsResolvedOpts{}, fmt.Errorf("scene: floristry height must be positive, got %v", opts.Height)
	}

	seed := opts.Seed
	if seed == 0 {
		seed = DefaultFloristrySeed
	}

	return flrsResolvedOpts{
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

// flrsRNG is a deterministic xorshift64* PRNG for floristry prop generation.
type flrsRNG struct {
	state uint64
}

func flrsNewRNG(seed int64) *flrsRNG {
	s := uint64(seed) ^ 0x464c5253424c4f4d
	if s == 0 {
		s = 0x9e3779b97f4a7c15
	}
	r := &flrsRNG{state: s}
	r.NextU64()
	r.NextU64()
	return r
}

func (r *flrsRNG) NextU64() uint64 {
	x := r.state
	x ^= x >> 12
	x ^= x << 25
	x ^= x >> 27
	r.state = x
	return x * 0x2545f4914f6cdd1d
}

func (r *flrsRNG) Unit() float64 {
	return float64(r.NextU64()>>11) / float64(uint64(1)<<53)
}

func (r *flrsRNG) RangeF(lo, hi float64) float64 {
	return lo + r.Unit()*(hi-lo)
}

func (r *flrsRNG) IntN(n int) int {
	if n <= 1 {
		return 0
	}
	return int(r.NextU64() % uint64(n))
}

// flrsMeshBuilder accumulates geometry for one PBR material slot.
type flrsMeshBuilder struct {
	Pos []math3d.Vec3 `json:"-" yaml:"-" xml:"-"`
	Nrm []math3d.Vec3 `json:"-" yaml:"-" xml:"-"`
	Uv  []math3d.Vec2 `json:"-" yaml:"-" xml:"-"`
	Idx []uint32      `json:"-" yaml:"-" xml:"-"`
}

type flrsBuilderSet struct {
	pine      flrsMeshBuilder
	zinc      flrsMeshBuilder
	glass     flrsMeshBuilder
	foliage   flrsMeshBuilder
	rose      flrsMeshBuilder
	lavender  flrsMeshBuilder
	sunflower flrsMeshBuilder
	kraft     flrsMeshBuilder
	ceramic   flrsMeshBuilder
	brass     flrsMeshBuilder
	slate     flrsMeshBuilder
	warmLED   flrsMeshBuilder
}

func (bs *flrsBuilderSet) AllBuilders() []*flrsMeshBuilder {
	return []*flrsMeshBuilder{
		&bs.pine,
		&bs.zinc,
		&bs.glass,
		&bs.foliage,
		&bs.rose,
		&bs.lavender,
		&bs.sunflower,
		&bs.kraft,
		&bs.ceramic,
		&bs.brass,
		&bs.slate,
		&bs.warmLED,
	}
}

func flrsClamp(v, lo, hi float64) float64 {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

func flrsVecAdd(a, b [3]float64) [3]float64 {
	return [3]float64{a[0] + b[0], a[1] + b[1], a[2] + b[2]}
}

func flrsVecSub(a, b [3]float64) [3]float64 {
	return [3]float64{a[0] - b[0], a[1] - b[1], a[2] - b[2]}
}

func flrsVecScale(a [3]float64, s float64) [3]float64 {
	return [3]float64{a[0] * s, a[1] * s, a[2] * s}
}

func flrsVecDot(a, b [3]float64) float64 {
	return a[0]*b[0] + a[1]*b[1] + a[2]*b[2]
}

func flrsVecCross(a, b [3]float64) [3]float64 {
	return [3]float64{
		a[1]*b[2] - a[2]*b[1],
		a[2]*b[0] - a[0]*b[2],
		a[0]*b[1] - a[1]*b[0],
	}
}

func flrsVecLen(a [3]float64) float64 {
	return math.Sqrt(a[0]*a[0] + a[1]*a[1] + a[2]*a[2])
}

func flrsVecNorm(a [3]float64) [3]float64 {
	l := flrsVecLen(a)
	if l < 1e-12 {
		return [3]float64{0, 1, 0}
	}
	return [3]float64{a[0] / l, a[1] / l, a[2] / l}
}

func flrsToVec3(v [3]float64) math3d.Vec3 {
	return math3d.Vec3{X: float32(v[0]), Y: float32(v[1]), Z: float32(v[2])}
}

func flrsRotEuler(p [3]float64, rx, ry, rz float64) [3]float64 {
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

func flrsPlanarUV(p, n [3]float64, scale float64) math3d.Vec2 {
	ax, ay, az := math.Abs(n[0]), math.Abs(n[1]), math.Abs(n[2])
	if ay >= ax && ay >= az {
		return math3d.Vec2{X: float32(p[0] * scale), Y: float32(p[2] * scale)}
	}
	if ax >= az {
		return math3d.Vec2{X: float32(p[2] * scale), Y: float32(p[1] * scale)}
	}
	return math3d.Vec2{X: float32(p[0] * scale), Y: float32(p[1] * scale)}
}

func (b *flrsMeshBuilder) AddTri(a, c, d [3]float64, uvScale float64) {
	ab := flrsVecSub(c, a)
	ac := flrsVecSub(d, a)
	cr := flrsVecCross(ab, ac)
	if flrsVecLen(cr) < 1e-12 {
		return
	}
	n := flrsVecNorm(cr)
	base := uint32(len(b.Pos))
	nv := flrsToVec3(n)
	b.Pos = append(b.Pos, flrsToVec3(a), flrsToVec3(c), flrsToVec3(d))
	b.Nrm = append(b.Nrm, nv, nv, nv)
	b.Uv = append(b.Uv,
		flrsPlanarUV(a, n, uvScale),
		flrsPlanarUV(c, n, uvScale),
		flrsPlanarUV(d, n, uvScale),
	)
	b.Idx = append(b.Idx, base, base+1, base+2)
}

func (b *flrsMeshBuilder) AddQuad(a, c, d, e [3]float64, uvScale float64) {
	ab := flrsVecSub(c, a)
	ad := flrsVecSub(e, a)
	cr := flrsVecCross(ab, ad)
	if flrsVecLen(cr) < 1e-12 {
		cr = flrsVecCross(flrsVecSub(d, c), flrsVecSub(e, c))
		if flrsVecLen(cr) < 1e-12 {
			return
		}
	}
	n := flrsVecNorm(cr)
	base := uint32(len(b.Pos))
	nv := flrsToVec3(n)
	b.Pos = append(b.Pos, flrsToVec3(a), flrsToVec3(c), flrsToVec3(d), flrsToVec3(e))
	b.Nrm = append(b.Nrm, nv, nv, nv, nv)
	b.Uv = append(b.Uv,
		flrsPlanarUV(a, n, uvScale),
		flrsPlanarUV(c, n, uvScale),
		flrsPlanarUV(d, n, uvScale),
		flrsPlanarUV(e, n, uvScale),
	)
	b.Idx = append(b.Idx, base, base+1, base+2, base, base+2, base+3)
}

func (b *flrsMeshBuilder) AddBox(x0, y0, z0, x1, y1, z1 float64) {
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

func (b *flrsMeshBuilder) AddOrientedBox(center, size [3]float64, rx, ry, rz float64) {
	hx, hy, hz := size[0]*0.5, size[1]*0.5, size[2]*0.5
	if hx < 1e-6 || hy < 1e-6 || hz < 1e-6 {
		return
	}
	pt := func(lx, ly, lz float64) [3]float64 {
		return flrsVecAdd(center, flrsRotEuler([3]float64{lx, ly, lz}, rx, ry, rz))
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

func (b *flrsMeshBuilder) AddBeamBetween(a, c [3]float64, width, thickness float64) {
	dir := flrsVecSub(c, a)
	length := flrsVecLen(dir)
	if length < 1e-6 || width < 1e-6 || thickness < 1e-6 {
		return
	}
	axis := flrsVecScale(dir, 1.0/length)
	ref := [3]float64{0, 1, 0}
	if math.Abs(flrsVecDot(axis, ref)) > 0.96 {
		ref = [3]float64{1, 0, 0}
	}
	uAxis := flrsVecNorm(flrsVecCross(ref, axis))
	vAxis := flrsVecNorm(flrsVecCross(axis, uAxis))

	hu, hv := width*0.5, thickness*0.5
	pt := func(base [3]float64, su, sv float64) [3]float64 {
		return flrsVecAdd(base, flrsVecAdd(flrsVecScale(uAxis, su*hu), flrsVecScale(vAxis, sv*hv)))
	}
	a00 := pt(a, -1, -1)
	a10 := pt(a, 1, -1)
	a11 := pt(a, 1, 1)
	a01 := pt(a, -1, 1)
	c00 := pt(c, -1, -1)
	c10 := pt(c, 1, -1)
	c11 := pt(c, 1, 1)
	c01 := pt(c, -1, 1)

	b.AddQuad(a00, a10, c10, c00, 1.0)
	b.AddQuad(a10, a11, c11, c10, 1.0)
	b.AddQuad(a11, a01, c01, c11, 1.0)
	b.AddQuad(a01, a00, c00, c01, 1.0)
	b.AddQuad(a00, a01, a11, a10, 1.0)
	b.AddQuad(c00, c10, c11, c01, 1.0)
}

func (b *flrsMeshBuilder) AddCylinder(cx, y0, cz, rBot, rTop, height float64, segs int, capBot, capTop bool) {
	if height < 1e-6 || segs < 3 {
		return
	}
	y1 := y0 + height
	dr := rBot - rTop
	slopeLen := math.Sqrt(height*height + dr*dr)
	ny := 0.0
	nr := 1.0
	if slopeLen > 1e-9 {
		ny = dr / slopeLen
		nr = height / slopeLen
	}

	for i := range segs {
		a0 := 2.0 * math.Pi * float64(i) / float64(segs)
		a1 := 2.0 * math.Pi * float64(i+1) / float64(segs)
		c0, s0 := math.Cos(a0), math.Sin(a0)
		c1, s1 := math.Cos(a1), math.Sin(a1)

		p00 := [3]float64{cx + rBot*c0, y0, cz + rBot*s0}
		p10 := [3]float64{cx + rBot*c1, y0, cz + rBot*s1}
		p11 := [3]float64{cx + rTop*c1, y1, cz + rTop*s1}
		p01 := [3]float64{cx + rTop*c0, y1, cz + rTop*s0}

		n0 := flrsVecNorm([3]float64{c0 * nr, ny, s0 * nr})
		n1 := flrsVecNorm([3]float64{c1 * nr, ny, s1 * nr})
		u0 := float32(float64(i) / float64(segs))
		u1 := float32(float64(i+1) / float64(segs))
		v0 := float32(0)
		v1 := float32(height)

		if rBot > 1e-6 && rTop > 1e-6 {
			base := uint32(len(b.Pos))
			b.Pos = append(b.Pos, flrsToVec3(p00), flrsToVec3(p01), flrsToVec3(p11), flrsToVec3(p10))
			b.Nrm = append(b.Nrm, flrsToVec3(n0), flrsToVec3(n0), flrsToVec3(n1), flrsToVec3(n1))
			b.Uv = append(b.Uv,
				math3d.Vec2{X: u0, Y: v0},
				math3d.Vec2{X: u0, Y: v1},
				math3d.Vec2{X: u1, Y: v1},
				math3d.Vec2{X: u1, Y: v0},
			)
			b.Idx = append(b.Idx, base, base+1, base+2, base, base+2, base+3)
		} else if rBot > 1e-6 {
			b.AddTri(p00, p01, p10, 1.0)
		} else if rTop > 1e-6 {
			b.AddTri(p00, p01, p11, 1.0)
		}

		if capTop && rTop > 1e-6 {
			centerTop := [3]float64{cx, y1, cz}
			b.AddTri(centerTop, p11, p01, 1.0)
		}
		if capBot && rBot > 1e-6 {
			centerBot := [3]float64{cx, y0, cz}
			b.AddTri(centerBot, p00, p10, 1.0)
		}
	}
}

func (b *flrsMeshBuilder) AddCylinderBetween(a, c [3]float64, rBot, rTop float64, segs int, capBot, capTop bool) {
	dir := flrsVecSub(c, a)
	length := flrsVecLen(dir)
	if length < 1e-6 || segs < 3 {
		return
	}
	axis := flrsVecScale(dir, 1.0/length)
	ref := [3]float64{0, 1, 0}
	if math.Abs(flrsVecDot(axis, ref)) > 0.96 {
		ref = [3]float64{1, 0, 0}
	}
	uAxis := flrsVecNorm(flrsVecCross(ref, axis))
	vAxis := flrsVecNorm(flrsVecCross(axis, uAxis))

	dr := rBot - rTop
	slopeLen := math.Sqrt(length*length + dr*dr)
	na := 0.0
	nr := 1.0
	if slopeLen > 1e-9 {
		na = dr / slopeLen
		nr = length / slopeLen
	}

	ringPt := func(base [3]float64, r, ang float64) [3]float64 {
		ca, sa := math.Cos(ang), math.Sin(ang)
		return flrsVecAdd(base, flrsVecAdd(flrsVecScale(uAxis, r*ca), flrsVecScale(vAxis, r*sa)))
	}
	ringNrm := func(ang float64) [3]float64 {
		ca, sa := math.Cos(ang), math.Sin(ang)
		radial := flrsVecAdd(flrsVecScale(uAxis, ca*nr), flrsVecScale(vAxis, sa*nr))
		return flrsVecNorm(flrsVecAdd(radial, flrsVecScale(axis, na)))
	}

	for i := range segs {
		a0 := 2.0 * math.Pi * float64(i) / float64(segs)
		a1 := 2.0 * math.Pi * float64(i+1) / float64(segs)
		p00 := ringPt(a, rBot, a0)
		p10 := ringPt(a, rBot, a1)
		p11 := ringPt(c, rTop, a1)
		p01 := ringPt(c, rTop, a0)

		if rBot > 1e-6 && rTop > 1e-6 {
			n0 := ringNrm(a0)
			n1 := ringNrm(a1)
			u0 := float32(float64(i) / float64(segs))
			u1 := float32(float64(i+1) / float64(segs))
			base := uint32(len(b.Pos))
			b.Pos = append(b.Pos, flrsToVec3(p00), flrsToVec3(p10), flrsToVec3(p11), flrsToVec3(p01))
			b.Nrm = append(b.Nrm, flrsToVec3(n0), flrsToVec3(n1), flrsToVec3(n1), flrsToVec3(n0))
			b.Uv = append(b.Uv,
				math3d.Vec2{X: u0, Y: 0},
				math3d.Vec2{X: u1, Y: 0},
				math3d.Vec2{X: u1, Y: float32(length)},
				math3d.Vec2{X: u0, Y: float32(length)},
			)
			b.Idx = append(b.Idx, base, base+1, base+2, base, base+2, base+3)
		} else if rBot > 1e-6 {
			b.AddTri(p00, p10, c, 1.0)
		} else if rTop > 1e-6 {
			b.AddTri(a, p11, p01, 1.0)
		}

		if capTop && rTop > 1e-6 {
			b.AddTri(c, p01, p11, 1.0)
		}
		if capBot && rBot > 1e-6 {
			b.AddTri(a, p10, p00, 1.0)
		}
	}
}

func (b *flrsMeshBuilder) AddSphere(center [3]float64, rx, ry, rz float64, stacks, slices int) {
	if stacks < 3 || slices < 4 {
		return
	}
	pt := func(phi, theta float64) [3]float64 {
		sp, cp := math.Sin(phi), math.Cos(phi)
		st, ct := math.Sin(theta), math.Cos(theta)
		return [3]float64{
			center[0] + rx*sp*ct,
			center[1] + ry*cp,
			center[2] + rz*sp*st,
		}
	}
	nrm := func(phi, theta float64) [3]float64 {
		sp, cp := math.Sin(phi), math.Cos(phi)
		st, ct := math.Sin(theta), math.Cos(theta)
		return flrsVecNorm([3]float64{
			(sp * ct) / max(1e-6, rx),
			cp / max(1e-6, ry),
			(sp * st) / max(1e-6, rz),
		})
	}
	for i := range stacks {
		phi0 := math.Pi * float64(i) / float64(stacks)
		phi1 := math.Pi * float64(i+1) / float64(stacks)
		v0 := float32(float64(i) / float64(stacks))
		v1 := float32(float64(i+1) / float64(stacks))
		for j := range slices {
			th0 := 2.0 * math.Pi * float64(j) / float64(slices)
			th1 := 2.0 * math.Pi * float64(j+1) / float64(slices)
			u0 := float32(float64(j) / float64(slices))
			u1 := float32(float64(j+1) / float64(slices))

			p00 := pt(phi0, th0)
			p01 := pt(phi0, th1)
			p10 := pt(phi1, th0)
			p11 := pt(phi1, th1)

			if i == 0 {
				b.AddTri(p00, p11, p10, 1.0)
			} else if i == stacks-1 {
				b.AddTri(p00, p01, p10, 1.0)
			} else {
				base := uint32(len(b.Pos))
				b.Pos = append(b.Pos, flrsToVec3(p00), flrsToVec3(p01), flrsToVec3(p11), flrsToVec3(p10))
				b.Nrm = append(b.Nrm,
					flrsToVec3(nrm(phi0, th0)),
					flrsToVec3(nrm(phi0, th1)),
					flrsToVec3(nrm(phi1, th1)),
					flrsToVec3(nrm(phi1, th0)),
				)
				b.Uv = append(b.Uv,
					math3d.Vec2{X: u0, Y: v0},
					math3d.Vec2{X: u1, Y: v0},
					math3d.Vec2{X: u1, Y: v1},
					math3d.Vec2{X: u0, Y: v1},
				)
				b.Idx = append(b.Idx, base, base+1, base+2, base, base+2, base+3)
			}
		}
	}
}

func (b *flrsMeshBuilder) AddTorus(center [3]float64, majorR, minorR float64, majorSegs, minorSegs int, rx, ry, rz float64) {
	if majorSegs < 6 || minorSegs < 4 || majorR <= 0 || minorR <= 0 {
		return
	}
	ptAndNrm := func(u, v float64) ([3]float64, [3]float64) {
		cu, su := math.Cos(u), math.Sin(u)
		cv, sv := math.Cos(v), math.Sin(v)
		r := majorR + minorR*cv
		lp := [3]float64{r * cu, minorR * sv, r * su}
		ln := [3]float64{cv * cu, sv, cv * su}
		p := flrsVecAdd(center, flrsRotEuler(lp, rx, ry, rz))
		n := flrsVecNorm(flrsRotEuler(ln, rx, ry, rz))
		return p, n
	}
	for i := range majorSegs {
		u0 := 2.0 * math.Pi * float64(i) / float64(majorSegs)
		u1 := 2.0 * math.Pi * float64(i+1) / float64(majorSegs)
		tu0 := float32(float64(i) / float64(majorSegs))
		tu1 := float32(float64(i+1) / float64(majorSegs))
		for j := range minorSegs {
			v0 := 2.0 * math.Pi * float64(j) / float64(minorSegs)
			v1 := 2.0 * math.Pi * float64(j+1) / float64(minorSegs)
			tv0 := float32(float64(j) / float64(minorSegs))
			tv1 := float32(float64(j+1) / float64(minorSegs))

			p00, n00 := ptAndNrm(u0, v0)
			p10, n10 := ptAndNrm(u1, v0)
			p11, n11 := ptAndNrm(u1, v1)
			p01, n01 := ptAndNrm(u0, v1)

			base := uint32(len(b.Pos))
			b.Pos = append(b.Pos, flrsToVec3(p00), flrsToVec3(p01), flrsToVec3(p11), flrsToVec3(p10))
			b.Nrm = append(b.Nrm, flrsToVec3(n00), flrsToVec3(n01), flrsToVec3(n11), flrsToVec3(n10))
			b.Uv = append(b.Uv,
				math3d.Vec2{X: tu0, Y: tv0},
				math3d.Vec2{X: tu0, Y: tv1},
				math3d.Vec2{X: tu1, Y: tv1},
				math3d.Vec2{X: tu1, Y: tv0},
			)
			b.Idx = append(b.Idx, base, base+1, base+2, base, base+2, base+3)
		}
	}
}

func (b *flrsMeshBuilder) AddLathe(cx, y0, cz float64, profile [][2]float64, segs int, capBot, capTop bool) {
	if len(profile) < 2 || segs < 3 {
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

			n0 := flrsVecNorm([3]float64{c0 * nr, ny, s0 * nr})
			n1 := flrsVecNorm([3]float64{c1 * nr, ny, s1 * nr})
			u0 := float32(float64(i) / float64(segs))
			u1 := float32(float64(i+1) / float64(segs))
			v0 := float32(h0)
			v1 := float32(h1)

			if r0 > 1e-6 && r1 > 1e-6 {
				base := uint32(len(b.Pos))
				b.Pos = append(b.Pos, flrsToVec3(p00), flrsToVec3(p01), flrsToVec3(p11), flrsToVec3(p10))
				b.Nrm = append(b.Nrm, flrsToVec3(n0), flrsToVec3(n0), flrsToVec3(n1), flrsToVec3(n1))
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

func (b *flrsMeshBuilder) ScaleShift(sx, sy, sz, dy float64) {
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
		nn := flrsVecNorm([3]float64{
			float64(n.X) * invSX,
			float64(n.Y) * invSY,
			float64(n.Z) * invSZ,
		})
		b.Nrm[i] = flrsToVec3(nn)
	}
}

func flrsSetBoundsY(bs *flrsBuilderSet) (float64, float64) {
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

func flrsAppendBuilder(dst, src *flrsMeshBuilder, offset [3]float64, rx, ry, rz, scale float64) {
	if len(src.Pos) == 0 || len(src.Idx) == 0 {
		return
	}
	base := uint32(len(dst.Pos))
	for i := range src.Pos {
		p := [3]float64{float64(src.Pos[i].X) * scale, float64(src.Pos[i].Y) * scale, float64(src.Pos[i].Z) * scale}
		rp := flrsVecAdd(offset, flrsRotEuler(p, rx, ry, rz))
		n := [3]float64{float64(src.Nrm[i].X), float64(src.Nrm[i].Y), float64(src.Nrm[i].Z)}
		rn := flrsVecNorm(flrsRotEuler(n, rx, ry, rz))
		dst.Pos = append(dst.Pos, flrsToVec3(rp))
		dst.Nrm = append(dst.Nrm, flrsToVec3(rn))
		dst.Uv = append(dst.Uv, src.Uv[i])
	}
	for _, ix := range src.Idx {
		dst.Idx = append(dst.Idx, base+ix)
	}
}

func flrsAppendSet(dst, src *flrsBuilderSet, offset [3]float64, rx, ry, rz, scale float64) {
	dAll := dst.AllBuilders()
	sAll := src.AllBuilders()
	for i := range dAll {
		flrsAppendBuilder(dAll[i], sAll[i], offset, rx, ry, rz, scale)
	}
}

// -----------------------------------------------------------------------------
// Reusable floristry sub-props (blooms, zinc buckets, ceramic vases, watering
// cans, kraft wrapping rolls, ribbon spools, spoked wheels, chalkboards)
// -----------------------------------------------------------------------------

// flrsAddBloomHead builds a stylized rose (0), lavender spike (1), or sunflower (2).
func flrsAddBloomHead(bs *flrsBuilderSet, center [3]float64, radius float64, kind int, rng *flrsRNG) {
	switch kind % 3 {
	case 0:
		// Layered rose blossom with outer petal ring and tight center bud.
		bs.rose.AddSphere(center, radius*0.72, radius*0.64, radius*0.72, 5, 8)
		petals := 5
		baseAng := rng.RangeF(0, 2*math.Pi)
		for i := range petals {
			ang := baseAng + 2.0*math.Pi*float64(i)/float64(petals)
			off := [3]float64{
				math.Cos(ang) * radius * 0.56,
				radius * 0.08,
				math.Sin(ang) * radius * 0.56,
			}
			bs.rose.AddSphere(flrsVecAdd(center, off), radius*0.48, radius*0.44, radius*0.48, 4, 6)
		}
		// Calyx sepals underneath.
		bs.foliage.AddSphere([3]float64{center[0], center[1] - radius*0.52, center[2]}, radius*0.46, radius*0.22, radius*0.46, 4, 6)
	case 1:
		// Tapered lavender floret spike.
		for k := range 4 {
			t := float64(k) / 3.0
			r := radius * (0.58 - 0.24*t)
			y := center[1] + (t-0.35)*radius*1.9
			jx := rng.RangeF(-radius*0.08, radius*0.08)
			jz := rng.RangeF(-radius*0.08, radius*0.08)
			bs.lavender.AddSphere([3]float64{center[0] + jx, y, center[2] + jz}, r, r*0.85, r, 4, 6)
		}
	default:
		// Sunflower with dark seed disc ringed by golden petals.
		bs.slate.AddSphere(center, radius*0.52, radius*0.30, radius*0.52, 4, 8)
		petals := 8
		baseAng := rng.RangeF(0, 2*math.Pi)
		for i := range petals {
			ang := baseAng + 2.0*math.Pi*float64(i)/float64(petals)
			off := [3]float64{
				math.Cos(ang) * radius * 0.72,
				rng.RangeF(-radius*0.06, radius*0.06),
				math.Sin(ang) * radius * 0.72,
			}
			bs.sunflower.AddOrientedBox(flrsVecAdd(center, off), [3]float64{radius * 0.56, radius * 0.14, radius * 0.28}, 0, -ang, 0.12)
		}
	}
}

// flrsAddFlowerBucket builds a galvanized zinc florist bucket resting on y0,
// packed with stems, foliage leaves, and lush bloom clusters.
func flrsAddFlowerBucket(bs *flrsBuilderSet, cx, y0, cz, scale float64, kind int, rng *flrsRNG) {
	bh := 0.28 * scale
	rBot := 0.088 * scale
	rTop := 0.122 * scale
	bs.zinc.AddLathe(cx, y0, cz, [][2]float64{
		{rBot, 0},
		{rBot * 1.03, 0.02 * scale},
		{rTop * 0.96, bh - 0.022*scale},
		{rTop * 1.04, bh - 0.010*scale},
		{rTop, bh},
		{rTop * 0.95, bh},
		{rTop * 0.87, bh * 0.73},
		{0, bh * 0.73},
	}, 14, true, false)
	// Decorative mid-body bead ring and twin brass/zinc ear handles.
	bs.zinc.AddTorus([3]float64{cx, y0 + bh*0.64, cz}, rBot+(rTop-rBot)*0.64, 0.005*scale, 14, 5, 0, 0, 0)
	for _, s := range []float64{-1, 1} {
		bs.brass.AddTorus([3]float64{cx + s*(rTop+0.008*scale), y0 + bh*0.80, cz}, 0.018*scale, 0.004*scale, 10, 5, 0, math.Pi*0.5, 0)
	}
	// Dark water / floral foam disc inside bucket.
	bs.slate.AddCylinder(cx, y0+bh*0.72, cz, rTop*0.86, rTop*0.86, 0.014*scale, 12, false, true)

	// Stems, leaves, and blooms fanning out from the bucket.
	stems := 6
	for i := range stems {
		ang := 2.0*math.Pi*float64(i)/float64(stems) + rng.RangeF(-0.22, 0.22)
		spread := rng.RangeF(0.03, 0.105) * scale
		stemH := rng.RangeF(0.14, 0.24) * scale
		basePt := [3]float64{cx + math.Cos(ang)*rBot*0.42, y0 + bh*0.72, cz + math.Sin(ang)*rBot*0.42}
		tipPt := [3]float64{cx + math.Cos(ang)*spread, y0 + bh + stemH, cz + math.Sin(ang)*spread}
		bs.foliage.AddCylinderBetween(basePt, tipPt, 0.006*scale, 0.004*scale, 6, false, false)

		// Pair of foliage leaves along the upper stem.
		midPt := flrsVecScale(flrsVecAdd(basePt, tipPt), 0.5)
		midPt[1] += 0.02 * scale
		leafOff := [3]float64{math.Cos(ang+0.6) * 0.032 * scale, 0, math.Sin(ang+0.6) * 0.032 * scale}
		bs.foliage.AddOrientedBox(flrsVecAdd(midPt, leafOff), [3]float64{0.055 * scale, 0.008 * scale, 0.026 * scale}, 0.25, -ang, 0.35)

		flrsAddBloomHead(bs, tipPt, 0.044*scale, kind, rng)
	}
	// Central hero bloom slightly taller.
	centerTip := [3]float64{cx + rng.RangeF(-0.015, 0.015)*scale, y0 + bh + 0.23*scale, cz + rng.RangeF(-0.015, 0.015)*scale}
	bs.foliage.AddCylinderBetween([3]float64{cx, y0 + bh*0.72, cz}, centerTip, 0.007*scale, 0.005*scale, 6, false, false)
	flrsAddBloomHead(bs, centerTip, 0.052*scale, kind, rng)
}

// flrsAddCeramicVase builds a glazed ceramic vase resting on y0 with a mixed bouquet.
func flrsAddCeramicVase(bs *flrsBuilderSet, cx, y0, cz, scale float64, primaryKind int, rng *flrsRNG) {
	vh := 0.26 * scale
	bs.ceramic.AddLathe(cx, y0, cz, [][2]float64{
		{0.062 * scale, 0},
		{0.088 * scale, 0.05 * scale},
		{0.096 * scale, 0.12 * scale},
		{0.054 * scale, 0.20 * scale},
		{0.068 * scale, vh},
		{0.062 * scale, vh},
		{0.051 * scale, vh * 0.83},
		{0, vh * 0.83},
	}, 14, true, false)
	bs.slate.AddCylinder(cx, y0+vh*0.82, cz, 0.050*scale, 0.050*scale, 0.010*scale, 10, false, true)

	// Lush mixed bouquet emerging from the vase neck.
	for i := range 6 {
		ang := 2.0*math.Pi*float64(i)/6.0 + rng.RangeF(-0.20, 0.20)
		spread := rng.RangeF(0.04, 0.11) * scale
		stemH := rng.RangeF(0.12, 0.22) * scale
		basePt := [3]float64{cx, y0 + vh*0.80, cz}
		tipPt := [3]float64{cx + math.Cos(ang)*spread, y0 + vh + stemH, cz + math.Sin(ang)*spread}
		bs.foliage.AddCylinderBetween(basePt, tipPt, 0.005*scale, 0.004*scale, 6, false, false)
		k := primaryKind
		if i%3 == 2 {
			k = (primaryKind + 1) % 3
		}
		flrsAddBloomHead(bs, tipPt, 0.044*scale, k, rng)
	}
	// Decorative foliage collar around the vase rim.
	for i := range 5 {
		ang := 2.0*math.Pi*float64(i)/5.0 + 0.3
		lp := [3]float64{cx + math.Cos(ang)*0.078*scale, y0 + vh + 0.025*scale, cz + math.Sin(ang)*0.078*scale}
		bs.foliage.AddOrientedBox(lp, [3]float64{0.068 * scale, 0.010 * scale, 0.032 * scale}, 0.2, -ang, -0.35)
	}
}

// flrsAddWateringCan builds a brushed brass florist watering can resting on y0.
func flrsAddWateringCan(bs *flrsBuilderSet, cx, y0, cz, yaw, scale float64) {
	pt := func(lx, ly, lz float64) [3]float64 {
		r := flrsRotEuler([3]float64{lx * scale, ly * scale, lz * scale}, 0, yaw, 0)
		return [3]float64{cx + r[0], y0 + r[1], cz + r[2]}
	}
	// Tapered brass body.
	bs.brass.AddLathe(cx, y0, cz, [][2]float64{
		{0.088 * scale, 0},
		{0.092 * scale, 0.02 * scale},
		{0.074 * scale, 0.22 * scale},
		{0.078 * scale, 0.235 * scale},
	}, 14, true, true)
	// Long tapered gooseneck spout + flared sprinkler rose.
	spStart := pt(0.072, 0.055, 0)
	spEnd := pt(0.275, 0.235, 0)
	bs.brass.AddCylinderBetween(spStart, spEnd, 0.016*scale, 0.009*scale, 10, true, true)
	roseEnd := pt(0.305, 0.258, 0)
	bs.brass.AddCylinderBetween(spEnd, roseEnd, 0.010*scale, 0.032*scale, 12, true, true)
	// Rear & top curved handle struts.
	hBot := pt(-0.080, 0.055, 0)
	hMid := pt(-0.145, 0.165, 0)
	hTop := pt(-0.075, 0.255, 0)
	hFront := pt(0.045, 0.245, 0)
	bs.brass.AddCylinderBetween(hBot, hMid, 0.008*scale, 0.008*scale, 8, true, true)
	bs.brass.AddCylinderBetween(hMid, hTop, 0.008*scale, 0.008*scale, 8, true, true)
	bs.brass.AddCylinderBetween(hTop, hFront, 0.008*scale, 0.008*scale, 8, true, true)
}

// flrsAddKraftRoll builds a horizontal kraft wrapping paper roll along the X axis.
func flrsAddKraftRoll(bs *flrsBuilderSet, cx, cy, cz, length, radius float64) {
	a := [3]float64{cx - length*0.5, cy, cz}
	c := [3]float64{cx + length*0.5, cy, cz}
	bs.kraft.AddCylinderBetween(a, c, radius, radius, 14, true, true)
	// Dark cardboard inner core protruding slightly at both ends.
	aCore := [3]float64{cx - length*0.5 - 0.018, cy, cz}
	cCore := [3]float64{cx + length*0.5 + 0.018, cy, cz}
	bs.slate.AddCylinderBetween(aCore, cCore, radius*0.36, radius*0.36, 10, true, true)
	// Hanging loose paper flap.
	bs.kraft.AddBox(cx-length*0.46, cy-radius-0.06, cz+radius*0.86, cx+length*0.46, cy, cz+radius*0.92)
}

// flrsAddRibbonSpool builds a ribbon spool threaded along the X axis.
func flrsAddRibbonSpool(bs *flrsBuilderSet, cx, cy, cz, width, radius float64, colorKind int) {
	flangeW := 0.008
	// Left & right kraft spool flanges.
	bs.kraft.AddCylinderBetween(
		[3]float64{cx - width*0.5, cy, cz},
		[3]float64{cx - width*0.5 + flangeW, cy, cz},
		radius, radius, 12, true, true,
	)
	bs.kraft.AddCylinderBetween(
		[3]float64{cx + width*0.5 - flangeW, cy, cz},
		[3]float64{cx + width*0.5, cy, cz},
		radius, radius, 12, true, true,
	)
	// Satin ribbon body in one of the four vibrant colors.
	var rb *flrsMeshBuilder
	switch colorKind % 4 {
	case 0:
		rb = &bs.rose
	case 1:
		rb = &bs.lavender
	case 2:
		rb = &bs.sunflower
	default:
		rb = &bs.foliage
	}
	rb.AddCylinderBetween(
		[3]float64{cx - width*0.5 + flangeW, cy, cz},
		[3]float64{cx + width*0.5 - flangeW, cy, cz},
		radius*0.86, radius*0.86, 12, true, true,
	)
}

// flrsAddSpokedWheel builds a classic flower-cart wheel oriented in the XY plane
// with its axle along Z (resting on y = cy - radius).
func flrsAddSpokedWheel(bs *flrsBuilderSet, cx, cy, cz, radius, thickness float64, spokes int) {
	// Outer rubber/iron tire ring and pine wooden felloe.
	bs.slate.AddTorus([3]float64{cx, cy, cz}, radius-thickness*0.45, thickness*0.45, 20, 8, math.Pi*0.5, 0, 0)
	bs.pine.AddTorus([3]float64{cx, cy, cz}, radius-thickness*1.05, thickness*0.42, 20, 8, math.Pi*0.5, 0, 0)
	// Brass center hub.
	bs.brass.AddCylinderBetween(
		[3]float64{cx, cy, cz - thickness*0.95},
		[3]float64{cx, cy, cz + thickness*0.95},
		radius*0.16, radius*0.16, 12, true, true,
	)
	// Wooden radial spokes.
	for i := range spokes {
		ang := 2.0 * math.Pi * float64(i) / float64(spokes)
		end := [3]float64{
			cx + math.Cos(ang)*(radius-thickness*1.10),
			cy + math.Sin(ang)*(radius-thickness*1.10),
			cz,
		}
		bs.pine.AddCylinderBetween([3]float64{cx, cy, cz}, end, thickness*0.26, thickness*0.20, 6, false, false)
	}
}

// -----------------------------------------------------------------------------
// BuildFloristry: Public entry point
// -----------------------------------------------------------------------------

// BuildFloristry generates a deterministic procedural boutique flower shop prop
// asset aligned flush to y = 0 with clean UVs, outward unit normals, tangents,
// and multi-material PBR slots.
func BuildFloristry(opts FloristryOptions) (*scenemodel.Built, FloristryReport, error) {
	norm, err := flrsResolveOptions(opts)
	if err != nil {
		return nil, FloristryReport{}, err
	}

	rng := flrsNewRNG(norm.seed)
	var bs flrsBuilderSet

	switch norm.preset {
	case FloristryTypeBloomStand:
		flrsBuildBloomStand(&bs, norm.defDims.Width, norm.defDims.Depth, norm.defDims.Height, rng)
	case FloristryTypeFloralCooler:
		flrsBuildFloralCooler(&bs, norm.defDims.Width, norm.defDims.Depth, norm.defDims.Height, rng)
	case FloristryTypeWrappingCounter:
		flrsBuildWrappingCounter(&bs, norm.defDims.Width, norm.defDims.Depth, norm.defDims.Height, rng)
	case FloristryTypeFlowerCart:
		flrsBuildFlowerCart(&bs, norm.defDims.Width, norm.defDims.Depth, norm.defDims.Height, rng)
	case FloristryTypePottingBench:
		flrsBuildPottingBench(&bs, norm.defDims.Width, norm.defDims.Depth, norm.defDims.Height, rng)
	case FloristryTypeRibbonRack:
		flrsBuildRibbonRack(&bs, norm.defDims.Width, norm.defDims.Depth, norm.defDims.Height, rng)
	case FloristryTypeArchTrellis:
		flrsBuildArchTrellis(&bs, norm.defDims.Width, norm.defDims.Depth, norm.defDims.Height, rng)
	case FloristryTypeFloristBoutique:
		flrsBuildFloristBoutique(&bs, norm.defDims.Width, norm.defDims.Depth, norm.defDims.Height, rng)
	}

	sx := norm.width / norm.defDims.Width
	sy := norm.height / norm.defDims.Height
	sz := norm.depth / norm.defDims.Depth

	minY, _ := flrsSetBoundsY(&bs)
	dy := 0.0
	if !math.IsInf(minY, 0) {
		dy = -minY * sy
	}
	for _, b := range bs.AllBuilders() {
		b.ScaleShift(sx, sy, sz, dy)
	}

	pal := norm.palette
	type flrsSlot struct {
		name         string
		builder      *flrsMeshBuilder
		color        math3d.Vec4
		roughness    float32
		metallic     float32
		emissive     math3d.Vec3
		transmission float32
		ior          float32
		alphaMode    render3d.AlphaMode
		doubleSided  bool
	}

	slots := []flrsSlot{
		{
			name:      "whitewashed_pine",
			builder:   &bs.pine,
			color:     math3d.Vec4{X: pal.pineRGB[0], Y: pal.pineRGB[1], Z: pal.pineRGB[2], W: 1.0},
			roughness: pal.pineRough,
			metallic:  0.02,
		},
		{
			name:      "galvanized_zinc",
			builder:   &bs.zinc,
			color:     math3d.Vec4{X: pal.zincRGB[0], Y: pal.zincRGB[1], Z: pal.zincRGB[2], W: 1.0},
			roughness: pal.zincRough,
			metallic:  0.84,
		},
		{
			name:         "cooler_glass",
			builder:      &bs.glass,
			color:        math3d.Vec4{X: pal.glassRGB[0], Y: pal.glassRGB[1], Z: pal.glassRGB[2], W: 0.34},
			roughness:    0.06,
			metallic:     0.05,
			transmission: 0.84,
			ior:          1.50,
			alphaMode:    render3d.AlphaBlend,
			doubleSided:  true,
		},
		{
			name:      "lush_foliage",
			builder:   &bs.foliage,
			color:     math3d.Vec4{X: pal.foliageRGB[0], Y: pal.foliageRGB[1], Z: pal.foliageRGB[2], W: 1.0},
			roughness: 0.62,
			metallic:  0.02,
		},
		{
			name:      "rose_bloom",
			builder:   &bs.rose,
			color:     math3d.Vec4{X: pal.roseRGB[0], Y: pal.roseRGB[1], Z: pal.roseRGB[2], W: 1.0},
			roughness: 0.52,
			metallic:  0.01,
		},
		{
			name:      "lavender_bloom",
			builder:   &bs.lavender,
			color:     math3d.Vec4{X: pal.lavenderRGB[0], Y: pal.lavenderRGB[1], Z: pal.lavenderRGB[2], W: 1.0},
			roughness: 0.56,
			metallic:  0.01,
		},
		{
			name:      "sunflower_bloom",
			builder:   &bs.sunflower,
			color:     math3d.Vec4{X: pal.sunflowerRGB[0], Y: pal.sunflowerRGB[1], Z: pal.sunflowerRGB[2], W: 1.0},
			roughness: 0.50,
			metallic:  0.01,
		},
		{
			name:      "kraft_paper",
			builder:   &bs.kraft,
			color:     math3d.Vec4{X: pal.kraftRGB[0], Y: pal.kraftRGB[1], Z: pal.kraftRGB[2], W: 1.0},
			roughness: 0.82,
			metallic:  0.00,
		},
		{
			name:      "glazed_ceramic",
			builder:   &bs.ceramic,
			color:     math3d.Vec4{X: pal.ceramicRGB[0], Y: pal.ceramicRGB[1], Z: pal.ceramicRGB[2], W: 1.0},
			roughness: pal.ceramicRough,
			metallic:  0.04,
		},
		{
			name:      "brushed_brass",
			builder:   &bs.brass,
			color:     math3d.Vec4{X: pal.brassRGB[0], Y: pal.brassRGB[1], Z: pal.brassRGB[2], W: 1.0},
			roughness: pal.brassRough,
			metallic:  0.92,
		},
		{
			name:      "chalkboard_slate",
			builder:   &bs.slate,
			color:     math3d.Vec4{X: pal.slateRGB[0], Y: pal.slateRGB[1], Z: pal.slateRGB[2], W: 1.0},
			roughness: 0.84,
			metallic:  0.04,
		},
		{
			name:      "cooler_led_warm",
			builder:   &bs.warmLED,
			color:     math3d.Vec4{X: pal.warmLEDRGB[0], Y: pal.warmLEDRGB[1], Z: pal.warmLEDRGB[2], W: 1.0},
			roughness: 0.14,
			metallic:  0.02,
			emissive: math3d.Vec3{
				X: pal.warmLEDRGB[0] * pal.warmLEDGain,
				Y: pal.warmLEDRGB[1] * pal.warmLEDGain,
				Z: pal.warmLEDRGB[2] * pal.warmLEDGain,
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
			return nil, FloristryReport{}, fmt.Errorf("scene: floristry %s %s tangents: %w", norm.preset, sl.name, err)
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
		return nil, FloristryReport{}, fmt.Errorf("scene: floristry %q produced no geometry", norm.preset)
	}

	nodeName := "floristry_" + strings.ReplaceAll(norm.preset, "-", "_")
	layerRoot := scene3d.NewNode("main")
	meshNode := scene3d.NewNode(nodeName)
	if err := layerRoot.AddChild(meshNode); err != nil {
		return nil, FloristryReport{}, err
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

	report := FloristryReport{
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
// 1. bloom-stand: Tiered French-pine boutique flower stand with zinc buckets
// -----------------------------------------------------------------------------

func flrsBuildBloomStand(bs *flrsBuilderSet, w, d, h float64, rng *flrsRNG) {
	halfW := w * 0.5
	halfD := d * 0.5
	postT := 0.056

	// Three stepped A-frame side standards (left, center, right) resting on y = 0.
	signH := h - 0.34
	for _, x := range []float64{-halfW + postT, 0, halfW - postT} {
		// Rear vertical post up to signboard header.
		bs.pine.AddBox(x-postT*0.5, 0, -halfD+0.08, x+postT*0.5, signH, -halfD+0.08+postT)
		// Sloped front leg leaning from front floor to upper rear post.
		bs.pine.AddBeamBetween(
			[3]float64{x, 0.02, halfD - 0.06},
			[3]float64{x, signH - 0.14, -halfD + 0.10},
			postT, postT,
		)
		// Ground tie runner bar + brass leveling feet.
		bs.pine.AddBox(x-postT*0.5, 0.02, -halfD+0.08, x+postT*0.5, 0.075, halfD-0.06)
		bs.brass.AddCylinder(x, 0, -halfD+0.11, 0.028, 0.024, 0.022, 10, true, true)
		bs.brass.AddCylinder(x, 0, halfD-0.08, 0.028, 0.024, 0.022, 10, true, true)
	}

	// Three stepped display shelves with lipped retainer rails and galvanized buckets.
	tiers := []struct {
		y float64
		z float64
	}{
		{y: 0.24, z: halfD * 0.54},
		{y: 0.62, z: 0.02},
		{y: 1.00, z: -halfD * 0.44},
	}
	shelfD := 0.32
	for ti, tr := range tiers {
		// Slatted pine shelf deck.
		for s := range 3 {
			sz := tr.z - shelfD*0.5 + 0.05 + float64(s)*0.11
			bs.pine.AddBox(-halfW+0.04, tr.y-0.028, sz-0.042, halfW-0.04, tr.y, sz+0.042)
		}
		// Front brass retaining rail to keep buckets from sliding.
		bs.brass.AddCylinderBetween(
			[3]float64{-halfW + 0.05, tr.y + 0.048, tr.z + shelfD*0.46},
			[3]float64{halfW - 0.05, tr.y + 0.048, tr.z + shelfD*0.46},
			0.008, 0.008, 8, true, true,
		)
		// Five galvanized zinc buckets across each tier.
		bucketCount := 5
		for bi := range bucketCount {
			u := (float64(bi) + 0.5) / float64(bucketCount)
			bx := -halfW + 0.18 + u*(w-0.36) + rng.RangeF(-0.02, 0.02)
			bz := tr.z + rng.RangeF(-0.025, 0.025)
			kind := (ti + bi + rng.IntN(2)) % 3
			sc := 0.88 + rng.RangeF(-0.06, 0.08)
			flrsAddFlowerBucket(bs, bx, tr.y, bz, sc, kind, rng)
		}
	}

	// Upper chalkboard header sign framed in whitewashed pine with warm LED accent bar.
	signZ := -halfD + 0.11
	bs.pine.AddBox(-halfW+0.04, signH-0.02, signZ-0.03, halfW-0.04, h-0.04, signZ+0.04)
	bs.slate.AddBox(-halfW+0.12, signH+0.03, signZ+0.035, halfW-0.12, h-0.10, signZ+0.052)
	// Crown molding overhang + warm display LED strip illuminating the blooms below.
	bs.pine.AddBox(-halfW-0.02, h-0.06, signZ-0.04, halfW+0.02, h, signZ+0.26)
	bs.brass.AddBox(-halfW+0.06, h-0.085, signZ+0.14, halfW-0.06, h-0.06, signZ+0.22)
	bs.warmLED.AddBox(-halfW+0.10, h-0.095, signZ+0.155, halfW-0.10, h-0.082, signZ+0.205)

	// Side brass watering can resting on the lower ground rail for authentic florist detail.
	flrsAddWateringCan(bs, halfW-0.22, 0.075, halfD-0.26, -0.45+rng.RangeF(-0.15, 0.15), 0.92)
}

// -----------------------------------------------------------------------------
// 2. floral-cooler: Glass-front refrigerated floral display cabinet
// -----------------------------------------------------------------------------

func flrsBuildFloralCooler(bs *flrsBuilderSet, w, d, h float64, rng *flrsRNG) {
	halfW := w * 0.5
	halfD := d * 0.5
	baseH := 0.36
	topH := 0.22
	wallT := 0.065

	// Insulated lower refrigeration base plinth with louvered compressor vents.
	bs.pine.AddBox(-halfW, 0, -halfD, halfW, baseH, halfD)
	bs.zinc.AddBox(-halfW+0.04, 0.05, halfD-0.02, halfW-0.04, baseH-0.05, halfD+0.01)
	for i := range 6 {
		ly := 0.08 + float64(i)*0.038
		bs.slate.AddBox(-halfW+0.12, ly, halfD+0.005, halfW-0.12, ly+0.018, halfD+0.022)
	}
	// Digital thermometer readout bezel on upper-right base fascia.
	bs.slate.AddBox(halfW-0.26, baseH-0.075, halfD+0.008, halfW-0.08, baseH-0.018, halfD+0.026)
	bs.warmLED.AddBox(halfW-0.23, baseH-0.062, halfD+0.024, halfW-0.11, baseH-0.032, halfD+0.030)

	// Rear insulated cabinet wall (galvanized zinc interior lining + pine exterior).
	bs.pine.AddBox(-halfW, baseH, -halfD, halfW, h, -halfD+wallT)
	bs.zinc.AddBox(-halfW+wallT, baseH, -halfD+wallT, halfW-wallT, h-topH, -halfD+wallT+0.018)

	// Four corner vertical frame stiles + upper canopy header box.
	for _, sx := range []float64{-1, 1} {
		px := sx * (halfW - wallT*0.5)
		bs.pine.AddBox(px-wallT*0.5, baseH, -halfD, px+wallT*0.5, h-topH, -halfD+0.14)
		bs.pine.AddBox(px-wallT*0.5, baseH, halfD-0.12, px+wallT*0.5, h-topH, halfD)
		// Side viewing glass pane.
		bs.glass.AddBox(px-0.012, baseH+0.04, -halfD+0.14, px+0.012, h-topH-0.04, halfD-0.12)
	}
	// Crown header housing & decorative brass trim strip.
	bs.pine.AddBox(-halfW-0.02, h-topH, -halfD-0.02, halfW+0.02, h, halfD+0.03)
	bs.brass.AddBox(-halfW, h-topH-0.016, halfD-0.01, halfW, h-topH+0.012, halfD+0.04)

	// Interior warm LED light bars running along top ceiling and behind vertical stiles.
	bs.warmLED.AddBox(-halfW+0.14, h-topH-0.032, -halfD*0.25, halfW-0.14, h-topH-0.008, -halfD*0.12)
	bs.warmLED.AddBox(-halfW+0.14, h-topH-0.032, halfD*0.32, halfW-0.14, h-topH-0.008, halfD*0.44)

	// Interior galvanized shelves stocked with ceramic vases & zinc flower buckets.
	shelfYs := []float64{baseH + 0.02, baseH + 0.62, baseH + 1.20}
	for si, sy := range shelfYs {
		if si > 0 {
			bs.zinc.AddBox(-halfW+wallT+0.02, sy-0.024, -halfD+wallT+0.04, halfW-wallT-0.02, sy, halfD-0.16)
			// Under-shelf warm LED strip.
			bs.warmLED.AddBox(-halfW+0.16, sy-0.036, halfD-0.28, halfW-0.16, sy-0.024, halfD-0.22)
		}
		cols := 4
		for ci := range cols {
			u := (float64(ci) + 0.5) / float64(cols)
			bx := -halfW + 0.24 + u*(w-0.48) + rng.RangeF(-0.02, 0.02)
			bz := -0.06 + rng.RangeF(-0.05, 0.06)
			kind := (si + ci) % 3
			if si == 0 {
				flrsAddFlowerBucket(bs, bx, sy, bz, 0.92, kind, rng)
			} else {
				flrsAddCeramicVase(bs, bx, sy, bz, 0.94+rng.RangeF(-0.06, 0.06), kind, rng)
			}
		}
	}

	// Twin hinged glass cooler doors with center mullion, aluminum/zinc rails, and brass pull handles.
	doorGap := 0.024
	doorW := (w - 2*wallT - doorGap) * 0.5
	doorZ := halfD - 0.03
	for _, s := range []float64{-1, 1} {
		x0 := s * (doorGap * 0.5)
		x1 := x0 + s*doorW
		if x0 > x1 {
			x0, x1 = x1, x0
		}
		// Door perimeter frame.
		frameT := 0.045
		bs.pine.AddBox(x0, baseH+0.02, doorZ-0.02, x1, baseH+0.02+frameT, doorZ+0.02)
		bs.pine.AddBox(x0, h-topH-0.02-frameT, doorZ-0.02, x1, h-topH-0.02, doorZ+0.02)
		bs.pine.AddBox(x0, baseH+0.02, doorZ-0.02, x0+frameT, h-topH-0.02, doorZ+0.02)
		bs.pine.AddBox(x1-frameT, baseH+0.02, doorZ-0.02, x1, h-topH-0.02, doorZ+0.02)
		// Clear glass door pane.
		bs.glass.AddBox(x0+frameT, baseH+0.02+frameT, doorZ-0.008, x1-frameT, h-topH-0.02-frameT, doorZ+0.008)
		// Vertical brushed brass door pull handle near center seam.
		hx := s * (doorGap*0.5 + frameT*1.4)
		hMidY := baseH + (h-topH-baseH)*0.48
		bs.brass.AddCylinder(hx, hMidY-0.18, doorZ+0.062, 0.011, 0.011, 0.36, 10, true, true)
		bs.brass.AddCylinderBetween([3]float64{hx, hMidY - 0.14, doorZ + 0.02}, [3]float64{hx, hMidY - 0.14, doorZ + 0.062}, 0.009, 0.009, 8, true, true)
		bs.brass.AddCylinderBetween([3]float64{hx, hMidY + 0.14, doorZ + 0.02}, [3]float64{hx, hMidY + 0.14, doorZ + 0.062}, 0.009, 0.009, 8, true, true)
	}
}

// -----------------------------------------------------------------------------
// 3. wrapping-counter: Florist bouquet-wrapping workbench & checkout counter
// -----------------------------------------------------------------------------

func flrsBuildWrappingCounter(bs *flrsBuilderSet, w, d, h float64, rng *flrsRNG) {
	halfW := w * 0.5
	halfD := d * 0.5
	counterH := 0.92
	topT := 0.055

	// Main paneled cabinet body resting flush on y = 0 with recessed toe kick.
	bs.slate.AddBox(-halfW+0.05, 0, -halfD+0.05, halfW-0.05, 0.08, halfD-0.05)
	bs.pine.AddBox(-halfW+0.03, 0.08, -halfD+0.04, halfW-0.03, counterH-topT, halfD-0.04)

	// Decorative recessed wainscoting panels on customer-facing front (+Z).
	panelCount := 3
	panelW := (w - 0.24) / float64(panelCount)
	for i := range panelCount {
		px0 := -halfW + 0.12 + float64(i)*panelW + 0.03
		px1 := px0 + panelW - 0.06
		bs.pine.AddBox(px0, 0.18, halfD-0.04, px1, counterH-topT-0.10, halfD-0.015)
		bs.brass.AddBox(px0+0.03, 0.21, halfD-0.015, px1-0.03, 0.23, halfD-0.004)
	}

	// Overhanging butcher-block / kraft-warm wooden counter top with brass edge trim.
	bs.kraft.AddBox(-halfW-0.02, counterH-topT, -halfD-0.02, halfW+0.02, counterH, halfD+0.04)
	bs.brass.AddBox(-halfW-0.025, counterH-0.018, halfD+0.035, halfW+0.025, counterH-0.004, halfD+0.048)

	// Dual kraft wrapping-paper roll dispenser mounted on the left half of the counter.
	dispX0 := -halfW + 0.14
	dispX1 := -0.06
	dispZ := -halfD + 0.20
	for _, bx := range []float64{dispX0, dispX1} {
		bs.brass.AddBox(bx-0.018, counterH, dispZ-0.10, bx+0.018, counterH+0.40, dispZ+0.10)
	}
	// Two stacked kraft paper rolls + brass serrated tear bars.
	rollLen := dispX1 - dispX0 - 0.05
	rollCX := 0.5 * (dispX0 + dispX1)
	flrsAddKraftRoll(bs, rollCX, counterH+0.13, dispZ, rollLen, 0.068)
	flrsAddKraftRoll(bs, rollCX, counterH+0.30, dispZ, rollLen, 0.062)
	bs.brass.AddBox(dispX0+0.02, counterH+0.06, dispZ+0.085, dispX1-0.02, counterH+0.085, dispZ+0.105)
	bs.brass.AddBox(dispX0+0.02, counterH+0.23, dispZ+0.085, dispX1-0.02, counterH+0.255, dispZ+0.105)

	// Freshly wrapped bouquet lying diagonally on the center wrapping mat.
	bqCenter := [3]float64{0.18 + rng.RangeF(-0.04, 0.04), counterH + 0.045, 0.06}
	bqYaw := 0.35 + rng.RangeF(-0.14, 0.14)
	// Conical kraft paper wrap sleeve.
	coneA := flrsVecAdd(bqCenter, flrsRotEuler([3]float64{-0.18, 0, 0}, 0, bqYaw, 0))
	coneB := flrsVecAdd(bqCenter, flrsRotEuler([3]float64{0.12, 0, 0}, 0, bqYaw, 0))
	bs.kraft.AddCylinderBetween(coneA, coneB, 0.028, 0.092, 12, true, true)
	// Tied satin ribbon bow around the bouquet waist.
	bs.rose.AddCylinderBetween(
		flrsVecAdd(bqCenter, flrsRotEuler([3]float64{-0.11, 0, 0}, 0, bqYaw, 0)),
		flrsVecAdd(bqCenter, flrsRotEuler([3]float64{-0.07, 0, 0}, 0, bqYaw, 0)),
		0.044, 0.048, 10, true, true,
	)
	for i := range 5 {
		ang := float64(i)*1.2 + rng.RangeF(-0.2, 0.2)
		bloomOff := flrsRotEuler([3]float64{0.15 + rng.RangeF(0, 0.06), 0.03 + math.Sin(ang)*0.035, math.Cos(ang) * 0.055}, 0, bqYaw, 0)
		flrsAddBloomHead(bs, flrsVecAdd(bqCenter, bloomOff), 0.038, i%3, rng)
	}

	// Glazed ceramic showcase vase with hero arrangement on the right side.
	flrsAddCeramicVase(bs, halfW-0.30, counterH, 0.02, 1.05, 0, rng)

	// Mini brass ribbon spindle stand with 3 ribbon spools near the rear right.
	spX := 0.42
	spZ := -halfD + 0.22
	bs.brass.AddBox(spX-0.16, counterH, spZ-0.06, spX+0.16, counterH+0.018, spZ+0.06)
	bs.brass.AddCylinder(spX-0.13, counterH+0.018, spZ, 0.008, 0.008, 0.18, 8, true, true)
	bs.brass.AddCylinder(spX+0.13, counterH+0.018, spZ, 0.008, 0.008, 0.18, 8, true, true)
	bs.brass.AddCylinderBetween([3]float64{spX - 0.14, counterH + 0.14, spZ}, [3]float64{spX + 0.14, counterH + 0.14, spZ}, 0.006, 0.006, 8, true, true)
	for i := range 3 {
		flrsAddRibbonSpool(bs, spX-0.08+float64(i)*0.08, counterH+0.14, spZ, 0.068, 0.048, i)
	}

	// Warm brass florist counter task lamp arching over the wrapping zone.
	lampX := -0.02
	lampZ := -halfD + 0.14
	bs.brass.AddCylinder(lampX, counterH, lampZ, 0.065, 0.052, 0.028, 12, true, true)
	bs.brass.AddCylinder(lampX, counterH+0.028, lampZ, 0.012, 0.011, h-counterH-0.12, 10, true, true)
	armTopY := h - 0.09
	bs.brass.AddCylinderBetween([3]float64{lampX, armTopY, lampZ}, [3]float64{lampX, armTopY, lampZ + 0.28}, 0.010, 0.010, 8, true, true)
	// Conical brass shade + glowing warm LED bulb.
	bs.brass.AddCylinder(lampX, armTopY-0.095, lampZ+0.28, 0.095, 0.026, 0.095, 14, false, true)
	bs.brass.AddLathe(lampX, armTopY-0.095, lampZ+0.28, [][2]float64{{0, 0.088}, {0.020, 0.088}, {0.090, 0}, {0.095, 0}}, 14, false, false)
	bs.warmLED.AddSphere([3]float64{lampX, armTopY - 0.082, lampZ + 0.28}, 0.038, 0.032, 0.038, 6, 10)
}

// -----------------------------------------------------------------------------
// 4. flower-cart: Classic European wheeled flower pushcart with awning canopy
// -----------------------------------------------------------------------------

func flrsBuildFlowerCart(bs *flrsBuilderSet, w, d, h float64, rng *flrsRNG) {
	halfW := w * 0.5
	halfD := d * 0.5
	wheelR := 0.34
	bedY := 0.58
	bodyW := w - 0.36
	bodyHalfW := bodyW * 0.5
	bodyHalfD := halfD - 0.12

	// Large spoked wooden wheels on the left axle (resting flush on y = 0).
	wheelX := -bodyHalfW + 0.22
	flrsAddSpokedWheel(bs, wheelX, wheelR, bodyHalfD+0.06, wheelR, 0.036, 10)
	flrsAddSpokedWheel(bs, wheelX, wheelR, -bodyHalfD-0.06, wheelR, 0.036, 10)
	// Steel/zinc axle rod linking the wheels.
	bs.zinc.AddCylinderBetween(
		[3]float64{wheelX, wheelR, -bodyHalfD - 0.09},
		[3]float64{wheelX, wheelR, bodyHalfD + 0.09},
		0.018, 0.018, 10, true, true,
	)

	// Right-side turned wooden support legs resting on y = 0 + rear push handles.
	legX := bodyHalfW - 0.16
	for _, sz := range []float64{-bodyHalfD + 0.08, bodyHalfD - 0.08} {
		bs.pine.AddCylinder(legX, 0.02, sz, 0.026, 0.032, bedY-0.02, 10, true, true)
		bs.brass.AddCylinder(legX, 0, sz, 0.030, 0.026, 0.022, 10, true, true)
		// Rear push handle extending out to +X.
		bs.pine.AddCylinderBetween(
			[3]float64{bodyHalfW - 0.04, bedY + 0.10, sz},
			[3]float64{halfW, bedY + 0.18, sz},
			0.020, 0.018, 10, true, true,
		)
		bs.brass.AddCylinderBetween(
			[3]float64{halfW - 0.09, bedY + 0.165, sz},
			[3]float64{halfW, bedY + 0.18, sz},
			0.022, 0.021, 10, true, true,
		)
	}
	// Crossbar connecting push handles.
	bs.pine.AddCylinderBetween(
		[3]float64{halfW - 0.05, bedY + 0.172, -bodyHalfD + 0.08},
		[3]float64{halfW - 0.05, bedY + 0.172, bodyHalfD - 0.08},
		0.016, 0.016, 8, true, true,
	)

	// Cart chassis bed & side gallery rails.
	bs.pine.AddBox(-bodyHalfW, bedY-0.06, -bodyHalfD, bodyHalfW, bedY, bodyHalfD)
	railH := 0.16
	bs.pine.AddBox(-bodyHalfW, bedY, -bodyHalfD, bodyHalfW, bedY+railH, -bodyHalfD+0.035)
	bs.pine.AddBox(-bodyHalfW, bedY, bodyHalfD-0.035, bodyHalfW, bedY+railH, bodyHalfD)
	bs.pine.AddBox(-bodyHalfW, bedY, -bodyHalfD, -bodyHalfW+0.035, bedY+railH, bodyHalfD)
	bs.pine.AddBox(bodyHalfW-0.035, bedY, -bodyHalfD, bodyHalfW, bedY+railH, bodyHalfD)

	// Stepped interior display riser in the back half of the cart bed.
	riserY := bedY + 0.18
	bs.pine.AddBox(-bodyHalfW+0.05, bedY, -bodyHalfD+0.05, bodyHalfW-0.05, riserY, -0.02)

	// Populate both cart tiers with zinc flower buckets & glazed ceramic pots.
	for i := range 4 {
		u := (float64(i) + 0.5) / 4.0
		bx := -bodyHalfW + 0.18 + u*(bodyW-0.36) + rng.RangeF(-0.02, 0.02)
		// Rear raised row: tall zinc buckets.
		flrsAddFlowerBucket(bs, bx, riserY, -bodyHalfD*0.50, 0.90, i%3, rng)
		// Front row: alternating zinc buckets and ceramic vases.
		if i%2 == 0 {
			flrsAddCeramicVase(bs, bx, bedY, bodyHalfD*0.44, 0.92, (i+1)%3, rng)
		} else {
			flrsAddFlowerBucket(bs, bx, bedY, bodyHalfD*0.44, 0.84, (i+2)%3, rng)
		}
	}

	// Four corner brass-capped canopy posts rising to the gabled awning roof.
	eaveY := h - 0.30
	for _, sx := range []float64{-1, 1} {
		for _, sz := range []float64{-1, 1} {
			px := sx * (bodyHalfW - 0.04)
			pz := sz * (bodyHalfD - 0.04)
			bs.pine.AddBox(px-0.024, bedY, pz-0.024, px+0.024, eaveY, pz+0.024)
			bs.brass.AddBox(px-0.028, eaveY-0.05, pz-0.028, px+0.028, eaveY, pz+0.028)
		}
	}

	// Striped scalloped fabric awning canopy (alternating rose & kraft/cream stripes).
	stripes := 7
	awningW := bodyW + 0.18
	stripeW := awningW / float64(stripes)
	slopeD := halfD + 0.06
	slopeAngle := math.Atan2(0.28, slopeD)
	slopeLen := math.Sqrt(slopeD*slopeD + 0.28*0.28)
	for i := range stripes {
		sx := -awningW*0.5 + (float64(i)+0.5)*stripeW
		var sb *flrsMeshBuilder
		if i%2 == 0 {
			sb = &bs.rose
		} else {
			sb = &bs.kraft
		}
		// Front and rear pitched awning roof panels.
		sb.AddOrientedBox([3]float64{sx, eaveY + 0.14, slopeD * 0.5}, [3]float64{stripeW - 0.004, 0.022, slopeLen}, slopeAngle, 0, 0)
		sb.AddOrientedBox([3]float64{sx, eaveY + 0.14, -slopeD * 0.5}, [3]float64{stripeW - 0.004, 0.022, slopeLen}, -slopeAngle, 0, 0)
		// Scalloped front & rear valance drop tabs.
		sb.AddBox(sx-stripeW*0.46, eaveY-0.09, slopeD-0.015, sx+stripeW*0.46, eaveY+0.01, slopeD+0.015)
		sb.AddBox(sx-stripeW*0.46, eaveY-0.09, -slopeD-0.015, sx+stripeW*0.46, eaveY+0.01, -slopeD+0.015)
	}
	// Ridge finial pole & warm string LED bulbs tucked under the front eave.
	bs.brass.AddCylinderBetween([3]float64{-awningW * 0.52, h - 0.01, 0}, [3]float64{awningW * 0.52, h - 0.01, 0}, 0.014, 0.014, 10, true, true)
	for i := range 6 {
		u := (float64(i) + 0.5) / 6.0
		lx := -bodyHalfW + 0.10 + u*(bodyW-0.20)
		bs.warmLED.AddSphere([3]float64{lx, eaveY - 0.04, bodyHalfD - 0.02}, 0.022, 0.026, 0.022, 5, 8)
	}
}

// -----------------------------------------------------------------------------
// 5. potting-bench: Artisan florist potting & stem-conditioning bench
// -----------------------------------------------------------------------------

func flrsBuildPottingBench(bs *flrsBuilderSet, w, d, h float64, rng *flrsRNG) {
	halfW := w * 0.5
	halfD := d * 0.5
	benchY := 0.88
	legT := 0.064

	// Four sturdy whitewashed pine corner legs (rear legs extend up to back hutch).
	for _, sx := range []float64{-1, 1} {
		lx := sx * (halfW - legT*0.7)
		// Front leg up to tabletop.
		bs.pine.AddBox(lx-legT*0.5, 0, halfD-legT-0.04, lx+legT*0.5, benchY-0.04, halfD-0.04)
		// Rear leg extending to full hutch height.
		bs.pine.AddBox(lx-legT*0.5, 0, -halfD+0.04, lx+legT*0.5, h-0.06, -halfD+0.04+legT)
	}

	// Lower slatted storage shelf at y = 0.22.
	lowY := 0.22
	for s := range 4 {
		sz := -halfD + 0.12 + float64(s)*((d-0.24)/3.0)
		bs.pine.AddBox(-halfW+0.06, lowY-0.026, sz-0.055, halfW-0.06, lowY, sz+0.055)
	}

	// Tabletop deck with left recessed galvanized zinc conditioning sink basin.
	sinkX0 := -halfW + 0.12
	sinkX1 := -0.10
	sinkZ0 := -halfD + 0.16
	sinkZ1 := halfD - 0.12
	// Pine worktop surrounds.
	bs.pine.AddBox(sinkX1, benchY-0.045, -halfD+0.02, halfW+0.02, benchY, halfD+0.02)
	bs.pine.AddBox(-halfW-0.02, benchY-0.045, -halfD+0.02, sinkX0, benchY, halfD+0.02)
	bs.pine.AddBox(sinkX0, benchY-0.045, -halfD+0.02, sinkX1, benchY, sinkZ0)
	bs.pine.AddBox(sinkX0, benchY-0.045, sinkZ1, sinkX1, benchY, halfD+0.02)

	// Recessed galvanized zinc sink basin & dark soil/water tray.
	sinkBotY := benchY - 0.16
	bs.zinc.AddBox(sinkX0, sinkBotY, sinkZ0, sinkX1, sinkBotY+0.02, sinkZ1)
	bs.zinc.AddBox(sinkX0, sinkBotY, sinkZ0, sinkX0+0.02, benchY+0.01, sinkZ1)
	bs.zinc.AddBox(sinkX1-0.02, sinkBotY, sinkZ0, sinkX1, benchY+0.01, sinkZ1)
	bs.zinc.AddBox(sinkX0, sinkBotY, sinkZ0, sinkX1, benchY+0.01, sinkZ0+0.02)
	bs.zinc.AddBox(sinkX0, sinkBotY, sinkZ1-0.02, sinkX1, benchY+0.01, sinkZ1)
	bs.slate.AddBox(sinkX0+0.03, sinkBotY+0.02, sinkZ0+0.03, sinkX1-0.03, sinkBotY+0.06, sinkZ1-0.03)

	// Brushed brass gooseneck florist faucet behind the sink.
	fx := 0.5 * (sinkX0 + sinkX1)
	fz := sinkZ0 - 0.04
	bs.brass.AddCylinder(fx, benchY, fz, 0.026, 0.022, 0.03, 10, true, true)
	bs.brass.AddCylinder(fx, benchY+0.03, fz, 0.012, 0.012, 0.26, 10, true, true)
	bs.brass.AddCylinderBetween([3]float64{fx, benchY + 0.29, fz}, [3]float64{fx, benchY + 0.34, fz + 0.10}, 0.011, 0.011, 8, true, true)
	bs.brass.AddCylinderBetween([3]float64{fx, benchY + 0.34, fz + 0.10}, [3]float64{fx, benchY + 0.24, fz + 0.16}, 0.011, 0.013, 8, true, true)

	// Rear backsplash pegboard & upper tool/pot shelf with warm task LED bar.
	backZ := -halfD + 0.08
	bs.pine.AddBox(-halfW+0.04, benchY, backZ-0.02, halfW-0.04, h-0.14, backZ+0.02)
	topShelfY := h - 0.24
	bs.pine.AddBox(-halfW-0.02, topShelfY-0.032, backZ, halfW+0.02, topShelfY, backZ+0.26)
	bs.brass.AddBox(-halfW+0.12, topShelfY-0.048, backZ+0.14, halfW-0.12, topShelfY-0.032, backZ+0.20)
	bs.warmLED.AddBox(-halfW+0.16, topShelfY-0.056, backZ+0.15, halfW-0.16, topShelfY-0.046, backZ+0.19)

	// Props on lower shelf: potting soil kraft sacks & brass watering can.
	for i := range 2 {
		sx := -halfW + 0.32 + float64(i)*0.36
		bs.kraft.AddOrientedBox([3]float64{sx, lowY + 0.15, 0.02}, [3]float64{0.26, 0.30, 0.18}, 0, rng.RangeF(-0.18, 0.18), 0.04)
	}
	flrsAddWateringCan(bs, halfW-0.38, lowY, 0.06, -0.35+rng.RangeF(-0.12, 0.12), 1.05)

	// Props on right worktop: ceramic pots being planted & flower bucket.
	flrsAddCeramicVase(bs, 0.24, benchY, 0.08, 0.96, 1, rng)
	flrsAddFlowerBucket(bs, halfW-0.28, benchY, 0.02, 0.88, 2, rng)

	// Upper shelf: row of nested ceramic pots & hanging dried lavender bundles.
	for i := range 4 {
		px := -halfW + 0.24 + float64(i)*0.22
		bs.ceramic.AddCylinder(px, topShelfY, backZ+0.13, 0.046, 0.064, 0.12, 12, true, true)
	}
	// Hanging dried lavender bundles suspended from brass hooks under the upper shelf.
	for i := range 3 {
		lx := 0.18 + float64(i)*0.22
		bs.brass.AddCylinder(lx, topShelfY-0.06, backZ+0.08, 0.005, 0.005, 0.04, 6, true, true)
		bs.foliage.AddCylinder(lx, topShelfY-0.24, backZ+0.08, 0.012, 0.026, 0.18, 8, true, true)
		flrsAddBloomHead(bs, [3]float64{lx, topShelfY - 0.26, backZ + 0.08}, 0.042, 1, rng)
	}
}

// -----------------------------------------------------------------------------
// 6. ribbon-rack: Freestanding boutique ribbon spool & kraft paper rack
// -----------------------------------------------------------------------------

func flrsBuildRibbonRack(bs *flrsBuilderSet, w, d, h float64, rng *flrsRNG) {
	halfW := w * 0.5
	halfD := d * 0.5
	uprightX := halfW - 0.06

	// Wide splayed A-frame pine feet & twin vertical side uprights with brass feet.
	for _, s := range []float64{-1, 1} {
		ux := s * uprightX
		bs.pine.AddBox(ux-0.032, 0.02, -halfD, ux+0.032, 0.08, halfD)
		bs.brass.AddCylinder(ux, 0, -halfD+0.05, 0.026, 0.022, 0.022, 10, true, true)
		bs.brass.AddCylinder(ux, 0, halfD-0.05, 0.026, 0.022, 0.022, 10, true, true)
		// Slightly tapered side A-frame struts meeting at header.
		bs.pine.AddBeamBetween([3]float64{ux, 0.06, -halfD + 0.06}, [3]float64{ux, h - 0.24, -0.05}, 0.048, 0.042)
		bs.pine.AddBeamBetween([3]float64{ux, 0.06, halfD - 0.06}, [3]float64{ux, h - 0.24, 0.05}, 0.048, 0.042)
	}

	// Lower kraft wrapping paper storage bay (two wide kraft rolls).
	rollLen := w - 0.20
	bs.brass.AddCylinderBetween([3]float64{-uprightX, 0.26, 0}, [3]float64{uprightX, 0.26, 0}, 0.010, 0.010, 8, true, true)
	flrsAddKraftRoll(bs, 0, 0.26, 0, rollLen, 0.072)
	bs.brass.AddCylinderBetween([3]float64{-uprightX, 0.48, 0}, [3]float64{uprightX, 0.48, 0}, 0.010, 0.010, 8, true, true)
	flrsAddKraftRoll(bs, 0, 0.48, 0, rollLen, 0.066)

	// Five tiered horizontal brushed brass dowel rods packed with colorful satin ribbon spools.
	tiers := 5
	for ti := range tiers {
		ty := 0.72 + float64(ti)*0.18
		bs.brass.AddCylinderBetween([3]float64{-uprightX, ty, 0}, [3]float64{uprightX, ty, 0}, 0.009, 0.009, 8, true, true)
		spools := 8
		span := w - 0.24
		spW := span / float64(spools)
		for si := range spools {
			sx := -span*0.5 + (float64(si)+0.5)*spW
			rad := 0.052 + rng.RangeF(-0.006, 0.008)
			flrsAddRibbonSpool(bs, sx, ty, 0, spW-0.014, rad, ti+si)
		}
	}

	// Top boutique header sign plaque with brass finials and warm display LED bar.
	bs.pine.AddBox(-halfW+0.02, h-0.24, -0.07, halfW-0.02, h-0.04, 0.07)
	bs.slate.AddBox(-halfW+0.10, h-0.20, 0.068, halfW-0.10, h-0.08, 0.082)
	bs.slate.AddBox(-halfW+0.10, h-0.20, -0.082, halfW-0.10, h-0.08, -0.068)
	// Crown trim + warm LED illumination strip.
	bs.pine.AddBox(-halfW-0.02, h-0.05, -0.11, halfW+0.02, h, 0.11)
	bs.warmLED.AddBox(-halfW+0.10, h-0.255, 0.03, halfW-0.10, h-0.238, 0.065)
	bs.warmLED.AddBox(-halfW+0.10, h-0.255, -0.065, halfW-0.10, h-0.238, -0.03)
	for _, s := range []float64{-1, 1} {
		bs.brass.AddSphere([3]float64{s * uprightX, h + 0.02, 0}, 0.032, 0.036, 0.032, 6, 10)
	}
}

// -----------------------------------------------------------------------------
// 7. arch-trellis: Ornate floral entrance arch & lattice trellis with planters
// -----------------------------------------------------------------------------

func flrsBuildArchTrellis(bs *flrsBuilderSet, w, d, h float64, rng *flrsRNG) {
	halfW := w * 0.5
	halfD := d * 0.5
	planterW := 0.52
	planterH := 0.46
	postH := h - 0.92
	archR := halfW - planterW*0.5

	// Twin whitewashed pine planter boxes at left and right bases with dark soil & brass trim.
	for _, s := range []float64{-1, 1} {
		px := s * (halfW - planterW*0.5)
		bs.pine.AddBox(px-planterW*0.5, 0, -halfD, px+planterW*0.5, planterH, halfD)
		bs.pine.AddBox(px-planterW*0.5-0.025, planterH-0.05, -halfD-0.025, px+planterW*0.5+0.025, planterH+0.02, halfD+0.025)
		bs.brass.AddBox(px-planterW*0.5-0.01, 0.06, -halfD-0.01, px+planterW*0.5+0.01, 0.09, halfD+0.01)
		bs.slate.AddBox(px-planterW*0.42, planterH-0.02, -halfD+0.06, px+planterW*0.42, planterH+0.025, halfD-0.06)

		// Twin vertical trellis side posts rising from each planter box.
		for _, sz := range []float64{-halfD + 0.10, halfD - 0.10} {
			bs.pine.AddBox(px-0.034, planterH, sz-0.034, px+0.034, postH, sz+0.034)
		}
		// Diamond lattice slats between the front and rear vertical posts.
		rungs := 5
		for r := range rungs {
			y0 := planterH + 0.08 + float64(r)*((postH-planterH-0.16)/float64(rungs))
			y1 := y0 + 0.24
			bs.pine.AddBeamBetween([3]float64{px, y0, -halfD + 0.10}, [3]float64{px, y1, halfD - 0.10}, 0.018, 0.018)
			bs.pine.AddBeamBetween([3]float64{px, y0, halfD - 0.10}, [3]float64{px, y1, -halfD + 0.10}, 0.018, 0.018)
		}

		// Base flower clusters & ceramic pots nestled inside each planter box.
		flrsAddCeramicVase(bs, px, planterH+0.02, 0, 0.88, int((s+1)*0.5), rng)
	}

	// Curved twin-rib wooden arch header with cross-purline slats & brass keystone.
	archSegs := 14
	for i := range archSegs {
		a0 := math.Pi * float64(i) / float64(archSegs)
		a1 := math.Pi * float64(i+1) / float64(archSegs)
		x0, y0 := math.Cos(a0)*archR, postH+math.Sin(a0)*(h-postH-0.06)
		x1, y1 := math.Cos(a1)*archR, postH+math.Sin(a1)*(h-postH-0.06)
		for _, sz := range []float64{-halfD + 0.10, halfD - 0.10} {
			bs.pine.AddBeamBetween([3]float64{x0, y0, sz}, [3]float64{x1, y1, sz}, 0.056, 0.056)
		}
		// Transverse trellis purlins across the arch depth.
		if i%2 == 1 {
			bs.pine.AddBeamBetween([3]float64{x0, y0, -halfD + 0.06}, [3]float64{x0, y0, halfD - 0.06}, 0.028, 0.028)
		}
		// Warm glowing fairy-light bulbs strung along the inner arch curve.
		if i > 0 && i < archSegs {
			bx := math.Cos(a0) * (archR - 0.055)
			by := postH + math.Sin(a0)*(h-postH-0.11)
			bs.warmLED.AddSphere([3]float64{bx, by, 0}, 0.024, 0.024, 0.024, 5, 8)
		}
	}
	// Decorative brass arch keystone crest at apex.
	bs.brass.AddSphere([3]float64{0, h - 0.04, 0}, 0.065, 0.052, 0.065, 6, 10)

	// Lush climbing ivy vines and cascading rose/lavender/sunflower garlands over the arch.
	for i := range 22 {
		t := float64(i) / 21.0
		ang := math.Pi * t
		rOff := rng.RangeF(-0.08, 0.10)
		vx := math.Cos(ang) * (archR + rOff)
		vy := postH + math.Sin(ang)*(h-postH-0.04) + rng.RangeF(-0.05, 0.06)
		vz := rng.RangeF(-halfD+0.08, halfD-0.08)
		bs.foliage.AddSphere([3]float64{vx, vy, vz}, 0.095, 0.075, 0.085, 5, 7)
		if i%2 == 0 {
			flrsAddBloomHead(bs, [3]float64{vx, vy + 0.05, vz + 0.04}, 0.056, i%3, rng)
		}
	}
	// Climbing foliage patches up both side lattice columns.
	for _, s := range []float64{-1, 1} {
		px := s * archR
		for k := range 6 {
			ty := planterH + 0.18 + float64(k)*((postH-planterH-0.22)/5.0)
			tz := rng.RangeF(-halfD+0.12, halfD-0.12)
			bs.foliage.AddSphere([3]float64{px, ty, tz}, 0.09, 0.085, 0.095, 5, 7)
			if k%2 == 1 {
				flrsAddBloomHead(bs, [3]float64{px - s*0.06, ty + 0.03, tz + 0.05}, 0.048, (k+int(s+2))%3, rng)
			}
		}
	}
}

// -----------------------------------------------------------------------------
// 8. florist-boutique: Assembled boutique flower shop diorama combining all props
// -----------------------------------------------------------------------------

func flrsBuildFloristBoutique(bs *flrsBuilderSet, w, d, h float64, rng *flrsRNG) {
	halfW := w * 0.5
	halfD := d * 0.5
	floorH := 0.12
	wallZ := -halfD + 0.28

	// Boutique floor plinth with perimeter brass trim inlay.
	bs.pine.AddBox(-halfW, 0, -halfD, halfW, floorH, halfD)
	bs.brass.AddBox(-halfW+0.36, floorH-0.004, -halfD+0.36, halfW-0.36, floorH+0.006, -halfD+0.42)
	bs.brass.AddBox(-halfW+0.36, floorH-0.004, halfD-0.42, halfW-0.36, floorH+0.006, halfD-0.36)

	// Rear boutique wainscot wall & left display window wing wall.
	bs.pine.AddBox(-halfW, floorH, -halfD, halfW, h, wallZ)
	bs.pine.AddBox(-halfW, floorH, -halfD, -halfW+0.26, h, halfD*0.36)
	// Crown cornice molding & overhead brass lighting track.
	bs.pine.AddBox(-halfW, h-0.22, -halfD, halfW, h, wallZ+0.26)
	bs.brass.AddBox(-halfW+0.40, h-0.26, -0.40, halfW-0.40, h-0.22, -0.34)
	for _, lx := range []float64{-2.2, 0.0, 2.2} {
		bs.brass.AddCylinder(lx, h-0.42, -0.37, 0.08, 0.03, 0.16, 12, false, true)
		bs.brass.AddLathe(lx, h-0.42, -0.37, [][2]float64{{0, 0.15}, {0.025, 0.15}, {0.075, 0}, {0.08, 0}}, 12, false, false)
		bs.warmLED.AddSphere([3]float64{lx, h - 0.40, -0.37}, 0.045, 0.036, 0.045, 6, 10)
	}

	// 1. Rear-center glass floral cooler against the back wall.
	var cooler flrsBuilderSet
	flrsBuildFloralCooler(&cooler, 2.20, 0.96, 2.38, rng)
	flrsAppendSet(bs, &cooler, [3]float64{-0.15, floorH, wallZ + 0.56}, 0, 0, 0, 1.0)

	// 2. Rear-right potting & conditioning bench.
	var potting flrsBuilderSet
	flrsBuildPottingBench(&potting, 1.78, 0.84, 1.82, rng)
	flrsAppendSet(bs, &potting, [3]float64{2.35, floorH, wallZ + 0.54}, 0, -0.10, 0, 1.0)

	// 3. Left-wall freestanding ribbon & kraft-paper organizer rack.
	var rack flrsBuilderSet
	flrsBuildRibbonRack(&rack, 1.18, 0.56, 1.86, rng)
	flrsAppendSet(bs, &rack, [3]float64{-halfW + 0.64, floorH, -0.75}, 0, math.Pi*0.5, 0, 1.0)

	// 4. Center-right bouquet wrapping counter & checkout desk.
	var counter flrsBuilderSet
	flrsBuildWrappingCounter(&counter, 2.15, 0.92, 1.48, rng)
	flrsAppendSet(bs, &counter, [3]float64{1.65, floorH, 0.95}, 0, -0.22, 0, 1.0)

	// 5. Left-foreground tiered bloom stand overflowing with zinc flower buckets.
	var stand flrsBuilderSet
	flrsBuildBloomStand(&stand, 1.95, 1.05, 1.72, rng)
	flrsAppendSet(bs, &stand, [3]float64{-2.10, floorH, 0.90}, 0, 0.28, 0, 1.0)

	// 6. Center-foreground European wheeled flower cart angled welcomingly.
	var cart flrsBuilderSet
	flrsBuildFlowerCart(&cart, 1.85, 1.02, 2.18, rng)
	flrsAppendSet(bs, &cart, [3]float64{-0.35, floorH, 1.95}, 0, -0.18+rng.RangeF(-0.06, 0.06), 0, 0.92)

	// 7. Front-right floral arch trellis framing the boutique entrance.
	var arch flrsBuilderSet
	flrsBuildArchTrellis(&arch, 2.30, 0.78, 2.58, rng)
	flrsAppendSet(bs, &arch, [3]float64{2.05, floorH, 2.38}, 0, -0.16, 0, 0.95)
}

// -----------------------------------------------------------------------------
// Companion NSGo Game v4 .scene.yaml builder with boutique floral lighting
// -----------------------------------------------------------------------------

// BuildFloristrySceneDoc builds an NSGo Game v4 SceneDoc showcasing the
// generated floristry prop GLB asset under style-matched boutique lighting.
func BuildFloristrySceneDoc(glbRelPath string, report FloristryReport) *sceneformat.SceneDoc {
	cx := 0.5 * (report.Bounds.Min[0] + report.Bounds.Max[0])
	cy := 0.5 * (report.Bounds.Min[1] + report.Bounds.Max[1])
	cz := 0.5 * (report.Bounds.Min[2] + report.Bounds.Max[2])

	spanX := max(1.0, report.Bounds.Max[0]-report.Bounds.Min[0])
	spanY := max(1.0, report.Bounds.Max[1]-report.Bounds.Min[1])
	spanZ := max(1.0, report.Bounds.Max[2]-report.Bounds.Min[2])
	radius := 0.5 * math.Sqrt(spanX*spanX+spanY*spanY+spanZ*spanZ)
	dist := max(2.2, radius*2.45)

	az := 0.44
	el := 0.22
	camX := cx + dist*math.Sin(az)*math.Cos(el)
	camY := max(0.85, cy+dist*math.Sin(el))
	camZ := cz + dist*math.Cos(az)*math.Cos(el)
	camPitch, camYaw := flrsLookAtEuler(camX, camY, camZ, cx, cy, cz)

	_, pal, err := flrsResolveStyle(report.Style)
	if err != nil {
		_, pal, _ = flrsResolveStyle(DefaultFloristryStyle)
	}

	fov := float32(45)
	near := float32(0.05)
	far := float32(max(200.0, dist*14.0))

	ambInt := pal.ambientInt
	iblInt := pal.iblInt
	keyInt := pal.keyIntensity
	fillInt := pal.fillIntensity
	expVal := float32(1.04)
	fogMaxOp := float32(0.24)

	modelID := "floristry_" + strings.ReplaceAll(report.Type, "-", "_")

	objects := []sceneformat.ObjectDoc{
		{
			ID:   "hero_cam",
			Name: "Hero Camera",
			X:    flrsRoundF32(camX),
			Y:    flrsRoundF32(camY),
			PosZ: flrsRoundF32(camZ),
			RotX: flrsRoundF32(camPitch),
			RotY: flrsRoundF32(camYaw),
			Camera: &sceneformat.Camera3DDoc{
				FOV:     &fov,
				Near:    &near,
				Far:     &far,
				Current: true,
			},
		},
		{
			ID:   "floristry_sun_key",
			Name: "Boutique Morning Key Light",
			X:    flrsRoundF32(cx - dist*0.46),
			Y:    flrsRoundF32(cy + dist*1.12),
			PosZ: flrsRoundF32(cz + dist*0.60),
			RotX: -0.66,
			RotY: -0.50,
			Light: &sceneformat.LightDoc{
				Kind:      sceneformat.LightDirectional,
				Color:     pal.keyHex,
				Intensity: &keyInt,
				Shadows:   true,
			},
		},
		{
			ID:   "floristry_warm_fill",
			Name: "Boutique Floral Display Fill Light",
			X:    flrsRoundF32(cx + spanX*0.62),
			Y:    flrsRoundF32(max(1.4, spanY*0.88)),
			PosZ: flrsRoundF32(cz + spanZ*0.56),
			Light: &sceneformat.LightDoc{
				Kind:      sceneformat.LightPoint,
				Color:     pal.fillHex,
				Intensity: &fillInt,
				Range:     flrsRoundF32(max(12.0, radius*4.8)),
			},
		},
		{
			ID:    modelID,
			Name:  "Floristry " + report.Type,
			Model: glbRelPath,
		},
	}

	return &sceneformat.SceneDoc{
		Version: sceneformat.CurrentVersion,
		Name:    "Floristry - " + report.Type,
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
				HeightFalloff: 0.16,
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

// BuildFloristrySceneYAML builds, validates, and encodes the companion NSGo Game
// v4 `.scene.yaml` for a generated floristry asset.
func BuildFloristrySceneYAML(glbRelPath string, report FloristryReport) ([]byte, error) {
	doc := BuildFloristrySceneDoc(glbRelPath, report)
	if err := sceneformat.Validate(doc); err != nil {
		return nil, fmt.Errorf("scene: validate floristry scene: %w", err)
	}
	raw, err := sceneformat.Encode(doc)
	if err != nil {
		return nil, fmt.Errorf("scene: encode floristry scene: %w", err)
	}
	return raw, nil
}

func flrsLookAtEuler(cx, cy, cz, tx, ty, tz float64) (pitch, yaw float64) {
	dx, dy, dz := tx-cx, ty-cy, tz-cz
	dist := math.Sqrt(dx*dx + dy*dy + dz*dz)
	if dist < 1e-9 {
		return 0, 0
	}
	ux, uy, uz := dx/dist, dy/dist, dz/dist
	pitch = math.Asin(flrsClamp(uy, -1, 1))
	yaw = math.Atan2(-ux, -uz)
	return pitch, yaw
}

func flrsRoundF32(v float64) float32 {
	r := math.Round(v*10000) / 10000
	if r == 0 {
		return 0
	}
	return float32(r)
}
