package sceneobject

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

// Supported procedural historical textile dyehouse & silk-dyeing courtyard prop presets for BuildDyehouse.
const (
	DyehouseTypeDyeVat          = "dye-vat"
	DyehouseTypeDryingRack      = "drying-rack"
	DyehouseTypeIndigoCauldron  = "indigo-cauldron"
	DyehouseTypeFabricBoltShelf = "fabric-bolt-shelf"
	DyehouseTypePigmentBench    = "pigment-bench"
	DyehouseTypeClothWringer    = "cloth-wringer"
	DyehouseTypeDyeJarRack      = "dye-jar-rack"
	DyehouseTypeDyehouseYard    = "dyehouse-yard"
)

// Supported material and lighting styles for BuildDyehouse.
const (
	DyehouseStyleFezTerracotta   = "fez-terracotta"
	DyehouseStyleKyotoIndigo     = "kyoto-indigo"
	DyehouseStyleVenetianCrimson = "venetian-crimson"
	DyehouseStyleSaffronBazaar   = "saffron-bazaar"
)

// Defaults for procedural dyehouse prop generation.
const (
	DefaultDyehouseType  = DyehouseTypeDyeVat
	DefaultDyehouseStyle = DyehouseStyleFezTerracotta
	DefaultDyehouseSeed  = int64(1)
)

// DyehouseTypes returns all 8 supported dyehouse prop presets in canonical order.
func DyehouseTypes() []string {
	return []string{
		DyehouseTypeDyeVat,
		DyehouseTypeDryingRack,
		DyehouseTypeIndigoCauldron,
		DyehouseTypeFabricBoltShelf,
		DyehouseTypePigmentBench,
		DyehouseTypeClothWringer,
		DyehouseTypeDyeJarRack,
		DyehouseTypeDyehouseYard,
	}
}

// DyehouseStyles returns all 4 supported dyehouse material and lighting styles in canonical order.
func DyehouseStyles() []string {
	return []string{
		DyehouseStyleFezTerracotta,
		DyehouseStyleKyotoIndigo,
		DyehouseStyleVenetianCrimson,
		DyehouseStyleSaffronBazaar,
	}
}

// DyehouseOptions configures procedural historical textile dyehouse prop generation.
// Generated assets rest flush on y = 0 with deterministic geometry, clean UVs, outward
// unit normals, tangents, and multi-material PBR slots.
type DyehouseOptions struct {
	Type   string  `json:"type,omitempty"`
	Style  string  `json:"style,omitempty"`
	Width  float64 `json:"width,omitempty"`
	Depth  float64 `json:"depth,omitempty"`
	Height float64 `json:"height,omitempty"`
	Seed   int64   `json:"seed,omitempty"`
}

// DyehouseReport summarizes a generated procedural dyehouse prop asset.
type DyehouseReport struct {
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

type dyhsDefaults struct {
	Width  float64 `json:"-" yaml:"-" xml:"-"`
	Depth  float64 `json:"-" yaml:"-" xml:"-"`
	Height float64 `json:"-" yaml:"-" xml:"-"`
}

func dyhsDefaultDims(preset string) (dyhsDefaults, bool) {
	switch preset {
	case DyehouseTypeDyeVat:
		return dyhsDefaults{Width: 1.55, Depth: 1.55, Height: 0.96}, true
	case DyehouseTypeDryingRack:
		return dyhsDefaults{Width: 2.60, Depth: 0.95, Height: 2.65}, true
	case DyehouseTypeIndigoCauldron:
		return dyhsDefaults{Width: 1.30, Depth: 1.30, Height: 1.25}, true
	case DyehouseTypeFabricBoltShelf:
		return dyhsDefaults{Width: 2.10, Depth: 0.68, Height: 2.15}, true
	case DyehouseTypePigmentBench:
		return dyhsDefaults{Width: 1.95, Depth: 0.85, Height: 1.18}, true
	case DyehouseTypeClothWringer:
		return dyhsDefaults{Width: 1.45, Depth: 0.88, Height: 1.42}, true
	case DyehouseTypeDyeJarRack:
		return dyhsDefaults{Width: 1.75, Depth: 0.62, Height: 1.65}, true
	case DyehouseTypeDyehouseYard:
		return dyhsDefaults{Width: 6.80, Depth: 5.60, Height: 3.40}, true
	default:
		return dyhsDefaults{}, false
	}
}

type dyhsStyleSpec struct {
	masonryRGB    [3]float32
	masonryRough  float32
	timberRGB     [3]float32
	timberRough   float32
	copperRGB     [3]float32
	copperRough   float32
	ironRGB       [3]float32
	ironRough     float32
	glazeRGB      [3]float32
	glazeRough    float32
	cloth1RGB     [3]float32
	cloth2RGB     [3]float32
	cloth3RGB     [3]float32
	linenRGB      [3]float32
	liquidRGB     [3]float32
	glowRGB       [3]float32
	glowGain      float32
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

func dyhsResolveStyle(name string) (string, dyhsStyleSpec, error) {
	s := strings.ToLower(strings.TrimSpace(name))
	if s == "" {
		s = DefaultDyehouseStyle
	}
	switch s {
	case DyehouseStyleFezTerracotta:
		return s, dyhsStyleSpec{
			masonryRGB:    [3]float32{0.80, 0.64, 0.48},
			masonryRough:  0.80,
			timberRGB:     [3]float32{0.48, 0.31, 0.18},
			timberRough:   0.60,
			copperRGB:     [3]float32{0.82, 0.47, 0.25},
			copperRough:   0.26,
			ironRGB:       [3]float32{0.19, 0.18, 0.19},
			ironRough:     0.42,
			glazeRGB:      [3]float32{0.68, 0.30, 0.17},
			glazeRough:    0.26,
			cloth1RGB:     [3]float32{0.11, 0.24, 0.56},
			cloth2RGB:     [3]float32{0.86, 0.60, 0.14},
			cloth3RGB:     [3]float32{0.14, 0.48, 0.34},
			linenRGB:      [3]float32{0.89, 0.83, 0.72},
			liquidRGB:     [3]float32{0.08, 0.19, 0.48},
			glowRGB:       [3]float32{1.00, 0.78, 0.42},
			glowGain:      2.5,
			skyZenith:     "#2b5280",
			skyHorizon:    "#d9a876",
			skyGround:     "#5c3e2a",
			fogColor:      "#8a6a4d",
			keyHex:        "#ffe0a8",
			fillHex:       "#8fb7e0",
			ambientHex:    "#94785e",
			keyIntensity:  2.6,
			fillIntensity: 1.4,
			ambientInt:    0.60,
			iblInt:        0.90,
			fogDensity:    0.007,
		}, nil
	case DyehouseStyleKyotoIndigo:
		return s, dyhsStyleSpec{
			masonryRGB:    [3]float32{0.58, 0.59, 0.58},
			masonryRough:  0.76,
			timberRGB:     [3]float32{0.26, 0.20, 0.16},
			timberRough:   0.62,
			copperRGB:     [3]float32{0.64, 0.44, 0.26},
			copperRough:   0.30,
			ironRGB:       [3]float32{0.15, 0.16, 0.18},
			ironRough:     0.40,
			glazeRGB:      [3]float32{0.22, 0.30, 0.38},
			glazeRough:    0.24,
			cloth1RGB:     [3]float32{0.09, 0.16, 0.36},
			cloth2RGB:     [3]float32{0.76, 0.32, 0.20},
			cloth3RGB:     [3]float32{0.34, 0.46, 0.32},
			linenRGB:      [3]float32{0.91, 0.88, 0.80},
			liquidRGB:     [3]float32{0.06, 0.11, 0.28},
			glowRGB:       [3]float32{1.00, 0.84, 0.58},
			glowGain:      2.3,
			skyZenith:     "#243448",
			skyHorizon:    "#98a8b5",
			skyGround:     "#2f3438",
			fogColor:      "#606d78",
			keyHex:        "#f5ebd8",
			fillHex:       "#9ab4cc",
			ambientHex:    "#6e7a85",
			keyIntensity:  2.2,
			fillIntensity: 1.5,
			ambientInt:    0.58,
			iblInt:        0.88,
			fogDensity:    0.010,
		}, nil
	case DyehouseStyleVenetianCrimson:
		return s, dyhsStyleSpec{
			masonryRGB:    [3]float32{0.84, 0.78, 0.70},
			masonryRough:  0.74,
			timberRGB:     [3]float32{0.38, 0.24, 0.16},
			timberRough:   0.56,
			copperRGB:     [3]float32{0.86, 0.62, 0.30},
			copperRough:   0.22,
			ironRGB:       [3]float32{0.17, 0.16, 0.18},
			ironRough:     0.38,
			glazeRGB:      [3]float32{0.56, 0.16, 0.18},
			glazeRough:    0.22,
			cloth1RGB:     [3]float32{0.62, 0.10, 0.16},
			cloth2RGB:     [3]float32{0.82, 0.56, 0.18},
			cloth3RGB:     [3]float32{0.12, 0.40, 0.44},
			linenRGB:      [3]float32{0.92, 0.87, 0.79},
			liquidRGB:     [3]float32{0.48, 0.06, 0.12},
			glowRGB:       [3]float32{1.00, 0.74, 0.36},
			glowGain:      2.6,
			skyZenith:     "#262038",
			skyHorizon:    "#c28868",
			skyGround:     "#3b2a26",
			fogColor:      "#6e5045",
			keyHex:        "#ffd299",
			fillHex:       "#a8b8d6",
			ambientHex:    "#856e62",
			keyIntensity:  2.4,
			fillIntensity: 1.5,
			ambientInt:    0.58,
			iblInt:        0.92,
			fogDensity:    0.008,
		}, nil
	case DyehouseStyleSaffronBazaar:
		return s, dyhsStyleSpec{
			masonryRGB:    [3]float32{0.86, 0.72, 0.50},
			masonryRough:  0.82,
			timberRGB:     [3]float32{0.56, 0.38, 0.22},
			timberRough:   0.58,
			copperRGB:     [3]float32{0.88, 0.68, 0.28},
			copperRough:   0.24,
			ironRGB:       [3]float32{0.22, 0.19, 0.17},
			ironRough:     0.44,
			glazeRGB:      [3]float32{0.78, 0.46, 0.14},
			glazeRough:    0.28,
			cloth1RGB:     [3]float32{0.90, 0.62, 0.10},
			cloth2RGB:     [3]float32{0.68, 0.15, 0.14},
			cloth3RGB:     [3]float32{0.10, 0.46, 0.56},
			linenRGB:      [3]float32{0.93, 0.86, 0.70},
			liquidRGB:     [3]float32{0.74, 0.42, 0.06},
			glowRGB:       [3]float32{1.00, 0.82, 0.40},
			glowGain:      2.7,
			skyZenith:     "#2a3860",
			skyHorizon:    "#e6a860",
			skyGround:     "#5e4224",
			fogColor:      "#947044",
			keyHex:        "#ffdc94",
			fillHex:       "#8dbcd6",
			ambientHex:    "#997d56",
			keyIntensity:  2.7,
			fillIntensity: 1.4,
			ambientInt:    0.62,
			iblInt:        0.94,
			fogDensity:    0.007,
		}, nil
	default:
		return "", dyhsStyleSpec{}, fmt.Errorf("scene: unsupported dyehouse style %q (want one of: %s)", name, strings.Join(DyehouseStyles(), ", "))
	}
}

type dyhsResolvedOpts struct {
	preset  string
	style   string
	palette dyhsStyleSpec
	width   float64
	depth   float64
	height  float64
	defDims dyhsDefaults
	seed    int64
}

func dyhsIsPosFinite(v float64) bool {
	return !math.IsNaN(v) && !math.IsInf(v, 0) && v > 0
}

func dyhsResolveOptions(opts DyehouseOptions) (dyhsResolvedOpts, error) {
	preset := strings.ToLower(strings.TrimSpace(opts.Type))
	if preset == "" {
		preset = DefaultDyehouseType
	}
	defs, ok := dyhsDefaultDims(preset)
	if !ok {
		return dyhsResolvedOpts{}, fmt.Errorf("scene: unsupported dyehouse type %q (want one of: %s)", opts.Type, strings.Join(DyehouseTypes(), ", "))
	}

	styleName, pal, err := dyhsResolveStyle(opts.Style)
	if err != nil {
		return dyhsResolvedOpts{}, err
	}

	w := opts.Width
	if w == 0 {
		w = defs.Width
	} else if !dyhsIsPosFinite(w) {
		return dyhsResolvedOpts{}, fmt.Errorf("scene: dyehouse width must be positive, got %v", opts.Width)
	}

	d := opts.Depth
	if d == 0 {
		d = defs.Depth
	} else if !dyhsIsPosFinite(d) {
		return dyhsResolvedOpts{}, fmt.Errorf("scene: dyehouse depth must be positive, got %v", opts.Depth)
	}

	h := opts.Height
	if h == 0 {
		h = defs.Height
	} else if !dyhsIsPosFinite(h) {
		return dyhsResolvedOpts{}, fmt.Errorf("scene: dyehouse height must be positive, got %v", opts.Height)
	}

	seed := opts.Seed
	if seed == 0 {
		seed = DefaultDyehouseSeed
	}

	return dyhsResolvedOpts{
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

// dyhsRNG is a deterministic xorshift64* PRNG for dyehouse prop generation.
type dyhsRNG struct {
	state uint64
}

func dyhsNewRNG(seed int64) *dyhsRNG {
	s := uint64(seed) ^ 0x445945484f555345
	if s == 0 {
		s = 0x9e3779b97f4a7c15
	}
	r := &dyhsRNG{state: s}
	r.NextU64()
	r.NextU64()
	return r
}

func (r *dyhsRNG) NextU64() uint64 {
	x := r.state
	x ^= x >> 12
	x ^= x << 25
	x ^= x >> 27
	r.state = x
	return x * 0x2545f4914f6cdd1d
}

func (r *dyhsRNG) Unit() float64 {
	return float64(r.NextU64()>>11) / float64(uint64(1)<<53)
}

func (r *dyhsRNG) RangeF(lo, hi float64) float64 {
	return lo + r.Unit()*(hi-lo)
}

// dyhsMeshBuilder accumulates geometry for one PBR material slot.
type dyhsMeshBuilder struct {
	Pos []math3d.Vec3 `json:"-" yaml:"-" xml:"-"`
	Nrm []math3d.Vec3 `json:"-" yaml:"-" xml:"-"`
	Uv  []math3d.Vec2 `json:"-" yaml:"-" xml:"-"`
	Idx []uint32      `json:"-" yaml:"-" xml:"-"`
}

type dyhsBuilderSet struct {
	masonry dyhsMeshBuilder
	timber  dyhsMeshBuilder
	copper  dyhsMeshBuilder
	iron    dyhsMeshBuilder
	glaze   dyhsMeshBuilder
	cloth1  dyhsMeshBuilder
	cloth2  dyhsMeshBuilder
	cloth3  dyhsMeshBuilder
	linen   dyhsMeshBuilder
	liquid  dyhsMeshBuilder
	glow    dyhsMeshBuilder
}

func (bs *dyhsBuilderSet) AllBuilders() []*dyhsMeshBuilder {
	return []*dyhsMeshBuilder{
		&bs.masonry,
		&bs.timber,
		&bs.copper,
		&bs.iron,
		&bs.glaze,
		&bs.cloth1,
		&bs.cloth2,
		&bs.cloth3,
		&bs.linen,
		&bs.liquid,
		&bs.glow,
	}
}

func (bs *dyhsBuilderSet) clothByIndex(i int) *dyhsMeshBuilder {
	switch ((i % 4) + 4) % 4 {
	case 0:
		return &bs.cloth1
	case 1:
		return &bs.cloth2
	case 2:
		return &bs.cloth3
	default:
		return &bs.linen
	}
}

func dyhsClamp(v, lo, hi float64) float64 {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

func dyhsVecAdd(a, b [3]float64) [3]float64 {
	return [3]float64{a[0] + b[0], a[1] + b[1], a[2] + b[2]}
}

func dyhsVecSub(a, b [3]float64) [3]float64 {
	return [3]float64{a[0] - b[0], a[1] - b[1], a[2] - b[2]}
}

func dyhsVecScale(a [3]float64, s float64) [3]float64 {
	return [3]float64{a[0] * s, a[1] * s, a[2] * s}
}

func dyhsVecDot(a, b [3]float64) float64 {
	return a[0]*b[0] + a[1]*b[1] + a[2]*b[2]
}

func dyhsVecCross(a, b [3]float64) [3]float64 {
	return [3]float64{
		a[1]*b[2] - a[2]*b[1],
		a[2]*b[0] - a[0]*b[2],
		a[0]*b[1] - a[1]*b[0],
	}
}

func dyhsVecLen(a [3]float64) float64 {
	return math.Sqrt(a[0]*a[0] + a[1]*a[1] + a[2]*a[2])
}

func dyhsVecNorm(a [3]float64) [3]float64 {
	l := dyhsVecLen(a)
	if l < 1e-12 {
		return [3]float64{0, 1, 0}
	}
	return [3]float64{a[0] / l, a[1] / l, a[2] / l}
}

func dyhsToVec3(v [3]float64) math3d.Vec3 {
	return math3d.Vec3{X: float32(v[0]), Y: float32(v[1]), Z: float32(v[2])}
}

func dyhsRotEuler(p [3]float64, rx, ry, rz float64) [3]float64 {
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

func (b *dyhsMeshBuilder) AddQuad(p0, p1, p2, p3, n [3]float64, uScale, vScale float64) {
	nn := dyhsVecNorm(n)
	base := uint32(len(b.Pos))
	nv := dyhsToVec3(nn)
	b.Pos = append(b.Pos, dyhsToVec3(p0), dyhsToVec3(p1), dyhsToVec3(p2), dyhsToVec3(p3))
	b.Nrm = append(b.Nrm, nv, nv, nv, nv)
	b.Uv = append(b.Uv,
		math3d.Vec2{X: 0, Y: 0},
		math3d.Vec2{X: float32(uScale), Y: 0},
		math3d.Vec2{X: float32(uScale), Y: float32(vScale)},
		math3d.Vec2{X: 0, Y: float32(vScale)},
	)
	b.Idx = append(b.Idx, base, base+1, base+2, base, base+2, base+3)
}

func (b *dyhsMeshBuilder) AddBox(x0, y0, z0, x1, y1, z1 float64) {
	if x1 < x0 {
		x0, x1 = x1, x0
	}
	if y1 < y0 {
		y0, y1 = y1, y0
	}
	if z1 < z0 {
		z0, z1 = z1, z0
	}
	dx, dy, dz := x1-x0, y1-y0, z1-z0
	if dx < 1e-6 || dy < 1e-6 || dz < 1e-6 {
		return
	}
	// +Z
	b.AddQuad([3]float64{x0, y0, z1}, [3]float64{x1, y0, z1}, [3]float64{x1, y1, z1}, [3]float64{x0, y1, z1}, [3]float64{0, 0, 1}, dx, dy)
	// -Z
	b.AddQuad([3]float64{x1, y0, z0}, [3]float64{x0, y0, z0}, [3]float64{x0, y1, z0}, [3]float64{x1, y1, z0}, [3]float64{0, 0, -1}, dx, dy)
	// +X
	b.AddQuad([3]float64{x1, y0, z1}, [3]float64{x1, y0, z0}, [3]float64{x1, y1, z0}, [3]float64{x1, y1, z1}, [3]float64{1, 0, 0}, dz, dy)
	// -X
	b.AddQuad([3]float64{x0, y0, z0}, [3]float64{x0, y0, z1}, [3]float64{x0, y1, z1}, [3]float64{x0, y1, z0}, [3]float64{-1, 0, 0}, dz, dy)
	// +Y
	b.AddQuad([3]float64{x0, y1, z1}, [3]float64{x1, y1, z1}, [3]float64{x1, y1, z0}, [3]float64{x0, y1, z0}, [3]float64{0, 1, 0}, dx, dz)
	// -Y
	b.AddQuad([3]float64{x0, y0, z0}, [3]float64{x1, y0, z0}, [3]float64{x1, y0, z1}, [3]float64{x0, y0, z1}, [3]float64{0, -1, 0}, dx, dz)
}

func (b *dyhsMeshBuilder) AddRotatedBox(center, size [3]float64, rx, ry, rz float64) {
	hx, hy, hz := size[0]*0.5, size[1]*0.5, size[2]*0.5
	if hx < 1e-6 || hy < 1e-6 || hz < 1e-6 {
		return
	}
	xf := func(p [3]float64) [3]float64 {
		return dyhsVecAdd(center, dyhsRotEuler(p, rx, ry, rz))
	}
	xn := func(n [3]float64) [3]float64 {
		return dyhsVecNorm(dyhsRotEuler(n, rx, ry, rz))
	}
	dx, dy, dz := size[0], size[1], size[2]
	// +Z
	b.AddQuad(xf([3]float64{-hx, -hy, hz}), xf([3]float64{hx, -hy, hz}), xf([3]float64{hx, hy, hz}), xf([3]float64{-hx, hy, hz}), xn([3]float64{0, 0, 1}), dx, dy)
	// -Z
	b.AddQuad(xf([3]float64{hx, -hy, -hz}), xf([3]float64{-hx, -hy, -hz}), xf([3]float64{-hx, hy, -hz}), xf([3]float64{hx, hy, -hz}), xn([3]float64{0, 0, -1}), dx, dy)
	// +X
	b.AddQuad(xf([3]float64{hx, -hy, hz}), xf([3]float64{hx, -hy, -hz}), xf([3]float64{hx, hy, -hz}), xf([3]float64{hx, hy, hz}), xn([3]float64{1, 0, 0}), dz, dy)
	// -X
	b.AddQuad(xf([3]float64{-hx, -hy, -hz}), xf([3]float64{-hx, -hy, hz}), xf([3]float64{-hx, hy, hz}), xf([3]float64{-hx, hy, -hz}), xn([3]float64{-1, 0, 0}), dz, dy)
	// +Y
	b.AddQuad(xf([3]float64{-hx, hy, hz}), xf([3]float64{hx, hy, hz}), xf([3]float64{hx, hy, -hz}), xf([3]float64{-hx, hy, -hz}), xn([3]float64{0, 1, 0}), dx, dz)
	// -Y
	b.AddQuad(xf([3]float64{-hx, -hy, -hz}), xf([3]float64{hx, -hy, -hz}), xf([3]float64{hx, -hy, hz}), xf([3]float64{-hx, -hy, hz}), xn([3]float64{0, -1, 0}), dx, dz)
}

func (b *dyhsMeshBuilder) AddCylinder(cx, y0, cz, rBot, rTop, h float64, segs int, capBot, capTop bool) {
	if h < 1e-6 || (rBot < 1e-6 && rTop < 1e-6) {
		return
	}
	if segs < 6 {
		segs = 6
	}
	y1 := y0 + h
	slope := (rBot - rTop) / h
	for i := range segs {
		a0 := 2.0 * math.Pi * float64(i) / float64(segs)
		a1 := 2.0 * math.Pi * float64(i+1) / float64(segs)
		c0, s0 := math.Cos(a0), math.Sin(a0)
		c1, s1 := math.Cos(a1), math.Sin(a1)

		p00 := [3]float64{cx + rBot*c0, y0, cz + rBot*s0}
		p10 := [3]float64{cx + rBot*c1, y0, cz + rBot*s1}
		p11 := [3]float64{cx + rTop*c1, y1, cz + rTop*s1}
		p01 := [3]float64{cx + rTop*c0, y1, cz + rTop*s0}
		n0 := dyhsVecNorm([3]float64{c0, slope, s0})
		n1 := dyhsVecNorm([3]float64{c1, slope, s1})
		u0 := float32(i) / float32(segs)
		u1 := float32(i+1) / float32(segs)

		base := uint32(len(b.Pos))
		b.Pos = append(b.Pos, dyhsToVec3(p00), dyhsToVec3(p10), dyhsToVec3(p11), dyhsToVec3(p01))
		b.Nrm = append(b.Nrm, dyhsToVec3(n0), dyhsToVec3(n1), dyhsToVec3(n1), dyhsToVec3(n0))
		b.Uv = append(b.Uv,
			math3d.Vec2{X: u0, Y: 0},
			math3d.Vec2{X: u1, Y: 0},
			math3d.Vec2{X: u1, Y: float32(h)},
			math3d.Vec2{X: u0, Y: float32(h)},
		)
		b.Idx = append(b.Idx, base, base+2, base+1, base, base+3, base+2)
	}
	if capTop && rTop > 1e-6 {
		centerIdx := uint32(len(b.Pos))
		b.Pos = append(b.Pos, math3d.Vec3{X: float32(cx), Y: float32(y1), Z: float32(cz)})
		b.Nrm = append(b.Nrm, math3d.Vec3{X: 0, Y: 1, Z: 0})
		b.Uv = append(b.Uv, math3d.Vec2{X: 0.5, Y: 0.5})
		ringStart := uint32(len(b.Pos))
		for i := range segs {
			a := 2.0 * math.Pi * float64(i) / float64(segs)
			c, s := math.Cos(a), math.Sin(a)
			b.Pos = append(b.Pos, math3d.Vec3{X: float32(cx + rTop*c), Y: float32(y1), Z: float32(cz + rTop*s)})
			b.Nrm = append(b.Nrm, math3d.Vec3{X: 0, Y: 1, Z: 0})
			b.Uv = append(b.Uv, math3d.Vec2{X: float32(0.5 + 0.5*c), Y: float32(0.5 + 0.5*s)})
		}
		for i := range segs {
			next := (i + 1) % segs
			b.Idx = append(b.Idx, centerIdx, ringStart+uint32(next), ringStart+uint32(i))
		}
	}
	if capBot && rBot > 1e-6 {
		centerIdx := uint32(len(b.Pos))
		b.Pos = append(b.Pos, math3d.Vec3{X: float32(cx), Y: float32(y0), Z: float32(cz)})
		b.Nrm = append(b.Nrm, math3d.Vec3{X: 0, Y: -1, Z: 0})
		b.Uv = append(b.Uv, math3d.Vec2{X: 0.5, Y: 0.5})
		ringStart := uint32(len(b.Pos))
		for i := range segs {
			a := 2.0 * math.Pi * float64(i) / float64(segs)
			c, s := math.Cos(a), math.Sin(a)
			b.Pos = append(b.Pos, math3d.Vec3{X: float32(cx + rBot*c), Y: float32(y0), Z: float32(cz + rBot*s)})
			b.Nrm = append(b.Nrm, math3d.Vec3{X: 0, Y: -1, Z: 0})
			b.Uv = append(b.Uv, math3d.Vec2{X: float32(0.5 + 0.5*c), Y: float32(0.5 + 0.5*s)})
		}
		for i := range segs {
			next := (i + 1) % segs
			b.Idx = append(b.Idx, centerIdx, ringStart+uint32(i), ringStart+uint32(next))
		}
	}
}

func (b *dyhsMeshBuilder) AddCylinderBetween(a, c [3]float64, rA, rC float64, segs int, capA, capC bool) {
	dir := dyhsVecSub(c, a)
	length := dyhsVecLen(dir)
	if length < 1e-6 || (rA < 1e-6 && rC < 1e-6) {
		return
	}
	if segs < 6 {
		segs = 6
	}
	axis := dyhsVecScale(dir, 1.0/length)
	ref := [3]float64{0, 1, 0}
	if math.Abs(dyhsVecDot(axis, ref)) > 0.96 {
		ref = [3]float64{1, 0, 0}
	}
	u := dyhsVecNorm(dyhsVecCross(axis, ref))
	v := dyhsVecNorm(dyhsVecCross(axis, u))
	slope := (rA - rC) / length

	ptAt := func(origin [3]float64, rad, ang float64) [3]float64 {
		ca, sa := math.Cos(ang), math.Sin(ang)
		return dyhsVecAdd(origin, dyhsVecAdd(dyhsVecScale(u, rad*ca), dyhsVecScale(v, rad*sa)))
	}
	nrmAt := func(ang float64) [3]float64 {
		ca, sa := math.Cos(ang), math.Sin(ang)
		radial := dyhsVecAdd(dyhsVecScale(u, ca), dyhsVecScale(v, sa))
		return dyhsVecNorm(dyhsVecAdd(radial, dyhsVecScale(axis, slope)))
	}

	for i := range segs {
		a0 := 2.0 * math.Pi * float64(i) / float64(segs)
		a1 := 2.0 * math.Pi * float64(i+1) / float64(segs)
		p00 := ptAt(a, rA, a0)
		p10 := ptAt(a, rA, a1)
		p11 := ptAt(c, rC, a1)
		p01 := ptAt(c, rC, a0)
		n0 := nrmAt(a0)
		n1 := nrmAt(a1)
		u0 := float32(i) / float32(segs)
		u1 := float32(i+1) / float32(segs)

		base := uint32(len(b.Pos))
		b.Pos = append(b.Pos, dyhsToVec3(p00), dyhsToVec3(p10), dyhsToVec3(p11), dyhsToVec3(p01))
		b.Nrm = append(b.Nrm, dyhsToVec3(n0), dyhsToVec3(n1), dyhsToVec3(n1), dyhsToVec3(n0))
		b.Uv = append(b.Uv,
			math3d.Vec2{X: u0, Y: 0},
			math3d.Vec2{X: u1, Y: 0},
			math3d.Vec2{X: u1, Y: float32(length)},
			math3d.Vec2{X: u0, Y: float32(length)},
		)
		b.Idx = append(b.Idx, base, base+1, base+2, base, base+2, base+3)
	}
	if capA && rA > 1e-6 {
		negAxis := dyhsVecScale(axis, -1)
		centerIdx := uint32(len(b.Pos))
		b.Pos = append(b.Pos, dyhsToVec3(a))
		b.Nrm = append(b.Nrm, dyhsToVec3(negAxis))
		b.Uv = append(b.Uv, math3d.Vec2{X: 0.5, Y: 0.5})
		ringStart := uint32(len(b.Pos))
		for i := range segs {
			ang := 2.0 * math.Pi * float64(i) / float64(segs)
			b.Pos = append(b.Pos, dyhsToVec3(ptAt(a, rA, ang)))
			b.Nrm = append(b.Nrm, dyhsToVec3(negAxis))
			b.Uv = append(b.Uv, math3d.Vec2{X: float32(0.5 + 0.5*math.Cos(ang)), Y: float32(0.5 + 0.5*math.Sin(ang))})
		}
		for i := range segs {
			next := (i + 1) % segs
			b.Idx = append(b.Idx, centerIdx, ringStart+uint32(next), ringStart+uint32(i))
		}
	}
	if capC && rC > 1e-6 {
		centerIdx := uint32(len(b.Pos))
		b.Pos = append(b.Pos, dyhsToVec3(c))
		b.Nrm = append(b.Nrm, dyhsToVec3(axis))
		b.Uv = append(b.Uv, math3d.Vec2{X: 0.5, Y: 0.5})
		ringStart := uint32(len(b.Pos))
		for i := range segs {
			ang := 2.0 * math.Pi * float64(i) / float64(segs)
			b.Pos = append(b.Pos, dyhsToVec3(ptAt(c, rC, ang)))
			b.Nrm = append(b.Nrm, dyhsToVec3(axis))
			b.Uv = append(b.Uv, math3d.Vec2{X: float32(0.5 + 0.5*math.Cos(ang)), Y: float32(0.5 + 0.5*math.Sin(ang))})
		}
		for i := range segs {
			next := (i + 1) % segs
			b.Idx = append(b.Idx, centerIdx, ringStart+uint32(i), ringStart+uint32(next))
		}
	}
}

func (b *dyhsMeshBuilder) AddSphere(center [3]float64, rx, ry, rz float64, rings, segs int) {
	if rx < 1e-6 || ry < 1e-6 || rz < 1e-6 {
		return
	}
	if rings < 4 {
		rings = 4
	}
	if segs < 6 {
		segs = 6
	}
	base := uint32(len(b.Pos))
	for r := 0; r <= rings; r++ {
		v := float64(r) / float64(rings)
		phi := math.Pi * v
		sp, cp := math.Sin(phi), math.Cos(phi)
		for s := 0; s <= segs; s++ {
			u := float64(s) / float64(segs)
			theta := 2.0 * math.Pi * u
			ct, st := math.Cos(theta), math.Sin(theta)
			nx, ny, nz := sp*ct, cp, sp*st
			p := [3]float64{center[0] + rx*nx, center[1] + ry*ny, center[2] + rz*nz}
			n := dyhsVecNorm([3]float64{nx / rx, ny / ry, nz / rz})
			b.Pos = append(b.Pos, dyhsToVec3(p))
			b.Nrm = append(b.Nrm, dyhsToVec3(n))
			b.Uv = append(b.Uv, math3d.Vec2{X: float32(u), Y: float32(v)})
		}
	}
	stride := uint32(segs + 1)
	for r := 0; r < rings; r++ {
		for s := 0; s < segs; s++ {
			i0 := base + uint32(r)*stride + uint32(s)
			i1 := i0 + 1
			i2 := i0 + stride
			i3 := i2 + 1
			if r > 0 {
				b.Idx = append(b.Idx, i0, i1, i2)
			}
			if r < rings-1 {
				b.Idx = append(b.Idx, i1, i3, i2)
			}
		}
	}
}

func (b *dyhsMeshBuilder) AddTorus(center [3]float64, majorR, minorR float64, majorSegs, minorSegs int, rx, ry, rz float64) {
	if majorR < 1e-6 || minorR < 1e-6 {
		return
	}
	if majorSegs < 8 {
		majorSegs = 8
	}
	if minorSegs < 5 {
		minorSegs = 5
	}
	base := uint32(len(b.Pos))
	for i := 0; i <= majorSegs; i++ {
		u := float64(i) / float64(majorSegs)
		theta := 2.0 * math.Pi * u
		ct, st := math.Cos(theta), math.Sin(theta)
		for j := 0; j <= minorSegs; j++ {
			v := float64(j) / float64(minorSegs)
			phi := 2.0 * math.Pi * v
			cp, sp := math.Cos(phi), math.Sin(phi)
			r := majorR + minorR*cp
			lp := [3]float64{r * ct, minorR * sp, r * st}
			ln := [3]float64{cp * ct, sp, cp * st}
			p := dyhsVecAdd(center, dyhsRotEuler(lp, rx, ry, rz))
			n := dyhsVecNorm(dyhsRotEuler(ln, rx, ry, rz))
			b.Pos = append(b.Pos, dyhsToVec3(p))
			b.Nrm = append(b.Nrm, dyhsToVec3(n))
			b.Uv = append(b.Uv, math3d.Vec2{X: float32(u * 2.0), Y: float32(v)})
		}
	}
	stride := uint32(minorSegs + 1)
	for i := 0; i < majorSegs; i++ {
		for j := 0; j < minorSegs; j++ {
			i0 := base + uint32(i)*stride + uint32(j)
			i1 := i0 + 1
			i2 := i0 + stride
			i3 := i2 + 1
			b.Idx = append(b.Idx, i0, i2, i1, i1, i2, i3)
		}
	}
}

func (b *dyhsMeshBuilder) AddLathe(cx, y0, cz float64, profile [][2]float64, segs int) {
	if len(profile) < 2 {
		return
	}
	if segs < 8 {
		segs = 8
	}
	for k := 0; k < len(profile)-1; k++ {
		r0, py0 := profile[k][0], y0+profile[k][1]
		r1, py1 := profile[k+1][0], y0+profile[k+1][1]
		dr := r1 - r0
		dy := py1 - py0
		segLen := math.Hypot(dr, dy)
		if segLen < 1e-6 || (r0 < 1e-6 && r1 < 1e-6) {
			continue
		}
		nr := dy / segLen
		ny := -dr / segLen
		v0 := float32(k) / float32(len(profile)-1)
		v1 := float32(k+1) / float32(len(profile)-1)
		for i := range segs {
			a0 := 2.0 * math.Pi * float64(i) / float64(segs)
			a1 := 2.0 * math.Pi * float64(i+1) / float64(segs)
			c0, s0 := math.Cos(a0), math.Sin(a0)
			c1, s1 := math.Cos(a1), math.Sin(a1)
			p00 := [3]float64{cx + r0*c0, py0, cz + r0*s0}
			p10 := [3]float64{cx + r0*c1, py0, cz + r0*s1}
			p11 := [3]float64{cx + r1*c1, py1, cz + r1*s1}
			p01 := [3]float64{cx + r1*c0, py1, cz + r1*s0}
			n0 := dyhsVecNorm([3]float64{nr * c0, ny, nr * s0})
			n1 := dyhsVecNorm([3]float64{nr * c1, ny, nr * s1})
			u0 := float32(i) / float32(segs)
			u1 := float32(i+1) / float32(segs)

			base := uint32(len(b.Pos))
			b.Pos = append(b.Pos, dyhsToVec3(p00), dyhsToVec3(p10), dyhsToVec3(p11), dyhsToVec3(p01))
			b.Nrm = append(b.Nrm, dyhsToVec3(n0), dyhsToVec3(n1), dyhsToVec3(n1), dyhsToVec3(n0))
			b.Uv = append(b.Uv,
				math3d.Vec2{X: u0, Y: v0},
				math3d.Vec2{X: u1, Y: v0},
				math3d.Vec2{X: u1, Y: v1},
				math3d.Vec2{X: u0, Y: v1},
			)
			b.Idx = append(b.Idx, base, base+2, base+1, base, base+3, base+2)
		}
	}
}

// addDrapedCloth builds a hanging woven silk/linen banner looped over a horizontal bar
// at y = barY along the X axis, hanging down on both front (+Z) and back (-Z) sides
// with soft vertical pleat ripples and gentle breeze sway.
func (b *dyhsMeshBuilder) addDrapedCloth(cx, barY, cz, width, dropFront, dropBack, poleR, swayAmp, phase float64, segsX, segsY int) {
	if width < 0.04 || (dropFront < 0.04 && dropBack < 0.04) {
		return
	}
	if segsX < 4 {
		segsX = 4
	}
	if segsY < 6 {
		segsY = 6
	}
	// Top arch looping over the horizontal pole.
	archSteps := 6
	hw := width * 0.5
	rLoop := poleR + 0.008
	for j := 0; j < archSteps; j++ {
		t0 := float64(j) / float64(archSteps)
		t1 := float64(j+1) / float64(archSteps)
		ang0 := math.Pi * t0
		ang1 := math.Pi * t1
		z0, y0 := cz+rLoop*math.Cos(ang0), barY+rLoop*math.Sin(ang0)
		z1, y1 := cz+rLoop*math.Cos(ang1), barY+rLoop*math.Sin(ang1)
		n0 := dyhsVecNorm([3]float64{0, math.Sin(ang0), math.Cos(ang0)})
		n1 := dyhsVecNorm([3]float64{0, math.Sin(ang1), math.Cos(ang1)})
		for i := 0; i < segsX; i++ {
			u0 := float64(i) / float64(segsX)
			u1 := float64(i+1) / float64(segsX)
			x0 := cx - hw + width*u0
			x1 := cx - hw + width*u1
			base := uint32(len(b.Pos))
			b.Pos = append(b.Pos,
				dyhsToVec3([3]float64{x0, y0, z0}),
				dyhsToVec3([3]float64{x1, y0, z0}),
				dyhsToVec3([3]float64{x1, y1, z1}),
				dyhsToVec3([3]float64{x0, y1, z1}),
			)
			b.Nrm = append(b.Nrm, dyhsToVec3(n0), dyhsToVec3(n0), dyhsToVec3(n1), dyhsToVec3(n1))
			b.Uv = append(b.Uv,
				math3d.Vec2{X: float32(u0), Y: float32(t0 * 0.15)},
				math3d.Vec2{X: float32(u1), Y: float32(t0 * 0.15)},
				math3d.Vec2{X: float32(u1), Y: float32(t1 * 0.15)},
				math3d.Vec2{X: float32(u0), Y: float32(t1 * 0.15)},
			)
			b.Idx = append(b.Idx, base, base+1, base+2, base, base+2, base+3)
		}
	}

	// Hanging panels on +Z (side=+1) and -Z (side=-1).
	addPanel := func(drop, side float64) {
		if drop < 0.04 {
			return
		}
		evalPt := func(u, v float64) [3]float64 {
			x := cx - hw + width*u
			y := barY - drop*v
			pleat := 0.014 * v * math.Sin(u*math.Pi*3.0+phase)
			sway := swayAmp * v * v * math.Sin(v*math.Pi*0.85+phase)
			z := cz + side*(rLoop+0.004*v) + pleat + sway
			return [3]float64{x, y, z}
		}
		base := uint32(len(b.Pos))
		for iy := 0; iy <= segsY; iy++ {
			v := float64(iy) / float64(segsY)
			for ix := 0; ix <= segsX; ix++ {
				u := float64(ix) / float64(segsX)
				p := evalPt(u, v)
				du := 0.02
				dv := 0.02
				pu := dyhsVecSub(evalPt(min(1, u+du), v), evalPt(max(0, u-du), v))
				pv := dyhsVecSub(evalPt(u, min(1, v+dv)), evalPt(u, max(0, v-dv)))
				var n [3]float64
				if side > 0 {
					n = dyhsVecNorm(dyhsVecCross(pv, pu))
				} else {
					n = dyhsVecNorm(dyhsVecCross(pu, pv))
				}
				b.Pos = append(b.Pos, dyhsToVec3(p))
				b.Nrm = append(b.Nrm, dyhsToVec3(n))
				b.Uv = append(b.Uv, math3d.Vec2{X: float32(u), Y: float32(v * drop)})
			}
		}
		stride := uint32(segsX + 1)
		for iy := 0; iy < segsY; iy++ {
			for ix := 0; ix < segsX; ix++ {
				i0 := base + uint32(iy)*stride + uint32(ix)
				i1 := i0 + 1
				i2 := i0 + stride
				i3 := i2 + 1
				if side > 0 {
					b.Idx = append(b.Idx, i0, i2, i1, i1, i2, i3)
				} else {
					b.Idx = append(b.Idx, i0, i1, i2, i1, i3, i2)
				}
			}
		}
	}

	addPanel(dropFront, 1.0)
	addPanel(dropBack, -1.0)
}

func (b *dyhsMeshBuilder) ScaleShift(sx, sy, sz, dy float64) {
	if len(b.Pos) == 0 {
		return
	}
	invX, invY, invZ := 1.0/sx, 1.0/sy, 1.0/sz
	needNorm := math.Abs(sx-sy) > 1e-6 || math.Abs(sy-sz) > 1e-6
	for i := range b.Pos {
		b.Pos[i].X = float32(float64(b.Pos[i].X) * sx)
		b.Pos[i].Y = float32(float64(b.Pos[i].Y)*sy + dy)
		b.Pos[i].Z = float32(float64(b.Pos[i].Z) * sz)
		if needNorm {
			n := dyhsVecNorm([3]float64{
				float64(b.Nrm[i].X) * invX,
				float64(b.Nrm[i].Y) * invY,
				float64(b.Nrm[i].Z) * invZ,
			})
			b.Nrm[i] = dyhsToVec3(n)
		}
	}
}

func (b *dyhsMeshBuilder) InternalAppendFrom(src *dyhsMeshBuilder, offset [3]float64, rx, ry, rz, scale float64) {
	if len(src.Pos) == 0 || len(src.Idx) == 0 {
		return
	}
	base := uint32(len(b.Pos))
	for i := range src.Pos {
		p := [3]float64{
			float64(src.Pos[i].X) * scale,
			float64(src.Pos[i].Y) * scale,
			float64(src.Pos[i].Z) * scale,
		}
		pr := dyhsVecAdd(offset, dyhsRotEuler(p, rx, ry, rz))
		n := [3]float64{
			float64(src.Nrm[i].X),
			float64(src.Nrm[i].Y),
			float64(src.Nrm[i].Z),
		}
		nr := dyhsVecNorm(dyhsRotEuler(n, rx, ry, rz))
		b.Pos = append(b.Pos, dyhsToVec3(pr))
		b.Nrm = append(b.Nrm, dyhsToVec3(nr))
		b.Uv = append(b.Uv, src.Uv[i])
	}
	for _, idx := range src.Idx {
		b.Idx = append(b.Idx, base+idx)
	}
}

func dyhsAppendSet(dst, src *dyhsBuilderSet, offset [3]float64, rx, ry, rz, scale float64) {
	dstAll := dst.AllBuilders()
	srcAll := src.AllBuilders()
	for i := range dstAll {
		dstAll[i].InternalAppendFrom(srcAll[i], offset, rx, ry, rz, scale)
	}
}

func dyhsSetBoundsY(bs *dyhsBuilderSet) (float64, float64) {
	minY := math.Inf(1)
	maxY := math.Inf(-1)
	for _, b := range bs.AllBuilders() {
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

// -----------------------------------------------------------------------------
// Reusable craft sub-assemblies
// -----------------------------------------------------------------------------

// dyhsAddCourtyardLantern builds a pierced copper-and-iron hanging dyehouse lantern
// with warm emissive core suspended from topAnchor.
func dyhsAddCourtyardLantern(bs *dyhsBuilderSet, topAnchor [3]float64, dropLen, radius float64) {
	x, yTop, z := topAnchor[0], topAnchor[1], topAnchor[2]
	if dropLen < 0.12 {
		dropLen = 0.12
	}
	if radius < 0.06 {
		radius = 0.06
	}
	bodyH := radius * 2.1
	yCap := yTop - dropLen
	yBot := yCap - bodyH

	// Suspension ring and iron chain rod.
	bs.iron.AddTorus([3]float64{x, yTop - 0.015, z}, 0.020, 0.005, 10, 5, math.Pi*0.5, 0, 0)
	bs.iron.AddCylinder(x, yCap+0.07, z, 0.007, 0.007, max(0.03, dropLen-0.08), 8, true, true)
	// Hammered copper domed cupola cap.
	capProf := [][2]float64{
		{radius * 1.18, 0.0},
		{radius * 0.92, 0.030},
		{radius * 0.42, 0.068},
		{0.018, 0.090},
	}
	bs.copper.AddLathe(x, yCap, z, capProf, 14)
	bs.copper.AddLathe(x, yCap, z, [][2]float64{{0, 0}, {radius * 1.18, 0}}, 14)
	bs.copper.AddTorus([3]float64{x, yCap, z}, radius*1.12, 0.008, 14, 6, 0, 0, 0)
	// Bottom finial cup.
	bs.copper.AddCylinder(x, yBot-0.025, z, radius*0.32, radius*0.92, 0.025, 12, true, true)
	bs.copper.AddSphere([3]float64{x, yBot - 0.040, z}, 0.018, 0.022, 0.018, 5, 8)
	// Four wrought-iron cage ribs around the glowing glass cylinder.
	for i := range 4 {
		ang := float64(i) * math.Pi * 0.5
		rx := x + radius*0.98*math.Cos(ang)
		rz := z + radius*0.98*math.Sin(ang)
		bs.iron.AddCylinder(rx, yBot, rz, 0.006, 0.006, bodyH, 6, true, true)
	}
	// Warm glowing emissive lantern core.
	bs.glow.AddCylinder(x, yBot+0.012, z, radius*0.74, radius*0.78, bodyH-0.024, 12, true, true)
}

// dyhsAddPigmentJar builds a lathed glazed terracotta dye jar with rolled lip,
// optional cork/linen cloth stopper, and twin loop handles.
func dyhsAddPigmentJar(bs *dyhsBuilderSet, baseCenter [3]float64, radius, height float64, withClothCap bool, clothSlot int) {
	x, y0, z := baseCenter[0], baseCenter[1], baseCenter[2]
	prof := [][2]float64{
		{radius * 0.58, 0.0},
		{radius * 0.78, height * 0.14},
		{radius * 1.00, height * 0.42},
		{radius * 0.94, height * 0.68},
		{radius * 0.52, height * 0.84},
		{radius * 0.56, height * 0.95},
		{radius * 0.66, height * 1.00},
		{radius * 0.46, height * 0.99},
	}
	bs.glaze.AddLathe(x, y0, z, prof, 14)
	// The mouth runs on down into the stopper.
	bs.glaze.AddLathe(x, y0, z, [][2]float64{{radius * 0.46, height * 0.99}, {radius * 0.41, height * 0.96}}, 14)
	bs.glaze.AddCylinder(x, y0, z, radius*0.58, radius*0.58, 0.008, 12, true, false)

	// Twin terracotta loop handles on shoulder.
	for _, side := range []float64{-1, 1} {
		bs.glaze.AddTorus(
			[3]float64{x + side*radius*0.76, y0 + height*0.72, z},
			radius*0.20, radius*0.055, 10, 5, math.Pi*0.5, 0, 0,
		)
	}

	if withClothCap {
		cb := bs.clothByIndex(clothSlot)
		cb.AddCylinder(x, y0+height*0.92, z, radius*0.58, radius*0.50, height*0.10, 12, false, true)
		bs.linen.AddTorus([3]float64{x, y0 + height*0.93, z}, radius*0.55, 0.008, 12, 5, 0, 0, 0)
	} else {
		bs.timber.AddCylinder(x, y0+height*0.94, z, radius*0.42, radius*0.46, height*0.10, 10, true, true)
	}
}

// dyhsAddStirringPaddle builds a wooden dyer's stirring paddle with long cylindrical shaft
// and flared flat mixing blade.
func dyhsAddStirringPaddle(bs *dyhsBuilderSet, pBot, pTop [3]float64, bladeW float64) {
	dir := dyhsVecSub(pTop, pBot)
	length := dyhsVecLen(dir)
	if length < 0.25 {
		return
	}
	axis := dyhsVecScale(dir, 1.0/length)
	// Shaft from 25% to top.
	shaftStart := dyhsVecAdd(pBot, dyhsVecScale(axis, length*0.24))
	bs.timber.AddCylinderBetween(shaftStart, pTop, 0.018, 0.016, 10, true, true)
	// Copper grip collar near top.
	collarA := dyhsVecAdd(pTop, dyhsVecScale(axis, -0.10))
	collarB := dyhsVecAdd(pTop, dyhsVecScale(axis, -0.05))
	bs.copper.AddCylinderBetween(collarA, collarB, 0.021, 0.021, 10, true, true)
	// Flat paddle blade built in local frame and aligned to axis.
	bladeLen := length * 0.28
	bladeMid := dyhsVecAdd(pBot, dyhsVecScale(axis, bladeLen*0.5))
	// Compute orientation angles matching axis.
	yaw := math.Atan2(axis[0], axis[2])
	horiz := math.Hypot(axis[0], axis[2])
	tilt := math.Atan2(horiz, axis[1])
	bs.timber.AddRotatedBox(bladeMid, [3]float64{bladeW, bladeLen, 0.018}, tilt, yaw, 0)
}

// dyhsAddBambooPole builds a horizontal bamboo pole with subtle node rings and twine lashings.
func dyhsAddBambooPole(bs *dyhsBuilderSet, a, c [3]float64, radius float64, nodes int) {
	bs.timber.AddCylinderBetween(a, c, radius, radius*0.94, 10, true, true)
	if nodes < 2 {
		return
	}
	dir := dyhsVecSub(c, a)
	for i := 1; i < nodes; i++ {
		t := float64(i) / float64(nodes)
		pt := dyhsVecAdd(a, dyhsVecScale(dir, t))
		p0 := dyhsVecAdd(pt, dyhsVecScale(dyhsVecNorm(dir), -0.012))
		p1 := dyhsVecAdd(pt, dyhsVecScale(dyhsVecNorm(dir), 0.012))
		bs.timber.AddCylinderBetween(p0, p1, radius*1.12, radius*1.12, 10, true, true)
	}
}

// dyhsAddFabricBolt builds a rolled bolt of dyed silk or linen fabric wrapped around a wooden core
// with twine ties at both ends.
func dyhsAddFabricBolt(bs *dyhsBuilderSet, center [3]float64, length, radius float64, clothSlot int, rx, ry, rz float64) {
	var local dyhsBuilderSet
	hl := length * 0.5
	// Inner wooden dowel protruding slightly at both ends.
	local.timber.AddCylinderBetween([3]float64{-hl - 0.035, 0, 0}, [3]float64{hl + 0.035, 0, 0}, radius*0.26, radius*0.26, 8, true, true)
	// Rolled woven textile cylinder.
	cb := local.clothByIndex(clothSlot)
	cb.AddCylinderBetween([3]float64{-hl, 0, 0}, [3]float64{hl, 0, 0}, radius, radius, 14, true, true)
	// Twine binding bands near ends.
	for _, bx := range []float64{-hl * 0.68, hl * 0.68} {
		local.linen.AddCylinderBetween([3]float64{bx - 0.010, 0, 0}, [3]float64{bx + 0.010, 0, 0}, radius*1.04, radius*1.04, 12, true, true)
	}
	dyhsAppendSet(bs, &local, center, rx, ry, rz, 1.0)
}

// -----------------------------------------------------------------------------
// BuildDyehouse entry point
// -----------------------------------------------------------------------------

// BuildDyehouse generates a deterministic procedural historical textile dyehouse
// prop asset aligned flush to y = 0 with clean UVs, outward unit normals, tangents,
// and multi-material PBR slots.
func BuildDyehouse(opts DyehouseOptions) (*scenemodel.Built, DyehouseReport, error) {
	norm, err := dyhsResolveOptions(opts)
	if err != nil {
		return nil, DyehouseReport{}, err
	}

	rng := dyhsNewRNG(norm.seed)
	var bs dyhsBuilderSet

	switch norm.preset {
	case DyehouseTypeDyeVat:
		dyhsBuildDyeVat(&bs, norm.defDims.Width, norm.defDims.Depth, norm.defDims.Height, rng)
	case DyehouseTypeDryingRack:
		dyhsBuildDryingRack(&bs, norm.defDims.Width, norm.defDims.Depth, norm.defDims.Height, rng)
	case DyehouseTypeIndigoCauldron:
		dyhsBuildIndigoCauldron(&bs, norm.defDims.Width, norm.defDims.Depth, norm.defDims.Height, rng)
	case DyehouseTypeFabricBoltShelf:
		dyhsBuildFabricBoltShelf(&bs, norm.defDims.Width, norm.defDims.Depth, norm.defDims.Height, rng)
	case DyehouseTypePigmentBench:
		dyhsBuildPigmentBench(&bs, norm.defDims.Width, norm.defDims.Depth, norm.defDims.Height, rng)
	case DyehouseTypeClothWringer:
		dyhsBuildClothWringer(&bs, norm.defDims.Width, norm.defDims.Depth, norm.defDims.Height, rng)
	case DyehouseTypeDyeJarRack:
		dyhsBuildDyeJarRack(&bs, norm.defDims.Width, norm.defDims.Depth, norm.defDims.Height, rng)
	case DyehouseTypeDyehouseYard:
		dyhsBuildDyehouseYard(&bs, norm.defDims.Width, norm.defDims.Depth, norm.defDims.Height, rng)
	}

	sx := norm.width / norm.defDims.Width
	sy := norm.height / norm.defDims.Height
	sz := norm.depth / norm.defDims.Depth

	minY, _ := dyhsSetBoundsY(&bs)
	dy := 0.0
	if !math.IsInf(minY, 0) {
		dy = -minY * sy
	}
	for _, b := range bs.AllBuilders() {
		b.ScaleShift(sx, sy, sz, dy)
	}

	pal := norm.palette
	type dyhsSlot struct {
		name         string
		builder      *dyhsMeshBuilder
		color        math3d.Vec4
		roughness    float32
		metallic     float32
		emissive     math3d.Vec3
		transmission float32
		ior          float32
		alphaMode    render3d.AlphaMode
		doubleSided  bool
	}

	slots := []dyhsSlot{
		{
			name:      "courtyard_masonry",
			builder:   &bs.masonry,
			color:     math3d.Vec4{X: pal.masonryRGB[0], Y: pal.masonryRGB[1], Z: pal.masonryRGB[2], W: 1.0},
			roughness: pal.masonryRough,
			metallic:  0.02,
		},
		{
			name:      "damp_timber",
			builder:   &bs.timber,
			color:     math3d.Vec4{X: pal.timberRGB[0], Y: pal.timberRGB[1], Z: pal.timberRGB[2], W: 1.0},
			roughness: pal.timberRough,
			metallic:  0.02,
		},
		{
			name:      "hammered_copper",
			builder:   &bs.copper,
			color:     math3d.Vec4{X: pal.copperRGB[0], Y: pal.copperRGB[1], Z: pal.copperRGB[2], W: 1.0},
			roughness: pal.copperRough,
			metallic:  0.90,
		},
		{
			name:      "wrought_iron",
			builder:   &bs.iron,
			color:     math3d.Vec4{X: pal.ironRGB[0], Y: pal.ironRGB[1], Z: pal.ironRGB[2], W: 1.0},
			roughness: pal.ironRough,
			metallic:  0.85,
		},
		{
			name:      "terracotta_glaze",
			builder:   &bs.glaze,
			color:     math3d.Vec4{X: pal.glazeRGB[0], Y: pal.glazeRGB[1], Z: pal.glazeRGB[2], W: 1.0},
			roughness: pal.glazeRough,
			metallic:  0.04,
		},
		{
			name:        "dyed_silk_primary",
			builder:     &bs.cloth1,
			color:       math3d.Vec4{X: pal.cloth1RGB[0], Y: pal.cloth1RGB[1], Z: pal.cloth1RGB[2], W: 1.0},
			roughness:   0.60,
			metallic:    0.03,
			doubleSided: true,
		},
		{
			name:        "dyed_silk_secondary",
			builder:     &bs.cloth2,
			color:       math3d.Vec4{X: pal.cloth2RGB[0], Y: pal.cloth2RGB[1], Z: pal.cloth2RGB[2], W: 1.0},
			roughness:   0.58,
			metallic:    0.03,
			doubleSided: true,
		},
		{
			name:        "dyed_linen_accent",
			builder:     &bs.cloth3,
			color:       math3d.Vec4{X: pal.cloth3RGB[0], Y: pal.cloth3RGB[1], Z: pal.cloth3RGB[2], W: 1.0},
			roughness:   0.70,
			metallic:    0.02,
			doubleSided: true,
		},
		{
			name:        "raw_linen",
			builder:     &bs.linen,
			color:       math3d.Vec4{X: pal.linenRGB[0], Y: pal.linenRGB[1], Z: pal.linenRGB[2], W: 1.0},
			roughness:   0.82,
			metallic:    0.01,
			doubleSided: true,
		},
		{
			name:         "dye_bath_liquid",
			builder:      &bs.liquid,
			color:        math3d.Vec4{X: pal.liquidRGB[0], Y: pal.liquidRGB[1], Z: pal.liquidRGB[2], W: 0.78},
			roughness:    0.07,
			metallic:     0.02,
			transmission: 0.55,
			ior:          1.34,
			alphaMode:    render3d.AlphaBlend,
			doubleSided:  true,
		},
		{
			name:      "lantern_glow",
			builder:   &bs.glow,
			color:     math3d.Vec4{X: pal.glowRGB[0], Y: pal.glowRGB[1], Z: pal.glowRGB[2], W: 1.0},
			roughness: 0.16,
			metallic:  0.02,
			emissive: math3d.Vec3{
				X: pal.glowRGB[0] * pal.glowGain,
				Y: pal.glowRGB[1] * pal.glowGain,
				Z: pal.glowRGB[2] * pal.glowGain,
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
			return nil, DyehouseReport{}, fmt.Errorf("scene: dyehouse %s %s tangents: %w", norm.preset, sl.name, err)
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
		return nil, DyehouseReport{}, fmt.Errorf("scene: dyehouse %q produced no geometry", norm.preset)
	}

	nodeName := "dyehouse_" + strings.ReplaceAll(norm.preset, "-", "_")
	layerRoot := scene3d.NewNode("main")
	meshNode := scene3d.NewNode(nodeName)
	if err := layerRoot.AddChild(meshNode); err != nil {
		return nil, DyehouseReport{}, err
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

	report := DyehouseReport{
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
// Preset 1: dye-vat — Stepped masonry/timber dye basin with glossy pigment bath & paddles
// -----------------------------------------------------------------------------

func dyhsBuildDyeVat(bs *dyhsBuilderSet, w, d, h float64, rng *dyhsRNG) {
	outerR := min(w, d) * 0.44
	innerR := outerR * 0.72
	plinthH := 0.10
	wallH := h * 0.80

	// Stepped square/octagonal ground plinth beneath the masonry vat.
	hw := w * 0.48
	hd := d * 0.48
	bs.masonry.AddBox(-hw, 0, -hd, hw, plinthH, hd)
	bs.masonry.AddCylinder(0, plinthH, 0, outerR*1.06, outerR*1.02, 0.08, 12, true, true)

	// Stepped circular masonry vat body with recessed inner well.
	vatProf := [][2]float64{
		{outerR * 1.00, 0.0},
		{outerR * 0.96, wallH * 0.55},
		{outerR * 1.02, wallH * 0.86},
		{outerR * 1.05, wallH},
		{innerR * 1.04, wallH},
		{innerR * 0.98, wallH * 0.92},
		{innerR * 0.94, wallH * 0.25},
		{0, wallH * 0.25},
	}
	bs.masonry.AddLathe(0, plinthH+0.07, 0, vatProf, 18)

	// Decorative wrought-iron tension bands & copper rivets around the vat waist.
	for _, frac := range []float64{0.34, 0.72} {
		by := plinthH + 0.07 + wallH*frac
		bs.iron.AddTorus([3]float64{0, by, 0}, outerR*0.99, 0.015, 20, 6, 0, 0, 0)
	}

	// Timber rim rest cleats on opposite sides of the vat lip.
	rimY := plinthH + 0.07 + wallH
	bs.timber.AddBox(-outerR*0.92, rimY, -0.055, outerR*0.92, rimY+0.032, 0.055)
	bs.iron.AddBox(-outerR*0.94, rimY-0.01, -0.062, -outerR*0.84, rimY+0.038, 0.062)
	bs.iron.AddBox(outerR*0.84, rimY-0.01, -0.062, outerR*0.94, rimY+0.038, 0.062)

	// Glossy translucent dye bath liquid surface with concentric ripple rings.
	liqY := rimY - 0.11
	bs.liquid.AddCylinder(0, liqY-0.025, 0, innerR*0.96, innerR*0.97, 0.025, 20, false, true)
	bs.liquid.AddTorus([3]float64{0.06, liqY + 0.002, -0.04}, innerR*0.34, 0.006, 18, 5, 0, 0, 0)
	bs.liquid.AddTorus([3]float64{-0.04, liqY + 0.002, 0.05}, innerR*0.58, 0.005, 18, 5, 0, 0, 0)

	// Two wooden stirring paddles: one plunged into the dye liquor, one resting across the rim.
	tiltJit := rng.RangeF(-0.06, 0.06)
	dyhsAddStirringPaddle(bs,
		[3]float64{-0.14, liqY - 0.14, 0.10},
		[3]float64{0.34 + tiltJit, rimY + 0.30, -0.22},
		0.11,
	)
	dyhsAddStirringPaddle(bs,
		[3]float64{-outerR * 0.86, rimY + 0.05, 0.24},
		[3]float64{outerR * 0.88, rimY + 0.05, 0.30 + tiltJit},
		0.10,
	)

	// Draped swatch of freshly dyed silk hanging over the front-right vat rim.
	bs.cloth1.addDrapedCloth(0.28, rimY+0.01, outerR*0.88, 0.34, 0.44, 0.16, 0.035, 0.025, rng.RangeF(0, 3.14), 6, 8)

	// Glazed terracotta pigment jar & copper ladle resting on the plinth corner.
	dyhsAddPigmentJar(bs, [3]float64{-hw + 0.17, plinthH, hd - 0.17}, 0.11, 0.28, true, 1)
	bs.copper.AddSphere([3]float64{hw - 0.18, plinthH + 0.05, hd - 0.18}, 0.075, 0.048, 0.075, 6, 10)
	bs.copper.AddCylinderBetween(
		[3]float64{hw - 0.18, plinthH + 0.05, hd - 0.18},
		[3]float64{hw - 0.06, plinthH + 0.32, hd - 0.30},
		0.010, 0.012, 8, true, true,
	)
}

// -----------------------------------------------------------------------------
// Preset 2: drying-rack — Tall timber & bamboo drying frame with draped cloth banners
// -----------------------------------------------------------------------------

func dyhsBuildDryingRack(bs *dyhsBuilderSet, w, d, h float64, rng *dyhsRNG) {
	hw := w * 0.48
	hd := d * 0.46
	postW := 0.095
	topBarY := h - 0.14
	midBarY := h * 0.56

	// Heavy timber ground sleepers and mortised cross-feet on left and right ends.
	for _, sx := range []float64{-hw + 0.10, hw - 0.10} {
		bs.timber.AddBox(sx-0.065, 0, -hd, sx+0.065, 0.085, hd)
		// Stone foot pads under sleeper ends.
		bs.masonry.AddBox(sx-0.08, 0, -hd-0.02, sx+0.08, 0.04, -hd+0.12)
		bs.masonry.AddBox(sx-0.08, 0, hd-0.12, sx+0.08, 0.04, hd+0.02)
		// Main vertical timber upright post.
		bs.timber.AddBox(sx-postW*0.5, 0.08, -postW*0.5, sx+postW*0.5, h-0.04, postW*0.5)
		// Copper cap finial on upright.
		bs.copper.AddBox(sx-postW*0.58, h-0.05, -postW*0.58, sx+postW*0.58, h, postW*0.58)
		// Diagonal A-frame knee struts front & back.
		bs.timber.AddCylinderBetween([3]float64{sx, 0.08, -hd + 0.08}, [3]float64{sx, h * 0.46, -0.04}, 0.032, 0.028, 8, true, true)
		bs.timber.AddCylinderBetween([3]float64{sx, 0.08, hd - 0.08}, [3]float64{sx, h * 0.46, 0.04}, 0.032, 0.028, 8, true, true)
		// Iron collar straps at sleeper and cross-bar joints.
		bs.iron.AddBox(sx-postW*0.56, 0.07, -postW*0.56, sx+postW*0.56, 0.13, postW*0.56)
		bs.iron.AddBox(sx-postW*0.56, topBarY-0.05, -postW*0.56, sx+postW*0.56, topBarY+0.05, postW*0.56)
	}

	// Lower longitudinal tie-beam for structural rigidity.
	bs.timber.AddBox(-hw+0.10, 0.14, -0.035, hw-0.10, 0.21, 0.035)
	// Corner timber knee braces at top.
	bs.timber.AddCylinderBetween([3]float64{-hw + 0.12, topBarY - 0.36, 0}, [3]float64{-hw + 0.46, topBarY, 0}, 0.026, 0.026, 8, true, true)
	bs.timber.AddCylinderBetween([3]float64{hw - 0.12, topBarY - 0.36, 0}, [3]float64{hw - 0.46, topBarY, 0}, 0.026, 0.026, 8, true, true)

	// Upper and offset mid-tier bamboo drying poles with node rings and twine lashings.
	dyhsAddBambooPole(bs, [3]float64{-hw - 0.08, topBarY, 0}, [3]float64{hw + 0.08, topBarY, 0}, 0.032, 7)
	dyhsAddBambooPole(bs, [3]float64{-hw - 0.04, midBarY, 0.16}, [3]float64{hw + 0.04, midBarY, 0.16}, 0.024, 6)
	// Twine lashings where poles meet uprights.
	for _, sx := range []float64{-hw + 0.10, hw - 0.10} {
		bs.linen.AddTorus([3]float64{sx, topBarY, 0}, 0.058, 0.012, 10, 5, 0, math.Pi*0.5, 0)
		// Bracket arm for mid-tier pole.
		bs.timber.AddBox(sx-0.025, midBarY-0.04, 0, sx+0.025, midBarY+0.02, 0.22)
	}

	// Four tall dyed silk & linen banners hanging from the upper bamboo pole.
	bannerCount := 4
	usableW := w - 0.50
	stepX := usableW / float64(bannerCount)
	for i := range bannerCount {
		bx := -usableW*0.5 + stepX*(float64(i)+0.5)
		bw := stepX * 0.78
		dropF := h*0.56 + rng.RangeF(-0.14, 0.14)
		dropB := h*0.44 + rng.RangeF(-0.10, 0.12)
		phase := rng.RangeF(0, math.Pi*2.0)
		cb := bs.clothByIndex(i)
		cb.addDrapedCloth(bx, topBarY, 0, bw, dropF, dropB, 0.034, 0.032, phase, 7, 10)
		// Small wooden drying hem-rod weight at bottom of front drape.
		bs.timber.AddCylinderBetween(
			[3]float64{bx - bw*0.46, topBarY - dropF, 0.042},
			[3]float64{bx + bw*0.46, topBarY - dropF, 0.042},
			0.009, 0.009, 8, true, true,
		)
	}

	// Two shorter accent cloths draped over the mid-tier front bamboo pole.
	bs.cloth2.addDrapedCloth(-usableW*0.26, midBarY, 0.16, 0.44, 0.72, 0.48, 0.026, 0.022, rng.RangeF(0, 6.28), 6, 8)
	bs.cloth1.addDrapedCloth(usableW*0.28, midBarY, 0.16, 0.40, 0.66, 0.42, 0.026, 0.022, rng.RangeF(0, 6.28), 6, 8)

	// Hanging iron bracket & warm courtyard lantern on the right upright post.
	armX := hw - 0.10
	armY := h - 0.24
	bs.iron.AddCylinderBetween([3]float64{armX, armY, 0}, [3]float64{armX, armY, 0.34}, 0.012, 0.010, 8, true, true)
	bs.iron.AddCylinderBetween([3]float64{armX, armY - 0.18, 0.04}, [3]float64{armX, armY, 0.24}, 0.009, 0.009, 6, true, true)
	dyhsAddCourtyardLantern(bs, [3]float64{armX, armY, 0.32}, 0.16, 0.075)
}

// -----------------------------------------------------------------------------
// Preset 3: indigo-cauldron — Hammered copper indigo cauldron over glowing masonry hearth
// -----------------------------------------------------------------------------

func dyhsBuildIndigoCauldron(bs *dyhsBuilderSet, w, d, h float64, rng *dyhsRNG) {
	baseR := min(w, d) * 0.44
	hearthH := h * 0.34
	cauldR := baseR * 0.86
	cauldRimY := h * 0.84

	// Circular masonry firebox / hearth ring with brick collar.
	bs.masonry.AddCylinder(0, 0, 0, baseR*1.04, baseR*0.98, 0.07, 16, true, true)
	// Hearth wall built as segmented masonry arc leaving a front (+Z) stoking arch.
	segs := 14
	for i := range segs {
		a0 := 2.0 * math.Pi * float64(i) / float64(segs)
		a1 := 2.0 * math.Pi * float64(i+1) / float64(segs)
		am := 0.5 * (a0 + a1)
		// Leave stoking opening facing +Z (around pi/2).
		if math.Sin(am) > 0.72 {
			continue
		}
		cx := baseR * 0.84 * math.Cos(am)
		cz := baseR * 0.84 * math.Sin(am)
		bs.masonry.AddRotatedBox([3]float64{cx, 0.07 + hearthH*0.5, cz}, [3]float64{0.18, hearthH, 0.22}, 0, -am, 0)
	}
	// Stone coping ring atop hearth.
	bs.masonry.AddTorus([3]float64{0, 0.07 + hearthH, 0}, baseR*0.84, 0.055, 18, 6, 0, 0, 0)

	// Glowing ember bed & charred firewood logs inside the hearth.
	bs.glow.AddCylinder(0, 0.07, 0, baseR*0.52, baseR*0.44, 0.08, 12, true, true)
	for i := range 5 {
		ang := float64(i)*1.25 + rng.RangeF(-0.2, 0.2)
		ex := baseR * 0.26 * math.Cos(ang)
		ez := baseR * 0.26 * math.Sin(ang)
		bs.glow.AddSphere([3]float64{ex, 0.14, ez}, 0.065, 0.042, 0.055, 5, 8)
	}
	bs.timber.AddCylinderBetween([3]float64{-0.14, 0.12, 0.10}, [3]float64{0.16, 0.14, 0.36}, 0.032, 0.028, 8, true, true)
	bs.timber.AddCylinderBetween([3]float64{0.10, 0.12, 0.06}, [3]float64{-0.12, 0.15, 0.34}, 0.028, 0.025, 8, true, true)

	// Heavy wrought-iron tripod cradle supporting the copper cauldron.
	for i := range 3 {
		ang := float64(i)*2.0*math.Pi/3.0 + math.Pi*0.25
		lx := baseR * 0.94 * math.Cos(ang)
		lz := baseR * 0.94 * math.Sin(ang)
		bs.iron.AddCylinderBetween([3]float64{lx, 0.04, lz}, [3]float64{lx * 0.86, cauldRimY - 0.12, lz * 0.86}, 0.022, 0.018, 8, true, true)
	}
	bs.iron.AddTorus([3]float64{0, cauldRimY - 0.12, 0}, cauldR*0.92, 0.018, 18, 6, 0, 0, 0)

	// Wide hammered-copper indigo cauldron (lathed belly & rolled lip).
	cauldBaseY := hearthH + 0.02
	cauldH := cauldRimY - cauldBaseY
	cauldProf := [][2]float64{
		{0, 0.0},
		{cauldR * 0.58, cauldH * 0.06},
		{cauldR * 0.90, cauldH * 0.28},
		{cauldR * 1.00, cauldH * 0.56},
		{cauldR * 0.92, cauldH * 0.84},
		{cauldR * 1.02, cauldH * 0.96},
		{cauldR * 0.96, cauldH * 1.00},
		{cauldR * 0.86, cauldH * 0.94},
		{cauldR * 0.82, cauldH * 0.35},
	}
	bs.copper.AddLathe(0, cauldBaseY, 0, cauldProf, 20)
	// Inside bottom of the cauldron, under the dye bath.
	bs.copper.AddLathe(0, cauldBaseY, 0, [][2]float64{{cauldR * 0.82, cauldH * 0.35}, {cauldR * 0.54, cauldH * 0.12}, {0, cauldH * 0.09}}, 20)

	// Twin riveted wrought-iron lifting rings on cauldron sides.
	for _, side := range []float64{-1, 1} {
		bs.iron.AddBox(side*cauldR*0.94-0.02, cauldRimY-0.14, -0.04, side*cauldR*0.94+0.02, cauldRimY-0.06, 0.04)
		bs.iron.AddTorus([3]float64{side * (cauldR*0.98 + 0.03), cauldRimY - 0.14, 0}, 0.055, 0.011, 12, 5, 0, math.Pi*0.5, 0)
	}

	// Glossy translucent steaming indigo dye bath inside cauldron.
	liqY := cauldRimY - 0.075
	bs.liquid.AddCylinder(0, liqY-0.02, 0, cauldR*0.84, cauldR*0.85, 0.02, 18, false, true)
	bs.liquid.AddTorus([3]float64{0, liqY + 0.002, 0}, cauldR*0.42, 0.006, 16, 5, 0, 0, 0)

	// Wooden skimming paddle & bamboo cloth-lifting pole leaning into the cauldron.
	dyhsAddStirringPaddle(bs,
		[3]float64{-0.10, liqY - 0.12, -0.06},
		[3]float64{0.34, h + 0.04, 0.14 + rng.RangeF(-0.04, 0.04)},
		0.10,
	)
	// Small bundle of indigo-dyed yarn / cloth coiled on a masonry step beside hearth.
	bs.cloth1.AddTorus([3]float64{-baseR * 0.78, 0.11, baseR * 0.62}, 0.095, 0.038, 14, 6, 0, 0, 0)
	dyhsAddPigmentJar(bs, [3]float64{baseR * 0.80, 0.0, baseR * 0.56}, 0.095, 0.24, false, 0)
}

// -----------------------------------------------------------------------------
// Preset 4: fabric-bolt-shelf — Tall timber weaver's shelf stacked with dyed silk bolts
// -----------------------------------------------------------------------------

func dyhsBuildFabricBoltShelf(bs *dyhsBuilderSet, w, d, h float64, rng *dyhsRNG) {
	hw := w * 0.48
	hd := d * 0.46
	postT := 0.065
	shelfCount := 4

	// Base masonry/timber plinth feet.
	bs.masonry.AddBox(-hw, 0, -hd, hw, 0.06, hd)

	// Four vertical corner timber posts + center divider stile.
	for _, px := range []float64{-hw + postT*0.5, 0, hw - postT*0.5} {
		for _, pz := range []float64{-hd + postT*0.5, hd - postT*0.5} {
			bs.timber.AddBox(px-postT*0.5, 0.06, pz-postT*0.5, px+postT*0.5, h-0.08, pz+postT*0.5)
		}
		// Side cross-rails between front and rear posts.
		bs.timber.AddBox(px-0.02, 0.12, -hd+postT, px+0.02, 0.18, hd-postT)
		bs.timber.AddBox(px-0.02, h-0.16, -hd+postT, px+0.02, h-0.10, hd-postT)
	}

	// Slatted timber rear backing panel.
	bs.timber.AddBox(-hw+0.04, 0.08, -hd+0.01, hw-0.04, h-0.08, -hd+0.035)
	// Crown cornice & hammered-copper corner brackets.
	bs.timber.AddBox(-hw-0.04, h-0.08, -hd-0.04, hw+0.04, h, hd+0.04)
	for _, sx := range []float64{-hw + 0.04, hw - 0.04} {
		bs.iron.AddBox(sx-0.04, h-0.14, hd-0.05, sx+0.04, h-0.06, hd+0.01)
		bs.copper.AddSphere([3]float64{sx, h + 0.02, hd}, 0.024, 0.024, 0.024, 5, 8)
	}

	// Four shelf decks loaded with stacked cylindrical bolts of dyed silk and linen.
	usableH := h - 0.24
	for s := range shelfCount {
		sy := 0.16 + float64(s)*(usableH/float64(shelfCount))
		bs.timber.AddBox(-hw+0.02, sy, -hd+0.03, hw-0.02, sy+0.035, hd-0.02)
		// Front retaining lip rail.
		bs.timber.AddBox(-hw+0.04, sy+0.035, hd-0.045, hw-0.04, sy+0.055, hd-0.02)

		// Left bay: horizontal stacked bolts along X.
		boltY := sy + 0.035 + 0.078
		for row := range 2 {
			rCount := 3 - row
			for j := range rCount {
				bz := -0.14 + float64(j)*0.15 + float64(row)*0.075
				by := boltY + float64(row)*0.125
				if by+0.08 > sy+usableH/float64(shelfCount)-0.02 {
					continue
				}
				slot := (s*3 + j + row) % 4
				dyhsAddFabricBolt(bs,
					[3]float64{-hw*0.50 + rng.RangeF(-0.02, 0.02), by, bz},
					hw*0.76, 0.074, slot, 0, rng.RangeF(-0.04, 0.04), 0,
				)
			}
		}

		// Right bay: standing/angled bolts + folded swatch stacks.
		for k := range 3 {
			bx := 0.20 + float64(k)*0.27
			if bx > hw-0.14 {
				break
			}
			slot := (s + k + 1) % 4
			dyhsAddFabricBolt(bs,
				[3]float64{bx, sy + 0.035 + 0.08, rng.RangeF(-0.06, 0.06)},
				d*0.74, 0.076, slot, 0, math.Pi*0.5+rng.RangeF(-0.05, 0.05), 0,
			)
		}
	}

	// Unrolled dyed silk swatch cascading over the second shelf edge.
	swatchY := 0.16 + (usableH / float64(shelfCount)) + 0.055
	bs.cloth1.addDrapedCloth(-hw*0.45, swatchY, hd-0.02, 0.34, 0.38, 0.06, 0.018, 0.016, rng.RangeF(0, 3.14), 5, 7)

	// Overhead hanging brass-and-iron inspection lantern mounted to the top cornice.
	bs.iron.AddCylinderBetween([3]float64{0, h - 0.04, hd}, [3]float64{0, h - 0.04, hd + 0.24}, 0.011, 0.010, 8, true, true)
	dyhsAddCourtyardLantern(bs, [3]float64{0, h - 0.04, hd + 0.22}, 0.14, 0.065)
}

// -----------------------------------------------------------------------------
// Preset 5: pigment-bench — Dyer's pigment grinding & color-mixing workbench
// -----------------------------------------------------------------------------

func dyhsBuildPigmentBench(bs *dyhsBuilderSet, w, d, h float64, rng *dyhsRNG) {
	hw := w * 0.48
	hd := d * 0.46
	tableY := h * 0.72
	legW := 0.085

	// Heavy timber workbench legs, lower stretcher shelf, and thick plank tabletop.
	for _, lx := range []float64{-hw + 0.09, hw - 0.09} {
		for _, lz := range []float64{-hd + 0.08, hd - 0.08} {
			bs.timber.AddBox(lx-legW*0.5, 0, lz-legW*0.5, lx+legW*0.5, tableY-0.04, lz+legW*0.5)
			bs.iron.AddBox(lx-legW*0.54, 0, lz-legW*0.54, lx+legW*0.54, 0.05, lz+legW*0.54)
		}
	}
	// Lower storage shelf.
	bs.timber.AddBox(-hw+0.06, 0.20, -hd+0.06, hw-0.06, 0.245, hd-0.06)
	// Apron rails and thick planked workbench top with copper edge trim.
	bs.timber.AddBox(-hw+0.08, tableY-0.14, -hd+0.08, hw-0.08, tableY-0.05, hd-0.08)
	bs.timber.AddBox(-hw, tableY-0.055, -hd, hw, tableY, hd)
	bs.copper.AddBox(-hw-0.006, tableY-0.058, hd-0.012, hw+0.006, tableY+0.004, hd+0.006)

	// Raised rear swatch rail holding sample dyed silk test strips.
	railY := h - 0.06
	for _, px := range []float64{-hw + 0.14, hw - 0.14} {
		bs.timber.AddBox(px-0.028, tableY, -hd+0.05, px+0.028, h, -hd+0.10)
	}
	dyhsAddBambooPole(bs, [3]float64{-hw + 0.10, railY, -hd + 0.08}, [3]float64{hw - 0.10, railY, -hd + 0.08}, 0.018, 5)
	for i := range 5 {
		sx := -hw*0.64 + float64(i)*(w*0.30)
		if sx > hw-0.22 {
			break
		}
		cb := bs.clothByIndex(i)
		cb.addDrapedCloth(sx, railY, -hd+0.08, 0.14, 0.24, 0.14, 0.020, 0.010, rng.RangeF(0, 6.28), 4, 6)
	}

	// Carved stone pigment mortar & pestle on the left side of the bench.
	mx, mz := -hw*0.48, 0.04
	mortarProf := [][2]float64{
		{0.11, 0.0},
		{0.15, 0.06},
		{0.16, 0.14},
		{0.14, 0.16},
		{0.11, 0.15},
		{0.09, 0.06},
	}
	bs.masonry.AddLathe(mx, tableY, mz, mortarProf, 14)
	bs.masonry.AddLathe(mx, tableY, mz, [][2]float64{{0.09, 0.06}, {0, 0.055}}, 14)
	// Ground raw pigment mound inside mortar + tilted pestle.
	bs.cloth2.AddSphere([3]float64{mx, tableY + 0.09, mz}, 0.095, 0.045, 0.095, 5, 10)
	bs.masonry.AddCylinderBetween([3]float64{mx - 0.02, tableY + 0.08, mz}, [3]float64{mx + 0.12, tableY + 0.28, mz - 0.06}, 0.024, 0.018, 10, true, true)

	// Two glazed ceramic dye-mixing bowls filled with translucent dye bath liquid.
	for i, bx := range []float64{0.02, 0.36} {
		bz := 0.06 + rng.RangeF(-0.04, 0.04)
		bowlProf := [][2]float64{
			{0.08, 0.0},
			{0.13, 0.04},
			{0.14, 0.11},
			{0.125, 0.115},
			{0.105, 0.04},
		}
		bs.glaze.AddLathe(bx, tableY, bz, bowlProf, 14)
		bs.glaze.AddLathe(bx, tableY, bz, [][2]float64{{0.105, 0.04}, {0, 0.032}}, 14)
		bs.liquid.AddCylinder(bx, tableY+0.072, bz, 0.115, 0.118, 0.016, 14, false, true)
		if i == 0 {
			// Copper pigment scoop resting beside bowl.
			bs.copper.AddCylinderBetween([3]float64{bx - 0.12, tableY + 0.02, bz + 0.16}, [3]float64{bx + 0.08, tableY + 0.02, bz + 0.18}, 0.008, 0.008, 8, true, true)
			bs.copper.AddSphere([3]float64{bx + 0.10, tableY + 0.025, bz + 0.18}, 0.032, 0.018, 0.028, 5, 8)
		}
	}

	// Folded linen cloth stack on the right edge of the bench.
	for layer := range 3 {
		ly := tableY + float64(layer)*0.028
		bs.clothByIndex(layer+1).AddBox(hw-0.36, ly, -0.14, hw-0.08, ly+0.026, 0.16)
	}

	// Four glazed terracotta pigment jars stored along the lower shelf.
	for i := range 4 {
		jx := -hw*0.66 + float64(i)*(w*0.21)
		dyhsAddPigmentJar(bs, [3]float64{jx, 0.245, rng.RangeF(-0.08, 0.08)}, 0.105, 0.26+rng.RangeF(-0.02, 0.04), i%2 == 0, i)
	}
}

// -----------------------------------------------------------------------------
// Preset 6: cloth-wringer — Traditional wooden & wrought-iron roller mangle press
// -----------------------------------------------------------------------------

func dyhsBuildClothWringer(bs *dyhsBuilderSet, w, d, h float64, rng *dyhsRNG) {
	hw := w * 0.44
	hd := d * 0.46
	frameX := hw * 0.78
	postW := 0.10
	rollerBotY := h * 0.48
	rollerTopY := rollerBotY + 0.19
	beamY := h * 0.78

	// Heavy timber base skids with iron bolt plates.
	for _, sx := range []float64{-frameX, frameX} {
		bs.timber.AddBox(sx-0.065, 0, -hd, sx+0.065, 0.09, hd)
		bs.masonry.AddBox(sx-0.08, 0, -hd-0.01, sx+0.08, 0.03, hd+0.01)
		// Twin slotted vertical timber uprights on each side.
		bs.timber.AddBox(sx-postW*0.5, 0.09, -postW*0.55, sx+postW*0.5, beamY+0.08, postW*0.55)
		// Diagonal side braces.
		bs.timber.AddCylinderBetween([3]float64{sx, 0.09, -hd + 0.08}, [3]float64{sx, rollerBotY, -0.05}, 0.028, 0.025, 8, true, true)
		bs.timber.AddCylinderBetween([3]float64{sx, 0.09, hd - 0.08}, [3]float64{sx, rollerBotY, 0.05}, 0.028, 0.025, 8, true, true)
		// Iron axle bearing blocks.
		bs.iron.AddBox(sx-0.06, rollerBotY-0.06, -0.07, sx+0.06, rollerTopY+0.06, 0.07)
	}

	// Top heavy timber press cross-beam with twin wrought-iron tension screws & T-handles.
	bs.timber.AddBox(-frameX-0.08, beamY, -0.075, frameX+0.08, beamY+0.11, 0.075)
	for _, sx := range []float64{-frameX * 0.56, frameX * 0.56} {
		bs.iron.AddCylinder(sx, rollerTopY+0.06, 0, 0.024, 0.024, h-rollerTopY-0.10, 10, true, true)
		bs.copper.AddCylinder(sx, beamY+0.11, 0, 0.044, 0.044, 0.035, 10, true, true)
		// Crossbar turn-handle at top of tension screw.
		bs.timber.AddCylinderBetween([3]float64{sx - 0.14, h - 0.04, 0}, [3]float64{sx + 0.14, h - 0.04, 0}, 0.016, 0.016, 8, true, true)
	}

	// Twin horizontal hardwood wringer rollers with copper ferrules.
	rollerR := 0.088
	for _, ry := range []float64{rollerBotY, rollerTopY} {
		bs.timber.AddCylinderBetween([3]float64{-frameX + 0.06, ry, 0}, [3]float64{frameX - 0.06, ry, 0}, rollerR, rollerR, 16, true, true)
		bs.copper.AddCylinderBetween([3]float64{-frameX + 0.05, ry, 0}, [3]float64{-frameX + 0.10, ry, 0}, rollerR*1.03, rollerR*1.03, 14, true, true)
		bs.copper.AddCylinderBetween([3]float64{frameX - 0.10, ry, 0}, [3]float64{frameX - 0.05, ry, 0}, rollerR*1.03, rollerR*1.03, 14, true, true)
		// Central iron axle shaft.
		bs.iron.AddCylinderBetween([3]float64{-frameX - 0.08, ry, 0}, [3]float64{frameX + 0.14, ry, 0}, 0.022, 0.022, 10, true, true)
	}

	// Spoked wrought-iron flywheel & wooden hand-crank on the right (+X) side.
	wheelX := frameX + 0.13
	wheelR := 0.24
	bs.iron.AddTorus([3]float64{wheelX, rollerBotY, 0}, wheelR, 0.018, 18, 6, 0, math.Pi*0.5, 0)
	for i := range 6 {
		ang := float64(i) * math.Pi / 3.0
		bs.iron.AddCylinderBetween(
			[3]float64{wheelX, rollerBotY, 0},
			[3]float64{wheelX, rollerBotY + wheelR*math.Cos(ang), wheelR * math.Sin(ang)},
			0.011, 0.011, 6, true, true,
		)
	}
	// Wooden crank handle protruding from flywheel rim.
	bs.timber.AddCylinderBetween([3]float64{wheelX, rollerBotY + wheelR*0.76, 0}, [3]float64{wheelX + 0.15, rollerBotY + wheelR*0.76, 0}, 0.018, 0.016, 8, true, true)

	// Wet dyed silk cloth feeding through the wringer rollers & draping down front/back.
	nipY := 0.5 * (rollerBotY + rollerTopY)
	bs.cloth1.addDrapedCloth(0, nipY, 0, frameX*1.45, nipY-0.30, nipY-0.36, 0.092, 0.022, rng.RangeF(0, 6.28), 7, 8)

	// Wooden drip-catch trough beneath the rollers filled with translucent dye liquor.
	troughY := 0.10
	troughH := 0.18
	bs.timber.AddBox(-frameX+0.08, troughY, -hd*0.62, frameX-0.08, troughY+0.03, hd*0.62)
	bs.timber.AddBox(-frameX+0.08, troughY, -hd*0.62, frameX-0.08, troughY+troughH, -hd*0.56)
	bs.timber.AddBox(-frameX+0.08, troughY, hd*0.56, frameX-0.08, troughY+troughH, hd*0.62)
	bs.timber.AddBox(-frameX+0.08, troughY, -hd*0.62, -frameX+0.13, troughY+troughH, hd*0.62)
	bs.timber.AddBox(frameX-0.13, troughY, -hd*0.62, frameX-0.08, troughY+troughH, hd*0.62)
	bs.liquid.AddBox(-frameX+0.13, troughY+0.03, -hd*0.56, frameX-0.13, troughY+troughH-0.04, hd*0.56)
}

// -----------------------------------------------------------------------------
// Preset 7: dye-jar-rack — Tiered timber & iron rack loaded with glazed pigment jars
// -----------------------------------------------------------------------------

func dyhsBuildDyeJarRack(bs *dyhsBuilderSet, w, d, h float64, rng *dyhsRNG) {
	hw := w * 0.48
	hd := d * 0.46
	postW := 0.072

	// Ground plinth & four vertical timber posts.
	bs.masonry.AddBox(-hw, 0, -hd, hw, 0.055, hd)
	for _, px := range []float64{-hw + postW*0.5, hw - postW*0.5} {
		for _, pz := range []float64{-hd + postW*0.5, hd - postW*0.5} {
			bs.timber.AddBox(px-postW*0.5, 0.055, pz-postW*0.5, px+postW*0.5, h-0.06, pz+postW*0.5)
		}
		// Side X-bracing iron rods.
		bs.iron.AddCylinderBetween([3]float64{px, 0.14, -hd + 0.06}, [3]float64{px, h - 0.18, hd - 0.06}, 0.009, 0.009, 6, true, true)
		bs.iron.AddCylinderBetween([3]float64{px, 0.14, hd - 0.06}, [3]float64{px, h - 0.18, -hd + 0.06}, 0.009, 0.009, 6, true, true)
	}
	// Top cornice cap & rear iron tie-bar.
	bs.timber.AddBox(-hw-0.03, h-0.065, -hd-0.03, hw+0.03, h, hd+0.03)

	// Three shelf tiers with front safety guard rails and varied glazed terracotta pigment jars.
	shelfYs := []float64{0.14, h * 0.42, h * 0.70}
	for s, sy := range shelfYs {
		bs.timber.AddBox(-hw+0.03, sy, -hd+0.03, hw-0.03, sy+0.035, hd-0.03)
		// Wrought-iron front guard bar.
		bs.iron.AddCylinderBetween([3]float64{-hw + 0.04, sy + 0.11, hd - 0.03}, [3]float64{hw - 0.04, sy + 0.11, hd - 0.03}, 0.009, 0.009, 8, true, true)

		jarCount := 4 + (s % 2)
		span := w - 0.34
		for j := range jarCount {
			jx := -span*0.5 + (float64(j)+0.5)*(span/float64(jarCount))
			jz := rng.RangeF(-0.04, 0.04)
			jr := 0.105 - float64(s)*0.012 + rng.RangeF(-0.008, 0.008)
			jh := 0.30 - float64(s)*0.03 + rng.RangeF(-0.02, 0.03)
			dyhsAddPigmentJar(bs, [3]float64{jx, sy + 0.035, jz}, jr, jh, (s+j)%2 == 0, s+j)
		}
	}

	// Copper ladle hanging from left-side iron peg.
	bs.iron.AddCylinderBetween([3]float64{-hw, h * 0.62, 0}, [3]float64{-hw - 0.10, h * 0.62, 0}, 0.009, 0.009, 6, true, true)
	bs.copper.AddCylinderBetween([3]float64{-hw - 0.08, h * 0.62, 0}, [3]float64{-hw - 0.08, h*0.62 - 0.34, 0}, 0.008, 0.008, 8, true, true)
	bs.copper.AddSphere([3]float64{-hw - 0.08, h*0.62 - 0.36, 0}, 0.055, 0.036, 0.055, 5, 10)

	// Hanging warm courtyard lantern mounted at the top-right front cornice.
	bs.iron.AddCylinderBetween([3]float64{hw - 0.10, h - 0.04, hd}, [3]float64{hw - 0.10, h - 0.04, hd + 0.22}, 0.010, 0.009, 8, true, true)
	dyhsAddCourtyardLantern(bs, [3]float64{hw - 0.10, h - 0.04, hd + 0.20}, 0.14, 0.064)
}

// -----------------------------------------------------------------------------
// Preset 8: dyehouse-yard — Complete composed historical textile dyehouse courtyard
// -----------------------------------------------------------------------------

func dyhsBuildDyehouseYard(bs *dyhsBuilderSet, w, d, h float64, rng *dyhsRNG) {
	hw := w * 0.5
	hd := d * 0.5
	floorH := 0.10
	wallT := 0.24

	// Flagstone courtyard floor slab with raised stone paving tiles & shallow drainage channel.
	bs.masonry.AddBox(-hw, 0, -hd, hw, floorH, hd)
	cols, rows := 8, 7
	tw := (w - 0.24) / float64(cols)
	td := (d - 0.24) / float64(rows)
	for r := range rows {
		for c := range cols {
			x0 := -hw + 0.12 + float64(c)*tw
			z0 := -hd + 0.12 + float64(r)*td
			if (r+c)%2 == 0 {
				bs.masonry.AddBox(x0+0.015, floorH, z0+0.015, x0+tw-0.015, floorH+0.012, z0+td-0.015)
			} else {
				bs.glaze.AddBox(x0+0.02, floorH, z0+0.02, x0+tw-0.02, floorH+0.008, z0+td-0.02)
			}
		}
	}

	// L-shaped weathered masonry courtyard walls along Rear (-Z) and Left (-X) with terracotta coping.
	bs.masonry.AddBox(-hw, floorH, -hd, hw, h-0.14, -hd+wallT)
	bs.glaze.AddBox(-hw-0.03, h-0.14, -hd-0.03, hw+0.03, h-0.04, -hd+wallT+0.04)

	bs.masonry.AddBox(-hw, floorH, -hd+wallT, -hw+wallT, h-0.14, hd)
	bs.glaze.AddBox(-hw-0.03, h-0.14, -hd+wallT, -hw+wallT+0.04, h-0.04, hd+0.03)

	// Recessed masonry pilasters along rear wall.
	for _, px := range []float64{-hw + 0.35, -0.45, 1.45, hw - 0.35} {
		bs.masonry.AddBox(px-0.14, floorH, -hd+wallT, px+0.14, h-0.14, -hd+wallT+0.09)
	}

	// Overhead timber & bamboo courtyard pergola beams spanning from rear/left walls.
	beamY := h - 0.22
	bs.timber.AddBox(-hw+wallT, beamY, -0.40, hw-0.15, beamY+0.14, -0.24)
	bs.timber.AddBox(-hw+wallT, beamY, 1.35, hw-0.15, beamY+0.14, 1.51)
	// Front-right timber pergola column supporting the outer beam.
	bs.masonry.AddBox(hw-0.36, floorH, 1.24, hw-0.10, floorH+0.34, 1.62)
	bs.timber.AddBox(hw-0.30, floorH+0.34, 1.36, hw-0.16, beamY+0.14, 1.50)

	// Overhead bamboo shade rafters + hanging warm courtyard lanterns.
	for i := range 6 {
		rx := -hw + 0.65 + float64(i)*((w-1.15)/5.0)
		dyhsAddBambooPole(bs, [3]float64{rx, beamY + 0.14, -hd + wallT}, [3]float64{rx, beamY + 0.14, 1.56}, 0.026, 6)
	}
	dyhsAddCourtyardLantern(bs, [3]float64{-0.95, beamY, 1.43}, 0.42, 0.10)
	dyhsAddCourtyardLantern(bs, [3]float64{1.35, beamY, -0.32}, 0.48, 0.10)

	// Overhead sun-shade dyed silk banner draped across the front pergola beam.
	bs.cloth2.addDrapedCloth(0.30, beamY+0.08, 1.43, 1.25, 0.56, 0.34, 0.08, 0.035, rng.RangeF(0, 6.28), 7, 7)

	// 1. Twin stepped masonry dye vats in the central courtyard workspace.
	var vat1 dyhsBuilderSet
	dyhsBuildDyeVat(&vat1, 1.55, 1.55, 0.96, rng)
	dyhsAppendSet(bs, &vat1, [3]float64{-0.75, floorH, 0.72}, 0, 0.18, 0, 0.92)

	var vat2 dyhsBuilderSet
	dyhsBuildDyeVat(&vat2, 1.55, 1.55, 0.96, rng)
	dyhsAppendSet(bs, &vat2, [3]float64{0.92, floorH, 0.88}, 0, -0.45, 0, 0.86)

	// 2. Tall cloth drying rack with draped silk banners in the rear-right courtyard bay.
	var rack dyhsBuilderSet
	dyhsBuildDryingRack(&rack, 2.60, 0.95, 2.65, rng)
	dyhsAppendSet(bs, &rack, [3]float64{1.62, floorH, -1.55}, 0, -0.10, 0, 0.94)

	// 3. Hammered copper indigo cauldron over glowing firebox in the front-left corner.
	var cauldron dyhsBuilderSet
	dyhsBuildIndigoCauldron(&cauldron, 1.30, 1.30, 1.25, rng)
	dyhsAppendSet(bs, &cauldron, [3]float64{-2.28, floorH, 1.58}, 0, 0.42, 0, 0.94)

	// 4. Pigment mortar & mixing bench along the left courtyard wall.
	var bench dyhsBuilderSet
	dyhsBuildPigmentBench(&bench, 1.95, 0.85, 1.18, rng)
	dyhsAppendSet(bs, &bench, [3]float64{-hw + wallT + 0.52, floorH, -0.25}, 0, math.Pi*0.5, 0, 0.96)

	// 5. Tiered dye jar rack along the rear-left wall.
	var jars dyhsBuilderSet
	dyhsBuildDyeJarRack(&jars, 1.75, 0.62, 1.65, rng)
	dyhsAppendSet(bs, &jars, [3]float64{-1.45, floorH, -hd + wallT + 0.38}, 0, 0, 0, 0.95)

	// 6. Wooden roller cloth wringer beside the right-hand dye vat.
	var wringer dyhsBuilderSet
	dyhsBuildClothWringer(&wringer, 1.45, 0.88, 1.42, rng)
	dyhsAppendSet(bs, &wringer, [3]float64{2.32, floorH, 0.35}, 0, -math.Pi*0.42, 0, 0.90)
}

// -----------------------------------------------------------------------------
// Companion NSGo Game v4 .scene.yaml builder with dyehouse courtyard lighting
// -----------------------------------------------------------------------------

// BuildDyehouseSceneDoc builds an NSGo Game v4 SceneDoc showcasing the generated
// dyehouse prop GLB asset under style-matched lighting.
func BuildDyehouseSceneDoc(glbRelPath string, report DyehouseReport) *sceneformat.SceneDoc {
	cx := 0.5 * (report.Bounds.Min[0] + report.Bounds.Max[0])
	cy := 0.5 * (report.Bounds.Min[1] + report.Bounds.Max[1])
	cz := 0.5 * (report.Bounds.Min[2] + report.Bounds.Max[2])

	spanX := max(0.8, report.Bounds.Max[0]-report.Bounds.Min[0])
	spanY := max(0.8, report.Bounds.Max[1]-report.Bounds.Min[1])
	spanZ := max(0.8, report.Bounds.Max[2]-report.Bounds.Min[2])
	radius := 0.5 * math.Sqrt(spanX*spanX+spanY*spanY+spanZ*spanZ)
	dist := max(2.2, radius*2.45)

	az := 0.48
	el := 0.26
	camX := cx + dist*math.Sin(az)*math.Cos(el)
	camY := max(0.95, cy+dist*math.Sin(el))
	camZ := cz + dist*math.Cos(az)*math.Cos(el)
	camPitch, camYaw := dyhsLookAtEuler(camX, camY, camZ, cx, cy, cz)

	_, pal, err := dyhsResolveStyle(report.Style)
	if err != nil {
		_, pal, _ = dyhsResolveStyle(DefaultDyehouseStyle)
	}

	fov := float32(45)
	near := float32(0.05)
	far := float32(max(160.0, dist*14.0))

	ambInt := pal.ambientInt
	iblInt := pal.iblInt
	keyInt := pal.keyIntensity
	fillInt := pal.fillIntensity
	expVal := float32(1.04)
	fogMaxOp := float32(0.24)

	modelID := "dyehouse_" + strings.ReplaceAll(report.Type, "-", "_")

	objects := []sceneformat.ObjectDoc{
		{
			ID:   "hero_cam",
			Name: "Hero Camera",
			X:    dyhsRoundF32(camX),
			Y:    dyhsRoundF32(camY),
			PosZ: dyhsRoundF32(camZ),
			RotX: dyhsRoundF32(camPitch),
			RotY: dyhsRoundF32(camYaw),
			Camera: &sceneformat.Camera3DDoc{
				FOV:     &fov,
				Near:    &near,
				Far:     &far,
				Current: true,
			},
		},
		{
			ID:   "courtyard_key",
			Name: "Courtyard Sun Key",
			X:    dyhsRoundF32(cx - dist*0.55),
			Y:    dyhsRoundF32(cy + dist*1.15),
			PosZ: dyhsRoundF32(cz + dist*0.65),
			RotX: -0.68,
			RotY: -0.52,
			Light: &sceneformat.LightDoc{
				Kind:      sceneformat.LightDirectional,
				Color:     pal.keyHex,
				Intensity: &keyInt,
				Shadows:   true,
			},
		},
		{
			ID:   "courtyard_fill",
			Name: "Courtyard Bounce Fill",
			X:    dyhsRoundF32(cx + spanX*0.72),
			Y:    dyhsRoundF32(max(1.8, spanY*0.92)),
			PosZ: dyhsRoundF32(cz - spanZ*0.48),
			Light: &sceneformat.LightDoc{
				Kind:      sceneformat.LightPoint,
				Color:     pal.fillHex,
				Intensity: &fillInt,
				Range:     dyhsRoundF32(max(14.0, radius*5.0)),
			},
		},
		{
			ID:    modelID,
			Name:  "Dyehouse " + report.Type,
			Model: glbRelPath,
		},
	}

	return &sceneformat.SceneDoc{
		Version: sceneformat.CurrentVersion,
		Name:    "Dyehouse - " + report.Type,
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
				HeightFalloff: 0.14,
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

// BuildDyehouseSceneYAML builds, validates, and encodes the companion NSGo Game v4
// `.scene.yaml` for a generated dyehouse prop asset.
func BuildDyehouseSceneYAML(glbRelPath string, report DyehouseReport) ([]byte, error) {
	doc := BuildDyehouseSceneDoc(glbRelPath, report)
	if err := sceneformat.Validate(doc); err != nil {
		return nil, fmt.Errorf("scene: validate dyehouse scene: %w", err)
	}
	raw, err := sceneformat.Encode(doc)
	if err != nil {
		return nil, fmt.Errorf("scene: encode dyehouse scene: %w", err)
	}
	return raw, nil
}

func dyhsLookAtEuler(cx, cy, cz, tx, ty, tz float64) (pitch, yaw float64) {
	dx, dy, dz := tx-cx, ty-cy, tz-cz
	dist := math.Sqrt(dx*dx + dy*dy + dz*dz)
	if dist < 1e-9 {
		return 0, 0
	}
	ux, uy, uz := dx/dist, dy/dist, dz/dist
	pitch = math.Asin(dyhsClamp(uy, -1, 1))
	yaw = math.Atan2(-ux, -uz)
	return pitch, yaw
}

func dyhsRoundF32(v float64) float32 {
	r := math.Round(v*10000) / 10000
	if r == 0 {
		return 0
	}
	return float32(r)
}
